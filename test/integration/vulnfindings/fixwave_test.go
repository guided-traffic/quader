//go:build integration

package vulnfindings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	gomodformat "github.com/guided-traffic/quader/internal/formats/go"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/store"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The fix wave of the evaluation and the findings (Q-VULN-64 to Q-VULN-66): the kind of a finding, the merge of two findings of
// one alias group, the re-key of resolved findings, the races of the writes, the history's growth, the queue of an ecosystem the
// build cannot evaluate, the resume of a rescan and the cost of a fill.

// stmtCounter counts the statements of the pool it traces, apart from the transaction's own, and the round trips they cost: a
// statement of a batch (q.Pipeline) is counted with the batch it was sent in, so that a batch is one round trip.
type stmtCounter struct {
	mu      sync.Mutex
	sql     []string
	singles int
	batches int
}

var _ pgx.BatchTracer = (*stmtCounter)(nil)

func (c *stmtCounter) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.batches++
	return ctx
}

func (c *stmtCounter) TraceBatchQuery(_ context.Context, _ *pgx.Conn, d pgx.TraceBatchQueryData) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sql = append(c.sql, d.SQL)
}

func (*stmtCounter) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData) {}

// roundTrips is the number of times the traced pool went to the server: the statements sent alone and the batches, without
// BEGIN, COMMIT and ROLLBACK.
func (c *stmtCounter) roundTrips() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.singles + c.batches
}

func (c *stmtCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sql = append(c.sql, d.SQL)
	switch strings.ToLower(strings.TrimSpace(d.SQL)) {
	case "begin", "commit", "rollback", "begin read write", "begin isolation level read committed":
	default:
		c.singles++
	}
	return ctx
}

func (*stmtCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (c *stmtCounter) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sql, c.singles, c.batches = nil, 0, 0
}

// statements are the traced statements, without BEGIN, COMMIT and ROLLBACK.
func (c *stmtCounter) statements() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, s := range c.sql {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "begin", "commit", "rollback", "begin read write", "begin isolation level read committed":
			continue
		}
		out = append(out, s)
	}
	return out
}

// fixedClaims is a claim index of fixed claims of scope members, by package name; no two repositories share a virtual one.
type fixedClaims map[string]repository.ClaimMatch

func (f fixedClaims) ClaimsFor(_ context.Context, _, name string) ([]repository.ClaimMatch, error) {
	if m, ok := f[name]; ok {
		return []repository.ClaimMatch{m}, nil
	}
	return nil, nil
}

func (fixedClaims) SharesVirtual(context.Context, string, int64, int64) (bool, error) {
	return false, nil
}

// serviceDB is e.service with the database it runs on, traced when a tracer is given.
func (e *env) serviceDB(o evaluate.Options, tr pgx.QueryTracer) (*evaluate.Service, *postgres.DB) {
	e.t.Helper()
	var opts []postgres.Option
	if tr != nil {
		opts = append(opts, postgres.WithQueryTracer(tr))
	}
	db, err := postgres.Open(context.Background(), e.st.DatabaseConfig(), "vulnfind-svc", "web", testenv.Quiet(), opts...)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(db.Close)
	o.Runner = db
	if o.Repos == nil {
		o.Repos = e.rep.App.Repositories()
	}
	if o.Ecosystems == nil {
		o.Ecosystems = ecosystems()
	}
	o.Enabled = true
	if o.PublicUpstreams == nil {
		o.PublicUpstreams = map[string][]string{"npm": {"registry.npmjs.org"}, "nuget": {"api.nuget.org", "www.nuget.org"}}
	}
	svc, err := evaluate.New(o)
	if err != nil {
		e.t.Fatal(err)
	}
	return svc, db
}

// R-VULN-012, Q-VULN-65 (S1): a finding's kind is that of the record whose entry affects the version. A MAL- record that is the
// canonical record of a group with an ordinary advisory makes the versions its own entry names malicious, and no other version
// of the package.
func TestR_VULN_012_TheKindOfAFindingIsThatOfTheRecordThatAffectsTheVersion(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-1001", "MAL-2026-5001", "vulnerability", "high")
	e.addAffected("npm", "GHSA-aaaa-aaaa-1001", 0, "quader-test-kind", fixedRange("SEMVER", "1.0.1"), nil, false, nil)
	e.addAdvisory("npm", "MAL-2026-5001", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-5001", 0, "quader-test-kind", "[]", []string{"9.9.9"}, false, nil)
	e.addVersion("npm-vendor", "quader-test-kind", "1.0.0")
	e.addVersion("npm-vendor", "quader-test-kind", "9.9.9")
	e.rescan("npm-vendor")

	kind := func(version string) string {
		return e.st.Text(`SELECT COALESCE((SELECT kind || ' ' || advisory_id FROM vuln_finding WHERE package_name = 'quader-test-kind' AND version = $1), '')`, version)
	}
	if got := kind("1.0.0"); got != "vulnerability MAL-2026-5001" {
		t.Errorf("1.0.0 (affected by the ordinary record only): %q", got)
	}
	if got := kind("9.9.9"); got != "malicious MAL-2026-5001" {
		t.Errorf("9.9.9 (named by the malicious record): %q", got)
	}
	// The malicious record is withdrawn: it contributes nothing, the ordinary one still affects 1.0.0.
	e.st.Exec(`UPDATE vuln_advisory SET withdrawn = now(), modified = now() + interval '1 hour' WHERE id = 'MAL-2026-5001'`)
	e.queue("npm", "MAL-2026-5001")
	e.evaluate()
	if got := kind("1.0.0"); got != "vulnerability MAL-2026-5001" {
		t.Errorf("1.0.0 after the withdrawal: %q", got)
	}
	if got := e.st.Text(`SELECT status FROM vuln_finding WHERE package_name = 'quader-test-kind' AND version = '9.9.9'`); got != "resolved" {
		t.Errorf("9.9.9 after the withdrawal: %q, want resolved", got)
	}
}

// R-VULN-006, R-VULN-012, Q-VULN-65 (S2): two findings of one version whose advisories joined one alias group merge into one, the
// stronger status first, whichever of them held the block; the version is never resolved while it is affected, the history of
// both is kept and nothing is lifted.
func TestR_VULN_012_TwoFindingsOfOneAliasGroupMergeBlockFirst(t *testing.T) {
	for _, tc := range []struct {
		name, blocked string
	}{
		{"the canonical record's finding is blocked", "GHSA-aaaa-aaaa-2001"},
		{"the other finding is blocked", "GHSA-aaaa-aaaa-2002"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.setComplete("npm", true)
			for _, id := range []string{"GHSA-aaaa-aaaa-2001", "GHSA-aaaa-aaaa-2002"} {
				e.addAdvisory("npm", id, "", "vulnerability", "high")
				e.addAffected("npm", id, 0, "quader-test-merge", fixedRange("SEMVER", "1.0.1"), nil, false, nil)
			}
			e.addVersion("npm-vendor", "quader-test-merge", "1.0.0")
			e.rescan("npm-vendor")
			if got := e.findings("npm-vendor", "quader-test-merge", "1.0.0", ""); got != 2 {
				t.Fatalf("%d findings before the merge, want 2", got)
			}
			e.st.Exec(`UPDATE vuln_finding SET status = 'blocked' WHERE advisory_id = $1`, tc.blocked)
			e.st.Exec(`UPDATE vuln_finding SET status = 'dismissed', dismissal_reason = 'risk_accepted' WHERE advisory_id <> $1`, tc.blocked)

			// The second record joins the group of the first.
			e.st.Exec(`UPDATE vuln_advisory SET canonical_id = 'GHSA-aaaa-aaaa-2001', aliases = ARRAY['GHSA-aaaa-aaaa-2001'], modified = now() + interval '1 hour'
				WHERE id = 'GHSA-aaaa-aaaa-2002'`)
			e.queue("npm", "GHSA-aaaa-aaaa-2001", "GHSA-aaaa-aaaa-2002")
			e.evaluate()

			if got := e.findings("npm-vendor", "quader-test-merge", "1.0.0", ""); got != 1 {
				t.Fatalf("%d findings after the merge, want 1", got)
			}
			if got := e.st.Text(`SELECT advisory_id || ' ' || status FROM vuln_finding WHERE package_name = 'quader-test-merge'`); got != "GHSA-aaaa-aaaa-2001 blocked" {
				t.Errorf("the merged finding: %q", got)
			}
			h := e.history("npm-vendor", "quader-test-merge", "1.0.0")
			if strings.Contains(h, "resolved") || !strings.Contains(h, "advisory_changed") {
				t.Errorf("history %q: want the history of both findings and no resolution", h)
			}
			// Evaluating again changes nothing.
			e.queue("npm", "GHSA-aaaa-aaaa-2001")
			e.evaluate()
			if got := e.history("npm-vendor", "quader-test-merge", "1.0.0"); got != h {
				t.Errorf("history after a second evaluation %q, was %q", got, h)
			}
		})
	}
}

// R-VULN-006, R-VULN-015, Q-VULN-65 (C5): a blocked finding that resolved with version_removed follows its advisory into another
// group: the miss of the version finds it by the new identifier and refuses, and the fill's re-detection keeps it blocked.
func TestR_VULN_015_AResolvedBlockedFindingFollowsItsAdvisoryIntoANewGroup(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-3002", "", "vulnerability", "high")
	e.addAffected("npm", "GHSA-aaaa-aaaa-3002", 0, "quader-test-rekey", fixedRange("SEMVER", "1.0.1"), nil, false, nil)
	e.addVersion("npm-remote", "quader-test-rekey", "1.0.0")
	e.rescan("npm-remote")
	id := e.st.Text(`SELECT id::text FROM vuln_finding`)
	e.st.Exec(`UPDATE vuln_finding SET status = 'resolved', status_before_resolution = 'blocked', resolved_reason = 'version_removed', resolved_at = now() WHERE id = $1::uuid`, id)
	e.st.Exec(`DELETE FROM package_versions WHERE version = '1.0.0'`)

	// The advisory joins the group of another record: the group's identifier is GHSA-aaaa-aaaa-3001 from now on.
	e.st.Exec(`UPDATE vuln_advisory SET canonical_id = 'GHSA-aaaa-aaaa-3001', aliases = ARRAY['GHSA-aaaa-aaaa-3001'], modified = now() + interval '1 hour' WHERE id = 'GHSA-aaaa-aaaa-3002'`)
	svc := e.service(evaluate.Options{States: fixedStates{"npm": {Complete: true}}})
	b, err := svc.EvaluateMiss(context.Background(), vuln.Miss{Repo: qr("npm-remote"), Format: "npm", Name: "quader-test-rekey", Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Reason != vuln.BlockTriage || b.FindingID != id || b.AdvisoryID != "GHSA-aaaa-aaaa-3001" || !b.Refused() {
		t.Errorf("the miss of a version whose blocked finding follows its advisory: %+v", b)
	}
	// The fetch happens (the block is not enforced by this service here): the version is back and the evaluation of its name
	// re-keys the resolved finding and re-detects it blocked.
	e.addVersion("npm-remote", "quader-test-rekey", "1.0.0")
	e.queue("npm", "GHSA-aaaa-aaaa-3002")
	e.evaluate()
	if got := e.st.Text(`SELECT id::text || ' ' || advisory_id || ' ' || status FROM vuln_finding`); got != id+" GHSA-aaaa-aaaa-3001 blocked" {
		t.Errorf("after the re-detection: %q", got)
	}
}

// R-VULN-012, Q-VULN-65 (C9, C10): an insert that finds the finding written returns false and the finding is read; a status change
// holds only while the finding has the status and the revision that were read, so a triage that came between is not overwritten.
func TestR_VULN_012_TheWritesOfTheEvaluationAreConditional(t *testing.T) {
	e := newEnv(t)
	_, db := e.serviceDB(evaluate.Options{}, nil)
	ctx := context.Background()
	e.addVersion("npm-vendor", "quader-test-race", "1.0.0")
	repoID := e.st.Number(`SELECT id FROM repositories WHERE key = 'npm-vendor'`)
	nf := store.NewFinding{
		ID: store.NewFindingID(), RepoID: repoID, Ecosystem: "npm", Name: "quader-test-race", Version: "1.0.0", AdvisoryID: "GHSA-aaaa-aaaa-4001",
		Kind: "vulnerability", Severity: "high", CVSS: store.NoScore, AdvisoryModifiedU: 1,
	}
	var first, second bool
	var read store.Finding
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		ev, err := store.EvalOf(tx)
		if err != nil {
			return err
		}
		if first, err = ev.InsertFinding(ctx, nf); err != nil {
			return err
		}
		nf.ID = store.NewFindingID()
		if second, err = ev.InsertFinding(ctx, nf); err != nil {
			return err
		}
		var ok bool
		read, ok, err = ev.FindingByIdentity(ctx, repoID, "npm", "quader-test-race", "1.0.0", "GHSA-aaaa-aaaa-4001")
		if !ok {
			return errors.New("the finding is not read")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !first || second {
		t.Fatalf("insert results %v then %v, want true then false", first, second)
	}
	if got := e.findings("npm-vendor", "quader-test-race", "1.0.0", ""); got != 1 {
		t.Fatalf("%d findings", got)
	}
	// A triage sets the block after the evaluation read the finding.
	e.st.Exec(`UPDATE vuln_finding SET status = 'blocked', revision = revision + 1 WHERE id = $1::uuid`, read.ID)
	var done bool
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		ev, err := store.EvalOf(tx)
		if err != nil {
			return err
		}
		done, err = ev.SetStatus(ctx, read.ID, read.Status, read.Revision, "dismissed")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if done {
		t.Error("the status change of a stale read was applied")
	}
	if got := e.status("npm-vendor", "quader-test-race", "1.0.0"); got != "blocked" {
		t.Errorf("the block was lifted: %q", got)
	}
}

// R-VULN-012, Q-VULN-65 (C11): a re-detection keeps the comment of a finding that returns to a status other than dismissed, and
// drops the dismissal's reason and comment when a finding moves away from dismissed.
func TestR_VULN_012_ARedetectionKeepsTheTriageCommentUnlessTheFindingLeavesDismissed(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-5001", "", "vulnerability", "medium")
	e.addAffected("npm", "GHSA-aaaa-aaaa-5001", 0, "quader-test-note", everyVersionRange, nil, true, nil)
	e.addVersion("npm-vendor", "quader-test-note", "1.0.0")
	e.addVersion("npm-vendor", "quader-test-note", "2.0.0")
	e.rescan("npm-vendor")
	e.st.Exec(`UPDATE vuln_finding SET status = 'resolved', status_before_resolution = 'confirmed', resolved_reason = 'version_removed', resolved_at = now(),
		comment = 'checked by the platform team' WHERE version = '1.0.0'`)
	e.st.Exec(`UPDATE vuln_finding SET status = 'dismissed', dismissal_reason = 'false_positive', comment = 'not reachable' WHERE version = '2.0.0'`)
	e.st.Exec(`UPDATE vuln_advisory SET severity = 'critical', cvss_score = 9.8, modified = now() + interval '1 hour'`)
	e.queue("npm", "GHSA-aaaa-aaaa-5001")
	e.evaluate()

	if got := e.st.Text(`SELECT status || ' ' || COALESCE(comment, '-') FROM vuln_finding WHERE version = '1.0.0'`); got != "confirmed checked by the platform team" {
		t.Errorf("the re-detected finding: %q", got)
	}
	if got := e.st.Text(`SELECT status || ' ' || COALESCE(comment, '-') || ' ' || COALESCE(dismissal_reason, '-') FROM vuln_finding WHERE version = '2.0.0'`); got != "needs_triage - -" {
		t.Errorf("the reopened finding: %q", got)
	}
}

// R-VULN-011, Q-VULN-65 (C13): queued advisories of an ecosystem this build has no adapter for stay queued; the others are
// worked off. The ecosystem is one no format reads or is planned to read (Hackage): the stack's replica runs the build's own
// evaluator beside the test's, and it works off the rows of an ecosystem the build has an adapter for, as it did with PyPI and
// crates.io once each had its adapter.
func TestR_VULN_011_QueuedAdvisoriesOfAnUnknownEcosystemStayQueued(t *testing.T) {
	e := newEnv(t)
	e.queue("Hackage", "HSEC-2026-0001")
	e.queue("npm", "GHSA-aaaa-aaaa-6001")
	e.evaluate()
	if got := e.st.Number(`SELECT count(*) FROM vuln_pending_evaluation WHERE ecosystem = 'Hackage'`); got != 1 {
		t.Errorf("%d queued rows of Hackage, want 1", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM vuln_pending_evaluation WHERE ecosystem = 'npm'`); got != 0 {
		t.Errorf("%d queued rows of npm, want 0", got)
	}
}

// savingRun is a job handle that keeps the checkpoint it saved and can fail after the first one, to cut a job off.
type savingRun struct {
	fakeRun
	saved  []byte
	cutAt  int
	loaded []byte
}

func (s *savingRun) LoadCheckpoint(v any) (bool, error) {
	if s.loaded == nil {
		return false, nil
	}
	return true, json.Unmarshal(s.loaded, v)
}

func (s *savingRun) SaveCheckpoint(ctx context.Context, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.saved = b
	if err := s.fakeRun.SaveCheckpoint(ctx, v); err != nil {
		return err
	}
	if s.cutAt > 0 && s.checkpoints >= s.cutAt {
		return errors.New("the job is cut off")
	}
	return nil
}

// R-VULN-027, Q-VULN-65 (A11): a rescan that was cut off resumes at its checkpoint while the repository's scanning inputs are the
// same; a changed input starts it over.
func TestR_VULN_027_ARescanResumesFromItsCheckpointWhileItsInputsAreUnchanged(t *testing.T) {
	e := newEnvRole(t, "web")
	e.setComplete("npm", true)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{vulnerabilities}', '{"matchPublicAdvisories":"always"}') WHERE key = 'npm-mirror'`)
	for i := range 5 {
		name := fmt.Sprintf("quader-test-n%d", i)
		id := fmt.Sprintf("MAL-2026-91%02d", i)
		e.addAdvisory("npm", id, "", "malicious", "critical")
		e.addAffected("npm", id, 0, name, everyVersionRange, nil, true, nil)
		e.addVersion("npm-mirror", name, "1.0.0")
	}
	svc := e.service(evaluate.Options{BatchNames: 2})
	repoID := e.st.Number(`SELECT id FROM repositories WHERE key = 'npm-mirror'`)
	args, _ := json.Marshal(vuln.RescanArgs{Repository: "npm-mirror", RepositoryID: repoID})

	cut := &savingRun{cutAt: 1}
	if err := svc.RunRescan(context.Background(), cut, args); err == nil {
		t.Fatal("the cut-off job ended without an error")
	}
	if got := e.findings("npm-mirror", "", "", ""); got != 2 {
		t.Fatalf("%d findings after the first batch, want 2", got)
	}
	// The first batch's findings go; a run that resumes does not write them again.
	e.st.Exec(`DELETE FROM vuln_finding`)
	resumed := &savingRun{loaded: cut.saved}
	if err := svc.RunRescan(context.Background(), resumed, args); err != nil {
		t.Fatal(err)
	}
	if got := e.findings("npm-mirror", "", "", ""); got != 3 {
		t.Errorf("%d findings after the resumed run, want 3 (the names after the cursor)", got)
	}
	// A changed input: the same checkpoint does not apply, the job starts over.
	e.st.Exec(`DELETE FROM vuln_finding`)
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{vulnerabilities}', '{"matchPublicAdvisories":"always","blockMalicious":false}') WHERE key = 'npm-mirror'`)
	again := &savingRun{loaded: cut.saved}
	if err := svc.RunRescan(context.Background(), again, args); err != nil {
		t.Fatal(err)
	}
	if got := e.findings("npm-mirror", "", "", ""); got != 5 {
		t.Errorf("%d findings after a rescan whose inputs changed, want 5", got)
	}
}

// R-VULN-011, Q-VULN-64190: an attempt of the full evaluation whose time ran out between two batches ends with that reason and leaves the
// request, and the next one goes on after the last batch and clears it. A web replica, five versions of a few rows, about 0.6 s with its
// stack.
func TestR_VULN_011_AFullEvaluationGoesOnWhereItsTimeRanOut(t *testing.T) {
	e := newEnvRole(t, "web")
	e.setComplete("npm", true)
	for i := range 5 {
		name := fmt.Sprintf("quader-test-n%d", i)
		id := fmt.Sprintf("MAL-2026-92%02d", i)
		e.addAdvisory("npm", id, "", "malicious", "critical")
		e.addAffected("npm", id, 0, name, everyVersionRange, nil, true, nil)
		e.addVersion("npm-remote", name, "1.0.0")
	}
	e.st.Exec(`UPDATE vuln_source_state SET full_evaluation_requested_at = now() WHERE source = 'osv' AND ecosystem = 'npm'`)
	requests := func() int64 {
		return e.st.Number(`SELECT count(*) FROM vuln_source_state WHERE full_evaluation_requested_at IS NOT NULL`)
	}
	svc := e.service(evaluate.Options{
		BatchNames: 2, Ecosystems: append(ecosystems(), evaluate.Ecosystem{Name: "Go", Formats: []string{"go"}, Adapter: gomodformat.New()}),
	})

	ctx, end := context.WithCancelCause(context.Background())
	defer end(nil)
	cut := &savingRun{fakeRun: fakeRun{afterBatch: func(int) { end(jobs.ErrTimeout) }}}
	if err := svc.RunEvaluate(ctx, cut); !errors.Is(err, jobs.ErrTimeout) {
		t.Fatalf("the attempt ended with %v, want %v", err, jobs.ErrTimeout)
	}
	if got := e.findings("npm-remote", "", "", ""); got != 2 || requests() != 1 {
		t.Fatalf("%d findings and %d requests after the first batch, want 2 and 1", got, requests())
	}
	// The first batch's findings go; the next attempt does not write them again. A request made meanwhile, of an ecosystem ordered before
	// the checkpoint's, is served by the same run.
	e.st.Exec(`DELETE FROM vuln_finding`)
	e.setComplete("Go", true)
	e.st.Exec(`UPDATE vuln_source_state SET full_evaluation_requested_at = now() WHERE source = 'osv' AND ecosystem = 'Go'`)
	if err := svc.RunEvaluate(context.Background(), &savingRun{loaded: cut.saved}); err != nil {
		t.Fatal(err)
	}
	if got := e.findings("npm-remote", "", "", ""); got != 3 || requests() != 0 {
		t.Errorf("%d findings and %d requests after the next attempt, want 3 (the names after the cursor) and none", got, requests())
	}

	// A request made after the attempt's checkpoint asks for every name: the checkpoint does not fit it.
	e.st.Exec(`DELETE FROM vuln_finding`)
	e.st.Exec(`UPDATE vuln_source_state SET full_evaluation_requested_at = now() WHERE source = 'osv' AND ecosystem = 'npm'`)
	if err := svc.RunEvaluate(context.Background(), &savingRun{loaded: cut.saved}); err != nil {
		t.Fatal(err)
	}
	if got := e.findings("npm-remote", "", "", ""); got != 5 || requests() != 0 {
		t.Errorf("%d findings and %d requests after a run with the checkpoint of an earlier request, want 5 and none", got, requests())
	}
}

// R-VULN-012, Q-VULN-66 (A8): a modification of the record alone is stored without a revision and without an event; a version
// that is evicted and fetched again within the hour leaves one `redetected` event and no pair per cycle, and a resolution that
// lasted keeps its event.
func TestR_VULN_012_TheHistoryDoesNotGrowByModificationsOrByAFlappingCache(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	svc, db := e.serviceDB(evaluate.Options{}, nil)
	e.addAdvisory("npm", "GHSA-aaaa-aaaa-7001", "", "vulnerability", "medium")
	e.addAffected("npm", "GHSA-aaaa-aaaa-7001", 0, "quader-test-flap", everyVersionRange, nil, true, nil)
	e.addVersion("npm-vendor", "quader-test-flap", "1.0.0")
	e.rescan("npm-vendor")

	rev := func() int64 {
		return e.st.Number(`SELECT revision FROM vuln_finding WHERE package_name = 'quader-test-flap'`)
	}
	before := rev()
	e.st.Exec(`UPDATE vuln_advisory SET modified = modified + interval '1 hour'`)
	e.queue("npm", "GHSA-aaaa-aaaa-7001")
	e.evaluate()
	if got := rev(); got != before {
		t.Errorf("the revision moved from %d to %d by a bare modification", before, got)
	}
	if got := e.history("npm-vendor", "quader-test-flap", "1.0.0"); got != "detected" {
		t.Errorf("history %q after a bare modification", got)
	}
	if got := e.st.Number(`SELECT (advisory_modified > now() + interval '30 minutes')::int FROM vuln_finding WHERE package_name = 'quader-test-flap'`); got != 1 {
		t.Error("the modification time was not stored")
	}

	evict := func() {
		t.Helper()
		id := e.st.Number(`SELECT pv.id FROM package_versions pv JOIN packages p ON p.id = pv.package_id WHERE p.name = 'quader-test-flap'`)
		if err := db.InTx(context.Background(), func(tx meta.Tx) error { return svc.OnVersionsRemoved(context.Background(), tx, []int64{id}) }); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		evict()
		e.rescan("npm-vendor")
	}
	if got := e.history("npm-vendor", "quader-test-flap", "1.0.0"); got != "detected,redetected" {
		t.Errorf("history %q after three cycles of eviction and refill", got)
	}
	// A resolution that lasted stays in the history.
	evict()
	e.st.Exec(`UPDATE vuln_finding_event SET at = now() - interval '2 hours' WHERE change = 'resolved'`)
	e.rescan("npm-vendor")
	if got := e.history("npm-vendor", "quader-test-flap", "1.0.0"); got != "detected,redetected,resolved,redetected" {
		t.Errorf("history %q after a resolution that lasted", got)
	}
}

// R-VULN-011, Q-VULN-66 (A4), Q-VULN-384: the statements of the commit hook's evaluation of one version, all in one round trip:
// the repository row, the version of the item, the findings of the name in the repository, the data state, the affected entries,
// the claims that can cover the name (the repository row and the claims are read in the transaction, so that the commit takes no
// second pool connection) and the insert of the claimed-name matches a claim may give the name, the package named by the item
// inside each statement (Q-VULN-82). A public name and a claimed name cost the same seven. The claim of npm-local is the auto claim
// of the first publish. Data: two versions, one advisory row; about 2 s.
func TestR_VULN_011_TheCommitEvaluationCostsAFixedNumberOfStatements(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	tr := &stmtCounter{}
	svc, db := e.serviceDB(evaluate.Options{}, tr)
	e.addAdvisory("npm", "GHSA-count-b", "", "vulnerability", "high")
	e.addAffected("npm", "GHSA-count-b", 0, "quader-test-count-b", everyVersionRange, nil, true, nil)
	for _, tc := range []struct{ why, repo, name string }{
		{"a public name", "npm-vendor", "quader-test-count-a"},
		{"a claimed name with an advisory", "npm-local", "quader-test-count-b"},
	} {
		e.publish(tc.repo, tc.name, "1.0.0")
		tr.reset()
		e.commit(svc, db, tc.repo, tc.name, "1.0.0")
		if got := tr.statements(); len(got) != 7 {
			t.Errorf("%s: %d statements, want 7:\n%s", tc.why, len(got), strings.Join(got, "\n---\n"))
		}
		if n := tr.roundTrips(); n != 1 {
			t.Errorf("%s: %d round trips, want 1", tc.why, n)
		}
	}
}

// commit runs the commit hook's evaluation of the version's lead item in a transaction of its own, as the commit of the version
// does.
func (e *env) commit(svc *evaluate.Service, db *postgres.DB, repo, name, version string) {
	e.t.Helper()
	item := e.st.Number(`SELECT pv.lead_item_id FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = $2 AND pv.version = $3`, repo, name, version)
	repoID := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)
	ctx := context.Background()
	if err := db.InTx(ctx, func(tx meta.Tx) error {
		return svc.OnVersionCommitted(ctx, tx, vuln.CommittedVersion{RepoID: repoID, Repo: qr(repo), Format: "npm", ItemID: item})
	}); err != nil {
		e.t.Fatal(err)
	}
}

// R-VULN-010, Q-VULN-384: the claimed-name matches the commit hook inserts with its reads are what the claims rule decides. The first
// publish of a name, whose auto claim the transaction holds, records one match per live advisory of the name, with its kind, and its
// security event once; the next version finds it there and writes no second event. A match the advisories no longer hold is pruned
// in a second round trip. A name a claim's prefilter passes and the rule does not cover (`*` stops at `/`) is public: the rows the
// insert wrote are removed in a second round trip, it gets its finding and no event. Data: six advisory rows, six versions; about
// 2 s.
func TestR_VULN_010_TheClaimedNameMatchesWrittenWithTheReadsAreTheRulesDecision(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	tr := &stmtCounter{}
	svc, db := e.serviceDB(evaluate.Options{}, tr)
	const name = "quader-test-claimed"
	e.addAdvisory("npm", "MAL-2026-9201", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-9201", 0, name, everyVersionRange, nil, true, nil)
	e.addAdvisory("npm", "GHSA-9201-gone", "", "vulnerability", "high")
	e.st.Exec(`UPDATE vuln_advisory SET withdrawn = now() WHERE id = 'GHSA-9201-gone'`)
	e.addAffected("npm", "GHSA-9201-gone", 0, name, everyVersionRange, nil, true, nil)
	matches := func() string {
		return e.st.Text(`SELECT COALESCE(string_agg(advisory_id || ':' || kind, ',' ORDER BY advisory_id), '') FROM vuln_claimed_match WHERE name = $1`, name)
	}

	e.publish("npm-local", name, "1.0.0")
	if got := matches(); got != "MAL-2026-9201:malicious" {
		t.Errorf("after the first publish the matches are %q, want MAL-2026-9201:malicious", got)
	}
	testenv.WaitFor(t, "the security event", 10*time.Second, func() bool { return e.events("vulnerability.claimed_name_match") == 1 })
	e.publish("npm-local", name, "1.1.0")
	if got := e.claimedNameEvents("a"); got != 1 {
		t.Errorf("the event was written %d times after the next version, want once per advisory and name", got)
	}
	if got := e.findings("npm-local", name, "", ""); got != 0 {
		t.Errorf("the claimed name has %d findings", got)
	}

	e.st.Exec(`INSERT INTO vuln_claimed_match (ecosystem, advisory_id, name, kind) VALUES ('npm', 'GHSA-9201-old', $1, 'vulnerability')`, name)
	tr.reset()
	e.commit(svc, db, "npm-local", name, "1.1.0")
	if got := matches(); got != "MAL-2026-9201:malicious" {
		t.Errorf("after a commit with a stale match the matches are %q, want MAL-2026-9201:malicious", got)
	}
	if n := tr.roundTrips(); n != 2 {
		t.Errorf("%d round trips with a match to prune, want 2", n)
	}

	const scoped = "@quader-guess/pkg"
	e.addAdvisory("npm", "GHSA-9202", "", "vulnerability", "high")
	e.addAffected("npm", "GHSA-9202", 0, scoped, everyVersionRange, nil, true, nil)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, '@quader-guess*', 'manual', 'members' FROM repositories WHERE key = 'npm-local'`)
	e.publish("npm-noclaim", scoped, "1.0.0")
	tr.reset()
	e.commit(svc, db, "npm-noclaim", scoped, "1.0.0")
	if n := tr.roundTrips(); n != 2 {
		t.Errorf("%d round trips for a name the insert took for claimed, want 2", n)
	}
	if got := e.st.Number(`SELECT count(*) FROM vuln_claimed_match WHERE name = $1`, scoped); got != 0 {
		t.Errorf("%d claimed-name matches of a name no claim covers", got)
	}
	if got := e.findings("npm-noclaim", scoped, "1.0.0", "GHSA-9202"); got != 1 {
		t.Errorf("%d findings of a name no claim covers, want 1", got)
	}
	if got := e.claimedNameEvents("b"); got != 1 {
		t.Errorf("%d security events, want only the first publish's", got)
	}
}

// forbiddenClaims and forbiddenRepos fail the test when the commit hook reads a replica cache: the claim index and the repository
// snapshot load through the pool on a miss, and a commit that waits for a second connection starves behind the waiters of its row
// lock (R-VULN-011, R-NUGET-006).
type forbiddenClaims struct{ t *testing.T }

func (f forbiddenClaims) ClaimsFor(context.Context, string, string) ([]repository.ClaimMatch, error) {
	f.t.Error("the commit's evaluation read the replica's claim index")
	return nil, nil
}

func (f forbiddenClaims) SharesVirtual(context.Context, string, int64, int64) (bool, error) {
	f.t.Error("the commit's evaluation read the reach of a claim from the replica's snapshot")
	return false, nil
}

type forbiddenRepos struct {
	repository.Reader
	t *testing.T
}

func (f forbiddenRepos) ByKey(ctx context.Context, key string) (repository.Repository, error) {
	f.t.Errorf("the commit's evaluation read the replica's repository snapshot for %s", key)
	return f.ByName(ctx, qr(key))
}

func (f forbiddenRepos) List(ctx context.Context) ([]repository.Repository, error) {
	f.t.Error("the commit's evaluation listed the replica's repository snapshot")
	return f.Reader.List(ctx)
}

// R-VULN-010, R-VULN-011: the commit hook reads the claims rule and the repository in its own transaction. With a claim index and a
// snapshot that fail the test when they are read, a name that a global claim of another repository covers is internal (the claim is
// written to the table after the replica's index loaded, so only a read in the transaction sees it), and the name is matched
// again once the claim is gone. The read finds a claim whose pattern escapes a character of the name (Q-VULN-24480).
func TestR_VULN_011_TheCommitEvaluationReadsTheClaimsAndTheRepositoryInItsTransaction(t *testing.T) {
	e := newEnv(t)
	e.setComplete("npm", true)
	svc, db := e.serviceDB(evaluate.Options{Claims: forbiddenClaims{t}, Repos: forbiddenRepos{Reader: e.rep.App.Repositories(), t: t}}, nil)
	ctx := context.Background()
	const name = "quader-test-txclaim"
	e.publish("npm-noclaim", name, "1.0.0")
	item := e.st.Number(`SELECT pv.lead_item_id FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = 'npm-noclaim' AND p.name = $1`, name)
	repoID := e.st.Number(`SELECT id FROM repositories WHERE key = 'npm-noclaim'`)
	commit := func() {
		t.Helper()
		if err := db.InTx(ctx, func(tx meta.Tx) error {
			return svc.OnVersionCommitted(ctx, tx, vuln.CommittedVersion{RepoID: repoID, Repo: qr("npm-noclaim"), Format: "npm", ItemID: item})
		}); err != nil {
			t.Fatal(err)
		}
	}
	e.addAdvisory("npm", "MAL-2026-9101", "", "malicious", "critical")
	e.addAffected("npm", "MAL-2026-9101", 0, name, everyVersionRange, nil, true, nil)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'quader-test-txclaim*', 'manual', 'global' FROM repositories WHERE key = 'npm-local'`)
	commit()
	if got := e.findings("npm-noclaim", name, "", ""); got != 0 {
		t.Errorf("%d findings of a name that a global claim of npm-local covers", got)
	}
	if got := e.st.Number(`SELECT count(*) FROM vuln_claimed_match WHERE name = $1`, name); got != 1 {
		t.Errorf("%d claimed-name matches, want 1", got)
	}
	e.st.Exec(`DELETE FROM namespace_claims WHERE pattern = 'quader-test-txclaim*'`)
	commit()
	if got := e.findings("npm-noclaim", name, "", ""); got != 1 {
		t.Errorf("%d findings once the claim is gone, want 1", got)
	}

	// A name that holds a character of the pattern language is covered by a claim that escapes it, its exact one and a wildcard; the
	// automatic claim of another name covers nothing. No npm name holds one, so the stored name is written by hand.
	const starred = "quader-test-star*x"
	e.st.Exec(`UPDATE packages SET name = $1 WHERE name = $2`, starred, name)
	e.addAffected("npm", "MAL-2026-9101", 1, starred, everyVersionRange, nil, true, nil)
	for _, c := range []struct {
		pattern, source, scope string
		findings, matches      int64
	}{
		{`quader-test-star\*x`, repository.SourceManual, repository.ScopeGlobal, 0, 1},
		{`quader-test-star\**`, repository.SourceManual, repository.ScopeGlobal, 0, 1},
		{`quader-test-star\*y`, repository.SourceAuto, repository.ScopeMembers, 1, 0},
	} {
		e.st.Exec(`DELETE FROM vuln_claimed_match WHERE name = $1`, starred)
		e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, $1, $2, $3 FROM repositories WHERE key = 'npm-local'`, c.pattern, c.source, c.scope)
		commit()
		findings, matches := e.findings("npm-noclaim", starred, "", ""), e.st.Number(`SELECT count(*) FROM vuln_claimed_match WHERE name = $1`, starred)
		if findings != c.findings || matches != c.matches {
			t.Errorf("with the %s claim %s: %d findings and %d claimed-name matches, want %d and %d", c.source, c.pattern, findings, matches, c.findings, c.matches)
		}
		e.st.Exec(`DELETE FROM namespace_claims WHERE pattern = $1`, c.pattern)
	}
}

// R-VULN-010, Q-VULN-65 (C6): the scope question the data rule asks, answered by the rule of the miss: a remote of a public
// upstream and a local repository that holds public packages are in scope, an unrecognised upstream and a name a claim
// in effect there covers are not.
func TestR_VULN_010_InScopeIsTheRuleOfTheMiss(t *testing.T) {
	e := newEnv(t)
	e.publish("npm-local", "quader-test-scope", "1.0.0")
	svc := e.service(evaluate.Options{Claims: fixedClaims{"quader-test-scope": {
		Repository: "it/npm-local", RepoID: e.st.Number(`SELECT id FROM repositories WHERE key = 'npm-local'`), Scope: repository.ScopeMembers,
	}}})
	ctx := context.Background()
	for _, tc := range []struct {
		repo, name string
		want       bool
	}{
		{"npm-remote", "left-pad", true},
		{"npm-mirror", "left-pad", false},
		{"npm-vendor", "left-pad", true},
		{"npm-noclaim", "left-pad", true},
		{"npm-local", "quader-test-scope", false},
		{"npm-noclaim", "quader-test-scope", true},
		{"files-internal", "left-pad", false},
	} {
		repo, err := e.rep.App.Repositories().ByName(ctx, qr(tc.repo))
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.InScope(ctx, repo, tc.name)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("%s/%s in scope = %v, want %v", tc.repo, tc.name, got, tc.want)
		}
	}
}
