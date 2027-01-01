//go:build integration

package signatures

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/signatures/job"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The anchor epoch's writers against PostgreSQL, in this process (R-SIG-012, R-SIG-016, R-SIG-017, R-SIG-020): the writes of anchors,
// blocks and the public root, and the two jobs whose transactions end by holding the epoch. No replica runs: each test opens the
// stack's database itself and drives the store and the jobs directly, so that it can hold a lock between two of their statements.

// epochEnv is a stack's database with the store and the jobs of signatures on it, and the codes of every statement that failed with
// a deadlock (40P01), a serialization failure (40001) or a foreign key (23503), before the retry of meta.InTx hid one.
type epochEnv struct {
	t   *testing.T
	st  *testenv.Stack
	db  *postgres.DB
	s   *sigstore.Store
	j   *job.Job
	bad *failedStatements
	// conts counts the runs the trust job queued to go on (R-SIG-012).
	conts int
	mu    sync.Mutex
	// held is told when a job's transaction wrote its verdicts and is about to hold the epoch.
	held chan struct{}
}

// newEpochEnv opens the database of a new stack; holdAfter delays the last statement of every job transaction that writes verdicts, the
// hold of the epoch, so that the transaction keeps its row locks for that long before it asks for the epoch (a slow network or a pause of
// the worker does the same), and e.held is told when a transaction reached it.
func newEpochEnv(t *testing.T, holdAfter time.Duration) *epochEnv {
	t.Helper()
	ctx := context.Background()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "sigepoch"})
	bad := &failedStatements{}
	db, err := postgres.Open(ctx, st.DatabaseConfig(), "sigepoch", meta.RoleWorker, testenv.Quiet(), postgres.WithQueryTracer(bad))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	rec, err := audit.New(audit.Options{DB: db, Replica: "sigepoch"})
	if err != nil {
		t.Fatal(err)
	}
	e := &epochEnv{
		t: t, st: st, db: db, bad: bad, held: make(chan struct{}, 1),
		s: sigstore.New(sigstore.Options{Runner: db, Audit: rec, WakeTrustReach: job.WakeTrustReach}),
	}
	e.j, err = job.New(job.Options{DB: db, Store: lateHold{Store: e.s, after: holdAfter, reached: e.held}, Concurrency: 2, EnqueueTrust: func(context.Context, meta.Tx) error {
		e.mu.Lock()
		e.conts++
		e.mu.Unlock()
		return nil
	}, EnqueueTrustReach: job.ContinueTrustReach})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// lateHold is the store whose hold of the epoch says that a transaction reached it and then waits.
type lateHold struct {
	*sigstore.Store
	after   time.Duration
	reached chan<- struct{}
}

func (l lateHold) HoldEpoch(ctx context.Context, tx meta.Tx) (int64, error) {
	select {
	case l.reached <- struct{}{}:
	default:
	}
	time.Sleep(l.after)
	return l.Store.HoldEpoch(ctx, tx)
}

// failedStatements is a query tracer that keeps the SQLSTATE of every statement that failed with one of the codes a lock order or a
// reference decides.
type failedStatements struct {
	mu    sync.Mutex
	codes []string
}

func (f *failedStatements) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (f *failedStatements) TraceQueryEnd(_ context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	var pe *pgconn.PgError
	if errors.As(d.Err, &pe) && (pe.Code == "40P01" || pe.Code == "40001" || pe.Code == "23503") {
		f.mu.Lock()
		f.codes = append(f.codes, pe.Code+" "+pe.Message)
		f.mu.Unlock()
	}
}

func (f *failedStatements) list() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.codes...)
}

// result is a job's run handle in this process.
type result struct{ v any }

func (r *result) SetResult(v any) error { r.v = v; return nil }

var admin = audit.Actor{Kind: "system", Name: "test"}

// npmSignature stores an npm registry signature of a version by keyid, attached in web/files: its message's digest is kept, so the check
// needs no subject, and no anchor knows the keyid, so it reads no_key (R-SIG-006, Q-SIG-50). A few hundred bytes.
func (e *epochEnv) npmSignature(n int, keyid, state, reason string, due bool) int64 {
	e.t.Helper()
	return e.npmSigned(n, "files", bytes.Repeat([]byte{byte(n)}, 70), keyid, state, reason, due)
}

// npmSigned is npmSignature with the signature's bytes, over "tool-<n>", and the key of the repository that attaches it.
func (e *epochEnv) npmSigned(n int, repo string, sig []byte, keyid, state, reason string, due bool) int64 {
	e.t.Helper()
	raw := fmt.Sprintf(`{"keyid":%q,"sig":%q}`, keyid, base64.StdEncoding.EncodeToString(sig))
	e.st.Exec(`INSERT INTO signature_objects (sha256, scheme, raw, size) VALUES (sha256($1::bytea), 'npm-registry', $1::bytea, length($1::bytea))`, []byte(raw))
	id := e.st.Number(`INSERT INTO signatures (object_sha256, subject_sha256, subject_name, role, state, reason, key_ids, signed_digest, digest_alg, due)
		VALUES (sha256($1::bytea), sha256($2::bytea), $3, 'registry', $4, NULLIF($5, ''), ARRAY[$6], sha256($2::bytea), 'sha256', $7) RETURNING id`,
		[]byte(raw), []byte("tool-"+strconv.Itoa(n)), "tool@1.0."+strconv.Itoa(n), state, reason, keyid, due)
	e.st.Exec(`INSERT INTO signature_attachments (repo_id, signature_id, location, source)
		SELECT r.id, $1, 'tool/-/tool-1.0.'||$2||'.tgz#/dist/signatures/0', 'document' FROM repositories r WHERE r.key = $3`, id, strconv.Itoa(n), repo)
	return id
}

// waitLocked waits until n backends of the test's database wait for a lock, at most 10 s.
func (e *epochEnv) waitLocked(n int64) {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if got := e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`); got >= n {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	e.t.Fatalf("not %d backends waiting for a lock within 10 s", n)
}

// TestR_SIG_017_ARefreshedRootChecksTheVerdictsItMayHaveDecidedAgain: a stored refresh of the public Sigstore root and npm's keys
// changes the material of the shipped anchors sigstore-public and npmjs, so the invalid verdicts such material can decide
// (log_entry_invalid, timestamp_invalid, signature_mismatch) are due for their check again in its transaction; one of the bytes alone
// (digest_mismatch) stays as it is, and a refresh that is not newer makes nothing due (R-SIG-016, R-SIG-017, Q-SIG-430). Integration in
// process, under a second, three rows of bytes.
func TestR_SIG_017_ARefreshedRootChecksTheVerdictsItMayHaveDecidedAgain(t *testing.T) {
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	logEntry := e.npmSignature(1, "SHA256:a", "invalid", signatures.ReasonLogEntryInvalid, false)
	stamp := e.npmSignature(2, "SHA256:a", "invalid", signatures.ReasonTimestampInvalid, false)
	digest := e.npmSignature(3, "SHA256:a", "invalid", signatures.ReasonDigestMismatch, false)
	due := func() string {
		return e.st.Text(`SELECT COALESCE(string_agg(id::text, ',' ORDER BY id) FILTER (WHERE due), '') FROM signatures`)
	}
	rel := shipped.Release()
	refreshed := refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion+1)
	if stored, err := e.s.StoreTrustRoot(ctx, refreshed); err != nil || !stored {
		t.Fatalf("the refresh: stored %v, %v", stored, err)
	}
	if got, want := due(), fmt.Sprintf("%d,%d", logEntry, stamp); got != want {
		t.Fatalf("due after the refresh: %q, want %q (the digest mismatch %d stays)", got, want, digest)
	}
	e.st.Exec(`UPDATE signatures SET due = false`)
	if stored, err := e.s.StoreTrustRoot(ctx, refreshed); err != nil || stored {
		t.Fatalf("the same version again: stored %v, %v", stored, err)
	}
	if got := due(); got != "" {
		t.Fatalf("a refresh that stored nothing made %q due", got)
	}
}

// TestR_SIG_017_ARefreshWithOlderMetadataChangesNothing: a refresh keeps the TUF root, the targets metadata and npm's role it verified. One
// that verified an older targets version under a newer snapshot is refused: the kept rows and the root in use stay, and the failure recorded
// before stays too. The next good refresh clears it and keeps what rose (R-SIG-017). Integration in process, under a second, the release's
// two documents and bytes of metadata.
func TestR_SIG_017_ARefreshWithOlderMetadataChangesNothing(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	rel, floor := shipped.Release(), shipped.ReleaseVersions()
	at := func(snapshot, root, targets, npm int64) shipped.Refreshed {
		doc := func(name string, v int64) shipped.Metadata {
			return shipped.Metadata{Document: []byte(name + " " + strconv.FormatInt(v, 10)), Version: v}
		}
		return shipped.Refreshed{
			TrustedRoot: rel.TrustedRoot, NPMKeys: rel.NPMKeys, TUFVersion: floor.Snapshot + snapshot,
			Root: doc("root", root), Targets: doc("targets", floor.Targets+targets), NPMRole: doc("npm", floor.NPMRole+npm),
		}
	}
	rows := func() string {
		return e.st.Text(`SELECT string_agg(CASE WHEN name LIKE 'tuf/%' THEN convert_from(document, 'UTF8') ELSE name || ' ' || tuf_version_number END, ', ' ORDER BY name)
			FROM signature_trust_roots`)
	}
	want := func(snapshot, root, targets, npm int64) string {
		return fmt.Sprintf("registry.npmjs.org/keys.json %d, trusted_root.json %d, npm %d, root %d, targets %d",
			floor.Snapshot+snapshot, floor.Snapshot+snapshot, floor.NPMRole+npm, root, floor.Targets+targets)
	}
	lastError := func() string {
		t.Helper()
		set, err := e.s.Settings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return set.TrustRoot.LastError
	}
	if stored, err := e.s.StoreTrustRoot(ctx, at(1, 20, 2, 1)); err != nil || !stored {
		t.Fatalf("the first refresh: stored %v, %v", stored, err)
	}
	if got := rows(); got != want(1, 20, 2, 1) {
		t.Fatalf("after the first refresh: %s", got)
	}

	if err := e.s.TrustRootFailed(ctx, "refresh_failed", "the TUF repository answered 503"); err != nil {
		t.Fatal(err)
	}
	stored, err := e.s.StoreTrustRoot(ctx, at(2, 21, 1, 1))
	var back *shipped.RollbackError
	if stored || !errors.As(err, &back) || back.Role != "targets" || back.Got != floor.Targets+1 || back.Floor != floor.Targets+2 {
		t.Fatalf("an older targets version: stored %v, %v", stored, err)
	}
	if got := rows(); got != want(1, 20, 2, 1) || lastError() != "the TUF repository answered 503" {
		t.Fatalf("after the refusal: %s; the last failure is %q", got, lastError())
	}

	// A snapshot that is not newer confirms the root in use, and the TUF root that rose is kept all the same.
	if stored, err := e.s.StoreTrustRoot(ctx, at(1, 21, 2, 1)); err != nil || stored {
		t.Fatalf("the next good refresh: stored %v, %v", stored, err)
	}
	if got := rows(); got != want(1, 21, 2, 1) || lastError() != "" {
		t.Fatalf("after the next good refresh: %s; the last failure is %q", got, lastError())
	}
	if root, err := e.s.KeptTUFRoot(ctx); err != nil || string(root) != "root 21" {
		t.Fatalf("the kept root: %q, %v", root, err)
	}
}

// TestR_SIG_034_AnAttachmentWithoutAFileSaysWhichPackageItIsOf: an npm registry signature hangs on its version's document and on no
// file, so the holders of its original and of its finding carry the attachment's location and the subject's name in place of a path: by
// them the API decides whether an examination keeps the version from the caller (remote-curation.md R-CUR-015). Integration in process,
// under a second, one row of bytes.
func TestR_SIG_034_AnAttachmentWithoutAFileSaysWhichPackageItIsOf(t *testing.T) {
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	id := e.npmSignature(1, "SHA256:a", "invalid", signatures.ReasonDigestMismatch, false)
	sum, err := hex.DecodeString(e.st.Text(`SELECT encode(object_sha256, 'hex') FROM signatures`))
	if err != nil {
		t.Fatal(err)
	}
	original, err := e.s.ObjectHolders(ctx, [32]byte(sum))
	if err != nil {
		t.Fatal(err)
	}
	finds, err := e.s.Findings(ctx, signatures.FindingsQuery{Limit: 10})
	if err != nil || len(finds) != 1 || finds[0].SignatureID != id {
		t.Fatalf("the findings: %+v, %v", finds, err)
	}
	for what, holders := range map[string][]signatures.Holder{"original": original, "finding": finds[0].Holders} {
		if len(holders) != 1 || holders[0].RepoKey != "files" || holders[0].Path != "" ||
			holders[0].Location != "tool/-/tool-1.0.1.tgz#/dist/signatures/0" || holders[0].SubjectName != "tool@1.0.1" {
			t.Errorf("the holders of the %s: %+v", what, holders)
		}
	}
}

// TestR_SIG_039_EveryRefreshThatSucceedsConfirmsTheRoot: a refresh whose TUF version is not newer stores no root and still records its
// success, which the gauge of the root's age and the admin page read; a failure records none and keeps the last success (R-SIG-017,
// Q-SIG-536). Integration in process, under a second, no document stored.
func TestR_SIG_039_EveryRefreshThatSucceedsConfirmsTheRoot(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	checked := func() (time.Time, time.Time) {
		t.Helper()
		st, err := e.s.Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		set, err := e.s.Settings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !set.TrustRoot.CheckedAt.Equal(st.RootCheckedAt) {
			t.Fatalf("the settings answer %v, the gauges read %v", set.TrustRoot.CheckedAt, st.RootCheckedAt)
		}
		return st.RootCheckedAt, st.RootFetchedAt
	}
	if err := e.s.TrustRootFailed(ctx, "refresh_failed", "the TUF repository answered 503"); err != nil {
		t.Fatal(err)
	}
	if at, _ := checked(); !at.IsZero() {
		t.Fatalf("a failure confirmed the root at %v", at)
	}
	rel := shipped.Release()
	before := time.Now().Add(-time.Minute)
	if stored, err := e.s.StoreTrustRoot(ctx, refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion)); err != nil || stored {
		t.Fatalf("a refresh of the release's version: stored %v, %v", stored, err)
	}
	at, fetched := checked()
	if at.Before(before) || !fetched.IsZero() {
		t.Fatalf("after a refresh that is not newer: checked %v (want after %v), fetched %v (want none)", at, before, fetched)
	}
	if set, err := e.s.Settings(ctx); err != nil || set.TrustRoot.LastError != "" {
		t.Fatalf("the failure stays after a success: %q, %v", set.TrustRoot.LastError, err)
	}
	e.st.Exec(`UPDATE signature_settings SET trust_root_checked_at = now() - interval '15 days'`)
	if err := e.s.TrustRootFailed(ctx, "refresh_failed", "the TUF repository answered 503"); err != nil {
		t.Fatal(err)
	}
	if at, _ := checked(); time.Since(at) < 15*24*time.Hour-time.Minute {
		t.Fatalf("a failure moved the last success to %v", at)
	}
}

// TestR_SIG_066_ARefreshNarrowsTheAnchorsOfWhatItTookAway: a stored refresh records its epoch as the narrowing of the anchors whose
// material it took something from, so that the gate waits for the trust job's rows instead of passing on rows of the previous root
// (R-SIG-066, R-SIG-017, Q-SIG-431): a refresh of the same documents under a newer TUF version narrows nothing; one whose trusted root lost a
// log narrows sigstore-public and an administrator's Sigstore identity of the public root, and neither npmjs nor a public key; one whose npm
// keys lost a key narrows npmjs alone. Integration in process, under a second, the release's two documents (about 10 KiB).
func TestR_SIG_066_ARefreshNarrowsTheAnchorsOfWhatItTookAway(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	if err := e.db.InTx(ctx, func(tx meta.Tx) error { return e.s.ApplyShipped(ctx, tx, shipped.Anchors()) }); err != nil {
		t.Fatal(err)
	}
	identity, err := e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
		Scope: anchors.ScopeInstallation, Key: "gitlab-release", Title: "GitLab release", Kind: anchors.KindSigstore,
		Material: json.RawMessage(`{"sigstore":{"issuer":"https://gitlab.example","identity":"release@example.com","trustRoot":"public"}}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	key, err := e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
		Scope: anchors.ScopeInstallation, Key: "release-key", Title: "Release key", Kind: anchors.KindPublicKey, Material: publicKeyMaterial(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	narrowed := func() string {
		return e.st.Text(`SELECT string_agg(a.key || '=' || (a.narrowed_epoch = s.anchor_epoch)::text, ',' ORDER BY a.key)
			FROM signature_anchors a, signature_settings s
			WHERE a.id = ANY($1::bigint[]) OR (a.scope = 'shipped' AND a.key IN ('sigstore-public', 'npmjs'))`, []int64{identity.ID, key.ID})
	}
	drop := func(doc []byte, list string) []byte { return dropFirst(t, doc, list) }
	rel := shipped.Release()
	steps := []struct {
		name string
		r    shipped.Refreshed
		want string
	}{
		{
			"the same documents",
			refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion+1),
			"gitlab-release=false,npmjs=false,release-key=false,sigstore-public=false",
		},
		{
			"a log taken away",
			refreshOf(drop(rel.TrustedRoot, "tlogs"), rel.NPMKeys, rel.TUFVersion+2),
			"gitlab-release=true,npmjs=false,release-key=false,sigstore-public=true",
		},
		{
			"an npm key taken away",
			refreshOf(drop(rel.TrustedRoot, "tlogs"), drop(rel.NPMKeys, "keys"), rel.TUFVersion+3),
			"gitlab-release=false,npmjs=true,release-key=false,sigstore-public=false",
		},
	}
	for _, s := range steps {
		if stored, err := e.s.StoreTrustRoot(ctx, s.r); err != nil || !stored {
			t.Fatalf("%s: stored %v, %v", s.name, stored, err)
		}
		if got := narrowed(); got != s.want {
			t.Errorf("%s: narrowed at the refresh's epoch %q, want %q", s.name, got, s.want)
		}
	}
}

// certificateAnchor creates a switched-on anchor of a certificate for the use, the project's of the key, or the installation's for "".
func (e *epochEnv) certificateAnchor(project, key, use string, root *x509.Certificate) int64 {
	e.t.Helper()
	material, err := json.Marshal(anchors.Material{CA: &anchors.CAMaterial{
		Certificates: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root.Raw})), Use: use,
	}})
	if err != nil {
		e.t.Fatal(err)
	}
	in := signatures.AnchorInput{Scope: anchors.ScopeInstallation, Key: key, Title: key, Kind: anchors.KindCA, Material: material}
	if project != "" {
		in.Scope, in.ProjectID = anchors.ScopeProject, e.st.Text(`SELECT id::text FROM project WHERE key = $1`, project)
	}
	a, err := e.s.CreateAnchor(context.Background(), admin, in)
	if err != nil {
		e.t.Fatal(err)
	}
	return a.ID
}

// certificateSigned stores a checked signature of the file name by a certificate of the validity, with the timestamps, attached in the
// repository; it answers the file's digest and the signature's ID.
func (e *epochEnv) certificateSigned(repo int64, ca *pkitest.CA, name string, validity pkitest.Leaf, stamps ...scheme.Timestamp) ([32]byte, int64) {
	e.t.Helper()
	leaf, _ := ca.Issue(e.t, validity)
	ev := scheme.Evidence{Timestamps: stamps}
	for _, c := range ca.Chain(leaf) {
		ev.Chain = append(ev.Chain, c.Raw)
	}
	evidence, err := json.Marshal(ev)
	if err != nil {
		e.t.Fatal(err)
	}
	subject, object := sha256.Sum256([]byte(name)), sha256.Sum256([]byte(name+".sig"))
	e.st.Exec(`INSERT INTO signature_objects (sha256, scheme, raw, size) VALUES ($1, 'notation-jws', 'x'::bytea, 1)`, object[:])
	id := e.st.Number(`INSERT INTO signatures (object_sha256, subject_sha256, subject_name, role, state, evidence, due)
		VALUES ($1, $2, $3, 'publisher', 'valid', $4, false) RETURNING id`, object[:], subject[:], name, evidence)
	e.st.Exec(`INSERT INTO signature_attachments (repo_id, signature_id, location, source) VALUES ($1, $2, $3, 'document')`, repo, id, name+".sig")
	return subject, id
}

// TestR_SIG_066_ATimestampingAuthorityThatEndsHoldsWhatRestsOnItsProof: a signature whose certificate had expired when Quader received it is
// trusted by the time a timestamp proves under a timestamping anchor (R-SIG-007). Once that anchor is switched off or removed, the gate waits
// for the trust job, and the job's new row decides; a signature without a timestamp passes throughout (R-SIG-066). Integration in process,
// under a second beside the stack, two rows, a few KiB of certificates.
func TestR_SIG_066_ATimestampingAuthorityThatEndsHoldsWhatRestsOnItsProof(t *testing.T) {
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	ca, tsa := pkitest.NewCA(t, "Example GmbH"), pkitest.NewTSA(t)
	now := time.Now()
	e.certificateAnchor("", "release-ca", anchors.UseCodeSigning, ca.Root)
	authority := e.certificateAnchor("", "timestamps", anchors.UseTimestamping, tsa.Root)
	repo := e.st.Number(`SELECT id FROM repositories WHERE key = 'files'`)
	stamped, _ := e.certificateSigned(repo, ca, "stamped", pkitest.Leaf{NotBefore: now.AddDate(-2, 0, 0), NotAfter: now.AddDate(-1, 0, 0)},
		scheme.Timestamp{Time: now.AddDate(0, -18, 0), Chain: [][]byte{tsa.Leaf.Raw, tsa.Root.Raw}})
	plain, _ := e.certificateSigned(repo, ca, "plain", pkitest.Leaf{})
	want := func(when string, outcome gate.Outcome, reason gate.Reason) {
		t.Helper()
		snap, err := e.s.GateSnapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := e.s.GateRows(ctx, "", []int64{repo}, [][32]byte{stamped, plain})
		if err != nil || len(rows) != 2 {
			t.Fatalf("the gate reads %d rows, %v", len(rows), err)
		}
		if got := gate.Judge(snap, nil, [][32]byte{stamped}, rows, nil, false); got.Outcome != outcome || got.Reason != reason {
			t.Errorf("%s: %+v, want outcome %d %s", when, got, outcome, reason)
		}
		if got := gate.Judge(snap, nil, [][32]byte{plain}, rows, nil, false); got.Outcome != gate.Pass {
			t.Errorf("%s, the signature without a timestamp: %+v, want a pass", when, got)
		}
	}
	trust := func() {
		t.Helper()
		if err := e.j.RunTrust(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
	}
	enabled := func(on bool) {
		t.Helper()
		a, err := e.s.Anchor(ctx, authority)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.s.UpdateAnchor(ctx, admin, authority, signatures.AnchorPatch{Enabled: &on}, a.Version); err != nil {
			t.Fatal(err)
		}
	}
	trust()
	want("with the authority", gate.Pass, "")
	// The authority counts the signature whose time it proved, and the impact of a change of it reads that one alone (R-SIG-071).
	a, err := e.s.Anchor(ctx, authority)
	if err != nil {
		t.Fatal(err)
	}
	impact, err := e.s.GateImpact(ctx, gate.ImpactQuery{AnchorIDs: []int64{authority}}, []int64{repo}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if a.Signatures != 1 || len(impact) != 1 || impact[0].Subject != stamped {
		t.Errorf("the authority counts %d signatures and its impact reads %+v, want the one of the stamped file", a.Signatures, impact)
	}
	enabled(false)
	want("switched off, before the trust job", gate.Pending, "")
	trust()
	want("switched off, after the trust job", gate.Refused, gate.ReasonUntrusted)
	enabled(true)
	trust()
	want("switched on again, after the trust job", gate.Pass, "")
	if err := e.s.DeleteAnchor(ctx, admin, authority); err != nil {
		t.Fatal(err)
	}
	want("removed, before the trust job", gate.Pending, "")
}

// TestR_SIG_062_AProjectsTimeCountsForTheProjectsAnchors: a repository that chose the installation's certificate authority passes a signature as
// the installation judges it, whatever a timestamping authority of its project proves: a certificate that had expired when Quader received
// the signature is not_chosen, one that was valid then passes. While the installation's trust row of a signature is missing the download
// waits, and the trust job's row passes it. Under any anchor the project's row decides. Integration in process, under a second beside the
// stack, two rows, a few KiB of certificates.
func TestR_SIG_062_AProjectsTimeCountsForTheProjectsAnchors(t *testing.T) {
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	cur, err := e.s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.UpdateSettings(ctx, admin, true, cur.Version); err != nil {
		t.Fatal(err)
	}
	ca, tsa := pkitest.NewCA(t, "Example GmbH"), pkitest.NewTSA(t)
	e.certificateAnchor("", "release-ca", anchors.UseCodeSigning, ca.Root)
	e.certificateAnchor("web", "team-timestamps", anchors.UseTimestamping, tsa.Root)
	project, repo := e.st.Text(`SELECT id::text FROM project WHERE key = 'web'`), e.st.Number(`SELECT id FROM repositories WHERE key = 'files'`)
	now := time.Now()
	stamp := scheme.Timestamp{Time: now.AddDate(0, -18, 0), Chain: [][]byte{tsa.Leaf.Raw, tsa.Root.Raw}}
	expired, _ := e.certificateSigned(repo, ca, "expired", pkitest.Leaf{NotBefore: now.AddDate(-2, 0, 0), NotAfter: now.AddDate(-1, 0, 0)}, stamp)
	inDate, id := e.certificateSigned(repo, ca, "in-date", pkitest.Leaf{NotBefore: now.AddDate(-2, 0, 0), NotAfter: now.AddDate(1, 0, 0)}, stamp)
	want := func(when string, subject [32]byte, refs []string, outcome gate.Outcome, reason gate.Reason) {
		t.Helper()
		snap, err := e.s.GateSnapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := e.s.GateRows(ctx, project, []int64{repo}, [][32]byte{subject})
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: the gate reads %d rows, %v", when, len(rows), err)
		}
		var chosen map[int64]bool
		if refs != nil {
			chosen = snap.Chosen(refs, project)
		}
		if got := gate.Judge(snap, chosen, [][32]byte{subject}, rows, nil, false); got.Outcome != outcome || got.Reason != reason {
			t.Errorf("%s: %+v, want outcome %d %s", when, got, outcome, reason)
		}
	}
	trust := func() {
		t.Helper()
		if err := e.j.RunTrust(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
	}
	installations := []string{"installation/release-ca"}
	trust()
	want("expired at the receipt, any anchor", expired, nil, gate.Pass, "")
	want("expired at the receipt, the installation's anchor chosen", expired, installations, gate.Refused, gate.ReasonNotChosen)
	want("in date at the receipt, the installation's anchor chosen", inDate, installations, gate.Pass, "")
	// As an attachment in a further repository forgets it.
	e.st.Exec(`DELETE FROM signature_trust WHERE signature_id = $1 AND project_id IS NULL`, id)
	want("the installation's row missing", inDate, installations, gate.Pending, "")
	want("the installation's row missing, any anchor", inDate, nil, gate.Pass, "")
	trust()
	want("the installation's row written again", inDate, installations, gate.Pass, "")
}

// refreshOf is a refresh that read the two targets at a snapshot's version, with the release's own targets metadata.
func refreshOf(trustedRoot, npmKeys []byte, version int64) shipped.Refreshed {
	return shipped.Refreshed{TrustedRoot: trustedRoot, NPMKeys: npmKeys, TUFVersion: version, Targets: shipped.Metadata{
		Document: []byte("targets"), Version: shipped.ReleaseVersions().Targets,
	}}
}

// dropFirst is a TUF target with the first entry of one of its lists taken away.
func dropFirst(t *testing.T, doc []byte, list string) []byte {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(doc, &m); err != nil {
		t.Fatal(err)
	}
	var l []json.RawMessage
	if err := json.Unmarshal(m[list], &l); err != nil || len(l) < 2 {
		t.Fatalf("%s: %d entries, %v", list, len(l), err)
	}
	m[list], _ = json.Marshal(l[1:])
	out, _ := json.Marshal(m)
	return out
}

// TestR_SIG_066_AnUpgradeWhoseSnapshotDropsALogNarrowsItsAnchors: quader migrate records the release's snapshot of the public root and
// npm's keys (R-SIG-017, Q-SIG-433). The first record narrows nothing; the migrate of a release whose snapshot lost a log narrows
// sigstore-public at the raised epoch and leaves npmjs, and a replica of the previous release (this process, whose own snapshot is
// older) reads the recorded root from then on; the migrate of an older release changes nothing. The upgrade is recorded with the source
// release and journaled, a release that only adds is recorded without an entry, and a migrate that changes no document records nothing
// (R-SIG-039). Integration in process, about a second, the release's two documents.
func TestR_SIG_066_AnUpgradeWhoseSnapshotDropsALogNarrowsItsAnchors(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	rel := shipped.Release()
	migrate := func(snap shipped.Snapshot) {
		t.Helper()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error {
			if err := e.s.ApplyShipped(ctx, tx, shipped.Anchors()); err != nil {
				return err
			}
			return e.s.ApplyRelease(ctx, tx, snap)
		}); err != nil {
			t.Fatal(err)
		}
	}
	state := func() string {
		return e.st.Text(`SELECT (SELECT string_agg(a.key || '=' || (a.narrowed_epoch = s.anchor_epoch)::text, ',' ORDER BY a.key)
			FROM signature_anchors a WHERE a.scope = 'shipped' AND a.key IN ('sigstore-public', 'npmjs'))
			|| ' v' || (SELECT string_agg(r.tuf_version_number::text, ',' ORDER BY r.name) FROM signature_trust_roots r WHERE r.name NOT LIKE 'tuf/%')
			FROM signature_settings s`)
	}
	// recorded are the events of the two documents in their order, with the journaled ones' number.
	recorded := func() string {
		return e.st.Text(`SELECT COALESCE(string_agg(concat_ws(' ', actor_name, details->>'source', details->>'tufVersion', details->>'narrowed'), '; ' ORDER BY occurred_at, id), 'none')
			|| ', journaled ' || (SELECT count(*) FROM revocation_outbox) FROM audit_event WHERE action = 'signature.trust_root.updated'`)
	}
	v := strconv.FormatInt(rel.TUFVersion, 10)
	v1 := strconv.FormatInt(rel.TUFVersion+1, 10)

	migrate(rel)
	if got := recorded(); got != "none, journaled 0" {
		t.Errorf("the first record left %s", got)
	}
	if got, want := state(), "npmjs=false,sigstore-public=false v"+v+","+v; got != want {
		t.Fatalf("the first record: %q, want %q", got, want)
	}
	if st, err := e.s.Settings(ctx); err != nil || st.TrustRoot.Source != signatures.TrustRootRelease {
		t.Fatalf("the recorded snapshot reads as %q, %v; want the release's", st.TrustRoot.Source, err)
	}

	newer := rel
	newer.TrustedRoot, newer.TUFVersion = dropFirst(t, rel.TrustedRoot, "tlogs"), rel.TUFVersion+1
	migrate(newer)
	if got, want := state(), "npmjs=false,sigstore-public=true v"+v1+","+v1; got != want {
		t.Fatalf("an upgrade that drops a log: %q, want %q", got, want)
	}
	m, err := e.s.TrustMaterial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.PublicRoot, newer.TrustedRoot) {
		t.Error("a replica of the previous release does not read the root the upgrade recorded")
	}

	migrate(rel)
	if got, want := state(), "npmjs=false,sigstore-public=true v"+v1+","+v1; got != want {
		t.Errorf("the migrate of an older release: %q, want it unchanged, %q", got, want)
	}
	migrate(newer)
	took := `signatures release ` + v1 + ` ["trusted_root.json"]`
	if got, want := recorded(), took+", journaled 1"; got != want {
		t.Errorf("the upgrade, an older release and the same one again left %s, want %s", got, want)
	}
	adds := rel
	adds.TUFVersion = rel.TUFVersion + 2
	migrate(adds)
	if got, want := recorded(), took+"; signatures release "+strconv.FormatInt(adds.TUFVersion, 10)+", journaled 1"; got != want {
		t.Errorf("a release that only adds left %s, want %s", got, want)
	}
}

// TestR_SIG_017_AnUpgradeRecordsWhatItChangesInTheShippedAnchors: the first installation records nothing; a release that lacks an anchor and
// whose other lacks a key records the removal and the change by the actor system, with the fingerprints before and after, and journals
// neither, since the release is applied after every restore (Q-SIG-109500); the same list again records nothing, an administrator's
// switch-off survives the change, and an anchor that comes back is recorded as created. Integration in process, under a second, rows of
// the release's anchors.
func TestR_SIG_017_AnUpgradeRecordsWhatItChangesInTheShippedAnchors(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	list := shipped.Anchors()
	apply := func(list []shipped.Anchor) {
		t.Helper()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error { return e.s.ApplyShipped(ctx, tx, list) }); err != nil {
			t.Fatal(err)
		}
	}
	recorded := func() string {
		return e.st.Text(`SELECT COALESCE(string_agg(concat_ws(' ', action, actor_type || ':' || actor_name, resource_name, details->>'narrows',
				jsonb_array_length(details#>'{before,fingerprints}') || '>' || jsonb_array_length(details#>'{after,fingerprints}'),
				details#>>'{after,enabled}'), '; ' ORDER BY action, resource_name), 'none') || ', journaled ' || (SELECT count(*) FROM revocation_outbox)
			FROM audit_event WHERE action LIKE 'signature.anchor.%' AND actor_name = 'signatures'`)
	}
	apply(list)
	if got := recorded(); got != "none, journaled 0" {
		t.Fatalf("the first installation left %s", got)
	}
	id := e.st.Number(`SELECT id FROM signature_anchors WHERE scope = 'shipped' AND key = $1`, shipped.KeyAlpine)
	off := false
	if _, err := e.s.UpdateAnchor(ctx, admin, id, signatures.AnchorPatch{Enabled: &off}, 0); err != nil {
		t.Fatal(err)
	}

	var next []shipped.Anchor
	keys := 0
	for _, a := range list {
		switch a.Key {
		case shipped.KeySUSE:
			continue
		case shipped.KeyAlpine, shipped.KeyNPMJS:
			pub := *a.Material.PublicKey
			if a.Key == shipped.KeyAlpine {
				keys = len(pub.Keys)
			}
			pub.Keys = pub.Keys[1:]
			a.Material.PublicKey = &pub
		}
		next = append(next, a)
	}
	apply(next)
	npm := 0
	for _, a := range list {
		if a.Key == shipped.KeyNPMJS {
			npm = len(a.Material.PublicKey.Keys)
		}
	}
	want := fmt.Sprintf("signature.anchor.removed system:signatures suse-keys; signature.anchor.updated system:signatures alpine-keys false %d>%d false; "+
		"signature.anchor.updated system:signatures npmjs true %d>%d true, journaled 1", keys, keys-1, npm, npm-1)
	if got := recorded(); got != want {
		t.Fatalf("the upgrade left\n%s, want\n%s (the one entry is the administrator's switch)", got, want)
	}
	apply(next)
	if got := recorded(); got != want {
		t.Errorf("the same release again left\n%s, want\n%s", got, want)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_anchors WHERE id = $1 AND NOT enabled`, id); n != 1 {
		t.Error("the upgrade switched on an anchor an administrator had switched off")
	}
	// Every anchor but one is new to this release: what the release ships fits its event.
	apply(list[:1])
	apply(list)
	if got, want := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'signature.anchor.created' AND actor_name = 'signatures'`), int64(len(list)-1); got != want {
		t.Errorf("%d anchors recorded as created, want %d", got, want)
	}
}

// TestR_SIG_012_TheRowThatWaitsLongestIsJudgedFirst: the trust job reads a signature without a row of the installation first, then the one
// whose row is of the oldest epoch; a place behind a row leaves out what stands before it. What no judgement reads raises no epoch and wakes
// no run: a new title, a new note, and an anchor created switched off, through the API and in quader migrate alike; the switch, other
// material and an anchor that came or went do (R-SIG-016, R-SIG-017, R-SIG-018). Integration in process, milliseconds after the stack, three
// rows of bytes and the release's anchors.
func TestR_SIG_012_TheRowThatWaitsLongestIsJudgedFirst(t *testing.T) {
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	ids := make([]int64, 3)
	for i := range ids {
		ids[i] = e.npmSignature(i+1, "SHA256:a", "no_key", "", false)
	}
	e.st.Exec(`UPDATE signature_settings SET anchor_epoch = 6`)
	for i, epoch := range []int64{5, 3} {
		e.st.Exec(`INSERT INTO signature_trust (signature_id, state, time_anchor_ids, anchor_epoch) VALUES ($1, 'untrusted', '{}', $2)`, ids[i], epoch)
	}
	var order []int64
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		order = nil
		missing, err := e.s.TrustMissing(ctx, tx, 0, 1)
		if err != nil {
			return err
		}
		for _, s := range missing {
			order = append(order, s.ID)
		}
		var after sigstore.StaleRow
		for range 3 {
			stale, places, err := e.s.TrustStale(ctx, tx, after, 6, 1)
			if err != nil {
				return err
			}
			for i, s := range stale {
				order, after = append(order, s.ID), places[i]
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if want := []int64{ids[2], ids[1], ids[0]}; !slices.Equal(order, want) {
		t.Errorf("read in the order %v, want %v: without a row, of epoch 3, of epoch 5", order, want)
	}

	rec, err := audit.New(audit.Options{DB: e.db, Replica: "sigepoch"})
	if err != nil {
		t.Fatal(err)
	}
	woken := int64(0)
	s := sigstore.New(sigstore.Options{Runner: e.db, Audit: rec, WakeTrust: func(context.Context, meta.Tx) error { woken++; return nil }})
	title, note, on, off := "Renamed", "Asked for by the web team", true, false
	create := func(key string, enabled *bool) int64 {
		t.Helper()
		a, err := s.CreateAnchor(ctx, admin, signatures.AnchorInput{
			Scope: anchors.ScopeInstallation, Key: key, Title: key, Kind: anchors.KindPublicKey, Material: publicKeyMaterial(t), Enabled: enabled,
		})
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	update := func(id int64, p signatures.AnchorPatch) {
		t.Helper()
		if _, err := s.UpdateAnchor(ctx, admin, id, p, 0); err != nil {
			t.Fatal(err)
		}
	}
	// migrate applies the release's anchors and those of the Helm values.
	list, declared := slices.Clone(shipped.Anchors()), []sigstore.Declaration(nil)
	migrate := func() {
		t.Helper()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error {
			return errors.Join(s.ApplyShipped(ctx, tx, list), s.ApplyConfiguration(ctx, tx, admin, declared))
		}); err != nil {
			t.Fatal(err)
		}
	}
	values := func(title, note string) {
		t.Helper()
		var m anchors.Material
		if err := json.Unmarshal(publicKeyMaterial(t), &m); err != nil {
			t.Fatal(err)
		}
		if len(declared) > 0 && title != declared[0].Title {
			m = declared[0].Material
		}
		declared = []sigstore.Declaration{{Key: "values", Title: title, Kind: anchors.KindPublicKey, Material: m, Note: note}}
		migrate()
	}
	migrate()
	var id int64
	for _, c := range []struct {
		name  string
		act   func()
		moves int64
	}{
		{"an anchor created switched off", func() { id = create("off", &off) }, 0},
		{"that anchor switched on", func() { update(id, signatures.AnchorPatch{Enabled: &on}) }, 1},
		{"a new title", func() { update(id, signatures.AnchorPatch{Title: &title}) }, 0},
		{"a new note", func() { update(id, signatures.AnchorPatch{Note: &note}) }, 0},
		{"other material", func() { update(id, signatures.AnchorPatch{Material: publicKeyMaterial(t)}) }, 1},
		{"an anchor created switched on", func() { create("on", nil) }, 1},
		{"a new title of a shipped anchor", func() { list[0].Title += " (renamed)"; migrate() }, 0},
		{"an anchor of the Helm values", func() { values("Release", "") }, 1},
		{"its new title and note", func() { values(title, note) }, 0},
		{"its other material", func() { values(title, note) }, 1},
		{"the Helm values without it", func() { declared = nil; migrate() }, 1},
	} {
		epoch, runs := e.st.Number(`SELECT anchor_epoch FROM signature_settings`), woken
		c.act()
		if moved := e.st.Number(`SELECT anchor_epoch FROM signature_settings`) - epoch; moved != c.moves || woken-runs != c.moves {
			t.Errorf("%s raised the epoch by %d and woke %d runs, want %d of each", c.name, moved, woken-runs, c.moves)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action IN ('signature.anchor.created', 'signature.anchor.updated')`); n != 10 {
		t.Errorf("%d events of the ten changes and creations", n)
	}
}

// TestR_SIG_008_TrustRowsGoWithAStateWithoutATrustStep: the trust job removes every trust row, a project's too, of a signature whose state
// has no trust step, keeps those of valid and no_key ones, and a call bounded below what is there leaves the rest to the next. Integration
// in process, milliseconds after the stack, five rows of bytes.
func TestR_SIG_008_TrustRowsGoWithAStateWithoutATrustStep(t *testing.T) {
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx, project := context.Background(), e.st.Text(`SELECT id::text FROM project WHERE key = 'web'`)
	var kept []int64
	for i, state := range []string{"valid", "no_key", "pending", "invalid", "failed"} {
		id := e.npmSignature(i+1, "SHA256:a", state, "", false)
		e.st.Exec(`INSERT INTO signature_trust (signature_id, state, time_anchor_ids, anchor_epoch) VALUES ($1, 'untrusted', '{}', 1)`, id)
		e.st.Exec(`INSERT INTO signature_trust (signature_id, project_id, state, time_anchor_ids, anchor_epoch)
			VALUES ($1, $2::uuid, 'untrusted', '{}', 1)`, id, project)
		if i < 2 {
			kept = append(kept, id)
		}
	}
	if n, err := e.s.DropOtherTrust(ctx, 1); err != nil || n != 2 {
		t.Fatalf("a call bounded to one row removed %d, %v; want both rows of one signature", n, err)
	}
	if n, err := e.s.DropOtherTrust(ctx, 100); err != nil || n != 4 {
		t.Fatalf("the next call removed %d, %v; want the four rows left", n, err)
	}
	if all, mine := e.st.Number(`SELECT count(*) FROM signature_trust`),
		e.st.Number(`SELECT count(*) FROM signature_trust WHERE signature_id = ANY($1)`, kept); all != 4 || mine != 4 {
		t.Errorf("%d rows left, %d of the valid and the no_key signature; want 4 and 4", all, mine)
	}
}

// TestR_SIG_012_ABatchThatHoldsTheAnchorsFirstCommitsBeforeAChange: an anchor created while a batch judges rolls it back; the next batch
// holds the blocks and the epoch before it judges, so a block's removal that starts inside it waits, the batch commits what it judged, and
// the removal follows. No statement fails, and the run the removal wakes judges the signature without the block. Integration in process,
// milliseconds after the stack, one row of bytes.
func TestR_SIG_012_ABatchThatHoldsTheAnchorsFirstCommitsBeforeAChange(t *testing.T) {
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	sig := e.npmSignature(1, "SHA256:blocked", "no_key", "", false)
	b, err := e.s.CreateBlock(ctx, admin, signatures.BlockInput{Kind: signatures.BlockKeyID, Value: "SHA256:blocked", Reason: "stolen"})
	if err != nil {
		t.Fatal(err)
	}
	removed := make(chan error, 1)
	waited := false
	st := &afterReach{Store: e.s, n: 1}
	remove := func() {
		ended := make(chan struct{})
		go func() { removed <- e.s.DeleteBlock(ctx, admin, b.ID); close(ended) }()
		e.endedOrLocked(ended)
		select {
		case <-ended:
		default:
			waited = true
		}
	}
	st.act = func() {
		if _, err := e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
			Scope: anchors.ScopeInstallation, Key: "release", Title: "Release", Kind: anchors.KindPublicKey, Material: publicKeyMaterial(t),
		}); err != nil {
			t.Error(err)
		}
		st.n, st.act = 2, remove // the first batch reads the projects once more, and then the second
	}
	j, err := job.New(job.Options{DB: e.db, Concurrency: 1, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.RunTrust(ctx, &result{}); err != nil {
		t.Fatalf("the run: %v", err)
	}
	if err := <-removed; err != nil {
		t.Fatalf("the removal: %v", err)
	}
	row := func() string {
		return e.st.Text(`SELECT t.state || ' ' || (s.anchor_epoch - t.anchor_epoch) FROM signature_trust t, signature_settings s
			WHERE t.signature_id = $1 AND t.project_id IS NULL`, sig)
	}
	if got := row(); !waited || got != "blocked 1" {
		t.Errorf("the removal waited: %t; the row = %q, want it blocked at the epoch before the removal", waited, got)
	}
	if err := e.j.RunTrust(ctx, &result{}); err != nil {
		t.Fatal(err)
	}
	if got := row(); got != "untrusted 0" {
		t.Errorf("after the next run the row = %q, want untrusted at the current epoch", got)
	}
	if bad := e.bad.list(); len(bad) > 0 {
		t.Errorf("statements failed: %v", bad)
	}
}

// TestR_SIG_020_LiftingABlockWhileTheTrustJobWritesItFailsNoRun: a batch of the trust step that judged a signature blocked writes its row
// while the block's removal has deleted the block and not committed (a lock on the settings row holds the removal before it raises the
// epoch). The batch waits for the removal, writes no reference to the block that went and is rolled back because the epoch moved; the same
// run reads the anchors and the blocks again and judges the signature untrusted. Neither the removal nor the run fails, and no statement
// fails on the foreign key (R-SIG-012, R-SIG-020). Integration in process, under a second, one row of bytes.
func TestR_SIG_020_LiftingABlockWhileTheTrustJobWritesItFailsNoRun(t *testing.T) {
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	sig := e.npmSignature(1, "SHA256:blocked", "no_key", "", false)
	b, err := e.s.CreateBlock(ctx, admin, signatures.BlockInput{Kind: signatures.BlockKeyID, Value: "SHA256:blocked", Reason: "stolen"})
	if err != nil {
		t.Fatal(err)
	}

	hold, err := pgx.Connect(ctx, testenv.PgDSN(t, e.st.Database()))
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Close(ctx)
	tx, err := hold.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM quader.signature_settings FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	removed := make(chan error, 1)
	go func() { removed <- e.s.DeleteBlock(ctx, admin, b.ID) }()
	e.waitLocked(1) // the removal deleted the block and waits to raise the epoch
	ran := make(chan error, 1)
	go func() { ran <- e.j.RunTrust(ctx, &result{}) }()
	e.waitLocked(2) // the batch's write waits for the block
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-removed; err != nil {
		t.Fatalf("the removal: %v", err)
	}
	if err := <-ran; err != nil {
		t.Fatalf("the trust job's run under the removal: %v", err)
	}
	if e.conts != 0 {
		t.Fatalf("%d runs queued to go on, want none (the run judges the batch again)", e.conts)
	}
	if got := e.st.Text(`SELECT t.state || ' ' || COALESCE(t.block_id::text, '-') || ' ' || (t.anchor_epoch = s.anchor_epoch)::text
		FROM signature_trust t, signature_settings s WHERE t.signature_id = $1 AND t.project_id IS NULL`, sig); got != "untrusted - true" {
		t.Fatalf("the row = %q, want untrusted without a block at the current epoch", got)
	}
	if bad := e.bad.list(); len(bad) > 0 {
		t.Fatalf("statements failed: %v", bad)
	}
}

// TestR_SIG_012_ASignatureOrAProjectDeletedUnderATrustBatchFailsNoRun: the orphan removal of signature-verify and a project's deletion
// run beside the trust job and raise no epoch. A transaction that removed an orphan signature with the store's own statement and deleted
// a project with its own anchors (its repository moved out first) holds both deletions uncommitted while a batch of the trust step writes
// the rows of that signature and of a signature the project reached: the batch waits for the deletions, writes neither row, and commits
// the installation row of the other signature without a continuation, and no statement fails on a foreign key. Then, while a batch holds
// a signature that became an orphan, the orphan removal skips it at once (a lock timeout of 50 ms would fail a removal that waited for the
// batch) and a later removal takes it (R-SIG-011, R-SIG-012). Integration in process, about two seconds, three rows of bytes.
func TestR_SIG_012_ASignatureOrAProjectDeletedUnderATrustBatchFailsNoRun(t *testing.T) {
	e := newEpochEnv(t, 400*time.Millisecond)
	e.st.Repository("web/files", "local", "generic", `{}`)
	e.st.Repository("acme/pkgs", "local", "generic", `{}`)
	ctx := context.Background()
	project := e.st.Text(`SELECT id::text FROM project WHERE key = 'acme'`)
	cur, err := e.s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.UpdateSettings(ctx, admin, true, cur.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
		Scope: anchors.ScopeProject, ProjectID: project, Key: "acme-release", Title: "Release", Kind: anchors.KindPublicKey,
		Material: publicKeyMaterial(t),
	}); err != nil {
		t.Fatal(err)
	}
	orphan := e.npmSignature(1, "SHA256:a", "no_key", "", false)
	e.st.Exec(`DELETE FROM signature_attachments WHERE signature_id = $1`, orphan)
	reached := e.npmSignature(2, "SHA256:a", "no_key", "", false)
	e.st.Exec(`UPDATE signature_attachments SET repo_id = (SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id
		WHERE p.key = 'acme' AND r.key = 'pkgs') WHERE signature_id = $1`, reached)

	deleted, release, held := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		held <- e.db.InTx(ctx, func(tx meta.Tx) error {
			if n, _, err := e.s.RemoveOrphans(ctx, tx, 100); err != nil || n != 1 {
				return fmt.Errorf("the orphan removal: %d removed, %w", n, err)
			}
			ptx, _ := postgres.Unwrap(tx)
			if _, err := ptx.Exec(ctx, `UPDATE repositories SET project_id = (SELECT id FROM project WHERE key = 'web')
				WHERE project_id = $1::uuid`, project); err != nil {
				return err
			}
			if _, err := ptx.Exec(ctx, `DELETE FROM project WHERE id = $1::uuid`, project); err != nil {
				return err
			}
			close(deleted)
			<-release
			return nil
		})
	}()
	select {
	case <-deleted:
	case err := <-held:
		t.Fatalf("the deletions: %v", err)
	}
	ran := make(chan error, 1)
	go func() { ran <- e.j.RunTrust(ctx, &result{}) }()
	e.waitLocked(1) // the batch's write waits for the deleted signature
	close(release)
	if err := <-held; err != nil {
		t.Fatalf("the deletions: %v", err)
	}
	if err := <-ran; err != nil {
		t.Fatalf("the trust job's run under the deletions: %v", err)
	}
	if got := e.st.Text(`SELECT COALESCE(string_agg(signature_id::text || ':' || COALESCE(project_id::text, '-'), ',' ORDER BY signature_id), '')
		FROM signature_trust`); got != fmt.Sprintf("%d:-", reached) {
		t.Fatalf("trust rows %q, want the installation row of %d alone", got, reached)
	}
	if e.conts != 0 {
		t.Fatalf("%d continuations, want none (neither deletion raises the epoch)", e.conts)
	}

	// A batch holds a signature that is an orphan by now: the removal skips it, and a later one takes it with its trust row.
	late := e.npmSignature(3, "SHA256:a", "no_key", "", false)
	e.st.Exec(`DELETE FROM signature_attachments WHERE signature_id = $1`, late)
	select {
	case <-e.held:
	default:
	}
	go func() { ran <- e.j.RunTrust(ctx, &result{}) }()
	<-e.held // the batch wrote the row of late and holds the signature until it holds the epoch
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		ptx, _ := postgres.Unwrap(tx)
		if _, err := ptx.Exec(ctx, `SET LOCAL lock_timeout = '50ms'`); err != nil {
			return err
		}
		n, _, err := e.s.RemoveOrphans(ctx, tx, 100)
		if err == nil && n != 0 {
			err = fmt.Errorf("%d removed, want none while the batch holds it", n)
		}
		return err
	}); err != nil {
		t.Fatalf("the orphan removal beside a batch: %v", err)
	}
	if err := <-ran; err != nil {
		t.Fatalf("the trust job's run: %v", err)
	}
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		n, _, err := e.s.RemoveOrphans(ctx, tx, 100)
		if err == nil && n != 1 {
			err = fmt.Errorf("%d removed, want the orphan", n)
		}
		return err
	}); err != nil {
		t.Fatalf("the orphan removal after the batch: %v", err)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_trust WHERE signature_id = $1`, late); n != 0 {
		t.Fatalf("%d trust rows of the removed orphan", n)
	}
	if bad := e.bad.list(); len(bad) > 0 {
		t.Fatalf("statements failed: %v", bad)
	}
}

// TestR_SIG_012_TheWritersOfTheEpochAndTheJobsDoNotDeadlock: the writes that raise the anchor epoch run concurrently with the two jobs
// whose transactions end by holding the epoch, round by round. Each round creates a block of the signatures' key, so that the jobs judge
// them blocked and write rows that name it, and starts the verify job (its due checks) and the trust job (its batches); when the first
// of their transactions has written and is about to hold the epoch, which it does five milliseconds later, the block's removal, an
// installation anchor created, switched off and removed, the switch turned on and off, and a refresh of the public root stored start
// inside it. No statement fails with a deadlock, a serialization failure or on a foreign key (each counted before the retry of meta.InTx
// would hide it), nothing returns an error, and once the rounds ended one run of each job leaves every signature no_key and its
// installation row untrusted without a block at the current epoch (R-SIG-012, R-SIG-016, R-SIG-020). Integration in process, about two
// seconds, five rows of bytes, six rounds.
func TestR_SIG_012_TheWritersOfTheEpochAndTheJobsDoNotDeadlock(t *testing.T) {
	const rounds = 6
	e := newEpochEnv(t, 5*time.Millisecond)
	e.st.Repository("web/files", "local", "generic", `{}`)
	ctx := context.Background()
	const keyid = "SHA256:release"
	for n := 1; n <= 4; n++ {
		e.npmSignature(n, keyid, "pending", "", true)
	}
	e.npmSignature(5, keyid, "invalid", signatures.ReasonSignatureMismatch, false) // made due again by every removal of material
	material := publicKeyMaterial(t)
	rel := shipped.Release()

	for r := range rounds {
		b, err := e.s.CreateBlock(ctx, admin, signatures.BlockInput{Kind: signatures.BlockKeyID, Value: keyid, Reason: "stolen"})
		if err != nil {
			t.Fatal(err)
		}
		e.st.Exec(`UPDATE signatures SET due = true WHERE state IN ('pending', 'no_key')`) // what a commit that names them again does
		select {
		case <-e.held:
		default:
		}
		inside := make(chan struct{})
		go func() {
			select { // a round in which no transaction writes still runs its writers
			case <-e.held:
			case <-time.After(5 * time.Second):
			}
			close(inside)
		}()
		var wg sync.WaitGroup
		errs := make(chan error, 6)
		run := func(name string, wait chan struct{}, f func() error) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if wait != nil {
					<-wait
				}
				if err := f(); err != nil {
					errs <- fmt.Errorf("round %d, %s: %w", r, name, err)
				}
			}()
		}
		run("the verify job", nil, func() error { return e.j.RunVerify(ctx, &result{}) })
		run("the trust job", nil, func() error { return e.j.RunTrust(ctx, &result{}) })
		run("the block's removal", inside, func() error { return e.s.DeleteBlock(ctx, admin, b.ID) })
		run("an anchor", inside, func() error {
			a, err := e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
				Scope: anchors.ScopeInstallation, Key: "release-" + strconv.Itoa(r), Title: "Release", Kind: anchors.KindPublicKey, Material: material,
			})
			if err != nil {
				return err
			}
			off := false
			if _, err := e.s.UpdateAnchor(ctx, admin, a.ID, signatures.AnchorPatch{Enabled: &off}, 0); err != nil {
				return err
			}
			return e.s.DeleteAnchor(ctx, admin, a.ID)
		})
		run("the switch", inside, func() error {
			for _, on := range []bool{true, false} {
				cur, err := e.s.Settings(ctx)
				if err != nil {
					return err
				}
				if _, err := e.s.UpdateSettings(ctx, admin, on, cur.Version); err != nil {
					return err
				}
			}
			return nil
		})
		run("the public root", inside, func() error {
			_, err := e.s.StoreTrustRoot(ctx, refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion+1+int64(r)))
			return err
		})
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Error(err)
		}
	}
	if bad := e.bad.list(); len(bad) > 0 {
		t.Fatalf("statements failed: %v", bad)
	}

	if err := e.j.RunVerify(ctx, &result{}); err != nil {
		t.Fatal(err)
	}
	if err := e.j.RunTrust(ctx, &result{}); err != nil {
		t.Fatal(err)
	}
	if got := e.st.Text(`SELECT count(*)::text || ' ' || string_agg(DISTINCT s.state || ':' || COALESCE(t.state, '-') || ':' || COALESCE(t.block_id::text, '-')
			|| ':' || COALESCE((t.anchor_epoch = x.anchor_epoch)::text, '-'), ',')
		FROM signatures s LEFT JOIN signature_trust t ON t.signature_id = s.id AND t.project_id IS NULL, signature_settings x`); got != "5 no_key:untrusted:-:true" {
		t.Fatalf("the end state = %q, want five no_key signatures, each untrusted without a block at the current epoch", got)
	}
	if n := e.st.Number(`SELECT count(*) FROM signature_blocks`) + e.st.Number(`SELECT count(*) FROM signature_anchors WHERE scope = 'installation'`); n != 0 {
		t.Fatalf("%d blocks and anchors left", n)
	}
}

// publicKeyMaterial is a public-key anchor's material of a key made by the test (ECDSA P-256, milliseconds) under a keyid no signature
// names.
func publicKeyMaterial(t *testing.T) json.RawMessage {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	m, err := json.Marshal(anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{{
		PEM:   string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
		KeyID: "SHA256:" + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)),
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	return m
}
