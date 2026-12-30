package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// heldLookup is a lookup of Bastion tokens that answers only once it is let go.
type heldLookup struct {
	asked chan string
	let   chan struct{}
}

func (l heldLookup) Identify(ctx context.Context, raw string, _ bastionmain.AuthRequest) (bastionmain.BastionToken, error) {
	l.asked <- raw
	select {
	case <-l.let:
	case <-ctx.Done():
	}
	return bastionmain.BastionToken{}, bastionmain.ErrTokenInvalid
}

// noSigns is a store of signs that keeps none.
type noSigns struct{}

func (noSigns) Raise(context.Context, bastionmain.Cases) error { return nil }
func (noSigns) CloseQuiet(context.Context) error               { return nil }

// TestR_BAS_9350_ABastionTokenOnAnOrdinaryRouteIsAnsweredBeforeItsLookup: while the lookup of the first token hangs, two more are answered
// byte for byte the same. What a Bastion with a wrong address or route sends, and the credential of a check, reach no lookup.
func TestR_BAS_9350_ABastionTokenOnAnOrdinaryRouteIsAnsweredBeforeItsLookup(t *testing.T) {
	look := heldLookup{asked: make(chan string, 8), let: make(chan struct{})}
	a := &App{cfg: &config.Config{}, parts: &wiring{}}
	a.bastionWatcherOnce.Do(func() {
		a.bastionWatcher = bastionmain.NewWatch(bastionmain.WatchOptions{Signs: noSigns{}, Tokens: look})
	})
	if err := a.bastionWatcher.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.bastionWatcher.Stop(context.Background()) })
	stage := auth.New(auth.Options{Tokens: emptyTokens{}, BasicEnabled: true, BastionToken: a.bastionTokenPresented})
	present := func(pattern, path string, rec *bastionmain.Recognition) (tok, answer string) {
		t.Helper()
		tok, err := token.Generate(token.TypeBST)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Pattern = pattern
		r.Header.Set("Authorization", "Bearer "+tok)
		if rec != nil {
			r = r.WithContext(bastionmain.WithRecognition(r.Context(), *rec))
		}
		_, err = stage.Authenticate(r, auth.EndpointRules{Name: "default", Anonymous: true})
		w := httptest.NewRecorder()
		errs.Write(w, r, err, "req-1", nil)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("answered %d %s", w.Code, w.Body)
		}
		return tok, w.Header().Get("WWW-Authenticate") + w.Body.String()
	}
	next := func() string {
		t.Helper()
		select {
		case tok := <-look.asked:
			return tok
		case <-time.After(5 * time.Second):
			t.Fatal("the token was not looked up")
			return ""
		}
	}

	const pattern, path = "/api/npm/", "/api/npm/web/npm-all/lodash"
	first, answer := present(pattern, path, nil)
	if next() != first {
		t.Fatal("another token was looked up")
	}
	second, again := present(pattern, path, nil)
	forward, third := present(pattern, path, &bastionmain.Recognition{Bastion: "partners", BastionID: "b"})
	if again != answer || third != answer {
		t.Fatalf("answered %q, %q and %q", answer, again, third)
	}
	for name, c := range map[string]struct {
		pattern, path string
		rec           *bastionmain.Recognition
	}{
		"a call of the interface at an endpoint without it": {"GET /api/v1/{rest...}", "/api/v1/bastion/handshake", nil},
		"the same in another spelling":                      {"/api/", "/api%2Fv1/bastion/handshake", nil},
		"a path no route claims":                            {httpserver.CatchAllPattern, "/quader/api/npm/x", nil},
		"the credential of a check":                         {"POST /api/v1/bastion/check", "/api/bastion-check", &bastionmain.Recognition{Route: true}},
	} {
		if _, got := present(c.pattern, c.path, c.rec); got == "" {
			t.Errorf("%s: no answer", name)
		}
	}
	close(look.let)
	if a, b := next(), next(); a != second || b != forward {
		t.Fatal("the lookups are not those of the ordinary routes, in their order")
	}
	select {
	case <-look.asked:
		t.Fatal("a token that a healthy Bastion can bring to an ordinary route was looked up")
	case <-time.After(20 * time.Millisecond):
	}
}

// missesLookup counts every token as a miss, as the token service does, and says when it did.
type missesLookup chan struct{}

func (l missesLookup) Identify(ctx context.Context, _ string, req bastionmain.AuthRequest) (bastionmain.BastionToken, error) {
	if req.Throttle != nil {
		req.Throttle.Count(ctx)
	}
	l <- struct{}{}
	return bastionmain.BastionToken{}, bastionmain.ErrTokenInvalid
}

// TestR_BAS_9350_AMissOnAnOrdinaryRouteHoldsBackNoBastion: made-up Bastion tokens at an ordinary route, sent directly or in a forward that
// names a client, leave the interface's budget of that address as it was and use up one of their own.
func TestR_BAS_9350_AMissOnAnOrdinaryRouteHoldsBackNoBastion(t *testing.T) {
	a := &App{cfg: &config.Config{}, parts: &wiring{}}
	lim := auth.NewLocalLimiter(2, time.Minute, nil, nil)
	a.parts.put(reflect.ValueOf(limitsArea{failures: lim}))
	looked := make(missesLookup, 8)
	a.bastionWatcherOnce.Do(func() {
		a.bastionWatcher = bastionmain.NewWatch(bastionmain.WatchOptions{Signs: noSigns{}, Tokens: looked})
	})
	if err := a.bastionWatcher.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.bastionWatcher.Stop(context.Background()) })
	for name, c := range map[string]struct {
		addr string
		rec  *bastionmain.Recognition
	}{
		"directly":     {"192.0.2.9", nil},
		"in a forward": {"198.51.100.20", &bastionmain.Recognition{Bastion: "partners", BastionID: "b", FromEgress: true}},
	} {
		addr := netip.MustParseAddr(c.addr)
		ctx := httpserver.WithClient(context.Background(), addr)
		if c.rec != nil {
			ctx = bastionmain.WithRecognition(ctx, *c.rec)
		}
		r := httptest.NewRequest(http.MethodGet, "/api/npm/web/npm-all/lodash", nil).WithContext(ctx)
		r.Pattern = "/api/npm/"
		for range 3 {
			a.bastionTokenPresented(r, "made up")
			select {
			case <-looked:
			case <-time.After(5 * time.Second):
				t.Fatal("the token was not looked up")
			}
		}
		if auth.NewAddressThrottle(lim, addr, nil, bastionmain.ThrottleScope).Exceeded(ctx) {
			t.Errorf("%s: the misses hold back the Bastion's calls from %s", name, addr)
		}
		if !auth.NewAddressThrottle(lim, addr, nil, bastionmain.ElsewhereScope).Exceeded(ctx) {
			t.Errorf("%s: the misses are not bounded", name)
		}
	}
}
