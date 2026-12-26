package upstream

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/vsx"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_VSX_017_TheStageCredentialJudgesAVSXRemotesCredential: the test of a VS Code extension remote probes the registry's search with
// the remote's credential (formats/vsx.md Q-VSX-109), so against a repository of another Quader, whose api/version is one constant for
// every caller (Q-VSX-110), a wrong token fails the stage Credential with credential_refused and no token with login_required, each with
// the search's request and answer and nothing asked after it; the right token passes, the stage Registry naming what the search lists
// and the version it asks, each request asked once in order; a repository that does not exist fails the stage Format with the format's
// hint; open-vsx.org's anonymous search passes, and a remote whose upstream keys lack the registry's key fails the stage signingKey, which
// offers it for the setting (Q-VSX-9663) (R-VSX-017, R-UI-288). Milliseconds; answers of a few hundred bytes.
func TestR_VSX_017_TheStageCredentialJudgesAVSXRemotesCredential(t *testing.T) {
	const right = "qdr_pat_right"
	key, other := vsxtest.NewKey(5), vsxtest.NewKey(8)
	page := string(vsxtest.Page(0, 7, vsxtest.Object("https://open-vsx.example/", vsxtest.Spec{Namespace: "acme", Name: "one", Version: "1.0.0"}, nil,
		"2026-12-01T10:00:00.250250Z")))
	yaml := vsxtest.Document(vsxtest.Object("https://open-vsx.example/", vsxtest.Spec{Namespace: "redhat", Name: "vscode-yaml", Version: "1.18.0"},
		&key, "2026-12-01T10:00:00.250250Z"))
	var (
		mu    sync.Mutex
		asked []string
	)
	requests := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.RequestURI())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		repo, rel, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		switch {
		case rel == "api/version":
			_, _ = w.Write([]byte(`{"version":"1.5.0"}`))
		case rel == "api/-/search" && r.URL.RawQuery != "size=1":
			http.Error(w, "the probe's query is missing", http.StatusBadRequest)
		case repo == "openvsx" && rel == "api/-/search":
			_, _ = w.Write([]byte(page))
		case repo == "openvsx" && rel == key.Path():
			_, _ = w.Write(key.PEM())
		case repo == "openvsx":
			_, _ = w.Write(yaml)
		case r.Header.Get("Authorization") == "":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"Authentication is required.","code":"credentials_required"}`))
		case r.Header.Get("Authorization") != "Bearer "+right:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"The credential is not valid.","code":"credentials_invalid"}`))
		case repo == "none":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"it/vsx-none does not exist.","code":"repository_not_found"}`))
		case rel == "api/-/search":
			_, _ = w.Write([]byte(page))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write(vsxtest.NotFoundJSON("redhat.vscode-yaml"))
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}, entries: []catalog.Entry{formats.CatalogEntry(vsx.New())}})
	test := func(id int64, path, token string) outbound.TestResult {
		t.Helper()
		mu.Lock()
		asked = nil
		mu.Unlock()
		r := repo(id, "vsx"+path, 1)
		r.Format = "vsx"
		s := settings(srv.URL+"/"+path+"/", repository.AuthNone)
		if token != "" {
			f.seal(id, token)
			s = settings(srv.URL+"/"+path+"/", repository.AuthBearer)
		}
		return f.clients.TestSaved(t.Context(), r, s, "", nil)
	}
	notReached := func(res outbound.TestResult, names ...string) {
		t.Helper()
		for _, n := range names {
			if s := stageOf(t, res, n); s.State != outbound.StageNotReached {
				t.Errorf("the stage %s after the failed one: %+v, want not reached", n, s)
			}
		}
	}
	search := srv.URL + "/quader/api/-/search"

	for _, c := range []struct {
		id                  int64
		name, token, reason string
	}{
		{700, "a wrong token", "qdr_pat_" + "wrong", ReasonCredentialRefused},
		{701, "no token", "", ReasonLoginRequired},
	} {
		res := test(c.id, "quader", c.token)
		st := wantFailure(t, res, StageCredential, c.reason)
		if st.Exchange == nil || st.Exchange.URL != search+"?size=1" || st.Exchange.Status != http.StatusUnauthorized ||
			!strings.Contains(st.Detail, search) {
			t.Errorf("%s: the stage Credential %+v, want the search's request and answer", c.name, st)
		}
		notReached(res, StageFormat, vsx.StageRegistry, vsx.StageExtension, vsx.StageSigningKey)
		if !slices.Equal(requests(), []string{"/quader/api/-/search?size=1"}) {
			t.Errorf("%s: asked %v, want the search alone", c.name, requests())
		}
	}

	res := test(702, "quader", right)
	wantPassed(t, res)
	if reg := stageOf(t, res, vsx.StageRegistry); factOf(reg, "extensionsListed") != "7" || factOf(reg, "registryVersion") != "1.5.0" ||
		factOf(reg, "request") != "GET "+srv.URL+"/quader/api/version" {
		t.Errorf("the stage Registry %+v, want the search's 7 extensions and the version it asks", reg)
	}
	if want := []string{"/quader/api/-/search?size=1", "/quader/api/version", "/quader/api/redhat/vscode-yaml", "/quader/api/acme/one"}; !slices.Equal(requests(), want) {
		t.Errorf("asked %v, want %v: each once, in order", requests(), want)
	}

	res = test(703, "none", right)
	if st := wantFailure(t, res, StageFormat, vsx.HintRegistryAbsent); stageOf(t, res, StageCredential).State != outbound.StagePassed ||
		!strings.Contains(st.Detail, "does not exist") {
		t.Errorf("a repository that does not exist: %+v", st)
	}
	notReached(res, vsx.StageRegistry, vsx.StageExtension, vsx.StageSigningKey)

	res = test(704, "openvsx", "")
	wantPassed(t, res)
	if c := stageOf(t, res, StageCredential); factOf(c, "credential") != repository.AuthNone {
		t.Errorf("open-vsx.org's stage Credential %+v, want passed without a credential", c)
	}
	if e := stageOf(t, res, vsx.StageExtension); factOf(e, "latest") != "1.18.0" {
		t.Errorf("the stage Extension %+v, want redhat.vscode-yaml at 1.18.0", e)
	}

	r := repo(705, "vsxpinned", 1)
	r.Format, r.Config = "vsx", fmt.Appendf(nil, `{"vsx":{"upstreamKeys":%q}}`, other.PEM())
	res = f.clients.TestSaved(t.Context(), r, settings(srv.URL+"/openvsx/", repository.AuthNone), "", nil)
	if st := wantFailure(t, res, vsx.StageSigningKey, vsx.ReasonKeyUntrusted); st.Offer == nil || st.Offer.Setting != "/vsx/upstreamKeys" ||
		!strings.Contains(st.Offer.Value, string(key.PEM())) || factOf(st, "request") != "GET "+srv.URL+"/openvsx/"+key.Path() {
		t.Errorf("a key outside the upstream keys: %+v, want the registry's key offered", st)
	}
}
