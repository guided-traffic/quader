package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/repository"
)

// linkShared is the first act of the fetch of an artifact (Q-OCI-280): when the adapter names another path of the repository whose
// content the requested path is entitled to ([SharedContent]), and the item there serves its content with the strong digests the
// request expects, that content is linked to the requested path. The commit writes the item, its cache entry, the populate event and
// artifact.cached in one transaction, as a fill's does, and the request is answered from the stored item: no upstream request, no
// object write. linked false leaves the request to fetch, also after a failure of the lookup or the link, which costs a fetch and
// never an answer.
func (f *fetcher) linkShared(ctx context.Context) (res flightResult, linked bool) {
	e, rq := f.e, f.rq
	sc, ok := rq.Adapter.(SharedContent)
	if !ok || rq.Kind != Artifact || rq.Variant != "" || !rq.Expected.Strong() || passesThrough(rq) {
		return flightResult{}, false
	}
	src, found, err := sc.SharedSource(ctx, rq.Path)
	if err != nil {
		e.log.Warn("the lookup of a shared artifact failed; it is fetched", "repo", rq.Remote.Repo.Name, "path", rq.Path, "error", err)
		return flightResult{}, false
	}
	if !found || src == rq.Path {
		return flightResult{}, false
	}
	it, found, err := e.o.Items.Live(ctx, items.RepoOf(rq.Remote.Repo), src)
	if err != nil || !found || it.Kind != items.KindFile || !it.Readable() {
		return flightResult{}, false
	}
	d := blob.Digests{SHA256: it.Digest, Size: it.Size}
	copy(d.SHA1[:], it.SHA1)
	copy(d.MD5[:], it.MD5)
	copy(d.SHA512[:], it.SHA512)
	if !storedMatches(rq.Expected, d) {
		return flightResult{}, false
	}
	// The address the fetch would have asked: the item names where its content is served upstream under the requested path, never the
	// other path, which a reader of this one may not know of.
	var upstream items.UpstreamAddress
	if asked := f.wouldAsk(ctx); asked != nil {
		upstream.URL = observability.ScrubURL(asked)
		// No request is sent, so the client only says how one would be; without it the address is not public.
		if cl, err := e.o.Clients.For(ctx, rq.Remote.Repo, rq.Remote.Settings); err == nil {
			upstream = f.openAddress(upstream.URL, asked, cl)
		}
	}
	var changed [32]byte
	_, err = e.o.Items.CommitLinked(ctx, items.CommitSpec{
		Repo: rq.Remote.Repo, Path: repository.Cleaned{Path: rq.Path}, MediaType: it.MediaType,
		Origin: items.OriginFill, Upstream: upstream, MayOverwrite: true, Verified: expectedOf(rq.Expected), // storedMatches held it
		Actor: auditActor(rq.Caller), Source: rq.Caller.Source, Endpoint: rq.Caller.Endpoint,
		Extra: f.entryWriter(entryFacts{sha256: d.SHA256, size: d.Size, upstream: upstream, linkedFrom: src}, &changed),
	}, d)
	switch {
	case errors.Is(err, errDigestChanged):
		f.st.fetched.Store(false)               // nothing was sent
		return flightResult{stored: true}, true // another flight stored the entry: everybody is served it (R-REPO-026)
	case err != nil:
		if errs.KindOf(err) != errs.NotFound {
			e.log.Warn("the link of a shared artifact failed; it is fetched", "repo", rq.Remote.Repo.Name, "path", rq.Path, "error", err)
		}
		return flightResult{}, false
	}
	return flightResult{stored: true, linked: true}, true
}

// linkOrRefuse answers a client's miss the upstream cannot be asked for, because the repository is offline or its circuit is open
// (R-REPO-025 steps 6 and 7): content the repository holds under another path the format names is linked and served, as a remote serves
// what it holds while its upstream is down (Q-OCI-280); otherwise refusal is the answer. The link writes an item, so it passes what a fill
// passes first (the negative entry, the populate check, the vulnerability gate) and is never made where writing is not allowed: may is
// false under the global offline switch, which read-only maintenance without cache filling raises too (R-OPS-024). A HEAD and a
// background request are refused as before.
func (e *Engine) linkOrRefuse(ctx context.Context, rq Request, w http.ResponseWriter, r *http.Request, may bool, refusal error) error {
	if !may || r.Method == http.MethodHead || rq.background() || passesThrough(rq) {
		return refusal
	}
	if _, hit := e.neg.lookup(ctx, rq.Remote, rq.Path, rq.Variant); hit || !e.mayFill(ctx, rq) {
		return refusal
	}
	if _, err := e.o.Enforce.GateMiss(ctx, missOf(rq)); err != nil {
		return err
	}
	f := &fetcher{e: e, rq: rq, st: &reqState{role: roleLeader}}
	if _, linked := f.linkShared(ctx); !linked {
		return refusal
	}
	return e.serveStored(ctx, rq, w, CacheStatus{Hit: true, Stored: true, Detail: detailShared})
}

// wouldAsk is the upstream address of the request's own path; nil when the adapter cannot name it.
func (f *fetcher) wouldAsk(ctx context.Context) *url.URL {
	base, err := url.Parse(f.rq.Remote.Settings.URL)
	if err != nil {
		return nil
	}
	req, err := f.rq.Adapter.UpstreamRequest(ctx, UpstreamBase{URL: base}, f.rq.Path, f.rq.Variant)
	if err != nil || req == nil {
		return nil
	}
	return req.URL
}
