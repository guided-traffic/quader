# Debian and Ubuntu APT repositories

Status: specification — built (phase T-17, closed; FULL.md block D row "Debian / APT repositories"): local, remote (modes `pullThrough` and `mirror`) and virtual repositories for
`apt` and `apt-get` on Debian and Ubuntu; what stays is in [Deferred](#deferred) and in the gaps below.
[R-DEB-036](#r-deb-036--the-upstream-catalogue-and-the-delivery-rules-of-a-debian-remote), the upstream catalogue and the delivery
rules of a Debian remote (T-24, [remote-curation.md](../remote-curation.md)), is built, since 2026-12-10 with the long descriptions in
the search and **Read the index**
([Q-CUR-269](../remote-curation.md#q-cur-269--debians-long-descriptions-come-from-translation-en-and-from-a-packages-records-own-lines-under-apts-description-md5),
[Q-CUR-270](../remote-curation.md#q-cur-270--read-the-index-is-a-row-of-the-download-queue-charged-to-who-starts-it-parsed-in-its-run)).

This page specifies how Quader serves APT repositories: the format `deb` for local, remote and virtual repositories in the
Debian repository format; how a local repository takes `.deb` uploads and lists them in suites and components; how Quader
builds the repository-wide indexes (`Packages`, `Release`) as signed, consistent snapshots in a job and serves them by hash
across replicas; where the signing keys live, how they rotate and how clients learn them; how a remote repository passes an
upstream's signed release documents through byte for byte, verifies them against configured keys and serves every index file
by the hash its release names; what a mirror of an APT archive keeps; how a virtual repository merges its members into one
index that Quader signs; the limits on untrusted package and index content; operation on interchangeable replicas; and the test
suites. Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, virtual resolution, remote request path, mirror engine, bounds, throttling, the reindex operation | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-016 to R-REPO-029, R-REPO-041, R-REPO-048, R-REPO-050 to R-REPO-059) |
| Items, blobs, the upload pipeline, generated items, trash can, garbage collection | [storage.md](../storage.md) (R-STOR-003 to R-STOR-005, R-STOR-012, R-STOR-018, R-STOR-022 to R-STOR-024, R-STOR-039) |
| Credential sources, challenges, tokens, anonymous access | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, patterns, evaluation, ownership, virtual gate | [authorization.md](../authorization.md) (R-AUTHZ-005 to R-AUTHZ-009, R-AUTHZ-016, R-AUTHZ-018) |
| Format contract, job-built indexes, jobs, stored-secret key ring, untrusted input, read budget | [architecture.md](../architecture.md) (R-ARCH-008 to R-ARCH-012, R-ARCH-016, R-ARCH-021, R-ARCH-027, R-ARCH-028) |
| Export classes, revision columns, revocation journal replay, restore without remote caches | [backup-and-restore.md](../backup-and-restore.md) (R-BAK-004, R-BAK-008, R-BAK-022, R-BAK-024) |

Covers: [formats/debian.md](../../features/formats/debian.md) (`PKG-DEB-*`); the section [Catalog coverage](#catalog-coverage)
lists every entry with what this phase builds, what stays in FULL.md and what is not offered.

External references, normative wherever this page does not say otherwise:
[Debian repository format](https://wiki.debian.org/DebianRepository/Format),
[Debian Policy, control files](https://www.debian.org/doc/debian-policy/ch-controlfields.html),
[deb(5)](https://manpages.debian.org/stable/dpkg-dev/deb.5.en.html),
[deb-version(7)](https://manpages.debian.org/stable/dpkg-dev/deb-version.7.en.html),
[sources.list(5)](https://manpages.debian.org/stable/apt/sources.list.5.en.html),
[apt-secure(8)](https://manpages.debian.org/stable/apt/apt-secure.8.en.html),
[apt_auth.conf(5)](https://manpages.debian.org/stable/apt/apt_auth.conf.5.en.html),
[OpenPGP, RFC 4880](https://www.rfc-editor.org/rfc/rfc4880) and [RFC 9580](https://www.rfc-editor.org/rfc/rfc9580).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<base>` | Quader's public base URL of the endpoint the request arrived on; `https://quader.example.com` in examples (# example) |
| `<repo URL>` | `<base>/api/deb/<projectKey>/<repoKey>`, the URI of an APT source line, without a trailing slash; route paths below are relative to it |
| `<suite>` | a suite (distribution) name as APT names it in a source line: `stable`, `bookworm`, `noble-updates` (# example) |
| `<component>`, `<arch>` | a component (`main`) and an architecture (`amd64`, `arm64`, `all`) (# example) |
| `$QUADER_TOKEN` | a Quader token (`qdr_pat_…`, `qdr_sat_…` or `qdr_cit_…`, INV-8) |

Project and repository keys used in examples (# example): the project `web` with `deb-local` (local), `debian` (remote of
`https://deb.debian.org/debian/`, mode `pullThrough`), `debian-mirror` (remote of the same upstream, mode `mirror`) and `apt`
(virtual over `deb-local` and `debian`, deploy target `deb-local`). A source line therefore reads
`deb [signed-by=/etc/apt/keyrings/quader-web-apt.asc] https://quader.example.com/api/deb/web/apt stable main`.

Priorities: every requirement below is **P2** (block D of the roadmap), built now because the owner set the APT registry as
task T-17 of the owner (2026-11-07); what this phase leaves to FULL.md is in [Deferred](#deferred).

## Client and library behaviour this page relies on

<details>
<summary>Verified against the real clients on 2026-11-08, and what is not verified yet</summary>

Verified by the two reviews of the plan with probe scripts in containers (`debian:13`: APT 3.0.4 with `sqv` 1.3.0; `debian:12`:
`gpgv` 2.2.40; `ubuntu:24.04`: `gpgv` 2.4.4; `ubuntu:22.04`: APT 2.4.15 with `gpgv` 2.2.27):

| Fact | How it was verified | Where this page uses it |
|---|---|---|
| A release signed by keys A and B updates with a keyring holding only A, only B, or both; a keyring holding only an unknown key C fails | `apt-get update --error-on=any` on Debian 13 (`sqv`) and Ubuntu 22.04 (`gpgv`) | Rotation by co-signing (R-DEB-017, Q-DEB-11) |
| Served an older `Date` after a newer one, APT keeps the newer list, exits 0 and prints nothing | Date now − 3600 s after a current one; again on 2026-12-22 with APT 3.0.4 and 2.6, where the install of a package only the newer list knows fails with 404 ([Q-ARCH-1543](../architecture.md#q-arch-1543--post-restore-runs-every-fix-up-that-does-not-repair-the-export-the-full-index-builds-included)) | Rollback protection is per client only (R-DEB-019, H-624) |
| APT refuses a `Release` `Date` more than 10 s ahead of the client clock ("not valid yet"); +5 s passes, +30 s fails | Dates now + 5 s, + 30 s, + 600 s | Dates trail the database clock (R-DEB-010, Q-DEB-30) |
| `sqv` refuses a signature created after the client's now (2 s ahead fails); `gpgv` accepts + 5 s | Signatures 1, 2, 3, 5 s ahead | Signature times trail the database clock (R-DEB-016, Q-DEB-30) |
| `sqv` refuses a signature made before its key's creation time | A key created 30 s in the future, a key created after its signature | Key creation time one hour back (R-DEB-015, Q-DEB-30) |
| Ed25519 as public-key algorithm 27 (RFC 9580), as the OpenPGP module v1.5.2 writes it by default, is unreadable for GnuPG 2.2.27, 2.2.40 and 2.4.7 ("unsupported public-key algorithm (27)"); algorithm 22 (EdDSALegacy) verifies on all three | Keys and signatures made with the module, verified with `gpgv` | Keys are EdDSALegacy over Ed25519 (Q-DEB-10) |
| The OpenPGP module adds a random `salt@notations.openpgpjs.org` notation to each signature | Packet dump of the module's signature | Signatures are not deterministic (R-DEB-016) |
| Debian 13's archive keyring holds 9 certificates and is 75,839 bytes armored | The keyring file of `debian:13` | The bound of `deb.upstreamKeys` (R-DEB-020) |
| For a flat source `deb <url> ./`, APT requests `<url>/./InRelease` | `apt-get --print-uris` on Ubuntu 24.04 | The flat root (R-DEB-003, Q-DEB-39) |
| `sqv` and `gpgv` read the module's algorithm-22 signatures: with keys made by the module (v1.5.2; EdDSALegacy, key created now − 1 h, `Date` and signature now − 60 s), one key verifies; an `InRelease` co-signed by k1 and k2 (`clearsign.EncodeMulti`) verifies with a keyring of k1 or of k1 and k2; a `Release.gpg` alone (`ArmoredDetachSign`, no `InRelease`) verifies; a foreign keyring fails | `apt-get update --error-on=any` on Debian 13 (`sqv` 1.3.0), Debian 12 (`gpgv` 2.2.40), Ubuntu 24.04 (`gpgv` 2.4.4) and Ubuntu 22.04 (`gpgv` 2.2.27) | R-DEB-015 to R-DEB-017, Q-DEB-10, Q-DEB-11 |
| `sqv` checks the signing key against its binding self-signature at the data signature's time and refuses a data signature older than every binding self-signature ("Signing key … is not bound: No binding signature at time …"), even when the key's creation time is older; `gpgv` accepts it | A key created an hour back whose only self-signature is fresh, signing at now − 60 s | The self-signature carries the key's creation time; signatures wait for `BoundSince` (R-DEB-015, R-DEB-016, Q-DEB-40) |
| The OpenPGP module v1.5.2 requires `github.com/cloudflare/circl` v1.6.3; the OpenPGP module and `github.com/ulikunitz/xz` v0.5.17 are BSD-licensed, `circl` v1.6.3 is BSD-3-Clause | `go mod graph` and the modules' licence files | Q-DEB-24 |
| The signer of `internal/openpgp` (built 2026-11-08, stage 1 of T-17) makes documents the four clients accept: an `InRelease` (`ClearSign`) and a `Release.gpg` alone (`DetachSign`) by one key, co-signed by two keys with a keyring of the first or of the second, and by an imported key whose only self-signature is 30 s old and which signs 29 s after the key was bound; a keyring holding another key fails with the missing key named | `apt-get update --error-on=any` against `file:` repositories with `signed-by=<armored key>` on `debian:13` (APT 3.0 with `sqv`), `debian:12`, `ubuntu:24.04` and `ubuntu:22.04` (all with `gpgv`) | R-DEB-015 to R-DEB-017, Q-DEB-40 |
| The counting stub archive (`test/debstub`) is read by the same four clients: its `InRelease` as `gpg` frames it (the signed text lacks the final line ending), its indexes, the flat directory `deb <url> binary/`, the flat root `deb <url> ./` and the suite `testing` with `contrib`; `apt-get install` of its packages installs them and the installed script prints its line. A flat directory's Release names `Suite: binary`, or APT warns "Conflicting distribution" | `apt-get update --error-on=any` and `apt-get install` against `file:` copies of the stub's tree on the four images | R-DEB-035, Q-DEB-73 |
| `internal/openpgp` accepts Debian 13's archive keyring as `deb.upstreamKeys`: package `debian-archive-keyring` 2025.1 holds 9 certificates, 55,918 bytes binary and 75,803 bytes armored without armor headers (75,839 with the headers of `gpg --enarmor`) | The keyring file of `debian:13` through `ParseCertificates` | R-DEB-020, R-DEB-034 |

Not verified, and to be proven by the package that builds the mechanism:

- `sqv`'s exact tolerance below 2 s; the thresholds at which a client clock that trails the database fails (about 60 s on `sqv`,
  about 70 s on `gpgv`, R-DEB-010) are derived from the verified limits above, not measured;
- which suites of `deb.debian.org` publish pdiffs, and how APT treats a pdiff it cannot fetch (R-DEB-023);
- whether APT follows a redirect of `/./` (the flat root is served without one, Q-DEB-39);
- the speed of the xz writer on a merged index of 50 MB (WP8's bound test runs with `compression: ["xz"]`).

</details>

## Requirements

### R-DEB-001 · The format `deb`, its classes and the repository address
Priority: **P2** · Covers: PKG-DEB-001

Quader MUST offer the format `deb` for all three repository classes of INV-5. One format serves Debian, Ubuntu and every other
archive in the Debian repository format; its clients are `apt`, `apt-get` and every tool that reads an APT source (Q-DEB-1).

Format registration (R-REPO-003):

| Fact | Value |
|---|---|
| ID, display name, layout | `deb`, `Debian (APT)`, `deb` |
| Classes | `local`, `remote`, `virtual` |
| Protocol base path | `/api/deb/{project}/{key}/` |
| Upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)) | Debian (`debian`, `https://deb.debian.org/debian/`, the default), Debian security updates (`debian-security`, `https://deb.debian.org/debian-security/`), Ubuntu (`ubuntu`, `https://archive.ubuntu.com/ubuntu/`), Ubuntu security updates (`ubuntu-security`, `https://security.ubuntu.com/ubuntu/`) and Ubuntu ports (`ubuntu-ports`, `https://ports.ubuntu.com/ubuntu-ports/`, where arm64 and the other ports live), then two archives of old releases ([Q-DEB-105280](#q-deb-105280--the-archives-of-old-debian-and-ubuntu-releases-are-presets)): Debian archive (old releases) (`debian-archive`, `https://archive.debian.org/debian/`): releases Debian no longer updates; keys that have expired and releases past their `Valid-Until` are accepted, since nothing there changes any more; Ubuntu old releases (`ubuntu-old-releases`, `https://old-releases.ubuntu.com/ubuntu/`): releases Ubuntu no longer updates; no extra hosts, each with its archive's keys (Q-REPO-379); each asks a release document in its connection test: Debian's `dists/stable/Release` and `dists/stable-security/Release` ([Q-DEB-76160](#q-deb-76160--the-connection-test-asks-a-release-so-that-a-key-that-is-not-the-archives-fails-it)), Ubuntu's that of the LTS release, `dists/noble/Release` (`dists/noble-security/Release` on the security archive, [Q-REPO-630](#q-repo-630--ubuntus-presets-test-asks-the-release-document-of-the-lts-release)), the old archives' `dists/buster/Release` and `dists/eoan/Release`; the format has no probe path |
| Cache periods of a remote | metadata 600 s, not-found 300 s (Q-DEB-29) |
| Pattern subject | `name`: the binary package name |
| Package names | yes; normalization is the identity after the grammar of R-DEB-002 (upper case is refused, never folded) |
| Priority members, pin rules and namespace claims | yes; checksum files beside a file no |
| `packageOwnership` default of a local repository | `enforce` |
| Package document | none: `PackageDocumentPath` reports `ok` false, because an APT archive has no document per package; a remote answers the shadowing check from its parsed index rows (R-DEB-023, Q-REPO-270) |
| `VerifyAnnouncedDigests` | `false`: a by-hash digest is always verified because it addresses the file (the remote adapter's `DigestAddressed`, R-DEB-021); a pool file is verified when a parsed index names its digest (R-DEB-022) |
| Data port | `internal/formatdata/deb` (R-DEB-008) |
| Settings | the member `deb` of the repository document (R-DEB-008, R-DEB-024) |
| `PassThrough` | `true` ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595): a package file and a by-hash file are answered from the remote engine's answer; the parse reads an index at its plain path where its by-hash file is not stored ([Q-DEB-168](#q-deb-168--the-parse-of-a-remote-that-passes-artifacts-through-reads-an-index-at-its-plain-path)); kit check 32 |

**Address.** An APT source names the repository URL `<base>/api/deb/<projectKey>/<repoKey>` and one suite; APT appends
`dists/<suite>/…` for indexes and the `Filename` of an index entry for package files:

```text
# /etc/apt/sources.list.d/quader-web-apt.sources (deb822 form)        # example
Types: deb
URIs: https://quader.example.com/api/deb/web/apt
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/quader-web-apt.asc
```

- Every repository of every project is reached on the same host and port; no host-root binding is needed or offered for the
  format in this phase. A Bastion serves the same addresses on its own host ([bastion.md](../bastion.md#r-bas-055--debian-through-a-bastion)
  R-BAS-055).
- Raw file access (`/files/<projectKey>/<repoKey>/<path>`, INV-6) reads package files and the generated index files of a local
  repository (R-DEB-003). A raw deploy into a Debian repository answers 409, as for every format that is not served at
  `/files/` ([architecture.md](../architecture.md) Q-ARCH-223); a raw delete of a package file runs R-DEB-013, of a generated
  file answers 409 `generated_item` (Q-STOR-181).

Acceptance criteria:

- `curl -s <base>/api/v1/formats | jq '.formats[] | select(.name=="deb")'` lists the classes `local`, `remote`, `virtual`, the
  protocol base path `/api/deb/{project}/{key}/` and the five upstream presets above, `debian` the default.
- With the source above, `apt-get update` and `apt-get install quader-hello` succeed in a Debian 13 container without
  `trusted=yes` (e2e, R-DEB-035).
- `curl -X PUT --data-binary @hello.deb <base>/files/web/deb-local/pool/hello.deb` answers 409 and stores nothing.

### R-DEB-002 · Names: packages, versions, architectures, suites and components
Priority: **P2** · Covers: PKG-DEB-002

| Name | Grammar | Notes |
|---|---|---|
| Package | `^[a-z0-9][a-z0-9+.-]{1,127}$` | [Debian Policy 5.6.1](https://www.debian.org/doc/debian-policy/ch-controlfields.html#source); the package name of authorization, patterns, claims and ownership |
| Version | `[<epoch>:]<upstream>[-<revision>]`: epoch `[0-9]{1,9}`; upstream starts with a digit and holds `[A-Za-z0-9.+~-]` (a hyphen only when a revision follows, never a colon); revision `[A-Za-z0-9.+~]+`; at most 128 characters | [deb-version(7)](https://manpages.debian.org/stable/dpkg-dev/deb-version.7.en.html) |
| Architecture | `^[a-z0-9][a-z0-9-]{0,31}$`; `all` stands for architecture-independent packages; `any` and wildcards are refused | |
| Suite of a local or virtual repository | `^[a-z0-9][a-z0-9._+-]{0,63}$` (no `/`) | the `<suite>` of `dists/<suite>/` |
| Component of a local or virtual repository | `^[a-z0-9][a-z0-9._+-]{0,63}$` (no `/`) | |

- **Version order** is dpkg's ([deb-version(7)](https://manpages.debian.org/stable/dpkg-dev/deb-version.7.en.html)): the epoch
  numerically, then the upstream version and the revision, each compared by alternating runs of non-digits (letters before
  other characters, `~` before everything including the end of the string) and digits (numerically). The view's `Compare`, the
  mirror plan and `maxVersionsPerPackage` use it.
- **No pre-releases.** Debian versions carry no pre-release marker that every archive uses alike (`~` marks pre-releases and
  backports alike), so the view adapter's `Prerelease` is false for every version, the latest version of a package on the screens is its
  highest, and `includePrereleases` has no effect on the format (Q-DEB-17, [api-and-ui.md](../api-and-ui.md) Q-API-434). A release
  candidate that is the highest version (`2.0~rc1-1` above `1.9-3`) is therefore shown as the latest, without a mark; APT installs the
  same one without a pin.
- A remote repository serves what its upstream lists under any suite and component name APT can request; an upstream entry
  whose package name or version breaks the grammar is left out of the parsed rows and of a virtual merge and counted
  (R-DEB-023, R-DEB-034).

Acceptance criteria:

- Unit table of the version order, among others: `1.0~rc1` < `1.0` < `1.0-1` < `1.0+b1` < `1.1~` < `1.1` < `1:0.1`, and `2.10-3`
  equals `0:2.10-3`.
- Uploading a package whose control file says `Package: Hello` answers 422 `deb_invalid_control` naming the field `Package`; a
  version `1.0:2` (a colon without an epoch) the same naming `Version`; `distribution=Stable` answers 400 `deb_invalid_coordinate`.

### R-DEB-003 · Repository layout and request classification
Priority: **P2** · Covers: PKG-DEB-002, PKG-DEB-013

| Path below `<repo URL>` | Classes | Route kind | Content |
|---|---|---|---|
| `dists/<suite>/InRelease` | all | `Metadata` | the `Release` text with inline signatures (R-DEB-016, R-DEB-019) |
| `dists/<suite>/Release`, `dists/<suite>/Release.gpg` | all | `Metadata` | the unsigned `Release` and its detached signatures |
| `dists/<suite>/<component>/binary-<arch>/Packages.gz`, `….xz` | local, virtual | `Metadata` | the index of the suite, component and architecture (R-DEB-011) |
| `dists/<suite>/<…>/by-hash/SHA256/<hex>` | all | `Download` | an index file by its SHA-256 (R-DEB-012, R-DEB-021) |
| `dists/<suite>/<…>/<file>.deb` (`.udeb`, `.ddeb`), no by-hash path and not in a `*.diff/` directory | remote | `Download` | a package file of an archive that keeps them there ([Q-DEB-17220](#q-deb-17220--a-package-file-below-dists-is-delivered-as-one-of-the-pool)) |
| any other path below `dists/<suite>/` | remote | `Metadata` | an index file the stored release lists, a pdiff patch below a `*.diff/` directory, else 404 (R-DEB-021) |
| `pool/<…>` | all | `Download` | package files; in a local repository at the canonical path of R-DEB-008; a virtual repository resolves it by the artifact tiers (R-DEB-027) |
| `members/<member tag>/<path>` | virtual; remote, where the upstream is another Quader's virtual repository | `Download` | a package file of a member, by the member's path (R-DEB-025, R-DEB-027) |
| `<dir>/InRelease`, `<dir>/Release`, `<dir>/Release.gpg` outside `dists/` | remote | `Metadata` | the release documents of a flat repository whose source line names `<dir>/` as its suite; `<dir>` may be empty (the root, `./`) (Q-DEB-23, Q-DEB-39) |
| `<dir>/<index name>` outside `dists/`, where the file name is an index name: `Packages`, `Sources`, `Contents-<arch>`, `Translation-<lang>`, `Index` of a `*.diff/` directory, each optionally with `.gz`, `.xz`, `.bz2`, `.lzma` or `.zst` | remote | `Metadata` | an index file of a flat repository (R-DEB-021) |
| `<dir>/<file>` outside `dists/` with any other file name | remote | `Download` | a package file of a flat repository, or its index file by hash at `<dir>/by-hash/SHA256/<hex>` (also `SHA512`, R-DEB-021) |
| `signing-key.asc` | all | `Computed` | the public keys clients trust (R-DEB-018) |
| `upload/<file>` (`PUT`) | local; virtual with a deploy target | `Upload` | R-DEB-006, R-DEB-028 |

- **Classify.** A path below `pool/` or `members/<member tag>/` whose file name has the form `<package>_<version>_<arch>.<ext>`
  belongs to the package and the version of its name (the version without its epoch, which file names omit). The architecture and the
  extension are read whatever their case, so `hello_1.0_amd64.DEB` of an upstream that ignores case is a file of `hello` too
  ([Q-DEB-11860](#q-deb-11860--a-pool-files-name-is-read-whatever-its-case)). A package file below `dists/` is classified the same way. Every other path
  (release documents, index files, by-hash files, `signing-key.asc`) belongs to no package: it is a coordinate of the
  repository without a package name, which only grants without package patterns cover (R-DEB-004, Q-DEB-20). A pool path whose
  file name does not follow the form has no package and gets the part of its file name before the first `_` as its routing
  name, so that patterns and claims still protect it (R-REPO-003), on a remote addressed directly too: one whose routing name a
  `global` claim covers, or that is no Debian package name, answers 404 there ([nuget.md](nuget.md) Q-NUGET-266). A binary package file (`.deb`, `.udeb`,
  `.ddeb`) of such a name is marked (`PathInfo.Unnamed`), so that a remote's rules decide it by what its index names (R-DEB-036).
- Classification is by path and file name only, never by stored state (R-ARCH-008): a `.deb` in a flat directory is a package
  file, an index name in a flat directory an index file.
- **The flat root.** For `deb <repo URL> ./` APT requests `<repo URL>/./InRelease` (verified, see
  [Client and library behaviour](#client-and-library-behaviour-this-page-relies-on)). `net/http.ServeMux` would redirect a path
  with a dot segment; the dispatcher instead hands the format's routes the path as received when its first segment after the
  repository address is `.`, and the format reads a leading `./` as the root flat directory. Any other dot or empty segment
  answers 400 `invalid_path` (Q-DEB-39, Q-ARCH-385).
- Local and virtual repositories answer 404 for any path below `dists/` that is not a file of their published generation, a package file included; no
  path below `dists/` is ever an upload target (R-ARCH-012). The route table has one route per path shape, not one per class
  (`deb.dists.get`, `deb.dists.by_hash`, `deb.pool.get`), because the format's `Match` is blind to the class of the repository and two
  routes that overlap in path would match one request twice; the decision "not a file of the generation" is the handler's
  (Q-DEB-45).
- Release documents and index files of a local or virtual repository are generated items (R-DEB-010); package files are items
  of the upload pipeline; a remote's files are cache entries (R-REPO-025).

Acceptance criteria:

- The route table's examples (R-ARCH-010 check 1) cover every row; `Classify` maps `pool/h/hello/hello_2.10-3_amd64.deb` to
  package `hello`, version `2.10-3`, `dists/stable/pool/stable/amd64/hello_2.10-3_amd64.deb` to the same, and
  `dists/stable/main/binary-amd64/Packages.gz` to no package.
- `GET <repo URL>/dists/stable/main/binary-amd64/Packages.bz2` of a local repository answers 404.
- `Classify` maps `binary/quader-hello_1.0_all.deb` of a remote to a package file and `binary/Packages.gz` to an index file;
  `GET <repo URL>/./InRelease` of a remote whose `remote.url` is a flat directory answers its `InRelease` without a redirect, and
  `GET <repo URL>/a/./b` answers 400.

### R-DEB-004 · Permissions per operation
Priority: **P2** · Covers: quader-only

The coordinate of every request and the actions it needs (R-AUTHZ-007 rules; this table joins it for the format):

| Client operation | Coordinate | Actions | Ownership |
|---|---|---|---|
| `apt-get update`: release documents, index files, by-hash files; `signing-key.asc` | repository path without a package (only grants without package patterns cover it, Q-DEB-20) | `read` | — |
| The same on a virtual repository | as above, on the virtual repository and on every member (R-DEB-027) | `read` | — |
| Package file download (`apt-get install`, `apt-get download`, `apt-get source` through a remote) | name, path | `read`; a remote fill also its `cacheFillAction` (R-AUTHZ-008) | — |
| `members/<member tag>/<path>` on a virtual repository | the member's coordinate | `read` on the virtual repository (gate) and on the member; a remote member's `cacheFillAction` for a fill | — |
| Upload of a new package file | name, version | `deploy`; for the first version of the name in the repository also the shadowing check (R-REPO-048) | yes |
| Upload of the same bytes again (adds coordinates) | name, version | `deploy` | yes |
| Upload of other bytes for a stored package, version and architecture | — | refused by the format: 409 `deb_version_exists` (Q-DEB-4) | — |
| Coordinates of a stored file: adding / removing (R-DEB-009) | name, version | `deploy` / `delete` | yes |
| Delete a package file | name, path | `delete` | yes |
| Index state, with or without waiting (R-DEB-014) | repository level | `read` | — |
| Reindex (R-REPO-016) | repository level | as R-REPO-016 (`manage`) | — |
| Signing keys: list and public certificates / create, promote or remove the next key, confirm or reinstate a withheld key (R-DEB-015, R-DEB-017, R-DEB-032) | repository level | `read` / `manage` | — |

- Index paths carry no package because an index lists every package of its suite: a grant narrowed to package patterns would
  otherwise read the names, versions and control data of packages it may not read. A principal with only package-scoped `read`
  can download the package files it may read but cannot use the repository as an APT source (Q-DEB-20).
- Raw access through `/files/` maps as R-AUTHZ-007 says; generated files are read-only (Q-STOR-181).

Acceptance criteria (`TestR_AUTHZ_007_DebActionMap`, one test per row, principals with exactly the action against one without
it, repositories with `packageOwnership: off`):

- With `read` and `deploy` but not `delete` on `deb-local`, an upload succeeds, adding a coordinate succeeds, removing one answers
  403 and `DELETE <repo URL>/pool/…` answers 403.
- A principal with `read` on `deb-local` narrowed to `packages.include: ["acme-*"]` gets 404 for `dists/stable/InRelease` and 200
  for `pool/a/acme-tool/acme-tool_1.0_amd64.deb`.
- With `read` but not `manage`, `POST …/signing-keys` answers 403 and `GET …/signing-keys` 200 (R-API-089).

### R-DEB-005 · Errors and response headers
Priority: **P2** · Covers: quader-only

APT shows the status line of a failed request and does not read bodies; other tools (`curl`, CI scripts) do. The format's
`WriteError` (R-ARCH-008) therefore answers standard status codes with the problem details of R-ARCH-023 and these codes:

| Status | Code | When |
|---|---|---|
| 400 | `deb_distribution_required`, `deb_invalid_coordinate`, `deb_invalid_file_name`, `invalid_path` | upload parameters (R-DEB-006); a dot segment other than the flat root (R-DEB-003) |
| 403 | `deb_members_unreadable` | a virtual's index read by a caller who cannot read every member (R-DEB-027) |
| 404 | `deb_not_in_release`, `deb_no_upstream_keys` | a remote index path the stored release does not list (R-DEB-021); `signing-key.asc` of a remote without keys (R-DEB-018) |
| 405 | `no_deploy_target` | an upload through a virtual repository without a deploy target, to a caller with `read` on it (R-DEB-028, [Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)) |
| 409 | `deb_version_exists`, `deb_filename_conflict`, `deb_index_full`, `generated_item`, `reindex_running` | R-DEB-006, R-DEB-009, R-DEB-013, R-DEB-014, R-DEB-015, R-DEB-017, R-DEB-032 |
| 413 | `payload_too_large` | a bound of R-DEB-034 (the code of the bounded readers, `untrusted.TooLarge`, Q-DEB-44) |
| 413 | `deb_control_too_large` | control data past a bound of R-DEB-007 ([Q-DEB-73920](#q-deb-73920--control-data-past-a-bound-has-a-code-of-its-own)) |
| 507 | `quota_exceeded` | an upload to a repository or project at its storage quota, refused before the body ([storage.md](../storage.md) R-STOR-029) |
| 422 | `deb_invalid_archive`, `deb_invalid_control`, `deb_unsupported_compression`, `deb_upstream_keys_required` | R-DEB-007, R-DEB-015, R-DEB-020, R-DEB-024 |
| 501 | `deb_not_implemented` | a route whose work package is not built yet (the skeleton of WP0) |
| 502 | `deb_upstream_signature_invalid`, `deb_release_invalid`, `deb_index_mismatch`, `upstream_integrity_mismatch`, `upstream_digest_missing` | R-DEB-019 to R-DEB-022 |
| 503 | `shadow_check_unavailable` | a first upload whose shadowing check is undetermined (R-DEB-023, R-REPO-048) |
| 503 | `unavailable` | a remote's address changed while its release was fetched from the one before (R-DEB-019); `Retry-After: 1` |

Response headers:

| Files | `Content-Type` | `Cache-Control` |
|---|---|---|
| `InRelease`, `Release` | `text/plain; charset=utf-8` | `private, max-age=0, must-revalidate` |
| `Release.gpg` | `application/pgp-signature` | as above |
| `Packages.gz`, `Packages.xz` at their plain path | `application/gzip`, `application/x-xz` | as above |
| by-hash files, package files | by file type; `.deb` is `application/vnd.debian.binary-package` | `private, max-age=31536000, immutable` |
| `signing-key.asc` | `application/pgp-keys` | `private, max-age=0, must-revalidate` |

- Every file is an item or a cache entry, so `ETag` (the SHA-256), `Last-Modified`, conditional requests and `Range` follow
  [storage.md](../storage.md) R-STOR-012; APT revalidates `InRelease` with `If-Modified-Since`.
- Responses are always `private` (the anonymous principal's read cannot be asked at response time, as for npm, Q-NPM-28).
- A package file served through a virtual repository carries `Quader-Resolved-From: <memberKey>` (R-REPO-019).

Acceptance criteria:

- An upload whose body is no `ar` archive answers 422 with an `application/problem+json` body whose `code` is
  `deb_invalid_archive`.
- `HEAD` of a by-hash file answers `Cache-Control: private, max-age=31536000, immutable` and the item's `ETag`; `HEAD` of
  `dists/stable/InRelease` answers `private, max-age=0, must-revalidate`.

### R-DEB-006 · Uploading a binary package
Priority: **P2** · Covers: PKG-DEB-004, PKG-DEB-005

A package file is uploaded with one request (Q-DEB-3):

```sh
curl -fsS -u "ci-bot:${QUADER_TOKEN}" --upload-file ./hello_2.10-3_amd64.deb \
  "https://quader.example.com/api/deb/web/deb-local/upload/hello_2.10-3_amd64.deb?distribution=stable&component=main"
```

- `PUT <repo URL>/upload/<file>` with the `.deb` as body. `<file>` is informational and must end in `.deb` (400
  `deb_invalid_file_name` otherwise); Quader names the stored file itself (R-DEB-008). `distribution` is required (400
  `deb_distribution_required`), `component` defaults to `main`; both may repeat and may hold comma-separated values, at most 16
  of each per request, and the file gets every combination as a coordinate (R-DEB-009). A value outside the grammar of R-DEB-002
  answers 400 `deb_invalid_coordinate`.
- The architecture comes from the control file, never from the request.
- **Steps.** The coarse check `deploy`; the upload pipeline (admission, spool, digests, R-STOR-004); reading the control data
  (R-DEB-007); the fine check of `deploy` on the declared name and version, ownership (R-AUTHZ-018) and, for the first version of
  the name in the repository, the shadowing check (R-REPO-048); then one transaction commits the item, the package and version
  rows, the format's rows, raises `change_seq` of every suite the file is listed in and enqueues the index build (R-DEB-010).
- **Answers.** 201 for a new file; 200 when the identical bytes are stored already for the package, version and architecture, in
  which case the coordinates of the request are added to the stored ones (Q-DEB-4). The body:

```json
{
  "path": "pool/h/hello/hello_2.10-3_amd64.deb",
  "package": "hello", "version": "2.10-3", "architecture": "amd64",
  "sha256": "5f1c…",
  "coordinates": [{"distribution": "stable", "component": "main"}],
  "index": [{"distribution": "stable", "changeSeq": 42, "publishedSeq": 41}]
}
```

- **Refusals.** Other bytes for a stored package, version and architecture answer 409 `deb_version_exists`, also for a holder of
  `overwrite`: delete the file first (R-DEB-013). Another version whose file name is the same (versions that differ only by
  their epoch) answers 409 `deb_filename_conflict`. An index the file would be listed in that is full answers 409 `deb_index_full`
  (R-DEB-009).
- **No wait.** The answer is sent when the commit is durable and never waits for the index (R-ARCH-012 rule 3, Q-DEB-25). A
  client that must see the package in the index waits with the index state read of R-DEB-014, using `changeSeq` from the
  answer.
- **Upload package on the screen** ([Q-DEB-152](#q-deb-152--upload-package-on-the-screen-offers-the-repositorys-own-suites-and-components)).
  A local Debian repository, or a virtual one with a deployment target, offers **Upload package** where a NuGet repository does, to
  whoever may deploy there, with the token road of [ansible.md](ansible.md) R-ANS-061 (Q-ANS-140): the management API issues the
  browser's session a token of five minutes (`createUploadToken`, `publishPath` `…/upload/`), and the browser puts the chosen `.deb` as
  the raw body to `publishPath` with the file's name and the coordinates appended, served by the role `packages` with every check of
  this route; the dialog revokes the token once the upload answered. **Suite** and **Component** are fields with the values the
  upload is sent with: the suites of the index state (R-DEB-014) and the components the chosen suite lists are offered, the most recently
  published suite and `main` are the values a new dialog holds; several names in a field are separated by commas and sent as the route's
  comma-separated values ([Q-DEB-153](#q-deb-153--upload-package-takes-several-suites-and-components-as-names-separated-by-commas)). The result is the package, its version and architecture and the
  coordinates the file is listed in, with a link to the version; a refusal is the error notice with every fact of its problem document.
  *Built:* [deb-upload-dialog.ts](../../../web/src/app/features/repositories/content/deb-upload-dialog.ts), `ScreenPublish` of
  [handlers_upload.go](../../../internal/formats/deb/handlers_upload.go).
- **A copy is an upload of the same bytes** ([storage.md](../storage.md) R-STOR-019, R-STOR-119). Built (package M8-9):
  `VersionClosure` and `OnItemsCopied` of [copy.go](../../../internal/formats/deb/copy.go). A version is its package files, one per
  architecture, each stored at its canonical pool path (a remote's file leaves its upstream's path) and listed in the source's
  distributions and components; the target creates the ones it lacks, rebuilds its indexes and signs them with its own key
  ([Q-DEB-158](#q-deb-158--a-copied-package-file-keeps-its-coordinates-and-the-target-creates-the-suites-and-components-it-lacks)).
  A move takes the file out of the source, and a restore takes it out again
  ([Q-DEB-159](#q-deb-159--a-move-out-of-a-local-repository-is-journaled-as-a-deletion)).

  | Target holds, per file | Outcome |
  |---|---|
  | the file, same bytes | `unchanged`; it gains the source's coordinates (Q-DEB-4) |
  | the package, version and architecture, other bytes or in the trash can | `deb_version_exists`, also with `overwrite` |
  | another version's file at the path | `deb_filename_conflict` |
  | an index the file would be listed in, full | `deb_index_full`, and the copy's other files go on (R-DEB-009) |
  | nothing of the name, or only copies of fetched versions | the first own version; auto-claimed for the caller; a version a remote fetched claims nothing (R-REPO-023) |

  A source file listed in no distribution (a remote's whose index is not read yet) is refused with `deb_distribution_required`, a remote's
  file whose control data the describe job has not read yet with `not_described_yet` (R-DEB-037), and a remote's file an upload would refuse
  with `upload_would_be_refused`, the file and the reason ([Q-DEB-1170](#q-deb-1170--a-package-file-the-upload-refuses-is-marked-at-its-fill-and-stays-in-the-remote)).
  Two files a remote holds of one package, version and architecture are copied once, in the suites of both, when their bytes are the same;
  with other bytes the version is refused with `deb_version_exists`, which names both paths.

Acceptance criteria:

- The upload above answers 201 with `changeSeq` n; `GET …/index?waitFor=stable:n` then answers `publishedSeq` ≥ n, and
  `apt-get update && apt-get install hello=2.10-3` through `deb-local` succeeds.
- The same bytes again with `distribution=testing` answer 200 and list the coordinates `stable/main` and `testing/main`.
- Other bytes for `hello 2.10-3 amd64` answer 409 `deb_version_exists` for a principal with `deploy` and `overwrite`.
- `distribution=stable,testing&component=main&component=contrib` gives four coordinates; no `distribution` answers 400.

### R-DEB-007 · Reading a package file and its control data
Priority: **P2** · Covers: PKG-DEB-009, PKG-DEB-010

Built (2026-12-25, package SRF-DEBROOTSUM-1): the fields of a normalized paragraph, `MaxStoredFields` and `Listed` of
[control.go](../../../internal/formats/deb/control/control.go), `Paragraph` of [packages.go](../../../internal/formats/deb/index/packages.go).

- **Archive.** A `.deb` is an `ar` archive ([deb(5)](https://manpages.debian.org/stable/dpkg-dev/deb.5.en.html)): the first
  member is `debian-binary` holding `2.<n>` and a newline; then `control.tar`, `control.tar.gz`, `control.tar.xz` or
  `control.tar.zst`; then `data.tar` with any compression; members whose names start with `_` (signatures of package signing
  tools) may follow and are not read. Another order, a duplicate or unknown member, or a control archive in another compression
  answers 422 `deb_invalid_archive` or `deb_unsupported_compression`, and so does a control archive with a PAX global header, a sparse
  entry or an entry with two extension headers of a kind
  ([Q-ARCH-1600](../architecture.md#q-arch-1600--an-entry-of-a-tar-has-one-extension-header-of-a-kind)). The upload never decompresses the data archive: what it tells
  (the changelog, the copyright, the file list) is read after the file is stored, by a job under bounds of its own (R-DEB-039,
  Q-DEB-140), which reads the control archive's scripts as well (R-DEB-3980).
- **Control file.** An upload reads only the member `./control` (or `control`) of the control archive; it must be a regular file. It is
  one deb822 paragraph ([Debian Policy, chapter 5](https://www.debian.org/doc/debian-policy/ch-controlfields.html)):
  `Package`, `Version`, `Architecture`, `Maintainer` and `Description` are required; names follow R-DEB-002.
- **Strict syntax, because Quader copies the paragraph into its indexes** (R-DEB-034): field names match
  `^[A-Za-z][A-Za-z0-9-]{0,63}$` and appear once (compared without case); values are UTF-8 without control characters other than
  tab; a continuation line starts with a space or a tab and is not blank after it (` .` stands for an empty line of a
  description); exactly one paragraph. A violation answers 422 `deb_invalid_control` naming the field, and nothing is stored: a
  package Quader cannot index is refused, never stored unindexed (Q-DEB-4).
- **Normalized paragraph.** The fields in their order, without the fields Quader computes for an index (`Filename`, `Size`,
  `MD5sum`, `SHA1`, `SHA256`, `SHA512`, `Description-md5`), at most 1 MiB and at most 508 fields, so that the index can list it with the
  four it adds within the bound of a paragraph (R-DEB-034). A control paragraph over a bound answers `413 deb_control_too_large`; a copy of
  such a file from a remote is refused with `upload_would_be_refused` and the same reason
  ([Q-DEB-73920](#q-deb-73920--control-data-past-a-bound-has-a-code-of-its-own)). It is stored in the row of the file (R-DEB-008) and is what
  the index lists.
- **Identity.** The declared package and version are the coordinate of authorization (R-AUTHZ-005) and the package and version
  rows.
- **Properties** (read-only, below `deb.`, FMT-008): `deb.package`, `deb.version`, `deb.architecture`, `deb.source`, and one
  `deb.coordinate` value `<distribution>/<component>` per coordinate.

Acceptance criteria (unit tests over crafted files and integration over HTTP):

- A control file with two paragraphs, with a blank continuation line, with `Package` twice, or with a field name `Pack age`
  answers 422 `deb_invalid_control`; one with `Filename: ../../etc/passwd` is accepted and the index lists the canonical
  `Filename`, not the declared one.
- A control file of 508 fields is accepted and `Packages` lists it; one of 509 answers 413 `deb_control_too_large` and nothing
  is stored (`TestR_DEB_007_WhatIsStoredTheIndexCanList`, `TestR_DEB_007_ControlDataPastABoundHasItsOwnCode`).
- A package built by `dpkg-deb` with `control.tar.zst` (the Ubuntu default) and one with `control.tar.xz` (the Debian default)
  are accepted; one with `control.tar.bz2` answers 422 `deb_unsupported_compression`.
- The item API shows `deb.package=hello`, `deb.version=2.10-3`, `deb.architecture=amd64` and `deb.coordinate=stable/main`.

### R-DEB-008 · Storage model and the format's tables
Priority: **P2** · Covers: PKG-DEB-002

- **Canonical path** (Q-DEB-5): `pool/<prefix>/<source>/<package>_<version without epoch>_<architecture>.deb`, where `<source>`
  is the name in the `Source` field (without a version in parentheses) or, without one, the package name, and `<prefix>` is the
  first character of `<source>`, or its first four characters when it starts with `lib`, as the Debian archive lays out its pool.
- **Items and packages.** The package is the `Package` field (`packages.name`), the version the `Version` field with its epoch
  (`package_versions.version`); each architecture's file is an item of that version. The first file of a version is its lead
  item; a file of another architecture uploaded later joins the version in its own commit (R-STOR-039).
- **Generated items.** A local and a virtual repository hold the files of their published index generations as generated items
  (`items.generated`, no package, no version), written only by the index build (R-DEB-010, Q-ARCH-380, Q-STOR-180).
- **The format's tables** (data port `internal/formatdata/deb`). The rows are written by the storage hooks in the transaction
  that writes the items; every change of a package raises its `rev_seq` (R-ARCH-009) and every change of a suite's content its
  `change_seq`. They carry no blob reference: the items hold the blobs (R-STOR-003). The signing keys are R-DEB-015, the
  remote's rows R-DEB-023.

```sql
CREATE TABLE deb_suites (                   -- a suite of a local or virtual repository
  repo_id       bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  suite         text COLLATE "C" NOT NULL CHECK (suite ~ '^[a-z0-9][a-z0-9._+-]{0,63}$'),
  change_seq    bigint NOT NULL DEFAULT 1,   -- raised by every change of the suite's content or keys (revision column)
  built_seq     bigint NOT NULL DEFAULT 0,   -- change_seq the published generation was built from (revision column)
  generation    bigint NOT NULL DEFAULT 0,   -- number of the published generation
  release_date  timestamptz,                 -- Date of the published Release
  published_at  timestamptz,
  state         text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'current', 'failed')),
  reason        text CHECK (length(reason) <= 256),
  inputs        jsonb,                       -- virtual: fingerprint of each member's input (R-DEB-026)
  checked_at    timestamptz,                 -- virtual: last check of the members
  PRIMARY KEY (repo_id, suite)
);

CREATE TABLE deb_binaries (                 -- one row per stored package file of a local repository and per file a remote cached
  item_id        bigint PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
  repo_id        bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  package        text COLLATE "C" NOT NULL,
  version        text COLLATE "C" NOT NULL,
  architecture   text COLLATE "C" NOT NULL,
  source         text COLLATE "C" NOT NULL,
  control        text NOT NULL CHECK (octet_length(control) <= 1048576),  -- the normalized paragraph (R-DEB-007)
  index_bytes    bigint NOT NULL DEFAULT 0 CHECK (index_bytes >= 0),       -- its length as an index writes it, with the line after it; 0 for a remote's
  cached_item    bigint NOT NULL DEFAULT 0 CHECK (cached_item IN (0, item_id)),  -- item_id for a remote's file, which has a row of its own (R-DEB-037)
  UNIQUE (repo_id, package, version, architecture, cached_item)
);
CREATE INDEX deb_binaries_source ON deb_binaries (source);  -- the binaries of a source package an advisory names (Q-DEB-149)

CREATE TABLE deb_coordinates (              -- the suites and components a file is listed in (R-DEB-009)
  item_id    bigint NOT NULL REFERENCES deb_binaries (item_id) ON DELETE CASCADE,
  repo_id    bigint NOT NULL,
  suite      text COLLATE "C" NOT NULL,
  component  text COLLATE "C" NOT NULL CHECK (component ~ '^[a-z0-9][a-z0-9._+-]{0,63}$'),
  PRIMARY KEY (item_id, suite, component),
  FOREIGN KEY (repo_id, suite) REFERENCES deb_suites (repo_id, suite) ON DELETE CASCADE
);
CREATE INDEX deb_coordinates_suite ON deb_coordinates (repo_id, suite, component);

CREATE TABLE deb_index_sums (               -- what the files of an architecture add to a component's indexes, trash included (R-DEB-009)
  repo_id       bigint NOT NULL,
  suite         text COLLATE "C" NOT NULL,
  component     text COLLATE "C" NOT NULL,
  architecture  text COLLATE "C" NOT NULL,
  paragraphs    bigint NOT NULL CHECK (paragraphs >= 0),
  bytes         bigint NOT NULL CHECK (bytes >= 0),
  PRIMARY KEY (repo_id, suite, component, architecture),
  FOREIGN KEY (repo_id, suite) REFERENCES deb_suites (repo_id, suite) ON DELETE CASCADE
);

CREATE TABLE deb_generations (              -- the published and the retained generations of a suite (R-DEB-012)
  repo_id        bigint NOT NULL,
  suite          text COLLATE "C" NOT NULL,
  generation     bigint NOT NULL,
  built_seq      bigint NOT NULL,
  published_at   timestamptz NOT NULL DEFAULT now(),
  superseded_at  timestamptz,
  files          jsonb NOT NULL,             -- {"<path relative to dists/<suite>/>": "<sha256 hex>", …}
  signed_by      text[] NOT NULL,            -- fingerprints of the keys that signed it
  PRIMARY KEY (repo_id, suite, generation),
  FOREIGN KEY (repo_id, suite) REFERENCES deb_suites (repo_id, suite) ON DELETE CASCADE
);
```

- `deb_suites.change_seq` and `built_seq` are registered revision columns (R-ARCH-009): clients hold `changeSeq` values for the
  index state read (R-DEB-014), and a restore raises both by 2^32 (R-DEB-032).
- **Settings** of the member `deb` (R-REPO-004; the remote's mirror members are R-DEB-024):

| Member (`deb.…`) | Classes | Meaning | Default (proposed) | Range |
|---|---|---|---|---|
| `architectures` | local, virtual | Architectures every suite's indexes are built for; a local repository adds the architectures of its stored files | `["amd64", "arm64"]` | 1–32 names of R-DEB-002, not `all` |
| `compression` | local, virtual | Index variants besides gzip, which is always built | `[]` | subset of `["xz"]` |
| `origin` | local, virtual | `Origin` of every `Release` | `"quader"` | 1–64 characters, printable ASCII without `:` |
| `label` | local, virtual | `Label` of every `Release` | the repository key | as `origin` |
| `suites` | virtual | Suites the remote members are merged into, and suites served besides those of the local members | `[]` | 0–32 names of R-DEB-002 |
| `components` | virtual | Components merged | `["main"]` | 1–32 names of R-DEB-002 |
| `upstreamKeys` | remote | ASCII-armored OpenPGP public keys of the upstream (R-DEB-020) | `null` | at most 256 KiB, 1–32 certificates |
| `acceptExpiredKeys` | remote | An archive that no longer changes: a key that has expired since verifies what it signed while it was valid (R-DEB-020) | `false` | needs `upstreamKeys` |
| `acceptExpiredReleases` | remote | An archive that no longer changes: a release whose `Valid-Until` has passed is taken, its signature still checked (R-DEB-019) | `false` | needs `upstreamKeys` |
| `mirror` | remote | R-DEB-024 | | |

- A change of `architectures`, `compression`, `origin`, `label`, `suites` or `components` reaches the indexes with the next build: in a
  local repository it raises `change_seq` of every suite in its transaction (built 2026-12-25, package SRF-DEBROOTSUM-1,
  `IndexSettingsChanged`), in a virtual one it enqueues the build, whose fingerprint holds the repository's `serving_version` (R-DEB-026).

Acceptance criteria:

- `hello 2.10-3 amd64` (source `hello`) is stored at `pool/h/hello/hello_2.10-3_amd64.deb`, `libxml2-utils 2.9.14+dfsg-1.3 amd64`
  (source `libxml2`) at `pool/libx/libxml2/libxml2-utils_2.9.14+dfsg-1.3_amd64.deb`; `GET /files/web/deb-local/<path>` returns the
  uploaded bytes.
- A remote created without `deb` reads back `"deb": {"upstreamKeys": null, "acceptExpiredKeys": false, "acceptExpiredReleases": false, "mirror": {…the defaults of R-DEB-024…}}`; a local
  one `"deb": {"architectures": ["amd64", "arm64"], "compression": [], "origin": "quader", "label": "deb-local"}`.

### R-DEB-009 · Coordinates: suites and components of a package file
Priority: **P2** · Covers: PKG-DEB-005, PKG-DEB-006

Built (2026-12-25, package SRF-DEBROOTSUM-1): the bound of a suite's architectures and the size of an index at every write,
[bounds.go](../../../internal/formatdata/deb/bounds.go), migration
[00362_deb_index_sums.sql](../../../internal/meta/postgres/migrations/00362_deb_index_sums.sql).

- A file is listed in the `Packages` index of every suite and component it has as a coordinate, under its architecture. A file
  of architecture `all` is listed under every architecture of the suite and in the suite's `binary-all` index.
- The architectures of a suite are `deb.architectures` plus the architectures of its stored files, at most 32, a file in the trash can
  included. An index of an
  architecture without files is built empty, so that a client of that architecture can still install the suite's `all` files.
- **Changing coordinates.** Uploads add coordinates (R-DEB-006).
  `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/deb/coordinates` with
  `{"path": "pool/h/hello/hello_2.10-3_amd64.deb", "coordinates": [{"distribution": "stable", "component": "main"}]}` replaces a
  file's coordinates: an added coordinate needs `deploy`, a removed one `delete`, both with ownership (R-DEB-004). An empty list
  answers 422 `validation_failed` with the field error `invalid_value` at `/coordinates` (a file without coordinates is deleted instead). It answers 200 with the body of R-DEB-006. The decisions are taken before the transaction from the file as it was read; if the file's coordinates changed meanwhile so that the change differs, the request answers 409 `conflict` and is applied by nobody. This
  is how a package moves from one suite to another (`testing` to `stable`).
- **A change is journaled** ([Q-DEB-302](#q-deb-302--debians-files-follow-the-platforms-journal-and-its-own-event-carries-only-where-a-file-is-listed)): `deb.coordinates.changed` carries every coordinate the file has after it, whether the
  API, a second upload of the bytes or a copy onto them changed it, and a restore of an older backup sets them again (R-DEB-032).
- **Bounds.** 64 suites per repository, 32 components and 32 architectures per suite, 32 coordinates per file; more answers 422
  `validation_failed` with the field error `out_of_range` at `/coordinates` (Q-DEB-49), a change of `deb.architectures` that would take a
  suite past its bound the same at `/deb/architectures`. A change is ordered with the uploads by their commit, not by their start: whichever commits second is
  counted with the other
  ([Q-ARCH-180850](../architecture.md#q-arch-180850--a-write-that-goes-by-a-setting-shares-the-settings-lock-in-its-commit-step)).
  A request's coordinates are counted as sent, a repeated one included, before
  they are read ([Q-ARCH-1585](../architecture.md#q-arch-1585--an-upstreams-yank-reason-is-cleaned-where-the-page-is-parsed-a-debian-coordinate-list-is-counted-before-its-loop));
  the bounds of the repository and of a suite are checked in the transaction after the rows are written, so a crossing rolls the change back.
  The bound of 64 suites is counted again at the commit, one write that creates a suite after the other; a suite whose files all lie in
  the trash can counts.
- **An index has a size** ([Q-DEB-2720](#q-deb-2720--a-local-debian-repository-stores-what-its-index-build-writes-and-its-virtual-repositories-read)): what a virtual repository's merge reads of one member's index.

  | Per index: a suite, a component, an architecture with the `all` files | At most |
  |---|---|
  | packages | 500,000, half of what a merged index keeps |
  | `Packages`, uncompressed | 1 GiB |

  A write that would take an index past one (an upload, a copy, a change of coordinates) answers 409 `deb_index_full` and stores nothing.
  Its extensions are `suite`, `component`, `architecture`, `bound` (`paragraphs` or `bytes`) and `limit`; the sentence says that the limit
  is Quader's own and what helps. A file in the trash can counts until it is removed for good, so a restore from the trash is never
  refused. `deb_index_sums` keeps the numbers; no upload counts the suite's files. **Upload package** says the refusal in the reader's
  language with the index's name; a copy's report says it, and names the index under **Technical details**.
- A suite stays while a file is listed in it; a suite without files keeps its last generation with empty indexes until a
  reindex takes it away (R-DEB-014).

Acceptance criteria:

- An `all` file with the coordinate `stable/main` appears in `binary-amd64`, `binary-arm64` and `binary-all` of `stable/main`,
  with the same paragraph.
- After the coordinates of a file change from `testing/main` to `stable/main`, the next published generation of `testing` no
  longer lists it and that of `stable` does.
- A principal with `deploy` but not `delete` adds `stable/contrib` to a file and gets 403 removing `stable/main`.
- An upload, and a change of the settings, that would give a suite a 33rd architecture answers 422, stores nothing, and the suite's index
  builds on (`TestR_DEB_009_ASuitesArchitecturesAreBounded`).
- An upload, a copy and a change of coordinates into a full index answer 409 `deb_index_full` with the extensions and store nothing; a
  removal for good makes room (`TestR_DEB_009_AFullIndexRefuses`). Of two uploads for the last place one is stored
  (`TestR_DEB_009_TheSumsOfAnIndex`).

### R-DEB-010 · Index builds: a job, a consistent snapshot, a delay bound
Priority: **P2** · Covers: PKG-DEB-008

The indexes of a suite are signed and stored in several compressed variants, so they are built by a job, the exception of
[architecture.md](../architecture.md) R-ARCH-012 item 2 (Q-DEB-6):

- **The job.** Kind `deb-index`, queue `index`, `coalesce` under the key `index:<repository id>` (the key R-REPO-016 uses), enqueued
  in the transaction of every change of a suite with the delay `deb.index_delay`. An upload, a change of coordinates and a delete
  raise the suites' `change_seq` and enqueue in the transaction's pre-commit step, once per transaction, so the two rows every upload
  of the repository writes are held for the commit only ([Q-DEB-157](#q-deb-157--a-change-of-a-suite-raises-its-change_seq-and-enqueues-the-index-build-in-the-transactions-pre-commit-step)). A change during a build leaves one job waiting,
  which builds what the running one missed. An enqueue whose run time is earlier than the waiting job's moves the waiting job to
  that earlier time, so "without delay" never waits behind a delayed job (Q-ARCH-384, built in the job queue).
- **A build** takes the suites whose `change_seq` exceeds their `built_seq` (every suite for a full build) one after another
  ([Q-DEB-53720](#q-deb-53720--a-build-holds-the-keys-of-one-suite-and-one-batch-of-paragraphs-and-its-index-files-go-to-the-spool)).
  Of each it reads, in one `REPEATABLE READ` snapshot, its row, its generations and the **keys** of its files: name, version,
  architecture, component and path, no control data. The settings are read after it. It writes one index at a time
  (R-DEB-011): the paragraphs come in batches of at most 4 MiB or 2,000 files, outside every transaction, and the compressed files go
  into the replica's spool as they are written. A file removed since the snapshot is left out; its removal raised `change_seq`, so the
  next build follows. A repository without a key ends before the first index file. Once the index files are written, the build opens the
  signing keys and chooses the `Date`, both by the database's time then, so a key withdrawn meanwhile signs nothing. It signs the suite (R-DEB-016) and hands it to the **publication port** of the item store (Q-STOR-182, ADR-170), which writes every new file's blob (R-STOR-005) outside any
  transaction and then commits **one transaction** that upserts the generated items at their plain paths and at the by-hash
  paths of **every** file of the generation (also those an earlier generation stored already, so no file of the generation can be
  missing after the commit), removes the by-hash paths retention gives up (R-DEB-012), and runs the build's own writes: it
  inserts the `deb_generations` rows, marks the previous generations superseded and sets `built_seq`, `generation`,
  `release_date`, `published_at` and `state` of each suite, each only while the suite's `built_seq` is still below the
  `change_seq` the build read. A slower build of an older snapshot therefore never replaces a newer generation: its transaction
  rolls back.
- **Last-Modified.** Every item a generation writes carries the `Release` `Date` as its `modified_at`, so two generations never
  share a `Last-Modified` and APT's `If-Modified-Since` never gets a stale 304 (Q-STOR-182, R-STOR-012).
- **What readers see.** A reader sees a suite's previous generation or its new one, never a mixture, because one transaction
  publishes every file of a generation. A client that read `InRelease` before the commit fetches the index files that
  `InRelease` names by hash (R-DEB-012), on any replica. Every replica serves the same bytes: they are items, not renderings.
- **Date** (Q-DEB-30). APT refuses a `Date` more than 10 s ahead of the client's clock, and `sqv` refuses a signature made after
  the client's now (both verified). The `Date` of a new `Release` is therefore the build's PostgreSQL time minus 60 s, in whole
  seconds, and at least the previous `Date` plus one second, so it never goes backwards for a suite, also across a database
  failover. When the previous `Date` plus one second would lie more than one second after the PostgreSQL time minus 60 s (more
  than one build per second for a while), the build waits until it does not, so a `Date` is never later than the PostgreSQL time
  minus 59 s. A client whose clock trails the database's by up to 59 s accepts every `Release` and signature. One that trails by
  more fails until its clock catches up, differently per verifier (the guide's troubleshooting, R-DEB-029): on Debian 13, whose
  APT checks the signature with `sqv` before the `Date`, from about 60 s behind with "OpenPGP signature verification failed … created
  after the --not-after date … is not signed"; on the `gpgv` clients (Debian 12, Ubuntu 22.04 and 24.04), which accept a signature
  a few seconds ahead and a `Date` up to 10 s ahead, from about 70 s behind with "Release file … is not valid yet". The thresholds
  follow from the verified limits; they are not measured.
- **Failures.** A build holds no transaction while it renders, compresses, signs or writes blobs (R-ARCH-019). A failed build
  publishes nothing: the suite keeps its generation and gets `state: failed` with the reason; the job is retried by R-ARCH-016,
  and the next change enqueues again. A drain or a crash during a build releases or expires the job, and another worker builds
  from the rows. Until a build succeeds clients keep the old signed index, so a deletion or a changed coordinate does not reach them;
  above all while a key is withheld or retired without a replacement (R-DEB-032, H-622). Nothing is sent about it: the state read and the
  tab Index show it with its reason (R-DEB-014, R-DEB-030), and so do the job list and `quader_index_builds_total{outcome}`.
- **Keys and settings.** A key change (R-DEB-017) and a settings change (R-DEB-008) raise `change_seq` of every suite and enqueue
  a build without delay, so Quader re-signs at once.
- **Retention and housekeeping run only inside this job** (Q-DEB-33): the by-hash files a generation gives up are removed by the
  commit of a later build of the same repository, and the periodic task `deb-index-refresh` only enqueues a `deb-index` job (for
  a repository whose retention is due, a virtual repository whose check is due, or a remote's housekeeping, R-DEB-021); it
  deletes nothing itself. Every removal is therefore serialized with every publication under `index:<repository id>`.
- A build never reads a package file: everything it lists comes from rows.
- **Delay bound** (R-ARCH-012 item 2; measured from `deb_suites.dirty_since`, the first change no build published yet, Q-DEB-58): from the answer of an upload to the commit of a generation that lists it, p99 at most
  `deb.index_delay` + 5 s while Valkey is available and `deb.index_delay` + `jobs.poll_interval` + 5 s while it is not, for a
  local repository of 10,000 package files in three suites under ten uploads per second spread over three replicas (reference
  sizes, proposed). `quader_index_delay_seconds{format="deb"}` measures it.

Configuration (`quader.yaml`):

```yaml
deb:
  index_delay: 2s              # default (proposed); 1s–60s: wait after the first change before a build starts
  virtual_index_interval: 60s  # default (proposed); 10s–1h: least time between two builds of a virtual repository (R-DEB-026)
  by_hash_keep: 1h             # default (proposed); 10m–7d: how long a superseded generation's files stay (R-DEB-012)
  index_wait_max: 30s          # default (proposed); 1s–120s: the longest wait of an index state read (R-DEB-014)
```

Acceptance criteria:

- Fifty uploads of distinct packages into one suite, in parallel through three replicas: every package is listed in the
  published `Packages` of the suite; `generation` grows monotonically; fewer builds ran than uploads.
- A build stopped between its blob writes and its commit (fault injection) leaves the previous generation served byte for byte;
  the next build publishes.
- With Valkey stopped, an upload is published within `deb.index_delay` + `jobs.poll_interval` + 5 s.
- Every published `Release` has a `Date` at least 30 s before the PostgreSQL time of the assertion and later than the previous
  generation's; twenty key changes in five seconds publish `Date`s that are never later than the PostgreSQL time minus 59 s; the
  `Last-Modified` of `InRelease` equals its `Date`.
- A by-hash item that a test deletes between two builds is present again after the next build that lists it (the commit upserts
  every by-hash item of its generation).
- `TestR_DEB_010_DelayBound` holds the bound under the reference load in the nightly performance run (`make test-performance` with
  `QUADER_PERF_GATE=1`, [architecture.md](../architecture.md) Q-ARCH-293, Q-DEB-59), with Valkey and with Valkey stopped; per change it asserts, with
  Valkey, that every upload of a smaller load is published and the p50 (every other integration case of the local class publishes with Valkey stopped).
  Its replicas run with the product's `database.pool.max_conns` and `database.retry.max_elapsed` (the integration stack's are smaller),
  so an upload it loses is the product's and not the stack's; a read of the index state that the handler's bound cuts before the
  suite published (Q-DEB-167) is read again, and an upload not seen published within 2 minutes counts as a delay of that length and
  fails the test, so no delay leaves the percentiles.

### R-DEB-011 · Index content: Packages, Release and their variants
Priority: **P2** · Covers: PKG-DEB-006, PKG-DEB-011, PKG-DEB-014, PKG-DEB-015

- **`Packages`** of a suite, component and architecture: one paragraph per listed file, the file's normalized paragraph
  (R-DEB-007) followed by `Filename` (the canonical path; through a virtual repository the member path of R-DEB-025), `Size`,
  `MD5sum` and `SHA256`. A local repository orders the paragraphs by package name, version (dpkg order) and architecture; a
  virtual repository by member order and, within a member, in the member's own order, because it merges by streaming
  (R-DEB-025, Q-DEB-38). Equal inputs give equal bytes. The `Description` is the full multi-line value; there is no
  `Description-md5`.
- **Variants** (Q-DEB-7): `Packages.gz` always (gzip without file name and with modification time 0, so equal content gives
  equal bytes); `Packages.xz` when `deb.compression` lists `xz`. No uncompressed file, no bzip2, LZMA or zstd variant.
- `binary-all/Packages…` of every component lists the suite's `all` files.
- Local and virtual repositories build no `Sources`, `Contents-*`, `i18n/Translation-*`, per-component `Release` or pdiff files
  (Q-DEB-7, Q-DEB-28).
- **`Release`** of a suite:

```text
Origin: quader
Label: deb-local
Suite: stable
Codename: stable
Date: Sun, 08 Nov 2026 10:00:00 UTC
Architectures: amd64 arm64
Components: contrib main
Acquire-By-Hash: yes
Description: web/deb-local stable
MD5Sum:
 9a1e…  1834 contrib/binary-all/Packages.gz
 …
SHA256:
 4c2b…  1834 contrib/binary-all/Packages.gz
 …
```

  `Origin` and `Label` come from the settings (R-DEB-008); `Architectures` lists the suite's architectures without `all` (APT
  finds the `all` files in every architecture's index); every index file of the suite is listed under both checksum fields with
  its size, sorted by path, and with them the size and checksums of each `Packages` before its compression, which is not a file of the
  repository (Q-DEB-56). A local repository's `Release` has no `Valid-Until`
  ([H-624](#h-624--quaders-own-release-files-carry-no-valid-until)); a virtual repository's carries the earliest `Valid-Until` of
  the member releases it merged, when any has one (R-DEB-025, Q-DEB-32). There is no `Signed-By` field.
- `InRelease` and `Release.gpg` are R-DEB-016.

Acceptance criteria:

- The integration test parses a published `Packages.gz`: the fields of each paragraph are the uploaded control fields in order,
  then `Filename`, `Size`, `MD5sum` and `SHA256` equal to the item's; `Release` lists every index file with matching size and
  digests.
- Two full builds from unchanged rows publish byte-identical `Packages.gz` and `Packages.xz`.
- With `deb.compression: ["xz"]`, `apt-get update` in Debian 13 fetches `Packages.xz` by hash.

### R-DEB-012 · By-hash files and their retention
Priority: **P2** · Covers: PKG-DEB-013

- Every index file of a generation is also a generated item at `<directory>/by-hash/SHA256/<hex>` (the same blob), and the
  `Release` says `Acquire-By-Hash: yes`. APT then fetches every index file by its SHA-256, so the file it gets after reading an
  `InRelease` is the one that `InRelease` names, whichever replica answers and whichever generation is current by then.
- **Retention.** A by-hash file stays while a kept generation names it: the current one, the superseded ones for
  `deb.by_hash_keep` after they were superseded, and the three newest superseded ones whatever their age (Q-DEB-8, Q-DEB-51). Files no kept generation names
  are removed only in the commit of a `deb-index` job of the repository (R-DEB-010, Q-DEB-33): the next build, or the job the
  periodic task `deb-index-refresh` enqueues when a repository's retention is due and no change triggers a build.
- Only SHA-256: APT asks for the strongest hash a `Release` lists; `MD5Sum` in the `Release` serves other tools.
- A plain path serves the current generation's file.

Acceptance criteria:

- A client reads `InRelease` of generation n; three builds publish n+1 to n+3 within ten seconds; its by-hash requests for
  generation n's files answer 200 on each replica. After `deb.by_hash_keep` and a further build they answer 404, while those of the
  last three generations still answer 200.

### R-DEB-013 · Deleting packages
Priority: **P2** · Covers: PKG-DEB-006

- `DELETE <repo URL>/pool/<path>` (format route), `DELETE /files/<projectKey>/<repoKey>/pool/<path>` and the item API (R-STOR-018)
  remove a package file; it goes to the trash can (R-STOR-022) unless purged. The removal hook raises `change_seq` of every suite
  the file is listed in and enqueues the build, in order with a change of the file's coordinates
  ([Q-DEB-76730](#q-deb-76730--every-writer-of-a-package-files-coordinates-holds-the-packages-row-first)); the rows stay while the item
  is in the trash can (a build lists files that are not trashed) and go with its permanent removal, which makes room in a full index (R-DEB-009). A restore from the trash can (R-STOR-023, the
  `ItemsRestorer` hook) raises the suites' `change_seq` again. An upload of a package, version and architecture whose file is in the trash can is refused with
  409 `deb_version_exists` ("is in the trash; restore it, or upload the package under a new version"), as Go and Helm refuse it.
- The deletion writes the audit event `deb.package.deleted` in its transaction; so does a move to another repository, whose removal
  takes the file out of every suite of the source. The journal entry is the file's own event's (R-DEB-032)
  ([Q-DEB-159](#q-deb-159--a-move-out-of-a-local-repository-is-journaled-as-a-deletion)).
- Two architectures of a version deleted apart are independent: the version stays in the trash can until its last file there is purged
  ([Q-STOR-857](../storage.md#q-stor-857--the-item-store-tells-a-hook-what-another-file-still-holds)).
- Removing the last file of an architecture leaves that architecture's index while the architecture is in `deb.architectures`
  or another file has it.
- A generated item cannot be deleted (409 `generated_item`, Q-STOR-181); a virtual repository answers 405 (R-STOR-018).

Acceptance criteria:

- After `DELETE <repo URL>/pool/h/hello/hello_2.10-3_amd64.deb`, the next generation does not list it and `apt-get install
  hello=2.10-3` fails with "Version '2.10-3' for 'hello' was not found"; after a restore from the trash can it is listed again.
- `DELETE /files/web/deb-local/dists/stable/InRelease` answers 409 `generated_item`.

### R-DEB-014 · Index state and recalculation
Priority: **P2** · Covers: PKG-DEB-016

The state is the shared index state of [api-and-ui.md](../api-and-ui.md) R-API-090 (since 2026-12-17, package RPM-2): each suite is a
unit, and what only a suite has stands in its member `deb`. The screen is the shared panel of R-UI-291.

| Method and path | Purpose | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/index` (R-API-090) | Each suite's state and, in `deb`, the components its published generation lists (a virtual repository answers too, Q-DEB-66; Q-DEB-152) | `read` on the repository |
| The same with `?waitFor=<suite>:<changeSeq>[,…]` | Waits until every named suite's `publishedSeq` reaches its value, or `deb.index_wait_max` passed; a number above the suite's `changeSeq` is not waited for ([Q-API-628](../api-and-ui.md#q-api-628--a-wait-for-a-number-the-unit-has-not-been-given-ends-at-once)), nor is a suite whose build has failed while no build runs or is due ([Q-API-28600](../api-and-ui.md#q-api-28600--a-wait-for-an-index-ends-when-its-build-failed-and-none-is-due)); answers the state either way. A virtual repository has no change number of its own: `waitFor` answers 422 `validation_failed` | `read` |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/reindex` | A full build ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-016): every suite rebuilt from the rows, suites without files taken away, rows of items that no longer exist removed; for a virtual repository the members read again | as R-REPO-016 |

```json
{
  "units": [
    {"unit": "stable", "changeSeq": 42, "publishedSeq": 42, "generation": 17,
     "publishedAt": "2026-11-08T10:00:00Z", "state": "current", "signedBy": ["3F2A…9C0D"], "deb": {"components": ["contrib", "main"]}},
    {"unit": "testing", "changeSeq": 9, "publishedSeq": 8, "generation": 5,
     "publishedAt": "2026-11-08T09:58:12Z", "state": "pending", "deb": {"components": ["main"]}}
  ]
}
```

- **A virtual repository's members** (H-727). Each suite of a virtual repository carries `deb.memberReleases`: for each remote member, in member
  order and named as `virtual.members` names it, the `Date` of the release of the suite that the last successful build merged
  (`deb_suites.inputs`), `[{"member": "debian", "date": "2026-11-19T08:00:00Z"}]`. A member frozen on an old release shows there, since a
  build that cannot ask its upstream merges the stored copy and fails nothing. The member list is configuration (R-REPO-010): the field goes
  to a caller who may read it and is absent for anyone else and for a local repository.
- **A recalculation takes away a suite without files.** While a file in the trash can still belongs to it, the suite is no longer
  published but keeps its place, and counts to the 64, so that a restored file is listed where it was. No state, no virtual repository and
  no change of the settings or the keys names such a suite; the recalculation after its last file is purged removes it
  ([Q-DEB-76740](#q-deb-76740--a-suite-taken-away-keeps-its-row-while-a-file-in-the-trash-can-names-it)).
- **A remote repository** answers no unit and, in `upstream`, the suites it holds
  ([Q-DEB-30090](#q-deb-30090--a-debian-remote-names-the-suites-it-holds-with-the-end-of-life-of-their-releases)):
  `{"units": [], "upstream": [{"unit": "bullseye", "publishedAt": "2026-08-31T10:00:00Z", "storedAt": "2026-12-27T06:11:00Z", "release": {…}}]}`.
- **The release a suite names** ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-056,
  [Q-VULN-340](../vulnerability-scanning.md#q-vuln-340--a-charts-kubeversion-is-read-from-its-facts-and-a-debian-suite-is-judged-by-its-codename)).
  A suite whose name before `-` or `/` is the codename of a release of Debian or Ubuntu in the end-of-life data (`bookworm`,
  `bullseye-security`, `jammy-updates`) carries `deb.release`, the shape of a runtime of R-VULN-039:
  `{"product": "debian", "name": "Debian 11", "declared": "bullseye-security", "state": "end_of_life", "since": "2026-08-31"}`, judged on
  the server's day; `supported` while the release is. An own name (`stable`, `internal`), `testing`, `sid` and a suite before the data's
  first import have none. A fact, not a gate: nothing is refused for it. The screen says it in the suite's row (Q-UI-1850).
- The wait holds no transaction: it reads the suite rows at most every 250 ms. It is a read and no upload waits for it
  (Q-DEB-25). It ends at nine tenths of the time `api.handler_timeout` leaves the request at the latest, so the read answers the state it
  reached, never 503 `handler_timeout`, whatever `deb.index_wait_max` says
  ([Q-DEB-167](#q-deb-167--an-index-state-reads-wait-ends-before-the-handlers-bound)).
- The reindex endpoint is built with this phase; a format without a job-built index answers 422 `not_applicable` until its own
  rebuild exists (R-REPO-016).
- **A reindex and the automatic build share one key** (Q-ARCH-384). A reindex while an automatic build of the repository is
  waiting upgrades that waiting job to a full build and moves it to now; it answers 202 with that job. Only a reindex that meets a
  waiting or running reindex (a full build requested through this endpoint) answers 409 `reindex_running`. A reindex while an
  automatic build runs waits as the one job behind it.

Acceptance criteria:

- An upload's `changeSeq` n: `GET …/index?waitFor=stable:n` answers within the delay bound of R-DEB-010 with `publishedSeq`
  ≥ n; for a number above the suite's `changeSeq` it answers the current state at once
  (`TestR_DEB_014_WaitForANumberTheSuiteHasNotBeenGivenAnswersAtOnce`, integration `deblocal`).
- A `waitFor` that no build answers in time, under a handler bound shorter than `deb.index_wait_max`, answers 200 with the state before
  the bound (`TestR_API_090_AWaitForAnswersTheStateBeforeTheHandlerBound`, unit, 0.3 s).
- After a build of `apt`, its `stable` names `debian` in `deb.memberReleases` with the `Date` of the release `debian` stored, and not
  `deb-local`; a principal with `read` on `apt` alone gets no `deb.memberReleases`.
- With the lines of Debian 11 (ended) and 12 stored, a file in `bookworm`, `bullseye-security` and `internal` gives `bookworm` the release
  Debian 12 `supported`, `bullseye-security` Debian 11 `end_of_life` since its day, and `internal` none
  (`TestR_DEB_014_ASuiteNamesItsReleaseWithItsEndOfLife`, integration `deblocal`, about 2 s).
- A second `POST …/reindex` while the first is queued or running answers 409 `reindex_running`; a reindex while an automatic
  build waits with a delay of 60 s answers 202 with that job, which runs at once as a full build; after the last file of `testing`
  was deleted, a reindex makes `dists/testing/InRelease` answer 404; the file restored from the trash can, `testing` is published again and
  lists it (`TestR_DEB_014_ARestoredFileIsListedWhereItWasAfterARecalculation`).

### R-DEB-015 · Signing keys: one per repository, where the private key lives
Priority: **P2** · Covers: PKG-DEB-018, PKG-DEB-019

The keys are the platform's custody of [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-080 (the table
`repo_signing_keys`, `internal/repokeys`), with its operations of [api-and-ui.md](../api-and-ui.md) R-API-089 and its panel R-UI-290;
Debian declares `{kind: openpgp, rotation: co-sign}`. This page keeps the rules of the kind `openpgp`, which Debian set, and what
Debian's clients need.

- **A key per repository from its creation.** Every local and every virtual Debian repository has a primary signing key from
  the transaction that creates it (the custody's creation hook for every format that declares keys, R-REPO-080, Q-REPO-273). There is no unsigned Debian
  repository, no instance-wide default key and no key store shared by name: a key belongs to one repository.
- **The key type** (Q-DEB-10). Quader generates an OpenPGP version 4 key whose primary key uses public-key algorithm 22
  (EdDSALegacy) over the curve Ed25519, with the user ID `quader <projectKey>/<repoKey>`, no expiry, signing capability and no
  subkeys. Algorithm 27 (Ed25519 of RFC 9580), which the OpenPGP module writes by default, is never generated or imported:
  GnuPG 2.2 and 2.4, the verifier of Debian 12 and of Ubuntu 22.04 and 24.04, cannot read it (verified, see
  [Client and library behaviour](#client-and-library-behaviour-this-page-relies-on)).
- **The key's creation time** (Q-DEB-30) is PostgreSQL's time when Quader makes it, minus one hour, so every signature Quader
  makes with it is later than the key (R-DEB-016), on every client whose clock trails the database by less than that hour; `sqv`
  refuses a signature made before its key (verified).
- **The binding self-signature carries the key's creation time** (Q-DEB-40). `sqv` checks a signing key against its binding
  self-signature at the time of the data signature, and refuses a data signature older than every binding self-signature even when
  the key itself is older (verified; `gpgv` accepts it). The generator therefore makes the self-signature at the key's creation time
  (the module's `Config.Time`). Every key Quader holds records `bound_since`, the creation time of its earliest valid binding
  self-signature: for a generated key the key's creation time, for an imported key whatever its certificate holds (an operator who
  strips an expiry before the import makes GnuPG write a fresh self-signature).
- **Where the private key lives.** In PostgreSQL, sealed with the stored-secret key ring of
  [architecture.md](../architecture.md) R-ARCH-021 (AES-256-GCM, bound to its row and column), in `repo_signing_keys.private_key`,
  registered in the sealed-column registry, so `quader admin secrets status`, the start-up canary and `secrets-reencrypt` cover it
  (the walk is `repokeys.Reseal`).
  It is opened only by the index build (R-DEB-010) and by the self-certification at generation or import, in memory, for the
  signing call. It is never written anywhere else: not to a log, to Valkey, to a replica's disk, to an API answer or to the
  configuration export (R-OPS-032 exports no key at all). No API signs data a caller chooses: Quader is no signing oracle.
- **Backups** carry the sealed private key (export class `data`), so a restore with the key ring in escrow (R-BAK-028) keeps the
  repository's signature identity. A key an administrator retires has its private key erased (the column is set to `NULL`); its
  public certificate stays, so the record of which key signed which generation stays readable. A restore can bring back the
  sealed private key of a key retired after the snapshot; the journal replay then withholds it and never erases it (R-DEB-032).
- **Import** (for an archive whose clients already trust a key): an ASCII-armored secret key, unprotected or with its passphrase
  in the same request (used once, never stored), whose primary key is EdDSALegacy (algorithm 22) over Ed25519 or RSA of at least
  3072 bits, can sign, is not revoked, has **no expiry**, was **created no later than the PostgreSQL time** of the request, has
  its earliest valid binding self-signature (`bound_since`, Q-DEB-40) **no later than the PostgreSQL time** of the request (a
  self-signature dated ahead would stall every build that signs with the key until that time; refusing it caps the build's wait
  at about 61 s), and has no subkeys that would sign instead. Anything else, algorithm 27 and version 6 keys included, answers 422
  `signing_key_unsupported`. A fingerprint that `repo_signing_keys` holds in **any** state, of this or another repository and
  format, answers 409 `signing_key_known`, so a retired or withheld key cannot come back by import (Q-DEB-31). An imported key becomes the next
  key (R-DEB-017); a repository's first key is always generated.
- **What opening a protected key may cost.** The key names its own derivation, which runs before the passphrase is judged (RFC 9580
  lets Argon2 ask for 2 TiB). Before anything opens it, a protection with Argon2 above 256 MiB of memory, 8 passes or 16 lanes
  answers 422 `signing_key_unsupported` with the figures; OpenPGP.js, the Go library and RFC 9580's second recommendation write 64 MiB,
  3 passes and 4 lanes, and GnuPG protects a version 4 key without Argon2. The key is read and opened before the transaction that
  stores it, and one derivation runs at a time per process.
- **States.** `primary` (signs, served in `signing-key.asc`), `next` (co-signs, served), `withheld` (set only by the journal
  replay: neither signs nor is served, the sealed private key is kept; an administrator confirms the retirement or reinstates
  it, R-DEB-032), `retired` (neither signs nor is served, the private key erased).

The table, its constraints and the operations are R-REPO-080's and R-API-089's.

Acceptance criteria:

- After `deb-local` is created, `GET …/signing-keys` lists one `primary` key with `algorithm` 22 whose `origin` is
  `generated`, and the sealed column's value starts with `v1:<active key id>:`; a unit test parses the generated certificate and
  asserts public-key algorithm 22, packet version 4, no expiry, a key creation time one hour before the database's
  time, and a binding self-signature whose creation time equals the key's (so `bound_since` equals `key_created`).
- A unit test fails when `repo_signing_keys.private_key` is missing from the sealed-column registry; no answer of the key
  operations, and no line of the request log, contains `PRIVATE KEY BLOCK`.
- Importing an RSA key of 2048 bits, an Ed25519 key of algorithm 27, a key with an expiry, or a key created an hour after the
  request's time answers 422 `signing_key_unsupported`; an RSA key of 4096 bits answers 201 with `state: next`; importing the same
  key into a second repository, or again after it was retired, answers 409 `signing_key_known`.

### R-DEB-016 · Signatures of `InRelease` and `Release.gpg`
Priority: **P2** · Covers: PKG-DEB-017

- Each build signs the `Release` of each suite twice: `InRelease` in the cleartext signature framework (RFC 9580 section 7,
  signature type 0x01) and `Release.gpg` as an ASCII-armored detached signature over the exact bytes of `Release` (type 0x00).
  Both carry a signature by the primary key and, while a next key exists, a second one by the next key (R-DEB-017). Signatures
  are version 4.
- Hash SHA-512. **Signature creation time** (Q-DEB-30): the `Release` `Date` of R-DEB-010 (the build's PostgreSQL time minus
  60 s or a little later, never later than that time minus 59 s), and at least one second after the creation time of each key
  that signs **and** after its `bound_since` (Q-DEB-40): the signature time is at least the later of the key's creation and its
  earliest binding self-signature, plus one second. For a key whose `bound_since` is younger than that (an imported key whose only
  self-signature is fresh), the build waits until the rule holds, about a minute after the import. Neither APT verifier accepts what Quader would otherwise produce under a client clock that trails the database:
  `sqv` refuses a signature made after the client's now, and APT a `Date` more than 10 s ahead (both verified).
- Signatures are not deterministic: the OpenPGP module adds a random salt notation to each (verified), so two builds of equal
  rows publish equal `Packages` files but different `InRelease` and `Release.gpg` bytes. This page prescribes no subpacket layout
  beyond the creation time and the issuer fingerprint the module writes.
- The text `InRelease` signs is `Release` byte for byte (after the framework's dash-unescaping). `InRelease`, `Release` and
  `Release.gpg` of a suite belong to one generation, because one transaction publishes them (R-DEB-010).
- A build without a usable primary key (after a journal replay, R-DEB-032) publishes nothing: the suite's state is `failed` with
  the reason `no_signing_key`.
- The signer is the leaf package `internal/openpgp` (Q-DEB-24, Q-ARCH-383); the index build hands it the opened key for one
  call in the data port. The format plug-in never sees a private key: its `KeyStore` reads public keys only, and the archtest
  `TestR_REPO_080_NoFormatHoldsAPrivateKey` refuses a key type or a `Secret` field in it
  ([Q-ARCH-1503](../architecture.md#q-arch-1503--a-formats-code-asks-its-data-port-for-a-signature-and-never-holds-an-opened-key)).

Acceptance criteria:

- Integration: `InRelease` verifies with the repository's public key and its signed text equals `Release`; `Release.gpg`
  verifies over `Release`; while a next key exists, each file verifies with either key alone; every signature's creation time is
  at least 30 s before the PostgreSQL time of the assertion and later than both the creation time and the `bound_since` of its
  key; an imported key whose only self-signature is younger than its creation time by a day signs only after that self-signature.
- e2e: `apt-get update` accepts the repository in Debian 13 (APT verifies with `sqv`) and Debian 12, Ubuntu 24.04 and Ubuntu 22.04
  (APT verifies with `gpgv`), without `trusted=yes`; with a keyring that holds another key it fails with an error that names the
  missing key (R-DEB-035). That `sqv` and `gpgv` read the module's algorithm-22 signatures, single and co-signed, is verified
  ([Client and library behaviour](#client-and-library-behaviour-this-page-relies-on)); the e2e rows keep it proven per change.

### R-DEB-017 · Key rotation and what clients see
Priority: **P2** · Covers: PKG-DEB-018

APT has no channel through which a repository could hand clients a new key; a key change reaches a client only when the
client's keyring file is replaced. Rotation therefore has an overlap in which both keys sign (Q-DEB-11). That APT accepts a
release with one trusted signature among several, and refuses one with only unknown signers, is verified on APT 3.0 with `sqv`
and APT 2.4 with `gpgv` ([Client and library behaviour](#client-and-library-behaviour-this-page-relies-on)).

1. **Create the next key** (`POST …/signing-keys`, generated or imported). From the build it enqueues at once, every suite is
   signed by the primary and the next key, and `signing-key.asc` serves both certificates. A client that holds only the old key
   keeps verifying the old signature; a client whose keyring file is replaced trusts both. A generated next key's creation time
   is an hour back (R-DEB-015), so a client that holds only the new key verifies its signatures from the first build on.
2. **Distribute.** The operator replaces the clients' keyring files (the configure snippet's key command again, R-DEB-029) while
   both keys sign. The key list shows since when the next key exists; Quader cannot know which clients replaced their file
   ([H-621](#h-621--quader-cannot-tell-which-clients-still-trust-only-a-retired-key)).
3. **Promote** (`POST …/signing-keys/promote`): the next key becomes primary; the old primary is retired: it stops signing,
   leaves `signing-key.asc` and its private key is erased. The promotion writes the audit event `repository.signing_key.promoted` with
   a journal entry naming the old and the new fingerprint (R-DEB-032). A client that never replaced its file fails
   `apt-get update` with an unverified signature from then on: it never accepts an index signed by a key it does not trust,
   which is the failure APT is built to show.

- Retiring the next key before a promotion (`DELETE …/signing-keys/{fingerprint}`) ends the overlap the same way and writes
  `repository.signing_key.retired` with a journal entry.
- Every key change raises `change_seq` of every suite of the repository in its transaction and enqueues a build without delay,
  so the re-signed files are published within the delay bound of R-DEB-010.
- At most one next key: a second create answers 409 `signing_key_state`, as a promotion without a next key does; the primary cannot be
  retired directly (409 `signing_key_state`). The changes of one repository's keys run one after the other (Q-DEB-75).
- A repository without a primary key (a replay withheld it, R-DEB-032) can still get one: create a next key and promote it. The promotion
  retires nobody and its event names no old fingerprint (Q-DEB-74).

| Client's keyring holds | Before step 1 | Steps 1 and 2 | After step 3 |
|---|---|---|---|
| The old key only | verifies | verifies (old signature) | fails: unverified |
| Both keys (file replaced in step 2) | — | verifies | verifies (new signature) |
| The new key only | fails | verifies (new signature) | verifies |

Acceptance criteria:

- e2e rotation row on Debian 13 (`sqv`), Ubuntu 24.04 and Ubuntu 22.04 (`gpgv` 2.2): each cell of the table holds for a client with
  the old keyring only, one whose keyring is replaced in step 2 and one that holds only the new key from step 1 on (one client whose
  keyring file and lists are replaced per cell, Q-DEB-107). On Debian 13 the row runs once more with an imported next key whose only binding self-signature was made
  just before the import (as GnuPG writes one when an expiry is removed): the "new key only" client verifies every signature the
  builds publish, because none predates that self-signature (Q-DEB-40).
- Integration: after the promotion `InRelease` carries one signature, by the new key; the retired row's `private_key` is `NULL`;
  the journal holds the `repository.signing_key.promoted` entry with both fingerprints.

### R-DEB-018 · The public key for clients
Priority: **P2** · Covers: PKG-DEB-020

- `GET <repo URL>/signing-key.asc` answers one ASCII-armored block of certificates (`application/pgp-keys`): for a local or virtual
  repository the primary and, while one exists, the next key; for a remote repository the certificates of `deb.upstreamKeys`
  (404 `deb_no_upstream_keys` without them, R-DEB-020).
- Permission: `read` without package restriction (R-DEB-004); anonymous where the repository allows anonymous reads. The block's
  SHA-256 is its `ETag`.
- The configure snippet installs the block as `/etc/apt/keyrings/quader-<projectKey>-<repoKey>.asc` and names it in `Signed-By`
  (R-DEB-029). No setup of Quader asks for `trusted=yes`.
- The key list ([api-and-ui.md](../api-and-ui.md) R-UI-290) shows the same certificates and names this URL, each named by its creation with its fingerprint behind its button, so that
  an operator can compare a fingerprint through a second channel before trusting the key.

Acceptance criteria:

- The fetched block verifies the repository's `InRelease`; anonymous `GET` on a repository without anonymous read answers 401;
  a principal with package-scoped read gets 404.

### R-DEB-019 · Remote repository: upstream and release documents
Priority: **P2** · Covers: PKG-DEB-021

- `remote.url` is the root of the upstream archive, the directory that holds `dists/` and `pool/` (`https://deb.debian.org/debian/`,
  `http://archive.ubuntu.com/ubuntu/`). A flat repository's source line names its directory as the suite (`binary/`), below the
  same root, or `./` when `remote.url` is the flat directory itself (Q-DEB-23, Q-DEB-39).
- **Release documents** of a release directory (`dists/<suite>/` or a flat directory): `InRelease`, `Release` and `Release.gpg`,
  each a metadata document with the remote's metadata period, **passed through byte for byte**: the remote adapter's `Rewrite` is
  the identity, and Quader never signs a remote's files (Q-DEB-13). The client trusts the archive's keys, not Quader, and the remote
  lists what the upstream lists; a virtual repository over it, whose key the client adds, lists what the upstream dropped (R-DEB-025).
- **Before a release document is stored** (`PrepareFill`): at most 16 MiB; `InRelease` parses as one cleartext-signed message,
  and a `Hash` armor header, when present, matches its signatures (RFC 9580 deprecates the header, so its absence is no error,
  Q-DEB-35); the text parses as one deb822 paragraph with a `Date` and checksum fields whose lines parse (R-DEB-034); the `Date`
  is not more than 10 minutes after the PostgreSQL time (Q-DEB-35). With `deb.upstreamKeys` set, also: a signature verifies
  (R-DEB-020); `Suite` or `Codename` equals the requested suite name of a `dists/` directory; a `Valid-Until` has not passed. A
  failure stores nothing and answers 502 (`deb_release_invalid`, `deb_upstream_signature_invalid`); the stored copy stays. The refusal
  of a passed date carries `reason: valid_until_passed`, the date in `validUntil` and the setting that helps.
- **`deb.acceptExpiredReleases`** (default `false`, a details setting) is for a remote of an archive whose releases no longer change
  ([Q-DEB-23060](#q-deb-23060--a-remote-of-an-archive-takes-releases-past-their-valid-until-by-a-setting-of-its-own)):
  its `Valid-Until` is applied nowhere, not at the fetch, the pair, a mirror's pass, the check after a change of keys or a virtual
  repository's build. The signature, the suite's name and the floor below are checked as before. The repository carries the warning
  `deb_expired_releases_accepted` while it is on; without keys it answers 422 `needs_other` at `/deb/acceptExpiredReleases`
  ([H-5126](../../security/deb-remote.md#h-5126--a-remote-that-takes-releases-past-their-valid-until-does-not-notice-one-held-back-or-replayed)).
  Switching it off enqueues the remote's `deb-index` job, which judges the stored releases' dates: one that has passed or cannot be read loses its
  `verified_by`, and its directory answers 502 until a release verifies (R-DEB-020). A release within its date stays as it is
  ([Q-DEB-91000](#q-deb-91000--switching-acceptexpiredreleases-off-leaves-the-mark-to-the-stored-releases-within-their-date)). When that job
  ends without having done so, `deb-index-refresh` asks for it again within a minute, until one ends well
  ([Q-DEB-105950](#q-deb-105950--the-periodic-task-asks-again-for-a-judgement-of-the-dates-that-no-run-finished)).
- **No rollback below a verified release** (`OnFill`, Q-DEB-35, Q-DEB-42): `deb_remote_floors` holds the newest
  `Date` of any release that was ever verified for the directory, and the address it was fetched from, `remote.url`. The floor only
  rises; it stays when `verified_by` is cleared (R-DEB-020), when keys, credentials, headers or extra hosts change, and
  when the cache is emptied, a restore without remote caches included ([Q-DEB-37510](#q-deb-37510--the-rollback-floors-survive-a-restore-without-remote-caches-and-a-release-below-one-is-refused-where-none-is-stored)).
- **The floor belongs to its address** ([Q-DEB-45090](#q-deb-45090--a-rollback-floor-belongs-to-the-address-its-release-was-verified-from)).
  A release is compared only with a floor of the address it was fetched from. After a change of `remote.url` the first verified release
  of the new address starts the floor anew, whatever its `Date`. A release fetched from an address the repository has left meanwhile is
  neither stored nor recorded: 503 `unavailable` answers, until the replica has applied the change. The stored documents go with the
  address (R-REPO-011, [Q-REPO-85600](../repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now));
  the record of a release stays, and one of the address before moves no floor.
- **Below the floor.** While keys are set, a received release whose `Date` is older than the floor keeps the stored document and renews only its
  freshness (`FillKeepStored`, R-ARCH-008), counted in `quader_deb_release_rollbacks_total`, even when the stored document is
  itself unverified now: the directory then fails closed (no build, pass or plain index path uses an unverified release) until a
  release at or above the floor verifies. Where the remote stores no such document, the older one is refused with 502
  `deb_release_invalid` and nothing is stored. An older signed release replayed by a mirror or an attacker, also one signed by a key
  that stays in the set, therefore never replaces a newer one that was verified once. Between unverified releases the received copy replaces the
  stored one by fetch time, as for every format: a forged far-future `Date` on an unverified remote then cannot freeze it, and
  each client's own APT keeps its newer list against an older `Date` (verified). The 10-minute bound above keeps a forged or
  mistaken future `Date` from freezing a verified remote.
- **`Release` and `Release.gpg` are one pair.** A request for either makes both current before it answers (both are revalidated
  when either expired), so a client receives the pair of one fetch; with keys, the pair verifies before the request is answered
  and the `Release` is then recorded as verified, and until it is the `Release` names no file of its directory (Q-DEB-78,
  [H-736](../../security/deb-remote.md#h-736--a-release-and-its-releasegpg-are-stored-before-they-are-verified-as-a-pair)). A
  client that reads `InRelease` (every APT since 1.1) needs neither.
- The stored release that names a directory's index files (R-DEB-021) is the `InRelease` when the upstream has one, else the
  verified `Release`; it is recorded in `deb_remote_releases` (R-DEB-023).
- **An absent suite is recorded** (Q-DEB-41). When the upstream answers 404 or 410 for both `InRelease` and `Release` of a
  `dists/` directory, the remote writes a row with `document = 'absent'` in `deb_remote_releases`, dated by the time the upstream was asked,
  also where a negative entry answers
  ([Q-REPO-206350](../repositories-and-proxy.md#q-repo-206350--a-suite-or-a-root-recorded-as-missing-carries-the-time-its-404-was-asked)). A
  later successful release fetch deletes it, and a record older than the remote's not-found period, a minute at least, or than an
  invalidation of the remote's missing files (a change of the credential or the headers, R-REPO-045) counts as unknown, so the next check
  fetches again. An offline remote's miss records nothing.
- **A record is of one address.** `upstream` names the address a release or an `absent` record was fetched from. The shadowing check counts
  only the records of `remote.url` as it is now, and recording a release of it deletes the directory's records of other addresses
  ([Q-REPO-85600](../repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now)).
- A write to a remote repository answers 405. Upstream credentials, egress rules, TLS and redirects are R-REPO-024 and R-REPO-033
  to R-REPO-039, unchanged.

Acceptance criteria (integration, the counting stub of R-DEB-035):

- `GET <repo URL>/dists/stable/InRelease` through `debian` returns bytes whose SHA-256 equals the stub's file; a second request
  within 600 s sends the stub nothing; after 600 s the stub records one conditional request.
- With keys, the stub answering an `InRelease` with an older `Date` leaves the stored one served, and answers 502 `deb_release_invalid`
  once a restore without remote caches emptied the remote, until the stub serves the newer one again; without keys the older one
  replaces it; a `Date` 20 minutes ahead answers 502 `deb_release_invalid` with or without keys; with a broken signature and keys
  configured, the request answers 502 `deb_upstream_signature_invalid` and the stored one stays; an `InRelease` without a `Hash`
  armor header is stored.
- After the stub publishes a new generation, `Release` and `Release.gpg` fetched through `debian` verify as a pair.
- After a change of `remote.url` the older signed release of the new address is served and sets the floor; an older one of that address is
  then refused, also after a change of the keys.

### R-DEB-020 · Remote repository: verifying the upstream's signatures
Priority: **P2** · Covers: PKG-DEB-021

- **`deb.upstreamKeys`** holds the upstream archive's public certificates, ASCII-armored (1 to 32, at most 256 KiB: Debian 13's
  archive keyring holds 9 certificates in 75,839 bytes, verified). A change of them is checked
  ([Q-RPM-1870](rpm.md#q-rpm-1870--a-remotes-upstream-keys-are-checked-on-save-as-debians-are)): one key that can verify a
  signature now is needed ([Q-RPM-1872](rpm.md#q-rpm-1872--a-key-that-can-verify-no-signature-now-is-no-valid-key-at-a-save)); keys that
  are expired, revoked or not yet valid and text around the armored blocks are passed over and stay in the stored text. 422
  `invalid_value`
  answers a file whose keys have expired with the reason `expired` and their user IDs in `names`; a signing key too weak to trust (RSA or
  DSA below 2048 bits, [Q-DEB-380](#q-deb-380--a-dsa-key-below-2048-bits-verifies-nothing-the-floor-of-rsa)) with `weak_key`; a block that
  does not parse, secret key material, a non-signing key, an RSA key above 8192 bits
  ([Q-SIG-68460](../signatures.md#q-sig-68460--every-rsa-key-entered-to-verify-with-has-2048-to-8192-bits))
  and more than 32 keys with `public_key`. The detail names the key by its user ID,
  then its fingerprint. The repository document lists them read-only in `deb.upstreamKeyList`, each with its fingerprint, its user ID, its
  creation time and its end ([api-and-ui.md](../api-and-ui.md) Q-UI-2064). `deb.upstreamKeys: null` removes them; the remote's settings offer it as
  **Remove the keys**, asked first with every key named ([api-and-ui.md](../api-and-ui.md) Q-UI-2097).
- The settings show when each upstream key ends. When the last one of a remote ends within 30 days, the alert
  `QuaderUpstreamKeysExpiring` fires
  ([Q-DEB-76180](#q-deb-76180--an-alert-warns-30-days-before-a-remotes-last-upstream-key-ends)).
- **With keys**, a release document is stored only when at least one of its signatures verifies with a key of the set that is
  valid **now** (not expired, not revoked) and was valid at the signature's creation time, whose creation time lies before the
  signature's, with a signature creation time no more than 10 minutes after the PostgreSQL time, and a hash of SHA-256 or
  stronger (Q-DEB-35); signatures by other keys are ignored while one verifies, and a key too weak to trust (Q-DEB-380) or an RSA key
  above 8192 bits verifies nothing, whenever it was saved: the refusal then names that key by its user ID and says which of the two it is
  ([Q-DEB-1320](#q-deb-1320--a-signature-of-a-configured-key-too-weak-to-trust-says-so-by-the-keys-name),
  [Q-SIG-68460](../signatures.md#q-sig-68460--every-rsa-key-entered-to-verify-with-has-2048-to-8192-bits)). A signature with a notation its signer marked critical is not read, with keys or without
  ([Q-SIG-1250](../signatures.md#q-sig-1250--an-openpgp-signature-with-a-critical-notation-is-not-read)): another signature of the
  document counts, and a document that carries no other is refused. A key the operator left in the set after it
  expired can therefore not sign a backdated release. The verifying key's fingerprint is recorded with the release (R-DEB-023).
- **`deb.acceptExpiredKeys`** (default `false`, a details setting) is for a remote of an archive that no longer changes
  ([Q-RPM-14500](rpm.md#q-rpm-14500--a-remote-of-an-archive-accepts-keys-that-have-expired-since-by-a-setting-of-its-own)): "valid
  now" no longer asks whether the key has expired, and a file whose keys have all expired is saved. Every other rule stays, a signature dated
  after the key's expiry verifies nothing ([Q-RPM-14502](rpm.md#q-rpm-14502--only-the-expiry-of-today-is-waived)). The repository
  carries the warning `deb_expired_keys_accepted` while it is on; without keys it answers 422 `needs_other` at `/deb/acceptExpiredKeys`. Such
  a remote has keys, so it can be a member of a virtual repository, whose clients then verify Quader's signature. Switching it off verifies the
  releases of expired keys again ([Q-DEB-7390](#q-deb-7390--switching-acceptexpiredkeys-off-verifies-the-releases-of-expired-keys-again)).
  It says nothing of a release's `Valid-Until`: that is `deb.acceptExpiredReleases` (R-DEB-019).
- **The connection test** (R-UI-288) ends with the stage Signature ([Q-DEB-1321](#q-deb-1321--the-connection-test-of-a-debian-remote-judges-its-upstream-keys)). Keys that have all
  expired fail it with `upstream_keys_expired` and their user IDs, whatever the test asked
  ([Q-RPM-1873](rpm.md#q-rpm-1873--a-connection-test-runs-with-a-key-that-has-expired-and-its-stage-signature-names-it)), without
  `deb.acceptExpiredKeys`; with it `signerExpired` is the day the key of `signedBy` expired.
  The test asks a release: the suite named in the test, else the first suite the mirror keeps, else the preset's own
  ([Q-DEB-76160](#q-deb-76160--the-connection-test-asks-a-release-so-that-a-key-that-is-not-the-archives-fails-it)).
  It asks `Release.gpg` beside it and verifies the pair; where one of the two answers `404` it asks `InRelease` and verifies that. It reads at
  most 2 MiB of a release and 64 KiB of a `Release.gpg`; a larger one fails the stage with `response_too_large`. A key that is not the
  archive's fails the stage, and so does the release of another suite: `signedBy` names the key, `deb_upstream_signature_invalid` or
  `deb_release_invalid` says what a fetch would refuse; without keys it passes with `upstreamKeys` `none`.
  `validUntil` states the verified release's date, and one that has passed fails the stage with `valid_until_passed` unless the form has
  `deb.acceptExpiredReleases` on ([Q-DEB-23062](#q-deb-23062--the-connection-test-states-the-valid-until-and-fails-on-one-that-has-passed)).
  For another address without a suite the stage is skipped with `nothing_signed_asked`, and the form offers **Try a suite**.
  Where the form holds no keys, or only expired ones, and a keyring Quader ships verifies the release, the stage offers that keyring
  ([Q-DEB-76170](#q-deb-76170--the-connection-test-offers-the-keys-quader-ships-that-verify-what-it-has-read)).
- **No signature gate.** A repository's gate "only artifacts with a verified signature" (stage 3 of [signatures.md](../signatures.md),
  R-SIG-061) is not offered for Debian: apt checks the index's signature and no package's, so no `.deb` carries a
  publisher's signature that could pass; `deb.upstreamKeys` stays the remote's condition on its upstream's index
  ([Q-SIG-80](../signatures.md#q-sig-80--debian-the-gate-is-not-offered)).
- **A change of the keys re-verifies** (Q-DEB-32, Q-DEB-42). An update that removes fingerprints clears `verified_by` of every
  stored release that a removed key verified, in its transaction, and enqueues the remote's `deb-index` job, which re-verifies
  those releases from their stored bytes against the new set (no upstream request: the cache view of the engine, Q-DEB-82, Q-DEB-83)
  and records the verifying fingerprint where one verifies. A flat repository's release is checked again without a suite, as it is when it is
  fetched. A release that verifies but names another suite, or whose `Valid-Until` has passed, is logged as a warning with its reason.
  A release no key of the new set verifies counts as expired, and its next revalidation is sent **without validators**
  (no `If-None-Match`, no `If-Modified-Since`: a HEAD whose answer says "moved", then the GET, Q-DEB-81), so the upstream answers
  with a body that `PrepareFill` verifies; an upstream 304 never marks a release verified. Nothing uses a release while its
  `verified_by` is cleared and keys are set: a request for a file of its directory answers 502 `deb_upstream_signature_invalid`, the
  release documents `InRelease`, `Release` and `Release.gpg` included, whether the engine still holds a fresh copy or serves its stored
  copy after a refused refresh (an `InRelease` is answered only while the stored record of its bytes carries a verifying fingerprint). A
  by-hash file and a pdiff patch are content, addressed by the digest a release named, and are served as content (R-DEB-022).
  A release whose fetch or re-verification began under the old set and is recorded after the change committed is recorded under the
  set the recording transaction reads, under a share lock of the repository's row: the fill checks it again against that set when it
  differs, and refuses it as above when no key of it verifies; a re-verification whose signer left the set records nothing
  ([Q-DEB-133](#q-deb-133--a-release-is-recorded-under-the-keys-its-recording-transaction-reads)). A removed key never vouches for a
  release recorded after its removal. The removal of fingerprints is journaled as a part of
  `repository.narrowed` (`upstreamKeysRemoved`, R-REPO-061, Q-REPO-274), so a restore removes them again (R-DEB-032).
- **Without keys** release documents are stored unverified and clients verify with their own keyrings (the bytes are the
  upstream's, R-DEB-019; [H-623](#h-623--a-pull-through-remote-without-upstream-keys-stores-what-its-upstream-sends)). Such a remote cannot be a mirror (422 `deb_upstream_keys_required` at `/deb/upstreamKeys` for
  `remote.mode: mirror`) and cannot be a member of a virtual repository (422 `needs_other` at the member's pointer),
  because both would hand on content nobody checked: a virtual repository signs it with Quader's key (R-DEB-025). Its document
  carries the warning `deb_upstream_unverified`. Removing the keys of a mirror or of a virtual member answers the same 422.
- Failures are counted in `quader_deb_upstream_signature_failures_total{repo, reason}` wherever a request or a job meets them, and
  written as the security audit event `deb.upstream_signature_invalid` at most once per repository, release directory and hour for the
  cluster ([Q-DEB-146](#q-deb-146--a-failed-verification-is-counted-wherever-it-is-met-and-its-event-is-claimed-once-an-hour-for-the-cluster)).
- The keys are public data, stored in the repository document as given; they rotate when the operator changes them (the
  upstream archive's own key changes are the operator's to follow,
  [H-626](#h-626--a-verified-remote-fails-closed-when-its-upstream-signs-with-a-new-key)).

Acceptance criteria:

- The stub signs with key A: with `upstreamKeys` [A] `apt-get update` through `debian` succeeds; with [B] the release answers
  502 and nothing is stored; with the stub signing with A and an unknown key C and `upstreamKeys` [A] it succeeds; with the stub
  signing with SHA-1 only it answers 502.
- Creating a mirror without `upstreamKeys` answers 422 `deb_upstream_keys_required`; adding a remote without keys as a member of
  `apt` answers 422 `needs_other`. `deb.upstreamKeys: null` on the role `api` leaves a pull-through remote without keys, with
  the warning `deb_upstream_unverified`, its release no longer verified by the removed key and the removal journaled; on a mirror and on a
  virtual repository's member it answers the same two 422s at `/deb/upstreamKeys` and the keys stay
  (`TestR_DEB_020_ThePatchOfNullRemovesTheKeysUnlessTheRemoteIsAMirrorOrAVirtualMember`, integration `debremote`).
- The stub signs with an expired key D left in `upstreamKeys` [A, D], with a backdated signature time: the release answers 502. With
  `acceptExpiredKeys` it is served and a virtual repository merges it; without it again it answers 502
  (`TestR_DEB_020_ARemoteToldToAcceptExpiredKeysServesAnArchiveThatNoLongerChanges`, integration `debremote`).
  Removing A from [A, B] while the stored release was verified by A and is also signed by B: the job re-verifies it from the stored
  bytes with B and the stub records no request; when it is signed by A alone, it stays unverified, the next request revalidates
  without validators and verifies the stub's newly signed release with B, and an upstream answer of 304 to a conditional request
  would not have marked it verified. The journal holds `repository.narrowed` with `upstreamKeysRemoved`. A fetch of the release
  signed by A alone that the stub holds open while `upstreamKeys` changes from [A] to [B] answers 502 and records nothing.
- With a floor set by a verified release, the stub serving an older release signed by a key that stays in the set leaves the
  stored release served (or the directory failing closed while the stored one is unverified) and counts a rollback.
- Debian 13's archive keyring (9 certificates, 75,839 bytes) is accepted as `upstreamKeys`.

### R-DEB-021 · Remote repository: index files as one snapshot
Priority: **P2** · Covers: PKG-DEB-003, PKG-DEB-013, PKG-DEB-021

Every index file a client fetches after a release document must be the file that release names (Q-DEB-15):

- **By-hash paths** (`<directory>/by-hash/SHA256/<hex>`, also `SHA512`, below `dists/` and in a flat directory) are content: fetched once from the same upstream path,
  verified against the digest in the path whatever `checksumPolicy` says (the digest addresses the file, R-REPO-041), immutable,
  with the cross-replica flight of R-REPO-026. `MD5Sum` and `SHA1` by-hash paths answer 404 without an upstream request.
- **Plain index paths** (a path relative to the release directory that the stored release lists) are metadata documents at that
  path, served only while their SHA-256 equals the hash the stored release names: otherwise Quader revalidates them first (one
  conditional request), and a mismatch after that answers 502 `deb_index_mismatch` (the upstream is inconsistent) and stores
  nothing new. The fill of an index checks the fetched document against the listed hash in its own transaction and stores nothing
  on a mismatch; a stored document that is another file than the stored release lists is not served: the listed file is read from
  the upstream outside the cache, verified against its size and hash and served without being stored (Q-DEB-80,
  [H-740](../../security/deb-remote.md#h-740--an-index-in-the-window-between-a-refreshed-release-and-its-stored-document-costs-an-upstream-request-per-client-request)).
  That read is the engine's pass-through (`Query`, nothing kept): it takes a fetch slot, passes the circuit and the download limits,
  and concurrent reads of one path share one upstream request; it is not made for the cache view, `Cache-Control: only-if-cached`,
  an offline repository or a caller who may not populate it (R-REPO-032, R-AUTHZ-008), who get 502 `deb_index_mismatch` until the
  stored document is the listed file; at most two such bodies are held in a replica at once.
- A path below `dists/<suite>/` (or an index name in a flat directory) that the stored release does not list answers 404
  `deb_not_in_release` without an upstream request; files below a `*.diff/` directory (pdiff patches, which the release lists
  only through their `Index`) are passed through as content. A package file is none of these: it is listed by a `Packages` index, not by
  the release, and R-DEB-022 holds for it.
- An index path of a directory without a stored release fetches the release first (`InRelease`, else `Release`), of the directories
  the layout allows, the shortest first: below `dists/` a suite of at most four segments (`stable/updates` has two), in a flat
  repository the directory of the file (for a pdiff's `Index` the directory above the `*.diff/`), which holds the release beside its
  indexes. One request asks at most four directories below `dists/` and one in a flat repository, two release documents each (and the
  `Release.gpg` of a `Release` it finds), whatever the depth of its path; a miss is a negative entry (R-REPO-028), so the same path
  asks none again. A release document of a directory below
  `dists/` deeper than four segments answers 404 without an upstream request.
- **Across replicas.** Release documents and index files are single copies in PostgreSQL and the object store, so every replica
  serves the same release and the same bytes for a hash. The one window is an archive without by-hash: a client that read an
  older release than Quader's current one gets a plain file of the newer release and reports a hash mismatch until its next
  update. Archives with by-hash, which include the Debian and Ubuntu archives, have no such window.
- **Housekeeping.** By-hash files and plain index documents that neither the stored release nor a release stored within
  `deb.by_hash_keep` names are removed by a `deb-index` job of the remote repository, under its key `index:<repository id>`,
  which the periodic task `deb-index-refresh` enqueues (Q-DEB-33); the mirror's rule that it deletes nothing covers package
  files, not superseded index files (Q-DEB-17). The names of the releases replaced within `deb.by_hash_keep` are the rows of
  `deb_remote_files` with `current = false`; the job forgets the rows older than the period and removes the by-hash items of `SHA256`
  and `SHA512`, below `dists/` and in a flat directory, whose bytes no remaining row lists, by the SHA-256 of the stored bytes, which the
  fill verified against the digest of the path ([Q-DEB-164](#q-deb-164--the-housekeeping-matches-a-by-hash-copy-of-either-algorithm-by-the-sha-256-of-its-bytes)).
  A plain index document is one cache entry that the next fill replaces in place (Q-DEB-84).
- **Flat root.** `remote.url` naming the flat directory itself and the source line `deb <repo URL> ./` make the root the release
  directory (R-DEB-003, Q-DEB-39).

Acceptance criteria:

- Six clients on three replicas run `apt-get update` through `debian` against the stub with by-hash: the stub records one request
  per by-hash file.
- Against the stub without by-hash: after the stub publishes a new generation, a plain `Packages.gz` answers the old bytes while
  the old release is stored and the new bytes once the release was refreshed, never bytes that no stored release names; the stub
  serving a `Packages.gz` that matches no release answers 502 `deb_index_mismatch`.
- `GET <repo URL>/dists/stable/main/binary-amd64/Packages.bz2`, not listed, answers 404 and the stub records nothing; the flat
  directory `binary/` of the stub serves `binary/InRelease`, `binary/Packages.gz` and its package files, and the flat root its own and
  `./by-hash/SHA512/<hex>` of its `Packages.gz`, as APT asks it, each by-hash and package file verified against its digest (integration,
  `TestR_DEB_021_TheFlatDirectoryAndTheFlatRootAreServed`; unit, `TestR_DEB_021_AFlatDirectorysByHashPathIsAByHashFileOfTheRemote`); a remote of the stub's flat directory with `deb <repo URL> ./` serves
  `./InRelease` and installs a package in `ubuntu:24.04` (e2e).
- The housekeeping's statement lists no by-hash copy while a remembered release lists its file, and a client's SHA-512 copy once the
  release lists another file at its path, below `dists/`, in `binary/` and at the flat root (integration, the statement in a rolled-back
  transaction, milliseconds, in `TestR_DEB_021_ByHashFilesAreContentFetchedOnceAndTheOtherHashesAre404WithoutARequest` and
  `TestR_DEB_021_TheFlatDirectoryAndTheFlatRootAreServed`).

**No mark of a version the archive no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): an index is one suite's, component's and architecture's, and a package
missing from one is not missing from the archive (another suite, component or architecture may hold it); and a client that reads an index
by its by-hash path fetches content, which no fill of a document stores. A Debian remote implements no `VersionLister`, and no
`ViewRefresher` ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)): its screens show no state of the archive's about a version (no yank, no deprecation, no mark) that a
renewed document could change.

### R-DEB-022 · Remote repository: pool files and their digests
Priority: **P2** · Covers: PKG-DEB-021

- Package files, wherever the archive keeps them (`pool/`, a directory of its own, below `dists/<suite>/`, [Q-DEB-17220](#q-deb-17220--a-package-file-below-dists-is-delivered-as-one-of-the-pool)), and every
  other path that is no release document, index file or by-hash file, are content: filled on the first
  request (R-REPO-025) with the cross-replica flight (R-REPO-026), immutable.
- **Announced digest.** The remote's artifact gate (`FactsGate.BeforeArtifactWith`) returns the SHA-256 and size that the parsed
  rows (R-DEB-023) list for the path, and the engine verifies against them on a fill (R-REPO-041). The item lookup reads those rows
  in its own statement (the serve-facts kind `deb_remote`, Q-ARCH-381), so a remote hit stays at one statement (R-ARCH-027). For a
  path no parsed index lists, `checksumPolicy: verify-if-available` stores it unverified, counted in
  `quader_deb_unverified_fills_total` once per fill (never for a read of the stored file), and `require` refuses it with 502
  `upstream_digest_missing` ([H-625](#h-625--pool-files-no-parsed-index-names-are-stored-unverified)).
- **No row, an index without its rows.** Before that answer, the gate of a binary package file to be filled (`.deb`, `.udeb`, `.ddeb`)
  under either policy enqueues `deb-remote-parse` for each index that could list it, has no rows of the hash its current release names
  (the component of the pool path, the architecture of the file name, in every release directory of the remote) and has no parse queued
  or running, and asks the rows again once no such parse runs, waits for its first run or is due for a retry, at most 10 seconds; the
  gates of one component and architecture in a replica wait on one loop. A file whose name does not say its package could be listed by the
  indexes of every component, of the architecture its name ends with, else of every architecture; one below `dists/` by those of every
  component, as its path names none, and so do the files of another Quader (`pool/<x>/<source>/<file>`, `members/<member tag>/…`). The gate does so only for a request that may make the remote ask its upstream (no view of the
  cache, no `only-if-cached`, a caller who may fill the cache: R-AUTHZ-008, R-EP-019, a remote that is not offline: R-DEB-023), and under another policy too
  where the remote has delivery rules, which need the rows ([Q-DEB-160](#q-deb-160--the-gate-of-a-package-file-whose-index-rows-are-gone-parses-its-indexes-and-waits-10-seconds)). A release
  whose document went is fetched again by that parse; a parse that fails ends the wait
  ([Q-DEB-161](#q-deb-161--a-release-or-an-index-that-is-gone-is-fetched-again-by-the-parse)). A scope whose parse ran to its end is
  not parsed again by the gate within the remote's not-found period; a parse that waits for its retry is left to its backoff
  ([Q-DEB-163](#q-deb-163--the-gate-parses-a-scope-again-only-after-the-not-found-period)).
- **The file's own identity.** A binary package file (`.deb`, `.udeb`, `.ddeb`) is read for its control data after the digest check
  and before the commit, while it streams to the client that leads the fetch; its package and version name the file's version row, and
  one that disagrees with the index row of its digest is refused (R-DEB-036).
- **The version** goes with its last cached file. While another architecture's file is stored it stays, and that file becomes its lead
  ([Q-RPM-70720](rpm.md#q-rpm-70720--a-cached-version-stays-while-one-of-its-files-is-stored)).
- When two parsed indexes list different digests for one path, the newest parsed index decides; a stored file is never replaced
  (R-REPO-041, `proxy.upstream_digest_changed`).
- Patterns and claims apply to the package of the file name (R-DEB-003).
- **Another Quader as the upstream.** Its virtual repository names a member's package `members/<member tag>/<path>`. The remote asks that
  path of its upstream, holds the file to the checksum of its index row and stores it under the same path. A virtual repository over such a
  remote puts its own member's tag in front.

Acceptance criteria:

- The stub serving a package file with one byte changed (its `Packages` lists the original digest): `apt-get install` fails, the
  request answered 502 `upstream_integrity_mismatch` and nothing is stored.
- Six concurrent `apt-get install` of one package through three replicas: the stub records one request per package file.
- Unit (`deb`, about 0.7 s): `TestR_DEB_022_AFileWhoseIndexRowsAreGoneWaitsForTheParseOfItsIndexes` (the parse's rows are the digest; three
  concurrent fills, one enqueue; a stuck parse answers at the bound; a scope whose parse ended without rows enqueues once within the
  not-found period and at every fill with the period 0; a parse that waits for its retry answers at once, and the next fill waits for
  the retry; another policy, a view of the cache and a `.dsc` enqueue nothing),
  `TestR_DEB_022_ARequestThatMayNotAskTheUpstreamQueuesNoParse` (no enqueue, no wait and no counted fill under either policy and under
  delivery rules; a read of the stored file counts none),
  `TestR_DEB_022_APackageFilesPathNamesTheIndexesThatListIt`, `TestR_DEB_022_TheIndexesThatListAPackageFile`.
- A package file below `dists/<suite>/` is delivered, stored as its package's version and held to the delivery rules; one whose bytes are not
  the listed ones answers 502 `upstream_integrity_mismatch` (unit, `TestR_DEB_022_APackageFileBelowDistsIsDelivered`, a recorded index;
  integration, `debremote`, 0.4 s, three files of a kilobyte with the member path's).
- A package file by the member path of the upstream's index is served by the remote, held to its row's digest and to the delivery rules, and by
  a virtual repository over the remote; nothing else below `members/` is served (unit,
  `TestR_DEB_022_AMemberPathOfTheUpstreamIsAPathOfTheRemote`; one file in `debremote`).
- Integration (`debremote`, about 1.3 s, bytes of the stub): `TestR_DEB_022_APackageFileFetchedAfterItsIndexRowsWentIsVerified`, a
  `require` remote whose release entry and index rows went serves the file with the digest of the parse it caused; the statement of the
  parses' state tells a running or due job from one that waits for its retry and from one that ended.

### R-DEB-023 · Remote repository: parsed index rows
Priority: **P2** · Covers: PKG-DEB-022

- Every `Packages` index a remote stores, and every `Sources` index of a mirror with `sources: true`, is parsed into rows by the job
  `deb-remote-parse` (queue `index`, `coalesce` per repository, release directory and index path), enqueued in the transaction
  that stores the index file, at its plain path or by its hash (a by-hash file below `binary-<arch>` enqueues that directory's
  `Packages`, [Q-CUR-162](../remote-curation.md#q-cur-162--a-debian-index-apt-fetched-by-its-hash-is-parsed), and one of a flat directory that
  directory's `Packages`). A run reads, when it starts, the hash that the **currently stored** release names for its index
  path and parses that index (fetching it through the background path when it is not stored), never a hash handed to it at enqueue
  time; an enqueue while a run of the same path is going on leaves one job waiting, so a release stored during a run is parsed by
  the next one and no trigger is lost (Q-DEB-36). A run for an index whose SHA-256 was parsed already does nothing (Q-DEB-16).
- **A parse writes a generation and swaps it in** ([Q-DEB-175](#q-deb-175--a-parse-writes-a-new-generation-of-an-indexs-rows-in-short-batches-and-swaps-it-in-with-one-short-transaction)).
  Every row carries the generation of its index path it was parsed in, and every reader takes the rows of the live one only. The new
  rows are written in batches of 5,000, each a transaction of its own with the cursor it reaches; one short transaction makes them the
  live ones; the rows before stay what every reader sees until then. No transaction is open while an index is fetched, decompressed or
  read. A second parse of the same file never waits in a transaction ([Q-DEB-176](#q-deb-176--a-second-parse-of-an-index-yields-waits-for-the-swap-or-supersedes-and-the-housekeeping-removes-what-a-stopped-one-left)).
- **A parse that is cut is continued** ([Q-DEB-179](#q-deb-179--a-parse-takes-the-unfinished-generation-of-the-same-file-over-and-its-writer-is-a-token)).
  A drain ends it within seconds with what it read committed, and the next parse of the same file, on whichever replica, starts after
  the cursor: at most one batch and the time to decompress what is skipped are lost. An index whose file is parsed is never parsed
  again. A file that breaks a bound or does not read is given up and its rows removed. What nobody continues goes with the remote's
  housekeeping ([Q-DEB-180](#q-deb-180--a-stopped-generation-is-kept-24-hours-while-its-file-is-the-listed-one)).
- **An index is read as a stream** ([Q-DEB-181](#q-deb-181--an-index-read-by-its-hash-is-streamed-and-its-digest-checked-before-the-first-row)):
  a parse holds the decompressor's window and one batch, not the file.
- **Rows follow the release, not the clients** (Q-DEB-36). APT applies pdiffs by default when a release lists a `*.diff/Index`,
  so a client may never fetch a full `Packages` again, and rows that waited for a client's fetch would stay stale indefinitely.
  When a new release document of a directory is stored, its `OnFill` therefore enqueues `deb-remote-parse` for every index path of
  that directory that has rows and whose hash the new release changes; the job fetches the full index (by hash, else at its plain
  path) through the background path of the remote engine (Q-REPO-272) and parses it. A virtual build enqueues the same job for
  every remote member index it merged (R-DEB-026), so the rows cover what the virtual repository serves.
- The rows are no client's dependency: until they exist, the gate of R-DEB-022 has no digest to compare.

```sql
CREATE TABLE deb_remote_releases (           -- the stored release document of a release directory of a remote
  repo_id       bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  dir           text COLLATE "C" NOT NULL,   -- "dists/bookworm", or a flat directory; "" for the root
  document      text NOT NULL CHECK (document IN ('InRelease', 'Release', 'absent')),  -- 'absent': the upstream has no such suite
  sha256        bytea CHECK (octet_length(sha256) = 32),
  release_date  timestamptz,
  by_hash       boolean,
  verified_by   text,                        -- fingerprint of the key that verified it; NULL without upstreamKeys or once cleared;
                                             -- shown as the release's signer from stage 1 of signatures.md (R-SIG-030)
  upstream      text,                        -- the address it was fetched from, for 'absent' the one that was asked (migration 00392, Q-DEB-45090, Q-REPO-85600)
  stored_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, dir, document),
  CHECK ((document = 'absent') = (sha256 IS NULL)),
  CHECK ((document = 'absent') = (release_date IS NULL))
);

CREATE TABLE deb_remote_floors (             -- the rollback floor of a release directory; no cache row (migration 00386, Q-DEB-37510)
  repo_id     bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  dir         text COLLATE "C" NOT NULL,
  upstream    text NOT NULL,                 -- the address that release was fetched from (migration 00392, Q-DEB-45090)
  floor_date  timestamptz NOT NULL,          -- the newest Date of any release of the address verified for this directory (Q-DEB-42)
  PRIMARY KEY (repo_id, dir)
);

CREATE TABLE deb_remote_indexes (            -- a Packages or Sources index whose rows are parsed
  repo_id     bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  dir         text COLLATE "C" NOT NULL,
  path        text COLLATE "C" NOT NULL,     -- relative to dir, without the compression suffix: "main/binary-amd64/Packages"
  sha256      bytea CHECK (octet_length(sha256) = 32),  -- of the live generation's file, NULL before the first swap
  entries     integer NOT NULL,
  skipped     integer NOT NULL DEFAULT 0,
  parsed_at   timestamptz NOT NULL DEFAULT now(),
  generation       bigint NOT NULL,          -- the live one, the rows a reader sees; 0 before the first swap (Q-DEB-175)
  last_generation  bigint NOT NULL,          -- the highest number given; never reused
  PRIMARY KEY (repo_id, dir, path),
  CHECK ((generation = 0) = (sha256 IS NULL))
);

CREATE TABLE deb_remote_index_generations (  -- the generations that are not live (migrations 00334, 00335; Q-DEB-175 to Q-DEB-180)
  repo_id            bigint NOT NULL,
  dir                text COLLATE "C" NOT NULL,
  path               text COLLATE "C" NOT NULL,
  generation         bigint NOT NULL,
  state              text NOT NULL CHECK (state IN ('pending', 'retired')),  -- being written; or its rows are to be deleted
  sha256             bytea NOT NULL,         -- the digest of the file it is parsed from
  file               text COLLATE "C" NOT NULL,  -- the variant read: "main/binary-amd64/Packages.xz"
  writer             text COLLATE "C" NOT NULL DEFAULT ''  -- 'job:<token>', 'pass:<token>' or 'read:<token>', '' once let go (Q-DEB-179)
                       CHECK (writer ~ '^((job|pass|read):[0-9a-f]+)?$'),
  paragraphs         bigint NOT NULL DEFAULT 0,  -- the cursor: the paragraphs of the file the committed batches cover
  entries            integer NOT NULL DEFAULT 0,
  skipped            integer NOT NULL DEFAULT 0,
  description_bytes  bigint NOT NULL DEFAULT 0,
  started_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),  -- the last committed batch
  PRIMARY KEY (repo_id, dir, path, generation),
  FOREIGN KEY (repo_id, dir, path) REFERENCES deb_remote_indexes (repo_id, dir, path) ON DELETE CASCADE
);
CREATE UNIQUE INDEX deb_remote_index_generations_pending ON deb_remote_index_generations (repo_id, dir, path) WHERE state = 'pending';

CREATE TABLE deb_remote_entries (
  repo_id       bigint NOT NULL,
  dir           text COLLATE "C" NOT NULL,
  index_path    text COLLATE "C" NOT NULL,
  generation    bigint NOT NULL,             -- read only while it is the live one of its index
  package       text COLLATE "C" NOT NULL,
  version       text COLLATE "C" NOT NULL,
  architecture  text COLLATE "C" NOT NULL,   -- "source" for an entry of a Sources index
  path          text COLLATE "C" NOT NULL,   -- the Filename (or a file of a source entry), relative to remote.url
  sha256        bytea NOT NULL CHECK (octet_length(sha256) = 32),
  size          bigint NOT NULL CHECK (size >= 0),
  source        text COLLATE "C" NOT NULL DEFAULT '' CHECK (length(source) <= 300),  -- the Source field as written, '' for none (Q-DEB-149)
  FOREIGN KEY (repo_id, dir, index_path) REFERENCES deb_remote_indexes (repo_id, dir, path) ON DELETE CASCADE
);
CREATE INDEX deb_remote_entries_path ON deb_remote_entries (repo_id, path);
CREATE INDEX deb_remote_entries_name ON deb_remote_entries (repo_id, package);
CREATE INDEX deb_remote_entries_generation ON deb_remote_entries (repo_id, dir, index_path, generation);

CREATE TABLE deb_remote_files (               -- the files the stored releases list (migration 00064, Q-DEB-79)
  repo_id        bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  dir            text COLLATE "C" NOT NULL,
  path           text COLLATE "C" NOT NULL,   -- relative to dir: "main/binary-amd64/Packages.xz"
  sha256         bytea NOT NULL CHECK (octet_length(sha256) = 32),
  size           bigint NOT NULL CHECK (size >= 0),
  current        boolean NOT NULL,            -- listed by the release that is stored now
  superseded_at  timestamptz,                 -- when the release that listed it was replaced; kept for deb.by_hash_keep
  PRIMARY KEY (repo_id, dir, path, sha256),
  CHECK (current = (superseded_at IS NULL))
);

CREATE TABLE deb_remote_coordinates (         -- where a parsed index listed a cached package file (migration 00192, R-DEB-025)
  item_id    bigint NOT NULL REFERENCES items (id) ON DELETE CASCADE,
  repo_id    bigint NOT NULL,                 -- no key: the rows go with their items
  suite      text COLLATE "C" NOT NULL,       -- dists/<suite>
  component  text COLLATE "C" NOT NULL,       -- the index path before /binary-
  PRIMARY KEY (item_id, suite, component)
);
CREATE INDEX deb_remote_coordinates_suite ON deb_remote_coordinates (repo_id, suite, component, item_id);
```

- **Bounds** (R-DEB-034): 1 GiB decompressed, 1,000,000 paragraphs, 1 MiB per field; a paragraph without `Package`, `Version`,
  `Architecture`, `Filename`, `Size` and `SHA256`, or with a name, version or architecture outside R-DEB-002, is skipped and counted:
  a name and a version have at most 128 characters, an architecture 32. The parse and a virtual repository's merge ask one rule
  (`rows.ValidEntry`), so what the merge lists has its rows. A crossed bound of the index fails the run with the reason and keeps the
  earlier rows.
- **Uses.** The digests of R-DEB-022; the shadowing check; mirror discovery ([Mirror discovery](#mirror-discovery)); the package
  screens and the `deb.*` properties of cached files (R-DEB-030), which replaces a manual calculation of coordinates for a cache.
- **The shadowing check in the scope of the virtual repository** (Q-DEB-37, Q-REPO-270). For each pair of a virtual repository V
  and its remote member R in the exposure set of R-REPO-048, the check asks R's `NameServer` whether R serves the name **in V's
  scope**: the suites, components and architectures V's settings name, which is what a build merges of R (R-DEB-025). R serves the name when a parsed row of an index in that
  scope lists it, or when R holds a package file of the name that it recorded for a suite and component of the scope, or for none: a
  virtual repository lists such a file after the upstream dropped the package (R-DEB-025,
  [Q-DEB-105270](#q-deb-105270--a-remote-serves-the-names-of-the-package-files-it-holds-whatever-its-indexes-list)).
  It does not serve it only when **every suite** of V's scope is settled for R and none lists it: a suite is
  settled when R has a stored release for it, of the address R has now (Q-REPO-85600), whose indexes of the scope are all
  parsed, or when R has recorded that its upstream at that address does not have the suite (a row with `document = 'absent'`
  in `deb_remote_releases`, written in PostgreSQL when the upstream
  answers 404 or 410 for the suite's release documents; a negative entry in Valkey never admits, R-REPO-048 step 2). A suite of
  V's scope for which R has neither a stored release nor such a record, or with an index that was never parsed, or not since the last
  invalidation, makes the answer
  undetermined (Q-DEB-41): the check enqueues the release fetch and the parse through the background path (Q-REPO-272) and waits
  for them, at most 10 s (R-REPO-048); unsettled after that, the caller without `manage` gets 503 `shadow_check_unavailable`, and a
  retry decides. An index whose release was renewed and whose new file is not parsed yet is answered for by the names parsed before
  (R-REPO-048): an upload does not wait for the parse. A stored release past its period is renewed first at a configuration change; a
  publish queues the renewal (R-REPO-048). A name that exists only in a suite V's settings do not name, or in a component or
  architecture V does not serve, is not served through V and does not block the upload.
- **A further suite, component or architecture** in V's settings asks about the names V's local members hold: one R serves in the new scope
  and did not serve in the scope before, by its rows and the files it holds ([Q-REPO-205360](../repositories-and-proxy.md#q-repo-205360--a-virtual-repository-that-serves-more-of-its-remote-members-asks-first)).
- **The same check of an offline remote** (R-REPO-048 step 3). It serves what it stores and asks no upstream, so V's settings say what the
  scope is and the stored files say what is known of it
  ([Q-DEB-300](#q-deb-300--an-offline-remotes-scope-is-settled-by-the-indexes-it-stores)):

  | In V's scope the remote stores | Answer |
  |---|---|
  | a parsed row, or a package file, of the name | served |
  | an index without rows, or one whose parse runs | undetermined until the parse, which needs no upstream |
  | neither, in every suite | not served; nothing is fetched |

  A download waits for none of them: an offline remote answers from its stored rows and waits for no parse
  ([Q-DEB-76760](#q-deb-76760--the-gate-of-an-offline-remotes-package-file-waits-for-no-parse)).
- The rows are cache rows: a restore without remote caches deletes them, and the rows of `deb_remote_files` with them, with the cache
  (R-BAK-008).
- **Where the jobs run.** `deb-remote-parse` and the remote's `deb-index` job run on the roles that claim jobs; a parse reads the
  index through the background path as a by-hash file when its release has `Acquire-By-Hash`, below `dists/` and in a flat directory
  alike ([Q-DEB-162](#q-deb-162--a-flat-directorys-index-is-read-by-its-hash-and-its-by-hash-path-is-a-by-hash-file-of-the-remote)), and at
  its plain path otherwise, or where the remote passes artifacts through and refuses the background fill of a by-hash file
  ([Q-DEB-168](#q-deb-168--the-parse-of-a-remote-that-passes-artifacts-through-reads-an-index-at-its-plain-path)), and writes the rows of its index path as a new generation. A job with no index path fetches the release of its directory (and
  records an absent suite) and enqueues the parse of the indexes of its scope that lack rows (Q-DEB-90).

Acceptance criteria:

- Within ten seconds after `apt-get update` through `debian`, the rows of `main/binary-amd64` exist and their count is the number of
  the stub's paragraphs; after the stub adds a version, the rows of that index are replaced and list it.
- A crafted `Packages` with 2,000,000 paragraphs fails its run with `too_many_entries` and the earlier rows stay.
- Integration (`debremote`, about 1.3 s, the stub's index of a few rows): `TestR_DEB_023_AParseWritesItsGenerationInBatchesWhileReadersSeeTheEarlierOne`, the
  readers and a client answered from the earlier generation after every batch, the swap, a run beside a parse outside the job, the
  takeover of what a run left, and the housekeeping of a stopped parse. Unit (`formatdata/deb`, about 0.3 s):
  `TestR_DEB_023_ANewGenerationIsWrittenInBatchesAndSwappedInOnce`, `TestR_DEB_023_AFailureMidParseLeavesTheEarlierGeneration`,
  `TestR_DEB_023_ASecondParseOfAnIndexYieldsWaitsOrStartsOver`, `TestR_DEB_023_ACutParseIsContinuedAtItsCursor`,
  `TestR_DEB_023_WhoContinuesAPendingGeneration`.
- A mirror pass whose worker is shut down in its second index: the worker that takes the pass over parses no paragraph of the first index
  and starts the second one after the cursor, and a package of the first index was stored before the shutdown (integration, area `mirror`,
  `TestR_DEB_024_APassStoresTheScopeAndTheMirrorServesWithTheStubStopped`).
- In `apt` (members `deb-local`, `debian`), a `deploy` holder's first upload of `quader-hello`, which the stub lists, answers 403
  `shadows_remote_package`; of `acme-tool`, which it does not list, 201.
- With `apt` serving `main` and `contrib`, the first upload of `contrib-only`, which the stub lists only in `contrib`, answers 403
  `shadows_remote_package`, also before `contrib` was parsed: the upload enqueues the parse and waits for it; with
  `apt` serving only `main`, the same upload answers 201.
- `apt` lists `testing` in `deb.suites`, and `debian` never fetched the release of `testing`: a `deploy` holder's first upload of a
  name the stub does not list anywhere enqueues the fetch, waits for it and answers 201. With a stub that answers 404 for `testing`,
  the record `absent` is written and the upload answers 201 without a parse.
- Integration (`debremote`, about 1 s, the stub's indexes of a few rows), the subtest "R-DEB-023 an offline remote answers from what it
  stores": a remote that stored nothing does not serve the name and queues no job; a suite whose stored index is not parsed yet keeps the
  answer undetermined beside a suite that stores nothing, until the parse; a held package file serves its name; the same remote online is
  undetermined.
- After the stub publishes a new release whose `main/binary-amd64/Packages` changed and offers it only through a pdiff, the rows
  of that index are replaced within ten seconds of the release being stored, without a client fetching the full index.
- Unit (`formatdata/deb`, microseconds): `TestR_DEB_023_TheParseReadsAnIndexByItsHashBesideTheFileWithoutADotSegment`, the path
  each kind of directory's index is read at, each one a path the background fill admits (R-ARCH-005).

### R-DEB-024 · Mirror settings of a Debian remote
Priority: **P2** · Covers: quader-only

A remote repository of the format runs in either mode of R-REPO-050. What a mirror of an APT archive keeps is in
[Mirror discovery](#mirror-discovery) (Q-DEB-17, built: Q-DEB-91, Q-DEB-182); its own settings are `deb.mirror`, present in both modes and effective in mode
`mirror`:

| Member (`deb.mirror.…`) | Meaning | Default (proposed) | Range |
|---|---|---|---|
| `suites` | Suites (below `dists/`) to mirror; required in mode `mirror` | `[]` | 1–32 |
| `components` | Components whose indexes and package files are kept | `["main"]` | 1–32 |
| `architectures` | Architectures whose `Packages` indexes and package files are kept; `all` is always kept | `["amd64"]` | 1–16 names of R-DEB-002, not `all` |
| `translations` | Languages of `i18n/Translation-<language>` kept | `["en"]` | 0–16 |
| `sources` | Whether `Sources` indexes and source package files are kept | `false` | |

- The generic members keep their meaning: `maxVersionsPerPackage` counts the newest versions of a package name across the
  mirrored suites by dpkg order; `includePrereleases` has no effect (R-DEB-002); `maxBytes` bounds the repository's bytes
  (R-REPO-052).
- The `dep11` and `cnf` files of the named components and architectures are kept without a setting ([Q-DEB-12660](#q-deb-12660--a-mirror-keeps-the-dep11-and-cnf-files-its-releases-list-without-a-setting)).
- `remote.mode: mirror` with an empty `suites` answers 422 `required`; without `deb.upstreamKeys` 422
  `deb_upstream_keys_required` (R-DEB-020).
- A pass uses a release document only while it is verified by a key of the current set and its `Valid-Until` has not passed;
  otherwise the suite is noted (`release_unverified`, `release_expired`) and plans nothing (Q-DEB-32), and the pass goes on with the
  other suites. With `deb.acceptExpiredReleases` the date is not asked (R-DEB-019). A release older than the
  directory's floor is never stored while keys are set (R-DEB-019); where the remote holds no newer one, the suite is noted
  (`release_rollback`).
- `deb.mirror` decides what the mirror covers, as the patterns do, so an Owner without `repositories:write-config` keeps it as
  stored (R-REPO-050, 422 `admin_only`).
- The well-known upstream (`https://deb.debian.org/debian/`) needs R-REPO-052's bound (`remote.mirror.include` with a literal part or
  `maxBytes`) besides `suites`.

Acceptance criteria:

- A remote created without `deb` reads back `"mirror": {"suites": [], "components": ["main"], "architectures": ["amd64"],
  "translations": ["en"], "sources": false}`.
- `"mode": "mirror"` with `suites: []` answers 422 `required`; `"architectures": ["all"]` answers 422
  `invalid_value` at `/deb/mirror/architectures/0`.
- An Owner of project `web` without `repositories:write-config` changing `deb.mirror.suites` of `debian-mirror` gets 422
  `admin_only`.

### R-DEB-025 · Virtual repository: what it serves and how it merges
Priority: **P2** · Covers: PKG-DEB-023

- **What it serves.** The suites of `deb.suites` and those of its local members; for each, the components of `deb.components`
  and the architectures of `deb.architectures`, plus `binary-all`. The index of every architecture also lists the architecture `all`
  packages of the members, as a local repository's does (Q-DEB-110). A remote member contributes to the suites of
  `deb.suites` its upstream has; a suite that only a local member brings holds the local members' packages alone
  ([Q-DEB-76400](#q-deb-76400--a-remote-member-is-merged-into-the-suites-of-the-settings-alone)). A member whose upstream answers 404 for a suite
  (or a local member without the suite) contributes nothing to it and is no failure (R-DEB-026).
- **Which member releases may be merged** (Q-DEB-32). A remote member's release document is merged only when all of these hold;
  otherwise the build fails with the reason and keeps the previous generation:
  - its `verified_by` is a fingerprint of the member's **current** `deb.upstreamKeys` (else `member_unverified: <member>`): a release
    stored before the keys existed, or verified by a key the operator removed since, is fetched and verified anew first
    (R-DEB-020);
  - its `Valid-Until`, when it has one, has not passed (else `member_expired: <member>`), unless the member has
    `deb.acceptExpiredReleases` on (R-DEB-019); the same reason where the date took its `verified_by` away;
  - its `Date` is not older than the `Date` the previous generation merged for that member, recorded in `deb_suites.inputs`, of the
    address the release was fetched from
    ([Q-DEB-45090](#q-deb-45090--a-rollback-floor-belongs-to-the-address-its-release-was-verified-from)) (else `member_rollback: <member>`). The remote refuses such a release by its own floor (R-DEB-019), which
    fails the build with the same reason where the remote holds no newer one. The recorded
    `Date` of a member counts only for a release of the same address: after a change of `remote.url` the first release of the new
    address is compared with none (R-REPO-011: a new `remote.url` is another archive). A member that leaves the virtual repository is
    not in the record of the next build (Q-DEB-43); taking a member out, building, and adding it back is therefore the deliberate,
    audited way to merge an older release the member has stored; the member's own floor stays. A reindex does not reset the record.
  - Every build asks the remote engine for the release of the suite as a background request (R-DEB-026): the engine serves its stored
    copy while it is fresh and revalidates it when it is not, and it stores a newer document only when a current key verifies it
    (R-DEB-020). A newer release that no current key verifies is therefore not stored and the build keeps merging the last verified
    copy, as it does when the upstream is down; `member_unverified` is the answer for a stored copy that no current key verifies (a
    key change took the verification away) and for a member without keys (Q-DEB-64).
- **Freshness carried over.** The virtual repository's `Release` carries the earliest `Valid-Until` of the member releases it
  merged, when any has one, so a frozen upstream suite expires for the virtual repository's clients as it would for the
  upstream's: Quader re-signs no staleness into a fresh signature. A member with `deb.acceptExpiredReleases` on gives no date, whether
  its own has passed or not ([Q-DEB-23061](#q-deb-23061--a-member-that-takes-releases-past-their-valid-until-gives-the-virtual-repository-no-date)).
- **Members** are local and remote Debian repositories of the project (R-REPO-017); a remote member without `deb.upstreamKeys` is
  refused (422 `needs_other`, R-DEB-020). A nested Debian virtual repository's members are merged in its place
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-018), and the index of every virtual repository above a member
  is built again when the member or a nested repository on the way changes (`debRepositoryHook` of
  [wire_deb_virtual.go](../../../internal/app/wire_deb_virtual.go)).
- **Architecture `all`** (Q-DEB-110). The merged `binary-all` index is the merge of the members' `binary-all` indexes. The merged index of an
  architecture is the merge, per member and in member order, of the member's index of that architecture and then its `binary-all`; a
  package that both list (Debian and Ubuntu list `all` packages in both) is kept once. An upstream that keeps its `all` packages in
  `binary-all` only is therefore carried whole, and a client of one architecture finds the `all` dependencies of its packages.
- **Merge** (Q-DEB-18). For each suite, component and architecture, the members are walked in the order of R-REPO-019 steps 2, 3
  and 5 (patterns, pin rules and claims, priority members) on stored configuration only, never by the caller (Q-DEB-19). A local
  member contributes the paragraphs of its **published** generation's index (so the virtual repository never lists a file its
  member does not list yet), a remote member those of the index its stored release names. A paragraph is kept when its member's
  patterns admit the name, the pin rules and claims let the member serve the name, and no earlier member contributed the same
  package, version and architecture. A name a claim gives to one member comes only from that member, in every version.
- **What a remote member holds stays listed** ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-494). After the
  members' paragraphs, the build reads its previous generation's index of the same suite, component and architecture and lists again,
  unchanged, every paragraph of a remote member that no member lists now and whose file the member still holds (a live item at the
  path with the paragraph's `SHA256`), when its member's rules, patterns and claims still admit it. The paragraph is the upstream's, so
  its digests are the ones the cached file was verified against (R-DEB-022). The build records the suite and component for the file, so
  the check of names counts it there, whichever suite listed the file when it was cached (R-DEB-023). The record of the
  generation (`deb_suites.inputs`) names the files it holds; a file that leaves the cache changes the inputs, and the next build drops its paragraph.
- **What a remote member holds that this repository never listed** (Q-DEB-13). A virtual repository created, or a member added, after
  the upstream dropped a package has no generation that listed it. A remote records, for each package file it caches, the suites and
  components its parsed indexes list the file in with the digest it was stored with (`deb_remote_coordinates`): the fill writes the
  record when the rows exist, the parse of an index when the file was cached first, and a lock orders a fill and a parse that run at
  once. Last, the build lists every live file of a remote member recorded for the suite and component, of the index's architecture or
  `all`, whose package, version and architecture no member and no held paragraph listed, when the member's rules admit it: its control
  paragraph (R-DEB-037) with the member path and the `Size`, `MD5sum` and `SHA256` of the stored file, as a local repository lists an
  upload. Such a file joins the held files of the record. A file no parsed index ever listed with its digest (stored unverified,
  R-DEB-022) has no record; one not yet described (seconds after its fill) is listed from the next build that runs after it is.
- A remote member itself keeps its upstream's signed indexes unchanged (Q-DEB-13, Q-CUR-9), so through the member the file stays
  downloadable by its pool path and is not listed: the client trusts the archive's keys there, and the virtual repository's key here.

```mermaid
flowchart LR
  U["member's current index"] --> M["merge: first member keeps a package, version, architecture"]
  P["previous generation's index"] --> H{"remote member's paragraph, listed by no member now?"}
  H -- "file still cached, rules admit it" --> M
  H -- "file gone, or listed again" --> X["left out"]
  R["files the remote member recorded for the suite and component"] --> C{"listed by no member and no held paragraph?"}
  C -- "file still cached, rules admit it" --> M
  M --> N["next generation, signed"]
```
- **A caller who may not fill reads what it can download** ([Q-DEB-148](#q-deb-148--a-caller-who-may-not-fill-a-remote-member-reads-a-cached-only-index-signed-like-the-suite)).
  The merged index is one for every caller, but a remote member's files are downloadable only for a caller who may fill the member
  (R-AUTHZ-008), and such callers exist wherever readers do (a session cookie, the certificate subject, a link, an anonymous caller through a
  Bastion, a reader of a member whose `cacheFillAction` is `deploy`, an endpoint with `cache_fill: false`). For every suite a remote member
  takes part in, the build writes beside the suite's index a cached-only index in the same pass: a local member's paragraphs as
  the suite lists them, a remote member's only where the member holds the file with the paragraph's `SHA256`, so a version the member lists
  without holding it comes from a later member that holds it. It is signed like the suite and stored below `dists/<suite>/_cached/`, which no
  client path names; a caller for whom a remote member of the request's plan is not fillable reads its files at the suite's own paths
  (`InRelease`, `Packages.gz`, by-hash). The state of each remote member's cache (its live files' count and highest id) is an input of the
  build, so a file brought into the cache reaches that index at the next check (`virtual.mergedMetadataTtlSeconds`) and a file that left it
  leaves it. Its cost is two signatures and a small index per suite: the local members' paragraphs and those of the cached files. Nothing
  cached stops being served (Q-REPO-494).
- **Member paths.** The `Filename` of every kept paragraph becomes `members/<member tag>/<the member's Filename>`, the tag 16 hex
  digits of a hash of the member's row ID (`formats.MemberTag`): the path names no member, through a Bastion either (R-EP-018, R-BAS-114), and a
  member's rename moves no path. Every other field is kept as the member serves it. The client then downloads each file from exactly the member whose paragraph it read
  (R-DEB-027), so the digest it checks and the bytes it gets come from one member (R-REPO-020).
- **Order, by streaming** (Q-DEB-38). The merged index lists the members' paragraphs in member order and, within a member, in the
  member's own order; the build streams each member's index once and remembers the package, version and architecture it kept as
  128-bit hashes (at most 1,000,000 per index, R-DEB-034). The merged files go into the replica's spool as they are written (R-DEB-010),
  so memory stays bounded by that set ([H-5231](#h-5231--a-build-holds-the-keys-of-its-suite)), not by the merged index. Equal inputs give equal bytes.
- **Signature.** The virtual repository's `Release` has its own `Origin`, `Label`, `Suite`, `Codename`, `Architectures` and
  `Components` and is signed with the virtual repository's own key (R-DEB-015, R-DEB-016). Its clients trust that key and no
  upstream's, which is why Quader merges only remote members whose upstream signatures it verified.
- Source packages, translations and `Contents` are not served through a virtual repository (Q-DEB-7, Q-DEB-28).
- **Dependency confusion.** APT installs the highest version among every entry of every source. A remote paragraph for an
  internal name with a higher version would win, so claims are the protection: a name claimed by a local member loses every
  remote paragraph, and the automatic claim of a first upload makes that the default for names published locally (R-REPO-023).

Acceptance criteria:

- `quader-hello 1.0 all` in `deb-local` and, with other bytes, in the stub behind `debian`: the merged `Packages` of `apt` lists one
  paragraph, `deb-local`'s, with `Filename: members/<deb-local's tag>/pool/q/quader-hello/quader-hello_1.0_all.deb`.
- A claim `acme-*` of `deb-local`; the stub lists `acme-tool 9.9`, `deb-local` holds `acme-tool 1.0`: the merged index lists only
  `1.0`, and `apt-get install acme-tool` through `apt` installs `1.0`.
- A member whose exclude patterns hold `bad-*` contributes no `bad-x`.
- A remote member whose stored release was stored before `upstreamKeys` were set, or verified by a key removed since, is fetched
  and verified before the build merges it; the stub then signing with a key outside the set fails the build with
  `member_unverified: debian` and the previous generation stays. A member release whose `Valid-Until` passed fails it with
  `member_expired`; the stub serving an older `Date` after the remote lost its stored copy fails it with `member_rollback`, a
  reindex of `apt` fails the same way, and so does a build whose member stored the older release without a floor; taking `debian` out of
  `apt` and adding it back then lets the next build merge it.
- The stub's `stable` with `Valid-Until` in six days: the merged `Release` of `apt` carries that `Valid-Until`; a suite in
  `deb.suites` that the stub does not have contributes nothing and the build publishes. With `deb.acceptExpiredReleases` on the member, a
  passed date is merged and the merged `Release` has no `Valid-Until`; a second member without the setting gives it that member's.
- `quader-hello 1.0-1` read once through `apt-ro`, then the stub drops `quader-hello` and `quader-tools`: the next generation of
  `apt-ro` lists `quader-hello 1.0-1` with the paragraph it listed before and not `quader-tools`, its `Release` and by-hash name the
  new `Packages.gz`, and the file answers `200` without an upstream request; once the cache lost the file, the next generation lists it
  no more.
- `quader-hello 1.0-1` read once through `apt-ro`, the stub drops `quader-hello` and `quader-tools`, then a virtual repository with the
  member `debian` is created: its first generation lists `quader-hello 1.0-1` with the `Filename`, `Size` and `SHA256` the upstream
  listed, not `quader-tools`, and serves the file.
- `debian` with `cacheFillAction: deploy`: a reader of `apt` reads an `InRelease` signed with `apt`'s key whose `Packages.gz` lists
  `deb-local`'s package and no file `debian` has not stored; once an administrator stored `quader-hello`, the reader's next generation lists
  it and the reader downloads it. `dists/stable/_cached/InRelease` answers `404`.

### R-DEB-026 · Virtual repository: index builds and remote members
Priority: **P2** · Covers: PKG-DEB-023

- A virtual repository's indexes are built by the job of R-DEB-010 under the key `index:<virtual repository id>`, into generated
  items of the virtual repository (Q-STOR-180), with the snapshot, monotony and retention rules of R-DEB-010 and R-DEB-012.
- **Triggers.** A local member's publication: its build's commit enqueues every virtual Debian repository that lists the member,
  with a delay that keeps `deb.virtual_index_interval` since the virtual repository's last build; a change of the members, pin
  rules or settings, and a change of a member that is a remote's keys or patterns, without delay (an earlier run time moves a
  waiting job, Q-ARCH-384), but not one of only a description or notes (R-REPO-011); a write of manual claims, in its transaction, for every virtual Debian repository that lists the
  repository and for every one when a global claim changed (`repository.RegisterClaimsChangedHook`, Q-DEB-65); and the periodic task
  `deb-index-refresh` (queue `dispatch`, [architecture.md](../architecture.md) Q-ARCH-1106, every minute, `exclusive`), which enqueues a `deb-index` job for each virtual
  repository whose last check is older than its `virtual.mergedMetadataTtlSeconds`, so a change upstream reaches the virtual
  repository without a client request (Q-DEB-21). The task enqueues and deletes nothing itself (Q-DEB-33).
- **Remote members during a build.** Their release documents and index files go through the remote engine as background requests:
  `discover.Upstream.Document` for release documents and `discover.Upstream.Artifact` for by-hash index files, from an `Upstream`
  that the host builds for one job run of one remote repository outside a mirror pass (`BackgroundUpstream`, declared by WP0,
  Q-REPO-272), with the background share of R-REPO-055 and the throttling of R-REPO-054. A stored copy is used while fresh and
  revalidated when expired, under the rules of R-DEB-025. A member that fails transiently contributes its stored copy; a member
  without one makes the build publish nothing and keep the previous generation (`state: failed`, reason
  `member_unavailable: <member>`), because a signed index without that member's packages would remove them from every client. A
  member that answers 404 for the suite contributes nothing and is no failure. A member's index that does not read stops the suite with
  `member_invalid` and the member's name; the suite keeps its last generation.
- The build enqueues `deb-remote-parse` for every remote member index it merged whose rows are missing or older, so the shadowing
  check has rows in the virtual repository's scope (R-DEB-023).
- A build whose inputs did not change (each member's published generation or stored release digest and `Date`, the files a remote
  member holds that the previous generation kept listing (R-DEB-025), the `serving_version` of the repository, of each nested one and
  of each member (R-REPO-011), each remote member's delivery rules (R-DEB-036), a digest of the claim revisions of the Debian
  repositories, the fingerprints of the signing keys, recorded in `deb_suites.inputs`) commits only its check time (Q-DEB-65), unless the
  suite's last build failed or its keys changed since the generation: it then publishes. The
  record, and a failure's `<member>`, name each member as `virtual.members` writes it (`debian`, `upstream/debian`), so no two
  members share one.
- A build uses the members, settings and claims stored when it runs, on whichever replica, and decides no name by claims older than the
  digest it records ([Q-DEB-90140](#q-deb-90140--a-build-reads-its-repository-and-the-claims-as-they-are-stored-when-it-runs)).
- Each index file is merged as a stream (R-DEB-025); no build holds a whole index in memory.
- The keys are opened after the members are merged, as a local build does (R-DEB-010): a key withdrawn meanwhile signs nothing, and the
  recorded inputs name the keys that signed ([Q-DEB-63060](#q-deb-63060--a-merge-opens-its-signing-keys-after-the-last-member)).
- **Delay bound** (proposed): from a local member's publication to the virtual repository's, p99 at most
  `deb.virtual_index_interval` + 60 s, with a remote member whose index holds 70,000 paragraphs and `deb.compression: ["xz"]` (the
  speed of the xz writer on such an index is not measured yet; the bound test is where it is).

Acceptance criteria:

- An upload to `deb-local` is listed through `apt` within the bound.
- With `virtual.mergedMetadataTtlSeconds: 60`, a version the stub adds is listed through `apt` within two minutes, without a client
  request in between.
- The stub stopped after `debian` stored its release: the next build of `apt` publishes from the stored copy. The stub stopped for a
  suite `debian` never stored: the build fails with `member_unavailable: debian` and the previous generation is served.
- Unit (`formatdata/deb`, `TestR_DEB_026_TheKeysThatSignAMergeAreThoseAfterIt`, `TestR_DEB_026_AnUnchangedSuiteRecordsItsCheckOnly`,
  `TestR_DEB_026_AMembersIndexThatDoesNotReadIsTheReasonWithItsName`): a key withdrawn or replaced during the merge; which build records its
  check only; which fault names a member. `TestR_DEB_016_AKeyWithdrawnWhileABuildWaitsSignsNothing`: the same during the wait for the
  clock. `TestR_DEB_026_ABuildReadsTheRepositoryBetweenTwoCatchUps`: the order of a build's reads.

### R-DEB-027 · Virtual repository: reads, the gate and member paths
Priority: **P2** · Covers: PKG-DEB-023

- **The gate.** Besides `read` on the virtual repository (R-AUTHZ-009 rule 1), its release documents, index files, by-hash files
  and `signing-key.asc` need `read` without package restriction on every member (R-DEB-004), because their merged index is one for
  every caller (Q-DEB-19). An authenticated caller who lacks it on a member gets 403 `deb_members_unreadable`; an anonymous caller
  401 (R-AUTHZ-009 rule 6).
- **Member paths.** `members/<member tag>/<path>` resolves on that member, which must be a member of the virtual repository (404
  otherwise), with the member's own checks: `read` on the member for the coordinate, the cache-fill check of a remote member
  (R-AUTHZ-008: not stored and not fillable by the caller is 404), the member's serve check, its patterns, and the virtual
  repository's pin rules and claims for the name. The answer carries `Quader-Resolved-From: <memberKey>`. A local member's file costs
  one statement (R-ARCH-027). A caller who may not fill a remote member reads the cached-only index (R-DEB-025, Q-DEB-148), which names
  none of the files such a request refuses. The path is the member's own, so a package file its archive keeps outside `pool/` (below `dists/` or
  in a directory of its own, or below `members/` of another Quader) resolves too; any other path outside `pool/` answers 404.
- A `pool/<path>` request to a virtual repository (a client with an index from elsewhere) is resolved by the artifact tiers of
  R-REPO-019.
- Raw access through `/files/` to a virtual repository resolves through the members only; its generated items are served on the
  format's routes.

Acceptance criteria:

- A principal with `read` on `apt` and `deb-local` but not on `debian` gets 403 `deb_members_unreadable` for
  `dists/stable/InRelease` of `apt`; an anonymous caller with `read` on `apt` only gets 401.
- With `cacheFillAction: deploy` on `debian`, a reader's `members/<debian's tag>/pool/…` of a file `debian` has not stored answers 404;
  so does the tag of a repository that is no member.

### R-DEB-028 · Virtual repository: uploads through the deploy target
Priority: **P2** · Covers: PKG-DEB-023

- `PUT <virtual repo URL>/upload/<file>` runs R-DEB-006 on the deploy target (R-REPO-021, R-AUTHZ-009 rule 5); the dispatcher sends
  the write to the target and the format has no code of its own for it (Q-DEB-67). Without a target the decision point's refusal is
  405 `no_deploy_target` before the format runs, as for every format (Q-REPO-549). The answer's `index` entries name the target's
  suites; the virtual repository publishes by R-DEB-026.

Acceptance criteria:

- An upload through `apt` is stored in `deb-local` and listed through `apt` within the bound of R-DEB-026; through a virtual
  repository without a deploy target it answers 405 `no_deploy_target` (Q-REPO-549).

### R-DEB-029 · Client setup snippets and guide
Priority: **P2** · Covers: PKG-DEB-026, PKG-DEB-027

The format's setup templates (client `apt`, the variant is the suite; [api-and-ui.md](../api-and-ui.md) R-API-030) render, for
the repository the reader looks at:

```sh
# configure: trust the repository's keys and add the source (deb822 form)
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL -u "alice:${QUADER_TOKEN}" https://quader.example.com/api/deb/web/apt/signing-key.asc \
  | sudo tee /etc/apt/keyrings/quader-web-apt.asc >/dev/null
sudo tee /etc/apt/sources.list.d/quader-web-apt.sources >/dev/null <<'SOURCES'
Types: deb
URIs: https://quader.example.com/api/deb/web/apt
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/quader-web-apt.asc
SOURCES

# authenticate: credentials in a file only root can read, never in the source URL
sudo install -m 0600 /dev/null /etc/apt/auth.conf.d/quader-web-apt.conf
printf 'machine quader.example.com/api/deb/web/apt\nlogin alice\npassword %s\n' "${QUADER_TOKEN}" \
  | sudo tee /etc/apt/auth.conf.d/quader-web-apt.conf >/dev/null

# install
sudo apt-get update && sudo apt-get install hello
```

- A one-line `sources.list.d/*.list` variant (`deb [signed-by=…] <repo URL> <suite> <component>`) for systems that prefer it.
- **Publish** (local, and virtual with a deploy target): the `curl --upload-file` of R-DEB-006 and the index wait of R-DEB-014.
- **Remote:** `Signed-By` names the remote's `signing-key.asc` when `deb.upstreamKeys` is set; otherwise the distribution's own
  keyring (`/usr/share/keyrings/debian-archive-keyring.gpg`, `/usr/share/keyrings/ubuntu-archive-keyring.gpg`), with the note that
  Quader did not verify the upstream. `deb-src` lines appear only for remote repositories.
- An anonymously readable repository drops the `-u` option and the authentication step.
- **Remote or virtual** (Q-DEB-13). The guide's section on what a remote repository is and the one on what a virtual repository is each
  say in one sentence what the other class does with a version the upstream dropped and whose key the client trusts. When a Debian
  repository is created, the classes Remote and Virtual each carry an orange warning sign after their word (the owner, 2026-12-03:
  "Nope, muss differenziert mit Orangem Ausrufezeichen wie dieser Tooltip an Remote und Virtuell seperat stehen"), the inline sign of the
  upstream registries' status: its tooltip on hover and focus, pinned by a tap, says only its class. Remote: clients keep trusting the
  archive's own keys and see what it lists now, without the versions it dropped. Virtual: clients add the repository's key, and it also
  lists the versions the archive dropped. The sign stands outside the labels, so its tap chooses no class; the manual's section
  [Remote or virtual](../../manual/formats/apt-packages.md#remote-or-virtual-who-signs-what-is-listed) has the whole table. No other
  format has the signs: no other client refuses an index that no key it trusts signed, so the class decides no trust.
- **Virtual: the distribution's own sources** ([Q-UI-2199](../api-and-ui.md#q-ui-2199--a-virtual-guide-says-how-the-clients-own-defaults-come-through-it)). The guide's configure section says how
  `debian.sources`, `ubuntu.sources` or `sources.list` read through the repository: a remote member with upstream keys for every archive
  the file names, its suites and components in `deb.suites` and `deb.components`, and in every entry `URIs` the repository's address and
  `Signed-By` the snippet's key file, since the virtual repository signs its own index (R-DEB-025); `Suites` and `Components` stay.
- No snippet uses `trusted=yes`, `allow-insecure`, `apt-key` or credentials in a URL (they would end up in world-readable files and
  in logs).
- **Guide** sections ([api-and-ui.md](../api-and-ui.md) R-UI-049, R-API-053) for every class and topic the kit's check 8 requires, with
  `maintain` (key rotation, R-DEB-017; a withheld key after a restore, R-DEB-032) and `troubleshooting`: an unverified signature
  after a promotion; a client clock that trails Quader's database (R-DEB-010): on Debian 13 from about 60 s "OpenPGP signature
  verification failed … created after the --not-after date … is not signed", on the `gpgv` clients from about 70 s "Release file
  … is not valid yet", both cured by the client's time synchronisation; a hash mismatch on an upstream without by-hash, 403 `deb_members_unreadable`, `member_unverified`,
  `member_expired` and `member_rollback` in a virtual repository's index state (the build goes on once the upstream serves a newer
  release; the older one is accepted deliberately by taking the member out and adding it back, Q-DEB-43, and where the member's own floor
  refuses it, R-DEB-019, only by a new remote repository, Q-DEB-37510).

Acceptance criteria:

- The rendered snippets of each class, with the test's token, run unchanged in the e2e images (R-DEB-035); the kit's check 8
  passes for the format.

### R-DEB-030 · Package screens
Priority: **P2** · Covers: PKG-DEB-010

- The view adapter orders versions by dpkg order (`Compare`, R-DEB-002) and describes a version from its rows: the first line of
  `Description`, and as metadata the architectures, the coordinates, `Maintainer`, `Section`, `Priority`, `Installed-Size`,
  `Homepage` and `Source`, with the relations parsed, the long description, `Multi-Arch` and `Essential` of R-DEB-038; the licences are
  those of the copyright file (R-DEB-039), and the names of its maintainer scripts are the member `maintainerScripts` (R-DEB-3980). There is no README; the changelog and the copyright file of R-DEB-039 are the format's wiki
  content ([authorization.md](../authorization.md) R-AUTHZ-034), answered by their own operation, and a repository's wiki level
  decides who reads them (Q-DEB-143).
- For a remote repository the screens show the versions whose files are stored, named by the parsed rows (R-DEB-023) and described
  as a local version from the control paragraph of the cached file (R-DEB-037); their coordinates are the suites and components of the
  parsed indexes that list the file.
- **The repository screen** ([api-and-ui.md](../api-and-ui.md) R-UI-021, Q-DEB-100 to Q-DEB-102): a local or virtual Debian repository
  has the tabs **Signing keys** (R-DEB-015, R-DEB-017, R-DEB-032: the list, the next key generated or imported, the promotion, the
  removal of the next key, the confirmation or reinstatement of a withheld key; a private key is never shown) and **Index**
  (R-DEB-014: each suite's state with the reason of a failed build in words, and the full rebuild). A remote repository has no keys of its
  own and builds nothing; its **Indexes** list the suites it holds, each with the end of life of its release
  ([Q-DEB-30090](#q-deb-30090--a-debian-remote-names-the-suites-it-holds-with-the-end-of-life-of-their-releases)), and
  its format tab shows the keys of `upstreamKeys` by user ID and creation date, each fingerprint behind its button, with **Replace the
  keys** for a new block, never the block itself (Q-UI-2064). The settings of R-DEB-008 and
  R-DEB-024 are the format tab: each list as one entry per line, `compression` as a checkbox. A virtual repository's `suites` stand first
  there and under **Members** of its form, filled from the members, and an empty list is said
  ([Q-UI-128540](../api-and-ui.md#q-ui-128540--what-a-virtual-repository-serves-of-its-remote-members-is-filled-from-the-members-and-an-empty-setting-is-said)).
- **The member list of a virtual repository** (H-727) shows under each remote member in the effective resolution order, per suite, the
  `Date` of the release the last build merged from it with its age ("Release date (stable): 2 weeks ago · 19.11.2026 08:00:00 (Thu.)",
  `quader-time-ago`), from `memberReleases` of R-DEB-014, read again by itself while the list is seen. A local member shows none. There is
  no maximum age and no warning: the date is what makes a frozen member visible. A caller whom the index state refuses sees the members
  without dates.

Acceptance criteria:

- The member list of `apt` shows under `debian` "Release date (stable):" with the merged `Date` and its age, and nothing under
  `deb-local`.
- The package screen of `hello` in `deb-local` lists `2.10-3` with the architectures `amd64` and `arm64` and the coordinate
  `stable/main`; the API returns them in `metadata`.

### R-DEB-037 · A package file a remote cached is described by its control paragraph
Priority: **P1** · Covers: quader-only

A version a remote repository lists because a client fetched its file (R-API-081) shows on the package screens what a local version shows
(R-DEB-030): the first line of `Description` and the control fields. By the owner's rule of 2026-11-25 the documentation a format
regularly carries is shown wherever it is present
([Q-DEB-135](#q-deb-135--a-package-file-a-remote-cached-is-described-by-a-job-that-reads-its-control-archive)).

- **The row.** Every live package file a remote holds of a listed version has a row of `deb_binaries` with its normalized control
  paragraph, as a local file's (R-DEB-007): the paragraph of the file's control archive, read within the bounds of R-DEB-034, without the
  fields an index computes; the data archive is read afterwards by the job of R-DEB-039, which this job queues once it wrote the rows. A
  cached file gets no row of `deb_coordinates`, raises no suite and is part of
  no index build: its coordinates on the screens are the suites and components of the parsed `Packages` indexes below `dists/` that list
  its path (R-DEB-023); a file of a flat directory has none.
- **The job.** The job `deb-remote-describe` (queue `index`, coalesce per repository and package, key
  `deb-describe:<repository id>:<package>`, 5 attempts, 10 minutes) reads, for every live file of the package that has no row yet, the
  ar headers and the control archive of the stored file with ranged reads (no transaction is held while it reads), and writes the row.
  A file whose control data Quader refuses (one an upload would be refused for, R-DEB-007), names another package or version than the file
  is stored as, or names a package, a version, an architecture or a source package no entry of an index has (R-DEB-023), or whose stored
  object is lost, gets the
  paragraph its parsed index row gives (`Package`, the `Source` the row names, `Version`, the architecture of the index, else of the file
  name, and the short description), so no file is tried again for ever and an advisory of its source package finds it
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-009); its page shows no `Maintainer`, `Depends` or `Homepage`, which the row does
  not keep. A file whose control data Quader could not read and that no index lists belongs to the package of its file name and to no
  version: the version in a file name has no epoch and is not taken for one. The fill marks every file it could not read with the property
  `deb.unread`, the code of the upload's refusal, listed or not, and no copy takes it into a local repository ([Q-DEB-1170](#q-deb-1170--a-package-file-the-upload-refuses-is-marked-at-its-fill-and-stays-in-the-remote)). When another release reads the stored file again and takes it ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)), the
  row is written anew from its own control data. The description reads the file under the bounds of an upload. A file whose stored object is
  lost keeps the description of its index row, and its contents read `no_content`
  ([Q-DEB-73930](#q-deb-73930--a-cached-file-is-described-under-the-uploads-bounds-and-once-where-its-stored-object-is-lost)). Only a blob
  store that fails makes the job try again. Every file the repository holds has its own row, two files of one package, version and
  architecture at two paths of an upstream included (an upstream with a pool for each suite); the row of such a file that it no longer
  holds (one fetched again is a new item) goes. The screens show one file for each architecture, the one cached first. The row raises
  the package's revision ([bastion.md](../bastion.md) R-BAS-105).
- **When it runs.** The commit of a cached package file queues it in the fill's transaction (R-DEB-022); the row exists seconds later,
  longer while the queue `index` is busy. Until then the version is listed without its control fields, and a package page that is
  open reads it again by itself (R-UI-213). A file whose job failed after its attempts is described by the task `describe`, which a starting worker queues while such a file exists, the scheduler runs daily and
  an operator runs at any time, with the bounds of [formats/npm.md](npm.md) R-NPM-050 and Q-NPM-92; it requests nothing of the upstream.
  A copy of a version with a file without its row is refused with `not_described_yet`, "Copy the version again in a moment"
  ([npm.md Q-NPM-133](npm.md#q-npm-133--a-copy-refused-until-the-remote-has-described-the-version-answers-a-code-of-its-own)), and queues
  the job itself, in a transaction of its own ([npm.md Q-NPM-132](npm.md#q-npm-132--a-copy-refused-for-a-version-without-its-row-queues-its-description-again)).
- **The removal.** The removal of a cached file takes, in its transaction, its row and the version it was the first file of (R-API-081),
  whatever the file is called: the package is read from the version, not from the name ([Q-DEB-17230](#q-deb-17230--the-package-of-a-removed-cached-file-is-read-from-its-version)). A restore without remote
  caches erases the cached files through the same path (R-DEB-032).

Acceptance criteria:

- The package file of `quader-hello` fetched through a remote answers, in the package API, the paragraph's first line as the package's
  description, `Depends`, `Maintainer`, the architecture `amd64` and the coordinate `stable/main`; with its row removed, as a job that
  failed after its attempts leaves it, a run of `describe` writes it again without a request to the upstream, and the run after it
  queues nothing; its removal deletes the row (`TestR_DEB_037_ACachedPackageFileIsDescribedByItsControlParagraph`, integration area
  `debremote`).
- A remote no longer lists a version whose file left its cache when the file's name says no package, or another than its control data
  (unit, `TestR_DEB_037_AVersionLeavesTheListWithItsCachedFileWhateverTheFileIsCalled`; integration, `versionsGo` in `debremote`).
- The paragraph of a refused file, of one without an index row and the error that is tried again
  (`TestR_DEB_037_ACachedFileIsDescribedOnceWhateverIsReadable`, unit).
- A cached file whose control data names another package or version than it is stored as, or a package, a version, an architecture or a
  source package outside the grammar of an entry, is described by its index row, with the source package the row
  names (`TestR_DEB_037_ACachedFilesNamesAreThoseOfAnEntry`, unit).
- A remote that holds two files of one version and architecture describes both, the task `describe` then queues nothing for the package,
  and a copy stores the bytes once, in the suites of both files (`TestR_DEB_037_ACachedPackageFileIsDescribedByItsControlParagraph`).

### R-DEB-038 · A version shows its relations, its long description and its package facts
Priority: **P1** · Covers: PKG-DEB-010

By the owner's rule of 2026-11-25 ("when the metadata is there, we use it and show it"), a version shows what `apt show` tells about
it, from the normalized paragraph of its first package file by architecture (R-DEB-007, R-DEB-037), local and cached alike.

- **Relations.** `Pre-Depends`, `Depends`, `Recommends`, `Suggests`, `Enhances`, `Breaks`, `Conflicts`, `Replaces` and `Provides`
  are sent parsed in the version's `metadata.relations`, one member per field (`preDepends`, `depends`, `recommends`, `suggests`,
  `enhances`, `breaks`, `conflicts`, `replaces`, `provides`), each a list of groups and each group a list of alternatives (`|`): the
  `name`, the architecture qualifier `arch` (`python3:any`), the constraint `op` and `version` (`<<`, `<=`, `=`, `>=`, `>>`; the
  obsolete `<` and `>` read as `<=` and `>=`, as dpkg reads them), and, where a binary paragraph carries them, the architecture
  restriction `architectures` and the build profiles `profiles`. A field that does not follow the grammar of Debian Policy 7.1 is
  sent as text in `metadata.relationsText` under the same member, and the screen shows it as text. At most 2,000 alternatives per field.
- **Links of the relations.** A name links to its page only where a repository that holds the version holds a package of that name
  (R-UI-221, Q-UI-1270). Four names APT may resolve stay text:

  | Name | Why it is text |
  |---|---|
  | A package a remote of the version has not cached yet | The read sees a remote's cache, not its upstream |
  | A virtual package (`Depends: mail-transport-agent`) | Only another package's `Provides` names it; the read finds packages by their own name |
  | The 61st name of a version and after | The read asks for at most 60 |
  | At a Bastion that hides its repositories, a member's package through a virtual repository | Only the repositories a package's summary names count there |

- **Long description.** The lines of `Description` after the synopsis are `metadata.longDescription`, a list of paragraphs: a line
  ` .` ends a paragraph, a line with a further leading space is verbatim (lists, tables, examples) and keeps its spacing, every other
  line is text the screen wraps (Debian Policy 5.6.13). It is the uploader's or the upstream's text and is shown as text, never as
  markup.
- **Facts.** `Multi-Arch` is `metadata.multiArch`, `Essential: yes` is `metadata.essential: true`; `Maintainer`, `Section`,
  `Priority`, `Installed-Size`, `Homepage` and `Source` stay as R-DEB-030 lists them. `Depends` is no longer a text member.
- **The source package's binaries.** Debian versions have no keywords: the package list's keyword filter (`keyword=`) matches, for
  Debian, the source package (`Source`, else the package's own name), so the list of a source's binaries is the package list filtered
  by it, and the screen's source package links there
  ([Q-DEB-142](#q-deb-142--the-keyword-of-a-debian-search-is-the-source-package)).
- **Provides.** A name a package provides is found by the package search (`q=`), which matches the whole control paragraph
  (R-DEB-030); nothing is added for it.

Acceptance criteria:

- An uploaded package with `Depends: libc6 (>= 2.34), python3:any | python3-minimal`, a long description with a verbatim list and
  `Provides: quader-doc-reader` answers the relations as two groups, the second with two alternatives and the qualifier `any`, the
  description in paragraphs with the list verbatim; `q=quader-doc-reader` and `keyword=<its source>` list it
  (`TestR_DEB_038_039_AnUploadedPackageShowsWhatItTellsAboutItself`, integration, area `deblocal`). A cached package answers its
  `Depends` parsed (`TestR_DEB_037_ACachedPackageFileIsDescribedByItsControlParagraph`, area `debremote`).
- The grammar of the relations, a field that does not follow it, the bound, and the paragraph rules of the long description
  (`TestR_DEB_038_RelationsAreReadIntoGroupsOfAlternatives`, `TestR_DEB_038_TheLongDescriptionKeepsDebiansParagraphRules`, unit).

### R-DEB-039 · A package file's changelog, copyright and file list are read from its data archive, under bounds
Priority: **P1** · Covers: quader-only

Debian policy puts a changelog and a copyright file into every binary package, below `/usr/share/doc/<package>/`; with the list of the
files a package installs they are what `apt changelog`, `/usr/share/doc` and `dpkg -c` tell a person. By the owner's rule of 2026-11-25
they are shown wherever they are present. This revises R-DEB-007, which never read the data archive
([Q-DEB-140](#q-deb-140--the-data-archive-is-read-after-the-file-is-stored-by-a-job-under-bounds-of-its-own)).

- **What is read.** The data archive (`data.tar`, `.gz`, `.xz` or `.zst`) of every live package file of a local repository and of
  every file a remote cached, as a stream, never extracted: no entry is written anywhere, a symbolic link, a hard link or a device is a
  name in the list and is never followed or opened, and only two entries' content is read, each only as far as it is kept:
  - **the changelog**: `usr/share/doc/<package>/changelog.Debian.gz`, else `changelog.gz` (a native package's), inflated as gzip and
    kept for its newest 64 KiB, cut after the last whole entry (a trailer line ` -- `) that fits, with a mark that it was cut;
  - **the copyright file**: `usr/share/doc/<package>/copyright`, its first 64 KiB cut at a line, with a mark; when it is in the
    machine-readable format (it starts with `Format:`), the first lines of its `License` fields are the version's licences (at most 32,
    in the order they first appear), which the package API answers as `licenses`;
  - a line of the changelog or the copyright file that is not UTF-8 is read as ISO-8859-1 (older packages); a UTF-8 line stays;
  - **the file list**: the path, the declared size of a regular file, the kind (`file`, `link`, `hardlink`, `special`) and a link's
    target as text, for every entry that is not a directory, in the archive's order; the first 10,000 entries and at most 1 MiB of
    names and link targets together are kept, and every entry is counted (a package of 10,050 files shows 10,000 of them and the total 10,050; only the walk's
    bound of 200,000 entries refuses the archive), and a path past the cut is neither listed nor found by the filter; a
    package that installs nothing but directories has an empty list, never a failed reading;
  - a package whose `usr/share/doc/<package>` is a symbolic link to another package's directory (packages of one source do this) has
    no changelog or copyright of its own; the link's target is kept and named, and the tab Changelog links it to that package's page
    when the reader may read a package of that name, but shows neither text itself.
- **The bounds** (R-ARCH-028, Q-DEB-141): at most 2 GiB inflated in all, 200,000 entries walked, 2 minutes per file, a dictionary
  (xz) or a window (Zstandard) of at most 64 MiB per block or frame; `bzip2` and `lzma`, which dpkg-deb reads and no longer writes by
  default, are not read, nor is an xz block with another filter than a lone LZMA2. The xz container is parsed by Quader, block by block, so
  that a block's dictionary is refused before the decoder allocates it.
- **A refusal.** An archive that crosses a bound, is not a valid tar in its compression, or uses a compression that is not read is
  refused whole: none of its facts are kept, the row says why (`unsupported_compression`, `invalid_archive`, `too_large`,
  `too_many_entries`, `timeout`, `no_content`) with a sentence, and the file stays stored, indexed and served. An upload or a fill is
  never refused for it: the reading runs after them.
- **Where it runs.** The job `deb-contents` (queue `contents`, [Q-ARCH-1079](../architecture.md#q-arch-1079--the-reads-of-a-stored-packages-contents-have-a-queue-of-their-own), coalesce per repository and package, key
  `deb-contents:<repository id>:<package>`, 5 attempts, 30 minutes) reads, for every live package file of the package in the
  repository that has no row of `deb_contents` from the current reader, the stored file with ranged reads of 4 MiB and writes the row;
  it holds no transaction while it reads. A blob store that fails is tried again; only the archive's own faults and a stored object that is
  lost (`no_content`) are refusals. The upload
  of a local file queues it in the upload's transaction; the job `deb-remote-describe` queues it once it wrote a cached file's row of
  `deb_binaries` (R-DEB-037). The row goes with the file's row of `deb_binaries` (removal, purge, the deletion of the repository).
- **Files stored before.** The task `describe` (R-DEB-037) also queues `deb-contents` for every package of a local or remote
  Debian repository that holds a live file without a row of the current reader: a starting worker queues the task while such a file
  exists, so a store upgraded to this reader is read within its first runs, without an upstream request; until then the version shows
  its relations, long description and facts (they come from the control paragraph, R-DEB-038) and its contents are `pending`. A change
  of what the reader keeps raises its version (`deb_contents.reader`), and the task reads every file again; the version is 2 since the
  maintainer scripts are read (R-DEB-3980).
- **The operation.** `GET /api/v1/packages/{packageId}/versions/{version}/contents` answers, for one package file of a visible version
  (the first architecture, or `architecture=`), the state (`available`, `pending`, `unavailable`), the architectures, the changelog, the
  copyright with its licences, the target of a linked documentation directory, and a page of the file list (`q` filters the paths
  without case, `offset`, `limit` of at most 1,000) with the total, the number kept and the number that match. `texts=false` leaves the
  changelog and the copyright file out of the answer; the file list asks for its pages so. Bidirectional controls are left out of both
  texts, of paths, of link targets and of the licences, also of the version's `licenses`; `bidi` says how many a text had, and `altered` marks
  a file whose path or link target had one. `q` is compared with the path as it is shown. The maintainer scripts have
  an operation of their own (R-DEB-3980). The repository is chosen
  as the documentation operations choose it (`repository=`; else local before remote; a virtual repository by its members). The
  reason of a refusal is told only to a caller who reads the repository's configuration. At a Bastion the page filters and continues the
  same list in the browser, for the first architecture alone, and names the others
  ([bastion.md](../bastion.md#q-bas-151330--a-bastion-holds-the-whole-list-of-a-debian-packages-files-and-the-browser-narrows-it) Q-BAS-151330, Q-BAS-151331).
- **Wiki content.** The changelog and the copyright are the uploader's or the upstream's text: wiki content (R-AUTHZ-034), absent for a
  caller who may read the artifacts and not the wiki; they are shown as text, never as markup, and an address in them is not made a
  link. The file list and the licences are facts of the artifact.
- **Derived data.** `deb_contents` is not exported by a backup (R-BAK-004); after a restore the task reads the files again.

Acceptance criteria:

- The package files `dpkg-deb` builds with xz, Zstandard and gzip (fixtures of [testdata](../../../internal/formats/deb/debfile/testdata/make-fixtures.sh))
  are read alike: the changelog, the copyright with `Apache-2.0` and `GPL-2+`, the file list with the link as a name
  (`TestR_DEB_039_ThePackageFilesOfDpkgDebAreRead`, unit).
- A data archive that inflates past the cap (a file of kilobytes), one with more entries than the walk reads, one in bzip2, one that is
  no tar and one whose reading takes too long are refused with their reasons; what is kept is bounded (a changelog of thirty entries
  cut after a whole entry, a long copyright cut at a line, a file list cut and counted); a linked documentation directory is named and
  not followed; a store that fails is no refusal (`TestR_DEB_039_TheReaderStopsAtItsBounds`, `TestR_DEB_039_WhatIsKeptIsBounded`,
  `TestR_DEB_039_AStoreThatFailsIsTriedAgain`, unit). The xz block reader refuses a block that declares a 4 GiB dictionary before
  it decodes it (`TestR_DEB_039_TheXZBlockReaderBoundsTheDictionary`, unit).
- The row the job writes holds the file list as an array for a package of no file but a directory, of exactly 10,000 files and of
  10,001, which keeps 10,000 and counts 10,001 (`TestR_DEB_039_TheFileListIsAnArrayAtEveryCount`, unit).
- An uploaded package's contents answer its changelog, its copyright with the licence (which is the version's licence too) and its file
  list, filtered; a reader without the wiki gets the file list without the changelog and the copyright; a package whose data archive
  is no tar is stored and served, its contents are `unavailable`, and the reason reaches an administrator and not a writer; with the
  rows deleted, as for a store from before the reader, the contents are `pending` and the task reads them again
  (`TestR_DEB_038_039_AnUploadedPackageShowsWhatItTellsAboutItself`, integration, area `deblocal`). A version with two architectures
  answers the texts of the file it shows, and none with `texts=false` (`TestR_DEB_039_TheTextsAreThoseOfTheFileShown`, the same area); a
  text, a path, a link target and a licence hold no bidirectional control, the version's `licenses` neither, the texts' are counted, and a
  file whose name had one is marked and found by the name shown (`TestR_DEB_039_WhatChangesTheReadingDirectionIsLeftOut`, unit, and the test
  before). A cached package file's file list
  answers after its description (`TestR_DEB_037_ACachedPackageFileIsDescribedByItsControlParagraph`, area `debremote`).

### R-DEB-3980 · The scripts a package runs as root are named on its version's page and shown as text
Priority: **P1** · Covers: quader-only

Built (2026-12-26, package GAP-98): [scripts.go](../../../internal/formats/deb/debfile/scripts.go) (the reader),
[contents.go](../../../internal/formatdata/deb/contents.go) (the job). Since 2026-12-29 (package SRF-INSTALLSCRIPTS-2) the text's rules, the
rows, the operation and the page's rows are the host's ([api-and-ui.md](../api-and-ui.md) R-UI-221); Debian's words are in
[script-words.ts](../../../web/src/app/views/packages/script-words.ts) and `runNotes` of
[version-metadata.ts](../../../web/src/app/views/packages/version-metadata.ts) (the page).

A Debian package runs up to five members of its control archive as root on the machine that installs it. By the owner's decision of
2026-12-26 the version's page names them where a person decides to install, and shows their text in Details; the same for a local file, a
cached one and what a virtual repository shows of its members.

| Script | When the package tool runs it |
|---|---|
| `config` | before the installation, to ask debconf's questions |
| `preinst` | before the files are unpacked, at an installation and an upgrade |
| `postinst` | after the files are unpacked, when the package is configured |
| `prerm` | before the package is removed or its files are replaced by another version's |
| `postrm` | after the package is removed, purged or replaced by another version |

- **Where they are read.** The job `deb-contents` (R-DEB-039) reads the control archive in the same pass over the stored file, under the
  bounds of R-DEB-034. Neither archive decides for the other: a refused data archive keeps the scripts, and a control archive that cannot
  be read to its end keeps the changelog, the copyright and the file list.
- **What is kept** of each script, in the host's rows of the file (`item_scripts`,
  [Q-UI-68050](../api-and-ui.md#q-ui-68050--the-scripts-a-package-file-carries-are-one-facility-of-the-host)): the name, the declared size
  and one of four kinds.

  | Kind | What it is | The page |
  |---|---|---|
  | `text` | a file of at most 128 KiB without a NUL byte | the text, its lines and size |
  | `too_large` | a longer file | the name and the size; a script is never cut |
  | `binary` | a file with a NUL byte | the name and the size |
  | `not_file` | no regular file | the name |

- **The text** is the script's bytes in their order. A line that is not UTF-8 is read as ISO-8859-1, and CR LF is a line feed. The
  characters that change the reading direction and the other control characters but the tab and the line feed are left out, and the page
  says how many.
- **The state** of a file's scripts is `pending` (the current reader has not read the file), `read`, or `unread` (its control archive could
  not be read). Only `read` without a script means that there is none.
- **The API** ([api-and-ui.md](../api-and-ui.md) R-API-029). The version's `metadata.maintainerScripts` lists the names over its files in the
  table's order; empty when it has none, absent until the scripts of every file are read. `GET …/versions/{version}/scripts` answers those
  of one file, whatever became of its data archive; the label of a file is its architecture. The scripts are facts of the artifact and no
  wiki content: who reads the version reads them.
- **The page.** A note under the links names the scripts and says when they run ([api-and-ui.md](../api-and-ui.md) R-UI-221). **Details ›
  Package details** has a closed row per script with its text and a copy action, a long one from its first 40 lines or 4,000 characters
  on by **Show the whole script**; a version without one has the fact "Maintainer scripts: none".
- **Files stored before** are read again by the task `describe` (R-DEB-039); until then the page says that the scripts are being read.

Acceptance criteria:

- The package files `dpkg-deb` builds with xz, Zstandard and gzip answer the same scripts (`TestR_DEB_3980_TheScriptsOfDpkgDebAreRead`);
  the four kinds, the bound, the two encodings and the characters left out (`TestR_DEB_3980_WhatIsKeptOfAScript`); a refused data archive
  with its scripts and an unread control archive with its file list (`TestR_DEB_3980_NeitherArchiveDecidesForTheOther`), unit.
- A version's names are those of all its files, and are not told while one is not read
  (`TestR_DEB_3980_AVersionsScriptsAreThoseOfEveryFile`, `TestR_DEB_3980_TheMetadataNamesTheScriptsOnceTheyAreRead`), unit.
- An uploaded package's scripts are answered, to a reader without the wiki too, and named in the metadata; a file an older reader read
  answers `pending` until the task has read the file again (`TestR_DEB_038_039_AnUploadedPackageShowsWhatItTellsAboutItself`, integration,
  area `deblocal`); a cached file's are read by the same job
  (`TestR_DEB_037_ACachedPackageFileIsDescribedByItsControlParagraph`, area `debremote`).
- The migration to the host's tables keeps what was read (`TestR_DEB_3980_TheMigrationKeepsTheScriptsOfDebian`, integration, area
  `postgres`); kit check 40 reads a package file with two scripts ([scripts_test.go](../../../internal/formats/deb/scripts_test.go), unit).
- The page: `package-scripts.spec.ts`, `version-metadata.spec.ts` and `package-version.spec.ts` (web unit).

### R-DEB-031 · Debian on n replicas, without Valkey and during a drain
Priority: **P2** · Covers: quader-only

| State | Where | Across replicas | Valkey unavailable | Drain or crash of the replica |
|---|---|---|---|---|
| Package files, rows, generated index files, suites | PostgreSQL and S3 | One copy | Unaffected | Unaffected; a cut upload is retried by the client and commits once |
| Index builds | Jobs on PostgreSQL (R-ARCH-016) | One build per repository at a time (`coalesce`) | Pick-up within `jobs.poll_interval` | The job is released or expires; another worker builds from the rows; nothing partial is published |
| Signing keys | Sealed in PostgreSQL; opened in the build's memory for one call | Every worker can sign | Unaffected | The opened key goes with the process |
| A remote's release documents, index files and package files | PostgreSQL and S3 | One copy | Unaffected | Unaffected |
| Concurrent fills of one file | The flight of R-REPO-026 | One upstream request | One per replica (R-ARCH-033) | The flight is released |
| Parsed release maps for plain index paths | The replica's rendition cache, keyed by the release's SHA-256 | Each replica parses its own | Unaffected | Gone; parsed again |

- Valkey grants nothing for the format: no file, row, key, state or permission is read from it.
- No session affinity is needed (INV-12): every request of `apt-get update` may reach another replica, and an upload on one replica
  is published for all of them by the build.

Acceptance criteria:

- The e2e set `deb` runs in the `scatter` profile (R-ARCH-032): every `apt-get` row succeeds with each request on another
  `packages` replica.
- With Valkey stopped, uploads, `apt-get update` and `apt-get install` through local, remote and virtual repositories succeed
  (closing run).

### R-DEB-032 · Debian data in backups and restores
Priority: **P2** · Covers: quader-only

- **Export classes** (R-BAK-004): every table of the format is `data`. `deb_remote_releases`, `deb_remote_indexes` and
  `deb_remote_entries` are the remote's cache rows: a restore without remote caches (R-BAK-008) deletes them with the cache. It keeps
  `deb_remote_floors`, so the remote takes no release older than the newest one it had verified at the backup (Q-DEB-37510,
  [H-5170](#h-5170--a-restore-takes-a-remotes-rollback-floor-back-to-the-backups)).
- **Revision columns.** `deb_suites.change_seq` and `built_seq` are raised by 2^32 (R-BAK-022), so no `changeSeq` a client held
  before is reached falsely.
- **Fix-up.** `quader backup restore` and `quader admin post-restore` enqueue a full build of every Debian local and virtual repository,
  which runs when workers start. A build of the changed suites alone that waited or ran in the restored database becomes that full build,
  so one waits per repository. Its `Date` is later than every earlier one (R-DEB-010), so clients take the rebuilt indexes; an APT that
  holds a newer `Release` than the restored one keeps it silently until then, and its installs of a version the restore undid fail with
  404 ([Q-ARCH-1543](../architecture.md#q-arch-1543--post-restore-runs-every-fix-up-that-does-not-repair-the-export-the-full-index-builds-included)).
- **Every package file is as at the source** ([Q-DEB-302](#q-deb-302--debians-files-follow-the-platforms-journal-and-its-own-event-carries-only-where-a-file-is-listed), [Q-DEB-303](#q-deb-303--debian-journals-every-stored-package-file)). The platform's journal moves the files
  ([ha-and-helm.md](../ha-and-helm.md) R-HA-054, [storage.md](../storage.md) Q-STOR-792); Debian's storage hooks take the version rows and
  the suites with them, as for the act they repeat. Debian adds one entry, `deb.coordinates.changed`: the repository, the path, the
  SHA-256, every coordinate the file has after the change, and the actor.

  | After the backup the source … | The replay … |
  |---|---|
  | deleted a file, or moved it to another repository | moves it into the trash can; no index lists it, its pool path answers 404 |
  | restored a file from the trash can, or stored the same bytes at its path again | brings it back out of the trash can |
  | changed a file's suites and components: by the API, a second upload or a copy | sets exactly these, also on a file in the trash can |
  | stored a file the backup does not hold | leaves it missing: the backup has no row of it, as for every format |

  A `deb.coordinates.changed` entry acts only on a file the repository holds at that path with that digest, and only within the grammar
  and the bounds of R-DEB-009, the size of an index excepted; any other is `skipped` or `subject unknown`. A file in the trash can is seen, restored and purged there; until
  then an upload of its package, version and architecture answers 409 `deb_version_exists` (R-DEB-013).
- **No index names a file the repository does not serve** ([architecture.md](../architecture.md)
  [Q-ARCH-1526](../architecture.md#q-arch-1526--an-index-a-replay-left-behind-answers-503-until-its-build),
  [Q-ARCH-1534](../architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index)). The replay queues the build of
  every suite it changed. Until that build published, the index files (`dists/<suite>/…`, by-hash included) of each suite a file left
  answer 503 with `Retry-After: 5`, here and in every virtual repository above, and so do those of a suite whose build was outstanding in
  the backup ([Q-ARCH-1535](../architecture.md#q-arch-1535--a-restore-also-withholds-every-index-whose-build-was-outstanding-in-the-backup)); apt keeps the lists it has. A suite no file left is served
  throughout. Without a usable key (H-622) such a suite stays at 503, with `Retry-After: 60` and a sentence that
  says so, until an administrator acts.
- **A retired key does not sign again, and the replay erases nothing** (Q-DEB-31, Q-DEB-22). The replay runs with the owner
  credential, but its entries come from the journal in the object store, which a holder of the runtime S3 credential could write
  (R-HA-054); like every replay it therefore only restricts and never deletes content, here: never a private key.
  - `repository.signing_key.promoted` (repository, old fingerprint, new fingerprint, actor): when the restored repository holds the new
    key (as `next`, which is the common case of a key created before the snapshot and promoted after it), the replay makes it
    `primary` and sets the old one `withheld` (`applied`); the clients that trust the new key keep working. When it does not hold
    the new key (created after the snapshot), the replay sets the old primary `withheld`, so the repository has no primary: its
    builds fail with `no_signing_key` until an administrator acts, and the generation published before the restore stays served
    for every suite no file left ([H-622](#h-622--a-signing-key-created-after-the-newest-backup-is-lost-by-a-restore)).
  - `repository.signing_key.retired` (repository, fingerprint, actor): the key is set `withheld` (`applied`); a key withheld or retired
    already is `already in effect`; a key the restored repository does not hold is `subject unknown`.
  - A withheld key neither signs nor is served in `signing-key.asc`, and keeps its sealed private key. An administrator confirms the
    retirement (`DELETE …/signing-keys/{fingerprint}`, which erases the private key and writes `repository.signing_key.retired`) or
    reinstates the key (`POST …/signing-keys/{fingerprint}/reinstate`, R-DEB-015), so an entry costs availability until an
    administrator acts, never a key ([H-4751](../../security/backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)).
    Each change raises `change_seq` of every suite of the repository, so the next build re-signs with what is left. The replay
    output lists every repository with a withheld key or without a primary.
- **Trust narrowings come back too** (Q-DEB-34).
  - A coordinate removed from a file is removed again by the entry of `deb.coordinates.changed` above.
  - The `upstreamKeysRemoved` part of `repository.narrowed` (R-REPO-061, Q-REPO-274): the replay removes those fingerprints from
    the restored `deb.upstreamKeys` and clears `verified_by` of the releases they verified; a remote left without keys is
    disabled (`suspended`), so it never serves unverified what its keys used to check
    ([Q-REPO-61180](../repositories-and-proxy.md#q-repo-61180--the-upstream-keys-of-every-format-are-one-part-and-a-remote-left-with-weaker-keys-is-disabled)).

Acceptance criteria:

- The restore drill of R-BAK-029 holds a package uploaded before the snapshot: after the restore `apt-get install` of it succeeds.
- After `quader admin post-restore` APT sees in the repository, and in a virtual one above it, what it sees at the source: a package
  deleted after the backup is in no index and answers 404, one restored or stored again is listed, and one moved between suites is listed
  where it was put last. Before the builds the index files of the suites a file left answer 503, and no index names a file that is not
  served (`TestR_DEB_032_APostRestoreListsEveryPackageFileAsTheSourceDid`, area `deblocal`).
- A key created before the snapshot and promoted after it: after the restore the new key is `primary`, the old one `withheld`
  with its sealed private key in place, `apt-get update` with the new keyring succeeds; confirming the retirement erases the old
  private key, and reinstating instead makes it `next`.
- A key created and promoted after the snapshot: after the restore the old primary is `withheld`, the builds fail with
  `no_signing_key`, and the replay output names the repository.
- A fingerprint removed from `deb.upstreamKeys` after the snapshot is removed again after the restore, and a second replay reports it
  `already in effect`.

### R-DEB-033 · Audit events and metrics
Priority: **P2** · Covers: quader-only

| Event | When | Journal |
|---|---|---|
| `authz.write.allowed` with `deploy` or `delete` | uploads, coordinate changes, deletions (R-AUTHZ-029) | — |
| `package.published` | a package file an upload stored, with the guards of a name's first version (`claim`, `shadowCheck: undetermined`) and the security event `repository.remote_package_shadowed` when the upload shadows a remote member's name ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048, Q-REPO-431) | — |
| `deb.package.deleted` | a package file removed, beside the file's own `artifact.deleted` or `artifact.moved`, which carries the journal entry | — |
| `deb.coordinates.changed` | coordinates replaced, or added by an upload or a copy of the stored bytes (R-DEB-009) | yes |
| `repository.signing_key.created`, `.promoted`, `.retired`, `.reinstated` | the custody's events of every format with keys, with `format: deb` ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-080); `.promoted` and `.retired` are journaled | yes |
| `repository.narrowed` with `upstreamKeysRemoved` | fingerprints removed from `deb.upstreamKeys` (R-DEB-020, R-REPO-061) | yes |
| `deb.upstream_signature_invalid` (security) | a remote's release failed verification; at most once per repository, directory and hour for the cluster | — |

| Metric | Type | Labels | Meaning |
|---|---|---|---|
| `quader_index_builds_total` | counter | `format` (`deb`), `class`, `outcome` (`published`, `unchanged`, `failed`) | Index builds, shared by every format that builds its index ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-081) |
| `quader_index_build_seconds` | histogram | `format`, `class` | Duration of a build that published or failed |
| `quader_index_delay_seconds` | histogram | `format`, `class` | From the first change a build covers to its commit (R-DEB-010) |
| `quader_deb_upstream_signature_failures_total` | counter | `repo`, `reason` | R-DEB-020 |
| `quader_deb_release_rollbacks_total` | counter | `repo` | Older release documents kept out (R-DEB-019) |
| `quader_deb_unverified_fills_total` | counter | `repo` | Package files stored without an announced digest (R-DEB-022) |
| `quader_deb_remote_parse_total` | counter | `outcome` (`parsed`, `skipped`, `failed`) | Runs of `deb-remote-parse`: `parsed` replaced or removed the rows of an index, `skipped` had nothing to parse (the rows match the release, no usable release, the repository gone, or a run of a directory's scope, which enqueues the parses), `failed` ended with an error; an attempt the queue retries counts again |
| `quader_deb_remote_index_parses_total` | counter | `result` (`read`, `continued`, `superseded`) | Indexes a parse took on, in the job, a mirror's pass or an administrator's read of one: `read` from the first paragraph, `continued` from the cursor of a cut parse, `superseded` a pending generation given up because the release lists another file ([Q-DEB-179](#q-deb-179--a-parse-takes-the-unfinished-generation-of-the-same-file-over-and-its-writer-is-a-token)) |

Acceptance criteria:

- After the e2e set `deb`, `quader_index_builds_total{format="deb",outcome="published"}` grew and the request log contains no
  `PRIVATE KEY` and no token.

### R-DEB-034 · Limits for untrusted content
Priority: **P2** · Covers: quader-only

Every uploaded package and every upstream document is untrusted input ([architecture.md](../architecture.md) R-ARCH-028); the
format reads it through `internal/formats/untrusted` with these bounds, which only tighten the defaults:

| Input | Bounds |
|---|---|
| `.deb` archive (`untrusted.NewAr`) | at most 8 members, names of at most 16 bytes, member sizes that add up to the body; the upload skips the data archive and never decompresses it |
| Data archive (R-DEB-039, read with the control archive by the job `deb-contents` after the file is stored) | gz, xz or Zstandard, inflated as a stream and never extracted; 2 GiB inflated, 200,000 entries, 2 minutes per file, a dictionary or window of 64 MiB (xz parsed block by block by Quader); kept: the changelog's newest 64 KiB, the copyright's first 64 KiB, 10,000 file names and 1 MiB of them and the links' targets; links and devices are names, never followed (the option of [ansible.md](ansible.md#q-ans-91--a-symbolic-link-that-stays-inside-a-collection-is-admitted-and-never-followed) Q-ANS-91 is not needed: no entry is opened by its name); a crossed bound refuses the archive's facts and never the file (Q-DEB-141) |
| Control archive | 16 MiB compressed, 64 MiB decompressed, a dictionary or window of 64 MiB ([Q-ARCH-1560](../architecture.md#q-arch-1560--a-foreign-stream-decodes-with-a-dictionary-or-window-of-at-most-64-mib)), 1,000 entries, a ratio of 100:1, `control` at most 1 MiB, no link in place of `control`; the text of a maintainer script up to 128 KiB, whole or not at all (R-DEB-3980) |
| deb822 paragraphs (control, `Release`, `Packages`, `Sources`) | 512 fields per paragraph, 508 of them for an uploaded package's (R-DEB-007), 1 MiB per field, field names and continuation lines as R-DEB-007 |
| Release documents | 16 MiB, 100,000 checksum lines; one cleartext message; a `Hash` armor header, when present, matches its signatures |
| `Packages` and `Sources` of a remote; a member index a virtual build merges | R-DEB-023: 1 GiB decompressed, a dictionary or window of 64 MiB, 1,000,000 paragraphs; a local repository's own index holds at most 1 GiB and 500,000 (R-DEB-009) |
| OpenPGP input | `deb.upstreamKeys`: 256 KiB, 32 certificates; an imported secret key: 64 KiB; 32 signatures per document |
| Every pass | the 30 s deadline of R-ARCH-028, except the parse job (its own timeout of 10 minutes) and the reading of a data archive (2 minutes per file) |

- **Index injection.** Every paragraph Quader writes is built from parsed fields, never from bytes copied unparsed: a field value
  cannot hold a blank line (which would start a new paragraph), a computed field (`Filename`, `Size`, the digests) is never taken
  from the input, and field names follow R-DEB-007. A virtual merge validates each remote paragraph the same way and leaves one that
  fails out, counted.
- Paths in an upstream's `Filename` that are absolute, hold `..`, a backslash, a control character or a bidirectional control are
  skipped by the parse (R-DEB-023, [architecture.md](../architecture.md) R-ARCH-005), so a remote never fills a path outside its
  repository or one that lists in another order than its characters have.
- The conformance kit's crafted inputs (R-ARCH-010) gain a `.deb` whose control archive expands to 10 GiB, a control file with
  100,000 fields, an `ar` archive with a duplicate `control.tar.gz`, and an `InRelease` with 200 signatures; each is refused within
  5 s with 413 or 422.

Acceptance criteria:

- The crafted inputs above are refused within 5 s, and the replica's memory stays within 512 MiB of its baseline (R-ARCH-028).
- A remote `Packages` whose paragraph says `Filename: ../../../etc/shadow` is skipped and counted, and nothing outside the
  repository's paths is requested from the upstream.
- A field at the bound in the most continuation lines it allows (524,287 lines of one character) parses, and its long description
  reads, in linear time: about 30 ms each on the development machine, where appending each line to the value took 22 s and 30 s.
  One line more is the 413.

### R-DEB-035 · Test suites
Priority: **P2** · Covers: quader-only

- **Unit:** the grammars and the version order of R-DEB-002; the deb822 parser and writer with crafted inputs and fuzz targets
  (kit `fuzz.go`); the `ar` reader; the `Packages` and `Release` renderers (determinism, order, field rules); the merge of R-DEB-025
  over fixtures; the OpenPGP signer and verifier against keys generated in the test; the format conformance kit with no check
  skipped.
- **Counting stub archive** (`test/debstub`): a deterministic APT archive generated in code (no recorded third-party data) with
  real, installable `.deb` files (`quader-hello` and friends, each installing a script that prints a fixed line), the suites `stable`
  and `testing`, the components `main` and `contrib`, the architectures `amd64`, `arm64` and `all`, a `Sources` index with one
  source package, a flat directory `binary/` and a flat root, an index of 70,000 synthetic paragraphs for the bounds, signed by
  test keys (EdDSALegacy, generated from fixed seeds) with creation times an hour back; counters per host, method and path;
  switches: by-hash on or off, `InRelease` absent (only `Release` and `Release.gpg`), an `InRelease` without a `Hash` armor
  header, a new generation of a suite (with the upstream's by-hash history and pdiffs: a `*.diff/Index` and its patches), a
  signature by an unknown key, by an expired key with a backdated signature time, a broken signature, a SHA-1 signature, an older
  `Date`, a `Date` 20 minutes ahead, a passed `Valid-Until`, a `Valid-Until` six days ahead, a suite that answers 404, a package
  file that does not match its index, an index that matches no release, a delay per response, down, and the throttling modes of
  R-REPO-059. The stub as built (T-17 WP5): the large index is the suite `bulk`; the keys a, b, c (valid) and d (expired) have fixed
  seeds and creation dates (Q-DEB-70); `InRelease` is framed as `gpg` writes it and indexes are plain and gzip (Q-DEB-73); the paths,
  the switches and the control API are described in [developer/deb.md](../../developer/deb.md).
- **Integration** (`test/integration/deb`, the stack of R-HA-051: PostgreSQL, Valkey with Sentinel, S3, several replicas): every
  acceptance criterion of this page that names the protocol, over HTTP; `TestR_AUTHZ_007_DebActionMap`; remote and virtual against
  the stub; mirror passes in `test/integration/mirror` (the Debian criteria of [Mirror discovery](#mirror-discovery)); the
  read budget rows of R-ARCH-027 (`test/integration/querybudget`).
- **e2e** (kind, the chart, the `scatter` profile, three `packages` replicas, two workers): client pods from the images
  `debian:13`, `debian:12`, `ubuntu:24.04` and `ubuntu:22.04`, pinned by digest in `tools/versions.env` (Q-DEB-108), trusting the dev CA through
  `Acquire::https::CAInfo`, with the rendered setup snippets (Q-DEB-27). APT runs with `--error-on=any`, so a warning fails the row,
  and never with `trusted=yes`. Set `deb` (every change that touches the format): `apt-get update` and `apt-get install` of a
  package and running it, in each image, through `deb-local` (after an upload by the test and the index wait), `debian` in mode
  `pullThrough`, `debian-mirror` after a pass with the stub stopped, and `apt` (a local and a remote package; the claim row); an
  anonymous read; a keyring with another key, which must fail; the rotation table of R-DEB-017 on Debian 13, Ubuntu 24.04 and
  Ubuntu 22.04; the flat root `deb <repo URL> ./` on Ubuntu 24.04. No set `deb-long` (2026-11-23): the delay bound of
  R-DEB-010 under load and the bound of R-DEB-026 with `compression: ["xz"]` (a case of `debvirtual`) run in `make test-performance`
  (Q-DEB-59), and what a drain of the worker that runs a build shows, a build stopped before its commit, is an
  integration case of R-DEB-010 ([deb.md](../../developer/deb.md#what-is-built-and-what-is-not)). One cluster shares one clock, so the time rules of Q-DEB-30 are proven by the
  integration asserts of R-DEB-010 and R-DEB-016, not by the e2e set. The set `deb` carries a Debian mirror of the stub (`TestDebMirror`), and a pass on two worker processes while clients install through it and
  the drain of the node whose process runs a Debian pass are not built (R-REPO-058, R-REPO-059, Q-REPO-306).
- **Closing run** (the full run of Test and Release on the commit that closes the phase): the set `deb` with Valkey stopped, and a
  read-only check against the Debian archive: a `pullThrough` remote of `https://deb.debian.org/debian/` with Debian's archive key
  (fetched in the test and checked against a fingerprint pinned in the test) and `apt-get install hello` in `debian:13`, at most 30
  upstream requests.

Acceptance criteria: the suites are green in CI for every change that touches the format, and the closing run is green.

## Mirror discovery

What a Debian remote in mode `mirror` discovers and stores ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-050
to R-REPO-052; tests name R-REPO-051). The engine, the bounds and the throttling are the core's; this section is what the format
contributes through its mirror lister (R-ARCH-008, `MirrorLister`). An APT archive is not mirrored without a choice: the Debian
archive alone holds many suites, four components, several architectures and the sources of everything. The mirror keeps the
suites, components and architectures the operator names (Q-DEB-17).

- **What an archive offers.** No list of its suites: a suite is known by its name. Per suite a release document that lists the
  components, the architectures and every index file with its size and digests; a `Packages` index per component and architecture
  that lists every binary package with its `Filename`, `Size` and `SHA256`; a `Sources` index per component.
- **Methods** (`discover.Method`):
  - `feed`: not offered; APT archives have no change feed.
  - `listing` (what `auto` takes): the `Packages` indexes of the mirrored suites, components and architectures and `binary-all`,
    and the `Sources` indexes with `sources: true`. Every pass is full.
  - `names`: the patterns of `remote.mirror.include` without a wildcard (and the names the delivery rules allow, [remote-curation.md](../remote-curation.md)
    R-CUR-017), read as package names and looked up in the same indexes.
  - As for every method, the names the repository holds are added (R-REPO-051).
- **The index step** (before the first page of names; R-REPO-053, [Q-DEB-182](#q-deb-182--a-pass-lists-its-indexes-then-reads-them-one-by-one-while-the-packages-of-the-ones-read-are-stored)).
  The pass first reads the release documents and lists the indexes of the scope, `Packages` and `Sources` of every suite before the
  translations; then it reads the indexes one by one. The packages of an index that is read are stored while the next one is read; what
  needs the whole scope (the names of the pass, their count, the end of the pass) waits for the last index. A pass that is stopped keeps
  the indexes it parsed, the cursor in the one it was reading and the packages stored; its next attempt goes on there. For each mirrored
  suite: its release document through `discover.Upstream.Document`
  (stored, revalidated when expired or when validated before the pass's attempt began, R-REPO-051), verified by a key of the
  current set and not expired (R-DEB-020, R-DEB-024); then each
  kept index file the way a client asks for it: by hash through `discover.Upstream.Artifact` when the release says
  `Acquire-By-Hash: yes`, else at its plain path through `Document`, in every compression variant the release lists and the upstream
  serves (a listed variant the upstream answers 404 for, such as an uncompressed `Packages`, is skipped); the
  `i18n/Translation-<language>` files of `translations` and the `dep11` and `cnf` files below the same way; then the parse of R-DEB-023 for each `Packages` and `Sources`
  the pass needs, which the lister runs in the pass through the data port instead of waiting for the job (Q-DEB-91). A client takes
  the strongest hash a release lists, so with a `SHA512` section each index file is kept by that hash as well (Q-DEB-92); every
  variant the release lists is kept, not only the one the parse reads (Q-DEB-95). A suite the upstream does
  not have is noted (`suite_unavailable: <suite>`) and skipped; a component or architecture its release does not list is noted and
  skipped. The notes are `suite_unavailable: <suite>`, `release_unverified: <suite>`, `release_expired: <suite>`,
  `release_rollback: <suite>` (older than the floor of R-DEB-019, with no newer one stored) and `index_unlisted: <path>`, carried in the note of the first page of names, which then marks the discovery as incomplete so the status shows
  them (Q-DEB-94), each as a sentence
  ([Q-DEB-73960](#q-deb-73960--the-mirror-status-says-in-a-sentence-which-suite-a-pass-left-out-and-why)).
- **The files of desktops and `command-not-found`** ([Q-DEB-12660](#q-deb-12660--a-mirror-keeps-the-dep11-and-cnf-files-its-releases-list-without-a-setting)).
  Read last, kept as they are, never parsed; a file the release does not list is no note, because `apt` asks only for what a release lists:

  | File below a named component, in every listed variant | Asked for by |
  |---|---|
  | `dep11/Components-<architecture>.yml` of the named architectures | the software centre of a desktop |
  | `dep11/icons-<size>.tar` in `48x48`, `64x64` and `128x128`, each also as `<size>@2` | the same, for its icons |
  | `cnf/Commands-<architecture>` of the named architectures | Ubuntu's `command-not-found` |
- **Names.** The distinct package names of the pass's parsed indexes that the scope admits (patterns, claims, the name rule of
  R-DEB-002), in name order, in pages of the engine's limit, with the cursor `{"last": "<name>"}` within the pass (at most 4 KiB);
  there is no cursor between passes.
- **The plan of a name.** The rows of the name in the pass's indexes: per version the package files of the mirrored architectures
  and of `all` and, with `sources: true`, the files of its source package; each an item with its path, its announced size and its
  version, newest first by dpkg order. The digests reach the engine through the gate of R-DEB-022 from the same rows, so every file
  a pass stores is verified. A version counts once for `maxVersionsPerPackage`, however many files it has (the engine counts
  versions, not items: the correction of `SelectItems` that the OCI phase brings, built here if it is not on main yet).
- **Moving suites.** Every pass revalidates each release document; a changed release brings new index files, new rows and new
  versions to plan; the files of older versions stay, because the mirror deletes nothing (R-REPO-051). Superseded index files are
  the housekeeping of R-DEB-021.
- **What stays out.** Index files of other suites, components and architectures; `Contents-*`, other translation languages, pdiffs,
  `debian-installer` indexes and `.udeb` files; `Sources` unless `sources: true`. A client asking for one of them is served by
  pull-through while the upstream is reachable, and its request fails while it is not
  ([H-628](#h-628--an-offline-mirror-fails-the-update-of-a-client-with-apt-file)).
- **Hosts.** The upstream origin; `MirrorHosts` is empty.
- **Offline.** After a complete pass, `apt-get update` and `apt-get install` of a mirrored version succeed with the upstream
  unreachable: the stored release document (served stale by R-REPO-029), its kept index files and the package files. A release
  whose `Valid-Until` passes while the upstream stays unreachable is refused by the clients themselves; Quader cannot sign an
  upstream's release anew.
- **Bounds.** R-REPO-052 applies; the sizes the rows announce let `maxBytes` be checked before each fetch. A component of a Debian
  suite holds tens of thousands of packages per architecture, so the defaults keep one component and one architecture, and the
  well-known upstream needs `remote.mirror.include` or `maxBytes` as well (R-DEB-024).

Acceptance criteria (integration, the stub of R-DEB-035):

- A stub with `stable` (components `main` and `contrib`; architectures `amd64`, `arm64`, `all`) and a mirror with `suites:
  ["stable"]` and the defaults: the pass stores `stable`'s `InRelease`, the `Packages` files of `main/binary-amd64` and
  `main/binary-all` and every package file those indexes list; the stub records no request for a file of `contrib` or `arm64`.
- With `suites: ["stable", "testing"]`: the pass stores each variant of `main/i18n/Translation-en` that `testing`'s release lists, by
  its SHA256 and its SHA512, and nothing below `stable`'s `main/i18n/`, whose release lists no translation. The same holds for
  `testing`'s `dep11` and `cnf` files of `amd64` and its icons: they are served with the stub stopped, `arm64`'s are not requested,
  and the pass notes nothing about `stable`, which lists none.
- With `includePatterns: ["quader-*"]` and `maxVersionsPerPackage: 1`, and `quader-hello` in the versions `1.0` and `1.1`: the pass
  stores `1.1` of each `quader-*` name only; `apt-get install quader-hello=1.0` through the remote still succeeds by pull-through.
- A second pass with nothing changed upstream sends one conditional request per release document and no request for an index or
  package file; after the stub publishes a generation with one new version, the next pass stores its index files and the new file.
- With `maxBytes` below the mirrored size the pass ends `bound_reached`, and a package it did not store still installs by
  pull-through.
- After a pass, with the stub stopped, `apt-get update && apt-get install quader-hello` through the remote succeeds.
- The stub signing with an unknown key: the pass's discovery fails with `deb_upstream_signature_invalid` and nothing new is stored.

## Test plan

Where each requirement is proven (R-DEB-035 has the suites; the testing rule of the phase run asks for integration over HTTP
against PostgreSQL, Valkey with Sentinel and S3 plus the conformance kit, and e2e with the real clients on several replicas):

| Requirements | Unit | Integration (`test/integration/deb`, `…/mirror`) | e2e set |
|---|---|---|---|
| R-DEB-001 to R-DEB-005 (format, names, layout, permissions, errors) | grammars, version order, route table, `Classify` | formats API, `TestR_AUTHZ_007_DebActionMap`, error shapes, headers | `deb` |
| R-DEB-006 to R-DEB-009 (upload, control, storage, coordinates) | `ar` reader, deb822 parser, crafted inputs, canonical paths | uploads over HTTP, idempotency, immutability, coordinates API, properties | `deb` (upload by the test, install) |
| R-DEB-010 to R-DEB-014 (builds, content, by-hash, deletion, state) | renderers, determinism | parallel uploads on three replicas, fault-injected build, Valkey stopped, by-hash retention, trash, reindex, index wait | `deb` (`Packages.xz` by hash); the delay bound in `make test-performance` (Q-DEB-59) |
| R-DEB-015 to R-DEB-018 (keys, signatures, rotation, public key) | signer and verifier | key API, sealing, import rules, dual signatures, promotion, journal entry | `deb` (verification in four images, a wrong keyring fails, the rotation table) |
| R-DEB-019 to R-DEB-023 (remote) | release parser, anti-rollback decision | the counting stub: byte-for-byte release, verification, rollback, pair, by-hash, plain-path check, pool digests, parse rows, shadowing check | `deb` (remote `pullThrough`) |
| R-DEB-024, Mirror discovery | plan over fixtures | stub passes (suites, components, architectures, translation, `dep11` and `cnf`, patterns, versions, bound, moved suite, unknown key, offline) | `deb` (a pass, `TestDebMirror`; a pass on two worker processes while clients install and the drain are not built) |
| R-DEB-025 to R-DEB-028 (virtual) | merge over fixtures; uploads through the target (the dispatcher, the decision point) | merge order, claims, member paths, gate, member without stored copy, refresh; the delay bound in `make test-performance` | `deb` (local and remote packages through `apt`, the claim row) |
| R-DEB-029, R-DEB-030 (setup, screens) | templates render, kit check 8 | view API | `deb` (rendered snippets), browser journey of the package and key screens |
| R-DEB-031 to R-DEB-035 (replicas, backups, metrics, limits, suites) | crafted inputs (kit) | Valkey stopped, journal replay of deletions and retirements, read budget rows | `deb` in `scatter`; closing run with Valkey stopped; restore drill (R-BAK-029) |

## Catalog coverage

Every entry of the catalog page, with what this phase does (Q-DEB-2). "Built" means specified on this page and built in T-17;
"FULL.md" means it stays in the FULL.md row for a later phase; "Not offered" means Quader decided against it.

<details>
<summary>PKG-DEB-001 to PKG-DEB-028</summary>

| Entry | Decision | Where |
|---|---|---|
| PKG-DEB-001 Three classes | Built; the federated class is outside the phase (no federation exists) | R-DEB-001 |
| PKG-DEB-002 Automatic layout and coordinates | Built; coordinates are rows, not properties, and Quader chooses the pool path | R-DEB-003, R-DEB-008, R-DEB-009, Q-DEB-5 |
| PKG-DEB-003 Flat layout | Not offered for local and virtual repositories; flat upstreams served by remote pull-through | R-DEB-021, Q-DEB-23 |
| PKG-DEB-004 Deploy with coordinates | Built as `PUT upload/<file>` with query parameters, and on the screen as **Upload package** with distributions and components | R-DEB-006, Q-DEB-3, Q-DEB-152, Q-DEB-153 |
| PKG-DEB-005 Several coordinate sets | Built: repeated or comma-separated parameters, the coordinates operation | R-DEB-006, R-DEB-009 |
| PKG-DEB-006 Architecture-independent packages | Built | R-DEB-009, R-DEB-011, R-DEB-013 |
| PKG-DEB-007 Source packages | Built for remote repositories (pull-through, and a mirror with `sources: true`); uploads of source packages and a generated `Sources` stay in FULL.md | R-DEB-021, R-DEB-024, Q-DEB-28 |
| PKG-DEB-008 Automatic index calculation | Built as a job with a delay bound | R-DEB-010 |
| PKG-DEB-009 Validation and index status | Built stricter: an invalid package is refused, never stored unindexed; no switch | R-DEB-007, Q-DEB-4 |
| PKG-DEB-010 Control fields as properties | Built in part: read-only `deb.*` properties and the package screen; a search over control fields stays with the search work of FULL.md (M8) | R-DEB-007, R-DEB-030 |
| PKG-DEB-011 Index compression | Built: gzip always, xz on request; bzip2 and LZMA not offered | R-DEB-011, Q-DEB-7 |
| PKG-DEB-012 Debug-symbol packages | FULL.md | Deferred |
| PKG-DEB-013 Acquire-by-hash | Built, always on, SHA-256, retained by time and generations; no switch | R-DEB-012, R-DEB-021, Q-DEB-8 |
| PKG-DEB-014 MD5 in `Packages` | Built: always written; no switch | R-DEB-011 |
| PKG-DEB-015 Origin and Label | Built as repository settings, effective with the build their change enqueues | R-DEB-008, R-DEB-011 |
| PKG-DEB-016 Recalculate metadata | Built as the reindex of R-REPO-016 | R-DEB-014 |
| PKG-DEB-017 Release signing | Built | R-DEB-016 |
| PKG-DEB-018 Keys per repository and rotation | Built: a generated key per repository, a next key that co-signs, promotion; keys are not picked by name from a shared store | R-DEB-015, R-DEB-017, Q-DEB-9, Q-DEB-11 |
| PKG-DEB-019 Instance-wide default key | Not offered: every repository has its own key | Q-DEB-9 |
| PKG-DEB-020 Public key for clients | Built | R-DEB-018 |
| PKG-DEB-021 Remote repositories | Built; browsing an upstream before anything is cached is not offered (an APT archive has no listing besides its indexes) | R-DEB-019 to R-DEB-023 |
| PKG-DEB-022 Coordinates of cached remote packages | Built automatically from the parsed index rows; no manual action | R-DEB-023 |
| PKG-DEB-023 Virtual repositories | Built | R-DEB-025 to R-DEB-028 |
| PKG-DEB-024 Create a snapshot | FULL.md | Deferred |
| PKG-DEB-025 Resolve and delete snapshots | FULL.md | Deferred |
| PKG-DEB-026 APT source configuration | Built (deb822 and one-line forms; `deb-src` for remotes) | R-DEB-029 |
| PKG-DEB-027 Authenticated access | Built through `auth.conf.d`; credentials in a source URL are not recommended | R-DEB-029 |
| PKG-DEB-028 Companion CLI | Not offered: Quader has no companion CLI | Q-DEB-2 |

</details>

## Changes to other pages

The decisions of this page change other pages. Each change is made by the work package that builds its mechanism, in the same
change as its code, because several blocks are held equal to the
code by tests (the contract blocks of R-ARCH-008 and R-ARCH-009 by `TestR_ARCH_008_TheWrittenContractEqualsTheCode`). The decision
IDs of other pages below are reserved for those edits and recorded there by the package that applies them:

| Page | Change | Decision |
|---|---|---|
| [README.md](../README.md) | Pages table: the row of this page (made with this page) | Q-DEB-1 |
| [architecture.md](../architecture.md) | R-ARCH-005 and Q-ARCH-42: a `.` segment directly after the address of a repository whose format declares a flat root reaches the format's routes uncleaned; R-ARCH-008: the optional interface `NameServer` of a remote adapter (`RemoteCaps.Names`, asked with a `NameQuery` that names the virtual repository whose scope decides) and the serve-facts kinds `index_unit` (an index that waits for a build after a restore, Q-ARCH-1534) and `deb_remote` (the digest a parsed index announces for a remote path); R-ARCH-010: the format's crafted inputs; R-ARCH-012: the format as the first job-built index, its generated items and its delay bound; R-ARCH-015: the `rev_seq` check does not apply to a job-built merged index, whose visibility is the format's delay bound; R-ARCH-016: an enqueue into a `coalesce` key with an earlier run time moves the waiting job earlier, and a reindex upgrades a waiting automatic build to a full one; R-ARCH-027: the read budget rows of the format (a plain index path of a remote costs two statements); R-ARCH-028: `untrusted.NewAr` and the xz and zstd readers; R-ARCH-032: the per-replica cache of parsed release maps; the leaf packages of the format and `internal/openpgp` in the layer table; the stale pointer of the setup templates (R-API-030) | Q-ARCH-380, Q-ARCH-381, Q-ARCH-382, Q-ARCH-383, Q-ARCH-384, Q-ARCH-385, ADR-170, ADR-172 |
| [repositories-and-proxy.md](../repositories-and-proxy.md) | R-REPO-003: a format without a package document names its remote's `NameServer`; R-REPO-009: a format's data port may add rows in the transaction that creates a repository of the format (the first signing key); R-REPO-016: the endpoint is built, 405 for formats without a job-built index until their rebuild exists, and a reindex upgrades a waiting automatic build; R-REPO-019 and R-REPO-020: a Debian virtual repository's merged index is one stored generation for every caller (not a per-replica cache, no `rev_seq` check, visibility by the format's delay bound, a partial merge never published) and its index reads need `read` on every member; R-REPO-048: the shadowing check asks the `NameServer` in the virtual repository's scope when the format has no package document; R-REPO-050: Debian can mirror, `deb.mirror` is kept like the patterns; R-REPO-052: the well-known Debian upstream; R-REPO-061 and Q-REPO-246: the removal of fingerprints from `deb.upstreamKeys` is the part `upstreamKeysRemoved` of `repository.narrowed`; the background `Upstream` for one job run of one remote repository outside a pass | Q-REPO-270, Q-REPO-271, Q-REPO-272, Q-REPO-273, Q-REPO-274 |
| [storage.md](../storage.md) | R-STOR-003: a virtual repository of a format with a job-built index holds the generated items of its indexes; the publication port that writes a generation's generated items (blobs first, one transaction with the caller's own writes, removals, `modified_at` given by the caller); R-STOR-018, R-STOR-019, R-STOR-007: generated items are never written, deleted, copied or moved by a client (409 `generated_item`); R-STOR-028: the summary lists a virtual repository that holds generated items; R-STOR-029: generated items count toward usage and are exempt from quota admission | Q-STOR-180, Q-STOR-181, Q-STOR-182 |
| [authorization.md](../authorization.md) | R-AUTHZ-007: the per-format notes list the Debian table of R-DEB-004 and `TestR_AUTHZ_007_DebActionMap`; R-AUTHZ-009: the gate of a Debian virtual repository's index reads (rule 4 for a format whose merged index cannot depend on the caller) | Q-DEB-19, Q-DEB-20 |
| [backup-and-restore.md](../backup-and-restore.md) | R-BAK-004: the format's tables; R-BAK-008: the remote's parsed rows go with the cache; R-BAK-022: the full build after a restore; R-BAK-024: the Debian entries (changed coordinates, key promotions and retirements) and that the key replay withholds and never erases | Q-DEB-22, Q-DEB-31, Q-DEB-34 |
| [ha-and-helm.md](../ha-and-helm.md) | R-HA-054: the journal flags of `deb.coordinates.changed`, `repository.signing_key.promoted` and `repository.signing_key.retired`; R-HA-052: the Debian rows of `mirror-long` (no set `deb-long`, Q-DEB-59) | Q-DEB-22, Q-DEB-31, Q-DEB-34 |
| [api-and-ui.md](../api-and-ui.md) | The management operations of R-DEB-009, R-DEB-014 and R-DEB-015 (with confirm and reinstate of a withheld key); the `apt` setup templates and guide; the signing key panel and the index state on the repository screen | Q-DEB-12 |
| [operations-and-observability.md](../operations-and-observability.md) | The audit events and metrics of R-DEB-033; the job kinds `deb-index`, `deb-remote-parse` and the task `deb-index-refresh` | — |
| [endpoints.md](../endpoints.md) | R-EP-018: the format has no exposure adapter, so an endpoint with exposure rules does not serve it; a caller who may not fill a remote member reads the cached-only index, so every file a merged index shows it can be downloaded | Q-DEB-26, Q-DEB-148 |
| [vulnerability-scanning.md](../vulnerability-scanning.md) | R-VULN-003: the ecosystem `Debian` is imported; R-VULN-009: a package file is matched by its source package in the release of its suite; R-VULN-039: `no_release` | Q-DEB-149 |
| [decisions.md](../../decisions.md) | ADR-170, ADR-171, ADR-172 and the table rows of Q-DEB-1 to Q-DEB-43 | — |

## Curation of a remote

### R-DEB-036 · The upstream catalogue and the delivery rules of a Debian remote
Priority: **P1** · Covers: quader-only

What a Debian remote answers to the catalogue and the rules of [remote-curation.md](../remote-curation.md) (R-CUR-003, R-CUR-007), from
the protocol research of 2026-11-23. The archive format is static files: there is no search and no listing of suites in the protocol,
and `apt search` is local, over the `Packages` indexes and their `Translation` files (apt-cache(8)). A server that holds those files
answers what `apt search` answers.

| Capability | Debian |
|---|---|
| Search | `index`: over the indexes the remote holds (R-DEB-023), the words AND-ed, each a case-insensitive substring of the package name, its `Provides`, its short description (`Description` of the `Packages` record) and its long description (`Description-en` of `i18n/Translation-en`, matched by `Description-md5`, or the continuation lines of the record's own `Description`, Q-CUR-269), or of the name and `Provides` only with **Names only** (`apt-cache search --names-only`); no regular expression (Q-CUR-16). 50 hits a page, by name. A suite whose indexes the remote does not hold is not searched, and the screen says which. The hint under the search field ([Q-CUR-166](../remote-curation.md#q-cur-166--the-hint-under-the-upstream-search-is-a-code-the-screen-says-in-its-language)) is `aptIndex` |
| Levels | `suite` → `component` → `architecture`: the suites the remote knows (those whose release it stored, and `deb.mirror.suites`; a suite is not listable in the protocol, so a person adds one by its name with **Read the index**), the components and architectures of its parsed indexes and those its release names (the suite's `InRelease`, else its `Release`, the stored copy while it is fresh: at most two requests a listing), a named level whose index is not parsed listed in `unread` with its own **Read the index** ([Q-CUR-272](../remote-curation.md#q-cur-272--debians-levels-list-what-the-release-names-and-mark-what-quader-has-not-read)); a release that does not read leaves the parsed ones. A level that lists nothing is unknown when the suite has no release or its `Components` or `Architectures` do not name the component or the architecture ([Q-CUR-165](../remote-curation.md#q-cur-165--a-level-the-upstream-does-not-have-says-so-with-the-formats-naming-rule-and-one-suggestion-built-from-it)) |
| Read the index | a download ahead of a suite's release (verified against `deb.upstreamKeys`, R-DEB-020), and the `Packages` of the chosen components and architectures (a suite: those of `deb.mirror`, by default `main` and `amd64`; a component or an architecture: that one) with the architecture `all` and their `Translation-en`, parsed by R-DEB-023 in the run: a queue row (R-CUR-011) whose name is the level as the levels API spells it (`trixie`, `trixie/main`, `trixie/main/amd64`) and whose version is empty, started by whoever may populate the repository or manages it and charged to that person, as a client's `apt update` would be ([Q-CUR-270](../remote-curation.md#q-cur-270--read-the-index-is-a-row-of-the-download-queue-charged-to-who-starts-it-parsed-in-its-run)); the first lookup a person asks on a remote no index of which is read starts it on the screen (one opened from an address offers it) for the first of `deb.mirror.suites`, else the preset's suite (`stable`, `stable-security`, Ubuntu's `noble`), and for none on an archive of no preset ([Q-CUR-297](../remote-curation.md#q-cur-297--a-first-lookup-on-a-remote-whose-indexes-quader-reads-reads-the-index-it-needs), [Q-CUR-298](../remote-curation.md#q-cur-298--a-first-read-takes-the-level-the-remote-names-first)) |
| Lookup and versions | the rows of the name in the indexes held: version, architecture, `Size`, `SHA256`, section, the source package; versions are compared by dpkg's order. A lookup, a search or a level that found nothing is not kept by the catalogue's cache, since it asked no upstream: the package is found as soon as its index is parsed ([Q-CUR-164](../remote-curation.md#q-cur-164--the-catalogue-keeps-a-page-that-found-nothing-only-when-it-asked-the-upstream)) |
| Sizes | `known`: every index row carries `Size` |
| Documentation ([R-CUR-028](../remote-curation.md#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored)) | none read: a Debian package has no README (R-AUTHZ-034). The lookup answers the short description of the newest version's rows, which the parse keeps; the long description is kept for the search only (Q-CUR-269), and the homepage and the relations of the index's paragraph are not kept by the parse (Q-CUR-62), so the tab says that they are shown once a version is stored ([Q-CUR-262](../remote-curation.md#q-cur-262--debian-shows-the-short-description-the-parse-keeps-and-no-more), H-2200) |
| Version canon | the version as the index row has it (`[epoch:]upstream[-revision]`) |
| One version's download | the `.deb` of that version for each architecture the person chooses, by default those of `deb.mirror.architectures`, else every architecture the indexes list for it |

- **The parse** of R-DEB-023 also keeps the `Provides`, the short description (cut at 1,000 characters) and the `Description-md5` of each
  row (`deb_remote_entries.provides`, `description`, `description_md5`), and, for every `i18n/Translation-en` the remote holds, parsed as an
  index of its own, its long descriptions in `deb_remote_descriptions (repo_id, dir, index_path, md5, text)` (a text at most 8 KiB, the rows
  going with their index by the foreign key to `deb_remote_indexes`), so the search reads rows and no file: a row's long description is
  the description of its `(repo_id, dir, description_md5)` (Q-CUR-16; the migration is
  [00114_remote_curation.sql](../../../internal/meta/postgres/migrations/00114_remote_curation.sql)). A record that carries its long
  description in its own `Description` (most third-party archives) keeps it there too, under the `Description-md5` apt computes over
  the field; at most 64 MiB of long descriptions per index are kept. A translation is parsed where a client fetched it (its plain path
  or a by-hash file of `<component>/i18n/`), where a name question's scope enqueues its components, and by **Read the index**
  ([Q-CUR-269](../remote-curation.md#q-cur-269--debians-long-descriptions-come-from-translation-en-and-from-a-packages-records-own-lines-under-apts-description-md5),
  which records the sizes and the search's times measured on trixie's `main`).
- **The rules** see a binary package's name (`Package`) and its version; a source package's name is no subject of a rule.
  No rule reaches a source package's files.
- **A package file is decided by its package, whatever it is called.** The package comes from where the version comes from (next point):
  the stored file's version row, else the newest parsed index row of the path, for a stored file only where its SHA-256 is the file's. A file whose name says another package than that is
  delivered only when the rules deliver both. One that nothing names yet, by its name, a row or a version row:

  | Mode | What happens |
  |---|---|
  | `onlyAllowed` | 403, and the upstream is not asked |
  | `allExceptBlocked` with a rule | It is fetched and no byte leaves; stored, it is decided by its own control data. One Quader cannot read, or that is not stored, answers 404 with `Cache-Control: no-store` |
  | no rule | It is delivered |

  A `HEAD` of such a file stores nothing, and neither does a remote with `cache.storeArtifacts: false`: both answer that 404 without a request
  upstream ([Q-DEB-17210](#q-deb-17210--a-package-file-of-another-name-is-decided-by-the-package-its-index-or-its-control-data-names)).
- **A file nothing holds to its row waits for its control data.** Where `integrity.checksumPolicy` is `ignore` or `pass-through` and the row
  passes the rules, no byte leaves before the stored file is decided, as for one nothing names; a file the remote does not store, and a
  `HEAD`, are decided by the row.
- **A pool file is decided by its version with the epoch.** Its name has none (`hello_2.0_amd64.deb` is the file of `1:2.0`).
  A stored file is held to the version its own control data declares, the one dpkg installs: the fill reads it from the spooled file
  (the remote adapter's `FillInspector`, which streams, `FillStreamer`) and the commit writes it as the file's version row, so it is
  known from the moment the file is stored, whether or not an index of it was parsed. A file not stored is held to the version the
  newest parsed index lists for its path. Both are read in the statements a download and a fetch make anyway (the item lookup's facts
  `deb_remote`, the gate's `EntryDigest`). Before the fetch the package's decision alone is asked; the version's after the gate read
  it, before the upstream is asked. A file not stored that no parsed index lists, whose package the rules decide by version (a version
  rule, a range), answers 404 with `Cache-Control: no-store` until the index that lists it is read; one whose package they decide
  whole is decided so. A stored file whose control data Quader could not read and that no index lists is decided the same way, until an
  index that lists it is read. A discard, a decline and the retention take a version's files by the same spelling.
- **The index and the file agree.** An honest archive's index copies `Package` and `Version` from the file's control data. A file whose
  control data names another package or version than the parsed index row that lists its digest is not the file the signed index
  describes: the fill answers 502 `upstream_package_mismatch` and stores nothing (a leader whose transfer streamed is cut before its
  last bytes). A file whose control data Quader's reader refuses is stored as it came, under the version of the index row that lists its
  digest, else under none ([H-5283](../../security/deb-remote.md#h-5283--a-cached-package-that-nothing-names-has-no-version)).
- **Documents** (Q-CUR-9): a Debian remote passes its upstream's `InRelease`, `Release` and indexes through byte for byte (R-DEB-019), so
  a client that uses it directly lists every package and is refused the files the rules refuse, with the status line `403 Forbidden`
  only (apt shows no body). The filtered view is a virtual repository over the remote: its merge (R-DEB-025) leaves out the rows that its
  member's rules refuse, and a change of a remote's rules enqueues the `deb-index` job of each virtual repository that lists it. Any rule
  that refuses a version (the mode `onlyAllowed`, a block, a range of versions of a package's allow, [remote-curation.md](../remote-curation.md) R-CUR-026) leaves APT
  the highest version listed, which the remote then refuses; the guide of a Debian remote names the virtual repository over it as the one
  to use when it has delivery rules ([Q-CUR-227](../remote-curation.md#q-cur-227--debian-the-remotes-guide-names-the-virtual-repository-whenever-rules-can-refuse-a-version)).

Acceptance criteria:

- Integration (area `deb`, `TestR_DEB_036_…`, about 3 s, the counting stub archive): the search `ssl lib` finds the stub's package whose
  name holds `ssl` and whose description holds `lib`; `Names only` finds only names; a suite read by **Read the index** is searchable after
  its row ends `done`. As built: `TestR_DEB_036_TheCatalogueSearchesTheIndexesTheRemoteParsed` (the stub's `stable` suite) and
  `TestR_DEB_036_ReadTheIndexMakesTheLongDescriptionsSearchable` (its `testing` suite; area `debremote`, about 3 s each): a word only a long
  description holds, inline in the `Packages` record (quader-hello) or only in `main/i18n/Translation-en` (quader-tools), is found after
  the read and not before, nor with **Names only**; a level below an architecture answers `422`.
- Unit (`TestR_DEB_036_ATranslationsLongDescriptionsAreKeptByTheirDescriptionMD5`, `…AnInlineLongDescriptionIsKeyedAsAptKeysIt`,
  `…TheLongDescriptionsAreBounded`, `…TheEnglishTranslationsAreParsedBesideThePackagesIndexes`,
  `…ReadTheIndexTakesASuiteAComponentOrAnArchitecture`): hello's paragraph of trixie's `Translation-en` and the same description inline
  are kept under Debian's own `Description-md5`, each description once and within its bounds; a level's subject reads back to its path.
- Integration (the same case): the remote's `InRelease` is the stub's byte for byte; a refused `.deb` answers `403`; the virtual
  repository's `Packages` lacks its row after the merge.
- Unit (`TestR_DEB_036_AStoredPackageFileHasTheVersionItsOwnControlDataDeclares`): a fetched package file is listed under the version its
  control data declares, with the epoch, whether or not a parsed index lists it; one whose index row lists its digest under another
  version answers 502 `upstream_package_mismatch` and gets no row. Integration (area `debvirtual`): the stored file has its version row
  as soon as its first download answered, before the remote parsed its index, and a version block refuses it with `403`.
- Unit (`TestR_DEB_036_ASpellingThatDiffersByCaseAloneIsHeldToTheSameRules`): `hello_1.0_amd64.DEB` and its like answer 403 under a block
  of `hello` and in `onlyAllowed` without it, and 404 under a block of a version while no index lists them; a source package's file is served.
- Unit (`TestR_DEB_036_AFileOfAnotherNameIsDecidedByThePackageItsIndexLists`): `hello-1.0-amd64.deb`, which the index lists as `hello`,
  under a block, a version's block and in `onlyAllowed`. Integration (area `debremote`, a
  subtest of `TestR_DEB_036_TheCatalogueSearchesTheIndexesTheRemoteParsed`): the same without a request to the upstream; a file no index lists is decided
  by its control data, on `/files/` too; a file whose rows went is decided once they are parsed again.
- End-to-end (the leg `deb`, about 10 s): `apt-get install` through the virtual repository of a refused package answers apt's "Unable to
  locate package", an allowed one installs.

## Used by

"Used by" of a version's page ([api-and-ui.md](../api-and-ui.md) R-API-086, Q-API-490, [ADR-333](../../decisions.md#adr-333--the-format-contract-gains-how-a-formats-client-reads-a-dependencys-range)) holds each relation's constraint against the version by dpkg's order
(`RangeHolds` of [dependencies.go](../../../internal/formats/deb/dependencies.go)): `<<`, `<=`, `=`, `>=`, `>>` (the obsolete `<` and
`>` as `<=` and `>=`), a relation without a constraint every version. A relation on a name the version provides is held against the
version its `Provides` names for it, which the table keeps alone (`mail-transport-agent (= 2.1)` is kept as `2.1`); a name provided without
a version holds only a relation without a constraint, and a name only another version provides holds nothing (Debian Policy 7.5).

## Cleanup rules

A cleanup rule ([storage.md](../storage.md) R-STOR-038, [ADR-331](../../decisions.md#adr-331--the-format-contract-gains-the-version-line-and-the-protections-of-the-cleanup-rules)) offers no condition over a Debian version's major and minor: the upstream part is free text (`2024a`, a date
`20230311`), and the owner chose on 2026-12-05 (O3 of W-82, answer "a") that Debian keeps the conditions of age, downloads, the newest N
and the patterns only; a rule that names one of the two is refused with `formats.NoVersionLine`. In a local repository the newest version
of a package that each suite lists per component and architecture is protected (R-DEB-009, `CleanupProtected` of
[cleanup.go](../../../internal/formats/deb/cleanup.go)). A rule removes the package files of every architecture of a version at once;
the hook deletes the version once (a later file of the same version finds it gone) and records each file's deletion.

## Deferred

| Catalog ID or topic | Priority | Note |
|---|---|---|
| PKG-DEB-004 (deploy dialog) | P2 | The UI's deploy dialog gains a Debian option with distribution and component fields. |
| PKG-DEB-007 (local sources) | P2 | Uploads of source packages (`.dsc` with its files) and a generated `Sources`, with `deb-src` for local repositories. |
| PKG-DEB-010 (search) | P2 | Searching control fields, with the search work of FULL.md M8. |
| PKG-DEB-012 | P2 | Debug-symbol packages (`.ddeb`) and their indexes. |
| PKG-DEB-024, PKG-DEB-025 | P2 | Point-in-time snapshots of a suite's indexes. |
| `.udeb` and `debian-installer` indexes | P2 | Installer components in local repositories and mirrors. |
| `dput` uploads | P2 | Uploads of a signed `.changes` with its files, which needs a keyring of uploaders. |
| Translations and `Contents` for local and virtual repositories | P2 | Long descriptions are in `Packages` today; a virtual repository does not merge its remote members' translations. |
| Mirrors of flat repositories | P2 | Flat upstreams are served by pull-through (Q-DEB-23). |
| `Valid-Until` on Quader's own releases | P2 | With a periodic re-signing ([H-624](#h-624--quaders-own-release-files-carry-no-valid-until)). |
| Signing keys in an external key service | P2 | A key management service or an HSM that signs without handing out the key (Q-DEB-9). |
| Copy and move of Debian packages | P1 | With R-STOR-019: the coordinates travel with the file. |
| Debian on endpoints with exposure rules | P2 | Q-DEB-26. Through the Bastion: *superseded on 2026-11-22*, [bastion.md](../bastion.md#r-bas-055--debian-through-a-bastion) R-BAS-055 (MVP; built). |

## Security notes

- **Clients trust a key, not a host.** Every index Quader generates is signed with the repository's own key, and the setup installs
  that key under `Signed-By` for that one source. A key belongs to one repository, so trusting `web/apt` trusts nothing else on the
  same installation (Q-DEB-9).
- **The private keys never leave Quader.** They are sealed with the stored-secret key ring, opened only by the index build for one
  signing call, and returned by no API; a holder of the ring and of a database copy can sign for every repository
  ([H-620](#h-620--a-holder-of-the-stored-secret-key-ring-and-a-database-copy-can-sign-for-every-debian-repository)). An imported
  key stays known to whoever imported it ([H-627](#h-627--an-imported-signing-key-stays-known-to-whoever-imported-it)).
- **Rotation fails closed.** After a promotion, a client that kept only the old key refuses the repository instead of accepting
  anything; the overlap in which both keys sign is the window for replacing keyring files (R-DEB-017).
- **A restore cannot revive a retired key, and no journal entry can destroy one.** The replay withholds keys whose
  retirement or promotion it finds and never erases a private key; an administrator confirms or reinstates (R-DEB-032).
- **Times trail the database clock.** Release dates and signature times lie a minute behind the database's clock and keys an
  hour behind it, so clients whose clocks trail a little still verify, and `sqv` never sees a signature from its future
  (R-DEB-010, R-DEB-015, R-DEB-016).
- **Re-signing only what was verified, and only while it is fresh.** A virtual repository signs upstream content with Quader's
  key, so it merges a remote member's release only while a key of the member's current set verified it, its `Valid-Until` has not
  passed and its `Date` did not go back, and carries the earliest member `Valid-Until` into its own `Release`; a remote without
  keys can be neither a member nor a mirror (R-DEB-020, R-DEB-025).
- **Upstream releases pass unchanged and never go back.** A remote serves the upstream's signed bytes, so clients can verify the
  upstream themselves; an older verified release never replaces a newer verified one, and a release dated more than ten minutes
  ahead is refused (R-DEB-019).
- **Trust narrowings survive a restore.** Removed upstream keys, changed coordinates, deleted packages and retired keys are
  journaled and re-applied, and an index that still names what the replay took away is not served (R-DEB-032).
- **A data archive is read as a stream, never extracted.** The reading of R-DEB-039 runs in a job after the file is stored, inflates
  within bounds that refuse a bomb of kilobytes, writes no entry anywhere, follows no link and keeps text only; the changelog and the
  copyright are wiki content shown as text (Q-DEB-141, Q-DEB-143, [deb-contents.md](../../security/deb-contents.md)).
- **A maintainer script is text, never run.** What a package runs as root is named and shown as plain text in the order of its bytes, with
  the characters that change the reading direction left out and counted (R-DEB-3980, [deb-contents.md](../../security/deb-contents.md)).
- **Indexes are written from parsed fields.** An uploaded control file or an upstream paragraph cannot add paragraphs or computed
  fields to an index, and upstream paths cannot leave the repository (R-DEB-007, R-DEB-034).
- **Dependency confusion.** APT takes the highest version from every source; claims keep a remote's paragraphs of an internal name
  out of a virtual repository's index (R-DEB-025).
- **Index reads need unrestricted read.** An index lists every package of a suite; a principal narrowed to some package names reads
  its package files but not the indexes (Q-DEB-20).
- **Credentials stay out of source lines.** The setup writes tokens to an `auth.conf.d` file only root can read (R-DEB-029).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the
owner objects.

### Q-DEB-1 · One format `deb` at `/api/deb/`, on the page `formats/debian.md` with the prefix `R-DEB`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Format ID `deb`, display name "Debian (APT)" (chosen) | `/api/deb/<projectKey>/<repoKey>`; one format for Debian, Ubuntu and every archive in the Debian repository format | The word every APT source line starts with; short URLs; one format, because the archive format is one | The catalog page is called `debian.md`, so the page and the ID differ |
| (b) `debian` | The catalog's name | Matches the page | Ubuntu users read a Debian name in every URL; longer |
| (c) `apt` | The client's name | Familiar | The archive is read by more than APT (`debootstrap`, `aptly`, mirror tools); an ID after one client misleads |

**Choice:** (a).

**Rationale:** the archive format is the protocol, and `deb` names it as source lines do. The development agent would revisit the
ID only if a second Debian-family format (`.udeb` installers as a format of their own) needed a distinct one.

**Applied in the spec:** R-DEB-001; [README.md](../README.md) pages table.

### Q-DEB-2 · What this phase builds and what stays in FULL.md

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Local, remote (both modes) and virtual repositories for binary packages, signed indexes with rotation, by-hash snapshots, verified upstreams, the mirror, source packages through remotes (chosen) | FULL.md keeps local source packages, snapshots, debug symbols, installer packages, `dput`, the deploy dialog option, control-field search, translations for local and virtual repositories, mirrors of flat archives, `Valid-Until`, keys in a key service, Debian vulnerability matching | What `apt-get update` and `apt-get install` need through every class, with verification on the client, is built completely | Snapshots and local source packages wait |
| (b) The owner's minimum without signing | Unsigned indexes, clients with `trusted=yes` | Smallest | The owner asked for signature verification on the client |
| (c) The whole catalog | Snapshots, sources, debug symbols too | Done at once | Each brings machinery of its own (a snapshot store, a three-file upload, a debug component) that no owner workload asks for yet |

**Choice:** (a). Not offered at all: an instance-wide default key, a companion CLI, the flat layout for local and virtual
repositories, bzip2 and LZMA indexes, browsing an upstream before anything is cached.

**Rationale:** the client path is built end to end in every class, signed and verified; what needs machinery of its own waits for
a workload. The development agent would revisit an item when an owner workload needs it.

**Applied in the spec:** [Catalog coverage](#catalog-coverage), [Deferred](#deferred).

### Q-DEB-3 · Packages are uploaded with `PUT upload/<file>` and query parameters

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `PUT <repo URL>/upload/<file>?distribution=…&component=…` (chosen) | One request, Quader names the stored file | One `curl --upload-file` in a CI job, no client tool; the parameters GitLab's Debian package API takes too; the path never conflicts with the canonical one | No standard Debian upload tool speaks it |
| (b) Matrix parameters on a free path (`PUT …/pool/x.deb;…`) | Coordinates in the path | Familiar from generic stores | Brittle (a stray space breaks the coordinates); a client-chosen path conflicts with Q-DEB-5 |
| (c) `dput` with a signed `.changes` | Debian's upload tool | The Debian way | Needs a keyring of uploaders and the processing of `.changes` files; a feature of its own (Deferred) |
| (d) Multipart `POST` | `curl -F` | Familiar | Nothing over (a) |

**Choice:** (a).

**Rationale:** a single authenticated request is what a CI job can run anywhere, and the canonical path stays Quader's. The
development agent would revisit it when an owner workload uploads with `dput`.

**Applied in the spec:** R-DEB-006, R-DEB-028, R-DEB-029.

### Q-DEB-4 · A package file is immutable per package, version and architecture; an invalid package is refused

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Immutable; identical bytes again are idempotent and add coordinates; delete before replacing; invalid control data answers 422 (chosen) | One package, version and architecture is one set of bytes | APT caches and verifies by version: other bytes under a known version break every client that read the earlier index; "same version, other bytes" is a supply-chain pattern; nothing invisible is stored | A rebuilt package needs a new version or a deletion first |
| (b) Replace with `overwrite` | As raw files | Convenient for snapshots | Clients that saw the earlier index fail with hash mismatches; an overwrite hides a substitution |
| (c) Store invalid packages unindexed with a status | A stored file nobody can install | The upload does not fail | The failure is silent for the uploader and invisible to clients |

**Choice:** (a).

**Rationale:** APT's model is immutable versions, and a refusal is visible where it happens. The development agent would revisit
replacement if snapshot repositories for nightly builds become a workload, then as a setting of their own.

**Applied in the spec:** R-DEB-006, R-DEB-007, R-DEB-004.

### Q-DEB-5 · Quader derives the pool path from the control data

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `pool/<prefix>/<source>/<package>_<version>_<architecture>.deb` (chosen) | The path is a function of the package | One path per package, version and architecture; Debian's pool layout; the path tells the package | A client cannot choose the path |
| (b) Any path the client names | The catalog's free paths | Flexible | The same package under two paths is two files; a path no longer tells what it holds |
| (c) With the component (`pool/main/…`) | Debian's exact layout | Familiar | A file in two components has two candidate paths |

**Choice:** (a).

**Rationale:** a derived path makes the immutability of Q-DEB-4 a path rule and the layout predictable. The development agent
would revisit it if a migration from another archive needs its paths kept.

**Applied in the spec:** R-DEB-008, R-DEB-003.

### Q-DEB-6 · Indexes are built by a coalescing job into generated items that one transaction publishes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A `coalesce` job per repository renders, compresses and signs, writes blobs, and one transaction publishes plain and by-hash generated items; a `Date` that never goes back (chosen) | R-ARCH-012 item 2 | Signed once; every replica serves the same bytes; a generation is all or nothing; by-hash history exists because files are kept | Visibility after an upload is bounded, not immediate |
| (b) Rendered per request from rows and cached per replica (R-ARCH-012 item 1) | Like npm documents | Read-your-writes | Each replica compresses and signs itself: byte identity across replicas depends on library versions, which a rolling upgrade breaks; an older generation for by-hash cannot be rendered from current rows |
| (c) Rendered in the upload's transaction | Synchronous | Immediate | Uploads of a suite serialize behind compression and signing; R-ARCH-012 item 3 forbids a publish that waits for an index |

**Choice:** (a), with the delay bound of R-DEB-010.

**Rationale:** APT's indexes are signed snapshots, which is the case R-ARCH-012 item 2 names. The development agent would revisit
the job's granularity (per suite instead of per repository) if one busy suite delays the others beyond the bound.

**Applied in the spec:** R-DEB-010, R-DEB-012, R-DEB-026; [Changes to other pages](#changes-to-other-pages) (R-ARCH-012,
Q-ARCH-380, ADR-170).

### Q-DEB-7 · The index set: `Packages.gz` always, `Packages.xz` on request, SHA-256 by-hash, no further index types

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) gzip always, xz by setting; `MD5Sum` and `SHA256` in `Release`; SHA-256 by-hash; no uncompressed file, no bzip2, LZMA or zstd; no `Sources`, `Contents` or translations for local and virtual repositories (chosen) | What APT needs | Every APT reads gzip; xz for large virtual indexes; `MD5Sum` costs nothing (blobs carry MD5) and helps other tools; full descriptions in `Packages` make translations unnecessary | A virtual repository shows remote packages with their short descriptions only |
| (b) The catalog's variants (gzip plus bzip2, LZMA, xz) | More variants | Matches the catalog | Two encoders no supported APT needs, one with no writer in the standard library |
| (c) Uncompressed files too | All forms | Readable with `curl` | Doubles the bytes of every large merged index for no client |

**Choice:** (a).

**Rationale:** each listed file is one APT reads. The development agent would revisit translations for virtual repositories if
users miss long descriptions of remote packages.

**Applied in the spec:** R-DEB-011, R-DEB-012, R-DEB-025.

### Q-DEB-8 · By-hash files are kept for a time window and at least three generations

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `deb.by_hash_keep` (1 h) after supersession, and always the last three generations (chosen) | Time and count | A slow client on a busy repository and a client of a quiet one both find their files | A busy repository keeps an hour of index files |
| (b) A fixed count of three generations | As the catalog's history | Bounded | A busy repository cycles three generations in seconds, so a client downloading a large index loses it mid-update |
| (c) Keep every generation | Never remove | Simple | Storage grows with every build |

**Choice:** (a). Removals happen only in the commit of a `deb-index` job of the repository, which also upserts every by-hash
item of the generation it publishes, so a removal and a publication never race (Q-DEB-33).

**Rationale:** the window a client needs is time, not builds. The development agent would revisit the default if the storage of
superseded virtual indexes grows beyond what operators accept.

**Applied in the spec:** R-DEB-012, R-DEB-021.

### Q-DEB-9 · Signing keys: one per repository, generated by Quader, the private key sealed with the stored-secret key ring

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A key per local and virtual repository, generated at creation, sealed in PostgreSQL with the key ring of R-ARCH-021, opened only by the index build; import possible (chosen) | Quader holds and rotates the keys | No new Secret and no operator step; every worker can sign; a backup keeps the identity; rotation is an API call; trusting one repository trusts no other; the same custody as sealed upstream credentials | A holder of the ring and a database copy can sign for every repository (H-620); sealed keys are in backups |
| (b) One instance key in a Kubernetes Secret, mounted like the key ring | The operator generates it with gpg | The key is outside the database | A client that trusts it for one repository trusts every repository of every project; rotation needs roll-outs; the UI cannot create a key |
| (c) A key per repository in Kubernetes Secrets | One Secret per repository | Outside the database | A Secret and chart values per repository; self-service repositories cannot get a key without the operator |
| (d) An external key service or HSM that signs | The key never leaves it | Strongest custody | A new outbound dependency and a service the owner's stack does not have; later (Deferred) |
| (e) No signing | Clients use `trusted=yes` | Nothing to build | The owner asked for verification on the client |

**Choice:** (a). There is no instance-wide default key (PKG-DEB-019) and no key store shared by name.

**Rationale:** per-repository keys bind trust to one source, which is what `Signed-By` is for; the key ring already carries the
trust of sealed credentials, so the custody adds no new root of trust. The development agent would revisit (d) when an
installation must hold its keys in an HSM.

**Applied in the spec:** R-DEB-015, R-DEB-016, R-DEB-032; [Security notes](#security-notes); ADR-171.

### Q-DEB-10 · EdDSALegacy (algorithm 22) over Ed25519 in version 4 keys, SHA-512 signatures; imports also RSA of at least 3072 bits

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Revised
after the review of 2026-11-08, which found the first wording ("version 4 Ed25519") ambiguous and its likely reading unreadable.

Its entry in the decision log: [ADR-171](../../decisions.md#adr-171--every-debian-local-and-virtual-repository-has-its-own-eddsalegacy-signing-key-generated-by-quader-and-sealed-with-the-stored-secret-key-ring-rotation-by-a-co-signing-next-key-the-journal-withholds-keys-and-never-erases-them).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Public-key algorithm 22 (EdDSALegacy) over Ed25519, version 4 keys and signatures, SHA-512 (chosen) | The Ed25519 form GnuPG has read since 2.1 | The module's keys and signatures verified on `sqv` 1.3.0 and on `gpgv` 2.2.27, 2.2.40, 2.4.4 and 2.4.7, single and co-signed; small and fast | The module writes algorithm 27 by default, so the generator must ask for 22 explicitly; signatures carry a random salt notation of the module and are not deterministic |
| (b) Algorithm 27 (Ed25519 of RFC 9580) | The current standard's Ed25519 | Newest | GnuPG 2.2.27, 2.2.40 and 2.4.7 refuse it ("unsupported public-key algorithm (27)", verified): Debian 12 and Ubuntu 22.04 and 24.04 could not verify |
| (c) RSA 4096 generated | The classic | Read everywhere | Larger and slower for no client gain |
| (d) Version 6 keys | The newest key format | Current standard | Not read by GnuPG 2.2 |

**Choice:** (a). Imported keys may be algorithm 22 or RSA of at least 3072 bits; algorithm 27 and version 6 keys answer 422
`deb_key_unsupported`; a unit test asserts the algorithm octet of every generated key.

**Rationale:** the client images' verifiers read algorithm 22 and not 27. The development agent would revisit (b) when the oldest
supported client's GnuPG reads algorithm 27.

**Applied in the spec:** R-DEB-015, R-DEB-016,
[Client and library behaviour](#client-and-library-behaviour-this-page-relies-on).

### Q-DEB-11 · Rotation with a next key that co-signs, a promotion and a journaled retirement

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A next key signs alongside the primary and is served in `signing-key.asc`; a promotion retires the old key, erases it and journals the promotion (chosen) | An overlap in which both keys verify | Clients switch at their own pace inside the overlap; APT accepts a release with one trusted signature among several and refuses one with only unknown signers (verified on APT 3.0 with `sqv` and APT 2.4 with `gpgv`); a restore withholds the old key again (R-DEB-032) | Clients must replace a file; Quader cannot see which did |
| (b) Switch at once | Replace the key | Simple | Every client breaks at the same moment |
| (c) A standby second key that does not sign | The catalog's primary and secondary | Familiar | Clients have nothing to verify with the new key before the switch |
| (d) A keyring package that Quader publishes into each repository | Clients update the key through APT | Automatic distribution | A package Quader would build, version and sign into every repository; a feature of its own |

**Choice:** (a).

**Rationale:** APT's verification accepts any one trusted signature (verified on both APT generations), so co-signing is the
overlap it supports; the new key's creation time an hour back (Q-DEB-30) lets a client that holds only the new key verify from
the first co-signed build on `sqv` too. The development agent would revisit (d) if fleets cannot replace keyring files by their
configuration management.

**Applied in the spec:** R-DEB-017, R-DEB-016, R-DEB-032.

### Q-DEB-12 · Clients fetch the public key from the repository's address; the setup installs it under `Signed-By`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `<repo URL>/signing-key.asc` with the repository's read permission; the deb822 snippet with a `Signed-By` path (chosen) | One key file per source | The key comes with the credentials the client already has; the address names the repository; rotation replaces one file | A package-scoped reader cannot fetch it (Q-DEB-20) |
| (b) A global, anonymous key endpoint by fingerprint | `/keys/<fingerprint>` | No credentials | Reveals repositories to anyone; not tied to the address a client configures |
| (c) The key inline in the `Signed-By` field | One file | No separate key file | Every sources file must be edited at a rotation; APT before 2.3 does not read it |

**Choice:** (a).

**Rationale:** the source and its key share the address and the permission. The development agent would revisit (c) as an
optional snippet if users ask for single-file setups.

**Applied in the spec:** R-DEB-018, R-DEB-029.

### Q-DEB-13 · A remote passes the upstream's release documents through byte for byte and refuses a rollback

Status: **Decided by the owner on 2026-12-03**, when Q-REPO-494 (what the cache holds stays listed) asked again whether a remote
re-signs: "Debian-Remote: Option A, hier werden wir aufgrund des Formates zu einer Sonderregel gezwungen. Mit A blieben wir als Remote
ohne Schlüsseltausch ein vollwertiger Mirror. Der Client muss uns nicht vertrauen und kann und dennoch nutzen. Als Virtual-Repo
entscheidet der Client uns zu trauen indem er unseren Schlüssel integriert, hier übernehmen wir und bieten auch verworfene Versionen an.
Dieses Verhalten und die Optionen sollte gut in der Docu beschreiben sein. Auch ein Hint zu diesem Verhalten bei der Wahl Klasse könnte
Sinnvoll sein." First decided by the development agent (the table below); the development agent had recommended (b) of the second
table.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Byte for byte; between verified releases an older `Date` keeps the stored release; a `Date` more than 10 minutes ahead is refused; `Release` and `Release.gpg` as a pair (chosen) | The upstream's signatures reach the client | Clients verify the upstream with the keyrings they have; Quader adds the rollback protection a client has only for itself (APT keeps its own newer list against an older `Date`, verified) | A remote serves whatever the upstream signed, also without Quader's verification |
| (b) Re-sign a remote's indexes | Quader signs everything | One trust anchor | Clients trust Quader for the Debian archive; every remote needs a key and builds; the upstream's signature never reaches the client |
| (c) Pass through without checks | No parsing | Simple | A broken mirror's older release replaces a newer one for every client |

The question of 2026-12-03, a version the upstream dropped while the remote holds its file:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The remote passes the upstream's index through; a virtual repository lists the dropped versions (chosen) | The remote serves the file by its pool path and does not list it; a virtual repository over the remote, signed with its own key, lists it while the remote holds it (R-DEB-025) | The remote stays a full mirror the client uses with the archive's keys, without trusting Quader | The listing needs a virtual repository and its key |
| (b) The remote re-signs its index with the held versions | Option (b) above, for every remote | One repository lists everything | Every client of a remote trusts Quader instead of the archive |
| (c) Both: the upstream's suites and a re-signed suite beside them | Two suites per remote | Each client chooses | Two indexes to keep consistent, and a suite name Quader invents |

**Choice:** (a) in both tables. **Rationale:** APT checks the signature of every index, so who signs decides whom the client trusts.
A remote leaves that trust with the archive; a client that adds a virtual repository's key chooses to trust Quader, and Quader then
takes over the listing. The manual's [Remote or virtual](../../manual/formats/apt-packages.md#remote-or-virtual-who-signs-what-is-listed)
and the warnings at the classes Remote and Virtual (R-DEB-029) say so. The development agent would revisit (b) of the first table for a remote
only together with a feature that changes upstream content (none exists).

**Applied in the spec:** R-DEB-019, R-DEB-021, R-DEB-025, R-DEB-029.

### Q-DEB-14 · Upstream signatures are verified against configured keys; required for a mirror and for a virtual member

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Option (d)
was taken up on 2026-11-20 for the Debian and Ubuntu presets only, once they became repositories the product maintains in the project
`upstream` (the owner's decision, [repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-379); the rule that keys are required
for a mirror and a virtual member stands.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `deb.upstreamKeys` optional for a pull-through remote, required for a mirror and for a member of a virtual repository (chosen) | Verification where Quader hands content on | A virtual repository signs only what Quader verified; a mirror stores only verified content; a quick proxy of a third-party archive still works, with clients verifying | Operators supply the keys |
| (b) Always required | No unverified remote | Uniform | A pull-through remote of any archive needs its key first, although clients verify it anyway |
| (c) Never verified | Clients verify | Nothing to configure | A virtual repository would sign whatever an HTTP upstream or a party in between delivered |
| (d) Ship the Debian and Ubuntu archive keys as defaults | Built-in keys | No setup for the two archives | Quader would follow every key change of two archives; every Debian host already has them |

**Choice:** (a).

**Rationale:** trust is handed on only where Quader signs or keeps content for later; elsewhere the client's own verification
holds. The development agent would revisit (b) if unverified pull-through remotes cause incidents.

**Applied in the spec:** R-DEB-020, R-DEB-024, R-DEB-025; [H-623](#h-623--a-pull-through-remote-without-upstream-keys-stores-what-its-upstream-sends).

### Q-DEB-15 · A remote serves index files by the hash its stored release names

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) By-hash paths as content verified by their digest; plain index paths served only while they match the stored release (chosen) | The release is the snapshot | Every replica serves the files one release names; archives with by-hash have no window at all | A plain path costs a second statement |
| (b) Plain index files as metadata documents with their own periods | Independent documents | No format logic | A refreshed `Packages` under an older `InRelease` gives every client a hash mismatch until both expire |
| (c) Rewrite the release to by-hash only | Force by-hash | No window | Changes signed bytes (Q-DEB-13) |

**Choice:** (a).

**Rationale:** the release document is the snapshot APT reasons about. The development agent would revisit (b) for flat archives
if their index names prove too irregular to check against the release.

**Applied in the spec:** R-DEB-021.

### Q-DEB-16 · A remote parses the `Packages` indexes it stores into rows, in a job

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Rows per index (package, version, architecture, path, digest, size), by the job `deb-remote-parse` (chosen) | One parsed source | Digests for pool fills, the shadowing check, mirror plans and screens from one table; off every client's path | Rows for every index a remote stores |
| (b) Parse in the fill's transaction | Rows with the index | No gap | Tens of thousands of rows inside a client's request |
| (c) No rows; stream indexes when needed | Nothing stored | Less data | A mirror plan or a shadowing check per name would read whole indexes per name |

**Choice:** (a).

**Rationale:** the archive's only per-package data is inside its indexes; parsing once serves four consumers. The development agent
would revisit (b) if the gap between an index fill and its rows matters to a workload with `checksumPolicy: require`.

**Applied in the spec:** R-DEB-022, R-DEB-023, [Mirror discovery](#mirror-discovery); Q-REPO-270.

### Q-DEB-17 · What a mirror of an APT archive covers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The named suites; components `main`, architectures `amd64` and `all`, translations `en`, no sources by default; their index files as clients request them; every package file they list within the patterns, versions and `maxBytes`; nothing else (chosen) | The operator names the slice | Bounded by default; serves `apt-get update` and `apt-get install` offline for that slice; versions counted per version | A client of another architecture or component falls back to pull-through |
| (b) The whole archive | Every suite, component, architecture and source | Complete | Terabytes for the Debian archive, and nothing says which part clients use |
| (c) Only what clients pulled | Pull-through | No setting | No offline guarantee |
| (d) The upstream's by-hash history too | Older index files | Complete history | Files nobody asks for after the next update |

**Choice:** (a). `includePrereleases` has no effect, because Debian versions carry no common pre-release marker; superseded index
files are housekept (R-DEB-021) while package files are never removed (R-REPO-051).

**Rationale:** the owner asked that a full mirror keep a chosen part of an upstream within R-REPO-051 and R-REPO-052; suites,
components and architectures are the dimensions an APT client chooses by. The development agent would revisit the defaults if the
owner's clients need `arm64` or `contrib` by default.

**Applied in the spec:** R-DEB-024, [Mirror discovery](#mirror-discovery), R-DEB-002.

### Q-DEB-18 · Virtual merge: the first member wins per package, version and architecture after claims; `Filename` names the member

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Members in resolution order; a paragraph kept unless an earlier member gave the same package, version and architecture or a claim or pattern refuses it; `Filename` rewritten to `members/<member tag>/…` (chosen; the tag is `formats.MemberTag`, [Q-EP-44290](../endpoints.md#q-ep-44290--an-answer-names-a-member-of-a-virtual-repository-by-a-tag-of-its-row-id)) | One paragraph per version, one member per paragraph | A client downloads from exactly the member whose digest it read, even when two members hold one path with other bytes; claims protect internal names | `Filename` differs from the member's own |
| (b) Keep the members' `Filename` and resolve pool paths by tiers | No rewrite | Paths as upstream | Two members with one path and other bytes (a local rebuild, two remotes) give a client bytes that do not match the paragraph it read |
| (c) Union without removing duplicates | Every paragraph | Nothing hidden | Duplicate versions with other digests; APT picks one at random |
| (d) The highest version wins across members | APT's own rule | Newest packages | Defeats claims: a public package with a higher version replaces an internal one |

**Choice:** (a).

**Rationale:** R-REPO-020 requires that the digest a client reads and the bytes it downloads come from one member; the member path
makes it a property of the URL.

**Applied in the spec:** R-DEB-025, R-DEB-027.

### Q-DEB-19 · One merged index per suite for every caller who can read every member

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The merged index does not depend on the caller; reading it needs unrestricted `read` on every member (chosen) | One signed snapshot | One build, one signature, one by-hash history; no caller sees content of a member it cannot read | A caller who may read only some members cannot use the virtual repository's index |
| (b) A merged index per set of readable members, as R-REPO-020 caches npm documents | Per member set | Partial views work | A signed snapshot with its by-hash history per member set; unbounded builds |
| (c) Every member for every reader of the virtual repository | Ignore member reads | Simplest | Shows package names and control data of members a caller may not read (R-AUTHZ-009 rule 4) |

**Choice:** (a). The cache-fill right on a remote member is still decided per download (R-DEB-027).

**Rationale:** a signed snapshot cannot vary by caller; R-AUTHZ-009 rule 6 already asks the same of anonymous callers. The
development agent would revisit (b) if owner groups need virtual repositories over members they may only partly read.

**Applied in the spec:** R-DEB-025, R-DEB-027; Q-REPO-271.

### Q-DEB-20 · Index paths are coordinates without a package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A path of the repository without a package: only grants without package patterns cover it (R-AUTHZ-005, Q-AUTHZ-160) (chosen) | Indexes need unrestricted read | A narrowed grant never reads names or control data of packages it may not read | A package-scoped reader cannot use the repository as an APT source |
| (b) A repository-level coordinate, as a search | Matches every grant | Narrowed readers can update | An index lists every package, so a narrowed grant reads all of them |
| (c) An index filtered per caller | Per-caller files | Exact | A signed snapshot per caller |

**Choice:** (a).

**Rationale:** the index is the whole suite; reading it is reading every package's metadata. Per-caller signed views were measured and
rejected on 2026-12-18 ([authorization.md](../authorization.md#q-authz-457--a-signed-index-of-a-whole-repository-stays-refused-to-a-caller-whose-read-depends-on-the-package)
Q-AUTHZ-457).

**Applied in the spec:** R-DEB-003, R-DEB-004, R-DEB-018.

### Q-DEB-21 · Virtual suites, components and architectures are settings; a periodic refresh; a member without a stored copy keeps the previous index

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Settings name what the virtual repository serves; `deb-index-refresh` rebuilds after `mergedMetadataTtlSeconds`; a failing member with a stored copy contributes it, one without fails the build (chosen) | Bounded and proactive | Builds run off the client path; a client never sees an index without a member's packages | A new suite needs a setting |
| (b) Suites discovered from client requests | Implicit | No setting | A request for any name creates suites and upstream fetches |
| (c) Refresh on a client's read | Lazy | Only used suites refresh | A read that writes and enqueues; the client waits for a merge of large indexes |

**Choice:** (a).

**Rationale:** a virtual repository's indexes are signed artefacts built in the background like a local repository's. The
development agent would revisit (b) if operators find the suite list a burden.

**Applied in the spec:** R-DEB-025, R-DEB-026.

### Q-DEB-22 · Deletions, removed coordinates and key changes are journaled, and the replay withholds

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Revised
after the review of 2026-11-08: the first version let the replay erase a retired key's private key. The events of the files and their
coordinates are superseded by [Q-DEB-302](#q-deb-302--debians-files-follow-the-platforms-journal-and-its-own-event-carries-only-where-a-file-is-listed); the keys' stand.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `deb.package.deleted`, `deb.coordinates.removed`, `deb.signing_key.promoted` and `deb.signing_key.retired` in the journal; the replay withholds a deleted file, removes the coordinates again, promotes a restored next key and withholds keys, and never erases a private key (chosen) | As npm, NuGet and OCI | A package deleted for cause, a package pulled from a suite and a key retired because it leaked do not come back with a restore; the common rotation (a key created before the snapshot, promoted after it) keeps working after a restore; a forged entry costs availability until an administrator acts, never a key | A restore after a rotation whose key the backup lacks leaves a repository without a primary until an administrator acts |
| (b) No journal entries | The restore is the truth | Simple | A restore serves a malicious package again and signs with a leaked key |
| (c) The replay deletes: removes files, erases private keys | Exact | No withheld state | Irreversible on a mistaken or forged entry; a holder of the runtime S3 credential could forge one entry per repository and destroy every Debian signing identity after the next restore; against R-HA-054 and the replay handler's contract |

**Choice:** (a). Q-DEB-31 decides the key states; Q-DEB-34 the narrowings.

**Rationale:** the replay only restricts, never deletes (R-HA-054). The development agent would revisit the key case if restores
after rotations become routine.

**Applied in the spec:** R-DEB-009, R-DEB-013, R-DEB-015, R-DEB-017, R-DEB-032, R-DEB-033.

### Q-DEB-23 · Flat repositories only through remotes, by pull-through

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A remote serves a flat directory (`deb <url> binary/`) as a release directory; local and virtual repositories have no flat layout; mirrors take `dists/` suites only (chosen) | Proxy what exists, generate the modern layout | Third-party flat archives can be proxied; generated repositories keep by-hash | A flat archive cannot be mirrored yet |
| (b) A flat layout for local repositories | The catalog's deprecated layout | Matches old setups | No by-hash, no virtual membership, no client needs it |
| (c) No flat support | `dists/` only | Smallest | Flat archives of build services and vendors could not be proxied |

**Choice:** (a).

**Rationale:** the flat form matters only for archives Quader does not control. The development agent would revisit mirrors of flat
archives when one is needed offline.

**Applied in the spec:** R-DEB-003, R-DEB-019, R-DEB-021.

### Q-DEB-24 · Libraries: an OpenPGP module, the module it requires, and an xz module; the `ar` reader in `untrusted`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Revised
after the review of 2026-11-08: the OpenPGP module brings a third module.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `github.com/ProtonMail/go-crypto` for OpenPGP (v1.5.2 at the review, which requires `github.com/cloudflare/circl` v1.6.3) and `github.com/ulikunitz/xz` (v0.5.17) for xz, each pinned once in `go.mod`; the `ar` reader written in `internal/formats/untrusted`; zstd from the pinned `klauspost/compress` (chosen) | Maintained pure-Go libraries behind a leaf package | Cleartext and detached signatures, armor, EdDSALegacy keys and verification of untrusted signatures from a maintained implementation; xz read (control archives, upstream indexes) and write (`Packages.xz`) from one module; the OpenPGP and xz modules are BSD-licensed and `circl` v1.6.3 BSD-3-Clause (verified) | Three new modules; `ulikunitz/xz` has one maintainer and a past denial-of-service advisory (CVE-2021-29482), so it is only ever read through the bounded readers of R-DEB-034; the xz writer's speed on large indexes is not measured (WP8's bound test) |
| (b) `golang.org/x/crypto/openpgp` | Already a dependency's sibling | No new module | Frozen and deprecated upstream; no EdDSA |
| (c) OpenPGP packets written by hand | No module | Signing is small | Verifying upstream signatures parses untrusted packets: a parser of its own to secure |
| (d) `gpg` or `sqv` as a subprocess | The verifiers clients use | Same code as clients | A binary in the image, a keyring on disk and a process per signature |

**Choice:** (a). The OpenPGP use sits behind the leaf package `internal/openpgp`, so no other package imports the module; the
generator asks the module for algorithm 22 explicitly (Q-DEB-10). Since 2026-12-23 the xz module's own reader opens no foreign stream: it
allocates the dictionary a block declares, so Quader parses the container and hands the module the LZMA2 chunks alone
([Q-ARCH-1560](../architecture.md#q-arch-1560--a-foreign-stream-decodes-with-a-dictionary-or-window-of-at-most-64-mib)).

**Rationale:** parsing untrusted OpenPGP is a job for a maintained library. The development agent would revisit the choice if a
module stops being maintained, and the xz writer if WP8's bound test misses with it.

**Applied in the spec:** R-DEB-007, R-DEB-016, R-DEB-020, R-DEB-034; Q-ARCH-382, Q-ARCH-383.

### Q-DEB-25 · No upload waits for an index; an index state read can wait

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The upload answers with `changeSeq`; `GET …/deb/index?waitFor=` waits up to `deb.index_wait_max` (chosen) | A separate read waits | R-ARCH-012 item 3 holds; CI jobs and tests wait without sleeping | Two requests |
| (b) `?wait=true` on the upload | The upload waits | One request | Forbidden by R-ARCH-012 item 3; ties every upload to the slowest build |
| (c) Nothing to wait with | Eventual only | Nothing to build | Scripts sleep and guess |

**Choice:** (a).

**Rationale:** the rule keeps uploads fast; the read gives scripts a deterministic point. The development agent would revisit the
polling inside the wait if it shows in the database load.

**Applied in the spec:** R-DEB-006, R-DEB-014.

### Q-DEB-26 · No exposure rules, no Bastion and no vulnerability matching for the format in this phase

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Its Bastion part was
superseded on 2026-11-22 and its vulnerability part on 2026-12-10 (below); what stands is the part about exposure rules.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format has no exposure adapter and is not served on an endpoint with exposure rules or through the Bastion; Debian packages are not matched against advisories yet (chosen; the Bastion's part superseded on 2026-11-22, the vulnerability part on 2026-12-10, below) | Later | An endpoint's narrowed view of a signed index is the problem of Q-DEB-19 per endpoint; Debian advisories are keyed by source package and release | These features wait |
| (b) Build them now | Complete | Uniform with npm | Each needs a design of its own |

**Choice:** (a).

**Rationale:** each needs its own mapping onto signed indexes or source packages. The development agent would revisit it when an
endpoint or an audit needs Debian content.

**Superseded in part on 2026-11-22.** The owner decided that a Bastion serves every format as the main installation does ("Er soll alles
liefern wie die Hauptinstanz"). A Bastion connects to the default endpoint and never narrows a signed index, so the problem of Q-DEB-19 per
endpoint does not arise there: the signed indexes pass unchanged, and by-hash keeps an `apt update` consistent
([bastion.md](../bastion.md#r-bas-055--debian-through-a-bastion) R-BAS-055, Q-BAS-174, Q-BAS-175; built). The statements
about exposure rules stand.

**Superseded in part on 2026-12-10.** Debian packages are matched against Debian's advisories: a package file by its source package
and source version in the release its suite stands for ([Q-DEB-149](#q-deb-149--a-suite-stands-for-the-release-its-codename-names-and-a-package-is-matched-by-its-source-in-that-release)). The statement about
exposure rules stands.

**Applied in the spec:** [Deferred](#deferred); [Changes to other pages](#changes-to-other-pages) (endpoints.md).

### Q-DEB-27 · The real clients: four images, verification on, a stub archive generated in code

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `debian:13`, `debian:12`, `ubuntu:24.04` and `ubuntu:22.04` pinned by digest; `--error-on=any`; never `trusted=yes`; the rotation row on Debian 13, Ubuntu 24.04 and Ubuntu 22.04; a stub archive generated in code (chosen) | Both verifiers and the oldest supported LTS | `sqv` (Debian 13) and `gpgv` 2.2 and 2.4 both verify Quader's signatures; the rotation runs on both verifier generations; a warning fails a row (`--error-on=any` exists on APT 2.4, verified by the review's probes); deterministic data | Four images per row |
| (b) One image | Faster | Smaller matrix | Misses the verifier difference |
| (c) Responses recorded from the Debian archive | Real data | Realistic | Third-party data in the repository; recorded signatures expire |

**Choice:** (a). One cluster shares one clock, so the time rules of Q-DEB-30 are proven by integration asserts, not by e2e.

**Rationale:** the client's verification is the requirement, and it differs between the releases. The development agent would
revisit the matrix when Ubuntu 22.04 leaves standard support.

**Applied in the spec:** R-DEB-035, R-DEB-016, R-DEB-017.

### Q-DEB-28 · Source packages only through remotes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A remote passes `Sources` and source files through, a mirror keeps them with `sources: true`; local and virtual repositories have none (chosen) | `apt-get source` through remotes | Works for upstream sources at no cost | Organisations cannot publish their own sources yet |
| (b) Local source uploads now | `.dsc` and its files | Complete | A three-file upload with cross-checks and a `Sources` renderer for no current workload |

**Choice:** (a).

**Rationale:** pull-through of sources costs nothing; publishing them is a feature of its own. The development agent would revisit
(b) when a workload publishes sources.

**Applied in the spec:** R-DEB-011, R-DEB-021, R-DEB-024, R-DEB-025.

### Q-DEB-29 · Default upstream, cache periods and configuration defaults

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `https://deb.debian.org/debian/`; metadata 600 s, not-found 300 s; `deb.index_delay` 2 s, `deb.virtual_index_interval` 60 s, `deb.by_hash_keep` 1 h, `deb.index_wait_max` 30 s (chosen) | Debian's content network over HTTPS | TLS by default; by-hash; releases change a few times a day, so ten minutes keeps clients current at a conditional request each | Ubuntu users change the URL |
| (b) The Ubuntu archive | `http://archive.ubuntu.com/ubuntu/` | Popular | Plain HTTP by default |
| (c) No default upstream | Empty form | Neutral | R-REPO-052's bound for well-known upstreams keys on it |

**Choice:** (a).

**Rationale:** the default is the archive most installations start from, over TLS. The development agent would revisit the periods
after the first owner installation reports upstream load.

**Applied in the spec:** R-DEB-001, R-DEB-010, R-DEB-012, R-DEB-014.

### Q-DEB-30 · Release dates and signature times trail the database clock by a minute, key creation times by an hour

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08, which showed that the first rule (Date = the database clock) breaks Debian 13 clients.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Date` and signature time = the build's PostgreSQL time minus 60 s, at least the previous `Date` + 1 s, the build waiting instead of running ahead by more than a second; key creation = the creating transaction's PostgreSQL time minus one hour; `deb.index_delay` at least 1 s; imports created in the future refused (chosen) | Times behind the clock | `sqv` refuses a signature 2 s from its future and APT a `Date` more than 10 s ahead (verified); a client clock up to 59 s behind the database still verifies; `sqv` refuses a signature older than its key (verified), so keys an hour back let a "new key only" client verify from the first co-signed build | Index dates read a minute old |
| (b) `Date` = the database clock, at least previous + 1 s (the first version) | Exact time | Simple | A database clock 2 s ahead of a client breaks that client after every build on `sqv`; more than one build per second pushes the `Date` past APT's 10 s; a key created at "now" makes its first signatures older than the key on a client behind the clock |
| (c) Use each replica's clock | No database read | Simple | Replicas disagree; a `Date` could go back across builds on different workers |

**Choice:** (a). Integration asserts hold every signature time at least 30 s before the database's time and after its key's
creation (R-DEB-010, R-DEB-016); one kind cluster shares one clock, so e2e cannot show these failures.

**Rationale:** both verifiers refuse the future and `sqv` refuses signatures older than their key; trailing the clock is the only
side that never fails a client whose clock is a little behind. The development agent would revisit the margins if clients with
clocks more than a minute behind become a support case.

**Applied in the spec:** R-DEB-010, R-DEB-015, R-DEB-016, R-DEB-017,
[Client and library behaviour](#client-and-library-behaviour-this-page-relies-on).

### Q-DEB-31 · A key the replay finds retired or replaced is withheld, never erased; promotions are journaled

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A state `withheld` (neither signs nor is served, sealed private key kept), set by the replay; an administrator confirms (erase) or reinstates; `deb.signing_key.promoted` journaled with both fingerprints so the replay promotes a restored next key; a fingerprint is unique in every state, so a retired or withheld key cannot be imported again (chosen) | Restrict, never delete | Within R-HA-054's contract; a forged entry is reversible; the common rotation survives a restore; no back door through import | A repository can be left without a primary after a restore until an administrator acts |
| (b) The replay erases the private key (the first version) | Retire for good | A leaked key is gone at once | Breaks the replay contract; a forged entry destroys a repository's signing identity for good |
| (c) The replay ignores key entries | Simple | Nothing to build | A restore revives a key retired because it leaked, and it signs again |

**Choice:** (a).

**Rationale:** a key is content the replay must not destroy, and a withheld key signs nothing, which is the restriction that
matters. The development agent would revisit an automatic confirmation if withheld keys pile up after restores.

**Applied in the spec:** R-DEB-015, R-DEB-017, R-DEB-032, R-DEB-033; Q-DEB-22.

### Q-DEB-32 · A virtual repository merges only verified, unexpired, not rolled-back member releases, and carries their earliest Valid-Until

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A member release counts only while a fingerprint of the member's current keys verified it, its `Valid-Until` has not passed and its `Date` is not older than the one the previous generation merged; a key removal clears `verified_by` of what the removed key verified; the virtual `Release` carries the earliest member `Valid-Until`; a mirror pass uses verified, unexpired releases only (chosen) | Hand on trust only while it holds | Quader never re-signs content nobody verified, content verified by a key the operator withdrew, a frozen suite, or an older release a remote accepted after losing its copy; freeze protection reaches the virtual repository's clients | A build fails (and the previous generation stays) while a member release is stale |
| (b) Merge whatever release the member holds (the first version) | Trust the cache | Simple | Launders unverified, withdrawn-key, expired and rolled-back upstream content into a fresh Quader signature |
| (c) Check verification only | Partial | Simpler | An expired upstream suite would be served as fresh by the virtual repository's signature |

**Choice:** (a).

**Rationale:** a virtual repository's signature is a statement Quader makes about upstream content; it may only make it while the
upstream's own statement holds. The development agent would revisit the `Valid-Until` carry-over if an upstream's short validity
makes virtual builds fail more often than the upstream itself.

**Applied in the spec:** R-DEB-011, R-DEB-020, R-DEB-024, R-DEB-025, R-DEB-026, [Mirror discovery](#mirror-discovery).

### Q-DEB-33 · Retention and housekeeping run only inside the repository's index job

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Removals only in the commit of a `deb-index` job under `index:<repository id>`; the periodic task only enqueues such jobs; the commit upserts every by-hash item of its generation (chosen) | One serialized writer per repository | A build cannot publish a generation whose by-hash file a concurrent cleanup just removed; belt and braces through the upsert | A repository without changes needs a job for its retention |
| (b) Retention in the periodic task (the first version) | A separate cleaner | Simple | Races builds: a reused by-hash item deleted by the task leaves a published generation with a 404 file |

**Choice:** (a).

**Rationale:** the publication and the removal of one file must not interleave. The development agent would revisit it if the
retention jobs add noticeable queue load.

**Applied in the spec:** R-DEB-010, R-DEB-012, R-DEB-021, R-DEB-026.

### Q-DEB-34 · Trust narrowings are journaled: removed upstream keys and removed coordinates

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08 (the class of narrowings F-72 and F-74 dealt with).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Journal both: `upstreamKeysRemoved` as a part of `repository.narrowed` (R-REPO-061) and `deb.coordinates.removed`; the replay removes them again, fail-closed: a remote left without keys is disabled, a file left without coordinates is withheld (chosen) | Narrowings survive a restore | A restore does not bring back an upstream key the operator removed because it leaked, nor put a pulled package back into `stable` | Two more journal entries; an exception to Q-REPO-246's rule that format members are not journaled |
| (b) Record both as gaps | Known limits | Nothing to build | A leaked upstream key or a pulled package returns with every restore |
| (c) Journal every Debian setting change | Complete | Uniform | Widening changes are not narrowings; the journal only narrows (R-HA-054) |

**Choice:** (a).

**Rationale:** both changes withdraw trust that a restore must not re-grant. The development agent would revisit other format
members if one of them turns out to carry trust too.

**Applied in the spec:** R-DEB-009, R-DEB-020, R-DEB-032, R-DEB-033; Q-REPO-274. The coordinates' part is superseded by
[Q-DEB-302](#q-deb-302--debians-files-follow-the-platforms-journal-and-its-own-event-carries-only-where-a-file-is-listed): the entry names the coordinates after
the change, and no file is left without any.

### Q-DEB-35 · Remote release checks: no rollback between verified releases, no Date more than ten minutes ahead, keys valid now

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `PrepareFill` refuses a `Date` more than 10 minutes after the database's time; the anti-rollback keeps the stored release only when both releases verified; a signing key must be valid now and at the signature's time, created before it, and the signature time no more than 10 minutes ahead; the `Hash` armor header is checked only when present (chosen) | Bounded checks | One forged or mistaken far-future release can no longer freeze a remote for good; an expired key left in the set cannot sign a backdated release; archives that omit the deprecated header work | A clock error upstream of more than 10 minutes is refused until it is fixed |
| (b) Anti-rollback by `Date` for every release, keys valid at signature time (the first version) | Simple | Strict | A far-future `Date` (forged on an unverified HTTP remote, or an upstream clock error) makes every genuine release "older" forever; a backdated signature by an expired key passes |
| (c) No anti-rollback | Nothing to freeze | Simple | A replayed older release replaces a newer one for every client |

**Choice:** (a). Ten minutes is far beyond APT's own 10 s, so Quader refuses no release a client would accept for clock reasons. Since
2026-12-25 a signature with a critical notation counts for nothing
([Q-SIG-1250](../signatures.md#q-sig-1250--an-openpgp-signature-with-a-critical-notation-is-not-read)). Since 2026-12-26 "valid now" has one
named exception, a remote its administrator calls an archive
([Q-RPM-14500](rpm.md#q-rpm-14500--a-remote-of-an-archive-accepts-keys-that-have-expired-since-by-a-setting-of-its-own)).

**Rationale:** each rule closes one way to freeze a remote or to slip in an old signature. The development agent would revisit the
tolerance if a real upstream's clock drifts beyond it.

**Applied in the spec:** R-DEB-019, R-DEB-020, R-DEB-034.

### Q-DEB-36 · A remote's rows follow its release, not its clients' fetches

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A newly stored release enqueues the parse of every index path with rows whose hash it changes; the job fetches the full index through the background path; a virtual build enqueues the parse of what it merged (chosen) | Rows track the release | APT applies pdiffs and may never fetch a full index again; the rows stay current anyway | One background fetch of each changed index per release |
| (b) Parse only what clients fetch (the first version) | Lazy | No extra fetch | With pdiffs the rows stay stale indefinitely, and with them digests, the shadowing check and screens |
| (c) Parse pdiffs | Incremental | Fewer bytes | A pdiff applier in Quader for no client need |

**Choice:** (a). The parse job is `coalesce` per index path and reads the hash the stored release names when it runs, so a
release stored during a run is parsed by the waiting job and no trigger is lost (revised after the second review of
2026-11-08). Which suites of the Debian archive publish pdiffs is not verified; the rule holds either way.

**Rationale:** the rows describe the release the remote serves. The development agent would revisit (c) if full-index fetches
cost noticeable upstream traffic.

**Applied in the spec:** R-DEB-023, R-DEB-026, [H-625](#h-625--pool-files-no-parsed-index-names-are-stored-unverified).

### Q-DEB-37 · The shadowing check asks a remote in the scope of the virtual repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08. **Revised** 2027-01-01 (package SRF-DEBLOCALSUITESCOPE-1): the scope is what V's settings name, which is
what a remote member is merged into
([Q-DEB-76400](#q-deb-76400--a-remote-member-is-merged-into-the-suites-of-the-settings-alone)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `NameServer` answers for the suites, components and architectures the virtual repository serves: served when a parsed row of that scope lists the name, not served when every listed index of the scope is parsed and none lists it, undetermined otherwise (the parse is enqueued); virtual builds parse what they merge (chosen) | Decide on what V exposes | A name that exists only in an unparsed component can no longer read as "not served"; a name V does not expose does not block an upload | Before V's first build an upload of a new name can be undetermined (503) for a caller without `manage` |
| (b) Answer from whatever happens to be parsed (the first version) | Simple | No scope | Partial parses let a name be shadowed; no parse at all refuses every first upload |
| (c) Fetch the missing indexes during the upload | Decided at once | No 503 | Large upstream fetches inside a client's upload request |

**Choice:** (a).

**Rationale:** the shadowing check protects V's clients, so V's scope is the question. The development agent would revisit (c) if
the 503 window before a virtual repository's first build shows up in practice.

**Applied in the spec:** R-DEB-023, R-DEB-026; Q-REPO-270.

### Q-DEB-38 · A virtual merge streams in member order

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08, which found the global order of the first version incompatible with streaming.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Member order, and within a member the member's own order; a set of 128-bit hashes of the kept package, version and architecture (chosen) | One pass per member index | Memory bounded by the set, not by 50 MB indexes; deterministic for equal inputs | The merged index is not sorted by name (APT does not need it) |
| (b) Sort in memory | Global name order | Matches local repositories | Holds whole indexes in memory |
| (c) External sort | Global order, bounded memory | Sorted | Spool files and a merge phase per build for no client need |

**Choice:** (a).

**Rationale:** APT reads paragraphs in any order; boundedness matters, order does not. The development agent would revisit (c) if
a tool that reads Quader's indexes needs sorted input.

**Applied in the spec:** R-DEB-011, R-DEB-025.

### Q-DEB-39 · The flat root `./` reaches the format without a redirect

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The dispatcher hands the format the path as received when its first segment after the repository address is `.`; the format reads a leading `./` as the flat root; other dot segments answer 400 (chosen) | Serve what APT asks for | APT sends `<url>/./InRelease` for `deb <url> ./` (verified); no dependence on APT following a redirect | A second case of uncleaned paths in the dispatcher (Q-ARCH-42's revisit condition) |
| (b) Let `ServeMux` redirect to the cleaned path | Nothing to build | Simple | Whether APT follows the redirect for every request is not verified; a redirect per index request |
| (c) No flat root | Directory flat repositories only | Smallest | Archives whose source line is `./` could not be proxied |

**Choice:** (a). Index files in flat directories are recognised by their file names (R-DEB-003), so a `.deb` beside them is a
package file.

**Rationale:** the format must answer the path APT sends. The development agent would revisit (b) if the dispatcher's exception
proves costly and APT is shown to follow the redirect.

**Applied in the spec:** R-DEB-003, R-DEB-019, R-DEB-021; Q-ARCH-385.

### Q-DEB-40 · A key's binding self-signature carries the key's creation time, and signatures wait for its earliest binding

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the second review of 2026-11-08, which verified that `sqv` refuses a data signature older than every binding self-signature
of its key, even when the key's creation time is older; `gpgv` accepts it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The generator makes the self-signature at the key's creation time (the module's `Config.Time`); every key records `bound_since`, its earliest valid binding self-signature; a signature's time is at least the later of the key's creation and `bound_since`, plus one second, and the build waits when that is still ahead (chosen) | Sign only after the key is bound | A "new key only" client on Debian 13 verifies from the first co-signed build, for generated and imported keys alike; an import whose only self-signature is fresh (an expiry removed just before) works after about a minute | A build after such an import waits about a minute |
| (b) Generate as before, self-signature at "now" | The module's default | No change | Signatures at now − 60 s predate the self-signature: `sqv` refuses them, and step 1 of a rotation breaks for "new key only" clients |
| (c) Refuse imports whose self-signature is younger than the key | Strict | No wait | Refuses the common case of a key whose expiry the operator just removed |

**Choice:** (a). WP2's unit test asserts that a generated key's self-signature time equals its creation time; the e2e rotation row
on Debian 13 runs once more with an imported key whose only self-signature is fresh.

**Rationale:** `sqv` evaluates the key's binding at the data signature's time, so Quader must not sign before the binding exists.
The development agent would revisit the wait if imports with fresh self-signatures delay rotations noticeably.

**Applied in the spec:** R-DEB-015, R-DEB-016, R-DEB-017,
[Client and library behaviour](#client-and-library-behaviour-this-page-relies-on).

### Q-DEB-41 · A suite of the virtual repository's scope that the remote never fetched leaves the shadowing check undetermined

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the second review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) "Not served" needs every suite of V's scope settled for R: a stored release with all indexes of the scope parsed, or a PostgreSQL record `absent` written when the upstream answers 404 or 410 for the suite's release documents (expiring with the not-found period); anything else is undetermined and enqueues the fetch and the parse (chosen) | Decide only on what is known | A name in a suite R never fetched can no longer read as "not served" and be shadowed; a suite the upstream lacks settles without a parse | The first upload of a new name can answer 503 until the fetch ran |
| (b) Decide on the stored releases only (the first revision) | Vacuous for missing suites | No fetch | A suite without a stored release counts as "every listed index parsed": a name there can be shadowed |
| (c) Fetch the missing release and indexes during the upload | Decided at once | No 503 | Large upstream fetches inside a client's upload |

**Choice:** (a). A negative entry in Valkey never settles a suite, because a value from Valkey may refuse, never admit
(R-REPO-048 step 2).

**Rationale:** the check may admit a deploy holder's upload only on facts stored in PostgreSQL. The development agent would revisit
(c) if the 503 window shows up in practice.

**Revised on 2026-12-12** by [Q-REPO-270](../repositories-and-proxy.md#q-repo-270--a-format-without-a-package-document-answers-the-shadowing-check-from-its-index-rows-in-the-scope-of-the-virtual-repository),
after the window showed up for Helm: the upload waits for the fetch and the parse it enqueued, at most 10 s; they stay in the
background job, so the facts are still PostgreSQL's.

**Revised on 2026-12-16** (package LO-52): the check enqueues the fetch and the parse of an unsettled suite at each of its questions
while it waits, and each enqueue moved a job that failed and waits for its retry to now. The enqueue now keeps a waiting retry's run
time (`EnqueueSpec.KeepRetry`, Q-ARCH-384), as the gate's parse does
([Q-DEB-163](#q-deb-163--the-gate-parses-a-scope-again-only-after-the-not-found-period)): a failing upstream is asked on the job's
backoff, whatever the number of checks. `EnsureParsed` of [remote_store.go](../../../internal/formatdata/deb/remote_store.go); test:
the last case of `TestR_DEB_023_TheShadowingCheckAsksTheRowsOfTheScopeAndEnqueuesWhatSettlesIt` (integration).

**Extended on 2026-12-29** by [Q-REPO-85600](../repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now):
a release or an `absent` record settles a suite only at the address it was fetched from; one of another address, or without one, leaves it
undetermined.

**Revised on 2026-12-31** by [Q-REPO-192010](../repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served):
names parsed before decide until the parse of a renewed release ended. An `absent` record counts a minute at least, also where
`notFoundTtlSeconds` is 0, and no longer than until the remote's credential or headers change.

**Extended on 2027-01-01** by [Q-REPO-206350](../repositories-and-proxy.md#q-repo-206350--a-suite-or-a-root-recorded-as-missing-carries-the-time-its-404-was-asked):
an `absent` record carries the time the upstream was asked, and the miss of an offline remote records none.

**Applied in the spec:** R-DEB-019, R-DEB-023; Q-REPO-270.

### Q-DEB-42 · After a key change, releases are re-verified from their bytes or fetched without validators; a verified release sets a floor

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the second review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The remote's `deb-index` job re-verifies the releases whose `verified_by` a key removal cleared from their stored bytes; one the new set does not verify is revalidated without validators, so a 304 never marks it verified; `floor_date` (the newest `Date` ever verified for the directory) survives the clearing, and while keys are set no older release is stored (chosen) | Verify bytes, never a status code; keep the floor | A release signed by a remaining key needs no upstream request; a re-signed upstream release is fetched and verified; an older release signed by a remaining key cannot replace one that was verified once | A directory whose release no remaining key verifies fails closed until the upstream publishes one at or above the floor |
| (b) Clear `verified_by` and rely on the next revalidation (the first revision) | Lazy | Simple | An upstream 304 renews the unverified copy; an older release signed by a remaining key replaces the newer one |
| (c) Delete the stored releases on a key change | Start over | Clean | Loses the floor; a rollback right after the change is accepted |

**Choice:** (a). The floor has a table of its own, which a restore without remote caches keeps ([Q-DEB-37510](#q-deb-37510--the-rollback-floors-survive-a-restore-without-remote-caches-and-a-release-below-one-is-refused-where-none-is-stored)).

**Rationale:** trust is a property of the bytes and a key set, not of an HTTP status; the floor keeps the rollback protection across
a key change. The development agent would revisit the fail-closed case if operators remove keys before an upstream re-signs.

**Applied in the spec:** R-DEB-019, R-DEB-020, R-DEB-023, R-DEB-024.

### Q-DEB-43 · A virtual repository's record of a member's release Date is dropped when the member's upstream changes or it leaves

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added
after the second review of 2026-11-08.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The recorded `Date` goes when the member's upstream identity changes (R-REPO-011) and when the member leaves the virtual repository; a reindex keeps it; removing and re-adding the member is the deliberate way to accept an older release (chosen) | Reset on changes that make the record meaningless | A member pointed at another archive is not compared with the old one's dates; accepting a rollback is an explicit, audited membership change (`repository.narrowed` with `membersRemoved`) | An operator must know the remove-and-re-add step |
| (b) No reset (the first revision) | The record is forever | Simple | A member re-pointed at another archive fails `member_rollback` until its dates pass the old ones |
| (c) Also reset on every reindex | Convenient | One step | A routine reindex silently accepts a rolled-back upstream release |

**Choice:** (a).

**Rationale:** the record protects against a rollback of the same upstream; a different upstream or a re-added member starts anew
only through a change an administrator makes on purpose. The development agent would revisit (c) as an explicit flag if operators
ask for a one-step way.

**Applied in the spec:** R-DEB-025, R-DEB-029 (troubleshooting).

### Q-DEB-44 · The 413 of a crossed bound carries the code `payload_too_large`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-005 listed `content_too_large` for a bound of R-DEB-034. The bounded readers of `internal/formats/untrusted` (R-ARCH-028)
answer 413 with the registered code `payload_too_large`, and no code `content_too_large` exists.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `payload_too_large` (chosen) | The format's table names the code the readers raise | One code for every format; the tests that hold the readers hold the format | The page's first wording changes |
| (b) A second code `deb_content_too_large` | The format wraps the readers' error | The code names the format | Every reader's error is rewritten for one format, and clients of other formats see another code for the same bound |

**Choice:** (a). Control data past a bound of the index has a code of its own ([Q-DEB-73920](#q-deb-73920--control-data-past-a-bound-has-a-code-of-its-own)).

**Rationale:** the code is the contract of the bound, not of the format.

**Applied in the spec:** R-DEB-005. Code: `internal/formats/untrusted` (`TooLarge`), `internal/formats/deb/errors.go`.

### Q-DEB-45 · One route per path shape, with the class decided by the handler

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-003 gave the same path different kinds per class (a release document is `Computed` for a local repository and `Metadata` for
a remote one) and different suite grammars (a remote's suite may hold slashes, `stable/updates`). The format's `Match(method, path)`
does not know the class of the repository, and `formats.MatchRoutes` fails a request that two routes accept; the dispatcher checks the
class of the matched route afterwards (405 for a class that does not serve it).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One route per path shape for all classes; unified kinds; the handler decides what a class serves (chosen) | `deb.dists.get` (`Metadata`), `deb.dists.by_hash` (`Download`), `deb.pool.get` (`Download`), `deb.signing_key.get` (`Computed`); the remote-only routes (flat repositories) and the local-only ones (upload, delete) have disjoint paths | No ambiguity in any class combination; the kit's ambiguity check holds the table for the full format | A local repository's 404 for `Packages.bz2` is the handler's and no longer the router's |
| (b) Extend `Match` with the class | The contract grows by a parameter | Strict per-class tables | A change of the frozen contract (ADR-141) for one format |
| (c) Prefix the remote's routes | `remote/dists/...` | Disjoint paths | Not what APT requests |

**Choice:** (a). The kind of a release document or index is `Metadata` for every class (rendered from rows or fetched, both are what that
kind means), of a by-hash file `Download` (immutable content addressed by its hash, in every class). `pool/` is served by every class,
which R-DEB-027 needs for a virtual repository.

**Rationale:** the headers and the cache behaviour R-DEB-005 gives each file do not depend on the route kind. The development agent would
revisit it if the dispatcher learned to match by class.

**Applied in the spec:** R-DEB-003. Code: `internal/formats/deb/routes.go`.

### Q-DEB-46 · A Debian version names its file only through the local class, so the skeleton has no `VersionPather`

Status: **Superseded by [authorization.md](../authorization.md) Q-AUTHZ-255** (owner, 2026-11-29): no format names the file of a version. The text below is the record.

Context: the decision point decides a version on the path of its file as well as on the package document's (Q-AUTHZ-255), through the
optional `VersionPather`. A Debian package has no document, and a version has one file per architecture below the pool directory of its
source package: `VersionPath(name, version)` cannot name a path from the package and version alone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The skeleton has none; the local class decides it with its package screens (chosen) | The kit's fixture holds no pool path of the form `<package>_<version>_<arch>.<ext>` until then; H-720 stated the gap (closed by [authorization.md](../authorization.md#q-authz-343--a-path-pattern-that-restricts-is-refused-on-a-repository-whose-packages-have-no-path) Q-AUTHZ-343) | No wrong answer is frozen into the contract of the format; the skeleton has no version rows to list | A gap until the local class lands |
| (b) A guessed path (`pool/<p>/<name>/<name>_<version>_all.deb`) | A path that is right for nothing but `all` files with source = package | The kit is satisfied | A pattern that hides the real file would not hide the version |
| (c) A second optional interface that names every file of a version | The contract grows | Exact | A contract change before a second format needs it |

**Choice:** (a).

**Rationale:** the work package of the local class chooses between (c) and a rule that reads the stored files of a version through the
data port (`Find`), with the architecture reviewer; the development agent would revisit this choice when it does.

**Applied in the spec:** none until the local class lands. Code: the fixture of `internal/formats/deb/conformance_test.go`.

Revised by [Q-DEB-47](#q-deb-47--the-versionpath-of-a-debian-version-is-the-architecture-independent-file-of-a-source-package-of-the-packages-name).

### Q-DEB-47 · The `VersionPath` of a Debian version is the architecture-independent file of a source package of the package's name

Status: **Superseded by [authorization.md](../authorization.md) Q-AUTHZ-255** (owner, 2026-11-29): `VersionPather` is gone, so a Debian version is decided as its package, and a path pattern that names a version's file is refused at the save. The text below is the record.

Context: [Q-DEB-46](#q-deb-46--a-debian-version-names-its-file-only-through-the-local-class-so-the-skeleton-has-no-versionpather) left
the choice to the local class. `VersionPather.VersionPath(name, version)` receives no store and no source package; a version has one
file per architecture below the pool directory of its source package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No `VersionPather`; the version is decided on the package only | Nothing is guessed | No wrong path | A path pattern on a version's file never hides the version, for any package (the gap H-720 described) |
| (b) The path `pool/<prefix>/<name>/<name>_<version without epoch>_all.deb` (chosen) | The file of the source package that bears the package's name, for architecture `all` | A pattern that addresses the package by name or the version by its file name hides the version; no contract change | A pattern that addresses a binary package by the directory of another source package, or one architecture, does not hide the version (H-720, closed by [authorization.md](../authorization.md#q-authz-343--a-path-pattern-that-restricts-is-refused-on-a-repository-whose-packages-have-no-path) Q-AUTHZ-343) |
| (c) A second optional interface that names every file of a version | The contract grows (ADR-141) | Exact | A change of the frozen contract for one format; the decision point would read the data port |

**Choice:** (b).

**Rationale:** the contract is frozen and the decision point asks without a store; (b) closes the common case, a pattern that names the
package or the version, and leaves the rest as a stated gap. The development agent would revisit (c) when a second format has a version
with several files.

**Applied in the spec:** R-DEB-004. Code: `VersionPath` in `internal/formats/deb/paths.go`.

### Q-DEB-48 · The change of coordinates runs behind a service of the management API that the composition root implements

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `PUT …/deb/coordinates` is a route of the management API, so it has no format `Request`, no `Host.Write` and no package writer.
It needs the decision point per side (deploy, delete), the ownership rule inside the transaction, the data port, the item properties
and the audit events. `internal/api/v1` imports no format package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `v1.Options.Deb` holds a `DebCoordinateService`; the handler resolves the repository and the caller and passes the decision and the ownership as functions; `internal/app/wire_deb_api.go` implements it over the data port (chosen) | The handler stays thin; the service is the one place that knows the rows | A function-valued request | A second place besides the format that writes the file's rows |
| (b) The handler imports the format's rows and store | No service | One file | The API layer would depend on a format, which the layers forbid |
| (c) The change is a route of the format under `/api/deb/` | The format's own pipeline | A second address for an operation the spec puts into the management API | R-DEB-009 and the OpenAPI document name the management route |

**Choice:** (a).

**Rationale:** it keeps the layers and reuses the decision point and the ownership rule of the request. The development agent would
revisit it when a second format needs a management operation on its rows.

**Applied in the spec:** R-DEB-009. Code: `internal/api/v1/deb_coordinates.go`, `internal/app/wire_deb_api.go`.

### Q-DEB-49 · A crossed bound is 422 `validation_failed` with the field error `out_of_range`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-009 named a code `out_of_range` for 64 suites, 32 components and 32 coordinates. The registry of problem codes has no
such code; `out_of_range` is a field error code under `validation_failed` (repositories, claims).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 422 `validation_failed` with the field error `out_of_range` at `/coordinates` (chosen) | The shape every other bound of the API has | One shape for clients | The problem `code` is not `out_of_range` |
| (b) A new problem code `deb_out_of_range` | The format names it | Findable | A code for what the field error already says |

**Choice:** (a).

**Rationale:** the clients of the API already read field errors. The development agent would revisit it if a client needed the bound
without parsing the fields.

**Applied in the spec:** R-DEB-009, R-DEB-006. Code: `OutOfRange` in `internal/formats/deb/answer.go`, `checkBounds` in
`internal/formatdata/deb/local_store.go`, `suitesFit` in `internal/formatdata/deb/bounds.go`.
### Q-DEB-50 · The rows of a package file are detached from the item, and the removal hook deletes them

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the item store deletes the item rows of a permanent removal and then runs `OnItemsRemoved` ("after the rows were deleted"). The
migration of the skeleton gave `deb_binaries.item_id` a cascading foreign key to `items`, so the row of the file (package, version,
architecture) and its coordinates were gone before the hook ran, and the hook could neither raise the suites of the file nor journal the
deletion (R-DEB-013, R-DEB-032).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Drop the foreign key (migration 00063); the hook reads the row, raises the suites and deletes the row (chosen) | The row outlives the item for the length of the transaction | The hook sees everything it needs; no change of the item store or the contract | Nothing in the schema stops a row from outliving its item if a removal path skipped the hook; every path runs the hook |
| (b) Keep the cascade; take a snapshot in `LockRemoval` and carry it to the hook in the transaction | The hook reads the snapshot | The schema keeps its guarantee | `LockRemoval` is not called for every removal; the snapshot travels in an untyped transaction value |
| (c) Change the item store to run the hook before it deletes | The hook sees the item | The simplest hook | A change of the order every format relies on (nuget and npm read digests from the event) |

**Choice:** (a).

**Rationale:** the format owns its rows, and the hook is the one place that removes them; `quader admin` checks of the schema do not
need the foreign key. The development agent would revisit (c) if a second format needed its rows at removal time.

**Applied in the spec:** R-DEB-013. Code: `internal/meta/postgres/migrations/00063_deb_binaries_detached.sql`, `Removed` in
`internal/formatdata/deb/local_store.go`, `OnItemsRemoved` in `internal/formats/deb/hooks.go`. Test: `test/integration/postgres/deb_test.go`.

### Q-DEB-51 · Retention keeps the current generation, the superseded ones within the keep time and the three newest superseded ones

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-012 says "the last three whatever their age". It does not say whether the current generation is one of the three.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The current generation, every superseded one younger than `deb.by_hash_keep`, and the three newest superseded ones (chosen) | Four generations stay at least | A client that read `InRelease` three builds ago can still fetch its files | One generation more than the other reading |
| (b) The three newest generations including the current one | Two superseded ones stay | Less to keep | A burst of three builds in seconds takes the first generation's files away from a client that is still fetching them |

**Choice:** (a).

**Rationale:** the by-hash files are small and a client that is slow loses an `apt-get update`. The development agent would revisit it if
the retained files grew a cost.

**Applied in the spec:** R-DEB-012. Code: `Retain` in `internal/formats/indexbuild/retention.go` (shared since package RPM-2, R-REPO-081). Test: `TestR_DEB_012_Retention`, `TestR_REPO_081_Retain`.

### Q-DEB-52 · A build without a usable key marks its suites failed and succeeds; any other failure is retried

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-010 says a failed build is retried by R-ARCH-016 and R-DEB-016 says a build without a primary key publishes nothing and the
suite is `failed` with `no_signing_key`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `no_signing_key` marks the suites failed and ends the job without an error; every other failure marks the suite failed and fails the job, which is retried (chosen) | Five attempts for what can pass | No retry of what only a person can fix; a key change or the restore's fix-up enqueues a build | The job list shows a success for a repository that cannot publish; the state read and the metric show it |
| (b) Fail the job for a missing key as well | Uniform | Visible in the job list | Five identical failures, then a dead job, for a condition no retry changes |

**Choice:** (a).

**Rationale:** a missing key is a state, not a fault of the attempt. The development agent would revisit it if operators looked for the
condition in the job list.

**Applied in the spec:** R-DEB-010, R-DEB-016. Code: `Indexer.Build` in `internal/formatdata/deb/build.go`.

### Q-DEB-53 · Each suite is published in a transaction of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-010 says "one transaction publishes every file of a generation". A build can be for several suites.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One publication per suite (chosen) | The generation is a suite's | A reader sees a suite's previous generation or its new one; a failure of one suite does not hold back another; the monotonic condition is per suite | A client that reads two suites may see one new and one old |
| (b) One publication for all suites of a build | Atomic across suites | A consistent view of the repository | A suite that cannot be built (a bad row) blocks every other; `built_seq` is per suite anyway |

**Choice:** (a).

**Rationale:** `Release` documents are per suite and a client reads one suite. The development agent would revisit it if a client needed
two suites to agree.

**Applied in the spec:** R-DEB-010. Code: `buildSuite` in `internal/formatdata/deb/build.go`.

### Q-DEB-54 · A new suite starts at change_seq 1 and its upload enqueues the build; the periodic task is the safety net

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `deb_suites.change_seq` defaults to 1 and `built_seq` to 0, so a created suite is already due and the upload that creates it
does not raise it. The enqueue of the build must not hang on the raise.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every writer of a change enqueues the build when it changed anything, raised or not; the task `deb-index-refresh` enqueues a build for a local repository with a suite that has changes no build published (chosen) | A lost job (a restore, a queue purge) is repaired within a minute | Both cases are covered | A second path to the same job; the coalescing key makes it harmless |
| (b) Raise a created suite as well | One rule | change_seq 2 for a new suite | The default of the schema would be pointless |

**Choice:** (a).

**Rationale:** the first upload of a suite is the case that must not be missed; the integration tests found it. The development agent
would revisit it if the task's cost showed.

**Applied in the spec:** R-DEB-010. Code: `group.raise` in `internal/formatdata/deb/changes.go`, `EnqueueDue` in `refresh.go`.

### Q-DEB-55 · The index state is pending whenever changes are unpublished, and a wait for an unknown suite does not wait

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-014 lists the states `pending`, `current` and `failed` and a `waitFor` that waits "until every named suite's
`publishedSeq` reaches its value".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `pending` is computed: `changeSeq` above `publishedSeq` unless the last build failed; a suite the repository does not have is absent and its wait ends at once (chosen) | The state is never stale | A client that polls sees the truth between a change and the build's start | A wait for a suite that an upload is about to create does not wait; the upload's answer names its suite |
| (b) Wait for a suite that does not exist yet until the maximum | Tolerant | A client may start waiting before the upload | A typo costs `deb.index_wait_max` |

**Choice:** (a). The waits of one request share one budget of `deb.index_wait_max`.

**Rationale:** the upload answer carries the suite and its number, so a client never waits for a suite it did not just write. The
development agent would revisit it if a client had to wait before it wrote.

**Applied in the spec:** R-DEB-014. Code: `buildStore.Suites`, `WaitPublished`, `GetIndexState` (the shared read of R-API-090 since package RPM-2).

### Q-DEB-56 · The Release lists the checksums of each Packages before its compression

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-011 lists the index files a suite serves, `Packages.gz` and optionally `Packages.xz`. A first `apt-get update` against a repository
built that way (Debian 13 with `sqv`, Ubuntu 22.04 with `gpgv`, 2026-11-09) verified `InRelease` and then fetched no index and installed nothing:
`apt-get indextargets` listed none and `apt-get install` answered "Unable to locate package". The same repository with the checksums of the
uncompressed `Packages` added to the `Release` worked on both.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) List `Packages` (uncompressed) in the hash lists with its size and digests, and serve no such file (chosen) | The `Release` names a path that answers 404 | What APT needs: it fetches the compressed file and checks the decompressed content against this entry | A `Release` entry without a file; a tool that fetches every listed path sees a 404 |
| (b) Also serve the uncompressed file as a generated item | Every listed path exists | Consistent | A third copy of every index, and R-DEB-011's "no uncompressed file" changes |

**Choice:** (a).

**Rationale:** it is the smallest thing the verified client needs, and APT never requests the uncompressed path when a compressed one is listed
(by hash or not). The development agent would revisit it if a client was found that requests it.

**Applied in the spec:** R-DEB-011. Code: `Suite.Listed` in `internal/formats/deb/index/release.go`. Test: `TestR_DEB_011_BuildLayoutAndRelease`, the e2e test
`TestDebLocal` (set `deb`).

### Q-DEB-57 · The snapshot of an index build is a REPEATABLE READ transaction, an exception to R-ARCH-019

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-010 reads the suites, their files and their published generations "in one `REPEATABLE READ` snapshot", and R-ARCH-019 allows that isolation
level only for the backup and the grant-index build.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The snapshot is a transaction of the request pool that sets `REPEATABLE READ` before its first statement; R-ARCH-019 and its archtest rule name it as a third exception (chosen) | One consistent view of the rows a generation lists | The generation never lists a file without its coordinates, or a suite with the numbers of another moment | A third exception to a rule that had two |
| (b) `READ COMMITTED` reads in sequence | No exception | None | A file added between the reads of the coordinates and the binaries could be listed without a row, or a `change_seq` could be read after the files it covers |

**Choice:** (a). The transaction only reads and ends before anything is rendered, compressed, signed or written (R-ARCH-019).

**Rationale:** the numbers a build writes back (`built_seq`) must be those of the rows it listed. The development agent would revisit it if the reads
became one statement.

**Applied in the spec:** R-ARCH-019, R-DEB-010. Code: `Snapshot` in `internal/formatdata/indexjob/units.go` (the shared frame, Q-REPO-657), `isolationExempt` in `internal/archtest/sqlrules.go`.

### Q-DEB-58 · The delay of a build is measured from the first unpublished change, kept in the suite row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-033 defines `quader_deb_index_delay_seconds` as the time "from the first change a build covers to its commit". No row held that time.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A column `deb_suites.dirty_since` (migration 00065): set when a suite is created or raised while it is clean, cleared by the commit that publishes it, set to now when a change arrived during the build (chosen) | The time of the first unpublished change, per suite | Exact and read in the build's snapshot; survives a replica change | A column on a table that clients hold revision numbers of |
| (b) The enqueue time of the job | The job's `created_at` | No schema change | A coalesced job keeps the first change's time only until it starts; a change during a build is dated from the next job |
| (c) The upload's own time | Item `created_at` | Nothing new | Misses coordinate changes, deletions and key changes |

**Choice:** (a).

**Rationale:** the bound of R-DEB-010 is about the first change, and only the suite row knows which changes a generation covers. The development agent
would revisit it if the column cost showed on the hot update of `change_seq`.

**Applied in the spec:** R-DEB-010, R-DEB-033. Code: `queries/deb_local.sql` (`DebEnsureSuite`, `DebRaiseSuites`), `deb_build.sql` (`DebApplyGeneration`), `Indexer.Observe`.

### Q-DEB-59 · The delay bound is held by the performance gate, not by the e2e set deb-long

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-010 names the nightly set `deb-long` for `TestR_DEB_010_DelayBound`. The e2e sets run on kind clusters with clients; the bound is the time
between two events inside the database's clock and needs neither a cluster nor a client.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An integration test with three in-process replicas, run per change at a small load (every upload published, the p50) and by `make test-performance` with `QUADER_PERF_GATE=1` at the reference load (10,000 files in three suites, ten uploads per second for 90 s), with and without Valkey (chosen) | The same tier as P-13 and P-14 (Q-ARCH-220) | One clock; the nightly job `latency` already runs it on the large runner after the kind legs; no cluster | Not the chart's three pods: a replica here is a process of the test |
| (b) The e2e set `deb-long` on the kind cluster | What the spec names | The real chart | Timing on a shared cluster says nothing about the bound; the set is WP10's and does not exist yet |

**Choice:** (a). The set `deb-long` keeps what needs a cluster: the drain during a build (R-DEB-031). Since 2026-11-23 there is no set
`deb-long`: a build stopped before its commit is an integration case of R-DEB-010, and the release of a job at a drain is the job
worker's, run in the nightly's drain legs ([deb.md](../../developer/deb.md#what-is-built-and-what-is-not)).

**Rationale:** Q-ARCH-293 puts a wall-clock target where its cause can be isolated. The development agent would revisit it if the nightly numbers differed
from a cluster's.

**Applied in the spec:** R-DEB-010. Code: `test/integration/deblocal/delay_test.go`, `Makefile` (`test-performance`).

### Q-DEB-60 · The tests of the local class stay in test/integration/deblocal; the other classes get areas of their own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the plan names `test/integration/deb/` for WP9. `deblocal` exists since the local class (WP3) and holds its upload, coordinate, replay, index and apt tests.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The local class's rows extend `deblocal`; remote and virtual keep an area each (`debremote`, `debvirtual`) (chosen) | One area per class | No move of tests; no change of the Makefile or the CI legs, because `./test/integration/...` already runs the area; an area per class compiles and fails on its own | The plan's name `deb` is not used |
| (b) Move everything to `test/integration/deb/` | The plan's name | One place | A move that touches every test of three builders in flight |

**Choice:** (a).

**Rationale:** the area list of the CI leg and the shards is generated from the directory, so a name costs nothing and a move costs history. The development agent would
revisit it when the second class lands and the shared helpers want a package.

**Applied in the spec:** the test plan table. Code: `test/integration/deblocal`.

### Q-DEB-61 · A full build publishes again when the suite is built up to the number it read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-DEB-010 lets the build's commit write only while the suite's `built_seq` is below the `change_seq` the build read. A reindex of rows that did not change reads
`change_seq` equal to `built_seq` and so never published: `POST …/reindex` answered 202 and nothing happened. The integration test of the two full builds found it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The commit also writes while the suite is still at the generation the build started from; a full build writes when `built_seq` equals the number it read (chosen) | Linear generations by their number | A reindex and a restore's full build publish; two builds from one snapshot cannot both write | A build that reads a stale generation number is superseded and the suite is built by the next job |
| (b) A reindex raises `change_seq` first | The old condition holds | No change of the commit | A write in the reindex request and a revision number that moves for nothing |

**Choice:** (a).

**Rationale:** jobs of one repository run one at a time (the key `index:<repository id>`), so the generation check only guards a build whose lease was lost. The
development agent would revisit it if a reindex had to leave the revision numbers alone for another reason.

**Applied in the spec:** R-DEB-010, R-DEB-014. Code: `DebApplyGeneration` in `queries/deb_build.sql`, `GenerationRecord.PrevGeneration` and `Full`.

### Q-DEB-62 · A local member contributes the index file of its published generation, not its rows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the virtual class (T-17 WP8).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The index file of the member's published generation, read from its generated items (chosen) | The member's `Packages.gz`, as the member serves it | The virtual repository never lists a file its member does not list yet; the member's own filters are already applied; one gzip stream per index, no row read | The virtual index follows the member by one build |
| (b) The member's rows at the time of the build | Read `deb_index_entries` of the member | No wait for the member's build | Lists files the member's own index does not list yet; a second renderer of the member's paragraphs |
| (c) Render the member's index again per build | The index builder on the member's snapshot | Independent of the member's publication | Two builds of one thing; the digests differ from the member's |

**Choice:** (a).

**Rationale:** a client that reads the virtual index and the member's index must see one description of a file, and the member path serves the member's file. The development agent would revisit it if the lag of one build showed.

**Applied in the spec:** R-DEB-025. Code: `openMemberIndex` in [virtual_build.go](../../../internal/formatdata/deb/virtual_build.go), `VirtualInputs` in [virtual_store.go](../../../internal/formatdata/deb/virtual_store.go).

### Q-DEB-63 · The order of the members and the names each serves are decided on stored configuration, one name at a time with a cache per build

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the virtual class (T-17 WP8).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The member order from the routing with no name; per paragraph name, the members the patterns, pin rules and claims allow, remembered for the build (chosen) | `Routing.Route(virtual, {})` gives the order (priority first, disabled members dropped); `debVirtualRepos.Allowed` answers a name | The rules of R-REPO-019 are the routing's, not copied; caller independent; one lookup per distinct name | One routing call per distinct name of the archive (tens of thousands for a large one) |
| (b) A copy of the rules in the format | Patterns, pins and claims read from the document | No call into the routing | Two implementations of R-REPO-019 that drift |
| (c) Decide by the caller who triggered the build | The routing of the caller | Nothing to build | A signed snapshot that varies by caller (Q-DEB-19) |

**Choice:** (a).

**Rationale:** the claim that protects an internal name must be the claim of the routing. The development agent would revisit it if the routing call per name showed in the build time of a 70,000-paragraph index, which the bound test ran without it.

**Applied in the spec:** R-DEB-025. Code: `Allowed` in [wire_deb_virtual.go](../../../internal/app/wire_deb_virtual.go), `virtualSuite`.

### Q-DEB-64 · A remote member's release is asked of the remote engine at every build, and its stored verified copy is the member's release

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the virtual class (T-17 WP8).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Through the engine as a background request, which serves its stored copy while fresh and revalidates it otherwise; the verified stored copy is merged (chosen) | `fetchRelease` and the `Document` of the background upstream; the rules of R-DEB-025 on what is stored | The engine's freshness, throttling and anti-rollback apply; a newer document no key verifies is never stored; a down upstream costs nothing | A newer unverifiable release does not fail the build: the last verified copy keeps being merged ([H-727](../../security/deb-virtual.md#h-727--a-member-whose-release-has-no-valid-until-can-be-held-at-its-last-verified-copy-for-as-long-as-the-upstream-is-unreachable-or-unverifiable)) |
| (b) Only the stored copy, never a request | Read the rows | No request from a build | A member is as old as the last client request or refresh job |
| (c) The build verifies the upstream's document itself | A second verification | A failed verification fails the build | Two verifiers; the engine would still store or refuse its own |

**Choice:** (a). `member_unverified` is the answer for a stored copy no current key verifies and for a member without keys; `member_expired` and `member_rollback` are checked on the stored copy against the `Date` the last build recorded for the same upstream address.

**Rationale:** the virtual repository trusts what the remote already decided to store. The development agent would revisit it if an operator needed the build to fail on an upstream that signs with a key the member does not hold, which H-626 already names for the remote.

**Applied in the spec:** R-DEB-025, R-DEB-026. Code: `remoteMember`, `admitRelease`, `releaseText` in [virtual_build.go](../../../internal/formatdata/deb/virtual_build.go).

### Q-DEB-65 · A build whose inputs did not change commits only its check time, and a change of claims enqueues the builds

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the virtual class (T-17 WP8).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A fingerprint of the settings, the claim revisions of the Debian repositories, the keys and each member's generation or release digest; the periodic check builds when the last check is older than `virtual.mergedMetadataTtlSeconds` (chosen) | `deb_suites.inputs`, `DebClaimsFingerprint`, `DebVirtualsDue` | No new seam in the repository service; a rebuild of unchanged inputs costs a check | A change of claims waits for the next check |
| (b) A hook of the claims service that enqueues the builds | `repository.Hooks` gets `OnClaimsChanged` | A claim reaches the index at once | A change of the repository package for one format; the claims of an automatic claim fall inside a publication that builds anyway |
| (c) Build every time the task runs | No fingerprint | Simple | Signs a new generation every period; by-hash files pile up |

**Choice:** (a), and (b) since 2026-11-28 for manual claims: `repository.RegisterClaimsChangedHook` runs in the claims write's
transaction and enqueues the builds; an automatic claim falls inside a publication that builds anyway.

**Rationale:** the signed generation changes only when what it vouches for changes; a claim reaches the index at once.

**Applied in the spec:** R-DEB-026. Code: `fingerprintOf`, `virtualSuite`, `RecordCheck`, `ClaimsFingerprint`.

### Q-DEB-66 · The index state of a virtual repository is readable and does not wait

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the virtual class (T-17 WP8).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The state of its suites; `waitFor` is refused with 400 (chosen) | The same read as for a local repository | An operator sees `failed` and its reason (`member_unverified: debian`); one endpoint | A caller cannot wait for a virtual build by change number |
| (b) 400 `unsupported_class` as before | The route stays local | Nothing to change | The reason of a failed virtual build would be visible in the job list only |
| (c) `waitFor` waits for the next generation | A wait on the generation number | A script can wait | A second meaning of `changeSeq`; a virtual repository has no change number |

**Choice:** (a).

**Rationale:** a build that fails for a member is the case an operator has to see. The development agent would revisit (c) if the e2e sets needed to wait for a virtual build.

**Applied in the spec:** R-DEB-014. Code: `GetIndexState` in [index_state.go](../../../internal/api/v1/index_state.go) (the shared read of R-API-090 since package RPM-2).

### Q-DEB-67 · An upload through a virtual repository needs no code of the format

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the virtual class (T-17 WP8).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The dispatcher sends it to the deploy target and the format's local handler runs there (chosen) | `redirectClass` of the dispatcher (R-REPO-021), as for npm and NuGet | The target's permissions, ownership, shadowing check and rules apply by construction; the answer's `index` entries are the target's | A virtual repository without a target is refused at the decision point with 403, not by the handler with 405 |
| (b) A virtual handler for the upload route | The format resolves the target | Could answer 405 `no_deploy_target` | A second copy of the upload path (the OCI format needs one for its upload sessions) |

**Choice:** (a).

**Rationale:** the upload route of the local class is the only writer of rows. The development agent would revisit it if a Debian write needed the virtual repository itself.

**Applied in the spec:** R-DEB-028. Tests: the unit tests `TestR_NPM_029_EveryKindOfWriteToAVirtualRepositoryGoesToItsDeployTarget` (the dispatcher) and `TestE1_3_AuthorizationCases` (R-AUTHZ-009 rule 5).

**Amended 2026-12-12 ([Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)):** the decision point's refusal of a virtual repository without a target is itself the 405 `no_deploy_target`; the against of (a) is gone.

### Q-DEB-68 · A virtual build is enqueued by a publication of a member, by a change of the repository or a member, at creation, and by the period

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the virtual class (T-17 WP8).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The commit of a local member's build (after it, with the delay that keeps `deb.virtual_index_interval` since the last build); an update of the virtual repository or of one of its members and the creation of a virtual repository (in their transactions, without delay); the task `deb-index-refresh` for a check older than the period (chosen) | `triggerVirtuals`, `debRepositoryHook`, the creation hook, `EnqueueVirtualsDue` | Each change reaches the index in the time R-DEB-026 names; a lost trigger is found by the period | The trigger of a publication is not in the publication's transaction |
| (b) Only the period | The task alone | One path | An upload is listed after up to the period |
| (c) The publication of the member enqueues in its transaction | A call into the virtual store from the commit of the member | No lost trigger | The member's build knows virtual repositories; a failure of the virtual enqueue fails the member's publication |

**Choice:** (a).

**Rationale:** the period is the safety net and the events the speed.

**Amended 2026-12-21 ([Q-DEB-174](#q-deb-174--a-local-members-build-enqueues-the-virtual-builds-in-the-transaction-that-commits-its-generation)):**
the publication of a local member enqueues in its transaction, (c); the other triggers stay as in (a).

**Applied in the spec:** R-DEB-026. Code: [virtual_build.go](../../../internal/formatdata/deb/virtual_build.go), [wire_deb_virtual.go](../../../internal/app/wire_deb_virtual.go), [refresh_virtual.go](../../../internal/formatdata/deb/refresh_virtual.go).

### Q-DEB-70 · The stub's test keys have a fixed creation date, not "an hour back"

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with
the counting stub archive (T-17 WP5).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The keys a, b and c are created on 2026-01-01 00:00:00 UTC, the key d on 2024-01-01 with a one-year lifetime and signs at 2024-06-01 (chosen) | A fixed date in the past, every self-signature at the creation time | The fingerprints are the same in every process, so a test pins them in `deb.upstreamKeys` and the whole certificate is reproducible; the creation time is earlier than every signature the stub makes by more than an hour as long as the clock is past it | Not relative to now: a test host whose clock is before 2026-01-01 would see keys from the future |
| (b) Created an hour before the stub starts | The wording of the plan | Relative to now | A new fingerprint at every start, which no test can pin; a stub restarted in the middle of a test changes its key |
| (c) Created at start, signatures one hour after | Nothing is in the past | Relative | Signatures from the future, which is the fault the keys are meant to avoid |

**Choice:** (a).

**Rationale:** the purpose of "an hour back" (R-DEB-015, Q-DEB-30) is that no signature precedes its key; a fixed past date keeps
that and adds reproducibility. The development agent would revisit (b) if a test needs the key to age relative to the clock.

**Applied in the spec:** R-DEB-035 (the stub's keys), [Client and library behaviour](#client-and-library-behaviour-this-page-relies-on).

### Q-DEB-71 · The OpenPGP library: error classes, bounds that default, and what the key carries

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with
`internal/openpgp` (T-17 WP2, library stage).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Four error classes (`ErrInvalid`, `ErrUnsupportedKey`, `ErrTooEarly`, `ErrVerify`) with the reason in the text; a `VerifyError` that names a `Reason` for the metric label; a zero `Limits` field means the bound of R-DEB-034; `Key` carries `Fingerprint`, `Algorithm`, `Bits`, `Created`, `BoundSince`, prints as its fingerprint and offers `Certificate`, `SecretArmored` and `EarliestSignature`; an imported key keeps its primary key alone (an encryption subkey is accepted and dropped) (chosen) | The API of plan section 2.2 plus what the callers need | The key API maps `ErrInvalid` and `ErrUnsupportedKey` to 422 `deb_key_unsupported` or `invalid_value` without parsing text; the build asks `EarliestSignature` for its wait (R-DEB-016); a log line or `%v` of a `Key` cannot leak the private part; the stored certificate is the same for every client | A caller that wants other bounds passes them |
| (b) Only the plan's functions, errors as plain text | Exactly 2.2 | Smallest | The callers parse messages; no wait computation without reading two fields |
| (c) Keep the subkeys of an imported key | Faithful | The certificate is what the operator imported | The sealed secret carries subkeys that never sign; a signing subkey is refused anyway |

**Choice:** (a). Import refusals are the rules of R-DEB-015 in this order: version, algorithm and size, a key whose secret part is
held elsewhere, revoked, cannot sign, an expiry (the current self-signature of any identity, or the newest direct-key signature),
created or bound in the future, a signing subkey. A signed test message proves the key before it is accepted, so a corrupt key fails at
the import and not at the first build.

**Rationale:** the callers (WP2's key store and API, WP4's build, WP6's remote) need to branch on the class and to wait on
`EarliestSignature`. The development agent would revisit (c) if clients are found to need an encryption subkey in `signing-key.asc`.

**Applied in the spec:** R-DEB-015, R-DEB-016, R-DEB-034.

### Q-DEB-72 · Verification: a hash header that does not match ignores the signature; signing subkeys count; certificates are read strictly

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with
`internal/openpgp` (T-17 WP2, library stage).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A signature whose hash the `Hash` header (when present) does not name is ignored like a signature by an unknown key; a signature by a signing subkey of a configured certificate counts and reports the certificate's fingerprint; `ParseCertificates` refuses any block it cannot read instead of skipping it, and keeps a certificate listed twice once; the text returned is the dash-unescaped lines joined by newlines as signed (chosen) | One rule: a message verifies when one acceptable signature does | A mixed message (one honest signature and one mislabelled) still verifies by the honest one, as APT does; an upstream that signs with a subkey works; an operator learns of a damaged key at the save | An upstream that mislabels every hash fails with `hash_header` |
| (b) A header that does not match every signature rejects the message | Strict reading of R-DEB-034 | Simplest to state | One mislabelled co-signature blocks a rotation window |
| (c) The module's default reader (skips unreadable certificates, first armor block only) | Less code | | A damaged key is silently dropped and the remote runs on fewer keys than configured |

**Choice:** (a). `Reason(err)` returns the strongest reason found (`bad_signature` over `key_invalid`, `weak_key`, `signature_expired`, `future`,
`weak_hash`, `hash_header`, `unknown_key`, `malformed`, `no_signature`; `too_many` for a bound) for the metric label of R-DEB-020.

**Rationale:** R-DEB-034 says a `Hash` header, when present, "matches its signatures"; this reads it as a property of each signature
the verifier relies on. The development agent would revisit (b) if an upstream is found to depend on the header being wrong.

**Applied in the spec:** R-DEB-019, R-DEB-020, R-DEB-034.

### Q-DEB-73 · The stub frames InRelease as gpg does, serves gzip only, and names a flat directory's suite after the directory

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with
the counting stub archive (T-17 WP5).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The stub frames and signs `InRelease` by hand the way `gpg --clearsign` writes it (the signed text lacks the final line ending, the armor header follows the last line), indexes in plain text and gzip, no xz, zstd or bzip2, no `Contents` or translations, and a flat directory's Release names `Suite` and `Codename` after the directory (chosen) | The shape real archives have; one module for the signatures | Quader's verifier meets gpg's framing, not its own; no second compression module for a test double; no APT warning from the flat directory (verified) | `Packages.xz` handling is not exercised by the stub (WP8's bound test and the unit tests do) |
| (b) The module's own `clearsign` encoder | Fewer lines | | The same code as Quader's signer, so framing mistakes would cancel out |
| (c) Add xz output to the stub | Complete | Exercises xz | A second owner of the xz module while WP1 adds it |

**Choice:** (a). The stub signs with the module directly (`openpgp.Entity`, `packet.Signature`) and never imports `internal/openpgp`
outside its tests, which verify the stub's output with Quader's verifier.

**Rationale:** the point of the stub is an upstream that is not Quader. The development agent would revisit (c) when a remote test
needs `Packages.xz` from an upstream.

**Applied in the spec:** R-DEB-035, [Client and library behaviour](#client-and-library-behaviour-this-page-relies-on).

### Q-DEB-74 · A repository without a primary key promotes its next key, and the event then names no old fingerprint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the
signing keys (T-17 WP2).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A promotion needs a next key and nothing else; with no primary it retires nobody, and `deb.signing_key.promoted` (journaled) carries `newFingerprint` alone (chosen) | The way out of "no primary" without the old key | After the replay of a restore withheld the only key, or an administrator confirmed its retirement, a new generated or imported key can become primary; the replay of the entry makes that key primary again, which is what happened | The event's schema makes `oldFingerprint` optional |
| (b) Refuse a promotion without a primary | The strict reading | One state fewer | A repository whose key is lost can only get a primary by reinstating a withheld key; once that key is retired the repository can never sign again |
| (c) Make the new key primary at creation when there is no primary | No promotion | One step fewer | A next key is the only state that a client has time to learn (R-DEB-017); a primary at once skips the overlap |

**Choice:** (a).

**Rationale:** the overlap is about clients' keyring files, which a repository without a primary has no one to protect. The development
agent would revisit (c) if operators find the two calls tedious.

**Applied in the spec:** R-DEB-017, R-DEB-033; the registry's schema of `deb.signing_key.promoted`.

### Q-DEB-75 · The changes of one repository's keys run one after the other; the loser of a race answers 409

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the
signing keys (T-17 WP2).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every write operation and every replay step starts by locking the repository row (`FOR NO KEY UPDATE`), then reads the keys; a unique violation that still happens answers 409 `deb_key_state` (chosen) | A mutex per repository in the database | READ COMMITTED gives the statements after the lock the committed state of the winner; two creates give one 201 and the rest 409, two promotions one 200; across replicas | A key change waits for a concurrent update of the same repository's configuration (milliseconds) |
| (b) Rely on the partial unique indexes | Let the second insert fail | No lock | A 23505 is an internal error unless every statement maps it, and the second request cannot tell why |
| (c) SERIALIZABLE transactions | The database detects it | No explicit lock | The runner retries only on serialization failures, and the pool runs READ COMMITTED |

**Choice:** (a).

**Rationale:** integration test `TestR_DEB_015_ConcurrentChangesLeaveOneNextKey` found (b) answering 500 under six concurrent creates. The
development agent would revisit (c) if the transaction runner moves to a stricter isolation level.

**Applied in the spec:** R-DEB-017; [docs/security/repository-signing-keys.md](../../security/repository-signing-keys.md).

### Q-DEB-76 · The first key is made by a hook the composition root binds once; signing-key.asc is decided on the file with no package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the
signing keys (T-17 WP2).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The hook of Q-REPO-273 is registered once per process and calls the store of the replica composed last; it makes a key for the local and the virtual class and none for the remote class; `signing-key.asc` asks the decision point for `read` of the file `signing-key.asc` with no package, and answers 404 when the repository has no primary or next key (chosen) | One registration, one store | A process that composes several replicas (the integration tests) does not panic on the second registration; a grant limited to packages does not reach the key, as R-DEB-004 says; a pattern on paths decides on the file's own path (conformance check 13) | The hook follows the last store: replicas of one process share one database, so it makes no difference |
| (b) Register per composition | One hook per store | Simple | `RegisterCreateHook` panics on the second registration |
| (c) Serve the key without a decision | The key is public | Cheaper | A repository the caller may not read would be known to exist; the kit's check 13 refuses a served file nobody decided |

**Choice:** (a). The remote class's `signing-key.asc` (the certificates of `deb.upstreamKeys`) stays with the remote class (R-DEB-018).

**Rationale:** the key of a repository is public to its readers, not to everybody. The development agent would revisit (b) if the hook
registry learns to replace a registration.

**Applied in the spec:** R-DEB-015, R-DEB-018; Q-REPO-273.

### Q-DEB-77 · The replay acts on the key in the state the entry assumes and on nothing else

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the
signing keys (T-17 WP2).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `retired` withholds a primary or next key of that repository; `promoted` makes the new key primary and withholds the old one only when the restored repository holds the new key as next and the old one as primary, withholds the old primary when the new key is absent, and finds a primary that is neither the old nor the new key, or a new key that is withheld or retired, "subject unknown"; the replay output notes a repository left without a primary (chosen) | The entry is a claim | A forged or mistaken entry for another repository's key, for a key that is not where the entry says, or for a repository that is no local or virtual Debian repository changes nothing; nothing is erased | An entry that disagrees with the restored state needs an administrator's look |
| (b) Apply every entry to whatever key has the fingerprint | Simple | Fewer cases | An entry could withhold the key of any repository, whatever it names |
| (c) Erase on `retired` | Exact | | Against R-HA-054: a forged entry would destroy a signing identity |

**Choice:** (a).

**Rationale:** the replay runs with the owner credential on entries a holder of the object store could write; each step is a check before a
restriction. The development agent would revisit the "subject unknown" cases if real restores produce them routinely.

**Applied in the spec:** R-DEB-032.

### Q-DEB-78 · A Release and its Release.gpg are verified as a pair when they are served, not when they are stored

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `PrepareFill` of a `Release` parses it; the pair is verified when a request for either is served (502 `deb_upstream_signature_invalid`) and the `Release` is then recorded as verified; until then it names no file of the directory (chosen) | The fill sees one document; the handler holds both | No second fetch inside a fill; an `InRelease` (every APT since 1.1) needs neither | A pair that does not verify is stored and refused on every request ([H-736](../../security/deb-remote.md#h-736--a-release-and-its-releasegpg-are-stored-before-they-are-verified-as-a-pair)) |
| (b) Fetch `Release.gpg` inside `PrepareFill` | The fill verifies both | Nothing unverified is stored | `PrepareFill` has the body of one document and no upstream client; a second request would bypass the engine's egress, credential and throttling rules |
| (c) Refuse a `Release` without `InRelease` | Only `InRelease` is stored | No pair | Old and third-party archives that publish `Release` and `Release.gpg` only would not work |

**Choice:** (a).

**Rationale:** The engine hands `PrepareFill` the body of the document it fetched and nothing else. The verified `InRelease` is what names files when the upstream has one; a `Release` is used only after the pair verified, by a client's request or by the job.

**Applied in the spec:** R-DEB-019. Code: [handlers_remote.go](../../../internal/formats/deb/handlers_remote.go) `verifyPair`.

### Q-DEB-79 · The files a stored release lists are rows of their own: `deb_remote_files`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `deb_remote_files` (migration 00065): one row per listed file of a directory's current release, kept after the release is replaced with `current = false` and `superseded_at` until `deb.by_hash_keep` has passed (chosen) | A statement answers "what does the release list for this path" | One lookup per request; the history gives the housekeeping its set of names; the purge of a restore deletes it with the other cache rows | About two thousand rows per release of a Debian suite |
| (b) Parse the stored document at every request | No table | Nothing to keep | A fill (`OnFill`) has no host to read the document with; a parse of a 200 KB document on every index request |
| (c) A `jsonb` column of the release row | No new table | One row | The history of replaced releases cannot be queried by hash; every read moves the whole list |

**Choice:** (a).

**Rationale:** The check of R-DEB-021 runs inside the fill transaction and on the hottest metadata route; a keyed lookup is the shape both need.

**Applied in the spec:** R-DEB-021, R-DEB-023. Code: [00064_deb_remote_files.sql](../../../internal/meta/postgres/migrations/00064_deb_remote_files.sql), [remote_store.go](../../../internal/formatdata/deb/remote_store.go).

### Q-DEB-80 · A fetched index is stored only when it is the listed file; a stored document that is not the listed file is replaced by a read outside the cache

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `OnFill` of an index compares the digest of the fetched document with the listed hash and answers 502 `deb_index_mismatch` without storing; a request that finds the stored document is another file reads the listed file with `Exchange`, checks its hash and serves it without storing it (chosen) | No index is stored or served that no stored release names | Both windows of an archive without by-hash (a refreshed release over a fresh index document, a fresh index over an old release) end in the right bytes or a 502 | A request in the window costs one request to the upstream ([H-740](../../security/deb-remote.md#h-740--an-index-in-the-window-between-a-refreshed-release-and-its-stored-document-costs-an-upstream-request-per-client-request)) |
| (b) 502 on every mismatch | Simple | No exchange | Every client fails in the seconds between the refresh of the release and the expiry of the index document |
| (c) Store what was fetched | The cache follows the upstream | No request outside the cache | The stored document then names no release; R-DEB-021 forbids it |

**Choice:** (a).

**Rationale:** APT fetches `InRelease` first and the index after it, so the release is nearly always the newer document; the read outside the cache bridges the rest.

**Applied in the spec:** R-DEB-021. Code: [remote.go](../../../internal/formats/deb/remote.go) `indexFilled`, [handlers_remote.go](../../../internal/formats/deb/handlers_remote.go) `serveIndex`, `exchangeIndex`.

### Q-DEB-81 · A directory whose stored release no key verifies serves nothing, and its release is revalidated without validators

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Index requests of the directory answer 502 `deb_upstream_signature_invalid` while its release is unverified; the adapter's revalidation of such a release is a HEAD whose answer says "moved", so the engine sends the GET with no `If-None-Match` and no `If-Modified-Since` (chosen) | A 304 can never mark a release verified, because none is asked for | No stored release is used on the authority of a key that was removed | A HEAD more than the conditional request; an upstream that refuses HEAD answers an error that delays the GET |
| (b) Keep serving the stored release until it expires | No outage | Available | The removal of a key would not take effect for a period; the spec says it does |
| (c) Delete the stored release | Clean | Nothing unverified is stored | The release's files and rows go with it, and the directory names nothing until the next fetch |

**Choice:** (a).

**Rationale:** The engine adds validators itself after the format has built the request; a `Revalidator` is the contract's way for a format to change what an expired document is revalidated with.

**Applied in the spec:** R-DEB-020. Code: [remote.go](../../../internal/formats/deb/remote.go) `RevalidationRequest`, [handlers_remote.go](../../../internal/formats/deb/handlers_remote.go) `requireVerified`.

### Q-DEB-82 · The re-verification reads the stored bytes through the cache view of the background upstream

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The upstream of a background run offers `StoredDocument(path)`, the document as the cache holds it with no request (chosen) | The job asserts it (`debdata.StoredReader`) | R-DEB-020 says "from their stored bytes (no upstream request)"; it is true | One more capability of the host's background upstream |
| (b) `Document` | The contract as it is | No change in the host | It revalidates a stored document once per run, which is a request; and after a change of keys that request is the HEAD of Q-DEB-81 |
| (c) Read the cache blob from the data port | No change in the host | No request | The data port does not know the cache entry or the object store |

**Choice:** (a).

**Rationale:** The cache view of the engine (R-REPO-032) exists for exactly this: serve what is stored.

**Applied in the spec:** R-DEB-020. Code: [mirror_host.go](../../../internal/formathost/mirror_host.go) `stored`, [housekeeping.go](../../../internal/formatdata/deb/housekeeping.go) `reverify`.

### Q-DEB-83 · The `deb-index` job of a remote repository is its re-verification and housekeeping; the handler is chosen by the class of the repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `RegisterJobs` registers one handler for `deb-index` that looks up the class of the repository the job targets: a remote's job is `RemoteJobs.RunIndex`, every other the index build (chosen) | The key `index:<id>` of R-DEB-021 and R-DEB-020 is the one a reindex and a key change use, so the jobs coalesce | One kind; the builder of WP4 changes nothing | A lookup of the class when a job starts |
| (b) A kind of its own, `deb-remote-index` | No dispatch | Separate | The spec names `deb-index` and the key; a reindex of a remote would not find its job |
| (c) The build handler asks the class | No dispatch in `jobs.go` | One place | It edits the file the index builder replaces |

**Choice:** (a).

**Rationale:** The class is a fact of the repository, and the dispatch is eight lines.

**Applied in the spec:** R-DEB-020, R-DEB-021. Code: [jobs.go](../../../internal/formatdata/deb/jobs.go) `classHandler`, [housekeeping.go](../../../internal/formatdata/deb/housekeeping.go).

### Q-DEB-84 · The housekeeping of a remote removes by-hash files and the rows of replaced releases, and nothing else

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The task finds the remotes that have replaced releases past `deb.by_hash_keep` (`DebRemoteHousekeepingDue`) and enqueues their `deb-index` job; the job forgets those rows and removes by-hash items older than the period that no remembered file names (chosen) | Matches what accumulates: a by-hash path is a new item for each generation | The mirror's "deletes nothing" rule is about package files and is not touched | A plain index path that no release lists any more stays until its unused-retention period |
| (b) Also remove plain index documents | Complete | Nothing stays | A plain path is one cache entry that the next fill replaces in place; the engine's unused-retention rule already removes the unused |
| (c) Remove at the time a release is replaced | Immediate | No task | A client that read the old release a moment ago would find its by-hash files gone, which the keep period is for |

**Choice:** (a).

**Rationale:** Package files are never touched.

**Applied in the spec:** R-DEB-021. Code: [housekeeping.go](../../../internal/formatdata/deb/housekeeping.go), [refresh_remote.go](../../../internal/formatdata/deb/refresh_remote.go).

### Q-DEB-85 · A remote repository's cache owns no row of the local class: the commit hook does nothing for a fetched file

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `OnCommit` returns nil for a repository of the remote class (chosen) | The rows of a cache are `deb_remote_entries` | A fetched file is not refused as a raw deploy; the cache needs no version row for its serving | The package screens of a remote have no rows of the engine's own until R-DEB-030 reads the parsed rows |
| (b) Create package and version rows as npm does | Package screens work at once | Uniform with npm | The Debian identity of a file is a path and an architecture; the version rows belong to the screens (R-DEB-030) and are not needed to serve |
| (c) Refuse | As the hook did for a raw deploy | Unchanged | Every fill would answer 409 |

**Choice:** (a). **Revised on 2026-11-19** ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-330, W-24): the fill of a pool
file now writes the generic package and version rows of option (b), named by the parsed index row of its path, so that a Debian remote lists
what was fetched through it as every format's remote does (R-API-081); it still writes no row of the local class (`deb_binaries`, the
coordinates, the suites), and a file no parsed index lists gets no row. **Revised again on 2026-11-25** (R-DEB-037,
[Q-DEB-135](#q-deb-135--a-package-file-a-remote-cached-is-described-by-a-job-that-reads-its-control-archive)): a cached file has its row of
`deb_binaries`, written by the job the fill queues, so that its version is described as a local one; it still has no coordinates and no
suite, and nothing builds an index of a remote. **Revised on 2026-11-30** (R-DEB-036): the rows are named by the file's own control
data, which the fill reads, so a file no parsed index lists has them too; only a file whose control data Quader refuses is named by its
index row, and has none without one.

**Rationale:** The hook ran for fills before this class existed and answered 409 to a raw deploy; the fill is not a deploy.

**Applied in the spec:** R-DEB-001. Code: [hooks.go](../../../internal/formats/deb/hooks.go) `OnCommit`, `commitFill`.

### Q-DEB-86 · A failed verification is counted and written as the security event where a client meets it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `PrepareFill` tags its error with the label of the failure; the handler counts it and asks the data port for the event, which writes it at most once an hour per repository and directory in this replica (chosen) | `PrepareFill` has no host | The failure is counted where it is seen | A job's failure is logged and not counted; two replicas may each write the event once an hour |
| (b) A process-wide counter in the format | Counts everything | Complete | The format keeps no state outside its replica value (R-ARCH-032) |
| (c) Return the failure to the engine for counting | One place | Complete | The engine knows no Debian reasons |

**Choice:** (a). **Revised on 2026-12-03** ([Q-DEB-146](#q-deb-146--a-failed-verification-is-counted-wherever-it-is-met-and-its-event-is-claimed-once-an-hour-for-the-cluster)):
the jobs count too, and the hour is claimed for the cluster.

**Rationale:** The label is the reason of `openpgp.Reason`; it never carries key material.

**Applied in the spec:** R-DEB-020. Code: [release.go](../../../internal/formats/deb/release/release.go) `SignatureReason`, [remote_audit.go](../../../internal/formatdata/deb/remote_audit.go).

### Q-DEB-87 · The fingerprints of `deb.upstreamKeys` are derived when a document is written and are read-only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The service takes the member out before the schema sees it and derives it from the keys it has just checked (chosen) | A client that writes back what it read is accepted | Always the fingerprints of the stored keys | The stored document holds a derived value |
| (b) Compute on every read | Nothing stored | No stale value | Every reader of the document parses the keys; the key list of a remote is a document member (R-DEB-020) |
| (c) Reject a document that carries it | Strict | No hidden rewrite | A client could not write back what it read |

**Choice:** (a).

**Rationale:** The keys are checked on save (R-DEB-020), so the fingerprints cost nothing more at that point.

**Applied in the spec:** R-DEB-020. Code: [validate_deb.go](../../../internal/repository/validate_deb.go).

### Q-DEB-88 · The conformance kit holds a Rewrite that is the identity to the identity

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A fixture that names the reason `Rewrite` is the identity needs no download links and the kit checks that every document comes back unchanged (chosen) | Check 4 stays for the formats that rewrite | A format cannot skip the check unnoticed: the reason is in the fixture | One more fixture field |
| (b) Skip check 4 | No kit change | Nothing to build | The kit refuses a skip for a format with a remote adapter |
| (c) Invent a link in the fixture | No kit change | The check runs | It proves nothing: the document of an archive has no link to the upstream |

**Choice:** (a).

**Rationale:** An APT archive's documents hold no address of the upstream; Quader must not change a byte of a signed release.

**Applied in the spec:** R-ARCH-010. Code: [checks.go](../../../internal/formats/formattest/checks.go) `rewriteIdentity`.

### Q-DEB-89 · A key that expired after it was saved stays in the set and is judged when it is used

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Saving checks validity (`ParseArchiveKeys`: one valid key at least, Q-RPM-1870); verifying reads the set without it and judges each key by the time of the signature and by now (chosen) | An expired key does not break the verification by the others | R-DEB-020: a key left in the set after it expired cannot sign a backdated release | A stored set can hold a certificate that is no longer valid |
| (b) Judge the set as a save does every time | One function | Simple | A set whose last key expired would no longer read at all |
| (c) Drop an expired key from the set | Clean | No dead key | It rewrites an operator's document |

**Choice:** (a).

**Rationale:** The key library already judges validity at signature time and now (Q-DEB-35).

**Applied in the spec:** R-DEB-020. Code: [archive.go](../../../internal/openpgp/archive.go) `ParseStoredArchiveKeys`.

### Q-DEB-90 · A Sources index is parsed when a job asks for it; the fill of a Packages index enqueues its parse

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the remote class (T-17 WP6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `OnFill` of a plain `Packages` index enqueues its parse; a new release enqueues the parse of every index of the directory that has rows (Sources included); the first parse of a `Sources` index is enqueued by the mirror that asks for sources (chosen) | Packages rows exist after the first `apt-get update` | Sources are parsed only for a mirror with `sources: true` | The mirror work package enqueues the first Sources parse |
| (b) Parse every index a release lists | Complete | Everything is known | Contents and Translation indexes are not parsed (R-DEB-023); a Sources index is rows for a mirror only |
| (c) Parse at the first request for a package | Lazy | Nothing unused | The gate needs the digest at the first request |

**Choice:** (a).

**Rationale:** The parse job reads any `Packages` or `Sources` path (`ParseArgs.Path`), so the mirror adds no code.

**Applied in the spec:** R-DEB-023. Code: [remote_parse.go](../../../internal/formatdata/deb/remote_parse.go).
### Q-DEB-100 · The signing keys and the index state are two lazy tabs of a local or virtual repository's edit form

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the
Debian screens (T-17 WP11).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two tabs, **Signing keys** and **Index**, of the repository's edit form, for the classes local and virtual, created when the tab is opened (chosen) | The panels read their own endpoints; the form's save does not touch them; key changes act at once, each behind its own confirmation where it erases something | The edit form is where an operator looks for a repository's configuration; a read happens only when someone looks; the key operations are not part of the document, so they must not wait for "Save changes" | Two more tabs for one format |
| (b) One "Debian" tab holding settings, keys and index | One place | Fewer tabs | The settings are written by the form's save and the keys by their own calls in the same tab: a reader cannot tell which button belongs to which |
| (c) A screen of its own below the repository | A route per panel | Deep links | A second place to find a repository's configuration; the tabs of the form already carry links |

**Choice:** (a). The key changes are offered to the principals who may edit the repository (`repositories:write-config` or Owner of the
project, the rule of "Save changes") and to those who hold `manage` on it (a permission check of the page); the server enforces `manage`
on every call and answers 403 otherwise, so the UI only decides what to offer. A holder of `manage` who may not read the configuration
finds both sections under the facts of the repository's consumer view, by the same check (*added on 2026-12-03*, R-UI-087; H-766 closed).
The promotion, the removal of the next key and the confirmation of a retirement ask first and say what they erase (the private key) and
what a client that never replaced its key file then sees; generating a next key and reinstating a withheld key ask nothing, because
neither erases anything. The list is read again after every call, also after a refusal: the server's state is what the page shows. An
imported secret key and its passphrase live in two form fields, are sent once and are cleared from the form after the answer, whatever
it was ([H-765](../../security/repository-signing-keys.md#h-765--an-imported-secret-key-passes-through-the-operators-browser)).

**Rationale:** the screen follows the mechanism: a document setting is saved, a key operation is an act with consequences for the
clients. The development agent revisits this when an operator needs the panels without the permission to edit the document, or when a
deep link to the key list is asked for.

**Applied in the spec:** R-DEB-030 (the repository screen bullet), R-UI-021 in [api-and-ui.md](../api-and-ui.md).

### Q-DEB-101 · A remote repository shows the fingerprints of its upstream keys read-only, and has no key or index tab

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format tab shows the fingerprints as a read-only list with copy buttons under the editable `upstreamKeys`; no Signing keys or Index tab for a remote (chosen) | The server-computed fingerprints are the only copy of what the pasted block holds | An operator compares the fingerprints with the archive's published ones before trusting the block (R-DEB-020); a remote has no keys of its own (`GET …/deb/signing-keys` answers 400 `not_applicable`) and builds no index | A remote's cached releases are not visible as suites on this screen |
| (b) Show the fingerprints inside the key panel for every class | One panel | Fewer components | The panel would answer 400 for a remote |
| (c) Leave the fingerprints to the API | No UI | Less code | The one fact an operator needs to verify the paste is not on the screen |

**Choice:** (a). The list follows the saved document: it is not recomputed from the text being typed, and a save never writes it back (the
member is read-only; the form's patch carries only what changed). Since
[Q-UI-2064](../api-and-ui.md#q-ui-2064--a-debian-remotes-upstream-keys-are-shown-as-keys-the-armored-block-only-replaced) the list is
`upstreamKeyList`, each key named by its user ID and creation date with its fingerprint behind a button, and the armored block is
replaced through **Replace the keys** instead of edited in place.

**Rationale:** R-DEB-020 gives the fingerprints for exactly this comparison. Since
[Q-DEB-30090](#q-deb-30090--a-debian-remote-names-the-suites-it-holds-with-the-end-of-life-of-their-releases) a remote has the section
**Indexes** with the suites it holds.

**Applied in the spec:** R-DEB-030.

### Q-DEB-102 · The index panel reads again while a suite waits for its build, and says why a build failed in words

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A plain read, repeated every 3 s while any suite is `pending`, ended when none is or the tab is left; the reason of a `failed` suite in a sentence per code (chosen) | `GET …/deb/index` without `waitFor`; `no_signing_key`, `member_unverified`, `member_expired`, `member_rollback`, `deb_members_unreadable` have sentences, another code is shown as it is | A person watching an upload's build sees it finish; no request is held open; the member codes of a virtual repository (R-DEB-029) are readable | A pending suite costs one read every 3 s while the tab is open |
| (b) The long wait (`waitFor`) | One held request per suite | Fewer requests | The wait is for a client that knows a `changeSeq`; the page does not (it would invent the numbers it waits for) |
| (c) A single read when the tab opens | No polling | Simplest | A suite that is `pending` stays so on the screen until the operator reloads |

**Choice:** (a). The panel also offers **Rebuild all indexes** (R-DEB-014, `POST …/reindex`): it asks first (what is rebuilt, and that
clients keep reading the published indexes meanwhile), shows the queued job with a link to the jobs list, and shows a `409 reindex_running`
as the sentence "already queued or running", not as an error.

**Rationale:** the endpoint exists to let a caller wait; a screen that has no `changeSeq` to wait for reads. The development agent
revisits this when the screen is reached from an upload (then it knows the `changeSeq`).

**Applied in the spec:** R-DEB-014 is unchanged; the panel is described under R-DEB-030.

### Q-DEB-103 · The version's architectures, coordinates and control fields are one block of the Metadata tab

**Revisited on 2026-11-18** (the owner's walk of 2026-11-18, W-7): the block is in the tab **Details** of the version's page ([api-and-ui.md](../api-and-ui.md) R-UI-111, Q-UI-458).

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A "Package details" block of the Metadata tab: architectures, suites and components (`stable/main`), maintainer, section, priority, installed size (KiB), depends, source package (chosen) | Read from `metadata` as R-DEB-030 lists it; a field the version lacks is not shown; `homepage` joins the Links block of the tab | The place where the other formats show their facts (Q-UI-177); the same tab ids | Dependencies are one line of text, as the control field writes them, not a list of links |
| (b) A tab of its own for coordinates | A tab per concept | Visible | A tab that exists for one format |

**Choice:** (a), with the values shown as the server sends them (the page does not parse `Depends`).

**Rationale:** the control field is the package's own statement; a parsed list of links would claim a resolution Quader does not do for
this format. The development agent revisits this when the search of control fields is built (Deferred: PKG-DEB-010).

**Applied in the spec:** R-DEB-030.

### Q-DEB-104 · The setup dialog renders the default suite; a suite field is not built

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The dialog offers the client `apt`, renders the snippets the API sends and explains them; the suite is the template's default `stable`, the operator edits the `Suites:` line (chosen) | The UI sends no `scope`; the `-scoped` ids the API can send for a suite are explained too | Same as every format: the dialog has no variant input for any client (Q-API-235) | A repository whose suites are not `stable` shows a snippet the operator must correct |
| (b) A suite field in the dialog that sends `scope` | The snippets name the chosen suite | Correct for the reader's suite | A new control for one format; the dialog's scope handling does not exist for npm either; the suites come from the index state, which a reader of the setup may not read |

**Choice:** (a). The ids of the `apt` client are `apt.configure.shell`, `apt.configure.list`, `apt.install` and `apt.publish.curl`, and
the `-scoped` form of the two configure ids; each has an explanation, and `snippet-ids.fixture.ts` lists them (the test that renders
every format with a scope now includes Debian).

**Rationale:** R-UI-016 asks for the clients of a format; the suite variant is the API's, and a picker is a feature of the dialog, not of
the format. The development agent revisits this when the dialog offers a variant for any client.

**Applied in the spec:** R-DEB-029 is unchanged; `internal/api/v1/setup_snippet_ids_test.go` lists `deb` among the formats of the fixture.

### Q-DEB-91 · The index step of a pass runs in its first page, through the data port, and the names and plans read the rows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the Debian mirror (T-17 WP7).
**Amended** on 2026-12-21 (package DEB-RESUME): the step runs before the first page, index by index, and the packages of the indexes read
are stored meanwhile ([Q-DEB-182](#q-deb-182--a-pass-lists-its-indexes-then-reads-them-one-by-one-while-the-packages-of-the-ones-read-are-stored)); that
the pass parses through the data port and that names and plans read the rows stands.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The first page of a pass calls `MirrorStore.MirrorSync`, which fetches the release of each suite through the pass's upstream, keeps the index files of the scope and parses the Packages and Sources indexes into the rows of R-DEB-023 in the pass; every page then reads the names, and every plan the files, from those rows (chosen) | The pass sees its own rows at once; no wait for the queue; the fill hooks and the gate are the pull-through's | One code path for the parse (`RemoteJobs.parseIndex`); a pass resumed on another worker finds the rows | A pass parsed the indexes of its suites before its first name (answered by Q-DEB-182) |
| (b) Enqueue the parse jobs and wait for them | The job does it | Existing job | The pass has to poll rows another process writes, and a job that fails stalls the pass without an error of its own |
| (c) Parse in the lister from memory | No rows | No tables | The plan of a name runs up to the pass's window at once and could not share the parse; the gate needs the rows for the digests anyway |

**Choice:** (a).

**Rationale:** The gate that verifies every file of a pass (R-DEB-022) reads the same rows, so they have to exist before the first plan.

**Applied in the spec:** Mirror discovery. Code: [mirror_sync.go](../../../internal/formatdata/deb/mirror_sync.go), [mirror.go](../../../internal/formats/deb/mirror.go).

### Q-DEB-92 · A release with a SHA512 section has its index files kept by that hash as well

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the Debian mirror (T-17 WP7).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `release.Release.SHA512` reads the SHA512 section; the pass keeps each listed variant of an index at `by-hash/SHA256/…` and, when listed, `by-hash/SHA512/…` (chosen) | APT takes the strongest hash a release lists and asks for exactly that path | An `apt-get update` with the upstream gone works for APT 2.4 and 3.0 | Two copies of one file in the store (the blob is shared by digest, only the item differs) |
| (b) SHA256 only | Simpler | What R-DEB-021 names | Found by hand: APT asked for the SHA512 path of the stub, got 503 offline and fell back to plain paths that were not stored |
| (c) Store the plain path as well | The client's fallback works | One more way | A plain path is a metadata entry the pass would have to keep in step with the release |

**Choice:** (a).

**Rationale:** The remote's `by-hash` route already serves SHA512 as content with the digest of its path.

**Applied in the spec:** Mirror discovery, R-DEB-021. Code: [release.go](../../../internal/formats/deb/release/release.go), [mirror_sync.go](../../../internal/formatdata/deb/mirror_sync.go) `fetchVariant`.

### Q-DEB-93 · A pass lists the names of the suites whose stored release a key verifies; expiry is judged when the pass begins

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the Debian mirror (T-17 WP7).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The index step judges each release (signature, suite, `Valid-Until`) and notes `release_unverified` or `release_expired`; the names and the plans read only suites whose stored release has `verified_by` (chosen) | A suite whose keys were removed stops being listed at once | No upstream read per plan | A release that expires in the middle of a pass is still planned from its rows ([H-744](../../security/deb-mirror.md#h-744--a-release-that-expires-during-a-pass-is-still-planned)) |
| (b) Judge at every call | Exact | No window | The plan of a name runs thousands of times per pass; each would read and verify every release |
| (c) Keep the judgement in the cursor | No window | Stateless | The cursor is 4 KiB and the engine stores it; a plan has none |

**Choice:** (a).

**Rationale:** The plan of a name has the upstream and a name, nothing of the page.

**Applied in the spec:** R-DEB-024, Q-DEB-32. Code: [mirror_store.go](../../../internal/formatdata/deb/mirror_store.go) `scopeKeys`.

### Q-DEB-94 · The notes of the index step travel in the note of the first page

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the Debian mirror (T-17 WP7).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `suite_unavailable: <suite>`, `release_unverified: <suite>`, `release_expired: <suite>` and `index_unlisted: <path>` are joined in `Page.Note` (chosen) | The only channel the contract has for words | Shown with the status: a page with a note sets `Truncated`, so the pass reads as one whose discovery did not see everything | A pass with a missing suite reads as incomplete |
| (b) An error | Seen | Loud | A suite the upstream does not have is no failure of the pass (R-DEB-024) |
| (c) A table of notes | Complete | Queryable | A new table for a word per suite |

**Choice:** (a).

**Rationale:** The spec asks for the notes (Mirror discovery); the contract carries them in the page.

**Applied in the spec:** Mirror discovery. Code: [mirror.go](../../../internal/formats/deb/mirror.go).

### Q-DEB-95 · A mirror asks for a suite's indexes in the variants the release lists, not the ones the format prefers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Added with the Debian mirror (T-17 WP7).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each listed variant of a Packages, Sources and Translation file of the scope is fetched (by hash or at its plain path); a variant the upstream answers 404 for is skipped; the parse reads the preferred one (chosen) | A client takes any variant its APT prefers (xz, gz, plain), offline | Matches R-DEB-024 | Two to six downloads per index instead of one |
| (b) Only the preferred variant | One download | Cheap | A client whose APT prefers another compression fails offline |
| (c) The compressions APT 3.0 prefers | Fewer downloads | Cheap | APT 2.4 and tools with another order would fail; the preference is the client's |

**Choice:** (a).

**Rationale:** Index files are small next to the package files a mirror keeps.

**Applied in the spec:** Mirror discovery. Code: [mirror_sync.go](../../../internal/formatdata/deb/mirror_sync.go) `mirrorIndexes`.

### Q-DEB-105 · The client images add curl from their own archive; apt and the verifiers are held at the pin

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The pinned image plus `curl` installed from the image's own archive without an exact version, after `apt`, `gpgv` and `sqv` are put on hold (chosen) | `apt-mark hold` first, then `apt-get install curl`; a dependency of curl that would upgrade a held package fails the build | The clients under test stay what the digest says; curl, which only uploads and fetches a key, needs no pin of its own; no pin that a superseded archive version turns into a red build | The curl version and its libraries are those of the archive on the day the image is built |
| (b) Exact apt versions of curl for each of the four images in `tools/versions.env` | Four more pins, as the npm clients image pins curl and jq | Reproducible down to curl | Four pins that a superseded package breaks without any change of the clients; curl is not under test |
| (c) The test uploads and fetches the key itself, the pod has no curl | The publish snippet and the configure snippet are not run in the pod | No second tool in the image | The snippets are the user's path (Q-DEB-27); R-DEB-006 and R-DEB-035 name `curl` as the uploader |
| (d) A static curl binary copied from another pinned image | One more image pin, no apt install | Image untouched but for one file | A third-party static build to trust and keep pinned for a helper |

**Choice:** (a). `test/e2e/aptclients/Dockerfile` holds the packages before it installs curl.

**Rationale:** The rows prove what APT and its verifier do; curl is the transport of two snippet lines. The hold turns the one way curl could change the client into a failed image build. The development agent revisits this when a tested curl behaviour appears in a row.

**Applied in the spec:** R-DEB-035 names the images as the clients; the test plan page ([developer/e2e.md](../../developer/e2e.md#the-apt-clients)) says what the images add.

### Q-DEB-106 · The APT client pods run as root in a namespace of Pod Security level baseline

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A namespace `quader-e2e-apt` of the level `baseline`, pods as root without a privileged container (chosen) | `apt-get install` runs as root; the level refuses privileged containers, host paths and extra capabilities | The least level that lets APT install packages; the OCI clients' privileged namespace is not widened | A third namespace beside `quader` and `quader-e2e-clients` |
| (b) The namespace `quader-e2e-clients` (level `privileged`) of the OCI clients | One namespace for all client pods | Nothing new to create | The OCI clients' teardown deletes the namespace and the APT pods with it; the Debian clients would run at a level they do not need |
| (c) The namespace `quader` (level `restricted`) | No new namespace | none | `restricted` refuses root, which `apt-get install` needs |

**Choice:** (a).

**Rationale:** APT drops to the user `_apt` for downloads and writes below `/usr` and `/var` as root: root without any other privilege is the whole need. The development agent revisits this when the Debian clients need a capability the level refuses.

**Applied in the spec:** none; [deploy/dev/apt-clients.yaml](../../../deploy/dev/apt-clients.yaml) carries the level.

### Q-DEB-107 · The rotation table runs one client per cell, in turn

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One client pod per image; for each cell the test replaces the keyring file and clears the lists, then runs `apt-get update --error-on=any` (chosen) | The cells of the table run in turn on the same client | Three pods per image would be nine more pods for what a file replacement shows; the lists are the only state APT keeps between runs, and clearing them gives every cell a client that has fetched nothing | The three clients of R-DEB-017's acceptance criterion are one client three times |
| (b) Three client containers per image, as the criterion says | Each holds one keyring from the start | Three clients that exist at the same time | Nine pods; a source that two clients read from the same URI is the same file for APT, and the three would share their `/etc/apt` only if they shared a pod |

**Choice:** (a). The "old key only" client is the first cell, "both keys" the second, "new key only" the third, at each of the three points of the table (before the next key, while both sign, after the promotion).

**Rationale:** The table describes what a client with a given keyring file sees; the client holds nothing else. The development agent revisits this when a row needs two clients to fetch at the same moment.

**Applied in the spec:** R-DEB-017's e2e criterion names the cells per client; the line "two client containers per image … and a third" now says one client whose keyring file and lists are replaced per cell (Q-DEB-107).

### Q-DEB-108 · The pins of the four images are in tools/versions.env

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `E2E_APTCLIENTS_DEBIAN13_IMAGE`, `…_DEBIAN12_IMAGE`, `…_UBUNTU2404_IMAGE`, `…_UBUNTU2204_IMAGE` in `tools/versions.env`, each the digest of the multi-architecture index of its tag; Renovate moves the digest only (chosen) | The place every other image pin has; `make versions-check` compares the four tags | One place, read by the Makefile, the shell scripts and the tests; the arm64 laptop and the amd64 runner run one release | none |
| (b) Pins in the Makefile, as R-DEB-035 first said | Variables of the Makefile | The text of the criterion | The Makefile reads `tools/versions.env` for every other tool (one version of every tool) |

**Choice:** (a). The tag never moves (the clients are four releases): a rule of `renovate.json` disables major, minor and patch updates of the Debian and Ubuntu pins, and `check-pins.mjs` fails a tag that left its release.

**Rationale:** One pin in one file. The development agent revisits this if a fifth release becomes a client.

**Applied in the spec:** R-DEB-035 says `tools/versions.env`.

### Q-DEB-109 · The mirror and virtual rows were written before their classes and switched on when the classes landed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `TestDebMirror` and `TestDebVirtual` written against this page, skipped with the reason while `debMirrorBuilt` and `debVirtualBuilt` were false, switched on by the change that found them green (chosen) | A one-line switch each | The rows were reviewed with the rest and cost one edit | Rows that had not run when written |
| (b) Nothing until the classes land | The rows are written later | No code that has not run | The set `deb` would have passed without them |

**Choice:** (a). Both rows are on and green; the switches are `true` in `test/e2e/deb_mirror_test.go` and `test/e2e/deb_virtual_test.go`. The first run of the virtual row found that the merged architecture index did not carry the stub's `all` packages (the stub keeps them in `binary-all` only; the real archives list them in both); [Q-DEB-110](#q-deb-110--the-merged-index-of-an-architecture-lists-the-architecture-all-packages-of-the-members) changed the product.

**Rationale:** The classes were built while WP10 was; the first run on kind after each landed decided what had to change in the row.

**Applied in the spec:** none.

### Q-DEB-110 · The merged index of an architecture lists the architecture all packages of the members

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: F-118. The merge of a virtual repository read, for `main/binary-amd64/Packages`, only the members' `main/binary-amd64/Packages`. The archives of Debian and Ubuntu list their `all` packages in every architecture index and in `binary-all`, so nothing was lost through them; an upstream that keeps them in `binary-all` only (the test archive does) lost them from the merged architecture index. Reproduced on 2026-11-09 (`TestR_DEB_025_ThePackagesOfArchitectureAllOfARemoteMemberAreInEveryArchitectureIndex`): `quader-config`, an `all` package of the stub, was in the merged `binary-all` and missing from the merged `binary-amd64`. The merged `Release` lists `binary-all` among its hashed files and does not list `all` under `Architectures`, as a local repository's does not.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each member's `binary-all` is also read into the index of every architecture, after the member's own index of that architecture (chosen) | The merge of `binary-<arch>` walks two sources per member; the kept set drops a package both list | The merged repository looks like a local one and like Debian's own archives; no assumption about how an APT version treats `binary-all`; equal inputs still give equal bytes and an upstream that lists `all` in both gives the bytes it gave before | The `all` packages are in every architecture index (as in a local repository) |
| (b) Publish only `binary-all` and rely on the client | The merged `binary-all` is the only home of `all` packages | Smallest indexes | The client's behaviour depends on its APT version and on the `Architectures` field of the `Release`; the e2e row of the virtual repository showed a client that did not install the `all` dependencies |
| (c) State `No-Support-for-Architecture-all` in the merged `Release` and list `all` in every architecture index | The field tells APT not to fetch `binary-all` | Clients fetch one index less | A second statement of the same fact; the merged `binary-all` would still have to be served for clients that read it, and the local repository would have to change too |

**Choice:** (a). In `virtualSuite` ([virtual_build.go](../../../internal/formatdata/deb/virtual_build.go)) the sources of an index of an architecture other than `all` are the member's `binary-<arch>` and then its `binary-all`; the index of `all` stays the member's `binary-all`.

**Rationale:** A virtual repository is meant to be indistinguishable from a repository that holds the files itself, and a local repository already lists `all` in both places (R-DEB-009). The cost is the second read of the member's `binary-all` per architecture, which is a stored document read as a stream. The development agent would revisit it if an upstream lists a different set in `binary-all` than in its architecture indexes for the same package and version (the first one read would win, the architecture index of the member).

**Applied in the spec:** R-DEB-025 (what it serves, architecture `all`). Code: `virtualSuite` in [virtual_build.go](../../../internal/formatdata/deb/virtual_build.go). Test: `TestR_DEB_025_ThePackagesOfArchitectureAllOfARemoteMemberAreInEveryArchitectureIndex` ([merge_test.go](../../../test/integration/debvirtual/merge_test.go)), and the row `TestDebVirtual` ([deb_virtual_test.go](../../../test/e2e/deb_virtual_test.go)).

### Q-DEB-111 · A test that waits for a failed virtual build waits for the build job, not for a period

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `TestR_DEB_025_AReleaseNoCurrentKeyVerifiesIsNotMerged` failed in Test and Release 42894886354 (shard c): "the suite to fail with member_unverified did not happen within 1m30s", 106 s against 16 s locally. The test changes the remote member's `deb.upstreamKeys`; `debRepositoryHook.OnUpdated` enqueues the build of the virtual repository in the same transaction and without delay, so the failed suite is the result of one job the test can name. The test polled the suite's state for 90 s. The log of the run shows the replica's readiness checks for the database, schema and object store timing out for minutes and the task `deb-index-refresh` failing with `closed pool` in that window: the runner stood still, and a poll of fixed length turned a slow build into a failed test. Verified: the build is enqueued by the change and is not waiting for the merge period (the test's `mergedMetadataTtlSeconds` is 3600). What closed the pool of the refresh task is found in [Q-DEB-120](#q-deb-120--the-periodic-refresh-task-runs-the-remote-part-of-its-own-registry-only).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Raise the 90 s | A longer poll | One number | Moves the failure to the next slower runner; a wrong result is found only after the whole period |
| (b) Wait for the build job of the virtual repository that started after the change to end, then assert the suite once (chosen) | `failedWith` takes the database clock at the change (`mark`) and waits for a `deb-index` job with the key `index:<id>` that started after it and ended; the assertion (state `failed`, reason prefix, generation unchanged, the last index still served) is the one of before and runs at once | A slow runner makes the test late and not red; a build that ends with another result fails at once with that result; the bound (5 minutes) is the hang of a job that never ends | Reads the job table of the stack, as other tests of the integration tier do |
| (c) Call `rebuild()` and poll | Trigger the build by hand | Looks explicit | A second build next to the one the change enqueued; the change's own path, which the test is about, is not the one that runs |

**Choice:** (b), in `failedWith` and `buildAfter` ([members_test.go](../../../test/integration/debvirtual/members_test.go)); the rollback test (`member_rollback`) uses the same helper. Revised by [Q-DEB-134](#q-deb-134--a-test-that-waits-for-the-build-a-change-enqueued-waits-for-every-build-enqueued-before-the-change-answered): a build that started between the mark and the change's commit was accepted.

**Rationale:** The event is the end of the job; the state the test asserts is its result. The development agent would revisit the choice if the job's retries (a failed attempt returns it to the queue) were to make a build that failed for another reason look unfinished: the 5-minute bound would then report the hang.

**Applied in the spec:** none (R-DEB-025 is unchanged). Test: `TestR_DEB_025_AReleaseNoCurrentKeyVerifiesIsNotMerged`, `TestR_DEB_025_AReleaseOlderThanTheRecordedDateIsNotMerged`.

### Q-DEB-120 · The periodic refresh task runs the remote part of its own registry only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the task `deb-index-refresh` failed three times with `closed pool` in Test and Release 42894886354 (shard c, `debvirtual`, 20:46:04 to 20:46:11), while the replica of the test was running and no shutdown had begun (its `shutting down` line is at 20:46:47). Verified in the code: `registerDebRemoteRefresh` appended a closure over the App to a process-wide list (`RegisterRefreshHook`) every time an App was built, and `RunRefreshJob` ran the whole list. A process that builds one replica per test, as the integration tests do, therefore ran the part of every replica built before it, on the pools those replicas had closed at their shutdown. Only a test that lasts past a minute boundary meets it, because the task is cron-scheduled every minute: `TestR_DEB_025_AReleaseNoCurrentKeyVerifiesIsNotMerged` took 106 s. In production a process holds one App, so the list held one part; the defect was the shape of the registration, which let a stopped replica's part run. Reproduced on the old code by a test that registers a failing part and then a good one: the task returns the first error.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The part is part of the registry (chosen) | `Handlers` (then `RemoteHandlers`) carries `Refresh`; `RegisterJobs` builds the task's handler from it, the local and virtual parts are plain calls of the bound indexer; `RegisterRefreshHook` and the list are removed | A registry holds its own part; nothing outlives a replica; fewer moving parts than a hook list | The virtual part is no longer registered from an `init` of its file |
| (b) Unregister the hook at the shutdown | `Stop` removes the closure | Keeps the list | Another process-wide mutable list to keep in step with every shutdown path; a replica that fails to start leaves its hook |
| (c) Skip a part whose database is closed | The hook checks the pool | Small | Hides the stale part instead of removing it; the part of a stopped replica would still read the wrong stack's rows if its pools were open |

**Choice:** (a), in [jobs.go](../../../internal/formatdata/deb/jobs.go) and [refresh.go](../../../internal/formatdata/deb/refresh.go); the composition root hands the part over in `debHandlers` ([wire_deb_remote.go](../../../internal/app/wire_deb_remote.go)).

**Rationale:** A value that belongs to one replica must be held by the registry that replica builds, not by a global. The development agent would revisit the choice if a second kind of task part appeared that is not tied to a replica: it would then be a field of the same struct. The bound indexer (`BindIndexer`) is still one per process; a process that runs two replicas at once uses the last one's builder for the index jobs (not a production shape; closed by [Q-DEB-121](#q-deb-121--the-index-builder-is-held-by-the-replica-that-builds-it-not-by-the-process)).

**Applied in the spec:** none (R-DEB-010 and R-DEB-026 are unchanged). Test: `TestR_DEB_010_TheRefreshTaskRunsTheRemotePartOfItsOwnRegistryOnly` ([refresh_test.go](../../../internal/formatdata/deb/refresh_test.go)).

### Q-DEB-121 · The index builder is held by the replica that builds it, not by the process

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: [Q-DEB-120](#q-deb-120--the-periodic-refresh-task-runs-the-remote-part-of-its-own-registry-only) moved the remote part of the refresh task into the registry
and left `BindIndexer` and `Bound()`, one atomic pointer per process, which the composition root set on every replica that claims jobs (finding F-125). Verified in the code: a process
that starts two replicas, as the integration tests do (`deblocal` starts up to three of them), ran the jobs `deb-index` and the local and virtual parts of
`deb-index-refresh` of both on the builder of the replica started last, with its pools, publication port and fault injection. Not live in production,
where a process holds one replica.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The builder travels in the registry's handlers (chosen) | `Handlers.Indexer` (a getter, because the replica builds the builder after the registry) is read by `classHandler` and `runRefresh`; the App keeps its builder in a `late` value and gives it to tests as `App.DebIndexer()`; the process-wide pointer, `BindIndexer`, `Bound()` and the exported `RunIndexJob` are removed | The way Q-DEB-120 did it for the remote part: nothing outlives a replica, and a test addresses the builder of the replica it started | The tests that injected a fault through `debdata.Bound()` name their replica |
| (b) A map from replica to builder in the package | `BindIndexer(name, x)` | Keeps the call shape | Another process-wide list that has to follow every shutdown |
| (c) Leave it, document the limit | The pointer stays | No change | Two replicas in a process stay unequal, and a stopped replica's builder is what the next test's jobs run on |

**Choice:** (a), in [jobs.go](../../../internal/formatdata/deb/jobs.go) (`Handlers`, `RegisterJobs`, `classHandler`), [build.go](../../../internal/formatdata/deb/build.go) (`runIndexJob`),
[refresh.go](../../../internal/formatdata/deb/refresh.go) (`runRefresh`) and the composition root ([wire_deb_index.go](../../../internal/app/wire_deb_index.go),
[wire_deb_remote.go](../../../internal/app/wire_deb_remote.go)). `RemoteHandlers` is renamed `Handlers`: it holds more than the remote class's now.

**Rationale:** The same rule as Q-DEB-120: what belongs to one replica is held by the registry that replica builds. The development agent would revisit the choice if a replica
came to build two indexers (one per queue, say), which would then be two fields of the same struct.

**Applied in the spec:** none (R-DEB-010 is unchanged). Tests: `TestR_DEB_010_TheIndexJobRunsTheBuilderOfItsOwnRegistry` and
`TestR_DEB_010_AnIndexJobOfARegistryWithoutABuilderFailsPermanently` ([indexer_binding_test.go](../../../internal/formatdata/deb/indexer_binding_test.go)),
`TestR_DEB_010_EveryReplicaHasItsOwnIndexBuilder` ([replicas_test.go](../../../test/integration/deblocal/replicas_test.go)).

### Q-DEB-122 · A HEAD of a package file is the one probe of APT

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That a request
naming exactly one version without fetching it starts its download is the owner's (2026-11-19, W-25,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065).

Context: APT reads `InRelease` and the indexes of whole components, which name every package of a suite, and then fetches the package
files it needs. The one request that names exactly one version's file of one architecture without fetching it is a `HEAD` of that file.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A `HEAD` of a package file, in the pool or of a flat repository; the content is that file, the whole of its version for its architecture (chosen) | The owner's rule where the protocol has a request for it | Holds the rule for every format; a tool that checks a file finds it stored | APT itself never sends it: the rule fires for tools, not for `apt-get` |
| (b) The indexes too | Downloads what an index names | — | An index names a whole component, which the owner's rule excludes |

**Choice:** (a). A by-hash file names no package and is none. **Applied in the spec:** R-REPO-065. Code: `serveContent` in
[handlers_remote.go](../../../internal/formats/deb/handlers_remote.go). Through a virtual repository a `HEAD` of a package file by its own
path is the probe of the member that serves it, and by the member path of the merged index (`deb.members.get`, a probe of its own) the
probe of that member ([repositories-and-proxy.md](../repositories-and-proxy.md#q-repo-367--a-probe-through-a-virtual-repository-starts-the-download-at-the-member-that-serves-it) Q-REPO-367): `handleVirtualPool` and `handleMember` in
[handlers_virtual.go](../../../internal/formats/deb/handlers_virtual.go). Tests: `TestR_REPO_065_WhatAProbeOfAnAPTArchiveIs`,
`TestR_REPO_065_WhatAProbeOfAnAPTArchiveIsThroughAVirtualRepository` in [probe_test.go](../../../internal/formats/deb/probe_test.go).

### Q-DEB-133 · A release is recorded under the keys its recording transaction reads

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `TestR_DEB_025_AReleaseNoCurrentKeyVerifiesIsNotMerged` failed three times (Test and Release 44632375471 and 44715970992
on 2026-11-20, 45140417183 on 2026-11-23): after the change of the member's keys from [A] to [B] the virtual repository's build
merged the member's release and left the suite `current`. The logs of the second and third run show a fetch of the member's
`InRelease` answered 200 and stored within milliseconds of the change (next to the re-verification the change enqueued), and the
build's request for it was conditional and answered 304, and a conditional request is sent only for a copy that counts as verified. Reproduced on the old code, deterministically: the stub held the answer of `InRelease` for two
seconds, the keys changed while it was open, and the fill stored the release signed by A alone with `verified_by` A and answered the
client 200. The cause: `PrepareFill` verifies against the keys of the repository as the request read them when it began, and `OnFill`
recorded that signer in a transaction that committed after the change had cleared `verified_by`. The remote's re-verification job
(`RecordVerified`) had the same window between reading the keys and recording.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The recording transaction reads `deb.upstreamKeys` under a share lock of the repository's row; the fill checks the document again when they differ from the keys it was checked against, and a re-verification records nothing when its signer left the set (chosen) | The record follows the committed keys | A change that has not committed is waited for, one that starts later waits for the record and clears it; a release co-signed by a key that stays is recorded with that key; no change to the engine | One more read of the repository's row per stored release document, and a share lock held for the rest of the fill's transaction |
| (b) Clear `verified_by` again after the commit of the change | A second pass | Small | A fill that commits after the second pass is the same defect, later |
| (c) Hold every fill of the repository while its keys change | A lock across the upstream request | Exact | Holds a lock across the network; a slow upstream stalls the change |

**Choice:** (a), in `OnFill` ([remote.go](../../../internal/formats/deb/remote.go)) with `checkRelease`, the port's `UpstreamNow` and
`RecordVerified` ([remote_store.go](../../../internal/formatdata/deb/remote_store.go)), the statement `DebRemoteUpstreamShared`.

**Rationale:** trust is a property of the bytes and the key set that is committed when the trust is recorded, not of the set a request
saw when it began. The order of the locks is the change's: the repository's row first, then the release rows, so the two cannot wait
on each other. The development agent would revisit the share lock if fills of release documents became frequent enough for the
activity flush's update of the same row to stall them.

**Applied in the spec:** R-DEB-020. Tests: `TestR_DEB_020_AFillIsRecordedUnderTheKeysItsTransactionReads`
([remote_keychange_test.go](../../../internal/formats/deb/remote_keychange_test.go), unit), `TestR_DEB_020_ASignerHoldsWhileItsKeyIsInTheSet`
([remote_store_keys_test.go](../../../internal/formatdata/deb/remote_store_keys_test.go), unit), the step "a fetch that spans the
change" of `TestR_DEB_020_AReleaseNoKeyOfTheNewSetVerifiesIsFetchedAgainWithoutValidators`
([keys_test.go](../../../test/integration/debremote/keys_test.go), integration).

### Q-DEB-134 · A test that waits for the build a change enqueued waits for every build enqueued before the change answered

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Revises
the wait of [Q-DEB-111](#q-deb-111--a-test-that-waits-for-a-failed-virtual-build-waits-for-the-build-job-not-for-a-period).

Context: the wait of Q-DEB-111 took the database clock before the change and accepted the first build that started after it and
ended. A build that waited under the repository's key and started between that mark and the commit of the change read the state
before the change; the wait accepted it while the change's own build still ran. Read in the code of the queue: a change enqueues the
build in its transaction, as a new job or by moving the build that waits under the key to now (Q-ARCH-384), so the build that answers a
change can be a job created before the change, and a mark on `created_at` alone misses it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Take the mark after the change answered and wait until no build of the repository created before it is queued or running (chosen) | Every build that could hold a state before the change has ended, the change's own last | Holds for a new job and a moved one; a failure prints every build with its times | Also waits for an unrelated build that was queued before the change |
| (b) Wait for a build created after a mark taken before the change | The change's new job | Simple | Waits for ever when the change moved a waiting build |
| (c) Keep the first build that started after the mark | Q-DEB-111 | — | Accepts a build that read the state before the change |

**Choice:** (a), `buildsEnded` and `builds` in [members_test.go](../../../test/integration/debvirtual/members_test.go), used by
`failedWith` for `member_unverified` and `member_rollback`. The waits for a new generation (`published` with a generation above one
read before the change) are not of this kind: a build that read the state before the change finds its inputs unchanged and publishes no
generation (Q-DEB-65).

**Rationale:** the event is the end of every build that may still decide the state; the change's own is the last of them. The development
agent would revisit the choice if a test's repository had a build queued with a long delay that the change does not move.

**Applied in the spec:** none. Tests: `TestR_DEB_025_AReleaseNoCurrentKeyVerifiesIsNotMerged`,
`TestR_DEB_025_AReleaseOlderThanTheRecordedDateIsNotMerged`.

### Q-DEB-135 · A package file a remote cached is described by a job that reads its control archive

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Found by W-30
(G1) on 2026-11-25 and reproduced on the integration stack: a package file fetched through a remote was listed (Q-REPO-330), and its
version answered no control field within 30 seconds, because the fill wrote no row of `deb_binaries` (Q-DEB-85). W-30's plan had the
commit write the row from the parsed index row; that row holds the package, the version, the architecture, the path, the digest, the size,
`Provides` and the short description, not the paragraph.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The commit writes the row from the parsed index row (`deb_remote_entries`) | W-30's plan | No read of the file | The row holds no `Depends`, `Maintainer`, `Section` or long description: the version would stay undescribed |
| (b) The parse stores every paragraph of an index (R-DEB-023) | The paragraph is at hand at the commit | No read of the file | Every paragraph of every index a remote parses, for the few files clients fetch: tens of megabytes per architecture and suite of a full archive |
| (c) A fill hook reads the `.deb` before it is stored | The pattern of NuGet's `.nupkg` | The row exists with the commit | The engine holds every byte of a package file with a hook until the whole of it is fetched; apt waits for a large file with no byte arriving |
| (d) A job queued by the fill reads the stored file's ar headers and control archive with ranged reads and writes the row (chosen) | `deb-remote-describe` (R-DEB-037) | The paragraph of the file itself, read as an upload's is (R-DEB-007) and never the data archive; no blob read in a transaction; the fill path unchanged | The row exists seconds after the fill; one more job kind |

**Choice:** (d); a file whose job failed after its attempts is described by the task `describe`
([formats/npm.md](npm.md) Q-NPM-92). **Rationale:** the file's own control archive is the paragraph a local version shows, the read costs a few ranged
requests at the head of the file, and the fill keeps streaming. The ranged reads are not verified against the file's digest: the
paragraph is display text, and the file was checked against its index's digest when it was stored (R-DEB-022). Revisit if the parse of
R-DEB-023 keeps paragraphs for another reason.

**Applied in the spec:** R-DEB-030, R-DEB-037, Q-DEB-85 (revised), [api-and-ui.md](../api-and-ui.md) R-API-029. Code:
[describe.go](../../../internal/formatdata/deb/describe.go), `commitFill` and `removeCached` in
[hooks.go](../../../internal/formats/deb/hooks.go), `Describe` in [view_store.go](../../../internal/formatdata/deb/view_store.go). Tests:
`TestR_DEB_037_ACachedPackageFileIsDescribedByItsControlParagraph` (integration, area `debremote`), the queue and the removal in
`TestR_API_081_ARemoteListsThePackageFileItCachedAndItsRemovalTakesTheVersion` (unit).

### Q-DEB-140 · The data archive is read after the file is stored, by a job, under bounds of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. W-30 (G8),
2026-11-25: the owner's rule that documentation a format regularly carries is shown, and Debian policy, which puts a changelog and a
copyright file into every package, revise R-DEB-007's "the data archive is never decompressed".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read it in the upload's request | The pattern of the control archive | The facts exist with the upload | An upload of hundreds of megabytes waits seconds to minutes for an inflation it does not need, and a remote's fill has no request to do it in |
| (b) Read it on demand when a page asks | No stored row | No job | Every page view inflates the archive again; a list of 10,000 files cannot be filtered or paged without reading it whole each time |
| (c) A job after the upload and after a cached file's description, one row per package file (chosen) | `deb-contents`, `deb_contents` | The upload and the fill stay as they are; the row serves every view; a refusal is a row, never a failed upload | The facts exist seconds after the upload; one more job kind and table |

**Choice:** (c), in the queue `contents` (Q-ARCH-1079; first `default`), so that a long read never holds back an index build (queue `index`) or the default queue's work. **Rationale:** the
inflation of a data archive is the one read of a package file that grows with its size; a job holds no transaction and no request
while it runs, and the page reads itself again until the row exists (R-UI-213). The row is derived from the stored file, so it is not
exported, and a reader version lets a later reader read every file again. Revisit if a client of the format needs the facts with the
upload's answer.

**Applied in the spec:** R-DEB-007 (revised), R-DEB-030, R-DEB-034, R-DEB-037, R-DEB-039. Code:
[contents.go](../../../internal/formatdata/deb/contents.go), [debfile/contents.go](../../../internal/formats/deb/debfile/contents.go),
migration [00132_deb_contents](../../../internal/meta/postgres/migrations/00132_deb_contents.sql).

### Q-DEB-141 · The reader's bounds: 2 GiB, 200,000 entries, two minutes, a 64 MiB dictionary; a crossed bound refuses the whole archive

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The defaults of R-ARCH-028 as they are (10,000 entries, 30 s, 64 MiB into memory) | No bound of its own | One set of numbers | A package of 10,001 files, common for fonts, documentation and kernel modules, would be refused; 30 s does not inflate 2 GiB of xz |
| (b) Bounds of the walk apart from what is kept: 2 GiB inflated (R-ARCH-028's bound of a pass that keeps nothing), 200,000 entries walked, 2 minutes, 64 MiB of dictionary or window; kept: 64 KiB of changelog, 64 KiB of copyright, 10,000 names and 1 MiB of them (chosen) | | Real packages are read whole; memory is bounded by what is kept and the decoder's 64 MiB, not by the archive | A package with more than 2 GiB of content (debug symbols) shows no contents |
| (c) Keep what was read when a bound is crossed | Partial facts | A package past a bound shows its first files | A bomb's partial list looks like a package's list; the screen could not tell a cut list from a cut walk |

**Choice:** (b), and a crossed bound refuses the whole archive (not (c)). xz is parsed block by block by Quader's own reader
(`untrusted.NewXZBlocksReader`): the xz module allocates the dictionary a block header declares, up to 4 GiB, before it decodes a byte,
and the module offers no bound on it; the reader refuses a block over 64 MiB (`xz -9` and dpkg-deb's presets stay at or below it) and
accepts the one filter chain the module decodes, a lone LZMA2 filter. Zstandard's window is bounded by the module's option. bzip2 and
lzma are not read. **Rationale:** the walk must keep nothing of what it skips, and the time bound stops what the other bounds let
through. Revisit if a package of the owner's exceeds a bound.

**Applied in the spec:** R-DEB-034, R-DEB-039. Code: [debfile/contents.go](../../../internal/formats/deb/debfile/contents.go),
[xzblocks.go](../../../internal/formats/untrusted/xzblocks.go), `NewZstdReaderWindow` in [zstd.go](../../../internal/formats/untrusted/zstd.go).

### Q-DEB-142 · The keyword of a Debian search is the source package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. W-30's plan
asks that the source package links to the list of its binaries.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Link to the text search `q=<source>` | No server change | Nothing to build | The text search matches every package whose paragraph names the source, its reverse dependencies among them: not the list of its binaries |
| (b) A filter `source=` of its own on the package list | A new parameter | A word of its own | A parameter one format answers, in the API and the screen's filters |
| (c) Debian answers the keyword filter with the source package (chosen) | `keyword=<source>` lists the versions whose `Source` (else the name) is it | One SQL statement; Debian has no keywords, so the filter meant nothing for it | The filter's chip reads "Keyword" unless the screen names it for Debian |

**Choice:** (c); the screen names the filter "Source package" while the list shows Debian only. **Rationale:** the source package is
what groups Debian binaries, as keywords group npm packages; it reuses the filter and the index the search has. Revisit when the
search gains facets per format.

**Applied in the spec:** R-DEB-038. Code: `Find` in [view.go](../../../internal/formats/deb/view.go), `DebFindSourceVersions`.

### Q-DEB-143 · The changelog and the copyright are wiki content; the file list and the licences are not

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Everything is wiki content | One rule | The level of the wiki decides the whole operation | The licence and the list of files describe the artifact a reader installs; hiding them hides what the reader is given |
| (b) The changelog and the copyright are wiki content, the file list and the licences are artifact facts (chosen) | As a README and as npm's licence | Prose of the uploader or the upstream is treated as README text is (R-AUTHZ-034) | Two rules in one answer |
| (c) Nothing is wiki content | | Simple | A repository that keeps its wiki private would show the prose a README shows only to wiki readers |

**Choice:** (b). The text is shown as text: no markup is rendered and no address is made a link. **Rationale:** what a README is for
npm, the changelog and the copyright are for Debian; the file list and the licence are what the version is. Revisit with the owner's
walk of the wiki levels.

**Applied in the spec:** R-DEB-030, R-DEB-039.

### Q-DEB-144 · Files stored before the reader are read by the task describe

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A task of its own | `deb-contents-backfill` | A name that says what it does | A second task, schedule and start-up rule for the same walk |
| (b) The reindex of a local repository queues it | The reindex exists | An operator's act | A remote has no reindex, and nothing happens without the act |
| (c) The task `describe` gains a format entry that queues `deb-contents` (chosen) | One more entry of its list | Its batches, its cursor, its bound of waiting jobs, its daily schedule and its start-up rule hold as they are | — |

**Choice:** (c); the task, once named `remote-describe`, is named `describe` since it walks local repositories too. **Rationale:** the
task already walks stored files without an upstream request; a second walker would duplicate its bounds. **Kept on 2026-12-10** ([Q-ARCH-341](../architecture.md#q-arch-341--code-shaped-only-by-the-compatibility-rules-is-cleaned-up-the-cluster-minimum-version-stays)): the entry
selects a file without a row of the current reader, which data of the running release has when its job ended after its attempts (a
blob store that failed five times) and when a fix of the reader raises `ContentsReader`; it is no path for an earlier release's data.

**Applied in the spec:** R-DEB-037, R-DEB-039, [operations-and-observability.md](../operations-and-observability.md) (the task's row).
Code: [wire_remote_describe.go](../../../internal/app/wire_remote_describe.go), `ContentsPort` in
[contents.go](../../../internal/formatdata/deb/contents.go).

### Q-DEB-145 · The contents are those of one package file, chosen by its architecture

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The first file by architecture only, as the control fields | One answer per version | Simple | The file list of `arm64` differs from that of `amd64` (`/usr/lib/aarch64-linux-gnu/…`) |
| (b) One answer per file, chosen by `architecture=`, the first by default (chosen) | The screen offers the architectures when there are several | What `dpkg -c` shows of the file a person installs | One parameter more |

**Choice:** (b). **Applied in the spec:** R-DEB-039.

### Q-DEB-146 · A failed verification is counted wherever it is met, and its event is claimed once an hour for the cluster

Status: **Decided by the development agent under the owner's rule of 2026-12-02** — selected from the options below; it stands until the
owner objects. Rule: operators who alert on the metric must see every failure, whoever meets it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The data port counts and claims: the format's `Bind` hands it the replica's counter; the handler and every job that meets the failure (the parse, the re-verification, the shadowing check's fetch, a mirror pass, a virtual repository's build) call it; the event is written when an upsert of `deb_remote_signature_events` claims the hour (chosen) | One place for requests and jobs | A failure only a job meets is counted; n replicas write one event an hour | A table of one row per failing directory; a replica asks the database at most once a minute per directory |
| (b) Count in the jobs through a function the composition root wires, keep the event per replica | No table | The metric is complete | The event stays n per hour for n replicas |
| (c) Claim the hour in Valkey | No table | Fast | Losing Valkey or its contents may cost performance only ([ha-and-helm.md](../ha-and-helm.md) R-HA-057); a lost claim writes the event again |

**Choice:** (a), as the signing failures claim theirs (`SigningClaimFailedReport`, R-SIG-057).

**Purge:** a retired repository of the built-in project upstream loses its claims with its cached releases (`upstream_repository_purge`,
Q-REPO-376): a claim is about the content the upstream served, not configuration and not a person's decision.

**Rationale:** The claim is a statement in the database every replica shares; the minute a replica waits between two claims of one
directory bounds what a broken upstream costs the database while every client's request meets it.

**Applied in the spec:** R-DEB-020, R-DEB-033. Code: [remote_audit.go](../../../internal/formatdata/deb/remote_audit.go),
[remote_parse.go](../../../internal/formatdata/deb/remote_parse.go) `document`, [bind.go](../../../internal/formats/deb/bind.go).
Tests: `TestR_DEB_020_AFailedVerificationAJobMeetsIsCounted` (unit), `TestR_DEB_020_TwoReplicasWriteTheEventOfAFailedVerificationOnce`
(integration).

### Q-DEB-148 · A caller who may not fill a remote member reads a cached-only index, signed like the suite

Status: **Decided by the development agent** under the owner's rules (decision #14 of 2026-12-03: the format contract's text holds for every
format, and D11: nothing cached stops being served); it stands until the owner objects.

Context: a virtual repository's merged index is one document a job builds for every caller (Q-DEB-19), and its merge read no `Restricted`
(R-AUTHZ-008). A caller who may not fill a remote member (a reader of a member whose `cacheFillAction` is `deploy`, a caller on an endpoint
with `cache_fill: false`) was shown every file of the member's upstream and got `404` for each one the member had not stored
(R-DEB-027). A filter per request cannot help: the index is signed, and its `Release` names the digests of the `Packages` files.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The job writes a second, cached-only index per suite in the same pass, signed with the suite's key, and serves it to a caller who may not fill a remote member of the request's plan (chosen) | The caller's `Release` and `Packages` list what it can download | The contract's rule (R-EP-018); one read of each member's index | Per suite one more pair of signatures and the index files of the cached subset; a caller who may fill one remote member and not another reads the cached-only index of both |
| (b) An index per combination of fillable members | Exact per caller | Lists what each caller can fetch | 2ⁿ indexes for n remote members |
| (c) Keep, and document the `404` | Nothing | No work | The contract's rule stays broken for Debian |

**Choice:** (a), amended the same day (below): the cached-only index is built for every suite a remote member takes part in. A caller for
whom the request's plan holds a remote member it may not fill reads it once the build wrote it; until then, and for every other caller, the
suite's own index answers.

**Amendment of 2026-12-03 (#14b, by the development agent under the contract's rule "every version a document lists can be downloaded").**
The choice first built the index only where a remote member's `cacheFillAction` is not `read` or an endpoint has `cache_fill: false`.
Callers who never fill for another reason (a session cookie, the certificate subject, a link, an anonymous caller through a Bastion,
R-AUTHZ-008) exist wherever readers exist, and the rules that make a reader such a caller change at runtime, so a list of triggers lags
behind them and leaves those callers the `404` the decision removes. Every virtual repository with a remote member therefore builds it; the
cost stays two signatures and a small index per suite.

**How it is built.** `index.MergeMember` writes each paragraph its rules admit into the suite's index and into the cached-only one
(`index.Variant`), which keeps its own set of what it kept and asks the member's store, a batch of 500 files at a time
(`VirtualStore.HeldLive`), whether a remote member holds the file at the paragraph's path with its `SHA256`; the paragraphs of the previous
generation that a remote member still holds (Q-REPO-494) and the files it recorded (Q-DEB-13), which are cached files, go into both, each index by
its own set of what it kept. `publishBuilt` signs it like the suite and publishes its files
below `dists/<suite>/_cached/` (`index.CachedOnlyDir`) with the generation's files, so retention keeps and removes its by-hash copies as
the suite's; a build without it removes what a previous one published. Each remote member's record holds its cache state
(`VirtualStore.CacheState`: the count of its live package files and their highest id), an input of the suite's fingerprint. An index the
member stored by hash is not counted: the build reads it after taking the state, so it would make the next check publish a generation with
nothing changed.

**Cost** (derived from the code, not measured), for every virtual repository with a remote member: per suite build, two signatures and the
cached-only index files (their size is the local members' paragraphs and the cached files' paragraphs, compressed as the suite's); one
`HeldLive` statement per 500 paragraphs of each remote member's index; one `CacheState` statement per remote member per check, a count over
the member's live items; a new generation, at most once per check (`virtual.mergedMetadataTtlSeconds`, 7,200 s by default), when a package
file entered or left a remote member's cache.

**Applied in the spec:** R-DEB-025, R-DEB-027; [endpoints.md](../endpoints.md) R-EP-018. Code:
[merge.go](../../../internal/formats/deb/index/merge.go) (`Variant`), [virtual_build.go](../../../internal/formatdata/deb/virtual_build.go),
[build.go](../../../internal/formatdata/deb/build.go) (`signedSuite`), [handlers_dists.go](../../../internal/formats/deb/handlers_dists.go)
(`cachedOnly`), [wire_deb_virtual.go](../../../internal/app/wire_deb_virtual.go). Tests:
`TestR_DEB_025_TheCachedOnlyIndexListsOfARemoteMemberOnlyTheFilesItHolds` (unit),
`TestR_DEB_027_AReaderWhoMayNotFillReadsTheCachedOnlyIndexAndGetsEveryFileItLists` and
`TestR_DEB_025_AVirtualRepositoryCreatedAfterTheUpstreamDroppedAPackageListsWhatItsRemoteMemberHolds` (integration; the second has the index
without a trigger), check 5 of the conformance kit
([endpoints.md](../endpoints.md) Q-EP-97).

### Q-DEB-152 · Upload package on the screen offers the repository's own suites and components

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.
R-DEB-006, R-DEB-014; the frame is NuGet's ([api-and-ui.md](../api-and-ui.md) Q-UI-1364).

A `.deb` reached a repository only through `curl` with `distribution` and `component` in the address. The dialog needs the two values
without making a reader learn the archive's layout.

| Option | For | Against |
|---|---|---|
| **(a) Two fields with values: the suites of the index state and the components the chosen suite lists offered, the most recently published suite and `main` in the fields; a new name may be typed (chosen)** | The plain path is a file and Upload; a repository's own names are one choice away; a new suite needs no other screen | The index state names a suite's components, a field more in its answer |
| (b) Fields of free text, `stable` and `main` in them | No change of the API | The reader types names the repository already has, and a typo makes a new suite |
| (c) Choices only from what the repository has | No typos | A new repository has nothing to choose, and a new suite cannot be started on the screen |

**Choice:** (a). The index state names per suite the components its published generation lists (the first segment of its index files,
those of the cached-only index below `_cached/` left out), so a local repository's are its files' and a virtual one's `deb.components`;
a suite is offered once a build has published it. An empty repository offers none and holds `stable` and `main`, the names of R-DEB-006's
example. A read of the index state that fails leaves the two values and no offers: the upload does not need them. Several suites or
components at once: [Q-DEB-153](#q-deb-153--upload-package-takes-several-suites-and-components-as-names-separated-by-commas). The
server's refusals of a name are the dialog's error notice (`deb_invalid_coordinate`). **Applied:** [deb-upload-dialog.ts](../../../web/src/app/features/repositories/content/deb-upload-dialog.ts),
`publish` of [deb-api.ts](../../../web/src/app/api/deb-api.ts), `ScreenPublish` of
[handlers_upload.go](../../../internal/formats/deb/handlers_upload.go), `DebSuiteStates` of
[deb_build.sql](../../../internal/meta/postgres/queries/deb_build.sql). Tests: `TestR_DEB_006_AnUploadOnTheScreenGoesToTheUploadRoute`
(unit), `TestR_DEB_014_ASuiteNamesTheComponentsItsIndexLists` (integration, `deblocal`, about 6 s) and the virtual suite's components in
`TestR_DEB_025_AClaimKeepsTheNameOfTheOtherMembersOut` (`debvirtual`, no time of its own), `deb-upload-dialog.spec.ts`,
`deb-api.spec.ts` (the address, the type and the token's revocation), the toolbar's case in `repository-content.spec.ts`, the states
`deb-upload-*` (`make ui-states`).
### Q-DEB-153 · Upload package takes several suites and components as names separated by commas

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.
R-DEB-006; it closes what Q-DEB-152 left to `curl`.

The upload route takes several suites and components in one request (comma-separated or repeated, at most 16 of each and 32
combinations), stores the file once and lists it in every combination. The dialog had one name per field.

| Option | For | Against |
|---|---|---|
| (a) One name per field; several stay with `curl` | Nothing to explain | A package for two suites is uploaded twice, or leaves the screen |
| **(b) The two fields take several names separated by commas, sent as the route's own values; a sentence of the hint says so (chosen)** | No new control: the plain path is still a file, two values and Upload; the route decides what one request may name and its refusal is the error notice; the file is stored once and listed where asked | The offers of a field complete one name, not a list |
| (c) A disclosure **More suites and components** with a check box per name the repository has | Every name one click away | A second place for the same two values; a new suite needs a field again; more to build and to test for a detail |

**Choice:** (b). **Rationale:** what the route already does needs no control of its own on the screen (CLAUDE.md, details on demand); a
person who uploads to one suite sees nothing new but a sentence. The dialog trims each name, leaves the empty ones out and sends them
joined by commas; the components offered are those of every chosen suite. **Applied:** `namesOf` of
[deb-upload-dialog.ts](../../../web/src/app/features/repositories/content/deb-upload-dialog.ts). Tests:
`TestR_DEB_006_CommaSeparatedSuitesAndComponentsMakeEveryCombination` (unit, milliseconds), `R-DEB-006 several suites and components
separated by commas go in one upload, each listed` of `deb-upload-dialog.spec.ts` (Vitest).

### Q-DEB-157 · A change of a suite raises its change_seq and enqueues the index build in the transaction's pre-commit step

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.
R-DEB-010; an application of [Q-ARCH-1118](../architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there).

Every upload into a repository raises `change_seq` of its suites and takes the waiting `index:<repository id>` job, two rows every
upload of the repository writes. Both were taken where the upload recorded its coordinates, in the body of its transaction, and held
across the rest of it to the commit: with the auto claim moved to the commit (Q-ARCH-1118), fifty parallel uploads into one suite
waited on these rows instead (measured 2026-12-10, `deblocal`).

| Option | For | Against |
|---|---|---|
| **(a) The raise and the enqueue run in the pre-commit step, once per transaction, for every suite the transaction changed in sorted order; the answer's `change_seq` is read there (chosen)** | Both rows are held for the commit only; one step per transaction raises each suite once; no schema change | The body cannot read the raised `change_seq`: the answer reads it in the step, after the raise |
| (b) Append a row per change to a table of its own and let the build read the highest | No row every upload writes | A new table, its migration and its clean-up; the build's snapshot and the delay bound (Q-DEB-58) read `dirty_since` of the suite row, which an append would have to keep too |
| (c) Raise the suite in a transaction of its own after the commit | Shortest hold | A crash between the two commits leaves a change no build sees until the next change |

**Choice:** (a). **Rationale:** the build reads the same rows as before (R-DEB-010's snapshot), so nothing changes for the reader of an
index; only the time the two rows are held shrinks. The suites a transaction changed and whether one of them got a new package are
gathered from every write of the transaction (`group.raise`) and applied by one step, so an upload into two suites and a delete in the
same transaction raise each suite once. A key change and a journal replay still raise in their body: neither runs fifty at once.
**Applied:** `group.raise` and `raiseAtCommit` in [changes.go](../../../internal/formatdata/deb/changes.go), `RecordUpload`,
`SetCoordinates` and `leaveRow` in [local_store.go](../../../internal/formatdata/deb/local_store.go) (the result is complete once the
transaction committed). Test: `TestR_DEB_010_FiftyParallelUploadsThroughThreeReplicas` (`deblocal`).

**Revised on 2026-12-16 ([Q-REPO-624](../repositories-and-proxy.md#q-repo-624--the-first-publishes-into-one-repository-share-their-checks-and-raise-the-claims-version-last)):** the step runs in the stage of the repository's
rows, after the work of every step of the transaction, so the suites are no longer held while an auto claim is checked. The body's
`DebEnsureSuite` reads a suite that exists and inserts nothing: its insert's conflict check waited for the transaction that held the
suite's row from the raise to its commit, and under the delay load of R-DEB-010 the uploads queued there in their bodies (lock waits
up to 2.6 s, measured).

### Q-DEB-158 · A copied package file keeps its coordinates, and the target creates the suites and components it lacks

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands until the owner objects.
R-DEB-006, [storage.md](../storage.md) R-STOR-019.

Context: a Debian file is listed in distributions and components (R-DEB-009), which the upload names in its request. A copy has no such
request, and the target may lack the source's suites. A remote stores a file at its upstream's path (`pool/main/h/hello/…`), which is not
the target's canonical pool path (Q-DEB-5).

| Option | For | Against |
|---|---|---|
| **(a) The file keeps the source's coordinates (a cached file the suites its upstream's indexes list it in); the target creates a suite or a component it lacks, as an upload that names it does, within the bounds of R-DEB-009; the file lands at its canonical pool path (chosen)** | A promotion from `staging` to `release` keeps what clients install from; nothing new to configure; the target's index is right at once | A target receives suites it did not have |
| (b) The request names the target's coordinates | Exact control | A field of the copy API only one format reads; the copy dialog has none (R-UI-013) |
| (c) Refuse a file whose suites the target lacks | Nothing unexpected in the target | Every first promotion into an empty repository fails |

**Choice:** (a), and since 2026-12-25 a remote's file its fill could not read is refused before the copier runs
([Q-DEB-1170](#q-deb-1170--a-package-file-the-upload-refuses-is-marked-at-its-fill-and-stays-in-the-remote)). **Rationale:** an upload creates a suite by naming it; a copy names what the source lists, so it behaves as the upload
that put the file into the source. The coordinates can be changed afterwards (R-DEB-009). The target's build lists and signs the copy with
its own key: no `dists/` file travels, since those are generated items (`generated_item`). A source file in no suite has nothing to
carry and is refused (`deb_distribution_required`). A remote's file the describe job has not read has no source package and so no
canonical path: its closure refuses it until the job has run. **Applied:** [copy.go](../../../internal/formats/deb/copy.go),
`CopyFiles` and `CopySource` of [local_store.go](../../../internal/formatdata/deb/local_store.go). Tests:
`TestR_DEB_006_ACopyStoresAVersionsFilesWithTheSourcesCoordinates`, `TestR_DEB_006_ACopyIsRefusedWhatAnUploadOfItsBytesIsRefused`,
`TestR_DEB_006_ARemotesFilesAreCopiedToTheirCanonicalPoolPaths` (unit, milliseconds), kit check 31,
`TestR_DEB_006_ACopiedVersionIsPublishedInTheTargetSignedWithItsKey` (`deblocal`, about 5 s with the stack's start).

### Q-DEB-159 · A move out of a local repository is journaled as a deletion

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands until the owner objects.
R-DEB-013, R-DEB-032, [storage.md](../storage.md) Q-STOR-743.

Context: a move removes the source's files with the reason `move`. A deletion is journaled (`deb.package.deleted`, Q-DEB-22), and so is a
removed coordinate (Q-DEB-34), so a restore of an older backup withholds them again; a move took neither path.

| Option | For | Against |
|---|---|---|
| **(a) The removal hook journals a move as it journals a deletion (chosen)** | A move takes the file out of every suite of the source, more than a removed coordinate, which is journaled; a restore never puts it back where it was taken from | The audit log holds `artifact.moved` and `deb.package.deleted` for one file |
| (b) A move is not journaled | One event per file | A restore lists the file in the source again, which a coordinate change would not do |

**Choice:** (a). The journal entry is the item store's since [Q-DEB-302](#q-deb-302--debians-files-follow-the-platforms-journal-and-its-own-event-carries-only-where-a-file-is-listed);
the event stays. **Applied:** `OnItemsRemoved` of [hooks.go](../../../internal/formats/deb/hooks.go). Test:
`TestR_DEB_013_AMoveTakesTheFileOutOfTheSourceAndIsRecorded` (unit, milliseconds).

### Q-DEB-160 · The gate of a package file whose index rows are gone parses its indexes and waits 10 seconds

Status: **Decided by the development agent on 2026-12-14** (package FC-48, [storage.md](../storage.md) H-3651 closed) — selected from the
options below; it stands until the owner objects. **Built.** R-DEB-022.

Context: the cache cleanup drops an index's rows with its last stored copy ([storage.md](../storage.md) Q-STOR-788). A client whose package
lists are older than the period then fetches a file no row lists. A pool path names no suite: `pool/<component>/<x>/<source>/<file>` names
the component, the file name the architecture.

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gate (R-DEB-022)
    participant Q as deb-remote-parse
    participant U as Upstream
    C->>G: GET pool/main/h/hello/hello_1.0_amd64.deb
    G->>G: no row for the path
    G->>Q: enqueue the indexes of main, amd64 lacking rows
    Q->>U: release (when its document went), index
    Q->>Q: rows of the index
    G->>Q: still before its first run or running? (50 ms, doubling to 1 s, at most 10 s)
    G->>G: rows again: digest
    G->>U: the file, verified against the digest
```

| Option | For | Against |
|---|---|---|
| **(a) Enqueue the parses of the indexes of the file's component and architecture that lack rows, in every release directory, and wait until none waits for its first run or runs, at most 10 s (chosen)** | No path-to-suite map is needed; a parse that ends without rows (a release no key verifies) or fails ends the wait at once, not at the bound; the parse is the one a client's fetch of the index enqueues | Parses the component's index in every suite the remote stored a release of, of which only one may list the file |
| (b) As (a), waiting until the rows of the path exist | One question per poll | A file no index lists, or a parse that fails, waits the whole bound |
| (c) Answer at once and enqueue the parse for the next request | No wait | The request that found no row is still stored unverified or refused, the case H-3651 named |

**Choice:** (a), bounded at 10 s, the bound the shadowing check waits for its fill (repositories-and-proxy.md Q-REPO-270), polled at 50 ms
doubling to 1 s; a parse that has not ended answers as before. The wait is shared per replica, repository, component and architecture, and
runs to its end for the others when the caller that began it goes. The gate does this only for a request that may make the remote ask its
upstream (`RemoteFetcher.MayAsk`), as the parse asks it; it answers any other at once, as before the wait. A `.dsc` or another source file
waits for nothing: a remote parses no `Sources` index. **Applied:** `parseIndexesOf` and `fileScopeOf` of [remote_reparse.go](../../../internal/formats/deb/remote_reparse.go),
`BeforeArtifactWith` of [remote_gate.go](../../../internal/formats/deb/remote_gate.go), `FileParses` and `QueueParses` of
[remote_file_parse.go](../../../internal/formatdata/deb/remote_file_parse.go), `IndexesForFile` of
[file_scope.go](../../../internal/formats/deb/rows/file_scope.go). Tests: R-DEB-022's acceptance criteria.

### Q-DEB-161 · A release or an index that is gone is fetched again by the parse

Status: **Decided by the development agent on 2026-12-14** (package FC-48) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-022, Q-DEB-160.

| Case | What the gate's parse does | Answer |
|---|---|---|
| The release record stays, its document went (Q-STOR-788) | fetches the release again before the index (`usableRelease`), then the index by hash, else at its plain path | the new rows' digest, or none when the new release no longer lists the file |
| No key verifies the release | the job ends without rows | the wait ends at once; as before the wait |
| The upstream no longer has the index, or the parse fails otherwise | the job fails and waits for its retry | at the failure, as before the wait; the retry runs on its backoff, not by a fill (Q-DEB-163) |
| The remote has stored no release of the component | nothing is enqueued | at once, as before |

| Option | For | Against |
|---|---|---|
| **(a) The parse fetches what is gone through the background path, as for a client's fetch of the index (chosen)** | The code RS-28 built for an index whose release went; one path for every trigger | The request waits for two upstream fetches |
| (b) Only an index whose release document is still stored is parsed | No extra fetch | The usual case after the cleanup, a release no client read within the period, gives no digest |

**Choice:** (a). **Applied:** `usableRelease` and `parseIndex` of [remote_parse.go](../../../internal/formatdata/deb/remote_parse.go), unchanged.

### Q-DEB-162 · A flat directory's index is read by its hash, and its by-hash path is a by-hash file of the remote

Status: **Decided by the development agent on 2026-12-14** (package FC-49), revised the same day after FC-50's measurement — selected
from the options below; it stands until the owner objects. **Built.** R-DEB-021, R-DEB-023.

Context: the parse read every index by hash when its release said `Acquire-By-Hash`, at `path.Dir` of the file plus `by-hash/`. For a
file at the top of a flat directory that is `binary/./by-hash/SHA256/<hex>` (`./by-hash/…` at the flat root): the background fill
refuses a path with a `.` segment (R-ARCH-005), so no flat remote's index got rows, and its package files were stored unverified or
refused. The remote took a by-hash path for one only below `dists/`; in a flat directory it was a package file's path, which no digest
verifies. Measured on 2026-12-14 against the stub's flat directory and flat root, both with `Acquire-By-Hash: yes`: APT 2.6.2
(Debian 12), 2.8.4 (Ubuntu 24.04) and 3.0.4 (Debian 13) all fetch the index by hash, `binary/by-hash/SHA512/<hex>` and
`./by-hash/SHA512/<hex>` (`apt-get --print-uris update` prints the plain path all the same), then the release and the package file.

| Option | For | Against |
|---|---|---|
| (a) Below `dists/` by hash; a flat directory's index at its plain path, a metadata document the release's hash verifies | Works under every checksum policy for the parse | APT's own by-hash request is stored unverified under `verify-if-available` and refused with 502 under `require`, which fails its update; a flat archive replaced between its release and the index fails the parse once |
| (b) By hash without the `.` segment, the by-hash path read as content | One rule for both layouts | Stored unverified and counted under `verify-if-available`, refused under `require`: no rows again |
| **(c) As (b), and a flat directory's by-hash path made a by-hash file of the remote (chosen)** | Verified by its digest under every policy, for the parse and for APT; one rule for both layouts; no window between a release and its index | A by-hash file of a flat directory is found by its parent path, not by the `dists/` prefix, in the cleanup's rows and the housekeeping |

**Choice:** (c). A file at the top of its directory adds no `.` segment. **Applied:** `analyzeRemote`, `byHashOf` and `dirCandidates` of
[remote.go](../../../internal/formats/deb/remote.go), `byHashFilled` of [hooks.go](../../../internal/formats/deb/hooks.go) (a flat
directory's by-hash file enqueues its `Packages`), `dropRemovedByHash` of [remote_rows.go](../../../internal/formats/deb/remote_rows.go)
and the statements `DebRemoteDropIndexes` and `DebRemoteOrphanByHash` (the flat root's folder is `""`), `byHashPath` of
[remote_parse.go](../../../internal/formatdata/deb/remote_parse.go). Tests: `TestR_DEB_021_AFlatDirectorysByHashPathIsAByHashFileOfTheRemote`,
`TestR_DEB_023_TheParseReadsAnIndexByItsHashBesideTheFileWithoutADotSegment`, `TestR_STOR_045_ARemovedIndexCopyTakesTheRowsOfItsIndex`
(unit), `TestR_DEB_021_TheFlatDirectoryAndTheFlatRootAreServed` (integration: the flat root's SHA-512 path as APT asks it, and the two
statements on the flat root's copies).

### Q-DEB-163 · The gate parses a scope again only after the not-found period

Status: **Decided by the development agent on 2026-12-14** (package FC-49), revised the same day (package FC-53: a parse that waits for
its retry had been remembered as ended) and on 2026-12-16 (package LO-52: a fill moved a waiting retry to now; the same day its
enqueue also keeps a retry, closing the window between the read and the enqueue) — selected from the options below; it stands until the owner objects. **Built.** R-DEB-022, Q-DEB-160.

Context: an index that never gets rows (no key verifies its release, the upstream lacks it) left the gate of Q-DEB-160 enqueueing one
`deb-remote-parse` per request of a package file of its component and architecture, each reading the release from the upstream again.

| Option | For | Against |
|---|---|---|
| **(a) Remember per replica, repository, component and architecture when the parse ran to its end, and parse the scope again only after the remote's not-found period, `remote.cache.notFoundTtlSeconds` (chosen)** | One parse per period instead of one per request; the operator's period for "the upstream has nothing here"; `0` keeps a parse per request | A release that changes within the period gives no digest until it passes; a replica each |
| (b) Accept one parse per request and record the gap | No state | A client's `apt-get install` of many files costs as many jobs and upstream requests |
| (c) A fixed period | No setting read | A second number beside the one the remote has |

**Choice:** (a). Only a parse that ran to its end is remembered. The gate reads where the parse job of each index of the scope stands,
queues only an index that has none queued or running, and waits while one runs:

| The job of an index | The gate queues it | The scope's jobs together: the gate | Remembered |
|---|---|---|---|
| Runs, waits for its first attempt, or is due for a retry | no | waits, up to the bound | when they end within the bound |
| Failed and waits for its retry's later run time | no: the enqueue would move the retry to now (Q-ARCH-384); one that fails after the read keeps its run time all the same (`KeepRetry`) | none runs: answers at once (Q-DEB-160) | no |
| None queued or running: none yet, or it ended with rows, without (no key verifies the release), or failed with no attempt left | yes | waits for it | when it ends within the bound |

```mermaid
stateDiagram-v2
    [*] --> Queued: a fill finds no job
    Queued --> Ended: rows, or none (no key, not listed)
    Queued --> Retry: the upstream fails
    Retry --> Queued: its backoff passes (2, 4, 8, 16 s); a fill leaves it alone
    Retry --> Ended: the 5th attempt fails
    Ended --> [*]: remembered for the not-found period
```

The read and the enqueue are two steps: a parse that another replica queues and that fails between them would have its retry moved
once. The gate's enqueue therefore sets `EnqueueSpec.KeepRetry`, and `AdjustWaitingJob` keeps the run time of a waiting job with an
attempt behind it under the job's row lock (Q-ARCH-384); no other caller sets it. A transient upstream failure costs the one fill that
met it, not the whole period. An upstream that keeps failing costs the job's five attempts on their backoff, whatever the number of
fills, then one job per period. A scope is remembered only after an index of it was
listed, which needs a component and an architecture a stored release lists, so the memory grows with the releases' scopes, not with the
paths clients send; an entry past its period is deleted when read. The memory and the shared waits belong to the replica the request's Host was bound
for: a process that builds several installations, as the integration tests do, would otherwise skip a parse for a repository of another
database with the same id. **Applied:** `parseIndexesOf`, `awaitParse`, `parsedScopes` and `notFoundPeriod` of
[remote_reparse.go](../../../internal/formats/deb/remote_reparse.go), the `replica` of [bind.go](../../../internal/formats/deb/bind.go),
`ScopeState` of [file_scope.go](../../../internal/formats/deb/rows/file_scope.go), `FileParses` and `QueueParses` of
[remote_file_parse.go](../../../internal/formatdata/deb/remote_file_parse.go), the statements `DebRemoteParseStates` and
`AdjustWaitingJob` with `KeepRetry` of [queue.go](../../../internal/jobs/queue.go). Tests: R-DEB-022's
unit tests, its cases of two replicas with one repository id and of a parse that waits for its retry included, and
`TestR_DEB_022_AFillLeavesAParseThatWaitsForItsRetryToItsBackoff` (five fills against a failing upstream queue the parse once and move
its retry never); the statement in `TestR_DEB_022_APackageFileFetchedAfterItsIndexRowsWentIsVerified` and the `KeepRetry` case of
`TestR_ARCH_016_ACoalescedEnqueueAdjustsTheWaitingJob` (integration, rolled back).

**The cost of a replica each, measured on 2026-12-16.** One parse of Debian 12's `main/binary-amd64/Packages.xz` (63,440 packages,
8.8 MB, 50 MB unpacked), on an Apple M1 Ultra with 20 cores at a load average of 13 to 22: the product's decompression and reading of
the paragraphs 1.86 to 1.88 s of CPU (five runs of the loop that reads the paragraphs in a test of the package, not kept); the insert of
the rows 0.62 to 0.99 s of CPU of PostgreSQL's backend (six runs of `DebRemoteInsertEntries` and `DebRecordParsedCoordinates` against
the integration stack in a transaction rolled back, read from the backend's `/proc/<pid>/stat`) and 0.2 to 0.35 s of the client's
encoding: about 2.7 to 3.2 s a parse. Three replicas that each parsed it once a period would cost 8 to 10 s of CPU a period and scope,
at or below the bound of 10 s, so nothing records a parse for the other replicas beyond what does already. Most parses are shared: the rows a parse writes are
recorded with the index's hash (`deb_remote_indexes`), so another replica's gate finds no index without rows and queues nothing, and
a job queued for an index whose rows have its hash ends without reading it (`parseIndex`). What each replica repeats once a period is a
scope whose parse ended without rows: a release no key verifies or an index the release no longer lists, which ends before any index
is read, and an index that fails for good while it is read (a paragraph that does not read, more than 1,000,000 paragraphs), which
costs one parse.

### Q-DEB-164 · The housekeeping matches a by-hash copy of either algorithm by the SHA-256 of its bytes

Status: **Decided by the development agent on 2026-12-14** (package FC-51) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-021.

Context: APT 2.6, 2.8 and 3.0 fetch an index by the strongest hash its release lists, `by-hash/SHA512/<hex>` (Q-DEB-162). The housekeeping
of a remote removed only `SHA256` copies, matched by the digest in the path against the SHA-256 of `deb_remote_files`, so a SHA-512 copy
stayed until the remote cache cleanup's period removed it. `deb_remote_files` keeps no SHA-512: the release parser reads the `SHA512`
field and the mirror's index step uses it, nothing stores it.

| Option | For | Against |
|---|---|---|
| (a) A column `sha512` in `deb_remote_files`, a SHA-512 copy matched against it | The release's own checksum of each algorithm | A migration; rows written before it have none, so until every directory's release changes the housekeeping removes current SHA-512 copies, an offline mirror's among them |
| (b) Read the stored release document in the job for its `SHA512` field | No schema change | A parse per run and per release kept within `deb.by_hash_keep`; the cache cleanup may have removed the document |
| **(c) Match every by-hash copy by its blob's SHA-256 against the SHA-256 the rows list (chosen)** | No schema change, no window; one rule for both algorithms; the fill verified each copy against the digest of its path under every checksum policy, so its bytes are the file the release lists by both fields | A release whose `SHA256` and `SHA512` fields name different bytes for a path, an upstream's fault, loses its SHA-512 copy to the housekeeping |

**Choice:** (c). **Applied:** the statement `DebRemoteOrphanByHash` of
[deb_remote.sql](../../../internal/meta/postgres/queries/deb_remote.sql), which `housekeep` of
[housekeeping.go](../../../internal/formatdata/deb/housekeeping.go) calls. Test: R-DEB-021's statement tests in `debremote`.

### Q-DEB-165 · A client's SHA-512 copy of an index keeps the index's rows

Status: **Decided by the development agent on 2026-12-14** (package FC-52) — selected from the options below; it stands until the owner
objects. **Built.** R-STOR-045, Q-STOR-788.

Context: the cache cleanup drops an index's rows with its last stored copy ([storage.md](../storage.md) Q-STOR-788). The statement counted
as a by-hash copy only `by-hash/SHA256/<the parsed SHA-256>`, but APT fetches `by-hash/SHA512/<hex>` (Q-DEB-162). Once the SHA-256 copy
went, the rows went with a copy still stored, and the next package fetch parsed again and asked the upstream.

| Option | For | Against |
|---|---|---|
| **(a) A live item of the folder's `by-hash/SHA512` whose bytes have the parsed SHA-256 is a copy; its removal names the rows by that SHA-256 (chosen)** | The rule of the housekeeping (Q-DEB-164): the fill verified the bytes against the digest of the path; no schema change | A SHA-512 copy of another compression than the one the parse read keeps nothing, as a SHA-256 copy of it does not |
| (b) Only the SHA-256 copy counts | No change | The rows go while APT's copy is stored |
| (c) Any item of the folder's `by-hash/SHA512` counts | No digest compared | A copy of an older release's file keeps rows it was not parsed from |

**Choice:** (a). Both directions: the statement keeps the rows while such a copy is stored, and `dropRemovedByHash` names a removed
SHA-512 copy by the SHA-256 of its bytes (`RemovedItem.SHA256`), so the last copy still takes them. **Applied:** `DebRemoteDropIndexes`
of [deb_remote.sql](../../../internal/meta/postgres/queries/deb_remote.sql), `dropRemovedByHash` of
[remote_rows.go](../../../internal/formats/deb/remote_rows.go). Tests: `TestR_STOR_045_ARemovedIndexCopyTakesTheRowsOfItsIndex` (unit),
the statement case `sha512CopyKeepsIndexRows` in `debremote`.

### Q-DEB-167 · An index state read's wait ends before the handler's bound

Status: **Decided by the development agent on 2026-12-14** (package FC-54) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-014; the bound's time in the context is R-API-017's.

Context: `deb.index_wait_max` and `api.handler_timeout` are both 30 s by default, and the handler's bound starts before the wait. A wait
that used its whole maximum was cut off with 503 `handler_timeout` instead of answering the state. The rotation row with an imported key
whose self-signature is fresh (R-DEB-016) waits about 31 s for its co-signed build, and failed so in CI run 49375386632; it passed in the
run before at 38.7 s, with the build just inside the first wait.

| Option | For | Against |
|---|---|---|
| **(a) The wait ends at nine tenths of the time left to the request's bound, which the handler reads from its context (`httpserver.BoundDeadline`) (chosen)** | The read answers its state under every pair of settings; no new key | One more context value of the bound |
| (b) A lower default of `deb.index_wait_max` and a start-up check that it stays below `api.handler_timeout` | Settings only | The margin between the bound's start and the wait's start is not a setting: a maximum just below the bound still answers 503 |
| (c) Exempt the read from the bound (`x-quader-duration`) | No cut | Up to 120 s past the bound a drain waits for (Q-API-565) |
| (d) Make the e2e row poll without `waitFor` | The leg turns green | Every script that waits with `waitFor` on a build over 30 s still gets 503 |

**Choice:** (a). A tenth of the bound (3 s by default) leaves room for the state's read and the answer. **Applied:** `indexWaitEnd` of
[index_state.go](../../../internal/api/v1/index_state.go), `BoundDeadline` of [bound.go](../../../internal/httpserver/bound.go). Tests:
`TestR_API_090_AWaitForAnswersTheStateBeforeTheHandlerBound`, `TestR_API_017_ABoundedHandlerReadsItsCutFromItsContext` (unit).

### Q-DEB-168 · The parse of a remote that passes artifacts through reads an index at its plain path

Status: **Decided by the development agent on 2026-12-16** (package LO-10) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-023; `fetchIndex` of [remote_parse.go](../../../internal/formatdata/deb/remote_parse.go). Test:
`TestR_DEB_023_ARemoteThatPassesArtifactsThroughReadsAnIndexAtItsPlainPath` (unit).

Context: [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595. Every route of a Debian remote answers a file
from the remote engine's answer, so the format can pass artifacts through. A by-hash file is an artifact: on a remote that passes artifacts
through, APT's fetch of it stores nothing and enqueues no parse, and the parse's own background fill of it is refused with
`not_applicable` (Q-REPO-596), so its rows, which the gate of a package file reads (R-DEB-022), would never be written. The plain path of an
index is a document such a remote keeps. A parse is still enqueued by a stored release that changes an index's hash (Q-DEB-36), by a
directory's job for the indexes without rows (Q-DEB-90) and by the gate of a package file whose rows are missing (Q-DEB-160).

| Option | For | Against |
|---|---|---|
| **(a) A by-hash fill refused with `not_applicable` makes the parse read the index at its plain path, checked against the hash the stored release names (chosen)** | One condition; the index is verified as every index is; a virtual repository's build reads its remote members' indexes the same way | The plain path of a new generation can lag its release: the run fails its check and the next one, after the next release, reads it again, as for an archive without by-hash (R-DEB-021) |
| (b) Store a by-hash file on such a remote as metadata | The parse reads it as before | A kind of file stored on a remote whose operator asked for none, and a second path that classifies one file two ways |
| (c) Do not declare pass-through | Nothing changes | A remote next to another cache stores every package again |

**Choice:** (a).

### Q-DEB-149 · A suite stands for the release its codename names, and a package is matched by its source in that release

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Debian's advisories reach Quader through OSV's ecosystem `Debian` (R-VULN-003). An entry names a source package in one release:
its ecosystem is `Debian:12`, its name `openssl`, its versions are source versions in dpkg's order. A stored package file is a binary
package (`libssl3`) whose `Source:` field names the source package it was built from (`openssl (3.0.11-1)`), listed in suites the
repository's owner names (`bookworm-security`, `stable`, `internal`). Matching needs the release a stored file is in, and the source
package and version it is matched as.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A suite stands for a release when its name, lower-cased and cut at its first `-` or `/`, is the codename of a release of Debian (woody 3.0 to duke 15); a file is matched under `<codename>/<source>` of each such suite with its source version; a version none of whose suites stands for a release says `no_release` (chosen) | `bookworm`, `bookworm-security`, `Bookworm-Updates`, `buster/updates` stand for their release; `stable`, `testing`, `sid`, an Ubuntu codename and an own name stand for none | The rule by which a suite's end of life is judged ([Q-VULN-340](../vulnerability-scanning.md#q-vuln-340--a-charts-kubeversion-is-read-from-its-facts-and-a-debian-suite-is-judged-by-its-codename)), so one suite names one release everywhere; a suite name is a fact every stored file has, local, remote and virtual alike; the unmatched case is said, never a silent zero | A repository whose suites carry own names is not matched until it publishes into a suite named after a release |
| (b) Also read `stable`, `oldstable` and `testing` as the release they name on the day | More repositories matched | Matches a mirror of Debian's archive that publishes `stable` | In a repository of Quader `stable` is the owner's own name, and on Debian's archive it moves to the next release on a release day, so a finding would change with the calendar, not with the package |
| (c) Read the release from the `Codename` field of the suite's `Release` file | The archive's own statement | Exact for a mirror of Debian's archive | A local repository's `Release` is Quader's own, whose `Codename` is the suite's name; a remote may hold no `Release` of a suite whose files it stores |
| (d) Match a file against the entries of every release | Nothing to map | Every file is matched | A source version is judged against another release's fixed version: `1.0-1+deb12u1` is fixed in bookworm and would be called affected by trixie's `1.0-3` |

**Choice:** (a).

**The name and the version.** A file is matched by its source package and source version as dpkg reads a control file: the `Source:`
field's name and the version in its parentheses; without parentheses the package's own version, without the field the package's own name
and version (`advisorykey.Source`). A binary rebuild (`1.0-1+b1`, `Source: foo (1.0-1)`) is matched as `1.0-1`. Matching by the binary
package's name was not an option: Debian's advisories name source packages, so `libssl3` would never meet `openssl`.

**The advisory side.** The format adds the optional `match.QualifiedAdapter` ([ADR-338](../../decisions.md#adr-338--the-format-contract-gains-the-optional-qualifiedadapter-of-an-ecosystem-whose-advisories-name-a-release)): an entry of `Debian:<number>` is
stored under `<codename>/<source>` when the number is a release of the table, and left out uncounted otherwise, as an entry of another
ecosystem is; an entry of the plain ecosystem `Debian` names no release and is refused and counted as unevaluable (R-VULN-009). Versions
are compared in dpkg's order (`version.Compare`, R-DEB-002); a version outside its grammar does not parse.

**Where the stored side is read.** One statement per evaluation batch reads, for each version's live package files, the `Source:` field
(of the control paragraph a local upload or the describe job wrote, R-DEB-037, else of the upstream index row a remote cached the file by)
and the suites of `deb_coordinates` and `deb_remote_coordinates`. The keys are derived in Go by the leaf
[advisorykey](../../../internal/formats/deb/advisorykey/advisorykey.go), which the format's adapter uses for the advisory side, so both
sides spell one key. A changed advisory reaches the binary packages its source package built (`deb_binaries.source`, indexed) and a
package named like the source. A remote's recorded coordinates queue a rescan of the repository (coalesced per repository), so a file
whose suite became known after its fill is matched then. A remote miss (R-VULN-022) is matched by the upstream's index row of the
version.

**Scope.** The rules of R-VULN-010 apply to the binary package's name: a local repository that claims the names of its first publishes
(`local.autoClaim`, R-REPO-023) holds them as internal names and is not matched unless it sets `matchPublicAdvisories: always`; a remote is
matched when its upstream's host is in `public_upstreams` (`deb.debian.org`, `security.debian.org` by default).

**OSV's qualifiers, verified 2026-12-10.** Records of OSV's Debian export name `Debian:3.0`, `3.1`, `4.0`, `5.0`, `6.0` and `7` to `14`,
and a purl's `distro` names the same release as the table (`Debian:12` is `bookworm`); osv.dev's converter numbers a release by Debian's
distro-info-data, which gives duke `15`, and leaves out `sid`, which has no number. The records are CC-BY 4.0
([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-003). Test: `TestR_VULN_009_DebianTheReleasesOfOSVsRecordsAreKeyed` (unit,
twelve records as osv.dev serves them).

**Cost** (derived from the code, not measured): an evaluation of a Debian repository's versions adds one statement per batch (the files'
source fields and suites); an advisory change adds one statement (the stored names of its source packages, over the index
`deb_binaries_source` of migration 00227); a grade adds one statement per answer that holds a Debian version (its suites, for `no_release`).

**Applied in the spec:** [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-003, R-VULN-009, R-VULN-010, R-VULN-039;
[api-and-ui.md](../api-and-ui.md) R-API-087, Q-UI-1244. Code: [advisorykey.go](../../../internal/formats/deb/advisorykey/advisorykey.go),
[vuln.go](../../../internal/formats/deb/vuln.go), [keys.go](../../../internal/vuln/evaluate/keys.go),
[debian.go](../../../internal/vuln/store/debian.go), [vuln_debian.sql](../../../internal/meta/postgres/queries/vuln_debian.sql),
[release.go](../../../internal/vuln/report/release.go), `enqueueVulnRescan` in
[remote_parse.go](../../../internal/formatdata/deb/remote_parse.go). Tests: `TestR_VULN_009_DebianASuiteStandsForTheReleaseItsCodenameNames` and the other
`TestR_VULN_009_Debian…` tests of [advisorykey_test.go](../../../internal/formats/deb/advisorykey/advisorykey_test.go) and
[vuln_test.go](../../../internal/formats/deb/vuln_test.go) (unit), `TestR_VULN_039_ADebianVersionWithoutAReleaseSaysSo` (unit),
`TestR_VULN_009_ADebianPackageIsMatchedByItsSourcePackageInTheReleaseOfItsSuite` (integration, area `deblocal`).

### Q-DEB-171 · The raise of an upload's suites returns the numbers its answer gives, so the rows are held for one statement less

Status: **Decided by the development agent on 2026-12-16** — selected from the options below; it stands until the owner objects.
R-DEB-010; extends [Q-DEB-157](#q-deb-157--a-change-of-a-suite-raises-its-change_seq-and-enqueues-the-index-build-in-the-transactions-pre-commit-step).

Context: three rows order the first publishes into one Debian repository: the rows of its suites, which every upload raises in the
stage of the repository's rows (Q-DEB-157); the repository's row, whose claims version a first publish raises after them
([Q-REPO-624](../repositories-and-proxy.md#q-repo-624--the-first-publishes-into-one-repository-share-their-checks-and-raise-the-claims-version-last));
and the one row of `cluster_epoch`, which every write of the installation takes last. Measured with every statement logged, in
`TestR_DEB_010_FiftyParallelUploadsThroughThreeReplicas` (area `deblocal`, 49 of the fifty uploads raise a suite that exists), four runs
at a host load of 7 to 19: the wait for the suite's row and its raise took 42 to 44% of the uploads' time from `BEGIN` to `COMMIT`
(47 and 55% in two runs at a load of about 40), the raise of the claims version 0.6%, the epoch's update 0.6%. A suite's row is held
from its raise to the commit, 9 to 11 ms median: the build's enqueue (2 to 3 ms), the read of the numbers the answer gives
(`DebSuiteSeqs`, 1 ms), and the later stages (the claims version, the audit events, the revocation outbox, the epoch and the change
log, about 1 ms each) and the commit.

| Option | For | Against |
|---|---|---|
| **(a) The raise returns the numbers of the suites it raised (`DebRaiseSuites … RETURNING`), and only a suite the transaction did not raise is read (chosen)** | One round trip less while the rows are held; the numbers are the same, since the rows do not change before the commit; nothing else changes | A tenth of the hold; the rest of it is the later stages and the commit |
| (b) Enqueue the build before the raise | The enqueue leaves the hold too | A waiting build is shared by its enqueuers and its run waits for them ([Q-ARCH-1313](../architecture.md#q-arch-1313--the-claim-takes-a-shared-waiting-job-and-its-run-waits-for-the-enqueues-that-shared-it)): an upload queued for the suite would share it while it waits, and the build would wait for the whole queue, the first upload of a burst published with the last (R-DEB-010's delay) |
| (c) A row per change instead of the raise of the suite's row (Q-DEB-157's (b)) | No row every upload writes, so no queue | A new table, its migration and its clean-up; the build's snapshot and the delay bound read `change_seq` and `dirty_since` of the suite's row, and the answer's numbers would change meaning |
| (d) Shorten the hold of the repository's row or of the epoch | They are what every first publish, or every write, takes | Less than 1% of an upload's time each in these runs |

**Choice:** (a). **Rationale:** it is the one change that shortens the queue without changing what the build, the delay bound or a
client reads. Measured in four pairs of runs, alternated, at a load of 7 to 29: `DebSuiteSeqs` no longer runs while a suite's row is
held, whose hold went from 9 to 11 ms median to 7 to 10 ms; the total wait of the 49 uploads for the suite's row was 4.3 to 4.6 s before
and 3.1 to 4.0 s after in three runs, 6.1 s in the fourth at a load of 29 against 7 to 19. The queue remains, and (c) is what would
remove it. **Applied:** `raise`, `seqsOf` of [local_store.go](../../../internal/formatdata/deb/local_store.go), `raiseAtCommit` of
[changes.go](../../../internal/formatdata/deb/changes.go). Test: `TestR_DEB_010_TheNumbersOfARaisedSuiteAreTheRaisesOwn` (unit, no
database: with every suite raised nothing is read); the numbers an answer gives are asserted by the area `deblocal`.

### Q-DEB-173 · A Release pair is served only under the decision its record returns

Status: **Decided by the development agent on 2026-12-21** (package GAP-48) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-019, R-DEB-020; extends [Q-DEB-133](#q-deb-133--a-release-is-recorded-under-the-keys-its-recording-transaction-reads).

Context: `Release` with its `Release.gpg` is verified when it is served (Q-DEB-78), and the record of the verified `Release` decides
whether its `Date` is older than the directory's floor. That decision was ignored. While the object store takes fills the engine serves
the stored, newer document; while it does not, the engine serves the fetched document without storing it, and an old signed pair passed.

| Option | For | Against |
|---|---|---|
| **(a) The pair is refused when its record rolled back (502 `deb_release_invalid`) or was not stored (502 `deb_upstream_signature_invalid`) (chosen)** | One rule for the stored and the unstored document; the decision is the one every other path takes, from the same row | During an outage of the object store a client of an upstream that went back gets an error, not a copy |
| (b) Serve no `Release` the engine could not store | No verification beside the fill | An outage of the object store takes `apt-get update` with it for every upstream that is right |

**Choice:** (a). **Applied:** `verifyPair` of [handlers_remote.go](../../../internal/formats/deb/handlers_remote.go). Tests:
`TestR_DEB_019_APairIsServedOnlyWhenItsRecordIsStored` (unit), the outage at the end of
`TestR_DEB_019_AnOlderReleaseDoesNotReplaceAVerifiedOneButReplacesAnUnverifiedOne` (`debremote`).

### Q-DEB-174 · A local member's build enqueues the virtual builds in the transaction that commits its generation

Status: **Decided by the development agent on 2026-12-21** (package GAP-48) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-025, R-DEB-026; amends [Q-DEB-68](#q-deb-68--a-virtual-build-is-enqueued-by-a-publication-of-a-member-by-a-change-of-the-repository-or-a-member-at-creation-and-by-the-period).

| Option | For | Against |
|---|---|---|
| **(a) The commit callback of the publication enqueues the build of every virtual repository that lists the member (chosen)** | No crash between the two loses the trigger; a publication that rolls back triggers nothing | A failure of the enqueue fails the member's publication, which its job repeats |
| (b) After the commit, as before | The publication does not depend on the enqueue | A replica that stops in between delays the virtual index to its period |

**Choice:** (a). The delay that keeps `deb.virtual_index_interval` since the last build is unchanged. **Applied:** `publishBuilt` of
[build.go](../../../internal/formatdata/deb/build.go), `EnqueueMemberVirtuals` of [enqueue.go](../../../internal/formatdata/deb/enqueue.go).
Test: `TestR_DEB_025_TheVirtualBuildIsQueuedWithTheMembersGeneration` (`debvirtual`).

### Q-DEB-175 · A parse writes a new generation of an index's rows in short batches and swaps it in with one short transaction

Status: **Decided by the development agent on 2026-12-21** (package GAP-48) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-023, R-DEB-022.

Context: the parse deleted the rows of an index path and wrote the new ones in one transaction, open while the index was decompressed and
read, for seconds with an index of tens of megabytes, under the lock of the directory. A long transaction also loses all its work with
the connection or the replica.

```mermaid
sequenceDiagram
    participant P as Parse
    participant D as PostgreSQL
    participant R as Reader (gate, screens, mirror)
    P->>P: fetch the index, no transaction
    P->>D: claim: generation N+1 pending
    loop every 5,000 rows
        P->>P: decompress and read
        P->>D: batch: rows of N+1 and the cursor
        R->>D: rows of the live generation N
    end
    P->>D: swap: N+1 live, N retired
    R->>D: rows of N+1
    P->>D: delete the rows of N in batches
```

| Option | For | Against |
|---|---|---|
| **(a) A generation number on every row, the live one named by the index row (chosen)** | Every transaction is short; readers see the old rows, then the new, never a mixture; the unfinished generation is what a resumed parse continues | Every reader joins the index row; both generations are stored during a parse |
| (b) A staging table, copied into the live table at the end | Readers stay as they are | The copy and the delete of the live rows are the long transaction again |
| (c) A difference of the old and the new rows, written in batches | Fewest writes for a small change | A reader sees a mixture of two releases between two batches |

**Choice:** (a). The swap takes the lock of the directory (`lockDir`), so a release recorded after it enqueues the parse against the new
generation, and one recorded during the parse is read by the swap: the run then follows it with another round, at most five.
**Applied:** [remote_parse_generation.go](../../../internal/formatdata/deb/remote_parse_generation.go), migration `00334`, every statement
that reads `deb_remote_entries` or `deb_remote_descriptions`. Tests: R-DEB-023's acceptance criteria.

### Q-DEB-176 · A second parse of an index yields, waits for the swap or supersedes, and the housekeeping removes what a stopped one left

Status: **Decided by the development agent on 2026-12-21** (package GAP-48) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-023.

Two runs of the job `deb-remote-parse` for one index path never run together; a mirror pass and an administrator's read of the index
parse the same path outside it. At most one generation of a path is pending. What a parse does that meets one:

| The pending generation | A run of the job | A parse outside the job |
|---|---|---|
| Of the same file, written outside the job, its last batch less than a minute old | writes nothing and leaves a job that runs a minute later, for the case that the other one stops | waits for its swap, 250 ms between two looks, and parses nothing then |
| Of the same file, written by an earlier run of the job, its last batch less than a minute old | continues it at once: that run has stopped | waits, as above |
| Of the same file, let go by its parse or without a batch for a minute | continues it (Q-DEB-179) | continues it |
| Of another file | supersedes it | supersedes it |

A pass continues at once what an earlier pass of the repository left, as the job does: one pass of a repository runs at a time
(R-REPO-053). A superseded parse, and one whose generation another run took over, writes nothing at its next batch and starts over. A parse of a file the release does not list any more never
supersedes; it reads the release again.

| Option | For | Against |
|---|---|---|
| **(a) The table above (chosen)** | No parse waits in a transaction or on a lock; a caller that reads the rows next finds them; nothing is parsed twice while it runs | Three cases to know |
| (b) The newest parse always supersedes | One rule | A mirror pass loses its parse to the job a release enqueued, and two callers can take turns |
| (c) The second one waits on a lock | No generation is dropped | A session lock for the length of a parse, which a pooled connection does not carry |

**The remains.** A parse whose file breaks a bound or does not read retires its generation and deletes its rows at once, in batches; one
that is cut leaves it for the next (Q-DEB-179). What cannot be deleted, and a stopped generation nobody continues (Q-DEB-180), the remote's
`deb-index` job retires and deletes; the task `deb-index-refresh` enqueues that job for a remote that has such a generation. **Choice:** (a). **Applied:** `claim`, `writeGeneration` and
`dropRetired` of [remote_parse_generation.go](../../../internal/formatdata/deb/remote_parse_generation.go), `housekeep` of
[housekeeping.go](../../../internal/formatdata/deb/housekeeping.go), `Refresh` of [refresh_remote.go](../../../internal/formatdata/deb/refresh_remote.go).

### Q-DEB-177 · The unfinished generation of an index carries the cursor a resumed parse continues at

Status: **Decided by the development agent on 2026-12-21** (package GAP-48), applying the owner's rule that a long run is built so that it
is taken up again without much loss. **Built**, the parse that continues from it with package DEB-RESUME (Q-DEB-179).

| The question of a resumed pass | Where the answer is |
|---|---|
| Is the index `path` of the suite `dir` parsed? | `deb_remote_indexes`: `sha256` is the digest the stored release lists; `generation` is its generation |
| Is it parsed in part, and how far? | `deb_remote_index_generations` with `state = 'pending'`: `sha256` and `file` name what it is parsed from, `paragraphs` how many paragraphs the committed batches cover, `entries`, `skipped` and `description_bytes` what they counted |
| May I continue it? | When `sha256` is the digest the release lists now and nobody writes it (`writer` is empty, an earlier run of a kind that runs alone, or `updated_at` is a minute old); a generation of another file is superseded |

A batch ends at the end of a paragraph and commits its rows and the cursor together, so a resumed parse reads the file again, skips
`paragraphs` paragraphs and writes the next batch into the same generation: what is lost is one batch of 5,000 rows, and the time to
decompress what is skipped.

| Option | For | Against |
|---|---|---|
| **(a) The count of paragraphs (chosen)** | The same for every compression; one number | The file is decompressed from its start |
| (b) The offset in the decompressed file | Skips without reading paragraphs | Decompressed from the start all the same, for a second number that has to fit the reader's position |
| (c) No cursor, the rows alone | No column | A skipped paragraph writes no row, so the count of rows does not name the place |

**Choice:** (a). **Applied:** `parseCursor` and `DebRemoteGenerationProgress`; `DebRemotePendingGeneration` reads it.

### Q-DEB-179 · A parse takes the unfinished generation of the same file over, and its writer is a token

Status: **Decided by the development agent on 2026-12-21** (package DEB-RESUME) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-023, R-ARCH-024.

Context: a parse continues the rows another process wrote. That process may still run (a paused node, a lease it lost), so its late batch
must not reach rows the new writer counts.

| Option | For | Against |
|---|---|---|
| **(a) The row names its writer, a kind and a random token of the run; a takeover writes its own, and every batch and the swap ask for theirs (chosen)** | One conditional update fences the old writer; the kind says who runs alone, so a job or a pass continues at once what its predecessor left | A column |
| (b) A number that a takeover raises | The same fence | The kind of the writer needs a column all the same |
| (c) A new generation that copies the rows | No fence | The copy is the long transaction of Q-DEB-175 again |

**Choice:** (a). The table of Q-DEB-176 says who continues what.

- **A drain** (R-ARCH-024) cancels the parse at the release time of the jobs. The parse commits the paragraphs it has read since the last
  batch, within 4 s, and lets its generation go (`writer` is empty), within 2 s; both end before the replica's deadline.
- **A killed replica** loses the paragraphs since its last batch. The next pass continues at once what a pass left, the next run of the job
  what the job left; any other parse waits until the generation is a minute old.
- **A run that continues** reads the file from its start, counts the paragraphs of the cursor without writing them, and goes on.

**Applied:** `pendingFor`, `claim` and `fillGeneration` of
[remote_parse_generation.go](../../../internal/formatdata/deb/remote_parse_generation.go); migration `00335`. Tests: R-DEB-023's
acceptance criteria.

### Q-DEB-180 · A stopped generation is kept 24 hours while its file is the listed one

Status: **Decided by the development agent on 2026-12-21** (package DEB-RESUME) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-023.

| Option | For | Against |
|---|---|---|
| **(a) While the stored release lists the file, 24 hours after its last batch; once it lists another, a minute (chosen)** | A mirror whose next pass is hours away continues; a file nobody can ask for again frees its rows soon | The rows of a part of an index stay up to a day |
| (b) A minute, as for every stopped parse before | The least space | The housekeeping can delete what a pass was about to continue |
| (c) Without an end | Nothing is lost | A remote nobody reads keeps the rows for good |

**Choice:** (a). The next pass or job continues within minutes in the common case; a day covers an outage of the workers.
**Applied:** `parseKept` and `parseStalled`; `DebRemoteRetiredGenerations` and `DebRemoteGenerationsDue`.

### Q-DEB-181 · An index read by its hash is streamed, and its digest checked before the first row

Status: **Decided by the development agent on 2026-12-21** (package DEB-RESUME) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-023, R-DEB-034.

Context: the parse held the compressed file in memory, up to its bound of 256 MiB, and checked its digest over those bytes. A generation
that several runs write needs each run to read the same file.

| Option | For | Against |
|---|---|---|
| **(a) The stored bytes are read twice as a stream: once for the digest, once for the rows (chosen)** | No row of a wrong file is written; memory does not grow with the index | A second read from the object store: the compressed bytes, not decompressed |
| (b) One stream, the digest compared at its end | One read | Rows of a wrong file stand in a generation another run may continue |
| (c) The whole file in memory | As before | Memory grows with the index and with every parse that runs beside it |

**Choice:** (a). An archive without `Acquire-By-Hash` offers an index at its plain path only, a metadata document of at most 128 MiB that
stays in memory; the merge of a virtual repository streams its members' indexes the same way (R-DEB-025). Measured with `main/binary-amd64`
of Debian stable (9.2 MiB, 54 MiB decompressed, 68,829 paragraphs): a parse holds 15 MiB at a batch, 20 MiB before; the time is the same
([test-cost.md](../../developer/test-cost.md#129-what-the-resumed-index-step-of-a-debian-mirror-adds-deb-resume-2026-12-21)).
**Applied:** `fetchIndex` and `checkIndex` of [remote_parse.go](../../../internal/formatdata/deb/remote_parse.go); `discover.OpenArtifact`.

### Q-DEB-182 · A pass lists its indexes, then reads them one by one while the packages of the ones read are stored

Status: **Decided by the development agent on 2026-12-21** (package DEB-RESUME), building the owner's request that a long download is taken
up again without much loss — selected from the options below; it stands until the owner objects. **Built.** R-DEB-024, R-REPO-053,
[Q-ARCH-1483](../architecture.md#q-arch-1483--the-engine-runs-the-index-step-of-a-pass-and-stores-early-what-the-read-indexes-list).

| Option | For | Against |
|---|---|---|
| **(a) The lister names the indexes and reads one per call; the engine stores the packages of the read ones meanwhile, as a head start that decides nothing (chosen)** | The first package follows the first index; every rule of a pass (order of names, counts, failures, bounds) stays with the sweep after the last index | A package's files are looked up twice: early and in the sweep, where a stored file costs no request |
| (b) The names of each index go into the pending names as it is read | One path | A name's versions spread over several indexes, so its plan runs before all of them are known and must run again |
| (c) A job per index | Indexes in parallel | The pass waits for rows other processes write (Q-DEB-91 (b)) |

**Choice:** (a).

- **Order:** the `Packages` and `Sources` indexes in the order of the suites, components and architectures of `deb.mirror`, then the
  translations, which name no package.
- **What waits for the last index:** the names of the pass and `namesDiscovered`, the failures and their attempts, and the choice of
  versions under `maxVersionsPerPackage`; a mirror with that bound stores nothing early
  ([H-4630](../../security/deb-mirror.md#h-4630--a-mirror-with-a-version-bound-stores-its-first-package-after-its-last-index)).
- **What a stopped pass leaves:** parsed indexes, the cursor in the one being read, and stored packages. No name is pending, so the next
  attempt runs the step again: a parsed index costs a look at its row, the cut one goes on at its cursor.

**Applied:** `MirrorIndexes` and `MirrorReadIndex` of [mirror_sync.go](../../../internal/formatdata/deb/mirror_sync.go),
[mirror.go](../../../internal/formats/deb/mirror.go), [indexes.go](../../../internal/mirror/indexes.go).

### Q-DEB-300 · An offline remote's scope is settled by the indexes it stores

Status: **Decided by the development agent on 2026-12-21** (package OFFLINE-NAMES) — selected from the options below; it stands until the
owner objects. **Built.** R-DEB-023, [Q-ARCH-1470](../architecture.md#q-arch-1470--a-name-servers-question-says-whether-the-remote-is-offline).

Context: a suite without a stored release or without parsed rows was undetermined whatever the remote's mode (Q-DEB-41). An offline remote
cannot fetch either, so a first upload beside it was `503 shadow_check_unavailable` while it stayed offline. The rows alone do not tell a
suite of which nothing is stored from a suite whose stored index waits for its parse.

| Option | For | Against |
|---|---|---|
| **(a) An unsettled suite is "not served" when no index file of the scope is stored and none is being parsed (chosen)** | The stored bytes are all an offline remote can serve; a stored index is never passed over | Two more reads, only for an offline remote with an unsettled suite |
| (b) An unsettled suite is "not served" when no release is stored | One read | A stored release whose indexes were never fetched stays undetermined for ever |
| (c) Every unsettled suite of an offline remote is "not served" | No read | A stored index not parsed yet may list the name, and the check would let it be shadowed |

**Choice:** (a). Which files count as a stored index of the scope:

- **The suite's release is stored:** each compression of a `Packages` index in V's components and architectures that this release lists, at
  its plain path or below `by-hash/`, with the listed SHA-256. An index of an earlier release does not count: no parse reads it.
- **No release is stored:** any `Packages` file at a path the scope could have.

Names parsed before decide until the parse of a renewed release ended, for an offline remote too
([Q-REPO-192010](../repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)).

**Applied:** `ServesStoredName` of [remote_names.go](../../../internal/formatdata/deb/remote_names.go), `ServesName` of
[remote_names.go](../../../internal/formats/deb/remote_names.go). What stays undetermined:
[H-4665](../../security/repository-model.md#h-4665--an-offline-debian-or-rpm-remote-whose-stored-index-only-the-upstream-would-make-readable-refuses-a-first-upload-beside-it).

### Q-DEB-301 · An offline remote serves the names of the package files it holds

Status: **Decided by the development agent on 2026-12-21** (package OFFLINE-NAMES) — selected from the options below; it stands until the
owner objects. **Built.** R-DEB-023, R-DEB-025.

Context: a virtual repository lists a remote member's stored package files also where no index is stored. With Q-DEB-300 alone such a
remote would be "not served" for a name its clients install.

| Option | For | Against |
|---|---|---|
| **(a) A live file of the name serves it, unless its recorded suite, component or architecture lies outside V's scope (chosen)** | The check answers what V's clients see; a file of which nothing is recorded counts | One more read, only for an offline remote with an unsettled suite |
| (b) The rows alone decide | One source | A name the virtual repository serves could be shadowed |

**Choice:** (a). **Applied:** the query `DebRemoteHoldsName`.

*Amended on 2027-01-01 by [Q-DEB-105270](#q-deb-105270--a-remote-serves-the-names-of-the-package-files-it-holds-whatever-its-indexes-list):*
the rule holds for every remote and every scope.

### Q-DEB-105270 · A remote serves the names of the package files it holds, whatever its indexes list

Status: **Decided by the development agent** on 2027-01-01 (SRF-DEBHELDNAMECHECK-1) — selected from the options below; it stands
until the owner objects. **Built.** R-DEB-023, R-DEB-025.

Context: a virtual repository lists what a remote member holds also after the upstream dropped the package (R-DEB-025). The check of names
answers for the same virtual repository, so it goes by the same files.

| Option | For | Against |
|---|---|---|
| (a) A name no row of the scope lists is looked up among the files the remote holds, for every remote (chosen) | The check counts what the virtual repository lists; apk, Conda, CRAN and Helm count the same | One read more for a name the rows do not list |
| (b) The rows alone decide where the scope is settled | No further read | The list and the check disagree about a package the upstream dropped |

**Choice:** (a). A file counts by the suite, component and architecture recorded for it, one of which nothing is recorded in every scope
(Q-DEB-301). The look asks no upstream and queues no job, so a question of stored rows alone makes it too; it asks what a virtual repository
lists already, so there a file without a record does not count. A build that keeps listing a file records its suite and component
(`deb_remote_coordinates`), since the file can have been cached while only another suite listed it; its name counts there from that build
on. **Applied:** `ServesName` of
[remote_names.go](../../../internal/formats/deb/remote_names.go), `HoldsName` of
[remote_names.go](../../../internal/formatdata/deb/remote_names.go), `mergeHeld` of
[virtual_held.go](../../../internal/formatdata/deb/virtual_held.go), `RecordHeld` of
[virtual_store.go](../../../internal/formatdata/deb/virtual_store.go). Tests: `TestR_DEB_023_ANameTheRemoteHoldsAFileOfIsServed` (unit), a
subtest of `TestR_DEB_025_AVirtualRepositoryKeepsListingWhatItsRemoteMemberHoldsAfterTheUpstreamDroppedIt` (integration, `debvirtual`),
`TestR_DEB_021_TheFlatDirectoryAndTheFlatRootAreServed` (integration, `debremote`).

### Q-DEB-105280 · The archives of old Debian and Ubuntu releases are presets

Status: **Decided by the development agent** on 2027-01-01 (SRF-DEBARCHIVECHOICE-1) — selected from the options below; it stands
until the owner objects. **Built.** R-DEB-001, R-REPO-062.

Context: an old image or build needs a release its distribution has moved to an archive of its own. Debian's archive is signed by keys that
have expired since, and one of its suites carries a `Valid-Until`.

| Option | For | Against |
|---|---|---|
| (a) Ubuntu's archive is a preset, Debian's a page of the manual | No ring of ended keys in Quader | Debian's remote is set up by hand, with a key from somewhere and two settings found by trial |
| (b) Both are presets; Debian's carries the keys of its old releases and both settings of an archive that no longer changes (chosen) | One click, with keys that are pinned | A ring to ship whose keys are not renewed |
| (c) Neither | Nothing to ship | The official archives are the only well-known ones without a button |
| (d) A kind of preset of its own for ended archives | The list could group them | A second mechanism for two rows |

**Choice:** (b).

| | `debian-archive` | `ubuntu-old-releases` |
|---|---|---|
| Keys | the 4,096-bit keys of 6.0/squeeze to 10/buster from Debian's file of removed keys (thirteen) | Ubuntu's shipped ring |
| `deb.acceptExpiredKeys`, `deb.acceptExpiredReleases` | on | off |
| The connection test asks | `dists/buster/Release` | `dists/eoan/Release` |

- **They follow the live archives** in the list; Debian stays the default. Under the buttons stands, while one of the two is chosen:
  "Releases that no longer get security updates." Their repositories of the project `upstream` say it in the question before they are
  switched on, and **Switch all on** leaves them off (R-REPO-068).
- **The ring is that preset's alone**: no live preset carries it, the connection test offers it to no remote (Q-DEB-76170), and the
  signatures' anchor `debian-archive` is the live ring (R-SIG-017). A key below 4,096 bits is not in it: a suite that only such a key
  signs, or whose signatures are SHA-1 alone (5.0/lenny and older, Ubuntu's oldest), needs a remote set up by hand.
- **The signature is checked as everywhere** (R-DEB-020): an unsigned release and one of another key are refused here too.
- **The expiry test of the shipped keys** does not read this ring; its own pins each fingerprint, the size, and that each key verifies for
  a remote that accepts expired keys.

**Applied:** [format.go](../../../internal/formats/deb/format.go), [archivekeys.go](../../../internal/formats/deb/archivekeys/archivekeys.go),
`OldReleases` of [wellknown.go](../../../internal/wellknown/wellknown.go), `inBulk` of
[terms.go](../../../internal/repository/terms.go), `oldReleasesText` of
[upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts). Tests: the cases of R-REPO-068 in integration
`upstream`, `TestDescriptor`,
`TestR_REPO_062_TheKeysOfDebiansOldReleases`, `TestR_REPO_066_TheProductDeclaresOneRepositoryPerPresetAndTheSystemRepositories`. Both
hosts were read once on 2026-12-31: they answer over `https`; squeeze, wheezy, jessie, stretch and buster each carry a signature that
`gpgv` verifies with a key of the ring.

### Q-REPO-630 · Ubuntu's presets' test asks the release document of the LTS release

Status: **Decided by the development agent on 2026-12-17** (package CT-2), applying the owner's rule that a one-click preset failing its
own test is broken — it stands until the owner objects. Built: `presetProbe` of
[format.go](../../../internal/formats/deb/format.go); `checkPresets` of [catalog.go](../../../internal/formats/catalog/catalog.go) no longer
refuses a preset's probe path for a format without one. Tests: the subtest "a preset of a format without a probe path asks its own, any
other URL the URL itself" of `TestR_REPO_062_RegisterRefusesPresetsThatBreakTheRules` (unit, microseconds).

Context: the format has no probe path, so the upstream test asks the URL, an archive's root. Debian's archives answer it with a listing;
Ubuntu's answer `403` [V-live 2026-12-17] (`archive.ubuntu.com/ubuntu/` and `security.ubuntu.com/ubuntu/`; the security archive's
`dists/` and `pool/` too), which failed the stage Credential with `login_required` for the presets `ubuntu` and `ubuntu-security`. The
release documents answer `200` on all three Ubuntu archives: `dists/noble/Release` on the archive and the ports, `dists/noble-security/Release`
on the security archive.

| Option | For | Against |
|---|---|---|
| (a) Each Ubuntu preset names the release document of the current LTS release as its probe path (chosen) | The first file `apt` reads of a suite, the format's own protocol; all five presets pass | The path names a release: it is changed when noble leaves these archives at its end of life |
| (b) The archive keyring `project/ubuntu-archive-keyring.gpg`, which all three archives answer | Names no release | A file of the archive, not of the APT protocol: the test would not end with a request a client makes |
| (c) A format probe path `dists/` for every archive | One path | The security archive answers it `403`; a mirror without listings too |

**Choice:** (a). Registration now takes a preset's probe path for a format without one; a URL of no preset still asks the URL itself.
The probe reads at most 64 KiB of the document. **Applied in the spec:** R-DEB-001 (the row Upstream presets above),
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062 (a preset's own probe).

### Q-DEB-302 · Debian's files follow the platform's journal, and its own event carries only where a file is listed

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-DEB) — selected from the options below; it stands until the
owner objects. Supersedes the files' part of
[Q-DEB-22](#q-deb-22--deletions-removed-coordinates-and-key-changes-are-journaled-and-the-replay-withholds), the coordinates' part of
[Q-DEB-34](#q-deb-34--trust-narrowings-are-journaled-removed-upstream-keys-and-removed-coordinates) and Debian's part of
[Q-STOR-777](../storage.md#q-stor-777--npm-and-debian-journal-a-restore-from-the-trash-and-its-replay-lifts-the-mark-for-the-same-bytes).
**Built:** no `RemovalJournal` in the descriptor ([format.go](../../../internal/formats/deb/format.go)); `replayCoordinatesChanged` of
[journal_replay.go](../../../internal/formatdata/deb/journal_replay.go);
[00342_deb_replay_index.sql](../../../internal/meta/postgres/migrations/00342_deb_replay_index.sql). R-DEB-009, R-DEB-013, R-DEB-032.

Context: Debian's replay marked a deleted file in place, moved none out of the trash can, and repeated only the removal of a coordinate.
Measured through `quader admin post-restore` on copies of the database: sequences of acts after which APT's view (every suite's signed
index, each pool file) differs from the source's, replay margin 1 s / 10 min.

| | Sequences | Before | After |
|---|---|---|---|
| trash can on | 51 | 22 / 25 | 5 / 5 |
| trash can off | 31 | 13 / 16 | 5 / 5 |

| What differed | Before | After |
|---|---|---|
| in the trash can at the backup, restored after it | missing | served and listed |
| deleted for good, or moved away, and stored again | missing | served and listed (Q-DEB-303) |
| moved from one suite to another, its only one | the file is withheld | listed in the new suite |
| a suite added by the API or a second upload | not listed there | listed |
| acts before the backup, inside the margin | undone | kept (Q-ARCH-1524) |
| stored anew where the backup holds no file: a move's target, other bytes under the same number | missing | the same: the backup has no row of it |
| deleted for good and stored again under other suites | missing | listed in the backup's suites (H-4704) |
| before a worker ran: files an index names and the repository answers 404 for | 18 to 21 | none (Q-ARCH-1526) |

| Option | For | Against |
|---|---|---|
| (a) The platform's journal moves the files; one event of Debian's names every coordinate a file has after a change, and its replay sets them (chosen) | Each entry states the result, so order and repetition do no harm; the hooks keep rows, suites and properties right; a withdrawn file is seen in the trash can | A made-up entry lists a stored file in another suite ([H-4751](../../security/backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)) |
| (b) The platform's journal alone | No handler of Debian's | A package pulled out of `stable` is back in it after a restore |
| (c) Entries of added and removed coordinates | Smaller by some bytes | A lost or repeated entry leaves a wrong sum; a file can end in no suite |
| (d) The platform's entry carries a format's data | One entry per act | The platform's journal learns suites, which only Debian has |

**Choice:** (a). The table `deb_tombstones`, the code `deb_withheld`, the command `quader admin deb reinstate` and the events
`deb.package.restored`, `deb.coordinates.removed` and `deb.reinstate` are gone: the way back is the trash can's. `deb.package.deleted` stays
as an audit event without an entry; it names the package where `artifact.deleted` names a path. Tests:
`TestR_DEB_032_OnlyTheCoordinatesOfAFileAreReplayed`, `TestR_DEB_032_AReplayedChangeKeepsTheBoundsOfARepository` (unit, milliseconds),
`TestR_DEB_032_APostRestoreListsEveryPackageFileAsTheSourceDid` (`deblocal`, about 15 s).

### Q-DEB-303 · Debian journals every stored package file

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-DEB) — selected from the options below; it stands until the
owner objects. **Built:** `StoredJournal` of [format.go](../../../internal/formats/deb/format.go). R-DEB-032.

Context: `StoredJournal` ([Q-ARCH-1523](../architecture.md#q-arch-1523--a-format-may-ask-the-platform-to-journal-each-stored-file)) brings
back a file that was stored again after its deletion. A Debian source accepts that: once the trash can has let a file go, or with the
trash can off at once, the same version is uploaded again, and a move there and back does the same. Measured: a journal object of 335 bytes
for a path of 35 characters and 367 for one of 67; npm's measurement of the same code found no difference in the time of an upload
([Q-NPM-135](npm.md#q-npm-135--npm-journals-no-stored-tarball)). Derived: 10,000 uploads are 10,000 objects and 3.4 to 3.7 MB, one `PUT`
each, and one `GET` each for a replay whose window holds them.

| Option | For | Against |
|---|---|---|
| (a) `StoredJournal` (chosen) | A package republished after its deletion is there after a restore. Measured with the switch off and on, sequences that differ from the source: 8 and 5 of 51 with the trash can, 8 and 5 of 31 without | One small object per upload |
| (b) Not set | No object per upload | The replay of the deletion takes away a package the source serves, and only an administrator who looks into the trash can finds it |
| (c) (a) and an entry of the coordinates with every upload | Also the suites of a file stored again under others | Twice the objects (about 7 MB for 10,000 files) and an audit row more per upload, for a sequence that takes a purge between |

**Choice:** (a). What it leaves is in
[H-4704](../storage.md#h-4704--a-file-stored-again-after-its-deletion-stays-in-the-trash-can-after-a-restore).

### Q-DEB-380 · A DSA key below 2048 bits verifies nothing, the floor of RSA

Status: **Decided by the development agent on 2026-12-24** (SRL-PGP-1) — selected from the options below; it stands until the owner
objects. **Built:** `tooWeak` and `signingKeys` of [certs.go](../../../internal/openpgp/certs.go); unit
`TestR_DEB_020_ADSAKeyBelow2048BitsVerifiesNothing`, `TestR_DEB_020_TheFloorOfAnUpstreamsSigningKey`,
`TestR_TF_016_ADSAKeyOf2048BitsVerifies`. R-DEB-020, R-RPM-017, R-TF-016, R-SIG-015.

Context: the check of an upstream's certificates refused an RSA key below 2048 bits and judged no other algorithm by its strength, so a
DSA key of 1024 bits, about 80 bits of security, verified a remote's index. Every OpenPGP check of an upstream takes its keys from the
one function: the releases of a Debian remote, the metadata of an RPM remote and the providers of a Terraform remote.

| Option | For | Against |
|---|---|---|
| (a) The floor of RSA for every signing key: RSA and DSA from 2048 bits, a DSA subgroup from 224 bits, never ElGamal; checked at the save with the reason and at every verification (chosen) | One rule for every format, no setting. A set saved earlier and the keys a Terraform registry returns are judged too. A DSA key of 2048 bits is as strong as the RSA key accepted beside it | An archive or provider signed only with an old DSA key is refused |
| (b) A DSA key signs nothing | The rule of an artifact's signature details | HashiCorp's registry takes DSA keys from publishers ([terraform.md](terraform.md)) and Terraform verifies them, so Quader would refuse a provider the client installs |
| (c) As (b), with DSA allowed for Terraform | Refuses nothing Terraform takes | A second rule and a parameter, and a key of any size again |

**Choice:** (a). The signature details of an artifact stay as they are: a DSA signature is shown there as a weak algorithm
([signatures.md](../signatures.md) R-SIG-013).

### Q-DEB-1170 · A package file the upload refuses is marked at its fill and stays in the remote

Status: **Decided by the development agent on 2026-12-25** (package SRL-COPYREAD-1, SR-235 of the security review) — selected from the
options below; it stands until the owner objects.

**Built:** `InspectFill` and `markUnread` of [remote_fill.go](../../../internal/formats/deb/remote_fill.go), `commitFill` of
[hooks.go](../../../internal/formats/deb/hooks.go); the refusal is the platform's ([Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)). Test:
`TestR_DEB_036_AStoredPackageFileHasTheVersionItsOwnControlDataDeclares` (unit, milliseconds, packages of a few hundred bytes).

Context: a remote stores and serves a package file whose control archive Quader's reader refuses, and describes it by its index row
(R-DEB-037). A copy took every described file, so a local repository listed, in an index it signs, a file its own upload answers `422`.

| Option | For | Against |
|---|---|---|
| (a) The fill, which runs the upload's reader anyway, marks the file `deb.unread` with the refusal's code; the platform refuses its copy (chosen) | No byte read at the copy, no migration, the pattern of the other formats | A package with an unusual compression that the upload refuses cannot be promoted, as it cannot be uploaded |
| (b) A column the describe job writes | Typed | A schema change, and the job repeats what the fill decided |
| (c) The copy opens the control archive | No mark | R-STOR-019 reads no byte at a copy |
| (d) A documented gap | No code | Q-STOR-741 stays untrue for Debian |

**Choice:** (a). A file no index lists is marked too. A file fetched again with bytes the reader takes loses the mark. A copy of a file whose
row the describe job has not written still answers `not_described_yet` first.

**Applied in the spec:** R-DEB-006, R-DEB-037, Q-DEB-158.

### Q-DEB-1320 · A signature of a configured key too weak to trust says so, by the key's name

Status: **Decided by the development agent on 2026-12-25** (package SRF-WEAKKEYTEXT-1) — selected from the options below; it stands until the
owner objects. **Built:** `refusedSigner` of [certs.go](../../../internal/openpgp/certs.go), `ReasonWeakKey` of
[verify.go](../../../internal/openpgp/verify.go); unit `TestR_DEB_020_ADSAKeyBelow2048BitsVerifiesNothing`.

Context: the floor of [Q-DEB-380](#q-deb-380--a-dsa-key-below-2048-bits-verifies-nothing-the-floor-of-rsa) also holds for keys that are already
stored. A signature of such a key read "a signature names no configured key", while the key stood in the settings; and a save refused it with
the words for a text that is no key.

| Option | For | Against |
|---|---|---|
| (a) A reason of its own, `weak_key`: at a verification with the key's user ID and what is wrong with it, at a save as the field's reason (chosen) | The administrator reads which key to replace and why; one word for one rule | One more value of the metric's label |
| (b) `key_invalid`, as for an expired key | No new value | An expired key and a weak one need different acts |
| (c) A warning on the repository while its set holds a weak key | Seen before a release fails | A state and a screen for sets saved before the rule |

**Choice:** (a). A key without a user ID is named by its fingerprint. A verification that meets several failures names an expired or revoked key
and a signature that does not verify before the weak key. The field's sentence names no algorithm: "Use a stronger key: this one is too weak to
trust, by its type or its length."; the server's `detail` holds the rule that refused it. **Applied in the spec:** R-DEB-020, Q-DEB-72;
[rpm.md](rpm.md) R-RPM-017; [signatures.md](../signatures.md) R-SIG-015.

### Q-DEB-2720 · A local Debian repository stores what its index build writes and its virtual repositories read

Status: **Decided by the development agent on 2026-12-25** (package SRF-DEBROOTSUM-1) — selected from the options below; it stands until
the owner objects.

**Built:** `Listed` and `MaxStoredFields` of [control.go](../../../internal/formats/deb/control/control.go), `Paragraph` of
[packages.go](../../../internal/formats/deb/index/packages.go), [bounds.go](../../../internal/formatdata/deb/bounds.go), migration
[00362_deb_index_sums.sql](../../../internal/meta/postgres/migrations/00362_deb_index_sums.sql). Tests: R-DEB-007, R-DEB-009, R-DEB-032.

Context: the build validates what it writes, and a virtual's merge holds what it reads to bounds of memory and time. Nothing held the
writes to either: a holder of `deploy` could store what the suite's build or a virtual above it then refused. The suite kept its last
generation (R-DEB-010), and the publisher was told nothing.

**What holds the writes to the readers**

| Option | For | Against |
|---|---|---|
| **(a) A paragraph is held at the upload, a suite's architectures and an index's sums at every write that adds to them (chosen)** | Who can act is told; no reader changes; the rule of RPM ([Q-RPM-4250](rpm.md#q-rpm-4250--a-local-root-lists-no-more-than-quaders-readers-take-of-one-root)) | An index can be full |
| (b) The merge drops the byte bound for a local member | It reads a stream, so the bytes cost it no memory | It keeps every package's hash, so the count stays bounded; the publisher still learns nothing |
| (c) The build leaves out what it cannot write | No suite stops | A stored file missing from its index without a word |

**The numbers** are the merge's: all of the bytes it reads of a member's index (`maxIndexRead`, 1 GiB), half of the packages it keeps for
all members (`index.MaxMergedParagraphs`), so that one full member leaves the others as much room. The main index of a large distribution stands far below
[V, measured 2026-12-25 with the upload's code over a copy of its `Packages`]:

| What is counted | The index | The bound | Factor |
|---|---|---|---|
| Packages, 33,694 of them `all` | 68,829 | 500,000 | 7.3 |
| Bytes | 53,193,434 | 1,073,741,824 | 20.2 |
| Most fields of a stored paragraph | 24 | 508 | 21 |

Not measured: an index that keeps every version of its packages.

**Where the sums are written**

| Option | For | Against |
|---|---|---|
| **(a) In the pre-commit step that raises the suites, in Go (chosen)** | The suites' rows serialize the writers, so the sums are exact; the rows are held for the commit only (Q-DEB-157) | One statement more while they are held |
| (b) A trigger on `deb_coordinates` | No writer can forget it | Holds the row of the sums from the hook to the commit, what Q-DEB-157 ended for the suites |
| (c) A count at each write | No column, no table | Reads every file of the suite per upload |

The components and the architectures of a suite are counted from the same rows. The upload and the copy ask once more before anything is
stored, without a lock.

**What the sums count**

| Option | For | Against |
|---|---|---|
| **(a) The rows, live or in the trash can (chosen)** | One truth; a restore from the trash changes no number and is never refused | A deleted file counts until it is removed for good, which the refusal says |
| (b) Live files | A deletion helps at once | The hook of a permanent removal runs after the item is gone and cannot tell which it was: a second mark of liveness, which can drift from the item's |

**The answers:** a full index is `409` `deb_index_full`, the state of the repository, ended by a removal. The architectures answer 422
like the suites and the components beside them (Q-DEB-49).

**Choice:** (a) in each.

- **The replay of a restore** adds to the sums and is not held to the size of an index: it repeats what the source took, in an order that
  may pass it on the way.
- **A change of `deb.architectures`** is held to the suite's bound too, and like one of `compression`, `origin` or `label` raises every
  suite, so the indexes follow the settings (R-DEB-008).

**Applied in the spec:** R-DEB-005, R-DEB-006, R-DEB-007, R-DEB-008, R-DEB-009, R-DEB-010, R-DEB-013, R-DEB-032, R-DEB-034.

### Q-DEB-1321 · The connection test of a Debian remote judges its upstream keys

Status: **Decided by the development agent on 2026-12-25** (package SRF-TESTEXPIRED-1) — selected from the options below; it stands until the
owner objects. **Built:** [remote_probe.go](../../../internal/formats/deb/remote_probe.go), `signature` of
[probe.go](../../../internal/proxy/upstream/probe.go), `Step.Skip` of [conntest.go](../../../internal/outbound/conntest.go). Tests:
`TestR_DEB_020_R_UI_288_TheConnectionTestsStageSignature`, `TestR_UI_288_AFormatsSignatureStageWithNothingToCheckIsSkipped`, a case of
`TestR_DEB_020_TheKeysAreCheckedWhenTheyAreSavedAndTheirFingerprintsShown` (integration `debremote`).

Context: the test of a Debian remote ended with the stage Format and never read `deb.upstreamKeys`, so a remote whose only key had expired
passed it and answered `502` to every client. The test asks the archive's address, which names no suite; only Ubuntu's presets ask a
suite's `Release` (Q-REPO-630).

| Option | For | Against |
|---|---|---|
| (a) The platform's stage Signature: the keys are judged always, a `Release` the test asked is verified with `Release.gpg`, and the stage is skipped with why where nothing asked is signed (chosen) | The stage RPM and Alpine have; it never says "passed" of a signature nobody checked | A wrong key of another archive is found only at the first fetch, except on Ubuntu's presets |
| (b) The stage passes where nothing asked is signed | No skipped stage | It reads as a verified signature |
| (c) The test asks for a suite to verify | Every archive's signature is checked | One more field, or a guess at a suite the archive may not have |

**Choice:** (a). A format that names a file's signature by a suffix is handed neither body nor signature where the test asked the address
itself, and its stage is skipped once the format has nothing against the settings. Which suite the test asks is
[Q-DEB-76160](#q-deb-76160--the-connection-test-asks-a-release-so-that-a-key-that-is-not-the-archives-fails-it)'s.
**Applied in the spec:** R-DEB-020, [api-and-ui.md](../api-and-ui.md) R-UI-288, [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-024.

### Q-DEB-6670 · The scripts of a package are read once by the job that reads its contents

Status: **Decided by the development agent on 2026-12-26** (package GAP-98) — selected from the options below; it stands until the owner
objects. **Built:** R-DEB-3980.

Context: the owner decided on 2026-12-26 that a Debian version's page names the scripts it runs as root and shows their text. An upload
reads only `control` of the archive that holds them, and a cached file has no upload.

| Option | For | Against |
|---|---|---|
| (a) The job `deb-contents` reads them in its pass and keeps them as derived rows (chosen) | One reader for local and cached files, queued already by every writer; the page and the Bastion read rows and no blob; no backup carries them | At most 640 KiB of script per package file in the database, in practice a few KiB or nothing |
| (b) The operation reads the stored file when the page asks | No storage | A request inflates an archive of untrusted bytes in the API's process; a Bastion holds documents and no blobs |
| (c) The upload keeps them in `deb_binaries` | It walks the control archive already | A cached file has no upload; every index build reads that row |

**Choice:** (a). **Applied in the spec:** R-DEB-007, R-DEB-039, R-DEB-3980.

### Q-DEB-6671 · A script is kept whole up to 128 KiB, and above it only named

Status: **Decided by the development agent on 2026-12-26** (package GAP-98) — selected from the options below; it stands until the owner
objects. **Built:** `Max` of [scripttext.go](../../../internal/formats/scripttext/scripttext.go), the bound of every format's scripts.

Context: the bound was counted. Of a sample of a public mirror on 2026-12-26, 60 packages picked as those most likely to carry long scripts,
59 could be measured; they hold 241 scripts:

| Script | Count | Median | Largest | Over 32 KiB | Over 64 KiB |
|---|---|---|---|---|---|
| `config` | 38 | 1,423 B | 50,691 B | 2 | 0 |
| `preinst` | 42 | 494 B | 21,002 B | 0 | 0 |
| `postinst` | 59 | 5,817 B | 53,743 B | 2 | 0 |
| `prerm` | 45 | 588 B | 21,318 B | 0 | 0 |
| `postrm` | 57 | 1,896 B | 4,555 B | 0 | 0 |

| Option | For | Against |
|---|---|---|
| (a) 128 KiB, whole or not at all (chosen) | More than twice the longest script of the sample | Up to 640 KiB of script in one answer |
| (b) 64 KiB, the bound of the changelog and the copyright | One number for every text | The longest script of a sample of 59 packages already fills four fifths of it |
| (c) 1 MiB, the bound of `control` | No real script is left out | Megabytes of text in one answer and one page |
| (d) The first part of a longer script | Something to read | A script cut in the middle reads as if it ended there |

**Choice:** (a). **Applied in the spec:** R-DEB-034, R-DEB-3980.

### Q-DEB-6672 · The scripts are a member of the contents, their names one of the version's metadata

Status: **Decided by the development agent on 2026-12-26** (package GAP-98) — selected from the options below; the names in `metadata`
stand until the owner objects. The member of the contents is superseded by an operation for every format,
[Q-API-60450](../api-and-ui.md#q-api-60450--the-scripts-of-a-package-file-have-an-operation-of-their-own) (2026-12-29).

| Option | For | Against |
|---|---|---|
| (a) `maintainerScripts` in the contents, the names in `metadata` (chosen) | The page loads both already; the Bastion's page works with the documents it has; the copy action needs the whole text in the page | The texts travel with every page of the file list, as the changelog does |
| (b) A route per script, `text/plain` | Fetched only when opened | A second way to show untrusted text in a browser, and a new document at the Bastion |

**Choice:** (a). The member stands in every state of the data archive, with a state of its own. **Applied in the spec:** R-DEB-039,
R-DEB-3980, [api-and-ui.md](../api-and-ui.md) R-API-029.

### Q-DEB-6673 · A script is a fact of the artifact, not wiki content

Status: **Decided by the development agent on 2026-12-26** (package GAP-98) — selected from the options below; it stands until the owner
objects.

| Option | For | Against |
|---|---|---|
| (a) Who reads the version reads its scripts (chosen) | They say what the package does on the reader's machine; hiding them would hide what they install | Prose in a script's comments passes the wiki level |
| (b) Wiki content, as the changelog (Q-DEB-143) | One rule for every text of the package | A repository without a public wiki would not say what its packages run |

**Choice:** (a). **Applied in the spec:** R-DEB-3980.

### Q-DEB-6674 · The script `config` is one of them; triggers, templates and lists are not

Status: **Decided by the development agent on 2026-12-26** (package GAP-98) — selected from the options below; it stands until the owner
objects.

| Member | Shown | Why |
|---|---|---|
| `preinst`, `postinst`, `prerm`, `postrm` | yes | the owner's decision |
| `config` | yes | debconf runs it as root before the installation: the same fact |
| `templates`, `md5sums`, `conffiles`, `shlibs`, `symbols` | no | data; they run nothing |
| `triggers` | no | a declaration: the script it starts is another package's, whose page names it |

**Choice:** as the table says. **Applied in the spec:** R-DEB-3980.

### Q-DEB-6675 · The page says which scripts run and when, and judges none

Status: **Decided by the development agent on 2026-12-26** (package GAP-98) — selected from the options below; it stands until the owner
objects.

| Option | For | Against |
|---|---|---|
| (a) The names, when they run and their text (chosen) | Every word is a fact of the package | The reader judges for themselves |
| (b) A mark for scripts that hold only a packaging helper's standard parts | Fewer to read | A helper's marks are comments anyone can write; the format has no such fact |
| (c) A level of risk | A quick answer | A script is ordinary; Quader does not know what it does |

**Choice:** (a). **Applied in the spec:** R-DEB-3980.

### Q-DEB-6676 · A script is shown as plain text in the order of its bytes, and what was left out is counted

Status: **Decided by the development agent on 2026-12-26** (package GAP-98) — selected from the options below; it stands until the owner
objects. **Built:** `Of` of [scripttext.go](../../../internal/formats/scripttext/scripttext.go), for every format.

| Question | Choice | Why |
|---|---|---|
| Rendering | plain text, left to right; no markup, no link, no colours | nothing in it can become an element of the page |
| Characters that change the reading direction | left out, counted, said in the opened row | the text reads in the order it runs |
| Other control characters | left out, counted | an escape sequence acts in a terminal it is pasted into |
| A line that is not UTF-8 | read as ISO-8859-1, as the changelog's | older packages name people so |
| Characters without width, letters that look alike | shown as they are | they cannot be told from meant ones ([deb-contents.md](../../security/deb-contents.md)) |
| The copy action | the whole kept text | what is copied is what is shown |

**Applied in the spec:** R-DEB-3980.

### Q-DEB-6677 · Every stored package file is read again once for its scripts

Status: **Decided by the development agent on 2026-12-26** (package GAP-98) — selected from the options below; it stands until the owner
objects. **Built:** `ContentsReader` 2 of
[contents.go](../../../internal/formatdata/deb/contents.go).

| Option | For | Against |
|---|---|---|
| (a) The reader's version is raised, and the task `describe` reads every file again (chosen) | The mechanism of R-DEB-039, nothing new; a version says "being read" until then and never "none" | Every data archive is read a second time |
| (b) A job that reads only the control archives of stored files | Fewer bytes | Code for one release |

**Choice:** (a). **Applied in the spec:** R-DEB-039, R-DEB-3980.

### Q-DEB-7390 · Switching `acceptExpiredKeys` off verifies the releases of expired keys again

Status: **Decided by the development agent on 2026-12-26** (package SRF-EXPIREDARCHIVE-1) — selected from the options below; it stands until
the owner objects. **Built:** `debKeysDistrusted` of [validate_deb.go](../../../internal/repository/validate_deb.go), `signerIsCurrent` of
[remote_store.go](../../../internal/formatdata/deb/remote_store.go). Tests: `TestR_DEB_020_AnExpiredKeyVerifiesTheReleaseOfAnArchive`, the case of
integration `debremote` named in R-DEB-020.

Context: a stored release is served as long as the fingerprint in `verified_by` stands (Q-DEB-42). The setting itself is
[Q-RPM-14500](rpm.md#q-rpm-14500--a-remote-of-an-archive-accepts-keys-that-have-expired-since-by-a-setting-of-its-own).

| Option | For | Against |
|---|---|---|
| (a) The change clears `verified_by` of what a key that has expired verified, as the removal of that key does, and the job verifies it again (chosen) | Off means off at once, through the path a removed key takes | The stored release answers 502 until a valid key verifies it |
| (b) It holds for the next fetch only | Nothing to build | A release goes on being served that the settings no longer accept |

**Choice:** (a). A fill or a re-verification that began under the setting records nothing once it is off (as Q-DEB-133). The keys stay in the
set, so nothing is journaled as removed; the setting itself is no narrowing the journal replays, so a restore to a point before the change
brings it back with its warning. An RPM remote verifies a stored pair again because the sum it is held under covers the setting.
**Applied in the spec:** R-DEB-020, R-RPM-017.

### Q-DEB-11860 · A pool file's name is read whatever its case

Status: **Decided by the development agent on 2026-12-26** (package GAP-41) — selected from the options below; it stands until the owner
objects. **Built:** `fileForm`, `isBinaryPackage` of [paths.go](../../../internal/formats/deb/paths.go).

Context: a remote's rules decide a file by the package its name gives (R-DEB-036). A name that gives none passed every rule, also one that
differs from a package file's by its case alone, which an upstream that ignores case answers with the file.

| Option | For | Against |
|---|---|---|
| (a) The architecture and the extension are read whatever their case (chosen) | Another spelling of a file meets the file's rules; no archive loses a file | A package under a name of the archive's own needs (d) |
| (b) With any rule, every pool file whose name does not have the form is refused | Nothing passes the rules | Refuses `apt-get source` (R-DEB-029) and every file of the archives below, also of a package a rule allows |
| (c) (b) for binary packages only | `apt-get source` keeps working | The same archives fail as soon as one rule is set |
| (d) A name of another form is decided by the package its index row lists | Decides every listed file rightly | A column more in the item lookup's statement, a migration, and an answer for a file no index lists: a change of its own, built since ([Q-DEB-17210](#q-deb-17210--a-package-file-of-another-name-is-decided-by-the-package-its-index-or-its-control-data-names)) |

**Choice:** (a). The version keeps its case, as dpkg tells `1.0A` from `1.0a`; a package name in capitals is no Debian name and answers 404
(R-DEB-003). Measured once on 2026-12-24 over the indexes of 40 public archives: none of the 1,576 files of Elastic's archive has the
form (their names hold no `_`), and 898 of Grafana's 2,537, 18 of Brave's 266, both of 1Password's 2 and one of TeamViewer's 79 lack it; the other archives' package files all have it, and none of the 115,672 files of Debian's `Sources` does.
**Applied in the spec:** R-DEB-003, R-DEB-036.

### Q-DEB-12660 · A mirror keeps the `dep11` and `cnf` files its releases list, without a setting

Status: **Decided by the development agent on 2026-12-26** (package GAP-74) — selected from the options below; it stands until the owner
objects. **Built:** `scopeExtras` of [mirror_sync.go](../../../internal/formatdata/deb/mirror_sync.go). Tests:
`TestR_DEB_024_AMirrorKeepsTheFilesOfDesktopsAndCommandNotFound`, a case of integration `mirror` named in Mirror discovery.

Context: `apt-get update` of a desktop asks for `dep11` files, of an Ubuntu machine for `cnf` files, whenever the release lists them. A
mirror that lacks them makes the update report errors while the upstream is away, although every package installs.

| Option | For | Against |
|---|---|---|
| (a) The metadata and commands of the named components and architectures and the icons, always (chosen) | An update succeeds offline on desktops and on Ubuntu; nothing to know or to switch | A mirror for servers alone stores a few files nobody asks for |
| (b) The same behind a setting | A mirror for servers stays without them | A setting for a few files; whoever does not find it meets the errors offline |
| (c) Everything below `dep11/` and `cnf/` | No list of names | Other architectures' files, which the mirror's packages do not match |

**Choice:** (a). The icon sizes are a fixed list, so a release cannot add to it; a size outside it stays pull-through. `Contents-*`
stays out: only a client with `apt-file` asks for it ([H-628](#h-628--an-offline-mirror-fails-the-update-of-a-client-with-apt-file)).
**Applied in the spec:** R-DEB-024, [Mirror discovery](#mirror-discovery).

### Q-DEB-17210 · A package file of another name is decided by the package its index or its control data names

Status: **Decided by the development agent on 2026-12-26** (package SRF-DEBNAMEFORM-1) — selected from the options below; it stands until
the owner objects. **Built:** `FileSubject` of [servefacts.go](../../../internal/servefacts/servefacts.go), `Set.DecideFile` of
[rules.go](../../../internal/remotecuration/rules/rules.go), `holdUndecided` of
[delivery_file.go](../../../internal/formathost/delivery_file.go), migration 00374.

Context: some archives name their package files in a form of their own ([Q-DEB-11860](#q-deb-11860--a-pool-files-name-is-read-whatever-its-case)).
Such a name gives no package, and a file without one passed every rule, in `onlyAllowed` too.

| Option | For | Against |
|---|---|---|
| (a) The package is read where the version is: the item lookup's facts for a stored file, the gate's row for another (chosen) | No statement more; a refused file is not fetched | A column of `live_item` |
| (b) The path is looked up in the rows when a request asks | No column | A second statement for every download (R-ARCH-027), and nothing for a stored file whose rows went |
| (c) The package is recorded with the item at the fill alone | The file's own word | Every refused file is fetched first |

A file no index lists:

| Option | For | Against |
|---|---|---|
| (d) Refused in `onlyAllowed`; with a block it is fetched, held back and decided by its control data (chosen) | Nothing passes a rule; a client with older lists than the remote's still gets what no rule blocks | One fetch of a file that may be refused |
| (e) Refused in `onlyAllowed`, delivered otherwise | Less code | A blocked package's earlier file passes once |
| (f) Refused in every mode | Least code | Fails a client with older lists, for a package no rule names |

**Choice:** (a) and (d). Every archive of the measurement keeps working: its names were read from the `Filename` of the archives' own
indexes, so each has a row. A client that asks before the index is parsed waits for the parse (R-DEB-022). A name that ends with no
architecture asks the indexes of all of them, at most once per not-found period.
**Applied in the spec:** R-DEB-003, R-DEB-022, R-DEB-036, [architecture.md](../architecture.md) R-ARCH-008.

### Q-DEB-17220 · A package file below dists/ is delivered as one of the pool

Status: **Decided by the development agent on 2026-12-26** (package SRF-DEBNAMEFORM-1) — selected from the options below; it stands until
the owner objects. **Built:** `distsPackage` of [paths.go](../../../internal/formats/deb/paths.go), the route `deb.dists.file`,
`isMemberPackage` of [handlers_virtual.go](../../../internal/formats/deb/handlers_virtual.go).

Context: some archives keep their package files below `dists/<suite>/`, beside the indexes. A remote took such a path for an index file the
release does not list and answered 404 `deb_not_in_release`, so nothing of the archive could be installed through it (reproduced on
2026-12-26 against a built archive). A virtual repository listed such a file, and a file of a flat member, and answered 404 for its member path.

| Option | For | Against |
|---|---|---|
| (a) A `.deb`, `.udeb` or `.ddeb` below `dists/` is a package file, wherever it stands (chosen) | The path alone decides (R-ARCH-008); an index never has such a name; every check of a pool file holds | A route more, disjoint from the others by the file name |
| (b) Only a path a parsed index lists | Nothing unlisted is asked upstream | Classification would need stored state, against R-ARCH-008 |
| (c) Only `dists/<suite>/pool/` | A narrower pattern | An archive that keeps the files beside their index stays unusable |

**Choice:** (a). The digest of the index row, the control data, the delivery rules, the cache-fill check and the probe of a `HEAD` are those of
a pool file, and the member path of a virtual repository admits a package file outside `pool/`. By-hash paths and `*.diff/` directories stay
what they were. A local or virtual repository has no package file below its own `dists/`.
**Applied in the spec:** R-DEB-003, R-DEB-021, R-DEB-022, R-DEB-027, [storage.md](../storage.md) R-STOR-071,
[repositories-and-proxy.md](../repositories-and-proxy.md).

### Q-DEB-17230 · The package of a removed cached file is read from its version

Status: **Decided by the development agent on 2026-12-26** (package SRF-DEBNAMEFORM-1) — selected from the options below; it stands until
the owner objects. **Built:** `removeCached` of [hooks.go](../../../internal/formats/deb/hooks.go), `RemoteStore.PackagesOfVersions`,
the statement `DebRemotePackagesOfVersions`.

Context: a remote records a cached file under the package its control data names. The removal looked the package up by the file's name, so the
version of a file whose name says none, or another, stayed in the list without a file (reproduced on 2026-12-26).

| Option | For | Against |
|---|---|---|
| (a) The package is read from the version the file belonged to (chosen) | Right for every name; no change of the schema | One statement by primary key in the removal's transaction |
| (b) The control data of the stored file is read again | No statement | Reads the object store in a transaction; a file whose control data does not read has none |
| (c) The package is read from the file's row of `deb_binaries` | No join | A job writes the row later; a file removed before has none |

**Choice:** (a). The packages of one removal are locked in the order of their names.
**Applied in the spec:** R-DEB-037.

### Q-DEB-23060 · A remote of an archive takes releases past their `Valid-Until` by a setting of its own

Status: **Decided by the development agent on 2026-12-27** (package SRF-DEBVALIDUNTIL-1) — selected from the options below; it stands until
the owner objects. **Built:** `CheckValidUntil` of [release.go](../../../internal/formats/deb/release/release.go), the one function every
place asks; `checkExpiredReleasesAccepted` of [validate_deb.go](../../../internal/repository/validate_deb.go). Tests:
`TestR_DEB_019_AReleasePastItsValidUntilIsRefusedUnlessTheRemoteTakesIt`, `TestR_DEB_019_ARemoteOfAnArchiveServesReleasesPastTheirValidUntil`
(integration `debremote`), `TestR_DEB_024_AMirrorPlansNothingOfAReleasePastItsValidUntilUnlessItIsTaken` (integration `mirror`).

Context: a remote with keys refused every release past its `Valid-Until`, so a dated copy of a suite, or one its archive no longer renews,
could be served only by giving up the signature check.

| Option | For | Against |
|---|---|---|
| (a) `deb.acceptExpiredReleases`, off by default, needs keys, a standing warning (chosen) | Each setting says one thing ([Q-RPM-14501](rpm.md#q-rpm-14501--the-setting-is-named-by-the-check-it-relaxes-not-archive)): a dated copy of a living suite has a passed date and a valid key | A second checkbox in the advanced settings |
| (b) Fold it into `acceptExpiredKeys` | One checkbox | Reverses Q-RPM-14501 for one format; who needs one of the two waives both |
| (c) Read the date for mirrors and virtual repositories alone | No setting | A living suite loses the check that notices a held-back release, and the archive still cannot be mirrored |

**Choice:** (a). The pair, a mirror's pass and a virtual repository's build read the date at each use. Switching it off has the stored releases
judged again by the remote's job: one whose date has passed is served no more once the job has run ([Q-DEB-91000](#q-deb-91000--switching-acceptexpiredreleases-off-leaves-the-mark-to-the-stored-releases-within-their-date)).
A release whose date passes while it is stored, with the setting off, stays served until the upstream answers with another.
**Applied in the spec:** R-DEB-008, R-DEB-019, R-DEB-020, R-DEB-024, R-DEB-025.

### Q-DEB-23061 · A member that takes releases past their `Valid-Until` gives the virtual repository no date

Status: **Decided by the development agent on 2026-12-27** (package SRF-DEBVALIDUNTIL-1) — selected from the options below; it stands until
the owner objects. **Built:** `admitRelease` of [virtual_build.go](../../../internal/formatdata/deb/virtual_build.go). Test:
`TestR_DEB_025_TheEarliestValidUntilIsCarriedOver` (integration `debvirtual`).

Context: a virtual repository's `Release` carries the earliest `Valid-Until` of its members (Q-DEB-32). A passed one would have every client
refuse the virtual repository.

| Option | For | Against |
|---|---|---|
| (a) The member gives no date while the setting is on (chosen) | The merged `Release` does not change on the day the member's date passes | A date still ahead no longer bounds the virtual repository; the other members' dates do |
| (b) Only a passed date is left out | The date holds until it passes | The merged `Release` has to change on that day without a change upstream; clients refuse it until it is built again |

**Choice:** (a). **Applied in the spec:** R-DEB-025.

### Q-DEB-23062 · The connection test states the `Valid-Until` and fails on one that has passed

Status: **Decided by the development agent on 2026-12-27** (package SRF-DEBVALIDUNTIL-1) — selected from the options below; it stands until
the owner objects. **Built:** `judgeValidUntil` of [remote_probe.go](../../../internal/formats/deb/remote_probe.go). Test:
`TestR_DEB_020_R_UI_288_TheConnectionTestStatesTheValidUntil`.

Context: the stage Signature passed on a release the first fetch refuses for its date.

| Option | For | Against |
|---|---|---|
| (a) The stage fails with `valid_until_passed` and names the setting; with the setting of the form on it passes and says so (chosen) | The test says what a fetch does (R-UI-288) | None found |
| (b) The stage passes with a warning | The connection does work | The saved remote answers 502 after a passed test |

**Choice:** (a). The date is read where the test asks a suite's `Release` (Q-DEB-76160); a test of the archive's address knows no suite, and
the first fetch's refusal then names the setting. **Applied in the spec:** R-DEB-020,
[api-and-ui.md](../api-and-ui.md) R-UI-288, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-024.

### Q-DEB-30090 · A Debian remote names the suites it holds with the end of life of their releases

Status: **Decided by the development agent** on 2026-12-27 (package GAP-30) — selected from the options below; it stands until the owner
objects. Built: `UpstreamIndexService` of [index_state.go](../../../internal/api/v1/index_state.go), `debIndex.Upstream` of
[wire_deb_api.go](../../../internal/app/wire_deb_api.go), `DebRemoteStoredReleases` of
[deb_remote.sql](../../../internal/meta/postgres/queries/deb_remote.sql),
[repository-upstream-index.ts](../../../web/src/app/features/repositories/repository-upstream-index.ts). Tests:
`TestR_API_090_OnlyARepositoryWithAnIndexOfItsOwnHasAState` (unit), `TestR_DEB_014_ARemoteNamesTheSuitesItHoldsWithTheirReleases`
(integration `debremote`), `repository-upstream-index.spec.ts` (web unit).

Context: the end of life of a suite's release stood in the index state, which a remote did not have. Its page never said that the release
of a suite it caches has ended.

| Option | For | Against |
|---|---|---|
| (a) `GET …/index` of a Debian remote answers an own list `upstream`: suite, the upstream's `Date`, when it was stored, the release (chosen) | One read and one section, **Indexes**, for every class; no value a remote does not have | The answer has a second list |
| (b) The suites as `units` | One list | A change number, a generation and a build state would be invented; a client could wait for them |
| (c) An operation of its own below `/deb/` | `GET …/index` unchanged | A second read and a second section for the same question |

**Choice:** (a).

| Question | Answer |
|---|---|
| Which suites | those whose release document (`InRelease`, or `Release` with its signature) the remote stores now, at most 1,000, by name; a suite removed from the cache leaves the list |
| Which release | the codename rule of [Q-VULN-340](../vulnerability-scanning.md#q-vuln-340--a-charts-kubeversion-is-read-from-its-facts-and-a-debian-suite-is-judged-by-its-codename); `stable`, `sid` and an own name have none and show a dash |
| Who reads it | `read` on the repository, as every index state |
| `waitFor` | `422 validation_failed`: a remote has no change number |
| Other formats | an RPM remote lists its folders ([Q-RPM-27610](rpm.md#q-rpm-27610--a-remote-names-the-folders-it-holds-with-their-revision-and-a-refusal)); the remote of Alpine and every other format answers `422 not_applicable` |
| The screen | the section **Indexes** of the settings: **Suite**, **End of life**, **Published**, **Stored**, read again by itself (R-UI-213); no rebuild |

**Applied in the spec:** R-DEB-014, R-DEB-030, Q-DEB-101; [api-and-ui.md](../api-and-ui.md) R-API-090, R-UI-291;
[repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-647.

### Q-DEB-37510 · The rollback floors survive a restore without remote caches, and a release below one is refused where none is stored

Status: **Decided by the development agent** on 2026-12-27 (package GAP-2) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-019, R-DEB-024, R-DEB-025, R-DEB-032; amends [Q-DEB-42](#q-deb-42--after-a-key-change-releases-are-re-verified-from-their-bytes-or-fetched-without-validators-a-verified-release-sets-a-floor).

Context: the floor stood in the row of the stored release, a cache row. A restore without remote caches deleted it, and the first release
stored afterwards was taken however old it was. With the floor kept, the fill's "keep the stored document" had none to keep, and the engine
then stores the one it fetched.

| Question | Option | For | Against |
|---|---|---|---|
| Where the floor lives | **(a) A table of its own, `deb_remote_floors`, which the purge leaves (chosen)** | One row per release directory; what a restore keeps is told by the table | A table more |
| | (b) The purge keeps the release rows and empties them | No table | A row would name a document and files the remote does not hold |
| | (c) A setting of the repository | Restored with it | Every verified release would write the repository's document |
| An older release while the remote stores none | **(a) 502 `deb_release_invalid`; nothing is stored (chosen)** | The rule of the pair ([Q-DEB-173](#q-deb-173--a-release-pair-is-served-only-under-the-decision-its-record-returns)) for every document | The directory serves nothing until the upstream is as new as the floor again |
| | (b) Store and serve it | The directory works | The rollback the floor is there to refuse |

**Choice:** (a) for both. The same holds after the cache cleanup removed an unused release document. The two readers of the refusal name it: a
mirror's pass notes `release_rollback: <suite>` and goes on with the other suites, and a virtual repository's build fails with
`member_rollback`. That reason does not say whether the virtual repository's own record or the member's floor refused the release, so its help
is true for both: wait for a newer release first, then take the member out and add it back, and where the build fails again, a new remote
repository, which starts without a floor. A floor holds for one address since
[Q-DEB-45090](#q-deb-45090--a-rollback-floor-belongs-to-the-address-its-release-was-verified-from).

**Applied:** migration [00386_deb_remote_floors](../../../internal/meta/postgres/migrations/00386_deb_remote_floors.sql), `record` of
[remote_store.go](../../../internal/formatdata/deb/remote_store.go), `OnFill` of [remote.go](../../../internal/formats/deb/remote.go),
`notedRefusal` of [mirror_sync.go](../../../internal/formatdata/deb/mirror_sync.go), `refusedRelease` of
[virtual_build.go](../../../internal/formatdata/deb/virtual_build.go). Tests:
`TestR_BAK_008_ARestoreWithoutRemoteCachesDeletesTheRowsOfADebianRemote` (`debremote`),
`TestR_DEB_025_AReleaseOlderThanTheRecordedDateIsNotMerged` (`debvirtual`), `TestDebMigrations` (`postgres`),
`TestR_DEB_019_AReleaseOlderThanTheFloorIsRefusedWhereNoneIsStored`, `TestR_DEB_019_AReleaseRefusedAsOlderIsNamedToThePassAndTheBuild` (unit).

### Q-DEB-45090 · A rollback floor belongs to the address its release was verified from

Status: **Decided by the development agent** on 2026-12-28 (SRF-DEBFLOORURL-1) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-019, [ADR-937](../../decisions.md#adr-937--a-fill-names-the-upstream-address-its-document-was-fetched-from); amends [Q-DEB-42](#q-deb-42--after-a-key-change-releases-are-re-verified-from-their-bytes-or-fetched-without-validators-a-verified-release-sets-a-floor)
and [Q-DEB-37510](#q-deb-37510--the-rollback-floors-survive-a-restore-without-remote-caches-and-a-release-below-one-is-refused-where-none-is-stored).

Context: the floor was one date per repository and directory, so after a change of `remote.url` the last release of the old upstream judged
the new one's. A mirror that is a little behind, or an archive of a past release, was refused or the old upstream's copy served on.
R-REPO-011 says the opposite of the same change: what the old upstream said is no evidence about the new one.

| Question | Option | For | Against |
|---|---|---|---|
| How the floor learns of a new address | **(a) The row carries the address and is compared by it (chosen)** | The evidence names its source, as the record of a virtual build does (Q-DEB-43); nothing to remember at an update | A column |
| | (b) The update deletes the floors | No column | Every later way to change the address must do it too; a fetch that spans the change writes the old date back |
| | (c) A row per address | Changing back finds the old floor | Rows nobody removes; an address left long ago is held to a date nobody remembers |
| | (d) Leave it; a new repository is the way | Nothing to build | The refusal blames a release that is in order |
| Which part of the address | **(a) The whole `remote.url` as it is stored (chosen)** | No rule about which change "really" is the same upstream | A change of the scheme or the path costs one fresh start |
| | (b) The host | Survives a change of the path | Two archives of one host would share a floor |
| A stored release that is verified later | **(a) Its record names the address it was fetched from (chosen)** | A copy outlives the change of the address until the new one answered; verified again, it says nothing of the new address | A second column |
| | (b) It counts for the address of the moment | No column | The old upstream's date becomes the new one's floor, for example when a key leaves the set in the same update |

**Choice:** (a) for each. A fetch that spans the change is refused in the recording transaction, which reads the address with the keys
(Q-DEB-133). It is refused rather than answered with the stored copy kept (`FillKeepStored`), because keeping renews the copy, and the
invalidation of R-REPO-011 would no longer reach it.

**Rationale:** the floor holds one upstream to its own past and was keyed by the repository because a repository has one upstream at a
time. What is given up: between the change and the first verified release of the new address, an older signed release of that address is
taken. Only who may write the repository's settings opens that moment, and they could always create a new repository, which starts without
a floor. The change has no event of its own: `repository.updated` records who changed the member `remote` and when, not the addresses.

**Extended on 2026-12-29** by [Q-REPO-85600](../repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now):
the stored release documents go with the address, so none of the address before is served or verified again, while index copies stored by
their hash and package files stay; the shadowing check compares the
address the record names; and a fetch that spans the change answers 503 also where a copy was stored before.

**Applied:** migration [00392_deb_remote_floor_upstream](../../../internal/meta/postgres/migrations/00392_deb_remote_floor_upstream.sql),
`record` and `RecordVerified` of [remote_store.go](../../../internal/formatdata/deb/remote_store.go), `OnFill` of
[remote.go](../../../internal/formats/deb/remote.go), `verifyPair` of [handlers_remote.go](../../../internal/formats/deb/handlers_remote.go),
`FillEvent.Upstream` of [types.go](../../../internal/proxy/types.go). Tests:
`TestR_DEB_019_TheRollbackFloorBelongsToTheAddressItWasVerifiedFrom` (`debremote`), `TestDebMigrations` (`postgres`),
`TestR_DEB_019_AReleaseOfAnAddressTheRepositoryHasLeftIsNotRecorded`, `TestR_DEB_019_APairIsServedOnlyWhenItsRecordIsStored` (unit).

### Q-DEB-53720 · A build holds the keys of one suite and one batch of paragraphs, and its index files go to the spool

Status: **Decided by the development agent** on 2026-12-30 (SRF-DEBBUILDMEM-1) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-010, R-DEB-011, R-DEB-025.

Context: the indexes of a suite grow with the repository; what a build holds in memory while it writes them must not.

| Question | Option | For | Against |
|---|---|---|---|
| What a build holds | **(a) The keys of one suite and a batch of paragraphs; one index at a time through a stream writer into the spool (chosen)** | Memory does not follow the data; the published text is the same byte for byte | The replica needs spool room for one suite's compressed indexes |
| | (b) One suite at a time, else as before | Small | One suite still holds every form of every index |
| | (c) A bound on a build's memory | Says no early | It can only fail the build of a repository that is in order |
| | (d) Render inside the snapshot, row by row | Exact | A transaction held while an index is compressed, against R-ARCH-019 |
| A file removed between the snapshot and its batch | **(a) Left out; the next build follows (chosen)** | A build ends whatever arrives meanwhile | The indexes of one generation may differ by that file until the next build |
| | (b) Give the build up and start again | One generation is one moment | A repository that is changed without pause is never built |
| How a batch ends | **(a) At 4 MiB of paragraphs or 2,000 files, at least one file (chosen)** | Bounded whatever the paragraphs' size | A number to keep, `index_bytes` (R-DEB-009) |
| | (b) At a number of files | Simpler | Large paragraphs add up |
| When the settings are read | **(a) After each suite's snapshot (chosen)** | A change raises `change_seq` in its transaction, so a build that read the raised number applies the change | Read once per suite |
| | (b) Once, before the first suite | One read | A change during a long build is counted as built with the values of before |
| When the signing keys are opened | **(a) Once a suite's index files are written, before its `Date` is chosen (chosen)** | A key withdrawn while the files are written signs nothing; no secret is held while a suite is compressed; a key made since the snapshot signs, since the database's time is read again | The custody is asked twice: a check before the first file ends a suite without a key |
| | (b) After the suite's snapshot | The custody is asked once | A key withdrawn while the files are written signs one more generation |

**Choice:** (a) for each.

**Rationale:** the stream writer (Q-DEB-38), the spooled body of the publication port and the paragraph's size were there; what was missing
is the loop between them. Compressing takes the time of a build, so the paragraphs are read outside the snapshot; a file's control data
never changes, so one read later is the same. A small index takes the spool room of its bytes and no more (`indexjob.SpoolFile`), because
the budget is shared with the replica's other jobs.

**Applied:** `Indexer.Build` and `publishSuite` of [build.go](../../../internal/formatdata/deb/build.go),
[build_index.go](../../../internal/formatdata/deb/build_index.go), `SuiteInputs` and `IndexEntries` of
[build_store.go](../../../internal/formatdata/deb/build_store.go), `suiteMerge.index` of
[virtual_build.go](../../../internal/formatdata/deb/virtual_build.go), [indexjob/spool.go](../../../internal/formatdata/indexjob/spool.go),
`PackagesWriter` of [merge.go](../../../internal/formats/deb/index/merge.go). Tests: `TestR_DEB_010_ABuildHoldsNoIndex`,
`TestR_DEB_010_ParagraphsAreReadInBatches`, `TestR_DEB_010_EveryWayOutEmptiesTheSpool`, `TestR_DEB_011_APublishedSuite`,
`TestR_DEB_016_AKeyWithdrawnDuringABuildSignsNothing`, `TestR_DEB_016_ARepositoryWithoutAKeySpoolsNothing`,
`TestR_DEB_016_AKeyMadeAfterTheSnapshotSigns` (unit), the build cases of `deblocal` and `debvirtual`.

### Q-DEB-63060 · A merge opens its signing keys after the last member

Status: **Decided by the development agent** on 2026-12-30 (SRF-VIRTKEYSLATE-1) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-026, [rpm.md](rpm.md) R-RPM-021, [alpine.md](alpine.md) R-APK-009.

Context: a virtual repository's build named its keys as an input of the merge and therefore opened them before it, for all of its suites or
roots; an Alpine build opened them once for all of its directories.

| Option | For | Against |
|---|---|---|
| (a) Compare the inputs with the fingerprints of the start, open the keys once the unit's members are merged or its rows are read, and record the fingerprints that signed (chosen) | A key withdrawn meanwhile signs nothing; no secret is held during a merge; the record and the signatures name the same keys | The custody is asked twice per suite and root |
| (b) Open them early and ask again before the publication whether they still sign | The merge starts with its final fingerprint | The secrets are held for the whole merge; a changed key throws the merge away |
| (c) Leave it: the change queues the next build | Nothing to build | The build under way signs with keys that are no longer in force |

**Choice:** (a).

**Rationale:** it is the order of the local builds ([Q-DEB-53720](#q-deb-53720--a-build-holds-the-keys-of-one-suite-and-one-batch-of-paragraphs-and-its-index-files-go-to-the-spool)).
A build that follows a change of the keys publishes also where the merge before it had the new keys already, so that the suite's numbers
meet. A virtual Alpine repository signs at each request and stores no index. A build that has to wait for the time it may date its index with
(Q-DEB-30, Q-DEB-40) opens the keys again after the wait, local or virtual, Debian or RPM.

**Applied:** `virtualSuite` of [virtual_build.go](../../../internal/formatdata/deb/virtual_build.go), `virtualBuild.root` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go), `buildDir` of [build.go](../../../internal/formatdata/apk/build.go).

### Q-DEB-73920 · Control data past a bound has a code of its own

Status: **Decided by the development agent** on 2026-12-31 (SRF-DEBREMOTEFIELDS-1) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-005, R-DEB-007, [storage.md](../storage.md) Q-STOR-2210.

Context: the code of a refused file is also the mark a remote sets on it, and a copy out of the remote says the reason by that code alone. The
general code of a bound is worded for the body of a request, which a copy has none of.

| Option | For | Against |
|---|---|---|
| (a) `413 deb_control_too_large` for each bound of the control data, and a sentence of the copy's own for the general code (chosen) | An upload and a copy say the same reason, and it names the control data; no format's copy speaks of a request | One more code |
| (b) The general code, and the reader's detail stored beside the mark | No new code | A second property on every marked file of every format, in the words of the release that read it |
| (c) The copy's sentence for the general code alone | Smallest | A person reads that a bound was crossed, not that the control data crossed it |

**Choice:** (a). The bounds are those of the paragraph the index lists (508 fields, 1 MiB) and those of the control file before it (512 fields,
1 MiB); the detail names the one crossed. A bound of the control archive keeps `payload_too_large` (Q-DEB-44).

**Applied:** `controlTooLarge` of [debfile.go](../../../internal/formats/deb/debfile/debfile.go), `UploadWouldBeRefused` of
[errors.go](../../../internal/formats/untrusted/errors.go).

### Q-DEB-73930 · A cached file is described under the upload's bounds, and once where its stored object is lost

Status: **Decided by the development agent** on 2026-12-31 (SRF-DEBDESCRIBEBOUND-1, SRF-DEBDESCRIBELOST-1) — selected from the options below; it
stands until the owner objects. **Built.** R-DEB-037, R-DEB-039.

Context: a cached package file is read three times: by the fill, which marks what an upload would refuse, by the job that describes it, and by
the job that reads its contents. The three have to say the same of one file, and a job has to end where no later run finds more.

| Option | For | Against |
|---|---|---|
| (a) Each reads under `debfile.ControlLimits()`; "no such object" is a refusal of the file, every other error of the store is the job's (chosen) | One answer per file; a store that is away for a moment costs no file its description | A file whose object is found again keeps the description of its index row until it is fetched again |
| (b) The general bounds of an archive for the description | A file past the upload's bounds shows its own paragraph | The page shows control data the mark says Quader refuses |
| (c) A lost object is tried again like any failure | The description comes by itself when the object does | The job fails five times, and the daily task queues it again |

**Choice:** (a). The reader keeps the first error of the store and answers it as it is, so that a read cut short is not taken for a damaged
package, in an upload and a fill as well.

**Applied:** `timedAt` of [debfile.go](../../../internal/formats/deb/debfile/debfile.go), `describeFile` and `cachedParagraph` of
[describe.go](../../../internal/formatdata/deb/describe.go), `readFile` of [contents.go](../../../internal/formatdata/deb/contents.go).

### Q-DEB-73940 · The changelog and the copyright file are read on their own, and shown by the rule of a script's text

Status: **Decided by the development agent** on 2026-12-31 (SRF-DEBCONTENTSPAGE-1, SRF-DEBTEXTCONTROLS-1) — selected from the options below; it
stands until the owner objects. **Built.** R-DEB-039.

Context: the page of a version shows two texts of up to 64 KiB each once, and its file list in as many pages as a person asks for. Texts and
names are the author's, so a page shows them in the order of their bytes, as a script (R-DEB-3980).

| Option | For | Against |
|---|---|---|
| (a) A parameter `texts`, `true` by default; the rule for a text applied by the answer (chosen) | One operation; every stored row is covered, and the Bastion's catalogue, which takes the operation's answer | The rule runs once per answer that has the texts |
| (b) An operation of its own for the texts | A page of the list needs no parameter | A second operation, permission and catalogue document for what one page reads together |
| (c) The rule applied by the reader | The rows hold what is shown | The reader's version goes up, and every stored file is read again |

**Choice:** (a). The texts are read for the one file that is shown, by a statement of their own. A path, a link target, the name of a linked
documentation directory and the detail of a refusal follow the rule of a script's name. A licence follows it wherever it is read, the
version's `licenses` included. The file on the disk has the name the archive gives it, so an entry whose path or link target lost a character
carries `altered` and a mark on its row; the filter compares the path as it is shown.

**Applied:** [deb_contents.go](../../../internal/api/v1/deb_contents.go), `Shown` and `Label` of
[scripttext.go](../../../internal/formats/scripttext/scripttext.go), `DebContentsTexts` of
[deb_contents.sql](../../../internal/meta/postgres/queries/deb_contents.sql),
[bidi-note.ts](../../../web/src/app/views/packages/bidi-note.ts),
[deb-path-altered.ts](../../../web/src/app/views/packages/deb-path-altered.ts).

### Q-DEB-73950 · The search in the control data of Debian packages reads a trigram index

Status: **Decided by the development agent** on 2026-12-31 (SRF-DEBFINDCONTROL-1) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-030.

Context: the package list finds a Debian package by any text of its control data. The statement compares a pattern with the stored text.

| Option | For | Against |
|---|---|---|
| (a) A trigram index over the control text, the statement unchanged (chosen) | Every search finds what the control data holds; the extension is required already ([R-API-028](../api-and-ui.md)) | An index to write with each stored package |
| (b) A second, shorter column of the fields a page shows, with an index | A smaller index | A package is no longer found by its other fields |

**Choice:** (a). A text of fewer than three characters has no trigram and is answered from the rows, with the same result.

**Applied:** [00418_deb_binaries_control_trgm.sql](../../../internal/meta/postgres/migrations/00418_deb_binaries_control_trgm.sql), read by
`DebFindVersions` of [deb_local.sql](../../../internal/meta/postgres/queries/deb_local.sql);
`TestR_DEB_030_TheSearchInTheControlDataReadsItsIndex` (integration, area `postgres`).

### Q-DEB-73960 · The mirror status says in a sentence which suite a pass left out and why

Status: **Decided by the development agent** on 2026-12-31 (SRF-DEBMIRRORNOTE-1) — selected from the options below; it stands until the owner
objects. **Built.** R-DEB-024.

Context: a pass that leaves a suite or an index out notes one of five codes with its name (R-DEB-024), and the note reaches the status as one
text (Q-DEB-94).

| Option | For | Against |
|---|---|---|
| (a) The page turns each part of the note it knows into a sentence, and keeps the note in the technical details (chosen) | Both languages; no new member of the API; nothing of the note is lost | The page knows the five codes |
| (b) A list of codes and names in the API beside the note | Typed for every client | A member of the shared mirror status for one format; the note carries the same already |

**Choice:** (a). A part with another code, and the last part of a note of the full 256 characters, which can end within a name, get no
sentence and are read in the note.

**Applied:** `mirrorLeftOut` of [mirror-status.ts](../../../web/src/app/features/repositories/mirror-status.ts); `mirror-status.spec.ts`; the
manual's [Debian page](../../manual/formats/apt-packages.md).

### Q-DEB-76400 · A remote member is merged into the suites of the settings alone

Status: **Decided by the development agent** on 2027-01-01 (package SRF-DEBLOCALSUITESCOPE-1) — it stands until the owner objects. Built:
`memberInput` and `servedSuites` of [virtual_build.go](../../../internal/formatdata/deb/virtual_build.go). Tests:
`TestR_DEB_025_ARemoteMemberIsMergedIntoTheSuitesOfTheSettingsAlone`, the subtest "a suite the settings do not name" of `debvirtual`.

Context: a virtual repository serves the suites of `deb.suites` and those of its local members, and a deployer of a local member may
upload to a suite of any name (R-DEB-003). The shadowing check asks a remote in the suites of the settings (Q-DEB-37). What a remote is
asked about and what is merged from it must be one set.

| Option | For | Against |
|---|---|---|
| (a) A remote member takes part in the suites `deb.suites` names; a suite of a local member alone holds the local members' packages (chosen) | One set for the merge and the check, and the virtual repository's operator names it, as an RPM one's `rpm.paths` ([rpm.md](rpm.md) R-RPM-019) | The settings must name a suite before anything of a remote is served |
| (b) The check asks in the local members' suites too | Nothing to enter | An upload to a new suite widens what every virtual repository above serves of its remotes, and each such upload waits for the remote's lists of that suite |
| (c) A suite of a local member alone is not served | One list | The local members' packages need a setting before a client finds them |

**Choice:** (a).

| Suite | Local members | Remote members |
|---|---|---|
| In `deb.suites` | merged | merged, where the upstream has it |
| Only at a local member | merged | not asked |

**Rationale:** the setting is a value the forms fill from the members, and an empty one is said where the repository is read and changed
([Q-UI-128540](../api-and-ui.md#q-ui-128540--what-a-virtual-repository-serves-of-its-remote-members-is-filled-from-the-members-and-an-empty-setting-is-said)).

**Applied in the spec:** R-DEB-025, Q-DEB-37, the setting `suites`.

### Q-DEB-76160 · The connection test asks a release, so that a key that is not the archive's fails it

Status: **Decided by the development agent** on 2027-01-01 (package SRF-DEBTESTWRONGKEY-1) — selected from the options below; it stands until
the owner objects. **Built:** `presetProbe` and `ProbeBelow` of [format.go](../../../internal/formats/deb/format.go), `SettingsProbePath` of
[remote_probe.go](../../../internal/formats/deb/remote_probe.go), `ProbePathOf` and `BelowPath` of
[catalog.go](../../../internal/formats/catalog/catalog.go), `triedWords` of
[upstream-model.ts](../../../web/src/app/features/repositories/upstream-model.ts). Tests:
`TestR_DEB_020_TheConnectionTestOfAPresetRefusesAnotherArchivesKey`, `TestR_DEB_020_WhatTheConnectionTestAsksWithoutANamedSuite`,
`TestR_DEB_020_TheConnectionTestHoldsTheReleaseToItsSuite`, `TestR_DEB_020_TheConnectionTestReadsAnInRelease`,
`TestR_DEB_020_TheConnectionTestSaysThatItReadNoWholeSignature`,
`TestR_REPO_024_AFormatsSignatureStageReadsTheFileThatCarriesItsSignature`,
`TestR_REPO_024_AFileWithoutItsSignatureBesideItIsVerifiedByTheOneThatCarriesIt` (unit),
`TestR_DEB_020_TheKeysAreCheckedWhenTheyAreSavedAndTheirFingerprintsShown` (integration `debremote`), the case "R-DEB-020 R-UI-288 a test
that asked nothing signed …" of `repository-create.spec.ts` (web unit).

Context: only a suite's `Release` is signed, and APT's protocol lists no suites. A test that asks the archive's address checks no key.

| Option | For | Against |
|---|---|---|
| (a) The test asks the release of a suite that is known, and offers to name one where none is (chosen) | The keys are checked as the first fetch checks them | For an archive of no preset the person names a suite |
| (b) The test tries the names archives commonly have | Nothing to type | Requests for suites the archive may not have; a `404` says nothing |
| (c) The stage is skipped for every address that names no suite | No rule | A key of another archive is found at the first fetch |

**Choice:** (a), the first of these that is there:

| Asked | From |
|---|---|
| `dists/<suite>/Release` | the suite the person names in the test (**Try a suite**, the test's `path`; `422 invalid_path` for what is no suite) |
| the same | the first suite of `deb.mirror.suites` |
| `dists/stable/Release`, `dists/stable-security/Release` | the presets `debian` and `debian-security`; the archive keeps `stable` for every release, so the path does not age |
| `dists/noble/Release`, `dists/noble-security/Release` | Ubuntu's presets (Q-REPO-630) |
| `dists/buster/Release`, `dists/eoan/Release` | the presets of old releases (Q-DEB-105280); nothing leaves these archives |
| the address itself | none of them: the stage Signature is skipped |

A suite below `dists/` and an RPM root in a folder (Q-RPM-27630) are one mechanism: `catalog.Facts.ProbeBelow` is the template of the file,
with one place holder for what the person names. A fetch reads `InRelease` or the pair, so the test does too: where `Release` or its
`Release.gpg` is missing it asks the file `catalog.Facts.ProbeSignedFile` names beside it. **Applied in the spec:** R-DEB-001, R-DEB-020;
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-024; [architecture.md](../architecture.md) R-ARCH-008.

### Q-DEB-76170 · The connection test offers the keys Quader ships that verify what it has read

Status: **Decided by the development agent** on 2027-01-01 (package SRF-TESTOFFERKEY-1) — selected from the options below; it stands until
the owner objects. **Built:** `shippedOffer` of [Debian's remote_shipped.go](../../../internal/formats/deb/remote_shipped.go) and of
[RPM's](../../../internal/formats/rpm/remote_shipped.go), `askedSetting` of
[upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts). Tests:
`TestR_DEB_020_TheConnectionTestOffersTheKeysQuaderShips`, `TestR_RPM_018_AKeyQuaderShipsIsOfferedBeforeTheUpstreamsKeyFile` (unit), the
case "R-DEB-020 R-UI-288 the keys Quader ships are offered …" of `repository-create.spec.ts` (web unit).

Context: a distribution replaces its keys, and a remote keeps the ones it was made with. Quader ships the keys of its presets with every version.

| Option | For | Against |
|---|---|---|
| (a) The shipped keys that verify the release the test has read (chosen) | The offer never names a key for an archive it does not verify | An archive that signs with other keys gets no offer |
| (b) The shipped keys of the preset whose address the remote has | An offer without a release | A mirror gets none, and nothing shows that the keys fit |
| (c) The shipped keys wherever a key has expired | One rule | Another vendor's archive is offered keys that verify nothing of it |

**Choice:** (a), for RPM and Debian, where the form holds no keys ([Q-RPM-100](rpm.md#q-rpm-100--without-keys-the-test-offers-the-key-quader-ships-that-the-signature-names))
and where every key it holds has expired. RPM's offer is the one key that verifies the pair; Debian's is the whole keyring of the archive, as
the preset fills it in, with `offeredKeys`, the number of its keys. A Debian test without keys passes, and the offer stands below its
stages. Only a person's click puts the keys in the field. **Applied in the spec:** R-DEB-020; [rpm.md](rpm.md) R-RPM-018;
[api-and-ui.md](../api-and-ui.md) R-UI-288.

### Q-DEB-76180 · An alert warns 30 days before a remote's last upstream key ends

Status: **Decided by the development agent** on 2027-01-01 (package SRF-KEYEXPIRYSOON-1) — selected from the options below; it stands until
the owner objects. **Built:** `LastEnd` of [archive.go](../../../internal/openpgp/archive.go), `UpstreamKeysEnd` of
[upstream_key_expiry.go](../../../internal/repository/upstream_key_expiry.go), the gauge
`quader_upstream_keys_expiry_timestamp_seconds{format,repo}` of [key_expiry.go](../../../internal/proxy/upstream/key_expiry.go), the alert
`QuaderUpstreamKeysExpiring` of [_rules.tpl](../../../deploy/helm/quader/templates/_rules.tpl), `<quader-archive-keys>` of
[archive-keys.ts](../../../web/src/app/shared/archive-keys.ts). Tests: `TestR_DEB_020_ACertificateNamesItsEnd`,
`TestR_DEB_020_R_RPM_017_AListedKeyNamesItsEnd`, `TestR_DEB_020_R_RPM_017_TheEndOfARemotesKeysIsExported` (unit), the case "R-DEB-020
R-RPM-017 each upstream key …" of `repository-detail.spec.ts` (web unit), `rules_test.yaml` (chart).

Context: once the last key of a Debian or an RPM remote has ended, the remote serves its last index and takes no newer one. The new key
has to be found and compared with what the archive publishes.

| Option | For | Against |
|---|---|---|
| (a) One gauge per remote, the end of its last valid key; a warning from 30 days before it (chosen) | One alert per remote, and only where its updates are at stake; an old key beside the new one is quiet | The end of a single key is read in the settings |
| (b) One gauge per key | Each key's end in the metrics | An alert for every old key a keyring carries |
| (c) 14 days, as for a client certificate | One period | Short for a key that another party publishes |

**Choice:** (a). A key ends when none of its signing keys is valid any more. There is no series for a remote with a key without an end, a
disabled one, and one that accepts expired keys; the alert stays after the end until a later key is in the settings. The list of the keys
shows "Valid until", within 30 days "Ends on" and past it "Ended on" with the date. **Applied in the spec:** R-DEB-020; [rpm.md](rpm.md)
R-RPM-017; [operations-and-observability.md](../operations-and-observability.md) R-OPS-007; [ha-and-helm.md](../ha-and-helm.md) R-HA-045.

### Q-DEB-76730 · Every writer of a package file's coordinates holds the package's row first

Status: **Decided by the development agent** on 2027-01-01 (SRF-DEBREMOVELOCK-1) — selected from the options below; it stands until the
owner objects. **Built.** R-DEB-009, R-DEB-013.

Context: a removal raises the suites a file is listed in, so it must read them after every change of them has ended. An upload and a
deletion through the format's route lock the package's row, then touch the file's; a removal by path, a cleanup rule and a change of
coordinates come by other ways.

| Option | For | Against |
|---|---|---|
| (a) The package's row first, on every way; a removal locks the file's row too before it reads the suites, into the trash can as for good (chosen) | One order, the one an upload has; no two writers wait for each other | A change of coordinates waits for an upload of the same name |
| (b) The file's row first, then the package's | The file is the smaller lock | An upload would have to take the file's row before it knows the package |
| (c) The file's row alone in a removal | One statement | A removal of two files of a package and a change of one of them wait for each other |

**Choice:** (a).

**Rationale:** the format contract has the hook for it (`RemovalLocker`): the item store calls it before it writes an item: for a
removal, for a restore and for the permanent removal from the trash can. A remote's fill writes its item before the package's row, so the
hook leaves a remote out.

**Applied:** `LockRemoval` of [hooks.go](../../../internal/formats/deb/hooks.go), `leaveRow` of
[local_store.go](../../../internal/formatdata/deb/local_store.go), `debCoordinates.Replace` of
[wire_deb_api.go](../../../internal/app/wire_deb_api.go). Test: `TestR_DEB_013_ARemovalSeesAnOpenChangeOfTheFilesSuites` (integration,
`deblocal`).

### Q-DEB-76740 · A suite taken away keeps its row while a file in the trash can names it

Status: **Decided by the development agent** on 2027-01-01 (SRF-DEBTRASHCOORD-1) — selected from the options below; it stands until the
owner objects. **Built.** R-DEB-009, R-DEB-013, R-DEB-014.

Context: a file in the trash can keeps its coordinates, which name their suites by a foreign key, and a recalculation takes away every
suite that lists no file.

| Option | For | Against |
|---|---|---|
| (a) The recalculation deletes the suite's row where no coordinate names it, and else empties it: no generation, not published, nothing due (chosen) | A restore finds its coordinates and raises the suite as any other; no migration | A row a reader has to pass over |
| (b) The coordinates of files in the trash can are kept in a table of their own | `deb_suites` holds published suites only | Two places that say where a file is listed, and a restore that can find the 64 suites taken |
| (c) The recalculation leaves a suite a file in the trash can names as it is, with empty indexes | One condition | A suite without files stays published until the trash can lets its files go |

**Choice:** (a).

**Rationale:** `published_at` without a value and `built_seq = change_seq` say together that a suite was taken away: a new suite is due, and
a published one has the time. The row keeps the number and the date of its last generation, so the next one is newer for a client that
still holds the old `Release`. It counts to the 64 suites, because a restore is never refused.

| Reader | A suite taken away |
|---|---|
| The index state and its `waitFor` (`DebSuiteStates`, `DebSuiteState`) | not named |
| A virtual repository's members and a restore's outstanding builds (`DebLocalMemberSuites`, `DebPendingSuites`) | not a member's suite |
| A change of the keys or the settings, the purge of a file (`DebRaiseChangeSeq`, `DebSuitesOf`, `DebLeavingCoordinates`) | not raised |
| The advisories' suites (`VulnDebRepositorySuites`) | not named: no live file lists it |
| The bounds (`DebSuiteCount`, `deb_index_sums`) | counted, as its files are |

**Applied:** `DebDropSuite` and `DebRestSuite` of [deb_build.sql](../../../internal/meta/postgres/queries/deb_build.sql),
`RecordGeneration` of [build_store.go](../../../internal/formatdata/deb/build_store.go), `leaveRow` of
[local_store.go](../../../internal/formatdata/deb/local_store.go). Test:
`TestR_DEB_014_ARestoredFileIsListedWhereItWasAfterARecalculation` (integration, `deblocal`).

### Q-DEB-76760 · The gate of an offline remote's package file waits for no parse

Status: **Decided by the development agent** on 2027-01-01 (SRF-DEBOFFLINEPARSE-1) — selected from the options below; it stands until the
owner objects. **Built.** R-DEB-022, R-DEB-023, Q-DEB-160.

Context: the gate of Q-DEB-160 waits for the parse whose rows verify a file that is about to be fetched. An offline remote, by
`remote.availability.mode` or by the installation's switch, fetches none.

| Option | For | Against |
|---|---|---|
| (a) The gate asks for no parse while the remote is offline, decided as the remote engine decides it (chosen) | The answer comes from what is stored, at once; no job for a file that is not fetched | The data port says whether the installation is offline |
| (b) The gate queues the parse and answers at once | Rows come sooner | The fill of an index queues its parse already, and a name check that needs one queues it (Q-DEB-300) |
| (c) `RemoteFetcher.MayAsk` answers no for an offline remote | One place | Other formats list what an offline remote stores by it, with another meaning |

**Choice:** (a). A request an offline remote answers counts as no unverified fill. **Applied:** `mayAsk` of
[remote_reparse.go](../../../internal/formats/deb/remote_reparse.go), `Options.Offline` of
[port.go](../../../internal/formatdata/deb/port.go). Test: `TestR_DEB_022_ARequestThatMayNotAskTheUpstreamQueuesNoParse` (unit).

### Q-DEB-91000 · Switching `acceptExpiredReleases` off leaves the mark to the stored releases within their date

Status: **Decided by the development agent** on 2027-01-01 (SRF-DEBEXPIREDOFF-1) — selected from the options below; it stands until the
owner objects. **Built.** R-DEB-019, R-DEB-020, R-DEB-025.

Context: `deb.acceptExpiredReleases` lets a remote serve releases past their `Valid-Until` (Q-DEB-23060). Who switches it off wants the
date to count again, for what is stored too.

| Option | For | Against |
|---|---|---|
| (a) The job judges the date of each stored release first and withdraws the mark of those past it (chosen) | The keys are trusted as before, so only the date is asked; a suite within its date is served throughout | A pass of its own in the job |
| (b) The update takes the mark of every release, as the removal of every key would, and the job verifies them again | The path of Q-DEB-7390 | Every directory of the remote answers 502 until the job has run |
| (c) Nothing stored is judged | No work | The setting says off and the releases it let in are served on |

**Choice:** (a). The update enqueues the job in its transaction; the job asks the setting again when it withdraws, so a remote switched on in
the meantime loses nothing, and a release replaced in the meantime keeps its mark. A fetch that began with the setting on and is recorded
after it was switched off is judged by the setting its transaction reads. A release whose date passes later, while it is stored with the
setting off, stays served until the upstream answers with another: an upstream that is away does not end the remote.

A release whose date the job cannot read loses its mark as well, by the digest it is recorded with:

| The stored release | The job |
|---|---|
| reads, and its `Valid-Until` has not passed or it has none | leaves the mark |
| reads, and its `Valid-Until` has passed | takes the mark |
| cannot be read: the cache holds the document no more, or other bytes than the recorded ones; the text does not read; the repository is disabled, so that the engine refuses every read | takes the mark; the next verification or fetch judges the release |
| the read fails otherwise, for the store or the database | fails and is attempted again (after the last attempt by Q-DEB-105950); the mark stays until then, so that an outage withdraws nothing |

Enabling a remote that has keys enqueues the job, which verifies the releases without a mark from the stored bytes: a suite within its date is
served again without a request to the upstream. It does not judge the dates of the others, since that would end at the enable a release whose
date passed while it was stored.
**Applied:** `withdrawExpired` of [housekeeping.go](../../../internal/formatdata/deb/housekeeping.go), `Store.EnqueueReleaseDates` of
[enqueue.go](../../../internal/formatdata/deb/enqueue.go), `debRepositoryHook` of [wire_deb_virtual.go](../../../internal/app/wire_deb_virtual.go).
Tests: `TestR_DEB_019_OnlyReleasesWithinTheirDateKeepTheirMark`, `TestR_DEB_019_AnOutageTakesNoMark` (unit),
`TestR_DEB_019_ARemoteOfAnArchiveServesReleasesPastTheirValidUntil` (integration `debremote`).

### Q-DEB-90140 · A build reads its repository and the claims as they are stored when it runs

Status: **Decided by the development agent on 2027-01-01** (package SRF-ROUTINGCURRENT-1) — selected from the options below; it stands
until the owner objects. **Built:** `readVirtual` of
[virtual_build.go](../../../internal/formatdata/deb/virtual_build.go), `ReadCurrent` of [current.go](../../../internal/formats/indexbuild/current.go),
`CatchUp` of [wire_index_source.go](../../../internal/app/wire_index_source.go). Test: unit `TestR_DEB_026_ABuildReadsTheRepositoryBetweenTwoCatchUps`.

Context: a change of the members, the settings or the claims enqueues the build in its own transaction, and any replica may run it. The
build reads the members, the settings and the claims that route a name from the replica's copies, which follow the change log
(R-ARCH-018), and the digest of the claims, which the suite's inputs record, from the database.

| Option | For | Against |
|---|---|---|
| (a) The build asks the change log for what was committed, before it reads the repository and again after the digest (chosen) | The change that asked for the build is in it, and no name is decided by claims older than the digest | Two short reads of the epochs per run, one for a local repository |
| (b) The digest is taken from the replica's copy of the claims | One read for both | A replica that lags finds the suite unchanged, and the change waits for the next refresh |
| (c) The build of a change starts a few seconds later | Nothing to read | Every change waits, and a replica that lags longer is not covered |

**Choice:** (a), one function for every format whose build routes names. A replica that cannot read the change log fails the run, and the job
tries again. **Applied in the spec:** R-DEB-026.

### Q-DEB-105950 · The periodic task asks again for a judgement of the dates that no run finished

Status: **Decided by the development agent** on 2027-01-01 (SRF-DATESRETRY-1) — selected from the options below; it stands until the
owner objects. **Built.** R-DEB-019, R-DEB-021.

Context: the `deb-index` job that judges the stored releases' dates (Q-DEB-91000) is asked for by an argument of its own. It can end without
having done so: its five attempts are used up, a job without the argument waits behind a failed attempt and replaces it, its lease runs out,
it is cancelled.

| Option | For | Against |
|---|---|---|
| (a) `deb-index-refresh` asks again for each remote that refuses passed releases and whose last job with the argument ended failed or cancelled (chosen) | One rule for every end; the job's row is the record, so no state beside it | The judgement comes with the next run of the task, a minute at most by default |
| (b) The queue hands the arguments of a replaced job to the one that waits | Nothing is asked twice | Three statements of the queue change for every kind, and used-up attempts stay without an answer |
| (c) A column of the remote says that its releases are to be judged | Independent of the jobs' retention | A migration and a second place that says what is queued |
| (d) The task judges the dates of every remote at every run | No record is needed | A release whose date passes while it is stored would lose its mark (Q-DEB-91000) |

**Choice:** (a). The task reads the jobs that ended since it last succeeded, not the history of the queue. An outage of the store or of the
database still takes no mark: the job fails and is asked for again until it reads. A remote that takes passed releases again is left alone. A
run that judged the dates and failed at a later step is asked for again and judges by the time of the new run: a release whose date passed
in between loses its mark then.
**Applied:** `DebRemoteDatesUnjudged` of [deb_remote.sql](../../../internal/meta/postgres/queries/deb_remote.sql), `RemoteJobs.Refresh` of
[refresh_remote.go](../../../internal/formatdata/deb/refresh_remote.go). Test: `TestR_DEB_019_TheRequestToJudgeDatesOutlivesItsJob`
(integration `debremote`).

## What this does not cover

### H-5231 · A build holds the keys of its suite

Component: the job `deb-index` (R-DEB-010, R-DEB-025). Subject: a replica that claims jobs. A local build holds name, version,
architecture, component and path of every file of the one suite it builds, the merge of a virtual repository a hash of the name, version
and architecture of what it kept. It streams its members' indexes; one a remote member offers at its plain path only is a document of at
most 128 MiB that is held, and charged to the memory guard, while it is merged (Q-DEB-181). The index files a build writes are not in memory: they are in the replica's spool from the first
index until the publication, counted on no caller's share (`storage.spool.max_principal_percent`) and bounded by the spool's budget alone.
A build that finds no room gives its files back and waits, at most 7 min 45 s in each of its job's five attempts, one build of a replica at a
time, and holds one slot of the replica's queue `index` meanwhile; a second build that finds no room while one waits fails at once
([Q-REPO-190590](../repositories-and-proxy.md#q-repo-190590--an-index-build-without-temporary-room-waits-for-it-one-at-a-time)). Live. What a build holds in memory is bounded: the files of a suite by the bounds of its indexes
(R-DEB-009), a member's index by the limits for untrusted content (R-DEB-034).

### H-620 · A holder of the stored-secret key ring and a database copy can sign for every Debian repository

The private signing keys of local and virtual Debian repositories are sealed with the stored-secret key ring of R-ARCH-021
(R-DEB-015, built in T-17). Whoever holds a key file of the ring and a copy of the database or of a backup can open every signing
key and sign indexes that every client of those repositories accepts, without Quader recording anything. Clients still download
from Quader over TLS, so a forged index helps only an attacker who can also serve it (a party on the client's path or a compromised
mirror of Quader's content). The custody is the platform's (R-REPO-080), so the same holds for the keys of every format that
declares them. Live; real for an operator or attacker with read access to the key ring
Secret and the database, which already opens every sealed upstream credential ([H-579](oci.md#h-579--a-holder-of-the-stored-secret-key-ring-can-mint-registry-tokens) is the same trust for registry tokens).

### H-621 · Quader cannot tell which clients still trust only a retired key

A rotation reaches a client only when its keyring file is replaced (R-DEB-017). Quader sees requests, not the keys clients hold, so
it cannot warn before a promotion that clients still trust only the old key; those clients fail closed after the promotion. Live
once rotation is built; real for fleets whose keyring files are not managed centrally.

### H-622 · A signing key created after the newest backup is lost by a restore

A private key exists only sealed in the database (R-DEB-015). A key created after the newest backup is not in it. When such a key
was promoted after the snapshot, the journal replay finds the promotion but not the new key, withholds the old primary (R-DEB-032)
and leaves the repository without a primary: builds fail with `no_signing_key` until an administrator reinstates the old key or
creates and promotes a new one, and clients that trust only the lost key fail until they get the repository's current key. A key
created before the snapshot and promoted after it is not lost: the replay promotes it. Live once the format is built; real for
every restore that follows a rotation whose next key is newer than the backup.

### H-623 · A pull-through remote without upstream keys stores what its upstream sends

A remote without `deb.upstreamKeys` stores release documents unverified (R-DEB-020). Clients verify the upstream's signatures with
their own keyrings, so a forged release fails at the client, but the forged bytes stay in the cache and fail every client until the
next refresh or an operator's deletion; over a plain HTTP upstream a party on Quader's path can cause this. Such a remote can be
neither a mirror nor a virtual member. Live once the remote class is built; real for remotes of HTTP archives without keys.

### H-624 · Quader's own Release files carry no Valid-Until

A local repository's `Release` files have no `Valid-Until` (R-DEB-011), so a client accepts an old, validly signed `InRelease`
indefinitely: a party that can keep serving the client the generation it already holds keeps it on old packages (a freeze attack).
APT keeps its newer list when served an older `Date` (verified), so the attacker cannot roll a client back, only hold it. TLS to
Quader prevents this for clients that reach Quader directly. A virtual repository carries its member releases' earliest
`Valid-Until` (Q-DEB-32) and is not affected while a member has one. Live for every local Debian repository (`internal/formats/deb/index`
writes no `Valid-Until` for one); real for clients behind a TLS-terminating proxy that an attacker controls.

*Not built, decided on 2026-12-02 by the development agent (decision #38):* no `Valid-Until` on a local repository's releases. It would make
every client's `apt update` fail once re-signing stalls past it, an internal build broken by Quader's own state (the owner's rule D11 of
2026-12-02: internal processes must not fail), and TLS to Quader already closes the freeze for the clients that reach it directly.

### H-625 · Pool files no parsed index names are stored unverified

Under `checksumPolicy: verify-if-available`, a remote stores a package file without a digest to compare when no parsed index names
its path yet (R-DEB-022): between the storing of a new release and the end of the parse it enqueues (Q-DEB-36), or before the
first parse of an index. Rows follow the release, not the clients, so pdiffs do not keep them stale, and the gate waits up to 10 seconds
for the parse of the file's indexes (Q-DEB-160); the window is a parse longer than that, a file no index of a stored release lists, or a file whose paragraph the parse skipped
(R-DEB-023). The client verifies the file against the index it read, so a wrong file fails at the client, and stays in the cache until
an operator deletes it; the delivery rules hold it to the version its own control data declares (R-DEB-036). `require` closes the gap at the cost of 502 answers in that window. Live once the remote class is built;
real for upstreams that serve wrong pool files.

### H-626 · A verified remote fails closed when its upstream signs with a new key

A remote verifies against the keys its operator configured (R-DEB-020). When the upstream archive starts signing with a key that is
not in the set (Debian adds an archive key per release), Quader refuses the new release with 502 until the operator adds the key;
clients keep failing their updates through that remote meanwhile. Live once the remote class is built; real at every archive key
change of an upstream.

### H-627 · An imported signing key stays known to whoever imported it

An imported key (R-DEB-015) was outside Quader before the import; whoever held it can still sign indexes that the repository's
clients accept. Quader erases its own copy at retirement but cannot make the importer forget it. Live once import is built; real
for every imported key until it is retired and the clients' keyring files no longer hold it.

### H-628 · An offline mirror fails the update of a client with `apt-file`

A mirror keeps no `Contents-*` files (Q-DEB-17, [Q-DEB-12660](#q-deb-12660--a-mirror-keeps-the-dep11-and-cnf-files-its-releases-list-without-a-setting)).
A client that has `apt-file` installed asks for them in every `apt-get update`; while the upstream is unreachable those requests fail and
the update reports errors, although every package the mirror keeps installs. Live for every mirror; real for clients with `apt-file` while
the upstream is away.

### H-721 · The index of a deleted package stays fetchable by hash for the keep time

A deleted package file is gone from the next generation, and the `.deb` answers 404. The index files of the generations before it are
kept by hash for `deb.by_hash_keep` and for the three newest superseded generations whatever their age (R-DEB-012, Q-DEB-51), so the
paragraph that describes the deleted package (its control fields, size and digests, not its content) can be fetched by anyone who may read
the index and knows the hash of an older `Release`. A deletion for a reason that makes the description sensitive is therefore not complete
for at least the keep time. Live today for local repositories; an operator shortens `deb.by_hash_keep` to ten minutes at the lowest.

### H-5104 · The contents of a version are not found when a virtual repository is named

Component: the operation of R-DEB-039, `GET …/versions/{version}/contents`. Subject: a call with `repository=<project>/<repository>` that
names a virtual Debian repository. It answers `404` though the version is listed there. The members are planned over the path of the
package's document, which an APT archive does not have (R-DEB-001). A call without `repository`, or with a local or a remote repository,
is answered. Live for API clients that name a virtual repository; dormant on the pages of Quader, which do not send the parameter.

### H-2910 · A package in a suite of an own name, and an Ubuntu package, is not matched

Component: Q-DEB-149. Subject: Debian repositories whose suites carry no codename of a Debian release (`stable`, `testing`, `sid`,
`internal`, `jammy`). Live: each version published only there says `no_release`, N/A, and no finding of Debian's advisories is recorded for it. The
owner publishes into a suite named after the release (`bookworm`, `trixie-security`); Ubuntu's advisories are another ecosystem of OSV,
which Quader does not import.

### H-2911 · A changed advisory reaches a cached package of another name only after the package is described

Component: Q-DEB-149, the job `deb-remote-describe` (R-DEB-037). Subject: a remote's cached binary package whose name is not its source
package's (`libssl3` of `openssl`). Live in the seconds after a fill (R-DEB-037): until the job wrote the file's control paragraph, the evaluation of a
changed advisory does not find the package by its source; the evaluation at the fill and every rescan or full evaluation match it by the
upstream's index row.

### H-5170 · A restore takes a remote's rollback floor back to the backup's

Component: `deb_remote_floors` (R-DEB-019, Q-DEB-37510). Subject: a Debian remote with `deb.upstreamKeys` after a restore, with the remote
caches or without. The floors are the backup's, and no journal carries a floor raised after it, so a release older than one verified between
the backup and the restore, but not older than the backup's floor, is taken; where `remote.url` changed in between, the floor and the
address are both the backup's. Live; real while an upstream or a mirror of it serves an old
release after a restore, for as far back as the backup is old.
