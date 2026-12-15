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
		head, err := qs.TerraformDocSet(ctx, q.TerraformDocSetParams{MaxResumes: maxResumes, RepoID: repoID, Name: name, Version: ver})
		if err != nil || len(head) == 0 {
			return err
		}
		found = true
		h := head[0]
		idx = rows.DocIndex{
			DocHead: rows.DocHead{Source: h.Source, Pages: int(h.Pages), Listed: int(h.Listed), FetchStopped: h.FetchStopped}, Ignored: int(h.Ignored),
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
		head, err := qs.TerraformDocSet(ctx, q.TerraformDocSetParams{MaxResumes: maxResumes, RepoID: repoID, Name: name, Version: ver})
		if err != nil || len(head) == 0 {
			return err
		}
		found = true
		h = rows.DocHead{Source: head[0].Source, Pages: int(head[0].Pages), Listed: int(head[0].Listed), FetchStopped: head[0].FetchStopped}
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

// registrySet is the head a fetch starts or goes on with: what the upstream lists, the keys ("<kind>/<slug>") of the entries it will ask
// for, the entries it skipped and the licence it names.
type registrySet struct {
	listed, ignored int
	keys            []string
	license         rows.DocLicense
}

// startRegistrySet writes or updates the head of a remote's set and returns the keys ("<kind>/<slug>") of the pages it holds and of the
// pages the upstream did not serve (Q-TF-117); found is false when the version's row, or the remote, is gone. listed counts no page the
// upstream did not serve that the index still lists, so a later run starts from the count the last one left; a page the index no longer
// lists is dropped from not_served.
func (s *Store) startRegistrySet(ctx context.Context, repoID int64, name, ver string, h registrySet) (held, notServed map[string]bool, found bool, err error) {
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
		was, err := qs.TerraformDocNotServed(ctx, q.TerraformDocNotServedParams{RepoID: repoID, Name: name, Version: ver})
		if err != nil {
			return err
		}
		listed := make(map[string]bool, len(h.keys))
		for _, k := range h.keys {
			listed[k] = true
		}
		keep := make([]string, 0, len(was))
		notServed = make(map[string]bool, len(was))
		for _, k := range was {
			if listed[k] && !notServed[k] {
				keep = append(keep, k)
				notServed[k] = true
			}
		}
		if err := qs.TerraformStartRegistryDocSet(ctx, q.TerraformStartRegistryDocSetParams{
			RepoID: repoID, Name: name, Version: ver, Listed: int32(min(h.listed-len(keep), 1<<30)), Ignored: int32(min(h.ignored, 1<<30)), //nolint:gosec // bounded
			License: h.license.SPDX, LicenseUrl: h.license.URL, NotServed: keep,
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
	return held, notServed, found, err
}

// addRegistryPages adds fetched pages to a remote's set, takes the pages the upstream did not serve (their keys, "<kind>/<slug>") off
// what it lists and keeps them in not_served.
func (s *Store) addRegistryPages(ctx context.Context, repoID int64, name, ver string, pages []rows.DocPage, notServed []string) error {
	if len(pages) == 0 && len(notServed) == 0 {
		return nil
	}
	n := len(pages)
	p := q.TerraformAddDocPagesParams{
		// Never nil: a nil slice is NULL, whose cardinality is NULL, and GREATEST would set listed to pages.
		RepoID: repoID, Name: name, Version: ver, NotServed: append([]string{}, notServed...),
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

// maxResumes is how often the task describe takes up a set in part without a run adding a page in between (Q-TF-116): the queue's own
// attempts of R-TF-024 once more, a set's five fetches without progress over five runs of the task.
const maxResumes = 5

// ResumePort is the Terraform entry of the task describe (remotedescribe.Port, R-TF-024, Q-TF-116): it queues the fetch of every remote
// set in part whose job ended after its attempts, so that the set is completed without another zip of its version, at most maxResumes
// times without progress.
type ResumePort struct{ S *Store }

// QueueUndescribed implements remotedescribe.Port: one batch of sets after the cursor, each fetch queued and counted on its set.
func (p ResumePort) QueueUndescribed(ctx context.Context, after int64, limit, priority int) (next int64, queued int, done bool, err error) {
	if p.S.o.Jobs == nil {
		return after, 0, true, errNotBuilt("the documentation fetch queue")
	}
	err = p.S.o.DB.InTx(ctx, func(tx meta.Tx) error {
		next, queued, done = after, 0, false
		qs, err := txQueries(tx)
		if err != nil {
			return err
		}
		list, err := qs.TerraformDocSetsToResume(ctx, q.TerraformDocSetsToResumeParams{
			MaxResumes: maxResumes, After: after, RowLimit: int32(min(limit, 1<<20)), //nolint:gosec // bounded above
		})
		if err != nil {
			return err
		}
		done = len(list) < limit
		for _, r := range list {
			res, err := p.S.o.Jobs.Enqueue(ctx, tx, jobs.EnqueueSpec{
				Kind: ProviderDocsJobKind, DedupKey: ProviderDocsKey(r.RepoID, r.Name, r.Version), Priority: priority,
				Args: ProviderDocsArgs{RepoID: r.RepoID, Name: r.Name, Version: r.Version}, TargetKind: "repository",
				TargetKey: strconv.FormatInt(r.RepoID, 10),
			})
			if err != nil {
				return err
			}
			if res.Created {
				queued++
				if err := qs.TerraformDocSetResumed(ctx, q.TerraformDocSetResumedParams{RepoID: r.RepoID, Name: r.Name, Version: r.Version}); err != nil {
					return err
				}
			}
			next = r.VersionID
		}
		return nil
	})
	return next, queued, done, err
}

// HasUndescribed implements remotedescribe.Port: whether a set in part waits to be taken up.
func (p ResumePort) HasUndescribed(ctx context.Context) (bool, error) {
	var left bool
	err := p.S.read(ctx, nil, func(qs *q.Queries) error {
		list, err := qs.TerraformDocSetsToResume(ctx, q.TerraformDocSetsToResumeParams{MaxResumes: maxResumes, After: 0, RowLimit: 1})
		left = len(list) > 0
		return err
	})
	return left, err
}
