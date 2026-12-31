//go:build integration

package deblocal

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// save changes the repository's settings.
func (e *env) save(patch map[string]any) testenv.Answer {
	e.t.Helper()
	return e.st.Do(e.r, "PATCH", "/api/v1/projects/"+project+"/repositories/"+repo, e.tokAdmin, patch,
		"Content-Type", "application/merge-patch+json", "If-Match", "*")
}

// TestR_DEB_009_ASaveDoesNotWaitForOpenUploads: a save of a local Debian repository is stored while an upload is open in it, and the upload
// is held to the saved settings at its commit: a suite it creates never has more architectures than it may, whichever of the two commits
// first (R-REPO-011). Two seconds of uploads, deletions and saves end without a transaction that runs again for a deadlock. One
// installation, packages of a few hundred bytes, about 4 s.
func TestR_DEB_009_ASaveDoesNotWaitForOpenUploads(t *testing.T) {
	e := newEnvWith(t, `{"local":{"packageOwnership":"off"}}`)
	arch := func(name, a string) []byte {
		return build(t, name, "1.0-1", func(s *debgen.Spec) { s.Architecture = a })
	}

	// An upload held at deb_coordinates is in its body, after its first check of the settings; one held at deb_index_sums is in the step
	// before its commit, after it took the lock of the settings.
	t.Run("a description is stored beside an open upload", func(t *testing.T) {
		e := e.at(t)
		end := e.st.HeldAt("deb_coordinates", func() testenv.Answer {
			return e.upload(e.tokA, "tool_1.0-1_amd64.deb", arch("tool", "amd64"), []string{"stable"})
		})
		if a := e.save(map[string]any{"description": "saved"}); a.Status != 200 {
			t.Errorf("the save beside an open upload = %d %s", a.Status, a.Body)
		}
		if a := end(); a.Status != 201 {
			t.Errorf("the upload = %d %s", a.Status, a.Body)
		}
	})

	names := []string{"amd64"}
	for i := len(names); i < 33; i++ {
		names = append(names, fmt.Sprintf("arch%d", i))
	}
	list := func(archs []string) map[string]any {
		return map[string]any{"deb": map[string]any{"architectures": archs}}
	}
	refused := func(t *testing.T, what string, a testenv.Answer, pointer string) {
		t.Helper()
		if a.Status != 422 || codeOf(t, a.Body) != "validation_failed" || !strings.Contains(string(a.Body), "at most 32 architectures") ||
			!strings.Contains(string(a.Body), `"`+pointer+`"`) {
			t.Errorf("%s = %d %s", what, a.Status, a.Body)
		}
	}
	configured := func(t *testing.T, want []string) {
		t.Helper()
		if n := e.st.Number(`SELECT count(*) FROM repositories WHERE key = $1 AND config #> '{deb,architectures}' = to_jsonb($2::text[])`, repo, want); n != 1 {
			t.Errorf("the repository does not list its %d architectures", len(want))
		}
	}

	// The suite testing is new with each upload, the list has room for one architecture more: the upload takes it, or the save.
	t.Run("the save commits first, so the upload is refused", func(t *testing.T) {
		e := e.at(t)
		if a := e.save(list(names[:31])); a.Status != 200 {
			t.Fatalf("31 architectures = %d %s", a.Status, a.Body)
		}
		end := e.st.HeldAt("deb_coordinates", func() testenv.Answer {
			return e.upload(e.tokA, "late_1.0-1_archnew.deb", arch("late", "archnew"), []string{"testing"})
		})
		if a := e.save(list(names[:32])); a.Status != 200 {
			t.Errorf("the save beside an open upload = %d %s", a.Status, a.Body)
		}
		refused(t, "the upload after the save", end(), "/coordinates")
		if n := e.st.Number(`SELECT (SELECT count(*) FROM items WHERE path LIKE '%archnew.deb') + (SELECT count(*) FROM deb_suites WHERE suite = 'testing')`); n != 0 {
			t.Errorf("the refused upload left %d rows", n)
		}
	})
	t.Run("the upload commits first, so the save is refused", func(t *testing.T) {
		e := e.at(t)
		if a := e.save(list(names[:31])); a.Status != 200 {
			t.Fatalf("31 architectures = %d %s", a.Status, a.Body)
		}
		end := e.st.HeldAt("deb_index_sums", func() testenv.Answer {
			return e.upload(e.tokA, "late_1.0-1_archnew.deb", arch("late", "archnew"), []string{"testing"})
		})
		saved, waiting := make(chan testenv.Answer, 1), testenv.SettingsSaves(e.st, testenv.DefaultProject, repo)
		go func() { saved <- e.save(list(names[:32])) }()
		e.wait("the save at the lock of the settings", func() bool {
			n, err := waiting()
			return err == nil && n > 0 || len(saved) > 0
		})
		if a := end(); a.Status != 201 {
			t.Errorf("the upload = %d %s", a.Status, a.Body)
		}
		refused(t, "the save after the upload", <-saved, "/deb/architectures")
		configured(t, names[:31])
	})

	t.Run("uploads, deletions and saves of two seconds end in no deadlock", func(t *testing.T) {
		e := e.at(t)
		const workers = 3
		for w := range workers { // a first publish may run again beside a save, so every package has a version before
			name := fmt.Sprintf("race%d", w)
			e.mustUpload(e.tokA, name+"_1.0-1_amd64.deb", arch(name, "amd64"), 201, []string{"stable", "testing"})
		}
		before, stop := e.reruns(), time.Now().Add(2*time.Second)
		var wg sync.WaitGroup
		for w := range workers {
			wg.Go(func() {
				name := fmt.Sprintf("race%d", w)
				suites := []string{"stable", "testing"}
				if w%2 == 1 {
					slices.Reverse(suites)
				}
				for i := 2; time.Now().Before(stop); i++ {
					file := fmt.Sprintf("%s_1.0-%d_amd64.deb", name, i)
					body := build(t, name, fmt.Sprintf("1.0-%d", i), nil)
					if a := e.upload(e.tokA, file, body, suites); a.Status != 201 {
						t.Errorf("the upload of %s = %d %s", file, a.Status, a.Body)
						return
					}
					if a := e.st.Do(e.r, "DELETE", e.base()+"pool/r/"+name+"/"+file, e.tokA, nil); a.Status != 204 {
						t.Errorf("the deletion of %s = %d %s", file, a.Status, a.Body)
						return
					}
				}
			})
		}
		for _, patch := range []func(n int) map[string]any{
			func(n int) map[string]any { return list(names[:30+n%2]) },
			func(n int) map[string]any { return map[string]any{"description": fmt.Sprint("save ", n)} },
		} {
			wg.Go(func() {
				for n := 0; time.Now().Before(stop); n++ {
					if a := e.save(patch(n)); a.Status != 200 {
						t.Errorf("save %d = %d %s", n, a.Status, a.Body)
						return
					}
				}
			})
		}
		wg.Wait()
		if n := e.reruns() - before; n > 0 {
			t.Errorf("%v transactions ran again for a deadlock", n)
		}
	})
}

// reruns is how many transactions of the replica ran again after a deadlock or a concurrent change.
func (e *env) reruns() float64 {
	e.t.Helper()
	return max(testenv.MetricValue(e.r.Metrics(e.t), `quader_db_retries_total{kind="serialization"}`), 0)
}

// TestR_DEB_009_TheBoundOfSuitesIsCountedAtTheCommit: of two uploads that each create a suite in a repository with room for one, the one
// that commits second is refused and stores nothing, and the repository has 64 suites; an upload into the suites it has is stored. One
// installation, 63 suites as rows, four packages of a few hundred bytes, about 1 s.
func TestR_DEB_009_TheBoundOfSuitesIsCountedAtTheCommit(t *testing.T) {
	e := newEnvWith(t, `{"local":{"packageOwnership":"off"}}`)
	for _, name := range []string{"tool0", "tool1"} { // a first publish may run again beside another
		e.mustUpload(e.tokA, name+"_1.0-1_amd64.deb", build(t, name, "1.0-1", nil), 201, []string{"stable"})
	}
	e.st.Exec(`INSERT INTO deb_suites (repo_id, suite) SELECT r.id, 's' || n FROM repositories r, generate_series(1, 62) n WHERE r.key = $1`, repo)

	// Both wait in the step before their commit: each has created its suite and counted 64 of them in its body.
	free := testenv.HoldLocks(t, e.st.Database(), "LOCK TABLE quader.deb_index_sums IN SHARE MODE")
	answers := make(chan testenv.Answer, 2)
	for i := range 2 {
		name := fmt.Sprintf("tool%d", i)
		body := build(t, name, "2.0-1", nil)
		go func() { answers <- e.upload(e.tokA, name+"_2.0-1_amd64.deb", body, []string{fmt.Sprintf("late%d", i)}) }()
	}
	testenv.WaitFor(t, "both uploads in their commit step", 20*time.Second, func() bool {
		return len(answers) > 0 || e.st.Number(`SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE d.datname = current_database() AND NOT l.granted
			  AND (l.relation = 'quader.deb_index_sums'::regclass OR l.locktype = 'advisory' AND l.classid = 6)`) == 2
	})
	free()
	one, two := <-answers, <-answers
	if one.Status != 201 {
		one, two = two, one
	}
	if one.Status != 201 {
		t.Errorf("no upload is stored: %d %s", one.Status, one.Body)
	}
	if two.Status != 422 || !strings.Contains(string(two.Body), "at most 64 suites") || !strings.Contains(string(two.Body), `"/coordinates"`) {
		t.Errorf("the second new suite = %d %s", two.Status, two.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_suites`); n != 64 {
		t.Errorf("the repository has %d suites", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM items WHERE path LIKE '%_2.0-1_amd64.deb'`); n != 1 {
		t.Errorf("%d of the two files are stored", n)
	}
	e.mustUpload(e.tokA, "tool0_3.0-1_amd64.deb", build(t, "tool0", "3.0-1", nil), 201, []string{"stable", "s1"})
}
