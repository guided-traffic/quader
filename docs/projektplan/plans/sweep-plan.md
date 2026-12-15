# The sweep · Open features and bugs of the existing components

> **State (2026-12-14):** SW-1, SW-2, SW-3, SW-12, SW-14 and SW-22 landed the same day, with SW-23 (a nightly's test bug);
> SW-4, SW-5, SW-6a, SW-6b, SW-8, SW-9, SW-10, SW-11 and SW-13 on 2026-12-15, then SW-7, SW-17, SW-18, SW-20, SW-21 and SW-25,
> then SW-19, SW-24, SW-26, SW-27, SW-28, SW-30, SW-32, SW-33 and SW-34,
> then SW-31, SW-35 to SW-39 and SW-41, then SW-15, SW-16, SW-29 and SW-42 to SW-45: every package of the sweep has landed. The
> 4 follow-ups SW-40 and SW-47 to SW-49, about 3.5 builder-days, are left. Planned on the owner's order of 2026-12-14 ("Bitte starte nochmal einen Suchlauf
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
| **SW-40** | Numbers stand at the end of their column with their header in every table, held by a layout check of the renders; the cleanup's words follow its unit (versions, tags, files); `all-repositories-upstream` is not cramped | SW-35, SW-37 | table styles, the trash and service-account tables, the cleanup screens' words, `web/e2e/renders/layout.ts` | the layout check in the render pass; web unit | 1 | SW-35 |
| **SW-47** | What the call of `live_item` costs beyond its query (0.42 to 0.55 ms against 0.11 to 0.16 ms): its cause measured, a prepared statement weighed against the function, the cheaper one built | SW-44's open point | `live_item`, the download lookup's statement mode | the `querybudget` counts; a measurement written down | 1 | SW-44 |
| **SW-48** | R-API-086's table names a PyPI remote's dependencies as the fill writes them; the format kit's check 15 gives Go, Helm and PyPI a skip reason that agrees with R-AUTHZ-034 (their README is wiki content the core gates, not a document of the protocol) | SW-15's open points | `docs/spec/api-and-ui.md` R-API-086, the three formats' `conformance_test.go` | none new | 0.5 | SW-15 |
| **SW-49** | A virtual OCI repository's version page and its signature gate count the attachments of the version's digest from every member, also one that stores only the signature (the usual `cosign sign` with a local deploy target) | SW-46's open point | `versionSignatureReport` and `entryGate` of `internal/api/v1/signatures_views.go`, R-SIG-008, R-SIG-027, R-SIG-073 | an `ocivirtual` case extended, seconds | 1 | SW-46 |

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
