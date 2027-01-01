//go:build integration

package cleanup

import (
	"context"
	"crypto/md5"  //nolint:gosec // the blob row's md5 column
	"crypto/sha1" //nolint:gosec // the blob row's sha1 column
	"crypto/sha256"
	"crypto/sha512"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/retention"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// notedRemovals is a remover that keeps the paths it was handed and removes nothing; during runs in the transaction of each removal.
type notedRemovals struct {
	paths  []string
	during func()
}

func (n *notedRemovals) RemoveIn(_ context.Context, _ meta.Tx, spec items.RemoveSpec) error {
	n.paths = append(n.paths, spec.Paths...)
	if n.during != nil {
		n.during()
	}
	return nil
}

// snapshotOf answers one repository as a replica read it at some time.
type snapshotOf struct{ repo repository.Repository }

func (s snapshotOf) ByID(context.Context, int64) (repository.Repository, error) { return s.repo, nil }

type noAudit struct{}

func (noAudit) RecordTx(context.Context, meta.Tx, audit.Event) error { return nil }
func (noAudit) Record(context.Context, audit.Event)                  {}

// TestR_CUR_016_TheRemovalGoesByWhatIsStored: remote-examination-cleanup chooses a version by the replica's snapshot, and its removing
// transaction goes by the days, the mode and the revision of the rules the repository has stored, by the version's examination row, by a
// repository that is not being deleted, and by the deletion pause (R-HA-025). Integration, about 1 s beside the installation, three files of one byte written into the database.
func TestR_CUR_016_TheRemovalGoesByWhatIsStored(t *testing.T) {
	e := newEnv(t)
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "cleanup", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	// A remote of the service's making, whose stored document a later save finds whole; its upstream is never asked.
	e.st.CreateRepository(e.r, e.tokA, map[string]any{
		"key": "npm-exam", "class": "remote", "format": "npm",
		"remote": map[string]any{"url": "https://registry.example/", "delivery": map[string]any{"mode": "onlyAllowed", "examinedRetentionDays": 1}},
	})
	var snapshot snapshotOf
	testenv.WaitFor(t, "the repository on the replica", 10*time.Second, func() bool {
		snapshot.repo, err = e.r.App.Repositories().ByName(context.Background(), qname.Repo{Project: testenv.DefaultProject, Key: "npm-exam"})
		return err == nil
	})
	// Three stored versions of the package widget: their package rows name their files too, as a fill of npm writes them.
	body := []byte("w")
	s1, s2, s5, s512 := sha1.Sum(body), sha256.Sum256(body), md5.Sum(body), sha512.Sum512(body) //nolint:gosec // blob columns
	e.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size) VALUES ($1, $2, $3, $4, 1)`, s2[:], s1[:], s5[:], s512[:])
	e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) SELECT id, 'widget', 'widget' FROM repositories WHERE key = 'npm-exam'`)
	e.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease)
		SELECT id, n || '.0.0', n || '.0.0', '\x01'::bytea, false FROM packages, generate_series(1, 3) n WHERE name = 'widget'`)
	e.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, version_id)
		SELECT p.repo_id, 'widget/' || v.version, 'widget', 'file', $1, 1, v.id FROM packages p JOIN package_versions v ON v.package_id = p.id
		 WHERE p.name = 'widget'`, s2[:])
	save := func(t *testing.T, delivery map[string]any) {
		t.Helper()
		e := e.at(t)
		if a := e.st.Do(e.r, "PATCH", "/api/v1/projects/it/repositories/npm-exam", e.tokA, map[string]any{"remote": map[string]any{"delivery": delivery}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != 200 {
			t.Fatalf("a save of %v: %d %s", delivery, a.Status, a.Body)
		}
	}
	// run examines the versions of the package widget anew, the first one the longest ago, runs the clean-up with the snapshot, and answers
	// the files handed to the remover and the versions whose row is left; last is the run's result as its job records it.
	last := ""
	run := func(t *testing.T, during func(), versions ...string) (paths, left []string) {
		t.Helper()
		e := e.at(t)
		e.st.Exec(`DELETE FROM remote_examinations`)
		for i, v := range versions {
			e.st.Exec(`INSERT INTO remote_examinations (repo_id, name, version, files, fetched_at)
				SELECT id, 'widget', $1, $2, now() - make_interval(days => $3) FROM repositories WHERE key = 'npm-exam'`,
				v, []string{"widget/" + v}, 20-i)
		}
		noted := &notedRemovals{during: during}
		s, err := retention.New(retention.Options{
			Runner: db, Recorder: noAudit{}, Remover: noted, Repos: snapshot,
			Classify: func(_ repository.Repository, path string) (string, string, bool) {
				name, version, _ := strings.Cut(path, "/")
				return name, version, false
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		res, err := s.Cleanup(context.Background(), 24*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(res)
		if err != nil {
			t.Fatal(err)
		}
		last = string(raw)
		if res.Discarded != len(noted.paths) || res.Files != len(noted.paths) {
			t.Errorf("the run counts %+v, and %d files were handed to the remover", res, len(noted.paths))
		}
		for _, v := range versions {
			if e.st.Number(`SELECT count(*) FROM remote_examinations WHERE name = 'widget' AND version = $1`, v) == 1 {
				left = append(left, v)
			}
		}
		return noted.paths, left
	}
	want := func(t *testing.T, paths, left, wantPaths, wantLeft []string) {
		t.Helper()
		if !slices.Equal(paths, wantPaths) || !slices.Equal(left, wantLeft) {
			t.Errorf("removed %v and left the rows of %v, want %v and %v", paths, left, wantPaths, wantLeft)
		}
	}

	t.Run("a version is kept by the longer time that is stored", func(t *testing.T) {
		save(t, map[string]any{"examinedRetentionDays": 365})
		paths, left := run(t, nil, "1.0.0")
		want(t, paths, left, nil, []string{"1.0.0"})
		save(t, map[string]any{"examinedRetentionDays": 1})
	})
	t.Run("a version is kept by another mode that is stored", func(t *testing.T) {
		save(t, map[string]any{"mode": "allExceptBlocked"})
		paths, left := run(t, nil, "1.0.0")
		want(t, paths, left, nil, []string{"1.0.0"})
		save(t, map[string]any{"mode": "onlyAllowed"})
	})
	t.Run("a version whose row went with an allow during the run is kept", func(t *testing.T) {
		e := e.at(t)
		paths, left := run(t, func() { e.st.Exec(`DELETE FROM remote_examinations WHERE version = '2.0.0'`) }, "1.0.0", "2.0.0", "3.0.0")
		want(t, paths, left, []string{"widget/1.0.0", "widget/3.0.0"}, nil)
	})
	t.Run("a version is left to the next run where the repository's rules changed since the snapshot", func(t *testing.T) {
		e := e.at(t)
		// What every write of a rule does to the repository's row (DeliveryRulesRaiseRevision): the version's examination row is left here.
		e.st.Exec(`UPDATE repositories SET delivery_rules_revision = delivery_rules_revision + 1 WHERE key = 'npm-exam'`)
		paths, left := run(t, nil, "1.0.0")
		want(t, paths, left, nil, []string{"1.0.0"})
		e.st.Exec(`UPDATE repositories SET delivery_rules_revision = delivery_rules_revision - 1 WHERE key = 'npm-exam'`)
		paths, left = run(t, nil, "1.0.0")
		want(t, paths, left, []string{"widget/1.0.0"}, nil)
	})
	t.Run("R-HA-025 while deletions are paused nothing is removed, and the run says so", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`INSERT INTO system_state (key, value) VALUES ('deletions_paused_at', to_jsonb(now()::text))
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
		paths, left := run(t, nil, "1.0.0", "2.0.0")
		want(t, paths, left, nil, []string{"1.0.0", "2.0.0"})
		if !strings.Contains(last, `"paused":true`) {
			t.Errorf("the result of a run while deletions are paused: %s", last)
		}
		e.st.Exec(`DELETE FROM system_state WHERE key = 'deletions_paused_at'`)
		paths, left = run(t, nil, "1.0.0")
		want(t, paths, left, []string{"widget/1.0.0"}, nil)
		if strings.Contains(last, "paused") {
			t.Errorf("the result of a run after the pause: %s", last)
		}
	})
	t.Run("a repository marked for deletion is left to its deletion", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`UPDATE repositories SET lifecycle = 'deleting' WHERE key = 'npm-exam'`)
		paths, left := run(t, nil, "1.0.0")
		want(t, paths, left, nil, []string{"1.0.0"})
	})
}
