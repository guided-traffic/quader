# The sweep · Open features and bugs of the existing components

> **State (2026-12-14):** SW-1, SW-2, SW-3, SW-12, SW-14 and SW-22 landed the same day, with SW-23 (a nightly's test bug);
> SW-4, SW-5, SW-6a, SW-6b, SW-8, SW-9, SW-10, SW-11 and SW-13 on 2026-12-15, then SW-7, SW-17, SW-18, SW-20, SW-21 and SW-25. 3
> packages of the sweep and the 9 follow-ups SW-24 and SW-26 to SW-33, about 14.5 builder-days, are left. Planned on the owner's order of 2026-12-14 ("Bitte starte nochmal einen Suchlauf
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
| **SW-15** | Spec and security pages current: 6 stale "Not built", status lines of the features kept for later, 16 closed gaps still standing, 12 Bastion gaps "dormant until 5b", H-479, H-2221, H-295's table (and one test per class of OCI's and Go's exposure adapter), OCI's, Helm's, Maven's, NuGet's status and gap lines, H-653, a `[V-code]` for whoami, R-AUTHZ-034's wiki rows for six formats, R-API-014's list, H-3045's plan mentions | S1#7–11, S2#7–10, #16, #17, S3#10–16 | `docs/spec/`, `docs/security/` (no code but the adapter tests) | unit for the adapters (milliseconds) | 2 | last: after the packages that edit those pages |
| **SW-16** | The coverage record counts what is built: R-REPO-036's stale `-unbuilt` marker goes, the coverage check refuses `-unbuilt` on a requirement marked Built, and the 36 built requirements no test names get their ID on the test that holds them | S1#5, #6 | `internal/tools/coverage/`, test names | the generator's tests | 1.5 | with SW-15 |
| **SW-19** | W82-D: a cleanup rule on a remote OCI repository removes cached tags by its selectors; a cached tag shows its manifest's properties on its version page | S2#18, #21 | OCI's remote cache, `internal/cleanup/` OCI part | unit; integration `oci` remote (about 5 s) | 3 | RS-40, SW-7 |
| **SW-24** | A displaced replica's journal writes are fenced too; an overwrite is journaled; a Hugging Face commit split across removal-job batches replays whole | H-3671, H-3672 (SW-1, SW-3) | `internal/blob/` fence, `internal/items/journal.go`, the removal job | unit; integration `backup` (seconds) | 2 | — |
| **SW-26** | One version of the Valkey operator (the dev profile pins 1.14.12, the owner's cluster runs 1.15.11) and one SeaweedFS pin held by `versions-check` | SW-14 | `tools/versions.env`, `tools/check-database-pins.sh`, the dev profile | the pin check's unit test | 0.5 | — |
| **SW-27** | A NuGet version page offers an icon or licence only within its limits, from SW-11's stored result | SW-11 (R-NUGET-038) | `internal/formats/nuget/` view, the version page | unit, component, a render | 0.5 | — |
| **SW-28** | The principal chips (**Reserved for**, members) keep their contrast in the dark scheme | SW-6a | `quader-principal-field` | component, renders | 0.5 | — |
| **SW-29** | PostgreSQL's CPU per tarball request (8 to 13 ms): the download path's statements profiled and the costly one cut | SW-13 | the download path's queries | a measurement written down, then unit or integration | 1.5 | — |
| **SW-30** | A PyPI remote's version screens mark an upstream yank (Q-PYPI-61's option (b): the yank recorded at each page fill) | SW-9 | `internal/formats/pypi/` remote fill, its view | unit; integration `pypiremote` (seconds) | 1 | — |
| **SW-31** | A package's file in **Files** shows its version's cleanup mark; the version page's **Keep** is offered only where the viewer may delete in the described row's repository, with the rule's link for a holder of `manage` | H-3689 (SW-7) | the cleanup mark's read through `items.version_id`, the version page's head | unit, component, renders | 1 | — |
| **SW-32** | In `onlyAllowed` a reader's ask is created without asking the upstream; the decider's allow checks the name upstream | H-3688 (SW-20) | `internal/remotecuration/requests/`, the ask's route | unit; integration `npm` (seconds) | 0.5 | — |
| **SW-33** | A render and its docs shot do not depend on the time of day: the cleanup tab's runs table at 1,024 px | chain 23's run | `web/src/app/features/cleanup/cleanup-tables.ts`, the render harness's clock and seed | unit (milliseconds) | 0.5 | — |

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
