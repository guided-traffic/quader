// Package debfile reads a Debian binary package (deb(5), R-DEB-007) and returns its normalized control paragraph. It reads the ar
// container through untrusted.NewAr, the control archive through the bounded decompressors of untrusted and the control file through
// the strict deb822 parser of package control, within the bounds of R-DEB-034. Read never decompresses the data archive; ReadContents reads
// it, and the scripts of the control archive, once the file is stored (contents.go, scripts.go). It is a leaf.
package debfile

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxControlArchiveBytes bounds the compressed control archive (R-DEB-034).
const MaxControlArchiveBytes = 16 << 20

// ControlLimits are the bounds of a control archive (R-DEB-034): 1,000 entries, 64 MiB decompressed, a ratio of 100:1 and a control file of
// at most 1 MiB.
func ControlLimits() untrusted.Limits {
	return untrusted.Limits{Entries: 1000, UncompressedBytes: 64 << 20, Ratio: 100, ManifestEntryBytes: 1 << 20}
}

// ratioSlack is what the decompressor may have read ahead of the bytes it has consumed.
const ratioSlack = 128 << 10

// foreignFields are the fields other archives' indexes add beside those of Quader's (control.ListedFields); an uploaded paragraph carries
// neither into the index (R-DEB-007).
var foreignFields = [...]string{"SHA1", "SHA512", "Description-md5"}

// Required are the fields every package declares (R-DEB-007).
var Required = [...]string{"Package", "Version", "Architecture", "Maintainer", "Description"}

// Package is what the reading of a package file yields.
type Package struct {
	// Name, Version and Architecture are the declared identity; the grammars of R-DEB-002 are the format's to apply.
	Name, Version, Architecture string
	// Source is the name of the source package: the Source field without a version in parentheses, else Name.
	Source string
	// Control is the normalized paragraph: the fields in their order without the computed ones.
	Control control.Paragraph
}

var binaryRE = regexp.MustCompile(`^2\.[0-9]{1,4}\n$`)

func invalid(detail string) error {
	return errs.E(errs.Unprocessable, errs.CodeDebInvalidArchive, "The upload is not a valid Debian package: "+detail+".")
}

// Read reads the package file ra of the given size. lim holds the bounds of the control archive: Entries, UncompressedBytes, Ratio and
// ManifestEntryBytes (the control file), and the time of the read, Deadline. A violation is 422 deb_invalid_archive,
// deb_unsupported_compression or deb_invalid_control, a crossed bound 413, deb_control_too_large where the control data cross it; the end
// of ctx and an error of ra pass through.
func Read(ctx context.Context, ra io.ReaderAt, size int64, lim untrusted.Limits) (*Package, error) {
	lim = untrusted.DefaultLimits().Tighten(lim)
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	src := &timedAt{ctx: ctx, ra: ra}
	p, err := readMembers(ctx, src, size, lim)
	if err != nil && src.err != nil {
		return nil, src.err
	}
	return p, err
}

// timedAt ends a read when ctx ends or the file's store fails, and keeps why: the readers above it say of a file cut short that it is
// damaged. The control archive is decompressed as it is read and by a bounded ratio, so no work goes on for long without a read of the file.
type timedAt struct {
	ctx context.Context
	ra  io.ReaderAt
	err error
}

func (t *timedAt) ReadAt(p []byte, off int64) (int, error) {
	if t.err == nil {
		t.err = untrusted.Ended(t.ctx)
	}
	if t.err != nil {
		return 0, t.err
	}
	n, err := t.ra.ReadAt(p, off)
	if err != nil && !errors.Is(err, io.EOF) {
		t.err = err
	}
	return n, err
}

// readMembers is Read without the time.
func readMembers(ctx context.Context, ra io.ReaderAt, size int64, lim untrusted.Limits) (*Package, error) {
	ar, err := untrusted.NewAr(ra, size, lim)
	if err != nil {
		return nil, err
	}
	m, err := ar.Next()
	if err != nil || m.Name != "debian-binary" {
		return nil, invalid("the first member is not debian-binary")
	}
	body, err := ar.Open()
	if err != nil {
		return nil, err
	}
	if m.Size > 16 {
		return nil, invalid("debian-binary is too long")
	}
	ver, err := io.ReadAll(body)
	if err != nil || !binaryRE.Match(ver) {
		return nil, invalid("debian-binary does not name a format version 2.x")
	}

	m, err = ar.Next()
	if err != nil {
		return nil, invalid("there is no control archive")
	}
	ext, ok := strings.CutPrefix(m.Name, "control.tar")
	if !ok {
		return nil, invalid("the second member is not the control archive")
	}
	if !knownCompression(ext) {
		return nil, errs.E(errs.Unprocessable, errs.CodeDebUnsupportedCompression,
			"The control archive is compressed with a method Quader does not read; use none, gzip, xz or zstd.")
	}
	if m.Size > MaxControlArchiveBytes {
		return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, "The control archive is larger than 16 MiB.")
	}
	cbody, err := ar.Open()
	if err != nil {
		return nil, err
	}
	file, err := controlFile(ctx, cbody, ext, lim)
	if err != nil {
		return nil, err
	}

	m, err = ar.Next()
	if err != nil {
		return nil, invalid("there is no data archive")
	}
	if rest, ok := strings.CutPrefix(m.Name, "data.tar"); !ok || !validDataSuffix(rest) {
		return nil, invalid("the third member is not the data archive")
	}
	for {
		m, err = ar.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if !strings.HasPrefix(m.Name, "_") {
			return nil, invalid("the member " + m.Name + " is not one a package has")
		}
	}
	return fromControl(file)
}

func knownCompression(ext string) bool {
	switch ext {
	case "", ".gz", ".xz", ".zst":
		return true
	}
	return false
}

// validDataSuffix admits the compressions dpkg writes for the data archive; Read never decompresses it.
func validDataSuffix(ext string) bool {
	switch ext {
	case "", ".gz", ".xz", ".zst", ".bz2", ".lzma":
		return true
	}
	return false
}

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// ratioReader fails a stream that decompresses by more than ratio:1.
type ratioReader struct {
	out   io.Reader
	in    *countReader
	ratio int64
	read  int64
}

func (r *ratioReader) Read(p []byte) (int, error) {
	n, err := r.out.Read(p)
	r.read += int64(n)
	if r.read > r.ratio*r.in.n+ratioSlack {
		return n, untrusted.TooLarge(fmt.Sprintf("the control archive compresses by more than %d:1", r.ratio),
			untrusted.PastRatio(int(r.ratio), r.read, r.in.n))
	}
	return n, err
}

func decompress(ctx context.Context, r io.Reader, ext string, lim untrusted.Limits) (io.Reader, error) {
	switch ext {
	case "":
		return r, nil
	case ".gz":
		zr, err := gzip.NewReader(r)
		if err != nil {
			return nil, invalid("the control archive is not valid gzip")
		}
		return zr, nil
	case ".xz":
		xr, err := untrusted.NewXZReader(ctx, r, lim)
		if err != nil {
			return nil, invalid("the control archive is not valid xz")
		}
		return xr, nil
	default:
		zr, err := untrusted.NewZstdReader(ctx, r, lim)
		if err != nil {
			return nil, invalid("the control archive is not valid Zstandard")
		}
		return zr, nil
	}
}

// walkControl hands every entry of the control archive to visit, in the archive's order, the one walk of the upload's reading (the control
// file) and of the maintainer scripts' (R-DEB-3980): the archive holds at most lim.Entries, decompresses to at most lim.UncompressedBytes
// and by at most lim.Ratio:1. visit reads what it keeps of the entry's content; the rest is skipped.
func walkControl(ctx context.Context, member io.Reader, ext string, lim untrusted.Limits, visit func(h *tar.Header, content io.Reader) error) error {
	in := &countReader{r: member}
	dec, err := decompress(ctx, in, ext, lim)
	if err != nil {
		return err
	}
	defer untrusted.CloseDecoder(dec) // the walk ends with the tar, which may be before the stream's end
	limited := untrusted.Limit(&ratioReader{out: dec, in: in, ratio: int64(lim.Ratio)}, lim.UncompressedBytes)
	tr := untrusted.NewGuardedTar(limited)
	for entries := 1; ; entries++ {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return tarError(err)
		}
		if entries > lim.Entries {
			return untrusted.TooLarge(fmt.Sprintf("the control archive holds more than %d entries", lim.Entries),
				errs.WithBound(errs.BoundArchiveEntries, int64(lim.Entries), int64(entries)))
		}
		if err := visit(h, tr); err != nil {
			return err
		}
	}
}

// controlFile reads the member ./control of the control archive. Every other entry is skipped, and counted (walkControl).
func controlFile(ctx context.Context, member io.Reader, ext string, lim untrusted.Limits) ([]byte, error) {
	var file []byte
	err := walkControl(ctx, member, ext, lim, func(h *tar.Header, content io.Reader) (err error) {
		if name := strings.TrimPrefix(path.Clean(h.Name), "./"); name != "control" {
			return nil
		}
		if h.Typeflag != tar.TypeReg {
			return invalid("control is not a regular file")
		}
		if file != nil {
			return invalid("the control archive holds control twice")
		}
		if h.Size > lim.ManifestEntryBytes {
			return controlTooLarge("The control file is larger than 1 MiB.",
				errs.WithBound(errs.BoundArchiveEntryBytes, lim.ManifestEntryBytes, h.Size))
		}
		file, err = io.ReadAll(io.LimitReader(content, lim.ManifestEntryBytes+1))
		if err != nil {
			return tarError(err)
		}
		if file == nil {
			file = []byte{}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, invalid("the control archive has no control file")
	}
	return file, nil
}

// tarError keeps the 413 of a crossed bound and turns every other failure of the archive into 422 deb_invalid_archive, which says what the
// guard over the header blocks or a decompressor refused.
func tarError(err error) error {
	if e, ok := errs.As(err); ok {
		if e.Code == untrusted.CodeRefused {
			return invalid("the control archive cannot be read: " + e.Detail)
		}
		return err
	}
	return invalid("the control archive cannot be read")
}

// controlTooLarge is the refusal of control data past a bound of the index (R-DEB-007), which detail names.
func controlTooLarge(detail string, opts ...errs.Option) error {
	return errs.E(errs.TooLarge, errs.CodeDebControlTooLarge, detail, opts...)
}

func fromControl(file []byte) (*Package, error) {
	p, err := control.Parse(file)
	if e, ok := errs.As(err); ok && e.Kind == errs.TooLarge {
		return nil, controlTooLarge("The control data is past a bound: " + e.Detail + ".")
	}
	if err != nil {
		return nil, control.Refusal(err)
	}
	for _, name := range Required {
		if v, ok := p.Get(name); !ok || strings.TrimSpace(v) == "" {
			return nil, control.Refusal(&control.Error{Field: name, Reason: "the field is required"})
		}
	}
	norm := p.Without(control.ListedFields[:]...).Without(foreignFields[:]...)
	if len(norm.Fields) > control.MaxStoredFields {
		return nil, controlTooLarge(fmt.Sprintf(
			"The control data has more fields than the index can list with the %d it adds: at most %d.", len(control.ListedFields), control.MaxStoredFields))
	}
	// The normalized paragraph is what the index lists: at most 1 MiB (R-DEB-007).
	out, err := norm.Bytes()
	if err != nil {
		return nil, control.Refusal(err)
	}
	if len(out) > control.MaxFieldBytes {
		return nil, controlTooLarge("The normalized control data is larger than 1 MiB.")
	}
	pkg := &Package{Name: p.Value("Package"), Version: p.Value("Version"), Architecture: p.Value("Architecture"), Control: norm}
	pkg.Source = pkg.Name
	if s, ok := p.Get("Source"); ok {
		name, _, _ := strings.Cut(strings.TrimSpace(s), " ")
		if name == "" {
			return nil, control.Refusal(&control.Error{Field: "Source", Reason: "the field is empty"})
		}
		pkg.Source = name
	}
	return pkg, nil
}
