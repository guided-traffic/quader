//go:build integration

package huggingfaceremote

import (
	"bytes"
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
	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// xetThreshold lowers huggingface.xet_read_threshold to 1 MiB, its least, so that a file of 2 MiB is read by Xet (R-HF-033).
const xetThreshold = "QUADER_HUGGINGFACE_XET_READ_THRESHOLD=1MiB"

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
func xetRead(t *testing.T, st *testenv.Stack, r *testenv.Replica, caller, link, sum string) ([]byte, []string) {
	t.Helper()
	tokenURL, ok := strings.CutSuffix(strings.TrimPrefix(link, "<"), `>; rel="xet-auth"`)
	if !ok {
		t.Fatalf("Link %q", link)
	}
	a := st.Do(r, http.MethodGet, requestURI(t, tokenURL), caller, nil)
	var tok struct {
		AccessToken string `json:"accessToken"`
		Exp         int64  `json:"exp"`
		CasURL      string `json:"casUrl"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &tok) != nil || a.Header.Get("X-Xet-Access-Token") != tok.AccessToken {
		t.Fatalf("token: %d %s", a.Status, a.Body)
	}
	a = st.Do(r, http.MethodGet, requestURI(t, tok.CasURL+"/v1/reconstructions/"+sum), tok.AccessToken, nil)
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
		x := st.Do(r, http.MethodGet, requestURI(t, fi.URL), "", nil, "Range", rng)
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

// TestR_HF_034_ARemotesFileIsReadByXet: with the threshold at 1 MiB, a HEAD of the stub's file of 2 MiB carries X-Xet-Hash and the Link
// to Quader's token route before the file is stored, and one of 512 KiB neither (R-HF-033); the token, the reconstruction and its links
// read the stored file to its bytes; a link of a file not stored yet starts its background download and answers 503 with Retry-After
// until the file is stored; a link whose grant ended with its Quader token answers 403 (R-HF-034, Q-HF-99). Integration; one file of
// 2 MiB fetched twice from the stub, about 3 s beside the stack's start, 2.5 s of it the wait for the grant's end.
func TestR_HF_034_ARemotesFileIsReadByXet(t *testing.T) {
	e := newEnv(t, nil, xetThreshold)
	const probing = "hf-probe"
	e.repo(probing, map[string]any{"downloadOnProbe": true})
	r := e.start()
	c := e.commit(hfstub.ModelXet, "main")
	big := file(c, hfstub.XetFile)
	repo := e.fresh()

	head := e.do(r, http.MethodHead, repo, hfstub.ModelXet+"/resolve/main/"+hfstub.XetFile)
	if head.Status != http.StatusOK || head.Header.Get("X-Xet-Hash") != big.LFS.SHA256 ||
		!strings.HasSuffix(head.Header.Get("Link"), "/api/models/"+hfstub.ModelXet+"/xet-read-token/"+c.SHA+`>; rel="xet-auth"`) {
		t.Fatalf("HEAD of 2 MiB: %d %v", head.Status, head.Header)
	}
	if a := e.do(r, http.MethodHead, repo, hfstub.ModelXet+"/resolve/main/"+hfstub.XetSmallFile); a.Status != http.StatusOK ||
		a.Header.Get("X-Xet-Hash") != "" || a.Header.Get("Link") != "" {
		t.Errorf("HEAD of 512 KiB: %d %v", a.Status, a.Header)
	}
	if a := e.get(r, repo, hfstub.ModelXet+"/resolve/main/"+hfstub.XetFile); a.Status != http.StatusOK {
		t.Fatalf("GET: %d", a.Status)
	}
	testenv.WaitFor(t, "the file stored", 20*time.Second, func() bool { return e.stored(repo, hfstub.ModelXet, c.SHA) > 0 })
	got, _ := xetRead(t, e.st, r, e.admin, head.Header.Get("Link"), big.LFS.SHA256)
	if !bytes.Equal(got, big.Body) {
		t.Fatalf("Xet read %d bytes, want the stub's %d", len(got), len(big.Body))
	}

	t.Run("a file not stored yet", func(t *testing.T) {
		e := e.at(t)
		link := e.do(r, http.MethodHead, probing, hfstub.ModelXet+"/resolve/main/"+hfstub.XetFile).Header.Get("Link")
		tokenURL := strings.TrimSuffix(strings.TrimPrefix(link, "<"), `>; rel="xet-auth"`)
		var tok struct {
			AccessToken string `json:"accessToken"`
			CasURL      string `json:"casUrl"`
		}
		if a := e.st.Do(r, http.MethodGet, requestURI(t, tokenURL), e.admin, nil); json.Unmarshal(a.Body, &tok) != nil {
			t.Fatalf("token: %d %s", a.Status, a.Body)
		}
		xorb := requestURI(t, tok.CasURL+"/xorbs/"+big.LFS.SHA256+"/0")
		a := e.st.Do(r, http.MethodGet, xorb, tok.AccessToken, nil)
		if a.Status != http.StatusServiceUnavailable || a.Header.Get("Retry-After") != "30" {
			t.Fatalf("a link before the file is stored: %d %v %s", a.Status, a.Header, a.Body)
		}
		testenv.WaitFor(t, "the background download", 20*time.Second, func() bool { return e.stored(probing, hfstub.ModelXet, c.SHA) > 0 })
		got, _ := xetRead(t, e.st, r, e.admin, link, big.LFS.SHA256)
		if !bytes.Equal(got, big.Body) {
			t.Errorf("Xet read after the download: %d bytes", len(got))
		}
	})

	t.Run("a link whose grant ended", func(t *testing.T) {
		e := e.at(t)
		// A second token of the administrator, which ends in 2 s: the links of its reconstruction end with it.
		ops := testenv.Person{ID: e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'ops'`), Name: "ops", Kind: "user"}
		short := e.st.Token(ops, scope.Scope{Inherit: true, Admin: true})
		sum := token.Hash(short)
		e.st.Exec(`UPDATE api_token SET expires_at = now() + interval '2 seconds' WHERE secret_sha256 = $1`, sum[:])
		_, links := xetRead(t, e.st, r, short, head.Header.Get("Link"), big.LFS.SHA256)
		time.Sleep(2500 * time.Millisecond)
		if a := e.st.Do(r, http.MethodGet, requestURI(t, links[0]), "", nil, "Range", "bytes=0-7"); a.Status != http.StatusForbidden {
			t.Errorf("an expired link: %d %s", a.Status, a.Body)
		}
	})
}
