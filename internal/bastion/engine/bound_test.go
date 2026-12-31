package engine

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"slices"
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
	t.Run("a document of the old repository", func(t *testing.T) { synctest.Test(t, waitsForTheOldDocument) })
	t.Run("a caller the same repository refused", func(t *testing.T) { synctest.Test(t, refusedAtTheRunningFill) })
}

// waitsForTheOldDocument: a document above the memory bound is filled for the old repository when the binding moves. A full reader of
// the new one gets no byte of it: it waits for the fill's end and is then decided by the main installation, which answers its own.
func waitsForTheOldDocument(t *testing.T) {
	h := newHarness(t, options{})
	h.e.docMemory = 512
	leader, caller := newToken(t, "pat"), newToken(t, "pat")
	docs := map[string][]byte{"team/old": payload(4 << 10), "team/new": []byte(`{"new":1}`)}
	const path = "/v2/library/alpine/manifests/3"
	bound, body := "team/old", newGatedBody(docs["team/old"], 1<<10)
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		id := "leader"
		if f.Request.Header.Get("Authorization") == bearer(caller) {
			id = "caller"
		}
		r := resp(http.StatusOK, marking(iface.ClassShared, iface.ReadFull, bound, tokenSubject(id, nil)),
			http.Header{"Etag": {`"sha256:` + sha(docs[bound]) + `"`}}, string(docs[bound]))
		if bound == "team/old" {
			r.Body = body
		}
		return r, nil
	}
	h.bind(bound, "oci")
	_, leaderDone := serveAsync(h, path, "Authorization", bearer(leader))
	synctest.Wait() // the fill runs and waits for the rest of its body
	bound = "team/new"
	h.bind(bound, "oci")
	if w := h.get("/v2/library/busybox/manifests/1", "Authorization", bearer(caller)); w.Code != http.StatusOK {
		t.Fatalf("another path of the new repository: %d", w.Code)
	}
	before := h.main.count()
	w, done := serveAsync(h, path, "Authorization", bearer(caller))
	synctest.Wait()
	if _, got := w.got(); ended(done) || len(got) != 0 || h.main.count() != before {
		t.Errorf("the caller holds %d bytes after %d requests while the fill runs, want it to wait for the fill's end", len(got), h.main.count()-before)
	}
	close(body.gate)
	if waitDone(t, leaderDone) || waitDone(t, done) {
		t.Fatal("a transfer was cut")
	}
	reqs := h.main.requests()[before:]
	if status, got := w.got(); status != http.StatusOK || !bytes.Equal(got, docs["team/new"]) || len(reqs) != 1 || reqs[0].Kind != mainclient.KindConditional {
		t.Errorf("the read of the new repository: %d with %d bytes after %+v, want its own document after one conditional request", status, len(got), reqs)
	}
}

// refusedAtTheRunningFill: without a move, a caller that waits for the leader's answer and was refused the blob meanwhile is answered
// that refusal when the fill starts, without a request.
func refusedAtTheRunningFill(t *testing.T) {
	m := newMovingHost(t, "team/none")
	m.serves = "team/old"
	m.bind(m.serves, "oci")
	held, first := newGatedBody(m.blob, 1<<10), make(chan struct{})
	m.body = held
	m.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		if f.Request.Header.Get("Authorization") == bearer(m.full) {
			<-first
		}
		return m.answer(f)
	}
	_, leader := serveAsync(m.harness, m.blobPath(), "Authorization", bearer(m.full))
	synctest.Wait()
	w, caller := serveAsync(m.harness, m.blobPath(), "Authorization", bearer(m.part))
	synctest.Wait()
	if ended(caller) || m.asked() != 1 {
		t.Fatalf("%d requests to the main installation, want the caller to wait for the first", m.asked())
	}
	m.e.markVolatile(credentialKey(m.part) + "|" + m.blobPath()) // its next request does not wait for the leader
	m.read("the refused read", m.part, m.blobPath(), http.StatusForbidden, "", 1)
	close(first)
	synctest.Wait()
	if status, _ := w.got(); !ended(caller) || status != http.StatusForbidden || m.asked() != 2 {
		t.Errorf("the caller that waited: %d after %d requests, want the kept refusal while the fill runs", status, m.asked())
	}
	close(held.gate)
	if waitDone(t, leader) {
		t.Fatal("the fill's own caller was cut")
	}
}

// TestR_BAS_057_AMovedBindingAnswersWithNoRefusalAndNoCopyOfTheOldRepository: a refusal the old repository gave the caller is not
// replayed for the new one's read, which the main installation decides; the caller's copy of a filtered document of the old
// repository is not served while the main installation is unreachable, nor the anonymous caller's without a request, and each is once
// the main installation confirmed it for the new repository. Over the double of the main installation; payloads are bytes.
func TestR_BAS_057_AMovedBindingAnswersWithNoRefusalAndNoCopyOfTheOldRepository(t *testing.T) {
	const refused, filtered = "/v2/library/alpine/manifests/3", "/v2/library/alpine/tags/list"
	const list = `{"name":"library/alpine","tags":["3"]}`
	h := newHarness(t, options{})
	part := newToken(t, "pat")
	bound := "team/old"
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		sub := tokenSubject("part", nil)
		if f.Request.Header.Get("Authorization") == "" {
			sub = iface.Subject{Kind: iface.SubjectAnonymous}
		}
		hdr := http.Header{"Etag": {`"p1"`}, "Content-Type": {"application/json"}}
		switch {
		case f.Request.URL.Path == refused && bound == "team/old":
			return resp(http.StatusForbidden, marking(iface.ClassPass, iface.ReadPartial, bound, sub), nil, `{"code":"forbidden"}`), nil
		case f.IfNoneMatch == `"p1"`:
			return resp(http.StatusNotModified, marking(iface.ClassPrivate, iface.ReadPartial, bound, sub), hdr, ""), nil
		}
		return resp(http.StatusOK, marking(iface.ClassPrivate, iface.ReadPartial, bound, sub), hdr, list), nil
	}
	readAs := func(path string, status, requests int, hdr ...string) {
		t.Helper()
		before := h.main.count()
		w := h.get(path, hdr...)
		if n := h.main.count() - before; w.Code != status || n != requests {
			t.Errorf("bound to %s, %s: %d with %d requests, want %d with %d", bound, path, w.Code, n, status, requests)
		}
	}
	read := func(path string, status, requests int) {
		t.Helper()
		readAs(path, status, requests, "Authorization", bearer(part))
	}
	h.bind(bound, "oci")
	read(refused, http.StatusForbidden, 1)
	read(refused, http.StatusForbidden, 0)
	read(filtered, http.StatusOK, 1)
	h.setUnreachable(true)
	read(filtered, http.StatusOK, 0)
	h.setUnreachable(false)
	readAs(filtered, http.StatusOK, 1)
	readAs(filtered, http.StatusOK, 0)

	bound = "team/new"
	h.bind(bound, "oci")
	readAs(filtered, http.StatusOK, 1)
	readAs(filtered, http.StatusOK, 0)
	read(refused, http.StatusOK, 1)
	h.setUnreachable(true)
	read(filtered, http.StatusServiceUnavailable, 0)
	h.setUnreachable(false)
	read(filtered, http.StatusOK, 1)
	h.setUnreachable(true)
	read(filtered, http.StatusOK, 0)
}

// movingHost is a bound host whose binding at the Bastion (bind) and at the replica of the main installation that answers (serves)
// are set apart, as they can be while the host moves.
type movingHost struct {
	*harness
	// serves is the repository the answering replica reads the host as; none in the marking when it is empty.
	serves string
	// blob is held by every repository; allowed is the one the partial reader may read it in.
	blob    []byte
	allowed string
	// docs is the document of each repository, filtered for a caller without a full read; body, when set, is the next whole answer to a
	// read of the blob. image is what stands between the names of the path and the blob; countsDocs counts a document as a download.
	docs       map[string]string
	body       io.ReadCloser
	image      string
	countsDocs bool

	full, part string
}

const movingDoc = "/v2/library/alpine/tags/list"

func newMovingHost(t *testing.T, allowed string) *movingHost {
	t.Helper()
	return movingHostOn(newHarness(t, options{}), allowed)
}

// movingHostOn is the moving host of a harness of its own.
func movingHostOn(h *harness, allowed string) *movingHost {
	m := &movingHost{harness: h, blob: payload(4 << 10), allowed: allowed, full: newToken(h.t, "pat"), part: newToken(h.t, "pat")}
	m.docs = map[string]string{"team/old": `{"tags":["1"]}`, "team/new": `{"tags":["2","3"]}`}
	m.main.doFn = m.answer
	// The check of a caller whose answer named another repository than the binding asks for the binding's by name.
	m.main.checkFn = func(req iface.CheckRequest) (iface.CheckAnswer, error) {
		out := iface.CheckAnswer{Subject: iface.Subject{Kind: iface.SubjectAnonymous}, Repository: &iface.RepositoryRead{Read: iface.ReadPartial}}
		if req.Credential != nil {
			out.Subject = tokenSubject("part", nil)
		}
		return out, nil
	}
	return m
}

func (m *movingHost) blobPath() string {
	return "/v2/library/alpine/" + m.image + "blobs/sha256:" + sha(m.blob)
}
func (m *movingHost) blobETag() string { return `"sha256:` + sha(m.blob) + `"` }

// answer is the answering replica's.
func (m *movingHost) answer(f mainclient.Forward) (*mainclient.Response, error) {
	sub, read := iface.Subject{Kind: iface.SubjectAnonymous}, iface.ReadPartial
	switch f.Request.Header.Get("Authorization") {
	case bearer(m.full):
		sub, read = tokenSubject("full", nil), iface.ReadFull
	case bearer(m.part):
		sub = tokenSubject("part", nil)
	}
	class, content, hdr := iface.ClassPrivate, m.docs[m.serves], http.Header{"Etag": {`"` + sha([]byte(m.docs[m.serves])) + `"`}}
	if read == iface.ReadFull {
		class = iface.ClassShared
	}
	if f.Request.URL.Path == m.blobPath() {
		if read != iface.ReadFull && m.serves != m.allowed {
			return resp(http.StatusForbidden, marking(iface.ClassPass, read, m.serves, sub), nil, `{"code":"forbidden"}`), nil
		}
		class, content, hdr = iface.ClassArtifact, string(m.blob), http.Header{"Etag": {m.blobETag()}}
	}
	mk := marking(class, read, m.serves, sub)
	if f.IfNoneMatch == hdr.Get("Etag") {
		return resp(http.StatusNotModified, mk, hdr, ""), nil
	}
	mk.Counted = class == iface.ClassArtifact || m.countsDocs
	r := resp(http.StatusOK, mk, hdr, content)
	if class == iface.ClassArtifact && m.body != nil {
		r.Body, m.body = m.body, nil
	}
	return r, nil
}

// asked counts the reads the main installation received; a check in the background is none.
func (m *movingHost) asked() int {
	return m.main.count(mainclient.KindForward, mainclient.KindConditional)
}

// read reads the path as the token's caller, the anonymous one for none, and expects the status, the body and the requests it cost.
func (m *movingHost) read(what, tok, path string, status int, body string, requests int) {
	m.t.Helper()
	var hdr []string
	if tok != "" {
		hdr = []string{"Authorization", bearer(tok)}
	}
	before := m.asked()
	w := m.get(path, hdr...)
	synctest.Wait() // a check in the background has ended
	if n := m.asked() - before; w.Code != status || (status == http.StatusOK && w.Body.String() != body) || n != requests {
		m.t.Errorf("%s: %d with %d bytes and %d requests, want %d with %d bytes and %d", what, w.Code, w.Body.Len(), n, status, len(body), requests)
	}
}

// labelled expects the repository the partial reader's URL answer for the blob was kept for.
func (m *movingHost) labelled(repo string) {
	m.t.Helper()
	m.answerOf(credentialKey(m.part), m.blobPath(), repo)
}

// answerOf expects the repository the URL answer of the credential for the path was kept for.
func (m *movingHost) answerOf(cred, path, repo string) {
	m.t.Helper()
	if a := m.e.answers.url(m.t.Context(), cred, path); a == nil || a.Repository != repo {
		m.t.Errorf("the kept URL answer: %+v, want one of %s", a, repo)
	}
}

// entryOf expects the repository the entry of the path is kept for.
func (m *movingHost) entryOf(path, repo string) {
	m.t.Helper()
	if ent, ok := m.e.loadEntry(m.t.Context(), path); !ok || ent.Repository != repo {
		m.t.Errorf("the entry is kept for %q (kept %v), want %s", ent.Repository, ok, repo)
	}
}

// reported expects the repositories of the downloads the Bastion reported, in order.
func (m *movingHost) reported(what string, repos ...string) {
	m.t.Helper()
	got := make([]string, 0, len(repos))
	for _, ev := range m.dl.list() {
		got = append(got, ev.Repository)
	}
	if !slices.Equal(got, repos) {
		m.t.Errorf("%s: downloads reported for %v, want %v", what, got, repos)
	}
}

// TestR_BAS_059_AMovedBindingKeepsTheCountOfWhatIsKept: a counted blob both repositories hold stays a counted entry after the host
// moved: the serve whose 304 names the new repository, and every hit after it, is one download of the new repository. Over the double of
// the main installation, in a bubble of synctest; the blob is 4 KiB.
func TestR_BAS_059_AMovedBindingKeepsTheCountOfWhatIsKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingHost(t, "")
		blob := string(m.blob)
		m.bind("team/old", "oci")
		m.serves = "team/old"
		m.read("the fill, which the main installation counts", m.full, m.blobPath(), http.StatusOK, blob, 1)
		m.read("a hit before the move", m.full, m.blobPath(), http.StatusOK, blob, 0)
		m.reported("before the move", "team/old")
		m.bind("team/new", "oci")
		m.serves = "team/new"
		m.read("the read the 304 answers", m.full, m.blobPath(), http.StatusOK, blob, 1)
		m.reported("after the 304", "team/old", "team/new")
		m.read("a hit after the move", m.full, m.blobPath(), http.StatusOK, blob, 0)
		m.reported("after the hit", "team/old", "team/new", "team/new")
	})
}

// TestR_BAS_057_WhatAnAnswerLeavesIsKeptForTheRepositoryItNames: while a bound host moves, the Bastion's binding and the replica of
// the main installation that answers can name different repositories. What the answer leaves, an allowance, a refusal, a copy of a
// document and the download of a caller that follows a running fill, is the repository's the answer names: it answers no read of the
// other one without a request. An answer that names no repository leaves its refusal for the request's. Every wait is for a state of the
// bubble (synctest). Over the double of the main installation; payloads are bytes, the blob 4 KiB.
func TestR_BAS_057_WhatAnAnswerLeavesIsKeptForTheRepositoryItNames(t *testing.T) {
	// allowance: an answer that allows the blob in the other repository than the binding's is kept for that one, and the main
	// installation decides the caller's next read.
	allowance := func(t *testing.T, binding, other string) {
		m := newMovingHost(t, other)
		blob := string(m.blob)
		m.bind(binding, "oci")
		m.serves = other
		m.read("the allowed read", m.part, m.blobPath(), http.StatusOK, blob, 1)
		m.labelled(other)
		m.serves = binding
		m.read("a full reader of the binding's repository", m.full, m.blobPath(), http.StatusOK, blob, 1)
		m.read("the same caller's next read", m.part, m.blobPath(), http.StatusForbidden, "", 1)
	}
	// decidesAgain: what an answer for the repository named left under the binding before answers no read after the host is bound to
	// after (to none for the empty name), whose paths are the repository then; a full reader and the partial one each ask once.
	decidesAgain := func(t *testing.T, before, named, after, then string) {
		m := newMovingHost(t, named)
		m.image = "app/"
		blob := string(m.blob)
		if before != "" {
			m.bind(before, "oci")
		}
		m.serves = named
		m.read("the allowed read", m.part, m.blobPath(), http.StatusOK, blob, 1)
		m.labelled(named)
		m.entryOf(m.blobPath(), named)
		format := "oci"
		if after == "" {
			format = ""
		}
		m.bind(after, format)
		m.serves = then
		m.read("the same caller's next read", m.part, m.blobPath(), http.StatusForbidden, "", 1)
		m.read("a full reader", m.full, m.blobPath(), http.StatusOK, blob, 1)
		m.entryOf(m.blobPath(), then)
	}
	for name, run := range map[string]func(t *testing.T){
		"an answer for a third repository, read under the same binding": func(t *testing.T) {
			decidesAgain(t, "team/new", "team/third", "team/new", "team/new")
		},
		"an answer for a third repository, read under the other binding": func(t *testing.T) {
			decidesAgain(t, "team/new", "team/third", "team/old", "team/old")
		},
		"a binding that appears on a host that had none": func(t *testing.T) {
			decidesAgain(t, "", "library/alpine", "team/new", "team/new")
		},
		"a binding that goes": func(t *testing.T) {
			decidesAgain(t, "team/new", "team/new", "", "library/alpine")
		},
		"an anonymous 304 on a shared entry": func(t *testing.T) {
			m := newMovingHost(t, "")
			m.docs["team/old"], m.countsDocs = m.docs["team/new"], true
			doc, anon := m.docs["team/new"], anonymousKey
			m.bind("team/new", "oci")
			m.serves = "team/new"
			m.read("a full reader's fill", m.full, movingDoc, http.StatusOK, doc, 1)
			m.serves = "team/old"
			m.read("the anonymous read the 304 answers", "", movingDoc, http.StatusOK, doc, 1)
			m.answerOf(anon, movingDoc, "team/old")
			m.entryOf(movingDoc, "team/new")
			m.reported("the serve of the 304", "team/old")
			m.serves = "team/new"
			m.read("the next anonymous read", "", movingDoc, http.StatusOK, doc, 1)
			m.read("the read after it", "", movingDoc, http.StatusOK, doc, 0)
			m.reported("the reads for the binding", "team/old", "team/new", "team/new")
		},
		"an allowance":                        func(t *testing.T) { allowance(t, "team/new", "team/old") },
		"an allowance in the other direction": func(t *testing.T) { allowance(t, "team/old", "team/new") },
		"a refusal": func(t *testing.T) {
			m := newMovingHost(t, "team/new")
			m.bind("team/new", "oci")
			m.serves = "team/old"
			m.read("the refused read", m.part, m.blobPath(), http.StatusForbidden, "", 1)
			m.serves = "team/new"
			m.read("the next read", m.part, m.blobPath(), http.StatusOK, string(m.blob), 1)
		},
		"the anonymous caller's copy of a document": func(t *testing.T) {
			m := newMovingHost(t, "")
			m.bind("team/new", "oci")
			m.serves = "team/old"
			m.read("the first read", "", movingDoc, http.StatusOK, m.docs["team/old"], 1)
			m.serves = "team/new"
			m.read("the next read", "", movingDoc, http.StatusOK, m.docs["team/new"], 1)
			m.read("the read after it", "", movingDoc, http.StatusOK, m.docs["team/new"], 0)
		},
		"a copy confirmed by a 304": func(t *testing.T) {
			m := newMovingHost(t, "")
			m.docs["team/old"] = m.docs["team/new"]
			m.bind("team/new", "oci")
			m.serves = "team/new"
			m.read("the first read", m.part, movingDoc, http.StatusOK, m.docs["team/new"], 1)
			m.serves = "team/old"
			m.read("the confirming read", m.part, movingDoc, http.StatusOK, m.docs["team/new"], 1)
			m.setUnreachable(true)
			m.read("a read while the main installation is unreachable", m.part, movingDoc, http.StatusServiceUnavailable, "", 0)
		},
		"a caller that follows a running fill": followsForTheNamedRepository,
		"a refusal of an answer that names no repository": func(t *testing.T) {
			m := newMovingHost(t, "team/new")
			m.bind("team/new", "oci")
			m.read("the refused read", m.part, m.blobPath(), http.StatusForbidden, "", 1)
			m.labelled("team/new")
			m.read("the next read", m.part, m.blobPath(), http.StatusForbidden, "", 0)
		},
	} {
		t.Run(name, func(t *testing.T) { synctest.Test(t, run) })
	}
	t.Run("an answer that is handed over", handedOverForTheNamedRepository) // the store's TLS connection is real, so no bubble
}

// handedOverForTheNamedRepository: the entry of a blob the Bastion reads directly from the store is the repository's the handover's
// marking names, so the binding's next read of it is decided by the main installation.
func handedOverForTheNamedRepository(t *testing.T) {
	x := newHandoverRig(t, options{})
	m := movingHostOn(x.harness, "")
	m.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) { return x.answer(m.answer, f) }
	m.bind("team/new", "oci")
	m.serves = "team/old"
	x.hand(t, m.blobPath(), m.blob, false)
	for i, repo := range []string{"team/old", "team/new"} {
		m.serves = repo
		if w := m.get(m.blobPath(), "Authorization", bearer(m.full)); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), m.blob) {
			t.Fatalf("read %d: %d with %d bytes", i+1, w.Code, w.Body.Len())
		}
		m.entryOf(m.blobPath(), repo)
		if n := m.asked(); n != i+1 || x.answers.Load() != 1 {
			t.Fatalf("read %d: %d requests and %d handovers, want %d and 1", i+1, n, x.answers.Load(), i+1)
		}
	}
}

// followsForTheNamedRepository: the partial reader, allowed the blob in the old repository before the move, meets the fill of the new
// one. Its conditional request is answered 304 by a replica that still serves the old one: it is served from the spool, and the one
// download is the old repository's.
func followsForTheNamedRepository(t *testing.T) {
	m := newMovingHost(t, "team/old")
	m.bind("team/old", "oci")
	m.serves = "team/old"
	// A HEAD leaves the caller's URL answer and no entry.
	if w := m.do(http.MethodHead, m.blobPath(), nil, "Authorization", bearer(m.part)); w.Code != http.StatusOK {
		t.Fatalf("the read before the move: %d", w.Code)
	}
	m.labelled("team/old")

	m.bind("team/new", "oci")
	m.serves = "team/new"
	held := newGatedBody(m.blob, 1<<10)
	m.body = held
	_, leader := serveAsync(m.harness, m.blobPath(), "Authorization", bearer(m.full))
	synctest.Wait() // the fill runs and waits for the rest of its body

	m.serves = "team/old"
	before := m.main.count()
	w, follower := serveAsync(m.harness, m.blobPath(), "Authorization", bearer(m.part))
	synctest.Wait() // the caller is decided while the fill still runs
	reqs := m.main.requests()[before:]
	close(held.gate)
	if waitDone(t, leader) || waitDone(t, follower) {
		t.Fatal("a transfer was cut")
	}
	if status, got := w.got(); status != http.StatusOK || !bytes.Equal(got, m.blob) {
		t.Errorf("the caller that follows: %d with %d bytes", status, len(got))
	}
	if len(reqs) != 1 || reqs[0].Kind != mainclient.KindConditional || reqs[0].INM != m.blobETag() {
		t.Errorf("the main installation received %+v, want the one conditional request with the fill's validator", reqs)
	}
	if ev := m.dl.list(); len(ev) != 1 || ev[0].Repository != "team/old" || ev[0].TokenID != "part" {
		t.Errorf("download events %+v, want the caller's one download of the repository its answer names", ev)
	}
}
