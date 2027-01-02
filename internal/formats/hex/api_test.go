package hex

import (
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// apiCall sends a request below api/ as the dispatcher hands it.
func apiCall(t *testing.T, h *formattest.Host, method, p string, body []byte) *formattest.Response {
	t.Helper()
	r, err := h.Serve(context.Background(), method, p, bytes.NewReader(body), false,
		func(r *http.Request) { r.ContentLength = int64(len(body)) }, asAPI(h))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// seeded is a host with the releases given stored.
func seeded(t *testing.T, specs ...hextest.Spec) *formattest.Host {
	t.Helper()
	h := newHost(t)
	for _, s := range specs {
		if err := published(s)(h); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func mapOf(t *testing.T, m etf.Map, key string) etf.Map {
	t.Helper()
	v, _ := m.Get(key)
	out, ok := v.(etf.Map)
	if !ok {
		t.Fatalf("%s is %T: %v", key, v, v)
	}
	return out
}

// TestR_HEX_015_ThePackagesInformationIsWhatMixPrints: the releases newest first with their address and documentation, the metadata and
// the snippets of the newest release that is no pre-release, the retirements with 140 characters of the message, no downloads; a
// release alone with its retirement present as nil; the caller; an anonymous caller 401. Under 0.1 s, four tarballs of about 5 KB.
func TestR_HEX_015_ThePackagesInformationIsWhatMixPrints(t *testing.T) {
	h := seeded(t,
		hextest.Spec{Name: "acme_tiny", Version: "0.1.0", Description: "The old one."},
		hextest.Spec{Name: "acme_tiny", Version: "0.2.0", Description: "The one.", Requirements: []string{"acme_base ~> 1.0 optional"}},
		hextest.Spec{Name: "acme_tiny", Version: "1.0.0-rc.1", Description: "The next one."},
	)
	if err := seedDocs("acme_tiny", "0.2.0", "<h1>docs</h1>")(h); err != nil {
		t.Fatal(err)
	}
	if err := h.FormatData(ID).(*twin).SetRetirement(context.Background(), nil, rows.RetireChange{
		RepoID: h.Ref().ID, Name: "acme_tiny", Version: "0.1.0", Retired: &rows.Retirement{Reason: 2, Message: strings.Repeat("ü", 200)},
	}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"api/packages/acme_tiny", "api/repos/hexpm/packages/acme_tiny"} {
		r := apiCall(t, h, http.MethodGet, p, nil)
		m := term(t, r)
		if r.Code != http.StatusOK || r.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %q", p, r.Code, r.Header().Get("Cache-Control"))
		}
		var versions []string
		releases, _ := m.Get("releases")
		for _, r := range releases.(etf.List) {
			v, _ := r.(etf.Map).Binary("version")
			docs, _ := r.(etf.Map).Get("has_docs")
			at, _ := r.(etf.Map).Binary("inserted_at")
			u, _ := r.(etf.Map).Binary("url")
			if (docs == etf.Atom("true")) != (v == "0.2.0") || len(at) != len(timeLayout) || !strings.HasSuffix(u, "/api/packages/acme_tiny/releases/"+v) {
				t.Errorf("release %v", r)
			}
			versions = append(versions, v)
		}
		if !slices.Equal(versions, []string{"1.0.0-rc.1", "0.2.0", "0.1.0"}) {
			t.Errorf("releases %v", versions)
		}
		if d, _ := mapOf(t, m, "meta").Binary("description"); d != "The one." {
			t.Errorf("description %q", d)
		}
		if s, _ := mapOf(t, m, "configs").Binary("mix.exs"); s != `{:acme_tiny, "~> 0.2.0"}` {
			t.Errorf("mix.exs %q", s)
		}
		if s, _ := mapOf(t, m, "configs").Binary("rebar.config"); s != `{acme_tiny, "0.2.0"}` {
			t.Errorf("rebar.config %q", s)
		}
		ret := mapOf(t, m, "retirements")
		one := mapOf(t, ret, "0.1.0")
		if reason, _ := one.Binary("reason"); len(ret) != 1 || reason != "security" {
			t.Errorf("retirements %v", ret)
		}
		if msg, _ := one.Binary("message"); msg != strings.Repeat("ü", 140) {
			t.Errorf("message of %d bytes", len(msg))
		}
		if len(mapOf(t, m, "downloads")) != 0 {
			t.Error("downloads are not empty")
		}
	}

	m := term(t, apiCall(t, h, http.MethodGet, "api/packages/acme_tiny/releases/0.2.0", nil))
	if v, ok := m.Get("retirement"); !ok || v != etf.Atom("nil") {
		t.Errorf("retirement %v %v, want the atom nil", v, ok)
	}
	base := mapOf(t, mapOf(t, m, "requirements"), "acme_base")
	if q, _ := base.Binary("requirement"); q != "~> 1.0" {
		t.Errorf("requirement %v", base)
	}
	if r := apiCall(t, h, http.MethodGet, "api/packages/acme_tiny/releases/9.0.0", nil); r.Code != http.StatusNotFound {
		t.Errorf("a release not held: %d", r.Code)
	}

	me := term(t, apiCall(t, h, http.MethodGet, "api/users/me", nil))
	name, _ := me.Binary("username")
	mail, _ := me.Binary("email")
	if orgs, _ := me.Get("organizations"); name != "alice" || mail != "alice@example.com" || len(orgs.(etf.List)) != 0 {
		t.Errorf("the caller %v", me)
	}
	anonymous := formattest.NewHost(New(), formattest.HostOptions{Data: newTwin()})
	if r := apiCall(t, anonymous, http.MethodGet, "api/users/me", nil); r.Code != http.StatusUnauthorized || r.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("an anonymous users/me: %d", r.Code)
	}
}

// TestR_HEX_015_AReleaseWithoutAPublicationTimeHasNoDate: a release whose upstream named no publication time (the row's Unix time 0)
// answers inserted_at as nil, which Mix prints as no date, in the package's information and in the release's. Under 0.1 s, one tarball.
func TestR_HEX_015_AReleaseWithoutAPublicationTimeHasNoDate(t *testing.T) {
	h := seeded(t, hextest.Spec{Name: "acme_tiny", Version: "0.1.0"})
	tw := h.FormatData(ID).(*twin)
	tw.releases[tw.find(h.Ref().ID, "acme_tiny", "0.1.0")].at = time.Unix(0, 0)
	releases, _ := term(t, apiCall(t, h, http.MethodGet, "api/packages/acme_tiny", nil)).Get("releases")
	if at, ok := releases.(etf.List)[0].(etf.Map).Get("inserted_at"); !ok || at != etf.Atom("nil") {
		t.Errorf("the package's release inserted_at %v %v, want the atom nil", at, ok)
	}
	if at, ok := term(t, apiCall(t, h, http.MethodGet, "api/packages/acme_tiny/releases/0.1.0", nil)).Get("inserted_at"); !ok || at != etf.Atom("nil") {
		t.Errorf("the release's inserted_at %v %v, want the atom nil", at, ok)
	}
}

// TestR_HEX_015_TheSnippetsNameTheApplicationAsAnAtom: an application named like the package is not named beside it, one of another name is,
// in quotes where Elixir or Erlang needs them, and a row's app that is no application's name is left out. Microseconds.
func TestR_HEX_015_TheSnippetsNameTheApplicationAsAnAtom(t *testing.T) {
	const plainMix, plainRebar = `{:acme_tiny, "~> 0.1.0"}`, `{acme_tiny, "0.1.0"}`
	for _, c := range []struct{ app, mix, rebar string }{
		{"", plainMix, plainRebar},
		{"acme_tiny", plainMix, plainRebar},
		{"tinyApp", `{:tinyApp, "~> 0.1.0", hex: :acme_tiny}`, `{tinyApp, "0.1.0", {pkg, acme_tiny}}`},
		{"TinyApp", `{:"TinyApp", "~> 0.1.0", hex: :acme_tiny}`, `{'TinyApp', "0.1.0", {pkg, acme_tiny}}`},
		{"tiny-app", `{:"tiny-app", "~> 0.1.0", hex: :acme_tiny}`, `{'tiny-app', "0.1.0", {pkg, acme_tiny}}`},
		{"tiny app", plainMix, plainRebar},
	} {
		d := rows.Detail{Version: "0.1.0", Meta: rows.Meta{App: c.app}}
		m := configs("acme_tiny", d)
		if s, _ := m.Binary("mix.exs"); s != c.mix {
			t.Errorf("app %q: mix.exs %s, want %s", c.app, s, c.mix)
		}
		if s, _ := m.Binary("rebar.config"); s != c.rebar {
			t.Errorf("app %q: rebar.config %s, want %s", c.app, s, c.rebar)
		}
	}
}

// TestR_HEX_015_EveryReleasesInformationIsAnswered: a dependency a release names twice stands once in its information, the first, and a path
// that ends before the release's version is no path of the API. Under 0.1 s, one tarball of about 5 KB.
func TestR_HEX_015_EveryReleasesInformationIsAnswered(t *testing.T) {
	h := seeded(t, hextest.Spec{Name: "acme_tiny", Version: "0.1.0", Requirements: []string{"acme_base ~> 1.0"}})
	tw := h.FormatData(ID).(*twin)
	r := &tw.releases[tw.find(h.Ref().ID, "acme_tiny", "0.1.0")]
	r.Requirements = append(r.Requirements, rows.Requirement{Name: "acme_base", Requirement: "~> 2.0"})
	deps := mapOf(t, term(t, apiCall(t, h, http.MethodGet, "api/packages/acme_tiny/releases/0.1.0", nil)), "requirements")
	if q, _ := mapOf(t, deps, "acme_base").Binary("requirement"); len(deps) != 1 || q != "~> 1.0" {
		t.Errorf("requirements %v, want acme_base ~> 1.0 alone", deps)
	}
	for _, p := range []string{"packages/acme_tiny/releases", "packages/acme_tiny/releases/", "packages/acme_tiny/other"} {
		if l := parseAPI(p); l.kind == kindAPIRelease || l.version != "" {
			t.Errorf("%s reads as %+v", p, l)
		}
	}
}

// TestR_HEX_014_ARetirementsBodyIsHeldToHexsRules: the reason is one of Hex's five and the message 3 to 140 characters or none, each
// refusal 422 with its field; a body that is no map 400, one past 64 KiB 413 with its bound; a release the repository does not hold
// 404. Under 0.1 s.
func TestR_HEX_014_ARetirementsBodyIsHeldToHexsRules(t *testing.T) {
	h := seeded(t, hextest.Spec{Name: "acme_tiny", Version: "0.1.0"})
	at := "api/packages/acme_tiny/releases/0.1.0/retire"
	encode := func(v etf.Term) []byte {
		t.Helper()
		b, err := etf.Encode(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	cases := []struct {
		name, path string
		body       []byte
		status     int
		field      string
	}{
		{"no reason", at, encode(etf.Map{{Key: "message", Value: "a text"}}), 422, "reason"},
		{"another reason", at, retireBody("bored", "a text"), 422, "reason"},
		{"a message of 2 characters", at, retireBody("other", "ab"), 422, "message"},
		{"a message of 141 characters", at, retireBody("other", strings.Repeat("ü", 141)), 422, "message"},
		{"a message that is a number", at, encode(etf.Map{{Key: "reason", Value: "other"}, {Key: "message", Value: 7}}), 422, "message"},
		{"a list", at, encode(etf.List{"other"}), 400, ""},
		{"no term", at, []byte(`{"reason":"other"}`), 400, ""},
		{"no body", at, nil, 400, ""},
		{"a body past 64 KiB", at, make([]byte, 64<<10+1), 413, ""},
		{"a release not held", "api/packages/acme_tiny/releases/9.0.0/retire", retireBody("other", "a text"), 404, ""},
		{"140 characters", at, retireBody("invalid", strings.Repeat("ü", 140)), 204, ""},
		{"no message", at, encode(etf.Map{{Key: "reason", Value: "renamed"}}), 204, ""},
	}
	for _, c := range cases {
		r := apiCall(t, h, http.MethodPost, c.path, c.body)
		if r.Code != c.status {
			t.Errorf("%s: %d %q, want %d", c.name, r.Code, r.Body.String(), c.status)
			continue
		}
		if c.field != "" {
			if s, _ := mapOf(t, term(t, r), "errors").Binary(c.field); s == "" {
				t.Errorf("%s: %v names no %s", c.name, term(t, r), c.field)
			}
		}
	}
	if _, err := readTerm(bytes.NewReader(make([]byte, 64<<10+1))); !isBound(err, errs.BoundHexTermBytes) {
		t.Errorf("the bound of a long body: %v", err)
	}
}

func isBound(err error, key errs.BoundKey) bool {
	b, ok := errs.BoundOf(err)
	return ok && b.Key == key
}

// TestR_HEX_014_TheYankAndTheRetirementAreOneText: a retirement's text for the platform reads back as the same reason and message, any
// other text is the reason other with it as the message; Package carries 140 characters of it.
func TestR_HEX_014_TheYankAndTheRetirementAreOneText(t *testing.T) {
	cases := []struct {
		text    string
		reason  registry.RetirementReason
		message string
	}{
		{"", registry.RetiredOther, ""},
		{"a broken build", registry.RetiredOther, "a broken build"},
		{"security: CVE-2026-1", registry.RetiredSecurity, "CVE-2026-1"},
		{"renamed: use acme_next: it is better", registry.RetiredRenamed, "use acme_next: it is better"},
		{"security:", registry.RetiredOther, "security:"},
		{"other: a text", registry.RetiredOther, "other: a text"},
		{"note: a text", registry.RetiredOther, "note: a text"},
	}
	for _, c := range cases {
		r := retirementOf(c.text)
		if r.Reason != int32(c.reason) || r.Message != c.message || yankText(r) != c.text {
			t.Errorf("%q reads as %+v and back as %q", c.text, r, yankText(r))
		}
	}
	if got := yankText(rows.Retirement{Reason: int32(registry.RetiredInvalid)}); got != "invalid" {
		t.Errorf("a reason without a message is %q", got)
	}
	long := rows.Retirement{Message: strings.Repeat("ü", 512)}
	if got := releaseOf(rows.Served{Retired: &long}).Retired.Message; got != strings.Repeat("ü", 140) {
		t.Errorf("Package's message is %d bytes", len(got))
	}
}

// TestR_HEX_013_ARefusedDocumentationNamesWhy: a body that is no gzipped tar and an entry that leaves its directory are 422 with the
// field docs, documentation of a release that is not there 404; a publish names the documentation and the release's page. Under 0.1 s.
func TestR_HEX_013_ARefusedDocumentationNamesWhy(t *testing.T) {
	h := seeded(t, hextest.Spec{Name: "acme_tiny", Version: "0.1.0"})
	at := "api/packages/acme_tiny/releases/0.1.0/docs"
	for name, body := range map[string][]byte{
		"an empty body": nil, "a text": []byte("<h1>docs</h1>"), "a plain tar": hextest.Build(hextest.Spec{Name: "acme_tiny", Version: "0.1.0"}),
		"an entry outside": hextest.Docs([2]string{"../index.html", "x"}),
	} {
		r := apiCall(t, h, http.MethodPost, at, body)
		if s, _ := mapOf(t, term(t, r), "errors").Binary("docs"); r.Code != http.StatusUnprocessableEntity || s == "" {
			t.Errorf("%s: %d %v", name, r.Code, term(t, r))
		}
	}
	docs := hextest.Docs([2]string{"index.html", "<h1>docs</h1>"})
	if r := apiCall(t, h, http.MethodPost, "api/packages/acme_tiny/releases/9.0.0/docs", docs); r.Code != http.StatusNotFound {
		t.Errorf("a release not held: %d", r.Code)
	}
	r := apiCall(t, h, http.MethodPost, at, docs)
	if u, _ := term(t, r).Binary("url"); r.Code != http.StatusCreated || !strings.HasSuffix(u, "/docs/acme_tiny-0.1.0.tar.gz") ||
		r.Header().Get("Location") == "" {
		t.Errorf("the publish: %d %q, Location %q", r.Code, u, r.Header().Get("Location"))
	}
}
