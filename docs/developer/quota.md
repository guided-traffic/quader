# Storage quotas

A repository's and a project's storage quota bound what a client uploads ([storage.md R-STOR-029](../spec/storage.md#r-stor-029--quotas-and-capacity-thresholds),
the owner's #68). A quota is opt-in: no repository and no project has one until somebody sets it.

| What | Where it lives | Who sets it |
|---|---|---|
| A repository's quota | `storage.quota` of the repository document (bytes, ≥ 1 MiB), local repositories only | the project's Owner, `repositories:write-config` |
| A project's quota | `project_storage_quota` (migration `00212_storage_quotas`), `/api/v1/projects/{projectKey}/storage-quota` | `limits:write` (instance administrator) |
| A scope at its quota | `storage_limit_state`, written by the task `quota-watch` | nobody; transient |
| The capacity guard's levels | `storage.capacity.warn_percent`, `limit_percent` (declared, read-only), else `system_state` key `storage_capacity`, `/api/v1/settings/storage` (written by `SetLevelsTx` in the transaction of the document's revision, Q-STOR-758) | `settings:write`; 80 and 95 until changed |
| The capacity | the smallest `capacity` of the connections without `drain` (`config.Storage.StatedCapacity`) | the chart |
| The guard's recorded state | `system_state` key `storage_capacity_state` (`warning`, `limit`, `none`), written by `quota-watch` | nobody |

## The admission

```text
client upload ──► /files/ deploy (files/deploy.go)          ─┐
              ──► Ingest().Spool / Link (formathost/ingest.go) ├─► quota.Service.Admit(target, declared) ──► one statement QuotaAdmission
              ──► upload sessions Start/Append/Finalize        ─┘         │
                  (formathost/uploads.go)                                ├─ repository quota (from the document), then project quota,
                                                                         │  then the capacity guard's refusal level (scope system)
                                                                         └─ 507 quota_exceeded {quota, scope, limitBytes, usedBytes}
client miss of an artifact (proxy/artifact.go) ──► quota.Service.AdmitFill ──► CapacityAdmission: the refusal level only
mirror pass, sync look, bulk step ──► quota.Service.Background(target, size) ──► the project's quota, the warning level: a bound, never 507
```

- **One statement** ([quota.sql](../../internal/meta/postgres/queries/quota.sql) `QuotaAdmission`): the repository's folded row plus its
  unfolded deltas, the project's quota, and only when it has one the sum over its repositories. The figure is the column Size's
  (Q-STOR-576). Measured with `TestMeasureTheProjectSum` (integration area `quota`, 200 executions each, local stack, 2026-12-06):
  median 0.06 ms with 1 repository, 0.18 ms with 50, 1.4 ms with 500.
- **One per request** ([formathost/quota.go](../../internal/formathost/quota.go)): the request's state remembers the admission, so the parts
  of one body (an npm publish's attachments, a NuGet package and its manifest) cost one statement. A part of unknown length is admitted
  with the request's `Content-Length`.
- **[Decide](../../internal/quota/quota.go)** is the arithmetic: refused at the quota, or when the declared length would cross it; a body of
  unknown length passes below the quota.
- **What never asks:** the hosts whose writes are the product's own have no `Quota` (a mirror's, the attestations', the management host),
  and `items.Spool` itself asks nothing, so the remote engine's fills, generated indexes, the ClamAV and Trivy databases and scan reports
  pass. A remote's fill is never refused by the owner's answer to O1 ([fill.go](../../internal/quota/fill.go), Q-STOR-575): that file is
  the one place that holds it.

## The capacity guard

The guard ([capacity.go](../../internal/quota/capacity.go)) reads the stated capacity from the process's configuration and the levels from
the same statement as the admission (`capacity_levels`), so a level an administrator changes takes effect at the next upload of every
replica. The admission's figure is the folded physical total (Q-STOR-601); the screens, the gauge and `quota-watch` read it with the
unfolded deltas (`StorageStoredNow`). The fill path asks after the remote's own checks and before the upstream, artifacts only, never a
system repository (Q-STOR-602). The background additions ask `Background`, which the composition root names as the mirror's bound kinds
(`backgroundBounds` in [wire_quota.go](../../internal/app/wire_quota.go)): a mirror pass ends `bound_reached`, a sync's look `bounded`, a
bulk's expansion `bulk_quota` or `bulk_capacity` (Q-STOR-603).

## The package

| File | Responsibility |
|---|---|
| [quota.go](../../internal/quota/quota.go) | `Target`, `Admit`, `Decide`, `Exceeded` (the problem), `Bytes` |
| [project.go](../../internal/quota/project.go) | A project's quota: read, set, remove (audited `storage.quota.changed`); a repository's figures with its scheduled bytes |
| [watch.go](../../internal/quota/watch.go) | The task `quota-watch`: `storage.quota.reached` and `storage.quota.cleared` once per transition |
| [fill.go](../../internal/quota/fill.go) | The owner's O1: which classes take a quota, and that fills ask none |
| [capacity.go](../../internal/quota/capacity.go) | The capacity guard: `Levels`, `Capacity`, `SetLevels` (audited `storage.capacity.changed`), `AdmitFill`, `CapacityExceeded` |
| [watch_capacity.go](../../internal/quota/watch_capacity.go) | The guard's transitions in `quota-watch`: `storage.capacity.warning`, `.limit_reached`, `.cleared`, with a log line |
| [gauge.go](../../internal/quota/gauge.go) | `quader_storage_quota_used_ratio`, from PostgreSQL on every replica with the main pool |
| [storage_settings_api.go](../../internal/api/v1/storage_settings_api.go) | `getStorageSettings`, `putStorageSettings` |
| [storage_quota_api.go](../../internal/api/v1/storage_quota_api.go) | `getProjectStorageQuota`, `setProjectStorageQuota`, `deleteProjectStorageQuota`, `getRepositoryStorageQuota` |
| [wire_quota.go](../../internal/app/wire_quota.go) | One service per process; the task's registration |

## Tests

| Tier | Test | Time | Data |
|---|---|---|---|
| unit | [quota_test.go](../../internal/quota/quota_test.go): the admission's arithmetic, the problem, the classes | ms | none |
| unit | [storage_test.go](../../internal/repository/storage_test.go) `TestR_STOR_029_TheRepositorysQuota`: the member's validation | ms | none |
| unit | [formats/all/quota_test.go](../../internal/formats/all/quota_test.go): every format's `WriteError` of the refusal | ms, one row per format | none |
| integration | [test/integration/quota](../../test/integration/quota/quota_test.go): `/files/` and npm refused, nothing stored, the project quota's API, quota-watch | about 14 s | a few bytes; a quota is filled with a row of `storage_usage_deltas` |
| unit | [capacity_test.go](../../internal/quota/capacity_test.go): the levels' precedence, the administrator's writes, the guard's states and refusal | ms | none |
| unit | [bounds_test.go](../../internal/mirror/bounds_test.go), [sync_test.go](../../internal/remotecuration/queue/sync_test.go), [queue_test.go](../../internal/remotecuration/queue/queue_test.go): a mirror, a sync and a bulk stop at the quota and the capacity | ms | none |
| integration | [capacity_test.go](../../test/integration/quota/capacity_test.go) `TestR_STOR_029_TheCapacityGuard`: the settings' API, an upload refused at the refusal level, the summary's member, quota-watch's transitions | about 9 s | a few bytes; the stored bytes are set on `storage_usage_totals` |
| integration | [mirror/capacity_test.go](../../test/integration/mirror/capacity_test.go): a pass ends at the bound `capacity`, a new miss answers 507, the cached tarball is served | about 8 s | three tarballs of a few hundred bytes |

## Adding a format

Add its row to `formats/all/quota_test.go` with the status its clients get. Its uploads pass the host's `Ingest()` or the upload sessions and
are admitted there; a format whose client cannot show the sentence of a `507` comes back to the owner as a decision.
