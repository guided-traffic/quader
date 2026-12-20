// Package conaninfo reads a binary's conaninfo.txt as Conan 2.35.0 writes and reads it (ConanInfo.dumps and load_binary_info of
// conan/internal/model/info.py, TextINIParse of conan/internal/util/config_parser.py at the tag 2.35.0; formats/conan.md R-CONAN-012,
// R-CONAN-026): sections "[name]" of lines, the settings and options as "key=value", the requirements as references. The package ID is the
// SHA-1 of the file, as Conan computes it from the text it writes.
//
//	[settings]                ─┐
//	arch=x86_64                │  sections, each "key=value" lines ─▶ Values
//	os=Linux                   │  or other lines ───────────────────▶ Lines
//	[options]                  │
//	shared=False               │
//	[requires]                 │
//	tiny/1.0.0#d78e…:da39…    ─┘
//	the whole file ─▶ SHA-1 ─▶ the package ID
//
// It is a leaf: it imports errs and the standard library only.
package conaninfo

import (
	"crypto/sha1" //nolint:gosec // Conan's package ID is the SHA-1 of conaninfo.txt; Quader compares it, it trusts nothing to it
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// FileName is the file's name in a package revision.
const FileName = "conaninfo.txt"

// MaxBytes bounds a conaninfo.txt: ConanCenter's of boost/1.86.0 for Linux is 1,499 bytes; a binary of hundreds of requirements a few
// tens of kilobytes (formats/conan.md Q-CONAN-39).
const MaxBytes = 1 << 20

// Section is one section of the file: its name and its lines, stripped, without empty lines and comments.
type Section struct {
	Name  string
	Lines []string
}

// KV is one "key=value" line of a section, both stripped.
type KV struct {
	Key, Value string
}

// Info is a parsed conaninfo.txt: its sections in the file's order.
type Info struct {
	Sections []Section
}

// Parse reads a conaninfo.txt as TextINIParse reads it: lines split as Python's splitlines splits them and stripped, empty lines and
// lines starting with "#" left out, a section opened by a line that starts with "[name]" (2 to 50 of a-z and _; the rest of the line is
// not read), every other line belonging to the section before it. It refuses what Conan refuses to read: a line starting with "[" that
// opens no section, a section twice, a line before the first section; and a file of more than [MaxBytes] or not UTF-8. The error is
// 400 conan_invalid_conaninfo naming the line.
func Parse(data []byte) (Info, error) {
	switch {
	case len(data) > MaxBytes:
		return Info{}, invalid("it is larger than %d bytes (1 MiB)", MaxBytes)
	case !utf8.Valid(data):
		return Info{}, invalid("it is not UTF-8")
	}
	var info Info
	seen := map[string]bool{}
	for _, line := range splitLines(string(data)) {
		line = strings.TrimFunc(line, isSpace)
		switch {
		case line == "" || line[0] == '#':
			continue
		case line[0] == '[':
			name, ok := sectionName(line)
			switch {
			case !ok:
				return Info{}, invalid("the line %q opens no section", cut(line))
			case seen[name]:
				return Info{}, invalid("the section [%s] stands twice", name)
			}
			seen[name] = true
			info.Sections = append(info.Sections, Section{Name: name})
		case len(info.Sections) == 0:
			return Info{}, invalid("the line %q stands before the first section", cut(line))
		default:
			s := &info.Sections[len(info.Sections)-1]
			s.Lines = append(s.Lines, line)
		}
	}
	return info, nil
}

// Section is the section of that name.
func (i Info) Section(name string) (Section, bool) {
	for _, s := range i.Sections {
		if s.Name == name {
			return s, true
		}
	}
	return Section{}, false
}

// Values are the lines of a section as load_binary_info reads them when every line holds "=": the key and the value of each, stripped,
// in the order a key first appears and with the value it last has. nil for a section of which a line holds no "=" (the requirements) and
// for one the file does not have.
func (i Info) Values(name string) []KV {
	s, ok := i.Section(name)
	if !ok {
		return nil
	}
	kvs := make([]KV, 0, len(s.Lines))
	at := map[string]int{}
	for _, line := range s.Lines {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil
		}
		k, v = strings.TrimFunc(k, isSpace), strings.TrimFunc(v, isSpace)
		if j, dup := at[k]; dup {
			kvs[j].Value = v
			continue
		}
		at[k] = len(kvs)
		kvs = append(kvs, KV{Key: k, Value: v})
	}
	return kvs
}

// Value is the value of key in a section of "key=value" lines, "" where it has none.
func (i Info) Value(section, key string) string {
	for _, kv := range i.Values(section) {
		if kv.Key == key {
			return kv.Value
		}
	}
	return ""
}

// Settings are the binary's settings (os, arch, compiler, compiler.version, build_type, …).
func (i Info) Settings() []KV { return i.Values("settings") }

// Options are the binary's options.
func (i Info) Options() []KV { return i.Values("options") }

// Requires are the lines of the section requires: a reference each, in the form the recipe's package ID mode wrote.
func (i Info) Requires() []string {
	s, _ := i.Section("requires")
	return s.Lines
}

// PackageID is the SHA-1 of the file in lower-case hexadecimal: the package ID of the binary it describes.
func PackageID(data []byte) string {
	sum := sha1.Sum(data) //nolint:gosec // Conan's own identity
	return hex.EncodeToString(sum[:])
}

// CheckPackageID checks that data is the conaninfo.txt of the binary pkgid. The error is 400 conan_revision_mismatch.
func CheckPackageID(data []byte, pkgid string) error {
	if got := PackageID(data); got != pkgid {
		return errs.E(errs.Invalid, errs.CodeConanRevisionMismatch,
			fmt.Sprintf("conaninfo.txt is not the binary %s: its SHA-1 is %s.", cut(pkgid), got))
	}
	return nil
}

// sectionName is the match of ^\[([a-z_]{2,50})] at the line's start.
func sectionName(line string) (string, bool) {
	end := strings.IndexByte(line, ']')
	if end < 3 || end > 51 {
		return "", false
	}
	name := line[1:end]
	for i := 0; i < len(name); i++ {
		if c := name[i]; c != '_' && (c < 'a' || c > 'z') {
			return "", false
		}
	}
	return name, true
}

// splitLines splits as Python's str.splitlines: at \n, \r\n, \r, \v, \f, \x1c, \x1d, \x1e, \x85, \u2028 and \u2029.
func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '\r':
			lines = append(lines, s[start:i])
			if strings.HasPrefix(s[i+1:], "\n") {
				n++
			}
			start = i + n
		case '\n', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
			lines = append(lines, s[start:i])
			start = i + n
		}
		i += n
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// isSpace is Python's str.isspace of one character: Unicode's white space and the separators \x1c to \x1f.
func isSpace(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' }

func invalid(format string, a ...any) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeConanInvalidConaninfo, "conaninfo.txt is not one Conan reads: "+fmt.Sprintf(format, a...)+".")
}

// cut shortens a string of the file to a length an error detail can repeat, at a rune's start.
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
