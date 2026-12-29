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
		shadowed, unchecked, why := shadowLists(shadowFindings(cands, got))
		e, _ := errs.As(shadowingUnconfirmed(shadowScope{}, nil, shadowed, unchecked, why, "token"))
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
	mixed := refusal(map[string][2]ShadowAnswer{"late": {ShadowLate, ShadowNotServed}, "unread": {ShadowNotServed, ShadowUnread}})
	if mixed.Extensions["uncheckedLate"] != 1 || !strings.Contains(mixed.Detail, sentence) || !strings.Contains(mixed.Detail, "did not get to all of the names") {
		t.Errorf("late %v, detail %q; want one of the two late and both reasons", mixed.Extensions["uncheckedLate"], mixed.Detail)
	}
	if e = refusal(map[string][2]ShadowAnswer{"unasked": {ShadowUnchecked, ShadowNotServed}}); e.Extensions["uncheckedLate"] != 0 || strings.Contains(e.Detail, sentence) {
		t.Errorf("late %v, detail %q; want none and no word of it", e.Extensions["uncheckedLate"], e.Detail)
	}
}

// TestR_REPO_048_TheRefusalSaysWhyANameIsUnchecked: each reason has a sentence of its own, given only where a name has it: a remote member
// that did not answer in time, with another try; a name Quader did not get to in time, which counts as no late one and is offered no other
// try; settings to store first (Q-REPO-45760, Q-REPO-8360). Microseconds, no data.
func TestR_REPO_048_TheRefusalSaysWhyANameIsUnchecked(t *testing.T) {
	v, r := qname.Repo{Project: "it", Key: "all"}, Repository{rid: 1}
	sentences := map[ShadowAnswer]string{
		ShadowLate:    "did not answer in time for some of the names that are not checked; the change sent again in a moment",
		ShadowUnread:  "Quader did not get to all of the names in the time a change has for them",
		ShadowUnsaved: "Store those settings first, then send the rest of the change again",
	}
	for _, answer := range []ShadowAnswer{ShadowUnchecked, ShadowLate, ShadowUnread, ShadowUnsaved} {
		cands := []ShadowCandidate{{Virtual: Repository{Name: v}, Name: "acme-app", Remotes: []Repository{r}}}
		shadowed, unchecked, why := shadowLists(shadowFindings(cands, map[ShadowKey]ShadowAnswer{{Virtual: v, Remote: r.rid, Name: "acme-app"}: answer}))
		e, _ := errs.As(shadowingUnconfirmed(shadowScope{}, nil, shadowed, unchecked, why, "token"))
		if len(shadowed) != 0 || !slices.Equal(unchecked, []string{"acme-app"}) || (e.Extensions["uncheckedLate"] == 1) != (answer == ShadowLate) {
			t.Errorf("answer %d: shadowed %v, unchecked %v, %v late; want acme-app unchecked", answer, shadowed, unchecked, e.Extensions["uncheckedLate"])
		}
		for of, sentence := range sentences {
			if strings.Contains(e.Detail, sentence) != (of == answer) {
				t.Errorf("answer %d: the detail is %q, want the sentence of answer %d: %v", answer, e.Detail, of, of == answer)
			}
		}
	}
}

// TestR_REPO_048_ARemoteMemberIsAskedAsItIsStored: the upstream of a remote member is asked with the row that is stored, switched on, and
// not at all where the change moves its section remote, its format's settings or a credential, where it stores the member first, or where the
// member is stored disabled and the change does not enable it, which alone leaves its names unchecked without settings to store first
// (Q-REPO-8360). Microseconds, no data.
func TestR_REPO_048_ARemoteMemberIsAskedAsItIsStored(t *testing.T) {
	const url, settings = `{"url":"https://upstream.example.org/","authMode":"none"}`, `{"mirror":{"directories":["v3.25/main/x86_64"]}}`
	row := func(version int64, disabled, remote, apk, more string) Repository {
		t.Helper()
		r, err := Build(7, version, qname.Repo{Project: "it", Key: "apk-remote"}, Remote, "apk",
			[]byte(`{"disabled":`+disabled+`,"remote":`+remote+`,"apk":`+apk+more+`}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	off, on := row(3, "true", url, settings, ""), row(3, "false", url, settings, "")
	for what, c := range map[string]struct {
		stored, after Repository
		kept, enables bool
		unasked       ShadowAnswer // 0: asked
	}{
		"switched on alone":                             {off, row(4, "false", url, settings, ""), true, true, 0},
		"switched on with a setting no request reads":   {off, row(4, "false", url, settings, `,"description":"Alpine"`), true, true, 0},
		"a remote the change does not touch":            {on, on, true, false, 0},
		"a remote disabled beside the change":           {off, on, true, false, ShadowUnchecked},
		"the same settings written in another order":    {off, row(4, "false", `{"authMode":"none","url":"https://upstream.example.org/"}`, settings, ""), true, true, 0},
		"switched on with another address":              {off, row(4, "false", `{"url":"https://elsewhere.example.org/","authMode":"none"}`, settings, ""), true, true, ShadowUnsaved},
		"switched on with other settings of its format": {off, row(4, "false", url, `{}`, ""), true, true, ShadowUnsaved},
		"a credential replaced, or a member not stored": {off, row(4, "false", url, settings, ""), false, true, ShadowUnsaved},
	} {
		got := askedAsStored(c.stored, c.after, c.kept, c.enables)
		if (got.Row == nil) != (c.unasked != 0) || got.Unasked != c.unasked {
			t.Errorf("%s: asked %v, else answered %d; want %d", what, got.Row != nil, got.Unasked, c.unasked)
		}
		if row := got.Row; row != nil && (row.Disabled || row.Version != 3 || string(row.Config) != string(c.stored.Config)) {
			t.Errorf("%s: asked as version %d, disabled %v, with %s; want the stored row switched on", what, row.Version, row.Disabled, row.Config)
		}
	}
	if !off.Disabled {
		t.Error("the stored row itself was switched on")
	}
}
