# Cargo

Fetch and publish Rust crates with Cargo through a sparse index, and cache crates.io.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the crates you publish | a registry in `~/.cargo/config.toml`; `cargo add --registry` and `cargo publish --registry` name it |
| Remote | the crates of an upstream such as crates.io, fetched when a build first asks | a registry that replaces crates-io, so every crate comes through Quader |
| Virtual | its members' crates behind one index; a version comes from the first member that holds it | a registry that replaces crates-io; a publish goes to its deployment target |

A crate's name is its package; `acme-ledger` and `acme_ledger` are the same crate, kept in the spelling of its first publish. A version
is published once and never changes; a yank keeps it for the `Cargo.lock` files that pinned it.

## Configure the client

**Set up client** has one tab, **Cargo** (1.74 or later for a private repository, 1.68 for a public one). The registry is named after the
repository key, `.` written `-`, so the key `cargo.all` is the registry `cargo-all`. The token never stands in a command line or a file the
snippet writes: `cargo login` reads it from standard input and keeps it with the credential provider `cargo:token`. A public repository
asks no login to read; its publish still does.

![Set up client of a virtual Cargo repository: config.toml with the registry, its credential provider and the replacement of crates-io, then cargo login on standard input](../shots/setup-cargo.light.webp)

```toml
# example: the repository platform/crates, ~/.cargo/config.toml
[registries.crates]
index = "sparse+https://quader.example.com/api/cargo/platform/crates/"
credential-provider = "cargo:token"

[source.crates-io]
replace-with = "crates"
```

```sh
printf '%s\n' "$QUADER_TOKEN" | cargo login --registry crates
cargo add acme-ledger --registry crates
cargo publish --registry crates
```

The organization's crates name the registry (`registry = "crates"` in `Cargo.toml`): one written without it is recorded as a crates.io
dependency, which a machine without the replacement fetches from crates.io. `publish = ["crates"]` in `[package]` keeps `cargo publish`
from crates.io. `cargo:token` keeps the token in plain text; the guide below the snippets names the system's stores in its place (`cargo:libsecret`,
`cargo:macos-keychain`, `cargo:wincred`). Its lines for GitLab CI and GitHub Actions set `CARGO_REGISTRIES_<NAME>_TOKEN` from the CI's
secret.

## Create a repository

**New Cargo repository** asks the class and the key. A remote offers **crates.io** with one click, its sparse index
`https://index.crates.io/` in the field; **Test connection** says when the address is crates.io's web site or a git index, which Quader
does not read. A virtual asks its **Members** and its **Deployment target**, the local repository that takes its publishes.

A local repository's page shows `cargo publish --registry <name>` with a copy button where other formats offer an upload, to whoever may
publish there.

## A version's page

| Tab | What it shows |
|---|---|
| **README** | the README the publish sent, or a remote's crate holds |
| **Details** | the dependencies grouped as `dependencies`, `build-dependencies` and `dev-dependencies`, each with its requirement, a renamed one with its package, a target, another registry and optional ones marked; **Crate** with the name as published, the Rust it needs, the native library it links, its build script, authors, categories and the checksum with a copy button; **Features**, each with what it enables |
| **Files** | the `.crate` |

A crate with a build script and a procedural macro say in [the line under the links](../use/packages.md#a-versions-page) that their code runs
at the build of a project that depends on them.

A yanked version carries **Yanked**; `cargo yank --undo` takes the mark away. A remote's crate shows its description,
license and README like a published one, as soon as Quader has fetched it.

Quader answers a refusal with Cargo's error list, whose detail Cargo prints; the guide's **Troubleshooting** lists every code.

| Code | Means |
|---|---|
| `credentials_required`, `invalid_token` | no token, or one that is unknown, expired or revoked: log in again with a new one |
| `cargo_version_exists` | the version is published (or was, with another `.crate`): publish a new version |
| `cargo_manifest_mismatch` | the `Cargo.toml` inside the `.crate` names another version, other dependencies or other features than the publish: publish with `cargo publish`, which sends both alike |
| `cargo_invalid_publish` | the body is not the one Cargo writes, or the version's line in the index would be longer than 2 MiB: publish with `cargo publish`, for the line with fewer dependencies or features |
| `cargo_name_taken` | the crate is held in another spelling of case or of `-` and `_`: publish under the one the detail names |
| `shadows_remote_package` | a remote member of a virtual repository serves the crate, in this or another spelling of `-` and `_`: one who may manage the repository publishes it first |
| `shadow_check_unavailable` | the registry behind a remote member did not say whether it has the crate: publish again later, or have one who may manage the repository do it. For a name with two or more `-` or `_` its web API is asked too: where that has a host of its own, add it to the remote's **Further hosts** |
| `no token found for '<name>'` | Cargo's own, before any request: log in, or set the variable |
