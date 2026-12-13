# Go F6 · modules in the local, remote and virtual class

> **State (2026-12-13):** GO-1 to GO-10 built (the leaves, the class local, the delete, the remote, the checksum database, the preset and catalogue, the view data and advisories, the virtual, the screens and the setup, the e2e set); GO-11 in work. Specified in this change:
> [formats/go.md](../../spec/formats/go.md) (R-GO-001 to R-GO-023, Q-GO-1 to Q-GO-22, H-3380 to H-3389) and on the owning pages the
> preset's row of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)) and R-SIG-002's row
> ([signatures.md](../../spec/signatures.md)). Ten packages, none of the platform. The owner chose on 2026-12-13 that modules in GitLab reach Quader by
> a publish from their pipeline (Q-GO-9). A package that lands is deleted here in the same commit.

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
| Catalog PKG-GO-007, 009 to 013: five version control upstream kinds | FULL.md F6 names "remote (proxy.golang.org)" | the module proxy protocol only; version control not offered, by the owner's choice (Q-GO-9) |
| Catalog PKG-GO-014: system-wide relay settings, "without configuration for remotes pointing at GitHub or another instance" | proxy.golang.org answers `404` to `sumdb/sum.golang.org/supported` [V-live] | per remote, the database's host in `extraHosts`, Quader's own check besides (Q-GO-12 to Q-GO-14) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| GO-11 | The virtual's screens, which GO-9 built before GO-8 landed: the creation flow of a Go virtual (members, deploy target), its setup page and guide section rendered, the web's Go fakes with the class virtual, the render screens `new-go-virtual` and `setup-go-virtual` in Go's budget | R-GO-019 (the virtual) | `web/src/app/api/testing/fakes-catalog.ts`, `web/e2e/renders/go.ts`, `web/e2e/renders/screens.ts`, `web/e2e/renders/selection.ts`, `web/src/app/features/repositories/` | web unit under 1 s; renders, two or three pairs | 0.5 | GO-8, GO-9 |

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

What GO-1 left for the packages after it [V in its tests, I where marked]: a subfolder module's `git archive` lacks the repository's
root LICENSE that the go command's zip adds [I], so R-GO-006's recipe for a subfolder names it (GO-2); the leaves' sentinel errors become
Q-GO-8's one-line answers (GO-2); a fill whose zip `modzip.Read` had to rewrite is refused, never stored under another hash (GO-4); and
Q-GO-24's ratio bound is measured once over popular modules' zips before GO-4 lands (GO-4).

What GO-7 left: the view's `checksumDatabase` member stays empty until GO-5 writes the state, best by extending `GomodViewVersions`
rather than a second read (GO-5); `readable` in `filter.go` now applies a remote's delivery rules to lists and `@latest` too (GO-4 calls
it unchanged); `api/openapi.yaml` still describes `yanked` as PEP 592's alone (whoever next edits that schema, after MVN-2).

What GO-4 left: the preset `golang` (with `extraHosts: sum.golang.org`) is not declared yet, since a preset makes the product declare its
repository, its words in the Bastion and `upstream-project.ts`, and their tests (GO-6); a remote's zip that is evicted leaves its
`gomod_versions` row live with true hashes, and a refetch overwrites it, so GO-5 takes that row as the recorded hashes and refuses a
refetch with other bytes (GO-5); H-3384 is live (the zip is read whole before its first byte goes out); the remote's create form offers
Go, not rendered yet (GO-9).

What GO-5 left: the virtual's relay of the checksum database (GO-8); a render of a Go remote's settings (`checksumDatabase`,
`privatePaths`), which the render set has no screen for yet (GO-9); a query made during a background download now takes the download's
populate check (`formathost/query.go`, `mirror_host.go`), covered by no test; a version keeps its first record when the policy or the
database changes later (H-3446), a "check again" action later.

What GO-6 left: the manual's
registries table (`docs/manual/administer/upstream-registries.md`) lacks Go and six other formats (GO-9 adds Go, the lander the rest);
R-OPS-049's Helm row still says "no mirror mode yet" (whoever next edits that table).

What GO-8 left: the shadowing case moved into `govirtual`, whose members are still written as rows as Helm's and PyPI's virtual
areas do; a module that one member holds locally and another serves remotely is private to the relay, so the go command verifies
the remote's versions only with the module in `GONOSUMDB` (GO-9's setup guide says so); that the go command reads a virtual and
verifies through its relay is GO-10's e2e case; `schema.d.ts` was edited by hand for the virtual's `go` and is checked by the gate's
`generate-check`.

What GO-10 left: Go 1.27.5 matches a `.netrc` line by host and port, so R-GO-018's `machine <host>` line fails on an instance not on
port 443 (GO-9 writes `host:port`); `go.mod` is shared code and starts the npm leg, so a bump of the Go toolchain, the Go leg's client,
is exercised only in the nightly (left so on purpose); the leg's CI minutes and the nightly's 9 minutes are derived until the first
`e2e (go)` runs, then `nightlyMinutes` and test-cost.md §17 and §42 take the measured ones; the publish builds its zip in code
(`gostub.Zip`) and `curl -T` sends it, the `git archive` path stays at the integration tier.

What GO-9 left: the virtual's creation flow, screens and renders (GO-11), built without GO-8; its guide section's heading
`go.virtual.what` was added in both languages when GO-9 landed on GO-8; the private module paths field renders as the platform's
large textarea for a `maxLength` of 4096 (left so); the preset settings are every format's, so Debian's remote form now shows its preset
keys in the Upstream keys field (rendered in English by GO-9, looked at by the lander in the gate's renders).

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

None open. Modules that live in GitLab: the owner chose (a) on 2026-12-13, a pipeline publishes each tag to a local repository
([Q-GO-9](../../spec/formats/go.md#q-go-9--a-remote-speaks-only-the-module-proxy-protocol)).
