package view

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// adapterSet is the adapters of formats by name.
type adapterSet map[string]Adapter

func (s adapterSet) For(f string) (Adapter, bool) { a, ok := s[f]; return a, ok }
func (s adapterSet) Formats() []string {
	out := make([]string, 0, len(s))
	for f := range s {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

// namingAdapter is a format that names the latest version of a package itself: by the package, the versions it names the latest, the
// preferred first. asked counts its questions; seen, when set, keeps the versions it was asked.
type namingAdapter struct {
	fakeAdapter
	named map[string][]string
	asked *int
	seen  *[]Version
}

func (n namingAdapter) LatestOf(_ context.Context, vs []Version) (map[int64][]string, error) {
	*n.asked++
	if n.seen != nil {
		*n.seen = append(*n.seen, vs...)
	}
	out := map[int64][]string{}
	for _, v := range vs {
		if names, ok := n.named[v.Package]; ok {
			out[v.ID] = names
		}
	}
	return out, nil
}

// TestR_API_029_AFormatThatNamesItsLatestVersionIsAskedAndEveryOtherKeepsTheOrder: the list's latest version of a package is the first
// version its format names that the caller may read in the same package row (formats/huggingface.md R-HF-014, ADR-370); a name the row
// does not hold or the caller may not read passes to the next; the order's choice stands where the format names nothing, names it first,
// or names only what the caller may not read, and for a format without the hook, which is never asked. One question per format and one
// read of the named rows for the page. The format is asked each version with its repository's id, name and class, which a local model's
// latest commit is read by (R-HF-014). Unit tier, in memory, milliseconds.
func TestR_API_029_AFormatThatNamesItsLatestVersionIsAskedAndEveryOtherKeepsTheOrder(t *testing.T) {
	remote := repository.Repository{ID: "3", Name: qr("npm-remote"), Class: repository.Remote, Format: "huggingface"}
	topo := NewTopology([]repository.Repository{remote})
	repo := topo.ID(remote.Name)
	pick := func(id, pkg int64, format, name, version string) latestPick {
		return latestPick{pkgID: pkg, row: q.PackageViewVersionsRow{VersionID: id, Format: format, Name: name, Version: version, RepoID: repo}}
	}
	// What the caller may read of the named versions: hidden is stored but not readable, so the statement returns no row of it.
	readable := map[string]int64{"main-commit": 101, "newest-commit": 102, "fallback": 103}
	asked := 0
	var seen []Version
	adapters := adapterSet{
		"npm": fakeAdapter{},
		"huggingface": namingAdapter{asked: &asked, seen: &seen, named: map[string][]string{
			"acme/branch":    {"main-commit", "newest-commit"},
			"acme/hidden":    {"hidden", "fallback"},
			"acme/none":      {"hidden"},
			"acme/current":   {"zzz", "main-commit"},
			"acme/unheld":    {"not-stored"},
			"acme/unchanged": {},
		}},
	}
	picks := []latestPick{
		pick(1, 11, "huggingface", "acme/branch", "zzz"),
		pick(2, 12, "huggingface", "acme/hidden", "zzz"),
		pick(3, 13, "huggingface", "acme/none", "zzz"),
		pick(4, 14, "huggingface", "acme/current", "zzz"),
		pick(5, 15, "huggingface", "acme/unheld", "zzz"),
		pick(6, 16, "huggingface", "acme/unchanged", "zzz"),
		pick(7, 17, "huggingface", "acme/unasked", "zzz"),
		pick(8, 18, "npm", "left-pad", "1.2.0"),
	}
	reads := 0
	var readPkgs []int64
	var readVersions []string
	read := func(_ context.Context, pkgIDs []int64, versions []string) ([]q.PackageViewVersionsRow, error) {
		reads++
		readPkgs, readVersions = pkgIDs, versions
		var out []q.PackageViewVersionsRow
		for _, p := range picks {
			for _, v := range versions {
				if id, ok := readable[v]; ok && slices.Contains(pkgIDs, p.pkgID) {
					out = append(out, q.PackageViewVersionsRow{VersionID: id*100 + p.row.VersionID, Format: p.row.Format, Name: p.row.Name, Version: v, RepoID: repo})
				}
			}
		}
		return out, nil
	}
	if err := namedLatest(context.Background(), adapters, topo, picks, read); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"acme/branch":    "main-commit", // the first named version the caller may read
		"acme/hidden":    "fallback",    // the first is not readable: the next named one
		"acme/none":      "zzz",         // none readable: the order's choice
		"acme/current":   "zzz",         // the order's choice named first: nothing read for it
		"acme/unheld":    "zzz",         // named but not held
		"acme/unchanged": "zzz",         // named nothing
		"acme/unasked":   "zzz",         // absent from the answer
		"left-pad":       "1.2.0",       // a format without the hook
	}
	for _, p := range picks {
		if p.row.Version != want[p.row.Name] {
			t.Errorf("%s: latest %q, want %q", p.row.Name, p.row.Version, want[p.row.Name])
		}
	}
	if picks[0].row.VersionID != 10101 || picks[1].row.VersionID != 10302 {
		t.Errorf("the named rows' ids: %d, %d; the row read is the one shown", picks[0].row.VersionID, picks[1].row.VersionID)
	}
	for _, v := range seen {
		if v.RepoID != repo || v.Class != repository.Remote || v.Repo != remote.Name.String() {
			t.Errorf("%s was asked with repository %d %q %q, want %d %q %q", v.Package, v.RepoID, v.Class, v.Repo, repo, repository.Remote, remote.Name)
		}
	}
	if asked != 1 || reads != 1 {
		t.Errorf("asked the format %d times, read the rows %d times; want once each for the page", asked, reads)
	}
	if !slices.Equal(readPkgs, []int64{11, 12, 13, 15}) || !slices.Equal(readVersions, []string{"fallback", "hidden", "main-commit", "newest-commit", "not-stored"}) {
		t.Errorf("read packages %v, versions %v", readPkgs, readVersions)
	}

	// A page whose formats name nothing else reads no row.
	reads = 0
	only := []latestPick{pick(8, 18, "npm", "left-pad", "1.2.0"), pick(4, 14, "huggingface", "acme/current", "zzz")}
	if err := namedLatest(context.Background(), adapters, topo, only, read); err != nil || reads != 0 || only[0].row.Version != "1.2.0" {
		t.Errorf("a page without a named version: %v, %d reads, %q", err, reads, only[0].row.Version)
	}
}

// deprecations is a summary that marks the versions it holds deprecated.
type deprecations map[string]bool

func (d deprecations) describe(vs []Version) map[int64]Data {
	out := map[int64]Data{}
	for _, v := range vs {
		if d[v.Version] {
			out[v.ID] = Data{Deprecation: &Deprecation{Message: "use another"}}
		}
	}
	return out
}

// deprecatingAdapter is a format without the hook whose summary marks deprecations; namingDeprecatingAdapter one with it.
type deprecatingAdapter struct {
	fakeAdapter
	deprecated deprecations
}

func (d deprecatingAdapter) Describe(_ context.Context, vs []Version, _ Fields, _ func(string) bool) (map[int64]Data, error) {
	return d.deprecated.describe(vs), nil
}

type namingDeprecatingAdapter struct {
	namingAdapter
	deprecated deprecations
	// described, when set, keeps the versions its summary was asked.
	described *[]Version
}

func (d namingDeprecatingAdapter) Describe(_ context.Context, vs []Version, _ Fields, _ func(string) bool) (map[int64]Data, error) {
	if d.described != nil {
		*d.described = append(*d.described, vs...)
	}
	return d.deprecated.describe(vs), nil
}

// TestR_API_085_ASuggestionIsMarkedByTheLatestVersionItsFormatNames: a package suggestion is marked deprecated by the latest version the
// list and the package's page show, which a format with the hook names itself (namedLatest, ADR-370): a named version that is deprecated
// marks the suggestion although the order's latest is not, and an order's latest that is deprecated marks nothing when the format names a
// version that is not; a format without the hook keeps the order's latest. The format is asked for the latest and for the summary with
// each version's repository id, name and class, as the list asks it, which a local model's latest commit is read by (R-HF-014). Unit
// tier, in memory, microseconds.
func TestR_API_085_ASuggestionIsMarkedByTheLatestVersionItsFormatNames(t *testing.T) {
	local := repository.Repository{ID: "3", Name: qr("hf-local"), Class: repository.Local, Format: "huggingface"}
	topo := NewTopology([]repository.Repository{local})
	repo := topo.ID(local.Name)
	asked := 0
	var seen, described []Version
	adapters := adapterSet{
		"npm": deprecatingAdapter{deprecated: map[string]bool{"1.2.0": true}},
		"huggingface": namingDeprecatingAdapter{
			namingAdapter: namingAdapter{asked: &asked, seen: &seen, named: map[string][]string{"acme/named-deprecated": {"main-a"}, "acme/order-deprecated": {"main-b"}}},
			deprecated:    map[string]bool{"main-a": true, "zzz-b": true},
			described:     &described,
		},
	}
	// The candidates PackageViewLatest reads: the order's latest of each package row.
	rows := []q.PackageViewLatestRow{
		{PackageID: 11, Format: "huggingface", Name: "acme/named-deprecated", RepoID: repo, VersionID: 1, Version: "zzz-a"},
		{PackageID: 12, Format: "huggingface", Name: "acme/order-deprecated", RepoID: repo, VersionID: 2, Version: "zzz-b"},
		{PackageID: 13, Format: "npm", Name: "left-pad", RepoID: repo, VersionID: 3, Version: "1.2.0"},
	}
	named := map[string]int64{"main-a": 101, "main-b": 102}
	read := func(_ context.Context, pkgIDs []int64, versions []string) ([]q.PackageViewVersionsRow, error) {
		var out []q.PackageViewVersionsRow
		for _, r := range rows {
			for _, v := range versions {
				if id, ok := named[v]; ok && slices.Contains(pkgIDs, r.PackageID) && strings.HasSuffix(v, r.Version[len(r.Version)-1:]) {
					out = append(out, q.PackageViewVersionsRow{VersionID: id, Format: r.Format, Name: r.Name, Version: v, RepoID: repo})
				}
			}
		}
		return out, nil
	}
	out := []Suggestion{
		{Format: "huggingface", Key: "acme/named-deprecated", Repo: local.Name},
		{Format: "huggingface", Key: "acme/order-deprecated", Repo: local.Name},
		{Format: "npm", Key: "left-pad", Repo: local.Name},
	}
	if err := markLatestDeprecated(context.Background(), adapters, topo, out, rows, read); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"acme/named-deprecated": true, "acme/order-deprecated": false, "left-pad": true}
	for _, sg := range out {
		if sg.Deprecated != want[sg.Key] {
			t.Errorf("%s: deprecated %v, want %v", sg.Key, sg.Deprecated, want[sg.Key])
		}
	}
	if asked != 1 {
		t.Errorf("the format was asked %d times, want once for the answer", asked)
	}
	if len(seen) != 2 || len(described) != 2 {
		t.Errorf("asked the latest of %d versions and the summary of %d, want 2 each", len(seen), len(described))
	}
	for _, v := range append(seen, described...) {
		if v.RepoID != repo || v.Class != repository.Local || v.Repo != local.Name.String() {
			t.Errorf("%s %s was asked with repository %d %q %q, want %d %q %q", v.Package, v.Version, v.RepoID, v.Class, v.Repo, repo, repository.Local, local.Name)
		}
	}
}
