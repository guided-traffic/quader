package gomod

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

// The package screens of the format (R-GO-009, R-GO-019, R-GO-020): a version row is keyed by its canonical version and ordered by
// semantic version precedence (R-GO-004), and described by the facts of its go.mod (rows.Facts) and its module's README:
//
//	summary  the module's deprecation and the version's retraction, both read from the newest version the repository holds (Q-GO-21,
//	         R-GO-009): a deprecation of the whole module with the `Deprecated:` text, a retraction as the version's yank with its rationale
//	         (Q-GO-29)
//	details  + kind "go-module", module (path, version, go, toolchain), requires, hashes (the two h1: lines of go.sum, a detail by
//	         R-UI-283), retractedBy, checksumDatabase (R-GO-012's state and the database's name, where the store keeps a record),
//	         readmeCut; whether there is a README
//	readme   + the README's text and its file's name

// Facts is the part of the data port (Store) the screens and the dependencies read and write (R-GO-019, R-GO-020).
type Facts interface {
	// PutVersionFacts writes, in tx, the rows of who depends on what (package_dependencies) of a version from the JSON of its facts.
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID int64, facts []byte) error
	// ViewVersions reads what the screens show of versions, the README's text only when readme is set; a version without attributes is
	// absent.
	ViewVersions(ctx context.Context, versionIDs []int64, readme bool) (map[int64]rows.ViewVersion, error)
	// ViewMarks reads the retractions and the deprecation of every stored version of the modules the given versions belong to.
	ViewMarks(ctx context.Context, versionIDs []int64) ([]rows.Mark, error)
	// ViewDeprecated returns at most limit stored versions of the repositories (qualified names) whose own go.mod deprecates the module.
	ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error)
}

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var (
	_ formats.ViewAdapter       = viewAdapter{}
	_ formats.DeprecationFinder = (*Format)(nil)
)

// Compare orders versions by semantic version precedence (R-GO-004).
func (viewAdapter) Compare(a, b string) int { return version.Compare(a, b) }

// SortKey is the stored key of a version (version.SortKey).
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is true for a pre-release and for a pseudo-version, which the go command passes over for a release (R-GO-004, Q-GO-6).
func (viewAdapter) Prerelease(v string) bool {
	return version.Canonical(v) && (version.IsPrerelease(v) || version.IsPseudo(v))
}

// Stored lists the versions a local repository serves of a module: those with a live row, the newest publish first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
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

// Find has nothing to search beyond the module path: a go.mod has no description and no keywords.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe reads the marks of the versions' modules in one statement, and with the details the versions' facts and README in a second
// (the table at the top of this file). A version whose attributes are no facts of a go.mod has no details.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, visible func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	if len(vs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	for i, v := range vs {
		ids[i] = int64(v.ID)
	}
	ms, err := st.ViewMarks(ctx, ids)
	if err != nil {
		return nil, err
	}
	marked := marksOf(ms, visible)
	var details map[int64]rows.ViewVersion
	if want.Has(formats.ViewDetails) {
		if details, err = st.ViewVersions(ctx, ids, want.Has(formats.ViewReadme)); err != nil {
			return nil, err
		}
	}
	for _, v := range vs {
		m := marked[int64(v.ID)]
		d := formats.ViewData{Deprecation: m.deprecation, Yanked: m.yank}
		if r, ok := details[int64(v.ID)]; ok {
			describeVersion(&d, r, m, want)
		}
		out[v.ID] = d
	}
	return out, nil
}

// DeprecatedVersions returns the stored versions of the repositories whose own go.mod deprecates the module (R-API-085): the newest
// version of a module decides its deprecation (Q-GO-29), and the package list's filter keeps a package whose latest visible version is
// among them.
func (*Format) DeprecatedVersions(ctx context.Context, ports formats.DataPorts, repos []string, limit int) ([]formats.VersionID, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewDeprecated(ctx, repos, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// The members of a version's metadata (R-GO-019).
const (
	memberKind        = "kind"
	memberModule      = "module"
	memberRequires    = "requires"
	memberHashes      = "hashes"
	memberRetractedBy = "retractedBy"
	memberSumDB       = "checksumDatabase"
	memberReadmeCut   = "readmeCut"
	kindModule        = "go-module"
)

// moduleView is the member module: the module path, the version and the go and toolchain lines of its go.mod.
type moduleView struct {
	Path      string `json:"path"`
	Version   string `json:"version"`
	Go        string `json:"go,omitempty"`
	Toolchain string `json:"toolchain,omitempty"`
}

// hashesView is the member hashes: the h1: lines of go.sum of the version's files and of its go.mod.
type hashesView struct {
	Zip string `json:"zip"`
	Mod string `json:"mod"`
}

// sumView is the member checksumDatabase: the version's state (R-GO-012) and the name of the database that gave it, "" for a version
// looked up in none. The name only: a database named by its key is that key in the store (Q-GO-23370), and no reader recognises a key.
type sumView struct {
	State string `json:"state"`
	Name  string `json:"name,omitempty"`
}

// describeVersion adds the details of a version from its facts and its README; facts that are no go.mod's add nothing.
func describeVersion(d *formats.ViewData, r rows.ViewVersion, m mark, want formats.ViewFields) {
	var fx rows.Facts
	if json.Unmarshal(r.Facts, &fx) != nil || fx.Module == "" {
		return
	}
	requires := fx.Requires
	if requires == nil {
		requires = []rows.Require{}
	}
	md := map[string]any{
		memberKind:     kindModule,
		memberModule:   moduleView{Path: fx.Module, Version: fx.Version, Go: fx.Go, Toolchain: fx.Toolchain},
		memberRequires: requires,
		memberHashes:   hashesView{Zip: fx.ZipHash, Mod: fx.ModHash},
	}
	if m.retractedBy != "" {
		md[memberRetractedBy] = m.retractedBy
	}
	if r.SumDB != "" {
		md[memberSumDB] = sumView{State: r.SumDB, Name: databaseName(r.SumDatabase)}
	}
	if r.Readme.Cut {
		md[memberReadmeCut] = true
	}
	d.Metadata = md
	d.HasReadme = r.Readme.Name != ""
	if want.Has(formats.ViewReadme) && d.HasReadme {
		d.Readme, d.ReadmeFile = string(r.Readme.Text), r.Readme.Name
	}
}

// mark is what the newest version of a module says of one of its versions.
type mark struct {
	deprecation *formats.Deprecation
	yank        *formats.Yank
	// retractedBy is the version whose go.mod retracts this one, "" when none does.
	retractedBy string
}

// marksOf reads the marks of every version of ms by the version: the newest version of each module the caller may read (by the rule
// of @latest, Q-GO-6, which the go command reads retractions and deprecations from) decides whether the module is deprecated and which
// of its versions are retracted (Q-GO-21, Q-GO-29). A version the caller may not read decides nothing.
func marksOf(ms []rows.Mark, visible func(string) bool) map[int64]mark {
	byPackage := map[int64][]rows.Mark{}
	for _, m := range ms {
		byPackage[m.PackageID] = append(byPackage[m.PackageID], m)
	}
	out := make(map[int64]mark, len(ms))
	for _, group := range byPackage {
		candidates := make([]string, 0, len(group))
		at := map[string]rows.Mark{}
		for _, m := range group {
			if version.Canonical(m.Version) && (visible == nil || visible(m.Version)) {
				candidates = append(candidates, m.Version)
				at[m.Version] = m
			}
		}
		newest, ok := latestOf(candidates)
		if !ok {
			continue
		}
		decider := at[newest]
		var dep *formats.Deprecation
		if decider.Deprecated != "" {
			dep = &formats.Deprecation{Package: true, Message: cut(decider.Deprecated, formats.MaxDeprecationMessage)}
		}
		for _, m := range group {
			k := mark{deprecation: dep}
			if r, ok := retraction(decider.Retracts, m.Version); ok {
				k.yank, k.retractedBy = &formats.Yank{Reason: cut(r.Rationale, formats.MaxYankReason)}, decider.Version
			}
			out[m.VersionID] = k
		}
	}
	return out
}

// retraction returns the first retract line whose interval holds v.
func retraction(rs []rows.Retract, v string) (rows.Retract, bool) {
	if !version.Canonical(v) {
		return rows.Retract{}, false
	}
	for _, r := range rs {
		if version.Canonical(r.Low) && version.Canonical(r.High) && version.Compare(r.Low, v) <= 0 && version.Compare(v, r.High) <= 0 {
			return r, true
		}
	}
	return rows.Retract{}, false
}

// cut shortens a text to at most n characters.
func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
