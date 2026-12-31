package engine

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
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

// anonAnswer is what an anonymous caller sees of one answer, and what its request cost the main installation.
type anonAnswer struct {
	Code                          int
	Header                        http.Header
	Body                          string
	Checks, Conditional, Forwards int
}

// askFrom sends one anonymous request from the client address and waits for what it started. The repository's name in the answer is
// replaced, so that the answers for two repositories compare.
func (p *pkgHarness) askFrom(addr, method, path string) anonAnswer {
	p.t.Helper()
	repo, m := pkgRepoOf(path), p.mark()
	w := p.doFrom(addr, method, path, nil)
	p.e.wg.Wait()
	a := anonAnswer{Code: w.Code, Header: http.Header{}, Body: strings.ReplaceAll(w.Body.String(), repo, "<repo>")}
	for k, vs := range w.Header() {
		for _, v := range vs {
			a.Header.Add(k, strings.ReplaceAll(v, repo, "<repo>"))
		}
	}
	a.Checks, a.Conditional, a.Forwards = p.cost(m)
	return a
}

// TestR_BAS_022_AnAnonymousCallerLearnsNothingOfWhatAnotherAddressAsked: what an anonymous caller is answered on a repository it may
// not read, and what its requests cost, depend on the requests of its own address alone (R-BAS-019, Q-BAS-560): a repository another
// address asked for answers it as one nobody asked for does, at its first request and at every later one. An IPv6 /64 is one
// address, as the limits count it.
func TestR_BAS_022_AnAnonymousCallerLearnsNothingOfWhatAnotherAddressAsked(t *testing.T) {
	const asked, unasked = pkgRepo, "web/other"
	const a, b = "198.51.100.1", "198.51.100.2"
	paths := []struct{ name, method, path string }{
		{"a path without an image's name", http.MethodGet, "/v2/<repo>/manifests/1"},
		{"a tag by HEAD", http.MethodHead, "/v2/<repo>/team/app/manifests/1"},
		{"a tag by GET", http.MethodGet, "/v2/<repo>/team/app/manifests/1"},
		{"a file", http.MethodGet, "/files/<repo>/tools/app.bin"},
	}
	of := func(path, repo string) string { return strings.ReplaceAll(path, "<repo>", repo) }
	for _, first := range paths {
		t.Run("first "+first.name, func(t *testing.T) {
			p := newPkgHarness(t, options{})
			for _, c := range paths {
				p.askFrom(a, c.method, of(c.path, asked))
			}
			// The first request of an address differs from its later ones, so each path is the first once.
			order := []struct{ name, method, path string }{first}
			order = append(order, paths...)
			for i, c := range order {
				got, want := p.askFrom(b, c.method, of(c.path, asked)), p.askFrom(b, c.method, of(c.path, unasked))
				if !reflect.DeepEqual(got, want) {
					t.Errorf("request %d, %s: the repository another address asked for answered\n%+v\nand the one nobody asked for\n%+v", i, c.name, got, want)
				}
				if want.Code != http.StatusUnauthorized {
					t.Fatalf("request %d, %s: %d, want 401", i, c.name, want.Code)
				}
				if n := got.Checks + got.Conditional + got.Forwards; i > 0 && n != 0 {
					t.Errorf("request %d, %s: a later request of the address cost %d requests, want none", i, c.name, n)
				}
			}
		})
	}
	t.Run("an IPv6 /64 is one address", func(t *testing.T) {
		p := newPkgHarness(t, options{})
		tag := of(paths[1].path, asked)
		p.askFrom("2001:db8:1:1::1", http.MethodHead, tag)
		if got := p.askFrom("2001:db8:1:1::2", http.MethodHead, tag); got.Code != http.StatusUnauthorized || got.Checks+got.Forwards != 0 {
			t.Errorf("another address of the /64: %+v, want the kept refusal", got)
		}
		if got := p.askFrom("2001:db8:1:2::1", http.MethodHead, tag); got.Code != http.StatusUnauthorized || got.Checks != 1 || got.Forwards != 1 {
			t.Errorf("an address of another /64: %+v, want one forward and one check", got)
		}
	})
}

// TestR_BAS_025_AnAnonymousRefusalMarksItsPathForItsOwnAddressAlone: the mark that keeps a refused path out of the collapse for a
// minute (Q-BAS-125) is the address's own for an anonymous caller: two requests of another address at once for a path that was refused
// share one fetch, as they do for a path nobody asked for, and those of the refused address go side by side.
func TestR_BAS_025_AnAnonymousRefusalMarksItsPathForItsOwnAddressAlone(t *testing.T) {
	const a, b = "198.51.100.1", "198.51.100.2"
	// atOnce is how many forwards two requests at once from the address send while the main installation holds its answers.
	atOnce := func(t *testing.T, addr, repo string) (forwards int) {
		synctest.Test(t, func(t *testing.T) {
			p := newPkgHarness(t, options{})
			p.askFrom(a, http.MethodGet, "/v2/"+pkgRepo+"/team/app/manifests/1")
			// The refusal kept for the address would answer it without a request: its period ends, the mark's minute does not.
			p.e.answers.DropAll()
			answer, viaSite := make(chan struct{}), p.main.doFn
			p.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
				<-answer
				return viaSite(f)
			}
			m := p.mark()
			var both sync.WaitGroup
			for range 2 {
				both.Go(func() { p.doFrom(addr, http.MethodGet, "/v2/"+repo+"/team/app/manifests/1", nil) })
			}
			synctest.Wait()
			_, _, forwards = p.cost(m)
			close(answer)
			both.Wait()
			p.e.wg.Wait()
		})
		return forwards
	}
	for _, c := range []struct {
		name, addr, repo string
		want             int
	}{
		{"another address, the refused path", b, pkgRepo, 1},
		{"another address, a path nobody asked for", b, "web/other", 1},
		{"the refused address, its path", a, pkgRepo, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := atOnce(t, c.addr, c.repo); got != c.want {
				t.Errorf("two requests at once sent %d forwards, want %d", got, c.want)
			}
		})
	}
}

// TestR_BAS_020_WhatTheAnonymousCallerReadsIsSharedByEveryAddress: what the anonymous caller may read is one answer for every address
// (R-BAS-019): an address that asks for the first time is served from the cache without a request, and in the last fifth of the
// answers' period requests from several addresses renew the answer by one check.
func TestR_BAS_020_WhatTheAnonymousCallerReadsIsSharedByEveryAddress(t *testing.T) {
	p := newPkgHarness(t, options{})
	blob := p.site.blob("team/app", "s", 16)
	p.site.anon = &pkgReader{id: "anon", read: iface.ReadFull}
	if got := p.askFrom("198.51.100.1", http.MethodGet, blob); got.Code != http.StatusOK {
		t.Fatalf("the first address: %+v", got)
	}
	if got := p.askFrom("198.51.100.2", http.MethodGet, blob); got.Code != http.StatusOK || got.Checks+got.Conditional+got.Forwards != 0 {
		t.Fatalf("the second address: %+v, want the cached bytes without a request", got)
	}

	p.clock.advance(p.cfg.Bastion.Answers.Period / 5 * 4)
	answerCheck := make(chan struct{})
	viaSite := p.main.checkFn
	p.main.checkFn = func(r iface.CheckRequest) (iface.CheckAnswer, error) {
		<-answerCheck
		return viaSite(r)
	}
	m := p.mark()
	for _, addr := range []string{"198.51.100.1", "198.51.100.2", "2001:db8::1"} {
		if w := p.doFrom(addr, http.MethodGet, blob, nil); w.Code != http.StatusOK {
			t.Errorf("%s in the last fifth of the period: %d", addr, w.Code)
		}
	}
	close(answerCheck)
	p.e.wg.Wait()
	p.wantCost(t, "three addresses in the last fifth of the period", m, 1, 0, 0)
}

// TestR_BAS_022_ANarrowedRepositoryRefusesEveryAddress: a refusal is kept for the address it was given to, and yet no address is served
// what the anonymous callers shared before it: the check that finds a repository narrowed ends their answers on it, those on a
// path and the copies of a document alike; and a grants entry of the feed ends the kept refusals of every address at once.
func TestR_BAS_022_ANarrowedRepositoryRefusesEveryAddress(t *testing.T) {
	const a, b = "198.51.100.1", "198.51.100.2"
	narrow := func(p *pkgHarness) {
		p.site.mu.Lock()
		p.site.anon = &pkgReader{id: "anon", read: iface.ReadNone}
		p.site.mu.Unlock()
	}
	for _, read := range []iface.Read{iface.ReadFull, iface.ReadPartial} {
		t.Run("a check that finds it narrowed, "+string(read)+" before", func(t *testing.T) {
			p := newPkgHarness(t, options{})
			blob, tag, other := p.site.blob("team/app", "n", 16), p.site.tag("team/app", "1"), p.site.tag("team/app", "2")
			p.site.anon = &pkgReader{id: "anon", read: read}
			p.read(t, blob, p.full) // the anonymous caller's read is then a conditional request, whose 304 keeps an answer on the path
			for _, path := range []string{blob, tag} {
				for range 2 {
					if got := p.askFrom(b, http.MethodGet, path); got.Code != http.StatusOK {
						t.Fatalf("%s before: %+v", path, got)
					}
				}
			}
			narrow(p)
			p.clock.advance(time.Second)
			if got := p.askFrom(a, http.MethodGet, other); got.Code != http.StatusUnauthorized && read == iface.ReadPartial {
				t.Fatalf("an uncached path once narrowed: %+v", got)
			}
			// The check of the last fifth of the period, or of the refusal above, answers none.
			ans, err := p.site.checkFn(iface.CheckRequest{Repository: pkgRepo})
			if err != nil {
				t.Fatal(err)
			}
			p.e.recordCheck(t.Context(), credential{anonymous: true, key: anonymousKey}, pkgRepo, a, checkResult{answer: ans, sentAt: p.clock.now()})
			for _, path := range []string{blob, tag} {
				if got := p.askFrom(b, http.MethodGet, path); got.Code != http.StatusUnauthorized {
					t.Errorf("%s was served to another address after the check: %+v", path, got)
				}
			}
		})
	}
	t.Run("a grants entry ends the refusals of two addresses", func(t *testing.T) {
		p := newPkgHarness(t, options{})
		tag := p.site.tag("team/app", "1")
		for _, addr := range []string{a, b} {
			p.askFrom(addr, http.MethodHead, tag)
			if got := p.askFrom(addr, http.MethodHead, tag); got.Checks+got.Forwards != 0 {
				t.Fatalf("%s: the refusal is not kept: %+v", addr, got)
			}
		}
		p.site.mu.Lock()
		p.site.anon = &pkgReader{id: "anon", read: iface.ReadFull}
		p.site.mu.Unlock()
		p.clock.advance(time.Second)
		p.feed.Record(iface.FeedEntry{ID: "g1", Kind: iface.FeedGrants}, p.clock.now())
		p.clock.advance(answersSkew)
		for _, addr := range []string{a, b} {
			if got := p.askFrom(addr, http.MethodHead, tag); got.Code != http.StatusOK {
				t.Errorf("%s after the grants entry: %+v", addr, got)
			}
		}
	})
}
