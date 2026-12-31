package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/observability/health"
)

func TestStandingWarnings(t *testing.T) {
	t.Run("R-OPS-005 an unset base_url warns at start", func(t *testing.T) {
		h := start(t, "web", map[string]string{"QUADER_SERVER_BASE_URL": ""})
		if !strings.Contains(h.logs.String(), "server.base_url is not set") {
			t.Fatalf("no warning at start:\n%s", h.logs.String())
		}
	})
	t.Run("R-OPS-005 a configured base_url does not warn", func(t *testing.T) {
		h := start(t, "web", nil)
		if strings.Contains(h.logs.String(), "server.base_url is not set") {
			t.Fatalf("warned although base_url is set:\n%s", h.logs.String())
		}
	})
	t.Run("R-OPS-005 the warnings repeat on the interval", func(t *testing.T) {
		h := start(t, "web", map[string]string{"QUADER_SERVER_BASE_URL": ""})
		before := strings.Count(h.logs.String(), "server.base_url is not set")
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { h.app.warnLoop(ctx, 20*time.Millisecond); close(done) }()
		// The loop repeats every 20 ms; how many repeats a given stretch of wall-clock time holds
		// depends on the scheduler, so wait for the third one instead of sleeping for a fixed time.
		var after int
		for end := time.Now().Add(startGuard); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			after = strings.Count(h.logs.String(), "server.base_url is not set")
			if after >= before+3 {
				break
			}
		}
		cancel()
		<-done
		if after < before+3 {
			t.Fatalf("base_url warning count %d -> %d, want at least 3 repeats", before, after)
		}
	})

	t.Run("R-OPS-005 a worker does not warn about the client origin", func(t *testing.T) {
		h := start(t, "worker", map[string]string{"QUADER_SERVER_BASE_URL": ""})
		if strings.Contains(h.logs.String(), "server.base_url is not set") {
			t.Fatalf("a worker has no client listener:\n%s", h.logs.String())
		}
	})
}

// TestR_EP_005_AnEndpointWhoseLinksOpenNothingWarnsAtTheStart: only the default endpoint serves the web interface, so without ui there no
// link of a further endpoint opens, and the start says so for each one that names a page.
func TestR_EP_005_AnEndpointWhoseLinksOpenNothingWarnsAtTheStart(t *testing.T) {
	const withoutUI = `"default":{"surface":["packages","api"]}`
	further := func(name, more string) string {
		return fmt.Sprintf(`%q:{"listen":%q,"base_url":"https://%s.example.com"%s}`, name, anyPort, name, more)
	}
	for _, c := range []struct {
		name, role string
		endpoints  []string
		want       []string
	}{
		{"ui_base_url unset", "web", []string{withoutUI, further("customers", "")}, []string{"customers"}},
		{"an address of its own", "web", []string{withoutUI, further("customers", `,"ui_base_url":"https://web.example.com"`)}, []string{"customers"}},
		{"a process of the role packages", "packages", []string{withoutUI, further("customers", "")}, []string{"customers"}},
		{"one of two names no page", "web", []string{withoutUI, further("customers", ""), further("partners", `,"ui_base_url":""`)}, []string{"customers"}},
		{"no link", "web", []string{withoutUI, further("customers", `,"ui_base_url":""`)}, nil},
		{"ui on the default endpoint", "web", []string{further("customers", "")}, nil},
		{"ui on the default endpoint, the role packages", "packages", []string{further("customers", "")}, nil},
		{"no further endpoint", "web", []string{withoutUI}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			env := baseEnv(t, map[string]string{"QUADER_SERVER_ENDPOINTS": "{" + strings.Join(c.endpoints, ",") + "}"})
			logs := &syncBuffer{}
			a, err := New(Options{Loaded: loadCfg(t, c.role, env), Role: c.role, Environ: env, LogWriter: logs, SkipInfrastructure: true})
			if err != nil {
				t.Fatal(err)
			}
			if err := a.planEndpoints(); err != nil {
				t.Fatal(err)
			}
			var got []string
			for line := range strings.Lines(logs.String()) {
				if !strings.Contains(line, "the links of this endpoint name a page of the web interface") {
					continue
				}
				var entry struct{ Level, Endpoint string }
				if err := json.Unmarshal([]byte(line), &entry); err != nil || entry.Level != "WARN" {
					t.Errorf("the line %s: %v", line, err)
				}
				got = append(got, entry.Endpoint)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("warned about %v, want %v", got, c.want)
			}
		})
	}
}

func TestValkeyReasonCodes(t *testing.T) {
	reasonOf := func(err error) string {
		var r interface{ HealthReason() string }
		if !errors.As(err, &r) {
			return "<none>"
		}
		return r.HealthReason()
	}
	t.Run("R-OPS-001 /readyz shows the client's own code, from the fixed vocabulary, never the text with addresses", func(t *testing.T) {
		for _, code := range kv.ReasonCodes() {
			st := kv.ValkeyStatus{ReasonCode: code, DegradedReason: "not connected: dial tcp 10.1.2.3:6379: i/o timeout"}
			err := valkeyCheck(nil, st)
			if got := reasonOf(err); got != string(code) {
				t.Errorf("%s -> %q", code, got)
			}
			if health.IsConfigError(err) {
				t.Errorf("%s without a start-up error is a config error", code)
			}
			if strings.ContainsAny(reasonOf(err), ".: ") {
				t.Errorf("%s: the reason is not a code", code)
			}
		}
	})
	t.Run("R-OPS-001 an available client passes", func(t *testing.T) {
		if err := valkeyCheck(nil, kv.ValkeyStatus{Available: true}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-OPS-001 R-HA-056 a start-up error with a rejected credential shows auth_failed and holds back readiness", func(t *testing.T) {
		st := kv.ValkeyStatus{ReasonCode: kv.ReasonAuthFailed, DegradedReason: "not connected: WRONGPASS"}
		err := valkeyCheck(errors.New("WRONGPASS for 10.1.2.3:6379"), st)
		if !health.IsConfigError(err) || reasonOf(err) != "auth_failed" {
			t.Fatalf("config error = %v, reason = %q", health.IsConfigError(err), reasonOf(err))
		}
	})
	t.Run("R-OPS-001 a start-up error without a code falls back to config_error", func(t *testing.T) {
		err := valkeyCheck(errors.New("bad"), kv.ValkeyStatus{})
		if reasonOf(err) != "config_error" {
			t.Fatalf("reason = %q", reasonOf(err))
		}
	})
}
