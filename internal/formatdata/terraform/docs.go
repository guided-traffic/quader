package terraform

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The documentation of a provider version (formats/terraform.md R-TF-023, R-TF-024): a set in tf_doc_sets and its pages in
// tf_doc_pages (migrations 00236, 00273), read by the screens' operations. A publish writes its set in the transaction of the version; a
// remote's set is written by the job terraform-provider-docs page by page (docs_fetch.go). The statements know nothing of the set's
// source but its name.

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
		Listed: int32(min(len(set.Pages), 1<<30)), //nolint:gosec // bounded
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
		idx = rows.DocIndex{
			DocHead: rows.DocHead{Source: h.Source, Pages: int(h.Pages), Listed: int(h.Listed)}, Ignored: int(h.Ignored),
			License: rows.DocLicense{SPDX: h.License, URL: h.LicenseUrl},
		}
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
		h = rows.DocHead{Source: head[0].Source, Pages: int(head[0].Pages), Listed: int(head[0].Listed)}
		return nil
	})
	return h, found, err
}

// ProviderDocsJobKind fetches the documentation of a remote's provider version from its upstream (R-TF-024; queue index, coalesce, key
// "terraform-docs:<repository id>:<name>:<version>", see [ProviderDocsKey]).
const ProviderDocsJobKind = "terraform-provider-docs"

// ProviderDocsKey is the dedup key of the job terraform-provider-docs of a version.
func ProviderDocsKey(repoID int64, name, ver string) string {
	return "terraform-docs:" + strconv.FormatInt(repoID, 10) + ":" + name + ":" + ver
}

// ProviderDocsArgs are the arguments of the job terraform-provider-docs.
type ProviderDocsArgs struct {
	RepoID  int64  `json:"repoId"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// QueueProviderDocs implements the remote part of the port (R-TF-024): the job that fetches a provider version's documentation, queued
// in tx unless the version holds a complete set. The kind coalesces on the version, so a fetch that waits takes a second request with
// it; a set fetched in part is fetched on from where it stopped.
func (s *Store) QueueProviderDocs(ctx context.Context, tx meta.Tx, repoID int64, name, ver string) error {
	if s.o.Jobs == nil {
		return errNotBuilt("the documentation fetch queue")
	}
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	done, err := qs.TerraformDocSetComplete(ctx, q.TerraformDocSetCompleteParams{RepoID: repoID, Name: name, Version: ver})
	if err != nil || done {
		return err
	}
	_, err = s.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
		Kind: ProviderDocsJobKind, DedupKey: ProviderDocsKey(repoID, name, ver), Args: ProviderDocsArgs{RepoID: repoID, Name: name, Version: ver},
		TargetKind: "repository", TargetKey: strconv.FormatInt(repoID, 10),
	})
	return err
}

// registrySet is the head a fetch starts or goes on with: what the upstream lists, the entries it skipped and the licence it names.
type registrySet struct {
	listed, ignored int
	license         rows.DocLicense
}

// startRegistrySet writes or updates the head of a remote's set and returns the keys ("<kind>/<slug>") of the pages it holds; found is
// false when the version's row, or the remote, is gone.
func (s *Store) startRegistrySet(ctx context.Context, repoID int64, name, ver string, h registrySet) (held map[string]bool, found bool, err error) {
	err = s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		v, err := qs.TerraformDocProviderVersion(ctx, q.TerraformDocProviderVersionParams{RepoID: repoID, Name: name, Version: ver})
		if err != nil || len(v) == 0 {
			return err
		}
		found = true
		if err := qs.TerraformStartRegistryDocSet(ctx, q.TerraformStartRegistryDocSetParams{
			RepoID: repoID, Name: name, Version: ver, Listed: int32(min(h.listed, 1<<30)), Ignored: int32(min(h.ignored, 1<<30)), //nolint:gosec // bounded
			License: h.license.SPDX, LicenseUrl: h.license.URL,
		}); err != nil {
			return err
		}
		list, err := qs.TerraformDocSlugs(ctx, q.TerraformDocSlugsParams{RepoID: repoID, Name: name, Version: ver})
		if err != nil {
			return err
		}
		held = make(map[string]bool, len(list))
		for _, p := range list {
			held[p.Kind+"/"+p.Slug] = true
		}
		return nil
	})
	return held, found, err
}

// addRegistryPages adds fetched pages to a remote's set and takes the pages the upstream did not serve off what it lists.
func (s *Store) addRegistryPages(ctx context.Context, repoID int64, name, ver string, pages []rows.DocPage, notServed int) error {
	if len(pages) == 0 && notServed == 0 {
		return nil
	}
	n := len(pages)
	p := q.TerraformAddDocPagesParams{
		RepoID: repoID, Name: name, Version: ver, NotServed: int32(min(notServed, 1<<30)), //nolint:gosec // bounded
		Kinds: make([]string, n), Slugs: make([]string, n), Titles: make([]string, n), Subcategories: make([]string, n),
		Descriptions: make([]string, n), Bodies: make([]string, n), Truncated: make([]bool, n),
	}
	for i, pg := range pages {
		p.Kinds[i], p.Slugs[i], p.Titles[i], p.Subcategories[i] = pg.Kind, pg.Slug, pg.Title, pg.Subcategory
		p.Descriptions[i], p.Bodies[i], p.Truncated[i] = pg.Description, pg.Body, pg.Truncated
	}
	return s.o.DB.InTx(ctx, func(tx meta.Tx) error {
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		_, err = qs.TerraformAddDocPages(ctx, p)
		return err
	})
}
