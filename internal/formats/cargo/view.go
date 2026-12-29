package cargo

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/index"
	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// The package screens of the format (R-CARGO-023, R-CARGO-024): a version row is keyed by its version as published and ordered by SemVer
// precedence (R-CARGO-005), and described by its row: the facts its publish sent or a remote read of its .crate (rows.Facts), its
// index line and its README.
//
//	summary  the description and the keywords; the yank with its reason (R-CARGO-012)
//	details  + the license; kind "cargo-crate"; crate (name as spelled, version, rustVersion, links, licenseFile, authors, categories,
//	         homepage, documentation, repository); dependencies (each as the line names it: name, package of a renamed one, req, kind,
//	         optional, defaultFeatures, features, target, registry), normal, build and dev alike; features (each name and what it
//	         enables, by name); checksum (the line's cksum, a detail by R-UI-283); yankedUpstream (a remote's yank, which its upstream
//	         made); readmeCut; what a build of a dependent runs of it (runsOf); whether there is a README; the content key (the checksum) and, for a remote's crate that was not read, incomplete
//	readme   + the README's text and its file's name

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by SemVer precedence (R-CARGO-005); a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int { return semver.CompareStrings(a, b) }

// SortKey is the stored key of a version (semver.Key).
func (viewAdapter) SortKey(v string) []byte { return semver.Key(v) }

// Prerelease reports a SemVer pre-release, which Cargo's resolution passes over unless a requirement names one (R-CARGO-005).
func (viewAdapter) Prerelease(v string) bool {
	p, err := semver.Parse(v)
	return err == nil && p.Pre != ""
}

// Stored lists the versions a local or a remote repository holds of a crate: its live versions, the newest first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class == formats.Virtual || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live row.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions whose publish's description contains the text or whose keywords hold the keyword (R-CARGO-023, R-API-062).
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if (f.Text == "") == (f.Keyword == "") || len(f.Repos) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewFind(ctx, f.Repos, f.Text, f.Keyword, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// Describe reads what the screens show of versions (the table at the top of this file) in one statement: the line with the details and
// the README's text for the version's page. A version without a live row describes nothing; facts that do not parse describe the rest.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	if len(vs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	class := make(map[formats.VersionID]formats.Class, len(vs))
	for i, v := range vs {
		ids[i], class[v.ID] = int64(v.ID), v.Repo.Class
	}
	details := want.Has(formats.ViewDetails)
	rs, err := st.ViewVersions(ctx, ids, details, details && want.Has(formats.ViewReadme))
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		id := formats.VersionID(r.ID)
		out[id] = describe(r, class[id], want)
	}
	return out, nil
}

// The members of a version's metadata (R-CARGO-024).
const (
	memberKind           = "kind"
	memberCrate          = "crate"
	memberDependencies   = "dependencies"
	memberFeatures       = "features"
	memberChecksum       = "checksum"
	memberYankedUpstream = "yankedUpstream"
	memberReadmeCut      = "readmeCut"
	kindCrate            = "cargo-crate"
)

// crateView is the member crate: the crate as its publish named it.
type crateView struct {
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	RustVersion   string   `json:"rustVersion,omitempty"`
	Links         string   `json:"links,omitempty"`
	LicenseFile   string   `json:"licenseFile,omitempty"`
	Authors       []string `json:"authors,omitempty"`
	Categories    []string `json:"categories,omitempty"`
	Homepage      string   `json:"homepage,omitempty"`
	Documentation string   `json:"documentation,omitempty"`
	Repository    string   `json:"repository,omitempty"`
}

// dependencyView is one dependency of the member dependencies, as the line names it.
type dependencyView struct {
	Name            string   `json:"name"`
	Package         string   `json:"package,omitempty"`
	Req             string   `json:"req"`
	Kind            string   `json:"kind"`
	Optional        bool     `json:"optional"`
	DefaultFeatures bool     `json:"defaultFeatures"`
	Features        []string `json:"features"`
	Target          string   `json:"target,omitempty"`
	Registry        string   `json:"registry,omitempty"`
}

// featureView is one feature of the member features: its name and the features and dependencies it enables.
type featureView struct {
	Name    string   `json:"name"`
	Enables []string `json:"enables"`
}

// describe is what the screens show of one version from its row.
func describe(r rows.ViewVersion, class formats.Class, want formats.ViewFields) formats.ViewData {
	var fx rows.Facts
	_ = json.Unmarshal(r.Facts, &fx) // facts that do not parse describe nothing of the publish
	d := formats.ViewData{Description: fx.Description, Keywords: fx.Keywords}
	if r.Yanked {
		d.Yanked = &formats.Yank{Reason: r.YankReason}
	}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	if fx.License != "" {
		d.Licenses = []string{fx.License}
	}
	md := map[string]any{
		memberKind: kindCrate,
		memberCrate: crateView{
			Name: fx.Name, Version: fx.Version, RustVersion: fx.RustVersion, Links: fx.Links, LicenseFile: fx.LicenseFile,
			Authors: fx.Authors, Categories: fx.Categories, Homepage: fx.Homepage, Documentation: fx.Documentation, Repository: fx.Repository,
		},
	}
	if l, err := index.ParseLine(r.Line); err == nil {
		md[memberDependencies], md[memberFeatures] = dependenciesOf(l), featuresOf(l)
		if l.Cksum != "" {
			md[memberChecksum] = l.Cksum
			d.ContentKey = contentKey(l.Cksum)
		}
	}
	// A remote's crate that was not read is described by its line alone: the README, the license and the rest are another copy's of the same
	// checksum to give (ADR-805).
	d.Incomplete = fx.Unread
	d.Runs = runsOf(fx)
	if r.Yanked && class == formats.Remote {
		md[memberYankedUpstream] = true
	}
	if r.Readme.Cut {
		md[memberReadmeCut] = true
	}
	d.Metadata, d.HasReadme = md, r.HasReadme
	if want.Has(formats.ViewReadme) && r.HasReadme {
		d.Readme, d.ReadmeFile = string(r.Readme.Text), fx.ReadmeFile
	}
	return d
}

// runsOf is what a build of a project that depends on the crate runs of it (R-CARGO-023, Q-CARGO-8430): its build script and, for a
// procedural macro, the crate itself. nil for a crate that was not read.
func runsOf(fx rows.Facts) []formats.Run {
	if fx.BuildScripts == nil {
		return nil
	}
	runs := []formats.Run{}
	if len(fx.BuildScripts) > 0 {
		runs = append(runs, formats.Run{Kind: formats.RunBuildScript, Names: fx.BuildScripts})
	}
	if fx.ProcMacro {
		runs = append(runs, formats.Run{Kind: formats.RunProcMacro})
	}
	return runs
}

// contentKey names a crate's content (formats.ViewData.ContentKey, R-CARGO-023): the SHA-256 of its .crate the line names, so a local
// publish of the same archive lends its README and license to a remote's copy, whatever registry each was read from.
func contentKey(cksum string) string { return "cksum " + cksum }

// dependenciesOf is the member dependencies: every dependency of the line in its order, a missing kind read as normal.
func dependenciesOf(l index.Line) []dependencyView {
	out := make([]dependencyView, 0, len(l.Deps))
	for _, dep := range l.Deps {
		v := dependencyView{
			Name: dep.Name, Package: dep.Package, Req: dep.Req, Kind: dep.Kind, Optional: dep.Optional, DefaultFeatures: dep.DefaultFeatures,
			Features: dep.Features, Registry: dep.Registry,
		}
		if v.Kind == "" {
			v.Kind = "normal"
		}
		if v.Features == nil {
			v.Features = []string{}
		}
		if dep.Target != nil {
			v.Target = *dep.Target
		}
		out = append(out, v)
	}
	return out
}

// featuresOf is the member features: the line's features and those of its features2, which an upstream such as crates.io keeps apart
// for the extended syntax (R-CARGO-006), by name.
func featuresOf(l index.Line) []featureView {
	all := make(map[string][]string, len(l.Features)+len(l.Features2))
	for _, m := range []map[string][]string{l.Features, l.Features2} {
		for name, enables := range m {
			all[name] = append(all[name], enables...)
		}
	}
	out := make([]featureView, 0, len(all))
	for _, name := range slices.Sorted(maps.Keys(all)) {
		enables := all[name]
		if enables == nil {
			enables = []string{}
		}
		out = append(out, featureView{Name: name, Enables: enables})
	}
	return out
}
