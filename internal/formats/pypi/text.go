package pypi

import (
	"strconv"
	"strings"
)

// quote writes a string a client sent as a Go string literal, so a detail shows its control characters escaped.
func quote(s string) string { return strconv.Quote(s) }

// clip keeps a value a client sent to 80 bytes in a detail.
func clip(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
