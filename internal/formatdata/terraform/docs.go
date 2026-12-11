package terraform

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The documentation of a provider version (formats/terraform.md R-TF-023, R-TF-024): a set in tf_doc_sets and its pages in
// tf_doc_pages (migration 00236), written in the transaction of the version and read by the screens' operations. The statements know
// nothing of the set's source but its name.

// PutDocSet implements the port: the set replaces one the version holds, its pages in one statement.
func (s *Store) PutDocSet(ctx context.Context, tx meta.Tx, repoID int64, name, ver string, set rows.DocSet) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return putDocSet(ctx, qs, repoID, name, ver, set)
}

func putDocSet(ctx context.Context, qs *q.Queries, repoID int64, name, ver string, set rows.DocSet) error {
	if err := qs.TerraformDeleteDocSet(ctx, q.TerraformDeleteDocSetParams{RepoID: repoID, Name: name, Version: ver}); err != nil {
		return err
	}
	if len(set.Pages) == 0 {
		return nil
	}
	if err := qs.TerraformPutDocSet(ctx, q.TerraformPutDocSetParams{
		RepoID: repoID, Name: name, Version: ver, Source: set.Source,
		Pages: int32(min(len(set.Pages), 1<<30)), Ignored: int32(min(set.Ignored, 1<<30)), //nolint:gosec // bounded
	}); err != nil {
		return err
	}
	n := len(set.Pages)
	p := q.TerraformPutDocPagesParams{
		RepoID: repoID, Name: name, Version: ver, Kinds: make([]string, n), Slugs: make([]string, n), Titles: make([]string, n),
		Subcategories: make([]string, n), Descriptions: make([]string, n), Bodies: make([]string, n), Truncated: make([]bool, n),
	}
	for i, pg := range set.Pages {
		p.Kinds[i], p.Slugs[i], p.Titles[i], p.Subcategories[i] = pg.Kind, pg.Slug, pg.Title, pg.Subcategory
		p.Descriptions[i], p.Bodies[i], p.Truncated[i] = pg.Description, pg.Body, pg.Truncated
	}
	return qs.TerraformPutDocPages(ctx, p)
}

// DocIndex is the index of a version's set: its head and its pages without their bodies, in the order of the index (kind, then name).
// found is false when the version has none.
func (s *Store) DocIndex(ctx context.Context, repoID int64, name, ver string) (idx rows.DocIndex, found bool, err error) {
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		head, err := qs.TerraformDocSet(ctx, q.TerraformDocSetParams{RepoID: repoID, Name: name, Version: ver})
		if err != nil || len(head) == 0 {
			return err
		}
		found = true
		h := head[0]
		idx = rows.DocIndex{DocHead: rows.DocHead{Source: h.Source, Pages: int(h.Pages)}, Ignored: int(h.Ignored)}
		if h.BuiltAt.Valid {
			idx.BuiltAt = h.BuiltAt.Time
		}
		list, err := qs.TerraformDocEntries(ctx, q.TerraformDocEntriesParams{RepoID: repoID, Name: name, Version: ver})
		if err != nil {
			return err
		}
		idx.Entries = make([]rows.DocEntry, 0, len(list))
		for _, e := range list {
			idx.Entries = append(idx.Entries, rows.DocEntry{Kind: e.Kind, Slug: e.Slug, Title: e.Title, Subcategory: e.Subcategory})
		}
		slices.SortStableFunc(idx.Entries, func(a, b rows.DocEntry) int {
			if d := rows.DocKindOrder(a.Kind) - rows.DocKindOrder(b.Kind); d != 0 {
				return d
			}
			return strings.Compare(a.Slug, b.Slug)
		})
		return nil
	})
	return idx, found, err
}

// DocPage is one page of a version's set; found is false when the set has no page of the kind and name.
func (s *Store) DocPage(ctx context.Context, repoID int64, name, ver, kind, slug string) (p rows.DocPage, found bool, err error) {
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.TerraformDocPage(ctx, q.TerraformDocPageParams{RepoID: repoID, Name: name, Version: ver, Kind: kind, Slug: slug})
		if err != nil || len(list) == 0 {
			return err
		}
		r := list[0]
		found = true
		p = rows.DocPage{
			Kind: kind, Slug: slug, Title: r.Title, Subcategory: r.Subcategory, Description: r.Description, Body: r.Body, Truncated: r.Truncated,
		}
		return nil
	})
	return p, found, err
}

// DocHead is the head of a version's set; found is false when the version has none.
func (s *Store) DocHead(ctx context.Context, repoID int64, name, ver string) (h rows.DocHead, found bool, err error) {
	err = s.read(ctx, nil, func(qs *q.Queries) error {
		head, err := qs.TerraformDocSet(ctx, q.TerraformDocSetParams{RepoID: repoID, Name: name, Version: ver})
		if err != nil || len(head) == 0 {
			return err
		}
		found = true
		h = rows.DocHead{Source: head[0].Source, Pages: int(head[0].Pages)}
		return nil
	})
	return h, found, err
}
