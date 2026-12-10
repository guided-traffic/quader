# Debian (APT)

Install, upload and sign Debian packages for apt on Debian and Ubuntu, and set up the repositories and keys they use.

![Set up client of a Debian repository: the step Configure with the key, the source and the credential file](../shots/setup-deb.light.png)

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

- `distribution` is required, `component` defaults to `main`; each may name up to 16, and the file is listed in every combination.
- Name, version and architecture come from the package's control file, never from the request; Quader names the pool path itself.
- `201` stores a new file, `200` finds the same bytes and only adds the suites. Other bytes for the same name, version and architecture answer `409 deb_version_exists`.
- The index is built by a job a few seconds after the answer. A script waits with `GET …/deb/index?waitFor=<suite>:<changeSeq>`, the number the upload answered ([API](../reference/api.md#deb)).
- Uploading needs deploy, deleting (`DELETE` of the pool path) delete, both with the package's ownership; the first upload of a name makes you its owner.

**Upload package** in the toolbar of a local repository, or of a virtual one with a deployment target, uploads one `.deb` with the same checks:

| Field | Holds when the dialog opens | Offers |
|---|---|---|
| Suite | the suite published last; `stable` in an empty repository | the repository's suites; type a new name to start a suite |
| Component | `main` | the components the chosen suites list |

The result lists where the package is listed and links to the version; a refusal says why. Several suites or components in one upload stay with `curl`.
Several suites or components in one upload are separated by commas (`bookworm, trixie`): the file is stored once and listed in every combination. The dialog shows the stored package, version and architecture with the suites and components it is listed in, and a link to the version; a refused upload shows why.

A stored file's suites and components change through the API without a new upload, to move a package from `testing` to `stable`. A repository holds at most 64 suites; a suite exists while a file is listed in it. A package of architecture `all` is listed under every architecture.

## Remote or virtual: who signs, what is listed

APT checks the signature of every index, so the class decides whom the client trusts.

| | Remote | Virtual |
|---|---|---|
| Signed by | the upstream: Quader passes its release files byte for byte | Quader, with the virtual repository's own key |
| The client trusts | the archive's keys, which every Debian and Ubuntu host has | the virtual repository's key, which you add from `signing-key.asc` |
| Lists | what the upstream lists now | what its members list and their rules admit |
| A version the upstream dropped | downloadable by its pool path while cached, not listed | listed while a remote member holds its file |
| A version the delivery rules refuse | listed; its download fails with `403` and no reason | not listed |

A reader who may not fill the remote (`remote.cacheFillAction: deploy`, or an endpoint without cache fill) gets an index of what the remote has cached, signed with the same key. A local repository signs with its own key. Point clients at the remote to mirror an archive without a key exchange; at a virtual repository when builds must keep installing what the upstream removed, or when the remote has delivery rules ([Curating a remote repository](../security/remote-curation.md)). Any suite of the archive works through a remote, also a flat one (`./`). Reading a virtual index needs read on every member (`403 deb_members_unreadable`); a new upload reaches it within [`deb.virtual_index_interval`](../reference/configuration.md#deb). Through a Bastion the snippets name its address; it passes the signed files unchanged.

## Search the upstream

The tab **Upstream** of a remote searches the indexes the remote holds, as `apt search` does: every word must occur in the name,
`Provides` or the short or long description; **Names only** searches name and `Provides`. A suite is searchable once a client ran
`apt update` through the remote, or after **Read the index** at a suite, component or architecture. For a suite the tab does not list
yet, **Read the index** stands beside the **Suite** field. The read verifies the release with the **Upstream keys** and fetches the
level's `Packages` and `Translation-en`. It is a row on the tab **Downloads**, charged to you
([Downloads into a remote's cache](../administer/remote-downloads.md)); trixie's `main` and `amd64` (about 21 MB) took 17 seconds.
The tab **Upstream** of a remote searches the indexes the remote holds, as `apt search` does: every word must occur in the package's
name, its `Provides`, or its short or long description; **Names only** searches the name and `Provides` alone. A suite is searchable once
a client ran `apt update` through the remote, or once you chose **Read the index** at the suite, a component or an architecture (or beside
the **Suite** field, for a suite the tab does not list yet). The read fetches the suite's signed release, verified with the
**Upstream keys**, and the level's `Packages` with the architecture `all` and its `Translation-en`; a suite reads the components and
architectures of the mirror settings, by default `main` and `amd64`. A component or an architecture the suite's release names but no
one has read yet is listed with *not read yet* and a **Read the index** of its own. It is a row on the tab **Downloads**, charged to you
([Downloads into a remote's cache](../administer/remote-downloads.md)), and the tab shows its progress in place until it is read.
A read of trixie's `main` and `amd64` (about 21 MB) took 17 seconds in Quader's measurement.

## Keys and clocks

Every `Release` is dated a minute behind the database's clock. A client whose clock trails by about a minute or more fails with `not valid yet` or a failed signature check: keep clients on synchronized time.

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

Quader cannot tell which clients replaced their key file: announce a promotion. **Import a key** takes an Ed25519 key, or RSA of at least 3,072 bits, without expiry, as the next key; send it with `curl` to keep the secret key out of a browser. Private keys are sealed with the stored-secret key ring: whoever holds it and a copy of the database can sign for every Debian repository.

## Settings

**Who:** the project's Owner, and holders of `repositories:write-config`; **Signing keys** and **Indexes** need manage on the repository, also without reading its configuration

A local or virtual repository gets its first key when it is created. Its sections **Signing keys** and **Indexes** show the keys and each suite's state: **current**, **pending** or **failed** with a reason, such as `no_signing_key` after a restore. **End of life** names the release of Debian or Ubuntu a suite such as `bookworm` names, and whether it is supported. **Rebuild all indexes** rebuilds every suite from the stored rows. The format's own settings are in **Debian (APT) settings**:

| Class | Setting | Default | What it does |
|---|---|---|---|
| Local, virtual | **Architectures** | `amd64`, `arm64` | Indexes built for each; stored files add theirs |
| Local, virtual | **Compression**, **Origin**, **Label** | none, `quader`, the key | `xz` beside gzip; the `Origin` and `Label` of every `Release` |
| Virtual | **Suites**, **Components** | none, `main` | Suites served besides those of the local members; the components merged |
| Remote | **Upstream keys** | the archive's, for a preset | The archive's public keys; with them Quader verifies every release before it stores it |
| Remote | **Suites**, **Components**, **Architectures**, **Translations**, **Source packages** | none, `main`, `amd64`, `en`, off | What a mirror copies; **Suites** is required |

A remote offers **Debian** (the default), **Debian security updates**, **Ubuntu**, **Ubuntu security updates** and **Ubuntu ports**; each brings its archive keys. A remote of another archive verifies nothing until you paste its keys as a `PGP PUBLIC KEY BLOCK`, and cannot be a mirror or a virtual member without them:

```shell
gpg --no-default-keyring --keyring /usr/share/keyrings/example-archive-keyring.gpg --export --armor > archive.asc   # example: the archive's keyring
```

Compare the fingerprints the repository shows with the ones the archive publishes. When the archive adds a signing key, add it first: a release no key verifies answers `502`. The cache periods are 600 seconds for metadata and 300 for "not found".

In the mode **Mirror** ([Mirror](../administer/remote-repositories.md#mirror)) a remote copies the named suites, components and architectures, so `apt-get` works while the archive is away. Name what your clients ask for: `Contents`, `dep11`, installer indexes and `.udeb` files stay pull-through. A mirror of `deb.debian.org` needs package patterns that start with a literal part, or a storage limit. The installation's timings are the keys of [`deb`](../reference/configuration.md#deb).

After a restore, a package file deleted or a key retired since the restore point is withheld until an administrator reinstates it or confirms the deletion ([Backup and restore](../operate/backup-and-restore.md)).

## Vulnerabilities

Quader checks every package file against Debian's advisories by its source package and version, in the release its suite names:
`libssl3` with `Source: openssl (3.0.11-1)` in `bookworm-security` is checked as `openssl` `3.0.11-1` of Debian 12. A suite names a
release when its name before a `-` or `/` is a Debian codename (`bookworm`, `trixie-security`). A version only in `stable`, `testing`,
`sid`, an Ubuntu suite or a name of your own reads **No release** and is not checked.

A local repository's names count as your own, so public advisories do not apply; one that holds copies of Debian's packages sets
`vulnerabilities.matchPublicAdvisories` to `always` ([Management API](../reference/api.md#repositories)). Findings, grades and the
download block work as for every format ([Vulnerabilities](../security/vulnerabilities.md)).

## Not available

- Source packages cannot be uploaded; `deb-src` works through a remote. No `dput`, `.udeb` or debug-symbol packages.
- No nested virtual repositories, snapshots, copies between repositories, or mirror of a flat repository.
- No `Valid-Until` in Quader's releases, no external key service.
- An endpoint with exposure rules serves no Debian repository; a Bastion does.
