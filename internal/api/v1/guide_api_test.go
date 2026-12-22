package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/packages/readme"
)

func guideOf(t *testing.T, w *httptest.ResponseRecorder) gen.Guide {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var g gen.Guide
	if err := json.Unmarshal(w.Body.Bytes(), &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func sectionIDs(g gen.Guide) []string {
	var out []string
	for _, s := range g.Sections {
		out = append(out, s.Id)
	}
	return out
}

func sectionOf(t *testing.T, g gen.Guide, id string) gen.GuideSection {
	t.Helper()
	for _, s := range g.Sections {
		if s.Id == id {
			return s
		}
	}
	t.Fatalf("no section %s in %v", id, sectionIDs(g))
	return gen.GuideSection{}
}

// TestR_API_053_TheGuideShowsTheSnippetsOfTheClientSetup: for every client, the
// snippets of the guide are the client setup's answer for the same repository with
// credentials=env, byte for byte, and no section carries snippets of its own
// (R-API-070).
func TestR_API_053_TheGuideShowsTheSnippetsOfTheClientSetup(t *testing.T) {
	h := setupServer(t, "https://quader.example.com", true)
	for _, client := range []string{"npm", "pnpm", "yarn", "yarn-classic"} {
		g := guideOf(t, get(h, "/api/v1/projects/it/repositories/npm-local/guide?client="+client))
		var setup gen.ClientSetup
		w := get(h, "/api/v1/projects/it/repositories/npm-local/client-setup?credentials=env&client="+client)
		if err := json.Unmarshal(w.Body.Bytes(), &setup); err != nil || w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		if len(setup.Snippets) == 0 || !slices.EqualFunc(g.Snippets, setup.Snippets, snippetsEqual) {
			t.Errorf("%s: guide %+v, setup %+v", client, g.Snippets, setup.Snippets)
		}
		if g.RegistryUrl != setup.RegistryUrl || g.Credentials != gen.GuideCredentialsEnv || g.Client != client {
			t.Errorf("%s: %+v", client, g)
		}
	}
}

func snippetsEqual(a, b gen.ClientSnippet) bool {
	return a.Id == b.Id && a.Tab == b.Tab && a.Content == b.Content && a.Language == b.Language &&
		(a.FileName == nil) == (b.FileName == nil) && (a.FileName == nil || *a.FileName == *b.FileName)
}

// TestR_API_053_TheSectionsFollowTheClassInTopicOrder: a local repository gets its
// sections in topic order, publishing included; a remote one has none of the writes;
// the HTML is the sanitized rendering and the credential reference is the configured
// variable's.
func TestR_API_053_TheSectionsFollowTheClassInTopicOrder(t *testing.T) {
	h := setupServer(t, "https://quader.example.com", true)
	local := guideOf(t, get(h, "/api/v1/projects/it/repositories/npm-local/guide?client=yarn"))
	want := []string{"npm.local.what", "npm.configure", "npm.authenticate", "npm.install", "npm.publish", "npm.maintain", "npm.audit", "npm.lockfiles", "npm.troubleshooting"}
	if got := sectionIDs(local); !slices.Equal(got, want) {
		t.Fatalf("sections %v, want %v", got, want)
	}
	if local.PublishTarget == nil || *local.PublishTarget != "it/npm-local" || local.Repository == nil || *local.Repository != "it/npm-local" {
		t.Errorf("%+v", local)
	}
	what := sectionOf(t, local, "npm.local.what")
	if !strings.Contains(what.Html, `<h3 id="user-content-published-versions-never-change">`) || strings.Contains(what.Html, "{{") {
		t.Errorf("not rendered: %s", what.Html)
	}
	conf := sectionOf(t, local, "npm.configure")
	if !strings.Contains(conf.Html, "${MY_TOKEN}") || strings.Contains(conf.Html, "QUADER_TOKEN") {
		t.Errorf("the credential reference is not the configured variable's: %s", conf.Html)
	}

	remote := guideOf(t, get(h, "/api/v1/projects/it/repositories/npm-remote/guide?client=npm"))
	for _, id := range sectionIDs(remote) {
		if id == "npm.publish" || id == "npm.maintain" || id == "npm.local.what" {
			t.Errorf("a remote repository's guide has %s", id)
		}
	}
	if remote.PublishTarget != nil || sectionIDs(remote)[0] != "npm.remote.what" {
		t.Errorf("%+v", remote)
	}
	if strings.Contains(sectionOf(t, remote, "npm.remote.what").Html, "<script") {
		t.Error("unsanitized")
	}
}

// TestR_API_070_AReaderWhoMayNotPublishGetsNoPublishing: without deploy on the target
// the guide of a repository names no target and holds neither the publish snippets
// nor the sections of the topics publish and maintain; the guide of the class keeps
// them for a signed-in reader.
func TestR_API_070_AReaderWhoMayNotPublishGetsNoPublishing(t *testing.T) {
	h := setupServer(t, "https://quader.example.com", false)
	g := guideOf(t, get(h, "/api/v1/projects/it/repositories/npm-local/guide?client=npm"))
	if g.PublishTarget != nil {
		t.Fatalf("%v", *g.PublishTarget)
	}
	for _, id := range sectionIDs(g) {
		if id == "npm.publish" || id == "npm.maintain" {
			t.Errorf("a reader who may not publish gets %s", id)
		}
	}
	for _, sn := range g.Snippets {
		if sn.Tab == gen.ClientSnippetTabPublish {
			t.Errorf("a reader who may not publish gets %s", sn.Id)
		}
	}
	class := guideOf(t, get(h, "/api/v1/formats/npm/guide?class=local&client=npm"))
	sectionOf(t, class, "npm.publish")
	if !slices.ContainsFunc(class.Snippets, func(sn gen.ClientSnippet) bool { return sn.Tab == gen.ClientSnippetTabPublish }) {
		t.Errorf("the guide of the class has no publish snippet: %+v", class.Snippets)
	}
	remote := guideOf(t, get(h, "/api/v1/formats/npm/guide?class=remote&client=npm"))
	if slices.ContainsFunc(remote.Snippets, func(sn gen.ClientSnippet) bool { return sn.Tab == gen.ClientSnippetTabPublish }) {
		t.Errorf("the guide of the remote class has a publish snippet: %+v", remote.Snippets)
	}
}

// TestR_API_053_AnAnonymousReaderGetsNoCredentialSteps: an anonymous caller gets the
// snippets without a credential line and no publishing sections.
func TestR_API_053_AnAnonymousReaderGetsNoCredentialSteps(t *testing.T) {
	h := setupServerAs(t, "https://quader.example.com", true, nil)
	g := guideOf(t, get(h, "/api/v1/projects/it/repositories/npm-local/guide?client=yarn"))
	if g.Credentials != gen.GuideCredentialsNone || g.PublishTarget != nil {
		t.Fatalf("%+v", g)
	}
	for _, id := range sectionIDs(g) {
		if id == "npm.publish" || id == "npm.maintain" {
			t.Errorf("an anonymous reader gets %s", id)
		}
	}
	// The configuration a reader copies holds no credential; the troubleshooting table
	// still says what a 401 asks for.
	var shown []string
	for _, id := range []string{"npm.configure", "npm.authenticate", "npm.install"} {
		shown = append(shown, sectionOf(t, g, id).Html)
	}
	for _, sn := range g.Snippets {
		shown = append(shown, sn.Content)
	}
	for _, s := range []string{"TOKEN", "npmAuthToken", "npmAlwaysAuth"} {
		if strings.Contains(strings.Join(shown, "\n"), s) {
			t.Errorf("the anonymous guide holds %q", s)
		}
	}
}

// TestR_API_053_TheGuideOfAFormat: the guide without a repository names the address
// with the placeholder and no target; it refuses what it cannot answer.
func TestR_API_053_TheGuideOfAFormat(t *testing.T) {
	h := setupServer(t, "https://quader.example.com", true)
	g := guideOf(t, get(h, "/api/v1/formats/npm/guide?class=virtual&client=pnpm"))
	if g.Repository != nil || g.PublishTarget != nil || g.RegistryUrl != "https://quader.example.com/api/npm/"+formats.GuideProjectPlaceholder+"/"+formats.GuideRepositoryPlaceholder+"/" ||
		g.Class != gen.GuideClassVirtual || sectionIDs(g)[0] != "npm.virtual.what" {
		t.Fatalf("%+v", g)
	}
	var conf []gen.ClientSnippet
	for _, sn := range g.Snippets {
		if sn.Tab == gen.ClientSnippetTabConfigure {
			conf = append(conf, sn)
		}
	}
	if len(conf) != 1 || !strings.Contains(conf[0].Content, "//quader.example.com/api/npm/<project>/<repository>/:_authToken=${MY_TOKEN}") {
		t.Errorf("%+v", conf)
	}
	for q, want := range map[string]int{
		"/api/v1/formats/unregistered/guide?class=local&client=x":     404,
		"/api/v1/formats/nuget/guide?class=local&client=dotnet":       200,
		"/api/v1/formats/npm/guide?class=bogus&client=npm":            422,
		"/api/v1/formats/npm/guide?class=local&client=bun":            422,
		"/api/v1/formats/generic/guide?class=local&client=curl":       200,
		"/api/v1/formats/generic/guide?class=remote&client=curl":      200,
		"/api/v1/formats/generic/guide?class=virtual&client=curl":     200,
		"/api/v1/formats/generic/guide?class=local&client=npm":        422,
		"/api/v1/projects/it/repositories/files/guide?client=curl":    200,
		"/api/v1/projects/it/repositories/files/guide?client=npm":     422,
		"/api/v1/projects/it/repositories/npm-local/guide?client=bun": 422,
		"/api/v1/projects/it/repositories/ghost/guide?client=npm":     404,
	} {
		if w := get(h, q); w.Code != want {
			t.Errorf("%s: %d %s", q, w.Code, w.Body.String())
		}
	}
}

// TestR_API_053_AFormatWithoutClientsHasNoGuide: a format without clients offers no
// client, so its guide answers 422 whichever client is asked for.
func TestR_API_053_AFormatWithoutClientsHasNoGuide(t *testing.T) {
	f, _ := formats.Lookup("generic")
	for _, client := range []string{"curl", ""} {
		e, ok := errs.As(guideClient(clientless{f}, client))
		if !ok || e.Status() != 422 || e.Code != errs.CodeValidation {
			t.Errorf("%q: %v", client, e)
		}
	}
	if err := guideClient(f, "curl"); err != nil {
		t.Errorf("generic offers curl: %v", err)
	}
}

// clientless is a format without clients and therefore without a guide.
type clientless struct{ formats.Format }

func (c clientless) Descriptor() formats.Descriptor {
	d := c.Format.Descriptor()
	d.Clients = nil
	return d
}

func (clientless) Guide() []formats.GuideSection { return nil }

// TestR_GENERIC_016_TheGuideShowsTheSnippetsOfTheClientSetup: the configure, install
// and publish snippets of the guide of a generic repository are the client setup's
// answer for curl with credentials=env, byte for byte.
func TestR_GENERIC_016_TheGuideShowsTheSnippetsOfTheClientSetup(t *testing.T) {
	h := setupServer(t, "https://quader.example.com", true)
	g := guideOf(t, get(h, "/api/v1/projects/it/repositories/files/guide?client=curl"))
	var setup gen.ClientSetup
	w := get(h, "/api/v1/projects/it/repositories/files/client-setup?credentials=env&client=curl")
	if err := json.Unmarshal(w.Body.Bytes(), &setup); err != nil || w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if len(setup.Snippets) != 4 || !slices.EqualFunc(g.Snippets, setup.Snippets, snippetsEqual) {
		t.Errorf("guide %+v, setup %+v", g.Snippets, setup.Snippets)
	}
	if g.RegistryUrl != "https://quader.example.com/files/it/files/" || g.Format != "generic" || g.Class != gen.GuideClassLocal || g.Credentials != gen.GuideCredentialsEnv {
		t.Errorf("%+v", g)
	}
	want := []string{
		"generic.local.what", "generic.configure", "generic.authenticate", "generic.install", "generic.publish", "generic.maintain", "generic.troubleshooting",
	}
	if !slices.Equal(sectionIDs(g), want) {
		t.Errorf("sections %v", sectionIDs(g))
	}
}

// TestR_API_053_AddressesNeverComeFromTheHostOfTheRequest: without a configured base URL
// both guides answer 503.
func TestR_API_053_AddressesNeverComeFromTheHostOfTheRequest(t *testing.T) {
	h := setupServer(t, "", true)
	for _, p := range []string{"/api/v1/projects/it/repositories/npm-local/guide?client=npm", "/api/v1/formats/npm/guide?class=local&client=npm"} {
		req := httptest.NewRequest("GET", p, nil)
		req.Host = "evil.example"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 503 || strings.Contains(w.Body.String(), "evil.example") {
			t.Errorf("%s: %d %s", p, w.Code, w.Body.String())
		}
	}
}

// TestR_API_053_NoGuideHoldsAToken: no answer, for any class, client and caller, matches
// the shape of a token.
func TestR_API_053_NoGuideHoldsAToken(t *testing.T) {
	shape := regexp.MustCompile(`qdr_(pat|sat|cit)_`)
	for _, h := range []http.Handler{setupServer(t, "https://quader.example.com", true), setupServerAs(t, "https://quader.example.com", false, nil)} {
		for _, p := range []string{"projects/it/repositories/npm-local/guide?", "projects/it/repositories/npm-remote/guide?", "formats/npm/guide?class=virtual&"} {
			for _, client := range []string{"npm", "pnpm", "yarn", "yarn-classic"} {
				w := get(h, "/api/v1/"+p+"client="+client)
				if w.Code != 200 || shape.Match(w.Body.Bytes()) {
					t.Errorf("%s %s: %d", p, client, w.Code)
				}
			}
		}
		for _, p := range []string{"projects/it/repositories/files/guide?client=curl", "formats/generic/guide?class=local&client=curl"} {
			if w := get(h, "/api/v1/"+p); w.Code != 200 || shape.Match(w.Body.Bytes()) {
				t.Errorf("%s: %d", p, w.Code)
			}
		}
	}
}

// TestR_API_053_TheEndpointNoteIsForEndpointsWithRules: the section on exposure rules is
// rendered only for an endpoint with rules, and a section that says nothing is left out.
func TestR_API_053_TheEndpointNoteIsForEndpointsWithRules(t *testing.T) {
	rd, err := readme.New(readme.Options{MaxSourceBytes: 256 << 10})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := formats.Lookup("npm")
	in := guideInput{
		Format: f, Class: formats.Virtual, Client: "npm", TokenEnvVar: "QUADER_TOKEN",
		Data: formats.SetupData{RegistryURL: "https://quader.example.com/api/npm/it/npm-all/", Repository: "npm-all"},
	}
	without, err := renderGuide(rd, in)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(sectionIDs(without), "npm.endpoint") || without.ExposureRules {
		t.Errorf("without rules: %v", sectionIDs(without))
	}
	in.ExposureRules = true
	with, err := renderGuide(rd, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := sectionOf(t, with, "npm.endpoint").Html; !strings.Contains(got, "endpoint_read_only") || !with.ExposureRules {
		t.Errorf("with rules: %s", got)
	}
}

// TestR_API_053_TheFormatsNameTheirClients: the catalog lists npm's four clients in the
// format's order and curl, wget and PowerShell for generic.
func TestR_API_053_TheFormatsNameTheirClients(t *testing.T) {
	w := get(setupServer(t, "https://quader.example.com", true), "/api/v1/formats")
	var out gen.FormatList
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	got := map[string][]string{}
	for _, f := range out.Formats {
		got[f.Name] = []string{}
		for _, c := range f.Clients {
			got[f.Name] = append(got[f.Name], c.Id+"="+c.DisplayName)
		}
	}
	if !slices.Equal(got["npm"], []string{"npm=npm", "pnpm=pnpm", "yarn=Yarn Berry (2 and later)", "yarn-classic=Yarn Classic (1.x)"}) || !slices.Equal(got["generic"], []string{"curl=curl", "wget=wget", "powershell=PowerShell (Invoke-WebRequest)"}) {
		t.Fatalf("%v", got)
	}
}

// TestR_API_053_ALocalGuideNamesAVirtualRepositoryTheReaderMayRead: the guide of a local repository names a virtual repository of its
// project and format that the caller may read, one whose members hold the repository first (GuideData.ProjectVirtual, Q-UI-2194); while
// the caller may read none, the guide names the virtual class; a remote repository's guide names none. Milliseconds, in process.
func TestR_API_053_ALocalGuideNamesAVirtualRepositoryTheReaderMayRead(t *testing.T) {
	const holding, other, class = "<code>it/npm-all</code>, this project", "<code>it/npm-readonly</code>, this project", "a virtual repository of your project"
	for _, c := range []struct {
		reads []string
		repo  string
		want  string
	}{
		{[]string{"it/npm-all", "it/npm-readonly"}, "npm-local", holding},
		{[]string{"it/npm-readonly"}, "npm-local", other},
		{nil, "npm-local", class},
		{[]string{"it/npm-all", "it/npm-readonly"}, "npm-remote", ""},
	} {
		h := setupServerWith(t, "https://quader.example.com", true, authed, func(ps *PackageServices) {
			ps.Decider = packagesDecider{deploy: true, reads: c.reads}
		})
		html := sectionOf(t, guideOf(t, get(h, "/api/v1/projects/it/repositories/"+c.repo+"/guide?client=npm")), "npm.configure").Html
		for _, s := range []string{holding, other, class} {
			if want := s == c.want; strings.Contains(html, s) != want {
				t.Errorf("%s, reads %v: the configure section holds %q: %v, want %v", c.repo, c.reads, s, !want, want)
			}
		}
	}
}
