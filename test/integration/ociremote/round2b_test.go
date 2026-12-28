//go:build integration

package ociremote

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/ocistub"
)

// Phase B of WP8: the remote class through the real /v2/ mount, and the findings of the re-audit.

// scoped is a quader token whose grant reads the repository only for the packages that match: the patterns of include and exclude.
func (e *renv) scoped(name, repo string, include, exclude []string) string {
	e.t.Helper()
	p := e.st.User(name)
	e.st.Policy("p-"+name, []string{"read"}, []string{repo}, p)
	return e.st.Token(p, scope.Scope{Repositories: []scope.Grant{{
		Repositories: []string{"it/" + repo}, Packages: scope.Patterns{Include: include, Exclude: exclude}, Actions: []string{"read"},
	}}})
}

// On a Docker Hub remote `nginx` and `library/nginx` are one image, decided as `library/nginx` (Q-OCI-279): a pattern of a token scope
// written for either spelling matches it, so a grant of one spelling reads the image whichever is typed and an exclusion of one refuses
// it whichever is typed, for an image that is not cached yet and for one that is; so does a scope that names a virtual repository with
// the remote as its member.
//
// Mechanism of R-OCI-025, not a proof of its criteria: it checks the decision of both spellings through the real stack; the criteria are
// the single library/nginx tag item and the quota_header count of a mirror pass.
func TestR_OCI_025_APatternOfEitherSpellingDecidesAnOfficialImage(t *testing.T) {
	e := newEnv(t, options{})
	// The people are made before the replica starts: its policy snapshot holds them from the first request.
	tokens := map[string]string{
		"exclude library/nginx": e.scoped("hubexlib", rHub, []string{"*", "*/*"}, []string{"library/nginx"}),
		"exclude nginx":         e.scoped("hubexshort", rHub, []string{"*", "*/*"}, []string{"nginx"}),
		"grant nginx":           e.scoped("hubshort", rHub, []string{"nginx"}, nil),
		"grant library/*":       e.scoped("hublib", rHub, []string{"library/*"}, nil),
		"grant both":            e.scoped("hubboth", rHub, []string{"nginx", "library/nginx"}, nil),
	}
	// Through a virtual repository of the remote the same scopes name the virtual repository alone.
	const all = "hub-all"
	e.st.Repository(all, "virtual", "oci", "{}")
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m
		WHERE v.key = $1 AND m.key = $2`, all, rHub)
	through := func(name string, include, exclude []string) string {
		p := e.st.User(name)
		e.st.Policy("p-"+name, []string{"read"}, []string{all, rHub}, p)
		return e.st.Token(p, scope.Scope{Repositories: []scope.Grant{{
			Repositories: []string{"it/" + all}, Packages: scope.Patterns{Include: include, Exclude: exclude}, Actions: []string{"read"},
		}}})
	}
	virtual := map[string]string{
		"exclude nginx":   through("allexshort", []string{"*", "*/*"}, []string{"nginx"}),
		"grant nginx":     through("allshort", []string{"nginx"}, nil),
		"grant library/*": through("alllib", []string{"library/*"}, nil),
	}
	rep := e.start(1)[0]
	at, tokensAt := rHub, tokens
	check := func(phase string, whos ...string) {
		t.Helper()
		for _, who := range whos {
			tok := tokensAt[who]
			for _, name := range []string{"nginx", "library/nginx"} {
				for _, path := range []string{"/manifests/1", "/tags/list"} {
					a := e.doAs(rep, tok, "pull", http.MethodGet, at, name+path)
					if want := !strings.HasPrefix(who, "exclude"); (a.Status == 200) != want {
						t.Errorf("%s: %s, %s%s: %d %s, want ok %v", phase, who, name, path, a.Status, a.Body, want)
					}
				}
			}
		}
	}
	refused := []string{"exclude library/nginx", "exclude nginx"}
	check("cold", refused...)
	at, tokensAt = all, virtual
	check("cold, through the virtual repository", "exclude nginx")
	at, tokensAt = rHub, tokens
	if got := e.hub.Counts().ManifestGets("library/nginx", "1"); got != 0 {
		t.Errorf("%d upstream requests for a caller who may not read the image", got)
	}
	granted := []string{"grant nginx", "grant library/*", "grant both"}
	check("cold", granted...)
	// Someone who may read both fills the cache; the same answers hold for the cached copy.
	if a := e.doAs(rep, e.reader, "pull", http.MethodGet, rHub, "library/nginx/manifests/1"); a.Status != 200 {
		t.Fatalf("the reader: %d %s", a.Status, a.Body)
	}
	check("warm", append(refused, granted...)...)
	at, tokensAt = all, virtual
	check("warm, through the virtual repository", "exclude nginx", "grant nginx", "grant library/*")
	if got := e.hub.Counts().ManifestGets("library/nginx", "1"); got != 1 {
		t.Errorf("%d upstream requests, want one", got)
	}
}

// A stood 401 of the revalidation does not mark the image gone: the stored copy keeps being served, and so do the manifests and blobs
// of the image (R2-1, R-REPO-029).
//
// Mechanism of R-OCI-021, not a proof of its criteria: it checks a parser or the shape of one handshake request; the criteria are
// the credential sent to the realm only, the refused foreign realm and the token reuse per replica.
func TestAnImageTheRegistryDeniesOnRevalidationKeepsServingFromTheCache(t *testing.T) {
	e := newEnv(t, options{})
	rep := e.start(1)[0]
	first := e.get(rep, rFast, "acme/a/manifests/1.0")
	if first.Status != 200 {
		t.Fatalf("%d %s", first.Status, first.Body)
	}
	img, _ := e.stub.Image("acme/a", "1.0")
	e.blob(rep, rFast, "acme/a", img.Layers[0].Digest)
	if err := e.stub.SetMode(ocistub.Mode{PrivateRepos: []string{"acme/a"}}); err != nil {
		t.Fatal(err)
	}
	e.stub.RevokeTokens()
	eventually(t, 30*time.Second, "the expired tag to be revalidated against a registry that denies the image", func() bool {
		a := e.get(rep, rFast, "acme/a/manifests/1.0")
		return a.Status == 200 && e.stub.Counts().WithStatus(http.StatusUnauthorized) >= 2
	})
	if a := e.get(rep, rFast, "acme/a/manifests/1.0"); a.Status != 200 || string(a.Body) != string(first.Body) {
		t.Errorf("the stored tag: %d", a.Status)
	}
	if a := e.get(rep, rFast, "acme/a/manifests/"+first.Header.Get("Docker-Content-Digest")); a.Status != 200 {
		t.Errorf("the manifest by digest: %d", a.Status)
	}
	if a := e.get(rep, rFast, "acme/a/blobs/"+img.Layers[0].Digest); a.Status != 200 {
		t.Errorf("the blob: %d %s", a.Status, a.Body)
	}
}
