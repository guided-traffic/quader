`Cargo.lock` records each crate with its source and the SHA-256 of its `.crate`: your crates as `sparse+{{.RegistryURL}}`, crates.io's as crates.io's index. A `.crate` never changes once published, so the checksum a lock holds stays true, and `cargo build --locked` builds the same crates again.

A lock names the registry's address. A project resolved against this repository resolves through it, on every machine, with the same address and the same `[registries]` name; move a project to another registry by changing the configuration and resolving again.{{if eq .Class "virtual"}} Through this virtual repository one address serves your crates and crates.io's.{{end}}

Quader ships no wrapper around Cargo: build tools run it as it is.
