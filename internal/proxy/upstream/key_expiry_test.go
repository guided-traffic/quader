package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_DEB_020_R_RPM_017_TheEndOfARemotesKeysIsExported: the gauge holds the end of the last valid key of every enabled Debian and RPM remote
// that verifies its upstream with keys of its settings. A remote with a key without an end, one that accepts expired keys, a disabled one,
// one without keys and another format have no series. A key with a later end replaces the value, and a moved or disabled remote takes its
// series along; a list that fails keeps the last values. Keys of 1 KB made by the test, milliseconds.
func TestR_DEB_020_R_RPM_017_TheEndOfARemotesKeysIsExported(t *testing.T) {
	created := time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Second)
	key := func(days int) string {
		return openpgptest.PublicOf(t, "Archive", "keys@example.com", created, time.Duration(days)*24*time.Hour)
	}
	end := func(days int) float64 { return float64(created.Add(time.Duration(days) * 24 * time.Hour).Unix()) }
	soon, later, endless := key(10), key(400), key(0)
	remote := func(id int64, name, format string, member map[string]any) repository.Repository {
		config, err := json.Marshal(map[string]any{format: member})
		if err != nil {
			t.Fatal(err)
		}
		r := repo(id, name, 1)
		r.Format, r.Config, r.Lifecycle = format, config, repository.Active
		return r
	}
	off := remote(5, "off", "deb", map[string]any{"upstreamKeys": soon})
	off.Disabled = true
	repos := []repository.Repository{
		remote(1, "debian", "deb", map[string]any{"upstreamKeys": soon}),
		remote(2, "rocky", "rpm", map[string]any{"upstreamKeys": later + soon}),
		remote(3, "endless", "deb", map[string]any{"upstreamKeys": soon + endless}),
		remote(4, "archive", "rpm", map[string]any{"upstreamKeys": soon, "acceptExpiredKeys": true}),
		off,
		remote(6, "unverified", "deb", map[string]any{"upstreamKeys": nil}),
		remote(7, "npm", "npm", map[string]any{"upstreamKeys": soon}),
	}
	var failed error
	reg := prometheus.NewRegistry()
	x := NewKeyExpiry(listFunc(func(context.Context) ([]repository.Repository, error) { return repos, failed }), reg, slog.New(slog.DiscardHandler))
	check := func(when string, want map[string]float64) {
		t.Helper()
		x.Pass(t.Context())
		families, err := reg.Gather()
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]float64{}
		for _, f := range families {
			for _, m := range f.GetMetric() {
				got[m.GetLabel()[0].GetValue()+" "+m.GetLabel()[1].GetValue()] = m.GetGauge().GetValue()
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: the series %v, want %v", when, got, want)
		}
	}
	debian, rocky := "deb "+repos[0].Name.String(), "rpm "+repos[1].Name.String()
	check("at first", map[string]float64{debian: end(10), rocky: end(400)})

	repos[0] = remote(1, "debian", "deb", map[string]any{"upstreamKeys": soon + later})
	repos[0].Version = 2
	repos[1].Name.Key = "moved"
	check("after a key with a later end and a move", map[string]float64{debian: end(400), "rpm " + repos[1].Name.String(): end(400)})

	repos[1].Disabled = true
	check("after a remote was disabled", map[string]float64{debian: end(400)})
	failed = errors.New("down")
	check("while the list fails", map[string]float64{debian: end(400)})
}
