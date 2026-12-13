# Go F6 · modules in the local, remote and virtual class

> **State (2026-12-13):** specified, nothing built, no package in work. Specified in this change:
> [formats/go.md](../../spec/formats/go.md) (R-GO-001 to R-GO-023, Q-GO-1 to Q-GO-22, H-3380 to H-3389) and on the owning pages the
> preset's row of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)) and R-SIG-002's row
> ([signatures.md](../../spec/signatures.md)). Ten packages, none of the platform. One question for the owner is open: modules that live
> in GitLab. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-13 against `main` at `a9524f166`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in Go 1.27.5's source of the go command or in golang.org/x/mod v0.43.0; **[V-live]** one request to the upstream
named, on 2026-12-13; **[I]** computed or inferred. Builder-days and the seconds of tests to come are estimates [I].

## F6 in one flow

A `go get` through a virtual repository over a local and a remote of proxy.golang.org, and a publish through the same URL:

```mermaid
flowchart TB
  G["go env -w GOPROXY=…/api/go/acme/go-all<br/>GONOSUMDB=git.example.com/acme, .netrc"] --> L["GET &lt;module&gt;/@v/list on the virtual"]
  L --> CL{"a claim of the path<br/>in the local member?"}
  CL -- "yes" --> LR["the local's versions only (GO-2)"]
  CL -- "no" --> MG["union of the members' lists (GO-8)"]
  MG --> LR & RR["the remote's list, fresh 600 s (GO-4)"]
  LR & RR --> Z["GET …/@v/&lt;version&gt;.zip from the first member that has it"]
  Z --> CK{"remote: h1: recorded?"}
  CK -- "no" --> LK["lookup and tiles of sum.golang.org<br/>through the remote (GO-5)"]
  LK --> CMP["h1: of the bytes = the log's? else 502"]
  CK -- "yes" --> CMP
  G --> SD["GET sumdb/sum.golang.org/supported: 200<br/>the client verifies through the relay (GO-5)"]
  P["git archive --prefix=…@v1.4.0/ ; curl -T lib.zip"] --> UP["PUT …/go-all/&lt;module&gt;/@v/v1.4.0.zip"]
  UP --> DT["the deploy target: zip rules, go.mod, a version once (GO-2, GO-8)"]
```

## The platform, today and what F6 needs

| Topic | Today [V] | What F6 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| A format whose ID is a keyword | `TestR_ARCH_010_EveryFormatPackageIsRegistered` reads directory names, not package clauses ([checklist_test.go](../../../internal/formats/all/checklist_test.go)); the composition root imports formats under aliases (`helmformat`, `helmdata` of [wire_formats.go](../../../internal/app/wire_formats.go)) | `internal/formats/go` with a clause Go allows | none: the clause `gomod` | R-GO-001, Q-GO-1 (GO-2) |
| Module paths of any depth | `Route.Match` overrides a template for a grammar it cannot state ([route.go](../../../internal/formats/route.go)) | `<module>/@v/<file>` with any number of segments | none | R-GO-002 (GO-2) |
| The e2e leg's paths | each format's list in `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); the word rule for `go` matches 5,255 of the 6,229 tracked files below `internal/` and `cmd/`; [formats.md](../../developer/formats.md) step 7 already says a common word gets explicit paths | a list that matches Go's files alone | none: explicit paths, the word `gomod` for shared files | R-GO-023, Q-GO-1 (GO-10) |
| Digests that are no SHA of the bytes | `Digests` holds SHA-256, SHA-512, SHA-1, MD5 ([hooks.go](../../../internal/formats/hooks.go)); `BeforeArtifact` runs on every road; a `FillInspector`'s error is `502` and stores nothing; `RemoteContext.Data` is the data port ([remote.go](../../../internal/formats/remote.go)) | the log's `h1:` checked against the fill | none: the lookup in `BeforeArtifact`, the hashes through the data port, the comparison in `InspectFill` | R-GO-012, Q-GO-12 (GO-5) |
| A second host for the checksum database | `Query`'s request is the adapter's ([query.go](../../../internal/formathost/query.go)); `Allowed` admits the upstream's host and `extraHosts` ([client.go](../../../internal/proxy/upstream/client.go)) | sum.golang.org beside proxy.golang.org | none: the preset's `extraHosts` | R-GO-013, Q-GO-11 (GO-6) |
| The relay to clients | `Query` keeps an answer per replica up to an hour; a Bastion passes `Volatile` routes through ([bastion.md](../../spec/bastion.md)) | `sumdb/…` through Quader | none | R-GO-014, Q-GO-14 (GO-5) |
| `supported` by the fill permission, quietly | `Host.PathsAllowed` decides an action without an audit event ([host.go](../../../internal/formats/host.go)); whether it takes `cacheFillAction` as is, GO-5 proves [I] | `404` for a caller who may not fill | none | R-GO-014 (GO-5) |
| golang.org/x/mod | indirect at v0.42.0 in [go.mod](../../../go.mod); its `zip` imports `os/exec` [V-doc], and `CheckProcesses` refuses a product package that imports it ([processes.go](../../../internal/archtest/processes.go)) | paths, versions, `go.mod`, `h1:`, the log's client | a direct requirement at v0.43.0, one version; no import of `zip` in the product | Q-GO-3 (GO-1) |
| Errors | `catalog.ShapeText` ([bastion.go](../../../internal/formats/catalog/bastion.go)) | one line the go command prints | none | Q-GO-8 (GO-2) |
| Exposure | `ExposureAdapter` ([exposure.go](../../../internal/formats/exposure.go)); OCI's comparison grammar (oci.md R-OCI-057) | modules on an endpoint with rules | none | R-GO-021, Q-GO-20 (GO-7) |
| Advisories | `VulnerabilityAdapter`; `public_upstreams` defaults to npm, nuget and deb ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | OSV's `Go` matched for the preset's remote | a `go` entry in the default | R-GO-020 (GO-7) |
| The client in CI | every e2e leg installs Go from `go.mod` (`actions/setup-go`, [e2e-leg.yml](../../../.github/workflows/e2e-leg.yml)), 1.27.5; `deploy/dev/e2e.sh` requires `go` | the go command | none: no client image | R-GO-023 (GO-10) |
| A checksum database to test against | x/mod's `sumdb.NewTestServer` [V-doc] | a database the stub serves | none | R-GO-012 (GO-5) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-13 | Verdict |
|---|---|---|
| FULL.md F6: the word `go` matches 4,616 of 5,363 files below `internal/` and `cmd/` | 5,255 of 6,229 tracked files [V] | the same finding, larger: explicit paths (Q-GO-1, GO-10) |
| FULL.md F6 E2E: `go mod download` and `go get` through local, remote and virtual | the classes are the integration areas' (CLAUDE.md, "Once, at the cheapest tier") | one case through a virtual over a local and a remote, one of the `401` (Q-GO-22) |
| Catalog PKG-GO-001: the go command from 1.11 | `GONOSUMDB`, the database and `,` and `\|` lists from Go 1.13 [I] | the go command of every supported release, tested with the pin (R-GO-017) |
| Catalog PKG-GO-003: clients reach a remote only through a virtual | every format's remote answers its protocol [V] | remotes answer too; the virtual is recommended (Q-GO-15) |
| Catalog PKG-GO-004: credentials in the `GOPROXY` URL, recommended | `.netrc` is the go command's default `GOAUTH`, sent over `https` only [V-doc] | `.netrc`; the token never in a URL (Q-GO-17) |
| Catalog PKG-GO-006: a companion client packs and uploads | no go command publishes; the go command zips a tag with `git archive` [V-doc] | `PUT` of a `git archive` zip, the go command's omissions applied (Q-GO-4) |
| Catalog PKG-GO-007, 009 to 013: five version control upstream kinds | FULL.md F6 names "remote (proxy.golang.org)" | the module proxy protocol only; version control the owner's question (Q-GO-9) |
| Catalog PKG-GO-014: system-wide relay settings, "without configuration for remotes pointing at GitHub or another instance" | proxy.golang.org answers `404` to `sumdb/sum.golang.org/supported` [V-live] | per remote, the database's host in `extraHosts`, Quader's own check besides (Q-GO-12 to Q-GO-14) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| GO-1 | The leaves: module paths and their escape, versions and their order, the zip rules and omissions over `untrusted`'s reader, `h1:`, the `go.mod` facts (`modfile`); x/mod direct at v0.43.0 | R-GO-003 to R-GO-005 (the read) | `internal/formats/go/{modpath,version,modzip,gomodfile}/`, `internal/archtest/layers.go` (the leaves), `go.mod`, `go.sum` | unit: strings, zips of a few hundred bytes built in the test, checked against x/mod's `zip.CheckZip`, `zip.CreateFromDir` and `dirhash.HashZip` in the tests; about 2 s | 2 | — |
| GO-2 | The format with the class local: descriptor, routes with their `Match`, the publish by `PUT` and `/files/` (`RawDeployer`, `ScreenPublisher`), the checks, a version once, the case confusion, the store and its migration (versions' hashes and facts, tombstones), `list`, `@latest` and `.info` computed, `.mod` and `.zip` served, every list through one `filter.go`, the Bastion facts; R-ARCH-003's tree, R-ARCH-005's and R-API-079's rows; `docs/developer/go.md` | R-GO-001, R-GO-002, R-GO-005 to R-GO-008, R-GO-022 (the Bastion) | `internal/formats/go/{format,routes,upload,store,hooks,handlers_local,filter,errors,bastion}.go`, `internal/formatdata/go/store.go`, `internal/meta/postgres/migrations/<n>_gomod.sql`, `internal/meta/postgres/queries/gomod.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `test/integration/golocal/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/developer/go.md` | kit `TestR_GO_001_Conformance`; integration `golocal` (routes, publish, repeats, `409`s, lists, `304`), zips of 200 to 600 bytes, about 4 s | 3 | GO-1 |
| GO-3 | The delete with its cascade and the restore, the tombstone's check, no signatures and the receipt attestation; R-MAL-016's, R-SIG-044's and R-SIG-063's rows | R-GO-009 (the delete), R-GO-022 (the signatures) | `internal/formats/go/{delete,signatures}.go`, `test/integration/golocal/delete_test.go`, `docs/spec/malware-scanning.md`, `docs/spec/signatures.md` | kit checks 12, 18, 19, 21, 25; integration `golocal` (delete, restore, a tombstone), about 1 s | 1.5 | GO-2 |
| GO-4 | The remote: upstream requests, periods, immutables, `404` and `410`, the non-canonical `.info` as a query, the version rows of a fill, the classes remote and virtual and every descriptor field they need (the preset and its `extraHosts`, the probe path) ; the counting stub | R-GO-010, R-GO-011 | `internal/formats/go/{remote,handlers_remote,format}.go`, `internal/formatdata/go/remote.go`, `internal/app/wire_gomod_remote.go`, `internal/backup/fixup/gomod.go`, `test/gostub/` on `test/stubkit`, `test/integration/goremote/` | unit: the stub's corpus and hosts, 0.3 s; integration `goremote` (two lists one request, a zip once, `.mod` alone, `404` remembered, `410`, `500`, a query, a rule), modules of one file, about 3 s | 2.5 | GO-2 |
| GO-5 | The checksum database: the settings `checksumDatabase` and `privatePaths`, the lookup in `BeforeArtifact` through x/mod's `sumdb.Client` over `Query`, the tree head's row and the tiles' cache, the `FillInspector`, the policies, the states; the relay routes with `supported`, the private paths' refusal; the stub's test database | R-GO-012, R-GO-014 | `internal/formats/go/{sumdb,verify,settings}.go`, `internal/formatdata/go/sumdb.go`, `internal/meta/postgres/migrations/<n>_gomod_sumdb.sql`, `internal/meta/postgres/queries/gomod_sumdb.sql`, `test/gostub/sumdb.go`, `test/integration/goremote/sumdb_test.go` | unit: the policies over a fake log, 0.3 s; integration `goremote` (verified, second version, mismatch, absent, `require`, unreachable, private, bad signature, the relay and its cache), about 4 s | 2.5 | GO-4 |
| GO-6 | The preset's repository in the project `upstream`, the connection test's hint, the probe, the catalogue's `Lookup` and `VersionProbe`, the shadowing check over `@v/list`, the mirror's `names`; R-REPO-065's, R-REPO-066's and R-OPS-049's rows | R-GO-013 | `internal/formats/go/{catalogue,hint,mirror}.go`, `test/integration/goremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md`, `docs/spec/operations-and-observability.md` | unit: the hint, 0.2 s; kit checks 19 and 22; integration `goremote` (a mirror pass, the shadowing check), about 1 s | 1.5 | GO-4 |
| GO-7 | The view data (module facts, requirements, README, retractions, deprecation, the database state), the extractor of dependencies, `DependencyRanges`, `VersionLiner`, the advisory adapter and `public_upstreams`' default, the runtimes row, `Exposure()` and the list filter | R-GO-009 (the marks), R-GO-020, R-GO-021 | `internal/formats/go/{view,dependencies,cleanup,vulnerability,exposure}.go`, `internal/formats/go/filter.go` (extended), `internal/formatdata/go/facts.go`, `internal/formats/all/runtimes_test.go`, `internal/config/vulnerabilities.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/endpoints.md` | unit (`go`, `formatdata/go`): the range grammar, the kit's ranges and lines, the extractor, about 1 s; integration `golocal` (an endpoint with a range), about 1 s | 2 | GO-2 |
| GO-8 | The virtual: the merged list after claims, a version from the first member, `@latest`, the restricted caller, the deploy target's publish, the relay through a member and the local's private paths | R-GO-014 (the virtual), R-GO-015, R-GO-016 | `internal/formats/go/virtual.go`, `test/integration/govirtual/` | unit: the merge over fakes, 0.2 s; integration `govirtual`, the stub and a local, about 4 s | 1.5 | GO-5 |
| GO-9 | The screens and the setup: the snippets of `go` and `curl` for three classes with `GONOSUMDB`'s prefixes, the guide, the clients in the web's list, the creation flows with the preset, the version page's blocks, the upload on the screen, the renders and the manual's shot | R-GO-006 (the screen), R-GO-018, R-GO-019 | `internal/formats/go/setup.go`, `internal/formats/go/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the module blocks), `docs/manual/` | unit (`go`): every snippet, 0.2 s; web unit under 1 s; renders `go-*` and `setup-go-*`, about 10 tests | 2 | GO-6, GO-7 |
| GO-10 | The e2e set `go`: the stub in the cluster, the two cases, the leg's explicit paths, `e2e-go`, the nightly's `format-go`, test-cost.md's section | R-GO-017, R-GO-023 | `test/e2e/go_test.go`, `deploy/dev/gostub.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/e2e-legs.sh`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `docs/developer/test-cost.md` | e2e, two cases, two modules of one file; the step about 40 s, the leg about 8 runner-minutes | 1.5 | GO-8, GO-6 |

F6: 20 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | GO-1 (0 to 2), GO-2 (2 to 5), GO-3 (5 to 6.5), GO-7 (6.5 to 8.5) |
| 2 | GO-4 (5 to 7.5), GO-5 (7.5 to 10), GO-8 (10 to 11.5) |
| 3 | GO-6 (7.5 to 9), GO-9 (9 to 11) |
| 4 | GO-10 (11.5 to 13) |

The longest chain is GO-1 → GO-2 → GO-4 → GO-5 → GO-8 → GO-10, about 13 days. GO-3, GO-4 and GO-7 run side by side in files of their own:
the descriptor fields of the classes remote and virtual are GO-4's alone, so GO-5, GO-6 and GO-8 touch no `format.go`; every list passes
`filter.go`, which GO-2 writes with the path rules and GO-7 extends with the exposure view, so GO-4 and GO-8 call it and do not change it.
GO-5 and GO-6 both add cases to `goremote` in test files of their own. The `gomod` word of the leg's list starts with GO-4's first shared
file (`wire_gomod_remote.go`), so GO-10 adds no pattern that matches no file.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-GO-023). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); F6's numbers are estimates [I] that the packages replace by measured ones in §17's Go column.

| Tier | F6 [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 5 (the leaves 2, the format 3) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 18: `golocal` 6, `goremote` 8, `govirtual` 4 | 200 | about 18 s over the shards the areas go into |
| e2e leg, minutes | about 8: the step about 40 s, `make dev-up` the rest, as Helm's leg without a client image (§38: the step 33 to 38 s, `make dev-up` 3 min 22 s locally [V]) | 18 | 0 on a push that does not change Go's own files; about 8 runner-minutes on one that does |
| Client image | none: the go command is on the runner for the build [V] | — | 0 |
| Renders, tests / runner-minutes | about 10 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 8 (`format-go`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: the go command's own reading of Quader: its case encoding and prefix probes, its
  `.netrc` sent only over `https`, its `supported` probe and every lookup and tile through the relay with the database's own address
  unreachable, its `h1:` check of what Quader serves against the log and `go.sum`, `GONOSUMDB` keeping the local module from the
  database; and what it prints of Quader's `401`. The classes, the merge, the zip rules, the hashes, the policies and the bounds are the
  integration areas', with the requests as the go command sends them.
- **No size.** Payloads are modules of one file and zips of 200 to 600 bytes built at test time; the bounds of 500 MiB and 10,000 files
  are unit cases of declared sizes and counts, not data.

**With 25 formats.** F6 adds constants and nothing per other format: three integration areas of about 18 s, about 5 unit seconds, one leg
of about 8 runner-minutes that only Go's own paths start, and about 8 minutes in a lane of the nightly. Under the structure §4.4 measured
(every push starting every format's leg) a mean format cost about 28.5 runner-minutes per push and 25 formats 939 [V]; under the owner's
rule of 2026-11-20 a push of shared code runs npm's leg alone, so Go adds 0 to such a push and about 8 to its own. Thirteen more formats
of this shape add about 105 nightly minutes, about 35 per lane over three lanes [I]; lane 2 stood at 159 to 168 minutes after Helm, below
lane 1's 260 [V, §38].

## Screens

By the owner's "simple by default" (R-UI-067): **New Go repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://proxy.golang.org/` in the field; **Go module mirror** as the one-click choice), **Authentication** at None
and **Test connection**, whose hint tells a web site from a module proxy; the checksum database comes with the preset and stands in the
details with the private paths. The virtual's is the key, **Members** and **Deploy target**. A version's page shows **Module**,
**Requires**, the README first, **Checksum database** and **Download**, the marks of a retracted version and a deprecated module; the
`h1:` lines stand in the details (R-UI-283). Rendered before landing in both schemes, wide and narrow, with a version of README, twelve
requirements and the state `Verified`, a retracted version, a deprecated module and the three creation flows (hard rule 11).

## Questions for the owner

### Go modules that live in GitLab: a remote of the forge, or a publish from CI?

The catalog lists version control remotes as P1 (PKG-GO-009, PKG-GO-011, PKG-GO-012) and names your setup there: GitLab CI jobs that
reach a virtual repository. FULL.md's F6 names only proxy.golang.org. Building it is a new cost and a new kind of egress, so it is yours to
decide; F6 is planned without it (Q-GO-9, H-3381).

| Option | For | Against |
|---|---|---|
| (a) No remote of a forge for now: a module's pipeline publishes each tag to a local repository with R-GO-006's two lines; clients set only `GOPROXY` and `GONOSUMDB` (recommended) | 0 builder-days; a published version is checked once by the go command's zip rules and never changes (R-GO-005, R-GO-007), the thing every consumer's `go.sum` pins; no credential of a forge in Quader | One job in every module's pipeline; a module nobody tagged through CI is not in Quader |
| (b) A GitLab remote in F6: tags by GitLab's API, a tag's archive by the API, the module zip built by R-GO-005's rules, subgroups resolved by the API | No publish step; GitLab's modules in Quader as soon as they are tagged | About 6 builder-days [I]; a `read_api` token per GitLab in Quader; zips Quader builds and no database can check; GitLab's archive must equal the go command's `git archive` file set, held by a test per GitLab version |
| (c) Remotes of any forge through `go-import` (also GitHub and Bitbucket, PKG-GO-010, PKG-GO-013, PKG-GO-015) | Every private module path resolvable | About 10 builder-days or more [I]; egress to any host a module path names, which the catalog's own security note warns of |

**Recommendation: (a).** A Go version is the zip a `go.sum` pins, and the pipeline that cuts a tag is the one place that knows it is a
release: publishing there makes Quader hold exactly that version, checked once and immutable, while a forge remote rebuilds zips that
nothing can verify and holds a token to read every repository. (b) becomes worth its six days when a team cannot add a job to its
pipeline.
