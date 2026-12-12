package rawfiles

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// offeredRead is one request the raw handler offered to FormatReads.
type offeredRead struct {
	key     qname.Repo
	rest    string
	cleaned repository.Cleaned
	marked  bastionmain.RouteMatch
	// matchedBefore is how often the Bastion's marking had run when the request was offered.
	matchedBefore int
}

// fakeReads takes every request it is offered when take is set, answering 204, and records the offers.
type fakeReads struct {
	take    bool
	obs     *recordingObserver
	offered []offeredRead
}

func (f *fakeReads) ServeFiles(w http.ResponseWriter, _ *http.Request, key qname.Repo, rest string, cleaned repository.Cleaned,
	marked bastionmain.RouteMatch, _ func(http.ResponseWriter, *http.Request) bool,
) bool {
	o := offeredRead{key: key, rest: rest, cleaned: cleaned, marked: marked}
	if f.obs != nil {
		o.matchedBefore = len(f.obs.matched)
	}
	f.offered = append(f.offered, o)
	if f.take {
		w.WriteHeader(http.StatusNoContent)
	}
	return f.take
}

// TestR_GENERIC_020_TheRawHandlerOffersARequestAfterItsMarking: the raw handler offers a request of /files/ to the format dispatcher
// after the clean path and after a Bastion's marking, with that marking, and answers nothing itself when it is taken; a request it
// is not taken for is the files service's (here a replica without one, 503); a path that is no clean path and a request of the UI's
// content routes are never offered (R-GENERIC-020, Q-ARCH-1172). Which requests the dispatcher takes is its own test.
func TestR_GENERIC_020_TheRawHandlerOffersARequestAfterItsMarking(t *testing.T) {
	serve := func(reads *fakeReads, o *recordingObserver, method, path string) *httptest.ResponseRecorder {
		t.Helper()
		router := httpserver.NewClientRouter()
		New(Options{Reads: reads}).Register(router)
		req := httptest.NewRequest(method, path, nil)
		if o != nil {
			req = req.WithContext(bastionmain.WithObserver(req.Context(), o))
		}
		rec := httptest.NewRecorder()
		httpserver.Chain{Router: router}.Handler().ServeHTTP(rec, req)
		return rec
	}
	t.Run("a file's GET is offered after the marking and answered by the dispatcher", func(t *testing.T) {
		o := &recordingObserver{}
		reads := &fakeReads{take: true, obs: o}
		rec := serve(reads, o, http.MethodGet, "/files/it/files-remote/a%20b/c.bin")
		if rec.Code != http.StatusNoContent || len(reads.offered) != 1 {
			t.Fatalf("%d, offered %d", rec.Code, len(reads.offered))
		}
		got := reads.offered[0]
		if got.key != qr("files-remote") || got.rest != "a%20b/c.bin" || got.cleaned.Path != "a b/c.bin" || got.matchedBefore != 1 ||
			got.marked.Name != "files.get" || got.marked.Format != bastionmain.FormatFiles || got.marked.Repo != qr("files-remote") {
			t.Fatalf("offered %+v", got)
		}
	})
	t.Run("a request the dispatcher does not take is the files service's", func(t *testing.T) {
		reads := &fakeReads{}
		if rec := serve(reads, nil, http.MethodGet, "/files/it/files-local/a/b.bin"); rec.Code != http.StatusServiceUnavailable || len(reads.offered) != 1 {
			t.Fatalf("%d, offered %d", rec.Code, len(reads.offered))
		}
	})
	t.Run("a path that is no clean path is refused before any offer", func(t *testing.T) {
		reads := &fakeReads{take: true}
		if rec := serve(reads, nil, http.MethodGet, "/files/it/files-remote/a/%2e%2e/b"); rec.Code != http.StatusBadRequest || len(reads.offered) != 0 {
			t.Fatalf("%d, offered %d", rec.Code, len(reads.offered))
		}
	})
	t.Run("the UI's content routes are never offered", func(t *testing.T) {
		reads := &fakeReads{take: true}
		router := httpserver.NewClientRouter()
		New(Options{Reads: reads}).Content(0).Register(router)
		rec := httptest.NewRecorder()
		req := as(httptest.NewRequest(http.MethodGet, "/api/v1/projects/it/repositories/files-remote/content/a/b.bin", nil), caller.MethodSession)
		httpserver.Chain{Router: router}.Handler().ServeHTTP(rec, req)
		// 503: the request reached the files service, a replica's without one, and was not offered.
		if rec.Code != http.StatusServiceUnavailable || len(reads.offered) != 0 {
			t.Fatalf("%d, offered %+v", rec.Code, reads.offered)
		}
	})
}
