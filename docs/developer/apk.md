# The apk format

Status: the leaves (package APK-1 of [apk-plan.md](../projektplan/plans/apk-plan.md)) and the format with its class `local` (APK-2) are
built: the descriptor, the routes, the upload by `PUT` and through `/files/`, the table `apk_packages` and its data port, delete and
restore; so are the indexes of every architecture directory and the repository's key (APK-3), the class `remote` (APK-4) with OpenWrt's
tree and preset (APK-9) and the class `virtual` (APK-5). The requirements are in
[spec/formats/alpine.md](../spec/formats/alpine.md).

## The format

```mermaid
flowchart LR
  put["PUT &lt;path&gt;/&lt;arch&gt;/&lt;name&gt;-&lt;version&gt;.apk<br/>or /files/"] --> publish["upload.go<br/>read, check, admit"]
  publish -- "spool, Commit" --> hook["hooks.go OnCommit<br/>under the package's lock"]
  hook --> row[("apk_packages")]
  hook --> ver[("packages, versions,<br/>item properties")]
  del["delete, purge, restore<br/>of the platform"] --> rm["OnItemsRemoved,<br/>OnItemsRestored"]
  rm --> row
  rm --> ver
  hook -- "DirGains" --> dirs[("apk_index_dirs")]
  rm -- "DirsLose, DirGains" --> dirs
  dirs -- "apk-index job" --> idx["APKINDEX.tar.gz,<br/>Packages.adb"]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/apk/format.go) | The descriptor of the classes `local`, `remote` and `virtual` (R-APK-001), `Inspect` for the platform's checks, the name rule of patterns |
| [routes.go](../../internal/formats/apk/routes.go) | The layout `<path>/<arch>/` (Q-APK-2), `Match`, `Classify`, the cut of `<name>-<version>.apk` (R-APK-002) |
| [handlers.go](../../internal/formats/apk/handlers.go) | The reads: a package file as stored |
| [index.go](../../internal/formats/apk/index.go) | `handleIndex`: a directory's `APKINDEX.tar.gz` and `Packages.adb`, the generated items of the local class (R-APK-006) |
| [handlers_keys.go](../../internal/formats/apk/handlers_keys.go) | `-/keys/` and a key file (R-APK-011): the names and the PEM public keys of the primary and the next key, an ETag, no `Content-Disposition` (Q-APK-35); a remote's `404` `apk_no_keys` |
| [dirindex](../../internal/formats/apk/dirindex/dirindex.go) | A leaf: `Render` makes both indexes of one directory from its packages and signers (R-APK-006 to R-APK-008, R-APK-012); the description of Q-APK-31, a signed empty v2 index (Q-APK-32) |
| [upload.go](../../internal/formats/apk/upload.go) | `PUT` and `RawDeploy`: the package read while it spools (v2 by gzip, v3 by `ADB`; `readPackage`, a remote's reader too, whose `storable` cleans descriptive text and refuses a relation that is no UTF-8, Q-APK-120), the file name and the architecture held to the package, a version once per directory (Q-APK-10), the answer; what a v3 package decodes to is charged until the upload ends (Q-APK-45340) |
| [servecheck.go](../../internal/formats/apk/servecheck.go) | `ServeCheck` and `ServeFactsKey`: the two indexes of a directory withheld after a restore answer 503 ([index-builds.md](index-builds.md#after-a-restore-the-withheld-index), Q-APK-79) |
| [hooks.go](../../internal/formats/apk/hooks.go) | `OnCommit` writes the row, the version (one across directories, Q-APK-26) and the properties under the package's lock; `LockRemoval`, `OnItemsRemoved`, `OnItemsRestored` keep the rows and versions in step with the items |
| [store.go](../../internal/formats/apk/store.go) | The data port `Store`, implemented by [formatdata/apk](../../internal/formatdata/apk/store.go) over [apk.sql](../../internal/meta/postgres/queries/apk.sql); its row types in [rows](../../internal/formats/apk/rows/rows.go) |
| [exposure.go](../../internal/formats/apk/exposure.go), [view.go](../../internal/formats/apk/view.go) | Exposure by name, version and range of apk's order, a remote exposed whole (Q-APK-75, Q-APK-76); the version screens' order (no prereleases, Q-APK-28) |
| [exposed.go](../../internal/formats/apk/exposed.go) | A local directory's indexes on an endpoint with rules (Q-APK-74): the published pair cut by the endpoint's view with `mergeDirectory` and one part, signed through `Signers`, its entries and the merge's copies charged until the cut is written (Q-APK-83, Q-APK-45341), kept through the rendition cache's `Load` under `exposedKey` (one cut per key in flight), dated per endpoint (`cutStampKey`) |
| [signatures.go](../../internal/formats/apk/signatures.go) | The signature adapter (R-APK-024): a v2 package's signature members as `apk-rsa` candidates over the control member (Q-SIG-512), a v3 package's signature blocks as `unknown`; the gate on packages, never on an index or a key file. The check is [scheme/apkrsa](../../internal/signatures/scheme/apkrsa/apkrsa.go), Alpine's keys the shipped anchor `alpine-keys` ([release.go](../../internal/signatures/shipped/release.go)) |
| [errors.go](../../internal/formats/apk/errors.go) | Problem details with the codes `apk_not_found`, `apk_name_mismatch`, `apk_arch_mismatch`, `apk_package_exists` (Q-APK-14), `apk_directory_full` of `dirindex`; `apk_no_keys` is answered in handlers_keys.go |
| [apktest](../../internal/formats/apk/apktest/package.go) | `Build`: a deterministic v2 package of about 575 bytes for the tests of the format and of the integration tier, written as abuild writes one (the directories before their files, each file's SHA-1 in a PAX record), so apk 3.0.12 and 2.14.13 install it (`TestR_APK_026_ABuiltPackageHoldsItsDirectories`); `ReadIndexV2`, `ReadIndexV3`: an index opened and decoded for a test ([index.go](../../internal/formats/apk/apktest/index.go)) |

The table `apk_packages` ([00297_apk.sql](../../internal/meta/postgres/migrations/00297_apk.sql)) holds one row per stored `.apk`, keyed
by its item and removed with it (Q-APK-25); a trashed item's row is kept with `state = 'trashed'` and comes back with the restore. A
`noarch` package is stored in each architecture directory it is uploaded to, with the directory's architecture in `arch` and its own in
`package_arch`.

## The indexes and the key

A change of a live package marks its directory: `OnCommit` and `OnItemsRestored` call the port's `DirGains`, `OnItemsRemoved` its `DirsLose`.
The pre-commit step of their transaction raises `change_seq` of the directory's row in `apk_index_dirs`
([00300_apk_index.sql](../../internal/meta/postgres/migrations/00300_apk_index.sql)), keeps its sums and enqueues one `apk-index` job per repository on
the shared frame ([index-builds.md](index-builds.md)). The upload answers the new `changeSeq` and its `directory`, the unit a CI job
names in `GET …/index?waitFor=<directory>:<changeSeq>` (R-API-090).

```mermaid
sequenceDiagram
  participant H as hooks.go
  participant D as apk_index_dirs
  participant J as apk-index job
  participant C as repokeys custody
  participant I as items
  H->>D: pre-commit step: change_seq + 1, sums; past a bound 409
  H->>J: enqueue after index_delay
  J->>D: due directories, then each in a REPEATABLE READ snapshot
  J->>C: per directory: Signers: primary, then next (opened in the port)
  J->>I: publish APKINDEX.tar.gz, Packages.adb
  J->>D: built_seq, generation, signed_by
```

| File | Responsibility |
|---|---|
| [formatdata/apk/index.go](../../internal/formatdata/apk/index.go) | The raise of a change, `KeysChanged` (every directory, built at once), `Reindex`, `EnqueueFullBuilds` of a restore, the state of `GET …/index` (`Dirs`, `WaitDir`), `Keys` for `-/keys/`, `RegisterJobs` |
| [formatdata/apk/bounds.go](../../internal/formatdata/apk/bounds.go) | `DirTakes`, the question before a write; `DirGains`, `DirsLose` and `count`, the sums in the pre-commit step and the refusal (Q-APK-1590, Q-APK-1591). The bounds and an entry's cost are [dirindex/bounds.go](../../internal/formats/apk/dirindex/bounds.go)'s, over `EntrySize` of `apkindex` and `adb`, which run the writers' own code: a change of what `Text` or `WriteIndex` writes of an entry is counted by itself, one of what a decoder spends is not |
| [formatdata/apk/build.go](../../internal/formatdata/apk/build.go) | `Indexer.Build`: one due directory after the other (Q-APK-1593), its live packages, then the custody's signers as `repokeys.Opaque` (Q-DEB-63060), `dirindex.Render`, the publication of both files; a directory without packages loses its files and its row; no primary key fails the directory with `no_signing_key` |
| [wire_apk_index.go](../../internal/app/wire_apk_index.go) | The indexer's start and the index state service of R-API-090 |
| [backup/fixup/apk.go](../../internal/backup/fixup/apk.go) | A restore rebuilds every directory |

The configuration is `apk.index_delay` and `apk.index_wait_max` ([configuration.md](configuration.md)). The key kind is `rsa` of
[repokeys.md](repokeys.md); a key file is named `<repository key>-<8 hex of the key id>.rsa.pub` (Q-REPO-658).

### An endpoint with exposure rules

The format declares `Documents` (R-APK-025): the decision point admits a directory's indexes and `-/keys/` on the repository, and the
format cuts what the indexes list. Nothing is built or stored per endpoint.

```mermaid
flowchart LR
  rq["GET dir/APKINDEX.tar.gz<br/>Endpoint.Rules"] --> cls{class}
  cls -->|local| st["Stat both published files,<br/>Keys"]
  st --> rc{"Renditions().Load(exposedKey)"}
  rc -->|hit| out[served, ETag = SHA-256]
  rc -->|miss, or joins the cut in flight| cut["cutLocal: readOwn, mergeDirectory<br/>keep = exposedKeep(view),<br/>Signers, stamps.date"]
  cut --> out
  cls -->|virtual| vm["virtualMerge: keep()<br/>asks the view first;<br/>key holds endpoint + fingerprint"]
  vm --> out
  cls -->|remote| wh["served as fetched:<br/>exposed whole (Q-APK-75)"]
```

The cut goes through the rendition cache's `Load` (Q-ARCH-1360): concurrent first requests of one key on a replica wait for one cut and
one signature. The virtual's merge keeps `Get` and `Put`, since a kept merge is checked again against the claims before it is served and a
merge a member was left out of is never kept. Measured once (not a test) on Alpine v3.25 `main` x86_64, 6,101 entries, with `mergeDirectory` and a 4,096-bit key on an Apple
M1 Ultra: both files kept whole 163 ms and +31 MiB of heap, half the names 190 ms and +37 MiB, one package 78 ms and +20 MiB.

## The remote

A remote passes an upstream's tree through: it stores an index only when a key of `apk.upstreamKeys` verifies it, keeps the index's
rows, and stores a package only when its identity is the one a stored index of its directory lists (R-APK-015, R-APK-016); a row counts only
while the keys in force are those that verified its index (`verifiedNow`, Q-APK-71250). The same keys
check the signatures of the packages it stores, which then read `valid` and untrusted: only an anchor makes a signer trusted
([Q-SIG-515](../spec/signatures.md#q-sig-515--an-rpm-or-apk-remotes-upstream-keys-check-its-packages-signatures-and-are-no-anchor)).

```mermaid
sequenceDiagram
  participant C as apk
  participant H as handlers_remote.go
  participant P as platform (proxy)
  participant U as upstream
  participant S as apk_remote_indexes,<br/>apk_remote_entries
  C->>H: GET v3.25/main/x86_64/APKINDEX.tar.gz
  H->>P: Document (metadata period)
  P->>U: GET, when the period is over
  P->>H: PrepareFill: verifiedIndex (open, verify with the keys, decode, pkgname-spec)
  H->>S: OnFill: the record and the rows
  H->>C: the upstream's bytes
  C->>H: GET …/libfoo-1.0-r0.apk
  H->>P: Artifact
  P->>U: GET, once
  P->>H: InspectFill: the identity against the rows
  H->>C: the package, stored
```

| File | Responsibility |
|---|---|
| [remote_names.go](../../internal/formats/apk/remote_names.go) | `ServesName`, the shadowing check of a first publish (R-REPO-048): the rows of the remote's stored indexes and its stored packages of the name (Q-APK-50); open while a directory of `checkedDirs` has no stored index: the upload's own, those the remote names and, where no person named them, the default ones of the upload's architecture (Q-APK-8190). `NameIndexes`: the indexes of each such directory, one set each, which the check then has the remote fetch (Q-APK-53340) |
| [remote.go](../../internal/formats/apk/remote.go) | The descriptor's remote facts, `ProbePath`, `UpstreamRequest`, `AcceptResponse`, `PrepareFill` and `verifiedIndex`: `openIndex`, `verify` (v2 by every RSA key, v3 by the key id; the key that verified), then `decode` (Q-APK-81), all charged to one `workmem.Meter` that the fetch's end gives back (Q-APK-83), the version canon, `ProbeContent`, the directory's other index past one the upstream refuses (`listedFile`, `indexForm`, Q-APK-61900) or the keys do not verify |
| [pkgname_spec.go](../../internal/formats/apk/pkgname_spec.go) | `checkPkgnameSpec`, the last step of `decode`: a v3 index that sends apk out of its directory or to another server is refused in a sentence of its own (Q-APK-84) |
| [remote_fill.go](../../internal/formats/apk/remote_fill.go) | `InspectFill`: the fetched package read within the format's bounds and held to its file name and the rows of its directory, not to the directory's name (`apk_identity_mismatch`, Q-APK-38, Q-APK-51); `commitFill` writes the package row as an upload does, under the package's architecture where the directory names another and as `noarch` for a `noarch` package of a feed (`recordedAt`, Q-APK-37452); `recorded` marks a package an upload would refuse for its entry `apk.unread` and keeps of it what names the file (`named`, Q-APK-16631); a second read holds the stored package to its file name, not to today's index (`RemoteContext.Reread`, Q-STOR-8750); a v3 package's charge ends with the fetch, at once where the package is refused (Q-APK-45340) |
| [handlers_remote.go](../../internal/formats/apk/handlers_remote.go) | The reads of a remote: an index served as fetched, verified again, not decoded, when the record names other keys (`currentKeys`, Q-APK-37), and fetched again when they do not verify it (`indexAgain`, Q-APK-22661), which the virtual's `readMember` does too; a package, whose HEAD is a probe (R-REPO-065) |
| [remote_probe.go](../../internal/formats/apk/remote_probe.go) | `ProbeVerify` of the connection test's stage `signature` (Q-REPO-659): the probe's index read whole, up to 16 MiB, verified with the form's or the saved keys, then decoded, each charged with the answer's `Charge` (Q-REPO-69060); its facts `signedBy`, `keyId`, `packages`, and `leftOut` and `firstLeftOut` where entries do not read |
| [probe_directories.go](../../internal/formats/apk/probe_directories.go), [probe_hint.go](../../internal/formats/apk/probe_hint.go) | The directories of the connection test (Q-APK-108080): `ProbePaths`, the indexes the probe asks in order; the stage `directories`, each directory in effect as found, missing or refused, and the offer of likely ones; the hint `apk_directory_missing` where none answers |
| [catalogue.go](../../internal/formats/apk/catalogue.go) | The upstream catalogue over the stored rows: lookup, search, versions, its level `directory` (`Children`: the directories with `Unread`, a directory's packages, Q-APK-77); `VersionProbe` for a delivery rule (R-CUR-011); a refused directory through `discover.Folders` (Q-APK-61900); a search and a lookup take a directory's stored index, else the first the upstream has; a mirror pass and a download's run read all three |
| [read_index.go](../../internal/formats/apk/read_index.go) | `formats.IndexReader` (remote-curation.md Q-CUR-297): a directory as a level, one to seven names by `indexDir` (Q-APK-8260), the rule `namedDirsOf` holds an entry to as well; its index read through the run's upstream as `apk update` reads it, the fill writing the rows; `namedDirsOf`, the directories in effect in the order a lookup reads them (`catalog.Facts.DefaultList`: `apk.directories`, else the preset's `SettingDefaults`, else the schema's default, Q-APK-108070), one list for the lookup (`namedDirs`), the check of a first publish and the connection test; `indexDirs`, those and the stored ones with which are unread; `unreadIndexes`, the unread directories a miss names, in that order (Q-CUR-301, Q-CUR-9860) |
| [mirror.go](../../internal/formats/apk/mirror.go) | The mirror: the names of `apk.mirror.directories`' indexes or the exact names of the include patterns; a name's plan, the file of every version the indexes of the mirror's own directories list, or of the tree's where it names none, newest first |
| [settings.go](../../internal/formats/apk/settings.go), [settings.schema.json](../../internal/formats/apk/settings.schema.json) | The member `apk`: `upstreamKeys`, `directories` (the tree's) and `mirror.directories` (those a mirror keeps whole); `keysOf` parses the keys once per use |
| [adb/keys.go](../../internal/formats/apk/adb/keys.go) | `ParsePublicKeys`: a PEM block of RSA (2048 to 8192 bits) and ECDSA P-256 public keys, each with its key id; a private key, another curve or a key twice is refused with the reason, a shorter RSA key with `ErrWeakKey`, which a save answers as `weak_key` |
| [presets.go](../../internal/formats/apk/presets.go), [alpinekeys](../../internal/formats/apk/alpinekeys/alpinekeys.go), [openwrtkeys](../../internal/formats/apk/openwrtkeys/openwrtkeys.go) | The presets `alpine` and `openwrt` (its own probe, Q-APK-53, and its directories as `SettingDefaults`), each with its distribution's keys committed beside a `fetch.sh` ([the preset keys](#the-preset-keys)) |
| [validate_apk.go](../../internal/repository/validate_apk.go) | The save: the keys required on a remote, parsed, listed as `upstreamKeyList`; an unsaved connection test may leave them out, the stage says so; each of `mirror.directories` one of the directories in effect (`validateAPKMirror`). That only a holder of `repositories:write-config` changes `directories` is `checkDelegatedAPKDirectories` of [validate_mirror.go](../../internal/repository/validate_mirror.go) |
| [formatdata/apk/remote.go](../../internal/formatdata/apk/remote.go) | The port's remote half over [apk_remote.sql](../../internal/meta/postgres/queries/apk_remote.sql): the index records, their rows, the lookups by name and by directory |

The tables are in [00303_apk_remote.sql](../../internal/meta/postgres/migrations/00303_apk_remote.sql): `apk_remote_indexes` holds per
fetched index its path, its directory, the SHA-256 of its bytes and of the keys that verified it; `apk_remote_entries` its rows. A purge of
the remote's caches removes both (`upstream_repository_purge`, the purger `apk-remote` of a restore).

OpenWrt's tree differs from Alpine's in four ways the remote takes as they come: a feed's one index is `packages.adb`, signed with an
ECDSA P-256 key, with a detached `packages.adb.asc` beside it that is passed through unchecked; the last directory names a feed, `packages`
or a kernel (`…/kmods/6.12.112-1-b4125196…/`, seven directories); and a version may carry a commit hash, so a file name may hold `~`.

### The preset keys

Alpine's 18 keys are copied from `/usr/share/apk/keys` of `alpine:3.25.1` by digest ([fetch.sh](../../internal/formats/apk/alpinekeys/fetch.sh)).
OpenWrt's two keys are copied by [fetch.sh](../../internal/formats/apk/openwrtkeys/fetch.sh) from OpenWrt's keyring and checked at a second
place; a test pins every key id.

| Key | Taken from | Checked at |
|---|---|---|
| `openwrt-25.12.pem`, ECDSA P-256, key id `026c4bef63b5dcffaf46115a5f610f76` | `apk/` of `https://git.openwrt.org/keyring.git` at `f0670054fd3a`, the commit `PKG_SOURCE_VERSION` of `package/system/openwrt-keyring/Makefile` on OpenWrt's branch `openwrt-25.12` pins ([fetch.sh](../../internal/formats/apk/openwrtkeys/fetch.sh)) | byte for byte the `/etc/apk/keys/openwrt-25.12.pem` of `openwrt/rootfs:x86-64-25.12.6` (APK-1's [fixture](../../internal/formats/apk/adb/testdata/openwrt-25.12.pem)); the signature of release 25.12.6's indexes, below |
| `openwrt-snapshots.pem`, ECDSA P-256, key id `51137f08ad577844d5fcfffda85dfb2f` | the same commit and directory | the signature of the snapshots' index, below |

OpenWrt's key page (`openwrt.org/docs/guide-user/security/signatures`) answered a bot challenge, not the page, so it is no second place.
Measured once on 2026-12-17 (not a test): three live indexes read with the embedded keys by the remote's own reader (now `verifiedIndex`):

| Index below `https://downloads.openwrt.org/` | Bytes | Packages | Verified by | File names with `~` |
|---|---:|---:|---|---:|
| `releases/25.12.6/packages/x86_64/base/packages.adb` (the preset's probe) | 110,925 | 743 | `openwrt-25.12.pem` | 153 |
| `releases/25.12.6/targets/x86/64/packages/packages.adb` | 14,982 | 95 | `openwrt-25.12.pem` | 11 |
| `snapshots/packages/x86_64/base/packages.adb` | 118,054 | 757 | `openwrt-snapshots.pem` | 155 |

## The virtual repository

A virtual repository merges its members' files of a directory on a request and signs the merge with its own key (R-APK-018); a package
is served from the member whose entry the merge kept (R-APK-019). The core merges no apk path: `Strategy` answers `FirstMatch` for every
path and the handlers plan the members themselves, as Helm's do.

```mermaid
sequenceDiagram
  participant C as apk
  participant V as virtual.go
  participant R as Resolver (core)
  participant M as members
  participant K as rendition cache
  participant G as merge.go
  C->>V: GET dir/APKINDEX.tar.gz
  V->>R: Plan of dir/APKINDEX.tar.gz
  V->>M: per member: Stat (local) or Metadata (remote; the cache view when the caller may not fill), both files
  V->>K: Get(key of members, sums, settings, rules, keys, endpoint, fingerprint)
  alt kept, KeepsPackage answers unchanged
    K->>V: files, winners, date
  else
    V->>M: read, parse, currentKeys (remote)
    V->>G: mergeDirectory(parts, keep, signers)
    G->>V: files, winners
    V->>K: Put (not when a member was left out)
  end
  V->>C: the file, ETag, Last-Modified
  C->>V: GET dir/libfoo-1.0-r0.apk
  V->>V: the same merge: the winner of libfoo 1.0-r0
  V->>R: Plan of the package: the winner admitted?
  V->>M: the winner's item, or its remote engine
```

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/apk/virtual.go) | The virtual adapter (no core merge), `handleVirtualIndex`, `serveVirtualPackage` (`packageMember`: the index's merge, else one over the package's plan for a caller whose grants name packages; `vresult.failed`: the failure of a left-out member of the plan that answers in place of `404`, Q-APK-93770; `delivering`: the plan without the remote members whose delivery rules hold the package back, and the refusal that answers after a failure, R-REPO-019 step 7); per request the plan, the members' files, the key of the kept merge and its claim decisions (`unpack`, `valid`), what a member lets in (`admits`: the endpoint's view, the claims, the delivery rules; `keep`: that and what a restricted member stored), the left-out members (`Cache-Status: quader; detail=partial`), a withheld local member, whose 503 the merge answers (Q-APK-80), one meter for the entries of every member, held through the merge (Q-APK-83), a second one for what a merge returns (`vresult.held`), which every reader of a `vresult` gives back with `release` (Q-APK-45341), the dating of a merge and of an endpoint's cut at the answer (`serveDated`; [docstamp](../../internal/formats/docstamp/docstamp.go) and the table `document_stamps`, one date for every replica, Q-APK-47, Q-APK-45390) |
| [merge.go](../../internal/formats/apk/merge.go) | `openIndex` and `decode`, the two steps of an upstream's index, between which it is verified; `readOwn`, the one step of an index Quader built (Q-APK-1592); both through `readFrame`, which holds an index to its sizes and no ratio (Q-APK-16630); `decode` also holds the `pkgname-spec` (Q-APK-84), so the merge signs none that leaves the directory; `mergeDirectory`: the winner per name and version across both files (Q-APK-46), per file (`fileMerge`) the winners' entries, each copy charged before it is made (Q-APK-45341); one whole file signed again byte for byte (`Resign` of [apkindex](../../internal/formats/apk/apkindex/apkindex.go) and [adb](../../internal/formats/apk/adb/write.go)), any other written anew with the virtual's description; `Packages.adb` keeps the first holder's `pkgname-spec`, `APKINDEX.tar.gz` the entries whose lines apk reads (Q-APK-4660); a `Packages.adb` past its format's bound is marked `tooLarge` and refused alone (Q-APK-4661) |
| [formatdata/apk/index.go](../../internal/formatdata/apk/index.go) | `Signers` (the custody's signers of a repository, shared with the indexer, each a `repokeys.Opaque` that signs and shows its public part and is no key type, Q-ARCH-1503) and `DirIdentities` (what a restricted remote member stored, by name, version and identity, Q-APK-49) |

An upload through the virtual repository reaches its deploy target by the dispatcher (the PUT route serves the class `local` only). The
virtual's key is the custody's, created with the repository like a local's; `-/keys/` serves it.

## The setup and the screens

The setup page offers two clients, the one program in its two distributions (R-APK-021): `apk` on Alpine Linux and `apk-openwrt`. Both
put the repository's keys under `/etc/apk/keys/` and the token into `/root/.netrc` or a list file only root reads; the upload reads it
from standard input, and only the key fetch's credential stands on wget's command line while it runs (Q-APK-60).

```mermaid
flowchart LR
  setup["setup.go<br/>clients, templates"] --> page["setup page<br/>Alpine, OpenWrt"]
  guide["guide.go, guide/*.md"] --> page
  rows[("apk_packages")] -- "ViewRows, FindVersions" --> view["view.go<br/>Describe, Find, Metadata"]
  view --> version["version page<br/>apk-facts.ts"]
  dirs[("apk_index_dirs")] -- "ApkDirStates" --> state["index panel<br/>apk.packages"]
  keys["repokeys rsa<br/>RSAKeyIDOf"] --> panel["signing-key panel<br/>-/keys/&lt;keyName&gt;"]
```

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/apk/setup.go) | The clients and the templates of each class: the keys, the lines of the repository's directories, the token in `/root/.netrc` (Alpine) or in a list file (OpenWrt), the install, a publish by `curl --config -` |
| [setup_dirs.go](../../internal/formats/apk/setup_dirs.go) | `SetupFacts`: the directories each client's lines name, from the units of the index state: a release by the host's, each client without the other distribution's, 16 at most (Q-APK-37450) |
| [guide.go](../../internal/formats/apk/guide.go), [guide/](../../internal/formats/apk/guide) | The guide's topics; their titles in [guide-titles.ts](../../web/src/app/features/guides/guide-titles.ts) |
| [view.go](../../internal/formats/apk/view.go) | `Find` (a keyword is an origin, a text the description, Q-APK-56), `Describe` and `Metadata`: one version's files per directory, a fact at the top where every file has it alike and in each file where it differs (`metadataOf`, Q-APK-37451), the relations unlinked (Q-APK-57) |
| [scripts.go](../../internal/formats/apk/scripts.go) | `ScriptFiles`: the version's files with the word that tells one from the other, the architecture and, where two directories have the same one, the directory (R-APK-11560) |
| [apk-facts.ts](../../web/src/app/views/packages/apk-facts.ts) | The version page's facts and files of an apk version |
| [apk-upload-dialog.ts](../../web/src/app/features/repositories/content/apk-upload-dialog.ts), [apk-api.ts](../../web/src/app/api/apk-api.ts) | **Upload package**: the file, the directory and the architecture from the index state's directories, sent through `/files/` with the upload token (Q-UI-2450) |
| [repository-signing-keys.ts](../../web/src/app/features/repositories/repository-signing-keys.ts) | For the kind `rsa`: the address of each served key file and the refusal of a key that is not RSA (Q-UI-2365) |
| [repository-index-state.ts](../../web/src/app/features/repositories/repository-index-state.ts) | A directory as the unit, with its count of live packages (member `apk` of the index state, Q-UI-2366) |

The renders seed four repositories ([apk.ts](../../web/e2e/renders/apk.ts)): `alpine-local` with one package in two architecture
directories, `alpine-cdn` (Alpine's preset, offline), `openwrt-downloads` and the virtual `alpine-all`.

## The leaves

Four packages below [internal/formats/apk](../../internal/formats/apk), written from apk's manual pages and from observed bytes
(Q-APK-13; apk-tools is GPL-2.0-only, nothing of it is copied). They import the standard library, `errs`, `untrusted` and each other; crypto
is `crypto/rsa`, `crypto/ecdsa` and `crypto/x509`.

```mermaid
flowchart LR
  pkg2[".apk v2<br/>gzip members"] --> apkfile
  pkg3[".apk v3<br/>ADB pckg"] --> adb
  ndx2["APKINDEX.tar.gz"] <--> apkindex
  ndx3["Packages.adb<br/>ADB indx"] <--> adb
  apkfile --> version
  adb --> apkfile
  adb --> version
  apkindex --> apkfile
  apkindex --> version
```

| Package | File | Responsibility |
|---|---|---|
| [version](../../internal/formats/apk/version) | [version.go](../../internal/formats/apk/version/version.go) | The version grammar and apk's order (R-APK-005): `Parse`, `Valid`, `Compare` |
| | [dependency.go](../../internal/formats/apk/version/dependency.go) | A dependency `<name>[<op><version>]`, `!` for a conflict; the match bits of the v3 schema (`Match`, `FromMatch`, which takes only what `ParseDependency` reads back from the text) |
| [apkfile](../../internal/formats/apk/apkfile) | [info.go](../../internal/formats/apk/apkfile/info.go) | `Info`, the package info both generations share; the identity `Q1`/`Q2` (`Checksum`, `ParseChecksum`); name and architecture rules; the two refusals `Invalid` (`apk_package_invalid`) and `InvalidIndex` (`content_refused`, Q-APK-22) |
| | [budget.go](../../internal/formats/apk/apkfile/budget.go) | `Budget`: what a decode may build, spent before it is built and charged to the caller (256 MiB, `apk_decoded_bytes`, Q-APK-82); the sizes a package, a dependency and a text cost |
| | [buffer.go](../../internal/formats/apk/apkfile/buffer.go) | `Buffer`: a file a writer builds in memory, each growth charged before it is made (Q-APK-45341); `Charge`, for a charge that may be nil |
| | [members.go](../../internal/formats/apk/apkfile/members.go) | `Members`: one gzip member at a time over one byte reader, the compressed bytes of each hashed (SHA-1, SHA-256, SHA-512) |
| | [apkfile.go](../../internal/formats/apk/apkfile/apkfile.go) | `Read`: a v2 package in one pass (R-APK-003): signature members, the control tar, the data member's SHA-256 against `datahash` (`ErrDataHash`); `ReadSignatures`: the leading signature members alone, each with its offset and size; `ParseSignatureMember`: one member, as the check reads it. Each signature and control member is read through `untrusted.NewGuardedTar` (Q-ARCH-1600), holds entries of the types `0` to `7` only (Q-ARCH-48930) and only zeros after its tar's end (`Padding`, shared with the index's reader, Q-APK-4662); the data member is hashed, not read (H-5091) |
| | [pkginfo.go](../../internal/formats/apk/apkfile/pkginfo.go) | `.PKGINFO`'s `key = value` lines |
| | [scripts.go](../../internal/formats/apk/apkfile/scripts.go) | `ScriptSet`: the scripts of a package as either reader meets them, the seven names apk runs and no other, unread where one stands twice; `ScriptOrder`, the order of a page (R-APK-11560) |
| | [signature.go](../../internal/formats/apk/apkfile/signature.go) | A `.SIGN.<type>.<key>` member: its name, its check (`Verify`), its writing cut after the entry (`Sign`, `SignatureMember`) |
| [adb](../../internal/formats/apk/adb) | [adb.go](../../internal/formats/apk/adb/adb.go) | The schemas' field numbers; the bounded value decoder (an array under the object's tag too, Q-APK-19): the slots read and the budget, identities and commits of at most 64 bytes (Q-APK-82) |
| | [read.go](../../internal/formats/apk/adb/read.go) | The file (`ADB.`, `ADBd`; `ADBc` refused), its blocks, their order, padding and bounds |
| | [sign.go](../../internal/formats/apk/adb/sign.go) | `KeyID` (RSA, ECDSA P-256, Q-APK-23), the signed message, signing and verifying a signature block v0 |
| | [decode.go](../../internal/formats/apk/adb/decode.go) | `ReadPackage` (R-APK-004), which charges the ADB block and what it decodes to, the scripts' texts among it (Q-APK-45340, R-APK-11560); `OpenIndex`, `Frame.Verify` and `Frame.Decode` (R-APK-008, Q-APK-81); `ReadPackageSignatures`: the signature blocks, read up to the first `DATA` block |
| | [files.go](../../internal/formats/apk/adb/files.go) | `fileList`: the walk over the files a package lists, and each `DATA` block held to the next one with content: its place, its size, its hash (Q-APK-22660) |
| | [write.go](../../internal/formats/apk/adb/write.go) | `WriteIndex`: `Packages.adb`, compressed, one signature block per signer; its ADB block is sized from its entries, charged and written once at that size (`blockSize`, Q-APK-45341) |
| [apkindex](../../internal/formats/apk/apkindex) | [apkindex.go](../../internal/formats/apk/apkindex/apkindex.go) | `Write`, `IndexMember`, `Text`: `APKINDEX.tar.gz` as `apk index` writes it (R-APK-007), its list and text charged by their sizes (Q-APK-45341), a long list on several lines; `LongLine`, the line of an entry apk would not read, which an upload is refused for and a merge leaves out (Q-APK-4660); `Open` (the frame, inflated to nothing; each member's tar behind `GuardedTar`, regular files of the type `0`, only zeros after its end, Q-APK-4662, Q-ARCH-48930), `Frame.Verify` and `Frame.Decode` (inflated again, one entry in memory at a time) for the remote (Q-APK-81) |
| [advisorykey](../../internal/formats/apk/advisorykey) | [advisorykey.go](../../internal/formats/apk/advisorykey/advisorykey.go) | The advisory key `<branch>/<origin>` of the adapter ([vuln.go](../../internal/formats/apk/vuln.go)) and the scanning (R-APK-023, [vulnerabilities.md](vulnerabilities.md#apk-the-branch-in-the-key-q-apk-65)); the standard library only |

What the readers keep to: every reader takes `untrusted.Limits`; a crossed bound is `413`, anything else `422`. An entry of an
index that does not read is left out, alone, and counted in the index's `Skipped` (Q-APK-8170); a bound of the whole file is no entry's, so
a decoder asks `Budget.Err` before it leaves one out, and Quader's own index refuses any (`readOwn`). An index reader has a frame and a decode apart: verify the frame of an upstream's index before you
call `Decode`. A field added to `Info` or `Dependency` needs its bytes in `budget.go`; a test fails until they are there. A v3 package's `DATA` blocks are hashed as they stream and held to the ADB block's file list, which is walked in place (Q-APK-22660).

## Fixtures

Each fixture is committed beside the script that made it; the scripts pin their images by digest and need Docker or the network.

| Fixture | Bytes | Made by |
|---|---|---|
| `apkfile/testdata/libjpeg-9f-r0.apk`, `kea-3.2.1-r1.apk` | 1,268, 1,281 | Alpine v3.25 `main/x86_64`, [fetch.sh](../../internal/formats/apk/apkfile/testdata/fetch.sh) |
| `apkfile/testdata/alpine-6165ee59.rsa.pub` | 800 | Alpine's key, out of `alpine:3.25.1` |
| `adb/testdata/464xlat-13.apk`, `openwrt-25.12.pem` | 4,751, 178 | OpenWrt 25.12.6 `x86_64/base` and the key of `openwrt/rootfs:x86-64-25.12.6`, [make-fixtures.sh](../../internal/formats/apk/adb/testdata/make-fixtures.sh) |
| `adb/testdata/Packages-rsa.adb`, `Packages-ecdsa.adb`, `keyids.txt`, `test-*.pub` | 997, 791 | `apk mkndx` of apk-tools 3.0.12 over `libjpeg-9f-r0.apk` (v2) and `464xlat-13.apk` (v3), signed with a test RSA and a test ECDSA P-256 key; the same script |
| `adb/testdata/Packages-spec-absolute.adb`, `Packages-spec-parent.adb`, `test-spec.pub` | 430, 423, 178 | `apk mkndx --pkgname-spec` of apk-tools 3.0.12 with an address and with `..`, [make-pkgname-spec.sh](../../internal/formats/apk/adb/testdata/make-pkgname-spec.sh), which then shows where `apk fetch` asks for the package |
| `adb/testdata/mkpkg-files.apk` | 652 | `apk mkpkg` of apk-tools 3.0.12 over four files with content, links and empty files, [make-mkpkg-files.sh](../../internal/formats/apk/adb/testdata/make-mkpkg-files.sh) |
| `adb/testdata/mkpkg-scripts.apk` | 397 | `apk mkpkg` of apk-tools 3.0.12 with every script and a trigger on two folders, [make-mkpkg-scripts.sh](../../internal/formats/apk/adb/testdata/make-mkpkg-scripts.sh) |
| `apkindex/testdata/APKINDEX.tar.gz` | 503 | `apk index --rewrite-arch x86_64` of apk-tools 2.14.13, compared byte for byte with 3.0.12's, [make-fixtures.sh](../../internal/formats/apk/apkindex/testdata/make-fixtures.sh) |
| `version/testdata/order.txt` | 200 pairs | `apk version -t` of apk-tools 3.0.12, [make-order.sh](../../internal/formats/apk/version/testdata/make-order.sh) |

## Tests

| Tier | Where | Seconds | Data |
|---|---|---|---|
| Unit, the leaves | `apkfile`, `adb`, `apkindex`, `version`; what a decode may build in `budget_test.go` and [adb/bounds_test.go](../../internal/formats/apk/adb/bounds_test.go); a package's data against its list in [adb/files_test.go](../../internal/formats/apk/adb/files_test.go) | about 1, most of it the RSA test keys (2,048 bits, once per test binary) | the fixtures above |
| Unit and kit, the format | [internal/formats/apk](../../internal/formats/apk): the kit (`TestR_APK_001_R_APK_026_Conformance`) over an in-memory twin of the data port ([mem_test.go](../../internal/formats/apk/mem_test.go)), the routes, the upload's answers, exposure and an endpoint's cut ([exposed_test.go](../../internal/formats/apk/exposed_test.go), checks 29 and 35) | about 1 | `apktest` packages of about 575 bytes, OpenWrt's `464xlat-13.apk` |
| Unit, the indexes | `dirindex` (both indexes, co-signing, the empty v2 index, a directory at its bounds), an entry's counted size in `apkindex` and `adb`, [repokeys](../../internal/repokeys/rsa_test.go) (the kind `rsa`), [formatdata/apk](../../internal/formatdata/apk/index_test.go) (`TestR_APK_012_ThePortsSignersSignTheIndexesAsTheKeysDid`: the port's signers are no key type and sign both indexes byte for byte as the keys themselves, 0.1 s) | about 1.5, most of it 4,096-bit keys | `apktest` packages, `464xlat-13.apk`, `adb/testdata/test-rsa.pub` |
| Unit, the remote | [internal/formats/apk](../../internal/formats/apk): the kit's remote, delivery and catalogue checks, [remote_test.go](../../internal/formats/apk/remote_test.go) (the signature, the identity, the key change, the stage), the directories of a test in [probe_directories_test.go](../../internal/formats/apk/probe_directories_test.go) and of a mirror in [mirror_test.go](../../internal/formats/apk/mirror_test.go), [probe_test.go](../../internal/formats/apk/probe_test.go), the order of verify and decode in [verify_first_test.go](../../internal/formats/apk/verify_first_test.go), the charges of an index, a package, a merge and the connection test in [charge_test.go](../../internal/formats/apk/charge_test.go), an entry that does not read in [skipped_test.go](../../internal/formats/apk/skipped_test.go), the `pkgname-spec` in [pkgname_spec_test.go](../../internal/formats/apk/pkgname_spec_test.go), the keys of `adb` and `alpinekeys`; [validate_apk_test.go](../../internal/repository/validate_apk_test.go) and [upstream_settings_test.go](../../internal/repository/upstream_settings_test.go) | about 1, most of it two RSA keys made once | `apktest` packages, indexes of up to three packages |
| Unit, the advisories | [vuln_test.go](../../internal/formats/apk/vuln_test.go) (the real record `ALPINE-CVE-2026-143862`, R-VULN-009's table in apk's order), [advisorykey_test.go](../../internal/formats/apk/advisorykey/advisorykey_test.go) (the key of every path shape) | milliseconds | one trimmed OSV record of 2.3 KB ([testdata/osv](../../internal/formats/apk/testdata/osv)) |
| Unit, OpenWrt | [remote_openwrt_test.go](../../internal/formats/apk/remote_openwrt_test.go) (a feed signed with an ECDSA key, its packages in a feed's directory, the preset's probe), the merge of a feed in [merge_test.go](../../internal/formats/apk/merge_test.go), the keys of `openwrtkeys` | milliseconds | `464xlat-13.apk`, one `apktest` package, an ECDSA key made once |
| Integration, the remote | [test/integration/apkremote](../../test/integration/apkremote) against the counting tree of [test/apkstub](../../test/apkstub/stub.go): an index fetched once in its period, a package stored once, a forged package and an index of another key refused, a key change with and without a fetch, the stages `signature`, saved and unsaved, and `directories`; OpenWrt's feed ([openwrt_test.go](../../test/integration/apkremote/openwrt_test.go)): its packages asked before `packages.adb`, the `.asc`, the rows' architecture | about 6, of which the stack's start most; OpenWrt's case about 1 | packages of about 600 bytes, `464xlat-13.apk`, indexes under 1 KiB |
| Unit, the virtual | [merge_test.go](../../internal/formats/apk/merge_test.go) (the winners, a claim, the byte-for-byte signing, another `pkgname-spec`, a line apk does not read, a `Packages.adb` past its bound, the dating), `ServesName` in [remote_test.go](../../internal/formats/apk/remote_test.go), the probe through a virtual in [probe_test.go](../../internal/formats/apk/probe_test.go), a member the caller may not fill in [virtual_fill_test.go](../../internal/formats/apk/virtual_fill_test.go), `Resign` in `apkindex` and `adb` | under 1 | indexes of up to two packages, the two RSA keys of the remote's tests |
| Integration, the virtual | [test/integration/apkvirtual](../../test/integration/apkvirtual): uploads through the virtual, both merged indexes against the stub's remote and a local, the virtual's key, the claimed name, each package from its winner, a directory of the remote alone signed again, `304`; a first upload and a restore from the trash can compared with the upstream's indexes; an endpoint with rules that does not fill | about 10, of which the stack's start most | the stub's tree, three `apktest` packages, two imported keys of 2,048 bits |
| Unit, the signatures | [signatures_test.go](../../internal/formats/apk/signatures_test.go) (detection: Alpine's package, a v3 package with a signature block, none for the indexes, a key file, a cut file), the kit's signature and gate cases, [apkrsa_test.go](../../internal/signatures/scheme/apkrsa/apkrsa_test.go) (Alpine's 18 keys, another key, another data member, RSA256 and RSA512, DSA) | about 0.5, most of it one 2,048-bit key | `libjpeg-9f-r0.apk`, `464xlat-13.apk` with a block spliced in |
| Integration, the signatures | [test/integration/signatures/apk_test.go](../../test/integration/signatures/apk_test.go): Alpine's package uploaded reads **Verified · public** under `alpine-keys`; [upstream_keys_test.go](../../test/integration/signatures/upstream_keys_test.go): a remote's keys check its own packages' signatures and no other remote's | about 5, of which the stack's start most | `libjpeg-9f-r0.apk` |
| Integration | [test/integration/apklocal](../../test/integration/apklocal): the upload through the authentication and the grants, the row and the properties in PostgreSQL, delete, restore, purge; a full directory and its sums ([full_test.go](../../test/integration/apklocal/full_test.go)); the indexes after two uploads, a reindex, a next key and the deletes ([index_test.go](../../test/integration/apklocal/index_test.go)); a package matched against a seeded advisory by its origin and branch ([vuln_test.go](../../test/integration/apklocal/vuln_test.go)); the indexes on an endpoint with rules | about 19, of which the stack's start 7 and the endpoint's case 4 | Alpine's `libjpeg-9f-r0.apk`, `apktest` packages, `464xlat-13.apk` |
| Web unit | [apk-upload-dialog.spec.ts](../../web/src/app/features/repositories/content/apk-upload-dialog.spec.ts) (the fields from the index state, the refusals before sending, a refusal of the publish, the name and version of a file name) and the apk case of `repository-content.spec.ts`; the directories in the forms and the connection test, [apk-directories.spec.ts](../../web/src/app/features/repositories/apk-directories.spec.ts) | about 1.5 | a file of 512 bytes |
| e2e, set `apk` | [test/e2e/apk_clients_test.go](../../test/e2e/apk_clients_test.go): apk of Alpine 3.25 and 3.22 and of OpenWrt 25.12 run the virtual repository's setup snippets and install from both indexes, a `401` without the `.netrc` ([the apk tests](e2e.md#the-apk-tests)) | the go test 23 s, the step 72 s on a running cluster | three packages of 300 to 600 bytes, the stub's tree |

The tests name their requirement (`TestR_APK_003_…`). Run the integration areas with
`make integration-run ARGS="./test/integration/apklocal/ ./test/integration/apkremote/ ./test/integration/apkvirtual/"`.

Fuzz targets, whose seeds run in every `go test`: `FuzzR_APK_003_Read` (apkfile), `FuzzR_APK_004_ReadPackage` and
`FuzzR_APK_008_ReadIndex` (adb), `FuzzR_APK_007_Read` (apkindex). Run one locally:

```sh
go test ./internal/formats/apk/adb -run '^$' -fuzz '^FuzzR_APK_004_ReadPackage$' -fuzztime 1m -fuzzminimizetime 1s  # example
```

Without `-fuzzminimizetime` go test spends up to a minute shrinking each new input of the 4,751-byte seed and reports 0 executions a
second meanwhile. The nightly job `fuzz-readers` runs them in its rotation ([formats.md](formats.md#fuzzing)).
