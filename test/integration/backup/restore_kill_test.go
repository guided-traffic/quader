//go:build integration

package backup

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/tlsfiles/tlstest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// proc is a running quader process.
type proc struct {
	cmd    *exec.Cmd
	stdout bytes.Buffer
	stderr bytes.Buffer
	done   chan struct{}
}

// startQuader starts `quader backup <args>` against the destination with a pod name of its own.
func (d *destination) startQuader(t *testing.T, pod string, args ...string) *proc {
	t.Helper()
	p := &proc{done: make(chan struct{})}
	p.cmd = exec.Command(testenv.QuaderBinary(t), append([]string{"backup"}, args...)...)
	p.cmd.Env = append(append([]string{}, d.environ...), "QUADER_POD_NAME="+pod)
	p.cmd.Stdout, p.cmd.Stderr = &p.stdout, &p.stderr
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = p.cmd.Wait(); close(p.done) }()
	t.Cleanup(func() { _ = p.cmd.Process.Kill() })
	return p
}

// wait returns the exit code of the process.
func (p *proc) wait(t *testing.T, within time.Duration) int {
	t.Helper()
	select {
	case <-p.done:
	case <-time.After(within):
		_ = p.cmd.Process.Kill()
		t.Fatalf("quader did not end within %s\nstdout:\n%s\nstderr:\n%s", within, p.stdout.String(), p.stderr.String())
	}
	return p.cmd.ProcessState.ExitCode()
}

// kill sends SIGKILL, as the kubelet does to a pod that outlives its grace period.
func (p *proc) kill(t *testing.T) {
	t.Helper()
	_ = p.cmd.Process.Signal(syscall.SIGKILL)
	<-p.done
}

// until polls cond every 10 ms; it fails the test when the process ended first or the time ran out.
func (p *proc) until(t *testing.T, what string, within time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		select {
		case <-p.done:
			t.Fatalf("quader ended (exit %d) before %s\nstdout:\n%s\nstderr:\n%s", p.cmd.ProcessState.ExitCode(), what, p.stdout.String(), p.stderr.String())
		default:
		}
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = p.cmd.Process.Kill()
	t.Fatalf("timed out waiting for %s\nstderr:\n%s", what, p.stderr.String())
}

// objectsInBlobPrefix counts the blob objects the restore copied so far.
func (d *destination) objectsInBlobPrefix() int {
	count := 0
	token := ""
	c := d.blobClient()
	for {
		page, err := c.List(context.Background(), firstS3(d.cfg.Storage).Prefix+"/sha256/", object.ListOptions{Token: token})
		if err != nil {
			return count
		}
		count += len(page.Objects)
		if page.Next == "" {
			return count
		}
		token = page.Next
	}
}

// resume runs the Job's next pod until it ends with something other than exit 75, the code a pod that waited for the lock of
// the killed one ends with.
func (d *destination) resume(t *testing.T, id string) int {
	t.Helper()
	for i := range 6 {
		p := d.startQuader(t, "restore-resume-"+string(rune('a'+i)), "restore", id, "--skip-revocation-journal")
		code := p.wait(t, 3*time.Minute)
		if code != backup.ExitTemporary {
			if code != 0 {
				t.Fatalf("resume ended with %d\nstdout:\n%s\nstderr:\n%s", code, p.stdout.String(), p.stderr.String())
			}
			return code
		}
		time.Sleep(time.Second)
	}
	t.Fatal("every resume ended with exit 75")
	return -1
}

func TestR_BAK_021_KillNine(t *testing.T) {
	src := newSource(t, 300)
	tablesOf := exportedTables(src)
	ref := src.destination()
	if _, err := ref.restore(backup.RestoreOptions{SkipRevocationJournal: true}); err != nil {
		t.Fatal(err)
	}
	want := fingerprint(ref.stack, tablesOf)
	id := string(src.id)

	check := func(t *testing.T, dst *destination) {
		t.Helper()
		if got := fingerprint(dst.stack, tablesOf); got != want {
			t.Fatalf("the resumed restore differs from the uninterrupted one:\n%s\nwant\n%s", got, want)
		}
		if got := dst.stack.Number("SELECT rev_seq FROM packages WHERE name = 'pkg'"); got != 6+(1<<32) {
			t.Errorf("rev_seq = %d: the fix-ups did not run exactly once", got)
		}
		if n := dst.stack.Number("SELECT count(*) FROM system_state WHERE key = 'restore_in_progress'"); n != 0 {
			t.Error("the marker is still set")
		}
		if n := dst.stack.Number("SELECT count(*) FROM audit_event WHERE action = 'system.restored'"); n != 1 {
			t.Errorf("%d system.restored events", n)
		}
	}

	// The kills run side by side, each restoring into a destination of its own (destinationFor) under the package's cap of restores
	// (restoreSlot). Each polls only its own database and blob prefix, and a killed restore's resume waits for no other.
	t.Run("R-BAK-021 kill -9 during step 2, the schema steps", func(t *testing.T) {
		t.Parallel()
		restoreSlot(t)
		dst := src.destinationFor(t)
		// The gate holds the first DDL command of a step once 8 steps are recorded, so the kill lands inside a step with a known
		// count of steps committed, never after the last one.
		release, drop := dst.gateSchemaSteps(t, 8)
		p := dst.startQuader(t, "restore-first", "restore", id, "--skip-revocation-journal")
		var backend int64
		p.until(t, "a schema step waiting at the gate", 3*time.Minute, func() bool {
			n, err := dst.stack.TryNumber(`SELECT coalesce(max(pid), 0)::bigint FROM pg_locks
				WHERE locktype = 'advisory' AND NOT granted AND objid::bigint = $1 AND objsubid = 1
				  AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`, schemaGateKey)
			backend = n
			return err == nil && n > 0
		})
		before := dst.stack.Number("SELECT count(*) FROM schema_migration")
		if before < 8 || before >= int64(src.m.Schema.Step) {
			t.Fatalf("%d of %d steps recorded at the gate", before, src.m.Schema.Step)
		}
		p.kill(t)
		release()
		// The killed step's backend passes the opened gate, finds its client gone and rolls the step back.
		testenv.WaitFor(t, "the end of the killed step's session", time.Minute, func() bool {
			n, err := dst.stack.TryNumber("SELECT count(*) FROM pg_stat_activity WHERE pid = $1", backend)
			return err == nil && n == 0
		})
		drop()
		if got := dst.stack.Text("SELECT coalesce(obj_description('quader'::regnamespace, 'pg_namespace'), '')"); got != "quader-restore "+id {
			t.Fatalf("anchor = %q", got)
		}
		if n := dst.stack.Number("SELECT count(*) FROM schema_migration"); n != before {
			t.Fatalf("%d steps recorded after the kill, %d at the gate", n, before)
		}
		dst.resume(t, id)
		check(t, dst)
	})

	t.Run("R-BAK-021 kill -9 during step 3, the blob copy", func(t *testing.T) {
		t.Parallel()
		restoreSlot(t)
		// The restore reaches the store through a gate that holds its 21st write into the blob prefix; one copy at a time, so the
		// kill lands with 20 blobs copied and the next one in flight.
		stack := testenv.NewStack(t, testenv.StackOptions{Name: "bkdst", Empty: true})
		gate := newWriteGate(t, "/"+testenv.S3Config(t).BlobsBucket+"/"+stack.ObjectPrefix()+"/sha256/", 20)
		dst := src.destinationOn(t, stack, "QUADER_BACKUP_COPY_CONCURRENCY=1",
			"QUADER_STORAGE_CONNECTIONS="+testenv.ConnectionsJSONAt(t, t.TempDir(), stack.ObjectPrefix(), gate.url),
			// the target through the same gate keeps the copy server-side: the two endpoints are one store's
			"QUADER_BACKUP_TARGET_ENDPOINT="+gate.url)
		p := dst.startQuader(t, "restore-first", "restore", id, "--skip-revocation-journal")
		p.until(t, "the 21st blob's write held at the gate", 3*time.Minute, gate.holding)
		if got := dst.objectsInBlobPrefix(); got != 20 {
			t.Fatalf("%d blobs copied at the gate, want 20", got)
		}
		p.kill(t)
		gate.open()
		if got := dst.stack.Text("SELECT value ->> 'phase' FROM system_state WHERE key = 'restore_in_progress'"); got != "blobs" {
			t.Fatalf("phase = %q", got)
		}
		dst.resume(t, id)
		check(t, dst)
		if got := dst.objectsInBlobPrefix(); got != len(src.seed.blobs) {
			t.Errorf("%d blob objects, want %d", got, len(src.seed.blobs))
		}
	})

	t.Run("R-BAK-021 kill -9 during step 4, the load transaction", func(t *testing.T) {
		t.Parallel()
		restoreSlot(t)
		dst := src.destinationFor(t)
		if len(src.m.Sequences) == 0 {
			t.Fatal("the manifest names no sequence to hold the load at")
		}
		const phase = "SELECT value ->> 'phase' FROM system_state WHERE key = 'restore_in_progress'"
		p := dst.startQuader(t, "restore-first", "restore", id, "--skip-revocation-journal")
		// The marker in phase blobs reports the end of step 2, whose migrations made the sequences. The gate holds the lock the
		// load's setval of the manifest's first sequence needs after every table is copied (ALTER SEQUENCE takes SHARE ROW
		// EXCLUSIVE, setval ROW EXCLUSIVE), so the kill lands inside the load transaction, never after its commit.
		p.until(t, "the marker of step 2", 3*time.Minute, func() bool {
			got, err := dst.stack.TryText(phase)
			return err == nil && got == "blobs"
		})
		seq := pgx.Identifier{"quader", src.m.Sequences[0].Name}.Sanitize()
		release := dst.hold(t, "ALTER SEQUENCE "+seq+" INCREMENT BY 1")
		// The gate is held and the marker still says blobs: the load has not committed, and it cannot commit past the gate.
		if got := dst.stack.Text(phase); got != "blobs" {
			t.Fatalf("the load committed before the gate was held: phase = %q", got)
		}
		var backend int64
		p.until(t, "the load waiting at the gate with every table copied", 3*time.Minute, func() bool {
			n, err := dst.stack.TryNumber(`SELECT coalesce(max(l.pid), 0)::bigint FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
				WHERE NOT l.granted AND l.relation = to_regclass($1) AND a.query ILIKE '%setval%'
				  AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())`, seq)
			backend = n
			return err == nil && n > 0
		})
		p.kill(t)
		release()
		// The killed load's backend gets its setval through the opened gate, finds its client gone and rolls the load back.
		testenv.WaitFor(t, "the end of the killed load's session", time.Minute, func() bool {
			n, err := dst.stack.TryNumber("SELECT count(*) FROM pg_stat_activity WHERE pid = $1", backend)
			return err == nil && n == 0
		})
		// The load is one transaction: nothing of it is visible and the marker still says blobs.
		if got := dst.stack.Text(phase); got != "blobs" {
			t.Fatalf("phase = %q", got)
		}
		if n := dst.stack.Number("SELECT count(*) FROM items"); n != 0 {
			t.Fatalf("%d items visible after the killed load", n)
		}
		dst.resume(t, id)
		check(t, dst)
	})
}

// hold runs stmt on the destination's database in a transaction of its own and keeps the transaction, with the locks stmt took,
// until release is called or the test ends.
func (d *destination) hold(t *testing.T, stmt string) (release func()) {
	t.Helper()
	ctx := context.Background()
	c, err := pgx.Connect(ctx, testenv.PgDSN(t, d.stack.Database()))
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release = func() { once.Do(func() { _ = c.Close(ctx) }) } // the server rolls back the transaction of a closed session
	t.Cleanup(release)
	tx, err := c.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, stmt); err != nil {
		t.Fatalf("%s: %v", stmt, err)
	}
	return release
}

// schemaGateKey is the advisory lock at which gateSchemaSteps holds a step.
const schemaGateKey = 21021

// gateSchemaSteps installs, in the destination's database, an event trigger that holds the first DDL command of a schema step at the
// advisory lock schemaGateKey once after steps are recorded in schema_migration, and takes that lock. The command waits inside its
// step's transaction (or, for a step without one, before its statement), which commits nothing until it ends. release opens the gate;
// drop removes the trigger. Both run at the test's end at the latest.
func (d *destination) gateSchemaSteps(t *testing.T, after int) (release, drop func()) {
	t.Helper()
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, testenv.PgDSN(t, d.stack.Database()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })
	for _, stmt := range []string{
		fmt.Sprintf(`CREATE FUNCTION public.quader_test_schema_gate() RETURNS event_trigger LANGUAGE plpgsql
			SECURITY DEFINER SET search_path = pg_catalog AS $$
			DECLARE n bigint;
			BEGIN
				IF to_regclass('quader.schema_migration') IS NULL THEN RETURN; END IF;
				EXECUTE 'SELECT count(*) FROM quader.schema_migration' INTO n;
				IF n >= %d THEN PERFORM pg_advisory_xact_lock(%d); END IF;
			END $$`, after, schemaGateKey),
		`CREATE EVENT TRIGGER quader_test_schema_gate ON ddl_command_start EXECUTE FUNCTION public.quader_test_schema_gate()`,
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatalf("the schema gate: %v", err)
		}
	}
	holder, err := pgx.Connect(ctx, testenv.PgDSN(t, d.stack.Database()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, "SELECT pg_advisory_lock($1)", schemaGateKey); err != nil {
		t.Fatal(err)
	}
	var rOnce, dOnce sync.Once
	release = func() { rOnce.Do(func() { _ = holder.Close(ctx) }) } // a closed session's advisory locks are gone
	drop = func() {
		dOnce.Do(func() {
			for _, stmt := range []string{"DROP EVENT TRIGGER quader_test_schema_gate", "DROP FUNCTION public.quader_test_schema_gate()"} {
				if _, err := admin.Exec(ctx, stmt); err != nil {
					t.Errorf("%s: %v", stmt, err)
				}
			}
		})
	}
	t.Cleanup(release)
	return release, drop
}

// writeGate is a TLS reverse proxy in front of the stack's store that holds every write into a path under prefix after the first
// pass of them, until open is called. A held write whose client went away meanwhile is dropped, not sent on.
type writeGate struct {
	url     string
	writes  atomic.Int64
	pass    int64
	held    chan struct{}
	heldOne sync.Once
	opened  chan struct{}
	openOne sync.Once
}

func newWriteGate(t *testing.T, prefix string, pass int64) *writeGate {
	t.Helper()
	store, err := url.Parse(testenv.S3Config(t).Endpoint)
	if err != nil {
		t.Fatal(err)
	}
	g := &writeGate{pass: pass, held: make(chan struct{}), opened: make(chan struct{})}
	rp := httputil.NewSingleHostReverseProxy(store) // keeps the Host header the client signed
	rp.Transport = &http.Transport{TLSClientConfig: testenv.TLSConfig(t)}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.Contains(r.URL.Path, prefix) && g.writes.Add(1) > g.pass {
			g.heldOne.Do(func() { close(g.held) })
			select {
			case <-g.opened:
			case <-r.Context().Done():
				return
			}
			if r.Context().Err() != nil {
				return
			}
		}
		rp.ServeHTTP(w, r)
	}))
	ca := tlstest.LoadCA(t, testenv.CAFile(t), filepath.Join(testenv.CertDir(t), "ca.key"))
	leaf := ca.Issue(t, tlstest.Options{IPs: []net.IP{net.IPv4(127, 0, 0, 1)}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{leaf.TLS}, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	t.Cleanup(g.open) // a held write ends before the server closes
	g.url = srv.URL
	return g
}

// holding reports whether the gate holds a write.
func (g *writeGate) holding() bool {
	select {
	case <-g.held:
		return true
	default:
		return false
	}
}

// open lets every held and later write through.
func (g *writeGate) open() { g.openOne.Do(func() { close(g.opened) }) }

// TestR_BAK_020_CommandExitCodes runs the quader binary for the exit codes of a restore that does not start.
func TestR_BAK_020_CommandExitCodes(t *testing.T) {
	src := newSource(t, 4)
	id := string(src.id)

	t.Run("R-BAK-020 --check exits 0, a key ring without the backup's key ID exits 6 with the message on stderr", func(t *testing.T) {
		src := src.at(t)
		dst := src.destination()
		p := dst.startQuader(t, "restore-check", "restore", id, "--check", "--skip-revocation-journal")
		if code := p.wait(t, time.Minute); code != 0 {
			t.Fatalf("--check exit %d\n%s%s", code, p.stdout.String(), p.stderr.String())
		}
		if !strings.Contains(p.stdout.String(), "every precondition holds") {
			t.Errorf("stdout = %q", p.stdout.String())
		}
		if n := dst.relations(); n != 0 {
			t.Fatalf("--check created %d relations", n)
		}

		other := src.destination("QUADER_SECRETS_ENCRYPTION_KEY_FILES=[\""+src.stack.KeyFile("2026-09.key", bytes.Repeat([]byte{1}, 32))+"\"]", "QUADER_SECRETS_ACTIVE_KEY_ID=2026-09")
		p = other.startQuader(t, "restore-keys", "restore", id, "--skip-revocation-journal")
		if code := p.wait(t, time.Minute); code != 6 {
			t.Fatalf("exit %d, want 6\n%s", code, p.stderr.String())
		}
		if !strings.Contains(p.stderr.String(), "key ring does not match backup: missing key 2026-10") {
			t.Errorf("stderr = %q", p.stderr.String())
		}
		if n := other.relations(); n != 0 {
			t.Fatalf("the database holds %d relations", n)
		}
	})

	t.Run("R-BAK-021 the whole command restores and a second pod after the first finished exits 0 saying so", func(t *testing.T) {
		src := src.at(t)
		dst := src.destination()
		p := dst.startQuader(t, "restore-one", "restore", id, "--skip-revocation-journal", "--json")
		if code := p.wait(t, 3*time.Minute); code != 0 {
			t.Fatalf("exit %d\n%s%s", code, p.stdout.String(), p.stderr.String())
		}
		// R-BAK-021: with --json standard output is the report and nothing else; the warning and the next steps are on standard error.
		var rep backup.RestoreReport
		if err := json.Unmarshal(p.stdout.Bytes(), &rep); err != nil || rep.BackupID != src.id || rep.Journal != "skipped" {
			t.Errorf("stdout is no report: %v\n%s", err, p.stdout.String())
		}
		for _, want := range []string{"WARNING: the revocation journal was not replayed", "next steps:"} {
			if !strings.Contains(p.stderr.String(), want) {
				t.Errorf("stderr lacks %q:\n%s", want, p.stderr.String())
			}
		}
		if n := dst.stack.Number("SELECT count(*) FROM items"); n != 4 {
			t.Errorf("%d items", n)
		}
		p = dst.startQuader(t, "restore-two", "restore", id, "--skip-revocation-journal")
		if code := p.wait(t, time.Minute); code != 0 {
			t.Fatalf("second restore exit %d, want 0\n%s", code, p.stderr.String())
		}
		if !strings.Contains(p.stdout.String(), "already restored") {
			t.Errorf("stdout = %q", p.stdout.String())
		}
	})
}
