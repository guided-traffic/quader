Add the registry to the crate's `Cargo.toml`, so that `cargo publish` cannot reach crates.io by mistake:

```toml
[package]
publish = ["{{registryname .Key}}"]
```

`cargo publish --registry {{registryname .Key}}` packages the crate, checks that it builds and sends it to `{{.RegistryURL}}api/v1/crates/new`; it then waits until the index file lists the new version, which Quader's does at once. Quader checks the name, the version, every dependency's requirement and the `Cargo.toml` inside the `.crate` against what Cargo sent, before anything is stored. The same `.crate` again is accepted; another file of a published version is refused with `409`.{{if eq .Class "virtual"}} The virtual repository passes the publish to its deployment target.{{end}}

{{if not .RequiresAuth}}This repository is open to anonymous readers, so the configure snippets log in to nothing: the publish snippet runs `cargo login` first. {{end}}The repository's page shows the `cargo publish` line where other formats offer an upload: only Cargo writes a crate's index line.
