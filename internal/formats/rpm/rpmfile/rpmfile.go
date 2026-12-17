// Package rpmfile reads an RPM package file (formats/rpm.md R-RPM-003): the lead, the signature header and the header, within declared
// bounds, never the payload. It returns what the repository metadata and the format need of a package: its identity, its descriptive
// fields, its sizes, its dependencies, its files, its newest changelog entries, the header's byte range and the signature header's
// digests and signatures. Untrusted bytes: a size or count is checked against its bound before anything is allocated from it. It is a
// leaf: the format, its data port and the metadata renderer read a package one way.
package rpmfile

import (
	"errors"
	"fmt"
	"io"
)

// The bounds of R-RPM-003.
const (
	// LeadBytes is the size of the lead.
	LeadBytes = 96
	// MaxSignatureBytes bounds the signature header: its intro, index and data store.
	MaxSignatureBytes = 64 << 10
	// MaxHeaderBytes bounds the header: its intro, index and data store.
	MaxHeaderBytes = 32 << 20
	// MaxIndexEntries bounds the index entries of a header.
	MaxIndexEntries = 1_000_000
	// MaxStringBytes bounds one string of a header.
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
	tagModularityLabel = 5096
	tagPayloadSizeAlt  = 5113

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
	// OpenPGP are rpm 6's armoured OpenPGP signatures of the header.
	OpenPGP []string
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

	// HeaderStart and HeaderEnd are the header's byte range in the file (the header-range of primary).
	HeaderStart, HeaderEnd int64

	Signatures Signatures
}

// Read reads the package file r up to the end of its header and returns what it holds. It reads at most LeadBytes,
// MaxSignatureBytes, 7 bytes of padding and MaxHeaderBytes, and never the payload. A file that breaks a rule or a bound is an *Error
// (ErrMalformed); a failure of r passes through.
func Read(r io.Reader) (*Package, error) {
	var lead [LeadBytes]byte
	if err := readFull(r, lead[:], "lead"); err != nil {
		return nil, err
	}
	if string(lead[:4]) != leadMagic {
		return nil, malformed("lead", "the magic is not that of an RPM package")
	}
	if lead[4] != 3 && lead[4] != 4 {
		return nil, malformed("lead", fmt.Sprintf("the major version is %d, not 3 or 4", lead[4]))
	}
	if sigType := uint16(lead[78])<<8 | uint16(lead[79]); sigType != 5 {
		return nil, malformed("lead", "the signature type is not that of a signature header")
	}
	sig, sigBytes, err := readHeader(r, "signature header", MaxSignatureBytes)
	if err != nil {
		return nil, err
	}
	pad := (8 - sigBytes%8) % 8
	if pad > 0 {
		var skip [8]byte
		if err := readFull(r, skip[:pad], "signature header"); err != nil {
			return nil, err
		}
	}
	start := LeadBytes + sigBytes + pad
	hdr, hdrBytes, err := readHeader(r, "header", MaxHeaderBytes)
	if err != nil {
		return nil, err
	}
	p := &Package{HeaderStart: start, HeaderEnd: start + hdrBytes}
	for _, step := range []func(*Package, *header, *header) error{
		readIdentity, readText, readSizes, readDependencies, readFiles,
		readChangelog, readSignatures,
	} {
		if err := step(p, hdr, sig); err != nil {
			return nil, err
		}
	}
	return p, nil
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

func readFiles(p *Package, h, _ *header) error {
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
	p.Files = make([]File, len(base))
	for i := range base {
		if idx[i] >= uint64(len(dirs)) {
			return malformed("header", "a file names a directory the list does not hold")
		}
		p.Files[i] = File{Path: dirs[idx[i]] + base[i], Mode: uint16(modes[i]), Flags: uint32(flags[i])} //nolint:gosec // G115: typed tags
	}
	return nil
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
