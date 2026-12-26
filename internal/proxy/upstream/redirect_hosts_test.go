package upstream

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_VSX_012_ARedirectLeadsOnlyToTheUpstreamAndItsExtraHosts: the client of a format that declares RedirectsHeldToHosts follows a
// redirect to the upstream's own host and to an extra host, and refuses any other target without a request to it, naming its address; a
// format without the fact follows it (R-REPO-039). A redirect the connection test meets fails its stage. Unit, two servers in process and
// answers of bytes.
func TestR_VSX_012_ARedirectLeadsOnlyToTheUpstreamAndItsExtraHosts(t *testing.T) {
	asked := 0
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { asked++; _, _ = w.Write([]byte("file")) }))
	defer cdn.Close()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/own":
			http.Redirect(w, r, "/file", http.StatusFound)
		case "/away", "/api/-/search":
			http.Redirect(w, r, cdn.URL+"/file?signature=secret", http.StatusFound)
		default:
			_, _ = w.Write([]byte("file"))
		}
	}))
	defer up.Close()
	// The two servers differ in the port; an extra host is a name, so the content host is asked as localhost.
	cdnURL, err := url.Parse(cdn.URL)
	if err != nil {
		t.Fatal(err)
	}
	cdn.URL = "http://localhost:" + cdnURL.Port()

	held := catalog.Entry{Facts: catalog.Facts{
		ID: "heldfmt", Classes: []catalog.Class{catalog.Remote}, Layout: "heldfmt", ProtocolBasePath: "/api/heldfmt/{project}/{key}/",
		PatternSubject: catalog.SubjectPath, RedirectsHeldToHosts: true, ProbePath: "api/-/search",
	}}
	f := newFixture(t, fixtureOpts{entries: []catalog.Entry{held}})
	get := func(format, path string, extra ...repository.ExtraHost) error {
		t.Helper()
		s := settings(up.URL+"/", repository.AuthNone)
		s.ExtraHosts = extra
		cl, err := f.clients.ephemeral("vsx-remote", format, s, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer cl.Close()
		return getErr(t, cl, up.URL+path)
	}
	for _, c := range []struct {
		name, format, path string
		extra              []repository.ExtraHost
		refused            bool
	}{
		{"the upstream's own host", "heldfmt", "/own", nil, false},
		{"an extra host", "heldfmt", "/away", []repository.ExtraHost{{Pattern: "localhost"}}, false},
		{"another host", "heldfmt", "/away", []repository.ExtraHost{{Pattern: "cdn.example.com"}}, true},
		{"another host of a format without the fact", "indexfmt", "/away", nil, false},
	} {
		before := asked
		err := get(c.format, c.path, c.extra...)
		var target *RefusedTarget
		switch {
		case !c.refused && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.refused && (!errors.Is(err, outbound.ErrForeignRedirect) || Classify(err) != CodeForeignHostDenied || asked != before):
			t.Errorf("%s: %v, asked %d, want a refused redirect and no request", c.name, err, asked-before)
		case c.refused && (!errors.As(err, &target) || target.Address != cdn.URL+"/file"):
			t.Errorf("%s: target %+v, want %s/file", c.name, target, cdn.URL)
		}
	}
	saved := repo(71, "vsx-remote", 1)
	saved.Format = "heldfmt"
	cl, err := f.clients.For(t.Context(), saved, settings(up.URL+"/", repository.AuthNone))
	if err != nil {
		t.Fatal(err)
	}
	if err := getErr(t, cl, up.URL+"/away"); !errors.Is(err, outbound.ErrForeignRedirect) {
		t.Errorf("the client of a saved repository: %v, want a refused redirect", err)
	}
	res := f.clients.TestUnsaved(t.Context(), repository.UnsavedProbe{Format: "heldfmt", Settings: settings(up.URL+"/", repository.AuthNone)}, nil)
	wantFailure(t, res, "http", ReasonForeignRedirect)
}
