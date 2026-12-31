package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/repository"
)

// What a request that waited for another one's fetch answers is its own (R-REPO-026, R-REPO-033, R-STOR-012), at the unit tier: a loopback
// upstream, bodies of bytes, milliseconds. The order is held by the requests counted on the flight before its fetch goes on.

// versionedClients builds a client for the stored version of a repository alone; the first build of another waits for held.
type versionedClients struct {
	Clients
	stored int64
	held   <-chan struct{}
}

func (c versionedClients) For(ctx context.Context, r repository.Repository, s repository.RemoteSettings) (*upstream.Client, error) {
	if r.Version == c.stored {
		return c.Clients.For(ctx, r, s)
	}
	<-c.held
	return nil, errs.E(errs.Unavailable, errs.CodeUnavailable, "The configuration changed.", errs.WithRetryAfter(time.Second), errs.WithCause(upstream.ErrVersionNotStored))
}

// joinedBy waits until n requests joined the flight of path.
func (w *largeWorld) joinedBy(t *testing.T, path string, n int64) {
	t.Helper()
	key := w.rem.flightKey(path, "").String()
	waitFor(t, func() bool {
		w.e.fmu.Lock()
		defer w.e.fmu.Unlock()
		fl := w.e.flights[key]
		return fl != nil && fl.joined.Load() == n
	})
}

// asks starts a client's GET of rq under ctx.
func (w *largeWorld) asks(ctx context.Context, rq Request) <-chan error {
	done := make(chan error, 1)
	rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
	go func() {
		done <- w.e.Artifact(ctx, rq, &clientWriter{header: http.Header{}}, httptest.NewRequest(http.MethodGet, "/x", nil))
	}()
	return done
}

// R-REPO-033: the refusal of a repository held in older settings than the stored ones answers whoever holds them. A request that holds the
// stored ones and joined that fetch fetches for itself; one with the same older settings gets the refusal.
func TestR_REPO_033_ARequestWithNewerSettingsIsNotAnsweredWithTheRefusalOfOlderOnes(t *testing.T) {
	w := newRefusedWorld(t)
	w.body = []byte("{}")
	w.e.o.Items = liveItems{w.items}
	held := make(chan struct{})
	w.e.o.Clients = versionedClients{Clients: w.e.o.Clients, stored: 2, held: held}
	at := func(version int64) Request {
		rq := w.artifact("pkg/a.tgz")
		rq.Remote.Repo.Version = version
		return rq
	}
	leader := w.asks(context.Background(), at(1))
	w.joinedBy(t, "pkg/a.tgz", 0)
	older := w.asks(context.Background(), at(1))
	w.joinedBy(t, "pkg/a.tgz", 1)
	newer := w.asks(context.Background(), at(2))
	w.joinedBy(t, "pkg/a.tgz", 2)
	close(held)
	for who, c := range map[string]<-chan error{"the request that led": leader, "the one with the same settings": older} {
		if err := within(t, who, 3*time.Second, c); !errors.Is(err, upstream.ErrVersionNotStored) {
			t.Errorf("%s: %v, want the refusal of its settings", who, err)
		}
	}
	if err := within(t, "the request with the stored settings", 3*time.Second, newer); err != nil {
		t.Errorf("the request with the stored settings: %v, want the file", err)
	}
	w.wantGets(t, 1, "the one fetch with the stored settings")
}

// losingAdapter is a format whose fill hook reads a stored document that has no readable copy, once held is closed.
type losingAdapter struct {
	refusingAdapter
	held <-chan struct{}
}

func (losingAdapter) InspectsFill(string) bool { return true }

func (a losingAdapter) InspectFill(ctx context.Context, _ string, _ *items.Spooled) (any, error) {
	<-a.held
	return nil, items.Missing(ctx, errors.New("the object is gone"))
}

// tracedAs is a request's context with the request ID id, 32 hex digits.
func tracedAs(t *testing.T, id string) context.Context {
	t.Helper()
	tid, err := trace.TraceIDFromHex(id)
	if err != nil {
		t.Fatal(err)
	}
	return trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: trace.SpanID{1}}))
}

// R-STOR-012: the sentence of a file that cannot be read ends with the request ID of the answer it stands in, also for a request that
// waited for the fetch that met it.
func TestR_STOR_012_WhoWaitedForAFetchReadsItsOwnRequestID(t *testing.T) {
	w := newRefusedWorld(t)
	held := make(chan struct{})
	rq := w.artifact("pkg/a.tgz")
	rq.Adapter = losingAdapter{held: held}
	first, second := strings.Repeat("a", 32), strings.Repeat("b", 32)
	leader := w.asks(tracedAs(t, first), rq)
	w.joinedBy(t, "pkg/a.tgz", 0)
	waiter := w.asks(tracedAs(t, second), rq)
	w.joinedBy(t, "pkg/a.tgz", 1)
	close(held)
	for id, c := range map[string]<-chan error{first: leader, second: waiter} {
		err := within(t, "the request "+id, 3*time.Second, c)
		if e, ok := errs.As(err); !ok || !errs.ContentLost(e) || !strings.HasSuffix(e.Detail, " (request ID "+id+").") {
			t.Errorf("the request %s: %v, want its own ID at the end", id, err)
		}
	}
	w.wantGets(t, 1, "the shared fetch")
}

// R-REPO-026: a request that waited for one fetch after the other, each of which its own request's budget refused, fetches for itself after
// the third, whoever leads the next. A flight ended here is one such refusal, the next one stands when the request looks.
func TestR_REPO_026_ThreeRefusedFetchesAreTheMostARequestWaitsFor(t *testing.T) {
	w := newRefusedWorld(t)
	w.body = []byte("{}")
	w.e.o.Items = liveItems{w.items}
	key := w.rem.flightKey("pkg/a.tgz", "").String()
	lead := func() *flight {
		w.e.fmu.Lock()
		delete(w.e.flights, key)
		w.e.fmu.Unlock()
		fl, _ := w.e.joinOrLead(key, Request{})
		return fl
	}
	fl := lead()
	waiter := w.asks(context.Background(), w.artifact("pkg/a.tgz"))
	for range maxRounds {
		w.joinedBy(t, "pkg/a.tgz", 1)
		next := lead()
		fl.res = flightResult{own: errors.New("the budget of its own request")}
		w.e.endFlight(key, fl)
		fl = next
	}
	if err := within(t, "the request that waited", 3*time.Second, waiter); err != nil {
		t.Errorf("the request that waited: %v, want the file", err)
	}
	if n := fl.joined.Load(); n != 0 {
		t.Errorf("%d requests joined a fourth fetch", n)
	}
	w.wantGets(t, 1, "its own fetch")
}
