//go:build integration

package rpmremote

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rpmstub"
)

// renewable is an upstream that a test replaces by another tree, and one of whose files it can keep back or hold.
type renewable struct {
	mu    sync.Mutex
	tree  http.Handler
	file  string        // the path kept back
	held  chan struct{} // the file is answered once it closes; nil is 404
	asked chan struct{} // closed when the held file is asked for
	// roots counts the requests for repomd.xml.
	roots int
}

func (u *renewable) set(change func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	change()
}

func (u *renewable) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	tree, kept, held, asked := u.tree, r.URL.Path == u.file, u.held, u.asked
	if strings.HasSuffix(r.URL.Path, "/repomd.xml") {
		u.roots++
	}
	if kept && asked != nil {
		close(asked)
		u.asked = nil
	}
	u.mu.Unlock()
	if kept {
		if held == nil {
			http.NotFound(w, r)
			return
		}
		<-held
	}
	tree.ServeHTTP(w, r)
}

// renewedNames: once a root's repomd.xml is renewed, the names of the primary parsed before stay the ones a reader finds, and none of the new
// primary alone, until its parse ended: while the file is not there, and while it is being read. The parse reads the stored repomd.xml; the
// one a renewal queues asks for it again (R-RPM-016, R-RPM-018). One remote, two primaries of three packages, under 1 s beside the job's polls.
func (e *env) renewedNames() {
	t := e.t
	t.Helper()
	const key, before, after = "rpm-renewed", "libfoo", "renamed"
	next := e.changed([2]string{"<name>" + before + "</name>", "<name>" + after + "</name>"})
	up := &renewable{tree: e.stub}
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	if a := e.api(http.MethodPost, reposPath, map[string]any{
		"key": key, "class": "remote", "format": "rpm",
		"remote": map[string]any{"url": srv.URL + "/", "cache": map[string]any{"notFoundTtlSeconds": 0}},
	}); a.Status != http.StatusCreated {
		t.Fatalf("create %s: %d %s", key, a.Status, a.Body)
	}
	id := e.number(key, `r.id FROM repositories r JOIN project p ON p.id = r.project_id`)
	q := formats.NameQuery{Remote: formats.RepoRef{ID: id, Class: formats.Remote, Format: "rpm"}, ViaSettings: json.RawMessage(`{"paths":["` + rpmstub.Root + `"]}`)}
	ask := func(name string) string {
		q := q
		q.Name = name
		return e.st.NameAnswer(e.r, q)
	}
	want := func(when, old, renewed string) {
		t.Helper()
		if o, n := ask(before), ask(after); o != old || n != renewed {
			t.Errorf("%s: the name listed before is %s and the new one %s, want %s and %s", when, o, n, old, renewed)
		}
	}
	release := func() {
		t.Helper()
		e.st.Exec(`UPDATE remote_cache_entries SET fetched_at = fetched_at - interval '1 hour', validated_at = validated_at - interval '1 hour',
			expires_at = now() - interval '1 second' WHERE repo_id = $1 AND kind = 'metadata'`, id)
		if a := e.get(key, repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %.300s", a.Status, a.Body)
		}
	}
	release()
	e.parsed(key, 3)
	want("the first repomd.xml", testenv.NameServed, testenv.NameNotServed)

	up.set(func() { up.tree, up.file = next.srv.Config.Handler, "/"+next.moved })
	release()
	want("the new primary is not there", testenv.NameServed, testenv.NameFormer)
	testenv.WaitFor(t, "a parse that failed", 10*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE dedup_key = 'parse:' || $1::bigint AND attempt > 0 AND state = 'queued'`, id) > 0
	})
	want("the parse of the new primary failed", testenv.NameServed, testenv.NameFormer)

	held, asked := make(chan struct{}), make(chan struct{})
	up.set(func() { up.held, up.asked = held, asked })
	e.st.Exec(`UPDATE job SET run_at = now() WHERE dedup_key = 'parse:' || $1::bigint AND state = 'queued'`, id)
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Error("no parse asked for the new primary")
	}
	want("the new primary is being read", testenv.NameServed, testenv.NameFormer)
	close(held)
	testenv.WaitFor(t, "the new primary parsed", 10*time.Second, func() bool { return ask(before) == testenv.NameNotServed })
	want("the new primary is parsed", testenv.NameNotServed, testenv.NameServed)

	asks := 0
	up.set(func() { asks, up.tree, up.file = up.roots, e.stub, "" })
	if asks != 2 {
		t.Errorf("repomd.xml was asked for %d times, want once per read of a client and never by a parse", asks)
	}
	docs := []formats.Path{{Path: repoMD}}
	if a, err := formats.RemoteCapabilities("rpm").Names.ServesName(t.Context(), e.r.App.FormatHost(), q); err != nil || !a.Known || !slices.Equal(a.Rests, docs) {
		t.Errorf("the answer %+v %v, want it to rest on %v", a, err, docs)
	}
	if err := formats.RemoteCapabilities("rpm").NameRenewals.RenewNames(t.Context(), e.r.App.FormatHost(), q, docs); err != nil {
		t.Fatal(err)
	}
	testenv.WaitFor(t, "the renewed root's primary parsed", 10*time.Second, func() bool { return ask(before) == testenv.NameServed })
}

// leftOutNames: the shadowing check counts a package the parse of a root left out as served, by its name, until the parse of a primary
// without it, and every name without a row where the root has more such names than are kept (R-RPM-018, Q-RPM-9710). One remote, two primaries of three packages, under 1 s beside the job's polls.
func (e *env) leftOutNames() {
	t := e.t
	t.Helper()
	const key, name = "rpm-leftout", "libfoo"
	twice := e.changed([2]string{"<name>" + name + "</name>", "<name>" + name + `</name><arch>noarch</arch>`})
	gone := e.changed([2]string{"<name>" + name + "</name>", "<name>renamed</name>"})
	up := &renewable{tree: twice.srv.Config.Handler}
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	v := *e
	v.srv = srv
	v.create(key, 600)
	id := e.number(key, `r.id FROM repositories r JOIN project p ON p.id = r.project_id`)
	ask := func(name string) string {
		return e.st.NameAnswer(e.r, formats.NameQuery{
			Remote: formats.RepoRef{ID: id, Class: formats.Remote, Format: "rpm"}, Name: name,
			ViaSettings: json.RawMessage(`{"paths":["` + rpmstub.Root + `"]}`),
		})
	}
	read := func() {
		t.Helper()
		e.st.Exec(`UPDATE remote_cache_entries SET fetched_at = fetched_at - interval '1 hour', validated_at = validated_at - interval '1 hour',
			expires_at = now() - interval '1 second' WHERE repo_id = $1 AND kind = 'metadata'`, id)
		if a := e.get(key, repoMD); a.Status != http.StatusOK {
			t.Fatalf("repomd.xml: %d %.300s", a.Status, a.Body)
		}
	}
	read()
	e.parsed(key, 2) // of the stub's three
	if got := ask(name); got != testenv.NameServed {
		t.Errorf("the name of the package left out is %s, want %s", got, testenv.NameServed)
	}
	if got := ask("absent"); got != testenv.NameNotServed {
		t.Errorf("a name the primary does not have is %s, want %s", got, testenv.NameNotServed)
	}
	// A list with more names left out than a root keeps: every name no row lists counts, until a list with fewer is read.
	e.st.Exec(`UPDATE rpm_remote_roots SET left_out_more = true WHERE repo_id = $1`, id)
	if got := ask("absent"); got != testenv.NameServed {
		t.Errorf("a name no row lists of a root with more names left out is %s, want %s", got, testenv.NameServed)
	}
	up.set(func() { up.tree = gone.srv.Config.Handler })
	read()
	e.parsed(key, 3)
	if got := ask("absent"); got != testenv.NameNotServed {
		t.Errorf("a name no row lists after a list with fewer is %s, want %s", got, testenv.NameNotServed)
	}
	if got := ask(name); got != testenv.NameNotServed {
		t.Errorf("the name after a primary without it is %s, want %s", got, testenv.NameNotServed)
	}
}
