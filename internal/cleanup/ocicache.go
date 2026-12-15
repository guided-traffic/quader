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

// A remote OCI repository's cached tags (formats/oci.md R-OCI-036, Q-OCI-342): such a repository keeps a tag as the metadata cache entry
// `<name>/_tags/<tag>` and its image as the items `<name>/_manifests/<digest>` and `<name>/_blobs/<digest>`, with no version row. A rule's
// unit there is a tag the repository lists, named by the negative id of its entry as the listing names it; its fetch date stands where a
// version's creation does and the pulls of its manifest where a version's downloads do. Its removal is the cache's own (storage.md
// R-STOR-045): the entry, and the manifests and blobs of its image that no other cached tag of the name reaches, removed for good through
// the item store, whose hook takes the manifests' rows and their attachments (R-SIG-025); the garbage collection frees the content once
// nothing else holds it. A client's next pull of the tag fetches it again from the upstream, as any cache miss.

// ociFormat is the format whose remote repositories keep their versions as cache entries.
const ociFormat = "oci"

// cachedTags reports whether the units of a repository are cached tags, not version rows: a remote OCI repository.
func cachedTags(repo repository.Repository) bool {
	return repo.Class == repository.Remote && repo.Format == ociFormat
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

// cacheManifest is a manifest row: the manifests it names (an index's children), the blobs it names (its config and layers) and, for a
// referrer, its subject.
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

// cacheGraph is what the cache holds of some image names of one repository.
type cacheGraph struct {
	tags      []cacheTag
	manifests map[string]map[digest]*cacheManifest
	items     map[string]cacheItem
}

func newCacheGraph() *cacheGraph {
	return &cacheGraph{manifests: map[string]map[digest]*cacheManifest{}, items: map[string]cacheItem{}}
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

// reach is the closure of the manifests of the name from roots: each root the name records, the children an index names and the
// referrers whose subject is reached. A digest the name records no row of (a manifest the cache never fetched) is not reached.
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

// removal is what the removal of the tag entries gone takes of the name: the entries (gone's, and the attachment tags of every manifest
// it removes, R-SIG-025) and the paths of the manifest and blob items. A manifest goes when a gone tag reaches it and no other tag entry
// of the name, no manifest outside the gone tags' images (one fetched by its digest alone) and no item the eviction keeps reaches it; a
// blob goes when a removed manifest names it and no remaining manifest of the name does. Paths come sorted.
func (g *cacheGraph) removal(name string, gone map[int64]bool) (entries []int64, paths []string) {
	doomed := map[int64]bool{}
	for _, t := range g.tags {
		if t.name == name && gone[t.id] {
			doomed[t.id] = true
		}
	}
	var cand map[digest]bool
	for {
		cand = g.unreached(name, doomed)
		grew := false
		for _, t := range g.tags {
			if s, ok := attachmentOf(t.tag); ok && t.name == name && !doomed[t.id] && cand[s] {
				doomed[t.id], grew = true, true
			}
		}
		if !grew {
			break
		}
	}
	for _, t := range g.tags {
		if doomed[t.id] {
			entries = append(entries, t.id)
		}
	}
	ms := g.manifests[name]
	held := map[digest]bool{}
	for d, m := range ms {
		if !cand[d] {
			for _, b := range m.blobs {
				held[b] = true
			}
		}
	}
	seen := map[string]bool{}
	add := func(p string) {
		if it, ok := g.items[p]; ok && !it.kept && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	for d := range cand {
		add(manifestPath(name, d))
		for _, b := range ms[d].blobs {
			if !held[b] {
				add(blobPath(name, b))
			}
		}
	}
	sort.Strings(paths)
	return entries, paths
}

// unreached are the manifests of the name the doomed tag entries reach and nothing that stays reaches: the other tag entries, the
// manifests outside the doomed tags' images and the manifests whose item the eviction keeps.
func (g *cacheGraph) unreached(name string, doomed map[int64]bool) map[digest]bool {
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
		if !reached[d] || g.items[manifestPath(name, d)].kept {
			keepRoots = append(keepRoots, d)
		}
	}
	kept := g.reach(name, keepRoots)
	out := map[digest]bool{}
	for d := range reached {
		if !kept[d] {
			out[d] = true
		}
	}
	return out
}

// size is what the cache holds of the image a digest names: its manifests' items and their blobs' items, each once.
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
		add(manifestPath(name, m))
		for _, b := range g.manifests[name][m].blobs {
			add(blobPath(name, b))
		}
	}
	return n
}

// freed is what the removal of one tag entry alone frees: the items it takes whose content nothing else holds.
func (g *cacheGraph) freed(name string, entry int64) int64 {
	_, paths := g.removal(name, map[int64]bool{entry: true})
	var n int64
	for _, p := range paths {
		if it := g.items[p]; !it.shared {
			n += it.size
		}
	}
	return n
}

// readCacheGraph reads what the cache of a repository holds of the image names.
func readCacheGraph(ctx context.Context, qs *q.Queries, repoID int64, names []string) (*cacheGraph, error) {
	g := newCacheGraph()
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

// cachedUnits reads the listed tags of packages (image names) of a remote OCI repository, by package, with the size of each tag's image
// and what its removal alone frees.
func cachedUnits(ctx context.Context, qs *q.Queries, repo repository.Repository, pkgs []int64) (map[int64][]Unit, error) {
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
	g, err := readCacheGraph(ctx, qs, repo.NumericID(), names)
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

// unitsOf reads the units of packages of a repository, by package: its version rows, or a remote OCI repository's cached tags.
func unitsOf(ctx context.Context, qs *q.Queries, repo repository.Repository, pkgs []int64) (map[int64][]Unit, error) {
	if cachedTags(repo) {
		return cachedUnits(ctx, qs, repo, pkgs)
	}
	rows, err := qs.CleanupVersionUnits(ctx, pkgs)
	return versionUnits(rows), err
}

// removeCached removes selected tags of a remote OCI repository in tx the way the cache's own eviction does: per image name, the tag
// entries with the attachment tags of what goes, then the manifest and blob items no remaining tag reaches, for good (no trash can, a
// remote's cache never asks for it) as system:cleanup. The item store's hook takes the manifests' rows and their attachments.
func removeCached(ctx context.Context, tx meta.Tx, qs *q.Queries, rm Remover, repo repository.Repository, sel []Unit) error {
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
	g, err := readCacheGraph(ctx, qs, repo.NumericID(), names)
	if err != nil {
		return err
	}
	for _, name := range names {
		entries, paths := g.removal(name, gone[name])
		if len(entries) > 0 {
			if _, err := qs.CleanupCachedTagsDelete(ctx, q.CleanupCachedTagsDeleteParams{RepoID: repo.NumericID(), Ids: entries}); err != nil {
				return err
			}
		}
		if len(paths) > 0 {
			if err := rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: items.RepoOf(repo), Paths: paths, Actor: SystemActor}); err != nil {
				return err
			}
		}
	}
	return nil
}
