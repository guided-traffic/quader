# The handover per blob to a Bastion

On a miss a Bastion may read a file from the object store itself: the main installation answers the forward with a signed link, and for an
encrypted copy with that file's data key. The requirements are
[R-BAS-070 to R-BAS-079](../spec/bastion.md#the-handover-per-blob) and R-STOR-095 and R-STOR-096 of [storage.md](../spec/storage.md), the
decision is
[ADR-250](../decisions.md#adr-250--the-handover-per-blob-to-a-bastion-a-link-and-the-data-key-of-one-released-blob-in-the-answer-to-its-forward),
the security view [security/bastion-handover.md](../security/bastion-handover.md), the manual's page
[Direct reads from the object store](../manual/bastion/direct-reads.md).

## What has to be in your head first

- **A handover is another answer to a forward.** The Bastion offers on a miss (`Quader-Bastion-Handover: accept; max-size=<n>`). The main
  installation decides the forward as the caller's own request, up to the point where `edge.ServeItem` would open the object. There, behind
  `Admit`, `ServeOptions.Handover` answers either "stream" or a handover.
- **The answer is the file's own `200` without its bytes.** Status, the file's headers through the format's own writers, `Content-Length: 0`,
  the class `handover` and the value in a marking header. The Bastion's client strips every `Quader-Bastion-*` header before the engine sees an
  answer, so the value cannot reach a caller by a defect of the engine.
- **The Bastion's fill has a second source.** The direct read writes into the same spool, behind the same withheld tail, with the same
  followers and the same commit as a fill from the main installation.
- **Nothing is per format.** The main installation hands over any stored artifact through one serve point; the Bastion reads artifacts without
  knowing a format.
- **A data key leaves only for an encrypted copy, and only after its trace is written.** A plain copy is handed before an encrypted one; the
  transactional event `bastion.data_key.handed` is committed before the answer, and a failed insert streams.
- **A Bastion offers only while its handshake says `handover: true`**, which the main installation says once an administrator has switched the
  registration's handover on.

## Where each part lives

| Part | Files |
|---|---|
| The wire: the offer, the value, its checks (R-BAS-073), the class `handover` | [iface/handover.go](../../internal/bastion/iface/handover.go); the redaction of the header in [redact.go](../../internal/observability/redact.go) |
| The main installation: the switch, its snapshot, its events and replay | [bastionmain/handover.go](../../internal/bastionmain/handover.go), [registrations.go](../../internal/bastionmain/registrations.go), [recognize.go](../../internal/bastionmain/recognize.go), [absence.go](../../internal/bastionmain/absence.go) |
| The main installation: the decision, the link, the data key and its trace | [downloadlinks/handover.go](../../internal/downloadlinks/handover.go), [links.go](../../internal/downloadlinks/links.go), `CopyDataKey` of [blob/datakey.go](../../internal/blob/datakey.go) (Q-STOR-470), [events_bastion_datakey.go](../../internal/audit/events_bastion_datakey.go) |
| The main installation: the answer | [edge/content.go](../../internal/api/edge/content.go), [formathost/download_links.go](../../internal/formathost/download_links.go), [rawfiles/handler.go](../../internal/api/rawfiles/handler.go), [bastionmark/mark.go](../../internal/api/bastionmark/mark.go) |
| The Bastion: the link client and the two readers | [handover/client.go](../../internal/bastion/handover/client.go), [read.go](../../internal/bastion/handover/read.go) |
| The Bastion: the offer, the fallback, the continuation, the mark, the cooldown | [engine/handover.go](../../internal/bastion/engine/handover.go), [engine/fill.go](../../internal/bastion/engine/fill.go), `takeHandover` of [mainclient/client.go](../../internal/bastion/mainclient/client.go) |
| The screens | the switch **Direct reads from the object store** in [bastion-handover.ts](../../web/src/app/features/bastions/bastion-handover.ts), the test link in [download-links-section.ts](../../web/src/app/features/settings/storage/download-links-section.ts) |
| The doubles of the tests | [maintest](../../internal/bastion/maintest/maintest.go) (`SetHandover`, `HandOver`, `Forwarded.Offer`) and its [store](../../internal/bastion/maintest/store.go) |

## The decision, step by step (R-STOR-095)

| Steps | Where | Reads |
|---|---|---|
| 1 the offer and the switch | `downloadlinks/handover.go` | `bastionmain.RecognitionFrom`, the request's header, the registrations' snapshot |
| 2 an artifact | `formathost` (`rq.Route.Kind == formats.Download`, not `systemRead`) and `rawfiles` set `ServeOptions.Handover` only there | the route |
| 3 content and gates | `ingest.go`, after `serveChecks`, as for links | the item row and the gates' outcome |
| 4 conditionals and ranges, 6 `Admit` | `edge.ServeItem`, as today | the request, the row, the charge |
| 5 size, 7 copy | `downloadlinks/handover.go` | the row's size, the links' snapshot, `blob.Store.Servable`, each connection's handover state |
| 8 data key, 10 trace | `downloadlinks/handover.go` | `blob.Store.CopyDataKey`, the audit store |
| 9 credential and signature | `downloadlinks`, shared with the links | the connection's credential, `Presign` with its options |
| 11 issue | `edge.ServeItem` (the `200` without a body), `formathost` and `rawfiles` (`Served`, `AddCached`), `bastionmark` (class, header) | |

## What to know before you change it

**On the wire**

- The offer's rule is strict (one spelling, one value); anything else is no offer. `Handover.Set` refuses what the Bastion would refuse on the
  value's form, and a refusal streams the download.
- A `Handover` and a `HandoverKey` print, log and marshal without the link and the key. The link client keeps its own errors free of the link.
- A key enters through `iface.NewHandoverKey(raw)`, which copies it: clear `raw`.

**At the main installation**

- The offer is read only from a forwarded `GET`. The header is taken out of every request, so an offer on a `HEAD` or an interface call is no
  offer.
- An answer to an offer can still be the bytes, or Quader's own `304`, `206`, `412`, `429` or refusal: only the class `handover` is a handover.
- The download is counted and its size charged when the main installation answers; a fallback forward is counted again (H-1342).
- The plain copies come first, the first encrypted one after them (Q-STOR-341). The value is encoded, the key destroyed, the trace committed,
  and only then the value is noted for the marking (Q-STOR-472).
- A storage key the replica does not hold (`unknown_key`) or a destroyed one (`destroyed_key`) streams the download with the reason `key` and
  writes no trace.
- An encrypted copy costs two statements, `GetLiveItem` and `InsertAuditEvents`; a plain one costs one.
- The dry run of `quader admin storage keys destroy` counts the files whose data key was handed to a Bastion from the events
  `bastion.data_key.handed` (Q-STOR-475).

**At the Bastion**

- It offers on its forwards of a miss and on its own conditional `GET`. It does not offer on a `HEAD`, a probe, a core route of `/v2/`, a
  follower's conditional request, a continuation or the forward that replaces a failed handover, nor for a caller whose uncached hour or day
  has no room. `max-size` is the smaller of `max_object_bytes` and the spool's room at that moment.
- The link's host is checked against the hosts of `server.base_url`, `bastion.main.url` and `bastion.main.packages_url` **by name, whatever the
  port**: a connection's public address on the same host name as the main installation is refused, and every handover falls back.
- A continuation is the caller's forward with `Range: bytes=<n>-`, `If-Range: <the ETag>` and no offer; it accepts only a `206` with the
  matching `Content-Range` and the same `ETag`.
- A value the Bastion refuses starts the cooldown
  ([Q-BAS-293](../spec/bastion.md#q-bas-293--a-value-the-bastion-refuses-starts-the-cooldown)). A body under another key fails at its first
  segment and falls back without the cooldown, so the trace also names keys whose reads fell back.
- The key is destroyed at every end of a read (`Client.KeysHeld` is 0 whenever no encrypted read runs).
- A fallback's reason is in the log line "a handover is replaced by the forward without the offer"; the store's codes are in
  `quader_outbound_requests_total{kind="bastion_handover"}`; the alert is `QuaderBastionHandoverFailing`.

**On the screens**

- An encrypted connection is judged by its `handoverUsable` and `handoverReasons` like a plain one
  ([Q-BAS-300](../spec/bastion.md#q-bas-300--with-the-data-keys-handed-the-cards-sentence-names-the-key-and-an-encrypted-connection-is-judged-as-a-plain-one)),
  and its field in the storage settings says how a Bastion reads it
  ([Q-UI-990](../spec/api-and-ui.md#q-ui-990--with-the-data-keys-handed-an-encrypted-connections-field-says-how-a-bastion-reads-it-and-why-it-cannot)).

## Tests and what they cost

By the rule "Tests stay runnable" of the repository's working rules: every behaviour once, at the cheapest tier; nothing per format; bytes to
kilobytes.

| Tier | What | Time | Data |
|---|---|---|---|
| Unit | the value, the offer, the class, the interface's file, the key rendered nowhere, the copies of `S` and of the connection pattern (`internal/bastion/iface`); the redaction (`internal/observability`); the client and the fake at version 6 (`internal/bastion/mainclient`) | **measured** 0.08 s under the race detector with atomic coverage (iface 0.01 s, observability 0.01 s, mainclient 0.06 s) | values of hundreds of bytes; one link of 6 KiB for the bound of 8 KiB |
| Unit | the conditions of R-STOR-095 one by one in one table, the plain copy first and an encrypted one streamed, what is counted and charged, the `200` without a body, the marking only on an offer, the offer read by the recognition and the header removed, the switch's operations, snapshot, events and replay handler, the handshake's member | **measured** 0.90 s under the race detector with atomic coverage: `TestR_STOR_095_TheConditionsOfAHandover` 0.15 s (28 cases), `TestR_BAS_071_TheOperationsOfTheSwitchAndTheHandshake` 0.74 s (six servers of the API document), `TestR_BAS_073_OnlyARecognizedForwardThatOfferedGetsAHandover` 0.01 s, the seven others under 0.01 s each | the in-memory store, objects of 21 to 64 bytes |
| Integration, area `bastionreg` | `TestR_BAS_071_TheSwitchIsPerRegistration`: the `PATCH` with `endpoints:write` and an auditor's `403`, the revision, both events and the journal row, the nulls, the snapshot following the change area, the replay against PostgreSQL | **measured** 0.95 s | one registration |
| Integration, area `querybudget` | a handed-over OCI blob of a recognized forward costs one statement, `GetLiveItem` (R-ARCH-027), beside the link's case | **measured** 11.48 s (a replica of its own, 30 downloads and the window's pauses), the link's case beside it 11.29 s | a blob of 48 bytes |
| Unit | the link client's rules, the plain and the encrypted read with the withheld tail and a follower, the fallback, the continuation, the mark, the cooldown, the data key destroyed and written nowhere, a withdrawal during a read | **measured** 0.70 s of tests under the race detector with atomic coverage (`internal/bastion/handover` 0.17 s, `internal/bastion/engine` 0.51 s, `internal/bastion/mainclient` 0.01 s), and one test binary more (`internal/bastion/handover`, 1.9 s from start to end) | objects of 1 to 192 KiB made in memory, the encrypted ones with the format's writer; at most four of 192 KiB per test |
| Chart | the alert's promtool case, firing and silent; the alert in the list | **measured**: two promtool groups of 60 samples and one name in a list, under 0.1 s of the chart test's 138 s | none |
| Unit | the data key from `CopyDataKey`, the trace before the answer, a failed insert streams, the key destroyed on every path, every condition once more on an encrypted connection, the kind `link_and_key` | **measured** 0.65 s under the race detector with atomic coverage: `TestR_STOR_096_ThePlainCopyFirstAndTheTraceOfAKey` 0.15 s (eleven cases), `TestR_STOR_095_TheConditionsOfAHandover` 0.46 s (46 cases, 18 of them on an encrypted connection), `TestR_STOR_095_WhatAHandoverCounts` 0.02 s, `TestR_STOR_083_CopyDataKeyOpensTheRecordOfTheCopy` 0.02 s | the in-memory store with plain and encrypted connections, objects of 24 to 1,200 bytes |
| Vitest | the card's switch and reasons: off for a new registration, on with a reason and an encrypted connection's line, every clause, the `412` and a refusal, the reader's sentence, no read without `settings:read`, a read that fails (`bastions.spec.ts`, ten cases); an encrypted connection's field, test link and save, the test link's sentence, the fragment `details` (`storage-settings.spec.ts`, three cases) | **measured** 0.76 s of tests (0.65 s and 0.11 s), in the two spec files that ran before | the in-memory fakes |
| Vitest, the card's tables (Q-UI-959, Q-UI-960) | the contacts' three columns, the facts under a replica's name, a relative time with its date as the title, a URL kept whole where it may break; a token's hint and creation under its description; `breakParts` of a URL and an IPv6 address; the reader's sentence (`bastions.spec.ts`: one case more, four changed) | under 0.05 s more | the in-memory fakes |
| Renders, the job `ui-layout` | `admin-bastions` with the walk `bastionsHandover` (as the stack answers, the switch off and on, the reasons) and `admin-bastions-read` as the auditor, answered in the browser, one card with a pod name of 63 characters, an IPv6 address, a base URL of 51 characters and a token that expires in 20 days, one with short values; the state `encrypted-test` of `admin-settings-storage` | 24 shots more (12 of the admin's Bastions screen, 6 of the auditor's, 6 of the storage settings), about 9 s at the measured 0.378 s a shot | answers in the browser, no seed |
| Vitest, unit, integration, renders | the card's lines of an encrypted connection by its handover reasons (`bastions.spec.ts`, one case rewritten, three changed); the encrypted field's texts and its Bastion reasons (`storage-settings.spec.ts`, one case rewritten, two changed); a destroyed storage key streams with the reason `key` (`internal/downloadlinks`, one case); the destruction's dry run counts the traces of its connection (area `blob`, three inserts in an existing case); the screen `admin-audit-data-keys` (the list, answered in the browser) and an encrypted connection more in the states `reasons` and `several` | Vitest within the spec files' 0.76 s; the unit case under 0.01 s; the integration inserts under 0.05 s; 6 shots more (the list, 3 widths, 2 schemes), about 2.3 s at 0.378 s a shot | in-memory fakes, objects of 408 bytes, three audit rows |
| Integration, area `bastion` | `TestR_BAS_070_ALargeFileIsReadFromTheObjectStore`, the two sides joined: the handover on through the API and `minSize` 0, a cold `GET` of a file of 64 KiB below `/files/` through the Bastion (its bytes and headers, the main installation's class `handover` with no body, its line `delivery: handover`, its metric, the Bastion's `read` and request line, one download counted), the hit (no request, reported once), an npm tarball of a partial reader kept with its package, a read of 160 KiB cut after 96 KiB and continued with `Range` and `If-Range` at the real serve point (`206`, no second download), a refused link's fallback (counted again, H-1342), an ordinary request with the offer, the switch off (the main installation streams an offered forward, the handshake tells the Bastion, the read comes as bytes), no usable link in either side's log | **measured** 8.1 s, of which about 3 s are the world's start and 2.7 s waits for the Bastion's report and its handshake | files of 64 KiB (one blob at two paths, one more), one of 160 KiB, an npm tarball of a few hundred bytes |
| Integration, area `bastion` | `TestR_BAS_070_AnEncryptedFileIsReadFromTheObjectStoreWithItsDataKey`, the same case with an encrypted connection: the caller gets the plaintext, the main installation sent no body, counted `link_and_key` and wrote the trace with its members and without the key or the link, the store sent the stored size, the Bastion read and holds no key; a body under another key falls back without the cooldown and its key's trace stands; no log line of either side holds the key or a usable link | **measured** 3.0 s, of which about 2.5 s are the world's start | two files of 65 KiB (one segment and 1 KiB) |
| Unit and Vitest — the reads per connection | each connection's last read and last failure in the replica's status (interface version 22) and the card's line per connection: the engine's account (`TestR_BAS_075_TheReplicaKeepsEachConnectionsLastHandover`), the account itself, the wire, the status, the API document; the card's states working, failing and not read yet, every outcome's sentence, the reader without `settings:read`, the head's warning (`bastions.spec.ts`: three cases more, three changed) | **measured** under the race detector 0.07 s for the engine's case, under 0.01 s for each of the four others; Vitest within the spec file's 10.6 s | blobs of 8 to 192 KiB in memory; fixtures |
| Renders — the reads per connection | `admin-bastions-reads`: three connections, working, failing with the store's 403, not read yet, in English and German | 6 shots more per language (3 widths, 2 schemes), about 2.3 s at 0.378 s a shot | answers in the browser |
| Measurement, once (not a test), 2026-11-23 | the statements of a handover of an encrypted copy, with the area `querybudget`'s harness and a replica whose one connection was encrypted: 2, `GetLiveItem` and `InsertAuditEvents` (30 downloads in the window, 32 traces) | 4.5 s once | one blob of 66 bytes |
| Measurement, once (not a test), 2026-11-23 | a blob of 300 MiB below `/files/` read through a Bastion with a plain HTTP client, with the handover on and then, at another path of the same blob, with it off, against the stack's SeaweedFS through the relay of the joined case; the numbers below | 37 s once | one blob of 300 MiB, on the development machine only |

**The measurement** (2026-11-23, once, not a test): a blob of 300 MiB (314,572,800 bytes) read through a Bastion (volume cache) by a plain HTTP
client, the main installation the suite's web role behind its TLS front, the store the stack's SeaweedFS through the relay that stands for
its public address; an Apple M1 Ultra with 20 cores and 128 GiB under a load average of 30 to 32.

| Read | Time | Bytes the main installation sent | Bytes the store sent through the public address |
|---|---|---|---|
| Handover on (cold) | 7.1 s | 0 | 314,572,800 |
| Handover off (cold, the same blob at another path, read second) | 18.3 s | 314,572,800 | 0 (the main installation reads its store directly) |

The main installation sent no byte of the file with the handover on. The times are one run each under that load and say only that the direct
read was not slower here; the off read came second, with the store's copy warm. A change of
the serve point is shared code and starts the npm leg, which gains nothing, since no end-to-end case is added. With 25 formats the cost is the
same.

## Not verified

- Anything against an object store of a provider. The integration case uses the stack's SeaweedFS over `https` (the suite's main
  installation reads `QUADER_TEST_S3_ENDPOINT`, `https://127.0.0.1:18333` in [up.sh](../../test/integration/up.sh)). *Verified on
  2026-11-23:* the suite's Bastion process reads a link the stack signed with the stack's CA in `bastion.main.ca_file`, bundled with the
  main installation's certificate, and nothing else; a relay that keeps the link's `Host` passes the signature (the joined case's
  public address).
- A public address that the main installation leaves unset in a deployment where the connection's endpoint and the Bastion's
  `bastion.main.url` share a host name: the link then names that host and the Bastion refuses it ([Q-BAS-281](../spec/bastion.md#q-bas-281--the-wires-checks-are-narrower-than-the-list-of-r-bas-073)); the
  stack has exactly that (`127.0.0.1` for both), which is why the joined case names the store `localhost`.
- How large a response header the main installation's ingress lets through. The handover's header is about 3 KiB with a link of temporary
  credentials (an estimate); the bound of HAProxy's buffer for a header block (`tune.bufsize`) was not checked.
- The throughput of the Bastion's decryption on its hardware; the format's reader was not measured (encryption's page says the same of the
  main installation).
- Whether every store answers a signed `GET` without overrides with `Content-Length` equal to the stored size; the link check's first part
  shows it per connection at start.
- A destroyed storage key meets the handover only through the holder's answer `blobcrypt.ErrDestroyedKey`, tested at the unit
  tier with a holder of the test; no case destroys a connection's keys under a running main installation that hands over, since only a
  retired connection, which no replica configures, can be destroyed (R-STOR-098). A format's route handed over with a key to a real Bastion: the integration case reads below
  `/files/`; the unit table runs `itemStore`'s serve point with an encrypted connection, and the one-time measurement handed an OCI blob of
  an encrypted connection, with its key, to a forward the test sent itself.
