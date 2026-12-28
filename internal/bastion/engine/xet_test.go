package engine

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
	"github.com/guided-traffic/quader/internal/qname"
)

// Xet reads at a Bastion (R-BAS-019, R-BAS-052, Q-BAS-570, formats/huggingface.md R-HF-034). Over the double of the main
// installation; payloads are bytes to a few hundred KiB.

const (
	xetRepo   = "team/hf-local"
	xetCommit = "0123456789abcdef0123456789abcdef01234567"
)

// xetBase is the path of a Xet read of the model acme/tiny at xetCommit in xetRepo.
func xetBase() string {
	return "/api/huggingface/" + xetRepo + "/api/xet/read/acme/tiny/" + xetCommit + "/"
}

// xetTokenOf issues a Xet token of the main installation's token service for the model, valid from issued.
func xetTokenOf(t *testing.T, issued time.Time) string {
	t.Helper()
	tok, _, err := registrySigner(t).IssueXet(registrytoken.XetRequest{
		PrincipalKind: "user", PrincipalID: "0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a10", Endpoint: "default",
		Binding: registrytoken.Binding{TokenID: "0192f0c4-0000-7000-8000-000000000009", TokenType: "pat", SecretSHA256: sha256.Sum256([]byte("qdr_pat_x"))},
		Repo:    qname.Repo{Project: "team", Key: "hf-local"}, Model: "acme/tiny", Access: registrytoken.XetRead,
	}, issued)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// TestR_HF_034_TheXetReadPathsAreTheFormatsRoutes: the Bastion names the Hugging Face format and its Xet read paths without linking
// its code (R-BAS-001); the format's xorb and reconstruction routes are the ones the names describe, the xorb's with a download grant
// and the reconstructions' with a Xet token, a model's and its dataset twin's (R-HF-042).
func TestR_HF_034_TheXetReadPathsAreTheFormatsRoutes(t *testing.T) {
	f, ok := formats.Lookup(xetFormat)
	if !ok {
		t.Fatalf("no format %q", xetFormat)
	}
	var xorbs, tokens int
	for _, r := range f.Routes() {
		if !strings.HasPrefix(r.Template, "/"+xetReadPrefix) {
			continue
		}
		if r.Method != http.MethodGet || r.Kind != formats.Volatile || !r.XetToken {
			t.Errorf("%s %s: kind %v, Xet token %v", r.Method, r.Template, r.Kind, r.XetToken)
		}
		switch {
		case strings.HasSuffix(r.Template, "/"+xorbSegment+"/{hash}/{n}") && r.DownloadGrant:
			xorbs++
		case strings.Contains(r.Template, "/reconstructions/"):
			tokens++
		}
	}
	if xorbs != 2 || tokens != 4 {
		t.Fatalf("the format's Xet reads: %d xorb routes with a grant, %d reconstructions", xorbs, tokens)
	}
}

// TestR_HF_034_AXorbsNumberIsDigitsAlone: the number of a xorb's link reads as the main installation's route reads it, without a
// sign and without a leading zero.
func TestR_HF_034_AXorbsNumberIsDigitsAlone(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	for num, want := range map[string]int64{"0": 0, "1": 1, "17": 17} {
		if got, n, ok := xorbOf("x/" + xorbSegment + "/" + sha + "/" + num); !ok || got != sha || n != want {
			t.Errorf("%q: %q %d %v", num, got, n, ok)
		}
	}
	for _, num := range []string{"+1", "-1", "-0", "01", "", "1a"} {
		if _, n, ok := xorbOf("x/" + xorbSegment + "/" + sha + "/" + num); ok {
			t.Errorf("%q is read as the xorb %d", num, n)
		}
	}
}

// TestR_BAS_019_AXetTokenIsTheCredentialOfAXetRead: on a Xet read of a Hugging Face repository the Xet token of the main installation's
// token service is a credential (Q-BAS-570): forwarded unchanged, its answers kept for no one, so every reconstruction costs the main
// installation its request. The same token on another path of the format, a registry token that is no Xet token on the Xet path and a
// value outside the form are refused without a request; an expired Xet token is refused without a request and without counting a failed
// authentication. Unit tier, milliseconds; no payload.
func TestR_BAS_019_AXetTokenIsTheCredentialOfAXetRead(t *testing.T) {
	h := newHarness(t, options{})
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		return resp(http.StatusOK, marking(iface.ClassPass, iface.ReadFull, xetRepo, tokenSubject("xt", nil)),
			http.Header{"Content-Type": {"application/json"}, "Cache-Control": {"no-store"}}, `{"terms":[]}`), nil
	}
	tok := xetTokenOf(t, epoch)
	recon := xetBase() + "v1/reconstructions/" + strings.Repeat("a", 64)
	for i := range 2 {
		if w := h.get(recon, "Authorization", bearer(tok)); w.Code != http.StatusOK || w.Body.String() != `{"terms":[]}` {
			t.Fatalf("reconstruction %d: %d %s", i, w.Code, w.Body)
		}
	}
	reqs := h.main.requests()
	if len(reqs) != 2 || reqs[0].Header.Get("Authorization") != bearer(tok) || reqs[0].Source.MaxSize != 0 {
		t.Fatalf("the reconstructions' requests: %+v", reqs)
	}
	if a := h.e.answers.credential(t.Context(), credentialKey(tok)); a != nil {
		t.Fatalf("an answer was kept for a Xet token: %+v", a)
	}

	user, _ := registryTokens(t)
	before, failed := h.main.count(), h.guard.failedCount()
	for name, c := range map[string]struct{ path, auth string }{
		"the Xet token on resolve":       {"/api/huggingface/" + xetRepo + "/acme/tiny/resolve/main/model.gguf", bearer(tok)},
		"a registry token on a Xet read": {recon, bearer(user)},
		"a value outside the form":       {recon, bearer(iface.RegistryTokenPrefix + "!!")},
		"the Xet token as Basic":         {recon, "Basic " + basicPassword(tok)},
	} {
		if w := h.get(c.path, "Authorization", c.auth); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if h.main.count() != before || h.guard.failedCount() != failed {
		t.Fatalf("refused tokens: %d requests, %d failed authentications", h.main.count()-before, h.guard.failedCount()-failed)
	}
	expired := xetTokenOf(t, epoch.Add(-time.Hour))
	if w := h.get(recon, "Authorization", bearer(expired)); w.Code != http.StatusUnauthorized {
		t.Fatalf("an expired Xet token: %d %s", w.Code, w.Body)
	}
	if h.main.count() != before || h.guard.failedCount() != failed {
		t.Fatalf("an expired Xet token: %d requests, %d failed authentications", h.main.count()-before, h.guard.failedCount()-failed)
	}
}

// basicPassword is the Basic credential of the user hf and the password pw.
func basicPassword(pw string) string {
	return base64.StdEncoding.EncodeToString([]byte("hf:" + pw))
}

// xorbOfFile is the xorb n of a file, the range [first, last] of it, as the main installation synthesizes it.
func xorbOfFile(t *testing.T, file []byte, n, first, last int64) []byte {
	t.Helper()
	size := int64(len(file))
	off, length := xet.SynthFileRange(size, n, first, last)
	var out bytes.Buffer
	if err := xet.WriteSynthXorb(&out, bytes.NewReader(file[off:off+length]), size, n, first, last); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// TestR_HF_034_ABastionSynthesizesAXorbFromTheFileItKeeps: a xorb's link with its grant is forwarded with the ask for the source and the
// caller's range; the stored file the main installation answers with is kept under its SHA-256, and the xorb is synthesized from it to
// the byte of the main installation's own xorb (Q-BAS-570). The next xorb request of the file, with another grant and another range,
// costs one conditional request, which the main installation answers 304, and is served from the kept file; a range that is not one
// range of the xorb answers 416. A file above the ask is answered by the main installation's own xorb, passed through. Unit tier,
// milliseconds; one file of 200 KiB, four chunks.
func TestR_HF_034_ABastionSynthesizesAXorbFromTheFileItKeeps(t *testing.T) {
	h := newHarness(t, options{})
	file := bytes.Repeat([]byte("quader xet "), 200<<10/11)
	sum := sha(file)
	etag := `"` + sum + `"`
	var own []byte // the main installation's own xorb of a file above the ask
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		sub := tokenSubject("gr", nil)
		switch {
		case own != nil:
			return resp(http.StatusPartialContent, marking(iface.ClassPass, iface.ReadFull, xetRepo, sub),
				http.Header{"Content-Type": {"application/octet-stream"}, "Content-Range": {"bytes 0-9/99"}}, string(own)), nil
		case f.IfNoneMatch == etag:
			return resp(http.StatusNotModified, marking(iface.ClassArtifact, iface.ReadFull, xetRepo, sub), http.Header{"Etag": {etag}}, ""), nil
		}
		return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, xetRepo, sub),
			http.Header{"Etag": {etag}, "Content-Type": {"application/octet-stream"}}, string(file)), nil
	}
	xorb := xetBase() + "xorbs/" + sum + "/0"
	_, _, xorbBytes := xet.SynthXorbSpan(int64(len(file)), 0)

	first := xorb + "?" + grantQuery(epoch.Add(time.Hour))
	w := h.get(first, "Range", "bytes=0-70000")
	if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), xorbOfFile(t, file, 0, 0, 70000)) {
		t.Fatalf("the first xorb: %d, %d bytes", w.Code, w.Body.Len())
	}
	if got := w.Header().Get("Content-Range"); got != "bytes 0-70000/"+strconv.FormatInt(xorbBytes, 10) {
		t.Fatalf("Content-Range %q", got)
	}
	other := xorb + "?" + strings.Replace(grantQuery(epoch.Add(time.Hour)), "0b6f2c1e", "1c7f3d2f", 1)
	if w := h.get(other, "Range", "bytes=65544-"); w.Code != http.StatusPartialContent ||
		!bytes.Equal(w.Body.Bytes(), xorbOfFile(t, file, 0, 65544, xorbBytes-1)) {
		t.Fatalf("another grant's range: %d, %d bytes", w.Code, w.Body.Len())
	}
	if w := h.get(other); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), xorbOfFile(t, file, 0, 0, xorbBytes-1)) {
		t.Fatalf("the whole xorb: %d, %d bytes", w.Code, w.Body.Len())
	}
	reqs := h.main.requests()
	if len(reqs) != 3 || reqs[0].Target != first || reqs[0].Source.MaxSize != int64(h.e.cfg.Cache.MaxObjectBytes) ||
		reqs[0].SourceRange != "bytes=0-70000" || reqs[1].Kind != mainclient.KindConditional || reqs[1].INM != etag ||
		reqs[1].Target != other || reqs[1].SourceRange != "bytes=65544-" || reqs[2].SourceRange != "" {
		t.Fatalf("the xorbs' requests: %+v", reqs)
	}
	if w := h.get(other, "Range", "bytes=0-1,4-5"); w.Code != http.StatusRequestedRangeNotSatisfiable ||
		w.Header().Get("Content-Range") != "bytes */"+strconv.FormatInt(xorbBytes, 10) {
		t.Fatalf("several ranges: %d %v", w.Code, w.Header())
	}

	own = []byte("own xorb!!")
	big := xetBase() + "xorbs/" + strings.Repeat("b", 64) + "/3?" + grantQuery(epoch.Add(time.Hour))
	if w := h.get(big, "Range", "bytes=0-9"); w.Code != http.StatusPartialContent || w.Body.String() != string(own) {
		t.Fatalf("a xorb of a file above the ask: %d %s", w.Code, w.Body)
	}
	if last := h.main.requests()[len(h.main.requests())-1]; last.SourceRange != "bytes=0-9" || last.Source.MaxSize == 0 {
		t.Fatalf("the request of a file above the ask: %+v", last)
	}
}

// TestR_BAS_021_AXorbIsKeptAsTheFileWhateverNamesIt: the cache target of a xorb is the repository and the file's SHA-256 (Q-BAS-570),
// so two models, two commits and two xorbs of one file share one copy, and the path of another repository does not; a HEAD, a xorb
// without a grant and a malformed xorb path keep the request's own target. Unit tier, microseconds.
func TestR_BAS_021_AXorbIsKeptAsTheFileWhateverNamesIt(t *testing.T) {
	sum := strings.Repeat("c", 64)
	target := func(method, path string) (string, bool) {
		q := &rq{r: httptest.NewRequest(method, "https://packages.example.com"+path, nil), fam: familyAPI}
		q.format, q.repo, _ = classifyPath(q.r.URL.EscapedPath())
		q.target = q.r.URL.EscapedPath()
		if g, present, ok := grantCredential(q.r, false); present {
			q.cred, q.credOK, q.hasAuth = g, ok, true
			q.target = grantTarget(q.r)
		}
		readXet(q)
		return q.target, q.xorb != nil
	}
	grant := "?" + grantQuery(epoch.Add(time.Hour))
	a, okA := target(http.MethodGet, "/api/huggingface/team/hf-local/api/xet/read/acme/tiny/"+xetCommit+"/xorbs/"+sum+"/0"+grant)
	b, okB := target(http.MethodGet, "/api/huggingface/team/hf-local/api/xet/read/other/"+strings.Repeat("e", 40)+"/xorbs/"+sum+"/7"+grant)
	c, _ := target(http.MethodGet, "/api/huggingface/team/hf-other/api/xet/read/acme/tiny/"+xetCommit+"/xorbs/"+sum+"/0"+grant)
	if !okA || !okB || a != b || a != xorbTarget(xetRepo, sum) || c == a {
		t.Fatalf("targets %q %q %q", a, b, c)
	}
	for _, p := range []struct{ method, path string }{
		{http.MethodHead, "/api/huggingface/team/hf-local/api/xet/read/acme/tiny/" + xetCommit + "/xorbs/" + sum + "/0" + grant},
		{http.MethodGet, "/api/huggingface/team/hf-local/api/xet/read/acme/tiny/" + xetCommit + "/xorbs/" + sum + "/0"},
		{http.MethodGet, "/api/huggingface/team/hf-local/api/xet/read/acme/tiny/" + xetCommit + "/xorbs/" + sum + "/01" + grant},
		{http.MethodGet, "/api/huggingface/team/hf-local/api/xet/read/acme/tiny/" + xetCommit + "/xorbs/" + strings.ToUpper(sum) + "/0" + grant},
		{http.MethodGet, "/api/npm/team/hf-local/api/xet/read/acme/tiny/" + xetCommit + "/xorbs/" + sum + "/0" + grant},
	} {
		if got, ok := target(p.method, p.path); ok || strings.Contains(got, xetSourceMark) {
			t.Errorf("%s %s: kept as %q", p.method, p.path, got)
		}
	}
}

// TestR_BAS_032_AXorbOfAReplacedFileIsServedFromTheMainInstallation: a kept file whose object was replaced in the store gives a xorb no
// byte of the replacement. Found in a later segment, the transfer is cut after the good ones and the next xorb is served from the main
// installation, which keeps the file again; found before the first byte, the xorb itself is served from there. Unit tier,
// milliseconds; one file of 600 KiB, three segments.
func TestR_BAS_032_AXorbOfAReplacedFileIsServedFromTheMainInstallation(t *testing.T) {
	h := newHarness(t, options{})
	file := bytes.Repeat([]byte("quader xet "), 600<<10/11)
	sum := sha(file)
	etag := `"` + sum + `"`
	h.main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		sub := tokenSubject("gr", nil)
		if f.IfNoneMatch == etag {
			return resp(http.StatusNotModified, marking(iface.ClassArtifact, iface.ReadFull, xetRepo, sub), http.Header{"Etag": {etag}}, ""), nil
		}
		return resp(http.StatusOK, marking(iface.ClassArtifact, iface.ReadFull, xetRepo, sub),
			http.Header{"Etag": {etag}, "Content-Type": {"application/octet-stream"}}, string(file)), nil
	}
	_, _, xorbBytes := xet.SynthXorbSpan(int64(len(file)), 0)
	link := xetBase() + "xorbs/" + sum + "/0?" + grantQuery(epoch.Add(time.Hour))
	whole := xorbOfFile(t, file, 0, 0, xorbBytes-1)
	good := func(when string, requests int) {
		t.Helper()
		if w := h.get(link); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), whole) {
			t.Fatalf("%s: %d, %d bytes, the file's own: %v", when, w.Code, w.Body.Len(), bytes.Equal(w.Body.Bytes(), whole))
		}
		if n := h.main.count(); n != requests {
			t.Fatalf("%s: %d requests, want %d", when, n, requests)
		}
	}
	replace := func(at int) {
		t.Helper()
		other := bytes.Clone(file)
		other[at] ^= 0xff
		h.cache.putRaw(sum, other)
	}
	kept := func() {
		t.Helper()
		eventuallyTrue(t, 10*time.Second, "the fill's entry", func() bool { return h.cache.entryCount() == 1 })
	}
	good("the fill", 1)
	kept()
	// The fill left the segments' digests, so the last segment is found when it is reached and no whole read precedes the xorb.
	replace(len(file) - 1)
	w, done := serveAsync(h, link)
	if !waitDone(t, done) {
		t.Error("the transfer was not cut")
	}
	_, got := w.got()
	if n := len(got); n == 0 || n >= len(whole) || !bytes.Equal(got, whole[:n]) {
		t.Fatalf("the cut transfer: %d bytes of %d", n, len(whole))
	}
	good("after the cut", 3) // the conditional request of the cut transfer, then a miss
	kept()
	good("the kept file", 4)
	replace(0)
	good("replaced, found before the first byte", 6) // the conditional request, then the file
}
