// Package rpmfile reads an RPM package file (formats/rpm.md R-RPM-003): the lead, the signature header and the header, within declared
// bounds, never the payload. It returns what the repository metadata and the format need of a package: its identity, its descriptive
// fields, its sizes, its dependencies, its files, its newest changelog entries, the scripts it runs, the header's byte range and the
// signature header's digests and signatures. Untrusted bytes: a size or count is checked against its bound before anything is allocated
// from it. It is a leaf: the format, its data port and the metadata renderer read a package one way.
package rpmfile

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The bounds of R-RPM-003.
const (
	// LeadBytes is the size of the lead.
	LeadBytes = 96
	// MaxSignatureBytes bounds the signature header: its intro, index and data store.
	MaxSignatureBytes = 64 << 10
	// MaxHeaderBytes bounds the header: its intro, index and data store.
	MaxHeaderBytes = 32 << 20
	// MaxFileListBytes bounds the paths of the file list, each directory joined with its base name (Q-RPM-206).
	MaxFileListBytes = 64 << 20
	// MaxIndexEntries bounds the index entries of a header.
	MaxIndexEntries = 1_000_000
	// MaxStringBytes bounds one string of a header but the text of a script, which the header's own bound holds.
	MaxStringBytes = 64 << 10
	// ChangelogEntries is how many of the newest changelog entries are read.
	ChangelogEntries = 10
)

// The tags read (rpmtag.h of rpm 6.1).
const (
	tagName            = 1000
	tagVersion         = 1001
	tagRelease         = 1002
	tagEpoch           = 1003
	tagSummary         = 1004
	tagDescription     = 1005
	tagBuildTime       = 1006
	tagBuildHost       = 1007
	tagSize            = 1009
	tagVendor          = 1011
	tagLicense         = 1014
	tagPackager        = 1015
	tagGroup           = 1016
	tagURL             = 1020
	tagArch            = 1022
	tagOldFileNames    = 1027
	tagFileModes       = 1030
	tagFileFlags       = 1037
	tagSourceRPM       = 1044
	tagArchiveSize     = 1046
	tagProvideName     = 1047
	tagRequireFlags    = 1048
	tagRequireName     = 1049
	tagRequireVersion  = 1050
	tagConflictFlags   = 1053
	tagConflictName    = 1054
	tagConflictVersion = 1055
	tagChangelogTime   = 1080
	tagChangelogName   = 1081
	tagChangelogText   = 1082
	tagObsoleteName    = 1090
	tagSourcePackage   = 1106
	tagProvideFlags    = 1112
	tagProvideVersion  = 1113
	tagObsoleteFlags   = 1114
	tagObsoleteVersion = 1115
	tagDirIndexes      = 1116
	tagBaseNames       = 1117
	tagDirNames        = 1118
	tagLongSize        = 5009
	tagRecommendName   = 5046
	tagRecommendVer    = 5047
	tagRecommendFlags  = 5048
	tagSuggestName     = 5049
	tagSuggestVersion  = 5050
	tagSuggestFlags    = 5051
	tagSupplementName  = 5052
	tagSupplementVer   = 5053
	tagSupplementFlags = 5054
	tagEnhanceName     = 5055
	tagEnhanceVersion  = 5056
	tagEnhanceFlags    = 5057
	tagPayloadSHA256   = 5092
	tagPayloadAlgo     = 5093
	tagModularityLabel = 5096
	tagPayloadSizeAlt  = 5113
	tagPayloadSHA512   = 5121
	tagPayloadSHA3256  = 5123

	// The signature header's tags.
	sigTagDSA             = 267
	sigTagRSA             = 268
	sigTagSHA1            = 269
	sigTagLongArchiveSize = 271
	sigTagSHA256          = 273
	sigTagOpenPGP         = 278
	sigTagSHA3256         = 279
	sigTagPGP             = 1002
	sigTagGPG             = 1005
	sigTagPayloadSize     = 1007
)

// The flags of a dependency (rpmds.h) and of a file (rpmfiles.h) the metadata read.
const (
	SenseLess       = 1 << 1
	SenseGreater    = 1 << 2
	SenseEqual      = 1 << 3
	SensePostTrans  = 1 << 5
	SensePreReq     = 1 << 6
	SensePreTrans   = 1 << 7
	SenseScriptPre  = 1 << 9
	SenseScriptPost = 1 << 10
	FileGhost       = 1 << 6
)

const leadMagic = "\xed\xab\xee\xdb"

// ErrMalformed is under every Error: a file that is not an RPM package Quader reads.
var ErrMalformed = errors.New("not a valid RPM package")

// Error names the part of the file and the rule it breaks. The format answers it with 422 rpm_malformed (R-RPM-009).
type Error struct {
	// Part is "lead", "signature header" or "header".
	Part string
	// Rule says what is wrong.
	Rule string
}

func (e *Error) Error() string { return "rpm package: " + e.Part + ": " + e.Rule }

// Is makes every Error ErrMalformed.
func (e *Error) Is(target error) bool { return target == ErrMalformed }

func malformed(part, rule string) *Error { return &Error{Part: part, Rule: rule} }

// Dependency is one entry of a dependency list as the header holds it.
type Dependency struct {
	Name string
	// Flags are rpm's sense flags: the comparison in the low four bits, the scriptlet and pre-requirement bits above.
	Flags uint32
	// Version is "[<epoch>:]<version>[-<release>]", empty for an entry without a version.
	Version string
}

// File is one file of the package.
type File struct {
	// Path is the directory and the base name as the header holds them.
	Path  string
	Mode  uint16
	Flags uint32
}

// Dir reports whether the file is a directory.
func (f File) Dir() bool { return f.Mode&0o170000 == 0o040000 }

// Ghost reports whether the file is a %ghost.
func (f File) Ghost() bool { return f.Flags&FileGhost != 0 }

// ChangelogEntry is one entry of the changelog.
type ChangelogEntry struct {
	Time   int64
	Author string
	Text   string
}

// Signatures are the digests and signatures of the signature header (R-RPM-030 reads them).
type Signatures struct {
	// SHA256Header, SHA3256Header and SHA1Header are the hex digests of the header.
	SHA256Header, SHA3256Header, SHA1Header string
	// RSA and DSA are OpenPGP signatures of the header; PGP and GPG of the header and the payload.
	RSA, DSA, PGP, GPG []byte
	// OpenPGP are rpm 6's OpenPGP signatures of the header, each a signature packet in base64 without armour lines.
	OpenPGP []string
}

// HeaderSignatures are the OpenPGP signature packets of the header (R-RPM-030): RSAHEADER, DSAHEADER and each of OPENPGP decoded, in
// that order, a packet that stands in two tags once. rpmsign 6.1 writes the one signature of a package of format 4 into RSAHEADER (or
// DSAHEADER) and every signature of a package of format 6 into OPENPGP. An OPENPGP value that is no base64 is left out: rpm cannot read
// it either. PGP and GPG, the signatures of the header and the payload rpm before 4.14 wrote, are not among them (formats/rpm.md Q-RPM-52).
func (s Signatures) HeaderSignatures() [][]byte {
	var out [][]byte
	add := func(b []byte) {
		if len(b) == 0 || slices.ContainsFunc(out, func(o []byte) bool { return bytes.Equal(o, b) }) {
			return
		}
		out = append(out, b)
	}
	add(s.RSA)
	add(s.DSA)
	for _, v := range s.OpenPGP {
		if b, err := base64.StdEncoding.DecodeString(v); err == nil {
			add(b)
		}
	}
	return out
}

// The digest algorithms of a payload digest.
const (
	DigestSHA256  = "sha256"
	DigestSHA512  = "sha512"
	DigestSHA3256 = "sha3-256"
)

// PayloadDigest is a digest of the payload as the file holds it (compressed) that the header names: rpm 4.14's PAYLOADDIGEST, rpm 6's
// PAYLOADSHA256, PAYLOADSHA512 and PAYLOADSHA3_256. A signature of the header covers the payload through them (R-RPM-030).
type PayloadDigest struct {
	// Algorithm is one of the Digest constants, "" for an algorithm Quader does not compute (PAYLOADDIGESTALGO other than SHA-256).
	Algorithm string
	// Hex is the digest in lower-case hex, as the header holds it.
	Hex string
}

// Package is what Quader reads of a package file.
type Package struct {
	Name, Version, Release string
	// Epoch is the header's EPOCH; HasEpoch tells whether it holds one.
	Epoch    uint32
	HasEpoch bool
	// Arch is the header's ARCH, or "src" for a source package.
	Arch string
	// Source tells a source package: one with SOURCEPACKAGE set or without SOURCERPM.
	Source    bool
	SourceRPM string

	Summary, Description, URL, License, Vendor, Group, Packager, BuildHost string
	BuildTime                                                              int64
	// InstalledSize is LONGSIZE or SIZE; ArchiveSize the uncompressed payload's size.
	InstalledSize, ArchiveSize uint64

	Provides, Requires, Conflicts, Obsoletes, Recommends, Suggests, Supplements, Enhances []Dependency

	Files []File
	// Changelog holds the newest entries, newest first, at most ChangelogEntries.
	Changelog       []ChangelogEntry
	ModularityLabel string

	// Scripts are what the package runs when it is installed, upgraded, removed or verified and for other packages and files, in the order
	// of ScriptOrder. ScriptsRead is false when the header's tags of them do not fit together or pass a bound: nothing is known of them then.
	Scripts     []scripttext.Script
	ScriptsRead bool

	// HeaderStart and HeaderEnd are the header's byte range in the file (the header-range of primary); the payload is the rest of the file.
	HeaderStart, HeaderEnd int64
	// PayloadDigests are the payload's digests the header names; none in a package of rpm before 4.14.
	PayloadDigests []PayloadDigest

	Signatures Signatures
}

// Read reads the package file r up to the end of its header and returns what it holds. It reads at most LeadBytes,
// MaxSignatureBytes, 7 bytes of padding and MaxHeaderBytes, and never the payload. A file that breaks a rule or a bound is an *Error
// (ErrMalformed); a failure of r passes through, and so does the end of ctx.
//
// Before it allocates them, Read charges the header's declared size, the lists it reads out of it and the joined paths of the files to
// the memory guard of the request ctx belongs to, whose refusal it returns (Q-RPM-207). It gives nothing back: the package it returns
// holds that memory, and the request's end releases the charge. Without a request the bounds alone hold.
func Read(ctx context.Context, r io.Reader) (*Package, error) {
	charge := workmem.NewMeter(ctx, 1).Add // exact: three charges, each known before its work
	r = ctxReader{ctx: ctx, r: r}
	sig, start, err := readSignatureHeader(r)
	if err != nil {
		return nil, err
	}
	hdr, hdrBytes, err := readHeader(r, "header", MaxHeaderBytes, charge)
	if err != nil {
		return nil, err
	}
	if err := charge(hdr.listCost()); err != nil {
		return nil, err
	}
	p := &Package{HeaderStart: start, HeaderEnd: start + hdrBytes}
	for _, step := range []func(*Package, *header, *header) error{
		readIdentity, readText, readSizes, readDependencies,
		func(p *Package, h, _ *header) error { return readFiles(p, h, charge) },
		readChangelog, readPayloadDigests, readSignatures, readScripts,
	} {
		if err := step(p, hdr, sig); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// ctxReader ends a read when its context ends.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := untrusted.Ended(c.ctx); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// ReadSignatures reads the lead and the signature header of the package file r and returns its digests and signatures (R-RPM-030). It
// reads at most LeadBytes and MaxSignatureBytes, never the header; the errors are Read's.
func ReadSignatures(r io.Reader) (Signatures, error) {
	sig, _, err := readSignatureHeader(r)
	if err != nil {
		return Signatures{}, err
	}
	var p Package
	err = readSignatures(&p, nil, sig)
	return p.Signatures, err
}

// readSignatureHeader reads the lead, the signature header and its padding; start is the offset of the header that follows.
func readSignatureHeader(r io.Reader) (*header, int64, error) {
	var lead [LeadBytes]byte
	if err := readFull(r, lead[:], "lead"); err != nil {
		return nil, 0, err
	}
	if string(lead[:4]) != leadMagic {
		return nil, 0, malformed("lead", "the magic is not that of an RPM package")
	}
	if lead[4] != 3 && lead[4] != 4 {
		return nil, 0, malformed("lead", fmt.Sprintf("the major version is %d, not 3 or 4", lead[4]))
	}
	if sigType := uint16(lead[78])<<8 | uint16(lead[79]); sigType != 5 {
		return nil, 0, malformed("lead", "the signature type is not that of a signature header")
	}
	sig, sigBytes, err := readHeader(r, "signature header", MaxSignatureBytes, nil)
	if err != nil {
		return nil, 0, err
	}
	pad := (8 - sigBytes%8) % 8
	if pad > 0 {
		var skip [8]byte
		if err := readFull(r, skip[:pad], "signature header"); err != nil {
			return nil, 0, err
		}
	}
	return sig, LeadBytes + sigBytes + pad, nil
}

func readIdentity(p *Package, h, _ *header) error {
	var err error
	for _, f := range []struct {
		tag uint32
		dst *string
	}{{tagName, &p.Name}, {tagVersion, &p.Version}, {tagRelease, &p.Release}, {tagArch, &p.Arch}} {
		if !h.has(f.tag) {
			return malformed("header", fmt.Sprintf("the tag %d (name, version, release or arch) is missing", f.tag))
		}
		if *f.dst, err = h.str(f.tag, false); err != nil {
			return err
		}
	}
	epoch, ok, err := h.number(tagEpoch, typeInt32)
	if err != nil {
		return err
	}
	p.Epoch, p.HasEpoch = uint32(epoch), ok //nolint:gosec // G115: an INT32 tag
	if p.SourceRPM, err = h.str(tagSourceRPM, false); err != nil {
		return err
	}
	src, _, err := h.number(tagSourcePackage, typeInt32)
	if err != nil {
		return err
	}
	if src != 0 || !h.has(tagSourceRPM) {
		p.Source, p.Arch = true, "src"
	}
	return nil
}

func readText(p *Package, h, _ *header) error {
	var err error
	for _, f := range []struct {
		tag  uint32
		i18n bool
		dst  *string
	}{
		{tagSummary, true, &p.Summary},
		{tagDescription, true, &p.Description},
		{tagGroup, true, &p.Group},
		{tagURL, false, &p.URL},
		{tagLicense, false, &p.License},
		{tagVendor, false, &p.Vendor},
		{tagPackager, false, &p.Packager},
		{tagBuildHost, false, &p.BuildHost},
		{tagModularityLabel, false, &p.ModularityLabel},
	} {
		if *f.dst, err = h.str(f.tag, f.i18n); err != nil {
			return err
		}
	}
	t, _, err := h.number(tagBuildTime, typeInt32)
	p.BuildTime = int64(t) //nolint:gosec // G115: an INT32 tag
	return err
}

// readSizes takes the sizes as rpm merges the signature header into the header: a tag of the header first, then the signature
// header's; the archive size as createrepo_c takes it (PAYLOADSIZEALT, then LONGARCHIVESIZE, then ARCHIVESIZE).
func readSizes(p *Package, h, sig *header) error {
	size, ok, err := h.number(tagLongSize, typeInt64)
	if err != nil {
		return err
	}
	if !ok {
		if size, _, err = h.number(tagSize, typeInt32); err != nil {
			return err
		}
	}
	p.InstalledSize = size
	for _, src := range []struct {
		h     *header
		tag   uint32
		types []uint32
	}{
		{h, tagPayloadSizeAlt, []uint32{typeInt64}},
		{h, sigTagLongArchiveSize, []uint32{typeInt64}},
		{sig, sigTagLongArchiveSize, []uint32{typeInt64}},
		{h, tagArchiveSize, []uint32{typeInt32}},
		{sig, sigTagPayloadSize, []uint32{typeInt32}},
	} {
		n, ok, err := src.h.number(src.tag, src.types...)
		if err != nil {
			return err
		}
		if ok {
			p.ArchiveSize = n
			return nil
		}
	}
	return nil
}

func readDependencies(p *Package, h, _ *header) error {
	for _, d := range []struct {
		name, flags, version uint32
		dst                  *[]Dependency
	}{
		{tagProvideName, tagProvideFlags, tagProvideVersion, &p.Provides},
		{tagRequireName, tagRequireFlags, tagRequireVersion, &p.Requires},
		{tagConflictName, tagConflictFlags, tagConflictVersion, &p.Conflicts},
		{tagObsoleteName, tagObsoleteFlags, tagObsoleteVersion, &p.Obsoletes},
		{tagRecommendName, tagRecommendFlags, tagRecommendVer, &p.Recommends},
		{tagSuggestName, tagSuggestFlags, tagSuggestVersion, &p.Suggests},
		{tagSupplementName, tagSupplementFlags, tagSupplementVer, &p.Supplements},
		{tagEnhanceName, tagEnhanceFlags, tagEnhanceVersion, &p.Enhances},
	} {
		names, err := h.strArray(d.name)
		if err != nil {
			return err
		}
		if names == nil {
			continue
		}
		flags, err := h.ints(d.flags, typeInt32)
		if err != nil {
			return err
		}
		versions, err := h.strArray(d.version)
		if err != nil {
			return err
		}
		if len(flags) != len(names) || len(versions) != len(names) {
			return malformed("header", fmt.Sprintf("the dependency tag %d has %d names, %d flags and %d versions", d.name,
				len(names), len(flags), len(versions)))
		}
		deps := make([]Dependency, len(names))
		for i := range names {
			deps[i] = Dependency{Name: names[i], Flags: uint32(flags[i]), Version: versions[i]} //nolint:gosec // G115: INT32
		}
		*d.dst = deps
	}
	return nil
}

func readFiles(p *Package, h *header, charge func(n int64) error) error {
	base, err := h.strArray(tagBaseNames)
	if err != nil {
		return err
	}
	if base == nil {
		if h.has(tagOldFileNames) {
			return malformed("header", "the file list is in the form of rpm before 4.0.4, which Quader does not read")
		}
		return nil
	}
	dirs, err := h.strArray(tagDirNames)
	if err != nil {
		return err
	}
	idx, err := h.ints(tagDirIndexes, typeInt32)
	if err != nil {
		return err
	}
	modes, err := h.ints(tagFileModes, typeInt16)
	if err != nil {
		return err
	}
	flags, err := h.ints(tagFileFlags, typeInt32)
	if err != nil {
		return err
	}
	if len(idx) != len(base) || len(modes) != len(base) || len(flags) != len(base) {
		return malformed("header", fmt.Sprintf("the file list has %d names, %d directory indexes, %d modes and %d flags", len(base),
			len(idx), len(modes), len(flags)))
	}
	joined, err := pathBytes(dirs, base, idx)
	if err != nil {
		return err
	}
	if err := charge(joined); err != nil {
		return err
	}
	p.Files = make([]File, len(base))
	for i := range base {
		p.Files[i] = File{Path: dirs[idx[i]] + base[i], Mode: uint16(modes[i]), Flags: uint32(flags[i])} //nolint:gosec // G115: typed tags
	}
	return nil
}

// pathBytes returns the length of all paths of the file list, dirs[idx[i]] + base[i], before one is joined: many names in one long
// directory make far more bytes of paths than the header holds. A list past MaxFileListBytes and an index outside dirs are malformed.
func pathBytes(dirs, base []string, idx []uint64) (int64, error) {
	var n int64
	for i := range base {
		if idx[i] >= uint64(len(dirs)) {
			return 0, malformed("header", "a file names a directory the list does not hold")
		}
		if n += int64(len(dirs[idx[i]]) + len(base[i])); n > MaxFileListBytes {
			return 0, malformed("header", fmt.Sprintf("the paths of the file list have more than %d bytes", MaxFileListBytes))
		}
	}
	return n, nil
}

func readChangelog(p *Package, h, _ *header) error {
	times, err := h.ints(tagChangelogTime, typeInt32)
	if err != nil || times == nil {
		return err
	}
	names, err := h.strArray(tagChangelogName)
	if err != nil {
		return err
	}
	texts, err := h.strArray(tagChangelogText)
	if err != nil {
		return err
	}
	if len(names) != len(times) || len(texts) != len(times) {
		return malformed("header", fmt.Sprintf("the changelog has %d times, %d names and %d texts", len(times), len(names), len(texts)))
	}
	n := min(len(times), ChangelogEntries)
	p.Changelog = make([]ChangelogEntry, n)
	for i := range n {
		p.Changelog[i] = ChangelogEntry{Time: int64(times[i]), Author: names[i], Text: texts[i]} //nolint:gosec // G115: INT32
	}
	return nil
}

// readPayloadDigests reads the payload's digests the header names: PAYLOADSHA256 (rpm 4.14's PAYLOADDIGEST, a string array whose first
// value is the digest of the payload as stored, of the algorithm PAYLOADDIGESTALGO names, SHA-256 when it names none), PAYLOADSHA512 and
// PAYLOADSHA3_256. A digest that is no hex of its algorithm's length is malformed.
func readPayloadDigests(p *Package, h, _ *header) error {
	for _, d := range []struct {
		tag uint32
		alg string
	}{{tagPayloadSHA256, DigestSHA256}, {tagPayloadSHA512, DigestSHA512}, {tagPayloadSHA3256, DigestSHA3256}} {
		e, ok, err := h.typed(d.tag, typeString, typeStringArray)
		if err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		v := strings.ToLower(h.strs(entry{typ: e.typ, offset: e.offset, count: 1})[0])
		alg := d.alg
		if d.tag == tagPayloadSHA256 {
			if algo, set, err := h.number(tagPayloadAlgo, typeInt32); err != nil {
				return err
			} else if set && algo != pgpHashSHA256 {
				alg = ""
			}
		}
		if alg != "" && !hexOf(v, digestLen(alg)) {
			return malformed("header", fmt.Sprintf("the payload digest of the tag %d is no %s digest", d.tag, alg))
		}
		p.PayloadDigests = append(p.PayloadDigests, PayloadDigest{Algorithm: alg, Hex: v})
	}
	return nil
}

// pgpHashSHA256 is SHA-256's number among OpenPGP's hash algorithms, which PAYLOADDIGESTALGO uses.
const pgpHashSHA256 = 8

// digestLen is the length of a digest of the algorithm alg in hex.
func digestLen(alg string) int {
	if alg == DigestSHA512 {
		return 128
	}
	return 64
}

// hexOf reports whether s is n lower-case hex digits.
func hexOf(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func readSignatures(p *Package, _, sig *header) error {
	s := &p.Signatures
	var err error
	for _, f := range []struct {
		tag uint32
		dst *string
	}{{sigTagSHA256, &s.SHA256Header}, {sigTagSHA3256, &s.SHA3256Header}, {sigTagSHA1, &s.SHA1Header}} {
		if *f.dst, err = sig.str(f.tag, false); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		tag uint32
		dst *[]byte
	}{{sigTagRSA, &s.RSA}, {sigTagDSA, &s.DSA}, {sigTagPGP, &s.PGP}, {sigTagGPG, &s.GPG}} {
		if *f.dst, err = sig.bin(f.tag); err != nil {
			return err
		}
	}
	s.OpenPGP, err = sig.strArray(sigTagOpenPGP)
	return err
}
