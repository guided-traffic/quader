# Alpine and OpenWrt · apk repositories in the local, remote and virtual class

> **State (2026-12-17):** specified, not built. Specified in this change: [formats/alpine.md](../../spec/formats/alpine.md) (R-APK-001 to
> R-APK-026, Q-APK-1 to Q-APK-18, H-4020 to H-4027) and on the owning pages the presets' rows of R-REPO-062
> ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), R-SIG-002's row ([signatures.md](../../spec/signatures.md)) and
> the ecosystem `Alpine` in R-VULN-003 ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md)). Ten packages of the format;
> the key custody and the index regeneration are RPM-1 and RPM-2 of [rpm-plan.md](rpm-plan.md) ([R-REPO-080](../../spec/repositories-and-proxy.md#r-repo-080--signing-keys-of-a-repository-whose-format-signs-its-index), [R-REPO-081](../../spec/repositories-and-proxy.md#r-repo-081--index-builds-of-a-format-that-builds-its-index)), which APK-3 waits for; OpenWrt's ECDSA P-256 key adds a key kind to RPM-1's store (APK-9). One question to the owner:
> whether OpenWrt is served in this phase (Q-APK-16, recommended yes). A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-17 against `main` at `9c2924ad3`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in apk-tools' source at `v2.14.14`, `v3.0.5` or `v3.0.12` (and `master` at `61ca2f6`), or in OpenWrt's
`openwrt-25.12` branch; **[V-docker]** run on 2026-12-17 in the official images `alpine:3.22.8` (apk-tools 2.14.13), `alpine:3.25.1`
(apk-tools 3.0.12) and `openwrt/rootfs:armsr-armv8-25.12.6` (apk-tools 3.0.5), without network but for a local HTTP server; **[V-live]** one
request to the upstream named, on 2026-12-17; **[I]** computed or inferred. Builder-days and the seconds of tests to come are estimates [I].

## apk in one flow

An `apk add` through a virtual repository over a local and a remote of Alpine's CDN, and a publish through the same URL:

```mermaid
flowchart TB
  S["setup: .netrc, the virtual's key into /etc/apk/keys,<br/>&lt;repo&gt;/v3.25/main in /etc/apk/repositories"] --> U["apk update: GET v3.25/main/x86_64/APKINDEX.tar.gz<br/>(Packages.adb on a v3 line)"]
  U --> A401{"401?"}
  A401 -- "yes" --> NR["retry with .netrc (Alpine)<br/>or the URL's user (OpenWrt)"]
  NR --> VM
  A401 -- "no (anonymous)" --> VM["the virtual: the same path of each member (APK-5)"]
  VM --> LO["local: its generated pair of indexes,<br/>built by the index job (APK-3)"]
  VM --> RE["remote: the upstream's index, fresh 600 s,<br/>stored only if apk.upstreamKeys verifies it (APK-4)"]
  LO & RE --> MG["merge: first member wins, claims keep remotes out;<br/>signed .SIGN.RSA256.&lt;keyfile&gt; and ADB SIG v0 with the virtual's RSA 4096 key"]
  MG --> CL["apk verifies the index with /etc/apk/keys/&lt;keyfile&gt;"]
  CL --> PK["GET v3.25/main/x86_64/&lt;name&gt;-&lt;version&gt;.apk<br/>from the member whose entry won"]
  PK --> ID{"remote: identity of the bytes<br/>= the verified index's?"}
  ID -- "no" --> E502["502, nothing stored"]
  ID -- "yes" --> OK["stored, served; apk checks the identity again"]
  P["curl -T foo-1.0-r0.apk …/alpine/v3.25/main/x86_64/foo-1.0-r0.apk"] --> DT["the deploy target: package read, name, arch,<br/>once per directory (APK-2)"]
  DT --> LO
```

## The platform, today and what apk needs

| Topic | Today [V] | What apk needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| Per-repository signing keys | Two copies, each OpenPGP and of one format: Debian's `deb_signing_keys` ([00061_deb_signing_keys.sql](../../../internal/meta/postgres/migrations/00061_deb_signing_keys.sql), [keys.go](../../../internal/formatdata/deb/keys.go), [reseal.go](../../../internal/formatdata/deb/reseal.go)) and Terraform's `tf_signing_keys` ([keys.go](../../../internal/formatdata/terraform/keys.go), sealed through `secrets.Register`) | a raw RSA 4096 key per local and virtual repository, sealed, with rotation | none of apk's own: the RPM plan's platform package of key custody, which generalises both; apk asks for the key type `rsa-4096` without OpenPGP, the PKCS#1 and PKCS#8 import and the key id of R-APK-010 | R-APK-010 (APK-3, on the RPM plan's package) |
| RSA key generation | the installation identity's `rsa-4096` ([keytype.go](../../../internal/signing/keytype.go)) | a 4096-bit key per repository | none: the platform's generator | R-APK-010 |
| Job-built, signed indexes | `deb-index` ([jobs.go](../../../internal/formatdata/deb/jobs.go), [wire_deb_index.go](../../../internal/app/wire_deb_index.go)), the publication port of generated items | a pair of indexes per architecture directory, one transaction | none of apk's own: the RPM plan's index job; apk adds its renderer and the directory as the unit | R-APK-009 (APK-3) |
| Paths of any depth | `Route.Match` overrides a template ([route.go](../../../internal/formats/route.go)) | `<path>/<arch>/<file>` of zero to six directories | none | R-APK-002 (APK-2) |
| Upstream keys of a remote | `deb.upstreamKeys`, the format's own setting ([settings.schema.json](../../../internal/formats/deb/settings.schema.json)); the Debian presets carry them ([format.go](../../../internal/formats/deb/format.go), Q-REPO-379) | `apk.upstreamKeys`, PEM RSA and ECDSA keys, required | the format's own settings schema; the presets as Debian's | R-APK-016, R-APK-017 (APK-4) |
| The connection test's stages | being built by CT-1 to CT-3 (`internal/outbound/conntest.go` is not on `main` at `9c2924ad3` [V]) | a stage "the index's signature" | a stage of the format's own on the recorder CT-1 builds | R-APK-017 (APK-4, after CT-1) |
| Advisory keys | `evaluate.DebianKeys` wired by the ecosystem's name ([keys.go](../../../internal/vuln/evaluate/keys.go), [wire_vuln_eval.go](../../../internal/app/wire_vuln_eval.go)); the store's reads of Debian ([debian.go](../../../internal/vuln/store/debian.go)) | `AlpineKeys`: `<branch>/<origin>` | a second implementation and a second case in the wiring; the store's reads in a file of apk's | R-APK-023 (APK-6) |
| Advisory attribution | Debian's case in [source.go](../../../internal/vuln/advisory/source.go) | "Alpine SecDB via osv.dev, CC-BY-SA 4.0" | one case | R-APK-023 (APK-6) |
| Default ecosystems, public upstreams | npm, NuGet, Debian, PyPI, Go, Maven; `public_upstreams` of npm, nuget, deb, go, maven ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | `Alpine`; `apk: [cdn.alpinelinux.org, dl-cdn.alpinelinux.org]` | two defaults | R-APK-023 (APK-6) |
| Signature schemes and anchors | schemes below [internal/signatures/scheme](../../../internal/signatures/scheme) (`openpgp`, `rawkey`, …); `public-key` anchors; shipped anchors ([shipped](../../../internal/signatures/shipped)), Debian's archive keys as a leaf | `apk-rsa` over a v2 package's control member; the anchor `alpine-keys` | a scheme package `apkrsa`; the anchor from apk's key leaf | R-APK-024 (APK-7) |
| The e2e leg | `FORMATS` and `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); client pods as Debian's ([apt-clients.yaml](../../../deploy/dev/apt-clients.yaml)); [client-images.sh](../../../.github/scripts/client-images.sh) | the set `apk`, three client images | the format's rows, as [formats.md](../../developer/formats.md) step 7 lists them; the word `apk` matches no tracked file below `internal/` and `cmd/` (0 of 7,071) | R-APK-026 (APK-10) |
| Licence of the client's code | apk-tools is GPL-2.0-only [V-doc]; Quader is Apache-2.0 ([LICENSE](../../../LICENSE)) | readers and writers of the formats | Quader's own code from the manual pages, held to apk-tools' output by goldens | Q-APK-13 (APK-1) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-17 | Verdict |
|---|---|---|
| FULL.md block D: "Alpine Linux" and "Opkg" as two rows | OpenWrt 25.12 reads apk [V-docker]; the owner replaced opkg by Cargo | one format `apk` serves both (Q-APK-1, Q-APK-16) |
| Catalog PKG-APK-001: clients from Alpine 3.9.6 and apk-tools 2.10.3 | supported are 3.22 to 3.25, apk-tools 2.14.13, 3.0.9 and 3.0.12 [V-docker, V-live] | the supported releases, tested with 3.22 and 3.25 (R-APK-020) |
| Catalog PKG-APK-002: exactly `<branch>/<repository>/<architecture>/` | OpenWrt's trees are deeper and end in a feed [V-live] | a free path ending in an architecture directory (Q-APK-2) |
| Catalog PKG-APK-003, PKG-APK-006: one index, `.SIGN.RSA.<key>` | Alpine 3.25 publishes `Packages.adb` beside `APKINDEX.tar.gz`; `RSA256` is accepted by every supported apk [V-live, V-docker] | both indexes, `RSA256` and SHA-512 (Q-APK-3, Q-APK-4) |
| Catalog PKG-APK-008: a central key store, keys assigned to repositories, keys in an external secret manager | every per-repository key of Quader is the repository's own, sealed with the key ring [V] | a key per repository; no assignment, no external manager (Q-APK-4) |
| Catalog PKG-APK-010: unsigned repositories with `--allow-untrusted` | — | not offered: every index is signed |
| Catalog PKG-APK-011: the remote proxies `https://pkgs.alpinelinux.org/packages` | that is Alpine's web search; the tree is `cdn.alpinelinux.org` and `dl-cdn.alpinelinux.org/alpine/` [V-live] | the preset `alpine` at `https://cdn.alpinelinux.org/` (Q-APK-17) |
| Catalog PKG-APK-011: remote indexes re-signed only through a virtual | — | the same: a remote passes through, a virtual re-signs (Q-APK-7, Q-APK-9) |
| Catalog PKG-APK-013: credentials in the URL of `/etc/apk/repositories` | Alpine's apk reads `.netrc` after a `401` [V-docker] | `.netrc` on Alpine; the URL only on OpenWrt, whose apk reads nothing else (Q-APK-6) |
| Catalog PKG-APK-014: a companion CLI, `HTTP_AUTH` | OpenWrt's apk ignores `HTTP_AUTH` [V-doc] | not offered; the setup's snippets (R-APK-021) |
| The brief: the set `e2e (alpine)` | legs are named by the format's ID [V] | the set `apk`, the job `e2e (apk)` (Q-APK-15) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| APK-1 | The leaves: the v2 package reader (gzip members, the signature member, the control tar, `.PKGINFO`, the identity and `datahash`), the ADB reader and writer (`pckg` and `indx`, the signature block v0, RSA and ECDSA verification by key id), the v2 index reader and writer (the cut signature member), the version grammar and order, fuzz targets; goldens made once with apk-tools 3.0.12 and 2.14.13 in the official images, each committed with its command | R-APK-003 to R-APK-005, R-APK-007, R-APK-008 (writers) | `internal/formats/apk/apkfile/`, `adb/`, `apkindex/`, `version/` (new), their `testdata/` | unit: Alpine's `libjpeg-9f-r0.apk` (1,268 B) and OpenWrt's `464xlat-13.apk` (4,751 B), goldens of at most 4 KiB, 200 version pairs, about 4 s | 4 | — |
| APK-2 | The format and the class local: descriptor, routes and `Match`, `Classify`, the upload (name, architecture, once), the data port `internal/formatdata/apk` and its migration (packages per directory, their fields and properties), delete and restore, the kit, `RawDeployer`, `ScreenPublisher`, exposure; registration in `all.go`; `api/openapi.yaml`'s enum | R-APK-001, R-APK-002, R-APK-013, R-APK-014, R-APK-025 | `internal/formats/apk/` (`format.go`, `routes.go`, `upload.go`, `errors.go`, `exposure.go`), `internal/formatdata/apk/`, a migration, `internal/formats/all/all.go`, `api/openapi.yaml`, `test/integration/apklocal/` | unit and kit about 1 s; integration `apklocal` about 3 s, packages of 300 to 1,300 B built in the test | 3 | APK-1 |
| APK-3 | The indexes and the key: the renderer of both indexes per directory on the platform's index job, the signatures, the key files and `-/keys/`, co-signing during a rotation, the reindex | R-APK-006 to R-APK-012 | `internal/formats/apk/index.go`, `keys.go`, `handlers_keys.go`, `internal/formatdata/apk/` (the build's reads), `test/integration/apklocal/index_test.go` | unit about 2 s (key generation); integration `apklocal` about 5 s | 2.5 | APK-2, the RPM plan's platform package |
| APK-4 | The class remote: pass-through, `PrepareFill` with `apk.upstreamKeys`, the identity check of a package, the parsed rows, the settings schema, the preset `alpine` with Alpine's 18 keys in a leaf `internal/formats/apk/alpinekeys`, the probe, the connection test's signature stage, the mirror lister; the stub `test/apkstub` | R-APK-015 to R-APK-017 | `internal/formats/apk/remote.go`, `presets.go`, `settings.schema.json`, `alpinekeys/`, `test/apkstub/`, `test/integration/apkremote/` | unit about 0.5 s; integration `apkremote` about 6 s | 3 | APK-2, CT-1 (the stage) |
| APK-5 | The class virtual: the merge per path, first member first, claims, the re-signing, the generated merge keyed by its inputs, packages from the winning member, the deploy target | R-APK-018, R-APK-019 | `internal/formats/apk/virtual.go`, `merge.go`, `test/integration/apkvirtual/` | unit about 0.5 s; integration `apkvirtual` about 4 s | 2 | APK-3, APK-4 |
| APK-6 | Advisories: the adapter and `QualifiedAdapter`, `AlpineKeys` and its store reads, the source's attribution, the default ecosystem and `public_upstreams`; R-VULN-009's paragraph | R-APK-023 | `internal/formats/apk/vuln.go`, `internal/vuln/evaluate/keys_apk.go`, `internal/vuln/store/apk.go`, `internal/meta/postgres/queries/vuln_apk.sql` and its generated code, `internal/app/wire_vuln_eval.go`, `internal/vuln/advisory/source.go`, `internal/config/vulnerabilities.go`, `docs/spec/vulnerability-scanning.md` | unit milliseconds, one record of 2 KiB committed; integration `apklocal` (its own file `vuln_test.go`) about 1 s | 2 | APK-2 |
| APK-7 | Signatures: the declaration, `Detect` and `Gate`, the scheme `apkrsa`, the shipped anchor `alpine-keys` from `alpinekeys`; R-SIG-006's, R-SIG-017's, R-SIG-044's and R-SIG-063's rows | R-APK-024 | `internal/formats/apk/signatures.go`, `internal/signatures/scheme/apkrsa/` (new), `internal/signatures/shipped/` (the anchor), `docs/spec/signatures.md` | unit milliseconds; integration `signatures` about 1 s | 1.5 | APK-1, APK-2, APK-4 (the key leaf) |
| APK-8 | The screens and the setup: the clients `apk` and `apk-openwrt` and their snippets, the guide, the per-format lists of [formats.md](../../developer/formats.md) step 9, the creation flows, the tree, the version page, the key's details, the renders | R-APK-021, R-APK-022 | `internal/formats/apk/setup.go`, `guide/`, `web/src/app/…` (step 9's lists), `web/src/locale/messages*.xlf`, `web/e2e/renders/` | unit milliseconds; web unit about 2 s; renders about 14 pairs, about 3 runner-minutes | 3 | APK-3, APK-4, APK-5 |
| APK-9 | OpenWrt: ECDSA P-256 in the remote's verification, the preset `openwrt` with OpenWrt's two keys, the deep paths and `packages.adb.asc` passed through, the OpenWrt case of `apkremote` | R-APK-015, R-APK-017 (OpenWrt's rows) | `internal/formats/apk/presets.go`, `openwrtkeys/` (new), `test/apkstub/` (an OpenWrt tree), `test/integration/apkremote/openwrt_test.go` | unit milliseconds; integration about 1 s | 1.5 | APK-4 |
| APK-10 | The e2e set `apk`: the client images (`alpine:3.25.1`, `alpine:3.22.8`, `openwrt/rootfs:x86-64-25.12.6` by digest) and their pod manifest, `deploy/dev/e2e.sh`, `client-images.sh`, `e2e-legs.sh` (`FORMATS`, `format_paths`, the job owner, the pins), `release.yml` and `performance.yml`, the five cases | R-APK-020, R-APK-026 | `test/e2e/apkclients/`, `deploy/dev/apk-clients.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/client-images.sh`, `.github/scripts/e2e-legs.sh`, `internal/tools/ciworkflows/e2elegs_test.go`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `test/e2e/apk_clients_test.go` | e2e: the step about 60 s, the leg about 9 runner-minutes | 2 | APK-5, APK-8, APK-9 |

apk: 24.5 builder-days [I], without RPM-1 and RPM-2 of the RPM plan. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | APK-1 (0 to 4), APK-2 (4 to 7), APK-3 (7 to 9.5, once RPM-1 and RPM-2 have landed), APK-5 (10 to 12) |
| 2 | APK-4 (7 to 10), APK-9 (10 to 11.5) |
| 3 | APK-6 (7 to 9), APK-7 (10 to 11.5) |
| 4 | APK-8 (12 to 15), APK-10 (15 to 17) |

The longest chain is APK-1 → APK-2 → APK-4 → APK-5 → APK-8 → APK-10, about 17 days. APK-3 lies beside it and must end by day 10, so the
RPM-1 and RPM-2 have to land by day 7.5; every day it lands later moves APK-3, APK-5 and everything behind them. APK-3, APK-4,
APK-6 and APK-7 run side by side in files of their own: the descriptor's fields of every class are APK-2's alone, so APK-4 and APK-5 add
files and touch no `format.go`; APK-2's migration creates every table of the format, so the later packages add query files of their own
(`apk_build.sql`, `apk_remote.sql`, `apk_virtual.sql`, `vuln_apk.sql`) and never regenerate `models.go`; the key leaf `alpinekeys` is
APK-4's, and APK-7 reads it; `presets.go` and `test/apkstub/` are APK-4's and then APK-9's, never at once; APK-3 and APK-6 add test files of
their own to `apklocal`. APK-6 is the one package in the shared advisory files (the wiring in `wire_vuln_eval.go`, `source.go`,
`vulnerabilities.go`), each a case or a default of apk's own. Without OpenWrt (the owner's option (a)), APK-9 and the fifth e2e case go,
APK-10 depends on APK-5 and APK-8, and the total is 23 builder-days.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-APK-026). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); apk's numbers are estimates [I] that the packages replace by measured ones in §17.

| Tier | apk [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 6 (the leaves 4, the format 2) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 19: `apklocal` 8, `apkremote` 7, `apkvirtual` 4 | 200 | about 19 s over the shards the areas go into |
| e2e leg, minutes | about 9: the step about 60 s (five cases of 5 to 15 s), `make dev-up` and loading three images of 8.5 to 11.4 MB the rest, as Debian's leg with four client images (12.5 minutes, §17) less its larger images | 18 | 0 on a push that does not change apk's own files; about 9 runner-minutes on one that does |
| Client images | the official images by digest with the dev CA added at start, about 29 MB together [V-docker]; nothing to build but the pod's start | — | 0 from the cache |
| Renders, tests / runner-minutes | about 14 / 3 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 9 (`format-apk`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: apk's own reading of Quader's indexes and signatures (apk 3.0.12 the v2 and the v3
  index, apk 2.14.13 the v2 index, OpenWrt's `apk-mbedtls` the v3 index through its mbedtls build); the package URL each client derives
  from the index (`A:`, `pkgname-spec`); libfetch's `.netrc` after the `401` and `uclient-fetch`'s URL credential; what apk prints of
  Quader's `401`. The classes, the merge, the identities, the upstream keys and the bounds are the integration areas', with the requests as
  apk sends them.
- **No size.** Payloads are packages of 300 to 1,300 bytes built at test time, two real packages of 1.3 and 4.8 KB committed, goldens of
  at most 4 KiB; Alpine's 2.4 MB index is never test data. The bounds of 64 MiB and 1,000 entries are unit cases of declared sizes.

**With 25 formats.** apk adds constants and nothing per other format: three integration areas of about 19 s, about 6 unit seconds, one leg
of about 9 runner-minutes that only apk's own paths start, and about 9 minutes in a lane of the nightly. Under the structure §4.4 measured
(every push starting every format's leg) a mean format cost about 28.5 runner-minutes per push and 25 formats 939 [V]; under the owner's
rule of 2026-11-20 a push of shared code runs npm's leg alone, so apk adds 0 to such a push and about 9 to its own. A shared change apk
makes (the advisory keys of APK-6, the scheme of APK-7) runs the tiers below and npm's leg, as every shared change does; what only apk's
clients would show of it is found in the nightly.

## Screens

By the owner's "simple by default" (R-UI-067): **New Alpine repository** offers local, remote and virtual. The local's plain path is the
key and the visibility; its RSA key is generated and stands in the details with **Download key**. The remote's plain path is the key,
**Upstream URL** (`https://cdn.alpinelinux.org/` in the field; **Alpine Linux** and **OpenWrt** as one-click choices), **Authentication** at
None and **Test connection**, whose stages end in "the index's signature"; the upstream keys come with the preset and stand behind the
advanced settings. The virtual's is the key, **Members** and **Deploy target**. The repository's tree lists its architecture directories
with their package counts and the indexes' state. A version's page shows **Origin**, **License**, **Depends**, **Provides**, the sizes, the
maintainer and the build time; the identity, `datahash`, the commit and the SHA-256 stand in the details (R-UI-283). The setup offers
**Alpine** and **OpenWrt**. Rendered before landing in both schemes, wide and narrow, with a local of two architecture directories, a version
of ten dependencies, both setups and the three creation flows (hard rule 11).

## Questions for the owner

**Is OpenWrt served in this phase?** You replaced opkg because OpenWrt moved to apk with 25.12; this is what serving it costs.
Verified: OpenWrt 25.12.6 runs apk-tools 3.0.5 and reads `packages.adb` (`ndx` lines) and `v3` lines, verifies a 4096-bit RSA signature of
an index that apk-tools made, and installs from it; its packages are unsigned v3 packages; it sends credentials only from the URL
[V-docker].

| Option | Cost [I] | For | Against |
|---|---|---|---|
| (a) Alpine only | 23 builder-days | 1.5 days less | OpenWrt's users get nothing, though the ADB code they need is built for Alpine anyway |
| **(b) Alpine and OpenWrt in one format `apk` (recommended)** | 24.5 builder-days; one more client image in the leg (about 15 s) | A team's own router packages in a local, OpenWrt's feeds through a remote, both through a virtual, for 1.5 days: the ECDSA key in the remote's check, the preset with OpenWrt's keys, the token in the URL, one e2e case | On OpenWrt the token stands in a root-only file (H-4020); OSV has no OpenWrt advisories (H-4022) |
| (c) OpenWrt's remote only | about 23.5 | A cache of OpenWrt's feeds | A local of the team's own packages, where a repository manager helps most, is left out |

Recommendation: (b). The spec is written for (b) (Q-APK-16); (a) deletes APK-9, the fifth e2e case and the OpenWrt rows.
