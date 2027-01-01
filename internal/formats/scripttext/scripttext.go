// Package scripttext holds the one set of rules for the scripts a package file carries, which run on the machine that installs the package
// or builds with it (api-and-ui.md R-UI-221): which text is kept, how it is decoded, what is left out of it and counted. A format hands
// it each script it finds in its package file; what comes back is what the host stores and a page shows. The text is untrusted: it is
// kept to be shown as text and never run.
package scripttext

import (
	"bytes"
	"cmp"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/bidi"
)

// Max is the longest script whose text is kept, in bytes. In a sample of 59 Debian packages of a public mirror, those most likely to
// carry long scripts, counted on 2026-12-26, the longest of 241 scripts has 53,743 bytes. A script above the bound is named with its size
// and never cut: one cut in the middle reads as if it ended there.
const Max = 128 << 10

// The bounds of what is stored of one package file: the scripts, and the bytes of a script's name and of its interpreter.
const (
	MaxScripts     = 64
	MaxName        = 128
	MaxInterpreter = 256
)

// MaxTexts bounds the kept texts of one package file together, in bytes of the text as it is kept: what one answer of the API carries. Of
// 563 installed packages of Fedora 45, AlmaLinux 10, CentOS Stream 10 and Rocky Linux 9, counted on 2026-12-29, the scripts of one take
// 258,243 bytes and those of every other at most 7,010; the most scripts one has are 16.
const MaxTexts = 512 << 10

// The kinds of a script.
const (
	// Text is a regular file of at most [Max] bytes without a NUL byte: its text is kept.
	Text = "text"
	// TooLarge is a regular file of more than [Max] bytes, Binary one with a NUL byte, NotFile an entry that is no regular file: each is
	// named and has no text.
	TooLarge = "too_large"
	Binary   = "binary"
	NotFile  = "not_file"
	// Awaited, NotRead and Missing are of a format whose package names its scripts apart from where their texts are: one named whose text no
	// job has read yet, one a job could not read within its bounds, and one the package names and does not hold. Each has no text, and its
	// name is known all the same.
	Awaited = "pending"
	NotRead = "unread"
	Missing = "missing"
)

// The states of the reading of a package file's scripts.
const (
	// Pending is a file whose scripts nothing has read yet.
	Pending = "pending"
	// Read is a file whose scripts are known, none among them.
	Read = "read"
	// Unread is a file whose scripts could not be read: nothing is known of them, and none is not the answer.
	Unread = "unread"
)

// Script is one script of a package file.
type Script struct {
	// Name is the format's name of the script, Interpreter the program the package names to run it, empty where the format has none
	// beside the text, Kind one of the kinds above and Size the size the package file declares.
	Name, Interpreter, Kind string
	Size                    int64
	// Text is the script of the kind [Text] as a page shows it, with Lines lines; Bidi and Controls count the bidirectional controls and
	// the other control characters that were left out of it, of the name and of the interpreter.
	Text                  string
	Lines, Bidi, Controls int
	// Rewritten says that the package asks the program that installs it to change the text before it runs it: what runs is then not yet
	// what Text says.
	Rewritten bool
}

// Of reads one script: regular says that the entry is a regular file, size is what the package file declares, and content is read only
// for a script whose text may be kept, never past [Max].
func Of(name string, regular bool, size int64, content io.Reader) (Script, error) {
	s := Script{Name: name, Size: max(size, 0)}
	if !regular {
		s.Kind = NotFile
		return s, nil
	}
	if size > Max {
		s.Kind = TooLarge
		return s, nil
	}
	b, err := io.ReadAll(io.LimitReader(content, Max+1))
	switch {
	case err != nil:
		return s, err
	case len(b) > Max:
		s.Kind, s.Size = TooLarge, max(s.Size, int64(len(b)))
		return s, nil
	case bytes.IndexByte(b, 0) >= 0:
		s.Kind = Binary
		return s, nil
	}
	s.Kind = Text
	s.Text, s.Bidi, s.Controls = Shown(b)
	s.Lines = strings.Count(s.Text, "\n")
	if s.Text != "" && !strings.HasSuffix(s.Text, "\n") {
		s.Lines++
	}
	return s, nil
}

// Shown is a package's own text as a page shows it, a script or a file of its documentation, in the order of its bytes: a line that is not
// UTF-8 is read as ISO-8859-1, CR LF is a line feed, and the bidirectional controls and the other control characters but the tab and the
// line feed are left out and counted.
func Shown(b []byte) (out string, bidirectional, controls int) {
	return without(strings.ReplaceAll(Decode(b), "\r\n", "\n"), "\t\n")
}

// Label is a package's own string as one line of a page, such as the name of a script or the path of a file it installs: decoded as a text
// is, without the bidirectional controls and without any other control character, both counted.
func Label(s string) (out string, bidirectional, controls int) { return without(Decode([]byte(s)), "") }

// without leaves the bidirectional controls and the other control characters but those of keep out of s and counts them.
func without(s, keep string) (out string, bidirectional, controls int) {
	out = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(keep, r):
			return r
		case bidi.IsControl(r):
			bidirectional++
			return -1
		case IsControl(r):
			controls++
			return -1
		}
		return r
	}, s)
	return out, bidirectional, controls
}

// Kept are the scripts of one package file as the host stores them: the name and the interpreter of each as a [Label], what was left out
// of them counted with what was left out of the text. fits is false for a file of more than [MaxScripts] scripts, with texts of more than
// [MaxTexts] bytes together, or with a script that has no name or whose name or interpreter is over its bound: a part of them would read
// as if it were all, so the file counts as unread.
func Kept(in []Script) (out []Script, fits bool) {
	if len(in) > MaxScripts {
		return nil, false
	}
	out = make([]Script, 0, len(in))
	texts := 0
	for _, x := range in {
		for _, label := range []*string{&x.Name, &x.Interpreter} {
			shown, bidirectional, controls := Label(*label)
			*label, x.Bidi, x.Controls = shown, x.Bidi+bidirectional, x.Controls+controls
		}
		texts += len(x.Text)
		if x.Name == "" || len(x.Name) > MaxName || len(x.Interpreter) > MaxInterpreter || texts > MaxTexts {
			return nil, false
		}
		out = append(out, x)
	}
	return out, true
}

// IsControl reports whether r is a control character: C0, DEL or C1.
func IsControl(r rune) bool { return r < 0x20 || r >= 0x7F && r < 0xA0 }

// Decode reads b as text: a line that is valid UTF-8 stays as it is, any other is read as ISO-8859-1, the encoding of older packages, so
// a mixed file keeps its UTF-8 lines. Another legacy encoding shows wrong letters, not U+FFFD.
func Decode(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	sb.Grow(len(b) + len(b)/8)
	for line := range bytes.Lines(b) {
		if utf8.Valid(line) {
			sb.Write(line)
			continue
		}
		for _, c := range line {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// Names are the names of the scripts of several files, each once, in the order given, which ranks a name by its first word (an RPM trigger's
// name says what it watches after it); names of one rank stand by their bytes, and so do those outside the order, which follow.
func Names(order []string, files ...[]string) []string {
	out := slices.Concat(files...)
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(order, a), rank(order, b)), strings.Compare(a, b))
	})
	return slices.Compact(out)
}

// Watches stands between the name of a script that runs for other packages or files and what it watches, as an RPM spec file writes it:
// "%triggerin -- glibc".
const Watches = " -- "

// cut ends a list of watched names that is longer than its bound.
const cut = "…"

// Watch adds the name of a watched package or folder to a list of at most limit bytes; a longer list ends in "…" and takes no further
// name, so that a list of any length costs no more than its bound.
func Watch(list, name string, limit int) string {
	if strings.HasSuffix(list, cut) {
		return list
	}
	if list != "" {
		list += ", "
	}
	if list += Decode([]byte(name)); len(list) <= limit {
		return list
	}
	end := limit - len(cut)
	for !utf8.RuneStart(list[end]) {
		end--
	}
	return list[:end] + cut
}

// Kind is a script's name without what it watches: "%triggerin -- glibc" is "%triggerin".
func Kind(name string) string {
	kind, _, _ := strings.Cut(name, Watches)
	return kind
}

// Once are the names as as writes them, each where it stands first.
func Once(names []string, as func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		if n = as(n); !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// Labels are the labels of a version's package files (formats.ScriptCarrier), by path: each the word that names the file (its architecture),
// with the file's folder behind it where two files have the same.
func Labels(words map[string]string) map[string]string {
	count := map[string]int{}
	for _, w := range words {
		count[w]++
	}
	out := make(map[string]string, len(words))
	for p, w := range words {
		if out[p] = w; count[w] > 1 {
			out[p] += " (" + path.Dir("/"+p) + ")"
		}
	}
	return out
}

func rank(order []string, name string) int {
	first, _, _ := strings.Cut(name, " ")
	if i := slices.Index(order, first); i >= 0 {
		return i
	}
	return len(order)
}
