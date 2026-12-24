package runtimes

import (
	"slices"
	"strings"
	"testing"
)

// TestR_ARCH_028_TheTextOfADeclaredRuntimeIsCleaned: U+0000 and bytes that are no UTF-8, which the table's text columns refuse, become
// U+FFFD before a declaration is measured and compared: two that clean to one row are one, and one over the table's characters is none.
// Unit, bytes, microseconds.
func TestR_ARCH_028_TheTextOfADeclaredRuntimeIsCleaned(t *testing.T) {
	got := clean([]Need{
		{Product: "python", Declared: " >=3.8\x00 "},
		{Product: "python", Declared: ">=3.8\xff"},
		{Product: "python", Declared: ">=3.9"},
		{Product: "python", Declared: strings.Repeat("\x00", maxDeclared)},
		{Product: "python", Declared: strings.Repeat("\x00", maxDeclared+1)},
		{Product: "", Declared: ">=3.8"},
	})
	want := []Need{
		{Product: "python", Declared: ">=3.8\uFFFD"},
		{Product: "python", Declared: ">=3.9"},
		{Product: "python", Declared: strings.Repeat("\uFFFD", maxDeclared)},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("clean = %q\nwant    %q", got, want)
	}
}
