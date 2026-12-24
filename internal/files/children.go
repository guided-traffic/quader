package files

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/items"
)

// ItemInfo implements R-STOR-016: the description of a file or folder, decided on
// the coordinate the format gives the path (R-EP-014). An empty path is the root
// of the repository. The management API reads a repository that is disabled as
// well; /files does not (Stat). A path through a virtual repository is the item it serves
// (servingItem: a generated item of its own, else the first member in the order of a read
// that holds the path and whose item the caller may read, no upstream asked), and the item's
// Repository names its holder.
func (s *Service) ItemInfo(ctx context.Context, c Caller, repoKey qname.Repo, path string) (items.Item, error) {
	t := s.locate(ctx, repoKey, path, false)
	if _, err := c.decide(ctx, repoKey, path, t.class, authz.KindMetadata, authz.Read); err != nil {
		return items.Item{}, err
	}
	repo, err := t.resolved(false)
	if err != nil {
		return items.Item{}, err
	}
	if path == "" {
		return items.Root(repoKey, repo.CreatedAt, repo.UpdatedAt), nil
	}
	sv, found, err := s.resolveItem(ctx, c, repo, path)
	if err != nil {
		return items.Item{}, err
	}
	if !found {
		return items.Item{}, notFound()
	}
	return sv.item, nil
}

// Stats implements GET /repositories/{repoKey}/stats: the counts of PostgreSQL,
// never the buffer of a replica (R-ARCH-032), with the file they are of, which
// through a virtual repository lies in the member that serves it. Only a file has
// statistics. Who is told the last downloader is the caller's to decide.
func (s *Service) Stats(ctx context.Context, c Caller, repoKey qname.Repo, path string) (items.Item, items.DownloadStats, error) {
	it, err := s.ItemInfo(ctx, c, repoKey, path)
	if err != nil {
		return items.Item{}, items.DownloadStats{}, err
	}
	if it.Kind != items.KindFile {
		return items.Item{}, items.DownloadStats{}, notFound()
	}
	st, err := s.items.DownloadStats(ctx, it.ID)
	return it, st, err
}

// ChildrenQuery selects a page of the children of a folder (R-STOR-017).
type ChildrenQuery struct {
	// Path is the canonical path of the folder; "" is the repository root.
	Path      string
	Recursive bool
	// MaxDepth bounds a recursive listing: 1 is the children, 2 their children,
	// and so on; 0 is no bound.
	MaxDepth int
	// Folders includes folder entries.
	Folders bool
	// FoldersOnly leaves file entries out (`files=false`, Q-STOR-780).
	FoldersOnly bool
	// After is the cursor: the path of the last entry the previous page scanned.
	After string
	// Limit is the page size.
	Limit int
	// Strict applies the include and exclude patterns of the repository and
	// refuses a disabled repository, as /files does (R-GENERIC-007).
	Strict bool
}

// Children implements R-STOR-017: the untrashed children of a folder in byte
// order of their paths, with a cursor, `read` decided per entry on the coordinate
// the format gives it (R-EP-014) and unreadable entries omitted (R-AUTHZ-016).
// The folder itself needs `read`, and a missing or hidden folder is the same 404. A virtual repository whose format's protocol is
// /files/ lists its members' folders merged (mergedChildren).
func (s *Service) Children(ctx context.Context, c Caller, repoKey qname.Repo, cq ChildrenQuery) (items.ChildrenPage, error) {
	t := s.locate(ctx, repoKey, cq.Path, true)
	if _, err := c.decide(ctx, repoKey, cq.Path, t.class, authz.KindMetadata, authz.Read); err != nil {
		return items.ChildrenPage{}, err
	}
	repo, err := t.resolved(cq.Strict)
	if err != nil {
		return items.ChildrenPage{}, err
	}
	if s.mergesMembers(repo) {
		return s.mergedChildren(ctx, c, repo, cq)
	}
	// The /files/ index is a serve road; the management API's listing shows what a read through it would not serve to who manages it.
	how := shows
	if cq.Strict {
		how = serves
	}
	k, ref := s.keptFrom(c, repo, nil, how), items.RepoOf(repo)
	if cq.Path != "" {
		if cq.Strict && !admits(repo, cq.Path, true, t.class) {
			return items.ChildrenPage{}, notFound()
		}
		it, found, err := k.live(ctx, ref, cq.Path)
		if err != nil {
			return items.ChildrenPage{}, err
		}
		if !found || it.Kind != items.KindFolder {
			return items.ChildrenPage{}, notFound()
		}
	}
	return s.items.Children(ctx, ref, items.ChildrenQuery{
		Path: cq.Path, Recursive: cq.Recursive, MaxDepth: cq.MaxDepth, Folders: cq.Folders, FoldersOnly: cq.FoldersOnly, After: cq.After, Limit: cq.Limit,
	}, func(ctx context.Context, rows []items.Child) ([]bool, error) {
		return s.visibleRows(ctx, k, cq.Strict, rows)
	})
}

// visibleRows says which entries of k's repository its caller may read, each on the coordinate its format gives it, and for /files
// which the repository's patterns admit; an entry that is kept from the caller is not listed (kept).
func (s *Service) visibleRows(ctx context.Context, k *kept, strict bool, rows []items.Child) ([]bool, error) {
	paths := make([]string, len(rows))
	classes := make(map[string]PathClass, len(rows))
	for i, r := range rows {
		paths[i] = r.Abs
		classes[r.Abs] = s.classify(k.repo, r.Abs, r.Kind == items.KindFolder)
	}
	out, err := k.c.allowedPaths(ctx, k.repo.Name, authz.Read, paths, func(p string) (string, string) {
		pc := classes[p]
		return pc.Package, pc.Version
	})
	if err != nil {
		return nil, err
	}
	out = slices.Clone(out)
	for i, r := range rows {
		out[i] = out[i] && (!strict || admits(k.repo, r.Abs, r.Kind == items.KindFolder, classes[r.Abs]))
	}
	return out, k.clear(ctx, rows, out)
}

// allowedPaths decides one action for many paths of a repository on the
// request's index, each path on the coordinate classify gives it.
func (c Caller) allowedPaths(ctx context.Context, repoKey qname.Repo, a authz.Action, paths []string, classify authz.Classifier) ([]bool, error) {
	kind := authz.KindMetadata
	if a != authz.Read {
		kind = authz.KindWrite
	}
	return c.Access.PathsAllowed(ctx, authz.Coordinate{Repository: repoKey, Kind: kind, Listing: kind == authz.KindMetadata}, a, paths, classify)
}
