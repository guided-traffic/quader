package proxy

import (
	"context"
	"crypto/sha256"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// sharingAdapter is a format whose artifacts share content: it names source for every path, and asks the upstream at base+path.
type sharingAdapter struct {
	Adapter
	source string
}

func (sharingAdapter) DiscoveryDocument() (string, string, bool) { return "", "", false }
func (sharingAdapter) InspectsFill(string) bool                  { return false }
func (sharingAdapter) AcceptResponse(string, *http.Response) error {
	return nil
}

func (sharingAdapter) UpstreamRequest(ctx context.Context, b UpstreamBase, path, _ string) (*http.Request, error) {
	u, err := b.Path(path)
	if err != nil {
		return nil, err
	}
	return http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
}

func (a sharingAdapter) SharedSource(context.Context, string) (string, bool, error) {
	return a.source, a.source != "", nil
}

// sharedItems is an item store that holds one item, at held, and records the links committed; a body it is asked to spool is refused,
// so a fetch ends after its upstream request.
type sharedItems struct {
	ItemStore
	held   string
	item   items.Item
	links  []items.CommitSpec
	linked []blob.Digests
}

func (s *sharedItems) Live(_ context.Context, _ items.RepoRef, path string) (items.Item, bool, error) {
	if path != s.held {
		return items.Item{}, false, nil
	}
	return s.item, true, nil
}

func (s *sharedItems) CommitLinked(_ context.Context, spec items.CommitSpec, d blob.Digests) (items.CommitResult, error) {
	s.links = append(s.links, spec)
	s.linked = append(s.linked, d)
	return items.CommitResult{Created: true}, nil
}

func (s *sharedItems) Spool(context.Context, io.Reader, items.IngestOptions) (*items.Spooled, error) {
	return nil, errs.E(errs.Unavailable, errs.CodeObjectStoreUnavail, "not stored in this test")
}

// R-REPO-025 step 10, Q-OCI-280: before a fetch sends anything, the content of the path the adapter names is linked to the requested
// one when its item serves it with the digest the request expects; otherwise the artifact is fetched. A counting upstream on loopback
// sees no request for a link and one for every case that may not link. Unit tier, milliseconds, a body of 5 bytes.
func TestR_REPO_025_AnArtifactWhoseContentTheRepositoryHoldsUnderAnotherPathIsLinkedNotFetched(t *testing.T) {
	body := []byte("layer")
	sum := sha256.Sum256(body)
	var gets atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		gets.Add(1)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := hsProxyConfig(t)
	s := repository.RemoteSettings{
		URL: srv.URL + "/", AuthMode: repository.AuthNone, OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDirect},
		ConnectTimeoutMs: 1000, ReadTimeoutMs: 1000, Limits: repository.RemoteLimits{MaxConcurrentFetches: 4},
	}
	clients, err := upstream.New(upstream.Options{Factory: outbound.New(allowLoopbackOutbound()), Caches: reg, Proxy: cfg, SafetyTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	cl, err := clients.Ephemeral("r", s, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	rem := Remote{Repo: repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "r"}, Class: repository.Remote}, Settings: s, id: 7}

	const (
		src  = "library/app/_blobs/sha256:shared"
		want = "app/_blobs/sha256:shared"
	)
	held := items.Item{
		Path: src, Kind: items.KindFile, Size: int64(len(body)), Digest: sum, MediaType: "application/octet-stream", ContentStatus: "ok",
		UpstreamURL: srv.URL + "/" + src,
	}
	other := sha256.Sum256([]byte("other"))
	cases := []struct {
		name   string
		source string
		item   items.Item
		expect []byte
		link   bool
	}{
		{"a source that serves the expected digest is linked", src, held, sum[:], true},
		{"no source is fetched", "", held, sum[:], false},
		{"a source of another content is fetched", src, held, other[:], false},
		{"a source whose object is missing is fetched", src, func() items.Item { it := held; it.ContentStatus = "missing"; return it }(), sum[:], false},
		{"a request that expects no digest is fetched", src, held, nil, false},
	}
	st := &sharedItems{held: src}
	e, err := newEngine(Options{Runner: nothingStored{}, Items: st, Caches: reg, Clients: staticClients{cl}, Config: cfg}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.cancel)
	e.state.Set(rem.id, &repoState{gone: map[string]string{}})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st.item, st.links, st.linked = c.item, nil, nil
			before := gets.Load()
			rq := Request{Remote: rem, Path: want, Kind: Artifact, Adapter: sharingAdapter{source: c.source}, Expected: Digests{SHA256: c.expect}}
			res := e.fetchDirect(context.Background(), rq, &reqState{role: roleLeader})
			sent := gets.Load() - before
			if !c.link {
				if sent != 1 || len(st.links) != 0 || res.linked {
					t.Fatalf("%d upstream requests and %d links, want the fetch alone", sent, len(st.links))
				}
				return
			}
			if sent != 0 || !res.stored || !res.linked || len(st.links) != 1 {
				t.Fatalf("%d upstream requests, %d links, result %+v: want one link and no request", sent, len(st.links), res)
			}
			spec := st.links[0]
			if spec.Path.Path != want || spec.Origin != items.OriginFill || !spec.MayOverwrite || st.linked[0].SHA256 != sum || st.linked[0].Size != int64(len(body)) {
				t.Errorf("the link committed %+v with %+v", spec, st.linked[0])
			}
			// The item names the address its own path is served at upstream, never the other path.
			if spec.UpstreamURL != srv.URL+"/"+want {
				t.Errorf("UpstreamURL %q, want the requested path's own address", spec.UpstreamURL)
			}
		})
	}
}

// Q-OCI-280: the Cache-Status of an answer linked from what the cache held says that nothing was forwarded.
func TestR_REPO_047_ALinkedArtifactIsAStoredHitThatForwardedNothing(t *testing.T) {
	if got := (CacheStatus{Hit: true, Stored: true, Detail: detailShared}).Header(); got != "quader; hit; stored; detail=shared" {
		t.Fatalf("%q", got)
	}
}
