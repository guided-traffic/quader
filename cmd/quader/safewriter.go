package main

import (
	"fmt"
	"io"
	"sync"
	"unicode/utf8"
)

// safeWriter is what an administration or backup command writes to in place of the terminal (Q-ARCH-2670): it shows as visible text
// every character a terminal would take for a command, whoever wrote the text and through whichever print or error it came. Newline,
// tab and all other text pass unchanged. A replaced character becomes \uXXXX, which inside a JSON string is the same character, so a
// --json document keeps its values; a byte that is not UTF-8 becomes \xNN. It cannot tell a line feed in a foreign name from the end
// of a line: internal/termtext does, where the name is printed.
type safeWriter struct {
	mu   sync.Mutex // a command's logger and its progress lines write side by side
	w    io.Writer
	rest []byte // the first bytes of a character whose other bytes come with the next write
}

func (s *safeWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	in := append(s.rest, p...)
	out := make([]byte, 0, len(in))
	for len(in) > 0 && utf8.FullRune(in) {
		r, n := utf8.DecodeRune(in)
		switch {
		case r == utf8.RuneError && n == 1:
			out = fmt.Appendf(out, `\x%02x`, in[0])
		case terminalControl(r):
			out = fmt.Appendf(out, `\u%04x`, r)
		default:
			out = append(out, in[:n]...)
		}
		in = in[n:]
	}
	s.rest = append([]byte(nil), in...)
	if len(out) > 0 {
		if _, err := s.w.Write(out); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// flush writes the bytes of a character that never became whole.
func (s *safeWriter) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.rest {
		_, _ = fmt.Fprintf(s.w, `\x%02x`, b)
	}
	s.rest = nil
}

// terminalControl reports whether r is a C0 control but newline and tab, DEL, a C1 control, or a bidirectional embedding, override or
// isolate.
func terminalControl(r rune) bool {
	return r < 0x20 && r != '\n' && r != '\t' || r >= 0x7f && r <= 0x9f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}
