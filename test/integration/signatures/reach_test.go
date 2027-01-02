//go:build integration

package signatures

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/project"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/signatures/job"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
)

// A project that starts to reach a checked signature reads its own trust (R-SIG-008, R-SIG-012), whatever judges the signature at that
// moment.

// afterReach is the store whose nth read of the projects that reach a batch is followed by act, before the batch goes on.
type afterReach struct {
	*sigstore.Store
	mu  sync.Mutex
	n   int
	act func()
}

func (a *afterReach) ReachingProjects(ctx context.Context, tx meta.Tx, ids []int64, projects []string) (map[int64][]string, error) {
	out, err := a.Store.ReachingProjects(ctx, tx, ids, projects)
	a.mu.Lock()
	a.n--
	now := a.n == 0
	a.mu.Unlock()
	if now {
		a.act()
	}
	return out, err
}

// during runs f, and act in a goroutine once f's job has read the projects that reach its signatures for the nth time; the job goes on when
// act ended or waits for a lock.
func (e *epochEnv) during(nth int, f func(j *job.Job) error, act func() error) {
	e.t.Helper()
	done := make(chan error, 1)
	j, err := job.New(job.Options{DB: e.db, Concurrency: 1, Store: &afterReach{Store: e.s, n: nth, act: func() {
		ended := make(chan struct{})
		go func() { done <- act(); close(ended) }()
		e.endedOrLocked(ended)
	}}})
	if err != nil {
		e.t.Fatal(err)
	}
	if err := f(j); err != nil {
		e.t.Fatalf("the run: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			e.t.Fatalf("beside the run: %v", err)
		}
	case <-time.After(10 * time.Second):
		e.t.Fatalf("nothing ran beside the run: it did not read the projects %d times", nth)
	}
}

// endedOrLocked returns when ended is closed or a backend waits for a lock, after 5 s at most.
func (e *epochEnv) endedOrLocked(ended <-chan struct{}) {
	for range 500 {
		select {
		case <-ended:
			return
		case <-time.After(10 * time.Millisecond):
			if e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0 {
				return
			}
		}
	}
}

// keyedProject turns project anchors on, unless they are, and gives the project a public-key anchor whose key made no signature.
func (e *epochEnv) keyedProject(key string) {
	e.t.Helper()
	e.anchoredProject(key, publicKeyMaterial(e.t))
}

// anchoredProject is keyedProject with the anchor's material.
func (e *epochEnv) anchoredProject(key string, material json.RawMessage) {
	e.t.Helper()
	ctx := context.Background()
	s, err := e.s.Settings(ctx)
	if err == nil && !s.ProjectAnchors {
		_, err = e.s.UpdateSettings(ctx, admin, true, s.Version)
	}
	if err == nil {
		_, err = e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
			Scope: anchors.ScopeProject, ProjectID: e.st.Text(`SELECT id::text FROM project WHERE key = $1`, key), Key: "release", Title: "Release",
			Kind: anchors.KindPublicKey, Material: material,
		})
	}
	if err != nil {
		e.t.Fatal(err)
	}
}

// projectRows are the signature's rows of projects at the current epoch, as "<project>:<state>" in order.
func (e *epochEnv) projectRows(id int64) string {
	e.t.Helper()
	return e.st.Text(`SELECT COALESCE(string_agg(p.key || ':' || t.state, ' ' ORDER BY p.key), '') FROM signature_trust t
		JOIN project p ON p.id = t.project_id JOIN signature_settings s ON s.anchor_epoch = t.anchor_epoch WHERE t.signature_id = $1`, id)
}

// fileItem stores an item of a file of bytes in the repository.
func (e *epochEnv) fileItem(repo int64) int64 {
	e.t.Helper()
	return e.st.Number(`WITH b AS (INSERT INTO blobs (sha256, sha1, md5, sha512, size)
			SELECT sha256(v), substring(sha512(v) FROM 1 FOR 20), decode(md5(v), 'hex'), sha512(v), octet_length(v) FROM (SELECT 'tool'::bytea AS v) c RETURNING sha256, size)
		INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) SELECT $1, 'tool.bin', '', 'file', sha256, size FROM b RETURNING id`, repo)
}

// record attaches the signature n of npmSignature in the repository as a detector's batch does.
func (e *epochEnv) record(s *sigstore.Store, n int, repo int64) error {
	raw := []byte(e.st.Text(`SELECT DISTINCT convert_from(raw, 'UTF8') FROM signature_objects o JOIN signatures s ON s.object_sha256 = o.sha256 WHERE s.subject_name = $1`,
		"tool@1.0."+strconv.Itoa(n)))
	b := signatures.Batch{RepoID: repo, Priority: signatures.PriorityFill, Candidates: []signatures.Candidate{{
		Object:  signatures.Object{SHA256: sha256.Sum256(raw), Scheme: signatures.SchemeNPMRegistry, Raw: raw, Size: int64(len(raw))},
		Subject: sha256.Sum256([]byte("tool-" + strconv.Itoa(n))), SubjectName: "tool@1.0." + strconv.Itoa(n), Role: "registry",
		Source: "document", Location: "tool#" + strconv.Itoa(n),
	}}}
	return e.db.InTx(context.Background(), func(tx meta.Tx) error { return s.Record(context.Background(), tx, b) })
}

// reopen is what a copy of the item to the repository target does before it attaches the item's signatures there; it answers the trust rows
// it removed.
func reopen(ctx context.Context, tx meta.Tx, source, item, target int64) (int64, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return 0, errors.New("not a PostgreSQL transaction")
	}
	return items.ReopenVerdicts(ctx, q.New(ptx), source, []int64{item}, target)
}

// TestR_SIG_008_AFirstAttachmentBesideAJobIsJudgedForItsProject: a signature is attached in a repository of a project with an anchor of its
// own, by a detector's batch or by a copy, while a job that judges the signature has read which projects reach it: a batch of the trust step
// before and after it holds the signature, or a check; or one that starts while the copy is open. The signature has the project's row once
// the trust step the attachment wakes ran. Integration in process, under a second beside the stack's start, seven rows of bytes.
func TestR_SIG_008_AFirstAttachmentBesideAJobIsJudgedForItsProject(t *testing.T) {
	ctx := context.Background()
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	e.st.RepositoryIn("ops", "ops-files", "local", "generic", `{}`)
	e.keyedProject("ops")
	repo := func(key string) int64 { return e.st.Number(`SELECT id FROM repositories WHERE key = $1`, key) }
	source, target := repo("files"), repo("ops-files")
	item := e.fileItem(source)

	// record attaches the signature n of npmSignature as a detector's batch does, copied as a copy of the item that carries it.
	record := func(n int, _ int64) error { return e.record(e.s, n, target) }
	attach := func(tx meta.Tx, n int, id int64) error {
		return exec(tx, `INSERT INTO signature_attachments (repo_id, signature_id, location, source) VALUES ($1, $2, $3, 'document')`, target, id, "tool#"+strconv.Itoa(n))
	}
	copied := func(n int, id int64) error {
		return e.db.InTx(ctx, func(tx meta.Tx) error {
			if _, err := reopen(ctx, tx, source, item, target); err != nil {
				return err
			}
			return attach(tx, n, id)
		})
	}
	trustStep := func(j *job.Job) error { return j.RunTrust(ctx, &result{}) }
	check := func(j *job.Job) error { return j.RunVerify(ctx, &result{}) }
	for i, c := range []struct {
		name   string
		run    func(j *job.Job) error
		nth    int
		attach func(n int, id int64) error
	}{
		{"a detector's batch beside the trust step that judges", trustStep, 1, record},
		{"a detector's batch beside the trust step that holds the signature", trustStep, 2, record},
		{"a copy beside the trust step that judges", trustStep, 1, copied},
		{"a copy beside the trust step that holds the signature", trustStep, 2, copied},
		{"a detector's batch beside a check", check, 1, record},
		{"a copy beside a check", check, 1, copied},
	} {
		n := i + 1
		id := e.npmSignature(n, "SHA256:a", "no_key", "", i >= 4)
		e.st.Exec(`UPDATE signature_attachments SET item_id = $1 WHERE signature_id = $2`, item, id)
		e.during(c.nth, c.run, func() error { return c.attach(n, id) })
		if err := e.j.RunTrust(ctx, &result{}); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := e.projectRows(id); got != "ops:untrusted" {
			t.Errorf("%s: the rows of projects are %q, want ops:untrusted", c.name, got)
		}
	}

	// A copy beside a signature no job judges when the copy starts, made due and checked while the copy is open.
	late := e.npmSignature(7, "SHA256:a", "failed", "", false)
	e.st.Exec(`UPDATE signature_attachments SET item_id = $1 WHERE signature_id = $2`, item, late)
	checked := make(chan error, 1)
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		if _, err := reopen(ctx, tx, source, item, target); err != nil {
			return err
		}
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			err := e.db.InTx(ctx, func(tx meta.Tx) error { return exec(tx, `UPDATE signatures SET due = true WHERE id = $1`, late) })
			if err == nil {
				err = e.j.RunVerify(ctx, &result{})
			}
			checked <- err
		}()
		e.endedOrLocked(ended)
		return attach(tx, 7, late)
	}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(<-checked, e.j.RunTrust(ctx, &result{})); err != nil {
		t.Fatal(err)
	}
	if got := e.projectRows(late); got != "ops:untrusted" {
		t.Errorf("a copy beside a signature made due meanwhile: the rows of projects are %q, want ops:untrusted", got)
	}
	if bad := e.bad.list(); len(bad) > 0 {
		t.Errorf("statements failed: %v", bad)
	}
}

// TestR_SIG_008_APartAttachedByACheckIsJudgedForItsProject: a check of an object's first signature copies its attachments to the object's
// further signatures. One that was checked before, and that the copy attaches in a repository of a project with an anchor of its own for the
// first time, has the project's row once the trust step the check wakes ran, whether it was checked long ago or its own check ends beside the
// copy; the same copy again forgets nothing and wakes nothing. Integration in process, under a second beside the stack's start, four rows of
// bytes.
func TestR_SIG_008_APartAttachedByACheckIsJudgedForItsProject(t *testing.T) {
	ctx := context.Background()
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	e.st.RepositoryIn("ops", "ops-files", "local", "generic", `{}`)
	e.keyedProject("ops")
	wakes := 0
	s := sigstore.New(sigstore.Options{Runner: e.db, WakeTrust: func(context.Context, meta.Tx) error { wakes++; return nil }})
	addParts := func(tx meta.Tx, first int64) error { _, err := s.AddParts(ctx, tx, first, 2); return err }
	// object is an object of two signatures attached in web, the second in the state named; the first is attached in ops too.
	object := func(n int, state string, due bool) (first, second int64) {
		first = e.npmSignature(n, "SHA256:a", "valid", "", false)
		second = e.st.Number(`INSERT INTO signatures (object_sha256, part, subject_sha256, subject_name, role, state, key_ids, signed_digest, digest_alg, due)
			SELECT object_sha256, 1, subject_sha256, subject_name, role, $2, key_ids, signed_digest, digest_alg, $3 FROM signatures WHERE id = $1 RETURNING id`, first, state, due)
		e.st.Exec(`INSERT INTO signature_attachments (repo_id, signature_id, location, source)
			SELECT repo_id, $2, location, source FROM signature_attachments WHERE signature_id = $1`, first, second)
		if err := e.j.RunTrust(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
		e.st.Exec(`INSERT INTO signature_attachments (repo_id, signature_id, location, source)
			SELECT r.id, $1, 'tool.sig', 'document' FROM repositories r WHERE r.key = 'ops-files'`, first)
		return first, second
	}
	judged := func(name string, second int64) {
		t.Helper()
		if err := e.j.RunTrust(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
		if got := e.projectRows(second); got != "ops:untrusted" || wakes != 1 {
			t.Errorf("%s: the rows of projects are %q after %d wake-ups, want ops:untrusted after one", name, got, wakes)
		}
	}

	first, second := object(1, "valid", false)
	for range 2 {
		if err := e.db.InTx(ctx, func(tx meta.Tx) error { return addParts(tx, first) }); err != nil {
			t.Fatal(err)
		}
	}
	judged("a signature checked before", second)

	// The second signature's own check has read its reach and writes its verdict while the copy runs.
	wakes = 0
	first, second = object(2, "pending", true)
	done := make(chan error, 1)
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		if err := exec(tx, `UPDATE signatures SET state = 'valid', due = false WHERE id = $1`, second); err != nil {
			return err
		}
		if err := exec(tx, `INSERT INTO signature_trust (signature_id, state, time_anchor_ids, anchor_epoch)
			SELECT $1, 'untrusted', '{}', anchor_epoch FROM signature_settings`, second); err != nil {
			return err
		}
		go func() { done <- e.db.InTx(ctx, func(tx meta.Tx) error { return addParts(tx, first) }) }()
		e.waitLocked(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	judged("a signature whose check ends beside the copy", second)
	if bad := e.bad.list(); len(bad) > 0 {
		t.Errorf("statements failed: %v", bad)
	}
}

// TestR_SIG_008_AnAttachmentLeavesTheVerdictOfTheInstallation: a checked signature that a detector's batch, a copy or the check of an
// object of several parts attaches in a further repository keeps its row of the installation, and no trust step is woken, while no project's
// anchor can apply: there is none, the one there is is switched off, or project anchors are; the gate of the first repository passes as
// before. Once such an anchor applies, by its creation or by either switch, the trust step judges every signature again and each has the
// project's row; an attachment then has both rows computed. Integration in process, under a second beside the stack's start, two dozen rows
// of bytes.
func TestR_SIG_008_AnAttachmentLeavesTheVerdictOfTheInstallation(t *testing.T) {
	ctx := context.Background()
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	e.st.RepositoryIn("ops", "ops-files", "local", "generic", `{}`)
	source, target := e.st.Number(`SELECT id FROM repositories WHERE key = 'files'`), e.st.Number(`SELECT id FROM repositories WHERE key = 'ops-files'`)
	item := e.fileItem(source)
	woken := int64(0)
	s := sigstore.New(sigstore.Options{Runner: e.db, WakeTrust: func(context.Context, meta.Tx) error { woken++; return nil }})
	attach := func(tx meta.Tx, id int64) error {
		return exec(tx, `INSERT INTO signature_attachments (repo_id, signature_id, location, source) VALUES ($1, $2, 'tool.sig', 'document')`, target, id)
	}
	trust := func() {
		t.Helper()
		if err := e.j.RunTrust(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	signed := func() int64 {
		n++
		id := e.npmSignature(n, "SHA256:a", "valid", "", false)
		e.st.Exec(`UPDATE signature_attachments SET item_id = $1 WHERE signature_id = $2`, item, id)
		return id
	}
	installations := func(id int64) int64 {
		return e.st.Number(`SELECT count(*) FROM signature_trust WHERE signature_id = $1 AND project_id IS NULL`, id)
	}
	// Each road attaches a judged signature in ops for the first time and answers it.
	roads := []struct {
		name   string
		attach func() (int64, error)
	}{
		{"a detector's batch", func() (int64, error) {
			id := signed()
			trust()
			return id, e.record(s, n, target)
		}},
		{"a copy", func() (int64, error) {
			id := signed()
			trust()
			return id, e.db.InTx(ctx, func(tx meta.Tx) error {
				forgot, err := reopen(ctx, tx, source, item, target)
				if err != nil {
					return err
				}
				if forgot > 0 { // where the copy wakes the trust step
					woken++
				}
				return attach(tx, id)
			})
		}},
		{"a check of an object of two parts", func() (int64, error) {
			first := signed()
			second := e.st.Number(`INSERT INTO signatures (object_sha256, part, subject_sha256, subject_name, role, state, key_ids, signed_digest, digest_alg, due)
				SELECT object_sha256, 1, subject_sha256, subject_name, role, state, key_ids, signed_digest, digest_alg, false FROM signatures WHERE id = $1 RETURNING id`, first)
			e.st.Exec(`INSERT INTO signature_attachments (repo_id, signature_id, location, source)
				SELECT repo_id, $2, location, source FROM signature_attachments WHERE signature_id = $1`, first, second)
			trust()
			return second, e.db.InTx(ctx, func(tx meta.Tx) error {
				if err := attach(tx, first); err != nil {
					return err
				}
				_, err := s.AddParts(ctx, tx, first, 2)
				return err
			})
		}},
	}
	var ids []int64
	attached := func(when string, kept int64) {
		t.Helper()
		for _, r := range roads {
			woken = 0
			id, err := r.attach()
			if err != nil {
				t.Fatalf("%s, %s: %v", when, r.name, err)
			}
			if got := installations(id); got != kept || woken != 1-kept {
				t.Errorf("%s, %s: %d rows of the installation after %d wake-ups, want %d after %d", when, r.name, got, woken, kept, 1-kept)
			}
			ids = append(ids, id)
		}
	}
	judged := func(when string) {
		t.Helper()
		trust()
		for _, id := range ids {
			if got := e.projectRows(id); got != "ops:untrusted" || installations(id) != 1 {
				t.Errorf("%s: signature %d has the rows of projects %q and %d of the installation, want ops:untrusted and one", when, id, got, installations(id))
			}
		}
	}

	attached("without a project's anchor", 1)

	// The gate of the first repository, before and after an attachment of a signature the installation trusts.
	release, err := e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
		Scope: anchors.ScopeInstallation, Key: "release", Title: "Release", Kind: anchors.KindPublicKey, Material: publicKeyMaterial(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	trusted := signed()
	e.st.Exec(`UPDATE signatures SET role = 'publisher' WHERE id = $1`, trusted) // a role the gate counts
	trust()
	e.st.Exec(`UPDATE signature_trust SET state = 'internal', anchor_ids = ARRAY[$2::bigint] WHERE signature_id = $1`, trusted, release.ID)
	web, subject := e.st.Text(`SELECT id::text FROM project WHERE key = 'web'`), sha256.Sum256([]byte("tool-"+strconv.Itoa(n)))
	passes := func(when string) {
		t.Helper()
		snap, err := e.s.GateSnapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := e.s.GateRows(ctx, web, []int64{source}, [][32]byte{subject})
		if err != nil {
			t.Fatal(err)
		}
		if got := gate.Judge(snap, nil, [][32]byte{subject}, rows, nil, false); got.Outcome != gate.Pass {
			t.Errorf("%s: the gate of web/files answers %+v, want a pass", when, got)
		}
	}
	passes("judged")
	if err := e.record(s, n, target); err != nil {
		t.Fatal(err)
	}
	passes("attached in ops/ops-files")
	ids = append(ids, trusted)

	e.keyedProject("ops")
	judged("an anchor of the project created")
	attached("with a project's anchor", 0)
	judged("attached with a project's anchor")

	on, off := true, false
	own := e.st.Number(`SELECT id FROM signature_anchors WHERE scope = 'project'`)
	anchor := func(enabled *bool) {
		t.Helper()
		if _, err := e.s.UpdateAnchor(ctx, admin, own, signatures.AnchorPatch{Enabled: enabled}, 0); err != nil {
			t.Fatal(err)
		}
	}
	projects := func(allowed bool) {
		t.Helper()
		cur, err := e.s.Settings(ctx)
		if err == nil {
			_, err = e.s.UpdateSettings(ctx, admin, allowed, cur.Version)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	anchor(&off)
	attached("with the project's anchor switched off", 1)
	anchor(&on)
	judged("the project's anchor switched on")
	projects(false)
	attached("with project anchors switched off", 1)
	projects(true)
	judged("project anchors switched on")
	if bad := e.bad.list(); len(bad) > 0 {
		t.Errorf("statements failed: %v", bad)
	}
}

// unheard drops what the service of projects announces: no replica listens here.
type unheard struct{ authz.Changes }

func (unheard) Notify(meta.Tx, string, int, any) error { return nil }

// reachRuns takes the waiting runs of signature-trust for one project from the queue and runs them with their arguments, until none waits.
// It answers how many it ran.
func (e *epochEnv) reachRuns() (int, error) {
	const take = `WITH j AS (DELETE FROM job WHERE id = (SELECT id FROM job WHERE kind = 'signature-trust' AND dedup_key LIKE 'signature-trust/%' LIMIT 1)
		RETURNING args) SELECT COALESCE((SELECT args::text FROM j), '')`
	for n := 0; ; n++ {
		args, err := e.st.TryText(take)
		if err != nil || args == "" {
			return n, err
		}
		if err := e.j.RunTrustStep(context.Background(), &result{}, json.RawMessage(args)); err != nil {
			return n, err
		}
	}
}

// TestR_SIG_012_AProjectThatStartsToReachByAMemberOrAMoveReadsItsOwnTrust: a checked signature attached in a repository that a project's
// virtual repository starts to list, or that is moved into the project, gets the project's row by the run the change queues, whatever else
// judges it at that moment, and keeps the others; a refuted one of the scheme sigstore-bundle is checked again. A project without an anchor
// of its own, and project anchors that are off, give no row, and a run asked for again writes nothing. Integration in process, under a
// second beside the stack's start, a dozen rows of bytes.
func TestR_SIG_012_AProjectThatStartsToReachByAMemberOrAMoveReadsItsOwnTrust(t *testing.T) {
	ctx := context.Background()
	e := newEpochEnv(t, 0)
	webs, opss, nobodys := newSigningKey(t), newSigningKey(t), newSigningKey(t)
	keyID := func(k signingKey) string { return "SHA256:" + base64.StdEncoding.EncodeToString(k.sum[:]) }
	named := func(k signingKey) json.RawMessage {
		m, err := json.Marshal(anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{{PEM: k.pem, KeyID: keyID(k)}}}})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	e.st.Repository("web/all", "virtual", "generic", `{}`)
	for _, p := range []string{"ops", "docs"} {
		e.st.RepositoryIn(p, p+"-all", "virtual", "generic", `{}`)
	}
	e.anchoredProject("web", named(webs))
	e.anchoredProject("ops", named(opss))
	id := func(table, key string) string { return e.st.Text(`SELECT id::text FROM `+table+` WHERE key = $1`, key) }

	// list lists the repository in the project's virtual one as a save does, move moves it out of ops.
	list := func(inProject, virtual string) func(repo string) error {
		return func(repo string) error {
			v, m := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, virtual), e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)
			return e.db.InTx(ctx, func(tx meta.Tx) error {
				if err := exec(tx, `INSERT INTO virtual_members (virtual_id, position, member_id)
					SELECT $1, (SELECT count(*) FROM virtual_members WHERE virtual_id = $1), $2`, v, m); err != nil {
					return err
				}
				_, err := e.s.RecheckAddedMembers(ctx, tx, id("project", inProject), v, []int64{m})
				return err
			})
		}
	}
	moves := project.New(project.Options{DB: e.db, Changes: unheard{}, OnRepositoryMoved: func(ctx context.Context, tx meta.Tx, toProjectID string) error {
		return job.WakeTrustReach(ctx, tx, toProjectID, true)
	}})
	move := func(target string) func(repo string) error {
		return func(repo string) error {
			_, _, err := moves.MoveRepository(ctx, authz.Subject{}, qname.Repo{Project: "ops", Key: repo}, target, false)
			return err
		}
	}
	webLists := list("web", "all")
	trustStep := func(j *job.Job) error { return j.RunTrust(ctx, &result{}) }
	check := func(j *job.Job) error { return j.RunVerify(ctx, &result{}) }
	n := 0
	// attached stores the signature of a key over the next version, due, in a new repository: upstream's, or one of ops.
	attached := func(k signingKey, upstream bool) (string, int64) {
		t.Helper()
		n++
		repo := "repo-" + strconv.Itoa(n)
		if upstream {
			e.st.Exec(`WITH r AS (INSERT INTO repositories (key, class, format, config, project_id)
					SELECT $1, 'remote', 'generic', '{}', id FROM project WHERE key = 'upstream' RETURNING id)
				INSERT INTO upstream_repository (repository_id, kind) SELECT id, 'preset' FROM r`, repo)
		} else {
			e.st.RepositoryIn("ops", repo, "local", "generic", `{}`)
		}
		sum := sha256.Sum256([]byte("tool-" + strconv.Itoa(n)))
		sig, err := ecdsa.SignASN1(rand.Reader, k.key, sum[:])
		if err != nil {
			t.Fatal(err)
		}
		return repo, e.npmSigned(n, repo, sig, keyID(k), "pending", "", true)
	}
	runs := func(want int) {
		t.Helper()
		if got, err := e.reachRuns(); err != nil || got != want {
			t.Errorf("%d runs for a project, want %d: %v", got, want, err)
		}
	}
	state := func(id int64) string {
		return e.st.Text(`SELECT state FROM signatures WHERE id = $1`, id) + " " + e.projectRows(id)
	}

	for _, c := range []struct {
		name     string
		key      signingKey
		upstream bool
		before   string
		change   func(repo string) error
		after    string
	}{
		{"a member listed, signed by a key only the project holds", webs, true, "no_key ", webLists, "valid web:internal"},
		{"a member listed, signed by a key nobody holds", nobodys, true, "no_key ", webLists, "no_key web:untrusted"},
		{"a repository moved in, signed by a key only its project holds", webs, false, "no_key ops:untrusted", move("web"), "valid web:internal"},
		{"a repository moved in, signed by a key of the project it leaves", opss, false, "valid ops:internal", move("web"), "valid web:untrusted"},
		{"a member listed by a project without an anchor", webs, true, "no_key ", list("docs", "docs-all"), "no_key "},
		{"a repository moved into a project without an anchor", opss, false, "valid ops:internal", move("docs"), "valid ops:internal"},
	} {
		repo, sig := attached(c.key, c.upstream)
		if err := e.j.RunVerify(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
		if got := state(sig); got != c.before {
			t.Errorf("%s: %q before, want %q", c.name, got, c.before)
		}
		if err := c.change(repo); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		runs(1)
		if got := state(sig); got != c.after {
			t.Errorf("%s: %q, want %q", c.name, got, c.after)
		}
	}

	// A move into the same project changes nothing.
	repo, _ := attached(opss, false)
	if err := move("ops")(repo); err != nil {
		t.Fatal(err)
	}
	runs(0)

	// A signature two projects reach keeps the row of the one that reached it before.
	repo, sig := attached(opss, true)
	for _, by := range []func(string) error{list("ops", "ops-all"), webLists} {
		if err := e.j.RunVerify(ctx, &result{}); err != nil {
			t.Fatal(err)
		}
		if err := by(repo); err != nil {
			t.Fatal(err)
		}
		runs(1)
	}
	if got := state(sig); got != "valid ops:internal web:untrusted" {
		t.Errorf("a signature two projects reach: %q, want %q", got, "valid ops:internal web:untrusted")
	}
	// A run asked for again finds nothing to do.
	written := func() string {
		return e.st.Text(`SELECT string_agg(ctid::text || xmin::text, ' ' ORDER BY signature_id, project_id) FROM signature_trust`)
	}
	was := written()
	if err := e.db.InTx(ctx, func(tx meta.Tx) error { return job.WakeTrustReach(ctx, tx, id("project", "web"), true) }); err != nil {
		t.Fatal(err)
	}
	if runs(1); written() != was {
		t.Errorf("a run asked for again wrote rows")
	}

	// A job that judges the signature read the projects that reach it before the member was written.
	for _, c := range []struct {
		name string
		run  func(j *job.Job) error
		nth  int
	}{
		{"the trust step that judges", trustStep, 1},
		{"the trust step that holds the signature", trustStep, 2},
		{"a check", check, 1},
	} {
		repo, sig := attached(nobodys, true)
		if c.name != "a check" {
			if err := e.j.RunVerify(ctx, &result{}); err != nil {
				t.Fatal(err)
			}
			e.st.Exec(`DELETE FROM signature_trust WHERE signature_id = $1`, sig)
		}
		e.during(c.nth, c.run, func() error {
			if err := webLists(repo); err != nil {
				return err
			}
			_, err := e.reachRuns()
			return err
		})
		if got := state(sig); got != "no_key web:untrusted" {
			t.Errorf("a member listed beside %s: %q, want %q", c.name, got, "no_key web:untrusted")
		}
	}

	// A bundle that a named key refuted, and one refuted while the run for the moved repository starts, are checked again.
	refuted := func(name string, state string, due bool) (string, int64) {
		t.Helper()
		n++
		repo := "repo-" + strconv.Itoa(n)
		e.st.RepositoryIn("ops", repo, "local", "generic", `{}`)
		sig := e.st.Number(`WITH o AS (INSERT INTO signature_objects (sha256, scheme, raw, size) VALUES (sha256($1::bytea), 'sigstore-bundle', $1::bytea, length($1::bytea)) RETURNING sha256)
			INSERT INTO signatures (object_sha256, subject_sha256, role, state, reason, due) SELECT sha256, sha256, 'publisher', $2, CASE $2 WHEN 'invalid' THEN 'signature_mismatch' END, $3
			FROM o RETURNING id`, []byte(name), state, due)
		e.st.Exec(`INSERT INTO signature_attachments (repo_id, signature_id, location, source) SELECT id, $1, $2, 'sibling' FROM repositories WHERE key = $2`, sig, repo)
		return repo, sig
	}
	due := func(id int64) bool {
		return e.st.Number(`SELECT count(*) FROM signatures WHERE id = $1 AND due`, id) == 1
	}
	repo, sig = refuted("refuted", "invalid", false)
	if err := move("web")(repo); err != nil {
		t.Fatal(err)
	}
	if runs(1); !due(sig) {
		t.Errorf("the refuted bundle of a repository moved in is not checked again")
	}
	repo, sig = refuted("refuted beside the move", "pending", true)
	done := make(chan error, 1)
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		if err := exec(tx, `SELECT 1 FROM signatures WHERE id = $1 FOR UPDATE`, sig); err != nil {
			return err
		}
		if err := move("web")(repo); err != nil {
			return err
		}
		go func() { _, err := e.reachRuns(); done <- err }()
		e.waitLocked(1)
		return exec(tx, `UPDATE signatures SET state = 'invalid', reason = 'signature_mismatch', due = false WHERE id = $1`, sig)
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil || !due(sig) {
		t.Errorf("a bundle refuted beside the move is not checked again: %v", err)
	}

	// While project anchors are off, a save queues nothing and the run of a move ends without a row.
	e.st.Exec(`UPDATE signatures SET due = false`)
	s, err := e.s.Settings(ctx)
	if err == nil {
		_, err = e.s.UpdateSettings(ctx, admin, false, s.Version)
	}
	if err != nil {
		t.Fatal(err)
	}
	listed, one := attached(webs, true)
	moved, two := attached(webs, false)
	if err := e.j.RunVerify(ctx, &result{}); err != nil {
		t.Fatal(err)
	}
	if err := webLists(listed); err != nil {
		t.Fatal(err)
	}
	runs(0)
	if err := move("web")(moved); err != nil {
		t.Fatal(err)
	}
	runs(1)
	if a, b := state(one), state(two); a != "no_key " || b != "no_key " {
		t.Errorf("with project anchors off: %q and %q, want no row of a project", a, b)
	}
	if bad := e.bad.list(); len(bad) > 0 {
		t.Errorf("statements failed: %v", bad)
	}
}
