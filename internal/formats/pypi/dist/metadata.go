package dist

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of the core metadata a distribution carries (R-PYPI-005): the file, each of its lines with its continuations, and the
// characters of its Requires-Python, which every reading of the project's page carries (Q-PYPI-17870).
const (
	MaxMetadataBytes  = 4 << 20
	MaxLineBytes      = 64 << 10
	MaxRequiresPython = 4096
)

// MaxEntries bounds the entries of a distribution, folders included, in place of the 10,000 of R-ARCH-028 (Q-PYPI-380): real ones hold up
// to 62,448. Of an entry whose content is not read the readers keep its name alone, and what they keep is bounded on its own.
const MaxEntries = 150_000

// maxEntries is the bound a read applies; a test lowers it to cross it with a few entries.
var maxEntries = MaxEntries

// The names of the metadata files.
const (
	wheelMetadata = "METADATA"
	sdistMetadata = "PKG-INFO"
	distInfo      = ".dist-info"
)

// Metadata is what is read of a distribution's core metadata (packaging.python.org's core metadata specification, R-PYPI-005). The
// rest of the file stays in the file.
type Metadata struct {
	MetadataVersion string
	// Name is the project's name as the metadata spells it: the display name of a project's first file (R-PYPI-003).
	Name    string
	Version pep440.Version
	Summary string
	// RequiresPython is the specifier set as written, "" for none.
	RequiresPython string
	RequiresDist   []string
	ProvidesExtra  []string
	// License is License-Expression, else License, else the "License ::" classifiers joined by ", ".
	License                string
	Classifiers            []string
	Keywords               string
	ProjectURLs            []string
	HomePage               string
	Author                 string
	Maintainer             string
	Description            string
	DescriptionContentType string
	// Raw is the file byte for byte: a wheel's METADATA is served beside it as `<file>.metadata` (PEP 658, R-PYPI-008).
	Raw []byte
}

// Source is a spooled archive as the reader takes it; formats.Spooled is one.
type Source interface {
	Size() int64
	Open() (io.ReadCloser, error)
	ReaderAt() (io.ReaderAt, error)
}

// Read reads the core metadata of the distribution f names from its archive within l (R-ARCH-028), whose bound of entries [MaxEntries]
// replaces: a wheel's one `{name}-{version}.dist-info/METADATA` at the top of its zip, a source distribution's one `{dir}/PKG-INFO` at
// the top of its tar.gz or zip. It checks that the metadata names the project and the version the file name does (Q-PYPI-7). An archive
// it cannot read, an entry beyond its bound or outside the archive, a missing or second metadata file and a metadata file without its
// fields are errs.Invalid invalid_distribution; a metadata file that names another project or version is errs.Invalid invalid_filename. A
// cancelled context and a failure of the source pass through.
func Read(ctx context.Context, src Source, f File, l untrusted.Limits) (Metadata, error) {
	raw, err := readRaw(ctx, src, f, l)
	if err != nil {
		return Metadata{}, refusal(ctx, err)
	}
	m, err := ParseMetadata(raw)
	if err != nil {
		return Metadata{}, err
	}
	if err := Agree(f, m.Name, m.Version.Canonical(), "the metadata"); err != nil {
		return Metadata{}, err
	}
	return m, nil
}

// Agree checks that a name and a version another source declares (the metadata, the upload's form) are the project and the version of
// the file name, normalized and canonical (Q-PYPI-7): errs.Invalid invalid_filename otherwise. version is a canonical version.
func Agree(f File, name, version, what string) error {
	if names.Normalize(name) != f.Project {
		return errs.E(errs.Invalid, errs.CodeInvalidFilename,
			fmt.Sprintf("The file name names the project %s, %s names %s.", f.Project, what, quote(name)))
	}
	if version != f.Version.Canonical() {
		return errs.E(errs.Invalid, errs.CodeInvalidFilename,
			fmt.Sprintf("The file name names the version %s, %s names %s.", f.Version.String(), what, quote(version)))
	}
	return nil
}

func readRaw(ctx context.Context, src Source, f File, l untrusted.Limits) ([]byte, error) {
	if f.Extension == ExtTarGz {
		rc, err := src.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return readTar(ctx, rc, l)
	}
	ra, err := src.ReaderAt()
	if err != nil {
		return nil, err
	}
	return readZip(ctx, ra, src.Size(), f, l)
}

// readZip finds the one metadata file of a wheel or a zip source distribution in its central directory and reads it.
func readZip(ctx context.Context, ra io.ReaderAt, size int64, f File, l untrusted.Limits) ([]byte, error) {
	l = untrusted.DefaultLimits().Tighten(l)
	l.Entries = maxEntries
	z, err := untrusted.NewZipDeclared(ctx, ra, size, l)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	if err := z.CheckNames(reserved(f.Kind)); err != nil {
		return nil, err
	}
	var found *untrusted.ZipEntry
	entries := z.Entries()
	for i := range entries {
		e := &entries[i]
		name, err := entryName(e.Name)
		if err != nil {
			return nil, err
		}
		if e.Dir || !isMetadata(f.Kind, name) {
			continue
		}
		if found != nil {
			return nil, twoMetadata(found.Name, e.Name)
		}
		found = e
	}
	if found == nil {
		return nil, noMetadata(f.Kind)
	}
	if f.Kind == Wheel {
		if err := checkDistInfo(f, path.Dir(found.Name)); err != nil {
			return nil, err
		}
	}
	return z.ReadEntry(*found, MaxMetadataBytes)
}

// readTar reads a tar.gz source distribution to its end: its one `{dir}/PKG-INFO` is kept, and every entry is held to the archive's
// rules, so that an archive with a second PKG-INFO or an entry outside it is refused wherever that entry lies. It may start with the PAX
// global header of `git archive`, the commit in its comment; any other global header is refused (Q-ARCH-1599). A file it holds twice
// alike counts once, a PKG-INFO too: a real package's archive, pyarrow's, holds its license so (Q-HELM-46).
func readTar(ctx context.Context, r io.Reader, l untrusted.Limits) ([]byte, error) {
	t := untrusted.NewTarGz(ctx, r, l, untrusted.ContainedSymlinks(), untrusted.GlobalHeaders(),
		untrusted.ReservedNames(reserved(Sdist)), untrusted.EqualCopiesAndModes(), untrusted.PassBounds(maxEntries, 0))
	defer t.Close()
	var raw []byte
	var first string
	for {
		e, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		name, err := entryName(e.Name)
		if err != nil {
			return nil, err
		}
		if e.Dir || e.Link || !isMetadata(Sdist, name) {
			continue
		}
		if first != "" {
			return nil, twoMetadata(first, e.Name)
		}
		if raw, err = t.ReadEntry(MaxMetadataBytes); err != nil {
			return nil, err
		}
		first = e.Name
	}
	if first == "" {
		return nil, noMetadata(Sdist)
	}
	return raw, nil
}

// The metadata file has one spelling in its archive (Q-ARCH-1586), in whichever top folder it lies: a second folder's is refused as a
// second metadata file.
var (
	reservedWheel = untrusted.Reserve("*" + distInfo + "/" + wheelMetadata)
	reservedSdist = untrusted.Reserve("*/" + sdistMetadata)
)

func reserved(k Kind) untrusted.Reserved {
	if k == Wheel {
		return reservedWheel
	}
	return reservedSdist
}

// entryName is an entry's name cleaned, so x//PKG-INFO is the x/PKG-INFO it unpacks to. It is refused when it leaves
// the archive: an absolute name, a ".." segment or a backslash, which an extraction on Windows reads as a separator.
func entryName(n string) (string, error) {
	n = strings.TrimPrefix(n, "./")
	if strings.HasPrefix(n, "/") || strings.ContainsRune(n, '\\') || strings.ContainsRune(n, 0) {
		return "", untrusted.Refused(fmt.Sprintf("the entry %s lies outside the archive", quote(n)))
	}
	for _, s := range strings.Split(strings.TrimSuffix(n, "/"), "/") {
		if s == ".." {
			return "", untrusted.Refused(fmt.Sprintf("the entry %s lies outside the archive", quote(n)))
		}
	}
	return path.Clean(n), nil
}

// isMetadata reports whether an entry is the metadata file of a distribution of kind: `<dir>.dist-info/METADATA` of a wheel,
// `<dir>/PKG-INFO` of a source distribution, each directly below the top.
func isMetadata(kind Kind, name string) bool {
	dir, file, ok := strings.Cut(name, "/")
	if !ok || strings.Contains(file, "/") || dir == "" {
		return false
	}
	if kind == Wheel {
		return file == wheelMetadata && strings.HasSuffix(dir, distInfo)
	}
	return file == sdistMetadata
}

// checkDistInfo checks that a wheel's `.dist-info` directory names the wheel's project and version, as installers require: pip refuses
// a wheel whose directory names another project.
func checkDistInfo(f File, dir string) error {
	stem := strings.TrimSuffix(dir, distInfo)
	i := strings.LastIndexByte(stem, '-')
	if i <= 0 {
		return untrusted.Refused(fmt.Sprintf("the directory %s is not {name}-{version}.dist-info", quote(dir)))
	}
	v, err := pep440.Parse(stem[i+1:])
	if names.Normalize(stem[:i]) != f.Project || err != nil || v.Canonical() != f.Version.Canonical() {
		return untrusted.Refused(fmt.Sprintf("the directory %s is not the .dist-info of %s %s", quote(dir), f.Project, f.Version.String()))
	}
	return nil
}

func twoMetadata(a, b string) error {
	return untrusted.Refused(fmt.Sprintf("the archive holds two metadata files, %s and %s", quote(a), quote(b)))
}

func noMetadata(kind Kind) error {
	if kind == Wheel {
		return untrusted.Refused("the wheel holds no {name}-{version}.dist-info/METADATA at its top")
	}
	return untrusted.Refused("the source distribution holds no {name}-{version}/PKG-INFO at its top")
}

// refusal turns what the archive readers returned into the error of the upload: a bound or a rule of the archive is invalid_distribution
// (R-PYPI-005); a cancelled context and a failure of the source pass through.
func refusal(ctx context.Context, err error) error {
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		e, _ := errs.As(err)
		return errs.E(errs.Invalid, errs.CodeInvalidDistribution, upper(e.Detail)+".", errs.WithCause(err))
	}
	return err
}

// ParseMetadata reads a core metadata file: header fields of the email message format, `Name: value`, a line that starts with white
// space continuing the field before it, and a body after the first empty line that is the description (metadata version 2.1). The
// fields Metadata-Version, Name and Version are required; Name must be a valid project name and Version a PEP 440 version. A line with
// its continuations longer than MaxLineBytes, a file longer than MaxMetadataBytes and a Requires-Python longer than MaxRequiresPython are
// refused.
func ParseMetadata(raw []byte) (Metadata, error) {
	if len(raw) > MaxMetadataBytes {
		return Metadata{}, invalidMetadata(fmt.Sprintf("is larger than %d bytes", MaxMetadataBytes))
	}
	m := Metadata{Raw: raw}
	fields, body, err := headers(raw)
	if err != nil {
		return Metadata{}, err
	}
	var version, license string
	var classified []string
	for _, f := range fields {
		switch strings.ToLower(f.key) {
		case "metadata-version":
			m.MetadataVersion = f.value
		case "name":
			m.Name = f.value
		case "version":
			version = f.value
		case "summary":
			m.Summary = f.value
		case "requires-python":
			m.RequiresPython = f.value
		case "requires-dist":
			m.RequiresDist = append(m.RequiresDist, f.value)
		case "provides-extra":
			m.ProvidesExtra = append(m.ProvidesExtra, f.value)
		case "license-expression":
			m.License = f.value
		case "license":
			license = f.value
		case "classifier":
			m.Classifiers = append(m.Classifiers, f.value)
			if l, ok := strings.CutPrefix(f.value, "License :: "); ok {
				classified = append(classified, l)
			}
		case "keywords":
			m.Keywords = f.value
		case "project-url":
			m.ProjectURLs = append(m.ProjectURLs, f.value)
		case "home-page":
			m.HomePage = f.value
		case "author":
			m.Author = f.value
		case "maintainer":
			m.Maintainer = f.value
		case "description":
			m.Description = f.value
		case "description-content-type":
			m.DescriptionContentType = f.value
		}
	}
	if m.License == "" {
		m.License = license
	}
	if m.License == "" {
		m.License = strings.Join(classified, ", ")
	}
	if body != "" {
		m.Description = body
	}
	switch {
	case m.MetadataVersion == "":
		return Metadata{}, invalidMetadata("has no Metadata-Version")
	case m.Name == "":
		return Metadata{}, invalidMetadata("has no Name")
	case version == "":
		return Metadata{}, invalidMetadata("has no Version")
	case utf8.RuneCountInString(m.RequiresPython) > MaxRequiresPython:
		return Metadata{}, errs.E(errs.Invalid, errs.CodeInvalidDistribution, "The metadata's Requires-Python is longer than 4,096 characters.")
	}
	if err := names.Check(m.Name); err != nil {
		return Metadata{}, errs.E(errs.Invalid, errs.CodeInvalidName, "The metadata's Name "+quote(m.Name)+" is no project name: "+err.Error()+".")
	}
	if m.Version, err = pep440.Parse(version); err != nil {
		return Metadata{}, errs.E(errs.Invalid, errs.CodeInvalidVersion, "The metadata's Version "+quote(version)+" is no PEP 440 version.")
	}
	return m, nil
}

type field struct{ key, value string }

// headers splits a metadata file into its fields and its body. A field's continuation lines are collected and joined once, so a file
// of many short lines costs its length and not its square.
func headers(raw []byte) ([]field, string, error) {
	var out []field
	var cont []string
	flush := func() {
		if len(cont) > 0 {
			last := &out[len(out)-1]
			last.value = strings.Join(append([]string{last.value}, cont...), "\n")
			cont = cont[:0]
		}
	}
	rest := raw
	for len(rest) > 0 {
		line, next, _ := bytes.Cut(rest, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(line) > MaxLineBytes {
			return nil, "", invalidMetadata(fmt.Sprintf("has a line longer than %d bytes", MaxLineBytes))
		}
		rest = next
		if len(line) == 0 {
			flush()
			return out, strings.TrimSpace(string(rest)), nil
		}
		if line[0] == ' ' || line[0] == '\t' {
			if len(out) == 0 {
				return nil, "", invalidMetadata("starts with a continuation line")
			}
			cont = append(cont, strings.TrimSpace(string(line)))
			continue
		}
		flush()
		k, v, ok := bytes.Cut(line, []byte(":"))
		if !ok || len(k) == 0 {
			return nil, "", invalidMetadata(fmt.Sprintf("has a line that is no field: %s", quote(string(clip(line)))))
		}
		out = append(out, field{key: string(k), value: strings.TrimSpace(string(v))})
	}
	flush()
	return out, "", nil
}

func invalidMetadata(what string) error {
	return errs.E(errs.Invalid, errs.CodeInvalidDistribution, "The core metadata "+what+".")
}

func clip(b []byte) []byte {
	if len(b) > 80 {
		return b[:80]
	}
	return b
}

func quote(s string) string { return fmt.Sprintf("%q", s) }

func upper(s string) string {
	if s == "" {
		return "The archive is not one Quader reads"
	}
	return strings.ToUpper(s[:1]) + strings.TrimSuffix(s[1:], ".")
}
