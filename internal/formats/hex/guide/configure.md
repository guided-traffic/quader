{{if eq .Class "local"}}This repository serves your packages alone. For hex.pm's as well, set up {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository,{{else}}a virtual repository of your project{{end}} in its place: Mix and rebar3 read one `hexpm`.

{{end}}{{if eq .Client "rebar3"}}rebar3 reads `~/.config/rebar3/rebar.config` for every project. `rebar_packages_cdn` replaces hex.pm's address, the entry of `hexpm` holds this repository's public key, and `repo_root_keys => undefined` drops hex.pm's own keys. `oauth_exchange => false` keeps rebar3 from trading the token at hex.pm. After a key change, put the new key in the file.
{{else}}`mix hex.repo set hexpm` points Mix's `hexpm` at this repository for every project of the user, and `--public-key` makes Mix check every registry file against this repository's key. `mix hex.repo show hexpm` prints the key's fingerprint: compare it with the one in the repository's settings, under **Signing keys**. After a key change, fetch the key and run the command again.

`--no-oauth-exchange` is never left out: without it Mix sends the token to hex.pm's API before its first request.
{{end}}
`mix.exs` and `rebar.config` need no change: a dependency resolves through Quader by its name. A dependency with `repo:` or `organization:` names a repository the setup does not configure.

Left out on purpose:

- **`--auth-key`**: Mix stores the token in `~/.hex/hex.config` in plain text.
- **`HEX_MIRROR`**: Mix refuses it for a signed repository, and rebar3 checks no signature at all with it.
- **Gleam**: it reads hex.pm's address and key from constants and cannot use Quader.
