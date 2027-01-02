# Audit trail

Package [internal/audit](../../internal/audit): the event registry, the recorder, the revocation journal row, the store-side query
and the partition and retention maintenance. Requirements: R-OPS-014 (registry), R-OPS-015 (recording), R-OPS-016 (catalog),
R-OPS-017 (query), R-OPS-054 and R-OPS-055 (a download per item, the rows of the screen) in
[operations-and-observability.md](../spec/operations-and-observability.md); the journal in R-HA-054
([ha-and-helm.md](../spec/ha-and-helm.md)). Decisions: Q-OPS-38 to Q-OPS-44. The security view is
[security/audit.md](../security/audit.md).

The package is a domain package. The contract files (`registry.go`, `event.go`) import only `meta`; the implementation also uses
`meta/postgres` and its sqlc package `q`, as the job queue does. Every other domain package takes `audit.Recorder` and registers
its event types here.

## Files

| File | Responsibility |
|---|---|
| [registry.go](../../internal/audit/registry.go), [schema.go](../../internal/audit/schema.go) | `EventType`, `Register` (panics on a programming error), `Freeze`, `Lookup`, `Types`; the rules of R-OPS-014 and the bounded-array check of the data schema |
| [event.go](../../internal/audit/event.go) | `Event` (with `At`, the time of an asynchronous event the producer learned of later), `Actor`, `Subject`, `Source`, `Outcome`, `Recorder`, `Nop` |
| [events_audit.go](../../internal/audit/events_audit.go), `events_<area>.go` | the types of one area; the audit area registers `audit.exported` and `audit.read`, [events_bastion.go](../../internal/audit/events_bastion.go) the `bastion.*` events of a registration (no journal flag; the token events of a Bastion token are registered with the identity events and carry `resource_type` `bastion`, R-BAS-004); [events_bastion_iface.go](../../internal/audit/events_bastion_iface.go) the two events of the Bastion interface (`bastion.contact`, `bastion.downloads.dropped`) |
| [recorder.go](../../internal/audit/recorder.go) | `Writer`, `New`, `RecordTx` and `RecordAllTx` (the transactional path, in batches), the journal rule, the PostgreSQL sink |
| [async.go](../../internal/audit/async.go) | `Record` (the asynchronous path), the bounded buffer, the batch loop, the backoff, `Flush` |
| [dedup.go](../../internal/audit/dedup.go) | deduplication of `authz.denied` and `token.rejected`, the switches for anonymous denials and downloads |
| [row.go](../../internal/audit/row.go) | `Event` to table row: validation, truncation, UUID and address handling, the error sentinels; every string of the details passes the scrubber (`scrubbed`, `observability.ScrubJSON`) and is cleaned of what the database refuses; a free-text column passes it too (`clipText`), a name only its token rules (`clipName`, Q-OPS-34420; a repository's qualified name and a project's key are stored as they are: `repositoryName`, `projectKey`); a journal entry gets the checks of `object` alone, and `journalEntry` of recorder.go refuses one with such text (Q-ARCH-1596, Q-OPS-5530) |
| [logcopy.go](../../internal/audit/logcopy.go), [logsplit.go](../../internal/audit/logsplit.go) | the `log: audit` record; an event longer than `audit.log_line_max_bytes` as several, its details cut by `splitDetails` between members and between the items of a list (Q-OPS-34470) |
| [audittest](../../internal/audit/audittest/schema.go) | `Checker`: the details of an event against its type's schema, for tests. The integration tier sets it for every event a test writes in its own process (`audit.SetDetailsCheck` in [auditdetails.go](../../test/integration/testenv/auditdetails.go)); the product sets none ([archtest](../../internal/archtest/auditdetails.go)) |
| [store.go](../../internal/audit/store.go) | `Store`: `Query`, `Get`, `Maintain`, `PartitionsReady`, `Prepare`, `SyncRetention`, `CheckExportRange` |
| [rows.go](../../internal/audit/rows.go) | `Store.Rows` and `Store.GroupItems`: the rows of the screen, one act of several items (a download, a push or a publish, a delete, the data keys, the allowed writes) as one row (R-OPS-055, R-OPS-056); `GroupedEvents`, `ActOf`, `DownloadGap`, `DownloadPreview`, `DownloadReadLimit` |
| [reads.go](../../internal/audit/reads.go) | `Read`, `ClaimRead`, `ReadWindow`: a read of the trail, its key (the principal, the look — the kind, with the rows and the timeline one look —, the filters, the range at the window's grain) and the claim of its window in `audit_read_mark` ([00179](../../internal/meta/postgres/migrations/00179_audit_read_marks.sql)), Q-OPS-474 |
| [uuid.go](../../internal/audit/uuid.go) | UUIDv7 for event IDs and the time they carry; the 12 bits after the millisecond are a per-process counter, so the events of one transaction (same `occurred_at`) sort in creation order (Q-OPS-62) |
| [../api/v1/audit_api.go](../../internal/api/v1/audit_api.go), [../api/v1/audit_rows_api.go](../../internal/api/v1/audit_rows_api.go), [../api/v1/audit_source.go](../../internal/api/v1/audit_source.go) | The three management operations of the events and the two of the rows; the recorder wrapper that adds the request's source |
| [../meta/postgres/queries/audit.sql](../../internal/meta/postgres/queries/audit.sql) | every statement; generated code in `q/audit.sql.go` |
| [../meta/postgres/audit.go](../../internal/meta/postgres/audit.go) | `IsDataError`, `IsPrivilegeError`, and the migrate runner's retention write |
| [../app/wire_audit.go](../../internal/app/wire_audit.go) | start-up step 4 and the shutdown flush |

## Model

An event is a row of `audit_event` ([00006_audit.sql](../../internal/meta/postgres/migrations/00006_audit.sql)): partitioned by month on
`occurred_at`, primary key `(occurred_at, id)`, no foreign keys. `id` is a UUIDv7 the producer's clock makes; `occurred_at` is the
database's clock in the last step of the transaction for a transactional event ([Q-BAS-52670](../spec/bastion.md#q-bas-52670--an-audit-event-is-written-in-the-last-step-before-its-commit-and-carries-the-time-of-that-step))
and the producer's time for an asynchronous one (Q-OPS-43). The columns, and which field of
`audit.Event` fills each, are:

| Column | From | Note |
|---|---|---|
| `action`, `category` | the registry entry of `Event.Type` | the event cannot name another category |
| `outcome` | `Event.Outcome` | `success` (the default when empty), `failure`, `denied`, `warning` (it happened, and an administrator should look: `audit.Warning`, [Q-AUTH-402](../spec/identity-and-authentication.md#q-auth-402--a-warning-is-an-outcome-of-its-own); migration `00078`). There is no severity: a producer that wants an event noticed records it with `warning`. The producers are `user.groups.claim_missing` and `user.groups.result_skipped` ([claimstate.go](../../internal/auth/principal/claimstate.go)), the three local administrator events for everything but a refused sign-in ([breakglass.go](../../internal/auth/oidc/breakglass.go)) and `system.backup.completed` of a run with warnings ([create.go](../../internal/backup/create/create.go)); [R-AUTH-041](../spec/identity-and-authentication.md#r-auth-041--authentication-audit-events) lists them |
| `actor_type`, `actor_name` | `Actor.Kind`, `Actor.Name` | `break_glass` is stored as `breakglass` |
| `actor_id`, `token_id` | `Actor.ID`, `Actor.TokenID` | stored only when a UUID |
| `auth_method` | `Actor.AuthMethod` | |
| `source_ip`, `user_agent`, `trace_id` | `Source` | the address may carry a port; not an IP: null |
| `replica` | `Options.Replica` | the instance name |
| `endpoint`, `repository`, `path`, `reason` | `Endpoint`, `Repository`, `Path`, `Reason` | a repository subject fills `repository` when empty |
| `resource_type`, `resource_id` | `Subject.Kind`, `Subject.ID` (else `Subject.Name`) | |
| `details` | `Event.Details` | a JSON object; `{}` when empty; never a secret |

## Registry

`Register` is called from the `init` of `events_<area>.go` and panics on: an invalid name, unknown category or mode, a duplicate, a
journal flag on a type that is not transactional, an entry rule without the flag, an `optional` entry outside the shared types
(`sharedTypes` in [registry.go](../../internal/audit/registry.go)), a schema that is not a JSON object or has an array without `maxItems` of at most 1,000, or a
registration after `Freeze`. `Freeze` runs in `freezeRegistries` of the composition root. Names are a public contract (R-OPS-014): never
reuse or rename one without the alias rule.

`package.published` has many writers, one per format. Each fills `audit.Published` of [published.go](../../internal/audit/published.go)
and records its `Data()`; `TestR_OPS_014_PackagePublishedDataIsItsSchema` fails when the struct and the registered schema part, or a
writer builds the details another way.

## Transactional and asynchronous recording

```text
RecordTx(ctx, tx, ev)                       Record(ctx, ev)
  registry lookup, mode, journal rule         registry lookup, switches (anonymous denials, downloads)
  toRow; INSERT audit_event (now())           toRow (producer time), UUIDv7
  [INSERT revocation_outbox, same tx]         dedup: first / repeat / summary
  tx.After: log copy, counter                 non-blocking send into the buffer (async_buffer)
  any error fails the caller's transaction      full: log copy + quader_audit_events_dropped_total
                                              loop: batch of 500 or every second, one INSERT
                                              written: log copy + quader_audit_events_total
```

- `RecordTx` is for `Transactional` types and returns an error for anything else; a `None` type is a no-op. The caller returns the
  error from its transaction function, which rolls the change back. Errors are the sentinels `ErrUnknownType`, `ErrWrongMode`,
  `ErrJournalEntryRequired`, `ErrJournalNotAllowed`, `ErrInvalidEvent`.
- **The rows are written at `meta.StageAudit`**, the last stage before the commit, not by the call: nothing in the transaction can read them,
  a PostgreSQL error of the insert fails the commit, and work undone to a savepoint takes its events with it (`meta.TxState.Discard`). Code
  that opens a savepoint of its own and records events in it must mark and discard the hooks as `inEntry` of
  [batch.go](../../internal/repository/batch.go) does.
- `audit.RecordAllTx(ctx, rec, tx, evs)` records many transactional events of one change: a `BatchRecorder` (the `Writer`, `Nop`, and
  the API's `requestRecorder`) checks every event first; the audit rows go in with one statement per 500 and their journal rows
  with one statement per 500; any other `Recorder` (a test fake) gets one `RecordTx` each. `RecordTx` is the batch of one. A producer
  whose number of events only the data bounds uses it: `principal.RecordTokensRevoked` writes the `token.revoked` of every token a
  revocation ends (Q-AUTH-198).
- `Record` is for `Async` types and never returns anything. A bad call (an unregistered or transactional type, an invalid event) is
  logged at error level and skipped, because the request must not fail.
- The batch statement takes the rows as one JSON array of text values, so it is one statement of one shape ([audit.sql](../../internal/meta/postgres/queries/audit.sql),
  `InsertAuditEvents`); `ON CONFLICT DO NOTHING` makes a retry after an ambiguous failure harmless.
- While PostgreSQL does not answer, the writer keeps the batch and retries with a backoff of 0.5 s doubling to 10 s; Record keeps
  returning at once, and events that find the buffer full go to the log stream and the dropped counter. A batch the table refuses for
  its data (class 22/23) is split, and only the refused rows are dropped (Q-OPS-41).
- `Flush(ctx)` at shutdown (the `Flusher` phase, step 6): stops intake, writes the buffer and every open deduplication summary, and gives
  up at the context's deadline, writing the rest to the log stream and naming their number in one app-log warning. After `Flush` an
  event goes to the log stream only.
- `drop` counts by the label `reason` of `quader_audit_events_dropped_total`: `buffer_full`, `refused` (a row class 22/23 refuses) and
  `shutdown` (after `Flush`, or past its deadline); `audit.DropReasons` lists them for the series made at start-up. The chart's alert
  `QuaderAuditEventsDropped` fires per reason.

## Journal row

An event type with `Journal: audit.JournalRevocation` and `Entry` required (the default) must come with `Event.Journal`, a JSON object
of IDs, names and states, never a secret or a hash. The writer inserts the `revocation_outbox` row after the event's own, with its `id`, its
`occurred_at` as `at` and the registry name as `event`, in the same transaction (`InsertRevocationOutbox` takes a JSON array, so
`RecordAllTx` writes the rows of a batch with one statement). An optional-entry type writes a row only when the
producer passes an entry. The shape of the entry belongs to the owning page; the writer checks that it is an object of at most
`audit.MaxDocument` bytes that the database can store, and never changes a string of it: the scrubber does not see it
([Q-OPS-5530](../spec/operations-and-observability.md#q-ops-5530--a-journal-entry-is-stored-as-its-producer-wrote-it)). The shipper
([internal/journal/ship](../../internal/journal/ship)) reads `revocation_outbox` in `id` order.

## Deduplication

`authz.denied` and `token.rejected` are the only deduplicated types, matched by name ([dedup.go](../../internal/audit/dedup.go)):

| Type | Key | Window |
|---|---|---|
| `authz.denied` | actor ID (else name), `details.required_action`, repository, path, `Subject.Name` | `audit.denial_dedup_window` |
| `authz.denied`, anonymous | client address | the same; recorded only with `audit.record_anonymous_denials` |
| `token.rejected` | `Subject.ID` (else `details.token_id`; else the client address) | `audit.token_rejection_dedup_window` |

The first occurrence is written at once with `details.count` 1; repeats are counted in memory; the closed window yields one summary
with `details.count` = the repeats and `details.repeat_of` = the first event's ID, in a new event with the first one's fields. A window
of 0 turns deduplication off. The table holds at most `async_buffer` open windows (Q-OPS-42). `artifact.downloaded` is recorded only with
`audit.record_downloads`. A producer therefore passes `details.required_action` with every `authz.denied`.

## The Bastion feed over the journal

The revocation feed of the Bastion interface (R-BAS-015, [Q-BAS-29](../spec/bastion.md#q-bas-29--the-feed-reads-the-journals-events-from-the-audit-table),
[Q-BAS-68](../spec/bastion.md#q-bas-68--the-feed-advances-over-every-event-it-consumed-and-is-cut-at-event-boundaries))
reads the journaled events from `audit_event` itself, not from `revocation_outbox` (which a worker ships and deletes) and adds no write path.
It lives in [bastionmain/feed.go](../../internal/bastionmain/feed.go), over the queries of
[bastion_feed.sql](../../internal/meta/postgres/queries/bastion_feed.sql).

- **The list of actions** is `feedActions()`: the subset of the registry that the table of R-BAS-015 maps. A test checks that every name is a
  registered, transactional event and that each journaled type the table names is in it. A new event type that narrows access needs a row in the table, a
  case in `mapEvent` and an entry in the list, or the Bastion keeps what it should drop.
- **A poll** is `BastionFeedCursorState` (does the cursor's event exist, the database clock, the retention), `BastionFeedBehind` (the events within the
  lookback up to and including the cursor, at most `4 × max_page + 1`) and `BastionFeedAhead` (the events after it, `limit + 1`), all by the primary key
  `(occurred_at, id)`; a `content` entry adds `BastionVirtualClosure` per repository.
- **`reset`** is the cursor's event gone within the retention, a cursor in the future beyond the lookback, a cursor before the retention, or more than
  `4 × max_page` events behind it. The test deletes the cursor's row to stand for a point-in-time restore.
- **The fields an event must carry** for its entry: `resource_id` (the token, user or service account ID), `repository` (`npm.unpublish`,
  `package.deleted`), `details.predecessor` (`token.rotated`), `details.tokenIds` (`ci.token.revoked`), `details.principal` and `details.principalId`
  (`authz.role.unbound`), `details.removed[].memberId` and `details.added[].memberId` (`group.members.changed`), `details.endpoint` (`endpoint.exposure.*`) and `details.before` and
  `details.after` of a level (`authz.project.visibility_changed`) and of the external flag (`user.external_changed`). Changing one of them in its producer changes the feed.

## Query

`Store.Query(ctx, Filter, Page)` returns `Result{Items, Next}`; `Next` is the keyset position `(OccurredAt, ID)` of the last item, to
pass back as `Page.After`. Newest first by default; `Page.Oldest` is the export order. A page is one short read on the main pool, with no
transaction held between pages, which is what the export needs (R-OPS-017). Defaults: `From` = the last 24 hours, `To` open, `Limit` 100,
at most 1000. `Filter.Action` is an exact name or a prefix ending in `.*` (the prefix is matched on the whole dotted name, so `a.b.*`
does not match `a.bc.d`). `Filter.Actor` is an ID or a name. `Get(ctx, id)` reads only the partitions around the time the UUIDv7
carries. `CheckExportRange(from, to)` is the export's range check (both bounds, at most 400 days, code `invalid_audit_range`). The
handlers are a thin layer ([below](#management-operations)).

## Management operations

[audit_api.go](../../internal/api/v1/audit_api.go) serves the store. The three operations declare `permission: audit:read`
(R-AUTHZ-010; the R-OPS-017 text calls it `audit.read`), which the authorization step enforces before the handler; the store has
no check of its own; `TestR_OPS_017_PermissionAndFilters` holds the refusal ([security/audit.md](../security/audit.md)).

| operationId | Method and path | Permission | Notes |
|---|---|---|---|
| `listAuditEvents` | `GET /api/v1/audit/events` | `audit:read` | newest first; filters `from`, `to`, `action` (exact or `prefix.*`), `category`, `outcome`, `actor`, `token`, `address`, `repository`, `resourceType`, `resourceId`, `traceId`; `limit` 1 to 1,000, default 100; cursor over `(occurredAt, id)` with the fingerprint of the filters |
| `getAuditEvent` | `GET /api/v1/audit/events/{id}` | `audit:read` | `404` for an unknown ID and for a string that is not an event ID |
| `exportAuditEvents` | `GET /api/v1/audit/events/export` | `audit:read` | `from` and `to` required (`400 invalid_audit_range`), at most 400 days; `format=jsonl` (default) or `csv`; oldest first |
| `listAuditRows` | `GET /api/v1/audit/rows` | `audit:read` | the filters, limit and cursor of `listAuditEvents`; a page of rows, each `{event, group}` ([below](#the-rows-of-the-screen)) |
| `listAuditRowEvents` | `GET /api/v1/audit/rows/{id}/events` | `audit:read` | the events of the row whose first event is `id`, oldest first, without a filter; the cursor carries the ID and is refused for another row; `404` for an ID that begins no row of several events |
| `getAuditTimeline` | `GET /api/v1/audit/timeline` | `audit:read` | the filters and range of `listAuditEvents` (at most 400 days), no page; the events per cell ([below](#the-search-and-the-strip)) |

How the pieces fit:

- The page limits are the audit ones (`audit.DefaultLimit`, `audit.MaxLimit`), passed to `ParseList` through a copy of the API
  configuration; `Store.Query` does its own `limit + 1` read, so the handler builds `Page` itself and encodes the cursor with
  `ListQuery.EncodeCursor([occurredAt, id])`. The cursor is sealed (Q-API-2110); one issued for other filters is `400 invalid_cursor`.
- A list, one event and one row's events read the store first, then `recordRead` claims the read's window (`audit.ClaimRead`) and, when
  it opened one, writes `audit.read` in the same transaction, before the answer: once per principal and query in `audit.ReadWindow`
  across the replicas (R-OPS-017, Q-OPS-474). An error there answers 500 and nothing is sent.
- The export first commits `audit.exported` through `Server.recorder().RecordTx` in a transaction of its own (`recordExport`), then
  loops `Store.Query(..., Oldest: true)` in batches of 1,000 and writes each batch with a flush. No transaction is open between
  batches. A failing batch panics with `http.ErrAbortHandler`, which the chain re-raises, so the chunked answer ends without its
  terminating chunk and the client sees a cut export. The document gives the streamed media types no schema (a line-delimited stream
  is not one JSON document); the JSON Lines line is `AuditEvent`.
- `from` and `to` of the export are declared optional in the document although required, so the generated wrapper does not answer
  its generic 400 before `audit.CheckExportRange` answers `invalid_audit_range`.
- The CSV encoder prefixes a cell that would open as a formula with an apostrophe (`csvSafe`).

### The source of an event

[audit_source.go](../../internal/api/v1/audit_source.go) (`WithRequestSource`) wraps the recorder at the composition root
(`wireAudit` in [wire_audit.go](../../internal/app/wire_audit.go) returns the wrapper as `auditArea.rec`). An event recorded with a request context gets the client address, the trace
ID, user agent and the endpoint when its producer left them empty, so a domain package never passes the request down (Q-OPS-49). The source comes from `caller.SourceFrom(ctx)` (the chain keeps the User-Agent in `RequestInfo`); the actor of a request comes from `v1.ActorFrom(caller.Principal)`, which fills the token ID and the authentication method, and a principal ID in an actor passes `principal.IDOrEmpty` (Q-OPS-152). The deduplication
of an anonymous refusal keys on that address, and the filter `traceId` finds an event by the `X-Request-Id` the client received.

## The rows of the screen

The audit log's screen reads rows, not events (R-OPS-055, R-OPS-056, ADR-297): the stored events stay one per item (an
`artifact.downloaded` per item served, an `artifact.deployed` per file stored, an `artifact.deleted` per file removed, the format's
event per version), and the read joins the events of one act of one caller on one unit into one row. Nothing of it is written: the rows
are a function of the stored events, so the same events form the same rows on every replica, at any time.

- **The acts.** `audit.ActOf` maps an action to its act (`actActions` in [rows.go](../../internal/audit/rows.go)): `download`
  (`artifact.downloaded`), `datakeys` (`bastion.data_key.handed`), `upload` (`artifact.deployed`, `package.published`, `npm.publish`),
  `delete` (`artifact.deleted`, `oci.manifest.deleted`, `deb.package.deleted`, `npm.unpublish`, `package.deleted`,
  `ansible.version.deleted`), `writes` (`authz.write.allowed`) and `reads` (`authz.read.allowed`). `GroupedEvents` lists them; a new action
  of an act is added there, in the `CASE` of `audit_row_key` (newest: migration 00357) and in the lists of the statements and of the index, which
  `TestR_OPS_056_TheStatementsNameTheGroupedActions` holds together.
- **A run of the system.** The job worker puts the job's ID into its handler's context (`audit.WithJob`); `Writer.RecordAllTx` adds it as
  `details.job` to a delete a system actor writes there (`withRun` in [run.go](../../internal/audit/run.go)), and `audit_row_key` takes
  `details.job` in place of `details.unit`, so a retention run's removals of many packages are one row (`Group.Units`, `Group.Job`). `groupOf` names an upload a `push` where its `package.published` names a format of `pushFormats` (OCI, NuGet), a
  `publish` where it has any version's event, an `upload` otherwise.
- **What an event names.** A download: `items.Store.Served` writes `size`, and `package`, `version` and `unit` from `ServedEvent.Unit`,
  which the host fills for every serve, link, handover and remote stream through `Host.downloadUnit`
  ([download_unit.go](../../internal/formathost/download_unit.go)): `UnitOf` classifies the item's path with the request's format, takes
  the version the request was allowed to read where the path names none (`requestState.noteRead`), and keys the unit by
  `formats.Descriptor.DownloadUnit` (an image's name, `<name>@<version>`, none for a file). A change: the item store's
  `Options.Units` (`changeUnits` of the composition root, `UnitOf` without a read) names the unit of `artifact.deployed` and
  `artifact.deleted` in `nameChangeUnit` ([commit.go](../../internal/items/commit.go)): a push the format's unit, a delete the package,
  a generic file its folder (`FolderUnit`: the folder written into, or the folder the delete named, `who.root`). The formats' producers
  name the same unit on their events: OCI's `RecordPublished` and `RecordManifestDeleted` the image, NuGet's `package.published`
  `<id>@<version>` and `package.deleted` the ID, npm's `npm.publish` `<name>@<version>` and `npm.unpublish` the name, Ansible's
  `<namespace.name>@<version>` and the name, Debian's the file's own (`rows.Published.Unit`, `rows.PackageDeleted.Unit`, set by the hook
  from the format's classification of the path). `authz.Engine.decisionEvent` names an allowed write's package, else its path's folder
  (`writeUnit`). The trace of a data key handed to a Bastion and a download a Bastion reports carry a download's unit.
- **The key.** `audit_row_key(action, repository, unit, actor_type, actor_id, actor_name, token_id, source_ip)`, since migration 00357
  the first 16 bytes of a SHA-256 as `uuid`, whose text begins with the act (a `CASE` in its body: an index's expression is evaluated with the system's schemas as its
  search path, so it calls no function of the schema), indexed with `occurred_at` and `id` for the actions of `GroupedEvents` that name a
  unit (`audit_event_row_idx`). A statement that walks it states both predicates of the index (`action IN (…)` and
  `details ->> 'unit' IS NOT NULL`) literally, so the planner can use it.
- **A page** (`Store.Rows`): `ListAuditRowsNewest` is the events list's statement with one condition more: an event of a grouped action
  that names a unit is left out when an event of its key that the filters choose lies at most `DownloadGap` (60 s) before it within the
  range (an index probe that reads the predecessor's row for the filters of the action, its prefix, the category, the outcome, the
  resource and the trace). What stays is a page of rows, each a single event or a group's first event. `ListAuditGroupMembers` then walks
  every group of the page in one statement: a recursive CTE that takes, from each start, the next chosen event of its key within the gap
  (one probe each), up to `DownloadReadLimit + 1` items, and returns the events whole. `groupOf` counts them, sums the sizes of the files
  (`fileActions`), counts the distinct versions and keeps the first `DownloadPreview`. Two statements a page, one where the page holds no
  group.
- **One row's events** (`Store.GroupItems`): `Get` reads the first event, `AuditGroupStartKey` checks that it begins a group and returns its
  key, and the walk from the cursor's event, without a filter, reads a page; a cursor whose event has another key is refused.
- **The actor's filter** is an ID (a UUID, `actor_id`) or a name (`actor_name`), never both (`queryArgs.actorID`, `actorName`), so that it
  is an index condition of the events, the rows and the export: `audit_event_actor_idx` of 00006 and `audit_event_actor_name_idx` of
  00144 (Q-OPS-452).
- **Measured once** (2026-11-26, W33's measurement repeated with the acts of R-OPS-056: the integration stack's PostgreSQL on the
  development machine while other builders' tests ran on it, 3.0 million events in the last 24 hours: 1.8 million downloads (120,000 pulls
  of 15 items by 2,000 callers of 300 images in 50 repositories), 420,000 events of 20,000 pushes of 11 files with their writes by 500
  callers, 40,000 events of 10,000 deletes of three files and their version by 200 callers, and 740,000 other events by 3,000 actors; the
  medians of seven reads through `Store.Rows` and `Store.Query`):

  | Read | 00142 (W33's numbers, an idle machine) | 00144 with the name's index | without it |
  |---|---|---|---|
  | rows, first page of 100 | 6.6 ms | 43 ms (`EXPLAIN ANALYZE`: 11 ms, 1,158 events scanned, 1,158 probes) | 37 ms |
  | rows, two pages of 100 | 2.6 to 4.5 ms for the second | 69 ms | 123 ms |
  | rows, 1,000 | 18 ms | 439 ms (`EXPLAIN ANALYZE`: 1.5 s, 12,600 events scanned, 12,556 probes of 0.11 ms) | 680 ms |
  | rows, `action=artifact.deployed` | — | 184 ms | 263 ms |
  | rows, `category=authz` | — | 38 ms | 82 ms |
  | rows, `repository=` | 82 ms | 28 ms | 55 ms |
  | rows, `actor=` a name | 1.2 s | 20 ms | 2,134 ms |
  | rows, `actor=` a name of no event | — | 6 ms | 3,946 ms |
  | rows, `actor=` an ID | — | 30 ms | 61 ms |
  | events, first page of 100 | 2.9 ms | 5.1 ms | 30 ms |
  | events, `actor=` a name | 95 ms | 2.6 ms | 177 ms |

  The two runs with and without the index were minutes apart on a machine whose load changed (the events list's first page took 5 and
  30 ms), so only the order of magnitude compares; what is stable is that a page of rows scans every event of its range down to its last
  row's first event and probes the index once per grouped event, so a page costs its events, about twelve per row of this mix (W33's 6.6 ms
  were of the same shape). The indexes at 3 million events: `audit_event_row_idx` 183 MB (00142's held the downloads alone: 129 MB),
  `audit_event_actor_name_idx` 143 MB, `audit_event_actor_idx` 165 MB, the primary key 155 MB. The write cost of the name's index: 100,000
  events in batches of 1,000 took 1.44 s without it and 2.16 s with it (about 7 µs more per event, under the same load). The measurement
  is not a test: it took four minutes and asserts nothing that the integration tests do not.
- **Why a chain and not a window:** whether an event begins a row depends only on the events of its key in the minute before it, so a
  newer event never changes an older row, and no page needs the history before it (Q-OPS-439).

The screen ([audit-log.ts](../../web/src/app/features/audit/audit-log.ts)) keeps the opened rows by their first event's ID, so they stay
open while `live()` reads the rows shown again; `?group=<id>` lists one row's events through the same table.

## The search and the strip

The audit log's search and strip (R-UI-037, R-OPS-017), from the screen to the statement:

| Piece | Where | What |
|---|---|---|
| The filters `token` and `address` | `tokenAndAddress`, `ParseAddress`, `CheckSearch` in [timeline.go](../../internal/audit/timeline.go) | a token is a UUID; an address is an address (a network of its full length) or a network whose host bits are cleared, an IPv4 written as IPv6 is IPv4, a zone is refused; each malformed one a 422 naming its parameter, checked in `auditFilter` before any read, so an export refuses it before its first byte |
| The statements | `ListAuditEventsNewest`, `ListAuditEventsOldest`, `ListAuditRowsNewest`, `CountAuditEvents` in [audit.sql](../../internal/meta/postgres/queries/audit.sql) | `token_id = $token`, `source_ip <<= $address::inet`; the predecessor of a row needs neither: the token and the address are parts of `audit_row_key` |
| The strip | `Store.Timeline` in [timeline.go](../../internal/audit/timeline.go), `GetAuditTimeline` in [audit_rows_api.go](../../internal/api/v1/audit_rows_api.go) | the cell is the shortest of `timelineCells` that cuts the range into at most 52; `date_bin` with `to` as its origin, so the cells end at `to`; the empty cells are filled in Go |
| The tokens' suggestions | `SearchTokens` in [search.sql](../../internal/meta/postgres/queries/search.sql), `SuggestTokens` in [suggest.go](../../internal/auth/principal/suggest.go), the kind `token` of [search_api.go](../../internal/api/v1/search_api.go) | personal and service-account tokens by description, hint, owner or technical token, or by a value whose hint it begins; `tokens:read` |
| The indexes | [00197_audit_search.sql](../../internal/meta/postgres/migrations/00197_audit_search.sql) | `audit_event_token_idx (token_id, occurred_at DESC)`, `audit_event_address_idx (source_ip, occurred_at DESC)`, and the column `resource_name` |

**Measured once** (2026-12-04, a throwaway PostgreSQL 18.6 in Docker on the development machine, 1 GB shared buffers, 64 MB work_mem,
6.07 million events over 90 days: 4.2 million downloads of 200 CI actors with their tokens from 2,000 addresses of 10.40.0.0/21, 1.8
million other events of 2,000 users with 4,000 tokens from 3,000 addresses of 10.0.0.0/8, 60,000 sign-ins from 2001:db8::/32, a user of
20 events a day and a user of 5,000 events in one hour; `EXPLAIN ANALYZE` of the generated statements with custom plans, warm, the
second of two runs):

| Question | Strip 24 h | Strip 30 d | Strip 90 d | List 30 d | Rows 30 d |
|---|---|---|---|---|---|
| none | 58 ms | 1.73 s | 6.1 s | 0.6 ms | 10 ms |
| a user (by name), steady | 0.06 ms | 0.5 ms | 1.5 ms | 0.2 ms | 0.4 ms |
| a user (by name), the burst | 0.03 ms | 3.2 ms | 3.3 ms | 0.3 ms | 0.4 ms |
| the steady user's token | 0.1 ms | 0.4 ms | 1.6 ms | 0.2 ms | 0.3 ms |
| an address (192.168.7.21) | 0.07 ms | 1.8 ms | 1.3 ms | 1.1 ms | 1.4 ms |
| a /24 (the burst's) | 0.04 ms | 10 ms | 4.1 ms | 5.8 ms | 5.9 ms |
| a /24 of the CI (a 32nd of their events) | 7 ms | 140 ms | 480 ms | 2.1 ms | 2.6 ms |
| 10.0.0.0/8 (nearly every event) | 64 ms | 1.88 s | 5.4 s | 0.3 ms | 1.2 ms |
| 2001:db8::/32 (60,000 events) | 0.7 ms | 16 ms | 44 ms | 15 ms | 83 ms |

Each filter's read is an index range of its own (`Index Cond: source_ip >= '192.168.9.0/24' AND source_ip <= '192.168.9.255'` for the
network). The strip without a filter, or with one that holds nearly every event, reads every event of the range, about 1 µs each, and
sorts them by cell (the planner cannot know that 52 cells are few, so it groups by sorting); over 30 days of this volume it passes a
second, over 90 days the request's 5 s bound, and the screen then says to search or to shorten the range. A form that joins a series
of the cells to the events (no sort) took 3.8 s for 90 days without a filter but 13.6 s for the /8 and 20 ms for a user, so the
statement stays one pass. The indexes at 6.07 million events: `audit_event_token_idx` 238 MB, `audit_event_address_idx` 184 MB, beside
the primary key's 303 MB. The measurement is not a test.

## Partitions and retention

| Where | What | Code |
|---|---|---|
| `quader migrate up` | writes `audit.retention_days` into `audit_policy` when it differs, then calls `audit_maintain_partitions()` | `postgres.syncAuditPolicy`, `MigrateOptions.AuditRetentionDays` |
| start-up step 4 (`bootstrap`) | `Store.Prepare`: reconcile the retention (warn, naming `quader migrate`, when the runtime role may not write it), call the function, require the current and next month's partitions; retries with backoff while it fails, so the replica stays unready | `App.wireAudit` |
| every audit writer, hourly and after an insert met a missing partition | `Store.KeepPartitions`: calls the function only when the current or the next month is missing, and warns naming `audit-retention`; an async batch is then written once more | `Writer.keepPartitions` ([async.go](../../internal/audit/async.go)) |
| the `audit-retention` task | calls `Store.Maintain` daily (`a.auditStore`) | `App.registerAuditJobs` (R-OPS-019) |
| a restore | `audit_create_partitions(from, to)` as the schema owner | the restore Job (M5) |

## How an area adds an event type

1. Add the name to the domain table of [m1-contracts.md](m1-contracts.md#audit-event-naming) if it is new: `<domain>.<event>` or
   `<domain>.<object>.<event>`, lower snake case, past tense last.
2. In `internal/audit/events_<area>.go` call `Register` from `init`: category, mode (`Transactional` for state changes, `Async` for
   access), the webhook flag, the data schema (every array with `maxItems` of at most 1,000). A member the schema does not name fails the
   integration tests of the producer; a schema that means to be open says `"additionalProperties": true`. Add `Journal: audit.JournalRevocation` when
   the event removes access, updates an access-bearing object or withdraws content a restore would revive; leave `Entry` empty for the
   required default.
3. At the change, call `rec.RecordTx(ctx, tx, audit.Event{...})` inside the transaction function and return its error. Fill the actor
   from the principal, the source from the request, `Subject`, `Repository` and `Path` where they apply, `Details` per the schema
   (`changes` for an update, a secret only as `set`/`changed`/`cleared`), and `Journal` for a flagged type (before and after state
   without secrets for an update). The entry is stored as you pass it and lies in the bucket as text: put nothing into it that must not be
   read there, and no text of another system. Details and entry hold at most `audit.MaxDocument` bytes each and a list `audit.MaxArrayItems`
   items, and an event past the first fails the change: where the data bounds a list higher, or names of any length stand in it, cut the
   change into several events (`cutClaims` of [claims_record.go](../../internal/repository/claims_record.go)).
4. For an access event call `rec.Record(ctx, ev)`; it cannot fail. Pass `details.required_action` for `authz.denied`.
5. Test: an integration test that triggers the action and finds exactly one event with `actor_type`, `outcome` and the schema's keys
   (R-OPS-016 acceptance), and for a flagged type one `revocation_outbox` row with the event's `id`. Use `audit.Nop{}` in unit tests that
   do not look at the event, or a fake `Recorder` that keeps the events.

The composition root holds the recorder and the store as the audit area's result, `auditArea{rec, store}`
([areas.go](../../internal/app/areas.go)), built at step 4; a later step takes the area as a typed input (`wireBlob`, `wireInfra`) or
reads it with `part[auditArea](a.parts)`, and the handlers get the recorder from `App.auditRecorder` ([wire_api.go](../../internal/app/wire_api.go)),
which reads the copy `wireInfra` keeps (`infra.rec`) and answers `audit.Nop{}` on a process without PostgreSQL, where no audit area
is wired. The job handler reads the store through the late value `a.auditStore`, because the job registry is frozen before the area
is wired.

## Tests

| Where | What |
|---|---|
| [internal/audit](../../internal/audit) `*_test.go` | `journal_list_test.go` reads the table of R-HA-054 from the specification and checks that every event it names is registered with the journal flag, transactional and with a required entry (the events of areas that do not exist yet are on an explicit pending list, and a registered one must leave it); registry rules, row mapping, the writer against a fake sink (batching, backoff, drop on a full buffer, a refused row, flush at a deadline), deduplication, the switches |
| [test/integration/bastioniface](../../test/integration/bastioniface) | the feed over real events and over events inserted at chosen instants: the lookback, paging, event boundaries, the four resets (`feed_test.go`), the intake and the dropped count (`downloads_test.go`) |
| [test/integration/audit](../../test/integration/audit) | `tx_test.go` rollback, journal row, fault injection, ties; `async_test.go` batching, the locked table, the lost connection, a refused row, dedup over replicas; `partitions_test.go` start-up, retention, migrate; `query_test.go` ordering, keyset, filters, `Get`; `privileges_test.go` the runtime role; `rows_test.go` the rows of R-OPS-055 written by two replicas: a pull as one row, the rows of other callers and packages, single rows, every page size, the filters, stability under newer events, a download's events and the data keys' row |
| [test/integration/login/e1_5_test.go](../../test/integration/login/e1_5_test.go) | E1.5 across all the producers it names (login, failed login, token creation and revocation, policy change, denied deploy) through the real routes, found by the query and in the log stream ([login.md](login.md)) |
| [test/integration/audit/api_test.go](../../test/integration/audit/api_test.go) on [test/integration/stack](../../test/integration/stack) | E1.5 through HTTP on three replicas (policy changes and a denied deploy found by the query and present in the log stream), the permission on all three operations, the filter validation, a limit=1 walk across replicas with a write between pages, the correct count and `repeat_of` of denial summaries and the anonymous key by address, the export (2,300 events over three batches in both formats, `audit.exported` first, a slow reader holding no transaction, bad ranges, an export that cannot be recorded), and `authz.settings.changed` from a real repository update; `reads_test.go` one `audit.read` per reader and query across replicas, a new filter a new one |
| [internal/api/v1/audit_api_test.go](../../internal/api/v1/audit_api_test.go) | the filter and cursor parsing, the representation, the CSV encoder, `WithRequestSource` |
| [internal/items/served_unit_test.go](../../internal/items/served_unit_test.go), [internal/formathost/download_unit_test.go](../../internal/formathost/download_unit_test.go) | what a download's event names of its unit (R-OPS-054) |

Run: `set -a; . .dev/integration/env; set +a; go test -count=1 -tags integration ./test/integration/audit/...` (see [build-and-test.md](build-and-test.md)).

## Not built here

Resuming an export on the server side (the client resumes with an inclusive `from`). The `audit-retention` task is registered by the
composition root (`registerAuditJobs` in [wire_audit.go](../../internal/app/wire_audit.go)), and the journal writer that ships
`revocation_outbox` is [internal/journal/ship](../../internal/journal/ship).
