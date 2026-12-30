package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
)

// unrestoredItems is an item store that holds every path with a lost object until a commit wrote it again.
type unrestoredItems struct{ *spoolingItems }

func (s unrestoredItems) Live(_ context.Context, _ items.RepoRef, path string) (items.Item, bool, error) {
	status := "missing"
	if _, ok := s.committed.Load(path); ok {
		status = "ok"
	}
	return items.Item{Path: path, Kind: items.KindFile, ContentStatus: status, EntryStored: true}, true, nil
}

func (unrestoredItems) Usable(ctx context.Context, it items.Item) (items.Item, error) {
	return it, items.ContentError(ctx, it)
}

// documentedAdapter is a format whose files are named by their package's document.
type documentedAdapter struct{ refusingAdapter }

func (documentedAdapter) NamingDocument(string) (doc, pkg string, named bool) {
	return "pkg/index.json", "pkg", true
}

func (documentedAdapter) PackageDocumentPath(string) (string, bool) { return "", false }

// R-LIM-022, R-STOR-027: a caller whose upstream requests are used up reads the same 429 for a file whose stored copy is lost as for one
// the cache never held, by GET, by HEAD and where the package's document is read first: nothing is asked of the upstream and no negative
// entry is written. The refusal is that caller's own: another one, who waited for the same fetch, gets the file. In-memory counters and
// a loopback upstream, bodies of bytes; milliseconds.
func TestR_LIM_022_ALostFileMeetsTheCallersBudgetAsAMissDoes(t *testing.T) {
	const spent, other = "198.51.100.30", "203.0.113.30"
	world := func(t *testing.T) (*refusedWorld, func(client, method, path string, a Adapter) <-chan error) {
		w := newRefusedWorld(t)
		w.body = []byte("{}")
		w.e.o.Items = unrestoredItems{w.items}
		w.e.o.Blobs = storeAway{}
		le := requestsPerHour(1)
		ask := func(client, method, path string, a Adapter) <-chan error {
			done := make(chan error, 1)
			go func() {
				c := le.Begin(limits.Caller{Kind: limits.CallerAnonymous, Anonymous: true, Client: netip.MustParseAddr(client)}, qname.Repo{})
				defer le.Finish(c)
				rq := w.artifact(path)
				rq.Adapter = a
				rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
				done <- w.e.Artifact(limits.WithCharge(context.Background(), c), rq, &clientWriter{header: http.Header{}}, httptest.NewRequest(method, "/x", nil))
			}()
			return done
		}
		if err := within(t, "the first lost file", 3*time.Second, ask(spent, http.MethodGet, "pkg/a.tgz", refusingAdapter{})); err != nil {
			t.Fatal(err)
		}
		w.wantGets(t, 1, "the file the budget paid")
		return w, ask
	}
	refused := func(t *testing.T, w *refusedWorld, path string, err error) {
		t.Helper()
		ee, ok := errs.As(err)
		if !ok || ee.Status() != http.StatusTooManyRequests || ee.Code != errs.CodeUpstreamLimitReached {
			t.Fatalf("the caller at its budget: %v, want its 429", err)
		}
		if ee.RetryAfter <= time.Minute || ee.Headers["Cache-Status"] == "" {
			t.Errorf("Retry-After %v, Cache-Status %q, want the rest of the hour and the status", ee.RetryAfter, ee.Headers["Cache-Status"])
		}
		if _, hit := w.e.neg.lookup(context.Background(), w.rem, path, ""); hit {
			t.Error("a negative entry was written")
		}
	}

	for _, c := range []struct {
		name, method string
		adapter      Adapter
	}{
		{"a GET", http.MethodGet, refusingAdapter{}},
		{"a HEAD", http.MethodHead, refusingAdapter{}},
		{"a file whose package's document is read first", http.MethodGet, documentedAdapter{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ask := world(t)
			refused(t, w, "pkg/b.tgz", within(t, "the answer", 3*time.Second, ask(spent, c.method, "pkg/b.tgz", c.adapter)))
			w.wantGets(t, 1, "a refused request")
		})
	}

	t.Run("another caller who waited for the fetch", func(t *testing.T) {
		w, ask := world(t)
		held := make(chan struct{})
		leader := ask(spent, http.MethodGet, "pkg/b.tgz", heldAdapter{held: held})
		joined := func(n int64) func() bool {
			return func() bool {
				w.e.fmu.Lock()
				defer w.e.fmu.Unlock()
				fl := w.e.flights[w.rem.flightKey("pkg/b.tgz", "").String()]
				return fl != nil && fl.joined.Load() == n
			}
		}
		waitFor(t, joined(0))
		waiter := ask(other, http.MethodGet, "pkg/b.tgz", refusingAdapter{})
		waitFor(t, joined(1))
		close(held)
		refused(t, w, "pkg/b.tgz", within(t, "the caller at its budget", 3*time.Second, leader))
		if err := within(t, "the caller that waited", 3*time.Second, waiter); err != nil {
			t.Errorf("the caller that waited: %v, want the file", err)
		}
		w.wantGets(t, 2, "the second caller's file")
	})
}

// heldAdapter holds the fetch before it asks for its budget.
type heldAdapter struct {
	refusingAdapter
	held <-chan struct{}
}

func (a heldAdapter) DiscoveryDocument() (string, string, bool) {
	<-a.held
	return "", "", false
}
