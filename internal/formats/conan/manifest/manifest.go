// Package manifest reads conanmanifest.txt as Conan 2.35.0 writes and reads it (FileTreeManifest of conan/internal/model/manifest.py at
// the tag 2.35.0; formats/conan.md R-CONAN-012): the time in seconds on its first line, then one line "<path>: <md5>" per file of the
// revision, the archives and the manifest itself left out. A recipe revision in hash mode and every package revision is the MD5 of the
// manifest's summary: its lines sorted by path, each ended by a newline, the time left out.
//
//	1765284693                                          ─▶ the time, read and not kept
//	conandata.yml: 7388d3b9c983326938e00bcdaadb8533     ─┐
//	conanfile.py: 373b2b3b570caa67d7fcce21b9d484c1      ─┼▶ path → MD5 ─▶ sorted, "<path>: <md5>\n" each ─▶ MD5 = the revision
//	export_source/patches/…: 258ad7382f40ea59…          ─┘
//
// It is a leaf: it imports errs and the standard library only.
package manifest

import (
	"bytes"
	"crypto/md5" //nolint:gosec // Conan's revision is the MD5 of its manifest; Quader compares it, it trusts nothing to it
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// FileName is the manifest's name in a revision.
const FileName = "conanmanifest.txt"

// The bounds of a manifest (formats/conan.md R-CONAN-012, Q-CONAN-39): ConanCenter's package of boost/1.86.0 for Linux lists 15,858
// files in 1,311,716 bytes.
const (
	// MaxBytes bounds the manifest as it is sent.
	MaxBytes = 16 << 20
	// MaxLines bounds its lines, empty ones included.
	MaxLines = 100_000
)

// unlisted reports whether a path is one Conan never lists at the root of a revision: the manifest and the archives
// (FileTreeManifest.create pops them).
func unlisted(p string) bool {
	if p == FileName {
		return true
	}
	for _, a := range [...]string{"conan_export", "conan_sources", "conan_package"} {
		switch strings.TrimPrefix(p, a) {
		case ".tgz", ".txz", ".tzst":
			if strings.HasPrefix(p, a) {
				return true
			}
		}
	}
	return false
}

// Manifest is a parsed conanmanifest.txt: every path it lists with the MD5 it names, in lower-case hexadecimal.
type Manifest struct {
	sums  map[string]string
	paths []string
}

const (
	// lineBytes is the shortest line Parse keeps: a path of one byte, ": ", an MD5 and the line feed.
	lineBytes = 1 + 2 + 32 + 1
	// lineCost is what a line costs beside its text while the map and the list of the paths grow.
	lineCost = 250
)

// Cost is what a manifest of n bytes holds with its parse: its bytes as sent, the text the parse keeps, and as many lines as fit into it.
func Cost(n int64) int64 {
	n = min(n, MaxBytes)
	return 2*n + lineCost*min(n/lineBytes, MaxLines)
}

// Parse reads a manifest within [MaxBytes] and [MaxLines]. It refuses what Conan cannot have written or cannot read: a first line that
// is no integer, a line that is not "<path>: <md5>" with 32 lower-case hexadecimal digits, a path Conan's walk of a folder does not
// write (see [ValidPath]) or one of the files it never lists, and a path listed twice, which Conan's reader keeps the last of and
// Quader would have to pick. The error is 400 conan_invalid_manifest naming the line.
func Parse(data []byte) (*Manifest, error) {
	switch {
	case len(data) > MaxBytes:
		return nil, invalid("it is larger than %d bytes (16 MiB)", MaxBytes)
	case !utf8.Valid(data):
		return nil, invalid("it is not UTF-8")
	}
	// Counted before the text is taken apart: 16 MiB of line feeds would cost a slice header each (R-ARCH-028). The bound is Quader's own,
	// which a remote's failed download says (remote-curation.md R-CUR-034).
	if n := bytes.Count(data, []byte("\n")); n > MaxLines {
		return nil, refused(fmt.Sprintf("it has more than %d lines", MaxLines),
			errs.WithBound(errs.BoundUpstreamDocumentLines, MaxLines, int64(n)))
	}
	first, rest, _ := strings.Cut(string(data), "\n")
	if !timeLine(first) {
		return nil, invalid("its first line %q is not the time in seconds", cut(first))
	}
	m := &Manifest{sums: map[string]string{}}
	n := 1
	for line := range strings.SplitSeq(rest, "\n") {
		n++
		if line == "" {
			continue
		}
		at := strings.LastIndex(line, ": ")
		if at < 0 {
			return nil, invalid("line %d is not a path, \": \" and an MD5", n)
		}
		p, sum := line[:at], line[at+2:]
		switch {
		case !md5Hex(sum):
			return nil, invalid("line %d names %q with %q, which is no MD5 in lower-case hexadecimal", n, cut(p), cut(sum))
		case !ValidPath(p):
			return nil, invalid("line %d names the path %q, which Conan does not write", n, cut(p))
		case unlisted(p):
			return nil, invalid("line %d names %s, which Conan never lists", n, p)
		}
		if _, twice := m.sums[p]; twice {
			return nil, invalid("it names %q twice", cut(p))
		}
		m.sums[p] = sum
		m.paths = append(m.paths, p)
	}
	sort.Strings(m.paths)
	return m, nil
}

// ValidPath reports whether p is a path as Conan writes one into a manifest and an archive: relative, "/" between its segments, none
// empty, "." or "..", no "\" (Conan writes every "\" of a name as "/") and no NUL. A path of the archives is held to it too, so that a
// client's extraction, which Conan does without a filter, writes nothing outside its folder.
func ValidPath(p string) bool {
	if p == "" || strings.ContainsAny(p, "\\\x00") || !utf8.ValidString(p) {
		return false
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// Len is the number of files the manifest lists.
func (m *Manifest) Len() int { return len(m.paths) }

// Paths are the listed paths, sorted.
func (m *Manifest) Paths() []string { return m.paths }

// MD5 is the MD5 the manifest names for path, in lower-case hexadecimal.
func (m *Manifest) MD5(path string) (string, bool) {
	sum, ok := m.sums[path]
	return sum, ok
}

// SummaryHash is FileTreeManifest.summary_hash: the MD5 of the lines "<path>: <md5>" sorted by path, each ended by a newline. It is the
// recipe revision of a recipe in hash mode and the package revision of every binary.
func (m *Manifest) SummaryHash() string {
	h := md5.New() //nolint:gosec // Conan's own identity
	for _, p := range m.paths {
		h.Write([]byte(p + ": " + m.sums[p] + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CheckRecipeRevision checks a recipe revision against the manifest: 32 hexadecimal digits must be its summary hash; 40 are the commit
// of a recipe exported in scm mode, which Quader cannot check and takes as written (H-4340). The error is 400 conan_revision_mismatch.
func (m *Manifest) CheckRecipeRevision(rrev string) error {
	switch {
	case len(rrev) == 40 && hexDigits(rrev):
		return nil
	case len(rrev) == 32 && hexDigits(rrev):
		return m.check("revision", rrev)
	}
	return mismatch("%q is not a recipe revision: 32 hexadecimal digits, or 40 for a recipe exported in scm mode.", cut(rrev))
}

// CheckPackageRevision checks a package revision against the manifest: always its summary hash, as Conan computes it. The error is 400
// conan_revision_mismatch.
func (m *Manifest) CheckPackageRevision(prev string) error {
	if len(prev) != 32 || !hexDigits(prev) {
		return mismatch("%q is not a package revision: 32 hexadecimal digits.", cut(prev))
	}
	return m.check("package revision", prev)
}

func (m *Manifest) check(what, rev string) error {
	if got := m.SummaryHash(); got != rev {
		return mismatch("The %s %s is not the hash of its manifest, %s.", what, rev, got)
	}
	return nil
}

// timeLine is what Python's int() reads of Conan's first line: digits with an optional sign and single underscores between digits,
// spaces around them.
func timeLine(s string) bool {
	s = strings.Trim(s, " \t\r\f\v")
	if s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	if s == "" || len(s) > 64 {
		return false
	}
	prev := byte('_')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' && prev == '_' || c != '_' && (c < '0' || c > '9') {
			return false
		}
		prev = c
	}
	return prev != '_'
}

func md5Hex(s string) bool { return len(s) == 32 && hexDigits(s) }

func hexDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func invalid(format string, a ...any) *errs.Error { return refused(fmt.Sprintf(format, a...)) }

func refused(why string, opts ...errs.Option) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeConanInvalidManifest, "The manifest is not one Conan writes: "+why+".", opts...)
}

func mismatch(format string, a ...any) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeConanRevisionMismatch, fmt.Sprintf(format, a...))
}

// cut shortens a string of the manifest to a length an error detail can repeat, at a rune's start.
func cut(s string) string {
	if len(s) <= 120 {
		return s
	}
	i := 120
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i] + "…"
}
