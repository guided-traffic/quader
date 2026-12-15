//go:build integration

package bastion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
	hfformat "github.com/guided-traffic/quader/internal/formats/huggingface"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// A file above the Xet threshold read through a Bastion (formats/huggingface.md R-HF-033, R-HF-034; bastion.md R-BAS-019, R-BAS-021,
// R-BAS-095, Q-BAS-570, Q-BAS-571): the HEAD's signals, the token, the reconstruction and the xorbs, as huggingface_hub and hf_xet make
// them, with huggingface.xet_read_threshold lowered to its least, 1 MiB, and one file just above it.

const (
	hfLocal  = testenv.DefaultProject + "/hf-local"
	hfModel  = "acme/tiny"
	hfCommit = "5d41402abc4b2a76b9719d911017c592ae0f1a2b"
)

// hfLocalCommit writes one commit of one file in LFS on main of the local repository hf-local through the item store, as the commit
// route writes it (hfformat.SeededCommit).
func (w *world) hfLocalCommit(path string, body []byte) {
	w.t.Helper()
	ctx := context.Background()
	rp, err := w.main.App.Repositories().ByName(ctx, qname.Repo{Project: testenv.DefaultProject, Key: "hf-local"})
	if err != nil {
		w.t.Fatal(err)
	}
	sp, err := w.main.App.Items().Spool(ctx, bytes.NewReader(body), items.IngestOptions{ContentLength: int64(len(body))})
	if err != nil {
		w.t.Fatal(err)
	}
	defer sp.Close()
	if _, err := w.main.App.Items().Commit(ctx, items.CommitSpec{
		Repo: rp, Path: repository.Cleaned{Path: hfformat.FilePath(hfModel, hfCommit, path)}, Spooled: sp,
		MediaType: "application/octet-stream", Origin: items.OriginUpload, Actor: audit.Actor{Kind: "user", Name: "ops"},
		Payload: &hfformat.SeededCommit{LocalCommit: hfformat.LocalCommit{
			Commit: hfCommit, Summary: "Upload the weights", Branch: "main",
			Files: []rows.LocalFile{{Path: path, Size: int64(len(body)), SHA256: sha256.Sum256(body)}},
		}},
	}); err != nil {
		w.t.Fatal(err)
	}
}

// pathOf is the path and query of a URL the main installation rendered for the Bastion, which must be on the Bastion's host.
func pathOf(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || u.Host != baseHost {
		t.Fatalf("a URL not on the Bastion's host: %q", raw)
	}
	return u.RequestURI()
}

// TestR_HF_034_AFileAboveTheThresholdIsReadByXetThroughABastion: through a Bastion, the HEAD of a file above the threshold carries
// X-Xet-Hash and the Link to the token route on the Bastion's host; the token, the reconstruction with the Xet token and each xorb's link
// with its grant read the file to its bytes. The first xorb fetches the stored file from the main installation with the ask for the
// source; a second read of the xorbs costs one conditional request each, answered 304, and is served from the kept file. The download is
// counted once, at the reconstruction. The Xet token reads nothing but a Xet read, and the request for a Xet write token is refused as
// every write. The same file kept from a plain GET answers its HEAD from the cache with both signals (Q-HF-132), and the LFS upload's
// batch is refused read_only without a forward (R-BAS-095). Integration; one file of 1 MiB and 4 KiB, about a second beside the stack's
// start.
func TestR_HF_034_AFileAboveTheThresholdIsReadByXetThroughABastion(t *testing.T) {
	w := newWorld(t, worldOptions{
		Env: []string{"QUADER_HUGGINGFACE_XET_READ_THRESHOLD=1MiB"},
		Seed: func(w *world) {
			w.st.Repository(hfLocal, "local", "huggingface", "")
			w.st.Policy("hf-read", []string{"read"}, []string{hfLocal}, testenv.Person{ID: w.full.pid, Name: w.full.name, Kind: "service_account"})
		},
	})
	file := make([]byte, 1<<20+4096)
	for i := range file {
		file[i] = byte(i * 31 % 251)
	}
	w.hfLocalCommit("model.safetensors", file)
	sum := sha256.Sum256(file)
	hash := hex.EncodeToString(sum[:])
	b := w.newBastion(t, bastionOptions{Configure: relaxed}).wait()
	r := b.reps[0]
	tok := w.full.token
	base := "/api/huggingface/" + hfLocal + "/"

	head := r.do(t, http.MethodHead, base+hfModel+"/resolve/main/model.safetensors", callOpts{token: tok})
	link, ok := strings.CutSuffix(strings.TrimPrefix(head.Header.Get("Link"), "<"), `>; rel="xet-auth"`)
	if head.Status != http.StatusOK || head.Header.Get("X-Xet-Hash") != hash || !ok ||
		!strings.HasSuffix(link, "/api/models/"+hfModel+"/xet-read-token/"+hfCommit) {
		t.Fatalf("HEAD: %d %v", head.Status, head.Header)
	}
	a := r.get(t, pathOf(t, link), tok)
	var xt struct {
		AccessToken string `json:"accessToken"`
		CasURL      string `json:"casUrl"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &xt) != nil || !strings.HasPrefix(xt.AccessToken, iface.RegistryTokenPrefix) {
		t.Fatalf("token: %d %s", a.Status, a.Body)
	}
	a = r.get(t, pathOf(t, xt.CasURL)+"/v1/reconstructions/"+hash, xt.AccessToken)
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
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &rec) != nil || len(rec.Terms) != 1 {
		t.Fatalf("reconstruction: %d %s", a.Status, a.Body)
	}
	fi := rec.FetchInfo[rec.Terms[0].Hash][0]
	rng := "bytes=" + strconv.FormatInt(fi.URLRange.Start, 10) + "-" + strconv.FormatInt(fi.URLRange.End, 10)
	read := func() []byte {
		t.Helper()
		x := r.get(t, pathOf(t, fi.URL), "", "Range", rng)
		if x.Status != http.StatusPartialContent {
			t.Fatalf("xorb: %d %s", x.Status, x.Body)
		}
		xb, err := xet.ReadXorb(bytes.NewReader(x.Body))
		if err != nil {
			t.Fatal(err)
		}
		var out []byte
		for _, c := range xb.Chunks {
			out = append(out, x.Body[c.Offset+xet.ChunkHeaderSize:c.Offset+xet.ChunkHeaderSize+int64(c.Header.CompressedLen)]...)
		}
		return out[rec.Offset:]
	}
	m := w.front.Mark()
	if got := read(); !bytes.Equal(got, file) {
		t.Fatalf("the first Xet read: %d bytes, want %d", len(got), len(file))
	}
	first := w.front.Forwards(m, base+"api/xet/read/")
	if len(first) != 1 || first[0].Status != http.StatusOK || first[0].Header.Get(iface.HeaderSource) == "" ||
		first[0].Answer.Get("Etag") != `"`+hash+`"` {
		t.Fatalf("the first xorb's requests: %+v", first)
	}
	m = w.front.Mark()
	if got := read(); !bytes.Equal(got, file) {
		t.Fatalf("the second Xet read: %d bytes, want %d", len(got), len(file))
	}
	if again := w.front.Forwards(m, base+"api/xet/read/"); len(again) != 1 || again[0].Status != http.StatusNotModified {
		t.Fatalf("the second xorb's requests: %+v", again)
	}

	if a := r.get(t, base+hfModel+"/resolve/main/model.safetensors", xt.AccessToken); a.Status != http.StatusUnauthorized {
		t.Errorf("the Xet token on resolve: %d %s", a.Status, a.Body)
	}
	if a := r.get(t, base+"api/models/"+hfModel+"/xet-write-token/main", tok); a.Status != http.StatusForbidden ||
		a.Header.Get("X-Error-Message") != errs.ReadOnlyDetail {
		t.Errorf("the Xet write token: %d %s", a.Status, a.Body)
	}
	downloads := func() int {
		return int(w.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.downloaded' AND path = $1`,
			hfformat.FilePath(hfModel, hfCommit, "model.safetensors")))
	}
	testenv.WaitFor(t, "the download's event", 10*time.Second, func() bool { return downloads() >= 1 })
	if n := downloads(); n != 1 {
		t.Errorf("%d downloads recorded, want the reconstruction's one", n)
	}

	t.Run("R-BAS-054 a file kept from a plain GET answers its HEAD with both Xet signals and the linked identity and size", func(t *testing.T) {
		path := base + hfModel + "/resolve/main/model.safetensors"
		if a := r.get(t, path, tok); a.Status != http.StatusOK || !bytes.Equal(a.Body, file) {
			t.Fatalf("the plain GET: %d, %d bytes", a.Status, len(a.Body))
		}
		m := w.front.Mark()
		head := r.do(t, http.MethodHead, path, callOpts{token: tok})
		link, ok := strings.CutSuffix(strings.TrimPrefix(head.Header.Get("Link"), "<"), `>; rel="xet-auth"`)
		if head.Status != http.StatusOK || head.Header.Get("X-Xet-Hash") != hash || !ok || pathOf(t, link) != base+"api/models/"+hfModel+"/xet-read-token/"+hfCommit {
			t.Fatalf("HEAD of the kept file: %d %v", head.Status, head.Header)
		}
		// huggingface_hub keys its cache by X-Linked-Etag and checks the download against X-Linked-Size (Q-HF-132).
		if head.Header.Get("X-Linked-Etag") != `"`+hash+`"` || head.Header.Get("X-Linked-Size") != strconv.Itoa(len(file)) {
			t.Fatalf("HEAD of the kept file: X-Linked-Etag %q, X-Linked-Size %q", head.Header.Get("X-Linked-Etag"), head.Header.Get("X-Linked-Size"))
		}
		if fw := w.front.Forwards(m, path); len(fw) != 0 {
			t.Fatalf("the HEAD was forwarded %d times, not answered from the kept file", len(fw))
		}
	})

	t.Run("R-BAS-095 the LFS upload's batch is refused read_only and never forwarded", func(t *testing.T) {
		m := w.front.Mark()
		batch := []byte(`{"operation":"upload","transfers":["basic","multipart"],"objects":[{"oid":"` + hash + `","size":4}],"hash_algo":"sha256"}`)
		a := r.do(t, http.MethodPost, base+hfModel+".git/info/lfs/objects/batch", callOpts{
			token: tok, body: batch,
			header: []string{"Content-Type", "application/vnd.git-lfs+json", "Accept", "application/vnd.git-lfs+json"},
		})
		// The Bastion's own refusal in the format's shape (npm's): huggingface_hub prints the body's error (R-HF-010, Q-HF-10).
		if a.Status != http.StatusForbidden || a.Code() != "read_only" || !bytes.Contains(a.Body, []byte(`"error":"`+readOnlyText+`"`)) {
			t.Fatalf("the LFS batch: %d %v %s", a.Status, a.Header, a.Body)
		}
		if fw := w.front.Forwards(m, base); len(fw) != 0 {
			t.Fatalf("the refused upload reached the main installation: %+v", fw)
		}
	})
}
