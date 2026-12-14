# The sweep · Open features and bugs of the existing components

> **State (2026-12-14):** nothing of it is built. Planned on the owner's order of 2026-12-14 ("Bitte starte nochmal einen Suchlauf
> nach offenen Features und Bugs der bestehenden Komponenten"). Four read-only searchers swept the spec's promises, the platform's and
> the formats' open gaps, and what CI, the issues and the owner's installation show; their 65 findings, verified against the code at
> `e7aac56d2`, become 22 packages, about 39 builder-days, and three questions the owner answered the same evening ([decisions.md](../decisions.md)). A package
> that lands is deleted here in the same commit.

Written by the development agent on 2026-12-14 against `e7aac56d2` (main plus chain 20). Marks: **[V]** read in the code by a
searcher, with its `file:line`; **[R]** read from a log or a run; **[I]** inferred. Builder-days and test seconds are estimates [I].

## What the sweep read

| Searcher | Source | Findings |
|---|---|---|
| S1 · the spec's promises | the 33 "Not built" marks of `docs/spec/`, the coverage record (`origin/coverage`), the 83 `t.Skip`, every screen against CLAUDE.md's product rules | 11: 2 bugs, 2 features, 7 test or doc gaps; no `t.Skip` hides a behaviour |
| S2 · the platform's gaps | the 929 H-gap headings of `docs/security/` and the platform spec pages, about 25 traced into the code | 26: 12 bugs, 8 features, 1 test gap, 5 stale (31 headings) |
| S3 · the formats' gaps | the 290 H-gaps and the `[NV]` marks of the begun formats, their clients' main flows per class, the kit's skips | 17: 6 bugs, 4 features, 6 stale pages, 1 accepted |
| S4 · what runs shows | the last 10 nightly and 15 push runs on `main`, issues #47, #58, #59, the owner's installation (0.301.0, logs of 26 minutes, read only) | 11: 7 bugs, 4 test gaps; no ERROR line, no client answer of 400 or more on his installation |

## Decided by the development agent (his rules answer them)

| Question | Decision | Why |
|---|---|---|
| H-3665: seven formats journal no removal, so a backup older than a removal serves the removed artifact again, a harmful model included | every format journals its removals and restores (SW-3) | a decision at one format holds for every format (rules.md); OCI, Ollama, npm, Debian, Ansible and NuGet already do |
| W82-D: a cleanup rule on a remote OCI repository selects nothing | build it (SW-19) | the owner, 2026-12-13: every begun format whole |
| H-1721: an `onlyAllowed` remote's exact-name lookup tells any reader which names exist upstream | the lookup hides what search and levels hide; a decider (`manage`) sees all (SW-20) | one rule for one question: the search already hides it |
| H-3530: `npm search` drops a package whose stored `latest` a rule hides | the search answers with the newest version the caller may see (SW-20) | a package the caller can install is found; how (index or lookup) is the builder's to measure |
| H-3600: a generic remote's `HEAD` states no digest behind a redirect to another host | the `HEAD` follows the redirect as the `GET` does (SW-21) | the remote follows it for the download already |
| **Resume deletions** while a restored installation's predecessor still runs | refused while the predecessor's heartbeat is fresh (SW-1) | it is the step that deletes what the restored database needs |
| R-OPS-022 promises a reindex with path scope, modes and dry run; R-REPO-016's route is built and accepts virtual repositories | R-REPO-016 stands; R-OPS-022 is merged into it, a remote or virtual repository answers `400` (SW-18) | the built route serves the need; a dry run is added only if a builder finds a correction it would hide |
| The object-store readiness probe logs its own `HEAD` as an upstream request at `INFO` (70 % of a worker's log) | a probe's own call logs at `DEBUG` (SW-12) | the upstream log is for requests made for a client |

## Packages

Order of the slots: data and security first, then CI that measures nothing, then the formats, then the screens, the docs last (they
touch every spec page). Two packages that own the same files never run at once.

| ID | Content | Closes | Files it owns | Tests: tier, data, seconds [I] | Days [I] | Depends on |
|---|---|---|---|---|---|---|
| **SW-1** | A restore writes a new incarnation into the object store's connection marker; an installation that starts with another incarnation is refused, so a predecessor still running (or brought back by GitOps) cannot sweep what the restored database needs; **Resume deletions** is refused while its heartbeat is fresh | H-2750, H-2800 (S2#3) | `internal/backup/`, the start check (`startcheck.go`) | integration `backup`: one restore with `reuse` and a second start (about 10 s, kilobytes) | 1.5 | — |
| **SW-2** | `GET /files/<virtual>/<path>` of a package-format virtual resolves through its members as `servingMember` does (R-STOR-012) | H-3234 (S2#5) | `internal/items/download.go`, the virtual's resolver | integration `virtual`: npm and PyPI virtuals, one file each (about 3 s) | 1.5 | — |
| **SW-3** | Helm, PyPI, Maven, Go, Terraform, generic and Hugging Face journal their removals and restores, so a replay does not serve what was removed; the kit's check replays a removal for every format | H-3665 (RS-38) | those formats' removal hooks, the journal's event list, the kit | kit: one check, every format (milliseconds each); integration `backup`: one replay (about 5 s) | 3 | — |
| **SW-4** | A chart's files are read once per blob digest for OCI and Helm (a bounded cache), not inflated on every view; an Ansible remote's `docs-blob/` answers a revalidation from the stored row's validator | H-2462 (S2#6, #24) | `internal/formats/helm/view.go`, OCI's chart view, `internal/formats/ansible/` docs blob | unit (milliseconds) | 2 | — |
| **SW-5** | A fresh Bastion replica knows the formats' declared body reads before its first handshake; a miss passed through unstored during an object-store outage is not marked counted; a client's broken TLS handshake logs below `WARN`, without the address | H-2359 (S2#11, #12, S4#10) | `internal/bastion/` | unit (milliseconds) | 1.5 | — |
| **SW-6a** | Defaults are values in the field: the Bastion token's lifetime (the auth settings carry `bst`'s default) and a CI issuer's accepted audiences; a Maintainer of a repository with package ownership off is not offered **Reserved for** | S1#1, S1#2, S2#23 | `web/src/app/features/bastions/`, `…/ci` issuer form, the names screen, the auth settings answer | component tests, renders of three screens | 2 | — |
| **SW-6b** | A file search hit of a disabled repository offers no address or command; `GET …/items` fills `package` as the file search does, so a file's page links its version; the CLI login's approval page compares addresses by the poll's network; an image held as a copy from a remote reads "Copied", not "Pushed" | S2#13, #22, #14, #26 | the search hits, `internal/items/` list, the login approval, OCI's date word | unit, component tests, renders | 2 | — |
| **SW-7** | A generic file marked by a cleanup rule shows **Deletion scheduled** (R-UI-282); a version held in several repositories shows each repository's mark | S2#19, #20 | the cleanup mark's read and the file and version pages | unit, component tests, renders | 2 | RS-40 |
| **SW-8** | Hugging Face: 96 characters a segment, as the Hub allows; a file above the Xet threshold on a remote with `downloadOnProbe` off starts its background download on the reconstruction request | S3#1, H-3625 (S3#6) | `internal/formats/huggingface/names.go`, the Xet read | unit (milliseconds) | 1.5 | — |
| **SW-9** | PyPI: a copy or promotion from a remote keeps the upstream's yank and carries the wheel's `core-metadata` | H-3543 (S3#2, #3) | `internal/formats/pypi/copy.go` and the remote's fill | unit; integration `pypi`: one copy (about 3 s) | 2 | — |
| **SW-10** | Ollama's shadowing check reads the tags a remote member stores (no upstream call); an Ansible remote refuses a version document whose address names another port or `http` under `https` | H-3226 (S3#4), H-2471 (S3#9) | `internal/formats/ollama/` probe, `internal/formats/ansible/` remote | unit (milliseconds) | 1.5 | — |
| **SW-11** | NuGet: an icon or licence file outside R-NUGET-024's limits gets no URL; the push and the fill check it and keep a flag on the row | H-1681 (S3#8) | `internal/formats/nuget/` registration and search | unit; integration `nuget` (about 2 s) | 1 | — |
| **SW-12** | The nightly vulnerability measurement seeds `sort_key` (red since 2026-12-10); its regression step files the issue through the REST API, not `gh`; `execPTY` ends with its context (`WaitDelay`), a hang of 53 minutes in `e2e (npm)`; the readiness probe's own call logs at `DEBUG`; issues #58 and #59 closed with the first green run's link | S4#1, #2, #3, #11 | `perf/vuln/`, `.github/workflows/performance.yml`, `test/e2e/npm_env_test.go`, the object store's probe | unit for `execPTY` (seconds); the nightly | 1.5 | UT-14 (workflow files) |
| **SW-13** | The nightly HA legs: the warm-up before each fault fails since 2026-12-12 (`503 server_busy` from the packages' memory gates, k6's 45 s timeouts), so no fault was injected; read the nightly of 2026-12-14, size the warm-up to what one replica admits or find the regression; then npm's p99 under a slow Valkey (3–4 s above baseline, bound 1 s) and the pooler switchover's `500` | S4#4, #5, #6, #7 | `test/e2e/ha*`, the k6 scripts; product code only where the cause is | the nightly (no new leg) | 3 | — |
| **SW-14** | One version of Valkey and PostgreSQL: every test tier on the versions the owner's installation runs (Valkey 9.2, PostgreSQL 18.7), from Renovate's waiting update | S4#8 | the pins (compose, testenv, chart values, CI) | integration tier once | 0.5 | — |
| **SW-15** | Spec and security pages current: 6 stale "Not built", status lines of the features kept for later, 16 closed gaps still standing, 12 Bastion gaps "dormant until 5b", H-479, H-2221, H-295's table (and one test per class of OCI's and Go's exposure adapter), OCI's, Helm's, Maven's, NuGet's status and gap lines, H-653, a `[V-code]` for whoami, R-AUTHZ-034's wiki rows for six formats, R-API-014's list, H-3045's plan mentions | S1#7–11, S2#7–10, #16, #17, S3#10–16 | `docs/spec/`, `docs/security/` (no code but the adapter tests) | unit for the adapters (milliseconds) | 2 | last: after the packages that edit those pages |
| **SW-16** | The coverage record counts what is built: R-REPO-036's stale `-unbuilt` marker goes, the coverage check refuses `-unbuilt` on a requirement marked Built, and the 36 built requirements no test names get their ID on the test that holds them | S1#5, #6 | `internal/tools/coverage/`, test names | the generator's tests | 1.5 | with SW-15 |
| **SW-17** | EPSS (R-VULN-030, the owner's Q-VULN-21 (a)): the daily CSV sync, the score and percentile on a finding, the `epssFrom` filter and `-epss` sort, the attribution in the UI and the API | S1#4 | `internal/vuln/` sources, the findings API and screens | unit; integration `vulnapi` (a CSV of a few rows) | 2.5 | — |
| **SW-18** | R-OPS-022 merged into R-REPO-016; a reindex of a remote or virtual repository answers `400` | S1#3 | the reindex route, the two spec pages | unit (milliseconds) | 1 | — |
| **SW-19** | W82-D: a cleanup rule on a remote OCI repository removes cached tags by its selectors; a cached tag shows its manifest's properties on its version page | S2#18, #21 | OCI's remote cache, `internal/cleanup/` OCI part | unit; integration `oci` remote (about 5 s) | 3 | RS-40, SW-7 |
| **SW-20** | An `onlyAllowed` remote's exact-name lookup answers a non-decider as search does, and a lookup of a name a block covers is answered from what is stored, not asked upstream (RS-41's H-3669); the screen says why a search or a level was withheld (a code with a sentence in the reader's language); `npm search` finds a package by the newest version the caller may see | H-1721 (S2#15), H-3669, H-3530 (S3#5) | `internal/remotecuration/catalogue/`, the upstream screens' notes, npm's search | unit, component; integration `npm` search (about 2 s) | 3 | RS-41 |
| **SW-22** | The owner's answers of 2026-12-14: the Bastion chart's values and the manual's Bastion sizing say which values to raise for Hugging Face models (`max_object_bytes`, `spool_max_bytes`, `max_bytes` above the largest file to keep, above 50 GB for Xet-read files), H-3649 narrowed to the defaults; the backup spec records that a restored copy keeps the source's tokens (H-2883) and the manual says how to end them on a copy | the owner's H-3649 and H-2883 | `deploy/helm/quader-bastion/values.yaml` comments, the manual's Bastion and backup pages, the two spec pages | `make chart-test` (seconds) | 0.5 | — |
| **SW-21** | A generic remote's `HEAD` follows a redirect to another host for its stated digest | H-3600 (S3#7) | `internal/formats/generic/` remote | unit with a stub (milliseconds) | 1 | — |

## Not packages

| Finding | Why |
|---|---|
| S2#4 · a restored copy accepts the source's tokens (H-2883) | the owner, 2026-12-14: "Option b", a copy keeps them; SW-22 documents it |
| S4#9 · `server.trusted_proxies` is the whole pod network on the owner's installation (H-2349 live there) | his installation's values; a narrower range needs the ingress controller's addresses, which the pod network does not pin; noted in §4 |
| S2#25 · a `whoami` with an ended session's cookie clears another tab's new cookie | accepted on its page; stays |
| S3#17 · an Ansible remote's documentation rows outlive the evicted archive | accepted on its page; stays |
| S2#16 · a host binding reaches a Bastion only at its next handshake | accepted for now; SW-15 corrects the wording |
| S4#7 · the drain legs' reds | watched until SW-13 settles the warm-up they share |
| S1, S3 · 7 `[NV]` marks of Hugging Face | the owner's live probe from 2026-12-21 settles 5; 2 need hf_xet's debug output |
