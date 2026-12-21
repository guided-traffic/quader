package cran

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/dependents"
)

// TestR_CRAN_025_TheDependenciesAreThePackagesOfTheFiveFields: the rows of a version's dependencies are the packages its files' Depends,
// Imports, LinkingTo, Suggests and Enhances name, each kind's name once with the conditions of all its entries; R itself, the base
// packages R ships and a field R refuses are no row, and a binary's DESCRIPTION adds what it names. Strings only, microseconds.
func TestR_CRAN_025_TheDependenciesAreThePackagesOfTheFiveFields(t *testing.T) {
	desc := func(pairs ...[2]string) []byte {
		b, err := json.Marshal(pairs)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	source := desc(
		[2]string{"Package", "acmeplot"}, [2]string{"Version", "1.0-2"},
		[2]string{"Depends", "R (>= 4.1), methods, acmehello (>= 1.2)"},
		[2]string{"Imports", "Rcpp (>= 1.0.7),\n    Rcpp (< 2.0), stats, jsonlite"},
		[2]string{"LinkingTo", "Rcpp"},
		[2]string{"Suggests", "testthat (>> 3.0)"},
		[2]string{"Enhances", "acmeextra"},
	)
	binary := desc([2]string{"Package", "acmeplot"}, [2]string{"Imports", "Rcpp (>= 1.0.7), Rcpp (< 2.0), stats, jsonlite, curl"})
	want := []dependents.Dependency{
		{Name: "acmehello", Kind: "Depends", Range: ">= 1.2"},
		{Name: "Rcpp", Kind: "Imports", Range: ">= 1.0.7, < 2.0"},
		{Name: "jsonlite", Kind: "Imports"},
		{Name: "Rcpp", Kind: "LinkingTo"},
		{Name: "acmeextra", Kind: "Enhances"},
		{Name: "Rcpp", Kind: "Imports", Range: ">= 1.0.7, < 2.0"},
		{Name: "jsonlite", Kind: "Imports"},
		{Name: "curl", Kind: "Imports"},
	}
	if got := Dependencies([][]byte{source, binary}); !slices.Equal(got, want) {
		t.Errorf("dependencies\n%+v, want\n%+v", got, want)
	}
	if got := Dependencies([][]byte{[]byte("not json")}); got != nil {
		t.Errorf("a DESCRIPTION that does not read names %+v", got)
	}
}
