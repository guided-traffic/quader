package hex

import (
	"context"
	"encoding/hex"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The package screens of the format (R-HEX-023, R-HEX-024): a version row is keyed by the release's version and ordered by Elixir's order
// (R-HEX-003), and described by its row, what the publish read of metadata.config.
//
//	summary  the description, the licenses; the retirement as the version's yank (R-API-085, R-HEX-014)
//	details  + kind "hex-package"; package (name, version, description, app, elixir, buildTools, links, whose addresses the
//	         publisher wrote and nobody checked); dependencies (the requirements in the tarball's order: name, requirement, optional,
//	         app where it is not the name); documentation, whether it is stored; outerChecksum and innerChecksum (details, R-UI-283); the content key, the outer checksum;
//	         whether the release keeps a README; readmeCut, with the README only, where the publish kept its start alone
//	readme   the README of contents.tar.gz (Q-HEX-55): Markdown by its name, else text Quader shows as it is
//
// The README is wiki content (Q-HEX-121, R-AUTHZ-034): the core drops it and HasReadme for a caller who may not read the wiki. The
// documentation tarball is a file of the release, read with the artifacts (Q-HEX-66).

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions as Elixir's Version.compare (R-HEX-003); a string that is no version sorts before every version, and two that
// compare equal (build metadata alone) by their text.
func (viewAdapter) Compare(a, b string) int {
	va, ea := hexver.Parse(a)
	vb, eb := hexver.Parse(b)
	switch {
	case ea != nil && eb != nil:
		return compareText(a, b)
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	if c := hexver.Compare(va, vb); c != 0 {
		return c
	}
	return compareText(a, b)
}

func compareText(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// SortKey is the stored key of a version: Elixir's order (hexver.Precedence); a string that is no version sorts by its text before
// every version.
func (viewAdapter) SortKey(v string) []byte {
	pv, err := hexver.Parse(v)
	if err != nil {
		return versionkey.Of(nil, false, v)
	}
	return versionkey.Of(hexver.Precedence(pv), true, v)
}

// Prerelease reports a version with a pre-release (R-HEX-003).
func (viewAdapter) Prerelease(v string) bool {
	pv, err := hexver.Parse(v)
	return err == nil && pv.IsPreRelease()
}

// Stored lists the versions a local repository serves of a package: those with a live tarball, the newest publish first.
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

// Withheld names none: a release the format does not serve has no live tarball.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions whose description contains the text in any case (R-HEX-024, R-API-062); a package names no keywords, so a
// keyword finds none.
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if f.Text == "" || len(f.Repos) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewFind(ctx, f.Repos, f.Text, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// Describe reads what the screens show of versions (the table at the top of this file) in one statement, for a local's and a remote's
// version alike. A version without a row (a virtual's) describes nothing.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	ids := make([]int64, 0, len(vs))
	for _, v := range vs {
		if v.Repo.Class != formats.Virtual {
			ids = append(ids, int64(v.ID))
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	rs, err := st.ViewVersions(ctx, ids, want.Has(formats.ViewDetails|formats.ViewReadme))
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		out[formats.VersionID(r.ID)] = describe(r, want)
	}
	return out, nil
}

// The members of a version's metadata (R-HEX-024).
const (
	memberKind          = "kind"
	memberPackage       = "package"
	memberDependencies  = "dependencies"
	memberDocumentation = "documentation"
	memberOuterChecksum = "outerChecksum"
	memberInnerChecksum = "innerChecksum"
	memberReadmeCut     = "readmeCut"
	viewPackage         = "hex-package"
)

// packageView is the member package: the release as its metadata.config names it.
type packageView struct {
	Name        string      `json:"name"`
	Version     string      `json:"version"`
	Description string      `json:"description,omitempty"`
	App         string      `json:"app,omitempty"`
	Elixir      string      `json:"elixir,omitempty"`
	BuildTools  []string    `json:"buildTools,omitempty"`
	Links       []rows.Link `json:"links,omitempty"`
}

// describe is what the screens show of one version from its row.
func describe(r rows.ViewVersion, want formats.ViewFields) formats.ViewData {
	d := formats.ViewData{Description: r.Meta.Description, Licenses: r.Meta.Licenses}
	if r.Retired != nil {
		d.Yanked = &formats.Yank{Reason: yankText(*r.Retired)}
	}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	d.HasReadme = r.Readme.Name != ""
	if d.HasReadme && want.Has(formats.ViewReadme) {
		d.Readme, d.ReadmeFile, d.ReadmeText = strings.ToValidUTF8(string(r.Readme.Text), ""), r.Readme.Name, !markdownName(r.Readme.Name)
	}
	// Every package is compiled where it is used, by its own build file (R-UI-221).
	d.Runs = []formats.Run{{Kind: formats.RunBuildFile, Names: r.Meta.BuildTools}}
	outer := hex.EncodeToString(r.OuterChecksum[:])
	d.ContentKey = "sha256 " + outer
	deps := make([]rows.Requirement, len(r.Requirements))
	for i, q := range r.Requirements {
		q.App, q.Unknown = appOf(q), nil
		deps[i] = q
	}
	d.Metadata = map[string]any{
		memberKind: viewPackage,
		memberPackage: packageView{
			Name: r.Name, Version: r.Version, Description: r.Meta.Description, App: r.Meta.App, Elixir: r.Meta.Elixir,
			BuildTools: r.Meta.BuildTools, Links: r.Meta.Links,
		},
		memberDependencies:  deps,
		memberDocumentation: r.HasDocs,
		memberOuterChecksum: outer,
		memberInnerChecksum: hex.EncodeToString(r.InnerChecksum[:]),
	}
	if d.Readme != "" && r.Readme.Cut {
		d.Metadata[memberReadmeCut] = true
	}
	return d
}

// markdownName reports a README Quader renders as Markdown: README.md and README.markdown in any case (Q-HEX-55); any other is text.
func markdownName(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".md" || ext == ".markdown"
}
