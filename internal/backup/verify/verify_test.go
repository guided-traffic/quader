package verify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
	"github.com/guided-traffic/quader/internal/backup/runstoretest"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/backup/target/targettest"
	"github.com/guided-traffic/quader/internal/errs"
)

type env struct {
	mem *targettest.Mem
	l   format.Layout
	v   *Verifier
}

func newEnv(t *testing.T) *env {
	t.Helper()
	mem := targettest.New()
	l := format.Layout{Prefix: "quader"}
	raw, err := format.NewMarker("inst-1", "inc-1", time.Now()).Encode()
	if err != nil {
		t.Fatal(err)
	}
	mem.Set(l.Marker(), raw)
	return &env{mem: mem, l: l, v: &Verifier{Store: mem, Layout: l}}
}

func (e *env) put(t *testing.T, s fixture.Spec) fixture.Backup {
	t.Helper()
	return fixture.Put(t, e.mem, e.l, s)
}

func (e *env) verify(opts backup.VerifyOptions) (*backup.VerifyReport, error) {
	return e.v.Verify(context.Background(), opts)
}

func findings(rep *backup.VerifyReport) []string {
	out := make([]string, len(rep.Findings))
	for i, f := range rep.Findings {
		out[i] = string(f.Kind) + " " + f.BackupID + " " + f.Object
	}
	return out
}

func wantFindings(t *testing.T, rep *backup.VerifyReport, want ...string) {
	t.Helper()
	got := findings(rep)
	if len(got) != len(want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("findings = %q, want %q", got, want)
		}
	}
}

func TestR_BAK_019_CleanBackupsHaveNoFindings(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a", "b"}})
	e.put(t, fixture.Spec{ID: fixture.ID(2), Blobs: []string{"b", "c"}, Damaged: []string{"gone"}})
	for _, opts := range []backup.VerifyOptions{{ID: fixture.ID(1)}, {Latest: true}, {All: true}, {All: true, Deep: true}} {
		rep, err := e.verify(opts)
		if err != nil || len(rep.Findings) != 0 {
			t.Fatalf("%+v: err %v findings %v", opts, err, rep.Findings)
		}
	}
	rep, _ := e.verify(backup.VerifyOptions{All: true})
	if len(rep.Verified) != 2 {
		t.Fatalf("verified = %v", rep.Verified)
	}
	rep, _ = e.verify(backup.VerifyOptions{Latest: true})
	if len(rep.Verified) != 1 || rep.Verified[0] != fixture.ID(2) {
		t.Fatalf("--latest verified %v", rep.Verified)
	}
}

// R-BAK-019 criterion 1: a pool object removed by hand is a missing finding, exit 5.
func TestR_BAK_019_MissingPoolObjectExits5(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a", "b"}})
	e.mem.Remove(e.l.Pool(fixture.Digest("b")))
	rep, err := e.verify(backup.VerifyOptions{Latest: true})
	if !errors.Is(err, backup.ErrFindings) || backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("err = %v, exit %d", err, backup.ExitCode(err))
	}
	wantFindings(t, rep, "missing "+string(fixture.ID(1))+" "+fixture.Digest("b").Hex())
}

// R-BAK-019 criterion 2: same-length overwrite passes verify, fails verify --deep with digest_mismatch.
func TestR_BAK_019_SameLengthOverwriteNeedsDeep(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"abcd"}})
	e.mem.Set(e.l.Pool(fixture.Digest("abcd")), []byte("abce"))
	if rep, err := e.verify(backup.VerifyOptions{Latest: true}); err != nil || len(rep.Findings) != 0 {
		t.Fatalf("shallow verify: %v %v", err, rep.Findings)
	}
	rep, err := e.verify(backup.VerifyOptions{Latest: true, Deep: true})
	if backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("deep verify exit %d", backup.ExitCode(err))
	}
	wantFindings(t, rep, "digest_mismatch "+string(fixture.ID(1))+" "+fixture.Digest("abcd").Hex())
}

func TestR_BAK_019_SizeMismatchOfAPoolObject(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"abcd"}})
	e.mem.Set(e.l.Pool(fixture.Digest("abcd")), []byte("abc"))
	rep, err := e.verify(backup.VerifyOptions{Latest: true, Deep: true})
	if backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("exit %d", backup.ExitCode(err))
	}
	wantFindings(t, rep, "size_mismatch "+string(fixture.ID(1))+" "+fixture.Digest("abcd").Hex())
}

func TestR_BAK_019_ManifestFilesAreCheckedAgainstTheManifest(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Tables: map[string]string{"a": "aaaa", "b": "bbbb", "c": "cccc"}})
	e.mem.Set(e.l.Table(fixture.ID(1), "a"), []byte("aaax")) // same size, other content
	e.mem.Set(e.l.Table(fixture.ID(1), "b"), []byte("bb"))   // other size
	e.mem.Remove(e.l.Table(fixture.ID(1), "c"))              // gone
	rep, err := e.verify(backup.VerifyOptions{ID: fixture.ID(1)})
	if backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("exit %d", backup.ExitCode(err))
	}
	id := string(fixture.ID(1))
	wantFindings(t, rep,
		"file_checksum_mismatch "+id+" "+e.l.Table(fixture.ID(1), "a"),
		"size_mismatch "+id+" "+e.l.Table(fixture.ID(1), "b"),
		"missing "+id+" "+e.l.Table(fixture.ID(1), "c"))
}

func TestR_BAK_019_BlobListMissingOrChangedIsAFindingAndItsEntriesAreNotTrusted(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a"}})
	e.put(t, fixture.Spec{ID: fixture.ID(2), Blobs: []string{"b"}})
	e.mem.Remove(e.l.Pool(fixture.Digest("a")))
	e.mem.Remove(e.l.BlobList(fixture.ID(1)))
	other, err := format.EncodeBlobList([]format.BlobEntry{{Digest: fixture.Digest("zzz"), Size: 3}}, 3)
	if err != nil {
		t.Fatal(err)
	}
	e.mem.Set(e.l.BlobList(fixture.ID(2)), other)
	rep, err := e.verify(backup.VerifyOptions{All: true})
	if backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("exit %d", backup.ExitCode(err))
	}
	// --all goes newest first; neither list is trusted, so the pool object missing for backup 1 is not reported.
	wantFindings(t, rep,
		"file_checksum_mismatch "+string(fixture.ID(2))+" "+e.l.BlobList(fixture.ID(2)),
		"missing "+string(fixture.ID(1))+" "+e.l.BlobList(fixture.ID(1)),
	)
}

func TestR_BAK_019_FindingsOfTwoBackupsSharingAMissingObject(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"shared"}})
	e.put(t, fixture.Spec{ID: fixture.ID(2), Blobs: []string{"shared"}})
	e.mem.Remove(e.l.Pool(fixture.Digest("shared")))
	before := e.mem.Calls["head"]
	rep, err := e.verify(backup.VerifyOptions{All: true})
	if backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("exit %d", backup.ExitCode(err))
	}
	d := fixture.Digest("shared").Hex()
	wantFindings(t, rep, "missing "+string(fixture.ID(2))+" "+d, "missing "+string(fixture.ID(1))+" "+d)
	// One HEAD for the shared digest and one per backup with a finding, whose manifest is looked for again (Q-BAK-85): the pool
	// object is checked once.
	if heads := e.mem.Calls["head"] - before; heads != 3 {
		t.Fatalf("head requests = %d, want 1 for a digest listed by two backups and 2 for the manifests", heads)
	}
}

func TestR_BAK_019_DamagedBlobsAreNotLookedFor(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a"}, Damaged: []string{"never-copied"}})
	rep, err := e.verify(backup.VerifyOptions{Latest: true, Deep: true})
	if err != nil || len(rep.Findings) != 0 {
		t.Fatalf("err %v findings %v", err, rep.Findings)
	}
}

func TestR_BAK_019_ManifestOfAHigherFormatExits6(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1)})
	raw, _ := e.mem.Data(e.l.Manifest(fixture.ID(1)))
	e.mem.Set(e.l.Manifest(fixture.ID(1)), []byte(strings.Replace(string(raw), `"format": 1`, `"format": 2`, 1)))
	_, err := e.verify(backup.VerifyOptions{ID: fixture.ID(1)})
	if backup.ExitCode(err) != backup.ExitPrecondition || !strings.Contains(err.Error(), "format") {
		t.Fatalf("exit %d, err %v", backup.ExitCode(err), err)
	}
}

func TestR_BAK_019_UnreadableManifestIsAFinding(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1)})
	e.mem.Set(e.l.Manifest(fixture.ID(1)), []byte(`{not json`))
	rep, err := e.verify(backup.VerifyOptions{ID: fixture.ID(1)})
	if backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("exit %d err %v", backup.ExitCode(err), err)
	}
	wantFindings(t, rep, "file_checksum_mismatch "+string(fixture.ID(1))+" "+e.l.Manifest(fixture.ID(1)))
}

func TestR_BAK_019_AnUnknownBackupExits2(t *testing.T) {
	e := newEnv(t)
	if _, err := e.verify(backup.VerifyOptions{ID: fixture.ID(4)}); backup.ExitCode(err) != backup.ExitUsage {
		t.Fatalf("exit %d err %v", backup.ExitCode(err), err)
	}
}

// Q-BAK-85: a target without a complete backup is the worst answer a verification gives, a finding (exit 5) that reaches
// QuaderBackupVerifyFindings, not a usage error.
func TestR_BAK_019_AnEmptyTargetIsAFinding(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1)})
	e.mem.Remove(e.l.Manifest(fixture.ID(1))) // an incomplete directory is no backup
	for _, opts := range []backup.VerifyOptions{{Latest: true}, {All: true}} {
		rep, err := e.verify(opts)
		if backup.ExitCode(err) != backup.ExitFindings || rep.NewestBackup != nil || rep.CompleteBackups != 0 {
			t.Fatalf("%+v: exit %d err %v rep %+v", opts, backup.ExitCode(err), err, rep)
		}
		wantFindings(t, rep, "missing  "+e.l.BackupsPrefix())
		if rep.Findings[0].Detail != "the target holds no complete backup" {
			t.Fatalf("detail %q", rep.Findings[0].Detail)
		}
	}
}

func TestR_BAK_019_ManifestMustNameTheTargetsInstallation(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Installation: "someone-else"})
	rep, err := e.verify(backup.VerifyOptions{ID: fixture.ID(1)})
	if backup.ExitCode(err) != backup.ExitFindings || len(rep.Findings) != 1 || !strings.Contains(rep.Findings[0].Detail, "someone-else") {
		t.Fatalf("exit %d, %+v", backup.ExitCode(err), rep)
	}

	// After an adoption the marker names the new installation and the earlier backups are those of the predecessor.
	m := format.NewMarker("inst-1", "inc-1", time.Now()).Adopt("inst-2", "inc-2", time.Now())
	raw, _ := m.Encode()
	e.mem.Set(e.l.Marker(), raw)
	if rep, err := e.verify(backup.VerifyOptions{ID: fixture.ID(1)}); err != nil || len(rep.Findings) != 0 {
		t.Fatalf("adopted marker: %v %+v", err, rep)
	}
}

func TestR_BAK_019_MissingMarkerIsAFinding(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1)})
	e.mem.Remove(e.l.Marker())
	rep, err := e.verify(backup.VerifyOptions{ID: fixture.ID(1)})
	if backup.ExitCode(err) != backup.ExitFindings {
		t.Fatalf("exit %d", backup.ExitCode(err))
	}
	wantFindings(t, rep, "missing  "+e.l.Marker())
}

func TestR_BAK_019_ManyObjectsAreCheckedInParallelWithoutLosingFindings(t *testing.T) {
	e := newEnv(t)
	var blobs []string
	for i := range 300 {
		blobs = append(blobs, "blob-"+string(rune('a'+i%26))+strings.Repeat("x", i))
	}
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: blobs})
	for i := 0; i < 300; i += 7 {
		e.mem.Remove(e.l.Pool(fixture.Digest(blobs[i])))
	}
	rep, err := e.verify(backup.VerifyOptions{Latest: true, Deep: true})
	if backup.ExitCode(err) != backup.ExitFindings || len(rep.Findings) != 43 {
		t.Fatalf("exit %d, %d findings", backup.ExitCode(err), len(rep.Findings))
	}
}

// Q-BAK-85: a verification records one row at its end, with its scope, trigger, the newest backup of the listing and every finding
// counted; the stored report keeps the first 1,000 findings.
func TestR_BAK_019_AVerificationIsRecordedOnceAtItsEnd(t *testing.T) {
	e := newEnv(t)
	rec := &runstoretest.Verifications{}
	e.v.Record, e.v.Target, e.v.Pod, e.v.JobName, e.v.QuaderVersion = rec, "s3://b/quader", "pod-1", "quader-backup-verify-1", "0.4.0"
	e.v.NewID = func() string { return "00000000-0000-7000-8000-000000000001" }
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a"}})
	b2 := e.put(t, fixture.Spec{ID: fixture.ID(2), Blobs: []string{"b"}})
	e.mem.Remove(e.l.Pool(fixture.Digest("b")))
	if _, err := e.verify(backup.VerifyOptions{Latest: true, Trigger: backup.TriggerSchedule}); backup.ExitCode(err) != backup.ExitFindings {
		t.Fatal(err)
	}
	rows := rec.Rows()
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	r := rows[0]
	if r.State != backup.StateCompleted || r.Trigger != backup.TriggerSchedule || r.Scope != backup.ScopeLatest || r.Deep || r.FindingsCount != 1 ||
		r.CompleteBackups != 2 || r.NewestBackupID != string(fixture.ID(2)) || r.NewestSnapshotAt == nil || !r.NewestSnapshotAt.Equal(b2.Manifest.SnapshotAt) ||
		r.Pod != "pod-1" || r.JobName != "quader-backup-verify-1" || r.Target != "s3://b/quader" || len(r.Error) != 0 {
		t.Fatalf("row = %+v", r)
	}
	var got backup.VerifyReport
	if err := json.Unmarshal(r.Result, &got); err != nil || len(got.Findings) != 1 || got.Findings[0].Kind != backup.FindingMissing || got.FindingsTruncated {
		t.Fatalf("result %s: %v", r.Result, err)
	}

	// A verification that fails (an unknown format) records failed with the code; a manual one by its ID records scope backup.
	raw, _ := e.mem.Data(e.l.Manifest(fixture.ID(1)))
	e.mem.Set(e.l.Manifest(fixture.ID(1)), []byte(strings.Replace(string(raw), `"format": 1`, `"format": 2`, 1)))
	e.v.NewID = func() string { return "00000000-0000-7000-8000-000000000002" }
	if _, err := e.verify(backup.VerifyOptions{ID: fixture.ID(1)}); backup.ExitCode(err) != backup.ExitPrecondition {
		t.Fatal(err)
	}
	rows = rec.Rows()
	if len(rows) != 2 || rows[1].State != backup.StateFailed || rows[1].Scope != backup.ScopeBackup || rows[1].Trigger != backup.TriggerManual ||
		!strings.Contains(string(rows[1].Error), backup.CodeFormatUnknown) {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestR_BAK_019_TheRecordKeepsTheFirstThousandFindings(t *testing.T) {
	e := newEnv(t)
	rec := &runstoretest.Verifications{}
	e.v.Record, e.v.NewID = rec, func() string { return "00000000-0000-7000-8000-000000000001" }
	var blobs []string
	for i := range 1005 {
		blobs = append(blobs, fmt.Sprintf("b%d", i))
	}
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: blobs})
	for _, b := range blobs {
		e.mem.Remove(e.l.Pool(fixture.Digest(b)))
	}
	rep, err := e.verify(backup.VerifyOptions{Latest: true})
	if backup.ExitCode(err) != backup.ExitFindings || len(rep.Findings) != 1005 || rep.FindingsTruncated {
		t.Fatalf("the command's report keeps every finding: %d, truncated %v, %v", len(rep.Findings), rep.FindingsTruncated, err)
	}
	r := rec.Rows()[0]
	var stored backup.VerifyReport
	if err := json.Unmarshal(r.Result, &stored); err != nil || len(stored.Findings) != backup.MaxStoredFindings || !stored.FindingsTruncated || r.FindingsCount != 1005 {
		t.Fatalf("stored %d findings, truncated %v, count %d: %v", len(stored.Findings), stored.FindingsTruncated, r.FindingsCount, err)
	}
}

// Q-BAK-85: a backup that retention deleted while it was being verified has no findings, only an entry in superseded, and its pool
// objects are not marked.
func TestR_BAK_019_ABackupDeletedDuringTheVerificationIsSuperseded(t *testing.T) {
	e := newEnv(t)
	marks := &recMarks{}
	e.v.Marks = marks
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"old"}})
	e.put(t, fixture.Spec{ID: fixture.ID(2), Blobs: []string{"new"}})
	// retention of a create that finished meanwhile: the manifest of backup 1 goes first, then its pool object; the listing of the
	// verification had seen it.
	e.v.Store = hookStore{Store: e.mem, head: func(key string) {
		if key == e.l.Pool(fixture.Digest("old")) {
			e.mem.Remove(e.l.Manifest(fixture.ID(1)))
			e.mem.Remove(key)
		}
	}}
	rep, err := e.verify(backup.VerifyOptions{All: true})
	if err != nil || len(rep.Findings) != 0 || len(rep.Superseded) != 1 || rep.Superseded[0] != fixture.ID(1) || len(marks.marks) != 0 {
		t.Fatalf("err %v, findings %v, superseded %v, marks %v", err, rep.Findings, rep.Superseded, marks.marks)
	}
}

// R-BAK-013 and Q-BAK-85: a verification has no run row and no heartbeat; one without progress for the stall timeout ends failed
// with stalled, exit 75, and records it.
func TestR_BAK_013_AVerificationWithoutProgressStalls(t *testing.T) {
	e := newEnv(t)
	rec := &runstoretest.Verifications{}
	e.v.Record, e.v.NewID, e.v.Stall = rec, func() string { return "00000000-0000-7000-8000-000000000001" }, 50*time.Millisecond
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a"}})
	e.v.Store = hookStore{Store: e.mem, head: func(key string) {
		if key == e.l.Pool(fixture.Digest("a")) {
			time.Sleep(300 * time.Millisecond) // the store hangs and does not look at the context
		}
	}}
	_, err := e.verify(backup.VerifyOptions{Latest: true})
	if backup.ExitCode(err) != backup.ExitTemporary || backup.ErrorCode(err) != backup.CodeStalled {
		t.Fatalf("exit %d code %s: %v", backup.ExitCode(err), backup.ErrorCode(err), err)
	}
	if rows := rec.Rows(); len(rows) != 1 || rows[0].State != backup.StateFailed || !strings.Contains(string(rows[0].Error), backup.CodeStalled) {
		t.Fatalf("rows = %+v", rows)
	}
}

// Q-BAK-85: what a failure to record means depends on the trigger. A manual verification logs it and ends by its findings; a
// scheduled one fails: exit 75 for a database that does not answer, exit 2 for a login that may not write the record.
func TestR_BAK_019_AScheduledVerificationThatCannotBeRecordedFails(t *testing.T) {
	e := newEnv(t)
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"a"}})
	down := errs.E(errs.Unavailable, errs.CodeUnavailable, "the database does not answer")
	e.v.Record, e.v.NewID = &runstoretest.Verifications{RecordErr: down}, func() string { return "00000000-0000-7000-8000-000000000001" }
	if rep, err := e.verify(backup.VerifyOptions{Latest: true}); err != nil || len(rep.Verified) != 1 {
		t.Fatalf("manual: err %v rep %+v", err, rep)
	}
	if _, err := e.verify(backup.VerifyOptions{Latest: true, Trigger: backup.TriggerSchedule}); backup.ExitCode(err) != backup.ExitTemporary {
		t.Fatalf("schedule, database down: exit %d %v", backup.ExitCode(err), err)
	}
}

// hookStore calls head before every HEAD request of the store it wraps.
type hookStore struct {
	target.Store
	head func(key string)
}

func (h hookStore) Head(ctx context.Context, key string) (target.Object, error) {
	h.head(key)
	return h.Store.Head(ctx, key)
}

func TestR_BAK_019_ThrottleSpacesTheDownloads(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newLimiter(1000)
	l.now = func() time.Time { return now }
	ctx := context.Background()
	// The first reservation is due now; each later one is due when the earlier bytes have been paid for.
	if err := l.wait(ctx, 500); err != nil {
		t.Fatal(err)
	}
	if want := now.Add(500 * time.Millisecond); !l.next.Equal(want) {
		t.Fatalf("next = %v, want %v", l.next, want)
	}
	if err := l.wait(ctx, 500); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if want := now.Add(time.Second); !l.next.Equal(want) {
		t.Fatalf("next = %v, want %v", l.next, want)
	}
	if newLimiter(0) != nil {
		t.Fatal("a rate of 0 is unlimited")
	}
	var unlimited *limiter
	if err := unlimited.wait(ctx, 1<<30); err != nil {
		t.Fatal(err)
	}
	// A cancelled context ends a wait.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	slow := newLimiter(1)
	slow.now = func() time.Time { return now }
	_ = slow.wait(ctx, 1)
	if err := slow.wait(cctx, 1); err == nil {
		t.Fatal("a cancelled wait must fail")
	}
}

// recMarks records the marks of a verification (R-BAK-032 item 8).
type recMarks struct {
	location, runID string
	marks           []backup.PoolMark
}

func (r *recMarks) MarkPool(_ context.Context, location, runID string, marks []backup.PoolMark) error {
	r.location, r.runID, r.marks = location, runID, append(r.marks, marks...)
	return nil
}

func TestR_BAK_032_EveryPoolObjectWithAFindingIsMarkedOnceForTheNextBackup(t *testing.T) {
	e := newEnv(t)
	marks := &recMarks{}
	e.v.Marks, e.v.Location = marks, "https://s3.example/backups/quader"
	e.v.Record, e.v.NewID = &runstoretest.Verifications{}, func() string { return "00000000-0000-7000-8000-000000000003" }
	e.put(t, fixture.Spec{ID: fixture.ID(1), Blobs: []string{"abcd", "kept", "gone"}})
	e.put(t, fixture.Spec{ID: fixture.ID(2), Blobs: []string{"abcd", "kept", "gone"}})
	e.mem.Set(e.l.Pool(fixture.Digest("abcd")), []byte("abce"))
	e.mem.Remove(e.l.Pool(fixture.Digest("gone")))
	if _, err := e.verify(backup.VerifyOptions{All: true, Deep: true}); backup.ExitCode(err) != backup.ExitFindings {
		t.Fatal(err)
	}
	got := map[string]backup.FindingKind{}
	for _, m := range marks.marks {
		if m.Pool != format.PoolPlain {
			t.Fatalf("mark %+v", m)
		}
		got[m.Digest.Hex()] = m.Kind
	}
	if len(marks.marks) != 2 || got[fixture.Digest("abcd").Hex()] != backup.FindingDigestMismatch || got[fixture.Digest("gone").Hex()] != backup.FindingMissing ||
		marks.location != e.v.Location || marks.runID != "00000000-0000-7000-8000-000000000003" {
		t.Fatalf("marks %+v at %q by %q", marks.marks, marks.location, marks.runID)
	}
}
