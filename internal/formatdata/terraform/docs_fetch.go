package terraform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/providerdocs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The job terraform-provider-docs (formats/terraform.md R-TF-024, Q-TF-96): after a remote stored a provider version's first zip, its
// documentation is fetched from the upstream's documentation host, one request for the index and one per page, as background requests
// of the remote (Host.BackgroundUpstream): its egress rules and outbound proxy, its offline switch, its background share and the pace a
// rate-limit answer sets apply, and the documentation's host must be one of its extra hosts. One request at a time, docsPace apart. The pages are written as they arrive, a
// batch at a time, so that an attempt that ends early keeps them and the queue's next attempt asks only for the rest; a page the upstream
// did not serve is kept as such (not_served) and never asked for again (Q-TF-117). A set whose job ended after its attempts is taken up
// by the task describe (ResumePort, Q-TF-116).
//
//	index.json ──▶ withheld (no OSI-approved licence, blocked): nothing is stored
//	           ──▶ head: listed, licence ──▶ page by page ──▶ batch of docsBatch pages ──▶ tf_doc_pages, head.pages
//	                                       └▶ not served (404, an error page): head.listed - 1, head.not_served + key

// Background gives the job the upstream of one remote repository for one run (Host.BackgroundUpstream, Q-REPO-272).
type Background interface {
	Upstream(ctx context.Context, repoID int64, jobID string) (discover.Upstream, error)
}

// The job's bounds: an attempt only stops when it hangs (hashicorp/aws lists about 2,500 pages on the OpenTofu Registry, which a
// sequential fetch reads in minutes); the queue's attempts go on from the pages written.
const (
	docsTimeout  = 30 * time.Minute
	docsAttempts = 5
	// docsBatch is the number of pages one write adds.
	docsBatch = 50
	// docsPace is the least time between two requests of a run: at most 20 a second against the upstream, one at a time, below the
	// remote's background share and the waits a rate-limit answer sets; hashicorp/aws's pages take about two minutes of it.
	docsPace = 50 * time.Millisecond
)

// ProviderDocsHandler is the handler of the job terraform-provider-docs. A version that is gone, a remote whose upstream serves no
// documentation Quader fetches, an upstream without an index of the version and a version it withholds end the job without a set; a
// version that holds a complete set ends it at once. A server's failure, a transport failure and a long wait the upstream asked for
// are retried as the queue retries; an answer no retry changes (providerdocs.ErrRefused) and a host the remote may not reach fail the
// job, keeping the pages written.
func ProviderDocsHandler(st *Store, bg Background) jobs.Handler {
	return func(ctx context.Context, run *jobs.Run) error {
		var a ProviderDocsArgs
		if err := json.Unmarshal(run.Args, &a); err != nil {
			return jobs.Permanent(fmt.Errorf("terraform-provider-docs: the arguments do not read: %w", err))
		}
		host, ns, typ, ok := splitMirrored(a.Name)
		if !ok {
			return jobs.Permanent(fmt.Errorf("terraform-provider-docs: %q is no remote's provider", a.Name))
		}
		src, ok := providerdocs.SourceOf(host)
		if !ok {
			return run.SetResult(docsResult{Outcome: "no-source"})
		}
		up, err := bg.Upstream(ctx, a.RepoID, run.ID)
		if err != nil {
			return err
		}
		f := docsFetch{st: st, up: up, src: src, a: a, ns: ns, typ: typ}
		res, err := f.run(ctx)
		if errors.Is(err, providerdocs.ErrRefused) || unreachable(err) {
			return jobs.Permanent(err)
		}
		if err != nil {
			return err
		}
		return run.SetResult(res)
	}
}

// docsResult is the job's result: what it did with the version's documentation.
type docsResult struct {
	// Outcome is "fetched", "none" (the upstream has no index of the version), "withheld-license", "withheld-blocked", "gone" (the
	// version's row is gone) or "no-source".
	Outcome string `json:"outcome"`
	// Listed, Fetched and NotServed count the pages the index lists, those this run stored and those the upstream did not serve.
	Listed    int `json:"listed,omitempty"`
	Fetched   int `json:"fetched,omitempty"`
	NotServed int `json:"notServed,omitempty"`
}

// docsFetch is one run of the job.
type docsFetch struct {
	st      *Store
	up      discover.Upstream
	src     providerdocs.Source
	a       ProviderDocsArgs
	ns, typ string
	batch   []rows.DocPage
	skipped []string
	res     docsResult
}

func (f *docsFetch) run(ctx context.Context) (docsResult, error) {
	l, found, err := f.src.Index(ctx, f.up, f.ns, f.typ, f.a.Version)
	switch {
	case err != nil:
		return f.res, err
	case !found || (l.Listed == 0 && l.Withheld == ""):
		return docsResult{Outcome: "none"}, nil
	case l.Withheld != "":
		return docsResult{Outcome: "withheld-" + l.Withheld}, nil
	}
	keys := make([]string, len(l.Entries))
	for i, e := range l.Entries {
		keys[i] = e.Key()
	}
	held, notServed, found, err := f.st.startRegistrySet(ctx, f.a.RepoID, f.a.Name, f.a.Version,
		registrySet{listed: l.Listed, ignored: l.Ignored, keys: keys, license: l.License})
	if err != nil || !found {
		return docsResult{Outcome: "gone"}, err
	}
	f.res = docsResult{Outcome: "fetched", Listed: l.Listed - len(notServed)}
	for _, e := range l.Entries {
		if held[e.Key()] || notServed[e.Key()] {
			continue
		}
		if err := pace(ctx); err != nil {
			return f.res, errors.Join(err, f.flush(ctx))
		}
		p, served, err := f.src.Page(ctx, f.up, f.ns, f.typ, f.a.Version, e)
		if err != nil {
			// What arrived stays: the next attempt asks only for the rest.
			return f.res, errors.Join(err, f.flush(ctx))
		}
		if served {
			f.batch = append(f.batch, p)
		} else {
			f.skipped = append(f.skipped, e.Key())
		}
		if len(f.batch)+len(f.skipped) >= docsBatch {
			if err := f.flush(ctx); err != nil {
				return f.res, err
			}
		}
	}
	return f.res, f.flush(ctx)
}

// flush writes the pages fetched since the last write.
func (f *docsFetch) flush(ctx context.Context) error {
	if err := f.st.addRegistryPages(ctx, f.a.RepoID, f.a.Name, f.a.Version, f.batch, f.skipped); err != nil {
		return err
	}
	f.res.Fetched += len(f.batch)
	f.res.NotServed += len(f.skipped)
	f.batch, f.skipped = f.batch[:0], f.skipped[:0]
	return nil
}

// unreachable reports whether the remote may not reach the documentation's host: it is not one of the remote's extra hosts (a remote
// created with another URL than the preset's), the egress rules refuse it, or it would leave https. No attempt changes that.
func unreachable(err error) bool {
	e, ok := errs.As(err)
	return ok && (e.Code == errs.CodeForeignHostDenied || e.Code == errs.CodeEgressDenied || e.Code == errs.CodeInsecureRedirect)
}

// pace waits docsPace, or until the run ends.
func pace(ctx context.Context) error {
	t := time.NewTimer(docsPace)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// splitMirrored splits a remote's provider name "<hostname>/<namespace>/<type>".
func splitMirrored(name string) (host, ns, typ string, ok bool) {
	seg := strings.Split(name, "/")
	if len(seg) != 3 || seg[0] == "" || seg[1] == "" || seg[2] == "" {
		return "", "", "", false
	}
	return seg[0], seg[1], seg[2], true
}
