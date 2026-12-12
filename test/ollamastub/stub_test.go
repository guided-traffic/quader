package ollamastub

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/malware/modelcheck"
	"github.com/guided-traffic/quader/test/stubkit"
)

type harness struct {
	t    *testing.T
	stub *Server
	run  *Running
	ss   *stubkit.SelfSigned
	c    *http.Client
	now  time.Time
}

func start(t *testing.T) *harness {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("ollamastub", LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, ss: ss, now: time.Now()}
	stub, err := New(Config{ControlToken: "ctl", Now: func() time.Time { return h.now }})
	if err != nil {
		t.Fatal(err)
	}
	run, err := stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: run.DialContext}
	t.Cleanup(tr.CloseIdleConnections)
	h.stub, h.run = stub, run
	h.c = &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return h
}

type answer struct {
	status int
	header http.Header
	body   []byte
}

// do sends a request; hdr are pairs of header name and value. An absolute URL is sent as it is, else below the registry's URL.
func (h *harness) do(method, target string, hdr ...string) answer {
	h.t.Helper()
	if !strings.HasPrefix(target, "https://") {
		target = h.run.URL + target
	}
	req, err := http.NewRequestWithContext(h.t.Context(), method, target, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := h.c.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	return answer{status: resp.StatusCode, header: resp.Header, body: body}
}

func (h *harness) want(a answer, status int, what string) {
	h.t.Helper()
	if a.status != status {
		h.t.Fatalf("%s: status %d, want %d; body %q", what, a.status, status, a.body)
	}
}

// follow resolves a Location against the URL it was answered for.
func follow(h *harness, base string, a answer) string {
	h.t.Helper()
	b, err := url.Parse(base)
	if err != nil {
		h.t.Fatal(err)
	}
	loc, err := b.Parse(a.header.Get("Location"))
	if err != nil {
		h.t.Fatal(err)
	}
	return loc.String()
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}

// challengeOf reads realm, service and scope of a Bearer challenge.
func challengeOf(t *testing.T, a answer) (realm, service, scope string) {
	t.Helper()
	v, ok := strings.CutPrefix(a.header.Get("WWW-Authenticate"), "Bearer ")
	if !ok {
		t.Fatalf("no Bearer challenge: %q", a.header.Get("WWW-Authenticate"))
	}
	for p := range strings.SplitSeq(v, ",") {
		k, val, _ := strings.Cut(p, "=")
		val = strings.Trim(val, `"`)
		switch k {
		case "realm":
			realm = val
		case "service":
			service = val
		case "scope":
			scope = val
		}
	}
	return realm, service, scope
}

// tokenURL is the URL Ollama builds from a challenge (registryChallenge.URL): the realm with service, scope, ts and a nonce, encoded by
// url.Values.Encode.
func tokenURL(t *testing.T, realm, service, scope string, ts time.Time) string {
	t.Helper()
	u, err := url.Parse(realm)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Add("service", service)
	q.Add("scope", scope)
	q.Add("ts", strconv.FormatInt(ts.Unix(), 10))
	q.Add("nonce", "bm9uY2Vub25jZW5vbmNl")
	u.RawQuery = q.Encode()
	return u.String()
}

const ollamaUA = "ollama/0.40.22 (arm64 darwin) Go/go1.25.5"

func TestR_OLL_011_TheStubChallengesAndGrantsOllamasSignedTokenRequest(t *testing.T) {
	h := start(t)
	manifest := "/v2/" + ModelSmol + "/manifests/" + TagSmol

	// Without a switch, as registry.ollama.ai: a client that is not Ollama reads, Ollama's GET is challenged, its HEAD is not.
	h.want(h.do(http.MethodGet, manifest, "User-Agent", "quader/0.1"), http.StatusOK, "a plain GET")
	h.want(h.do(http.MethodHead, manifest, "User-Agent", ollamaUA), http.StatusOK, "Ollama's HEAD")
	a := h.do(http.MethodGet, manifest, "User-Agent", ollamaUA)
	h.want(a, http.StatusUnauthorized, "Ollama's GET")
	realm, service, scope := challengeOf(t, a)
	if realm != h.run.URL+"/v2/token" || service != "ollama" || scope != "-" {
		t.Fatalf("challenge %q %q %q", realm, service, scope)
	}
	if !bytes.Contains(a.body, []byte(`"code":"UNAUTHORIZED"`)) {
		t.Fatalf("challenge body %s", a.body)
	}

	// Challenge: every request without a token, blobs too.
	h.stub.SetMode(Mode{Challenge: true})
	mf, err := h.stub.Manifest(ModelSmol, TagSmol)
	if err != nil {
		t.Fatal(err)
	}
	blob := "/v2/" + ModelSmol + "/blobs/" + mf.Layers[0].Digest
	h.want(h.do(http.MethodHead, blob), http.StatusUnauthorized, "a blob's HEAD under Challenge")
	h.want(h.do(http.MethodGet, manifest), http.StatusUnauthorized, "a plain GET under Challenge")

	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	u := tokenURL(t, realm, service, scope, h.now)
	// A key the stub does not know: 401 naming its fingerprint.
	a = h.do(http.MethodGet, u, "Authorization", Sign(key, u))
	h.want(a, http.StatusUnauthorized, "an unknown key")
	if !bytes.Contains(a.body, []byte(Fingerprint(pub))) {
		t.Fatalf("the refusal does not name the key: %s", a.body)
	}
	if err := h.stub.AddKey(AuthorizedKey(pub) + " quader-remote"); err != nil {
		t.Fatal(err)
	}
	// Each failure before the key: a changed query, a ts outside the window, another key's signature.
	h.want(h.do(http.MethodGet, strings.Replace(u, "service=ollama", "service=ollamb", 1), "Authorization", Sign(key, u)), http.StatusUnauthorized, "a changed query")
	late := tokenURL(t, realm, service, scope, h.now.Add(-TSWindow-time.Second))
	h.want(h.do(http.MethodGet, late, "Authorization", Sign(key, late)), http.StatusUnauthorized, "a ts 301 s old")
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	forged := Sign(other, u)
	forged = strings.SplitN(Sign(key, u), ":", 2)[0] + ":" + strings.SplitN(forged, ":", 2)[1]
	h.want(h.do(http.MethodGet, u, "Authorization", forged), http.StatusUnauthorized, "another key's signature")

	a = h.do(http.MethodGet, u, "Authorization", Sign(key, u))
	h.want(a, http.StatusOK, "the signed token request")
	var tok struct{ Token string }
	if err := json.Unmarshal(a.body, &tok); err != nil || tok.Token == "" {
		t.Fatalf("token answer %s: %v", a.body, err)
	}
	a = h.do(http.MethodGet, manifest, "Authorization", "Bearer "+tok.Token)
	h.want(a, http.StatusOK, "the manifest with the token")
	h.want(h.do(http.MethodGet, manifest, "Authorization", "Bearer nottheone"), http.StatusUnauthorized, "a token the stub did not issue")
	if got := h.stub.TokenRequests(); len(got) != 1 || got[0].Fingerprint != Fingerprint(pub) || got[0].Service != "ollama" || len(got[0].Scope) != 1 || got[0].Scope[0] != "-" {
		t.Fatalf("token requests %+v", got)
	}
	if n := h.stub.Counts().Sum(func(e stubkit.Entry) bool { return e.Kind == KindToken && e.Auth == "Signature" }); n != 5 {
		t.Fatalf("%d signed token requests counted under Signature, want 5", n)
	}

	// The realm elsewhere: the challenge names the other host, which answers the token request as well.
	h.stub.SetMode(Mode{Challenge: true, RealmElsewhere: true})
	a = h.do(http.MethodGet, manifest)
	if realm, _, _ := challengeOf(t, a); realm != h.run.AuthURL+"/v2/token" {
		t.Fatalf("realm %q, want the other host's", realm)
	}
}

func TestR_OLL_012_TheStubServesManifestsAsRegistryOllamaAiDoes(t *testing.T) {
	h := start(t)
	mf, err := h.stub.Manifest(ModelSmol, TagSmol)
	if err != nil {
		t.Fatal(err)
	}
	a := h.do(http.MethodGet, "/v2/"+ModelSmol+"/manifests/"+TagSmol)
	h.want(a, http.StatusOK, "the manifest")
	if ct := a.header.Get("Content-Type"); ct != MediaManifest {
		t.Fatalf("Content-Type %q", ct)
	}
	if a.header.Get("Docker-Content-Digest") != "" || a.header.Get("Vary") != "Accept, User-Agent" {
		t.Fatalf("headers %v", a.header)
	}
	if sum(a.body) != mf.Digest || !bytes.Equal(a.body, mf.Body) {
		t.Fatalf("the body's digest %s, want %s", sum(a.body), mf.Digest)
	}
	var doc struct {
		MediaType string       `json:"mediaType"`
		Config    Descriptor   `json:"config"`
		Layers    []Descriptor `json:"layers"`
	}
	if err := json.Unmarshal(a.body, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.MediaType != MediaManifest || doc.Config.MediaType != MediaConfig || len(doc.Layers) != 5 || doc.Layers[0].MediaType != MediaModel ||
		!strings.HasPrefix(doc.Layers[0].From, "/Users/") {
		t.Fatalf("document %+v", doc)
	}
	for _, d := range append([]Descriptor{doc.Config}, doc.Layers...) {
		b, err := h.stub.Blob(d.Digest)
		if err != nil || sum(b) != d.Digest || int64(len(b)) != d.Size {
			t.Fatalf("blob %s: %d bytes, %v", d.Digest, len(b), err)
		}
	}
	// The GGUF is one the model check reads as clean.
	gg, _ := h.stub.Blob(doc.Layers[0].Digest)
	if v, err := modelcheck.Check(t.Context(), source(gg), nil); err != nil || v.Format != malware.FormatGGUF || v.Verdict != malware.ModelClean {
		t.Fatalf("the model check of the GGUF: %+v, %v", v, err)
	}
	// A name in another case, latest and the digest name the same manifest; HEAD answers no body.
	for _, ref := range []string{"/v2/Library/SmolLM2/manifests/135M", "/v2/" + ModelSmol + "/manifests/latest", "/v2/" + ModelSmol + "/manifests/" + mf.Digest} {
		if a := h.do(http.MethodGet, ref); a.status != http.StatusOK || sum(a.body) != mf.Digest {
			t.Fatalf("%s: %d %s", ref, a.status, sum(a.body))
		}
	}
	if a := h.do(http.MethodHead, "/v2/"+ModelSmol+"/manifests/"+TagSmol); a.status != http.StatusOK || len(a.body) != 0 || a.header.Get("Content-Length") != strconv.Itoa(len(mf.Body)) {
		t.Fatalf("HEAD: %d %v", a.status, a.header)
	}

	// The list: children without a size, each served as a blob of the model.
	list, err := h.stub.Manifest(ModelList, "latest")
	if err != nil {
		t.Fatal(err)
	}
	a = h.do(http.MethodGet, "/v2/"+ModelList+"/manifests/latest")
	if a.status != http.StatusOK || a.header.Get("Content-Type") != MediaList || bytes.Contains(a.body, []byte(`"size"`)) {
		t.Fatalf("the list: %d %q %s", a.status, a.header.Get("Content-Type"), a.body)
	}
	if len(list.Children) != 2 || list.Children[0].Runner != "llamacpp" || list.Children[1].Runner != "mlx" {
		t.Fatalf("children %+v", list.Children)
	}
	for _, c := range list.Children {
		head := h.do(http.MethodHead, "/v2/"+ModelList+"/blobs/"+c.Digest)
		h.want(head, http.StatusOK, "a child's HEAD")
		b, _ := h.stub.Blob(c.Digest)
		var child struct{ Layers []Descriptor }
		if err := json.Unmarshal(b, &child); err != nil || len(child.Layers) < 3 || head.header.Get("Content-Length") != strconv.Itoa(len(b)) {
			t.Fatalf("child %s: %s, %v", c.Digest, b, err)
		}
	}

	// What registry.ollama.ai does not answer.
	for _, p := range []string{"/v2/", "/v2/_catalog", "/v2/" + ModelSmol + "/tags/list"} {
		h.want(h.do(http.MethodGet, p), http.StatusNotFound, p)
	}
	for _, p := range []string{"/v2/" + ModelSmol + "/manifests/nosuchtag", "/v2/library/nosuchmodel/manifests/latest"} {
		a := h.do(http.MethodGet, p)
		if a.status != http.StatusNotFound || !bytes.Contains(a.body, []byte(`"code":"MANIFEST_UNKNOWN"`)) {
			t.Fatalf("%s: %d %s", p, a.status, a.body)
		}
	}
	h.stub.SetMode(Mode{Gone: []string{"Library/SmolLM2"}})
	h.want(h.do(http.MethodGet, "/v2/"+ModelSmol+"/manifests/"+TagSmol), http.StatusNotFound, "a gone model")
	h.stub.SetMode(Mode{Down: true})
	h.want(h.do(http.MethodGet, "/v2/"+ModelSmol+"/manifests/"+TagSmol), http.StatusServiceUnavailable, "down")
	h.stub.SetMode(Mode{})
	h.want(h.do(http.MethodPut, "/v2/"+ModelSmol+"/manifests/"+TagSmol), http.StatusMethodNotAllowed, "a push")

	// A moved tag: a new digest under the tag, latest and the old digest unchanged.
	moved, err := h.stub.MoveTag(ModelSmol, TagSmol)
	if err != nil || moved == mf.Digest {
		t.Fatalf("MoveTag: %s, %v", moved, err)
	}
	if a := h.do(http.MethodGet, "/v2/"+ModelSmol+"/manifests/"+TagSmol); sum(a.body) != moved {
		t.Fatalf("the moved tag serves %s, want %s", sum(a.body), moved)
	}
	if a := h.do(http.MethodGet, "/v2/"+ModelSmol+"/manifests/latest"); sum(a.body) != mf.Digest {
		t.Fatalf("latest moved with %s", TagSmol)
	}
	if a := h.do(http.MethodGet, "/v2/"+ModelSmol+"/manifests/"+mf.Digest); a.status != http.StatusOK {
		t.Fatalf("the old digest: %d", a.status)
	}
}

type source []byte

func (s source) Size() int64 { return int64(len(s)) }
func (s source) Open(_ context.Context, off, n int64) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s[off : off+n])), nil
}

func TestR_OLL_013_TheStubsBlobsRedirectToTheObjectStore(t *testing.T) {
	h := start(t)
	mf, err := h.stub.Manifest(ModelSmol, TagSmol)
	if err != nil {
		t.Fatal(err)
	}
	gg := mf.Layers[0]
	blob := h.run.URL + "/v2/" + ModelSmol + "/blobs/" + gg.Digest
	if a := h.do(http.MethodHead, blob); a.status != http.StatusOK || a.header.Get("Content-Length") != strconv.Itoa(GGUFSize) {
		t.Fatalf("HEAD: %d %v", a.status, a.header)
	}
	a := h.do(http.MethodGet, blob, "Authorization", "Bearer anything")
	h.want(a, http.StatusTemporaryRedirect, "the blob's GET")
	link := follow(h, blob, a)
	if !strings.HasPrefix(link, h.run.R2URL+"/ollama/docker/registry/v2/blobs/sha256/") || !strings.Contains(link, "X-Amz-Expires=86400") {
		t.Fatalf("Location %s", link)
	}
	a = h.do(http.MethodGet, link)
	if a.status != http.StatusOK || sum(a.body) != gg.Digest || len(a.body) != GGUFSize {
		t.Fatalf("the object store: %d, %d bytes", a.status, len(a.body))
	}
	if a := h.do(http.MethodGet, link, "Range", "bytes=4-7"); a.status != http.StatusPartialContent || string(a.body) != "\x03\x00\x00\x00" {
		t.Fatalf("a range: %d %q", a.status, a.body)
	}
	// The object store takes no credential, no altered link and no link past its day.
	h.want(h.do(http.MethodGet, link, "Authorization", "Bearer anything"), http.StatusBadRequest, "a credential at the object store")
	h.want(h.do(http.MethodGet, strings.Replace(link, "X-Amz-Signature=", "X-Amz-Signature=0", 1)), http.StatusForbidden, "an altered link")
	h.now = h.now.Add(LinkLife + time.Second)
	h.want(h.do(http.MethodGet, link), http.StatusForbidden, "an expired link")
	h.now = time.Now()

	h.stub.SetMode(Mode{Corrupt: []string{gg.Digest}})
	a = h.do(http.MethodGet, follow(h, blob, h.do(http.MethodGet, blob)))
	if a.status != http.StatusOK || len(a.body) != GGUFSize || sum(a.body) == gg.Digest {
		t.Fatalf("a corrupt blob: %d, %d bytes, digest kept: %v", a.status, len(a.body), sum(a.body) == gg.Digest)
	}
	h.want(h.do(http.MethodHead, h.run.URL+"/v2/"+ModelSmol+"/blobs/sha256:"+strings.Repeat("0", 64)), http.StatusNotFound, "an unknown blob")
	if n := h.stub.Counts().WithAuth(DefaultR2Host, ""); n != 5 {
		t.Fatalf("%d requests without a credential at the object store, want 5", n)
	}
}

func TestR_OLL_014_TheStubServesHuggingFacesOllamaView(t *testing.T) {
	h := start(t)
	mf, err := h.stub.Manifest(HubModel, "latest")
	if err != nil {
		t.Fatal(err)
	}
	// hf.co redirects to the Hub.
	start := h.run.HFCoURL + "/v2/" + HubModel + "/manifests/Q4_K_M"
	a := h.do(http.MethodGet, start)
	h.want(a, http.StatusTemporaryRedirect, "hf.co")
	manifest := follow(h, start, a)
	if manifest != h.run.HubURL+"/v2/"+HubModel+"/manifests/Q4_K_M" {
		t.Fatalf("hf.co's Location %s", manifest)
	}
	a = h.do(http.MethodGet, manifest)
	if a.status != http.StatusOK || a.header.Get("Content-Type") != "application/json; charset=utf-8" || sum(a.body) != mf.Digest {
		t.Fatalf("the Hub's manifest: %d %q", a.status, a.header.Get("Content-Type"))
	}
	if !bytes.HasPrefix(a.body, []byte(`{"schemaVersion":2,"mediaType":"`+MediaManifest+`","config":{"digest":`)) {
		t.Fatalf("the Hub's document %s", a.body)
	}
	// latest is Q4_K_M; Q8_0 is another manifest; another case of the name redirects to the canonical one.
	if a := h.do(http.MethodGet, h.run.HubURL+"/v2/"+HubModel+"/manifests/latest"); sum(a.body) != mf.Digest {
		t.Fatal("latest is not the default quantisation")
	}
	if q8, _ := h.stub.Manifest(HubModel, "Q8_0"); q8.Digest == mf.Digest || q8.Layers[0].Digest == mf.Layers[0].Digest {
		t.Fatal("Q8_0 is Q4_K_M")
	}
	lower := h.run.HubURL + "/v2/" + strings.ToLower(HubModel) + "/manifests/Q4_K_M"
	a = h.do(http.MethodGet, lower)
	if a.status != http.StatusTemporaryRedirect || follow(h, lower, a) != manifest {
		t.Fatalf("another case: %d %s", a.status, a.header.Get("Location"))
	}
	a = h.do(http.MethodGet, h.run.HubURL+"/v2/"+HubModel+"/manifests/Q9_X")
	if a.status != http.StatusBadRequest || !bytes.Contains(a.body, []byte("not a valid quantization")) {
		t.Fatalf("an unknown quantisation: %d %s", a.status, a.body)
	}
	for _, name := range []string{HubPrivate, "acme/nothing-GGUF"} {
		a := h.do(http.MethodGet, h.run.HubURL+"/v2/"+name+"/manifests/latest")
		if a.status != http.StatusUnauthorized || a.header.Get("WWW-Authenticate") != `Bearer realm="Authentication required", charset="UTF-8"` {
			t.Fatalf("%s: %d %v", name, a.status, a.header)
		}
	}

	// The generated blobs answer 200 with their body and a Location of their own.
	for _, d := range []Descriptor{mf.Config, mf.Layers[1], mf.Layers[2]} {
		a := h.do(http.MethodGet, h.run.HubURL+"/v2/"+HubModel+"/blobs/"+d.Digest)
		if a.status != http.StatusOK || sum(a.body) != d.Digest || !strings.HasPrefix(a.header.Get("Location"), "?__sign=") {
			t.Fatalf("generated blob %s: %d %v", d.MediaType, a.status, a.header)
		}
	}
	// The template is registry.ollama.ai's blob.
	if smol, _ := h.stub.Manifest(ModelSmol, TagSmol); smol.Layers[2].Digest != mf.Layers[1].Digest {
		t.Fatal("the Hub's template is not the registry's")
	}
	// The GGUF: 307 to resolve, 302 to the CDN, the bytes there; no credential at the CDN.
	blob := h.run.HubURL + "/v2/" + HubModel + "/blobs/" + mf.Layers[0].Digest
	a = h.do(http.MethodGet, blob)
	h.want(a, http.StatusTemporaryRedirect, "the GGUF")
	resolve := follow(h, blob, a)
	if resolve != h.run.HubURL+"/"+HubModel+"/resolve/main/SmolLM2-135M-Instruct-Q4_K_M.gguf" {
		t.Fatalf("resolve %s", resolve)
	}
	a = h.do(http.MethodGet, resolve)
	h.want(a, http.StatusFound, "resolve")
	cdn := follow(h, resolve, a)
	if !strings.HasPrefix(cdn, h.run.CDNURL+"/") {
		t.Fatalf("the CDN link %s", cdn)
	}
	if a := h.do(http.MethodGet, cdn); a.status != http.StatusOK || sum(a.body) != mf.Layers[0].Digest {
		t.Fatalf("the CDN: %d", a.status)
	}
	h.want(h.do(http.MethodGet, cdn, "Authorization", "Bearer x"), http.StatusBadRequest, "a credential at the CDN")
	h.want(h.do(http.MethodGet, strings.Replace(cdn, "Signature=", "Signature=0", 1)), http.StatusForbidden, "an altered CDN link")
}

func TestR_OLL_021_TheStubsProxyTunnelsConnectOnly(t *testing.T) {
	h := start(t)
	var d net.Dialer
	h.stub.cfg.ProxyDial = func(network, addr string) (net.Conn, error) { return h.run.DialContext(t.Context(), network, addr) }
	p, err := h.stub.StartProxy("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	proxyURL, _ := url.Parse(p.URL)
	tr := &http.Transport{TLSClientConfig: h.ss.ClientConfig(), Proxy: http.ProxyURL(proxyURL)}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	resp, err := c.Get(h.run.URL + "/v2/" + ModelSmol + "/manifests/" + TagSmol)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("through the proxy: %d", resp.StatusCode)
	}
	counts := h.stub.Counts()
	if n := counts.Sum(func(e stubkit.Entry) bool {
		return e.Kind == KindConnect && e.Host == h.run.Host && e.Statuses["200"] == 1
	}); n != 1 {
		t.Fatalf("CONNECTs counted: %+v", counts.Entries)
	}
	// A plain request to the proxy is refused.
	conn, err := d.DialContext(t.Context(), "tcp", p.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = fmt.Fprintf(conn, "GET http://example.invalid/ HTTP/1.1\r\nHost: example.invalid\r\n\r\n")
	r, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Body.Close()
	if r.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("a GET to the proxy: %d", r.StatusCode)
	}
}

func TestR_OLL_012_TheStubsControlAPI(t *testing.T) {
	h := start(t)
	ctl := func(method, p, body string, token string) answer {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, h.run.URL+"/-/stub/"+p, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := h.c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return answer{status: resp.StatusCode, body: b}
	}
	h.want(ctl(http.MethodGet, "counts", "", "wrong"), http.StatusUnauthorized, "a wrong control token")
	h.do(http.MethodGet, "/v2/"+ModelSmol+"/manifests/"+TagSmol)
	var counts stubkit.Counts
	if a := ctl(http.MethodGet, "counts", "", "ctl"); json.Unmarshal(a.body, &counts) != nil || counts.OfKind(KindManifest, http.MethodGet) != 1 || counts.Total() != 1 {
		t.Fatalf("counts %s", a.body)
	}
	h.want(ctl(http.MethodPost, "mode", `{"challenge":true}`, "ctl"), http.StatusOK, "set the mode")
	if !h.stub.Mode().Challenge {
		t.Fatal("the mode was not set")
	}
	h.want(ctl(http.MethodPost, "mode", `{"challenge":true,"nope":1}`, "ctl"), http.StatusBadRequest, "an unknown field")
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	h.want(ctl(http.MethodPost, "keys", `{"publicKey":"`+AuthorizedKey(pub)+`"}`, "ctl"), http.StatusNoContent, "add a key")
	h.want(ctl(http.MethodPost, "keys", `{"publicKey":"ssh-rsa AAAAB3"}`, "ctl"), http.StatusBadRequest, "an RSA key")
	a := ctl(http.MethodPost, "tags/move", `{"name":"library/smollm2","tag":"135m"}`, "ctl")
	var moved struct{ Digest string }
	if a.status != http.StatusOK || json.Unmarshal(a.body, &moved) != nil || !strings.HasPrefix(moved.Digest, "sha256:") {
		t.Fatalf("move: %d %s", a.status, a.body)
	}
	h.want(ctl(http.MethodPost, "tags/move", `{"name":"library/nothing","tag":"x"}`, "ctl"), http.StatusNotFound, "move an unknown tag")
	h.want(ctl(http.MethodPost, "reset?all=true", "", "ctl"), http.StatusNoContent, "reset all")
	if h.stub.Mode().Challenge || h.stub.Counts().Total() != 0 {
		t.Fatal("reset all kept the mode or the counts")
	}
	if mf, _ := h.stub.Manifest(ModelSmol, TagSmol); mf.Digest == moved.Digest {
		t.Fatal("reset all kept the moved tag")
	}
}

// Sign, AuthorizedKey and Fingerprint are what Ollama's auth.Sign makes with golang.org/x/crypto/ssh: the authorized key's second field,
// a colon, and the base64 of the signature's blob; ed25519 signs deterministically, so the values are equal byte for byte.
func TestR_OLL_011_TheStubsSignatureIsOllamas(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	u := "https://ollama.localhost:8443/v2/token?nonce=bm9uY2U&scope=-&service=ollama&ts=1765497600"
	sig, err := signer.Sign(rand.Reader, signedText(u))
	if err != nil {
		t.Fatal(err)
	}
	authorized := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	want := strings.Fields(authorized)[1] + ":" + base64.StdEncoding.EncodeToString(sig.Blob)
	pub, _ := key.Public().(ed25519.PublicKey)
	if got := Sign(key, u); got != want {
		t.Fatalf("Sign %s, want %s", got, want)
	}
	if AuthorizedKey(pub) != authorized || Fingerprint(pub) != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Fatalf("key %s / %s, want %s / %s", AuthorizedKey(pub), Fingerprint(pub), authorized, ssh.FingerprintSHA256(signer.PublicKey()))
	}
	if _, err := verify(want, u, "1765497600", time.Unix(1765497600, 0)); err != nil {
		t.Fatal(err)
	}
}
