package repodata_test

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// zckBound is what the zchunk files of the tests may decompress to.
const zckBound = 64 << 10

// zckInt is v as a compressed integer of a zchunk header.
func zckInt(v int) []byte {
	var out []byte
	for ; v > 0x7f; v >>= 7 {
		out = append(out, byte(v&0x7f))
	}
	return append(out, byte(v)|0x80)
}

// zckPiece is a chunk: its bytes, the size its index entry gives its content, and the checksum it gives its bytes, nil for the right one.
type zckPiece struct {
	data  []byte
	plain int
	sum   []byte
}

// zckFile is what a hostile zchunk file says; its checksums are right unless a case sets one.
type zckFile struct {
	magic                       string
	sumType, flags, compression int
	pieces                      []zckPiece // the dictionary first
	count                       int        // added to the number of chunks
	index, signatures, tail     []byte
	dataSum                     []byte
}

func (z zckFile) bytes() []byte {
	index := append(zckInt(z.sumType), zckInt(len(z.pieces)+z.count)...)
	var data []byte
	for _, p := range z.pieces {
		sum := p.sum
		if sum == nil {
			b1, b256, b512 := sha1.Sum(p.data), sha256.Sum256(p.data), sha512.Sum512(p.data)
			sum = [][]byte{b1[:], b256[:], b512[:], b512[:16]}[z.sumType]
		}
		index = append(append(append(index, sum...), zckInt(len(p.data))...), zckInt(p.plain)...)
		data = append(data, p.data...)
	}
	index = append(index, z.index...)
	dataSum := z.dataSum
	if dataSum == nil {
		s := sha256.Sum256(data)
		dataSum = s[:]
	}
	head := slices.Concat(dataSum, zckInt(z.flags), zckInt(z.compression), zckInt(len(index)), index, z.signatures)
	return slices.Concat(zckHeader(z.magic, head), data, z.tail)
}

// zckHeader is the lead of a header with its right checksum, and the header.
func zckHeader(magic string, head []byte) []byte {
	lead := slices.Concat([]byte(magic), zckInt(1), zckInt(len(head)))
	sum := sha256.Sum256(append(bytes.Clone(lead), head...))
	return slices.Concat(lead, sum[:], head)
}

func readZck(r io.Reader, max int64) (string, error) {
	zr, err := repodata.Decompress(context.Background(), r, "x.xml.zck", max)
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(zr)
	return string(b), err
}

// TestR_RPM_016_AZchunkFileReadsToItsText: the files zck wrote of createrepo_c's primary, without a dictionary and with one zstd trained,
// read to the same bytes, whole and byte by byte; damaged at any byte or cut at any they are refused, and the error of the file's own
// reader stays that. Unit, some 100 ms, 1.8 KB each.
func TestR_RPM_016_AZchunkFileReadsToItsText(t *testing.T) {
	want := string(testdata(t, "createrepo", "primary.xml"))
	for _, name := range []string{"primary.xml.zck", "primary-dict.xml.zck"} {
		file := testdata(t, "createrepo", name)
		for how, r := range map[string]io.Reader{"whole": bytes.NewReader(file), "byte by byte": iotest.OneByteReader(bytes.NewReader(file))} {
			if got, err := readZck(r, zckBound); err != nil || got != want {
				t.Errorf("%s, %s: %d bytes, %v; want the %d of primary.xml", name, how, len(got), err, len(want))
			}
		}
		for i := range file {
			damaged := bytes.Clone(file)
			damaged[i] ^= 0x10
			if _, err := readZck(bytes.NewReader(damaged), zckBound); err == nil {
				t.Errorf("%s: byte %d damaged is read", name, i)
			}
			if _, err := readZck(bytes.NewReader(file[:i]), zckBound); err == nil {
				t.Errorf("%s: cut at byte %d is read", name, i)
			}
		}
		broken := errors.New("the spool is gone")
		for _, n := range []int{3, 40, 200, 1600} {
			r := io.MultiReader(bytes.NewReader(file[:n]), iotest.ErrReader(broken))
			if err := repodata.CheckAddresses(t.Context(), r, name, repodata.Named{List: true}, zckBound); !errors.Is(err, broken) {
				t.Errorf("%s: a source lost at byte %d: %v; want its error", name, n, err)
			}
		}
	}
}

// TestR_RPM_016_AZchunkFileThatSaysOneThingAndHoldsAnotherIsRefused: a zchunk file whose checksums are right and whose header a client
// could read otherwise than its chunks, or that passes a bound, is refused. Unit, milliseconds, bytes; one dictionary of 1 MiB of zeros.
func TestR_RPM_016_AZchunkFileThatSaysOneThingAndHoldsAnotherIsRefused(t *testing.T) {
	enc := func(opts ...zstd.EOption) *zstd.Encoder {
		e, err := zstd.NewWriter(nil, append(opts, zstd.WithSingleSegment(true))...) // declares its size, as the reference encoder does
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	plain := enc()
	of := func(e *zstd.Encoder, text string) zckPiece {
		return zckPiece{data: e.EncodeAll([]byte(text), nil), plain: len(text)}
	}
	// The dictionary of the fixture: its first chunk, 689 bytes behind a header of 156.
	dictFrame := testdata(t, "createrepo", "primary-dict.xml.zck")[156 : 156+689]
	dec, err := zstd.NewReader(nil)
	if err != nil {
		t.Fatal(err)
	}
	trained, err := dec.DecodeAll(dictFrame, nil)
	if err != nil {
		t.Fatal(err)
	}
	dict := zckPiece{data: dictFrame, plain: len(trained)}
	var streamed bytes.Buffer // a frame that declares no size, as a stream's encoder writes one
	w := enc(zstd.WithEncoderConcurrency(1))
	w.Reset(&streamed)
	for range 2 {
		if _, err := io.WriteString(w, "<m/>"); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	const text = "<metadata>one and one and one</metadata>"
	a, b := of(plain, text[:20]), of(plain, text[20:])
	good := func() zckFile {
		return zckFile{magic: "\x00ZCK1", sumType: 3, compression: 2, pieces: []zckPiece{{}, a, b}, signatures: zckInt(0)}
	}
	const (
		read     = ""
		tooLarge = "payload_too_large"
		header   = "its header is not one of a zchunk file"
		flags    = "flags Quader does not read"
		size     = "does not declare the"
	)
	for label, c := range map[string]struct {
		edit func(*zckFile)
		want string // what the refusal says
	}{
		"as it should be": {func(*zckFile) {}, read},
		"SHA-1 chunks":    {func(z *zckFile) { z.sumType = 0 }, read},
		"SHA-256 chunks":  {func(z *zckFile) { z.sumType = 1 }, read},
		"SHA-512 chunks":  {func(z *zckFile) { z.sumType = 2 }, read},
		"an empty chunk":  {func(z *zckFile) { z.pieces = []zckPiece{{}, a, {}, b, {}} }, read},
		"an empty frame": {func(z *zckFile) {
			z.pieces = append(z.pieces, zckPiece{data: []byte("\x28\xb5\x2f\xfd\x20\x00\x01\x00\x00")})
		}, read},
		"a dictionary":        {func(z *zckFile) { e := enc(zstd.WithEncoderDict(trained)); z.pieces = []zckPiece{dict, of(e, text)} }, read},
		"a detached header":   {func(z *zckFile) { z.magic = "\x00ZHR1" }, "it is no zchunk file"},
		"streams":             {func(z *zckFile) { z.flags = 1 }, flags},
		"optional elements":   {func(z *zckFile) { z.flags = 2 }, flags},
		"a second checksum":   {func(z *zckFile) { z.flags = 4 }, flags},
		"uncompressed chunks": {func(z *zckFile) { z.compression = 0 }, "not compressed with Zstandard"},
		"a signature":         {func(z *zckFile) { z.signatures = append(zckInt(1), 0x80, 0x80) }, header},
		"no signature count":  {func(z *zckFile) { z.signatures = nil }, header},
		"a chunk more":        {func(z *zckFile) { z.count = 1 }, header},
		"a chunk fewer":       {func(z *zckFile) { z.count = -1 }, header},
		"no chunk":            {func(z *zckFile) { z.pieces = nil }, header},
		"a longer index":      {func(z *zckFile) { z.index = []byte{0x80} }, header},
		"bytes behind":        {func(z *zckFile) { z.tail = a.data }, "goes on behind its last chunk"},
		"another data sum":    {func(z *zckFile) { z.dataSum = make([]byte, 32) }, "its data are not those"},
		"another chunk sum":   {func(z *zckFile) { z.pieces[2].sum = make([]byte, 16) }, "a chunk is not the one"},
		"a chunk smaller":     {func(z *zckFile) { z.pieces[1].plain-- }, size},
		"a chunk larger":      {func(z *zckFile) { z.pieces[1].plain++ }, size},
		"content in no bytes": {func(z *zckFile) { z.pieces[1] = zckPiece{plain: 20} }, header},
		"no frame":            {func(z *zckFile) { z.pieces[1].data = []byte("<metadata>one and on") }, "not a Zstandard frame"},
		"a frame of no size":  {func(z *zckFile) { z.pieces[1] = zckPiece{data: streamed.Bytes(), plain: 8} }, size},
		"two frames":          {func(z *zckFile) { z.pieces[1].data = slices.Concat(a.data, b.data) }, "does not hold the number of bytes"},
		"two frames, counted": {func(z *zckFile) { z.pieces[1] = zckPiece{data: slices.Concat(a.data, b.data), plain: len(text)} }, size},
		"a skippable frame":   {func(z *zckFile) { z.pieces[1].data = append([]byte("\x50\x2a\x4d\x18\x00\x00\x00\x00"), a.data...) }, "not a Zstandard frame"},
		// The reference decoder would read this frame with the dictionary, the module without.
		"a frame that names no dictionary":  {func(z *zckFile) { z.pieces[0] = dict }, "names the dictionary 0, its container has 4711"},
		"a frame that names one, none held": {func(z *zckFile) { z.pieces[1] = of(enc(zstd.WithEncoderDict(trained)), text[:20]) }, "names the dictionary 4711, its container has 0"},
		"a dictionary of plain text":        {func(z *zckFile) { z.pieces[0] = of(plain, "<metadata>") }, "not a Zstandard dictionary"},
		"an empty dictionary":               {func(z *zckFile) { z.pieces[0] = zckPiece{data: plain.EncodeAll(nil, nil)} }, header},
		"contents past the bound together":  {func(z *zckFile) { p := of(plain, strings.Repeat("x", zckBound/2+1)); z.pieces = []zckPiece{{}, p, p} }, tooLarge},
		"a window past the bound": {func(z *zckFile) {
			z.pieces[1] = zckPiece{data: []byte("\x28\xb5\x2f\xfd\x40\xa8\x00\x00\x01\x00\x00"), plain: 256}
		}, tooLarge},
	} {
		z := good()
		c.edit(&z)
		got, err := readZck(bytes.NewReader(z.bytes()), zckBound)
		if c.want == read && (err != nil || got != text) || c.want != read && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %q, %v; want %q", label, got, err, c.want)
		}
	}
	z := good()
	z.pieces[0] = of(plain, strings.Repeat("\x00", 1<<20+1))
	if _, err := readZck(bytes.NewReader(z.bytes()), 4<<20); !untrusted.IsTooLarge(err) {
		t.Errorf("a dictionary past 1 MiB: %v; want it too large", err)
	}
	// A header of 9 MiB is refused before it is read.
	lead := slices.Concat([]byte("\x00ZCK1"), zckInt(1), zckInt(9<<20))
	if _, err := readZck(io.MultiReader(bytes.NewReader(lead), strings.NewReader(strings.Repeat("\x00", 32))), zckBound); !untrusted.IsTooLarge(err) {
		t.Errorf("a header of 9 MiB: %v; want it too large", err)
	}
}

// FuzzR_RPM_016_Zchunk: whatever stands behind a right header checksum ends in a text within the bound or in an error.
func FuzzR_RPM_016_Zchunk(f *testing.F) {
	for name, header := range map[string]int{"primary.xml.zck": 154, "primary-dict.xml.zck": 156, "primary-baseurl.xml.zck": 134} {
		file := testdata(f, "createrepo", name)
		f.Add(file[8+32:header], file[header:])
	}
	f.Add([]byte{}, []byte{})
	f.Fuzz(func(t *testing.T, head, data []byte) {
		if got, err := readZck(bytes.NewReader(append(zckHeader("\x00ZCK1", head), data...)), zckBound); err == nil && len(got) > zckBound {
			t.Fatalf("%d bytes, past the bound of %d", len(got), zckBound)
		}
	})
}

// TestR_ARCH_028_AZchunkFileRefusedAtItsDictionaryHoldsNoCharge: a zchunk file whose dictionary does not read is refused, and what its
// decoder was charged is given back with the refusal and not with the request (architecture.md Q-ARCH-219300). Unit, microseconds, bytes.
func TestR_ARCH_028_AZchunkFileRefusedAtItsDictionaryHoldsNoCharge(t *testing.T) {
	enc, err := zstd.NewWriter(nil, zstd.WithSingleSegment(true))
	if err != nil {
		t.Fatal(err)
	}
	const text = "<metadata></metadata>"
	frame := enc.EncodeAll([]byte(text), nil)
	for name, dict := range map[string]zckPiece{
		"another checksum": {data: frame, plain: len(text), sum: make([]byte, 16)},
		"cut":              {data: frame[:len(frame)-4], plain: len(text)},
		"no dictionary":    {data: frame, plain: len(text)},
	} {
		file := zckFile{magic: "\x00ZCK1", sumType: 3, compression: 2, pieces: []zckPiece{dict}, signatures: zckInt(0)}.bytes()
		var l formattest.WorkLedger
		if _, err := repodata.Decompress(l.In(t.Context()), bytes.NewReader(file), "x.xml.zck", zckBound); err == nil || l.Charged == 0 || l.Held != 0 {
			t.Errorf("%s: %v with %d bytes charged and %d held, want a refusal that holds none", name, err, l.Charged, l.Held)
		}
	}
}
