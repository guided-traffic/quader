package cargo

import (
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_REPO_048_ACratesIndexFileIsAlsoAskedWithHyphens: the shadowing check of a canonical name with _ reads and probes the index file
// of the name with every _ written -, the spelling crates.io holds a crate such as acme-core under; a name without _ has one spelling, and
// a path that is no index file none (R-CARGO-018, Q-CARGO-52). Microseconds, no data.
func TestR_REPO_048_ACratesIndexFileIsAlsoAskedWithHyphens(t *testing.T) {
	for doc, want := range map[string][]formats.Path{
		"ac/me/acme_core":        {{Path: "ac/me/acme-core"}},
		"wa/sm/wasm_bindgen_cli": {{Path: "wa/sm/wasm-bindgen-cli"}},
		"se/rd/serde":            nil,
		"3/l/log":                nil,
		FileConfig:               nil,
	} {
		if got := (remoteAdapter{}).DocumentSpellings(formats.Path{Path: doc}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", doc, got, want)
		}
	}
}
