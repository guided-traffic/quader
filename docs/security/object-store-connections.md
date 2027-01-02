# Several object-store connections: who can read, change or delete a copy, and what Quader believes about one

Status: built ([storage.md](../spec/storage.md) R-STOR-050 to R-STOR-063, R-STOR-026, R-STOR-027,
R-STOR-035; [ha-and-helm.md](../spec/ha-and-helm.md) R-HA-072; [backup-and-restore.md](../spec/backup-and-restore.md) R-BAK-030;
[ADR-239](../decisions.md#adr-239--several-object-store-connections-every-blob-on-every-connection-a-row-per-copy-one-reconciliation-and-a-scrub-per-copy)):
the connections, their copies, the commit and the reads over them, the marker and the start check per connection, the
reconciliation that copies every blob to every connection, fills a new one and drains an old one, the scrub with its repair and the
operator check per connection, sessions on their connection, collection per copy and the orphan sweep per connection, the backup and the
restore per connection and the journal per connection, and the connections' read-only API, shown on the page Settings ›
Storage (R-STOR-061, R-STOR-028, R-UI-262; [storage.md](../spec/storage.md#several-object-store-connections), the status there). What
[privilege-footprint.md](privilege-footprint.md) and
[transport-encryption.md](transport-encryption.md) say of the object store holds for each connection.

The perspective of this page is the stored content once it lies on several object stores: which parties can read it, change it or delete
it at each store, what Quader believes about a copy (the rows of R-STOR-052) and on what evidence, and what one store's failure, slowness
or takeover costs the others. The encryption of the stored content, a setting of each connection, has pages of its own
([stored-content-format.md](stored-content-format.md), [stored-content-keys.md](stored-content-keys.md),
[stored-content-visibility.md](stored-content-visibility.md)); without it, every party that can read a connection's bucket reads every blob.

## The parties

```
 replicas api, packages, worker            backup pod                restore Job
   one credential per connection             a read credential           a write credential
   (credentials_source of each element)      per connection (R-BAK-030)  per connection
        │  TLS, each connection's CA            │                           │
        ▼                                       ▼                           ▼
 ┌───────────────────────┐   ┌───────────────────────┐   ┌───────────────────────┐
 │ connection default    │   │ connection secondary  │   │ … up to eight         │
 │ provider A's bucket   │   │ provider B's bucket   │   │                       │
 │ sha256/  _uploads/    │   │ sha256/  _uploads/    │   │                       │
 │ _probe/  _journal/    │   │ _probe/  _journal/    │   │                       │
 │ _connection (marker)  │   │ _connection (marker)  │   │                       │
 └───────────────────────┘   └───────────────────────┘   └───────────────────────┘
        ▲                                       ▲
   provider A's operators and every            provider B's operators and every
   principal A's policies admit                principal B's policies admit
```

| Party | Holds | Can do to the content |
|---|---|---|
| A replica (`api`, `packages`, `worker`) | each configured connection's runtime credential (R-STOR-031, per connection) | read, write and delete every blob of every connection it has; it cannot destroy object versions where the credential lacks `s3:DeleteObjectVersion` ([ha-and-helm.md](../spec/ha-and-helm.md) R-HA-023, per connection) |
| The backup pod | a read credential per connection, or the connection's own with a workload identity (R-BAK-030) | read every blob; it writes no copy row and marks no copy |
| The restore Job | a write credential for the restoring installation's connections, and a journal reader per source connection | write the restored blobs into the first connection without drain, probe every connection, read the journal of every source connection |
| A provider's operators, and each principal its policies admit | the bucket | read every object; replace or delete one, which Quader sees only by a read (below) |
| A holder of the database | the rows of R-STOR-052 | say that a copy is present or verified when it is not; a drain then deletes beside it (H-1256) |

## What Quader believes about a copy, and on what evidence

| Belief | Evidence | Where |
|---|---|---|
| A copy exists (`present`) | the store's answer to the write that made it, a size from `HeadObject` after a multipart or a copy, or an object of a live blob the orphan sweep found on a connection without `drain: true` whose marker is absent or names this installation (adoption, Q-STOR-262) | R-STOR-052, R-STOR-026 |
| A copy is the blob (`verified_at`) | Quader hashed what it wrote, found it to be the upload, and the store refused a wrong payload checksum (the start check establishes whether it does, R-STOR-035), or a read to the end matched the digest | R-STOR-052, R-STOR-055, R-STOR-027 |
| A copy is damaged | only evidence about the object: "no such object", a wrong size, a read to its end with another digest; never a timeout or an open circuit | R-STOR-055, R-STOR-027 |
| A location belongs to this connection | the marker `_connection` names this installation and this id | R-STOR-051 |

- **A replaced object is found by a read.** Whoever can write a connection's bucket can replace an object; the next full read of that
  copy (a download, the scrub within `scrub_period`, a reconciliation stream) finds the digest wrong and marks the copy `corrupt`; the scrub
  rewrites it from another connection in the same run and reads the result back before the copy counts (Q-STOR-265), and the
  reconciliation repairs what the scrub could not. A ranged read serves whatever the bucket holds until then
  ([H-11](../spec/storage.md#h-11--object-store-principals-bypass-quaders-authorization-and-integrity-checks)), now on every connection.
- **A deleted object is found by a read** as well and restored from another connection; with versioning on a connection, also by
  `restore-versions` there ([ha-and-helm.md](../spec/ha-and-helm.md) R-HA-025).
- **What is not Quader's is left.** The orphan sweep deletes no object and aborts no unfinished upload outside the families of R-STOR-059,
  also in a bucket shared with other software; it counts and logs them (R-STOR-026).
- **The credential's way is encrypted too.** The STS a connection exchanges its token at (`sts_endpoint`) must be `https`, like the
  endpoint ([transport-encryption.md](transport-encryption.md)).
- **No guarantee rests on a conditional write** (R-STOR-035 A7): a store that ignores `If-None-Match` cannot be made to break the commit,
  the reconciliation or collection by it.
- **What was found is kept** (R-STOR-108 to R-STOR-110). Every copy found damaged is a finding with the reader that found it and the
  reason, resolved by what then happens to the copy (a repair, a copy found again, a deletion), never by a click; every outage a replica's
  circuit saw and every start check that failed is an interval with a short code; what the reads and writes absorbed is counted per hour.
  The record names connections, digests and sizes and holds no key, credential, signed link or text of the store; its gaps are H-2423 to
  H-2430 below.

## What one store's failure or takeover costs the others

| Event at one connection | Effect on the others and on clients |
|---|---|
| Outage (17.5 hours at the owner's provider in July 2026, per its status page, read by a research of 2026-11-22) | Uploads and reads go to the other connections; blobs only it holds answer `503`; its queue grows and is copied afterwards (R-STOR-036, R-STOR-056). A copy collection deletes meanwhile is recorded by its key and its delete sent once the connection answers again, by the run its circuit's close enqueues; a store that refuses the delete keeps the record, named in a warning per run; `forget-connection` lists the records of a connection given up for good ([Q-STOR-543](../spec/storage.md#q-stor-543--a-released-copy-is-recorded-and-its-delete-sent-when-its-connection-answers-again)) |
| Full, or over its provider's quota (MinIO `507 XMinioStorageFull`, Ceph RGW `403 QuotaExceeded`) | Uploads whose write goes to it answer `507 quota_exceeded` naming the connection and the store's code; the write does not move to another connection, and its circuit stays closed, so its reads, deletes and every other connection go on. A remote's miss passes to its client unstored, after the checks of an outage ([Q-REPO-15340](../spec/repositories-and-proxy.md#q-repo-15340--a-miss-a-full-object-store-does-not-take-reaches-its-client-whole)); a package list that is stored is served as stored, and what a list that could not be stored names is refused, never answered as missing ([Q-REPO-15560](../spec/repositories-and-proxy.md#q-repo-15560--what-a-document-the-object-store-did-not-take-names-is-refused-as-not-stored-and-its-addresses-are-recorded), R-STOR-036, [Q-STOR-562](../spec/storage.md#q-stor-562--a-full-store-answers-507-and-the-write-does-not-fall-over)). A replica that starts while its only connection is full stays not ready until there is room (R-STOR-035) |
| Slow answers within the timeouts | Reads wait up to `response_header_timeout` on it before they fall over (R-STOR-055); no other connection is affected |
| Its credential stolen | The thief reads every blob there, except on an encrypted connection, whose objects are useless without the key ring ([stored-content-keys.md](stored-content-keys.md)); writes and deletes there are found by reads and repaired from the others; at a provider whose credentials are project-wide, the thief may also reach other buckets of that project (H-1253) |
| Its bucket emptied by its provider or a lifecycle rule | Every copy there is found missing by reads and the scrub and rewritten from the others; the drain's check before a deletion keeps the last copy (R-STOR-056) |
| Its journal objects forged or deleted | The replay reads every connection that can be listed, applies the signed entry from any of them and reports a forged object with the connection that holds it; an entry only it holds and that cannot be listed is not replayed ([H-1284](backup-and-restore.md#h-1284--an-entry-only-a-connection-that-cannot-be-listed-holds-is-not-replayed)) ([ha-and-helm.md](../spec/ha-and-helm.md) R-HA-054, [H-553](../spec/backup-and-restore.md#h-553--a-journal-object-can-be-overwritten-with-the-runtime-credential)) |

## What this does not cover

- [H-11](../spec/storage.md#h-11--object-store-principals-bypass-quaders-authorization-and-integrity-checks): object-store principals
  bypass Quader's authorization and integrity checks; with several connections, at every connection's provider.
- [H-553](../spec/backup-and-restore.md#h-553--a-journal-object-can-be-overwritten-with-the-runtime-credential): a journal object can be
  overwritten or deleted with the runtime credential; with several connections, with any connection's. A journal object written under a key that
  the other connections lack is copied to them by the journal pass of the reconciliation (R-STOR-056), which checks no signature; the
  replay refuses the copy as it refuses the original.
- [H-591](upload-sessions.md#h-591--the-staging-object-is-copied-without-being-read-back): the staging object is copied without being
  read back; the scrub reads the copy within its first run (R-STOR-054).

### H-1251 · A new blob lies on one connection until the reconciliation copies it

Component: the commit (R-STOR-053) with the default `storage.replication.min_copies: 1`. Subject: every blob uploaded while another
connection is configured. The `201` comes when one connection holds the blob; the second copy follows within the minute normally and only
after the outage when the others are down. Lost data at that one provider inside that window (not an outage, which only delays, but a
loss) loses the blob; a remote repository's content is fetched again, a local upload is gone. Live in every installation with two or more
connections and the default; none of the recorded outages of the research of 2026-11-22 lost data. `min_copies: 2` closes it at the
price that an outage of all but one connection refuses uploads.

### H-1252 · A server-side copy or an adopted object counts as present before it is read

Component: the reconciliation's server-side copy within one endpoint (R-STOR-056), the finalize of an upload session (R-STOR-054) and the
orphan sweep's adoption (R-STOR-026). Subject: a blob none of whose copies Quader has hashed, or whose hashed copies cannot be read at the
moment. Its copies count for availability at once and are read by the next scrub run (hourly, unverified copies first). Until then a
whole read is still verified at its end; a range, a link and a whole read with `storage.download.verify` off are not, and serve what the
store holds: other bytes of a store whose copy operation failed silently, or an object someone else put under a content key. Where one
copy is verified, these reads take it first
([Q-STOR-15180](../spec/storage.md#q-stor-15180--a-read-quader-does-not-check-takes-a-verified-copy-first)). Live for every finished upload
session, and after a restore or a crash that leaves objects without rows, until the scrub or a whole download has read a copy. A drain never
deletes beside such a copy (Q-STOR-234).

### H-1253 · A connection's credential reaches more than its own bucket

Component: the runtime credential of each connection (R-STOR-031), and the providers' credential models. Subject: the other connections'
buckets and the backup target. Quader asks each connection's credential for its own bucket and prefix only; a provider whose credentials
reach every bucket of an account or project unless a bucket policy narrows them (the owner's provider documents exactly that, with
credentials groups and bucket policies to narrow them, research of 2026-11-22, not verified against the provider) gives a holder of one
connection's credential the other buckets of that project, the backup target included when it lies there. Live wherever two connections,
or a connection and the backup target, lie in one project of such a provider without bucket policies; the chart cannot see it. Mitigation
outside Quader: one credentials group per bucket with a bucket policy that admits only it, and the backup target in another project or
account.

### H-1255 · A store that applies a delete after acknowledging it is not proven harmless to a later write

Component: assumption A3 of R-STOR-035, per connection, for the deletes of collection and of the orphan sweep (R-STOR-057, R-STOR-026).
Subject: a blob deleted by collection, or an orphan deleted by the sweep, and uploaded again soon after. The software
behind the owner's provider documents that a delete whose copies cannot be removed within 30 seconds is queued and acknowledged (research
of 2026-11-22). If such a queued removal could reach an object written under the same key after the acknowledgement, a re-uploaded blob
would lose its object while its copy row says `present`. The consequence is bounded: the next read falls over and marks the copy
`missing`, and the reconciliation restores it from another connection; with one connection the blob is `missing` until it is uploaded
again. Not verified in either direction: the documentation names "latest wins" by completion time, and no check can prove it. Dormant until
a store is seen to do it; `delete_settle` (30 s by default) is the margin collection keeps before a digest can be written again.

### H-1256 · A drain trusts a copy that was verified within its period

Component: the drain of R-STOR-056. Subject: the last good copy of a blob. A drain deletes a copy beside a present copy on every other
connection, one of them verified within its connection's `scrub_period`, and confirms that copy's existence and size with `HeadObject` right
before. Bytes of the same length replaced at the survivor since its last verification (up to 30 days earlier) are not seen; the drain then
deletes the only good copy, and the blob is `corrupt` when it is next read. Live during a drain, and only together with a write into the
surviving bucket by another party or a silent corruption of the same length there. Reading the survivor whole before each deletion would
close it at the price of reading every blob once more per drain.

### H-1269 · A copy that read back whole may still be served stale by a store that applies overwrites late

Component: the scrub's repair (R-STOR-027, [Q-STOR-265](../spec/storage.md#q-stor-265--the-scrub-replaces-a-copy-it-found-damaged-in-the-same-run-and-reads-back-what-it-wrote-before-the-copy-counts)),
which overwrites a `corrupt` object with the blob's bytes and reads it back whole before the row says `present`, on a store that documents
eventual consistency for overwrites (Q-STOR-249; the owner's provider documents it, research of 2026-11-22, not verified). Subject: the
next reads of that copy. The read-back can be answered by a node that already holds the new bytes while another node still serves the old
ones; the row then says verified, and a later read may get the damaged bytes. A full read finds them, marks the copy `corrupt` again and the
scrub or the reconciliation repairs it again; a ranged read serves them (H-11). Live only on such a store, for the seconds to minutes the
store takes to apply an overwrite, and only after a damage that needed a repair; dormant on a store with strong consistency. No read of
Quader can prove the store has applied an overwrite everywhere.

### H-1260 · A store that applies an overwrite late can hide a second installation's marker

Component: the marker `_connection` (R-STOR-051), which the start check reads and, when it is absent, writes with a plain `PutObject`
([startcheck.go](../../internal/blob/startcheck.go), `checkMarker`); no conditional write guards it, because stores ignore or do not
offer `If-None-Match` reliably. Subject: the rule that a location belongs to one installation.

| Step | Installation A | Installation B |
|---|---|---|
| 1 | finds no marker, writes its own | finds no marker, writes its own |
| 2 | runs the probes (seconds) | runs the probes |
| 3 | reads the marker again (`confirmMarker`): B's, refuses the start | reads the marker again: its own, passes |

What is left: a store that applies an overwrite later than the probes take ([H-1269](#h-1269--a-copy-that-read-back-whole-may-still-be-served-stale-by-a-store-that-applies-overwrites-late)) can show A its own marker in step 3, so both pass;
then both write blobs below one prefix and the orphan sweep (R-STOR-026) of the one whose marker stands deletes the other's objects once
they are older than `storage.orphans.min_age`. Dormant: two installations on one bucket and prefix whose first starts overlap within
seconds, on such a store. The location rule of one installation (R-STOR-050 rule 4) does not see another installation's configuration.

### H-1265 · The orphan sweep can adopt an object that a store still lists after its delete

Component: the adoption of the orphan sweep (R-STOR-026, Q-STOR-262) on a connection without `drain: true`. Subject: the copy rows of a
blob that was collected and uploaded again while one of its connections was not written. A store that applies deletes late (the software
behind the owner's provider queues a delete it cannot finish within 30 s, research of 2026-11-22) can still list the old object of such a
blob on a connection that the new upload did not write; the sweep finds a live blob without a copy row there and adopts the object, which
then disappears. The copy row says `present` until the next read falls over and marks it `missing` (R-STOR-055) or the scrub reads it
(R-STOR-027); the reconciliation then writes it again from the copy the upload made. No content is lost and no wrong content is served
(a read of the vanished object falls over to the next copy before its first byte). Live with two or more connections at a provider that applies deletes late,
for a blob collected and uploaded again between two sweeps; dormant with one connection, where the new upload writes the same key on the
one connection. A `HeadObject` before each adoption would not close it: a store that lists a deleted object may answer for it as well.

### H-1257 · A holder of a connection's credential can keep replicas from starting through its marker

Component: the marker `_connection` (R-STOR-051). Subject: the availability of new replicas. Whoever can write a connection's prefix can
replace the marker with one that names another installation; every replica that starts afterwards refuses that connection as a
configuration error, and with the connection not draining it stops (R-STOR-060). Running replicas keep serving. Live for every holder of a
runtime credential of a connection; it adds nothing to what such a holder can do to the content itself, which is all of it. Repair: delete
the forged marker; the next start writes it again.


### H-2420 · The copies per blob on the storage page are up to an hour old

Component: the storage summary's copies per blob, sole copies, scrub coverage and damage (storage.md R-STOR-106, R-STOR-107). Subject: an
administrator's judgement whether the installation survives the loss of one connection. The figures come from the hourly snapshot, so a
connection that lost its copies, or a reconciliation that caught up, shows up to an hour late; the overview names the snapshot's time
(`figuresAt`), and its connection states and stored bytes are read at the request. Live on every installation; it misleads only in the
hour after a change. `POST /api/v1/system/tasks/storage-summary/run` counts at once.

### H-2421 · The target of the copies is one worker's configuration

Component: the target of R-STOR-106 (Q-STOR-500). Subject: the blobs counted below the target. The worker that computes the summary counts
its own connections without `drain`; during a rolling update that adds, drains or removes a connection, another worker may hold another
list, so two snapshots an hour apart can count against two targets and the figures of one hour can be counted against a list that no
longer holds. Live only during such a rollout; the next summary after it counts against the new list.

### H-2422 · A connection's capacity is the operator's statement

Component: `capacity` of a connection's element (storage.md R-STOR-050, R-STOR-106, Q-STOR-503) and the capacity guard of R-STOR-029.
Subject: what the storage page says of a store's room, and when uploads and new cache fills are refused. A store reports no capacity through
S3, so the guard measures the stored bytes against what the operator wrote; nothing checks the statement against the provider's quota or the
bucket's real limit. A statement too small refuses every client upload and every new cache fill from its refusal level although the store
has room (the error names the level and the figures, and an administrator raises the level in Settings › Storage or the statement in the
chart); one too large lets the store fill up before the guard warns, and then the store's own refusal is the answer (R-STOR-036, a full
store answers an upload `507` and passes a remote's miss to its client unstored, while the guard refuses it before the fetch).
The guard also counts every blob once while each connection holds every blob, so a connection whose provider counts
copies, versions or an encrypted connection's overhead fills earlier than the figure says. Live wherever `capacity` is set; dormant where
it is empty, which states none and guards nothing.

### H-2423 · A replica that dies loses up to a minute of counts

Component: the recorder of the history (R-STOR-110, Q-STOR-513, [recorder.go](../../internal/blob/history/recorder.go)). Subject: the hourly
counts of fall-overs, refused reads and uploads, failed copies and refusals of the stored format. A replica sums them in memory and writes
them once a minute and when it stops; a replica that is killed (OOM, a node lost) loses what it counted since its last write, and an
interval it opened stays open until the task `storage-history` ends it at the time the replica last saw it, at most ten minutes after the
registry stopped seeing the replica. The Prometheus counters of the same events are lost with the process too. Live for every replica that
ends without its stop; what it costs is a minute of a count on the storage page, never a finding, which the triggers write in the
transaction of the mark.

### H-2424 · An outage the breaker does not see is not recorded

Component: the transition hook of the circuit breaker (R-STOR-033, R-STOR-109). Subject: the intervals `unreachable`. An interval opens
only when a replica's circuit opens, after `circuit_breaker.failure_threshold` (5) consecutive failures; the SDK's own retries
(`retry.max_attempts`, 5) hide a short failure inside one call. A store that drops one request in ten, or fails for a few seconds while
little traffic runs, leaves no interval; the fall-overs and failed writes it causes are counted (R-STOR-110), and the request metrics show
it. Live for every installation; what it costs is an outage the page does not name, while every request it failed is counted.

### H-2425 · Server-side encryption is known per connection, not per object

Component: `capabilities.sseApplied` (R-STOR-032, Q-STOR-519). Subject: what the storage page can say about the store's encryption of the
objects already written. The start check reads the encryption the store applied to its probe object, which is what it applies to today's
writes; objects written before a change of `sse_mode` or of the bucket's default keep the encryption they were written with, and nothing
records it per object. A connection that switched from `none` to `kms` shows `aws:kms` while older objects may be unencrypted at the store.
Live after every change of a connection's server-side encryption or of its bucket's default; dormant on a connection that never changed
it. Quader's own encryption (R-STOR-075) is not affected: switching it on is a new connection.

### H-2426 · Intervals are per replica

Component: `storage_events` (R-STOR-109). Subject: whether a connection was cut off for the installation or for one replica. Each replica
records its own intervals; the page counts the replicas recorded, not the replicas configured at the time, so an interval on two of three
replicas reads as two replicas, and a replica that never served a request to the connection while it was down records nothing (its circuit
never opened). Live with several replicas; dormant with one.

### H-2427 · The conformance check records nothing

Component: `quader admin storage check` (R-STOR-035). Subject: the history of the start checks. The command opens no database by its own
rule, so a failure it finds is printed and not recorded; only the start checks of the replicas are (R-STOR-109). Live whenever an operator
runs the command against a store that fails it; what it costs is a failure the page does not show, which the operator saw on the terminal.

### H-2428 · Findings beyond the daily cap are counted, not listed

Component: the trigger of `blob_copies` (R-STOR-108, Q-STOR-516). Subject: the list of damaged copies. Beyond 1,000 findings of a
connection in one UTC day the trigger adds to `findings_unlisted` with the bytes and the reason, without the digest; a bucket emptied or a
storage key destroyed on a large connection lists the first thousand copies of the day and counts the rest. The copies themselves stay
marked, the list of damaged blobs (R-STOR-027) and the recheck still find each one, and the repairs run on all of them. Live only on a day a
connection loses more than a thousand copies; dormant otherwise.

### H-2429 · The items of a finding are read when the page asks

Component: the findings as the API names their items (R-STOR-108). Subject: which artifact a damaged copy
belonged to. A finding stores the digest, not the item; the items that reference the digest are read at request time, so an item deleted
since is not named, and an item stored since under the same content is named although it did not exist when the copy was found. Live for
every finding older than the last change of its items; what it costs is a name, never a digest.

### H-2430 · A restore keeps the history but not the copies' states

Component: the export classes of the history (R-STOR-047, Q-STOR-515) and the task's safety net (Q-STOR-518). Subject: findings that were
open at the backup. The history is restored with its open findings, while the copy rows are not (they are transient); the restored
installation writes its own copies, and the copies it writes as `missing` open findings of their own. Until the task `storage-history` runs
(within an hour), a restored open finding whose copy no longer exists reads as open on the page; the task resolves it as `reconciled`.
Live for an hour after every restore of a backup that held open findings.

### H-2433 · The worst problem is one of several equal ones

Component: the overview's problems of a period (R-STOR-107, R-STOR-111). Subject: the one line the tile Problems shows. The worst problem is
chosen by tone, then by its length, then by its bytes, then the newer; an error of a minute outranks a warning of a day, and of two equal
ones the older is not named. The list of the section Problems names every one; the tile is a pointer to it, not a summary of all. Live
whenever a period holds several problems.

### H-2434 · The security administrator reads the item paths of findings

Component: `GET /api/v1/storage/findings` (R-STOR-111) under `settings:read`. Subject: the projects, repositories and paths of items whose
blob was damaged. Every holder of `settings:read` (administrator, security administrator, auditor) reads the first three items of each
finding, as the damaged blobs' list already names its items to them (storage.md Q-STOR-267); the security administrator holds
`settings:read` without `content:metadata-read`, so the page names to that role paths of repositories it could not browse. It is a recorded
choice, not an accident: an operator who repairs storage needs to know what a damaged blob was. Live on every installation that binds the
role `security-admin`.

### H-2435 · A problem read during an outage shows it ongoing until a replica ends it

Component: the derivation of the problems at read time (Q-STOR-525) from the intervals the replicas write (R-STOR-109). Subject: the end of
an outage. An interval ends 60 s after the connection is reachable again on its replica (Q-STOR-514), and a replica that died leaves its
interval open until the task `storage-history` ends it at the time it last saw it (within ten minutes plus an hour); meanwhile the list says
**Ongoing** and the overview `ongoing`. It never shows an outage ended that lasts. Live for each outage until its replicas end it.

### H-2436 · An acknowledgement's note is an administrator's free text

Component: `POST /api/v1/storage/findings/{id}/acknowledge` (R-STOR-111) and the page's list of findings. Subject: the note, at most 500
characters. An administrator writes it; every internal holder of `settings:read` reads it
([Q-API-15270](../spec/api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only)), and the
audit event keeps it for who holds `audit:read`. Quader shows it as text (no markup, no link is followed), never runs it; what it says is
the writer's. Whoever writes it should write nothing an auditor may not read.
Live once a finding is acknowledged with a note.

### H-2437 · A year of the history is read, in the worst case, from tens of thousands of rows

Component: the reads of R-STOR-111 for the period `1y`. Subject: the cost of a read of the page's year. The counts and the findings are folded
by PostgreSQL per cell and per day, but they are read from their rows: in the worst case 8 connections × 7 kinds × 8,760 hours of counts,
and the intervals as rows (at most 100 per connection, replica and day, Q-STOR-516) [estimate, not measured]. The page reads the period only
when it is chosen and every 30 s while it is seen; an installation with a year of outages every few minutes pays seconds per read. Dormant on
an installation whose history is a handful of rows a day; live only after months of constant failures.
