//go:build integration

package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// processEnv is the configuration of `quader backup create` as the environment of a Job pod: the installation's database, its
// blob store and the rig's target.
func (in *install) processEnv(t *testing.T, r *rig, extra ...string) []string {
	t.Helper()
	d, s, b := in.dbCfg, in.s3cfg, r.cfg.Target
	env := testenv.ChildEnv(
		"QUADER_DATABASE_HOST="+d.Host, "QUADER_DATABASE_PORT="+strconv.Itoa(d.Port), "QUADER_DATABASE_NAME="+d.Name,
		"QUADER_DATABASE_USERNAME_FILE="+d.UsernameFile, "QUADER_DATABASE_PASSWORD_FILE="+d.PasswordFile,
		"QUADER_DATABASE_SSL_ROOT_CERT_FILE="+d.SSLRootCertFile, "QUADER_DATABASE_PREFLIGHT_ALLOW_SUPERUSER=true",
		"QUADER_VALKEY_SENTINEL_ADDRESSES=[\"s1:26379\"]", "QUADER_VALKEY_SENTINEL_PRIMARY_NAME=quader",
		"QUADER_SECRETS_ENCRYPTION_KEY_FILES=[\"/keys/2026-10.key\"]", "QUADER_SECRETS_ACTIVE_KEY_ID=2026-10",
		"QUADER_SERVER_OPS_LISTEN=127.0.0.1:0", "QUADER_LOG_LEVEL=warn",
		"QUADER_STORAGE_CONNECTIONS="+connectionsJSON(t, s),
		"QUADER_BACKUP_TARGET_ENDPOINT="+b.Endpoint, "QUADER_BACKUP_TARGET_REGION="+b.Region, "QUADER_BACKUP_TARGET_BUCKET="+b.Bucket,
		"QUADER_BACKUP_TARGET_PREFIX="+b.Prefix, "QUADER_BACKUP_TARGET_FORCE_PATH_STYLE=true", "QUADER_BACKUP_TARGET_CA_FILE="+b.CAFile,
		"QUADER_BACKUP_TARGET_CREDENTIALS_SOURCE=static", "QUADER_BACKUP_TARGET_CREDENTIALS_ACCESS_KEY_ID_FILE="+b.Credentials.AccessKeyIDFile,
		"QUADER_BACKUP_TARGET_CREDENTIALS_SECRET_ACCESS_KEY_FILE="+b.Credentials.SecretAccessKeyFile,
		"QUADER_BACKUP_TARGET_SSE_MODE="+b.SSE.Mode,
		"QUADER_BACKUP_LEASE_DURATION="+r.cfg.LeaseDuration.String(), "QUADER_BACKUP_HEARTBEAT_INTERVAL="+max(r.cfg.HeartbeatInterval, time.Second).String(),
		"QUADER_BACKUP_FINALIZE_TIMEOUT="+r.cfg.FinalizeTimeout.String(), "QUADER_BACKUP_DATABASE_LOCK_TIMEOUT=5s", "QUADER_BACKUP_DATABASE_MIGRATION_WAIT=5s",
		"QUADER_POD_NAME=it-bak-proc",
	)
	return append(env, extra...)
}

// runQuader runs `quader backup create` to its end and returns the exit code, standard output and standard error.
func runQuader(t *testing.T, env []string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(testenv.QuaderBinary(t), append([]string{"backup", "create"}, args...)...)
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0, out.String(), errb.String()
	case errors.As(err, &ee):
		return ee.ExitCode(), out.String(), errb.String()
	}
	t.Fatal(err)
	return -1, "", ""
}

// randomBlob is incompressible content, so that a rate cap makes a copy last.
func randomBlob(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return string(b)
}

// TestR_BAK_013_TheCommandExitCodes runs the real binary against the stack: success is 0 with the result as JSON, a target of
// another installation is 4, a target in the blob store's bucket is 2.
func TestR_BAK_013_TheCommandExitCodes(t *testing.T) {
	in := newInstall(t)
	in.mustUpload(in.repo, "a", "alpha-content")
	r := in.newRig(t)
	env := in.processEnv(t, r)

	code, stdout, stderr := runQuader(t, env, "--trigger", "schedule", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var res backup.Result
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.Outcome != "completed" || res.BlobsCopied != 1 {
		t.Fatalf("result %q: %v", stdout, err)
	}
	m := manifestOf(t, r.tgt, r.cfg, res.BackupID)
	if got := scalarText(in, `SELECT trigger FROM quader.backup_run`); m.Blobs.Referenced != 1 || got != "schedule" {
		t.Fatalf("trigger %s blobs %+v", got, m.Blobs)
	}
	if got := in.number(`SELECT count(*) FROM quader.audit_event WHERE action = 'system.backup.completed'`); got != 1 {
		t.Fatalf("completed events = %d", got)
	}

	t.Run("4 the target belongs to another installation", func(t *testing.T) {
		marker, _ := format.NewMarker("someone-else", "other-incarnation", time.Now()).Encode()
		if _, err := r.tgt.Put(context.Background(), format.Layout{Prefix: r.cfg.Target.Prefix}.Marker(), marker, target.PutOptions{}); err != nil {
			t.Fatal(err)
		}
		code, _, stderr := runQuader(t, env)
		if code != 4 || !strings.Contains(stderr, "someone-else") {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	})
	t.Run("2 the target in the bucket of the blob store", func(t *testing.T) {
		code, _, stderr := runQuader(t, append(env, "QUADER_BACKUP_TARGET_BUCKET="+in.s3cfg.Bucket, "QUADER_BACKUP_TARGET_ENDPOINT="+in.s3cfg.Endpoint))
		if code != 2 || !strings.Contains(stderr, "backup.target.bucket") {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	})
}

// TestR_BAK_010_AKilledRunIsTakenOverAfterItsLease: two processes at once - the second exits 3 naming the first; the first is
// killed with SIGKILL during copying, and the next run waits for the lease, abandons the old row (its pins go with it) and
// completes.
func TestR_BAK_010_AKilledRunIsTakenOverAfterItsLease(t *testing.T) {
	in := newInstall(t)
	for _, n := range []string{"a", "b", "c"} {
		in.mustUpload(in.repo, n, randomBlob(300<<10))
	}
	r := in.newRig(t)
	r.cfg.LeaseDuration = 6 * time.Second
	r.cfg.HeartbeatInterval = time.Second
	r.cfg.FinalizeTimeout = time.Second
	slow := in.processEnv(t, r, "QUADER_BACKUP_COPY_SERVER_SIDE=never", "QUADER_BACKUP_COPY_BYTES_PER_SECOND=64KiB", "QUADER_JOB_NAME=quader-backup-job-a")

	cmd := exec.Command(testenv.QuaderBinary(t), "backup", "create", "--no-prune")
	cmd.Env = slow
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(exited) }()
	defer func() { _ = cmd.Process.Kill(); <-exited }()

	defer func() {
		if t.Failed() {
			t.Logf("first process stderr: %s", errb.String())
		}
	}()
	testenv.WaitFor(t, "the first run is copying with pins left", 60*time.Second, func() bool {
		var n int64
		_ = in.admin.QueryRow(context.Background(), `SELECT count(*) FROM quader.backup_run r JOIN quader.backup_blob_pin p ON p.run_id = r.id WHERE r.state = 'copying'`).Scan(&n)
		return n > 0
	})

	code, _, stderr := runQuader(t, in.processEnv(t, r, "QUADER_JOB_NAME=quader-backup-job-b"), "--no-prune")
	if code != 3 || !strings.Contains(stderr, "another backup run is active") {
		t.Fatalf("second run: exit %d: %s", code, stderr)
	}

	if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	<-exited
	oldID := scalarText(in, `SELECT id::text FROM quader.backup_run WHERE state = 'copying'`)
	if hold := scalarText(in, `SELECT hold FROM quader.backup_run WHERE id = $1::uuid`, oldID); hold != "pinned" {
		t.Fatalf("hold of the killed run = %s", hold)
	}

	// The retry pod of the same Job starts at once: the killed run's heartbeat is young, but a Job runs one pod at a time, so its
	// run is dead and the retry waits for the lease instead of exiting 3 (Q-BAK-44). A pod of another Job still exits 3.
	if code, _, stderr := runQuader(t, in.processEnv(t, r, "QUADER_JOB_NAME=quader-backup-job-b"), "--no-prune"); code != 3 {
		t.Fatalf("another Job right after the kill: exit %d: %s", code, stderr)
	}
	start := time.Now()
	code, stdout, stderr := runQuader(t, in.processEnv(t, r, "QUADER_JOB_NAME=quader-backup-job-a"), "--no-prune", "--json")
	if code != 0 {
		t.Fatalf("retry: exit %d: %s", code, stderr)
	}
	if time.Since(start) < time.Second {
		t.Fatalf("the retry did not wait for the lease (%s)", time.Since(start))
	}
	if st := scalarText(in, `SELECT state FROM quader.backup_run WHERE id = $1::uuid`, oldID); st != "abandoned" {
		t.Fatalf("the killed run is %s", st)
	}
	if n := in.number(`SELECT count(*) FROM quader.backup_blob_pin`); n != 0 {
		t.Fatalf("pins left: %d", n)
	}
	var res backup.Result
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.BlobCount != 3 {
		t.Fatalf("%q %v", stdout, err)
	}
	if got := len(listManifests(t, r)); got != 1 {
		t.Fatalf("the target holds %d manifests, want exactly the retry's", got)
	}
}

// connectionsJSON is QUADER_STORAGE_CONNECTIONS of the one connection whose client configuration is s (storage.md R-STOR-050).
func connectionsJSON(t *testing.T, s config.StorageS3) string {
	t.Helper()
	b, err := json.Marshal([]map[string]any{{
		"endpoint": s.Endpoint, "region": s.Region, "bucket": s.Bucket, "prefix": s.Prefix, "force_path_style": true, "ca_file": s.CAFile,
		"credentials_source": "static", "access_key_id_file": s.Credentials.AccessKeyIDFile, "secret_access_key_file": s.Credentials.SecretAccessKeyFile,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
