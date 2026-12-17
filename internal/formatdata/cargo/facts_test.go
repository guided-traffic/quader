package cargo

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/dependents"
)

// TestR_CARGO_024_TheExtractorReadsTheRequirementsOfALine: a line's normal and build dependencies are rows by the canonical name of their
// package, a renamed one by its package and a target's like any other; a dev dependency and one of another registry are none.
func TestR_CARGO_024_TheExtractorReadsTheRequirementsOfALine(t *testing.T) {
	line := []byte(`{"name":"acme","vers":"1.0.0","cksum":"00","features":{},"yanked":false,"deps":[` +
		`{"name":"serde","req":"^1.0","features":[],"optional":false,"default_features":true,"target":null,"kind":"normal"},` +
		`{"name":"json","package":"Serde-Json","req":"^1.0.100","features":[],"optional":true,"default_features":true,"target":null,"kind":null},` +
		`{"name":"winapi","req":"~0.3","features":[],"optional":false,"default_features":true,"target":"cfg(windows)","kind":"normal"},` +
		`{"name":"cc","req":">=1, <1.5","features":[],"optional":false,"default_features":true,"target":null,"kind":"build"},` +
		`{"name":"proptest","req":"^1","features":[],"optional":false,"default_features":true,"target":null,"kind":"dev"},` +
		`{"name":"inhouse","req":"^2","features":[],"optional":false,"default_features":true,"target":null,"kind":"normal",` +
		`"registry":"https://cargo.example.test/index"},` +
		`{"name":"log","req":"^0.4","features":[],"optional":false,"default_features":true,"target":null,"kind":"normal",` +
		`"registry":"sparse+https://index.crates.io/"}]}`)
	got := Dependencies(line)
	want := []dependents.Dependency{
		{Name: "serde", Kind: "normal", Range: "^1.0"},
		{Name: "serde_json", Kind: "normal", Range: "^1.0.100"},
		{Name: "winapi", Kind: "normal", Range: "~0.3"},
		{Name: "cc", Kind: "build", Range: ">=1, <1.5"},
		{Name: "log", Kind: "normal", Range: "^0.4"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Dependencies = %+v, want %+v", got, want)
	}
	if got := Dependencies([]byte(`{"name":`)); got != nil {
		t.Errorf("a line that does not read names %+v", got)
	}
}
