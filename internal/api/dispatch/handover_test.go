package dispatch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_NPM_034_TheHostHandsARequestToAFilesFormatsRouteForTheCaller: a format's request handed over through Host.Files reaches the
// route of a /files/ format's remote in the request's project, decided for the caller on that remote and marked files.get there; a
// local repository, another method, a folder and a key that is none are not served and write nothing (formats/npm.md R-NPM-034,
// ADR-525). Unit tier, in memory, no bodies.
func TestR_NPM_034_TheHostHandsARequestToAFilesFormatsRouteForTheCaller(t *testing.T) {
	var seen []formats.Request
	f := testformat.Files{Seen: &seen}
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{
		qr("files-remote"): {ID: "1", Name: qr("files-remote"), Class: repository.Remote, Format: string(testformat.FilesID)},
		qr("files-local"):  {ID: "3", Name: qr("files-local"), Class: repository.Local, Format: string(testformat.FilesID)},
		qr("npm-all"):      {ID: "5", Name: qr("npm-all"), Class: repository.Virtual, Format: "probe"},
	}}
	decider := &fakeDecider{}
	d, err := New(Options{Host: fakeHost{}, Decider: decider, Repos: repos, Formats: func() []formats.Format { return []formats.Format{f, probe{}} }})
	if err != nil {
		t.Fatal(err)
	}
	addressed := repos.byKey[qr("npm-all")]
	handOver := func(ctx context.Context, method, key, rest string) (*httptest.ResponseRecorder, error) {
		req := httptest.NewRequestWithContext(ctx, method, "/api/probe/it/npm-all/-/external/"+key+"/"+rest, nil)
		rec := httptest.NewRecorder()
		return rec, d.ServeFile(rec, &formats.Request{Request: req, Repo: &addressed}, key, rest)
	}

	obs := &recordingObserver{}
	rec, err := handOver(bastionmain.WithObserver(context.Background(), obs), http.MethodGet, "files-remote", "v1/widget-1.0.0.tgz")
	if err != nil || rec.Code != http.StatusNoContent || len(seen) != 1 || seen[0].Repo.Name != qr("files-remote") || seen[0].Path.Path != "v1/widget-1.0.0.tgz" {
		t.Fatalf("err %v, %d, handler calls %d", err, rec.Code, len(seen))
	}
	if len(decider.asked) != 1 || decider.asked[0].Repository != qr("files-remote") || decider.asked[0].Actions[0] != authz.Read {
		t.Fatalf("the coarse check asked %+v", decider.asked)
	}
	if len(obs.decided) != 1 || obs.decided[0].Match.Name != "files.get" || obs.decided[0].Match.Repo != qr("files-remote") {
		t.Fatalf("the Bastion was told %+v", obs.decided)
	}
	for _, c := range []struct{ name, method, key, rest string }{
		{"a local repository", http.MethodGet, "files-local", "x.tgz"},
		{"a PUT", http.MethodPut, "files-remote", "x.tgz"},
		{"a folder", http.MethodGet, "files-remote", "v1/"},
		{"a key that is none", http.MethodGet, "Files~cache", "x.tgz"},
		{"a key that names nothing", http.MethodGet, "none", "x.tgz"},
	} {
		seen = nil
		rec, err := handOver(context.Background(), c.method, c.key, c.rest)
		if errs.KindOf(err) != errs.NotFound || len(seen) != 0 || rec.Body.Len() != 0 || len(rec.Header()) != 0 {
			t.Errorf("%s: err %v, handler calls %d, wrote %d %q", c.name, err, len(seen), rec.Code, rec.Body)
		}
	}
}

// TestR_NPM_034_TheHandOverNamesTheRemotesItServes: Host.Files().Remote gives the upstream URL of a remote of the request's project
// whose format is served at /files/ and that serves today, and not found for every other key, so that npm's allow list keeps only
// what the external route can hand over (formats/npm.md Q-NPM-112, ADR-525). Unit tier, in memory.
func TestR_NPM_034_TheHandOverNamesTheRemotesItServes(t *testing.T) {
	build := func(id int64, key string, class repository.Class, format, config string, edit func(*repository.Repository)) repository.Repository {
		t.Helper()
		r, err := repository.Build(id, 1, qr(key), class, format, []byte(config), nil)
		if err != nil {
			t.Fatal(err)
		}
		if edit != nil {
			edit(&r)
		}
		return r
	}
	files := string(testformat.FilesID)
	remote := `{"remote":{"url":"https://downloads.example.org/dl/"}}`
	repos := &fakeRepos{byKey: map[qname.Repo]repository.Repository{}}
	for _, r := range []repository.Repository{
		build(1, "files-remote", repository.Remote, files, remote, nil),
		build(2, "files-local", repository.Local, files, `{}`, nil),
		build(3, "probe-remote", repository.Remote, "probe", remote, nil),
		build(4, "files-disabled", repository.Remote, files, remote, func(r *repository.Repository) { r.Disabled = true }),
		build(5, "files-deleting", repository.Remote, files, remote, func(r *repository.Repository) { r.Lifecycle = repository.Deleting }),
		build(6, "npm-all", repository.Virtual, "probe", `{}`, nil),
	} {
		repos.byKey[r.Name] = r
	}
	d, err := New(Options{Host: fakeHost{}, Decider: &fakeDecider{}, Repos: repos, Formats: func() []formats.Format {
		return []formats.Format{testformat.Files{}, probe{}}
	}})
	if err != nil {
		t.Fatal(err)
	}
	addressed := repos.byKey[qr("npm-all")]
	rq := &formats.Request{Repo: &addressed}
	u, err := d.Remote(context.Background(), rq, "files-remote")
	if err != nil || u.String() != "https://downloads.example.org/dl/" {
		t.Fatalf("files-remote: %v %v", u, err)
	}
	for _, key := range []string{"files-local", "probe-remote", "files-disabled", "files-deleting", "npm-all", "none", "Files~cache"} {
		if u, err := d.Remote(context.Background(), rq, key); errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s: %v %v, want not found", key, u, err)
		}
	}
}
