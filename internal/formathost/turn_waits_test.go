package formathost

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/mirror"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// turnEngine answers the fills of a run with its waits, one after the other, and then stores the file. It is the engine's tracker too: it
// notes the unit that is held, and each wait with its length.
type turnEngine struct {
	versionEngine
	waits  []error
	held   []proxy.DownloadStart
	shown  []time.Duration
	shows  bool
	during []bool // whether the unit showed a wait while a file was asked for
}

func (e *turnEngine) Fill(ctx context.Context, rq proxy.Request) (proxy.FillOutcome, error) {
	e.during = append(e.during, e.shows)
	if len(e.waits) > 0 {
		err := e.waits[0]
		e.waits = e.waits[1:]
		return proxy.FillOutcome{}, err
	}
	return e.versionEngine.Fill(ctx, rq)
}

func (e *turnEngine) Downloads() proxy.DownloadTracker         { return e }
func (e *turnEngine) Begin(proxy.DownloadStart) proxy.Download { return nil }
func (e *turnEngine) Hold(s proxy.DownloadStart) proxy.DownloadHold {
	e.held = append(e.held, s)
	return noHold{}
}

func (e *turnEngine) Waits(key string, until time.Time) func() {
	if key == e.held[0].Unit {
		e.shown, e.shows = append(e.shown, time.Until(until)), true
	}
	return func() { e.shows = false }
}

// TestR_CUR_011_ARunSaysThatItWaitsForItsTurn: a run of the queue whose request found no turn under the remote's pace, or that a client's
// fetch pre-empted, waits and asks again; its download shows the wait of the pace until it ends, and a run that is stopped meanwhile says
// what it waited for, so that the queue counts no attempt. Unit tier, a clock of its own, milliseconds, bytes.
func TestR_CUR_011_ARunSaysThatItWaitsForItsTurn(t *testing.T) {
	paced := &proxy.BackgroundWait{Reason: proxy.WaitPace, After: 40 * time.Second}
	host := func(t *testing.T, eng *turnEngine) *MirrorHost {
		t.Helper()
		pk, err := packages.NewStore(nopRunner{})
		if err != nil {
			t.Fatal(err)
		}
		eng.stored = 1
		h, err := New(Options{
			Runner: nopRunner{}, Decider: &recordingDecider{}, Items: (*items.Store)(nil), Packages: pk, Engine: eng,
			Repos: &storedRow{repo: storedRepo(t, 1, "https://registry.example.org/")},
			Deps:  Deps{Formats: func(string) (formats.Format, bool) { return testformat.New(), true }},
		})
		if err != nil {
			t.Fatal(err)
		}
		m, err := NewMirrorHost(h, eng)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	t.Run("the waits end and the run goes on", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			eng := &turnEngine{waits: []error{paced, proxy.ErrPreempted, paced}}
			res, err := host(t, eng).RunDownload(t.Context(), downloadRow(), "job-1", DownloadOptions{})
			if err != nil || res.Failed || res.Stored != 2 || res.AwaitedTurn != nil {
				t.Fatalf("%+v, %v", res, err)
			}
			if !slices.Equal(eng.shown, []time.Duration{40 * time.Second, 40 * time.Second}) || slices.Contains(eng.during, true) || eng.shows {
				t.Errorf("waits shown %v, while asking %v, at the end %v", eng.shown, eng.during, eng.shows)
			}
			if h := eng.held[0]; h.Unit != "q|row|job-1" || h.RepoID != 7 || h.Name != "acme" || h.Version != "1.0.0" || h.Cause.Origin != proxy.DownloadOriginQueue || h.Cause.QueueRow != "row" {
				t.Errorf("the download held: %+v", h)
			}
		})
	})

	for _, c := range []struct {
		name string
		wait error
		code string
	}{
		{"the pace", paced, errs.CodeUpstreamPaced},
		{"a client's fetch", proxy.ErrPreempted, remotecuration.CodePreempted},
		{"a circuit that is open", &proxy.BackgroundWait{Reason: proxy.WaitCircuitOpen, After: time.Minute}, ""},
	} {
		t.Run("the run is stopped while it waits for "+c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				res, err := host(t, &turnEngine{waits: []error{c.wait}}).RunDownload(ctx, downloadRow(), "job-1", DownloadOptions{})
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("%+v, %v", res, err)
				}
				f := res.AwaitedTurn
				switch {
				case c.code == "":
					if f != nil {
						t.Errorf("no turn was awaited: %+v", f)
					}
				case f == nil || f.Code != c.code || !f.AwaitsTurn() || f.Attempt != 1 || f.Job != "job-1" || f.At.IsZero() || f.Detail == "":
					t.Errorf("the turn awaited: %+v", f)
				}
			})
		})
	}
}

// TestR_CUR_011_ARunAwaitsATurnOnlyWhileOneOfItsWaitsIsOpen: a wait that ends with its request's context, not the run's, is over, and of
// two waits at once the one that is still open stays what the run waits for. Unit tier, no data.
func TestR_CUR_011_ARunAwaitsATurnOnlyWhileOneOfItsWaitsIsOpen(t *testing.T) {
	paced := &mirror.WaitError{Reason: mirror.WaitPace, After: time.Minute}
	run, stop := context.WithCancel(t.Context())
	turns := &turnWaits{run: run}
	code := func() string {
		if f := turns.now(1, time.Time{}, "job-1"); f != nil {
			return f.Code
		}
		return ""
	}

	request, cancel := context.WithCancel(run)
	ended := turns.begin(request, paced, time.Time{})
	cancel()
	ended()
	if got := code(); got != "" {
		t.Errorf("after a request that was given up: %q", got)
	}

	first, second := turns.begin(run, paced, time.Time{}), turns.begin(run, mirror.ErrPreempted, time.Time{})
	second()
	if got := code(); got != errs.CodeUpstreamPaced {
		t.Errorf("with one of two waits open: %q", got)
	}
	stop()
	first()
	if got := code(); got != errs.CodeUpstreamPaced {
		t.Errorf("after the run was stopped in the wait: %q", got)
	}
}
