# DL-WHY · A failed download from a remote says why, in the browser

> **State (2026-12-20):** specified, nothing built; ordered by the owner on 2026-12-20 and built after chain 59 (CONAN-9, OLL-FACTS,
> UI-SMALL) lands. Specified in this change: [api-and-ui.md](../../spec/api-and-ui.md) R-UI-299, Q-UI-2460, Q-UI-2461;
> [remote-curation.md](../../spec/remote-curation.md) R-CUR-034 to R-CUR-036, Q-CUR-311 to Q-CUR-316, H-4483;
> [repositories-and-proxy.md](../../spec/repositories-and-proxy.md) R-REPO-086, Q-REPO-696;
> [operations-and-observability.md](../../spec/operations-and-observability.md) R-OPS-018's job runs, Q-OPS-500; ADR-845 in
> [decisions.md](../../decisions.md); the security pages [remote-curation.md](../../security/remote-curation.md) (H-4480 to H-4482),
> [mirror.md](../../security/mirror.md) and [data-and-secret-flow.md](../../security/data-and-secret-flow.md); the bullet "A failed
> download from a remote says why" of [CLAUDE.md](../../../CLAUDE.md). Seven packages, 16.5 builder-days, about 13 days on the longest
> chain; one question for the owner, built on his standing line until he answers. A package that lands is deleted here in the same
> commit.

Written by the development agent on 2026-12-20 against `main` at `629cd4bca` and checked again at `b5dad79ae` (chain 58 changed none of
the lines cited), with chain 59's commits read in `landing-chain59`. Marks:
**[V]** read in this repository's code, with the file and line; **[V-run]** made to happen in a unit run on 2026-12-20 (two throw-away
test files in `internal/proxy` and `internal/formats/ollama`, `go test -run TestDLWHYProbe`, deleted after the run); **[I]** inferred.
Builder-days and the seconds of tests to come are estimates [I].

## Why

The owner, 2026-12-20, after the download of `library/muse-glimmer-1.5:30b-mlx-bf16` on the tab **Downloads** of `upstream/ollama`
(v0.374.0) read only "Fehler des Upstreams · `upstream_failed`" and "Versuch 4 von 5 · nächster in 4 Minuten":

> "Ich wollte gerade den Download von einem Model testen und wurde direkt enttäuscht. Ich finde auch den Fehler absolut nichts-sagend. Es
> muss möglich sein, am Fehler zu erkennen, was das Problem war. So hilft es nichts und am Ende brauch man wieder zugriff auf das
> Container-Log von Quader was man in einer produktiven Umgebung nicht jedem geben möchte, dadurch steigt dann die arbeitslast auf dem
> dem jeweiligen Admin.
> Mach es bitte möglich wichtige und hilfreiche technische details zu downloads von Remote-Servern in Browser zu erfahren."

What happened, reproduced [V-run]: the upstream answered the manifest `200` with 316,007 bytes; the Ollama reader refused it at
`len(layers) > MaxDescriptors` ([manifest.go:181](../../../internal/formats/ollama/manifest.go), 1,024 on `main`); `readFetched` wrapped the
refusal in `manifestRefused` ([remote.go:179-181](../../../internal/formats/ollama/remote.go), [remote.go:316-323](../../../internal/formats/ollama/remote.go)),
an `UpstreamFailed` error with the code `upstream_failed`; `classOf` made it `upstream_error`, step `request`, no address, no status
([failure.go:296-297](../../../internal/proxy/failure.go)), and `Retryable()` retried it four times more
([contracts.go:179-185](../../../internal/remotecuration/contracts.go), [decide.go:60](../../../internal/remotecuration/queue/decide.go)).
The detail said "The upstream answered with an error; a later attempt may succeed." OLL-FACTS (chain 59) raises the bound to 10,000 and
keeps the cause; above 10,000 the same mislabelled, retried failure remains, and so does every other case below.

## A failed download, as built after DL-WHY

```mermaid
flowchart TD
  S[A row runs: one job remote-download] --> P[plan: the version's documents through the engine]
  P --> C[ProbeContent: the files named]
  C --> G[admission per file: the format's gate, the vulnerability rule, the populate record]
  G --> T[transfer: request, status, body]
  T --> V[verification: digest, size, media type, signature]
  V --> ST[storing]
  ST --> OK[done]
  P -. error .-> D
  G -. refused .-> D
  T -. error .-> D
  V -. mismatch .-> D
  ST -. error .-> D
  D[Describe: a bound mark in the chain, else the code's own row, else the attempt's last exchange] --> F[Failure: class, side, step, code, bound, bytes, exchanges, trace]
  F --> R{retry decision}
  R -- may_pass or progress --> W[waiting, attempt n+1 after the backoff]
  R -- repeats or attempts_spent --> X[failed, Not retried and why]
  R -- limit_holds --> H[waiting, the queue held, no attempt counted]
  F --> A[GET downloads/id: five stages composed, the reader's line]
  A --> U[tab Downloads: one sentence; the opened row: stages, attempts, trace]
```

## Every way a download fails, today and after DL-WHY

The run is `RunDownload` of [background_download.go](../../../internal/formathost/background_download.go): the plan (the row's probe or
the format's `VersionProbe`, documents through the engine), `ProbeContent`, then each file through `fillPath` of
[mirror_host.go](../../../internal/formathost/mirror_host.go) (the gate at `mirror_host.go:261`, then the engine's fill). Every error
passes `proxy.Describe` ([failure.go:168-227](../../../internal/proxy/failure.go)): the code's row in `classOf`
([failure.go:264-293](../../../internal/proxy/failure.go)), else the kind (`UpstreamFailed` → `upstream_error`, `UpstreamTimeout` →
`network`, `InsufficientStorage` → `storage`, [failure.go:296-301](../../../internal/proxy/failure.go)), else `internal`
([failure.go:303](../../../internal/proxy/failure.go)). "Retried" is `Retryable()` today ([contracts.go:179-185](../../../internal/remotecuration/contracts.go)).

**The upstream's answers and the connection**

| # | Case | Today: class, step, code, retried | Source | After DL-WHY (R-CUR-034) |
|---|---|---|---|---|
| 1 | No name for the host | `network`, `resolve`, `upstream_unreachable`, retried | [V] [classify.go:193](../../../internal/proxy/classify.go), `stepOf` [failure.go:126-150](../../../internal/proxy/failure.go) | unchanged, side `connection` |
| 2 | Connection refused, connect timeout, no answer in time | `network`, `connect` or `request`, `upstream_unreachable` or `upstream_timeout`, retried | [V] [classify.go:187-193](../../../internal/proxy/classify.go) | unchanged, side `connection` |
| 3 | Certificate not trusted | `tls`, `tls`, `tls_untrusted`, not retried | [V] [classify.go:174-176](../../../internal/proxy/classify.go), [failure.go:277](../../../internal/proxy/failure.go) | unchanged |
| 4 | The upstream ends the handshake with an alert (a client certificate it wants) | `upstream_error`, `tls`, `upstream_tls_failed`, retried | [V] [classify.go:177-180](../../../internal/proxy/classify.go); kind fallback [failure.go:296](../../../internal/proxy/failure.go) | `tls`, not retried |
| 5 | `401`, `403`: the account missing or refused | `upstream_auth`, `status`, not retried | [V] [classify.go:56-58](../../../internal/proxy/classify.go), [failure.go:266](../../../internal/proxy/failure.go) | unchanged, side `upstream` |
| 6 | Every file `404` | `upstream_not_found`, failed at once | [V] [background_download.go:164-165](../../../internal/formathost/background_download.go) | unchanged |
| 7 | A rate limit (`429`, a quota of 0) | `upstream_rate_limited`, held, no attempt counted | [V] [classify.go:59-63](../../../internal/proxy/classify.go), R-CUR-011 | unchanged, `retry.decision` `held` |
| 8 | `500`, `502`, `503`, `504` | `upstream_error`, `status`, `upstream_error`, retried, with address, status, excerpt | [V] [classify.go:64-66](../../../internal/proxy/classify.go) | unchanged |
| 9 | Another status (`400`, `410`, …) | `upstream_unexpected`, `status`, not retried | [V] [classify.go:67-69](../../../internal/proxy/classify.go) | unchanged |
| 10 | A format's own check of a status, raised as `upstream_error` (115 sites raise the code, 66 `upstream_failed`) | `upstream_error`, `status`, no address, retried | [V-run]; the counts [V] by `grep` over `internal/formats`, `internal/proxy`, `internal/formathost` | the class of the exchange's status, with its address (the recorder) |
| 11 | A body cut short (`io.ErrUnexpectedEOF`) | `network`, `request` (not `body`), `upstream_unreachable`, retried | [V-run]; `Classify` [probe.go:60-98](../../../internal/proxy/upstream/probe.go) | `network`, `body`, `upstream_body_short`, `received` of `expected`, retried |
| 12 | A success whose document the format refuses inside `PrepareFill` with an error not of Quader's shape | `upstream_error`, `status`, `upstream_error`, retried, no excerpt | [V-run]; [metadata.go:595-597](../../../internal/proxy/metadata.go), `asUpstreamError` [fetch.go:856-861](../../../internal/proxy/fetch.go) | `upstream_invalid`, `parse`, not retried, with the exchange and the excerpt |
| 13 | A reader's `malformed_request` of a document (`ollama_manifest_invalid`) | `internal`, `plan`, retried | [V-run]; [failure.go:303](../../../internal/proxy/failure.go) | `upstream_invalid`, `parse`, not retried |
| 14 | A reader's `payload_too_large` of a document (`ollama_size_invalid`) | `internal`, `plan`, retried | [V-run] | `bound`, not retried |
| 15 | `npm_invalid_upstream_document`, `nuget_invalid_upstream_document` | `upstream_unexpected`, not retried | [V] [failure.go:272-274](../../../internal/proxy/failure.go) | `upstream_invalid`, `parse` |
| 16 | Digest or size mismatch, an upstream signature that does not verify | `integrity`, `verify`, not retried | [V] [failure.go:281-283](../../../internal/proxy/failure.go) | unchanged; the kit's check 28 asserts the class |
| 17 | `deb_index_mismatch`, `terraform_upstream_unverified` | `upstream_error`, retried | [V] codes have no row; kind fallback [failure.go:296](../../../internal/proxy/failure.go) | `integrity`, not retried |
| 18 | `deb_release_invalid` | `upstream_error`, retried | [V] [deb/remote.go:176](../../../internal/formats/deb/remote.go) | `upstream_invalid`; `bound` where it names one |
| 19 | A media type not expected | `content_refused`, `verify`, not retried | [V] [fetch.go:808-810](../../../internal/proxy/fetch.go), [failure.go:284](../../../internal/proxy/failure.go) | unchanged |
| 20 | Too many redirects, a redirect to `http`, to a foreign host | `upstream_unexpected`, not retried, `target` | [V] [classify.go:181-186](../../../internal/proxy/classify.go), [failure.go:272](../../../internal/proxy/failure.go) | unchanged; the sentence names the setting (extra hosts) |
| 21 | A failure of a fetch that is no exchange of the engine (Terraform's SSH source, a Go module's VCS) | the format's code | [V] [classify.go:160-164](../../../internal/proxy/classify.go) | the explicit rows and the bound mark apply; no exchange (H-4483) |

**Quader's own refusals**

| # | Case | Today | Source | After DL-WHY |
|---|---|---|---|---|
| 22 | The egress address policy | `egress_denied`, `connect`, not retried | [V] [classify.go:168-170](../../../internal/proxy/classify.go) | unchanged, side `quader` |
| 23 | No interface address in the remote's source network on this replica | `network`, retried | [V] [classify.go:171-173](../../../internal/proxy/classify.go), [failure.go:275](../../../internal/proxy/failure.go) | unchanged (another replica may have one) |
| 24 | The remote's secret not readable (`upstream_secret_unavailable`) | `network`, retried | [V] [failure.go:275](../../../internal/proxy/failure.go) | `configuration`, not retried |
| 25 | A URL that loops back to the installation (`upstream_loop`) | `upstream_error`, retried | [V] [codes.go:1814](../../../internal/errs/codes.go), kind fallback | `configuration`, not retried |
| 26 | A client certificate whose hosts exclude the upstream (`certificate_host_refused`) | `internal`, retried | [V] [codes.go:1054](../../../internal/errs/codes.go) (`Invalid`), [failure.go:303](../../../internal/proxy/failure.go) | `configuration`, not retried |
| 27 | An item or a document over a bound, raised as `payload_too_large`, `upstream_item_too_large` | `bound`, `body`, not retried | [V] [failure.go:288](../../../internal/proxy/failure.go) | unchanged, with `bound` |
| 28 | A bound raised under an unspecific code: Ollama's layers (above), [pypi/remote.go:251](../../../internal/formats/pypi/remote.go), [go/remote_fill.go:100](../../../internal/formats/go/remote_fill.go), [oci/remote_handlers.go:358](../../../internal/formats/oci/remote_handlers.go), [oci/remote_auth.go:196](../../../internal/formats/oci/remote_auth.go), [ansible/virtual_roles.go:84](../../../internal/formats/ansible/virtual_roles.go), [deb/remote.go:176](../../../internal/formats/deb/remote.go) and 194, [generic/names.go:261](../../../internal/formats/generic/names.go), [generic/remote.go:77](../../../internal/formats/generic/remote.go); Terraform's `verifyRefused` of a size ([mirror_docs.go:185](../../../internal/formats/terraform/mirror_docs.go), [remote.go:187](../../../internal/formats/terraform/remote.go)); Conda's merge bound ([merge.go:153](../../../internal/formats/conda/repodata/merge.go), 166) | `upstream_error`, retried (Terraform's code `terraform_upstream_unverified` has no row; Conda's is no error of Quader's shape) | [V] each line | `bound` with its name, limit and value, not retried (DL-WHY-4) |
| 29 | A wrapper that keeps the detail and drops the cause: Ollama `readFetched` ([remote.go:316-323](../../../internal/formats/ollama/remote.go); OLL-FACTS adds the cause), OCI ([oci/remote.go:223](../../../internal/formats/oci/remote.go), 236, 307) | the wrapper's class | [V] | the cause kept, so the mark and the reader's kind are found |
| 30 | `catalogue_answer_too_large` (a bulk's or a preview's version list) | `upstream_error`, retried | [V] [codes.go:1690](../../../internal/errs/codes.go) | `bound`, not retried |
| 31 | A download's own bounds (1,000 files, `limits.maxArtifactBytes`) | `done`, outcome `bounded` | [V] [background_download.go:125-128](../../../internal/formathost/background_download.go) | unchanged: no failure |
| 32 | The vulnerability rule for a miss, the populate record | `gate_refused`, `gate`, the file counted refused; every file refused → outcome `refused` | [V] [failure.go:286](../../../internal/proxy/failure.go), [background_download.go:139-150](../../../internal/formathost/background_download.go) | unchanged, stage `gate` |
| 33 | The delivery rules | not asked by a download ahead (R-CUR-014), but by a sync's run | [V] [background_download.go:27-29](../../../internal/formathost/background_download.go) | unchanged |
| 34 | The upstream's terms not accepted (`upstream_terms_required`) | not reachable at download time: a gate of the configuration's write | [V] `internal/repository/terms.go` | unchanged |
| 35 | The object store or the database unavailable | `storage`, `store`, retried | [V] [failure.go:290](../../../internal/proxy/failure.go) | unchanged |
| 36 | A quota or the capacity (`quota_exceeded`) | `storage`, `store`, retried | [V] [failure.go:300](../../../internal/proxy/failure.go); its text "Retrying does not help" [codes.go:1457](../../../internal/errs/codes.go) | `storage`, not retried |
| 37 | The circuit open, the upstream assumed offline | `circuit_open`, retried | [V] [failure.go:292](../../../internal/proxy/failure.go) | unchanged, side `quader` |
| 38 | The malware scanner's verdict | no part of the run: a stored file is scanned afterwards | [V] no scan in [background_download.go](../../../internal/formathost/background_download.go) | unchanged |

**Cut short, and what the logs can find**

| # | Case | Today | Source | After DL-WHY |
|---|---|---|---|---|
| 39 | The job's 30 minutes | `bound`, `body`, `download_timeout`, never retried, though its text says "a retry goes on from it" | [V] [wire_remote_downloads.go:407-413](../../../internal/app/wire_remote_downloads.go) | retried while each attempt stores something (`progress`) |
| 40 | A person cancels | `cancelled` | [V] [wire_remote_downloads.go:405-406](../../../internal/app/wire_remote_downloads.go) | unchanged |
| 41 | The repository gone, no longer remote, disabled or offline | `done`, outcome `skipped` | [V] R-CUR-011 | unchanged |
| 42 | The trace ID of an attempt | none: the worker's `Wrap` is not set, a run has no span | [V] [wire_coordination.go:250-254](../../../internal/app/wire_coordination.go), [worker.go:479-480](../../../internal/jobs/worker.go) | a span per run; its trace ID on every log line and in the failure (Q-OPS-500) |
| 43 | The job's ID on the upstream log's records | yes, `job_id` | [V] [roundtripper.go:164](../../../internal/outbound/roundtripper.go); the row's `job_id` is cleared at the attempt's end [remote_downloads.sql:88](../../../internal/meta/postgres/queries/remote_downloads.sql) | kept in the failure as `job` |
| 44 | A mirror package's last error | text in `mirror_pending.last_error`, no API | [V] [00040_mirror.sql:61](../../../internal/meta/postgres/migrations/00040_mirror.sql), `failPackage` [fill.go:324-327](../../../internal/mirror/fill.go) | the failure's form, listed (R-REPO-086) |

The census of DL-WHY-1 finds 35 distinct codes raised outside tests with an upstream kind under `internal/formats`, `internal/proxy`,
`internal/formathost`, `internal/hopmark` and `internal/outbound` on `629cd4bca` [V]; ten of them have no row of `classOf` [V]: `catalogue_answer_too_large`, `deb_index_mismatch`,
`deb_release_invalid`, `helm_provenance_unavailable`, `not_cached_only_if_cached`, `pypi_page_stale`, `terraform_module_source_refused`,
`terraform_upstream_unverified`, `upstream_loop`, `upstream_tls_failed`. Of these, `helm_provenance_unavailable` and `pypi_page_stale` arise
in a copy and keep `upstream_error`; `not_cached_only_if_cached` arises only for a client's `only-if-cached` and maps to `circuit_open`.

## The places a failed download from a remote is shown

Read in the code [V]; each gets the sentence and the details of R-UI-299:

| Place | Today | Source | Package |
|---|---|---|---|
| The tab **Downloads**: a row (person, request, allow, bulk, sync, probe), a client's failed fetch, a bulk's line, the limit | the cell `line(f)`: class · status or code · host; the opened row: sentence, detail folded, facts, excerpt | [V] [remote-downloads.html](../../../web/src/app/features/repositories/downloads/remote-downloads.html), [download-words.ts](../../../web/src/app/features/repositories/downloads/download-words.ts) | DL-WHY-5 |
| The tab **Upstream**'s version row of a download | `failureSentence` of the row's failure | [V] [upstream-package.ts:26](../../../web/src/app/features/repositories/upstream/upstream-package.ts), 324 | DL-WHY-6 |
| The top bar's downloads panel | class and code, **Show in queue** | [V] `UpstreamDownloadFailure` of `api/openapi.yaml`, `web/src/app/shared/upstream-downloads/` | DL-WHY-6 |
| The dialogs of a download's and a sync's preview | `<quader-error-notice>` with the problem's code, detail and request ID | [V] [download-preview-dialog.ts:165](../../../web/src/app/features/repositories/upstream/download-preview-dialog.ts), [error-notice.ts:133-137](../../../web/src/app/shared/error-notice.ts) | DL-WHY-3 (the problem), DL-WHY-6 (the notice) |
| A mirror's pass | `packagesFailed` and the pass's `errors.lastMessage`, a package's error not answered | [V] R-REPO-056, [mirror_api.go:232-247](../../../internal/api/v1/mirror_api.go) | DL-WHY-7, DL-WHY-6 |
| Audit events, notifications | `remote.download.started`, `.retried`, `.cancelled`; no failure event; no notifications | [V] R-CUR-019 | none (Q-CUR-315) |
| The Terraform provider | no operation of the queue in its client | [V] [client.gen.go](../../../internal/tfprovider/gen/client.gen.go) | none |

## Who sees which detail, read in the code

- **The queue's readers** are the readers of the repository: `downloadReader` asks `read` on the repository's metadata
  ([remote_downloads_api.go:89-91](../../../internal/api/v1/remote_downloads_api.go)); `listRemoteDownloads` is `authenticated: true` in
  `api/openapi.yaml`. On an internal repository that is every signed-in person who is not external, on a public one every signed-in
  person [V].
- **The upstream's words** (excerpt, limit headers, target) go to a holder of `manage`, the system role `admin` and the row's starter
  (`upstreamReader`, [remote_downloads_api.go:763-766](../../../internal/api/v1/remote_downloads_api.go); `failureView`, 778-792) [V]:
  the owner's Q-CUR-268. DL-WHY adds the host a redirect ended at to that group and everything Quader measured to every reader (Q-CUR-314).
- **The address** reaches every reader, though the configuration's consumer view hides `remote.url` from a reader without
  `repositories:read-config` (`getRepository`, R-REPO-010) [V]: H-4480, the owner's question below.
- **A mirror's failures** go to the readers of its status (`requireMirrorReader`, [mirror_api.go:232-247](../../../internal/api/v1/mirror_api.go)) [V].
- **Never kept**: a request header, a cookie, a token, a request body, a URL's query, an answer header beyond the limit's list. The
  excerpt passes `cleanExcerpt` (512 bytes, printable ASCII, `observability.Scrub`, [failure.go:94](../../../internal/proxy/failure.go)) [V]
  and, after DL-WHY-2, the cut of every URL's query in it. The screen interpolates it into a `pre` [V], never HTML or Markdown.

## Packages

All start after chain 59 lands. Each package updates the spec's "Built" lines, `docs/developer/remote-curation.md`, the manual's
[remote-downloads.md](../../manual/administer/remote-downloads.md) (and its shot where the screen changes) and the generated
[error-codes.md](../../manual/reference/error-codes.md) where it adds a code, in the same change.

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| DL-WHY-1 | The truthful class and the retry decision: the classes `upstream_invalid` and `configuration`, the step `parse`, `side`, `retry` with its reasons, `bound`; `errs.WithBound` and `errs.BoundOf` through the cause chain; the attempt's exchange recorder in the engine (a context value the fetch and the metadata path write after each answer: method, address, status, content type, bytes, time, answered host) and `Describe` reading it; `upstream_body_short`; the rows of the table above; the census test; the retry decision in `settle` and the bulk's; `download_timeout` with progress; the detail sentences by side; the enums in `api/openapi.yaml` and `schema.d.ts`; the words of the two classes and the step in `download-words.ts` (English and German), so no screen shows a raw value | R-CUR-034 | `internal/remotecuration/contracts.go`, `internal/remotecuration/queue/{decide,bulk}.go`, `internal/errs/{errors,codes}.go`, `internal/proxy/{failure,classify,fetch,metadata}.go`, `internal/proxy/attemptlog.go` (new), `internal/app/wire_remote_downloads.go`, `api/openapi.yaml`, `web/src/app/api/schema.d.ts`, `web/src/app/features/repositories/downloads/download-words.ts`, `web/src/locale/messages*.xlf` | unit `TestR_CUR_034_AFailureSaysWhoseItIs` (`httptest`, a few hundred bytes each, about 0.5 s), `TestR_CUR_034_EveryUpstreamCodeHasItsClass` (syntax trees, about 1 s), `TestR_CUR_034_TheRetryDecision` (milliseconds) | 3 | chain 59 |
| DL-WHY-2 | What an attempt keeps: `received`, `expected`, `exchanges` (two at most), `trace`, `job`, `earlier` (ten at most, carried by the settle and the client failure's update, kept across **Retry**), the 8 KiB bound, the cut of a URL's query in the excerpt; a job's run as a span (`Wrap` of `jobs.WorkerOptions`), its trace ID in the context so every log line and upstream record of the run carries `trace_id`; a client's failed fetch carries its request's trace | R-CUR-035, R-OPS-018 (job runs), Q-OPS-500 | `internal/remotecuration/contracts.go`, `internal/remotecuration/queue/{store,store_pg,client,decide}.go`, `internal/meta/postgres/queries/remote_downloads.sql` (only if the settle's statement carries `earlier`; no migration), `internal/proxy/failure.go`, `internal/formathost/background_download.go`, `internal/app/wire_coordination.go`, `internal/observability` (the span's helper, if it has none) | unit `TestR_CUR_035_AnAttemptRecordsItsExchanges`, `TestR_CUR_035_TheEarlierAttemptsAreKeptAndBounded`, `TestR_OPS_018_AJobsRunContinuesTheTraceOfItsEnqueue` (milliseconds); integration: the step "R-CUR-035 the attempt's details" of `TestR_CUR_011_AFailureInItsOwnWordsAndTheRetries` (area `npm`, about 0.3 s more, no new stub) | 2.5 | DL-WHY-1 |
| DL-WHY-3 | The API: the stages composed from step and counters, the row's whole failure on `GET downloads/{id}` and the list's without exchanges, earlier attempts and stages, the reader line for the new members (`answeredHost` withheld), the bulk's and the limit's failure in the same form; the previews' problem with the extension `failure`; `api/openapi.yaml`'s schemas, the generated server and `schema.d.ts`; the security page's "Built" | R-CUR-036 | `internal/api/v1/{remote_downloads_api,download_syncs_api}.go` and the preview's handler, `internal/api/v1/downloadstages.go` (new), `api/openapi.yaml`, the generated server, `web/src/app/api/schema.d.ts`, `docs/security/remote-curation.md` | unit `TestR_CUR_035_TheStagesOfAFailedDownload`, `TestR_CUR_036_TheDetailsGoToTheirReaders`, `TestR_CUR_036_APreviewThatCouldNotReadTheVersionsSaysWhy` (microseconds, a failure of about 3 KiB) | 2 | DL-WHY-2 |
| DL-WHY-4 | The formats' bounds and wrappers: `errs.WithBound` at the sites of row 28 (about fourteen), the cause kept by the wrappers of row 29; the kit's check 28 asserts `integrity` for the tampered file | R-CUR-034 (the formats' part) | `internal/formats/{ollama,oci,deb,go,pypi,generic,ansible,terraform,conda}/…` (one site or two each), `internal/formats/formattest/checks_tamper.go` | unit `TestR_CUR_034_AModelAboveTheLayerBoundIsQuadersBound` (a manifest of one descriptor over the bound, built in memory, milliseconds) and one assertion per site in the format's existing test (milliseconds each, under 1 s together); kit: the subtest "R-CUR-034 a tampered file is integrity" (microseconds per format) | 1.5 | DL-WHY-1 |
| DL-WHY-5 | The tab **Downloads**: `<quader-stages>` taken out of `<quader-connection-test>` (which keeps its words and its renders), the failure's cell as one sentence by side and retry decision, the state's "Not retried" and why, the opened row with stages, attempts, facts, the trace ID's copy and **Copy report**; the bulk's line and a client's row; German words; the manual's page and shot | R-UI-299 (the tab) | `web/src/app/shared/ui/{stages,connection-test}.ts` (`stages.ts` new), `web/src/app/features/repositories/downloads/{remote-downloads.html,remote-downloads.ts,remote-downloads.scss,download-words.ts}`, their specs, `web/src/locale/messages*.xlf`, `web/e2e/renders/` (the walk `remote-downloads-failed`), `docs/manual/administer/remote-downloads.md`, `docs/manual/shots/` | Vitest `download-words.spec.ts`, `remote-downloads.spec.ts`, `stages.spec.ts`, `connection-test.spec.ts` unchanged (milliseconds); renders `remote-downloads-failed` as a Maintainer and as a Reader (2 render tests, about 20 s) | 3.5 | DL-WHY-3 |
| DL-WHY-6 | The other places: the tab **Upstream**'s version row (the sentence, **Details** to the row), the top bar's panel (the sentence), the previews' error notice showing the problem's `failure` as stages, the remote's **Mirror** section with its failed packages | R-UI-299 (the other places), R-REPO-086 (the screen) | `web/src/app/features/repositories/upstream/{upstream-package.ts,upstream-package.html,download-preview-dialog.ts}`, `web/src/app/shared/upstream-downloads/{upstream-downloads-panel.ts,download-words.ts}`, `web/src/app/shared/error-notice.ts`, the mirror section's component, `web/src/locale/messages*.xlf`, `web/e2e/renders/` | Vitest of each (milliseconds); renders `upstream-downloads-panel-failed`, `mirror-failures`, `download-preview-failed`, `upstream-version-failed` (4 render tests, about 40 s) | 2 | DL-WHY-5, DL-WHY-7 |
| DL-WHY-7 | A mirror's failed packages: `mirror_pending.failure` in place of `last_error` (migration `<n>_mirror_pending_failure.sql`, the next free number at landing), `failPackage` through `proxy.Describe`, `GET …/mirror/failures` with the status's readers and the withheld group, `api/openapi.yaml`, the security pages' "Built" | R-REPO-086 | `internal/meta/postgres/migrations/<n>_mirror_pending_failure.sql`, the checksums, `internal/meta/postgres/queries/mirror.sql` and the generated queries, `internal/mirror/{fill,store,end}.go`, `internal/api/v1/mirror_api.go`, `api/openapi.yaml`, `web/src/app/api/schema.d.ts`, `docs/security/{mirror,data-and-secret-flow}.md` | unit `TestR_REPO_086_AFailedPackageKeepsItsFailure` (memory store), `TestR_REPO_086_TheMirrorsFailuresGoToItsReaders` (milliseconds); integration `TestR_REPO_086_TheMirrorsFailedPackagesAreListed` (area `mirrorapi`, about 0.5 s, two rows, no pass) | 2 | DL-WHY-3 (both change `api/openapi.yaml`) |

**After the owner's answer** (the question below): if he takes the recommendation, **DL-WHY-8** (0.5 builder-days, after DL-WHY-5): the
address and the exchanges' addresses withheld from a reader who neither manages, started the row nor reads the configuration, the
preset's name or "the upstream" in their place; `remote_downloads_api.go`'s reader line, `download-words.ts`'s fallback, the security
page's H-4480 closed. Unit `TestR_CUR_036_TheDetailsGoToTheirReaders` gains the case; the render `remote-downloads-failed` as a Reader
shows it. If he keeps his line, H-4480 stays as written and nothing is built.

DL-WHY: 16.5 builder-days [I]. At most two builders, and no two at once in the same file:

| Builder | Packages, in days from chain 59's landing |
|---|---|
| A | DL-WHY-1 (0 to 3), DL-WHY-2 (3 to 5.5), DL-WHY-3 (5.5 to 7.5), DL-WHY-5 (7.5 to 11), DL-WHY-6 (11 to 13) |
| B | DL-WHY-4 (3 to 4.5), DL-WHY-7 (7.5 to 9.5) |

The longest chain is DL-WHY-1 → DL-WHY-2 → DL-WHY-3 → DL-WHY-5 → DL-WHY-6, about 13 days. DL-WHY-4 runs beside DL-WHY-2: it touches the
formats and the kit, DL-WHY-2 the queue, the proxy's failure and the worker. DL-WHY-7 runs beside DL-WHY-5: it touches the mirror, its API
and `api/openapi.yaml`, DL-WHY-5 the web alone; it waits for DL-WHY-3 because both change `api/openapi.yaml` and `schema.d.ts`.

**What each package must not assume.** DL-WHY-1's recorder writes nothing the circuit reads: a refused success stays an answer for the
circuit (R-CUR-034). DL-WHY-1 keeps `FailureClass.Retryable` until DL-WHY-2's settle reads the failure's decision, so the two land in that
order and `main` is right between them. DL-WHY-2 stores no new column: `failure` is jsonb (Q-CUR-20). DL-WHY-3's stages come from the row
alone, so a row written before DL-WHY-2 shows its stages too, without exchanges. DL-WHY-4 changes no answer a client of a format reads
(an Ollama client still reads `MANIFEST_INVALID`); the kit's assertion adds no case. DL-WHY-5 changes no look of the connection test: its
renders (`upstream-oci`, `upstream-registry-tests`, `admin-ci-new-systems`) are compared before and after. No package starts a client of a format
or a new integration area; no test reads a public upstream.

**The shared files to schedule** with chain 59 and the other work of the night (CONAN-10, CONAN-11, CRAN, the editor extensions, Hex):
chain 59 changes, of DL-WHY's files [V, `git diff` of `landing-chain59` against `main`]: `api/openapi.yaml`, `internal/api/v1/remote_downloads_api.go`,
`internal/api/v1/download_syncs_api.go`, `internal/errs/codes.go`, `internal/formathost/background_download.go`, `internal/remotecuration/contracts.go`,
`internal/remotecuration/queue/{bulk,service,store,store_pg}.go`, `web/…/downloads/download-words.ts`, `web/…/upstream/{download-preview-dialog.ts,upstream-package.*}`,
`messages*.xlf`, `schema.d.ts` and `internal/tfprovider/gen/client.gen.go`; OLL-FACTS brings these (CONAN-9's own commit `2e4ce414bc`
touches `formathost/view.go`, the xlf and `api/openapi.yaml`). Hence DL-WHY starts after chain 59. The migration of DL-WHY-7 takes the
next free number at landing: chain 59 brings `00325_conan_recipe.sql` and `00326_examination_files.sql` on `main`'s `00324`, so `00327`
if nothing lands between [V]. `internal/tools/coverage/coverage_test.go`'s counts change with this specification only (2,097
requirements, 848 P1). `api/openapi.yaml`, `schema.d.ts` and the xlf files are shared with every format in work; the lander merges them.

## The tests and what they cost in CI

Each class once, at the cheapest tier (CLAUDE.md "Tests stay runnable"). Against
[test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) (about 9.7 s a render test [V]).

| Tier | DL-WHY [I] | What every push gains [I] |
|---|---|---|
| Unit (Go) | about 15 tests: the classification table, the census (about 1 s over the syntax trees), the retry decision, the recorder, the attempts, the stages, the reader line, the previews, the mirror; milliseconds each, the census the largest | about 2 s of the unit job's wall time |
| Kit | one assertion in check 28's existing tampered case | microseconds per remote format |
| Integration | one step in `TestR_CUR_011_AFailureInItsOwnWordsAndTheRetries` (area `npm`, about 0.3 s) and one test in `mirrorapi` (about 0.5 s) | about 0.8 s over the shards |
| Vitest | four specs and their cases | about 1 s |
| Renders | 6 render tests: `remote-downloads-failed` ×2, `upstream-downloads-panel-failed`, `mirror-failures`, `download-preview-failed`, `upstream-version-failed` | about 1 minute, only on a push whose render selection includes these screens |
| e2e, nightly | none | 0 |

- **No client e2e.** Nothing of a failure's details depends on what a format's client does: the classification is the engine's, the
  storage the queue's, the screen the web's. A format's own reader that raises a bound is a unit case in its package.
- **No more data than the assertion needs.** Answers of a few hundred bytes from `httptest`; a body cut at 100 of 300 bytes; a failure of
  about 3 KiB; ten earlier attempts of a few dozen bytes. The one count that is the point, the layers above the bound, is a manifest built
  in memory at test time (about 1.5 MB with OLL-FACTS's bound of 10,000, in milliseconds), never a stored fixture.
- **With 25 formats.** DL-WHY adds constants: shared code in the engine, the queue and the web, one census over the source, one assertion of
  the kit that every remote format passes in microseconds. A format added later gets its classes without a test of its own; a code it
  raises without a row fails the census until it has one. Only the formats of row 28 get one assertion each, once.

## Screens

Rendered before landing (hard rule 11), light and dark, at 1,440 and 390 px, with realistic data, as a Maintainer and as a Reader where
the API withholds something:

- The tab **Downloads** of an Ollama remote (`remote-downloads-failed`): a model above the layer bound, opened (the stages with **Name and
  manifest** failed, the bound's facts, "Not retried: every attempt would end the same"); a `503` row waiting for attempt 3 of 5 (its
  attempts and the next time); a TLS failure ("an administrator adds its CA"); a client's failed fetch; a bulk whose versions could not be
  read; the Reader's view with the withheld line.
- The top bar's downloads panel with a failed download (`upstream-downloads-panel-failed`).
- The tab **Upstream**'s version row with a failed download and **Details** (`upstream-version-failed`).
- A download's preview whose versions could not be read (`download-preview-failed`).
- A mirror's failed packages (`mirror-failures`).
- The connection test's renders unchanged after `<quader-stages>` is taken out (`upstream-oci`, `upstream-registry-tests`, `admin-ci-new-systems`).

## Questions for the owner

One, which decides only who sees the address; it does not hold any package back.

**H-4480 · Should the address a failure names follow the configuration's consumer view?** Today, by your line of 2026-12-02 (Q-CUR-268),
every reader of the queue sees the address Quader asked (scheme, host, port, path, never the query), while the repository's settings
hide `remote.url` from a reader who may not read the configuration (R-REPO-010), and a bulk's line already names the upstream to such a
reader only by its preset ("Docker Hub") or "the upstream" (R-CUR-018). With a remote of an internal upstream that shows an internal host
to every signed-in reader of an internal repository (every signed-in person on a public one).

| Option | For | Against |
|---|---|---|
| **(a) Withhold the address from a reader who neither manages the repository, started the row, nor reads the configuration; show the preset's name or "the upstream" (recommended)** | One rule for the upstream's address in Quader: the settings, the bulk's line and the failure agree; an internal host stays with who configures or fixes it; the reader still sees the stage, the status, the bytes and the trace ID to hand on | A reader who reports a failure cannot quote the host; 0.5 builder-days (DL-WHY-8) |
| (b) Keep your line: every reader sees the address | Nothing to build; a reader can say which host failed | The settings hide what the failure shows; live for every remote of an internal upstream |

Recommended: (a). Until you answer, the packages build your standing line (b), and DL-WHY-8 is built after a yes.
