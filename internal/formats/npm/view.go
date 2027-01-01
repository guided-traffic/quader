package npm

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
	"github.com/guided-traffic/quader/internal/formats/npm/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// viewPort is the part of the data port the package view reads (R-API-029): the
// statements are in internal/formatdata/npm/view.go. It is a separate interface
// because the contract's DataPort (Store) is the port of the publish and the
// protocol; the same bound value implements both.
type viewPort interface {
	ViewSummaries(ctx context.Context, ids []int64) ([]rows.ViewSummary, error)
	ViewDetails(ctx context.Context, ids []int64, withReadme bool) ([]rows.ViewDetail, error)
	ViewFind(ctx context.Context, repos []string, text, keyword string, limit int) ([]int64, error)
	ViewWithheld(ctx context.Context, repos []string) ([]int64, error)
	// ViewDeprecated returns the ids of at most limit versions of the repositories that carry a deprecation message (R-API-085).
	ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error)
	ViewStored(ctx context.Context, repoID int64, name string, remote bool, limit int, tags bool) ([]string, map[string]string, error)
}

// View returns the format's part of the package screens (R-API-029).
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Stored lists what the repository serves of the package (R-EP-016): the versions
// of a hosted repository in arrival order, newest first, with its dist-tags when
// asked, the versions of the cached document of a remote one, newest published
// first. An unlisted version of a remote repository counts when the repository
// serves removed versions (R-NPM-026); a deprecated version always counts. A
// virtual repository stores nothing of its own, so it lists none.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local && q.Repo.Class != formats.Remote {
		return formats.Stored{}, nil
	}
	p, err := portOf(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	versions, tags, err := p.ViewStored(ctx, q.Repo.ID, q.Package, q.Repo.Class == formats.Remote, q.Limit, q.Tags)
	return formats.Stored{Versions: versions, Tags: tags}, err
}

func portOf(ports formats.DataPorts) (viewPort, error) {
	if ports != nil {
		if p, ok := ports.FormatData(ID).(viewPort); ok {
			return p, nil
		}
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "npm: the data port has no package view")
}

// Compare orders versions by SemVer precedence, build metadata included as a last
// resort so that two different strings never compare equal. A string that is no
// version sorts before every version.
func (viewAdapter) Compare(a, b string) int {
	va, ea := semver.Parse(a)
	vb, eb := semver.Parse(b)
	switch {
	case ea != nil && eb != nil:
		return strings.Compare(a, b)
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	if c := semver.CompareBuild(va, vb); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// SortKey is the stored key of Compare's order (Q-API-429): the three numbers, the pre-release (a release above every pre-release of
// its numbers, then identifier by identifier, numbers by value before other identifiers by their bytes, a shorter list first), the build
// metadata in the same form (none first), then the string itself.
func (viewAdapter) SortKey(version string) []byte {
	v, err := semver.Parse(version)
	if err != nil {
		return versionkey.Of(nil, false, version)
	}
	k := make([]byte, 0, 16+len(version))
	for _, n := range []uint64{v.Major, v.Minor, v.Patch} {
		k = versionkey.Number(k, strconv.FormatUint(n, 10))
	}
	if len(v.Pre) == 0 {
		k = append(k, 0x02)
	} else {
		k = appendIdentifiers(append(k, 0x01), v.Pre)
	}
	return versionkey.Of(appendIdentifiers(k, v.Build), true, version)
}

// Prerelease reports whether a version has a pre-release part (`2.0.0-beta.1`), the versions npm install passes over for a range unless
// asked for them and an exposure rule without pre-releases hides. A string that is no version is none.
func (viewAdapter) Prerelease(version string) bool {
	v, err := semver.Parse(version)
	return err == nil && v.IsPrerelease()
}

// appendIdentifiers appends dot-separated identifiers as SemVer orders them: a number (0x01 and its value) before any other identifier
// (0x02 and its bytes), and 0x00 at the end, so a list that is the prefix of another sorts first.
func appendIdentifiers(k []byte, ids []string) []byte {
	for _, id := range ids {
		if numeric(id) {
			k = versionkey.Number(append(k, 0x01), id)
			continue
		}
		k = versionkey.Text(append(k, 0x02), id)
	}
	return append(k, 0x00)
}

func numeric(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Describe reads the manifests of the versions. The summary fields come from the
// manifest; the details add the licenses, the README flag and the metadata members
// of R-API-029.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, visible func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	p, err := portOf(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	byID := make(map[int64]formats.ViewVersion, len(vs))
	for i, v := range vs {
		ids[i] = int64(v.ID)
		byID[int64(v.ID)] = v
	}
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	if !want.Has(formats.ViewDetails) {
		ss, err := p.ViewSummaries(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, s := range ss {
			out[formats.VersionID(s.VersionID)] = formats.ViewData{Description: s.Description, Keywords: s.Keywords, Deprecation: deprecationOf(s.Deprecated)}
		}
		return out, nil
	}
	ds, err := p.ViewDetails(ctx, ids, want.Has(formats.ViewReadme))
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		data, err := describeDetail(d, byID[d.VersionID].Repo.Class, visible)
		if err != nil {
			return nil, fmt.Errorf("npm: version %d: %w", d.VersionID, err)
		}
		out[formats.VersionID(d.VersionID)] = data
	}
	return out, nil
}

// describeDetail is the details of one version: its manifest's, or for a version without its row (a remote's whose describe job has not
// run or failed, R-NPM-050) nothing but its content, which an identical tarball's copy elsewhere describes (ADR-805).
func describeDetail(d rows.ViewDetail, class formats.Class, visible func(string) bool) (formats.ViewData, error) {
	if d.Undescribed {
		return formats.ViewData{ContentKey: contentKey(d.TarballSHA256), Incomplete: true}, nil
	}
	data, err := describeManifest(d, visible)
	data.ContentKey = contentKey(d.TarballSHA256)
	if _, named := data.Metadata["publisher"]; named && class != formats.Remote {
		data.OutsideMetadata = map[string]any{"publisher": nil} // an account of the installation (Q-NPM-1830); a remote's is the upstream's
	}
	return data, err
}

// contentKey names a version's content (formats.ViewData.ContentKey): the SHA-256 of its stored tarball, never its name and version, as
// a local package and the public one of the same name and version are other bytes. "" for a version without a stored tarball.
func contentKey(sum []byte) string {
	if len(sum) == 0 {
		return ""
	}
	return "sha256 " + hex.EncodeToString(sum)
}

// manifestView is the part of a stored manifest the screens read. Every member is
// raw, because a manifest is what a publisher wrote: a member of an unexpected type
// is left out and fails nothing.
type manifestView struct {
	Description  json.RawMessage `json:"description"`
	Keywords     json.RawMessage `json:"keywords"`
	License      json.RawMessage `json:"license"`
	Licenses     json.RawMessage `json:"licenses"`
	Deps         json.RawMessage `json:"dependencies"`
	DevDeps      json.RawMessage `json:"devDependencies"`
	PeerDeps     json.RawMessage `json:"peerDependencies"`
	OptionalDeps json.RawMessage `json:"optionalDependencies"`
	Engines      json.RawMessage `json:"engines"`
	Author       json.RawMessage `json:"author"`
	Contributors json.RawMessage `json:"contributors"`
	Homepage     json.RawMessage `json:"homepage"`
	Bugs         json.RawMessage `json:"bugs"`
	Types        json.RawMessage `json:"types"`
	Typings      json.RawMessage `json:"typings"`
	NpmUser      json.RawMessage `json:"_npmUser"`
	BundleDeps   json.RawMessage `json:"bundleDependencies"`
	BundledDeps  json.RawMessage `json:"bundledDependencies"`
	PeerMeta     json.RawMessage `json:"peerDependenciesMeta"`
}

func describeManifest(d rows.ViewDetail, visible func(string) bool) (formats.ViewData, error) {
	var m manifestView
	if err := json.Unmarshal(d.Manifest, &m); err != nil {
		return formats.ViewData{}, err
	}
	data := formats.ViewData{
		Description: text(m.Description),
		Keywords:    stringList(m.Keywords),
		Licenses:    licenses(m.License, m.Licenses),
		HasReadme:   d.HasReadme,
		Readme:      d.Readme,
		ReadmeFile:  d.ReadmeFilename,
		Metadata:    map[string]any{},
	}
	md := data.Metadata
	if tags := visibleTags(d.DistTags, visible); len(tags) > 0 {
		md["distTags"] = tags
	}
	for key, raw := range map[string]json.RawMessage{
		"dependencies": m.Deps, "devDependencies": m.DevDeps, "peerDependencies": m.PeerDeps,
		"optionalDependencies": m.OptionalDeps, "engines": m.Engines,
	} {
		if mm := stringMap(raw); len(mm) > 0 {
			md[key] = mm
		}
	}
	if authors := authors(m.Author, m.Contributors); len(authors) > 0 {
		md["authors"] = authors
	}
	if s := text(m.Homepage); s != "" {
		md["homepage"] = s
	}
	if s := urlOf(repositoryOf(d.Manifest)); s != "" {
		md["repositoryUrl"] = s
	}
	if s := urlOf(m.Bugs); s != "" {
		md["bugsUrl"] = s
	}
	addFacts(md, m, d)
	data.Runs = runsOf(d)
	data.Deprecation = deprecationOf(d.Deprecated)
	return data, nil
}

// runsOf is what the version runs when it is installed (R-UI-221): the install script its tarball has or, for a remote's version, its
// upstream's document names (R-NPM-007).
func runsOf(d rows.ViewDetail) []formats.Run {
	if !d.HasInstallScript {
		return []formats.Run{}
	}
	return []formats.Run{{Kind: formats.RunInstallScript}}
}

// deprecationOf is a version's deprecation message as the screens take it (R-API-085); nil for none.
func deprecationOf(msg string) *formats.Deprecation {
	if msg == "" {
		return nil
	}
	return &formats.Deprecation{Message: msg}
}

// addFacts adds the facts of the section "Package details" (R-UI-221): what Quader read of the tarball (its file count, its unpacked
// size and whether it runs an install script, R-NPM-007), the types it declares, its publisher (`_npmUser`), the dependencies it bundles
// and the peers it marks optional. A member of an unexpected type is left out.
func addFacts(md map[string]any, m manifestView, d rows.ViewDetail) {
	if d.FileCount > 0 {
		md["fileCount"] = d.FileCount
	}
	if d.UnpackedSize > 0 {
		md["unpackedSize"] = d.UnpackedSize
	}
	if d.HasInstallScript {
		md["hasInstallScript"] = true
	}
	if s := firstText(m.Types, m.Typings); s != "" {
		md["types"] = s
	}
	var user struct {
		Name json.RawMessage `json:"name"`
	}
	if json.Unmarshal(m.NpmUser, &user) == nil {
		if s := text(user.Name); s != "" {
			md["publisher"] = s
		}
	}
	if b := bundled(m.BundleDeps, m.BundledDeps, m.Deps); len(b) > 0 {
		md["bundleDependencies"] = b
	}
	if p := optionalPeers(m.PeerMeta); len(p) > 0 {
		md["optionalPeers"] = p
	}
}

func firstText(raws ...json.RawMessage) string {
	for _, r := range raws {
		if s := text(r); s != "" {
			return s
		}
	}
	return ""
}

// bundled reads bundleDependencies (or its old spelling bundledDependencies): a list of names, or `true` for every dependency.
func bundled(raws ...json.RawMessage) []string {
	deps := raws[len(raws)-1]
	for _, raw := range raws[:len(raws)-1] {
		var all bool
		if json.Unmarshal(raw, &all) == nil {
			if !all {
				continue
			}
			names := make([]string, 0)
			for k := range stringMap(deps) {
				names = append(names, k)
			}
			sort.Strings(names)
			return names
		}
		if list := stringList(raw); len(list) > 0 {
			return list
		}
	}
	return nil
}

// optionalPeers lists the peers peerDependenciesMeta marks optional, sorted.
func optionalPeers(raw json.RawMessage) []string {
	var meta map[string]json.RawMessage
	if json.Unmarshal(raw, &meta) != nil {
		return nil
	}
	var out []string
	for name, entry := range meta {
		var m struct {
			Optional bool `json:"optional"`
		}
		if json.Unmarshal(entry, &m) == nil && m.Optional {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// visibleTags keeps the dist-tags whose version the caller may read: a tag that
// names a hidden version would reveal its number.
func visibleTags(tags map[string]string, visible func(string) bool) map[string]string {
	out := map[string]string{}
	for tag, v := range tags {
		if visible != nil && visible(v) {
			out[tag] = v
		}
	}
	return out
}

func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

func stringList(raw json.RawMessage) []string {
	var in []any
	if json.Unmarshal(raw, &in) != nil {
		return nil
	}
	var out []string
	for _, v := range in {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func stringMap(raw json.RawMessage) map[string]string {
	var in map[string]any
	if json.Unmarshal(raw, &in) != nil {
		return nil
	}
	out := map[string]string{}
	for k, v := range in {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

// licenses reads the declared license: an SPDX expression as a string, the legacy
// {"type": ...} object, or the legacy list of such objects.
func licenses(license, legacy json.RawMessage) []string {
	one := func(raw json.RawMessage) string {
		if s := text(raw); s != "" {
			return s
		}
		var o struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(raw, &o) == nil {
			return strings.TrimSpace(o.Type)
		}
		return ""
	}
	var out []string
	if s := one(license); s != "" {
		out = append(out, s)
	}
	var list []json.RawMessage
	if json.Unmarshal(legacy, &list) == nil {
		for _, raw := range list {
			if s := one(raw); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// authors reads the author and the contributors as the "Name <email> (url)" strings
// npm documents; an object is joined in that form.
func authors(author, contributors json.RawMessage) []string {
	person := func(raw json.RawMessage) string {
		if s := text(raw); s != "" {
			return s
		}
		var o struct{ Name, Email, URL string }
		if json.Unmarshal(raw, &o) != nil || strings.TrimSpace(o.Name) == "" {
			return ""
		}
		s := strings.TrimSpace(o.Name)
		if e := strings.TrimSpace(o.Email); e != "" {
			s += " <" + e + ">"
		}
		if u := strings.TrimSpace(o.URL); u != "" {
			s += " (" + u + ")"
		}
		return s
	}
	var out []string
	if s := person(author); s != "" {
		out = append(out, s)
	}
	var list []json.RawMessage
	if json.Unmarshal(contributors, &list) == nil {
		for _, raw := range list {
			if s := person(raw); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// repositoryOf is the repository member of a version's manifest or of its entry in an upstream's document by its exact name, as the check
// of its provenance reads it (manifest.RepositoryURL, R-SIG-084): a page links the repository that check holds the version to.
func repositoryOf(doc json.RawMessage) json.RawMessage {
	m, err := untrusted.JSONObject(doc, untrusted.Limits{}, "repository")
	if err != nil {
		return nil
	}
	return m["repository"]
}

// urlOf reads a repository or bugs member: a string, or an object with a url, by its exact name and named once.
func urlOf(raw json.RawMessage) string {
	if s := text(raw); s != "" {
		return s
	}
	o, err := untrusted.JSONObject(raw, untrusted.Limits{}, "url")
	if err != nil {
		return ""
	}
	return text(o["url"])
}

// Find asks the data port for the versions whose manifest matches.
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	p, err := portOf(ports)
	if err != nil {
		return nil, err
	}
	ids, err := p.ViewFind(ctx, f.Repos, f.Text, f.Keyword, limit+1)
	return versionIDs(ids), err
}

// Withheld asks the data port for the stored versions the format does not serve.
func (viewAdapter) Withheld(ctx context.Context, ports formats.DataPorts, repos []string) ([]formats.VersionID, error) {
	p, err := portOf(ports)
	if err != nil {
		return nil, err
	}
	ids, err := p.ViewWithheld(ctx, repos)
	return versionIDs(ids), err
}

func versionIDs(in []int64) []formats.VersionID {
	out := make([]formats.VersionID, len(in))
	for i, id := range in {
		out[i] = formats.VersionID(id)
	}
	return out
}
