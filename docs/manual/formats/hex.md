# Hex

Keep the Elixir and Erlang packages you build in a repository Mix and rebar3 resolve from like hex.pm.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you publish | `mix hex.publish` or a deploy by path; Mix's and rebar3's repository `hexpm` to resolve |
| Remote, Virtual | not offered yet | |

A package is the `name` of its `mix.exs`, such as `acme_billing`: lower-case letters, digits and `_`. Its version is a SemVer version,
such as `1.2.0` or `1.0.0-rc.1`.

## What works today

| Act | State |
|---|---|
| `mix hex.publish` of a package, a deploy of a tarball by its path | works |
| the registry Mix and rebar3 read (`names`, `versions`, `packages/<name>`), signed with the repository's own key | works |
| `mix deps.get` with Hex 2.8.0, `rebar3 compile` with rebar3 3.28.1 | set up as documented; not tested against Quader yet |
| a reader who may read some packages only: the others are not in the registry | works |
| delete and restore | works |
| documentation, `mix hex.retire`, `mix hex.publish --revert`, `mix hex.info` | not yet |
| **Set up client**, the package's and the release's pages, advisories, remote and virtual repositories | not yet |

## Create a repository

**New Hex repository** asks the key. Quader gives the repository its own RSA key; it signs every registry file the repository serves.

![New Hex repository with the class Local, and the key](../shots/new-hex.light.png)

The key stands in the repository's settings with its fingerprint. A client trusts this key and no other: a new key means every client
is set up again.

## Point Mix at the repository

The repository's URL is `<base URL>/api/hex/<project>/<repository>`. Mix takes it as its repository `hexpm`, with the repository's
public key, so `mix.exs` needs no change. Mix sends the token as it is, without `Bearer`.

```sh
# example: the repository platform/hex; the token from a secret store
export HEX_REPOS_KEY="<token>"
R=https://quader.example.com/api/hex/platform/hex
curl -fsS -H "Authorization: $HEX_REPOS_KEY" -o quader-hex.pem "$R/public_key"
mix hex.repo set hexpm --url "$R" --public-key quader-hex.pem --no-oauth-exchange
mix deps.get
```

- Never leave out `--no-oauth-exchange`: without it Mix sends the token to hex.pm.
- `mix hex.repo set hexpm --auth-key` would keep the token in `~/.hex/hex.config` in plain text. `HEX_REPOS_KEY` keeps it nowhere.
- A read needs **read** on the repository. Without a token, Quader asks for one, also for a name it does not hold.

rebar3 takes the same URL and key in `~/.config/rebar3/rebar.config`:

```erlang
%% example: the repository platform/hex; the token in HEX_REPOS_KEY as above
{rebar_packages_cdn, "https://quader.example.com/api/hex/platform/hex"}.
{hex, [{repos, [#{name => <<"hexpm">>,
                  repo_public_key => <<"-----BEGIN PUBLIC KEY-----\n…\n-----END PUBLIC KEY-----\n">>,
                  repo_root_keys => undefined,
                  oauth_exchange => false}]}]}.
```

## Publish a package

A publish needs **deploy** on the repository.

```sh
# example: the repository platform/hex
HEX_API_URL=https://quader.example.com/api/hex/platform/hex/api HEX_API_KEY="$HEX_REPOS_KEY" mix hex.publish package
```

Or deploy the tarball `mix hex.build` wrote at its path:

```sh
# example: the repository platform/hex
curl --fail-with-body -H "Authorization: Bearer $HEX_REPOS_KEY" -T acme_billing-1.2.0.tar \
  https://quader.example.com/files/platform/hex/tarballs/acme_billing-1.2.0.tar
```

| Refusal | Why |
|---|---|
| `422`, the field `name` or `version` | a name or version Hex does not take, or the path names another package or version |
| `422` "… is published; a published version is never replaced" | the version holds other bytes; `--replace` does not change that |
| `422`, the field `tarball` or `metadata` | the file is no Hex tarball Quader reads |
| `403` | the token lacks **deploy** |
| `413` | the tarball is larger than 16 MiB |

- The same tarball again changes nothing. A version in the trash counts as published until it is deleted for good.
- Mix shows a refusal under "Validation error(s)" with Quader's sentence.

## Delete and restore

Deleting a release's tarball moves the release to the trash; the registry leaves it out. A restore brings it back. Deleting it for good
frees the version for other bytes.

## Not served

| Request | Why |
|---|---|
| hex.pm's accounts: `mix hex.owner`, `mix hex.user`, `mix hex.organization`, `mix hex.package search` | Quader's members decide who publishes |
| `mix hex.docs`, `mix hex.retire`, `mix hex.publish --revert`, `mix hex.info` | they come later; until then Quader answers `404` |
| a dependency with `repo:` or `organization:` | it names a repository the setup does not configure |
| Gleam | it reads hex.pm's address and key from its own build |
