package xet_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pierrec/lz4/v4"

	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
)

// The recorded fixtures (testdata/README.md): hf_xet 1.8.2 uploaded two files, and the stub kept the one xorb and the one shard
// it sent. The xorb's name is the hash its URL carried.
const (
	fixtureXorbHash = "ca0658b95acffb07717cf40b2247761a98ed3ea34386bc1e0b128cdc414d8f95"
	samplesSHA256   = "8d2a97cbd0939b70dbfe4fae4d130420c26ddcf5225d477ea896ad0daa12acc7" // samples.f32, 16,384 bytes
	notesSHA256     = "24416c3219469e197bcf3a1fa2e6e5947ca96954411f3368acf9e6b587d30df3" // notes.txt, 172,160 bytes
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func refused(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, xet.ErrMalformed) {
		t.Errorf("%s: err = %v, want a refusal", what, err)
	}
}

// header builds a chunk header without ParseChunkHeader's checks, so a test can state a header the reader must refuse.
func header(version byte, compressed uint32, scheme byte, uncompressed uint32) []byte {
	c, u := compressed, uncompressed
	return []byte{version, byte(c), byte(c >> 8), byte(c >> 16), scheme, byte(u), byte(u >> 8), byte(u >> 16)}
}

func lz4Frame(t testing.TB, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := lz4.NewWriter(&b)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestR_HF_032_TheRecordedXorbAndShardReadBackToTheirFiles(t *testing.T) {
	raw := fixture(t, "two-files.xorb")
	x, err := xet.ReadXorb(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	schemes := map[xet.Scheme]int{}
	for _, c := range x.Chunks {
		schemes[c.Header.Scheme]++
	}
	if len(x.Chunks) != 7 || x.Size != int64(len(raw)) || x.UncompressedBytes != 16384+172160 ||
		schemes[xet.SchemeBG4LZ4] != 1 || schemes[xet.SchemeLZ4] != 6 {
		t.Fatalf("xorb: %d chunks, %d of %d bytes, %d decoded, schemes %v", len(x.Chunks), x.Size, len(raw), x.UncompressedBytes, schemes)
	}
	hash, err := xet.ParseHash(fixtureXorbHash)
	if err != nil {
		t.Fatal(err)
	}

	s, err := xet.ReadShard(bytes.NewReader(fixture(t, "two-files.shard")), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{samplesSHA256: 16384, notesSHA256: 172160}
	if len(s.Files) != len(want) {
		t.Fatalf("shard: %d files, want %d", len(s.Files), len(want))
	}
	for _, f := range s.Files {
		if !f.HasSHA256 || len(f.Verification) != len(f.Segments) {
			t.Errorf("file %s: SHA-256 %v, %d verification entries for %d segments", f.Hash, f.HasSHA256, len(f.Verification), len(f.Segments))
		}
		var file bytes.Buffer
		for _, seg := range f.Segments {
			if err := x.WriteSegment(&file, bytes.NewReader(raw), hash, seg); err != nil {
				t.Fatalf("file %s: %v", f.SHA256, err)
			}
		}
		sum := sha256.Sum256(file.Bytes())
		if sum != f.SHA256.Digest() || int64(file.Len()) != want[f.SHA256.String()] || f.Size() != int64(file.Len()) {
			t.Errorf("file %s read back to %d bytes of SHA-256 %x", f.SHA256, file.Len(), sum)
		}
		delete(want, f.SHA256.String())
	}
	if len(want) != 0 {
		t.Errorf("files not in the shard: %v", want)
	}
}

func TestR_HF_032_ChunksWrittenWithSchemeZeroReadBack(t *testing.T) {
	parts := [][]byte{[]byte("first"), bytes.Repeat([]byte{7}, xet.MaxChunkBytes), {}, []byte("last")}
	var raw []byte
	var err error
	for _, p := range parts {
		if raw, err = xet.AppendChunk(raw, p); err != nil {
			t.Fatal(err)
		}
	}
	x, err := xet.ReadXorb(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Chunks) != len(parts) || x.Chunks[1].Offset != xet.ChunkHeaderSize+5 || x.Chunks[1].Header.Scheme != xet.SchemeNone {
		t.Fatalf("index %+v", x.Chunks)
	}
	var out bytes.Buffer
	if _, err := x.WriteChunks(&out, bytes.NewReader(raw), 1, 4); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), bytes.Join(parts[1:], nil)) {
		t.Error("chunks 1 to 4 do not read back")
	}
	if _, err := xet.AppendChunk(nil, make([]byte, xet.MaxChunkBytes+1)); !errors.Is(err, xet.ErrMalformed) {
		t.Errorf("a chunk of %d bytes: err = %v", xet.MaxChunkBytes+1, err)
	}
}

func TestR_HF_032_AHeaderAboveItsBoundIsRefused(t *testing.T) {
	frame := lz4Frame(t, make([]byte, 1000))
	for name, raw := range map[string][]byte{
		"uncompressed above 128 KiB": append(header(0, uint32(len(frame)), 1, xet.MaxChunkBytes+1), frame...),
		"compressed above 256 KiB":   header(0, xet.MaxCompressedChunkBytes+1, 1, 1000),
		"version 1":                  append(header(1, uint32(len(frame)), 1, 1000), frame...),
	} {
		_, err := xet.ReadXorb(bytes.NewReader(raw))
		refused(t, name, err)
	}
	// The bounds themselves are read.
	raw := append(header(0, uint32(len(frame)), 1, 1000), frame...)
	if _, err := xet.ReadXorb(bytes.NewReader(raw)); err != nil {
		t.Errorf("a chunk within its bounds: %v", err)
	}
}

func TestR_HF_032_ACutChunkIsRefused(t *testing.T) {
	raw := fixture(t, "two-files.xorb")
	second := 8 + 11104 // the second chunk's header
	for name, cut := range map[string][]byte{
		"in the first payload": raw[:100],
		"in a header":          raw[:second+5],
		"after a header":       raw[:second+8],
		"before the last byte": raw[:len(raw)-1],
	} {
		_, err := xet.ReadXorb(bytes.NewReader(cut))
		refused(t, name, err)
	}
	_, err := xet.ReadXorb(bytes.NewReader(nil))
	refused(t, "no chunk", err)
}

func TestR_HF_032_SchemeThreeIsRefused(t *testing.T) {
	_, err := xet.ReadXorb(bytes.NewReader(append(header(0, 4, 3, 4), "abcd"...)))
	refused(t, "scheme 3", err)
	_, err = xet.ParseChunkHeader(header(0, 4, 99, 4))
	refused(t, "scheme 99, the writer's auto", err)
}

func TestR_HF_032_NoChunkDecodesPastItsDeclaredLength(t *testing.T) {
	frame := lz4Frame(t, make([]byte, 4096))
	for name, declared := range map[string]uint32{"declared shorter": 100, "declared longer": 5000} {
		_, err := xet.DecodeChunk(xet.ChunkHeader{CompressedLen: uint32(len(frame)), Scheme: xet.SchemeLZ4, UncompressedLen: declared}, frame)
		refused(t, name, err)
	}
	_, err := xet.DecodeChunk(xet.ChunkHeader{CompressedLen: 5, Scheme: xet.SchemeLZ4, UncompressedLen: 10}, []byte("abcde"))
	refused(t, "not an LZ4 frame", err)
	_, err = xet.DecodeChunk(xet.ChunkHeader{CompressedLen: uint32(len(frame) + 3), Scheme: xet.SchemeLZ4, UncompressedLen: 4096},
		append(frame, 1, 2, 3))
	refused(t, "bytes after the frame", err)
}

// split is xet-core's bg4_split: the bytes at positions 4i+k form group k, the groups one after another.
func split(data []byte) []byte {
	var out []byte
	for k := range 4 {
		for i := k; i < len(data); i += 4 {
			out = append(out, data[i])
		}
	}
	return out
}

func TestR_HF_032_ByteGroupingIsUndoneForEveryRemainder(t *testing.T) {
	for n := range 10 {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(i + 1)
		}
		frame := lz4Frame(t, split(data))
		got, err := xet.DecodeChunk(xet.ChunkHeader{CompressedLen: uint32(len(frame)), Scheme: xet.SchemeBG4LZ4, UncompressedLen: uint32(n)}, frame)
		if err != nil || !bytes.Equal(got, data) {
			t.Errorf("%d bytes: %v, %v", n, got, err)
		}
	}
}

func TestR_HF_032_AXorbAboveItsBoundsIsRefused(t *testing.T) {
	var many []byte
	for range xet.MaxXorbChunks + 1 {
		many, _ = xet.AppendChunk(many, nil)
	}
	_, err := xet.ReadXorb(bytes.NewReader(many))
	refused(t, "8,193 chunks", err)
	if _, err := xet.ReadXorb(bytes.NewReader(many[:len(many)-xet.ChunkHeaderSize])); err != nil {
		t.Errorf("8,192 chunks: %v", err)
	}

	// 513 chunks of 128 KiB decode to 64 MiB and one chunk more; each is an LZ4 frame of about half a kilobyte.
	frame := lz4Frame(t, make([]byte, xet.MaxChunkBytes))
	chunk := append(header(0, uint32(len(frame)), 1, xet.MaxChunkBytes), frame...)
	_, err = xet.ReadXorb(bytes.NewReader(bytes.Repeat(chunk, xet.MaxXorbBytes/xet.MaxChunkBytes+1)))
	refused(t, "more than 64 MiB", err)
}

func TestR_HF_032_AFooterEndsTheChunks(t *testing.T) {
	raw := append(fixture(t, "two-files.xorb"), []byte("XETBLOB\x01 whatever the footer holds")...)
	x, err := xet.ReadXorb(bytes.NewReader(raw))
	if err != nil || len(x.Chunks) != 7 {
		t.Fatalf("xorb with a footer: %v", err)
	}
}

func TestR_HF_032_ASegmentPastItsXorbIsRefused(t *testing.T) {
	raw := fixture(t, "two-files.xorb")
	x, err := xet.ReadXorb(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := xet.ParseHash(fixtureXorbHash)
	other := hash
	other[0] ^= 1
	var sink bytes.Buffer
	for name, c := range map[string]struct {
		hash xet.Hash
		seg  xet.Segment
	}{
		"past the end":    {hash, xet.Segment{Xorb: hash, Bytes: 172160, Start: 1, End: 8}},
		"empty":           {hash, xet.Segment{Xorb: hash, Start: 3, End: 3}},
		"another length":  {hash, xet.Segment{Xorb: hash, Bytes: 16383, Start: 0, End: 1}},
		"another xorb":    {other, xet.Segment{Xorb: hash, Bytes: 16384, Start: 0, End: 1}},
		"start past end":  {hash, xet.Segment{Xorb: hash, Bytes: 1, Start: 5, End: 2}},
		"bytes in ra cut": {hash, xet.Segment{Xorb: hash, Bytes: 172160, Start: 1, End: 7}},
	} {
		ra := bytes.NewReader(raw)
		if name == "bytes in ra cut" {
			ra = bytes.NewReader(raw[:len(raw)-10])
		}
		refused(t, name, x.WriteSegment(&sink, ra, c.hash, c.seg))
	}

	// A shard naming a segment that is empty or past a xorb's bound is refused when it is read.
	shard := fixture(t, "two-files.shard")
	firstSegment := 48 + 48 // the shard header, then the first file's header
	for name, edit := range map[string]func(b []byte){
		"empty range":        func(b []byte) { binary.LittleEndian.PutUint32(b[firstSegment+44:], 0) },
		"past 8,192 chunks":  func(b []byte) { binary.LittleEndian.PutUint32(b[firstSegment+44:], xet.MaxXorbChunks+1) },
		"bytes above 64 MiB": func(b []byte) { binary.LittleEndian.PutUint32(b[firstSegment+36:], xet.MaxXorbBytes+1) },
	} {
		b := bytes.Clone(shard)
		edit(b)
		_, err := xet.ReadShard(bytes.NewReader(b), 1<<20)
		refused(t, name, err)
	}
}

func TestR_HF_032_AShardIsReadWithinItsBound(t *testing.T) {
	shard := fixture(t, "two-files.shard")
	wrongTag := bytes.Clone(shard)
	wrongTag[0] = 'h'
	version3 := bytes.Clone(shard)
	version3[32] = 3
	manySegments := bytes.Clone(shard)
	binary.LittleEndian.PutUint32(manySegments[48+36:], 1<<30)
	for name, c := range map[string]struct {
		raw []byte
		max int64
	}{
		"another tag":            {wrongTag, 1 << 20},
		"header version 3":       {version3, 1 << 20},
		"cut in the files":       {shard[:300], 1 << 20},
		"cut in the CAS section": {shard[:len(shard)-60], 1 << 20},
		"above its bound":        {shard, int64(len(shard) - 1)},
		"a count past its bytes": {manySegments, 1 << 20},
	} {
		_, err := xet.ReadShard(bytes.NewReader(c.raw), c.max)
		refused(t, name, err)
	}
	// The lookup tables and the footer of a shard on disk follow the CAS section and are not read.
	if s, err := xet.ReadShard(bytes.NewReader(append(bytes.Clone(shard), make([]byte, 200)...)), 1<<20); err != nil || len(s.Files) != 2 {
		t.Errorf("a shard with its footer: %v", err)
	}
}

func TestR_HF_032_HashesAreWrittenAsXetCoreSpellsThem(t *testing.T) {
	h, err := xet.ParseHash(fixtureXorbHash)
	if err != nil || h.String() != fixtureXorbHash {
		t.Fatalf("round trip: %s, %v", h, err)
	}
	// xet-core writes each 64-bit word little-endian and spells it most significant digit first.
	if got := hex.EncodeToString(h[:8]); got != "07fbcf5ab95806ca" {
		t.Errorf("first word stored as %s", got)
	}
	d := sha256.Sum256([]byte("x"))
	if xet.HashOfDigest(d).Digest() != d || xet.HashOfDigest(d).String() != hex.EncodeToString(d[:]) {
		t.Error("a SHA-256 does not round-trip")
	}
	for _, s := range []string{fixtureXorbHash[:63], fixtureXorbHash[:63] + "g"} {
		_, err := xet.ParseHash(s)
		refused(t, s, err)
	}
}

// FuzzR_HF_032_ReadXorb: whatever the bytes, the xorb reader returns an index or a refusal and never panics, and an index it
// returns stays within a xorb's bounds and reads back to as many bytes as it declares (R-ARCH-028).
func FuzzR_HF_032_ReadXorb(f *testing.F) {
	raw := fixture(f, "two-files.xorb")
	f.Add(raw[:11112+5560+8]) // the first two chunks, BG4 and LZ4
	f.Add(raw[:100])
	small, _ := xet.AppendChunk(nil, []byte("hello"))
	f.Add(small)
	f.Add(append(header(0, 4, 3, 4), "abcd"...))
	f.Fuzz(func(t *testing.T, data []byte) {
		x, err := xet.ReadXorb(bytes.NewReader(data))
		if err != nil {
			if !errors.Is(err, xet.ErrMalformed) {
				t.Fatalf("unclassified error %v", err)
			}
			return
		}
		if len(x.Chunks) == 0 || len(x.Chunks) > xet.MaxXorbChunks || x.UncompressedBytes > xet.MaxXorbBytes {
			t.Fatalf("accepted %d chunks of %d bytes", len(x.Chunks), x.UncompressedBytes)
		}
		var out bytes.Buffer
		n, err := x.WriteChunks(&out, bytes.NewReader(data), 0, uint32(len(x.Chunks)))
		if err != nil || n != x.UncompressedBytes {
			t.Fatalf("read back %d of %d bytes: %v", n, x.UncompressedBytes, err)
		}
	})
}

// FuzzR_HF_032_ReadShard: whatever the bytes, the shard reader returns its files or a refusal and never panics, and every segment
// it returns names a non-empty chunk range within a xorb's bounds (R-ARCH-028).
func FuzzR_HF_032_ReadShard(f *testing.F) {
	shard := fixture(f, "two-files.shard")
	f.Add(shard)
	f.Add(shard[:300])
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := xet.ReadShard(bytes.NewReader(data), 1<<20)
		if err != nil {
			if !errors.Is(err, xet.ErrMalformed) {
				t.Fatalf("unclassified error %v", err)
			}
			return
		}
		for _, file := range s.Files {
			if len(file.Verification) != 0 && len(file.Verification) != len(file.Segments) {
				t.Fatalf("%d verification entries for %d segments", len(file.Verification), len(file.Segments))
			}
			for _, seg := range file.Segments {
				if seg.Start >= seg.End || seg.End > xet.MaxXorbChunks || seg.Bytes > xet.MaxXorbBytes {
					t.Fatalf("accepted segment %+v", seg)
				}
			}
		}
	})
}
