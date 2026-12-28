// Package repodata writes and reads the repository metadata of RPM repositories (formats/rpm.md R-RPM-005, R-RPM-016, R-RPM-019,
// R-RPM-020): a package's entries of primary, filelists and other as createrepo_c renders them, each compressed into one zstd frame;
// the files a build concatenates of those frames; repomd.xml; the bounded readers of an upstream's repomd.xml and of its metadata
// files, streaming and element by element; and the merges of a virtual repository. It is a leaf: the format renders a package's
// entries at its upload, its data port's build concatenates them, the remote parses an upstream's primary and the virtual merges.
package repodata

import (
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
)

// The namespaces of the metadata files.
const (
	NSCommon    = "http://linux.duke.edu/metadata/common"
	NSRPM       = "http://linux.duke.edu/metadata/rpm"
	NSFilelists = "http://linux.duke.edu/metadata/filelists"
	NSOther     = "http://linux.duke.edu/metadata/other"
	NSRepo      = "http://linux.duke.edu/metadata/repo"
)

// Facts are what the entries need beyond the header: what the ingestion knows of the file and where the root lists it.
type Facts struct {
	// PkgID is the hex SHA-256 of the whole file (R-RPM-003).
	PkgID string
	// Size is the file's size in bytes.
	Size int64
	// FileTime is the file's time in seconds: the upload's time, where createrepo_c takes the file's modification time.
	FileTime int64
	// Href is the file's path below the root.
	Href string
}

// Render renders the entries of p, each a package element and a line feed, as createrepo_c 1.2.6 does, with its rules for what the metadata leave out: a requirement of
// rpmlib, of a file the package holds in primary or of what the package provides itself, a repeated requirement, and of libc.so.6
// only the highest; in primary only the files of /etc/, of a bin/ directory and /usr/lib/sendmail; the newest ten changelog entries,
// oldest first. A control character in a name, version, path or dependency is an *rpmfile.Error, as createrepo_c refuses the
// package; in a descriptive field it becomes U+FFFD; a string that is not UTF-8 is read as Latin-1.
//
// Each entry is written straight into its frame and never held uncompressed: escaped paths take up to five times the header's (Q-RPM-1750).
// What it writes, every reader of DefaultLimits reads: an entry past one of their bounds is an *rpmfile.Error too (Q-RPM-2900).
func Render(p *rpmfile.Package, f Facts) (Entries, error) {
	return render(p, f, DefaultLimits(), Primary, Filelists, Other)
}

// RenderDescribed renders the two entries Describe reads, as Render does: those of a package no index of Quader's lists.
func RenderDescribed(p *rpmfile.Package, f Facts) (Entries, error) {
	return render(p, f, DefaultLimits(), Primary, Other)
}

// render renders the entries of the kinds asked for.
func render(p *rpmfile.Package, f Facts, lim Limits, kinds ...Kind) (Entries, error) {
	if err := checkIdentifiers(p, f); err != nil {
		return Entries{}, err
	}
	deps := dependencies(p)
	for _, list := range deps {
		for d := range list.entries {
			for _, s := range []string{d.name, d.epoch, d.ver, d.rel} {
				if forbidden(s) {
					return Entries{}, &rpmfile.Error{Part: "header", Rule: "a dependency holds a control character"}
				}
			}
		}
	}
	epoch := strconv.FormatUint(uint64(p.Epoch), 10)
	enc, release := entryEncoder()
	defer release()
	var out Entries
	row := PackageRow{
		Name: p.Name, Arch: p.Arch, EVR: rpmver.EVR{Epoch: epoch, Version: p.Version, Release: p.Release},
		ChecksumType: "sha256", Checksum: f.PkgID, Location: f.Href,
	}
	out.Size.Kept = row.KeptBytes()
	for k, e := range []struct {
		frame *[]byte
		size  *int64
		write func(*xmlw)
	}{
		{&out.Primary, &out.Size.Primary, func(w *xmlw) { primary(w, p, f, epoch, deps) }},
		{&out.Filelists, &out.Size.Filelists, func(w *xmlw) { filelists(w, p, f, epoch) }},
		{&out.Other, &out.Size.Other, func(w *xmlw) { other(w, p, f, epoch) }},
	} {
		if !slices.Contains(kinds, Kind(k)) {
			continue
		}
		var err error
		if *e.frame, *e.size, err = frameOf(enc, Kind(k), lim.TokenBytes, lim.EntryBytes(), e.write); err != nil {
			return Entries{}, err
		}
	}
	return out, nil
}

func checkIdentifiers(p *rpmfile.Package, f Facts) error {
	for _, s := range []string{p.Name, p.Arch, p.Version, p.Release, p.SourceRPM, f.PkgID, f.Href} {
		if forbidden(s) {
			return &rpmfile.Error{Part: "header", Rule: "the name, version, release, arch or source holds a control character"}
		}
	}
	for _, file := range p.Files {
		if forbidden(file.Path) {
			return &rpmfile.Error{Part: "header", Rule: "a file name holds a control character"}
		}
	}
	return nil
}

func primary(w *xmlw, p *rpmfile.Package, f Facts, epoch string, deps []depList) {
	w.raw("<package type=\"rpm\">\n")
	w.text(1, "name", p.Name)
	w.text(1, "arch", p.Arch)
	w.empty(1, "version", "epoch", epoch, "ver", p.Version, "rel", p.Release)
	w.open(1, "checksum", "type", "sha256", "pkgid", "YES")
	w.esc(f.PkgID, false)
	w.raw("</checksum>\n")
	w.text(1, "summary", clean(p.Summary))
	w.text(1, "description", clean(p.Description))
	w.text(1, "packager", clean(p.Packager))
	w.text(1, "url", clean(p.URL))
	w.empty(1, "time", "file", itoa(f.FileTime), "build", itoa(p.BuildTime))
	w.empty(1, "size", "package", itoa(f.Size), "installed", utoa(p.InstalledSize), "archive", utoa(p.ArchiveSize))
	w.empty(1, "location", "href", f.Href)
	w.line(1, "<format>")
	w.text(2, "rpm:license", clean(p.License))
	w.text(2, "rpm:vendor", clean(p.Vendor))
	w.text(2, "rpm:group", clean(p.Group))
	w.text(2, "rpm:buildhost", clean(p.BuildHost))
	w.text(2, "rpm:sourcerpm", p.SourceRPM)
	w.empty(2, "rpm:header-range", "start", itoa(p.HeaderStart), "end", itoa(p.HeaderEnd))
	for _, list := range deps {
		writeDeps(w, list)
	}
	writeFiles(w, 2, p.Files, true)
	w.line(1, "</format>")
	w.raw("</package>\n")
}

func filelists(w *xmlw, p *rpmfile.Package, f Facts, epoch string) {
	w.open(0, "package", "pkgid", f.PkgID, "name", p.Name, "arch", p.Arch)
	w.raw("\n")
	w.empty(1, "version", "epoch", epoch, "ver", p.Version, "rel", p.Release)
	writeFiles(w, 1, p.Files, false)
	w.raw("</package>\n")
}

func other(w *xmlw, p *rpmfile.Package, f Facts, epoch string) {
	w.open(0, "package", "pkgid", f.PkgID, "name", p.Name, "arch", p.Arch)
	w.raw("\n")
	w.empty(1, "version", "epoch", epoch, "ver", p.Version, "rel", p.Release)
	for _, c := range changelog(p.Changelog) {
		w.open(1, "changelog", "author", c.Author, "date", itoa(c.Time))
		w.esc(c.Text, false)
		w.raw("</changelog>\n")
	}
	w.raw("</package>\n")
}

// changelog returns the entries oldest first, the author without trailing spaces, and a run of entries of one time made distinct
// as createrepo_c makes it: each newer entry of the run one second later than the one before it.
func changelog(entries []rpmfile.ChangelogEntry) []rpmfile.ChangelogEntry {
	out := make([]rpmfile.ChangelogEntry, len(entries))
	var last int64
	for i, e := range entries {
		author := clean(e.Author)
		if len(author) > 1 {
			author = author[:1] + strings.TrimRight(author[1:], " ")
		}
		out[i] = rpmfile.ChangelogEntry{Time: e.Time, Author: author, Text: clean(e.Text)}
		if e.Time != last {
			last = e.Time
			continue
		}
		t := e.Time
		for j := i - 1; j >= 0 && out[j].Time == t; j-- {
			out[j].Time++
			t++
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func writeFiles(w *xmlw, depth int, files []rpmfile.File, onlyPrimary bool) {
	for _, f := range files {
		if onlyPrimary && !primaryFile(f.Path) {
			continue
		}
		path := utf8ish(f.Path)
		switch {
		case f.Dir():
			w.open(depth, "file", "type", "dir")
		case f.Ghost():
			w.open(depth, "file", "type", "ghost")
		default:
			w.open(depth, "file")
		}
		w.esc(path, false)
		w.raw("</file>\n")
	}
}

// primaryFile is createrepo_c's rule of the files primary lists.
func primaryFile(path string) bool {
	return strings.HasPrefix(path, "/etc/") || path == "/usr/lib/sendmail" || strings.Contains(path, "bin/")
}

// forbidden reports a byte XML 1.0 cannot hold: a control character other than tab, line feed and carriage return, or U+FFFE and
// U+FFFF, which createrepo_c would write and every client's parser refuse.
func forbidden(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 && c != '\t' && c != '\n' && c != '\r' {
			return true
		}
	}
	return strings.Contains(s, "￾") || strings.Contains(s, "￿")
}

// clean is createrepo_c's treatment of a descriptive field: a forbidden character becomes U+FFFD, and a string that is not UTF-8 is
// read as Latin-1.
func clean(s string) string {
	if forbidden(s) {
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			if c := s[i]; c < 0x20 && c != '\t' && c != '\n' && c != '\r' {
				b.WriteString("�")
			} else {
				b.WriteByte(c)
			}
		}
		s = strings.NewReplacer("￾", "�", "￿", "�").Replace(b.String())
	}
	return utf8ish(s)
}

// utf8ish returns s when it is UTF-8 and otherwise reads it as Latin-1, dropping control characters and the bytes 0x80 to 0xBF, as
// createrepo_c's cr_latin1_to_utf8.
func utf8ish(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c < 0x80:
			if c >= 0x20 || c == '\t' || c == '\n' || c == '\r' {
				b.WriteByte(c)
			}
		case c >= 0xc0:
			b.WriteRune(rune(c))
		}
	}
	return b.String()
}

func itoa(n int64) string  { return strconv.FormatInt(n, 10) }
func utoa(n uint64) string { return strconv.FormatUint(n, 10) }

// xmlw writes the indented XML of one package element as libxml2 formats createrepo_c's nodes, into a buffer or into a frame. A write
// that fails is the writer's to keep: a bytes.Buffer has none, and frameOf asks its own.
type xmlw struct {
	out interface {
		io.Writer
		io.StringWriter
	}
	// element is the last element started: the one an entry's current token belongs to.
	element string
}

func (w *xmlw) raw(s string) { _, _ = w.out.WriteString(s) }

func (w *xmlw) indent(depth int) {
	for range depth {
		w.raw("  ")
	}
}

func (w *xmlw) line(depth int, s string) {
	w.indent(depth)
	w.raw(s)
	w.raw("\n")
}

func (w *xmlw) start(depth int, name string, attrs []string) {
	w.indent(depth)
	w.element = name
	w.raw("<")
	w.raw(name)
	for i := 0; i+1 < len(attrs); i += 2 {
		w.attr(attrs[i], attrs[i+1])
	}
}

func (w *xmlw) attr(name, value string) {
	w.raw(" ")
	w.raw(name)
	w.raw(`="`)
	w.esc(utf8ish(value), true)
	w.raw(`"`)
}

// open writes a start tag.
func (w *xmlw) open(depth int, name string, attrs ...string) {
	w.start(depth, name, attrs)
	w.raw(">")
}

// empty writes an element without content.
func (w *xmlw) empty(depth int, name string, attrs ...string) {
	w.start(depth, name, attrs)
	w.raw("/>\n")
}

// text writes an element with text content, empty or not, on one line.
func (w *xmlw) text(depth int, name, content string) {
	w.open(depth, name)
	w.esc(utf8ish(content), false)
	w.raw("</" + name + ">\n")
}

// esc writes s escaped as libxml2 escapes text, or an attribute's value when attr is set.
func (w *xmlw) esc(s string, attr bool) {
	from := 0
	for i := 0; i < len(s); i++ {
		var ref string
		switch c := s[i]; {
		case c == '&':
			ref = "&amp;"
		case c == '<':
			ref = "&lt;"
		case c == '>':
			ref = "&gt;"
		case c == '\r':
			ref = "&#13;"
		case attr && c == '"':
			ref = "&quot;"
		case attr && c == '\n':
			ref = "&#10;"
		case attr && c == '\t':
			ref = "&#9;"
		default:
			continue
		}
		if from < i {
			w.raw(s[from:i])
		}
		w.raw(ref)
		from = i + 1
	}
	w.raw(s[from:])
}
