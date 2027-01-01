package gomod

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// publishMod is a seed step: the PUT of a module zip whose go.mod is the text given.
func publishMod(h *formattest.Host, module, version, gomod string) error {
	r, err := put(h, module, version, moduleZip(module, version, version, map[string]string{"go.mod": gomod}))
	if err == nil && r.Code != http.StatusCreated {
		err = fmt.Errorf("publish %s %s: %d %s", module, version, r.Code, r.Body.String())
	}
	return err
}

// describe describes the versions of a module the twin holds, as the screens ask for them, by version.
func describe(t *testing.T, h *formattest.Host, module string, want formats.ViewFields, visible func(string) bool, versions ...string) map[string]formats.ViewData {
	t.Helper()
	var vs []formats.ViewVersion
	for id, fx := range twinOf(h).facts {
		if fx.Module == module && slices.Contains(versions, fx.Version) {
			vs = append(vs, formats.ViewVersion{ID: formats.VersionID(id), Package: module, Version: fx.Version})
		}
	}
	got, err := viewAdapter{}.Describe(context.Background(), h, vs, want, visible)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]formats.ViewData{}
	for _, v := range vs {
		out[v.Version] = got[v.ID]
	}
	return out
}

// TestR_GO_019_TheDetailsNameTheDatabaseOfTheState: the state against the checksum database carries the database's name, also where the
// record names the database by its key, which the details do not show; a version looked up nowhere has the state alone, and one without a
// record no member. Microseconds, strings.
func TestR_GO_019_TheDetailsNameTheDatabaseOfTheState(t *testing.T) {
	for _, c := range []struct {
		state, database string
		want            any
	}{
		{rows.SumVerified, "sum.golang.org", sumView{State: "verified", Name: "sum.golang.org"}},
		{rows.SumVerified, sumKey(t, "sum.example.com"), sumView{State: "verified", Name: "sum.example.com"}},
		{rows.SumAbsent, sumKey(t, "sum.example.com"), sumView{State: "notInDatabase", Name: "sum.example.com"}},
		{rows.SumUnchecked, "", sumView{State: "notChecked"}},
		{"", "", nil},
	} {
		var d formats.ViewData
		describeVersion(&d, rows.ViewVersion{Facts: []byte(`{"module":"m","version":"v1.0.0"}`), SumDB: c.state, SumDatabase: c.database}, mark{}, formats.ViewDetails)
		if got := d.Metadata[memberSumDB]; got != c.want {
			t.Errorf("%q by %q: %+v, want %+v", c.state, c.database, got, c.want)
		}
	}
}

// TestR_GO_009_TheNewestVersionMarksRetractedVersionsAndTheDeprecatedModule: the go.mod of a module's newest version decides (Q-GO-21,
// Q-GO-29): a version it retracts carries the mark with the rationale and the version that retracts it, every version the deprecation of
// the module with its text; a newest version the caller may not read decides nothing, and the newest one it may read decides instead; a
// version's details hold its module, its requirements, the two h1: lines and the README (R-GO-019). Milliseconds; three zips of a few
// hundred bytes over the in-memory host.
func TestR_GO_009_TheNewestVersionMarksRetractedVersionsAndTheDeprecatedModule(t *testing.T) {
	const lib = "git.example.com/acme/lib"
	h := newHost()
	plain := "module " + lib + "\n\ngo 1.24\n\nrequire (\n\tgolang.org/x/text v0.3.0\n\tgolang.org/x/mod v0.43.0 // indirect\n)\n"
	marked := "// Deprecated: use git.example.com/acme/lib/v2.\nmodule " + lib + "\n\ngo 1.24\n\n" +
		"retract [v1.0.0, v1.0.5] // A data race in the cache.\n"
	for _, s := range []struct{ v, mod string }{{"v1.0.0", plain}, {"v1.0.5-rc.1", plain}, {"v1.1.0", marked}} {
		if err := publishMod(h, lib, s.v, s.mod); err != nil {
			t.Fatal(err)
		}
	}
	st := twinOf(h)
	all := []string{"v1.0.0", "v1.0.5-rc.1", "v1.1.0"}

	got := describe(t, h, lib, formats.ViewSummary, nil, all...)
	for _, v := range all {
		if d := got[v].Deprecation; d == nil || !d.Package || d.Message != "use git.example.com/acme/lib/v2." {
			t.Errorf("the deprecation of %s: %+v", v, d)
		}
	}
	for v, retracted := range map[string]bool{"v1.0.0": true, "v1.0.5-rc.1": true, "v1.1.0": false} {
		if y := got[v].Yanked; (y != nil) != retracted || (retracted && y.Reason != "A data race in the cache.") {
			t.Errorf("the retraction of %s: %+v, want %v", v, y, retracted)
		}
	}

	hidden := describe(t, h, lib, formats.ViewSummary, func(v string) bool { return v != "v1.1.0" }, all...)
	if d := hidden["v1.0.0"]; d.Deprecation != nil || d.Yanked != nil {
		t.Errorf("a newest version the caller may not read decides: %+v", d)
	}

	full := describe(t, h, lib, formats.ViewSummary|formats.ViewDetails|formats.ViewReadme, nil, "v1.0.0")["v1.0.0"]
	md := full.Metadata
	held, _, _ := st.Version(context.Background(), nil, 1, lib, "v1.0.0")
	wantRequires := []rows.Require{{Path: "golang.org/x/text", Version: "v0.3.0"}, {Path: "golang.org/x/mod", Version: "v0.43.0", Indirect: true}}
	switch {
	case md[memberKind] != kindModule || md[memberModule] != (moduleView{Path: lib, Version: "v1.0.0", Go: "1.24"}):
		t.Errorf("the module of the details: %+v", md)
	case !slices.Equal(md[memberRequires].([]rows.Require), wantRequires):
		t.Errorf("the requirements: %+v", md[memberRequires])
	case md[memberHashes] != (hashesView{Zip: held.ZipHash, Mod: held.ModHash}) || held.ZipHash == "":
		t.Errorf("the hashes: %+v, the row's %s %s", md[memberHashes], held.ZipHash, held.ModHash)
	case md[memberRetractedBy] != "v1.1.0":
		t.Errorf("retractedBy: %v", md[memberRetractedBy])
	case !full.HasReadme || full.ReadmeFile != "README.md" || full.Readme != "# "+lib+"\n\nA module of the tests.\n":
		t.Errorf("the README: %v %q %q", full.HasReadme, full.ReadmeFile, full.Readme)
	}
	if _, ok := describe(t, h, lib, formats.ViewSummary|formats.ViewDetails, nil, "v1.1.0")["v1.1.0"].Metadata[memberRetractedBy]; ok {
		t.Error("a version no go.mod retracts names one that does")
	}

	deprecated, err := New().DeprecatedVersions(context.Background(), h, []string{"p/r"}, 10)
	if err != nil || len(deprecated) != 1 || st.facts[int64(deprecated[0])].Version != "v1.1.0" {
		t.Errorf("the deprecated versions: %v %v", deprecated, err)
	}
}
