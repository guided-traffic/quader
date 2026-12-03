# Audit log

Find who did what in Quader, filter and export the events, and choose what is recorded and for how long.

## Read the log

**Who:** holders of `audit:read` (roles `admin`, `security-admin`, `auditor`)
**Where:** **Admin area › System › Audit log**

![The audit log: rows with time, actor, action, target and outcome, a push and a pull each as one row](../shots/audit-log.light.png)

The log shows the last 24 hours, newest first. Each row names its **Action** in words with the event type under it. Its **Outcome**
is **Success**, **Failure**, **Denied**, or **Warning**: it happened and deserves a look, such as a provider that stopped sending groups,
a local administrator sign-in, or a backup that completed with warnings.

| Control | Does |
|---|---|
| **Filters** | **Time range**, **Actor** (a user or service account, from a search), **Action** (a type or a prefix such as `token.*`), **Category**, **Repository**, **Resource kind**, **Resource ID**, **Outcome**; each set filter stands as a chip |
| A row | Opens the event beside the log: actor, token, resource, **Source address**, **Endpoint**, **Replica**, **Event ID**, **Trace ID** and details |
| **Show times in UTC** | Switches the time zone of the moments |
| **Export CSV**, **Export JSON Lines** | Downloads the current filter, oldest first, for at most 400 days; each export is itself recorded as `audit.exported` |

Reading the log is recorded too: `audit.read` names the reader and the filters, once per reader and filter in 15 minutes. Every event
type with its details: [Audit events](../reference/audit-events.md).

## One act, one row

Quader records every file it stores, serves or removes as an event of its own, but the log groups one caller's act into one row:

| Row | Joins |
|---|---|
| **Pushed**, **Published**, **Uploaded**, **Deleted** | The files and the version of one push, publish or delete of one image or package; a package deleted with all its versions is one row |
| A download (with `audit.record_downloads: true`) | The files one caller (same account, token and address) fetched of one image or version, each at most a minute after the last; **Time** says how long it went on |
| **Writes allowed** | The permission checks behind a push or a delete; filter by the category **authz** to see them alone |

The chevron opens a row with its first ten files; **All … items** shows every event of the row, and the exports then hold exactly those.
A refused download is always a row of its own. The exports and `GET /api/v1/audit/events` hold one event per file, version and check;
the rows are `GET /api/v1/audit/rows`.

## What is recorded and for how long

```yaml
audit:
  retention_days: 365              # default; 0 keeps every event
  record_downloads: false          # default; true: every file served
  record_anonymous_denials: false  # default
authz:
  audit:
    reads: denied                  # default: none | denied | all
```

Repeated denials and rejected tokens fold into one event with a count per dedup window. The daily task `audit-retention` and
`quader migrate` drop expired events. The keys: [`audit`](../reference/configuration.md#audit), [`authz`](../reference/configuration.md#authz).

> [!WARNING]
> The log is not tamper-evident: the database owner can change it, and a replica killed without a shutdown loses the events in its
> buffer. Ship the log stream `audit` ([Monitor](monitor.md#logs)) to a store outside Quader's control for a copy nobody here can change.
