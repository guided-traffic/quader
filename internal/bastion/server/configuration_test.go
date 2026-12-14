package server

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
)

// TestR_BAS_093_ARestartDuringAnOutageAppliesTheStoredConfiguration: a replica stores the configuration it applied in its
// cache backend; restarted while the main installation cannot be reached it applies that one, the slots of the main
// installation's figures among it, before its first handshake (Q-BAS-327); a replica of an empty volume applies the built-in
// one and the built-in format table (Q-BAS-577). A cache volume of a few files, three starts.
func TestR_BAS_093_ARestartDuringAnOutageAppliesTheStoredConfiguration(t *testing.T) {
	main := maintest.New(t)
	main.SetConfiguration(func(c *iface.Configuration) {
		c.Revision = 31
		c.Limits.Slots = iface.Slots{MaxConcurrent: 12, AnonymousShare: 0.5, QueueTimeoutMillis: 700}
	})
	dir := t.TempDir()
	cfg := linkedConfig(main, dir, tokenFileFor(t, dir, main.NewToken()), "")
	first, logs := newLinked(t, cfg, nil)
	run(t, first, logs)
	eventually(t, 10*time.Second, "the main installation's configuration", func() bool {
		return strings.Contains(metricsBody(t, first), `quader_bastion_configuration_source{source="main"} 1`)
	})
	if err := first.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}

	main.SetDown(true)
	again, logs := newLinked(t, cfg, nil)
	run(t, again, logs)
	body := metricsBody(t, again)
	for _, want := range []string{
		`quader_bastion_configuration_source{source="stored"} 1`, "quader_bastion_configuration_revision 31",
		`quader_bastion_main_budget{class="authenticated"} 12`, `quader_bastion_main_budget{class="anonymous"} 6`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the restarted replica's metrics lack %q:\n%s", want, grepLines(body, "quader_bastion_configuration"))
		}
	}
	// The format table was stored with it: npm's 503 is npm's shape before the first handshake (R-BAS-095).
	if status, h, b := get(t, "http://"+again.ClientAddr().String()+"/api/npm/web/npm-all/lodash"); status != 503 ||
		h.Get("Content-Type") != "application/json" || !strings.Contains(b, `"code":"unavailable"`) {
		t.Errorf("the restarted replica's npm answer: %d %q %s", status, h.Get("Content-Type"), b)
	}

	empty := t.TempDir()
	fresh, logs := newLinked(t, linkedConfig(main, empty, tokenFileFor(t, empty, main.NewToken()), ""), nil)
	run(t, fresh, logs)
	if body := metricsBody(t, fresh); !strings.Contains(body, `quader_bastion_configuration_source{source="builtin"} 1`) ||
		!strings.Contains(body, `quader_bastion_main_budget{class="anonymous"} 16`) {
		t.Errorf("a replica of an empty volume:\n%s", grepLines(body, "quader_bastion_configuration"))
	}
	// It starts with the built-in format table of this release (Q-BAS-577): npm's 503 is npm's shape, and npm's bulk audit is a read
	// route with a body, unavailable while the main installation is, never refused as a write.
	if status, h, b := get(t, "http://"+fresh.ClientAddr().String()+"/api/npm/web/npm-all/lodash"); status != 503 ||
		h.Get("Content-Type") != "application/json" || !strings.Contains(b, `"code":"unavailable"`) {
		t.Errorf("a replica of an empty volume answers npm: %d %q %s", status, h.Get("Content-Type"), b)
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+fresh.ClientAddr().String()+"/api/npm/web/npm-all/-/npm/v1/security/advisories/bulk",
		strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "packages.example.com"
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 503 || !strings.Contains(string(b), `"code":"unavailable"`) {
		t.Errorf("a replica of an empty volume answers npm's bulk audit: %d %s", resp.StatusCode, b)
	}
}

// TestR_BAS_133_ARestartDuringAnOutageKeepsTheDisable: the disable is a member of the configuration a replica stores, so a replica
// restarted while the main installation cannot be reached is still disabled: quader_bastion_disabled{mode="hard"} is 1 and a package
// request is answered 503 before any handshake; its status reports the way. A cache volume of a few files, two starts.
func TestR_BAS_133_ARestartDuringAnOutageKeepsTheDisable(t *testing.T) {
	main := maintest.New(t)
	hard := iface.DisableHard
	main.SetConfiguration(func(c *iface.Configuration) {
		c.Revision = 41
		c.Disabled = &hard
	})
	dir := t.TempDir()
	cfg := linkedConfig(main, dir, tokenFileFor(t, dir, main.NewToken()), "")
	first, logs := newLinked(t, cfg, nil)
	run(t, first, logs)
	eventually(t, 10*time.Second, "the disable applied", func() bool {
		return strings.Contains(metricsBody(t, first), `quader_bastion_disabled{mode="hard"} 1`)
	})
	if err := first.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}

	main.SetDown(true)
	again, logs := newLinked(t, cfg, nil)
	run(t, again, logs)
	body := metricsBody(t, again)
	if !strings.Contains(body, `quader_bastion_configuration_source{source="stored"} 1`) || !strings.Contains(body, `quader_bastion_disabled{mode="hard"} 1`) {
		t.Fatalf("the restarted replica forgot the disable:\n%s", grepLines(body, "quader_bastion_disabled"))
	}
	if status, h, b := get(t, "http://"+again.ClientAddr().String()+"/api/npm/web/npm-all/lodash"); status != 503 ||
		h.Get("Retry-After") != "300" || !strings.Contains(b, `"code":"unavailable"`) {
		t.Errorf("the restarted replica's npm answer: %d %q %s", status, h.Get("Retry-After"), b)
	}
	if op := again.reporting.status().Operation; op.Disabled == nil || *op.Disabled != iface.DisableHard {
		t.Errorf("the status reports %+v, want hard", op)
	}
}
