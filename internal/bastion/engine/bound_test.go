package engine

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// A Bastion serves what the main installation serves at the root of a bound host (bastion.md R-BAS-057, Q-BAS-563): the
// handshake names the bound repository and its format, and the Bastion reads the format's declared paths and, for a format
// with the bound prefix /v2/, every path below /v2/ but the core routes as that repository. Over the double of the main
// installation; payloads are bytes.

// bind sets the handshake's binding and lets the link read it.
func (h *harness) bind(repo, format string) {
	h.t.Helper()
	h.main.mu.Lock()
	h.main.hs.BoundRepository, h.main.hs.BoundFormat = repo, format
	h.main.mu.Unlock()
	h.link.RequestHandshake()
	h.tick()
	if st := h.link.State(); st.BoundRepository != repo || st.BoundFormat != format {
		h.t.Fatalf("the binding after the handshake: %q %q", st.BoundRepository, st.BoundFormat)
	}
}

// TestR_BAS_057_ADeclaredBoundPathIsServedAsTheBoundRepository: on a host bound to a Terraform registry the discovery document
// the format declares is a read of that repository, forwarded once and kept; on a host bound to a repository of another format,
// and in a spelling with an escape, the path is not served and costs the main installation nothing.
func TestR_BAS_057_ADeclaredBoundPathIsServedAsTheBoundRepository(t *testing.T) {
	h := newHarness(t, options{})
	full := newToken(t, "pat")
	const doc = `{"modules.v1":"/api/terraform/team/registry/v1/modules/"}`
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		return resp(http.StatusOK, marking(iface.ClassShared, iface.ReadFull, "team/registry", tokenSubject("full", nil)),
			http.Header{"Etag": {`"d1"`}, "Content-Type": {"application/json"}}, doc), nil
	}
	h.bind("team/registry", "terraform")
	for range 2 {
		if w := h.get("/.well-known/terraform.json", "Authorization", bearer(full)); w.Code != http.StatusOK || w.Body.String() != doc {
			t.Fatalf("the discovery document: %d %s", w.Code, w.Body)
		}
	}
	if reqs := h.main.requests(); len(reqs) != 1 || reqs[0].Target != "/.well-known/terraform.json" {
		t.Fatalf("the main installation received %+v, want the one forward of the document", reqs)
	}
	if sh := h.e.answers.shape(t.Context(), credentialKey(full), "team/registry"); sh == nil || sh.Read != iface.ReadFull {
		t.Fatalf("the shape on the bound repository: %+v", sh)
	}
	before := h.main.count()
	if w := h.get("/.well-known/terraform%2Ejson", "Authorization", bearer(full)); w.Code != http.StatusNotFound || problemCode(w) != "not_found" {
		t.Fatalf("an escaped spelling: %d %s", w.Code, w.Body)
	}
	h.bind("web/docker-hub", "oci")
	if w := h.get("/.well-known/terraform.json", "Authorization", bearer(full)); w.Code != http.StatusNotFound || problemCode(w) != "not_found" {
		t.Fatalf("the declared path on a host bound to another format: %d %s", w.Code, w.Body)
	}
	if h.main.count() != before {
		t.Fatalf("%d requests for paths that are not served", h.main.count()-before)
	}
}

// signedValue is a value of the form of a signed token request (identity-and-authentication.md R-AUTH-050): an ed25519 key's SSH
// wire blob and a signature of 64 bytes, filled with b; the main installation verifies it, the Bastion reads its form.
func signedValue(b byte) string {
	key := append([]byte("\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20"), []byte(strings.Repeat(string(b), 32))...)
	return base64.StdEncoding.EncodeToString(key) + ":" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat(string(b), 64)))
}

// TestR_BAS_057_ABoundRegistrysV2IsItsRepository: on a host bound to a repository of a format that declares BoundRegistry
// (Ollama, endpoints.md R-EP-022), every path below /v2/ but the core routes is that repository of that format; the Bastion's own
// challenge names the scope of the path's name, which Ollama takes from the challenge alone (Q-BAS-564); the signed token request is
// forwarded with its value and its query unchanged and nothing of it is kept, and a value without a scheme of another form is
// refused without a request (Q-BAS-563).
func TestR_BAS_057_ABoundRegistrysV2IsItsRepository(t *testing.T) {
	h := newHarness(t, options{})
	full := newToken(t, "pat")
	const manifest = `{"schemaVersion":2}`
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if f.Request.URL.Path == "/v2/_token" {
			return resp(http.StatusOK, marking(iface.ClassPass, "", "", tokenSubject("olk", nil)), http.Header{"Content-Type": {"application/json"}},
				`{"token":"t"}`), nil
		}
		return resp(http.StatusOK, marking(iface.ClassShared, iface.ReadFull, "team/ollama-local", tokenSubject("full", nil)),
			http.Header{"Etag": {`"m1"`}, "Content-Type": {"application/vnd.docker.distribution.manifest.v2+json"}}, manifest), nil
	}
	h.bind("team/ollama-local", "ollama")

	if w := h.get("/v2/team/llama/manifests/3b", "Authorization", bearer(full)); w.Code != http.StatusOK || w.Body.String() != manifest {
		t.Fatalf("the model's manifest: %d %s", w.Code, w.Body)
	}
	if sh := h.e.answers.shape(t.Context(), credentialKey(full), "team/ollama-local"); sh == nil || sh.Read != iface.ReadFull {
		t.Fatalf("the shape on the bound repository: %+v", sh)
	}

	query := "/v2/_token?nonce=bm9uY2U%3D&scope=repository%3Ateam%2Fllama%3Apull&service=packages.example.com&ts=1765700000"
	signed := signedValue('k')
	before := h.main.count()
	if w := h.get(query, "Authorization", signed); w.Code != http.StatusOK || w.Body.String() != `{"token":"t"}` {
		t.Fatalf("the signed token request: %d %s", w.Code, w.Body)
	}
	reqs := h.main.requests()[before:]
	if len(reqs) != 1 || reqs[0].Target != query || reqs[0].Header.Get("Authorization") != signed {
		t.Fatalf("the forward of the signed token request: %+v", reqs)
	}
	if a := h.e.answers.credential(t.Context(), credentialKey("Signed "+signed)); a != nil {
		t.Fatalf("an answer was kept for a signed token request: %+v", a)
	}
	before, failed := h.main.count(), h.guard.failedCount()
	for _, v := range []string{"abc:def", signedValue('k')[4:], signed + "=="} {
		if w := h.get(query, "Authorization", v); w.Code != http.StatusUnauthorized || registryDetail(t, w) != "invalid_token" {
			t.Fatalf("%q: %d %s", v, w.Code, w.Body)
		}
	}
	if h.main.count() != before || h.guard.failedCount() != failed {
		t.Fatalf("%d requests, %d failures for three malformed values", h.main.count()-before, h.guard.failedCount()-failed)
	}
	// On every other path the form is no credential, as at the main installation.
	if w := h.get("/v2/team/llama/manifests/3b", "Authorization", signed); w.Code != http.StatusUnauthorized {
		t.Fatalf("a signed value on a read: %d", w.Code)
	}

	h.setAnonymous(false)
	w := h.get("/v2/team/llama/blobs/sha256:" + strings.Repeat("a", 64))
	want := `Bearer realm="https://packages.example.com/v2/_token",service="packages.example.com",scope="repository:team/llama:pull"`
	if w.Code != http.StatusUnauthorized || w.Header().Get("Www-Authenticate") != want {
		t.Fatalf("the challenge on the bound host: %d %q, want %q", w.Code, w.Header().Get("Www-Authenticate"), want)
	}
}

// TestR_BAS_051_TheChallengeNamesTheScopeOfThePathsName: the scope of the Bastion's own registry challenge is the path's name up to
// its read route, by path and on a bound host alike; a core route, a path without a read route and a name outside the
// distribution's characters name none (Q-BAS-564).
func TestR_BAS_051_TheChallengeNamesTheScopeOfThePathsName(t *testing.T) {
	for p, want := range map[string]string{
		"/v2/web/docker/library/alpine/manifests/3": "repository:web/docker/library/alpine:pull",
		"/v2/web/docker~cache/app/blobs/sha256:00":  "repository:web/docker~cache/app:pull",
		"/v2/team/llama/blobs/sha256:00":            "repository:team/llama:pull",
		"/v2/web/docker/app/tags/list":              "repository:web/docker/app:pull",
		"/v2/web/docker/app/referrers/sha256:00":    "repository:web/docker/app:pull",
		"/v2/web/docker/blobs/app/manifests/1":      "repository:web/docker/blobs/app:pull",
		"/v2/":                                      "",
		"/v2/_catalog":                              "",
		"/v2/web/docker/app":                        "",
		"/v2/manifests/1":                           "",
		"/v2/web/Docker/app/manifests/1":            "",
		"/v2/web/docker/app%2Fx/manifests/1":        "",
	} {
		if got := registryScope(p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
}

// grantQuery is a query of the form of a download grant (endpoints.md R-EP-021) that expires at exp: the main installation verifies
// its MAC, the Bastion reads its form and its expiry.
func grantQuery(exp time.Time) string {
	return fmt.Sprintf("qdr_exp=%d&qdr_tid=0b6f2c1e-6d0a-4c43-9e57-3f1d1a7b9c20&qdr_sig=v1.k1.%s", exp.Unix(),
		base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)))
}

// TestR_BAS_019_ADownloadGrantIsACredentialOfItsOwn: a read whose query carries a download grant and no Authorization is the
// grant's, never the anonymous caller's (Q-BAS-563). It is forwarded with its query unchanged while anonymous reads are off too;
// its bytes are kept under the path without the grant, so the next grant's read of the path, a range included, is served from them
// after the conditional request in which the main installation verifies that grant; no answer is kept for a grant or for the
// anonymous caller, and a read of the path without a grant never reaches the grant's bytes; the Location that names a reader's grant
// reaches that reader only. A grant of another form and an expired one are refused without a request and without a failed
// authentication. Over the double of the main installation; payloads are bytes.
func TestR_BAS_019_ADownloadGrantIsACredentialOfItsOwn(t *testing.T) {
	h := newHarness(t, options{})
	const blob = "gguf-bytes"
	path := "/v2/team/llama/blobs/sha256:" + strings.Repeat("a", 64)
	located := "https://packages.example.com" + path + "?" + grantQuery(epoch.Add(time.Hour))
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		etag := `"sha256:` + sha([]byte(blob)) + `"`
		hdr := http.Header{"Etag": {etag}, "Content-Type": {"application/octet-stream"}}
		if a := f.Request.Header.Get("Authorization"); a != "" {
			if f.IfNoneMatch == etag {
				return resp(http.StatusNotModified, marking(iface.ClassArtifact, iface.ReadFull, "team/ollama-local", tokenSubject(a[len(a)-4:], nil)), hdr, ""), nil
			}
			// On the bound host Ollama's blob answers with the Location of the reader's parts, which names the reader's grant.
			hdr.Set("Location", located)
			return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, "team/ollama-local", tokenSubject(a[len(a)-4:], nil)), hdr, blob), nil
		}
		if f.Request.URL.RawQuery == "" {
			return resp(http.StatusNotFound, marking(iface.ClassAbsent, iface.ReadNone, "team/ollama-local", iface.Subject{Kind: iface.SubjectAnonymous}), nil, ""), nil
		}
		if f.IfNoneMatch == etag {
			return resp(http.StatusNotModified, marking(iface.ClassArtifact, iface.ReadFull, "team/ollama-local", tokenSubject("olk", nil)), hdr, ""), nil
		}
		return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, "team/ollama-local", tokenSubject("olk", nil)), hdr, blob), nil
	}
	h.bind("team/ollama-local", "ollama")
	h.setAnonymous(false)

	first := path + "?" + grantQuery(epoch.Add(time.Hour))
	if w := h.get(first); w.Code != http.StatusOK || w.Body.String() != blob {
		t.Fatalf("the first granted read: %d %s", w.Code, w.Body)
	}
	other := path + "?" + strings.Replace(grantQuery(epoch.Add(time.Hour)), "0b6f2c1e", "1c7f3d2f", 1)
	if w := h.get(other, "Range", "bytes=5-9"); w.Code != http.StatusPartialContent || w.Body.String() != "bytes" {
		t.Fatalf("another grant's range of the path: %d %s", w.Code, w.Body)
	}
	reqs := h.main.requests()
	if len(reqs) != 2 || reqs[0].Target != first || reqs[0].Header.Get("Authorization") != "" || reqs[1].Target != other ||
		reqs[1].Kind != mainclient.KindConditional {
		t.Fatalf("the requests of two granted reads: %+v", reqs)
	}
	if sh := h.e.answers.shape(t.Context(), anonymousKey, "team/ollama-local"); sh != nil {
		t.Fatalf("the grant's answer was kept for the anonymous caller: %+v", sh)
	}
	h.setAnonymous(true)
	before := h.main.count()
	if w := h.get(path); w.Code != http.StatusNotFound || h.main.count() != before+1 {
		t.Fatalf("an anonymous read of the path: %d, %d requests", w.Code, h.main.count()-before)
	}

	// The Location that names one reader's grant reaches that reader only: the bytes its read filled serve the next reader without it.
	if w := h.get(path, "Authorization", bearer(newToken(t, "pat"))); w.Code != http.StatusOK || w.Header().Get("Location") != located {
		t.Fatalf("the read that fills the path: %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := h.get(path, "Authorization", bearer(newToken(t, "pat"))); w.Code != http.StatusOK || w.Body.String() != blob || w.Header().Get("Location") != "" {
		t.Fatalf("another reader's read of the kept path: %d %q", w.Code, w.Header().Get("Location"))
	}

	before, failed := h.main.count(), h.guard.failedCount()
	malformed := strings.Replace(first, "qdr_sig=v1.", "qdr_sig=v2.", 1)
	if w := h.get(malformed); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "download grant") {
		t.Fatalf("a grant of another form: %d %s", w.Code, w.Body)
	}
	if h.main.count() != before || h.guard.failedCount() != failed {
		t.Fatalf("a grant of another form: %d requests, %d failures", h.main.count()-before, h.guard.failedCount()-failed)
	}
	if w := h.get(path + "?" + grantQuery(epoch.Add(-time.Second))); w.Code != http.StatusUnauthorized {
		t.Fatalf("an expired grant: %d %s", w.Code, w.Body)
	}
	if h.main.count() != before || h.guard.failedCount() != failed {
		t.Fatalf("an expired grant: %d requests, %d failures", h.main.count()-before, h.guard.failedCount()-failed)
	}
}

// TestR_BAS_057_AMovedBindingServesNothingKeptForTheOldRepository: the cache key of a bound path is the path, so after the binding
// moved, an entry kept for the old repository sits under the key the new repository's read asks for. It serves that read only after
// the conditional request in which the main installation decides it for the new repository: other bytes replace it, the same bytes
// (a manifest both repositories hold) are renewed as the new repository's and served from then on without a request. Over the double
// of the main installation; payloads are bytes.
func TestR_BAS_057_AMovedBindingServesNothingKeptForTheOldRepository(t *testing.T) {
	h := newHarness(t, options{})
	full := newToken(t, "pat")
	docs := map[string]string{"team/old": `{"old":1}`, "team/new": `{"new":1}`, "team/mirror": `{"new":1}`}
	etags := map[string]string{"team/old": `"o1"`, "team/new": `"n1"`, "team/mirror": `"n1"`}
	bound := "team/old"
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		m := marking(iface.ClassShared, iface.ReadFull, bound, tokenSubject("full", nil))
		hdr := http.Header{"Etag": {etags[bound]}, "Content-Type": {"application/vnd.oci.image.manifest.v1+json"}}
		if f.IfNoneMatch == etags[bound] {
			return resp(http.StatusNotModified, m, hdr, ""), nil
		}
		return resp(http.StatusOK, m, hdr, docs[bound]), nil
	}
	const path = "/v2/library/alpine/manifests/3"
	read := func(want string, requests int) {
		t.Helper()
		before := h.main.count()
		if w := h.get(path, "Authorization", bearer(full)); w.Code != http.StatusOK || w.Body.String() != want {
			t.Fatalf("bound to %s: %d %s, want %s", bound, w.Code, w.Body, want)
		}
		if n := h.main.count() - before; n != requests {
			t.Fatalf("bound to %s: %d requests, want %d", bound, n, requests)
		}
	}
	// move binds the host to repo and lets the caller's full read of it be known from another path, as a client's earlier pull does.
	move := func(repo string) {
		t.Helper()
		bound = repo
		h.bind(repo, "oci")
		if w := h.get("/v2/library/busybox/manifests/1", "Authorization", bearer(full)); w.Code != http.StatusOK {
			t.Fatalf("another path of %s: %d", repo, w.Code)
		}
		if sh := h.e.answers.shape(t.Context(), credentialKey(full), repo); sh == nil || sh.Read != iface.ReadFull {
			t.Fatalf("the shape on %s: %+v", repo, sh)
		}
	}
	h.bind(bound, "oci")
	read(docs["team/old"], 1)
	read(docs["team/old"], 0)

	move("team/new")
	read(docs["team/new"], 1)
	if reqs := h.main.requests(); reqs[len(reqs)-1].Kind != mainclient.KindConditional {
		t.Fatalf("the read of the old repository's entry was a %v, want the conditional request", reqs[len(reqs)-1].Kind)
	}
	read(docs["team/new"], 0)

	move("team/mirror")
	read(docs["team/mirror"], 1)
	read(docs["team/mirror"], 0)
}

// TestR_BAS_057_AMovedBindingFollowsNoFillOfTheOldRepository: a fill that began for the old repository still runs when the binding
// moves, and the new repository's read asks for its key. The read is not served from the fill on the caller's rights of the new
// repository, nor refused on what the old one answered the caller: the main installation decides it by the conditional request with
// the fill's validator. A blob the new repository does not hold answers 404; one it holds is served from the running fill, without a
// second transfer, and reported as a download of the new repository. Over the double of the main installation, the fill's body held; payloads are 4 KiB.
func TestR_BAS_057_AMovedBindingFollowsNoFillOfTheOldRepository(t *testing.T) {
	for name, c := range map[string]struct {
		// refused says that the old repository refused the caller the blob; held that the new repository holds it.
		refused, held bool
	}{
		"a blob the new repository does not hold":           {},
		"a blob both repositories hold":                     {held: true},
		"a caller only the old repository refused the blob": {refused: true, held: true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarness(t, options{})
				leader, caller := newToken(t, "pat"), newToken(t, "pat")
				blob := payload(4 << 10)
				etag := `"sha256:` + sha(blob) + `"`
				path := "/v2/library/alpine/blobs/sha256:" + sha(blob)
				body := newGatedBody(blob, 1<<10)
				bound := "team/old"
				h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
					isCaller := f.Request.Header.Get("Authorization") == bearer(caller)
					sub := tokenSubject("leader", nil)
					if isCaller {
						sub = tokenSubject("caller", nil)
					}
					switch {
					case f.Request.URL.Path != path:
						return resp(http.StatusOK, marking(iface.ClassShared, iface.ReadFull, bound, sub), http.Header{"Etag": {`"m1"`}}, `{}`), nil
					case bound == "team/old" && isCaller:
						return resp(http.StatusForbidden, marking(iface.ClassPass, iface.ReadPartial, bound, sub), nil, `{"code":"forbidden"}`), nil
					case bound == "team/new" && !c.held:
						return resp(http.StatusNotFound, marking(iface.ClassAbsent, iface.ReadFull, bound, sub), nil, `{"code":"not_found"}`), nil
					case f.IfNoneMatch == etag:
						return resp(http.StatusNotModified, marking(iface.ClassArtifact, iface.ReadFull, bound, sub), http.Header{"Etag": {etag}}, ""), nil
					}
					m := marking(iface.ClassArtifact, iface.ReadFull, bound, sub)
					m.Counted = true
					r := resp(http.StatusOK, m, http.Header{"Etag": {etag}}, string(blob))
					r.Body = body
					return r, nil
				}
				h.bind(bound, "oci")
				if c.refused {
					if w := h.get(path, "Authorization", bearer(caller)); w.Code != http.StatusForbidden {
						t.Fatalf("the old repository's answer to the caller: %d", w.Code)
					}
					h.clock.advance(volatileTTL + time.Second) // the caller joins the flight of the key again; its refusal is still kept
				}
				_, leaderDone := serveAsync(h, path, "Authorization", bearer(leader))
				synctest.Wait() // the fill runs and waits for the rest of its body

				bound = "team/new"
				h.bind(bound, "oci")
				if w := h.get("/v2/library/busybox/manifests/1", "Authorization", bearer(caller)); w.Code != http.StatusOK {
					t.Fatalf("another path of the new repository: %d", w.Code)
				}
				if sh := h.e.answers.shape(t.Context(), credentialKey(caller), bound); !isFull(sh) {
					t.Fatalf("the caller's shape on the new repository: %+v", sh)
				}
				before := h.main.count()
				w, done := serveAsync(h, path, "Authorization", bearer(caller))
				synctest.Wait() // the caller is decided while the fill still runs
				reqs := h.main.requests()[before:]
				close(body.gate)
				aborted := waitDone(t, done)
				if waitDone(t, leaderDone) {
					t.Fatal("the fill's own caller was cut")
				}
				status, got := w.got()
				want, wantBody := http.StatusNotFound, []byte(`{"code":"not_found"}`)
				if c.held {
					want, wantBody = http.StatusOK, blob
				}
				if aborted || status != want || !bytes.Equal(got, wantBody) {
					t.Errorf("the read of the new repository: %d with %d bytes, want %d with %d", status, len(got), want, len(wantBody))
				}
				if len(reqs) != 1 || reqs[0].Kind != mainclient.KindConditional || reqs[0].INM != etag {
					t.Errorf("the main installation received %+v, want the one conditional request with the fill's validator", reqs)
				}
				if ev := h.dl.list(); c.held && (len(ev) != 1 || ev[0].Repository != "team/new" || ev[0].TokenID != "caller") {
					t.Errorf("download events %+v, want the caller's one download of the new repository", ev)
				}
			})
		})
	}
}

// TestR_BAS_057_AMovedBindingAnswersWithNoRefusalAndNoCopyOfTheOldRepository: a refusal the old repository gave the caller is not
// replayed for the new one's read, which the main installation decides; the caller's copy of a filtered document of the old
// repository is not served while the main installation is unreachable, and is once the main installation confirmed it for the new
// repository. Over the double of the main installation; payloads are bytes.
func TestR_BAS_057_AMovedBindingAnswersWithNoRefusalAndNoCopyOfTheOldRepository(t *testing.T) {
	const refused, filtered = "/v2/library/alpine/manifests/3", "/v2/library/alpine/tags/list"
	const list = `{"name":"library/alpine","tags":["3"]}`
	h := newHarness(t, options{})
	part := newToken(t, "pat")
	bound := "team/old"
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		sub := tokenSubject("part", nil)
		hdr := http.Header{"Etag": {`"p1"`}, "Content-Type": {"application/json"}}
		switch {
		case f.Request.URL.Path == refused && bound == "team/old":
			return resp(http.StatusForbidden, marking(iface.ClassPass, iface.ReadPartial, bound, sub), nil, `{"code":"forbidden"}`), nil
		case f.IfNoneMatch == `"p1"`:
			return resp(http.StatusNotModified, marking(iface.ClassPrivate, iface.ReadPartial, bound, sub), hdr, ""), nil
		}
		return resp(http.StatusOK, marking(iface.ClassPrivate, iface.ReadPartial, bound, sub), hdr, list), nil
	}
	read := func(path string, status, requests int) {
		t.Helper()
		before := h.main.count()
		w := h.get(path, "Authorization", bearer(part))
		if n := h.main.count() - before; w.Code != status || n != requests {
			t.Errorf("bound to %s, %s: %d with %d requests, want %d with %d", bound, path, w.Code, n, status, requests)
		}
	}
	h.bind(bound, "oci")
	read(refused, http.StatusForbidden, 1)
	read(refused, http.StatusForbidden, 0)
	read(filtered, http.StatusOK, 1)
	h.setUnreachable(true)
	read(filtered, http.StatusOK, 0)
	h.setUnreachable(false)

	bound = "team/new"
	h.bind(bound, "oci")
	read(refused, http.StatusOK, 1)
	h.setUnreachable(true)
	read(filtered, http.StatusServiceUnavailable, 0)
	h.setUnreachable(false)
	read(filtered, http.StatusOK, 1)
	h.setUnreachable(true)
	read(filtered, http.StatusOK, 0)
}
