package repodata

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
)

// entryWriter counts an entry while it is written, as guard counts it when a root's file is read: a token is the run from one '<' to the
// next, and every '<' of an entry is markup, since esc writes none. Past a bound it keeps the refusal and writes nothing more.
type entryWriter struct {
	out *bufio.Writer
	// of is the writer above, which knows the element being written.
	of         *xmlw
	kind       Kind
	token, max int
	run, n     int
	err        error
}

func (e *entryWriter) WriteString(s string) (int, error) {
	if !countEntry(e, s, strings.IndexByte) {
		return 0, e.err
	}
	return e.out.WriteString(s)
}

func (e *entryWriter) Write(b []byte) (int, error) {
	if !countEntry(e, b, bytes.IndexByte) {
		return 0, e.err
	}
	return e.out.Write(b)
}

// countEntry counts p and reports whether the entry is still within its bounds.
func countEntry[T string | []byte](e *entryWriter, p T, index func(T, byte) int) bool {
	if e.err != nil {
		return false
	}
	for rest := p; len(rest) > 0; {
		// The token's part of rest: up to the next '<', or a '<' of its own with what follows it.
		n := index(rest[1:], '<') + 1
		if n == 0 {
			n = len(rest)
		}
		if rest[0] == '<' {
			e.run = 0
		}
		if e.run += n; e.run > e.token {
			e.err = &rpmfile.Error{Part: "header", Rule: fmt.Sprintf(
				`%s takes more than %d bytes in the repository's metadata, where a character such as "&" or "<" is written as four to six bytes`,
				partOf(e.of.element), e.token)}
			return false
		}
		rest = rest[n:]
	}
	if e.n += len(p); e.n > e.max {
		rule := fmt.Sprintf("the package's entry in the list of %s takes more than %d bytes in the repository's metadata",
			[...]string{"packages", "files", "changes"}[e.kind], e.max)
		if e.kind == Primary {
			rule += ": its dependencies and its files below /etc/ and bin/"
		}
		e.err = &rpmfile.Error{Part: "header", Rule: rule}
		return false
	}
	return true
}

// partOf names what of the package an element of an entry holds, for its publisher.
func partOf(element string) string {
	switch element {
	case "url":
		return "the URL"
	case "rpm:license":
		return "the license"
	case "rpm:vendor":
		return "the vendor"
	case "rpm:group":
		return "the group"
	case "rpm:buildhost":
		return "the build host"
	case "rpm:sourcerpm":
		return "the source package's name"
	case "rpm:entry":
		return "a dependency"
	case "file":
		return "a file name"
	case "changelog":
		return "a changelog entry with its author"
	}
	return "the " + element
}
