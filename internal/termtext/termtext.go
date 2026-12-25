// Package termtext shows a text Quader did not write in a command's plain output (R-ARCH-001, Q-BAK-900): the name of an object in a bucket, a
// field of a backup's manifest, what a source registry says of a package. Such a text can hold a line feed, with which it would forge a
// line of the output, or characters a terminal takes for a command. The package imports only the standard library (leaf layer).
package termtext

import (
	"strconv"
	"unicode"
	"unicode/utf8"
)

// Quote returns s as it is when it is valid UTF-8 and every character of it is printable (unicode.IsPrint: letters, marks, numbers,
// punctuation, symbols and the space), and as a quoted Go string otherwise, so that it stays on one line and its real characters can
// be read. An ordinary name looks as it did.
func Quote(s string) string {
	if !utf8.ValidString(s) {
		return strconv.Quote(s)
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return strconv.Quote(s)
		}
	}
	return s
}
