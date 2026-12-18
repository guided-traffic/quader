package cargostub

import "github.com/guided-traffic/quader/internal/formats/cargo/cargotest"

// The registry of the e2e set cargo (formats/cargo.md R-CARGO-027, Q-CARGO-28): one crate of one line, which a crate the set builds
// depends on through the replacement of crates-io, so that Cargo fetches it from the remote repository of this registry.
const (
	E2ERegistry = "crates"
	E2ECrate    = "quader_e2e_remote"
	E2EVersion  = "1.0.0"
)

// LibLine is the one line of a crate's src/lib.rs in the set: the crate's name as a constant, which the set's program prints.
func LibLine(name string) string { return `pub const NAME: &str = "` + name + `";` + "\n" }

// E2EBody is the .crate of E2ECrate: Cargo.toml and src/lib.rs of LibLine, about 300 bytes, the same bytes on every start.
func E2EBody() []byte {
	return cargotest.Crate(cargotest.Spec{Name: E2ECrate, Version: E2EVersion, Data: LibLine(E2ECrate)})
}

// NewE2E makes the stub of the e2e set: the configuration's hosts, E2ERegistry with E2ECrate.
func NewE2E(cfg Config) *Server {
	s := NewWith(cfg)
	s.SetCrate(E2ERegistry, E2ECrate, Version{Name: E2ECrate, Version: E2EVersion, Body: E2EBody()})
	return s
}
