A local repository holds the crates you publish with `cargo publish`. Cargo reads it as a sparse registry at `sparse+{{.RegistryURL}}`; its `config.json` names where the crates are downloaded and where publish, yank and search go.

- A version is published once. The same `.crate` again is accepted and changes nothing, so a retry succeeds; another file of that version is refused with `409`, also after the version was deleted, because every `Cargo.lock` that uses it pins its checksum. Publish a new version to replace a broken one.
- A crate's name is one name in every spelling of case and of `-` and `_`: the spelling first published holds it, another is refused with `409`.
- A version can be yanked: a new resolution skips it, a project that has it in its `Cargo.lock` still builds.
- A local repository serves your crates alone. For crates.io's crates through Quader as well, use {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository with this one and a remote of crates.io among its members{{end}}.
