package view

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestR_API_029_AListCarriesAShortDescription: a description of 2,000 characters is listed with 500, the last an ellipsis, cut at a
// character's boundary; one of 500 characters and none stay as they are. In memory, microseconds.
func TestR_API_029_AListCarriesAShortDescription(t *testing.T) {
	long, whole := strings.Repeat("é", 2000), strings.Repeat("é", 500)
	pkgs := []Package{{Description: &long}, {Description: &whole}, {}}
	got := listed(pkgs)
	if s := *got[0].Description; !utf8.ValidString(s) || s != strings.Repeat("é", 499)+"…" {
		t.Errorf("2,000 characters are listed as %d: %.40q…", utf8.RuneCountInString(s), s)
	}
	if *got[1].Description != whole || got[2].Description != nil {
		t.Errorf("500 characters and none: %v, %v", got[1].Description, got[2].Description)
	}
	if utf8.RuneCountInString(long) != 2000 {
		t.Error("the text the package's own read answers was cut")
	}
}
