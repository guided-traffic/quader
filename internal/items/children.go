package items

import (
	"context"
	"encoding/hex"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// MaxListDepth is the largest MaxDepth a listing takes (R-STOR-017). A path holds at most repository.MaxPathBytes bytes, so no
// entry lies more than half that many levels below the root, and a deeper bound would list what 0 lists.
const MaxListDepth = repository.MaxPathBytes / 2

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
	// FoldersOnly leaves file entries out: the folders of a level alone, read by the partial index items_child_folders (Q-STOR-780).
	FoldersOnly bool
	// After is the cursor: the path of the last entry the previous page scanned.
	After string
	// Limit is the page size.
	Limit int
}

// Child is an entry of a listing. Path is relative to the listed folder.
type Child struct {
	Path       string     `json:"path"`
	Kind       string     `json:"kind"`
	Size       *int64     `json:"size,omitempty"`
	ModifiedAt *time.Time `json:"modifiedAt,omitempty"`
	SHA256     string     `json:"sha256,omitempty"`
	SHA1       string     `json:"sha1,omitempty"`

	// Abs is the path in the repository, the key of the cursor and the path a
	// [Visibility] decides on.
	Abs string `json:"-"`
	// ID is the item's id, the position of a cursor that must not name the entry.
	ID int64 `json:"-"`
	// Generated says that Quader wrote the file (a Debian repository's index), which carries no malware state (R-MAL-001, R-MAL-039).
	Generated bool `json:"-"`
	// ResolvedFrom names the member of a virtual repository the entry comes from, as Quader-Resolved-From names it, in the merged
	// listing of a virtual repository (files.Children, R-STOR-017); Member is that member's name.
	ResolvedFrom string     `json:"resolvedFrom,omitempty"`
	Member       qname.Repo `json:"-"`
}

// ChildrenPage is one page of a listing.
type ChildrenPage struct {
	Items []Child
	// Next is the cursor of the next page, "" on the last page: the path of the
	// last entry of the page, or, when the page ended at the scan limit beyond
	// its last visible entry, the position of the last row it scanned in the
	// form of [hiddenPosition], which does not name that row.
	Next string
	// After is the path the page continued after: the cursor, a hidden position turned back into the path of its row. Reached is,
	// for a page whose Next is a hidden position, the path of the last row the page read. Neither is sent to a client, since either
	// may name a row the caller may not read: the merged listing of a virtual repository continues every member from them.
	After   string
	Reached string
}

// Visibility says which of the rows a page scanned the caller may see: one bool
// per row, in order. The store reads rows in batches and asks for each batch; it
// knows nothing of why a row is hidden (a grant, the repository's patterns).
// An error stops the listing.
type Visibility func(ctx context.Context, rows []Child) ([]bool, error)

// scanLimit bounds the rows one page reads while entries the caller may not read
// are skipped, so a listing of a huge folder of which the caller sees little
// answers a short page with a cursor instead of scanning it all.
const scanLimit = 100_000

// maxChunk is the most rows one query of a listing reads. A query reads one
// more row than the page holds and doubles its size after each query that
// left the page short, so a page costs a few dozen queries at most whatever its
// size: 2 + 4 + … + 4096 rows, then the rest of scanLimit in chunks of maxChunk.
const maxChunk = 5000

// hiddenPosition marks a cursor that holds the id of the last row a page
// scanned instead of its path. The row may be one the caller may not read, and
// the client can decode a cursor, so it must not carry the name (R-AUTHZ-016),
// and the id is sealed so that a client cannot name another item (cursor.go).
// A canonical path never holds a control character, so the mark is no path.
const hiddenPosition = "\x00"

// Children lists the untrashed children of a folder in byte order of their
// paths, with a cursor (R-STOR-017). Rows for which visible says false are
// omitted. The caller has checked that the folder exists and may be read.
func (s *Store) Children(ctx context.Context, repo RepoRef, cq ChildrenQuery, visible Visibility) (ChildrenPage, error) {
	prefix := ""
	if cq.Path != "" {
		prefix = cq.Path + "/"
	}
	after, err := s.cursorPath(ctx, repo.ID, prefix, cq.After)
	if err != nil {
		return ChildrenPage{}, err
	}
	var (
		page    ChildrenPage
		cursor  = after
		lastID  int64
		scanned int
		want    = cq.Limit + 1
	)
	chunk := int32(min(want, maxChunk)) //nolint:gosec // bounded by the limit of the caller, itself bounded by the API
	for len(page.Items) < want && scanned < scanLimit {
		rows, err := s.childRows(ctx, repo.ID, cq, cursor, chunk)
		if err != nil {
			return ChildrenPage{}, err
		}
		if len(rows) == 0 {
			break
		}
		scanned += len(rows)
		cursor, lastID = rows[len(rows)-1].Abs, rows[len(rows)-1].ID
		ok, err := visible(ctx, rows)
		if err != nil {
			return ChildrenPage{}, err
		}
		for i, r := range rows {
			if i >= len(ok) || !ok[i] {
				continue
			}
			r.Path = strings.TrimPrefix(r.Abs, prefix)
			page.Items = append(page.Items, r)
			if len(page.Items) == want {
				break
			}
		}
		if int32(len(rows)) < chunk { //nolint:gosec // bounded above
			cursor = ""
			break
		}
		if len(page.Items) == want {
			break
		}
		// The caller sees little of what this folder holds: read more per query.
		chunk = min(chunk*2, maxChunk)
	}
	switch {
	case len(page.Items) > cq.Limit:
		page.Items = page.Items[:cq.Limit]
		page.Next = page.Items[len(page.Items)-1].Abs
	case cursor != "" && scanned >= scanLimit:
		page.Next, page.Reached = sealPosition(s.cursors, repo.ID, prefix, lastID), cursor
	}
	page.After = after
	if page.Items == nil {
		page.Items = []Child{}
	}
	return page, nil
}

// cursorPath turns the cursor of a listing into the path to continue after: a
// path below the listed folder as it is, since a level's listing compares the
// names below the folder and cannot place another, a [hiddenPosition] through the item it names, which must be
// sealed for this repository and folder by a key of the ring and lie below the
// listed folder. A forged or foreign position, one sealed by a key that left the
// ring and one whose item was purged meanwhile answer 400 invalid_cursor, and
// the client starts again.
func (s *Store) cursorPath(ctx context.Context, rid int64, prefix, after string) (string, error) {
	invalid := errs.E(errs.Invalid, errs.CodeInvalidCursor,
		"The cursor is not valid for this request. Start the traversal again without a cursor.")
	pos, ok := strings.CutPrefix(after, hiddenPosition)
	if !ok {
		// No path holds a NUL; PostgreSQL text cannot either.
		if strings.IndexByte(after, 0) >= 0 || after != "" && !strings.HasPrefix(after, prefix) {
			return "", invalid
		}
		return after, nil
	}
	id, ok := openPosition(s.cursors, rid, prefix, pos)
	if !ok {
		return "", invalid
	}
	var path string
	err := s.read(ctx, func(qs *q.Queries) error {
		rows, err := qs.ItemPathByID(ctx, q.ItemPathByIDParams{ID: id, RepoID: rid})
		if len(rows) == 1 {
			path = rows[0]
		}
		return err
	})
	if err != nil {
		return "", err
	}
	if path == "" || !strings.HasPrefix(path, prefix) {
		return "", invalid
	}
	return path, nil
}

func (s *Store) childRows(ctx context.Context, rid int64, cq ChildrenQuery, after string, limit int32) ([]Child, error) {
	var out []Child
	err := s.read(ctx, func(qs *q.Queries) error {
		out = out[:0]
		if !cq.Recursive && cq.FoldersOnly {
			rows, err := qs.ListChildFoldersDirect(ctx, q.ListChildFoldersDirectParams{RepoID: rid, Path: cq.Path, After: after, RowLimit: limit})
			for _, r := range rows {
				out = append(out, childOf(r.ID, r.Path, r.Kind, r.Size.Int64, r.Size.Valid, r.ModifiedAt.Time, r.BlobSha256, r.BlobSha1))
			}
			return err
		}
		if !cq.Recursive {
			rows, err := qs.ListChildrenDirect(ctx, q.ListChildrenDirectParams{
				RepoID: rid, Path: cq.Path, After: after, Folders: cq.Folders, RowLimit: limit,
			})
			for _, r := range rows {
				c := childOf(r.ID, r.Path, r.Kind, r.Size.Int64, r.Size.Valid, r.ModifiedAt.Time, r.BlobSha256, r.BlobSha1)
				c.Generated = r.Generated
				out = append(out, c)
			}
			return err
		}
		lo, hi := subtreeBounds(cq.Path)
		slashes := int32(-1)
		if cq.MaxDepth > 0 {
			// An entry D levels below a folder with k slashes has k+D slashes; below the
			// root, D-1. A bound beyond MaxListDepth lists what MaxListDepth lists.
			depth := int32(min(cq.MaxDepth, MaxListDepth)) //nolint:gosec // at most MaxListDepth
			slashes = depth - 1
			if cq.Path != "" {
				slashes = int32(strings.Count(cq.Path, "/")) + depth //nolint:gosec // bounded by repository.MaxPathBytes
			}
		}
		rows, err := qs.ListChildrenRecursive(ctx, q.ListChildrenRecursiveParams{
			RepoID: rid, Lo: lo, Hi: hi, After: after, Folders: cq.Folders, FoldersOnly: cq.FoldersOnly, MaxSlashes: slashes, RowLimit: limit,
		})
		for _, r := range rows {
			c := childOf(r.ID, r.Path, r.Kind, r.Size.Int64, r.Size.Valid, r.ModifiedAt.Time, r.BlobSha256, r.BlobSha1)
			c.Generated = r.Generated
			out = append(out, c)
		}
		return err
	})
	return out, err
}

func childOf(id int64, path, kind string, size int64, hasSize bool, modified time.Time, sha256, sha1 []byte) Child {
	c := Child{Abs: path, ID: id, Kind: kind}
	if kind == KindFile && hasSize {
		m := modified.UTC()
		c.Size, c.ModifiedAt = &size, &m
		c.SHA256, c.SHA1 = hex.EncodeToString(sha256), hex.EncodeToString(sha1)
	} else {
		m := modified.UTC()
		c.ModifiedAt = &m
	}
	return c
}
