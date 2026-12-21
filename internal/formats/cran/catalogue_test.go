package cran

import (
	"slices"
	"testing"
)

// The search's names (formats/cran.md R-CRAN-019): the name the text spells first, ignoring case, then by name, as CRAN's 13 names that
// hold "ggplot" [V-live 2026-12-21] come.
func TestR_CRAN_019_SearchNamesTheSpelledNameFirst(t *testing.T) {
	names := []string{"qtl2ggplot", "ggplot2", "RcmdrPlugin.KMggplot2", "ggplotify", "add2ggplot"}
	rankNames(names, "ggplot2")
	if want := []string{"ggplot2", "RcmdrPlugin.KMggplot2", "add2ggplot", "ggplotify", "qtl2ggplot"}; !slices.Equal(names, want) {
		t.Errorf("rankNames(ggplot2) = %v, want %v", names, want)
	}
	rankNames(names, "ggplot")
	if want := []string{"RcmdrPlugin.KMggplot2", "add2ggplot", "ggplot2", "ggplotify", "qtl2ggplot"}; !slices.Equal(names, want) {
		t.Errorf("rankNames(ggplot) = %v, want %v", names, want)
	}
}
