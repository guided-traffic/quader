package f

import (
	"bytes"
	"strings"
)

const paragraph = "\n\n"

// Lines, Paragraphs and Kept take a whole text apart.
func Lines(doc string) []string { return strings.Split(doc, "\n") }

// Paragraphs splits at a constant of another name.
func Paragraphs(doc []byte) [][]byte { return bytes.SplitAfter(doc, []byte(paragraph)) }

// Kept needs the slice.
func Kept(doc string) []string { return strings.Split(doc, "\r\n") }

// Fine counts, walks, or splits at what is no line's end.
func Fine(doc, sep string) int {
	n := len(strings.Split(doc, "/")) + len(strings.Split(doc, sep)) + len(strings.SplitN(doc, "\n", 2))
	for range strings.SplitSeq(doc, "\n") {
		n++
	}
	return n
}
