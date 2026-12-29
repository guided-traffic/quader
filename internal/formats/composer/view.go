package composer

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/entry"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

// The package screens of the format (R-COMPOSER-025): a version row is keyed by its version as uploaded and ordered by Composer's order
// of the normalized versions (R-COMPOSER-004), and described by its row's entry (a local's members of composer.json, a remote's entry as
// its upstream wrote it) and the README its upload or fill read out of its archive.
//
//	summary  the description and the keywords; the abandoned package's deprecation with its replacement (R-COMPOSER-012)
//	details  + the licenses; kind "composer-package"; package (name, version, type, released, the PHP it needs, homepage, support
//	         links, authors; the branch of a dev version); dependencies (require and require-dev, each name with its constraint, the
//	         platform packages marked); provides, replaces and conflicts (name and constraint); suggests (name and why); reference and
//	         shasum (details by R-UI-283)
//	         and whether there is a README
//	readme   + the README's text and its file's name, cut at 64 KiB

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by their sort keys (semver.Key): Composer's order of the normalized versions, a dev- branch below every numbered
// version, the version as written breaking a tie, and a string that is no version before every version.
func (viewAdapter) Compare(a, b string) int { return bytes.Compare(semver.Key(a), semver.Key(b)) }

// SortKey is the stored key of a version (semver.Key).
func (viewAdapter) SortKey(v string) []byte { return semver.Key(v) }

// Prerelease reports a version of a stability below stable, which Composer's minimum-stability passes over by default: RC, beta, alpha
// and dev (R-COMPOSER-004, R-COMPOSER-027).
func (viewAdapter) Prerelease(v string) bool {
	if _, err := semver.Normalize(v); err != nil {
		return false
	}
	return semver.ParseStability(v) != semver.Stable
}

// Stored lists the versions a local or a remote repository holds of a package: its live versions, the newest upload or fill first.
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

// Find returns the versions whose description contains the text or whose keywords hold the keyword (R-COMPOSER-025, R-API-062): the
// attributes the version's upload, fill or copy wrote from its entry.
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

// Describe reads what the screens show of versions (the table at the top of this file): the rows in one statement, with the
// README's text for the version's page, and the abandoned marks in another. A version without a live row describes nothing but its
// package's mark.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	if len(vs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(vs))
	for _, v := range vs {
		if v.Repo.Class != formats.Virtual {
			ids = append(ids, int64(v.ID))
		}
	}
	rs, err := st.ViewVersions(ctx, ids, want.Has(formats.ViewDetails) && want.Has(formats.ViewReadme))
	if err != nil {
		return nil, err
	}
	byID := make(map[formats.VersionID]rows.ViewVersion, len(rs))
	for _, r := range rs {
		byID[formats.VersionID(r.ID)] = r
	}
	marks, err := abandonedMarks(ctx, st, vs, want)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		r, ok := byID[v.ID]
		mark, abandoned := marks[rows.PackageKey{RepoID: v.Repo.ID, Name: v.Package}]
		if !ok && !abandoned {
			continue
		}
		d := formats.ViewData{}
		if ok {
			d = describe(v, r, want)
		}
		if abandoned {
			d.Deprecation = heldDeprecation(mark)
		}
		out[v.ID] = d
	}
	return out, nil
}

// abandonedMarks reads the abandoned marks of the versions' packages (R-COMPOSER-012), with the summary.
func abandonedMarks(ctx context.Context, st Store, vs []formats.ViewVersion, want formats.ViewFields) (map[rows.PackageKey]rows.Abandoned, error) {
	if !want.Has(formats.ViewSummary) {
		return nil, nil
	}
	seen := map[rows.PackageKey]bool{}
	var keys []rows.PackageKey
	for _, v := range vs {
		if k := (rows.PackageKey{RepoID: v.Repo.ID, Name: v.Package}); v.Repo.Class != formats.Virtual && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	return st.AbandonedOf(ctx, keys)
}

// The members of a version's metadata (R-COMPOSER-025).
const (
	memberKind         = "kind"
	memberPackage      = "package"
	memberDependencies = "dependencies"
	memberProvides     = "provides"
	memberReplaces     = "replaces"
	memberConflicts    = "conflicts"
	memberSuggests     = "suggests"
	memberReference    = "reference"
	memberShasum       = "shasum"
	kindPackage        = "composer-package"
)

// packageView is the member package: the version as its entry names it.
type packageView struct {
	Name     string        `json:"name"`
	Version  string        `json:"version"`
	Type     string        `json:"type,omitempty"`
	Released string        `json:"released,omitempty"`
	PHP      string        `json:"php,omitempty"`
	Homepage string        `json:"homepage,omitempty"`
	Branch   string        `json:"branch,omitempty"`
	Support  []supportView `json:"support,omitempty"`
	Authors  []authorView  `json:"authors,omitempty"`
}

type supportView struct {
	Channel string `json:"channel"`
	URL     string `json:"url"`
}

type authorView struct {
	Name     string `json:"name,omitempty"`
	Email    string `json:"email,omitempty"`
	Homepage string `json:"homepage,omitempty"`
	Role     string `json:"role,omitempty"`
}

// dependencyView is one link of require or require-dev; a platform package (php, ext-…) is held by no repository.
type dependencyView struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint"`
	Kind       string `json:"kind"`
	Platform   bool   `json:"platform"`
}

// linkView is one link of provide, replace or conflict.
type linkView struct {
	Name       string `json:"name"`
	Constraint string `json:"constraint"`
}

// suggestView is one member of suggest.
type suggestView struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// describe is what the screens show of one version from its row.
func describe(v formats.ViewVersion, r rows.ViewVersion, want formats.ViewFields) formats.ViewData {
	fx := entry.ReadFacts(r.Entry)
	d := formats.ViewData{Description: fx.Description, Keywords: fx.Keywords}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	d.Licenses, d.HasReadme = fx.Licenses, r.HasReadme
	d.Metadata, d.Runs = metadataOf(v, r, fx), runsOf(fx.Type)
	if want.Has(formats.ViewReadme) && r.HasReadme {
		d.Readme, d.ReadmeFile, d.ReadmeText = string(r.Readme.Text), r.Readme.File, !markdownFile(r.Readme.File)
	}
	return d
}

// The types of a package whose code runs inside Composer: a plugin, and Composer 1's name for one, which Composer still loads.
const (
	typePlugin    = "composer-plugin"
	typeInstaller = "composer-installer"
)

// runsOf is what the version runs on the machine that installs it (R-UI-221): a plugin's code, by the package's type, which Composer
// reads in any case. Composer runs no script of any other package.
func runsOf(packageType string) []formats.Run {
	switch strings.ToLower(packageType) {
	case typePlugin, typeInstaller:
		return []formats.Run{{Kind: formats.RunPlugin}}
	}
	return []formats.Run{}
}

// metadataOf is the format's metadata of a version (the table at the top of this file).
func metadataOf(v formats.ViewVersion, r rows.ViewVersion, fx entry.Facts) map[string]any {
	p := packageView{Name: v.Package, Version: v.Version, Type: fx.Type, Released: fx.Time, Homepage: fx.Homepage}
	if semver.ParseStability(v.Version) == semver.Dev {
		p.Branch = branchOf(v.Version)
	}
	for _, s := range fx.Support {
		p.Support = append(p.Support, supportView{Channel: s.Key, URL: s.Value})
	}
	for _, au := range fx.Authors {
		p.Authors = append(p.Authors, authorView(au))
	}
	deps := make([]dependencyView, 0, len(fx.Require)+len(fx.RequireDev))
	for _, l := range fx.Require {
		if strings.EqualFold(l.Key, "php") {
			p.PHP = l.Value
		}
		deps = append(deps, dependencyView{Name: l.Key, Constraint: l.Value, Kind: "require", Platform: entry.IsPlatform(l.Key)})
	}
	for _, l := range fx.RequireDev {
		deps = append(deps, dependencyView{Name: l.Key, Constraint: l.Value, Kind: "require-dev", Platform: entry.IsPlatform(l.Key)})
	}
	shasum := hex.EncodeToString(r.SHA1[:])
	reference := fx.Reference
	if reference == "" {
		reference = shasum // a local's reference is its archive's SHA-1 (R-COMPOSER-006)
	}
	md := map[string]any{
		memberKind: kindPackage, memberPackage: p, memberDependencies: deps,
		memberProvides: links(fx.Provide), memberReplaces: links(fx.Replace), memberConflicts: links(fx.Conflict),
		memberSuggests: suggests(fx.Suggest), memberReference: reference, memberShasum: shasum,
	}
	return md
}

func links(ps []entry.Pair) []linkView {
	out := make([]linkView, 0, len(ps))
	for _, l := range ps {
		out = append(out, linkView{Name: l.Key, Constraint: l.Value})
	}
	return out
}

func suggests(ps []entry.Pair) []suggestView {
	out := make([]suggestView, 0, len(ps))
	for _, s := range ps {
		out = append(out, suggestView{Name: s.Key, Reason: s.Value})
	}
	return out
}

// markdownFile reports a README the screens render as Markdown: README.md and a named file of .md, .markdown or .mdown; any other is
// shown as text.
func markdownFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown", ".mdown":
		return true
	}
	return false
}

// versionAttributes are the generic attributes of a version the description search reads (Find): the entry's description and keywords,
// nil for an entry with neither. A NUL character, which a JSON text in the database may not hold, is left out of each.
func versionAttributes(raw []byte) json.RawMessage {
	fx := entry.ReadFacts(raw)
	clean := func(s string) string { return strings.ReplaceAll(s, "\x00", "") }
	var keywords []string
	for _, k := range fx.Keywords {
		if k = clean(k); k != "" {
			keywords = append(keywords, k)
		}
	}
	desc := clean(fx.Description)
	if desc == "" && len(keywords) == 0 {
		return nil
	}
	b, err := json.Marshal(struct {
		Description string   `json:"description,omitempty"`
		Keywords    []string `json:"keywords,omitempty"`
	}{desc, keywords})
	if err != nil {
		return nil
	}
	return b
}
