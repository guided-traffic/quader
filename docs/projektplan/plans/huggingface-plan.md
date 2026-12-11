# Hugging Face L1 · a remote of the Hub's read API

> **State (2026-12-11):** building since 2026-12-11 (the owner's "Block L starten"): P-STOR, P-REPO, HF-12 (HF-1 and HF-2 as one package) and HF-6 in work. Specified in this change: [formats/huggingface.md](../../spec/formats/huggingface.md)
> (R-HF-001 to R-HF-017, Q-HF-1 to Q-HF-15, H-2921 to H-2924, H-2930) and the platform work L1 needs on the owning pages: R-REPO-078 with
> Q-REPO-510 to Q-REPO-513 and H-2927, H-2928 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), R-STOR-114 with
> Q-STOR-700, Q-STOR-701 and H-2926 ([storage.md](../../spec/storage.md)), H-2929 ([malware-scanning.md](../../spec/malware-scanning.md)).
> It starts after block T, the Terraform registry's phases A and B and the provider (the owner, 2026-12-10). The owner answered both
> questions on 2026-12-10 ([below](#the-owners-answers)): HF-6 is part of the phase. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-10 against `main` at `4bfc49464`, from the research [llm-models.md](../llm-models.md)
(sources of 2026-11-27) and a reading of llama.cpp's `common/download.cpp` at `master` on 2026-12-10. Marks: **[V]** read in this
repository's code or a CI record; **[I]** computed or inferred. Builder-days and seconds of tests to come are estimates [I].

## L1 in one flow

```mermaid
sequenceDiagram
    participant C as Client (hf, llama.cpp)
    participant Q as Quader remote
    participant H as huggingface.co
    participant N as CDN
    C->>Q: GET api/models/org/name (or refs)
    Q->>H: model info of main (only when not stored within 600 s)
    Q-->>C: model info, sha = commit
    C->>Q: GET tree/commit?recursive=true
    Q->>H: every page of the tree, once per commit
    Q-->>C: one page, Xet members removed
    C->>Q: HEAD org/name/resolve/main/file
    Q-->>C: X-Repo-Commit, ETag = X-Linked-Etag, sizes (from the listing, no upstream request)
    C->>Q: GET org/name/resolve/main/file
    Q->>H: GET resolve/commit/file (credential to H only)
    H-->>Q: 302
    Q->>N: GET (no credential)
    N-->>Q: body
    Q-->>C: body while it arrives, the last 64 KiB once its SHA-256 matched
    Q->>Q: commit to the object store
```

## The platform, today and what L1 needs

| Topic | Today [V] | What L1 needs | The smallest change | Specified |
|---|---|---|---|---|
| `storage.upload.max_size` against a fill | `blob.Store.Ingest` lowers every ingest to `upload.max_size` (10 GiB), fills included; `fetcher.limit` bounds a fill by `limits.maxArtifactBytes` (10 GiB system value) | files up to 50 GB | a fill bounded by the remote's limit alone | R-STOR-114, Q-STOR-700 (P-STOR) |
| The spool | `Spool.reserve` answers a reservation above the whole budget 503 for ever; the chart's budgets: `packages` 18 GiB (`spool.sizeLimit` 20Gi − `headroom` 2GiB), worker 3 GiB | a clear, final refusal; an operator who knows what to raise | refused at once, naming the size and the chart value; defaults stay | R-STOR-114, Q-STOR-701, H-2926 (P-STOR) |
| A format's default limit | the catalog has `DefaultMetadataTTLSeconds` and `DefaultNotFoundTTLSeconds`, no limit | 50 GB as the value in the field | a fact `DefaultMaxArtifactBytes`, stored by a create that omits it | Q-HF-11 (built 2026-12-11, ADR-358) |
| Malware scanning above its limits | `malware.scanner.max_file_size` 1 GiB (`limits_exceeded`), `malware.max_size` 4 GiB (`too_large`); switch off by default: served; on: `403 malware_not_checked` until released | nothing to work with the switch off | none in L1; a model check is the owner's question 1 | H-2929 |
| A meaningful model check | ClamAV only; no pickle import walk | pickle files carry code, safetensors and GGUF none | Quader's own check (HF-6), after the owner's answer | question 1 |
| Signed links during long downloads | R-STOR-070 lets a link only for a route whose clients check a digest (`Route.ClientDigest`) and never for a range; R-STOR-072: a running download outlives its link | neither client checks a digest [V-code, V-read] | none: the routes declare no `ClientDigest`, so no link is made | R-HF-006 |
| Range and resume | a stored file answers 206 (R-STOR-012); `Engine.Artifact` streams a miss only without `Range` | a resume of a stored file | none; a range of a file not stored waits for the whole | H-2928 |
| The withheld tail | `artifactBody` releases the last 64 KiB after `Items.Commit` | a 40 GB commit must not leave the client without a byte for minutes | release at verification when the digest is fixed by the address | R-REPO-078 rule 2, Q-REPO-511 (P-REPO) |
| A client against a background fetch | a client joins the flight of a background fetch and waits up to 120 s (R-REPO-055, R-REPO-026) | a probe's background download meets the client's own fetch | the client pre-empts it with the existing `mirror_yield` | R-REPO-078 rule 1, Q-REPO-510 (P-REPO); client against client stays H-2927 |
| Upstream 401 and 403 | `classifyStatusSniffed`: 502 `upstream_auth_failed`; `StoodChallengeReader` only with an `Authenticator` | `GatedRepo` and `RepoNotFound` as the client knows them | an optional refusal reader on the adapter | R-REPO-078 rule 3, Q-REPO-512 (P-REPO) |
| The Hub's rate limit | `RateLimitOf` keeps `RateLimit` for display, reads no `t` | the Hub's wait | read `t` | R-REPO-078 rule 4, Q-REPO-513 (P-REPO) |
| Download-ahead | R-REPO-065: probes start the worker's `remote-download`, ≤ 1,000 files and ≤ `maxArtifactBytes` in sum; the worker's spool is 3 GiB | a probe must not fetch every quantisation | `huggingface.downloadFiles` | R-HF-012, Q-HF-12 (HF-12) |
| A commit of 50 GB | `blob.PartSize` raises the part size to fit 10,000 parts; `storage.upload.commit_deadline` 1 h | — | none | R-HF-011 |
| Host-root binding | R-EP-006 binds literal patterns; the format's routes from `/` are none | no L1 client needs it | none in L1 (L2: Ollama's view) | Q-HF-3 |

Where the code differs from the research: `upload.max_size` bounds a fill, as the research inferred [V now]; the chart's spools hold 18
and 3 GiB, not the 50 GiB of `storage.spool.max_bytes`'s own default; a fill above the spool is refused for ever with a retryable 503;
the research's concern about links expiring during a download does not arise (no link for these routes, and R-STOR-072 keeps a running
download); llama.cpp checks no size after a download (the research said it checks the size) and reads `ETag`, not `X-Linked-Etag`.

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| P-STOR | The bound of a fill and the final refusal of the spool; the admin guide's sizing | R-STOR-114 | `internal/blob/store.go`, `spool.go`, `internal/proxy/fetch.go`, the admin guide | unit (`internal/blob`, `internal/proxy`): KiB bodies, +1.5 s | 1 | — |
| P-REPO | The engine's four rules | R-REPO-078 | `internal/proxy/flight.go`, `background.go`, `artifact.go`, `classify.go`, `upstream/ratelimit.go`, `internal/formats/remote.go` | unit +5 s; integration `proxy` (shard a): one case with a stub trickling 1 KiB per 100 ms, +10 s | 4 | — |
| HF-12 | The format's frame and its remote, one package since 2026-12-11: descriptor, names, routes, settings schema, error shape, no signatures, registration, API enums, kit and fuzz wiring; revisions, listing, `HEAD`, `GET`, verification with the git blob digest, Xet removed, the refusal reader, probes, held, the upstream catalogue (lookup and the Hub's search), purger, download unit, cleanup protector | R-HF-001 to R-HF-012, R-HF-015, R-HF-016 | `internal/formats/huggingface/`, `testdata/catalogue/` (a few Hub answers recorded once), `internal/formats/catalog/catalog.go`, `internal/formats/all/`, `api/openapi.yaml`, `internal/repository` (the member), `internal/backup/fixup`, `messages.de.xlf` | unit 50 s; kit 0.5 s; fuzz seeds in the unit run | 8 | P-REPO's rule 3 (the refusal reader); rule 2 to pass HF-3's acceptance |
| HF-3 | The test upstream and the integration area | R-HF-017; the integration criteria of R-HF-004 to R-HF-011 | `test/hfstub/` (on `test/stubkit`; models generated in code; `Containerfile`, `cmd`), `test/integration/huggingfaceremote/` | integration (shard c) 80 s; bytes to KB, one declared size of 49 GB with 64 KiB streamed | 3 | HF-12; the stub can start beside it |
| HF-4 | Screens, setup snippets, guide | R-HF-013, R-HF-014 | the per-format lists of `web/src` (checklist step 9), the creation form's preset and fields, the model and version pages, the format's setup templates and guide, `guide-titles.ts`, `selection.ts`, the manual's shot | renders about 40 tests (6.5 runner-minutes); web unit a few s; one shot pair of about 90 KB | 4 | HF-12 (the API enums); fixtures for the renders |
| HF-5 | The e2e leg and the nightly set | R-HF-017 (e2e) | `deploy/dev/e2e.sh`, `.github/scripts/client-images.sh`, `e2e-legs.sh`, `internal/tools/ciworkflows/e2elegs_test.go`, `lanes_test.go`, `release.yml` (`e2e-huggingface`), `performance.yml` (`format-huggingface`), `test/e2e/huggingfaceclients/`, `test/e2e/huggingface_test.go` | the leg about 12 minutes, the nightly set about 12 | 3 | HF-12, HF-3 |
| HF-6 | The model check, only after the owner's answer to question 1 | new R-MAL requirement | `internal/malware/…` | unit with crafted pickles of bytes | 4 | question 1 |

L1 without HF-6: 23 builder-days [I]. At most four builders (rules.md rule 10): first P-STOR, P-REPO, HF-12 and HF-6 side by side; then HF-3
and HF-4; then HF-5. The longest chain is HF-12 → HF-5, 11 builder-days. HF-1 and HF-2 are one package, HF-12 (2026-12-11): the
catalog registers a format whose only class is remote only with its remote (`Validate` asks for probes, the upstream catalogue, `VersionCanon`
and the download unit), and the kit refuses to skip its remote checks, so the frame alone could not land green. The catalog fact
`DefaultMaxArtifactBytes` landed on its own.

## The format checklist, step by step

[formats.md, "How to add a format"](../../developer/formats.md#how-to-add-a-format), each step for this format: **derived** when a test or
the registry gives it without a line of the format's own, **needed** when the format's package writes it.

| Step | For `huggingface` | Derived or needed | Package |
|---|---|---|---|
| 1 | The spec page and its row in the spec README | needed, done in this change | — |
| 2 | `formats.Base`, `Descriptor` (facts, contract version, `Names`, `PropertyPrefix`, `VersionFetch`: a commit's files), `Routes`, `Match`, `Classify`, `PackageDocumentPath`, `Remote()`, `WriteError` | needed | HF-12 |
| 2 | `Signatures()`: `formats.NoSignatures` (no client checks one), kit check 18's cases, the rows of R-SIG-002 and R-SIG-063 | needed | HF-12 |
| 2 | Probes: `Descriptor.Probes`, `Probed` in their handlers, `ProbeContent`, the row of `TestR_REPO_065_EveryFormatDeclaresItsProbes`, `TestR_REPO_065_WhatAProbeOfHuggingFaceIs`; no virtual class, so no virtual probe test | needed | HF-12 |
| 2 | Held (`held.go`) and kit check 24's `Held` case | needed | HF-12 |
| 2 | Upstream catalogue (`Descriptor.Catalogue`: lookup and search; `VersionCanon`), `catalogue.go`, kit check 22's fixture from a few recorded Hub answers, the search hint's code and sentences, the rows of `TestR_CUR_007` and `TestR_CUR_006`; no `ProbeHinter` (one preset, nothing to mistype) | needed | HF-12 |
| 2 | `DownloadUnitVersion`, its row in R-OPS-049 and in `TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs` | needed | HF-12 |
| 2 | No `Route.ClientDigest`; the row "no client checks" in `TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck` | needed | HF-12 |
| 2 | Settings (`downloadFiles`): schema, `repository.Settings`, `formatMembers`, `HuggingFaceSettings` in the OpenAPI, `go generate ./internal/formats/all`, German units | needed | HF-12 |
| 2 | Runtimes: none, the row with its reason in `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` | needed (one row) | HF-12 |
| 2 | `NoVersionLine` (commits have no major and minor); a `CleanupProtector` for the commits a stored ref names; `NoDependencies` | needed | HF-12 |
| 2 | R-ARCH-003's tree line | needed, unheld | HF-12 |
| 3 | No side tables; the purger `fixup.RegisterPurger` | needed (the purger) | HF-12 |
| 4 | `all.go` | needed, held | HF-12 |
| 5 | `FormatName` and the remote class's schemas in `api/openapi.yaml`, `make generate` | needed, held | HF-12 |
| 6 | Kit (`formattest.Run`), `FuzzMatch` and a fuzz target of the listing; the area `huggingfaceremote` (shard c by the Makefile's rule); templates, guide, `guide-titles.ts`; `hf` and `llama.cpp` in `TestR_API_053_EveryFormatNamesItsClients` | needed | HF-12, HF-3, HF-4 |
| 7 | The e2e leg: set, client images, `FORMATS`, `format_paths`, `workflow_job_owner`, `pin_owner`, `e2eFormats`, both workflows, `nightlyMinutes`, `selection.ts` (`FORMATS`, `SCREEN_FORMATS`, `BUDGET` ≤ 12) | needed | HF-5 (`selection.ts` HF-4) |
| 8 | Bastion: the error shape `npm` in `catalog.Facts.Bastion`, no new shape; `TestR_BAS_050` reaches every format's `GET` and `HEAD` read routes without a line of the format (Q-BAS-179) | the shape needed, the rest derived | HF-12 |
| 9 | The web's per-format lists (`FORMAT_CLIENTS`, `format-icon`, `formatAccent`, `EXAMPLES`, `capsOf`, `upstream-words`, `upstream-docs`, `content-shape`, `used-by`, `package-version-view`, `leads-with-documentation`, `CASE_FOLDED`, `BASTION_FORMATS`): the build fails until each names the format | needed | HF-4 |
| 10 | formats.md, repositories.md, the README's tables; `make coverage`, `coverage -links`; the format's row in test-cost.md §17 with measured numbers | needed | each package; §17 by HF-5 |

## What it costs in CI

Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) (means of today's five formats [V]);
L1's numbers are estimates [I] that HF-5 replaces by measured ones.

| Tier | L1 [I] | Mean today [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | 50 (format) + 6.5 (P-STOR, P-REPO) | 88 | about 13 s of the unit job's wall time |
| Kit | 0.5 | 0.5 | under 1 s |
| Integration, package seconds | 80 (`huggingfaceremote`, shard c) + 10 (`proxy`, shard a) | 200 | shard c +80 s, shard a +10 s |
| e2e leg, minutes | about 12 | 18 | none: the leg runs only on a push that changes the format's own paths (`format_paths`), not on shared code (the owner, 2026-11-20) |
| Renders, tests / runner-minutes | about 40 / 6.5 | 76 / 13 | at most 12 pairs on a push that does not change the format's screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 12, appended to the lane that ends first | 18 | — |

Nothing is added to another format's leg: no shared set, no matrix over formats, no leg loads the two client images. With 25 formats the
format still adds these constants; the platform's tests of P-STOR and P-REPO are format-free and run once.

**The leg's clients** ([Q-HF-14](../../spec/formats/huggingface.md#q-hf-14--the-e2e-clients-are-hf-and-llamacpp)): `hf` (`huggingface_hub`
with `hf_xet`, so the leg also shows that no Xet signal escapes) and llama.cpp. They are the two request sequences that differ: model
info, paged tree, `HEAD`, `GET` with five range retries; and refs, the first tree page, `ETag` and llama.cpp's own range rule.
transformers downloads through `huggingface_hub`; its own requests (`additional_chat_templates`, the optional files' 404) are a recorded
sequence in the integration area, without an image that carries a framework. What the leg runs, each once: `hf download` of the stub's
four-file model and of one file, a second `hf download` that the client's cache answers (only `HEAD`s reach Quader), and llama.cpp's
`-hf` of the stub's GGUF of a few KB, asserted by the file in its cache (the load of a stub GGUF fails by design; when `llama-cli` stops
is not verified and the builder pins the assertion).

**The test upstream** `test/hfstub`, on `test/stubkit` (`throttle` for the 429 with `RateLimit`, `inflight`), as `test/debstub` and
`test/ansiblestub`: models generated in code, a second host for the CDN's redirect, every Xet signal, a branch the test moves, a tree of
three pages, a gated model and a model that answers only to a token.

## Screens

By the owner's "simple by default" (2026-11-12, R-UI-067): the creation form "New Hugging Face repository" has the one preset **Hugging Face**
chosen, its URL in the field, the connection test beside it and an optional Hub access token, whose sentence says that everyone who reads
the repository reads what that account may (Q-HF-15). Advanced settings: the artifact limit in a field for eleven digits with
`50000000000` in it, `downloadFiles` with its list in it, the cache periods. The setup dialog shows `hf` and Python, and llama.cpp. The model
page lists the commits held with the branches and tags that name them, the date and the size held of the size declared; the version page
lists the commit's files with path, size, stored or not, and digest. Rendered before landing in both schemes, wide and narrow, with a
model of three commits and 20 files (hard rule 11).

## The owner's answers

Both of 2026-12-10, on the spec page as decisions:

1. Quader's own model check counts as "checked" under the switch: his choice of the recommended option, [Q-HF-16](../../spec/formats/huggingface.md#q-hf-16--a-model-file-is-checked-by-a-check-of-quaders-own-whose-verdict-counts); HF-6 is built in the phase.
2. One Hub account per remote serves every reader of a gated model: "Einschränkungen die Remotes auferlegen Hebeln wir konsequent aus,
   sobald die Daten bei uns liegen gelten unsere Freigaben." ([Q-HF-15](../../spec/formats/huggingface.md#q-hf-15--a-gated-model-is-read-with-the-remotes-one-hub-account), a rule for every remote in `CLAUDE.md`).
