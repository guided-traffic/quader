package untrusted_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// R-ARCH-028: zeros between the gzip stream and the end of the file are padding, however many, and are read to the end, so that a digest
// of the file covers them; any other byte there, an empty or a second member too, is refused, and so is every byte after a tar that is not
// gzip-compressed (Q-ARCH-1601). Unit, archives of about 100 bytes and at most 100 KiB of zeros, milliseconds.
func TestR_ARCH_028_OnlyZerosMayFollowTheGzipStream(t *testing.T) {
	fill := func(tw *tar.Writer) { file(t, tw, "a", "x") }
	good, zst := tarGz(t, fill), tarZst(t, nil, fill)
	zr, err := gzip.NewReader(bytes.NewReader(good))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	var empty bytes.Buffer
	if err := gzip.NewWriter(&empty).Close(); err != nil {
		t.Fatal(err)
	}
	zeros := func(n int) []byte { return make([]byte, n) }

	// One zero, one past a record of 10 KiB, and more than the reader holds at a time.
	for _, n := range []int{0, 1, 10<<10 + 1, 100 << 10} {
		src := bytes.NewReader(slices.Concat(good, zeros(n)))
		tr := untrusted.NewTarGz(context.Background(), src, untrusted.DefaultLimits())
		if _, err := tr.Next(); err != nil {
			t.Fatalf("%d zeros after the stream: %v", n, err)
		}
		if _, err := tr.Next(); !errors.Is(err, io.EOF) || untrusted.IsRefused(err) {
			t.Errorf("%d zeros after the stream: %v", n, err)
		}
		if src.Len() != 0 {
			t.Errorf("%d zeros after the stream: %d bytes were not read", n, src.Len())
		}
	}

	const gz = "holds data after its gzip stream; only zero padding may follow it"
	for name, c := range map[string]struct {
		data []byte
		want string
		opts []untrusted.TarOption
	}{
		"another byte":             {data: slices.Concat(good, []byte("x")), want: gz},
		"another byte after zeros": {data: slices.Concat(good, zeros(40<<10), []byte("x")), want: gz},
		"an empty member":          {data: slices.Concat(good, empty.Bytes()), want: gz},
		"a second member":          {data: slices.Concat(good, good), want: gz},
		"zeros and a member":       {data: slices.Concat(good, zeros(512), good), want: gz},
		"a plain tar and a byte":   {slices.Concat(plain, []byte("x")), "holds data after its end", []untrusted.TarOption{untrusted.Uncompressed()}},
		"Zstandard and a byte":     {slices.Concat(zst, []byte("x")), "not a valid Zstandard-compressed tar", []untrusted.TarOption{untrusted.ZstdCompressed(0)}},
		"Zstandard and zeros":      {slices.Concat(zst, zeros(512)), "not a valid Zstandard-compressed tar", []untrusted.TarOption{untrusted.ZstdCompressed(0)}},
	} {
		t.Run(name, func(t *testing.T) {
			err := walkWith(c.data, untrusted.DefaultLimits(), c.opts...)
			wantKind(t, err, errs.Unprocessable)
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v, want %q", err, c.want)
			}
		})
	}
}

// R-ARCH-028: the padding has no bound of its own, so its read ends with the caller's context, and a source that breaks off in it is the
// source's failure and no refusal. Unit, at most 1 MiB of zeros made as they are read, milliseconds.
func TestR_ARCH_028_ThePaddingAfterTheGzipStreamEndsWithItsSource(t *testing.T) {
	good := tarGz(t, func(tw *tar.Writer) { file(t, tw, "a", "x") })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := 0
	endless := readerFunc(func(p []byte) (int, error) {
		clear(p)
		if n += len(p); n >= 1<<20 {
			cancel()
		}
		return len(p), nil
	})
	broken := errors.New("connection reset")
	for name, c := range map[string]struct {
		ctx  context.Context
		rest io.Reader
		want error
	}{
		"a cancelled read":        {ctx, endless, context.Canceled},
		"a source that broke off": {context.Background(), io.MultiReader(bytes.NewReader(make([]byte, 40<<10)), failingReader{broken}), broken},
	} {
		tr := untrusted.NewTarGz(c.ctx, io.MultiReader(bytes.NewReader(good), c.rest), untrusted.DefaultLimits())
		if _, err := tr.Next(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := tr.Next(); !errors.Is(err, c.want) || untrusted.IsRefused(err) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

// R-ARCH-028: with LineBreakAtEnd one CR LF, and nothing else, may end a plain tar after its zeros; without it, and in a compressed
// archive, those two bytes are refused as any other (formats/rubygems.md Q-GEMS-67). Unit, archives of 2 KiB, milliseconds.
func TestR_ARCH_028_OneLineBreakMayEndAPlainTarThatAdmitsIt(t *testing.T) {
	good := tarGz(t, func(tw *tar.Writer) { file(t, tw, "a", "x") })
	zr, err := gzip.NewReader(bytes.NewReader(good))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	var inside bytes.Buffer
	gw := gzip.NewWriter(&inside)
	if _, err := gw.Write(append(slices.Clone(plain), "\r\n"...)); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	crlf, admits := []byte("\r\n"), []untrusted.TarOption{untrusted.Uncompressed(), untrusted.LineBreakAtEnd()}
	// The last chunk may end between the two bytes: finish reads 32 KiB at a time.
	for name, b := range map[string][]byte{"no more zeros": plain, "zeros up to the chunk's last byte": append(slices.Clone(plain), make([]byte, 32<<10-1)...)} {
		if err := walkWith(slices.Concat(b, crlf), untrusted.DefaultLimits(), admits...); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, c := range map[string]struct {
		data []byte
		want string
		opts []untrusted.TarOption
	}{
		"without the option":        {slices.Concat(plain, crlf), "data after its end", admits[:1]},
		"a byte more":               {slices.Concat(plain, crlf, []byte("x")), "data after its end", admits},
		"twice":                     {slices.Concat(plain, crlf, crlf), "data after its end", admits},
		"before zeros":              {slices.Concat(plain, crlf, make([]byte, 512)), "data after its end", admits},
		"a line feed alone":         {slices.Concat(plain, crlf[1:]), "data after its end", admits},
		"after the gzip stream":     {slices.Concat(good, crlf), "data after its gzip stream", admits[1:]},
		"inside of the gzip stream": {inside.Bytes(), "data after its end", admits[1:]},
	} {
		err := walkWith(c.data, untrusted.DefaultLimits(), c.opts...)
		wantKind(t, err, errs.Unprocessable)
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}
