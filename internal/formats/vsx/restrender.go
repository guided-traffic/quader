package vsx

import (
	"bytes"
	"cmp"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// Open VSX's REST answers (R-VSX-010), rendered from the rows alone (R-VSX-013) for the caller: the members Open VSX's ExtensionJson,
// SearchEntryJson and QueryResultJson write that Theia's VSXExtensionRaw and VSXSearchEntry and ovsx's Extension read [V-doc: Theia
// 1.78.0 ovsx-types.ts, ovsx 1.5.0 registry.ts], every URL Quader's. Statistics, reviews, the namespace's and the reviews' URLs and
// namespaceAccess are not carried (Q-VSX-22); a member the rows do not hold (extensionKind, the trusted-publishing mark) is left out
// (Q-VSX-56), and so is the replacement, whose URL is the upstream's page. An extension's facts are those of the upstream's newest object: every version's object carries them.
//
//	object       one version of one platform: its files, its downloads per platform, versionAlias, allVersions where asked
//	search entry one extension's newest version: its .vsix and icon, allVersions as references where asked

// restFacts are the members of an extension's facts an object carries, as the upstream wrote them.
type restFacts struct {
	Description          json.RawMessage `json:"description"`
	License              json.RawMessage `json:"license"`
	Homepage             json.RawMessage `json:"homepage"`
	Repository           json.RawMessage `json:"repository"`
	Bugs                 json.RawMessage `json:"bugs"`
	Categories           json.RawMessage `json:"categories"`
	Tags                 json.RawMessage `json:"tags"`
	Verified             json.RawMessage `json:"verified"`
	Deprecated           json.RawMessage `json:"deprecated"`
	NamespaceDisplayName json.RawMessage `json:"namespaceDisplayName"`
	PublishedBy          json.RawMessage `json:"publishedBy"`
}

// restFactsOf reads an extension's facts; a member of another type reads as none.
func restFactsOf(l rows.Listed) restFacts {
	var fs restFacts
	_ = json.Unmarshal(l.Facts, &fs) // the facts are the encoder's own JSON
	return fs
}

// truth is a JSON true, false for anything else.
func truth(raw json.RawMessage) bool {
	var b bool
	return json.Unmarshal(raw, &b) == nil && b
}

// account is the upstream's publisher account where it is a JSON object, nil otherwise.
func account(raw json.RawMessage) json.RawMessage {
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '{' {
		return raw
	}
	return nil
}

// restReference is an extension a version depends on or bundles, with the URL of its document.
type restReference struct {
	URL       string `json:"url"`
	Namespace string `json:"namespace"`
	Extension string `json:"extension"`
}

// restLink is a key of allVersions and the URL it names; restLinks writes them as one object in their order, as Open VSX's
// LinkedHashMap does: latest, pre-release, then the versions newest first.
type restLink struct{ key, url string }

type restLinks []restLink

func (ls restLinks) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, l := range ls {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := json.Marshal(l.key)
		if err != nil {
			return nil, err
		}
		v, err := json.Marshal(l.url)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// restObject is one version of one platform as Open VSX's ExtensionJson writes it.
type restObject struct {
	Namespace            string            `json:"namespace"`
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	TargetPlatform       string            `json:"targetPlatform"`
	PreRelease           bool              `json:"preRelease"`
	Timestamp            string            `json:"timestamp,omitempty"`
	DisplayName          string            `json:"displayName,omitempty"`
	NamespaceDisplayName string            `json:"namespaceDisplayName"`
	Description          string            `json:"description,omitempty"`
	PublishedBy          json.RawMessage   `json:"publishedBy,omitempty"`
	Verified             bool              `json:"verified"`
	VersionAlias         []string          `json:"versionAlias"`
	AllVersions          restLinks         `json:"allVersions,omitempty"`
	Files                map[string]string `json:"files"`
	Downloads            map[string]string `json:"downloads,omitempty"`
	Engines              map[string]string `json:"engines,omitempty"`
	Categories           []string          `json:"categories"`
	Tags                 []string          `json:"tags"`
	License              string            `json:"license,omitempty"`
	Homepage             string            `json:"homepage,omitempty"`
	Repository           string            `json:"repository,omitempty"`
	Bugs                 string            `json:"bugs,omitempty"`
	Dependencies         []restReference   `json:"dependencies"`
	BundledExtensions    []restReference   `json:"bundledExtensions"`
	Deprecated           bool              `json:"deprecated"`
	Downloadable         bool              `json:"downloadable"`
	URL                  string            `json:"url,omitempty"`
}

// restVersionReference is a version of a search entry's allVersions.
type restVersionReference struct {
	URL            string            `json:"url"`
	Files          map[string]string `json:"files"`
	Version        string            `json:"version"`
	TargetPlatform string            `json:"targetPlatform"`
	Engines        map[string]string `json:"engines,omitempty"`
}

// restSearchEntry is one hit of a search as Open VSX's SearchEntryJson writes it.
type restSearchEntry struct {
	URL         string                 `json:"url"`
	Files       map[string]string      `json:"files"`
	Name        string                 `json:"name"`
	Namespace   string                 `json:"namespace"`
	Version     string                 `json:"version"`
	Timestamp   string                 `json:"timestamp,omitempty"`
	Verified    bool                   `json:"verified"`
	DisplayName string                 `json:"displayName,omitempty"`
	Description string                 `json:"description,omitempty"`
	Deprecated  bool                   `json:"deprecated"`
	AllVersions []restVersionReference `json:"allVersions,omitempty"`
}

// restPage is the answer of a query or a search: the offset asked, the count of all, and the page.
type restPage[T any] struct {
	Offset     int `json:"offset"`
	TotalSize  int `json:"totalSize"`
	Extensions []T `json:"extensions"`
}

// restVersions is the list of an extension's versions as Open VSX's VersionsJson writes it: the offset asked, the count of all, and the page.
type restVersions struct {
	Offset    int       `json:"offset"`
	TotalSize int       `json:"totalSize"`
	Versions  restLinks `json:"versions"`
}

// restRenderer renders the rows of extensions in Open VSX's REST shapes for one request.
type restRenderer struct {
	// repo is the repository's base URL, "<base>/api/vsx/<project>/<key>/".
	repo string
	// mapped are the stored paths of the versions' documents an answer lists (listedDocuments).
	mapped map[string]bool
}

// spelled is an extension's ID as the upstream spells it, its folded ID where the row holds no spelling.
func spelled(l rows.Listed) (ns, name string) {
	fns, fname, _ := strings.Cut(l.Folded, ".")
	return cmp.Or(l.Namespace, fns), cmp.Or(l.Name, fname)
}

// folded is a listed extension's folded identity.
func folded(l rows.Listed) extension {
	ns, name, _ := strings.Cut(l.Folded, ".")
	return extension{ns: ns, name: name}
}

// apiBase is the URL of an extension's documents below the repository: <repo>api/<ns>/<ext>/, with the platform where one is given.
func (r restRenderer) apiBase(ns, name, tp string) string {
	u := r.repo + segAPI + "/" + url.PathEscape(ns) + "/" + url.PathEscape(name) + "/"
	if tp != "" {
		u += url.PathEscape(tp) + "/"
	}
	return u
}

// fileURL is the URL of a version's file of a kind, in Open VSX's form: the platform in the folder unless universal, the file named
// <ns>.<ext>-<v>[@<tp>]<suffix> in the upstream's spelling.
func (r restRenderer) fileURL(ns, name string, v rows.Version, k fileKind) string {
	tp := ""
	if v.Platform != string(platform.Universal) {
		tp = v.Platform
	}
	n := ns + "." + name + "-" + v.Version
	if tp != "" {
		n += "@" + tp
	}
	return r.apiBase(ns, name, tp) + url.PathEscape(v.Version) + "/" + segFile + "/" + url.PathEscape(n+k.suffix())
}

// files are a version's files as Open VSX lists them: the .vsix and its manifest always (the manifest is read from the .vsix where the
// upstream lists none, R-VSX-008), the .sha256 and the .sigzip with its key where the version has them, and its documents (Q-VSX-52).
func (r restRenderer) files(l rows.Listed, v rows.Version) map[string]string {
	ns, name := spelled(l)
	fs := map[string]string{
		fileVSIX.upstreamFile(): r.fileURL(ns, name, v, fileVSIX), fileManifest.upstreamFile(): r.fileURL(ns, name, v, fileManifest),
	}
	if v.SHA256Listed {
		fs[fileSHA256.upstreamFile()] = r.fileURL(ns, name, v, fileSHA256)
	}
	if v.SignatureListed {
		fs[fileSigzip.upstreamFile()] = r.fileURL(ns, name, v, fileSigzip)
		if v.KeyID != "" {
			fs["publicKey"] = r.repo + pathKeyPrefix + url.PathEscape(v.KeyID)
		}
	}
	loc := location{ext: folded(l), version: v.Version, platform: platform.Platform(v.Platform)}
	for _, k := range listedKinds() {
		if r.mapped[loc.as(k).stored()] {
			fs[k.upstreamFile()] = r.fileURL(ns, name, v, k)
		}
	}
	return fs
}

// engines is a version's engines as Open VSX writes them: the rows hold the vscode engine alone.
func engines(v rows.Version) map[string]string {
	if v.Engine == "" {
		return nil
	}
	return map[string]string{"vscode": v.Engine}
}

// references are the extensions of IDs with the URL of each one's document below the repository.
func (r restRenderer) references(ids []string) []restReference {
	out := make([]restReference, 0, len(ids))
	for _, s := range ids {
		if id, err := names.ParseID(s); err == nil {
			out = append(out, restReference{URL: strings.TrimSuffix(r.apiBase(id.Namespace, id.Name, ""), "/"), Namespace: id.Namespace, Extension: id.Name})
		}
	}
	return out
}

// restStamp is a time as Open VSX writes a timestamp, "" for none.
func restStamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// scope are the versions of the platform given, all of them for none; kept in the order given.
func scope(vs []rows.Version, tp string) []rows.Version {
	if tp == "" {
		return vs
	}
	var out []rows.Version
	for _, v := range vs {
		if v.Platform == tp {
			out = append(out, v)
		}
	}
	return out
}

// aliases are the versions Open VSX's aliases name among versions ordered newest first: latest the newest, preRelease the newest marked
// as a pre-release; "" for none.
func aliases(vs []rows.Version) (latest, preRelease string) {
	for _, v := range vs {
		if latest == "" {
			latest = v.Version
		}
		if v.PreRelease && preRelease == "" {
			preRelease = v.Version
		}
	}
	return latest, preRelease
}

// allVersions are the links of every version of the versions given (newest first), behind latest and pre-release, below the URL of the
// platform given: Open VSX's allVersions.
func (r restRenderer) allVersions(ns, name, tp string, vs []rows.Version) restLinks {
	base := r.apiBase(ns, name, tp)
	latest, pre := aliases(vs)
	var out restLinks
	if latest != "" {
		out = append(out, restLink{aliasLatest, base + aliasLatest})
	}
	if pre != "" {
		out = append(out, restLink{aliasPreRelease, base + aliasPreRelease})
	}
	return append(out, r.versionLinks(ns, name, tp, vs)...)
}

// versionLinks are the versions given, each once and in their order, with the URL of each one's document below that of the platform given.
func (r restRenderer) versionLinks(ns, name, tp string, vs []rows.Version) restLinks {
	base := r.apiBase(ns, name, tp)
	var out restLinks
	seen := map[string]bool{}
	for _, v := range vs {
		if !seen[v.Version] {
			seen[v.Version] = true
			out = append(out, restLink{v.Version, base + url.PathEscape(v.Version)})
		}
	}
	return out
}

// objectOptions say what an object carries besides the version itself.
type objectOptions struct {
	// tp is the platform the request named, "" for none: allVersions and versionAlias are of its versions.
	tp string
	// links has the object carry allVersions; downloads its downloads per platform; self its own URL (Open VSX's v2 query).
	links, downloads, self bool
	// ownPlatform has versionAlias name the newest of the version's own platform, as Open VSX's queries do, in place of the newest of
	// the platform the request named.
	ownPlatform bool
}

// object is one version of one platform of an extension in Open VSX's ExtensionJson, kept the versions the answer may name, newest first.
func (r restRenderer) object(l rows.Listed, kept []rows.Version, v rows.Version, o objectOptions) restObject {
	fs := restFactsOf(l)
	ns, name := spelled(l)
	inScope := scope(kept, o.tp)
	latest, pre := aliases(inScope)
	if o.ownPlatform {
		latest, pre = aliases(scope(kept, v.Platform))
	}
	out := restObject{
		Namespace: ns, Name: name, Version: v.Version, TargetPlatform: v.Platform, PreRelease: v.PreRelease, Timestamp: restStamp(v.PublishedAt),
		DisplayName: l.DisplayName, NamespaceDisplayName: cmp.Or(text(fs.NamespaceDisplayName), ns), Description: text(fs.Description),
		PublishedBy: account(fs.PublishedBy), Verified: truth(fs.Verified), VersionAlias: []string{}, Files: r.files(l, v),
		Engines: engines(v), Categories: texts(fs.Categories), Tags: texts(fs.Tags), License: text(fs.License), Homepage: text(fs.Homepage),
		Repository: sourceLink(fs.Repository), Bugs: text(fs.Bugs), Dependencies: r.references(v.Dependencies),
		BundledExtensions: r.references(v.Pack), Deprecated: truth(fs.Deprecated), Downloadable: true,
	}
	if v.Version == latest {
		out.VersionAlias = append(out.VersionAlias, aliasLatest)
	}
	if v.Version == pre {
		out.VersionAlias = append(out.VersionAlias, aliasPreRelease)
	}
	if o.links {
		out.AllVersions = r.allVersions(ns, name, o.tp, inScope)
	}
	if o.downloads {
		out.Downloads = map[string]string{}
		for _, w := range inScope {
			if w.Version == v.Version {
				out.Downloads[w.Platform] = r.fileURL(ns, name, w, fileVSIX)
			}
		}
	}
	if o.self {
		tp := ""
		if v.Platform != string(platform.Universal) {
			tp = v.Platform
		}
		out.URL = r.apiBase(ns, name, tp) + url.PathEscape(v.Version)
	}
	return out
}

// searchEntry is an extension's newest version as a hit of a search, every version of the platform given as a reference where all is set.
func (r restRenderer) searchEntry(l rows.Listed, kept []rows.Version, tp string, all bool) (restSearchEntry, bool) {
	inScope := scope(kept, tp)
	if len(inScope) == 0 {
		return restSearchEntry{}, false
	}
	v := inScope[0]
	fs := restFactsOf(l)
	ns, name := spelled(l)
	files := map[string]string{fileVSIX.upstreamFile(): r.fileURL(ns, name, v, fileVSIX)}
	loc := location{ext: folded(l), version: v.Version, platform: platform.Platform(v.Platform)}
	if r.mapped[loc.as(fileIcon).stored()] {
		files[fileIcon.upstreamFile()] = r.fileURL(ns, name, v, fileIcon)
	}
	e := restSearchEntry{
		URL: strings.TrimSuffix(r.apiBase(ns, name, ""), "/"), Files: files, Name: name, Namespace: ns, Version: v.Version,
		Timestamp: restStamp(v.PublishedAt), Verified: truth(fs.Verified), DisplayName: l.DisplayName, Description: text(fs.Description),
		Deprecated: truth(fs.Deprecated),
	}
	if all {
		for _, w := range inScope {
			tp := ""
			if w.Platform != string(platform.Universal) {
				tp = w.Platform
			}
			e.AllVersions = append(e.AllVersions, restVersionReference{
				URL: r.apiBase(ns, name, tp) + url.PathEscape(w.Version), Files: map[string]string{fileVSIX.upstreamFile(): r.fileURL(ns, name, w, fileVSIX)},
				Version: w.Version, TargetPlatform: w.Platform, Engines: engines(w),
			})
		}
	}
	return e, true
}

// newest are versions ordered as Open VSX lists them (newestFirst), as a copy.
func newest(vs []rows.Version) []rows.Version {
	out := slices.Clone(vs)
	slices.SortStableFunc(out, newestFirst)
	return out
}
