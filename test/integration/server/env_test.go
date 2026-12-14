//go:build integration

package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/valkey-io/valkey-go"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// install is one quader installation on the stack: its own database, its own
// Valkey key prefix and key ring files.
type install struct {
	env   []string // QUADER_* settings shared by every replica
	db    string
	conn  *pgx.Conn // admin connection to the installation's database
	admin string    // a PAT (settings:read) of a user bound to the role admin, seeded before the first replica starts
}

func write(t testing.TB, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// freeAddr returns a loopback address nothing listens on and that no earlier call of this process returned (testenv.FreeAddr).
func freeAddr(t testing.TB) string { return testenv.FreeAddr(t) }

// newInstall creates a fresh database and the settings that point a replica at the stack.
func newInstall(t *testing.T) *install {
	t.Helper()
	host, port := testenv.Get(t, "QUADER_TEST_PG_HOST"), testenv.Get(t, "QUADER_TEST_PG_PORT")
	user, pass := testenv.Get(t, "QUADER_TEST_PG_USER"), testenv.Get(t, "QUADER_TEST_PG_PASSWORD")
	adminDSN := testenv.PgDSN(t, "postgres")
	ctx := context.Background()
	maint, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect to PostgreSQL: %v", err)
	}
	var b [5]byte
	_, _ = rand.Read(b[:])
	name := "quader_srv_" + hex.EncodeToString(b[:])
	if _, err := maint.Exec(ctx, "CREATE DATABASE "+name+" "+testenv.NewDatabase); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = maint.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_ = maint.Close(context.Background())
	})
	conn, err := pgx.Connect(ctx, testenv.PgDSN(t, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })

	vk := testenv.ValkeyConfig(t)
	dir := t.TempDir()
	var sentinels []string
	for _, s := range vk.Sentinels {
		sentinels = append(sentinels, strconv.Quote(s))
	}
	key := write(t, dir, "2026-10.key", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{42}, 32)))
	// A prefix of the installation's own: the location's marker names one installation, and every install here is a new
	// one (R-STOR-051).
	prefix := "it-srv/" + name
	testenv.RemoveObjectsAtCleanup(t, testenv.S3Config(t).BlobsBucket, prefix)
	env := []string{
		"QUADER_DATABASE_HOST=" + host, "QUADER_DATABASE_PORT=" + port, "QUADER_DATABASE_NAME=" + name,
		"QUADER_DATABASE_USERNAME_FILE=" + write(t, dir, "db-user", user+"\n"), "QUADER_DATABASE_PASSWORD_FILE=" + write(t, dir, "db-pass", pass+"\n"),
		"QUADER_DATABASE_SSL_MODE=verify-full", "QUADER_DATABASE_SSL_ROOT_CERT_FILE=" + testenv.CAFile(t), "QUADER_DATABASE_PREFLIGHT_ALLOW_SUPERUSER=true",
		"QUADER_DATABASE_RETRY_MAX_ELAPSED=3s", "QUADER_HEALTH_DATABASE_OUTAGE_GRACE=2s",
		// The tests poll the bootstrap read anonymously, far above the default anonymous
		// class (R-API-016); the limiter stays on with a budget the polling never reaches.
		// The limits themselves are tested in test/integration/api.
		"QUADER_API_RATE_LIMITS_ANONYMOUS_REQUESTS_PER_SECOND=1000", "QUADER_API_RATE_LIMITS_ANONYMOUS_BURST=10000",
		"QUADER_VALKEY_SENTINEL_ADDRESSES=[" + strings.Join(sentinels, ",") + "]", "QUADER_VALKEY_SENTINEL_PRIMARY_NAME=" + vk.PrimaryName,
		"QUADER_VALKEY_SENTINEL_PASSWORD_FILE=" + write(t, dir, "vk-sentinel-pass", vk.SentinelPassword),
		"QUADER_VALKEY_USERNAME_FILE=" + write(t, dir, "vk-user", vk.Username), "QUADER_VALKEY_PASSWORD_FILE=" + write(t, dir, "vk-pass", vk.Password),
		"QUADER_VALKEY_TLS_CA_FILE=" + vk.CAFile, "QUADER_VALKEY_KEY_PREFIX=" + vk.KeyPrefix,
		"QUADER_STORAGE_CONNECTIONS=" + testenv.ConnectionsJSON(t, dir, prefix),
		"QUADER_SECRETS_ENCRYPTION_KEY_FILES=[" + strconv.Quote(key) + "]", "QUADER_SECRETS_ACTIVE_KEY_ID=2026-10",
		"QUADER_SERVER_TRUSTED_PROXIES=[\"127.0.0.0/8\"]", "QUADER_TRACING_TRUSTED_PEERS=[\"127.0.0.0/8\"]", "QUADER_SERVER_BASE_URL=http://quader.test",
		"QUADER_HEALTH_CHECK_INTERVAL=" + checkInterval.String(), "QUADER_HEALTH_CHECK_TIMEOUT=" + checkTimeout.String(), "QUADER_HEALTH_SHUTDOWN_DRAIN_DELAY=1500ms",
		"QUADER_SERVER_SHUTDOWN_TIMEOUT=10s", "QUADER_API_HANDLER_TIMEOUT=10s", "QUADER_STORAGE_SPOOL_DIR=" + filepath.Join(dir, "spool"),
		"QUADER_SYSTEM_HEARTBEAT_INTERVAL=1s", "QUADER_SYSTEM_HEARTBEAT_STALE_AFTER=3s",
		"QUADER_JOBS_SCHEDULE_TICK=1s", "QUADER_JOBS_POLL_INTERVAL=1s", "QUADER_CONFIG_FILE=" + write(t, dir, "quader.yaml", ""),
	}
	return &install{env: env, db: name, conn: conn}
}

// The readiness checks of every replica in this area run with the production default timeout. A shorter one
// (200 ms was used) is tighter than specified: on a starved host the schema check, five statements, timed out
// every round, and replicas did not become ready. health.check_interval must be at least the timeout, and the
// watchdog bound of /healthz is three intervals.
const (
	checkInterval = 2 * time.Second
	checkTimeout  = 2 * time.Second
)

// run executes a one-shot subcommand and returns its exit code and output.
func (in *install) run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = testenv.ChildEnv(in.env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok { //nolint:errorlint // exec returns it unwrapped
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, o.String(), e.String()
}

// syncBuffer is a log sink that is safe to read while the process writes.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

// replica is one running `quader serve`.
type replica struct {
	name        string
	role        string
	client, ops string
	admin       string // the installation's admin PAT, for the system information and the replica list (R-API-038)
	cmd         *exec.Cmd
	logs        *syncBuffer
	exited      chan error
}

// environ is the environment of a replica of the role r.role: the installation's settings, the replica's listeners and name, and
// what the chart gives a pod of that role. A worker names the scanner it calls while the image scanning is on (R-VULN-041); nothing
// answers on this port, and no test of this area runs an image scan, so the worker starts and is ready, and a scan would be put off
// with scanner_unavailable. The role all leaves it empty: it builds no image scanner, and its job ends at once (Q-ARCH-563).
func (in *install) environ(r *replica) []string {
	env := append(append([]string{"PATH=" + os.Getenv("PATH")}, in.env...),
		"QUADER_SERVER_LISTEN="+r.client, "QUADER_SERVER_OPS_LISTEN="+r.ops, "QUADER_POD_NAME="+r.name)
	if r.role == "worker" {
		env = append(env, "QUADER_VULNERABILITIES_IMAGES_SCANNER_URL=http://127.0.0.1:1")
	}
	return env
}

// start launches a replica and waits until /readyz answers 200.
func (in *install) start(t *testing.T, role, name string, extra ...string) *replica {
	t.Helper()
	in.seedAdmin(t)
	r := &replica{name: name, role: role, client: freeAddr(t), ops: freeAddr(t), admin: in.admin, logs: &syncBuffer{}, exited: make(chan error, 1)}
	r.cmd = exec.Command(binary, "serve", "--role", role)
	r.cmd.Env = append(in.environ(r), extra...)
	r.cmd.Stdout, r.cmd.Stderr = r.logs, r.logs
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { r.exited <- r.cmd.Wait() }()
	t.Cleanup(func() { _ = r.cmd.Process.Kill() })
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if code, _ := opsGet(r.ops, "/readyz"); code == 200 {
			return r
		}
		select {
		case err := <-r.exited:
			t.Fatalf("%s exited before it was ready: %v\n%s", name, err, r.logs.String())
		default:
		}
		if time.Now().After(end) {
			t.Fatalf("%s not ready\n%s", name, r.logs.String())
		}
	}
}

var noKeepAlive = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second}

func opsGet(addr, path string) (int, string) {
	resp, err := noKeepAlive.Get("http://" + addr + path)
	if err != nil {
		return -1, err.Error()
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	return resp.StatusCode, b.String()
}

func (r *replica) get(t testing.TB, path string, hdr ...string) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://"+r.client+path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := noKeepAlive.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	return resp.StatusCode, resp.Header, b.String()
}

// getAdmin is get with the installation's admin PAT: the system information and the replica list need a credential (R-API-038).
func (r *replica) getAdmin(t testing.TB, path string) (int, http.Header, string) {
	t.Helper()
	return r.get(t, path, "Authorization", "Bearer "+r.admin)
}

// seedAdmin writes a user bound to the role admin and a PAT of it, scoped to settings:read, into the installation's database, once, before the first
// replica starts, so that every replica builds its grants with them (the way testenv's seed writes, a token as its SHA-256).
func (in *install) seedAdmin(t *testing.T) {
	t.Helper()
	if in.admin != "" {
		return
	}
	ctx := context.Background()
	raw, err := token.Generate(token.TypePAT)
	if err != nil {
		t.Fatal(err)
	}
	h := token.Hash(raw)
	var id string
	if err := in.conn.QueryRow(ctx, "INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'user', 'srv-admin') RETURNING id::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO app_user (principal_id, origin) VALUES ($1::uuid, 'admin')",
		"INSERT INTO authz_role_binding (role, principal_id) VALUES ('admin', $1::uuid)",
	} {
		if _, err := in.conn.Exec(ctx, q, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := in.conn.Exec(ctx, `INSERT INTO api_token (id, type, secret_sha256, hint, principal_id, description, scope, created_via, expires_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4::uuid, 'test', $5::text::jsonb, 'admin-cli', now() + interval '1 day')`,
		string(token.TypePAT), h[:], token.Hint(raw), id, string(scope.Scope{Inherit: true, System: []string{"settings:read"}}.Marshal())); err != nil {
		t.Fatal(err)
	}
	in.admin = raw
}

// term sends SIGTERM and waits for the exit.
func (r *replica) term(t *testing.T) error {
	t.Helper()
	if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-r.exited:
		return err
	case <-time.After(30 * time.Second):
		t.Fatalf("%s did not exit\n%s", r.name, r.logs.String())
		return nil
	}
}

// valkeyAdmin connects to the current primary data node directly as the admin
// user. The primary is looked up by role, not taken from the first address of
// the list: a Sentinel failover (the tests of test/integration/valkey and the
// smoke tier run them) leaves the primary on the other node, and a client list
// read from a replica holds none of the replicas' connections.
func valkeyAdmin(t *testing.T) valkey.Client {
	t.Helper()
	vk := testenv.ValkeyConfig(t)
	pem, err := os.ReadFile(vk.CAFile)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	connect := func(addr string) (valkey.Client, error) {
		return valkey.NewClient(valkey.ClientOption{
			InitAddress: []string{addr}, Username: vk.AdminUsername, Password: vk.AdminPassword,
			TLSConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}, DisableCache: true, ForceSingleClient: true,
		})
	}
	var last error
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		for _, addr := range vk.Nodes {
			c, err := connect(addr)
			if err != nil {
				last = err
				continue
			}
			info, err := c.Do(context.Background(), c.B().Info().Section("replication").Build()).ToString()
			if err == nil && strings.Contains(info, "role:master") {
				t.Cleanup(c.Close)
				return c
			}
			last = err
			c.Close()
		}
	}
	t.Fatalf("no Valkey data node of %v is a primary: %v", vk.Nodes, last)
	return nil
}

// startRaw launches a replica without waiting for readiness.
func startRaw(t *testing.T, in *install, r *replica) *exec.Cmd {
	t.Helper()
	r.cmd = exec.Command(binary, "serve", "--role", r.role)
	r.cmd.Env = in.environ(r)
	r.cmd.Stdout, r.cmd.Stderr = r.logs, r.logs
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { r.exited <- r.cmd.Wait() }()
	t.Cleanup(func() { _ = r.cmd.Process.Kill() })
	return r.cmd
}
