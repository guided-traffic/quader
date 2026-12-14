package huggingface

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
)

// The recorded Xet fixtures (xet/testdata/README.md): one xorb of the two files, and the shard that names them.
const (
	xetFixtureXorb  = "ca0658b95acffb07717cf40b2247761a98ed3ea34386bc1e0b128cdc414d8f95"
	xetSamplesSHA   = "8d2a97cbd0939b70dbfe4fae4d130420c26ddcf5225d477ea896ad0daa12acc7"
	xetNotesSHA     = "24416c3219469e197bcf3a1fa2e6e5947ca96954411f3368acf9e6b587d30df3"
	xetSamplesBytes = 16384
	xetNotesBytes   = 172160
)

// FindBound is the session of a xorb's grouped binding (ADR-541).
func (m *memUploads) FindBound(_ context.Context, _ *formats.Request, binding string) (formats.UploadSession, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if s.binding == binding {
			return m.view(s), true, nil
		}
	}
	return formats.UploadSession{}, false, nil
}

// Read reads an assembled session's bytes back, as a shard reads its xorbs.
func (m *memUploads) Read(_ context.Context, _ *formats.Request, ref formats.SessionRef) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[ref.ID]
	if s == nil || s.binding != ref.Binding || !s.assembled {
		return nil, errs.E(errs.NotFound, errs.CodeUploadUnknown, "The upload does not exist.")
	}
	return io.NopCloser(bytes.NewReader(s.data)), nil
}

// bindings is the binding of each session, the sessions of the model's files by their SHA-256.
func (m *memUploads) bindings() (files map[string]bool, xorbs int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	files = map[string]bool{}
	for _, s := range m.sessions {
		if strings.Contains(s.binding, "\x1f") {
			xorbs++
			continue
		}
		files[hex.EncodeToString(s.sum[:])] = s.assembled
	}
	return files, xorbs
}

// xetHost is the local fixture with upload sessions of 1 KiB parts and a bound of 1 MiB, and the fixture's Xet tokens. The dispatcher, which
// holds a CAS write to the Xet token of push on its model (xetCeiling), stands outside it: every request here is admitted as that token's.
func xetHost(t *testing.T) (*formattest.Host, *memUploads) {
	t.Helper()
	up := newMemUploads(1024, 1<<20)
	h := formattest.NewHost(Format{}, formattest.HostOptions{Class: formats.Local, Data: &memStore{}, Uploads: up, XetTokens: fixedXetTokens{}})
	if err := seedLocal(testModel, keptCommit, refusedCommit)(h); err != nil {
		t.Fatal(err)
	}
	return h, up
}

// xetFixture reads a recorded Xet fixture.
func xetFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("xet", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// xetSessionOf is the session of a new Xet upload of the test's model, as the write token's casUrl names it.
func xetSessionOf(t *testing.T, h *formattest.Host) string {
	t.Helper()
	resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/xet-write-token/main")
	var tok xetTokenAnswer
	if err := json.Unmarshal(resp.Body.Bytes(), &tok); resp.Code != http.StatusOK || err != nil {
		t.Fatalf("the token: %d %s", resp.Code, resp.Body.String())
	}
	return tok.CasURL[strings.LastIndex(tok.CasURL, "/")+1:]
}

// casPaths is the paths below a new Xet upload of the test's model.
func casPaths(t *testing.T, h *formattest.Host) func(rest string) string {
	t.Helper()
	session := xetSessionOf(t, h)
	return func(rest string) string { return xetWritePath + "/" + testModel + "/" + session + "/" + rest }
}

// TestR_HF_029_TheXetWriteTokenAnswersInBothForms: the write token's answer carries the token, its expiry and a casUrl of a new session
// below the model, in the JSON body hf_xet reads and in the headers huggingface_hub reads, never cached; each answer names a session of
// its own; a branch the model lacks is refused. Unit tier, milliseconds, no data.
func TestR_HF_029_TheXetWriteTokenAnswersInBothForms(t *testing.T) {
	h, _ := xetHost(t)
	session := regexp.MustCompile(`/api/xet/write/acme/tiny/([0-9a-f]{64})$`)
	seen := map[string]bool{}
	for range 2 {
		resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/xet-write-token/main")
		var tok xetTokenAnswer
		if err := json.Unmarshal(resp.Body.Bytes(), &tok); resp.Code != http.StatusOK || err != nil {
			t.Fatalf("the token: %d %s", resp.Code, resp.Body.String())
		}
		m := session.FindStringSubmatch(tok.CasURL)
		if tok.AccessToken != fixedXetToken || tok.Exp != fixedXetExpiry || m == nil {
			t.Fatalf("the token's body: %+v", tok)
		}
		hd := resp.Header()
		if hd.Get(headerXetToken) != tok.AccessToken || hd.Get(headerXetCAS) != tok.CasURL ||
			hd.Get(headerXetExp) != strconv.Itoa(fixedXetExpiry) || hd.Get("Cache-Control") != "no-store" {
			t.Errorf("the token's headers: %v", hd)
		}
		seen[m[1]] = true
	}
	if len(seen) != 2 {
		t.Errorf("two answers named %d sessions", len(seen))
	}
	if resp := get(t, h, http.MethodGet, "api/models/"+testModel+"/xet-write-token/nope"); resp.Code == http.StatusOK {
		t.Errorf("a token for a branch the model lacks: %d", resp.Code)
	}
}

// TestR_HF_030_EachCASRouteAnswers: each row of R-HF-030's table: the chunk lookup and the xorb grants 404, v2 shards 501, another path
// 404; a xorb is held once (was_inserted true, then false), a body that is no xorb 400, a declared length above the bound 413; a session
// ID the token route did not draw for the caller and the model is 404 and holds nothing (a request without the Xet token of push is the
// dispatcher's 404, TestR_HF_029_TheXetRoutesTakeTheXetToken). Unit tier, milliseconds; the recorded xorb of 51 KiB.
func TestR_HF_030_EachCASRouteAnswers(t *testing.T) {
	h, up := xetHost(t)
	casPath := casPaths(t, h)
	xorb := string(xetFixture(t, "two-files.xorb"))
	for _, c := range []struct {
		method, rest, body string
		want               int
	}{
		{http.MethodGet, xetChunkPath + xetFixtureXorb, "", http.StatusNotFound},
		{http.MethodPost, xetGrantPath + xetFixtureXorb, "", http.StatusNotFound},
		{http.MethodPost, xetShardPathNext, "", http.StatusNotImplemented},
		{http.MethodPost, "v1/telemetry", "", http.StatusNotFound},
		{http.MethodPost, xetXorbPath + "nothex", xorb, http.StatusNotFound},
		{http.MethodPost, xetXorbPath + xetFixtureXorb, "no xorb", http.StatusBadRequest},
		{http.MethodPost, xetShardPath, "no shard", http.StatusBadRequest},
	} {
		if resp := send(t, h, c.method, casPath(c.rest), c.body); resp.Code != c.want {
			t.Errorf("%s %s: %d %s, want %d", c.method, c.rest, resp.Code, resp.Body.String(), c.want)
		}
	}
	session := xetSessionOf(t, h)
	for name, p := range map[string]string{
		"a session not drawn":        xetWritePath + "/" + testModel + "/" + strings.Repeat("0", 64) + "/" + xetXorbPath + xetFixtureXorb,
		"a session of another model": xetWritePath + "/" + otherModel + "/" + session + "/" + xetXorbPath + xetFixtureXorb,
	} {
		if resp := send(t, h, http.MethodPost, p, xorb); resp.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s, want 404", name, resp.Code, resp.Body.String())
		}
	}
	if _, xorbs := up.bindings(); xorbs != 0 {
		t.Fatalf("refused requests held %d xorbs", xorbs)
	}
	for _, want := range []bool{true, false} {
		resp := send(t, h, http.MethodPost, casPath(xetXorbPath+xetFixtureXorb), xorb)
		var got map[string]bool
		if err := json.Unmarshal(resp.Body.Bytes(), &got); resp.Code != http.StatusOK || err != nil || got["was_inserted"] != want {
			t.Errorf("the xorb, was_inserted %v: %d %s", want, resp.Code, resp.Body.String())
		}
	}
	if _, xorbs := up.bindings(); xorbs != 1 {
		t.Errorf("the xorb is held in %d sessions, want 1", xorbs)
	}
	resp, err := h.Serve(context.Background(), http.MethodPost, casPath(xetXorbPath+strings.Repeat("ab", 32)), strings.NewReader("x"), false,
		func(r *http.Request) { r.ContentLength = maxXorbBody + 1 })
	if err != nil || resp.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a xorb above the bound: %v %d, want 413", err, resp.Code)
	}
}

// TestR_HF_031_AShardsFilesAreReassembledAndHeld: the recorded xorb and the shard of its two files, which share a chunk: each file is held
// by its SHA-256, the xorb's session ends, and the commit's lfsFile lines take both files, which read back. Unit tier, milliseconds; the
// recorded xorb and shard (52 KiB), two files of 185 KiB together.
func TestR_HF_031_AShardsFilesAreReassembledAndHeld(t *testing.T) {
	h, up := xetHost(t)
	casPath := casPaths(t, h)
	if resp := send(t, h, http.MethodPost, casPath(xetXorbPath+xetFixtureXorb), string(xetFixture(t, "two-files.xorb"))); resp.Code != http.StatusOK {
		t.Fatalf("the xorb: %d %s", resp.Code, resp.Body.String())
	}
	resp := send(t, h, http.MethodPost, casPath(xetShardPath), string(xetFixture(t, "two-files.shard")))
	if resp.Code != http.StatusOK || strings.TrimSpace(resp.Body.String()) != `{"result":1}` {
		t.Fatalf("the shard: %d %s", resp.Code, resp.Body.String())
	}
	files, xorbs := up.bindings()
	if !files[xetSamplesSHA] || !files[xetNotesSHA] || len(files) != 2 || xorbs != 0 {
		t.Fatalf("after the shard: files %v, %d xorbs", files, xorbs)
	}
	lfsLine := func(path, oid string, size int) string {
		return `{"key":"lfsFile","value":{"path":"` + path + `","algo":"sha256","oid":"` + oid + `","size":` + strconv.Itoa(size) + `}}`
	}
	resp = send(t, h, http.MethodPost, "api/models/"+testModel+"/commit/main",
		ndjson(headerLine(""), lfsLine("samples.f32", xetSamplesSHA, xetSamplesBytes), lfsLine("notes.txt", xetNotesSHA, xetNotesBytes)))
	if resp.Code != http.StatusOK {
		t.Fatalf("the commit: %d %s", resp.Code, resp.Body.String())
	}
	for path, want := range map[string]string{"samples.f32": xetSamplesSHA, "notes.txt": xetNotesSHA} {
		r := get(t, h, http.MethodGet, testModel+"/resolve/main/"+path)
		if sum := sha256.Sum256(r.Body.Bytes()); r.Code != http.StatusOK || hex.EncodeToString(sum[:]) != want {
			t.Errorf("%s read back: %d, %d bytes of SHA-256 %x", path, r.Code, r.Body.Len(), sum)
		}
	}
	if up.count() != 0 {
		t.Errorf("the commit left %d sessions", up.count())
	}
}

// TestR_HF_031_AShardThatDoesNotReadBackIsRefused: a shard naming a xorb the upload lacks is 400 naming it and holds no file; a file whose
// SHA-256 differs from its bytes, a segment past its xorb's end and a file without the SHA-256 extension are 400 and leave no session of
// the file; the xorb stays for the shard's retry. Unit tier, milliseconds; the recorded xorb and shard, changed in place.
func TestR_HF_031_AShardThatDoesNotReadBackIsRefused(t *testing.T) {
	shard := xetFixture(t, "two-files.shard")
	h, up := xetHost(t)
	casPath := casPaths(t, h)
	resp := send(t, h, http.MethodPost, casPath(xetShardPath), string(shard))
	if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), xetFixtureXorb) {
		t.Errorf("a shard without its xorb: %d %s, want 400 naming it", resp.Code, resp.Body.String())
	}
	if up.count() != 0 {
		t.Errorf("a shard without its xorb held %d sessions", up.count())
	}
	if resp := send(t, h, http.MethodPost, casPath(xetXorbPath+xetFixtureXorb), string(xetFixture(t, "two-files.xorb"))); resp.Code != http.StatusOK {
		t.Fatalf("the xorb: %d %s", resp.Code, resp.Body.String())
	}
	samples := sha256Entry(t, shard, xetSamplesSHA)
	for name, c := range map[string]struct {
		change func(b []byte)
		says   string
	}{
		"another SHA-256":  {func(b []byte) { b[samples] ^= 1 }, "reads back to other bytes than its SHA-256"},
		"a segment past":   {func(b []byte) { binary.LittleEndian.PutUint32(b[segmentOf(t, b, 1)+44:], 9) }, "past the xorb's 7"},
		"no SHA-256 entry": {func(b []byte) { withoutSHA256(t, b, samples) }, "carries its SHA-256"},
	} {
		b := bytes.Clone(shard)
		c.change(b)
		if resp := send(t, h, http.MethodPost, casPath(xetShardPath), string(b)); resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), c.says) {
			t.Errorf("%s: %d %s, want 400 saying %q", name, resp.Code, resp.Body.String(), c.says)
		}
		files, xorbs := up.bindings()
		delete(files, xetNotesSHA) // the shard's other file may be held before the refused one
		if len(files) != 0 || xorbs != 1 {
			t.Errorf("%s: files %v, %d xorbs", name, files, xorbs)
		}
	}
}

// sha256Entry is the offset of the SHA-256 extension of the file of sum in a shard.
func sha256Entry(t *testing.T, shard []byte, sum string) int {
	t.Helper()
	d, err := hex.DecodeString(sum)
	if err != nil {
		t.Fatal(err)
	}
	h := xet.HashOfDigest([32]byte(d))
	i := bytes.Index(shard, h[:])
	if i < 0 {
		t.Fatalf("the shard holds no SHA-256 %s", sum)
	}
	return i
}

// segmentOf is the offset of the segment of the fixture's xorb that ends at chunk end.
func segmentOf(t *testing.T, shard []byte, end uint32) int {
	t.Helper()
	x, err := xet.ParseHash(xetFixtureXorb)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+48 <= len(shard); i += 48 {
		if bytes.Equal(shard[i:i+32], x[:]) && binary.LittleEndian.Uint32(shard[i+44:]) == end {
			return i
		}
	}
	t.Fatalf("the shard has no segment ending at chunk %d", end)
	return 0
}

// withoutSHA256 turns the SHA-256 extension at ext into the file entry's header flag cleared and the extension a verification-less
// entry: the flag goes, and the extension's place is filled by moving the rest of the shard up and padding its end, which the reader does
// not reach.
func withoutSHA256(t *testing.T, b []byte, ext int) {
	t.Helper()
	// the file's header is the last entry before ext whose flags carry the extension bit
	for i := ext - 48; i >= 48; i -= 48 {
		if f := binary.LittleEndian.Uint32(b[i+32:]); f&(1<<30) != 0 && binary.LittleEndian.Uint32(b[i+36:]) > 0 {
			binary.LittleEndian.PutUint32(b[i+32:], f&^(1<<30))
			copy(b[ext:], b[ext+48:])
			return
		}
	}
	t.Fatal("no file header carries the extension")
}

// TestR_HF_031_ACutReassemblyContinues: a file whose session holds its first bytes from a cut shard request continues at them when the
// shard is sent again, and is held whole. Unit tier, milliseconds; the recorded xorb and shard.
func TestR_HF_031_ACutReassemblyContinues(t *testing.T) {
	h, up := xetHost(t)
	casPath := casPaths(t, h)
	if resp := send(t, h, http.MethodPost, casPath(xetXorbPath+xetFixtureXorb), string(xetFixture(t, "two-files.xorb"))); resp.Code != http.StatusOK {
		t.Fatalf("the xorb: %d %s", resp.Code, resp.Body.String())
	}
	notes := fixtureFile(t, xetNotesSHA)
	sum := sha256.Sum256(notes)
	s, err := up.Hold(context.Background(), nil, h.Ref(), testModel, sum, int64(len(notes)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := up.Append(context.Background(), nil, formats.SessionRef{ID: s.ID, Binding: testModel}, 0, bytes.NewReader(notes[:70000])); err != nil {
		t.Fatal(err)
	}
	if resp := send(t, h, http.MethodPost, casPath(xetShardPath), string(xetFixture(t, "two-files.shard"))); resp.Code != http.StatusOK {
		t.Fatalf("the shard again: %d %s", resp.Code, resp.Body.String())
	}
	if files, _ := up.bindings(); !files[xetNotesSHA] || !files[xetSamplesSHA] {
		t.Errorf("after the shard again: %v", files)
	}
}

// fixtureFile is a file of the recorded shard, read back from the recorded xorb by the leaf.
func fixtureFile(t *testing.T, sum string) []byte {
	t.Helper()
	raw := xetFixture(t, "two-files.xorb")
	x, err := xet.ReadXorb(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	sh, err := xet.ReadShard(bytes.NewReader(xetFixture(t, "two-files.shard")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range sh.Files {
		if f.SHA256.String() != sum {
			continue
		}
		var b bytes.Buffer
		for _, seg := range f.Segments {
			if err := x.WriteSegment(&b, bytes.NewReader(raw), seg.Xorb, seg); err != nil {
				t.Fatal(err)
			}
		}
		return b.Bytes()
	}
	t.Fatalf("the shard has no file %s", sum)
	return nil
}

// synthShard is a shard of one file of the segments, each one chunk of its xorb, and the file's SHA-256: the header copied from the
// recorded shard, the file entry with the SHA-256 extension, an empty CAS section.
func synthShard(t *testing.T, segs []xet.Segment, sum [32]byte) []byte {
	t.Helper()
	entry := func(h []byte, words ...uint32) []byte {
		b := make([]byte, 48)
		copy(b, h)
		for i, w := range words {
			binary.LittleEndian.PutUint32(b[32+4*i:], w)
		}
		return b
	}
	bookend := bytes.Repeat([]byte{0xff}, 32)
	out := append([]byte(nil), xetFixture(t, "two-files.shard")[:48]...)
	out = append(out, entry(bytes.Repeat([]byte{7}, 32), 1<<30, uint32(len(segs)))...) //nolint:gosec // G115: a few segments
	for _, s := range segs {
		out = append(out, entry(s.Xorb[:], s.Flags, s.Bytes, s.Start, s.End)...)
	}
	h := xet.HashOfDigest(sum)
	out = append(out, entry(h[:])...)
	out = append(out, entry(bookend)...)
	return append(out, entry(bookend)...)
}

// TestR_HF_031_AFileOfManyXorbsIsReassembledWithinItsReloads: a file whose segments run through five xorbs in turn is reassembled while
// the reads of its xorbs stay within twice each and a few more, and refused with 400 once its segments return to them more often than
// that (H-3637). Unit tier, milliseconds; five xorbs of one chunk of 1 KiB, files of 15 and 30 KiB.
func TestR_HF_031_AFileOfManyXorbsIsReassembledWithinItsReloads(t *testing.T) {
	h, up := xetHost(t)
	casPath := casPaths(t, h)
	var hashes []xet.Hash
	var chunks [][]byte
	for i := range 5 {
		data := bytes.Repeat([]byte{byte('a' + i)}, 1024)
		xorb, err := xet.AppendChunk(nil, data)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.Repeat(strconv.Itoa(i+1), 64)
		x, err := xet.ParseHash(name)
		if err != nil {
			t.Fatal(err)
		}
		if resp := send(t, h, http.MethodPost, casPath(xetXorbPath+name), string(xorb)); resp.Code != http.StatusOK {
			t.Fatalf("xorb %d: %d %s", i, resp.Code, resp.Body.String())
		}
		hashes, chunks = append(hashes, x), append(chunks, data)
	}
	shard := func(rounds int) ([]byte, [32]byte) {
		var segs []xet.Segment
		var file []byte
		for range rounds {
			for i, x := range hashes {
				segs = append(segs, xet.Segment{Xorb: x, Bytes: 1024, Start: 0, End: 1})
				file = append(file, chunks[i]...)
			}
		}
		sum := sha256.Sum256(file)
		return synthShard(t, segs, sum), sum
	}
	within, sum := shard(3) // 15 reads of 5 xorbs, within 2 · 5 + 8
	if resp := send(t, h, http.MethodPost, casPath(xetShardPath), string(within)); resp.Code != http.StatusOK {
		t.Fatalf("a file within its reloads: %d %s", resp.Code, resp.Body.String())
	}
	if files, _ := up.bindings(); !files[hex.EncodeToString(sum[:])] {
		t.Fatalf("the file within its reloads is not held: %v", files)
	}
	for i := range 5 { // the shard removed the xorbs it read: post them again
		xorb, _ := xet.AppendChunk(nil, chunks[i])
		send(t, h, http.MethodPost, casPath(xetXorbPath+strings.Repeat(strconv.Itoa(i+1), 64)), string(xorb))
	}
	beyond, sum := shard(6) // 30 reads
	if resp := send(t, h, http.MethodPost, casPath(xetShardPath), string(beyond)); resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "return to more xorbs") {
		t.Errorf("a file beyond its reloads: %d %s, want 400", resp.Code, resp.Body.String())
	}
	if files, _ := up.bindings(); len(files) != 1 || files[hex.EncodeToString(sum[:])] {
		t.Errorf("after the refused file: %v", files)
	}
}
