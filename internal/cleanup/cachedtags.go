package cleanup

import (
	"context"
	"encoding/hex"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repository"
)

// The cached tags of a remote OCI or Ollama repository (formats/oci.md R-OCI-036, Q-OCI-342; formats/ollama.md R-OLL-012, Q-OLL-64):
// such a repository keeps a tag as the metadata cache entry `<name>/_tags/<tag>` and its content as the items `<name>/_manifests/<digest>`
// and `<name>/_blobs/<digest>`, with no version row. A rule's unit there is a tag the repository lists, named by the negative id of its
// entry as the listing names it; its fetch date stands where a version's creation does and the pulls of its manifest where a version's
// downloads do. Its removal is the cache's own (storage.md R-STOR-045): the entry, and the manifests and blobs of its content that no
// other cached tag of the name reaches, removed for good through the item store; the garbage collection frees the content once nothing
// else holds it. A client's next pull of the tag fetches it again from the upstream, as any cache miss.
//
// The two formats share the layout and the graph; cacheLayout is where they differ.

// cacheLayout is what a format's remote cache adds to the shared graph.
type cacheLayout struct {
	// attachments: an attachment tag (R-SIG-024) goes with the manifest it names, and a referrer with its subject (OCI). Ollama has
	// neither, and a tag of the form `sha256-<hex>` is a tag like any other there.
	attachments bool
	// childBlobs: a list's child is a model stored as a blob of the name, `<name>/_blobs/<digest>` (Ollama, Q-OLL-8), not as a manifest
	// item; it is a manifest of the graph all the same.
	childBlobs bool
	// dropRows drops the rows of the manifests a removal takes, where the format's storage hook keeps a remote's rows (Ollama's hook is a
	// local repository's, R-OLL-005); nil where the hook takes them with the manifest's item (OCI, R-OCI-007).
	dropRows func(ctx context.Context, qs *q.Queries, repoID int64, name string, ds []digest) error
}

// cacheLayoutFor is the cache layout of a format whose remote repositories keep their tags as cache entries; ok is false for every
// other format.
func cacheLayoutFor(format string) (cacheLayout, bool) {
	switch format {
	case "oci":
		return cacheLayout{attachments: true}, true
	case "ollama":
		return cacheLayout{childBlobs: true, dropRows: dropOllamaRows}, true
	}
	return cacheLayout{}, false
}

// cacheLayoutOf is the cache layout of a repository whose units are cached tags; ok is false for every other repository.
func cacheLayoutOf(repo repository.Repository) (cacheLayout, bool) {
	if repo.Class != repository.Remote {
		return cacheLayout{}, false
	}
	return cacheLayoutFor(repo.Format)
}

// dropOllamaRows deletes the ollama_manifests rows of the manifests a removal takes, with their references: the storage hook keeps a
// remote's rows when its items go (Q-OLL-64), so a removed tag's model or list would otherwise stay listed as held.
func dropOllamaRows(ctx context.Context, qs *q.Queries, repoID int64, name string, ds []digest) error {
	b := make([][]byte, len(ds))
	for i := range ds {
		b[i] = ds[i][:]
	}
	_, err := qs.CleanupCachedOllamaManifestsDelete(ctx, q.CleanupCachedOllamaManifestsDeleteParams{RepoID: repoID, Name: name, Digests: b})
	return err
}

// digest is a sha256 digest.
type digest [32]byte

func digestOf(b []byte) (d digest, ok bool) {
	if len(b) != len(d) {
		return d, false
	}
	copy(d[:], b)
	return d, true
}

// manifestPath and blobPath are the item paths of the layout (formats/oci.md R-OCI-007).
func manifestPath(name string, d digest) string {
	return name + "/_manifests/sha256:" + hex.EncodeToString(d[:])
}

func blobPath(name string, d digest) string {
	return name + "/_blobs/sha256:" + hex.EncodeToString(d[:])
}

// attachmentPrefix starts an attachment tag (signatures.md R-SIG-024): the referrers tag `sha256-<hex>` and cosign's tags with `.sig`,
// `.att` or `.sbom` after it name the digest whose attachments they hold.
const attachmentPrefix = "sha256-"

// attachmentOf is the digest an attachment tag names; ok is false for every other tag.
func attachmentOf(tag string) (d digest, ok bool) {
	rest, found := strings.CutPrefix(tag, attachmentPrefix)
	if !found || len(rest) < 64 {
		return d, false
	}
	switch rest[64:] {
	case "", ".sig", ".att", ".sbom":
	default:
		return d, false
	}
	b, err := hex.DecodeString(rest[:64])
	if err != nil {
		return d, false
	}
	return digestOf(b)
}

// cacheTag is a tag entry of the cache: listed or not, each variant.
type cacheTag struct {
	id     int64
	name   string
	tag    string
	digest digest
}

// cacheManifest is a manifest row: the manifests it names (an index's or a list's children), the blobs it names (its config and layers)
// and, for an OCI referrer, its subject.
type cacheManifest struct {
	children []digest
	blobs    []digest
	subject  *digest
}

// cacheItem is a live manifest or blob item: shared when content another item or entry holds stays after its removal; kept when the
// cache's eviction never removes it (an examination row names it, or it is the image scanning's database in use).
type cacheItem struct {
	size   int64
	shared bool
	kept   bool
}

// cacheGraph is what the cache holds of some names of one repository.
type cacheGraph struct {
	layout    cacheLayout
	tags      []cacheTag
	manifests map[string]map[digest]*cacheManifest
	items     map[string]cacheItem
}

func newCacheGraph(layout cacheLayout) *cacheGraph {
	return &cacheGraph{layout: layout, manifests: map[string]map[digest]*cacheManifest{}, items: map[string]cacheItem{}}
}

// manifestItems are the paths a manifest's item may have: `_manifests/`, and for an Ollama list's child the blob it is stored as.
func (g *cacheGraph) manifestItems(name string, d digest) []string {
	if g.layout.childBlobs {
		return []string{manifestPath(name, d), blobPath(name, d)}
	}
	return []string{manifestPath(name, d)}
}

// stored reports whether an item of the manifest is live: a row without one (Ollama keeps a remote's rows when the unused-cache expiry
// takes the item) holds nothing on its own.
func (g *cacheGraph) stored(name string, d digest) bool {
	for _, p := range g.manifestItems(name, d) {
		if _, ok := g.items[p]; ok {
			return true
		}
	}
	return false
}

// kept reports whether the eviction keeps an item of the manifest.
func (g *cacheGraph) kept(name string, d digest) bool {
	for _, p := range g.manifestItems(name, d) {
		if g.items[p].kept {
			return true
		}
	}
	return false
}

// manifest is the row of a manifest of the name, created empty when absent.
func (g *cacheGraph) manifest(name string, d digest) *cacheManifest {
	ms := g.manifests[name]
	if ms == nil {
		ms = map[digest]*cacheManifest{}
		g.manifests[name] = ms
	}
	m := ms[d]
	if m == nil {
		m = &cacheManifest{}
		ms[d] = m
	}
	return m
}

// reach is the closure of the manifests of the name from roots: each root the name records, the children an index or a list names and
// the referrers whose subject is reached. A digest the name records no row of (a manifest the cache never fetched) is not reached.
func (g *cacheGraph) reach(name string, roots []digest) map[digest]bool {
	ms := g.manifests[name]
	referrers := map[digest][]digest{}
	for d, m := range ms {
		if m.subject != nil {
			referrers[*m.subject] = append(referrers[*m.subject], d)
		}
	}
	out := map[digest]bool{}
	queue := append([]digest(nil), roots...)
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		m, ok := ms[d]
		if !ok || out[d] {
			continue
		}
		out[d] = true
		queue = append(queue, m.children...)
		queue = append(queue, referrers[d]...)
	}
	return out
}

// cacheRemoval is what a removal takes of a name: the tag entries, the paths of the manifest and blob items (sorted), and the manifests
// whose rows go.
type cacheRemoval struct {
	entries   []int64
	paths     []string
	manifests []digest
}

// removal is what the removal of the tag entries gone takes of the name: the entries (gone's, and in OCI the attachment tags of every
// manifest it removes, R-SIG-025), the paths of the manifest and blob items, and the manifests. A manifest goes when a gone tag reaches it
// and no other tag entry of the name, no stored manifest outside the gone tags' content (one fetched by its digest alone) and no item the
// eviction keeps reaches it; a blob goes when a removed manifest names it and no remaining manifest of the name does.
func (g *cacheGraph) removal(name string, gone map[int64]bool) cacheRemoval {
	doomed := map[int64]bool{}
	for _, t := range g.tags {
		if t.name == name && gone[t.id] {
			doomed[t.id] = true
		}
	}
	var cand, stays map[digest]bool
	for {
		cand, stays = g.unreached(name, doomed)
		grew := false
		for _, t := range g.tags {
			if s, ok := attachmentOf(t.tag); ok && g.layout.attachments && t.name == name && !doomed[t.id] && cand[s] {
				doomed[t.id], grew = true, true
			}
		}
		if !grew {
			break
		}
	}
	var out cacheRemoval
	for _, t := range g.tags {
		if doomed[t.id] {
			out.entries = append(out.entries, t.id)
		}
	}
	ms := g.manifests[name]
	held := map[digest]bool{}
	for d, m := range ms {
		if stays[d] {
			for _, b := range m.blobs {
				held[b] = true
			}
		}
	}
	seen := map[string]bool{}
	add := func(p string) {
		if it, ok := g.items[p]; ok && !it.kept && !seen[p] {
			seen[p] = true
			out.paths = append(out.paths, p)
		}
	}
	for d := range cand {
		out.manifests = append(out.manifests, d)
		for _, p := range g.manifestItems(name, d) {
			if p == manifestPath(name, d) || !held[d] {
				add(p)
			}
		}
		for _, b := range ms[d].blobs {
			if !held[b] {
				add(blobPath(name, b))
			}
		}
	}
	sort.Strings(out.paths)
	sort.Slice(out.manifests, func(i, j int) bool { return string(out.manifests[i][:]) < string(out.manifests[j][:]) })
	return out
}

// unreached are the manifests of the name the doomed tag entries reach and nothing that stays reaches (out), and the manifests what stays
// reaches (stays). What stays is the other tag entries, the stored manifests outside the doomed tags' content and the manifests whose item
// the eviction keeps. A row in neither set holds nothing: an Ollama remote's row whose item the unused-cache expiry took.
func (g *cacheGraph) unreached(name string, doomed map[int64]bool) (out, stays map[digest]bool) {
	var roots, keepRoots []digest
	for _, t := range g.tags {
		if t.name != name {
			continue
		}
		if doomed[t.id] {
			roots = append(roots, t.digest)
		} else {
			keepRoots = append(keepRoots, t.digest)
		}
	}
	reached := g.reach(name, roots)
	for d := range g.manifests[name] {
		if (!reached[d] && g.stored(name, d)) || g.kept(name, d) {
			keepRoots = append(keepRoots, d)
		}
	}
	stays = g.reach(name, keepRoots)
	out = map[digest]bool{}
	for d := range reached {
		if !stays[d] {
			out[d] = true
		}
	}
	return out, stays
}

// size is what the cache holds of the content a digest names: its manifests' items and their blobs' items, each once.
func (g *cacheGraph) size(name string, d digest) int64 {
	var n int64
	seen := map[string]bool{}
	add := func(p string) {
		if it, ok := g.items[p]; ok && !seen[p] {
			seen[p] = true
			n += it.size
		}
	}
	for m := range g.reach(name, []digest{d}) {
		for _, p := range g.manifestItems(name, m) {
			add(p)
		}
		for _, b := range g.manifests[name][m].blobs {
			add(blobPath(name, b))
		}
	}
	return n
}

// freed is what the removal of one tag entry alone frees: the items it takes whose content nothing else holds.
func (g *cacheGraph) freed(name string, entry int64) int64 {
	var n int64
	for _, p := range g.removal(name, map[int64]bool{entry: true}).paths {
		if it := g.items[p]; !it.shared {
			n += it.size
		}
	}
	return n
}

// readCacheGraph reads what the cache of a repository holds of the names.
func readCacheGraph(ctx context.Context, qs *q.Queries, layout cacheLayout, repoID int64, names []string) (*cacheGraph, error) {
	g := newCacheGraph(layout)
	tags, err := qs.CleanupCachedTagEntries(ctx, q.CleanupCachedTagEntriesParams{RepoID: repoID, Names: names})
	if err != nil {
		return nil, err
	}
	for _, t := range tags {
		if d, ok := digestOf(t.Digest); ok {
			g.tags = append(g.tags, cacheTag{id: t.ID, name: t.Name, tag: t.Tag, digest: d})
		}
	}
	ms, err := qs.CleanupCachedManifests(ctx, q.CleanupCachedManifestsParams{RepoID: repoID, Names: names})
	if err != nil {
		return nil, err
	}
	for _, r := range ms {
		d, ok := digestOf(r.Digest)
		if !ok {
			continue
		}
		m := g.manifest(r.Name, d)
		if s, ok := digestOf(r.Subject); ok && m.subject == nil {
			m.subject = &s
		}
		t, ok := digestOf(r.Target)
		switch {
		case !ok:
		case r.Kind == "manifest":
			m.children = append(m.children, t)
		case r.Kind == "blob":
			m.blobs = append(m.blobs, t)
		}
	}
	its, err := qs.CleanupCachedItems(ctx, q.CleanupCachedItemsParams{RepoID: repoID, Names: names})
	if err != nil {
		return nil, err
	}
	for _, it := range its {
		g.items[it.Path] = cacheItem{size: it.Size, shared: it.Shared, kept: it.Kept}
	}
	return g, nil
}

// cachedUnits reads the listed tags of packages (image or model names) of a remote OCI or Ollama repository, by package, with the size of
// each tag's content and what its removal alone frees.
func cachedUnits(ctx context.Context, qs *q.Queries, repo repository.Repository, layout cacheLayout, pkgs []int64) (map[int64][]Unit, error) {
	rows, err := qs.CleanupCachedTagUnits(ctx, pkgs)
	if err != nil || len(rows) == 0 {
		return map[int64][]Unit{}, err
	}
	var names []string
	seen := map[string]bool{}
	for _, r := range rows {
		if !seen[r.Name] {
			seen[r.Name] = true
			names = append(names, r.Name)
		}
	}
	g, err := readCacheGraph(ctx, qs, layout, repo.NumericID(), names)
	if err != nil {
		return nil, err
	}
	out := map[int64][]Unit{}
	for _, r := range rows {
		u := Unit{
			VersionID: r.ID, PackageID: r.PackageID, Package: r.Name, Version: r.Version, Path: r.LeadPath, SortKey: r.SortKey,
			Prerelease: r.Prerelease, Created: time.UnixMicro(r.CreatedUs).UTC(),
		}
		if r.LastDownloadUs != 0 {
			u.LastDownload = time.UnixMicro(r.LastDownloadUs).UTC()
		}
		if d, ok := digestOf(r.Digest); ok {
			u.Size, u.Freed = g.size(r.Name, d), g.freed(r.Name, -r.ID)
		}
		out[r.PackageID] = append(out[r.PackageID], u)
	}
	return out, nil
}

// unitsOf reads the units of packages of a repository, by package: its version rows, a remote OCI or Ollama repository's cached tags, or for
// a rule over revisions the revisions of its versions.
func unitsOf(ctx context.Context, qs *q.Queries, repo repository.Repository, pkgs []int64, revisions bool) (map[int64][]Unit, error) {
	if layout, ok := cacheLayoutOf(repo); ok {
		return cachedUnits(ctx, qs, repo, layout, pkgs)
	}
	if revisions {
		return revisionUnits(ctx, qs, pkgs)
	}
	rows, err := qs.CleanupVersionUnits(ctx, pkgs)
	return versionUnits(rows), err
}

// removeCached removes selected tags of a remote OCI or Ollama repository in tx the way the cache's own eviction does: per name, the tag
// entries (with OCI's attachment tags of what goes), then the manifest and blob items no remaining tag reaches, for good (no trash can, a
// remote's cache never asks for it) as system:cleanup. OCI's storage hook takes the manifests' rows and their attachments; Ollama's rows
// go here (cacheLayout.dropRows).
func removeCached(ctx context.Context, tx meta.Tx, qs *q.Queries, rm Remover, repo repository.Repository, layout cacheLayout, sel []Unit) error {
	gone := map[string]map[int64]bool{}
	var names []string
	for _, u := range sel {
		if gone[u.Package] == nil {
			gone[u.Package] = map[int64]bool{}
			names = append(names, u.Package)
		}
		gone[u.Package][-u.VersionID] = true
	}
	sort.Strings(names)
	g, err := readCacheGraph(ctx, qs, layout, repo.NumericID(), names)
	if err != nil {
		return err
	}
	for _, name := range names {
		r := g.removal(name, gone[name])
		if len(r.entries) > 0 {
			if _, err := qs.CleanupCachedTagsDelete(ctx, q.CleanupCachedTagsDeleteParams{RepoID: repo.NumericID(), Ids: r.entries}); err != nil {
				return err
			}
		}
		if len(r.paths) > 0 {
			if err := rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: items.RepoOf(repo), Paths: r.paths, Actor: SystemActor}); err != nil {
				return err
			}
		}
		if layout.dropRows != nil && len(r.manifests) > 0 {
			if err := layout.dropRows(ctx, qs, repo.NumericID(), name, r.manifests); err != nil {
				return err
			}
		}
	}
	return nil
}
