package proxy

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
)

// The pace of a remote (R-REPO-3270) at the unit tier: a loopback upstream that counts its GETs, a clock the test moves, a wait that moves
// it; bytes, some milliseconds a case. The arithmetic of the turns is tested in internal/cluster/kv.

// pacedWorld is a [refusedWorld] whose remote has a pace; a wait for a turn moves the clock and is kept.
type pacedWorld struct {
	*refusedWorld
	waits []time.Duration
	files int
}

func newPacedWorld(t *testing.T, perMinute int) *pacedWorld {
	t.Helper()
	w := &pacedWorld{refusedWorld: newRefusedWorld(t)}
	w.body = []byte("{}")
	w.rem.Settings.Limits.MaxUpstreamRequestsPerMinute = &perMinute
	w.e.pause = func(_ context.Context, d time.Duration) error {
		w.waits = append(w.waits, d)
		w.now = w.now.Add(d)
		return nil
	}
	return w
}

// file is a client's request for a file nothing holds.
func (w *pacedWorld) file() Request {
	w.files++
	return w.artifact("pkg/f-" + strconv.Itoa(w.files) + ".tgz")
}

func (w *pacedWorld) outcomes(outcome string) float64 {
	var m dto.Metric
	_ = w.e.m.paced.WithLabelValues("it/r", outcome).Write(&m)
	return m.GetCounter().GetValue()
}

// fetch is a client's fetch of rq, its flight without the answer's serving.
func (w *pacedWorld) fetch(ctx context.Context, rq Request) error {
	res, _ := w.e.collapse(ctx, rq, &reqState{role: roleLeader, get: true})
	return res.err
}

func (w *pacedWorld) wantServed(t *testing.T, what string) {
	t.Helper()
	if err := w.fetch(context.Background(), w.file()); err != nil {
		t.Fatalf("%s: %v, want it fetched", what, err)
	}
}

func TestR_REPO_3270_AClientWaitsForItsTurnOrIsToldWhenItComes(t *testing.T) {
	w := newPacedWorld(t, 7) // three at once, then one every 15 s
	var figures limits.Figures
	figures[limits.UpstreamRequestsPerHour] = 5
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p", Key: "one", Name: "one", Figures: figures}},
		Rules:    []limits.Rule{{ID: "r", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryAnonymous, Profile: "one"}},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	le := limits.NewEngine(limits.Options{
		Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", Share: func() int { return 1 },
	})
	caller := limits.Caller{Kind: limits.CallerAnonymous, Anonymous: true, Client: netip.MustParseAddr("198.51.100.30")}
	ask := func() *errs.Error {
		c := le.Begin(caller, qname.Repo{})
		defer le.Finish(c)
		ee, _ := errs.As(w.fetch(limits.WithCharge(context.Background(), c), w.file()))
		return ee
	}
	for i := range 3 {
		if err := ask(); err != nil {
			t.Fatalf("request %d of a rested host: %v", i+1, err)
		}
	}
	for range 4 { // more than the hour of the caller has left
		err := ask()
		if err == nil || err.Code != errs.CodeUpstreamPaced || err.Kind != errs.Unavailable || err.RetryAfter != 15*time.Second {
			t.Fatalf("the request without a turn: %+v, want 503 %s after 15 s", err, errs.CodeUpstreamPaced)
		}
	}
	if err, _ := w.ask(t, http.MethodGet, w.file()); err == nil || err.Code != errs.CodeUpstreamPaced {
		t.Fatalf("a client's GET without a turn: %v, want %s", err, errs.CodeUpstreamPaced)
	}
	w.wantGets(t, 3, "the refusals")
	if len(w.rec.got) != 0 || w.outcomes(paceAdmitted) != 3 || w.outcomes(paceRefused) != 5 {
		t.Errorf("%d failed downloads, %v admitted, %v refused; want 0, 3, 5", len(w.rec.got), w.outcomes(paceAdmitted), w.outcomes(paceRefused))
	}
	if st, _ := w.e.state.Get(w.rem.id); st != nil && (st.hasOpen || st.failures != 0) {
		t.Errorf("the refusals moved the circuit: %+v", st)
	}
	w.now = w.now.Add(6 * time.Second)
	if err := ask(); err != nil { // the turn comes 9 s later, within proxy.queue_timeout_seconds; the caller's hour still has it
		t.Fatalf("a request whose turn comes within the queue's time: %v", err)
	}
	if len(w.waits) != 1 || w.waits[0] != 9*time.Second || w.outcomes(paceWaited) != 1 {
		t.Errorf("it waited %v, want once 9 s", w.waits)
	}
}

func TestR_REPO_3270_ABackgroundRequestSendsNothingInAClientsPlace(t *testing.T) {
	w := newPacedWorld(t, 7)
	background := w.file()
	background.Priority, background.Ceiling = PriorityBackground, 1
	for range 2 {
		w.wantServed(t, "a client's request")
	}
	wants := func(what string, err error) {
		t.Helper()
		var wait *BackgroundWait
		if !errors.As(err, &wait) || wait.Reason != WaitPace || wait.After != 15*time.Second {
			t.Errorf("%s: %v, want a wait of 15 s for the pace", what, err)
		}
	}
	_, err := w.e.Fill(context.Background(), background)
	wants("a pass's file", err)
	target, _ := url.Parse(w.rem.Settings.URL + "index.json")
	_, err = w.e.Get(context.Background(), Get{Remote: w.rem, URL: target})
	wants("a discovery request", err)
	w.wantGets(t, 2, "the background requests")
	if len(w.waits) != 0 || w.outcomes(paceDeferred) != 2 {
		t.Errorf("waits %v, %v deferred; want none, 2", w.waits, w.outcomes(paceDeferred))
	}
	w.wantServed(t, "the turn they left")
}

// Every way to the upstream takes a turn of the host: what a client fetches, a pass's file, a discovery request, a pass-through query and
// a format's own request,
// of two remotes of the host with a value each.
func TestR_REPO_3270_NoMinuteOfTheUpstreamHoldsMoreThanTheValue(t *testing.T) {
	const value = 9
	w := newPacedWorld(t, value)
	other := w.rem
	other.id, other.Repo.ID, other.Repo.Name = 8, "8", qname.Repo{Project: "it", Key: "s"}
	less := 4
	other.Settings.Limits.MaxUpstreamRequestsPerMinute = &less
	w.e.state.Set(other.id, &repoState{gone: map[string]goneMark{}})
	base, _ := url.Parse(w.rem.Settings.URL)

	rnd := rand.New(rand.NewPCG(7, 7)) //nolint:gosec // G404: a repeatable order of requests
	var starts []time.Time
	for i := range 400 {
		w.now = w.now.Add(time.Duration(rnd.Int64N(int64(8 * time.Second))).Truncate(time.Microsecond))
		if rnd.IntN(20) == 0 {
			w.now = w.now.Add(time.Minute)
		}
		rq, before := w.file(), w.gets.Load()
		rq.Remote = []Remote{w.rem, other}[rnd.IntN(2)]
		var err error
		switch rnd.IntN(5) {
		case 0:
			err = w.fetch(context.Background(), rq)
		case 1:
			rq.Priority, rq.Ceiling = PriorityBackground, 1
			if _, err = w.e.Fill(context.Background(), rq); errs.KindOf(err) == errs.NotFound {
				err = nil // fetched: the test's store keeps nothing to find again
			}
		case 2:
			_, err = w.e.Get(context.Background(), Get{Remote: rq.Remote, URL: base.JoinPath("d", strconv.Itoa(i))})
		case 3:
			req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, base.JoinPath("q", strconv.Itoa(i)).String(), nil)
			cl, cerr := w.e.o.Clients.For(context.Background(), rq.Remote.Repo, rq.Remote.Settings)
			if cerr != nil {
				t.Fatal(cerr)
			}
			_, err = w.e.queryFetch(context.Background(), QueryRequest{Remote: rq.Remote, Path: "q"}, cl, req, 0, nil)
		case 4:
			req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, base.JoinPath("x", strconv.Itoa(i)).String(), nil)
			resp, xerr := w.e.Exchange(context.Background(), rq.Remote, req, CallerFacts{})
			if err = xerr; err == nil {
				_ = resp.Body.Close()
			}
		}
		sent := w.gets.Load() - before
		if (err == nil) != (sent == 1) || sent > 1 {
			t.Fatalf("request %d: %d sent, %v", i, sent, err)
		}
		var wait *BackgroundWait
		if err != nil && !isPaced(err) && (!errors.As(err, &wait) || wait.Reason != WaitPace) {
			t.Fatalf("request %d: %v, want only the pace to hold one back", i, err)
		}
		if sent == 1 {
			starts = append(starts, w.now)
		}
	}
	if len(starts) < 100 {
		t.Fatalf("%d of 400 requests sent, too few to judge", len(starts))
	}
	for i := value; i < len(starts); i++ {
		if d := starts[i].Sub(starts[i-value]); d < time.Minute {
			t.Fatalf("%d requests started within %s, want at most %d a minute", value+1, d, value)
		}
	}
}

func TestR_REPO_3270_AClientThatAsksOneAfterTheOtherIsNeverRefused(t *testing.T) {
	w := newPacedWorld(t, 12)
	for range 60 {
		w.wantServed(t, "one request after the other")
	}
	if len(w.waits) != 56 || w.waits[0] != 7500*time.Millisecond {
		t.Errorf("%d waits, the first %v; want 56 of 7.5 s after four at once", len(w.waits), w.waits[:min(1, len(w.waits))])
	}
}

func TestR_REPO_3270_TheUpstreamsHostAloneIsPaced(t *testing.T) {
	w := newPacedWorld(t, 1)
	w.wantServed(t, "the one request of the minute")
	cl, err := w.e.o.Clients.For(context.Background(), w.rem.Repo, w.rem.Settings)
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, _ := url.Parse("https://files.example.com/a")
	if _, err := w.e.turn(context.Background(), w.rem, cl, elsewhere, turnAsk{}); err != nil {
		t.Errorf("a request to another host: %v, want it to take no turn", err)
	}
	free := w.rem
	free.Settings.Limits.MaxUpstreamRequestsPerMinute = nil
	own, _ := url.Parse(w.rem.Settings.URL)
	if _, err := w.e.turn(context.Background(), free, cl, own, turnAsk{}); err != nil {
		t.Errorf("a remote without a pace: %v, want it to take no turn", err)
	}
	for _, c := range [][2]string{
		{"https://Example.com/a", "example.com:443"}, {"http://example.com", "example.com:80"}, {"https://example.com:8443/", "example.com:8443"},
	} {
		u, _ := url.Parse(c[0])
		if got := hostPort(u); got != c[1] {
			t.Errorf("hostPort(%s) = %s, want %s", c[0], got, c[1])
		}
	}
}

// A circuit that opened while the request waited ends it as one that was open before: the upstream is not asked.
func TestR_REPO_3270_ACircuitThatOpensDuringTheWaitEndsTheRequest(t *testing.T) {
	w := newPacedWorld(t, 12)
	for range 4 {
		w.wantServed(t, "one of the four at once")
	}
	w.e.pause = func(_ context.Context, d time.Duration) error {
		w.now = w.now.Add(d)
		w.e.state.Set(w.rem.id, &repoState{gone: map[string]goneMark{}, hasOpen: true, openUntil: w.now.Add(time.Hour)})
		return nil
	}
	if err, _ := errs.As(w.fetch(context.Background(), w.file())); err == nil || err.Code != errs.CodeUpstreamAssumedOffline {
		t.Errorf("%v, want %s", err, errs.CodeUpstreamAssumedOffline)
	}
	w.wantGets(t, 4, "a circuit opened during the wait")
	if len(w.rec.got) != 0 {
		t.Errorf("%d failed downloads recorded of a request that was not sent", len(w.rec.got))
	}
}

// The download a request belongs to says until when it waits for its turn, for as long as it waits (R-OPS-049).
func TestR_REPO_3270_TheDownloadOfAWaitingRequestSaysUntilWhen(t *testing.T) {
	w := newPacedWorld(t, 12)
	tr := &recordingTracker{}
	w.e.o.Downloads = tr
	for range 4 {
		w.wantServed(t, "one of the four at once")
	}
	if len(tr.waited) != 0 {
		t.Fatalf("a request that did not wait says it waits: %v", tr.waited)
	}
	rq := w.file()
	rq.Package, rq.Version, rq.Unit, rq.Caller = "pkg", "1.0.0", UnitVersion, CallerFacts{Principal: "p-1"}
	rq.Cause = nil
	key := "c|" + strconv.FormatInt(w.rem.id, 10) + "|pkg|1.0.0|p-1"
	until := w.now.Add(7500 * time.Millisecond)
	wait := w.e.pause
	w.e.pause = func(ctx context.Context, d time.Duration) error {
		if got := tr.waiting[key]; !got.Equal(until) {
			t.Errorf("while the request waits its download says %v, want %v", got, until)
		}
		return wait(ctx, d)
	}
	if err := w.fetch(context.Background(), rq); err != nil {
		t.Fatal(err)
	}
	if len(w.waits) != 1 || len(tr.waited) != 1 || len(tr.waiting) != 0 {
		t.Errorf("%d waits, told %v, still told %v", len(w.waits), tr.waited, tr.waiting)
	}
}
