package cargo

import "github.com/guided-traffic/quader/internal/formats"

// Signatures implements formats.Format: neither crates.io nor Cargo knows a signature of a crate; Cargo checks the cksum of the index
// line, which is no signature (R-CARGO-026, Q-CARGO-22). Quader's receipt attestation of each stored .crate is R-SIG-044's row, which
// comes with package CARGO-4.
func (f *Format) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures(
		"neither crates.io nor Cargo signs a crate: Cargo checks a .crate against the cksum of its index line, which is no signature "+
			"(formats/cargo.md R-CARGO-026, Q-CARGO-22)",
		"nothing until R-SIG-044's row of formats/cargo.md R-CARGO-026 (package CARGO-4)")
}
