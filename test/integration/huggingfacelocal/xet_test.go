//go:build integration

package huggingfacelocal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// requestURI is the path and query of a URL Quader handed out, for testenv's requests to the replica.
func requestURI(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u.RequestURI()
}

// xetRead is a Xet read as huggingface_hub and hf_xet make one: the token route of the HEAD's Link with the caller's token, the
// reconstruction with the Xet token, each term's link without a credential by its url_range. It returns the bytes and the links.
func (e *env) xetRead(caller, link, sum string) ([]byte, []string) {
	t := e.t
	t.Helper()
	tokenURL, ok := strings.CutSuffix(strings.TrimPrefix(link, "<"), `>; rel="xet-auth"`)
	if !ok {
		t.Fatalf("Link %q", link)
	}
	a := e.st.Do(e.r, http.MethodGet, requestURI(t, tokenURL), caller, nil)
	var tok struct {
		AccessToken string `json:"accessToken"`
		CasURL      string `json:"casUrl"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil {
		t.Fatalf("token: %d %s", a.Status, a.Body)
	}
	a = e.st.Do(e.r, http.MethodGet, requestURI(t, tok.CasURL+"/v1/reconstructions/"+sum), tok.AccessToken, nil)
	var rec struct {
		Offset int64 `json:"offset_into_first_range"`
		Terms  []struct {
			Hash string `json:"hash"`
		} `json:"terms"`
		FetchInfo map[string][]struct {
			URL      string                     `json:"url"`
			URLRange struct{ Start, End int64 } `json:"url_range"`
		} `json:"fetch_info"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &rec) != nil || len(rec.Terms) == 0 {
		t.Fatalf("reconstruction: %d %s", a.Status, a.Body)
	}
	var out []byte
	var links []string
	for _, term := range rec.Terms {
		fi := rec.FetchInfo[term.Hash][0]
		links = append(links, fi.URL)
		rng := "bytes=" + strconv.FormatInt(fi.URLRange.Start, 10) + "-" + strconv.FormatInt(fi.URLRange.End, 10)
		x := e.st.Do(e.r, http.MethodGet, requestURI(t, fi.URL), "", nil, "Range", rng)
		if x.Status != http.StatusPartialContent {
			t.Fatalf("xorb: %d %s", x.Status, x.Body)
		}
		xb, err := xet.ReadXorb(bytes.NewReader(x.Body))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range xb.Chunks {
			out = append(out, x.Body[c.Offset+xet.ChunkHeaderSize:c.Offset+xet.ChunkHeaderSize+int64(c.Header.CompressedLen)]...)
		}
	}
	return out[rec.Offset:], links
}

// pattern is a file of n bytes whose byte i is i·31 mod 251.
func pattern(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i * 31 % 251)
	}
	return string(b)
}

// TestR_HF_034_ALocalFileIsReadByXet: with the threshold at 1 MiB, a HEAD of a local file of 2 MiB carries X-Xet-Hash and the Link to the
// token route of its commit, and one of 512 KiB neither (R-HF-033); the token, the reconstruction and its links read the stored file to
// its bytes; a link whose grant ended with its Quader token answers 403 (R-HF-034). Integration; one commit of 2.5 MiB, about 3 s beside
// the stack's start, 2.5 s of it the wait for the grant's end.
func TestR_HF_034_ALocalFileIsReadByXet(t *testing.T) {
	e := newEnv(t, "QUADER_HUGGINGFACE_XET_READ_THRESHOLD=1MiB")
	big := pattern(2 << 20)
	e.commit(first, "", "main", file{path: "model.safetensors", body: big, lfs: true}, file{path: "small.safetensors", body: pattern(512 << 10), lfs: true})
	sum := sha256.Sum256([]byte(big))
	hash := hex.EncodeToString(sum[:])

	head := e.st.Do(e.r, http.MethodHead, base+model+"/resolve/main/model.safetensors", e.token, nil)
	if head.Status != http.StatusOK || head.Header.Get("X-Xet-Hash") != hash ||
		!strings.HasSuffix(head.Header.Get("Link"), "/api/models/"+model+"/xet-read-token/"+first+`>; rel="xet-auth"`) {
		t.Fatalf("HEAD of 2 MiB: %d %v", head.Status, head.Header)
	}
	if a := e.st.Do(e.r, http.MethodHead, base+model+"/resolve/main/small.safetensors", e.token, nil); a.Status != http.StatusOK ||
		a.Header.Get("X-Xet-Hash") != "" || a.Header.Get("Link") != "" {
		t.Errorf("HEAD of 512 KiB: %d %v", a.Status, a.Header)
	}
	if got, _ := e.xetRead(e.token, head.Header.Get("Link"), hash); string(got) != big {
		t.Fatalf("Xet read %d bytes, want %d", len(got), len(big))
	}

	// A second token of the reader, which ends in 2 s: the links of its reconstruction end with it.
	alice := testenv.Person{ID: e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'alice'`), Name: "alice", Kind: "user"}
	short := e.st.Token(alice, scope.Default())
	h := token.Hash(short)
	e.st.Exec(`UPDATE api_token SET expires_at = now() + interval '2 seconds' WHERE secret_sha256 = $1`, h[:])
	_, links := e.xetRead(short, head.Header.Get("Link"), hash)
	time.Sleep(2500 * time.Millisecond)
	if a := e.st.Do(e.r, http.MethodGet, requestURI(t, links[0]), "", nil, "Range", "bytes=0-7"); a.Status != http.StatusForbidden {
		t.Errorf("an expired link: %d %s", a.Status, a.Body)
	}
}

// The recorded Xet fixtures (internal/formats/huggingface/xet/testdata/README.md): one xorb of two files and the shard that names them.
const (
	xetXorb    = "ca0658b95acffb07717cf40b2247761a98ed3ea34386bc1e0b128cdc414d8f95"
	xetSamples = "8d2a97cbd0939b70dbfe4fae4d130420c26ddcf5225d477ea896ad0daa12acc7"
	xetNotes   = "24416c3219469e197bcf3a1fa2e6e5947ca96954411f3368acf9e6b587d30df3"
)

func xetFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "internal", "formats", "huggingface", "xet", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_HF_030_AXetUploadIsPostedAndCommitted: a writer's Xet write token names a casUrl of its own; with the Xet token the chunk lookup
// answers 404, the recorded xorb is inserted, v2 shards answer 501, and v1 takes the recorded shard, whose files are then committed by
// lfsFile and read back whole; a shard whose SHA-256 is not its file's is 400; the writer's own token, and another principal's Xet token
// for the same model, answer 404 in the writer's session; no session is left live (formats/huggingface.md R-HF-029, R-HF-030, R-HF-031).
// Integration; the recorded xorb of 51 KiB and shard of 1 KiB, two files of 185 KiB read back, about 2 s beside the stack's start.
func TestR_HF_030_AXetUploadIsPostedAndCommitted(t *testing.T) {
	e := newEnv(t)
	do := func(method, path, token string, body any) testenv.Answer {
		t.Helper()
		return e.st.Do(e.r, method, path, token, body)
	}
	if a := do(http.MethodPost, base+"api/repos/create", e.writer, map[string]any{"name": "tiny", "organization": "acme"}); a.Status != http.StatusOK {
		t.Fatalf("create_repo: %d %s", a.Status, a.Body)
	}
	type xetToken struct {
		AccessToken string `json:"accessToken"`
		Exp         int64  `json:"exp"`
		CasURL      string `json:"casUrl"`
	}
	token := func(bearer string) (xetToken, string) {
		t.Helper()
		a := do(http.MethodGet, base+"api/models/"+model+"/xet-write-token/main", bearer, nil)
		var tok xetToken
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil || tok.AccessToken == "" || a.Header.Get("X-Xet-Access-Token") != tok.AccessToken {
			t.Fatalf("the Xet write token: %d %s", a.Status, a.Body)
		}
		u, err := url.Parse(tok.CasURL)
		if err != nil {
			t.Fatal(err)
		}
		return tok, u.EscapedPath() + "/"
	}
	tok, cas := token(e.writer)

	if a := do(http.MethodGet, cas+"v1/chunks/default/"+xetXorb, tok.AccessToken, nil); a.Status != http.StatusNotFound {
		t.Errorf("the chunk lookup: %d, want 404", a.Status)
	}
	xorb := xetFixture(t, "two-files.xorb")
	if a := do(http.MethodPost, cas+"v1/xorbs/default/"+xetXorb, e.writer, xorb); a.Status != http.StatusNotFound {
		t.Errorf("the xorb with the writer's own token: %d, want 404", a.Status)
	}
	other, _ := token(e.admin)
	if a := do(http.MethodPost, cas+"v1/xorbs/default/"+xetXorb, other.AccessToken, xorb); a.Status != http.StatusNotFound {
		t.Errorf("the xorb with another principal's Xet token: %d, want 404", a.Status)
	}
	if a := do(http.MethodPost, cas+"v1/xorbs/default/"+xetXorb, tok.AccessToken, xorb); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"was_inserted":true`)) {
		t.Fatalf("the xorb: %d %s", a.Status, a.Body)
	}
	if a := do(http.MethodPost, cas+"v2/shards", tok.AccessToken, []byte{}); a.Status != http.StatusNotImplemented {
		t.Errorf("v2 shards: %d, want 501", a.Status)
	}

	shard := xetFixture(t, "two-files.shard")
	d, _ := hex.DecodeString(xetSamples)
	h := xet.HashOfDigest([32]byte(d))
	wrong := bytes.Clone(shard)
	wrong[bytes.Index(wrong, h[:])] ^= 1
	if a := do(http.MethodPost, cas+"v1/shards", tok.AccessToken, wrong); a.Status != http.StatusBadRequest {
		t.Errorf("a shard whose SHA-256 is not its file's: %d %s, want 400", a.Status, a.Body)
	}
	if a := do(http.MethodPost, cas+"v1/shards", tok.AccessToken, shard); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"result":1`)) {
		t.Fatalf("the shard: %d %s", a.Status, a.Body)
	}

	line := func(path, oid string, size int) string {
		return `{"key":"lfsFile","value":{"path":"` + path + `","algo":"sha256","oid":"` + oid + `","size":` + strconv.Itoa(size) + `}}`
	}
	if a := do(http.MethodPost, base+"api/models/"+model+"/commit/main", e.writer, ndjson(
		`{"key":"header","value":{"summary":"Add by Xet","description":""}}`, line("samples.f32", xetSamples, 16384), line("notes.txt", xetNotes, 172160))); a.Status != http.StatusOK {
		t.Fatalf("the commit: %d %s", a.Status, a.Body)
	}
	for path, want := range map[string]string{"samples.f32": xetSamples, "notes.txt": xetNotes} {
		a := do(http.MethodGet, base+model+"/resolve/main/"+path, e.token, nil)
		if sum := sha256.Sum256(a.Body); a.Status != http.StatusOK || hex.EncodeToString(sum[:]) != want {
			t.Errorf("resolve %s: %d, %d bytes", path, a.Status, len(a.Body))
		}
	}
	if a := do(http.MethodGet, cas+"v1/chunks/default/"+xetXorb, tok.AccessToken, nil); a.Status != http.StatusNotFound {
		t.Errorf("the chunk lookup once the repository holds the files: %d, want 404", a.Status)
	}
	if n := e.st.Number(`SELECT count(*) FROM upload_sessions WHERE state NOT IN ('done', 'aborted')`); n != 0 {
		t.Errorf("%d upload sessions left live", n)
	}
}
