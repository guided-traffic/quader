# Conda channels

Status: specified on 2026-12-17; built whole (R-CONDA-001 to R-CONDA-025). Every requirement names the package of [conda-plan.md](../../projektplan/plans/conda-plan.md) that builds it (`CONDA-<n>`); three of them are
small changes of the platform, which the plan's table names. Facts marked [V] were read in the code at `9c2924ad3` (2026-12-17).

This page specifies how Quader serves conda packages: the format `conda` with the classes `local`, `remote` and `virtual`; a repository
as one conda channel with its subdirs (`noarch`, `linux-64`, `osx-arm64`, …); the sharded index of CEP-16 as Quader's first index and the
classic `repodata.json` beside it, for conda, mamba and pixi; the upload of a `.conda` or `.tar.bz2` file into a local repository; how a
remote reads conda-forge and bioconda and checks each file against the record its upstream publishes; how a virtual repository takes each
package name from one member; the screens, the setup and the tests. Mechanisms shared by all formats are owned by other pages and only
refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-002, R-REPO-003, R-REPO-017, R-REPO-019, R-REPO-021, R-REPO-023) |
| Remote request path, flights, periods, the negative cache, egress, integrity against announced digests, presets, probes, the shadowing check, the reindex | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-016, R-REPO-024 to R-REPO-029, R-REPO-038, R-REPO-041, R-REPO-048, R-REPO-062, R-REPO-065, R-REPO-066) |
| The delivery rules of a remote and where they decide | [remote-curation.md](../remote-curation.md) (R-CUR-001, R-CUR-003, R-CUR-026) |
| Ingestion, items, raw deploy, deletes and the trash can | [storage.md](../storage.md) (R-STOR-004, R-STOR-007, R-STOR-018, R-STOR-022, R-STOR-023) |
| Basic credentials with any user name, Bearer tokens, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, name and path patterns, the cache fill, virtual repositories, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016) |
| The fetch of a version, the dependencies of a version, client setup, guides | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-079, R-API-086, R-UI-049) |
| Format contract, kit, untrusted input, read-your-writes indexes, the route table | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-012, R-ARCH-028; Q-ARCH-12) |
| Advisories, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-009, R-VULN-038, R-VULN-056) |
| The malware gate and what the scanner unpacks, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-007, R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-044), [bastion.md](../bastion.md) |

Covers: [features/formats/conda.md](../../features/formats/conda.md) (`PKG-CONDA-*`); every entry is covered, and where Quader does it
differently from the entry the requirement says so (labels, the asynchronous index, `current_repodata.json`, the setting of shards).

External references, normative wherever this page does not say otherwise: the conda enhancement proposals
[CEP-15](https://github.com/conda/ceps/blob/main/cep-0015.md) (`base_url`), [CEP-16](https://github.com/conda/ceps/blob/main/cep-0016.md)
(sharded repodata), [CEP-21](https://github.com/conda/ceps/blob/main/cep-0021.md) (`run_exports` in the index),
[CEP-26](https://github.com/conda/ceps/blob/main/cep-0026.md) (names), [CEP-35](https://github.com/conda/ceps/blob/main/cep-0035.md)
(`.conda` and `.tar.bz2`), [CEP-36](https://github.com/conda/ceps/blob/main/cep-0036.md) (the repodata schema),
[CEP-42](https://github.com/conda/ceps/blob/main/cep-0042.md) (channel relations), and the
[conda](https://github.com/conda/conda), [mamba](https://github.com/mamba-org/mamba) and [rattler](https://github.com/conda/rattler)
sources the tags below name.

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The channel URL, `https://quader.example.com/api/conda/<p>/<r>` *(example)*: what `.condarc`'s `channels`, `conda -c`, a pixi manifest's `channels` take |
| `<p>/<r>` | The project key and the repository key; `conda-local`, `conda-forge`, `conda-all` are example keys of the three classes |
| `<subdir>` | A subdir of CEP-26: `noarch`, or `<os>-<arch>` of lowercase letters and digits (`linux-64`, `linux-aarch64`, `osx-arm64`, `win-64`) |
| `<file>` | A package file `<name>-<version>-<build>.conda` or `.tar.bz2`: `numpy-2.3.5-py313h17eae1a_0.conda` *(example)* |
| `<hex>` | The SHA-256 of a shard's compressed bytes in lowercase hex, 64 characters |

Tags: [V] read in this repository's code at `9c2924ad3`; [V-doc] read on 2026-12-17 in conda 26.11.0's source, mamba 2.10.0's libmamba,
conda-libmamba-solver 26.12.0, rattler's `main` of 2026-12-17 (rattler_networking 0.34.15, the gateway pixi 0.87.0 pins is 0.39.1),
pixi 0.87.0's documentation, conda-anaconda-tos 0.3.0, conda-auth 0.2.2, or the CEP named; [V-run] seen on 2026-12-17 with conda 26.9.4
and mamba 2.9.0 of the image `condaforge/miniforge3:26.9.4-2` and with pixi 0.87.0 of its release container image, each run offline
against a logging HTTP server that served a channel of one package of 884 bytes, once in the classic layout and once sharded, and answered
`401` without the right Basic credentials; [V-live] one request to the host named, on 2026-12-17; [I] inferred, proven by the test the
requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| A channel is a URL; a client joins `<channel>/<subdir>/` with the index's file name and with a record's file name, and reads `noarch` and the subdir of its platform | [V-run] all three clients | R-CONDA-002 |
| conda 26.9.4 asks each subdir's `repodata_shards.msgpack.zst` first; after a `404` it asks `repodata.json.zst`, then `repodata.json`; with a shard index it fetches `<subdir>/<hex>.msgpack.zst` for the names it needs. It asks `<channel>/notices.json` and goes on after a `404`. `repodata_use_shards` is on by default since conda 26.5.0 | [V-run], [V-doc] `conda/base/context.py` | R-CONDA-006, R-CONDA-007 |
| mamba 2.9.0 sends `HEAD` for `repodata.json.zst` and `repodata_shards.msgpack.zst` of each subdir, `GET`s the shard index when its `HEAD` answered `200`, else `repodata.json` | [V-run] | R-CONDA-002, R-CONDA-006 |
| pixi 0.87.0 asks each subdir's shard index first (`pixi search` every subdir it knows, 37 of them; `pixi add` its platform's and `noarch`), then sends `HEAD` for `repodata.json.zst` and `repodata.json.bz2` and `GET`s `repodata.json`; with an index it fetches `<hex>.msgpack.zst`. A `404` of a platform subdir is an empty subdir | [V-run] | R-CONDA-006, R-CONDA-007 |
| rattler checks a shard's bytes against the hash the index names (`ShardHashMismatchError`); conda keeps a shard in its cache under the hash and checks nothing | [V-doc] rattler `gateway/sharded_subdir/mod.rs`, conda `_private/shards/cache.py` | R-CONDA-006, Q-CONDA-8 |
| A `404` of `noarch/repodata.json` makes conda refuse the channel (`UnavailableInvalidChannel`); a `404` of another subdir is an empty subdir | [V-doc] conda `core/subdir_data.py` | R-CONDA-007 |
| conda-libmamba-solver reads `repodata.json` and ignores `current_repodata.json` unless the user sets `repodata_fns`; conda's own fetch falls back from `current_repodata.json` to `repodata.json` after a `404`. conda's documentation calls JLAP deprecated ("jlap and lock no longer supported") | [V-doc] conda-libmamba-solver 26.12.0, conda `core/subdir_data.py`, `base/context.py` | Q-CONDA-3 |
| Credentials: conda sends Basic from a URL's userinfo, else from `.netrc`; mamba lets curl read `.netrc` and reads `~/.mamba/auth/authentication.json` (Basic, Bearer, an anaconda token); pixi reads what `pixi auth login` stored (keyring or `~/.rattler/credentials.json`; Bearer, Basic, an anaconda token) and `.netrc`. All three sent Basic from `.netrc` on every request, before any `401` | [V-doc] conda `gateways/connection/session.py`, libmamba, rattler_networking; [V-run] | R-CONDA-020 |
| Without credentials conda ends with "HTTP 401 Unauthorized … The credentials you have provided for this URL are invalid", mamba with "Transfer finalized, status: 401", pixi with "HTTP status client error (401 Unauthorized)" | [V-run] | R-CONDA-020, R-CONDA-025 |
| conda takes `/t/<token>` anywhere in a channel URL as an anaconda token (`/t/([a-zA-Z0-9-]*)`) and strips a trailing known subdir from a channel URL: `…/api/conda/t/r1` became the channel `…/upstream/q.example/api/conda`, `…/api/conda/p/noarch` the channel `…/api/conda/p` | [V-doc] conda `common/url.py`; [V-run] | R-CONDA-002, Q-CONDA-18 |
| A bare channel name is `<channel_alias>/<name>`: with `channel_alias: <quader>/api/conda/upstream`, `conda-forge` is `<quader>/api/conda/upstream/conda-forge` | [V-run] | R-CONDA-021 |
| Miniforge's `/opt/conda/.condarc` adds the channel `conda-forge` and, for mamba, `mirrored_channels` of conda-forge to two public hosts; a user's `.condarc` with `mirrored_channels: conda-forge: [<url>]` replaces that list for mamba; conda reads no `mirrored_channels` | [V-run] | R-CONDA-021, R-CONDA-025 |
| mamba 2.9.0 loads every channel `mirrored_channels` names as a channel of its own, beside those of `channels`, also when no `channels` entry names it; a mirror that answers `404` fails the command ("Subdir conda-forge/noarch not loaded!") | [V-run] 2026-12-18 | R-CONDA-021, Q-CONDA-73 |
| conda 26.9.4 and mamba 2.9.0 read Miniforge's `channels: [conda-forge]` beside a user's `channels`: with the user's `channel_alias` at the project upstream and the preset `upstream/conda-forge` off, `conda create` failed with "UnavailableInvalidChannel: HTTP 404 Not Found for channel conda-forge <…/api/conda/upstream/conda-forge> The repository is disabled." and mamba with "Subdir conda-forge/noarch not loaded!"; with neither `channel_alias` nor `mirrored_channels` both installed from the repository and read conda-forge from its public address | [V-run] 2026-12-18 | R-CONDA-021, Q-CONDA-73 |
| conda 26.9.4 and mamba 2.9.0 read `custom_channels: {<name>: <base>}` as the channel `<base>/<name>` for that name alone (`-c bioconda` asked `<base>/bioconda`); mamba reads Miniforge's `mirrored_channels` of a name before `custom_channels` (with `custom_channels` of conda-forge alone, mamba read conda-forge from Miniforge's public mirrors), a user's `mirrored_channels` of the name before both | [V-run] 2026-12-18 | R-CONDA-021, Q-CONDA-73 |
| pixi 0.87.0 (rattler) links no package whose `info/` lacks `paths.json` ("failed to read 'paths.json' … info/files"); conda 26.9.4 installs such a package and links none of its files | [V-run] 2026-12-18 | R-CONDA-025 |
| conda and mamba of Miniforge verify TLS against `/opt/conda/ssl/cacert.pem`, which `certifi.where()` names too, not the system's bundle; pixi verifies against its own copy of the public roots unless its configuration says `tls-root-certs = "system"` (`"native"` is deprecated) | [V-run] 2026-12-18 | R-CONDA-025 |
| pixi's `[mirrors]` maps a channel URL or a host prefix to other URLs and reads the index from the first | [V-doc] pixi 0.87.0 `docs/reference/pixi_configuration.md` | R-CONDA-021 |
| conda-anaconda-tos 0.3.0 asks `<channel>/terms.json` of every channel; its acceptance header `Anaconda-ToS-Accept` goes only to `repo.anaconda.com` | [V-doc] `conda_anaconda_tos/remote.py`, `plugin.py` | Q-CONDA-13, H-4048 |
| conda-forge on `conda.anaconda.org`: linux-64 `repodata.json` 483,915,216 bytes, `.zst` 62,331,906, `current_repodata.json` 91,405,954, `repodata.jlap` `404`, the shard index 587,822 bytes (14,487 names); noarch `repodata.json` 202,459,665, `.zst` 30,536,646, the shard index 998,863 bytes (24,416 names); `channeldata.json` 24,160,860; everything `max-age=1200` with `ETag` and `Last-Modified`; a package file served by the same host, `200`, no redirect | [V-live] | R-CONDA-012, R-CONDA-013, R-CONDA-016 |
| Shards lie at `<subdir>/<hex>.msgpack.zst`, `max-age=1200`; a shard's name is the SHA-256 of its compressed bytes; the index's `base_url` and `shards_base_url` are empty; a shard's records carry `run_exports` and their `md5` and `sha256` as bytes; the classic `info` holds `subdir` alone and `repodata_version` is 1 | [V-live], [V-doc] CEP-16 | R-CONDA-006, R-CONDA-012 |
| bioconda: linux-64 `repodata.json` 37,774,224 bytes, `.zst` 5,855,509, the shard index 282,348 bytes (6,874 names); 604 of its linux-64 names and 166 of its 8,654 noarch names are conda-forge's too | [V-live] | R-CONDA-017 |
| `repo.anaconda.com/pkgs/main`: noarch `repodata.json.zst` 985,092 bytes, `max-age=1800`, no shard index (`404`), `terms.json` `200` | [V-live] | Q-CONDA-13 |
| OSV knows no ecosystem of conda (`ecosystems.txt`; `conda/all.zip` answers `404`) | [V-live] | R-CONDA-023 |
| A `.conda` is a zip of stored members `metadata.json`, `info-<stem>.tar.zst` and `pkg-<stem>.tar.zst`; a `.tar.bz2` one bzip2 tar; `info/index.json` is the record's source | [V-doc] CEP-35 | R-CONDA-004 |
| conda-forge's `copernicusmarine-extra-2.5.3-pyhd8ed1ab_0.conda` (12,315 bytes) and `django-fsm-log-6.0.0-pyhd8ed1ab_0.tar.bz2` (16,914 bytes) of `noarch`, read by Quader's reader: the records' `name`, `version`, `build`, `build_number`, `depends`, `license`, `noarch`, `subdir`, `timestamp`, `md5`, `sha256` and `size` equal conda-forge's `repodata.json` | [V-live] 2026-12-17 | R-CONDA-004, R-CONDA-005 |
| conda-index 0.13.0 leaves `arch`, `binstar`, `has_prefix`, `machine`, `mtime`, `operatingsystem`, `platform`, `requires_features`, `target-triplet` and `ucs` of `index.json` out of a record and writes `md5`, `sha256` and `size` itself; conda-forge's noarch `repodata.json` names `arch` and `platform` in 2,936 of its 406,250 records | [V-doc] conda-index `index/cache.py` (`filter_fields`); [V-live] 2026-12-17 | R-CONDA-005 |
| conda-forge's record of `django-fsm-log-6.0.0-pyhd8ed1ab_0.tar.bz2` names `license_family`, which the file's `index.json` does not hold and conda-index does not write: the channel adds it to its index [I] | [V-live] 2026-12-17 | R-CONDA-005 |
| A classic index that holds one text that is no UTF-8 is refused whole by conda 26.9.4 (`UnicodeDecodeError`), mamba 2.9.0 and pixi 0.87.0: no package of the subdir can be installed | [V-run] 2026-12-23 | R-CONDA-005, Q-CONDA-76 |
| pixi 0.87.0 types a record's members: with half a surrogate pair in one, a known member twice, a text for `timestamp`, a time past the year 9999, `null` for a list or another wrong kind it reads no record of that package's name ("failed to extract repodata records"); the channel's other names stay readable, and conda and mamba read all of them | [V-run] 2026-12-23 | R-CONDA-004, Q-CONDA-76, H-4955 |
| Of a record's `name` used twice, conda 26.9.4 and mamba 2.9.0 take the first, conda with `--solver classic` the last, and pixi 0.87.0 refuses the record; none of them reads `Name` | [V-run] 2026-12-23 | R-CONDA-018, Q-CONDA-77 |
| conda-forge (`linux-64`, `noarch`), bioconda (`linux-64`, `noarch`) and Anaconda's `main` (`linux-64`, `noarch`, `osx-64`, `win-64`), `r` (`linux-64`, `noarch`) and `msys2` (`win-64`, `noarch`): of 1,901,239 records none holds a name twice, a text that is no UTF-8, a typed member of another kind, `url` or `urls`, or another `name`, `version`, `build`, `subdir` or `fn` than its file name's | [V-live] 2026-12-23 | Q-CONDA-76, Q-CONDA-77 |
| Which server a package comes from when a classic index names another place for it: the table [below](#an-index-that-names-another-place-for-its-files) | [V-run] 2026-12-24 | R-CONDA-013, Q-CONDA-80 |
| conda-forge (`linux-64`, `linux-aarch64`, `linux-ppc64le`, `noarch`, `osx-64`, `osx-arm64`, `win-64`), bioconda (five subdirs), Anaconda's `main` (ten), `r` (six) and `msys2` (six), nvidia's and pytorch's `linux-64`: no `base_url`, `url` or `urls` in any letter case at any depth of the 36 indexes, their `info` holds `subdir` alone, none has a member beside CEP-36's; nor do 22 shards of conda-forge's `linux-64` (13,921 records) | [V-live] 2026-12-24 | Q-CONDA-80 |
| Python's `tarfile` (3.14.10, under conda-package-handling 2.6.0) writes the second path of one file as a hard link entry after the first. conda-package-handling writes `info/` first, so in a `.tar.bz2` a content file that is one with a file of `info/` is the link, after `info/`; a `.conda`'s two tars hold no link between them; two files of `info/` that are one are a link inside `info/` in both forms. conda-package-handling extracts every such file | [V-run] | R-CONDA-004, Q-ARCH-10800 |
| conda-package-handling 1.7.0 writes a `metadata.json` of 0 bytes. It and 2.0.1 compress both tars at level 22 without stating the size, so each declares a window of 128 MiB whatever it holds. The changelog fixes the first in 1.8.0; 2.0.2 compresses at level 19, and 2.1.0 states the size [V-doc] | [V-run] 2026-12-24 | R-CONDA-004, Q-ARCH-1598, Q-CONDA-82 |
| conda 26.9.4, mamba 2.9.0 and pixi 0.87.0 each install a package of conda-package-handling 1.7.0 and one of 2.0.1, its file linked, without a warning | [V-run] 2026-12-24 | R-CONDA-004, Q-CONDA-82 |
| A channel's `info` may hold `channel_relations`: `base` and `overrides`, channels a client reads beside this one, before or after it, each a path from this channel's address that starts with `../`, also `../../<x>/<y>`; both index forms carry the same. Whether a client asks its user before it reads such a channel is left open | [V-doc] CEP-42, read on 2026-12-24 | R-CONDA-006, R-CONDA-012, R-CONDA-013, Q-CONDA-83 |
| A channel's `info` may hold `virtual_package_detectors`: an object from the name of a detector package of the same channel to 1 to 16 names of virtual packages, at most 64 detectors, alike in `repodata.json` and in a shard index. The detector is fetched from the channel that registers it. pixi asks its user once per channel before it runs one. The text is a draft and may change. The heads of five channels' `noarch/repodata.json` (conda-forge on two hosts, Anaconda's `main`, prefix.dev's bioconda and robostack-staging) hold none [V-live] | [V-doc] the draft "Channel Registration of Virtual Package Detectors" (pull request 192 of conda/ceps) and pixi's `docs/advanced/virtual_package_detectors.md`, read on 2026-12-24 | R-CONDA-012, R-CONDA-013, Q-CONDA-87 |
| prefix.dev answers an index and a package file with `303` to `packages.prefix.dev`, which a remote follows (R-REPO-039). The shard index of its bioconda names `shards.prefix.dev` as `shards_base_url`: without that host in `extraHosts` a shard answers `502 foreign_host_denied` and conda 26.9.4 ends with an error, which the connection test says before the remote is saved (Q-CONDA-20060); with it, conda installed `any2fasta` from the remote, its dependencies from one of conda-forge | [V-run] 2026-12-24 | R-CONDA-012 |

### An index that names another place for its files

Run on 2026-12-24 with conda 26.9.4 (its default solver and `--solver classic`), mamba 2.9.0 of the image, mamba 2.10.0 of conda-forge and
pixi 0.87.0, offline against two logging servers, one package of a few hundred bytes [V-run]. **Other** is a file fetched from the place
the index names, **channel** one fetched beside the index.

| The classic index holds | conda | conda, classic solver | mamba 2.9.0 | mamba 2.10.0 | pixi |
|---|---|---|---|---|---|
| `info.base_url`, `repodata_version` 1 | channel | **other** | channel | channel | **other** |
| the same, `repodata_version` 2 | **other** | **other** | **other** | **other** | **other** |
| a second `info` with a `base_url` behind the records, version 1 / 2 | channel / **other** | **other** | channel / **other** | channel / **other** | refuses the index |
| `base_url` twice, the address first, then `""`, version 2 | **other** | channel | **other** | **other** | refuses the index |
| `base_url` twice, `""` first, then the address, version 2 | fails | **other** | fails | fails | refuses the index |
| `base_url` beside an empty `BASE_URL`, version 2 | **other** | **other** | **other** | **other** | **other** |
| `BASE_URL` or a record's `URL` alone | channel | channel | channel | channel | channel |
| a record's `url` or `urls` | channel | channel | channel | **other** | channel |
| a record's `url` twice, the address first | channel | channel | channel | **other** | channel |
| the same `url` in a document that is no JSON (a `\` before a quote outside a text) | channel | refuses the index | channel | **other** | refuses the index |
| `url` of a wheel in `v3.whl` | no such package | no such package | no such package | no such package | **other** |
| the three names deeper in a record, a record's `fn`, `channel`, or an address as its file name | channel | channel | channel | channel | channel, none for the file name |

In a shard every client that reads shards takes a package whose record has `url` or `urls` from the channel; pixi takes a wheel by its `url`
in `v3.whl` from the other place.

## The format

### R-CONDA-001 · The Conda format and its descriptor
Priority: **P2** · Covers: PKG-CONDA-001

Status: **Built** (CONDA-6: the format registered with the class `local`, its descriptor's facts of that class,
[format.go](../../../internal/formats/conda/format.go), the data port [store.go](../../../internal/formats/conda/store.go) and its
implementation [formatdata/conda](../../../internal/formatdata/conda/store.go), `RemovalLocker`, `ItemsRestorer`, `RawDeployer` and
`ScreenPublisher`; the kit `TestR_CONDA_001_R_CONDA_002_Conformance`. CONDA-7: the class `remote` with its periods, probe, document
bound, catalogue and version canon, [remote.go](../../../internal/formats/conda/remote.go) and
[catalogue.go](../../../internal/formats/conda/catalogue.go) (Q-CONDA-39). CONDA-8: the presets, [presets.go](../../../internal/formats/conda/presets.go). CONDA-10: the class `virtual`,
[virtual.go](../../../internal/formats/conda/virtual.go) and [handlers_virtual.go](../../../internal/formats/conda/handlers_virtual.go).
CONDA-11: the clients, `VersionLiner` and `DependencyRanges`, [setup.go](../../../internal/formats/conda/setup.go),
[cleanup.go](../../../internal/formats/conda/cleanup.go), [dependencies.go](../../../internal/formats/conda/dependencies.go). GAP-60: a copy
and a move into a local repository, [copy.go](../../../internal/formats/conda/copy.go) (Q-CONDA-60770); unit
`TestR_CONDA_001_ACopyIsListedAsItsUploadWouldBe`, `TestR_CONDA_009_ACopyIsRefusedWhereAnUploadIs`, integration `condalocal` and
`condaremote`).

The format `conda` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V]). Its package is
`internal/formats/conda`, its data port `internal/formatdata/conda` (Q-CONDA-1), and its rule libraries the leaves
`internal/formats/conda/version` and `internal/formats/conda/condapkg`, which both import (Q-CONDA-23), and the codecs of its indexes the
leaf `internal/formats/conda/repodata` (Q-CONDA-28). Its descriptor:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `conda`, `Conda` | the name the clients and the CEPs use |
| `classes` | `["local","remote","virtual"]` | PKG-CONDA-001 |
| `protocolBasePath` | `/api/conda/{project}/{key}/` | the channel URL (R-CONDA-002) |
| `upstreamPresets` | `conda-forge`, the default; `bioconda`; Anaconda's `anaconda-main`, `anaconda-r`, `anaconda-msys2` with their terms (CONDA-8) | R-CONDA-016, Q-CONDA-13 |
| `probePath` | `noarch/repodata.json` | CEP-26: a channel is a URL with `noarch/repodata.json` below it |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `1200`, `600` | Q-CONDA-12 |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on the package name |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local package keeps remotes away from its name (R-CONDA-017) |
| `wiki`, `unlistable`, `namespaces`, `checksumSidecars` | `false`, `false`, none, `false` | the clients read the index; the hashes are in the records |
| `clients` | `conda`, `mamba` (mamba and micromamba), `pixi`; each client's setup names `curl` for the publish | R-CONDA-020, R-CONDA-021 |
| `PropertyPrefix` | `conda.` | `conda.name`, `conda.version`, `conda.build`, `conda.buildNumber`, `conda.subdir`, `conda.noarch`, `conda.license` on every package file (R-CONDA-005) |
| `MaxDocumentBytes` | 256 MiB | a remote's classic `repodata.json.zst` (62 MB for conda-forge's linux-64) and shard index; `proxy.max_metadata_bytes` bounds it too |
| `VersionCanon` | the version as written, ordered by conda's `VersionOrder` | delivery rules, cleanup and the catalogue (R-CONDA-003) |
| `Catalogue` | `Lookup`, `Search`, no levels; the hint `condaIndex` | R-CONDA-016, Q-CONDA-45 |
| `VersionFetch` | `FetchAnyFile`, every package file linked to the version | a version is one name and version, with a file per subdir and build (Q-CONDA-33); reading an index is no fetch |
| `FileProperties` | `conda.subdir`, `conda.build`, `conda.buildNumber`, `conda.noarch` | the properties that differ between the files of one version (Q-CONDA-33) |
| `DownloadUnit` | `DownloadUnitVersion` | one file is one download |
| `Probes` | a `HEAD` of a package file (`conda.file.get`, *file*) | R-REPO-065 asks every remote format for one; a `HEAD` names one file of a version, and no client sends one [V-run] (Q-CONDA-45) |
| `RefusedKeys` | every subdir conda knows (`noarch`, `linux-64`, … 19 names) | Q-CONDA-18; the platform's check is built (CONDA-2, R-REPO-002, Q-REPO-650) |
| Bastion facts | error shape `problem`; no route read with a body but the upload | R-CONDA-024 |

- The format implements, of R-ARCH-008's tables, `ItemsCopier`, `ItemsRestorer`, `RemovalLocker`, `RawDeployer`, `ScreenPublisher`, `VersionLiner` and
  `DependencyRanges`; on its remote adapter `FillInspector`, `Catalogue` and `ProbeHinter`. It implements no `VulnerabilityAdapter`
  (Q-CONDA-19), no `Exposure` (the Deferred table), no `Deprecator`, no `Yanker` and no `MirrorLister` (a remote of conda-forge holds what
  its clients fetched, never the channel).
- **A copy and a move** (R-STOR-019, R-STOR-119) take a version whole, its files of every subdir and build, into a local repository, out of
  a local or a remote one. The target treats each file as an upload of it (Q-CONDA-60770):

  | What | In the target |
  |---|---|
  | The path | the source's; one the target holds with the same bytes stays as it is, with other bytes or in the trash refuses the version (R-CONDA-009) |
  | The claim, the ownership, the shadowing check, the quota | an upload's, asked once for the version; the first upload into a name that holds only copies of a remote's versions is checked as a new name's (R-CONDA-017) |
  | The record and the facts | the source's row of the file; the version tells what its files in the target tell (R-CONDA-023) |
  | What the record's members hold | checked as an upload's (R-CONDA-005): a remote's file whose upload would be refused refuses the version (`422 upload_would_be_refused`, [Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)) |
  | The shard of the name in each subdir | written once for all the versions of one copy, within the bound of an upload (R-CONDA-008); the next index lists every file |
  | **Not checked** | stays on a file a remote stored unverified (R-CONDA-014) |
  | The audit log | `package.published` per file, with the source repository as `copiedFrom` |
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/conda`, `internal/formatdata/conda` and
  the composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]).

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers; `TestR_API_079_…` holds `FetchAnyFile`; the kit runs over the format
  (`TestR_CONDA_001_R_CONDA_002_Conformance`).
- Unit (`conda`): a copied version is listed by the source's shards, once however often it is copied; each refusal of an upload refuses
  the copy and leaves nothing of it, a record an upload is refused for included; a file whose path is no package file of the version refuses
  it too (`TestR_CONDA_001_ACopyTakesTheFilesOfItsVersionAlone`), and the version tells only of the files the copy brought
  (`TestR_CONDA_001_ACopyTellsOnlyOfTheFilesItBrought`). Integration (`condalocal`): a version of two subdirs copied into another channel and one moved; the
  target's indexes list them, the source's no longer the moved one. Integration (`condaremote`): a remote's unverified file copied into a
  local channel keeps its mark, and no name is claimed for it; a remote's file whose upload would be refused is not copied.

### R-CONDA-002 · The channel URL and its routes
Priority: **P2** · Covers: PKG-CONDA-002, PKG-CONDA-015

Status: **Built** (CONDA-6: the routes of the class `local`, [routes.go](../../../internal/formats/conda/routes.go), the problem
answers, [errors.go](../../../internal/formats/conda/errors.go); integration `condalocal`. CONDA-7: the remote's kinds and
`conda.terms.get`; integration `condaremote`. CONDA-10: the virtual's, [handlers_virtual.go](../../../internal/formats/conda/handlers_virtual.go);
integration `condavirtual`).

A repository is one channel; its URL is `<repo>`. The routes below `/api/conda/{project}/{key}/`, mounted by the dispatcher as every
format's (R-ARCH-005):

| Method and path | Route | Classes | Kind | Answer |
|---|---|---|---|---|
| `GET`, `HEAD` `<subdir>/repodata_shards.msgpack.zst` | `conda.shards.get` | all | `Computed` | the shard index (R-CONDA-006): rendered on a local and a virtual, fetched on a remote |
| `GET`, `HEAD` `<subdir>/<hex>.msgpack.zst` | `conda.shard.get` | all | `Computed` | one shard, immutable: a row of `conda_shards` on a local (Q-CONDA-35), an item the engine fetches on a remote (Q-CONDA-42) |
| `GET`, `HEAD` `<subdir>/repodata.json`, `<subdir>/repodata.json.zst` | `conda.repodata.get` | all | `Computed` | the classic index (R-CONDA-007): rendered on a local, fetched on a remote, rendered or built on a virtual |
| `GET`, `HEAD` `<subdir>/<file>` | `conda.file.get` | all | `Download` | a package file |
| `PUT` `<subdir>/<file>` | `conda.file.put` | local (virtual: CONDA-10) | `Upload` | a file's publish (R-CONDA-008) |
| `GET`, `HEAD` `terms.json` | `conda.terms.get` | remote | `Metadata` | the upstream's channel terms as it serves them (R-CONDA-013) |

- A route has one kind for every class, as [routes.go](../../../internal/formats/conda/routes.go) declares it [V]; how a class answers
  stands in the last column.
- `<repo>` takes the URL with or without a last slash. A `<subdir>` that is no subdir of CEP-26 is no route. Any other path answers `404`,
  `current_repodata.json`, `repodata.json.bz2`, `repodata.jlap`, `channeldata.json` and `notices.json` included (Q-CONDA-3); a method a
  route does not take answers `405` with `Allow`.
- **One repository, one channel** (Q-CONDA-1): a channel's labels (`<channel>/label/<name>/…`) and sub-channels are no part of a
  repository. A team that needs a second channel creates a second repository.
- **Errors** are the problem document of the management API (`catalog.ShapeProblem`, [bastion.go](../../../internal/formats/catalog/bastion.go)
  [V]); the clients print the status and their own line, never the body [V-run]. A file, a shard or a subdir the repository does not
  hold answers `404`, never `403` or `500`: a platform subdir without packages is an empty one to every client (R-CONDA-007).
- **No project and no repository has the key `t`**, which conda would take for the start of a token (`/t/<key>`): a key has two characters or
  more ([authorization.md](../authorization.md) R-AUTHZ-026, R-REPO-002), and a create of a shorter one answers `422 validation_failed` with
  that rule (unit `TestR_CONDA_002_NoKeyIsTheStartOfACredential`).

Acceptance criteria:

- Integration (`condalocal`): each route answers its class; `current_repodata.json` and `repodata.jlap` `404`; `PUT …/noarch/x.json`
  `404`; `DELETE` of a file `405` with `Allow: GET, HEAD, PUT`.

### R-CONDA-003 · Names, versions, builds, subdirs and file names
Priority: **P2** · Covers: PKG-CONDA-004

Status: **Built** (CONDA-4): [names.go](../../../internal/formats/conda/condapkg/names.go),
[filename.go](../../../internal/formats/conda/condapkg/filename.go), [version.go](../../../internal/formats/conda/version/version.go);
unit `TestR_CONDA_003_*`.

- **Names, versions and builds** follow CEP-26: a name matches `^(([a-z0-9])|([a-z0-9_](?!_)))[._-]?([a-z0-9]+(\.|-|_|$))*$` and has at
  most 64 characters; a version has only digits, lowercase letters, `.`, `_`, `+` and `!`, at most 64; a build matches
  `^[a-zA-Z0-9_\.+]+$`, at most 64. A name is compared as written: CEP-26 allows no capital letter.
- **A file name** is `<name>-<version>-<build>.conda` or `.tar.bz2`, at most 211 characters. A version and a build hold no `-`, so the name
  is the file name without its last two `-` parts: that is how a remote and a virtual find a file's name and its shard (R-CONDA-014).
- **A subdir** is `noarch` or matches `^[a-z0-9]+-[a-z0-9]+$`, at most 32 characters; any such subdir is taken, not only those conda
  knows (pixi knows `android-*`, `ios*` and `linux-loongarch64`, which conda does not [V-run]).
- **The order of versions** is conda's `VersionOrder` ([V-doc] `conda/models/version.py`): an epoch before `!`, a local part after `+`,
  components split at `.` and `_`, numbers compared as numbers, `dev` before every pre-release, `post` after the release. A version of a
  build is the version; two files of one version with other builds (`py312_0`, `py313_0`) are files of one version, ordered by
  `build_number`. A version that conda's order cannot read is refused at the upload (R-CONDA-008), and so is one with a character
  CEP-26 does not allow, although `VersionOrder` would read it (a capital letter, `-`, `*`; Q-CONDA-24). A file
  name with a capital letter or `*` in its version is no path of a channel: a `PUT` of it and a remote's `GET` answer `404`, a deploy through
  `/files/` `400`, also where the upstream's index lists the file.
- **The stored sort key** of a version (R-API-029) encodes this order: each list of components, and each component, is an endless
  sequence padded with zeros, written as its values other than zero with the count of zeros before each, so that a byte comparison of two
  keys is conda's comparison of the two versions.

Acceptance criteria:

- Unit (`conda/condapkg`, `conda/version`): the regexes' edges from CEP-26's examples; the order, and the key's order, against the
  tables of conda 26.11.0's `tests/models/test_version.py`; the name of a file name with `-` in the name (`r-base-4.5.2-h0_0.conda` is
  `r-base`). Checked once against conda 26.9.4's own `VersionOrder` [V-run]: 1,500 generated strings, the same 981 read as versions and
  the same order on every pair.

### R-CONDA-004 · A package file and what is read of it
Priority: **P2** · Covers: PKG-CONDA-004, PKG-CONDA-010

Status: **Built** (CONDA-4: the readers, their bounds and checks and the refusal `400 conda_invalid_package`,
[package.go](../../../internal/formats/conda/condapkg/package.go), [record.go](../../../internal/formats/conda/condapkg/record.go), unit
`TestR_CONDA_004_*`; CONDA-6: the publish that calls them, [upload.go](../../../internal/formats/conda/upload.go), and `Inspect`'s
`422 content_refused` of a file that reaches the repository otherwise; CONDA-7: a remote fill's `502`, `inspectFile` of
[remote_fill.go](../../../internal/formats/conda/remote_fill.go), unit `TestR_CONDA_014_*`; SRF-CONDAZSTD-1: the files of
conda-package-handling before 2.0.2 and the charge; SRF-CONDAINFO-1: a large `info/`; SRF-CONDAWINDOW-1: one that
repeats content from far back; SRF-READERDEADLINE-1: the refusal that names the time; SRF-INSTALLSCRIPTS-5: the lists of files; SRF-CONDASIZE-1 and SRF-ZIPDESCRIPTOR-1: one size and one method for a member, unit `TestR_ARCH_028_AZipMemberHasOneSize`,
`TestR_ARCH_028_AZipMembersHeadersAgree`).

Quader reads a package file it stores (an upload, a remote's fill) with the bounded readers of R-ARCH-028 (`internal/formats/untrusted`
[V]), each within the deadline of its limits. A copy's file was read when its source stored it; the copy holds the record of that read to
what an upload's record is held to (R-CONDA-005) and reads no file:

| File | What is read | Bounds |
|---|---|---|
| `.conda` (Q-CONDA-25, Q-CONDA-82) | a zip of exactly `metadata.json`, `info-<stem>.tar.zst` and `pkg-<stem>.tar.zst`, each stored (CEP-35), `<stem>` the file name without `.conda`; `metadata.json` names `conda_pkg_format_version` `2` or has no byte; a member's two headers state one size ([Q-ARCH-7331](../architecture.md#q-arch-7331--the-shared-zip-reader-refuses-a-member-with-two-sizes)); the info member, a Zstandard tar, walked to its end, every entry below `info/`. `pkg-<stem>.tar.zst` is not opened here | `metadata.json` 64 KiB; the info member, compressed and decompressed, R-ARCH-028's `StreamBytes` (2 GiB), within its 30 s deadline; 50,000 entries (Q-CONDA-86); the window its content needs within 128 MiB ([Q-ARCH-7330](../architecture.md#q-arch-7330--a-conda-package-and-the-malware-walk-are-read-with-a-window-of-up-to-128-mib)), whatever its header declares ([Q-ARCH-1598](../architecture.md#q-arch-1598--a-packages-zstandard-tar-is-held-to-the-window-its-content-needs)), charged to the replica's memory (Q-CONDA-81); the ratio of a file read 100:1 |
| `.tar.bz2` (Q-CONDA-26) | one bzip2 tar, read until its run of `info/` entries has ended: conda-package-handling writes `info/` first [V-run], so the walk stops before the first entry outside `info/` after one inside, whose header is not held to the tar reader's rules; when `info/` lies last, the whole stream (H-4050). That entry and every one after it are not seen ([H-4051](#h-4051--the-content-of-a-conda-package-beside-info-is-not-read)) | the same `StreamBytes`, deadline and 50,000 entries, those before an `info/` that lies last included; the ratio of a file read 100:1 |

- **What it reads** of `info/`: `index.json` (required), `run_exports.json`, `about.json`, each a regular file of at most 1 MiB and a JSON
  object within R-ARCH-028's bounds. One that is a hard link to an earlier file reads as that file, whose content a second walk within the
  same deadline fetches ([Q-ARCH-10800](../architecture.md#q-arch-10800--a-hard-link-to-an-earlier-file-reads-as-that-file-for-a-format-that-asks)).
  Every entry the walk passes is held to the tar reader's rules: a name used twice (`./info/index.json`
  beside `info/index.json` included), a second spelling of one of the three or of a list of files (`info/Index.json`, Q-ARCH-1586), a name
  outside the package,
  a hard link to anything but an earlier file, a link out of the package, an entry a client would write through a link
  ([Q-ARCH-1597](../architecture.md#q-arch-1597--an-archive-holds-no-entry-a-client-would-write-through-one-of-its-links)) and one with two
  extension headers of a kind (Q-ARCH-1600) are refused.
- **The list of the package's files**, `info/paths.json` and `info/files`, each of at most 24 MiB, is read for the names of its link scripts
  alone, a `paths.json` charged to the replica's memory. A list that does not read refuses no package (R-CONDA-11570). The payload is read
  later, by a job, and only of a package that names a link script.
- **What it checks**: `index.json` names `name`, `version`, `build`, `build_number` (an integer from 0) and `subdir`, each valid by
  R-CONDA-003; `depends` and `constrains` are lists of strings and `license` a string where present; `noarch` is read as conda's
  `NoarchType` (`python`, `generic`, `true` as `generic`, `false` or null as none). The other members the clients' readers type are of
  their kind (R-CONDA-005), and no member of `index.json` or `run_exports.json` is one two parsers read differently (Q-CONDA-76). The file name is `<name>-<version>-<build>` and the
  extension of the file; `subdir` is the subdir of the path; a file whose `noarch` is set lies in `noarch`.
- **A file Quader cannot read** is `400 conda_invalid_package` with the reason at the upload and `502` at a remote's fill. One it does not
  read within the deadline is refused alike, and the refusal names the time ("reading it did not end within 30 s"): a busier replica
  reaches it sooner, so the same file may pass later (H-4050). The end of the request, a failure of the store and a read the replica has no
  memory for (`503 server_busy`) pass through as they are.

Acceptance criteria:

- Unit (`conda/condapkg`): a `.conda` and a `.tar.bz2` that conda-package-handling 2.6.0 wrote ([make-fixtures.sh](../../../internal/formats/conda/condapkg/testdata/make-fixtures.sh)),
  each read; `.conda` files built in the test: an info member deflated, a fourth member, a missing one, format version 1, an info file
  above its bound or past the ratio, `index.json` twice, in another letter case or missing, an entry outside `info/` or the package, a link out of it;
  `.tar.bz2` files Python's `tarfile` wrote: `info/` last, `index.json` twice and missing, a walk past its bound; the
  hard links conda-package-handling writes: a content file that is one with a file of `info/`, and two files of `info/` that are one,
  each read in both forms; an info file Quader reads that is itself a hard link
  (`TestR_CONDA_004_AnInfoFileThatIsAHardLinkReadsAsItsTarget`); an index that names another file, another subdir,
  or `noarch` in `linux-64`. Fuzz targets for both readers.
- Unit: an `info/` of 65 MiB and one of 10,001 entries are read (`TestR_CONDA_004_ALargeInfoIsRead`); a walk past the caller's
  `StreamBytes`, compressed or decompressed, and one past the bound of entries are refused, the last in both forms
  (`TestR_CONDA_004_TheWalkOfInfoIsBounded`).
- Unit: a read whose deadline ends is refused with the time, in both forms; the request's end and the source's failure pass through, and a
  refusal of the reader's stays what it is (`TestR_CONDA_004_AReadPastItsDeadlineIsRefusedWithTheTime`).
- Unit: a `.conda` of conda-package-handling 1.7.0 and one of 2.0.1 ([old/make-fixtures.sh](../../../internal/formats/conda/condapkg/testdata/old/make-fixtures.sh),
  about 1 kB each) are read, with the memory of their decoder charged before it is allocated and given back, and a remote stores the first;
  a `metadata.json` of one blank, of `{}` or of version 3 is refused (`TestR_CONDA_004_PackagesOfOlderToolsAreRead`,
  `TestR_CONDA_004_TheDecodersMemoryIsCharged`, `TestR_CONDA_014_AFileOfAnOlderToolIsStored`).

### R-CONDA-005 · The record of a file
Priority: **P2** · Covers: PKG-CONDA-010

Status: **Built** (CONDA-4: the model, [record.go](../../../internal/formats/conda/condapkg/record.go), unit
`TestR_CONDA_005_*`; CONDA-6: the row of `conda_records` written at the commit and the properties set on the file,
[hooks.go](../../../internal/formats/conda/hooks.go); CONDA-11: the facts of `about.json` kept as the version's attributes,
[about.go](../../../internal/formats/conda/condapkg/about.go), GAP-60: and with the file's row (Q-CONDA-52490), and the dependencies read from
the records (R-CONDA-023);
SRF-CONDAPLACE-1: no address at any depth, [address.go](../../../internal/formats/conda/condapkg/address.go); GAP-95: the contents of
its members, SRF-CONDADEPTH-1: `depends` among them, and the record's depth,
[contents.go](../../../internal/formats/conda/condapkg/contents.go)).

The record of a file is what the indexes list for it (CEP-36): the members of `index.json` as the file holds them (`name`, `version`,
`build`, `build_number`, `depends`, `constrains`, `license`, `license_family`, `noarch`, `subdir`, `timestamp`, `track_features`,
`features`, `python_site_packages_path` and every other member) but the ten that conda's indexer leaves out (`arch`, `platform`,
`has_prefix`, `mtime` and six more, conda-index 0.13.0 [V-doc]), and Quader's own `md5`, `sha256` and `size` of the bytes it stored. A
member `index.json` names for these three, or for `run_exports`, is replaced (Q-CONDA-27); `fn`, which would name another file than
Quader's, is left out (Q-CONDA-76), and so are `base_url`, `url` and `urls`, which would name another address, at any depth and in
`run_exports.json` too (Q-CONDA-4620).

The record joins an index every client of the channel reads, so a file is refused (`400 conda_invalid_package`, with the member's place)
when `index.json` or `run_exports.json` holds, at any depth, a text that is no UTF-8, half a surrogate pair or a member named twice, or
when `index.json` holds one of these optional members in another kind; one of them that is `null` is left out, and so is a `noarch` that is
`null` or empty:

| Member | Kind |
|---|---|
| `depends`, `constrains`, `purls`, `flags` | a list of strings |
| `track_features` | a string or a list of strings |
| `extra_depends` | an object of lists of strings |
| `license_family`, `features`, `python_site_packages_path` | a string |
| `timestamp` | an integer from 0, in milliseconds, before the year 9999 |
| `legacy_bz2_md5`, `legacy_bz2_size` | an MD5 in hex, an integer from 0 |

Any other member is kept, whatever its kind (H-4955).

An upload is also refused, with the member, the entry and what is wrong with it, for what five members hold (Q-CONDA-60790, Q-CONDA-109740),
and for its depth: `index.json` and `run_exports.json` are nested at most as deep as the shard that will hold them can be read: 62 and 61
levels. A remote stores such a file: its channel lists the upstream's record. A copy of it into a local repository is refused (R-CONDA-001).

| Member | An entry is refused when it |
|---|---|
| `depends`, `constrains`, `extra_depends` | is no match spec, `[<channel>::]<name> [<version> [<build>]]`: it does not start with a name, has more than these parts, does not close its bracket, or names a version that does not read (`>=`, `>=1.0,`, `1..0`) |
| `purls` | is no package URL, `pkg:<type>/<name>`: another scheme, no type or name, a type of other characters |
| `noarch` | is `python` or `generic` with a capital letter |

| Form | `run_exports` (CEP-21) | `md5`, `sha256` | Used by |
|---|---|---|---|
| Classic | never | hex strings | `repodata.json` (R-CONDA-007) |
| Stored | from `info/run_exports.json` | hex strings | the row of `conda_records` |
| Shard | from `info/run_exports.json` | bytes | a shard (R-CONDA-006) |

- Every form has its members sorted by key and is written compact, so the same record gives the same bytes on every replica.
- The record is kept as the file's row in the format's store (`conda_records`: repository, subdir, file name, name, version, build, build
  number, the record's JSON at most 64 KiB, a larger record refused at the upload), written in the transaction that commits the file
  (R-CONDA-008).
- The file's properties are `conda.name`, `conda.version`, `conda.build`, `conda.buildNumber`, `conda.subdir`, `conda.noarch` and
  `conda.license`, the last two where `index.json` names them; `about.json`'s `summary`, `description`, `home`, `license` and `dev_url` are
  the view's facts (R-CONDA-022).
- A record's dependencies are its `depends` (R-CONDA-023).

Acceptance criteria:

- Unit (`conda/condapkg`): a record from an `index.json` with `md5` set by the file, replaced; `run_exports` in the stored and the shard's
  record and not in the classic one; the same bytes from members in another order; the stored record read back; a record above 64 KiB
  refused; each of the three faults and each kind above refused with the member named; `fn`, a typed `null` and an address at any depth left
  out, in `run_exports.json` too (`TestR_CONDA_005_WhatARecordKeepsAndLeavesOut`, `TestR_CONDA_005_RunExportsNameNoAddress`).
- Unit (`conda/condapkg`): each fault of the five members refused with the member named, and the forms of public packages taken
  (`TestR_CONDA_005_AMemberIsHeldToItsContent`, `TestR_CONDA_005_WhatPackagesHoldIsTaken`); a record at the bound of each file taken and its
  shard read, one level more refused (`TestR_CONDA_005_ARecordIsNestedAsDeepAsAShardHoldsIt`); (`conda`): a file refused at the upload, with
  nothing listed, that a remote stores (`TestR_CONDA_005_TheContentOfAMemberIsCheckedAtTheUploadAlone`).

### R-CONDA-006 · The sharded index
Priority: **P2** · Covers: PKG-CONDA-009

Status: **Built** (CONDA-5: the codecs, [shards.go](../../../internal/formats/conda/repodata/shards.go) over
[msgpack.go](../../../internal/formats/untrusted/msgpack.go), unit `TestR_CONDA_006_*`; CONDA-6: a local's index and shards with their headers,
[index.go](../../../internal/formats/conda/index.go), [handlers_local.go](../../../internal/formats/conda/handlers_local.go); CONDA-7: a
remote's, passed through, `handleRemoteShardIndex` and `handleRemoteShard` of
[handlers_remote.go](../../../internal/formats/conda/handlers_remote.go), integration `condaremote`; CONDA-10: a virtual's,
`handleVirtualShardIndex` and `handleVirtualShard` of [handlers_virtual.go](../../../internal/formats/conda/handlers_virtual.go), integration
`condavirtual`).

Quader serves CEP-16's sharded index for every class, always: it is no setting (Q-CONDA-2).

- **The shard index** `<subdir>/repodata_shards.msgpack.zst` is a zstd-compressed msgpack map `{"info": {"base_url": "", "created_at":
  <time>, "shards_base_url": "", "subdir": <subdir>}, "shards": {<name>: <32 bytes>}, "version": 1}`, one entry per package name of the
  subdir, the value the SHA-256 of that name's shard. `created_at` is RFC 3339 in UTC to the second, as conda-forge writes it [V-live],
  the time of the state the index lists (a local's revision; for a caller who reads some of the names, the time of the newest shard shown),
  never of the request; without one it is left out.
- **A shard** `<subdir>/<hex>.msgpack.zst` is a zstd-compressed msgpack map `{"packages": {<file>: <record>}, "packages.conda":
  {<file>: <record>}, "removed": []}` of one name's records, `md5` and `sha256` as bytes; `packages` is always written, because rattler
  reads no shard without it [V-doc]. Its bytes always hash to `<hex>`: conda keeps a
  shard under that hash and never asks again [V-doc], and rattler refuses a shard that does not [V-doc].
- **Deterministic** (Q-CONDA-29, Q-CONDA-31): Quader writes its own index and shards with sorted keys, a record's members sorted
  (R-CONDA-005), every value in msgpack's shortest encoding and zstd level 3 in one frame, so the same records give the same bytes on
  every replica. A record's JSON values are written as conda's reference indexer writes them (an integer in the shortest integer
  encoding, a number with a fraction or an exponent as a 64-bit float, an object's members in their order): each of the 56 records of
  conda-forge's shard of `rich` encodes to conda-forge's bytes, member by member [V-live]. A shard of a remote's upstream is passed
  through as it came (R-CONDA-012).
- **Read within bounds** (R-ARCH-028): an index or a shard is decompressed to at most the document bound and checked once before any
  value is read: its nesting, its number of values, and every length a header declares against what is left of the document.
- **Headers**: a shard `Cache-Control: private, max-age=31536000, immutable` (CEP-16 says `public`; a repository may be private,
  Q-CONDA-35), a strong `ETag` of its hash and `304`; the index `Cache-Control: private, max-age=0, must-revalidate` with a strong `ETag`,
  `304` and `Last-Modified`; `Content-Type: application/octet-stream` (CEP-16 names none).
- **A subdir without names** answers `404` for its index, which every client takes as empty [V-run]; `noarch` answers an index with an
  empty `shards` map, so a channel without packages is a channel.
- **No index names another channel** (Q-CONDA-83): the `info` of a shard index and of a classic index of Quader's, of every class and for
  every caller, holds no `channel_relations`. Channels are combined in a virtual repository or in the client's own channel list.

Acceptance criteria:

- Unit (`conda/repodata`, `untrusted`): an index and a shard written and read back; the same records in another order give the same
  bytes; a shard of conda-forge's `rich` (56 records, 4,316 bytes compressed [V-live]) read and each record encoded as conda-forge does;
  the msgpack bounds.
- Integration (`condalocal`): a shard's hash equals the SHA-256 of its body; `If-None-Match` of the index `304`.

### R-CONDA-007 · The classic index
Priority: **P2** · Covers: PKG-CONDA-008, PKG-CONDA-015

Status: **Built** (CONDA-5: the streaming writer and reader, [repodata.go](../../../internal/formats/conda/repodata/repodata.go),
unit `TestR_CONDA_007_*`; CONDA-6: a local's classic index and its headers, [index.go](../../../internal/formats/conda/index.go); CONDA-7:
a remote's, R-CONDA-013; CONDA-9: a virtual's and a filtered remote's, R-CONDA-018; SRF-CONDARENDER-1: a local's sent while it is
written, [index_classic.go](../../../internal/formats/conda/index_classic.go)).

Beside the shards, every class serves `<subdir>/repodata.json` and `<subdir>/repodata.json.zst` (CEP-36) for clients that read no shards:
conda before 26.5.0, mamba and pixi with shards switched off, and tools that read the file.

- **What it holds**: `{"info": {"subdir": <subdir>}, "packages": {…}, "packages.conda": {…}, "removed": [], "repodata_version": 1}`, the
  records of R-CONDA-005 without `run_exports`. `.zst` is the same bytes compressed.
- **Neither variant is optional**: `noarch/repodata.json` answers `200` in every repository, empty or not, because conda refuses a channel
  whose `noarch/repodata.json` is `404` [V-doc]. A platform subdir without packages answers `404` for both, an empty subdir to every client.
- **No other variant** (Q-CONDA-3): no `current_repodata.json` (conda-libmamba-solver ignores it, conda falls back), no `.bz2` (CEP-36
  deprecates it; pixi takes its `404` [V-run]), no `.jlap` (conda deprecated it; conda-forge serves none [V-live]).
- **Written by a streaming writer**: no tree of the document is built; a local's records sorted by file name, keys sorted within a
  record; every `.tar.bz2` record before the first `.conda` one.
- **Read by a streaming reader** (Q-CONDA-32): a remote's stored index and a member's index in a build are read one record at a time,
  never whole: at most R-ARCH-028's `StreamBytes`, nested no deeper than `JSONDepth`, a record at most 256 KiB as written, each compacted
  on the way so that only JSON every parser reads alike leaves the reader (Q-ARCH-1593). A record that does not read is left out, alone,
  and counted ([Q-CONDA-36220](#q-conda-36220--a-record-of-a-classic-index-that-does-not-read-costs-only-itself)). Members other than
  `info`, `packages` and `packages.conda` are passed over. conda-forge's noarch `repodata.json` of 2026-12-17 (202,459,665 bytes, 406,250 records, the largest 4,959 bytes compact)
  read in 1.5 s, measured once on one core of the development machine.
- **Headers**: `Content-Type: application/json` (`application/zstd` for `.zst`), `Cache-Control: private, max-age=0, must-revalidate`, a
  strong `ETag`, `304`, and `Last-Modified`. An index a request does not hold whole (R-CONDA-010) has no length, and for a caller whose read
  depends on the name no `ETag`.

Acceptance criteria:

- Unit (`conda/repodata`): the writer's output parses as CEP-36's schema; an empty `noarch`; the reader reads it back and an indented
  document with `info` last, and refuses a document past each bound or out of form; one record of three that does not read is left out
  (`TestR_CONDA_007_ARecordThatDoesNotReadCostsOnlyItself`).
- Integration (`condalocal`): an empty repository's `noarch/repodata.json` `200` with no packages and `linux-64/repodata.json` `404`.

## The local class

### R-CONDA-008 · Publishing a file
Priority: **P2** · Covers: PKG-CONDA-004

Status: **Built** (CONDA-6): [upload.go](../../../internal/formats/conda/upload.go),
[hooks.go](../../../internal/formats/conda/hooks.go), [formatdata/conda](../../../internal/formatdata/conda/store.go); integration
`condalocal`, unit `TestR_CONDA_006_R_CONDA_010_TheIndexesOfALocalRepository`. SRF-CONDARENDER-1: a full name, `nameFull` of
[errors.go](../../../internal/formats/conda/errors.go), unit and integration `TestR_CONDA_008_R_CONDA_011_AFullName`; SRF-CONDASHARDCHARGE-1: `chargeShard`, unit
`TestR_CONDA_008_ACommitsShardIsCharged`. A copy's shards, `noteShards` and `fitsShard` of [pending.go](../../../internal/formats/conda/pending.go), unit
`TestR_CONDA_008_ACopysShardIsCharged`, `TestR_CONDA_008_AFullNameRefusesItsVersionAlone`. The second check of the acceptance criteria, a
`noarch: python` file in `linux-64`, is the reader's unit case of R-CONDA-004, not repeated.

A file is published by `PUT <repo>/<subdir>/<file>` with the file as the body (Q-CONDA-4), with `curl -T` or any tool that uploads by a
plain `PUT` of the file to that path, and by Quader's raw deploy `/files/<p>/<r>/<subdir>/<file>` (R-STOR-007, `RawDeployer`). The caller
holds `write` on the name (R-AUTHZ-005). Quader:

1. stores the body as an item (R-STOR-004) and reads it (R-CONDA-004); a file it cannot read, or whose `index.json` contradicts the path
   or holds what R-CONDA-005 refuses, is refused `400` with the reason, and nothing is kept;
2. takes the name's claim on its first file in the repository (R-REPO-023) and runs the shadowing check (R-REPO-048);
3. in one transaction (`OnCommit`, as Helm's [hooks.go](../../../internal/formats/helm/hooks.go) [V]): the version's row, the file's
   record (R-CONDA-005), the name's new shard (R-CONDA-010) and the repository's revision; a shard that would hold more than Quader reads of
   one, 64 MiB decompressed or 2,000,000 values, refuses the upload with `409 conda_name_full`, the `name`, the `subdir` and the `limit`, and
   nothing is stored (Q-CONDA-1591). A version that would fill its name past the bound is refused alone; the other versions of the same
   copy or restore go on. What the transaction holds of the name's records is charged to the replica's memory before it begins, so
   a replica without room answers `503 server_busy` (Q-CONDA-20050); a copy's is charged in its transaction, which does not wait for room
   (Q-CONDA-60770);
4. answers `201` with no body.

A `.conda` and a `.tar.bz2` of the same `<name>-<version>-<build>` are two files; both are listed (CEP-36), and conda takes the `.conda`.

Acceptance criteria:

- Integration (`condalocal`): a `PUT` of a `.conda` `201`, the next index lists it at once (R-ARCH-012); a file in the wrong subdir
  `400`; a `noarch: python` file in `linux-64` `400`; a caller without `write` `403`; the deploy through `/files/` lists it; with a lowered
  bound a file its name has no room for `409` on both ways, and the rows are those of before.
- Unit (`conda/repodata`): Quader writes a shard up to the last byte and the last value it reads, and none beyond.

### R-CONDA-009 · A file is published once
Priority: **P2** · Covers: PKG-CONDA-004

Status: **Built** (CONDA-6): [upload.go](../../../internal/formats/conda/upload.go), the problem code `conda_file_exists`
([errors.go](../../../internal/formats/conda/errors.go)); integration `condalocal`, unit
`TestR_CONDA_009_R_CONDA_010_AFileOnceAndTheOldShards`.

- A path holds one file for good (Q-CONDA-6): a second `PUT` of the same bytes answers `200` and changes nothing; of other bytes `409
  conda_file_exists` with the reason "the channel holds this file with other bytes"; a path whose file is in the trash can `409` too. A client that pinned a file's `sha256` in a lock file keeps getting
  those bytes.
- A deleted file's path takes a new file only after the trash can's period, or after its permanent removal (R-STOR-023), as every format's.

Acceptance criteria:

- Integration (`condalocal`): the same bytes `200`; one byte changed `409`.

### R-CONDA-010 · What a local repository serves
Priority: **P2** · Covers: PKG-CONDA-005, PKG-CONDA-006, PKG-CONDA-007, PKG-CONDA-008, PKG-CONDA-009

Status: **Built** (CONDA-6): [hooks.go](../../../internal/formats/conda/hooks.go), [index.go](../../../internal/formats/conda/index.go),
[filter.go](../../../internal/formats/conda/filter.go), [handlers_local.go](../../../internal/formats/conda/handlers_local.go); integration
`condalocal`, unit `TestR_CONDA_006_R_CONDA_010_*` and `TestR_CONDA_009_R_CONDA_010_*`. CONDA-9: R-REPO-016's reindex, `reindexLocal` of
[build.go](../../../internal/formats/conda/build.go), unit `TestR_CONDA_018_AReindexWritesALocalRepositorysShardsAgain`. SRF-CONDARENDER-1:
[index_classic.go](../../../internal/formats/conda/index_classic.go), unit `TestR_CONDA_010_*`, integration
`TestR_CONDA_007_R_CONDA_010_AnIndexPastWhatARequestHolds`. SRF-CONDAMERGEPACE-1: the files a caller's filter decided, unit
`TestR_CONDA_010_AClassicIndexListsTheFilesItsFilterDecided`, `TestR_CONDA_010_WhatTheCallersFilterHoldsIsCharged`. SRF-VALIDATORRULE-1:
unit `TestR_CONDA_010_AnIndexIsNamedAndDatedByWhatItShows`, integration `condalocal`. SRF-CONDAREQUESTETAG-1: unit
`TestR_CONDA_010_AnIndexMadeForOneCallerIsNamedByItsBytes`. SRF-CONDANAMESBOUND-1: unit `TestR_CONDA_010_TheCallersFilterReadsPages`,
`TestR_CONDA_010_TheCallersFilterDecidesABoundedNumberOfNames`, integration `condalocal`. SRF-CONDACOPYSHARDS-1,
SRF-CONDAFIRSTPUBLISH-1: the last step of an upload, a copy, a move, a deletion and a restore,
[pending.go](../../../internal/formats/conda/pending.go), unit `TestR_CONDA_010_AnUploadRaisesTheRevisionLast`,
`TestR_CONDA_010_ACopyWritesEachShardOnce`, `TestR_CONDA_010_AMoveRaisesItsRepositoriesInOneOrder`, integration `condalocal`.

A local repository's indexes come from its rows at the request, as Helm's (Q-HELM-5, Q-ARCH-12 option d; Q-CONDA-7):

- **A shard is written at the commit**: an upload, a copy, a move, a deletion and a restore write the shard of each name and subdir
  they touched once, in the transaction's last step, however many versions they bring or take
  ([Q-CONDA-87330](#q-conda-87330--a-copy-a-move-a-deletion-and-a-restore-write-each-shard-once-before-the-commit)). The shard is
  a row of `conda_shards` (repository, subdir, name, SHA-256, the bytes; at most what Quader reads of one, R-CONDA-008), and the row it
  replaces is marked old. An old shard stays served by its hash for seven days, as CEP-16 asks; the repository's next commit after them
  removes it (Q-CONDA-36, H-4058). A transaction takes the package rows of its names first and the repository's revision row last (H-4100).
- **The shard index** is rendered from the current rows' names and hashes at the request, kept in the rendition cache (R-ARCH-012,
  `RenditionKey` of [host.go](../../../internal/formats/host.go) [V]) under the repository's revision (`conda_index_revisions.revision`,
  raised by every commit, copy, removal and restore, as `helm_index_revisions` [V]).
- **The classic index** is rendered from the records by the streaming writer and kept the same way, `.zst` compressed from it; a rendering
  above an eighth of `cache.rendition_bytes` is not kept and is rendered again
  ([H-3303](helm.md#h-3303--a-large-local-index-is-rendered-whole-after-every-change-on-every-replica)). The records are read a page at a time, and no
  connection to the database is held while the client is written to. A request holds at most 32 MiB of an index, and of its compressed
  form, charged to the replica's memory (Q-CONDA-1590). Past that the headers go out and the rest is sent while it is written:

  | A caller who | `ETag`, `304` | Length |
  |---|---|---|
  | reads the whole repository | as below the bound: of the repository's revision | none |
  | reads some of its names | none; `Last-Modified` as below the bound | none |

  What the compressor of a `.zst` holds is charged as well, before the status line, here and wherever a remote or a virtual compresses an
  index while it is sent; so is what a shard index takes while it is read, filtered and written (Q-CONDA-20050, Q-CONDA-111830).
- **After a publish has returned**, the next request on any replica sees the file (R-ARCH-012): there is no asynchronous index, no delay and
  nothing to recalculate. The catalogue's index workers, their pool and the recalculation of a local channel are not needed; R-REPO-016's
  reindex of a local repository writes every name's shard again from its records, a subdir per transaction under one raise of the
  revision (the job `conda-index`).
- **Filtered by the caller**: a name the caller may not read is left out of both indexes and its shard answers `404` (R-AUTHZ-016); such a
  caller gets a rendering of its own, as Helm's (Q-HELM-30). A name passes when the caller may read every live file of it in the subdir
  (Q-CONDA-37). The classic index lists only files this filter decided: a file stored while the index is made is in the next one. A caller
  whose grant by path covers some files of a name reads those by their paths alone, while a grant by name covers every file of the name
  alike. The filter reads the subdir's files in pages, charged to the replica's memory before they are kept, and decides at most 500,000
  names; past that the index answers `503` with the reason (Q-CONDA-109730). An index made for one caller is named by its bytes
  alone, in every class of repository, and a local one is dated by the newest shard shown: neither moves with a name the caller may not read or
  with the repository's settings ([Q-EP-34700](../endpoints.md#q-ep-34700--a-validator-follows-what-the-caller-is-shown-or-the-state-of-its-source-by-where-the-document-is-made)).

Acceptance criteria:

- Integration (`condalocal`): an upload, then the index on another request lists it; a delete drops it and the old shard is still served
  by its hash; a caller who may read one name of two sees one name in the index and `404` for the other's shard, and an upload of the other
  name leaves the validator and the date of that caller's index; an index past a lowered
  bound is sent whole, and the pages of its records list every file once.
- Unit (`conda`): past a lowered bound the bytes are those below it, `.json` and `.zst`, with the validators of the table; what a render
  and a virtual's merge hold does not grow with the number of files.

### R-CONDA-011 · Deleting a file
Priority: **P2** · Covers: PKG-CONDA-004

Status: **Built** (CONDA-6): [delete.go](../../../internal/formats/conda/delete.go); integration `condalocal`. SRF-CONDARENDER-1: a restore into
a full name, unit and integration `TestR_CONDA_008_R_CONDA_011_AFullName`; its shards, unit `TestR_CONDA_011_ARestoreWritesTheShardOnce`.

- A file is deleted through the management API or the screens as every item (R-STOR-018, R-STOR-022); it goes to the trash can, its record leaves the
  indexes in the transaction of the delete, and a restore brings it back with its record. A version is the set of its files: deleting the
  version deletes them all.
- A restore into a name that became full meanwhile is refused as an upload is (`409 conda_name_full`, R-CONDA-008), and the files stay in the
  trash can. A deletion, a reindex and a restore that a backup's replay repeats are never refused for it (Q-CONDA-1591).
- `removed` of the indexes stays empty: a deleted file is not listed, and the trash can, not the index, says what was there.

Acceptance criteria:

- Integration (`condalocal`): a delete, the index without the file; a restore, the index with it; a restore into a full name leaves the file
  in the trash can, the same restore as a replay's brings it back.

## The remote class

### R-CONDA-012 · A remote reads its upstream's channel
Priority: **P2** · Covers: PKG-CONDA-011

Status: **Built** (CONDA-7): [remote.go](../../../internal/formats/conda/remote.go),
[remote_fill.go](../../../internal/formats/conda/remote_fill.go), [handlers_remote.go](../../../internal/formats/conda/handlers_remote.go),
the rewrite of the bases CONDA-5's `RewriteIndexBases` ([shards.go](../../../internal/formats/conda/repodata/shards.go)); the counting stub
[test/condastub](../../../test/condastub/stub.go) over the channel of [condatest](../../../internal/formats/conda/condatest/channel.go);
integration `condaremote`, unit `TestR_CONDA_012_*`, the kit's remote checks. A refused form (SRF-INDEXFORMREFUSED-1): `shardIndexDoc` and
`classicDoc` of [remote.go](../../../internal/formats/conda/remote.go) over
[refused_forms.go](../../../internal/formats/refused_forms.go). A lost shard: `shardBytes` of
[remote.go](../../../internal/formats/conda/remote.go), unit `TestR_REPO_025_ALostShardIsFetchedAgain`.

A remote's upstream URL is a channel (`https://conda.anaconda.org/conda-forge/`). The remote asks it:

| A client asks the remote | The remote asks the upstream | Stored as |
|---|---|---|
| `<subdir>/repodata_shards.msgpack.zst` | the same | a metadata document, period R-CONDA-013 |
| `<subdir>/<hex>.msgpack.zst` | `<shards base><hex>.msgpack.zst` | an item, immutable, its SHA-256 checked to be `<hex>` (`502` and nothing stored otherwise) |
| `<subdir>/repodata.json` or `.json.zst` | `<subdir>/repodata.json.zst`, after its `404` or its refusal `<subdir>/repodata.json` | a metadata document (R-CONDA-013) |
| `<subdir>/<file>` | `<base><file>` | an item, immutable, checked against its record (R-CONDA-014) |
| `terms.json` | the same | a metadata document |

- **Base URLs** (CEP-15, CEP-16): `<base>` is the upstream's `<subdir>/`, or the index's `base_url` resolved against the index's URL;
  `<shards base>` the same with `shards_base_url`. The remote keeps the bases of each subdir's index with the stored document. The shard
  index a client gets names `""` for both, so that the client asks Quader for every file and shard (`RemoteAdapter.Rewrite`,
  [remote.go](../../../internal/formats/remote.go) [V]). These two members are rewritten and `channel_relations` is left out
  (Q-CONDA-83); every other byte of an upstream's shard index and every byte of its shards pass unchanged, so the upstream's hashes stay
  true (Q-CONDA-8). So passes `virtual_package_detectors`, which names packages of the channel itself; an index Quader writes holds none
  (Q-CONDA-87). A base on another host than the upstream's is asked only when that host is in the remote's `extraHosts` (R-REPO-038);
  otherwise the answer is `502`.
- **Shards are content-addressed**: a stored shard is never asked again, also after the upstream's index stopped naming it, so a client
  with an older index keeps working (CEP-16's week). A shard is held to its hash and to the one name the index gives it: a record of
  another name answers `502 upstream_package_mismatch` and nothing is stored (Q-CONDA-42), and so does, as `upstream_error`, a shard that
  names an address for a file (Q-CONDA-80): its bytes cannot be changed. A stored shard whose object is lost is fetched again, also where
  Quader reads it for itself, for a package file's record or an index it filters
  ([R-REPO-025](../repositories-and-proxy.md#r-repo-025--remote-request-path)).
- **One read of the index per replica**: the gate reads the stored shard index once per change and hands the file's base, its shard's
  name and its record to the fetch it lets through (Q-CONDA-40).
- **A refused form of the index**: where the upstream answers `403` without `Retry-After` for one of a subdir's indexes
  (`repodata_shards.msgpack.zst`, `repodata.json.zst`), the remote reads the subdir's next one, as after a `404`
  ([Q-CONDA-69390](#q-conda-69390--a-refused-form-of-a-subdirs-index-is-passed-over-and-is-missing-only-with-a-proof)). A package file is
  held to the record of the index that was read. The refusal is the answer only if the remote reads none of them.
- **Package files** never change once stored (R-REPO-041): conda-forge's `max-age=1200` on a file [V-live] is no reason to ask again.

Acceptance criteria:

- Integration (`condaremote`, the counting stub `test/condastub`): two clients' requests for one shard index ask the upstream once; a shard
  whose bytes do not hash to its name `502`, nothing stored; an upstream index with an absolute `base_url` is served with `""` and the
  file is fetched from the base; a shard fetched once is served after the upstream dropped it; of a channel that answers `403` for the
  indexes it does not have, two files are served, each refused index is asked for once, and a client's request for it is `404`.
- Unit (`conda`, `conda/repodata`): a shard index whose `info` names other channels, as an object or as a value of another kind, is served
  without them, also where both bases are empty already; one that names none is served as stored.

### R-CONDA-013 · Remote: the classic index, periods and absence
Priority: **P2** · Covers: PKG-CONDA-011, PKG-CONDA-015

Status: **Built**: the platform's part (CONDA-1): `RemoteDocument.Open` reads a stored document as a stream
([remote.go](../../../internal/formats/remote.go), `openOf` of [metadata.go](../../../internal/proxy/metadata.go)); the format's part
(CONDA-7): [handlers_remote.go](../../../internal/formats/conda/handlers_remote.go),
[remote.go](../../../internal/formats/conda/remote.go); integration `condaremote`; the check for addresses (SRF-CONDA-2): `CheckAddresses`
of [address.go](../../../internal/formats/conda/repodata/address.go), unit `TestR_CONDA_013_AClassicIndexNamesNoPlaceOfItsOwn`; the copy
without channel relations (SRF-CONDARELATIONS-1): [relations.go](../../../internal/formats/conda/relations.go) over `FindRelations` and
`CopyWithout` of [repodata/relations.go](../../../internal/formats/conda/repodata/relations.go), unit
`TestR_CONDA_013_AClassicIndexNamesNoOtherChannel`; whose failure a read is (SRF-CONDASTREAMSTATUS-1, Q-CONDA-111840): `unreadIndex`, unit
`TestR_CONDA_013_AStoredIndexThatIsNotReadIsNotTheUpstreams`.

- **The classic index** is fetched as the upstream's `repodata.json.zst` (conda-forge's linux-64: 62 MB instead of 484 MB [V-live]) and
  stored once (Q-CONDA-9). `.zst` is served as stored; `repodata.json` by decompressing the stored document while it is sent, never whole
  in memory, through `RemoteDocument.Open` ([remote.go](../../../internal/formats/remote.go) [V]). An upstream without `.zst` is fetched as `repodata.json` and stored as it came;
  its `.zst` then answers `404`, which every client takes [V-run]. A remote with a delivery rule serves the build of its stored index
  under the rules (R-CONDA-018). A caller whose read depends on the name gets either filtered, with an `ETag` of its own (R-CONDA-015).
- **An index that names other channels is not served as stored** (Q-CONDA-83, Q-CONDA-84): it is sent as a copy without its
  `channel_relations`, every other byte as the upstream wrote it; `.zst` is compressed again while it is sent. The copy has an `ETag` of its
  own and no `Content-Length`. `virtual_package_detectors` stays, except in an index Quader writes (Q-CONDA-87). A replica looks once per
  stored document: at its head where `info` comes first, else at the whole. Of
  prefix.dev's bioconda `noarch` of 2026-12-24 (7,735,784 bytes, 53,520,872 inflated) the plain copy took 0.03 s of one core and `.zst`
  0.17 s, of an index of the size of conda-forge's `linux-64` (62,706,546 and 486,816,804 bytes) 0.3 s and 1.7 s, and the look past its
  records 0.7 s, measured on the development machine.
- **An index names no address of its own** (Q-CONDA-79, Q-CONDA-80): before a changed index is stored it is read to its end, and one with a
  `base_url`, `url` or `urls` that is not empty, at any depth, or with a second `info` or section, is refused: `502 upstream_error` says
  which member and where, a refusal of Quader's own on the tab **Downloads** (R-CUR-034), and a stored copy stays served (R-REPO-029, H-4103). A single record past its bound, or that is no object, is no
  reason to refuse it: the index is stored and served as it came (Q-CONDA-36220). A `304` reads nothing. conda-forge's `linux-64` of 2026-12-24
  (62,698,494 bytes, 486,760,666 inflated, 842,566 records) took 2.0 s of one core and 25 MB of the whole process, its `noarch` 0.9 s,
  measured on the development machine.
- **Periods** (Q-CONDA-12): a shard index, a classic index and `terms.json` are fresh for `remote.metadataTtlSeconds` (default `1200`, the
  `max-age` conda-forge sends [V-live]), then revalidated with the upstream's `ETag` (R-REPO-027); the upstream's `404` is remembered for
  `notFoundTtlSeconds` (default `600`, R-REPO-028); a stored index stays served while the upstream fails (R-REPO-029).
- **Whose failure**: a stored index that cannot be read answers `503` with `Retry-After` while the storage does not answer;
  `502 upstream_error` is an index conda does not read (Q-CONDA-111840).
- **Absence**: the upstream's `404` of a platform subdir's documents is the remote's `404`, an empty subdir; its `404` of
  `noarch/repodata.json` is the remote's `404` too, which tells conda the URL is no channel, the truth. A shard index and
  `repodata.json.zst` the upstream refuses with `403`, and a shard of a subdir whose shard index it refuses, are the remote's `404` only
  while another index of the same subdir is stored within its period or was fetched for this request. Else the answer is
  `502 upstream_auth_failed`. `repodata.json` refused is always that, and so is a refused shard its index names. What was refused with this proof is not asked for again for
  `notFoundTtlSeconds`, per replica and for the remote's configuration as it stands (Q-CONDA-69390).
- **What the remote does not ask**: `current_repodata.json`, `.bz2`, `.jlap`, `channeldata.json` and `notices.json` are no routes
  (Q-CONDA-3), so no request for them reaches the upstream. `terms.json` passes through so that conda's terms plugin still sees an
  upstream's terms (Q-CONDA-13).

Acceptance criteria:

- Integration (`condaremote`): `repodata.json` is the decompressed `.zst` the stub served, with the upstream asked once for both; an
  upstream without `.zst` answers the plain document and `404` for `.zst`; a stale index revalidated with `If-None-Match`; a platform
  subdir's `404` remembered.
- Integration (`condaremote`): the shard index, `repodata.json` and `repodata.json.zst` of a channel that names another one hold no
  `channel_relations`, and each answers `304` to its own `ETag`.
- Unit (`conda`): an address in the info, a record, a member Quader does not know, behind the records, named twice or spelled with an
  escape is `502`; empty ones and the names in another letter case pass.
- Unit (`conda/repodata`): `channel_relations` at any place in `info`, of any kind, spelled with an escape, and in an `info` behind the
  records is cut and nothing else is; the same name in a record or a text stays.
- Unit (`proxy`): a stored document of 3 MB streams to its digest without being held whole, a read that breaks after its first byte
  fails with the stored object's error, a lost object is `503 content_unavailable` before the first byte
  (`TestR_CONDA_013_AStoredDocumentIsReadAsAStream`).
- Unit (`conda`): a refused index is `404` while another of the subdir is current, `502` while that one is stale or refused too, and is
  asked for once per period (`TestR_CONDA_013_ARefusedIndex*`).

### R-CONDA-014 · Remote: what Quader checks of a file
Priority: **P2** · Covers: PKG-CONDA-011

Status: **Built** (CONDA-7): [remote_fill.go](../../../internal/formats/conda/remote_fill.go),
[remote.go](../../../internal/formats/conda/remote.go); the kept reading of a classic index (SRL-CONDACACHE-1, SRF-FORMATCACHE-1):
[classic_files.go](../../../internal/formats/conda/classic_files.go), [readings.go](../../../internal/formats/conda/readings.go); integration `condaremote`, unit `TestR_CONDA_014_*`.

- **Against its record** (Q-CONDA-10): before a fill the remote finds the file's record: the name of the file name (R-CONDA-003), that
  name's shard by the hash the stored shard index names (fetched if not stored), the record of the file in it; without a shard index, the
  record in the stored classic index, which a replica reads once per change and keeps as each file's `sha256` and size (Q-CONDA-85,
  Q-CONDA-28100, H-5015). What a replica keeps of either index counts in `cache.reading_bytes` (Q-CONDA-28080). The record's `sha256` and `size`, by these exact names, are the digests the fill is held to
  (`Digests`, `VerifyAnnouncedDigests`, R-REPO-041): a file whose bytes differ answers `502`, is not stored, and is the security event of
  an integrity mismatch.
- **A file its upstream does not list** (a file conda-forge moved to a label, a lock file's URL of a file since removed) is fetched and
  stored unverified, marked by the item property `conda.unverified` (Q-CONDA-41, H-4042): the client that pinned its hash checks it. So is
  a file whose record in the classic index does not read; the replica's read of the index says in the log how many there are (Q-CONDA-36220).
- **Read once**: the remote reads the stored file as R-CONDA-004 says and keeps the record from the bytes, as a local does, for the view,
  the catalogue and the dependencies; it never changes the record the upstream's index serves.
- A remote with `cache.storeArtifacts: false` checks a file the same way and passes it to its client without storing it
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044); kit check 32. The
  file's shard is then fetched for each file, and a shard no index names any more is `404`. A file its upstream's index does not list is
  passed on unverified, and nothing keeps its mark (H-4042).

Acceptance criteria:

- Integration (`condaremote`): a file whose stub record names another `sha256` `502`, nothing stored; a file of an upstream without shards
  checked against the classic record; an unlisted file stored and marked.
- Unit (`conda`): listed and unlisted files of one stored classic index open it once, also ten asked for at once and when the request that
  reads it ends; a changed one is opened again; an index past the bound of one reading is kept in parts, and one whose part passes it is
  opened per file and still finds its record; a read the memory guard refuses is `503` and is not kept
  (`TestR_CONDA_014_AnIndexPastOneReadingIsKeptInParts`); a record that does not read costs its own file the check and no other
  (`TestR_CONDA_014_ARecordThatDoesNotReadCostsOnlyItself`).

### R-CONDA-015 · Remote: delivery rules and the caller's read
Priority: **P2** · Covers: PKG-CONDA-011

Status: **Built** (CONDA-7, Q-CONDA-39: the delivery rules, [delivery.go](../../../internal/formats/conda/delivery.go); kit check 23,
integration `condaremote`. CONDA-8, Q-CONDA-47: the caller's filter, `remoteFilter` of [filter.go](../../../internal/formats/conda/filter.go),
`filterIndex` of [handlers_remote.go](../../../internal/formats/conda/handlers_remote.go), `shardReadable` of
[delivery.go](../../../internal/formats/conda/delivery.go); unit `TestR_CONDA_015_ACallersFilterOverARemotesIndex`, integration
`condaremote`. CONDA-14, Q-CONDA-68: such a caller's fetch, `remoteFilter`'s `WithRepositoryFill` and `populate.on` of
[formathost/remote.go](../../../internal/formathost/remote.go); unit
`TestR_AUTHZ_008_AFillOfADocumentOfEveryNameIsDecidedForTheCallerAnywhereInTheRepository`,
`TestR_AUTHZ_008_AFillForACallerWhoseReadDependsOnTheNameIsDecidedAnywhereInTheRepository`, integration `condaremote`.
GAP-53a, Q-CONDA-36150: the kept filtered indexes, `viewedIndex` of [handlers_remote.go](../../../internal/formats/conda/handlers_remote.go),
[kept.go](../../../internal/formats/conda/kept.go); unit `TestR_CONDA_015_AFilteredIndexIsKeptPerReadSet`,
`TestR_CONDA_015_CallersOfOneReadSetShareARender`, `TestR_CONDA_015_AFilteredIndexThatIsNotHeldIsStreamed`, integration `condaremote`;
SRF-READSETVALIDATOR-1, Q-CONDA-44240: unit `TestR_CONDA_015_AFetchIsItsCallersOwn`, `TestR_CONDA_015_AReadOfTheStoredIndexIsItsCallersOwn`;
SRF-CONDAMERGEPACE-1, Q-CONDA-78090: unit `TestR_CONDA_015_AFilteredIndexTakesAPlace`; SRF-VALIDATORRULE-1: unit
`TestR_CONDA_015_AFilteredIndexWithoutAReadSetStatesNoTime`; SRF-CONDASTREAMSTATUS-1, Q-CONDA-111840: unit
`TestR_CONDA_015_AFilteredIndexSendsItsStatusWithItsFirstByte`).

The delivery rules of R-CUR-001 decide by name, and by version only for the names a `package` rule with a range or a `version` rule names.
So a remote filters its indexes without reading every shard (Q-CONDA-11):

- **The shard index** a client gets lists the names the rules deliver, each with its upstream hash, except a name some version of which
  the rules refuse: that name's shard is fetched, the refused records are taken out, and the new shard is stored content-addressed and
  listed by its own hash. The rendering and each filtered shard are kept in the rendition cache under the upstream document's digest
  and the rule set's fingerprint, a filtered shard rendered again from the stored upstream shard when the cache dropped it (Q-CONDA-44);
  it costs one shard fetch per name a version-level rule names, at most once per change of that name's upstream hash.
- **A shard** of a name the rules refuse whole answers the refusal of R-CUR-004; an upstream shard of a name whose versions are filtered
  is not served by its upstream hash.
- **The classic index** of a remote with a rule is the build of the stored one, its records filtered the same way (R-CONDA-018); a
  caller whose read depends on the name gets the build filtered.
- **A version the upstream dropped** stays served by its file while the remote holds it; no index lists it (Q-CONDA-46): a lock
  file's URL still installs it, a client that resolves from the index does not find it.
- **A file** of a version the rules refuse answers the refusal at the serve point (R-CUR-003 point 2), as every format's.
- **A caller whose read depends on the name** (R-AUTHZ-005) gets the shard index and the classic index the remote serves without the names
  it may not read, and a shard only when it may read every name it lists, else `404` as for a hash no index names (Q-CONDA-47). Both indexes
  are kept in the rendition cache for every caller who reads the same names by the same rules, and an unchanged one is `304` from its key
  alone; one the cache does not keep is filtered while it is sent, with the same `ETag` (Q-CONDA-36150, H-4044). Every caller of the format
  has a read set, a CI identity too: the format takes no exposure rule, whose version range alone keeps one from being stated
  ([api-and-ui.md](../api-and-ui.md) Q-API-489). Every such caller makes the remote fetch an index or a shard it has not stored when it may fill the remote anywhere: the populate
  check of R-AUTHZ-008 is asked on the repository, not on the document's path, which no grant by name covers (Q-CONDA-68). A replica makes at
  most three of the classic indexes it keeps under a read set at a time; a further one waits as long as its request does, and one filtered
  while it is sent takes no turn ([Q-CONDA-78090](#q-conda-78090--a-replica-makes-at-most-three-filtered-classic-indexes-at-a-time)).
  A filtered index sends its status with its first byte, so a source that does not open is an error answer (Q-CONDA-111840).
  A remote answers a caller who is shown no name of a platform subdir with an empty index: that an upstream has the subdir is no secret of
  the repository.
- A remote without rules and a caller who reads the whole repository pay nothing: the upstream's index is served as stored (R-ARCH-027).

Acceptance criteria:

- Kit check 23 over the format. Integration (`condaremote`): a `version` rule that blocks one of two versions; the index's entry for that
  name has a new hash whose shard lists one version, the classic index too; a name blocked whole is not in the index and its shard is
  refused; a caller who may read one name sees that name alone in the shard index and in the classic index, reads its shard, and gets
  `404` for another name's shard; each index answers `304` to its `ETag`, another user of the same grant gets the same `ETag`, and neither
  asks the upstream; through a remote that stores nothing, that caller makes it fetch the indexes and the shard, each once,
  and a caller who reads no name of it gets `404` and makes it fetch nothing.
- Unit (`conda`), with and without delivery rules, for the shard index and both forms of the classic one: two callers of one read set, one
  render; another read set, its own names and another `ETag`; a `304` without the stored index being opened; past the bound of a held index
  the bytes and the `ETag` a held one has.

### R-CONDA-016 · Remote: presets, the connection test, the probe, the catalogue and the shadowing check
Priority: **P2** · Covers: PKG-CONDA-011

Status: **Built** (CONDA-7, Q-CONDA-39: the probe and the catalogue, [catalogue.go](../../../internal/formats/conda/catalogue.go),
`TestR_REPO_065_WhatAProbeOfCondaIs`, kit checks 22 and 28. CONDA-8: the presets, [presets.go](../../../internal/formats/conda/presets.go);
the hint, [probe_hint.go](../../../internal/formats/conda/probe_hint.go), unit `TestR_CONDA_016_TheConnectionTestsHint`; the stage `index`,
[probe_stage.go](../../../internal/formats/conda/probe_stage.go), unit `TestR_CONDA_016_TheTestReadsWhereAChannelKeepsItsShards` and
`TestR_CONDA_016_TheStageIndexFailsAsAFillWould`, and its count of a classic index,
[probe_classic.go](../../../internal/formats/conda/probe_classic.go), unit `TestR_CONDA_016_TheStageCountsTheRecordsOfAClassicIndex` and
`TestR_CONDA_016_ACountItsTimeEndsSaysAtLeast`; the shadowing check,
[shadow.go](../../../internal/formats/conda/shadow.go), unit `TestR_CONDA_016_TheShadowingCheckReadsTheStoredIndexes` and
`TestR_CONDA_016_AFirstPublishHasEverySubdirRead`, `TestR_CONDA_016_ALostIndexIsAskedOfTheUpstreamAgain`, integration `condaremote`; the refusal of a first publish through a virtual
repository, integration `condavirtual` (CONDA-10)).

- **Presets** (R-REPO-062, Q-CONDA-13): `conda-forge` (**conda-forge**, `https://conda.anaconda.org/conda-forge/`, the default) and
  `bioconda` (**bioconda**, `https://conda.anaconda.org/bioconda/`); no `extraHosts`: the host serves the files itself [V-live]. Their
  preset repositories in the project `upstream` (R-REPO-066) are `upstream/conda-forge` and `upstream/bioconda`, so that the setup's
  `custom_channels`, while a preset is on, makes the channel names people write (`-c conda-forge`) Quader's (R-CONDA-021, Q-CONDA-73). Anaconda's
  channels are presets too, each with Anaconda's terms (R-REPO-062's `Terms`, Q-CONDA-13): `anaconda-main` (**Anaconda main**,
  `https://repo.anaconda.com/pkgs/main/`), `anaconda-r` (**Anaconda R**, `…/pkgs/r/`) and `anaconda-msys2` (**Anaconda MSYS2**,
  `…/pkgs/msys2/`), conda's `default_channels` [V-doc conda `base/constants.py`]. Their note: Anaconda's terms of service require a paid
  plan for an organisation of more than 200 employees and forbid a mirror or a proxy without Anaconda's authorization; their link:
  <https://www.anaconda.com/legal/terms/terms-of-service>. Switching one on, or a remote of `repo.anaconda.com`, is confirmed in a dialog and
  by the API (R-REPO-062); Quader does not tell Anaconda of the confirmation (Q-CONDA-60830). Each preset's probe,
  `noarch/repodata.json`, answered `206` with `application/json` to one ranged request on 2026-12-17 [V-live]; Anaconda's terms
  are those of 15 July 2025, the version a confirmation names (Q-CONDA-50).
- **The connection test** (R-UI-288, `internal/outbound/conntest.go` [V]) ends with the format's request: `GET noarch/repodata.json`
  below the URL, read up to the probe's bound and cut (`internal/proxy/upstream/probe.go` [V]); `200` with a body that starts with `{`
  passes. The hint (`ProbeHinter`, Q-CONDA-48), each a code the screen words: `conda_channel_page` for an `anaconda.org/<channel>` page
  URL, naming `https://conda.anaconda.org/<channel>/`; `conda_subdir_url` for a URL ending in a subdir, naming the URL before it;
  `conda_anaconda_terms` for a refusal (`4xx`) of `repo.anaconda.com`, naming Anaconda's terms (Q-CONDA-13); `conda_channel_expected` for
  a web page or another body where a channel's index belongs. A preset's URL gets none: a hint fails the test.
- **Its stage `index`** (`ProbeStager`, Q-CONDA-20060) then reads `noarch/repodata_shards.msgpack.zst` as a fill does and holds the
  places the index names (R-CONDA-012) to the remote's hosts. Its facts: `packages`, `shardIndex` (`none`), `shardIndexStatus`
  (the `403` of a refused one), and `shardsHost` and `filesHost` where they are another host than the channel's. Without a shard index the
  stage reads noarch's classic index and says how many records it holds and how many Quader leaves out, with the reason of the first
  (Q-CONDA-36220, Q-CONDA-109750): `records`, `recordsLeftOut`, `firstLeftOut`. The other subdirs are not read.

  | The upstream | The stage |
  |---|---|
  | has no shard index (`404`, `410`) | clients read the classic index: passes with the count of its records, left out ones included |
  | has neither a shard index nor a classic one of which a record reads | fails with `conda_classic_index_unreadable` |
  | has a classic index that does not arrive whole in the stage's time | passes with what was read, `recordsAtLeast` in place of `records` |
  | names no other host | passes |
  | names a host for its shards or its files that is not in `extraHosts` | fails with `conda_host_not_allowed`, naming the host |
  | names a host of `extraHosts` for its shards | asks one shard there; without a `2xx` it fails with `conda_shard_absent` or the request's reason |
  | answers `403` without `Retry-After` | as without one: the test read `noarch/repodata.json` with the same credential, so clients read the classic index; the fact `shardIndexStatus` names the `403` (Q-CONDA-69390) |
  | answers otherwise, or with an index conda does not read | fails with `conda_shard_index_unreadable` |
- **The catalogue** (`Catalogue`, Q-CONDA-45): a remote's names are the names of the shard indexes of `noarch` and the six platforms
  conda-forge builds for, its versions of a name those of the name's shards, newest first by conda's order; a subdir without shards, or
  whose shard index the upstream refuses, is read from its classic index. A subdir whose every index the upstream refuses is skipped where another subdir was read, else the
  refusal is the answer; where the others are stored copies past their period, one request asks whether the upstream still serves one (Q-CONDA-69390). The search finds the names that hold the text; its hint is `condaIndex`.
- **The shadowing check** (R-REPO-048, Q-CONDA-49) of a local publish asks a remote member whether it holds a version of the name or one of
  its stored indexes names it: of each subdir the shard index, or the classic index where the remote stores no shard index of it, there
  by a file name, whether its record reads or not. The names of a stored index are read once per replica, of a shard index and of
  a classic one alike, and kept in the reading cache (Q-CONDA-28080). At a name's first publish the remote has to have read `noarch`, the
  platforms `linux-64`, `linux-aarch64`, `linux-ppc64le`, `linux-s390x`, `linux-riscv64`, `linux-armv7l`, `osx-64`, `osx-arm64`, `win-64`,
  `win-32` and `win-arm64` ([Q-CONDA-109760](#q-conda-109760--the-shadowing-check-compares-a-name-with-noarch-and-eleven-platforms)), and the
  upload's own subdir, whichever subdir the upload goes to. A configuration
  change has the same subdirs read for each name the local member holds, from its first file
  ([Q-REPO-8360](../repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings)). For each of them of
  which it stores no index, the check asks the upstream first
  ([Q-CONDA-8170](#q-conda-8170--a-names-first-publish-has-noarch-the-platforms-quader-knows-and-its-own-subdir-read),
  [Q-CONDA-36240](#q-conda-36240--a-first-publish-asks-the-upstream-for-its-subdirs-index-where-the-remote-stored-none), H-4110):

  | The upstream's answer for `repodata_shards.msgpack.zst`, `repodata.json.zst` and `repodata.json` of a subdir, in this order | The check |
  |---|---|
  | one is there | the remote fetches, checks and stores it as for a client (R-CONDA-012, R-CONDA-013) |
  | `404` or `410` for all three | the upstream has no such subdir; the replica remembers it for the remote's `notFoundTtlSeconds` ([Q-REPO-8170](../repositories-and-proxy.md#q-repo-8170--the-check-asks-for-a-directorys-indexes-once-shares-the-requests-and-remembers-a-directory-the-upstream-lacks)) |
  | `404`, `410` or `403` without `Retry-After` for all three, one `403` at least | the upstream has no such subdir if the remote reads another index of it afterwards and the file refused last is refused again after that ([Q-REPO-153590](../repositories-and-proxy.md#q-repo-153590--a-folder-the-upstream-refuses-counts-as-missing-only-with-a-later-read-of-the-same-upstream)); else undetermined |
  | anything else, an index the remote refuses, or no end within 10 s of the first question to the upstream | undetermined: `503 shadow_check_unavailable` without `manage`. The replica holds the subdir in doubt for the answer's `Retry-After`, a minute at most, and asks for it again after that ([Q-REPO-8240](../repositories-and-proxy.md#q-repo-8240--a-directory-the-check-could-not-settle-is-not-asked-for-again-for-the-time-its-answer-named)) |

  Once every subdir is settled the names of the stored indexes decide. A `401` keeps the subdir undetermined, and so does a `403` without
  that proof ([H-5208](#h-5208--a-channel-that-refuses-every-subdir-the-check-asks-for-leaves-every-first-publish-of-a-name-undetermined)).
  A stored index past its period is renewed before a name counts as not served (R-REPO-048,
  [H-5204](../repositories-and-proxy.md#h-5204--the-shadowing-check-goes-by-an-index-as-it-is-stored-where-it-cannot-be-renewed)). A stored index whose
  bytes the object store has lost counts as not read: the check has the remote fetch it again, as an index it stores none of. No other
  stored index of the subdir is read in its place. The first publish that finds the loss has it fetched, not only the next. While the
  remote cannot fetch it, a name no other subdir's index has stays undetermined
  ([H-5264](#h-5264--a-stored-index-that-is-lost-and-cannot-be-fetched-leaves-the-check-of-a-conda-remote-unknown)).

Acceptance criteria:

- Unit (`conda`, `proxy/upstream`): the hint's cases; the stage `index` over each row of its table; a refused subdir skipped beside a read one, and the refusal without one (`TestR_CONDA_016_ARefusedSubdir*`, `formathost` and `conda`); a name or a version no read subdir has (`TestR_CONDA_016_ARefusedSubdirShortens*`); the one request for a stale or an invalidated copy, its answers and its budget (`TestR_CONDA_016_TheCatalogueAsksOnce*`, `formathost`), and that it renews nothing (integration `condaremote`); the check over stored indexes, and open while a subdir it has to have read has none. Kit checks 19 and 22. Integration (`condaremote`): the catalogue lists
  the stub's names; the check names a name the remote's stored index lists, and not one it does not, without a request upstream.
  Integration (`condavirtual`): a deployer's first publish through a virtual repository of a name the remote serves is refused with
  `403 shadows_remote_package`, of a name no member serves taken. A deployer's first publish of a name the upstream lists in `noarch` is
  refused whichever subdir it goes to, one the upstream lacks and one outside the catalogue's included, while nobody has read the remote;
  the next first publish asks the upstream nothing.

## The virtual class

### R-CONDA-017 · Virtual: a name from the first member that has it
Priority: **P2** · Covers: PKG-CONDA-012

Status: **Built** (CONDA-10): [virtual.go](../../../internal/formats/conda/virtual.go), the choice;
[handlers_virtual.go](../../../internal/formats/conda/handlers_virtual.go), the indexes, a shard and a file; unit
`TestR_CONDA_017_ANameFromTheFirstMemberThatHasIt`, `TestR_REPO_065_WhatAProbeOfCondaIsThroughAVirtualRepository` and the kit with the
class; integration `condavirtual`. The classic index is R-CONDA-018's build of the same choice (CONDA-9). CONDA-VN, Q-CONDA-74: the
members of a caller whose read depends on the name, `Classify`'s `NameFiltered` of an index or a shard and `memberCoordinate` of
[virtual/engine.go](../../../internal/virtual/engine.go); unit `TestR_AUTHZ_009_AMemberIsDecidedAnywhereInItForADocumentTheFormatFiltersByName`,
integration `TestR_CONDA_017_ACallerWhoReadsSomeNamesIsServedThoseNamesOfEveryMember`; the resolution explanation of such a path, Q-CONDA-75,
unit `TestR_REPO_019_TheResolutionExplanationDescribesAPathAsTheRequestPlansIt`. GAP-53b, Q-CONDA-60750: the caller's kept indexes and the
choice's digest; unit `TestR_CONDA_017_AFilteredIndexIsKeptPerReadSetsOfTheMembers`, `TestR_CONDA_017_AClaimMovesEveryValidatorOfAChoice`,
`TestR_CONDA_017_NothingIsKeptOfAPartialView`, `TestR_CONDA_017_AFetchOfAMemberIsItsCallersOwn`. SRF-CONDABUILTCHOICE-1, Q-CONDA-8280: the
classic index of a caller who reads by name is the request's merge; unit
`TestR_CONDA_018_TheBuildIsServedOnlyToACallerWhoReadsEveryMemberWhole`, `TestR_CONDA_017_NothingIsKeptWhereTheHostSealsNothing`,
`TestR_CONDA_017_AnIndexMadeForOneRequestIsNamedByItsBytes`. SRF-INDEXFORMREFUSED-1, Q-CONDA-69390: a refused subdir of a remote member;
unit `TestR_CONDA_017_AMemberKeepsItsPackagesWhenAnIndexIsRefused`, `TestR_CONDA_017_AMemberStaysWithoutARefusedSubdir`.
SRF-CONDAMERGEPACE-1: a platform subdir by what the caller is shown, unit
`TestR_CONDA_017_APlatformSubdirIsEmptyWhereTheCallerIsShownNothing`, `TestR_CONDA_017_AShardIsSentWithoutTheCallersFilter`.
SRF-VALIDATORRULE-1: unit `TestR_CONDA_017_AnIndexMadeForOneRequestStatesNoTime`. SRF-CONDAMERGETESTS-1:
unit `TestR_CONDA_018_AMergeThatFailsIsAnsweredWithItsRefusal`, `TestR_CONDA_017_AMemberTheCallerReadsNothingOfAddsNothing`, integration
`condavirtual`, the resolution explanation of a file.

A virtual repository takes each package name whole from one member (Q-CONDA-14): after the claims (R-REPO-023, a member's claim of a name
keeps every other member away from it, a claimed prefix not the name beside it, [Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)), the first member in the resolution order (R-REPO-019) that has the name. A member has a name in a
subdir when its index of that subdir or of `noarch` lists the name, so that a name in a member's `noarch` keeps another member's
`linux-64` builds of the name away, as conda's strict channel priority does.

```mermaid
flowchart LR
  R[GET subdir/…] --> V{choice of the subdir<br/>kept for the members' states?}
  V -- no --> P[each member's names in the subdir and in noarch<br/>local: its rows · remote: its stored, delivered index]
  P --> C[per name: the first member in R-REPO-019's order<br/>that holds it and that no claim keeps away]
  C --> V
  V -- yes --> I[shard index: the names listed in the subdir,<br/>each with its member's hash]
  V -- yes --> S[shard or file: from the name's member alone]
```

- **The choice** of a subdir is made from the members' indexes at the request (local: its rows; remote: its stored, delivered index, the
  shard index where it has one, else the classic one) and kept in the replica's memory under the members' states (their revisions, the
  digests of their stored indexes, their rules and whether the caller may fill them), and under the claims it asked, which every reuse
  asks again (Q-CONDA-51, Q-CONDA-28080); it reads no shard. The names of all its members count toward the bound of names of R-CONDA-018's
  merge; past it the answer is `503` with the reason. What the making holds is charged to the replica's memory guard (Q-CONDA-28090). A name is listed in the subdir's index when its member has it there; one its member has only
  in `noarch` is listed in `noarch` alone. A remote member whose upstream refuses the subdir or `noarch` stays with the other one, once
  that one is read (Q-CONDA-69390).
- **The shard index** of a virtual lists each name with the hash of the chosen member's shard. A virtual serves a shard index when every
  member has one of the subdir; otherwise `404`, and clients read the classic index (R-CONDA-018).
- **The caller's read**: the choice is the same for every caller; a caller whose read of a member depends on the name sees, of the names
  chosen from that member, those the member's own indexes show it (Q-CONDA-37, Q-CONDA-47), and no other member's builds take their place
  (Q-CONDA-53). Which members take part is decided anywhere in each member, not on the index's path, which no grant by name covers: such
  a caller uses every member it reads a name of, and makes a remote member fetch what it has not stored, as the member would directly
  (Q-CONDA-74, Q-CONDA-68). A member it reads nothing of takes no part and is not asked. Such a caller's indexes are kept, within the cache's
  bound, for every caller with the same reads of the members, and one
  whose members have not changed is then `304` (Q-CONDA-60750). Its classic index is the request's merge (Q-CONDA-8280). A platform subdir in
  which the caller is shown no name answers `404`, as a local repository's does; `noarch` is never empty in this sense.
- **The validator** of an index made from the choice covers what the choice gives the caller: each name the caller is shown, its member and
  its shard's hash. So a changed claim that moves such a name changes the `ETag` and the index at the next request. Where an
  index for a caller who reads by name has no key, the shard index has the `ETag` of its bytes and the classic index none (Q-CONDA-60750).
  An index of a virtual repository made for one request, for a caller who is shown a part, has no `created_at` and no `Last-Modified`
  ([Q-EP-34700](../endpoints.md#q-ep-34700--a-validator-follows-what-the-caller-is-shown-or-the-state-of-its-source-by-where-the-document-is-made)).
  The stored build, which a caller who reads every member whole is served, follows with its next build (R-CONDA-018).
- **A shard** `<hex>` is served from the member that holds a shard of that hash whose name the virtual takes from that member; any other
  hash answers `404`. A local member finds it among its rows of the last seven days, a remote member among what it stored or can fetch.
- **A file** `<subdir>/<file>` is served from the member the virtual takes the file's name from, when the name's own plan (its claims and
  the caller's read) admits that member; no other member is asked. A remote member the caller may not fill serves what it stored.
- **The cost**: no merge of records and no fetch of a shard to render the index; conda-forge and bioconda under one virtual share 604
  linux-64 names and 166 noarch names [V-live], each taken from the first.

Acceptance criteria:

- Integration (`condavirtual`, a local and the stub): a name in both members comes from the local only, also when the remote has a newer
  version; a name in the local's `noarch` keeps the remote's `linux-64` builds out; a name the local claims and does not hold is served by
  no member; a shard and a file of the name from the other member `404`, the stub not asked. A caller who reads two names of both
  members, over a remote that stored nothing: both indexes list the one from the local, the other from the remote, which fetches each
  index once; their shards come from those members, a third name's shard and file `404`; each index asked again with its `ETag` is `304`,
  the stub not asked. A caller who reads nothing of the remote: the local's names, the stub not asked. Unit (`conda`): a claim of the second member wins over the first, the claims asked for the members
  that hold the name alone; two callers with the same reads of the members share one rendering of each index; a claim that moves a name
  changes every `ETag` made from the choice; a caller who reads a member by name is listed a name's files from the member the request takes
  it from, whatever the stored build holds.

### R-CONDA-018 · The built classic index of a virtual and of a filtered remote
Priority: **P2** · Covers: PKG-CONDA-006, PKG-CONDA-007, PKG-CONDA-012

Status: **Built** (CONDA-5: the merge, [merge.go](../../../internal/formats/conda/repodata/merge.go), unit `TestR_CONDA_018_*` of
`repodata`. CONDA-9: the job and its requests, [build.go](../../../internal/formats/conda/build.go),
[handlers_built.go](../../../internal/formats/conda/handlers_built.go), the rows and the queue's side of
[build.go](../../../internal/formatdata/conda/build.go), the handler and the members of
[wire_conda_index.go](../../../internal/app/wire_conda_index.go); unit `TestR_CONDA_018_TheBuildMakesTheChoiceOfTheVirtualRepository`,
`TestR_CONDA_018_TheBuildLogsWhatItLeftOut`, `TestR_CONDA_018_AReindexWritesALocalRepositorysShardsAgain`, kit check 23 over a remote's build; integration `condavirtual`
`TestR_CONDA_018_TheBuiltClassicIndex`, `condaremote`. GAP-53b: the kept merge of a request, unit
`TestR_CONDA_018_AMergeIsNamedByTheIndexesItReads`, `TestR_CONDA_018_AMergeACommitCameIntoIsNotKept`,
`TestR_CONDA_018_AMergePastTheBoundIsStreamed`. SRF-CONDABUILTCHOICE-1: who gets the build, unit
`TestR_CONDA_018_TheBuildIsServedOnlyToACallerWhoReadsEveryMemberWhole`. SRF-CONDAMERGEPACE-1, Q-CONDA-78090: unit
`TestR_CONDA_018_AReplicaMakesABoundedNumberOfFilteredIndexesAtOnce`, `TestR_CONDA_018_ARenderingGivesItsPlaceBack`,
`TestR_CONDA_018_AnIndexTheCacheDoesNotKeepIsHeldAtMostOnce`, `TestR_CONDA_018_R_GEMS_015_AFilteredIndexIsHeldUpToWhatTheCacheKeeps`).

A virtual over a remote of conda-forge would render half a gigabyte of JSON at a request; a remote with rules would filter as much. This is
Q-ARCH-12's exception (option d): the index misses the bound of a request at its reference size, so it is built by a job (Q-CONDA-15):

```mermaid
sequenceDiagram
  participant C as client
  participant R as replica
  participant DB as conda_builds
  participant J as job conda-index
  C->>R: GET subdir/repodata.json
  R->>R: members' stored states → fingerprint
  R->>DB: build of the same members?
  alt current
    DB-->>R: build → served
  else stale
    R->>J: enqueue (after the interval)
    DB-->>R: old build → served
  else none yet
    R->>J: enqueue now
    J->>DB: choice + merge → repodata.json.zst
    R->>DB: poll up to 50 s → served, else 503
  end
```

- **The build**: a job of the queue `index`, kind `conda-index`, on the repository's key `index:<repository id>` (R-REPO-016), its subdirs
  in its arguments, so one job per repository coalesces the requests of every subdir (Q-CONDA-54). It reads the members' stored states:
  a local's rows, a remote's stored shard index and classic index (Q-CONDA-56): the names of a remote with rules are those of its stored
  classic index the rules deliver, without one those of its shard index the rules do not refuse whole. The shard index a client gets reads
  such a remote's shards, so where the upstream's two indexes disagree, a name may come from one member in the classic index and from
  another in the shard index; a client reads one of the two. It makes R-CONDA-017's choice with the code the shard index uses, the claims
  of the repository model, and streams the members' classic indexes in resolution order through the merge. It keeps each name's records
  from its member, a remote's filtered by its rules (R-CONDA-015). It writes `repodata.json.zst` with an `info` that names no `base_url`.
  The build is stored as a blob named by a row of `conda_builds` with the fingerprint of the state it was built from, not as an item
  (Q-CONDA-55). A remote's own build has the remote as its one member.
- **The merge** (Q-CONDA-30) reads a local member's records from its rows (below) and each other member's index twice, in resolution order: the first pass learns the member's names and writes its
  `.tar.bz2` records, the second writes its `.conda` records, so both sections are written without holding either. A name is the claiming
  member's, else the first member's whose subdir or `noarch` holds a record of it that the member delivers. The built index lists the
  records in the members' order, each as its member wrote it, compacted, a file name once. A record whose file name is no conda file name
  (R-CONDA-003), or whose `name`, `version` or `build`, or `subdir` or `fn` where it has them, is not the file name's and the index's, or that
  has a `url` or `urls` that is not empty (Q-CONDA-80), is left out (Q-CONDA-77): a client takes all of these from the members of these exact
  names, so such a record would bring a name in from a member it does not come from, a version the rules refuse, or a file past Quader.
  So is a record that does not read (Q-CONDA-36220). A client of the build does not see its file; the job logs, per member of a build that
  left records out, how many and why the first, with the repository, the subdir and the member. A merge at the request (H-4130) logs nothing.
  The merge holds the names met and a 128-bit hash of each file name written, never a record, within 500,000 names and 2,000,000 records
  [I] (conda-forge's noarch: 24,416 and 406,250 [V-live]); a merge past either fails: after the job's
  the old build stays served, and a request that merges fails.
- **A local member** is read from its rows, a section per pass, never as a document (Q-CONDA-1590): its records are its uploads', each held
  to its file already, so they are written without the check above and count toward neither the 2,000,000 records nor `StreamBytes`. Its
  names count toward the 500,000 (H-5082), which bounds the choice of R-CONDA-017 as well (Q-CONDA-28090).
- **When**: a request reads the remote members' classic indexes through their engines, then the fingerprint of the members' stored
  states (their revisions and stored indexes, their `serving_version` (R-REPO-011), rules and the format's claims, with the `serving_version` of the repository and
  of every nested virtual one the members are reached through). A build of the same fingerprint is served. One
  of an older state is served too, and the next build is asked for, at least `conda.virtual_index_interval` after the last (default
  `60s`; 10 s to 1 h). So the first request after a change still reads the old build (Q-CONDA-15), and a file just published is found by a
  client without shards only once a later one stands; a client that reads shards finds a local member's file at once. With no build the
  request asks for one and waits for it up to 50 s [I], below conda's read timeout of 60 s [V-doc], then answers `503` with `Retry-After`;
  a state whose build failed answers `503` with the reason at once. A request that is merged (below) waits for no build and reads the
  members as it finds them.
- **As stored when it runs**: a run reads the members, rules and claims of a subdir as they are stored then, on whichever replica, and
  decides no name by claims older than those of the build's fingerprint
  ([Q-CONDA-125220](#q-conda-125220--a-build-reads-its-repository-and-the-claims-as-they-are-stored-when-it-runs)).
- **Who gets the build** (Q-CONDA-57, Q-CONDA-8280): a caller whose members are the build's and who reads each of them whole. A caller whose
  read of a member depends on the name, a caller who may not read a member, a request a member was left out of, and a read of Quader's own
  get the members' indexes merged at the request (H-4130): each record from the member the request's choice takes its name from, a name
  shown as that member's indexes show it (Q-CONDA-53). The merge is kept within the cache's bound for the callers with the same reads of the
  members, with an `ETag` (Q-CONDA-60750). Nothing is kept of a request a member was left out of or of a read of Quader's own; of
  these, a caller whose read depends on the name gets no `ETag`. A replica makes at most
  three such indexes at a time that it holds whole; a further one waits as long as its request does
  ([Q-CONDA-78090](#q-conda-78090--a-replica-makes-at-most-three-filtered-classic-indexes-at-a-time)). An index
  sent while it is written takes no turn.
- **Reindex**: R-REPO-016's `POST …/reindex` of a virtual Conda repository builds every subdir it has a build of again; of a local one, it
  writes every name's shard again from its records (R-CONDA-010). The repository's settings offer it to a holder of `manage` in the
  section **Indexes** with the last build's state ([api-and-ui.md](../api-and-ui.md) R-UI-291, Q-UI-2407; rendered
  `repository-settings-conda-index`).

Acceptance criteria:

- Integration (`condavirtual`): two first requests wait for one build and answer its bytes; the built index holds a name's records from
  one member; after a publish the old build is served while the next waits for the interval; after the interval a request builds again;
  the remote's classic index under a rule is its build. Unit (`conda/repodata`): the streaming merge over three members of a few records,
  a name in `noarch` of the first, a claim, a member's rule, a file name twice, a record Quader cannot read, whose name stays its
  member's (`TestR_CONDA_018_AMergeLeavesOutWhatDoesNotRead`); a record with `name` twice,
  `Name` beside `name`, another `version`, `build`, `subdir` or `fn`, a `url`, `urls`; a member read from its rows gives the bytes its
  document gave. Unit (`conda`): the build's
  choice over a local and a remote member's stored indexes; a local repository's reindex; a claim or a setting stored while the replica
  is behind, before the run and during it.

### R-CONDA-019 · Virtual: uploads go to the deploy target
Priority: **P2** · Covers: PKG-CONDA-004, PKG-CONDA-012

Status: **Built** (CONDA-10): the platform's redirect of a write route to the deploy target (R-REPO-021), which needs no code of the
format; integration `condavirtual`.

A `PUT` to a virtual repository is the publish of R-CONDA-008 into its deploy target (R-REPO-021); without one it answers `405`. The file
is in the virtual's indexes at the next request, through the member's revision.

Acceptance criteria:

- Integration (`condavirtual`): a `PUT` through the virtual lands in the local member and the virtual's index lists it.

## Clients and screens

### R-CONDA-020 · The clients and their credentials
Priority: **P2** · Covers: PKG-CONDA-003

Status: **Built** (CONDA-6: Bearer, Basic and the anonymous `401` on a local repository, integration `condalocal`. CONDA-13: the three
clients of the e2e set with `.netrc`, and the case without it, e2e `conda`, [conda_test.go](../../../test/e2e/conda_test.go)).

- **Clients**: conda (26.5.0 and later read shards; earlier ones the classic index), mamba and micromamba 2 (libmamba), pixi (rattler); the
  e2e set pins conda and mamba of the Miniforge image and pixi (R-CONDA-025). conda-build and rattler-build read channels as conda and
  pixi do.
- **Credentials** (Q-CONDA-16): Basic with any user name and a token as the password, or `Authorization: Bearer <token>` (R-AUTH-001).
  conda and mamba read `.netrc`; pixi reads `.netrc` and what `pixi auth login <host> --token <token>` stored, which it sends as Bearer;
  mamba also reads a Bearer token from its `authentication.json` [V-doc]. An anonymous request to a repository the caller may not read
  answers `401` with the challenge of R-AUTH-002; every client sends `.netrc`'s credentials before any challenge [V-run].
- **No token in a URL**: conda's `/t/<token>/` path and a URL's userinfo are not offered by the setup; a `/t/…` path is no route (`404`). A
  client that sends userinfo sends it as Basic, which Quader takes as any Basic header.

Acceptance criteria:

- e2e (`conda`): the case without `.netrc` (R-CONDA-025). Integration (`condalocal`): Bearer and Basic read a private repository; anonymous
  `401` with `WWW-Authenticate`.

### R-CONDA-021 · Setup snippets and guide
Priority: **P2** · Covers: PKG-CONDA-013, PKG-CONDA-014

Status: **Built** (CONDA-11, CONDA-13): [setup.go](../../../internal/formats/conda/setup.go), [guide.go](../../../internal/formats/conda/guide.go)
and [guide/](../../../internal/formats/conda/guide/), the template function `formatbase` of
[setup.go](../../../internal/formats/setup.go) (Q-CONDA-63), the fact `UpstreamOn` the API reads in
[setup_upstream.go](../../../internal/api/v1/setup_upstream.go) (Q-CONDA-73); unit `TestR_CONDA_021_*`, the kit's check 8. pixi's
credential is the same `.netrc` line as conda's and mamba's, and the publish is a snippet of each client (Q-CONDA-61).

The setup of a repository (R-UI-049) shows, with the instance's host, the repository's URL and a token placeholder (Q-CONDA-17,
Q-CONDA-73). A channel a person names by its name alone whose preset repository has that name as its key, `conda-forge` and `bioconda`
(R-CONDA-016), is pointed at that preset only while the preset is on (repositories-and-proxy.md R-REPO-068) and the client the snippets set
up may read it: the reader for snippets with the reader's credential, anyone for snippets without one. A preset that is off, as every
preset of a new installation is, is named in no snippet, and the client reads that channel where it would without Quader: the snippets
work on every installation.

- **conda and mamba**: `~/.condarc`, with both presets on

  ```yaml
  channels:
    - https://quader.example.com/api/conda/<p>/<r>   # example
  custom_channels:                # only the presets that are on
    conda-forge: https://quader.example.com/api/conda/upstream   # example
    bioconda: https://quader.example.com/api/conda/upstream      # example
  default_channels: []
  mirrored_channels:              # mamba, while conda-forge's preset is on: replaces Miniforge's mirrors of conda-forge
    conda-forge:
      - https://quader.example.com/api/conda/upstream/conda-forge
  ```

  and with both off `channels` and `default_channels: []` alone; `~/.netrc` `machine quader.example.com login quader password <token>`,
  the host without its port (Q-CONDA-61). `custom_channels` sends one name to `<value>/<name>`, in conda 26.9.4 and mamba 2.9.0 alike
  [V-run]; any other channel name stays the client's. A Miniforge installation also lists `conda-forge` in its own `.condarc`, which conda
  and mamba read beside the repository; while conda-forge's preset is off they read it from conda.anaconda.org [V-run]. mamba reads
  Miniforge's `mirrored_channels` of conda-forge before `custom_channels` [V-run], so its snippet replaces them while the preset is on;
  mamba then loads conda-forge on every command, as Miniforge's own `channels` makes it do anyway.
- **pixi**: the manifest's `channels = ["https://quader.example.com/api/conda/<p>/<r>"]`, the same `~/.netrc` line, and, while a preset
  is on, in `~/.pixi/config.toml` `[mirrors]` `"https://conda.anaconda.org/conda-forge" =
  ["https://quader.example.com/api/conda/upstream/conda-forge"]` (and the line of `bioconda`) for manifests that name it [V-doc]; with
  both off pixi gets no configuration file.
- **At a Bastion** the snippets name the repository alone: no `custom_channels`, `mirrored_channels` or `[mirrors]`, whose project
  upstream is the installation's.
- **Publish** (local and virtual), a snippet of each client: `curl --fail-with-body --config - -T <file> <repo>/<subdir>/` with
  `user = "quader:<token>"` read from standard input, so the token stands in no command line.
- **The guide** says what a channel is, why `noarch` and the platform's subdir are read, which channel names the configuration sends to
  a preset and, while none is on, that it sends none and why, how to check the setup (`conda config --show-sources`,
  `conda search -c <repo> <name>`).

Acceptance criteria:

- Unit (`conda`): every snippet for the three classes with a host and a key, with both presets on and in each state of the two.
- Unit (API): the client setup and the guide name a preset only while it is on and the snippets' client may read it.

### R-CONDA-022 · The screens of a Conda repository
Priority: **P2** · Covers: PKG-CONDA-010, PKG-CONDA-014

Status: **Built** (CONDA-11: the view data, [view.go](../../../internal/formats/conda/view.go), unit
`TestR_CONDA_023_TheViewDataOfAVersion`; CONDA-12: the screens, [conda-facts.ts](../../../web/src/app/views/packages/conda-facts.ts),
[conda-unverified-mark.ts](../../../web/src/app/views/packages/conda-unverified-mark.ts), the conda table of
[package-version-view.html](../../../web/src/app/views/packages/package-version-view.html), the refused key of
[repository-create.ts](../../../web/src/app/features/repositories/repository-create.ts); web unit `conda-facts.spec.ts`,
`repository-create.spec.ts`; renders `new-conda-*`, `setup-conda-*`, `package-version-conda*`, `package-conda-versions`,
`repository-conda-upstream` of [conda.ts](../../../web/e2e/renders/conda.ts) and [screens.ts](../../../web/e2e/renders/screens.ts));
**Upload package** (2026-12-20, package UI-SMALL, [Q-UI-2450](../api-and-ui.md#q-ui-2450--the-upload-of-an-apk-and-a-conda-package-asks-only-for-the-directories-of-its-path)):
[conda-upload-dialog.ts](../../../web/src/app/features/repositories/content/conda-upload-dialog.ts), web unit `conda-upload-dialog.spec.ts`,
render `repository-conda-upload`).
The files are a table of their own (Q-CONDA-64), the depends and constrains the entries every file shares once and each build's own after
them (Q-CONDA-66); the unverified
mark is a badge under the file's name (Q-CONDA-65); the form learns the refused keys from the format catalog
([api-and-ui.md](../api-and-ui.md) Q-API-612).

By the owner's "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New Conda repository** offers local, remote and virtual. Local: the key. Remote: the key, **Upstream URL** with
  `https://conda.anaconda.org/conda-forge/` in the field, **conda-forge**, **bioconda** and Anaconda's channels with their terms
  (Q-CONDA-13) as one-click choices, **Authentication** at
  None and **Test connection** beside the URL, its hint under it. Virtual: the key, **Members** and **Deployment target**. Periods, delivery
  rules, the build interval and notes stay in the details. A key that is a subdir is refused under the field with the reason as it is typed (Q-CONDA-18).
- **Upload package** in the toolbar of a local repository's page, and of a virtual one with a deploy target, for a caller who may deploy
  there: the `.conda` or `.tar.bz2` and **Subdir**, which offers `noarch` and the common platforms and takes any subdir CEP-26 allows. The
  file goes through `/files/` to `<subdir>/<file>` and the publish runs every check of R-CONDA-008, its `index.json` held to the subdir; the
  dialog refuses before sending a subdir or a file name conda does not allow. The answer is the file with **Open version**.
- **A package's page** lists its versions in conda's order; **a version's page** shows the package in its head (name, version, license,
  summary) with the links of `about.json` (home, documentation, source) and its README (`about.json`'s description), and these blocks:

  | Block | Where | What |
  |---|---|---|
  | Files | tab **Files** | one row per file: its name (the download), `.conda` or `.tar.bz2` and its size under it, **Subdir**, **Build**, **Published**, the malware and signature columns |
  | Checksums | behind a file's checksums button | its `md5`, `sha256` and SHA-1, each with a copy action, never a column or a title (R-UI-283) |
  | Link scripts | under the links; tab **Details** | the scripts conda runs when the package is installed or removed, each with its text, or **Link scripts: none in the package's list of files** (R-CONDA-11570) |
  | Package details | tab **Details** | the subdirs that hold the version, its noarch kind |
  | depends, constrains | tab **Details**, the block of dependencies | each a name with its spec, linked where a repository of the version holds it; a virtual package (`__glibc`) as text; one plain list where every file names the same, else the entries every file shares under `depends · every file`, then per group of files whose other entries are the same only those, named by the files' subdir and build (Q-CONDA-66) |
  | Not checked | under a file's name | a remote's file no upstream record named (R-CONDA-014, Q-CONDA-65); in a local repository the tooltip says that the file was copied from a remote |
- Package lists, the search and the suggestions find packages by name and by `about.json`'s summary (R-API-062).
- Every view reads again by itself (R-UI-213), every load shows the spinner (R-UI-217), and the page has one scrollbar (R-UI-215).

Acceptance criteria:

- Renders `conda-*` (both schemes, 390, 1,024 and 1,440 px): a version with three files of two subdirs, twelve dependencies and a long
  summary; an unverified remote file; the three creation flows; the connection test's hint; **Upload package** as it opens and stored.

### R-CONDA-11570 · The link scripts a package runs are named on its version's page and shown as text
Priority: **P1** · Covers: quader-only

Built (2026-12-31, package SRF-INSTALLSCRIPTS-5): [condapkg/scripts.go](../../../internal/formats/conda/condapkg/scripts.go) (which files are
link scripts, the lists of files, the pass over the payload), [scripts.go](../../../internal/formats/conda/scripts.go) (the commit, the copy,
the files' labels), [formatdata/conda/scripts.go](../../../internal/formatdata/conda/scripts.go) (the job `conda-link-scripts`), Conda's words in
[script-words.ts](../../../web/src/app/views/packages/script-words.ts). The text's rules, the rows, the operation and the page's rows are the
host's ([api-and-ui.md](../api-and-ui.md) R-UI-221).

A Conda package may carry link scripts, which conda and mamba run as the user who installs it. A version's page names them where a person
decides to install and shows their text in Details, for a local package, a cached one and what a virtual repository shows of its members.

| Script | When a client runs it [V-run, conda 26.9.4 and mamba 2.9.0] |
|---|---|
| `.<name>-pre-link` | before the package's files are linked (an old form) |
| `.<name>-post-link` | after the package's files are linked into the environment |
| `.<name>-pre-unlink` | before the package's files are removed from the environment |

- **Which files.** The scripts the package's list of files names: `bin/.<name>-<action>.sh`, on Windows `Scripts/.<name>-<action>.bat`,
  `<name>` the package's own; those in `python-scripts/` too, which a client links into `bin` or `Scripts` of a package it takes for one of
  the kind `noarch: python` (Q-CONDA-98910). Of the package's own a `post-unlink` script is not one: it would run once the package's files
  are gone. An activation script (`etc/conda/activate.d/`) is none either: it runs when the environment is activated.
- **For another package.** A script of this form named for another package is named too, with that package: a client runs it when that
  package is installed into or removed from an environment that holds this one. The actions are `post-link`, `pre-unlink` and `post-unlink`;
  a `pre-link` script runs from the package that is being linked.
- **The names** come from `info/paths.json`, from `info/files` where the package has none, in the pass over `info/` that reads the package
  (R-CONDA-004). The commit of an upload and of a remote's fill writes them with the file, and queues the job `conda-link-scripts` for a
  file that has one; the page names them from then on (Q-CONDA-98880). A list above 24 MiB, one that does not read and a package without
  a list leave the file's scripts `unread`. None of it refuses a package; a list under a second spelling does (R-CONDA-004).
- **What "none" says.** Quader names the link scripts a package's list of files names, and the fact reads "Link scripts: none in the
  package's list of files". A file of the payload that the list does not name is not looked for, but for one: where the job reads the
  payload, the package's own `pre-link` script becomes a row, since a client runs it from the unpacked package.
- **The texts** are read by the job (queue `contents`, coalesced per repository and package, 5 attempts, 30 minutes): it opens the
  stored file and passes over its whole payload within 2 GiB, 200,000 entries, 2 minutes and 100:1 as a whole beyond 64 MiB
  ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)), keeping nothing else. A payload it does
  not pass to its end, and one that holds a named script twice or under a second spelling, leaves every script `unread`; so does one
  whose folder of scripts is a link, and one that writes below `info/` again. No payload is opened for a package that names none. A
  file the store does not hand out, or that finds no room in the memory of the process
  ([Q-ARCH-179560](../architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)), holds back no other file of
  the package. The task `describe` queues the job again for a file whose texts still wait.
- **A script without a text** keeps its name (Q-CONDA-98890): `pending` until the job read it, `missing` when the package names it and does not hold
  it, `unread` when the job could not say which text a client would run; past 128 KiB
  `too_large`, with a NUL byte `binary`, no regular file `not_file`.
- **A copy** has what is known of its source's scripts, texts included.
- **The API** ([api-and-ui.md](../api-and-ui.md) R-API-029). `runs` has the kind `link-scripts` with the paths over the version's files in the
  order they run; `[]` when the lists name none, absent until the names of every file are known. `…/scripts` answers those of one file; its label
  is the subdir, with the build where a subdir has several files.
- **The page.** The note under the links reads "Runs scripts when it is installed into or removed from an environment:", and of a version with
  scripts for other packages alone "Runs scripts when other packages are installed into or removed from an environment that holds it:".
  Details has a closed row per script with when it runs, the package it is named for where that is another one, "on Windows" for a `.bat`,
  and its text, which the page shows by itself once the job read it; a version without one has the fact "Link scripts: none in the package's
  list of files".
- **A Bastion** shows the same ([bastion.md](../bastion.md) R-BAS-106), and gets the texts with the catalogue after the job.

Acceptance criteria (unit unless another tier is named):

- A `.conda` and a `.tar.bz2` that conda-package-handling 2.6.0 wrote answer the same scripts
  (`TestR_CONDA_11570_TheLinkScriptsOfBothForms`); each form of the name, a script of another package, either list, none, a list past its
  bound (`TestR_CONDA_11570_WhichFilesAreLinkScripts`); the pass over the whole payload, a script it lacks, a `pre-link` script the list does
  not name, each payload that leaves every script `unread` (`TestR_CONDA_11570_ThePassOverAPayload`); its time
  (`TestR_CONDA_11570_TheTimeOfThePass`); the texts of a file past the host's bound (`TestR_CONDA_11570_TheTextsOfAFileAreBounded`).
- The commit names the scripts and queues the job for a file that has one alone (`TestR_CONDA_11570_TheCommitNamesTheLinkScripts`);
  a copy (`TestR_CONDA_11570_ACopyKeepsTheLinkScripts`); the labels (`TestR_CONDA_11570_AFileIsNamedByItsSubdirAndBuild`); a file
  the memory has no room for (`TestR_CONDA_11570_AFileWithoutRoomInMemoryIsReadByTheNextAttempt`); kit checks 11 and 40.
- Integration: an uploaded file, the job, a copy, a job that was lost and a package of which one file fails (area `condalocal`); a cached file (area `condaremote`).
- The page: `package-scripts.spec.ts`, `version-metadata.spec.ts` and `conda-facts.spec.ts` (web unit), the renders
  `package-version-conda-details` and `package-version-conda-no-scripts`.

## Scanning, signatures and the Bastion

### R-CONDA-023 · Advisories, the runtime, dependencies, cleanup, quotas and malware
Priority: **P2** · Covers: quader-only

Status: **Built**: the malware part's scanner (CONDA-3): a zip blob's stored zstd members are walked ([Q-MAL-166](../malware-scanning.md#q-mal-166--a-zip-blobs-stored-zstd-members-are-read-again-after-the-zip-as-pythons-zipfile-finds-them)).
CONDA-11: the match spec, [spec.go](../../../internal/formats/conda/version/spec.go) (Q-CONDA-59), `DependencyRanges` and `VersionLiner`
(Q-CONDA-60), the extractors of the runtime and the dependencies, [facts.go](../../../internal/formatdata/conda/facts.go), written at a
commit, a removal that leaves files and a restore, and read again by the task describe; unit `TestR_CONDA_023_*`, `TestR_VULN_038_*` and
`TestR_API_086_*` of `formatdata/conda`, the kit's check 11. GAP-60: parentheses, the build after a version and a pattern's runtime
(Q-CONDA-52480), a version's facts after a removal and a restore (Q-CONDA-52490), integration `condalocal`.

- **Advisories**: none (Q-CONDA-19). OSV has no ecosystem of conda [V-live]; a conda package of a Python distribution is not that
  distribution's PyPI release (other files, other patches, other builds), so Quader matches no PyPI advisory to it. A version's grade is
  N/A, with the runtime beside it, as a Helm chart's (R-HELM-022). [vulnerability-scanning.md](../vulnerability-scanning.md) names conda
  among the formats OSV has no ecosystem of.
- **The runtime** (R-VULN-056): a file declares Python by the spec of its `depends` entry `python` (`python >=3.10,<3.11.0a0`,
  `python >=3.9`), read by the format's extractor into `package_runtimes` and judged by the product `python` of
  `internal/vuln/runtimeeol` [V]. A version is all of its live files: each alternative of each file's spec is one need, written in
  PEP 440 (`3.10.*` as `==3.10.*`, `3.10` as `==3.10`, the pattern `3.*.1` as `==3.*`); a file without a bounded `python` (a
  `noarch: generic` build, `python` alone), a spec that is not read and one of more than 20 alternatives make the version declare nothing
  (Q-CONDA-59, Q-CONDA-52480). The format is not graded, so a line's end makes no grade due; the version's page shows it. The format's
  row of `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` ([runtimes_test.go](../../../internal/formats/all/runtimes_test.go)
  [V]) is `"conda": {runtimeeol.ProductPython}`.
- **Dependencies** (R-API-086): the `depends` of the version's live files, each name and version part once, by name with its spec,
  read by conda's match-spec grammar for a version (`>=1.2,<2`, `1.2.*`, `1.2|1.4`, `(<1.20|>=1.26),!=1.27`, a build part ignored);
  `DependencyRanges` answers `RangeHolds` for a candidate inside, `RangeOutside` outside, unknown for a spec that is not read (H-4150). A
  virtual package (`__glibc`) is no dependency; `constrains` name none (Q-CONDA-62).
- **The facts** of a version (R-CONDA-022) are those of the file stored last among its live files whose `about.json` has any, after a
  publish, a removal and a restore alike; none when no live file has one (Q-CONDA-52490).
- **Cleanup rules** read the order of R-CONDA-003; `VersionLiner` gives major, minor, patch from the first three components after the
  epoch, `0` for a missing one or one that starts with a letter; a version with an epoch is in the line `epoch <n>` (Q-CONDA-60). No
  version is protected by the format. Quotas count every stored file and shard row.
- **Malware**: every package file is scanned and gated as every stored file (R-MAL-013). A `.conda`'s content lies in zstd members of a
  zip, which ClamAV 1.5.5 does not read ([malware-scanning.md](../malware-scanning.md) R-MAL-007 [V]); the scanner hands a zip blob whole,
  then reads every member again as a part and opens each stored zstd member (Q-CONDA-22, Q-MAL-166, CONDA-3, made;
  [Q-MAL-16770](../malware-scanning.md#q-mal-16770--every-member-of-every-zip-blob-is-a-part)). A `.tar.bz2` is read as a bzip2
  stream and a tar today [V]. When the gate holds a file back the answer is `403` (R-MAL-016's row, CONDA-6).

Acceptance criteria:

- Unit (`conda`, `formatdata/conda`): the runtime of three `python` specs; the match-spec ranges; the kit's lines (check 11). Unit
  (`unpack`, made): a `.conda` of under 1 KB with the EICAR string in its `pkg-*.tar.zst` hands that file as a part
  (`TestR_CONDA_023_TheZstdMembersOfACondaAreWalked`). Unit (`scanner`, made): such a `.conda` is `infected`
  (`TestR_CONDA_023_TheScannerFindsMalwareInACondasZstdMember`).

### R-CONDA-024 · Signatures and the Bastion
Priority: **P2** · Covers: quader-only

Status: **Built** (CONDA-6: no signature declared, [signatures.go](../../../internal/formats/conda/signatures.go), and the
Bastion facts, [bastion.go](../../../internal/formats/conda/bastion.go); the kit's checks. CONDA-11: R-SIG-044's row, `Attests` and
`AttestationSubjects` of [signatures.go](../../../internal/formats/conda/signatures.go), the kit's gate case of a package file).

- **Signatures** (R-SIG-022): the format declares none (Q-CONDA-20). CEP-27 and CEP-50 describe Sigstore attestations a channel serves
  beside a file (`<file>.sigs`), named in its record by `attestations_sha256`; rattler can check them, conda and mamba check none [V-doc],
  and conda-forge's records name none [V-live, one shard of 56 records]. An upstream record's `attestations_sha256` passes through
  unchanged; Quader serves no `.sigs` (H-4047). The `signatures` member of a classic index is Anaconda's own and CEP-36 says to ignore it; a
  remote passes it through, a local writes none. R-SIG-002's row is made with this page. `Attests` "every package file": Quader's receipt
  attestation of each stored file (R-SIG-044's row), never of a shard or an index.
- **The Bastion** ([bastion.md](../bastion.md)) serves a Conda repository by its rules alone: a package file is a Download, immutable,
  with `Content-Length` and a strong `ETag` of its SHA-256; a local's shard is `Computed` with the strong `ETag` of its hash (Q-CONDA-35);
  the indexes and `terms.json` are documents with an `ETag` and `304`; a `PUT` is refused `403 read_only` without its body being read.

Acceptance criteria:

- Kit: checks 12, 18, 19, 21 and 25 over the format's facts and declaration.

## Tests

### R-CONDA-025 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Built** (each package landed its own cases; CONDA-6: the kit and the unit cases of the local class, and
`condalocal`, 4.6 s and 10.8 s in two local runs. CONDA-10: `condavirtual`, 4.0 s and 4.6 s in two local runs. CONDA-13: the e2e set
`conda`, [conda_test.go](../../../test/e2e/conda_test.go), the go test 11.7 s and 28.8 s and the step 65 s and 103 s in two local runs in a
row; the leg `e2e (conda)` and the nightly's `format-conda`).

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | names, versions and their order, file names, the readers of `.conda` and `.tar.bz2`, the records, the index and shard codecs, the classic writer and the streaming merge, the hint, the snippets, match-spec ranges, the runtime; the kit's checks | files of a few hundred bytes built in the test, one shard of 4 KB | about 6 |
| Integration `condalocal` | R-CONDA-002, R-CONDA-006 to R-CONDA-011, R-CONDA-020 | files of 300 to 900 bytes built in the test | about 6; 4.6 and 10.8 measured in two local runs |
| Integration `condaremote` | R-CONDA-012 to R-CONDA-016 | the counting stub `test/condastub`: a channel of three names, a shard index, shards and classic indexes of a few hundred bytes | about 8 |
| Integration `condavirtual` | R-CONDA-017 to R-CONDA-019 | the same; nine packages of 600 to 900 bytes | about 7; 4.0 and 4.6 measured in two local runs |
| Web unit and renders (CONDA-12) | the version's blocks, the refused key; the screens `new-conda-*`, `setup-conda-*`, `package-version-conda*`, `package-conda-versions`, `repository-conda-upstream` | five files of 2 KB published by the render seed | the unit cases under 0.2 s; the budget's 11 pairs of screen and user on a push |
| e2e `e2e (conda)` | five cases, one per thing a client does differently | the client image; three files of 1,110 to 1,138 bytes | the go test 11.7 and 28.8, the step 65 and 103 measured in two local runs [V]; the leg about 9 runner-minutes |

- **The e2e cases** (Q-CONDA-21), each in its own `HOME` and package cache, the system `.condarc` of the image replaced by an empty one,
  `.netrc` a file of the test, the stub as the upstream of a remote: a local holds `acme-hello`, which depends on `stub-dep` of the remote,
  and a virtual joins both. (1) `conda create` through the virtual with shards (conda's default); (2) the same with
  `repodata_use_shards: false`, through the classic index; (3) `mamba create` through the virtual (its `HEAD` probes), whose snippet names
  no preset of the installation's, all off (Q-CONDA-73); (4) `pixi add` in a new workspace whose channel is the virtual (rattler's own reading and its check
  of shard hashes); (5) `conda search` without `.netrc`: conda fails and names the `401`. Each install case holds that the dependency's
  version 1.0.0 was chosen over 2.0.0 and both packages' files are linked; the packages carry `info/paths.json`, without which pixi links
  no package [V-run]. The file is published before the cases by the test's `PUT` through the virtual, the request of the publish snippet's
  `curl -T` (Q-CONDA-72); which routes answered each case is read from `quader_http_requests_total`.
- **The image** `quader-e2e-condaclients`: `condaforge/miniforge3` pinned by digest in `tools/versions.env` (205 MB compressed for amd64
  [V-live]; the image 669 MB on `linux/arm64` [V]), with pixi's release binary added, pinned by version and the SHA-256 of its archive per
  architecture; the image's own `.condarc` emptied and pixi told to verify TLS with the system's bundle, to which the pod adds the dev CA
  as to conda's [V-run]; the leg runs on a push only when Conda's own files change (its packages, its stub, its e2e test, client image and
  manifests, and the files of the shared packages whose name carries the word `conda`: its wiring, settings, backup fix-up, queries and
  migrations, and no other format's [V]) and in the nightly as `format-conda`, in lane 2.

## Changes to other pages

Made in this change: the presets' rows in R-REPO-062's table ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); the sentence of [vulnerability-scanning.md](../vulnerability-scanning.md) that names the formats OSV has
no ecosystem of; the page's rows in [spec/README.md](../README.md). Made by the packages that build the format (the plan's checklist):
`RemoteDocument.Open` in R-ARCH-008's contract (CONDA-1, made); R-REPO-002's refusal of a format's reserved keys (CONDA-2, made); R-MAL-007's row of a
zip with zstd members (CONDA-3, made); R-ARCH-003's tree, R-API-079's row and R-MAL-016's row (CONDA-6, made; R-ARCH-005 lists the host's routes and none of a
format's, so it has no row to add) and R-AUTHZ-034's row (CONDA-6, made); R-REPO-065's
probe row (CONDA-7, made), R-CUR-007's hint `condaIndex` (CONDA-7, made) and R-REPO-066's preset repositories (CONDA-8); R-REPO-048's sentence that names Conda's `NameServer` and the registration's refusal of a format without one (CONDA-10, made,
[architecture.md](../architecture.md) Q-ARCH-1342); R-REPO-016's exception for a virtual Conda repository (CONDA-9, made); R-VULN-056's
list of what a version declares and R-SIG-044's row (CONDA-11, made).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| (none) | — | Every `PKG-CONDA-*` entry is covered above. Not specified, and not asked by the catalogue as entries: labels and sub-channels of one repository (Q-CONDA-1), endpoint exposure by version (`Exposure()`, R-EP-018), patch instructions for a local channel's records (a local lists the record the file holds, so a published build with wrong bounds is replaced by a new build number), Sigstore attestations (H-4047), the upload API of anaconda.org (`anaconda upload`, Q-CONDA-4), a mirror of a whole upstream channel. |

## Security notes

- **Dependency confusion.** A virtual repository takes a name whole from one member, the first that has it after the claims (R-CONDA-017):
  a local package keeps every build of the same name from a remote away, in every subdir, and the first publish of a name a remote serves
  is a `manage` holder's decision (R-REPO-048).
- **What a remote stores is what its upstream's index announces.** A file is held to the `sha256` and size of its record (R-CONDA-014) and a
  shard to the hash the index names (R-CONDA-012), so a client that checks nothing still gets the bytes the upstream's index describes. A
  file the index does not list is stored unverified and marked (H-4042).
- **Shards never change.** A shard is named by its hash and Quader never serves other bytes under that name: conda caches a shard by the
  name for good without checking it [V-doc], so a wrong shard would stay in every client's cache.
- **A file never changes** once published (R-CONDA-009): every lock file that pinned its `sha256` stays true.
- **A package file is read within bounds** (R-CONDA-004): `info/` within 2 GiB, 30 s and 50,000 entries in both forms, nothing of it kept
  but the names, three files of at most 1 MiB and 100:1 each and the paths of the link scripts; a `.conda`'s decoder has a window of at most 128 MiB, charged to the
  replica's memory; a `.tar.bz2` is read only until its `info/` ends. The content of a package is never unpacked by the format.
- **What a package runs at its installation stands on its page** (R-CONDA-11570): Quader never runs a link script. A job reads its text from
  the stored file as a stream within 2 GiB, 200,000 entries and 2 minutes, and only for a package that names one. Where the payload could give
  a client another text than the one read, the page shows none and says so.
- **An index a local repository writes is not held in proportion to the repository** (R-CONDA-010, R-CONDA-018): whoever may `deploy` makes
  the repository large, and whoever may `read` then starts a render; what each holds is bounded and charged to the replica's memory.
- **A name's shard is bounded where it is written** (R-CONDA-008): the shard is written again at every upload of the name, so whoever may
  `deploy` decides how much. What Quader could not read back is refused; a deletion of builds ends it. An upload charges what its commit
  holds to the replica's memory, and so does a copy, in a request and as a job; a deletion and a restore (H-5188) do not.
- **Credentials stay out of URLs**: the setup writes `.netrc` and pixi's credential store; conda's `/t/<token>/` path is no route, so a
  token never lands in an access log or a shell history through it (Q-CONDA-16).
- **One document to every reader.** What an upload or an upstream writes into an index Quader builds is refused where two parsers would
  read it differently (Q-CONDA-76, Q-CONDA-77): one package can neither make the channel's index unreadable for the others nor pass for
  another name or version than the one the claims, the rules and the caller's read were asked about.
- **Upstream bases are not followed blindly**: an upstream index that names files on another host gets them fetched only from a host the
  remote's `extraHosts` names (R-CONDA-012).
- **No index sends a client past Quader.** Conda channels are not signed, so whoever answers for an upstream could name another host for the
  files, past the hold to the record, the scans and the audit. A classic index or a shard that does is not stored (Q-CONDA-79, Q-CONDA-80).
  Nor does an index choose further repositories of the installation for a client: what an upstream says of other channels is left out
  (Q-CONDA-83).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-CONDA-1 · A format of its own at `/api/conda/`; one repository is one channel

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue names sub-channels (`main/linux-64/…`, PKG-CONDA-002); anaconda.org's labels are paths `label/<name>/` below a
channel (CEP-26); conda reads a URL's last subdir and its `/t/` itself [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The format `conda`; `<repo>` is one channel, its subdirs directly below (chosen) | The URL a person writes into `channels`; the CEP-26 rules for subdirs apply as they are; one index per subdir and repository | A second channel of a team is a second repository |
| (b) Labels below a repository (`<repo>/label/<name>/<subdir>/…`), a file in several labels | conda-forge's `broken` and `rc` labels mirrored as they are | A file's indexes per label, label moves as a new operation, every index rendered per label; nothing a plain user asks for |

**Choice:** (a). **Applied in the spec:** R-CONDA-001, R-CONDA-002; labels in the Deferred table.

### Q-CONDA-2 · The sharded index for every class, always, and the classic index beside it

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the catalogue puts shards behind an instance setting, off by default (PKG-CONDA-009). conda reads shards by default since 26.5.0,
mamba 2.9.0 and pixi 0.87.0 too [V-doc, V-run]; conda-forge's linux-64 index is 62 MB compressed, its shard index 0.6 MB [V-live].

| Option | For | Against |
|---|---|---|
| (a) Shards in every class and the classic index beside it, no setting (chosen) | A client of today reads 0.6 MB and the shards of the names it needs instead of 62 MB; older clients keep the classic index; nothing to configure | Two codecs and two renderings per subdir |
| (b) The classic index alone | One document | Every client downloads the whole index of a large channel on every change |
| (c) Shards behind an instance setting, off by default (the catalogue) | — | A setting nobody should turn off; the default would be the slow path |

**Choice:** (a). **Applied in the spec:** R-CONDA-006, R-CONDA-007.

### Q-CONDA-3 · No `current_repodata.json`, `.bz2`, `.jlap`, `channeldata.json` or `notices.json`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `repodata.json` and `.zst` only; the rest `404` (chosen) | conda-libmamba-solver ignores `current_repodata.json`, conda falls back after its `404`, CEP-36 deprecates `.bz2`, conda deprecated JLAP and conda-forge serves none, every client went on after `404` of `notices.json` [V-doc, V-run, V-live]; `channeldata.json` is read by no installer | conda's classic solver asks one more request per subdir |
| (b) Serve `current_repodata.json` too (the catalogue) | One request fewer for conda's classic solver | A third rendering of every subdir with conda's own selection of "current" builds to reproduce |

**Choice:** (a). **Applied in the spec:** R-CONDA-002, R-CONDA-007, R-CONDA-013.

### Q-CONDA-4 · A file is uploaded by `PUT` of its path

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: conda has no upload command of its own. `anaconda upload` speaks anaconda.org's API, several requests and a storage upload
[V-doc]; `pixi upload` and `rattler-build upload` speak several hosts' APIs, among them a multipart `POST` and a plain `PUT` of
`<url>/<channel>/<subdir>/<file>` [V-doc rattler_upload 0.18.0].

| Option | For | Against |
|---|---|---|
| (a) `PUT <repo>/<subdir>/<file>` and `/files/` (chosen) | `curl -T` from any CI job; the path is the path the client reads; any tool that uploads a file by a plain `PUT` to that path works | No command of conda's own |
| (b) (a) and a multipart `POST <repo>/api/v1/upload/<key>` for `pixi upload`'s and `rattler-build upload`'s first target | Those tools' default target | A second upload route for the same tools' plain `PUT` target, which (a) already serves |
| (c) anaconda.org's upload API | `anaconda upload` | An API of several steps and its own token scheme for one file |

**Choice:** (a). **Applied in the spec:** R-CONDA-008, R-CONDA-021.

### Q-CONDA-5 · Quader reads `info/index.json`, `run_exports.json` and `about.json`, and checks the path against them

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The three files of `info/`, the path checked against `index.json` (chosen) | The record is the file's own (CEP-36), never a client's word; a file in the wrong subdir is refused before a client installs a binary for another platform | A `.tar.bz2` with `info/` at its end is read to the end (H-4050) |
| (b) The record as the uploader sends it beside the file | No read of the file | Derived metadata from a client, which R-ARCH-012 forbids |

**Choice:** (a). **Applied in the spec:** R-CONDA-004, R-CONDA-005, R-CONDA-008.

### Q-CONDA-6 · A file once; the same bytes again answer `200`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A path holds one file; the same bytes `200`, other bytes `409` (chosen) | Lock files pin `sha256`; a retried CI job succeeds | A broken build needs a new build number |
| (b) Overwrite allowed | — | A pinned hash breaks for every client after the overwrite |

**Choice:** (a). **Applied in the spec:** R-CONDA-009.

### Q-CONDA-7 · A local's indexes are rendered from rows at the request; a shard is written at the commit

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Q-ARCH-12 option d renders indexes per request unless a page shows a job is needed; the catalogue computes asynchronously after
about 30 s (PKG-CONDA-005).

| Option | For | Against |
|---|---|---|
| (a) The shard of a name written in the commit's transaction and kept seven days; the shard index and the classic index rendered per request under the revision (chosen) | Read-your-writes; a shard's hash is known before any client asks; a client with an index of the last week finds its shards | A commit writes one shard row more |
| (b) Every shard rendered per request too | No table | The index needs every shard's hash, so every revision renders every shard; an old hash cannot be served |
| (c) A job after a delay (the catalogue) | — | A publish-then-install step misses the file; a job where none is needed |

**Choice:** (a). **Applied in the spec:** R-CONDA-010.

### Q-CONDA-8 · A remote passes its upstream's shards unchanged and rewrites only the bases

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The upstream's shard index with `base_url` and `shards_base_url` set to `""`, its shards as they came, each checked against its name (chosen) | The upstream's hashes stay true; nothing is re-encoded; a shard fetched once is never asked again | An index whose bases point at another host needs that host in `extraHosts` |
| (b) Quader's own shards of the upstream's classic index | One layout for every upstream | A job splitting 484 MB per subdir and period; new hashes for every name |

**Choice:** (a). Q-CONDA-83 leaves one member more out of the index. **Applied in the spec:** R-CONDA-012.

### Q-CONDA-9 · A remote fetches the classic index as `.zst` and serves both forms by streaming

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Fetch `.zst`, store it, decompress while sending `repodata.json` (chosen) | One fetch of 62 MB instead of 484 MB for conda-forge's linux-64; fits `proxy.max_metadata_bytes` | The platform reads a document whole today: CONDA-1 adds a reader |
| (b) Fetch each variant as the client asks | No platform change | 484 MB above `proxy.max_metadata_bytes` (256 MiB) |

**Choice:** (a). Q-CONDA-84 excepts an index that names other channels. **Applied in the spec:** R-CONDA-013.

### Q-CONDA-10 · A remote holds a file to its record; a file no record names is stored unverified

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The record's `sha256` and size from the name's shard (or the classic index); an unlisted file stored and marked (chosen) | Every listed file is the one the index describes; lock files of removed files keep working | An unlisted file is trusted on its upstream's word (H-4042) |
| (b) An unlisted file refused | Nothing unverified | A lock file's URL of a file the channel moved to a label fails through Quader and not without it |

**Choice:** (a). **Applied in the spec:** R-CONDA-014.

### Q-CONDA-11 · Delivery rules filter the shard index by name and refetch only the names a version rule names

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-CUR-003 asks that documents list only delivered versions; Debian's remote passes its signed indexes unchanged and leaves the
filter to a virtual (R-DEB-036). Conda's indexes are not signed.

| Option | For | Against |
|---|---|---|
| (a) Names refused whole dropped from the index, the shards of names with a version-level rule filtered and re-hashed, the classic index built (chosen) | The rules' decision by name needs no shard; version rules name explicit names, so their cost is bounded by the rules | One more rendering key and a stored shard per filtered name |
| (b) Debian's way: indexes unchanged, files refused | No filtering | conda chooses a refused version and fails at the download instead of choosing the next one |
| (c) A remote with rules serves no shard index | Simpler | Every client of such a remote downloads the whole classic index |

**Choice:** (a). **Applied in the spec:** R-CONDA-015, R-CONDA-018.

### Q-CONDA-12 · An index is fresh for 1,200 s and an absence is remembered 600 s

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `1200` and `600` (chosen) | conda-forge's own `max-age` [V-live]; a new conda-forge build is installable through Quader as soon as through the CDN | An index revalidated three times an hour per subdir |
| (b) `7200`, the catalogue's | Fewer revalidations | A build conda-forge published is missing for up to two hours |

**Choice:** (a). **Applied in the spec:** R-CONDA-001, R-CONDA-013.

### Q-CONDA-13 · The presets are conda-forge, bioconda and Anaconda's three channels, these with Anaconda's terms

Status: **Decided by the owner on 2026-12-17**: "Ich würde gerne alle drei Upstreams anbieten, Hinweis dazu, Links auf Bedingungen des Anbieters."

Context, read on 2026-12-17: Anaconda's terms of service (15 July 2025) require a paid plan for an organisation of more than 200 employees
or contractors (§1(b)), forbid to "Frame or Mirror the Platform or any Offering, either directly or via a proxy, unless authorized by
Anaconda" (§3(d)(iv)), and count CI jobs and every unidentified download as users (§5). anaconda.org's terms exclude community channels
such as conda-forge and bioconda from those restrictions (§2.2, §2.3). `repo.anaconda.com` serves `terms.json` [V-live], which conda's terms
plugin reads [V-doc].

| Option | For | Against |
|---|---|---|
| (a) conda-forge (default) and bioconda; Anaconda's channels no preset, their URL accepted with a hint that names the terms | The product leads no one into a licence they may not hold | A team with Anaconda's licence types the URL |
| (b) Anaconda's `main` as a preset with a note | One click for teams with a licence | One click makes a proxy easy that §3(d)(iv) forbids without authorization |
| (c) Refuse `repo.anaconda.com` as an upstream | No accidental use | Teams with Anaconda's authorization cannot use Quader for it |
| (d) Anaconda's `main`, `r` and `msys2` as presets beside conda-forge and bioconda, each with a note and a link to Anaconda's terms (chosen) | conda's default channels are one click away for every team that holds the licence; the note and the link put the terms where the choice is made | A team that does not read the note proxies Anaconda's channels without the licence; the terms are its contract, not Quader's |

**Choice:** (d). **Applied in the spec:** R-CONDA-016, R-CONDA-013 (`terms.json` passes through), R-REPO-062 (a preset's `Terms` and the
three rows).

The owner's second answer the same day, to the dialog that confirms the terms when such a remote is switched on: "Anaconda-Dialog genau
so wie du es beschrieben hast ! Perfekt". He had first proposed two buttons, one for "privat, unter 200 Mitarbeiter oder kostenpflichtiger
Plan", one for "Erlaubnis von Anaconda diesen Channel zu mirrorn"; the conditions hold together (§1(b) and §3(d)(iv)), so the dialog has one
confirming button, the API requires the confirmation, an audit event records it, and **Switch all on** leaves these repositories off
(R-REPO-062).

### Q-CONDA-14 · A virtual takes each name whole from the first member that has it

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The name from the first member that has it in the subdir or in `noarch`, after claims (chosen) | conda's strict channel priority, which bioconda's own setup prescribes with conda-forge first [I]; a remote can never add a build to a local's name; the index is rendered from names and hashes alone | A name split across two channels on purpose shows only the first's builds |
| (b) The union of the files, the first member winning per file name | All builds of all members | Every shared name's shards fetched and merged at each rendering (770 for conda-forge and bioconda [V-live]); a remote adds builds to a local's name unless claimed |

**Choice:** (a). **Applied in the spec:** R-CONDA-017, R-CONDA-018.

### Q-CONDA-15 · The classic index of a virtual and of a filtered remote is built by a job

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Built by a coalesced job when asked after a change, the old build served meanwhile (chosen) | Q-ARCH-12's exception, for the size that needs it; shard-reading clients never start it | The classic index lags its members: the first request after a change reads the old build, and the next is built the interval after the last at the earliest |
| (b) Rendered at the request | Read-your-writes | Seconds of CPU and hundreds of MB per request of an old client |
| (c) No classic index for a virtual | No job | conda before 26.5.0 refuses the channel |

**Choice:** (a). **Applied in the spec:** R-CONDA-018.

### Q-CONDA-16 · Credentials in headers only; conda's `/t/<token>/` is no route

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Basic and Bearer (R-AUTH-001); `.netrc` and pixi's store in the setup; `/t/` no route (chosen) | Every client reads `.netrc` [V-run]; a token stays out of URLs, logs and histories, as Go's (Q-GO-17) | — |
| (b) Also take `/t/<token>/` | anaconda.org's habit | A token in every logged URL; conda rewrites such URLs itself |

**Choice:** (a). **Applied in the spec:** R-CONDA-020, R-CONDA-021.

### Q-CONDA-17 · The setup points `channel_alias` at the project `upstream`

Status: **Superseded in part by [Q-CONDA-73](#q-conda-73--the-setup-names-a-preset-only-while-it-is-on-each-name-in-custom_channels)**
(the development agent, 2026-12-18): the repository in `channels` and no default channels stand; `channel_alias`, the unconditional
`mirrored_channels` and `[mirrors]` are replaced, since they made every client fail while the preset was off (H-4169, closed). It was
decided by the development agent on 2026-12-17 — selected from the options below.

| Option | For | Against |
|---|---|---|
| (a) The repository's URL in `channels`; `channel_alias` the project `upstream`; mamba's `mirrored_channels` of conda-forge to its preset repository; pixi's `[mirrors]` (chosen) | Environment files and commands that say `conda-forge` or `bioconda` reach Quader without edits [V-run]; Miniforge's own entries no longer reach the internet | Three settings instead of one |
| (b) The repository's URL alone | One line | A Miniforge installation still asks conda.anaconda.org for `conda-forge` beside Quader |

**Choice:** (a). **Applied in the spec:** R-CONDA-021.

### Q-CONDA-18 · A repository key that conda reads as a subdir is refused

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: conda strips a trailing known subdir from a channel URL [V-doc, V-run]; the format contract has no way to refuse a key today [V].

| Option | For | Against |
|---|---|---|
| (a) The descriptor names keys the format refuses (`RefusedKeys`); a Conda repository's key is none of conda's 19 subdirs (chosen) | The failure is refused where the key is typed, not found by a client later | A platform change of one field and one check (CONDA-2) |
| (b) A hint in the setup | No platform change | A repository nobody can reach through conda |

**Choice:** (a). **Applied in the spec:** R-CONDA-001, R-CONDA-022. The platform's part is built (CONDA-2): `catalog.Facts.RefusedKeys`
and the create's `422 reserved_name` with the reason ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-002, Q-REPO-650).

### Q-CONDA-19 · No advisories; the runtime Python

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) No vulnerability adapter; the runtime `python` from `depends` (chosen) | OSV has no ecosystem of conda [V-live]; a build for Python 3.8 shows that its Python ended | Conda packages get no advisories (H-4046) |
| (b) PyPI's advisories for noarch Python packages by name | Some coverage | A conda name is not a PyPI name (`pytorch`, `py-opencv`), the versions are conda's builds with their own patches; wrong matches both ways |

**Choice:** (a). **Applied in the spec:** R-CONDA-023; the sentence of vulnerability-scanning.md.

### Q-CONDA-20 · The format declares no signature in this phase

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) None; an upstream's `attestations_sha256` passes through; no `.sigs` served (chosen) | No channel in use publishes attestations [V-live]; nothing to check today | rattler's policy `Require` fails on a record that names one (H-4047) |
| (b) Store and serve `.sigs`, check them as PyPI's attestations (R-PYPI-026 to R-PYPI-030) | Ready when conda-forge starts | A scheme with no publisher today |

**Choice:** (a). **Applied in the spec:** R-CONDA-024; R-SIG-002's row.

### Q-CONDA-21 · One e2e set of five cases on one image of conda, mamba and pixi

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Miniforge's image with pixi's binary added; conda with shards, conda without, mamba, pixi, the `401` (chosen) | Three readers of the index, each with its own code: conda's Python, libmamba's curl and `HEAD`s, rattler's hash check; one image | A larger image than one client's |
| (b) conda alone | The smallest set | mamba's and pixi's readings of Quader's indexes are found by their users |

**Choice:** (a). **Applied in the spec:** R-CONDA-025.

### Q-CONDA-22 · The malware scanner opens a zip's zstd members

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A zip that holds a member with zstd's magic: each such member's stream is a part, and the zip is handed whole as before (chosen) | A `.conda`'s content is scanned; every other zip is handed to ClamAV as today | The scanner reads the zip's directory |
| (b) The format unpacks before the scan | No change of the scanner | A format-specific scan path, which R-MAL-007 avoids |

**Choice:** (a). **Applied in the spec:** R-CONDA-023; R-MAL-007's row and [Q-MAL-166](../malware-scanning.md#q-mal-166--a-zip-blobs-stored-zstd-members-are-read-again-after-the-zip-as-pythons-zipfile-finds-them), which settles how the members are found (CONDA-3, made). Since
2026-12-26 every member of every zip blob is a part ([Q-MAL-16770](../malware-scanning.md#q-mal-16770--every-member-of-every-zip-blob-is-a-part)).

### Q-CONDA-23 · The rule libraries are leaves below the format, not the data port

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the plan placed the names, the version order, the readers and the record in `internal/formatdata/conda`. R-ARCH-008's allowlist
lets a format import its own tree and the leaves it names, never a data port ([imports.go](../../../internal/archtest/imports.go) [V]),
and a data port, a domain package, may not import an edge package ([layers.go](../../../internal/archtest/layers.go) [V]); the publish
and the fill read a file in the format, the indexes read records in the data port.

| Option | For | Against |
|---|---|---|
| (a) Leaves `internal/formats/conda/version` and `internal/formats/conda/condapkg` (chosen) | Both the format and its data port import them, as Debian's `debfile` and PyPI's `pep440` | Two rows in the layer table |
| (b) `internal/formatdata/conda`, as the plan said | One package for the format's data | The format could not read a file it is sent without going through its data port |
| (c) `internal/formats/conda` itself | No new package | The data port could not read a stored record |

**Choice:** (a). **Applied in the spec:** R-CONDA-001, R-CONDA-003 to R-CONDA-005.

### Q-CONDA-24 · A version holds CEP-26's characters and is ordered by conda's `VersionOrder`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: `VersionOrder` lowercases a version, reads `-` as `_` when there is no `_`, and takes `*`; CEP-26 allows only digits, lowercase
letters, `.`, `_`, `+` and `!` [V-doc]. On 2026-12-17 Quader's parsers refused none of the 406,250 file names and 40,002 versions of
conda-forge's `noarch` [V-live]; its platform subdirs and bioconda were not measured.

| Option | For | Against |
|---|---|---|
| (a) CEP-26's characters, then `VersionOrder`'s rules for the rest (chosen) | One spelling per version, so a version is compared as written; a `-` would break the file name's split anyway | A file with a version only `VersionOrder` reads is refused |
| (b) Everything `VersionOrder` reads | Every file conda reads | `1.0RC1` and `1.0rc1` one version under two spellings; a file name whose version holds `-` names another package |

**Choice:** (a). **Applied in the spec:** R-CONDA-003.

### Q-CONDA-25 · A `.conda` is exactly its three stored members, its info member walked to its end

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects. An empty
`metadata.json` is read since Q-CONDA-82; the bounds of the walk are Q-CONDA-86's.

| Option | For | Against |
|---|---|---|
| (a) The three members CEP-35 names, each stored, nothing else; every entry of the info member below `info/`, the walk to its end (chosen) | What two readers read of the file is the same: no member another tool might read, no second `index.json` anywhere in the info member | A `.conda` with a member a later CEP adds is refused until the reader knows it |
| (b) Extra members ignored, a deflated member taken | Files of tools that bend CEP-35 are read | A member Quader never looked at served under Quader's record |

**Choice:** (a). **Applied in the spec:** R-CONDA-004.

### Q-CONDA-26 · A `.tar.bz2` is read until its `info/` run ends

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects. The walk
passes at most 50,000 entries since Q-CONDA-86. Confirmed on 2026-12-27 with the measured cost of option (b)
([Q-CONDA-12060](#q-conda-12060--the-content-of-a-conda-package-beside-info-stays-unread)).

Context: a `.tar.bz2` is one bzip2 stream; bzip2 decompresses at tens of MB/s [I], and conda-package-handling writes `info/` first [V-run].

| Option | For | Against |
|---|---|---|
| (a) Up to the first entry outside `info/` after one inside it, which is not read, to the end when `info/` lies last (chosen) | A file of gigabytes is read in milliseconds, as conda reads one; the malware scanner reads the rest | An entry after the run is not seen ([H-4051](#h-4051--the-content-of-a-conda-package-beside-info-is-not-read)) |
| (b) Always to the end | Every entry held to the tar reader's rules | Every large `.tar.bz2` decompressed whole at its store, and one past 2 GiB or 30 s refused |

**Choice:** (a). **Applied in the spec:** R-CONDA-004.

### Q-CONDA-27 · The record keeps `index.json`'s members as the file holds them, sorted and compact

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Every member of `index.json` but the ten conda-index leaves out, compacted, keys sorted; `md5`, `sha256`, `size` and `run_exports` Quader's own; the members Quader uses checked by their kind (chosen) | Members a client reads that Quader does not know (`python_site_packages_path`, a later CEP's) reach it; the same record gives the same bytes on every replica | A member of the wrong kind that Quader does not check reaches the client as the file holds it (narrowed by Q-CONDA-76; H-4955) |
| (b) CEP-36's members alone, each checked | A schema Quader controls | A member a client needs is lost until Quader learns it |

**Choice:** (a). A record of a real conda-forge file of each form equals conda-forge's in every member both name [V-live]; the members
conda-index 0.13.0 leaves out (`arch`, `platform` and eight more) are left out too, so a record is the one the reference indexer writes.
**Applied in the spec:** R-CONDA-005.

### Q-CONDA-28 · The codecs of the indexes are a leaf below the format

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the plan placed the shards, the classic index and the merge in `internal/formatdata/conda`. A local writes a name's shard at the
commit and renders its indexes in the format; a remote reads and rewrites its upstream's index in the format; the build of a virtual's
classic index is a job. R-ARCH-008 keeps a format out of its data port (Q-CONDA-23).

| Option | For | Against |
|---|---|---|
| (a) The leaf `internal/formats/conda/repodata` beside `condapkg` (chosen) | The format, its data port and the job write and read an index one way, as Debian's `deb/index` | One more row in the layer table |
| (b) `internal/formatdata/conda`, as the plan said | One package for the format's data | The format could not write a shard at the commit nor read a remote's index |

**Choice:** (a). **Applied in the spec:** R-CONDA-001, R-CONDA-006, R-CONDA-007, R-CONDA-018.

### Q-CONDA-29 · msgpack is read and written by Quader's own code in `untrusted`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: go.mod carries `vmihailenco/msgpack` v4.0.4 and v5.4.1, both indirect [V]; a shard index of conda-forge's noarch is 1,167,717
bytes decompressed with 24,416 names [V-live]; R-ARCH-028 bounds every reader of untrusted content before it allocates.

| Option | For | Against |
|---|---|---|
| (a) A reader that checks the whole document once (size, nesting, number of values, every declared length against what is left) and then reads it as a cursor, and a writer of the shortest encodings; a JSON value converted with its members in their order and its numbers as Python's `json` reads them; the bounds `Limits.JSONDepth` and `JSONMembers` (chosen) | No dependency and no second version of one; no length a document declares allocates; Quader's shard records encode to conda-forge's bytes member by member [V-live] | About 500 lines Quader keeps |
| (b) `vmihailenco/msgpack` v5 as a direct dependency | A tested decoder | Two versions of one library stay in the module; R-ARCH-028's bounds would be checked around a decoder that does not take them [I] |

**Choice:** (a). **Applied in the spec:** R-CONDA-006; [architecture.md](../architecture.md) R-ARCH-028's list of helpers.

### Q-CONDA-30 · The built classic index is merged in two passes over each member

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a classic index holds `packages` (`.tar.bz2`) before `packages.conda`, and a member's name may be in either; conda-forge's
linux-64 `repodata.json` is 483,915,216 bytes [V-live]; the merge must hold no member's records (R-CONDA-018).

| Option | For | Against |
|---|---|---|
| (a) Two passes per member in resolution order: names and `.tar.bz2` records, then `.conda` records; the records in the members' order (chosen) | Nothing but names and hashes of file names held; no spool; one member at a time | Each member's index decompressed and read twice: conda-forge's noarch as the one member took 5.1 s of one core, measured once; with Q-CONDA-77's reading 6.1 s against 4.6 s without it, `linux-64` 14.3 s against 10.4 s, measured in one run on 2026-12-23; since Q-CONDA-79's scan by pieces 4.6 s (before 6.1 s) and 10.0 s (before 13.5 s), measured in one run on 2026-12-24 |
| (b) One pass per member, the `.conda` records spooled to a temporary file | One read per member | A spool of up to hundreds of MB per build, and a place to keep it |
| (c) Every member open at once, a merge sorted by file name | A sorted index | A name's member is known only after every member was read: a pass for the names first anyway |

**Choice:** (a). The records are an object's members, whose order no client reads [I], and a build is stored once, so no two replicas
must agree on it.
**Applied in the spec:** R-CONDA-018.

### Q-CONDA-31 · Quader's shards and shard index are canonical: sorted keys, `removed: []`, the state's time

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: conda-forge's shards list a record's members in its indexer's order and leave `removed` out; its index names `created_at` as
RFC 3339 [V-live]; a shard's name is the hash of its bytes, and a local's shard is written once at the commit and served by every replica.

| Option | For | Against |
|---|---|---|
| (a) The index's, its info's and the shard's keys sorted, a record's members sorted (R-CONDA-005), records sorted by file name, `packages`, `packages.conda` and `removed: []` always, `created_at` the caller's time of the state, zstd level 3 in one frame (chosen) | The same records give the same hash on every replica and at every rewrite; readers that require `packages` read every shard | 9 bytes more than conda-forge's shard before compression |
| (b) conda-forge's member order and `created_at` at the request | Bytes closer to conda-forge's | A hash that depends on when the index was written; two replicas serve two indexes for one state |

**Choice:** (a). **Applied in the spec:** R-CONDA-006.

### Q-CONDA-32 · The classic index is read by a streaming scanner of Quader's own

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Go's `encoding/json` decoder holds a whole value before it decodes it; `encoding/json/jsontext` is part of the standard library
in Go 1.27.5 without an experiment flag [V], and its `ReadValue` buffers a value of any size too; a remote's stored classic index decompresses to half a gigabyte (R-CONDA-013).

| Option | For | Against |
|---|---|---|
| (a) A scanner that finds each value's end within its bound, keeps a record at most 256 KiB, compacts it with `untrusted.CompactJSON` (which checks it) and passes over every other member without keeping it (chosen) | Nothing past a record is held; a value is bounded before it is buffered | A scanner Quader keeps |
| (b) `json.Decoder.Token` and `Decode` per record | The standard library alone | A record or a member passed over is buffered whole, whatever its size |
| (c) The decoder of `jsontext` | A tested streaming decoder | A record is buffered before its bound can refuse it |

**Choice:** (a). **Applied in the spec:** R-CONDA-007.

### Q-CONDA-33 · A version is one name and version; each package file of it is a file of the version

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a conda version (`numpy 2.3.5`) is published as many files, one per subdir and build (`py312_0`, `py313_0`), each a whole
installable package of the version for its platform. R-CONDA-001 named `FetchLeadFile`, which reads one lead file of a version; the
version's files share no lead.

| Option | For | Against |
|---|---|---|
| (a) The version is the name and version; each file links to it; `VersionFetch` `FetchAnyFile`; the subdir, build, build number and `noarch` are the file's properties (`FileProperties`) (chosen) | Cleanup, delivery rules and the screens see one version as conda's order does (R-CONDA-003); a fetch of any file of the version is a fetch of it | — |
| (b) A version per subdir and build | One file per version | `numpy 2.3.5` listed as many versions; cleanup's "keep the last three" keeps three builds of one release |
| (c) `FetchLeadFile` with the first file published as the lead | The value R-CONDA-001 named | Which file leads depends on the order of uploads; a fetch of another subdir's file is no fetch of the version |

**Choice:** (a). **Applied in the spec:** R-CONDA-001's descriptor table; R-API-079's row ([api-and-ui.md](../api-and-ui.md)).

### Q-CONDA-34 · A record is the item's row; shards and the revision are the repository's

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a record belongs to one stored file and goes to the trash and back with it (R-CONDA-011); a shard and the index revision belong
to a repository; the purge of a retired repository of the project `upstream` deletes a repository's rows by a function
(`upstream_repository_purge`, R-REPO-067) that `conventions` checks against every table with `repo_id`.

| Option | For | Against |
|---|---|---|
| (a) `conda_records` keyed by the item, `ON DELETE CASCADE` from `items`, with a `state` live or trashed; `conda_shards` and `conda_index_revisions` keyed by the repository with a foreign key, and both named in the purge function (chosen) | A file removed for good takes its record with it; a trashed file keeps its record for the restore; the purge needs two statements | The migration recreates the purge function |
| (b) Every table keyed by the repository, records deleted by the hooks | One kind of key | A removal for good that misses the hook leaves a record of a file that is gone |

**Choice:** (a). **Applied in the spec:** R-CONDA-005, R-CONDA-010; the migration `00298_conda.sql`.

### Q-CONDA-35 · A local shard is served from its row as `Computed`, private and immutable

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-CONDA-002 named a shard's route a `Download`, which serves a stored item; a local's shard is a row of `conda_shards` written at
the commit (Q-CONDA-7), not an item. CEP-16 serves shards `public, max-age=31536000, immutable`; a Quader repository may be private, and
the caller's filter (Q-CONDA-37) answers `404` for a shard of a name the caller may not read.

| Option | For | Against |
|---|---|---|
| (a) `Computed`, the body from the row, `Cache-Control: private, max-age=31536000, immutable`, the strong `ETag` `"<hex>"` and `304` (chosen) | No item per shard and no blob to collect; no shared cache keeps a private channel's shard; a client keeps it for good | The kit and the Bastion read the route as a document, not a download |
| (b) Each shard stored as an item and served as a `Download` | The route kind R-CONDA-002 named | An item, a blob and a scan per shard and per commit; the trash can lists shards |
| (c) `public` as CEP-16 | conda-forge's header | A proxy between a client and Quader may serve a private channel's shard to another caller |

**Choice:** (a). **Applied in the spec:** R-CONDA-002's table, R-CONDA-006's headers, R-CONDA-024's Bastion.

### Q-CONDA-36 · A replaced shard is kept seven days and removed by the repository's next commit

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: CEP-16 asks that a shard stay served for a while after the index stops naming it, so that a client with an older index still finds
it; R-CONDA-010 said "the format's cleanup removes it" without naming what runs it. The format has no periodic task today.

| Option | For | Against |
|---|---|---|
| (a) A replaced row keeps `replaced_at`; every commit of the repository deletes its rows replaced more than seven days before the commit's revision (chosen) | No task, no schedule, no lock of its own; the delete runs where the repository's rows are already locked | A repository without a commit after the seven days keeps its replaced shards (H-4058) |
| (b) A periodic task over every repository | Rows go on time | A scheduler and its leader for a few rows; a scan of every repository |
| (c) Delete at once | No old rows | A client with an index of a minute ago gets `404` for a shard it was told to read |

**Choice:** (a). **Applied in the spec:** R-CONDA-010; H-4058.

### Q-CONDA-37 · The caller's filter decides a name whole, and a package-scoped caller is filtered, not refused

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: a shard lists every file of one name in a subdir and is one set of bytes for every caller, named by its hash. A caller whose read
depends on the name or the path (a policy with `acme-*`) passes no check on the subdir's path alone; R-AUTHZ-016 asks that what the caller
may not read be left out, never refused as a whole.

| Option | For | Against |
|---|---|---|
| (a) The read is decided by the host's read scope: all, rows or none. A caller of rows gets indexes rendered for it, in which a name passes when the caller may read every live file of it in the subdir; its shard answers `404` otherwise (chosen) | Every shard served is the one the index names, byte for byte and hash for hash; a name-scoped caller reads its names | A name whose files the caller reads only in part is hidden whole |
| (b) A shard cut to the files the caller may read | Every allowed file shown | Bytes that hash to no name the index can share with another caller; a shard per caller to write and keep |
| (c) A caller that cannot read the subdir's path is refused | Simple | A caller granted `acme-*` gets `404` for the whole channel |

**Choice:** (a). The index's `ETag` and dates are of what it shows (Q-EP-34700). **Applied in the spec:** R-CONDA-010.

### Q-CONDA-38 · A copy or a move into a Conda repository is refused in this phase

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.
**Superseded on 2026-12-29 by [Q-CONDA-60770](#q-conda-60770--a-copy-is-an-upload-by-another-road-the-files-rows-are-copied-in-the-database-and-its-shards-memory-is-taken-at-once-or-not-at-all)**: a copy
and a move work.

Context: a copy (R-STOR-019) places an item into another repository without the format's publish; a conda file in a channel needs its
record and its name's shard written in that channel's commit, which `OnCommit` writes from the upload's read of the file.

| Option | For | Against |
|---|---|---|
| (a) The descriptor declares `NoCopy` with the reason, and `OnCommit` refuses a commit that carries no upload of the format (chosen) | No file in a channel without its record; the refusal names the reason | No copy between channels |
| (b) The copy reads the file again in `OnCommit` | Copies work | A read of the blob inside the commit's transaction; the reader's deadline inside a database lock |

**Choice:** (a). **Applied in the spec:** R-CONDA-001's descriptor table, until Q-CONDA-60770.

### Q-CONDA-39 · The remote's catalogue, its delivery rules and its probe land with its read path

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: the plan put the read path in CONDA-7 and the rules, the catalogue and the probe in CONDA-8. A format registered with the class
`remote` runs the kit's checks 4, 22, 23, 24 and 28, which it cannot skip, and `TestR_REPO_065_*` asks every remote format for its probe.

| Option | For | Against |
|---|---|---|
| (a) CONDA-7 builds the catalogue, the delivery rules and the probe with the read path; CONDA-8 keeps the presets, the connection test's hint, the shadowing check and the caller's filter (chosen) | The class registers with every check of the kit; the integration tests reach the read path | A larger package; a caller whose read depends on the name gets `404` until CONDA-8 |
| (b) The read path unregistered until CONDA-8 | The plan's cut | Code no kit check and no integration test reaches |
| (c) Skips of the kit's checks | Small | The kit refuses them for a registered class; a hole no other format has |

**Choice:** (a). **Applied in the spec:** R-CONDA-001, R-CONDA-015 and R-CONDA-016's status. CONDA-8 built the caller's filter
(Q-CONDA-47).

### Q-CONDA-40 · A replica keeps the shard indexes it read and hands the gate's read to the fetch

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects. Since
[Q-CONDA-28080](#q-conda-28080--what-a-kept-reading-of-a-conda-index-is-keyed-by-and-weighs) the indexes read are kept in the replica's
reading cache, by their content; the hand-over from the gate to the fetch is unchanged.

Context: an install reads one shard index and then many shards and files, each of which needs the index: a shard's name, a file's base
and its record. The engine calls the format's gate (`BeforeArtifact`) with the request, and then, on the same replica, `UpstreamRequest`
and `InspectFill` of the fetch the gate let through without it.

| Option | For | Against |
|---|---|---|
| (a) A cache per replica of the indexes read, by repository, subdir and stored digest, and a registry by repository and path that hands the gate's read to the fetch, kept one hour and at most 10,000 entries (chosen) | One read of an index per replica and change; no change of the format contract | A fetch the gate did not precede on its replica reads nothing and stores its file unverified (Q-CONDA-41) |
| (b) The gate's read in the request's context | No registry | The fetch does not run in the gate's context |
| (c) The contract passes a format's value from the gate to the fetch | General | A change of the shared contract for one format |

**Choice:** (a). **Applied in the spec:** R-CONDA-012, R-CONDA-014.

```mermaid
sequenceDiagram
  participant C as client
  participant G as gate (BeforeArtifact)
  participant P as pending (repo, path)
  participant F as fetch (UpstreamRequest, InspectFill)
  C->>G: GET noarch/a-1.0-0.conda
  G->>G: stored shard index → shard → record
  G->>P: put base, owners, record
  G-->>F: digests of the record
  F->>P: get
  F->>F: <base>a-1.0-0.conda, held to sha256 and size
```

### Q-CONDA-41 · A file no record names carries the property `conda.unverified`

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-CONDA-014 stores a file its upstream's indexes do not list and marks it (Q-CONDA-10, H-4042).

| Option | For | Against |
|---|---|---|
| (a) The item property `conda.unverified` = `true`, written at the fill; a fill without the gate's read is marked too (chosen) | Shown wherever an item's properties are, no new column; a doubt marks the file, never the reverse | A listed file that a background fill on another replica stored is marked |
| (b) A column of `conda_records` | Queryable | A migration for a flag the properties carry |

**Choice:** (a). **Applied in the spec:** R-CONDA-014.

### Q-CONDA-42 · A shard is held to its hash and to the one name its index gives it

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects. Closes
H-4056, which is removed.

Context: an upstream's shard can hold records of another name than the one its index gives it; rattler drops such a record
[V-doc] `gateway/sharded_subdir/mod.rs`, conda takes it [I], so through a virtual a remote member could add builds of a name the virtual
takes from an earlier member.

| Option | For | Against |
|---|---|---|
| (a) The fill reads every record and refuses a shard with a record whose `name` or file name is another: `502 upstream_package_mismatch`, nothing stored; the catalogue holds a shard it reads the same way (chosen) | No stored or listed shard holds another package; the bytes stay the upstream's | A shard is read once at its fill, a few kilobytes |
| (b) The foreign records dropped, the rest stored | The name's records reach the client | Bytes that do not hash to the name the index gives |
| (c) Passed as it came | Nothing to read | H-4056 stays |

**Choice:** (a). **Applied in the spec:** R-CONDA-012.

### Q-CONDA-43 · A classic index that names a `base_url` is refused until the built index exists

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-CONDA-013 serves such an index as the built one of R-CONDA-018, which CONDA-9 builds.

| Option | For | Against |
|---|---|---|
| (a) `502` with the reason until CONDA-9 (chosen) | No client is sent past Quader to the upstream's base | A client without shards cannot read such a channel through Quader (H-4103) |
| (b) Served as stored | Works | The client fetches the files from the base, past Quader's checks and rules |
| (c) The base rewritten while the document is sent | Serves | A streaming rewrite CONDA-9's build replaces |

**Choice:** (a). Q-CONDA-79 and Q-CONDA-80 say where and for which members it is checked. **Applied in the spec:** R-CONDA-013; H-4103.

### Q-CONDA-44 · Under delivery rules a remote filters at the request

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: Q-CONDA-11 filters the shard index by name and stores a filtered shard; the classic index under rules is the built one, which
CONDA-9 builds.

| Option | For | Against |
|---|---|---|
| (a) The filtered shard index and each filtered shard rendered at the request and kept in the rendition cache under the upstream document's digest and the rules' fingerprint, a filtered shard rendered again from the stored upstream shard when the cache dropped it; the classic index filtered while it is sent, kept for no one (chosen) | No item for bytes the remote derives; a change of the rules counts at the next request; nothing to remove when the rules change | A classic index under rules costs a pass over the stored document per request (H-4105, closed by R-CONDA-018's build in CONDA-9) |
| (b) A filtered shard stored as an item | Survives a restart | An item no upstream holds, to remove when the rules change |

**Choice:** (a). **Applied in the spec:** R-CONDA-015; H-4105. The classic index under rules is R-CONDA-018's build since CONDA-9
([Q-CONDA-56](#q-conda-56--the-build-reads-the-members-stored-states-never-a-callers)).

### Q-CONDA-45 · The catalogue reads seven subdirs, and a probe is a `HEAD` of a package file

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: R-CUR-007's catalogue asks for a name's versions; a channel lists no subdirs. R-REPO-065 asks every remote format for its probe.
The upstream search's hint is a code of a closed list (R-CUR-007); a Conda remote searches the indexes it read, which no existing code
says.

| Option | For | Against |
|---|---|---|
| (a) `noarch` and the six platforms conda-forge builds for, each subdir's shards through the catalogue's upstream held to hash and name, a subdir without shards by a streaming scan of its classic index; the hint `condaIndex`; the probe a `HEAD` of a package file (chosen) | Seven index reads per lookup; one file a probe names is one download | A package built only for another subdir (`win-arm64`, `linux-armv7l`) is not found by the catalogue |
| (b) Every subdir conda knows, 19 | Complete | 19 reads per lookup, most of them `404` |

**Choice:** (a). The hint joins `discover.SearchHints` and the API's `searchHint` enum, an addition to the contract (ADR-694).
**Applied in the spec:** R-CONDA-001, R-CONDA-016; R-CUR-007's table of codes; R-REPO-065's table of probes.

### Q-CONDA-46 · A version the upstream dropped stays served by its file, and no index lists it

Status: **Decided by the development agent** on 2026-12-17 — selected from the options below; it stands until the owner objects.

Context: kit check 24 asks whether a remote's lists keep a version the remote holds after its upstream dropped it.

| Option | For | Against |
|---|---|---|
| (a) The indexes are the upstream's; the stored file stays served by its path (chosen) | Every shard keeps the upstream's hash; nothing re-encoded | A client that resolves from the index does not find the version |
| (b) The held records added to the name's shard | The index lists what the remote holds | A new hash per name and change; a shard rewritten per request |

**Choice:** (a). **Applied in the spec:** R-CONDA-015.

### Q-CONDA-47 · A remote's indexes are filtered for a caller by name, from the caller's read scope

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-8) — selected from the options below; it stands until the owner
objects. Built: `remoteFilter` of [filter.go](../../../internal/formats/conda/filter.go), `filterIndex` and the three handlers of
[handlers_remote.go](../../../internal/formats/conda/handlers_remote.go), `classicKeep`, `filteredShard` and `shardReadable` of
[delivery.go](../../../internal/formats/conda/delivery.go). Test: `TestR_CONDA_015_ACallersFilterOverARemotesIndex` (unit), integration
`condaremote`.

Context: a local repository's filter asks the read of each file it holds (`callerFilter`, Q-CONDA-37). A remote's indexes list its
upstream's files, most of which it does not hold, and a Conda grant narrows by name only (Q-AUTHZ-343).

| Option | For | Against |
|---|---|---|
| (a) The name decides: `MayRead(repo, name, "")` of the caller's read scope over the index the remote serves, the rules' rendering included; a shard is served when the caller may read every name it lists (chosen) | One question per name, no row read; the caller's index names the hashes of the index everyone gets, so every shard it asks for exists | The filtered indexes are renderings of their own (kept since Q-CONDA-36150) |
| (b) The local filter, over the files the remote holds | One filter for both classes | Lists only what was fetched: a caller never sees a version nobody fetched yet |
| (c) `404` for such a caller, as CONDA-7 did | Nothing to build | Name-scoped grants on a remote are useless |

**Choice:** (a). A shard of a name the caller may not read answers `404`, as a hash no index names: a `403` would tell the caller that the
name is in the channel. The validators of the filtered indexes are Q-CONDA-36150's; a classic index made for one request states no time
(Q-EP-34700).

### Q-CONDA-48 · The connection test's hint has four codes and names Anaconda's terms only on a refusal

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-8) — selected from the options below; it stands until the owner
objects. Built: `ProbeHint` of [probe_hint.go](../../../internal/formats/conda/probe_hint.go), the four sentences of
[connection-test-words.ts](../../../web/src/app/shared/ui/connection-test-words.ts). Test: `TestR_CONDA_016_TheConnectionTestsHint` (unit).

Context: R-CONDA-016 asked for a hint that names Anaconda's terms for every URL of `repo.anaconda.com`. A hint fails the test's stage
Format (R-UI-288), and the owner's rule is that a one-click preset passes its own test; Anaconda's three channels are presets (Q-CONDA-13).

| Option | For | Against |
|---|---|---|
| (a) The terms' hint only when `repo.anaconda.com` refuses (`4xx`); the terms stand beside the preset and in the dialog (R-REPO-062); a fourth code for a web page or another body where a channel's index belongs (chosen) | A preset passes; the hint explains the refusal Anaconda may give an installation without its licence | A passing test of Anaconda's channel says nothing of the terms: the note and the confirmation do |
| (b) The terms' hint for every URL of the host | The plan's sentence | Every Anaconda preset fails its own test |
| (c) Three codes, no hint for a wrong body | Fewer words | A URL of a web page passes the probe's status and fails at the first client |

**Choice:** (a). **Applied in the spec:** R-CONDA-016.

### Q-CONDA-49 · The shadowing check reads the indexes a remote stores and is always known

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-8) — selected from the options below; it stands until the owner
objects. Built: `ServesName` of [shadow.go](../../../internal/formats/conda/shadow.go), `RemoteIndexes` and `OpenDocument` of the data
port ([store.go](../../../internal/formatdata/conda/store.go)), the query `CondaRemoteIndexes`. Test:
`TestR_CONDA_016_TheShadowingCheckReadsTheStoredIndexes` (unit), integration `condaremote`.

Context: a channel has no document per package, so the check of R-REPO-048 asks the format (`NameServer`, Q-REPO-270). Debian's answer
may be unknown and queue a fill (R-DEB-023).

| Option | For | Against |
|---|---|---|
| (a) The versions the remote holds, then each subdir's stored shard index (else its classic index), streamed; always known (chosen) | No upstream request at a publish; a channel of conda-forge's size costs one shard index per subdir | A remote that read no index of the name's subdirs answers "not served" (H-4110) |
| (b) Unknown while a subdir is unread, and a fill queued as Debian does | Closes H-4110 after the fill | A publish waits for a fetch of up to 62 MB per subdir, or is refused as unchecked |
| (c) Fetch the name's shard from the upstream | Exact | An upstream request per publish and remote member |

**Choice:** (a), amended by [Q-CONDA-36240](#q-conda-36240--a-first-publish-asks-the-upstream-for-its-subdirs-index-where-the-remote-stored-none).
**Applied in the spec:** R-CONDA-016; H-4110.

### Q-CONDA-50 · Anaconda's terms are the version of 15 July 2025

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-8) — selected from the options below; it stands until the owner
objects. Built: `anacondaTerms` of [presets.go](../../../internal/formats/conda/presets.go).

Context: R-REPO-062 has a confirmation name the version of the terms it accepts, so that new terms ask again. Anaconda's terms of service
carry their date (Q-CONDA-13 read them on 2026-12-17).

| Option | For | Against |
|---|---|---|
| (a) The terms' date, `2025-07-15` (chosen) | The provider's own name of the version; a new date is a new confirmation | Changed by hand when Anaconda publishes new terms |
| (b) A hash of the terms' page | Changes with every edit | The page changes with its layout; every release would ask again |
| (c) No version | Simple | New terms never ask again |

**Choice:** (a).

### Q-CONDA-51 · A virtual's choice of each name is kept in the replica's memory and asked again of the claims

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-10) — selected from the options below; it stands until the
owner objects. Built: `virtualView` and `vchoice.valid` of [virtual.go](../../../internal/formats/conda/virtual.go). Since
[Q-CONDA-28090](#q-conda-28090--a-virtuals-choice-is-bounded-in-names-charged-while-it-is-made-and-kept-within-the-readings-budget) the
choice is kept in the replica's reading cache, bounded in bytes in place of names. Since
[Q-CONDA-60750](#q-conda-60750--a-virtuals-index-is-kept-under-the-callers-reads-of-its-members-and-named-by-what-the-choice-gives-the-caller)
it carries a digest of its picks, which every validator made from it holds.

Context: R-CONDA-017 had the shard index kept in the rendition cache. A shard and a file of a virtual need more than the index's bytes:
the member each name is taken from and whether the subdir lists it. The claims that keep a member away are not part of a member's state.

| Option | For | Against |
|---|---|---|
| (a) The choice (each name's member, the hashes, the rendered index) kept per replica in a bounded cache of 200,000 names under the members' states; every reuse asks again the claims the choice asked, and a changed answer makes the choice again (chosen) | A shard and a file find their member without reading any index; a claim counts at the next request, as Helm's and APK's merges do | Each replica makes its own choice once per change; a choice over conda-forge's linux-64 reads its stored shard index |
| (b) The index in the rendition cache, the choice made again for each shard and file | Shared between replicas | Every shard request reads every member's index |
| (c) The choice made at every request | Nothing kept | The cost of (b) for the index too |

**Choice:** (a). **Applied in the spec:** R-CONDA-017.

### Q-CONDA-52 · A virtual's classic index is merged at the request until the built index replaces it

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-10) — selected from the options below; it stands until the
owner objects. Built: `handleVirtualRepodata` of [handlers_virtual.go](../../../internal/formats/conda/handlers_virtual.go).

Context: R-CONDA-018 builds a virtual's classic index by a job (Q-CONDA-15), package CONDA-9; CONDA-10 lands before it. conda before
26.5.0 reads only the classic index.

| Option | For | Against |
|---|---|---|
| (a) The members' classic indexes streamed through R-CONDA-018's merge while the answer is sent, each record kept from the member R-CONDA-017 takes its name from, kept for no one (chosen) | A client without shards reads the virtual now, with the same choice as the shard index; the merge holds names and hashes, never a record | Each request reads every member's classic index twice; seconds of CPU over conda-forge's linux-64 (H-4122, closed by R-CONDA-018's build in CONDA-9) |
| (b) `404` until CONDA-9 | No cost | conda before 26.5.0 refuses the channel |

**Choice:** (a). **Applied in the spec:** R-CONDA-017, R-CONDA-018; H-4122. Since CONDA-9 the merge runs in R-CONDA-018's build;
a request merges only where the build does not serve its caller ([Q-CONDA-57](#q-conda-57--the-build-serves-the-callers-of-its-members-any-other-request-is-merged)),
and since GAP-53b its merge is kept within the cache's bound (Q-CONDA-60750).

### Q-CONDA-53 · A caller's narrower read hides a chosen name and brings no other member's in

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-10) — selected from the options below; it stands until the
owner objects. Built: `vview.reads` of [handlers_virtual.go](../../../internal/formats/conda/handlers_virtual.go).

Context: a caller may read a member only for some names (R-AUTHZ-005); the member's own indexes show such a caller its names alone
(Q-CONDA-37, Q-CONDA-47).

| Option | For | Against |
|---|---|---|
| (a) One choice for every caller; of the names chosen from a member, the caller sees those that member's indexes show it (chosen) | A narrower read never makes a later member's package appear under a name a local holds (the dependency confusion R-CONDA-017 stops); one choice serves everyone | A caller who may not read a local's name does not get the remote's builds of it either |
| (b) A choice per caller over the names it may read | The caller gets a remote's builds of a name it may not read in the local | A grant decides which member's package a client installs under one name; a choice per caller and request |

**Choice:** (a). **Applied in the spec:** R-CONDA-017.

### Q-CONDA-54 · One job per repository builds the subdirs its requests named

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-9) — selected from the options below; it stands until the
owner objects. Built: `IndexJobArgs`, `RequestBuild` and `Reindex` of [build.go](../../../internal/formatdata/conda/build.go).

Context: R-CONDA-018 named the key `index:<repository id>:<subdir>`; R-REPO-016 runs a reindex on `index:<repository id>` and promises that
a reindex and an automatic build of one repository never run at the same time.

| Option | For | Against |
|---|---|---|
| (a) The key `index:<repository id>`, the subdirs in the arguments; a request merges its subdir into the waiting job (chosen) | One key for the builds and the reindex, as Debian's; a reindex upgrades a waiting build; the job of every subdir of a repository is one | A subdir waits behind another's build; a subdir whose interval has not passed is asked for again by the job |
| (b) A key per subdir | Subdirs build in parallel | A reindex and a build of one repository can run at the same time; the reindex's `409` needs every subdir's key |

**Choice:** (a). **Applied in the spec:** R-CONDA-018.

### Q-CONDA-55 · A build is a blob named by a transient row, not an item

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-9) — selected from the options below; it stands until the
owner objects. Built: migration `00305_conda_builds.sql`, `PutBuild` of [build.go](../../../internal/formatdata/conda/build.go).

Context: R-CONDA-018 stored the build through the publication port (Q-STOR-182). That port publishes into a local or a virtual
repository and refuses a remote, whose own build R-CONDA-018 asks for too.

| Option | For | Against |
|---|---|---|
| (a) A row of `conda_builds` per repository and subdir that names the blob, with the fingerprint and the members it was built from; transient, a restore builds again (chosen) | One mechanism for a virtual and a filtered remote; the row says what state the build is of; nothing for the item store, the trash or a copy to know | Not browsable as a file of the repository |
| (b) A generated item through the publication port | Browsable; Debian's mechanism | Refused for a remote; the fingerprint needs a row anyway |

**Choice:** (a). **Applied in the spec:** R-CONDA-018.

### Q-CONDA-56 · The build reads the members' stored states, never a caller's

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-9) — selected from the options below; it stands until the
owner objects. Built: `readStates`, `fingerprint`, `storedHeld` and `virtualBuild` of
[build.go](../../../internal/formats/conda/build.go), `condaBuildSource` of [wire_conda_index.go](../../../internal/app/wire_conda_index.go).

Context: a job has no request: no caller, no engine of a member, and no fill. R-CONDA-017's choice reads a remote member's documents
through its engine.

| Option | For | Against |
|---|---|---|
| (a) The request reads the remote members' indexes through their engines; the job reads what they stored (a local's rows, a remote's stored indexes), the members and claims of the repository model, and makes the choice with the request's code (`choice`, `part`, `pick`); one function names the state both read (chosen) | The choice is the shard index's; the request and the job agree on the state without a caller; a remote's names under rules come from its classic index, which the build merges anyway | A filtered remote's names come from its classic index, not its shards |
| (b) The request makes the choice and hands it to the job | The same names as the shard index | The choice of conda-forge's noarch is 25,000 names to store per request |

**Choice:** (a). **Applied in the spec:** R-CONDA-018.

### Q-CONDA-57 · The build serves the callers of its members; any other request is merged

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-9) — selected from the options below; it stands until the
owner objects. Built: `built`, `virtualBuilt` and `serveBuild` of [handlers_built.go](../../../internal/formats/conda/handlers_built.go).

Context: a caller's plan drops a member the caller may not read (R-REPO-019 step 4); its choice can take a name from a later member.

| Option | For | Against |
|---|---|---|
| (a) A request whose members are the build's is served the build, since Q-CONDA-8280 only where the caller reads each of them whole; any other request (a member it may not read, a read by name, a member left out, a read of Quader's own) gets the merge of the request (chosen) | No caller sees a record of a member it may not read; the build is one per state, not per caller | Such requests pay the merge per request (H-4130) |
| (b) A build per set of members | Every caller is served a build | Builds multiply with the groups of callers |
| (c) The build served to every caller, without the records of a member the caller may not read | One build | A name the build takes from that member stays taken from it, so the caller gets no later member's builds of it, which its own choice gives it |

**Choice:** (a). **Applied in the spec:** R-CONDA-018; H-4130. Since Q-CONDA-8280 a virtual's build is filtered for no one: a caller
whose read of a member depends on the name gets the merge of the request too, and the build is served to a caller who reads every member
whole. Q-CONDA-60750 says which merges are kept and with which `ETag`.

### Q-CONDA-59 · A match spec is read as conda's VersionSpec, and its python as PEP 440 per alternative

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-11) — selected from the options below; it stands until the
owner objects. Extended by Q-CONDA-52480. Built: [spec.go](../../../internal/formats/conda/version/spec.go),
[dependencies.go](../../../internal/formats/conda/dependencies.go), `Runtimes` of
[facts.go](../../../internal/formatdata/conda/facts.go).

Context: a dependency's range and a file's `python` are conda match specs; the end-of-life verdict reads a Python declaration as PEP 440
(R-VULN-056), and a version is at its runtime's end when every need is.

| Option | For | Against |
|---|---|---|
| (a) Quader's port of conda's VersionSpec (`,` before `\|`, a bare version exact, `.*` and `=` a prefix, `~=`, a pattern); each alternative of each live file's `python` one need in PEP 440 (`==3.10`, `==3.10.*`, `!=3.10.*`, the comparisons as written); a file without a bounded `python` and a spec that is not read declare nothing for the version (chosen) | The ranges answer as conda resolves; a version built for several Pythons is at its end only when all of them are; a version is never read narrower than it is, which could grade it ended when it is not | A spec outside the grammar is unknown (H-4150) |
| (b) The spec handed to the PEP 440 reader as written | No translation | `3.10.*` and `3.10` mean other things in PEP 440; `\|` is no PEP 440 |
| (c) Only the first file's `python` | One need | A version's other builds run on other Pythons |

**Choice:** (a). **Applied in the spec:** R-CONDA-023; [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-056; H-4150.

### Q-CONDA-60 · The cleanup's line is the first three numbers after the epoch, and an epoch is a line of its own

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-11) — selected from the options below; it stands until the
owner objects. Built: [cleanup.go](../../../internal/formats/conda/cleanup.go), `Numbers` of
[line.go](../../../internal/formats/conda/version/line.go); the kit's check 11.

| Option | For | Against |
|---|---|---|
| (a) Major, minor and patch the leading numbers of the first three components after the epoch, `0` for one missing or one that starts with a letter (`1.0rc1` is 1, 0, 0); a version with an epoch other than 0 in the line `epoch <n>` (chosen) | A rule "keep the newest of each minor" reads `2!0.1` apart from `0.1`, which conda orders after every version without an epoch | — |
| (b) No `VersionLiner` | Nothing to explain | The rules lose their conditions over the line |

**Choice:** (a). **Applied in the spec:** R-CONDA-023.

### Q-CONDA-61 · pixi's credential is the same `.netrc` line, and the publish by curl is a snippet of each client

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-11) — selected from the options below; it stands until the
owner objects. It narrows Q-CONDA-16's "pixi's store" for the setup. Built: [setup.go](../../../internal/formats/conda/setup.go).

Context: pixi reads `.netrc` as conda and mamba do and sent its Basic before any challenge [V-run]; `pixi auth login <host> --token
<token>` takes the token as an argument. None of the three clients uploads to a channel.

| Option | For | Against |
|---|---|---|
| (a) One `~/.netrc` line for all three, `login quader`, the host without its port (requests, curl and rattler look a line up by the host name alone), written with `printf`; the publish `curl --config -` with the user on standard input, offered under each client (chosen) | No token in a command line, a process list or a shell history; one setup for three clients; the format needs no client of its own for an upload | The token lies in `~/.netrc` in plain text, as for every format that uses it |
| (b) `pixi auth login --token` for pixi | pixi's own store, a keyring where there is one | The token stands in the command line |
| (c) curl as a fourth client | A tab of its own | A client needs an install, and curl installs no conda package |

**Choice:** (a). **Applied in the spec:** R-CONDA-021.

### Q-CONDA-62 · about.json's facts are the version's attributes; its dependencies are the union of its files' depends

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-11) — selected from the options below; it stands until the
owner objects. Which file's facts the version has, and where each file's are kept: Q-CONDA-52490. Built: `declareVersion` of
[hooks.go](../../../internal/formats/conda/hooks.go), `attributesOf` and `describe` of
[view.go](../../../internal/formats/conda/view.go), `Dependencies` and `PutVersionFacts` of
[facts.go](../../../internal/formatdata/conda/facts.go).

Context: a version is every file of its name and version (Q-CONDA-33); each file brings its own `about.json` and `depends`.

| Option | For | Against |
|---|---|---|
| (a) The facts of a file's `about.json` (summary, description, license, home, `dev_url`, `doc_url`, each bounded, a link only `http` or `https`) are written into the version's `attributes`, index.json's license before about.json's; the files are read from `conda_records` at the page; the dependencies and the runtime are read from the live files' records at a commit, a removal that leaves files and a restore (chosen) | No migration; the search reads the summary from the attributes as Cargo's reads its description; the rows follow the files the indexes list | One file speaks for the version |
| (b) A table of facts per file | Each file's own facts | A migration and a join for every list |

The dependencies are the names and version parts of the files' `depends`, each once; a virtual package (`__glibc`, a name CEP-26 refuses)
is none, and `constrains` name none: they bound a package another dependency brings.

**Choice:** (a). **Applied in the spec:** R-CONDA-005, R-CONDA-022, R-CONDA-023.

### Q-CONDA-63 · channel_alias is the repository's address cut by the template function `formatbase`

Status: **Decided by the development agent** on 2026-12-17 (package CONDA-11) — selected from the options below; it stands until the
owner objects. Built: `formatBase` of [setup.go](../../../internal/formats/setup.go), unit
`TestR_CONDA_021_TheFormatBaseOfARepositorysAddress`.

Context: `channel_alias` named `<base>/api/conda/upstream` (Q-CONDA-17), and `custom_channels`, `mirrored_channels` and `[mirrors]`
name it since Q-CONDA-73; a template sees the repository's address and no other.

| Option | For | Against |
|---|---|---|
| (a) A template function of every format, `formatbase`, that drops the address's last two segments; the template adds the project upstream; at a Bastion the alias and the mirrors are left out (chosen) | One function, no field of `SetupData` for one format; the guide reaches it too | — |
| (b) A field of `SetupData` with the project upstream's address | The API computes it once | A field every format carries for one |

**Choice:** (a). **Applied in the spec:** R-CONDA-021.

### Q-CONDA-64 · A version's files are a table of their own, and its depends a group per distinct list of its files

Status: **Decided by the development agent** on 2026-12-18 (package CONDA-12) — selected from the options below; it stands until the
owner objects. *Superseded in part on 2026-12-18* by [Q-CONDA-66](#q-conda-66--a-versions-depends-name-the-shared-entries-once-and-each-builds-own-after-them):
the depends and constrains show the shared entries once; the table **Files** and the checksums stand. Built: `condaFileRows`, `condaDependencies` and `condaFileHashes` of
[conda-facts.ts](../../../web/src/app/views/packages/conda-facts.ts), the conda table of
[package-version-view.html](../../../web/src/app/views/packages/package-version-view.html). Tests: `conda-facts.spec.ts` (web unit, 2
cases, under 0.1 s).

Context: a version is every file of its name and version, one per subdir and build (Q-CONDA-33), and each file names its own depends: a
build for Python 3.11 needs another `python` than one for 3.12.

| Option | For | Against |
|---|---|---|
| (a) A table **Files** with **Subdir**, **Build** and **Published**, the MD5 behind the checksums button beside the SHA-256 and SHA-1; depends and constrains one group where every file names the same list, else one per distinct list named by its files (chosen) | A reader finds the build for the machine by its subdir and build; one list where the files agree, each build's own where they differ | Three groups for three builds that all differ |
| (b) The generic table of paths, and the depends of the first file | Nothing to build | `linux-64/acme-geo-2.4.1-py311_0.conda` is all a row says, and another build's needs are not shown |
| (c) A file's depends folded into its row | Each file's own list beside it | Twelve depends per row make the table a column of lists |

**Choice:** (a). A depends that names a virtual package (`__glibc`, `__osx`) is shown and never linked: no channel holds one.
**Applied in the spec:** R-CONDA-022.

### Q-CONDA-66 · A version's depends name the shared entries once and each build's own after them

Status: **Decided by the development agent** on 2026-12-18 (package FIX-4) — selected from the options below; it stands until the owner
objects. Supersedes the part of [Q-CONDA-64](#q-conda-64--a-versions-files-are-a-table-of-their-own-and-its-depends-a-group-per-distinct-list-of-its-files)
about the depends and constrains. Built: `condaDependencies` of [conda-facts.ts](../../../web/src/app/views/packages/conda-facts.ts).
Tests: `conda-facts.spec.ts` (web unit, 3 cases, under 0.1 s); the render `package-version-conda-details`.

Context: builds of one version differ mostly in their Python pins. Under Q-CONDA-64 three builds that name the same eleven entries and
another `python` show three groups of twelve, the eleven three times.

| Option | For | Against |
|---|---|---|
| (a) One plain list where every file names the same; else the entries every file shares under `depends · every file`, then per group of files whose other entries are the same only those, named by the files' subdir and build (chosen) | Each entry stands once; what differs per build is what a reader looks for | A build's whole list is read from two groups |
| (b) One group per distinct list, each whole (Q-CONDA-64) | A build's list in one place | The shared entries repeated per build |
| (c) One list of every entry, each marked with the builds that name it | One list | A mark on most lines; pins of different builds interleave |

**Choice:** (a). The same for constrains. **Applied in the spec:** R-CONDA-022.

### Q-CONDA-65 · An unverified file carries a badge under its name

Status: **Decided by the development agent** on 2026-12-18 (package CONDA-12) — selected from the options below; it stands until the
owner objects. Built: [conda-unverified-mark.ts](../../../web/src/app/views/packages/conda-unverified-mark.ts), the member `unverified` of a
file of the view data (CONDA-11). Tests: `conda-facts.spec.ts`, `conda-unverified-mark.spec.ts`; the render `package-version-conda-unverified`, which marks a file of the
profile's local version in the browser, since the profile's remote fetches nothing.

| Option | For | Against |
|---|---|---|
| (a) **Not checked**, a warning badge under the file's name, its tooltip saying that no upstream record named it and that a client that pinned its checksum checks it, in a local repository that nothing confirmed its checksum when it was fetched and that it was copied from a remote (chosen) | The mark stands at the file it is about, in the plain view | — |
| (b) The property `conda.unverified` in the properties block alone | Nothing to build | Only a reader of a version's properties finds it |

**Choice:** (a). **Applied in the spec:** R-CONDA-022.

### Q-CONDA-68 · A caller whose read depends on the name fills a remote's indexes and shards when it may fill the remote anywhere

Status: **Decided by the development agent** on 2026-12-18 (package CONDA-14, the owner's "H-4111 einplanen" of 2026-12-17) — selected from
the options below; it stands until the owner objects. Built: `remoteFilter` of [filter.go](../../../internal/formats/conda/filter.go),
`formats.Request.WithRepositoryFill` of [route.go](../../../internal/formats/route.go), `populate.on` of
[formathost/remote.go](../../../internal/formathost/remote.go). Tests:
`TestR_AUTHZ_008_AFillOfADocumentOfEveryNameIsDecidedForTheCallerAnywhereInTheRepository`,
`TestR_AUTHZ_008_AFillForACallerWhoseReadDependsOnTheNameIsDecidedAnywhereInTheRepository` (unit), integration `condaremote`.

Context: the populate check of R-AUTHZ-008 was asked on the path of the index or the shard, which names no package; a grant by name
matches no such path, so such a caller got `404` where the remote had stored nothing (H-4111). An index lists every name, so no one name
can be asked before it is fetched.

| Option | For | Against |
|---|---|---|
| (a) For a caller with a filter, the check of a path in no package is asked on the repository, the coordinate of "anywhere in this repository" (R-AUTHZ-005, [Q-API-549](../api-and-ui.md#q-api-549--anywhere-in-this-repository-is-the-check-without-package-and-path)); a package file stays decided on its name (chosen) | One coordinate the decision point already answers; the session cookie, `cache_fill: false`, the Bastion's anonymous caller and `cacheFillAction` refuse as before; what the caller is served stays the filter's | `read` and `deploy` are each asked anywhere, not for one name (H-4166) |
| (b) A shard on its name, the index on the repository | The shard's check names the package it fills | The rendering under rules fetches shards of names the caller may not read for the index it asked; two coordinates for one kind of document |
| (c) The check on the path, as before | Nothing to build | Name-scoped grants on a remote read only what others fetched (H-4111) |

**Choice:** (a). The format marks the request (`WithRepositoryFill`, [ADR-319](../../decisions.md#adr-319--the-format-contract-gains-the-paths-named-by-their-digest-the-package-of-a-pass-through-query-and-the-extra-hosts-of-an-upstream));
the host's populate check decides a path in no package on the repository level and records the fill at its path. A caller who reads every
name keeps the check of the path. **Applied in the spec:** R-CONDA-015; H-4111 closed.

### Q-CONDA-71 · The mamba case cuts the snippet's `mirrored_channels`

Status: **Superseded by [Q-CONDA-73](#q-conda-73--the-setup-names-a-preset-only-while-it-is-on-each-name-in-custom_channels)**
(the development agent, 2026-12-18): the snippet of an installation whose presets are off names none, so case 3 runs it whole and holds
that it names nothing of the project upstream. It was decided by the development agent on 2026-12-18 (package CONDA-13) — selected from
the options below.

Context: mamba 2.9.0 loads the channel `mirrored_channels` names beside the repository's [V-run], and the snippet's names the preset
repository `upstream/conda-forge`, which the e2e installation has switched off, as every new installation does (R-REPO-068); with the
block mamba fails on "Subdir conda-forge/noarch not loaded!". The set may contact no public channel, and conda-forge's preset is a remote
of one.

| Option | For | Against |
|---|---|---|
| (a) The case runs the snippets as rendered, cuts the block after holding that it is there, and the gap is H-4169 (chosen) | The case shows what mamba does with Quader's indexes; a change of the snippet changes the case; the installation stays as every new one is | The block itself runs in no case |
| (b) The case points the preset `conda-forge` at the stub and switches it on | The snippet runs whole | The test changes an installation-wide repository and hides that the snippet fails while the preset is off |
| (c) The case changes mamba's snippet (Q-CONDA-17) | The plain path works on a new installation | A decision of the setup's, not of the e2e set: without the block a Miniforge installation's own mirrors of conda-forge reach the internet again |

**Choice:** (a). **Applied in the spec:** R-CONDA-021, R-CONDA-025.

### Q-CONDA-72 · The e2e set publishes by the test's `PUT`, not by `curl` in the pod

Status: **Decided by the development agent** on 2026-12-18 (package CONDA-13) — selected from the options below; it stands until the
owner objects. Built: `publish` of [conda_test.go](../../../test/e2e/conda_test.go).

Context: Miniforge's image has no `curl` [V-run]; none of the three clients publishes to a channel (Q-CONDA-4), and the publish snippet's
text is held by the unit tests of R-CONDA-021, its route by the integration tier (R-CONDA-008, R-CONDA-019).

| Option | For | Against |
|---|---|---|
| (a) The test sends the snippet's request, a `PUT` of the file with the token as Basic's password through the virtual (chosen) | Nothing added to the image; the cases start from the file the deploy target holds | The snippet's `curl` runs in no e2e case |
| (b) curl installed into the image | The snippet runs as written | A package fetch from Ubuntu's archive in every build of the image, for a request the integration tier holds already |

**Choice:** (a). **Applied in the spec:** R-CONDA-025.

### Q-CONDA-73 · The setup names a preset only while it is on, each name in `custom_channels`

Status: **Decided by the development agent** on 2026-12-18 (the rework of CONDA-13, at the orchestrator's decision that a snippet points
a client at a preset only where the preset is on) — selected from the options below; it stands until the owner objects. It revises
Q-CONDA-17's option (a) and supersedes Q-CONDA-71. Built: [setup.go](../../../internal/formats/conda/setup.go),
[guide/configure.md](../../../internal/formats/conda/guide/configure.md), `UpstreamOn` of [setup.go](../../../internal/formats/setup.go)
read by [setup_upstream.go](../../../internal/api/v1/setup_upstream.go); unit `TestR_CONDA_021_APresetThatIsOffIsNamedNowhere`,
`TestR_CONDA_021_TheSetupNamesAPresetThatIsOnAndReadable`; case 3 of `TestR_CONDA_025_FiveClientCases`.

Context: a setup snippet must work on every installation (the plain path first), and a new installation has every preset off
(repositories-and-proxy.md R-REPO-068). Q-CONDA-17's snippets pointed every client at `upstream/conda-forge` whatever its state: with the
preset off, a stock Miniforge (its own `channels: [conda-forge]`) failed in conda ("UnavailableInvalidChannel … The repository is
disabled.") and in mamba ("Subdir conda-forge/noarch not loaded!") [V-run, 2026-12-18] (H-4169). No other format's setup knew whether a
preset is on; the API now reads it for a format whose text names `.UpstreamOn`: a preset repository of the format in the project upstream
that is switched on, not being deleted and not closed, and that the snippets' client may read (the reader for snippets with the reader's
credential, an anonymous caller for snippets without one), so a snippet works for its reader and tells nobody of a preset they could not
list. `channel_alias` is one setting for every name: it cannot send `conda-forge` to its preset while `bioconda` stays the client's, and it
sends every name without a preset (`-c pytorch`) to a repository that does not exist.

| Option | For | Against |
|---|---|---|
| (a) For each of `conda-forge` and `bioconda` whose preset is on: conda's and mamba's `custom_channels` at the project upstream, mamba's `mirrored_channels` of conda-forge, pixi's `[mirrors]`; a preset that is off is named nowhere (chosen) | Per preset, as the presets are switched; a name without a preset stays the client's; conda and mamba read `custom_channels` alike [V-run] | One more setting per preset; while conda-forge's preset is on mamba loads it on every command, as Miniforge's own `channels` makes it do anyway |
| (b) `channel_alias` while every preset a name reaches is on, else nothing | One line, as before | conda-forge on and bioconda off names neither; every other bare name still fails while it is written |
| (c) `channel_alias` while conda-forge's preset is on | One line | `-c bioconda` fails while bioconda's preset is off, and every other bare name fails |

**Choice:** (a). While its preset is off a client reads conda-forge and bioconda where it would without Quader, from conda.anaconda.org;
a configuration written while a preset was on still names it after an administrator switches it off, and the guide's troubleshooting
says to write the setup again. The fact is the contract's `SetupData.UpstreamOn` ([architecture.md](../architecture.md) Q-ARCH-1353,
[ADR-717](../../decisions.md#adr-717--the-format-contract-gains-the-preset-repositories-a-setup-may-name)). **Applied in the spec:**
R-CONDA-016, R-CONDA-021, R-CONDA-025; H-4169 closed.

### Q-CONDA-74 · A virtual decides its members for a caller whose read depends on the name anywhere in each member

Status: **Decided by the development agent** on 2026-12-18 (package CONDA-VN) — selected from the options below; it stands until the
owner objects. Built: `Classify` of [routes.go](../../../internal/formats/conda/routes.go) marks an index and a shard
(`formats.PathInfo.NameFiltered`, Q-CONDA-75), the engine decides a member of such a plan anywhere in it (`memberCoordinate` of
[virtual/engine.go](../../../internal/virtual/engine.go), [authorization.md](../authorization.md) Q-AUTHZ-456), and `virtualView` of
[virtual.go](../../../internal/formats/conda/virtual.go) makes its members' requests fetch so (`formats.Request.WithRepositoryFill`). Tests:
`TestR_AUTHZ_009_AMemberIsDecidedAnywhereInItForADocumentTheFormatFiltersByName` (unit), integration
`TestR_CONDA_017_ACallerWhoReadsSomeNamesIsServedThoseNamesOfEveryMember`.

Context: measured on 2026-12-18 (integration `condavirtual`, a caller who reads the virtual and two names of a local and a remote member):
the shard index and the classic index listed no name, a shard and a file of a readable name of either member were `404`, and the remote
asked its upstream nothing. The plan decided each member's read on the index's path, which names no package; a grant by name matches no
such path, so both members were left out before the filter of Q-CONDA-37 and Q-CONDA-47 could show their names.

| Option | For | Against |
|---|---|---|
| (a) The format marks the plan; the engine decides a member's read and fill of a path in no package anywhere in it, and the format filters each member's names as the member does (chosen) | A virtual serves what its members serve the caller directly; one mark for the populate check and the plan; the route keeps the path | A remote member's fill is asked anywhere, as directly (H-4166) |
| (b) The format plans with an empty path, as npm's and NuGet's searches do | No change of the engine | The route's patterns and claims would be asked of an empty path; a remote member's fetch still needs the mark |
| (c) Leave it | Nothing to build | A caller whose grants name packages cannot install through a Conda virtual at all |

**Choice:** (a). A caller who reads every name of a member is decided as before; one who reads nothing of a member is refused there
anywhere too, so the member takes no part and its upstream is not asked. **Applied in the spec:** R-CONDA-017.

### Q-CONDA-75 · The resolution explanation of an index or a shard decides the members as the request does

Status: **Decided by the development agent** on 2026-12-18 (package CONDA-VN) — selected from the options below; it stands until the
owner objects. Built: `NameFiltered` of `formats.PathInfo` ([route.go](../../../internal/formats/route.go)), set by `Classify` of
[routes.go](../../../internal/formats/conda/routes.go) for each subdir's indexes and shards, read by the plan's descriptor
(`descriptorOf` of [formathost/virtual.go](../../../internal/formathost/virtual.go)) and by the explanation's (`resolutionDescriptor` of
[resolution_api.go](../../../internal/api/v1/resolution_api.go)). Tests: `TestR_REPO_019_TheResolutionExplanationDescribesAPathAsTheRequestPlansIt`,
`TestR_AUTHZ_009_AMemberIsDecidedAnywhereInItForADocumentTheFormatFiltersByName` (unit), the kit's check 3 of Conda and Cargo.

Context: Q-CONDA-74 first marked the plan through the request (`WithRepositoryFill`), which only the format's handler holds. The
explanation (`GET …/resolution?path=`, R-REPO-019) builds its descriptor from `Classify` alone, so for a caller who reads some names it
called both members of an index unreadable while the request used them.

| Option | For | Against |
|---|---|---|
| (a) `Classify` says it: `PathInfo.NameFiltered`, read where a descriptor is built (chosen) | One source for the request and the explanation; a path is described once, by the format | A contract addition (ADR-319's extension) |
| (b) The explanation asks the format's handler | No contract change | A handler serves, it does not describe; an explanation must not fetch or render |
| (c) Mark the existing `PathComputed` kind | No new field | Helm's `index.yaml` is `PathComputed` and is served unfiltered: its members would be decided anywhere |

**Choice:** (a). Cargo's search path is marked the same way (formats/cargo.md R-CARGO-014). **Applied in the spec:** R-CONDA-017,
[authorization.md](../authorization.md) R-AUTHZ-009 rule 2, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-019's
resolution explanation.

### Q-CONDA-76 · A file is refused when a member of its `index.json` would reach clients as something they read differently

Status: **Decided by the development agent** on 2026-12-23 (package SRF-CONDA-1) — selected from the options below; it stands until the
owner objects. It narrows Q-CONDA-27's accepted cost. Built: `ParseIndex` and `checkKinds` of
[record.go](../../../internal/formats/conda/condapkg/record.go), on `untrusted.CompactJSON` (Q-ARCH-1593).

Context: a member Quader did not know went byte for byte into the subdir's `repodata.json`, so whoever may deploy one name could make the
index unreadable for all of them (SR-022): with one byte that is no UTF-8 in one record, conda, mamba and pixi install nothing from the
channel [V-run]. A typed member of the wrong kind takes that package's name from pixi alone [V-run].

| Option | For | Against |
|---|---|---|
| (a) A text that is no UTF-8, half a surrogate pair, a member named twice and a member the clients type of another kind refuse the file; `url`, `urls` and `fn` are left out; every other member is kept (chosen) | The index stays readable; the publisher learns the member; a member of a later CEP still reaches the client | An unknown member that a later client types is not checked (H-4955) |
| (b) The members decoded and written again | Every upload passes | A changed value reaches the clients in silence, and a wrong kind still does |
| (c) Only the members Quader knows | A schema Quader controls | Q-CONDA-27's (b): a member a client needs is lost until Quader learns it |

**Choice:** (a). The kinds are those pixi 0.87.0 refused [V-run]: the eight members first planned, the elements of `depends` and `constrains`,
and `legacy_bz2_md5` and `legacy_bz2_size`. `null` for a list, which it refuses as well, says nothing and is left out. No record of the
five preset channels is refused by it [V-live]. **Applied in the spec:** R-CONDA-004, R-CONDA-005.

### Q-CONDA-77 · A record whose members do not say what its file name says is left out and counted

Status: **Decided by the development agent** on 2026-12-23 (package SRF-CONDA-1) — selected from the options below; it stands until the
owner objects. Built: `recordIdentity` of [merge.go](../../../internal/formats/conda/repodata/merge.go).

Context: which member a name comes from, a remote's rules and a caller's read are decided on a record's file name, and a client reads the
record's members. The merge compared the name alone and read it without regard to letter case, the last of two (SR-023): a record with
`"name":"a","Name":"b"` under a file name of `b` passed and was `a` to every client [V-run].

| Option | For | Against |
|---|---|---|
| (a) `name`, `version` and `build`, and `subdir` and `fn` where present, are compared by their exact names; a record that differs is left out and counted (chosen) | The rule of a file name that does not read, widened; one bad record costs itself | Only the log of the job that builds the index shows it (`logLeftOut` of [build.go](../../../internal/formats/conda/build.go)) |
| (b) The member's index is refused | Loud | One bad record of an upstream takes a whole channel away |

**Choice:** (a). `Name` beside `name` is another member and is not refused: no client reads it. A record that names a member twice does not
read (Q-ARCH-1593), since conda's two solvers take different ones [V-run], and is left out as well (Q-CONDA-36220). A shard is held to its name whole (Q-CONDA-42), because its
bytes cannot be changed. **Applied in the spec:** R-CONDA-018.

### Q-CONDA-79 · A remote reads a changed classic index to its end before it stores it

Status: **Decided by the development agent** on 2026-12-24 (package SRF-CONDA-2) — selected from the options below; it stands until the
owner objects. Built: `checkClassic` of [remote.go](../../../internal/formats/conda/remote.go) over `Reader.CheckAddresses` of
[address.go](../../../internal/formats/conda/repodata/address.go).

Context: the check of Q-CONDA-43 stopped at the first `info`, read without regard to letter case and the last of two members. A second
`info` behind the records, `base_url` named twice, or an empty `BASE_URL` beside it passed, and the stored bytes are what a client is sent
(SR-057).

| Option | For | Against |
|---|---|---|
| (a) The whole document at the fill, once per changed index (chosen) | Nothing unchecked is ever stored; a `304` costs nothing | 2.0 s of one core for conda-forge's `linux-64` [V-live] |
| (b) While it is sent | No wait at the fill | The client has the bytes before the verdict |
| (c) Always an index Quader writes | The members disappear, and H-4103 closes | 10 s of one core and a stored build for every channel; the upstream's bytes and validators are lost; a feature, not a fix |

**Choice:** (a), by a scan for the names alone. It takes every text that a colon follows for a name, whatever stands around it, so neither
the order of two members nor a document that is no JSON hides one from it (mamba 2.10.0 takes an address from one [V-run]); it refuses
what JSON does not write outside a text. Compacting every record as a build does took 3.0 s in the same run, and would refuse a channel for a record
that names something else twice. `info` alone is read strictly, by exact names, a name used twice refused at any depth (Q-ARCH-1593).
**Applied in the spec:** R-CONDA-013.

### Q-CONDA-80 · `base_url`, `url` and `urls` are addresses at any depth of an index or a shard

Status: **Decided by the development agent** on 2026-12-24 (package SRF-CONDA-2) — selected from the options below; it stands until the
owner objects. Built: [address.go](../../../internal/formats/conda/repodata/address.go), `holdShard` of
[remote_fill.go](../../../internal/formats/conda/remote_fill.go), `recordIdentity` of
[merge.go](../../../internal/formats/conda/repodata/merge.go).

Context: `base_url` is not the only member a client fetches from. mamba takes a record's `url`, or the first of `urls`, since 2.10.0, and
pixi a wheel's `url` in the section `v3`, of a classic index and of a shard
([the run](#an-index-that-names-another-place-for-its-files)).

| Option | For | Against |
|---|---|---|
| (a) The three names, by their exact spelling, at any depth, refuse a classic index and a shard unless empty (`""`, `null`, `[]`, `{}`); an index Quader writes leaves out a record with a `url` or `urls` of its own (chosen) | One rule for what clients read today and for the sections of a later CEP; no index of the five preset channels has one [V-live] | A name no client reads, deeper in one record, refuses the channel too |
| (b) `base_url` of `info`, `url` and `urls` of a record and of `v3` | Refuses only what a client follows today | The next section or client opens the hole again |
| (c) The record taken out of what the remote passes on | One record costs itself | The upstream's bytes change, and a shard no longer hashes to its name |

**Choice:** (a). `BASE_URL` or `URL` alone passes: no client reads it [V-run], and beside `base_url` it hides nothing, since names are read
exactly. No client followed a record's `url` in a shard; it is refused there as well, because mamba reads the same member of the classic
index. **Applied in the spec:** R-CONDA-012, R-CONDA-013, R-CONDA-018; H-4103.

### Q-CONDA-81 · The decoder of a `.conda`'s info member is charged to the replica's memory

Status: **Decided by the development agent on 2026-12-24** (package SRF-CONDAZSTD-1) — selected from the options below; it stands until the
owner objects. Since 2027-01-01 the shared decoder charges it, option (c)
([Q-ARCH-219300](../architecture.md#q-arch-219300--a-decoder-charges-what-it-is-about-to-allocate-by-itself)). Built: `ZstdCompressed` of
[tar_codec.go](../../../internal/formats/untrusted/tar_codec.go).

Context: most old packages cost a read under 1 MiB
([Q-ARCH-1598](../architecture.md#q-arch-1598--a-packages-zstandard-tar-is-held-to-the-window-its-content-needs)); one whose `info/` is
longer than the look costs 65 MiB (129 since Q-ARCH-7330); a package whose frame declares a large window costs the read that window, at
most 128 MiB (Q-ARCH-7330), where the refusal cost nothing.

| Option | For | Against |
|---|---|---|
| (a) The package reader charges what the decoder allocates, before it does (chosen on 2026-12-24) | No number of such reads passes the memory guard unseen | A read may wait, 2 s in a request and 30 s in a fetch, and end `503 server_busy` |
| (b) No charge | Nothing to build | What the decoders of reads at once allocate passes the memory guard unseen |
| (c) Every reader of the shared decoders charges (chosen on 2026-12-25) | The same rule for every format and index | A change of every format's read path; a package of its own |

**Choice:** (a), then (c). The wait ends with the request, not with the read's own 30 s, so a read that finds no room is the guard's `503` and not a
refusal of the file. A job is charged under a fetch's rule ([Q-ARCH-179560](../architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)). **Applied in the spec:** R-CONDA-004.

### Q-CONDA-82 · A `metadata.json` without a byte is read as format version 2

Status: **Decided by the development agent on 2026-12-24** (package SRF-CONDAZSTD-1) — selected from the options below; it stands until the
owner objects. It narrows Q-CONDA-25. Built: `checkMetadata` of [package.go](../../../internal/formats/conda/condapkg/package.go).

Context: conda-package-handling before 1.8.0 added the file to the zip before it had flushed it. 126 of 171 files taken from Anaconda's
main channel hold it so [V-live].

| Option | For | Against |
|---|---|---|
| (a) Exactly zero bytes is version 2; anything else is checked as before (chosen) | What the tool wrote; conda, mamba and pixi install it [V-run] | One more accepted shape |
| (b) The member is not read | As conda-package-streaming and rattler do [V-doc] | Gives up a check that costs no real file anything |
| (c) It stays refused | None | Most old files of a preset stay unusable |

**Choice:** (a). The three members, their names and the checks of the info member are unchanged. **Applied in the spec:** R-CONDA-004.

### Q-CONDA-83 · No index Quader serves names another channel

Status: **Decided by the development agent** on 2026-12-24 (package SRF-CONDARELATIONS-1) — selected from the options below; it stands
until the owner objects. It amends Q-CONDA-8 and Q-CONDA-9. Built: `rewriteInfo` of
[shards.go](../../../internal/formats/conda/repodata/shards.go), `FindRelations` of
[relations.go](../../../internal/formats/conda/repodata/relations.go).

Context: a channel may name others that a client reads beside it, by a path from its own address (CEP-42 [V-doc]). prefix.dev's bioconda
says `"base": "../conda-forge"` [V-live, 2026-12-24]. On Quader's address that path leads to whatever repository has the key, and
`../../<x>/<y>` into another project. The five presets' channels name none [V-live].

| Option | For | Against |
|---|---|---|
| (a) Pass it on | The upstream's bytes; right among the presets of the project upstream, whose keys are the channels' names | Elsewhere the upstream picks a repository of the installation by its key; the same remote stops saying it under a delivery rule or for a narrower read |
| (b) Leave it out of every index (chosen) | One answer for every class, caller, rule and client; what `base_url` of a shard index already gets | Who uses such a channel names the other one too |
| (c) Refuse the index, as for `base_url` | Loud, little code | Takes a public channel from every client for a member that names no file |
| (d) Rewrite the path to the repository that has the named upstream | Keeps its meaning | The index would depend on the caller and on other repositories' settings; a second way to combine channels beside the virtual repository and its claims |

**Choice:** (b). The path was written about the upstream's host and is not true on Quader's. Access is not at stake: the caller's own read
decides at the other repository. What decides is that an untrusted document would choose repositories of the installation, and their order,
that neither the administrator nor the user named. The member goes by its exact name and whatever its value, so one of a wrong kind keeps
no client from the channel. A list of the members `info` may hold was not taken: it would drop members nobody has examined. An upload cannot
set the member: `info` is Quader's. One such member, a channel's detectors, has been examined since and passes (Q-CONDA-87). **Applied in
the spec:** R-CONDA-006, R-CONDA-012, R-CONDA-013; H-5001.

### Q-CONDA-84 · A classic index loses its channel relations while it is sent

Status: **Decided by the development agent** on 2026-12-24 (package SRF-CONDARELATIONS-1) — selected from the options below; it stands
until the owner objects. Built: `serveClassic` of [handlers_remote.go](../../../internal/formats/conda/handlers_remote.go), `writeCut` of
[relations.go](../../../internal/formats/conda/relations.go).

| Option | For | Against |
|---|---|---|
| (a) A copy without the member while it is sent, `.zst` compressed again (chosen) | The store keeps what the upstream sent; every other byte stays; only an index that names channels pays | A compression per answered `.zst`, seconds in R-CONDA-013; no `Content-Length` |
| (b) `.zst` answers `404` for such an index | No compression | The client loads seven times the bytes |
| (c) The build of R-CONDA-018 | A length, no cost per request | A job and a blob per subdir; `removed` and members Quader does not know are lost; the index lags (R-CONDA-018) |
| (d) Cut before it is stored | Nothing per request | A copy stored under an older rule stays until the upstream changes; the stored digest is no longer the upstream's |
| (e) The shard index alone | Nothing to build here | The two forms disagree, and a client without shards still follows |

**Choice:** (a). Only a client that reads no shards asks for the document, and a `304` compresses nothing. **Applied in the spec:**
R-CONDA-013.

### Q-CONDA-85 · A replica keeps which files a classic index lists

Status: **Decided by the development agent** on 2026-12-24 (package SRL-CONDACACHE-1) — selected from the options below; it stands until
the owner objects. It is the counterpart of Q-CONDA-40 for an upstream without a shard index. Built: `classicRecord` and `listedFiles` of
[classic_files.go](../../../internal/formats/conda/classic_files.go). The bound of all indexes and the reading per file of a large one are
replaced by [Q-CONDA-28080](#q-conda-28080--what-a-kept-reading-of-a-conda-index-is-keyed-by-and-weighs) and
[Q-CONDA-28100](#q-conda-28100--a-classic-index-past-one-reading-is-kept-in-parts); the 250,000 files stay the bound of one reading.

Context: a file that is not stored is held to its record (R-CONDA-014). Without a shard index the stored classic index was decompressed and
read up to that record for every file, and to its end for a name it does not list. Anaconda's channels, three of them presets, have no
shard index [V-live].

| Option | For | Against |
|---|---|---|
| (a) Keep of each record the hash of the file's name, the `sha256` and the size, by repository, subdir and stored digest; requests that arrive during the read wait for it; at most 250,000 files of one index and 1,000,000 of all per replica, the index used least recently dropped first (chosen) | One read per change and replica, whatever is asked for; never stale, no setting | 64 bytes a file, 16 MB an index and 64 MB at most; the first file waits for the whole read |
| (b) One read at a time per index | No memory | One caller's invented names hold up every other install |
| (c) Ask the engine's negative cache before the gate | A repeated missing name is cheap | A new name is not; the order changes for every format |
| (d) Document it | No code | Every package of an honest install pays a scan |

**Choice:** (a). It removes the repeated work instead of queueing it. A document the reader refuses at a record answers for the records
before it, as a scan does.

A read charges 160 bytes a record to the replica's memory guard and gives them back when it ends
([Q-ARCH-1080](../architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)): the growing
list holds its old and its new array for a moment. Without room the answer is `503 server_busy` and nothing is kept.

Measured on the development machine with Anaconda's `main` of 2026-12-24:

| Subdir | Files | A scan to the end, before, per file | The read, once per change | Kept |
|---|---|---|---|---|
| `linux-64` | 180,554 | 0.8 s | 1.7 s | 11 MB |
| `win-64` | 166,124 | 0.7 s | 1.5 s | 10 MB |
| `linux-aarch64` | 131,024 | 0.6 s | 1.2 s | 8 MB |
| `osx-arm64` | 121,266 | 0.5 s | 1.1 s | 7 MB |
| `noarch` | 12,220 | 0.04 s | 0.1 s | 1 MB |

**Applied in the spec:** R-CONDA-014; H-5015.

### Q-CONDA-86 · What `info/` holds is bounded as a pass that keeps nothing, in both forms

Status: **Decided by the development agent** on 2026-12-24 (package SRF-CONDAINFO-1) — selected from the options below; it stands until the
owner objects. It amends the bounds of Q-CONDA-25 and Q-CONDA-26. Built: `readConda`, `infoMember` and `readTarBz2` of
[package.go](../../../internal/formats/conda/condapkg/package.go), test `TestR_CONDA_004_ALargeInfoIsRead`.

Context: a package may carry its test suite and its licence texts in `info/`. Three bounds of the reader refused such packages: 64 MiB of a
`.conda`'s info member, 10,000 entries, and the window of 64 MiB. Counted on 2026-12-24 in `linux-64` and `noarch` of Anaconda's `main`,
conda-forge and bioconda, by the sizes the files state and a sample read, `.conda` members alone; a `.tar.bz2` is held by the read's 30 s:
about 2,750 `.conda` files of 39 names, builds of transformers,
biopython, torchaudio and pytorch 2.8 to 2.12 among them [V-live].

*What holds the bytes of a `.conda`'s info member*

| Option | For | Against |
|---|---|---|
| (a) `StreamBytes` (2 GiB) and the 30 s deadline, as for a `.tar.bz2` (chosen) | One rule for one content in both forms; reads every file found; the walk holds nothing the old number protected | A file that fills the bound is read for as long as its decoder takes, at most the read's 30 s |
| (b) A higher number, 512 MiB or 1 GiB | One number changes | Two bounds for one content; it needs raising again |
| (c) Stop once the three files are read, or at a number, and keep what was found | No higher bound | Gives up Q-CONDA-25: a second `index.json` behind the stop goes unseen; `index.json` stands up to 152 MiB into the member [V-live] |
| (d) A ratio over the whole member | Bounds the work by the file's size | Members of real packages compress up to 216:1 [V-live]. The payload's pass, which refuses no package, holds the shared ratio ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)); this walk leaves it out |
| (e) Keep 64 MiB | Nothing to build | The packages stay refused |

*How many entries the walk passes*

| Option | For | Against |
|---|---|---|
| (a) 50,000 in both forms, a bound of the pass (`PassBounds`) (chosen) | 2.4 times the most seen, 20,928 | What the tar reader keeps of a name takes memory; it is charged to the request since [Q-ARCH-169330](../architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads) |
| (b) 10,000 | Nothing to build | pytorch 2.8 to 2.12 of Anaconda's `main` and every pytorch-tests stay refused |
| (c) 20,000 | Less heap | Below the most seen |
| (d) 100,000, as CRAN's and Conan's passes | One number for every pass | More memory at the bound; no package needs it |
| (e) Charge what is kept per entry | The number stops mattering | The names are the shared tar reader's, for every format: decided there ([Q-ARCH-169330](../architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads)) |

*The window above 64 MiB*

| Option | For | Against |
|---|---|---|
| (a) It stays, as a gap (chosen; closed since by [Q-ARCH-7330](../architecture.md#q-arch-7330--a-conda-package-and-the-malware-walk-are-read-with-a-window-of-up-to-128-mib)) | The package reader and the malware walk move together ([Q-ARCH-1598](../architecture.md#q-arch-1598--a-packages-zstandard-tar-is-held-to-the-window-its-content-needs)) | Seven files of conda 4.11.0 and 4.12.0 and 540 of pytorch-tests stay refused |
| (b) 128 MiB for the package reader alone | They are read | The scanner cannot read what the repository has just stored; an old package that states no size is charged 130 MiB instead of 66 |
| (c) 128 MiB for both, here | Complete | The scanner's pods are sized for 64 MiB; nothing of it is measured |

**Choice:** (a), (a) and (a). The 64 MiB protected no memory: the walk keeps three files and the names, and the decoder's window is bounded
and charged on its own. They bounded work, and the other form of the same package was allowed 2 GiB of it all along, with the slower
decoder. The bound of entries moves with it, or the same packages meet the next rule.

Read by Quader's reader on 2026-12-24 [V-live]: 99 files of 48 names from the three channels, chosen among those counted and their
neighbours.

| | Files |
|---|---|
| Read before and now | 35 |
| Refused before, read now | 57 of 30 names: 51 passed 64 MiB, 14 passed 10,000 entries |
| Refused, for the window alone | 7 |

The largest `info/` unpacks to 351 MiB in 20,928 entries (tensorflow-datasets 4.9.9), the longest read took 0.5 s, and a read charged 9 MiB
in the median and 66 MiB at most. Measured with files built to reach the bounds, on a busy development machine: 2 GiB in a `.conda` 1.7 s
and 9 MiB charged; 1 GiB in a `.tar.bz2` 9.6 s, as before. conda 26.9.4 installed transformers 5.3.0, biopython 1.88, pytorch 2.12.0, stir
5.2.0 and pytorch-tests 2.10.0 through a remote [V-run].

**Applied in the spec:** R-CONDA-004, [R-ARCH-028](../architecture.md#r-arch-028--resource-limits-for-untrusted-package-content); H-4050.

### Q-CONDA-87 · A remote passes on what its channel registers as detectors, and Quader writes none

Status: **Decided by the development agent** on 2026-12-24 (package SRF-CONDADETECT-1) — selected from the options below; it stands until
the owner objects. It answers what Q-CONDA-83 left open for one member. Built already: `rewriteInfo` of
[shards.go](../../../internal/formats/conda/repodata/shards.go), `CopyWithout` of
[relations.go](../../../internal/formats/conda/repodata/relations.go); pinned by `TestR_CONDA_012_TheUpstreamBasesAreRewritten` and
`TestR_CONDA_013_AClassicIndexNamesNoOtherChannel`.

Context: `virtual_package_detectors` names packages of the channel that a client may run to learn what the machine offers. It is a draft
([above](#client-behaviour-this-page-relies-on)); no channel looked at uses it.

| An index of | `virtual_package_detectors` |
|---|---|
| a remote, for a caller who may read every name, without a delivery rule | as the upstream sent it |
| a remote under a delivery rule, or for a caller whose read depends on the name | left out |
| a virtual or a local repository | none |

| Option | For | Against |
|---|---|---|
| (a) A remote passes it on, an index Quader writes has none (chosen) | The client fetches the detector through the same remote, under its rules and scans; no code on a draft | The same remote says it to one caller and not to another (H-5021) |
| (b) `info` is written from a list of known members | No member reaches a client unexamined | Every remote's classic index becomes a copy; each later CEP is broken until Quader learns it |
| (c) Cut it everywhere, as `channel_relations` | One answer | Takes a feature of the upstream from the plain remote, though it points nowhere outside the repository |
| (d) Carry and merge it in the indexes Quader writes | Works in every class | Built on a draft; a virtual would pick the program by the order of its members |

**Choice:** (a). `channel_relations` goes because it chooses other repositories of the installation. This member chooses nothing outside the
repository it stands in, and whether to run a detector is asked by the client. Where Quader writes the index, a registration could name a
package that a rule or the caller's read hides. **Applied in the spec:** R-CONDA-012, R-CONDA-013; H-5021.

### Q-CONDA-1590 · A local classic index is sent while it is written, and a virtual reads a local member's rows

Status: **Decided by the development agent on 2026-12-25** (package SRF-CONDARENDER-1) — selected from the options below; it stands until
the owner objects. **Built:** [index_classic.go](../../../internal/formats/conda/index_classic.go) (`held`, `writeClassic`, `eachClassic`),
`Rows` of [merge.go](../../../internal/formats/conda/repodata/merge.go), `ClassicPage` of
[store.go](../../../internal/formatdata/conda/store.go).

Context: the classic index of a local repository was rendered whole in memory, on every request once it was larger than the rendition cache
keeps, and a virtual rendered each local member whole for every merge. conda-forge's linux-64 `repodata.json` is 483,915,216 bytes
[V-live]; a local channel of that size held that per request.

**What bounds the memory**

| Option | For | Against |
|---|---|---|
| **(a) Send the index while it is written; merge a local member from its rows (chosen)** | The writer and the merge are streams already; the reader of its own rows holds nothing, so there is no size a publisher has to be held to | Past the bound a caller who reads some names gets no `ETag`: it would be the hash of a body already sent |
| (b) Sums per subdir and a refused upload, as Q-RPM-4250 | One rule for both formats | It would guard a bound that nothing here needs |
| (c) Charge the whole buffer to the replica's memory | Small | A large channel then waits or fails on every request |

**What a request holds: 32 MiB**, the largest rendition the cache keeps by default, so an index below it is answered as before and no kept
rendition is lost. That is about 67,000 files at the 498 bytes a record of conda-forge's noarch takes on average, about 33,000 at 1 KB
[derived from the sizes of 2026-12-17 in R-CONDA-007]. The compressed form is held to the same bound on its own: an index past it whose
`.zst` is below it keeps its length and its rendition. Such a `.zst` is compressed as a stream, so its bytes differ from one compressed
whole, and `RenderVersion` rose.

**How the rows are read**

| Option | For | Against |
|---|---|---|
| **(a) Pages of at most 1,000 records and about 1 MiB, each a statement of its own (chosen)** | No connection waits for a client (R-ARCH-019), and no statement of a request runs as long as its download | A commit between two pages gives an index of two revisions |
| (b) One statement read while the client is written to | One snapshot | A slow client holds a connection, and the bound of a request's statement cuts a long answer |

An index of two revisions lists each file once. It is sent with the validator of the first revision, which no later request finds current,
and is not kept. A build's two passes read the rows at two moments as well: its fingerprint is of the first, so the next request asks for
a new one (R-CONDA-018).

**The bounds of a merge.** `MaxMergedRecords` and `StreamBytes` guard what the merge keeps of a document it does not trust; of a row it
keeps nothing, so neither applies to a local member. The names are kept, so a local member's count toward `MaxMergedNames`, twenty times
those of conda-forge's noarch. A count kept per subdir would tell the publisher; it needs a table and is not built (H-5082).

**Choice:** (a) in each. **Applied in the spec:** R-CONDA-007, R-CONDA-010, R-CONDA-018; H-3303 (Helm's page), H-5082.

### Q-CONDA-1591 · A name whose shard Quader could not read back takes no further build

Status: **Decided by the development agent on 2026-12-25** (package SRF-CONDARENDER-1) — selected from the options below; it stands until
the owner objects. **Built:** `WriteShardWithin` of [shards.go](../../../internal/formats/conda/repodata/shards.go), `writeShard` of
[hooks.go](../../../internal/formats/conda/hooks.go), `nameFull` of [errors.go](../../../internal/formats/conda/errors.go).

Context: a name's shard is written whole at every commit of the name, and no bound held it. A Quader remote over the same channel reads a
shard of at most 64 MiB decompressed and 2,000,000 values (R-ARCH-028), so a larger one was written and could not be read.

| Option | For | Against |
|---|---|---|
| **(a) The commit refuses the shard its own reader would refuse (chosen)** | One pair of bounds for what is written and what is read; no kept sum, no table | A name can be full: its publisher deletes builds |
| (b) No bound | Nobody is refused | A commit's memory and time grow with the name, and no Quader reads the result |
| (c) A sum kept per name and checked before the file is read | The refusal comes sooner | A table and its upkeep for what the commit counts anyway |

**The room.** A record of conda-forge's `rich` takes 381 bytes and 30 values in its shard [V, the shard of 2026-12-17]. conda-forge's whole
noarch held 406,250 records of 24,416 names that day, about 17 a name; the largest record measured was 4,959 bytes. The largest shard of a
public channel was not looked for.

**What is not refused.** A deletion makes the shard smaller; a reindex writes what is there; a restore that a backup's replay repeats was
made at the source already (`ItemsEvent.Replay`).

**Choice:** (a). **Applied in the spec:** R-CONDA-008, R-CONDA-011.

### Q-CONDA-4620 · What an uploaded package says of itself names no place for a file

Status: **Decided by the development agent on 2026-12-25** (package SRF-CONDAPLACE-1) — selected from the options below; it stands until
the owner objects. It widens Q-CONDA-76's rule for `url` and `urls`. Built: `withoutAddresses` and `AddressMember` of
[address.go](../../../internal/formats/conda/condapkg/address.go); the check of a remote's indexes asks the same function
([repodata/address.go](../../../internal/formats/conda/repodata/address.go)).

Context: a record left out `url` and `urls` at its top alone. A remote refuses an index that names an address at any depth (Q-CONDA-80), so
one package could take a whole channel from every remote of it. No record of the 36 public indexes counted holds such a name at any depth
[V-live, 2026-12-24], nor does the `index.json` or `run_exports.json` of the nine packages of conda's own tools read for this [V].

| Option | For | Against |
|---|---|---|
| (a) `base_url`, `url` and `urls`, by their exact names, are left out at any depth of `index.json` and `run_exports.json` (chosen) | One rule for what is written and what is read; no upload is refused | A member a publisher wrote is missing from the index; the file keeps it |
| (b) The file is refused | The publisher learns of it | Refuses a package every client installs, for a member none of them needs |
| (c) The member that holds one is left out whole | No value reaches a client changed | Loses what stands beside the address, a group of `extra_depends` for one |

**Choice:** (a). **Applied in the spec:** R-CONDA-005; H-4103.

### Q-CONDA-12060 · The content of a conda package beside `info/` stays unread

Status: **Decided by the development agent** on 2026-12-27 (GAP-22b, not built) — selected from the options below; it stands until the owner
objects. It confirms Q-CONDA-26.

Context: H-4051. A `.tar.bz2` is one bzip2 stream, so a whole walk decodes the whole file, where the read to the end of `info/` takes a
fraction of a second [measured 2026-12-27]. The read runs in the upload's request and, at a remote, before the file's last bytes leave. The
largest `.tar.bz2` files of public channels would not be walked within the 30 s of R-ARCH-028 [computed from their sizes]. The pkg member
of a `.conda` is never opened (Q-CONDA-25).

| Option | For | Against |
|---|---|---|
| (a) It stays a limit; both forms are read as far as `info/` (chosen) | No real package is refused or slowed; one rule for both forms | H-4051 stays |
| (b) Every `.tar.bz2` is walked to its end | Every entry of that form held to the tar reader's rules | The largest real files are refused and other large ones slowed; a remote's client waits for the walk; a `.conda` stays as it is, so the gap moves to the other form |
| (c) Only a file below a size is walked | Little cost | The size is the file's own; nothing is closed |
| (d) A job after the store reads both forms and marks or withholds the file | No request waits | A job, a mark and a screen for a contradiction between two files of one publisher; the file is served until it is read, or every download waits |
| (e) A finding of the malware scanner's walk, which reads both forms whole | The read exists | The walk knows a blob, not a format; a new kind of finding; nothing where the scanner is off |

**Choice:** (a). A second `index.json` is its publisher's word as the first is, and no rule of Quader's reads the extracted one.
**Applied in the spec:** R-CONDA-004; H-4051.

### Q-CONDA-20050 · A commit's shard is charged before its transaction, and a streamed index's compressor before the status line

Status: **Decided by the development agent on 2026-12-28** (package SRF-CONDASHARDCHARGE-1) — selected from the options below; it stands
until the owner objects. **Built:** `chargeShard` of [upload.go](../../../internal/formats/conda/upload.go), `shardCharge` of
[hooks.go](../../../internal/formats/conda/hooks.go), `streamRoom` of [index_classic.go](../../../internal/formats/conda/index_classic.go),
`CompressorBytes` of [zstd.go](../../../internal/formats/conda/repodata/zstd.go).

Context: both are bounded (Q-CONDA-1590, Q-CONDA-1591) and were charged nowhere. A commit reads the name's records, writes them in the
shard's form and compresses the shard, all inside its transaction.

| Option | For | Against |
|---|---|---|
| **(a) The upload counts the name's stored records and charges before the commit (chosen)** | No transaction waits for memory; nothing is charged twice | One indexed query more per upload; an upload of the same name that commits in between is not counted |
| (b) The hook charges where it reads | Every commit, a deletion and a restore included | The wait holds a connection and the repository's revision row, which every other commit of the repository waits for (as Q-COMPOSER-57) |
| (c) No charge | Nothing to build | The heap gate sees the memory one garbage collection late |

**What is charged.**

| Work | Charge |
|---|---|
| A commit's shard | 3 bytes per byte of the name's records, 512 per record, and the compressor |
| The compressor of up to 64 KiB | 2 MiB |
| The compressor of more, or of a stream | 19 MiB |
| A shard index, read or written (Q-CONDA-111830) | five times its decompressed bytes while it is read, twice its own size and the compressor while it is written, for a local, a remote and a virtual repository |

Each charge lies above what a run on a development machine held.

A name of ordinary size costs 2 MiB while its commit runs. An index sent as `.zst` holds its 19 MiB until the client has read it. A job
is charged alike. **Choice:** (a). **Applied in the spec:** R-CONDA-008, R-CONDA-010; H-5188.

### Q-CONDA-20060 · The connection test reads the shard index and holds the places it names to the remote's hosts

Status: **Decided by the development agent on 2026-12-28** (package SRF-SHARDHOST-1) — selected from the options below; it stands until
the owner objects. **Built:** [probe_stage.go](../../../internal/formats/conda/probe_stage.go); `ProbeAnswer.MayReach` is handed to a
format's own stages too ([probe_own.go](../../../internal/proxy/upstream/probe_own.go)).

Context: the test read the classic index alone. A channel whose shard index names a host the remote may not reach passed it, and every
client then got `502 foreign_host_denied`.

| Option | For | Against |
|---|---|---|
| (a) A stage `index` that reads `noarch`'s shard index, judges both bases, and asks one shard where they lie on a further host (chosen) | The test fails where a client would, and names the host and the setting | At most two requests more; another subdir's index could name another host |
| (b) The same over every subdir | Nothing is left out | A request for each subdir, for what channels name alike |
| (c) The hosts of known channels in a list | No request | Wrong for every channel not in it |

**Choice:** (a). The files' host is judged and not asked: no address of a file is known without a shard's records. What the stage holds of
the index is charged to the memory guard before it is built (ADR-939): five times the decompressed size.
**Applied in the spec:** R-CONDA-016.

### Q-CONDA-28080 · What a kept reading of a conda index is keyed by and weighs

Status: **Decided by the development agent on 2026-12-28** (package SRF-FORMATCACHE-1) — selected from the options below; it stands until
the owner objects. It applies [Q-ARCH-72510](../architecture.md#q-arch-72510--what-a-format-keeps-parsed-of-a-stored-document-lives-in-one-cache-of-the-core)
to this format. **Built:** [readings.go](../../../internal/formats/conda/readings.go).

Context: the format kept shard indexes, classic files and choices in three caches of its own, bounded by counts of names and files. The
replica's reading cache weighs bytes, so each reading has to say what it holds.

| Reading | Made from | Key beside the document's digest | Weight |
|---|---|---|---|
| `shard-index` | a remote's stored shard index | the subdir | 128 bytes a name, and the name |
| `classic-files` | a remote's stored classic index | the subdir, the form (`.json`, `.zst`) and the part (Q-CONDA-28100) | 64 bytes a file |
| `classic-names` | a remote's stored classic index | the subdir and the form (`.json`, `.zst`) | 16 bytes a name, and the name |
| `choice` | the members of a virtual repository | the digest is of the members' states and the subdir (Q-CONDA-51) | 240 bytes a name, the name, 48 bytes an answer of the claims, and the rendered index |

Every reading weighs 256 bytes for itself besides.

| Option | For | Against |
|---|---|---|
| **(a) Weights by the sizes of the types and their maps, held against a measured heap once (chosen)** | A weight costs a walk over the names; the figures are in one place | An estimate: a map holds more just after it grew |
| (b) The bytes of the stored document | Nothing to compute | A compressed index says little of what its reading holds |
| (c) The charge of the read | One number for both | The read holds more than what stays of it |

**Choice:** (a). The repository is not part of a key, so the remotes of one channel share a reading. The read of a shard index is charged
to the replica's memory guard before it is decoded, those of a classic index as they grow.

`classic-names` (2026-12-31, package SRF-SHADOWCONFIGBATCH-1) serves the shadowing check, which asks name by name. One question for many
names would change the contract and every format with a name server for what one index of one format needs. The reading holds at most as
many names as a virtual repository's merge takes, 500,000; an index of more is scanned up to the name at every question.

**Applied in the spec:** R-CONDA-014, R-CONDA-016, R-CONDA-017. Tests: `TestR_CONDA_012_AKeptShardIndexWeighsItsBytes`,
`TestR_CONDA_016_TheNamesOfAClassicIndexWeighTheirBytes`.

### Q-CONDA-28090 · A virtual's choice is bounded in names, charged while it is made and kept within the readings' budget

Status: **Decided by the development agent on 2026-12-28** (package SRF-FORMATCACHE-1, SRF-CONDACHOICE-1) — selected from the options
below; it stands until the owner objects. **Built:** `choice`, `part` and `pick` of [virtual.go](../../../internal/formats/conda/virtual.go),
`choosing` of [readings.go](../../../internal/formats/conda/readings.go).

Context: the choice of R-CONDA-017 reads the names of every member. The merge of R-CONDA-018 bounds the names it takes; the choice bounded
those of a remote's classic index alone, and charged nothing.

| Option | For | Against |
|---|---|---|
| **(a) The merge's bound of names for the choice too, all members together; the making charged to the memory guard; the choice kept in the reading cache (chosen)** | One number for the names of a subdir seen through a virtual repository; no rule at the upload | A local repository may store more names than a virtual one can show (H-5082) |
| (b) A bound of names a subdir at the upload | Stops it at the source | A new refusal of an upload, for a repository no virtual one may ever read |
| (c) The members past the bound left out | An answer | An index that lacks a member without a word |

**Choice:** (a). Past the bound every read of the subdir through the virtual repository answers `503 unavailable` with the sentence the
classic index gives: "The members' indexes hold more package names or records than Quader merges into one." It is a fact of the
repository's members, not a failure of an upstream. Without room in the replica's memory the answer is `503 server_busy`, as at every
charge. A choice above the budget is made for each request that needs it.

**Applied in the spec:** R-CONDA-017, R-CONDA-018; H-5082. Test: `TestR_CONDA_017_AChoiceIsBoundedAndCharged`.

### Q-CONDA-28100 · A classic index past one reading is kept in parts

Status: **Decided by the development agent on 2026-12-28** (package SRF-FORMATCACHE-1, GAP-96) — selected from the options below; it stands
until the owner objects. **Built:** `classicRecord`, `partOf` and `readListed` of
[classic_files.go](../../../internal/formats/conda/classic_files.go).

Context: one reading holds at most 250,000 files (Q-CONDA-85), so that one read has a bound. An index with more was read again for every
file that was not stored.

| Option | For | Against |
|---|---|---|
| **(a) 16 parts by the hash of the file's name, each read when a file of it is first asked for and kept as a reading of its own (chosen)** | The bound of one reading stays; a part leaves the cache alone; nothing changes for a smaller index | The index is read once a part, at most 16 times a change, in place of once |
| (b) A larger bound of one reading | One read | One read holds and charges as much more, and the next larger index passes it again |
| (c) All parts filled in one read | One read | It holds what (b) holds |
| (d) A file on the replica's disk | No memory | A second store with its own bound and clean-up for a rare index |

**Choice:** (a). Which file falls to which part follows from its name alone, so a file is found, or found missing, in one part. A part that
passes the bound itself is read per file, as before (H-5015).

**Applied in the spec:** R-CONDA-014; H-5015. Test: `TestR_CONDA_014_AnIndexPastOneReadingIsKeptInParts`.

### Q-CONDA-36150 · A filtered index is kept under the caller's read set

Status: **Decided by the development agent on 2026-12-28** (package GAP-53a) — selected from the options below; it stands until the owner
objects. **Built:** `callerView` and `remoteFilter` of [filter.go](../../../internal/formats/conda/filter.go), `viewedIndex` of
[handlers_remote.go](../../../internal/formats/conda/handlers_remote.go), [kept.go](../../../internal/formats/conda/kept.go), on
[Q-ARCH-80570](../architecture.md#q-arch-80570--a-callers-read-of-a-repository-is-a-value-a-rendition-key-can-carry).

Context: a caller whose read depends on the name gets a remote's indexes filtered (Q-CONDA-47). Each was made at each request and kept for
no one: the shard index was rendered before a `304` could be answered, the classic index had no `ETag`. Quader asks
for a revalidation of these indexes on every use (R-CONDA-006, R-CONDA-007).

| Where a filtered index is kept | For | Against |
|---|---|---|
| **(a) The rendition cache, the validator the key's hash (chosen)** | A `304` on every replica from the key alone, whatever the index's size; counted in `cache.rendition_bytes`, least recently used out first | An index past the cache's bound is filtered at each download |
| (b) The cache of what formats keep parsed (Q-ARCH-72510) | None over (a) | Bytes for a client would push readings out |
| (c) A stored document per read set | Any size, kept over a restart | A table, a bound, a clean-up and a job for it, and grants written into a format's rows |

| What the key names a caller's names by | For | Against |
|---|---|---|
| **(a) The fingerprint of the read set, whose own evaluation filters the index (chosen)** | Known before a name is read; one fingerprint is one filter, so a kept index is what the caller's own render would give; it moves with a grant, a group, a level, a token scope and an exposure rule | Two wordings of the same names are two entries; a caller without a read set has no key |
| (b) The fingerprint, with `MayRead` as the filter | No change of what filters | Sharing would rest on two code paths agreeing |
| (c) The digest of the names shown | Shared exactly where the names are the same | Every name is decided, and a classic index read, before the lookup |
| (d) The subject and the grants' epoch | Simple | No two users share, and each change of any grant empties it |

**Choice:** (a) and (a). The key holds the source (the stored document's digest with the rules' fingerprint, or the build's digest), the form,
the endpoint with its exposure, the render versions and the read set. Nothing is invalidated: a change of any of them is another key.

| A request of such a caller | Answer |
|---|---|
| `If-None-Match` names the key's `ETag` | `304`; no index is opened |
| The rendering is kept | It, with its length |
| It is not, and fits what a request holds of an index (32 MiB, and an eighth of the cache's budget to be kept) | Rendered once for every request that waits for it, kept, sent |
| It does not fit, or the replica has no memory free to hold it | Filtered while it is sent, with the `ETag` and without a length; the key is marked for at most the cache's hour, so that the next request does not try to hold it |
| The scope states no read set | Made for the caller: the shard index with the `ETag` of its bytes, the classic index without one. Nothing is kept |

Held and streamed bytes come from one writer and one compressor, so the strong `ETag` holds for both. The caller's own fetch comes before
the shared filtering (Q-CONDA-44240).

A virtual repository's indexes are kept by the same table, under the caller's reads of all its members (Q-CONDA-60750).

**Applied in the spec:** R-CONDA-013, R-CONDA-015; H-4044.

### Q-CONDA-44240 · What a filtered index needs of the upstream is fetched by each caller for itself

Status: **Decided by the development agent on 2026-12-28** (package SRF-READSETVALIDATOR-1) — selected from the options below; it stands
until the owner objects. **Built:** `viewedIndex` of [handlers_remote.go](../../../internal/formats/conda/handlers_remote.go), `serve` of
[kept.go](../../../internal/formats/conda/kept.go). The classic index follows the join's rule since 2026-12-29 (package SRF-READINGWAITER-1).

Context: callers of one read set share one filtering (Q-CONDA-36150). Under a rule that decides a version, the shard index it filters needs
shards the remote may not have stored; a stored classic index whose object is lost is fetched again when it is opened. Whether a fetch is
allowed is decided for the caller that makes it (R-AUTHZ-008).

| Option | For | Against |
|---|---|---|
| **(a) Each caller reads and fetches the remote's rendition for itself; the callers share the filtering alone (chosen)** | An answer to a fetch is its caller's by construction; a rule every format can follow | Callers who ask at the same moment render the remote's rendition once each, until the first has kept it, as callers who read every name do |
| (b) The rendition cache gives a waiter no error of the render it waited for | Holds for every key | Every format's failing render would run once per waiter. Built since, for an error that is the rendering request's own ([Q-ARCH-1360](../architecture.md#q-arch-1360--the-rendition-cache-renders-a-key-once-while-in-flight-and-keeps-its-bound-of-an-eighth)) |

**Choice:** (a) for the fetches the format makes; the join's rule for a read of the stored index. No caller is answered with another caller's
refusal.

| | Each caller for itself | Shared by the callers of a read set |
|---|---|---|
| The shard index | The key's `ETag`, a `304`, a kept index; else the remote's rendition, with its fetches | The filtering of those bytes |
| The classic index | The key's `ETag`, a `304`, a kept index; else the stored index, or the build under rules, is looked up | The filtering while it is read from the storage, by the request that renders |

The render of a classic index opens the stored bytes twice, as it is read in two passes. A lost object is fetched again there, by the
request that renders ([Q-REPO-203](../repositories-and-proxy.md#q-repo-203--a-document-found-lost-when-its-bytes-are-read-is-filled-again-once-and-served-only-with-the-digest-the-request-read)),
and the callers who wait share the index, whose bytes are those of the digest in the key. An error that is that request's own answers it
alone, and the next caller renders (Q-ARCH-1360). An error of the bytes answers everyone.

A virtual repository keeps to the same: the view, the choice and each remote member's classic index are looked up by each request before the
shared rendering, which filters and merges (Q-CONDA-60750).

**Applied in the spec:** R-CONDA-015.

### Q-CONDA-36220 · A record of a classic index that does not read costs only itself

Status: **Decided by the development agent on 2026-12-29** (package GAP-51b) — selected from the options below; it stands until the owner
objects. **Built:** `Reader` of [repodata.go](../../../internal/formats/conda/repodata/repodata.go), `Unread` and `form` of
[unread.go](../../../internal/formats/conda/repodata/unread.go), `Merge` of [merge.go](../../../internal/formats/conda/repodata/merge.go),
`listedFiles` of [classic_files.go](../../../internal/formats/conda/classic_files.go), `logLeftOut` of
[build.go](../../../internal/formats/conda/build.go).

Context: one record above 256 KiB, one that names a member twice or one that is no object refused the whole index: a build failed and the
old one stayed, and a remote without shards answered `502` for every file whose record came later. Alpine's and RPM's lists lose only
the entry ([Q-APK-8170](alpine.md#q-apk-8170--an-entry-of-an-upstreams-index-that-does-not-read-costs-only-itself),
[Q-RPM-9710](rpm.md#q-rpm-9710--an-entry-of-an-upstreams-lists-that-does-not-read-costs-only-itself)).

| Option | For | Against |
|---|---|---|
| **(a) The record is left out of what Quader reads and writes, and counted in the log; a remote without rules passes its upstream's index on with it (chosen)** | Every other file is listed and held to its record; the stored bytes stay the upstream's (Q-CONDA-9) | The upstream's index names a file Quader does not check |
| (b) The index is refused whole | Quader lists all or nothing of an index | One bad record costs the channel |
| (c) A larger bound of a record | No new rule | Every reader holds more, and the next larger record is the same gap |

**Choice:** (a). The bounds of the document are checked before a record counts as left out:

| Whose fault | What |
|---|---|
| The record's | Above 256 KiB as written, a name used twice, a text that is no UTF-8, no object, a file name above 1 KiB |
| The document's | `StreamBytes`, `JSONDepth`, 2,000,000 records and 500,000 names of a merge, the memory of a read, an end inside a record, what is not JSON, an address of its own (Q-CONDA-80), `info` or a section twice, an index with records of which none reads |

- **A record above its bound** is passed over without being held, and its brackets, commas and texts are held to JSON meanwhile, so that it
  ends where it ends and takes no record behind it with it.
- **Its file name still counts** for the names a member holds, as with Q-CONDA-77: a virtual repository serves no other member's files
  of that name in its place, and the shadowing check finds it.
- **What a client sees**: an index Quader writes (a virtual repository's, a remote's under rules or for a caller who reads some names)
  does not list the file. A remote's index without rules is the upstream's, the record included. The file itself, asked for by its
  path, is stored and marked `conda.unverified` (Q-CONDA-41, H-4042).
- **The log** names the count and the first reason: a warning of the read that keeps a remote's files (Q-CONDA-85), once per changed index and
  replica, once more a part for an index kept in parts, and of the job that builds an index. The connection test shows both for noarch's
  index of a channel without a shard index (Q-CONDA-109750). A merge at the request (H-4130), the catalogue and the fill name neither.

Three `current_repodata.json` of conda-forge on disk (`linux-64`, `noarch`, `osx-arm64`; 263,943 records) read to the same records as before,
none left out, in about the same time (1.00 s after 0.95 s) [V, measured once on 2026-12-29].

**Applied in the spec:** R-CONDA-007, R-CONDA-013, R-CONDA-014, R-CONDA-016, R-CONDA-018, Q-CONDA-77, H-4042; closes the gap of one record
above 256 KiB.

### Q-CONDA-52480 · A match spec is read with its parentheses and its build, and a pattern's Python is what its versions start with

Status: **Decided by the development agent on 2026-12-29** (package GAP-60) — selected from the options below; it stands until the owner
objects. It extends Q-CONDA-59. **Built:** `ParseSpec`, `cutBuild`, `Alternatives` and `PatternPrefix` of
[spec.go](../../../internal/formats/conda/version/spec.go), `pythonNeeds` and `pep440Of` of
[facts.go](../../../internal/formatdata/conda/facts.go).

Context: a spec with parentheses was read as unknown, and so was one that names its build after a `=` (`=*=cuda*`), a form conda-forge's
packages use often. A pattern answered for a range, but a version whose `python` was one declared no runtime.

| Option | For | Against |
|---|---|---|
| **(a) The spec is a tree of `\|` and `,`; a range is asked of the tree, a runtime of its alternatives, 20 at most; the build is left out; a pattern is written for PEP 440 as the whole components before its first `*` (chosen)** | Every form has one reading; the cost is that of the text for a range and bounded for a runtime; a runtime is never read narrower than it is | A pattern's runtime is read wider than it is |
| (b) Every spec as the list of its alternatives | One form for both | The list can double with every pair of parentheses |
| (c) A pattern declares no runtime, as before | Nothing is read wider | A version that runs on Python 2 alone (`2.*.18`) is not shown as at its end |

**Choice:** (a).

| Written | Read as |
|---|---|
| `(<1.20\|>=1.26),!=1.27` | Below 1.20 or from 1.26 on, and not 1.27; `,` binds before `\|` outside parentheses |
| `=1.8.*=cuda*`, `1.8.*=cuda*` | `1.8.*`; the build is ignored, as it is after a space |
| `=1.8=py_0` | Exactly 1.8: a version named with its build is no prefix |
| `python 3.*.1` | For a range, a version the pattern matches; as a runtime `==3.*` |
| `python *.1` | As a runtime nothing: the pattern names no start |

The text of a dependency stays as the package writes it, on the screens too. The runtimes stored before are read again by the task describe
(`Reader` 2 of [runtimes.go](../../../internal/packages/runtimes/runtimes.go)).

**Applied in the spec:** R-CONDA-023, Q-CONDA-59; narrows H-4150.

### Q-CONDA-52490 · A version has the facts of its newest live file that has any, and each file's are kept with its record

Status: **Decided by the development agent on 2026-12-29** (package GAP-60) — selected from the options below; it stands until the owner
objects. It settles for Q-CONDA-62 which file speaks for the version. **Built:** `declareVersion` of
[hooks.go](../../../internal/formats/conda/hooks.go), `VersionFacts` of [facts.go](../../../internal/formatdata/conda/facts.go), the column
`facts` of `conda_records` ([00399_conda_file_facts.sql](../../../internal/meta/postgres/migrations/00399_conda_file_facts.sql)).

Context: the commit of a file with facts wrote them over the version's, and nothing kept a file's own: a removed file's summary, license and
links stayed on the page and in the search, and a restored file's did not come back.

| Option | For | Against |
|---|---|---|
| **(a) A column of the file's row; a commit, a removal and a restore write the version's attributes from the live file stored last that has facts (chosen)** | One rule for the three; the lists and the search read the version alone, as before | A file's description, at most 16 KiB, is stored once more per file |
| (b) The files left are opened again at a removal | Nothing more is stored | A removal of many files reads as many packages from the storage inside its transaction |
| (c) The facts go into the stored record | No column | The record is what an index lists of the file, and `about.json` is no part of it (CEP-36) |

**Choice:** (a).

| After | The version has the facts of |
|---|---|
| A publish or a remote's fill | the file stored, or the one before it when the file has none |
| A removal, to the trash or for good | the newest of the files left; none when no file left has any |
| A restore | the restored file, unless a file stored after it has its own |

**Applied in the spec:** R-CONDA-005, R-CONDA-023, Q-CONDA-62; closes the gap of a version's facts after a removal.

### Q-CONDA-36240 · A first publish asks the upstream for its subdir's index where the remote stored none

Status: **Decided by the development agent** on 2026-12-29 (package GAP-20) — selected from the options below; it stands until the owner
objects. Which subdirs are asked: Q-CONDA-8170. **Built:** `ServesName` and `NameIndexes` of [shadow.go](../../../internal/formats/conda/shadow.go).

Context: by Q-CONDA-49 the shadowing check read stored indexes alone. A remote nobody had used yet answered "not served" for every name,
and a `deploy` holder's first upload of a public name passed. Alpine asks the upstream for the upload's directory
([Q-APK-53340](alpine.md#q-apk-53340--a-first-publish-asks-the-upstream-for-its-directorys-index-where-the-remote-stored-none)).

| Option | For | Against |
|---|---|---|
| (a) Where no index of the upload's subdir is stored, a probe of each of its indexes in the order a file's fetch reads them; the first that is there is fetched through the remote and stored, and its names decide (chosen) | The rule Alpine has; the shard index comes first, at conda-forge 0.6 MB for `linux-64` and 1 MB for `noarch`; of a subdir the upstream lacks nothing is stored, and the replica remembers the absence (Q-REPO-8170) | The first upload into a subdir waits for one fetch, without a shard index for the whole classic index; a name of another subdir is not found (answered by Q-CONDA-8170) |
| (b) `noarch` as well for an upload to a platform | A client reads both, and conda-forge lists more names in `noarch` than in `linux-64` | The check stores one index a publish ([ADR-940](../../decisions.md#adr-940--a-name-server-names-the-indexes-beside-a-published-path)): a second needs a change of the format contract; two fetches within the 10 s |
| (c) Every subdir | Finds a name anywhere, also for an upload to `noarch` | A fetch per platform at one upload |

**Choice:** (a). The fill is the system's, `system:mirror`: the publisher needs no cache-fill right, and its budget pays nothing. A stored
index of any age counts as read; since [Q-REPO-192010](../repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)
it is renewed first where it is past its period. A change of the configuration asks as a publish of the first file the local member holds of each name
([Q-REPO-8360](../repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings); until 2026-12-29 it read stored indexes alone).
The names of a shard index come from the reading a client's request keeps (`shard-index`, Q-CONDA-28080): while the replica keeps that reading a further check
decodes nothing; so do the names of a classic index (`classic-names`). An error of opening or reading a stored index in the check is that check's
own: a request that waited for the same reading reads for itself
([Q-ARCH-1360](../architecture.md#q-arch-1360--the-rendition-cache-renders-a-key-once-while-in-flight-and-keeps-its-bound-of-an-eighth)).
A channel whose index the remote refuses (H-4103) leaves the name open: a holder of `manage` uploads it, or claims it.

**Applied in the spec:** R-CONDA-016, R-REPO-048; H-4110.

### Q-CONDA-8170 · A name's first publish has `noarch`, the platforms Quader knows and its own subdir read

Status: **Decided by the development agent** on 2026-12-29 (package GAP-20) — selected from the options below; it stands until the owner
objects. **Built:** `checkedSubdirs` and `unreadSets` of [shadow.go](../../../internal/formats/conda/shadow.go). Which platforms, since the
reading of public channels on 2026-12-31: [Q-CONDA-109760](#q-conda-109760--the-shadowing-check-compares-a-name-with-noarch-and-eleven-platforms).

Context: only a name's first publish is compared with the remote members (R-REPO-048), and a virtual repository then takes the name whole
from one member (R-CONDA-017), so that comparison has to cover every subdir the upstream serves. A channel names no small list of its
subdirs: `channeldata.json`, the one document that lists them, is 24,160,860 bytes at conda-forge.

| Option | For | Against |
|---|---|---|
| (a) Whatever the upload's subdir: `noarch`, the six platforms of the catalogue and the upload's own, each where the remote stores no index of it (chosen) | The comparison is whole for a name the upstream lists in one of the seven; a constant cost per remote, paid once; one list for the catalogue and the check | The very first upload at a remote waits for all of these indexes; a channel that lacks one of the seven is asked for it again once the replica's note has run out; a channel whose host answers `401` or `403` for a subdir it lacks leaves every first publish undetermined (Q-CONDA-8240) |
| (b) A name is first per subdir | One fetch per new subdir | A team's first build for a further platform of a name the upstream lists would be refused, against R-REPO-048 |
| (c) A closed set of subdirs at the upload | No open set to compare | Refuses a subdir outside the set, which CEP-26 allows and a channel may carry |
| (d) The channel's own list, `channeldata.json` | Every subdir of a channel that has the file | 24 MB at conda-forge, more than the seven shard indexes together; a channel need not have it |

**Choice:** (a). The upload's own subdir is asked too, since a channel may serve a platform outside the catalogue's. Four subdirs are asked at
a time within the check's 10 s; what a try fetched stays stored.

**Applied in the spec:** R-CONDA-016, R-REPO-048; H-4110. Tests: `TestR_CONDA_016_AFirstPublishHasEverySubdirRead` (unit), `condavirtual`
(integration).

### Q-CONDA-8240 · An upstream's `401` or `403` for a subdir's indexes leaves a first publish undetermined

Status: **Decided by the development agent** on 2026-12-29 (package SRF-SHADOWDOUBT-1) — selected from the options below; it stands until the
owner objects. Superseded for `403` by [Q-REPO-153590](../repositories-and-proxy.md#q-repo-153590--a-folder-the-upstream-refuses-counts-as-missing-only-with-a-later-read-of-the-same-upstream); `401` stays undetermined.

Context: a name's first publish has `noarch`, the six platforms of the catalogue and its own subdir read (Q-CONDA-8170). A channel's host may
answer `401` or `403`, not `404`, for a file it does not have, and it answers a credential it refuses in the same way. The answer does not
tell the two apart.

| Option | For | Against |
|---|---|---|
| (a) Undetermined, as every answer that is neither "there" nor "missing" (chosen) | Fails closed: a credential the upstream refuses never counts as "no such subdir" | At such a channel every first upload of a new name is `503` for who may only upload, for as long as it lacks one of the seven subdirs |
| (b) Conda reads a `401` or `403` for an index as missing (`RefusalReader`) | The upload passes there | A refused credential, or one that may not read a subdir, would read as absence and the name would pass uncompared |
| (c) The remote names the subdirs of its channel | The administrator states what the channel has | A setting, and what is left out is not compared |

**Choice:** (a). The hold of [Q-REPO-8240](../repositories-and-proxy.md#q-repo-8240--a-directory-the-check-could-not-settle-is-not-asked-for-again-for-the-time-its-answer-named)
keeps Quader from asking again at every try; it does not change the answer. A holder of `manage` uploads the name, or claims it. **Applied in
the spec:** R-CONDA-016; H-5208.

### Q-CONDA-60830 · A remote does not tell Anaconda that its terms were accepted

Status: **Decided by the owner on 2026-12-29**: "Option 1 · Nichts senden" (GAP-79), chosen from the options below. Nothing is
built for it.

Context: a person confirms Anaconda's terms in Quader before a remote uses Anaconda's channels (R-REPO-062, Q-CONDA-13). The header H-4048
names would state to Anaconda that they were accepted. The question was whether such a remote sends it.

| Option | For | Against |
|---|---|---|
| (a) Nothing is sent (chosen) | Quader states nothing to a third party in the operator's name; no request marks the installation; nothing to build | If Anaconda comes to require the header, it refuses a remote that sends none |
| (b) Every remote whose terms were confirmed in Quader sends it | Works without a further act, should Anaconda require it | The person confirmed the terms in Quader and made no statement to Anaconda; the confirmation has to be stored with the repository, and earlier ones made again |
| (c) As (b), only where an administrator switches it on in the remote's advanced settings | A person decides on the statement | A setting that is not needed today; the same storage as (b) |

**Choice:** (a). Why:

- **The header is a statement to a third party in the operator's name.** A person should make it, not Quader with every request.
- **Quader holds less than the header states.** A confirmation is the audit event `repository.upstream_terms.accepted` and the record the
  remote keeps of its latest one (R-REPO-062): who, when, the preset, the address and date of the terms (`recordTerms` of
  [terms.go](../../../internal/repository/terms.go)).
- **The same header in every request would mark the installation.**
- **It is not needed today.** If Anaconda comes to require it, (c) is what is built then.

The decision is about what Quader sends by itself. The headers a person writes on a remote of their own (R-REPO-036) stay as they are.

**Applied in the spec:** R-CONDA-016, H-4048.

### Q-CONDA-69390 · A refused form of a subdir's index is passed over, and is missing only with a proof

Status: **Decided by the development agent** on 2026-12-29 (package SRF-INDEXFORMREFUSED-1), selected from the options below; it stands
until the owner objects.

Context: a subdir has up to three indexes, of which a channel needs one. A host may answer `403`, not `404`, for a path it does not have.
The engine reads a `403` as the refusal of the remote's credential (R-REPO-029); this decides what it says of one form among several.

| Option | For | Against |
|---|---|---|
| (a) Go on to the subdir's next form after a refusal; a client's request for the refused form is `404` only with the proof that another form of the subdir is read (chosen) | A channel whose index reads well delivers its packages; a credential the upstream refuses still shows as itself, since then no form is read | One more request for the subdir's other form at the first refusal |
| (b) The format reads a `403` as missing (`RefusalReader`) | Smallest | A refused credential would read as an empty channel, and the absence would be remembered in the shared negative entry |
| (c) The refusal of a form is the answer for the subdir | Nothing to tell apart | A form a channel need not have decides over one it has |

**Choice:** (a). The proof is an index of the same subdir: fetched now, or a copy stored within its period, read with the remote's
credential when it was stored. An upstream that stops accepting the credential therefore reads as a missing optional index for at most that
period (`metadataTtlSeconds`), then as the refusal; a package file not yet stored shows the refusal at once.

| Who reads | After a refusal of a form | The refusal is the answer |
|---|---|---|
| the gate of a package file, the catalogue; the classic index for a client's `repodata.json` or a virtual repository's merge | the next form, a stale copy included | when no form asked is found |
| a client's request for a shard index, a shard or `repodata.json.zst`; the shard index of a virtual repository's member | absent, while another form is stored and within its period or was fetched now | when the others are stale, refused or missing |
| a client's request for `repodata.json`, the form every client falls back to, itself refused | nothing | always |

- A *refusal* is a `403` without `Retry-After`. A `401`, a `403` with it, every other failure and a form the remote itself refuses end the
  reading.
- **A reading of several subdirs** (the catalogue's seven; the subdir and `noarch` of a virtual repository's remote member) skips a subdir
  whose every form is refused, as one the upstream does not have, if another subdir was read in the same reading: one form of its index
  was answered by the upstream now, or is stored within its period. A copy past its period, one an invalidation covers (R-REPO-045) or one
  the upstream deleted is alone no such proof. The reading ends first (`discover.Folders`); where no subdir was read, the first refusal is the answer of the catalogue and
  leaves the member out of the view. The catalogue remembers it ([Q-CUR-18550](../remote-curation.md#q-cur-18550--the-catalogue-remembers-a-folder-the-upstream-refuses-or-does-not-have)); a
  virtual repository's view does not. The answer does not name the skipped subdir.
- **A skipped subdir shortens a lookup's or a download's answer and never empties it.** Where the read subdirs have nothing of the name a lookup asks for, or of
  the version a download asks for, the refusal is the answer and not "not found". A search answers what it read.
- **A search or a lookup asks once** where subdirs were refused and the others are stored copies past their period or invalidated, since it
  renews none: one request for the smallest copy the upstream did not delete, conditional where the copy has a validator, within the
  catalogue's budget (`discover.Confirming`). `200` or `304` is the proof; `403`, `404` or `410` is none, and the refusal stays the answer; any other error ends the reading. It stores nothing, and the
  stored copy is what is shown.
- **What a refusal costs.** A search or a lookup asks every subdir in every form: at most 21 requests of the catalogue's budget,
  three forms of seven subdirs. A stored form costs none, and the one request for a stale copy takes its place. A subdir the
  upstream refuses or lacks in every form is asked for again only after its note's end (Q-CUR-18550). A lookup of a name the read subdirs do
  not have is the refusal each time and is not kept.
- A form passed over is noted in the replica's memory for `notFoundTtlSeconds`, for the remote's `serving_version` (`formats.RefusedForms`,
  at most 4,096 notes): the engine keeps no memory of a `403`, and each package file would cost a request for the refused form. The proof
  is asked for each time, which costs no request while the other form is within its period. A noted form without a proof is asked for again.
  An answer of the upstream ends the note; a cache view, a failure and a stale copy do not.

**Applied in the spec:** R-CONDA-012, R-CONDA-013, R-CONDA-016, R-CONDA-017; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-029;
[architecture.md](../architecture.md) R-ARCH-008, R-ARCH-032
([ADR-951](../../decisions.md#adr-951--the-forms-of-an-index-an-upstream-refuses-are-noted-in-one-type-of-the-contract)).

### Q-CONDA-60770 · A copy is an upload by another road: the files' rows are copied in the database, and its shards' memory is taken at once or not at all

Status: **Decided by the development agent on 2026-12-29** (package GAP-60) — selected from the options below; it stands until the owner
objects. It supersedes Q-CONDA-38. **Built:** `OnItemsCopied` of [copy.go](../../../internal/formats/conda/copy.go), `CondaCopyRecords` of
[conda.sql](../../../internal/meta/postgres/queries/conda.sql), `ChargeNow` of [workmem.go](../../../internal/workmem/workmem.go).

Context: the platform links a copy's files to the stored content and runs the target's copier in the copy's transaction (R-STOR-019,
[Q-STOR-741](../storage.md#q-stor-741--a-copied-items-format-rows-are-written-by-the-targets-format-from-the-sources-rows-decided-there-as-a-publish)).
A conda file needs its record and its name's shard there. Since Q-CONDA-52490 the source's row holds all that was read of the file, so
Q-CONDA-38's reason, a read of the content inside the transaction, is gone. The shard's memory remains: an upload charges it before its
transaction (Q-CONDA-20050), and a copier runs only inside one.

| Option | For | Against |
|---|---|---|
| **(a) The copier copies the rows by one statement, writes each shard once (Q-CONDA-87330), and takes the shard's charge without waiting: without room the copy answers `503 server_busy` (chosen)** | No byte read, no record held in the replica but the name's own for its shard; the guard sees the memory; no transaction waits for it | A copy on a replica at its limit is refused at once, where an upload waits a moment for room |
| (b) The charge waits inside the transaction | Fewer refusals | A connection and the target's revision row are held meanwhile, which every commit of the repository waits for (Q-CONDA-20050) |
| (c) The platform asks the format for the charge before the transaction | A copy waits as an upload does | A new hook of the contract for one format, answered from rows that may have changed when the transaction begins |
| (d) No charge, as a deletion | Nothing to build | A copy of a version of many subdirs writes many shards unseen by the guard |

**Choice:** (a).

- **The version tells what the source's tells.** The rows are stored in the order the source stored them, a microsecond apart, so the file
  whose facts speak for the version (Q-CONDA-52490) is the same one. The attributes come from the target's own rows, never from the source's
  version, so a file the copy left out tells nothing.
- **A file without a live record in the source**, or one of other bytes, refuses the version (`409 conflict`): what an index would list of
  it is not known.
- **The record is held to an upload's check** (`checkCopied`): each copied row is checked as at the upload (Q-CONDA-60790, Q-CONDA-109740), and one
  that fails refuses the version with `422 upload_would_be_refused`, the file's path and the sentence an upload of it is refused with. The row holds all the check reads, so no file is
  read.
- **The mark `conda.unverified` stays** (Q-CONDA-41). The platform carries a file's `conda.*` properties to the target; nothing checked the
  file since its remote stored it.
- **An overwrite changes no file.** A copy that asks to replace what the target holds is refused as an upload of other bytes is (Q-CONDA-6).
- **A refusal says why in the reader's words.** `conda_file_exists` and `conda_name_full` are codes of the API's list of a copy's refusals
  (`CopyCode`), each with a sentence of the copy dialog; `server_busy` ends the whole copy and refuses no single version.
- **A job charges its shards too** ([Q-ARCH-179560](../architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)); without room it ends and runs again.

**Applied in the spec:** R-CONDA-001, R-CONDA-004, R-CONDA-005, R-CONDA-008, R-CONDA-010, Q-CONDA-38, H-4100; closes the gap of the refused
copy.

### Q-CONDA-87330 · A copy, a move, a deletion and a restore write each shard once, before the commit

Status: **Decided by the development agent on 2026-12-29** (package SRF-CONDACOPYSHARDS-1) — selected from the options below; it stands
until the owner objects. **Built:** [pending.go](../../../internal/formats/conda/pending.go), `CondaRaiseRevision` of
[conda.sql](../../../internal/meta/postgres/queries/conda.sql), `planVersions` of [items/copy.go](../../../internal/items/copy.go).

Context: the platform runs a format's hook once per version of a copy, a move or a restore, all in one transaction. A hook that writes its
name's whole shard and raises the repository's revision row does both for every version, and the row every commit of the repository needs is
held from the first version to the end.

| Option | For | Against |
|---|---|---|
| (a) The hook raises and writes per version, stated in H-4100 | Nothing to build | The revision row is held from the first version to the commit, and a name's shard is written once per version |
| **(b) The hooks note what they touched, and one step before the commit raises the revision and writes each shard once (chosen)** | The product's own rule ([Q-ARCH-1118](../architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there)), which Debian, RPM and RubyGems follow | The check for a full name moves into the version's savepoint |
| (c) All package rows before the first version | One order of the rows | The revision row is held as long, and each shard is written as often |
| (d) The platform hands the copier all versions of a name at once | One call per name | A change of the contract for every format |

**Choice:** (b).

```mermaid
flowchart LR
  v["per version or unit, in a savepoint:<br/>package row, version, records"] --> f{"does the name's<br/>shard still fit?"}
  f -- "no" --> r["409 conda_name_full,<br/>this version alone"]
  f -- "yes" --> n["note (repository, name, subdir)"]
  n --> s["last step, per repository by id:<br/>revision once, each shard once,<br/>old shards removed"]
```

- **The step is the last of the repository's rows.** It runs at the stage of the rows every publish writes, after the locks of a first
  publish (R-REPO-023), which are of the stage before. An upload, a copy and a move so take the package rows, the first publish's locks
  and the revision row in one order. The automatic claim's raise is registered while that earlier stage runs, so it follows the step.
- **An upload notes its shard as a copy does** ([Q-CONDA-139330](#q-conda-139330--an-upload-raises-the-revision-in-its-transactions-last-step)).
- **A full name refuses its version alone.** The version's part asks whether the name's shard would still be read (`fitsShard`). It counts
  what the records can make at most; only where that passes the bound it makes the shard, charged to the replica's memory, and discards it.
  A dry run asks the same and so reports a full name as the copy would. A restore a backup's replay repeats is not asked.
- **The step charges a copy's shards** one at a time, without waiting, as the version's part did; a replica without room answers
  `503 server_busy`, and the whole copy is rolled back. What a deletion and a restore write there is not charged (H-5188).
- **The revision's time is the clock's under the row's lock**, not the transaction's begin: a long copy raises the row at its end, and
  the time of a commit before it stays the earlier one.
- **A plan runs the versions by package name**, so that a job's batch holds a name's versions together and every copy takes the package
  rows in one order.

**Applied in the spec:** R-CONDA-001, R-CONDA-008, R-CONDA-010, H-4100, H-5188.

### Q-CONDA-139330 · An upload raises the revision in its transaction's last step

Status: **Decided by the development agent on 2026-12-30** (package SRF-CONDAFIRSTPUBLISH-1) — selected from the options below; it stands
until the owner objects. **Built:** `commitFile` of [hooks.go](../../../internal/formats/conda/hooks.go), `fitsShard` and `noteShards` of
[pending.go](../../../internal/formats/conda/pending.go).

Context: every commit of a repository needs its revision row (H-4100), and a name's first version takes the locks of a first publish
(R-REPO-023). All commits take the two in one order, and hold the row for as short as they can.

| Option | For | Against |
|---|---|---|
| **(a) An upload notes its shard, as a copy does (chosen)** | One order for every commit: package rows, first publish, revision row ([Q-ARCH-1118](../architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there)). The row is held for the last step only | The shard of a name past a third of its bound is made twice, one after the other, within the charge the upload holds |
| (b) Every commit takes the row at the stage of the first publish's locks | One line | A commit holds the row while it waits for those locks |
| (c) An upload raises the row in its body, stated in H-4100 | Nothing to build | Two orders, and the row is held for the rest of the commit |

**Choice:** (a). What an upload reads in its body is of one name, which the name's package row guards; the shard's time and the removal of
old shards need the revision row, and both are in the step. The refusal `409 conda_name_full` stays in the body, before the row is taken.
The shard is within the charge the upload took before its transaction (Q-CONDA-20050), so neither part takes a second one.

**Applied in the spec:** R-CONDA-010, Q-CONDA-87330, H-4100, [Q-ARCH-1118](../architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there).

### Q-CONDA-60790 · Four members of a record are checked by their content at the upload, and a form Quader does not read whole passes

Status: **Decided by the development agent on 2026-12-29** (package GAP-95) — selected from the options below; it stands until the owner
objects. It narrows what Q-CONDA-76 leaves. **Built:** `CheckContents` of
[contents.go](../../../internal/formats/conda/condapkg/contents.go), `readUpload` of [upload.go](../../../internal/formats/conda/upload.go).

Context: `constrains`, `extra_depends`, `purls` and `noarch` were checked by their kind alone, so an entry that is none of what the member
lists went into the channel's index (H-4955). Quader's reader of match specs does not read every form that packages use (H-4150).

| Option | For | Against |
|---|---|---|
| **(a) Refused at the upload is an entry that is wrong in every reading, and a `noarch` in another spelling than `python` and `generic`; an entry with a form Quader does not read whole passes (chosen)** | No real package is refused; the publisher learns the member and the fault | A wrong entry in such a form still reaches the index |
| (b) Every entry Quader does not read is refused | The index holds only what Quader reads | Real packages are refused: `>=1.8-5`, a pattern after an operator, conditions in brackets |
| (c) The entry is corrected or left out | Every upload passes | The index says something else than the file, and the publisher learns nothing |
| (d) As (a), at a remote's fill too | One check for both | A file of an upstream cannot be fetched for a member the remote does not list from it |

**Choice:** (a). Not every client reads a `noarch` with a capital letter, so the publisher is told the spelling. The check was held on
2026-12-29 against conda-forge's `current_repodata.json` of `noarch`, `linux-64` and `osx-arm64` of the day before, 263,943 records, and
refuses none:

| Member | Records that have it | Refused | Where its forms come from |
|---|---|---|---|
| `constrains` | 46,520, with 74,575 entries | 0 | conda's match spec as R-CONDA-023 reads it |
| `extra_depends` | 32 | 0 | the same |
| `noarch` | 61,429: `python`, `generic` and three times `true` | 0 | conda's `NoarchType` |
| `purls` | 0 | not measured | the package URL standard, [ECMA-427](https://ecma-tc54.github.io/ECMA-427/): only a missing scheme, type or name and a type's characters are checked |

A copy into a local repository is held to the same check (Q-CONDA-60770): a remote's stored file that an upload would be refused for stays in
the remote.

`depends` is held to the same since Q-CONDA-109740: none of the entries measured is refused.

**Applied in the spec:** R-CONDA-005; narrows H-4955.

### Q-CONDA-60750 · A virtual's index is kept under the caller's reads of its members, and named by what the choice gives the caller

Status: **Decided by the development agent on 2026-12-29** (package GAP-53b) — selected from the options below; it stands until the owner
objects. **Built:** `vview.reads`, `readSet` and `serveMerged` of [handlers_virtual.go](../../../internal/formats/conda/handlers_virtual.go),
`vchoice.seen` and `vview.source` of [virtual.go](../../../internal/formats/conda/virtual.go), `namesRead` of
[filter.go](../../../internal/formats/conda/filter.go), [kept.go](../../../internal/formats/conda/kept.go).

Context: a caller whose read of a member depends on the name got each index of a virtual made at each request, the classic one without an
`ETag`; so did, for the classic one, a caller the build does not serve (Q-CONDA-57). The choice's key names the members' states. The claims, and
the classic index of a member that serves shards, are no part of it, so an index made from the choice has to name what it takes from them. Since Q-CONDA-8280 a caller
whose read depends on the name is such a caller.

The key holds one mark per member, in the resolution order: read whole, nothing of it, a remote member's read set as Q-CONDA-36150 has it, and
for a local member the first of the options below. The host seals the marks together with the key the read sets' fingerprints are made with
([Q-ARCH-88660](../architecture.md#q-arch-88660--the-fingerprint-of-a-read-set-is-made-with-a-key-of-the-installation)); a host without that
key keeps nothing.

| What names a caller's read of a local member | For | Against |
|---|---|---|
| **(a) The digest of the names the member's own filter lets pass (chosen)** | Exact, and the request has computed the names already | Nothing is saved of the filter's own cost |
| (b) The read set, as for a remote | One kind of mark | The filter decides each file's path (Q-CONDA-37); a read set states a read of a package |
| (c) No key when a local member is filtered | Nothing to build | A local before a large remote, the common virtual, keeps nothing for a caller filtered on the local |

| A caller who may not read every member | For | Against |
|---|---|---|
| **(a) Its merge is kept within the cache's bound; past it, merged at each download of a changed index (chosen)** | No new store; an unchanged index is `304` | A merge past the bound is not kept (H-4130) |
| (b) A build per set of members | Every caller reads a stored build | A row, a blob and a job per set and subdir, with a bound and an eviction of their own |
| (c) The full build without the records of the member it may not read | One build | Q-CONDA-57 (c): the caller loses a later member's builds of a name its own choice gives it |

**Choice:** (a) and (a).

| Index | Named by, beside the choice's key, the caller's marks and what the choice gives the caller | Before the shared rendering, by each request for itself |
|---|---|---|
| The shard index | nothing more | the view, the choice, the caller's reads |
| The request's merge | the digests of the remote members' classic indexes it reads | the same, and each of those indexes through its member's engine |

What the choice gives the caller is each name the caller is shown, with its member, whether the subdir lists it and its shard's hash. A name
the caller is not shown is hashed by itself into no key and no `ETag`; it is part of them only inside the digest of a member's whole stored
index and behind a local member's revision, and the sealed marks keep such an `ETag` from being made outside the installation. The choice's
key names the members' states whole: a change of a member moves the validator and the date of every caller's index, also where it changes no
name the caller is shown, and the caller downloads its index once more. The rendering filters and merges what is stored. It looks up no
document through a remote member's engine; it opens the stored ones, and a stored index whose object is lost is filled again for the request
that renders
([Q-REPO-203](../repositories-and-proxy.md#q-repo-203--a-document-found-lost-when-its-bytes-are-read-is-filled-again-once-and-served-only-with-the-digest-the-request-read)),
whose refusal is its own (Q-CONDA-44240).

An index has no key, and is made for its request, where a member was left out of the view, for a read of Quader's own, and where the
host has no key to make read sets and seal the marks with. A caller whose read depends on the
name then gets a shard index with the `ETag` of its bytes and a classic index without one, neither with a `created_at` or a
`Last-Modified` (Q-EP-34700); a caller who reads every member whole gets both with an `ETag` made from the choice. The rule holds for the
three classes: an index made for one caller, of a local, a remote or a virtual repository, is named by its bytes alone (`contentETag` of
[index.go](../../../internal/formats/conda/index.go)). A merge that a commit to
a local member came into is not kept either; it is sent with the `ETag` of its
key.

**Applied in the spec:** R-CONDA-017, R-CONDA-018, Q-CONDA-51, Q-CONDA-52, Q-CONDA-57; H-4044, H-4130.

### Q-CONDA-8280 · A caller whose read depends on the name gets a virtual's classic index merged, never the build filtered

Status: **Decided by the development agent on 2026-12-29** (package SRF-CONDABUILTCHOICE-1) — selected from the options below; it stands
until the owner objects. **Built:** `virtualBuilt` of [handlers_built.go](../../../internal/formats/conda/handlers_built.go),
`handleVirtualRepodata` and `serveMerged` of [handlers_virtual.go](../../../internal/formats/conda/handlers_virtual.go).

Context: the build keeps each name's records from the member its own choice took the name from, and a record does not say which member
that was. A caller whose read of a member depends on the name was served the build filtered by the request's choice. The two choices are
not one: the build may be of an older state, and under rules it takes a remote member's names from its classic index where the request
takes them from its shard index (Q-CONDA-56). A local member's filter decides the files a name has at the request (Q-CONDA-37), not those
it had at the build.

| Option | For | Against |
|---|---|---|
| **(a) Such a caller gets the request's merge, kept as Q-CONDA-60750 keeps it; the build is served only to a caller who reads every member whole (chosen)** | Each record is read from the member the request's own choice takes its name from, which is the member the caller's read is asked of; one validator per state; the index is of the members' present state, with no wait for a first build | A changed index costs such a caller one merge: every remote member's classic index read twice and a local member's records paged from its rows, where the build was read twice; past the cache's bound at each download (H-4130). While the merge fails (a member's classic index does not read, or the merge passes its bounds) such a caller's request fails, where a caller of the build is served the old one |
| (b) The build filtered only while its fingerprint is the request's | The build's blob is read where it is current | One state has two choices under rules (Q-CONDA-56), and two validators: the merge's until the build stands, the build's after, so a client downloads one index twice |
| (c) The build stores each name's member, and the filter asks the caller's read of that member | The build serves such a caller at any age | A stored list per build and a migration; a local member's files at the build's state are not those its filter decides |
| (d) The build filtered by the request's choice, as before | Nothing to build | A record of the build is of the member the build's choice took its name from, which the request does not know |

**Choice:** (a). A remote's own build under rules (R-CONDA-015) stays filtered for such a caller: it has one member, and the filter is a
function of the name.

| Caller of a virtual's classic index | Served |
|---|---|
| Reads every member of the build whole | the build, as stored |
| Reads a member by name, or nothing of one | the request's merge, kept under its reads of the members where Q-CONDA-60750 keeps it |
| May not read a member; a member was left out; a read of Quader's own | the request's merge (Q-CONDA-57) |

**Applied in the spec:** R-CONDA-017, R-CONDA-018, Q-CONDA-57, Q-CONDA-60750; H-4044, H-4130.

### Q-CONDA-78090 · A replica makes at most three filtered classic indexes at a time

Status: **Decided by the development agent on 2026-12-30** (package SRF-CONDAMERGEPACE-1) — selected from the options below; it stands
until the owner objects. **Built:** `maxMerges` and `holdInTurn` of [kept.go](../../../internal/formats/conda/kept.go), `heldFiltered` of
[format.go](../../../internal/formats/conda/format.go), `boundKeptIndexes` of
[wire_formats.go](../../../internal/app/wire_formats.go). Tests:
`TestR_CONDA_018_AReplicaMakesABoundedNumberOfFilteredIndexesAtOnce`, `TestR_CONDA_018_AnIndexTheCacheDoesNotKeepIsHeldAtMostOnce`,
`TestR_CONDA_018_R_GEMS_015_AFilteredIndexIsHeldUpToWhatTheCacheKeeps` (unit).

Context: requests of one index share its rendering (Q-ARCH-1360), but those of different read sets ran side by side without a bound.

| Option | For | Against |
|---|---|---|
| **(a) At most three held renderings at a time per replica; a further one waits as long as its request (chosen)** | A burst of read sets leaves processors for other requests; nobody is refused | The fourth waits |
| (b) A charge in the caller's name | Bounds one caller | Several callers together are not bounded, and one account with many clients is refused |
| (c) An interval in which the older index is served | The fewest renderings | A package just published is missing meanwhile (R-ARCH-012) |

**Choice:** (a). The turn covers the rendering alone: the members' indexes are looked up before it, and an index sent while it is
written runs at its client's pace and takes none. The filtered classic index of a remote (R-CONDA-015) and the merge of a virtual's
request take their turns from the same three. An index that the cache would not keep (`cache.rendition_bytes`) is sent while it is
written and takes no turn either: after a first rendering has found it too large, and at once where the cache keeps nothing.

**Applied in the spec:** R-CONDA-015, R-CONDA-018; H-4044, H-4130.

### Q-CONDA-98880 · The names of a package's link scripts come from its list of files, their texts from a job

Status: **Decided by the development agent on 2026-12-31** (package SRF-INSTALLSCRIPTS-5) — selected from the options below; it stands
until the owner objects. **Built:** `linkList` and `ReadLinkScripts` of
[condapkg/scripts.go](../../../internal/formats/conda/condapkg/scripts.go), `LinkScriptsKind` of
[formatdata/conda/scripts.go](../../../internal/formatdata/conda/scripts.go).

Context: a link script is a file of the payload, which Quader does not read when it stores a package. `info/` lists every file of it. Of 40
packages of conda-forge one has a link script, and the longest list has 2.5 MiB for 11,093 files [measured, 2026-12-31].

| Option | For | Against |
|---|---|---|
| **(a) The names from `info/` in the commit, the texts by a job that runs only for a package that names one (chosen)** | The page names the scripts as soon as the file is stored; a payload is decompressed for the few packages that have one | A job kind for one format; the text arrives after the name |
| (b) The names alone | No job | Of one format the page would not show the text of a file Quader holds |
| (c) The text when a reader opens the row | No rows | A request that decompresses a package of any size |
| (d) The whole payload at every upload and fill | One pass | Every package is decompressed, inside the upload's request and a client's wait, for the few that have a script |

**Choice:** (a). The upload and the fill still read a package as far as `info/` (Q-CONDA-12060). **Applied in the spec:** R-CONDA-11570, R-CONDA-004; H-4051.

### Q-CONDA-98890 · A link script whose text is not there is named with the reason

Status: **Decided by the development agent on 2026-12-31** (package SRF-INSTALLSCRIPTS-5) — selected from the options below; it stands
until the owner objects. **Built:** `Awaited`, `NotRead` and `Missing` of
[scripttext.go](../../../internal/formats/scripttext/scripttext.go), the migration
[00414](../../../internal/meta/postgres/migrations/00414_item_scripts_named.sql) and the two after it.

| Option | For | Against |
|---|---|---|
| **(a) Three kinds of a script: `pending`, `unread`, `missing` (chosen)** | The note under the links and the rows name the same scripts at any time; each reason is said where the text would stand | Three words more in the host's list |
| (b) The file's state `pending` or `unread` | No new kind | The state says that nothing is known of a file's scripts, so their names would vanish from the page |
| (c) A name without a text is left out | No new kind | The page would say less than the package's own list |

**Choice:** (a). **Applied in the spec:** R-CONDA-11570; [api-and-ui.md](../api-and-ui.md) R-API-029.

### Q-CONDA-98900 · A file whose link scripts nothing read is pending, one without a list of its files is unread

Status: **Decided by the development agent on 2026-12-31** (package SRF-INSTALLSCRIPTS-5) — selected from the options below; it stands
until the owner objects. **Built:** `linkList.scripts` of [condapkg/scripts.go](../../../internal/formats/conda/condapkg/scripts.go), `Describe` of
[view.go](../../../internal/formats/conda/view.go).

| Option | For | Against |
|---|---|---|
| **(a) The page says nothing of the scripts until the names of every file are known (chosen)** | "None" is said only where a list was read; the rule of every format ([Q-UI-68050](../api-and-ui.md#q-ui-68050--the-scripts-a-package-file-carries-are-one-facility-of-the-host)) | A version with one file without a list has no note |
| (b) A package without a list has none | A note's absence for fewer versions | A guess: such a package may hold any file |
| (c) The job reads the payload of such a package | Every package answers | A whole payload is decompressed for a package that most likely has none |

**Choice:** (a). **Applied in the spec:** R-CONDA-11570.

### Q-CONDA-98910 · The link scripts named are those a client runs, for the package itself and for another

Status: **Decided by the development agent on 2026-12-31** (package SRF-INSTALLSCRIPTS-5) — selected from the options below; it stands
until the owner objects. **Built:** `runs` of [condapkg/scripts.go](../../../internal/formats/conda/condapkg/scripts.go).

Context: a client looks for a script in the environment by the name of the package it installs or removes, whichever package brought the
file: `post-link` once that package's files are linked, `pre-unlink` before and `post-unlink` after they are removed. `pre-link` it takes
from the package itself. `python-scripts/` of a package of the kind `noarch: python` is linked into `bin` [V-run, conda 26.9.4 and mamba
2.9.0].

| Option | For | Against |
|---|---|---|
| (a) Every file whose name ends like a link script's | Nothing of that form is left out | The page would name files no client looks for |
| (b) Those named for the package itself | One sentence per action | A script the package brings for another one runs unnamed |
| **(c) Those of either kind that a client runs, in the folders it looks in, one for another package named with it (chosen)** | What the page names a client runs, and what the list names and a client runs is on the page | A script in `python-scripts/` of a package no client takes for `noarch: python` is named too; a form a later client adds needs a line in Quader |

**Choice:** (c). **Applied in the spec:** R-CONDA-11570.

### Q-CONDA-109730 · The filter of a caller who reads some packages reads the subdir in pages, of at most 500,000 names

Status: **Decided by the development agent on 2027-01-01** (package SRF-CONDANAMESBOUND-1) — selected from the options below; it stands
until the owner objects. **Built:** `callerFilter` of [filter.go](../../../internal/formats/conda/filter.go), `tooManyNamesToDecide` of
[readings.go](../../../internal/formats/conda/readings.go), `CondaListingPage` of [conda.sql](../../../internal/meta/postgres/queries/conda.sql).

Context: a name passes the filter of Q-CONDA-37 when the caller may read every live file of it, so the filter reads every live file of the
subdir. What a request holds is charged to the replica's memory guard, and a virtual repository's choice is bounded in names (Q-CONDA-28090).

| Option | For | Against |
|---|---|---|
| **(a) Pages by name and file name, each charged before it is kept, and the choice's bound of names (chosen)** | What is held is charged as it grows; one number for the names a request decides | The pages are snapshots of their own |
| (b) One statement, charged afterwards | One snapshot | The list is held before the guard is asked |
| (c) The charge without a bound of names | No new refusal | The work of one request grows with the repository alone |

**Choice:** (a). A page holds 512 files, the batch whose read is asked for at once, and its statement ends with the page. The cursor is the
name and the file, and a name passes once its last file was read, so its files never fall into two answers. A file stored between two pages
is listed or not, as one stored after the last page. Past the bound an index for such a caller answers `503 unavailable`: "The index of
&lt;subdir&gt; could not be made: the repository holds more package names there than Quader decides for one caller." A caller who reads the whole
repository needs no filter and does not meet the bound.

**Applied in the spec:** R-CONDA-010, Q-CONDA-37.

### Q-CONDA-109740 · A record of a local repository is as deep as its shard is read, and its `depends` are match specs

Status: **Decided by the development agent on 2027-01-01** (package SRF-CONDADEPTH-1) — selected from the options below; it stands until the
owner objects. **Built:** `CheckStored` of [contents.go](../../../internal/formats/conda/condapkg/contents.go), `readUpload` of
[upload.go](../../../internal/formats/conda/upload.go), `checkCopied` of [copy.go](../../../internal/formats/conda/copy.go),
`CondaCopiedRecords` of [conda.sql](../../../internal/meta/postgres/queries/conda.sql).

Context: a shard holds each record two levels below its own, and `run_exports` as a member of the record. Quader reads a document of 64
levels. Q-CONDA-60790 holds four members to their content.

| Option | For | Against |
|---|---|---|
| **(a) The stored record is held to 62 levels at an upload and at a copy, and `depends` to the match spec as `constrains` is (chosen)** | One check of one document for both ways into a local repository; the publisher learns the number or the entry | A remote's stored file can be refused as a copy |
| (b) The bound in the reader of a package file | One place | A remote's fill reads with it too, and a classic index lists records of 64 levels |
| (c) Shards are read two levels deeper | Nothing is refused | Other readers of a shard have bounds of their own; the reader's bound is the one every document has |

**Choice:** (a). The check runs on the record as it is stored, so `run_exports.json`, a member of it, has one level less: 61. A copy reads
the records it wrote with one statement per 50 files. A restore changes a record's state alone, so what it makes live passed the check
when it was stored.

**Applied in the spec:** R-CONDA-005, Q-CONDA-60770, Q-CONDA-60790; narrows H-4955.

### Q-CONDA-109750 · The connection test counts the records of a channel's classic index

Status: **Decided by the development agent on 2027-01-01** (package SRF-CONDASKIPPEDSHOWN-1) — selected from the options below; it stands
until the owner objects. **Built:** [probe_classic.go](../../../internal/formats/conda/probe_classic.go).

Context: a record of a classic index that does not read is left out alone and named in the log (Q-CONDA-36220). Who asks why a package is
missing may have no access to the log.

| Option | For | Against |
|---|---|---|
| **(a) The stage `index` counts noarch's records where the channel has no shard index, through the reader a remote reads with (chosen)** | Asked at any time, before the remote is saved too; nothing stored | One subdir; the whole index is transferred |
| (b) A count on the repository's page | Seen without a test | A stored number per index and subdir, old until the next read |
| (c) Every subdir in the test | Nothing is left out | As many transfers as the channel has platforms |

**Choice:** (a). The index streams into the reader: nothing of it is held beyond a record. `repodata.json.zst` is asked first, `repodata.json`
where the upstream has none or refuses it, as a remote does. The stage passes with records left out, since the others are served; an index
with records of which none reads fails it, as a remote refuses that index. Where the time of the request ends before the index has
arrived whole, the stage passes with the records read until then and says "at least".

**Applied in the spec:** R-CONDA-016, Q-CONDA-36220, repositories-and-proxy.md R-REPO-024.

### Q-CONDA-109760 · The shadowing check compares a name with `noarch` and eleven platforms

Status: **Decided by the development agent on 2027-01-01** (package SRF-CONDACHECKCLASSIC-1) — selected from the options below; it stands
until the owner objects. **Built:** `checkedPlatforms` of [shadow.go](../../../internal/formats/conda/shadow.go), `besidePackages` of
[name_servers.go](../../../internal/formathost/name_servers.go).

Context: a name's first publish is compared with the indexes of a list of subdirs (Q-CONDA-8170); what an upstream builds for another
platform alone is not found (H-4110). On 2026-12-31 the index of every subdir Quader knows was asked for once at conda-forge, bioconda,
Anaconda's `main`, nvidia and pytorch [V-live]. Four of them answer for a subdir without packages too, with an index of about a hundred
bytes, so the index's size says which hold packages; none was counted.

| Subdir | Held with packages by |
|---|---|
| `noarch`, `linux-64`, `linux-aarch64`, `osx-64`, `osx-arm64`, `win-64` | conda-forge, `main` and others |
| `linux-ppc64le` | conda-forge, `main`, nvidia |
| `linux-s390x`, `win-32`, `win-arm64` | conda-forge, `main` |
| `linux-riscv64` | conda-forge |
| `linux-armv7l` | conda-forge, about one package |
| `linux-32` | `main` |
| `emscripten-wasm32`, `freebsd-64`, `linux-armv6l`, `linux-ppc64`, `wasi-wasm32`, `zos-z` | none of the five |

| Option | For | Against |
|---|---|---|
| **(a) The platforms conda-forge, or two of the five, hold packages for; the catalogue keeps its own shorter list (chosen)** | Finds what the largest public channel builds anywhere; a lookup costs no request more | Up to twelve indexes at the first upload beside a remote; twelve of the 50 probes of a configuration change per remote that stores none |
| (b) One list for the check and the catalogue | One place | Every lookup and search asks five subdirs more that hold little |
| (c) Every subdir Quader knows | No known platform is left out | Seven further indexes at the first upload, of subdirs all but one of the five channels keep empty |

**Choice:** (a). A publish gives the upstream its whole 10 s: they begin when it is asked, so that a stored index that reads slowly takes
none of them. A configuration change keeps one end for everything it asks.

**Applied in the spec:** R-CONDA-016, R-REPO-048; H-4110, H-5208.

### Q-CONDA-111830 · A shard index is charged wherever it is read and wherever it is written

Status: **Decided by the development agent on 2027-01-01** (package SRF-CONDAREADCHARGE-1) — selected from the options below; it stands
until the owner objects. **Built:** `readIndex`, `keepNames` and `packIndex` of [index.go](../../../internal/formats/conda/index.go),
`rewriteIndex` and `readStoredIndex` of [remote.go](../../../internal/formats/conda/remote.go). Tests:
`TestR_CONDA_010_WhatAShardIndexHoldsIsCharged`, `TestR_CONDA_010_AFilteredShardIndexHoldsTheLargerOfItsSteps`.

Context: one shard index is bounded, 64 MiB decompressed; how many a replica reads and writes at once is a matter of its memory.

| Option | For | Against |
|---|---|---|
| **(a) One reader and one writer that charge, for every road (chosen)** | A road that reads or writes an index cannot forget the charge; a replica without room says so before it reads the stored bytes | One pass more over the compressed bytes, which finds their length |
| (b) A bound of renderings at a time, as Q-CONDA-78090 | Nothing to compute | A count says nothing of the size; a second queue beside the guard's |
| (c) The bound of one index alone | Nothing to build | The sum is not bounded |

**Choice:** (a).

| Step | Charge | Until |
|---|---|---|
| The stored bytes | their length, before they are read | the index is read |
| Read | five times the decompressed bytes | the index is read; its names stay charged, 128 bytes and the text of each |
| Written | twice its own size, and the compressor | the answer, or the kept rendition, is made |
| Its bases set to `""` (Q-CONDA-8) | twice the decompressed bytes, and the compressor | the same |

The steps run one after the other, so a filtering holds the larger of them and not their sum. The fetch of an index, the build of a
virtual repository's classic index and the catalogue charge alike. Without room the answer is `503 server_busy` with `Retry-After`; in a
rendering several requests wait for it is the answer of each, since it is the replica's state
([Q-ARCH-1360](../architecture.md#q-arch-1360--the-rendition-cache-renders-a-key-once-while-in-flight-and-keeps-its-bound-of-an-eighth)).

**Applied in the spec:** R-CONDA-010, Q-CONDA-20050.

### Q-CONDA-111840 · A filtered index sends its status with its first byte, and a storage that fails is not the upstream

Status: **Decided by the development agent on 2027-01-01** (package SRF-CONDASTREAMSTATUS-1) — selected from the options below; it stands
until the owner objects. **Built:** `filteredIndex.stream` of [kept.go](../../../internal/formats/conda/kept.go), `unreadIndex` and
`classicReader` of [remote.go](../../../internal/formats/conda/remote.go), `Writer` of
[repodata.go](../../../internal/formats/conda/repodata/repodata.go). Tests:
`TestR_CONDA_015_AFilteredIndexSendsItsStatusWithItsFirstByte`, `TestR_CONDA_013_AStoredIndexThatIsNotReadIsNotTheUpstreams`.

Context: an index that is not kept is filtered, or merged, while it is sent, from stored documents that are opened for it. A read of one
can end for the document's sake, the storage's or the request's.

| Option | For | Against |
|---|---|---|
| **(a) The status with the first byte; the kind of the error says whose it is (chosen)** | What fails before the first record is an answer with its reason and its `Retry-After`; nothing is held for it | A source that fails later still ends a download that has begun |
| (b) Open every source before the status | The same for every source that does not open | A merge holds all its members' streams open at once; a read that breaks off is not covered |
| (c) Hold the index whole first | Every failure is an answer | An index that is streamed is one that does not fit the hold |

**Choice:** (a). The writer of an index writes nothing before its first record, and a `HEAD` opens the first source and closes it. Of a
read's errors only a refusal of the document or a bound it crosses is `502 upstream_error`, and a `.zst` that is not valid is such a
refusal; every other error is passed on as it came. A storage that does not answer when the document is opened is
`503 object_store_unavailable` with `Retry-After` (R-STOR-036).
**Applied in the spec:** R-CONDA-013, R-CONDA-015.

### Q-CONDA-125220 · A build reads its repository and the claims as they are stored when it runs

Status: **Decided by the development agent on 2027-01-01** (package SRF-ROUTINGCURRENT-1) — selected from the options below; it stands
until the owner objects. **Built:** `readRepo` of
[build.go](../../../internal/formats/conda/build.go), `ReadCurrent` of [current.go](../../../internal/formats/indexbuild/current.go),
`CatchUp` of [wire_index_source.go](../../../internal/app/wire_index_source.go). Test: unit `TestR_CONDA_018_ARunDecidesByTheClaimsItsBuildIsNamedAfter`.

Context: any replica may run the job. It reads the members, the rules and the claims that choose a name's member from the replica's
copies, and the digest of the claims, which is part of the build's fingerprint, from the database
([Q-DEB-90140](debian.md#q-deb-90140--a-build-reads-its-repository-and-the-claims-as-they-are-stored-when-it-runs)).

| Option | For | Against |
|---|---|---|
| (a) The run catches the replica up before it reads the repository and after the digest, for each subdir (chosen) | A build holds what its fingerprint says, however long the subdirs before it took | Two short reads of the epochs per subdir |
| (b) Once per run, for all subdirs | Two reads per run | The last subdir of a long run is built by the state of its start |

**Choice:** (a). A subdir the repository does not build is not caught up a second time. **Applied in the spec:** R-CONDA-018.

## What this does not cover

### H-4041 · A client without shards reads a large remote's classic index whole

Component: the remote's classic index (R-CONDA-013). Subject: conda before 26.5.0 through a remote of conda-forge. Live. Each change of the
index costs such a client 62 MB for linux-64 and 31 MB for noarch [V-live], as it does without Quader. What makes it real: old installers in
a team.

### H-4042 · A remote stores a file its upstream's index does not list without checking it

Component: the remote's fill (R-CONDA-014). Subject: a file outside the index, such as one conda-forge moved to its `broken` label, or one
whose record in a classic index does not read (Q-CONDA-36220).
Live with CONDA-7. Stored as its upstream sent it and marked `conda.unverified` (Q-CONDA-41); a remote that stores no artifacts passes it
on, and no page marks it. What makes it real: an upstream that serves bytes its index does not describe; a lock file's own
`sha256` still catches it at the client.

### H-4044 · A filtered classic index the cache does not keep is filtered at each download

Component: R-CONDA-015, R-CONDA-017. Subject: a caller granted some names of a remote or virtual of conda-forge's size, reading the classic
index. Live with CONDA-8, narrowed on 2026-12-28 for a remote (Q-CONDA-36150) and on 2026-12-29 for a virtual (Q-CONDA-60750). An index
whose source has not changed is `304` (a virtual's while no member's state changed), and one within the bound is kept; one past it is
filtered, a virtual's merged (H-4130), at each download of a changed index, seconds of CPU [I]. A replica holds at most three at a time
(Q-CONDA-78090); one sent while it is written is not counted. What makes it real: name-scoped grants on a large remote together with clients
that read no shards.

### H-4046 · Conda packages get no advisories

Component: R-CONDA-023. Subject: every conda package. Live with the format. OSV has no ecosystem of conda and Quader maps none; a version's
grade is N/A. What makes it real: a vulnerable build in a channel; an image built from the environment is scanned as an image.

### H-4047 · Sigstore attestations of conda files are neither kept nor served

Component: R-CONDA-024. Subject: a record that names `attestations_sha256`. Dormant: no channel publishes them [V-live]. A client with
rattler's policy `Require` fails on such a record through Quader. What makes it real: conda-forge publishing attestations.

### H-4048 · Anaconda's acceptance header does not reach Anaconda through a remote

Component: a remote of `repo.anaconda.com` (Q-CONDA-13). Subject: a team with Anaconda's licence that enters the URL. Live. conda's terms
plugin sends `Anaconda-ToS-Accept` only to `repo.anaconda.com` [V-doc], so Anaconda sees Quader's requests without it. What makes it real:
Anaconda refusing requests without the header; Anaconda's channels are presets (Q-CONDA-13), so such remotes are a click away.

It stays by the owner's decision (Q-CONDA-60830): Quader sends no header of its own that states the acceptance of terms. What it holds of a
confirmation is the audit event `repository.upstream_terms.accepted` and the record the remote keeps of its latest one (R-REPO-062). What would end it, if Anaconda refuses requests without
the header: a switch in the remote's advanced settings with which an administrator has the remote send it.

### H-4050 · A `.tar.bz2` whose `info/` lies at its end is read to the end at its store

Component: R-CONDA-004. Subject: a large `.tar.bz2` written by a tool that puts `info/` behind its content. Live on every upload and every
fill. The read decompresses the file up to the end of its `info/` run, once more where an info file is a hard link (Q-ARCH-10800), within
2 GiB, 50,000 entries and 30 s, the content before `info/` counted (Q-CONDA-86). A file past one of them is refused; the time is looked at
while the file is decompressed, so the read ends when it is up, and the refusal says so. A busier replica reaches the 30 s earlier, and the
same upload may pass later. What makes it real: such a tool; conda-package-handling 2.6.0 writes `info/` first [V-run], and the largest
packages of two public channels begin with `info/` [V-live, 2026-12-27].

### H-4051 · The content of a conda package beside `info/` is not read

Component: the reader of a package file (R-CONDA-004, Q-CONDA-25, Q-CONDA-26). Subject: what a package holds beside the `info/` Quader
reads: in a `.tar.bz2` every entry from the first one outside `info/` on, in a `.conda` the pkg member, which is never opened. A second
`info/index.json` or a list of the package's files there, or an entry the tar reader would refuse, is not seen. The job that shows the text
of a package's link scripts (R-CONDA-11570) passes over the payload of a package that names one, for their text alone, and refuses nothing. Live on every upload and every fill; accepted as a limit
([Q-CONDA-12060](#q-conda-12060--the-content-of-a-conda-package-beside-info-stays-unread)). Quader's record is the `index.json` it read, and
the index it serves, what it shows of the package and every rule of its own go by that record. An extraction that writes a later
`index.json` over it gives the client another one than the record Quader lists; what an extraction writes where is the client's check.

Why it stays: what follows `info/` in a `.tar.bz2` is seen only by decoding the whole file, inside the upload's request and before a
remote's last bytes leave, and the largest real packages would pass the reader's 30 s and be refused [computed from their sizes]. The malware
scanner reads the whole content of both forms (R-CONDA-023).

What makes it real: a publisher whose own files disagree (his name and claim are already his), or an upstream that serves such a file; a rule
of Quader's that judged a package by what its extraction yields would make it matter.

### H-4058 · A repository without a later commit keeps its replaced shards

Component: the shards of a local repository (R-CONDA-010, Q-CONDA-36). Subject: a repository whose last commit replaced shards. Live with
CONDA-6. Its replaced rows of `conda_shards` stay, and stay served by their hashes, until the repository's next commit after seven days;
each is one name's shard of a few kilobytes. What makes it real: a channel that is published to once and then only read.

### H-4100 · Commits to one Conda repository wait on its revision row in turn

Component: the commit of a local repository (R-CONDA-001, R-CONDA-008, R-CONDA-010). Subject: parallel uploads of different names to
one channel, and an upload beside a copy, a move, a deletion or a restore. Live with CONDA-6. Each of them raises the
repository's row of `conda_index_revisions` after the package rows of its names and holds it to the end of its transaction, so two
commits of one repository run one after the other for that part. Each raises it in its transaction's last step, where it writes the
shards of the names it touched, once each. A move raises its two repositories in the
order of their ids. Two writers of the same file still meet on that file's row and its name's package row; the database ends one of
two that wait for each other, and Quader runs it again, up to three times (R-ARCH-019). What makes it real: a pipeline that
publishes many files to one channel at once, and a copy that touches many names.

### H-4103 · A channel whose classic index names a `base_url` is not served to a client without shards

Component: the remote's classic index and shards (R-CONDA-012, R-CONDA-013, Q-CONDA-43, Q-CONDA-80). Subject: an upstream whose
`repodata.json` or shard names an address for its files: a `base_url` (CEP-15), a record's `url` or `urls`, a wheel's `url` in `v3`. Live
with CONDA-7. The remote answers `502` with the reason, for a classic index whole, for a shard to every client that needs that name. A client
that reads shards is not affected by the classic index. The build of R-CONDA-018 reads only what the remote stored, so it does not serve such
a channel either. What makes it real: a channel served from a CDN that writes `base_url` into its classic index, a channel that offers
wheels, or one on another server that passes on such a member of an uploaded package; a local repository of Quader's passes on none
(Q-CONDA-4620).

### H-4110 · A name the upstream lists only in a subdir Quader does not ask for is not found by the shadowing check

Component: the shadowing check (R-CONDA-016, Q-CONDA-8170). Subject: a local member's first publish of a name; a copy or a restore from the
trash can that gives it its first version (compared as a publish of its first file,
[Q-STOR-8240](../storage.md#q-stor-8240--a-restore-and-a-copy-hand-the-shadowing-check-the-path-they-store)); and a configuration change
that puts a local member in front of a remote one (Q-REPO-502), which compares each held name as a publish of the first file the local
member holds of it
([Q-REPO-8360](../repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings)):
where a remote member's upstream lists the name only in a subdir other than `noarch`, the eleven platforms of R-CONDA-016 and that file's
own, and the remote has not stored that subdir's index. Live with CONDA-10, which lets a virtual repository list Conda members. The name is
not found, and the publish or the change passes without the confirmation; the check runs at a name's first version (R-REPO-048), so a later
upload of the name is not compared, whichever subdir it goes to. What makes it real: an upstream that builds a package for a platform
outside the eleven alone (`linux-32`, `freebsd-64`), read by no client through the remote yet. Of five public channels one holds packages for
one of them: Anaconda's `main` for `linux-32` (Q-CONDA-109760).

### H-5264 · A stored index that is lost and cannot be fetched leaves the check of a Conda remote unknown

Component: the shadowing check (R-REPO-048, R-CONDA-016, `ServesName` and `unreadSets` of
[shadow.go](../../../internal/formats/conda/shadow.go)). Subject: a remote that stores an index whose bytes are lost, while it is offline or
its upstream does not answer, or whose upstream has stopped offering that form of the index. **Live**, accepted: a first upload of a name no
other index has is `503 shadow_check_unavailable` for a member without **manage**. It ends when the index is stored again, or when a client's
request for it has marked it deleted. A configuration change that is the first to find the loss does not ask the upstream for that index;
the next one does.

### H-5208 · A channel that refuses every subdir the check asks for leaves every first publish of a name undetermined

Component: the shadowing check (R-CONDA-016, [Q-REPO-153590](../repositories-and-proxy.md#q-repo-153590--a-folder-the-upstream-refuses-counts-as-missing-only-with-a-later-read-of-the-same-upstream)).
Subject: a first publish of a name, or a copy or a restore from the trash can of its first version, by a caller with `deploy` and without
`manage` into a local member that stands beside a remote member of which the upstream answers `403` for all indexes of `noarch`, of the eleven
platforms of R-CONDA-016 and of the upload's own subdir, and of which the remote stores no index; or whose upstream answers `401` for one
of them. Live with CONDA-10. What happens: nothing proves that the remote reads the upstream, so the publish of a name that no stored index
lists is `503 shadow_check_unavailable` at every try, and the package is not stored; a copy is refused with the same code, and a restore is
skipped with it and stays in the trash can. What remains possible: a holder of `manage` uploads the name or claims it; once a client read an
index of the channel through the remote, the check has its proof. What makes it real: a channel that builds for none of these subdirs, or a
credential the upstream refuses.

### H-5277 · An index the upstream refuses for a time is read as a directory it lacks

Component: the shadowing check (R-REPO-048, [Q-REPO-153590](../repositories-and-proxy.md#q-repo-153590--a-folder-the-upstream-refuses-counts-as-missing-only-with-a-later-read-of-the-same-upstream)).
Subject: a first publish of a name, or a copy or a restore from the trash can of its first version, by a caller with `deploy` and without
`manage` into a local member beside a remote member of a format whose indexes stand beside its packages, of which the remote stores no
index that lists the name. Live with CONDA-10 and for apk. What happens: an upstream that answers `403` without `Retry-After` for an index
it has, before and after it answers another index `2xx`, is taken to lack the directory. The name is not compared with that directory's
index, and the replica keeps the directory as missing for the remote's `notFoundTtlSeconds`. What bounds it: a `429` and every answer with
`Retry-After` leave the directory undetermined; an index the remote stores is compared whatever the upstream answers; the note ends with
`notFoundTtlSeconds` and with a change of the remote's configuration, not with another value in the file behind a `secretRef`. What makes it
real: an upstream that answers a request it throttles or filters with `403` and no `Retry-After`.

### H-4166 · A caller with `read` of some names and `deploy` of others fills a frozen Conda remote's indexes

Component: the populate check of a remote's indexes and shards (R-CONDA-015, Q-CONDA-68), directly and as a member of a virtual
(R-CONDA-017, Q-CONDA-74). Subject: a caller who may read some names of a remote whose `cacheFillAction` is `deploy`, and deploy only
other names. Live with CONDA-14, through a virtual with CONDA-VN. The check asks each action
anywhere in the repository, so such a caller makes the remote fetch an index or a shard though no one name has both; what it is served
stays the names it reads, and a file is decided on its name. What makes it real: a frozen mirror with `deploy` granted by name to other
names than `read`.

### H-4130 · A virtual's classic index merged for a caller who may not read every member is kept only within the cache's bound

Component: the built classic index of a virtual (R-CONDA-018, Q-CONDA-57, Q-CONDA-8280). Subject: a caller whose plan of a virtual of
conda-forge's size lacks a member, a caller whose read of a member depends on the name, a request a remote member was left out of
(R-REPO-020), and a read of Quader's own. Live with CONDA-9, narrowed on 2026-12-29 (Q-CONDA-60750). The build is of the members the routing
takes and is served to a caller who reads each of them whole; any other request gets the members' indexes merged, seconds of CPU for
linux-64 [I]. The merge of the first two is kept within the cache's bound,
and one whose members have not changed is `304`; past the bound it is merged at each download of a changed index. The merge of the other two
is kept for no one. A replica holds at most three merges at a time (Q-CONDA-78090); one sent while it is written is not counted. What makes
it real: a virtual whose members are readable by different groups, or by name, read by clients without shards; a read grant of the
virtual's every member puts such callers on the build.

### H-4121 · A name a member holds only in a platform subdir lets a later member's noarch builds of it through

Component: the choice of a virtual (R-CONDA-017, Q-CONDA-14). Subject: a name the first member holds in `linux-64` alone and a later member
holds in `noarch`. Live with CONDA-10. The virtual's `linux-64` index takes the name from the first member and its `noarch` index from the
later one, since the choice of `noarch` cannot know which platform subdirs a client reads with it; a client then sees builds of the name
from two members. What makes it real: a local that builds a package per platform under a name an upstream publishes as `noarch`; a claim of
the name by the local keeps the later member away in every subdir.

### H-4150 · A match spec outside the grammar Quader reads is unknown

Component: the match spec (R-CONDA-023, Q-CONDA-52480). Subject: a dependency whose version has a `-` (`>=1.8-5`), a `*` after an operator
that is no `.*` at its end (`>1.12*`, `==2.7.*.*`), a regular expression (`^…$`) or conditions in brackets (`[build_number=">=1"]`). Live.
Its range answers unknown, so "Used by" cannot say whether a version lies inside it, and a version whose `python` is such a spec declares no
runtime. What makes it real: a recipe that writes one; a few of conda-forge's do.

### H-4955 · A member Quader does not check can keep pixi from a package

Component: the record of a file (R-CONDA-005, Q-CONDA-76, Q-CONDA-60790). Subject: an uploaded `index.json` with an unknown member that a
later client types. Live. pixi 0.87.0 then reads no record of that package's name [V-run]; the channel's other names, conda and mamba are not
affected. What makes it real: a client that learns a member before Quader does.

What the upload lets pass unread is live too: of the members it checks what stands in a match spec's brackets, the characters of its name, its build, a version in a
form Quader does not read (H-4150), and a package URL's encoding and the rules of its type. What makes it real: a
hand-written `index.json`.

### H-5001 · What a channel says of the channels it builds on does not reach a client

Component: the indexes of a remote (R-CONDA-012, R-CONDA-013, Q-CONDA-83). Subject: a client that follows channel relations (CEP-42) and a
remote of a channel that declares some, such as prefix.dev's bioconda. Live. The client reads the remote alone, so a dependency that lies
in the channel's base is not found until the user names that channel too. What makes it real: a remote of such a channel used as the one
channel; a virtual repository with a remote of the base first, or both in the client's channel list, gives the client both.

### H-5015 · Classic indexes past a replica's bounds are read again

Component: the gate of a remote without a shard index (R-CONDA-014, Q-CONDA-85, Q-CONDA-28100). Subject: a stored classic index of which a
file is asked for that is not stored. A stored file costs nothing of either. Each read is charged to the replica's memory guard.

- **Readings past the budget**: live. A replica keeps readings within `cache.reading_bytes`, all formats together; the one used least
  recently goes and is read again when a file of it is asked for. What makes it real: more channels and platforms in use on one replica
  than the budget holds. Raising the key ends it.
- **A part past the bound of one reading**: dormant. Such a part is read up to the record, or to its end, for every file. What makes it
  real: an index with more than 250,000 files in one of its 16 parts.

### H-5021 · A channel's detectors do not reach a client of an index Quader writes

Component: the indexes Quader writes (Q-CONDA-87). Subject: a client that supports detectors, and a remote under a delivery rule, a caller
whose read depends on the name, a virtual or a local repository. Dormant: no channel looked at registers a detector. Such a client cannot
satisfy a dependency on a virtual package that only a detector provides. What makes it real: the draft adopted, and a channel that uses it
behind one of these indexes.

### H-5082 · A local member's names count toward the names of one merge

Component: the choice and the merge of a virtual (R-CONDA-017, R-CONDA-018, Q-CONDA-1590, Q-CONDA-28090). Subject: a virtual whose members
hold more names in one subdir together than one merge takes. Live. The subdir answers `503` with the reason; of its classic index the last
build stays served. No upload says so, and whoever may `deploy` to a local member can bring it about; deleting names nobody needs, or
taking the member out, ends it. What makes it real: a local repository with far more names than public channels have.

### H-5188 · A deletion and a restore write a name's shard outside the memory guard

Component: `OnItemsRemoved` and `OnItemsRestored` (R-CONDA-011, Q-CONDA-20050). Subject: a request that deletes or restores files of a local
repository; each touched name's shard is written again in its transaction's last step, one after the other, at most what R-CONDA-008 lets a
name hold. Only the shard a restore makes to see whether a name near the bound still fits is charged (Q-CONDA-87330). **Dormant**: the heap gate sees the memory one garbage collection late, and the names of public channels are small. What makes it real:
whoever may delete files of several names near the bound does so at once. The hook runs inside the item store's
transaction, where a wait for memory would hold a connection.
