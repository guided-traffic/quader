package manifest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// tarBytes is a tar of one empty file under the header's format.
func tarBytes(t *testing.T, name string, format tar.Format) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	if err := w.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Format: format}); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// signedSum rewrites the checksum of a header with the sum over its bytes signed, as old writers did.
func signedSum(header []byte) []byte {
	b := bytes.Clone(header)
	copy(b[tarSumAt:tarSumEnd], "        ")
	sum := 0
	for _, c := range b[:LayerHeadBytes] {
		sum += int(int8(c))
	}
	for i := tarSumAt + 5; i >= tarSumAt; i-- {
		b[i], sum = byte('0'+sum&7), sum>>3
	}
	b[tarSumAt+6], b[tarSumAt+7] = 0, ' '
	return b
}

// TestR_SIG_063_ALayerBeginsAsAnArchiveOrAsADocument: every start an archive has is recognised from its first 512 bytes, and no document a
// signature, an attestation or an SBOM is. Unit, milliseconds, at most 1 KiB each.
func TestR_SIG_063_ALayerBeginsAsAnArchiveOrAsADocument(t *testing.T) {
	plain := tarBytes(t, "etc/motd", tar.FormatUSTAR)
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	wrong := bytes.Clone(plain)
	wrong[0]++
	noSum := bytes.Clone(plain)
	copy(noSum[tarSumAt:tarSumEnd], make([]byte, 8))
	padded := bytes.Clone(plain)
	copy(padded[tarSumAt:tarSumEnd], append([]byte("  "), padded[tarSumAt:tarSumAt+6]...))
	for name, c := range map[string]struct {
		layer []byte
		want  bool
	}{
		"gzip":                                 {gzipped(t, plain), true},
		"gzip, cut after its magic bytes":      {[]byte("\x1f\x8b"), true},
		"Zstandard":                            {enc.EncodeAll(plain, nil), true},
		"Zstandard behind a skippable frame":   {append([]byte("\x5a\x2a\x4d\x18\x00\x00\x00\x00"), enc.EncodeAll(plain, nil)...), true},
		"bzip2":                                {[]byte("BZh9\x31\x41\x59\x26\x53\x59rest"), true},
		"bzip2 of nothing":                     {[]byte("BZh9\x17\x72\x45\x38\x50\x90\x00\x00\x00\x00"), true},
		"xz":                                   {[]byte("\xfd7zXZ\x00\x00\x04"), true},
		"a USTAR header":                       {plain, true},
		"a PAX header":                         {tarBytes(t, "etc/"+string(bytes.Repeat([]byte("ä"), 120)), tar.FormatPAX), true},
		"a GNU header":                         {tarBytes(t, string(bytes.Repeat([]byte("a"), 200)), tar.FormatGNU), true},
		"a header of a file named as bzip2":    {tarBytes(t, "BZh9", tar.FormatUSTAR), true},
		"a header summed over signed bytes":    {signedSum(tarBytes(t, "etc/m\xc3\xb6td", tar.FormatGNU)), true},
		"a header with its sum behind spaces":  {padded, true},
		"a block of zero bytes":                {make([]byte, 2*LayerHeadBytes), true},
		"a header whose sum is wrong":          {wrong, false},
		"a header without a sum":               {noSum, false},
		"a header cut short":                   {plain[:LayerHeadBytes-1], false},
		"fewer zero bytes than a block":        {make([]byte, LayerHeadBytes-1), false},
		"an empty layer":                       {nil, true},
		"three bytes":                          {[]byte("\x50\x2a\x4d"), false},
		"a simple signing payload":             {[]byte(`{"critical":{"type":"cosign container image signature"}}`), false},
		"an in-toto statement longer than 512": {append([]byte(`{"_type":"https://in-toto.io/Statement/v0.1","subject":[`), bytes.Repeat([]byte(" "), 600)...), false},
		"an XML document":                      {[]byte(`<?xml version="1.0"?><bom/>`), false},
		"an SPDX tag-value document":           {[]byte("SPDXVersion: SPDX-2.3\n"), false},
	} {
		if got := BeginsAsArchive(c.layer[:min(len(c.layer), LayerHeadBytes)]); got != c.want {
			t.Errorf("%s: an archive %v, want %v", name, got, c.want)
		}
	}
}

// TestR_SIG_063_OneArchiveAmongTheLayersDecides: the layers are read in order up to the first archive; one that cannot be read leaves them
// unread unless a later one is an archive. Unit, milliseconds, bytes.
func TestR_SIG_063_OneArchiveAmongTheLayersDecides(t *testing.T) {
	doc, archive, lacking := []byte("{}"), []byte("\x1f\x8b"), []byte(nil)
	for name, c := range map[string]struct {
		layers [][]byte
		want   Layers
		asked  int
	}{
		"documents":                       {[][]byte{doc, doc}, LayersDocuments, 2},
		"an archive first":                {[][]byte{archive, doc}, LayersArchive, 1},
		"a lacking layer":                 {[][]byte{doc, lacking, doc}, LayersUnread, 3},
		"an archive behind a lacking one": {[][]byte{lacking, archive}, LayersArchive, 2},
	} {
		asked := 0
		got := ReadLayers(len(c.layers), func(i int) ([]byte, bool) {
			asked++
			return c.layers[i], c.layers[i] != nil
		})
		if got != c.want || asked != c.asked {
			t.Errorf("%s: %d after %d layers, want %d after %d", name, got, asked, c.want, c.asked)
		}
	}
	broken := errors.New("broken")
	if b, err := ReadLayerHead(io.NopCloser(io.MultiReader(bytes.NewReader(doc), failing{broken}))); !errors.Is(err, broken) {
		t.Errorf("a read that breaks: %q, %v", b, err)
	}
	if b, err := ReadLayerHead(io.NopCloser(bytes.NewReader(make([]byte, 600)))); err != nil || len(b) != LayerHeadBytes {
		t.Errorf("a longer layer: %d bytes, %v", len(b), err)
	}
}

type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }
