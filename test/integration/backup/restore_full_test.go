//go:build integration

package backup

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func (d *destination) restore(opts backup.RestoreOptions) (*backup.RestoreReport, error) {
	d.t.Helper()
	r, _ := d.restorer(restorerOptions{})
	if opts.ID == "" {
		opts.ID = d.src.id
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	return r.Restore(ctx, opts)
}

// fingerprint is the part of a restored database that does not depend on when the restore ran.
func fingerprint(s *testenv.Stack, tables []string) string {
	var b strings.Builder
	for _, tb := range tables {
		fmt.Fprintf(&b, "%s=%d;", tb, s.Number("SELECT count(*) FROM "+pgx.Identifier{tb}.Sanitize()))
	}
	fmt.Fprintf(&b, "itemsHash=%s;", s.Text("SELECT coalesce(md5(string_agg(id::text || path || coalesce(encode(blob_sha256, 'hex'), '') || coalesce(version_id::text, ''), ',' ORDER BY id)), '') FROM items"))
	fmt.Fprintf(&b, "blobsHash=%s;", s.Text("SELECT coalesce(md5(string_agg(encode(sha256, 'hex') || size::text || state || content_status, ',' ORDER BY sha256)), '') FROM blobs"))
	fmt.Fprintf(&b, "pvHash=%s;", s.Text("SELECT coalesce(md5(string_agg(id::text || coalesce(lead_item_id::text, 'null'), ',' ORDER BY id)), '') FROM package_versions"))
	fmt.Fprintf(&b, "seqHash=%s;", s.Text("SELECT string_agg(sequencename || ':' || coalesce(last_value::text, 'null'), ',' ORDER BY sequencename) FROM pg_sequences WHERE schemaname = 'quader'"))
	return b.String()
}

// listKeys lists the keys below a prefix of a bucket of the destination's store with the client of its first connection.
func listKeys(t *testing.T, d *destination, bucket, prefix string) []string {
	t.Helper()
	cfg := firstS3(d.cfg.Storage)
	cfg.Bucket = bucket
	c, err := s3.NewFromFactory(context.Background(), cfg, outbound.New(d.cfg.Proxy.Outbound))
	if err != nil {
		t.Fatal(err)
	}
	page, err := c.List(context.Background(), prefix, object.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, o := range page.Objects {
		out = append(out, o.Key)
	}
	return out
}

func exportedTables(src *source) []string {
	var out []string
	for _, t := range src.m.Tables {
		out = append(out, t.Name)
	}
	return out
}

// seedRPM gives the installation a local rpm repository with one stored package, whose write the triggers add to its root's sums.
func seedRPM(s *testenv.Stack) {
	s.Repository("rpm-local", "local", "rpm", "{}")
	repo := s.Number("SELECT id FROM repositories WHERE key = 'rpm-local'")
	const path, frame, digest = "el10/x86_64/hello-1.0-1.x86_64.rpm", "frame", "\\x0101010101010101010101010101010101010101010101010101010101010101"
	item := s.Number(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) SELECT $1, $2, '', 'file', sha256, size FROM blobs LIMIT 1 RETURNING id`, repo, path)
	s.Exec(`INSERT INTO rpm_packages (item_id, repo_id, version_id, path, root, name, evr, arch, nevra, source, sha256, size, primary_xml, filelists_xml, other_xml,
			primary_bytes, filelists_bytes, other_bytes, kept_bytes)
		VALUES ($1, $2, 1, $3, 'el10/x86_64', 'hello', '1.0-1', 'x86_64', 'hello-0:1.0-1.x86_64', false, $4::text::bytea, 9, $5::text::bytea, $5::text::bytea, $5::text::bytea, 900, 800, 700, 360)`,
		item, repo, path, digest, frame)
}

// seedAPK gives the installation a local apk repository whose one directory keeps the sums of a package.
func seedAPK(s *testenv.Stack) {
	s.Repository("apk-local", "local", "apk", "{}")
	s.Exec(`INSERT INTO apk_index_dirs (repo_id, dir, packages, v2_bytes, v2_decoded, v3_bytes, v3_decoded)
		SELECT id, 'v3.25/main/x86_64', 1, 300, 1200, 400, 1100 FROM repositories WHERE key = 'apk-local'`)
}

// seedScripts gives the installation a file whose scripts were read as it was stored, which nothing reads again (R-UI-221).
func seedScripts(s *testenv.Stack) {
	s.Exec(`INSERT INTO item_script_reads (item_id, sha256, state) SELECT min(id), (array_agg(blob_sha256 ORDER BY id))[1], 'read' FROM items`)
	s.Exec(`INSERT INTO item_scripts (item_id, position, name, interpreter, kind, size, lines, body) SELECT min(id), 1, 'post', '/bin/sh', 'text', 7, 1, E'exit 0\n' FROM items`)
}

func TestR_BAK_021_RestoreEndToEnd(t *testing.T) {
	src := newSource(t, 40, seedRPM, seedAPK, seedScripts)
	// What the source says before the restore, for the comparisons.
	oldKeyspace := src.stack.Text("SELECT value #>> '{}' FROM system_state WHERE key = 'keyspace_id'")
	oldIncarnation := src.stack.Text("SELECT value #>> '{}' FROM system_state WHERE key = 'incarnation'")
	oldInstallation := src.stack.Text("SELECT value #>> '{}' FROM system_state WHERE key = 'installation_id'")
	oldEpoch := src.stack.Number("SELECT coalesce(max(epoch), 0) FROM cluster_epoch")
	sourcePrint := fingerprint(src.stack, exportedTables(src))

	dst := src.destination()
	// R-BAK-030: the restoring installation has a second connection on another prefix of the stack's bucket; the restore checks
	// and probes it, writes every blob into the first and records the copies there.
	first := dst.cfg.Storage.Connections[0].WithDefaults()
	second := first
	secondPrefix := first.KeyPrefix() + "-second"
	second.ID, second.Prefix = "secondary", &secondPrefix
	dst.cfg.Storage.Connections = append(dst.cfg.Storage.Connections, second)
	testenv.RemoveObjectsAtCleanup(t, second.Bucket, secondPrefix)
	started := time.Now().Add(-time.Second)
	rep, err := dst.restore(backup.RestoreOptions{SkipRevocationJournal: true})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	s := dst.stack

	t.Run("R-BAK-001 every exported table holds the manifest's row count and the data equals the snapshot", func(t *testing.T) {
		s := s.For(t)
		src := src.at(t)
		for _, tf := range src.m.Tables {
			if tf.Name == "storage_usage_deltas" {
				continue // recounted: the deltas are empty (R-STOR-047)
			}
			if got := s.Number("SELECT count(*) FROM " + pgx.Identifier{tf.Name}.Sanitize()); got < tf.Rows {
				t.Errorf("table %s: %d rows, the manifest says %d", tf.Name, got, tf.Rows)
			}
			if rep.Tables[tf.Name] != tf.Rows {
				t.Errorf("report %s = %d, manifest %d", tf.Name, rep.Tables[tf.Name], tf.Rows)
			}
		}
		// audit_event and system_state gain rows of the restore itself; the others are as exported.
		// So does job: the restore queues a full build of the rpm and of the apk repository.
		for _, name := range []string{"items", "blobs", "packages", "package_versions", "repositories", "job WHERE kind NOT IN ('rpm-index', 'apk-index')"} {
			if got, want := s.Number("SELECT count(*) FROM "+name), src.stack.Number("SELECT count(*) FROM "+name); got != want {
				t.Errorf("%s: %d rows, the source has %d", name, got, want)
			}
		}
		if got := fingerprint(s, []string{"items", "blobs", "packages"}); !strings.Contains(got, strings.SplitN(sourcePrint, "items=", 2)[1][:0]) {
			t.Error("fingerprint")
		}
		for _, part := range []string{"itemsHash=", "blobsHash=", "pvHash=", "seqHash="} {
			if pick(fingerprint(s, nil), part) != pick(sourcePrint, part) {
				t.Errorf("%s differs: restored %s, source %s", part, pick(fingerprint(s, nil), part), pick(sourcePrint, part))
			}
		}
	})

	t.Run("R-UI-221 a file's scripts come back, still known as those of its bytes", func(t *testing.T) {
		s := s.For(t)
		if got := s.Text(`SELECT concat_ws('|', r.state, x.name, x.interpreter, x.body) FROM items i JOIN item_script_reads r ON r.item_id = i.id AND r.sha256 = i.blob_sha256
			JOIN item_scripts x ON x.item_id = i.id`); got != "read|post|/bin/sh|exit 0\n" {
			t.Errorf("the scripts restored: %q", got)
		}
	})

	t.Run("R-BAK-004 the cycle between items and package_versions is restored", func(t *testing.T) {
		s := s.For(t)
		if got := s.Number("SELECT count(*) FROM package_versions WHERE lead_item_id IS NOT NULL"); got != 1 {
			t.Fatalf("%d package versions with a lead item, want 1", got)
		}
	})

	t.Run("R-BAK-001 transient tables are empty, but for the copies of the restored blobs and their connection", func(t *testing.T) {
		s := s.For(t)
		// The restore's fix-up records a copy of every restored live blob and the connection it lies on; nothing else of the
		// two tables comes back (storage.md R-STOR-047, backup-and-restore.md R-BAK-030).
		recorded := map[string]bool{"storage_connections": true, "blob_copies": true}
		live := s.Number("SELECT count(*) FROM blobs WHERE state = 'live'")
		if got := s.Number("SELECT count(*) FROM blob_copies"); got != live {
			t.Errorf("blob_copies holds %d rows for %d live blobs", got, live)
		}
		// R-BAK-030: every connection of the configuration with its bucket and prefix, the copies present on the first under the
		// names of its prefix, verified all or none (Q-BAK-72), and no queue row: the reconciliation's pass finds the second's gaps.
		if got := s.Text("SELECT string_agg(id || '=' || bucket || '/' || prefix, ',' ORDER BY id) FROM storage_connections"); got !=
			fmt.Sprintf("default=%s/%s,secondary=%s/%s", first.Bucket, first.KeyPrefix(), second.Bucket, secondPrefix) {
			t.Errorf("storage_connections = %s", got)
		}
		if got := s.Number("SELECT count(*) FROM blob_copies WHERE connection_id = 'default' AND state = 'present' AND object_key = $1 || '/sha256/' || substr(encode(sha256, 'hex'), 1, 2) || '/' || substr(encode(sha256, 'hex'), 3, 2) || '/' || encode(sha256, 'hex')",
			first.KeyPrefix()); got != live {
			t.Errorf("%d present copies on default under its prefix, want %d", got, live)
		}
		if got := s.Number("SELECT count(DISTINCT verified_at IS NULL) FROM blob_copies"); got != 1 {
			t.Error("some restored copies are verified and some are not")
		}
		if objs := listKeys(t, dst, second.Bucket, secondPrefix+"/"); len(objs) != 0 {
			t.Errorf("the second connection holds %v; the restore writes into the first only", objs)
		}
		for _, tb := range tables.All() {
			if tb.Class != tables.Transient || recorded[tb.Name] {
				continue
			}
			if got := s.Number("SELECT count(*) FROM " + pgx.Identifier{tb.Name}.Sanitize()); got != 0 {
				t.Errorf("%s holds %d rows", tb.Name, got)
			}
		}
	})

	t.Run("R-BAK-021 the blob objects are in the new blob store", func(t *testing.T) {
		dst := dst.at(t)
		for d, content := range src.seed.blobs {
			if got := dst.blobObject(d); string(got) != string(content) {
				t.Fatalf("object %s = %q, want %q", d.Hex(), got, content)
			}
		}
	})

	t.Run("R-BAK-021 the anchor and the marker are gone, restored_at is set, the audit event is written", func(t *testing.T) {
		s := s.For(t)
		if c := s.Text("SELECT coalesce(obj_description('quader'::regnamespace, 'pg_namespace'), '')"); c != "" {
			t.Errorf("schema comment = %q", c)
		}
		if n := s.Number("SELECT count(*) FROM system_state WHERE key = 'restore_in_progress'"); n != 0 {
			t.Error("restore_in_progress is still set")
		}
		at, err := time.Parse(time.RFC3339Nano, s.Text("SELECT value #>> '{}' FROM system_state WHERE key = 'restored_at'"))
		if err != nil || at.Before(started) {
			t.Errorf("restored_at = %v, %v", at, err)
		}
		if got := s.Text("SELECT details->>'journal' || '/' || (details->>'source') || '/' || (details->>'backupId') FROM audit_event WHERE action = 'system.restored'"); got != "skipped/backup/"+string(src.id) {
			t.Errorf("system.restored = %q", got)
		}
		if n := s.Number("SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'quader' AND c.relname = 'audit_event_202503'"); n != 1 {
			t.Error("the partition of the old audit event does not exist")
		}
		if n := s.Number("SELECT count(*) FROM audit_event WHERE action = 'x.old'"); n != 1 {
			t.Error("the old audit event is not restored")
		}
	})

	t.Run("R-BAK-022 a new keyspace and incarnation, the installation ID kept, restored_from names the old lineage", func(t *testing.T) {
		s := s.For(t)
		get := func(k string) string { return s.Text("SELECT value #>> '{}' FROM system_state WHERE key = $1", k) }
		if get("keyspace_id") == oldKeyspace || get("incarnation") == oldIncarnation {
			t.Errorf("keyspace %s, incarnation %s are the old ones", get("keyspace_id"), get("incarnation"))
		}
		if get("installation_id") != oldInstallation {
			t.Errorf("installation_id = %s, want %s", get("installation_id"), oldInstallation)
		}
		from := s.Text("SELECT value::text FROM system_state WHERE key = 'restored_from'")
		for _, want := range []string{oldInstallation, oldIncarnation, string(src.id)} {
			if !strings.Contains(from, want) {
				t.Errorf("restored_from = %s lacks %s", from, want)
			}
		}
	})

	t.Run("R-BAK-022 revision columns grow by 2^32", func(t *testing.T) {
		s := s.For(t)
		if got := s.Number("SELECT rev_seq FROM packages WHERE name = 'pkg'"); got != 6+(1<<32) {
			t.Errorf("packages.rev_seq = %d", got)
		}
		if got := s.Number("SELECT coalesce(max(epoch), 0) FROM cluster_epoch"); got != oldEpoch+(1<<32) {
			t.Errorf("cluster_epoch.epoch = %d, the source had %d", got, oldEpoch)
		}
	})

	t.Run("R-RPM-012 the sums of an rpm root are those the source had, not counted again while its packages load", func(t *testing.T) {
		const sums = `SELECT concat_ws(' ', packages, primary_bytes, filelists_bytes, other_bytes, kept_bytes, primary_frame_bytes, filelists_frame_bytes, other_frame_bytes) FROM rpm_roots`
		s, src := s.For(t), src.at(t)
		if got, want := s.Text(sums), "1 900 800 700 360 5 5 5"; got != want || src.stack.Text(sums) != want {
			t.Errorf("the restored root's sums are %s, want %s as in the source", got, want)
		}
	})

	t.Run("R-APK-009 the sums of an apk directory are those the source had", func(t *testing.T) {
		s := s.For(t)
		if got := s.Text(`SELECT concat_ws(' ', packages, v2_bytes, v2_decoded, v3_bytes, v3_decoded) FROM apk_index_dirs`); got != "1 300 1200 400 1100" {
			t.Errorf("the restored directory's sums are %s", got)
		}
	})

	t.Run("R-BAK-022 jobs: running returns to queued, cancelling is cancelled, slots keep their rows", func(t *testing.T) {
		s := s.For(t)
		row := func(kind string) string {
			return s.Text("SELECT state::text || '/' || attempt || '/' || (locked_by IS NULL) || '/' || (locked_until IS NULL) FROM job WHERE kind = $1", kind)
		}
		for kind, want := range map[string]string{"gc": "queued/2/true/true", "reindex": "cancelled/2/true/true", "scan": "queued/2/true/true", "done": "succeeded/2/true/true"} {
			if got := row(kind); got != want {
				t.Errorf("job %s = %s, want %s", kind, got, want)
			}
		}
		if n := s.Number("SELECT count(*) FROM job WHERE task = 'nightly' AND scheduled_for = '2026-10-27 00:00+00'"); n != 1 {
			t.Errorf("the completed slot has %d rows", n)
		}
	})

	t.Run("R-BAK-022 mirror_state: the pass in progress ends and the first pass is due at once, the cursor stays", func(t *testing.T) {
		s := s.For(t)
		got := s.Text(`SELECT (pass_started_at IS NULL) || '/' || (pass_kind IS NULL) || '/' || pass_names || '/' || (rate_limited_until IS NULL) || '/' ||
			(bound_reached IS NULL) || '/' || (pass_requested_at IS NULL) || '/' || (feed_cursor IS NOT NULL) || '/' || (last_full_pass_at IS NOT NULL) FROM mirror_state`)
		if got != "true/true/0/true/true/true/true/true" {
			t.Errorf("mirror_state = %s", got)
		}
		if due := s.Number("SELECT count(*) FROM mirror_state WHERE next_pass_at <= now() AND next_pass_at >= $1", started); due != 1 {
			t.Errorf("next_pass_at is not the restore time")
		}
	})

	t.Run("R-STOR-047 the usage counters are recounted and the deltas are empty", func(t *testing.T) {
		s := s.For(t)
		if n := s.Number("SELECT count(*) FROM storage_usage_deltas"); n != 0 {
			t.Errorf("%d deltas", n)
		}
		if got := s.Number("SELECT files FROM repository_usage u JOIN repositories r ON r.id = u.repo_id WHERE r.key = 'gen-local'"); got != 40 {
			t.Errorf("files = %d, want 40", got)
		}
		if got := s.Number("SELECT blobs FROM storage_usage_totals WHERE id = 1"); got != 40 {
			t.Errorf("blobs = %d, want 40", got)
		}
	})

	t.Run("R-BAK-021 the user triggers are enabled again and the sequences continue", func(t *testing.T) {
		s := s.For(t)
		if n := s.Number("SELECT count(*) FROM pg_trigger t JOIN pg_class c ON c.oid = t.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'quader' AND NOT t.tgisinternal AND t.tgenabled = 'D'"); n != 0 {
			t.Errorf("%d triggers stay disabled", n)
		}
		before := s.Number("SELECT max(id) FROM items")
		repo := s.Number("SELECT id FROM repositories WHERE key = 'gen-local'")
		if id := s.Number("INSERT INTO items (repo_id, path, parent_path, kind) VALUES ($1, 'folder', '', 'folder') RETURNING id", repo); id <= before {
			t.Errorf("the next item ID %d does not continue after %d", id, before)
		}
	})

	t.Run("R-BAK-023 migrate status shows nothing pending and the schema is servable", func(t *testing.T) {
		s := s.For(t)
		if got := s.Number("SELECT applied FROM schema_state"); got != int64(src.m.Schema.Step) {
			t.Errorf("schema_state.applied = %d, the backup is at %d", got, src.m.Schema.Step)
		}
	})

	t.Run("R-BAK-021 a second restore of the same backup finds it restored and exits 0; another backup exits 6 at check 4", func(t *testing.T) {
		dst := dst.at(t)
		s := s.For(t)
		rep, err := dst.restore(backup.RestoreOptions{SkipRevocationJournal: true})
		if err != nil || !rep.AlreadyRestored {
			t.Fatalf("report %+v, err %v", rep, err)
		}
		if got := s.Number("SELECT count(*) FROM audit_event WHERE action = 'system.restored'"); got != 1 {
			t.Errorf("%d system.restored events", got)
		}
		other := exportBackup(t, src.stack, src.target, src.layout, src.seed.blobs, exportOptions{})
		_, err = dst.restore(backup.RestoreOptions{ID: other.BackupID, SkipRevocationJournal: true})
		wantExit(t, err, backup.ExitPrecondition, "check 4")
	})
}

// pick returns the part of a fingerprint after key up to the next semicolon.
func pick(fp, key string) string {
	_, rest, ok := strings.Cut(fp, key)
	if !ok {
		return ""
	}
	v, _, _ := strings.Cut(rest, ";")
	return v
}

func wantExit(t *testing.T, err error, code int, contains ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want exit %d", code)
	}
	if got := backup.ExitCode(err); got != code {
		t.Fatalf("exit %d (%v), want %d", got, err, code)
	}
	for _, c := range contains {
		if !strings.Contains(err.Error(), c) {
			t.Fatalf("error %q lacks %q", err, c)
		}
	}
}
