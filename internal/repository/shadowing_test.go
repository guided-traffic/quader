package repository

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// guardStub answers every question late after took, and records until when each round may ask.
type guardStub struct {
	took time.Duration
	ends []time.Time
}

func (g *guardStub) ShadowAnswers(_ context.Context, cands []ShadowCandidate, end time.Time) (map[ShadowKey]ShadowAnswer, error) {
	time.Sleep(g.took)
	g.ends = append(g.ends, end)
	out := map[ShadowKey]ShadowAnswer{}
	for _, c := range cands {
		out[ShadowKey{Name: c.Name}] = ShadowLate
	}
	return out, nil
}

// TestR_REPO_048_OneBoundForTheAskingOfAConfigurationChange: the rounds of one change share one bound, 10 s from its first question and
// at most half of what the request has left (Q-REPO-45760). On a test clock: no real wait, no data.
func TestR_REPO_048_OneBoundForTheAskingOfAConfigurationChange(t *testing.T) {
	for _, c := range []struct {
		name string
		left time.Duration // what the request has left at the first question; 0 is a request nothing cuts
		want time.Duration
	}{{"no bound of the request", 0, 10 * time.Second}, {"a request with 25 s left", 25 * time.Second, 10 * time.Second}, {"a request with 8 s left", 8 * time.Second, 4 * time.Second}} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g, start := &guardStub{took: 3 * time.Second}, time.Now()
				s := &Service{requestCut: func(context.Context) (time.Time, bool) { return start.Add(c.left), c.left > 0 }}
				s.BindShadowGuard(g)
				runs := 0
				err := s.WithShadowing(t.Context(), Caller{}, func(caller Caller) error {
					if runs++; caller.shadowLast {
						return nil
					}
					return &shadowAsk{cands: []ShadowCandidate{{Name: "acme-app"}}}
				})
				if err != nil || runs != maxShadowRounds {
					t.Fatalf("%v after %d runs", err, runs)
				}
				if want := []time.Time{start.Add(c.want), start.Add(c.want)}; !slices.Equal(g.ends, want) {
					t.Errorf("the rounds may ask until %v, want %v", g.ends, want)
				}
			})
		})
	}
}

// TestR_REPO_048_TheRefusalCountsTheNamesNoRemoteAnsweredInTime: a late name is an unchecked one, uncheckedLate counts them, and the
// answer says that a remote member did not answer in time only where one did not (Q-REPO-45760). Microseconds, no data.
func TestR_REPO_048_TheRefusalCountsTheNamesNoRemoteAnsweredInTime(t *testing.T) {
	v, a, b := qname.Repo{Project: "it", Key: "all"}, Repository{rid: 1}, Repository{rid: 2}
	refusal := func(answers map[string][2]ShadowAnswer) *errs.Error {
		var cands []ShadowCandidate
		got := map[ShadowKey]ShadowAnswer{}
		for n, as := range answers {
			cands = append(cands, ShadowCandidate{Virtual: Repository{Name: v}, Name: n, Remotes: []Repository{a, b}})
			got[ShadowKey{Virtual: v, Remote: a.rid, Name: n}], got[ShadowKey{Virtual: v, Remote: b.rid, Name: n}] = as[0], as[1]
		}
		shadowed, unchecked, late := shadowLists(shadowFindings(cands, got))
		e, _ := errs.As(shadowingUnconfirmed(shadowScope{}, nil, shadowed, unchecked, late, "token"))
		return e
	}
	const sentence = "did not answer in time"
	e := refusal(map[string][2]ShadowAnswer{
		"late": {ShadowLate, ShadowNotServed}, "both": {ShadowUnchecked, ShadowLate}, "unasked": {ShadowUnchecked, ShadowNotServed},
		"served": {ShadowServed, ShadowLate}, "clear": {ShadowNotServed, ShadowNotServed},
	})
	if got, _ := e.Extensions["unchecked"].([]string); !slices.Equal(got, []string{"both", "late", "unasked"}) || e.Extensions["uncheckedLate"] != 2 {
		t.Errorf("unchecked %v, late %v; want both, late and unasked, 2 of them late", got, e.Extensions["uncheckedLate"])
	}
	if got, _ := e.Extensions["shadowed"].([]string); !slices.Equal(got, []string{"served"}) || !strings.Contains(e.Detail, sentence) {
		t.Errorf("shadowed %v, detail %q", got, e.Detail)
	}
	if e = refusal(map[string][2]ShadowAnswer{"unasked": {ShadowUnchecked, ShadowNotServed}}); e.Extensions["uncheckedLate"] != 0 || strings.Contains(e.Detail, sentence) {
		t.Errorf("late %v, detail %q; want none and no word of it", e.Extensions["uncheckedLate"], e.Detail)
	}
}
