package apkfile

import (
	"archive/tar"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Package is what the reading of a v2 package yields (R-APK-003).
type Package struct {
	Info
	// DataHash is .PKGINFO's datahash, checked against the data member.
	DataHash   []byte
	Packager   string
	Triggers   []string
	Signatures []Signature
	// Scripts are the scripts of the control member apk runs as root, as a page shows them (R-APK-11560); ScriptsRead is false where they do
	// not fit together, and nothing is known of them then. Quader runs none.
	Scripts     []scripttext.Script
	ScriptsRead bool
	// Control holds the digests of the compressed control member, the bytes a signature covers.
	Control Digests
}

// ratioSlack is what a decompressor may have produced ahead of the compressed bytes it consumed.
const ratioSlack = 128 << 10

// Read reads a v2 package from r in one pass, within lim (the format's: entries, uncompressed bytes and ratio of the control member,
// .PKGINFO at most ManifestEntryBytes). Every refusal is 422 apk_package_invalid; a crossed bound is 413. A failure of r itself is
// returned as it is.
func Read(r io.Reader, lim untrusted.Limits) (*Package, error) {
	lim = untrusted.DefaultLimits().Tighten(lim)
	m := NewMembers(r)
	pkg := &Package{}
	var info *pkgInfo
	for info == nil {
		tr, h, b, err := nextMember(m, lim)
		switch {
		case errors.Is(err, io.EOF):
			return nil, Invalid("there is no control member")
		case err != nil:
			return nil, err
		}
		if strings.HasPrefix(h.Name, signaturePrefix) {
			if len(pkg.Signatures) == MaxSignatures {
				return nil, Invalid(fmt.Sprintf("the package has more than %d signatures", MaxSignatures))
			}
			sig, err := readSignature(tr, h, b)
			if err != nil {
				return nil, err
			}
			pkg.Signatures = append(pkg.Signatures, sig)
			continue
		}
		info, err = readControl(tr, h, b, lim)
		if err != nil {
			return nil, err
		}
		pkg.Control = m.Digests()
	}
	pkg.Info, pkg.DataHash, pkg.Packager, pkg.Triggers = info.Info, info.dataHash, info.packager, info.triggers
	pkg.Hash = pkg.Control.SHA1
	pkg.Scripts, pkg.ScriptsRead = info.scripts.Scripts(info.triggers)
	sum, err := dataDigest(m)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(sum, pkg.DataHash) {
		return nil, errs.E(errs.Unprocessable, errs.CodeAPKPackageInvalid, "The file is not a valid apk package: "+ErrDataHash.Error()+".",
			errs.WithCause(ErrDataHash))
	}
	pkg.FileSize = m.Consumed()
	return pkg, nil
}

// ErrDataHash is the cause of the refusal of a package whose data member is not the one .PKGINFO's datahash names: the signature check
// reads it as digest_mismatch (formats/alpine.md R-APK-024).
var ErrDataHash = errors.New("the data member's SHA-256 is not .PKGINFO's datahash")

// ReadSignatures reads the signature members a v2 package or index starts with and stops at the first member that is none, of which it
// reads only the first tar header: what a detector names without reading the package (formats/alpine.md R-APK-024). A file of
// signatures alone ends the list. Every refusal is 422 apk_package_invalid; a failure of r is returned as it is.
func ReadSignatures(r io.Reader) ([]Signature, error) {
	lim := untrusted.DefaultLimits()
	m := NewMembers(r)
	var out []Signature
	for {
		tr, h, b, err := nextMember(m, lim)
		switch {
		case errors.Is(err, io.EOF):
			return out, nil
		case err != nil:
			return nil, err
		}
		if !strings.HasPrefix(h.Name, signaturePrefix) {
			return out, nil
		}
		if len(out) == MaxSignatures {
			return nil, Invalid(fmt.Sprintf("the file has more than %d signatures", MaxSignatures))
		}
		sig, err := readSignature(tr, h, b)
		if err != nil {
			return nil, err
		}
		out = append(out, sig)
	}
}

// ParseSignatureMember reads one signature member as ReadSignatures found it in a file, its bytes from Offset to Offset+Size: the
// signature object the scheme apk-rsa reads (formats/alpine.md R-APK-024). Anything but exactly one signature member is refused.
func ParseSignatureMember(b []byte) (Signature, error) {
	m := NewMembers(bytes.NewReader(b))
	tr, h, bd, err := nextMember(m, untrusted.DefaultLimits())
	switch {
	case errors.Is(err, io.EOF):
		return Signature{}, Invalid("the signature member is empty")
	case err != nil:
		return Signature{}, err
	case !strings.HasPrefix(h.Name, signaturePrefix):
		return Signature{}, Invalid("the member is not a signature")
	}
	sig, err := readSignature(tr, h, bd)
	if err != nil {
		return Signature{}, err
	}
	if end, err := m.AtEnd(); err != nil || !end {
		return Signature{}, Invalid("bytes follow the signature member")
	}
	return sig, nil
}

// nextMember begins the next member of m and reads its first tar header, its content cut at lim's uncompressed bytes and ratio; io.EOF when
// m has ended.
func nextMember(m *Members, lim untrusted.Limits) (*untrusted.GuardedTar, *tar.Header, *bounded, error) {
	body, err := m.Next()
	switch {
	case errors.Is(err, io.EOF):
		return nil, nil, nil, io.EOF
	case errors.Is(err, ErrNotGzip):
		return nil, nil, nil, Invalid("a member is not gzip")
	case err != nil:
		return nil, nil, nil, err
	}
	b := &bounded{r: body, m: m, max: lim.UncompressedBytes, ratio: int64(lim.Ratio)}
	tr := untrusted.NewGuardedTar(b)
	h, err := tr.Next()
	if err != nil {
		return nil, nil, nil, tarError(err, "a member holds no tar entry")
	}
	return tr, h, b, nil
}

// readSignature reads the one entry of a signature member and the rest of the member, which must hold no other entry, and places the
// member in the file (Offset, Size); the member's digests are dropped.
func readSignature(tr *untrusted.GuardedTar, h *tar.Header, b *bounded) (Signature, error) {
	typ, key, ok := ParseSignatureName(h.Name)
	if !ok {
		return Signature{}, Invalid(fmt.Sprintf("%q is not a signature of a known type", shorten(h.Name)))
	}
	if tr.Type() != tar.TypeReg {
		return Signature{}, Invalid("a signature is not a regular file")
	}
	if h.Size > MaxSignatureBytes {
		return Signature{}, untrusted.TooLarge(fmt.Sprintf("a signature is larger than %d bytes", MaxSignatureBytes),
			errs.WithBound(errs.BoundArchiveEntryBytes, MaxSignatureBytes, h.Size, errs.AtEntry(shorten(h.Name))))
	}
	// The member is one entry: what follows it may be the end-of-archive blocks and nothing more.
	b.max = b.n + MaxSignatureBytes + 4<<10
	val, err := io.ReadAll(tr)
	if err != nil {
		return Signature{}, tarError(err, "a signature member cannot be read")
	}
	if _, err := tr.Next(); !errors.Is(err, io.EOF) {
		if err != nil {
			return Signature{}, tarError(err, "a signature member cannot be read")
		}
		return Signature{}, Invalid("a signature member holds more than one entry")
	}
	if err := Padding(b, Invalid); err != nil {
		return Signature{}, err
	}
	b.m.Digests()
	return Signature{Type: typ, KeyName: key, Value: val, Offset: b.m.start, Size: b.m.n - b.m.start}, nil
}

// readControl reads the control member whose first entry is h: .PKGINFO once, and the scripts apk runs, within lim. An entry of another
// type than 0 to 7 refuses it, the old type of a file among them: those are the types of a package's entries (Q-ARCH-48930).
func readControl(tr *untrusted.GuardedTar, h *tar.Header, b *bounded, lim untrusted.Limits) (*pkgInfo, error) {
	var info *pkgInfo
	var scripts ScriptSet
	for entries := 1; ; entries++ {
		if entries > lim.Entries {
			return nil, untrusted.TooLarge(fmt.Sprintf("the control member holds more than %d entries", lim.Entries),
				errs.WithBound(errs.BoundArchiveEntries, int64(lim.Entries), int64(entries)))
		}
		if typ := tr.Type(); typ < tar.TypeReg || typ > tar.TypeCont {
			return nil, Invalid(fmt.Sprintf("entry %q has an unsupported type (%q)", shorten(h.Name), string(typ)))
		}
		name := strings.TrimPrefix(path.Clean(h.Name), "./")
		switch {
		case strings.HasPrefix(name, signaturePrefix):
			return nil, Invalid("a signature follows the control member's start")
		case name == ".PKGINFO":
			if info != nil {
				return nil, Invalid("the control member holds .PKGINFO twice")
			}
			var err error
			if info, err = readPkgInfo(tr, h, lim); err != nil {
				return nil, err
			}
		case strings.HasPrefix(name, "."):
			if err := scripts.Add(name[1:], h.Typeflag == tar.TypeReg || h.Typeflag == tar.TypeCont, h.Size, tr); err != nil {
				return nil, tarError(err, "the control member cannot be read")
			}
		}
		var err error
		h, err = tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, tarError(err, "the control member cannot be read")
		}
	}
	if info == nil {
		return nil, Invalid("the control member holds no .PKGINFO")
	}
	info.scripts = scripts
	return info, Padding(b, Invalid)
}

func readPkgInfo(tr *untrusted.GuardedTar, h *tar.Header, lim untrusted.Limits) (*pkgInfo, error) {
	if h.Typeflag != tar.TypeReg {
		return nil, Invalid(".PKGINFO is not a regular file")
	}
	if h.Size > lim.ManifestEntryBytes {
		return nil, untrusted.TooLarge(fmt.Sprintf(".PKGINFO is larger than %d bytes", lim.ManifestEntryBytes),
			errs.WithBound(errs.BoundArchiveEntryBytes, lim.ManifestEntryBytes, h.Size, errs.AtEntry(".PKGINFO")))
	}
	text, err := io.ReadAll(tr)
	if err != nil {
		return nil, tarError(err, ".PKGINFO cannot be read")
	}
	info, err := parsePkgInfo(text)
	if err != nil {
		return nil, Invalid(err.Error())
	}
	return info, nil
}

// dataDigest hashes the rest of the file, the data part. It must be gzip, and a signature or control member in its place is refused by the
// name in its first header block, for a clearer sentence than the datahash's. The names after it are not read (formats/alpine.md
// Q-APK-4663): no fact of the package comes from there.
func dataDigest(m *Members) ([]byte, error) {
	end, err := m.AtEnd()
	if err != nil {
		return nil, err
	}
	if end {
		return nil, Invalid("there is no data member")
	}
	m.Begin(false)
	zr, err := gzip.NewReader(m)
	if err != nil {
		if errors.Is(err, gzip.ErrHeader) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return nil, Invalid("the data member is not gzip")
		}
		return nil, err
	}
	zr.Multistream(false)
	var first [512]byte
	n, err := io.ReadFull(zr, first[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		if Broken(err) {
			return nil, Invalid("the data member is not valid gzip")
		}
		return nil, err
	}
	// The first header's name, or the name of the extended header ahead of it (./PaxHeaders/<name>), as abuild writes them.
	name := path.Base(string(bytes.TrimRight(first[:min(n, 100)], "\x00")))
	if strings.HasPrefix(name, signaturePrefix) || name == ".PKGINFO" {
		return nil, Invalid("a signature or a control part follows the control member")
	}
	if _, err := io.Copy(io.Discard, m); err != nil {
		return nil, err
	}
	return m.Digests().SHA256, nil
}

// Padding reads what stands after the tar of a package's or an index's member to the member's end, where the gzip reader checks its
// trailer: nothing but zeros (formats/alpine.md Q-APK-4662). invalid makes the refusal, Invalid or InvalidIndex.
func Padding(member io.Reader, invalid func(detail string) *errs.Error) error {
	zeros, err := untrusted.OnlyZeros(member)
	switch {
	case err != nil:
		return Unreadable(err, "a member is not valid gzip", invalid)
	case !zeros:
		return invalid("a member holds data after the end of its tar")
	}
	return nil
}

// bounded is the decompressed content of one member, cut at max bytes and at ratio times the compressed bytes consumed.
type bounded struct {
	r     io.Reader
	m     *Members
	n     int64
	max   int64
	ratio int64
}

func (b *bounded) Read(p []byte) (int, error) {
	if b.n >= b.max {
		return 0, untrusted.TooLarge(fmt.Sprintf("a member decompresses to more than %d bytes", b.max),
			errs.WithBound(errs.BoundArchiveEntryBytes, b.max, b.max+1))
	}
	if int64(len(p)) > b.max-b.n {
		p = p[:b.max-b.n]
	}
	n, err := b.r.Read(p)
	b.n += int64(n)
	if b.n > b.ratio*b.m.InMember()+ratioSlack {
		return n, untrusted.TooLarge(fmt.Sprintf("a member compresses by more than %d:1", b.ratio),
			untrusted.PastRatio(int(b.ratio), b.n, b.m.InMember()))
	}
	return n, err
}

// tarError is [Unreadable] of a package.
func tarError(err error, detail string) error { return Unreadable(err, detail, Invalid) }

// Unreadable keeps a crossed bound and the failure of the source, and turns a broken archive or gzip stream into invalid's refusal with the
// detail, as it does what the guard over the header blocks refused, with the guard's own sentence.
func Unreadable(err error, detail string, invalid func(detail string) *errs.Error) error {
	if untrusted.IsTooLarge(err) {
		return err
	}
	if e, ok := errs.As(err); ok && e.Code == untrusted.CodeRefused {
		return invalid(e.Detail)
	}
	if Broken(err) {
		return invalid(detail)
	}
	return err
}

// Broken reports whether err is a damaged archive or gzip stream, or an end of the input inside one, rather than a failure of the
// source.
func Broken(err error) bool {
	var ce flate.CorruptInputError
	return errors.Is(err, tar.ErrHeader) || errors.Is(err, tar.ErrFieldTooLong) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.EOF) || errors.Is(err, gzip.ErrChecksum) || errors.Is(err, gzip.ErrHeader) || errors.As(err, &ce)
}
