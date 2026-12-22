package vsx

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
)

// The package screens of the format (R-VSX-025): a package is an extension by its folded ID, a version one version of it with a .vsix per
// target platform. What a version shows is read from the rows a remote wrote of the upstream's documents (the extension's facts, each
// platform's row) and from its live .vsix files (each platform's signature check, and the readme and the icon out of the .vsix the page
// speaks for: universal where it is stored, else the first platform). The members of its metadata:
//
//	kind          "vsx-extension"
//	extension     id (as the upstream spells it), namespace, name, displayName, namespaceDisplayName, verified (the upstream's claim,
//	              H-4445), publishedBy, description, license, homepage, repository, bugs, categories, tags, uuid (Quader's gallery ID,
//	              R-VSX-009)
//	version       engine, preRelease (Open VSX's flag, not SemVer's), published (the newest platform's upstream time)
//	platforms     each platform the upstream lists or the repository stores: platform, published, preRelease, signatureListed, and for a
//	              stored .vsix stored, path, signature (verified, not_signed, key_unavailable) and keyId
//	dependencies  the IDs of extensionDependencies, as the upstream wrote them
//	pack          the IDs of extensionPack, as the upstream wrote them
//	hasIcon       the .vsix names an icon, which ViewEmbedded reads
//
// The deprecation is Open VSX's `deprecated` of the extension's document, the replacement its `replacement` (R-API-085): a whole
// extension, every version of it.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{f: f} }

type viewAdapter struct{ f *Format }

var (
	_ formats.ViewAdapter  = viewAdapter{}
	_ formats.ViewEmbedder = (*Format)(nil)
)

// The bounds of what the page reads out of a .vsix: a readme of 64 KiB (the README of a package's page, R-API-029) and an icon of 1 MiB
// (vsix.MaxMember).
const (
	maxReadme = 64 << 10
	maxIcon   = vsix.MaxMember
)

// The members of a version's metadata.
const (
	memberKind         = "kind"
	memberExtension    = "extension"
	memberVersion      = "version"
	memberPlatforms    = "platforms"
	memberDependencies = "dependencies"
	memberPack         = "pack"
	memberHasIcon      = "hasIcon"
	kindExtension      = "vsx-extension"
)

// Compare orders versions by SemVer 2.0's precedence (R-VSX-003); two versions equal but for build metadata by their text, a string that is
// no version before every version.
func (viewAdapter) Compare(a, b string) int { return version.CompareStrings(a, b) }

// SortKey is the stored key of a version (version.Key).
func (viewAdapter) SortKey(v string) []byte { return version.Key(v) }

// prereleaseFlag is the format's catalog.Facts.PrereleaseFlag: the fact of a version's data that makes it a pre-release beside its number.
const prereleaseFlag = "the .vsix's Microsoft.VisualStudio.Code.PreRelease, Open VSX's preRelease"

// Prerelease is a SemVer pre-release (`1.2.0-beta.1`), the half of the format's pre-release its number says. The other half is Open VSX's
// flag (prereleaseFlag), a fact of the .vsix that a string does not carry: the version's row stores it where the .vsix creates the version
// (joinVersion), and the lists, the page, the latest version and the cleanup read the stored answer (Q-VSX-114).
func (viewAdapter) Prerelease(v string) bool {
	p, err := version.Parse(v)
	return err == nil && p.IsPreRelease()
}

// Stored lists the versions a repository serves of an extension: those with a live .vsix, newest first.
func (a viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class == formats.Virtual || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := viewPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live .vsix.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions whose extension's display name or description contains the text in any case (R-API-062); an extension's tags
// are the upstream's words and not keywords a client searches by, so a keyword finds none.
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if f.Text == "" || len(f.Repos) == 0 {
		return nil, nil
	}
	st, err := viewPort(ports)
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

// Describe reads what the screens show of versions (the members at the top of this file): each repository's extensions in two
// statements, with ViewDetails the versions' .vsix files in a third, and with ViewReadme or ViewFacts the readme and the icon out of the
// .vsix each version speaks for.
func (a viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	byRepo := map[int64][]string{}
	var ids []int64
	for _, v := range vs {
		if v.Repo.Class == formats.Virtual {
			continue
		}
		if !slices.Contains(byRepo[v.Repo.ID], v.Package) {
			byRepo[v.Repo.ID] = append(byRepo[v.Repo.ID], v.Package)
		}
		ids = append(ids, int64(v.ID))
	}
	if len(ids) == 0 {
		return out, nil
	}
	st, err := viewPort(ports)
	if err != nil {
		return nil, err
	}
	listed := map[int64]map[string]rows.Listed{}
	for repo, folded := range byRepo {
		ls, err := st.Extensions(ctx, nil, repo, folded)
		if err != nil {
			return nil, err
		}
		listed[repo] = map[string]rows.Listed{}
		for _, l := range ls {
			listed[repo][l.Folded] = l
		}
	}
	files := map[int64][]rows.ViewFile{}
	if want.Has(formats.ViewDetails) {
		all, err := st.ViewFiles(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, f := range all {
			files[f.VersionID] = append(files[f.VersionID], f)
		}
	}
	for _, v := range vs {
		l, ok := listed[v.Repo.ID][v.Package]
		if !ok || v.Repo.Class == formats.Virtual {
			continue
		}
		d := describe(l, v, files[int64(v.ID)], want)
		if want.Has(formats.ViewDetails) && (want.Has(formats.ViewReadme) || want.Has(formats.ViewFacts)) {
			if err := a.readAssets(ctx, st, files[int64(v.ID)], want, &d); err != nil {
				return nil, err
			}
		}
		out[v.ID] = d
	}
	return out, nil
}

// readAssets reads the readme, and whether there is an icon, out of the .vsix a version speaks for.
func (a viewAdapter) readAssets(ctx context.Context, st Store, files []rows.ViewFile, want formats.ViewFields, d *formats.ViewData) error {
	f, ok := speaking(files)
	if !ok {
		return nil
	}
	as, err := st.ViewAssets(ctx, f, a.f.limits(), map[string]int64{vsix.AssetDetails: maxReadme, vsix.AssetIcon: 0})
	if err != nil {
		return err
	}
	if _, ok := as[vsix.AssetIcon]; ok {
		d.Metadata[memberHasIcon] = true
	}
	r, ok := as[vsix.AssetDetails]
	if !ok || len(bytes.TrimSpace(r.Data)) == 0 || !utf8.Valid(r.Data) {
		return nil
	}
	d.HasReadme = true
	if want.Has(formats.ViewReadme) {
		d.Readme, d.ReadmeFile, d.ReadmeText = string(r.Data), path.Base(r.Name), !markdownFile(r.Name)
		if r.Cut {
			d.Readme = strings.ToValidUTF8(d.Readme, "")
		}
	}
	return nil
}

// speaking is the .vsix a version's readme and icon are read from: the universal one, else the first platform's.
func speaking(files []rows.ViewFile) (rows.ViewFile, bool) {
	for _, f := range files {
		if f.Platform == string(platform.Universal) {
			return f, true
		}
	}
	if len(files) == 0 {
		return rows.ViewFile{}, false
	}
	return files[0], true
}

// markdownFile reports a readme the screens render as Markdown: vsce writes README.md as extension/readme.md; another name of .md or
// .markdown too. Any other is shown as text.
func markdownFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// ViewEmbedded reads the icon a version's .vsix names (R-VSX-025): out of the .vsix the page speaks for, within maxIcon. Which bytes are
// served, and as what, is the API's to decide (an icon only as PNG or JPEG by its bytes); a licence file is not read, the licence is the
// extension's fact.
func (f *Format) ViewEmbedded(ctx context.Context, ports formats.DataPorts, v formats.ViewVersion, file string) ([]byte, bool, error) {
	if file != formats.EmbeddedIcon || v.Repo.Class == formats.Virtual {
		return nil, false, nil
	}
	st, err := viewPort(ports)
	if err != nil {
		return nil, false, err
	}
	files, err := st.ViewFiles(ctx, []int64{int64(v.ID)})
	if err != nil {
		return nil, false, err
	}
	sf, ok := speaking(files)
	if !ok {
		return nil, false, nil
	}
	as, err := st.ViewAssets(ctx, sf, f.limits(), map[string]int64{vsix.AssetIcon: maxIcon})
	if err != nil {
		return nil, false, err
	}
	icon, ok := as[vsix.AssetIcon]
	if !ok || icon.Cut {
		return nil, false, nil
	}
	return icon.Data, true, nil
}

// extensionView is the member extension.
type extensionView struct {
	ID                   string   `json:"id"`
	Namespace            string   `json:"namespace"`
	Name                 string   `json:"name"`
	DisplayName          string   `json:"displayName,omitempty"`
	NamespaceDisplayName string   `json:"namespaceDisplayName,omitempty"`
	Verified             bool     `json:"verified"`
	PublishedBy          string   `json:"publishedBy,omitempty"`
	Description          string   `json:"description,omitempty"`
	License              string   `json:"license,omitempty"`
	Homepage             string   `json:"homepage,omitempty"`
	Repository           string   `json:"repository,omitempty"`
	Bugs                 string   `json:"bugs,omitempty"`
	Categories           []string `json:"categories"`
	Tags                 []string `json:"tags"`
	UUID                 string   `json:"uuid"`
}

// versionView is the member version.
type versionView struct {
	Engine     string     `json:"engine,omitempty"`
	PreRelease bool       `json:"preRelease"`
	Published  *time.Time `json:"published,omitempty"`
}

// platformView is one entry of the member platforms.
type platformView struct {
	Platform        string     `json:"platform"`
	Published       *time.Time `json:"published,omitempty"`
	PreRelease      bool       `json:"preRelease"`
	SignatureListed bool       `json:"signatureListed"`
	Stored          bool       `json:"stored"`
	Path            string     `json:"path,omitempty"`
	Signature       string     `json:"signature,omitempty"`
	KeyID           string     `json:"keyId,omitempty"`
}

// viewFacts are the members of an extension's facts the page shows.
type viewFacts struct {
	Description          json.RawMessage `json:"description"`
	License              json.RawMessage `json:"license"`
	Homepage             json.RawMessage `json:"homepage"`
	Repository           json.RawMessage `json:"repository"`
	Bugs                 json.RawMessage `json:"bugs"`
	Categories           json.RawMessage `json:"categories"`
	Tags                 json.RawMessage `json:"tags"`
	Verified             json.RawMessage `json:"verified"`
	Deprecated           json.RawMessage `json:"deprecated"`
	Replacement          json.RawMessage `json:"replacement"`
	NamespaceDisplayName json.RawMessage `json:"namespaceDisplayName"`
	PublishedBy          json.RawMessage `json:"publishedBy"`
}

// describe is what the screens show of one version: the summary from the extension's facts, with ViewDetails the metadata from the
// version's rows and its live files.
func describe(l rows.Listed, v formats.ViewVersion, files []rows.ViewFile, want formats.ViewFields) formats.ViewData {
	var fs viewFacts
	_ = json.Unmarshal(l.Facts, &fs) // the facts are the encoder's own JSON; a member of another type reads as none
	d := formats.ViewData{Description: flat(text(fs.Description)), Keywords: visibleTags(texts(fs.Tags)), Deprecation: deprecationOf(fs)}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	ext := extensionOfRow(l, fs)
	if ext.License != "" {
		d.Licenses = []string{ext.License}
	}
	var rs []rows.Version
	for _, r := range l.Versions {
		if r.Version == v.Version {
			rs = append(rs, r)
		}
	}
	vv, ps := platformsOf(rs, files)
	deps, pack := []string{}, []string{}
	for _, r := range rs {
		deps = union(deps, r.Dependencies)
		pack = union(pack, r.Pack)
	}
	d.Metadata = map[string]any{
		memberKind: kindExtension, memberExtension: ext, memberVersion: vv, memberPlatforms: ps,
		memberDependencies: deps, memberPack: pack,
	}
	d.ContentKey = contentKey(l.Folded, v.Version, files)
	return d
}

// extensionOfRow is the member extension of an extension's row.
func extensionOfRow(l rows.Listed, fs viewFacts) extensionView {
	fns, fname, _ := strings.Cut(l.Folded, ".")
	ns, name := l.Namespace, l.Name
	if ns == "" || name == "" {
		ns, name = fns, fname
	}
	id := names.ID{Namespace: ns, Name: name}
	return extensionView{
		ID: id.String(), Namespace: ns, Name: name, DisplayName: l.DisplayName, NamespaceDisplayName: text(fs.NamespaceDisplayName),
		Verified: truth(fs.Verified), PublishedBy: publisherOf(fs.PublishedBy), Description: text(fs.Description),
		License: strings.TrimSpace(text(fs.License)), Homepage: text(fs.Homepage), Repository: sourceLink(fs.Repository),
		Bugs: text(fs.Bugs), Categories: texts(fs.Categories), Tags: visibleTags(texts(fs.Tags)), UUID: names.ExtensionUUID(id),
	}
}

// platformsOf are the members version and platforms of a version's rows and its live files: every platform the upstream lists, and one
// the repository stores whose row the upstream dropped, in Open VSX's order of the platforms.
func platformsOf(rs []rows.Version, files []rows.ViewFile) (versionView, []platformView) {
	var vv versionView
	ps := []platformView{}
	at := map[string]int{}
	for _, r := range rs {
		p := platformView{Platform: r.Platform, PreRelease: r.PreRelease, SignatureListed: r.SignatureListed}
		if !r.PublishedAt.IsZero() {
			t := r.PublishedAt.UTC()
			p.Published = &t
			if vv.Published == nil || t.After(*vv.Published) {
				vv.Published = &t
			}
		}
		vv.PreRelease = vv.PreRelease || r.PreRelease
		if vv.Engine == "" || r.Platform == string(platform.Universal) {
			vv.Engine = r.Engine
		}
		at[r.Platform] = len(ps)
		ps = append(ps, p)
	}
	for _, f := range files {
		i, ok := at[f.Platform]
		if !ok {
			i = len(ps)
			at[f.Platform] = i
			ps = append(ps, platformView{Platform: f.Platform})
		}
		ps[i].Stored, ps[i].Path, ps[i].Signature, ps[i].KeyID = true, f.Path, f.Signature, f.KeyID
	}
	order := platform.All()
	slices.SortFunc(ps, func(a, b platformView) int {
		return slices.Index(order, platform.Platform(a.Platform)) - slices.Index(order, platform.Platform(b.Platform))
	})
	return vv, ps
}

// contentKey names the files of a copy of the version: each stored platform's path and blob, so that two copies share it exactly when they
// hold the same .vsix files. "" without a stored file.
func contentKey(folded, v string, files []rows.ViewFile) string {
	if len(files) == 0 {
		return ""
	}
	parts := make([]string, 0, len(files))
	for _, f := range files {
		parts = append(parts, f.Platform+" "+hex.EncodeToString(f.SHA256))
	}
	slices.Sort(parts)
	return "vsx " + folded + "@" + v + " " + strings.Join(parts, " ")
}

// deprecationOf is the extension's deprecation (R-API-085): Open VSX deprecates a whole extension, and names its replacement by the
// address of the replacement's page; an address of an extension's page names that extension, any other address nothing (Q-VSX-74): the
// page's banner says the deprecation in the reader's language and never an English sentence the server made up.
func deprecationOf(fs viewFacts) *formats.Deprecation {
	if !truth(fs.Deprecated) {
		return nil
	}
	d := &formats.Deprecation{Package: true}
	var r struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(fs.Replacement, &r) == nil {
		if id, ok := replacementID(r.URL); ok {
			d.Alternate = &formats.DeprecationAlternate{Package: id}
		}
	}
	return d
}

// replacementID is the extension an address of Open VSX's page names: …/extension/<ns>/<ext>.
func replacementID(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) < 3 || segs[len(segs)-3] != "extension" {
		return "", false
	}
	id, err := names.ParseID(segs[len(segs)-2] + "." + segs[len(segs)-1])
	if err != nil {
		return "", false
	}
	return id.String(), true
}

// publisherOf is the name of the upstream's publisher account: its full name, else its login.
func publisherOf(raw json.RawMessage) string {
	var p struct {
		LoginName string `json:"loginName"`
		FullName  string `json:"fullName"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return ""
	}
	if p.FullName != "" {
		return p.FullName
	}
	return p.LoginName
}

// visibleTags are the tags a person reads: vsce's own markers (__web_extension, __ext_…) are left out.
func visibleTags(tags []string) []string {
	out := []string{}
	for _, t := range tags {
		if !strings.HasPrefix(t, "__") && t != "" {
			out = append(out, t)
		}
	}
	return out
}

// union is a with each of b it lacks, compared without case, in b's order.
func union(a, b []string) []string {
	for _, s := range b {
		if !slices.ContainsFunc(a, func(x string) bool { return strings.EqualFold(x, s) }) {
			a = append(a, s)
		}
	}
	return a
}

// flat is a text on one line, as a list shows it.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// viewPort is the data port of the screens.
func viewPort(ports formats.DataPorts) (Store, error) {
	if ports == nil {
		return portOf(nil)
	}
	return portOf(ports.FormatData(ID))
}
