# Debian (APT)

Install, upload and sign Debian packages for apt on Debian and Ubuntu.

![Set up client of a Debian repository: the step Configure with the key, the source and the credential file](../shots/setup-deb.light.webp)

## Configure APT

A source names the repository's address, `<base URL>/api/deb/<project>/<repository>/`, a suite such as `stable` and a component such as `main`. **Set up client** renders, for apt 2.4 to 3.0:

```shell
# example: the repository deb-local of the project web, suite stable
sudo install -d -m 0755 /etc/apt/keyrings
printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -fsSL -H @- https://quader.example.com/api/deb/web/deb-local/signing-key.asc \
  | sudo tee /etc/apt/keyrings/quader-web-deb-local.asc >/dev/null
sudo tee /etc/apt/sources.list.d/quader-web-deb-local.sources >/dev/null <<'SOURCES'
Types: deb
URIs: https://quader.example.com/api/deb/web/deb-local/
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/quader-web-deb-local.asc
SOURCES
sudo install -m 0600 /dev/null /etc/apt/auth.conf.d/quader-web-deb-local.conf
printf 'machine %s\nlogin %s\npassword %s\n' quader.example.com/api/deb/web/deb-local/ quader "${QUADER_TOKEN}" \
  | sudo tee /etc/apt/auth.conf.d/quader-web-deb-local.conf >/dev/null
```

| File | Holds |
|---|---|
| `/etc/apt/keyrings/quader-<project>-<repository>.asc` | the repository's public keys, from `signing-key.asc` |
| `/etc/apt/sources.list.d/quader-<project>-<repository>.sources` | the source, `Signed-By` that key file only |
| `/etc/apt/auth.conf.d/quader-<project>-<repository>.conf` | the token, readable by root only |

The token never goes into the source line, which logs and world-readable files show; nothing turns verification off. A **Public** repository needs no credential file. A one-line `.list` form is a fold of the step. Compare the key's fingerprints with **Signing keys** in the repository's settings before you trust it. The index lists every package of a suite, so a token narrowed to some package names cannot use the repository as a source (`404` on `InRelease`).

## Upload and install

```shell
printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -fsS -H @- --upload-file ./hello_2.10-3_amd64.deb \
  'https://quader.example.com/api/deb/web/deb-local/upload/hello_2.10-3_amd64.deb?distribution=stable&component=main'   # example
sudo apt-get update && sudo apt-get install hello=2.10-3
```

- `distribution` is required, `component` defaults to `main`; each may name up to 16; the file is listed in every combination.
- Name, version and architecture come from the control file; Quader names the pool path.
- `201` stores a new file, `200` finds the same bytes and only adds the suites. Other bytes for the same name, version and architecture answer `409 deb_version_exists`.
- An index holds at most 500,000 packages and 1 GiB. A full one answers `409 deb_index_full`: remove packages for good (the trash counts), or publish into another suite or component.
- A job builds the index seconds after the answer. A script waits with `GET …/index?waitFor=<suite>:<changeSeq>`, the upload's number ([API](../reference/api.md#repositories)).
- Uploading needs deploy, deleting (`DELETE` of the pool path) delete, both the package's ownership, which its first upload gives.

**Upload package** on a local repository, or a virtual one with a deployment target, uploads one `.deb`, checked alike:

| Field | Holds when the dialog opens | Offers |
|---|---|---|
| Suite | the suite published last; `stable` in an empty repository | the repository's suites, or a new name |
| Component | `main` | the components the chosen suites list |

Commas separate several names.

The API changes a stored file's suites and components, as from `testing` to `stable`. A repository holds at most 64 suites; one exists while it lists a file. A package of architecture `all` is listed under every architecture.

## What a package runs as root

A version's page names its maintainer scripts under the links. **Details** says when each runs and shows its text up to 128 KiB. Quader runs none.

## Remote or virtual: who signs, what is listed

APT checks every index's signature, so the class decides whom the client trusts.

| | Remote | Virtual |
|---|---|---|
| Signed by | the upstream: Quader passes its release files byte for byte | Quader, with the virtual repository's own key |
| The client trusts | the archive's keys, which every Debian and Ubuntu host has | the virtual repository's key, which you add from `signing-key.asc` |
| Lists | what the upstream lists now | what its members list and their rules admit |
| A version the upstream dropped | downloadable by its pool path while cached, not listed | listed while a remote member holds its file |
| A version the delivery rules refuse | listed; its download fails with `403` and no reason | not listed |

Rules decide a package file by its package and version, whatever the file is called. A remote that delivers only what is allowed refuses a file whose package neither its name nor the archive's index says.

A reader who may not fill a remote member (`remote.cacheFillAction: deploy`, or an endpoint without cache fill) gets an index of what it has cached, signed with the same key. Reading a virtual index needs read on every member (`403 deb_members_unreadable`); a new upload reaches it within [`deb.virtual_index_interval`](../reference/configuration.md#deb). Point clients at a remote to mirror an archive without a key exchange; at a virtual repository when builds must keep what the upstream removed or the remote has delivery rules ([Curating a remote repository](../security/remote-curation.md)). Through a Bastion the snippets name its address.

A virtual repository's guide says how the system's own sources (`debian.sources`, `ubuntu.sources`) read through it. It needs a remote member per archive they name, such as the presets **Debian** and **Debian security updates**; `URIs` becomes its address, `Signed-By` its key.

## Search the upstream

The tab **Upstream** of a remote searches the indexes it holds, as `apt search` does: every word must occur in the name,
`Provides` or either description; **Names only** searches name and `Provides`. A suite is searchable once a client ran
`apt update` through the remote, or after **Read the index** at a suite, component or architecture, also one the tab does not list.
The read verifies the release, fetches the level's `Packages` and
`Translation-en` and is a row on the tab **Downloads**, charged to you
([Downloads into a remote's cache](../administer/remote-downloads.md)). A first lookup you type reads the first mirror suite's index, else
the preset's (`stable`, Ubuntu's LTS); one from a link offers it.

## Keys and clocks

Every `Release` is dated a minute behind the database's clock, so a client trailing more fails with `not valid yet` or a failed signature check: synchronize the clocks.

APT cannot learn a new key from a repository, so a rotation has an overlap:

```mermaid
flowchart TD
  accTitle: A signing key's rotation
  accDescr: An administrator generates a next key, and both keys sign. Clients download signing-key.asc again, which holds both. The administrator promotes the next key; the old one is retired and a client that kept only the old key fails apt-get update.
  A[Generate a next key: both keys sign] --> B[Clients download signing-key.asc again]
  B --> C[Promote: the next key is the primary, the old one retired]
```

| Key state | Signs | In `signing-key.asc` |
|---|---|---|
| **Primary**, **Next** | yes | yes |
| **Withheld** (only after a restore) | no | no |
| **Retired**: the private key is erased | no | no |

Quader cannot tell which clients replaced their key file: announce promotions. A next key needs a recent sign-in. **Import a key** takes an Ed25519 key, or RSA of at least 3,072 bits, without expiry, as the next key; `curl` keeps it out of a browser. Private keys are sealed with the stored-secret key ring: whoever holds it and a copy of the database can sign for every Debian repository.

## Settings

**Who:** the project's Owner, and holders of `repositories:write-config`; **Signing keys** and **Indexes** need manage on the repository, also without reading its configuration

A local or virtual repository gets its first key at its creation. Its sections **Signing keys** and **Indexes** show the keys and each suite's state: **current**, **pending** or **failed** with a reason, such as `no_signing_key` after a restore. **End of life** says whether the release of a suite such as `bookworm` is supported. **Rebuild all indexes** rebuilds every suite. In **Debian (APT) settings**:

| Class | Setting | Default | What it does |
|---|---|---|---|
| Local, virtual | **Architectures** | `amd64`, `arm64` | Indexes built for each; stored files add theirs, at most 32 in a suite |
| Local, virtual | **Compression**, **Origin**, **Label** | none, `quader`, the key | `xz` beside gzip; the `Origin` and `Label` of every `Release` |
| Virtual | **Suites**, **Components** | none, `main` | Suites served besides those of the local members; the components merged |
| Remote | **Upstream keys** | the archive's, for a preset | The archive's keys (RSA, DSA: from 2048 bits), which verify every release before Quader stores it |
| Remote | **Accept signatures of expired keys** | off | Only for an archive that no longer changes: an expired key verifies what it signed while valid. Shows a warning |
| Remote | **Suites**, **Components**, **Architectures**, **Translations**, **Source packages** | none, `main`, `amd64`, `en`, off | What a mirror copies; **Suites** is required |

A remote offers **Debian** (the default), **Debian security updates**, **Ubuntu**, **Ubuntu security updates** and **Ubuntu ports**; each brings its archive keys. A remote of another archive verifies nothing until **Replace the keys** gets its `PGP PUBLIC KEY BLOCK`, and cannot be a mirror or a virtual member without them:

```shell
gpg --no-default-keyring --keyring /usr/share/keyrings/example-archive-keyring.gpg --export --armor > archive.asc   # example: the archive's keyring
```

A new file with one valid key replaces the stored ones. Have all its keys expired, look for a newer file: archives often republish a
key with a later expiry. A release past its `Valid-Until` stays refused.

![Settings of a Debian remote: Upstream keys, each key named by its user ID and created date, Remove the keys and the fold Replace the keys](../shots/deb-remote-keys.light.webp)

Compare each key's fingerprint with the archive's. When the archive adds a key, replace the keys with its new keyring first: a release no key verifies answers `502`. Metadata stay cached 600 seconds, "not found" 300.

In the mode **Mirror** ([Mirror](../administer/remote-repositories.md#mirror)) a remote copies the named suites, components and architectures (`dep11`, `cnf` included), so `apt-get` works while the archive is away. Name what clients need: `Contents`, installer indexes and `.udeb` files stay pull-through. An interrupted pass resumes. A mirror of `deb.debian.org` needs patterns starting with a literal part, or a storage limit. The timings are keys of [`deb`](../reference/configuration.md#deb).

After a restore, files deleted since lie in the trash can, their suites answer `503` until reindexed, and keys retired since stay withheld ([Backup and restore](../operate/backup-and-restore.md)).

## Vulnerabilities

Quader checks every package file against Debian's advisories by its source package and version, in the release its suite names:
`libssl3` with `Source: openssl (3.0.11-1)` in `bookworm-security` is checked as `openssl` `3.0.11-1` of Debian 12. A suite names a
release when its name before a `-` or `/` is a Debian codename (`bookworm`, `trixie-security`). A version only in `stable`, `testing`,
`sid`, an Ubuntu suite or a name of your own reads **No release** and is not checked.

A local repository's names are your own, so public advisories do not apply; one with copies of Debian's packages sets
`vulnerabilities.matchPublicAdvisories` to `always` ([Management API](../reference/api.md#repositories)). Findings, grades, download
block: [Vulnerabilities](../security/vulnerabilities.md).

## Not available

- **Copy to…** for a cached package an upload would refuse.
- Source packages cannot be uploaded; `deb-src` works through a remote. No `dput`, `.udeb` or debug-symbol packages.
- No snapshots, `Valid-Until`, external key service or flat-repository mirror.
- An endpoint with exposure rules serves no Debian repository; a Bastion does.
