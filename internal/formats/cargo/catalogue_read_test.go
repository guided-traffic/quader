package cargo

import (
	"testing"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_CUR_029_ACargoLookupReadsCargoAddCargoTomlAndTheCratesPage: what crates.io, docs.rs and a README show to copy reads as the crate
// and the version it pins; a text of no crate's name is the shape error.
func TestR_CUR_029_ACargoLookupReadsCargoAddCargoTomlAndTheCratesPage(t *testing.T) {
	for _, c := range []struct{ in, name, version string }{
		{"serde", "serde", ""},
		{"serde@1.0.200", "serde", "1.0.200"},
		{"cargo add serde --features derive", "serde", ""},
		{"cargo add serde@1.0.200", "serde", "1.0.200"},
		{"cargo install ripgrep --version 14.1.1", "ripgrep", "14.1.1"},
		{`serde = "1.0.217"`, "serde", "1.0.217"},
		{`serde = { version = "1.0", features = ["derive"] }`, "serde", "1.0"},
		{`tokio = { git = "https://github.com/tokio-rs/tokio" }`, "tokio", ""},
		{"https://crates.io/crates/serde", "serde", ""},
		{"https://crates.io/crates/serde/1.0.217", "serde", "1.0.217"},
		{"https://docs.rs/serde/latest/serde/", "serde", ""},
		{"https://docs.rs/crate/serde/1.0.217", "serde", "1.0.217"},
	} {
		got, err := (remoteAdapter{}).ReadLookup(nil, c.in)
		if err != nil || got != (discover.Typed{Name: c.name, Version: c.version}) {
			t.Errorf("ReadLookup(%q) = %+v, %v; want %s %q", c.in, got, err, c.name, c.version)
		}
	}
	for _, in := range []string{"cargo add", "serde json", "https://example.com/crates/serde"} {
		if _, err := (remoteAdapter{}).ReadLookup(nil, in); err == nil {
			t.Errorf("ReadLookup(%q) read a crate; want the shape error", in)
		}
	}
}
