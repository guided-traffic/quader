package kv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/test/perfgate"
)

const (
	testKS      = "0123456789ab" // the first 12 digits of testKeyspace
	fixtureTTL  = 600 * time.Millisecond
	fixturePoll = 100 * time.Millisecond
)

type flightFixture struct {
	srv  *memServer
	v    *Valkey
	reg  *prometheus.Registry
	lock FlightLock
	clk  *manualClock // nil: the wall clock
}

// fixtureCommandTimeout is the command timeout of the fixture's client: what one call to the server may take.
const fixtureCommandTimeout = time.Second

// waitGuard ends a case whose Wait, extension or look never comes. It is no bound of R-ARCH-033: a case that claims a
// time states it in the fixture's manualClock, so a slow runner only makes the case take longer (run 47511729847).
const waitGuard = 30 * time.Second

// newFlightFixture runs the lock's poll and extension and the server's expiry on a manualClock, fx.clk: nothing
// polls, extends or expires until the case advances it, however long the runner takes meanwhile.
func newFlightFixture(t *testing.T, ttl, poll time.Duration) *flightFixture {
	t.Helper()
	return newFlightFixtureOn(t, ttl, poll, newManualClock())
}

// newWallFlightFixture runs them on the wall clock, for a case that needs them to run by themselves or that measures
// wall time.
func newWallFlightFixture(t *testing.T, ttl, poll time.Duration) *flightFixture {
	t.Helper()
	return newFlightFixtureOn(t, ttl, poll, nil)
}

func newFlightFixtureOn(t *testing.T, ttl, poll time.Duration, clk *manualClock) *flightFixture {
	t.Helper()
	srv := newMemServer(t)
	var clock flightClock = wallClock{}
	if clk != nil {
		srv.useClock(clk)
		clock = clk
	}
	cfg := standaloneCfg(srv.addr())
	cfg.CommandTimeout = fixtureCommandTimeout
	v, _ := newTestValkey(t, cfg)
	eventually(t, "availability", waitGuard, v.Available)
	eventually(t, "the Pub/Sub connection", waitGuard, func() bool { return v.Status().Subscribed })
	reg := prometheus.NewRegistry()
	lock := newFlightLock(v, FlightLockOptions{TTL: ttl, PollInterval: poll, Registerer: reg}, clock)
	return &flightFixture{srv: srv, v: v, reg: reg, lock: lock, clk: clk}
}

func lockKeyName(f FlightKey) string { return "quader:" + testKS + ":lock:fetch:v1:" + f.String() }
func fillChannel(f FlightKey) string { return "quader:" + testKS + ":fill:v1:" + f.String() }

var testFlight = NewFlightKey(7, "", "/left-pad/-/left-pad-1.3.0.tgz", "")

func TestFlightKey(t *testing.T) {
	t.Run("R-REPO-026 the flight key is the SHA-256 of repository id, upstream address, path and variant, as 64 lowercase hex digits", func(t *testing.T) {
		f := NewFlightKey(7, "https://a.example/", "/a/b", "full")
		if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(f.String()) {
			t.Fatalf("flight key = %q", f)
		}
		sum := sha256.Sum256([]byte("7\x00https://a.example/\x00/a/b\x00full"))
		if want := hex.EncodeToString(sum[:]); f.String() != want {
			t.Fatalf("flight key = %s, want sha256(7 0x00 https://a.example/ 0x00 /a/b 0x00 full) = %s", f, want)
		}
		if NewFlightKey(7, "https://a.example/", "/a/b", "full") != f {
			t.Fatal("not deterministic")
		}
	})
	t.Run("R-REPO-026 every part of the key matters and the separators keep parts apart", func(t *testing.T) {
		seen := map[FlightKey]string{}
		for name, f := range map[string]FlightKey{
			"base":         NewFlightKey(1, "", "/p", "v"),
			"other repo":   NewFlightKey(2, "", "/p", "v"),
			"an address":   NewFlightKey(1, "https://a.example/", "/p", "v"),
			"other addr":   NewFlightKey(1, "https://b.example/", "/p", "v"),
			"addr + path":  NewFlightKey(1, "https://a.example//p", "", "v"),
			"other path":   NewFlightKey(1, "", "/q", "v"),
			"other var":    NewFlightKey(1, "", "/p", "w"),
			"no variant":   NewFlightKey(1, "", "/p", ""),
			"moved":        NewFlightKey(1, "", "/", "pv"),
			"repo 12":      NewFlightKey(12, "", "/p", "v"),
			"repo 1 + '2'": NewFlightKey(1, "", "2/p", "v"),
		} {
			if prev, dup := seen[f]; dup {
				t.Errorf("%s and %s share the flight key", name, prev)
			}
			seen[f] = name
		}
	})
	t.Run("R-ARCH-033 the zero flight key is refused", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		if _, _, err := fx.lock.Acquire(t.Context(), FlightKey{}); err == nil || errors.Is(err, ErrUnavailable) {
			t.Fatalf("Acquire(zero) = %v", err)
		}
		if _, err := fx.lock.Wait(t.Context(), FlightKey{}); err == nil || errors.Is(err, ErrUnavailable) {
			t.Fatalf("Wait(zero) = %v", err)
		}
	})
}

func TestFlightLockAcquire(t *testing.T) {
	t.Run("R-ARCH-033 Acquire is SET key token NX PX ttl on the lock key with the full hash", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, ok, err := fx.lock.Acquire(t.Context(), testFlight)
		if err != nil || !ok {
			t.Fatalf("Acquire = %v, %v", ok, err)
		}
		defer func() { _ = h.Release(t.Context(), OutcomeFailed, "") }()
		token, found := fx.srv.value(lockKeyName(testFlight))
		if !found {
			t.Fatalf("no key %s", lockKeyName(testFlight))
		}
		if !regexp.MustCompile(`^test-pod\.[A-Za-z0-9_-]{22}$`).MatchString(token) {
			t.Fatalf("token = %q, want <instance uid>.<16 random bytes, base64url>", token)
		}
		var set []string
		for _, c := range fx.srv.commands("SET") {
			if c[1] == lockKeyName(testFlight) {
				set = c
				break
			}
		}
		if len(set) != 6 || set[3] != "NX" || !strings.EqualFold(set[4], "PX") || set[5] != "600" {
			t.Fatalf("SET = %v, want SET key token NX PX 600", set)
		}
	})
	t.Run("R-ARCH-033 a second Acquire of a held flight is refused and does not disturb the holder", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, ok, _ := fx.lock.Acquire(t.Context(), testFlight)
		if !ok {
			t.Fatal("first Acquire refused")
		}
		defer func() { _ = h.Release(t.Context(), OutcomeFailed, "") }()
		before, _ := fx.srv.value(lockKeyName(testFlight))
		h2, ok, err := fx.lock.Acquire(t.Context(), testFlight)
		if err != nil || ok || h2 != nil {
			t.Fatalf("second Acquire = %v, %v, %v", h2, ok, err)
		}
		if after, _ := fx.srv.value(lockKeyName(testFlight)); after != before {
			t.Fatalf("the holder's token changed from %q to %q", before, after)
		}
	})
	t.Run("R-REPO-078 a background hold names its holder in the token, a waiter reads it, and the hold extends and releases as any", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		if m, err := fx.lock.Marks(t.Context(), testFlight); err != nil || m != (Marks{}) {
			t.Fatalf("the marks of a free flight = %+v, %v", m, err)
		}
		h, ok, err := fx.lock.Acquire(t.Context(), testFlight)
		if err != nil || !ok {
			t.Fatalf("Acquire = %v, %v", ok, err)
		}
		if m, err := fx.lock.Marks(t.Context(), testFlight); err != nil || m != (Marks{}) {
			t.Fatalf("the marks of a client's hold = %+v, %v", m, err)
		}
		_ = h.Release(t.Context(), OutcomeStored, "")
		h, ok, err = fx.lock.AcquireBackground(t.Context(), testFlight)
		if err != nil || !ok {
			t.Fatalf("AcquireBackground = %v, %v", ok, err)
		}
		token, _ := fx.srv.value(lockKeyName(testFlight))
		if !regexp.MustCompile(`^test-pod\.[A-Za-z0-9_-]{22}\.bg$`).MatchString(token) {
			t.Fatalf("token = %q, want <instance uid>.<16 random bytes, base64url>.bg", token)
		}
		if m, err := fx.lock.Marks(t.Context(), testFlight); err != nil || m != (Marks{Background: true}) {
			t.Fatalf("the marks of a background hold = %+v, %v", m, err)
		}
		if _, ok, _ := fx.lock.Acquire(t.Context(), testFlight); ok {
			t.Fatal("a client acquired a flight a background fetch holds")
		}
		if err := h.Release(t.Context(), OutcomeFailed, ""); err != nil {
			t.Fatal(err)
		}
		if _, found := fx.srv.value(lockKeyName(testFlight)); found {
			t.Fatal("the release left the background hold's key")
		}
	})
	t.Run("R-ARCH-033 the token differs for every acquisition", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		tokens := map[string]bool{}
		for range 3 {
			h, ok, _ := fx.lock.Acquire(t.Context(), testFlight)
			if !ok {
				t.Fatal("Acquire refused")
			}
			tok, _ := fx.srv.value(lockKeyName(testFlight))
			if tokens[tok] {
				t.Fatalf("token %q used twice", tok)
			}
			tokens[tok] = true
			if err := h.Release(t.Context(), OutcomeStored, ""); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("R-ARCH-033 the hold extends the lock every third of the TTL while the fetch runs", func(t *testing.T) {
		// The extension's ticker and the key's expiry run on one manual clock: a runner that stalls the hold's goroutine
		// cannot let the key expire between two extensions, and every third of the TTL is one extension.
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		clk := fx.clk
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		token, _ := fx.srv.value(lockKeyName(testFlight))
		eventually(t, "the extension's ticker", waitGuard, func() bool { return clk.armed() == 1 })
		extensions := func() (n int) {
			for _, c := range fx.srv.commands("SET") {
				if len(c) == 7 && c[1] == lockKeyName(testFlight) && c[2] == token && strings.EqualFold(c[3], "IFEQ") && c[4] == token && strings.EqualFold(c[5], "PX") && c[6] == "600" {
					n++
				}
			}
			return n
		}
		for i := 1; i <= 6; i++ { // two lifetimes of the key, in thirds
			clk.Advance(fixtureTTL / 3)
			eventually(t, "extension SET key token IFEQ token PX 600 at "+(time.Duration(i)*fixtureTTL/3).String(), waitGuard,
				func() bool { return extensions() == i })
		}
		if got, found := fx.srv.value(lockKeyName(testFlight)); !found || got != token {
			t.Fatalf("lock after two TTLs = %q, %v: the hold did not extend it", got, found)
		}
		if h.Lost() {
			t.Fatal("Lost() although nothing took the lock")
		}
		_ = h.Release(t.Context(), OutcomeStored, "")
	})
}

func TestFlightLockLost(t *testing.T) {
	t.Run("R-ARCH-033 an extension that finds the key gone counts the loss and stops, and Release never deletes the next holder's key", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		clk := fx.clk
		a, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		fx.srv.lose(lockKeyName(testFlight)) // a failover that lost the write
		b, ok, err := fx.lock.Acquire(t.Context(), testFlight)
		if err != nil || !ok {
			t.Fatalf("Acquire after the loss = %v, %v", ok, err)
		}
		bToken, _ := fx.srv.value(lockKeyName(testFlight))
		eventually(t, "the tickers of both holds", waitGuard, func() bool { return clk.armed() == 2 })
		clk.Advance(fixtureTTL / 3) // the first extension of each hold
		eventually(t, "the first hold to notice", waitGuard, a.Lost)
		if got := gaugeValue(t, fx.reg, "quader_flight_lock_lost_total", ""); got != 1 {
			t.Fatalf("quader_flight_lock_lost_total = %v, want 1", got)
		}
		// the first hold finishes its fetch and releases: the second holder keeps its lock
		if err := a.Release(t.Context(), OutcomeStored, ""); err != nil {
			t.Fatal(err)
		}
		if got, found := fx.srv.value(lockKeyName(testFlight)); !found || got != bToken {
			t.Fatalf("key after the first hold's Release = %q, %v, want the second holder's token", got, found)
		}
		if b.Lost() {
			t.Fatal("the second hold is not lost")
		}
		if _, ok, _ := fx.lock.Acquire(t.Context(), testFlight); ok {
			t.Fatal("a third holder acquired: at most two holders of a lost lock")
		}
		_ = b.Release(t.Context(), OutcomeStored, "")
	})
	t.Run("R-ARCH-033 a hold stops extending after the loss", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		clk := fx.clk
		a, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		eventually(t, "the extension's ticker", waitGuard, func() bool { return clk.armed() == 1 })
		fx.srv.lose(lockKeyName(testFlight))
		clk.Advance(fixtureTTL / 3)
		eventually(t, "the loss", waitGuard, a.Lost)
		select {
		case <-a.done:
		case <-time.After(waitGuard):
			t.Fatal("the extension loop runs on after the loss")
		}
		if clk.armed() != 0 {
			t.Fatal("the extension's ticker runs on after the loss")
		}
		setsOfLock := func() (n int) {
			for _, c := range fx.srv.commands("SET") {
				if c[1] == lockKeyName(testFlight) {
					n++
				}
			}
			return n
		}
		n := setsOfLock()
		clk.Advance(fixtureTTL) // three more thirds: no extension
		if got := setsOfLock(); got != n {
			t.Fatalf("%d SET commands on the lock after the loss", got-n)
		}
		_ = a.Release(t.Context(), OutcomeFailed, "")
		if got := gaugeValue(t, fx.reg, "quader_flight_lock_lost_total", ""); got != 1 {
			t.Fatalf("quader_flight_lock_lost_total = %v, want 1 for one lost hold", got)
		}
	})
}

// A holder a client waits for shortens its lock's expiry (R-REPO-078 rule 1, Q-REPO-732): while it lives it renews the lock every third of
// the new expiry, and a waiter of one that died acquires after that expiry and a poll, not after cluster.flight_lock_ttl. On the
// fixture's manual clock; the holder's death is its extension's end without a release.
func TestR_REPO_078_AShortenedLockFreesItsWaiterSoonAfterTheHoldersDeath(t *testing.T) {
	const ttl, short = 30 * time.Second, 900 * time.Millisecond
	fx := newFlightFixture(t, ttl, fixturePoll)
	expiries := func() (out []string) {
		for _, c := range fx.srv.commands("SET") {
			if c[1] == lockKeyName(testFlight) {
				out = append(out, c[len(c)-1])
			}
		}
		return out
	}
	h, ok, err := fx.lock.AcquireBackground(t.Context(), testFlight)
	if err != nil || !ok {
		t.Fatalf("AcquireBackground = %v, %v", ok, err)
	}
	watched := func(want bool) {
		t.Helper()
		if m, err := fx.lock.Marks(t.Context(), testFlight); err != nil || m != (Marks{Background: true, Watched: want}) {
			t.Fatalf("the marks = %+v, %v, want a background hold, watched: %v", m, err, want)
		}
	}
	h.Shorten(time.Minute) // longer than it is: nothing
	watched(false)
	h.Shorten(short)
	h.Shorten(short / 2) // a second client's: nothing
	eventually(t, "the short expiry", waitGuard, func() bool { return len(expiries()) == 2 })
	fx.clk.Advance(short / 3)
	eventually(t, "the renewal after a third of it", waitGuard, func() bool { return len(expiries()) == 3 })
	if got := expiries(); got[0] != "30000" || got[1] != "900" || got[2] != "900" {
		t.Fatalf("the lock's expiries: %v, want 30000 and then 900 twice", got)
	}
	watched(true)
	looks := fx.srv.count("GET")
	res := startWait(t.Context(), fx.lock, testFlight)
	eventually(t, "the first look at the key", waitGuard, func() bool { return fx.srv.count("GET") == looks+1 })
	h.stop() // the holder dies: no renewal, no release
	<-h.done
	fx.clk.Advance(short + fixturePoll)
	if r := expect(t, res, "after the short expiry"); r.err != nil || r.o != OutcomeGone {
		t.Fatalf("Wait = %+v, want gone", r)
	}
	if h, ok, err := fx.lock.Acquire(t.Context(), testFlight); err != nil || !ok {
		t.Fatalf("the waiter's Acquire = %v, %v", ok, err)
	} else {
		_ = h.Release(t.Context(), OutcomeFailed, "")
	}
}

// The mark is one for every holder, and only a background fetch's names it as one (R-REPO-026, R-REPO-078 rule 1): a waiter follows the
// mark of either and takes over the background's alone. A release gives either token back. On the fixture's manual clock.
func TestR_REPO_026_TheMarkOfAShortenedLockIsReadForEveryHolder(t *testing.T) {
	for _, c := range []struct {
		name       string
		acquire    func(FlightLock) func(context.Context, FlightKey) (*FlightHold, bool, error)
		background bool
	}{
		{"a client's fetch", func(l FlightLock) func(context.Context, FlightKey) (*FlightHold, bool, error) { return l.Acquire }, false},
		{"a background fetch", func(l FlightLock) func(context.Context, FlightKey) (*FlightHold, bool, error) {
			return l.AcquireBackground
		}, true},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			fx := newFlightFixture(t, 30*time.Second, fixturePoll)
			h, ok, err := c.acquire(fx.lock)(t.Context(), testFlight)
			if err != nil || !ok {
				t.Fatalf("the hold = %v, %v", ok, err)
			}
			marked := func() bool {
				t.Helper()
				m, err := fx.lock.Marks(t.Context(), testFlight)
				if err != nil || m.Background != c.background || m.Free {
					t.Fatalf("the marks = %+v, %v, want background: %v", m, err, c.background)
				}
				return m.Watched
			}
			if marked() {
				t.Fatal("a lock nobody shortened is marked")
			}
			h.Shorten(900 * time.Millisecond)
			eventually(t, "the mark", waitGuard, marked)
			if err := h.Release(t.Context(), OutcomeStored, ""); err != nil {
				t.Fatal(err)
			}
			if token, found := fx.srv.value(lockKeyName(testFlight)); found {
				t.Fatalf("the lock %q stayed after its release", token)
			}
		})
	}
}

// A look at a fetch that fires after its flight has given the lock back shortens nothing: no write, and no call that blocks.
func TestR_REPO_026_AReleasedLockIsNotShortened(t *testing.T) {
	fx := newFlightFixture(t, 30*time.Second, fixturePoll)
	h, ok, err := fx.lock.Acquire(t.Context(), testFlight)
	if err != nil || !ok {
		t.Fatalf("Acquire = %v, %v", ok, err)
	}
	if err := h.Release(t.Context(), OutcomeStored, ""); err != nil {
		t.Fatal(err)
	}
	sets, returned := fx.srv.count("SET"), make(chan struct{})
	go func() { defer close(returned); h.Shorten(900 * time.Millisecond) }()
	closedWithin(t, "the return of Shorten", returned)
	fx.clk.Advance(time.Second)
	if token, found := fx.srv.value(lockKeyName(testFlight)); found || fx.srv.count("SET") != sets {
		t.Fatalf("a released lock was written again (%q, %v)", token, found)
	}
}

// A hold whose end crosses the call that shortens and marks its lock gives the lock back under either token (Q-REPO-734): the server
// applied the SET, and its reply comes after the hold gave up on it.
func TestR_REPO_078_AReleaseThatCrossesTheMarkOfAShortenedLockLeavesNoLock(t *testing.T) {
	fx := newFlightFixture(t, 30*time.Second, fixturePoll)
	h, ok, err := fx.lock.AcquireBackground(t.Context(), testFlight)
	if err != nil || !ok {
		t.Fatalf("AcquireBackground = %v, %v", ok, err)
	}
	held := fx.srv.holdReply("SET", lockKeyName(testFlight))
	h.Shorten(900 * time.Millisecond)
	closedWithin(t, "the SET that marks the lock", held.applied)
	h.stop()
	<-h.done
	close(held.release)
	if err := h.Release(t.Context(), OutcomeStored, ""); err != nil {
		t.Fatal(err)
	}
	if token, found := fx.srv.value(lockKeyName(testFlight)); found {
		t.Fatalf("the lock %q stayed after its release", token)
	}
}

// followFixture is a client's hold that is shortened, with the reads of its marks.
type followFixture struct {
	*flightFixture
	h *FlightHold
}

const followShort = 900 * time.Millisecond

func newFollowFixture(t *testing.T) *followFixture {
	t.Helper()
	fx := &followFixture{flightFixture: newFlightFixture(t, 30*time.Second, fixturePoll)}
	h, ok, err := fx.lock.Acquire(t.Context(), testFlight)
	if err != nil || !ok {
		t.Fatalf("Acquire = %v, %v", ok, err)
	}
	fx.h = h
	return fx
}

// free reads the second mark, and checks that the first is there and that the holder reads as a client's.
func (fx *followFixture) free(t *testing.T) bool {
	t.Helper()
	m, err := fx.lock.Marks(t.Context(), testFlight)
	if err != nil || !m.Watched || m.Background {
		t.Fatalf("the marks = %+v, %v, want a client's shortened hold", m, err)
	}
	return m.Free
}

// written is the number of SETs of the lock that Valkey took.
func (fx *flightFixture) written() (n int) {
	for _, c := range fx.srv.commands("SET") {
		if c[1] == lockKeyName(testFlight) {
			n++
		}
	}
	return n
}

// extended lets a third of the short expiry pass and waits for the extension it starts.
func (fx *followFixture) extended(t *testing.T) {
	t.Helper()
	n := fx.written()
	fx.clk.Advance(followShort / 3)
	eventually(t, "the next extension", waitGuard, func() bool { return fx.written() > n })
}

func (fx *followFixture) shorten(t *testing.T) {
	t.Helper()
	n := fx.written()
	fx.h.Shorten(followShort)
	eventually(t, "the short expiry", waitGuard, func() bool { return fx.written() > n })
}

func (fx *followFixture) released(t *testing.T) {
	t.Helper()
	if err := fx.h.Release(t.Context(), OutcomeStored, ""); err != nil {
		t.Fatal(err)
	}
	if token, found := fx.srv.value(lockKeyName(testFlight)); found {
		t.Fatalf("the lock %q stayed after its release", token)
	}
	if fx.h.Lost() {
		t.Fatal("the hold counts as lost")
	}
}

// The second mark of a shortened lock says what the holder said last (R-REPO-026, R-ARCH-033): it is written and taken back with the
// next extension, leaves the other marks and the expiry as they are, and a release gives the lock back whichever value it has. On the
// fixture's manual clock.
func TestR_REPO_026_TheSecondMarkSaysWhatTheHolderSaidLast(t *testing.T) {
	t.Run("R-REPO-026 it is set, taken back and set again, and no expiry changes", func(t *testing.T) {
		fx := newFollowFixture(t)
		fx.shorten(t)
		if fx.free(t) {
			t.Fatal("a holder that said nothing carries the second mark")
		}
		for _, on := range []bool{true, false, true} {
			fx.h.Follow(!on)
			fx.h.Follow(on) // the last word counts
			fx.extended(t)
			if got := fx.free(t); got != on {
				t.Fatalf("the second mark after Follow(%v) = %v", on, got)
			}
		}
		want := "30000" // taken with; every later one is the short one
		for _, c := range fx.srv.commands("SET") {
			if c[1] != lockKeyName(testFlight) {
				continue
			}
			if c[len(c)-1] != want {
				t.Errorf("a SET of the lock has the expiry %s, want %s", c[len(c)-1], want)
			}
			want = "900"
		}
		fx.released(t)
	})
	t.Run("R-REPO-026 a lock that is not shortened carries it with its shortening alone", func(t *testing.T) {
		fx := newFollowFixture(t)
		fx.h.Follow(true)
		n := fx.written()
		eventually(t, "the extension's ticker", waitGuard, func() bool { return fx.clk.armed() == 1 })
		fx.clk.Advance(10 * time.Second)
		eventually(t, "an extension", waitGuard, func() bool { return fx.written() > n })
		if m, err := fx.lock.Marks(t.Context(), testFlight); err != nil || m != (Marks{}) {
			t.Fatalf("the marks of a lock nobody shortened = %+v, %v", m, err)
		}
		fx.shorten(t)
		if !fx.free(t) {
			t.Fatal("the shortened lock does not carry what the holder said before")
		}
		fx.released(t)
	})
	t.Run("R-ARCH-033 a word said while a call is unanswered follows with the next one", func(t *testing.T) {
		fx := newFollowFixture(t)
		fx.shorten(t)
		held := fx.srv.holdReply("SET", lockKeyName(testFlight))
		fx.h.Follow(true)
		fx.clk.Advance(followShort / 3)
		closedWithin(t, "the SET that writes the mark", held.applied)
		fx.h.Follow(false)
		close(held.release)
		fx.extended(t)
		if fx.free(t) {
			t.Fatal("the mark stands after the holder took it back")
		}
		fx.released(t)
	})
	t.Run("R-ARCH-033 a call that failed here and wrote there loses no lock", func(t *testing.T) {
		fx := newFollowFixture(t)
		fx.shorten(t)
		fx.srv.useClock(newManualClock()) // which stands still: this case is not about the expiry
		held := fx.srv.holdReply("SET", lockKeyName(testFlight))
		fx.h.Follow(true)
		fx.clk.Advance(followShort / 3)
		closedWithin(t, "the SET that writes the mark", held.applied)
		time.Sleep(fixtureCommandTimeout + 100*time.Millisecond) // the call ends unanswered
		close(held.release)
		if token, _ := fx.srv.value(lockKeyName(testFlight)); !strings.HasSuffix(token, freeMark) {
			t.Fatalf("the lock's value after the call that failed here = %q", token)
		}
		fx.h.Follow(false)
		eventually(t, "the mark that the holder took back is gone", waitGuard, func() bool {
			fx.clk.Advance(followShort / 3)
			token, _ := fx.srv.value(lockKeyName(testFlight))
			return strings.HasSuffix(token, watchedMark)
		})
		if fx.h.Lost() {
			t.Fatal("the hold counts as lost")
		}
		_ = fx.h.Release(t.Context(), OutcomeStored, "") // the client may be dialling again
	})
	for _, on := range []bool{true, false} {
		t.Run(fmt.Sprintf("R-ARCH-033 a release that crosses Follow(%v) leaves no lock", on), func(t *testing.T) {
			fx := newFollowFixture(t)
			fx.shorten(t)
			if !on {
				fx.h.Follow(true)
				fx.extended(t)
			}
			held := fx.srv.holdReply("SET", lockKeyName(testFlight))
			fx.h.Follow(on)
			fx.clk.Advance(followShort / 3)
			closedWithin(t, "the SET that changes the mark", held.applied)
			fx.h.stop()
			<-fx.h.done
			close(held.release)
			fx.released(t)
		})
	}
	t.Run("R-REPO-078 a background fetch's lock reads as one with both marks", func(t *testing.T) {
		fx := newFlightFixture(t, 30*time.Second, fixturePoll)
		h, ok, err := fx.lock.AcquireBackground(t.Context(), testFlight)
		if err != nil || !ok {
			t.Fatalf("AcquireBackground = %v, %v", ok, err)
		}
		h.Follow(true)
		h.Shorten(followShort)
		eventually(t, "both marks", waitGuard, func() bool {
			m, err := fx.lock.Marks(t.Context(), testFlight)
			return err == nil && m == Marks{Background: true, Watched: true, Free: true}
		})
		if err := h.Release(t.Context(), OutcomeStored, ""); err != nil {
			t.Fatal(err)
		}
	})
}

// closedWithin fails the case when ch is not closed within the guard, which is no bound of the case.
func closedWithin(t *testing.T, what string, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(waitGuard):
		t.Fatalf("%s did not happen within the guard of %s", what, waitGuard)
	}
}

// A caller that leaves while the SET of its Acquire is on its way (Q-REPO-618): a client's request pre-empts the background fetch
// that takes the lock (R-REPO-078 rule 1), or the last client of a flight leaves (R-REPO-026). The in-memory Valkey applies the SET
// and holds its reply; the case ends the caller's context and then lets the reply go. Before Q-REPO-618 Acquire returned the
// context's error at once and the key stayed with no hold to extend or release it, so every request for the flight waited until it
// expired: 30 s with the default TTL, the wait of the Ollama remote's render seed in run 49729497454. The cases run on a manual clock
// that does not move, so no expiry frees the flight here. A few milliseconds, no payload.
func TestR_ARCH_033_ACallerThatLeavesWhileItTakesTheLockLeavesNoLock(t *testing.T) {
	type acquired struct {
		h   *FlightHold
		ok  bool
		err error
	}
	for _, tc := range []struct {
		name    string
		acquire func(FlightLock, context.Context, FlightKey) (*FlightHold, bool, error)
	}{
		{"R-REPO-078 a background fetch pre-empted while it takes the lock gives the key back, and the client acquires at once", FlightLock.AcquireBackground},
		{"R-REPO-026 a flight whose last client left while it takes the lock gives the key back", FlightLock.Acquire},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newFlightFixture(t, fixtureTTL, fixturePoll)
			held := fx.srv.holdReply("SET", lockKeyName(testFlight))
			ctx, leave := context.WithCancel(t.Context())
			got := make(chan acquired, 1)
			go func() {
				h, ok, err := tc.acquire(fx.lock, ctx, testFlight)
				got <- acquired{h, ok, err}
			}()
			closedWithin(t, "the SET taking the key", held.applied)
			leave()
			close(held.release)
			var a acquired
			select {
			case a = <-got:
			case <-time.After(waitGuard):
				t.Fatal("Acquire did not return")
			}
			if a.h != nil || a.ok || !errors.Is(a.err, context.Canceled) {
				t.Fatalf("Acquire = %v, %v, %v, want no hold and the context's error", a.h, a.ok, a.err)
			}
			if token, found := fx.srv.value(lockKeyName(testFlight)); found {
				t.Fatalf("the key %q stayed after its taker left: every request for the flight waits until it expires", token)
			}
			// The give-back is the release of a holder that gave up: DELIFEQ, then the outcome failed, which wakes a waiter that saw
			// the key meanwhile (R-ARCH-033 Release).
			var order []string
			fx.srv.mu.Lock()
			for _, c := range fx.srv.cmds {
				if name := strings.ToUpper(c[0]); name == "DELIFEQ" || name == "PUBLISH" {
					order = append(order, name+" "+c[1]+" "+c[2])
				}
			}
			fx.srv.mu.Unlock()
			if len(order) != 2 || !strings.HasPrefix(order[0], "DELIFEQ "+lockKeyName(testFlight)+" ") || order[1] != "PUBLISH "+fillChannel(testFlight)+" failed" {
				t.Fatalf("commands after the SET = %v, want DELIFEQ of the lock with its token, then PUBLISH failed", order)
			}
			h, ok, err := fx.lock.Acquire(t.Context(), testFlight)
			if err != nil || !ok {
				t.Fatalf("a client's Acquire after the give-back = %v, %v, want the flight at once", ok, err)
			}
			_ = h.Release(t.Context(), OutcomeStored, "")
		})
	}
	t.Run("R-ARCH-033 a caller whose context had ended sends no SET", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		ctx, leave := context.WithCancel(t.Context())
		leave()
		if h, ok, err := fx.lock.AcquireBackground(ctx, testFlight); h != nil || ok || !errors.Is(err, context.Canceled) {
			t.Fatalf("AcquireBackground = %v, %v, %v, want the context's error", h, ok, err)
		}
		if n := fx.srv.keyCommands(lockKeyName(testFlight)); n != 0 {
			t.Fatalf("%d commands named the lock, want none", n)
		}
	})
}

func TestFlightLockRelease(t *testing.T) {
	t.Run("R-ARCH-033 Release deletes the lock if it is ours, then publishes the outcome", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		if err := h.Release(t.Context(), OutcomeStored, ""); err != nil {
			t.Fatal(err)
		}
		if _, found := fx.srv.value(lockKeyName(testFlight)); found {
			t.Fatal("the lock is still there after Release")
		}
		var order []string
		fx.srv.mu.Lock()
		for _, c := range fx.srv.cmds {
			switch strings.ToUpper(c[0]) {
			case "DELIFEQ", "PUBLISH":
				order = append(order, strings.ToUpper(c[0])+" "+c[1])
				if strings.ToUpper(c[0]) == "PUBLISH" && c[2] != "stored" {
					t.Errorf("PUBLISH payload = %q, want stored", c[2])
				}
			}
		}
		fx.srv.mu.Unlock()
		want := []string{"DELIFEQ " + lockKeyName(testFlight), "PUBLISH " + fillChannel(testFlight)}
		if strings.Join(order, "|") != strings.Join(want, "|") {
			t.Fatalf("commands = %v, want %v", order, want)
		}
	})
	t.Run("R-ARCH-033 the outcome carries the leader's traceparent when it is a short printable token", func(t *testing.T) {
		const tp = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
		for tc, want := range map[string]string{
			tp:                              "failed " + tp,
			"":                              "failed",
			"has space":                     "failed",
			"bell\a":                        "failed",
			strings.Repeat("a", 257):        "failed",
			"00-" + strings.Repeat("a", 20): "failed 00-" + strings.Repeat("a", 20),
		} {
			if got := outcomeMessage(OutcomeFailed, tc); got != want {
				t.Errorf("outcomeMessage(%q) = %q, want %q", tc, got, want)
			}
		}
		if len(outcomeMessage(OutcomeStored, strings.Repeat("a", 256))) >= MaxValueSize {
			t.Error("a full-length traceparent exceeds the 1 KiB of R-ARCH-030")
		}
	})
	t.Run("R-ARCH-033 Release runs although the initiating client's context is cancelled", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := h.Release(ctx, OutcomeFailed, ""); err != nil {
			t.Fatalf("Release with a cancelled context: %v", err)
		}
		if _, found := fx.srv.value(lockKeyName(testFlight)); found {
			t.Fatal("the lock is still there")
		}
		if fx.srv.count("PUBLISH") != 1 {
			t.Fatal("the outcome was not published")
		}
	})
	t.Run("R-ARCH-033 Release stops the extension: no ticker is left and no extension follows, however far the clock moves", func(t *testing.T) {
		// What a holder that gives its hold back on every way out (lead of internal/proxy, a panic included) relies on: once
		// Release returns, the key is gone and nothing renews it.
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		eventually(t, "the extension's ticker", waitGuard, func() bool { return fx.clk.armed() == 1 })
		if err := h.Release(t.Context(), OutcomeFailed, ""); err != nil {
			t.Fatal(err)
		}
		if n := fx.clk.armed(); n != 0 {
			t.Fatalf("%d tickers armed after Release, want none", n)
		}
		fx.clk.Advance(3 * fixtureTTL)
		for _, c := range fx.srv.commands("SET") {
			if len(c) > 3 && strings.EqualFold(c[3], "IFEQ") {
				t.Fatalf("an extension after Release: %v", c)
			}
		}
		if _, found := fx.srv.value(lockKeyName(testFlight)); found {
			t.Fatal("the lock is still there after Release")
		}
	})
	t.Run("R-ARCH-033 a second Release does nothing", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		_ = h.Release(t.Context(), OutcomeStored, "")
		_ = h.Release(t.Context(), OutcomeFailed, "")
		if fx.srv.count("PUBLISH") != 1 || fx.srv.count("DELIFEQ") != 1 {
			t.Fatalf("PUBLISH %d, DELIFEQ %d after two Releases", fx.srv.count("PUBLISH"), fx.srv.count("DELIFEQ"))
		}
	})
}

// waitResult is what a goroutine's Wait returned.
type waitResult struct {
	o   Outcome
	err error
	at  time.Time
}

func startWait(ctx context.Context, l FlightLock, f FlightKey) <-chan waitResult {
	out := make(chan waitResult, 1)
	go func() {
		o, err := l.Wait(ctx, f)
		out <- waitResult{o, err, time.Now()}
	}()
	return out
}

// expect returns what Wait returned. It fails after waitGuard, which is no bound of the case: the case states its time
// in a manualClock or with a poll that cannot have fired.
func expect(t *testing.T, ch <-chan waitResult, what string) waitResult {
	t.Helper()
	select {
	case r := <-ch:
		return r
	case <-time.After(waitGuard):
		t.Fatalf("%s: Wait did not return within the guard of %s", what, waitGuard)
		return waitResult{}
	}
}

func TestFlightLockWait(t *testing.T) {
	// The cases that state a time run on a manualClock: it moves only when the case moves it, so a waiter's poll and the
	// key's expiry happen at the logical time the case names, and a runner that stalls the test (-race, coverage, a CPU
	// limit) only makes it take longer (run 47511729847). A case on a frozen clock that returns proves that neither the
	// poll nor the expiry ended the wait.
	t.Run("R-ARCH-033 a waiter returns the outcome the holder publishes, long before its poll", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		res := startWait(t.Context(), fx.lock, testFlight)
		eventually(t, "the subscription", waitGuard, func() bool { return fx.srv.subscribers(fillChannel(testFlight)) == 1 })
		// A Release before the waiter's first GET would show it a missing key: gone, not stored.
		eventually(t, "the first look at the key", waitGuard, func() bool { return fx.srv.count("GET") == 1 })
		select {
		case r := <-res:
			t.Fatalf("Wait returned %+v while the lock is held", r)
		case <-time.After(150 * time.Millisecond):
		}
		_ = h.Release(t.Context(), OutcomeStored, "")
		if r := expect(t, res, "after Release"); r.err != nil || r.o != OutcomeStored {
			t.Fatalf("Wait = %+v, want stored", r)
		}
	})
	t.Run("R-ARCH-033 a failed outcome is returned as such", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		res := startWait(t.Context(), fx.lock, testFlight)
		eventually(t, "the subscription", waitGuard, func() bool { return fx.srv.subscribers(fillChannel(testFlight)) == 1 })
		// The waiter has seen the key held. A Release before its first GET would
		// show it a missing key and no outcome, which Wait answers with gone.
		eventually(t, "the first look at the key", waitGuard, func() bool { return fx.srv.count("GET") == 1 })
		_ = h.Release(t.Context(), OutcomeFailed, "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
		if r := expect(t, res, "after Release"); r.err != nil || r.o != OutcomeFailed {
			t.Fatalf("Wait = %+v, want failed", r)
		}
	})
	t.Run("R-ARCH-033 Wait returns at once when the lock is gone", func(t *testing.T) {
		// At once: on a clock that does not move, no poll fires.
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		if r := expect(t, startWait(t.Context(), fx.lock, testFlight), "no lock"); r.err != nil || r.o != OutcomeGone {
			t.Fatalf("Wait = %+v, want gone", r)
		}
		if n := fx.srv.count("GET"); n != 1 {
			t.Fatalf("the waiter looked at the key %d times, want once", n)
		}
	})
	t.Run("R-ARCH-033 with every message dropped the poll completes the wait", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		clk := fx.clk
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		res := startWait(t.Context(), fx.lock, testFlight)
		eventually(t, "the subscription", waitGuard, func() bool { return fx.srv.subscribers(fillChannel(testFlight)) == 1 })
		// The waiter has seen the key held and armed its poll; a Release before this GET would show it gone at once.
		eventually(t, "the first look at the key", waitGuard, func() bool { return fx.srv.count("GET") == 1 })
		fx.srv.dropPublish.Store(true)
		_ = h.Release(t.Context(), OutcomeStored, "")
		clk.Advance(fixturePoll) // one poll interval: nothing but the poll can wake the waiter
		r := expect(t, res, "poll")
		if r.err != nil || r.o != OutcomeGone {
			t.Fatalf("Wait = %+v, want gone from the poll", r)
		}
		if n := fx.srv.count("GET"); n != 2 {
			t.Fatalf("the waiter looked at the key %d times, want twice: at the start and at the poll one interval later", n)
		}
	})
	t.Run("R-ARCH-033 a context that ends ends the wait with its own error", func(t *testing.T) {
		// On a clock that does not move neither the poll nor the key's expiry can end the wait: only the context can.
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		defer func() { _ = h.Release(t.Context(), OutcomeFailed, "") }()
		ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
		defer cancel()
		r := expect(t, startWait(ctx, fx.lock, testFlight), "deadline")
		if !errors.Is(r.err, context.DeadlineExceeded) || errors.Is(r.err, ErrUnavailable) {
			t.Fatalf("Wait = %+v, want the context's deadline error", r)
		}
	})
	t.Run("R-ARCH-033 a failure at a deadline the context has reached is the caller's, not an outage, even before the context's timer fires", func(t *testing.T) {
		srv := newMemServer(t)
		v, reg := newTestValkey(t, standaloneCfg(srv.addr()))
		l := NewFlightLock(v, FlightLockOptions{TTL: fixtureTTL, PollInterval: fixturePoll, Registerer: prometheus.NewRegistry()}).(*flightLock)
		reached := deadlineReached{Context: context.Background(), at: time.Now().Add(-time.Millisecond)}
		err := l.fail(reached, errors.New("i/o timeout"))
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrUnavailable) {
			t.Fatalf("fail = %v, want the context's deadline error and not ErrUnavailable", err)
		}
		if got := degradedCount(t, reg, MechanismFlightLock); got != 0 {
			t.Fatalf("quader_valkey_degraded_total{flight_lock} = %v, want 0", got)
		}
		if err := l.fail(context.Background(), errors.New("connection refused")); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("fail without a deadline = %v, want ErrUnavailable", err)
		}
		if got := degradedCount(t, reg, MechanismFlightLock); got != 1 {
			t.Fatalf("quader_valkey_degraded_total{flight_lock} = %v, want 1", got)
		}
	})
	t.Run("R-ARCH-033 a killed holder frees the flight within the TTL plus the poll interval", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		clk := fx.clk
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight) // the key expires TTL after this moment of clk
		h.stop()                                            // the process dies: no extension, no release
		<-h.done
		res := startWait(t.Context(), fx.lock, testFlight)
		eventually(t, "the waiter's first look at the key", waitGuard, func() bool { return fx.srv.count("GET") == 1 })
		// Move the clock one poll interval at a time up to TTL + poll, and let the waiter look at the key after each:
		// it must return gone by the look at TTL + poll, and not while the key lives.
		looks := 1
		for elapsed := time.Duration(0); elapsed < fixtureTTL+fixturePoll && len(res) == 0; {
			clk.Advance(fixturePoll)
			elapsed += fixturePoll
			looks++
			eventually(t, "the waiter's look at "+elapsed.String(), waitGuard, func() bool { return fx.srv.count("GET") >= looks || len(res) > 0 })
		}
		r := expect(t, res, "takeover by TTL + poll")
		if r.err != nil || r.o != OutcomeGone {
			t.Fatalf("Wait = %+v, want gone", r)
		}
		if n, living := fx.srv.count("GET"), int(fixtureTTL/fixturePoll); n <= living {
			t.Fatalf("Wait returned gone at look %d, while the key still lived (it lives for %d polls of %s)", n, living, fixturePoll)
		}
		h2, ok, err := fx.lock.Acquire(t.Context(), testFlight)
		if err != nil || !ok {
			t.Fatalf("takeover Acquire = %v, %v", ok, err)
		}
		_ = h2.Release(t.Context(), OutcomeStored, "")
	})
	t.Run("R-ARCH-033 a killed holder frees the flight within the TTL plus the poll interval of the wall clock", func(t *testing.T) {
		// The case above holds the bound per change in the lock's own time. In wall time the takeover is a tail latency
		// that a CPU-throttled runner stretches (Q-ARCH-220): make test-performance measures it with real timers.
		if !perfgate.On() {
			t.Skip("the wall-clock takeover is enforced with QUADER_PERF_GATE=1 (make test-performance, Q-ARCH-220)")
		}
		fx := newWallFlightFixture(t, fixtureTTL, fixturePoll)
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		h.stop() // the process dies: no extension, no release
		<-h.done
		start := time.Now()
		r := expect(t, startWait(t.Context(), fx.lock, testFlight), "takeover")
		if r.err != nil || r.o != OutcomeGone {
			t.Fatalf("Wait = %+v, want gone", r)
		}
		took := r.at.Sub(start)
		if took > fixtureTTL+fixturePoll+150*time.Millisecond {
			t.Fatalf("the waiter needed %s, want at most ttl+poll = %s and 150 ms of scheduling", took, fixtureTTL+fixturePoll)
		}
		t.Logf("the waiter needed %s (ttl+poll = %s)", took, fixtureTTL+fixturePoll)
	})
}

func TestFlightLockSubscriptions(t *testing.T) {
	t.Run("R-ARCH-033 fifty waiters of one flight cost one SUBSCRIBE and all hear the outcome", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll) // neither poll nor expiry: only the message
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		const n = 50
		results := make([]<-chan waitResult, n)
		for i := range results {
			results[i] = startWait(t.Context(), fx.lock, testFlight)
		}
		eventually(t, "the subscription", waitGuard, func() bool { return fx.srv.subscribers(fillChannel(testFlight)) == 1 })
		// Every waiter has seen the key held: a waiter whose first GET came after
		// the release's DELIFEQ would see a missing key and no outcome and get gone,
		// which Wait documents (OutcomeGone). A goroutine that a loaded runner has not
		// scheduled for 100 ms is such a waiter, so the count of first looks replaces
		// a fixed sleep. A counted GET has taken effect (memServer.handle).
		eventually(t, "the first look of every waiter at the key", waitGuard, func() bool { return fx.srv.count("GET") == n })
		var subscribes int
		for _, c := range fx.srv.commands("SUBSCRIBE") {
			if c[1] == fillChannel(testFlight) {
				subscribes++
			}
		}
		if subscribes != 1 {
			t.Fatalf("%d SUBSCRIBE of the flight channel for %d waiters, want 1", subscribes, n)
		}
		_ = h.Release(t.Context(), OutcomeStored, "")
		for i, ch := range results {
			if r := expect(t, ch, "waiter"); r.err != nil || r.o != OutcomeStored {
				t.Fatalf("waiter %d: %+v", i, r)
			}
		}
		eventually(t, "the last waiter to unsubscribe", waitGuard, func() bool { return fx.srv.subscribers(fillChannel(testFlight)) == 0 })
	})
	t.Run("R-ARCH-033 two flights have two channels", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		other := NewFlightKey(7, "", "/other", "")
		ha, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		hb, _, _ := fx.lock.Acquire(t.Context(), other)
		ra := startWait(t.Context(), fx.lock, testFlight)
		rb := startWait(t.Context(), fx.lock, other)
		eventually(t, "both subscriptions", waitGuard, func() bool {
			return fx.srv.subscribers(fillChannel(testFlight)) == 1 && fx.srv.subscribers(fillChannel(other)) == 1
		})
		// Both waiters have seen their key held; a Release before a first GET shows a missing key (gone).
		eventually(t, "the first look of both waiters", waitGuard, func() bool { return fx.srv.count("GET") == 2 })
		_ = ha.Release(t.Context(), OutcomeStored, "")
		if r := expect(t, ra, "flight a"); r.o != OutcomeStored {
			t.Fatalf("a: %+v", r)
		}
		select {
		case r := <-rb:
			t.Fatalf("the waiter of the other flight returned %+v", r)
		case <-time.After(150 * time.Millisecond):
		}
		_ = hb.Release(t.Context(), OutcomeFailed, "")
		if r := expect(t, rb, "flight b"); r.o != OutcomeFailed {
			t.Fatalf("b: %+v", r)
		}
	})
	t.Run("R-ARCH-031 a re-subscription after a lost Pub/Sub connection wakes the waiters to check their key", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll) // no poll and no expiry within the test
		h, _, _ := fx.lock.Acquire(t.Context(), testFlight)
		defer func() { _ = h.Release(t.Context(), OutcomeFailed, "") }()
		res := startWait(t.Context(), fx.lock, testFlight)
		eventually(t, "the subscription", waitGuard, func() bool { return fx.srv.subscribers(fillChannel(testFlight)) == 1 })
		// The waiter has seen the key held: a loss before its first GET would show it gone at once, not at the reconnect.
		eventually(t, "the first look at the key", waitGuard, func() bool { return fx.srv.count("GET") == 1 })
		fx.srv.lose(lockKeyName(testFlight)) // gone without a message
		select {
		case r := <-res:
			t.Fatalf("Wait returned %+v before the connection was lost: nothing should have woken it", r)
		case <-time.After(200 * time.Millisecond):
		}
		fx.srv.cutSubscribers()
		if r := expect(t, res, "reconnect"); r.err != nil || r.o != OutcomeGone {
			t.Fatalf("Wait = %+v, want gone after the re-subscription", r)
		}
	})
}

func TestFlightLockUnavailable(t *testing.T) {
	t.Run("R-ARCH-033 without a Valkey client every call is ErrUnavailable", func(t *testing.T) {
		l := NewFlightLock(nil, FlightLockOptions{})
		if _, ok, err := l.Acquire(t.Context(), testFlight); ok || !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Acquire = %v, %v", ok, err)
		}
		if _, err := l.Wait(t.Context(), testFlight); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Wait = %v", err)
		}
	})
	t.Run("R-ARCH-033 R-ARCH-031 with the breaker open Acquire and Wait return ErrUnavailable at once, without a call, and count the fallback", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		for range 10 {
			fx.v.br.allow()
			fx.v.br.done(outcomeFailure)
		}
		if !fx.v.br.isOpen() {
			t.Fatal("the breaker did not open")
		}
		touching := func() (n int) {
			for _, name := range []string{"SET", "GET"} {
				for _, c := range fx.srv.commands(name) {
					if c[1] == lockKeyName(testFlight) {
						n++
					}
				}
			}
			return n
		}
		before := touching()
		_, ok, err := fx.lock.Acquire(t.Context(), testFlight)
		if ok || !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Acquire = %v, %v", ok, err)
		}
		if _, err := fx.lock.Wait(t.Context(), testFlight); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Wait = %v", err)
		}
		// "At once" means no call waits for the server. The server answers every call, so a call that waited for it
		// reached it: touching() proves that none did, where a wall-clock bound failed on a stalled runner.
		if after := touching(); after != before {
			t.Fatal("a call reached the server while the breaker was open")
		}
	})
	t.Run("R-ARCH-033 a failing call is ErrUnavailable too, and counts quader_valkey_degraded_total{flight_lock}", func(t *testing.T) {
		srv := newFakeServer(t, func(args []string) string {
			switch strings.ToUpper(args[0]) {
			case "HELLO":
				return helloReplyFor("valkey", "9.1.3")
			case "PING":
				return "+PONG\r\n"
			case "SET", "GET":
				return "-OOM command not allowed when used memory > 'maxmemory'.\r\n"
			}
			return "+OK\r\n"
		})
		cfg := standaloneCfg(srv.addr())
		cfg.HealthCheckInterval = time.Hour
		reg := prometheus.NewRegistry()
		v, err := NewValkey(t.Context(), cfg, "test-pod", "web", nil, reg, WithKeyspaceID(testKeyspace))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(v.Close)
		eventually(t, "connection", waitGuard, func() bool { return v.Status().Version != "" })
		l := NewFlightLock(v, FlightLockOptions{})
		if _, ok, err := l.Acquire(t.Context(), testFlight); ok || !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Acquire = %v, %v, want ErrUnavailable", ok, err)
		}
		if got := gaugeValue(t, reg, "quader_valkey_degraded_total", MechanismFlightLock); got != 1 {
			t.Fatalf("quader_valkey_degraded_total{flight_lock} = %v", got)
		}
	})
}

func TestFlightLockOptions(t *testing.T) {
	t.Run("R-ARCH-033 the TTL defaults to 30 s and is capped by the key family", func(t *testing.T) {
		fx := newFlightFixture(t, 0, 0)
		if l := fx.lock.(*flightLock); l.ttl != 30*time.Second || l.poll != time.Second {
			t.Fatalf("defaults = %s, %s", l.ttl, l.poll)
		}
		if l := NewFlightLock(fx.v, FlightLockOptions{TTL: time.Hour}).(*flightLock); l.ttl != MaxFlightLockTTL {
			t.Fatalf("ttl = %s", l.ttl)
		}
	})
	t.Run("R-ARCH-033 a second lock on one registry shares the lost counter", func(t *testing.T) {
		fx := newFlightFixture(t, fixtureTTL, fixturePoll)
		a, b := fx.lock.(*flightLock), NewFlightLock(fx.v, FlightLockOptions{Registerer: fx.reg}).(*flightLock)
		if a.lost != b.lost {
			t.Fatal("the second lock counts into a counter of its own")
		}
	})
	t.Run("R-ARCH-030 the lock key and the channel are registered with their families", func(t *testing.T) {
		var lock, fill bool
		for _, f := range registeredFamilies() {
			switch {
			case f.Mechanism == "lock:fetch" && f.Version == 1:
				lock = f.MaxTTL == 10*time.Minute
			case f.Mechanism == "fill" && f.Version == 1:
				fill = f.MaxTTL == 0
			}
		}
		if !lock || !fill {
			t.Fatalf("lock:fetch (10 min) %v, fill channel %v", lock, fill)
		}
	})
}

// A hold's extension and a Wait in the same goroutines as many flights: run
// under -race to see the shared subscription table.
func TestFlightLockConcurrentFlights(t *testing.T) {
	t.Run("R-ARCH-033 many flights, holders and waiters at once", func(t *testing.T) {
		fx := newWallFlightFixture(t, fixtureTTL, fixturePoll) // a waiter that missed the message needs the poll to run by itself
		var wg sync.WaitGroup
		for i := range 20 {
			f := NewFlightKey(1, "", "/p/"+string(rune('a'+i)), "")
			h, ok, err := fx.lock.Acquire(t.Context(), f)
			if err != nil || !ok {
				t.Fatalf("Acquire %d = %v, %v", i, ok, err)
			}
			for range 3 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					// a waiter that joins after the release finds the lock gone
					if o, err := fx.lock.Wait(t.Context(), f); err != nil || (o != OutcomeStored && o != OutcomeGone) {
						t.Errorf("Wait = %q, %v", o, err)
					}
				}()
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				time.Sleep(300 * time.Millisecond)
				_ = h.Release(t.Context(), OutcomeStored, "")
			}()
		}
		wg.Wait()
	})
}

// deadlineReached is a context whose deadline has passed while its Err is still nil: the moment between the client's I/O
// deadline and the context's own timer.
type deadlineReached struct {
	context.Context
	at time.Time
}

func (d deadlineReached) Deadline() (time.Time, bool) { return d.at, true }

// TestR_REPO_026_TheMarksOfALockAreReadTogether: what a holder says of itself is read off its token with one command, so that the marks are
// those of one holder; a value no hold of this package writes says nothing. The fixture's stand-in Valkey, milliseconds.
func TestR_REPO_026_TheMarksOfALockAreReadTogether(t *testing.T) {
	const hold = "test-pod.AAAAAAAAAAAAAAAAAAAAAA"
	for _, c := range []struct {
		name, token string
		want        Marks
	}{
		{"nobody holds it", "", Marks{}},
		{"a client's hold", hold, Marks{}},
		{"a background hold", hold + ".bg", Marks{Background: true}},
		{"a client's shortened hold", hold + ".watched", Marks{Watched: true}},
		{"a background's shortened hold", hold + ".bg.watched", Marks{Background: true, Watched: true}},
		{"a client's that moves unpaced", hold + ".watched.free", Marks{Watched: true, Free: true}},
		{"a background's that moves unpaced", hold + ".bg.watched.free", Marks{Background: true, Watched: true, Free: true}},
		{"marks in another order", hold + ".watched.bg.free", Marks{}},
		{"the last mark alone", hold + ".free", Marks{}},
		{"other text behind a mark", hold + ".watched.free ", Marks{}},
		{"text that is no token", "watched", Marks{}},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			fx := newFlightFixture(t, fixtureTTL, fixturePoll)
			if c.token != "" {
				fx.srv.set([]string{"SET", lockKeyName(testFlight), c.token})
			}
			n := fx.srv.count("GET")
			if m, err := fx.lock.Marks(t.Context(), testFlight); err != nil || m != c.want {
				t.Errorf("the marks of %q = %+v, %v, want %+v", c.token, m, err, c.want)
			}
			if got := fx.srv.count("GET") - n; got != 1 {
				t.Errorf("%d reads of the lock, want 1", got)
			}
		})
	}
}
