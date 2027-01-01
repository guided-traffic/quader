package guard

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/bastion/settings"
)

// builtIn sets the rig's flood figures to the built-in configuration's (Q-BAS-327), the Internet preset's of
// usage-and-limits.md R-LIM-046.
func builtIn(o *rigOptions) { o.Flood = settings.Builtin().Limits.Flood }

// command is one normal command of a client as the measurement of usage-and-limits.md Q-LIM-59 found it: its requests, spread
// evenly over the time they took, each a miss on a cold Bastion.
type command struct {
	name     string
	requests int
	in       time.Duration
	cred     Credentialed
}

// TestR_BAS_092_TheDefaultsHoldOneNormalCommandOfEveryClient: at the built-in figures, one normal command of each client of the
// measurement passes a cold Bastion from one address without a refusal, its requests and its misses alike, and so do two
// installs at once from one address and two signed-in restores in a row; an address that floods is still refused and blocked within seconds (R-BAS-035, R-BAS-037).
func TestR_BAS_092_TheDefaultsHoldOneNormalCommandOfEveryClient(t *testing.T) {
	for _, c := range []command{
		{"docker pull of an image of 40 layers, anonymous", 48, 280 * time.Millisecond, false},
		{"podman pull of an image of 40 layers, anonymous", 44, 480 * time.Millisecond, false},
		{"docker pull of an image of 40 layers", 48, 280 * time.Millisecond, true},
		{"npm ci of 475 packages", 475, 2500 * time.Millisecond, true},
		{"npm ci of 475 packages, anonymous", 475, 2500 * time.Millisecond, false},
		{"two npm ci of 475 packages at once, anonymous", 950, 2500 * time.Millisecond, false},
		{"ten pulls of 40 layers in a row, anonymous", 480, 3 * time.Second, false},
		// A dotnet restore of 1,000 packages from one address (developer/bastion.md, measured on 2026-12-04): 2,001 requests within a
		// second, each a miss on a cold Bastion.
		{"dotnet restore of 1,000 packages, anonymous", 2001, time.Second, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, 1, builtIn)
			step := c.in / time.Duration(c.requests)
			refused := 0
			for range c.requests {
				if !r.g.Request(ctx, "203.0.113.7", c.cred).Allowed || !r.g.Miss(ctx, "203.0.113.7", c.cred).Allowed {
					refused++
				}
				r.clk.advance(step)
			}
			if refused != 0 {
				t.Fatalf("%d of %d requests refused at the built-in figures %+v", refused, c.requests, r.flood)
			}
		})
	}
	t.Run("two signed-in dotnet restores of 1,000 packages, 14 s apart", func(t *testing.T) {
		// Each request goes out without the credential first, which the Bastion answers with its challenge, and then with it.
		r := newRig(t, 1, builtIn)
		for range 2 {
			for i := range 2001 {
				if v := r.g.Challenge(ctx, "203.0.113.7"); !v.Allowed {
					t.Fatalf("challenge %d refused: %+v", i+1, v)
				}
				if v := r.g.Request(ctx, "203.0.113.7", true); !v.Allowed {
					t.Fatalf("request %d with the credential refused: %+v", i+1, v)
				}
			}
			r.clk.advance(14 * time.Second)
		}
	})
	t.Run("an address that sends 1,000 anonymous requests a second is refused and blocked within ten seconds", func(t *testing.T) {
		r := newRig(t, 1, builtIn)
		admitted := 0
		for i := range 10_000 {
			if v := r.g.Blocked(ctx, "203.0.113.7"); !v.Allowed {
				if v.Reason != metrics.RefusedBlocked {
					t.Fatalf("refusal %+v", v)
				}
				t.Logf("blocked after %s, %d admitted", time.Duration(i)*time.Millisecond, admitted)
				return
			}
			if r.g.Request(ctx, "203.0.113.7", false).Allowed {
				admitted++
			}
			r.clk.advance(time.Millisecond)
		}
		t.Fatalf("not blocked within 10 s; %d admitted", admitted)
	})
}
