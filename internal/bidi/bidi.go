// Package bidi names the bidirectional controls: the invisible characters that change the order in which a text is displayed
// (R-ARCH-005). "invoice<U+202E>fdp.exe" is displayed as "invoiceexe.pdf" and is a name that ends in ".exe". A name that a user or an
// upstream chooses and that Quader shows to others (a path, a display name, a token's description) is refused, or loses them where it
// cannot be refused, so that what a reader sees is the order of its bytes.
//
// The set is the explicit marks, embeddings, overrides and isolates of the Unicode bidirectional algorithm: U+061C, U+200E, U+200F,
// U+202A to U+202E and U+2066 to U+2069. The joiners U+200C and U+200D are not in it: emoji sequences and several scripts need them,
// and they move nothing. The package imports nothing (leaf layer).
package bidi

// Controls are the bidirectional controls, each once: what a statement of the database takes out of a text it compares.
const Controls = "\u061c\u200e\u200f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069"

// IsControl reports whether r is a bidirectional control.
func IsControl(r rune) bool {
	switch {
	case r == 0x061C, r == 0x200E, r == 0x200F:
		return true
	case r >= 0x202A && r <= 0x202E:
		return true
	case r >= 0x2066 && r <= 0x2069:
		return true
	}
	return false
}

// Contains reports whether s holds a bidirectional control.
func Contains(s string) bool {
	for _, r := range s {
		if IsControl(r) {
			return true
		}
	}
	return false
}

// Strip returns s without its bidirectional controls, s itself when it holds none.
func Strip(s string) string {
	if !Contains(s) {
		return s
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if !IsControl(r) {
			out = append(out, r)
		}
	}
	return string(out)
}
