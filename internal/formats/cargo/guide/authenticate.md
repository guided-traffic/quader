{{if .Anonymous}}This repository is open to anonymous readers: Cargo reads it without a token. A publish and a yank always need one.
{{else}}Cargo sends the token as it is, in the `Authorization` header: to every request of a registry whose `config.json` says `auth-required`, as this repository does unless anyone may read it without one, and to every publish and yank. Quader reads it there without a scheme, and also as `Bearer` or as the password of Basic. A private registry needs Cargo 1.74 or later.

`cargo login --registry {{registryname .Key}}` reads the token from standard input and hands it to the registry's credential provider. The snippet's provider, `cargo:token`, keeps it in `~/.cargo/credentials.toml` in plain text. The system's store keeps it better: set the registry's `credential-provider` to `cargo:libsecret` on Linux, `cargo:macos-keychain` on macOS or `cargo:wincred` on Windows, and `cargo login` writes the token there.

The snippets never write the token into `credentials.toml` themselves (that file is `cargo login`'s to write) and never pass it with `--token`, which your shell's history keeps. They set the provider for this registry alone, not as `[registry] global-credential-providers`, which every registry would use.

In CI, write the registry into the job's own Cargo home, whose `config.toml` the lines replace, and give the token in `CARGO_REGISTRIES_{{envname (registryname .Key)}}_TOKEN`, the registry's name in upper case with `-` written `_`, which `cargo:token` reads in place of `credentials.toml`:

```yaml
# GitLab CI
before_script:
  - |
    mkdir -p "${CARGO_HOME:-$HOME/.cargo}"
    cat > "${CARGO_HOME:-$HOME/.cargo}/config.toml" <<'EOF'
    [registries.{{registryname .Key}}]
    index = "sparse+{{.RegistryURL}}"
    credential-provider = "cargo:token"
{{- if ne .Class "local"}}
    [source.crates-io]
    replace-with = "{{registryname .Key}}"
{{- end}}
    EOF
  - export CARGO_REGISTRIES_{{envname (registryname .Key)}}_TOKEN="${{.TokenEnvVar}}"
```

```yaml
# GitHub Actions
- run: |
    mkdir -p "${CARGO_HOME:-$HOME/.cargo}"
    cat > "${CARGO_HOME:-$HOME/.cargo}/config.toml" <<'EOF'
    [registries.{{registryname .Key}}]
    index = "sparse+{{.RegistryURL}}"
    credential-provider = "cargo:token"
{{- if ne .Class "local"}}
    [source.crates-io]
    replace-with = "{{registryname .Key}}"
{{- end}}
    EOF
- run: cargo build --locked
  env:
    CARGO_REGISTRIES_{{envname (registryname .Key)}}_TOKEN: {{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
```

A token that is present and wrong is refused with `401`; it never falls back to anonymous access. Cargo then names the token page of `{{.RegistryURL}}me`.{{end}}
