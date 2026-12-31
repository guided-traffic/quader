//go:build integration

package huggingfaceremote

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// probeRow is the state of the background download a client's HEAD of a model's file started (R-REPO-065): its attempts and its state.
func (e *tenv) probeRow(repo, model, commit string) (attempts int64, state string) {
	e.t.Helper()
	q := `FROM remote_download d JOIN repositories r ON r.id = d.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND d.origin = 'probe' AND d.name = $3 AND d.version = $4`
	attempts = e.st.Number(`SELECT coalesce(max(d.attempts), 0) `+q, project, repo, model, commit)
	state = e.st.Text(`SELECT coalesce(max(d.state), '') `+q, project, repo, model, commit)
	return attempts, state
}

// rowNamesItsCommit wants the queue's row of a model's commit named by the branch main and its date beside its hash, from the documents the
// remote stored and the commit's version (R-CUR-012, R-UI-283).
func (e *tenv) rowNamesItsCommit(r *testenv.Replica, repo, model, commit string) {
	e.t.Helper()
	a := e.st.Do(r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+repo+"/downloads", e.admin, nil)
	items, _ := a.JSON(e.t)["items"].([]any)
	if a.Status != http.StatusOK || len(items) != 1 {
		e.t.Fatalf("the queue: %d %s", a.Status, a.Body)
	}
	row := obj(items[0])
	refs, _ := row["refs"].([]any)
	if row["name"] != model || row["version"] != commit || len(refs) != 1 || obj(refs[0])["name"] != "main" || obj(refs[0])["kind"] != "branch" {
		e.t.Errorf("the row of %s@%s is not named by main: %s", model, commit, a.Body)
	}
	if at, _ := row["committedAt"].(string); at == "" {
		e.t.Errorf("the row has no date of its commit: %s", a.Body)
	}
}

// holdsFile reports whether a repository stores a file of a model's commit.
func (e *tenv) holdsFile(repo, model, commit, p string) bool {
	e.t.Helper()
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = $2 AND i.kind = 'file' AND i.trashed_at IS NULL AND i.path = $3`,
		project, repo, "models/"+model+"/"+commit+"/"+p) == 1
}

// fetch is a client's download of a file: the HEAD that starts the background download of the commit, then the GET.
func (e *tenv) fetch(t *testing.T, r *testenv.Replica, repo, model, p string) testenv.Answer {
	t.Helper()
	if a := e.do(r, http.MethodHead, repo, model+"/resolve/main/"+p); a.Status != http.StatusOK {
		t.Fatalf("HEAD %s/%s: %d %s", model, p, a.Status, a.Body)
	}
	return e.get(r, repo, model+"/resolve/main/"+p)
}

// TestR_HF_018_AModelCardIsHeldWithItsCommit downloads a file of three models through remotes whose downloadOnProbe is on: the card of
// a commit whose listing has one is stored with the commit by the background download the client's HEAD starts, the version's README
// is its body without the front matter and the version's facts are the front matter's license, base model and task (R-HF-019); a
// commit whose listing has no README.md has no card; a card whose bytes do not match the listing is not stored, the client's download
// is served as before and the background download ends done with the client's file (Q-HF-60). Integration, shard c; three files and two
// cards of a few hundred bytes.
func TestR_HF_018_AModelCardIsHeldWithItsCommit(t *testing.T) {
	e := newEnv(t, map[string]any{"downloadOnProbe": true})
	r := e.start()

	t.Run("stored", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		c := e.commit(hfstub.ModelGGUF, "main")
		if a := e.fetch(t, r, repo, hfstub.ModelGGUF, hfstub.GGUFFile); a.Status != http.StatusOK {
			t.Fatalf("GET: %d %s", a.Status, a.Body)
		}
		testenv.WaitFor(t, "the card stored with the commit", 60*time.Second, func() bool {
			return e.holdsFile(repo, hfstub.ModelGGUF, c.SHA, "README.md")
		})
		id := view.ID("huggingface", hfstub.ModelGGUF)
		d := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+c.SHA, e.admin, nil)
		detail := d.JSON(t)
		md := obj(detail["metadata"])
		if d.Status != http.StatusOK || detail["hasReadme"] != true || !slices.Equal(strs(detail["licenses"]), []string{"apache-2.0"}) ||
			!slices.Equal(strs(md["baseModels"]), []string{hfstub.ModelTiny}) || md["task"] != "text-generation" {
			t.Fatalf("details: %d %s", d.Status, d.Body)
		}
		rd := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+c.SHA+"/readme", e.admin, nil)
		html, _ := rd.JSON(t)["html"].(string)
		if rd.Status != http.StatusOK || !strings.Contains(html, hfstub.ModelGGUF+"</h1>") || !strings.Contains(html, "generation 1") {
			t.Fatalf("readme: %d %s", rd.Status, rd.Body)
		}
		for _, fm := range []string{"pipeline_tag", "model-index", "quader-test-upstream", "---"} {
			if strings.Contains(html, fm) {
				t.Errorf("the README holds the front matter's %q: %s", fm, html)
			}
		}
		// A relative image is the stored file of the same commit, through the content route; one the commit has not stored is its
		// alternative text, with no address the browser would ask.
		stored := fmt.Sprintf(`<img src="/api/v1/projects/%s/repositories/%s/content/models/%s/%s/README.md" alt="The card"`,
			project, repo, hfstub.ModelGGUF, c.SHA)
		if !strings.Contains(html, stored) || !strings.Contains(html, "The loss curve") || strings.Contains(html, "plots/") {
			t.Errorf("the card's images: %s", html)
		}
	})

	t.Run("none", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		c := e.commit(hfstub.ModelTiny, "main")
		if a := e.fetch(t, r, repo, hfstub.ModelTiny, "config.json"); a.Status != http.StatusOK {
			t.Fatalf("GET: %d %s", a.Status, a.Body)
		}
		testenv.WaitFor(t, "the background download done", 60*time.Second, func() bool {
			_, state := e.probeRow(repo, hfstub.ModelTiny, c.SHA)
			return state == "done"
		})
		if n := e.stub.Counts().Sum(func(x stubkit.Entry) bool {
			return strings.HasPrefix(x.Path, "/"+hfstub.ModelTiny+"/") && strings.HasSuffix(x.Path, "/README.md")
		}); n != 0 {
			t.Errorf("the upstream was asked %d times for a card its listing does not have", n)
		}
		e.rowNamesItsCommit(r, repo, hfstub.ModelTiny, c.SHA)
		id := view.ID("huggingface", hfstub.ModelTiny)
		if d := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+c.SHA, e.admin, nil); d.Status != http.StatusOK ||
			d.JSON(t)["hasReadme"] != false {
			t.Errorf("details: %d %s", d.Status, d.Body)
		}
		if rd := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+id+"/versions/"+c.SHA+"/readme", e.admin, nil); rd.Status != http.StatusNotFound {
			t.Errorf("readme: %d %s", rd.Status, rd.Body)
		}
	})

	t.Run("failing", func(t *testing.T) {
		e := e.at(t)
		repo := e.fresh()
		c := e.commit(hfstub.ModelPaged, "main")
		e.stub.SetMode(hfstub.Mode{Corrupt: []string{hfstub.ModelPaged + "/README.md"}})
		defer e.stub.SetMode(hfstub.Mode{})
		a := e.fetch(t, r, repo, hfstub.ModelPaged, "zero.txt")
		if want := file(c, "zero.txt"); a.Status != http.StatusOK || !bytes.Equal(a.Body, want.Body) {
			t.Fatalf("GET: %d %q, want 200 %q", a.Status, a.Body, want.Body)
		}
		testenv.WaitFor(t, "the background download's first attempt ended", 60*time.Second, func() bool {
			attempts, state := e.probeRow(repo, hfstub.ModelPaged, c.SHA)
			return attempts >= 1 && (state == "done" || state == "waiting" || state == "failed")
		})
		if attempts, state := e.probeRow(repo, hfstub.ModelPaged, c.SHA); attempts != 1 || state != "done" {
			t.Errorf("the background download is %s after %d attempts, want done after one: the card is optional (Q-HF-60)", state, attempts)
		}
		if n := e.stub.Counts().Sum(func(x stubkit.Entry) bool {
			return x.Method == http.MethodGet && strings.HasPrefix(x.Path, "/"+hfstub.ModelPaged+"/") && strings.HasSuffix(x.Path, "/README.md")
		}); n == 0 {
			t.Error("the background download did not ask for the card")
		}
		if e.holdsFile(repo, hfstub.ModelPaged, c.SHA, "README.md") {
			t.Error("a card whose bytes do not match the listing is stored")
		}
		if !e.holdsFile(repo, hfstub.ModelPaged, c.SHA, "zero.txt") {
			t.Error("the client's file is not stored")
		}
	})
}

// obj is a JSON object of an answer, nil for another value.
func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// strs is a JSON array of strings of an answer.
func strs(v any) []string {
	l, _ := v.([]any)
	out := make([]string, 0, len(l))
	for _, s := range l {
		if str, ok := s.(string); ok {
			out = append(out, str)
		}
	}
	return out
}
