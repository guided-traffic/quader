# Hex

Keep the Elixir and Erlang packages you build in a repository Mix and rebar3 resolve from like hex.pm.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you publish | `mix hex.publish` or a deploy by path; Mix's and rebar3's repository `hexpm` to resolve |
| Remote | hex.pm's packages, or another Hex repository's; what a client fetched stays | Mix's and rebar3's repository `hexpm` |
| Virtual | several of these behind one address; publishes go to its deployment target | Mix's and rebar3's repository `hexpm` |

A package is the `name` of its `mix.exs` (`acme_billing`), its version a SemVer version (`1.0.0-rc.1`).

## What works today

| Act | State |
|---|---|
| publish, deploy by path, the signed registry, `mix hex.retire`, `mix hex.info`, revert, delete, restore, copy, move | works |
| `mix deps.get` with Hex 2.8.0, `rebar3 compile` with rebar3 3.28.1 | set up as documented; not tested against Quader yet |
| a reader who may read some packages only: the others are not in the registry | works |
| `mix hex.publish docs` and `mix hex.docs fetch` | works; Quader offers the tarball, not the pages |
| a remote of hex.pm or another Hex repository, its **Test connection**, search and mirror | works |
| a virtual repository over local and remote ones, publishes through it | works |
| advisories, dependencies, cleanup rules by release line, customer endpoints | works |
| **Set up client**, **Upload package**, the package's and the release's pages | works |

## Create a repository

**New Hex repository** asks the key. Quader gives it an RSA key of its own, which signs every registry file it serves.

![New Hex repository with the classes Local, Remote and Virtual, and the key](../shots/new-hex.light.webp)

The key stands in the repository's settings with its file `public_key` and, as a detail, the fingerprint `mix hex.repo show hexpm`
prints. Clients trust this key alone: a new key means setting every client up again.

## Point Mix at the repository

**Set up client** on the repository's page writes these lines with its address and key. Mix takes the repository as its `hexpm`, so
`mix.exs` needs no change; it sends the token without `Bearer`.

![Set up client of a virtual Hex repository: the token in HEX_REPOS_KEY, then Mix's repository hexpm set to it](../shots/setup-hex.light.webp)

```sh
# example: the repository platform/hex; the token from a secret store
export HEX_REPOS_KEY="<token>"
R=https://quader.example.com/api/hex/platform/hex
curl -fsS -H "Authorization: $HEX_REPOS_KEY" -o quader-hex.pem "$R/public_key"
mix hex.repo set hexpm --url "$R" --public-key quader-hex.pem --no-oauth-exchange
mix deps.get
```

- Never leave out `--no-oauth-exchange`: without it Mix sends the token to hex.pm.
- Never use `--auth-key`: it keeps the token in `~/.hex/hex.config` in plain text.
- A read needs **read** on the repository. Without a token, Quader asks for one, also for a name it does not hold.

rebar3 takes the URL and the key's text in `~/.config/rebar3/rebar.config`; **Set up client** fills in the key:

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

A `mix.lock` written against a replaced file no longer matches; `mix deps.unlock <name>` and `mix deps.get` take the new one.

Quader stores nothing it could not check: a failed check answers `502` with the reason, which Mix does not print.

Another Hex repository is entered by its URL, its public key (the file at `public_key`) in **Upstream public key** under
**Advanced settings**, which a failed stage **Keys** opens. hex.pm organizations are not offered.

### Test the connection

**Test connection** checks the upstream with the form's keys, in two stages of Hex after the common ones:

| Stage | Shows | Fails when |
|---|---|---|
| **Keys** | the key that verified the upstream's key lists, valid until when | no key in the form, no such lists, a list expired or not verified by your root keys |
| **Package list** | the packages, the repository named, the key, current until when | another key signed it, it is out of date or another repository's |

**Format** fails on a website, such as `https://hex.pm/`, or no Hex repository.

### Search and mirror

The tab **Upstream** searches the upstream's signed package list, the exact name first, without sending what you type.

A [mirror](../administer/remote-repositories.md#mirror) stores the tarballs of every release of the packages it is told to:

| **Mirror only these packages** | What a pass stores |
|---|---|
| `phoenix`, `phoenix_*` | that package and those whose name begins so |
| empty | every package of the upstream; for hex.pm only with a storage limit: about 24,000 packages with 190,000 releases (December 2026) |

Documentation is fetched on request only.

## One address for everything

Mix takes one repository as its `hexpm`. A **Virtual** repository joins your own packages and hex.pm's behind it: choose the **Members**
and, for publishes, a local one as **Deployment target**. Set clients up with the virtual's URL and its own `public_key`.

| What | How a virtual answers |
|---|---|
| a package several members have | all their versions; one two members have comes from the local one |
| a name your local repository [claims](../administer/repositories.md#protection-against-dependency-confusion) | from that repository alone |
| a tarball, documentation | from the member its version comes from |
| a member the token may not read, a version its rules block | left out; another member may serve the version |
| a remote whose upstream is down | what it stores is still listed |
| `names`, `versions`, `mix hex.info` | what the members store |
| publish, documentation, retire, revert | on the deployment target; without one `405` |

The first publish of a name a remote member serves needs **manage** on the deployment target.

## Publish a package

A publish needs **deploy** on the repository.

```sh
# example: the repository platform/hex
export HEX_API_KEY="$HEX_REPOS_KEY"
HEX_API_URL=https://quader.example.com/api/hex/platform/hex/api mix hex.publish package
```

Or take the tarball `mix hex.build` wrote to **Upload package** on the repository's page, or deploy it at its path:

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
| `413` | a tarball over 16 MiB, a `metadata.config` over 1 MiB |

The same tarball again changes nothing.

## Documentation

Documentation belongs to a published release. A publish needs **deploy**, a delete **delete**.

```sh
# example: the repository platform/hex
export HEX_API_URL=https://quader.example.com/api/hex/platform/hex/api HEX_API_KEY="$HEX_REPOS_KEY"
mix hex.publish docs                    # needs ExDoc in the project
mix hex.docs fetch acme_billing 1.2.0   # unpacks it on your machine
mix hex.publish docs --revert 1.2.0     # deletes it, the release stays
```

- Publishing documentation again replaces it, never the release.
- `413`: larger than 16 MiB, 128 MiB unpacked or 10,000 files. `404`: the release is not in the repository.
- Whoever may read a package may read its documentation. The README stands on the release's page for who may read the repository's wiki.

## Retire a release

A retired release still installs. Mix warns of it, and `mix hex.audit` fails on it. It needs **deploy** on the package.

```sh
# example: the repository platform/hex, with HEX_API_URL and HEX_API_KEY as above
mix hex.retire acme_billing 1.2.0 security --message "Leaks the token in its log"
mix hex.retire acme_billing 1.2.0 --unretire
```

The reason is `other`, `invalid`, `security`, `deprecated` or `renamed`, the message 3 to 140 characters.

On the version's page it is **Retire version** in the menu. A reason starting with `security: ` or another of the words gives Hex's
reason, any other `other`.

## Look at a package

The release's page shows its README, requirements, links, [build tools](../use/packages.md#a-versions-page), documentation and
the lines for `mix.exs` and `rebar.config`; the checksums stand in its files' details. `mix hex.info acme_billing [1.2.0]` prints the same for your token.

## Advisories

Quader checks every stored release against the advisories of the Erlang Ecosystem Foundation and GitHub from osv.dev
([Vulnerabilities](../security/vulnerabilities.md)). `mix deps.get` prints them, `mix hex.audit` fails on them. A package published to a
local repository counts as internal and gets none, unless the repository's settings match **Every package**. Without Quader's Hex
advisory data Mix prints none.

## Dependencies and cleanup

Each requirement of a release is a dependency with its range, such as `~> 1.4`; an optional one is marked. A cleanup rule's release line is
the version's three numbers; `2.0.0-rc.1` counts as `2.0.0`.

## On a customer endpoint

An [exposure rule](../operate/endpoints.md#exposure-rules) narrows by names, versions and a range as `mix.exs` writes it: `~> 1.2` or
`>= 1.0.0 and < 2.0.0`. Mix reads only what the rules expose; where a range holds only pre-releases, expose them or `mix deps.get` fails.

## Delete, restore, copy and move

| Act | What Mix sees next |
|---|---|
| `mix hex.publish --revert 1.2.0`, or delete the version | the release leaves the registry for the trash, with its documentation |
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
