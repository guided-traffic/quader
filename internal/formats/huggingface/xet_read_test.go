package huggingface

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
)

// bindThreshold binds huggingface.xet_read_threshold of h to n bytes, as the composition root binds a replica (R-HF-033).
func bindThreshold(f Format, h formats.Host, n int64) {
	var cfg config.Config
	cfg.HuggingFace.XetReadThreshold = config.ByteSize(n)
	f.Bind(h, &cfg, nil)
}

// xetLocalHost is the local fixture's host of the format f with the fixture's Xet token.
func xetLocalHost(t *testing.T, f Format, o formattest.HostOptions) *formattest.Host {
	t.Helper()
	o.Class, o.Data, o.XetTokens = formats.Local, &memStore{}, fixedXetTokens{}
	h := formattest.NewHost(f, o)
	if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
		t.Fatal(err)
	}
	tagLocal(h, testModel, "v1.0", keptCommit)
	return h
}

// weights is the fixture's file in LFS of a commit.
func weights(commit string) []byte {
	for _, f := range commitFiles(commit) {
		if f.lfs {
			return f.data
		}
	}
	panic("no file in LFS")
}

// TestR_HF_033_AFileAboveTheThresholdSignalsXet: a HEAD and a GET's 200 of a file one byte above the threshold carry X-Xet-Hash with the
// file's SHA-256 and the Link to the token route of its commit, in the class local and remote (a remote's HEAD from the listing, before the
// file is stored; its GET from the listing once the answer's length is above the threshold, Q-HF-132); at and below the threshold, for a
// file in git and on a replica nobody bound, neither (R-HF-033, R-HF-008, Q-HF-97). Unit tier, milliseconds; the fixture's files of a few
// dozen bytes.
func TestR_HF_033_AFileAboveTheThresholdSignalsXet(t *testing.T) {
	size := int64(len(weights(keptCommit)))
	link := "/api/models/" + testModel + "/xet-read-token/" + keptCommit + `>; rel="xet-auth"`
	f := New()
	hosts := map[string]*formattest.Host{
		"local":  xetLocalHost(t, f, formattest.HostOptions{}),
		"remote": remoteHostOf(f, upstream(), formattest.HostOptions{}),
	}
	for class, h := range hosts {
		file := testModel + "/resolve/" + keptCommit + "/model.gguf"
		if resp := get(t, h, http.MethodHead, file); resp.Header().Get(headerXetHash) != "" || resp.Header().Get("Link") != "" {
			t.Errorf("%s, unbound: %v", class, resp.Header())
		}
		for _, c := range []struct {
			threshold int64
			signals   bool
		}{{size - 1, true}, {size, false}, {size + 1, false}} {
			bindThreshold(f, h, c.threshold)
			for _, method := range []string{http.MethodHead, http.MethodGet} {
				resp := get(t, h, method, file)
				hd := resp.Header()
				if resp.Code != http.StatusOK || hd.Get("Content-Length") != strconv.FormatInt(size, 10) {
					t.Fatalf("%s %s, threshold %d: %d %v", class, method, c.threshold, resp.Code, hd)
				}
				got := hd.Get(headerXetHash) == weightsSHA256(keptCommit) && strings.HasPrefix(hd.Get("Link"), "<https://") &&
					strings.HasSuffix(hd.Get("Link"), link)
				if got != c.signals || (!c.signals && (hd.Get(headerXetHash) != "" || hd.Get("Link") != "")) {
					t.Errorf("%s %s, threshold %d (file %d bytes): X-Xet-Hash %q, Link %q", class, method, c.threshold, size, hd.Get(headerXetHash), hd.Get("Link"))
				}
			}
		}
		bindThreshold(f, h, 1)
		for _, method := range []string{http.MethodHead, http.MethodGet} {
			if hd := get(t, h, method, testModel+"/resolve/"+keptCommit+"/config.json").Header(); hd.Get(headerXetHash) != "" || hd.Get("Link") != "" {
				t.Errorf("%s %s: a file in git signals Xet: %v", class, method, hd)
			}
		}
	}
}

// TestR_HF_006_AGetsAnswerCarriesTheLinkedHeadersOfItsHead: the 200 of a GET of a file carries X-Linked-Etag and X-Linked-Size with the
// values its HEAD answers, for a file in LFS and a file in git, local and remote, so that a cache that keeps the answer answers the HEAD
// that huggingface_hub keys its cache by (R-HF-006, Q-HF-132). Unit tier, milliseconds; the fixture's two files.
func TestR_HF_006_AGetsAnswerCarriesTheLinkedHeadersOfItsHead(t *testing.T) {
	f := New()
	for class, h := range map[string]*formattest.Host{
		"local":  xetLocalHost(t, f, formattest.HostOptions{}),
		"remote": remoteHostOf(f, upstream(), formattest.HostOptions{}),
	} {
		for _, name := range []string{"model.gguf", "config.json"} {
			file := testModel + "/resolve/" + keptCommit + "/" + name
			head := get(t, h, http.MethodHead, file).Header()
			if !strings.HasPrefix(head.Get("X-Linked-Etag"), `"`) || head.Get("X-Linked-Size") != head.Get("Content-Length") {
				t.Fatalf("%s %s, HEAD: %v", class, name, head)
			}
			resp := get(t, h, http.MethodGet, file)
			hd := resp.Header()
			if resp.Code != http.StatusOK || hd.Get("X-Linked-Etag") != head.Get("X-Linked-Etag") ||
				hd.Get("X-Linked-Size") != head.Get("X-Linked-Size") || hd.Get("X-Linked-Size") != strconv.Itoa(resp.Body.Len()) {
				t.Errorf("%s %s, GET: %d X-Linked-Etag %q X-Linked-Size %q, HEAD %q %q", class, name, resp.Code, hd.Get("X-Linked-Etag"),
					hd.Get("X-Linked-Size"), head.Get("X-Linked-Etag"), head.Get("X-Linked-Size"))
			}
		}
	}
}

// TestR_HF_029_TheXetReadTokenAnswersBothForms: xet-read-token answers the token of the Host's issuer in the body hf_xet reads and in the
// headers huggingface_hub reads, with the casUrl of the commit the revision names; a replica without an issuer answers 503 and a revision
// the model lacks 404 (R-HF-029, Q-HF-98). Unit tier, milliseconds; no data.
func TestR_HF_029_TheXetReadTokenAnswersBothForms(t *testing.T) {
	for class, h := range map[string]*formattest.Host{
		"local":  xetLocalHost(t, New(), formattest.HostOptions{}),
		"remote": remoteHost(upstream(), formattest.HostOptions{XetTokens: fixedXetTokens{}}),
	} {
		resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/xet-read-token/v1.0")
		var ans xetTokenAnswer
		if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &ans) != nil {
			t.Fatalf("%s: %d %s", class, resp.Code, resp.Body.String())
		}
		cas := "/" + xetReadPath + "/" + testModel + "/" + keptCommit
		hd := resp.Header()
		if ans.AccessToken != fixedXetToken || ans.Exp != fixedXetExpiry || !strings.HasSuffix(ans.CasURL, cas) {
			t.Errorf("%s: %+v", class, ans)
		}
		if hd.Get(headerXetToken) != fixedXetToken || hd.Get(headerXetExp) != strconv.Itoa(fixedXetExpiry) || hd.Get(headerXetCAS) != ans.CasURL ||
			hd.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %v", class, hd)
		}
		if resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/xet-read-token/nope"); resp.Code != http.StatusNotFound {
			t.Errorf("%s, unknown revision: %d", class, resp.Code)
		}
	}
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Local, Data: &memStore{}})
	if err := seedLocal(testModel, keptCommit)(h); err != nil {
		t.Fatal(err)
	}
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/xet-read-token/main"); resp.Code != http.StatusServiceUnavailable {
		t.Errorf("without an issuer: %d %s", resp.Code, resp.Body.String())
	}
}

// TestR_HF_034_TheReconstructionIsArithmetic: the v1 answer of a range across a xorb's end names both xorbs with their chunk ranges and
// url_ranges, of a range in the last short chunk that chunk alone, of the whole file every chunk; a xorb's hash is the SHA-256 of the
// domain, the file's SHA-256 and its number; several ranges, a range past the end and an unreadable one answer 416 with the size
// (R-HF-034, Q-HF-67). Unit tier, microseconds; no data, the sizes alone.
func TestR_HF_034_TheReconstructionIsArithmetic(t *testing.T) {
	sum := exampleSHA256
	const chunk, span = 65536, 65544
	size := int64(1000*chunk + chunk + 100) // xorb 0 full, xorb 1 of a full chunk and one of 100 bytes
	h0, h1 := xorbHash(sum, 0), xorbHash(sum, 1)
	d, _ := hex.DecodeString(sum)
	want := sha256.Sum256(append(append([]byte(xetXorbDomain), d...), binary.BigEndian.AppendUint64(nil, 1)...))
	if h1 != hex.EncodeToString(want[:]) || h0 == h1 {
		t.Fatalf("xorb hashes %s %s", h0, h1)
	}
	for _, c := range []struct {
		name        string
		first, last int64
		offset      int64
		terms       []reconTerm
		urlRanges   map[string]chunkRange
	}{
		{
			"across a xorb's end", 999*chunk + 5, 1000*chunk + 10, 5,
			[]reconTerm{{h0, chunk, chunkRange{999, 1000}}, {h1, chunk, chunkRange{0, 1}}},
			map[string]chunkRange{h0: {999 * span, 999*span + 8 + chunk - 1}, h1: {0, span - 1}},
		},
		{
			"in the last short chunk", size - 50, size - 1, 50,
			[]reconTerm{{h1, 100, chunkRange{1, 2}}},
			map[string]chunkRange{h1: {span, span + 8 + 100 - 1}},
		},
		{
			"the whole file", 0, size - 1, 0,
			[]reconTerm{{h0, 1000 * chunk, chunkRange{0, 1000}}, {h1, chunk + 100, chunkRange{0, 2}}},
			map[string]chunkRange{h0: {0, 1000*span - 1}, h1: {0, span + 8 + 100 - 1}},
		},
	} {
		ans := reconstruct(size, sum, c.first, c.last)
		if ans.OffsetIntoFirstRange != c.offset || len(ans.Terms) != len(c.terms) || len(ans.FetchInfo) != len(c.terms) {
			t.Fatalf("%s: %+v", c.name, ans)
		}
		for i, term := range c.terms {
			if ans.Terms[i] != term {
				t.Errorf("%s: term %d %+v, want %+v", c.name, i, ans.Terms[i], term)
			}
			fi := ans.FetchInfo[term.Hash]
			n := strconv.Itoa(map[string]int{h0: 0, h1: 1}[term.Hash])
			if len(fi) != 1 || fi[0].Range != term.Range || fi[0].URLRange != c.urlRanges[term.Hash] || fi[0].URL != "xorbs/"+sum+"/"+n {
				t.Errorf("%s: fetch_info %+v", c.name, fi)
			}
		}
	}
	for header, ok := range map[string]bool{
		"": true, "bytes=0-9": true, "bytes=-10": true, "bytes=65601000-": true, "bytes=5-99999999999": true,
		"bytes=0-1,5-6": false, "bytes=65601636-": false, "bytes=9-5": false, "items=0-9": false, "bytes=x-9": false,
	} {
		_, _, err := fileRange(header, size)
		if (err == nil) != ok {
			t.Errorf("Range %q: %v", header, err)
		}
		if err != nil && (errs.KindOf(err) != errs.RangeNotSatisfiable || headerOf(err) != "bytes */65601636") {
			t.Errorf("Range %q: %v %q", header, err, headerOf(err))
		}
	}
}

// headerOf is the Content-Range an error carries.
func headerOf(err error) string {
	var e *errs.Error
	if !errors.As(err, &e) {
		return ""
	}
	return e.Headers["Content-Range"]
}

// pattern is a file of size bytes that is never held: byte i is i·31 mod 251.
type pattern struct{ off, end int64 }

func (p *pattern) Read(b []byte) (int, error) {
	if p.off >= p.end {
		return 0, io.EOF
	}
	n := min(int64(len(b)), p.end-p.off)
	for i := range n {
		b[i] = byte((p.off + i) * 31 % 251)
	}
	p.off += n
	return int(n), nil
}

// TestR_HF_034_AXorbsBytesDecodeToTheFile: xorb 1 of a file of 1,000 chunks and 70,000 bytes is a full chunk and a short one behind their
// headers, R-HF-032's reader decodes it to those bytes of the file, and a range of it that begins in a header and ends in a chunk is that
// slice of the whole xorb (R-HF-034, Q-HF-67). Unit tier, milliseconds; 140 KB generated, never the file.
func TestR_HF_034_AXorbsBytesDecodeToTheFile(t *testing.T) {
	const chunk = 65536
	size := int64(1000*chunk + 70000)
	if xet.SynthXorbCount(size) != 2 {
		t.Fatalf("%d xorbs", xet.SynthXorbCount(size))
	}
	off, length, xorbBytes := xet.SynthXorbSpan(size, 1)
	if off != 1000*chunk || length != 70000 || xorbBytes != 70016 {
		t.Fatalf("span %d %d %d", off, length, xorbBytes)
	}
	var whole bytes.Buffer
	if err := xet.WriteSynthXorb(&whole, &pattern{off: off, end: off + length}, size, 1, 0, xorbBytes-1); err != nil {
		t.Fatal(err)
	}
	x, err := xet.ReadXorb(bytes.NewReader(whole.Bytes()))
	if err != nil || len(x.Chunks) != 2 || x.UncompressedBytes != 70000 || x.Size != xorbBytes {
		t.Fatalf("%+v %v", x, err)
	}
	file, _ := io.ReadAll(&pattern{off: off, end: off + length})
	var got []byte
	for _, c := range x.Chunks {
		got = append(got, whole.Bytes()[c.Offset+xet.ChunkHeaderSize:c.Offset+xet.ChunkHeaderSize+int64(c.Header.CompressedLen)]...)
	}
	if !bytes.Equal(got, file) {
		t.Fatal("the chunks do not decode to the file")
	}
	for _, r := range [][2]int64{{65540, 65560}, {3, 5}, {0, 70015}, {65544, 65551}} {
		o, l := xet.SynthFileRange(size, 1, r[0], r[1])
		var part bytes.Buffer
		if err := xet.WriteSynthXorb(&part, &pattern{off: o, end: o + l}, size, 1, r[0], r[1]); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(part.Bytes(), whole.Bytes()[r[0]:r[1]+1]) {
			t.Errorf("range %v: %d bytes, want the xorb's", r, part.Len())
		}
	}
}

// xorbPath is the escaped path below the repository of a link of a reconstruction.
func xorbPath(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	_, p, ok := strings.Cut(u.EscapedPath(), "/"+xetReadPath+"/")
	if !ok {
		t.Fatalf("link %s", link)
	}
	return xetReadPath + "/" + p
}

// readByXet reads a file of a commit as hf_xet does: the reconstruction of the whole file, then each term's link with its url_range.
func readByXet(t *testing.T, h *formattest.Host, commit, sum string) []byte {
	t.Helper()
	resp := get(t, h, http.MethodGet, xetCase(commit, "v1/reconstructions/"+sum))
	var ans reconstruction
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &ans) != nil {
		t.Fatalf("reconstruction: %d %s", resp.Code, resp.Body.String())
	}
	var out []byte
	for _, term := range ans.Terms {
		fi := ans.FetchInfo[term.Hash][0]
		rng := "bytes=" + strconv.FormatInt(fi.URLRange.Start, 10) + "-" + strconv.FormatInt(fi.URLRange.End, 10)
		x, err := h.Serve(context.Background(), http.MethodGet, xorbPath(t, fi.URL), nil, false, func(r *http.Request) { r.Header.Set("Range", rng) })
		if err != nil || x.Code != http.StatusPartialContent {
			t.Fatalf("xorb %s: %v %d %s", fi.URL, err, x.Code, x.Body.String())
		}
		xb, err := xet.ReadXorb(bytes.NewReader(x.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range xb.Chunks {
			out = append(out, x.Body.Bytes()[c.Offset+xet.ChunkHeaderSize:c.Offset+xet.ChunkHeaderSize+int64(c.Header.CompressedLen)]...)
		}
	}
	return out[ans.OffsetIntoFirstRange:]
}

// TestR_HF_034_AStoredFileIsReadByXet: a local file and a remote's stored file are read through their reconstruction and links to their
// bytes; a range of the file, several ranges and a range past its end, v2, a SHA-256 the commit lacks, a xorb past the last, git_hf's
// routes, a refusal of the download's checks; a remote's file not stored yet starts its background download at the reconstruction, as
// a download that downloadOnProbe does not hold back, and answers its links 503 with Retry-After: 30 (R-HF-034, Q-HF-99, Q-HF-123). Unit
// tier, milliseconds; the fixture's files of a few dozen bytes.
func TestR_HF_034_AStoredFileIsReadByXet(t *testing.T) {
	sum, file := weightsSHA256(keptCommit), weights(keptCommit)
	refusal := errs.E(errs.Forbidden, errs.CodeMalwareFound, "refused by the download's checks")
	checked := false
	local := xetLocalHost(t, New(), formattest.HostOptions{Check: func(_ context.Context, rq *formats.Request, _ formats.Item) error {
		if checked && rq.Route.Name == RouteXetXorb {
			return refusal
		}
		return nil
	}})
	if got := readByXet(t, local, keptCommit, sum); !bytes.Equal(got, file) {
		t.Fatalf("local: %q, want %q", got, file)
	}
	resp, _ := local.Serve(context.Background(), http.MethodGet, xetCase(keptCommit, "v1/reconstructions/"+sum), nil, false,
		func(r *http.Request) { r.Header.Set("Range", "bytes=3-9") })
	var ans reconstruction
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &ans) != nil || ans.OffsetIntoFirstRange != 3 || len(ans.Terms) != 1 {
		t.Errorf("a range: %d %s", resp.Code, resp.Body.String())
	}
	for _, c := range []struct {
		path, rng string
		status    int
	}{
		{xetCase(keptCommit, "v1/reconstructions/"+sum), "bytes=0-1,4-5", http.StatusRequestedRangeNotSatisfiable},
		{xetCase(keptCommit, "v1/reconstructions/"+sum), "bytes=26-", http.StatusRequestedRangeNotSatisfiable},
		{xetCase(keptCommit, "xorbs/"+sum+"/0"), "bytes=0-1,4-5", http.StatusRequestedRangeNotSatisfiable},
		{xetCase(keptCommit, "xorbs/"+sum+"/0"), "", http.StatusOK},
		{xetCase(keptCommit, "v2/reconstructions/"+sum), "", http.StatusNotImplemented},
		{xetCase(keptCommit, "v1/reconstructions/"+exampleSHA256), "", http.StatusNotFound},
		{xetCase(refusedCommit, "v1/reconstructions/"+sum), "", http.StatusNotFound},
		{xetCase(keptCommit, "xorbs/"+sum+"/1"), "", http.StatusNotFound},
	} {
		resp, err := local.Serve(context.Background(), http.MethodGet, c.path, nil, false, func(r *http.Request) {
			if c.rng != "" {
				r.Header.Set("Range", c.rng)
			}
		})
		if err != nil || resp.Code != c.status {
			t.Errorf("%s %s: %v %d %s", c.path, c.rng, err, resp.Code, resp.Body.String())
		}
	}
	for _, p := range []string{xetCase(keptCommit, "v1/reconstructions"), xetCase(keptCommit, "v2/file-chunk-hashes/"+sum)} {
		if r, _, err := (Format{}).Match(http.MethodGet, p); err == nil {
			t.Errorf("git_hf's %s matches %s", p, r.Name)
		}
	}
	checked = true
	if resp := get(t, local, http.MethodGet, xetCase(keptCommit, "xorbs/"+sum+"/0")); resp.Code != http.StatusForbidden {
		t.Errorf("a refused xorb: %d", resp.Code)
	}

	m := upstream()
	r := &storedRemote{MemRemote: m}
	remote := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Remote, RemoteURL: hubURL, Remote: r, Data: &memStore{}})
	r.h = remote
	if resp := get(t, remote, http.MethodGet, xetCase(keptCommit, "v1/reconstructions/"+sum)); resp.Code != http.StatusOK {
		t.Fatalf("remote reconstruction: %d %s", resp.Code, resp.Body.String())
	}
	resp = get(t, remote, http.MethodGet, xetCase(keptCommit, "xorbs/"+sum+"/0"))
	if resp.Code != http.StatusServiceUnavailable || resp.Header().Get("Retry-After") != "30" {
		t.Errorf("a file not stored: %d %v", resp.Code, resp.Header())
	}
	stored := FilePath(testModel, keptCommit, "model.gguf")
	probes := m.ProbesSeen()
	if len(probes) != 2 || len(probes[0].Files) != 1 || probes[0].Files[0].Path != stored || !probes[0].Download || !probes[1].Download {
		t.Errorf("probes %+v", probes) // a reconstruction and a link download the file whatever downloadOnProbe says (Q-HF-123)
	}
	if err := fillCommit(testModel, keptCommit)(remote); err != nil {
		t.Fatal(err)
	}
	if got := readByXet(t, remote, keptCommit, sum); !bytes.Equal(got, file) {
		t.Fatalf("remote: %q, want %q", got, file)
	}
}

// TestR_HF_034_ARemoteThatPassesFilesThroughServesThemOverHTTPOnly: a remote with cache.storeArtifacts false keeps no copy for Xet to read,
// so a file above the threshold names no Xet signal in its HEAD and its GET's 200 and is served over HTTP, and a reconstruction and a link
// of the file answer 422 and start no download (R-HF-033, R-HF-034, R-REPO-044, Q-HF-134). Unit tier, milliseconds; the
// fixture's files of a few dozen bytes.
func TestR_HF_034_ARemoteThatPassesFilesThroughServesThemOverHTTPOnly(t *testing.T) {
	sum, file := weightsSHA256(keptCommit), weights(keptCommit)
	f, m := New(), upstream()
	h := remoteHostOf(f, m, formattest.HostOptions{Document: map[string]any{"cache": map[string]any{"storeArtifacts": false}}})
	bindThreshold(f, h, int64(len(file))-1)
	for _, method := range []string{http.MethodHead, http.MethodGet} {
		resp := get(t, h, method, testModel+"/resolve/"+keptCommit+"/model.gguf")
		if hd := resp.Header(); resp.Code != http.StatusOK || hd.Get(headerXetHash) != "" || hd.Get("Link") != "" {
			t.Errorf("%s: %d X-Xet-Hash %q Link %q", method, resp.Code, hd.Get(headerXetHash), hd.Get("Link"))
		}
		if method == http.MethodGet && !bytes.Equal(resp.Body.Bytes(), file) {
			t.Errorf("GET: %q, want %q", resp.Body.Bytes(), file)
		}
	}
	for _, p := range []string{xetCase(keptCommit, "v1/reconstructions/"+sum), xetCase(keptCommit, "xorbs/"+sum+"/0")} {
		resp := get(t, h, http.MethodGet, p)
		if resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "passes files through") {
			t.Errorf("%s: %d %s", p, resp.Code, resp.Body.String())
		}
	}
	for _, p := range m.ProbesSeen() {
		if p.Download {
			t.Errorf("a Xet read of a remote that passes files through started a download: %+v", p)
		}
	}
}

// countedLinks counts the links a Host signs.
type countedLinks struct{ signed int }

func (g *countedLinks) URL(_ *formats.Request, rawURL string) (string, error) {
	g.signed++
	return rawURL, nil
}

// TestR_HF_034_AReconstructionNamesABoundedNumberOfXorbs: of a file whose upstream declares one byte more than 16,384 xorbs hold, or
// 2^53 - 1 bytes, on a remote without an artifact limit, the whole answers 413 before a link is signed or a download starts, and a range of it
// 200 with its one term; a range of exactly 16,384 xorbs is within the bound. The answer is charged to the work memory of the request
// and given back; a refusal of the charge and a file that a remote passes through sign nothing (R-HF-034, R-HF-038, Q-HF-730). Unit tier,
// milliseconds; a listing of one entry, no file.
func TestR_HF_034_AReconstructionNamesABoundedNumberOfXorbs(t *testing.T) {
	const most = 16_384 * 65_536_000
	for _, size := range []int64{most + 1, MaxSize} {
		m := upstream()
		b, err := json.Marshal(listingPage{Entries: []Entry{{
			Type: entryFile, OID: gitOID(nil), Size: size, Path: "big.bin", LFS: &LFS{OID: exampleSHA256, Size: size, PointerSize: 130},
		}}})
		if err != nil {
			t.Fatal(err)
		}
		m.Docs[ListingPath(testModel, keptCommit)] = b
		for _, stores := range []bool{true, false} {
			signed := &countedLinks{}
			h := remoteHost(m, formattest.HostOptions{Grants: signed, Document: map[string]any{
				"limits": map[string]any{"maxArtifactBytes": nil}, "cache": map[string]any{"storeArtifacts": stores},
			}})
			probes := len(m.ProbesSeen())
			ask := func(rng string, l *formattest.WorkLedger) *formattest.Response {
				t.Helper()
				resp, err := h.Serve(l.In(context.Background()), http.MethodGet, xetCase(keptCommit, "v1/reconstructions/"+exampleSHA256), nil, false, func(r *http.Request) {
					if rng != "" {
						r.Header.Set("Range", rng)
					}
				})
				if err != nil {
					t.Fatal(err)
				}
				return resp
			}
			if resp := ask("", &formattest.WorkLedger{}); resp.Code != http.StatusRequestEntityTooLarge || !strings.Contains(resp.Body.String(), "16384") {
				t.Errorf("%d bytes, the whole: %d with a body of %d bytes, want %d naming the bound", size, resp.Code, resp.Body.Len(), http.StatusRequestEntityTooLarge)
			}
			if signed.signed != 0 || len(m.ProbesSeen()) != probes {
				t.Errorf("%d bytes, a refused answer signed %d links and started %d downloads", size, signed.signed, len(m.ProbesSeen())-probes)
			}
			signed.signed = 0
			if !stores {
				if resp := ask("bytes=0-1048575", &formattest.WorkLedger{}); resp.Code != http.StatusUnprocessableEntity || signed.signed != 0 {
					t.Errorf("a file passed through: %d after %d links signed", resp.Code, signed.signed)
				}
				continue
			}
			if resp := ask("bytes=0-1048575", &formattest.WorkLedger{Refuse: true}); resp.Code != http.StatusServiceUnavailable || signed.signed != 0 {
				t.Errorf("no room for the answer: %d after %d links signed", resp.Code, signed.signed)
			}
			var ans reconstruction
			l := &formattest.WorkLedger{}
			resp := ask("bytes=0-1048575", l)
			if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &ans) != nil || len(ans.Terms) != 1 || signed.signed != 1 {
				t.Errorf("a range of one xorb: %d with %d terms, %d links signed", resp.Code, len(ans.Terms), signed.signed)
			}
			if l.Charged < int64(resp.Body.Len()) || l.Held != 0 {
				t.Errorf("an answer of %d bytes was charged with %d, %d held after it", resp.Body.Len(), l.Charged, l.Held)
			}
		}
	}
	if n, err := reconstructedXorbs(65_535_999, most-1); err != nil || n != maxReconXorbs {
		t.Errorf("a range that touches 16,384 xorbs: %d, %v", n, err)
	}
	if _, err := reconstructedXorbs(65_535_999, most); errs.KindOf(err) != errs.TooLarge {
		t.Errorf("a range that touches one xorb more: %v", err)
	}
}

// storedRemote is the kit's remote engine whose cache is what the Host stores: a filled file is cached.
type storedRemote struct {
	*formattest.MemRemote
	h *formattest.Host
	// looked is told of each lookup; nil tells nobody.
	looked func(formats.Path)
}

func (r *storedRemote) Cached(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	if r.looked != nil {
		r.looked(p)
	}
	return r.h.Items().Stat(ctx, rq.RepoRef(), p)
}

// TestR_HF_034_ABastionsAskForTheSourceGetsTheStoredFile: a xorb request whose Bastion asks for the source (formats.Request.SourceMaxBytes,
// bastion.md Q-BAS-570) gets the stored file itself, whole whatever range the caller asked of the xorb, with its content address as ETag
// and after the checks of a download, a refusal of which answers as it answers a xorb; a file above the ask, and a request without one, get
// the synthesized xorb. The kit's host notes no contract violation for the serve. Unit tier, milliseconds; the fixture's file of 26 bytes.
func TestR_HF_034_ABastionsAskForTheSourceGetsTheStoredFile(t *testing.T) {
	sum, file := weightsSHA256(keptCommit), weights(keptCommit)
	refuse := false
	h := xetLocalHost(t, New(), formattest.HostOptions{Check: func(context.Context, *formats.Request, formats.Item) error {
		if refuse {
			return errs.E(errs.Forbidden, errs.CodeMalwareFound, "refused by the download's checks")
		}
		return nil
	}})
	serve := func(ask int64) *formattest.Response {
		t.Helper()
		rq, err := h.NewRequest(context.Background(), http.MethodGet, xetCase(keptCommit, "xorbs/"+sum+"/0"), nil)
		if err != nil {
			t.Fatal(err)
		}
		rq.Header.Set("Range", "bytes=0-9")
		rq.SourceMaxBytes = ask
		return h.ServeRequest(rq, false)
	}
	resp := serve(int64(len(file)))
	if resp.Code != http.StatusOK || !bytes.Equal(resp.Body.Bytes(), file) || resp.Header().Get("Etag") != `"`+sum+`"` {
		t.Fatalf("the source: %d %v %q", resp.Code, resp.Header(), resp.Body.String())
	}
	for _, ask := range []int64{int64(len(file)) - 1, 0} {
		if resp := serve(ask); resp.Code != http.StatusPartialContent || resp.Header().Get("Etag") != "" || resp.Body.Len() != 10 {
			t.Errorf("an ask of %d bytes: %d %v", ask, resp.Code, resp.Header())
		}
	}
	refuse = true
	if resp := serve(int64(len(file))); resp.Code != http.StatusForbidden {
		t.Errorf("a refused source: %d", resp.Code)
	}
	if v := h.Violations(); len(v) != 0 {
		t.Fatalf("violations: %v", v)
	}
}

// TestR_HF_034_AXetReadIsDecidedAsADownloadOfItsFile: a caller who may read no artifact gets of a reconstruction and of a xorb the status
// of the file's own download, 404, in a local and a remote repository that hold the file: no link is signed, no download is started,
// recorded or served. The token route, which names no file, answers either caller (R-HF-034, R-AUTHZ-010, Q-ARCH-140600). Unit tier,
// milliseconds; the fixture's files of a few dozen bytes.
func TestR_HF_034_AXetReadIsDecidedAsADownloadOfItsFile(t *testing.T) {
	sum := weightsSHA256(keptCommit)
	for _, class := range []formats.Class{formats.Local, formats.Remote} {
		for _, refused := range []bool{false, true} {
			links, m := &countedLinks{}, upstream()
			o := formattest.HostOptions{Grants: links, XetTokens: fixedXetTokens{}, RefuseArtifacts: refused}
			var h *formattest.Host
			if class == formats.Local {
				h = xetLocalHost(t, New(), o)
			} else {
				r := &storedRemote{MemRemote: m}
				o.Class, o.RemoteURL, o.Remote, o.Data = class, hubURL, r, &memStore{}
				h = formattest.NewHost(Format{}, o)
				r.h = h
				if err := fillCommit(testModel, keptCommit)(h); err != nil {
					t.Fatal(err)
				}
			}
			want := http.StatusOK
			if refused {
				want = http.StatusNotFound
			}
			for _, p := range []string{
				testModel + "/resolve/" + keptCommit + "/model.gguf",
				xetCase(keptCommit, "v1/reconstructions/"+sum), xetCase(keptCommit, "xorbs/"+sum+"/0"),
			} {
				if resp := get(t, h, http.MethodGet, p); resp.Code != want {
					t.Errorf("%s, artifacts refused %v, %s: %d, want %d", class, refused, p, resp.Code, want)
				}
				if got := h.ServedPaths(); refused && len(got) != 0 {
					t.Errorf("%s: %s served %v", class, p, got)
				}
			}
			if got := h.RecordedDownloads(); refused && (links.signed != 0 || len(got) != 0 || len(m.ProbesSeen()) != 0) {
				t.Errorf("%s: %d links signed, downloads %v, started %v", class, links.signed, got, m.ProbesSeen())
			}
			if resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/xet-read-token/"+keptCommit); resp.Code != http.StatusOK {
				t.Errorf("%s, artifacts refused %v: the token route answers %d", class, refused, resp.Code)
			}
		}
	}
}

// TestR_HF_034_AXetReadIsCheckedUnderBothReadingsOfItsBytes: a xorb whose bytes the commit lists under several names is asked for the checks
// of a download at the file's own path and, where that is no pickle's name, first at one listed name that is, however many there are and
// whether or not the remote has stored it; a refusal of either is the answer. The second check decides on an item read after the first, so
// that a verdict the first waited for is not waited for again (R-HF-034, R-MAL-013, R-MAL-014). Unit tier, milliseconds; files of a few
// dozen bytes, one listing of 3,000 names.
func TestR_HF_034_AXetReadIsCheckedUnderBothReadingsOfItsBytes(t *testing.T) {
	data := weights(keptCommit)
	many := []string{"model.gguf"}
	for i := range 3000 {
		many = append(many, fmt.Sprintf("w/%04d.pkl", i))
	}
	for _, tc := range []struct{ names, checked []string }{
		{names: []string{"model.gguf", "model.bin"}, checked: []string{"model.gguf"}},
		{names: []string{"model.gguf", "model.bin", "x.pkl"}, checked: []string{"x.pkl", "model.gguf"}},
		{names: []string{"a.pkl", "model.gguf", "x.pkl"}, checked: []string{"a.pkl"}},
		{names: many, checked: []string{"w/0000.pkl", "model.gguf"}},
	} {
		for _, refused := range append([]string{""}, tc.checked...) {
			m := upstream()
			listed := []testFile{{path: "other.pkl", data: []byte("other bytes"), lfs: true}}
			for _, n := range tc.names {
				listed = append(listed, testFile{path: n, data: data, lfs: true})
			}
			m.Docs[ListingPath(testModel, keptCommit)] = listingDoc(listed)
			var steps []string
			r := &storedRemote{MemRemote: m, looked: func(formats.Path) { steps = append(steps, "look") }}
			h := formattest.NewHost(Format{}, formattest.HostOptions{
				Class: formats.Remote, RemoteURL: hubURL, Remote: r, Data: &memStore{}, XetTokens: fixedXetTokens{},
				Check: func(_ context.Context, _ *formats.Request, it formats.Item) error {
					name := strings.TrimPrefix(it.Ref.Path, FilePath(testModel, keptCommit, ""))
					steps = append(steps, name)
					if name == refused {
						return errs.E(errs.Forbidden, errs.CodeMalwareNotChecked, "refused by the download's checks")
					}
					return nil
				},
			})
			r.h = h
			stored := formats.Path{Path: FilePath(testModel, keptCommit, tc.names[0])}
			s, _ := parseStored(stored.Path)
			if _, err := h.Fill(ctxBackground(), stored, "", data, inspection(ctxBackground(), h.FillContext(), s)); err != nil {
				t.Fatal(err)
			}
			steps = nil
			status, want := http.StatusOK, []string(nil)
			for _, n := range tc.checked {
				want = append(want, "look", n)
				if n == refused {
					status = http.StatusForbidden
					break
				}
			}
			resp := get(t, h, http.MethodGet, xetCase(keptCommit, "xorbs/"+weightsSHA256(keptCommit)+"/0"))
			if resp.Code != status {
				t.Errorf("%d names, %q refused: %d, want %d", len(tc.names), refused, resp.Code, status)
			}
			if !slices.Equal(steps, want) {
				t.Errorf("%d names, %q refused: %d lookups and checks, %v, want %v", len(tc.names), refused, len(steps), steps[:min(len(steps), 6)], want)
			}
		}
	}
}
