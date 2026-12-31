package nuget

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

// seedCopy is the version kit check 31 copies (R-STOR-019): Acme.Widgets 1.0.0 pushed with its symbol package, so that the copy takes
// the .nupkg, the .nuspec and the .snupkg.
func seedCopy(h *formattest.Host) error {
	ctx := context.Background()
	pkg, err := makeNupkg("Acme.Widgets", "1.0.0")
	if err != nil {
		return err
	}
	sym, err := newSnupkg("Acme.Widgets", "1.0.0", snupkgSpec{entries: map[string]string{"lib/net8.0/Acme.Widgets.pdb": portablePDB}})
	if err != nil {
		return err
	}
	for _, p := range []struct {
		body  []byte
		route string
	}{{pkg, "v3/package"}, {sym, "v3/symbolpackage"}} {
		body, ct, err := makeMultipart(p.body)
		if err != nil {
			return err
		}
		r, err := h.Serve(ctx, http.MethodPut, p.route, body, false, func(r *http.Request) { r.Header.Set("Content-Type", ct) })
		if err != nil {
			return err
		}
		if r.Code != http.StatusCreated {
			return errs.E(errs.Internal, errs.CodeInternal, p.route+": "+r.Body.String())
		}
	}
	return nil
}

// copyPair is a source and a target of the copy tests: two local repositories on one twin of the data port.
type copyPair struct {
	src, dst *writeHost
}

// newCopyPair makes the source "main" and the target "release", each answering its own revisions to the shared twin.
func newCopyPair(t *testing.T) copyPair {
	t.Helper()
	src := newWriteHost(t, formattest.HostOptions{})
	o := formattest.HostOptions{
		RepoKey: "release", RepoID: 2, FirstID: 1 << 20, Data: src.st, Subject: kitSubject,
		Resolver: shadowResolver{out: formats.ShadowOutcome{Proceed: true}},
	}
	dst := &writeHost{Host: formattest.NewHost(src.f, o), f: src.f, st: src.st}
	hosts := map[int64]*formattest.Host{1: src.Host, 2: dst.Host}
	src.st.Revisions = func(repo int64, lowerID string) (int64, string) {
		h := hosts[repo]
		display := lowerID
		if row, ok, _ := h.Packages().Package(context.Background(), h.Ref(), lowerID); ok {
			display = row.DisplayName
		}
		return int64(h.RevSeq(lowerID)), display
	}
	return copyPair{src: src, dst: dst}
}

// copy copies id at version from the source into the target as the platform links it: each live file of the version's folder on the
// same bytes, unchanged where the target holds them, replaced where it holds others (an overwrite the caller may make), then
// OnItemsCopied in the target's transaction with a writer bound to the caller.
func (c copyPair) copy(t *testing.T, id, version string) error {
	t.Helper()
	return c.copyWithout(t, id, version, "")
}

// copyWithout is copy without the source's file at skip, as a remote's version is copied without the .nuspec its cache links to no
// version.
func (c copyPair) copyWithout(t *testing.T, id, version, skip string) error {
	t.Helper()
	ctx := context.Background()
	sp, sv, ok := c.src.VersionRows(id, version)
	if !ok {
		t.Fatalf("the source holds no %s %s", id, version)
	}
	ev := formats.CopyEvent{
		Source: c.src.Ref(), Target: c.dst.Ref(), Package: id, Version: version, TargetPackage: id, TargetVersion: version,
		SourcePackage: sp, SourceVersion: sv, Actor: kitSubject.ID, Data: c.src.st,
	}
	for p := range c.src.LiveItems(id + "/" + version + "/") {
		if p == skip {
			continue
		}
		it, _, err := c.src.Items().Stat(ctx, c.src.Ref(), formats.Path{Path: p})
		if err != nil {
			t.Fatal(err)
		}
		b := readItem(t, c.src.Host, it)
		ci := formats.CopiedItem{Source: it.Ref, Version: sv.ID, SHA256: it.Digests.SHA256, Size: int64(len(b))}
		if old, held, _ := c.dst.Items().Stat(ctx, c.dst.Ref(), formats.Path{Path: p}); held && bytes.Equal(old.Digests.SHA256, it.Digests.SHA256) {
			ci.Target, ci.Unchanged = old.Ref, true
		} else {
			if held {
				ci.Replaced = old.Digests.SHA256
			}
			ci.Target = c.dst.PutItem(p, "application/octet-stream", b)
		}
		ev.Items = append(ev.Items, ci)
	}
	rq, err := c.dst.NewRequest(ctx, http.MethodPut, "v3/package", nil)
	if err != nil {
		t.Fatal(err)
	}
	return c.dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return c.dst.f.OnItemsCopied(ctx, tx, ev)
	})
}

func readItem(t *testing.T, h *formattest.Host, it formats.Item) []byte {
	t.Helper()
	rc, err := h.Items().Open(context.Background(), it)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_NUGET_021_ACopiedVersionsPdbIsServedByItsKeyInTheTarget: a version copied with its indexed symbol package is stored in the target
// with origin copy, published there with the source it came from, unlisted as it was in the source, and the target's symbol server
// answers the PDB's key with the PDB at once, without an indexing job of its own (R-STOR-019, R-NUGET-005, Q-NUGET-187). Milliseconds,
// the in-memory host, a package and a symbol package of bytes.
func TestR_NUGET_021_ACopiedVersionsPdbIsServedByItsKeyInTheTarget(t *testing.T) {
	c := newCopyPair(t)
	c.src.mustPush(t, "Acme.Widgets", "1.0.0")
	if r := c.src.pushSymbols(t, defaultSnupkg(t, "1.0.0")); r.Code != http.StatusCreated {
		t.Fatalf("symbol push: %d %s", r.Code, r.Body.String())
	}
	key := "acme.widgets.pdb/0123456789abcdef0123456789abcdefffffffff/acme.widgets.pdb"
	pdb := "acme.widgets/1.0.0/.symbols/lib/net8.0/Acme.Widgets.pdb"
	c.src.PutItem(pdb, "application/octet-stream", []byte(portablePDB))
	c.src.st.AddSymbolFile(1, key, rows.SymbolFile{LowerID: "acme.widgets", LowerVersion: "1.0.0", Path: pdb, Kind: "portable"})
	if r := c.src.do(t, http.MethodDelete, "v3/package/acme.widgets/1.0.0"); r.Code != http.StatusNoContent {
		t.Fatalf("unlist: %d", r.Code)
	}
	jobs := len(c.src.st.SymbolJobs)
	if err := c.copy(t, "acme.widgets", "1.0.0"); err != nil {
		t.Fatalf("OnItemsCopied: %v", err)
	}
	if r := get(t, c.dst.Host, http.MethodGet, "v3/symbols/"+key); r.Code != 200 || r.Body.String() != portablePDB {
		t.Errorf("the target's symbol server: %d %q", r.Code, r.Body.String())
	}
	if len(c.src.st.SymbolJobs) != jobs {
		t.Errorf("the copy queued %d indexing jobs; an indexed symbol package needs none", len(c.src.st.SymbolJobs)-jobs)
	}
	facts, ok, _ := c.src.st.VersionFacts(context.Background(), 2, "acme.widgets", "1.0.0")
	if !ok || facts.Listed {
		t.Errorf("the target's version: stored %v, listed %v; want the source's unlisted state", ok, facts.Listed)
	}
	last := c.src.st.Published[len(c.src.st.Published)-1]
	if last.RepoID != 2 || last.Origin != rows.OriginCopy || last.DeclaredID != "Acme.Widgets" {
		t.Errorf("the target's row: repository %d, origin %q, ID %q", last.RepoID, last.Origin, last.DeclaredID)
	}
}

// TestR_NUGET_006_ACopyIsDecidedAsAPushIntoTheTarget: a copy onto a version the target holds with the same .nupkg changes nothing; with
// other bytes it is refused with nuget_version_exists, and a symbol package of other bytes with nuget_symbol_package_exists, also when
// the caller replaced them; a tombstoned number is refused with nuget_version_deleted, a reserved one with nuget_version_reserved, and the
// bytes a reservation was made for are admitted and release it (R-STOR-019, R-NUGET-005, R-NUGET-006). Milliseconds, the in-memory host,
// packages of bytes.
func TestR_NUGET_006_ACopyIsDecidedAsAPushIntoTheTarget(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, c copyPair, pkg []byte)
		want  string
	}{
		{"the same package again", func(t *testing.T, c copyPair, pkg []byte) {
			if r := c.dst.push(t, pkg); r.Code != http.StatusCreated {
				t.Fatal(r.Body.String())
			}
		}, ""},
		{"other bytes of the version", func(t *testing.T, c copyPair, _ []byte) {
			c.dst.mustPush(t, "Acme.Widgets", "1.0.0", withDescription("rebuilt"))
		}, errs.CodeNuGetVersionExists},
		{"another symbol package of the version", func(t *testing.T, c copyPair, pkg []byte) {
			if r := c.dst.push(t, pkg); r.Code != http.StatusCreated {
				t.Fatal(r.Body.String())
			}
			other := makeSnupkg(t, "Acme.Widgets", "1.0.0", snupkgSpec{entries: map[string]string{"lib/net8.0/Acme.Widgets.pdb": portablePDB + "other"}})
			if r := c.dst.pushSymbols(t, other); r.Code != http.StatusCreated {
				t.Fatal(r.Body.String())
			}
		}, errs.CodeNuGetSymbolsExist},
		{"a deleted number", func(_ *testing.T, c copyPair, _ []byte) {
			c.src.st.SeedTombstone(2, "acme.widgets", "1.0.0", []byte{1}, rows.TombstoneRemoved)
		}, errs.CodeNuGetVersionDeleted},
		{"a number reserved for other bytes", func(_ *testing.T, c copyPair, _ []byte) {
			c.src.st.SeedTombstone(2, "acme.widgets", "1.0.0", []byte{1}, rows.TombstoneReserved)
		}, errs.CodeNuGetVersionReserved},
		{"a number reserved for these bytes", func(t *testing.T, c copyPair, _ []byte) {
			facts, _, _ := c.src.st.VersionFacts(context.Background(), 1, "acme.widgets", "1.0.0")
			c.src.st.SeedTombstone(2, "acme.widgets", "1.0.0", facts.SHA512, rows.TombstoneReserved)
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCopyPair(t)
			pkg := c.src.mustPush(t, "Acme.Widgets", "1.0.0")
			if r := c.src.pushSymbols(t, defaultSnupkg(t, "1.0.0")); r.Code != http.StatusCreated {
				t.Fatal(r.Body.String())
			}
			tc.setup(t, c, pkg)
			published := len(c.src.st.Published)
			err := c.copy(t, "acme.widgets", "1.0.0")
			if got := codeOfErr(err); got != tc.want || (tc.want == "" && err != nil) {
				t.Fatalf("OnItemsCopied: %v, want %q", err, tc.want)
			}
			if tc.want != "" {
				return
			}
			if _, tomb, _ := c.src.st.Tombstone(context.Background(), nil, 2, "acme.widgets", "1.0.0"); tomb {
				t.Error("a reservation the copy's bytes met stays")
			}
			if r := get(t, c.dst.Host, http.MethodGet, "v3/flatcontainer/acme.widgets/index.json"); r.Code != 200 || !strings.Contains(r.Body.String(), `"1.0.0"`) {
				t.Errorf("the target's version list: %d %s", r.Code, r.Body.String())
			}
			if strings.HasPrefix(tc.name, "the same") && len(c.src.st.Published) != published {
				t.Error("the same package copied again published a version")
			}
		})
	}
}

// TestR_NUGET_005_AVersionCopiedWithoutItsNuspecGetsItFromItsPackage: a copy that takes the version's .nuspec along queues nothing; one
// without it (a remote's version, whose cache links its .nuspec to no version) queues the job nuget-nuspec-extract of the target's version
// in the copy's transaction, and the .nuspec the job commits with rows.ExtractedNuspec is linked to that version, while one for a version
// that is no longer the copied one is refused, so the job's commit leaves no item (Q-NUGET-193). Milliseconds, the in-memory host,
// packages of bytes.
func TestR_NUGET_005_AVersionCopiedWithoutItsNuspecGetsItFromItsPackage(t *testing.T) {
	ctx := context.Background()
	c := newCopyPair(t)
	c.src.mustPush(t, "Acme.Widgets", "1.0.0")
	c.src.mustPush(t, "Acme.Widgets", "2.0.0")
	if err := c.copy(t, "acme.widgets", "1.0.0"); err != nil {
		t.Fatalf("the copy with the .nuspec: %v", err)
	}
	if len(c.src.st.NuspecJobs) != 0 {
		t.Errorf("a copy that took the .nuspec queued its extraction for %v", c.src.st.NuspecJobs)
	}
	nuspec := NuspecPath("acme.widgets", "2.0.0")
	if err := c.copyWithout(t, "acme.widgets", "2.0.0", nuspec); err != nil {
		t.Fatalf("the copy without the .nuspec: %v", err)
	}
	_, v, ok := c.dst.VersionRows("acme.widgets", "2.0.0")
	if !ok || len(c.src.st.NuspecJobs) != 1 || c.src.st.NuspecJobs[0] != int64(v.ID) {
		t.Fatalf("the extraction jobs are %v, want the one of the target's version %d", c.src.st.NuspecJobs, v.ID)
	}

	commit := func(p *rows.ExtractedNuspec) error {
		ref := c.dst.PutItem(nuspec, "application/xml", []byte("<package/>"))
		rq, err := c.dst.NewRequest(ctx, http.MethodPut, "v3/package", nil)
		if err != nil {
			t.Fatal(err)
		}
		return c.dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
			return c.dst.f.OnCommit(ctx, tx, formats.CommitEvent{
				Origin: formats.OriginUpload, Repo: c.dst.Ref(), Item: ref, Path: formats.Path{Path: nuspec}, Payload: p, Packages: w,
			})
		})
	}
	if err := commit(&rows.ExtractedNuspec{VersionID: int64(v.ID) + 1, LowerID: "acme.widgets", LowerVersion: "2.0.0"}); codeOfErr(err) != errs.CodeConflict {
		t.Errorf("the .nuspec of a version that is no longer the copied one: %v, want a conflict", err)
	}
	if err := commit(&rows.ExtractedNuspec{VersionID: int64(v.ID), LowerID: "acme.widgets", LowerVersion: "2.0.0"}); err != nil {
		t.Fatalf("the extracted .nuspec: %v", err)
	}
	if it, ok, _ := c.dst.Items().Stat(ctx, c.dst.Ref(), formats.Path{Path: nuspec}); !ok || it.Version != v.ID {
		t.Errorf("the extracted .nuspec belongs to version %d (stored %v), want %d", it.Version, ok, v.ID)
	}
}

// TestR_NUGET_005_ACopyOfARemotesVersionIsHeldToTheFrameworkRuleOfAPush: a remote keeps a package as its upstream made it; copied into a
// local repository, one whose dependency group names a framework with a separator is refused as its push would be. Milliseconds, the
// in-memory host, a package of bytes.
func TestR_NUGET_005_ACopyOfARemotesVersionIsHeldToTheFrameworkRuleOfAPush(t *testing.T) {
	c := newCopyPair(t)
	c.src.mustPush(t, "Acme.Widgets", "1.0.0")
	c.src.st.SetMetadata(1, "acme.widgets", "1.0.0", []byte(`{"dependencyGroups":[{"targetFramework":"net8.0"},{"targetFramework":"net9.0|Other::net9.0"}]}`))
	if got := codeOfErr(c.copy(t, "acme.widgets", "1.0.0")); got != errs.CodeNuGetInvalidPackage {
		t.Errorf("OnItemsCopied answered the code %q, want %q", got, errs.CodeNuGetInvalidPackage)
	}
}

// TestR_NUGET_005_ACopyHoldsADependencyToTheRulesOfAPush: a dependency whose ID or version range a push refuses is refused by the copy of
// the version with the push's own code and text; one without a range passes both, also where a remote's registration writes it as the
// interval without a bound. Milliseconds, the in-memory host, packages of bytes.
func TestR_NUGET_005_ACopyHoldsADependencyToTheRulesOfAPush(t *testing.T) {
	for name, c := range map[string]struct {
		id, rng string
		// kept is the range as the source's row holds it, where it is not the .nuspec's.
		kept, code string
	}{
		"an ID with two dots":             {id: "Other..Id", rng: "1.0.0", code: errs.CodeNuGetInvalidID},
		"a range of two numbers":          {id: "Other", rng: "(1.0)", code: errs.CodeNuGetInvalidVersionRange},
		"no range":                        {id: "Other"},
		"no range, as a registration has": {id: "Other", kept: "(, )"},
		"an interval longer than a range": {id: "Other", rng: "(" + strings.Repeat(" ", version.MaxRangeLength) + ",)", code: errs.CodeNuGetInvalidVersionRange},
	} {
		t.Run(name, func(t *testing.T) {
			p := newCopyPair(t)
			pushed := p.dst.push(t, buildNupkg(t, "Acme.Pushed", "1.0.0", withDep(c.id, c.rng)))
			p.src.mustPush(t, "Acme.Widgets", "1.0.0")
			kept := c.rng
			if c.kept != "" {
				kept = c.kept
			}
			md, err := json.Marshal(rows.Metadata{DependencyGroups: []rows.DependencyGroup{
				{TargetFramework: "net8.0", Dependencies: []rows.Dependency{{ID: "Fine", Version: "[1.0.0, )"}, {ID: c.id, Version: kept}}},
			}})
			if err != nil {
				t.Fatal(err)
			}
			p.src.st.SetMetadata(1, "acme.widgets", "1.0.0", md)
			err = p.copy(t, "acme.widgets", "1.0.0")
			if c.code == "" {
				if pushed.Code != http.StatusCreated || err != nil {
					t.Fatalf("the push answered %d (%s), the copy %v; both take it", pushed.Code, pushed.Body.String(), err)
				}
				return
			}
			var refused *errs.Error
			if !errors.As(err, &refused) || refused.Code != c.code || code(t, pushed) != c.code {
				t.Fatalf("the copy: %v, the push: %d %s; want %s of both", err, pushed.Code, pushed.Body.String(), c.code)
			}
			if said := refused.Code + ": " + refused.Detail; !strings.HasSuffix(strings.TrimSpace(pushed.Body.String()), said) {
				t.Errorf("the copy says %q, the push %q", said, pushed.Body.String())
			}
		})
	}
}
