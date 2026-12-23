package formathost

import (
	"context"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// fakeAutoClaim records the auto claims it is asked for.
type fakeAutoClaim struct {
	repo repository.Repository
	name string
	by   repository.Caller
}

func (a *fakeAutoClaim) AutoClaimTx(_ context.Context, _ meta.Tx, repo repository.Repository, name string, by repository.Caller, _ repository.ShadowBasis) (repository.AutoClaimResult, error) {
	a.repo, a.name, a.by = repo, name, by
	return repository.AutoClaimResult{}, nil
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

// stubCopier is a copier that claims the packages of its list and returns its error.
type stubCopier struct {
	claims []string
	err    error
}

func (c stubCopier) OnItemsCopied(ctx context.Context, _ formats.Tx, e formats.CopyEvent) error {
	for _, name := range c.claims {
		tg := formats.Target{Package: name, Version: e.TargetVersion, Actions: []formats.Action{formats.ActionDeploy}}
		if err := e.Packages.Claim(ctx, tg, formats.OwnershipWrite{Publish: true, FirstVersion: true}); err != nil {
			return err
		}
	}
	return c.err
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
			w := &copyWriter{writer: &writer{d: writerDeps{own: own}}}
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
