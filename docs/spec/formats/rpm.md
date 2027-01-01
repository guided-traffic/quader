# RPM (YUM/DNF) repositories

Status: specified on 2026-12-17 by the owner's order of the same day ("Ja, RPM, Alpine, Conda, Cargo passt mir. Schreib den Plan
dafür."); built on 2026-12-17 and 2026-12-18 in the packages RPM-1 to RPM-12 and RPM-EP. Every requirement names the package of
[rpm-plan.md](../../projektplan/plans/rpm-plan.md) that built it (`RPM-<n>`). RPM's first two packages are the platform's: the signing keys and the index builds that Debian built for itself become
shared by every format that signs an index it builds (R-REPO-080, R-REPO-081), and RPM is their second user, Alpine their third.

This page specifies how Quader serves RPM packages to `dnf`, `yum` and `zypper`: the format `rpm` with the classes `local`, `remote`
and `virtual`; the repository metadata (`repodata/repomd.xml` and the files it names) that Quader builds for a local repository and
signs with the repository's key; a package published by `PUT`; the remote that passes a distribution's tree through and checks its
metadata signature; the virtual repository that merges its members' metadata, their advisories, groups and modules included, and
signs the result with its own key; the clients, the screens, the setup and the tests. Mechanisms shared by all formats are owned by
other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, periods, the negative cache, integrity against announced digests, presets, probes, the shadowing check | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-041, R-REPO-048, R-REPO-062, R-REPO-065) |
| Signing keys of a repository whose format signs its index, and the index builds | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-080, R-REPO-081), [api-and-ui.md](../api-and-ui.md) (R-API-089, R-API-090, R-UI-290, R-UI-291) |
| Ingestion, items, the publication port, raw access, the trash can, quotas | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-015, R-STOR-022) |
| Basic credentials with any user name, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, path patterns, the cache fill, virtual repositories, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016) |
| Format contract, kit, untrusted input, the route table | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-028) |
| The connection test's stages | [api-and-ui.md](../api-and-ui.md) (R-UI-288) |
| Advisories | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009, R-VULN-010) |
| The malware gate, signatures, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-063), [bastion.md](../bastion.md) |

Covers: [features/formats/rpm.md](../../features/formats/rpm.md) (`PKG-RPM-*`); `PKG-RPM-011` is not offered (the Deferred table).

External references, normative wherever this page does not say otherwise: the repository metadata as `createrepo_c` writes it
(`repomd.xml`, `primary.xml`, `filelists.xml`, `other.xml`, the `rpm:` namespace), the RPM file format of rpm 4.14 to 6.1 (the lead, the
signature header, the header and its tags of `rpmtag.h`), the version comparison of rpm's `rpmvercmp`, and the repository options of
`dnf.conf(5)`, dnf5's `dnf5.conf(5)` and zypper's `.repo` files.

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/rpm/<p>/<r>` *(example)* |
| `<p>/<r>` | The project key and the repository key; `rpm-local`, `rpm-remote`, `rpm-all` are example keys of the three classes |
| `<root>` | A metadata root: the directory below `<repo>` that holds a `repodata/` folder, the client's `baseurl`; empty for the folder depth 0 (R-RPM-002) |
| `<NEVRA>` | A package's name, epoch, version, release and architecture: `quader-hello-0:1.0-1.el10.noarch` |
| `<EVR>` | `[<epoch>:]<version>-<release>`, the version of an RPM package: `1.0-1.el10`, `2:4.18.0-553.el8_10` |

Tags: [V] read in this repository's code at `05885d426`; [V-run] seen on 2026-12-17 in a container of the named client's official
image, against a file server or a repository built with `createrepo_c` 1.2.6 and signed with Quader's `internal/openpgp`; [V-live] one
request to the upstream named, on 2026-12-17; [V-doc] read in rpm 6.1's `rpmtag.h` or in the named tool's output; [I] inferred,
proven by the test the requirement names.

## Client behaviour this page relies on

The clients run were dnf 4.7.0 with librepo 1.14.2 and rpm 4.14.3 (Rocky Linux 8.10), dnf 4.14.0 with librepo 1.19.0 and rpm 4.16.1.3
(Rocky Linux 9.9), dnf 4.20.0 with librepo 1.19.0 and rpm 4.19.1.1 with rpm-sequoia (AlmaLinux 10.3 and CentOS Stream 10), dnf5 5.4.6
with librepo 1.21.2 and rpm 6.1.0 with rpm-sequoia (Fedora 45), and zypper 1.14.102 with libzypp 17.38.17 (openSUSE Leap 16.0). RHEL
10 and its rebuilds still ship dnf 4; `yum` is a link to dnf on every one of them [V-run].

| Fact | Tag | Used by |
|---|---|---|
| Every client installs from a repository whose metadata are compressed with gzip, xz, zstd or zchunk, and from one whose `repomd.xml` names `primary` alone, without `filelists` and `other` | [V-run] | R-RPM-005 |
| Every client installs from metadata files that are concatenated zstd frames (one frame per package, a frame before and after) and from a `repomd.xml` without `open-checksum` and `open-size` | [V-run], zypper too | R-RPM-005, Q-RPM-6 |
| dnf5 downloads `filelists` only on demand (`optional_metadata_types = comps,updateinfo`); dnf 4.20 did not fetch it for an install; dnf 4.7 fetched it | [V-run] | R-RPM-005 |
| With `repo_gpgcheck=1` every client verifies a detached ASCII-armoured `repodata/repomd.xml.asc` made by Quader's `DetachSign`, with an Ed25519 (EdDSA, algorithm 22) key and with an RSA 3072 key; a signature by another key and a missing `.asc` fail | [V-run], zypper too | R-RPM-006, Q-RPM-11 |
| A `.asc` with two signatures (Debian's co-signing) passes dnf 4.7 and 4.14 (GnuPG) and zypper, and fails dnf 4.20 and dnf5 (rpm-sequoia): "Expected a bare OpenPGP signature, but it's followed by a Signature Packet" | [V-run] | Q-RPM-8, Q-RPM-9 |
| With `-y`, a dnf that meets a `repomd.xml.asc` by a key it has not imported reads the `gpgkey` again and imports every key it finds there: a file with the old and the next key, and a file that holds only a new key | [V-run] | R-RPM-008, Q-RPM-9 |
| zypper reads the key from `repodata/repomd.xml.key` beside the metadata when it has none; `download.opensuse.org` serves one there | [V-run], [V-live] | R-RPM-006 |
| dnf 4 sends `username`/`password` of the repository section preemptively on every request, the `gpgkey` URL included; dnf5 sends them for metadata and packages but not for a `gpgkey` URL (`401 for …/repomd.xml.key`); a key file on disk works with both | [V-run] | R-RPM-024, Q-RPM-29 |
| zypper sends credentials only after a `401` with a challenge; it reads them from `/etc/zypp/credentials.d/<name>` named by `?credentials=<name>` in the `baseurl`; it asks `HEAD repodata/repomd.xml` and `GET media.1/media` first | [V-run] | R-RPM-024, R-RPM-025 |
| zypper with `repo_gpgcheck=1` and `--non-interactive` refuses a `repomd.xml` without `.asc` ("File 'repomd.xml' … is unsigned. Continue? [yes/no] (no): no") and one signed by a key rpm's database lacks ("trust temporarily, or trust always? [r/t/a/?] (r): r"), then "Signature verification failed for repomd.xml"; with `repo_gpgcheck=0` and `pkg_gpgcheck=1` it reads unsigned metadata and refuses an unsigned package ("Signature verification failed [6-File is unsigned]") | [V-run] through Quader | R-RPM-025, Q-RPM-79 |
| dnf 4.20 and dnf5 with `repo_gpgcheck=0` and `gpgcheck=1` read unsigned metadata and refuse an unsigned package ("GPG check FAILED"; "The package is not signed"); dnf5 with `gpgcheck=0` installs an unsigned package, which rpm 6.1 refuses to `rpm -i` by its `%_pkgverify_level all` | [V-run] through Quader | R-RPM-025, Q-RPM-29 |
| openSUSE Leap 16 has no `/etc/pki/rpm-gpg/`: a `curl -o` into it fails | [V-run] | R-RPM-025, Q-RPM-78 |
| A `401` prints "Status code: 401 for <url>" (dnf 4: "Failed to download metadata for repo"); dnf5 skips an unreachable repository silently unless `skip_if_unavailable=0` (its default is `1`; dnf 4.14's is `False`) | [V-run] | R-RPM-024, R-RPM-025 |
| dnf's `metadata_expire` defaults to 172800 s on dnf 4.14 and dnf5 | [V-run] | R-RPM-025 |
| A `repomd.xml` answered `503` with `Retry-After: 5`: dnf 4.20 and dnf5 5.4.6 ask four times and zypper 1.14.102 twice within a second or two, without the wait; none prints the body ([Q-RPM-203](#q-rpm-203--metadata-withheld-after-a-restore-answer-503-which-every-client-names-and-none-installs-from)) | [V-run] against a stub | R-RPM-012 |
| The RPM signature header holds the header's digests (`SHA256HEADER` 273, `SHA3_256HEADER` 279) and its signatures (`DSAHEADER` 267, `RSAHEADER` 268, rpm 6's `OPENPGP` 278); `MODULARITYLABEL` is 5096; the header names the payload's digests in `PAYLOADSHA256` 5092 (rpm 4.14's `PAYLOADDIGEST`, its algorithm in 5093), `PAYLOADSHA512` 5121 and `PAYLOADSHA3_256` 5123 | [V-doc] rpm 6.1 `rpmtag.h` | R-RPM-003, R-RPM-030 |
| `rpmsign --addsign` of rpm 6.1 writes the one signature of a package of format 4 into `RSAHEADER` and refuses a second ("already contains a legacy signature"); it writes every signature of a package of format 6 into `OPENPGP`, a base64 packet per value, and none into `RSAHEADER`; `rpm -qp --qf '%{OPENPGP}'` shows a format 4 package's `RSAHEADER` as `OPENPGP` although the file holds no such tag | [V-run] | R-RPM-030, Q-RPM-51 |
| `createrepo_c` 1.2.6 writes zstd and no SQLite databases by default; `primary` lists a package's files only below `/etc/`, in a `bin/` directory and `/usr/lib/sendmail` | [V-run] | R-RPM-005 |
| Where a root names the SQLite form of the lists beside the XML form (`primary_db`, `filelists_db`, `other_db`), dnf 4.20, dnf5 5.4.6 and zypper 1.14.102 install a package and find a file without asking for it, and dnf 4.20 and dnf5 read a changelog so. `dnf reposync --download-metadata` of both copies the three files, and ends with exit 1 where one is refused | [V-run, 2026-12-24] through Quader | Q-RPM-217 |
| The yum of Enterprise Linux 7 and older downloads the `.sqlite` files where a repository has them, unless told otherwise (yum.conf(5), `mddownloadpolicy`); `createrepo_c --database` is "DEPRECATED: Generate sqlite databases for use with yum" and off by default | [V-doc] | Q-RPM-217, H-5022 |

## The format

### R-RPM-001 · The format `rpm`, its classes and the repository address
Priority: **P2** · Covers: PKG-RPM-001

Built (2026-12-17, package RPM-4): [format.go](../../../internal/formats/rpm/format.go) (the descriptor of every class), the class `local`
([class_local.go](../../../internal/formats/rpm/class_local.go)), the data port
[internal/formatdata/rpm](../../../internal/formatdata/rpm/store.go) and its registration in
[all.go](../../../internal/formats/all/all.go); unit `TestR_RPM_001_Conformance` (the kit over the local class) and the rows of
`internal/formats/all`. Built (2026-12-17, package RPM-6): the class `remote`
([class_remote.go](../../../internal/formats/rpm/class_remote.go)) with the facts of a remote, `VersionCanon` among them; unit
`TestR_RPM_001_Conformance` runs the kit over both classes. The presets' keys and probes came with RPM-7 (R-RPM-018), the class `virtual`
with RPM-8 ([class_virtual.go](../../../internal/formats/rpm/class_virtual.go), R-RPM-019).

Quader MUST offer the format `rpm` for all three repository classes. One format serves every distribution whose repositories carry
`repodata/repomd.xml`: the RHEL family (Rocky Linux, AlmaLinux, CentOS Stream), Fedora, EPEL and openSUSE; its clients are `dnf`
(dnf 4 and dnf5), `yum` and `zypper` (Q-RPM-1, Q-RPM-28).

Format registration (R-REPO-003):

| Fact | Value | Why |
|---|---|---|
| ID, display name | `rpm`, `RPM (YUM/DNF)` | the names the clients' users know |
| Classes | `local`, `remote`, `virtual` | PKG-RPM-001 |
| Protocol base path | `/api/rpm/{project}/{key}/` | the `baseurl` takes `<repo>/<root>` (R-RPM-002) |
| Upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)) | Rocky Linux (`rocky`, the default), AlmaLinux (`almalinux`), CentOS Stream (`centos-stream`), Fedora (`fedora`), EPEL (`epel`), openSUSE (`opensuse`) | R-RPM-018, Q-RPM-23 |
| `probePath` | `repodata/repomd.xml` below the URL; a preset names its own (R-RPM-018) | the one file every tree root has |
| Cache periods of a remote | metadata 600 s, not-found 300 s | Q-RPM-19, as Debian's Q-DEB-29 |
| Pattern subject, package names | `name`, yes: the package name as written, case-sensitive (R-RPM-004) | patterns, claims and rules act on the name |
| Priority members, pin rules and namespace claims | yes; checksum files beside a file no | a local package keeps remotes away from its name |
| `packageOwnership` default of a local repository | `enforce` | as every format with names |
| Package document | none: an RPM repository has no document per package; a remote answers the shadowing check from its parsed rows (R-RPM-016) | as Debian (Q-REPO-270) |
| Data port | `internal/formatdata/rpm` | R-ARCH-008 |
| Settings | the member `rpm` of the repository document: `depth` (local), `distribution` (local, remote), `upstreamKeys` and `acceptExpiredKeys` (remote), `paths` (virtual) | R-RPM-002, R-RPM-017, R-RPM-019, R-RPM-027 |
| Signing keys | `SigningKeys{Kind: openpgp, Rotation: announce}` on local and virtual (R-REPO-080) | R-RPM-007, Q-RPM-9 |
| `PassThrough` | `true`: a package and a metadata file of a remote are answered from the remote engine's answer | R-REPO-044, kit check 32 |
| `VersionCanon` | the `<EVR>` of R-RPM-004 | delivery rules and the catalogue |
| `DownloadUnit` | `DownloadUnitVersion` | the files of one version one caller fetches at once (its architectures) are one download, as Debian's; metadata are no download |
| `PropertyPrefix` | `rpm.` | `rpm.name`, `rpm.evr`, `rpm.arch`, `rpm.sourceRpm` on every package; `rpm.signatureKey` on a signed one (R-RPM-030); `rpm.unread` on a remote's package whose header Quader does not read (R-RPM-016), and `rpm.unreadBy` once a later read refused it too |
| `MaxDocumentBytes` | 16 MiB | an upstream's `repomd.xml` and a group, module or update file a local takes (R-RPM-011) |
| Bastion facts | error shape `text`; no route read with a body | R-RPM-031 |

**Address.** A `.repo` file names `baseurl=<repo>/<root>`; dnf appends `repodata/repomd.xml`, the files it names and each package's
`location href`:

```ini
# /etc/yum.repos.d/quader-web-rpm-all.repo                          # example
[quader-web-rpm-all]
name=quader web/rpm-all
baseurl=https://quader.example.com/api/rpm/web/rpm-all/el$releasever/$basearch/
username=ci-reader
password=<token>
repo_gpgcheck=1
gpgcheck=0
gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-quader-web-rpm-all
skip_if_unavailable=0
metadata_expire=300
```

- Every repository is reached on the same host and port; no host-root binding is needed.
- Raw file access (`/files/<p>/<r>/<path>`) reads a local repository's packages and generated metadata. A raw deploy answers `409`, as
  for every format not served at `/files/` (Q-ARCH-223); a raw delete of a package runs R-RPM-013, of a generated file answers `409`
  `generated_item` (Q-STOR-181).
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/rpm`, `internal/formatdata/rpm` and
  the composition root names it.

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers with the classes, the presets and `rocky` the default; the kit runs over the format
  (`TestR_RPM_001_Conformance`).
- `curl -X PUT --data-binary @world-2.0-1.noarch.rpm <base>/files/web/rpm-local/el10/x86_64/world-2.0-1.noarch.rpm` answers `409` and
  stores nothing (integration `rpmlocal`, `TestR_RPM_009_R_RPM_013_AnUploadDeleteAndRestore`).

### R-RPM-002 · Paths, metadata roots and the folder depth
Priority: **P2** · Covers: PKG-RPM-002

Built (2026-12-17, package RPM-4): the grammar of a path (Q-RPM-41), the roots and the refusal above the depth of
[paths.go](../../../internal/formats/rpm/paths.go) and [routes.go](../../../internal/formats/rpm/routes.go); unit
`TestR_RPM_002_PathsAndRoots`. Built (2026-12-17, package RPM-5): the change of the depth, checked in the transaction of the
repository's update (`DepthChanged` of [depth.go](../../../internal/formatdata/rpm/depth.go), Q-RPM-45), and the retirement of the roots
it left (`retireRoot` of [build.go](../../../internal/formatdata/rpm/build.go), Q-RPM-46); unit `TestR_RPM_002_ADepthChangeIsChecked`,
integration `TestR_RPM_002_AChangeOfTheFolderDepth`. Built (2026-12-17, package RPM-6): the dot files of a tree (Q-RPM-54). Built
(2026-12-25, package SRF-RPMROOTSUM-1): the bounds of a folder at the change, `depthFits` of
[bounds.go](../../../internal/formatdata/rpm/bounds.go). Built (2026-12-28, package GAP-56): the index job moves the packages
([Q-RPM-35380](#q-rpm-35380--a-change-of-the-folder-depth-is-checked-at-once-and-the-index-job-moves-the-packages)); unit
`TestR_RPM_002_AMovedRowIsTheOneAnUploadWrites`.

- **A path** is at most 16 directories and a file, at most 1,024 bytes; each segment 1 to 255 bytes of letters, digits and `._+~^-`,
  starting with a letter, a digit or `_` (Q-RPM-41). Any other path answers `404` `rpm_not_found` before anything is read.
- **A dot file of a tree** (`.treeinfo`, `.discinfo`) is the one exception: a last segment of a dot and a valid segment, not ending in
  `.rpm` and not below `repodata/` or a member path (R-RPM-019), is a file of the route "any other path" (Q-RPM-54); a directory never starts with a dot.

- **A root** is the directory that holds a `repodata/` folder. The setting `rpm.depth` of a local repository (`0` in the field, a
  number from 0 to 8; an advanced setting) says how many directory levels below the repository name a root: with `0` the repository
  is one root and every package below it is indexed into `<repo>/repodata/`; with `2` every directory of two levels
  (`el10/x86_64/`) is a root of its own and indexes the packages below it, at any depth.
- **A package above the depth** is refused: a `PUT` of `<repo>/el10/hello-1.0-1.noarch.rpm` into a repository of depth 2 answers `422`
  `rpm_path_depth` and names the depth; nothing is stored above a root, so no package is ever left out of the metadata
  silently (Q-RPM-2).
- **A change of the depth** is taken when every stored package, live or in the trash can, lies at least as deep as the new depth, and
  refused with `409` `rpm_depth_conflict` naming how many do not and the first of them. It is refused as well while a root holds an attached
  document (R-RPM-011), which belongs to the root it was uploaded at, when two live packages of one `<NEVRA>` would share a new root
  (R-RPM-010), and when the packages of a new root would pass a root's bounds (R-RPM-009). A taken change is saved at once. The repository's
  index job then moves the packages' rows to their new roots, 500 in a transaction, with the location of each `primary` entry rewritten (no
  package file is read), builds every new root and retires the old ones: their files stay served for `rpm.metadata_keep` and then go
  (Q-RPM-46). Uploads go on meanwhile, into the new roots (Q-RPM-35380). One that read the old depth and commits after the change answers
  `409` `rpm_depth_conflict` and is uploaded again (Q-RPM-45). Clients then need their `baseurl` changed; the settings page says so before it
  saves (R-RPM-026).
- Variables of the `baseurl` (`$releasever`, `$basearch`) are the client's: a layout `el<release>/<arch>/` with depth 2 lets one
  `.repo` file serve every host (`baseurl=<repo>/el$releasever/$basearch/`); the guide shows it (R-RPM-025).
- **Generated paths.** `repodata/` below a root is Quader's: a `PUT` there answers `409` `generated_item`, and so does a `DELETE`
  (Q-STOR-181).
- A remote's roots are its upstream's: any directory whose `repodata/repomd.xml` the upstream serves (R-RPM-015). A virtual's roots
  are its local members' roots and its setting `rpm.paths` (R-RPM-019).

Acceptance criteria:

- Unit (`formats/rpm`, `TestR_RPM_002_PathsAndRoots`, `TestR_RPM_009_WhatAnUploadRefuses`): with depth 2,
  `el10/x86_64/hello-1.0-1.noarch.rpm` and `el10/x86_64/sub/dir/world-1.0-1.noarch.rpm` lie in the root `el10/x86_64`; `.treeinfo` is
  any other file, `10/.hidden/x`, `el10/repodata/.x` and `.rpm` are no path;
  `PUT el10/hello-1.0-1.noarch.rpm` answers `422` `rpm_path_depth`.
- Unit (`formatdata/rpm`, `TestR_RPM_002_ADepthChangeIsChecked`; `rpm/repodata`, `TestR_RPM_002_RelocatePrimary`): a package above the
  new depth and two live packages of one `<NEVRA>` that would share a root refuse the change; a taken change names the new
  roots with what they will list, and a relocated entry is the one `Render` writes for the new `href` and counts as many bytes. A moved row
  is the one an upload to the new root writes (`TestR_RPM_002_AMovedRowIsTheOneAnUploadWrites`).
- Integration `rpmlocal` (`TestR_RPM_002_AChangeOfTheFolderDepth`): both packages are listed in `el10/x86_64/repodata/`; a change to
  depth 3 answers `409` naming 1 package; a change to depth 1 builds `el10/repodata/`, whose `primary` names `x86_64/…`; the old root's
  `repomd.xml` answers `200` until the retention passed and `404` after it, and the index state lists `el10` alone. While the move
  waits, the change is already answered, an upload lands in the new root, one of an unmoved package's `<NEVRA>` answers `409` `rpm_nevra_exists`, and a restore lands in
  the new root; a move that fails leaves the new roots `failed` with the reason, and a reindex ends it.
- Integration `rpmlocal` (`TestR_RPM_009_AFullFolderRefuses`): a change that would join a full root with another answers `409`
  `rpm_depth_conflict` and moves no row; during a move an upload counts what will still move into its folder.

### R-RPM-003 · An RPM file and what Quader reads of it
Priority: **P2** · Covers: quader-only

Built (RPM-3): `Read` of [rpmfile.go](../../../internal/formats/rpm/rpmfile/rpmfile.go) and [header.go](../../../internal/formats/rpm/rpmfile/header.go),
the writer of test packages [rpmtest.go](../../../internal/formats/rpm/rpmtest/rpmtest.go); unit `TestR_RPM_003_*` and
`FuzzR_RPM_003_Read`. The `422` of an upload is the format's (RPM-4), which maps the reader's `rpmfile.ErrMalformed`. The bound of the
file list, the bound of the walk and the charge: package SRF-RPMHDR-1. The entry that repeats another and a script's text: package
SRF-RPMHEADERREAL-1 (2026-12-30).

- Quader reads an RPM file with its own bounded reader (`internal/formats/rpm/rpmfile`, Q-RPM-3): the lead (96 bytes, magic
  `ed ab ee db`, major version 3 or 4), the signature header and the header, both in the header structure of rpm (magic `8e ad e8`,
  index entries and a data store), aligned as rpm aligns them. It never decompresses the payload: everything the metadata need is in
  the header.
- **Bounds**, declared and refused with `422` `rpm_malformed` when exceeded: the signature header at most 64 KiB, the header at most
  32 MiB and 1,000,000 index entries (a kernel's debug package lists about 60,000 files [I]), a string at most 64 KiB but the text of a script, which the header's own
  bound holds (R-RPM-8530), an array at most 1,000,000 values, the joined paths of the file list at most 64 MiB (Q-RPM-206); offsets inside the data store and aligned for their type; types and counts as `rpmtag.h` declares them. A
  header two readers could read differently is refused too: a tag in two entries that differ in type, count or data (an entry that repeats
  another's type, count and data is read once; a region tag, 61 to 63, stands once; Q-RPM-60580), the data of two tags overlapping, the arrays of one list of
  different lengths, a file in a directory the list lacks, the file list of rpm before 4.0.4 (Q-RPM-36). A size is checked before
  anything is allocated from it, and a header is read into memory as its bytes arrive. A fuzz target holds the reader to the bounds.
- **Time and memory follow the header's size.** Entries that do not overlap hold no more bytes than the data store has, so the reader
  refuses the header as overlapping at the entry that takes their sum past the store: it walks at most twice the store, whatever the
  index names. The length of the joined paths is summed before the first is joined. Beside the bounds the reader charges what it is about
  to hold to the memory guard of the upload's request (Q-RPM-207), and it reads within the deadline of an inspection
  ([architecture.md](../architecture.md) R-ARCH-028).
- **What is read:** name, epoch, version, release, arch, the source RPM (`SOURCERPM`; a package with `SOURCEPACKAGE` set or without
  `SOURCERPM` is a source package, whose arch is then `src`, Q-RPM-37), summary, description, URL, license, vendor, group, packager, build host, build time, the sizes (`LONGSIZE` or `SIZE`; the archive's
  `PAYLOADSIZEALT`, `LONGARCHIVESIZE` or `ARCHIVESIZE`, a tag of the header before the signature header's, as `createrepo_c` takes them), the dependencies (`PROVIDES`, `REQUIRES` with their flags and pre-requirement bit, `CONFLICTS`, `OBSOLETES`,
  `RECOMMENDS`, `SUGGESTS`, `SUPPLEMENTS`, `ENHANCES`; of the weak dependencies as rpm before 4.12 wrote them, a requirement with the flag
  `MISSINGOK` is read as a requirement and `OLDSUGGESTS` and `OLDENHANCES` are not read, as `createrepo_c` built without its legacy
  option), the file list (`BASENAMES`, `DIRNAMES`, `DIRINDEXES`, `FILEMODES`, the ghost flag), the changelog (the newest ten entries),
  `MODULARITYLABEL`, and from the signature header its digests and signatures (R-RPM-030). The header's byte range in the file is the
  `header-range` of `primary`.
- **The package's digest** is the SHA-256 of the whole file (the ingestion's, R-STOR-003); it is the `pkgid` of the metadata.

Acceptance criteria:

- Unit (`rpm/rpmfile`): the fixture packages of `testdata/` (built by `rpmbuild`, a few KB each) read to the values `rpm -qp
  --queryformat` printed for them; a truncated file, an offset outside the store, a count over a bound and a header of 33 MiB of
  declared size are refused without reading past the bound; 1,000 index entries that name the same bytes are refused after at most
  twice the store was walked; 1,100 files in one directory name of 64 KiB are refused before a path is joined, a file list of exactly
  64 MiB reads; the charges come before what they charge; the fuzz target runs its seed corpus. An equal second entry of a tag is read
  once and a differing one refused (`TestR_RPM_003_AnEqualSecondEntryIsReadOnce`, `TestR_RPM_009_AHeaderThatRepeatsAnEntryUploads`).

### R-RPM-004 · Names, versions and architectures
Priority: **P2** · Covers: quader-only

Built (RPM-3): `Compare`, `ParseEVR`, `CompareEVR`, `EVR.String` and `ValidName` of
[rpmver.go](../../../internal/formats/rpm/rpmver/rpmver.go); unit `TestR_RPM_004_*` with the 91 rows rpm's own test suite runs
(`tests/rpmvercmp.at`). The `422` `rpm_name_invalid` is the format's (RPM-4); the version pages order versions by `Compare` (R-RPM-026).

- **A name** is the header's `NAME` as written: letters, digits and `._+-`, starting with a letter or digit, at most 255 bytes,
  case-sensitive (`Foo` and `foo` are two packages, as rpm keeps them). Another name is refused with `422` `rpm_name_invalid`.
- **The version** of a package is its `<EVR>`: the epoch written only when it is not 0. Versions compare by rpm's `rpmvercmp` on
  epoch, then version, then release: segments of digits and of letters, digits newer than letters, `~` older than anything and `^`
  newer than the end (Q-RPM-4). The leaf `internal/formats/rpm/rpmver` holds the comparison; its tests carry rpm's own table of
  comparisons.
- **The architecture** is a property of the file (`rpm.arch`), not part of the version: `x86_64`, `aarch64`, `noarch`, `src` and every
  other value the header names. A version's page lists its files per architecture. A published package's architecture is of letters,
  digits and `_` ([Q-RPM-208](#q-rpm-208--an-uploaded-packages-architecture-is-of-letters-digits-and-underscores)).
- **Lengths.** An architecture has at most 64 bytes, a version and a release at most 256 each, in an upload and in an upstream's `primary`
  ([Q-RPM-209](#q-rpm-209--what-the-rows-of-a-primary-keep-is-bounded-by-their-sum)).

Acceptance criteria:

- Unit (`rpm/rpmver`): rpm's comparison table (`1.0` < `1.0.1`, `1.0~rc1` < `1.0`, `1.0^git1` > `1.0`, `2:1.0` > `1:9.9`, `1.0a` <
  `1.0.1`) and the name grammar.

### R-RPM-005 · The metadata Quader writes
Priority: **P2** · Covers: PKG-RPM-004, PKG-RPM-005, PKG-RPM-009, PKG-RPM-010

Built (RPM-3: `Render`, `Frame`, `Writer`, `Attached` and `RepoMD` of [repodata](../../../internal/formats/rpm/repodata/render.go),
unit `TestR_RPM_005_*` against `createrepo_c`'s goldens; 2026-12-17, package RPM-5: the build that writes and publishes the files,
`Assemble` of the leaf [build](../../../internal/formats/rpm/build/build.go) and the job of
[build.go](../../../internal/formatdata/rpm/build.go), unit `TestR_RPM_011_RenderAGeneration`, integration
`TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot`). Built (2026-12-18, package RPM-12): dnf 4, dnf5 and zypper read
the metadata in the e2e set `rpm`, `TestR_RPM_032_R_RPM_023_R_RPM_024_TheClients` of [rpm_test.go](../../../test/e2e/rpm_test.go).
Built (2026-12-25, package SRF-RPMSELFREAD-1): the bounds of an entry, `entryWriter` of
[entry.go](../../../internal/formats/rpm/repodata/entry.go).

For every root of a local or virtual repository Quader writes, as `createrepo_c` does by default (Q-RPM-5):

| File | Content |
|---|---|
| `repodata/repomd.xml` | `revision` (the build's time, R-RPM-012) and one `data` element per file below, each with its `checksum` (SHA-256), `size`, `timestamp` and `location`; no `open-checksum`, no `open-size` (Q-RPM-6) |
| `repodata/<sha256>-primary.xml.zst` | each package: name, arch, version, checksum (`pkgid`), summary, description, packager, URL, times, sizes, `location href` relative to the root, the format block (license, vendor, group, build host, source RPM, header range, the dependencies with weak dependencies, the files of `primary`'s rule) |
| `repodata/<sha256>-filelists.xml.zst` | each package's files and directories, ghosts marked |
| `repodata/<sha256>-other.xml.zst` | each package's newest ten changelog entries |
| `repodata/<sha256>-<type>.<ext>.zst` | a group file, module metadata and update information of the root, when the root has them (R-RPM-011) |
| `repodata/repomd.xml.asc`, `repodata/repomd.xml.key` | the signature and the public key (R-RPM-006) |

- **Always the same, no switches** (Q-RPM-5): `filelists` and `other` are always written (`dnf provides /usr/bin/foo` and
  `dnf changelog` work through every repository; a client that does not need them does not fetch them); the weak dependencies are
  always written (every supported client reads them, and `install_weak_deps=False` is the client's switch); checksums are SHA-256 only
  (every supported client reads them); compression is zstd; no SQLite databases, no zchunk, no delta RPMs.
- **Content-addressed names.** Every file but `repomd.xml` and its `.asc` and `.key` carries its SHA-256 in its name, so a client that
  read `repomd.xml` fetches exactly the files it names, from any replica, while the retention of R-RPM-012 keeps them.
- **Rendered once per package** (Q-RPM-6): at its upload a package's `primary`, `filelists` and `other` entries are rendered from its
  header and stored, each as one zstd frame, with its row. They are written straight into their frames, so an entry is never held
  uncompressed ([Q-RPM-1750](#q-rpm-1750--a-packages-entries-are-written-straight-into-their-frames)). A build writes each file as the frame of the file's head, the frames of its
  packages and the frame of its end, concatenated without decompressing anything.
- **What Quader writes, every reader of Quader reads** ([Q-RPM-2900](#q-rpm-2900--an-entry-is-held-to-its-readers-bounds-while-it-is-written)): a
  package's entry is counted while it is written, by the bounds of the readers of R-RPM-016. One with a token above 256 KiB (a tag with
  its attributes, or a run of text, escaped) or of more than 67,106,816 bytes (64 MiB less 2 KiB) refuses the package (`rpm_malformed`).
- **As `createrepo_c` 1.2.6 renders them**, with its rules of what is left out: a requirement of `rpmlib(…)`, of a file the package lists
  in `primary`, of what it provides itself or repeated, and of `libc.so.6` all but the highest; an entry whose epoch is no number. The
  file's time is the upload's, where `createrepo_c` takes the file's. A control character in a name, version, path or dependency
  refuses the package (`rpm_malformed`), as `createrepo_c` refuses it; in a descriptive field it becomes U+FFFD, and so do U+FFFE and
  U+FFFF, which no client's XML parser takes. The column of the source package's name takes U+FFFD for bytes that are no UTF-8
  ([alpine.md](alpine.md#q-apk-120--a-packages-descriptive-text-is-cleaned-where-the-package-is-read-a-relation-that-is-no-text-refuses-it) Q-APK-120).

Acceptance criteria:

- Unit (`rpm/repodata`): the entries rendered for the fixture packages equal, after canonical XML formatting, those `createrepo_c`
  1.2.6 wrote for them (goldens of a few KB in `testdata/`); a file of three packages' frames decompresses to the well-formed document
  with `packages="3"`; rendering allocates less than one entry of a package whose joined paths are far larger than its header.
- Unit (`rpm/repodata`, `TestR_RPM_005_WhatRenderWritesEveryReaderReads`, `TestR_RPM_005_AnEntryLeavesRoomForItsLocation`), with lowered
  bounds: a value at the bound of a token renders and reads through the readers of a root; one byte more is refused by both, naming the
  part. An entry one element past its bound is refused naming the list; one at the bound still reads at its longest location.
- Integration `rpmlocal`: a root's `repomd.xml` names `primary`, `filelists` and `other`, each fetched by its `location` matches its
  `checksum` and `size` and is served `immutable`; `primary` lists the root's packages with their `location href` relative to the root.
- e2e `rpm`: every client of R-RPM-032 installs through repositories Quader built.

### R-RPM-006 · The metadata signature and the public key
Priority: **P2** · Covers: PKG-RPM-012

Built (2026-12-17, package RPM-5): `openKeys` and `buildRoot` of [build.go](../../../internal/formatdata/rpm/build.go) sign with
`DetachSign`; integration `TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot`. Built (2026-12-18, package RPM-12): the
clients check the signature with `repo_gpgcheck=1` in the e2e set `rpm` ([rpm_test.go](../../../test/e2e/rpm_test.go)).

- **Signature.** Every `repomd.xml` of a local or virtual repository is signed by the repository's primary signing key (R-REPO-080)
  into `repodata/repomd.xml.asc`: a detached, ASCII-armoured OpenPGP signature of the file's bytes (signature type `0x00`, SHA-512),
  made by `internal/openpgp`'s `DetachSign` with that key alone (Q-RPM-8). It is created at the build's time (R-RPM-012), never later
  than the database's time minus 59 s, as Debian's `Date` (Q-DEB-30).
- **No key, no metadata.** A repository with no primary key (every key withheld by a restore's replay, R-REPO-080) publishes nothing
  new: its state reads `no_signing_key` (R-API-090) and clients keep the last signed generation, save for a root a restore's replay took a
  package out of, whose metadata are withheld (R-RPM-012).
- **The public key** is served at `<repo>/signing-key.asc` and at `<root>/repodata/repomd.xml.key` of every root, the same bytes: the
  primary key and, while one exists, the next key (R-RPM-008), armoured, `application/pgp-keys`, an `ETag` of its SHA-256 and
  `Cache-Control: private, max-age=0, must-revalidate`. A reader of the repository reads it; it is no secret, but it shows that the
  repository exists, so it is no anonymous route of a private repository.
- **Packages are not signed by Quader** (PKG-RPM-012): an RPM keeps the signature its publisher made (R-RPM-030). The setup sets
  `repo_gpgcheck=1`; `gpgcheck` follows R-RPM-025.

Acceptance criteria:

- Integration `rpmlocal`: `repomd.xml.asc` verifies with `openpgp.VerifyDetached` against `signing-key.asc` and names one signature;
  `repodata/repomd.xml.key` equals `signing-key.asc`; with every key withheld an upload publishes nothing and the state says
  `no_signing_key`.
- e2e `rpm`: every client installs with `repo_gpgcheck=1`.

### R-RPM-007 · A signing key per local and virtual repository
Priority: **P2** · Covers: PKG-RPM-013

Built (2026-12-17): the platform's custody of R-REPO-080 (package RPM-1); the format's declaration and its key files `signing-key.asc` and
`repomd.xml.key` (package RPM-4, `handleKey` of [handlers.go](../../../internal/formats/rpm/handlers.go)), a change of the keys marking
every root of the repository (`KeysChanged` of [store.go](../../../internal/formatdata/rpm/store.go)); integration
`TestR_RPM_007_TheKeyFilesServeTheRepositorysKey`. The signature of `repomd.xml` is RPM-5's.

- A local or a virtual RPM repository gets its signing key when it is created, from the platform's key custody of R-REPO-080: an
  Ed25519 OpenPGP key (algorithm 22, as Debian's) whose user ID names the repository, created an hour before the database's time
  (Q-RPM-11). A remote has none: it passes its upstream's signature through (R-RPM-015).
- An administrator of the repository may import a key instead (an RSA key of at least 3072 bits or an Ed25519 key, as Debian's
  import rules), for instance an RSA key where clients run in FIPS mode, which may refuse Ed25519 [I].
- The keys are kept, sealed, rotated, withheld, reinstated, journaled and restored as R-REPO-080 says for every format; the API is
  R-API-089's, the screen R-UI-290's. Nothing of the custody is RPM's own but the rotation model (R-RPM-008).

Acceptance criteria:

- Integration `rpmlocal`: a local repository with its primary key serves it as `signing-key.asc` and as every root's
  `repomd.xml.key`; `GET /api/v1/projects/web/repositories/rpm-local/signing-keys` lists it; before it has a key both answer `404`.

### R-RPM-008 · Rotation: announce the next key, then promote it
Priority: **P2** · Covers: PKG-RPM-013

Built: the platform's rotation model `announce` (2026-12-17, package RPM-1; unit test
`TestR_RPM_008_AnnounceServesTheNextKeyAndSignsWithThePrimaryAlone` of [custody_test.go](../../../internal/repokeys/custody_test.go)); the
format's use (2026-12-17, package RPM-5): a build signs with the custody's `Signers`, the primary alone, and a key change builds every
root without delay (`KeysChanged` of [store.go](../../../internal/formatdata/rpm/store.go)); integration
`TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot`. The key panel's command (2026-12-17, package RPM-11):
`keyRefetchCommand` of [repository-signing-keys.ts](../../../web/src/app/features/repositories/repository-signing-keys.ts) (Q-RPM-75), and
beside it since when the next key is announced. The promotion's days (2026-12-19, package SPEC-FOLLOW): `rotationSpanText` of the same
file, counted from when the repository took the next key
([Q-UI-2406](../api-and-ui.md#q-ui-2406--the-promotion-counts-the-days-of-the-rotation-from-when-the-repository-took-the-next-key)); web unit
`repository-signing-keys.spec.ts`.

dnf 4.20 and dnf5 refuse a `.asc` with two signatures [V-run], so an RPM repository cannot co-sign with its next key as Debian's
does (Q-RPM-9). Its rotation model is **announce**:

1. **Create the next key.** From then on `signing-key.asc` and every `repomd.xml.key` hold the primary and the next key; the metadata
   stay signed by the primary alone.
2. **Clients take the next key.** A client whose `gpgkey` is the key URL takes it by itself when the signature changes [V-run]; a
   client that keeps the key in a file (the setup's way, R-RPM-025) fetches the file again. The key panel shows the command and how
   long the next key has been announced (R-UI-290).
3. **Promote.** The next key becomes the primary; the build that follows signs with it at once. A client still holding only the old
   key fails with "Signing key not found" (dnf 4.20, dnf5) or "Bad GPG signature" (dnf 4.7, 4.14) [V-run] until it fetches the key
   file; the announcement is what spares it that, so a promotion soon after it, or a host nobody manages, meets the failure.

- The promotion asks for confirmation and says how many days the next key has been announced; it does not wait for clients, since
  Quader cannot know them.
- A leaked primary key is replaced the same way at once: create the next key, promote it; the old key is retired and its private key
  erased (R-REPO-080). Clients that fetch the key file afterwards trust only the new key.

Acceptance criteria:

- Unit (`repokeys`): the model `announce` serves both keys and signs with the primary only; a promotion signs the next build with the
  new primary.
- Integration `rpmlocal`: after `POST …/signing-keys` (next) `repomd.xml.key` holds two keys and `repomd.xml.asc` one signature of the
  primary; after the promotion `repomd.xml.asc` verifies with the new key alone.

## The local class

### R-RPM-009 · Publishing a package by `PUT`
Priority: **P2** · Covers: PKG-RPM-016

Built (2026-12-17, package RPM-4) for a local repository: `publish` of [upload.go](../../../internal/formats/rpm/upload.go), the commit
of [hooks.go](../../../internal/formats/rpm/hooks.go), the row of `rpm_packages` with the package's three entries rendered once
(Q-RPM-6, migration `00299_rpm.sql`); unit `TestR_RPM_009_*`, integration `TestR_RPM_009_R_RPM_013_AnUploadDeleteAndRestore`. Built
(2026-12-25, package SRF-RPMROOTSUM-1): the bounds of a folder, `RootLimits` of
[root.go](../../../internal/formats/rpm/repodata/root.go) and [bounds.go](../../../internal/formatdata/rpm/bounds.go), migration
`00361_rpm_root_sums.sql`; integration `TestR_RPM_009_AFullFolderRefuses`. The
metadata that list the package are RPM-5's (R-RPM-012), the deploy through a virtual repository RPM-8's; the screen's upload (package
RPM-11) sends the file to this route (Q-RPM-73).

```mermaid
sequenceDiagram
    participant C as curl -T
    participant R as RPM route
    participant S as spool
    participant DB as PostgreSQL
    C->>R: PUT el10/x86_64/hello-1.0-1.el10.x86_64.rpm
    R->>R: path, depth, deploy on hello 1.0-1.el10
    R->>S: the body, once
    R->>R: header: name, file name, entries
    R->>DB: item, version, row of rpm_packages
    DB->>DB: before the commit, trigger: change_seq of el10/x86_64 + 1
    R-->>C: 201 {nevra, root, ...}
```

- A package is published by `PUT <repo>/<path>/<file>.rpm` with the file as the body, by a holder of `deploy` on the package the file
  name names. `curl -T hello-1.0-1.el10.noarch.rpm <repo>/el10/x86_64/` uploads it under its own name: curl appends the file name to a
  URL that ends in `/` [V-doc] curl's manual. The screen's upload asks for the directory and shows the depth (R-RPM-026).
- **The file name is rpm's** (Q-RPM-42): `<name>-<version>-<release>.<arch>.rpm` of the header, `<arch>` `src` for a source package,
  the epoch never part of it, as `rpmbuild` names the files it writes. Any other name answers `422` `rpm_file_name` and names the file
  name the package needs, so the path says which package it holds before its body is read.
- **What is checked**, each a `422` with its code and nothing stored: the file is an RPM (R-RPM-003, `rpm_malformed`; a version, release or
  architecture with `-` or `/`, starting with `.` or empty is no RPM either, nor is one longer than R-RPM-004's lengths or an architecture
  of other characters than its, nor one whose entries the readers of the root's metadata refuse, R-RPM-005: the answer names the part, as in
  "the description takes more than 262144 bytes in the repository's metadata"), its name is valid (R-RPM-004, `rpm_name_invalid`), the file
  name is the header's (`rpm_file_name`), and the path lies at the depth or below (R-RPM-002, `rpm_path_depth`); a path below
  `repodata/` answers `409` `generated_item`.
- **A folder has a size** ([Q-RPM-4250](#q-rpm-4250--a-local-root-lists-no-more-than-quaders-readers-take-of-one-root)): what a root's live
  packages list together stays within what Quader's own readers take of one root. An upload that would pass a bound answers `409`
  `rpm_root_full` and stores nothing; the line names the folder, the list, both numbers, that the limit is Quader's own, and what helps:
  deleting packages, or another folder. While a change of the depth moves packages, a folder counts those still to come (Q-RPM-35380). At its nearest bound a folder holds 2.4 times the packages of Fedora 43 `Everything`.

  | A root's live packages | At most |
  |---|---|
  | the entries of `primary`, of `filelists` and of `other`, each uncompressed | 2,147,481,600 bytes |
  | each of the three as stored | 268,431,360 bytes |
  | what a reader keeps of the rows of `primary` (Q-RPM-209) | 134,217,728 bytes, some 300,000 packages at the lengths of Fedora's |
  | their number | 2,000,000 |
- **Source packages** (`.src.rpm`, arch `src`) are taken and indexed as `createrepo_c` indexes them (Q-RPM-17).
- **The answer** is `201` with a JSON object of the package: `path`, `root`, `nevra`, `name`, `evr`, `arch`, `sha256`, `size` and
  `changeSeq`, the root's `change_seq` the upload raised; `200` with the same object for a repeat (R-RPM-010). The metadata follow within
  the delay of R-RPM-012, and `GET …/index?waitFor=<root>:<changeSeq>` (R-API-090) answers when a client sees it.
- **The item** carries the properties `rpm.name`, `rpm.evr`, `rpm.arch` and `rpm.sourceRpm` (the last empty for a source package).
- A raw deploy through `/files/` answers `409` (R-RPM-001).
- A virtual repository takes a `PUT` for its deploy target (R-RPM-022).

Acceptance criteria:

- Unit (`formats/rpm`): a text file at a package's path answers `422` `rpm_malformed`, a package whose architecture holds a dot or has 65
  bytes, one whose version has 257 and one whose description passes 256 KiB once escaped too, the last naming the description; a package
  under another name `422` `rpm_file_name` naming its own; `PUT el10/x86_64/repodata/hello-1.0-1.noarch.rpm` answers `409`.
- Unit (`rpm/repodata`, `TestR_RPM_009_TheBoundsOfARootAreTheReaders`, `TestR_RPM_009_TwoFullRootsMerge`; `formatdata/rpm`,
  `TestR_RPM_009_AFullFolderSaysWhatHelps`), with lowered bounds: a root at each bound is taken and one past it named; two roots at their
  bounds read back and merge within the bounds the members share.
- Integration `rpmlocal` (`TestR_RPM_009_AFullFolderRefuses`): after uploads, a trash, a restore, a purge and changes of the depth a root's
  sums are those of its live rows; an upload into a full folder answers `409` `rpm_root_full`, also when another transaction fills the
  folder while it waits, stores nothing and leaves the root's `change_seq`; a repeat of stored bytes answers `200`.
- Integration `rpmlocal`: the `PUT` of a package under its own name (the request `curl -T` sends to a URL ending in `/`) answers `201`,
  writes its row with its entries and its properties, and marks its root; a reader without credentials gets `401`, one without
  `deploy` `403`.

### R-RPM-010 · A package once
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-4): `admit` of [upload.go](../../../internal/formats/rpm/upload.go), run again under the package's lock
in `OnCommit`, and the unique index `rpm_packages_nevra` (one live `<NEVRA>` per root); unit `TestR_RPM_010_APackageOnce`,
integration `TestR_RPM_009_R_RPM_013_AnUploadDeleteAndRestore`.

- **A path once.** A `PUT` to a path that holds a package answers `200` and changes nothing when the bytes are the same, `409`
  `rpm_package_exists` when they differ. A deleted package's path takes a new upload once the delete is final (R-RPM-013); until then
  it answers `409` `rpm_package_exists` too.
- **A `<NEVRA>` once per root.** A `PUT` of a package whose `<NEVRA>` another path of the same root holds answers `409`
  `rpm_nevra_exists` and names that path: two files of one `<NEVRA>` in one `primary` would make dnf pick one at random [I].
- A version's other architectures and a source package of the same `<EVR>` are other `<NEVRA>`s and are taken.

Acceptance criteria:

- Integration `rpmlocal`: the same file again answers `200`; other bytes at the path `409`; the same `<NEVRA>` under another name in
  the root `409`; under another root `201`.

### R-RPM-011 · Group files, module metadata and update information
Priority: **P2** · Covers: PKG-RPM-007, PKG-RPM-008

Built (2026-12-17, package RPM-5): the routes `rpm.document.get`, `rpm.document.put` and `rpm.document.delete` of
[documents.go](../../../internal/formats/rpm/documents.go), `CheckAttached` of [attached.go](../../../internal/formats/rpm/repodata/attached.go),
the table `rpm_root_files` (Q-RPM-44); unit `TestR_RPM_011_*`, integration
`TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot`. Built (2026-12-23, package SRF-RPMMETA-1): the bounds of a module
document, `eachModule` of [modules.go](../../../internal/formats/rpm/repodata/modules.go).

A root of a local repository may hold one file of each kind beside its packages, uploaded by `PUT` at a fixed name below the root
(Q-RPM-16):

| `PUT <repo>/<root>/…` | Type in `repomd.xml` | What it is | Checked |
|---|---|---|---|
| `comps.xml` | `group` and `group_zst` | the groups and environments `dnf group install` reads | well-formed XML whose one root element is `comps`, no text around it |
| `modules.yaml` | `modules` | module streams and defaults (RHEL 8 and 9) | YAML documents, each with `document: modulemd`, `modulemd-defaults`, `modulemd-obsoletes` or `modulemd-translations` (Q-RPM-48), within the bounds below |
| `updateinfo.xml` | `updateinfo` | advisories, read by `dnf updateinfo` and `dnf upgrade --security` | well-formed XML whose one root element is `updates`, no text around it |

- Each at most 16 MiB (`MaxDocumentBytes`); a new upload replaces the root's file (a document, not a package: no "once"), a `DELETE`
  removes it; either rebuilds the root. Quader does not check the file against the packages: a group may name a package the root lacks,
  as `createrepo_c -g` allows. A file that fails its check answers `422` `rpm_document_invalid`; a file at a path above the depth
  `422` `rpm_path_depth`.
- **A document of `modules.yaml`** has at most 4 MiB and 100,000 YAML indicators, counted before it is parsed and charged to the memory
  guard, and its kind and identity (Q-RPM-39) are plain values
  ([Q-RPM-210](#q-rpm-210--a-modules-file-is-read-one-bounded-document-at-a-time)).
- **Who.** `PUT` needs `deploy` on the repository, `DELETE` `delete`; `GET` and `HEAD` are a reader's, served as uploaded with an
  `ETag` of its SHA-256 and `Cache-Control: private, no-cache`.
- **The answer** of a `PUT` is `201` for a new file and `200` for a replaced one, with a JSON object: `path`, `root`, `sha256`, `size` and
  `changeSeq` (R-RPM-009); a `DELETE` answers `204`, or `404` where the root holds no such file.
- They are no packages: no scan, no version, no download count, no item (Q-RPM-44).

Acceptance criteria:

- Unit (`rpm/repodata`, `formats/rpm`, `rpm/build`): `CheckAttached` takes each kind and refuses another root element, broken XML, a module
  document of another kind and an empty module file; a module document of 200,000 list entries is refused before a tree is built or charged,
  one that names 5,000 artifacts passes, one whose name is a mapping is refused; the routes answer `201`, `200`, `204` and
  `422 rpm_document_invalid`; a generation names `group`, `group_zst`, `modules` and `updateinfo` with their checksums.
- Integration `rpmlocal`: after `PUT comps.xml` the root's `repomd.xml` names `group` and `group_zst` and their checksums match;
  `PUT modules.yaml` with a document of another kind answers `422`; a `DELETE` of `updateinfo.xml` removes its `data` element in the
  next generation.

### R-RPM-012 · The index build
Priority: **P2** · Covers: PKG-RPM-003, PKG-RPM-006

Built (2026-12-17, package RPM-2 the platform's parts, package RPM-5 the format's build): the job `rpm-index` of
[index.go](../../../internal/formatdata/rpm/index.go) and [build.go](../../../internal/formatdata/rpm/build.go), the leaf
[build](../../../internal/formats/rpm/build/build.go), the table `rpm_root_generations` (migration `00302_rpm_index.sql`), the index
state's service `rpmIndex` of [wire_rpm_index.go](../../../internal/app/wire_rpm_index.go), the rebuild after a restore (the fixup
`rpm-index` of [fixup/rpm.go](../../../internal/backup/fixup/rpm.go)); unit `TestR_RPM_012_*`, integration
`TestR_RPM_012_BuildsUnderLoadAndAStoppedBuild`. The withheld metadata after a restore (2026-12-22, package INDEX-WAIT):
[servecheck.go](../../../internal/formats/rpm/servecheck.go), unit `TestR_RPM_012_AWithheldRootServesNoMetadata`, integration
`TestR_RPM_012_AfterARestoreNoIndexNamesAFileThatIsNotServed` (`rpmvirtual`). `rpm.virtual_index_interval` and the virtual's build (2026-12-17, package RPM-8,
R-RPM-021); the delay bound is not measured (H-4008).

A local repository's metadata are built by the platform's index builds of R-REPO-081, as Debian's (R-DEB-010):

```mermaid
sequenceDiagram
    participant U as upload, delete, document, key or depth change
    participant Q as queue index:<repo>
    participant B as rpm-index
    participant DB as PostgreSQL
    U->>DB: row; before the commit, trigger: change_seq of the root + 1
    U->>Q: enqueue after rpm.index_delay (a key or depth change at once)
    Q->>B: run
    B->>DB: due roots (change_seq > built_seq)
    loop each root, a snapshot of its own
        B->>DB: REPEATABLE READ: documents, generations, frames in pages
        B->>B: each page into the three lists in the spool
        B->>B: repomd.xml, signed with the primary key
        B->>DB: one transaction: files, built_seq, generation, removals
    end
```


- **The job** `rpm-index`, keyed `index:<repository id>`, coalesced, enqueued in the pre-commit step of every change of a root (an
  upload, a delete, an attached file, a key change, a depth change) with the delay `rpm.index_delay`; a key change and a depth change
  enqueue without delay. There is no switch: every change is indexed (PKG-RPM-003).
- **A build** first moves the packages a change of the depth left in other roots (Q-RPM-35380). It then
  lists the roots whose `change_seq` exceeds their `built_seq` (every root for a reindex) and builds each by itself
  (Q-RPM-47): it reads the root's row, its live packages' frames in the order of their paths, its attached documents and its generations
  in a `REPEATABLE READ` snapshot of its own, writes the root's files (R-RPM-005), signs `repomd.xml` (R-RPM-006) with the keys read after
  the snapshot and hands them to the
  publication port, which commits them in one transaction with the root's `built_seq` and generation: a reader sees a root's previous
  generation or its new one, never a mixture. A root whose build fails keeps its published generation and reads `failed` with the
  reason; the others are built.
- **A build holds a page of packages and no list** (Q-RPM-51830). In the snapshot it counts the live packages, which the head of each list
  states, then reads their frames in pages of at most 8 MiB or 2,000 packages. Each page goes into `primary`, `filelists` and `other`, which
  are written to the replica's spool and published from there. A build whose pages hold another number than the count publishes nothing.
- **What a root lists is summed as it changes**: a package's row keeps the size of its three entries, counted while they are written, and
  what a reader keeps of it; the root's row keeps the sums over its live packages and their number, written by the triggers that raise
  `change_seq`. They run in the pre-commit step, so an upload holds the folder's row for its commit only
  ([Q-RPM-72130](#q-rpm-72130--the-roots-row-is-raised-in-the-commit-step),
  [Q-ARCH-1118](../architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there)),
  and the sums are exact whatever runs side by side (Q-RPM-4250). A backup carries both.
- **Time.** `revision`, every `timestamp` and the signature's creation time are the build's PostgreSQL time minus 60 s in whole
  seconds, and at least the previous `revision` plus one (Q-DEB-30's rule); `Last-Modified` of `repomd.xml` is the same time.
- **Retention.** A superseded generation's files stay for `rpm.metadata_keep` (and the three newest generations always), so a client
  that read an older `repomd.xml` still fetches what it names; removals run only inside the job. A root without packages and documents
  publishes an empty generation; a root that a change of the depth left is retired (Q-RPM-46).
- **A restore** raises every root's sequences (R-ARCH-009), and the fix-up `rpm-index` of both restore commands builds every root of every local and
  virtual repository once the restore is done. dnf 4 and 5 take a restored, older `repomd.xml` as well ([Q-ARCH-1543](../architecture.md#q-arch-1543--post-restore-runs-every-fix-up-that-does-not-repair-the-export-the-full-index-builds-included)). Until a root's build published, its `repodata/` answers `503` when the replay took a package out of
  it, here and in every virtual repository above ([Q-ARCH-1534](../architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index),
  Q-RPM-203) or its build was outstanding in the backup (Q-ARCH-1535): every file but `repomd.xml.key`, which no build writes. The package
  files and every other root are served.
- **Recalculation** is the platform's `POST /api/v1/projects/{p}/repositories/{r}/reindex` (R-REPO-016), which rebuilds every root of
  the repository from its rows, and a virtual repository's from its members (R-RPM-021); a build never reads a package file (PKG-RPM-006).
- **Cost**: at the sizes of Fedora 43 `Everything` (Q-RPM-4250) a root of 10,000 packages writes about 25 MB of `primary`, 113 MB of
  `filelists` and 16 MB of `other` uncompressed, 24 MB as frames, copied without compressing; 100,000 packages 242 MB per build. The build's time grows with the root's
  compressed size, not with the number of changes (H-4008).
- **Delay bound**: from the answer of an upload to the commit of a generation that lists it, p99 at most `rpm.index_delay` + 5 s while
  Valkey is available, for a root of 10,000 packages under ten uploads per second (reference sizes, proposed); measured by
  `quader_index_delay_seconds{format="rpm"}` (R-REPO-081).

Configuration (`quader.yaml`):

```yaml
rpm:
  index_delay: 2s              # default; 1s–60s: wait after the first change before a build starts
  metadata_keep: 1h            # default; 10m–168h: how long a superseded generation's files, and a retired root's, stay
  index_wait_max: 30s          # default; 1s–120s: the longest wait of an index state read (R-API-090)
  virtual_index_interval: 60s  # default; 10s–1h: least time between two checks of a virtual repository's members (R-RPM-021)
```

Acceptance criteria:

- Integration `postgres` (`TestR_RPM_012_TheSumsOfARoot`): the sums of a root are those of its live rows after the migration, after each
  statement over rows of several roots, after the cascade of an item's and a repository's deletion, and when two transactions open one
  root; `backup` (`TestR_BAK_021_RestoreEndToEnd`): a restored root keeps the sums the source had.
- Unit (`rpm/build`, `TestR_RPM_012_RetentionAndRetiredRoots`; `config`, `TestR_RPM_012_Config`): the retention keeps the current, the
  three newest and those within the keep; a retired root goes once the keep has passed; the configuration's bounds.
- Integration `rpmlocal` (`TestR_RPM_012_BuildsUnderLoadAndAStoppedBuild`,
  `TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot`): fifty uploads in parallel into one root are all listed in one
  or more generations, fewer builds than uploads; a build stopped before its commit leaves the previous generation served byte for byte;
  every `revision` is at least 30 s before the database's time and later than the previous one; a superseded `primary` answers `200`
  within `rpm.metadata_keep`.
- Integration `rpmvirtual`: after a restore whose replay deletes, brings back and moves packages, no `primary` lists a package that answers
  `404`, before and after the builds, in the local and the virtual repository; the roots no package left are served throughout.

### R-RPM-013 · Deleting a package
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-4; the rebuild package RPM-5's): `handleDelete` of
[handlers.go](../../../internal/formats/rpm/handlers.go) and the storage hooks of [hooks.go](../../../internal/formats/rpm/hooks.go);
unit `TestR_RPM_013_DeleteTrashesAndARestoreKeepsTheNEVRAOnce`, integration `TestR_RPM_009_R_RPM_013_AnUploadDeleteAndRestore` and, for the
rebuild, `TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot`.

- `DELETE <repo>/<path>` of a package, by a holder of `delete`, moves it to the trash can (R-STOR-015) and rebuilds its root; a raw
  delete (`/files/`) and a delete of the items API do the same. The delete is journaled, so a restore of a backup withholds it again
  (Q-DEB-22's rule): the platform's removal journal records it and replays it through the same hooks.
- **What a delete changes** (Q-RPM-43): the row of `rpm_packages` turns `trashed` and its root's `change_seq` rises; the version goes
  to the trash can with its last live file. A purge deletes the item, and its row goes with it by the item's foreign key; the root is
  marked again.
- A restore from the trash can puts it back at its path, refused with `409` `rpm_nevra_exists` while another path of the root holds its
  `<NEVRA>` and with `409` `rpm_root_full` while the root is full (R-RPM-009); after a change of the
  depth it lies in the new root; where the whole version was published again, the platform
  skips the files before that with `version_republished` (R-STOR-023). A refused package stays in the trash can, and the restore's answer
  names it with its code. The replay of a restore after a backup's repeats what the source took and refuses nothing for its size.
- A restore of several packages holds all their package rows before it marks the first root (`PackagesLocker`,
  [storage.md](../storage.md#q-stor-60750--an-act-of-several-packages-takes-all-their-package-rows-before-its-first-unit) Q-STOR-60750). A remote is
  left out: its fill holds a file's row when it asks for the package row.

Acceptance criteria:

- Unit (`formats/rpm`): a delete trashes the row and marks the root; a restore whose `<NEVRA>` another path of the root took meanwhile
  answers `409` `rpm_nevra_exists`, and one into a full folder `409` `rpm_root_full`.
- Integration `rpmlocal` (`TestR_RPM_009_AFullFolderRefuses`): a restore into a full folder leaves the package in the trash can and names
  `rpm_root_full`; the journal's replay of a restore brings it back.
- Integration `rpmlocal`: after a `DELETE` the path answers `404`, its row is `trashed` and its root marked; a restore serves it again;
  a purge removes the row, and the path then takes other bytes.
- Integration `rpmlocal`: the next generation's `primary` lacks the package; a restore lists it again.

### R-RPM-014 · What a repository serves
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-4): the routes of the local class in [routes.go](../../../internal/formats/rpm/routes.go), the
errors of [errors.go](../../../internal/formats/rpm/errors.go); unit `TestR_RPM_014_ErrorsAreOneLineAndA401OffersBasic`, integration
`rpmlocal`; the metadata and the attached documents (2026-12-17, package RPM-5, `serveGenerated` of
[handlers.go](../../../internal/formats/rpm/handlers.go), [documents.go](../../../internal/formats/rpm/documents.go)). Until a root's
first build its `repomd.xml`, `.asc` and metadata files answer `404`. Built (2026-12-17, package RPM-6): the routes of a remote
([remote_handlers.go](../../../internal/formats/rpm/remote_handlers.go)) and the route "any other path", which answers `404`
`rpm_not_found` on a local repository; integration `rpmremote`. Built (2026-12-17, package RPM-8): the routes of a virtual
([handlers_virtual.go](../../../internal/formats/rpm/handlers_virtual.go), [class_virtual.go](../../../internal/formats/rpm/class_virtual.go));
unit `TestR_REPO_065_WhatAProbeOfRPMIsThroughAVirtualRepository` and the kit's, integration `rpmvirtual`.

| Path below `<repo>` | Classes | Route kind | What |
|---|---|---|---|
| `<root>/repodata/repomd.xml`, `….asc` | all | `Metadata` | the root's index and its signature; `Cache-Control: no-cache` |
| `<root>/repodata/repomd.xml.key` | local, virtual | `Computed` | the repository's public keys (R-RPM-006); a remote serves its upstream's, read as a key file (R-RPM-016) |
| `<root>/repodata/<file>` | all | `Download` | a metadata file; immutable when content-addressed (`Cache-Control: max-age=31536000, immutable`); on a remote one without a digest in its name only where `repomd.xml` names it (R-RPM-016) |
| `<path>/<file>.rpm` | all | `Download`; `Upload` (`PUT`, local; through a virtual its deploy target's, Q-RPM-69), `Delete` (local) | a package; through a virtual from the first member that serves it (R-REPO-019) |
| `<root>/comps.xml`, `modules.yaml`, `updateinfo.xml` | all; `PUT` and `DELETE` local | `Metadata`; `Upload`, `Delete` | the attached files (R-RPM-011, Q-RPM-44), a remote's of their kind too (R-RPM-016); `Cache-Control: private, no-cache` |
| `<root>/members/<member tag>/<href>` | virtual; remote, where the upstream is another Quader's virtual repository | `Download` | a member's package `<root>/<href>`, by the path the merged `primary` names (R-RPM-019, Q-RPM-66) |
| `signing-key.asc` | all | `Computed` | local and virtual: the repository's keys; remote: `rpm.upstreamKeys`, `404` without |
| any other path | all; `404` on a local | `Metadata` | a remote passes its upstream's key files, `.treeinfo` and `.discinfo`, anything else is `404` ([Q-RPM-680](#q-rpm-680--of-the-other-files-of-a-tree-a-remote-serves-only-what-quader-has-read-as-what-it-is)); a virtual answers from its first member that has it (Q-RPM-71) |

- `HEAD` is answered for every `GET`; `media.1/media`, which zypper asks first, answers `404` in every class; zypper goes on after it
  [V-run on a local and a virtual].
- **Errors** are one line of `text/plain`; a `401` carries `WWW-Authenticate: Basic realm="quader"` (R-AUTH-002), which zypper needs
  before it sends credentials [V-run]. dnf prints the status and the URL, not the body [V-run].

Acceptance criteria:

- Unit (`formats/rpm`): a refusal is one line `<code>: <message>`; a `401` offers `Basic realm="quader"`; `media.1/media` answers `404`
  `rpm_not_found`.
- Integration `rpmlocal`: a reader without credentials of a private repository gets `401` with the challenge; `media.1/media` answers
  `404`.
- Integration `rpmlocal`: `HEAD repomd.xml` answers its `Content-Length`; `repomd.xml` answers with `Last-Modified` of its `revision`
  and `Cache-Control: private, no-cache`, a content-addressed file with `immutable`.

## The remote class

### R-RPM-015 · A remote passes an upstream tree through
Priority: **P2** · Covers: PKG-RPM-014

Built (2026-12-17, package RPM-6): the adapter of [remote.go](../../../internal/formats/rpm/remote.go) and the reads of
[remote_handlers.go](../../../internal/formats/rpm/remote_handlers.go); unit `TestR_RPM_015_ARemotePassesTheTreeThrough` and the kit's
remote checks (`TestR_RPM_001_Conformance`), integration `TestR_RPM_015_R_RPM_016_R_RPM_017_R_RPM_018_ARemotePassesWhatItsKeysAndRowsVouchFor`.
Built (2026-12-25, package SRL-RPMFILES-1): the other files of a tree, [remote_files.go](../../../internal/formats/rpm/remote_files.go);
unit `TestR_RPM_015_ARemoteServesOfOtherFilesOnlyKeysAndTheTwoTextFiles`, `TestR_RPM_015_TheTypeOfATreesFileIsQuaders`,
`TestR_RPM_015_APublishedKeyFileReachesTheClientWithoutTheTextAroundIt`. Built (2026-12-26, package SRF-RPMREPODATA-1): the same rule for
the upstream's `repomd.xml.key`, its attached documents and the files of `repodata/`; unit
`TestR_RPM_015_AnAttachedDocumentOfAnUpstreamIsHeldToItsKind`, `TestR_RPM_016_OfRepodataARemoteAsksOnlyForWhatRepoMDNames`. Built
(2026-12-31, package SRF-QUADERUPSTREAM-1): the member paths of another Quader, `isPackage` of
[paths.go](../../../internal/formats/rpm/paths.go); unit `TestR_RPM_015_AMemberPathOfTheUpstreamIsAPathOfTheRemote`,
`TestR_RPM_019_AMemberMayBeARemoteOfAnotherQuader`, a subtest of `rpmremote`.

```mermaid
flowchart LR
  dnf["dnf, zypper"] -- "&lt;root&gt;/repodata/repomd.xml, .asc" --> snap["snapshot of the root<br/>(R-RPM-016, R-RPM-017)"]
  snap -- "period 600 s" --> up["upstream tree"]
  snap --> roots[("rpm_remote_roots")]
  roots -- "repomd.xml changed" --> job["rpm-remote-parse"]
  job -- "primary" --> up
  job --> rows[("rpm_remote_packages")]
  dnf -- "a package, a hashed metadata file" --> eng["remote engine:<br/>held to the row, the name, the snapshot"]
  rows --> eng
  eng --> up
  rows --> cat["catalogue, shadowing"]
```

- **The URL** of a remote is the top of an upstream tree, for instance `https://dl.rockylinux.org/pub/rocky/`, and every path below
  the remote is the same path below that URL: `<remote>/10/BaseOS/x86_64/os/repodata/repomd.xml` is
  `https://dl.rockylinux.org/pub/rocky/10/BaseOS/x86_64/os/repodata/repomd.xml`. One remote therefore serves every release, every
  repository and every architecture of a distribution; the client's `baseurl` names the root (R-RPM-025).
- **Byte for byte.** A remote passes `repomd.xml`, its `.asc`, every metadata file `repomd.xml` names and every package as the upstream sent them; it signs
  nothing and rewrites nothing, so a client checks the distribution's own signatures with the distribution's own keys (Q-RPM-18). What it
  cannot pass on it refuses (R-RPM-016): metadata that send a client to another server
  ([Q-RPM-212](#q-rpm-212--a-repository-whose-metadata-send-its-clients-to-another-server-is-refused)), and a form of `primary` that is not
  the list `repomd.xml` names ([Q-RPM-216](#q-rpm-216--the-two-forms-of-primary-are-held-to-one-checksum-of-the-lists-text)).
- **Another Quader as the upstream.** Its virtual repository names a member's package `members/<member tag>/<path>`. The remote asks that
  path of its upstream, holds the file to the checksum of its index row and stores it under the same path. A virtual repository over such a
  remote puts its own member's tag in front; each step of a chain adds two of the 16 directories and 25 of the 1,024 bytes a path may have
  (Q-RPM-41). A package whose path passes either is not listed by the remote.
- **No metalink, no mirror list** (Q-RPM-22): a remote reads one URL. The presets name hosts that serve the files themselves
  [V-live]; a mirror closer to the installation is a URL like any other.
- A distribution's release that reaches its end moves to an archive host; its remote's URL changes then (H-4004).

Acceptance criteria:

- Integration `rpmremote` (the counting stub `test/rpmstub`): `repomd.xml`, its `.asc`, a metadata file and a package read through the
  remote equal the stub's bytes; a second read of a package asks the stub nothing.

### R-RPM-016 · Remote: periods, digests and the parsed rows
Priority: **P2** · Covers: PKG-RPM-014

Built (RPM-3: the readers `ReadRepoMD`, `ReadPrimary` and `Decompress` of [upstream.go](../../../internal/formats/rpm/repodata/upstream.go)
and [stream.go](../../../internal/formats/rpm/repodata/stream.go), unit `TestR_RPM_016_*` and `FuzzR_RPM_016_ReadPrimary`). Built
(2026-12-17, package RPM-6): the snapshot of [remote_snapshot.go](../../../internal/formats/rpm/remote_snapshot.go) (Q-RPM-55), the digests
of `BeforeArtifact` and `PrepareFill` in [remote.go](../../../internal/formats/rpm/remote.go), the job of
[remote_parse.go](../../../internal/formatdata/rpm/remote_parse.go) (Q-RPM-57) and its rows (migration `00304_rpm_remote.sql`), the record
of a cached package of [remote_fill.go](../../../internal/formats/rpm/remote_fill.go) (Q-RPM-59) and the catalogue of
[remote_catalogue.go](../../../internal/formats/rpm/remote_catalogue.go) (Q-RPM-60); unit `TestR_RPM_016_TheSnapshotAndTheDigests`,
`TestR_RPM_016_ACachedPackageIsAVersion`, integration `rpmremote`. Built (2026-12-19, packages INDEX-ON-DEMAND and LOOKUP-ROOTS): the
catalogue's roots as levels and Read the index of a root, [read_index.go](../../../internal/formats/rpm/read_index.go) and `ReadRemoteRoot`
of [remote_parse.go](../../../internal/formatdata/rpm/remote_parse.go) (Q-RPM-101); unit `TestR_CUR_007_*` of
[catalogue_read_test.go](../../../internal/formats/rpm/catalogue_read_test.go), the subtest `R-CUR-007 a first lookup names the root …` of
`rpmremote`. Built (2026-12-23, package SRF-RPMMETA-1): the lengths, the sum of the rows and each element once, in `ReadPrimary`. Built
(2026-12-24, package SRF-RPMBASE-1): the refusal of metadata that send a client elsewhere, the hook of
[remote_addresses.go](../../../internal/formats/rpm/remote_addresses.go) over the scan of
[addresses.go](../../../internal/formats/rpm/repodata/addresses.go); unit `TestR_RPM_016_AFileThatNamesAnotherServerIsFound`,
`TestR_RPM_016_ARepoMDThatSendsItsClientsElsewhereIsNoSnapshot`, `TestR_RPM_016_AMetadataFileThatSendsItsClientsElsewhereIsNotStored`,
`FuzzR_RPM_016_CheckAddresses`, the subtest `R-RPM-016 a primary that sends dnf to another server …` of `rpmremote`. Built
(2026-12-24, package SRF-RPMZCK-1): the reader of zchunk files, [zchunk.go](../../../internal/formats/rpm/repodata/zchunk.go) over
[zstdpieces.go](../../../internal/formats/untrusted/zstdpieces.go), and `readPrimary` of
[remote_parse.go](../../../internal/formatdata/rpm/remote_parse.go); unit `TestR_RPM_016_AZchunkFile*`,
`TestR_RPM_016_ThePrimaryIsReadInTheFormTheRemoteHas`, `TestR_RPM_019_AMemberThatNamesTheZchunkFormsAloneIsMerged`,
`FuzzR_RPM_016_Zchunk`. Built (2026-12-24, package SRF-RPMZCKSAME-1): the one checksum of both forms of `primary`, `Named` of
[upstream.go](../../../internal/formats/rpm/repodata/upstream.go) and the hash in `CheckAddresses`; unit
`TestR_RPM_016_BothFormsOfPrimaryAreHeldToOneChecksum`, `TestR_RPM_016_AListIsHeldToTheTextItsRepoMDNames`,
`TestR_RPM_016_TheTwoFormsOfPrimaryAreOneText`. Held since 2026-12-24 (package SRF-RPMPRIMARYDB-1): the SQLite form of the lists passes
as named; unit `TestR_RPM_016_TheSQLiteFormOfAListIsPassedOnAsNamed`. Built (2026-12-26, package GAP-51c): a package that does not read
costs only itself, and a namespace is known by its name, `stream` of [stream.go](../../../internal/formats/rpm/repodata/stream.go) and
[names.go](../../../internal/formats/rpm/repodata/names.go) (Q-RPM-9710); unit `TestR_RPM_016_APackageThatDoesNotReadCostsOnlyItself`,
`TestR_RPM_016_WhatIsNoPackagesFaultRefusesThePrimary`, `TestR_RPM_016_ANamespaceIsKnownByItsNameNotItsPrefix`, the subtest
`R-RPM-016 a package that does not read …` of `rpmremote`. A package whose path below the repository passes the bounds of a path
(Q-RPM-41) has no row either (2026-12-31): unit `TestR_RPM_016_APackagePastTheBoundsOfAPathHasNoRow`, the subtest
`R-RPM-016 a package whose path passes …` of `rpmremote`. Built (2027-01-01, package SRF-RPMUNLISTEDRULE-1): the delivery rules by the
package's row or its header, `RPMRemote` of [servefacts.go](../../../internal/servefacts/servefacts.go), `BeforeArtifactWith` of
[remote.go](../../../internal/formats/rpm/remote.go), migration `00426_rpm_remote_facts.sql`
([Q-RPM-85330](#q-rpm-85330--the-rules-and-the-check-of-a-remotes-package-go-by-its-row-else-by-its-header)); unit
`TestR_RPM_016_AListedPackageIsDecidedByItsRowBeforeTheFetch`, `TestR_RPM_016_AnUnlistedPackageIsDecidedByWhatItsFileSays`,
`TestR_CUR_004_ARefusedRPMPackageAnswersTheSameStoredOrNot`, the subtest `R-RPM-016 the delivery rules decide …` of `rpmremote`.

- **Periods** (Q-RPM-19): `repomd.xml` and its `.asc` are metadata of the remote's period (600 s); a metadata file whose name carries
  its SHA-256 and every package are immutable; any other file (a metadata file of an older upstream without hashes in its name, a key
  file, `.treeinfo`) is metadata of the period. Not found is remembered 300 s.
- **Other files of the tree** ([Q-RPM-680](#q-rpm-680--of-the-other-files-of-a-tree-a-remote-serves-only-what-quader-has-read-as-what-it-is),
  [Q-RPM-6120](#q-rpm-6120--a-remote-serves-of-an-upstreams-repodata-only-what-repomdxml-names-and-reads-the-key-and-the-attached-documents)).
  Beside packages and the files a folder's `repomd.xml` names, a remote serves only what Quader has read as what it is, under the media type
  of that reading:

  | File | Served when | Media type |
  |---|---|---|
  | `.treeinfo`, `.discinfo` | UTF-8 without NUL, at most 256 KiB | `text/plain; charset=utf-8` |
  | `repodata/repomd.xml.key`, and any other name | one or more armored OpenPGP public key blocks, no secret key material, at most 256 KiB, and no program (`#!`); the key's validity is the client's to judge. Text a distribution writes around the blocks is not passed on ([Q-RPM-1871](#q-rpm-1871--of-a-published-key-file-a-client-gets-the-armoured-blocks-not-the-text-around-them)) | `application/pgp-keys` |
  | `comps.xml`, `updateinfo.xml`, `modules.yaml` beside the packages | of its kind, by the check of an upload (R-RPM-011), at most 16 MiB; otherwise `502` `upstream_error` with the rule it breaks, nothing stored | `text/xml; charset=utf-8`, `application/yaml` |
  | a file of `repodata/` without a digest in its name | the folder's stored `repomd.xml` names it; otherwise `404` `rpm_not_found`, and the upstream is not asked | `application/octet-stream` |
  | everything else | never: `404` `rpm_not_found`, nothing stored; a generic remote of the same tree serves it | – |
- **One snapshot** (Q-RPM-55). `repomd.xml` and its `.asc` are fetched and stored together, as the root's row in `rpm_remote_roots`, and
  served from it; a metadata file a stored `repomd.xml` names is held to the `checksum` it names, a hashed one also to its name's
  SHA-256, or SHA-512 as openSUSE names its files (`502` `upstream_integrity_mismatch` and nothing stored otherwise, Q-RPM-56,
  Q-RPM-64).
- **No other server** ([Q-RPM-212](#q-rpm-212--a-repository-whose-metadata-send-its-clients-to-another-server-is-refused),
  [Q-RPM-213](#q-rpm-213--a-metadata-file-is-examined-by-a-scan-for-the-one-element-while-it-is-fetched)).
  dnf takes a file from another server when its `location` has an `xml:base` or an absolute `href`; the rules, the digests and the rows of
  the remote then see nothing of it. The remote refuses such metadata, `502` `upstream_error` naming the address, a refusal of Quader's own on the tab **Downloads** (R-CUR-034):

  | What names another server | What a client gets |
  |---|---|
  | `repomd.xml`, or a `location` of it that is no metadata file of the root's `repodata/` | the stored snapshot, the refusal recorded with the root and shown (Q-RPM-27610); `502` with none stored |
  | a `location` in any file of `repodata/`, or a delta's `filename` | `502`, nothing stored; the first client of a file whose name carries its digest receives it cut |

  A relative `href` passes, also one with `..`, which stays on Quader's host. `primary`, `filelists` and `other` and their zchunk forms
  (`primary_zck`), which dnf5 and zypper prefer, must be XML
  ([Q-RPM-214](#q-rpm-214--the-zchunk-form-of-a-list-is-read-by-a-reader-of-its-own)). A file in a compression Quader does not read is
  refused ([Q-RPM-215](#q-rpm-215--a-metadata-file-in-a-compression-quader-does-not-read-is-refused)). Any other file whose content is no XML
  passes, among them the SQLite form of the lists (`primary_db`, `filelists_db`, `other_db`): it is held to its name and to the checksum
  `repomd.xml` states, and not read ([Q-RPM-217](#q-rpm-217--the-sqlite-form-of-a-list-is-passed-on-as-named-not-read), H-5022).
- **One list in both forms** ([Q-RPM-216](#q-rpm-216--the-two-forms-of-primary-are-held-to-one-checksum-of-the-lists-text)). Where a `repomd.xml` names
  `primary` and `primary_zck`, the text of each is held at its fill to one checksum: the `open-checksum` of `primary`, or that of `primary_zck`
  where `primary` states none of SHA-1 or SHA-2. The form that is another text is `502` `upstream_error` with the reason and is not stored; the
  other form and `repomd.xml` stay served. Where neither states one, `primary_zck` alone is refused. So the rows, which the parse reads from
  one form, are the list of the other too (H-5002 names what is left).
- **The parse.** When a root's `repomd.xml` changes, a job (`rpm-remote-parse`, keyed `parse:<repository id>`) reads that root's `primary`
  once, or `primary_zck` where the remote has that form alone, streaming and bounded (R-RPM-003's string bounds, R-RPM-004's lengths and a location of 1,024 bytes; 4 GiB decompressed, a
  dictionary or window of 64 MiB
  ([Q-ARCH-1560](../architecture.md#q-arch-1560--a-foreign-stream-decodes-with-a-dictionary-or-window-of-at-most-64-mib)), a token 256 KiB,
  a package element 64 MiB; Q-RPM-38), into rows: name, `<EVR>`, arch, `location href`, size and SHA-256 of each package. The rows of a root
  hold at most 256 MiB, some 640,000 packages at the lengths of Fedora's
  ([Q-RPM-209](#q-rpm-209--what-the-rows-of-a-primary-keep-is-bounded-by-their-sum)). A package names its `name`, `arch`, `version`,
  `checksum`, `size` and `location` once each: of two, a client might take the one Quader did not decide on; its `location` has no
  `xml:base`. A package that breaks a rule or a bound of one package is left out, alone, and counted in the log; a `primary` that passes a
  bound of the file, names another server, or of which no package reads is refused whole and the root keeps its previous rows
  ([Q-RPM-9710](#q-rpm-9710--an-entry-of-an-upstreams-lists-that-does-not-read-costs-only-itself)). The rows serve the package lists and pages, the shadowing check, the
  advisories and the digest check of a package's fill: a package the rows name is held to their checksum (SHA-1, SHA-256 or SHA-512; `502`
  `upstream_integrity_mismatch` otherwise); one they do not name yet is stored, and the parse that names it removes it when its SHA-256
  differs (H-4120). The parse fetches `primary` through the remote, so it is held to its name and the snapshot; the rows of a root change in
  one transaction (Q-RPM-57). `filelists` and `other` are passed through and not parsed.
- **A cached package is a version** of its package (Q-RPM-59, [Q-RPM-20090](#q-rpm-20090--a-cached-package-no-row-names-is-identified-by-its-header)). The first of these that says something names it:

  | Source | When | The version |
  |---|---|---|
  | The parsed row of its path | the package was held to a checksum, and the row still names that one | the row's `<EVR>` |
  | Its own header | no row yet, or never, or `integrity.checksumPolicy` compares no checksum; the fill reads the header, and only then | the header's `<EVR>`, spelled as a row's |
  | The row with the checksum of its bytes, else its file name | a header Quader does not read | the row's `<EVR>`, or `<version>-<release>` without an epoch; the file is marked `rpm.unread` ([Q-RPM-20110](#q-rpm-20110--a-cached-package-whose-header-does-not-read-is-stored-and-marked)) |

  The version goes with its last cached file, whatever the files are named. While another architecture's file is stored it stays, and that
  file becomes its lead ([Q-RPM-70720](#q-rpm-70720--a-cached-version-stays-while-one-of-its-files-is-stored)). What can still keep a file name's version: [H-5120](#h-5120--a-cached-package-can-keep-the-version-of-its-file-name).
- **The delivery rules** ([Q-RPM-85330](#q-rpm-85330--the-rules-and-the-check-of-a-remotes-package-go-by-its-row-else-by-its-header)). A rule
  decides by the name and the version of the package's row, with the epoch, and for a file no row lists by its header, which the remote reads
  before it answers. A file name delivers nothing. A version's rule names its `<EVR>`,
  the epoch included where it is not 0.

  | The package file | Decided by | When |
  |---|---|---|
  | stored | its version's row | at every download |
  | not stored, listed by a parsed row | that row | before the fetch |
  | the same, where `integrity.checksumPolicy` is `ignore` or `pass-through` and the row passes | its header too: the fetch is held, and no byte leaves before the decision. A package whose header Quader does not read answers `404` until a row names its bytes. A package the remote does not store, and a `HEAD`, are decided by the row alone | after the fetch |
  | not stored, listed by none | the package its name says, where the rules refuse that package whole | before the fetch |
  | the same, not refused so | its header: the fetch is held, and no byte leaves before the decision | after the fetch |
  | the same, with a header Quader does not read | nothing names it: `404` with `Cache-Control: no-store`, until a parsed row does | after the fetch |
  | the same, in a remote that stores no packages (`cache.storeArtifacts: false`) | nothing names it: `404` with `Cache-Control: no-store`, until a parsed row does | before the fetch |

  A `HEAD` of a file that only its header can decide stores nothing and is answered the same `404`, without a request upstream. A remote without rules holds nothing.
- **Cost** [I]: Fedora 43's `Everything` tree lists 77,664 packages in a `primary` of 191 MB uncompressed, 16 MB as zstd [V-live]; its
  parse reads those 16 MB once per change of the tree and writes 77,664 rows of about 150 bytes.
- The catalogue of a remote (the package list before anything is cached, PKG-RPM-014) is those rows, the newest `<EVR>` first; its search
  finds the names that hold every word asked (Q-RPM-60). Its one level is a root: the roots the remote names, then those it holds, each
  with whether its `primary` is parsed; a root lists its packages and a search may be held to one (Q-RPM-101).
- **Read the index** of a root (remote-curation.md Q-CUR-297): a queue row whose name is the root's path (`10/BaseOS/x86_64/os`, `.` the
  top of the tree) takes the root's snapshot as a request for its `repomd.xml` does (R-RPM-017) and parses its `primary` in the run,
  charged to who starts it. A lookup a person asks that no parsed root answers starts it on the screen (one opened from an address
  offers it) for the next root the remote names whose `primary` is not parsed: the preset's, in its order (Q-RPM-101), or `.` for a URL
  of no preset (Q-CUR-298, [Q-CUR-301](../remote-curation.md#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name)).

Acceptance criteria:

- Unit (`formats/rpm`, `TestR_RPM_016_*`): a hashed metadata file is held to its name and the snapshot, a package to its row; a stored
  package becomes the version of the row it was held to, else of its header with the epoch, else of its row or its file name with the mark, and
  goes with its file; a
  header and a row of one package spell one version.
- Unit (`formats/rpm`): a listed package is refused by its row's version and epoch without a request upstream, whatever its file name says;
  one no row lists is refused by its header, and no byte of it reaches the client; a refused package answers the same, stored or not.
- Integration `rpmremote`: the same over the stub, listed and not; a `HEAD` of an unlisted package, and any request of one in a remote that
  stores no packages, is a `404` without a request upstream; under a checksum policy that compares nothing a listed package of a blocked
  version in its header is refused, and no byte of it reaches the client.
- Integration `rpmremote`: a package fetched before its row exists and the file of a second architecture fetched after it are one version; the
  removal of its files removes it, also where the file name names no package.
- Unit (`rpm/repodata`, `TestR_RPM_016_*`): each length at its bound reads and is refused one byte above it, as a second of each element is; the
  package that passes the sum refuses the file. Of three packages the one that does not read is left out and counted, whichever rule or bound
  of one package it breaks; the faults of the file refuse it. A `primary` under other prefixes gives the rows and the elements of the same one
  under createrepo_c's.
- Integration `rpmremote`: of the stub's three packages one has a name that is none: the other two are listed, the file is passed on as it is.
- Unit (`rpm/repodata`, `formats/rpm`, `TestR_RPM_016_*`): the scan finds a base, an absolute `href` and a delta's address however the file
  writes them, passes them in a comment, a CDATA section or another element, and refuses an encoding, a declaration or a reference that would
  hide one; the `primary` of `createrepo_c --baseurl` is refused at its fill under a name with its digest and without; a `repomd.xml` with a
  base leaves the stored snapshot served.
- Unit (`rpm/repodata`, `formats/rpm`, `TestR_RPM_016_*`): the files `zck` wrote of createrepo_c's `primary`, with a trained dictionary and
  without, read to its bytes; damaged or cut at any byte, or with a header that says other than the chunks hold, they are refused; the
  zchunk form of a `primary` with a base is refused at its fill.
- Unit (`rpm/repodata`, `formats/rpm`, `TestR_RPM_016_*`): of a root that names both forms of `primary`, the form whose text is not the one
  stated is refused at its fill, under a name with its digest and without, and the other form and `repomd.xml` are served; a root of one form
  is held to no `open-checksum`.
- Unit (`formats/rpm`, `TestR_RPM_016_*`): the database `createrepo_c --database` wrote passes as each of the three SQLite forms, in each
  compression real roots use, under a name with its digest and without, and `repomd.xml` keeps its entries; one changed byte is `502`
  `upstream_integrity_mismatch`.
- Unit (`formats/rpm`, `TestR_RPM_015_*`, `TestR_RPM_016_*`): `repomd.xml.key` as openSUSE and SUSE publish it is served, a file there that
  is no key is `404`; an attached document of its kind is stored, any other is `502` with the rule; no request is built for a file of
  `repodata/` that `repomd.xml` does not name.
- Integration `rpmremote`: `repomd.xml.key` comes as `application/pgp-keys`; a file `repomd.xml` does not name is `404` and the stub is not asked.
- Integration `rpmremote`: a `primary` whose package names another server answers `502` with that server, twice, and is not stored.
- Integration `rpmremote`: a package whose bytes differ from the SHA-256 `primary` names answers `502` and is not stored; a changed
  `repomd.xml` at the stub is served after the period and parsed once; the remote's package list shows the stub's packages before any
  was fetched.

### R-RPM-017 · Remote: the upstream's metadata signature
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-6): the check of [remote_snapshot.go](../../../internal/formats/rpm/remote_snapshot.go) and
`signing-key.asc` of [remote_handlers.go](../../../internal/formats/rpm/remote_handlers.go); unit `TestR_RPM_017_TheUpstreamKeysDecide`,
integration `rpmremote`. Built (2026-12-17, package RPM-7): the presets' keys, the leaf [keys](../../../internal/formats/rpm/keys/keys.go);
unit `TestR_RPM_017_TheKeysOfThePresets`. Built (2026-12-18, package PGP-V3): version 3 signatures, read by
[packets.go](../../../internal/openpgp/packets.go), and openSUSE's key in its preset (Q-RPM-89); unit
`TestR_RPM_017_AVersion3SignatureVerifiesUnderTheRulesOfVersion4`, `TestR_RPM_017_OpenSUSEsKeyVerifiesItsVersion3Signature`. Built
(2026-12-18, package SUSE-KEYS): SUSE's keys and openSUSE's Backports keys in the leaf (Q-RPM-97); unit
`TestR_RPM_017_TheKeysOfThePresets`. Built (2026-12-25, package SRF-RPMKEYSAVE-1): the keys' checks on save,
[validate_rpm.go](../../../internal/repository/validate_rpm.go) (Q-RPM-1870); unit
`TestR_RPM_017_ARemotesUpstreamKeysAreCheckedOnSave`, `TestR_RPM_017_R_DEB_020_ARemotesUpstreamKeysAreTakenAsPublished`,
`TestR_DEB_020_AnUpstreamsKeyFileIsTakenAsItIsPublished`, `TestR_DEB_020_AKeyWhoseSigningSubkeyHasEndedCountsAsExpired` (Q-RPM-1872). Built
(2026-12-26, package SRF-EXPIREDARCHIVE-1): `rpm.acceptExpiredKeys` (Q-RPM-14500); unit
`TestR_DEB_020_R_RPM_017_ARemoteThatAcceptsExpiredKeysRelaxesTheExpiryNowAlone`, `TestR_RPM_017_R_DEB_020_ARemoteIsToldToAcceptExpiredKeys`,
`TestR_RPM_017_AnExpiredKeyVerifiesTheMetadataOfAnArchive`, a subtest of integration `rpmremote`. Built (2026-12-30, package
SRF-RPMREVISIONBACK-1): an upstream that went back to older metadata is named (Q-RPM-60590); unit
`TestR_RPM_017_AnUpstreamThatWentBackIsNamed`, `TestR_RPM_017_TheTimeOfAnIndex`, a subtest of integration `rpmremote`.

- **`rpm.upstreamKeys`** of a remote holds the OpenPGP keys that sign its upstream's `repomd.xml` (the key file as the upstream publishes
  it: armoured, 1 to 32 keys, at most 64 KiB, a details setting). A change of them is checked as one of `deb.upstreamKeys` is
  ([debian.md](debian.md) R-DEB-020, [Q-RPM-1870](#q-rpm-1870--a-remotes-upstream-keys-are-checked-on-save-as-debians-are)). With one valid
  key, one that can verify a signature now ([Q-RPM-1872](#q-rpm-1872--a-key-that-can-verify-no-signature-now-is-no-valid-key-at-a-save)), the text is saved as pasted: text around the armoured blocks is passed over, and so is a key that is expired, revoked or not yet
  valid. A refusal is a 422 `invalid_value` at `/rpm/upstreamKeys`, the detail naming the key by its user ID, then its fingerprint.

  | The text holds | Reason |
  |---|---|
  | no valid key, because its keys have expired; `names` holds their user IDs | `expired` |
  | no armoured public key, a block that does not read, secret key material, more than 32 keys (expired ones count), a non-signing key, an RSA key above 8192 bits, or only revoked or not yet valid keys | `public_key` |
  | a signing key too weak to trust (RSA or DSA below 2048 bits, [Q-DEB-380](debian.md#q-deb-380--a-dsa-key-below-2048-bits-verifies-nothing-the-floor-of-rsa)) | `weak_key` |

  The repository document lists the keys read-only in `rpm.upstreamKeyList`, as `deb.upstreamKeyList` does, and the settings name them
  with **Replace the keys** and **Remove the keys** ([api-and-ui.md](../api-and-ui.md) Q-UI-2064, Q-UI-2097). The settings show when each upstream key ends. When the last one of a remote ends within 30 days, the alert
  `QuaderUpstreamKeysExpiring` fires
  ([Q-DEB-76180](debian.md#q-deb-76180--an-alert-warns-30-days-before-a-remotes-last-upstream-key-ends)).

  A key taken out stays out after a restore, which disables a remote left without one
  ([Q-REPO-61180](../repositories-and-proxy.md#q-repo-61180--the-upstream-keys-of-every-format-are-one-part-and-a-remote-left-with-weaker-keys-is-disabled)).

- **`rpm.acceptExpiredKeys`** (default `false`, a details setting) is for a remote of an archive that no longer changes: a key that has
  expired since verifies what it signed while it was valid, and a file whose keys have all expired is saved. Every other rule stays: a
  signature dated after the key's expiry, a revoked or weak key and a weak hash verify nothing. The repository carries the warning
  `rpm_expired_keys_accepted` while it is on; without keys it answers 422 `needs_other` at `/rpm/acceptExpiredKeys`
  ([Q-RPM-14500](#q-rpm-14500--a-remote-of-an-archive-accepts-keys-that-have-expired-since-by-a-setting-of-its-own),
  [Q-RPM-14502](#q-rpm-14502--only-the-expiry-of-today-is-waived)). The refusal `expired` names it beside the distribution's current key.
- With keys set, a fetched `repomd.xml` is stored only with a `repomd.xml.asc` that one of them verifies; a missing or failing
  signature keeps the previously stored pair (served) or, with none stored, answers `502` `rpm_upstream_signature_invalid` (Q-RPM-20,
  Q-RPM-56). A change of the keys or of `rpm.acceptExpiredKeys` checks the stored pair again before it is served.
- **What the remote holds is shown** ([Q-RPM-27610](#q-rpm-27610--a-remote-names-the-folders-it-holds-with-their-revision-and-a-refusal)):
  each root with its revision, when it last changed and, where a newer pair was refused, since when, why and which keys that pair's signature
  names (`GET …/index`, the section **Indexes** of the settings). RPM metadata has no expiry, unlike Debian's `Valid-Until`: no client
  notices an upstream that stopped updating, so the revision's date is what tells an administrator. A root refused with nothing stored has
  no row; it stands among the remote's failed downloads with `rpm_upstream_signature_invalid`. Where the upstream went back to an older
  state, the root says since when and from which date, until the newest state is reached again or the remote's address changes. The date is
  the revision's, or, where the revision is a name, the newest time `repomd.xml` gives its files
  ([Q-RPM-60590](#q-rpm-60590--an-older-index-is-taken-and-shown-not-refused)).
- **Presets carry them** (Q-REPO-379's rule, Q-RPM-61): the release keys of Rocky Linux 8, 9 and 10, AlmaLinux 8, 9 and 10 and CentOS's
  signing key, which signs CentOS Stream 9 and 10, as the distributions publish them at the time of Quader's release; each verified with
  Quader's own check the `repomd.xml` of `BaseOS` of its release on 2026-12-17 [V-live]. Fedora and EPEL sign no metadata [V-live: no
  `repomd.xml.asc`], so their presets carry none and their remotes trust TLS (H-4001). openSUSE signs the `repomd.xml` of Tumbleweed,
  Leap 16.0 and Leap 15.6 with a version 3 signature of the openSUSE Project Signing Key, which its preset carries; Quader's check verified
  the three on 2026-12-18 [V-live] (Q-RPM-89). Leap's packages are signed by openSUSE, its Backports and SUSE, whose keys the preset
  carries as well (Q-RPM-97). The same keys sign the distributions' packages, so the release also ships them as the anchors `rocky-keys`,
  `almalinux-keys`, `centos-stream-keys`, `opensuse-keys` and `suse-keys` (signatures.md R-SIG-017, Q-SIG-516, Q-SIG-517, Q-SIG-519,
  Q-SIG-520).
- **A version 3 signature** (openSUSE's metadata and packages, CentOS Stream 9's packages) is checked under the rules of version 4
  (Q-RPM-89): RSA over a binary or text document, a hash version 4 accepts, the hash's first two octets equal to the packet's before the
  RSA check, made by a version 4 key or subkey whose key ID it names and that could sign, unexpired and unrevoked, at the signature's
  time. A version 3 key is not read, and Quader never makes a version 3 signature.
- A signing key too weak to trust and an RSA key above 8192 bits verify nothing, whenever they were saved: the `502` names the key by its
  user ID and says which of the two it is
  ([Q-DEB-1320](debian.md#q-deb-1320--a-signature-of-a-configured-key-too-weak-to-trust-says-so-by-the-keys-name),
  [Q-SIG-68460](../signatures.md#q-sig-68460--every-rsa-key-entered-to-verify-with-has-2048-to-8192-bits)).
- `signing-key.asc` of a remote serves `rpm.upstreamKeys`, so a client's setup takes the distribution's keys from the same place as a
  local's (R-RPM-025).
- A key the upstream adds later (a new release's key) is added to the setting by an administrator; the refusal names the fingerprint the
  refused signature claims, or its key ID, the fingerprint's last 16 digits, where the packet names no fingerprint (Q-RPM-90), in the
  `502`'s detail and recorded with the root.

Acceptance criteria:

- Integration `rpmremote`: with the stub's key set, a `repomd.xml` signed by another key is not served (the old pair stays, or `502`);
  with no keys set the same file is served.
- Integration `rpmremote`: an upstream that serves its earlier `repomd.xml` again is named with `wentBack` in the index state and counted
  once; the newest one again ends it.
- Unit (`internal/openpgp`, milliseconds, packets of half a kilobyte the test signs with an RSA fixture key): a version 3 signature
  verifies, and fails with a changed document, another key ID, a changed hash tag, a version 6 key of the same RSA key; MD5, SHA-1, a key
  other than RSA, a type other than a document's and a version 3 key are refused. Unit (`formats/rpm/keys`, milliseconds, Leap 15.6's
  `repomd.xml` and its signature, 12 KB, read 2026-12-18): the preset's openSUSE key verifies it.

### R-RPM-018 · Remote: presets, the connection test, the probe, shadowing
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-6): the shadowing lookup, `ServesName` of
[remote_catalogue.go](../../../internal/formats/rpm/remote_catalogue.go) (Q-RPM-58); unit
`TestR_RPM_018_TheShadowingLookupReadsTheVirtualsRoots`. Built (2026-12-21, package OFFLINE-NAMES): the lookup of an offline remote
(Q-RPM-200, Q-RPM-201, Q-RPM-202). Built (2026-12-17, package RPM-7): the presets of
[presets.go](../../../internal/formats/rpm/presets.go), the hint and the stage Signature of
[probe_hint.go](../../../internal/formats/rpm/probe_hint.go) and [remote_probe.go](../../../internal/formats/rpm/remote_probe.go) (Q-RPM-63,
[architecture.md](../architecture.md) Q-ARCH-1339); unit
`TestR_RPM_018_ThePresets`, `TestR_RPM_018_TheConnectionTestsStages`, integration
`TestR_RPM_015_R_RPM_016_R_RPM_017_R_RPM_018_ARemotePassesWhatItsKeysAndRowsVouchFor`. Built (2027-01-01, package SRF-RPMSHADOWLEFTOUT-1):
the names of the packages a parse leaves out, `Unread` of [stream.go](../../../internal/formats/rpm/repodata/stream.go), migration
`00433_rpm_remote_left_out.sql`; unit `TestR_RPM_018_APackageLeftOutKeepsItsName`, `TestR_RPM_018_TheNamesLeftOutAreKeptOnceAndBounded`, the
subtest "R-RPM-018 a package the parse leaves out …" of `rpmremote`. Built (2026-12-18, package SUSE-KEYS): SUSE's and openSUSE's
Backports keys in the preset `opensuse` (Q-RPM-97); unit `TestR_RPM_018_ThePresets`. Built (2026-12-18, package RPM-KEYS-FORM): a signing
upstream without keys fails the stage Signature and the key Quader ships for it, or else its `repomd.xml.key`, is offered (Q-RPM-94,
Q-RPM-100, Q-RPM-95, `ProbeKeyFile` of
[repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-678, the form's **Use this key** of [api-and-ui.md](../api-and-ui.md)
Q-UI-2378), and the settings page's notice of a saved remote whose stored signature no key checks (Q-UI-2379); unit
`TestR_RPM_018_ASigningUpstreamWithoutKeysIsNamedAndItsKeyOffered`, `TestR_RPM_018_AKeyQuaderShipsIsOfferedBeforeTheUpstreamsKeyFile`,
`TestR_RPM_018_ARemoteWithoutKeysWhoseStoredSignatureAKeyCouldCheckIsNamed`,
the web's `repository-create.spec.ts` and `repository-detail.spec.ts`, the subtest "R-RPM-018 a remote without keys names the roots …" of
integration `rpmremote`. Built (2026-12-25, package SRF-TESTEXPIRED-1): the stage names keys that have expired (Q-RPM-1873); unit
`TestR_RPM_018_TheConnectionTestNamesAnExpiredKey`. Built (2027-01-01, package SRF-RPMSTAGE-1): the stage Package list
([Q-RPM-99680](#q-rpm-99680--the-connection-test-reads-the-package-list)); unit `TestR_RPM_018_TheConnectionTestReadsThePackageList`.

The presets (R-REPO-062; Q-RPM-23), each a tree whose `baseurl`s the setup knows (R-RPM-025), with the file its probe reads:

| `id` | Display name | `url` | `ProbePath` | Keys |
|---|---|---|---|---|
| `rocky` (default) | Rocky Linux | `https://dl.rockylinux.org/pub/rocky/` | `10/BaseOS/x86_64/os/repodata/repomd.xml` | the release keys of Rocky Linux 8, 9 and 10 |
| `almalinux` | AlmaLinux | `https://repo.almalinux.org/almalinux/` | `10/BaseOS/x86_64/os/repodata/repomd.xml` | the release keys of AlmaLinux 8, 9 and 10 |
| `centos-stream` | CentOS Stream | `https://mirror.stream.centos.org/` | `10-stream/BaseOS/x86_64/os/repodata/repomd.xml` | CentOS's signing key |
| `fedora` | Fedora | `https://dl.fedoraproject.org/pub/fedora/linux/` | `development/rawhide/Everything/x86_64/os/repodata/repomd.xml` | none |
| `epel` | EPEL | `https://dl.fedoraproject.org/pub/epel/` | `10/Everything/x86_64/repodata/repomd.xml` | none |
| `opensuse` | openSUSE | `https://downloadcontentcdn.opensuse.org/` | `tumbleweed/repo/oss/repodata/repomd.xml` | the openSUSE Project Signing Key, which signs in version 3 packets (Q-RPM-89), openSUSE's two Backports keys and SUSE's three package keys (Q-RPM-97) |

Every probe answered `200` on 2026-12-17 [V-live]. `download.opensuse.org` answers `repomd.xml` itself and redirects every other file to
a mirror near the asker (`mirror.stadtwerke-soest.de` from Germany), a host no preset can name; its content host
`downloadcontentcdn.opensuse.org` answers every file itself, the same `repomd.xml` included [V-live], so the preset names that host
(Q-RPM-62).

- **The connection test** (R-UI-288) of an RPM remote checks the signature in the stage Signature (Q-RPM-63): it reads the probe's `repomd.xml` whole
  and `repomd.xml.asc` beside it, and says how many metadata files `repomd.xml` lists (`dataFiles`), the request for the signature and
  its status, how many keys `rpm.upstreamKeys` holds (`upstreamKeys`, `none` without) and the key that verified the pair by its user
  ID (`signedBy`, which says so of a key without one; its fingerprint is a detail, [api-and-ui.md](../api-and-ui.md) R-UI-283). With keys, a signature they do not verify,
  or none, fails it with `rpm_upstream_signature_invalid` and the sentence a remote's refusal has, which names the key the signature
  names (by its key ID where the packet names no fingerprint, Q-RPM-90); the stage then shows the signature's request and answer. Keys
  that have all expired, saved or typed, fail it with `upstream_keys_expired` and their user IDs (`expiredKey`,
  [Q-RPM-1873](#q-rpm-1873--a-connection-test-runs-with-a-key-that-has-expired-and-its-stage-signature-names-it)); with
  `rpm.acceptExpiredKeys` they are tried, and `signerExpired` is the day the key of `signedBy` expired. Where a key Quader ships verifies
  the pair, it is offered beside them as it is without keys
  ([Q-DEB-76170](debian.md#q-deb-76170--the-connection-test-offers-the-keys-quader-ships-that-verify-what-it-has-read)). A
  `repomd.xml` Quader does not read fails it with `rpm_repomd_unreadable`.
- **The stage *Package list*** (`packageList`) follows the signature. It reads the `primary` that `repomd.xml` names and fails when it sends
  clients to another server (`rpm_package_list_elsewhere`, whose message names the address). A list larger than the test reads passes as
  not checked. So does a `repomd.xml` that names no `primary` Quader reads, such as the SQLite form alone. A list that does not come, or
  that a remote refuses for another reason, fails it with `rpm_package_list_unreadable`. The test reads at most 64 MiB of the list as it is
  served and keeps nothing of it; its facts are `size` and, where the list was not checked, `checkedAgainst`
  ([Q-RPM-99680](#q-rpm-99680--the-connection-test-reads-the-package-list)).
- **Without keys** the stage Signature passes where the upstream signs nothing, or signs only with a signature packet of a version Quader does not
  read (`signatureVersion`). Where `repomd.xml.asc` holds a signature of a version Quader verifies, 3 as openSUSE's (Q-RPM-89), 4 or 6, it
  fails with `rpm_upstream_keys_missing` (Q-RPM-94). Where a key Quader ships with a preset verifies the pair, that key is offered for
  `rpm.upstreamKeys` with its user ID, fingerprint, creation date and the preset (Q-RPM-100); otherwise the stage asks `repomd.xml.key`
  beside the signature, at most 64 KiB, through the remote's own client, and offers the one key of that file that verifies the pair
  (Q-RPM-95). The form puts an offered key in the field only when the administrator clicks **Use this key**. A key file that is absent,
  larger, or holds no key that verifies offers nothing, and the form leads to the field instead.
- **A saved remote without keys** whose fills stored a root's `repomd.xml.asc` with a signature of version 3, 4 or 6, the same rule, says so
  on its settings page under Upstream, with **Test the connection** and **Enter the keys yourself** (`GET …/upstream-signatures`, which
  reads what the remote stored and asks no upstream; [api-and-ui.md](../api-and-ui.md) Q-UI-2379). A preset with its keys, an upstream that
  signs nothing, and a remote no fill has reached yet show nothing.

```mermaid
flowchart LR
  http["HTTP: GET &lt;root&gt;/repodata/repomd.xml"] --> fmt["Format: the hint"]
  fmt --> sig["Signature: repomd.xml read,<br/>GET repomd.xml.asc"]
  sig -- "keys, one verifies" --> ok["passed: signedBy"]
  ok --> list["Package list: GET the primary<br/>that repomd.xml names, scanned"]
  none --> list
  list -- "names another server" --> away["rpm_package_list_elsewhere"]
  list -- "not served, or refused" --> nolist["rpm_package_list_unreadable"]
  list -- "clean, or larger than the test reads" --> pass["passed: size"]
  sig -- "keys, all expired, not accepted" --> old["upstream_keys_expired:<br/>expiredKey"]
  sig -- "keys, refused" --> bad["rpm_upstream_signature_invalid,<br/>the .asc request and answer"]
  sig -- "no keys, no signature a key checks" --> none["passed: upstreamKeys none"]
  sig -- "no keys, a v3, v4 or v6 signature" --> shipped{"a key Quader ships verifies?"}
  shipped -- yes --> ship["rpm_upstream_keys_missing,<br/>offer: the shipped key and its preset"]
  shipped -- no --> key["GET repomd.xml.key"]
  key --> miss["rpm_upstream_keys_missing,<br/>offer: the key that verifies"]
```

- **The hint** (`ProbeHinter`) fails the stage Format: a web page answered with `2xx` gets `rpm_root_expected`, the sentence that an RPM
  remote's URL is the top of a tree or a root; `404` or `410` gets `rpm_root_absent`, the sentence that the URL is no root. A URL that is
  a root passes, and the stage Signature's request names it.
- **The top of a tree** that is no preset, such as a company's mirror, is tested at a folder of the tree
  ([Q-RPM-27630](#q-rpm-27630--the-connection-test-of-a-trees-top-takes-a-folder-of-the-tree)): the test takes `path`, a folder below
  the URL with `repodata/repomd.xml` in it, and every stage asks there. After `rpm_root_absent` the form offers **Try a folder**.
- **Shadowing** (R-REPO-048): a name a local member of a virtual holds is looked up in a remote's parsed rows of the roots the
  virtual's `rpm.paths` names (Q-RPM-58); with no paths the remote serves no name, and a root not parsed yet answers "not known" and
  makes the parse job fetch it. An entry Quader leaves out of a root (Q-RPM-9710) counts by its name: the upload is a shadowing.
  Where a root has more than 1,000 such names, every name no row lists counts as served, until a list with fewer is read. One without a
  name that reads is not known to the check. A root whose `repomd.xml` was renewed and whose new `primary` is not parsed yet is answered for by the names
  parsed before. A further path in `rpm.paths` asks about the names the local members hold: one the remote serves in the new roots and no
  parsed row lists in those before ([Q-REPO-205360](../repositories-and-proxy.md#q-repo-205360--a-virtual-repository-that-serves-more-of-its-remote-members-asks-first)). A stored root past its period is renewed first at a configuration change; a publish queues the renewal (R-REPO-048). A root
  the upstream lacks is recorded and counts as serving nothing until the remote's period of a missing file has passed since it was asked, or
  its credential or headers change (Q-RPM-70). Roots and such records are of the address the remote has now: another `remote.url` drops them all,
  and neither a pair nor a `404` of an address the repository has left is recorded (R-REPO-011, [Q-REPO-85600](../repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now)).
- **Shadowing beside an offline remote** (R-REPO-048 step 3). It serves what it stores and asks no upstream: `rpm.paths` says which roots
  are asked, the stored files say what is known of them
  ([Q-RPM-200](#q-rpm-200--an-offline-remotes-root-is-settled-by-the-index-it-stores),
  [Q-RPM-201](#q-rpm-201--an-offline-remote-serves-the-names-of-the-package-files-it-holds)):

  | Below the roots of `rpm.paths` the remote stores | Answer |
  |---|---|
  | a parsed row, or a package file, of the name | served |
  | a root's `repomd.xml` and its `primary`, not parsed yet | "not known" until the parse, which needs no upstream |
  | neither, in every root | not served; nothing is fetched |

Acceptance criteria:

- Unit (`formats/rpm`): the presets register, `rocky` the default, each with its probe path and its keys (`TestR_RPM_018_ThePresets`);
  the stage Signature and the hint (`TestR_RPM_018_TheConnectionTestsStages`); without keys, the key file asked and its key offered or
  not (`TestR_RPM_018_ASigningUpstreamWithoutKeysIsNamedAndItsKeyOffered`); the keys pinned by fingerprint
  (`TestR_RPM_017_TheKeysOfThePresets`); an offline remote answers from what it stores, and a parse that ends between two reads is found
  by its rows (`TestR_RPM_018_AnOfflineRemoteServesOnlyWhatItStores`); an offline remote's miss serves the stored snapshot
  (`TestR_RPM_016_AnOfflineRemotesMissIsNoAnswerOfItsUpstream`).
- Integration `rpmremote` (about 0.6 s): an offline remote that stored nothing does not serve the name, a stored index not parsed yet keeps
  the answer "not known" until its parse, a held package serves its name, and no root is recorded as absent. Integration `rpmvirtual`
  (about 0.8 s): a member without **manage** publishes the first version of a name beside an offline remote that stores nothing.
- Integration `rpmremote`: the connection test against the stub shows the format's stage with the signature verified, another key
  refused with the signature's request, and no keys failed with the stub's key offered.

## The virtual class

### R-RPM-019 · Virtual: roots, the merge and the members' paths
Priority: **P2** · Covers: PKG-RPM-015

Built (RPM-3: the choice of packages, `Merge` of [merge.go](../../../internal/formats/rpm/repodata/merge.go); 2026-12-17, package RPM-8:
the roots, the merge of the members' files and the member paths, `buildVirtual` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go), `Relocate` and `ReadPackageIDs` of
[upstream.go](../../../internal/formats/rpm/repodata/upstream.go), `handleMember` of
[handlers_virtual.go](../../../internal/formats/rpm/handlers_virtual.go)); unit `TestR_RPM_019_*`, integration
`TestR_RPM_019_R_RPM_020_R_RPM_021_R_RPM_022_AVirtualMergesItsMembersUnderItsOwnKey`. Built (2026-12-18, package RPM-CUT): a caller who
may not fill a remote member reads the metadata cut to what the member caches (Q-RPM-98), `newExposer` and `serveCut` of
[exposed.go](../../../internal/formats/rpm/exposed.go); unit `TestR_RPM_019_ACallerWhoMayNotFillARemoteMemberReadsWhatItCaches`, the
subtest `R-RPM-019 a reader who may not fill the remote member reads what its cache holds` of `rpmvirtual`. Built (2026-12-26, package
GAP-51c): a remote member's package that does not read costs only itself, `merge` and `follow` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go) (Q-RPM-9710); unit
`TestR_RPM_019_APackageOfARemoteMemberThatDoesNotReadCostsOnlyItself`, `TestR_RPM_019_AnEntryOfTheOtherListsThatDoesNotReadIsNamed`.

```mermaid
flowchart LR
  L["local member<br/>its published &lt;root&gt;"] --> M
  R["remote member<br/>snapshot of a root of rpm.paths"] --> M
  M["merge in member order<br/>rules, claims, first &lt;NEVRA&gt;"] --> P["primary: href members/&lt;tag&gt;/&lt;href&gt;<br/>filelists, other by pkgid<br/>updateinfo, group, modules"]
  P --> S["signed with the virtual's key<br/>&lt;root&gt;/repodata/"]
  S --> C["dnf, zypper"]
  C -- "&lt;root&gt;/members/&lt;tag&gt;/&lt;href&gt;" --> H["that member, its read and fill rules"]
```

- **Roots.** A virtual repository serves the roots of its local members and the roots its setting `rpm.paths` lists (paths below its
  remote members, `10/BaseOS/x86_64/os`), as Debian's virtual serves its suites (Q-DEB-21; Q-RPM-24). The setting stands in the virtual's
  form once a remote member is chosen, because a remote member contributes nothing without it; a path of no member answers `404`, and so
  does a remote member's path the setting lacks, a new release's (`11/BaseOS/x86_64/os`) until its paths are added. At most 256 roots per
  virtual. A root of `rpm.paths` that no member has publishes an empty generation, and a remote member's upstream that lacks it is recorded
  as lacking it (Q-RPM-70).
- **The merge.** For each root, the members' packages in the members' order; a `<NEVRA>` comes from the first member that has it, so a
  local package shadows a remote's of the same `<NEVRA>`; `filelists` and `other` follow `primary`'s choice by `pkgid` (Q-RPM-25). A package a
  remote member's delivery rules refuse is left out, by its name and `<EVR>` ([remote-curation.md](../remote-curation.md) R-CUR-001);
  advisories, groups and modules that name it stay. A remote member's package is listed when
  its entries in all three lists read; else it is left out of the three, and a `<NEVRA>` comes from the next member that has it (Q-RPM-9710).
  A package whose path below `members/` is longer than a path may be (1,024 bytes, 16 folders) is left out and counted in the log. A member
  whose `repomd.xml` names no `primary` that reads stops the root with `member_invalid` and its name (Q-RPM-114540).
- **A folder has the size of one folder** ([Q-RPM-114530](#q-rpm-114530--a-folder-of-a-virtual-repository-has-the-size-of-one-folder)). The
  members of a root, local ones included, share the 256 MiB of rows of R-RPM-016, some seven repositories of the size of Fedora's
  `Everything`, and the 4 GiB of a list. What the merge takes counts: a package two members hold counts once, one a rule or a claim leaves out
  not at all. Past a bound the root fails with `members_too_large` and keeps its generation.
- **Member paths.** Every package's `location href` becomes `members/<member tag>/<the member's href>`, below the root, so a client
  asks `<root>/members/<member tag>/<href>` (Q-RPM-66). The tag is 16 hex digits of a hash of the member's row ID (`formats.MemberTag`): the
  path names no member, on any endpoint and through a Bastion (R-EP-018, R-BAS-114), and a member's rename moves no path. The element's other bytes stay the member's where it uses createrepo_c's prefixes (Q-RPM-9710). Such a path resolves on that member, which must
  be an active member of the virtual (`404` otherwise), with the virtual's patterns, pins and claims, the member's read rule and a remote
  member's fill rule (R-AUTHZ-009), as Debian's (R-DEB-027); the answer names the member in `Quader-Resolved-From`. A remote member's
  index that sends a client to another server is refused by that member (R-RPM-016): the root fails with `member_invalid` and keeps its
  generation, as for any member whose metadata do not read (R-RPM-021).
- **A caller who may not fill** a remote member (its `remote.cacheFillAction`, R-AUTHZ-008, or an endpoint with `cache_fill: false`,
  R-EP-019) reads the merged metadata cut to what that member caches, signed with the virtual's key at the request, so every package listed
  to it can be downloaded (R-EP-018, Q-RPM-98). The right is decided on the path of the root's `repomd.xml`, which a grant of the fill
  action limited to package names does not reach (R-AUTHZ-005): its holder is not shown an uncached package it could fill. On an endpoint
  without rules the attached documents pass through. A caller who may fill every remote member reads the merge as published.
- **The gate.** The merged `repomd.xml`, its signature and its files list every member's packages, one merge for every caller: reading
  them needs read without package restriction on every active member, else `403` `rpm_members_unreadable` (Q-RPM-67, as Debian's
  Q-DEB-19). A package by its own path and a member path follow the member's read rule alone.
- **Claims.** A name a local member claims is taken from the claiming member alone (R-REPO-023): a remote's package of that name is
  left out of the merge.

Acceptance criteria:

- Integration `rpmvirtual`: a virtual over a local (root `el10/x86_64`) and a remote of the stub (root `10/BaseOS/x86_64/os` in
  `rpm.paths`) serves both roots; a `<NEVRA>` both hold comes from the local; a claimed name hides the remote's; a package read at its
  member path equals the member's bytes; with `cacheFillAction` `deploy`, a reader who may not fill reads metadata that list the local
  package and the remote's cached one, not its uncached one, verify with the virtual's key and name the merged `updateinfo`.
- Unit (`formatdata/rpm`): a package whose path no request can name below its member is in none of the lists, one at the bound is
  (`TestR_RPM_019_APackageWhosePathIsTooLongUnderItsMemberIsLeftOut`); a member without a `primary` fails the root under its name
  (`TestR_RPM_019_AMemberWithoutAPackageListFailsUnderItsName`).
- Unit (`formatdata/rpm`): two members past the shared bound fail the root with `members_too_large` and what each adds, a member past it
  alone as `member_invalid` under its own name; two members that hold the same packages, or other builds of them, merge where one fits
  (`TestR_RPM_019_APackageTwoMembersHoldCountsOnce`); an index a remote member refuses fails it as `member_invalid` under the member's name. A remote member's package of which one
  entry does not read is in none of the merged lists and the next member's copy is; a list that lacks a package without such an entry, and an
  unreadable entry of a local member, fail the root.

### R-RPM-020 · Virtual: advisories, groups and modules are merged
Priority: **P2** · Covers: PKG-RPM-015

Built (RPM-3: `MergeUpdateinfo` and `MergeComps` of [merge.go](../../../internal/formats/rpm/repodata/merge.go), `MergeModules` of
[modules.go](../../../internal/formats/rpm/repodata/modules.go), unit
`TestR_RPM_020_*`; 2026-12-17, package RPM-8: the build that runs them, `attached` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go)); integration `rpmvirtual`.

Unlike the catalogue's merge (PKG-RPM-015 leaves advisories out), a virtual merges the members' other metadata of a root, so that
`dnf upgrade --security`, `dnf group install` and the module streams of RHEL 8 and 9 work through it (Q-RPM-26):

| Type | Merge |
|---|---|
| `updateinfo` | the union of the members' `update` elements; an `id` two members carry comes from the first |
| `group` | the union of the members' groups, environments and categories; an `id` two members carry comes from the first, whole; of any other element (`langpacks`) the first member's (Q-RPM-40). So a local member adds no package to a distribution's group; it defines one of its own |
| `modules` | the members' YAML documents one after another; a module stream two members carry (name, stream, version, context, arch) comes from the first, and so does a default of one module, an obsolete and a translation of one stream (Q-RPM-39) |

- Without `modules`, dnf on RHEL 8 and 9 would treat a remote's modular packages as ordinary ones and pick the newest stream's [I];
  merging them keeps the client's stream choice.
- Each merged file and each member's file has at most 256 MiB. A member's element is copied byte for byte (Q-RPM-38), or
  under the merged file's prefixes; an advisory or a group that does not read is left out, alone (Q-RPM-9710). The members' files are read
  one after the other, a modules file within R-RPM-011's bounds of a document (Q-RPM-210) and refused whole.

Acceptance criteria:

- Integration `rpmvirtual`: a virtual over two members with an `updateinfo` each names both members' advisories once; a module
  document of the stub's root is present in the virtual's `modules`.
- Unit (`rpm/repodata`): `stream: 1.10` and `stream: 1.1` are two streams, `20` and `"20"` one; a document of an unknown kind is kept once. An advisory
  and a group past a bound are left out and the others merged (`TestR_RPM_020_AnAdvisoryOrAGroupThatDoesNotReadCostsOnlyItself`).

### R-RPM-021 · Virtual: its own key, the build and the refresh
Priority: **P2** · Covers: PKG-RPM-013, PKG-RPM-015

Built (2026-12-17, package RPM-8): [virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go),
[virtual_store.go](../../../internal/formatdata/rpm/virtual_store.go), the task `rpm-index-refresh` of
[index.go](../../../internal/formatdata/rpm/index.go), the wiring of [wire_rpm_virtual.go](../../../internal/app/wire_rpm_virtual.go),
migration `00306_rpm_virtual.sql`; unit `TestR_RPM_019_*`, `TestR_RPM_021_*`, integration `rpmvirtual`. The reindex of a virtual
repository (package RPM-REINDEX): `KeepsIndex` of [index.go](../../../internal/formatdata/rpm/index.go) and `inputsUnchanged` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go), [Q-RPM-102](#q-rpm-102--a-virtual-repository-is-reindexed-by-its-own-build).

- A virtual repository signs its merged `repomd.xml` with its own key (R-RPM-007), as Debian's (Q-RPM-27): its clients trust one key
  whatever its members are. A remote member's upstream signature is checked by that remote (R-RPM-017) before the virtual merges it.
- **The build** is the job of R-RPM-012 for the virtual: a local member's generation and a remote member's changed `repomd.xml` enqueue
  it; the periodic task enqueues it at most every `rpm.virtual_index_interval` to look at remote members' metadata whose period passed.
  The merged lists go to the replica's spool as they are merged, `primary`'s elements into a file of their own first, since its head
  states the number of packages (Q-RPM-51830).
  A remote member's metadata are decompressed, merged and compressed again: the build's cost grows with the remote root's size (Fedora's
  `Everything`, 1.2 GB uncompressed, takes seconds of CPU [I]).
- **A member that fails** with a stored copy contributes it; one without fails the build, which keeps the previous generation (Q-DEB-21's
  rule): the root reads `failed` with the reason `member_unavailable` (an upstream that could not be asked, retried) or `member_invalid`
  (metadata that do not read beyond single entries (Q-RPM-9710), do not hold to their checksums or pass a bound by themselves, rebuilt by the
  member's next change), each with the member's name behind the code. `member_withheld` is a local member
  whose metadata are withheld after a restore (Q-ARCH-1534): the member's build queues this one again.
- **Members too large together** (R-RPM-019) read `members_too_large: <what> <bound>, <member> <bytes>, …, +<n>`: `rows` or the list's type
  with its bound in bytes, then the members read with what each adds, the largest first, and the number of those the reason has no room for.
  The members after the one that passes the bound are not read. The root is merged again once an input below changes or a full build asks;
  until then a build reads the members' `repomd.xml` alone and records the check.
- **Inputs.** A root records the fingerprint of what its merge read: the `serving_version` of the virtual, of each nested one and of each
  member (R-REPO-011), each remote member's delivery rules (their mode and revision), the claims, the signing keys and each member's
  `repomd.xml`. A build whose inputs did not change publishes nothing and records the check (Q-RPM-68), so
  the refresh does not make clients download new metadata every interval; one after a failed build publishes. The keys are opened after the
  members are merged, as a local build does (R-RPM-012): a key withdrawn meanwhile signs nothing, and the record names the keys that signed
  ([Q-DEB-63060](debian.md#q-deb-63060--a-merge-opens-its-signing-keys-after-the-last-member)). Besides the triggers above, a change of the virtual or of a
  member, of a remote member's delivery rules, a claim and a key change enqueue the build at once; a change of only a description or notes
  enqueues none ([Q-RPM-114730](#q-rpm-114730--a-remote-members-delivery-rules-are-an-input-of-a-virtual-repositorys-build)).
  A folder whose build fails keeps its last list, which may name a package a rule refuses since, until a build publishes; the download is
  decided by the member's rules at each request (R-RPM-016).
- A build uses the members, settings and claims stored when it runs, on whichever replica, and decides no name by claims older than the
  digest it records ([Q-RPM-98720](#q-rpm-98720--a-build-reads-its-repository-and-the-claims-as-they-are-stored-when-it-runs)).
- **The reindex** (R-REPO-016) of a virtual repository is this build, full: every root is merged, signed and published again whether or
  not its inputs changed, and it answers `202` with the job `rpm-index`, as a local repository's does. A remote answers `400`.

Acceptance criteria:

- Integration `rpmvirtual`: a block of a remote member's package takes it off the virtual's list at once, and the rule's removal brings it back.
- Integration `rpmvirtual`: the virtual's `repomd.xml.asc` verifies with the virtual's key and not with a member's; a new package of the
  local member is listed by the virtual within `rpm.index_delay` + 5 s; the stub's changed tree is listed after the period and the
  interval; a reindex of the virtual answers `202`, its job succeeds and gives the root of `rpm.paths` no member holds a new generation,
  and a reindex of the remote member answers `400`.
- Unit `TestR_RPM_021_AReindexOfAVirtualRepositoryMergesItsRootsAgain` (`formatdata/rpm`): a local and a virtual repository keep an index
  of their own and a remote does not; a reindex's build of a root whose inputs did not change publishes, an automatic one records the check.
- Unit `TestR_RPM_021_AKeyWithdrawnDuringAMergeSignsNothing` (`formatdata/rpm`): nothing is published, and a root of a repository without a
  key is not read. `TestR_RPM_006_AKeyWithdrawnWhileABuildWaitsSignsNothing`: the same during the wait for the clock.
- Unit `TestR_RPM_021_AListTooLargeToMergeFailsUnderAName` (`formatdata/rpm`), with lowered bounds: a local member's file above the bound
  of a stored file reads `member_invalid` with the member's name, a merged list above its bound `members_too_large`.
- Unit (`formatdata/rpm`), with lowered bounds: the reason names the bound and the members, the largest first, in at most 256 characters, and
  the members after the one that passed are not read (`TestR_RPM_021_MembersTooLargeTogetherAreNamedWithWhatEachAdds`,
  `TestR_RPM_021_AReasonNamesAsManyMembersAsItHolds`); the same inputs are not merged again, a changed one and a full build are
  (`TestR_RPM_021_ARefusedMergeIsMadeAgainWhenAnInputChanges`).
- Integration `postgres` (`TestR_RPM_021_ARefusedFolderIsCheckedUntilAMemberChanges`): the root reads `failed` with the reason, the next build
  opens no list and records the check, and a member's smaller generation publishes the root and ends the refusal.

### R-RPM-022 · Virtual: uploads go to the deploy target
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-8): the write routes serve the class local alone, and the dispatcher redirects a write to a virtual
(Q-RPM-69, [routes.go](../../../internal/formats/rpm/routes.go)); integration `rpmvirtual`.

- A `PUT` of a package or an attached document to a virtual repository publishes it to the virtual's deploy target (a local member) at
  the same path, under R-RPM-009 and R-RPM-010; without a deploy target it answers `405` (R-REPO-021).

Acceptance criteria:

- Integration `rpmvirtual`: a `PUT` through the virtual is stored in the deploy target and listed by both.

## Clients and screens

### R-RPM-023 · The clients
Priority: **P2** · Covers: PKG-RPM-001

Built (2026-12-18, package RPM-12): the three clients of Q-RPM-28 install through Quader in the e2e set `rpm`
([rpm_test.go](../../../test/e2e/rpm_test.go)); `TestR_RPM_032_RPMClients` holds each image to its pinned release and client series.

| Client | Where | What Quader relies on |
|---|---|---|
| dnf 4 (4.7 to 4.20) | RHEL 8, 9 and 10 and their rebuilds, CentOS Stream | Basic credentials from the `.repo` file, preemptive; one signature in `.asc` with rpm-sequoia (EL10) |
| dnf5 (5.4) | Fedora 41 and later | credentials not sent to a `gpgkey` URL; `skip_if_unavailable=1` by default |
| `yum` | every one of them | a link to the system's dnf [V-run] |
| zypper (1.14) | openSUSE Leap 16, Tumbleweed, SLES | credentials after a challenge, from `credentials.d`; the key from `repodata/repomd.xml.key` |

- The yum of Enterprise Linux 7 and older is not served (Q-RPM-5). It can still read a remote, which passes the upstream's bytes; what it
  reads there Quader may not have examined (H-5022).
- The e2e set pins AlmaLinux 10 (dnf 4.20, the RHEL family's client with rpm-sequoia), Fedora (dnf5) and openSUSE Leap 16 (zypper)
  (Q-RPM-28); dnf 4.7 and 4.14 were run once [V-run] and differ from dnf 4.20 only in reading a co-signed `.asc`, which Quader never
  writes.

### R-RPM-024 · Client authentication and the `401`
Priority: **P2** · Covers: PKG-RPM-018

Built (2026-12-17, package RPM-4) on the server's side: `WriteError` of [errors.go](../../../internal/formats/rpm/errors.go) answers a
`401` with `WWW-Authenticate: Basic realm="quader"`; unit `TestR_RPM_014_ErrorsAreOneLineAndA401OffersBasic`, integration
`TestR_RPM_009_R_RPM_013_AnUploadDeleteAndRestore`; on the client's side (2026-12-18, package RPM-12) by e2e
`TestR_RPM_032_R_RPM_023_R_RPM_024_TheClients`: dnf 4.20 without the credential prints "Status code: 401 for <URL of repomd.xml>", dnf
4.20, dnf5 and zypper with it install.

- A client authenticates with Basic credentials, any user name and a token as the password (R-AUTH-001); dnf takes them from
  `username=` and `password=` of the repository's section, zypper from a file of `/etc/zypp/credentials.d/`. Neither puts them in a URL
  (Q-RPM-29): a URL with credentials ends up in logs and in `dnf repolist -v`.
- Anonymous read works where the repository allows it.
- A client certificate (`sslclientcert`, `sslclientkey`) and a client proxy are the client's settings; Quader needs nothing for them.

Acceptance criteria:

- e2e `rpm`: dnf without credentials fails and prints "Status code: 401" with the URL (R-RPM-032).

### R-RPM-025 · Setup snippets and the guide
Priority: **P2** · Covers: PKG-RPM-017

Built (2026-12-17, package RPM-11): `SetupTemplates`, `SetupRoot` and `SetupFacts` of
[setup.go](../../../internal/formats/rpm/setup.go), the guide's ten sections of [guide/](../../../internal/formats/rpm/guide/), the
folder of the API's `root` ([architecture.md](../architecture.md) Q-ARCH-1346, Q-RPM-72); unit `TestR_RPM_025_*` with the 13 goldens
of [testdata/setup](../../../internal/formats/rpm/testdata/setup/), `TestR_RPM_025_TheClientSetupNamesTheFolderAskedFor`, the kit's
setup check; the publish example named for its folder (Q-RPM-80, package FIX-4), `TestR_RPM_025_ThePublishExampleIsNamedForItsFolder`. The snippets of a virtual repository are run as they are by dnf 4.20, dnf5 and zypper in the e2e set `rpm` (RPM-12),
each line of them under `set -e`; the remote's without keys were run once by the three clients [V-run] (Q-RPM-79).

The setup of a repository shows, for dnf and for zypper, three steps a user copies (Q-RPM-29, Q-RPM-30):

```sh
# 1. the key, once; the token goes to curl on its input, never as an argument     # example: local repository of depth 2
printf 'user = "%s:%s"\n' quader "${QUADER_TOKEN}" | sudo curl -fsS --config - \
  -o /etc/pki/rpm-gpg/RPM-GPG-KEY-quader-web-rpm-local https://quader.example.com/api/rpm/web/rpm-local/signing-key.asc
# 2. the repository, readable by root alone (it holds the token); the quoted here-document keeps $releasever and $basearch
sudo install -m 0600 /dev/null /etc/yum.repos.d/quader-web-rpm-local.repo
sudo tee /etc/yum.repos.d/quader-web-rpm-local.repo >/dev/null <<'REPO'
[quader-web-rpm-local]
name=quader web/rpm-local
baseurl=https://quader.example.com/api/rpm/web/rpm-local/el10/x86_64/
repo_gpgcheck=1
gpgcheck=0
gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-quader-web-rpm-local
skip_if_unavailable=0
metadata_expire=300
REPO
printf 'username=%s\npassword=%s\n' quader "${QUADER_TOKEN}" | sudo tee -a /etc/yum.repos.d/quader-web-rpm-local.repo >/dev/null
# 3. use it
sudo dnf install <package>
```

- **`baseurl`** names the root: the repository for depth 0, else `<repo>/<root>/` with a field for the root and the variables of
  R-RPM-002 (Q-RPM-72): the field offers the repository's folders, the one published last in it; a repository of a depth with no
  package yet writes `<folder>/`. A remote of a preset offers the preset's repositories as choices (`BaseOS`, `AppStream`, `CRB` for Rocky Linux and AlmaLinux
  with `$releasever/<repo>/$basearch/os/`; `$stream` for CentOS Stream; `releases/$releasever/Everything/$basearch/os/` and
  `updates/$releasever/Everything/$basearch/` for Fedora; `$releasever/Everything/$basearch/` for EPEL; `tumbleweed/repo/oss/` and
  `distribution/leap/$releasever/repo/oss/` for openSUSE) [I for the variables' values on each distribution].
- **Signatures.** A local or virtual repository: `repo_gpgcheck=1` with its key; `gpgcheck=0`, because Quader signs the metadata, which
  name each package's SHA-256, and an organisation's own packages are often unsigned (Q-RPM-29; how to turn `gpgcheck` on for signed
  packages is in the guide, details on demand). A remote with keys: `repo_gpgcheck=1` and `gpgcheck=1` with its `signing-key.asc`. A
  remote without keys: `repo_gpgcheck=0` and `gpgcheck=1` with the keys each machine trusts, for Fedora and EPEL the key file the
  distribution's release package installs (`RPM-GPG-KEY-fedora-$releasever-$basearch`, `RPM-GPG-KEY-EPEL-$releasever`); zypper's
  `pkg_gpgcheck=1` with no `gpgkey`, and `repo_gpgcheck=1` for a remote of the preset `opensuse` whose keys were removed, whose metadata
  are signed by the key its machines trust, `repo_gpgcheck=0` for every other upstream (Q-RPM-79). The connection test names an upstream
  that signs while the form holds no keys and offers its key (R-RPM-018, Q-RPM-95), and the settings page of a saved one names it once a
  fill stored the signature (Q-UI-2379), so such a remote gets `repo_gpgcheck=1` once the administrator takes a key. Until then the
  snippets of dnf and zypper begin with a comment that the metadata rests on TLS alone
  ([Q-RPM-27620](#q-rpm-27620--the-setup-of-a-remote-without-keys-says-what-its-metadata-rests-on)).
- **`skip_if_unavailable=0`** makes a failure loud on dnf5, whose default skips the repository and then reports "No match for argument"
  [V-run]; **`metadata_expire=300`** lets a client see a new package within five minutes instead of dnf's two days (a value in the
  snippet, editable).
- **zypper**: the key as above into `/etc/pki/rpm-gpg/`, which the snippet makes first (openSUSE has none, Q-RPM-78), imported with
  `rpm --import` (zypper trusts the keys of rpm's database [V-run]), a file `/etc/zypp/credentials.d/quader-web-rpm-local` (mode 600)
  with `username=` and `password=`, and a `.repo` file in `/etc/zypp/repos.d/` with `type=rpm-md`, a `baseurl` that ends in
  `?credentials=quader-web-rpm-local`, `repo_gpgcheck=1` and `pkg_gpgcheck=0` [V-run, e2e `rpm`]. `--gpg-auto-import-keys` is not used:
  it trusts any key served at `repodata/repomd.xml.key`.
- **Publish**: `curl --upload-file <file>.rpm <repo>/<root>/` with the credential on curl's input as above (R-RPM-009). The example file
  is named for the root: `hello-1.0-1.el10.aarch64.rpm` for `el10/aarch64/`, `hello-1.0-1.noarch.rpm` for a root that names no dist tag
  and no architecture (Q-RPM-80).
- The guide explains the roots and the depth, the key's rotation (R-RPM-008) and what a client prints when its key file is old,
  `$releasever`, the groups, modules and advisories (R-RPM-011), and the clock: a client whose clock trails the database's by more
  than a minute may refuse a fresh signature [I].

Acceptance criteria:

- Unit (`formats/rpm`): the snippets of a local, a virtual, a remote of each preset and zypper's, golden; no snippet puts a token in a
  URL.
- e2e `rpm`: the cases configure their clients as the snippets do.

### R-RPM-026 · The screens of an RPM repository
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-11): the format's lists of the web UI (its clients, guide titles, index words and reasons, the search
hint `rpmIndex` of Q-RPM-60), the paths under Members ([api-and-ui.md](../api-and-ui.md) Q-UI-2360), the setup page's folder
(Q-UI-2359), the upload dialog [rpm-upload-dialog.ts](../../../web/src/app/features/repositories/content/rpm-upload-dialog.ts)
(Q-RPM-73), the version's facts and changelog of `Describe` in [view.go](../../../internal/formats/rpm/view.go) and
[repodata/describe.go](../../../internal/formats/rpm/repodata/describe.go) (Q-RPM-74), the key panel's command (Q-RPM-75), the roots in the
index panel (Q-RPM-76), a remote's folders in it (Q-RPM-27610); unit `TestR_RPM_026_*`, integration `TestR_RPM_025_R_RPM_026_TheSetupsFoldersAndAVersionsFacts`, the web's unit
tests named R-RPM-026, the renders of [rpm.ts](../../../web/e2e/renders/rpm.ts). Built (2026-12-28, package GAP-76): the description of a
remote's version (Q-RPM-43190), the job of [describe.go](../../../internal/formatdata/rpm/describe.go) and the table
`rpm_remote_descriptions`; unit `TestR_RPM_026_ACachedVersionIsDescribedAsAnUploadedOne`, `TestR_RPM_026_ACachedFileIsDescribedByItsHeader`,
integration `rpmremote`. Built (2026-12-30, package SRF-RPMDESCRIBE-1): the entry read as a stream and the long list
([repodata/listed.go](../../../internal/formats/rpm/repodata/listed.go), Q-RPM-60600), the query `RpmDescribeFrames`; unit
`TestR_RPM_026_ALongListIsShownByItsKinds` and its neighbours.

By "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New RPM repository** offers local, remote and virtual. A local's plain path is its key; the folder depth stands in the advanced
  settings with `0` in the field. A remote's is its key, **Upstream URL** with the six presets as one-click choices (Rocky Linux in the
  field), **Authentication** at None and **Test connection** (R-RPM-018); the upstream keys come with the preset and stand in the
  details. A virtual's is its key, **Members**, **Deployment target**, and **Paths of remote members** once a remote member is chosen
  (R-RPM-019), filled with the roots the members store; an empty setting is said in the form, the settings and on the repository's page
  ([Q-UI-128540](../api-and-ui.md#q-ui-128540--what-a-virtual-repository-serves-of-its-remote-members-is-filled-from-the-members-and-an-empty-setting-is-said)).
- **The repository** lists its packages by name; its roots stand in **Indexes** (R-UI-291), each with its state, a remote's with their
  revision, last change, a refusal and an upstream that went back (Q-RPM-60590), beside **Signing keys** (R-UI-290) in its settings, and a version's files name their roots (Q-RPM-76).
- **A package** is named by its name; **a version** by its `<EVR>`, described by its first binary package (Q-RPM-74): the summary,
  the license, size, build time, the source RPM, the architectures, that package's requirements and provides named with its architecture, the five
  newest changelog entries and the signature (R-RPM-030); its files with their paths in the tab Files. The SHA-256 and a key's
  fingerprint stand in the details with a copy action ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail)).
- **A list of requirements or provides** of up to 200 entries is shown whole. A longer one shows the package's own names, ten entries of
  each kind (`kernel(…)`) and 200 in all, then how many more each kind has, how long the list is, and that the repository's index lists
  every one (Q-RPM-60600).
- **A list of versions** decodes the stored entry of one package a version up to its summary.
- **A remote's version** shows the same from the packages it fetched, seconds after the first fetch (Q-RPM-43190). A package whose
  header Quader does not read adds nothing.
- The scripts a version runs as root are named under its links and shown in Details (R-RPM-8530).
- The upload asks for the directory and shows the depth and the roots that exist; a file above the depth is refused before it is sent.
- Every screen is rendered before it lands, in both schemes, wide and narrow, with a repository of two roots, a package of three
  architectures and a source package, a virtual over a local and a remote, and a key announced for rotation (hard rule 11).

### R-RPM-8530 · The scripts a package runs as root are named on its version's page and shown as text
Priority: **P1** · Covers: quader-only

Built (2026-12-29, package SRF-INSTALLSCRIPTS-3): [rpmfile/scripts.go](../../../internal/formats/rpm/rpmfile/scripts.go) (the reader),
[scripts.go](../../../internal/formats/rpm/scripts.go) (the files and the names), `commitPackage` of
[hooks.go](../../../internal/formats/rpm/hooks.go) (an upload), [describe.go](../../../internal/formatdata/rpm/describe.go) (a cached
package), RPM's words in [script-words.ts](../../../web/src/app/views/packages/script-words.ts). The text's rules, the rows, the operation
and the page's rows are the host's ([api-and-ui.md](../api-and-ui.md) R-UI-221).

The header of an RPM package holds the scripts rpm runs as root on the machine that installs it. A version's page names them where a person
decides to install and shows their text in Details; the same for a local package, a cached one and what a virtual repository shows of its
members.

| Script | When rpm runs it |
|---|---|
| `%pretrans`, `%posttrans` | before and after the transaction that installs the package |
| `%pre`, `%post` | before and after the package's files are installed |
| `%preun`, `%postun` | before and after the package is removed |
| `%preuntrans`, `%postuntrans` | before and after the transaction that removes the package |
| `%verifyscript` | when rpm verifies the package |
| `%triggerprein`, `%triggerin`, `%triggerun`, `%triggerpostun` | before and after a named package is installed, before and after it is removed |
| `%filetriggerin`, `%filetriggerun`, `%filetriggerpostun` | after a package installs files below a named folder, before and after they are removed |
| `%transfiletriggerin`, `%transfiletriggerun`, `%transfiletriggerpostun` | the same, once for the whole transaction |

- **What is read**: each script's text and the program that runs it (`/bin/sh`, `<lua>`, any other with its arguments). A script that is a
  program alone, as `%post -p /sbin/ldconfig` writes it, has no text. A trigger is named with what it watches, `%triggerin -- systemd >= 250`
  (Q-RPM-51710). A trigger's entry names one moment of its kind; an entry with none, with several or with another does not fit together. Of
  the host's kinds an RPM script has `text`, or `too_large` for a text above 128 KiB. A script whose flags ask
  rpm to expand macros or header fields has `rewritten`; the page says that the text shown is not yet the text that runs
  ([Q-RPM-114560](#q-rpm-114560--a-script-rpm-changes-before-it-runs-it-says-so-as-one-fact)).
- **The state** of a file's scripts is `read`, `unread` (the header could not be read, its script entries do not fit together, or they
  pass the host's bounds, Q-RPM-51700) or `pending` (not read yet). A header whose scripts are unread is no reason to refuse the package.
  What is said of a file's scripts comes from the script entries of its header alone, whatever kind of package the header says it is: "none"
  is said only of a header that holds none. A source package as `rpmbuild` writes it holds none, so it is read with none and keeps no
  version waiting.
- **Where**: an upload's scripts are stored in its commit, a cached package's by the job that describes it (Q-RPM-51690, Q-RPM-51720).
- **The API** ([api-and-ui.md](../api-and-ui.md) R-API-029). `runs` has the kind `scriptlets` with the names over the version's files in the
  table's order, without the versions a trigger asks for; more than 32 such names are answered as their kinds, each once and without what it
  watches (`%triggerin`), so the list is whole for any number of files and triggers; `[]` when there is none, absent until every file is
  read. `…/scripts` answers those of one file; its label is the architecture, with the folder where two files have the same. A source
  package is left out of the files of a version that has a binary package, unless it holds a script or its scripts are not read; it then
  stands after the others, so what a page and a Bastion show first is a package a machine installs. A cached
  file's architecture is its header's where an upload could have it (letters, digits and `_`, at most 64 bytes); a header with another is
  described as one Quader does not read (R-RPM-026), its scripts are read all the same, and the file is labelled by the architecture of its
  file name.
- **The page.** The note under the links reads "Runs scripts of the package as root when it is installed, upgraded or removed:", for a
  package with triggers alone "… when other packages are installed or removed:". Details has a closed row per script with when it runs, the
  program unless it is `/bin/sh`, and the text, above one with `rewritten` the line "rpm replaces macros or fields in this text before it runs
  it."; a version without one has the fact "Scriptlets: none".

Acceptance criteria (unit unless another tier is named):

- Every script of a package rpmbuild made, and each kind with its program and text (`TestR_RPM_8530_TheScriptsOfAPackageRpmbuildMade`,
  `TestR_RPM_8530_TheScriptsOfAPackage`, which also reads a header marked as a source package); entries that do not fit together, a trigger
  of several moments or of one its kind has not, and texts past the sum as they are kept (`TestR_RPM_8530_ScriptsThatDoNotFitTogether`); a
  long list of watched names (`TestR_RPM_8530_ATriggersNameFitsTheFacility`); a script of any length
  (`TestR_RPM_8530_AScriptOfAnyLengthIsNamed`), one that is not kept not copied (`TestR_RPM_8530_ALongScriptIsNotCopied`); a script rpm
  changes before it runs it, of every kind (`TestR_RPM_8530_AScriptRpmChangesBeforeItRunsSaysSo`).
- "None" is said only of a header without scripts (`TestR_RPM_8530_NoneIsSaidOnlyOfAHeaderWithoutScripts`), the labels and which source
  package is left out (`TestR_RPM_8530_AFilesLabel`), a source package never the first file
  (`TestR_RPM_8530_ASourcePackageIsNeverTheFirstFile`), `runs` with up to 32 names and with more
  (`TestR_RPM_8530_TheDetailsSayWhatAVersionRuns`), kit checks 11 and 40.
- A cached header whose architecture no upload could have is described without entries, with its scripts
  (`TestR_RPM_026_ACachedFileIsDescribedByItsHeader`); the job holds the file's item before it writes a row of it
  (`TestR_UI_221_AJobHoldsTheItemBeforeItsRows`, integration, area `postgres`), and no job writes scripts another way
  (`TestR_UI_221_OnlyTheFacilityWritesAFilesScripts`).
- An uploaded version of two architectures and a source package answers its scripts
  (`TestR_RPM_025_R_RPM_026_TheSetupsFoldersAndAVersionsFacts`, integration, area `rpmlocal`); a cached one the same after its job, and a
  file whose header does not read answers `unread` (area `rpmremote`).
- The page: `package-scripts.spec.ts`, `version-metadata.spec.ts` and `package-version.spec.ts` (web unit), the renders
  `package-version-rpm-details`, `-scripts` and `-no-scripts`.

## Scanning, exposure, signatures and the Bastion

### R-RPM-027 · Advisories
Priority: **P2** · Covers: quader-only

Built (2026-12-18, package RPM-9; openSUSE 2026-12-26, package GAP-21b; the setting 2027-01-01, package SRF-RPMDISTRONAME-1; Rocky Linux's
epochs 2027-01-01, package SRF-ROCKYEPOCH-1; the module builds 2027-01-01, package SRF-ALMAMODULES-1; AlmaLinux's
bug-fix records 2027-01-01, package SRF-BUGFIXRECORDS-1): the format names its three ecosystems and a repository's by its setting or its
upstream through the contract's `RepositoryEcosystems`
([ADR-714](../../decisions.md#adr-714--the-format-contract-gains-several-osv-ecosystems-of-a-format-one-per-repository),
[vulnerability-scanning.md](../vulnerability-scanning.md) Q-VULN-386). The adapter is [vuln.go](../../../internal/formats/rpm/vuln.go), the
keys are [advisorykey](../../../internal/formats/rpm/advisorykey/advisorykey.go), the stored side is `RPMKeys` and `OpenSUSEKeys` of
[keys_rpm.go](../../../internal/vuln/evaluate/keys_rpm.go). Tests: unit `TestR_RPM_027_*` against real records, cut to what they show,
`TestR_VULN_009_ARockyPackageIsMatchedByBothStoredPaths`, `TestR_VULN_009_ABuildARecordNamesAsFixedIsNotAffectedByIt`, `TestR_VULN_015_AnRPMMissIsMatchedAsItsFillStoresIt` and `TestR_VULN_039_AnRPMVersionWaitsForDataThatIsNotComplete`; integration
`TestR_VULN_009_AnRPMRemoteOfRockyLinuxIsMatchedAgainstItsMajorRelease` with the setting's subtest, `TestR_VULN_009_AnRPMRemoteOfOpenSUSEIsMatchedInTheReleaseOfItsPaths`
and the archives of `TestR_VULN_003_RequestsOnlyTheArchivesOfTheEcosystemsItServes`.

`rpm.distribution` names the distribution whose advisories a local or a remote repository is matched against: `rocky`, `alma` or
`opensuse`. Without it the upstream's host decides, and a local repository is not matched
([Q-RPM-85340](#q-rpm-85340--a-setting-names-the-distribution-of-an-rpm-repository)). Each package is matched in one release:

| | Rocky Linux | AlmaLinux | openSUSE |
|---|---|---|---|
| `rpm.distribution` | `rocky` | `alma` | `opensuse` |
| Upstream host, also in `public_upstreams` | `dl.rockylinux.org` | `repo.almalinux.org` | `downloadcontentcdn.opensuse.org`, `download.opensuse.org` |
| OSV's ecosystem of an entry [V-live] | `Rocky Linux:9` | `AlmaLinux:10` | `openSUSE:Leap 15.6`, `openSUSE:Tumbleweed` |
| An entry names | a binary package | a binary package | a source package, with the binaries of the update (Q-RPM-13830) |
| A stored package's release | the major release in its own release: `.el9`, `.el10_1`, a module build's `.module+el8…` | the same, a module build's `.module_el8…` | the one its path names: `leap/15.6`, `tumbleweed` (Q-RPM-13840) |
| Key | `9/kernel-core` | `10/kernel-core` | `Leap 15.6/netty` |
| Versions compared | `<EVR>`, a record's one-digit epoch read as the stored package's where that has two digits and ends in it (Q-RPM-100050) | `<EVR>` | without the epoch (Q-RPM-13850) |
| Severity in the records | yes | none | none |
| Licence | CC-BY 4.0 (Q-RPM-84) | MIT | CC-BY 4.0 (Q-RPM-13820) |

- **Not matched.** A repository that neither the setting nor its host names has no ecosystem (H-4003). OSV has none of Fedora, EPEL or
  CentOS Stream [V-live].
- **The setting** is a detail in the advanced settings of the repository; where the host names the distribution, the field shows it. A
  virtual repository has none: each package is judged as in its member. A change evaluates the repository again, and the findings of the
  distribution it leaves resolve.
- **No release.** A package of a matched repository that names no release, or one the complete data has no entry of, says `no_release`, and
  so does a repository that holds only such packages (Q-RPM-13860). openSUSE's packages name theirs by their path alone, also in a local
  repository: `leap/15.6/x86_64/…`.
- **Modules.** A package of a module is compared with every record of its name in its release, whatever the stream
  ([H-5284](#h-5284--a-module-build-can-carry-a-finding-of-another-streams-fix)). In Rocky Linux and AlmaLinux a build that a record names as
  fixed is not affected by that record (Q-RPM-100060).
- **Before a fetch** the `<EVR>` is read from the remote's row of the path, else from the file name (Q-RPM-83, Q-RPM-9830), and openSUSE's
  release from the path. A file with neither is checked as it is stored, before its first byte is sent
  ([Q-RPM-85330](#q-rpm-85330--the-rules-and-the-check-of-a-remotes-package-go-by-its-row-else-by-its-header)). A block on the file name's version refuses nothing yet: the
  package is fetched and stored under its true version, and that one is served or refused ([Q-RPM-20100](#q-rpm-20100--before-a-fetch-a-block-on-the-file-names-version-waits-for-the-stored-file)).
- **Bug-fix records.** AlmaLinux's records of the classes `ALBA` and `ALEA` are stored; one that names no CVE affects nothing
  (Q-RPM-100120).
- **Severity.** The records of AlmaLinux and openSUSE state none, so their findings have the severity `unknown` (R-VULN-007).
- **CVEs.** The three name a record's CVEs in `upstream`, which the known-exploited flag and the EPSS score read
  ([vulnerability-scanning.md](../vulnerability-scanning.md) Q-VULN-391); a record of Rocky Linux that names them in `related` only carries
  neither (H-4177).

Acceptance criteria:

- Unit (`formats/rpm`): an advisory of `Rocky Linux:9` for `kernel-core` matches the stored `kernel-core-0:5.14.0-503.el9` below its
  fixed version and not `kernel-core-0:6.12.0-55.el10`.
- Unit: a stored `bind 32:9.11.36-16.el8_10.16` is affected by a record of `Rocky Linux:8` that says fixed `2:9.11.36-18.el8_10` and by one
  that says `32:9.11.36-18.el8_10`, as a stored version and before its fetch; the finding shows `32:9.11.36-18.el8_10`. In AlmaLinux's order
  `32:` stays above `2:`.
- Unit: a stored `nginx 1:1.24.0-3.module_el8.10.0+4182+…` is affected by a record of `AlmaLinux:8` that says fixed
  `1:1.24.0-3.module_el8.10.0+4384+…`, and the fixed build is not.
- Unit: of two builds of one package that one record of Rocky Linux names as fixed, neither is affected by it; an older build is, and another
  record with a later fix affects both.
- Unit: a record `ALBA-…` or `ALEA-…` of `AlmaLinux:8` without a CVE is kept with no affected entry; one with a CVE in `upstream`,
  `aliases` or `related`, and an `ALSA-…` without one, keep theirs.
- Integration (the `vuln` area): the finding of a record written again with no entry left resolves as `no_longer_affected`.
- Unit: an entry of openSUSE is kept as one entry per listed binary in its release; a path below `repositories/` or `non-oss/` names no
  release.
- Integration (the `vuln` area): a remote of the stub declared as `dl.rockylinux.org` reports the finding of a test advisory.
- Integration (the `vuln` area): a local repository and a remote of a mirror have the finding while `rpm.distribution` is `rocky`, and none
  without it; the write that takes it away is recorded with `block: lifted`.
- Integration (the `vuln` area): in a remote of openSUSE's downloads a binary below the fixed version has a finding, the one at the fixed
  version and the same package in another release have none, and a package below `repositories/` says `no_release`. A remote of AlmaLinux
  that holds a module build alone counts as checked.

### R-RPM-028 · Malware, quotas, cleanup and dependencies
Priority: **P2** · Covers: quader-only

Built in part (2026-12-17, package RPM-4): a package is an item of the ingestion, scanned and counted as every format's; a quota's
refusal is the format's one line of text (`TestR_STOR_029_EveryFormatAnswersAQuotaRefusalInItsOwnShape`); the format declares no
runtime (`TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`). Built (2026-12-17, package RPM-5): a cleanup that removes a
package marks its root for the next build (`OnItemsRemoved` of [hooks.go](../../../internal/formats/rpm/hooks.go)). A version's `requires`
and `provides` are shown as its facts (R-RPM-026, Q-RPM-74). Built (2026-12-18, package RPM-9):
the format's `VersionLiner`, a version's line its epoch and its numbers those of its version (Q-RPM-82), in
[cleanup.go](../../../internal/formats/rpm/cleanup.go); unit `TestR_STOR_038_AnRPMVersionLineIsTheNumbersOfItsVersionInItsEpoch` and
the kit's lines of the conformance fixture; the cleanup form offers the lines (`cleanup-model.ts`). Not built: the list of the packages
that depend on a package (Deferred); and the integration cases of the acceptance criteria below are not written.

- **Malware.** Every package is scanned as an artifact (R-MAL-013); generated metadata and the attached files of R-RPM-011 are not.
- **Quotas, cleanup** count and remove packages; a cleanup that removes a package rebuilds its root. Metadata count toward no quota.
- **Cleanup by line**: a version's line is its epoch and its numbers the first three numbers of its version (`1:2.4.1-3.el9` is
  line `1`, 2.4.1); its release does not count (Q-RPM-82).
- **Dependencies** of a version are its `requires`, shown as its facts (Q-RPM-74). The format declares none to the platform (R-API-086),
  whose dependency names a package, while a requirement names a capability: a library, a file, a provide.
- **No runtime**: an RPM declares no runtime whose end of life Quader tracks.

Acceptance criteria:

- Integration `rpmlocal`: a package the malware stub flags is refused at download; a cleanup of the oldest versions rebuilds the root.

### R-RPM-029 · Endpoint exposure
Priority: **P2** · Covers: quader-only

Built (2026-12-18, package RPM-EP): the adapter of [exposure.go](../../../internal/formats/rpm/exposure.go), the cut of
[build/expose.go](../../../internal/formats/rpm/build/expose.go), its serving in [exposed.go](../../../internal/formats/rpm/exposed.go), the
signing through the data port's `ExposedStore` ([formatdata/rpm/exposed.go](../../../internal/formatdata/rpm/exposed.go)), and the
contract's `ExposureDimensions.Whole` and `Documents`
([ADR-722](../../decisions.md#adr-722--the-format-contract-gains-the-classes-an-endpoint-exposes-whole-and-the-documents-a-format-cuts),
[endpoints.md](../endpoints.md) Q-EP-115). Unit `TestR_RPM_029_*`, the kit's checks 29 and 35 for a local and a virtual repository, the
subtest `R-RPM-029 an endpoint with rules lists and serves what it exposes …` of the integration area `rpmlocal` and `R-EP-012 R-RPM-029 an
RPM remote is exposed whole …` of `endpoints`. Built (2026-12-18, RPM-EP's rework): on an endpoint that does not fill, a virtual's cut
lists a remote member's package only where the member caches it (Q-RPM-96), `CacheState` and `CachedPackages` of the data port; unit
`TestR_RPM_029_AnEndpointThatDoesNotFillListsARemoteMembersPackageOnlyWhenItsCacheHoldsIt`, the subtest `R-RPM-029 an endpoint that does
not fill lists a remote member's package once its cache holds it` of `rpmvirtual`. Built (2026-12-18, package RPM-CUT): the cut follows
the members' caches once per period (Q-RPM-99), and each entry is rendered once while in flight on a replica (`RenditionCache.Load`,
[architecture.md](../architecture.md) Q-ARCH-1360); unit `TestR_RPM_029_AnEndpointThatDoesNotFillListsARemoteMembersPackageOnlyWhenItsCacheHoldsIt`,
`TestR_ARCH_012_ARenditionInFlightIsRenderedOnce`. Built (2026-12-28, package GAP-56): a replica runs at most three cuts at a time, and a
further one waits ([Q-RPM-35381](#q-rpm-35381--a-replica-runs-at-most-three-cuts-at-a-time)); unit
`TestR_RPM_029_AReplicaRunsABoundedNumberOfCutsAtOnce`. Built (2026-12-29, package SRF-READINGWAITER-1): a cut file is kept under
its name and the remote members its caller may not fill (Q-RPM-98, Q-RPM-99); unit
`TestR_RPM_029_ACutFileIsKeptForCallersOfOneFillRight`, `TestR_RPM_019_TheFillRightOfARootIsDecidedOnItsRepomd`. Built (2027-01-01): `Unexposed` of
[exposed_files.go](../../../internal/formats/rpm/exposed_files.go), the stored package files by their rows' `<EVR>`; unit
`TestR_RPM_029_AStoredPackageFileIsExposedByTheVersionOfItsRow`. A client cannot tell an endpoint's cut from the whole tree by its signature
(H-4178); a cut file above the cache's bound is cut again (Q-RPM-35381).

```mermaid
flowchart LR
  C[dnf on an endpoint with rules,<br/>or a caller who may not fill] -->|repomd.xml, .asc| X[serveCut]
  X --> P[published generation of the root]
  P -->|primary, filelists, other| K[cut to the endpoint's view]
  H[a remote member's cached files,<br/>their state once per period] -.->|member the caller may not fill| K
  K --> M[repomd.xml of the cut]
  M -->|ExposedStore.SignRepoMD| S[signed with the repository's key]
  K -.->|per replica, once in flight| R[(rendition cache)]
  S -.-> R
```

- **Rules** (R-EP-012) select packages by name and versions by globs over the canonical `<EVR>` (`1:2.4.1-3.el9`, the epoch only
  when it is not 0) and by a range of rpm's comparisons `>=`, `>`, `<=`, `<` and `=`, each glued to an `<EVR>` and joined by single spaces
  (`>=1:1.2 <2.0-3`); a term without a release compares the version alone, as rpm compares a dependency. No version is a pre-release
  (Q-RPM-91). An architecture is no dimension: R-EP-012 has none, and a path pattern cannot narrow RPM's packages (Q-AUTHZ-343).
- **Local and virtual.** The metadata an endpoint with rules serves of a root list only what it exposes: `primary`, `filelists` and
  `other` are cut from the root's published generation at the request, and a `repomd.xml` naming them is signed with the repository's key
  (Q-RPM-93). Each generation the retention keeps (R-RPM-012) is cut the same way, so a client in the middle of an update finds its files.
  The attached documents (`comps`, `updateinfo`, `modules`) and any other file of a tree answer `404` there. A virtual's member path is
  decided on the member row's `<EVR>`, its epoch included, and where several roots name the path, on each row's.
  So is a package file under `/files/`, in a listing, a search and the items
  operations: its file name carries no epoch, so the format answers for its stored paths by the row's `<EVR>`. The platform has decided
  the path by the version its name gives before that, so the file is there only where the rules expose both: a rule of `>=1:0` alone
  exposes `1:1.5-1` to the package manager and not under `/files/`. A package a remote member stores and its lists name no longer
  is decided on every route by the version it was stored with
  ([Q-RPM-114800](#q-rpm-114800--a-package-a-remote-stores-and-its-lists-name-no-longer-is-decided-by-the-version-it-was-stored-with)); a
  package file with neither is not under `/files/`. A package file whose row or stored package has another name than its file name is
  served by an endpoint that exposes both. The cut reads what Quader published: an element larger than a member's by its location written anew (Q-RPM-2900), and up to 2,000,000 packages, of which it keeps the checksums alone (Q-RPM-209).
- **A member the caller may not fill**, every remote member on an endpoint that does not fill (`cache_fill: false`, the default of a
  further endpoint, R-EP-019). A virtual's cut lists such a member's package only where the member caches the file at its member path,
  with the SHA-256 the package element names, so every package it lists can be downloaded there (R-EP-018, Q-RPM-96, Q-RPM-98); a local
  member's packages are listed as on any endpoint. A package that enters the member's cache through another endpoint is listed, one that a
  cleanup takes out leaves it, once the virtual's `virtual.mergedMetadataTtlSeconds` passed (Q-RPM-99). A replica keeps each file of such a
  cut for at most an hour, under the file's name and the set of members its caller may not fill. A request for a cut file is answered from
  there for a caller of the same endpoint and the same set; any other is answered from its own cut of a generation the retention keeps, or
  `404`.
- **Remote.** A remote is exposed whole or not at all: its metadata are its upstream's, signed by the upstream's key, so a rule on it
  narrows nothing (Q-RPM-92); a subset of a remote is exposed through a virtual over it.
- **Keys.** `signing-key.asc` and `repomd.xml.key` serve the same repository key on the endpoint, so the setup's `gpgkey` (R-RPM-025)
  verifies the cut.

Acceptance criteria:

- Integration `rpmlocal`: an endpoint that exposes `quader-hello < 2.0` serves metadata with `1.0` and without `2.0`, whose `repomd.xml`
  verifies with the repository's key; the `2.0` package, `1:1.5-1` and the root's `comps.xml` answer `404` there, and `1:1.5-1` is neither
  under `/files/` nor in a listing.
- Integration `endpoints`: a rule that narrows an RPM remote answers `422` with the reason `not_for_kind` at `/packages` and `/versions`; a
  rule that exposes it whole is taken.
- Integration `rpmvirtual`: on an endpoint that does not fill, a virtual's metadata list the local member's package and the remote
  member's cached one, not its uncached one, whose member path answers `404`, and verify with the virtual's key; after a fill through the
  default endpoint the next metadata list it and its member path serves it.

### R-RPM-030 · Signatures of packages and the gate
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-10): the detector, `Gate` and `AttestationSubjects` of
[signatures.go](../../../internal/formats/rpm/signatures.go), `ReadSignatures`, `HeaderSignatures` and the payload digests of
[rpmfile](../../../internal/formats/rpm/rpmfile/rpmfile.go), the OpenPGP check's content `rpm-header`
([rpm.go](../../../internal/signatures/scheme/openpgp/rpm.go), signatures.md Q-SIG-510), the property `rpm.signatureKey`; the fixtures of
[make-signed-fixture.sh](../../../internal/formats/rpm/testdata/make-signed-fixture.sh). The version page's signature block is the
platform's (R-SIG-009). Built (2026-12-18, package SIG-UK): a remote's `rpm.upstreamKeys` among the keys of the check
(`SignatureUpstreamKeys` of [signature_trust.sql](../../../internal/meta/postgres/queries/signature_trust.sql)) and the presets' keys as
shipped anchors ([release.go](../../../internal/signatures/shipped/release.go)); integration
`TestR_SIG_006_ARemotesUpstreamKeysCheckOnlyItsOwnPackagesSignatures`. Built (2026-12-18, package PGP-V3): header signatures in version 3
packets, as CentOS Stream 9 and openSUSE sign (Q-RPM-89, Q-RPM-90); unit `TestR_RPM_030_AHeaderSignatureWithoutAFingerprintIsNamedByItsKeyID`.

- **What a package carries.** `rpmsign --addsign` signs the package's header and writes the signature into its signature header: rpm 6.1
  into `RSAHEADER` (or `DSAHEADER`) for a package of format 4, one signature, and into `OPENPGP` for a package of format 6, one per
  signer [V-run] (Q-RPM-51). Quader names each distinct packet once as a signature of the role `publisher`, the package its subject and its
  header its signed content, and verifies it against the keys of the anchors and, in a remote, of its own `rpm.upstreamKeys`, which make
  the signature `valid` and leave its signer untrusted (signatures.md R-SIG-006, Q-SIG-515). The check holds the rest of the file to
  the payload digests the header names (`PAYLOADSHA256`, `PAYLOADSHA512`, `PAYLOADSHA3_256`), so a valid signature covers the file a
  client downloads (signatures.md Q-SIG-510). The signatures of the header and the payload of rpm before 4.14 (`PGP`, `GPG`) are not read
  (Q-RPM-52).
- **The gate** (R-SIG-063): a package is a `GateArtifact`, passed by a verified signature of its own (a package of a preset by the shipped
  anchor of its distribution's keys); generated metadata and the attached files are `GateNone`. A remote's upstream `repomd.xml.asc` is the registry's signature of the metadata, checked by R-RPM-017, not by
  the gate. Quader's receipt attestation names a package by its name and `<EVR>` (R-SIG-044).
- **`rpm.signatureKey`**: the issuer fingerprints a package's header signatures name, or the key ID of a packet that names no
  fingerprint (Q-RPM-90), read at the upload without a key, joined by commas (Q-RPM-53). It is a claim; the signature's verdict says which key verified it.
- The version's page shows the signature's key and verdict; the key's fingerprint is a detail (R-UI-283).

```mermaid
flowchart LR
  P[".rpm stored"] --> D["Detect: lead and signature header,<br/>RSAHEADER, DSAHEADER, OPENPGP"]
  D --> C["one candidate per packet:<br/>subject the package, content rpm-header"]
  C --> K["OpenPGP check: payload against the<br/>header's digests, then the header's digest"]
  A["the anchors' keys"] --> K
  U["a remote's own rpm.upstreamKeys"] --> K
  K --> V["valid, invalid, no_key, unsupported"]
  V --> T["trust step: anchors alone"]
  T --> G["gate: GateArtifact passes<br/>with a valid, trusted signature"]
```

Acceptance criteria:

- Unit (`formats/rpm`): the fixture package signed with a test key yields one `publisher` signature that verifies against the key and
  fails against another; an unsigned package yields none.
- Integration `rpmlocal`: under a gate that wants a verified signature, the signed fixture downloads and the unsigned one is refused
  (`403 signature_not_verified`).

### R-RPM-031 · The Bastion
Priority: **P2** · Covers: quader-only

Built (2026-12-17, package RPM-4) as the format's facts: error shape `text`, no route read with a body, the route kinds of R-RPM-014
([format.go](../../../internal/formats/rpm/format.go), the generated row of
[builtin_formats.json](../../../internal/bastion/settings/builtin_formats.json)); kit check 19 holds them. The signed metadata a Bastion
passes are RPM-5's (2026-12-17), stated in [bastion.md](../bastion.md) R-BAS-141.

- A Bastion serves an RPM repository as it serves Debian's (R-BAS-055): the signed `repomd.xml` and its `.asc` pass unchanged, so
  clients verify them with the same key; `repomd.xml`, `.asc` and any file of a remote that is no package are `Metadata`,
  `signing-key.asc` and `repomd.xml.key` `Computed`, packages and content-addressed metadata files `Download`. An index path names no
  package, so only a reader without package patterns is served the metadata
  ([authorization.md](../authorization.md#q-authz-457--a-signed-index-of-a-whole-repository-stays-refused-to-a-caller-whose-read-depends-on-the-package)
  Q-AUTHZ-457). The format declares `repomd.xml` and its
  `.asc` as one pair, so a Bastion serves an index with the signature of its own generation ([bastion.md](../bastion.md) R-BAS-023,
  Q-BAS-45060).

## Tests

### R-RPM-032 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Built (2026-12-18, package RPM-12, the last of RPM-1 to RPM-12, each with its tests): the e2e set `rpm`
([rpm_test.go](../../../test/e2e/rpm_test.go), the stub's [cmd/rpmstub](../../../test/rpmstub/cmd/rpmstub/), the clients of
[test/e2e/rpmclients](../../../test/e2e/rpmclients/)), its leg `e2e (rpm)` and the nightly's `format-rpm`
([test-cost.md](../../developer/test-cost.md#53-what-the-rpm-formats-e2e-leg-adds-rpm-12-2026-12-18)).

By the owner's rule "Tests stay runnable", each behaviour once, at the cheapest tier that shows it [I]:

| Tier | Cases | Data | Seconds |
|---|---|---|---|
| Unit and kit | the reader and its fuzz seeds, `rpmver`, the renderer against `createrepo_c`'s goldens, the frames, the merge of R-RPM-020, the snippets, the presets, the advisory keys, the signature extractor, the exposure's range and cut (R-RPM-029); the kit's checks | two fixture packages of about 7 KB built by `rpmbuild`, goldens of a few KB, packages of a few hundred bytes written by the test writer `rpmtest` | about 8 package seconds |
| Integration `rpmlocal` | R-RPM-002, R-RPM-005 to R-RPM-014, R-RPM-028 to R-RPM-030 | `rpmtest` packages of a few hundred bytes; fifty for the parallel case | about 12 |
| Integration `rpmremote` | R-RPM-015 to R-RPM-017 | the counting stub `test/rpmstub`, a signed tree of three tiny packages (5.8 KB with its metadata) | about 10 (6.7 to 16.2 measured on four local runs, RPM-6) |
| Integration `rpmvirtual` | R-RPM-019 to R-RPM-022, Q-RPM-70; R-RPM-029 on an endpoint that does not fill (Q-RPM-96); a reader who may not fill (Q-RPM-98) | the same stub with an advisory and a module file, packages of a few hundred bytes | 13 to 22 (the package on two local runs, the second beside a lint; the test 12.0 and 20.3, RPM-8); the subtest of R-RPM-029 0.69, waiting out the period of a second, and that of Q-RPM-98 0.15 (one local run, RPM-CUT) |
| Integration `vulnfindings`, `vulnsync` | R-RPM-027: one remote declared as `dl.rockylinux.org` and one of another host; the two archives of the default sync | rows inserted directly, one test record per ecosystem in the OSV stub | about 3 (2.7 on one local run, RPM-9); the sync's test gains two archives of one record |
| e2e `e2e (rpm)` | four cases, one per thing a client does differently | three client images (541 MB), two packages of 6.6 KB built by `rpmbuild` | go test 19 to 33 s, the step 134 s on a running cluster [V]; the leg about 10 runner minutes [I] |

- **The e2e cases** (Q-RPM-35), each against a virtual over a local (one package published by `curl -T`) and a remote of the stub (one
  package), configured as the snippets of R-RPM-025 write it, with `repo_gpgcheck=1`: (1) AlmaLinux 10, `dnf install` of both packages;
  (2) AlmaLinux 10 without credentials: dnf fails and prints "Status code: 401"; (3) Fedora, dnf5 installs both; (4) openSUSE Leap 16,
  zypper with `credentials.d` installs both.
- The set is `rpm`; it runs on a push only when RPM's own files change (the word rule of `.github/scripts/e2e-legs.sh` matches no
  tracked file below `internal/` and `cmd/` today [V]) and in the nightly as `format-rpm`. Its client images are built once per change
  of their inputs like the APT clients' (`test/e2e/rpmclients`, pinned by digest in `tools/versions.env`) and install nothing at build
  time: dnf and zypper are in the official images.

## Changes to other pages

Made in this change: the six presets' rows of R-REPO-062 ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's and
R-SIG-063's rows ([signatures.md](../signatures.md)); the shared signing keys and index builds R-REPO-080 and R-REPO-081, their API
R-API-089 and R-API-090 and their screens R-UI-290 and R-UI-291; the page's rows in [spec/README.md](../README.md). Made by the packages
that build RPM: Debian's requirements of keys and index state (R-DEB-014 to R-DEB-018) point at the shared ones and lose their routes
`…/deb/signing-keys` and `…/deb/index` (RPM-1, RPM-2); R-VULN-003's and R-VULN-009's rows, R-VULN-010's default of
`vulnerabilities.matching.public_upstreams`, R-API-087's row, the contract's `RepositoryEcosystems` (ADR-714) and Q-VULN-386 and
Q-VULN-387 (RPM-9); R-MAL-016's and R-SIG-044's rows, R-OPS-049's row, R-EP-018's formats (RPM-9,
RPM-10); bastion.md's section for RPM, R-BAS-141 (made by RPM-5, with the signed metadata it describes; RPM-4 declared the format's
facts, R-RPM-031); remote-curation.md's row of the search hint `condaIndex` and the error catalogue's `rpm_upstream_signature_invalid`
(RPM-6, Q-RPM-56, Q-RPM-60); the task row of `rpm-index-refresh` ([operations-and-observability.md](../operations-and-observability.md)
R-OPS-019) and the queue `dispatch`'s tasks ([architecture.md](../architecture.md) R-ARCH-016, Q-ARCH-1106) (RPM-8); the search hint
`rpmIndex` of remote-curation.md in place of `condaIndex` (Q-RPM-60), the client setup's `root` of the API
([api-and-ui.md](../api-and-ui.md) Q-API-609), the contract's `SetupFacter` ([architecture.md](../architecture.md) Q-ARCH-1346), and
the setup page's folder and the paths under Members ([api-and-ui.md](../api-and-ui.md) Q-UI-2359, Q-UI-2360) (RPM-11); RPM's rows of
[naming-conventions.md](../../developer/naming-conventions.md#rpm-names-and-paths), its tables in
[database.md](../../developer/database.md#rpm-tables-00299-00302-00304-00306) and its facts on the security pages of the signing keys,
the settings, the artifact signatures, the secrets, the permissions, the Bastion, the egress and the repository model (RPM-13); the
remote's `rpm.upstreamKeys` in the check of its packages' signatures and the presets' keys as shipped anchors, signatures.md R-SIG-006 and
R-SIG-017 (SIG-UK); version 3 packets in the OpenPGP check and openSUSE's key as the anchor `opensuse-keys`, signatures.md R-SIG-006,
R-SIG-017, Q-SIG-516 and Q-SIG-517, and the preset's row of R-REPO-062 (PGP-V3); R-EP-012's validation and matching, R-EP-018's formats and validators, Q-EP-115 and the contract's
`ExposureDimensions.Whole` and `Documents` (ADR-722), the signing on the request path on
[repository-signing-keys.md](../../security/repository-signing-keys.md), R-EP-018's cached-only rule for RPM (Q-RPM-96) and RPM's sentence
of it on [repository-model.md](../../security/repository-model.md) (RPM-EP); SUSE's keys as the anchor `suse-keys` and openSUSE's
Backports keys in `opensuse-keys`, signatures.md R-SIG-017, Q-SIG-519 and Q-SIG-520, and the preset's row of R-REPO-062 (SUSE-KEYS); the same rule for a caller who may not fill on every endpoint
(Q-RPM-98), the contract's `RenditionCache.Load` ([architecture.md](../architecture.md) Q-ARCH-1360, ADR-725) (RPM-CUT).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-RPM-011 | P2 | Not offered: the instance-wide switches it holds (SHA-1 checksums, weak dependencies) are gone (Q-RPM-5), so there is nothing to set. |
| — | — | Metalink and mirror lists in a remote (Q-RPM-22); writing zchunk and delta RPMs (Q-RPM-5); advisories of Red Hat's and SUSE's records (H-4003); the list of the packages that depend on a package (R-API-086), which needs an index of the repository's `provides` to resolve a requirement to its packages (Q-RPM-74, R-RPM-028). |

## Security notes

- **Clients trust Quader's key for local and virtual repositories.** The metadata are signed (R-RPM-006) and name every package's
  SHA-256, so `repo_gpgcheck=1` protects every package a client installs from them, signed by its publisher or not; `gpgcheck=0` in the
  snippet relies on that (Q-RPM-29). The private key is sealed by the stored-secret key ring and never leaves the server (R-REPO-080).
- **A remote passes the distribution's signatures**: a client of a Rocky Linux, AlmaLinux, CentOS Stream or openSUSE remote verifies the distribution's
  metadata and packages with the distribution's keys, and the remote itself refuses metadata its keys do not verify (R-RPM-017). With
  `rpm.acceptExpiredKeys` the expiry of a key no longer bounds a lost one ([H-5110](../../security/deb-remote.md#h-5110--a-remote-that-accepts-expired-keys-has-no-expiry-to-bound-a-lost-key)).
  Fedora and EPEL sign packages but not metadata: their remotes trust TLS for the metadata (H-4001). Behind a signature gate the presets'
  packages pass by the shipped anchors of their keys, except AlmaLinux 8's packages built before 2024
  ([H-4173](../../security/artifact-signatures.md#h-4173--almalinux-8s-packages-built-before-2024-carry-a-signature-no-shipped-key-verifies)); Leap's
  packages of SUSE Linux Enterprise pass by `suse-keys`, an anchor of its own (Q-RPM-97); another remote's packages wait for an anchor,
  since `rpm.upstreamKeys` checks their signatures but trusts no signer.
- **The offered upstream key is trust on first use** (Q-RPM-95): the key of `repomd.xml.key` comes over the same TLS as the metadata, so
  it proves no more than TLS did at the test; once in `rpm.upstreamKeys` it pins the upstream to that key, and a later change of key or
  a forged pair is refused (R-RPM-017). The form shows the fingerprint and asks the administrator to compare it with the vendor's. A key
  Quader ships with a preset is offered before it and is no trust on first use (Q-RPM-100).
- **The key file is fetched once over TLS with credentials** (R-RPM-025): a key served later cannot slip in, because the client takes
  keys from the file only; a client that points `gpgkey` at a URL instead imports whatever key that URL serves when a signature changes
  [V-run], which is why the setup does not.
- **A cut is signed with the repository's key on the request path** (R-RPM-029, Q-RPM-93, Q-RPM-98): a request for a root's
  `repomd.xml` on an endpoint with rules, and a virtual's for a caller who may not fill a remote member on any endpoint, opens the
  repository's private key through the data port when the replica has not signed that cut yet; the format never holds the key. The cut
  lists only what the endpoint exposes, and a remote, whose metadata are the upstream's, is exposed whole (Q-RPM-92). The signature does
  not name the endpoint or the caller (H-4178). A member the caller may not fill shows only what its cache holds, not what its upstream
  publishes beyond it (Q-RPM-96).
- **Credentials stay out of URLs** (R-RPM-024); the `.repo` file that holds them is mode 600.
- **A remote sends its clients nowhere else** (Q-RPM-212): metadata that name another server for a file are refused, so what dnf installs
  from a remote passed its rules and its digest check, a package aside that a form of `primary` named which no snapshot held (H-5002). The
  SQLite form of the lists, which no client of R-RPM-023 reads, is passed on unread (H-5022).
- **Untrusted input.** Every RPM header, `repomd.xml`, `primary` of an upstream and attached file is read with declared bounds and a
  fuzz target (R-RPM-003, R-RPM-016, R-RPM-011).
- **Dependency confusion** through a virtual: a claim of a local name keeps the remote's packages of that name out (R-RPM-019).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-RPM-1 · One format `rpm` for every distribution with `repodata/`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: RHEL's family, Fedora, EPEL and openSUSE all publish `repodata/repomd.xml` with the same `primary`, `filelists` and `other`
[V-live]; dnf 4, dnf5 and zypper read each other's repositories [V-run]. The word `rpm` matches no tracked file below `internal/` and
`cmd/` [V], so the e2e leg's word rule needs no explicit list.

| Option | For | Against |
|---|---|---|
| (a) One format `rpm` at `/api/rpm/`, display name `RPM (YUM/DNF)`, for dnf, yum and zypper (chosen) | One set of code and screens; the format users name | zypper's differences live in the setup and one e2e case |
| (b) Two formats, `yum` and `zypper` | Each client's name | The same server side twice |
| (c) One format per distribution | Presets per format | Nothing differs on the server |

**Choice:** (a). **Applied in the spec:** R-RPM-001, R-RPM-023.

### Q-RPM-2 · A package above the folder depth is refused, not left unindexed

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: PKG-RPM-002 makes every directory at the depth a root; a file above it would be stored but listed in no metadata.

| Option | For | Against |
|---|---|---|
| (a) Refuse it with `422` `rpm_path_depth`; a depth change only when every package fits (chosen) | Nothing is stored that no client can install; the uploader learns at once | A layout change needs packages moved first |
| (b) Store it, index nothing, show it on the screen | Any path takes | A silent gap between what the screen shows and what dnf finds |
| (c) Index it into the nearest root above | Every package listed | A root above the depth contradicts the setting |

**Choice:** (a). **Applied in the spec:** R-RPM-002.

### Q-RPM-3 · Quader reads RPM headers with its own bounded reader

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the metadata need the header alone; the payload is never read (R-RPM-003). Untrusted input is read with declared bounds and a
fuzz target (R-ARCH-028); the product runs no external program for a format ([architecture.md](../architecture.md) R-ARCH-010).

| Option | For | Against |
|---|---|---|
| (a) A leaf package `rpmfile` of a few hundred lines: lead, signature header, header, the tags R-RPM-003 names, with the bounds (chosen) | The bounds are Quader's; no dependency; no payload code | Quader's code to maintain against rpm's format, which has changed little since rpm 4 |
| (b) A Go library of the RPM format | Less code | Its bounds and its payload decompression are not Quader's; one more dependency for a few tags |
| (c) `rpm -qp` or `createrepo_c` as a process | rpm's own reading | A process per upload, a binary in the image, R-ARCH-010 |

**Choice:** (a). **Applied in the spec:** R-RPM-003.

### Q-RPM-4 · A version is the `<EVR>`, compared as rpm compares it; the architecture is a property

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The version is `[<epoch>:]<version>-<release>` with `rpmvercmp`; the architecture is a file's property (chosen) | One version per build, its architectures beside each other, as dnf shows them; advisories name `<EVR>`s [V-live] | A version's page lists several files |
| (b) The version is `<version>` alone | Short | `1.0-1` and `1.0-2` are different builds a client tells apart |
| (c) The architecture is part of the version | One file per version | `x86_64` and `aarch64` of one build would be two versions in every list |

**Choice:** (a). **Applied in the spec:** R-RPM-004.

### Q-RPM-5 · The metadata are always the same: three files, zstd, SHA-256, no switches

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue offers switches for file lists (PKG-RPM-005, off by default because recomputing them was costly), weak
dependencies (PKG-RPM-009) and SHA-1 (PKG-RPM-010), with a screen for the instance-wide ones (PKG-RPM-011). Every client Quader
supports reads zstd, SHA-256 and weak dependencies, and fetches `filelists` only when it needs it [V-run]. With entries rendered once
per package (Q-RPM-6) a file list costs no recomputation.

| Option | For | Against |
|---|---|---|
| (a) `primary`, `filelists` and `other` always, zstd, SHA-256 only, weak dependencies always; no SQLite, zchunk or delta RPMs (chosen) | Nothing for a user to decide; `dnf provides` always works; no screen | A client older than RHEL 8 is not served (none is supported) |
| (b) The catalogue's switches | Familiar | Settings whose only effect is a client that silently finds less |
| (c) Also zchunk | dnf downloads only changed chunks of large metadata | Another writer and format for a saving that matters only for large roots (H-4007) |

**Choice:** (a). **Applied in the spec:** R-RPM-005; the Deferred table (PKG-RPM-011).

### Q-RPM-6 · A package's entries are rendered once at its upload and concatenated as zstd frames

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a root of 100,000 packages has about 1.5 GB of uncompressed metadata [I, from Fedora's 77,664 packages: 1.2 GB [V-live]]; every
client run accepted files of concatenated zstd frames and a `repomd.xml` without `open-checksum` and `open-size` [V-run]; an open
checksum cannot be computed from compressed frames without decompressing them.

| Option | For | Against |
|---|---|---|
| (a) Each package's three entries are one zstd frame each, stored with its row; a build writes head, frames and end, compressing nothing; no `open-checksum`, no `open-size` (chosen) | A build copies about a tenth of the data and spends no CPU on compression; verified with every client | `repomd.xml` lacks two optional values; a client that one day requires them would need a decompressing pass |
| (b) Render and compress every file whole at every build | `repomd.xml` as `createrepo_c` writes it | 1.5 GB through the compressor per build of a 100,000-package root |
| (c) Chunks of packages kept compressed, a build recompresses only changed chunks | Less copying for large roots | A chunk store and its invalidation for a cost (a) already bounds |

**Choice:** (a). **Applied in the spec:** R-RPM-005, R-RPM-012.

### Q-RPM-7 · Metadata files carry their SHA-256 in their names and outlive their generation

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `<sha256>-<type>.<ext>.zst`, immutable, kept for `rpm.metadata_keep` after they are superseded and for the three newest generations (chosen) | A client that read an older `repomd.xml` fetches what it names, on any replica; files are cached forever | Storage for superseded files during the window |
| (b) Fixed names (`primary.xml.zst`) | Fewer files | A client reading `repomd.xml` before a build and `primary` after it gets a checksum mismatch |

**Choice:** (a). **Applied in the spec:** R-RPM-005, R-RPM-012.

### Q-RPM-8 · `repomd.xml.asc` carries one signature, the primary key's

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Debian co-signs with the next key during a rotation (R-DEB-017). A `.asc` with two signatures fails dnf 4.20 and dnf5 with
"Expected a bare OpenPGP signature, but it's followed by a Signature Packet" [V-run].

| Option | For | Against |
|---|---|---|
| (a) The primary key alone (chosen) | Every client verifies it [V-run] | No co-signed transition (Q-RPM-9) |
| (b) Co-sign as Debian | One rotation model for both formats | RHEL 10 and Fedora refuse the repository |
| (c) Two files, `.asc` by the primary, another by the next | Both signatures exist | No client reads the second file |

**Choice:** (a). **Applied in the spec:** R-RPM-006, R-RPM-008.

### Q-RPM-9 · The rotation announces the next key in the key file and then promotes it

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Q-RPM-8 rules out co-signing. A dnf that meets a signature by a key it has not imported reads the `gpgkey` again and imports
what it finds [V-run]; the setup keeps the key in a file (Q-RPM-29).

| Option | For | Against |
|---|---|---|
| (a) **Announce**: the next key is served beside the primary in `signing-key.asc` and every `repomd.xml.key`; the promotion switches the signature; the key panel says what clients must fetch (chosen) | Works with every client; a client that refreshes its key file during the announcement never fails | A client that never refreshes fails after the promotion |
| (b) Switch keys without announcing | Simple | Every client with a key file fails at once |
| (c) Sign with the next key only after a fixed period | Time for clients | Quader cannot know its clients; a leak would wait for the period |

**Choice:** (a). The platform's key custody gets a rotation model per format, `co-sign` for Debian and `announce` for RPM
(R-REPO-080). **Applied in the spec:** R-RPM-008; R-REPO-080.

### Q-RPM-10 · The public key is served beside the metadata and at the repository's top

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: zypper takes `repodata/repomd.xml.key` by itself [V-run]; Debian serves `signing-key.asc` at the repository's top (R-DEB-018).

| Option | For | Against |
|---|---|---|
| (a) Both, the same bytes (chosen) | zypper finds the key; the setup and the screens name one URL for every format that signs | Two routes for one document |
| (b) `signing-key.asc` alone | One route | zypper finds no key by itself |
| (c) `repomd.xml.key` alone | The RPM convention | A depth above 0 has no single place |

**Choice:** (a). **Applied in the spec:** R-RPM-006, R-RPM-014.

### Q-RPM-11 · A generated key is Ed25519; an imported key may be RSA

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: every client verified Ed25519 (algorithm 22) and RSA 3072 signatures of `internal/openpgp` [V-run]; Debian generates Ed25519.

| Option | For | Against |
|---|---|---|
| (a) Ed25519 generated, RSA of at least 3072 bits or Ed25519 imported (chosen) | One generator for every OpenPGP format; small keys and signatures | A client in FIPS mode may refuse Ed25519 [I] |
| (b) RSA 3072 generated | FIPS clients | Slower keys and larger signatures for every repository |
| (c) The algorithm chosen at creation | Both | A choice in the creation flow nobody can make there |

**Choice:** (a). **Applied in the spec:** R-RPM-007.

### Q-RPM-12 · Debian's key custody becomes the platform's, not a copy per format

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Debian kept its keys in `deb_signing_keys` with sealing, rotation, withholding, a journal and a re-seal walk
(`formatdata/deb/keys.go` before R-REPO-080 [V]); its only
Debian-specific parts are the repository lookup, the format check, the error code and the index's sequence it raises. RPM needs the same;
Alpine needs it with RSA keys in its own public form; Terraform signs each version, not an index, and keeps its own table.

| Option | For | Against |
|---|---|---|
| (a) One custody for every format that signs an index it builds: one table, one API, one panel, with a key kind and a rotation model per format; Debian moves onto it (chosen) | One audited place for private keys; Alpine adds a kind, not a custody | A migration of Debian's table and routes now (pre-alpha: no compatibility to keep) |
| (b) Copy Debian's code for RPM | No change to Debian | Three custodies of private keys by Alpine; every fix three times |
| (c) Fold Terraform's keys in too | One table for all | Terraform's keys sign versions and are referenced by each signature; a different life cycle |

**Choice:** (a). **Applied in the spec:** R-RPM-007; R-REPO-080, R-API-089, R-UI-290.

### Q-RPM-13 · The index builds' shared parts move to the platform; each format keeps its build

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Debian's build ([build.go](../../../internal/formatdata/deb/build.go) [V]) is a coalesced job with sequences per suite, a
snapshot, a date rule, a retention rule, the publication port ([publish.go](../../../internal/items/publish.go) [V]) and an index state
read; the job queue, the publication port and the reindex endpoint are already generic [V].

| Option | For | Against |
|---|---|---|
| (a) The date rule, the retention rule and the index state (API and panel) become the platform's; each format keeps its job, its rows and its rendering (chosen) | The parts that are the same once; the parts that differ stay readable in their format | The state's shape must fit suites, roots and Alpine's branches |
| (b) A generic index builder with format callbacks | One build loop | The formats' snapshots and renderings differ more than they agree |
| (c) Nothing shared | No refactor | The date rule, which protects every client's signature check, three times |

**Choice:** (a). **Applied in the spec:** R-RPM-012; R-REPO-081, R-API-090, R-UI-291.

### Q-RPM-14 · A package's file name is free; the header names it

Status: **Superseded by [Q-RPM-42](#q-rpm-42--a-package-is-uploaded-under-rpms-file-name)** on 2026-12-17 while building RPM-4: a free
file name leaves the path without the package it holds, and the platform decides deploy, delete and ownership on the path's package
(R-AUTHZ-005). The decision as it stood follows.

| Option | For | Against |
|---|---|---|
| (a) Any name ending in `.rpm`; the metadata say what the header says (chosen) | Vendors' files (`google-chrome-stable_current_x86_64.rpm`) upload as they are; dnf reads names from the metadata | A file name can mislead a person browsing |
| (b) The name must be `<name>-<version>-<release>.<arch>.rpm` | Tidy paths | Refuses common vendor files for no client's sake |

**Choice:** (a). **Applied in the spec:** R-RPM-009.

### Q-RPM-15 · A path once, a `<NEVRA>` once per root

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The same bytes again `200`, other bytes `409`; a second path of one `<NEVRA>` in a root `409` (chosen) | As every format's "once"; a root never lists two files of one build | A rebuild with the same release must raise the release |
| (b) Overwrite | Convenient | Clients that cached the old file's checksum fail; a version changes under its name |

**Choice:** (a). **Applied in the spec:** R-RPM-010.

### Q-RPM-16 · Group, module and advisory files are uploaded at fixed names below the root

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue attaches group files deployed into `repodata/` under names a setting lists (PKG-RPM-007) and module files by
hand (PKG-RPM-008); in Quader `repodata/` is generated.

| Option | For | Against |
|---|---|---|
| (a) `comps.xml`, `modules.yaml`, `updateinfo.xml` below the root, one each, replaced by a new upload (chosen) | No setting; the same mechanism for the three; advisories for internal packages | One file per kind and root |
| (b) The catalogue's setting of group file names, in `repodata/` | Familiar | A setting and writes into a generated folder |
| (c) Groups only | Smallest | Modules on RHEL 8 and 9 and advisories left out |

**Choice:** (a). **Applied in the spec:** R-RPM-011.

### Q-RPM-17 · Source packages are taken and indexed

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Taken, indexed with the arch `src`, as `createrepo_c` does (chosen) | `dnf download --source` works; one repository for a build's outputs | Source packages in the same root as binaries, which is the distributions' practice for source trees only |
| (b) Refused | Simple | Teams that keep sources beside binaries lose them |

**Choice:** (a). **Applied in the spec:** R-RPM-009.

### Q-RPM-18 · A remote passes the upstream byte for byte and signs nothing

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Pass `repomd.xml`, `.asc`, metadata and packages as fetched (chosen) | The client checks the distribution's own signatures with the keys it already trusts; no build per remote | A remote's metadata cannot be filtered (a virtual can, R-RPM-019) |
| (b) Re-sign with a key of the remote | One key for every repository | The client loses the distribution's end-to-end check; a build per remote root |

**Choice:** (a). **Applied in the spec:** R-RPM-015.

### Q-RPM-19 · `repomd.xml` lives 600 s; hashed files and packages never expire

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `repomd.xml`, `.asc` and every unhashed file the remote serves (Q-RPM-680, Q-RPM-6120) of the period (600 s); hashed metadata files and packages immutable; not found 300 s (chosen) | As Debian (Q-DEB-29); one fetch of the index per ten minutes | A new upstream update is seen up to ten minutes late |
| (b) Follow the upstream's `Cache-Control` | The upstream decides | The distributions' hosts send none for `repomd.xml` [I] |

**Choice:** (a). **Applied in the spec:** R-RPM-016.

### Q-RPM-20 · With upstream keys set, unsigned or wrongly signed metadata are not taken

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Keep the stored pair, or `502` with none (chosen) | A remote never stores metadata its keys do not verify, also for a client that checks nothing | A new release key stops updates until it is added (the state names it) |
| (b) Store and mark | Updates flow | A client with `repo_gpgcheck=0` gets unverified metadata |
| (c) Check nothing; clients check | Simple | Quader's parsed rows and advisories would rest on unverified data |

**Choice:** (a). **Applied in the spec:** R-RPM-017.

### Q-RPM-21 · A remote parses `primary` in a job, once per change of a root

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A job reads a changed root's `primary` into rows (chosen) | Digests for every package, lists before a fill, advisories, shadowing; off the client's path | Rows for every package of a large tree (Fedora's 77,664 [V-live]) |
| (b) Parse nothing; check packages against nothing | No rows | A package's bytes unchecked; no lists, no advisories |
| (c) Parse on the client's path | Fresh | A client waits for a 16 MB parse |

**Choice:** (a). **Applied in the spec:** R-RPM-016.

### Q-RPM-22 · No metalink and no mirror list

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Fedora's `metalink` lists 121 mirrors with the expected `repomd.xml` digests [V-live]; `download.fedoraproject.org` redirects
each request to some mirror [V-live]; `dl.fedoraproject.org` serves the files itself [V-live].

| Option | For | Against |
|---|---|---|
| (a) One URL per remote; the presets name hosts that serve directly (chosen) | Every request from one consistent tree | One host for every installation of the preset; a nearer mirror is a URL to type |
| (b) Resolve a metalink once per period and read the first mirror | Load spread | A mirror's lag shows as missing files; a second fetch path |
| (c) Follow `download.fedoraproject.org`'s redirects | No new code | `repomd.xml` and `primary` from different mirrors at different states [I] |

**Choice:** (a). **Applied in the spec:** R-RPM-015, R-RPM-018; the Deferred table.

### Q-RPM-23 · Six presets, Rocky Linux the default

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Rocky Linux (default), AlmaLinux, CentOS Stream, Fedora, EPEL, openSUSE (chosen) | The RHEL family, its extra packages and the other dnf and zypper distribution; every probe `200` [V-live] | openSUSE's metadata come from a CDN host (its `extraHosts`) |
| (b) Without openSUSE | One client family | zypper users get no one-click choice although zypper is a supported client |
| (c) AlmaLinux the default | Equal | Either is fine; Rocky Linux first, as the order of the request named them |

**Choice:** (a). **Applied in the spec:** R-RPM-018; R-REPO-062's rows.

### Q-RPM-24 · A virtual serves its local members' roots and the paths its setting lists

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Debian's virtual serves the suites its settings name and refreshes them periodically
([Q-DEB-21](debian.md#q-deb-21--virtual-suites-components-and-architectures-are-settings-a-periodic-refresh-a-member-without-a-stored-copy-keeps-the-previous-index)); a
decision at one format holds for every format. A remote's roots are unknown until a client asks for them.

| Option | For | Against |
|---|---|---|
| (a) Local members' roots by themselves, remote members' paths by the setting `rpm.paths`, shown once a remote member is chosen (chosen) | Bounded, built in the background, as Debian's | A remote tree's path is typed once |
| (b) Any path a client asks becomes a root | No setting | A request creates roots and upstream fetches |
| (c) Every root a remote member has served | Fewer settings | A remote reached only through the virtual has served nothing yet |

**Choice:** (a). **Applied in the spec:** R-RPM-019.

### Q-RPM-25 · A `<NEVRA>` comes from the first member that has it

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) First member in the virtual's order; claims first (chosen) | The platform's resolution order; one file per build | A remote's newer rebuild of the same `<NEVRA>` is hidden behind a local one |
| (b) List both | Nothing hidden | dnf picks one of two files with one name [I] |

**Choice:** (a). **Applied in the spec:** R-RPM-019.

### Q-RPM-26 · A virtual merges advisories, groups and modules

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue's virtual serves no advisories (PKG-RPM-015); Rocky Linux and AlmaLinux publish `updateinfo`, `group` and on
RHEL 8 and 9 `modules` [V-live].

| Option | For | Against |
|---|---|---|
| (a) Merge all three (chosen) | `dnf upgrade --security` and module streams through one URL | A merge per kind, bounded |
| (b) Merge none | Simple | Security updates and module streams break through a virtual |
| (c) Pass them only when one member has them | No merge code | Undefined with two |

**Choice:** (a). **Applied in the spec:** R-RPM-020.

### Q-RPM-27 · A virtual signs with its own key

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Its own key, as Debian's virtual (chosen) | One key per URL a client uses | Its clients trust Quader for the remote members' metadata, checked by the remotes (R-RPM-017) |
| (b) Unsigned | Nothing to manage | `repo_gpgcheck=0`: no integrity of the merged metadata |
| (c) The deploy target's key | One key less | A key bound to two repositories |

**Choice:** (a). **Applied in the spec:** R-RPM-021.

### Q-RPM-28 · dnf 4, dnf5, yum and zypper; the e2e set pins AlmaLinux 10, Fedora and openSUSE Leap 16

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: dnf 4.20 (RHEL 10), dnf5 and zypper each read Quader differently in one respect at least (the signature parser, credentials
to a key URL and the skipping of a failed repository, the challenge and the key's place) [V-run]; dnf 4.7 and 4.14 differ from 4.20
only in accepting a co-signed `.asc` [V-run].

| Option | For | Against |
|---|---|---|
| (a) Three client images: AlmaLinux 10 for every case, Fedora and Leap 16 for one install each (chosen) | One case per thing a client does differently | Three images to pull and pin |
| (b) AlmaLinux 10 alone | Cheapest | dnf5 and zypper untested on the cluster |
| (c) Every release (EL8, EL9, EL10, Fedora, Leap) | Broad | Two images that show nothing the others do not |

**Choice:** (a). **Applied in the spec:** R-RPM-023, R-RPM-032.

### Q-RPM-29 · The setup keeps the key in a file and the token in a mode-600 `.repo`; `gpgcheck=0` for local and virtual

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: dnf5 sends no credentials to a `gpgkey` URL [V-run]; a `gpgkey` URL is re-read and any key there imported when a signature
changes [V-run]; the catalogue puts credentials in the URLs (PKG-RPM-017, PKG-RPM-018).

| Option | For | Against |
|---|---|---|
| (a) `curl` the key once to `/etc/pki/rpm-gpg/`, `gpgkey=file://`; `username`/`password` in the section of a mode-600 file; `repo_gpgcheck=1`, `gpgcheck=0` for local and virtual (chosen) | Works with dnf 4 and dnf5; no token in a URL or a log; unsigned internal packages install; the metadata's signature covers every package's SHA-256 | A key rotation needs the file fetched again |
| (b) Credentials in `baseurl` and `gpgkey` URLs | One line, works with dnf5 | Tokens in URLs, in `dnf repolist -v` and in logs |
| (c) `gpgcheck=1` everywhere | Two checks | Every unsigned package of a team fails to install |

**Choice:** (a). **Applied in the spec:** R-RPM-024, R-RPM-025.

### Q-RPM-30 · zypper's credentials in `credentials.d`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `/etc/zypp/credentials.d/<name>` and `?credentials=<name>` (chosen) | zypper's own way, verified [V-run]; no token in the `.repo` | Two files |
| (b) Credentials in the URL | One file | A token in a URL |

**Choice:** (a). **Applied in the spec:** R-RPM-025.

### Q-RPM-31 · Errors are one line of text with the Basic challenge

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `text/plain`, one line; `401` with `WWW-Authenticate: Basic realm="quader"` (chosen) | zypper needs the challenge [V-run]; dnf prints the status and URL [V-run] | dnf never shows the line |
| (b) JSON | One shape with the API | No client reads it |

**Choice:** (a). **Applied in the spec:** R-RPM-014.

### Q-RPM-32 · Advisories of Rocky Linux and AlmaLinux, matched per repository

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a format names one OSV ecosystem today ([vulnerability.go](../../../internal/formats/vulnerability.go),
[wire_vuln_eval.go](../../../internal/app/wire_vuln_eval.go) [V]); a repository carries the ecosystem its format gives it
([repository.go](../../../internal/repository/repository.go) [V]). RPM's packages belong to whichever distribution the upstream is.

| Option | For | Against |
|---|---|---|
| (a) The format names its ecosystems (`Rocky Linux`, `AlmaLinux`) and the ecosystem of each repository from its upstream's host; the key is `<major>/<name>`, as Debian's `<codename>/<source>` (chosen) | Each remote matched by its own distribution's advisories | A platform change: several ecosystems per format and one per repository |
| (b) No advisories for RPM | No change | The most used server distributions unscanned |
| (c) Every RPM repository matched against every RPM ecosystem | One ecosystem list | A Rocky package matched by AlmaLinux's records: wrong versions, false findings |

**Choice:** (a). Red Hat's and SUSE's records name products or source packages [V-live] and wait (H-4003); openSUSE's joined with
[Q-RPM-13820](#q-rpm-13820--opensuse-is-the-third-ecosystem-attributed-under-cc-by-40). **Applied in the spec:** R-RPM-027.

### Q-RPM-33 · A package's own OpenPGP signature is detected, verified and gated

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The signature header's OpenPGP signatures, role `publisher`, subject the header, the package a `GateArtifact` (chosen) | The signature every distribution and many vendors make; the gate works for RPM | A header reader for the signature tags (R-RPM-003 reads them anyway) |
| (b) None | Simple | Signed vendor packages show no signature |

**Choice:** (a). **Applied in the spec:** R-RPM-030; R-SIG-002's and R-SIG-063's rows.

### Q-RPM-34 · A remote passes every file of its tree

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.
Its choice for the files that are neither packages nor metadata is replaced by
[Q-RPM-680](#q-rpm-680--of-the-other-files-of-a-tree-a-remote-serves-only-what-quader-has-read-as-what-it-is).

Context: a distribution tree holds key files at its top (`RPM-GPG-KEY-Rocky-10`, `RPM-GPG-KEY-EPEL-10` [V-live]), `.treeinfo` and
installer images beside its roots.

| Option | For | Against |
|---|---|---|
| (a) Every path, packages and hashed files immutable, the rest of the period (chosen) | A key file and a network install come through the same remote | Any file of the tree is fetchable through Quader |
| (b) Only `repodata/` and `.rpm` | Narrow | Keys and installs need a second route out |

**Choice:** (a). **Applied in the spec:** R-RPM-014, R-RPM-016.

### Q-RPM-35 · One e2e set of four cases

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Through a virtual over a local and a remote: AlmaLinux 10 installs, AlmaLinux 10 without credentials gets the `401`, Fedora installs, Leap 16 installs (chosen) | Each case shows what a client does that no cheaper tier shows | Three images |
| (b) A case per class and client | Broad | The classes are the integration areas'; grows with clients |

**Choice:** (a). **Applied in the spec:** R-RPM-032.

### Q-RPM-36 · The reader refuses a header that two readers could read differently

Status: **Decided by the development agent** on 2026-12-17 while building RPM-3 — selected from the options below; it stands until the
owner objects.

Context: `createrepo_c` 1.2.6 reads a dependency list to the end of its shortest array, gives a file whose directory index is outside the
list an empty directory, and lists no file at all when one of the six file arrays is missing [V-doc] its `parsehdr.c`. rpm refuses
overlapping data [I]. A header of 1,000,000 entries may hold arrays of 8,000,000 numbers in 32 MiB.

| Option | For | Against |
|---|---|---|
| (a) Refuse a tag twice (since [Q-RPM-60580](#q-rpm-60580--an-entry-that-repeats-another-is-read-once-and-a-scripts-text-has-the-headers-bound) only one with two values), overlapping data, arrays of one list of different lengths, a directory index outside the list, the file list of rpm before 4.0.4; every array at most 1,000,000 values (chosen) | What Quader lists is what rpm installs; a crafted header cannot show one thing to the screen and another to dnf; the memory of a read is bounded by its bytes | A package no tool of the last twenty years writes is refused, not repaired |
| (b) Read as `createrepo_c` reads | Every package `createrepo_c` indexes is taken | Quader's reading follows another program's accidents |

**Choice:** (a). **Applied in the spec:** R-RPM-003.

### Q-RPM-37 · A source package is one with `SOURCEPACKAGE` set or without `SOURCERPM`

Status: **Decided by the development agent** on 2026-12-17 while building RPM-3 — selected from the options below; it stands until the
owner objects.

Context: `rpmbuild` sets `SOURCEPACKAGE` and leaves `SOURCERPM` out of a source package [V-run]; `createrepo_c` names a package `src`
when `SOURCEPACKAGE` is set [V-doc] its `parsehdr.c`; rpm's `headerIsSource` asks for `SOURCERPM`'s absence [I].

| Option | For | Against |
|---|---|---|
| (a) Either mark makes it a source package with the arch `src` (chosen) | A package neither tool calls binary is never offered for installation | A crafted binary package without `SOURCERPM` is listed as `src` |
| (b) `SOURCEPACKAGE` alone, as `createrepo_c` | The same metadata as `createrepo_c` for such a package | A package without a source that rpm itself calls a source package is offered as a binary |

**Choice:** (a). **Applied in the spec:** R-RPM-003.

### Q-RPM-38 · Upstream metadata are read element by element and merged byte for byte

Status: **Decided by the development agent** on 2026-12-17 while building RPM-3 — selected from the options below; it stands until the
owner objects. **Narrowed** on 2026-12-26 by Q-RPM-9710: any prefix is read, and an entry that does not read costs only itself.

Context: Fedora's `primary` is 191 MB uncompressed [V-live]; a virtual copies a remote member's packages into its own `primary`,
`filelists` and `other` (R-RPM-019). Every file `createrepo_c` writes declares its namespaces on the root, `rpm` for the RPM namespace,
and none below [V-run]. Go's XML decoder holds a whole token in memory, and its encoder writes a namespace declaration on every element.

| Option | For | Against |
|---|---|---|
| (a) A streaming reader that keeps one child element at a time (at most 64 MiB) and each token (at most 256 KiB, a comment and a CDATA section whole); the root may declare only its namespaces with the prefix `rpm`, no element below it any; a document type declaration only without an internal subset; checksums SHA-1 or SHA-2, no MD5; the merge copies an element's bytes (chosen) | Memory bounded by an element, whatever the file; a merged package is what the member served, unknown elements and attributes included; no rendering of a remote's packages | Metadata of a tool that uses other prefixes are refused |
| (b) Parse every package into a structure and render it anew | Any prefix | Unknown elements lost; every remote package rendered at every build |
| (c) Re-encode the tokens with Go's encoder | Any prefix | A namespace declaration on every element: files several times larger |

**Choice:** (a). **Applied in the spec:** R-RPM-016, R-RPM-020.

### Q-RPM-39 · The identities by which module documents are merged

Status: **Decided by the development agent** on 2026-12-17 while building RPM-3 — selected from the options below; it stands until the
owner objects.

Context: R-RPM-020 names the identity of a module stream (name, stream, version, context, arch). A modules file also holds
`modulemd-defaults` (one per module), `modulemd-obsoletes` and `modulemd-translations` [V-doc] libmodulemd's specification; libmodulemd
refuses two defaults of one module that name different streams [I].

| Option | For | Against |
|---|---|---|
| (a) A default by its module, an obsolete by module, stream, context and time, a translation by module, stream and time, each from the first member; any other document kept unless its bytes repeat (chosen) | The first member decides a module's default stream, as it decides a package; no conflict reaches the client | A local member's default overrides the distribution's for every client of the virtual |
| (b) Every document of every member | Nothing chosen | Two defaults of one module break `dnf module` for the whole virtual |

**Choice:** (a). The values are compared as they are written ([Q-RPM-210](#q-rpm-210--a-modules-file-is-read-one-bounded-document-at-a-time)).
**Applied in the spec:** R-RPM-020.

### Q-RPM-40 · A group two members define comes whole from the first

Status: **Decided by the development agent** on 2026-12-17 while building RPM-3 — selected from the options below; it stands until the
owner objects.

Context: a comps group lists packages, an environment lists groups; R-RPM-020 says an `id` two members carry comes from the first. The
file also holds `langpacks`, without an id.

| Option | For | Against |
|---|---|---|
| (a) A group, environment or category whole from the first member that defines it; of any other element the first member's (chosen) | The rule of packages and advisories; a group is what one member says it is | A local member cannot add packages to a distribution's group |
| (b) The union of the package lists of one group | Groups extend each other | A member can add a package to a distribution's group and so to every `dnf group install` of it |

**Choice:** (a). **Applied in the spec:** R-RPM-020.

### Q-RPM-41 · The grammar of a path

Status: **Decided by the development agent** on 2026-12-17 while building RPM-4 — selected from the options below; it stands until the
owner objects.

Context: a path names a file a client fetches and a directory a `.repo` file's `baseurl` names; rpm's file names hold `~` and `^`
(R-RPM-004), the distributions' trees `+` and `_`. A path is matched before anything is read (R-ARCH-028).

| Option | For | Against |
|---|---|---|
| (a) At most 16 directories and a file, at most 1,024 bytes; each segment 1 to 255 bytes of letters, digits and `._+~^-`, starting with a letter, a digit or `_`; any other path `404 rpm_not_found` (chosen) | Every file name rpm writes fits; `.` and `..`, a hidden file, a space and a percent sign never reach a handler; one rule for every class | A remote's tree with a file of another form (`.treeinfo`) needs a rule of the remote's own (RPM-6) |
| (b) Any path the platform's cleaning takes | Nothing refused | A name no client asks for reaches the item store and the metadata |

**Choice:** (a). **Applied in the spec:** R-RPM-002.

### Q-RPM-42 · A package is uploaded under rpm's file name

Status: **Decided by the development agent** on 2026-12-17 while building RPM-4 — selected from the options below; it stands until the
owner objects. It supersedes [Q-RPM-14](#q-rpm-14--a-packages-file-name-is-free-the-header-names-it).

Context: the platform decides deploy, delete and ownership on the package a path names (`Classify`), and the conformance kit holds every
target a format names to the package of its path (check 13, R-AUTHZ-005); a delete through `/files/` or the items API knows no more than
the path. With a free file name the path of `google-chrome-stable_current_x86_64.rpm` names no package, so a grant on `google-*` could not
decide on it. `rpmbuild` names every file it writes `<name>-<version>-<release>.<arch>.rpm`; Alpine's format holds its file names to the
package the same way (`apk_name_mismatch`, formats/alpine.md Q-APK-14).

| Option | For | Against |
|---|---|---|
| (a) The file name must be `<name>-<version>-<release>.<arch>.rpm` of the header; any other `422 rpm_file_name` naming the right one (chosen) | The path names its package before the body is read: deploy is decided before the upload is spooled, a delete through `/files/` or the items API is decided on the same package, and the platform's removal lock takes the name | A vendor's file (`google-chrome-stable_current_x86_64.rpm`) is renamed before its upload; the refusal names the new name |
| (b) A free file name; deploy decided after the header is read (Q-RPM-14) | Vendors' files upload as they are | A delete and an ownership check through the platform see no package; the kit refuses the format |
| (c) A free file name with the package's name kept in an item property the platform reads | Vendors' files upload as they are | A second way of naming a path's package in the platform, for one format |

**Choice:** (a). The epoch is no part of the file name, as in rpm's; `Classify` names the version `<version>-<release>`. **Applied in the
spec:** R-RPM-009.

### Q-RPM-43 · A row goes with its item; triggers mark its root

Status: **Decided by the development agent** on 2026-12-17 while building RPM-4 — selected from the options below; it stands until the
owner objects.

Context: the item store deletes the items of a purge before the format's hook runs, and the deletion of a repository deletes its items in
batches without any hook. RPM-5's build of a root starts when the root's `change_seq` rises (R-REPO-081).

| Option | For | Against |
|---|---|---|
| (a) `rpm_packages.item_id` references the item with `ON DELETE CASCADE`; triggers on `rpm_packages` raise `change_seq` of every root an insert, an update or a delete touched (chosen) | No path that removes an item leaves a row, and none forgets to mark a root; the hooks keep only what needs the format (trash, restore, the version) | The marks live in SQL, not in Go |
| (b) The hooks delete the rows and mark the roots | Everything in the format's code | A repository's deletion and a purge whose items went first leave rows and unmarked roots |

**Choice:** (a), as `apk_packages` keeps its rows with its items (Q-APK-25). They run in the pre-commit step ([Q-RPM-72130](#q-rpm-72130--the-roots-row-is-raised-in-the-commit-step)).
**Applied in the spec:** R-RPM-013.

### Q-RPM-44 · An attached document is a row of its root, read as metadata

Status: **Decided by the development agent** on 2026-12-17 while building RPM-5 — selected from the options below; it stands until the
owner objects.

Context: a root's `comps.xml`, `modules.yaml` and `updateinfo.xml` (R-RPM-011) are replaced by a new upload, are no packages, and are
read by every build of the root. The item store holds a path once per item with a version, a scan and a download count; the platform's
route matching is class-independent, so one path holds one route of every class.

| Option | For | Against |
|---|---|---|
| (a) A row of `rpm_root_files` per root and name with its bytes (at most 16 MiB), its SHA-256 and its upload time; a trigger marks the root; `GET` and `HEAD` are a `Metadata` route of every class, `PUT` an `Upload` and `DELETE` a `Delete` of the local class (chosen) | A build reads the documents in the snapshot that reads the frames; a replace is one upsert; no scan, version or download count, as R-RPM-011 says; a Bastion revalidates the document as it does `repomd.xml` | The bytes live in PostgreSQL; a document is in no backup of the item store, only in the database's |
| (b) An item at `<root>/<name>`, replaced by a new version | The item store's backup and trash can | A version, a scan and a download count R-RPM-011 rules out; a build reads blobs beside its snapshot |

**Choice:** (a). A remote's and a virtual's documents are RPM-6's and RPM-8's; until then their `GET` answers as an unbuilt root does.
**Applied in the spec:** R-RPM-011, R-RPM-014.

### Q-RPM-45 · A change of the folder depth is checked and applied in the repository's update

Status: **Decided by the development agent** on 2026-12-17 while building RPM-5 — selected from the options below; it stands until the
owner objects.

Context: `rpm.depth` is a setting of the repository document (R-RPM-002); the platform saves it in one transaction and calls the
repository hooks inside it. An upload reads the depth when it starts and commits its row later; between the two the depth can change.

| Option | For | Against |
|---|---|---|
| (a) A repository hook in the update's transaction refuses with `409 rpm_depth_conflict` (a package above the depth, two live packages of one `<NEVRA>` in a new root, an attached document), or moves every row to its new root with its `primary` entry's location rewritten and enqueues the build; an upload's commit refuses with `409 rpm_depth_conflict` when the depth it read is not the repository's (chosen) | The setting and the rows change together or not at all; no build reads a half-moved repository | The update rewrites every package's row; since Q-RPM-35380 the index job moves the rows |
| (b) A job moves the rows after the setting is saved | The update answers at once | Between the save and the job the rows lie in roots of the old depth: builds of that time publish roots nobody asked for, and a refusal comes after the setting already changed |
| (c) Refuse a change of the depth while the repository holds packages | No move at all | A repository grown at depth 0 cannot split by release and architecture without re-uploading every package |

**Choice:** (a). The attached documents are refused rather than moved, because a group file of `el10/x86_64` is not the group file of
`el10`. A change is ordered with the uploads by their commit, not by their start: an upload that commits first is checked with the other
packages, one that comes after the change is held to the new depth
([Q-ARCH-180850](../architecture.md#q-arch-180850--a-write-that-goes-by-a-setting-shares-the-settings-lock-in-its-commit-step)). **Applied in the spec:** R-RPM-002, R-RPM-009.

### Q-RPM-46 · A root that a change of the depth left is retired, then dropped

Status: **Decided by the development agent** on 2026-12-17 while building RPM-5 — selected from the options below; it stands until the
owner objects.

Context: after a change of the depth (Q-RPM-45) the old roots hold no packages; clients whose `baseurl` names them have not been changed
yet, and a client that read an old `repomd.xml` still fetches what it names.

| Option | For | Against |
|---|---|---|
| (a) The build marks the old root retired and keeps its last generation served for `rpm.metadata_keep`; then one publication removes its files and its row; the index state lists only the roots at the depth (chosen) | A client reading the old root during the change finishes; the retention of R-RPM-012 is the one rule; nothing stays for ever | The old root serves metadata of packages that moved for up to `rpm.metadata_keep` |
| (b) Remove the old roots' files in the build that publishes the new ones | Nothing stale is served | A client between `repomd.xml` and its files fails at once |
| (c) Keep the old roots until an administrator removes them | Old clients keep working | Stale metadata without an end; a second place to clean up |

**Choice:** (a). The build that removes a retired folder is enqueued by a build that succeeded: a failed one is tried again within seconds,
and its retry enqueues it. A root at the depth that has no package and no document left publishes an empty generation instead, so `dnf`
sees an empty repository rather than a `404`. **Applied in the spec:** R-RPM-002, R-RPM-012.

### Q-RPM-47 · A build publishes each root in a snapshot and a transaction of its own

Status: **Decided by the development agent** on 2026-12-17 while building RPM-5 — selected from the options below; it stands until the
owner objects.

Context: Debian's build reads every due suite in one `REPEATABLE READ` snapshot and publishes them in one transaction (R-DEB-010).
An RPM repository's roots are independent repositories for a client: each `.repo` names one root, and no file is shared between roots.

| Option | For | Against |
|---|---|---|
| (a) The build lists the due roots, then reads, renders, signs and publishes each root in a snapshot and a transaction of its own (chosen) | A snapshot is held only while one root's rows are read, never across a render or a signature; a root that fails keeps its generation and the others publish; a large root does not delay a small one's commit | Two roots of one build publish at slightly different times, which no client can see |
| (b) One snapshot and one transaction per build, as Debian's | One commit | The snapshot spans every root's read; one failing root holds every other root back |

**Choice:** (a). **Applied in the spec:** R-RPM-012.

### Q-RPM-48 · `modules.yaml` takes module translations as well

Status: **Decided by the development agent** on 2026-12-17 while building RPM-5 — selected from the options below; it stands until the
owner objects.

Context: R-RPM-011 named three kinds of module document; libmodulemd, which writes and reads `modules.yaml` for dnf, knows a fourth,
`modulemd-translations` [I], and the merge of a virtual keys it (Q-RPM-39).

| Option | For | Against |
|---|---|---|
| (a) `modulemd`, `modulemd-defaults`, `modulemd-obsoletes` and `modulemd-translations` (chosen) | A file libmodulemd writes is taken; the merge of a virtual reads every kind a local root serves | — |
| (b) The three kinds R-RPM-011 named | — | A distribution's `modules.yaml` with translations is refused |

**Choice:** (a). **Applied in the spec:** R-RPM-011.

### Q-RPM-51 · Each distinct packet of RSAHEADER, DSAHEADER and OPENPGP is one signature

Status: **Decided by the development agent** on 2026-12-17 while building RPM-10 — selected from the options below; it stands until the
owner objects.

Context: rpm 6.1 writes a format 4 package's signature into `RSAHEADER` and a format 6 package's signatures into `OPENPGP` [V-run]; the
same packet in two tags would be one signature shown twice.

| Option | For | Against |
|---|---|---|
| (a) The packets of `RSAHEADER`, `DSAHEADER` and every `OPENPGP` value decoded from base64, a packet in two tags once, at most 16 (chosen) | Every signature rpm reads, each once | A value that is no base64 is left out silently, as rpm cannot read it either |
| (b) `OPENPGP` when present, else `RSAHEADER` or `DSAHEADER` | rpm 6's own preference | A package with both shows only part of what it carries |

**Choice:** (a). **Applied in the spec:** R-RPM-030.

### Q-RPM-52 · The header-and-payload signatures of rpm before 4.14 are not read

Status: **Decided by the development agent** on 2026-12-17 while building RPM-10 — selected from the options below; it stands until the
owner objects.

Context: rpm before 4.14 wrote beside the header signature a signature of the header and the payload (`PGP` 1002, `GPG` 1005) and no
payload digest into the header; rpm 4.16 and later write neither by default. Such packages are of Enterprise Linux 7 and older, past
their end of life.

| Option | For | Against |
|---|---|---|
| (a) Only the header signatures; a header without a payload digest is `unsupported`, `version_unsupported` (chosen) | One content form for every signature; nothing is passed by a signature that does not cover the payload | A gate refuses the packages of Enterprise Linux 7 and older ([H-4114](../../security/artifact-signatures.md#h-4114--an-rpm-package-of-rpm-before-414-has-no-signature-quader-verifies)) |
| (b) Also `PGP` and `GPG`, with a second content form over the header and the payload | Old packages pass a gate | A second locator for packages past their end of life; each such package shows an `unsupported` header signature beside it |

**Choice:** (a). **Applied in the spec:** R-RPM-030.

### Q-RPM-53 · `rpm.signatureKey` names the fingerprints the signatures claim

Status: **Decided by the development agent** on 2026-12-17 while building RPM-10 — selected from the options below; it stands until the
owner objects.

Context: the property `rpm.signatureKey` stands in R-RPM-001's table and was not written before RPM-10. The upload reads the signature
header anyway; the verdict comes later from the worker.

| Option | For | Against |
|---|---|---|
| (a) The issuer fingerprints of the header signatures, lower-case hex as `rpm -K` prints them, joined by commas, set at the upload (chosen) | A search and a rule find a vendor's packages by its key at once; the value `rpm -K` shows | A claim, not a verdict ([H-4115](../../security/artifact-signatures.md#h-4115--rpmsignaturekey-names-the-key-a-package-claims-not-the-key-that-verified-it)) |
| (b) Only the keys whose signature is valid, written by the check | A verdict | A property the worker rewrites; a key added later changes it |
| (c) No property | Nothing claimed | The table's property stays unwritten |

**Choice:** (a). **Applied in the spec:** R-RPM-001's table, R-RPM-030.

### Q-RPM-54 · A dot file of a tree is a file of the route "any other path"

Status: **Decided by the development agent** on 2026-12-17 while building RPM-6 — selected from the options below; it stands until the
owner objects.

Context: R-RPM-014 lets a remote pass `.treeinfo` and the other files of a tree, but the grammar of Q-RPM-41 starts every segment with a
letter, a digit or `_`, so `.treeinfo` was no path.

| Option | For | Against |
|---|---|---|
| (a) A last segment of a dot and a valid segment, not ending in `.rpm`, not below `repodata/` or `members/`, is any other file (chosen) | Installers read `.treeinfo` and `.discinfo` [I]; no directory and no generated path can be hidden | A local repository answers `404` for them as for any other unknown file; a remote serves two of them, and a key file (Q-RPM-680) |
| (b) Allow a leading dot in every segment | One rule | Hidden directories and `repodata/.x` become paths; `..` needs its own refusal |
| (c) Keep the grammar | Nothing changes | A remote cannot serve the file an installer reads first |

**Choice:** (a). **Applied in the spec:** R-RPM-002, R-RPM-014.

### Q-RPM-55 · A root's snapshot is a row of the remote's own table, served from it

Status: **Decided by the development agent** on 2026-12-17 while building RPM-6 — selected from the options below; it stands until the
owner objects.

Context: R-RPM-016 asks for `repomd.xml` and its `.asc` as one snapshot, and R-RPM-017 for a refused pair that never replaces a verified
one. The remote engine keeps each file as a document of its own, refreshed on its own.

| Option | For | Against |
|---|---|---|
| (a) Both files fetched through the engine, verified, and stored together in `rpm_remote_roots` with their SHA-256, the keys' SHA-256 and the signer; the row is what is served; `upstream_repository_purge` deletes it (chosen) | A client never gets a `repomd.xml` with another root's signature; a refused pair leaves the stored one served; the parse and the digests read the same bytes | Both files of every root a remote served are stored twice, as documents and in the row (a few KB each) |
| (b) Serve the engine's documents and check the signature on each refresh | No table | The two documents refresh apart and can pair a new file with an old signature; nothing keeps the last verified pair |
| (c) Write the remote's roots into `rpm_roots` | One table of roots | That table is a local's builds and generations; a remote has neither |

**Choice:** (a). **Applied in the spec:** R-RPM-016, R-RPM-017.

### Q-RPM-56 · A refused signature is `rpm_upstream_signature_invalid`, a refused digest `upstream_integrity_mismatch`

Status: **Decided by the development agent** on 2026-12-17 while building RPM-6 — selected from the options below; it stands until the
owner objects.

Context: R-RPM-016 and R-RPM-017 named the codes `upstream_digest_mismatch` and `upstream_signature_invalid`, which the catalogue of
codes does not hold.

| Option | For | Against |
|---|---|---|
| (a) The platform's `upstream_integrity_mismatch` for a digest, as every format's remote answers it, and a format code `rpm_upstream_signature_invalid` beside Debian's and Alpine's (chosen) | A client and a dashboard see the digest check of every format as one code; the signature code says which setting to change | Three formats with three codes for one kind of refusal |
| (b) The codes as the spec named them, new in the catalogue | Short names | A second code for the platform's digest check; a platform code for one format's setting |

**Choice:** (a). **Applied in the spec:** R-RPM-016, R-RPM-017.

### Q-RPM-57 · The parse fetches `primary` through the remote and changes a root's rows in one transaction

Status: **Decided by the development agent** on 2026-12-17 while building RPM-6 — selected from the options below; it stands until the
owner objects.

Context: Q-RPM-21 decided the job; how it reads the file, what a half-written root is and what happens to a package stored before its row
were open.

| Option | For | Against |
|---|---|---|
| (a) `primary` through the remote engine as an artifact (held to its name and the snapshot, cached), the rows replaced in one transaction that fails when the snapshot changed meanwhile, then every stored package whose SHA-256 the new rows contradict removed (chosen) | A reader sees the rows of one `repomd.xml` or of the one before; a wrong package stored before its row goes at the next parse | A root of 77,664 packages holds one transaction for its rows [I]; a package of a SHA-1 or SHA-512 row is not checked after the fact (H-4120) |
| (b) A plain HTTP fetch outside the engine | Simpler | A second path to the upstream without the engine's policy, proxy, circuit and cache |
| (c) Rows written in batches of their own transactions | Short transactions | A reader sees half a root |

**Choice:** (a). **Applied in the spec:** R-RPM-016.

### Q-RPM-58 · The shadowing lookup reads the roots a virtual's `rpm.paths` names

Status: **Decided by the development agent** on 2026-12-17 while building RPM-6 — selected from the options below; it stands until the
owner objects.

Context: R-REPO-048 asks a remote member whether it serves a name; an RPM remote's tree has roots of every release and architecture, and
only the virtual's `rpm.paths` says which of them it serves (R-RPM-019).

| Option | For | Against |
|---|---|---|
| (a) The rows of the roots `rpm.paths` names; no paths, no name served; a root not parsed or not stored answers "not known" and makes the job fetch and parse it (chosen) | A name of a release the virtual does not serve does not shadow a local's package; the lookup reads rows, never the upstream | Until the job ran the check says "not known"; a path the upstream lacks is recorded as lacking it (Q-RPM-70) |
| (b) The rows of every root the remote holds | No setting read | A name in any release shadows a local package of a release the virtual never serves |
| (c) Fetch and parse on the lookup's path | Answers at once | A request waits for a parse of 16 MB |

**Choice:** (a). **Revised on 2026-12-31** by
[Q-REPO-192010](../repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served): names
parsed before decide until the parse of a renewed release ended. **Applied in the spec:** R-RPM-018.

### Q-RPM-59 · A cached package is a version: the `<EVR>` of its row, else of its file name

Status: **Decided by the development agent** on 2026-12-17 while building RPM-6 — selected from the options below; it stands until the
owner objects. **Amended** on 2026-12-26: a file no row names is named by its header before its file name ([Q-RPM-20090](#q-rpm-20090--a-cached-package-no-row-names-is-identified-by-its-header)).

Context: R-API-081 lists what a remote cached as versions of packages; an RPM file's name is a convention, its row is what the upstream
says.

| Option | For | Against |
|---|---|---|
| (a) The name and `<EVR>` of the row at the path, else what the file name says; a file neither names is stored without a version; the version goes with its last file (chosen) | The list shows what dnf installs; no header is read on the client's path | A package fetched before its row is named by its file name |
| (b) Read the package's header at the fill | Exact | A read of every fill on the client's path |
| (c) No versions for a remote | Nothing to keep | A remote lists nothing it cached |

**Choice:** (a). **Applied in the spec:** R-RPM-016.

### Q-RPM-60 · The catalogue is the parsed rows; its search hint is RPM's own

Status: **Decided by the development agent** on 2026-12-17 while building RPM-6, **revised** the same day while building RPM-11 —
selected from the options below; it stands until the owner objects. Built: `SearchHintRpmIndex` of
[catalogue.go](../../../internal/mirror/discover/catalogue.go), the API's enum, `upstream-words.ts`.

Context: R-CUR-007 lets a remote list and search its upstream; R-RPM-016 says the rows are the catalogue. The screen's hint is a value of
a closed list in the API.

| Option | For | Against |
|---|---|---|
| (a) Names and versions from the rows of every root held, the newest `<EVR>` first; the hint `condaIndex`, "a word of a package's name, over the indexes Quader read" | No change to the API's list and the screens' words; the sentence is true of RPM | The hint's example names a Conda package |
| (b) The same rows; a hint `rpmIndex` of its own, with an RPM package as its example (chosen with RPM-11) | An example dnf users know | A change of the API, the generated client and the translations for one sentence |

**Choice:** (b), as RPM-11 changes the API and the translations anyway. **Applied in the spec:** R-RPM-016,
[remote-curation.md](../remote-curation.md) R-CUR-007's hints.

### Q-RPM-61 · The presets carry their distributions' release keys, embedded and pinned

Status: **Decided by the development agent** on 2026-12-17 while building RPM-7 — selected from the options below; it stands until the
owner objects. Built: the leaf [keys](../../../internal/formats/rpm/keys/keys.go), `keySettings` of
[presets.go](../../../internal/formats/rpm/presets.go). Tests: `TestR_RPM_017_TheKeysOfThePresets`, `TestR_RPM_018_ThePresets`.

Context: a remote with `rpm.upstreamKeys` stores only metadata they verify (R-RPM-017); a preset without them trusts TLS alone. Each
distribution publishes its keys at its own address and lists their fingerprints on a second page ([rpm.md](../../developer/rpm.md#the-presets-keys)).

| Option | For | Against |
|---|---|---|
| (a) The keys of the releases a preset serves, embedded as published, each fingerprint pinned by a test that fails 90 days before an expiry (chosen) | As Debian's and Alpine's presets (Q-REPO-379); nothing fetched at run time; a key change is visible in a diff | A new release's key is a release of Quader |
| (b) Fetch the key file from the distribution at the remote's creation | New keys without a release | A key from the same host as the metadata vouches for nothing the TLS did not |
| (c) No keys | Nothing to keep | Every preset trusts TLS alone |

**Choice:** (a). AlmaLinux's file for release 8 holds an expired key beside the current one; the leaf holds the current one alone, which
signs every root of release 8 today [V-live]. CentOS Stream's file is the one with SHA-256 self-signatures, which CentOS Stream 10
ships. **Applied in the spec:** R-RPM-017, R-RPM-018; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062's rows.

### Q-RPM-62 · openSUSE's preset names the host that serves every file itself

Status: **Decided by the development agent** on 2026-12-17 while building RPM-7 — selected from the options below; it stands until the
owner objects. Built: [presets.go](../../../internal/formats/rpm/presets.go). Tests: `TestR_RPM_018_ThePresets`.

Context: `download.opensuse.org` answers `repomd.xml` itself and redirects every other file, a metadata file and a package alike, to a
mirror near the asker (MirrorCache); a remote follows a redirect only to its URL's host and its `extraHosts` (R-REPO-033).
`downloadcontentcdn.opensuse.org` answers every file with `200`, the same `repomd.xml` as `download.opensuse.org` [V-live, 2026-12-17].

| Option | For | Against |
|---|---|---|
| (a) The URL `https://downloadcontentcdn.opensuse.org/`, no further host (chosen) | Every file from one host and one tree, as Q-RPM-22 asks of every preset | Not the address openSUSE's documentation names |
| (b) `download.opensuse.org` with `downloadcontentcdn.opensuse.org` as a further host, as planned | The documented address | Every redirect to a mirror is refused: from Germany every file but `repomd.xml` |
| (c) `download.opensuse.org` and any host as a further host | Mirrors near the installation | Files from hosts nobody chose; one root's files from different mirrors |

**Choice:** (a). **Applied in the spec:** R-RPM-018; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062's row.

### Q-RPM-63 · The connection test reads repomd.xml and its signature in the stage Signature

Status: **Decided by the development agent** on 2026-12-17 while building RPM-7 — selected from the options below; it stands until the
owner objects. Built: [remote_probe.go](../../../internal/formats/rpm/remote_probe.go); the words of the hints, the reasons and the
facts `dataFiles` and `upstreamKeys` in [connection-test-words.ts](../../../web/src/app/shared/ui/connection-test-words.ts), and the
download sentence of `rpm_upstream_signature_invalid` (the class integrity, [failure.go](../../../internal/proxy/failure.go)) in
[download-words.ts](../../../web/src/app/features/repositories/downloads/download-words.ts), each with its German unit. Tests:
`TestR_RPM_018_TheConnectionTestsStages`, integration `rpmremote`, `download-words.spec.ts`.

Context: R-RPM-018 asked the test to say how many files `repomd.xml` lists and whether `repomd.xml.asc` verifies, and the hint to accept a
root with a sentence. A hint fails the stage Format ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-024), so it cannot
accept anything; a verifier is handed only the probe's answer.

| Option | For | Against |
|---|---|---|
| (a) The verifier reads the whole `repomd.xml` and the `.asc` the stage asks beside it ([architecture.md](../architecture.md) Q-ARCH-1339), with the check of the remote's snapshot; hints only for a web page and for a URL that is no root (chosen) | The test passes exactly where the remote's first `repomd.xml` would be stored; a refusal shows the request of the signature | A tree's top that is no preset has no root the test knows; since Q-RPM-27630 the test takes a folder of it |
| (b) A stage of the format's own that reads the signature without the platform | No contract change | A format's code would send the test's requests |
| (c) The probe asks the `.asc` alone | No second request | A verdict without the data it signs |

**Choice:** (a). Without keys the stage passes and says so, as an apk remote's test does (Q-REPO-659); since 2026-12-18 only where the
upstream signs nothing Quader verifies (Q-RPM-94). The key that verified is named by
its user ID, not its fingerprint, which the render check `hash-primary` refused as the first name of a thing on the screen (R-UI-283); the
fingerprint stands in a refusal's sentence, under **Technical details**. **Applied in the spec:** R-RPM-018.

### Q-RPM-64 · A metadata file named by its SHA-512 is held to its name

Status: **Decided by the development agent** on 2026-12-17 while building RPM-7 — selected from the options below; it stands until the
owner objects. Built: `hashedName` of [paths.go](../../../internal/formats/rpm/paths.go), `BeforeArtifact` of
[remote.go](../../../internal/formats/rpm/remote.go). Tests: `TestR_RPM_016_TheSnapshotAndTheDigests`.

Context: openSUSE names its metadata files by their SHA-512, 128 hex digits [V-live: Tumbleweed and Leap 16.0]; RPM-6 took a hashed name
to be 64. A file with another name is a document of the period, bounded at 16 MiB, and Tumbleweed's `primary` is 17,490,452 bytes,
Leap 16.0's 19,123,505 [V-live], so a remote of the preset `opensuse` could not read them.

| Option | For | Against |
|---|---|---|
| (a) A name of 64 or 128 hex digits is a hashed name, held to its SHA-256 or SHA-512 (chosen) | openSUSE's trees are served as every other; the engine verifies both digests | None found |
| (b) Raise the bound of a document | No change of the grammar | The files would be documents refetched every period and held to nothing but the snapshot |

**Choice:** (a). **Applied in the spec:** R-RPM-016.

### Q-RPM-65 · openSUSE's preset carries no keys while Quader reads no version 3 signature

Status: **Superseded by [Q-RPM-89](#q-rpm-89--quader-reads-version-3-signatures-and-opensuses-preset-carries-its-key)** on 2026-12-18:
`internal/openpgp` reads version 3 signatures, option (b) below, and the preset carries openSUSE's key. The decision as it stood follows.

Context: openSUSE signs `repomd.xml` of Tumbleweed, Leap 16.0 and Leap 15.6 with a version 3 signature (RSA, SHA-512) of the openSUSE
Project Signing Key `AD48 5664 E901 B867 051A B15F 35A2 F86E 29B7 00A4` [V-live]; `internal/openpgp` reads versions 4 and 6 and finds no
signature in it. The key itself was checked (the [developer page](../../developer/rpm.md#the-presets-keys)).

| Option | For | Against |
|---|---|---|
| (a) No keys; the remote trusts TLS until `internal/openpgp` verifies version 3 signatures (chosen) | The preset works; zypper still checks the signature with its own keys | Quader's rows and advisories of an openSUSE remote rest on TLS |
| (b) Verify version 3 signatures in `internal/openpgp` | The preset gets its keys | A change of the shared verifier, which RFC 9580 lets refuse version 3, beyond this package |
| (c) The key anyway | Nothing to build | Every root refused: the preset would be broken |

**Choice:** (a). **Applied in the spec:** R-RPM-017, R-RPM-018.

### Q-RPM-66 · A member path lies below its root

Status: **Decided by the development agent** on 2026-12-17 while building RPM-8 — selected from the options below; it stands until the
owner objects. Built: `memberAt` of [paths.go](../../../internal/formats/rpm/paths.go), `Relocate` of
[upstream.go](../../../internal/formats/rpm/repodata/upstream.go), `handleMember` of
[handlers_virtual.go](../../../internal/formats/rpm/handlers_virtual.go). Tests: `TestR_RPM_019_AMergedFileIsTheMembersElements`, the
kinds of `paths_test.go`, integration `rpmvirtual`.

Context: R-RPM-019 wrote the member path as `members/<memberKey>/<root>/<href>` at the repository's top. dnf and zypper resolve a
`location href` of `primary` against the root's `baseurl`, so a relative `href` can only name a path below the root; reaching the top
would need `..`, which R-RPM-016 refuses in an upstream's `primary` and clients treat differently, or an absolute URL.

| Option | For | Against |
|---|---|---|
| (a) `<root>/members/<member tag>/<href>`, the `href` `members/<member tag>/<href>` (chosen; the tag is `formats.MemberTag`, [Q-EP-44290](../endpoints.md#q-ep-44290--an-answer-names-a-member-of-a-virtual-repository-by-a-tag-of-its-row-id)) | A relative `href` every client resolves; the root stays in the path the client already uses; the element's other bytes stay the member's | A file below a folder `members/<16 hex digits>/` is a member path and no package path, so a local cannot hold one there; every other `members/` folder is a folder like any |
| (b) The spec's path at the top, with an absolute `href` or an `xml:base` | Matches the earlier text | The merged `primary` would carry the host the build guessed, not the one each client uses; a Bastion and a second host name would break it |
| (c) An `xml:base` of each member's own URL | No member route | It sends clients past the virtual: its patterns, claims and gate would not apply |

**Choice:** (a). **Applied in the spec:** R-RPM-014, R-RPM-019.

### Q-RPM-67 · The merged metadata need read on every member

Status: **Decided by the development agent** on 2026-12-17 while building RPM-8 — selected from the options below; it stands until the
owner objects. Built: `virtualGate` of [handlers_virtual.go](../../../internal/formats/rpm/handlers_virtual.go), the code
`rpm_members_unreadable`. Tests: integration `rpmvirtual`.

Context: a virtual's `repomd.xml` and the files it names list the packages of every member, built once for every caller and signed. A
caller without read on a member would learn its package names and versions from them.

| Option | For | Against |
|---|---|---|
| (a) Reading them needs read without package restriction on every active member, else `403` `rpm_members_unreadable`, as Debian's Q-DEB-19 (chosen) | One build for all callers; nothing listed that the caller may not read; the same rule in both formats | A caller with read on some members reads no merged metadata |
| (b) A merge per set of readable members | Every caller gets an index | One build and one signature per permission set; the cost grows with the callers |
| (c) Filter the files when serving | One build | A filtered file no longer matches the checksums of the signed `repomd.xml` |

**Choice:** (a). **Applied in the spec:** R-RPM-019.

### Q-RPM-68 · A virtual's root records the inputs of its merge; an unchanged check publishes nothing

Status: **Decided by the development agent** on 2026-12-17 while building RPM-8 — selected from the options below; it stands until the
owner objects. Built: `inputs` and `root` of [virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go), the columns
`rpm_roots.inputs` and `checked_at` (migration `00306_rpm_virtual.sql`), `RpmVirtualsDue` of the queries, the task `rpm-index-refresh`.
Tests: integration `rpmvirtual`.

Context: R-RPM-021 looks at a remote member's metadata every `rpm.virtual_index_interval`. A build that published a new generation each
time would give every client a new `repomd.xml` and new files every minute, and keep `rpm.metadata_keep` of generations no one needs.

| Option | For | Against |
|---|---|---|
| (a) A root records a fingerprint of what its merge read (the configuration, the claims, the keys, each member's `repomd.xml`); a build with the same fingerprint records the check in `checked_at` and publishes nothing; the task enqueues a virtual whose last build or check is older than the interval (chosen) | A client downloads only what changed; a check costs one `repomd.xml` per member | An input the fingerprint does not name waits for the next change of one it names, so each new input of the merge must join it |
| (b) Publish on every check | No state | Every client downloads the root each interval |
| (c) Merge every time and compare the output | Exact | The full merge's cost every interval, for nothing in most |

**Choice:** (a). **Applied in the spec:** R-RPM-021. What the column holds beside the fingerprint is
[Q-RPM-204](#q-rpm-204--a-virtuals-root-also-records-the-generations-it-merged).

### Q-RPM-69 · A write to a virtual is the dispatcher's redirect to its deploy target

Status: **Decided by the development agent** on 2026-12-17 while building RPM-8 — selected from the options below; it stands until the
owner objects. Built: the routes `rpm.package.put`, `rpm.document.put` and their deletes serve the class local alone
([routes.go](../../../internal/formats/rpm/routes.go)). Tests: integration `rpmvirtual`.

| Option | For | Against |
|---|---|---|
| (a) The write routes serve local alone; the dispatcher sends a write to a virtual to its deploy target, `405` without one (R-REPO-021), as Debian's (chosen) | The platform's one redirect, its authorization of the target and its `405` | None found |
| (b) The format's handler forwards | — | A second path to keep equal to the platform's |

**Choice:** (a). **Applied in the spec:** R-RPM-014, R-RPM-022.

### Q-RPM-70 · A root the upstream lacks is recorded for the remote's period of a missing file

Status: **Decided by the development agent** on 2026-12-17 while building RPM-8 — selected from the options below; it stands until the
owner objects. Closes the gap of Q-RPM-58, option (a): a path of `rpm.paths` the upstream lacks left the shadowing check undetermined.
Built: the table `rpm_remote_absent_roots` (migration `00306_rpm_virtual.sql`, transient: a restore drops it and the next lookup asks
again), `MarkRemoteRootAbsent` of [remote.go](../../../internal/formatdata/rpm/remote.go), the parse job and the virtual's build that
record a `404`, `RpmRemoteRootsParsed` that counts the root as parsed. Tests: integration `rpmvirtual`, the subtest "a path of
rpm.paths the upstream lacks settles the shadowing check once".

Context: the root was never parsed, so the lookup answered "not known" for every name and asked for the parse again at each lookup; a
first publish of a name through the virtual, by a caller who may not shadow, waited for a confirmation it could not get.

| Option | For | Against |
|---|---|---|
| (a) A `404` for the root's `repomd.xml` is recorded with the time of its next check, `remote.cache.notFoundTtlSeconds` and at least 60 s; the lookup counts the root as serving nothing until then; a snapshot stored later removes the record; the virtual publishes the root empty (chosen) | The check decides; the upstream is asked once per period, not per lookup; a root that appears later is found within the period | One more table |
| (b) Count a root known at its first `404` without a record | No table | Every lookup asks the upstream again |
| (c) Refuse a path of `rpm.paths` the upstream lacks when the virtual is saved | Nothing to record | The upstream's state at save time; a path that appears or vanishes later is the same gap |

**Choice:** (a). **Applied in the spec:** R-RPM-018, R-RPM-019.

**Extended on 2026-12-29** by [Q-REPO-85600](../repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now):
the record is of the address that answered `404`; another `remote.url` deletes it.

**Extended on 2026-12-31** by [Q-REPO-192010](../repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served):
the record counts only where no invalidation of the remote's missing files is newer, such as that of a change of the credential or the
headers.

**Extended on 2027-01-01** by [Q-REPO-206350](../repositories-and-proxy.md#q-repo-206350--a-suite-or-a-root-recorded-as-missing-carries-the-time-its-404-was-asked):
the record carries the time the upstream was asked, and its period counts from it.

### Q-RPM-71 · Any other path of a virtual is its first member's document

Status: **Decided by the development agent** on 2026-12-17 while building RPM-8 — selected from the options below; it stands until the
owner objects. Built: `serveVirtualFile` of [handlers_virtual.go](../../../internal/formats/rpm/handlers_virtual.go), `LocalDocument` of
[class_virtual.go](../../../internal/formats/rpm/class_virtual.go).

Context: a tree's other files (`.treeinfo`, a key file at its top) and a root's attached documents have no checksum a client knows
beforehand, so they cannot be served as an artifact of a member.

| Option | For | Against |
|---|---|---|
| (a) The resolver's first match over the members' documents: a local member's attached document, a remote member's file of its period (chosen) | The platform's resolution, the members' order and rules | A file a remote does not serve (Q-RPM-680) is a `404` here too |
| (b) Stream it as an artifact | No bound | An artifact needs a digest; none is known for these files |

**Choice:** (a). **Applied in the spec:** R-RPM-014.

### Q-RPM-72 · The setup names the folder the reader picks among the repository's

Status: **Decided by the development agent** on 2026-12-17 while building RPM-11 — selected from the options below; it stands until the
owner objects. Built: `SetupFacts` of [setup.go](../../../internal/formats/rpm/setup.go), the contract's `SetupFacter`
([architecture.md](../architecture.md) Q-ARCH-1346), the field of the setup page ([api-and-ui.md](../api-and-ui.md) Q-UI-2359).

Context: a client reads a root, not a repository (R-RPM-002). A repository of a depth has many; a remote's preset has its own; the
snippet's `baseurl` names one.

| Option | For | Against |
|---|---|---|
| (a) The API takes the folder (`root`); the format offers the repository's folders: its index's units, a virtual's `rpm.paths`, a preset's roots with dnf's variables; the one published last first (chosen) | One `.repo` per folder, copied as it is; the screen offers what exists | A new optional interface of the contract |
| (b) One snippet per folder | No new parameter | A repository of 40 roots shows 40 snippets |
| (c) `<folder>` in the snippet, edited by hand | Nothing to build | The plain user edits a URL; a typo fails late |

**Choice:** (a). **Applied in the spec:** R-RPM-025.

### Q-RPM-73 · The screen's upload sends the package to the protocol's route

Status: **Decided by the development agent** on 2026-12-17 while building RPM-11 — selected from the options below; it stands until the
owner objects. Built: `ScreenPublish` of [upload.go](../../../internal/formats/rpm/upload.go), `HttpRpmApi` of
[rpm-api.ts](../../../web/src/app/api/rpm-api.ts), [rpm-upload-dialog.ts](../../../web/src/app/features/repositories/content/rpm-upload-dialog.ts).

Context: an RPM's folder is its path (R-RPM-009); the screen's upload of other formats asks an upload token for the format's address.

| Option | For | Against |
|---|---|---|
| (a) The upload token's address is the protocol's base; the dialog appends the folder and the file's name and sends a `PUT` there (chosen) | Every check of R-RPM-009 runs as for `curl`; nothing new on the server | The answer is the route's line of text, which the client turns into a problem |
| (b) A route of the API for the upload | An answer in JSON | A second way into the same publish, to keep equal |

**Choice:** (a). The dialog checks the folder's shape and depth before a byte is sent; the server checks them again.
**Applied in the spec:** R-RPM-026.

### Q-RPM-74 · A version is described by its first binary package

Status: **Decided by the development agent** on 2026-12-17 while building RPM-11 — selected from the options below; it stands until the
owner objects. Built: `Describe` of [view.go](../../../internal/formats/rpm/view.go), `Store.Describe` and the query `RpmDescribe`,
[repodata/describe.go](../../../internal/formats/rpm/repodata/describe.go).

Context: a version (`<EVR>`) is a package per architecture and folder, and a source package; their headers agree on all but the
architecture, the sizes and each one's dependencies.

| Option | For | Against |
|---|---|---|
| (a) The facts of the first binary package by architecture, its requirements and provides named with that architecture; the five newest changelog entries; read from the stored entries of primary and other, no file opened (chosen) | One read of rows already stored; the reader sees which architecture the dependencies are of | A requirement or a field that differs between architectures shows the first's |
| (b) A table per architecture, each with all its facts | Every fact of every file | One description repeated per architecture; the paths are the tab Files' already |

**Choice:** (a), for a remote's version too, whose entries a job writes (Q-RPM-43190). The requirements are facts, not the platform's
dependencies: a requirement names a capability (a library, a file, a provide), not a package. **Applied in the spec:** R-RPM-026, R-RPM-028.

### Q-RPM-75 · The key panel shows the command that fetches the key file again

Status: **Decided by the development agent** on 2026-12-17 while building RPM-11 — selected from the options below; it stands until the
owner objects. Built: `keyRefetchCommand` of [repository-signing-keys.ts](../../../web/src/app/features/repositories/repository-signing-keys.ts).

Context: an announced next key reaches a client only when it fetches the key file again (Q-RPM-9).

| Option | For | Against |
|---|---|---|
| (a) While a next key is announced, the panel shows the setup's fetch of the key file and zypper's `rpm --import` (chosen) | The step to pass on stands where the key is announced | Two lines more on the panel |
| (b) A sentence that points at the setup page | Shorter | The reader looks for one line in a long snippet |

**Choice:** (a). **Applied in the spec:** R-RPM-008.

### Q-RPM-76 · The repository's roots stand in its index panel; its packages are one list

Status: **Decided by the development agent** on 2026-12-17 while building RPM-11 — selected from the options below; it stands until the
owner objects. Built: the words of [repository-index-state.ts](../../../web/src/app/features/repositories/repository-index-state.ts)
(`Folder`, "Folders of this repository"); the version's tab Files names each file's path.

Context: R-RPM-026 had the repository show its roots, each with its packages. A package of one `<EVR>` usually lies in several roots (one
per release and architecture), and the platform's repository page lists packages by name for every format.

| Option | For | Against |
|---|---|---|
| (a) The package list stays one list by name; the roots stand in the index panel with their state, and a version's files name their roots (chosen) | No screen of RPM's own; the panel already lists every root; a package is found once | Which packages one root holds is not one list |
| (b) A tab of roots, each with its packages | The packages of one root at a glance | A list no other format has; a package repeated in every root it lies in |

**Choice:** (a). **Applied in the spec:** R-RPM-026.

### Q-RPM-78 · zypper's snippet makes the folder of the key file

Status: **Decided by the development agent** on 2026-12-18 while building RPM-12 — selected from the options below; it stands until the
owner objects. Built: `zypperConfigure` of [setup.go](../../../internal/formats/rpm/setup.go).

Context: the snippet fetched the key into `/etc/pki/rpm-gpg/`, which openSUSE Leap 16 lacks [V-run]: `curl -o` failed, `rpm --import`
found no file, and zypper then refused the repository's `repomd.xml.asc` as signed by a key it was asked to trust (e2e `rpm`, first run).

| Option | For | Against |
|---|---|---|
| (a) `sudo install -d -m 0755 /etc/pki/rpm-gpg` before the fetch (chosen) | One line; the key lies where dnf's lies, so the key panel's command of Q-RPM-75 fits both | A folder of the RHEL family on openSUSE |
| (b) `curl --create-dirs` | No line more | curl makes the folder `0750`, and dnf's snippet would carry a flag it never needs |
| (c) Another place on openSUSE (`/etc/zypp/`) | openSUSE's own tree | Two key paths, two refetch commands on the key panel |

**Choice:** (a). **Applied in the spec:** R-RPM-025.

### Q-RPM-79 · zypper checks a remote's metadata without upstream keys only where the distribution signs them

Status: **Decided by the development agent** on 2026-12-18 while building RPM-12 — selected from the options below; it stands until the
owner objects. Built: `zypperConfigure` and the fact `signedMetadata` of `SetupFacts` in [setup.go](../../../internal/formats/rpm/setup.go).

Context: the remote's zypper snippet wrote `repo_gpgcheck=1` whatever the upstream. Through Quader with `--non-interactive`, zypper refuses
a `repomd.xml` without `.asc` and one signed by a key rpm's database lacks; with `repo_gpgcheck=0` and `pkg_gpgcheck=1` it reads the
metadata and still refuses an unsigned package; dnf 4.20 and dnf5 behave alike under dnf's `repo_gpgcheck=0` [V-run]. Fedora and EPEL sign
no metadata; openSUSE signs its metadata with the key every openSUSE machine has in rpm's database [I], and its remote held no keys
(Q-RPM-65). Since Q-RPM-89 the preset carries the key, and the rule serves a remote of the preset whose keys were removed.

| Option | For | Against |
|---|---|---|
| (a) `repo_gpgcheck=1` for the preset `opensuse`, `0` for every other remote without keys; `pkg_gpgcheck=1` always (chosen) | Each snippet works as written; openSUSE's metadata stay checked on the client, the only check they have | A fact more in the setup |
| (b) `repo_gpgcheck=0` for every remote without keys, as dnf's | One rule for both clients | openSUSE's signed metadata checked by nobody |
| (c) `repo_gpgcheck=1` everywhere, as before | The strictest | zypper refuses every remote of Fedora, EPEL and of an upstream whose key the machine lacks |

**Choice:** (a). **Applied in the spec:** R-RPM-025.

### Q-RPM-82 · A version's line is its epoch; its numbers are those of its version

Status: **Decided by the development agent** on 2026-12-18 while building RPM-9 — selected from the options below; it stands until the
owner objects. Built: `VersionLine` of [cleanup.go](../../../internal/formats/rpm/cleanup.go).

Context: a cleanup rule that keeps the newest versions per line (R-STOR-038) asks the format for a version's line and its numbers. An
`<EVR>` is `[epoch:]version-release`; a packager raises the epoch when the version goes backwards, and the release counts builds of one
version (`3.el9`, `3.el9_4`).

| Option | For | Against |
|---|---|---|
| (a) The line is the epoch (`""` for none or 0), the numbers are the leading numbers of the version's first three dot parts (chosen) | Versions of one epoch compare as their numbers; an epoch raised for a version that went backwards starts a line of its own, as rpm orders it | A version with a letter in its first part (`r1234`) has no line and is kept by count alone |
| (b) No line: the kit's `NoVersionLine` | Nothing to get wrong | The cleanup's per-line rules are not offered for a format whose versions are numbers |
| (c) The release joins the numbers | A rebuild counts as a step | A rule "keep 2 per minor" would keep two rebuilds of one version |

**Choice:** (a). **Applied in the spec:** R-RPM-028.

### Q-RPM-83 · A miss reads the version's `<EVR>` from the remote's parsed rows

Status: **Decided by the development agent** on 2026-12-18 while building RPM-9 — selected from the options below; it stands until the
owner objects. Built: `rpmKeys.Miss` of [keys_rpm.go](../../../internal/vuln/evaluate/keys_rpm.go), the queries of
[vuln_rpm.sql](../../../internal/meta/postgres/queries/vuln_rpm.sql). For a version no row lists, "no key" is superseded by
[Q-RPM-9830](#q-rpm-9830--an-rpm-no-row-names-is-compared-by-the-version-of-its-file-name-before-its-fetch).

Context: before a remote fetches a package, the rule of the download is applied to its version (R-VULN-015). The file name
`<name>-<version>-<release>.<arch>.rpm` carries no epoch, but a Rocky Linux record names its fixed versions with it
(`0:5.14.0-…`), and a package of epoch 1 compares above every version of epoch 0.

| Option | For | Against |
|---|---|---|
| (a) The `<EVR>`s of the name the remote's parsed rows list for that version, the epoch included; none listed: no key (chosen) | The version is compared as the fill will store it; the rows are already in the database | A version the rows do not list is not checked before its fetch |
| (b) The file's version with epoch 0 | No read | A package of epoch 1 is matched as if it were older and blocked by an advisory fixed long before |
| (c) Read the header of the file before the check | Exact | The check exists to avoid the fetch |

**Choice:** (a), as Debian's miss reads its rows (Q-DEB-149). A miss of openSUSE is compared without the epoch, in the release of its path
([Q-RPM-13850](#q-rpm-13850--an-opensuse-version-is-compared-without-its-epoch)). **Applied in the spec:** R-RPM-027.

### Q-RPM-84 · Both ecosystems are imported; Rocky Linux's records are attributed under CC-BY 4.0

Status: **Decided by the development agent** on 2026-12-18 while building RPM-9 — selected from the options below; it stands until the
owner objects. Built: the sources of [source.go](../../../internal/vuln/advisory/source.go).

Context: R-VULN-003 imports an ecosystem only when its records may be redistributed. AlmaLinux's OSV database is MIT [V-live]. Rocky
Linux's records state `"license": "CC-BY-4.0"` in `database_specific`, osv.dev's list of data sources names the source as BSD, and
rockylinux.org's licensing page names BSD-3-Clause [V-live 2026-12-18]; none restricts commercial use. The archives are 6.7 MB (Rocky
Linux) and 8.0 MB (AlmaLinux) [V-live].

| Option | For | Against |
|---|---|---|
| (a) Import both; attribute Rocky Linux's records under CC-BY 4.0 with the link to its errata, AlmaLinux's under MIT (chosen) | The stricter of the two licences a Rocky record names is met; the attribution is the one the records themselves state | The source's name and licence differ from osv.dev's list |
| (b) Import AlmaLinux alone | One licence to read | A Rocky Linux remote, the plan's first case, gets no findings |

**Choice:** (a). **Applied in the spec:** R-RPM-027, R-VULN-003.

### Q-RPM-80 · The publish snippet's example file is named for the folder it goes to

Status: **Decided by the development agent** on 2026-12-18 (package FIX-4) — selected from the options below; it stands until the owner
objects. Built: `publishTags`, the facts `release` and `arch` of `SetupFacts` and the template's file in
[setup.go](../../../internal/formats/rpm/setup.go). Tests: `TestR_RPM_025_ThePublishExampleIsNamedForItsFolder` (Go unit, 7 folders,
milliseconds), the goldens of [testdata/setup](../../../internal/formats/rpm/testdata/setup/).

Context: the setup page lets a reader pick a folder such as `el10/aarch64` (Q-UI-2359); the folder reaches `SetupFacts` as the
repository's root, and the publish snippet uploaded `hello-1.0-1.el10.x86_64.rpm` into every folder.

| Folder | File |
|---|---|
| `el10/aarch64` | `hello-1.0-1.el10.aarch64.rpm` |
| `fc45/src` | `hello-1.0-1.fc45.src.rpm` |
| `el10` | `hello-1.0-1.el10.noarch.rpm` |
| the repository, `team/tools`, `<folder>` | `hello-1.0-1.noarch.rpm` |

| Option | For | Against |
|---|---|---|
| (a) `SetupFacts` reads the dist tag (`el<n>`, `fc<n>`) of the root's first segment and the architecture rpm writes (`x86_64`, `aarch64`, `noarch`, `src`, …) of its last into the facts `release` and `arch`; the template writes `hello-1.0-1`, then each, `noarch` where the root names none; the mark of the reader's part is `hello-1.0-1` (chosen) | The format's own code reads its folders; the API and the page stay as they are; the mark stays a literal of the template, which the kit's setup check requires | The mark covers the name, version and release, not the dist tag and the architecture, which follow the folder |
| (b) The page forms the name from the field | Changes as the field is typed | Format knowledge in the web; the guide and the API answer the old name |
| (c) A fixed `noarch` example | No rule | A noarch package in `el10/x86_64` is not what a reader uploads there |

**Choice:** (a). **Applied in the spec:** R-RPM-025.

### Q-RPM-89 · Quader reads version 3 signatures, and openSUSE's preset carries its key

Status: **Decided by the development agent** on 2026-12-18 (package PGP-V3) — selected from the options below; it stands until the owner
objects. It takes option (b) of Q-RPM-65, which it supersedes. Built: `ReadSignature`, `Issued` and `VerifyDigest` of
[packets.go](../../../internal/openpgp/packets.go), which `VerifyDetached`, `VerifyClear` and the check of an artifact's signature
([verify.go](../../../internal/signatures/scheme/openpgp/verify.go), signatures.md R-SIG-006) read; the key
[opensuse.asc](../../../internal/formats/rpm/keys/opensuse.asc) in the preset of [presets.go](../../../internal/formats/rpm/presets.go).
Tests: `TestR_RPM_017_AVersion3SignatureVerifiesUnderTheRulesOfVersion4` (Go unit, packets the test signs, 0.05 s),
`TestR_RPM_017_OpenSUSEsKeyVerifiesItsVersion3Signature` (Leap 15.6's `repomd.xml` and signature, 12 KB),
`TestR_SIG_006_AVersion3SignatureIsReadAsAVersion4One` (a CentOS Stream 9 header signature, 536 bytes), `FuzzReadSignature`.

Context: openSUSE signs the `repomd.xml` of Tumbleweed, Leap 16.0 and Leap 15.6 and its packages, and CentOS Stream 9 its packages, in
version 3 signature packets of RSA [V-live, 2026-12-18]. The OpenPGP module refuses version 3 and passes over the packet, so Quader found
no signature in them (Q-RPM-65, signatures.md Q-SIG-516). RFC 9580 forbids making a version 3 signature and lets an implementation
accept one (section 5.2). A version 3 packet hashes its type and creation time after the document, five octets and no trailer of
version 4, and names its key by the key ID alone.

| Option | For | Against |
|---|---|---|
| (a) No keys, as Q-RPM-65 | Nothing to build | An openSUSE remote's rows rest on TLS; CentOS Stream 9's and openSUSE's packages never verify |
| (b) `internal/openpgp` reads a version 3 packet into the module's signature and checks it under the rules of version 4: RSA only, a binary or text document, the hashes version 4 accepts, the hash tag before the RSA check, a version 4 key or subkey of the packet's key ID that could sign at the signature's time; a version 3 key refused (chosen) | One reader for a remote's metadata and a package's header; the module's RSA check and the signer's checks reused; the preset carries its key; CentOS Stream 9's packages verify | A packet form RFC 9580 no longer requires; a key ID, 64 bits, names the key, so every key of the remote with that key ID is tried |
| (c) A reader of version 3 in the RPM format alone | No shared code changes | Two OpenPGP verifiers; the check of a package's header still refuses CentOS Stream 9's |
| (d) The key in the preset anyway | Nothing to build | Every root refused: the preset broken |

**Choice:** (b). **Rationale:** the gap is in the shared verifier and both of its users need it. The rules of version 4 keep what
version 3 adds to the packet's parse: no MD5, no DSA or ElGamal, no version 3 key, whose fingerprint is MD5 and whose key ID its maker
chooses; a key ID shared by two keys only makes both be tried, since the RSA check decides. Quader never makes a version 3 signature.
**Applied in the spec:** R-RPM-017, R-RPM-018, R-RPM-025, R-RPM-030; signatures.md R-SIG-006, R-SIG-017, Q-SIG-516, Q-SIG-517;
[decisions.md](../../decisions.md) ADR-720.

### Q-RPM-90 · A signature that names no fingerprint is named by its key ID

Status: **Decided by the development agent** on 2026-12-18 (package PGP-V3) — selected from the options below; it stands until the owner
objects. Built: the field `KeyID` and `issuer` of [openpgp.go](../../../internal/formats/untrusted/openpgp.go), the keyless reader both
paths share, `namedKeys` of [remote_snapshot.go](../../../internal/formats/rpm/remote_snapshot.go), `signatureKeys` of
[signatures.go](../../../internal/formats/rpm/signatures.go). Tests: `TestR_SIG_031_AVersion3SignatureIsReadWithoutAKey`,
`TestR_SIG_031_AVersion4SignatureWithoutAFingerprintIsReadForItsKeyID`, `TestR_RPM_018_TheConnectionTestsStages`,
`TestR_RPM_030_AHeaderSignatureWithoutAFingerprintIsNamedByItsKeyID` (Go unit, milliseconds, packets the tests sign).

Context: a remote's refusal names the key its upstream's signature claims (R-RPM-017), and `rpm.signatureKey` the keys a package's
header signatures claim (Q-RPM-53), both read without a key from the packet's issuer fingerprint subpacket. A version 3 packet carries
none, only the key ID; a version 4 packet of a signer that follows RFC 4880, which knew no issuer fingerprint subpacket, carries the
issuer key ID subpacket alone. For a version 4 key the key ID is the fingerprint's last 16 hex digits. Both paths named nothing for
such signatures, openSUSE's and CentOS Stream 9's among them.

| Option | For | Against |
|---|---|---|
| (a) The key ID, read by the one keyless reader of a packet's facts: "the key ID 35A2F86E29B700A4" in the refusal, in lower case in `rpm.signatureKey`; the fingerprint wherever the packet names one (chosen) | What the packet says, read without a key as before; one rule for every version | `rpm.signatureKey` holds fingerprints and key IDs; a selection by a fingerprint misses a package whose signature names the key ID |
| (b) The fingerprint of a known key with that key ID | One form | A refusal is mostly of a key Quader lacks; `rpm.signatureKey` is read without keys (Q-RPM-53) |
| (c) Nothing, as before | No change | The refusal does not say which key to add |

**Choice:** (a). **Applied in the spec:** R-RPM-017, R-RPM-018, R-RPM-030.

### Q-RPM-91 · An endpoint's rules narrow names and `<EVR>`s, by rpm's order; an architecture is no dimension

Status: **Decided by the development agent** on 2026-12-18 (package RPM-EP) — selected from the options below; it stands until the owner
objects. Built: `parseRange` and `admits` of [exposure.go](../../../internal/formats/rpm/exposure.go). Tests:
`TestR_RPM_029_TheRangeOfARuleIsRpmsOrder` (unit, microseconds), the conformance fixture's `Exposure` (kit checks 29 and 35).

Context: R-RPM-029 named name, `<EVR>` with rpm's comparison and architecture. R-EP-012 has the dimensions `packages`, `paths`,
`versions` and `distTags`; a path pattern cannot narrow a format whose packages have no document (Q-AUTHZ-343), and the decision point
decides a version on the canonical `<EVR>` of R-RPM-004.

| Option | For | Against |
|---|---|---|
| (a) Names, globs over the `<EVR>`, a range of `>=`, `>`, `<=`, `<`, `=` glued to an `<EVR>` and joined by single spaces, as apk's and Go's; a term without a release compares the version alone; no pre-release; no architecture (chosen) | The range reads as a `Requires:` line and compares as `rpmver.CompareEVR`; `<2.0` hides every release of 2.0; nothing new in the shared rule model | An endpoint cannot offer one architecture of a root |
| (b) As (a), with an architecture dimension | What the requirement named | A dimension of R-EP-012 for every format, its storage, API and editor, for one format |
| (c) Ranges in rpm's spec syntax with spaces (`>= 1.2`) | rpm's own spelling | A range of several terms is ambiguous without a separator other than a space |

**Choice:** (a). An architecture can be narrowed by a root of its own (`el10/x86_64`), which a virtual repository over the roots can
expose. **Applied in the spec:** R-RPM-029.

### Q-RPM-92 · A remote is exposed whole or not at all

Status: **Decided by the development agent** on 2026-12-18 (package RPM-EP) — selected from the options below; it stands until the owner
objects. Built: `Dimensions().Whole` of [exposure.go](../../../internal/formats/rpm/exposure.go), `validateWhole` of
[exposure_service.go](../../../internal/authz/exposure_service.go). Tests: `TestR_EP_012_ARuleExposesAClassTheFormatExposesWholeWithoutNarrowing`
(unit), the subtest `R-EP-012 R-RPM-029 an RPM remote is exposed whole …` of the integration area `endpoints` (one request).

Context: a remote passes its upstream's `repomd.xml` and its signature (R-RPM-014, R-RPM-017); the setup of a remote's client names the
upstream's key (R-RPM-025), with which a client of a preset checks `repo_gpgcheck`. Debian has no exposure at all (Q-DEB-26).

| Option | For | Against |
|---|---|---|
| (a) Cut a remote's metadata and sign the cut with the repository's key | A remote narrowed like a local | The remote's setup names the upstream's key, which no longer verifies; a client would trust Quader's key for metadata it did not build |
| (b) A remote exposed whole: a rule on it narrows nothing and is refused with `422` `dimension_not_supported` and the reason (chosen) | The upstream's signature stays what a client checks; a subset is a virtual over the remote, whose metadata Quader signs | A remote alone cannot be narrowed |
| (c) A remote not exposable | No rule to explain | An endpoint cannot serve a distribution's mirror at all |

**Choice:** (b), through the contract's `ExposureDimensions.Whole` ([endpoints.md](../endpoints.md) Q-EP-115). **Applied in the spec:**
R-RPM-029, R-EP-012.

### Q-RPM-93 · An endpoint's metadata are cut from the published generation at the request

Status: **Decided by the development agent** on 2026-12-18 (package RPM-EP) — selected from the options below; it stands until the owner
objects. Built: [build/expose.go](../../../internal/formats/rpm/build/expose.go), [exposed.go](../../../internal/formats/rpm/exposed.go),
`SignRepoMD` of [formatdata/rpm/exposed.go](../../../internal/formatdata/rpm/exposed.go). Tests:
`TestR_RPM_029_AnEndpointsGenerationListsWhatItExposes` (unit, a few packages), `TestR_RPM_029_AnEndpointWithRulesServesTheRootCutToWhatItExposes`
(unit, milliseconds), the integration subtest of `rpmlocal` (two packages of a few hundred bytes, 1.5 s).

Context: the index build (R-REPO-081, R-RPM-005) publishes a root's generation per repository, signed by the repository's key. An
endpoint with rules must list only what it exposes, and the result must be signed for `repo_gpgcheck=1`. An Alpine virtual signs its
index at the request through the data port (R-APK-018).

| Option | For | Against |
|---|---|---|
| (a) At the request: the published generation's three files cut by the endpoint's view, a `repomd.xml` of them signed through the data port, kept per replica in the rendition cache by the source's digests, the endpoint and its exposure fingerprint (chosen) | No table, job or migration; a build, a rule change and a key change each give new keys; the generations the retention keeps are cut alike | The first request per replica cuts and signs; the private key is opened on the request path; a file above an eighth of `cache.rendition_bytes` is cut again at each request; concurrent first requests of different cuts take turns, three at a time (Q-RPM-35381) |
| (b) A build per endpoint and root on the shared job frame, stored beside the repository's | The cost is paid once per change | A generation per endpoint, root and rule change, stored and retained; a rule change starts builds of every root |
| (c) The whole tree on every endpoint | Nothing to build | An endpoint lists packages it hides: R-EP-018 refused |

**Choice:** (a). The signing time is the source's revision, or the keys' earliest signing time where that is later. The attached
documents are left out: an advisory, a group or a module names packages the endpoint may hide. Concurrent first requests share one cut
since [architecture.md](../architecture.md) Q-ARCH-1360. The route of `repomd.xml` reads the published lists to make the cut's own, so it
declares that it reads content as a document ([architecture.md](../architecture.md) Q-ARCH-140600); the cut lists are downloads.
**Applied in the spec:** R-RPM-029.

### Q-RPM-94 · Without keys, an upstream that signs fails the stage Signature

Status: **Decided by the development agent** on 2026-12-18 (package RPM-KEYS-FORM) — selected from the options below; it stands until
the owner objects. Built: `withoutKeys` and `verifiableSignature` of [remote_probe.go](../../../internal/formats/rpm/remote_probe.go).
Tests: `TestR_RPM_018_ASigningUpstreamWithoutKeysIsNamedAndItsKeyOffered` (Go unit, milliseconds), integration `rpmremote`.

Context: a remote without `rpm.upstreamKeys` stores whatever `repomd.xml` its upstream sends, and its setup writes `repo_gpgcheck=0`
(Q-RPM-79): the metadata rest on TLS even where the upstream signs them. The test passed such a remote.

| Option | For | Against |
|---|---|---|
| (a) The stage fails with `rpm_upstream_keys_missing` where `repomd.xml.asc` holds a signature of a version the shared verifier reads (3, 4, 6; Q-RPM-89); it passes where the upstream signs nothing or only with a packet of another version (chosen) | The test says what the administrator can change, in the stage that judges signatures; the failed stage carries the way to the field; a preset with keys passes as before | A remote that works shows a failed test until it has keys |
| (b) The stage passes with a note | The test stays green | A stage has no state "passed with a note" (R-UI-288); the note is overlooked |
| (c) As before: it passes | Nothing changes | The administrator never learns that the upstream signs |

**Choice:** (a). **Applied in the spec:** R-RPM-018.

### Q-RPM-95 · The test offers the key of `repomd.xml.key`; the administrator's click puts it in the field

Status: **Decided by the development agent** on 2026-12-18 (package RPM-KEYS-FORM) — selected from the options below; it stands until
the owner objects. Built: `ProbeKeySuffix`, `ProbeWantsKey` and `keyOffer` of [remote_probe.go](../../../internal/formats/rpm/remote_probe.go);
the form's offer in [upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts). Tests:
`TestR_RPM_018_ASigningUpstreamWithoutKeysIsNamedAndItsKeyOffered`, `TestR_REPO_024_AFormatsSignatureStageOffersTheKeyBesideTheSignature`
(Go unit), integration `rpmremote`, `repository-create.spec.ts`.

Context: an upstream that signs its metadata conventionally publishes the signing key beside them, `repodata/repomd.xml.key`
(createrepo_c's layout, openSUSE's trees). That file comes over the same TLS as the metadata: at the test it proves nothing TLS did not.
Once in `rpm.upstreamKeys` it pins the upstream to that key (trust on first use): a later key change or a forged pair is refused
(R-RPM-017), and the setup writes `repo_gpgcheck=1` with the key (R-RPM-025). Q-RPM-61 refused the same fetch for the presets, whose
keys Quader ships.

| Option | For | Against |
|---|---|---|
| (a) Offer the key of `repomd.xml.key` that verifies the pair, armored alone, with its user ID, fingerprint and creation date and the sentence to compare the fingerprint with the vendor's; only **Use this key** puts it in the field (chosen) | One click from TLS alone to a pinned key; the administrator sees what to compare; a key that does not verify is never offered | An administrator who does not compare trusts the first key, as TLS did |
| (b) Only point at the field | Nothing fetched; the administrator fetches the key from the vendor | Most administrators then take the same file by hand, or nothing; the gap stays |
| (c) Refuse to fill, and say nothing | Nothing to build | The metadata stay on TLS alone |

**Choice:** (a). The fetch goes through the remote's own client (its proxy, credential, egress policy and the test's bound of 64 KiB,
the bound of `rpm.upstreamKeys`). An offer whose text holds a secret of the test is dropped (Q-REPO-678). A key Quader ships that
verifies the pair is offered before the file's, and then the file is not asked (Q-RPM-100). **Applied in the spec:**
R-RPM-018; [api-and-ui.md](../api-and-ui.md) R-UI-288; [ADR-723](../../decisions.md#adr-723--the-format-contract-gains-the-key-file-beside-the-signature-and-a-value-the-test-offers).

### Q-RPM-96 · On an endpoint that does not fill, a virtual's cut lists what its remote members cache

Status: **Decided by the development agent** on 2026-12-18 (RPM-EP's rework) — selected from the options below; it stands until the owner
objects. Built: `holds`, `observe` and `readHeld` of [exposed.go](../../../internal/formats/rpm/exposed.go), `CacheState` and
`CachedPackages` of [formatdata/rpm/exposed.go](../../../internal/formatdata/rpm/exposed.go), the statements `RpmMembersCacheState` and
`RpmMembersCached` of [rpm_virtual.sql](../../../internal/meta/postgres/queries/rpm_virtual.sql). Tests:
`TestR_RPM_029_AnEndpointThatDoesNotFillListsARemoteMembersPackageOnlyWhenItsCacheHoldsIt` (unit, milliseconds, four packages of a few
hundred bytes), the subtest `R-RPM-029 an endpoint that does not fill …` of `rpmvirtual` (0.19 s on one local run, the stub's packages).

Context: a further endpoint fills no cache by default (R-EP-019), so a remote member's package that is not cached answers `404` at its
member path there, while the virtual's merged `primary` lists every package of the member's upstream; dnf then fails the
transaction. R-EP-018 wants every version a document lists to be downloadable on the same endpoint. Debian serves such a caller a
cached-only index its build writes (Q-DEB-148). RPM's endpoint already cuts and signs the virtual's metadata at the request (Q-RPM-93).

| Option | For | Against |
|---|---|---|
| (a) The cut keeps a remote member's package only where the member caches the file at its member path with the SHA-256 the element names; the cached files are one statement for every member at a cut, and what the members cache of the root, a count and a sum of ids per member, one statement at a request of `repomd.xml` and part of the cut's key (chosen) | The rule of R-EP-018 on every endpoint with rules that does not fill, with the cut and the signature Q-RPM-93 already makes; no table, job or migration; a fill through another endpoint is listed at the next request | A statement per request of `repomd.xml`; every change of a member's cache of the root makes the next request cut again; a package whose `<NEVRA>` the merge took from an uncached remote member is not listed even when a later member caches it, since the cut follows the published merge (Q-RPM-25) |
| (b) The build writes a cached-only generation beside the virtual's, as Debian's Q-DEB-148, and the endpoint cuts that one | The cached-only metadata are built once per change for every endpoint | A second signed generation per root and its retention; the build follows the members' caches, so it runs at every change of one or at a period, and the cut still runs on top for the rules |
| (c) Match the path alone, not the SHA-256 | No digest compared | A cached file of other bytes than the element names is listed, and dnf refuses it by its checksum |
| (d) Keep listing every package and document the `404` | Nothing to build | The rule of R-EP-018 stays broken for RPM on every further endpoint |

**Choice:** (a). The stored set can change while the published generation does not: a fill through an endpoint that fills, and a
cleanup of the member's cache, change no input of the virtual's build (R-RPM-021). So what the members cache of the root is part of the
key: the count of their live package files below the root and the sum of the files' ids, which changes when one enters, leaves or comes
back from the trash with its id. An element whose checksum is not a SHA-256 is matched by its path alone. A caller who may not fill on an
endpoint that fills, and every caller on an endpoint with `exposure: all` that does not fill, read the same cut since Q-RPM-98; the
state is read once per period since Q-RPM-99. **Applied in the spec:** R-RPM-019, R-RPM-029; [endpoints.md](../endpoints.md)
R-EP-018.

### Q-RPM-98 · A caller who may not fill a remote member reads the cut on every endpoint

Status: **Decided by the development agent** on 2026-12-18 (package RPM-CUT) — selected from the options below; it stands until the owner
objects. Built: `newExposer`, `serveCut` and `attached` of [exposed.go](../../../internal/formats/rpm/exposed.go), `serveGenerated` of
[handlers.go](../../../internal/formats/rpm/handlers.go), `ExposedRepoMD` of [build/expose.go](../../../internal/formats/rpm/build/expose.go).
Tests: `TestR_RPM_019_ACallerWhoMayNotFillARemoteMemberReadsWhatItCaches` (unit, milliseconds, three packages of a few hundred bytes and
two attached documents), the subtest `R-RPM-019 a reader who may not fill the remote member reads what its cache holds` of `rpmvirtual`.

Context: Q-RPM-96 cut a virtual's metadata to what its remote members cache on an endpoint with rules that does not fill. A reader whose
fill of a remote member needs an action it does not hold (R-AUTHZ-008), and every reader of an endpoint with `exposure: all` and
`cache_fill: false`, still read the merge as published, which lists every package of the member's upstream; each uncached one answers
`404` and dnf fails the transaction (R-EP-018). Debian serves such a caller a cached-only index its build writes, one for every caller
who may not fill any remote member (Q-DEB-148).

| Option | For | Against |
|---|---|---|
| (a) The cut of Q-RPM-96 at the request for the remote members the caller may not fill, by the plan of R-REPO-019 for the path (`MayFill`); its key carries those members; without rules the published attached documents pass through (chosen) | Exact per caller: a member the caller may fill keeps every package; the cut and the signature Q-RPM-93 already makes; a caller who may fill every member reads the published generation, with no cut and no statement | A cut and a signature per replica, root, endpoint and set of members not filled; the private key opens on the request path of an endpoint without rules too |
| (b) A cached-only generation the build writes beside the virtual's, as Debian's | Built once per change | A second signed generation per root, its retention, a build that follows the members' caches; one cut for a caller who may fill one member and not another |
| (c) Keep, and document the `404` | No work | R-EP-018 stays broken for RPM's virtual |

**Choice:** (a). Without rules no package is hidden by a rule, so `comps`, `updateinfo` and `modules` are named as published and served
from the published files; an advisory or a module may then name a package the cut leaves out, which dnf reads as not installable, as it
reads one of another repository. A remote member the plan does not hold for the path counts as not filled. The members a caller
may not fill are decided once per root, on the path of the root's `repomd.xml`, also for a request of its signature or of a file it names,
and not per package. That set is part of every key of the cut: of `repomd.xml` and of a generation's list together with what those
members cache (Q-RPM-99), of a cut file together with the file's name. **Applied in the spec:** R-RPM-019, R-RPM-029; [endpoints.md](../endpoints.md) R-EP-018.

### Q-RPM-99 · The cut follows the members' caches once per period, the virtual's merged-metadata period

Status: **Decided by the development agent** on 2026-12-18 (package RPM-CUT) — selected from the options below; it stands until the owner
objects. Built: `observe` and `cacheState` of [exposed.go](../../../internal/formats/rpm/exposed.go). Tests:
`TestR_RPM_029_AnEndpointThatDoesNotFillListsARemoteMembersPackageOnlyWhenItsCacheHoldsIt` (unit, milliseconds: a fill within the period
is not listed, after it it is; three state reads for three periods), the subtest `R-RPM-029 an endpoint that does not fill …` of
`rpmvirtual` (a period of one second).

Context: Q-RPM-96 read the members' cache state, one statement, at every request of `repomd.xml`, and every package file that entered or
left a member's cache of the root made the next request cut and sign again. Debian looks at its remote members' caches once per
check, every `virtual.mergedMetadataTtlSeconds` (7,200 s by default), and builds a new cached-only index at most then (Q-DEB-148).

| Option | For | Against |
|---|---|---|
| (a) The virtual's `virtual.mergedMetadataTtlSeconds`: the state is read once per period and replica, in periods counted from the epoch, and kept for the period in the rendition cache (chosen) | The setting already says how long a virtual's merged view may lag behind its members, and Debian's cached-only index follows the caches at the same period; one knob, 0 reads at every request | A fill through another endpoint is listed up to a period later, a cleaned-up package stays listed up to a period and answers `404`; an entry lives at most the cache's hour, so a period above an hour acts as an hour |
| (b) `rpm.virtual_index_interval` (60 s), the period of RPM's build | RPM's own setting | An installation-wide interval of the build, not of what a virtual shows; up to 60 cuts an hour per root and set |
| (c) At every request, as before | A fill is listed at once | A statement per request of `repomd.xml`, a cut and a signature per change of a cache |

**Choice:** (a). Periods counted from the epoch end at the same instant on every replica; each replica reads the state at its
first request of a period, so two replicas can show two states within one.
**Applied in the spec:** R-RPM-029.

**What a client meets after a change of the caches.** A cut file's name is its digest, so a change of the members' caches gives the files of
the cut new names, and the cut of the state before is not made again. A client that read `repomd.xml` before the change is answered the
files it names from the replica's kept copy: for at most an hour, never for a file above an eighth of `cache.rendition_bytes`, and not by a
replica that did not make that cut. Otherwise the file is `404`, and the present `repomd.xml` names the present files.

### Q-RPM-97 · openSUSE's preset carries SUSE's and openSUSE's Backports keys

Status: **Decided by the development agent** on 2026-12-18 (package SUSE-KEYS) — selected from the options below; it stands until the
owner objects. Built: `SUSE` and `OpenSUSE` of the leaf [keys](../../../internal/formats/rpm/keys/keys.go), the preset `opensuse` of
[presets.go](../../../internal/formats/rpm/presets.go). Tests: `TestR_RPM_017_TheKeysOfThePresets`, `TestR_RPM_018_ThePresets` (Go unit,
milliseconds), `TestR_SIG_017_LeapsPackagesVerifyWithTheOpenSUSEAndSUSEKeys` (Go unit, five packets of Leap's packages).

Context: a remote of the preset serves Tumbleweed and Leap. Leap's packages carry the keys of three signers, openSUSE, its Backports and
SUSE (signatures.md Q-SIG-519 counts them), and Leap 15.6's update roots of SUSE Linux Enterprise and of the Backports
(`update/leap/15.6/sle`, `update/leap/15.6/backports`) sign their `repomd.xml` with SUSE's 2023 key and the Backports' key; Quader's
check verified both with the preset's keys on 2026-12-18 [V-live]. The keys, each the same at two places that day (developer/rpm.md,
The presets' keys):

| Key | Fingerprint | Expires |
|---|---|---|
| SuSE Package Signing Key (SUSE Linux Enterprise 12 and 15) | `FEAB 5025 39D8 46DB 2C09 61CA 70AF 9E81 39DB 7C82` | 2028-10-02 |
| SUSE Package Signing Key (SUSE Linux Enterprise 15 since 2023) | `7F00 9157 B127 B994 D5CF BE76 F74F 09BC 3FA1 D6CE` | 2029-03-05 |
| SUSE 16 Package Signing Key | `1C59 D66F CD52 563A 1693 3DBC FEC2 8EAF 09D9 EA69` | 2029-08-01 |
| openSUSE:Backports OBS Project (SUSE Linux Enterprise 15 SP6) | `F044 C2C5 07A1 262B 538A AADD 8A49 EB03 25DB 7AE0` | 2027-05-09, not renewed (looked up on 2026-12-30) |
| openSUSE Backports for SUSE Linux 16 | `BF3F 9A67 D3A2 FF98 A73F 5E07 488C 583D 287A 0027` | 2036-04-26 |

SUSE's keys page still lists the 2023 key and the key of SUSE Linux Enterprise 16 with their earlier expiries (2027-01-18, 2027-05-09);
the files SUSE's update server and Leap's packages ship carry the later ones, which the leaf holds.

| Option | For | Against |
|---|---|---|
| (a) The preset carries all six keys: openSUSE's three in `OpenSUSE`, SUSE's three in `SUSE` (chosen) | Every package of the tree and the update roots' metadata verify from the first request; the remote and the two anchors hold the same keys | A remote of Tumbleweed alone trusts SUSE's keys for its metadata too, which never sign it |
| (b) openSUSE's keys alone, SUSE's in the anchor only | The preset names one publisher | `update/leap/15.6/sle` refused; a package that reads verified behind a gate was refused by the remote's own check |
| (c) A preset per tree (Tumbleweed, Leap) | Each remote holds only its tree's keys | Two presets of one host; the setup's roots (R-RPM-025) split |

**Choice:** (a). **Applied in the spec:** R-RPM-017, R-RPM-018; signatures.md R-SIG-017, Q-SIG-519, Q-SIG-520.

### Q-RPM-100 · Without keys, the test offers the key Quader ships that the signature names

Status: **Decided by the development agent** on 2026-12-18 (package RPM-KEYS-FORM) — selected from the options below; it stands until
the owner objects. Built: `shippedKeys` and `shippedOffer` of [remote_shipped.go](../../../internal/formats/rpm/remote_shipped.go),
`ProbeWantsKey` and `withoutKeys` of [remote_probe.go](../../../internal/formats/rpm/remote_probe.go), `shippedWith` of
[upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts). Tests:
`TestR_RPM_018_AKeyQuaderShipsIsOfferedBeforeTheUpstreamsKeyFile` (Go unit, Leap 15.6's `repomd.xml`, its signature and its
`repomd.xml.key` as openSUSE serves them, milliseconds), the case "R-RPM-018 R-UI-288 a key Quader ships is offered …" of
`repository-create.spec.ts`, the render walk `new-rpm-remote-test` (`keys-shipped`).

Context: the stage Signature of a remote without keys whose upstream signs fails (Q-RPM-94) and offers the key of the upstream's
`repomd.xml.key` that verifies the pair (Q-RPM-95). openSUSE Leap 15.6's file holds the openSUSE Project Signing Key with the expiry of
its older self-signature, 2026-06-19; the key of the preset `opensuse` renews it to 2030-05-26 [V-live, 2026-12-18]. The file's key does
not read, so a remote of Leap without keys was offered nothing, though Quader ships the key that verifies it. The presets' keys
(`internal/formats/rpm/keys`, which the signatures ship as anchors too, Q-SIG-516) are no trust on first use: each was checked against
its distribution's when it was taken, and a change of one is a release of Quader.

| Option | For | Against |
|---|---|---|
| (a) No offer where the file offers none, as before | Nothing to build | A remote of Leap without keys, or of any preset whose keys were removed and whose upstream's file is stale, is led to an empty field for a key Quader holds |
| (b) The file's key even when expired | One source | A key the keys field refuses to keep; a key whose self-signature expired is not one Quader verifies with |
| (c) The shipped key the signature names, by its fingerprint or by its key ID where the packet names no fingerprint, offered only where it verifies the pair at the test and the keys field would keep it, with the preset that carries it; before the file's, whose request is then not made (chosen) | Not trust on first use; the form says where the key comes from in place of the sentence to compare the fingerprint; a remote whose preset's keys were removed gets them back by one click; an upstream that signs with no shipped key keeps Q-RPM-95 | Only the presets' distributions profit; a mirror that signs with a distribution's key gets that distribution's key offered, which is what verifies it |

**Choice:** (c). Where both the shipped key and the file's verify, the shipped key is offered: it was checked when Quader took it, the
file's only came over the test's TLS. A shipped key that is expired or revoked at the test offers nothing. The offer carries the fact
`shippedWith`, the preset's name, which the form shows as "Quader ships this key for the well-known registry openSUSE." and leaves out of
the key's details; the administrator still clicks **Use this key**. **Applied in the spec:** R-RPM-018; Q-RPM-95.

### Q-RPM-101 · A preset names the roots of its release a lookup reads, BaseOS first

Status: **Decided by the development agent** on 2026-12-19 (package LOOKUP-ROOTS) — selected from the options below; it stands until the
owner objects. Built: `presetIndexRoots`, `namedRoots` and `indexRoots` of [read_index.go](../../../internal/formats/rpm/read_index.go),
`Children` and `levelRoots` of [remote_catalogue.go](../../../internal/formats/rpm/remote_catalogue.go), the query `RpmRemoteSearch`'s
`roots`. Tests: `TestR_CUR_007_AnRPMMissNamesTheNextRootNotRead`, `TestR_CUR_007_AnRPMRemoteListsItsRootsAndWhichAreRead`.

Context: a lookup reads the levels a remote names one after the other ([Q-CUR-301](../remote-curation.md#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name)). A preset's URL is a
tree's top: Rocky 10's lists AppStream, BaseOS, CRB, devel, extras, HighAvailability, NFV, plus, RT, SAP, SAPHANA and security, each per
architecture [V-live, 2026-12-19]. The catalogue had no level (Q-RPM-60 lists packages by name).

| Option | For | Against |
|---|---|---|
| (a) Per preset the roots a default installation enables, for the probe's release and architecture, the probe's root first: Rocky and Alma BaseOS, AppStream, CRB, extras; CentOS Stream BaseOS, AppStream, CRB; Fedora rawhide's Everything; EPEL's Everything; openSUSE `repo/oss`, `repo/non-oss`, `update`; the catalogue's level is a root (chosen) | Where a package a person looks for sits; each root measured to answer its `repomd.xml` (sizes in Q-CUR-301) | Another release or architecture, and the add-on roots, are not named |
| (b) Every folder of the tree that holds `repodata/` | Complete | A walk of the tree's HTML listing per lookup; Rocky alone has roots for every release and architecture |
| (c) The roots a client has read | No list to keep | A fresh remote names none: the gap Q-CUR-301 closes |

**Choice:** (a). CRB is named though a default installation leaves it off, as EPEL's packages need it. A root not named is listed once
it is held: a client read it, or a person from the tab, by its path ([api-and-ui.md](../api-and-ui.md) Q-UI-20610).
**Applied in the spec:** R-RPM-016; [remote-curation.md](../remote-curation.md) Q-CUR-298.

### Q-RPM-102 · A virtual repository is reindexed by its own build

Status: **Decided by the development agent** on 2026-12-19 (package RPM-REINDEX) — selected from the options below; it stands until the
owner objects. Built: `KeepsIndex` of [index.go](../../../internal/formatdata/rpm/index.go), `inputsUnchanged` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go). Tests: `TestR_REPO_016_OnlyARepositoryWithAnIndexOfItsOwnIsReindexed`
and `TestR_RPM_021_AReindexOfAVirtualRepositoryMergesItsRootsAgain` (unit), the reindex case of `rpmvirtual` (integration).

Context: a virtual repository keeps merged and signed roots built by the job `rpm-index` (R-RPM-021), and the index panel offered
**Rebuild all indexes** for it, but the data port did not answer `KeepsIndex` ([Q-REPO-681](../repositories-and-proxy.md#q-repo-681--a-format-says-which-of-its-repositories-keep-an-index-of-their-own)),
so the reindex answered `400 not_applicable` as for a repository that merges at each request.

| Option | For | Against |
|---|---|---|
| (a) `KeepsIndex` answers for the local and the virtual class; the reindex enqueues the virtual's own build, full, which merges every root again whatever its inputs (chosen) | The job already builds a virtual by its class and honours a full build; one kind and key, so a reindex and the refresh never run at once | A reindex of a large remote member's root costs the merge's CPU (R-RPM-021) |
| (b) A reindex of a virtual reindexes its local members | No merge on request | It rebuilds what the virtual does not keep and leaves its own roots as they were |
| (c) Keep `400` and hide the button | Nothing to build | A failed root (`member_invalid`) waits for a member's next change, with no way to ask again |

**Choice:** (a). **Applied in the spec:** R-RPM-012, R-RPM-021; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-016.

### Q-RPM-200 · An offline remote's root is settled by the index it stores

Status: **Decided by the development agent** on 2026-12-21 (package OFFLINE-NAMES) — selected from the options below; it stands until the
owner objects. **Built:** `ServesName` of [remote_catalogue.go](../../../internal/formats/rpm/remote_catalogue.go).

Context: a root without a snapshot or without rows is "not known" (Q-RPM-58). An offline remote cannot fetch either
([Q-ARCH-1470](../architecture.md#q-arch-1470--a-name-servers-question-says-whether-the-remote-is-offline)).

| Option | For | Against |
|---|---|---|
| (a) A root is not served when its snapshot is missing or none of the `primary` files the snapshot names is stored; a stored one waits for its parse (chosen) | The stored bytes are all an offline remote can serve; a stored index is never passed over | Two reads per unparsed root, only for an offline remote |
| (b) A root without a snapshot is not served, one with a snapshot waits | One read | A snapshot whose `primary` was never fetched stays "not known" for ever |
| (c) Every unparsed root of an offline remote is not served | No read | A stored `primary` not parsed yet may list the name, and the check would let it be shadowed |

**Choice:** (a). `primary_zck` and `primary_db` count as a `primary`, and a snapshot Quader cannot read counts as one that waits.
Names parsed before decide until the parse of a renewed release ended, for an offline remote too
([Q-REPO-192010](../repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)).
**Applied in the spec:** R-RPM-018. What stays "not known":
[H-4665](../../security/repository-model.md#h-4665--an-offline-debian-or-rpm-remote-whose-stored-index-only-the-upstream-would-make-readable-refuses-a-first-upload-beside-it).

### Q-RPM-201 · An offline remote serves the names of the package files it holds

Status: **Decided by the development agent** on 2026-12-21 (package OFFLINE-NAMES) — selected from the options below; it stands until the
owner objects. **Built:** the query `RpmRemoteHoldsName`.

Context: a client may have fetched a package whose root's `primary` the remote never stored; the offline remote still serves that file.

| Option | For | Against |
|---|---|---|
| (a) A live package file of the name below a root of `rpm.paths` serves the name (chosen) | The check answers what the remote's clients can still fetch | One more read, only for an offline remote with an unparsed root |
| (b) The rows alone decide | One source | A name the remote serves could be shadowed |

**Choice:** (a). **Applied in the spec:** R-RPM-018.

### Q-RPM-202 · An offline remote's miss is no answer of its upstream

Status: **Decided by the development agent** on 2026-12-21 (package OFFLINE-NAMES) — selected from the options below; it stands until the
owner objects. **Built:** `IsUpstreamNotFound` of [errs.go](../../../internal/errs/errs.go), read by the parse job, the virtual's build and
the fetch of a snapshot.

Context: a file an offline remote does not store is `404 not_cached_offline`, of the same kind as the upstream's `404`. The parse job and
the virtual's build therefore recorded such a root as one the upstream lacks (Q-RPM-70). The record outlived the offline mode by the
remote's period of a missing file, at least 60 s, and for that time the check let a name of the upstream be shadowed.

| Option | For | Against |
|---|---|---|
| (a) Only an upstream's own `404` or `410` records a root as absent; an offline miss records nothing (chosen) | The record says what it means; the first lookup after the remote is online again asks the upstream | None found |
| (b) Keep the record and drop it when the remote's mode changes | The lookup stays as it was | The global switch changes no repository, so nothing would drop it |

**Choice:** (a). A virtual's build takes nothing from an offline member that stores no snapshot of a root, and a stored snapshot whose
signature file was never stored is served as it is. **Applied in the spec:** R-RPM-018.

### Q-RPM-203 · Metadata withheld after a restore answer 503, which every client names and none installs from

Status: **Decided by the development agent on 2026-12-22** (package INDEX-WAIT) — selected from the options below; it stands until the
owner objects. **Built:** `ServeCheck` of [servecheck.go](../../../internal/formats/rpm/servecheck.go) over
[Q-ARCH-1534](../architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index). R-RPM-012.

Context: what a client does when `repodata/repomd.xml` is withheld. Run on 2026-12-22 against a stub that serves a signed root and then
answers `503` with `Retry-After: 5` for all of `repodata/` [V-run]:

| Client | No copy of the metadata | An expired copy, or a forced refresh | A copy still fresh |
|---|---|---|---|
| dnf 4.20 | exit 1, "Status code: 503 for …/repomd.xml", "Failed to download metadata for repo"; installs nothing | the same | installs from its copy, asks for no metadata |
| dnf5 5.4.6 | the same status, then goes on without the repository; the install of its package: exit 1, "No match for argument" | the same | the same |
| zypper 1.14.102 | "Location '…/repomd.xml' is temporarily unaccessible"; `refresh` exit 4, `install` skips the repository, exit 104 | `refresh -f` exit 4; the next `install` goes on with the copy | not run |

| Option | For | Against |
|---|---|---|
| (a) `503` for every file of `repodata/` but the key (chosen) | No client installs from metadata half gone; each names the file and the status; no client drops the copy it has; the next run after the build works | A host without a copy cannot install from the root until the build, which starts with the first worker |
| (b) `404` | — | Says that the root does not exist; a virtual repository and the shadowing check read it as a root without packages |
| (c) `503` for `repomd.xml` alone | One path | A client that read `repomd.xml` before the restore still fetches the backup's `primary` |
| (d) An empty root | Every client goes on | Says that the packages are gone, which no client can tell from a deletion |

**Choice:** (a). A client's own copy may name a package the replay took out, as before every refresh; its download answers `404`.

### Q-RPM-204 · A virtual's root also records the generations it merged

Status: **Decided by the development agent on 2026-12-22** (package INDEX-WAIT-2) — selected from the options below; it stands until the
owner objects. Extends [Q-RPM-68](#q-rpm-68--a-virtuals-root-records-the-inputs-of-its-merge-an-unchanged-check-publishes-nothing).
**Built:** `inputs` of [virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go), `RpmMemberGenerations` of
[rpm_virtual.sql](../../../internal/meta/postgres/queries/rpm_virtual.sql). Tests: `TestR_RPM_021_AReindexOfAVirtualRepositoryMergesItsRootsAgain`
(unit), `TestR_RPM_012_AfterARestoreNoIndexNamesAFileThatIsNotServed` (`rpmvirtual`).

Context: a restore withholds a virtual's root whose merge is behind a local member
([Q-ARCH-1535](../architecture.md#q-arch-1535--a-restore-also-withholds-every-index-whose-build-was-outstanding-in-the-backup)). The
fingerprint of Q-RPM-68 hashes the members' `repomd.xml`, which the restore's transaction cannot read. A virtual Debian repository records
each member's generation already.

| Option | For | Against |
|---|---|---|
| (a) `rpm_roots.inputs` holds 128 bits of the fingerprint and a digest of the local members' generations, which one statement computes for the build and for the restore (chosen) | Exact; the same column, no migration | The fingerprint is halved, still far beyond an accidental match |
| (b) Compare the times of publication | Nothing to record | A member that publishes while the virtual merges its earlier generation goes unseen |
| (c) A member's publication raises the virtual's `change_seq` | The index state shows the virtual as pending at once | Every publication writes the rows of every virtual above |

**Choice:** (a). The generations are read before the metadata, so a member that publishes meanwhile is recorded as older than what was
merged: a root too many is withheld, never one too few. They do not decide whether a build publishes; the fingerprint alone does.
**Applied in the spec:** R-RPM-012.

### Q-RPM-206 · The joined paths of a package's file list have at most 64 MiB

Status: **Decided by the development agent on 2026-12-23** (package SRF-RPMHDR-1) — selected from the options below; it stands until the
owner objects. **Built:** `MaxFileListBytes` and `pathBytes` of [rpmfile.go](../../../internal/formats/rpm/rpmfile/rpmfile.go).

Context: a header names each directory once and each file by its directory's number, and the metadata need whole paths. One directory
name of 64 KiB and a million names made some 64 GiB of paths out of a header of 12 MiB.

| Option | For | Against |
|---|---|---|
| (a) 32 MiB, the header's own bound | No new number | A header at its bound holds some 290,000 files (about 110 bytes each of names, digests, modes and times); at 110 bytes a path that is 32 MiB, too close for a debug package |
| (b) 64 MiB (chosen) | Twice the largest package the header's bound lets in at usual path lengths | One constant more |
| (c) No bound, the charge of Q-RPM-207 alone | No number | The charge orders who reads and refuses no package: a read alone always gets its charge |

**Choice:** (b), refused with `422` `rpm_malformed`. **Applied in the spec:** R-RPM-003. The metadata's rendering holds
none of it a second time ([Q-RPM-1750](#q-rpm-1750--a-packages-entries-are-written-straight-into-their-frames)). An upload is also held to
the size of its entry, which the paths reach with their markup before this bound (Q-RPM-2900).

### Q-RPM-207 · The reader of a package charges its header, its lists and its paths, until the request ends

Status: **Decided by the development agent on 2026-12-23** (package SRF-RPMHDR-1) — selected from the options below; it stands until the
owner objects. **Built:** `Read` of [rpmfile.go](../../../internal/formats/rpm/rpmfile/rpmfile.go), `listCost` of
[header.go](../../../internal/formats/rpm/rpmfile/header.go), over
[Q-ARCH-1080](../architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts).

Context: the bounds hold one package; uploads at the same time add up unseen. A string takes 16 bytes in a list beside its own, so a
header of short values reads into many times its size. Measured once (2026-12-23, `darwin/arm64`, Go 1.27.5, the GC off) [V]; the last
two columns are computed:

| Header | Size | Allocated | Kept in the package | Charged by (a) | Charged by (b) |
|---|---|---|---|---|---|
| A debug package of 60,000 files | 6.2 MiB | 26.5 MiB | 6.9 MiB | 11 MiB | 20 MiB |
| Five dependency lists of 1,000,000 empty names | 28.6 MiB | 446 MiB | 191 MiB | 29 MiB | 410 MiB |

| Option | For | Against |
|---|---|---|
| (a) The declared size before the header is read, the joined paths before they are made | Two charges | A header of short values holds seven times its charge |
| (b) As (a), and the lists by the counts of the index before they are read (chosen) | The guard sees what a dense header holds | A list Quader does not read is charged too |
| (c) A fixed multiple of the declared size | One charge | 15 times covers the dense header and overcharges every real one |

**Choice:** (b). Nothing is given back before the request ends: the package holds copies of what the header held until its answer is
written. The table of the index is not charged; a real header has about a hundred entries, a million take some 60 MiB while the header is
read. A job gives it back package by package: the description of a remote's files and the check of a header's signature each hold a part of
the run's ticket ([Q-ARCH-179560](../architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)). **Applied in the spec:** R-RPM-003.

### Q-RPM-208 · An uploaded package's architecture is of letters, digits and underscores

Status: **Decided by the development agent on 2026-12-23** (package SRF-HOST-1) — selected from the options below; it stands until the
owner objects. **Built:** `checkVersion` and `publish` of [upload.go](../../../internal/formats/rpm/upload.go).

Context: `deploy` is decided on the name, version and release the file name says (Q-RPM-42), and the name splits at its last dot, before
the architecture. With the architecture `noarch.` the file name `hello-1.0-1.noarch..rpm` named no package, so nothing was decided and the
package was stored; with `no.arch` the name splits elsewhere than the header's fields.

| Option | For | Against |
|---|---|---|
| **(a) The architecture is of letters, digits and `_` (chosen)** | The file name splits one way only, so the package decided is the package stored | `hppa1.0`, `hppa1.1`, `hppa1.2` and `hppa2.0`, the PA-RISC names, are refused |
| (b) Refuse a dot at the end alone | PA-RISC's names pass | `hello-1.0-1.hppa1.1.rpm` splits into the release `1.hppa1` and the architecture `1`: another version than the header's is decided |
| (c) Decide again on the header's fields after the body | Any architecture | The body of a refused upload is read; two decisions on two names |

**Choice:** (a) Letters, digits and `_`, else `422` `rpm_malformed`. Every other architecture of the tables of rpm 4.20.1 and 6.1.0
(`rpmrc`, 134 and 138 names) fits [V]. A path whose file name names no package is refused with `rpm_file_name` whatever the header says.
**Applied in the spec:** R-RPM-004, R-RPM-009. What the host refuses behind it:
[Q-ARCH-1580](../architecture.md#q-arch-1580--a-commit-needs-an-allowed-decision-on-its-path-or-its-package).

### Q-RPM-209 · What the rows of a `primary` keep is bounded by their sum

Status: **Decided by the development agent on 2026-12-23** (package SRF-RPMMETA-1) — selected from the options below; it stands until the
owner objects. **Built:** `ReadPrimary`, `KeptBytes` and `done` of [upstream.go](../../../internal/formats/rpm/repodata/upstream.go), `merge`
of [virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go), `Expose` of
[expose.go](../../../internal/formats/rpm/build/expose.go), `checkVersion` of [upload.go](../../../internal/formats/rpm/upload.go).

Context: `primary` is streamed, but its rows are kept until the file is read: by the parse of a remote, by the merge of a virtual and by
the names it asks the rules for. Each value had a bound of 64 KiB and their sum none but the file's 4 GiB, which a compressed file of under
a megabyte reaches [I].

| Option | For | Against |
|---|---|---|
| **(a) A bound on the sum where a package is handed over, 256 MiB of texts and 256 bytes a package, beside the lengths of a package's values (chosen)** | One rule for the three places that keep the values; the parse stays outside the transaction | Up to 256 MiB for one read at the bound; 2,000,000 packages no longer fit |
| (b) The rows of each batch written inside the one replacing transaction | Constant memory in the parse | The transaction is open while up to 4 GiB are decompressed and parsed; the virtual's maps stay unbounded |
| (c) Generations of rows, as a Debian remote keeps | Constant memory, short transactions | A second reader of the rows for a size no real repository has |

**Choice:** (a).

| Bound | Value | Fedora 43 `Everything`, 77,664 packages [V, measured 2026-12-23] |
|---|---|---|
| A location | 1,024 bytes | 121 at most |
| An architecture | 64 bytes | 6 at most |
| The epoch | 10 bytes, the digits of a number of 32 bits | 61 at most, with the two below |
| The version, the release, each | 256 bytes | |
| The sum of the rows | 256 MiB, some 640,000 such packages | 32.6 MB, 163 bytes of text a package; the merge's own maps take 47 MB |

- **The members of a virtual's root share the sum**, counted over the packages the merge takes, each with its member path (Q-RPM-114530).
  Past it the refusal names the members with what each adds. The read of the member that passed it goes on without keeping anything, and one
  that passes the bound by itself is named alone. A local member's root holds at most half of it (Q-RPM-4250).
- **What Quader writes reads back.** An upload is held to the same lengths, and its entries to the readers' bounds of a token and of an
  element (Q-RPM-2900); before, an architecture of up to 245 bytes passed. The cut for an endpoint (R-RPM-029) reads published files and keeps one
  checksum a package: it has the bound of a location, which a virtual's holds with its member path (Q-RPM-114540), and none on the sum. The 2,000,000 elements of a file bound it, and the files whose elements are no packages.

**Applied in the spec:** R-RPM-004, R-RPM-009, R-RPM-016, R-RPM-019, R-RPM-029.

### Q-RPM-210 · A modules file is read one bounded document at a time

Status: **Decided by the development agent on 2026-12-23** (package SRF-RPMMETA-1) — selected from the options below; it stands until the
owner objects. **Built:** `eachModule` and `MergeModules` of [modules.go](../../../internal/formats/rpm/repodata/modules.go), `attached` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go).

Context: the YAML module builds the tree of a document before anything of it can be judged. A list of 200,000 entries in 400 KB allocated 49
MiB [V], so an upload of 16 MiB takes some 2 GiB and a member's file of 256 MiB sixteen times that [I]. Decoding the tree compared every key
of a mapping with every other: 12 s for 50,000 keys [V, measured 2026-12-23].

| Option | For | Against |
|---|---|---|
| **(a) One reader for the upload and the merge: line by line to the next marker, 4 MiB and 100,000 indicators a document, the tree charged and dropped before the next (chosen)** | At most one tree, charged as 81 MiB at the bound; a member's file is never held whole | A document above the bound is refused |
| (b) A bound on the file alone | No new number | The largest distribution's file has 3.9 MB in 593 documents; one dense document of that size is still a tree of some 480 MiB [I] |
| (c) A reader of YAML events without a tree | No tree | The YAML module exports none |

**Choice:** (a). The largest documents of real files, read once on 2026-12-23 [V]:

| File | Size | Documents | Largest | Most indicators |
|---|---|---|---|---|
| CentOS Stream 8, AppStream | 3.9 MB | 593 | 57 KB | 1,700 |
| CentOS Stream 9, AppStream | 485 KB | 122 | 11 KB | 395 |
| Fedora 38, Modular | 309 KB | 95 | 57 KB | 1,816 |

- The kind and the values of the identity are read as they are written, as libmodulemd reads them [I]: `1.10` and `1.1` are two streams, where
  their numbers were one. A mapping, a list, an alias or a merge key there is refused, and one of them named twice.
- A document is UTF-8 and holds no second one behind a marker the reader does not take for one (`...` and a space), which would reach the
  merged file unread.
- An identity is kept as its SHA-256, so a document of an unknown kind is not held a second time.

**Applied in the spec:** R-RPM-011, R-RPM-020.

### Q-RPM-212 · A repository whose metadata send its clients to another server is refused

Status: **Decided by the development agent on 2026-12-24** (package SRF-RPMBASE-1) — selected from the options below; it stands until the
owner objects. **Built:** `checkPair` of [remote_snapshot.go](../../../internal/formats/rpm/remote_snapshot.go), `readRepoMD` and `PrepareFill`
of [remote.go](../../../internal/formats/rpm/remote.go), `InspectFill` of
[remote_addresses.go](../../../internal/formats/rpm/remote_addresses.go), `ReadPrimary` of
[upstream.go](../../../internal/formats/rpm/repodata/upstream.go).

Context: `createrepo_c --baseurl` writes an `xml:base` into the `location` of every package, and dnf then takes the package from that
server. A remote passed the file on unchanged (Q-RPM-18) and left such a package out of its rows, so the lists, the digest check and the
gates saw nothing of what the client installed. The same holds for an absolute `href` and for a base in `repomd.xml`. Conda refuses its
like ([Q-CONDA-43](conda.md#q-conda-43--a-classic-index-that-names-a-base_url-is-refused-until-the-built-index-exists)).

| Option | For | Against |
|---|---|---|
| **(a) Refuse the file with the reason (chosen)** | The metadata are signed and passed byte for byte, so they cannot be changed; where clients reach only Quader, such a repository did not work before either, and the refusal is the first answer that says why | A repository built with `--baseurl` is not served through Quader (H-4986) |
| (b) Rewrite the metadata and sign them with Quader's key | Such a repository works | Gives up Q-RPM-18 for every client that checks the distribution's key; a build per remote root, and a fetch from a host the upstream names |
| (c) Pass it on and show a warning | Nothing breaks | The rules, the digest check and the log stay skipped |

**Choice:** (a). From which server each client took the file, run once on 2026-12-24 with dnf 4.20.0 (AlmaLinux 10), dnf5 (Fedora 45) and
zypper 1.14.102 (Leap 16.0) against two local servers [V-run]:

| The metadata | dnf 4 | dnf5 | zypper |
|---|---|---|---|
| an `xml:base` in `primary` | the other | the other | the repository |
| an absolute `href` in `primary`, also written with character references | the other | the other | the repository, `404` |
| an `xml:base` in `filelists` | the other | the other | not taken from it |
| an `xml:base` in `other` | not loaded | the other | the repository |
| an `xml:base` in `repomd.xml` | the other, for the metadata | the other, for the metadata | the repository |
| a delta's `filename` or `location` in `prestodelta` | the other | not run | not run |
| `primary` in UTF-16 | read | read | the repository |
| `primary` outside `repodata/` | read | read | read |

- **Every `location` of `repomd.xml` is a metadata file of the root's `repodata/`**, since a client reads the lists wherever they lie and
  only these files are examined.
- None of the repositories of the six presets, nor Docker's, is refused (Q-RPM-213).

**Applied in the spec:** R-RPM-015, R-RPM-016, R-RPM-019.

### Q-RPM-213 · A metadata file is examined by a scan for the one element, while it is fetched

Status: **Decided by the development agent on 2026-12-24** (package SRF-RPMBASE-1) — selected from the options below; it stands until the
owner objects. **Built:** `CheckAddresses` of [addresses.go](../../../internal/formats/rpm/repodata/addresses.go), `InspectsFill`,
`StreamsFill` and `InspectFill` of [remote_addresses.go](../../../internal/formats/rpm/remote_addresses.go).

Context: Q-RPM-212 needs every file of `repodata/` examined before a client has it whole. The parse of `primary` runs in a job after the
client, and `filelists` and `other` are not parsed at all.

| Option | For | Against |
|---|---|---|
| **(a) A scan of the decompressed stream, tag by tag, for a `location` and a delta's `filename` (chosen)** | Seconds for the largest file; refuses no file for its prefixes or lengths | A small reader of its own, which must read at least what a client reads |
| (b) The XML reader of the parse | No new code | Its rules (Q-RPM-38) would refuse files clients read today |
| (c) The background parse alone | Nobody waits | It comes after the client |

**Choice:** (a). A file whose name carries its digest streams to the client that leads its fetch, and a refusal comes before its last bytes
([Q-REPO-726](../repositories-and-proxy.md#q-repo-726--the-streamed-first-answer-of-a-miss-passes-the-gate-of-its-digest-before-its-tail)):
that client receives a cut transfer, every later request the `502`. Any other file is examined before a byte leaves.

- **At least as wide as a client.** An element and an attribute count by their name without the prefix. Refused is what could make a client
  read another text: an encoding other than UTF-8 or ASCII, an internal subset of a document type declaration, a reference nothing defines,
  an attribute named twice, a file cut short. A declaration without an internal subset passes; the group files of the distributions have one.
- **Memory:** 64 KiB beside the decoder's window; the file may decompress to 4 GiB, as for the parse.

Every file `repomd.xml` names, read once on 2026-12-24 on an Apple M1 Ultra, the `_db` and `_zck` forms left out [V, measured]: none refused.

| Repository (x86_64) | Largest files | Decompressed | Decompressing alone | With the scan |
|---|---|---|---|---|
| Fedora 43 `Everything` | `primary`, `filelists` | 191 MB, 875 MB | 0.19 s, 0.38 s | 1.2 s, 2.1 s |
| openSUSE Tumbleweed `oss` | `primary`, `filelists` | 176 MB, 761 MB | 0.09 s, 0.33 s | 0.5 s, 1.4 s |
| AlmaLinux 10 BaseOS | `primary` | 129 MB | 0.29 s | 0.5 s |
| Rocky Linux 10 BaseOS | `primary` | 93 MB | 0.20 s | 0.3 s |
| CentOS Stream 10 BaseOS | `primary` | 58 MB | 0.02 s | 0.1 s |
| EPEL 10 `Everything` | `filelists` | 205 MB | 0.10 s | 0.4 s |
| Docker CE, CentOS 10 | `filelists` | 0.9 MB | under 0.01 s | under 0.01 s |

**Applied in the spec:** R-RPM-016.

### Q-RPM-214 · The zchunk form of a list is read, by a reader of its own

Status: **Decided by the development agent on 2026-12-24** (package SRF-RPMZCK-1) — selected from the options below; it stands until the
owner objects. **Built:** `newZchunk` of [zchunk.go](../../../internal/formats/rpm/repodata/zchunk.go), `ZstdPieces` of
[zstdpieces.go](../../../internal/formats/untrusted/zstdpieces.go), `Lists` and `IsList` of
[upstream.go](../../../internal/formats/rpm/repodata/upstream.go), `readPrimary` of
[remote_parse.go](../../../internal/formatdata/rpm/remote_parse.go).

Context: Fedora's `repomd.xml` names `primary_zck`, `filelists_zck` and `other_zck` beside the lists. dnf5 and zypper read those and dnf 4 does
not [V-run], and the scan of Q-RPM-213 could not.

| Option | For | Against |
|---|---|---|
| **(a) Read it (chosen)** | The refusal of Q-RPM-212 holds for Fedora's own clients | A reader of a further binary format |
| (b) Refuse a root that names one | No code | Fedora is a preset, and would stop working |
| (c) Leave the gap | Nothing to build | It is open exactly where only TLS protects the metadata (H-4001) |

**Choice:** (a). A fourth way, answering `404` for these files so that the client takes the plain ones, does not work: dnf5 5.4.6 and zypper
1.14.102 leave a repository out whose `primary_zck` is a `404` or a `502`, and do not ask for `primary` [V-run, 2026-12-24].

| Part of the file | What is held |
|---|---|
| Header | at most 8 MiB, held whole, its checksum verified before a field is read |
| Index | exactly the chunks it counts; their contents together within the 4 GiB of the file |
| Dictionary | at most 1 MiB, in Zstandard's own format |
| A chunk | streamed; one Zstandard frame that declares the size and the dictionary the file gives it, a window of at most 64 MiB; its checksum |
| The data | their checksum, and nothing behind them |

- **What `createrepo_c` and `zck` write by default is read, the rest is refused:** streams, optional elements, checksums of uncompressed
  chunks, uncompressed chunks, signatures, a detached header. A client that reads one of them would read what Quader did not.
- **A frame states its dictionary.** The reference decoder takes the file's dictionary for a frame that names none, the Zstandard module
  decodes it without one, to another text [I, both read].
- **A frame is held to the window it declares,** not to the one its content needs as a conda package's is
  ([Q-ARCH-1598](../architecture.md#q-arch-1598--a-packages-zstandard-tar-is-held-to-the-window-its-content-needs)): a chunk's size is known
  when it is written, and no frame of the files below declares more than 64 MiB [V].
- **A list in the zchunk form alone is read** by the parse and by a virtual repository's merge; where both are named, the plain form is. An
  offline remote that stores `primary_zck` alone is parsed from it. Where both are named they have to be one text
  ([Q-RPM-216](#q-rpm-216--the-two-forms-of-primary-are-held-to-one-checksum-of-the-lists-text)).

Fedora's files, read once on 2026-12-24 on an Apple M1 Ultra [V, measured]: each decompresses to the `open-checksum` its `repomd.xml` names,
which for a release is that of the plain list too, and none names another server.

| Tree (x86_64) | List | Size, decompressed | Chunks, header | Dictionary | With the scan |
|---|---|---|---|---|---|
| 43 `Everything` | `primary` | 36 MB, 191 MB | 28,025, 0.56 MB | none | 0.7 s |
| 43 `Everything` | `filelists` | 59 MB, 875 MB | 28,036, 0.57 MB | none | 1.7 s |
| 43 updates | `primary` | 8 MB, 83 MB | 8,034, 0.16 MB | 110 KiB | 0.3 s |
| 43 updates | `filelists` | 31 MB, 518 MB | 8,044, 0.16 MB | 110 KiB | 1.1 s |
| Rawhide `Everything` | `primary` | 22 MB, 199 MB | 29,931, 0.60 MB | 110 KiB | 0.7 s |
| Rawhide `Everything` | `filelists` | 55 MB, 864 MB | 29,939, 0.60 MB | 110 KiB | 1.9 s |

**Applied in the spec:** R-RPM-016.

### Q-RPM-215 · A metadata file in a compression Quader does not read is refused

Status: **Decided by the development agent on 2026-12-24** (package SRF-RPMZCK-1) — selected from the options below; it stands until the
owner objects. **Built:** `CheckAddresses` of [addresses.go](../../../internal/formats/rpm/repodata/addresses.go).

Context: with zchunk read, `.lzma` is the one extension libsolv decompresses and Quader does not. Such a file was refused as a list of
packages and passed on as anything else, so a `prestodelta.xml.lzma` could send dnf 4 to another server unseen. dnf 4.20.0 and dnf5 5.4.6 read
lists compressed so [V-run, 2026-12-24]; for `prestodelta` it follows from libsolv's source [I].

| Option | For | Against |
|---|---|---|
| **(a) Refuse it (chosen)** | No file of `repodata/` passes because Quader could not open its compression | A root that names one serves without that file: `502` for it |
| (b) Read it | Nothing refused | A further decoder for a format `xz` replaced in 2009; no repository of the presets has such a file |
| (c) Pass it on | Nothing to build | The gap stays |

**Choice:** (a). **Applied in the spec:** R-RPM-016.

### Q-RPM-216 · The two forms of `primary` are held to one checksum of the list's text

Status: **Decided by the development agent on 2026-12-24** (package SRF-RPMZCKSAME-1) — selected from the options below; it stands until the
owner objects. **Built:** `Named` of [upstream.go](../../../internal/formats/rpm/repodata/upstream.go), `CheckAddresses` of
[addresses.go](../../../internal/formats/rpm/repodata/addresses.go), `InspectFill` and `PrepareFill` of
[remote_addresses.go](../../../internal/formats/rpm/remote_addresses.go) and [remote.go](../../../internal/formats/rpm/remote.go).

Context: the rows of a remote say which packages its root lists. The parse reads one form of `primary`, a client may take the other
(Q-RPM-214), and nothing held the two to be one list.

**What makes them one list, and what a root that breaks it is answered**

| Option | For | Against |
|---|---|---|
| **(a) Each form's text is held at its fill to one checksum `repomd.xml` states for the list; the form that is another text is `502` (chosen)** | Two texts of one checksum are one text, whatever else the upstream states; the other form, the rows and `repomd.xml` stay | A root that contradicts itself shows when the form is asked for, not in the connection test |
| (b) `repomd.xml` is refused unless both forms state one `open-checksum`, and each is held to its own | The connection test shows it | Adds nothing to (a), and refuses a whole root that states one text in two types or leaves one value out; the reader of `repomd.xml` serves local and virtual repositories too |
| (c) The two `open-checksum` are compared, the texts are not | No hash | The upstream writes both |
| (d) The rows are the union of both forms | Nothing refused | Fedora's zchunk form, 8 to 36 MB, downloaded at every change; it acts after the client |
| (e) A `repomd.xml` without the zchunk entries | One form | The remote passes `repomd.xml` byte for byte (Q-RPM-18) |
| (f) Quader hashes both texts and compares them | Needs no word of the upstream | Needs both forms fetched, or a stored hash of each file |
| (g) Leave it | Nothing to build | Quader vouches for a list the client may not have read |

**Which lists**

| Option | For | Against |
|---|---|---|
| **(a) `primary`, where a root names both forms (chosen)** | The rows, the digests and the shadowing check come from `primary` alone; with one form there is one file | `filelists` and `other` may differ between their forms; Quader decides nothing by them |
| (b) `filelists` and `other` too | No exception | Protects nothing Quader decides, for another pass over 875 MB of Fedora's |
| (c) Every file with an `open-checksum` | The most general | Refuses Fedora's `group_zck`, whose `open-checksum` is that of the compressed `group` file [V, 9 of 9 roots] |

**A form stored while no snapshot held it**

| Option | For | Against |
|---|---|---|
| **(a) Not held, a stated gap (chosen, H-5002)** | The rule holds for every root in its normal course; what is lost is a row, while the delivery rules and the vulnerability gate go by the package's header | The rule does not reach such a form |
| (b) The parse reads every stored form of a changed snapshot too | Such a form is removed later | Up to 36 MB from the object store per change, and the first client after it is still served the stored form |
| (c) The check is bound to the snapshot as the request began | Closes the delayed download | Changes the contract between the remote engine and every format |

**Choice:** (a), (a) and (a). What a remote answers for a root that names both forms, the same under a name with its digest and without;
`repomd.xml` is `200` in every row:

| The text, and the `open-checksum` stated | `primary` | `primary_zck` |
|---|---|---|
| one text, stated for both, in one type or two | served | served |
| one text, none or a wrong one for `primary_zck` | served | served |
| one text, none Quader reads for `primary` | served | served |
| two texts, each its own | served | `502` |
| two texts, both that of `primary` | served | `502` |
| two texts, both that of `primary_zck` | `502` | served |
| none for either, or MD5 | served | `502`, nothing says that the two are one list |

- **An honest root cannot fail it:** createrepo_c computes each `open-checksum` from that form's own content [I, read].
- **A client that asks for the refused form leaves the repository out:** dnf5 5.4.6 and zypper 1.14.102 name the file and its `502`
  [V-run, 2026-12-24].
- **The parse is unchanged:** it reads through the remote, so the form it fetches is held.
- **Cost:** one hash in the pass of Q-RPM-213, 0.08 s of one core per form for the 191 MB of Fedora 43's `primary` with SHA-256, 0.15 s with
  SHA-512 [V, measured on an Apple M1 Ultra].

Real repositories, read once on 2026-12-24 [V]: of 75 roots, 11 name zchunk forms, all Fedora's, and their 33 pairs state one value each.
Both forms of ten of Fedora's roots (44, 45, their updates and Rawhide, x86_64 and aarch64; 71 to 199 MB of text) pass the check, and through a
remote of 45 and its updates dnf5 read the metadata and installed a package [V-run].

**Applied in the spec:** R-RPM-015, R-RPM-016.

### Q-RPM-217 · The SQLite form of a list is passed on as named, not read

Status: **Decided by the development agent on 2026-12-24** (package SRF-RPMPRIMARYDB-1) — selected from the options below; it stands until the
owner objects. **Built:** nothing new; the behaviour is that of `CheckAddresses` of
[addresses.go](../../../internal/formats/rpm/repodata/addresses.go), `BeforeArtifact` and `PrepareFill` of
[remote.go](../../../internal/formats/rpm/remote.go), held by `TestR_RPM_016_TheSQLiteFormOfAListIsPassedOnAsNamed`.

Context: a `repomd.xml` may name its lists a second time as SQLite databases: `primary_db`, `filelists_db` and `other_db`. Each is a whole list
with columns of its own for a package's name, version, checksum and location. Of 75 real roots 47 name all three, 23 of them roots of four
presets (Rocky Linux, AlmaLinux, Fedora, EPEL) [V, counted on 2026-12-24]. What Quader decides about a package it decides from the XML list
alone: whether its file lies on another server, a remote's rows, the shadowing check, the digest of its fill, a virtual repository's merge. Its
own roots name no database (Q-RPM-5).

**What a remote does with these files**

| Option | For | Against |
|---|---|---|
| **(a) Pass them on as `repomd.xml` names them, held to their name and checksum, and state the gap (chosen)** | No client of R-RPM-023 reads them to install a package, find a file or show a changelog [V-run]; no real root changes; `dnf reposync --download-metadata` gives a whole copy; `repomd.xml` keeps its bytes and its signature | A second list goes through Quader unread (H-5022) |
| (b) Refuse them, `502` | Nothing unread passes in this form | `dnf reposync --download-metadata` of dnf 4 and dnf5 fails where a root names them [V-run], 47 of 75 |
| (c) A `repomd.xml` without the three entries | The served root looks like Quader's own | Gives up Q-RPM-18, as option (e) of Q-RPM-216 would; 18 of the 47 roots are signed, all six of Rocky Linux and AlmaLinux among them, and their signature would no longer fit |
| (d) Read `primary_db` and hold it to the XML list | The form would be as checked as the XML list, for any client; none of 29 real roots compared (77,392 packages) would be refused [V] | A reader of a database file that has to read at least as widely as the client's own (Q-RPM-213), over a file spooled decompressed (69 MB for Rocky Linux 8 AppStream [V]), after the XML list was fetched and parsed; all for a client Quader does not serve |

**For which clients Quader says that it examined what they read**

| Option | For | Against |
|---|---|---|
| **(a) The clients of R-RPM-023 (chosen)** | Keeps Q-RPM-5; true for every client the e2e set runs | An older yum can still read a remote, and only the pages say what it reads there |
| (b) Every client that can read a remote's bytes | No exception | Needs option (d) above, and serves that client through a remote alone: a local or virtual repository has no database and writes zstd |

**How it is held**

| Option | For | Against |
|---|---|---|
| **(a) A unit case over a database createrepo_c wrote (chosen)** | The cheapest tier that shows it: a later tightening of the scan that refuses such a file fails it | One more fixture, 2.4 KB |
| (b) The row of `TestR_RPM_016_AListThatIsNoXMLIsRefused` alone | Nothing to add | Placeholder text; no compression, no checksum |
| (c) `dnf reposync` in the e2e set | The real command | Seconds of a leg for what the unit tier shows |

**Choice:** (a), (a) and (a). The question was who reads the form, and no client Quader serves does. The zchunk form was the opposite case, so it
got a reader (Q-RPM-214). Options (b) and (c) take away something that works today; (d) is a large reader for a client Quader does not serve. A
decision to serve clients older than RHEL 8 would change the answer, and would start at Q-RPM-5.

What each client made a remote store, run once on 2026-12-24 through Quader against a root of one package that `createrepo_c --database` wrote
[V-run]:

| Client | Command | Databases stored |
|---|---|---|
| dnf 4.20 (AlmaLinux 10), dnf5 5.4.6 (Fedora 45) | `dnf install`, `dnf provides <file>`, `dnf repoquery --changelogs` | none |
| zypper 1.14.102 (Leap 16.0) | `zypper install`, `zypper search --file-list <file>` | none |
| dnf 4.20, dnf5 5.4.6 | `dnf reposync --download-metadata` | the three; the copy's files have the digests of their names |

**Applied in the spec:** R-RPM-016, R-RPM-023, Q-RPM-215.

### Q-RPM-680 · Of the other files of a tree a remote serves only what Quader has read as what it is

Status: **Decided by the development agent on 2026-12-25** (package SRL-RPMFILES-1) — selected from the options below; it stands until the
owner objects. **Built:** [remote_files.go](../../../internal/formats/rpm/remote_files.go), called by `AcceptResponse` and `PrepareFill` of
[remote.go](../../../internal/formats/rpm/remote.go); unit `TestR_RPM_015_ARemoteServesOfOtherFilesOnlyKeysAndTheTwoTextFiles`,
`TestR_RPM_015_TheTypeOfATreesFileIsQuaders`; integration, the first subtest of `rpmremote` and one of `rpmvirtual`.

Context: Q-RPM-34 let a remote pass every file of its tree. Such a file is a document, and the malware gate asks about downloads
([malware-scanning.md](../malware-scanning.md) R-MAL-013), so it reached a client unscanned, also where only checked content is served. An
installer's image, the reason given for it, does not come through: a document ends at 16 MiB.

| Option | For | Against |
|---|---|---|
| **(a) Key files known by their content, `.treeinfo` and `.discinfo` by their name; the rest is `404` (chosen)** | One rule whatever the gate's setting, at the one place a remote's route and a virtual's read of a remote member both pass; no key file a client asks for is refused for its name | A key file in the binary form is refused; the text beside a block is not passed on (Q-RPM-1871) |
| (b) The same, the key files by a list of names | Decided before the upstream is asked | Vendors name them freely (`gpg`, `GPG-KEY-elasticsearch`); any small file under such a name passes |
| (c) Refuse the other files only where the gate is strict | Nothing changes elsewhere | They stay unscanned everywhere else; a mark in the contract for one format |
| (d) Store them as scanned items | Everything stays reachable | These files change under their name; an item never does |

**Choice:** (a). The `404` names the generic remote, which serves any file of the tree, scanned and gated. 28 published files of
distributions and vendors were read with this rule on 2026-12-25 [V]: the 27 armored ones pass, one binary keyring of a project's website,
which lies in no tree, does not; the four `.treeinfo` and `.discinfo` of Rocky Linux, AlmaLinux and CentOS (45 bytes to 3.2 KB) pass. The
engine remembers a refusal only of a `502`, so each request of a refused path asks the upstream again and reads at most 256 KiB.
[Q-RPM-6120](#q-rpm-6120--a-remote-serves-of-an-upstreams-repodata-only-what-repomdxml-names-and-reads-the-key-and-the-attached-documents)
holds the files of `repodata/`, the key there and the attached documents to the same rule.
**Applied in the spec:** R-RPM-014, R-RPM-016, Q-RPM-34, Q-RPM-54, Q-RPM-71.

### Q-RPM-1750 · A package's entries are written straight into their frames

Status: **Decided by the development agent on 2026-12-25** (package SRF-RPMREPO-1) — selected from the options below; it stands until the
owner objects. **Built:** `Render` of [render.go](../../../internal/formats/rpm/repodata/render.go), `frameOf` of
[files.go](../../../internal/formats/rpm/repodata/files.go), the lists of [deps.go](../../../internal/formats/rpm/repodata/deps.go); unit
`TestR_RPM_005_AnEntryIsNeverHeldUncompressed`.

Context: the three entries were built whole and then compressed. An escaped byte takes up to five, and each dependency was held twice
more before it was written. Allocated by the renderer alone, measured once (2026-12-25, `darwin/arm64`) [V]:

| Package | Before | With (a) |
|---|---|---|
| 128 files of 64 KiB below a `bin/` directory, every byte escaped: two entries of 40 MiB; refused since Q-RPM-2900 | 274 MiB | 6 MiB |
| Five dependency lists of 1,000,000 entries | 4.9 GiB | 6 MiB |
| 60,000 files at usual lengths | not measured | 7 MiB, a frame of 345 KB |

| Option | For | Against |
|---|---|---|
| (a) Each entry through a streaming encoder with a window of 2 MiB, each dependency made as it is written (chosen) | What rendering holds does not grow with the entries; below 128 KiB an entry's frame is the same, byte for byte | A larger entry's frame no longer states its content's size, as `createrepo_c`'s do not, and is about 1 % larger than at 8 MiB |
| (b) The same with the encoder's own window of 8 MiB | The smallest frames | Four times the memory for each upload at a time and for each reader of the frame |
| (c) A charge to the memory guard for the entries | No change of the renderer | An upload that is alone is not stopped by it; a real one is charged for what (a) does not hold |
| (d) A smaller bound on the paths | One number | Refuses packages the header's bound lets in, and leaves the dependencies |

**Choice:** (a). At 1 MiB the frame of the 60,000 files is 7 % larger than at 8 MiB. Still in memory, in the header's proportion: the sets
of provided names, of the files of `primary` and of requirements seen, by which `createrepo_c`'s rules leave requirements out. dnf 4.7,
dnf 4.20, dnf5 5.4.6 and zypper 1.14.102 read a root whose package of 20,000 files has such frames [V]. A change of the folder depth
moves an entry the same way (`RelocatePrimary`, Q-RPM-2900). **Applied in the spec:** R-RPM-005, Q-RPM-206.

### Q-RPM-2900 · An entry is held to its readers' bounds while it is written

Status: **Decided by the development agent on 2026-12-25** (package SRF-RPMSELFREAD-1) — selected from the options below; it stands until
the owner objects. **Built:** `entryWriter` of [entry.go](../../../internal/formats/rpm/repodata/entry.go), `Limits` and `EntryBytes` of
[stream.go](../../../internal/formats/rpm/repodata/stream.go), `Render`, `RelocatePrimary` of
[attached.go](../../../internal/formats/rpm/repodata/attached.go), `Expose` of [expose.go](../../../internal/formats/rpm/build/expose.go); unit
`TestR_RPM_005_WhatRenderWritesEveryReaderReads`, `TestR_RPM_005_AnEntryLeavesRoomForItsLocation`, `TestR_RPM_009_WhatAnUploadRefuses`,
`TestR_RPM_029_AMembersLargestElementIsStillCut`.

Context: the readers of a root's lists refuse a token above 256 KiB and a package element above 64 MiB. The renderer did not know the two
numbers, and a value within the header's 64 KiB can pass the first once it is escaped. Such a package was stored, and a virtual repository
above it, the cut for an endpoint with rules (R-RPM-029) and a remote that points at the repository then refused the whole list.

**Where the rule is enforced**

| Option | For | Against |
|---|---|---|
| **(a) The renderer counts each entry as the readers count it, by their `Limits` (chosen)** | No memory, no second pass; one source of the numbers; a refusal while the publisher still holds the package | The readers' other rules hold by how an entry is written; a unit test reads entries at each bound with the real readers |
| (b) The upload reads its entries back before it stores them | Covers a rule added to the readers later | An element is held whole while it is read, up to 64 MiB an upload, and every upload pays for a second decoding |
| (c) Store it, and leave the package out of the virtual, the cut and the page | No upload is refused | A package missing without a word makes a client install another one |
| (d) Raise the readers' bounds | No upload is refused | The header lets in entries of several hundred MiB, and the merge copies an element twice |

**The numbers**

| Option | For | Against |
|---|---|---|
| **(a) The readers' own, an entry less 2 KiB (chosen)** | No new number. The 2 KiB hold what Quader adds later: a location of 1,024 bytes after a change of the folder depth, `members/<member tag>/` in a virtual | A file list at the bound of Q-RPM-206 no longer uploads, for its markup |
| (b) The entry counted with its longest location | Exact to the byte | A rule that takes a paragraph, for 2 KiB |
| (c) A lower bound of an entry, 16 or 32 MiB | A smaller worst case | The largest real entry has 14.6 MiB; a header at its bound holds twice that package's files |
| (d) A bound on a value's escaped form in the header's reader | Refused before rendering | The header's reader would have to know how a list escapes and which values share a token |

**The answer**

| Option | For | Against |
|---|---|---|
| **(a) `422` `rpm_malformed` with a sentence that names the part and the bound (chosen)** | The code of every other bound of a package | "Malformed" for a package rpm installs; the sentence carries the meaning |
| (b) A code of its own | Says what it is | A second code for one bound among several |
| (c) `413` `payload_too_large` | A size | The file is not too large, and that answer names the repository's limit |

**Whom it reaches**

| Option | For | Against |
|---|---|---|
| **(a) An upload into a local repository, the one write that renders (chosen)** | A remote serves what its upstream serves; a restore and a reindex use what is stored | A package taken out of a remote meets the rule when it is uploaded |
| (b) A remote's fetched package too | One rule for every class | A remote would refuse a package its upstream lists, for a list it does not write |

**Choice:** (a) in each. No package a build tool is known to make comes near. Fedora 43 `Everything`, 77,664 packages, a byte count over the
three lists [V, measured 2026-12-25]:

| List | Largest entry | Largest token |
|---|---|---|
| `primary` | 1,739,576 bytes (`kernel-debug-core`, 16,846 dependencies) | 42,745 bytes, a description |
| `filelists` | 15,303,801 bytes (`gstreamer1-doc`, 136,619 files) | 316 bytes |
| `other` | 42,237 bytes (`microcode_ctl`) | 11,426 bytes, a changelog entry with its author |

- **The margin** is a factor of 4.4 for an entry and of 6 for a token. Without escaped characters no token reaches the bound: the longest
  are two header strings, 128 KiB. A package of 290,000 files, about what a header holds, fits while its paths average below some 214 bytes.
- **The cut for an endpoint** reads what a virtual's merge wrote. An element of a remote member at the reader's bound grows where its
  location is written anew, by the member path and by escapes the upstream did not need; `Expose` takes that much more.
- **A remote's lists** keep the readers' numbers (R-RPM-016); past them a package is left out (Q-RPM-9710). The sum of a root's entries is held by Q-RPM-4250.

**Applied in the spec:** R-RPM-002, R-RPM-005, R-RPM-009, R-RPM-029, Q-RPM-206, Q-RPM-209, Q-RPM-1750.

### Q-RPM-4250 · A local root lists no more than Quader's readers take of one root

Status: **Decided by the development agent on 2026-12-25** (package SRF-RPMROOTSUM-1) — selected from the options below; it stands until
the owner objects. **Built:** `RootLimits`, `RootSums` and `Excess` of [root.go](../../../internal/formats/rpm/repodata/root.go), `RootTakes`,
`rootTakes`, `holdRoot` and `depthFits` of [bounds.go](../../../internal/formatdata/rpm/bounds.go), the sums of migration
[00361_rpm_root_sums.sql](../../../internal/meta/postgres/migrations/00361_rpm_root_sums.sql), `data` and `merge` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go); tests: R-RPM-009, R-RPM-012, R-RPM-013, R-RPM-021.

Context: the readers of a root's metadata (a virtual's merge, the cut for an endpoint with rules, a remote that points at the repository)
hold a whole list to bounds of memory and time, and Q-RPM-2900 holds each entry to them. Nothing held the sum: a root whose packages pass a
bound together was published on, and those readers refused it, without a word to the publisher.

**What holds a root to the readers**

| Option | For | Against |
|---|---|---|
| **(a) The sums kept with the root, and a refusal at each write that adds to it (chosen)** | The publisher holds the package and reads what helps; no reader changes; one row read per write, no list; it caps what the local build writes | A folder can be full |
| (b) Higher bounds, or a merge and a cut that keep nothing | No upload is refused | The bounds are memory and time; a merge that keeps nothing is a second design of the virtual, for lists 2.4 times those of the largest root measured |
| (c) The virtual and the cut leave a root out that is too large | The others go on | A package missing without a word makes a client install another one (Q-RPM-2900) |
| (d) A setting | An installation with memory to spare goes further | The bounds are constants of every installation that reads the list; the setting would promise what they do not keep |

**The numbers**

| Option | For | Against |
|---|---|---|
| **(a) All of what a reader takes of each file, half of what the members of a virtual's root share (chosen)** | One full member leaves the others as much room again; derived from `Limits` by one division | Half the room of (b) on two bounds |
| (b) The readers' whole numbers | The most room | A full member leaves a second one none |
| (c) A quarter of what the members share | Room for more full members | The largest real root measured would stand at 82 % |
| (d) A number of packages, say 100,000 | A sentence anyone understands | A second source, and the number is not what the readers bound |

An entry counts with the line feed a merge writes after it, one of `primary` also with `members/<member tag>/`, 25 bytes, and so does
its row; a list keeps 4 KiB free for its head and end, a stored file as much for their frames. Fedora 43 `Everything`, 77,664 packages, as a local
root of Quader holds it [V, measured 2026-12-25 with the renderer's encoder over the three lists]:

| What is counted | The root | The bound | Factor |
|---|---|---|---|
| `filelists`, entries | 875,367,076 bytes | 2,147,481,600 | 2.45 |
| `primary`, entries | 197,054,390 bytes | 2,147,481,600 | 10.9 |
| `other`, entries | 123,727,477 bytes | 2,147,481,600 | 17.4 |
| The rows kept | 34,545,522 bytes, 445 a package | 134,217,728 | 3.9 |
| `filelists`, stored, a frame a package | 78,071,358 bytes | 268,431,360 | 3.4 |
| `primary`, stored | 68,851,997 bytes | 268,431,360 | 3.9 |
| `other`, stored | 40,970,524 bytes | 268,431,360 | 6.6 |
| Packages | 77,664 | 2,000,000 | 25.8 |

Two whole copies in one folder still fit. Not measured: a tree that keeps every update, a tree of debug information, other distributions.

**Where the sum is kept and checked**

| Option | For | Against |
|---|---|---|
| **(a) An entry's size with its row, the sums with the root by the triggers that raise `change_seq`, the check in the data port once they ran (chosen)** | Exact by the row lock an upload takes anyway; every writer counted, the cascade of a deletion included; the numbers stay beside the readers' | Twelve columns |
| (b) An aggregate over the root's rows at each write | No column | Reads every row of the root per upload, and is exact only under a lock taken first |
| (c) The trigger refuses | One place | The numbers in SQL are a second source; no sentence says what helps |
| (d) The build refuses to publish | The write path stays | The package is stored, the root stops, and nobody who could act is told |

An upload asks once more before its commit, without a lock, so that a full folder is refused before the other checks run.

**The answer**

| Option | For | Against |
|---|---|---|
| **(a) `409` with a code of its own, `rpm_root_full` (chosen)** | The folder's state refuses the package, as with `rpm_nevra_exists`; deleting a package ends both | One more code |
| (b) `507` `quota_exceeded` | A size that is used up | Its text says an administrator raises the limit; none raises this one |
| (c) `422` `rpm_malformed` | The code of an entry's bound | Nothing is wrong with the package; another folder takes it |
| (d) `413` | A size | The file is not too large |

A change of the folder depth keeps `rpm_depth_conflict`: it is one more thing the stored packages do not allow.

**Whom it reaches**

| Option | For | Against |
|---|---|---|
| **(a) The three writes that add to a local root: the upload, the restore from the trash, the change of the depth (chosen)** | There is no other | A package taken once can be refused on its way out of the trash |
| (b) The roots of a remote and of a virtual too | One rule for every class | A remote lists what its upstream lists, held at the parse (R-RPM-016); a virtual's merge has Q-RPM-209 |

**Choice:** (a) in each.

- **The replay of a restore** after a backup's is not refused: it repeats what the source took, in an order that may pass a bound on the
  way. A root it leaves past a bound takes no upload until packages go.
- **What the merge refuses**: a local member's file above 256 MiB reads `member_invalid` under the member's name; what several members list
  together past a bound reads `members_too_large` (Q-RPM-114530).
- **Packages an earlier release stored** count with the size of their frames until they are published again; pre-alpha, no data path.

**Applied in the spec:** R-RPM-002, R-RPM-009, R-RPM-012, R-RPM-013, R-RPM-021, Q-RPM-209, Q-RPM-2900.

### Q-RPM-1870 · A remote's upstream keys are checked on save, as Debian's are

Status: **Decided by the development agent on 2026-12-25** (package SRF-RPMKEYSAVE-1) — selected from the options below; it stands until the
owner objects. **Built:** `ParseArchiveKeys` and `ParseStoredArchiveKeys` of [archive.go](../../../internal/openpgp/archive.go),
`archiveCertificates` of [validate_rpm.go](../../../internal/repository/validate_rpm.go), which `rpm.upstreamKeys` and `deb.upstreamKeys` both
pass. Tests: those of R-RPM-017, `TestR_DEB_020_AKeyFileOfAnUpstreamIsRefusedForWhatItLacks`.

Context: any text was saved as `rpm.upstreamKeys`. A text that is no key answered every read of the remote with `500`, a key that is
expired or too weak to trust with `502`, and only the connection test said so before. `deb.upstreamKeys` was checked, but one expired key
refused the whole file.

| Option | For | Against |
|---|---|---|
| (a) One check for both formats; every key of the file has to be valid | The rule Debian had | A file that holds an expired key beside the current one is refused until somebody edits it |
| (b) One check for both formats that takes the file as it is published: one valid key is enough, expired, revoked and not yet valid ones and the text around the blocks are passed over; only a change of the keys is checked (chosen) | A distribution's file is pasted as it is; a mistake is said at the field, before a client meets it; a key that expired later refuses no other setting | The settings can hold a key that verifies nothing |
| (c) Only the connection test says it | Nothing to build | The test is optional |

**Choice:** (b).

- **A passed-over key verifies nothing** at a fetch either (R-DEB-020), so it opens nothing. The text is stored as pasted.
- **The bound of 32 counts every key of the text**, an expired one too: it bounds the work of each read.
- **Several armoured blocks** are one set. Secret key material around them is refused as in them, since the text is stored.
- **A weak or non-signing key beside a valid one stays refused:** nothing else would tell the administrator that it verifies nothing.
- **A file whose keys have expired** answers `expired` with the keys' user IDs in `names`, which the screens word.
- The connection test offers a key of `repomd.xml.key` by the same rule (Q-RPM-95).

Of 20 key files of distributions and vendors read on 2026-12-25 [V-live] 17 are taken, AlmaLinux 8's (an expired key beside the current
one) and Red Hat's (text before the block) among them. The other three hold only an expired key; a remote with `acceptExpiredKeys` takes
them ([Q-RPM-14500](#q-rpm-14500--a-remote-of-an-archive-accepts-keys-that-have-expired-since-by-a-setting-of-its-own)).
**Applied in the spec:** R-RPM-017, R-DEB-020.

### Q-RPM-1871 · Of a published key file a client gets the armoured blocks, not the text around them

Status: **Decided by the development agent on 2026-12-25** (package SRF-RPMKEYFILE-1) — selected from the options below; it stands until the
owner objects. **Built:** `checkTreeFile` and `treeFileBytes` of [remote_files.go](../../../internal/formats/rpm/remote_files.go),
`ArmoredBlocks` of [armor.go](../../../internal/openpgp/armor.go). Tests: those of R-RPM-015.

Context: a distribution may publish its key file with a listing of the key before the block, as Red Hat does. A remote answered such a file
with `404` ([Q-RPM-680](#q-rpm-680--of-the-other-files-of-a-tree-a-remote-serves-only-what-quader-has-read-as-what-it-is)), while
`rpm.upstreamKeys` takes it (Q-RPM-1870).

| Option | For | Against |
|---|---|---|
| (a) The upstream's bytes, the text included | A checksum pinned for the upstream's file still fits | Up to 256 KiB nobody has read reach a client without a scan, an install script that carries a key among them |
| (b) The armoured blocks alone, each byte for byte as the upstream wrote it (chosen) | The client gets every key; only what Quader has read is passed on | The file differs from the upstream's by the text around the blocks |
| (c) The keys armoured again as one block | One form | No file is the upstream's any more, also where nothing stands around its blocks |

**Choice:** (b), on a remote and through a virtual repository. A file without such text is served as the upstream's bytes: 19 of the 20
published files of Q-RPM-1870; Red Hat's loses its three lines. The `ETag` is of the bytes served. A file that begins with `#!` is a
program and stays `404`. A Debian remote needs nothing of this: a key file beside its archive is content, scanned and served byte for byte
(R-DEB-003). **Applied in the spec:** R-RPM-015, Q-RPM-680.

### Q-RPM-1872 · A key that can verify no signature now is no valid key at a save

Status: **Decided by the development agent on 2026-12-25** (package SRF-EXPSUBKEY-1) — selected from the options below; it stands until the
owner objects. **Built:** `signersNow` of [archive.go](../../../internal/openpgp/archive.go), for `rpm.upstreamKeys` and `deb.upstreamKeys`.
Test: `TestR_DEB_020_AKeyWhoseSigningSubkeyHasEndedCountsAsExpired`.

Context: a certificate may leave the signing to a subkey. The save looked at the primary key's validity alone, so a certificate whose signing
subkeys had all expired was saved and every fetch then answered `502`; one whose signing subkey is revoked was refused as unable to sign,
also beside a valid key.

| Option | For | Against |
|---|---|---|
| (a) A key is valid when one of its signing keys can verify a signature now, by the rules of the fetch; else it counts as expired (chosen) | The save says what the fetch would; such a key beside a valid one refuses nothing | The sentence says "expired" of a revoked subkey too |
| (b) The primary key's validity decides | Nothing to build | A remote is saved that answers nothing |
| (c) A reason of its own | Exact | One more sentence for a mistake with the same remedy: the current key |

**Choice:** (a). Only a signing key that is valid now is judged for its strength (Q-DEB-380): an expired weak subkey beside a valid one refuses
nothing. With `acceptExpiredKeys` an expired key counts as one that can verify, if it is strong enough (Q-RPM-14500). A certificate that never had a signing key stays `public_key`. None of the 20 published files of Q-RPM-1870 changes its result.
A trust anchor keeps its own rules (R-SIG-015). **Applied in the spec:** R-RPM-017, R-DEB-020.

### Q-RPM-1873 · A connection test runs with a key that has expired, and its stage Signature names it

Status: **Decided by the development agent on 2026-12-25** (package SRF-TESTEXPIRED-1) — selected from the options below; it stands until
the owner objects. **Built:** `ExpiredKeys` of [archive.go](../../../internal/openpgp/archive.go), `ProbeVerify` of
[remote_probe.go](../../../internal/formats/rpm/remote_probe.go) and of [Debian's](../../../internal/formats/deb/remote_probe.go),
`archiveCertificates` of [validate_rpm.go](../../../internal/repository/validate_rpm.go), `stageReason` of
[connection-test-words.ts](../../../web/src/app/shared/ui/connection-test-words.ts). Tests: `TestR_RPM_018_TheConnectionTestNamesAnExpiredKey`,
`TestR_DEB_020_R_UI_288_TheConnectionTestsStageSignature`, `TestR_RPM_017_R_DEB_020_ARemotesUpstreamKeysAreTakenAsPublished`.

Context: the form's test of a remote whose only key had expired answered `422` "Some entries are not valid" before any stage ran
(measured 2026-12-25), on the creation form and on a saved remote's settings page. The saved test over the API ran, and its stage said that
the signature names no configured key.

| Option | For | Against |
|---|---|---|
| (a) The unsaved test takes such keys; the stage Signature fails with one code for RPM and Debian and names them (chosen) | Every stage before it is shown (R-UI-288); the sentence is the save's | The test runs with a form a save refuses |
| (b) The test stays refused, with the field's sentence | No stage to build | No stage is shown; a saved remote still gets the wrong reason |
| (c) The signature is verified first, the expiry named only when that fails | Nothing: an expired key verifies nothing | One more path |

**Choice:** (a). The form shows the field's sentence with the keys' names in the stage, and **Enter the keys yourself** leads to the field.
Any other refusal of the keys (no key, too weak, a secret key) is still answered at the field before the test. A save keeps refusing
expired keys, and what a fetch verifies is unchanged. **Applied in the spec:** R-RPM-018, R-DEB-020, [api-and-ui.md](../api-and-ui.md) R-UI-288.

### Q-RPM-6120 · A remote serves of an upstream's `repodata/` only what `repomd.xml` names, and reads the key and the attached documents

Status: **Decided by the development agent on 2026-12-26** (package SRF-RPMREPODATA-1) — selected from the options below; it stands until
the owner objects. **Built:** `namedRepoMD`, `checkUpstreamDocument` and `isTreeFile` of
[remote_files.go](../../../internal/formats/rpm/remote_files.go), called by `UpstreamRequest`, `AcceptResponse` and `PrepareFill` of
[remote.go](../../../internal/formats/rpm/remote.go); `CheckAttached` of [attached.go](../../../internal/formats/rpm/repodata/attached.go).
Tests: those of R-RPM-015 and R-RPM-016.

Context: [Q-RPM-680](#q-rpm-680--of-the-other-files-of-a-tree-a-remote-serves-only-what-quader-has-read-as-what-it-is) holds the other files
of a tree to what Quader has read. This decision says how the same rule applies to the files of `repodata/`, the key there and the three
attached documents (R-RPM-011).

**Which files the rule takes in**

| Option | For | Against |
|---|---|---|
| **(a) All three, each by the check that exists for its kind (chosen)** | One rule without an exception: a package, a file `repomd.xml` names, or a file read as what it is | A file no `repomd.xml` names and no check knows is not served |
| (b) The first two alone | Less to build | A remote and an upload would differ about one file |
| (c) No attached document through a remote | Nothing to check | A remote of another Quader loses the files its local repositories serve (R-RPM-011) |
| (d) No change | Nothing to build | Two rules for one tree |

**Where a file `repomd.xml` does not name is refused**

| Option | For | Against |
|---|---|---|
| **(a) Before the upstream is asked, and again before the store (chosen)** | No fetch for a path nobody gets | One read of the folder's snapshot per fetch of such a path |
| (b) Before the store alone | One place | The remote engine does not remember a `404` of a format, so every request fetches the file again |

**Choice:** (a) and (a). What clients ask for passes:

| What | Checked |
|---|---|
| files of `repodata/` | dnf and zypper take their names from `repomd.xml`; of nine `repomd.xml` of Fedora, CentOS Stream and others one names files without a digest, all three of them named there [V] |
| `repomd.xml.key` | the copies of openSUSE and SUSE pass [V]; zypper 1.14.102 asks for it after `repomd.xml`, and for the further keys a `repomd.xml` hints at in the folder that holds `repodata/`, where they are key files of the tree [V-run, 2026-12-26] |
| attached documents | the group file and an advisory file of Fedora 43 and the module files of CentOS Stream 8 and 9 and Fedora pass the check whole [V] |

- **The key** is served as any key file: its armoured blocks (Q-RPM-1871).
- **The check of a group and an advisory file** takes one root element and no text around it, for an upload too: the XML reader alone accepts a
  text without any element.
- A folder whose `repomd.xml` the remote has not read yet names nothing; every client reads `repomd.xml` first.

**Applied in the spec:** R-RPM-011, R-RPM-014, R-RPM-015, R-RPM-016, Q-RPM-19, Q-RPM-680.

### Q-RPM-9710 · An entry of an upstream's lists that does not read costs only itself

Status: **Decided by the development agent on 2026-12-26** (package GAP-51c) — selected from the options below; it stands until the owner
objects. **Built:** `stream` of [stream.go](../../../internal/formats/rpm/repodata/stream.go), `renamer` of
[names.go](../../../internal/formats/rpm/repodata/names.go), `ReadPrimary` and `ReadPackageIDs` of
[upstream.go](../../../internal/formats/rpm/repodata/upstream.go), `parsePrimary` of
[remote_parse.go](../../../internal/formatdata/rpm/remote_parse.go), `merge` and `follow` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go). Tests: those of R-RPM-016, R-RPM-019 and R-RPM-020. Narrows Q-RPM-38.

Context: one package with a value outside its rule, an element above 64 MiB or a text above 256 KiB refused the whole list: a remote listed
nothing new of the root and a virtual kept its previous generation. So did a list that binds the RPM namespace to another prefix than `rpm`
or declares a namespace below its root, which XML allows.

**An entry that does not read**

| Option | For | Against |
|---|---|---|
| **(a) It is left out of what Quader lists and counted in the log; a remote passes the file on with it, a virtual's merge does not name it (chosen)** | Every other package is listed; the upstream's signed file stays as it is (Q-RPM-18) | The remote's file names a package Quader does not list |
| (b) The list is refused whole (Q-RPM-38) | Quader lists all or nothing of a file | One bad entry costs the root |

**Another prefix**

| Option | For | Against |
|---|---|---|
| **(a) A name counts by its namespace; for a merge an entry is written with the merged file's prefixes, and what belongs to neither namespace is left out of it (chosen)** | Any writer's list reads; an entry under createrepo_c's prefixes keeps its bytes | A vendor's own elements are lost in a virtual |
| (b) The entry keeps its prefixes and gets its declarations | Nothing is lost | A reader that goes by the prefix finds nothing in it |
| (c) Another prefix costs the entry | No new code | It would cost every entry of such a list |

**Choice:** (a) in each. The bounds of the whole file are checked before an entry counts as left out:

```mermaid
flowchart TD
  f["an upstream's list"] --> w{"well-formed, within the file's bounds,<br/>names no other server"}
  w -->|no| r["refused whole: the previous rows<br/>or generation stay"]
  w -->|yes| e{"does an entry read?"}
  e -->|yes| l["listed"]
  e -->|no| o["left out, counted in the log"]
  o --> n{"does any entry read?"}
  n -->|no| r
```

| Whose fault | What |
|---|---|
| The entry's | A value outside its rule or length, an element named twice, an element above 64 MiB, a token above 256 KiB, an attribute named twice, attributes without white space between them, an XML declaration inside it, the prefix `rpm` bound to another namespace |
| The file's | 2,000,000 entries, 4 GiB decompressed, 256 MiB of rows, 64 levels, a tag of which more than 512 KiB are left once its values are cut, a token above 256 KiB outside an entry, an internal subset, an address of another server, the prefix `rpm` bound to another namespace on the root |

- **A virtual** lists a package when its entries in `primary`, `filelists` and `other` read. `primary` is chosen first; where a later list then
  lacks a package for an entry that does not read, the lists are merged once more without it. A list that lacks a package for no such
  reason still fails the root.
- **Quader's own lists** are held to all of it: an unreadable entry of a local repository's generation refuses the read. The advisories and
  groups of a local member were written by a person, so there one that does not read is left out as an upstream's is.
- **A package whose checksum is SHA-224 or SHA-384** is left out and counted like one that does not read, since a fill is held to SHA-1,
  SHA-256 or SHA-512. So is one whose path passes the bounds of a path.
- **A package left out** has no row: a remote that is asked for its file passes it on without a checksum to hold it to (H-4120). Its name is
  kept with the root, wherever in the entry it stands, each once and at most 1,000 a root: the shadowing check (R-RPM-018) counts it as
  served, and every name without a row where a root has more. One without a name that reads is not known to the check.
- **The modules file** is still refused whole (Q-RPM-210).

115 metadata files, Fedora 43's `Everything` with 77,664 packages among them, read to the same rows and bytes as before, no entry left out,
in about the same time (92 s of CPU after 87 s for the whole run) [V, measured 2026-12-26].

**Applied in the spec:** R-RPM-016, R-RPM-019, R-RPM-020, R-RPM-021, Q-RPM-38, H-4120.

### Q-RPM-9830 · An RPM no row names is compared by the version of its file name before its fetch

Status: **Decided by the development agent on 2026-12-26** (package GAP-21c) — selected from the options below; it stands until the owner
objects. **Built:** `rpmKeys.Miss` and `rpmMiss` of [keys_rpm.go](../../../internal/vuln/evaluate/keys_rpm.go), the query `VulnRPMMissAt` of
[vuln_rpm.sql](../../../internal/meta/postgres/queries/vuln_rpm.sql). **Amended** on 2026-12-26: a pass on the file name's version stands, a
block on it waits for the stored file ([Q-RPM-20100](#q-rpm-20100--before-a-fetch-a-block-on-the-file-names-version-waits-for-the-stored-file)), which is stored under its header's version ([Q-RPM-20090](#q-rpm-20090--a-cached-package-no-row-names-is-identified-by-its-header)).

Context: a remote that has not parsed a root yet, or whose upstream added a package since, has no row of the package's path. The fill
stores such a package with the version its file name says; the check before the fetch had no version to compare (Q-RPM-83).

| Option | For | Against |
|---|---|---|
| **(a) The row of the asked path gives the `<EVR>`; without one the file name does, as at the fill (chosen)** | The check and the fill judge the same version; nothing waits | The file name carries no epoch, and neither does the version stored from it |
| (b) No version, no check | Nothing to build | The check and the stored version answer differently |
| (c) The client waits until the file is stored | The stored file decides | Every package of a new remote waits for its whole body until the root is parsed |
| (d) The answer is cut when the evaluation of the stored file blocks it | Nothing waits | A broken transfer that does not say why |

**Choice:** (a). The upstream catalogue, which asks without a path, reads the rows of the name and version and falls back the same way.
What stays:

- A file whose name gives no version is compared by its row, and without one by its header as it is stored
  ([Q-RPM-85330](#q-rpm-85330--the-rules-and-the-check-of-a-remotes-package-go-by-its-row-else-by-its-header)).
- A parse that ends between the check and the commit can store another `<EVR>` than the one compared. Accepted: the time between them is
  one fetch, the commit evaluates the version it stores, and the next request reads that finding.

**Applied in the spec:** R-RPM-027, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015.

### Q-RPM-13820 · openSUSE is the third ecosystem, attributed under CC-BY 4.0

Status: **Decided by the development agent on 2026-12-26** (package GAP-21b) — selected from the options below; it stands until the owner
objects. **Built:** `Ecosystems` and `EcosystemOfUpstream` of
[advisorykey.go](../../../internal/formats/rpm/advisorykey/advisorykey.go), the source of
[source.go](../../../internal/vuln/advisory/source.go), the defaults of [vulnerabilities.go](../../../internal/config/vulnerabilities.go).

Context: a remote of the preset `opensuse` was not matched, though OSV publishes SUSE's advisories for openSUSE. R-VULN-003 imports an
ecosystem only when its records may be redistributed. osv.dev's list of data sources names the source "SUSE / openSUSE" with the licence
CC-BY 4.0 [V-live 2026-12-26]. The page it links for the licence was not opened, so that SUSE states the same is unverified.

| Option | For | Against |
|---|---|---|
| **(a) Import `openSUSE`; attribute it as "SUSE security advisories via osv.dev", CC-BY 4.0 (chosen)** | The one preset with public data that was not matched | One more archive in the default sync: 24,623,743 bytes, 16,497 records [V, measured 2026-12-26] |
| (b) `openSUSE` and `SUSE` | SUSE's enterprise products too | No preset and no host of Quader's serves them; their entries name products |
| (c) Neither | Nothing to import | openSUSE's packages are never checked |

**Choice:** (a). A record is linked at osv.dev, as AlmaLinux's. **Applied in the spec:** R-RPM-027, R-VULN-003, R-VULN-010, H-4003.

### Q-RPM-13830 · An openSUSE entry is kept as one entry per binary it lists

Status: **Decided by the development agent on 2026-12-26** (package GAP-21b) — selected from the options below; it stands until the owner
objects. **Built:** `match.BinariesAdapter`
([ADR-922](../../decisions.md#adr-922--the-format-contract-gains-the-binaries-an-advisorys-entry-lists)), `AdvisoryBinaries` of
[vuln.go](../../../internal/formats/rpm/vuln.go), `binaryEntries` of [record.go](../../../internal/vuln/osv/record.go).

Context: an entry of openSUSE names a source package, and Quader stores binary ones. The entry lists the binaries of the whole update with
the version of each in `ecosystem_specific.binaries`; all 24,772 entries do, and each has one range from 0 to one fixed version
[V, measured 2026-12-26].

| Option | For | Against |
|---|---|---|
| **(a) Each listed binary becomes an entry of its own, affected below its own version (chosen)** | A binary is compared with its own fixed version; a client's miss needs no source package | 142,110 entries of 24,772 |
| (b) Match by the source package | Fewer rows | A row of the upstream's index names the source's file, a miss without a row names none; a binary's version can differ from its source's |
| (c) Match the entry's name as a binary's | No new code | Only the binaries named as their source are checked |

**Choice:** (a). The rules of the import:

- **Repeats are removed before the bound counts.** A record that covers several source packages lists the same binaries under each. Entries
  with the same release, name and fixed version are one, and the bound of 20,000 entries of a record
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-006) counts what is left: at most 612 in one record, 65,025 with the
  repeats [V, measured 2026-12-26].
- **An entry without a list**, or with another range than from 0 to one fixed version, is left out and counted in `unevaluable`.

**Applied in the spec:** R-RPM-027, R-VULN-006, R-VULN-009.

### Q-RPM-13840 · The release of an openSUSE package is the one its path names

Status: **Decided by the development agent on 2026-12-26** (package GAP-21b) — selected from the options below; it stands until the owner
objects. **Built:** `PathRelease` of
[advisorykey.go](../../../internal/formats/rpm/advisorykey/advisorykey.go), `OpenSUSEKeys` of
[keys_rpm.go](../../../internal/vuln/evaluate/keys_rpm.go).

Context: a package of Rocky Linux names its major release in its own release. One of openSUSE does not say reliably which Leap it is of.

| Option | For | Against |
|---|---|---|
| **(a) The first directory of the upstream URL's path and the package's that names a release (chosen)** | The distribution's own layout; known before the fetch | A path outside that layout names none |
| (b) The package's own release | One rule for all three | `150600.1.1` is a convention, and Tumbleweed has none |
| (c) A setting of the repository | Any mirror | The user must say what the address already says; one remote holds several releases |

**Choice:** (a), as apk's branch (Q-APK-65).

| Path | Release |
|---|---|
| `update/leap/15.6/oss/…`, `distribution/leap/15.6/repo/oss/…` | `Leap 15.6` |
| `tumbleweed/repo/oss/…` | `Tumbleweed` |
| `…/leap-micro/5.5/…` | `Leap Micro 5.5` |
| below `repositories/` | none: a project builds packages of its own, which the distribution's advisories do not describe |
| below `non-oss/` | none: entries of a `NonFree` release (`Leap 15.6 NonFree`) are left out at the import, so nothing could match |

**Applied in the spec:** R-RPM-027, H-4003.

### Q-RPM-13850 · An openSUSE version is compared without its epoch

Status: **Decided by the development agent on 2026-12-26** (package GAP-21b) — selected from the options below; it stands until the owner
objects. **Built:** `WithoutEpoch` of
[advisorykey.go](../../../internal/formats/rpm/advisorykey/advisorykey.go), at the import and on the stored side.

Context: none of the 559,456 versions openSUSE's records list names an epoch [V, measured 2026-12-26]. A stored package of epoch 1 is newer
in rpm's order than every version without one, so it would never have a finding.

| Option | For | Against |
|---|---|---|
| **(a) Leave the epoch out on both sides (chosen)** | No package escapes by its epoch; the version of a row and the one of a file name compare alike | A package whose epoch rose within one release is compared by the rest alone |
| (b) Compare as stored | rpm's order | A silent miss for every package with an epoch |
| (c) A package with an epoch says it is not checked | Honest | A check that is possible is not made |

**Choice:** (a). Rocky Linux's and AlmaLinux's versions keep their epoch. **Applied in the spec:** R-RPM-027, H-4003.

### Q-RPM-13860 · An RPM of no release the data has an entry of says so

Status: **Decided by the development agent on 2026-12-26** (package GAP-21b) — selected from the options below; it stands until the owner
objects. **Built:** `rpmReleases` and `rpmUnreleased` of
[release.go](../../../internal/vuln/report/release.go), the queries of
[vuln_rpm.sql](../../../internal/meta/postgres/queries/vuln_rpm.sql).

Context: a package of a matched remote whose release names no enterprise release was compared with nothing and still read "checked".

| Option | For | Against |
|---|---|---|
| **(a) `no_release`, where the package names no release or one the complete data has no entry of (chosen)** | Apk's rule (Q-APK-11840); a new release counts once the data knows it | One statement more for a report's page |
| (b) `no_release` for a package without a release alone | No question to the data | A release the data does not cover reads "checked" |
| (c) A list of the releases in the code | No question to the data | A new release waits for a release of Quader |

**Choice:** (a). While an ecosystem's data is not complete the form of the release alone decides, and the package says that it waits for the
data. **Applied in the spec:** R-RPM-027, R-VULN-021, R-VULN-039.

### Q-RPM-14500 · A remote of an archive accepts keys that have expired since, by a setting of its own

Status: **Decided by the development agent on 2026-12-26** (package SRF-EXPIREDARCHIVE-1) — selected from the options below; it stands until
the owner objects. **Built:** `KeyPolicy` of [archive.go](../../../internal/openpgp/archive.go), `checkSigner` of
[verify.go](../../../internal/openpgp/verify.go), `checkExpiredKeysAccepted` of
[validate_rpm.go](../../../internal/repository/validate_rpm.go), for `rpm.acceptExpiredKeys` and `deb.acceptExpiredKeys`; the checkbox comes
from the settings' schema, the standing notice from
[repository-warnings.ts](../../../web/src/app/features/repositories/repository-warnings.ts). Tests: those of R-RPM-017 and R-DEB-020.

Context: a release of an archive is signed once, with the key of its time. Once that key has expired no current key verifies it, so the
remote's keys were refused, or its reads began to answer `502` on the day of the expiry. The way out was to remove the keys, and a Debian
remote without keys is no member of a virtual repository and no mirror. The common reason for a file of expired keys is another one: the
upstream lives on and has published a newer file.

| Option | For | Against |
|---|---|---|
| (a) A setting of the remote, off by default: an expired key verifies what it signed while it was valid (chosen) | The archive stays verified, and a virtual Debian repository can vouch for it with Quader's key; an explicit act per remote | One more detail setting; a lost key is no longer bounded by its expiry for this remote ([H-5110](../../security/deb-remote.md#h-5110--a-remote-that-accepts-expired-keys-has-no-expiry-to-bound-a-lost-key)) |
| (b) Keep refusing | Nothing to build | The administrator drops the keys, which checks less than (a) |
| (c) Accept expired keys always | No click | An expired key left in a live remote's set verifies a backdated release (Q-DEB-35), and nobody notices that the upstream has a new key |
| (d) A Debian remote without keys may be a member or a mirror | The archive is usable | No check at all where (a) keeps one |

**Choice:** (a).

- **The refusal `expired` names both ways:** the distribution's current key, which is often the same key with a later expiry, and the setting.
- **It needs keys** (422 `needs_other`), is a remote's only, and stands among the advanced settings, never in the creation flow's main form.
- **The warning stands** on the settings page as long as the setting does, not only in the answer of the save.
- **A remote of a well-known registry** (project `upstream`) keeps it off: its keys are the product's
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-069), so a refusal there does not name the setting.
- **The keys as evidence for a package's signature** ([signatures.md](../signatures.md) R-SIG-006) keep their own rules.

**Applied in the spec:** R-RPM-017, R-RPM-018, [debian.md](debian.md) R-DEB-008, R-DEB-020, Q-DEB-35.

### Q-RPM-14501 · The setting is named by the check it relaxes, not "archive"

Status: **Decided by the development agent on 2026-12-26** (package SRF-EXPIREDARCHIVE-1) — selected from the options below; it stands until
the owner objects.

Context: a Debian archive can fail a second check, the `Valid-Until` of its releases, which this setting does not touch.

| Option | For | Against |
|---|---|---|
| (a) `acceptExpiredKeys`; a passed `Valid-Until` would get a setting of its own (chosen) | The name says which check is relaxed, also in an audit; RPM has only this one | Two checkboxes on a Debian archive one day |
| (b) One `archive` switch for both | One click | Two different risks, a forged and a replayed release, behind one word |

**Choice:** (a). **Applied in the spec:** R-RPM-017, R-DEB-020.

### Q-RPM-14502 · Only the expiry of today is waived

Status: **Decided by the development agent on 2026-12-26** (package SRF-EXPIREDARCHIVE-1) — selected from the options below; it stands until
the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The expiry is judged at the signature's time alone; every other rule stays (chosen) | The key vouches for what it signed in its lifetime | An archive signed again after the expiry stays refused; that one needs its newer key |
| (b) The expiry is not judged at all | One rule less | The key would verify anything, not the archive's old files |

**Choice:** (a). The key and its signing subkey are unexpired at the signature's time and created before it, neither is revoked, whenever the
revocation was made, the signature is not dated ahead and has not run out, and the key and the hash are strong enough. **Applied in the
spec:** R-RPM-017, R-DEB-020.

### Q-RPM-20090 · A cached package no row names is identified by its header

Status: **Decided by the development agent on 2026-12-26** (package SRF-RPMEPOCHCACHED-1) — selected from the options below; it stands until
the owner objects. **Built:** `InspectFill`, `fillIdentity` and `removeCached` of
[remote_fill.go](../../../internal/formats/rpm/remote_fill.go), the contract's `UnlistedFillInspector`
([ADR-924](../../decisions.md#adr-924--a-formats-fill-hook-may-run-only-for-an-artifact-the-metadata-do-not-list)). Tests: unit
`TestR_RPM_016_ACachedPackageIsNamedByItsRowElseItsHeaderElseItsFileName`, `TestR_RPM_016_AHeaderAndARowSpellOneVersion`; integration
`rpmremote`.

Context: a client reads a root's `primary` and asks for packages at once, while Quader parses the same file in a job. The first packages of a
new remote are therefore stored before their rows exist, and were stored under the version of their file name, which states no epoch. The
next file of the same package got the row's version: one package, two versions, each with a part of the files. A path the metadata never
list was never corrected.

```mermaid
flowchart LR
  f["a package is fetched"] --> r{"a row names<br/>its path?"}
  r -- "yes, and its checksum holds" --> rv["the row's name and EVR;<br/>no header is read"]
  r -- no --> h{"its header<br/>reads?"}
  h -- yes --> hv["the header's name and EVR"]
  h -- no --> n["the version of the row of its<br/>bytes, else of the file name,<br/>marked rpm.unread"]
```

| Option | For | Against |
|---|---|---|
| (a) The fill reads every package's header | One rule | A read of every fill, and a rule for a header that contradicts its row |
| **(b) The fill reads the header only where no row names the path (chosen)** | The true version from the start; a listed package costs nothing | Two kinds of package fill; an unlisted package is spooled whole ([H-2926](../storage.md#h-2926--a-fill-holds-the-whole-file-in-the-spool-of-the-replica-that-fetches-it)) |
| (c) The parse moves a stored file to the row's version | No read at the fill | The version changes under its findings; an unlisted path is never corrected; the first client meets the wrong one |
| (d) The parse removes a file stored under another version | Small | A right file is fetched twice; the first client meets the wrong version |
| (e) Compare without the epoch | No read | Wrong for advisories that state it; two versions stay |

**Choice:** (b).

- The row decides for a package held to its checksum (Q-RPM-59); any other is what its header says. Where the row went or was
  replaced during the fetch, the commit asks for the header and is repeated (`errs.DocumentChanged`); a file staged in parts answers a retryable `503` and is fetched anew.
- The header is held to an upload's rules for a name and a version (R-RPM-004). One that breaks them is one Quader does not read ([Q-RPM-20110](#q-rpm-20110--a-cached-package-whose-header-does-not-read-is-stored-and-marked)).
- The hook refuses nothing, so the file streams while it arrives and the last 64 KiB wait for the read. A remote that passes packages
  through stores no version and reads no header.
- A removed file is found by the version it was stored under, not by its name.
- Versions stored before this rule are not corrected: there is no installation to correct. A remote whose cache is emptied is right again.

**Applied in the spec:** R-RPM-016, Q-RPM-59, H-5120, R-ARCH-008.

### Q-RPM-20100 · Before a fetch, a block on the file name's version waits for the stored file

Status: **Decided by the development agent on 2026-12-26** (package SRF-RPMEPOCHCACHED-1) — selected from the options below; it stands until
the owner objects. **Built:** `MissKeys.Assumed` of [keys.go](../../../internal/vuln/evaluate/keys.go), `Block.Assumed` of
[policy.go](../../../internal/vuln/policy.go), `gate` of [enforce.go](../../../internal/vuln/enforce/enforce.go), `unstoredMiss` of
[artifact.go](../../../internal/proxy/artifact.go). Tests: unit `TestR_VULN_015_ABlockOnAnAssumedVersionWaitsForTheStoredFile`,
`TestR_VULN_015_ABlockOnTheFileNamesVersionWaitsForTheStoredFile`; integration `vulnfindings`.

Context: Q-RPM-9830 compares a path no row names by the version of its file name. A package with an epoch is newer than that version says, so
the package that fixes an advisory was refused as if it had not.

| Option | For | Against |
|---|---|---|
| (a) As before: pass and block on the file name's version | Nothing is fetched for a version that blocks | A real installation is refused on a version Quader made up |
| (b) No decision before the fetch; every such package is held | Simple | Every first installation from a new remote waits for whole files |
| **(c) A pass stands and streams, a block is decided by the stored file (chosen)** | Only a package that would be refused waits, and it gets the right answer | A package that is blocked is fetched and stored before it is refused |

**Choice:** (c). It amends Q-RPM-9830.

| The miss on the file name's version | The client |
|---|---|
| passes | streamed while it arrives |
| would block, the remote stores packages | gets no byte before the commit, then the file or the `403` of R-VULN-016 for the stored version |
| would block, the body is not stored (the remote passes packages through, or the object store does not answer) | refused: no stored file can say otherwise |
| the advisory data are missing and `onMissingData` is `block` | refused, whatever the version is |

- In the mode `report` the would-be block is counted once, for the stored version.
- A blocked finding of the same version with an epoch, whose file the cache no longer holds, holds the fetch too.

**Applied in the spec:** R-RPM-027, Q-RPM-9830, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015.

### Q-RPM-20110 · A cached package whose header does not read is stored and marked

Status: **Decided by the development agent on 2026-12-26** (package SRF-RPMEPOCHCACHED-1) — selected from the options below; it stands until
the owner objects. **Built:** `markUnread` of [remote_fill.go](../../../internal/formats/rpm/remote_fill.go), `Descriptor.MarksUnread`.
Tests: the unit test of Q-RPM-20090, the kit's check 39.

| Option | For | Against |
|---|---|---|
| (a) Refuse the file | No version from a file name | A second, weaker check beside the metadata's checksum refuses bytes a client may want |
| (b) Store it under its file name's version | As before | Nothing says that the version is a guess, and no later reader looks again |
| **(c) As (b), marked `rpm.unread` with the code of the upload's refusal (chosen)** | The mark says it, and the job `remote-reread` reads the file again after an upgrade ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)) | One property more |

**Choice:** (c). A package a row names is not marked: its identity is the row's. A read that ended because the request ended, or because the
replica had no memory for the header, says nothing of the file: it fails the fetch.

**Applied in the spec:** R-RPM-016, R-RPM-001, [storage.md](../storage.md) Q-STOR-2210, Q-STOR-8750.

### Q-RPM-27610 · A remote names the folders it holds, with their revision and a refusal

Status: **Decided by the development agent** on 2026-12-28 (package GAP-31) — selected from the options below; it stands until the owner
objects. Built: `rpmIndex.Upstream` of [wire_rpm_index.go](../../../internal/app/wire_rpm_index.go), `RpmRemoteRootStates` of
[rpm_remote.sql](../../../internal/meta/postgres/queries/rpm_remote.sql), `RevisionTime` of
[state.go](../../../internal/formats/rpm/state.go), `refusalOf` and `keepUnchanged` of
[remote_snapshot.go](../../../internal/formats/rpm/remote_snapshot.go),
[repository-upstream-index.ts](../../../web/src/app/features/repositories/repository-upstream-index.ts). Tests:
`TestR_API_090_OnlyARepositoryWithAnIndexOfItsOwnHasAState`, `TestR_RPM_017_ARefusalEndsWithTheStateTheRemoteHolds`,
`TestR_RPM_017_ARevisionIsATimeOrAName` (unit), the subtest "R-RPM-017 a pair another key signs …" (integration `rpmremote`),
`repository-upstream-index.spec.ts` (web unit).

Context: a refused newer `repomd.xml` was a column of the root's row that no API and no screen read, so an administrator learned of a
vendor's new key from packages that stopped being updated. The revision, the one date RPM metadata carries, was not shown either.

| Option | For | Against |
|---|---|---|
| (a) The list `upstream` of `GET …/index`, as Debian's remotes answer it (Q-DEB-30090), with the member `rpm` of a root (chosen) | One read and one section, **Indexes**, for every class | A member of one format in the answer |
| (b) A banner on the settings page | Seen without opening a section | Says nothing of the revision, nor of the folders that are fine |
| (c) A member of `GET …/upstream-signatures` | Its service exists | That read answers remotes without keys; a refusal needs keys |

**Choice:** (a).

| Question | Answer |
|---|---|
| Which folders | the roots whose `repomd.xml` the remote stores, at most 1,000, by name; the root at the address itself is `""` |
| The revision | as `repomd.xml` names it (`rpm.revision`). One of Unix seconds between 2000 and 2100, which createrepo_c writes, is also `publishedAt`; a name such as `10-stream` is not |
| `storedAt` | when the stored pair was taken. A check of the same pair under new keys leaves it |
| `rpm.refusal` | since when (`since`, the first refusal since the stored pair), the code (`rpm_upstream_signature_invalid`, else `upstream_error`), the sentence, and the keys the refused signature names, at most four, by fingerprint or key ID. It ends when a newer pair is taken or the upstream answers with the stored one again |
| Who reads it | `read` on the repository, as every index state |

**Applied in the spec:** R-RPM-016, R-RPM-017, R-RPM-026; [api-and-ui.md](../api-and-ui.md) R-API-090, R-UI-291, Q-UI-28100;
[debian.md](debian.md) Q-DEB-30090; [repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-647.

### Q-RPM-27620 · The setup of a remote without keys says what its metadata rests on

Status: **Decided by the development agent** on 2026-12-28 (package GAP-31) — selected from the options below; it stands until the owner
objects. Built: `metadataRest` and `tplMetadataNote` of [setup.go](../../../internal/formats/rpm/setup.go), `setupUpstream` of
[setup_facts.go](../../../internal/api/v1/setup_facts.go). Tests: the goldens `remote-other`, `remote-other-unchecked` and
`remote-other-unsigned` of `TestR_RPM_025_TheSnippetsOfEveryClassAndPreset`, `TestR_RPM_025_ARemotesSetupSaysWhatItsMetadataRestsOn` (unit),
the subtest "R-RPM-018 a remote without keys names the roots …" (integration `rpmremote`).

Context: the notice of Q-UI-2379 stands on the settings page, for who may read the configuration. Whoever sets up a client read
`repo_gpgcheck=0` and no reason for it.

| Option | For | Against |
|---|---|---|
| (a) A comment before the commands of dnf and zypper (chosen) | Stands where the person copies; no file of a client holds it | Two lines more |
| (b) A notice of the setup page | Can be styled | The guide and the API's snippets do not carry it |
| (c) The save of such a remote runs the test's stage Signature | Known before the first fill | A save would wait for the upstream, and fail or pass by it |

**Choice:** (a), by what the remote stores; the setup asks no upstream.

| The remote without keys | The comment |
|---|---|
| stored a signature a key could check, in any root (the rule of Q-UI-2379) | the upstream signs, this repository holds no key: the metadata rests on TLS alone |
| holds nothing yet | the same, if the upstream signs |
| holds roots, none signed; or is of the presets Fedora or EPEL, which sign none, and holds nothing yet | none |
| is of the preset openSUSE, zypper's snippet | none: zypper checks the metadata with the key its machines trust |

**Applied in the spec:** R-RPM-025; [architecture.md](../architecture.md) R-ARCH-008.

### Q-RPM-27630 · The connection test of a tree's top takes a folder of the tree

Status: **Decided by the development agent** on 2026-12-28 (package GAP-31) — selected from the options below; it stands until the owner
objects. Built: `catalog.Facts.ProbeBelow`, `ProbePath` of [upstream.go](../../../internal/repository/upstream.go), the descriptor's
`folderProbe`, `probePathOf` of [upstream-model.ts](../../../web/src/app/features/repositories/upstream-model.ts). Tests:
`TestR_REPO_024_TheUpstreamTestOfAFormatWithoutPackageNamesTriesAFile` (unit), the subtest "R-RPM-018 the connection test verifies …"
(integration `rpmremote`), the case "R-RPM-018 the top of an RPM tree offers Try a folder …" of `repository-create.spec.ts` (web unit).

Context: a remote's URL may be the top of a tree, which holds no `repodata/`. Only a preset named a root to test, so a mirror's correct
remote was tested red.

| Option | For | Against |
|---|---|---|
| (a) `path` of the test ([Q-REPO-546](../repositories-and-proxy.md#q-repo-546--the-upstream-test-of-a-format-without-package-names-can-try-one-file-below-the-url)) opened to RPM, for `repodata/repomd.xml` in a folder and nothing else (chosen) | The key check and the offered key work at the folder; the API exists | The person names a folder |
| (b) Any file below the URL | No rule | The stages read a `repomd.xml`; another file fails with a reason that misleads |
| (c) The test tries the roots of the well-known trees | Nothing to type | Up to a dozen requests to a server that may hold none of them |

**Choice:** (a). The form asks for the folder and adds `repodata/repomd.xml`; **Use this key** tests the same folder again. The address and
the repository stay as they are.

**Applied in the spec:** R-RPM-018; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-024, Q-REPO-546;
[api-and-ui.md](../api-and-ui.md) Q-UI-28110; [decisions.md](../../decisions.md) ADR-935.

### Q-RPM-35380 · A change of the folder depth is checked at once, and the index job moves the packages

Status: **Decided by the development agent** on 2026-12-28 (package GAP-56) — selected from the options below; it stands until the owner
objects. Built: `DepthChanged` and `moveRows` of [depth.go](../../../internal/formatdata/rpm/depth.go), `settledRoots` of
[build.go](../../../internal/formatdata/rpm/build.go), `rootTakes` of [bounds.go](../../../internal/formatdata/rpm/bounds.go). Tests:
`TestR_RPM_002_ADepthChangeIsChecked`, `TestR_RPM_002_AMovedRowIsTheOneAnUploadWrites` (unit),
`TestR_RPM_002_AChangeOfTheFolderDepth`, `TestR_RPM_009_AFullFolderRefuses` (integration `rpmlocal`).

Context: the update moved every package's row inside its transaction (Q-RPM-45), 500 per statement, each `primary` entry decompressed and
compressed again. It held the repository's row meanwhile: uploads waited, and in a large repository the save ran into the request's
timeout and changed nothing.

| Option | For | Against |
|---|---|---|
| (a) The update checks, creates the new roots and enqueues the repository's index job, which moves the rows, 500 a transaction, before it builds (chosen) | One job per repository runs at a time, so no build meets a half-moved repository; the index state, the wait for it, the retry and the reason of a failure are those of every build; no table, no job kind | The builds of the repository wait for the move |
| (b) A job kind of its own, which the build waits for | The move has a state of its own | An order between two jobs, a state row, and a second place that shows a failure |
| (c) In the update, as before | The setting and the rows change together | The save and the uploads wait for every row, and a large repository cannot change its depth |

**Choice:** (a). That a move is due is not stored: it is due while a root that is none of the depth holds a live package.

| While the packages move | What holds |
|---|---|
| An upload | Goes into the new root. It waits for at most one batch, and is refused for the `<NEVRA>` of a package that has not moved yet and for a bound the root passes once all have |
| The metadata | The old roots stay served as published; the new ones are pending until the build after the last batch |
| The trash can | Stays; a package moves to its root when it is restored |
| A second change of the depth | Waits for one batch; the move goes on to the newer depth |
| A move that fails or stops | Keeps the batches it wrote. The waiting roots read `failed` with the reason, and the job's retry or a reindex goes on |

The check still reads a line per package under the lock of the repository's row, without the entries. It counts a location that grows in
full for the stored file, so it refuses a little before that bound. **Applied in the spec:** R-RPM-002, R-RPM-009, R-RPM-012, R-RPM-013,
Q-RPM-45.

### Q-RPM-35381 · A replica runs at most three cuts at a time

Status: **Decided by the development agent** on 2026-12-28 (package GAP-56) — selected from the options below; it stands until the owner
objects. Built: `maxCuts` and `expose` of [exposed.go](../../../internal/formats/rpm/exposed.go). Test:
`TestR_RPM_029_AReplicaRunsABoundedNumberOfCutsAtOnce` (unit).

Context: requests of one cut share it (Q-ARCH-1360), but cuts of different roots, endpoints or sets of members not filled ran side by side
without a bound, and nothing charged their memory. One cut of every package of a root [V-run, 2026-12-18] (one run on an Apple M1 Ultra
beside other builds; "allocated" is the total over the cut):

| Root | Packages | Cut `primary` | Cut `filelists` | Cut `other` | Time | Allocated in total |
|---|---|---|---|---|---|---|
| Rocky Linux 9 BaseOS x86_64 | 1,887 | 10.9 MB | 0.9 MB | 0.6 MB | 4.58 s | 1,148 MB |
| Rocky Linux 9 AppStream x86_64 | 7,852 | 2.1 MB | 12.4 MB | 1.2 MB | 4.37 s | 1,489 MB |
| EPEL 9 Everything x86_64 | 26,820 | 5.8 MB | 17.6 MB | 2.5 MB | 12.10 s | 2,293 MB |

At EPEL's size a cut leaves at most 113 MB (108 MiB) of heap live. At the chart's default the role `packages` has about 680 MiB between its
full caches and the heap gate, which then answers new requests `503` (R-ARCH-005).

| Option | For | Against |
|---|---|---|
| (a) Three cuts at a time per replica; a further one waits as long as its request does (chosen) | About half of the 680 MiB, so a root of twice EPEL's size still fits; the CPU of a burst is bounded too | A burst of different cuts takes its turns |
| (b) One at a time | The least memory | A small root's reader waits for a large root's cut |
| (c) Six at a time | The most that fits by EPEL's numbers | Nothing left for a larger root or for other requests |
| (d) A charge by the root's size against the memory slots | Exact for small and large roots | The live heap per package is measured for one root only; a second user of the slots' budget |
| (e) The cut stored beside its generation | Each is made once for all replicas | A signed generation per endpoint and set, its retention and clean-up (Q-RPM-93 (b)) |

**Choice:** (a). A request that joins a cut takes no turn of its own, and one that ends while it waits gives its place up.

**What stays by design.** A cut file above an eighth of `cache.rendition_bytes` (32 MiB of the default 256 MiB) is not kept, so a request
that meets none in flight cuts again; and an entry lives at most an hour, so each replica cuts a root again hourly for each endpoint and set.
A `filelists` reaches 32 MiB at about 20,000 to 50,000 packages (derived). An operator of larger roots raises the budget
([the manual's sizing](../../manual/formats/rpm.md#size-the-cache-for-large-roots)). **Applied in the spec:** R-RPM-029;
[architecture.md](../architecture.md) Q-ARCH-1360.

### Q-RPM-43190 · A cached package is described from its own header, by a job

Status: **Decided by the development agent on 2026-12-28** (package GAP-76) — selected from the options below; it stands until the owner
objects. **Built:** `QueueDescribe` and `DescribeCached` of [describe.go](../../../internal/formatdata/rpm/describe.go), called by
`commitFill` of [remote_fill.go](../../../internal/formats/rpm/remote_fill.go); the table `rpm_remote_descriptions` (migration
`00395_rpm_remote_descriptions.sql`); the task `describe`.

Context: a version page reads a package's entries of `primary` and `other` (Q-RPM-74). An upload stores them; a remote kept only name,
version, architecture and checksum of what its upstream lists, so its version page showed no summary, license, requirement or change.

```mermaid
flowchart LR
  f["a package is fetched"] -- "in the fill's transaction" --> j["job rpm-remote-describe"]
  t["task describe:<br/>what a failed job left"] --> j
  j -- "ranged reads of<br/>the stored header" --> d[("rpm_remote_descriptions<br/>primary and other entries")]
  d --> v["version page, lists,<br/>a Bastion's catalogue"]
```

| Option | For | Against |
|---|---|---|
| (a) The parse of `primary` keeps the entries of every listed package | Described the moment a package is fetched | Fedora 43 Everything lists 77,664 packages: about 110 MB of rows per root (889 B and 526 B a package) [V], written again with each change of the root, for the few packages a remote holds; it fetches `other` (6.1 MB there), which no client asked for; a package in no list has none |
| (b) The fill reads every package's header | No job | A read of up to 32 MiB of header before every answer, which Q-RPM-20090 rejected |
| (c) A job the fill queues reads the header of the stored file (chosen) | Rows only for what the remote holds, about 1.4 KB each; no request to the upstream; the same for a listed package and one in no list; the pattern of [R-DEB-037](debian.md#r-deb-037--a-package-file-a-remote-cached-is-described-by-its-control-paragraph) | The page lacks the facts until the job ran, seconds |

**Choice:** (c).

- **The job** (queue `index`, coalesce per repository and package, key `rpm-describe:<repository id>:<package>`, 5 attempts, 10 minutes)
  reads the header of each live file that has no row for its bytes and this reader (`DescribeReader`). It renders the entries as an upload's
  are, without `filelists`. A replica reads one header at a time: a dense one takes hundreds of megabytes.
- **A header Quader refuses** gets a row without entries, so it is read once: again when the file is stored or read again
  ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)) or `DescribeReader`
  rises. A stored file that cannot be read fails the job, which tries again.
- **The row** names the SHA-256 it was read from: a row of replaced bytes describes nothing. It goes with its item. A Bastion's catalogue
  renders the package again once the row is there (R-BAS-105).

**Applied in the spec:** R-RPM-026, Q-RPM-74.

### Q-RPM-51690 · A cached package's scripts are read by the job that describes it

Status: **Decided by the development agent on 2026-12-29** (package SRF-INSTALLSCRIPTS-3) — selected from the options below; it stands
until the owner objects. **Built:** `DescribeCached` of [describe.go](../../../internal/formatdata/rpm/describe.go).

Context: an upstream's metadata list no script, so the header of the stored file is the only source.

| Option | For | Against |
|---|---|---|
| (a) The fill reads the header of every package | The scripts are there with the first view | A read of up to 32 MiB before every answer, which Q-RPM-20090 and Q-RPM-43190 rejected, and a second reader of the same header beside the job's |
| **(b) The job `rpm-remote-describe` keeps them with the description (chosen)** | It reads that header already, once per file; the client waits for nothing; the scripts and the description are written in one transaction | The page says for seconds that the scripts are being read |
| (c) Local packages only | Nothing for a remote | Most packages an installation serves are a remote's |

**Choice:** (b). A raised `DescribeReader` has the task `describe` read every package cached before again. **Applied in the spec:**
R-RPM-8530.

### Q-RPM-51700 · A package whose scripts pass a bound has unread scripts

Status: **Decided by the development agent on 2026-12-29** (package SRF-INSTALLSCRIPTS-3) — selected from the options below; it stands
until the owner objects. **Built:** `readScripts` of [rpmfile/scripts.go](../../../internal/formats/rpm/rpmfile/scripts.go), `Kept` of
[scripttext.go](../../../internal/formats/scripttext/scripttext.go).

| Option | For | Against |
|---|---|---|
| (a) The first 64 are kept, with the count of the others | The page says as much as it can | A count of its own in the rows, the answer and the page for a case no real package has: the most scripts in one of 563 packages of four distributions are 16 [V]; the names in the note would still read as all of them |
| **(b) The file's scripts are `unread` (chosen)** | One rule for every format ([Q-UI-68050](../api-and-ui.md#q-ui-68050--the-scripts-a-package-file-carries-are-one-facility-of-the-host)): a part never reads as the whole | The page names none of them |
| (c) The package is refused | Nothing unread is stored | A display's bound would decide what may be installed |

**Choice:** (b). **Applied in the spec:** R-RPM-8530.

### Q-RPM-51710 · A trigger is named with what it watches

Status: **Decided by the development agent on 2026-12-29** (package SRF-INSTALLSCRIPTS-3) — selected from the options below; it stands
until the owner objects. **Built:** `watched` and `WithoutVersions` of [rpmfile/scripts.go](../../../internal/formats/rpm/rpmfile/scripts.go).

| Option | For | Against |
|---|---|---|
| (a) The kind alone, `%triggerin` | Short | Several triggers of one package cannot be told apart, and the page does not say for which package one runs |
| **(b) As a spec file writes it, `%triggerin -- systemd >= 250`; the note under the links leaves the version out (chosen)** | The package or folder is what a reader needs first; the condition stands in the script's row | Long names wrap on a phone; what a trigger watches is listed in at most 101 bytes and a longer list ends in "…", so that the whole name stays within the host's 128 |
| (c) A member of its own in the rows and the answer | The parts are apart | A column and a member that one format fills |

**Choice:** (b). **Applied in the spec:** R-RPM-8530.

### Q-RPM-51720 · A package uploaded before its scripts were read stays pending

Status: **Decided by the development agent on 2026-12-29** (package SRF-INSTALLSCRIPTS-3) — selected from the options below; it stands
until the owner objects.

| Option | For | Against |
|---|---|---|
| **(a) An upload's scripts are read at the upload alone (chosen)** | No job for a local package | A package stored before this change says that its scripts are being read until it is uploaded again |
| (b) A task reads every stored package again | Every page is complete | A job kind and a second read of every file for installations that do not exist: Quader has no release yet |

**Choice:** (a). A restore needs no second read: a backup carries the scripts
([Q-UI-68060](../api-and-ui.md#q-ui-68060--a-backup-carries-the-scripts-of-the-package-files)). **Applied in the spec:** R-RPM-8530.

### Q-RPM-114560 · A script rpm changes before it runs it says so, as one fact

Status: **Decided by the development agent** on 2027-01-01 (package SRF-RPMSCRIPTFLAGS-1) — selected from the options below; it stands
until the owner objects. **Built:** `rewritten` of [rpmfile/scripts.go](../../../internal/formats/rpm/rpmfile/scripts.go), migration
[00437](../../../internal/meta/postgres/migrations/00437_item_scripts_rewritten.sql).

Context: a header has flags for each script. Two of them have rpm change the text before it runs it: it expands the macros in it, or formats
it with the package's own fields.

| Option | For | Against |
|---|---|---|
| **(a) One fact, `rewritten`, for both flags, and a line above the text (chosen)** | It says what a reader needs: the text shown is not final | Which of the two it is stays in the package |
| (b) The list of a script's flags | Everything the header says | Words of rpm's own that a reader has to look up, and a list one format fills |
| (c) The text as rpm would run it | The text that runs | The macros are those of the machine that installs the package, which Quader does not know |

**Choice:** (a). The line is no warning: a package's author asked for it. rpm takes a trigger's flag at the trigger's place in the list, and so
does the reader; a trigger the list does not reach has none. `DescribeReader` rises to 4, so the task `describe` reads every cached file
again; a local package has the fact once it is uploaded again (Q-RPM-51720). **Applied in the spec:** R-RPM-8530.

### Q-RPM-51830 · A build reads its packages in pages and writes its lists to the spool

Status: **Decided by the development agent** on 2026-12-30 (SRF-RPMBUILDSTREAM-1) — selected from the options below; it stands until the owner
objects. **Built.** R-RPM-012, R-RPM-021.

Context: a root has a size (Q-RPM-4250), and a full one is large: three lists of up to 256 MiB each. What a build holds in memory must not
follow it.

| Question | Option | For | Against |
|---|---|---|---|
| What a build holds | **(a) A page of frames; each list goes from the writer to the spool and from there to the publication (chosen)** | Memory does not follow the root; every published file is the same byte for byte | The replica needs spool room for the lists of one root |
| | (b) Every list, bounded by the size of a root | Nothing to build | Memory follows the root |
| Where the pages are read | **(a) In the root's snapshot (chosen)** | The count in the heads and the three lists are of one moment; a build ends whatever is uploaded meanwhile | The connection is held for the read of one root, whose size is bounded (Q-RPM-4250), and waits for nothing but the replica's own disk |
| | (b) Outside, given up when the number differs | No transaction across the read | A root uploaded to without pause is never built |
| | (c) Outside, after the paths of the snapshot | Exact | The build holds the path of every package of the root |
| How a page ends | **(a) At 8 MiB of frames or 2,000 packages, in the statement; the first package always passes (chosen)** | Bounded whatever an entry's size; the walk of the paths ends with the page | A sum over the sizes in the statement |
| | (b) At a number of packages | Simpler | Large entries add up |
| The merged lists of a virtual | **(a) To the spool as they are merged; `primary`, whose count the merge ends with, by a file of its own that is copied behind the head (chosen)** | No list in memory | `primary` takes its room twice for the time of the copy |
| | (b) Compressed chunks in memory | One pass | They follow the members' roots |
| When the signing keys are opened | **(a) After the root's lists are written (chosen)** | A change of the keys raises `change_seq`, so a build that read the raised number signs with the new ones; a key withdrawn while the lists are written signs nothing, and the root ends with `no_signing_key` as one of a repository without a key | One read per root |
| | (b) Once, before the first root | One read | A change during a long build is counted as built with the keys of before |

**Choice:** (a) for each.

**Rationale:** nothing is compressed in a build (Q-RPM-6), so the snapshot lasts as long as reading and writing the frames; the spool is the
replica's own disk and refuses a file it has no room for at once, so no connection waits (R-ARCH-019). Debian's build compresses and
therefore reads outside its snapshot ([Q-DEB-53720](debian.md#q-deb-53720--a-build-holds-the-keys-of-one-suite-and-one-batch-of-paragraphs-and-its-index-files-go-to-the-spool)).
The cut an endpoint with rules serves stays in memory: it is a request's, and bounded as one (Q-RPM-35381).

**Applied:** [build_lists.go](../../../internal/formatdata/rpm/build_lists.go), `readRoot` and `buildRoot` of
[build.go](../../../internal/formatdata/rpm/build.go), `lists` of [virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go),
`Assemble` of the leaf [build](../../../internal/formats/rpm/build/build.go), `RpmRootFrames` of
[rpm_index.sql](../../../internal/meta/postgres/queries/rpm_index.sql), [indexjob/spool.go](../../../internal/formatdata/indexjob/spool.go).
Tests: `TestR_RPM_012_APublishedRoot`, `TestR_RPM_012_EveryWayOutEmptiesTheSpool`, `TestR_RPM_012_ABuildHoldsNoList`,
`TestR_RPM_006_AKeyWithdrawnDuringABuildSignsNothing`, `TestR_RPM_021_AMergeHoldsNoList`, `TestR_RPM_021_AFaultOfTheSpoolIsNoMembersFault` (unit), the pages in `TestR_RPM_012_TheSumsOfARoot`
(`postgres`), the builds of `rpmlocal` and `rpmvirtual`.

### Q-RPM-60580 · An entry that repeats another is read once, and a script's text has the header's bound

Status: **Decided by the development agent** on 2026-12-29 (package SRF-RPMHEADERREAL-1) — selected from the options below; it stands
until the owner objects. **Built.** R-RPM-003, R-RPM-8530.

Context: Quader refuses a header two readers could read differently (Q-RPM-36), and a string of more than 64 KiB, since a header's values go
into the metadata, whose readers take a token of at most 256 KiB. A build may write an entry twice, unchanged, and a longer script.

*A tag in two entries*

| Option | For | Against |
|---|---|---|
| **(a) An entry that repeats another's type, count and data is read once; one that differs in any of the three stays refused; a region tag (61 to 63) stands once (chosen)** | No reader of the file finds two values of the tag, whichever entry it takes; no list to keep | Wider than one tag |
| (b) A list of tags | The narrowest change | An equal entry of a tag outside the list is refused for no reason |
| (c) The first entry is read | Reads everything | Two values of one tag in one header |
| (d) Refuse every second entry | Nothing to build | A package whose header repeats an entry unchanged does not upload |

*The length of a script's text*

| Option | For | Against |
|---|---|---|
| **(a) The twelve tags of script texts are held to the header's size alone; the host's facility bounds what is kept of a text (chosen)** | A text up to 128 KiB is shown whole, a longer one named with its size; no new number; a display's bound never decides what uploads (Q-RPM-51700); memory stays the header's, charged | The reader knows which tags are script texts |
| (b) A higher bound for every tag | One number | Every value of the metadata grows with it |
| (c) Script texts up to 128 KiB, refused above | A number that exists | A longer script refuses the package, though the facility would name it |
| (d) The package is accepted, its scripts `unread` | No long string is read | The page says "could not be read" of a script it could show |

**Choice:** (a) for both. A second entry names the first's data, or has data of its own, which are checked as any entry's, counted in the
walk and kept apart from every other tag's. A region tag says where a part of the header ends and is no value, so an equal one is refused
too. A text that is not kept is not copied out of the header. `DescribeReader` rises to 3: the task `describe` reads every cached file again.

**Applied:** `readIndex` and `checkStrings` of [header.go](../../../internal/formats/rpm/rpmfile/header.go), `isScriptText` of
[rpmfile/scripts.go](../../../internal/formats/rpm/rpmfile/scripts.go).

### Q-RPM-60590 · An older index is taken and shown, not refused

Status: **Decided by the development agent** on 2026-12-29 (package SRF-RPMREVISIONBACK-1) — selected from the options below; it stands
until the owner objects. **Built.** R-RPM-017.

Context: a remote stores every pair that reads and, with keys, verifies. An older one replaced the newer without a word: only the revision's
date went back.

| Option | For | Against |
|---|---|---|
| **(a) The older index is taken, and the folder says that the upstream went back, since when and from which date; a counter (chosen)** | Mirrors of different age behind one address and a distributor that takes a faulty state back are ordinary; clients go on installing; an administrator sees it | Seen, not stopped |
| (b) An older index is refused, by default or by a setting | An older index never replaces a newer one | A kept index names packages the upstream no longer has, and installs end in `404` |
| (c) As it was | Nothing to build | The date alone, which nobody compares |

**Choice:** (a), for every RPM remote, with keys or without. No setting, no notification. The time of an index is its revision's; where the
revision is a name, the newest timestamp of its files, if every one of them has one between 2000 and 2100. A time more than a day after the
fetch counts as none named. The one statement that stores a pair decides, against the newest time stored of the root:

| The pair's time | Newest time | Went back |
|---|---|---|
| before the newest | stays | stays if set, else now, counted once |
| the newest or later | the pair's | ends |
| none named, or one that has not come | stays | stays |

A pair of another address never meets the newest time of the one before: the change of the address drops the root's row. So do the cache
cleanup and a restore without the remote caches.

**Applied:** `IndexTime` of [state.go](../../../internal/formats/rpm/state.go), `checkPair` of
[remote_snapshot.go](../../../internal/formats/rpm/remote_snapshot.go), `RpmRemotePutRoot` of
[rpm_remote.sql](../../../internal/meta/postgres/queries/rpm_remote.sql), `PutRemoteRoot` of
[remote.go](../../../internal/formatdata/rpm/remote.go), `rpm.wentBack` of `GET …/index`; [api-and-ui.md](../api-and-ui.md) R-API-090,
R-UI-291, Q-UI-28100.

### Q-RPM-60600 · A long list of requirements or provides is shown by its kinds

Status: **Decided by the development agent** on 2026-12-30 (package SRF-RPMDESCRIBE-1) — selected from the options below; it stands
until the owner objects. **Built.** R-RPM-026.

Context: a list of versions shows a package's summary, a version's page its facts, with every requirement and provide on a line of its
own. A kernel package provides more than 16,000 names, nearly all of them symbols.

| Option | For | Against |
|---|---|---|
| **(a) A list reads up to the summary, the page up to the files, and a long list is cut (chosen)** | A list decodes the same few hundred bytes of every package's entry; the page of a kernel package can be read | The page does not show every entry of such a package; it says how many there are and where they stand |
| (b) Everything is kept, the two lists in pages of the API | Every entry in the browser | A paged operation in the contract of the formats for a list of symbols |
| (c) The entry is read as a stream, everything is shown | No rule to explain | The server sends and the browser draws thousands of lines |

What a cut list shows, measured over the 77,664 packages of one public repository, of which 218 provide more than 200 names:

| Rule | Cut lists that do not show the package's own name |
|---|---|
| The first 200 | 185 |
| The first ten of each kind, 200 in all | 6 |
| **The same, the package's own names first (chosen)** | 0 |

**Choice:** (a) with the third rule, for requirements and provides alike.

- A list of up to 200 entries is whole and in the package's order. 160 is the 99.9th percentile of the requirements measured.
- Of a longer one the entries that name the package stand first: its name, or its name followed by `(`. The others follow in the package's
  order. Of a kind, the text before the first `(` of a name, the first ten are shown; a name without one and a rich dependency
  (`(a or b)`) have no kind. An entry `<name>(…)` of the package itself counts to the ten of its kind.
- The metadata of the version (R-API-029) keep `requires` and `provides` as the entries shown. `requiresTotal` and `providesTotal` are the
  length of the whole list. `requiresKinds` and `providesKinds` stand on a cut list alone: `[{"name": "kernel", "count": 16177, "shown":
  10}]` for each kind with more than ten entries, the largest first.
- 256 kinds with names of up to 128 bytes are counted by name, every other one together under the name `""`, "Other kinds" on the page.
- The page lists the kinds under the entries ("kernel(…): 16,167 more") and says "27 of 16,519 shown. The repository's index lists every
  one."

**Applied:** `Summary` and `Describe` of [describe.go](../../../internal/formats/rpm/repodata/describe.go),
[listed.go](../../../internal/formats/rpm/repodata/listed.go), `RpmDescribe` and `RpmDescribeFrames` of
[rpm.sql](../../../internal/meta/postgres/queries/rpm.sql), `rpmDependencies` of
[version-metadata.ts](../../../web/src/app/views/packages/version-metadata.ts).

### Q-RPM-70720 · A cached version stays while one of its files is stored

Status: **Decided by the development agent** on 2026-12-31 (package SRF-LEADREMOVED-1) — selected from the options below; it stands
until the owner objects. **Built.** R-RPM-016, [debian.md](debian.md) R-DEB-022, [api-and-ui.md](../api-and-ui.md) R-API-081.

Context: in a remote's cache of RPM or Debian packages a version has a file per architecture, and the first one fetched is its lead. One
file alone is removed every day: the cleanup of unused cache entries judges each file, and the parse of an index removes one that differs.

| Option | For | Against |
|---|---|---|
| **(a) The version goes with its last file; where the lead goes first, the next file by path leads it (chosen)** | The list shows what the cache holds; findings, a block and the page stay with a file that is still served; the rule of a local repository | One question to the database per version of a removal |
| (b) The version goes with its lead | One look at the version's row | A stored file is in no list until somebody fetches it again |
| (c) The removal of the lead removes the version's other files | The list and the cache agree | Files in use leave the cache |

**Choice:** (a), for both formats; the other formats' cached versions have one file or a rule of their own.

| A removed file | Its version |
|---|---|
| any but the last, not the lead | stays as it is |
| any but the last, the lead | stays; the first of its files by path leads it |
| the last, or all of them in one removal | goes |

A Debian version that stays has its relations written again from the files left (R-API-086). An RPM version keeps none: what its
description job writes stands per file and goes with it (R-RPM-026).

**Applied:** `PackageWriter.KeepVersion` of [hooks.go](../../../internal/formats/hooks.go) (contract version 42), `removeCached` of
[rpm/remote_fill.go](../../../internal/formats/rpm/remote_fill.go) and [deb/hooks.go](../../../internal/formats/deb/hooks.go),
`FirstLiveFileOfVersion` of [packages.sql](../../../internal/meta/postgres/queries/packages.sql).

### Q-RPM-72130 · The root's row is raised in the commit step

Status: **Decided by the development agent on 2026-12-31** (package SRF-RPMPRECOMMIT-1) — selected from the options below; it stands until
the owner objects. **Built:** migration
[00412_rpm_roots_at_the_commit.sql](../../../internal/meta/postgres/migrations/00412_rpm_roots_at_the_commit.sql), `Raiser.Count` of
[raise.go](../../../internal/formatdata/indexjob/raise.go), `holdRoot` of [bounds.go](../../../internal/formatdata/rpm/bounds.go); tests:
`TestR_RPM_009_AFullFolderRefuses` (area `rpmlocal`), `TestR_RPM_012_TheSumsOfARoot` (area `postgres`).

Context: every write of a root's packages raises the root's `change_seq` and its sums. That row is one every publish into the folder
writes, so it belongs into the pre-commit step
([Q-ARCH-1118](../architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there)).
Debian and Alpine count in Go; here an item's deletion takes the package's row by the foreign key, of whose sizes Go learns nothing
(Q-RPM-43).

| Option | For | Against |
|---|---|---|
| **(a) Constraint triggers, `DEFERRABLE INITIALLY DEFERRED`, which the pre-commit step makes run (chosen)** | No writer can forget the mark or the sums, the cascade included; a savepoint takes its changes back by itself; a writer without the step is counted at its commit | They run once per row, not per statement |
| (b) The sums and marks in Go, as Debian's | One way for three formats | A row that a cascade took is gone before Go reads its sizes |

**Choice:** (a).

- **The step.** `rpm_roots_settle()` runs what the transaction's changes left to do, at the start of the stage of the repository's rows,
  after the shared lock of the settings. Then the numbers a client waits on are read and the folders are held to their bounds
  (Q-RPM-4250): the row is the transaction's by then.
- **A full folder.** An upload is refused before its commit and decided in the step. A restore of several packages is checked file by file,
  over what is committed and what the restore itself has changed, so only the packages of a full folder stay in the trash can. One whose
  folder another write filled meanwhile runs again and sees it.
- **A row per change.** `change_seq` rises once for each package that comes to or leaves a root. An update that changes neither state, root
  nor size runs no trigger.

### Q-RPM-85330 · The rules and the check of a remote's package go by its row, else by its header

Status: **Decided by the development agent on 2027-01-01** (package SRF-RPMUNLISTEDRULE-1) — selected from the options below; it stands until
the owner objects. **Built:** `RPMRemote` and `FileSubject` of [servefacts.go](../../../internal/servefacts/servefacts.go), `Set.DecideFile` of
[rules.go](../../../internal/remotecuration/rules/rules.go), `BeforeArtifactWith` of [remote.go](../../../internal/formats/rpm/remote.go),
migration [00426_rpm_remote_facts.sql](../../../internal/meta/postgres/migrations/00426_rpm_remote_facts.sql), `rpmMiss` of
[keys_rpm.go](../../../internal/vuln/evaluate/keys_rpm.go), `GateMiss` of [enforce.go](../../../internal/vuln/enforce/enforce.go).

Context: an RPM's file name has no epoch and need not have rpm's form. Its row in `primary` and its header state the name and the version.
Debian's remote has the same question and its rule is taken over
([Q-DEB-17210](debian.md#q-deb-17210--a-package-file-of-another-name-is-decided-by-the-package-its-index-or-its-control-data-names)).

Where the name and the version are read:

| Option | For | Against |
|---|---|---|
| **(a) With the item, by the lookup of the download: the stored version's row, else the parsed row of the path (chosen)** | No statement more (R-ARCH-027); a listed file that is refused is not fetched | Columns of `live_item` |
| (b) In a statement of its own | No column | A second statement for every download |

A file no row lists, in a repository with rules:

| Option | For | Against |
|---|---|---|
| **(c) Fetched, held back and decided by its header; refused at once where the rules refuse the package its name says whole (chosen)** | No byte passes a rule; a client with other metadata than the remote's still gets what no rule blocks | One fetch of a file that may be refused, and the client waits for the whole of it |
| (d) Refused | Nothing is fetched | Fails that client for a package no rule names |

**Choice:** (a) and (c).

- **A row that binds nothing.** The row speaks for a package only through its checksum. Under `integrity.checksumPolicy` `ignore` or
  `pass-through` it can refuse the package before the fetch, and the header decides what is delivered, for the rules and the check alike.
- **A row names a stored file only by its bytes.** The lookup, and the fill of a package whose header does not read, compare the row's
  checksum with the stored file's digest of the same type: SHA-256, SHA-512 or SHA-1. A stored file has all three, so every row compares. A
  row of other bytes names nothing. Debian's rows compare by SHA-256, which each has.
- **Mode.** (c) holds in both modes: an allow is for a package, and only the header says which one the file is.
- **The vulnerability check** asks the row of the path also for a file whose name gives no version, and its refusal names the row's package and
  version. With neither a row nor a version in the name, the file is held like one of (c). One whose name gives a version stays compared by
  it (Q-RPM-9830, Q-RPM-20100).
- **Not stored, not named.** A body that is not stored is judged by nothing later, and a `HEAD` stores none. Where only the stored file could
  say the version, the answer is `404` with `Cache-Control: no-store`, from the rules before any request upstream; the vulnerability check lets
  it pass in report mode. zypper's `HEAD` goes to `repomd.xml`, and APT sends none
  ([Q-DEB-122](debian.md#q-deb-122--a-head-of-a-package-file-is-the-one-probe-of-apt)).

**Applied in the spec:** R-RPM-016, R-RPM-027, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015,
[architecture.md](../architecture.md) R-ARCH-008.

### Q-RPM-85340 · A setting names the distribution of an RPM repository

Status: **Decided by the development agent on 2027-01-01** (package SRF-RPMDISTRONAME-1) — selected from the options below; it stands until
the owner objects. **Built:** `distribution` of [settings.schema.json](../../../internal/formats/rpm/settings.schema.json), `EcosystemOf` of
[advisorykey](../../../internal/formats/rpm/advisorykey/advisorykey.go), `RepositoryEcosystem` of
[vuln.go](../../../internal/formats/rpm/vuln.go), `InNamed` of [settings.go](../../../internal/vuln/settings.go), `weakenedDistribution` of
[vuln_weaken.go](../../../internal/repository/vuln_weaken.go), `withHostDefaults` of
[settings-schema.ts](../../../web/src/app/features/repositories/settings-schema.ts).

Context: the host of a remote's upstream names its distribution. A mirror on another host and a local repository have no such host.

| Question | Options | Choice |
|---|---|---|
| Which values | (a) the three distributions whose advisories are imported, or none; any other word is refused (chosen) · (b) any text | A name without advisories would promise a check nobody makes |
| Where both speak | (a) the setting decides (chosen) · (b) the host decides | A person wrote the setting |
| Where it stands | (a) in the advanced settings, with the host's distribution as its value (chosen) · (b) a field of the form | Nobody needs it to keep and fetch packages |
| A virtual repository | (a) no setting, its members decide (chosen) · (b) one of its own | One package has one verdict |
| `matchPublicAdvisories: auto` with the setting | (a) matches as `always` (chosen) · (b) stays `auto` | `auto` asks for a public upstream's host or a name nobody claims; a mirror has no such host, and a local repository claims what it holds |

**Choice:** (a) in each row.

- **`never` stays.** A repository that matches no public advisories matches none of the distribution it names either.
- **Blocks.** A write after which the repository is matched against another distribution, or none, or after which the setting no longer
  names one, lifts blocks like the scanning switched off: a project's Owner alone may not make it, a session signs in again for it, and the
  event says `block: lifted` with `rpm.distribution` (R-VULN-002, R-AUTHZ-033).

**Applied in the spec:** R-RPM-027, H-4003, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-002, R-VULN-009, R-VULN-010,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-061.

### Q-RPM-100050 · A Rocky Linux record's one-digit epoch is read as the package's two-digit one

Status: **Decided by the development agent on 2027-01-01** (package SRF-ROCKYEPOCH-1) — selected from the options below; it stands until
the owner objects. **Built:** `AlignEpoch` of [advisorykey.go](../../../internal/formats/rpm/advisorykey/advisorykey.go), `AdapterOf` of
[vuln.go](../../../internal/formats/rpm/vuln.go) through `match.EcosystemAdapter` and `match.FixedShower`.

Context: OSV's records of Rocky Linux name an epoch of two digits by its last digit: 2 for bind's 32; 5, 7 and 8 for qemu-kvm's 15, 17
and 18 [V-live, 2026-12-31]. Rocky Linux's own errata and packages say 32. In rpm's order every package with such an epoch is above such
a fix. AlmaLinux's records name the whole epoch [V-live, 2026-12-31].

| Option | For | Against |
|---|---|---|
| (a) Compare by the last digit on both sides | Small | Wrong for good once an epoch crosses a ten |
| (b) Leave the epoch out, as openSUSE (Q-RPM-13850) | One rule | Rocky Linux's records carry epochs that rose within a release (podman, skopeo), which would be lost |
| **(c) Where one epoch has two digits and the other is its last digit, they count as equal (chosen)** | Only the shortened epoch's own case; plain rpm order for a record that names the whole epoch | One case is read wrong: epochs N and N+10k of one name in one release |
| (d) Another source of Rocky Linux's records | The whole epoch | A new source |

**Choice:** (c), for Rocky Linux alone. No package of Rocky Linux 8, 9 or 10 has the case (c) reads wrong [V, its indexes of 2026-12-31].

- **The finding** shows the fixed version with the stored package's epoch, which dnf knows; the advisory's page keeps the record's words.
- **Nothing stored of a record changes**: the rule is in the order of the evaluation, not in the import.

**Applied in the spec:** R-RPM-027, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-009, R-VULN-011.

### Q-RPM-100060 · A module build is compared with every record of its name, and a build a record names as fixed is fixed by it

Status: **Decided by the development agent on 2027-01-01** (package SRF-ALMAMODULES-1) — selected from the options below; it stands until
the owner objects. **Built:** `Major` of [advisorykey.go](../../../internal/formats/rpm/advisorykey/advisorykey.go), `buildAdapter` of
[vuln.go](../../../internal/formats/rpm/vuln.go) through `match.ExactFix`, `fixedBy` of
[engine.go](../../../internal/vuln/evaluate/engine.go).

Context: a module holds several streams of one package (`nginx:1.20`, `nginx:1.24`). OSV's records name the stream in their summary only, and
a stored package names none: its release carries a build number and a context that streams share. A record of a module names the builds of
several contexts as fixed, whose releases differ in a hash, so rpm's order may put one fixed build below another
[V-live, 2026-12-31].

| Option | For | Against |
|---|---|---|
| (a) Every record of the name, each fixed version by itself | Nothing is missed | A record flags a build it names as fixed itself |
| **(b) As (a), and a build a record names as fixed for its name is not affected by that record (chosen)** | Nothing is missed, and the record's own word holds | A fix of another stream still shows as a finding (H-5284) |
| (c) Only the records whose summary names a stream of the version's first number | Fewer findings | Rests on free text, and a stream whose version moves on is missed |
| (d) The stream of the package from the upstream's `modules.yaml`, the record's from its summary | The right form of the question | Free text as a key, a column and a parse per remote |
| (e) Module builds are not matched | No finding of another stream | nginx, Node.js and PostgreSQL of these distributions are not checked |

**Choice:** (b), for Rocky Linux and AlmaLinux. The rule goes by record: another record that names a later fix still affects the build.

**Applied in the spec:** R-RPM-027, H-5284, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-009, R-VULN-011.

### Q-RPM-100120 · An AlmaLinux bug-fix or enhancement record counts only when it names a CVE

Status: **Decided by the development agent on 2027-01-01** (package SRF-BUGFIXRECORDS-1) — selected from the options below; it stands until
the owner objects. **Built:** `IsNotice` of [vuln.go](../../../internal/formats/rpm/vuln.go) through `match.NoticeAdapter`, `Decode` of
[record.go](../../../internal/vuln/osv/record.go).

Context: AlmaLinux's OSV database holds its bug-fix (ALBA) and enhancement (ALEA) errata beside the security ones. A few of them name
a CVE, some as the only record of that CVE for the package; the others name none. Rocky Linux's archive holds no such class; openSUSE's
recommended and feature updates (RU, FU) name a CVE but for one, which is a security update by its title [V-live, 2026-12-31].

| Option | For | Against |
|---|---|---|
| (a) Every record counts | No rule | Records that state no vulnerability make findings |
| (b) The two classes are left out | One line | Misses a CVE that only such a record names |
| **(c) A record of the two classes that names no CVE is stored and affects nothing (chosen)** | Every record that names a vulnerability stays; a CVE added later makes it count | A fix that no record names is not found |
| (d) Such a record is not stored | The same findings | Deletes the records of two classes in one sync, against the bound of `max_shrink` |

**Choice:** (c), for AlmaLinux alone. A CVE in `related` counts as one the record names, as some of Rocky Linux's records write theirs
(H-4177). The adapter version of AlmaLinux rises with it, so the next sync imports its archive in full once
(Q-VULN-63).

**Applied in the spec:** R-RPM-027, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-006.

### Q-RPM-99680 · The connection test reads the package list

Status: **Decided by the development agent** on 2027-01-01 — selected from the options below; it stands until the owner objects.
R-RPM-018.

Context: a remote refuses a `primary` that names another server (Q-RPM-212), which nothing but the list itself shows.

| Question | Option | For | Against |
|---|---|---|---|
| Where it shows | **(a) A stage of its own after the signature (chosen)** | The signature's answer stays what it is, and the stage shows the list's own request | One stage more |
| | (b) Within the stage Signature | No stage more | A verified signature would stand as failed |
| How much is read | **(a) The `primary` alone, at most 64 MiB as it is served, scanned while it arrives (chosen)** | The list names the packages; the bound is that of CRAN's package file | A larger list is not checked |
| | (b) Every list | `filelists` and `other` too | Several times the bytes for what one list shows of a repository built with a base address |
| A list not read to its end | **(a) The stage passes as not checked (chosen)** | A large repository or a slow line is no fault of the upstream | The remote may still refuse it |
| | (b) The stage fails | Nothing is missed | A repository that works looks broken |
| A `repomd.xml` without a `primary` Quader reads | **(a) The stage passes as not checked (chosen)** | The remote passes such files on as named (H-5022) | – |
| | (b) The stage fails | – | The remote serves the repository |

**Choice:** (a) in each. A list still arriving when the time of its request ends is told as not checked; one of
which nothing came fails as any request. A list in a compression Quader does not read fails, as the remote refuses it (Q-RPM-215).

**Applied in the spec:** R-RPM-018, H-4986. Code: [probe_package_list.go](../../../internal/formats/rpm/probe_package_list.go). Tests:
`TestR_RPM_018_TheConnectionTestReadsThePackageList`, `TestR_RPM_018_AListStillArrivingAsItsTimeEndsPasses`, integration `rpmremote`, a case
R-RPM-018 of `connection-test.spec.ts`.

### Q-RPM-98720 · A build reads its repository and the claims as they are stored when it runs

Status: **Decided by the development agent on 2027-01-01** (package SRF-ROUTINGCURRENT-1) — selected from the options below; it stands
until the owner objects. **Built:** `readVirtual` of
[virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go), `ReadCurrent` of [current.go](../../../internal/formats/indexbuild/current.go),
`CatchUp` of [wire_index_source.go](../../../internal/app/wire_index_source.go). Test: unit `TestR_RPM_021_ABuildReadsTheRepositoryAndTheDigestBetweenTwoCatchUps`.

Context: as for Debian ([Q-DEB-90140](debian.md#q-deb-90140--a-build-reads-its-repository-and-the-claims-as-they-are-stored-when-it-runs)):
any replica may run the build a change asked for, the members and the routing come from its copies, the claims' digest from the database.

| Option | For | Against |
|---|---|---|
| (a) Debian's order: catch up, read the repository and the digest, catch up (chosen) | One rule and one function | Two short reads of the epochs per run; the digest is read before the roots, also where no root is due |
| (b) The digest stays beside the merge, with a catch-up of its own | No digest where no root is due | A second order to keep right |

**Choice:** (a). **Applied in the spec:** R-RPM-021.

### Q-RPM-114730 · A remote member's delivery rules are an input of a virtual repository's build

Status: **Decided by the development agent on 2027-01-01** (package SRF-RPMVIRTRULES-1) — selected from the options below; it stands until
the owner objects. **Built:** `virtualState` of [virtual_state.go](../../../internal/app/virtual_state.go), `buildsOnRules` of
[wire_delivery_rules.go](../../../internal/app/wire_delivery_rules.go). Tests: unit `TestR_DEB_036_R_RPM_021_AVirtualsStateFollowsItsMembersRules`,
`TestR_RPM_019_TheMergeLeavesOutWhatAMembersRulesRefuse`, a subtest R-RPM-019 of `rpmvirtual`.

Context: the merge asks each remote member's rules for every package. A rule's write raises the revision of the rules and not the
`serving_version`, so the build names the rules by themselves.

| Question | Option | For | Against |
|---|---|---|---|
| Where the rules join the inputs | **(a) The state Debian's and RPM's builds share names each member's rules, and a rule's write enqueues the build (chosen)** | One place for both formats, and a further format that uses it has the rules | Each virtual repository over a remote with rules is built once more |
| | (b) RPM's fingerprint alone names them | Debian stays as it is | The rule stands twice |
| | (c) A rule's write raises `serving_version` | Every build follows | The counter says what the document serves, and it would move the builds that name the rules already |
| | (d) The write only enqueues the build | One line | The build finds the inputs it knows and publishes nothing |
| The setup guide of a remote | **(a) A section names the virtual repository for a remote with rules (chosen)** | dnf and zypper list the upstream's packages, refused ones too; Debian's guide says the same (Q-CUR-227) | One section more |
| | (b) The manual and the security page say it | A shorter guide | Who sets a client up reads the guide |

**Choice:** (a) in each. The write makes the build prompt; the fingerprint makes a build on any replica, and the periodic one, see the change.

**Applied in the spec:** R-RPM-019, R-RPM-021, R-DEB-026, [remote-curation.md](../remote-curation.md) R-CUR-003.

### Q-RPM-114530 · A folder of a virtual repository has the size of one folder

Status: **Decided by the development agent on 2027-01-01** (package SRF-VIRTSHARED-1) — selected from the options below; it stands until
the owner objects. **Built:** `folderSize` and `tooLarge` of [virtual_size.go](../../../internal/formatdata/rpm/virtual_size.go), `primary`,
`follow`, `stillRefused` and `root` of [virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go), `rpm_roots.refused_inputs`
([00438_rpm_refused_inputs.sql](../../../internal/meta/postgres/migrations/00438_rpm_refused_inputs.sql)), the sentence of
[repository-index-state.ts](../../../web/src/app/features/repositories/repository-index-state.ts). Tests: the criteria of R-RPM-019 and R-RPM-021.

Context: a merged list is a file other readers read: the cut for an endpoint with rules, another installation's remote. They take 256 MiB of
rows and 4 GiB a list (R-RPM-016), whatever the merge itself holds in memory.

| Question | Option | For | Against |
|---|---|---|---|
| What bounds a folder | **(a) The readers' bounds, counted over what the merge takes; a refusal names the members and stands until an input changes (chosen)** | A mirror and its copy, or a repository above the remote it overrides, take the room of one; who reads the state knows what to change | One column, one sentence in the UI |
| | (b) The same over what the merge reads | One number less | Identical packages count twice |
| | (c) A merge that keeps no rows | Less memory | The readers' bounds stay |
| Where a refusal is remembered | **(a) The folder's row, with the fingerprint of the inputs (chosen)** | Every replica sees it, a backup carries it, one comparison | A column |
| | (b) `built_seq` is set | No column | The row says a generation was built from changes that were refused (R-REPO-081) |
| | (c) The memory of the replica that built | No column | Another replica and a restart merge again |
| | (d) Nowhere | Nothing to build | The same lists are read for the same answer |
| Which failures are remembered | **(a) Only this one (chosen)** | A member that could not be asked or read may be there at the next look | None |
| | (b) Every failure of a member | One rule | A folder waits though its member is back |

**Choice:** (a) in each. A reindex and a restore's build merge whatever the row says; a publication ends the refusal.

**Applied in the spec:** R-RPM-009, R-RPM-019, R-RPM-021, Q-RPM-209, Q-RPM-4250, H-5068, [api-and-ui.md](../api-and-ui.md) R-API-090.

### Q-RPM-114540 · A virtual repository lists no path a client cannot ask for, and names a member without a package list

Status: **Decided by the development agent on 2027-01-01** (package SRF-RPMVIRTREMOTE-1) — selected from the options below; it stands until
the owner objects. **Built:** `primary` and `memberFault` of [virtual_build.go](../../../internal/formatdata/rpm/virtual_build.go) over
`PathFits` of [rows/remote.go](../../../internal/formats/rpm/rows/remote.go), `expose` of
[expose.go](../../../internal/formats/rpm/build/expose.go). Tests: the criteria of R-RPM-019, `TestR_RPM_029_MetadataAVirtualPublishedReadBack`.

Context: the merge writes `members/<member tag>/`, 25 bytes and two folders, before a member's location. A path has at most 1,024 bytes and
16 folders (Q-RPM-41).

| Question | Option | For | Against |
|---|---|---|---|
| A package past the bound with its member path | **(a) Left out before the choice, counted in the log (chosen)** | Every package listed can be fetched; the next member's copy takes its place | One package missing, which the log names |
| | (b) A longer bound for member paths | It is listed | A second bound in the routes, the rows and the cut |
| | (c) The root fails | Nobody misses it | One package stops every other |
| A member whose `repomd.xml` names no `primary` Quader reads | **(a) The root fails under the member's name (chosen)** | A list without a member's packages would take them from every client (Q-DEB-21) | The folder waits for the member |
| | (b) The member adds nothing | The others go on | Nobody is told |
| The name of a member that fails a root | **(a) Behind the code in the state, for who reads the configuration (chosen)** | As Debian's (R-API-090) | None |
| | (b) In the log | The state stays short | Who can act reads no log |

**Choice:** (a) in each.

**Applied in the spec:** R-RPM-019, R-RPM-021, R-RPM-029, Q-RPM-209.

### Q-RPM-114800 · A package a remote stores and its lists name no longer is decided by the version it was stored with

Status: **Decided by the development agent on 2027-01-01** (package BF-VIRTINDEX-1) — selected from the options below; it stands until the
owner objects.

Context: on an endpoint with exposure rules the version of a package file decides, and its file name carries no epoch. A package of a
virtual repository's remote member stays stored when the upstream's lists leave it out.

| Option | For | Against |
|---|---|---|
| **(a) The member path, the package's own path, `/files/`, its listings and the items operations read the version the package was stored with (chosen)** | Every route answers alike, with the epoch; one statement for a page and for a single file | The package routes read a statement of three arms |
| (b) The version of the file name | No read | A package of epoch 1 is decided as one of epoch 0 |
| (c) Such a package is not there | One rule for a file without a row | A client in the middle of an update, and a lock file, lose a file the repository holds |

**Choice:** (a). The stored version is that of the row the package was fetched by, else of its header; a package whose header Quader does not
read (`rpm.unread`) has the version of the row of its bytes, else of its file name, which states no epoch
([Q-RPM-20090](#q-rpm-20090--a-cached-package-no-row-names-is-identified-by-its-header)). While a list names the path, its rows decide, each
of them where several roots name it. A row or a stored package of another name than the file name's is decided beside the file name's.

**Applied in the spec:** R-RPM-029. Code: `RpmPathVersions` of [rpm.sql](../../../internal/meta/postgres/queries/rpm.sql), `memberVersions` and
`authorizeHeld` of [handlers_virtual.go](../../../internal/formats/rpm/handlers_virtual.go). Tests: unit
`TestR_RPM_029_AMemberPathIsDecidedOnTheMembersVersionWithItsEpoch`, `TestR_RPM_029_AStoredPackageFileIsExposedByTheVersionOfItsRow`;
integration `rpmvirtual`, "an endpoint that does not fill lists a remote member's package once its cache holds it".

## What this does not cover

### H-4001 · Fedora's and EPEL's metadata are unsigned; their remotes trust TLS

Component: the remote's signature check (R-RPM-017). Subject: remotes of the presets `fedora` and `epel`. Live since RPM-7. The
metadata are checked by nothing but TLS to `dl.fedoraproject.org`; packages keep their Fedora and EPEL signatures, which the client
checks with `gpgcheck=1`. What makes it real: a compromised upstream host or a TLS interception the outbound trust store accepts.

### H-4003 · Only remotes of Rocky Linux, AlmaLinux and openSUSE are matched against advisories

Component: R-RPM-027. Live. A package outside the match shows no finding:

| What | What the UI says | Why |
|---|---|---|
| Local repositories without `rpm.distribution` | not scanned | Their packages are the team's own |
| Remotes of a mirror on another host without `rpm.distribution` | not scanned | The host names the distribution, and a mirror's names none |
| Fedora, EPEL, CentOS Stream | not scanned | They publish no advisory data in OSV's form |
| Red Hat, SUSE's enterprise products, openEuler, Azure Linux, Photon OS, Mageia | not scanned | OSV has their records; Quader does not import them |
| openSUSE's packages below `non-oss/` and `repositories/`, and any package that names no release | no release | Q-RPM-13840, Q-RPM-13860 |

Two limits stay inside the match, and the UI does not show them: a record of openSUSE above the bound of a record's size (8 MiB) is left out
([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-006), two of 16,497 on 2026-12-26 [V]; and a package of openSUSE whose
epoch rose within a release is compared by the rest of its version (Q-RPM-13850). What makes it real: a team that runs packages of one of
these rows, or rebuilds public packages locally. A setting that names the wrong distribution gives findings of that
distribution and none of the right one: a package its advisories do not name reads as checked, without a finding.

### H-5284 · A module build can carry a finding of another stream's fix

Component: the matching of Rocky Linux's and AlmaLinux's packages (R-RPM-027, Q-RPM-100060). Subject: a package of a module
(`….module+el8…`, `….module_el8…`) in a repository of one of the two. Live. OSV's records name the module's stream only in their summary and
the stored package carries none, so a module build is compared with every record of its name in its release. A build of `nginx:1.20` is below
the fixed version of a record about `nginx:1.24` and gets that finding, whether or not its stream is affected. No finding that a record of the name states is missed by it.

No severity blocks by itself ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015): the finding is open, counts in the report
and the grade, and a dismissal lifts it; a repository refuses the version only when a triager blocks it. What would end it: the stream of the
stored package from the upstream's module metadata, and the stream of the record from a field OSV does not have today.

### H-4004 · A release past its end moves to an archive host

Component: the remote (R-RPM-015). Subject: a remote's root of a release the distribution retired (Rocky Linux and AlmaLinux move them to
vault hosts [I]). The upstream answers `404` and the remote serves what it stored until its period ends. What makes it real: a fleet on an
old release; a second remote of the archive host serves it.

### H-4005 · A client that reads `repomd.xml` just before a build's commit and its `.asc` just after fails once

Component: the publication (R-RPM-012). Subject: any root that changes while clients read it. dnf reads `repomd.xml` and then
`repomd.xml.asc` in two requests; a commit between them pairs an old file with a new signature, and the next run succeeds. What makes it
real: a root with uploads every few seconds and many clients; `Cache-Control: no-cache` keeps caches between them from widening the
window.

### H-4007 · No zchunk: a changed metadata file is downloaded whole

Component: R-RPM-005. Subject: dnf5 clients of large roots. A change of one package makes every client download the root's `primary`
again (about 2 MB per 10,000 packages compressed [I]). What makes it real: large roots that change often and many clients.

### H-4008 · A build's cost grows with the root, not with the change

Component: R-RPM-012. Subject: a root of 100,000 packages, whose build copies 242 MB of frames at the sizes of Fedora's (Q-RPM-4250). With uploads every few seconds
the builds follow each other. What makes it real: a CI that publishes into one large root; roots by release and architecture keep each
small.

### H-5179 · A remote takes an older signed repomd.xml again

Component: the remote's snapshot of a root (R-RPM-017). Subject: a remote whose upstream, or somebody between the two, answers with
an older `repomd.xml` and its valid signature. Live. RPM metadata carry no expiry, so the older state is stored and served; the
section **Indexes** says since when and from which date, and `quader_rpm_index_rollbacks_total` counts it
([Q-RPM-60590](#q-rpm-60590--an-older-index-is-taken-and-shown-not-refused)). Nothing refuses it, since a mirror that is behind and
a vendor that takes a release back look the same. What makes it real: a mirror that stays behind, or a TLS interception the outbound
trust store accepts. Not covered: a root whose `repomd.xml` names neither a time as its revision nor a time for each of its files,
or names one more than a day after its fetch, and the first pair stored after the root's row was dropped (the cache cleanup, a
restore without the remote caches, a new address): the comparison starts with it.

### H-4986 · A repository whose metadata name another server is not served

Component: the remote (R-RPM-016, [Q-RPM-212](#q-rpm-212--a-repository-whose-metadata-send-its-clients-to-another-server-is-refused)).
Subject: an upstream built with `createrepo_c --baseurl`, or whose `repomd.xml` or packages name an address of their own, also where that
address is the upstream's own. Every file that does is `502`, its packages are not listed, and a virtual over it keeps the root's previous
generation. The shadowing check (R-RPM-018) goes by the names of the root's last parse, and stays unknown for a root that never had one:
a first upload beside such a root is `503 shadow_check_unavailable` without `manage`. The connection test shows it, except for a list larger than it reads. Live since SRF-RPMBASE-1.
What makes it real: a vendor's repository built that way; none of the presets' is. What would end it: the packages at a base below the
remote's URL read as paths of the remote, or a rebuild of the metadata (option (b) of Q-RPM-212).

### H-5002 · A form of `primary` stored while no snapshot held it is served as stored

Component: the check of the two forms of `primary` ([Q-RPM-216](#q-rpm-216--the-two-forms-of-primary-are-held-to-one-checksum-of-the-lists-text)). Subject:
a root that names both. A form is held to the list when it is fetched, by the snapshot stored then; one the remote stored before is served as
stored. That happens to a file asked for by its name before a `repomd.xml` names it, to a download that ends after the snapshot changed, and to a
stored file a later `repomd.xml` names with another checksum of its text. The rows may then be another list than that form: a package it alone
names is missing from the remote's lists and the shadowing check, and is stored without a digest to hold it to. The delivery rules and the
vulnerability gate still hold, by its header, and `gpgcheck=1` checks its signature. Live. What makes it real: an upstream that means
harm, or forged metadata where nothing but TLS protects them (H-4001), together with a reader of the remote or a delayed download. What would
end it: the parse reading the stored forms of a changed snapshot, and the check bound to the snapshot of the request's start.

### H-5022 · A remote passes the SQLite form of the package lists on without reading it

Component: the examination of a remote's metadata (R-RPM-016, [Q-RPM-217](#q-rpm-217--the-sqlite-form-of-a-list-is-passed-on-as-named-not-read)).
Subject: `primary_db`, `filelists_db` and `other_db` of a root whose `repomd.xml` names them, 47 of 75 real roots. Each is the file the upstream
names, by the digest in its name and by the snapshot's checksum. Its content is not read, so the check for another server, the rows, the
shadowing check and the comparison with the XML list do not reach it. No client of R-RPM-023 reads it; `dnf reposync --download-metadata`
copies it. The yum of Enterprise Linux 7 and older, which Quader does not serve, downloads it by its documentation. Live. What makes it real:
such a host pointed at a remote or at a copy made through one, together with an upstream that means harm, or forged metadata where nothing but
TLS protects them (H-4001). What would end it: a decision to serve those clients, with a reader that holds the form to the XML list. For one
installation, a virtual repository over the remote ends it: Quader writes its root, which names no database.

### H-5232 · A build's lists take spool room on no caller's share

Component: the build (R-RPM-012, R-RPM-021). Subject: a replica that claims jobs. The lists of the root a build writes are in the replica's
spool until the publication, counted on no caller's share (`storage.spool.max_principal_percent`) and bounded by the spool's budget alone.
A build that finds no room gives its files back and waits, at most 7 min 45 s in each of its job's five attempts, one build of a replica at a
time, and holds one slot of the replica's queue `index` meanwhile; a second build that finds no room while one waits fails at once
([Q-REPO-190590](../repositories-and-proxy.md#q-repo-190590--an-index-build-without-temporary-room-waits-for-it-one-at-a-time)). Live.

### H-5068 · Members that are large together stop a virtual repository's folder

Component: the merge of a virtual repository (R-RPM-019, [Q-RPM-114530](#q-rpm-114530--a-folder-of-a-virtual-repository-has-the-size-of-one-folder)).
Subject: a folder several members hold. It has the size of one folder, which its members fill together: whoever may upload to a local member,
and the upstreams of the remote ones. Past it the folder keeps its last generation, and its state names the bound and what each member adds;
each member's own repository goes on. Live since RPM-8. What makes it real: members that are large together; Fedora's `Everything`, the largest
real folder measured, takes an eighth of the rows and a fifth of a list.

### H-4137 · A virtual's build holds a member's file in memory

Component: the virtual's build (R-RPM-021). Subject: a root of a large member. The build reads each file of a member whole as it is
compressed, at most 256 MiB and one at a time, before it streams it. The file is charged to the memory guard while it is held
([Q-ARCH-192350](../architecture.md#q-arch-192350--what-a-job-is-handed-is-charged-until-it-asks-for-the-next)). The merged attached documents are held too (R-RPM-020). The merged
`primary`, `filelists` and `other` are not: they go to the spool (Q-RPM-51830). Live since RPM-8, within the bound of a
member's file. What would end it: a reader that streams a member's file from the store and the upstream.

### H-4120 · A package is held to its row only once a parse names it

Component: the digests (R-RPM-016, Q-RPM-57). Subject: a package fetched through a remote before the parse of its root wrote its row,
one whose row names it by SHA-1 or SHA-512, or one whose entry does not read (Q-RPM-9710). The first is stored unchecked until the parse
removes it when its SHA-256 differs; the second is checked at the fill but not after a later parse; the third has no row and stays
unchecked. Live since RPM-6. What makes it real: a client that reads a root's
`primary` and a package within the first seconds of a new `repomd.xml`, against a forged upstream; the client's own check of the
package's checksum against `primary` refuses it.

### H-5120 · A cached package can keep the version of its file name

Component: the version of a cached package (R-RPM-016, Q-RPM-20090). Subject: a package with an epoch in a remote whose header did not read,
while a later release or a later row says another version. Live since SRF-RPMEPOCHCACHED-1. The file name's version and the mark `rpm.unread`
stay, since a second read changes no stored version. What makes it real: a package the reader refuses today.

Such a version shows no epoch and the vulnerability check compares it without one; the delivery rules take nothing from it. What helps: remove
the cached file, and the next request stores it anew. What would end it: a second read that may move a file to another version.

### H-5063 · A file whose upstream names only a SHA-1 checksum is held to SHA-1

Component: the digests of a remote (R-RPM-016, [Q-RPM-38](#q-rpm-38--upstream-metadata-are-read-element-by-element-and-merged-byte-for-byte)).
Subject: remotes of repositories written by an older createrepo, whose `repomd.xml` or `primary` names files by `sha` or `sha1`. Live for
such an upstream. The metadata name one checksum per file, so there is no stronger one beside it to prefer; Quader takes SHA-1 because dnf
and yum read those repositories, and refuses MD5. What makes it real: somebody between the upstream and Quader who can make a second file
with the SHA-1 of one the upstream published (a second preimage), for which no attack is known; an HTTPS upstream takes that position away.

### H-4178 · A client cannot tell an endpoint's cut from the whole tree by its signature

Component: endpoint exposure (R-RPM-029, Q-RPM-93). Subject: a client of an endpoint with rules on a local or a virtual repository. The
cut's `repomd.xml` is signed with the key that signs the whole tree on an endpoint without rules, so either verifies for a client of the
other; the signature binds the metadata to the repository, not to the endpoint. Live since RPM-EP. What makes it real: an interception
TLS does not stop that hands a client the other endpoint's metadata; a client then lists packages the endpoint does not serve (their
download answers `404`) or misses some it does. What would end it: a key per endpoint, named by that endpoint's setup.

### H-4177 · A record of Rocky Linux that names its CVEs in `related` only carries no KEV or EPSS flag

Component: the import of the advisories ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-006, Q-VULN-391). Subject: the
findings of a remote of Rocky Linux whose advisory is one of the 26 records (RLSA-2024:10218 to RLSA-2025:1443 on 2026-12-18) that name
the CVEs they fix in `related` and none in `upstream`. `related` is not read, since the language ecosystems name other vulnerabilities
there, so such a finding is never flagged as exploited, has no EPSS score and is not found by its CVE. Live since RPM-9, dormant on
2026-12-18: none of their CVEs was in the catalog [V]. What makes it real: the catalog listing one of them. What would end it: Rocky
Linux's export naming them in `upstream`, as its other 5,372 records do; the next full sync reads them then, with no change of Quader.

