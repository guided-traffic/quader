Cargo reads its registries from `~/.cargo/config.toml` (`%USERPROFILE%\.cargo\config.toml` on Windows), for every project of your user; `.cargo/config.toml` in a project's folder holds them for that project alone. The snippet names the registry `{{registryname .Key}}` and its index `sparse+{{.RegistryURL}}`: `sparse+` is the protocol Quader serves, which Cargo reads since 1.68.{{if eq .Class "local"}}

A local repository serves your crates alone, and Cargo still fetches crates.io's from crates.io. For everything through Quader, the one registry is {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository of your project{{end}}, whose setup also replaces crates-io.{{else}}

`[source.crates-io] replace-with` sends every crate Cargo would fetch from crates.io through this repository{{if eq .Class "virtual"}}: one registry for your crates and the public ones{{end}}. Cargo still records crates.io's crates as crates.io's in `Cargo.lock`, so a machine without the replacement builds the same project from crates.io.{{end}}

Name the organization's crates with the registry in `Cargo.toml`, as `cargo add --registry {{registryname .Key}}` writes them:

```toml
[dependencies]
acme-core = { version = "1.2", registry = "{{registryname .Key}}" }
```

Without `registry =` a dependency is a crates.io dependency: in `Cargo.lock`, in the line Quader stores when the crate is published, and on every machine that has no replacement, which then fetches crates.io's crate of that name.

The setup leaves out `[registry] default`, which would send a `cargo publish` without `--registry` here by that setting alone, and the git index: Quader serves the sparse index only.
