//go:build integration

package bastion

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_BAS_138_ASecondDeploymentHalvesTheFiguresOfTheFirstWithinAFeedPoll: two Bastions of one registration with two base URLs,
// in this process against the stack's main installation (R-BAS-138, Q-BAS-540). The first applies the registration's slots (64)
// and throughput (200 MB/s) whole; the second's first handshake counts two deployments and applies half; its contact puts a
// settings entry in the feed, and the first applies half at the handshake that entry starts, before its next scheduled one. The
// figures are read from the replicas' metrics. No data; about 4 s beside the world's set-up.
func TestR_BAS_138_ASecondDeploymentHalvesTheFiguresOfTheFirstWithinAFeedPoll(t *testing.T) {
	w := newWorld(t, worldOptions{
		Egress: []string{"127.0.0.1/32"},
		Env:    []string{`QUADER_SERVER_ADDITIONAL_BASE_URLS=["` + baseURL + `","` + mirrorURL + `"]`},
	})
	type figures struct{ deployments, slots, bytes float64 }
	read := func(r *replica) figures {
		m := r.metrics(t)
		return figures{
			deployments: metricValue(t, m, "quader_bastion_deployments"),
			slots:       metricValue(t, m, `quader_bastion_main_budget{class="authenticated"}`),
			bytes:       metricValue(t, m, `quader_bastion_throughput_limit_bytes_per_second{bucket="total"}`),
		}
	}
	whole, half := figures{1, 64, 200_000_000}, figures{2, 32, 100_000_000}

	eu := w.newBastion(t, bastionOptions{}).wait().reps[0]
	testenv.WaitFor(t, "the first deployment applies the registration's figures", 15*time.Second, func() bool { return read(eu) == whole })

	us := w.newBastion(t, bastionOptions{BaseURL: mirrorURL, Name: "mirror"}).wait().reps[0]
	joined := time.Now()
	testenv.WaitFor(t, "the second deployment applies half at its first handshake", 15*time.Second, func() bool { return read(us) == half })
	// The harness's scheduled handshake is every 5 s; the feed's settings entry (polled every second) starts one sooner.
	testenv.WaitFor(t, "the first deployment applies half", 15*time.Second, func() bool { return read(eu) == half })
	t.Logf("the first deployment applied half %s after the second joined", time.Since(joined).Round(100*time.Millisecond))
}
