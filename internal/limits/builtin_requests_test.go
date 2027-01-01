package limits

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
)

// command sends n requests of one caller at once and answers how many were admitted before the first refusal.
func (r *rig) command(addr string, n int) (int, error) {
	for i := range n {
		c := r.e.Begin(anonCaller(addr), qname.Repo{})
		st := r.e.Check(context.Background(), c, time.Time{}, nil)
		r.e.Finish(c)
		if st.Err != nil {
			return i, st.Err
		}
	}
	return n, nil
}

// TestR_LIM_010_AnonymousAndRestrictedHoldARestoreOfAThousandPackages: one dotnet restore of 1,000 packages sends 2,001 requests at once
// (R-BAS-092); the built-in Anonymous and Restricted admit each. The rig's clock stands still, no data.
func TestR_LIM_010_AnonymousAndRestrictedHoldARestoreOfAThousandPackages(t *testing.T) {
	for _, profile := range []string{ProfileAnonymous, ProfileRestricted} {
		t.Run(profile, func(t *testing.T) {
			r := newRig(t, ModeEnforce, BuiltinProfiles()[profile])
			if n, err := r.command("198.51.100.60", 2001); err != nil {
				t.Fatalf("request %d of 2,001 is refused: %v", n+1, err)
			}
		})
	}
}

// TestR_LIM_010_ALoopOfBuildsWithinTheRatePassesForAnHour: an address with the built-in Anonymous passes an npm ci of 475 packages every
// twelve seconds for an hour, 142,500 requests, from the edge of a window on: neither the rate's window of burst ÷ rate nor the hour
// refuses a part of one. Counters in memory, the rig's clock, no data.
func TestR_LIM_010_ALoopOfBuildsWithinTheRatePassesForAnHour(t *testing.T) {
	r := newRig(t, ModeEnforce, BuiltinProfiles()[ProfileAnonymous]) // 10:00:00 UTC, a boundary of the windows of 50 s and of an hour
	for round := range 300 {
		if n, err := r.command("198.51.100.61", 475); err != nil {
			t.Fatalf("command %d: request %d of 475 is refused: %v", round+1, n+1, err)
		}
		r.clk.add(12 * time.Second)
	}
}

// TestR_LIM_010_TheHourHoldsWhatTheRateAdmits: the requests an hour of Anonymous, Restricted and Standard are at least the rate for 3,600
// seconds, so a caller within its rate is not ended by the hour (Q-LIM-15190).
func TestR_LIM_010_TheHourHoldsWhatTheRateAdmits(t *testing.T) {
	for _, profile := range []string{ProfileAnonymous, ProfileRestricted, ProfileStandard} {
		f := BuiltinProfiles()[profile]
		if admits := f[RequestsPerSecond] * 3600; f[RequestsPerHour] < admits {
			t.Errorf("%s: %d requests an hour, its rate admits %d", profile, f[RequestsPerHour], admits)
		}
	}
}
