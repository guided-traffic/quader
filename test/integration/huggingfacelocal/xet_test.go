//go:build integration

package huggingfacelocal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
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
