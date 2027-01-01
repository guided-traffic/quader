# Audit log

Find who did what in Quader, filter and export the events, and choose what is recorded and for how long.

## Read the log

**Who:** holders of `audit:read` (roles `admin`, `security-admin`, `auditor`)
**Where:** **Security audit › Audit log**, or **Admin area › System › Audit log**: the same screen

![The audit log: the search beside Filters, the strip of the counts, rows with target, time, actor, action and outcome](../shots/audit-log.light.webp)

The log is newest first. Each row starts with its **Target**, the project, repository, package and version or the user, group or policy
the event was about; every part of it opens its page in a new tab, so the log stays open. **Details** under the outcome opens the event
beside the log; **Back** returns to the search and the filters as they were. The **Outcome** is **Success**, **Failure**, **Denied** or
**Warning**: it happened and deserves a look, such as a provider that stopped sending groups or a local administrator sign-in.

| Control | Does |
|---|---|
| **24 h**, **7 d**, **30 d**, **90 d**, **1 year** | The time range of the strip and the list; **24 h** unless chosen |
| The search | One field for who, with what, from where; each choice is a chip in the field, one per kind, and narrows the list and the strip together |
| **Filters** | **From** and **To** (a range of your own), **Action** (a type or a prefix such as `token.*`), **Category**, **Repository**, **Resource kind**, **Resource ID**, **Outcome**; each set filter stands as a chip |
| **Show times in UTC** | Switches the time zone of the moments |
| **Export CSV**, **Export JSON Lines** | Downloads the current search and filters, oldest first, for at most 400 days; each export is itself recorded as `audit.exported` |

What the search takes:

| Typed | Offers |
|---|---|
| Part of a name, `sam` | People with their picture and username, service accounts, tokens of that owner, and **Actor with exactly this name** (a CI identity such as `ci:gitlab/platform-release`, or a person since deleted) |
| A token's description or the start of its value | The personal and service-account tokens that match, with their hint, owner and state |
| `10.40.0.12`, `2001:db8::7` | **IP address**: the events from that address |
| `10.40.0.0/24`, `2001:db8::/48` | **Every address of this network** |
| An ID (`0192f0c4-…`) | The token or the actor with that ID |

The strip above the list counts the events of the search and the filters in each part of the range. A part is an hour for 24 h, six
hours for 7 d, a day for 30 d, three days for 90 d and a week for a year. The deeper the shade, the more events; the legend gives the counts of each
shade, an empty cell has none, and pointing at a cell gives its time and count. A steady user shows an even row, a burst one dark cell.
A download counts one event per file. Over a long range without a search the count may take too long; the strip then says so: search
for someone or choose a shorter range.

Reading the log is recorded too: `audit.read` names the reader and the search, once per reader and search in 15 minutes. Every event
type with its details: [Audit events](../reference/audit-events.md).

The event of a changed remote repository names the old and the new server, not the path of the address.

## One act, one row

Quader records every file it stores, serves or removes as an event of its own, but the log groups one caller's act into one row:

| Row | Joins |
|---|---|
| **Pushed**, **Published**, **Uploaded**, **Deleted** | The files and the version of one push, publish or delete of one image or package; a package deleted with all its versions is one row |
| A download (with `audit.record_downloads: true`) | The files one caller (same account, token and address) fetched of one image or version, each at most a minute after the last; **Time** says how long it went on. An upload by checksum is also a download of the file its bytes came from |
| **Writes allowed** | The permission checks behind a push or a delete; filter by the category **authz** to see them alone |

The chevron opens a row with its first ten files; **All … items** shows every event of the row, and the exports then hold exactly those.
A refused download is always a row of its own. The exports and `GET /api/v1/audit/events` hold one event per file, version and check;
the rows are `GET /api/v1/audit/rows`.

One save that changes very many claimed names of a repository is recorded in several events of the same moment, a row each; **Details**
gives each its place in `part` and `parts`.

## What is recorded and for how long

```yaml
audit:
  retention_days: 365              # default; 0 keeps every event
  record_downloads: false          # default; true: every file served
  record_anonymous_denials: false  # default
  log_line_max_bytes: 64KiB        # default; at least 32KiB
authz:
  audit:
    reads: denied                  # default: none | denied | all
```

Repeated denials and rejected tokens fold into one event with a count per dedup window. The daily task `audit-retention` and
`quader migrate` drop expired events. The keys: [`audit`](../reference/configuration.md#audit), [`authz`](../reference/configuration.md#authz).

> [!WARNING]
> The log is not tamper-evident: the database owner can change it, and a replica killed without a shutdown loses the events in its
> buffer. [Ship the events](#ship-the-events-to-another-store) to a store outside Quader's control for a copy nobody here can change.

## Ship the events to another store

Quader also writes every event to its log, as a JSON line with `"log":"audit"` ([Monitor](monitor.md#logs)). Collect these lines with your
log pipeline. Set `audit.log_line_max_bytes` below the longest line the pipeline takes.

An event that needs a longer line is written as several lines. Each has all fields of the event and a part of `details`:

| Field | Meaning |
|---|---|
| `id` | The event; the same in all its lines |
| `details_part` | The number of this line, from 1; absent when the event is one line |
| `details_parts` | How many lines the event has; fewer in your store means one is missing |

A line of a long event need not fit the schema of its type. A required member can stand in another line. A value too long for any line
is an object with `bytes` and `sha256`.

- **Key of a record:** `id` together with `details_part`. With `id` alone, a store keeps only one of the lines.
- **Counting events:** count the lines without `details_part` or with `details_part` 1.
- **All details:** join the parts in order; a list goes on in the next part.
- **A value with `bytes` and `sha256`:** the whole value is in the audit log.
