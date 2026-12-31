//go:build integration

package debremote

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	debformat "github.com/guided-traffic/quader/internal/formats/deb"
	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// renewable is an upstream that a test replaces by another archive, and whose Packages file it can keep back or hold.
type renewable struct {
	mu      sync.Mutex
	archive *tinyArchive
	missing bool          // the Packages file is answered 404
	held    chan struct{} // the Packages file is answered once it closes; nil is at once
	asked   chan struct{} // closed when a held Packages file is asked for
	// releases counts the requests for the release.
	releases int
}

func (u *renewable) set(change func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	change()
}

func (u *renewable) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	archive, missing, held, asked := u.archive, u.missing, u.held, u.asked
	if strings.HasSuffix(r.URL.Path, "/InRelease") {
		u.releases++
	}
	if strings.HasSuffix(r.URL.Path, "/"+packages) && held != nil && asked != nil {
		close(asked)
		u.asked = nil
	}
	u.mu.Unlock()
	if strings.HasSuffix(r.URL.Path, "/"+packages) {
		if missing {
			http.NotFound(w, r)
			return
		}
		if held != nil {
			<-held
		}
	}
	archive.ServeHTTP(w, r)
}

// renewedNames: once a release is renewed, the names of the lists parsed before stay the ones a reader finds, and none of the new list alone,
// until the parse of the new list ended: while its file is not there, and while it is being read. The parse reads the stored release; the one
// a renewal queues asks for the release again (R-DEB-023). One remote, three archives of one package each, under 1 s beside the job's polls.
func (e *denv) renewedNames() {
	t := e.t
	t.Helper()
	listing := func(name string) *tinyArchive {
		return newTinyArchive(t, map[string]debgen.Spec{"pool/" + name + ".deb": {Package: name, Version: "1.0", Architecture: "amd64"}}, nil)
	}
	up := &renewable{archive: listing("before")}
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	const key = "deb-renewed"
	if st, _, raw := e.api(http.MethodPost, reposPath, map[string]any{
		"key": key, "class": "remote", "format": "deb",
		"remote": map[string]any{"url": srv.URL + "/", "cache": map[string]any{"notFoundTtlSeconds": 0}},
	}); st != http.StatusCreated {
		t.Fatalf("create %s: %d %s", key, st, raw)
	}
	id := e.repoID(key)
	q := formats.NameQuery{
		Remote:      formats.RepoRef{ID: id, Class: formats.Remote, Format: debformat.ID},
		ViaSettings: json.RawMessage(`{"suites":["edge"],"components":["main"],"architectures":["amd64"]}`),
	}
	ask := func(name string) string {
		q := q
		q.Name = name
		return e.st.NameAnswer(e.r, q)
	}
	want := func(when, before, after string) {
		t.Helper()
		if b, a := ask("before"), ask("after"); b != before || a != after {
			t.Errorf("%s: the name listed before is %s and the new one %s, want %s and %s", when, b, a, before, after)
		}
	}
	release := func() {
		t.Helper()
		e.st.Exec(`UPDATE remote_cache_entries SET fetched_at = fetched_at - interval '1 hour', validated_at = validated_at - interval '1 hour',
			expires_at = now() - interval '1 second' WHERE repo_id = $1 AND kind = 'metadata'`, id)
		if a := e.get(key, "dists/edge/InRelease"); a.Status != http.StatusOK {
			t.Fatalf("InRelease: %d %.300s", a.Status, a.Body)
		}
	}
	release()
	eventually(t, 10*time.Second, "the first list parsed", func() bool { return ask("after") == testenv.NameNotServed })
	e.parsesSettled(id)
	want("the first release", testenv.NameServed, testenv.NameNotServed)

	up.set(func() { up.archive, up.missing = listing("after"), true })
	release()
	want("the new list is not there", testenv.NameServed, testenv.NameFormer)
	eventually(t, 10*time.Second, "a parse that failed", func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE dedup_key LIKE 'deb-remote-parse:' || $1::bigint || ':%' AND attempt > 0 AND state = 'queued'`, id) > 0
	})
	want("the parse of the new list failed", testenv.NameServed, testenv.NameFormer)

	held, asked := make(chan struct{}), make(chan struct{})
	up.set(func() { up.missing, up.held, up.asked = false, held, asked })
	e.st.Exec(`UPDATE job SET run_at = now() WHERE dedup_key LIKE 'deb-remote-parse:' || $1::bigint || ':%' AND state = 'queued'`, id)
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Error("no parse asked for the new list")
	}
	want("the new list is being read", testenv.NameServed, testenv.NameFormer)
	close(held)
	eventually(t, 10*time.Second, "the new list parsed", func() bool { return ask("before") == testenv.NameNotServed })
	want("the new list is parsed", testenv.NameNotServed, testenv.NameServed)

	e.parsesSettled(id)
	asks := 0
	up.set(func() { asks, up.archive, up.held = up.releases, listing("third"), nil })
	if asks != 2 {
		t.Errorf("the release was asked for %d times, want once per read of a client and never by a parse", asks)
	}
	docs := []formats.Path{{Path: "dists/edge/InRelease"}}
	if a, err := formats.RemoteCapabilities(debformat.ID).Names.ServesName(t.Context(), e.r.App.FormatHost(), q); err != nil || !a.Known || !slices.Equal(a.Rests, docs) {
		t.Errorf("the answer %+v %v, want it to rest on %v", a, err, docs)
	}
	if err := formats.RemoteCapabilities(debformat.ID).NameRenewals.RenewNames(t.Context(), e.r.App.FormatHost(), q, docs); err != nil {
		t.Fatal(err)
	}
	eventually(t, 10*time.Second, "the renewed release's list parsed", func() bool { return ask("third") == testenv.NameServed })
}
