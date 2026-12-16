//go:build integration

package ocivirtual

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// mirrorHost is a host the further endpoint mirror binds to the virtual repository docker, with cache fill (R-OCI-029, R-EP-007, R-EP-019).
const mirrorHost = "mirror.quader.test"

// TestR_OCI_029_AVirtualRepositoryIsAMirrorOfItsMembers: the requests of the three clients that send an image name without a repository
// prefix, or with a scope of their own, reach the virtual repository docker (docker-local, then hub-a, a stub that serves Docker Hub's
// names) and are answered by hub-a with the stub's manifest of library/app:1.
//
//   - A Docker Engine with registry-mirrors names the host bound to the repository: GET /v2/library/app/manifests/1, a challenge whose
//     scope names the image without a prefix, the token from the host's own token service.
//   - containerd with a hosts.toml whose host carries the path /v2/<project>/docker and override_path asks the token service for the scope
//     of the image as the reference names it (repository:library/app:pull, which names no repository here and grants nothing) beside the
//     challenge's, in the password grant's POST (core/remotes/docker of containerd 2.4.2: ContextWithRepositoryScope, GetTokenScopes,
//     FetchTokenWithOAuth).
//   - Podman with a mirror whose location is <host>/<project>/docker rewrites the reference to the mirror's and takes its scope and its
//     credential from that reference (newPullClient of go.podman.io/image v5.42.0): the requests of a pull by the full name.
//
// One stack, one stub image of a few kilobytes, about 4 s.
func TestR_OCI_029_AVirtualRepositoryIsAMirrorOfItsMembers(t *testing.T) {
	e := newEnv(t, options{endpoints: `{"mirror":{"listen":"127.0.0.1:0","base_url":"http://` + mirrorHost + `","surface":["packages"],` +
		`"exposure":"all","cache_fill":true,"auth":{"token_types":["pat","sat"],"bound_tokens_only":false},` +
		`"host_roots":{"` + mirrorHost + `":"` + testenv.DefaultProject + `/` + rVirtual + `"}}}`})
	want, ok := e.stubA.Digest("library/app", "1")
	if !ok {
		t.Fatal("the stub has no library/app:1")
	}
	served := func(how string, a testenv.Answer) {
		t.Helper()
		if a.Status != http.StatusOK || a.Header.Get("Docker-Content-Digest") != want || a.Header.Get("Quader-Resolved-From") != rHubA {
			t.Fatalf("%s: %d, digest %q from %q, want 200, %s from %s: %s", how, a.Status, a.Header.Get("Docker-Content-Digest"),
				a.Header.Get("Quader-Resolved-From"), want, rHubA, a.Body)
		}
	}
	challengeOf := func(how string, a testenv.Answer, scope string) url.Values {
		t.Helper()
		h := a.Header.Get("WWW-Authenticate")
		if a.Status != http.StatusUnauthorized || !strings.Contains(h, `scope="`+scope+`"`) {
			t.Fatalf("%s without a credential: %d %q, want 401 with the scope %s", how, a.Status, h, scope)
		}
		out := url.Values{}
		for _, p := range strings.Split(strings.TrimPrefix(h, "Bearer "), ",") {
			if k, v, ok := strings.Cut(p, "="); ok {
				out.Set(k, strings.Trim(v, `"`))
			}
		}
		return out
	}

	t.Run("a Docker Engine's mirror on the host bound to the virtual repository", func(t *testing.T) {
		e := e.at(t)
		mirror := e.rep.Addr("mirror")
		const path = "/v2/library/app/manifests/1"
		c := challengeOf("the bound host", e.st.DoAt(mirror, mirrorHost, http.MethodGet, path, "", nil), "repository:library/app:pull")
		q := url.Values{"scope": {c.Get("scope")}, "service": {c.Get("service")}}
		a := e.st.DoAt(mirror, mirrorHost, http.MethodGet, "/v2/_token?"+q.Encode(), e.reader, nil)
		var tok struct {
			Token string `json:"token"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil || tok.Token == "" {
			t.Fatalf("the bound host's token service: %d %s", a.Status, a.Body)
		}
		served("the manifest on the bound host", e.st.DoAt(mirror, mirrorHost, http.MethodGet, path, tok.Token, nil, "Accept", manifestTypes))
	})

	t.Run("containerd's mirror with a path and override_path", func(t *testing.T) {
		e := e.at(t)
		path := "/v2/" + testenv.DefaultProject + "/" + rVirtual + "/library/app/manifests/1"
		full := "repository:" + testenv.DefaultProject + "/" + rVirtual + "/library/app:pull"
		c := challengeOf("the path", e.st.Do(e.rep, http.MethodGet, path, "", nil), full)
		form := url.Values{
			"scope": {"repository:library/app:pull " + full}, "service": {c.Get("service")}, "client_id": {"containerd-client"},
			"grant_type": {"password"}, "username": {"quader"}, "password": {e.reader},
		}
		a := e.st.Do(e.rep, http.MethodPost, "/v2/_token", "", form.Encode(), "Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		var tok struct {
			AccessToken string `json:"access_token"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil || tok.AccessToken == "" {
			t.Fatalf("the password grant with containerd's two scopes: %d %s", a.Status, a.Body)
		}
		served("the manifest by the path", e.st.Do(e.rep, http.MethodGet, path, tok.AccessToken, nil, "Accept", manifestTypes))
	})

	t.Run("Podman's mirror with a location that carries the path", func(t *testing.T) {
		e := e.at(t)
		served("the manifest by the mirror's reference", e.get(rVirtual, "library/app/manifests/1"))
	})
}
