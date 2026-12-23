package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/blob/blobtest"
)

// TestMain runs the package's tests with the AWS environment emptied, so that no command's test (the offline tool's connection
// element of storage.md R-STOR-089 among them) passes or fails by the region or the profile of the machine it runs on.
func TestMain(m *testing.M) {
	blobtest.EmptyAWSEnvironment()
	os.Exit(m.Run())
}

func runCmd(t *testing.T, env []string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var o, e bytes.Buffer
	code = run(args, streams{stdout: &o, stderr: &e, environ: env})
	return code, o.String(), e.String()
}

func baseEnv(extra ...string) []string {
	return append([]string{
		"QUADER_DATABASE_HOST=db.example", "QUADER_DATABASE_NAME=quader",
		"QUADER_VALKEY_SENTINEL_ADDRESSES=[\"s1:26379\"]", "QUADER_VALKEY_SENTINEL_PRIMARY_NAME=quader",
		"QUADER_STORAGE_CONNECTIONS=[{\"bucket\":\"blobs\"}]",
		// A worker names the scanner it calls while the image scanning is on (R-VULN-041).
		"QUADER_VULNERABILITIES_IMAGES_SCANNER_URL=https://127.0.0.1:1",
		"QUADER_SECRETS_ENCRYPTION_KEY_FILES=[\"/keys/2026-10.key\"]", "QUADER_SECRETS_ACTIVE_KEY_ID=2026-10",
	}, extra...)
}

// ephemeral keeps the serve tests off the default ports.
var ephemeral = []string{"QUADER_SERVER_LISTEN=127.0.0.1:0", "QUADER_SERVER_OPS_LISTEN=localhost:0"}

func TestServe(t *testing.T) {
	t.Run("R-ARCH-001 serve without --role and without process.role prints the role message", func(t *testing.T) {
		cfg := writeConfig(t, "log:\n  level: info\n")
		code, _, stderr := runCmd(t, baseEnv(ephemeral...), "serve", "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "process.role must be api, packages, worker, scanner, web or all") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-ARCH-001 --role is accepted and serve starts: a missing key ring file stops it", func(t *testing.T) {
		cfg := writeConfig(t, "log:\n  level: info\n")
		code, _, stderr := runCmd(t, baseEnv(ephemeral...), "serve", "--role", "worker", "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "key file /keys/2026-10.key does not exist") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-ARCH-001 process.role from the file satisfies serve and serve starts", func(t *testing.T) {
		cfg := writeConfig(t, "process:\n  role: web\n")
		_, _, stderr := runCmd(t, baseEnv(ephemeral...), "serve", "--config", cfg)
		if !strings.Contains(stderr, "key file /keys/2026-10.key does not exist") {
			t.Fatalf("stderr %q", stderr)
		}
	})
	t.Run("R-ARCH-001 an invalid --role is rejected", func(t *testing.T) {
		cfg := writeConfig(t, "")
		code, _, stderr := runCmd(t, baseEnv(ephemeral...), "serve", "--role", "primary", "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "process.role") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-OPS-028 a mistyped variable stops serve naming it", func(t *testing.T) {
		cfg := writeConfig(t, "")
		code, _, stderr := runCmd(t, baseEnv("QUADER_LOG_LEVL=debug"), "serve", "--role", "web", "--config", cfg)
		if code != 1 || !strings.Contains(stderr, "QUADER_LOG_LEVL") || !strings.Contains(stderr, "QUADER_LOG_LEVEL") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
}

func TestMigrate(t *testing.T) {
	t.Run("R-ARCH-001 migrate needs no role and reaches the runner", func(t *testing.T) {
		cfg := writeConfig(t, "")
		user := filepath.Join(t.TempDir(), "username")
		if err := os.WriteFile(user, []byte("quader\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		// A refused connection: the runner reports it after the retry bound.
		env := baseEnv("QUADER_DATABASE_USERNAME_FILE="+user, "QUADER_DATABASE_PASSWORD_FILE=", "QUADER_DATABASE_HOST=127.0.0.1", "QUADER_DATABASE_PORT=1", "QUADER_DATABASE_RETRY_MAX_ELAPSED=2s", "QUADER_HEALTH_DATABASE_OUTAGE_GRACE=1s", "QUADER_HEALTH_DATABASE_OUTAGE_GRACE=0s",
			"QUADER_DATABASE_SSL_MODE=disable", "QUADER_DATABASE_ALLOW_INSECURE=true")
		for _, args := range [][]string{{"migrate"}, {"migrate", "up"}, {"migrate", "status"}} {
			code, _, stderr := runCmd(t, env, append(args, "--config", cfg)...)
			if code != 1 || !strings.Contains(stderr, "cannot connect to 127.0.0.1:1/quader") {
				t.Errorf("%v: code %d stderr %q", args, code, stderr)
			}
		}
	})
	t.Run("R-ARCH-001 migrate rejects an unknown action", func(t *testing.T) {
		code, _, _ := runCmd(t, baseEnv(), "migrate", "down")
		if code != 2 {
			t.Fatalf("code %d, want 2", code)
		}
	})
}

func TestAdminConfigValidate(t *testing.T) {
	t.Run("R-ARCH-020 admin config validate lists every key with its source", func(t *testing.T) {
		cfg := writeConfig(t, "log:\n  level: warn\n")
		code, stdout, stderr := runCmd(t, baseEnv("QUADER_JOBS_POLL_INTERVAL=3s"), "admin", "config", "validate", "--config", cfg)
		if code != 0 {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
		for _, want := range []string{"KEY", "log.level", "warn", "file", "jobs.poll_interval", "3s", "env", "server.listen", ":8080", "default", "process.role", "QUADER_PROCESS_ROLE"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("output lacks %q", want)
			}
		}
		if !strings.Contains(stderr, "configuration is valid") {
			t.Errorf("stderr %q", stderr)
		}
	})
	t.Run("R-OPS-028 admin config validate reports an invalid configuration", func(t *testing.T) {
		cfg := writeConfig(t, "log:\n  levl: warn\n")
		code, stdout, stderr := runCmd(t, baseEnv(), "admin", "config", "validate", "--config", cfg)
		if code != 1 || stdout != "" || !strings.Contains(stderr, `"log.levl"`) {
			t.Fatalf("code %d stdout %q stderr %q", code, stdout, stderr)
		}
	})
	t.Run("R-OPS-028 admin config validate --format json redacts and keeps the spec shape", func(t *testing.T) {
		cfg := writeConfig(t, "")
		code, stdout, _ := runCmd(t, baseEnv(), "admin", "config", "validate", "--format", "json", "--config", cfg)
		if code != 0 || !strings.Contains(stdout, `"values"`) || !strings.Contains(stdout, `"source": "default"`) {
			t.Fatalf("code %d stdout %q", code, stdout)
		}
	})
	t.Run("R-ARCH-020 admin without a known subcommand is a usage error", func(t *testing.T) {
		if code, _, _ := runCmd(t, nil, "admin", "nope"); code != 2 {
			t.Fatalf("code %d", code)
		}
	})
}

func TestDispatch(t *testing.T) {
	t.Run("R-ARCH-001 version and --version print the build information", func(t *testing.T) {
		for _, a := range []string{"version", "--version"} {
			code, stdout, _ := runCmd(t, nil, a)
			if code != 0 || !strings.HasPrefix(stdout, "quader ") || !strings.Contains(stdout, "commit") {
				t.Errorf("%s: code %d out %q", a, code, stdout)
			}
		}
	})
	t.Run("R-ARCH-001 an unknown command and no command are usage errors", func(t *testing.T) {
		if code, _, _ := runCmd(t, nil, "frobnicate"); code != 2 {
			t.Errorf("unknown: code %d", code)
		}
		if code, _, _ := runCmd(t, nil); code != 2 {
			t.Errorf("none: code %d", code)
		}
	})
}

func TestBackupCommands(t *testing.T) {
	id := "20261028T020000Z-7f3a"
	// The regions are set here so the target and the blob store build without the host's ~/.aws/config; CI has none, and the
	// check under test is the key ring, which comes after both.
	env := baseEnv("QUADER_BACKUP_TARGET_BUCKET=backups", "QUADER_BACKUP_TARGET_REGION=eu-central-1", "QUADER_STORAGE_CONNECTIONS=[{\"bucket\":\"blobs\",\"region\":\"eu-central-1\"}]")
	t.Run("R-BAK-020 restore builds its collaborators first: a key ring that does not load is exit 2 naming the file", func(t *testing.T) {
		code, _, stderr := runCmd(t, env, "backup", "restore", id, "--check", "--skip-revocation-journal")
		if code != 2 || !strings.Contains(stderr, "2026-10.key") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAK-016 delete without --yes and without a terminal answer is exit 2 and deletes nothing", func(t *testing.T) {
		code, _, stderr := runCmd(t, env, "backup", "delete", id)
		if code != 2 || !strings.Contains(stderr, "--yes") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAK-019 verify needs exactly one of an ID, --latest and --all", func(t *testing.T) {
		for _, args := range [][]string{{"verify"}, {"verify", "--latest", "--all"}, {"verify", id, "--all"}} {
			if code, _, _ := runCmd(t, env, append([]string{"backup"}, args...)...); code != 2 {
				t.Fatalf("%v: code %d", args, code)
			}
		}
	})
	t.Run("R-BAK-013 create with a database it cannot reach is exit 75", func(t *testing.T) {
		code, _, stderr := runCmd(t, baseEnv("QUADER_BACKUP_TARGET_BUCKET=backups", "QUADER_DATABASE_RETRY_MAX_ELAPSED=2s", "QUADER_HEALTH_DATABASE_OUTAGE_GRACE=1s"), "backup", "create", "--trigger", "schedule", "--no-prune")
		if code != 75 {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAK-011 a configuration error is exit 2 and names the key", func(t *testing.T) {
		code, _, stderr := runCmd(t, baseEnv(), "backup", "list")
		if code != 2 || !strings.Contains(stderr, "backup.target.bucket") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAK-011 heartbeat_interval times 4 above lease_duration exits 2 naming both keys", func(t *testing.T) {
		code, _, stderr := runCmd(t, baseEnv("QUADER_BACKUP_TARGET_BUCKET=b", "QUADER_BACKUP_HEARTBEAT_INTERVAL=2m", "QUADER_BACKUP_LEASE_DURATION=5m"), "backup", "create")
		if code != 2 || !strings.Contains(stderr, "backup.heartbeat_interval") || !strings.Contains(stderr, "backup.lease_duration") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAK-002 a target on the blob store's bucket exits 2 unless allow_same_bucket is set", func(t *testing.T) {
		code, _, stderr := runCmd(t, baseEnv("QUADER_BACKUP_TARGET_BUCKET=blobs"), "backup", "create")
		if code != 2 || !strings.Contains(stderr, "backup.target.bucket") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
		code, _, stderr = runCmd(t, baseEnv("QUADER_BACKUP_TARGET_BUCKET=blobs", "QUADER_BACKUP_TARGET_ALLOW_SAME_BUCKET=true", "QUADER_BACKUP_TARGET_PREFIX=bk", "QUADER_DATABASE_RETRY_MAX_ELAPSED=2s", "QUADER_HEALTH_DATABASE_OUTAGE_GRACE=1s"), "backup", "create")
		if code != 75 {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-HA-024 a recovery window above the grace period needs object_versioning, and the message names the keys", func(t *testing.T) {
		code, _, stderr := runCmd(t, baseEnv("QUADER_BACKUP_TARGET_BUCKET=b", "QUADER_BACKUP_RECOVERY_WINDOW=168h"), "backup", "list")
		if code != 2 || !strings.Contains(stderr, "backup.recovery_window") || !strings.Contains(stderr, "storage.gc.grace_period") || !strings.Contains(stderr, "backup.object_versioning") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
		code, _, stderr = runCmd(t, baseEnv("QUADER_BACKUP_TARGET_BUCKET=b", "QUADER_BACKUP_RECOVERY_WINDOW=168h", "QUADER_BACKUP_OBJECT_VERSIONING=true"), "backup", "list")
		if strings.Contains(stderr, "backup.recovery_window") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAK-030 a connection's read credential with static keys but no files exits 2 and names the element", func(t *testing.T) {
		code, _, stderr := runCmd(t, baseEnv("QUADER_BACKUP_TARGET_BUCKET=b", `QUADER_BACKUP_SOURCE_CONNECTIONS=[{"connection":"default","credentials_source":"static"}]`), "backup", "list")
		if code != 2 || !strings.Contains(stderr, "backup.source.connections[0] (default):") || !strings.Contains(stderr, "access_key_id_file") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
		code, _, stderr = runCmd(t, baseEnv("QUADER_BACKUP_TARGET_BUCKET=b", `QUADER_BACKUP_SOURCE_CONNECTIONS=[{"connection":"secondary"}]`), "backup", "list")
		if code != 2 || !strings.Contains(stderr, "backup.source.connections[0] (secondary):") || !strings.Contains(stderr, "no connection of storage.connections") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAK-036 keygen writes a key only its owner reads, prints its public key alone and never writes over a key", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "signing.key")
		code, public, stderr := runCmd(t, nil, "backup", "keygen", path)
		if code != 0 || strings.Count(public, "\n") != 1 || !strings.Contains(stderr, "backup.signing.trusted_keys") {
			t.Fatalf("code %d stdout %q stderr %q", code, public, stderr)
		}
		key, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v, %v", st.Mode(), err)
		}
		if code, again, _ := runCmd(t, nil, "backup", "keygen", "--public", path); code != 0 || again != public {
			t.Fatalf("--public: code %d, %q instead of %q", code, again, public)
		}
		var piped, errs bytes.Buffer
		if code := run([]string{"backup", "keygen", "--public", "-"}, streams{stdin: bytes.NewReader(key), stdout: &piped, stderr: &errs}); code != 0 || piped.String() != public {
			t.Fatalf("--public -: code %d, %q, %q", code, piped.String(), errs.String())
		}
		code, _, stderr = runCmd(t, nil, "backup", "keygen", path)
		if now, err := os.ReadFile(path); code != 2 || err != nil || !bytes.Equal(now, key) || !strings.Contains(stderr, path) {
			t.Fatalf("a second keygen: code %d, unchanged %v, stderr %q", code, bytes.Equal(now, key), stderr)
		}
		// R-BAK-033, R-BAK-034: what is no key is exit 2 and names the setting, never the content.
		code, _, stderr = runCmd(t, append(env, `QUADER_BACKUP_SIGNING_TRUSTED_KEYS=["`+strings.TrimSpace(string(key))+`"]`), "backup", "list")
		if code != 2 || !strings.Contains(stderr, "backup.signing.trusted_keys: element 0") || strings.Contains(stderr, strings.TrimSpace(string(key))) {
			t.Fatalf("a private key as a trusted one: code %d stderr %q", code, stderr)
		}
		if err := os.WriteFile(path, []byte("nonsense-content"), 0o600); err != nil {
			t.Fatal(err)
		}
		code, _, stderr = runCmd(t, append(env, "QUADER_BACKUP_SIGNING_KEY_FILE="+path), "backup", "create")
		if code != 2 || !strings.Contains(stderr, "backup.signing.key_file ("+path+")") || strings.Contains(stderr, "nonsense-content") {
			t.Fatalf("a file that is no key: code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-BAK-020 usage errors are exit 2", func(t *testing.T) {
		for _, args := range [][]string{
			{"backup"},
			{"backup", "nope"},
			{"backup", "restore"},
			{"backup", "restore", "not-an-id"},
			{"backup", "delete"},
			{"backup", "verify"},
			{"backup", "verify", "--latest", "--all"},
			{"backup", "create", "--trigger", "x"},
			{"backup", "prune", "extra"},
			{"backup", "keygen"},
			{"backup", "keygen", "a", "b"},
			{"admin", "post-restore"},
			{"admin", "post-restore", "--restored-to", "yesterday"},
		} {
			if code, _, stderr := runCmd(t, env, args...); code != 2 {
				t.Errorf("%v: code %d stderr %q", args, code, stderr)
			}
		}
	})
	t.Run("R-HA-025 admin post-restore without the key ring exits 2 before it opens the database and says what to do", func(t *testing.T) {
		code, _, stderr := runCmd(t, env, "admin", "post-restore", "--restored-to", "2026-10-28T12:00:00Z")
		if code != 2 || !strings.Contains(stderr, "secrets.encryption_key_files") || !strings.Contains(stderr, "nothing was changed") || !strings.Contains(stderr, "--skip-revocation-journal") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
	t.Run("R-HA-025 admin post-restore opens the database and fails with exit 1 when it is not there; without the journal it needs no key ring", func(t *testing.T) {
		code, _, stderr := runCmd(t, env, "admin", "post-restore", "--restored-to", "2026-10-28T12:00:00Z", "--skip-revocation-journal")
		if code != 1 || !strings.Contains(stderr, "database") {
			t.Fatalf("code %d stderr %q", code, stderr)
		}
	})
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "quader.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}
