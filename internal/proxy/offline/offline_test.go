package offline

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_REPO_031_EitherSwitchPutsEveryRemoteOffline: the mode is on while the configuration's key or the runtime switch is; a nil
// switch (a replica built without one) is off.
func TestR_REPO_031_EitherSwitchPutsEveryRemoteOffline(t *testing.T) {
	for _, c := range []struct {
		configured, runtime, want bool
	}{
		{false, false, false},
		{false, true, true},
		{true, false, true},
		{true, true, true},
	} {
		s := New(Options{Configured: c.configured})
		s.apply(c.runtime)
		if got := s.On(); got != c.want {
			t.Errorf("configured %v, runtime %v: On() = %v, want %v", c.configured, c.runtime, got, c.want)
		}
		if s.Configured() != c.configured || s.Runtime() != c.runtime {
			t.Errorf("configured %v, runtime %v: the parts read %v, %v", c.configured, c.runtime, s.Configured(), s.Runtime())
		}
	}
	var none *Switch
	if none.On() || none.Configured() {
		t.Error("a nil switch is on")
	}
}

// TestR_REPO_031_TheSwitchsEpochEndsWhenItTakesHold: the epoch a fetch runs under ends, with ErrSwitchedOn, the moment the switch takes
// hold on the replica; one taken while it is on has ended already, and switching off begins a new one that a later switch-on ends
// again. Under the configuration's key no epoch is live; a nil switch's never ends (Q-REPO-606).
func TestR_REPO_031_TheSwitchsEpochEndsWhenItTakesHold(t *testing.T) {
	s := New(Options{})
	first := s.Cut()
	if first.Err() != nil {
		t.Fatal("the epoch of a switch that is off has ended")
	}
	s.apply(true)
	if !errors.Is(context.Cause(first), ErrSwitchedOn) || !errors.Is(context.Cause(s.Cut()), ErrSwitchedOn) {
		t.Fatalf("after switching on: the running epoch ends with %v, a new one with %v", context.Cause(first), context.Cause(s.Cut()))
	}
	s.apply(true) // a reload that finds the switch on changes nothing
	s.apply(false)
	second := s.Cut()
	if second.Err() != nil || second == first {
		t.Fatal("switching off did not begin a new epoch")
	}
	s.apply(true)
	if second.Err() == nil {
		t.Fatal("switching on again did not end the second epoch")
	}
	configured := New(Options{Configured: true})
	configured.apply(false)
	if configured.Cut().Err() == nil {
		t.Error("an epoch is live under proxy.global_offline")
	}
	var none *Switch
	if none.Cut().Err() != nil || none.Cut().Done() != nil {
		t.Error("a nil switch's epoch ends")
	}
}

// TestR_REPO_031_TheConfigurationWins: switching the runtime switch off while proxy.global_offline is on answers 409
// offline_by_configuration before anything is read; switching on is taken, and so is anything without the key. A reason longer than
// 500 characters is 422 out_of_range at /reason (Q-REPO-577).
func TestR_REPO_031_TheConfigurationWins(t *testing.T) {
	configured := New(Options{Configured: true})
	err := configured.Check(Input{Enabled: false, Revision: errs.AnyRevision})
	if e, ok := errs.As(err); !ok || e.Kind != errs.Conflict || e.Code != errs.CodeOfflineByConfiguration {
		t.Fatalf("switching off under the configuration: %v, want 409 offline_by_configuration", err)
	}
	if err := configured.Check(Input{Enabled: true, Reason: "incident"}); err != nil {
		t.Errorf("switching on under the configuration: %v", err)
	}
	plain := New(Options{})
	if err := plain.Check(Input{Enabled: false}); err != nil {
		t.Errorf("switching off without the configuration: %v", err)
	}
	if err := plain.Check(Input{Enabled: true, Reason: strings.Repeat("ü", MaxReasonRunes)}); err != nil {
		t.Errorf("a reason of %d characters: %v", MaxReasonRunes, err)
	}
	err = plain.Check(Input{Enabled: true, Reason: strings.Repeat("a", MaxReasonRunes+1)})
	if e, ok := errs.As(err); !ok || len(e.Fields) != 1 || e.Fields[0].Pointer != "/reason" || e.Fields[0].Rule() != errs.FieldOutOfRange.String() {
		t.Errorf("a reason of %d characters: %v, want out_of_range at /reason", MaxReasonRunes+1, err)
	}
}

// TestR_REPO_031_ANoteOfTheSwitchIsToldFromARepositorysState: the change area upstream_state carries both; the remote engine's state
// cache leaves a note of the switch alone, and the switch reloads on its own notes only.
func TestR_REPO_031_ANoteOfTheSwitchIsToldFromARepositorysState(t *testing.T) {
	for payload, want := range map[string]bool{`{"offline":true}`: true, `{"offline":false}`: true, `{"r":42}`: false, `{}`: false, `[]`: false} {
		if got := IsSwitchChange(json.RawMessage(payload)); got != want {
			t.Errorf("IsSwitchChange(%s) = %v, want %v", payload, got, want)
		}
	}
}

// TestR_REPO_031_TheReplayRefusesAnEntryThatDidNotSwitchOn: the journal's replay takes only an entry that switched the mode on
// (Q-REPO-578); anything else is malformed and changes nothing, before the database is touched.
func TestR_REPO_031_TheReplayRefusesAnEntryThatDidNotSwitchOn(t *testing.T) {
	if h, ok := journal.HandlerFor(audit.EventProxyGlobalOfflineChanged); !ok || h.Domain != "proxy" {
		t.Fatalf("no replay handler of %s: %+v", audit.EventProxyGlobalOfflineChanged, h)
	}
	for _, entry := range []string{`{"enabled":false,"reason":""}`, `{"reason":"x"}`, `{"enabled":true,"reason":"` + strings.Repeat("a", MaxReasonRunes+1) + `"}`} {
		o := journal.NewObject(journal.OutboxRow{ID: "0193b0a0-0000-7000-8000-000000000001", At: time.Unix(0, 0), Event: audit.EventProxyGlobalOfflineChanged, Entry: json.RawMessage(entry)})
		res, err := replaySwitchOn(t.Context(), nil, journal.Env{}, o)
		if err != nil || res.Outcome != journal.Skipped {
			t.Errorf("%s: %+v, %v; want skipped as malformed", entry, res, err)
		}
	}
}

// TestR_OPS_024_AHoldEndsTheEpochAsTheSwitchDoes: read-only maintenance without cache filling holds the epoch: holding ends the running
// one with ErrHeld, releasing begins a new one, and a release while the switch is on leaves the epoch ended; Hold reports a change
// once, and a nil switch has nothing to hold (Q-OPS-495). Unit tier, milliseconds, no data.
func TestR_OPS_024_AHoldEndsTheEpochAsTheSwitchDoes(t *testing.T) {
	s := New(Options{})
	first := s.Cut()
	if !s.Hold(true) || s.Hold(true) {
		t.Fatal("Hold does not report the change once")
	}
	if !errors.Is(context.Cause(first), ErrHeld) || s.Cut().Err() == nil {
		t.Fatalf("after the hold: the running epoch ends with %v, a new one is live: %v", context.Cause(first), s.Cut().Err() == nil)
	}
	if s.On() {
		t.Error("a hold puts the global offline mode on")
	}
	s.Hold(false)
	second := s.Cut()
	if second.Err() != nil {
		t.Fatal("releasing the hold did not begin a new epoch")
	}
	s.Hold(true)
	s.apply(true)
	s.Hold(false)
	if s.Cut().Err() == nil {
		t.Error("releasing the hold while the switch is on begins an epoch")
	}
	s.apply(false)
	if s.Cut().Err() != nil {
		t.Error("switching off with no hold begins no epoch")
	}
	var none *Switch
	if none.Hold(true) {
		t.Error("a nil switch reports a hold")
	}
}
