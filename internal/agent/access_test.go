package agent

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// Who may use the assistant, without PostgreSQL: the rule of the switches and the lists, and the admission's order of the rule, the
// anonymous caller's address bucket and the day's counters. Milliseconds, no data; the lists in PostgreSQL are the integration area
// agent's.

// connector is the setting a test admits against, with the answer of the lists.
type connector struct {
	c                 Connection
	allowed, denied   bool
	asked             [][]string
	connectionRefused error
}

func (k *connector) Connection(context.Context) (Connection, error) { return k.c, k.connectionRefused }

func (k *connector) Listed(_ context.Context, ids []string) (bool, bool, error) {
	k.asked = append(k.asked, ids)
	return k.allowed, k.denied, nil
}

// addresses is a bucket that admits a fixed number of turns per address and records what it gave back.
type addresses struct {
	left     map[string]int
	given    []string
	perHours []int
}

func (a *addresses) Take(_ context.Context, address string, perHour int) (bool, time.Duration, func()) {
	a.perHours = append(a.perHours, perHour)
	if a.left[address] <= 0 {
		return false, 7 * time.Minute, func() {}
	}
	a.left[address]--
	return true, 0, func() { a.left[address]++; a.given = append(a.given, address) }
}

func TestR_AGENT_001_TheSwitchAndTheListsDecideWhoUsesTheAssistant(t *testing.T) {
	user, visitor := Caller{ID: "u1", Groups: []string{"g1"}}, Caller{ID: "anon", Anonymous: true, Address: "203.0.113.0"}
	cases := []struct {
		name                         string
		signedIn, anonymous          bool
		caller                       Caller
		anonymousOK, allowed, denied bool
		want                         bool
	}{
		{name: "switch on, on no list", signedIn: true, caller: user, want: true},
		{name: "switch on, on the deny list", signedIn: true, caller: user, denied: true},
		{name: "switch on, on both lists: denied wins", signedIn: true, caller: user, allowed: true, denied: true},
		{name: "switch off, on no list", caller: user},
		{name: "switch off, on the allow list", caller: user, allowed: true, want: true},
		{name: "switch off, on both lists: denied wins", caller: user, allowed: true, denied: true},
		{name: "anonymous switch on, endpoint admits anonymous", anonymous: true, caller: visitor, anonymousOK: true, want: true},
		{name: "anonymous switch on, endpoint admits none", anonymous: true, caller: visitor},
		{name: "anonymous switch off", signedIn: true, caller: visitor, anonymousOK: true},
		{name: "the anonymous switch lets no signed-in user in", anonymous: true, caller: user, anonymousOK: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Decide(Connection{SignedIn: c.signedIn, Anonymous: c.anonymous}, c.caller, c.anonymousOK, c.allowed, c.denied)
			if got != c.want {
				t.Errorf("Decide = %v, want %v", got, c.want)
			}
		})
	}
}

// admitting builds a runner over a setting, a bucket and the harness's budget.
func admitting(t *testing.T, k *connector, b Bucket) (*Runner, *budget) {
	t.Helper()
	h := newHarness(t)
	h.runner.o.Store, h.runner.o.Bucket = k, b
	return h.runner, h.budget
}

func refusedWith(t *testing.T, err error, status int, code string) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Status() != status || e.Code != code {
		t.Fatalf("err = %v, want %d %s", err, status, code)
	}
}

func TestR_AGENT_001_AUserTheSettingKeepsOutIsRefusedBeforeAnythingCounts(t *testing.T) {
	k := &connector{c: Connection{SignedIn: true}, denied: true}
	r, b := admitting(t, k, nil)
	_, err := r.Admit(context.Background(), Caller{ID: "u1", Groups: []string{"g1", "g2"}}, false)
	refusedWith(t, err, http.StatusForbidden, errs.CodeAgentNotAllowed)
	if len(b.admitted) != 0 {
		t.Errorf("a refused user was counted: %v", b.admitted)
	}
	if len(k.asked) != 1 || len(k.asked[0]) != 3 || k.asked[0][0] != "u1" || k.asked[0][2] != "g2" {
		t.Errorf("the lists were asked for %v, want the user and its two groups", k.asked)
	}
}

func TestR_AGENT_001_AGroupOnTheAllowListLetsItsMemberInWhileTheSwitchIsOff(t *testing.T) {
	k := &connector{allowed: true}
	r, b := admitting(t, k, nil)
	if _, err := r.Admit(context.Background(), Caller{ID: "u1", Groups: []string{"g1"}}, false); err != nil {
		t.Fatal(err)
	}
	if len(b.admitted) != 1 || b.admitted[0].ID != "u1" {
		t.Errorf("admitted %v, want u1", b.admitted)
	}
}

func TestR_AGENT_002_AnAnonymousTurnNeedsTheSwitchAndAnEndpointThatAdmitsAnonymous(t *testing.T) {
	visitor := Caller{ID: "anon", Anonymous: true, Address: "203.0.113.0"}
	for _, c := range []struct {
		name        string
		on          bool
		anonymousOK bool
		bucket      Bucket
	}{
		{name: "switch off", anonymousOK: true, bucket: &addresses{left: map[string]int{visitor.Address: 1}}},
		{name: "endpoint admits no anonymous request", on: true, bucket: &addresses{left: map[string]int{visitor.Address: 1}}},
		{name: "no bucket on the replica", on: true, anonymousOK: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			k := &connector{c: Connection{SignedIn: true, Anonymous: c.on, AnonLimit: AnonymousLimits{TurnsPerHour: 20}}}
			r, b := admitting(t, k, c.bucket)
			_, err := r.Admit(context.Background(), visitor, c.anonymousOK)
			refusedWith(t, err, http.StatusForbidden, errs.CodeAgentNotAllowed)
			if len(b.admitted) != 0 || len(k.asked) != 0 {
				t.Errorf("counted %v, asked the lists %v", b.admitted, k.asked)
			}
		})
	}
}

func TestR_AGENT_002_AnAnonymousAddressSpendsItsBucketAndGetsBackWhatTheDayRefused(t *testing.T) {
	visitor := Caller{ID: "anon", Anonymous: true, Address: "203.0.113.0"}
	bucket := &addresses{left: map[string]int{visitor.Address: 1}}
	k := &connector{c: Connection{Anonymous: true, AnonLimit: AnonymousLimits{TurnsPerHour: 20, TokensPerDay: 5000, TurnsAtOnce: 2}}}
	r, b := admitting(t, k, bucket)

	b.refuse = limitReached(time.Now(), true)
	_, err := r.Admit(context.Background(), visitor, true)
	refusedWith(t, err, http.StatusTooManyRequests, errs.CodeAgentLimitReached)
	if len(bucket.given) != 1 {
		t.Errorf("the turn the day refused was not given back to the address: %v", bucket.given)
	}

	b.refuse = nil
	if _, err := r.Admit(context.Background(), visitor, true); err != nil {
		t.Fatal(err)
	}
	_, err = r.Admit(context.Background(), visitor, true)
	refusedWith(t, err, http.StatusTooManyRequests, errs.CodeAgentLimitReached)
	if e, _ := errs.As(err); e.RetryAfter != 7*time.Minute {
		t.Errorf("Retry-After = %v, want the bucket's 7m", e.RetryAfter)
	}
	if len(b.admitted) != 1 || !b.admitted[0].Anonymous {
		t.Errorf("admitted %v, want the one anonymous turn", b.admitted)
	}
	if bucket.perHours[0] != 20 {
		t.Errorf("the bucket was taken with %d turns an hour, want the setting's 20", bucket.perHours[0])
	}
}

func TestR_AGENT_002_TheAnonymousSwitchNeedsAnInstanceThatAdmitsAnonymous(t *testing.T) {
	closed := NewStore(Options{PublicAvailable: func() bool { return false }})
	_, _, err := applied(closed, defaults(), Patch{Anonymous: ptr(true)})
	refusedWith(t, err, http.StatusConflict, errs.CodeAgentAnonymousUnavailable)

	open := NewStore(Options{PublicAvailable: func() bool { return true }})
	next, changes, err := applied(open, defaults(), Patch{Anonymous: ptr(true), SignedIn: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if !next.anonymous || next.signedIn || len(changes) != 2 {
		t.Errorf("next = %+v, changes %v", next, changes)
	}
	// Switching it off again needs no anonymous access.
	if _, _, err := applied(closed, next, Patch{Anonymous: ptr(false)}); err != nil {
		t.Errorf("switching off: %v", err)
	}
}

func TestR_AGENT_009_TheRetentionAndTheAnonymousLimitsHaveBounds(t *testing.T) {
	s := NewStore(Options{})
	for _, c := range []struct {
		p       Patch
		pointer string
	}{
		{Patch{UsageRetentionDays: ptr(0)}, "/limits/usageRetentionDays"},
		{Patch{UsageRetentionDays: ptr(731)}, "/limits/usageRetentionDays"},
		{Patch{AnonymousTurnsPerHour: ptr(0)}, "/limits/anonymous/turnsPerHour"},
		{Patch{AnonymousTokensPerDay: ptr(int64(999))}, "/limits/anonymous/tokensPerDay"},
		{Patch{AnonymousTurnsAtOnce: ptr(101)}, "/limits/anonymous/turnsAtOnce"},
	} {
		_, _, err := applied(s, defaults(), c.p)
		if st, p, code := field(t, err); st != http.StatusUnprocessableEntity || p != c.pointer || code != "out_of_range" {
			t.Errorf("%s: %d %s %s", c.pointer, st, p, code)
		}
	}
	if _, _, err := applied(s, defaults(), Patch{UsageRetentionDays: ptr(730)}); err != nil {
		t.Errorf("730 days: %v", err)
	}
}

func TestR_AGENT_009_TheRetentionKeepsTodayAndTheDaysBefore(t *testing.T) {
	now := time.Date(2026, 3, 2, 23, 59, 0, 0, time.FixedZone("CET", 3600))
	for days, want := range map[int]string{1: "2026-03-02", 2: "2026-03-01", 3: "2026-02-28", 90: "2025-12-03", 0: "2026-03-02"} {
		if got := RetentionStart(now, days); got != want {
			t.Errorf("RetentionStart(%d) = %s, want %s", days, got, want)
		}
	}
}
