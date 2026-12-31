package rubygems

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// The package screens of the format (R-GEMS-024, R-GEMS-025): a version row is keyed by its version as RubyGems writes it and ordered by
// RubyGems' order (R-GEMS-003), and described by the specifications its push kept of its .gem files. The version's lead file (leadOf) names
// the gem. A file at a content address is named by its platform, never by the address (platformName).
//
//	summary  the summary; the yank with its reason (R-GEMS-012)
//	details  + the licenses; kind "rubygems-gem"; gem (name as written, description where it says more than the summary, homepage,
//	         requiredRuby and requiredRubyGems where not ">= 0", rubygemsVersion, email); authors; links (each metadata key ending in
//	         "_uri" with its URL, in the specification's order); metadata (every other pair); dependencies (runtime and development, each
//	         with its requirement, and the platforms that declare it where not every file does); platforms (each file's platform, size,
//	         SHA-256, a detail by R-UI-283, the Ruby it requires, and whether its push kept attestations); what an install runs (runsOf)

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by RubyGems' order (Gem::Version#<=>); a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int {
	va, ea := gemver.Parse(a)
	vb, eb := gemver.Parse(b)
	switch {
	case ea != nil && eb != nil:
		return 0
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	return gemver.Compare(va, vb)
}

// SortKey is the stored key of a version (gemver.SortKeyOf).
func (viewAdapter) SortKey(v string) []byte { return gemver.SortKeyOf(v) }

// Prerelease reports a version with a letter, which Bundler and gem pass over unless asked for pre-releases (R-GEMS-003).
func (viewAdapter) Prerelease(v string) bool {
	p, err := gemver.Parse(v)
	return err == nil && p.Prerelease()
}

// Stored lists the versions a local repository serves of a gem: those with a live file, the newest publish first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, keyOf(q.Repo.Class, q.Package), q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions a summary of whose files contains the text (R-GEMS-024, R-API-062); a gem has no keywords.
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

// Describe reads what the screens show of versions (the table at the top of this file) in one statement: the summary and the yank for a
// list, the kept specifications for the version's page. A version without a live file describes nothing; a specification that does not
// read, and a file Quader did not read (R-GEMS-017), describe nothing beyond the file's platform, size and digest.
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
	files, err := st.ViewFiles(ctx, ids, want.Has(formats.ViewDetails))
	if err != nil {
		return nil, err
	}
	byVersion := map[formats.VersionID][]rows.ViewFile{}
	for _, f := range files {
		id := formats.VersionID(f.VersionID)
		byVersion[id] = append(byVersion[id], f)
	}
	for id, fs := range byVersion {
		out[id] = describe(fs, class[id], want)
	}
	return out, nil
}

// The members of a version's metadata (R-GEMS-024).
const (
	memberKind         = "kind"
	memberGem          = "gem"
	memberAuthors      = "authors"
	memberLinks        = "links"
	memberMetadata     = "metadata"
	memberDependencies = "dependencies"
	memberPlatforms    = "platforms"
	kindGem            = "rubygems-gem"
)

// uriSuffix ends the metadata keys rubygems.org shows as links (homepage_uri, source_code_uri, changelog_uri, documentation_uri,
// bug_tracker_uri, wiki_uri, mailing_list_uri, funding_uri).
const uriSuffix = "_uri"

// gemView is the member gem: the facts of the lead file's specification.
type gemView struct {
	Name             string   `json:"name"`
	Description      string   `json:"description,omitempty"`
	Homepage         string   `json:"homepage,omitempty"`
	RequiredRuby     string   `json:"requiredRuby,omitempty"`
	RequiredRubyGems string   `json:"requiredRubyGems,omitempty"`
	RubyGemsVersion  string   `json:"rubygemsVersion,omitempty"`
	Email            []string `json:"email,omitempty"`
}

// pairView is a pair of the specification's metadata: a link of the member links or another pair of the member metadata.
type pairView struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// dependencyView is one dependency of the member dependencies.
type dependencyView struct {
	Name        string `json:"name"`
	Requirement string `json:"requirement"`
	Type        string `json:"type"`
	// Platforms are the platforms whose files declare it, nil when every file of the version does.
	Platforms []string `json:"platforms,omitempty"`
}

// platformView is one file of the member platforms.
type platformView struct {
	Platform     string `json:"platform"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	RequiredRuby string `json:"requiredRuby,omitempty"`
	Attestations bool   `json:"attestations,omitempty"`
	// Yanked marks a file yanked beside others that are not (R-GEMS-012); the yank of the whole version is the version's own mark.
	Yanked bool `json:"yanked,omitempty"`
}

// specFile is a file of a version with its specification read.
type specFile struct {
	rows.ViewFile
	spec gemfile.Spec
	read bool
	// platform is what the screens name the file's platform (platformName).
	platform string
}

// leadOf is the index of the file whose summary, licenses, reason of a yank and required Ruby stand for the version: of the files Quader
// read, or of all where it read none, the pure-Ruby .gem, else the first that is not at a content address, which is built for one Ruby
// alone, else the first.
func leadOf(fs []rows.ViewFile) int {
	rank := func(f rows.ViewFile) int {
		switch {
		case f.Unread:
			return 3
		case f.Platform == rows.Ruby:
			return 0
		case !names.Address(f.Platform):
			return 1
		}
		return 2
	}
	lead := 0
	for i, f := range fs {
		if rank(f) < rank(fs[lead]) {
			lead = i
		}
	}
	return lead
}

// describe is what the screens show of one version from its live files, ordered by platform.
func describe(fs []rows.ViewFile, class formats.Class, want formats.ViewFields) formats.ViewData {
	lead := leadOf(fs)
	l := fs[lead]
	d := formats.ViewData{Description: l.Summary}
	yanked := !slices.ContainsFunc(fs, func(f rows.ViewFile) bool { return !f.Yanked })
	if yanked {
		d.Yanked = &formats.Yank{Reason: l.YankReason}
	}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	files := make([]specFile, len(fs))
	for i, f := range fs {
		files[i].ViewFile = f
		files[i].read = !f.Unread && json.Unmarshal(f.Spec, &files[i].spec) == nil
		files[i].platform = platformName(f.Platform, files[i].spec.Platform)
	}
	md := map[string]any{memberKind: kindGem, memberPlatforms: platformsOf(files, yanked)}
	if s := files[lead].spec; files[lead].read {
		d.Licenses = s.Licenses
		md[memberGem] = gemOf(s)
		if len(s.Authors) > 0 {
			md[memberAuthors] = s.Authors
		}
		md[memberLinks], md[memberMetadata] = metadataOf(s)
	}
	md[memberDependencies] = dependenciesOf(files, lead)
	d.Metadata, d.Runs = md, runsOf(files, lead, class)
	return d
}

// runsOf is what the install of a version runs (R-GEMS-024, Q-GEMS-8430): the build of the extensions the specifications of its files list,
// the lead file's first, each path once. Where every file lists some, each install builds them; where one lists none or was not read, or a
// remote holds the version, whose upstream may have further files, the machine without such a gem does. nil where no file lists any and
// not every specification says so.
func runsOf(files []specFile, lead int, class formats.Class) []formats.Run {
	var paths []string
	seen := map[string]bool{}
	add := func(f specFile) {
		for _, p := range f.spec.Extensions {
			if !seen[p] {
				seen[p], paths = true, append(paths, p)
			}
		}
	}
	add(files[lead])
	listing, known := 0, 0
	for _, f := range files {
		add(f)
		if f.spec.Extensions != nil {
			known++
		}
		if len(f.spec.Extensions) > 0 {
			listing++
		}
	}
	switch {
	case listing == 0 && known < len(files):
		return nil
	case listing == 0:
		return []formats.Run{}
	case listing < len(files) || class == formats.Remote:
		return []formats.Run{{Kind: formats.RunExtensionsFallback, Names: paths}}
	}
	return []formats.Run{{Kind: formats.RunExtensions, Names: paths}}
}

// gemOf is the member gem of the lead file's specification.
func gemOf(s gemfile.Spec) gemView {
	g := gemView{Name: s.Name, Homepage: deref(s.Homepage), RubyGemsVersion: s.RubyGemsVersion, Email: s.Email.Texts()}
	if desc := strings.TrimSpace(deref(s.Description)); desc != strings.TrimSpace(deref(s.Summary)) {
		g.Description = desc
	}
	if !s.RequiredRuby.IsDefault() {
		g.RequiredRuby = s.RequiredRuby.String()
	}
	if !s.RequiredRubyGems.IsDefault() {
		g.RequiredRubyGems = s.RequiredRubyGems.String()
	}
	return g
}

// metadataOf splits the specification's metadata into the links, the keys ending in "_uri", and the other pairs, each in its order.
func metadataOf(s gemfile.Spec) (links, other []pairView) {
	links, other = []pairView{}, []pairView{}
	for _, p := range s.Metadata {
		if strings.HasSuffix(p.Key, uriSuffix) {
			links = append(links, pairView{Key: p.Key, Value: p.Value})
		} else {
			other = append(other, pairView{Key: p.Key, Value: p.Value})
		}
	}
	return links, other
}

// dependenciesOf is the member dependencies: the lead file's in its specification's order, then those only other files declare, each
// with the platforms that declare it, each named once, where not every file whose specification reads does.
func dependenciesOf(files []specFile, lead int) []dependencyView {
	type key struct{ name, req, typ string }
	order := []key{}
	by := map[key][]string{}
	at := []int{lead}
	for i := range files {
		if i != lead {
			at = append(at, i)
		}
	}
	read := 0
	for _, i := range at {
		f := files[i]
		if !f.read {
			continue
		}
		read++
		for _, dep := range f.spec.Dependencies {
			k := key{dep.Name, dep.Requirement.String(), dep.Type}
			if _, ok := by[k]; !ok {
				order = append(order, k)
			}
			by[k] = append(by[k], f.platform)
		}
	}
	out := make([]dependencyView, len(order))
	for i, k := range order {
		v := dependencyView{Name: k.name, Requirement: k.req, Type: k.typ}
		if len(by[k]) < read {
			slices.Sort(by[k])
			v.Platforms = slices.Compact(by[k])
		}
		out[i] = v
	}
	return out
}

// platformsOf is the member platforms: every file of the version, by the platform's name; versionYanked says that all of them are yanked.
func platformsOf(files []specFile, versionYanked bool) []platformView {
	out := make([]platformView, len(files))
	for i, f := range files {
		p := platformView{
			Platform: f.platform, Size: f.Size, SHA256: hex.EncodeToString(f.SHA256[:]), Attestations: f.Attestations,
			Yanked: f.Yanked && !versionYanked,
		}
		if f.read && !f.spec.RequiredRuby.IsDefault() {
			p.RequiredRuby = f.spec.RequiredRuby.String()
		}
		out[i] = p
	}
	slices.SortStableFunc(out, func(a, b platformView) int { return strings.Compare(a.Platform, b.Platform) })
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
