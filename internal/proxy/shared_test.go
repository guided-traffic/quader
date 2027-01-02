package proxy

import (
	"context"
	"crypto/sha256"
	"errors"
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
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/observability"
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
	// refuse, when set, is what every link ends with.
	refuse error
}

func (s *sharedItems) Live(_ context.Context, _ items.RepoRef, path string) (items.Item, bool, error) {
	if path != s.held {
		return items.Item{}, false, nil
	}
	return s.item, true, nil
}

func (s *sharedItems) CommitLinked(_ context.Context, spec items.CommitSpec, d blob.Digests) (items.CommitResult, error) {
	if s.refuse != nil {
		return items.CommitResult{}, s.refuse
	}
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
		Cache: repository.RemoteCache{StoreArtifacts: true},
		URL:   srv.URL + "/", AuthMode: repository.AuthNone, OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDirect},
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
	token := observability.Secret("token")
	withAccount := s
	withAccount.AuthMode = repository.AuthBearer
	signedIn, err := clients.Ephemeral("r", withAccount, &token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(signedIn.Close)
	rem := Remote{Repo: repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "r"}, Class: repository.Remote, Format: "presets"}, Settings: s, id: 7}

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
		cl     *upstream.Client
	}{
		{"a source that serves the expected digest is linked", src, held, sum[:], true, cl},
		{"and where the remote has an account by now", src, held, sum[:], true, signedIn},
		{"no source is fetched", "", held, sum[:], false, cl},
		{"a source of another content is fetched", src, held, other[:], false, cl},
		{"a source whose object is missing is fetched", src, func() items.Item { it := held; it.ContentStatus = "missing"; return it }(), sum[:], false, cl},
		{"a request that expects no digest is fetched", src, held, nil, false, cl},
	}
	st := &sharedItems{held: src}
	e, err := newEngine(Options{Runner: nothingStored{}, Items: st, Caches: reg, Clients: staticClients{cl}, Config: cfg, Catalog: presetsAt(srv.URL + "/")}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.cancel)
	e.state.Set(rem.id, &repoState{gone: map[string]goneMark{}})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st.item, st.links, st.linked = c.item, nil, nil
			e.o.Clients = staticClients{c.cl}
			before := gets.Load()
			rq := Request{Remote: rem, Path: want, Kind: Artifact, Adapter: sharingAdapter{source: c.source}, Expected: Digests{SHA256: c.expect}}
			res, _ := e.fetchDirect(context.Background(), rq, &reqState{role: roleLeader}, time.Time{})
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
			// The item names the address its own path is served at upstream, never the other path, and every reader may be told it where
			// the upstream is a preset and a request would go without an account (Q-CUR-93310).
			if want := (items.UpstreamAddress{URL: srv.URL + "/" + want, Public: c.cl == cl}); spec.Upstream != want {
				t.Errorf("the address %+v, want the requested path's own, %+v", spec.Upstream, want)
			}
		})
	}
}

// mayPopulate is a populate check that allows every fill.
type mayPopulate struct{}

func (mayPopulate) May(context.Context) bool              { return true }
func (mayPopulate) Deny(context.Context) error            { return nil }
func (mayPopulate) Record(context.Context, meta.Tx) error { return nil }
func (mayPopulate) Endpoint() (string, bool)              { return "default", true }

// linkingItems is sharedItems whose linked items are live afterwards, so that the answer serves them.
type linkingItems struct{ sharedItems }

func (s *linkingItems) Live(ctx context.Context, ref items.RepoRef, path string) (items.Item, bool, error) {
	for _, l := range s.links {
		if l.Path.Path == path {
			it := s.item
			it.Path = path
			return it, true, nil
		}
	}
	return s.sharedItems.Live(ctx, ref, path)
}

// noClients gives no client, as for a repository whose secret cannot be read: the link needs none.
type noClients struct{}

func (noClients) For(context.Context, repository.Repository, repository.RemoteSettings) (*upstream.Client, error) {
	return nil, errors.New("no client")
}

// R-REPO-025 steps 6 and 7, Q-OCI-280 (decision #105b under D11): a remote serves what it holds while its upstream is down, so an offline
// remote and one whose circuit is open link content another path of the repository holds and serve it, instead of 404 not_cached_offline
// and 503 upstream_assumed_offline; a path the format names no source for (a digest no manifest of the name names) is refused as before,
// and so is every link under the global offline switch, which read-only maintenance without cache filling raises. No upstream is
// involved: the requests never reach a fetch. Unit tier, milliseconds, a body of 5 bytes.
func TestR_REPO_025_AnOfflineRemoteOrOneWhoseCircuitIsOpenServesSharedContentItHolds(t *testing.T) {
	body := []byte("layer")
	sum := sha256.Sum256(body)
	const (
		src  = "library/app/_blobs/sha256:shared"
		want = "app/_blobs/sha256:shared"
	)
	held := items.Item{Path: src, Kind: items.KindFile, Size: int64(len(body)), Digest: sum, ContentStatus: "ok"}
	cfg := hsProxyConfig(t)
	engine := func(t *testing.T, global bool) (*Engine, *linkingItems) {
		t.Helper()
		reg, err := cache.NewRegistry(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		st := &linkingItems{sharedItems{held: src, item: held}}
		e, err := newEngine(Options{
			Runner: nothingStored{}, Items: st, Caches: reg, Clients: noClients{}, Config: cfg, GlobalOffline: func() bool { return global },
		}, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(e.cancel)
		return e, st
	}
	request := func(mode, source string, served *int) Request {
		rem := Remote{Repo: repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "r"}, Class: repository.Remote}, id: 7}
		rem.Settings.URL = "https://upstream.invalid/"
		rem.Settings.Cache.StoreArtifacts = true
		rem.Settings.Availability.Mode = mode
		rem.Settings.Availability.CircuitOpenSeconds = 300
		return Request{
			Remote: rem, Path: want, Kind: Artifact, Adapter: sharingAdapter{source: source}, Expected: Digests{SHA256: sum[:]},
			Populate: mayPopulate{},
			Serve:    func(context.Context, http.ResponseWriter, items.Item) error { *served++; return nil },
		}
	}
	get := httptest.NewRequest(http.MethodGet, "/v2/app/blobs/x", nil)
	codeOf := func(err error) string {
		if ee, ok := errs.As(err); ok {
			return ee.Code
		}
		return ""
	}

	t.Run("offline", func(t *testing.T) {
		e, st := engine(t, false)
		e.state.Set(7, &repoState{gone: map[string]goneMark{}})
		served := 0
		rec := httptest.NewRecorder()
		if err := e.Artifact(context.Background(), request(repository.AvailabilityOffline, src, &served), rec, get); err != nil {
			t.Fatalf("an offline remote refused content it holds under another name: %v", err)
		}
		if served != 1 || len(st.links) != 1 || rec.Header().Get("Cache-Status") != "quader; hit; stored; detail=shared" {
			t.Fatalf("served %d, %d links, Cache-Status %q", served, len(st.links), rec.Header().Get("Cache-Status"))
		}
		err := e.Artifact(context.Background(), request(repository.AvailabilityOffline, "", &served), httptest.NewRecorder(), get)
		if codeOf(err) != errs.CodeNotCachedOffline || len(st.links) != 1 {
			t.Fatalf("a path with no source offline: %v, %d links", err, len(st.links))
		}
	})
	t.Run("the circuit is open", func(t *testing.T) {
		e, st := engine(t, false)
		e.state.Set(7, &repoState{gone: map[string]goneMark{}, hasOpen: true, openUntil: time.Now().Add(time.Hour)})
		served := 0
		if err := e.Artifact(context.Background(), request(repository.AvailabilityOnline, src, &served), httptest.NewRecorder(), get); err != nil {
			t.Fatalf("a remote whose circuit is open refused content it holds under another name: %v", err)
		}
		if served != 1 || len(st.links) != 1 {
			t.Fatalf("served %d, %d links", served, len(st.links))
		}
		err := e.Artifact(context.Background(), request(repository.AvailabilityOnline, "", &served), httptest.NewRecorder(), get)
		if codeOf(err) != errs.CodeUpstreamAssumedOffline {
			t.Fatalf("a path with no source behind an open circuit: %v", err)
		}
	})
	t.Run("the global offline switch links nothing", func(t *testing.T) {
		e, st := engine(t, true)
		e.state.Set(7, &repoState{gone: map[string]goneMark{}})
		served := 0
		err := e.Artifact(context.Background(), request(repository.AvailabilityOnline, src, &served), httptest.NewRecorder(), get)
		if codeOf(err) != errs.CodeNotCachedOffline || len(st.links) != 0 {
			t.Fatalf("under the global switch: %v, %d links", err, len(st.links))
		}
	})
}

// R-REPO-047: an answer from the stored item is forwarded only where the request's own fetch asked the upstream; the other answers are hits,
// one linked from what the cache held included (Q-OCI-280). Unit tier, milliseconds.
func TestR_REPO_047_OnlyARequestThatAskedTheUpstreamAnswersForwarded(t *testing.T) {
	for _, c := range []struct {
		name                       string
		fetched, collapsed, linked bool
		want                       string
	}{
		{"its own fetch", true, false, false, "quader; fwd=uri-miss; fwd-status=200; stored"},
		{"its own fetch after it had waited for another one", true, true, false, "quader; fwd=uri-miss; fwd-status=200; stored"},
		{"another request's fetch", false, true, false, "quader; hit; collapsed"},
		{"stored when its turn came", false, false, false, "quader; hit"},
		{"linked", true, false, true, "quader; hit; stored; detail=shared"},
	} {
		st := &reqState{collapsed: c.collapsed}
		st.fetched.Store(c.fetched)
		if got := storedStatus(st, flightResult{stored: true, linked: c.linked}).Header(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	t.Run("another request stored the path while this one linked it", func(t *testing.T) {
		sum := sha256.Sum256([]byte("layer"))
		st := &sharedItems{held: "a", item: items.Item{Path: "a", Kind: items.KindFile, Digest: sum, ContentStatus: "ok"}, refuse: errDigestChanged}
		w := newLargeWorld(t, func(http.ResponseWriter, *http.Request) { t.Error("the upstream was asked") })
		w.e.o.Items = st
		rq := w.artifact("b")
		rq.Adapter, rq.Expected = sharingAdapter{source: "a"}, Digests{SHA256: sum[:]}
		own := &reqState{}
		if res, _ := w.e.fetchDirect(t.Context(), rq, own, time.Time{}); !res.stored || res.linked || storedStatus(own, res).Header() != "quader; hit" {
			t.Fatalf("%+v answered as %q, want a hit", res, storedStatus(own, res).Header())
		}
	})
}
