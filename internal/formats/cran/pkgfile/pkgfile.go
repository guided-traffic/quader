// Package pkgfile reads an R package file in a stream, never extracted (formats/cran.md R-CRAN-004, Q-CRAN-5): a source package
// (.tar.gz), a Windows binary (.zip), a macOS binary (.tgz) or an R 4.6 binary (.tar.gz, .tar.xz, .tar.bz2, .tar.zst, .tar.zstd), as
// R 4.6.2's R CMD build and R CMD INSTALL --build lay them out (src/library/tools/R/build.R, install.R):
//
//	<pkg>/                 the one top directory, the package's name
//	<pkg>/DESCRIPTION      read by R's DCF rules (internal/formats/cran/dcf), its Encoding converted to UTF-8
//	<pkg>/SHA256           "<sha256> <size> <path>" for every file but SHA256, SHA256.sig and MD5 (tools/R/sha256.R)
//	<pkg>/SHA256.sig       a detached OpenPGP signature of SHA256, kept as bytes for the signature check (R-CRAN-027)
//	<pkg>/MD5              "<md5> *<path>" for every file but MD5 (tools/R/md5.R)
//	<pkg>/...              every other member, digested as it streams and kept nowhere
//
// The archive is read by the untrusted readers (R-ARCH-028) with the bounds of a pass that keeps nothing ([MaxMembers], [MaxInflated]);
// what it holds in memory is the DESCRIPTION, the two sums files and the signature, each within its own bound. Every refusal is an
// [*Error] that names the member and the rule.
//
// It is a leaf: it imports errs, internal/formats/untrusted, internal/formats/cran/dcf, internal/formats/cran/version,
// golang.org/x/text's charmap and the standard library only.
package pkgfile

import (
	"context"
	"crypto/md5" //nolint:gosec // R's MD5 file names MD5s; Quader compares them and trusts nothing to them
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of a package file (R-CRAN-004, Q-CRAN-46). The members are digested as they stream and nothing of them is kept, so the
// pass has bounds of its own (R-ARCH-028): R packages of header libraries hold more files than the defaults' 10,000.
const (
	// MaxMembers bounds the entries of the archive, directories included.
	MaxMembers = 100_000
	// MaxInflated bounds the bytes the archive inflates to.
	MaxInflated = 2 << 30
	// MaxSumsBytes bounds SHA256 and MD5 each: a line of each of MaxMembers files.
	MaxSumsBytes = 16 << 20
	// MaxSignatureBytes bounds SHA256.sig: an armoured detached signature is a few hundred bytes.
	MaxSignatureBytes = 64 << 10
)

// bounds are the bounds a read applies; a test lowers them to cross one with a few members.
var bounds = struct {
	members  int
	inflated int64
}{MaxMembers, MaxInflated}

// The members of the top directory the reader keeps.
const (
	descriptionFile = "DESCRIPTION"
	sha256File      = "SHA256"
	signatureFile   = "SHA256.sig"
	md5File         = "MD5"
)

// reserved is the member the package is read from; it has one spelling in the archive (Q-ARCH-1586). The top directory is known only from
// the first member, and place refuses a second one.
var reserved = untrusted.Reserve("*/" + descriptionFile)

// Archive is the archive a package file is, named by its extension.
type Archive int

// The archives R reads (R-CRAN-004).
const (
	// TarGz is .tar.gz: a source package, or an R 4.6 binary.
	TarGz Archive = iota + 1
	// Tgz is .tgz: a macOS binary.
	Tgz
	// Zip is .zip: a Windows binary.
	Zip
	// TarXz, TarBz2 and TarZstd are R 4.6's binaries (.tar.zst and .tar.zstd alike).
	TarXz
	TarBz2
	TarZstd
)

// ArchiveOf returns the archive a file name's extension names; ok is false for any other name.
func ArchiveOf(file string) (a Archive, ok bool) {
	for _, s := range [...]struct {
		ext string
		a   Archive
	}{{".tar.gz", TarGz}, {".tgz", Tgz}, {".zip", Zip}, {".tar.xz", TarXz}, {".tar.bz2", TarBz2}, {".tar.zst", TarZstd}, {".tar.zstd", TarZstd}} {
		if strings.HasSuffix(file, s.ext) && len(file) > len(s.ext) {
			return s.a, true
		}
	}
	return 0, false
}

// Sniff names the archive of a package file by its first bytes, for a reader that holds no file name (the signature check, R-CRAN-027):
// a zip, gzip (TarGz, which reads a .tgz alike), xz, bzip2 or Zstandard; ok is false for any other start.
func Sniff(head []byte) (a Archive, ok bool) {
	for _, m := range [...]struct {
		magic string
		a     Archive
	}{{"PK\x03\x04", Zip}, {"\x1f\x8b", TarGz}, {"\xfd7zXZ\x00", TarXz}, {"BZh", TarBz2}, {"\x28\xb5\x2f\xfd", TarZstd}} {
		if strings.HasPrefix(string(head), m.magic) {
			return m.a, true
		}
	}
	return 0, false
}

// String is the archive's extension.
func (a Archive) String() string {
	switch a {
	case TarGz:
		return ".tar.gz"
	case Tgz:
		return ".tgz"
	case Zip:
		return ".zip"
	case TarXz:
		return ".tar.xz"
	case TarBz2:
		return ".tar.bz2"
	case TarZstd:
		return ".tar.zst"
	}
	return "an unknown archive"
}

// BinaryOnly reports whether the archive holds only binaries in R's tree: every one but .tar.gz, which R reads for sources as well.
func (a Archive) BinaryOnly() bool { return a != TarGz }

// Package is what a read learned of a package file.
type Package struct {
	Archive Archive
	// Name is the top directory, the DESCRIPTION's Package.
	Name string
	// Version is the DESCRIPTION's Version.
	Version version.Version
	// Description is the DESCRIPTION's fields as R reads them (R-CRAN-004's keep-white fields kept white), every value in UTF-8.
	Description dcf.Record
	// Encoding is the DESCRIPTION's Encoding as written, "" without one.
	Encoding string
	// Built is the DESCRIPTION's Built, nil without one: a binary carries it, a source package does not.
	Built *Built
	// SHA256 is the SHA256 file as read, every line held to the members; nil without one.
	SHA256 []byte
	// Signature is SHA256.sig as read, a detached OpenPGP signature of SHA256 not verified here (R-CRAN-027); nil without one.
	Signature []byte
	// Uncovered are the hidden files of a package with a SHA256, below the top directory and sorted: R's list of files leaves them out, so
	// SHA256 names none and its signature says nothing of them (R-CRAN-027).
	Uncovered []string
	// MD5 reports an MD5 file, every line held to the members.
	MD5 bool
	// Src reports a directory src/ below the top directory, a member of it or the directory's own entry: the package has code to compile,
	// which R CMD build writes as NeedsCompilation: yes (R-CRAN-005).
	Src bool
	// Files is the number of regular files.
	Files int
}

// Read reads the package file of size bytes in ra as the archive a names: [ReadZip] for a zip, [ReadTar] for every other.
func Read(ctx context.Context, ra io.ReaderAt, size int64, a Archive, l untrusted.Limits) (*Package, error) {
	if a == Zip {
		return ReadZip(ctx, ra, size, l)
	}
	return ReadTar(ctx, io.NewSectionReader(ra, 0, size), a, l)
}

// ReadTar reads a tar package file in r to its end, compressed as a names, within l, the pass's bounds and the deadline of l. A refusal
// is an [*Error]; the end of ctx and a failure of r pass through. An extension header refuses the file: R's packages hold none
// (Q-ARCH-48930).
func ReadTar(ctx context.Context, r io.Reader, a Archive, l untrusted.Limits) (*Package, error) {
	ctx, cancel := l.Context(ctx)
	defer cancel()
	opts := []untrusted.TarOption{untrusted.PassBounds(bounds.members, bounds.inflated), untrusted.ReservedNames(reserved), untrusted.NoExtensionHeaders()}
	switch a {
	case TarGz, Tgz:
	case TarXz:
		opts = append(opts, untrusted.XzCompressed())
	case TarBz2:
		opts = append(opts, untrusted.Bzip2Compressed())
	case TarZstd:
		opts = append(opts, untrusted.ZstdCompressed(0))
	default:
		return nil, &Error{Rule: RuleArchive, Reason: a.String() + " is not a tar archive"}
	}
	c := newCollector(a)
	tr := untrusted.NewTarGz(ctx, r, l, opts...)
	defer tr.Close()
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, refusal(ctx, "", err)
		}
		if err := c.tarEntry(tr, e); err != nil {
			return nil, refusal(ctx, e.Name, err)
		}
	}
	return c.finish()
}

// ReadZip reads a zip package file of size bytes in ra within l, the pass's bounds and the deadline of l. A refusal is an [*Error]; the
// end of ctx and a failure of ra pass through.
func ReadZip(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) (*Package, error) {
	l = untrusted.DefaultLimits().Tighten(l)
	ctx, cancel := l.Context(ctx)
	defer cancel()
	l.Entries, l.StreamBytes = bounds.members, bounds.inflated
	z, err := untrusted.NewZipDeclared(ctx, ra, size, l)
	if err != nil {
		return nil, refusal(ctx, "", err)
	}
	defer z.Close()
	if err := z.CheckNames(reserved); err != nil {
		return nil, refusal(ctx, "", err)
	}
	c := newCollector(Zip)
	for _, e := range z.Entries() {
		if err := untrusted.Ended(ctx); err != nil {
			return nil, refusal(ctx, "", err)
		}
		if err := c.zipEntry(z, e); err != nil {
			return nil, refusal(ctx, e.Name, err)
		}
	}
	return c.finish()
}

// memberSum is what the pass keeps of a regular file.
type memberSum struct {
	size   int64
	sha256 [sha256.Size]byte
	md5    [md5.Size]byte
}

// collector holds what the pass learned of the members, in one archive's order.
type collector struct {
	archive Archive
	top     string
	src     bool
	files   map[string]memberSum // by the path below the top directory
	kept    map[string][]byte    // DESCRIPTION, SHA256, SHA256.sig and MD5 as read
}

func newCollector(a Archive) *collector {
	return &collector{archive: a, files: map[string]memberSum{}, kept: map[string][]byte{}}
}

// keptBound is the bound of a member the reader holds in memory, 0 for one it only digests.
func keptBound(rel string) int64 {
	switch rel {
	case descriptionFile:
		return dcf.MaxDescriptionBytes
	case sha256File, md5File:
		return MaxSumsBytes
	case signatureFile:
		return MaxSignatureBytes
	}
	return 0
}

func (c *collector) tarEntry(tr *untrusted.TarReader, e untrusted.Entry) error {
	rel, err := c.place(e.Name, e.Dir)
	if err != nil || e.Dir {
		return err
	}
	if max := keptBound(rel); max > 0 {
		data, err := tr.ReadEntry(max)
		if err != nil {
			return err
		}
		c.keep(rel, data)
		return nil
	}
	d := newDigest()
	if _, err := tr.Stream(d); err != nil {
		return err
	}
	c.files[rel] = d.sum()
	return nil
}

func (c *collector) zipEntry(z *untrusted.ZipReader, e untrusted.ZipEntry) error {
	rel, err := c.place(e.Name, e.Dir)
	if err != nil || e.Dir {
		return err
	}
	if max := keptBound(rel); max > 0 {
		data, err := z.ReadEntry(e, max)
		if err != nil {
			return err
		}
		c.keep(rel, data)
		return nil
	}
	d := newDigest()
	if _, err := z.StreamEntry(e, 0, d); err != nil {
		return err
	}
	c.files[rel] = d.sum()
	return nil
}

// keep holds a member the reader keeps, digested as every other.
func (c *collector) keep(rel string, data []byte) {
	d := newDigest()
	_, _ = d.Write(data)
	c.files[rel] = d.sum()
	c.kept[rel] = data
}

// place checks a member's name and returns its path below the top directory, "" for the top directory itself: a clean relative path
// without a backslash, below the one top directory every member shares (R-CRAN-004).
func (c *collector) place(name string, dir bool) (string, error) {
	n := strings.TrimSuffix(name, "/")
	switch {
	case n == "" || path.Clean(n) != n || strings.HasPrefix(n, "/") || n == ".." || strings.HasPrefix(n, "../"):
		return "", &Error{Rule: RuleLayout, Reason: "the member's name is not a clean relative path"}
	case strings.ContainsRune(n, '\\'):
		return "", &Error{Rule: RuleLayout, Reason: "the member's name holds a backslash"}
	}
	top, rel, _ := strings.Cut(n, "/")
	if c.top == "" {
		c.top = top
	}
	switch {
	case top != c.top:
		return "", &Error{Rule: RuleLayout, Reason: fmt.Sprintf("the member lies outside the top directory %s/, the one every member shares", cut(c.top))}
	case rel == "" && !dir:
		return "", &Error{Rule: RuleLayout, Reason: "the top directory is a file"}
	}
	c.src = c.src || rel == "src" && dir || strings.HasPrefix(rel, "src/")
	return rel, nil
}

// finish holds what the pass collected to R-CRAN-004: the sums, then the DESCRIPTION.
func (c *collector) finish() (*Package, error) {
	if c.top == "" {
		return nil, &Error{Rule: RuleLayout, Reason: "the archive holds no member"}
	}
	desc, ok := c.kept[descriptionFile]
	if !ok {
		return nil, &Error{Rule: RuleLayout, Member: c.member(descriptionFile), Reason: "the archive holds no DESCRIPTION in its top directory"}
	}
	p := &Package{Archive: c.archive, SHA256: c.kept[sha256File], Signature: c.kept[signatureFile]}
	if p.Signature != nil && p.SHA256 == nil {
		return nil, &Error{Rule: RuleSums, Member: c.member(signatureFile), Reason: "the archive holds a signature but no SHA256 it signs"}
	}
	if p.SHA256 != nil {
		if err := c.holdSHA256(p.SHA256); err != nil {
			return nil, err
		}
		p.Uncovered = c.hiddenFiles()
	}
	if data, ok := c.kept[md5File]; ok {
		if err := c.holdMD5(data); err != nil {
			return nil, err
		}
		p.MD5 = true
	}
	p.Files, p.Src = len(c.files), c.src
	if err := c.description(p, desc); err != nil {
		return nil, err
	}
	return p, nil
}

// description reads the DESCRIPTION into p: R's DCF, the encoding, Package, Version and Built.
func (c *collector) description(p *Package, data []byte) error {
	member := c.member(descriptionFile)
	rec, err := dcf.Parse(data, dcf.Options{KeepWhite: dcf.DescriptionKeepWhite()})
	if err != nil {
		var de *dcf.Error
		if errors.As(err, &de) {
			return &Error{Rule: RuleDescription, Member: member, Reason: strings.TrimPrefix(de.Error(), "dcf: "), Err: err}
		}
		return err
	}
	if p.Description, p.Encoding, err = decode(rec); err != nil {
		return withMember(err, member)
	}
	name, ok := rec.Get("Package")
	switch {
	case !ok:
		return &Error{Rule: RuleDescription, Member: member, Reason: "the field Package is missing"}
	case !version.ValidName(name):
		return &Error{Rule: RuleDescription, Member: member, Reason: fmt.Sprintf("the field Package (%q) is not an R package name", cut(name))}
	case name != c.top:
		return &Error{Rule: RuleLayout, Member: member, Reason: fmt.Sprintf("the field Package (%s) is not the top directory (%s/)", name, cut(c.top))}
	}
	p.Name = name
	v, ok := rec.Get("Version")
	if !ok {
		return &Error{Rule: RuleDescription, Member: member, Reason: "the field Version is missing"}
	}
	if p.Version, err = version.Parse(v); err != nil {
		return &Error{Rule: RuleDescription, Member: member, Reason: "the field Version is not an R version: " + err.Error(), Err: err}
	}
	if b, ok := rec.Get("Built"); ok {
		built, err := ParseBuilt(b)
		if err != nil {
			return withMember(err, member)
		}
		p.Built = &built
	} else if c.archive.BinaryOnly() {
		return &Error{Rule: RuleBuilt, Member: member, Reason: fmt.Sprintf("a %s file is a binary package, and its DESCRIPTION has no field Built", c.archive)}
	}
	return nil
}

// member is the archive's name of a path below the top directory.
func (c *collector) member(rel string) string { return c.top + "/" + rel }

// digest computes a member's size, SHA-256 and MD5 as it streams.
type digest struct {
	n    int64
	shaW hash.Hash
	mdW  hash.Hash
}

func newDigest() *digest {
	return &digest{shaW: sha256.New(), mdW: md5.New()} //nolint:gosec // R's MD5 file
}

func (d *digest) Write(p []byte) (int, error) {
	d.n += int64(len(p))
	_, _ = d.shaW.Write(p)
	_, _ = d.mdW.Write(p)
	return len(p), nil
}

func (d *digest) sum() memberSum {
	m := memberSum{size: d.n}
	copy(m.sha256[:], d.shaW.Sum(nil))
	copy(m.md5[:], d.mdW.Sum(nil))
	return m
}

// Rule is the rule of R-CRAN-004 a package file broke.
type Rule int

// The rules.
const (
	// RuleArchive: the archive does not read (a damaged stream, a link, a name used twice, data after its end).
	RuleArchive Rule = iota + 1
	// RuleBound: a bound of R-ARCH-028 or of the pass crossed; a caller answers 413 for it and 422 for every other rule.
	RuleBound
	// RuleLayout: a member outside the one top directory, a name that is not a clean path, no DESCRIPTION, a Package that is not the
	// top directory.
	RuleLayout
	// RuleDescription: the DESCRIPTION does not read by R's DCF rules, or its Package or Version does not.
	RuleDescription
	// RuleEncoding: the DESCRIPTION's Encoding is one Quader does not convert, or a value is not text in it.
	RuleEncoding
	// RuleBuilt: Built is not of R's form, or a binary has none.
	RuleBuilt
	// RuleSums: SHA256 or MD5 does not read, or names a member that is missing, of another size or with another sum: the file is
	// damaged.
	RuleSums
)

// Error is a package file refused. Member is the member it concerns as the archive spells it, "" for the archive as a whole; Err the
// refusal of the reader underneath, nil when the rule is this package's own.
type Error struct {
	Rule   Rule
	Member string
	Reason string
	Err    error
}

func (e *Error) Error() string {
	if e.Member != "" {
		return fmt.Sprintf("pkgfile: member %q: %s", cut(e.Member), e.Reason)
	}
	return "pkgfile: " + e.Reason
}

func (e *Error) Unwrap() error { return e.Err }

// refusal names the member of a refusal of this package or of the untrusted readers; the end of ctx and a failure of the source pass
// through.
func refusal(ctx context.Context, member string, err error) error {
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	var pe *Error
	if errors.As(err, &pe) {
		return withMember(pe, member)
	}
	if !untrusted.IsTooLarge(err) && !untrusted.IsRefused(err) {
		return err
	}
	rule, reason := RuleArchive, "the archive does not read"
	if untrusted.IsTooLarge(err) {
		rule = RuleBound
	}
	var e *errs.Error
	if errors.As(err, &e) && e.Detail != "" {
		reason = strings.TrimSuffix(e.Detail, ".")
	}
	return &Error{Rule: rule, Member: member, Reason: reason, Err: err}
}

func withMember(err error, member string) error {
	var pe *Error
	if errors.As(err, &pe) && pe.Member == "" {
		pe.Member = member
	}
	return err
}

// cut keeps an uploader's name from filling a sentence.
func cut(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}
