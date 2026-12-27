package upstream

import (
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/rubygems"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_GEMS_018_TheTestAsksTheIndexHost: the test of a remote of rubygems.org asks versions on the source and then, in the stage index,
// on index.rubygems.org, where the remote reads it (formats/rubygems.md Q-GEMS-12790, architecture.md Q-ARCH-33800). Each is asked once
// and read to its first 64 KiB, however long it is. The stage fails with the host's own answer where that is no versions, with the
// connection's reason where the host does not answer, and before anything is sent where the repository's further hosts do not name it
// (R-REPO-024, R-UI-288). Milliseconds; loopback stubs, answers of at most 70 KB.
func TestR_GEMS_018_TheTestAsksTheIndexHost(t *testing.T) {
	const source, index = "rubygems.org", "index.rubygems.org"
	versions := "created_at: 2026-12-01T00:00:04Z\n---\n" + strings.Repeat("rack 3.2.9 7a5d0e8f4b0a6c3e2d1f0e9d8c7b6a59\n", 70<<10/44)
	var (
		mu    sync.Mutex
		asked []string
		page  bool
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.Host+r.URL.Path)
		if r.Host == index && page {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<html><body>This address is blocked.</body></html>"))
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(versions))
	}))
	t.Cleanup(srv.Close)
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	run := func(indexAt string, blocked bool, hosts ...repository.ExtraHost) (outbound.TestResult, []string) {
		t.Helper()
		f := newFixture(t, fixtureOpts{
			entries: []catalog.Entry{formats.CatalogEntry(rubygems.New())},
			factory: factoryWith(t, map[string]string{net.JoinHostPort(source, "80"): srv.Listener.Addr().String(), net.JoinHostPort(index, "80"): indexAt}),
		})
		mu.Lock()
		asked, page = nil, blocked
		mu.Unlock()
		s := settings("http://"+source+"/", repository.AuthNone)
		s.ExtraHosts = hosts
		res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "rubygems", Settings: s}, nil)
		mu.Lock()
		defer mu.Unlock()
		return res, slices.Clone(asked)
	}
	here, further := srv.Listener.Addr().String(), repository.ExtraHost{Pattern: index}
	both := []string{source + "/versions", index + "/versions"}

	res, got := run(here, false, further)
	wantPassed(t, res)
	st := stageOf(t, res, rubygems.StageIndex)
	if res.Stages[len(res.Stages)-1].Name != rubygems.StageIndex || factOf(st, "request") != "GET http://"+index+"/versions" ||
		factOf(st, "status") != "200 OK" || factOf(st, "indexUrl") != "http://"+index+"/" || factOf(st, "created") != "2026-12-01T00:00:04Z" {
		t.Errorf("the stage index %+v, want its own request on the index host, last", st)
	}
	if !slices.Equal(got, both) {
		t.Errorf("asked %v, want %v", got, both)
	}

	res, got = run(here, true, further)
	st = wantFailure(t, res, rubygems.StageIndex, rubygems.ReasonIndexHostUnreadable)
	if st.Exchange == nil || st.Exchange.URL != "http://"+index+"/versions" || st.Exchange.Status != http.StatusForbidden || !slices.Equal(got, both) {
		t.Errorf("an answer that is no versions: %+v after %v, want the index host's exchange", st, got)
	}

	res, _ = run(gone.Listener.Addr().String(), false, further)
	st = wantFailure(t, res, rubygems.StageIndex, outbound.ReasonConnectionRefused)
	if factOf(st, "indexUrl") != "http://"+index+"/" {
		t.Errorf("an index host that does not answer: %+v, want the stage to name it", st)
	}

	res, got = run(here, false)
	st = wantFailure(t, res, rubygems.StageIndex, ReasonHostNotAllowed)
	if st.Exchange != nil || !strings.Contains(st.Detail, index) || !slices.Equal(got, both[:1]) {
		t.Errorf("an index host the repository may not reach: %+v after %v, want nothing asked of it", st, got)
	}
}
