// Package archive reads a package archive of pub, the gzip-compressed tar `dart pub publish` uploads, within R-ARCH-028's bounds
// (formats/pub.md R-PUB-004): at most [MaxArchiveBytes], its files at most [MaxUnpackedBytes], every path one the client's extraction
// writes inside the package, every link one whose target stays inside it, pubspec.yaml at the root read by [pubspec.Parse], and
// README.md, CHANGELOG.md and the license file at the root kept for the version's page. Every other entry streams through, held to the
// compression ratio of the archive as a whole; what is kept is held to an entry's (Q-PUB-64). The SHA-256 of the bytes read is the
// listing's archive_sha256. Nothing is unpacked and no entry name is a file-system path. The read ends at the first rule or bound an entry
// breaks; a pubspec.yaml Quader does not take ends none ([ErrPubspec]).
//
//	package.tar.gz ─▶ 100 MiB ─▶ SHA-256 ─▶ tar.gz (untrusted), files 256 MiB ─┬─ pubspec.yaml ────────────▶ pubspec.Parse ─▶ JSON
//	                                                                           ├─ README.md, CHANGELOG.md ─▶ kept, cut at 512 KiB
//	                                                                           ├─ LICENSE, COPYING, … ─────▶ kept, cut at 512 KiB
//	                                                                           └─ every other entry ───────▶ streamed, path checked
//
// It is a leaf: it imports errs, internal/formats/untrusted, internal/formats/pub/pubspec and the standard library only.
package archive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of an archive (R-PUB-004).
const (
	// MaxArchiveBytes bounds the archive as it is sent: pub's own bound of a package, of which the client's validator warns.
	MaxArchiveBytes = 100 << 20
	// MaxUnpackedBytes bounds the declared sizes of the files, and so what the archive inflates to: pub.dev's bound of a package,
	// pub_package_reader's maxUncompressedSize, which counts every byte the gzip stream inflates to (Q-PUB-50).
	MaxUnpackedBytes = 256 << 20
	// MaxEntries is the number of entries a publish and a remote's fill admit, pub.dev's bound of the files of a package, in place of the
	// default of R-ARCH-028 (Q-PUB-18940). The caller sets it in the bounds it hands to Read.
	MaxEntries = 65_536
	// MaxTextBytes bounds what is kept of README.md, CHANGELOG.md and the license file each; a longer file is cut.
	MaxTextBytes = 512 << 10
)

// The files at the root of the package the read keeps.
const (
	PubspecFile   = "pubspec.yaml"
	ReadmeFile    = "README.md"
	ChangelogFile = "CHANGELOG.md"
	licenseFile   = "LICENSE"
)

// The build hooks of a package: the Dart SDK runs them when a project that depends on the package is built (R-PUB-026).
const (
	hookBuild = "hook/build.dart"
	hookLink  = "hook/link.dart"
)

// reserved is the file the version is read from; it has one spelling in the archive (Q-ARCH-1586).
var reserved = untrusted.Reserve(PubspecFile)

// licenseLike is the name of a license file the client's validator takes (validator/license.dart): LICENSE or COPYING with an optional
// prefix of letters and digits and "-" or "_", or UNLICENSE, each with an optional extension. Dart's "." matches no line terminator.
var licenseLike = regexp.MustCompile(`^(([a-zA-Z0-9]+[-_])?(LICENSE|COPYING)|UNLICENSE)(\.[^\n\r\x{2028}\x{2029}]*)?$`)

// ErrTooLarge is the cause of the refusal of an archive of more than [MaxArchiveBytes].
var ErrTooLarge = errors.New("archive: the archive is larger than pub's bound of a package")

// ErrPubspec is under the refusal of an archive that was read to its end, every entry within the rules and bounds, whose pubspec.yaml alone
// Quader does not take: past [pubspec.MaxBytes], or refused by [pubspec.Parse]. A remote stores such an archive (R-PUB-016).
var ErrPubspec = errors.New("archive: the pubspec is not one Quader reads")

// File is a text file kept of the archive.
type File struct {
	// Name is the file's name at the root of the package.
	Name string
	// Text is the file, its first MaxTextBytes bytes where Cut.
	Text []byte
	// Size is the file's size in the archive.
	Size int64
	// Cut is true when Text holds only the first MaxTextBytes bytes of the file.
	Cut bool
}

// Archive is what the read learned of a package archive.
type Archive struct {
	Pubspec pubspec.Pubspec
	// SHA256 is the digest of the bytes read, the listing's archive_sha256.
	SHA256 [sha256.Size]byte
	// Size is the number of bytes read.
	Size int64
	// Entries is the number of tar entries.
	Entries int
	// Readme, Changelog and License are the files of the package's root, nil where it holds none. License is LICENSE where the root
	// holds it, else the first file of the archive whose name the client's validator takes as a license.
	Readme, Changelog, License *File
	// Hooks are the build hooks the archive holds as files, "hook/build.dart" before "hook/link.dart".
	Hooks []string
}

// Checksum is the archive's SHA-256 in lower-case hexadecimal.
func (a Archive) Checksum() string { return hex.EncodeToString(a.SHA256[:]) }

// Read reads the archive in r to its end within l tightened to the bounds of R-PUB-004. An archive of more than [MaxArchiveBytes] is
// 413 payload_too_large with [ErrTooLarge] as its cause, read no further; an archive it does not read is 422 pub_invalid_archive naming
// the entry and the rule, with [ErrPubspec] under it where only the pubspec's content is refused; the end of ctx, the request's memory guard
// and a failure of r pass through.
func Read(ctx context.Context, r io.Reader, l untrusted.Limits) (Archive, error) {
	l = l.Tighten(untrusted.Limits{
		UncompressedBytes:  pubspec.MaxBytes + 4*MaxTextBytes,
		ManifestEntryBytes: pubspec.MaxBytes,
		StreamBytes:        MaxUnpackedBytes,
	})
	ctx, cancel := l.Context(ctx)
	defer cancel()
	h := sha256.New()
	counted := &counter{r: io.TeeReader(&bounded{r: r, left: MaxArchiveBytes}, h)}
	tr := untrusted.NewTarGz(ctx, counted, l, untrusted.ContainedSymlinks(), untrusted.ReservedNames(reserved))
	defer tr.Close()
	a, doc, err := walk(ctx, tr)
	switch {
	case err != nil:
		return Archive{}, refusal(ctx, err)
	case doc.large != nil:
		return Archive{}, unreadPubspec(doc.large)
	case doc.text == nil:
		return Archive{}, invalid("it holds no %s at its root", PubspecFile)
	}
	if a.Pubspec, err = pubspec.Parse(ctx, doc.text); err != nil {
		if cerr := untrusted.EndedBy(ctx, err); cerr != nil {
			return Archive{}, refusal(ctx, cerr)
		}
		return Archive{}, unreadPubspec(err)
	}
	copy(a.SHA256[:], h.Sum(nil))
	a.Size = counted.n
	return a, nil
}

// document is the pubspec.yaml of an archive: its text, or the refusal of one past its bound, which the walk passes over.
type document struct {
	text  []byte
	large error
}

// walk reads the archive to its end or to the first entry that breaks a rule or crosses a bound.
func walk(ctx context.Context, tr *untrusted.TarReader) (Archive, document, error) {
	var a Archive
	var doc document
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			a.Entries = tr.Entries()
			return a, doc, nil
		}
		if err != nil {
			return Archive{}, document{}, err
		}
		if err := untrusted.Ended(ctx); err != nil {
			return Archive{}, document{}, err
		}
		name, err := entryPath(e)
		if err != nil {
			return Archive{}, document{}, err
		}
		switch {
		case e.Dir:
		case e.Link:
			if e.Target == "." {
				return Archive{}, document{}, invalid("the link %q points at the package's own folder", cut(e.Name))
			}
			if name == PubspecFile {
				return Archive{}, document{}, invalid("%s is a link", PubspecFile)
			}
		case name == PubspecFile && e.Size > pubspec.MaxBytes:
			doc.large = invalid("entry %q is larger than %d bytes", cut(e.Name), pubspec.MaxBytes)
			if _, err := tr.Stream(io.Discard); err != nil {
				return Archive{}, document{}, err
			}
		case name == PubspecFile:
			if doc.text, err = tr.ReadEntry(pubspec.MaxBytes); err != nil {
				return Archive{}, document{}, err
			}
		default:
			if err := a.keep(tr, e, name); err != nil {
				return Archive{}, document{}, err
			}
		}
	}
}

// entryPath checks the name of an entry as the client's extraction does (io.dart extractTarGz) and answers it cleaned: a path outside
// the package, absolute or through "..", is refused, and so is a file or a link in the package's own folder; a path used twice is the
// untrusted reader's refusal. A name with "\" or ":" is refused too: on Windows the client reads it as another path.
func entryPath(e untrusted.Entry) (string, error) {
	switch {
	case strings.ContainsAny(e.Name, `\:`):
		return "", invalid("the path %q holds \\ or :, which Windows reads as another path", cut(e.Name))
	case strings.HasPrefix(e.Name, "/"):
		return "", invalid("the path %q is absolute", cut(e.Name))
	}
	name := path.Clean(e.Name)
	switch {
	case name == ".." || strings.HasPrefix(name, "../"):
		return "", invalid("the path %q leaves the package", cut(e.Name))
	case name == "." && !e.Dir:
		return "", invalid("the entry %q is the package's own folder", cut(e.Name))
	}
	return name, nil
}

// keep keeps README.md, CHANGELOG.md and the license file at the root, cut at MaxTextBytes, and streams every other file through, a build
// hook by its name.
func (a *Archive) keep(tr *untrusted.TarReader, e untrusted.Entry, name string) error {
	var slot **File
	switch {
	case name == ReadmeFile:
		slot = &a.Readme
	case name == ChangelogFile:
		slot = &a.Changelog
	case !strings.Contains(name, "/") && licenseLike.MatchString(name) && (a.License == nil || name == licenseFile):
		slot = &a.License
	default:
		if name == hookBuild || name == hookLink {
			a.Hooks = append(a.Hooks, name)
			slices.Sort(a.Hooks)
		}
		_, err := tr.Stream(io.Discard)
		return err
	}
	f := &File{Name: name, Size: e.Size, Cut: e.Size > MaxTextBytes}
	f.Text = make([]byte, min(e.Size, MaxTextBytes))
	if _, err := io.ReadFull(tr, f.Text); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return untrusted.Refused("the archive ends inside an entry")
		}
		return err
	}
	if f.Cut {
		if _, err := tr.Stream(io.Discard); err != nil {
			return err
		}
	}
	*slot = f
	return nil
}

// refusal turns a bound or a structure the tar reader refuses into 422 pub_invalid_archive and an archive beyond MaxArchiveBytes into
// 413; the format's own refusals, the end of the context and a failure of the source pass through.
func refusal(ctx context.Context, err error) error {
	if errors.Is(err, ErrTooLarge) {
		return tooLarge()
	}
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	var e *errs.Error
	if errors.As(err, &e) && e.Code == errs.CodePubInvalidArchive {
		return err
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		detail := "it does not read"
		if errors.As(err, &e) && e.Detail != "" {
			detail = strings.TrimSuffix(e.Detail, ".")
		}
		return errs.E(errs.Unprocessable, errs.CodePubInvalidArchive, "The archive is not one Quader reads: "+detail+".", errs.WithCause(err))
	}
	return err
}

// unreadPubspec marks the refusal of a pubspec's content with [ErrPubspec]; the end of the context and the memory guard's refusal pass
// through.
func unreadPubspec(err error) error {
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodePubInvalidArchive {
		return err
	}
	return errs.E(e.Kind, e.Code, e.Detail, errs.WithCause(ErrPubspec))
}

func invalid(format string, a ...any) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodePubInvalidArchive, "The archive is not one Quader reads: "+fmt.Sprintf(format, a...)+".")
}

func tooLarge() *errs.Error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge,
		fmt.Sprintf("The archive is larger than %d bytes (100 MiB), pub's bound of a package.", MaxArchiveBytes), errs.WithCause(ErrTooLarge))
}

// bounded fails the read that would pass more than left bytes with [ErrTooLarge], so no byte beyond the bound reaches the digest.
type bounded struct {
	r    io.Reader
	left int64
}

func (b *bounded) Read(p []byte) (int, error) {
	if b.left < 0 {
		return 0, ErrTooLarge
	}
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	n, err := b.r.Read(p)
	if int64(n) > b.left {
		b.left = -1
		return 0, ErrTooLarge
	}
	b.left -= int64(n)
	return n, err
}

// counter counts the bytes the tar reader took from the source.
type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// cut shortens a string of the archive to a length an error detail can repeat.
func cut(s string) string {
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}
