package vsx

import (
	"cmp"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/query"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
)

// The gallery's answer (R-VSX-007), rendered from the rows alone (R-VSX-013): what the upstream's documents said of an extension and its
// versions, Quader's identifiers (R-VSX-009) and Quader's URLs (R-VSX-008). The members are those Open VSX's adapter writes [V-live];
// statistics are never carried (Q-VSX-22).

// The gallery's asset types (R-VSX-008) besides the .vsix and its web resources (routes.go).
const (
	assetManifest     = "Microsoft.VisualStudio.Code.Manifest"
	assetVSIXManifest = "Microsoft.VisualStudio.Services.VsixManifest"
	assetDetails      = "Microsoft.VisualStudio.Services.Content.Details"
	assetChangelog    = "Microsoft.VisualStudio.Services.Content.Changelog"
	assetLicense      = "Microsoft.VisualStudio.Services.Content.License"
	assetIcon         = "Microsoft.VisualStudio.Services.Icons.Default"
)

// assetKind is the kind of the version's document an asset type is answered with; ok is false for every other asset type.
func assetKind(asset string) (fileKind, bool) {
	switch asset {
	case assetManifest:
		return fileManifest, true
	case assetVSIXManifest:
		return fileVSIXManifest, true
	case assetDetails:
		return fileReadme, true
	case assetChangelog:
		return fileChangelog, true
	case assetLicense:
		return fileLicense, true
	case assetIcon:
		return fileIcon, true
	}
	return 0, false
}

// listedAssets are the asset types an answer lists where the upstream lists the document, in the order Open VSX writes them. The .vsix
// and its manifest are listed for every version: the manifest is read from the .vsix where the upstream lists none (assets.go).
func listedAssets() []string {
	return []string{assetIcon, assetDetails, assetLicense, assetChangelog, assetVSIXManifest}
}

// listedKind is the document kind of an asset type of listedAssets.
func listedKind(asset string) fileKind {
	k, _ := assetKind(asset)
	return k
}

// The version properties an answer carries (R-VSX-007).
const (
	propEngine       = "Microsoft.VisualStudio.Code.Engine"
	propDependencies = "Microsoft.VisualStudio.Code.ExtensionDependencies"
	propPack         = "Microsoft.VisualStudio.Code.ExtensionPack"
	propPreRelease   = "Microsoft.VisualStudio.Code.PreRelease"
	propWeb          = "Microsoft.VisualStudio.Code.WebExtension"
	propSource       = "Microsoft.VisualStudio.Services.Links.Source"
)

// galleryAnswer is the answer of the query: one result per filter.
type galleryAnswer struct {
	Results []galleryResult `json:"results"`
}

type galleryResult struct {
	Extensions     []galleryExtension `json:"extensions"`
	ResultMetadata []resultMetadata   `json:"resultMetadata"`
}

type resultMetadata struct {
	MetadataType  string         `json:"metadataType"`
	MetadataItems []metadataItem `json:"metadataItems"`
}

type metadataItem struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// result is the result of one filter: the extensions and the count of all of them.
func result(exts []galleryExtension, total int) galleryResult {
	if exts == nil {
		exts = []galleryExtension{}
	}
	return galleryResult{
		Extensions: exts,
		ResultMetadata: []resultMetadata{{
			MetadataType: "ResultCount", MetadataItems: []metadataItem{{Name: "TotalCount", Count: total}},
		}},
	}
}

type galleryExtension struct {
	Publisher        galleryPublisher `json:"publisher"`
	ExtensionID      string           `json:"extensionId"`
	ExtensionName    string           `json:"extensionName"`
	DisplayName      string           `json:"displayName"`
	Flags            string           `json:"flags"`
	LastUpdated      string           `json:"lastUpdated"`
	PublishedDate    string           `json:"publishedDate"`
	ReleaseDate      string           `json:"releaseDate"`
	ShortDescription string           `json:"shortDescription"`
	Versions         []galleryVersion `json:"versions"`
	Categories       []string         `json:"categories"`
	Tags             []string         `json:"tags"`
	Statistics       []struct{}       `json:"statistics"`
}

type galleryPublisher struct {
	DisplayName      string  `json:"displayName"`
	PublisherID      string  `json:"publisherId"`
	PublisherName    string  `json:"publisherName"`
	Domain           *string `json:"domain"`
	IsDomainVerified *bool   `json:"isDomainVerified"`
}

type galleryVersion struct {
	Version          string            `json:"version"`
	TargetPlatform   string            `json:"targetPlatform"`
	Flags            string            `json:"flags"`
	LastUpdated      string            `json:"lastUpdated"`
	Files            []galleryFile     `json:"files,omitempty"`
	Properties       []galleryProperty `json:"properties,omitempty"`
	AssetURI         string            `json:"assetUri,omitempty"`
	FallbackAssetURI string            `json:"fallbackAssetUri,omitempty"`
}

type galleryFile struct {
	AssetType string `json:"assetType"`
	Source    string `json:"source"`
}

type galleryProperty struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// renderer renders the rows of extensions in the gallery's shape for one query's flags.
type renderer struct {
	flags query.Flags
	// repo is the repository's base URL, "<base>/api/vsx/<project>/<key>/".
	repo string
	// keep says whether an answer may name a version: the delivery rules, the endpoint's view and the minimum release age (filter.go).
	keep func(id string, v rows.Version) bool
	// mapped are the stored paths of the versions' documents the upstream lists (the URL map, R-REPO-043).
	mapped map[string]bool
	// asked are the UUIDs the query named extensions by, by folded ID: the answer names an extension by the UUID it was asked with.
	asked map[string]string
}

// versionsOf are the versions of an extension an answer names under the flags, newest first: the newest of each platform
// (IncludeLatestVersionOnly), the newest stable and the newest pre-release of each (IncludeLatestPrereleaseAndStableVersionOnly), or all
// of them (IncludeVersions, IncludeVersionProperties), as Open VSX's adapter selects them; none for flags that ask for none.
func (r renderer) versionsOf(l rows.Listed) []rows.Version {
	vs := slices.Clone(l.Versions)
	slices.SortStableFunc(vs, newestFirst)
	switch {
	case r.flags.Has(query.IncludeLatestVersionOnly):
		return firstPer(vs, func(v rows.Version) string { return v.Platform })
	case r.flags.Has(query.IncludeLatestPrereleaseAndStableVersionOnly):
		return firstPer(vs, func(v rows.Version) string { return v.Platform + "/" + boolKey(v.PreRelease) })
	case r.flags.Has(query.IncludeVersions), r.flags.Has(query.IncludeVersionProperties):
		return vs
	}
	return nil
}

func boolKey(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// newestFirst orders versions as Open VSX lists them: the newest version first, of one version the universal platform first, then the
// platforms by name, then the newest timestamp.
func newestFirst(a, b rows.Version) int {
	if c := version.CompareStrings(b.Version, a.Version); c != 0 {
		return c
	}
	if c := cmp.Compare(boolKey(b.Platform == string(platform.Universal)), boolKey(a.Platform == string(platform.Universal))); c != 0 {
		return c
	}
	if c := strings.Compare(a.Platform, b.Platform); c != 0 {
		return c
	}
	return b.PublishedAt.Compare(a.PublishedAt)
}

// firstPer keeps the first version of each key, in order.
func firstPer(vs []rows.Version, key func(rows.Version) string) []rows.Version {
	seen := map[string]bool{}
	var out []rows.Version
	for _, v := range vs {
		if k := key(v); !seen[k] {
			seen[k] = true
			out = append(out, v)
		}
	}
	return out
}

// facts are the members of an extension's facts an answer carries.
type facts struct {
	Description          json.RawMessage `json:"description"`
	Repository           json.RawMessage `json:"repository"`
	Categories           json.RawMessage `json:"categories"`
	Tags                 json.RawMessage `json:"tags"`
	NamespaceDisplayName json.RawMessage `json:"namespaceDisplayName"`
}

// text is a JSON string's value, "" for anything else.
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// texts are a JSON array's strings, an empty list for anything else.
func texts(raw json.RawMessage) []string {
	var ss []string
	if json.Unmarshal(raw, &ss) != nil || ss == nil {
		return []string{}
	}
	return ss
}

// sourceLink is the repository's URL of the facts: a string, or the url of {"type", "url"} as package.json writes it.
func sourceLink(raw json.RawMessage) string {
	if s := text(raw); s != "" {
		return s
	}
	var o struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(raw, &o) != nil {
		return ""
	}
	return o.URL
}

// chosen is an extension with the versions an answer may name (kept) and those it names under the flags (sel).
type chosen struct {
	rows.Listed
	kept, sel []rows.Version
}

// choose selects the versions of an extension an answer names; ok is false for one with no version an answer may name, which is left
// out.
func (r renderer) choose(l rows.Listed) (chosen, bool) {
	var kept []rows.Version
	for _, v := range l.Versions {
		if r.keep(l.Folded, v) {
			kept = append(kept, v)
		}
	}
	if len(kept) == 0 {
		return chosen{}, false
	}
	return chosen{Listed: l, kept: kept, sel: r.versionsOf(rows.Listed{Extension: l.Extension, Versions: kept})}, true
}

// render is a chosen extension in the gallery's shape.
func (r renderer) render(c chosen) galleryExtension {
	var fs facts
	_ = json.Unmarshal(c.Facts, &fs) // the facts are the encoder's own JSON; a member of another type reads as none
	first, last := c.kept[0].PublishedAt, c.kept[0].PublishedAt
	for _, v := range c.kept[1:] {
		if !v.PublishedAt.IsZero() && (first.IsZero() || v.PublishedAt.Before(first)) {
			first = v.PublishedAt
		}
		if v.PublishedAt.After(last) {
			last = v.PublishedAt
		}
	}
	fns, fname, _ := strings.Cut(c.Folded, ".")
	ns, name := cmp.Or(c.Namespace, fns), cmp.Or(c.Name, fname)
	id := r.asked[c.Folded]
	if id == "" {
		id = names.ExtensionUUID(names.ID{Namespace: ns, Name: name})
	}
	out := galleryExtension{
		Publisher: galleryPublisher{
			DisplayName: cmp.Or(text(fs.NamespaceDisplayName), ns), PublisherID: names.PublisherUUID(ns), PublisherName: ns,
		},
		ExtensionID: id, ExtensionName: name, DisplayName: cmp.Or(c.DisplayName, name), LastUpdated: stamp(last),
		PublishedDate: stamp(first), ReleaseDate: stamp(first), ShortDescription: text(fs.Description), Categories: []string{}, Tags: []string{},
		Statistics: []struct{}{},
	}
	if r.flags.Has(query.IncludeCategoryAndTags) {
		out.Categories, out.Tags = texts(fs.Categories), texts(fs.Tags)
	}
	e := extension{ns: fns, name: fname}
	out.Versions = make([]galleryVersion, 0, len(c.sel))
	for _, v := range c.sel {
		out.Versions = append(out.Versions, r.version(ns, name, e, v, sourceLink(fs.Repository)))
	}
	return out
}

// version is one version of one platform in the gallery's shape.
func (r renderer) version(ns, name string, e extension, v rows.Version, source string) galleryVersion {
	gv := galleryVersion{Version: v.Version, TargetPlatform: v.Platform, LastUpdated: stamp(v.PublishedAt)}
	base := assetBase(r.repo, ns, name, v.Version)
	if r.flags.Has(query.IncludeAssetURI) {
		gv.AssetURI, gv.FallbackAssetURI = base, base
	}
	if r.flags.Has(query.IncludeFiles) {
		of := ""
		if v.Platform != string(platform.Universal) {
			of = "?targetPlatform=" + url.QueryEscape(v.Platform)
		}
		file := func(asset string) galleryFile { return galleryFile{AssetType: asset, Source: base + "/" + asset + of} }
		gv.Files = []galleryFile{file(assetManifest), file(assetVSIX)}
		l := location{ext: e, version: v.Version, platform: platform.Platform(v.Platform)}
		for _, asset := range listedAssets() {
			if r.mapped[l.as(listedKind(asset)).stored()] {
				gv.Files = append(gv.Files, file(asset))
			}
		}
	}
	if r.flags.Has(query.IncludeVersionProperties) {
		gv.Properties = versionProperties(v, source)
	}
	return gv
}

// versionProperties are a version's properties as Open VSX's adapter writes them.
func versionProperties(v rows.Version, source string) []galleryProperty {
	var ps []galleryProperty
	add := func(k, v string) { ps = append(ps, galleryProperty{Key: k, Value: v}) }
	if v.Engine != "" {
		add(propEngine, v.Engine)
	}
	add(propDependencies, strings.Join(v.Dependencies, ","))
	add(propPack, strings.Join(v.Pack, ","))
	if v.PreRelease {
		add(propPreRelease, "true")
	}
	if v.Web {
		add(propWeb, "true")
	}
	if source != "" {
		add(propSource, source)
	}
	return ps
}

// assetBase is the asset route of a version below the repository (R-VSX-008), in the upstream's spelling of the ID.
func assetBase(repo, ns, name, version string) string {
	return repo + "vscode/asset/" + url.PathEscape(ns) + "/" + url.PathEscape(name) + "/" + url.PathEscape(version)
}

// stamp is a time as the gallery writes it, "" for none.
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// documentPaths are the stored paths of the documents the chosen versions may list, for one read of the URL map.
func (r renderer) documentPaths(cs []chosen) []string {
	if !r.flags.Has(query.IncludeFiles) {
		return nil
	}
	var out []string
	for _, c := range cs {
		ns, name, _ := strings.Cut(c.Folded, ".")
		e := extension{ns: ns, name: name}
		for _, v := range c.sel {
			loc := location{ext: e, version: v.Version, platform: platform.Platform(v.Platform)}
			for _, asset := range listedAssets() {
				out = append(out, loc.as(listedKind(asset)).stored())
			}
		}
	}
	return out
}
