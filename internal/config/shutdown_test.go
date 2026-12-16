package config

import (
	"testing"
	"time"
)

func loadWith(t *testing.T, env ...string) (*Loaded, error) {
	t.Helper()
	return Load(Options{Environ: servableEnv(env...), Command: CommandServe})
}

func TestShutdownBudget(t *testing.T) {
	t.Run("R-HA-011 an unset timeout is the grace period minus the drain delay minus 5 s", func(t *testing.T) {
		for _, c := range []struct {
			grace, drain string
			want         time.Duration
		}{
			{"300s", "15s", 280 * time.Second},
			{"120s", "5s", 110 * time.Second},
			{"45s", "30s", 10 * time.Second},
		} {
			// The handler timeout fits the shortest of the derived timeouts (R-API-017).
			l, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD="+c.grace, "QUADER_HEALTH_SHUTDOWN_DRAIN_DELAY="+c.drain, "QUADER_API_HANDLER_TIMEOUT=10s")
			if err != nil {
				t.Fatal(err)
			}
			if got := l.Config.Server.ShutdownTimeout; got != c.want {
				t.Errorf("grace %s drain %s: timeout %s, want %s", c.grace, c.drain, got, c.want)
			}
			if src := l.Sources["server.shutdown_timeout"].String(); src != "derived" {
				t.Errorf("source %q, want derived", src)
			}
		}
	})
	t.Run("R-ARCH-024 without a known grace period the timeout is 25 s", func(t *testing.T) {
		l, err := loadWith(t)
		if err != nil {
			t.Fatal(err)
		}
		if got := l.Config.Server.ShutdownTimeout; got != 25*time.Second {
			t.Fatalf("timeout %s", got)
		}
		if src := l.Sources["server.shutdown_timeout"].String(); src != "default" {
			t.Fatalf("source %q", src)
		}
	})
	t.Run("R-HA-011 an explicit timeout that fits the grace period is kept", func(t *testing.T) {
		l, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=120s", "QUADER_SERVER_SHUTDOWN_TIMEOUT=60s")
		if err != nil {
			t.Fatal(err)
		}
		if l.Config.Server.ShutdownTimeout != 60*time.Second || l.Sources["server.shutdown_timeout"].String() != "env" {
			t.Fatalf("%s %s", l.Config.Server.ShutdownTimeout, l.Sources["server.shutdown_timeout"])
		}
	})
	t.Run("R-HA-011 an explicit timeout that overruns the grace period is refused", func(t *testing.T) {
		// 110 s + 5 s drain + 5 s margin = 120 s fits; 111 s does not.
		if _, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=120s", "QUADER_SERVER_SHUTDOWN_TIMEOUT=110s"); err != nil {
			t.Fatalf("exact fit refused: %v", err)
		}
		_, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=120s", "QUADER_SERVER_SHUTDOWN_TIMEOUT=111s")
		if !hasIssue(err, "server.shutdown_timeout") {
			t.Fatalf("want an issue naming server.shutdown_timeout, got %v", err)
		}
	})
	t.Run("R-HA-011 a grace period that leaves no time after the drain is refused", func(t *testing.T) {
		_, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=10s", "QUADER_HEALTH_SHUTDOWN_DRAIN_DELAY=5s")
		if !hasIssue(err, "runtime.termination_grace_period") {
			t.Fatalf("got %v", err)
		}
	})
}

// TestR_API_017_TheHandlerTimeoutFitsTheShutdownTimeout: a role that serves /api/v1/ refuses an api.handler_timeout the drain's wait
// for in-flight requests cannot wait out, naming both keys, whether server.shutdown_timeout is set, derived from the grace period or
// its 25 s default where no grace period is announced; an equal bound fits to the millisecond, a role without the management API is not
// held (Q-API-581). Unit tier, the loader in memory.
func TestR_API_017_TheHandlerTimeoutFitsTheShutdownTimeout(t *testing.T) {
	refused := func(t *testing.T, err error) {
		t.Helper()
		if !hasIssue(err, "api.handler_timeout") || !hasIssue(err, "server.shutdown_timeout") {
			t.Fatalf("want an issue naming api.handler_timeout and server.shutdown_timeout, got %v", err)
		}
	}
	t.Run("an explicit shutdown timeout below the handler timeout is refused, an equal one fits", func(t *testing.T) {
		refused(t, func() error { _, err := loadWith(t, "QUADER_SERVER_SHUTDOWN_TIMEOUT=20s"); return err }())
		if _, err := loadWith(t, "QUADER_SERVER_SHUTDOWN_TIMEOUT=25s"); err != nil {
			t.Fatalf("an equal bound refused: %v", err)
		}
	})
	t.Run("a grace period that derives a shorter shutdown timeout is refused", func(t *testing.T) {
		// 35 s - 5 s drain - 5 s margin = 25 s fits the default 25 s; 34 s leaves 24 s.
		if _, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=35s"); err != nil {
			t.Fatalf("an exact fit refused: %v", err)
		}
		_, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=34s")
		refused(t, err)
		if !hasIssue(err, "runtime.termination_grace_period") {
			t.Fatalf("the derived timeout does not name its source: %v", err)
		}
	})
	t.Run("compose's 60 s grace period leaves room for a longer bound", func(t *testing.T) {
		// deploy/compose/compose.yaml: 60 s - 5 s - 5 s = 50 s.
		if _, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=60s", "QUADER_API_HANDLER_TIMEOUT=50s"); err != nil {
			t.Fatalf("compose's grace period refused a 50 s bound: %v", err)
		}
		refused(t, func() error {
			_, err := loadWith(t, "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD=60s", "QUADER_API_HANDLER_TIMEOUT=50001ms")
			return err
		}())
	})
	t.Run("without an announced grace period the 25 s default shutdown timeout holds the bound", func(t *testing.T) {
		if _, err := loadWith(t); err != nil {
			t.Fatalf("the defaults without a grace period: %v", err)
		}
		if _, err := loadWith(t, "QUADER_API_HANDLER_TIMEOUT=25000ms"); err != nil {
			t.Fatalf("an equal bound in milliseconds refused: %v", err)
		}
		_, err := loadWith(t, "QUADER_API_HANDLER_TIMEOUT=25001ms")
		refused(t, err)
		if !hasIssue(err, "runtime.termination_grace_period") {
			t.Fatalf("the default timeout does not name the missing grace period: %v", err)
		}
	})
	t.Run("a lower handler timeout fits a short shutdown timeout", func(t *testing.T) {
		if _, err := loadWith(t, "QUADER_SERVER_SHUTDOWN_TIMEOUT=5s", "QUADER_API_HANDLER_TIMEOUT=5s"); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a role without the management API is not held", func(t *testing.T) {
		if err := loadRole(t, "packages", "QUADER_SERVER_SHUTDOWN_TIMEOUT=5s"); err != nil {
			t.Fatalf("packages: %v", err)
		}
		if err := loadRole(t, "packages", "QUADER_API_HANDLER_TIMEOUT=60s"); err != nil {
			t.Fatalf("packages without a grace period: %v", err)
		}
		refused(t, loadRole(t, "api", "QUADER_SERVER_SHUTDOWN_TIMEOUT=5s"))
		refused(t, loadRole(t, "api", "QUADER_API_HANDLER_TIMEOUT=60s"))
	})
}

func TestForwardedHeaderKey(t *testing.T) {
	t.Run("R-ARCH-006 forwarded_header defaults to x-forwarded-for and takes forwarded", func(t *testing.T) {
		l, err := loadWith(t)
		if err != nil || l.Config.Server.ForwardedHeader != "x-forwarded-for" {
			t.Fatalf("%v %v", err, l)
		}
		l, err = loadWith(t, "QUADER_SERVER_FORWARDED_HEADER=forwarded")
		if err != nil || l.Config.Server.ForwardedHeader != "forwarded" {
			t.Fatalf("%v", err)
		}
		if _, err := loadWith(t, "QUADER_SERVER_FORWARDED_HEADER=x-real-ip"); !hasIssue(err, "server.forwarded_header") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-ARCH-006 a /0 prefix in trusted_proxies is refused", func(t *testing.T) {
		for _, p := range []string{"0.0.0.0/0", "::/0"} {
			_, err := loadWith(t, `QUADER_SERVER_TRUSTED_PROXIES=["`+p+`"]`)
			if !hasIssue(err, "server.trusted_proxies") {
				t.Errorf("%s: got %v", p, err)
			}
		}
		if _, err := loadWith(t, `QUADER_SERVER_TRUSTED_PROXIES=["10.0.0.0/8","2001:db8::/32"]`); err != nil {
			t.Fatal(err)
		}
	})
}

func TestWatchedLoopCadence(t *testing.T) {
	t.Run("R-ARCH-016 a schedule_tick at or above the watchdog timeout is refused naming both keys", func(t *testing.T) {
		_, err := loadWith(t, "QUADER_JOBS_SCHEDULE_TICK=3m", "QUADER_HEALTH_WATCHDOG_TIMEOUT=2m")
		if !hasIssue(err, "jobs.schedule_tick") || !hasIssue(err, "health.watchdog_timeout") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("R-OPS-001 the defaults pass", func(t *testing.T) {
		if _, err := loadWith(t); err != nil {
			t.Fatal(err)
		}
	})
}

func TestStorageCouplingAtLoad(t *testing.T) {
	t.Run("R-STOR-024 a GC hand-over delay not above lease_duration plus twice delete_settle is refused at load", func(t *testing.T) {
		_, err := loadWith(t, "QUADER_STORAGE_GC_HANDOVER_DELAY=1m", "QUADER_JOBS_LEASE_DURATION=2m")
		if !hasIssue(err, "storage.gc.handover_delay") {
			t.Fatalf("got %v", err)
		}
	})
}
