//go:build integration

package files

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
)

// copyEnv is one replica with a job worker and the formats' seam: two generic repositories, a third whose storage quota is used up,
// and a repository of the probe format. storage.delete.max_sync_items is 2, so that a tree of three files is copied by the job.
type copyEnv struct {
	e *env
	r *replica
}

// at is the copyEnv as the subtest t sees it: its helpers report a failure against t and stop t's goroutine (Q-ARCH-1327).
func (c *copyEnv) at(t *testing.T) *copyEnv {
	if c == nil {
		return nil
	}
	return &copyEnv{e: c.e.at(t), r: c.r.at(t)}
}

func newCopyEnv(t *testing.T) *copyEnv {
	t.Helper()
	e := newEnv(t)
	e.breakGlass()
	deps := formathost.Deps{Bindings: formathost.NewBindings()}
	if err := deps.Bindings.Bind("probe", probePort{}); err != nil {
		t.Fatal(err)
	}
	seam := copyOwnershipSeam{formathost.NewFilesSeam(func() (formats.Host, error) { return nil, nil }, deps)}
	r := e.newReplica("a", replicaOpts{
		worker: true, quota: true, malware: true, hooks: formathost.NewHooks(deps), formats: seam,
		storage: func(c *config.Storage) { c.Delete.MaxSyncItems = 2 },
	})
	r.createRepository("gen-staging", nil)
	r.createRepository("gen-release", nil)
	r.createRepository("gen-small", map[string]any{"storage": map[string]any{"quota": 1 << 20}})
	// The repository counts as full: a delta of its whole quota, as the usage fold would record a stored MiB.
	e.exec("INSERT INTO storage_usage_deltas (repo_id, logical_bytes) SELECT id, 1048576 FROM repositories WHERE key = 'gen-small'")
	r.createRepository("probe-local", map[string]any{"format": "probe"})
	for _, u := range []string{"ci", "mover", "viewer"} {
		e.user(u)
	}
	all := []string{"gen-staging", "gen-release", "gen-small", "probe-local"}
	e.grant(r, "copy-ci", all, authz.PatternLists{}, map[string][]string{"user:ci": {"read", "deploy"}})
	e.grant(r, "copy-mover", []string{"gen-staging", "gen-release"}, authz.PatternLists{}, map[string][]string{"user:mover": {"read", "deploy", "delete", "overwrite"}})
	e.grant(r, "copy-viewer", []string{"gen-staging", "gen-release"}, authz.PatternLists{}, map[string][]string{"user:viewer": {"read"}})
	waitFor(t, "the policies", 10*time.Second, func() bool {
		return r.get("viewer", "/files/it/gen-release/").status == 200 && r.get("mover", "/files/it/gen-staging/").status == 200 &&
			r.get("ci", "/files/it/gen-small/").status == 200
	})
	for path, content := range map[string]string{
		"tools/widget/2.3/a.bin": "alpha", "tools/widget/2.3/sub/b.bin": "beta",
		"held/1/bad.bin": "bad", "held/1/good.bin": "good", "swap/1/s.bin": "planned",
		"move/1/x.bin": "ex", "owned/1/o.bin": "oh", "job/1.bin": "one", "job/2.bin": "two", "job/3.bin": "three",
		"chain/x/x/z": "deep", "chain/x/z": "flat",
	} {
		if res := r.put("ci", "/files/it/gen-staging/"+path, content); res.status != 201 {
			t.Fatalf("upload %s: %d %s", path, res.status, res.body)
		}
	}
	return &copyEnv{e: e, r: r}
}

// copyOwnershipSeam is the formats' seam whose removal check refuses every file below owned/, as a format refuses the removal of a
// package owned by another owner (R-AUTHZ-018).
type copyOwnershipSeam struct{ *formathost.FilesSeam }

func (s copyOwnershipSeam) CheckRemoval(ctx context.Context, tx meta.Tx, rm files.Removal) error {
	for _, f := range rm.Files {
		if strings.HasPrefix(f, "owned/") {
			return errs.E(errs.Forbidden, errs.CodePackageOwnedByOtherOwner, "The package is owned by another owner.")
		}
	}
	return s.FilesSeam.CheckRemoval(ctx, tx, rm)
}

func (c *copyEnv) copy(t *testing.T, user, op, srcRepo, src, tgtRepo, tgt string, extra map[string]any) (int, map[string]any) {
	t.Helper()
	body := map[string]any{
		"source": map[string]string{"repository": "it/" + srcRepo, "path": src},
		"target": map[string]string{"repository": "it/" + tgtRepo, "path": tgt},
	}
	for k, v := range extra {
		body[k] = v
	}
	res := c.r.postJSON(user, "/api/v1/content/"+op, body)
	if res.status >= 500 {
		t.Fatalf("%s: %d %s", op, res.status, res.body)
	}
	return res.status, res.json(t)
}

func codes(out map[string]any) []string {
	var cs []string
	msgs, _ := out["messages"].([]any)
	for _, m := range msgs {
		cs = append(cs, m.(map[string]any)["code"].(string))
	}
	return cs
}

// TestR_STOR_019_CopyAndMove runs the copy and the move of R-STOR-019 against PostgreSQL and the object store, in process: a copy
// between generic repositories repeated, a dry run without deploy, a target over its quota, a generic file into a format's repository,
// an overwrite whose replaced content goes to the trash can, a copy that replaces one of its own sources, a move, a rename over a file and
// the replay of both moves' journal entries, what the source refuses a download of and what was replaced since the plan, and the job of a
// tree above storage.delete.max_sync_items. About 3 s; sixteen files of at most eight bytes.
func TestR_STOR_019_CopyAndMove(t *testing.T) {
	c := newCopyEnv(t)
	r := c.r

	t.Run("R-STOR-019 a copy repeated succeeds and reports every file unchanged, without nesting and without an object-store request", func(t *testing.T) {
		c := c.at(t)
		r := r.at(t)
		gets, puts := r.obj.gets.Load(), r.obj.puts.Load()
		status, out := c.copy(t, "ci", "copy", "gen-staging", "tools/widget/2.3", "gen-release", "tools/widget/2.3", nil)
		if status != 200 || out["files"] != 2.0 || out["unchanged"] != 0.0 || out["bytes"] != 9.0 || len(codes(out)) != 0 {
			t.Fatalf("first copy: %d %v", status, out)
		}
		status, out = c.copy(t, "ci", "copy", "gen-staging", "tools/widget/2.3", "gen-release", "tools/widget/2.3", nil)
		if status != 200 || out["files"] != 0.0 || out["unchanged"] != 2.0 || len(codes(out)) != 0 {
			t.Fatalf("second copy: %d %v", status, out)
		}
		if r.obj.gets.Load() != gets || r.obj.puts.Load() != puts {
			t.Errorf("the copy made object-store requests: %d gets, %d puts", r.obj.gets.Load()-gets, r.obj.puts.Load()-puts)
		}
		if got := r.get("ci", "/files/it/gen-release/tools/widget/2.3/sub/b.bin"); got.status != 200 || got.text() != "beta" {
			t.Fatalf("the copied file: %d %q", got.status, got.body)
		}
		if n := c.e.number("SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'gen-release' AND i.path LIKE '%2.3/2.3%'"); n != 0 {
			t.Errorf("the target holds a nested 2.3/2.3: %d items", n)
		}
		if n := len(r.rec.ofType(audit.EventArtifactCopied)); n != 2 {
			t.Errorf("artifact.copied events: %d, want 2 (the repeat records none)", n)
		}
	})

	t.Run("R-STOR-022 an overwrite by a copy keeps the replaced content in the trash can", func(t *testing.T) {
		r := r.at(t)
		c := c.at(t)
		if res := r.put("ci", "/files/it/gen-release/over/v.bin", "old"); res.status != 201 {
			t.Fatalf("upload: %d %s", res.status, res.body)
		}
		status, out := c.copy(t, "mover", "copy", "gen-staging", "tools/widget/2.3/a.bin", "gen-release", "over/v.bin", map[string]any{"overwrite": true})
		if status != 200 || out["files"] != 1.0 {
			t.Fatalf("copy: %d %v", status, out)
		}
		if got := r.get("ci", "/files/it/gen-release/over/v.bin"); got.text() != "alpha" {
			t.Errorf("the target serves %q, want the copy's content", got.body)
		}
		if n := c.e.number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN trash_operations o ON o.id = i.trash_operation
			WHERE r.key = 'gen-release' AND i.path = 'over/v.bin' AND i.trashed_at IS NOT NULL AND i.size = 3 AND o.cause = 'overwrite'`); n != 1 {
			t.Errorf("%d trashed entries of the replaced content, want one of the cause overwrite (Q-STOR-746)", n)
		}
	})

	t.Run("R-STOR-019 a copy within a repository refuses a source that an earlier file of it replaced", func(t *testing.T) {
		c := c.at(t)
		r := r.at(t)
		status, out := c.copy(t, "mover", "copy", "gen-staging", "chain/x", "gen-staging", "chain", map[string]any{"overwrite": true})
		if cs := codes(out); status != 200 || out["files"] != 1.0 || len(cs) != 1 || cs[0] != "source_gone" {
			t.Fatalf("copy: %d %v", status, out)
		}
		if got := r.get("ci", "/files/it/gen-staging/chain/x/z"); got.text() != "deep" {
			t.Errorf("the replaced file serves %q, want the copy's content", got.body)
		}
		if got := r.get("ci", "/files/it/gen-staging/chain/z"); got.status != 404 {
			t.Errorf("the file whose source was replaced is there: %d %q", got.status, got.body)
		}
	})

	t.Run("R-STOR-019 a dry run without deploy lists forbidden per item and changes nothing", func(t *testing.T) {
		c := c.at(t)
		r := r.at(t)
		status, out := c.copy(t, "viewer", "copy", "gen-staging", "tools/widget/2.3", "gen-release", "dry/2.3", map[string]any{"dryRun": true})
		if cs := codes(out); status != 200 || len(cs) != 2 || cs[0] != "forbidden" || cs[1] != "forbidden" || out["files"] != 0.0 {
			t.Fatalf("dry run: %d %v", status, out)
		}
		if got := r.get("ci", "/files/it/gen-release/dry/2.3/a.bin"); got.status != 404 {
			t.Errorf("the dry run stored a file: %d", got.status)
		}
		status, out = c.copy(t, "ci", "copy", "gen-staging", "tools/widget/2.3", "gen-release", "dry/2.3", map[string]any{"dryRun": true})
		if status != 200 || out["files"] != 2.0 || len(codes(out)) != 0 || r.get("ci", "/files/it/gen-release/dry/2.3/a.bin").status != 404 {
			t.Fatalf("a dry run that would copy: %d %v", status, out)
		}
	})

	t.Run("R-STOR-019 a dry run of a move without delete on the source lists forbidden per item and changes nothing", func(t *testing.T) {
		c := c.at(t)
		r := r.at(t)
		status, out := c.copy(t, "ci", "move", "gen-staging", "tools/widget/2.3", "gen-release", "dry-move/2.3", map[string]any{"dryRun": true})
		if cs := codes(out); status != 200 || len(cs) != 2 || cs[0] != "forbidden" || cs[1] != "forbidden" || out["files"] != 0.0 {
			t.Fatalf("dry run of a move: %d %v", status, out)
		}
		if got := r.get("ci", "/files/it/gen-staging/tools/widget/2.3/a.bin"); got.status != 200 {
			t.Errorf("the source is gone after a refused dry run: %d", got.status)
		}
	})

	t.Run("R-STOR-019 a target over its storage quota is reported per item", func(t *testing.T) {
		c := c.at(t)
		status, out := c.copy(t, "ci", "copy", "gen-staging", "tools/widget/2.3", "gen-small", "w", nil)
		if cs := codes(out); status != 200 || len(cs) != 2 || cs[0] != "quota_exceeded" || out["files"] != 0.0 {
			t.Fatalf("copy into a full repository: %d %v", status, out)
		}
	})

	t.Run("R-GENERIC-011 a generic file into a repository of a format with package names answers 422 not_a_package", func(t *testing.T) {
		c := c.at(t)
		status, out := c.copy(t, "ci", "copy", "gen-staging", "tools/widget/2.3/a.bin", "probe-local", "tools/widget/2.3/a.bin", nil)
		if status != http.StatusUnprocessableEntity || out["code"] != "not_a_package" {
			t.Fatalf("generic into probe: %d %v", status, out)
		}
	})

	t.Run("R-STOR-019 a move removes the sources and records artifact.moved, no artifact.deleted", func(t *testing.T) {
		c := c.at(t)
		r := r.at(t)
		deleted := len(r.rec.ofType(audit.EventArtifactDeleted))
		status, out := c.copy(t, "mover", "move", "gen-staging", "move/1", "gen-release", "moved/1", nil)
		if status != 200 || out["files"] != 1.0 || len(codes(out)) != 0 {
			t.Fatalf("move: %d %v", status, out)
		}
		if got := r.get("ci", "/files/it/gen-staging/move/1/x.bin"); got.status != 404 {
			t.Errorf("the source is still there: %d", got.status)
		}
		if got := r.get("ci", "/files/it/gen-release/moved/1/x.bin"); got.status != 200 || got.text() != "ex" {
			t.Errorf("the target: %d %q", got.status, got.body)
		}
		if n := len(r.rec.ofType(audit.EventArtifactMoved)); n != 1 {
			t.Errorf("artifact.moved events: %d", n)
		}
		if n := len(r.rec.ofType(audit.EventArtifactDeleted)); n != deleted {
			t.Errorf("a move recorded artifact.deleted: %d more", n-deleted)
		}
	})

	t.Run("R-STOR-022 a move journals its source's removal, and a restore's replay withholds the source and leaves the target", func(t *testing.T) {
		r := r.at(t)
		c := c.at(t)
		// A move between repositories, and a rename inside one over a file it replaces: each artifact.moved carries the source's removal,
		// the rename's the overwrite's too (Q-STOR-801, Q-STOR-800).
		for path, content := range map[string]string{"rename/r.bin": "ar", "renamed/r.bin": "old"} {
			if res := r.put("ci", "/files/it/gen-staging/"+path, content); res.status != 201 {
				t.Fatalf("upload %s: %d %s", path, res.status, res.body)
			}
		}
		status, out := c.copy(t, "mover", "move", "gen-staging", "rename/r.bin", "gen-staging", "renamed/r.bin", map[string]any{"overwrite": true})
		if status != 200 || out["files"] != 1.0 || len(codes(out)) != 0 {
			t.Fatalf("rename: %d %v", status, out)
		}
		staging := c.e.text("SELECT id::text FROM repositories WHERE key = 'gen-staging'")
		for _, m := range []struct{ source, target, content string }{
			{"move/1/x.bin", "/files/it/gen-release/moved/1/x.bin", "ex"},
			{"rename/r.bin", "/files/it/gen-staging/renamed/r.bin", "ar"},
		} {
			var entry string
			for _, ev := range r.rec.ofType(audit.EventArtifactMoved) {
				if ev.Path == m.source {
					entry = string(ev.Journal)
				}
			}
			if !strings.Contains(entry, `"removed":{"repository":`+staging+`,`) || !strings.Contains(entry, `"path":"`+m.source+`"`) {
				t.Fatalf("the artifact.moved of %s carries %s, want the source's removal", m.source, entry)
			}
			if rename := m.source == "rename/r.bin"; rename != strings.Contains(entry, `"replaced":{"repository":`+staging+`,`) {
				t.Errorf("the artifact.moved of %s carries %s: the overwrite's part only on the rename", m.source, entry)
			}
			// The source as a restore holds it: an upload of the same bytes stands for its row.
			if res := r.put("ci", "/files/it/gen-staging/"+m.source, m.content); res.status != 201 {
				t.Fatalf("the source as a restore holds it: %d %s", res.status, res.body)
			}
			// A database that holds the move's own audit event was restored to after the move: what is live at its source was stored since,
			// and the replay leaves it (Q-ARCH-1524).
			id, at := uuid.NewString(), time.Now().UTC()
			c.e.exec(`INSERT INTO audit_event (id, occurred_at, action, category, outcome, actor_type) VALUES ($1, $2, 'artifact.moved', 'content', 'success', 'user')`, id, at)
			if res := r.replayAs(t, id, at, audit.EventArtifactMoved, entry); res.Outcome != journal.AlreadyInEffect {
				t.Errorf("the replay of the move of %s onto a database that holds it: %q %s, want already in effect", m.source, res.Outcome, res.Detail)
			}
			if got := r.get("ci", "/files/it/gen-staging/"+m.source); got.status != 200 {
				t.Errorf("the source %s stored after the move the database holds: %d, want served", m.source, got.status)
			}
			res := r.replay(t, audit.EventArtifactMoved, entry)
			if res.Outcome != journal.Applied {
				t.Fatalf("the replay of the move of %s: %q %s", m.source, res.Outcome, res.Detail)
			}
			// The rename's replaced bytes lie in the trash can already, as they do after a restore from after the overwrite.
			if m.source == "rename/r.bin" && (len(res.Also) != 1 || res.Also[0].Outcome != journal.AlreadyInEffect) {
				t.Errorf("the replay of the rename's overwrite: %+v, want already in effect", res.Also)
			}
			if got := r.get("ci", "/files/it/gen-staging/"+m.source); got.status != 404 {
				t.Errorf("the source %s after the replay: %d, want withheld", m.source, got.status)
			}
			if got := r.get("ci", m.target); got.status != 200 || got.text() != m.content {
				t.Errorf("the target %s after the replay: %d %q", m.target, got.status, got.body)
			}
		}
	})

	t.Run("R-STOR-019 a move asks the source's format about the removal of its sources and changes nothing when it refuses", func(t *testing.T) {
		c := c.at(t)
		r := r.at(t)
		status, out := c.copy(t, "mover", "move", "gen-staging", "owned/1", "gen-release", "owned/1", nil)
		if status != http.StatusForbidden || out["code"] != errs.CodePackageOwnedByOtherOwner {
			t.Fatalf("move of an owned package: %d %v", status, out)
		}
		if got := r.get("ci", "/files/it/gen-staging/owned/1/o.bin"); got.status != 200 {
			t.Errorf("the source is gone: %d", got.status)
		}
		if got := r.get("ci", "/files/it/gen-release/owned/1/o.bin"); got.status != 404 {
			t.Errorf("the target was written: %d", got.status)
		}
	})

	t.Run("R-STOR-019 a file with malware is neither copied nor moved, and the file beside it is", func(t *testing.T) {
		c := c.at(t)
		r := r.at(t)
		c.e.exec(`INSERT INTO malware_scan (sha256, state, signature, db_version, db_built_at, holder_repo_id, size, due, scanned_at, first_found_at)
			SELECT blob_sha256, 'infected', 'Win.Test.EICAR_HDB-1', 'main-1', now(), repo_id, size, false, now(), now() FROM items WHERE path = 'held/1/bad.bin'
			ON CONFLICT (sha256) DO UPDATE SET state = 'infected', signature = EXCLUDED.signature, due = false, scanned_at = now(), first_found_at = now()`)
		for _, op := range []string{"copy", "move"} {
			status, out := c.copy(t, "mover", op, "gen-staging", "held/1", "gen-release", "held/"+op, nil)
			if cs := codes(out); status != 200 || out["files"] != 1.0 || len(cs) != 1 || cs[0] != errs.CodeMalwareFound {
				t.Fatalf("%s: %d %v", op, status, out)
			}
			if bad, good := r.get("ci", "/files/it/gen-release/held/"+op+"/bad.bin"), r.get("ci", "/files/it/gen-release/held/"+op+"/good.bin"); bad.status != 404 || good.status != 200 {
				t.Errorf("%s: the target answers %d for the infected file and %d for the other", op, bad.status, good.status)
			}
		}
		if got := r.get("ci", "/files/it/gen-staging/held/1/bad.bin"); got.status != http.StatusForbidden {
			t.Errorf("the infected file left the source: %d", got.status)
		}
	})

	t.Run("R-STOR-019 a file replaced after its plan was decided is source_gone, never copied unasked", func(t *testing.T) {
		r := r.at(t)
		ref := func(key string) items.RepoRef {
			repo, err := r.reader.ByName(t.Context(), qr(key))
			if err != nil {
				t.Fatal(err)
			}
			return items.RepoOf(repo)
		}
		from, to := ref("gen-staging"), ref("gen-release")
		plan, err := r.items.PlanCopy(t.Context(), items.PlanSpec{Repo: from, Path: "swap/1", TargetPath: "swap/1", Target: to})
		if err != nil || len(plan.Units) != 1 {
			t.Fatalf("plan: %+v, %v", plan, err)
		}
		if res := r.put("mover", "/files/it/gen-staging/swap/1/s.bin", "replaced"); res.status != 200 && res.status != 201 && res.status != 204 {
			t.Fatalf("replace: %d %s", res.status, res.body)
		}
		for _, move := range []bool{false, true} {
			res, err := r.items.Copy(t.Context(), items.CopySpec{From: from, To: to, Units: plan.Units, Move: move})
			if err != nil || res.Files != 0 || len(res.Messages) != 1 || res.Messages[0].Code != items.CopySourceGone {
				t.Errorf("move %v: %+v, %v", move, res, err)
			}
		}
		if got := r.get("ci", "/files/it/gen-release/swap/1/s.bin"); got.status != 404 {
			t.Errorf("the target holds the file: %d", got.status)
		}
	})

	t.Run("R-STOR-019 a path that holds nothing is a 404", func(t *testing.T) {
		c := c.at(t)
		if status, out := c.copy(t, "ci", "copy", "gen-staging", "none/here", "gen-release", "none/here", nil); status != 404 || out["code"] != errs.CodeNotFound {
			t.Errorf("%d %v", status, out)
		}
	})

	t.Run("R-STOR-019 R-API-027 a tree above storage.delete.max_sync_items is copied by the job items-copy", func(t *testing.T) {
		c := c.at(t)
		r := r.at(t)
		status, out := c.copy(t, "ci", "copy", "gen-staging", "job", "gen-release", "job", nil)
		job, _ := out["job"].(map[string]any)
		if status != http.StatusAccepted || job["kind"] != "items-copy" {
			t.Fatalf("a large copy: %d %v", status, out)
		}
		waitFor(t, "the copy job", 20*time.Second, func() bool {
			return r.get("ci", "/files/it/gen-release/job/3.bin").status == 200
		})
		for _, p := range []string{"job/1.bin", "job/2.bin"} {
			if got := r.get("ci", "/files/it/gen-release/"+p); got.status != 200 {
				t.Errorf("%s after the job: %d", p, got.status)
			}
		}
	})
}

// replay applies one journal entry with the handler its package registered, in one transaction, through the replica's item store, as a
// restore's replay does through the restore's (R-HA-054): the restore's item store binds no port of this area's probe format.
func (r *replica) replay(t *testing.T, event, entry string) journal.Result {
	t.Helper()
	return r.replayAs(t, uuid.NewString(), time.Now().UTC(), event, entry)
}

// replayAs is replay with the object's id and time given: those of an audit event the database holds or not.
func (r *replica) replayAs(t *testing.T, id string, at time.Time, event, entry string) journal.Result {
	t.Helper()
	h, ok := journal.HandlerFor(event)
	if !ok {
		t.Fatalf("no replay handler for %s", event)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	o := journal.Object{V: journal.Version, ID: id, At: at, Event: event, Entry: json.RawMessage(entry)}
	var res journal.Result
	if err := r.db.InTx(ctx, func(tx meta.Tx) error {
		var err error
		res, err = h.Apply(ctx, tx, journal.Env{Now: time.Now(), Content: r.items}, o)
		return err
	}); err != nil {
		t.Fatalf("replay %s: %v", event, err)
	}
	return res
}
