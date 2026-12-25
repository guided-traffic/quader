package v1

import (
	"testing"
	"time"

	gen "github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/buildinfo"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/releasecheck"
	"github.com/guided-traffic/quader/internal/sysstate"
)

// TestR_OPS_1080_TheStatesOfTheReleaseCheck: each state with what it answers beside it.
func TestR_OPS_1080_TheStatesOfTheReleaseCheck(t *testing.T) {
	at := time.Date(2026, 12, 25, 8, 38, 2, 0, time.UTC)
	found := func(v string) releasecheck.Result {
		return releasecheck.Result{CheckedAt: at, By: "v0.399.10", Newest: releasecheck.Release{Version: v, At: at.Add(-time.Hour)}}
	}
	failed := func(r releasecheck.Result, reason string, status int) releasecheck.Result {
		r.Reason, r.Status = reason, status
		return r
	}
	for name, c := range map[string]struct {
		off     bool
		running string
		result  releasecheck.Result
		state   gen.ReleaseCheckState
		newest  string
		reason  string
		status  int
	}{
		"off, whatever was found before":           {off: true, running: "v0.399.10", result: found("v0.400.0"), state: gen.ReleaseCheckStateOff},
		"not looked up yet":                        {running: "v0.399.10", state: gen.ReleaseCheckStatePending},
		"the newest":                               {running: "v0.400.0", result: found("v0.400.0"), state: gen.ReleaseCheckStateNewest, newest: "v0.400.0"},
		"a newer one":                              {running: "v0.399.10", result: found("v0.400.0"), state: gen.ReleaseCheckStateUpdateAvailable, newest: "v0.400.0"},
		"ahead of the index":                       {running: "v0.401.0", result: found("v0.400.0"), state: gen.ReleaseCheckStateAhead, newest: "v0.400.0"},
		"a build that is no release":               {running: "dev", result: found("v0.400.0"), state: gen.ReleaseCheckStateDevelopment, newest: "v0.400.0"},
		"failed, with what an earlier check found": {running: "v0.399.10", result: failed(found("v0.400.0"), outbound.ReasonRequestFailed, 0), state: gen.ReleaseCheckStateFailed, newest: "v0.400.0", reason: outbound.ReasonRequestFailed},
		"failed from the start": {
			running: "v0.399.10", result: failed(releasecheck.Result{CheckedAt: at}, releasecheck.ReasonStatus, 404),
			state: gen.ReleaseCheckStateFailed, reason: releasecheck.ReasonStatus, status: 404,
		},
	} {
		t.Run(name, func(t *testing.T) {
			v := releaseCheckView(sysstate.ReleaseCheck{Enabled: !c.off, Result: c.result},
				buildinfo.Info{Version: c.running, Commit: "4f1c2a9e", Date: "2026-12-24T18:02:11Z"})
			if v.State != c.state || v.Enabled == c.off || v.Running.Version != c.running || v.Running.BuiltAt == nil {
				t.Errorf("%+v", v)
			}
			switch {
			case c.newest == "" && v.Newest != nil:
				t.Errorf("newest %+v", *v.Newest)
			case c.newest != "" && (v.Newest == nil || v.Newest.Version != c.newest || v.Newest.ReleasedAt == nil ||
				v.Newest.NotesUrl != "https://github.com/guided-traffic/quader/releases/tag/"+c.newest):
				t.Errorf("newest %+v", v.Newest)
			}
			if (c.reason == "") != (v.Reason == nil) || (v.Reason != nil && *v.Reason != c.reason) ||
				(c.status == 0) != (v.HttpStatus == nil) || (v.HttpStatus != nil && *v.HttpStatus != c.status) {
				t.Errorf("reason %v, status %v", v.Reason, v.HttpStatus)
			}
			if (v.CheckedAt == nil) != (c.off || c.result.CheckedAt.IsZero()) {
				t.Errorf("checked at %v", v.CheckedAt)
			}
		})
	}
	if v := releaseCheckView(sysstate.ReleaseCheck{Enabled: true}, buildinfo.Info{Version: "dev"}); v.Running.BuiltAt != nil {
		t.Errorf("a build without a date has %v", v.Running.BuiltAt)
	}
}
