package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
)

func testConfig() config.Database {
	return config.Database{
		Host: "db.example", Port: 5432, Name: "quader", Schema: "quader",
		SSLMode: "verify-full", TargetSessionAttrs: "read-write", ConnectTimeout: 5 * time.Second,
		Pool:          config.DatabasePool{MaxConns: 20, MinConns: 2},
		LeasePoolSize: 4,
		Session: config.DatabaseSession{
			StatementTimeout: 30 * time.Second, LockTimeout: 5 * time.Second,
			IdleInTransactionSessionTimeout: 60 * time.Second, ClientConnectionCheckInterval: time.Second,
		},
		ServerKeepalive: config.DatabaseServerKeepalive{Idle: 60 * time.Second, Interval: 10 * time.Second, Count: 6},
		Retry:           config.DatabaseRetry{InitialBackoff: 100 * time.Millisecond, MaxBackoff: 2 * time.Second, MaxElapsed: 30 * time.Second},
		Preflight:       config.DatabasePreflight{ReservedConnections: 10},
		UsernameFile:    "/nonexistent/username",
	}
}

func TestApplicationName(t *testing.T) {
	t.Run("R-ARCH-019 the name is quader:<instance>:<class>", func(t *testing.T) {
		if got := ApplicationName("quader-web-7d9", "main"); got != "quader:quader-web-7d9:main" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("R-HA-015 a long instance is cut to 63 bytes and keeps its class", func(t *testing.T) {
		got := ApplicationName(strings.Repeat("p", 100), "lease")
		if len(got) != 63 || !strings.HasSuffix(got, ":lease") || !strings.HasPrefix(got, "quader:p") {
			t.Fatalf("got %q (%d)", got, len(got))
		}
	})
}

func TestRuntimeParams(t *testing.T) {
	c := testConfig()
	t.Run("R-HA-015 a direct connection sends every session parameter", func(t *testing.T) {
		p := runtimeParams(c, "pod", connKind{class: classMain})
		want := map[string]string{
			"application_name": "quader:pod:main", "TimeZone": "UTC", "statement_timeout": "30000",
			"lock_timeout": "5000", "idle_in_transaction_session_timeout": "60000", "client_connection_check_interval": "1000", "search_path": "quader",
			"tcp_keepalives_idle": "60", "tcp_keepalives_interval": "10", "tcp_keepalives_count": "6",
		}
		for k, v := range want {
			if p[k] != v {
				t.Errorf("%s = %q, want %q", k, p[k], v)
			}
		}
	})
	t.Run("R-HA-015 behind a transaction-mode pooler only application_name and TimeZone travel", func(t *testing.T) {
		p := runtimeParams(c, "pod", connKind{class: classMain, pooled: true})
		if len(p) != 2 || p["application_name"] == "" || p["TimeZone"] != "UTC" {
			t.Fatalf("params = %v", p)
		}
	})
	t.Run("R-HA-006 only the lease sessions end after the keepalive's bound without a statement", func(t *testing.T) {
		if p := runtimeParams(c, "pod", connKind{class: classLease}); p["idle_session_timeout"] != "120000" {
			t.Errorf("lease: idle_session_timeout = %q, want 120000 (60 s + 6 x 10 s)", p["idle_session_timeout"])
		}
		for _, class := range []string{classMain, classMigrate} {
			if p := runtimeParams(c, "pod", connKind{class: class}); p["idle_session_timeout"] != "" {
				t.Errorf("%s: idle_session_timeout = %q, want none", class, p["idle_session_timeout"])
			}
		}
		k := c.ServerKeepalive
		k.Idle, k.Interval, k.Count = 1500*time.Millisecond, 500*time.Millisecond, 3
		if got := ServerReleaseBound(k); got != 4*time.Second {
			t.Errorf("ServerReleaseBound in the server's whole seconds = %s, want 4s (1 + 3 x 1)", got)
		}
	})
	t.Run("R-HA-015 migrations run without a statement timeout", func(t *testing.T) {
		p := runtimeParams(c, "pod", connKind{class: classMigrate, noLimit: true})
		if p["statement_timeout"] != "0" || p["application_name"] != "quader:pod:migrate" {
			t.Fatalf("params = %v", p)
		}
	})
}

func TestEndpoints(t *testing.T) {
	c := testConfig()
	c.SessionHost, c.SessionPort = "pg-direct", 6543
	c.ControlHost, c.ControlName = "pooler-control", "quader_ctl"
	t.Run("R-ARCH-017 session connections use the session host and port", func(t *testing.T) {
		if e := sessionEndpoint(c); e.host != "pg-direct" || e.port != 6543 || e.name != "quader" {
			t.Fatalf("%+v", e)
		}
	})
	t.Run("R-ARCH-019 the control connection uses the control endpoint, empty keys fall back", func(t *testing.T) {
		if e := controlEndpoint(c); e.host != "pooler-control" || e.port != 5432 || e.name != "quader_ctl" {
			t.Fatalf("%+v", e)
		}
		if e := controlEndpoint(testConfig()); e != mainEndpoint(testConfig()) {
			t.Fatalf("%+v", e)
		}
	})
}

func TestExecMode(t *testing.T) {
	c := testConfig()
	t.Run("R-ARCH-019 direct and session-mode pools use cache_statement", func(t *testing.T) {
		if execMode(c, false) != pgx.QueryExecModeCacheStatement {
			t.Fatal("direct")
		}
		c.Pooler.Mode = "session"
		if execMode(c, false) != pgx.QueryExecModeCacheStatement {
			t.Fatal("session")
		}
	})
	t.Run("R-ARCH-019 a transaction-mode pooler gets the exec mode", func(t *testing.T) {
		c.Pooler.Mode = "transaction"
		if execMode(c, true) != pgx.QueryExecModeExec {
			t.Fatal("transaction")
		}
		// The session classes never go through the pooler.
		if execMode(c, false) != pgx.QueryExecModeCacheStatement {
			t.Fatal("session class")
		}
	})
}

func TestCheckConfig(t *testing.T) {
	c := testConfig()
	t.Run("R-ARCH-019 max_conns below 2 names the key", func(t *testing.T) {
		c := c
		c.Pool.MaxConns = 1
		if err := checkConfig(c); err == nil || !strings.Contains(err.Error(), "database.pool.max_conns") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-HA-015 an insecure ssl_mode needs allow_insecure", func(t *testing.T) {
		c := c
		c.SSLMode = "disable"
		if err := checkConfig(c); err == nil || !strings.Contains(err.Error(), "allow_insecure") {
			t.Fatalf("err = %v", err)
		}
		c.AllowInsecure = true
		if err := checkConfig(c); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-HA-015 require without a root certificate file needs allow_insecure", func(t *testing.T) {
		c := c
		c.SSLMode, c.SSLRootCertFile = "require", ""
		if err := checkConfig(c); err == nil || !strings.Contains(err.Error(), "ssl_root_cert_file") {
			t.Fatalf("err = %v", err)
		}
		c.SSLRootCertFile = "/etc/ssl/db-ca.pem"
		if err := checkConfig(c); err != nil {
			t.Fatalf("with a CA file: %v", err)
		}
		c.SSLRootCertFile, c.AllowInsecure = "", true
		if err := checkConfig(c); err != nil {
			t.Fatalf("with allow_insecure: %v", err)
		}
	})
	t.Run("R-HA-015 verify-ca without a root certificate file is refused, also with allow_insecure", func(t *testing.T) {
		c := c
		c.SSLMode, c.SSLRootCertFile, c.AllowInsecure = "verify-ca", "", true
		if err := checkConfig(c); err == nil || !strings.Contains(err.Error(), "ssl_root_cert_file") {
			t.Fatalf("err = %v", err)
		}
		c.SSLRootCertFile = "/etc/ssl/db-ca.pem"
		if err := checkConfig(c); err != nil {
			t.Fatalf("with a CA file: %v", err)
		}
	})
	t.Run("R-HA-058 a transaction-mode pooler needs a session host", func(t *testing.T) {
		c := c
		c.Pooler.Mode = "transaction"
		if err := checkConfig(c); err == nil || !strings.Contains(err.Error(), "session_host") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-HA-015 a schema name that is not a plain identifier is refused", func(t *testing.T) {
		c := c
		c.Schema = `tro"ve; drop`
		if err := checkConfig(c); err == nil || !strings.Contains(err.Error(), "database.schema") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestCredentialFiles(t *testing.T) {
	dir := t.TempDir()
	user, pw := filepath.Join(dir, "username"), filepath.Join(dir, "password")
	write := func(p, v string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := testConfig()
	c.UsernameFile, c.PasswordFile = user, pw
	write(user, "quader_app_a\n")
	write(pw, "s3cret\n")
	bc := beforeConnect(c, nil)

	t.Run("R-HA-015 user and password come from their files", func(t *testing.T) {
		cc := &pgx.ConnConfig{}
		if err := bc(context.Background(), cc); err != nil {
			t.Fatal(err)
		}
		if cc.User != "quader_app_a" || cc.Password != "s3cret" {
			t.Fatalf("user %q password %q", cc.User, cc.Password)
		}
	})
	t.Run("R-HA-017 the files are read again for every new connection", func(t *testing.T) {
		write(pw, "rotated\n")
		cc := &pgx.ConnConfig{}
		if err := bc(context.Background(), cc); err != nil {
			t.Fatal(err)
		}
		if cc.Password != "rotated" {
			t.Fatalf("password %q", cc.Password)
		}
	})
	t.Run("R-HA-015 a missing file names the key", func(t *testing.T) {
		c.PasswordFile = filepath.Join(dir, "missing")
		err := beforeConnect(c, nil)(context.Background(), &pgx.ConnConfig{})
		if err == nil || !strings.Contains(err.Error(), "database.password_file") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-HA-015 the connection string carries no credential", func(t *testing.T) {
		s := connString(c, mainEndpoint(c))
		if strings.Contains(s, "password") || strings.Contains(s, "user=") {
			t.Fatalf("connection string %q", s)
		}
	})
}

func TestConnectionBudget(t *testing.T) {
	t.Run("R-HA-016 the direct example of the requirement: 171", func(t *testing.T) {
		c := testConfig()
		c.Preflight.ReservedConnections = 10
		b := ConnectionBudget(c, 4, 3, 3) // web_max 4, worker_max 3, superuser_reserved_connections 3
		if b.Total != 171 {
			t.Fatalf("Total = %d (%+v)", b.Total, b)
		}
	})
	t.Run("R-HA-016 the pooled example of the requirement: 147", func(t *testing.T) {
		c := testConfig()
		c.Pooler = config.DatabasePooler{Mode: "transaction", ServerConnections: 100}
		c.Pool.MaxConns = 30
		b := ConnectionBudget(c, 16, 6, 3)
		if b.Total != 100+6*4+2+4+10+3 {
			t.Fatalf("Total = %d (%+v)", b.Total, b)
		}
	})
	t.Run("R-HA-016 a shortfall names the required and the available count", func(t *testing.T) {
		c := testConfig()
		c.Preflight.ExpectedWebReplicas, c.Preflight.ExpectedWorkerReplicas = 4, 3
		err := checkBudget(c, 100, 3, discardLogger())
		if err == nil || !strings.Contains(err.Error(), "171") || !strings.Contains(err.Error(), "100") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-HA-016 warn logs and continues", func(t *testing.T) {
		c := testConfig()
		c.Preflight.ConnectionBudget = "warn"
		c.Preflight.ExpectedWebReplicas, c.Preflight.ExpectedWorkerReplicas = 4, 3
		if err := checkBudget(c, 100, 3, discardLogger()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-HA-016 expected_serving_replicas counts like the deprecated expected_web_replicas, and only the old name warns", func(t *testing.T) {
		var out strings.Builder
		log := slog.New(slog.NewTextHandler(&out, nil))
		c := testConfig()
		c.Preflight.ExpectedServingReplicas, c.Preflight.ExpectedWorkerReplicas = 4, 3
		err := checkBudget(c, 100, 3, log)
		if err == nil || !strings.Contains(err.Error(), "171") {
			t.Fatalf("the new key: err = %v", err)
		}
		if strings.Contains(out.String(), "deprecated") {
			t.Errorf("the new key warned: %s", out.String())
		}
		c = testConfig()
		c.Preflight.ExpectedWebReplicas, c.Preflight.ExpectedWorkerReplicas = 4, 3
		out.Reset()
		err = checkBudget(c, 100, 3, log)
		if err == nil || !strings.Contains(err.Error(), "171") {
			t.Fatalf("the alias: err = %v", err)
		}
		if !strings.Contains(out.String(), "expected_web_replicas is deprecated") || !strings.Contains(out.String(), "level=WARN") {
			t.Errorf("the alias did not warn: %q", out.String())
		}
	})
	t.Run("R-HA-016 unset replica counts skip the check", func(t *testing.T) {
		if err := checkBudget(testConfig(), 10, 3, discardLogger()); err != nil {
			t.Fatal(err)
		}
	})
}

func TestClassify(t *testing.T) {
	pg := func(code string) error { return &pgconn.PgError{Code: code} }
	cases := []struct {
		name string
		err  error
		want retryKind
	}{
		{"serialization failure", pg("40001"), retrySerialization},
		{"deadlock", pg("40P01"), retrySerialization},
		{"R-ARCH-019 a decision a concurrent commit overtook", fmt.Errorf("pre-commit: %w", meta.ErrConcurrentChange), retrySerialization},
		{"admin shutdown", pg("57P01"), retryFailover},
		{"cannot connect now", pg("57P03"), retryFailover},
		{"read-only transaction after a switchover", pg("25006"), retryFailover},
		{"connection exception class", pg("08006"), retryFailover},
		{"R-HA-007 R-HA-058 a pooler instance that is shutting down", &pgconn.PgError{Code: "08P01", Message: "server shutting down"}, retryFailover},
		{"R-HA-007 R-HA-058 a pooler that cannot reach its server", &pgconn.PgError{Code: "08P01", Message: "pgbouncer cannot connect to server"}, retryFailover},
		{"a refused startup parameter is no outage", &pgconn.PgError{Code: "08P01", Message: "unsupported startup parameter: statement_timeout"}, retryNo},
		{"a pooler whose server connections cannot be made is an outage", &pgconn.PgError{Code: "08P01", Message: "server login has been failing, cached error: connect failed (server_login_retry)"}, retryFailover},
		{"R-HA-058 a pooler whose server died while it set the client's parameters", &pgconn.PgError{Code: "08P01", Message: "invalid server parameter"}, retryFailover},
		{"R-HA-058 a pooler whose server login failed while the client waited", &pgconn.PgError{Code: "28P01", Message: `password authentication failed for user "quader"`}, retryFailover},
		{"R-HA-058 a wrong password at connect is Quader's own", passwordRejectedAtConnect(t), retryNo},
		{"R-HA-058 a pooler that reloads its configuration refuses the login", refusedAtConnect(t, "08P01", "bouncer config error"), retryFailover},
		{"the same text on an established connection is no outage", &pgconn.PgError{Code: "08P01", Message: "bouncer config error"}, retryNo},
		{"unique violation is the caller's", pg("23505"), retryNo},
		{"statement timeout is not retried", pg("57014"), retryNo},
		{"io.EOF", io.EOF, retryFailover},
		{"a closed connection", &connClosedError{err: errors.New("x")}, retryFailover},
		{"a function's own io.EOF", fmt.Errorf("fill: %w", &functionError{err: io.EOF}), retryNo},
		{"a function's own refused connection", &functionError{err: syscall.ECONNREFUSED}, retryNo},
		{"a function's own error on a closed connection", &connClosedError{err: &functionError{err: io.EOF}}, retryFailover},
		{"an unknown error", errors.New("boom"), retryNo},
		{"an unknown commit outcome", &outcomeUnknownError{err: io.EOF}, retryNo},
	}
	for _, c := range cases {
		t.Run("R-HA-058 R-ARCH-019 "+c.name, func(t *testing.T) {
			if got := classify(c.err); got != c.want {
				t.Fatalf("classify = %d, want %d", got, c.want)
			}
		})
	}
}

// TestR_ARCH_019_JudgeAsksTheDriver: what an error of a transaction's function means depends on whether the driver has closed the connection.
func TestR_ARCH_019_JudgeAsksTheDriver(t *testing.T) {
	boom, shutdown := errors.New("boom"), &pgconn.PgError{Code: "57P01"}
	for _, c := range []struct {
		name             string
		err              error
		closed, wantLost bool
		want             retryKind
	}{
		{"no error", nil, false, false, retryNo},
		{"no error on a closed connection", nil, true, true, retryNo},
		{"the shape of a lost connection while the connection stands", io.ErrUnexpectedEOF, false, false, retryNo},
		{"a deadline of the function's own", context.DeadlineExceeded, false, false, retryNo},
		{"the shape of a lost connection on a closed one", io.ErrUnexpectedEOF, true, true, retryFailover},
		{"any error on a closed connection", boom, true, true, retryFailover},
		{"what the server says is no shape", shutdown, false, true, retryFailover},
		{"a serialization failure", pg40001(), false, false, retrySerialization},
		{"an unknown error", boom, false, false, retryNo},
	} {
		lost, err := judge(c.err, c.closed)
		if lost != c.wantLost || classify(err) != c.want || !errors.Is(err, c.err) {
			t.Errorf("%s: lost = %v, kind = %d, err = %v; want %v, %d and the cause", c.name, lost, classify(err), err, c.wantLost, c.want)
		}
	}
}

func TestRetrier(t *testing.T) {
	cfg := config.DatabaseRetry{InitialBackoff: 100 * time.Millisecond, MaxBackoff: 400 * time.Millisecond, MaxElapsed: time.Second}
	newR := func() (*retrier, *time.Duration) {
		var slept time.Duration
		now := time.Unix(0, 0)
		r := retrier{
			cfg:   cfg,
			sleep: func(_ context.Context, d time.Duration) error { slept += d; now = now.Add(d); return nil },
			now:   func() time.Time { return now },
		}
		return &r, &slept
	}
	const contended = "Other changes of the same data were being stored at the same time. This change was not stored; send the request again."
	for _, c := range []struct {
		name, detail string
		err          error
	}{
		{"a serialization failure", contended, pg40001()},
		{"an overtaken decision", contended, fmt.Errorf("pre-commit: %w", meta.ErrConcurrentChange)},
		{
			"a deadlock a caller made an internal error", contended,
			errs.E(errs.Internal, errs.CodeInternal, "The request failed.", errs.WithCause(&pgconn.PgError{Code: "40P01"})),
		},
		{
			"an overtaken decision with a sentence of its own", "The list was changed; try again.",
			errs.E(errs.Unavailable, errs.CodeUnavailable, "The list was changed; try again.", errs.WithRetryAfter(time.Second), errs.WithCause(meta.ErrConcurrentChange)),
		},
	} {
		t.Run("R-ARCH-019 "+c.name+" is repeated three times, then answers that the request can be sent again", func(t *testing.T) {
			r, _ := newR()
			calls := 0
			err := r.do(context.Background(), func() error { calls++; return c.err })
			if calls != 4 || classify(err) != retrySerialization || !errors.Is(err, c.err) {
				t.Fatalf("calls = %d, err = %v", calls, err)
			}
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.Unavailable || e.Code != errs.CodeUnavailable || e.Detail != c.detail || e.RetryAfter != time.Second {
				t.Fatalf("err = %#v, want 503 unavailable with a Retry-After of a second and the detail %q", err, c.detail)
			}
		})
	}
	t.Run("R-ARCH-019 a retry that succeeds returns nil", func(t *testing.T) {
		r, _ := newR()
		calls := 0
		err := r.do(context.Background(), func() error {
			calls++
			if calls < 3 {
				return pg40001()
			}
			return nil
		})
		if err != nil || calls != 3 {
			t.Fatalf("calls = %d, err = %v", calls, err)
		}
	})
	t.Run("R-HA-015 failover errors are retried within retry.max_elapsed, then become 503", func(t *testing.T) {
		r, slept := newR()
		calls := 0
		err := r.do(context.Background(), func() error { calls++; return io.EOF })
		if !IsUnavailable(err) {
			t.Fatalf("err = %v", err)
		}
		if *slept > cfg.MaxElapsed || calls < 3 {
			t.Fatalf("slept %s in %d calls", *slept, calls)
		}
	})
	t.Run("R-ARCH-019 an error that is not retryable returns at once", func(t *testing.T) {
		r, _ := newR()
		calls := 0
		want := errors.New("constraint")
		if err := r.do(context.Background(), func() error { calls++; return want }); !errors.Is(err, want) || calls != 1 {
			t.Fatalf("calls = %d, err = %v", calls, err)
		}
	})
	t.Run("R-ARCH-019 a commit with an unknown outcome is never repeated", func(t *testing.T) {
		r, _ := newR()
		calls := 0
		err := r.do(context.Background(), func() error { calls++; return &outcomeUnknownError{err: io.EOF} })
		if calls != 1 || !IsUnavailable(err) {
			t.Fatalf("calls = %d, err = %v", calls, err)
		}
	})
	t.Run("R-ARCH-019 a cancelled context stops the retries", func(t *testing.T) {
		r, _ := newR()
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		err := r.do(ctx, func() error { calls++; cancel(); return io.EOF })
		if calls != 1 || err == nil {
			t.Fatalf("calls = %d, err = %v", calls, err)
		}
	})
}

func pg40001() error { return &pgconn.PgError{Code: "40001"} }

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// passwordRejectedAtConnect is the error pgconn returns when the server refuses the password during authentication.
func passwordRejectedAtConnect(t *testing.T) error {
	t.Helper()
	return refusedAtConnect(t, "28P01", `password authentication failed for user "quader"`)
}

// refusedAtConnect is the error pgconn returns from a backend that answers the startup message with FATAL code and message,
// so the error has the shape it has in production (a *pgconn.ConnectError around the *pgconn.PgError), which no struct
// literal can build (the field is unexported).
func refusedAtConnect(t *testing.T, code, message string) error {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		be := pgproto3.NewBackend(c, c)
		for {
			m, err := be.ReceiveStartupMessage()
			if err != nil {
				return
			}
			if _, ok := m.(*pgproto3.SSLRequest); ok {
				_, _ = c.Write([]byte{'N'})
				continue
			}
			break
		}
		be.Send(&pgproto3.ErrorResponse{Severity: "FATAL", Code: code, Message: message})
		_ = be.Flush()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgconn.Connect(ctx, fmt.Sprintf("postgres://quader:wrong@%s/quader?sslmode=disable", ln.Addr()))
	if err == nil {
		_ = conn.Close(ctx)
		t.Fatal("the fake backend accepted the connection")
	}
	var ce *pgconn.ConnectError
	var pe *pgconn.PgError
	if !errors.As(err, &ce) || !errors.As(err, &pe) || pe.Code != code {
		t.Fatalf("not a ConnectError around %s: %v", code, err)
	}
	return err
}
