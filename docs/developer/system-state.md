# The banner and the read-only maintenance mode

The two settings an administrator changes in the UI and every replica reads: the system banner ([R-OPS-025](../spec/operations-and-observability.md)) and the
read-only maintenance mode ([R-OPS-024](../spec/operations-and-observability.md)). Decisions: [Q-OPS-207](../spec/operations-and-observability.md#q-ops-207--the-banner-and-the-maintenance-mode-propagate-through-the-change-area-cache-and-no-migration-adds-an-area),
[Q-OPS-208](../spec/operations-and-observability.md#q-ops-208--the-read-only-mode-is-refused-at-four-places-by-a-default-of-refusal-and-the-banner-write-is-refused-with-the-rest),
[Q-OPS-209](../spec/operations-and-observability.md#q-ops-209--the-settings-answer-422-with-the-member-that-is-wrong-take-no-if-match-and-report-maintenancemode-from-the-store).

This is not the deletion pause of `quader admin maintenance pause-deletions` ([internal/maintenance](../../internal/maintenance/deletions.go), R-HA-025): that flag
stops the deletions only, a restore sets it, and it has operations of its own (`/api/v1/system/maintenance/deletions`,
[system_deletions_api.go](../../internal/api/v1/system_deletions_api.go)); it is read from PostgreSQL on every request and needs no
propagation, since every deleter reads it before each batch.

## Files

| File | Responsibility |
|---|---|
| [internal/sysstate/store.go](../../internal/sysstate/store.go) | `Store`: `Read` (PostgreSQL), `Get`/`Maintenance` (the cached copy, gated by the freshness of the change log), `RefuseWrite`, `SetBanner`, `SetMaintenance` (validate, write the key, `Notify` the area `cache` with kind `system_state`, record the audit event, in one transaction), `Refusal` |
| [internal/sysstate/maintenance_follower.go](../../internal/sysstate/maintenance_follower.go) | `MaintenanceFollower`: reads the mode from PostgreSQL at start, on the note of kind `system_state` and every 30 s, and holds the offline switch's fetch epoch (`Switch.Hold`) while it is `read_only` with `cacheFill: false`, so the upstream fetches running are cut (Q-OPS-495) |
| [internal/sysstate/releasecheck.go](../../internal/sysstate/releasecheck.go) | the check for newer versions (R-OPS-1080): the switch under `release_check`, the last outcome under `release_check_result`; both are read from PostgreSQL, no replica holds a copy. The look-up itself is [internal/releasecheck](../../internal/releasecheck): `Newest` (the bounded reading of the index), `Checker.Run` (one request, one outcome, one log record), `Compare`; the task is wired in [wire_release_check.go](../../internal/app/wire_release_check.go) |
| [internal/sysstate/upstream_contact.go](../../internal/sysstate/upstream_contact.go) | the contact address for the registries that ask for one (R-REPO-11280), key `upstream_contact`: `ValidContactAddress` (its form), `SetUpstreamContact`, and `UpstreamContactFollower`, which reads it from PostgreSQL at start, on the note of kind `system_state` and every 30 s; `Address()` is what a request to a registry reads, without I/O. A failed read keeps the last address |
| [queries/system_state.sql](../../internal/meta/postgres/queries/system_state.sql) | `SystemStateRead`, `SystemStateWrite`; the keys are `banner` and `maintenance_mode` |
| [internal/api/v1/system_state_api.go](../../internal/api/v1/system_state_api.go) | the four operations and `maintenanceGate` |
| [internal/api/v1/document.go](../../internal/api/v1/document.go) | `x-quader-maintenance: allowed` into `Operation.MaintenanceAllowed` |
| [internal/api/dispatch/dispatcher.go](../../internal/api/dispatch/dispatcher.go) | `Options.Writes`: routes of kind Upload, Delete and Admin |
| [internal/files/files.go](../../internal/files/files.go) | `Options.Writes`: `Deploy` and `Delete` |
| [internal/jobs/scheduler.go](../../internal/jobs/scheduler.go) | `TaskSpec.Mutating`, `WorkerOptions.ReadOnly` |
| [internal/app/wire_keys.go](../../internal/app/wire_keys.go) | builds the store in `wireInfra` (`infra.sys`), `readOnlyMode`, `offlineForMaintenance` (`cacheFill: false` as the proxy engine's `GlobalOffline`), and starts the `MaintenanceFollower` on the offline switch |

## How to refuse a new write path

1. A management operation is refused by default; to keep it callable add `x-quader-maintenance: allowed` in `api/openapi.yaml` and its ID to `maintenanceAllowed` in [maintenance_gate_test.go](../../internal/api/v1/maintenance_gate_test.go), with the reason in the PR.
2. A package-protocol route needs nothing if its kind is Upload, Delete or Admin. A route that can write outside `/api/v1/`, `/api/<format>/`, `/v2/` and `/files/` stops start-up (`httpserver.CheckDoors`); one that must write in the mode calls `Store.RefuseWrite` where it should refuse and is named in `Exempt` of [wire_doors.go](../../internal/app/wire_doors.go) with its reason.
3. A task that deletes or rewrites content or caches sets `jobs.TaskSpec.Mutating`.

## Tests

Unit: [store_test.go](../../internal/sysstate/store_test.go), [maintenance_follower_test.go](../../internal/sysstate/maintenance_follower_test.go), [upstream_contact_test.go](../../internal/sysstate/upstream_contact_test.go), [maintenance_gate_test.go](../../internal/api/v1/maintenance_gate_test.go). Integration, three web replicas and a worker with Valkey stopped, run through the
slot wrapper: `TestR_OPS_024_ReadOnlyMaintenanceMode` and `TestR_OPS_025_SystemBanner` in [test/integration/api](../../test/integration/api/system_state_test.go).
