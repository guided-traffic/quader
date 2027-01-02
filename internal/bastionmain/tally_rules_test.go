package bastionmain

import (
	"context"
	"net/http"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/qname"
)

// flush lets a replica add up, judge and write.
func (r *limitRig) flush(w *Watch) {
	w.flushTaken(context.Background())
	w.write(context.Background(), true)
}

// until moves the clock to a time after the start of the rig's first window, which every replica passes with its flushes.
func (r *limitRig) until(at time.Duration, replicas ...*Watch) {
	start := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	for r.clock.now().Before(start.Add(at)) {
		r.clock.add(watchFlush)
		for _, w := range replicas {
			r.flush(w)
		}
	}
}

// only is the one case that was written since the last call, zero for none.
func (r *limitRig) only() Cases {
	r.t.Helper()
	got := r.signs()
	if len(got) > 1 {
		r.t.Fatalf("written %+v, want one case at most", got)
	}
	if len(got) == 0 {
		return Cases{}
	}
	return got[0]
}

// TestR_BAS_9350_ChecksAboutCredentialsNobodyKnowsAreASign: a window with more than 60 such checks is a sign when they are more than
// half of all. It is judged once, after every replica has added its part, and the next window is a count of its own.
func TestR_BAS_9350_ChecksAboutCredentialsNobodyKnowsAreASign(t *testing.T) {
	for _, c := range []struct {
		unknown, known int
		want           bool
	}{{60, 0, false}, {61, 61, false}, {61, 60, true}, {61, 0, true}, {0, 500, false}} {
		r := newLimitRig(t)
		w := r.replica()
		ask := func() {
			for range c.unknown {
				w.Checked(partner, true)
			}
			for range c.known {
				w.Checked(partner, false)
			}
		}
		ask()
		if r.until(11*time.Minute+20*time.Second, w); len(r.signs()) != 0 {
			t.Fatalf("%+v: judged before every replica added its part", c)
		}
		r.until(13*time.Minute, w)
		got := r.only()
		if (got.Rule == SignChecksRefused) != c.want {
			t.Fatalf("%+v: written %+v", c, got)
		}
		if !c.want {
			continue
		}
		if s := got.Seen; s.Value != int64(c.unknown) || s.Checks != int64(c.unknown+c.known) || s.WindowSeconds != 600 || s.From.Minute() != 0 ||
			got.Count != 1 || got.Expected != (SignExpected{Threshold: 60}) || got.Rule.Kind() != SignLikely {
			t.Fatalf("%+v: written %+v", c, got)
		}
		// It was seen last within its own window, so that the next one, which has begun, is one more.
		if got.LastAge != 150*time.Second || got.WindowAge != 690*time.Second {
			t.Fatalf("%+v: seen last %s ago, the window began %s ago", c, got.LastAge, got.WindowAge)
		}
		ask() // at 03:13, which is the window since 03:10
		r.until(40*time.Minute, w)
		if next := r.only(); next.Count != 1 || next.Seen.From.Minute() != 10 {
			t.Fatalf("%+v: the next window is %+v", c, next)
		}
	}
}

// TestR_BAS_9350_WhatManyClientsCanCauseIsASignOfAnAttackThroughABastion: more than 300 names of repositories and more than 500 refused
// credentials in a running window are signs of the kind through. A name counts once in a window, and what a replica remembers is bounded.
func TestR_BAS_9350_WhatManyClientsCanCauseIsASignOfAnAttackThroughABastion(t *testing.T) {
	walk := func(w *Watch, n int) {
		for range 2 { // the same name again counts nothing
			for i := range n {
				w.NotDistributed(partner, qname.Repo{Project: "web", Key: "r" + strconv.Itoa(i)})
			}
		}
	}
	try := func(w *Watch, n int) {
		for range n {
			w.CredentialRefused(partner)
		}
	}
	for name, c := range map[string]struct {
		do          func(*Watch, int)
		n           int
		rule        SignRule
		value, most int64
	}{
		"names at the bound":       {do: walk, n: 300},
		"names above it":           {do: walk, n: 301, rule: SignNamesWalked, value: 301, most: 300},
		"more names than are kept": {do: walk, n: 2 * namesKept, rule: SignNamesWalked, value: namesKept, most: 300},
		"credentials at the bound": {do: try, n: 500},
		"credentials above it":     {do: try, n: 501, rule: SignCredentialsTried, value: 501, most: 500},
	} {
		t.Run(name, func(t *testing.T) {
			r := newLimitRig(t)
			w := r.replica()
			r.clock.add(time.Minute)
			c.do(w, c.n)
			r.flush(w)
			got := r.only()
			if got.Rule != c.rule {
				t.Fatalf("written %+v, want %q", got, c.rule)
			}
			if c.rule == "" {
				return
			}
			if s := got.Seen; s.Value != c.value || s.WindowSeconds != 600 || s.From.Minute() != 0 || s.Measure != "" || got.Address.IsValid() ||
				got.Expected != (SignExpected{Threshold: c.most}) || got.Rule.Kind() != SignThrough {
				t.Fatalf("written %+v", got)
			}
			// The next window begins at zero and tells the same names anew.
			r.until(10*time.Minute, w)
			r.signs()
			c.do(w, c.n)
			r.flush(w)
			if next := r.only(); next.Rule != c.rule || next.Seen.Value != c.value || next.Seen.From.Minute() != 10 {
				t.Fatalf("the next window is %+v", next)
			}
		})
	}
}

// TestR_BAS_9350_WhatComesBetweenTwoFlushesCountsInItsOwnWindow: a call in the last seconds of a window counts there, though it is added up
// in the next one.
func TestR_BAS_9350_WhatComesBetweenTwoFlushesCountsInItsOwnWindow(t *testing.T) {
	r := newLimitRig(t)
	w := r.replica()
	r.until(9*time.Minute+50*time.Second, w)
	for range 40 {
		w.Checked(partner, true)
	}
	r.clock.add(watchFlush) // 03:10 without a flush
	for range 40 {
		w.Checked(partner, true)
	}
	r.until(25*time.Minute, w)
	if got := r.signs(); len(got) != 0 {
		t.Fatalf("40 of each window are %+v", got)
	}
}

// TestR_BAS_9350_ACallFromAnAddressThatIsNotListedIsASign: one such call is a sign while networks are listed. It is "second" when the window
// holds listed calls too and the one after it goes on with them, and "moved" when the Bastion changed its address, between two windows or
// within one.
func TestR_BAS_9350_ACallFromAnAddressThatIsNotListedIsASign(t *testing.T) {
	listed, other := partner, partner
	listed.EgressListed, listed.FromEgress, listed.From = true, true, netip.MustParseAddr("198.51.100.20")
	other.EgressListed, other.From = true, netip.MustParseAddr("2001:db8:7::5")
	nothing, unread := other, other
	nothing.EgressListed, unread.From = false, netip.Addr{}
	// calls lets a Bastion call once a minute from a minute to another.
	type calls struct {
		rec      Recognition
		from, to int
	}
	for name, c := range map[string]struct {
		calls            []calls
		changed          time.Duration // after the rig's first window began, 0 for long ago
		off, broken      bool
		what             string
		address          netip.Addr
		listed, unlisted int64
	}{
		"both go on":                          {calls: []calls{{listed, 0, 20}, {other, 3, 4}}, what: AddressSecond, address: other.From, listed: 10, unlisted: 1},
		"a move between two windows":          {calls: []calls{{listed, -10, 0}, {other, 0, 20}}, what: AddressMoved, address: other.From, unlisted: 10},
		"a move within a window":              {calls: []calls{{listed, 0, 5}, {other, 5, 20}}, what: AddressMoved, address: other.From, listed: 5, unlisted: 5},
		"only listed addresses":               {calls: []calls{{listed, 0, 20}}},
		"no network is listed":                {calls: []calls{{nothing, 0, 20}}},
		"the list was corrected just before":  {calls: []calls{{other, 0, 2}, {listed, 2, 20}}, changed: 2 * time.Minute},
		"a registration that is disabled now": {calls: []calls{{other, 0, 9}}, off: true},
		"a configuration that has no limits":  {calls: []calls{{other, 0, 9}}, broken: true, what: AddressMoved, address: other.From, unlisted: 9},
		"an address nobody can read":          {calls: []calls{{other, -10, 0}, {unread, 0, 9}}, changed: -3 * time.Minute, what: AddressMoved, unlisted: 9},
	} {
		t.Run(name, func(t *testing.T) {
			r := newLimitRig(t)
			r.off, r.broken = c.off, c.broken
			start := r.clock.now()
			if c.changed != 0 {
				r.changed = start.Add(c.changed)
			}
			r.clock.add(-10 * time.Minute)
			w := r.replica()
			for r.clock.now().Before(start.Add(12 * time.Minute)) {
				minute := r.clock.now().Sub(start)
				for _, call := range c.calls {
					if minute%time.Minute == 0 && minute >= time.Duration(call.from)*time.Minute && minute < time.Duration(call.to)*time.Minute {
						w.connected(call.rec)
					}
				}
				r.flush(w)
				r.clock.add(watchFlush)
			}
			got := r.only()
			if c.what == "" {
				if got.Rule != "" {
					t.Fatalf("written %+v, want nothing", got)
				}
				return
			}
			if s := got.Seen; got.Rule != SignAddress || got.Address != c.address || s.What != c.what || s.Listed != c.listed || s.Unlisted != c.unlisted ||
				s.WindowSeconds != 600 || s.From.Minute() != 0 || got.Expected != (SignExpected{}) || got.Rule.Kind() != SignLikely {
				t.Fatalf("written %+v", got)
			}
		})
	}
}

// TestR_BAS_9350_TheReplicaThatHeardTheAddressSaysIt: the replicas judge the calls of both together, and the one that heard an address the
// registration does not list names it.
func TestR_BAS_9350_TheReplicaThatHeardTheAddressSaysIt(t *testing.T) {
	r := newLimitRig(t)
	a, b := r.replica(), r.replica()
	listed, other := partner, partner
	listed.EgressListed, listed.FromEgress, listed.From = true, true, netip.MustParseAddr("198.51.100.20")
	other.EgressListed, other.From = true, netip.MustParseAddr("203.0.113.9")
	a.connected(listed)
	b.connected(other)
	r.until(10*time.Minute, a, b)
	a.connected(listed)
	r.until(12*time.Minute, a, b)
	if got := r.only(); got.Address != other.From || got.Seen.What != AddressSecond || got.Seen.Listed != 1 || got.Seen.Unlisted != 1 || got.Count != 1 {
		t.Fatalf("written %+v, want the address beside the listed one", got)
	}
}

// TestR_BAS_9350_ASignOfAnAddressShowsTheNewest: of an address the newest window replaces what is shown, and of two replicas that judged one
// window the one that saw a listed address go on; of every other rule the largest stays.
func TestR_BAS_9350_ASignOfAnAddressShowsTheNewest(t *testing.T) {
	first := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	next := first.Add(10 * time.Minute)
	address := func(what string, from *time.Time) SignSeen { return SignSeen{What: what, From: from} }
	value := func(n int64, from *time.Time) SignSeen { return SignSeen{Value: n, From: from} }
	for name, c := range map[string]struct {
		rule     SignRule
		c, shown SignSeen
		want     bool
	}{
		"a newer window":                  {SignAddress, address(AddressMoved, &next), address(AddressSecond, &first), true},
		"an older window":                 {SignAddress, address(AddressSecond, &first), address(AddressMoved, &next), false},
		"a listed address beside it":      {SignAddress, address(AddressSecond, &first), address(AddressMoved, &first), true},
		"none beside it":                  {SignAddress, address(AddressMoved, &first), address(AddressSecond, &first), false},
		"more names":                      {SignNamesWalked, value(400, &next), value(350, &first), true},
		"fewer names, in a later window":  {SignNamesWalked, value(320, &next), value(350, &first), false},
		"as many checks, in a later one":  {SignChecksRefused, value(70, &next), value(70, &first), false},
		"an address where nothing stands": {SignAddress, address(AddressMoved, &first), SignSeen{}, true},
	} {
		if got := replaces(c.rule, c.c, c.shown, SignExpected{}, SignExpected{}); got != c.want {
			t.Errorf("%s: replaces %v, want %v", name, got, c.want)
		}
	}
}

// TestR_BAS_9350_AnAddressIsKeptOnce: the calls from one address that is not listed share one copy of it, which holds nothing else of a call.
func TestR_BAS_9350_AnAddressIsKeptOnce(t *testing.T) {
	r := newLimitRig(t)
	w := r.replica()
	call := func(addr string) *netip.Addr {
		rec := partner
		rec.EgressListed, rec.From = true, netip.MustParseAddr(addr)
		w.connected(rec)
		return w.takenOf(partner).unlisted.Load()
	}
	first := call("192.0.2.9")
	if again := call("192.0.2.9"); again != first {
		t.Error("a second call from the same address is kept anew")
	}
	if other := call("2001:db8:7::5"); *other != netip.MustParseAddr("2001:db8:7::5") || *first != netip.MustParseAddr("192.0.2.9") {
		t.Errorf("kept %s after %s", other, first)
	}
}

// TestR_BAS_9350_EveryRecognizedCallTellsItsAddress: a forward and a call to the interface count by where they came from, as their label
// says, only for a registration that lists a network.
func TestR_BAS_9350_EveryRecognizedCallTellsItsAddress(t *testing.T) {
	for name, c := range map[string]struct {
		networks         []netip.Prefix
		source           string
		listed, unlisted int64
	}{
		"a listed address":                {[]netip.Prefix{netip.MustParsePrefix("198.51.100.16/28")}, "198.51.100.20", 2, 0},
		"another address":                 {[]netip.Prefix{netip.MustParsePrefix("198.51.100.16/28")}, "192.0.2.9", 0, 2},
		"no network is listed":            {nil, "192.0.2.9", 0, 0},
		"an address nobody can read":      {[]netip.Prefix{netip.MustParsePrefix("198.51.100.16/28")}, "", 0, 2},
		"a listed one in the IPv6 letter": {[]netip.Prefix{netip.MustParsePrefix("2001:db8:4::/64")}, "2001:db8:4::20", 2, 0},
	} {
		w := NewWatch(WatchOptions{Signs: &signBook{}, Now: newTestClock().now})
		o := RecognizeOptions{
			Tokens: &fakeTokens{}, Watch: w, Egress: func(string) []netip.Prefix { return c.networks },
			Source: func(*http.Request) (string, string) { return c.source, "" },
		}
		run(t, o, aForward(http.MethodGet, "/api/npm/web/npm-all/lodash", nil))
		run(t, o, interfaceCall(http.MethodGet, iface.PathHandshake))
		if a, b := counted(w, listed10m), counted(w, unlisted10m); a != c.listed || b != c.unlisted {
			t.Errorf("%s: counted %d and %d, want %d and %d", name, a, b, c.listed, c.unlisted)
		}
	}
}
