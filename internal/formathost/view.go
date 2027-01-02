package formathost

import (
	"context"
	"fmt"
	"maps"
	"path"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/packages/view"
)

// ViewAdapters adapts the view adapters of the registered formats
// (formats.Format.View) to the terms of the read model, which is a domain package
// and imports no format, and to the source of stored versions of the exposure
// check (authz.StoredPackages). The data ports are the ones the composition root
// bound.
type ViewAdapters struct {
	by      map[string]view.Adapter
	bridges map[string]viewBridge
	formats []string
	ports   formats.DataPorts
	namers  []formats.FileNamer
}

var (
	_ view.Adapters        = (*ViewAdapters)(nil)
	_ authz.StoredPackages = (*ViewAdapters)(nil)
)

// NewViewAdapters collects the adapters of the given formats; a format without one
// has no package screens and is absent.
func NewViewAdapters(fs []formats.Format, ports formats.DataPorts) *ViewAdapters {
	v := &ViewAdapters{by: map[string]view.Adapter{}, bridges: map[string]viewBridge{}, ports: ports}
	for _, f := range fs {
		if n := formats.CapabilitiesOf(f).FileNames; n != nil {
			v.namers = append(v.namers, n)
		}
		if a := f.View(); a != nil {
			id := string(f.Descriptor().ID)
			b := viewBridge{
				id: f.Descriptor().ID, a: a, ports: ports, fetch: f.Descriptor().VersionFetch, dep: formats.CapabilitiesOf(f).Deprecations, rank: formats.CapabilitiesOf(f).ViewRanker,
				emb: formats.CapabilitiesOf(f).ViewEmbedder, ranges: formats.CapabilitiesOf(f).DependencyRanges,
				latest: formats.CapabilitiesOf(f).ViewLatest, wiki: formats.CapabilitiesOf(f).ViewWikiFinder,
				marks: formats.CapabilitiesOf(f).ViewHolderMarks, current: formats.CapabilitiesOf(f).ViewCurrent,
				flags: f.Descriptor().PrereleaseFlag != "", refs: formats.CapabilitiesOf(f).ReferenceReader, speller: formats.CapabilitiesOf(f).NameSpeller,
				unread: unreadKeyOf(f),
			}
			v.bridges[id] = b
			v.by[id] = b
			if z := formats.CapabilitiesOf(f).ViewSizer; z != nil {
				v.by[id] = sizedBridge{viewBridge: b, z: z}
			}
			v.formats = append(v.formats, id)
		}
	}
	sort.Strings(v.formats)
	return v
}

// For returns the adapter of a format.
func (v *ViewAdapters) For(format string) (view.Adapter, bool) {
	a, ok := v.by[format]
	return a, ok
}

// Formats lists the formats that have an adapter, sorted.
func (v *ViewAdapters) Formats() []string { return append([]string(nil), v.formats...) }

// FileNames answers the words that name each given file or folder whose own name is a content address (formats.FileNamer, R-UI-283), for
// the answers of the management API that list files; one without such a name is absent. Each format with the hook reads the paths and
// asks for the rows of its own files alone, and shown, the caller's decision, for the files it takes its words from.
func (v *ViewAdapters) FileNames(ctx context.Context, files []formats.FileRef, shown formats.Shown) (map[formats.FileRef]string, error) {
	out := map[formats.FileRef]string{}
	if len(files) == 0 {
		return out, nil
	}
	for _, n := range v.namers {
		got, err := n.FileNames(ctx, v.ports, files, shown)
		if err != nil {
			return nil, fmt.Errorf("the names of files at a content address: %w", err)
		}
		maps.Copy(out, got)
	}
	return out, nil
}

// FolderVersions names the folders whose own name is a version no person recognises, a commit (formats.VersionNamer, R-UI-283), by the
// refs and the time its package's page names the version by; a folder that is none, and one nothing names, is absent. repoOf answers the
// repository of a name. A folder of a version is one whose files its format gives a version of that name and its parent's do not. shown is
// the caller's decision over a file of each folder: a version that is kept from the caller is not named, whatever lists its folder. One read
// per repository, none where no folder is such a one.
func (v *ViewAdapters) FolderVersions(ctx context.Context, repoOf func(context.Context, qname.Repo) (formats.RepoRef, bool, error), folders []formats.FileRef, shown formats.Shown) (map[formats.FileRef]formats.VersionName, error) {
	repos := map[qname.Repo]formats.RepoRef{}
	of := map[formats.FileRef]formats.NameVersion{}
	var probes []formats.FileRef
	for _, f := range folders {
		repo, asked := repos[f.Repo]
		if !asked {
			r, ok, err := repoOf(ctx, f.Repo)
			if err != nil {
				return nil, err
			}
			if ok {
				repo = r
			}
			repos[f.Repo] = repo
		}
		if nv, ok := folderVersion(repo.Format, f.Path); ok {
			of[f] = nv
			probes = append(probes, versionFile(f))
		}
	}
	out := make(map[formats.FileRef]formats.VersionName, len(of))
	listed, err := shown.Of(ctx, probes)
	if err != nil {
		return nil, err
	}
	byRepo := map[qname.Repo][]formats.NameVersion{}
	for f, nv := range of {
		if listed[versionFile(f)] {
			byRepo[f.Repo] = append(byRepo[f.Repo], nv)
		}
	}
	for name, asked := range byRepo {
		names, err := formats.CapabilitiesFor(repos[name].Format).VersionNamer.VersionNames(ctx, v.ports, repos[name], asked)
		if err != nil {
			return nil, fmt.Errorf("the names of the versions of %s: %w", name, err)
		}
		for f, nv := range of {
			if n, ok := names[nv]; ok && f.Repo == name {
				out[f] = n
			}
		}
	}
	return out, nil
}

// versionFile is the path of a file in the folder, whose version is the folder's where the folder is a version's.
func versionFile(f formats.FileRef) formats.FileRef {
	return formats.FileRef{Repo: f.Repo, Path: path.Join(f.Path, "x")}
}

// folderVersion is the version a folder holds and is named by, in a format whose versions are hashes; ok is false for every other folder.
func folderVersion(id formats.ID, folder string) (formats.NameVersion, bool) {
	f, ok := formats.Lookup(string(id))
	if !ok || folder == "" || formats.CapabilitiesFor(id).VersionNamer == nil {
		return formats.NameVersion{}, false
	}
	parent, last := path.Split(folder)
	in := f.Classify(formats.Path{Path: path.Join(folder, "x")})
	if in.Package == "" || in.Version != last || f.Classify(formats.Path{Path: path.Join(parent, "x")}).Version == last {
		return formats.NameVersion{}, false
	}
	return formats.NameVersion{Name: in.Package, Version: last}, true
}

// Stored implements [authz.StoredPackages]: the view adapter of the repository's format says what a
// local or a remote repository stores of the package (R-EP-016, Q-EP-61). A virtual repository
// stores nothing of its own and a format without a view adapter lists nothing: both answer
// unlisted, which the check turns into the warning stored_versions_not_listed.
func (v *ViewAdapters) Stored(ctx context.Context, repo authz.StoredRepo, pkg string, limit int, withTags bool) (authz.StoredPackage, error) {
	b, ok := v.bridges[repo.Format]
	class := formats.Class(repo.Class)
	if !ok || (class != formats.Local && class != formats.Remote) {
		return authz.StoredPackage{}, nil
	}
	st, err := b.a.Stored(ctx, b.ports, formats.StoredQuery{
		Repo:    formats.RepoRef{ID: repo.ID, Name: repo.Name, Class: class, Format: formats.ID(repo.Format)},
		Package: pkg, Limit: limit, Tags: withTags,
	})
	if err != nil {
		return authz.StoredPackage{}, fmt.Errorf("stored versions of %s in %s: %w", pkg, repo.Name, err)
	}
	return authz.StoredPackage{Listed: true, Versions: st.Versions, Tags: st.Tags}, nil
}

type viewBridge struct {
	id    formats.ID
	a     formats.ViewAdapter
	ports formats.DataPorts
	fetch formats.VersionFetch
	// dep finds the deprecated versions of a format that has them (formats.DeprecationFinder); nil for one that has none.
	dep formats.DeprecationFinder
	// rank is the format's ranked search (formats.ViewRanker), nil for a format whose matches all rank 0.
	rank formats.ViewRanker
	// emb reads the files a version's package embeds (formats.ViewEmbedder), nil for a format whose packages embed none.
	emb formats.ViewEmbedder
	// ranges reads a dependency's range as the format's client does (formats.DependencyRanges), nil for a format whose versions name no
	// dependencies.
	ranges formats.DependencyRanges
	// latest names a package's latest version (formats.ViewLatestNamer), nil for a format whose latest is the last by its order.
	latest formats.ViewLatestNamer
	// wiki finds versions by their wiki text (formats.ViewWikiFinder), nil for a format whose search reads no wiki.
	wiki formats.ViewWikiFinder
	// marks marks the copy of a version one repository holds (formats.ViewHolderMarker), nil for a format whose copies carry no mark.
	marks formats.ViewHolderMarker
	// current names the version a remote's stored index lists as current (formats.ViewCurrenter), nil for a format without such a state.
	current formats.ViewCurrenter
	// flags is true for a format whose data marks a pre-release beside its number (catalog.Facts.PrereleaseFlag, Q-ARCH-1507).
	flags bool
	// refs reads the texts other formats' documents name the format's artifacts by (formats.ReferenceReader), nil for a format no document
	// names; speller names the canonical spelling of a name in a remote (formats.NameSpeller), nil for a format whose names have one.
	refs    formats.ReferenceReader
	speller formats.NameSpeller
	// unread is the key of the mark of a remote's file Quader could not read (formats.PropertyUnread), "" for a format without properties.
	unread string
}

var (
	_ view.Embedder        = viewBridge{}
	_ view.RangeReader     = viewBridge{}
	_ view.ReferenceReader = viewBridge{}
	_ view.LatestNamer     = viewBridge{}
	_ view.WikiFinder      = viewBridge{}
	_ view.HolderMarker    = viewBridge{}
	_ view.Currenter       = viewBridge{}
	_ view.Flagger         = viewBridge{}
	_ view.UnreadMarker    = viewBridge{}
)

// UnreadKey is the key of the mark of a file Quader could not read (storage.md Q-STOR-2210).
func (b viewBridge) UnreadKey() string { return b.unread }

// FlagsPrereleases reports whether the format's data marks a pre-release beside its number (catalog.Facts.PrereleaseFlag): the view then
// reads the stored flag of its version rows (Q-ARCH-1507).
func (b viewBridge) FlagsPrereleases() bool { return b.flags }

// FindWiki asks the format for the versions whose wiki text matches (formats.ViewWikiFinder, R-API-029); a format without the hook
// finds none and reads nothing.
func (b viewBridge) FindWiki(ctx context.Context, f view.Find, limit int) ([]int64, error) {
	if b.wiki == nil || f.Text == "" {
		return nil, nil
	}
	ids, err := b.wiki.FindWiki(ctx, b.ports, formats.ViewFind{Repos: f.Repos, Text: f.Text}, limit)
	return toInt64(ids), err
}

// LatestOf asks the format which stored versions it names the latest of each package, by the id of the version the order chose
// (formats.ViewLatestNamer, R-HF-014); a format without the hook names none and reads nothing.
func (b viewBridge) LatestOf(ctx context.Context, vs []view.Version) (map[int64][]string, error) {
	if b.latest == nil || len(vs) == 0 {
		return nil, nil
	}
	got, err := b.latest.ViewLatest(ctx, b.ports, viewVersions(vs))
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]string, len(got))
	for id, names := range got {
		out[int64(id)] = names
	}
	return out, nil
}

// HolderMarks asks the format for the marks of the copies the rows are (formats.ViewHolderMarker, formats/terraform.md Q-TF-109); a
// format without the hook marks none and reads nothing.
func (b viewBridge) HolderMarks(ctx context.Context, vs []view.Version) (map[int64][]string, error) {
	if b.marks == nil || len(vs) == 0 {
		return nil, nil
	}
	got, err := b.marks.ViewHolderMarks(ctx, b.ports, viewVersions(vs))
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]string, len(got))
	for id, names := range got {
		out[int64(id)] = names
	}
	return out, nil
}

// CurrentOf asks the format which version of the package each remote's stored index lists as current (formats.ViewCurrenter,
// formats/cran.md Q-CRAN-120); ok is false for a format without the hook, which reads nothing.
func (b viewBridge) CurrentOf(ctx context.Context, pkg string, remotes []view.Repo) (map[int64]string, bool, error) {
	if b.current == nil {
		return nil, false, nil
	}
	refs := make([]formats.RepoRef, len(remotes))
	for i, r := range remotes {
		refs[i] = formats.RepoRef{ID: r.ID, Name: r.Name, Class: r.Class, Format: b.id}
	}
	got, err := b.current.ViewCurrent(ctx, b.ports, pkg, refs)
	return got, true, err
}

// RangeHolds says whether a dependency's range holds a version as the format's client reads it (R-API-086, Q-API-490); a format whose
// versions name no dependencies reads no range.
func (b viewBridge) RangeHolds(rng, v string) view.Holds {
	if b.ranges == nil {
		return view.HoldsUnknown
	}
	switch b.ranges.RangeHolds(rng, v) {
	case formats.RangeHolds:
		return view.HoldsYes
	case formats.RangeOutside:
		return view.HoldsNo
	}
	return view.HoldsUnknown
}

// ReadReference reads a text that names an artifact of the format (formats.ReferenceReader, R-HELM-022); a format without references reads
// none.
func (b viewBridge) ReadReference(text string) (view.Reference, bool) {
	if b.refs == nil {
		return view.Reference{}, false
	}
	r, ok := b.refs.ReadReference(text)
	if !ok {
		return view.Reference{}, false
	}
	out := view.Reference{Host: r.Host, Name: r.Name, Version: r.Version}
	if r.Digest != "" {
		d, ok := blob.ParseDigest(strings.TrimPrefix(r.Digest, "sha256:"))
		if !ok {
			return view.Reference{}, false
		}
		out.Digest = d[:]
	}
	return out, true
}

// ReferencedAt is the referenced package's name in a remote repository of the upstream (formats.ReferenceReader), by the registry and
// the name alone.
func (b viewBridge) ReferencedAt(upstreamURL string, r view.Reference) (string, bool) {
	if b.refs == nil {
		return "", false
	}
	return b.refs.ReferencedAt(upstreamURL, formats.Reference{Host: r.Host, Name: r.Name, Version: r.Version})
}

// StoredName is the canonical spelling of a name in a remote repository of the upstream (formats.NameSpeller).
func (b viewBridge) StoredName(upstreamURL, name string) string {
	if b.speller == nil {
		return name
	}
	canonical, _ := b.speller.NameSpellings(upstreamURL, name)
	return canonical
}

// Embedded reads a file a version's package embeds (R-NUGET-038); a format whose packages embed none has none.
func (b viewBridge) Embedded(ctx context.Context, v view.Version, file string) ([]byte, bool, error) {
	if b.emb == nil {
		return nil, false, nil
	}
	return b.emb.ViewEmbedded(ctx, b.ports, formats.ViewVersion{ID: formats.VersionID(v.ID), Repo: repoOfVersion(v), Package: v.Package, Version: v.Version}, file)
}

// Deprecated asks the format for its stored versions that are deprecated (R-API-085); a format without them has none.
func (b viewBridge) Deprecated(ctx context.Context, repos []string, limit int) ([]int64, error) {
	if b.dep == nil {
		return nil, nil
	}
	ids, err := b.dep.DeprecatedVersions(ctx, b.ports, repos, limit)
	return toInt64(ids), err
}

// Fetch is the format's rule of what a fetch of one of its versions is (R-API-079), by the name the statements read.
func (b viewBridge) Fetch() view.FetchRule {
	switch b.fetch {
	case formats.FetchAnyFile:
		return view.FetchAnyFile
	case formats.FetchDocument:
		return view.FetchDocument
	case formats.FetchLeadName:
		return view.FetchLeadName
	}
	return view.FetchLeadFile
}

// sizedBridge is the bridge of a format that reports the size of its versions (formats.ViewSizer): only such a format has a
// Sizes method, so the core asks no other.
type sizedBridge struct {
	viewBridge
	z formats.ViewSizer
}

var _ view.Sizer = sizedBridge{}

func (b sizedBridge) Sizes(ctx context.Context, vs []view.Version) (map[int64]view.Size, error) {
	got, err := b.z.ViewSizes(ctx, b.ports, viewVersions(vs))
	if err != nil {
		return nil, err
	}
	out := make(map[int64]view.Size, len(got))
	for id, n := range got {
		out[int64(id)] = view.Size{Bytes: n.Bytes, Partial: n.Partial, Unknown: n.Unknown}
	}
	return out, nil
}

func (b viewBridge) Compare(x, y string) int  { return b.a.Compare(x, y) }
func (b viewBridge) SortKey(v string) []byte  { return b.a.SortKey(v) }
func (b viewBridge) Prerelease(v string) bool { return b.a.Prerelease(v) }

func (b viewBridge) Describe(ctx context.Context, vs []view.Version, want view.Fields, visible func(string) bool) (map[int64]view.Data, error) {
	in := viewVersions(vs)
	var f formats.ViewFields
	if want&view.FieldSummary != 0 {
		f |= formats.ViewSummary
	}
	if want&view.FieldDetails != 0 {
		f |= formats.ViewDetails
	}
	if want&view.FieldReadme != 0 {
		f |= formats.ViewReadme
	}
	if want&view.FieldFacts != 0 {
		f |= formats.ViewFacts
	}
	got, err := b.a.Describe(ctx, b.ports, in, f, visible)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]view.Data, len(got))
	for id, d := range got {
		out[int64(id)] = view.Data{
			Description: d.Description, Keywords: d.Keywords, Deprecation: deprecationOf(d.Deprecation), Unlisted: d.Unlisted, Yanked: yankOf(d.Yanked),
			Licenses: d.Licenses, HasReadme: d.HasReadme,
			Metadata: d.Metadata, WikiMetadata: d.WikiMetadata, ContentMetadata: d.ContentMetadata, ContentPaths: d.ContentPaths,
			OutsideMetadata: d.OutsideMetadata, Runs: runsOf(d.Runs),
			Readme: d.Readme, ReadmeFile: d.ReadmeFile, ReadmeHTML: d.ReadmeHTML, ReadmeText: d.ReadmeText, ReadmeBase: d.ReadmeBase,
			ContentKey: d.ContentKey, Incomplete: d.Incomplete, UnreadFile: d.UnreadFile,
		}
	}
	return out, nil
}

func (b viewBridge) Find(ctx context.Context, f view.Find, limit int) ([]int64, error) {
	ids, err := b.a.Find(ctx, b.ports, formats.ViewFind{Repos: f.Repos, Text: f.Text, Keyword: f.Keyword}, limit)
	return toInt64(ids), err
}

// FindRanked implements view.Ranker: the format's ranks where it ranks ([formats.ViewRanker], R-ANS-057), else every match it finds
// ranked 0.
func (b viewBridge) FindRanked(ctx context.Context, f view.Find, limit int) ([]view.Match, error) {
	in := formats.ViewFind{Repos: f.Repos, Text: f.Text, Keyword: f.Keyword}
	if b.rank != nil {
		got, err := b.rank.FindRanked(ctx, b.ports, in, limit)
		out := make([]view.Match, len(got))
		for i, m := range got {
			out[i] = view.Match{ID: int64(m.ID), Rank: m.Rank}
		}
		return out, err
	}
	ids, err := b.a.Find(ctx, b.ports, in, limit)
	out := make([]view.Match, len(ids))
	for i, id := range ids {
		out[i] = view.Match{ID: int64(id)}
	}
	return out, err
}

func (b viewBridge) Withheld(ctx context.Context, repos []string) ([]int64, error) {
	ids, err := b.a.Withheld(ctx, b.ports, repos)
	return toInt64(ids), err
}

// deprecationOf is a format's deprecation in the terms of the read model.
func deprecationOf(d *formats.Deprecation) *view.Deprecation {
	if d == nil {
		return nil
	}
	out := &view.Deprecation{Package: d.Package, Message: d.Message, Reasons: d.Reasons}
	if a := d.Alternate; a != nil {
		out.Alternate = &view.Alternate{Package: a.Package, Range: a.Range}
	}
	return out
}

// yankOf is a format's yank in the terms of the read model.
func yankOf(y *formats.Yank) *view.Yank {
	if y == nil {
		return nil
	}
	return &view.Yank{Reason: y.Reason}
}

// runsOf is what a format says a version runs in the terms of the read model; nil, which says that it is not known, stays nil.
func runsOf(runs []formats.Run) []view.Run {
	if runs == nil {
		return nil
	}
	out := make([]view.Run, len(runs))
	for i, r := range runs {
		out[i] = view.Run{Kind: string(r.Kind), Names: r.Names}
	}
	return out
}

// viewVersions are the read model's versions in the terms of the format contract.
func viewVersions(vs []view.Version) []formats.ViewVersion {
	out := make([]formats.ViewVersion, len(vs))
	for i, v := range vs {
		out[i] = formats.ViewVersion{ID: formats.VersionID(v.ID), Repo: repoOfVersion(v), Package: v.Package, Version: v.Version}
	}
	return out
}

// repoOfVersion is the repository of a read model's version as the format contract names it: its id, name, class and format, so that a
// format reads a local repository's rows by its class (formats/huggingface.md R-HF-014's ViewLatest).
func repoOfVersion(v view.Version) formats.RepoRef {
	return formats.RepoRef{ID: v.RepoID, Name: nameOf(v.Repo), Class: v.Class, Format: formats.ID(v.Format)}
}

func toInt64(in []formats.VersionID) []int64 {
	out := make([]int64, len(in))
	for i, id := range in {
		out[i] = int64(id)
	}
	return out
}

// nameOf reads the qualified name "<project>/<key>" the package views use as the repository key; a string that
// is none gives the zero name.
func nameOf(k string) qname.Repo {
	r, _ := qname.ParseRepo(k)
	return r
}
