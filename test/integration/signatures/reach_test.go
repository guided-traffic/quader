//go:build integration

package signatures

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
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

// keyedProject turns project anchors on, unless they are, and gives the project a public-key anchor whose key made no signature.
func (e *epochEnv) keyedProject(key string) {
	e.t.Helper()
	ctx := context.Background()
	s, err := e.s.Settings(ctx)
	if err == nil && !s.ProjectAnchors {
		_, err = e.s.UpdateSettings(ctx, admin, true, s.Version)
	}
	if err == nil {
		_, err = e.s.CreateAnchor(ctx, admin, signatures.AnchorInput{
			Scope: anchors.ScopeProject, ProjectID: e.st.Text(`SELECT id::text FROM project WHERE key = $1`, key), Key: "release", Title: "Release",
			Kind: anchors.KindPublicKey, Material: publicKeyMaterial(e.t),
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

// TestR_SIG_008_AFirstAttachmentBesideAJobIsJudgedForItsProject: a signature is attached in a repository of a project with an anchor of its
// own, by a detector's batch or by a copy, while a job that judges the signature has read which projects reach it: a batch of the trust step
// before and after it holds the signature, or a check. The signature has the project's row once the trust step the attachment wakes ran.
// Integration in process, under a second beside the stack's start, six rows of bytes.
func TestR_SIG_008_AFirstAttachmentBesideAJobIsJudgedForItsProject(t *testing.T) {
	ctx := context.Background()
	e := newEpochEnv(t, 0)
	e.st.Repository("web/files", "local", "generic", `{}`)
	e.st.RepositoryIn("ops", "ops-files", "local", "generic", `{}`)
	e.keyedProject("ops")
	repo := func(key string) int64 { return e.st.Number(`SELECT id FROM repositories WHERE key = $1`, key) }
	source, target := repo("files"), repo("ops-files")
	item := e.st.Number(`WITH b AS (INSERT INTO blobs (sha256, sha1, md5, sha512, size)
			SELECT sha256(v), substring(sha512(v) FROM 1 FOR 20), decode(md5(v), 'hex'), sha512(v), octet_length(v) FROM (SELECT 'tool'::bytea AS v) c RETURNING sha256, size)
		INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size) SELECT $1, 'tool.bin', '', 'file', sha256, size FROM b RETURNING id`, source)

	// record attaches the signature n of npmSignature as a detector's batch does, copied as a copy of the item that carries it.
	record := func(n int, _ int64) error {
		raw := []byte(e.st.Text(`SELECT convert_from(raw, 'UTF8') FROM signature_objects o JOIN signatures s ON s.object_sha256 = o.sha256 WHERE s.subject_name = $1`,
			"tool@1.0."+strconv.Itoa(n)))
		b := signatures.Batch{RepoID: target, Priority: signatures.PriorityFill, Candidates: []signatures.Candidate{{
			Object:  signatures.Object{SHA256: sha256.Sum256(raw), Scheme: signatures.SchemeNPMRegistry, Raw: raw, Size: int64(len(raw))},
			Subject: sha256.Sum256([]byte("tool-" + strconv.Itoa(n))), SubjectName: "tool@1.0." + strconv.Itoa(n), Role: "registry",
			Source: "document", Location: "tool#" + strconv.Itoa(n),
		}}}
		return e.db.InTx(ctx, func(tx meta.Tx) error { return e.s.Record(ctx, tx, b) })
	}
	copied := func(n int, id int64) error {
		return e.db.InTx(ctx, func(tx meta.Tx) error {
			ptx, ok := postgres.Unwrap(tx)
			if !ok {
				return fmt.Errorf("not a PostgreSQL transaction")
			}
			if _, err := items.ReopenVerdicts(ctx, q.New(ptx), source, []int64{item}, target); err != nil {
				return err
			}
			return exec(tx, `INSERT INTO signature_attachments (repo_id, signature_id, location, source) VALUES ($1, $2, $3, 'document')`, target, id, "tool#"+strconv.Itoa(n))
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
	if bad := e.bad.list(); len(bad) > 0 {
		t.Errorf("statements failed: %v", bad)
	}
}
