// Package tarball reads a Hex package tarball (R-HEX-005, Q-HEX-14 of docs/spec/formats/hex.md): an uncompressed tar of VERSION,
// CHECKSUM, metadata.config and contents.tar.gz, as the specifications' package_tarball.md describes it and hex_core 0.22.0's
// hex_tarball.erl (commit e15d3a2e3ad6) unpacks it.
//
// Read takes the tarball as a stream, once, in any order of its members, and returns its two checksums, its metadata and the README
// of contents.tar.gz. The outer checksum is the SHA-256 of the bytes as they came; the inner checksum is the SHA-256 of VERSION,
// metadata.config and contents.tar.gz concatenated, which CHECKSUM must hold (inner_checksum/3 and check_inner_checksum/1).
// metadata.config is read by the term reader of internal/formats/hex/erlterm and never evaluated. contents.tar.gz is walked within
// bounds and nothing of it is written anywhere; an entry the client's extraction refuses is refused here (Q-HEX-54). Every bound is
// errs.TooLarge marked with errs.WithBound; every other refusal is errs.Unprocessable with one of the errors below as its cause.
// CheckDocs (docs.go) reads a release's documentation tarball by the same rules of an archive the client unpacks (R-HEX-013).
//
// The package is a leaf: it imports errs, internal/formats/untrusted, internal/formats/hex/etf, internal/formats/hex/erlterm,
// internal/formats/hex/hexver and the standard library.
package tarball

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/hex/erlterm"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The members of a tarball.
const (
	MemberVersion  = "VERSION"
	MemberChecksum = "CHECKSUM"
	MemberMetadata = erlterm.FileName
	MemberContents = "contents.tar.gz"
)

// FormatVersion is the only VERSION a tarball may hold: hex_core's ?VERSION.
const FormatVersion = "3"

// The largest VERSION and CHECKSUM: hex_core's ?MAX_VERSION_SIZE and ?MAX_CHECKSUM_SIZE.
const (
	maxVersionBytes  = 32
	maxChecksumBytes = 128
)

var (
	// ErrTarball is the cause of a refusal of the outer tar: no tar, a member twice, a member that is no file, a member outside the
	// four, a member missing, a VERSION other than 3.
	ErrTarball = errors.New("the bytes are no Hex package tarball")
	// ErrChecksum is the cause of a refusal of CHECKSUM: no 64 hexadecimal digits, or not the inner checksum of the members.
	ErrChecksum = errors.New("the tarball's CHECKSUM is not its inner checksum")
	// ErrMetadata is the cause of a refusal of metadata.config: terms the reader does not read, a form that is no pair, a field
	// this package reads of another type, no name or no version.
	ErrMetadata = errors.New("the tarball's metadata.config is not Hex's metadata")
	// ErrContents is the cause of a refusal of contents.tar.gz: no gzip-compressed tar, an entry the client's extraction refuses.
	ErrContents = errors.New("the tarball's contents.tar.gz is not one the client unpacks")
)

// Limits bound what Read reads.
type Limits struct {
	// Bytes is the largest tarball: hex_core's tarball_max_size, 16 MiB.
	Bytes int64
	// ContentsBytes is the most contents.tar.gz may unpack to, the sizes its entries declare: hex_core's
	// tarball_max_uncompressed_size, 128 MiB.
	ContentsBytes int64
	// ContentsEntries is the most entries contents.tar.gz may hold: untrusted's default, 10,000 (hex_core has none, Q-HEX-54).
	ContentsEntries int
	// Ratio is the largest ratio of contents.tar.gz's unpacked bytes to its compressed bytes so far, over the whole stream, beyond
	// RatioAllowance: untrusted's defaults.
	Ratio          int
	RatioAllowance int64
	// Metadata bounds metadata.config: erlterm's 1 MiB and 32 levels (Q-HEX-600).
	Metadata erlterm.Limits
	// MetadataKept is the most metadata.config may take beside its list of files, 128 KiB: a release keeps those fields.
	MetadataKept int
	// ReadmeBytes is the most of the README kept; a longer one is cut (Q-HEX-55).
	ReadmeBytes int
	// Deadline is the time of one read: untrusted's default, 30 s (R-ARCH-028).
	Deadline time.Duration
}

// DefaultLimits are the bounds of R-HEX-005.
func DefaultLimits() Limits {
	return Limits{
		Bytes: 16 << 20, ContentsBytes: 128 << 20, ContentsEntries: 10_000, Ratio: untrusted.DefaultLimits().Ratio,
		RatioAllowance: untrusted.DefaultRatioAllowance,
		Metadata:       erlterm.DefaultLimits(), MetadataKept: 128 << 10, ReadmeBytes: 64 << 10,
		Deadline: untrusted.DefaultLimits().Deadline,
	}
}

// Tarball is what Read returns of a tarball.
type Tarball struct {
	// Size is the tarball's bytes.
	Size int64
	// OuterChecksum is the SHA-256 of the tarball as it came: the release's outer_checksum and mix.lock's last checksum.
	OuterChecksum [32]byte
	// InnerChecksum is the SHA-256 of VERSION, metadata.config and contents.tar.gz, which CHECKSUM holds: the release's
	// inner_checksum and mix.lock's first checksum.
	InnerChecksum [32]byte
	// MetadataConfig is metadata.config as it came.
	MetadataConfig []byte
	// Metadata is what this package reads of it.
	Metadata Metadata
	// Readme is the README of contents.tar.gz, nil without one.
	Readme *Readme
	// Files is the number of regular files in contents.tar.gz.
	Files int
}

// FormatChecksum is a checksum as CHECKSUM and mix.lock write it: 64 upper-case hexadecimal digits (format_checksum/1).
func FormatChecksum(sum [32]byte) string {
	return string(bytes.ToUpper([]byte(hex.EncodeToString(sum[:]))))
}

// reader is the state of one Read.
type reader struct {
	ctx  context.Context
	lim  Limits
	src  *source
	tr   *untrusted.TarReader
	seen map[string]bool

	version, checksum []byte
	tb                Tarball

	inner hash.Hash     // the inner checksum, fed in its order
	loose bool          // ReadPublished: a field of metadata.config that is not Hex's is left empty
	held  *bytes.Buffer // contents.tar.gz when it came before VERSION or metadata.config
}

// Read reads a Hex package tarball from r within lim, its time included (R-HEX-005).
func Read(ctx context.Context, r io.Reader, lim Limits) (*Tarball, error) {
	return readTarball(ctx, r, lim, false)
}

// ReadPublished reads a tarball another repository published (R-HEX-017, Q-HEX-73): as Read does, but a field of metadata.config that is
// missing or of another type is left empty, the name and the version too. Older releases of hex.pm have such fields, and the client
// unpacks them: it holds a tarball to its checksums. A file that does not read as terms and every bound are refused as by Read.
func ReadPublished(ctx context.Context, r io.Reader, lim Limits) (*Tarball, error) {
	return readTarball(ctx, r, lim, true)
}

func readTarball(ctx context.Context, r io.Reader, lim Limits, loose bool) (*Tarball, error) {
	ctx, cancel := untrusted.Limits{Deadline: lim.Deadline}.Context(ctx)
	defer cancel()
	src := &source{r: r, max: lim.Bytes, sum: sha256.New(), over: func(limit, n int64) error {
		return bound(fmt.Sprintf("The tarball is larger than %d bytes.", limit), errs.BoundHexTarballBytes, limit, n, nil)
	}}
	rd := &reader{loose: loose, ctx: ctx, lim: lim, src: src, seen: map[string]bool{}, inner: sha256.New()}
	rd.tr = untrusted.NewTarGz(ctx, rd.src, untrusted.Limits{
		Entries: 16, UncompressedBytes: lim.Bytes, StreamBytes: lim.Bytes, ManifestEntryBytes: int64(lim.Metadata.MaxBytes),
	}, untrusted.Uncompressed())
	defer rd.tr.Close()
	for {
		e, err := rd.tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, rd.outerErr(err)
		}
		if err := rd.member(e); err != nil {
			return nil, err
		}
	}
	if _, err := io.Copy(io.Discard, rd.src); err != nil { // the tar reader has read to the end; this only makes sure
		return nil, rd.outerErr(err)
	}
	return rd.finish()
}

// member reads one member of the outer tar.
func (rd *reader) member(e untrusted.Entry) error {
	if e.Dir || e.Link {
		return refuse(ErrTarball, fmt.Sprintf("The member %q of the tarball is not a file.", short(e.Name)))
	}
	var max int64
	switch e.Name {
	case MemberVersion:
		max = maxVersionBytes
	case MemberChecksum:
		max = maxChecksumBytes
	case MemberMetadata:
		max = int64(rd.lim.Metadata.MaxBytes)
	case MemberContents:
		rd.seen[e.Name] = true
		return rd.readContents()
	default:
		return refuse(ErrTarball, fmt.Sprintf("The tarball holds %q, which is none of VERSION, CHECKSUM, metadata.config and "+
			"contents.tar.gz.", short(e.Name)))
	}
	if e.Size > max {
		return bound(fmt.Sprintf("The tarball's %s is %d bytes, at most %d.", e.Name, e.Size, max), errs.BoundHexTarballMemberBytes,
			max, e.Size, nil)
	}
	data, err := rd.tr.ReadEntry(max)
	if err != nil {
		return rd.outerErr(err)
	}
	rd.seen[e.Name] = true
	switch e.Name {
	case MemberVersion:
		rd.version = data
	case MemberChecksum:
		rd.checksum = data
	case MemberMetadata:
		rd.tb.MetadataConfig = data
	}
	return nil
}

// finish checks what needs every member: all four there, VERSION, the inner checksum, the metadata.
func (rd *reader) finish() (*Tarball, error) {
	for _, m := range [...]string{MemberVersion, MemberChecksum, MemberMetadata, MemberContents} {
		if !rd.seen[m] {
			return nil, refuse(ErrTarball, fmt.Sprintf("The tarball has no %s.", m))
		}
	}
	if string(rd.version) != FormatVersion {
		return nil, refuse(ErrTarball, fmt.Sprintf("The tarball's VERSION is %q; Hex reads only %q.", short(string(rd.version)), FormatVersion))
	}
	if rd.held != nil {
		rd.inner.Write(rd.version)
		rd.inner.Write(rd.tb.MetadataConfig)
		rd.inner.Write(rd.held.Bytes())
	}
	copy(rd.tb.InnerChecksum[:], rd.inner.Sum(nil))
	// hex_core decodes CHECKSUM with binary:decode_hex/1, which takes either case, and needs 32 bytes of it.
	want, err := hex.DecodeString(string(rd.checksum))
	if err != nil || len(want) != sha256.Size {
		return nil, refuse(ErrChecksum, "The tarball's CHECKSUM is not 64 hexadecimal digits.")
	}
	if !bytes.Equal(want, rd.tb.InnerChecksum[:]) {
		return nil, refuse(ErrChecksum, fmt.Sprintf("The tarball's CHECKSUM is %s; its members' checksum is %s.",
			short(string(rd.checksum)), FormatChecksum(rd.tb.InnerChecksum)))
	}
	md, err := readMetadata(rd.tb.MetadataConfig, rd.lim, rd.loose)
	if err != nil {
		return nil, err
	}
	rd.tb.Metadata = md
	rd.tb.Size = rd.src.n
	copy(rd.tb.OuterChecksum[:], rd.src.sum.Sum(nil))
	return &rd.tb, nil
}

// outerErr is the error of the outer tar: the source's bound, the end of the request or a failure of the source as they are, the time of
// the read and a bound of the tar reader marked, any other refusal with ErrTarball as its cause.
func (rd *reader) outerErr(err error) error {
	if rd.src.err != nil {
		return rd.src.err
	}
	if untrusted.IsTimeUp(err) {
		return timeUp("The tarball", err)
	}
	if e, ok := errs.As(err); ok {
		switch e.Kind {
		case errs.TooLarge:
			return bound("The tarball's members declare more bytes than the tarball may hold.", errs.BoundHexTarballDeclaredBytes,
				rd.lim.Bytes, rd.tr.Declared(), err)
		case errs.Unprocessable:
			return refuse(fmt.Errorf("%w: %w", ErrTarball, err), "The tarball is no Hex package tarball: "+e.Detail)
		}
	}
	return err
}

// source is a file as it comes: counted, held to the bound and hashed for the outer checksum; over is the refusal past the bound.
type source struct {
	r    io.Reader
	n    int64
	max  int64
	sum  hash.Hash
	over func(limit, n int64) error
	err  error
}

func (s *source) Read(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	if int64(len(p)) > s.max-s.n+1 {
		p = p[:s.max-s.n+1] // one byte past the bound is how it is noticed
	}
	n, err := s.r.Read(p)
	s.n += int64(n)
	if s.n > s.max {
		s.err = s.over(s.max, s.n)
		return 0, s.err
	}
	s.sum.Write(p[:n])
	return n, err
}

// refuse is a refusal of the tarball: 422 with cause as its cause.
func refuse(cause error, detail string) error {
	return untrusted.Refused(detail, errs.WithCause(cause))
}

// bound is a bound crossed: 413, marked with the bound (formats.md, DL-WHY-4's rule).
func bound(detail string, key errs.BoundKey, limit, count int64, cause error) error {
	opts := []errs.Option{errs.WithBound(key, limit, count)}
	if cause != nil {
		opts = append(opts, errs.WithCause(cause))
	}
	return errs.E(errs.TooLarge, errs.CodeTooLarge, detail, opts...)
}

// timeUp is the refusal of what, whose reading took longer than Limits.Deadline: 413 with untrusted's words and its mark.
func timeUp(what string, err error) error {
	e, _ := errs.As(err)
	b, _ := errs.BoundOf(err)
	return bound(what+" is not read to its end: "+e.Detail+".", b.Key, b.Limit, b.Value, err)
}

// short cuts a text of the tarball to a length an error can repeat.
func short(s string) string {
	const n = 64
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
