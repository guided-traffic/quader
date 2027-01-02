// Package archive reads the composer.json of a Composer package's zip as Composer 2.11.4 finds it (formats/composer.md R-COMPOSER-010,
// Q-COMPOSER-12): Zip::getComposerJson and Zip::locateFile of src/Composer/Util/Zip.php, with the metadata entries of
// Platform::isMetadataPath, over internal/formats/untrusted's zip reader; and the README beside it for the package screens (R-COMPOSER-025).
// Nothing is extracted. A leaf: it imports errs, internal/formats/untrusted and the standard library only.
package archive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxComposerJSON bounds the composer.json read (R-COMPOSER-010).
const MaxComposerJSON = 1 << 20

// The format's own declared bounds of an archive's directory (Q-COMPOSER-15600), those of a Go module zip (formats/go.md Q-GO-350, Q-GO-781):
// a folder's entry counts, and generated clients of cloud services hold tens of thousands. What the reader keeps of the entries is charged
// to the request's work memory.
const (
	MaxEntries   = 200_000
	MaxNameBytes = 32 << 20
)

// Limits are the bounds an archive is read within: MaxEntries and MaxNameBytes over l, whose other bounds stay, the defaults of R-ARCH-028
// where l leaves one unset.
func Limits(l untrusted.Limits) untrusted.Limits {
	d := untrusted.DefaultLimits().Tighten(l)
	d.Entries, d.NameBytes = MaxEntries, MaxNameBytes
	return d
}

// The file Composer looks for.
const fileName = "composer.json"

// reMetadata is Platform::METADATA_NAME_REGEX: the first segment of an entry that an operating system or an editor leaves beside a
// package. PCRE's "$" without the D flag also matches before a final newline, and "." does not match one.
var reMetadata = regexp.MustCompile(`^(?:\._.*|\.DS_Store|__MACOSX|\.AppleDouble|\.fseventsd|\.Spotlight-V100|\.Trashes|` +
	`[Tt][Hh][Uu][Mm][Bb][Ss]\.[Dd][Bb]|[Dd][Ee][Ss][Kk][Tt][Oo][Pp]\.[Ii][Nn][Ii])\n?$`)

// ComposerJSON opens the zip in ra, size bytes long, within Limits(l), and returns its composer.json and the entry's name: the entry named
// composer.json at the root, else the one in the archive's only top-level directory. The bytes are at most MaxComposerJSON long and
// are not parsed. An archive the untrusted reader refuses or that crosses a bound, one that spells that entry a second way, one without
// a composer.json where Composer looks, and one with more than one top-level entry and no composer.json at the root are 422
// composer_invalid_archive, the last two with Composer's sentence and over [ErrNoComposerJSON]; the end of ctx and a failure of the source pass
// through.
func ComposerJSON(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) ([]byte, string, error) {
	z, err := untrusted.NewZipDeclared(ctx, ra, size, Limits(l))
	if err != nil {
		return nil, "", refusal(ctx, err)
	}
	defer z.Close()
	e, err := locate(z.Entries())
	if err != nil {
		return nil, "", err
	}
	// Only the file read is reserved: a flat archive may hold a Tests/Composer.json, which nobody takes for the package's (Q-ARCH-1586).
	if err := z.CheckNames(untrusted.ReserveName(e.Name)); err != nil {
		return nil, "", refusal(ctx, err)
	}
	data, err := z.ReadEntry(e, MaxComposerJSON)
	if err != nil {
		return nil, "", refusal(ctx, err)
	}
	return data, e.Name, nil
}

// locate is Zip::locateFile for composer.json over the entries in the order of the central directory. It keeps nothing per entry: the
// request is charged for the reader's entries alone.
func locate(entries []untrusted.ZipEntry) (untrusted.ZipEntry, error) {
	if e, ok := file(entries, fileName); ok {
		return e, nil
	}
	var top []string
	add := func(p string) error {
		for _, t := range top {
			if t == p {
				return nil
			}
		}
		if top = append(top, p); len(top) > 1 {
			return without("Archive has more than one top level entry, and no composer.json was found on the top level, so it's an " +
				"invalid archive. Top level paths found were: " + strings.Join(top, ","))
		}
		return nil
	}
	for _, e := range entries {
		if isMetadataPath(e.Name) {
			continue
		}
		dir := dirname(e.Name)
		switch {
		case dir == ".":
			if err := add(e.Name); err != nil {
				return untrusted.ZipEntry{}, err
			}
		case !strings.ContainsAny(dir, `/\`):
			if err := add(dir + "/"); err != nil {
				return untrusted.ZipEntry{}, err
			}
		}
	}
	if len(top) == 1 {
		if e, ok := file(entries, top[0]+fileName); ok {
			return e, nil
		}
	}
	return untrusted.ZipEntry{}, without("No composer.json found either at the top level or within the topmost directory")
}

// file is the entry of the name, which an archive the reader opens holds once.
func file(entries []untrusted.ZipEntry, name string) (untrusted.ZipEntry, bool) {
	for i := range entries {
		if entries[i].Name == name && !entries[i].Dir {
			return entries[i], true
		}
	}
	return untrusted.ZipEntry{}, false
}

// isMetadataPath is Platform::isMetadataPath: the entry's first segment, with "\" read as "/" and leading slashes dropped, is one an
// operating system or an editor leaves.
func isMetadataPath(name string) bool {
	top, _, _ := strings.Cut(strings.TrimLeft(strings.ReplaceAll(name, `\`, "/"), "/"), "/")
	return reMetadata.MatchString(top)
}

// dirname is PHP's dirname on a system whose separator is "/": trailing slashes dropped, then the last segment and the slashes before
// it; "." when no slash is left, "/" for the root.
func dirname(p string) string {
	end := len(p)
	for end > 0 && p[end-1] == '/' {
		end--
	}
	if end == 0 {
		if len(p) > 0 {
			return "/"
		}
		return ""
	}
	for end > 0 && p[end-1] != '/' {
		end--
	}
	if end == 0 {
		return "."
	}
	for end > 0 && p[end-1] == '/' {
		end--
	}
	if end == 0 {
		return "/"
	}
	return p[:end]
}

// refusal turns what the untrusted reader refuses, a bound included, into 422 composer_invalid_archive; the end of ctx and a failure of
// the source pass through.
func refusal(ctx context.Context, err error) error {
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		detail := "it does not read"
		var e *errs.Error
		if errors.As(err, &e) && e.Detail != "" {
			detail = e.Detail
		}
		return errs.E(errs.Unprocessable, errs.CodeComposerInvalidArchive,
			"The archive is not one Quader reads: "+strings.TrimSuffix(detail, ".")+".", errs.WithCause(err))
	}
	return err
}

// ErrNoComposerJSON is under the refusal of [ComposerJSON] for an archive that reads and holds no composer.json where Composer looks.
var ErrNoComposerJSON = errors.New("the archive holds no composer.json where Composer looks")

func without(sentence string) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodeComposerInvalidArchive, fmt.Sprintf("The archive is not one Quader reads: %s.", sentence),
		errs.WithCause(ErrNoComposerJSON))
}

// MaxReadme bounds the README the screens show of a version, as an npm, a NuGet or a Cargo README is bounded (64 KiB); the rest is cut.
const MaxReadme = 64 << 10

// defaultReadme is the README Packagist reads where composer.json names none.
const defaultReadme = "README.md"

// Readme is a version's README read from its archive.
type Readme struct {
	// Text is the file's bytes, at most MaxReadme of them; File its name below the package's root.
	Text []byte
	File string
	// Cut says that the file is longer than Text.
	Cut bool
}

// ReadReadme reads the README of the zip in ra, size bytes long, within Limits(l) (formats/composer.md R-COMPOSER-025): the file composer.json's
// readme names, relative to the directory composer.json is in, else README.md there in any case, at most MaxReadme bytes of it. found is
// false for an archive that holds neither, a readme that leaves the package's directory, and an archive or a file the untrusted reader
// refuses; the end of ctx and a failure of the source pass through.
func ReadReadme(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits, named string) (r Readme, found bool, err error) {
	z, err := untrusted.NewZipDeclared(ctx, ra, size, Limits(l))
	if err != nil {
		return Readme{}, false, passThrough(ctx, err)
	}
	defer z.Close()
	cj, err := locate(z.Entries())
	if err != nil {
		return Readme{}, false, nil //nolint:nilerr // an archive without composer.json where Composer looks has no README either
	}
	root := strings.TrimSuffix(cj.Name, fileName)
	e, ok := readmeEntry(z.Entries(), root, named)
	if !ok {
		return Readme{}, false, nil
	}
	rc, err := z.OpenEntry(e, 0)
	if err != nil {
		return Readme{}, false, passThrough(ctx, err)
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, MaxReadme+1))
	if err != nil {
		return Readme{}, false, passThrough(ctx, err)
	}
	r = Readme{Text: data, File: strings.TrimPrefix(e.Name, root)}
	if len(data) > MaxReadme {
		r.Text, r.Cut = data[:MaxReadme], true
	}
	return r, true, nil
}

// passThrough is nil for what the untrusted reader refuses, a bound included: such an archive or file has no README to show. A read whose
// time is up refuses the archive, since it says nothing of the README. The end of ctx and a failure of the source pass through.
func passThrough(ctx context.Context, err error) error {
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	if untrusted.IsTimeUp(err) {
		return refusal(ctx, err)
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		return nil
	}
	return err
}

// readmeEntry finds the README below root: the file named, else README.md in any case.
func readmeEntry(entries []untrusted.ZipEntry, root, named string) (untrusted.ZipEntry, bool) {
	want, fold := defaultReadme, true
	if named = strings.TrimPrefix(strings.ReplaceAll(named, `\`, "/"), "./"); named != "" {
		if strings.HasPrefix(named, "/") || slices.Contains(strings.Split(named, "/"), "..") {
			return untrusted.ZipEntry{}, false
		}
		want, fold = named, false
	}
	for _, e := range entries {
		if e.Dir || !strings.HasPrefix(e.Name, root) {
			continue
		}
		rel := e.Name[len(root):]
		if rel == want || fold && strings.EqualFold(rel, want) {
			return e, true
		}
	}
	return untrusted.ZipEntry{}, false
}
