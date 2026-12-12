# Generic files F1 · the remote and the virtual class

> **State (2026-12-12):** in work: GN-P1 and GN-P2 since 2026-12-12. Specified in this change: [formats/generic.md](../../spec/formats/generic.md) (R-GENERIC-009
> and R-GENERIC-010 rewritten, R-GENERIC-020 to R-GENERIC-032, Q-GENERIC-20 to Q-GENERIC-35, H-3230 to H-3233) and the platform work F1
> needs on the owning pages: Q-ARCH-1172 and R-ARCH-005's table ([architecture.md](../../spec/architecture.md)); Q-REPO-543 to Q-REPO-546
> and R-REPO-017, R-REPO-019, R-REPO-021, R-REPO-024, R-REPO-065 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md));
> Q-STOR-719, H-3234 and R-STOR-007, R-STOR-012, R-STOR-017 ([storage.md](../../spec/storage.md)); R-CUR-001 and R-CUR-007
> ([remote-curation.md](../../spec/remote-curation.md)); Q-UI-2009 to Q-UI-2012, R-UI-022 and R-UI-082
> ([api-and-ui.md](../../spec/api-and-ui.md)); R-OPS-049's and R-SIG-026's rows; ADR-410 ([decisions.md](../../decisions.md)). Eight
> packages, two in work. Two questions wait for the owner; neither blocks a package. A package that lands is deleted here in the same
> commit.

Written by the development agent on 2026-12-12 against `main` at `fe41e9ebc`, with LF-2's staged-fill bounds read on the branch `land-lf42`
at `b891c86b5`. Marks: **[V]** read in this repository's code or a test's record; **[I]** computed or inferred. Builder-days and the
seconds of tests to come are estimates [I].

## F1 in one flow

A file through a generic virtual repository whose members are a generic local, an npm local and a generic remote:

```mermaid
flowchart TB
  C["curl GET /files/web/generic-all/tools/x.zip"] --> RH["raw handler: clean path,<br/>Bastion marks files.get"]
  RH --> Q{"a file of a remote or virtual<br/>repository whose format's<br/>protocol is /files/?"}
  Q -- "no (local, folder, write,<br/>another format)" --> FS["files service, as today"]
  Q -- yes --> D["dispatcher ServeFiles:<br/>resolve, decide, route generic.get<br/>(GN-P1)"]
  D --> T["virtual tiers, each member<br/>decided by its own format (GN-P2)"]
  T --> A["(a) generic-local, npm-local:<br/>stored files"]
  A -- miss --> B["(b) generic-remote:<br/>stored files"]
  B -- miss --> U["(c) generic-remote's upstream:<br/>R-REPO-025, one fetch per file,<br/>path rules (GN-P4), staged above one part"]
  A & B & U --> R["200, Quader-Resolved-From"]
  P["curl -T x.bin …/generic-all/up/x.bin"] --> W["files.Deploy: the deploy target's write (GN-P3)"]
  L["GET …/generic-all/tools/"] --> M["merged folder of the members (GN-P5)"]
```

## The platform, today and what F1 needs

| Topic | Today [V] | What F1 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| Serving a remote's or a virtual's file at `/files/` | `/files/` never contacts an upstream (`serveFile` of [handler.go](../../../internal/api/rawfiles/handler.go)); generic has no routes (`Routes()` of [generic.go](../../../internal/formats/generic/generic.go)); the dispatcher mounts `/api/<id>/` for a format with routes ([dispatcher.go](../../../internal/api/dispatch/dispatcher.go), `New`) | the engine and the tiers behind the one address a generic client knows | a format whose `protocolBasePath` is `/files/` declares routes for remote and virtual; the raw handler hands a file's `GET` and `HEAD` to `Dispatcher.ServeFiles`, as it hands a `PUT` to npm (`formatDeploy`, `ServeDeploy` of [files.go](../../../internal/api/dispatch/files.go)); no prefix | Q-ARCH-1172, ADR-410, R-GENERIC-020 (GN-P1) |
| The catalogue and the version canon | `checkCatalogue` of [catalogue.go](../../../internal/formats/catalogue.go) refuses a remote format without a lookup by name and a canon | a remote of a format without package names | such a format declares neither; contract version 23 | Q-REPO-545, ADR-410 (GN-P1) |
| Virtual members of any format | `checkMember` of [members.go](../../../internal/repository/members.go) refuses another format; `tiers.servable` asks the virtual's format ([virtual.go](../../../internal/formathost/virtual.go)); `servingMember` of [properties.go](../../../internal/files/properties.go) already classifies by each member's format | a generic virtual over npm, NuGet, Debian members with their own checks | the membership rule follows the protocol; each member decided with its own format's descriptor; tier (c) only for `/files/` remotes | Q-REPO-543, R-REPO-017, R-REPO-019 (GN-P2) |
| A write through `/files/` to a virtual | `Deploy` of [deploy.go](../../../internal/files/deploy.go) answers `405` for every repository that is not local, against R-REPO-021 and R-STOR-007; the decision point already decides on the target (R-AUTHZ-009 rule 5) | upload through a virtual repository | resolve the target and run its write, its format's hand-over included; `Location` names the target | Q-REPO-544 (GN-P3) |
| Delivery rules of a remote | `undeliveredFile` of [delivery_file.go](../../../internal/formathost/delivery_file.go) decides nothing for a path of no package; kit check 23 is written for names | a generic remote that can be narrowed | `section` rules matched on the path for a `PatternSubject: path` format; package-shaped curation answers `422 not_applicable`; check 23's path variant | Q-REPO-545, R-CUR-001, R-GENERIC-024 (GN-P4) |
| The upstream test of a folder | the probe asks the URL itself when the format has no probe path (`probeURL` of [probe.go](../../../internal/proxy/upstream/probe.go)); a folder's `404` is `upstream_error` | a test that says something of a file host | an optional `path` of the test for a format without package names | Q-REPO-546, R-REPO-024 (GN-P4) |
| A virtual repository's folder | R-STOR-017 points to a merged view that no page defines; `Children` of [children.go](../../../internal/files/children.go) lists the virtual's own items | what the generic address serves, shown | the union of the members' folders for a `/files/` virtual, `resolvedFrom` per entry | Q-STOR-719 (GN-P5) |
| One fetch for many clients | `TestCollapse` of [collapse_test.go](../../../test/integration/proxy/collapse_test.go): 100 misses over two replicas, one upstream `GET` of a 400,000-byte body | — | none | R-GENERIC-022 |
| Large fills | R-STOR-118 stages a fill above one part (built on `main`); LF-2's `proxy.staged_fills.*` bounds a replica's staged bytes and a caller's share (`land-lf42`, `b891c86b5`, not on `main`) | files of gigabytes | none: generic declares no fill hook that reads the body, so every fill above one part is staged | R-GENERIC-022 |
| `Range` of a fill in flight | waits for the whole file (H-2928) | — | none in F1 | H-2928 |
| Purge of a remote's cache on restore | `TestR_BAK_008_TheFormatsRegisterTheirPurgers` asks a purger of every remote format | — | `generic-remote` in [fixup/](../../../internal/backup/fixup/) | R-GENERIC-023 (GN-1) |
| A Bastion | the raw handler marks `/files/` as `files.get` before anything else (`routeOf`) | — | none: the hand-over happens after the marking | R-GENERIC-020 |
| Imports | a format imports no sibling (`formatAllowed` of [imports.go](../../../internal/archtest/imports.go)); `internal/api/dispatch` and `internal/files` name no format | — | the hand-over's predicate is the catalog's `protocolBasePath`, never the name `generic` | ADR-410 |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this change):

| FULL.md, the catalog or the spec said | Read on 2026-12-12 | Verdict |
|---|---|---|
| FULL.md F1: "E2E tests: large files to many clients with a single upstream request" | one fetch per file is the engine's and `TestCollapse` shows it with two replicas [V]; a large fill's bounds are R-STOR-117's and R-STOR-118's tests with declared sizes [V] | corrected: one integration case through the generic route, 20 requests of a 4 KiB file; no e2e (Q-GENERIC-34) |
| FULL.md F1: "upload through a virtual repository" (e2e) | `PUT` through `/files/` to any virtual repository answers `405` [V], against R-REPO-021 and R-STOR-007 | corrected: built for every format (GN-P3), shown in process; no e2e |
| Catalog PKG-GENERIC-006: "List remote content", "Propagate query parameters" | no listing protocol of an arbitrary server; a forwarded query fills a path for every later reader | dropped (Q-GENERIC-21, Q-GENERIC-22) |
| Catalog PKG-GENERIC-007: a setting "Retrieve SHA-256 from the upstream" | a companion `.sha256` is a file the remote fetches | narrowed: R-GENERIC-025 answers the companion file; R-GENERIC-013 keeps the header case (P2) |
| Catalog PKG-GENERIC-008: members "local, remote, virtual" | `checkMember` refuses a virtual member until R-REPO-018 [V] | unchanged: local and remote members |
| R-GENERIC-009 (before): `metadataTtlSeconds` answers `422 not_applicable` | a format without the period stores `0` (`ptrOr` of [validate_remote.go](../../../internal/repository/validate_remote.go)) [V] | corrected: the platform's rule, no field |
| R-STOR-012: a `/files/` read "resolves the item (virtual and remote resolution)" | `Stat` reads the addressed repository's own items [V] | generic through its route; every other format's virtual is the live gap H-3234 |
| R-STOR-017: virtual repositories "list the merged view defined in repositories-and-proxy.md" | no page defines it; `Children` lists own items [V] | defined for a `/files/` virtual (Q-STOR-719) |
| R-REPO-065, R-OPS-049, R-SIG-026: "generic: no class remote" | — | rows written (Q-GENERIC-26, Q-GENERIC-35) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| GN-P1 | The hand-over of a `/files/` format's remote and virtual file reads; no prefix; contract 23 with no catalogue and no canon for a format without package names | R-ARCH-005, R-GENERIC-020, R-CUR-007's amendment | `internal/api/dispatch/` (`dispatcher.go`, a new `files_read.go`), `internal/api/rawfiles/handler.go` (`serve`), `internal/formats/` (`formats.go`, `catalogue.go`, `testdata/contract.txt`), `internal/formats/formattest/` (the route checks of such a format, a fixture format), `docs/developer/formats.md` | unit (`internal/api/dispatch`, `internal/formats`): requests and a fixture, +1 s | 2.5 | — |
| GN-P2 | Virtual members of every format for a `/files/` format, each decided by its own; pin rules refused there | R-REPO-017, R-REPO-019, R-GENERIC-010's platform part | `internal/repository/` (`members.go`, `validate_virtual.go`), `internal/virtual/` (`artifact.go`, `explain.go`), `internal/formathost/virtual.go` | unit (`internal/repository`, `internal/virtual`): rows and fakes, +1 s | 2.5 | — |
| GN-P3 | The write through `/files/` to a virtual repository's deploy target, every format | R-REPO-021, R-STOR-007, R-GENERIC-028 | `internal/files/deploy.go`, `internal/api/rawfiles/handler.go` (`formatDeploy` for the target's format, `Location`) | unit (`internal/files`) +0.5 s; integration (`files`): an npm virtual's target takes a tarball through `/files/`, a few hundred bytes, +1 s | 1.5 | GN-P1 (the same `handler.go`) |
| GN-P4 | Path rules of a remote without package names, `422` for what names a package, kit check 23's path variant; the test's `path` | R-CUR-001, Q-REPO-545, R-REPO-024, R-GENERIC-024, R-GENERIC-026's test | `internal/remotecuration/rules/`, `internal/formathost/delivery_file.go`, `internal/formats/formattest/checks_delivery.go`, `internal/api/v1/` (rules, requests, bulks, syncs, examination; the tests), `internal/proxy/upstream/probe.go`, `internal/repository/upstream.go`, `api/openapi.yaml` | unit (`rules`, `formattest`) +0.5 s; kit +0.1 s; integration (`repository`): the test with `path`, +1 s | 3 | GN-P1 (contract 23) |
| GN-P5 | The merged folder of a `/files/` virtual repository | R-STOR-017, Q-STOR-719, R-GENERIC-029 | `internal/files/children.go`, `internal/api/rawfiles/index.go`, the items listing of `internal/api/v1/`, `api/openapi.yaml` (`resolvedFrom` of an entry) | unit (`internal/files`): the merge and the cursor over fakes, +0.5 s; its integration cases are GN-2's | 2 | GN-P2; GN-P4 (the same `openapi.yaml`) |
| GN-1 | The remote class: descriptor, `generic.get`, the remote handler, probes, `DownloadUnitFile`, `NoHeld`, no catalogue, the purger, checksum files of a remote, the type and the limit; the area `genericremote` | R-GENERIC-009, R-GENERIC-021 to R-GENERIC-025 | `internal/formats/generic/` (`generic.go`, `routes.go`, `remote.go`, `checksum.go`), `internal/backup/fixup/generic.go`, `internal/formats/all/` (the rows), `test/integration/genericremote/` on `test/stubkit` | unit and kit +1.5 s; integration `genericremote` about 8 s, files of 64 bytes to 4 KiB | 4 | GN-P1; its path-rule case GN-P4 |
| GN-2 | The virtual class: its handler, a checksum file from the serving member; the area `genericvirtual` with GN-P2's, GN-P3's and GN-P5's generic cases | R-GENERIC-010, R-GENERIC-027 to R-GENERIC-030 | `internal/formats/generic/` (`virtual.go`), `test/integration/genericvirtual/` | integration `genericvirtual` about 8 s, the same data and one npm tarball of a few hundred bytes | 3 | GN-1, GN-P2, GN-P3, GN-P5 |
| GN-3 | Screens, setup and guide per class, the manual | R-GENERIC-031, R-UI-022, R-UI-082, Q-UI-2009 to Q-UI-2012 | `web/src/app/features/repositories/` (`repository-create.*`, `upstream-settings.ts`, `member-picker.ts`, `repository-delivery.ts`, `content/repository-files.ts`, `repository-detail.ts`), `internal/formats/generic/` (`setup.go`, `guide/`), `docs/manual/formats/files.md`, the render selection | web unit a few s; renders about 8 tests (about 1.3 runner-minutes); one shot pair of about 90 KB; Go unit `TestR_GENERIC_031_TheClientSetupPerClass` +0.5 s | 4 | GN-1 (remote), GN-2 (virtual), GN-P4 (the test's `path`), GN-P5 (the listing) |

F1: 22.5 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Days 1 to 5 | Then |
|---|---|---|
| 1 | GN-P1 (to day 2.5), GN-P3 (to day 4) | GN-2 (day 6 to 8) |
| 2 | GN-P2 (to day 2.5); GN-P5 from day 3.5, after GN-P4's `openapi.yaml` | GN-P5 to day 5.5 |
| 3 | GN-P4 (to day 3) | GN-3: the remote's screens from day 6, the virtual's after GN-2 (to day 10.5) |
| 4 | GN-1 (to day 5; its integration area once GN-P1 lands on day 2.5) | — |

The longest chain is GN-P1 → GN-1 → GN-2 → GN-3, about 10.5 days. GN-P1 to GN-P5 name no format: they hold a fixture format or an npm
repository and run in no format's leg.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-GENERIC-032). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); F1's numbers are estimates [I] that the packages replace by measured ones in §17's generic column.

| Tier | F1 [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 6 (GN-P1 to GN-P5 about 3.5, the format about 2.5) | 88 | about 2 s of the unit job's wall time (3,108 package seconds ran in 12.2 minutes, about 4.3 at once) |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 18: `genericremote` 8, `genericvirtual` 8, `files` 1, `repository` 1 | 200 | about 18 s over the shards the areas go into |
| e2e leg, minutes | 0: no leg (Q-GENERIC-34) | 18 | 0 |
| Renders, tests / runner-minutes | about 8 / 1.3 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | 0 | 18 | 0 |

- **"Large files to many clients with a single upstream request"** is one upstream request for many concurrent requests: `TestCollapse`
  shows it for the engine (100 misses, two replicas, one `GET`) [V], and `genericremote` shows that the generic route reaches that engine,
  with 20 requests of a 4 KiB file against a counting stub that holds its answer 300 ms. Size is R-STOR-117's and R-STOR-118's, tested with
  declared sizes and a few streamed parts [V]; no generic test repeats it.
- **No e2e set.** curl on the kind cluster sends the `GET`, `HEAD` and `PUT` an in-process request sends; the sets e03 and e16 already drive
  curl against `/files/` (the comment of `TestEveryRegisteredFormatHasAnE2ELeg` in
  [e2elegs_test.go](../../../internal/tools/ciworkflows/e2elegs_test.go) [V]). What a set would add that no cheaper tier shows: nothing.
  generic stays exempt in that test.

**With 25 formats.** F1 adds constants and nothing per other format: two integration areas of about 8 s each, a few seconds of unit
tests, no e2e leg and no nightly minute. The platform's cases (the hand-over, members of every format, the write through a virtual
repository, path rules, the merged folder) run once with a fixture format or an npm repository, whatever the number of formats; a format
that later declares `/files/` as its protocol adds its own area, not a case in another's. A virtual repository's walk over members of
several formats is shown with two formats, not with every one: the rule is "each member by its own format", which two formats prove.

## Screens

By the owner's "simple by default" (R-UI-067): **New generic repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (empty and required; the installation's registry presets as buttons where an administrator set some),
**Authentication** at None and **Test connection**; a folder's `403` or `404` offers **Try a file**. Upstream details: further hosts, the
negative cache period (1800), the background download on a `HEAD`; Advanced settings: notes, access details, the artifact limit in a field
for twelve digits. The virtual's plain path is the key, **Members** of every format with their icons, and **Deploy target** ("none:
read-only"). The virtual's files view names each entry's member under its name; a digest stands in a file's details (R-UI-283). Rendered
before landing in both schemes, wide and narrow, with a remote that stored a folder of three files and a virtual over a generic local, an
npm local and a generic remote (hard rule 11).

## Questions for the owner

Neither blocks a package: F1 builds the recommended option of each, and the other is a small package of its own.

**1. Is GitHub's release download a well-known upstream of the generic format?**

| Option | For | Against |
|---|---|---|
| (a) No preset (recommended) | An administrator adds `https://github.com/` as an installation's preset (R-REPO-076) in a minute, with the hosts they want | Each installation does it once |
| (b) A preset `github` (`https://github.com/`), a well-known repository `upstream/github` in every installation, switched off (R-REPO-066) | One click for the most common source of tool binaries | `releases/latest/download/<file>` answers another file behind the same path, and a generic remote keeps the first one (H-3231); every installation carries it |

Recommended: (a), because the preset's most used path, `latest`, is the one the immutable cache serves wrong, and a preset of the
installation gives the same click without putting that trap into every installation. Option (b) adds about 1 builder-day to GN-1.

**2. May a generic remote reach private addresses for anyone who may create a remote?**

Today every remote reaches the private ranges, and a project's Owner points a remote at an internal service and reads its answers
(H-6). Another format's remote asks only its protocol's paths, and its format parses what comes back; a generic remote asks any path a
reader names and keeps the raw answer (H-3230).

| Option | For | Against |
|---|---|---|
| (a) As every remote: H-3230 stands, mitigated by `deny_cidrs` and the cluster's egress policy | Nothing to build; an internal file server is a project Owner's act | Every project's Owner reads every unauthenticated `GET` of the pod network |
| (b) A generic remote reaches private addresses only with a flag that a holder of `repositories:write-config` sets, checked at connect time like the denied ranges (recommended) | The common case, a public file host, stays the Owner's plain path; an internal file server is one administrator's act | A per-repository egress scope, the first; about 1.5 builder-days (a package GN-P6 beside GN-P4) |
| (c) Only a holder of `repositories:write-config` creates a generic remote | Simplest rule | A project Owner cannot create a remote of GitHub's releases |

Recommended: (b), because it closes the raw read of internal services for every project Owner while leaving the public file host, the
case F1 exists for, on the plain path; the flag is checked where the denied ranges are already checked, so a DNS answer that changes
after the save cannot pass.
