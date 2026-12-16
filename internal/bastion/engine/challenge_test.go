package engine

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// The anonymous caller's challenge at the Bastion (bastion.md R-BAS-019, R-BAS-022, Q-BAS-560): the 401 of a request sent without a
// credential is followed by one check of the anonymous subject, whose shape none answers every later anonymous request of the
// repository with the challenge, without a request. Over the double of packages_test.go; payloads are bytes.

const registryChallengeOfTheBastion = `Bearer realm="https://packages.example.com/v2/_token",service="packages.example.com"`

// appScope is the scope a read of the image team/app of the double's repository needs, which the challenge names (Q-BAS-564).
const appScope = `,scope="repository:` + pkgRepo + `/team/app:pull"`

// wantChallenge fails unless the answer is the Bastion's own registry challenge with the scope, "" or appScope.
func wantChallenge(t *testing.T, what string, w *httptest.ResponseRecorder, scope string) {
	t.Helper()
	if w.Code != http.StatusUnauthorized || w.Header().Get("Www-Authenticate") != registryChallengeOfTheBastion+scope {
		t.Fatalf("%s: %d %v, want 401 with the Bastion's challenge", what, w.Code, w.Header())
	}
}

// dockerPull is a pull of Docker 29 through its containerd image store as measured on 2026-11-23 (developer/bastion.md): the
// version check and the HEAD of the tag without a credential, the token by POST with the Quader token as the form's password, the
// HEAD of the tag with the registry token, then the blobs.
func (p *pkgHarness) dockerPull(t *testing.T, tag string, blobs []string, reg string) {
	t.Helper()
	wantChallenge(t, "the version check", p.get("/v2/"), "")
	w := p.do(http.MethodHead, tag, nil)
	wantChallenge(t, "the HEAD of the tag without a credential", w, appScope)
	form := "grant_type=password&username=alice&password=" + url.QueryEscape(p.full) +
		"&service=packages.example.com&scope=repository%3Aweb%2Fdocker%2Fteam%2Fapp%3Apull"
	w = p.do(http.MethodPost, "/v2/_token", strings.NewReader(form), "Content-Type", "application/x-www-form-urlencoded")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), reg) {
		t.Fatalf("the token: %d %s", w.Code, w.Body)
	}
	if w := p.do(http.MethodHead, tag, nil, "Authorization", bearer(reg)); w.Code != http.StatusOK {
		t.Fatalf("the HEAD of the tag with the registry token: %d", w.Code)
	}
	for _, b := range blobs {
		p.read(t, b, reg)
	}
	p.e.wg.Wait()
}

// TestR_BAS_085_AWarmDockerPullCostsTheTokenAndTheFirstReadOfItsRegistryToken: a warm Docker pull of a private image with a new
// registry token costs the main installation two requests, the token and the first read of the new token, where it cost three while
// the HEAD of the tag without a credential was forwarded on every pull (Q-BAS-560). The token request is forwarded once, with its form,
// and nothing precedes it.
func TestR_BAS_085_AWarmDockerPullCostsTheTokenAndTheFirstReadOfItsRegistryToken(t *testing.T) {
	p := newPkgHarness(t, options{})
	tag := p.site.tag("team/app", "1")
	blobs := []string{p.site.blob("team/app", "c", 16), p.site.blob("team/app", "l", 32)}
	var issued []string
	viaSite := p.main.doFn
	p.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if f.Request.URL.Path != "/v2/_token" {
			return viaSite(f)
		}
		tok := issued[len(issued)-1]
		return resp(http.StatusOK, marking(iface.ClassPass, "", "", tokenSubject("full", nil)), http.Header{"Content-Type": {"application/json"}},
			`{"token":"`+tok+`","access_token":"`+tok+`","expires_in":300}`), nil
	}
	onePull := func() int {
		issued = append(issued, p.registryReader(t, "qt-docker", pull("team/app")))
		m := p.mark()
		p.dockerPull(t, tag, blobs, issued[len(issued)-1])
		return m
	}

	onePull() // cold: fills the tag and the blobs, and learns the anonymous caller's shape on the repository
	p.clock.advance(time.Second)
	m := onePull()
	got := p.main.requests()[m:]
	if len(got) != 2 {
		for _, r := range got {
			t.Logf("%s %s %s", r.Kind, r.Method, r.Target)
		}
		t.Fatalf("a warm pull cost %d requests at the main installation, want 2: the token and the first read of the registry token", len(got))
	}
	if got[0].Method != http.MethodPost || got[0].Target != "/v2/_token" || !strings.Contains(string(got[0].Body), "password=") {
		t.Fatalf("the first request was %s %s, want the token request with its form", got[0].Method, got[0].Target)
	}
	if got[1].Kind == mainclient.KindCheck || got[1].Header.Get("Authorization") != bearer(issued[1]) {
		t.Fatalf("the second request was a %s with %q, want the registry token's first read", got[1].Kind, got[1].Header.Get("Authorization"))
	}
}

// TestR_BAS_022_TheAnonymousChallengeIsTheBastionsAfterTheFirst: the first request without a credential on a repository the
// anonymous caller may not read costs the forward and one check; every later one, by HEAD or GET, on any path of the repository and
// with the Bastion's anonymous registry token alike, is the Bastion's challenge without a request, until a grants entry or the
// answers' period ends the answer. A level raised meanwhile reaches the Bastion within the period, as every widening does (R-BAS-020).
func TestR_BAS_022_TheAnonymousChallengeIsTheBastionsAfterTheFirst(t *testing.T) {
	p := newPkgHarness(t, options{})
	tag, blob := p.site.tag("team/app", "1"), p.site.blob("team/app", "b", 64)
	p.read(t, blob, p.full)

	m := p.mark()
	w := p.do(http.MethodHead, tag, nil)
	wantChallenge(t, "the first HEAD without a credential", w, appScope)
	p.e.wg.Wait()
	p.wantCost(t, "the first request without a credential", m, 1, 0, 1)
	if r := p.main.requests()[m+1]; r.Check == nil || r.Check.Credential != nil || r.Class != mainclient.Anonymous {
		t.Fatalf("the check was not the anonymous caller's: %+v", r)
	}

	w = p.get("/v2/_token?service=packages.example.com")
	anonymousToken := anonymousTokenOf(t, w.Code, w.Header(), w.Body.Bytes())
	m = p.mark()
	for range 3 {
		for _, c := range []struct {
			what, method, path string
			hdr                []string
		}{
			{"a HEAD of the tag", http.MethodHead, tag, nil},
			{"a GET of the tag", http.MethodGet, tag, nil},
			{"a GET of a cached blob", http.MethodGet, blob, nil},
			{"a GET of an uncached path", http.MethodGet, "/v2/" + pkgRepo + "/team/app/manifests/2", nil},
			{"a HEAD with the Bastion's anonymous token", http.MethodHead, tag, []string{"Authorization", bearer(anonymousToken)}},
		} {
			w := p.do(c.method, c.path, nil, c.hdr...)
			wantChallenge(t, c.what, w, appScope)
			if c.method == http.MethodGet {
				if code, detail := registryError(t, w); code != "UNAUTHORIZED" || detail != "credentials_required" {
					t.Fatalf("%s: %s %s", c.what, code, detail)
				}
			}
		}
	}
	p.e.wg.Wait()
	p.wantCost(t, "fifteen requests without a credential after the first", m, 0, 0, 0)

	t.Run("a grants entry ends the answer at once", func(t *testing.T) {
		p.clock.advance(time.Second)
		p.feed.Record(iface.FeedEntry{ID: "g1", Kind: iface.FeedGrants}, p.clock.now())
		// Beyond the skew margin, so the answer the check learns again is not judged by the entry (R-BAS-020 rule 3).
		p.clock.advance(answersSkew)
		m := p.mark()
		w := p.do(http.MethodHead, tag, nil)
		wantChallenge(t, "the HEAD after a grants entry", w, appScope)
		p.e.wg.Wait()
		p.wantCost(t, "the HEAD after a grants entry", m, 1, 0, 1)
	})
	t.Run("a raised level reaches the Bastion within the answers' period", func(t *testing.T) {
		p.site.mu.Lock()
		p.site.anon = &pkgReader{id: "anon", read: iface.ReadFull} // the repository's artifacts are public now: no grants entry
		p.site.mu.Unlock()
		m := p.mark()
		w := p.do(http.MethodHead, tag, nil)
		wantChallenge(t, "the HEAD within the period", w, appScope)
		p.wantCost(t, "the HEAD within the period", m, 0, 0, 0)
		p.clock.advance(p.cfg.Bastion.Answers.Period)
		m = p.mark()
		if w := p.do(http.MethodHead, tag, nil); w.Code != http.StatusOK {
			t.Fatalf("the HEAD after the period: %d", w.Code)
		}
		if c, n, f := p.cost(m); c+n+f == 0 {
			t.Fatal("the HEAD after the period was answered without the main installation")
		}
	})
}

// TestR_BAS_022_AnAnonymousRefusalOfOnePathRefusesNoOtherOfARepositoryItReads: a 401 to the anonymous caller on one path of a
// repository whose artifacts it reads (a wiki route under a wiki level below the artifacts', R-AUTHZ-034) refuses nothing else:
// the check answers the repository's shape, not the path's, so the anonymous caller's next read of an artifact is served.
func TestR_BAS_022_AnAnonymousRefusalOfOnePathRefusesNoOtherOfARepositoryItReads(t *testing.T) {
	p := newPkgHarness(t, options{})
	readme, blob := p.site.blob("team/app", "r", 16), p.site.blob("team/app", "a", 64)
	p.site.anon = &pkgReader{id: "anon", read: iface.ReadPartial}
	p.site.anonRefused[readme] = true

	m := p.mark()
	w := p.get(readme)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("the refused path: %d", w.Code)
	}
	p.e.wg.Wait()
	checks, _, forwards := p.cost(m)
	if w := p.get(blob); w.Code != http.StatusOK || w.Body.Len() != 64 {
		t.Fatalf("an artifact the anonymous caller reads, after a refusal of another path: %d %s", w.Code, w.Body)
	}
	if checks != 1 || forwards != 1 {
		t.Fatalf("the refused path cost %d checks and %d forwards, want one of each", checks, forwards)
	}
}
