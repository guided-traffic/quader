package proxy

import (
	"context"
	"errors"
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
	if !ok || rq.Kind != Artifact || rq.Variant != "" || !rq.Expected.Strong() {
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
	if err != nil || !found || it.Kind != items.KindFile || items.ContentError(it) != nil {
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
	upstream := f.wouldAsk(ctx)
	var changed [32]byte
	_, err = e.o.Items.CommitLinked(ctx, items.CommitSpec{
		Repo: rq.Remote.Repo, Path: repository.Cleaned{Path: rq.Path}, MediaType: it.MediaType,
		Origin: items.OriginFill, UpstreamURL: upstream, MayOverwrite: true,
		Actor: auditActor(rq.Caller), Source: rq.Caller.Source, Endpoint: rq.Caller.Endpoint,
		Extra: f.entryWriter(entryFacts{sha256: d.SHA256, size: d.Size, upstream: upstream, linkedFrom: src}, &changed),
	}, d)
	switch {
	case errors.Is(err, errDigestChanged):
		return flightResult{stored: true}, true // another flight stored the entry: everybody is served it (R-REPO-026)
	case err != nil:
		if errs.KindOf(err) != errs.NotFound {
			e.log.Warn("the link of a shared artifact failed; it is fetched", "repo", rq.Remote.Repo.Name, "path", rq.Path, "error", err)
		}
		return flightResult{}, false
	}
	return flightResult{stored: true, linked: true}, true
}

// wouldAsk is the upstream address of the request's own path, without user info and query; "" when the adapter cannot name it.
func (f *fetcher) wouldAsk(ctx context.Context) string {
	base, err := url.Parse(f.rq.Remote.Settings.URL)
	if err != nil {
		return ""
	}
	req, err := f.rq.Adapter.UpstreamRequest(ctx, UpstreamBase{URL: base}, f.rq.Path, f.rq.Variant)
	if err != nil || req == nil || req.URL == nil {
		return ""
	}
	return observability.ScrubURL(req.URL)
}
