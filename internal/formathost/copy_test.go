package formathost

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/repository"
)

// fakeAutoClaim records the auto claims it is asked for.
type fakeAutoClaim struct {
	repo   repository.Repository
	name   string
	origin repository.NameOrigin
	by     repository.Caller
	asked  int
	err    error
	// creates is whether it makes the claim it is asked for.
	creates bool
}

func (a *fakeAutoClaim) AutoClaimTx(_ context.Context, _ meta.Tx, repo repository.Repository, name string, origin repository.NameOrigin, by repository.Caller, _ repository.ShadowBasis) (repository.AutoClaimResult, error) {
	a.repo, a.name, a.origin, a.by = repo, name, origin, by
	a.asked++
	return repository.AutoClaimResult{Created: a.creates}, a.err
}

// TestR_STOR_019_ACopyDecidesPackageOwnershipForItsCaller: the writer of a copy's target decides the ownership of R-AUTHZ-018 on the
// caller's index and subject and the target's coordinate, and makes the auto claim as the caller, where the writer of a hook bound to
// no request fails closed (Q-STOR-762). Microseconds, no data.
func TestR_STOR_019_ACopyDecidesPackageOwnershipForItsCaller(t *testing.T) {
	idx := &authz.Index{}
	target := repository.Repository{ID: "7", Name: qr("npm-release"), Class: repository.Local, Format: "npm"}
	b := &files.CopyBinding{
		Index: idx, Subject: authz.Subject{Name: "ci-bot", Endpoint: "default"}, Actor: audit.Actor{Kind: "user", Name: "ci-bot"},
		Target: target, Bases: map[string]repository.ShadowBasis{},
	}
	own, auto := &fakeOwnership{}, &fakeAutoClaim{}
	w := &copyWriter{writer: &writer{d: writerDeps{own: own, auto: auto}}, b: b}
	tg := formats.Target{Package: "@acme/ui", Version: "1.4.0", Path: "@acme/ui", Actions: []formats.Action{formats.ActionDeploy}}
	err := w.Claim(t.Context(), tg, formats.OwnershipWrite{Publish: true, FirstVersion: true})
	if errs.KindOf(err) != errs.Forbidden || len(own.got) != 1 {
		t.Fatalf("the rule's refusal must reach the copier: %v (%d checks)", err, len(own.got))
	}
	c := own.got[0]
	if c.Index != idx || c.Subject.Name != "ci-bot" || !c.Write.Publish || !c.Write.FirstVersion {
		t.Errorf("check = %+v", c)
	}
	if co := c.Coordinate; co.Repository != target.Name || co.Addressed != target.Name || co.Format != "npm" || co.Kind != authz.KindWrite ||
		co.Package != "@acme/ui" || co.Version != "1.4.0" {
		t.Errorf("coordinate = %+v", co)
	}
	if _, err := w.AutoClaim(t.Context(), "@acme/ui"); err != nil {
		t.Fatal(err)
	}
	if auto.repo.Name != target.Name || auto.name != "@acme/ui" || auto.by.Actor.Name != "ci-bot" || auto.by.Endpoint != "default" {
		t.Errorf("auto claim = %+v", auto)
	}
	// Without a rule bound the copy's writer fails closed as the request's does.
	bare := &copyWriter{writer: &writer{}, b: b}
	if err := bare.Claim(t.Context(), tg, formats.OwnershipWrite{}); errs.KindOf(err) != errs.Internal {
		t.Errorf("no rule bound: %v", err)
	}
	if _, err := bare.AutoClaim(t.Context(), "@acme/ui"); errs.KindOf(err) != errs.Internal {
		t.Errorf("no auto claim bound: %v", err)
	}
}

// TestR_REPO_023_ACopyOfAFetchedVersionAsksForNoClaimOfItsName: a version out of a remote, and one an earlier copy brought from a remote,
// that keeps its name and version hands the auto claim the origin of a fetched name; one that was uploaded, a copy under another name or
// version, a unit that is no version and every other name the copier claims are the target's own. Microseconds, no data.
func TestR_REPO_023_ACopyOfAFetchedVersionAsksForNoClaimOfItsName(t *testing.T) {
	kept := &items.CopyVersion{Package: "my-pkg", Version: "1.0.0", TargetPackage: "my-pkg", TargetVersion: "1.0.0"}
	const uploaded, marked = false, true
	for _, c := range []struct {
		name   string
		source repository.Class
		marked bool
		v      *items.CopyVersion
		want   bool
	}{
		{name: "out of a remote", source: repository.Remote, v: kept, want: true},
		{name: "copied on from a local repository", source: repository.Local, marked: marked, v: kept, want: true},
		{name: "uploaded into a local repository", source: repository.Local, marked: uploaded, v: kept},
		{name: "under another name", source: repository.Local, marked: marked, v: &items.CopyVersion{Package: "library/nginx", Version: "1", TargetPackage: "acme/nginx", TargetVersion: "1"}},
		{name: "under another version", source: repository.Remote, v: &items.CopyVersion{Package: "nginx", Version: "1", TargetPackage: "nginx", TargetVersion: "acme"}},
		{name: "no version", source: repository.Remote},
	} {
		if got := c.v.IsUpstreams(string(c.source), c.marked); got != c.want {
			t.Errorf("%s: %t, want %t", c.name, got, c.want)
		}
	}

	b := &files.CopyBinding{Target: repository.Repository{ID: "7", Name: qr("release"), Class: repository.Local, Format: "pypi"}}
	for _, c := range []struct {
		fetched, asked string
		want           repository.NameOrigin
	}{
		{"my-pkg", "my-pkg", repository.FetchedName}, {"my-pkg", "other", repository.OwnName}, {"", "my-pkg", repository.OwnName},
	} {
		auto := &fakeAutoClaim{}
		w := &copyWriter{writer: &writer{d: writerDeps{auto: auto}}, b: b, fetched: c.fetched}
		if _, err := w.AutoClaim(t.Context(), c.asked); err != nil || auto.name != c.asked || auto.origin != c.want {
			t.Errorf("the claim of %q beside the fetched name %q: origin %d, %v; want %d", c.asked, c.fetched, auto.origin, err, c.want)
		}
	}
}

// stubCopier is a copier that claims the packages of its list, asks the auto claim for the names of the other and returns its error.
type stubCopier struct {
	claims, autoClaims []string
	err                error
}

// heldVersions is what the target of a copy holds of a name (copyWriter.held).
func heldVersions(vs []packages.Version, err error) func(context.Context, int64, string) ([]packages.Version, error) {
	return func(context.Context, int64, string) ([]packages.Version, error) { return vs, err }
}

func (c stubCopier) OnItemsCopied(ctx context.Context, _ formats.Tx, e formats.CopyEvent) error {
	for _, name := range c.claims {
		tg := formats.Target{Package: name, Version: e.TargetVersion, Actions: []formats.Action{formats.ActionDeploy}}
		if err := e.Packages.Claim(ctx, tg, formats.OwnershipWrite{Publish: true, FirstVersion: true}); err != nil {
			return err
		}
	}
	for _, name := range c.autoClaims {
		if _, err := e.Packages.AutoClaim(ctx, name); err != nil {
			return err
		}
	}
	return c.err
}

// TestR_REPO_023_TheHostClaimsTheNameAnOwnCopyMakesTheTargets: a version that is no upstream's, copied into a target that holds the name
// only as an upstream's versions, asks the auto claim as the copy's caller where the copier did not; an upstream's version, a name the
// target holds an own version of or no version, a copier that asked and a copy that changed nothing ask nothing more. A read of the
// target's versions that fails ends the unit before the copier runs. Microseconds, no data.
func TestR_REPO_023_TheHostClaimsTheNameAnOwnCopyMakesTheTargets(t *testing.T) {
	brought := formats.CopiedItem{Target: formats.ItemRef{ID: 2, Path: "my.pkg/2.0.0/my.pkg.2.0.0.nupkg"}}
	same := formats.CopiedItem{Target: formats.ItemRef{ID: 2, Path: "my.pkg/2.0.0/my.pkg.2.0.0.nupkg"}, Unchanged: true}
	copies := []packages.Version{{ID: 1, Version: "1.0.0", Upstream: true}}
	down := errs.E(errs.Unavailable, errs.CodeUnavailable, "down")
	for _, c := range []struct {
		name    string
		fetched string
		held    []packages.Version
		err     error
		copier  stubCopier
		item    formats.CopiedItem
		want    int
	}{
		{name: "its first own version", held: copies, item: brought, want: 1},
		{name: "the copier asked", held: copies, copier: stubCopier{autoClaims: []string{"my.pkg"}}, item: brought, want: 1},
		{name: "beside an own version", held: append([]packages.Version{{ID: 2, Version: "1.1.0"}}, copies...), item: brought},
		{name: "a name the copier meets no version of", item: brought},
		{name: "a further upstream's version", fetched: "my.pkg", held: copies, item: brought},
		{name: "nothing changed", held: copies, item: same},
		{name: "the versions cannot be read", err: down, item: brought},
	} {
		t.Run(c.name, func(t *testing.T) {
			auto := &fakeAutoClaim{}
			w := &copyWriter{
				writer: &writer{d: writerDeps{own: &fakeOwnership{allow: true}, auto: auto}}, held: heldVersions(c.held, c.err), fetched: c.fetched,
				b: &files.CopyBinding{Actor: audit.Actor{Name: "ci-bot"}, Target: repository.Repository{ID: "7", Name: qr("release"), Class: repository.Local, Format: "nuget"}},
			}
			err := w.copied(t.Context(), nil, c.copier, formats.CopyEvent{
				Version: "2.0.0", TargetPackage: "my.pkg", TargetVersion: "2.0.0", Items: []formats.CopiedItem{c.item},
			})
			if errs.KindOf(err) != errs.KindOf(c.err) || (err != nil) != (c.err != nil) || auto.asked != c.want {
				t.Fatalf("the copy ends with %v after %d auto claims, want %v after %d", err, auto.asked, c.err, c.want)
			}
			if c.want > 0 && (auto.name != "my.pkg" || auto.origin != repository.OwnName || auto.by.Actor.Name != "ci-bot") {
				t.Errorf("the host asked for %+v", auto)
			}
		})
	}
}

// TestR_STOR_019_TheHostDecidesTheOwnershipACopierDidNot: a copy that brought or replaced a file of a version asks the ownership of the
// target's package on the first file that arrived, as a further publish, when the copier claimed nothing for it, and its refusal is the
// copy's; a package the copier claimed is not asked again; a copy that changed nothing, a unit of no version
// and a copier that refused ask nothing; a copy bound to no caller fails closed (R-AUTHZ-018, Q-STOR-861). Microseconds, no data.
func TestR_STOR_019_TheHostDecidesTheOwnershipACopierDidNot(t *testing.T) {
	held := formats.CopiedItem{Target: formats.ItemRef{ID: 1, Path: "my.pkg/1.0.0/my.pkg.1.0.0.nupkg"}, Unchanged: true}
	brought := formats.CopiedItem{Target: formats.ItemRef{ID: 2, Path: "my.pkg/1.0.0/my.pkg.1.0.0.snupkg"}}
	replaced := formats.CopiedItem{Target: formats.ItemRef{ID: 3, Path: "my.pkg/1.0.0/my.pkg.1.0.0.snupkg.p7s"}, Replaced: []byte{1}}
	refused := errs.E(errs.Conflict, errs.CodeConflict, "no copy")
	for _, c := range []struct {
		name    string
		copier  stubCopier
		items   []formats.CopiedItem
		noUnit  bool
		allow   bool
		unbound bool
		asked   int    // the checks the rule saw
		path    string // of the host's own question, "" where the host asks none
		fails   bool
		want    errs.Kind // of the failure
	}{
		{name: "a file joins a held version", items: []formats.CopiedItem{held, brought}, asked: 1, path: brought.Target.Path, fails: true, want: errs.Forbidden},
		{name: "a file of a held version is replaced", items: []formats.CopiedItem{held, replaced}, asked: 1, path: replaced.Target.Path, fails: true, want: errs.Forbidden},
		{name: "an owner's copy passes", items: []formats.CopiedItem{held, brought}, allow: true, asked: 1, path: brought.Target.Path},
		{name: "the copier claimed", copier: stubCopier{claims: []string{"my.pkg"}}, items: []formats.CopiedItem{brought}, allow: true, asked: 1},
		{name: "the copier claimed another package", copier: stubCopier{claims: []string{"other"}}, items: []formats.CopiedItem{brought}, allow: true, asked: 2, path: brought.Target.Path},
		{name: "the copier's claim is refused", copier: stubCopier{claims: []string{"my.pkg"}}, items: []formats.CopiedItem{brought}, asked: 1, fails: true, want: errs.Forbidden},
		{name: "the copier refuses", copier: stubCopier{err: refused}, items: []formats.CopiedItem{brought}, fails: true, want: errs.Conflict},
		{name: "nothing changed", items: []formats.CopiedItem{held}},
		{name: "a unit of no version", items: []formats.CopiedItem{brought}, noUnit: true},
		{name: "a copy bound to no caller", items: []formats.CopiedItem{brought}, unbound: true, fails: true, want: errs.Internal},
	} {
		t.Run(c.name, func(t *testing.T) {
			own := &fakeOwnership{allow: c.allow}
			w := &copyWriter{writer: &writer{d: writerDeps{own: own}}, held: heldVersions(nil, nil)}
			if !c.unbound {
				w.b = &files.CopyBinding{Target: repository.Repository{ID: "7", Name: qr("release"), Class: repository.Local, Format: "nuget"}}
			}
			ev := formats.CopyEvent{Version: "1.0.0", TargetPackage: "my.pkg", TargetVersion: "1.0.0", Items: c.items}
			if c.noUnit {
				ev.Version = ""
			}
			err := w.copied(t.Context(), nil, c.copier, ev)
			if (err != nil) != c.fails || err != nil && errs.KindOf(err) != c.want || len(own.got) != c.asked {
				t.Fatalf("the copy ends with %v after %d checks, want a failure %t (%v) after %d", err, len(own.got), c.fails, c.want, c.asked)
			}
			if c.path == "" {
				return
			}
			q := own.got[len(own.got)-1]
			if co := q.Coordinate; co.Package != "my.pkg" || co.Version != "1.0.0" || co.Path != c.path || !slices.Equal(co.Actions, []authz.Action{authz.Deploy}) {
				t.Errorf("the host asked for %+v", co)
			}
			if !q.Write.Publish || q.Write.FirstVersion {
				t.Errorf("the host asked for the write %+v, want a further publish", q.Write)
			}
		})
	}
}

// TestR_STOR_019_AFileItsRemoteCouldNotReadIsNotCopied: a unit out of a remote repository with an item its remote marked is refused with
// 422 upload_would_be_refused, the file and what the catalogue says of the upload's code, and the target's copier does not run; the
// same items out of a local repository, whose marks nobody asks for, and an unmarked unit are copied; a mark whose code the catalogue
// does not know names the code, and the general code of a bound is called the reader's; a read of the marks that fails refuses the unit (Q-STOR-2210). Microseconds, rows in memory.
func TestR_STOR_019_AFileItsRemoteCouldNotReadIsNotCopied(t *testing.T) {
	ran := errs.E(errs.Conflict, errs.CodeConflict, "the copier ran")
	unavailable := errs.E(errs.Unavailable, errs.CodeUnavailable, "down")
	for _, c := range []struct {
		name  string
		class formats.Class
		marks map[int64]string
		err   error
		want  string // the code of the refusal, the copier's where it ran
		says  string
	}{
		{
			name: "a marked file of a remote", class: formats.Remote, marks: map[int64]string{12: errs.CodeInvalidPOM}, want: errs.CodeUploadWouldBeRefused,
			says: "An upload of b.pom would be refused: The POM is not one Quader reads: ",
		},
		{
			name: "a code nobody knows", class: formats.Remote, marks: map[int64]string{12: "gone_code"}, want: errs.CodeUploadWouldBeRefused,
			says: "An upload of b.pom would be refused: Quader's reader refuses it with gone_code.",
		},
		{
			name: "control data past a bound", class: formats.Remote, marks: map[int64]string{12: "deb_control_too_large"}, want: errs.CodeUploadWouldBeRefused,
			says: "An upload of b.pom would be refused: The package's control data has more fields, or is larger, than a repository's index can list.",
		},
		{
			name: "a file past a bound", class: formats.Remote, marks: map[int64]string{12: errs.CodeTooLarge}, want: errs.CodeUploadWouldBeRefused,
			says: "An upload of b.pom would be refused: The file crosses a bound of Quader's reader.",
		},
		{name: "no marked file of a remote", class: formats.Remote, want: errs.CodeConflict},
		{name: "a local source is not asked", class: formats.Local, marks: map[int64]string{12: errs.CodeInvalidPOM}, want: errs.CodeConflict},
		{name: "the marks do not read", class: formats.Remote, err: unavailable, want: errs.CodeUnavailable},
	} {
		asked := 0
		w := &copyWriter{writer: &writer{}, unread: "maven.unread", marks: func(_ context.Context, key string, items []int64) (map[int64]string, error) {
			if asked++; key != "maven.unread" || !slices.Equal(items, []int64{11, 12}) {
				t.Errorf("%s: asked for %s of %v", c.name, key, items)
			}
			return c.marks, c.err
		}}
		err := w.copied(t.Context(), nil, stubCopier{err: ran}, formats.CopyEvent{
			Source: formats.RepoRef{ID: 1, Class: c.class}, Target: formats.RepoRef{ID: 2, Class: formats.Local},
			Items: []formats.CopiedItem{{Source: formats.ItemRef{ID: 11, Path: "a.jar"}}, {Source: formats.ItemRef{ID: 12, Path: "b.pom"}}},
		})
		e, ok := errs.As(err)
		if !ok || e.Code != c.want || !strings.HasPrefix(e.Detail, c.says) || (asked == 1) != (c.class == formats.Remote) {
			t.Errorf("%s: %v after %d reads of the marks, want %s %q", c.name, err, asked, c.want, c.says)
		}
	}
}

// closureFormat names a closure of one item at the copy's target coordinates; renames is what its descriptor states.
type closureFormat struct {
	namedFormat
	renames bool
	asked   int
	last    formats.CopyVersion
}

func (c *closureFormat) Descriptor() formats.Descriptor {
	d := c.namedFormat.Descriptor()
	d.CopyRenames = c.renames
	return d
}

func (c *closureFormat) VersionClosure(_ context.Context, _ formats.DataPorts, _ formats.RepoRef, v formats.CopyVersion) ([]formats.ClosureItem, error) {
	c.asked, c.last = c.asked+1, v
	return []formats.ClosureItem{{Source: v.Package + "/" + v.Version, Target: v.TargetPackage + "/" + v.TargetVersion}}, nil
}

// TestR_STOR_119_ARenameReachesOnlyTheClosureOfAFormatThatStatesIt: a version's copy under another name or version is refused with 422
// rename_not_supported before the closure is asked where the format does not state Descriptor.CopyRenames, and reaches the closure
// where it does; a copy under its own name reaches it either way (Q-STOR-771). Microseconds, no data.
func TestR_STOR_119_ARenameReachesOnlyTheClosureOfAFormatThatStatesIt(t *testing.T) {
	repo := items.RepoRef{ID: 1, Name: qr("named-local"), Class: "local", Format: "named"}
	renamed := items.CopyVersionKey{Package: "lib", Version: "1.0", TargetPackage: "lib", TargetVersion: "2.0"}
	same := items.CopyVersionKey{Package: "lib", Version: "1.0", TargetPackage: "lib", TargetVersion: "1.0"}
	for _, renames := range []bool{false, true} {
		f := &closureFormat{renames: renames}
		h := NewHooks(Deps{Formats: func(string) (formats.Format, bool) { return f, true }})
		got, named, err := h.VersionClosure(t.Context(), repo, renamed)
		if renames {
			if err != nil || !named || len(got) != 1 || got[0].Target != "lib/2.0" {
				t.Errorf("renames: %v %v %+v", err, named, got)
			}
		} else if e, ok := errs.As(err); !ok || e.Code != errs.CodeRenameNotSupported || f.asked != 0 {
			t.Errorf("no renames: %v, the closure asked %d times", err, f.asked)
		}
		if _, _, err := h.VersionClosure(t.Context(), repo, same); err != nil {
			t.Errorf("renames %v, its own name: %v", renames, err)
		}
	}
}

// TestR_STOR_019_TheClosureKnowsWhatTheCopyNamesAndItsTarget: the path a person named and the target repository reach the format's
// closure, which decides by them what of a version goes (Q-ARCH-1403). No data.
func TestR_STOR_019_TheClosureKnowsWhatTheCopyNamesAndItsTarget(t *testing.T) {
	f := &closureFormat{}
	h := NewHooks(Deps{Formats: func(string) (formats.Format, bool) { return f, true }})
	target := items.RepoRef{ID: 2, Name: qr("target-local"), Class: "local", Format: "named"}
	if _, _, err := h.VersionClosure(t.Context(), items.RepoRef{ID: 1, Class: "local", Format: "named"}, items.CopyVersionKey{
		Package: "lib", Version: "1.0", TargetPackage: "lib", TargetVersion: "1.0", Path: "lib/1.0/a", Target: target,
	}); err != nil {
		t.Fatal(err)
	}
	if f.last.Path != "lib/1.0/a" || f.last.Target != refOf(target) {
		t.Errorf("the format was asked for %+v", f.last)
	}
}
