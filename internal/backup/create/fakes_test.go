package create

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
	"github.com/guided-traffic/quader/internal/backup/tables"
	"github.com/guided-traffic/quader/internal/backup/target"
	"github.com/guided-traffic/quader/internal/backup/target/targettest"
	"github.com/guided-traffic/quader/internal/config"
)

// fakeRuns is an in-memory RunStore with the fencing of the real one.
type fakeRuns struct {
	mu       sync.Mutex
	run      backup.Run
	have     bool
	pins     map[format.Digest]format.BlobEntry
	pinPools map[format.Digest]string // every pool a pin recorded, kept after Finish deletes the pins
	holds    []backup.Hold            // every hold the run had, in order
	taken    *backup.Run              // when set, Begin reports the slot as taken by this run
	fenceOK  bool
	finished backup.State
	result   json.RawMessage
	errJSON  json.RawMessage
}

func newFakeRuns() *fakeRuns {
	return &fakeRuns{pins: map[format.Digest]format.BlobEntry{}, pinPools: map[format.Digest]string{}, fenceOK: true}
}

func (f *fakeRuns) Begin(_ context.Context, r backup.NewRun) (backup.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.taken != nil {
		return backup.Run{}, &backup.ErrSlotTaken{Active: *f.taken}
	}
	f.run = backup.Run{
		ID: r.ID, Operation: r.Operation, BackupID: r.BackupID, State: backup.StateStarting, Hold: backup.HoldNone, Trigger: r.Trigger,
		Pod: r.Pod, LeaseExpiresAt: time.Now().Add(r.Lease),
	}
	f.have = true
	f.holds = []backup.Hold{backup.HoldNone}
	return f.run, nil
}

func (f *fakeRuns) Get(context.Context, string) (backup.Run, bool, error) { return f.run, f.have, nil }

func (f *fakeRuns) Active(context.Context) (backup.Run, bool, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.taken != nil {
		return *f.taken, true, time.Now(), nil
	}
	return backup.Run{}, false, time.Now(), nil
}

func (f *fakeRuns) Heartbeat(_ context.Context, _ string, expected backup.State, _ backup.Progress, _ *time.Time, _ bool, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.run.State != expected || !f.run.State.Active() {
		return backup.ErrSuperseded
	}
	return nil
}

func (f *fakeRuns) SetState(_ context.Context, _ string, from, to backup.State, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.run.State != from {
		return backup.ErrSuperseded
	}
	f.run.State = to
	return nil
}

func (f *fakeRuns) SetHold(_ context.Context, _ string, from, to backup.Hold) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.run.Hold != from {
		return backup.ErrSuperseded
	}
	f.run.Hold = to
	f.holds = append(f.holds, to)
	return nil
}

func (f *fakeRuns) Fence(_ context.Context, _ string, from, to backup.State, _ time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.fenceOK || f.run.State != from {
		return false, nil
	}
	f.run.State = to
	return true, nil
}

func (f *fakeRuns) AddPins(_ context.Context, _ string, es []format.BlobEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range es {
		f.pins[e.Digest] = e
	}
	return nil
}

func (f *fakeRuns) SetPinPools(_ context.Context, _ string, es []format.BlobEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range es {
		if p, ok := f.pins[e.Digest]; ok {
			p.Pool = e.Pool
			f.pins[e.Digest] = p
			f.pinPools[e.Digest] = e.Pool
		}
	}
	return nil
}

func (f *fakeRuns) Finish(_ context.Context, _ string, s backup.State, res, e json.RawMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.run.State.Active() {
		return backup.ErrSuperseded
	}
	f.run.State, f.run.Hold = s, backup.HoldNone
	f.holds = append(f.holds, backup.HoldNone)
	f.finished, f.result, f.errJSON = s, res, e
	f.pins = map[format.Digest]format.BlobEntry{}
	return nil
}
func (f *fakeRuns) PruneHistory(context.Context, time.Duration) (int64, error) { return 0, nil }

// Pins implements PinReader.
func (f *fakeRuns) Pins(_ context.Context, _ string, after format.Digest, limit int) ([]format.BlobEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []format.BlobEntry
	for d, e := range f.pins {
		if after.Less(d) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Digest.Less(out[j].Digest) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeRuns) Hold() backup.Hold {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.run.Hold
}

// fakeFacts serves the facts and the grant check.
type fakeFacts struct {
	facts  backup.SystemFacts
	grants error
	states map[format.Digest]string // blob row state; absent = gone
}

func (f *fakeFacts) SystemFacts(context.Context) (backup.SystemFacts, error) { return f.facts, nil }
func (f *fakeFacts) CheckGrants(context.Context) error                       { return f.grants }
func (f *fakeFacts) BlobState(_ context.Context, d format.Digest) (string, string, bool, error) {
	s, ok := f.states[d]
	return s, "ok", ok, nil
}

// fakeSnap is a snapshotter over fixed tables and blobs.
type fakeSnap struct {
	runs       *fakeRuns
	tables     []backup.TableInfo
	rows       map[string]string
	blobs      []format.BlobEntry
	openErr    error
	exportErr  error
	holdAtOpen backup.Hold
	opened     bool
	closed     bool
	released   bool
	onExport   func(ctx context.Context)
	keys       []backup.StorageKeyState // the rows of storage_keys the snapshot holds
}

func (s *fakeSnap) Open(ctx context.Context, _ backup.SnapshotOptions, onLocked func(context.Context) error) (backup.Snapshot, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	if err := onLocked(ctx); err != nil {
		return nil, err
	}
	s.holdAtOpen, s.opened = s.runs.Hold(), true
	return s, nil
}

func (s *fakeSnap) Info() backup.SnapshotInfo {
	return backup.SnapshotInfo{
		At: time.Now(), ServerVersion: "17.6", KeyIDs: []string{"2026-10"}, Tables: s.tables, StorageKeys: s.keys,
		Schema: format.SchemaInfo{Step: 2, Steps: []format.SchemaStep{{Step: 1, Name: "a", SHA256: "00"}, {Step: 2, Name: "b", SHA256: "11"}}},
	}
}

func (s *fakeSnap) Referenced(context.Context) (format.BlobIterator, error) {
	es := append([]format.BlobEntry(nil), s.blobs...)
	sort.Slice(es, func(i, j int) bool { return es[i].Digest.Less(es[j].Digest) })
	return &format.EntryList{Entries: es}, nil
}

func (s *fakeSnap) ExportTable(ctx context.Context, t backup.TableInfo, w io.Writer) (int64, error) {
	if s.onExport != nil {
		s.onExport(ctx)
	}
	if s.exportErr != nil {
		return 0, s.exportErr
	}
	n, err := io.WriteString(w, s.rows[t.Name])
	_ = n
	return int64(bytes.Count([]byte(s.rows[t.Name]), []byte("\n"))), err
}

func (s *fakeSnap) Sequences(context.Context) ([]format.Sequence, error) {
	return []format.Sequence{{Name: "items_id_seq", LastValue: 7, IsCalled: true}}, nil
}
func (s *fakeSnap) ReleaseMigrationLock(context.Context) error { s.released = true; return nil }
func (s *fakeSnap) Close(context.Context) error                { s.closed = true; return nil }

// fakeSource serves the copies of the source's connections: default, on the target's endpoint, and secondary, on another one.
// A copy row and its object are kept apart, so a test can delete the object behind the row's back.
type fakeSource struct {
	data   map[format.Digest][]byte // the objects of connection default
	second map[format.Digest][]byte // the objects of connection secondary
	rows   map[format.Digest][]string
	sizes  map[format.Digest]int64
	down   map[string]bool // connections that answer every request with a failure of the connection
	drain  map[string]bool
	heads  map[string]int // Stat calls per connection
	// enc names the connections that are encrypted, meta the record of each encrypted object and keys the storage key of each
	// encrypted copy row (R-BAK-031, R-BAK-032).
	enc  map[string]bool
	meta map[string]map[format.Digest]map[string]string
	keys map[string]map[format.Digest]string
	// etag is the entity tag Stat answers for each connection's objects; empty when unset.
	etag map[string]string
	mu   sync.Mutex
}

func newFakeSource() *fakeSource {
	return &fakeSource{
		data: map[format.Digest][]byte{}, second: map[format.Digest][]byte{}, rows: map[format.Digest][]string{},
		sizes: map[format.Digest]int64{}, down: map[string]bool{}, drain: map[string]bool{}, heads: map[string]int{},
		enc: map[string]bool{}, meta: map[string]map[format.Digest]map[string]string{}, keys: map[string]map[format.Digest]string{},
		etag: map[string]string{},
	}
}

func (s *fakeSource) objects(conn string) map[format.Digest][]byte {
	if conn == "secondary" {
		return s.second
	}
	return s.data
}

// object is the object of a digest on a connection, the server-side copy's view of the bucket named by the connection.
func (s *fakeSource) object(conn string, d format.Digest) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.objects(conn)[d]
	return b, ok
}

func (s *fakeSource) Copies(_ context.Context, digests []format.Digest) (map[format.Digest][]backup.SourceCopy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[format.Digest][]backup.SourceCopy{}
	for _, d := range digests {
		for _, conn := range s.rows[d] {
			pos := map[string]int{"default": 1, "secondary": 2}[conn]
			size := s.sizes[d]
			if s.enc[conn] {
				size = int64(len(s.objects(conn)[d]))
			}
			out[d] = append(out[d], backup.SourceCopy{
				Connection: conn, Key: d.Hex(), StoredSize: size, ServerSide: conn == "default", Position: pos,
				Drain: s.drain[conn], Encrypted: s.enc[conn], StorageKeyID: s.keys[conn][d],
			})
		}
	}
	return out, nil
}

func (s *fakeSource) Stat(_ context.Context, c backup.SourceCopy) (backup.SourceObject, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heads[c.Connection]++
	if s.down[c.Connection] {
		return backup.SourceObject{}, fmt.Errorf("%w: 503", backup.ErrCopyUnavailable)
	}
	d, _ := format.ParseDigest(c.Key)
	b, ok := s.objects(c.Connection)[d]
	if !ok {
		return backup.SourceObject{}, backup.ErrBlobNotFound
	}
	return backup.SourceObject{Size: int64(len(b)), Metadata: s.meta[c.Connection][d], ETag: s.etag[c.Connection]}, nil
}

func (s *fakeSource) Open(_ context.Context, c backup.SourceCopy, off, length int64) (io.ReadCloser, backup.SourceObject, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down[c.Connection] {
		return nil, backup.SourceObject{}, fmt.Errorf("%w: 503", backup.ErrCopyUnavailable)
	}
	d, _ := format.ParseDigest(c.Key)
	b, ok := s.objects(c.Connection)[d]
	if !ok {
		return nil, backup.SourceObject{}, backup.ErrBlobNotFound
	}
	end := int64(len(b))
	if length >= 0 {
		end = min(off+length, end)
	}
	return io.NopCloser(bytes.NewReader(b[off:end])), backup.SourceObject{Size: int64(len(b)), Metadata: s.meta[c.Connection][d]}, nil
}

func (s *fakeSource) Ref(c backup.SourceCopy) target.ObjectRef {
	return target.ObjectRef{Bucket: c.Connection, Key: c.Key, Size: c.StoredSize}
}

// recEvents records the events; the next failures calls fail instead.
type recEvents struct {
	mu       sync.Mutex
	evs      []audit.Event
	failures int
	calls    int
}

func (r *recEvents) Record(_ context.Context, ev audit.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls++
	if r.failures > 0 {
		r.failures--
		return errors.New("the connection is gone")
	}
	r.evs = append(r.evs, ev)
	return nil
}

func (r *recEvents) types() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, e := range r.evs {
		out = append(out, e.Type)
	}
	return out
}

// outcomes are the outcomes of the recorded events of a type, in order.
func (r *recEvents) outcomes(typ string) []audit.Outcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []audit.Outcome
	for _, e := range r.evs {
		if e.Type == typ {
			out = append(out, e.Outcome)
		}
	}
	return out
}

// wantRecorded holds the run's completed event to what the target holds: the snapshot of the backup's manifest and the SHA-256 of the
// bytes under its key, from which the journal's record is built (R-BAK-014).
func (e *env) wantRecorded(id string) {
	e.t.Helper()
	raw, ok := e.mem.Data("quader/backups/" + id + "/manifest.json")
	if !ok {
		e.t.Fatalf("the target holds no manifest of %s", id)
	}
	e.events.mu.Lock()
	defer e.events.mu.Unlock()
	for _, ev := range e.events.evs {
		if ev.Type != audit.EventBackupCompleted {
			continue
		}
		var d struct {
			BackupID       string    `json:"backupId"`
			SnapshotAt     time.Time `json:"snapshotAt"`
			ManifestSHA256 string    `json:"manifestSha256"`
		}
		if err := json.Unmarshal(ev.Details, &d); err != nil {
			e.t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if d.BackupID != id || !d.SnapshotAt.Equal(e.manifest(id).SnapshotAt) || d.ManifestSHA256 != hex.EncodeToString(sum[:]) {
			e.t.Errorf("R-BAK-014: the completed event records %+v, not the manifest the target holds", d)
		}
		return
	}
	e.t.Errorf("R-BAK-014: no completed event of %s", id)
}

// env bundles a pipeline with its fakes.
type env struct {
	t      *testing.T
	runs   *fakeRuns
	facts  *fakeFacts
	snap   *fakeSnap
	src    *fakeSource
	mem    *targettest.Mem
	events *recEvents
	cfg    config.Backup
	deps   Deps
	prune  *fakePrune
	now    time.Time
	// noSecondary leaves the connection secondary out of the configuration: a connection that is gone (R-BAK-032).
	noSecondary bool
	// recipients encrypt the table files client-side (R-BAK-027); nil leaves them as they are.
	recipients *format.Recipients
	// key signs the backups and trusted reads them again (R-BAK-033); nil for both leaves the backups unsigned.
	key     *format.SigningKey
	trusted *format.TrustedKeys
	// damage is the port of the marks of damaged pool objects (R-BAK-032 item 8); nil leaves Deps.Damage unset.
	damage *fakeDamage
}

type fakePrune struct {
	called bool
	err    error
}

func (p *fakePrune) Prune(_ context.Context, _ *backup.Handle, into *backup.Result) error {
	p.called = true
	into.PoolObjectsDeleted = 3
	return p.err
}

func digestOf(b []byte) format.Digest { return format.Digest(sha256.Sum256(b)) }

func testConfig() config.Backup {
	return config.Backup{
		Target:           config.BackupTarget{Bucket: "backups", Prefix: "quader", SSE: config.BackupSSE{Mode: "s3"}},
		Database:         config.BackupDatabase{Parallel: 2, LockTimeout: time.Minute, MigrationWait: time.Minute},
		Copy:             config.BackupCopy{Concurrency: 4, ServerSide: "auto", PartSize: 5 * config.MiB, CheckExisting: "auto"},
		CompressionLevel: 3, LeaseDuration: time.Minute, HeartbeatInterval: 100 * time.Millisecond, StallTimeout: time.Minute,
		FinalizeTimeout: time.Second, VerifySample: 10, RunHistory: time.Hour, Retention: config.BackupRetention{KeepLast: 7},
	}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, runs: newFakeRuns(), mem: targettest.New(), events: &recEvents{}, cfg: testConfig(), prune: &fakePrune{}, now: time.Now().UTC().Truncate(time.Second)}
	e.facts = &fakeFacts{facts: backup.SystemFacts{InstallationID: "inst-1", Incarnation: "inc-1"}, states: map[format.Digest]string{}}
	e.src = newFakeSource()
	e.key, e.trusted = fixture.SigningKey(t)
	e.snap = &fakeSnap{runs: e.runs, rows: map[string]string{}}
	e.mem.Source = func(r target.ObjectRef) ([]byte, bool) {
		d, err := format.ParseDigest(r.Key)
		if err != nil {
			return nil, false
		}
		return e.src.object(r.Bucket, d)
	}
	e.snap.tables = []backup.TableInfo{
		{Name: "items", Class: tables.Data, Columns: [][2]string{{"id", "bigint"}, {"path", "text"}}, Registered: true, EstimatedBytes: 10},
		{Name: "blobs", Class: tables.Blobs, Columns: [][2]string{{"sha256", "bytea"}}, Registered: true, EstimatedBytes: 5},
	}
	e.snap.rows["items"] = "1\ta\n2\tb\n"
	e.snap.rows["blobs"] = "x\n"
	return e
}

// addBlob adds a live blob to the source and the snapshot.
func (e *env) addBlob(content string) format.Digest {
	d := digestOf([]byte(content))
	e.src.data[d] = []byte(content)
	e.src.rows[d] = []string{"default"}
	e.src.sizes[d] = int64(len(content))
	e.snap.blobs = append(e.snap.blobs, format.BlobEntry{Digest: d, Size: int64(len(content))})
	e.facts.states[d] = "live"
	return d
}

func (e *env) build() *Pipeline {
	e.t.Helper()
	e.deps = Deps{
		Cfg: e.cfg, SourceConnections: e.sources(), Staying: e.staying(), Instance: "pod-1", Version: "0.1.0", Revision: "abc",
		BackupRole: "quader_backup", Store: e.runs, Facts: e.facts, Grants: e.facts, Pins: e.runs, Snapshot: e.snap, Source: e.src,
		BlobState: e.facts, Target: e.mem, Prune: e.prune, Events: e.events, Registry: tables.New(), Recipients: e.recipients,
		SigningKey: e.key, Trusted: e.trusted,
		Now:   func() time.Time { return e.now },
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
	if e.damage != nil {
		e.deps.Damage = e.damage
	}
	p, err := New(e.deps)
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// sources are the configured connections of the run: default, and secondary once a test gave it a copy.
func (e *env) sources() []format.ConnectionRef {
	out := []format.ConnectionRef{{ID: "default", Bucket: "blobs", Prefix: "b"}}
	if !e.noSecondary {
		out = append(out, format.ConnectionRef{ID: "secondary", Bucket: "second", Prefix: "b"})
	}
	return out
}

// staying are the configured connections without drain: true.
func (e *env) staying() []string {
	var out []string
	for _, c := range e.sources() {
		if !e.src.drain[c.ID] {
			out = append(out, c.ID)
		}
	}
	return out
}

func (e *env) create(opts backup.CreateOptions) (*backup.Result, error) {
	return e.build().Create(context.Background(), opts)
}

func (e *env) manifest(id string) *format.Manifest {
	e.t.Helper()
	b, ok := e.mem.Data("quader/backups/" + id + "/manifest.json")
	if !ok {
		e.t.Fatalf("no manifest for %s; keys: %v", id, e.mem.Keys())
	}
	m, _, err := format.OpenManifest(format.ID(id), b, nil, nil, format.AcceptUnauthenticated)
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

func (e *env) hasManifest() bool {
	for _, k := range e.mem.Keys() {
		if len(k) > 14 && k[len(k)-13:] == "manifest.json" {
			return true
		}
	}
	return false
}

func errorf(f string, a ...any) error { return fmt.Errorf(f, a...) }
