package formathost

import (
	"context"
	"errors"
	"net/http"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/proxy"
)

// Query implements [formats.RemoteFetcher]: the pass-through of a Volatile request (R-ARCH-013
// step 6). The format's adapter builds the upstream request and checks the response; the engine
// sends it through the repository's client and owns the per-replica cache, the circuit and the
// metrics. The populate check is the request's, as for an artifact, so a caller who may not fill
// the repository is served from the cache only. A format whose upstream addressing follows a
// discovery document gets it resolved, as a fetch does, before its adapter builds the request
// (Q-ARCH-282). A query about a package the remote keeps from its upstream is not sent: it answers
// ErrOffline, as for a remote that may not ask (withheld, R-CUR-002).
func (r *remote) Query(ctx context.Context, rq *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	if err := r.handsOut(rq, q.Path); err != nil {
		return nil, err
	}
	rem, err := proxy.NewRemote(*rq.Repo)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The repository is not a usable remote repository.", errs.WithCause(err))
	}
	f, ok := r.h.o.Formats(rq.Repo.Format)
	if !ok || f.Remote() == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The format has no remote adapter.")
	}
	ra, settings := f.Remote(), formatSettings(rq.Repo.Config, f.Descriptor().ID)
	disc := formats.RemoteCapabilities(f.Descriptor().ID).Discovery
	pr := principalOf(ctx)
	info := queryInfo(f, q)
	if away, err := r.withheld(ctx, rq, info.Package); err != nil {
		return nil, err
	} else if away {
		return nil, formats.ErrOffline
	}
	mode, pop := r.queryChecks(ctx, rq, info, q.Path)
	res, err := r.e.Query(ctx, proxy.QueryRequest{
		Remote: rem, Path: q.Path.Path,
		Build: func(ctx context.Context, b proxy.UpstreamBase) (*http.Request, error) {
			rc := formats.RemoteContext{Repo: rq.Repo, Upstream: b.URL, Settings: settings, Data: r.h.o.Bindings.Get(f.Descriptor().ID)}
			if disc != nil {
				d, err := r.discovery(ctx, rq, disc, rc)
				if err != nil {
					return nil, err
				}
				rc.Discovery = d
			}
			return ra.UpstreamQuery(ctx, rc, q)
		},
		Accept: func(path string, resp *http.Response) error {
			return ra.AcceptResponse(formats.Path{Path: path}, resp)
		},
		TTL: q.TTL, MaxBytes: f.Descriptor().MaxDocumentBytes, Mode: mode,
		Auth:     handshakeOf(formats.RemoteCapabilities(f.Descriptor().ID), rq.Repo, settings, nil, r.h.o.Bindings.Get(f.Descriptor().ID)),
		Populate: pop,
		Caller: proxy.CallerFacts{
			Principal: pr.ID, Actor: edge.ActorFrom(pr), Source: caller.SourceFrom(ctx), Endpoint: rq.Subject.Endpoint,
			SpoolKey: queryCaller(ctx, rq.Subject),
		},
	})
	if errors.Is(err, proxy.ErrOffline) {
		return nil, formats.ErrOffline
	}
	if err != nil {
		return nil, err
	}
	return &formats.QueryResult{
		ContentType: res.ContentType, Body: res.Body, FetchedAt: res.FetchedAt, Cached: res.Cached, Collapsed: res.Collapsed,
	}, nil
}

// queryCaller is whose part of the fetch slots a query counts on (R-REPO-040): its caller's, and nobody's while a format works for a
// background download, whoever started it.
func queryCaller(ctx context.Context, sub authz.Subject) string {
	if _, bg := backgroundFrom(ctx); bg {
		return ""
	}
	return spoolKey(ctx, sub)
}

// withheld reports whether a client's query tells the upstream a package the remote keeps from it (R-CUR-002): one its delivery rules do
// not deliver, or, on a remote addressed directly, one a global claim covers (R-REPO-023). A member's request asks no claim: a pin rule of
// the virtual repository may send a claimed name to the member, and only the virtual repository's resolution knows it. Background work and
// the catalogue's reads are exempt, as in request.
func (r *remote) withheld(ctx context.Context, rq *formats.Request, pkg string) (bool, error) {
	if _, bg := backgroundFrom(ctx); bg || pkg == "" || ctx.Value(catalogueFlow{}) != nil {
		return false, nil
	}
	if set := formats.Delivery(rq); set != nil && !set.Package(pkg).Delivered {
		return true, nil
	}
	if r.h.o.Refusal == nil || rq.Addressed() != rq.Repo.Name {
		return false, nil
	}
	return r.h.o.Refusal.RemoteRefused(ctx, *rq.Repo, pkg, nil)
}

// queryChecks are the mode and the populate check of a query: the caller's, or, for a query a format makes while it works for a pass or a
// background download (Go's lookup in its checksum database before the version is stored, formats/go.md R-GO-012), the work's: the mode
// Normal and the populate check the system passes, as the work's fetches have, whatever the request the work was handed carries.
func (r *remote) queryChecks(ctx context.Context, rq *formats.Request, info formats.PathInfo, p formats.Path) (proxy.Mode, proxy.Populate) {
	if bg, ok := backgroundFrom(ctx); ok {
		return proxy.Normal, bg.populate(rq, info, p)
	}
	return modeOf(rq), &populate{h: r.h, rq: rq, coord: populateCoordinate(rq, info, p)}
}

// queryInfo classifies the path of a query for its populate check: the package is the format's Classify's or, where that names
// none, the one the query carries, so that a fill permission scoped by package decides a pass-through query (R-OCI-022).
func queryInfo(f formats.Format, q formats.Query) formats.PathInfo {
	info := f.Classify(q.Path)
	if info.Package == "" {
		info.Package = q.Package
	}
	return info
}

// discovery resolves the discovery document of the repository for a query, the way the engine's
// fetch resolves it before it builds an upstream request (R-NUGET-014, Q-ARCH-282): the stored
// metadata document, fresh or revalidated, read with the caller's mode and populate check, parsed
// by the format. A caller who may not fill the repository is served the stored document; when
// none is stored, the query is answered as one that may not contact the upstream (ErrOffline),
// and no refused fill is audited, because a query never brings content into the repository.
func (r *remote) discovery(ctx context.Context, rq *formats.Request, d formats.Discoverer, rc formats.RemoteContext) (any, error) {
	p, variant, ok := d.DiscoveryDocument()
	if !ok {
		return nil, nil
	}
	preq, err := r.request(ctx, rq, p, variant, proxy.Metadata)
	if err != nil {
		return nil, err
	}
	if pop, ok := preq.Populate.(*populate); ok {
		preq.Populate = quietPopulate{pop}
	}
	stored, err := r.e.Metadata(ctx, preq)
	if e, ok := errs.As(err); ok && e.Code == errs.CodePopulateNotPermitted {
		return nil, proxy.ErrOffline
	}
	doc, err := r.document(rq, stored, err)
	if err != nil {
		return nil, err
	}
	if doc.Status.Negative || doc.Bytes == nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream of "+rq.Repo.Name.String()+" has no discovery document, so the addresses of its resources are unknown.")
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return nil, err
	}
	return d.ParseDiscovery(ctx, rc, b)
}

// quietPopulate is the populate check of the discovery document a query reads on its way: a
// refusal answers the query from the cache (ErrOffline), as the engine answers a query a caller
// may not fill, and is not audited as a refused fill (Q-ARCH-270).
type quietPopulate struct{ *populate }

// Deny refuses without an audit event.
func (quietPopulate) Deny(context.Context) error { return nil }
