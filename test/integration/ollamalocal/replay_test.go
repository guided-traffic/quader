//go:build integration

package ollamalocal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamaclient"
)

// second is the repository of the restore test that a model moves to and back from.
const second = "ollama-second"

// history is one model name of the restore test: the steps before and after the restore point, and what a client sees at the end. p<X>:<tag>
// pushes X by tag: the models A and B, or the list L with both as its blobs, as `ollama push` stores one (R-OLL-013); d<tag> deletes a
// tag, x<X> a manifest; R restores what was deleted last from the trash can, U purges it; M and N move tag 1 to the other repository and
// back.
type history struct{ name, before, after, want string }

// restoreEnv is the restore test's installation of its own: two local repositories, the administrator's token and the replica asked.
type restoreEnv struct {
	t     *testing.T
	st    *testenv.Stack
	r     *testenv.Replica
	admin string
}

// TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid: `quader admin post-restore` replays the journal into the database of a restore
// point, and a client sees there what it sees at the source: the tags the package's page lists, each manifest by tag and by digest, and
// every blob a served manifest names; what only a model names that is not served answers 404. A tag deleted after the backup is gone, one
// restored from the trash can, pushed again or moved back is served, also where the backup held it in the trash can (H-4705) and with the
// trash can off, a tag names what it was pushed to last, and a list's child that got a tag of its own keeps its files when its list goes
// (Q-ARCH-1539). The restore point is a copy of the installation's database, the command the binary, the view a replica's on the copy.
// One installation, 13 model names of a few hundred bytes per file.
func TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "ollamarestore", Env: []string{
		"QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	st.RepositoryIn(project, private, "local", "ollama", "")
	st.RepositoryIn(project, second, "local", "ollama", "")
	ops := st.User("ops")
	st.Bind("admin", ops)
	e := &restoreEnv{t: t, st: st, admin: st.Token(ops, scope.Scope{Inherit: true, Admin: true})}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-1", Role: "web"})
	worker := st.Start(t, testenv.ReplicaOptions{Name: "worker-1", Role: "worker"})
	names := []history{
		{"tag-deleted", "pA:1 pB:2", "d1", "2=B B"},
		{"tag-moved", "pA:1 pB:2", "pB:1", "1=B 2=B A B"},
		{"tag-added", "pA:1", "pA:2", "1=A 2=A A"},
		{"one-tag-of-two", "pA:1 pA:2", "d1", "2=A A"},
		{"restored", "pL:1", "d1 R", "1=L A B L"},
		{"back-from-trash", "pL:1 d1", "R", "1=L A B L"},
		{"pushed-again", "pA:1", "d1 U pA:1", "1=A A"},
		{"pushed-from-trash", "pA:1 d1", "pA:1", "1=A A"},
		{"list-deleted", "pL:1", "xL", ""},
		{"child-kept", "pL:1", "pA:2 d1", "2=A A"},
		{"child-from-trash", "pL:1 d1", "pA:2", "2=A A"},
		{"moved-back", "pL:1", "M N", "1=L A B L"},
	}
	noTrash := history{"without-trash", "pA:1 pB:2 pA:3", "xA pB:1 pA:3", "1=B 2=B 3=A A B"}
	all := append(slices.Clone(names), noTrash)
	want := make([]string, len(all))
	for i, h := range all {
		want[i] = strings.TrimSpace(h.name + ": " + h.want)
		e.steps(h.name, h.before)
	}
	database, at := st.RestorePoint(t)
	for _, h := range names {
		e.steps(h.name, h.after)
	}
	st.Exec(`UPDATE storage_settings SET trash_enabled = false, version = version + 1 WHERE id = 1`)
	e.steps(noTrash.name, noTrash.after)
	if got := e.shown(all); !slices.Equal(got, want) {
		t.Fatalf("the source shows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	out := st.PostRestore(t, database, at)
	for _, r := range []*testenv.Replica{e.r, worker} {
		if err := r.Stop(); err != nil {
			t.Fatal(err)
		}
	}
	e.r = st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "web", Env: []string{"QUADER_DATABASE_NAME=" + database}})
	if got := e.shown(all); !slices.Equal(got, want) {
		t.Errorf("the restored installation shows\n%s\nwant\n%s\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), out)
	}
}

// stored is a manifest of the restore test with its media type and the files it names: a model's config, GGUF and template of its own and
// the parameters both models share, or a list's two models.
type stored struct {
	body, mediaType string
	files           []string
	children        []string
}

// storedOf are the manifests of a model name by letter.
func storedOf(name string) map[string]stored {
	desc := func(mediaType, body, more string) string {
		return fmt.Sprintf(`{"mediaType":%q,"digest":%q,"size":%d%s}`, mediaType, sha(body), len(body), more)
	}
	params := `{"stop":["` + name + `"]}`
	out := map[string]stored{}
	for _, l := range []string{"A", "B"} {
		m := ollamaclient.NewModel(name+l, 160, []byte("{{ .Prompt }} "+name+l))
		files := []string{string(m.Blobs[0].Data), string(m.Blobs[1].Data), string(m.Blobs[2].Data), params}
		out[l] = stored{mediaType: ollamaclient.MediaManifest, files: files, body: fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":%s,"layers":[%s,%s,%s]}`,
			ollamaclient.MediaManifest, desc(ollamaclient.MediaConfig, files[0], ""), desc(ollamaclient.MediaGGUF, files[1], ""),
			desc(ollamaclient.MediaTemplate, files[2], ""), desc(ollamaclient.MediaParams, params, ""))}
	}
	child := func(l, runner string) string {
		return desc(ollamaclient.MediaManifest, out[l].body, `,"runner":"`+runner+`","format":"gguf"`)
	}
	out["L"] = stored{mediaType: ollamaclient.MediaList, children: []string{"A", "B"}, body: fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"manifests":[%s,%s]}`,
		ollamaclient.MediaList, child("A", "llamacpp"), child("B", "mlx"))}
	return out
}

func sha(body string) string { return ollamaclient.Sha([]byte(body)) }

// v2 asks the registry about a model name of the private repository.
func (e *restoreEnv) v2(method, name, path, body, mediaType string) testenv.Answer {
	e.t.Helper()
	var b any
	if body != "" {
		b = []byte(body)
	}
	return e.st.Do(e.r, method, "/api/ollama/"+project+"/"+private+"/v2/"+name+"/"+path, e.admin, b,
		"Accept", ollamaclient.MediaList+", "+ollamaclient.MediaManifest, "Content-Type", mediaType)
}

// steps runs the steps of one model name against the replica.
func (e *restoreEnv) steps(name, steps string) {
	e.t.Helper()
	name = "m/" + name
	ms := storedOf(name)
	ok := func(step string, a testenv.Answer) {
		e.t.Helper()
		if a.Status/100 != 2 || strings.Contains(string(a.Body), `"level":"error"`) {
			e.t.Fatalf("%s: %s of %q: %d %s", name, step, steps, a.Status, a.Body)
		}
	}
	blob := func(body string) {
		e.t.Helper()
		if e.v2(http.MethodHead, name, "blobs/"+sha(body), "", "").Status != http.StatusOK {
			ok("a blob", e.v2(http.MethodPost, name, "blobs/uploads/?digest="+sha(body), body, "application/octet-stream"))
		}
	}
	remove := func(step, path string) {
		e.t.Helper()
		ok(step, e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+private+"/"+name+path, e.admin, nil))
	}
	operation := func() string {
		return e.st.Text(`SELECT id::text FROM trash_operations WHERE path LIKE $1 ORDER BY trashed_at DESC LIMIT 1`, name+"/%")
	}
	move := func(step, from, to string) {
		at := func(repo string) map[string]string {
			return map[string]string{"repository": project + "/" + repo, "path": name + "/_tags/1"}
		}
		ok(step, e.st.Do(e.r, http.MethodPost, "/api/v1/content/move", e.admin, map[string]any{"source": at(from), "target": at(to)}))
	}
	for _, s := range strings.Fields(steps) {
		rest, tag, _ := strings.Cut(s[1:], ":")
		switch s[0] {
		case 'p':
			for _, l := range append(slices.Clone(ms[rest].children), rest) {
				for _, f := range ms[l].files {
					blob(f)
				}
				if l != rest {
					blob(ms[l].body)
				}
			}
			ok(s, e.v2(http.MethodPut, name, "manifests/"+tag, ms[rest].body, ms[rest].mediaType))
		case 'd':
			remove(s, "/_tags/"+rest)
		case 'x':
			remove(s, "/_manifests/"+sha(ms[rest].body))
		case 'R':
			ok(s, e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": operation()}))
		case 'U':
			ok(s, e.st.Do(e.r, http.MethodDelete, "/api/v1/trash-can/items?operationId="+operation(), e.admin, nil))
		case 'M':
			move(s, private, second)
		case 'N':
			move(s, second, private)
		}
	}
}

// shown is what a client sees of each model name: the tags with the manifest each names, and the manifests that are served, a list's
// children as the blobs a client reads them as. A served manifest that names a file which is not served, a file of a model alone that is
// served without it, and a tag that the package's page lists and the registry does not serve, or the other way round, fail the test.
func (e *restoreEnv) shown(all []history) []string {
	e.t.Helper()
	out := make([]string, len(all))
	for i, h := range all {
		name := "m/" + h.name
		ms := storedOf(name)
		letters := map[string]string{}
		served := map[string]bool{}
		var tags, facts []string
		for l, m := range ms {
			letters[sha(m.body)] = l
			for _, at := range []string{"manifests/", "blobs/"} {
				a := e.v2(http.MethodGet, name, at+sha(m.body), "", "")
				served[l] = served[l] || a.Status == http.StatusOK && string(a.Body) == m.body
			}
			if served[l] {
				facts = append(facts, l)
			}
		}
		for l, m := range ms {
			for n, f := range m.files {
				if a := e.v2(http.MethodGet, name, "blobs/"+sha(f), "", ""); served[l] && string(a.Body) != f || !served[l] && n < 3 && a.Status != http.StatusNotFound {
					e.t.Errorf("%s: %s is served: %v, its file %d answers %d", h.name, l, served[l], n, a.Status)
				}
			}
			for _, c := range m.children {
				if served[l] && !served[c] {
					e.t.Errorf("%s: the list is served without its model %s", h.name, c)
				}
			}
		}
		var page struct{ Items []struct{ Version string } }
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("ollama", name)+"/versions?repository="+project+"/"+private, e.admin, nil)
		if a.Status == http.StatusOK && json.Unmarshal(a.Body, &page) != nil {
			e.t.Errorf("%s: the versions: %s", h.name, a.Body)
		}
		var listed []string
		for _, v := range page.Items {
			listed = append(listed, v.Version)
		}
		for _, tag := range []string{"1", "2", "3"} {
			a := e.v2(http.MethodGet, name, "manifests/"+tag, "", "")
			if (a.Status == http.StatusOK) != slices.Contains(listed, tag) {
				e.t.Errorf("%s: the tag %s answers %d, the page lists %v", h.name, tag, a.Status, listed)
			}
			if a.Status == http.StatusOK {
				tags = append(tags, tag+"="+letters[sha(string(a.Body))])
			}
		}
		slices.Sort(facts)
		out[i] = strings.TrimSpace(h.name + ": " + strings.Join(append(tags, facts...), " "))
	}
	return out
}
