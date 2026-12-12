package dispatch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// recordingObserver is a Bastion's marking stage that records what the dispatcher told it.
type recordingObserver struct {
	matched []bastionmain.RouteMatch
	decided []bastionmain.RouteDecision
}

func (o *recordingObserver) Matched(_ http.ResponseWriter, _ *http.Request, m bastionmain.RouteMatch) (bool, error) {
	o.matched = append(o.matched, m)
	return false, nil
}

func (o *recordingObserver) Decided(_ *http.Request, d bastionmain.RouteDecision) {
	o.decided = append(o.decided, d)
}

// TestR_GENERIC_020_AFilesFormatsRemoteAndVirtualReadsReachItsRoute: for a format whose protocol is /files/ (the fixture
// testformat.Files), a file's GET of its remote and a HEAD of its virtual repository handed over by the raw handler reach the
// format's route through the coarse check; a folder, the root, a PUT, its local repository, a repository of another format and a
// key that names none are not handed over; a refusal is a problem body; no prefix /api/<id>/ exists for it; and a Bastion's
// marking is the raw handler's, told the decision (R-GENERIC-020, R-ARCH-005, Q-ARCH-1172).
func TestR_GENERIC_020_AFilesFormatsRemoteAndVirtualReadsReachItsRoute(t *testing.T) {
	var seen []formats.Request
	f := testformat.Files{Seen: &seen}
	if err := formats.Validate(f); err != nil {
		t.Fatalf("the fixture format is no valid format: %v", err)
	}
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		qr("files-remote"):  {ID: "1", Name: qr("files-remote"), Class: repository.Remote, Format: string(testformat.FilesID)},
		qr("files-virtual"): {ID: "2", Name: qr("files-virtual"), Class: repository.Virtual, Format: string(testformat.FilesID)},
		qr("files-local"):   {ID: "3", Name: qr("files-local"), Class: repository.Local, Format: string(testformat.FilesID)},
		qr("remote"):        {ID: "4", Name: qr("remote"), Class: repository.Remote, Format: "probe"},
	}}
	decider := &fakeDecider{}
	d, err := New(Options{
		Host: fakeHost{}, Decider: decider, Repos: repos,
		Formats: func() []formats.Format { return []formats.Format{f, probe{}} },
	})
	if err != nil {
		t.Fatal(err)
	}
	marked := func(r *http.Request, key qname.Repo) bastionmain.RouteMatch {
		return bastionmain.RouteMatch{
			Format: bastionmain.FormatFiles, Repo: key, Name: "files.get", Method: r.Method, Kind: bastionmain.KindDownload, Action: authz.Read,
		}
	}
	serve := func(ctx context.Context, method, key, rest string) (*httptest.ResponseRecorder, bool) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, "/files/it/"+key+"/"+rest, nil)
		cleaned, err := repository.CleanPath(rest)
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		return rec, d.ServeFiles(rec, req, qr(key), rest, cleaned, marked(req, qr(key)), nil)
	}

	t.Run("a file of the remote reaches the format's route", func(t *testing.T) {
		seen, decider.asked = nil, nil
		rec, handed := serve(context.Background(), http.MethodGet, "files-remote", "tools/x.zip")
		if !handed || rec.Code != http.StatusNoContent || len(seen) != 1 {
			t.Fatalf("handed %v, %d %s, handler calls %d", handed, rec.Code, rec.Body, len(seen))
		}
		rq := seen[0]
		if rq.Route.Name != testformat.FilesRoute || rq.Repo.Name != qr("files-remote") || rq.Path.Path != "tools/x.zip" {
			t.Fatalf("handed route %q, repository %v, path %q", rq.Route.Name, rq.Repo.Name, rq.Path.Path)
		}
		if len(decider.asked) != 1 || decider.asked[0].Repository != qr("files-remote") || decider.asked[0].Actions[0] != authz.Read {
			t.Fatalf("the coarse check asked %+v", decider.asked)
		}
	})
	t.Run("a HEAD of a file of the virtual reaches it", func(t *testing.T) {
		seen = nil
		if rec, handed := serve(context.Background(), http.MethodHead, "files-virtual", "a/b.bin"); !handed || rec.Code != http.StatusNoContent ||
			len(seen) != 1 || seen[0].Repo.Name != qr("files-virtual") {
			t.Fatalf("handed %v, %d, handler calls %d", handed, rec.Code, len(seen))
		}
	})
	for _, c := range []struct{ name, method, key, rest string }{
		{"a folder of the remote", http.MethodGet, "files-remote", "tools/"},
		{"the root of the remote", http.MethodGet, "files-remote", ""},
		{"a PUT to the remote", http.MethodPut, "files-remote", "tools/x.zip"},
		{"a DELETE of the virtual's file", http.MethodDelete, "files-virtual", "tools/x.zip"},
		{"a file of the local repository", http.MethodGet, "files-local", "tools/x.zip"},
		{"a file of another format's remote", http.MethodGet, "remote", "tools/x.zip"},
		{"a key that names no repository", http.MethodGet, "none", "tools/x.zip"},
	} {
		t.Run(c.name+" is not handed over", func(t *testing.T) {
			seen = nil
			rec, handed := serve(context.Background(), c.method, c.key, c.rest)
			if handed || len(seen) != 0 || rec.Body.Len() != 0 || len(rec.Header()) != 0 {
				t.Fatalf("handed %v, handler calls %d, wrote %d %v %q", handed, len(seen), rec.Code, rec.Header(), rec.Body)
			}
		})
	}
	t.Run("a refusal is a problem body", func(t *testing.T) {
		seen = nil
		decider.decision = authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant}
		defer func() { decider.decision = authz.Decision{} }()
		rec, handed := serve(context.Background(), http.MethodGet, "files-remote", "tools/x.zip")
		if !handed || rec.Code != http.StatusForbidden || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") ||
			len(seen) != 0 {
			t.Fatalf("handed %v, %d %q %s, handler calls %d", handed, rec.Code, rec.Header().Get("Content-Type"), rec.Body, len(seen))
		}
	})
	t.Run("no prefix /api/<id>/ for the format", func(t *testing.T) {
		seen = nil
		if slices.Contains(d.Prefixes(), string(testformat.FilesID)) {
			t.Fatalf("prefixes %v", d.Prefixes())
		}
		router := httpserver.NewClientRouter()
		d.Register(router)
		rec := httptest.NewRecorder()
		httpserver.Chain{Router: router}.Handler().ServeHTTP(rec,
			httptest.NewRequest(http.MethodGet, "/api/"+string(testformat.FilesID)+"/it/files-remote/tools/x.zip", nil))
		if rec.Code != http.StatusNotFound || len(seen) != 0 {
			t.Fatalf("%d, handler calls %d", rec.Code, len(seen))
		}
	})
	t.Run("a Bastion's marking is the raw handler's, told the decision", func(t *testing.T) {
		seen = nil
		obs := &recordingObserver{}
		rec, handed := serve(bastionmain.WithObserver(context.Background(), obs), http.MethodGet, "files-remote", "tools/x.zip")
		if !handed || rec.Code != http.StatusNoContent || len(obs.matched) != 0 || len(obs.decided) != 1 {
			t.Fatalf("handed %v, %d, matched %v, decided %d", handed, rec.Code, obs.matched, len(obs.decided))
		}
		if got := obs.decided[0]; got.Match.Name != "files.get" || got.Match.Format != bastionmain.FormatFiles || got.Class != string(repository.Remote) {
			t.Fatalf("decided %+v", got)
		}
	})
}

// TestR_GENERIC_029_AFolderAskedWithoutItsSlashIsRedirectedAfterTheRoutesMiss: a read the format's route answered 404 is offered to the
// raw handler's folder answer, which redirects a path that names a folder; a folder that is none leaves the route's 404, and a refusal
// of the decision point (a 403) is never offered (R-GENERIC-029, R-STOR-017). Unit tier, in memory, no bodies.
func TestR_GENERIC_029_AFolderAskedWithoutItsSlashIsRedirectedAfterTheRoutesMiss(t *testing.T) {
	f := testformat.Files{Err: authz.NotFound()}
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		qr("files-virtual"): {ID: "2", Name: qr("files-virtual"), Class: repository.Virtual, Format: string(testformat.FilesID)},
	}}
	decider := &fakeDecider{}
	d, err := New(Options{Host: fakeHost{}, Decider: decider, Repos: repos, Formats: func() []formats.Format { return []formats.Format{f} }})
	if err != nil {
		t.Fatal(err)
	}
	serve := func(isFolder bool) (*httptest.ResponseRecorder, int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/files/it/files-virtual/tools?x=1", nil)
		cleaned, err := repository.CleanPath("tools")
		if err != nil {
			t.Fatal(err)
		}
		asked := 0
		folder := func(w http.ResponseWriter, r *http.Request) bool {
			asked++
			if !isFolder {
				return false
			}
			http.Redirect(w, r, r.URL.EscapedPath()+"/", http.StatusMovedPermanently)
			return true
		}
		rec := httptest.NewRecorder()
		if !d.ServeFiles(rec, req, qr("files-virtual"), "tools", cleaned, bastionmain.RouteMatch{Name: "files.get"}, folder) {
			t.Fatal("the read was not handed over")
		}
		return rec, asked
	}
	if rec, asked := serve(true); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/files/it/files-virtual/tools/" || asked != 1 {
		t.Fatalf("a folder: %d %q, asked %d", rec.Code, rec.Header().Get("Location"), asked)
	}
	if rec, asked := serve(false); rec.Code != http.StatusNotFound || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") || asked != 1 {
		t.Fatalf("no folder: %d %q, asked %d", rec.Code, rec.Header().Get("Content-Type"), asked)
	}
	decider.decision = authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant}
	if rec, asked := serve(true); rec.Code != http.StatusForbidden || asked != 0 {
		t.Fatalf("a refusal: %d, asked %d", rec.Code, asked)
	}
}
