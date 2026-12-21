# Hex

Keep the Elixir and Erlang packages you build in a repository Mix and rebar3 resolve from like hex.pm.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you publish | `mix hex.publish` or a deploy by path; Mix's and rebar3's repository `hexpm` to resolve |
| Remote | hex.pm's packages, or another Hex repository's; what a client fetched stays | Mix's and rebar3's repository `hexpm` |
| Virtual | several of these behind one address; publishes go to its deployment target | Mix's and rebar3's repository `hexpm` |

A package is the `name` of its `mix.exs`, such as `acme_billing`: lower-case letters, digits and `_`. Its version is a SemVer version,
such as `1.2.0` or `1.0.0-rc.1`.

## What works today

| Act | State |
|---|---|
| `mix hex.publish` of a package, a deploy of a tarball by its path | works |
| the registry Mix and rebar3 read (`names`, `versions`, `packages/<name>`), signed with the repository's own key | works |
| `mix deps.get` with Hex 2.8.0, `rebar3 compile` with rebar3 3.28.1 | set up as documented; not tested against Quader yet |
| a reader who may read some packages only: the others are not in the registry | works |
| `mix hex.publish docs` and `mix hex.docs fetch` | works; Quader does not show the pages |
| `mix hex.retire`, `mix hex.info` | works |
| `mix hex.publish --revert`, delete, restore, copy and move | works |
| a remote of hex.pm or of another Hex repository: packages, tarballs, documentation tarballs | works |
| the remote's **Test connection**, its search on the tab **Upstream**, its mirror | works |
| a virtual repository over local and remote ones, publishes through it | works |
| advisories, dependencies, cleanup rules by release line, customer endpoints | works |
| **Set up client**, the package's and the release's pages | not yet |

## Create a repository

**New Hex repository** asks the key. Quader gives the repository its own RSA key; it signs every registry file the repository serves.

![New Hex repository with the classes Local, Remote and Virtual, and the key](../shots/new-hex.light.webp)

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

## Packages from hex.pm

Create a repository of the class **Remote**; **hex.pm** (`https://repo.hex.pm/`) is filled in with its keys, or an administrator switches
on `upstream/hex-pm` in [Upstream registries](../administer/upstream-registries.md). Mix and rebar3 are set up as above, with the remote's
URL and the remote's own `public_key`.

| What | How a remote answers |
|---|---|
| `packages/<name>` | read from the upstream, checked, signed with the remote's key; asked again after ten minutes |
| a tarball | fetched once, held to the checksum in the upstream's signed package |
| documentation | fetched once; delete it to fetch it again |
| a retired release | as the upstream retired it; Quader retires no release of a remote |
| `names`, `versions` | what the remote stores, not all of hex.pm |
| the upstream is down, or dropped a release | what Quader stored is still listed and installed |
| the upstream replaced a release | the new file replaces the stored one; the audit log names both checksums (`proxy.upstream_replaced`) |
| you change the upstream's keys | everything the old keys checked is read again; while the upstream is down, requests fail |

A `mix.lock` written against a replaced file no longer matches; `mix deps.update <name>` takes the new one.

Quader stores nothing it could not check. A failed check answers `502` with the reason, such as a proxy that removed hex.pm's
`x-hex-freshness` header. Mix shows the status only; the reason stands in the answer.

Another Hex repository, also another Quader's, is entered by its URL. Paste its public key, the file it serves at `public_key`, into
**Upstream public key** under **Advanced settings**. The repositories of a hex.pm organization are not offered.

### Test the connection

**Test connection** checks the upstream with the keys in the form, before you create the repository. After the stages of every remote
come two of Hex:

| Stage | Shows | Fails when |
|---|---|---|
| **Keys** | the key that verified the lists of the upstream's keys, and until when they are valid | the form has no key, the upstream has no such lists, a list expired, or your root keys do not verify it |
| **Package list** | the number of packages, the repository the list names, the key, until when it is current | another key signed the list, it is out of date, or it is another repository's |

The stage **Format** says when the address is a website, such as `https://hex.pm/`, or no Hex repository.

### Search and mirror

The tab **Upstream** searches the upstream's signed list of packages: a part of a name, the exact name first. What you type is not sent
to the upstream. A new package is found after five minutes, the default.

A [mirror](../administer/remote-repositories.md#mirror) stores the tarballs of every release of the packages it is told to:

| **Mirror only these packages** | What a pass stores |
|---|---|
| `phoenix`, `phoenix_*` | that package and those whose name begins so |
| empty | every package of the upstream; for hex.pm only with a storage limit: about 24,000 packages with 190,000 releases (December 2026) |

Documentation is not mirrored; it is fetched when somebody asks for it.

## One address for everything

Mix takes one repository as its `hexpm`. A **Virtual** repository joins your own packages and hex.pm's behind it: choose the **Members**
and, for publishes, a local one as **Deployment target**. Set clients up with the virtual's URL and its own `public_key`.

| What | How a virtual answers |
|---|---|
| a package several members have | every version of all of them; a version two members have comes from the local one |
| a name your local repository [claims](../administer/repositories.md#protection-against-dependency-confusion) | from that repository alone, never from hex.pm |
| a tarball, documentation | from the member its version comes from |
| a member a token may not read | left out |
| a remote whose upstream is down | what it stores is still listed |
| a version a member's rules block | from another member that has it, or not at all |
| `names`, `versions`, `mix hex.info` | what the members store |
| publish, documentation, retire, revert | on the deployment target; without one `405`, which names the setting |

The first publish of a name a remote member serves needs **manage** on the
deployment target.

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

## Documentation

Documentation belongs to a published release. A publish needs **deploy**, a delete **delete**.

```sh
# example: the repository platform/hex
export HEX_API_URL=https://quader.example.com/api/hex/platform/hex/api HEX_API_KEY="$HEX_REPOS_KEY"
mix hex.publish docs                    # needs ExDoc in the project
mix hex.docs fetch acme_billing 1.2.0   # unpacks it on your machine
mix hex.publish docs --revert 1.2.0     # deletes it, the release stays
```

- Publishing documentation again replaces it. The release itself never changes.
- `413`: larger than 16 MiB, 128 MiB unpacked or 10,000 files. `404`: the release is not in the repository.
- Whoever may read a package may read its documentation.

## Retire a release

A retired release still installs. Mix warns of it, and `mix hex.audit` fails on it. It needs **deploy** on the package.

```sh
# example: the repository platform/hex, with HEX_API_URL and HEX_API_KEY as above
mix hex.retire acme_billing 1.2.0 security --message "Leaks the token in its log"
mix hex.retire acme_billing 1.2.0 --unretire
```

The reason is `other`, `invalid`, `security`, `deprecated` or `renamed`, the message 3 to 140 characters.

On the version's page the same act is **Retire version** in the menu, and the version carries **Retired**. Start the reason there with
`security: ` or another of the words to give Hex's reason; any other text counts as `other`. Mix gets its first 140 characters.

## Look at a package

`mix hex.info acme_billing` prints its description, releases and the line for `mix.exs`; `mix hex.info acme_billing 1.2.0` one release
with its requirements. Both show what your token may read.

## Advisories

Quader checks every stored release against the advisories of the Erlang Ecosystem Foundation and GitHub from osv.dev
([Vulnerabilities](../security/vulnerabilities.md)). `mix deps.get` prints a package's advisories from Quader's data, and `mix hex.audit`
fails on them. A package published to a local repository counts as internal and gets none, unless the repository's settings match
**Every package**. Without Quader's advisory data for Hex, Mix prints none; the report says why.

## Dependencies and cleanup

Each requirement of a release is a dependency with its range, such as `~> 1.4`; an optional one is marked. A cleanup rule's release line is
the version's three numbers; `2.0.0-rc.1` counts as `2.0.0`.

## On a customer endpoint

An [exposure rule](../operate/endpoints.md#exposure-rules) narrows by names, versions and a range as `mix.exs` writes it: `~> 1.2` or
`>= 1.0.0 and < 2.0.0`. The registry, tarballs, documentation and `mix hex.info` show only what the rules expose. If a package has only
pre-releases in the range, Mix takes one: let the rule expose pre-releases, or `mix deps.get` fails.

## Delete, restore, copy and move

| Act | What Mix sees next |
|---|---|
| `mix hex.publish --revert 1.2.0`, or delete the version | the release leaves the registry; it is in the trash with its documentation, at any time after its publish |
| restore from the trash | the release and its documentation are back |
| delete for good | the version may be published again, with any bytes |
| copy or move a version into another Hex repository | the release there, with its documentation and retirement, signed with that repository's key |

A version in the trash blocks its publish and copy until it is restored or deleted for good.

## Not served

| Request | Why |
|---|---|
| hex.pm's accounts: `mix hex.owner`, `mix hex.user`, `mix hex.organization`, `mix hex.package search` | Quader's members decide who publishes |
| a dependency with `repo:` or `organization:` | it names a repository the setup does not configure |
| Gleam | it reads hex.pm's address and key from its own build |
