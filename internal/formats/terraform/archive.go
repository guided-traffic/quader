package terraform

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The first bytes of the two archive types a module is published as (R-TF-004).
const (
	magicZip  = "PK\x03\x04"
	magicGzip = "\x1f\x8b"
)

// archiveType is the type of an archive by its first bytes, len(magicZip) of them or as many as there are; "" for neither type.
func archiveType(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte(magicZip)):
		return ArchiveZip
	case bytes.HasPrefix(head, []byte(magicGzip)):
		return ArchiveTarGz
	}
	return ""
}

// neitherArchive refuses a body of neither type.
func neitherArchive() error {
	return invalidArchive("The body is neither a zip archive (it starts with PK\\x03\\x04) nor a gzip-compressed tar archive (it starts with \\x1f\\x8b).")
}

// isConfigFile reports whether a name is that of a configuration file Terraform and OpenTofu read (Q-TF-6): one of them at the
// archive's root makes the archive a module.
func isConfigFile(n string) bool {
	for _, s := range [...]string{".tf", ".tf.json", ".tofu", ".tofu.json"} {
		if strings.HasSuffix(n, s) && len(n) > len(s) {
			return true
		}
	}
	return false
}

// source is the body of an upload: formats.Spooled.
type source interface {
	Size() int64
	Open() (io.ReadCloser, error)
	ReaderAt() (io.ReaderAt, error)
}

// readArchive checks a module archive (R-TF-004) and returns its type, a zip archive or a gzip-compressed tar archive by its first
// bytes, and what it documents (R-TF-022): every entry a regular file or a directory with a relative name that stays inside the archive,
// the bounds of l, and a configuration file at the root. Nothing is extracted: the names are read and every byte of the tar stream passes
// through the bounded reader once, the READMEs' first bytes kept on the way. A refusal is 422 terraform_invalid_archive naming the
// rule, a bound 413; a README or a .tf file that cannot be read costs its own documentation and refuses nothing.
func readArchive(ctx context.Context, src source, l untrusted.Limits) (string, moduledoc.Module, error) {
	rc, err := src.Open()
	if err != nil {
		return "", moduledoc.Module{}, err
	}
	defer func() { _ = rc.Close() }()
	head := make([]byte, len(magicZip))
	n, err := io.ReadFull(rc, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", moduledoc.Module{}, err
	}
	head = head[:n]
	var names []string
	var doc moduledoc.Module
	typ := archiveType(head)
	switch typ {
	case ArchiveZip:
		var ra io.ReaderAt
		if ra, err = src.ReaderAt(); err == nil {
			names, doc, err = readZip(ctx, ra, src.Size(), l)
		}
	case ArchiveTarGz:
		c := moduledoc.NewCollector("")
		names, err = tarNames(ctx, io.MultiReader(bytes.NewReader(head), rc), l, c)
		doc = c.Module()
	default:
		return "", moduledoc.Module{}, neitherArchive()
	}
	if err != nil {
		return "", moduledoc.Module{}, archiveError(uploadedLink(err))
	}
	if !hasRootConfig(names) {
		return "", moduledoc.Module{}, invalidArchive("The archive has no configuration file at its root: at least one *.tf, *.tf.json, *.tofu or *.tofu.json lies beside no directory.")
	}
	return typ, doc, nil
}

// readZip reads the names of a published zip archive and what it documents at its root. What of the documentation cannot be read is none
// and refuses nothing (R-TF-022).
func readZip(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) ([]string, moduledoc.Module, error) {
	z, names, err := zipNames(ctx, ra, size, l)
	if err != nil {
		return nil, moduledoc.Module{}, err
	}
	defer z.Close()
	doc, _, err := zipDocs(ctx, z, "")
	return names, doc, err
}

// zipNames opens a zip archive and checks its names, within the bounds of l. The caller reads what it needs of the archive's content and
// closes it.
func zipNames(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) (z *untrusted.ZipReader, names []string, err error) {
	if z, err = untrusted.NewZip(ctx, ra, size, l); err != nil {
		return nil, nil, err
	}
	if names, err = checkZipNames(z, l); err != nil {
		z.Close()
		return nil, nil, err
	}
	return z, names, nil
}

// checkZipNames checks the names, the declared sizes and the ratios of an opened zip archive and returns the names.
func checkZipNames(z *untrusted.ZipReader, l untrusted.Limits) ([]string, error) {
	l = untrusted.DefaultLimits().Tighten(l)
	var total int64
	out := make([]string, 0, len(z.Entries()))
	for _, e := range z.Entries() {
		name, err := entryName(e.Name, e.Dir)
		if err != nil {
			return nil, err
		}
		if !e.Dir {
			// The declared size and ratio of each file, and the expanded size of the whole archive, against the bound of a pass that
			// keeps nothing.
			if err := z.CheckEntry(e, l.StreamBytes); err != nil {
				return nil, err
			}
			if total += e.Size; total > l.StreamBytes {
				return nil, untrusted.TooLarge("the archive expands to more than the bound of a module",
					errs.WithBound(errs.BoundArchiveUnpackedBytes, l.StreamBytes, total))
			}
		}
		out = append(out, name)
	}
	return out, nil
}

// zipDocs reads what the module at root documents in a zip archive whose names passed: all that could be read, and in unread the error that
// ended the read before its end (moduledoc.FromZipReader). err is no word on the archive: the request ended, or the replica's memory had no
// room for the read.
func zipDocs(ctx context.Context, z *untrusted.ZipReader, root string) (doc moduledoc.Module, unread, err error) {
	doc, unread = moduledoc.FromZipReader(z, root)
	switch {
	case untrusted.NoRoom(unread):
		return moduledoc.Module{}, nil, unread
	case unread != nil:
		if err := untrusted.Interrupted(ctx); err != nil {
			return moduledoc.Module{}, nil, err
		}
	}
	return doc, unread, nil
}

// uploadedLink says a publisher whose archive holds a symbolic link why it is refused and what to do about it (Q-TF-122); every other
// error stays what it is. The shared readers of tar and zip name such an entry in one form, "entry "<name>" is a link".
func uploadedLink(err error) error {
	var e *errs.Error
	if !asErr(err, &e) {
		return err
	}
	said, _ := strings.CutPrefix(e.Detail, "entry ")
	name, bad := strconv.QuotedPrefix(said)
	if bad != nil || said[len(name):] != " is a link" {
		return err
	}
	return errs.E(errs.Unprocessable, CodeInvalidArchive, "The archive is refused: "+name+" is a symbolic link. Terraform and OpenTofu "+
		"create no link when they unpack an archive. Pack the files the links name (tar -h; zip without -y).", errs.WithCause(err))
}

// tarNames reads the names of a gzip-compressed tar archive; doc, when it is given, keeps the READMEs among the files that pass. opts are
// the reader's options: an upstream's archive passes a PAX global header over and may hold links (readRemoteArchive). A link is a name
// without content: it is never followed, and nothing is read of a README or a configuration file that is one.
func tarNames(ctx context.Context, r io.Reader, l untrusted.Limits, doc *moduledoc.Collector, opts ...untrusted.TarOption) ([]string, error) {
	t := untrusted.NewTarGz(ctx, r, l, opts...)
	defer t.Close()
	var out []string
	for {
		e, err := t.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		name, err := entryName(e.Name, e.Dir)
		if err != nil {
			return nil, err
		}
		switch {
		case e.Dir, e.Link:
		case doc != nil && doc.Wants(name):
			// A README passes the bounded reader whole, as every file does; its first bytes are kept (R-TF-022).
			if err := doc.Take(name, func(w io.Writer) error { _, err := t.Stream(w); return err }); err != nil {
				return nil, err
			}
		default:
			// Every byte passes the bounded reader: the ratio of the archive and the bound of the pass are checked, nothing is kept.
			if _, err := t.Stream(io.Discard); err != nil {
				return nil, err
			}
		}
		out = append(out, name)
	}
}

// entryName checks one name of an archive (R-TF-004): a relative name that stays inside the archive, without a backslash, a NUL or a
// control character, as go-getter would unpack it. The leading "./" that tar writes is dropped; a directory's trailing slash is too.
func entryName(raw string, dir bool) (string, error) {
	name := strings.TrimPrefix(raw, "./")
	if dir {
		name = strings.TrimSuffix(name, "/")
	}
	switch {
	case name == "" && dir:
		return "", nil // the root itself
	case name == "":
		return "", invalidArchive("An entry of the archive has no name.")
	case strings.HasPrefix(name, "/"):
		return "", invalidArchive("The entry " + quote(raw) + " has an absolute name.")
	case strings.ContainsAny(name, "\\\x00") || hasControl(name):
		return "", invalidArchive("The entry " + quote(raw) + " has a backslash or a control character in its name.")
	case len(name) >= 2 && name[1] == ':':
		return "", invalidArchive("The entry " + quote(raw) + " names a drive.")
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return "", invalidArchive("The entry " + quote(raw) + " leaves the archive (a \"..\" segment).")
		}
	}
	if path.Clean(name) != name {
		return "", invalidArchive("The entry " + quote(raw) + " has an empty or \".\" segment.")
	}
	return name, nil
}

func hasControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// hasRootConfig reports whether a configuration file lies at the root of the archive (Q-TF-6).
func hasRootConfig(names []string) bool {
	for _, n := range names {
		if !strings.Contains(n, "/") && isConfigFile(n) {
			return true
		}
	}
	return false
}

// archiveError keeps a bound crossed (413) and turns every other refusal of the readers into the format's 422 with the reader's rule. An
// error no reader typed is the source's and stays what it is.
func archiveError(err error) error {
	var e *errs.Error
	switch {
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return ioError(err)
	case untrusted.IsTooLarge(err):
		return err
	case asErr(err, &e) && (e.Code == CodeInvalidArchive || e.Code == CodeInvalidDocs):
		return err
	case asErr(err, &e) && e.Kind == errs.Unprocessable:
		// The reader's error stays the cause: a bound of Quader's it carries is found by a download (remote-curation.md R-CUR-034).
		return errs.E(errs.Unprocessable, CodeInvalidArchive, "The archive is refused: "+e.Detail, errs.WithCause(err))
	case asErr(err, &e):
		return err
	}
	return err
}

func quote(s string) string {
	if len(s) > 64 {
		s = s[:64] + "..."
	}
	return "\"" + strings.ToValidUTF8(s, "?") + "\""
}
