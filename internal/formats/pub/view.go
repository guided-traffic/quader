package pub

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// The package screens of the format (R-PUB-026, R-PUB-021): a version row is keyed by its version as written and ordered by pub's order
// (R-PUB-003), and described by its row: the pubspec as the listing carries it, the texts kept of its archive (Q-PUB-34), its retraction
// and its package's discontinuation (R-PUB-012), which the platform keeps no state of its own for.
//
//	summary  the description and the topics; the retraction as the version's yank, the discontinuation as the package's deprecation with
//	         its replacement
//	details  + kind "pub-package"; package (name, version, homepage, repository, issue tracker, documentation, the Dart SDK's and
//	         Flutter's constraints); dependencies (dependencies and dev_dependencies in the pubspec's order, each with its source:
//	         hosted with its constraint and another hosted URL where it names one, git, path or sdk); sha256 (a detail, R-UI-283);
//	         whether the archive kept a README; the content key, the archive's SHA-256
//	facts    + changelog and license, each with its file's name, its text as kept and whether it was cut
//	readme   + the README's text and its file's name: wiki content (authorization.md R-AUTHZ-034), which the core withholds from a
//	         caller who may not read the wiki

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// viewStore is the part of the data port the screens, the search and the dependencies read and write through (internal/formatdata/pub).
type viewStore interface {
	// ViewVersions reads the live rows of versions by their generic ids and names' folds with their packages' discontinuation, and with texts the README,
	// the CHANGELOG and the license file kept of each archive; a version without a live row is absent.
	ViewVersions(ctx context.Context, keys []rows.VersionKey, texts bool) ([]rows.ViewVersion, error)
	// ViewFind returns at most limit ids of live versions of the repositories (by key) whose description contains text in any case or
	// whose topics hold topic; one of the two is set.
	ViewFind(ctx context.Context, repos []string, text, topic string, limit int) ([]int64, error)
	// PutVersionFacts writes the dependencies of the generic version from its pubspec in tx (R-API-086).
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID int64, pubspec []byte) error
}

// Compare orders versions by pub's order (pubver.Compare); a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int { return pubver.CompareStrings(a, b) }

// SortKey is the stored key of a version (pubver.Key).
func (viewAdapter) SortKey(v string) []byte { return pubver.Key(v) }

// Prerelease reports a version with a pre-release, which a resolution passes over while a release fits (R-PUB-003).
func (viewAdapter) Prerelease(v string) bool {
	p, err := pubver.Parse(v)
	return err == nil && p.IsPreRelease()
}

// Stored lists the versions a local repository serves of a package: the live ones, the newest publish first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, names.Fold(q.Package), q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live archive.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions whose description contains the text or whose topics hold the keyword (R-PUB-026, R-API-062): the attributes
// the version's publish or fill wrote from its pubspec. The README is wiki content and is never searched here (Q-API-570).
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

// Describe reads what the screens show of versions (the table at the top of this file) in one statement, the texts only for what the
// version's page reads. A version without a live row (a virtual's, a remote's archive Quader did not read, Q-PUB-41) describes nothing.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	keys := make([]rows.VersionKey, 0, len(vs))
	for _, v := range vs {
		if v.Repo.Class != formats.Virtual {
			keys = append(keys, rows.VersionKey{ID: int64(v.ID), Fold: names.Fold(v.Package)})
		}
	}
	if len(keys) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	texts := want.Has(formats.ViewDetails) && (want.Has(formats.ViewFacts) || want.Has(formats.ViewReadme))
	rs, err := st.ViewVersions(ctx, keys, texts)
	if err != nil {
		return nil, err
	}
	byID := make(map[formats.VersionID]rows.ViewVersion, len(rs))
	for _, r := range rs {
		byID[formats.VersionID(r.ID)] = r
	}
	for _, v := range vs {
		if r, ok := byID[v.ID]; ok {
			out[v.ID] = describe(r, want)
		}
	}
	return out, nil
}

// heldYank is a version's retraction as the screens mark it (R-PUB-012, R-API-085): the reason the retraction keeps; nil for a version
// that is not retracted.
func heldYank(retracted bool, reason string) *formats.Yank {
	if !retracted {
		return nil
	}
	return &formats.Yank{Reason: reason}
}

// heldDiscontinuation is a package's discontinuation as the screens mark every version of it (R-PUB-012, R-API-085): the package as a
// whole, with the package its listing names as the replacement; nil for a package that is not discontinued.
func heldDiscontinuation(p rows.Package) *formats.Deprecation {
	if !p.Discontinued {
		return nil
	}
	d := &formats.Deprecation{Package: true}
	if p.ReplacedBy != "" {
		d.Alternate = &formats.DeprecationAlternate{Package: p.ReplacedBy}
	}
	return d
}

// The members of a version's metadata (R-PUB-026).
const (
	memberKind         = "kind"
	memberPackage      = "package"
	memberDependencies = "dependencies"
	memberChangelog    = "changelog"
	memberLicense      = "license"
	memberSHA256       = "sha256"
	memberReadmeCut    = "readmeCut"
	kindPackage        = "pub-package"
	// The kinds of a dependency: the pubspec's two lists.
	kindDependencies    = "dependencies"
	kindDevDependencies = "dev_dependencies"
)

// packageView is the member package: the version as its pubspec names it.
type packageView struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Homepage      string `json:"homepage,omitempty"`
	Repository    string `json:"repository,omitempty"`
	IssueTracker  string `json:"issueTracker,omitempty"`
	Documentation string `json:"documentation,omitempty"`
	SDK           string `json:"sdk,omitempty"`
	Flutter       string `json:"flutter,omitempty"`
}

// dependencyView is one member of dependencies or dev_dependencies with its source (pubspec.Dependency): only a hosted one without a
// URL of its own names a package of the repository.
type dependencyView struct {
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Source     string `json:"source"`
	Constraint string `json:"constraint,omitempty"`
	Hosted     string `json:"hosted,omitempty"`
	URL        string `json:"url,omitempty"`
	Ref        string `json:"ref,omitempty"`
	Path       string `json:"path,omitempty"`
	SDK        string `json:"sdk,omitempty"`
}

// textView is a text kept of the archive: the file's name, the text as kept and whether it was cut at 512 KiB (Q-PUB-34).
type textView struct {
	File string `json:"file"`
	Text string `json:"text"`
	Size int64  `json:"size"`
	Cut  bool   `json:"cut,omitempty"`
}

// describe is what the screens show of one version from its row.
func describe(r rows.ViewVersion, want formats.ViewFields) formats.ViewData {
	fx := pubspec.ReadFacts(r.Pubspec)
	d := formats.ViewData{
		Description: fx.Description, Keywords: fx.Topics, Yanked: heldYank(r.Retracted, r.RetractReason),
		Deprecation: heldDiscontinuation(r.Package),
	}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	sum := hex.EncodeToString(r.SHA256[:])
	d.ContentKey = "sha256 " + sum
	d.HasReadme = r.HasReadme
	md := map[string]any{
		memberKind: kindPackage,
		memberPackage: packageView{
			Name: r.Package.Name, Version: r.Version, Homepage: fx.Homepage, Repository: fx.Repository, IssueTracker: fx.IssueTracker,
			Documentation: fx.Documentation, SDK: fx.SDK, Flutter: fx.Flutter,
		},
		memberDependencies: dependenciesOf(fx),
		memberSHA256:       sum,
	}
	if want.Has(formats.ViewFacts) {
		if t := r.Changelog; t != nil {
			md[memberChangelog] = textView{File: t.Name, Text: string(t.Text), Size: t.Size, Cut: t.Cut}
		}
		if t := r.License; t != nil {
			md[memberLicense] = textView{File: t.Name, Text: string(t.Text), Size: t.Size, Cut: t.Cut}
		}
	}
	if want.Has(formats.ViewReadme) && r.Readme != nil && strings.TrimSpace(string(r.Readme.Text)) != "" {
		d.Readme, d.ReadmeFile, d.ReadmeText = string(r.Readme.Text), r.Readme.Name, !markdownFile(r.Readme.Name)
		if r.Readme.Cut {
			md[memberReadmeCut] = true
		}
	}
	d.Metadata = md
	return d
}

// dependenciesOf is the member dependencies: dependencies, then dev_dependencies, each in the pubspec's order.
func dependenciesOf(fx pubspec.Facts) []dependencyView {
	out := make([]dependencyView, 0, len(fx.Dependencies)+len(fx.DevDependencies))
	add := func(kind string, ds []pubspec.Dependency) {
		for _, x := range ds {
			out = append(out, dependencyView{
				Name: x.Name, Kind: kind, Source: x.Source, Constraint: x.Constraint, Hosted: x.Hosted, URL: x.URL, Ref: x.Ref, Path: x.Path,
				SDK: x.SDK,
			})
		}
	}
	add(kindDependencies, fx.Dependencies)
	add(kindDevDependencies, fx.DevDependencies)
	return out
}

// markdownFile reports a README the host renders as Markdown: README.md and README.markdown; README and README.txt are shown as text.
func markdownFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// versionAttributes are the attributes a version's publish or fill writes from its pubspec for the search (Find): the description and
// the topics, nil for neither. A NUL character, which a JSON text in the database may not hold, is left out of each.
func versionAttributes(pubspecJSON []byte) json.RawMessage {
	fx := pubspec.ReadFacts(pubspecJSON)
	clean := func(s string) string { return strings.ReplaceAll(s, "\x00", "") }
	var topics []string
	for _, t := range fx.Topics {
		if t = clean(t); t != "" {
			topics = append(topics, t)
		}
	}
	desc := clean(fx.Description)
	if desc == "" && len(topics) == 0 {
		return nil
	}
	b, err := json.Marshal(struct {
		Description string   `json:"description,omitempty"`
		Topics      []string `json:"topics,omitempty"`
	}{desc, topics})
	if err != nil {
		return nil
	}
	return b
}
