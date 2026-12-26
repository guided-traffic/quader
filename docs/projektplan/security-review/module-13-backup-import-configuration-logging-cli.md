# Security review · module 13: Backup, import, configuration, logging, CLI

Part of the [security review report](../SECURITY_REPORT.md): what 3 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope:
`internal/{backup,journal,importer,maintenance,sysstate,support,config,secrets,app,observability,audit,errs,panics,tfprovider}`,
`cmd/{quader,quader-docs,terraform-provider-quader}`, of `internal/api/v1`: `backups_api.go`, `system_support_bundles_api.go`,
`system_log_levels_api.go`; `docs/security/{backup-and-restore,import,audit,data-and-secret-flow,settings}.md`.
Focus: the backup format (age recipients and whether a post-quantum recipient is used, passphrase mode, authenticity of a
backup, a writer to the target forging rows or paths at restore, bombs, secrets in clear); the importer (source URL and
credentials, trust in imported metadata); journal shipping (integrity, replay); support bundles (contents, redaction, who
downloads); configuration (inline secrets, file modes, insecure defaults, default passwords or keys, `allow_insecure` switches,
fail-open defaults); logs, audit rows and traces holding credentials, cookies, link tokens or upstream URLs with a password; log
injection; errors rendered to clients; audit completeness and tamper resistance; CLI commands taking or printing secrets; the
Terraform provider (sensitive attributes, token in state, TLS switches).

## Findings

1 High · 10 Low · 2 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-002](#sr-002) | High | Confirmed | Backup manifests, table files and blob lists carry no signature (documented as H-46) |
| [SR-157](#sr-157) | Low | Confirmed | The audit log copy and the request log are INFO records that log.level warn or error silences |
| [SR-158](#sr-158) | Low | Confirmed | A restore sends requests signed with its blob-store or journal credential to the endpoint the manifest names |
| [SR-159](#sr-159) | Low | Confirmed | A restore decompresses table files from the backup target without a bound on the decompressed size |
| [SR-160](#sr-160) | Low | Confirmed | CLI reports print strings of a source registry and of backup manifests to the terminal with control characters |
| [SR-161](#sr-161) | Low | Confirmed | Backup encryption accepts only classical X25519 age recipients although the linked age release has a hybrid one |
| [SR-162](#sr-162) | Low | Confirmed | Retention takes a backup directory's ID as its age, so manifests with IDs in the future evict the genuine backups |
| [SR-163](#sr-163) | Low | Confirmed | The NuGet and Ansible importers publish an archive without comparing its own name and version with the listing |
| [SR-164](#sr-164) | Low | Confirmed | A create run inherits the pool object names of the newest manifest in the target without checking who wrote it |
| [SR-165](#sr-165) | Low | Confirmed | The copy's existence check takes any pool object of the listed size for the blob |
| [SR-166](#sr-166) | Low | Confirmed | A create run reads the target marker and the previous manifest without a size bound |
| [SR-290](#sr-290) | Info | Suspicion | ScrubJSON skips a stored document without a trigger substring that Scrub itself would still redact |
| [SR-291](#sr-291) | Info | Confirmed | The Ansible importer writes the source's version string unescaped into a multipart part header |

<a id="sr-002"></a>

### SR-002: Backup manifests, table files and blob lists carry no signature (documented as H-46)

- **Severity / CWE:** High / CWE-345
- **Status:** Confirmed (no signature or keyed check exists on any read path of a manifest; nothing was run).
  Documented as H-46; rounds 1 and 2 listed it in the gap table only, the brief asks a finding for a High gap.
- **Fixed:** 2026-12-23, by the change "backups are signed, and a restore takes only one that a trusted key signed" (R-BAK-033
  to R-BAK-036, Q-BAK-140 to Q-BAK-148). The backup pod signs each backup with an Ed25519 and an ML-DSA-65 key, both required,
  over its manifest; the signature is written before the manifest. A restore, a verify, the list and the retention open a
  manifest only through that check, and a backup no trusted key signed is refused (exit 6, `backup_not_authenticated`) unless
  the run names it with `--accept-unauthenticated`. What a signature does not show stands as H-4765 (that a backup is the newest
  one) and H-4766 (a compromised backup pod signs a backup of its own making).
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/backup/format/manifest.go:225-283` (`Validate`, shape only),
  `internal/backup/restore/checks.go:42-67` (`loadManifest`), `internal/backup/restore/checks.go:160-182`
  (`checkKeys`), `internal/backup/restore/restore.go:371-398` (`stepLoad`), `internal/backup/restore/blobs.go:107`
  (blob list compared with the manifest's own hash), `docs/spec/backup-and-restore.md:3997`
- **Description:** A backup is accepted when its manifest has the right shape, its `backupId` equals its directory
  and every file hashes to the SHA-256 the manifest itself names. Nothing ties the manifest to the installation
  that wrote it. The key check of the restore (the key ring opens the canary rows) proves nothing either: a
  canary row is a sealed value that can be copied from any genuine backup of the same installation. Whoever can
  put objects into the target can therefore offer a consistent backup of their own making, and the restore loads
  its rows into the tables the manifest names.
- **Trigger condition:** A principal with write access to the backup target (not the backup role), or a
  compromised backup credential; an operator then restores that backup.
- **Impact:** The restored installation holds the rows the forger chose: an administrator role binding, a token
  hash of a known token, changed repository settings. Full control of the restored installation.
- **Fix recommendation:** Sign the manifest with a key the target does not hold and verify it in `loadManifest`,
  `listing.ReadManifest` and the create run's `listTarget` before any field is used. The backup pod holds no key
  ring, so a signature fits better than the journal's HMAC: a signing key mounted into the backup pod only, the
  public key in the configuration of restore, verify and retention. By the project's policy a post-quantum or
  hybrid scheme, no RSA. The manifest already holds the hash of every table file and of the blob list, so one
  signature covers the backup.
- **Regression test:** Unit test in `internal/backup/restore`: a manifest whose table hash was changed after
  signing, and one without a signature; `loadManifest` must return a check failure for both. Bytes, milliseconds.
- **Dependencies:** H-46, H-555;
  [SR-164](#sr-164);
  [SR-162](#sr-162);
  [SR-158](#sr-158)

<a id="sr-157"></a>

### SR-157: The audit log copy and the request log are INFO records that log.level warn or error silences

- **Severity / CWE:** Low / CWE-778
- **Status:** Confirmed (handler chain read from the wiring to `Enabled`; no test was run)
- **Fixed:** 2026-12-24, by the change "the request log and the log copy of the audit trail are written whatever log level is
  set" (package SRL-LOG-1; R-OPS-010, R-OPS-012, R-OPS-015, Q-OPS-550). Neither a level nor a temporary override keeps a record
  of the two streams out; `log.request.enabled: false` alone switches the request log off, and nothing the audit copy; the same
  holds at a Bastion. A unit test holds it.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/app/wire_audit.go:39` (audit stream wiring),
  `internal/observability/logger.go:112-116` (`Stream`), `internal/observability/logger.go:449-451` (`Enabled`),
  `internal/audit/logcopy.go:31` (copy written at `slog.LevelInfo`), `internal/audit/async.go:65-78` (`drop`),
  `internal/observability/requestlog.go:116,239` (request record at INFO), `internal/config/log.go:9` (allowed levels)
- **Description:** The copy of every audit event in the log stream (`log: audit`) is written at INFO through a
  handler built by `Logging.Stream`, whose level is the instance default `log.level`. The request log line is an
  INFO record of component `http`. `log.level` accepts `warn` and `error`. With either value both streams produce
  nothing. The asynchronous audit writer relies on the log copy as the last record of an event it drops when its
  queue is full ("in the log stream only"); with the level raised that event leaves no record at all. A holder of
  `settings:write` can also raise the level of component `http` for up to `log.override_max_duration` through the
  log-level override and so switch the request log off for that time. No document states that the two streams
  follow the level; `docs/security/data-and-secret-flow.md:304-305` only says an override changes which records
  are written.
- **Trigger condition:** An operator sets `log.level: warn` (a common choice to cut log volume), or an administrator
  sets a temporary override of `http` to `warn`. No hostile input is needed.
- **Impact:** The off-database copy of the audit trail (the one a log collector keeps out of reach of the database
  administrator) and the access log are silently missing; a dropped asynchronous audit event is lost without trace.
  Detection and forensics lose their second source.
- **Fix recommendation:** Give the audit stream and the request log a handler that is always enabled
  (`Stream` with a fixed `slog.LevelInfo` instead of `l.def`); let `log.request.enabled` alone decide the request
  log. Alternatively refuse `log.level` above `info` at validation, or print a startup warning that names both
  streams.
- **Regression test:** Unit test in `internal/observability`: build `NewLogging` with `config.Log{Level: "error"}`
  and a buffer, call `Stream(StreamAudit).Info("x")`, assert one line is written. Bytes, under a millisecond.
- **Dependencies:** none

<a id="sr-158"></a>

### SR-158: A restore sends requests signed with its blob-store or journal credential to the endpoint the manifest names

- **Severity / CWE:** Low / CWE-918
- **Status:** Confirmed for the code path (manifest value to client construction read). Not verified: which
  addresses the outbound factory of `proxy.outbound` refuses for this client; the S3 client refuses `http://`
  unless the base connection sets `allow_insecure_endpoint` (`internal/blob/s3/client.go:193`).
- **Fixed:** 2026-12-25, by the same change as SR-166 (a rider of the package SRF-BAK-2; R-BAK-035, Q-BAK-1971). Since SR-002
  only a backup that a trusted key signed is restored, unless the operator accepts another with `--accept-unauthenticated`. Such
  a restore now names each store it reads the revocation journal from before it asks it, and its report lists them as
  `journalStores`. The request itself is still sent, by decision: refusing an endpoint the configuration does not name would
  stop a real recovery. A unit test holds it; it was not run against the code before, which had no such member.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `cmd/quader/backup_restore.go:231-257` (`sourceLocations`),
  `internal/backup/restore/restore.go:281,475-480` (journal step, `journalEnv`),
  `internal/journal/replay/open.go:79-105` (`OpenJournal`),
  `internal/backup/format/manifest.go:270-278` (`Validate` checks only id and bucket of `source.connections`)
- **Description:** The manifest of a backup is not authenticated (documented, H-46). For the replay of the
  revocation journal the restore builds one S3 client per entry of the manifest's `source.connections`. It takes
  the client configuration of the restoring installation (credential, CA, settings), then overwrites bucket, prefix
  and, when the manifest names one, the endpoint with the manifest's values. With `--journal-credentials-file` the
  credential of that file (a credential that may list object versions) is used instead. The endpoint is not
  compared with any configured endpoint and is not shown by `restore --check` for confirmation.
- **Trigger condition:** Someone who can write the manifest in the backup target (a weaker position than holding
  the restoring installation's credentials) names a host of their choice as `endpoint` of a source connection; an
  operator then runs a restore of that backup.
- **Impact:** The restore Job makes signed requests to a chosen https host: the access key ID, the request
  signature and, with temporary credentials, the session token header are disclosed (not the secret key). The Job
  can be pointed at internal services (request forgery from the restore's network position). A host that answers
  an empty listing makes the replay find no revocations; H-46 already covers the same effect through
  `source.revocationJournal: false`, so the new part is the credential-bearing request to a foreign host.
- **Fix recommendation:** Take the journal locations from the restoring configuration or an explicit operator flag.
  If the manifest stays the source, require its endpoint to equal the endpoint of a configured connection, or print
  every journal location in `--check` and refuse an unknown endpoint without `--journal-endpoint-accept`.
- **Regression test:** Unit test in `cmd/quader` for `sourceLocations`: a `format.ConnectionRef` whose endpoint
  differs from every configured connection must yield an error. Pure function, microseconds.
- **Dependencies:** H-46 (backup-and-restore.md)

<a id="sr-159"></a>

### SR-159: A restore decompresses table files from the backup target without a bound on the decompressed size

- **Severity / CWE:** Low / CWE-409
- **Status:** Confirmed for the code (no decoder limits, no check of the uncompressed size). Not verified: the
  database-side limits (disk quota, statement timeout) of a deployment that would stop the load earlier.
- **Fixed:** 2026-12-24, by the change "a restore stops at a database file of a backup that is larger than its manifest says,
  and a backup copies a blob again when the target reports another checksum" (package SRL-BAKTABLE-1; R-BAK-003, Q-BAK-190). One
  reader takes every table file: it stops at the first byte past the manifest's sizes, names the file, and bounds the decoder's
  window at 64 MiB. Unit tests hold it. What stays: the sizes of an unsigned backup are the forger's (H-46).
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/backup/restore/source.go:52` (`openFile`, `zstd.NewReader(plain)` without options),
  `internal/backup/restore/source.go` (`fileReader.Close`: compressed size and SHA-256 only; `readCanaries`: map
  without a bound), `internal/backup/storagekeys.go:75` (no window bound; rows are bounded by `maxKeyRows`)
- **Description:** A table file is a zstd stream that the restore decompresses into a `COPY`. The reader sets no
  `WithDecoderMaxWindow` and no `WithDecoderMaxMemory`, and the manifest's uncompressed size (`TableFile.Bytes`) and
  row count are never enforced while the stream is read. The compressed size and hash are compared with the
  manifest, but both come from the same unauthenticated manifest. The blob list reader of the same package shows
  the intended pattern (`internal/backup/format/bloblist.go:209`, window 64 MiB, line 1024 bytes).
- **Trigger condition:** A writer to the backup target stores a small table file that expands to a very large
  stream and a manifest that matches it; an operator restores or runs `restore --check` with key checks.
- **Impact:** The restore fills the new database's disk or the Job's memory and fails late; the restore point
  objective is missed. No data of the running installation is touched (a restore needs an empty database).
- **Fix recommendation:** Open the decoder with `zstd.WithDecoderMaxWindow(64<<20)` and
  `zstd.WithDecoderLowmem(true)`; count the decompressed bytes and fail when they pass `t.Bytes` (the manifest's
  own claim, which `--check` prints); bound the canary map by the number of key IDs of the manifest.
- **Regression test:** Unit test in `internal/backup/restore`: a table file of a few kilobytes of zeros compressed,
  a manifest that claims 10 bytes; `openFile` and a read to the end must fail with a size error. Kilobytes,
  milliseconds.
- **Dependencies:** H-46 (backup-and-restore.md)

<a id="sr-160"></a>

### SR-160: CLI reports print strings of a source registry and of backup manifests to the terminal with control characters

- **Severity / CWE:** Low / CWE-150
- **Status:** Confirmed for the importer (source document to `Fprintf` read) and for `backup list` and
  `restore --check` (manifest field to `Fprintf` read). Not verified: `internal/importer/nuget.go` and
  `ansible.go`, which feed the same report.
- **Fixed:** 2026-12-25, by the change "the command line shows control characters and line breaks in foreign names as visible
  text, and a backup's manifest may name only the files a backup writes" (package SRL-TERMINAL-1; R-ARCH-001, Q-ARCH-2670). One
  writer stands in front of what the administration and backup commands print and shows a control character as text. A version
  of a source is held to no grammar before it is reported. Unit tests hold it.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/importer/npm.go:184-195,214,217,412` (version keys, names and dist-tag names of the
  source document reach `Detail`, `NotKept`, `Notes`), `cmd/quader/admin_import.go:200-215` (`writeReport`, `%s`),
  `cmd/quader/backup_list.go:72-74` (`QuaderVersion`, key IDs, incarnation),
  `internal/backup/restore/checks.go:106,110,115` (`t.File`)
- **Description:** The import report and the backup listing print values that come from outside the operator's
  trust: version strings, package names and tag names from the source registry's package document, and free-text
  fields of a manifest read from the backup target. They are written with `%s`, without quoting and without
  removing C0, C1 and DEL characters. The journal replay shows the safer pattern (it quotes an entry's event with
  `strconv.Quote`, `internal/journal/replay/replayer.go:105,113`).
- **Trigger condition:** `quader admin import` against a source registry that answers a document whose version or
  tag names hold terminal control sequences; or `quader backup list` / `restore --check` on a target that holds a
  manifest with such a field.
- **Impact:** The operator's terminal or the CI log shows rewritten or hidden lines (a failed package shown as
  imported, a forged summary line). No code runs in Quader; the damage is a misled operator.
- **Fix recommendation:** One output helper for foreign strings in `cmd/quader` that prints with `%q` or replaces
  every rune below 0x20, 0x7f and 0x80-0x9f; validate version strings by the format's grammar in the importer
  before they are reported.
- **Regression test:** Unit test in `cmd/quader`: `writeReport` with a version whose text holds byte 0x1b; assert
  the output holds no byte below 0x20 except newline. Bytes, microseconds.
- **Dependencies:** H-831 (import.md) for the trust in the source; H-46 for the manifest

<a id="sr-161"></a>

### SR-161: Backup encryption accepts only classical X25519 age recipients although the linked age release has a hybrid one

- **Severity / CWE:** Low / CWE-327
- **Status:** Confirmed (parsers read; `filippo.io/age v1.3.2` of `go.mod` ships `pq.go` with
  `ParseHybridRecipient`, `ParseHybridIdentity` and `GenerateHybridIdentity`). Policy finding.
- **Fixed:** 2026-12-24, by the change "encrypted backups are protected against future quantum computers, and take only
  post-quantum age keys" (package SRL-BAKENC-1; R-BAK-027, R-HA-060, Q-BAK-192). The recipients of `backup.encryption` and the
  identity of a restore are keys that `age-keygen -pq` of age 1.3 or newer makes (ML-KEM-768 with X25519); an older key is
  refused with a sentence that says how to make one. Its builder ran it once against the tool `age` 1.3.1 in both directions.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/backup/format/clientside.go:43` (`ParseRecipients`, `age.ParseX25519Recipient`),
  `internal/backup/format/clientside.go:89` (`ParseIdentities`, `age.ParseX25519Identity`),
  `internal/config/backup.go:136` (`recipients_file`)
- **Description:** The client-side encryption of the table files (the part of a backup that holds the sealed
  secrets, the audit trail and every credential row) wraps the file key to X25519 recipients only. A line of the
  recipients file that holds a post-quantum hybrid recipient is refused. Backups are long-lived ciphertext in an
  object store that other parties may copy (H-48 names the target's readers), which is the case "record now,
  decrypt later" applies to. The project's policy asks for post-quantum algorithms where they exist; the library
  already linked offers one, so nothing in the ecosystem forces the classical choice. No documented gap covers it.
- **Trigger condition:** None at run time; every encrypted backup written today is protected by X25519 alone.
- **Impact:** A party that keeps a copy of the backup target can read the table files once X25519 is broken.
- **Fix recommendation:** Accept hybrid recipients and identities beside X25519 (`age.ParseHybridRecipient`,
  `age.ParseHybridIdentity`), write the recipient type to the manifest's encryption block, recommend the hybrid
  type in `docs/security/backup-and-restore.md`, and let the key-generation hint of the CLI print a hybrid key.
- **Regression test:** Unit test in `internal/backup/format`: generate a hybrid identity, parse its recipient with
  `ParseRecipients`, encrypt and decrypt 16 bytes through the package's writer and reader. Bytes, milliseconds.
- **Dependencies:** H-48 (backup-and-restore.md)

<a id="sr-162"></a>

### SR-162: Retention takes a backup directory's ID as its age, so manifests with IDs in the future evict the genuine backups

- **Severity / CWE:** Low / CWE-345
- **Status:** Confirmed (path read from the listing to the delete requests and the pool sweep; nothing was run)
- **Fixed:** 2026-12-23, with SR-002, by the change "backups are signed, and a restore takes only one that a trusted key
  signed": the retention neither counts nor deletes a backup it cannot authenticate and stops the pool sweep while one is there.
  It holds where a signing key is trusted.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/backup/retention/policy.go:23-35` (`Policy.Expired`),
  `internal/backup/retention/stage.go:96-129` (`prune`), `internal/backup/retention/stage.go:202-242`
  (`deleteBackup`), `internal/backup/retention/sweep.go:60-163` (`Sweeper.Sweep`),
  `internal/backup/format/id.go:34-43` (`ParseID`), `internal/backup/listing/scan.go` (`ReadManifest`),
  `internal/config/backup.go:163-164` (defaults `keep_last: 7`, `keep_within: 0s`)
- **Description:** `Expired` sorts the complete backups of the target by their ID, newest first, keeps the first
  `max(KeepLast, 1)` and returns every other one for deletion (with `keep_within: 0s`, the default, the count alone
  decides). What makes a directory a complete backup is a `manifest.json` that passes `format.Validate` and whose
  `backupId` equals the directory name; the ID is only checked against its pattern (`ParseID`). Retention never
  compares the manifest's `installationId` with the target marker or the installation (the `verify` command does,
  `CheckMarker` checks only the marker itself), never refuses an ID whose time lies after the clock, and never
  asks the run table whether this installation wrote the backup. "The newest backup is never selected" protects
  index 0 of that sort, not the backup of the run that prunes: `into.BackupID` is honoured only for incomplete
  directories. Directories with IDs in the future therefore take the `keep_last` slots, `prune` deletes every
  genuine complete backup with reason `retention` (the manifest first), and the sweep that follows builds its
  protected set from the remaining manifests' blob lists only and deletes every pool object they do not name.
  The deletes are sent by Quader with its own target credential. `docs/security/backup-and-restore.md:192-200`
  describes the fence, the marker check and the blob-list check and says only that the manifest's sums are in the
  trust domain of H-46; neither page names that retention acts on unauthenticated manifests.
- **Trigger condition:** A principal that can put objects below `backups/` of the target (no delete right and no
  right to overwrite an existing object needed) writes `keep_last` directories whose IDs lie after the present,
  each with a manifest of valid shape and a blob list whose SHA-256 and count match it (it may be empty). The next
  pruning phase of a create run or `quader backup prune` does the rest. Without an attacker: one run on a host
  whose clock is ahead leaves a backup that holds a slot and is never expired.
- **Impact:** The whole backup history and the pool are deleted by the installation itself; the audit trail shows
  ordinary retention events. On a target with versioning or Object Lock the objects can be recovered, on a plain
  bucket they are gone. A write-only (append-only) position on the target becomes a delete of everything, which is
  the right the H-46 mitigation ("restrict who can write") does not expect a writer to gain.
- **Fix recommendation:** Before any delete, `prune` refuses the stage (exit as for a foreign target, deleting
  nothing) when a complete backup has `ID.Time()` later than now plus a small skew, or a manifest whose
  `installationId` differs from `Facts`, or an ID the run table does not know as a finished create run of this
  installation. Sketch: `if b.ID.Time().After(now.Add(skew)) || b.Manifest.InstallationID != sf.InstallationID
  { return ErrForeignBackup }`. Protect `into.BackupID` in `Expired` as well.
- **Regression test:** Unit test in `internal/backup/retention` with the in-memory target store: two genuine
  backups plus `KeepLast` manifests with IDs one day ahead; `prune` must return the refusal and the store must
  still hold every object. Bytes of data, milliseconds.
- **Dependencies:** H-46 (a consequence its text does not name), H-555;
  [SR-158](#sr-158)
  shares the root cause (unauthenticated manifest) but not the fix

<a id="sr-163"></a>

### SR-163: The NuGet and Ansible importers publish an archive without comparing its own name and version with the listing

- **Severity / CWE:** Low / CWE-345
- **Status:** Confirmed (importer: no check on either path, read from `Plan` to the publish request; target: the
  identity is taken from the archive, read in both format handlers; nothing was run)
- **Fixed:** 2026-12-24, by the change "importing NuGet packages and Ansible collections publishes an archive only when it is
  the package and version the old registry listed" (package SRL-IMPORT-1; R-IMP-004, Q-IMP-50, H-831). The import reads the name
  and the version from the archive before it sends anything, with the reader the target reads a publish with, as it did for npm;
  a difference fails the version with `identity_mismatch`. Unit tests hold it for both formats.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/importer/nuget.go:390-431` (`NuGet.Publish`, ignores `*Plan` and `Version`),
  `internal/importer/ansible.go:427-477` (`Ansible.Publish`, uses them for the part's file name only),
  `internal/importer/runner.go:428` (call), `internal/importer/npm.go:343-349` (the check npm has),
  `internal/formats/nuget/handlers_publish.go` (id and version from the `.nuspec`),
  `internal/formats/ansible/publish.go:74,286,316-319` (namespace, name, version from the collection's manifest)
- **Description:** The npm importer opens the tarball, reads its `package.json` and fails the item with
  `identity_mismatch` when name or version differ from what the source listed. The NuGet and the Ansible importer
  have no such step: they verify the announced digest and send the bytes. The target decides the package's identity
  from the archive alone (the `.nuspec` of the nupkg, `MANIFEST.json` of the collection tarball; the Galaxy handler
  never reads the multipart file name). A source that lists a package the operator named and announces the digest
  of an archive that identifies as another package or version gets that other package published. The importer's
  report and state file then record the listed name and version as imported. `docs/spec/import.md:183` states the
  identity rule for npm; `docs/security/import.md` treats the source as untrusted and recommends "naming the
  packages" as the narrowing of H-831, which this path defeats for two of three formats.
- **Trigger condition:** A hostile or compromised source registry, or whoever can answer in its place, during
  `quader admin import nuget` or `ansible`. The operator runs the import with a token that may publish the
  substituted name in the target repository.
- **Impact:** A name or version the operator never listed is published with the import token and is owned by the
  importing principal (H-834). In a local repository this can occupy or add a version to an internal name; the
  import's record says something else was imported, so the review of the report does not show it.
- **Fix recommendation:** Read the identity in the importer before the request, bounded like `tarballManifest`:
  the `<id>` and `<version>` of the first `.nuspec` of the zip (case-insensitive id, normalised version) and
  `collection_info` of `MANIFEST.json`; fail with `ItemError{Code: CodeIdentityMismatch}` on a difference.
- **Regression test:** Unit tests in `internal/importer`: a nupkg and a collection tarball of a few hundred bytes
  whose identity differs from the plan; assert `CodeIdentityMismatch` and that the target stub saw no request.
  Bytes, milliseconds, no client.
- **Dependencies:** H-831, H-834;
  [SR-291](#sr-291)

<a id="sr-164"></a>

### SR-164: A create run inherits the pool object names of the newest manifest in the target without checking who wrote it

- **Severity / CWE:** Low / CWE-345
- **Status:** Confirmed for the create path (listing, merge, final list, manifest and spot check read; nothing was
  run). Not verified by a run: that the restore of such a line fails closed (round 2 read `sealed.go` so).
- **Fixed:** 2026-12-23, with SR-002, by the change "backups are signed, and a restore takes only one that a trusted key
  signed": a create run opens the newest manifest only through the signature check. It holds where a signing key is trusted.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/backup/create/preflight.go:207-260` (`listTarget`),
  `internal/backup/create/diff.go:135-153,187-218,271-286` (`diff`, `inherit`),
  `internal/backup/create/diff.go:109-112` (`departing`), `internal/backup/create/finalize.go:84-120`
  (`spotCheck`), `internal/backup/create/finalize.go:243-278` (`finalList`),
  `internal/backup/format/bloblist.go:63-73,152-154,291-345` (`ValidPoolKey`, `validPool`, `Diff`),
  `internal/backup/format/manifest.go:285-303` (`StorageKeysInfo.validate`)
- **Description:** Every create run takes the newest directory below `backups/` that holds a `manifest.json` as
  its previous backup, "any incarnation". It decodes that manifest (shape only; neither the installation ID nor
  the run table nor the clock is asked, and the check `backupId` equals the directory, which the listing package
  has, is missing here) and merges its blob list with the referenced set. For a digest the previous list names,
  the new list takes over the pool column of that line: the plain object, or any string of 3 to 64 characters of
  `[a-z0-9-]` as a storage key's identifier. A name that is no key identifier of a draining connection is
  inherited as it is; nothing compares it with the storage keys the snapshot holds, and the manifest validation
  accepts a pool key that is in neither `sealed` nor `destroyed`. The only check of an inherited object is the
  spot check: `HeadObject` for at most `backup.verify_sample` lines, existence only, no size. A forged newest
  backup whose list renames the pool objects of known digests therefore moves every later genuine backup to
  objects the forger named. Those backups have genuine IDs and stand in the run history, so the mitigation of
  H-46 ("restore only backups whose ID and time match the run history") does not sort them out. Once the older
  genuine backups leave retention, the sweep deletes the plain pool objects no remaining list names.
- **Trigger condition:** A principal that can read and put objects in the target, with no right to overwrite or
  delete (the position H-46's mitigation leaves a writer). It copies the newest blob list (readable, H-1314),
  rewrites the pool column, stores it with a matching manifest under a later ID and puts an object under each
  new pool name. A scheduled `backup verify --latest` (the chart's default, not deep) reports the objects when
  their size is not the stored size the line implies, and the next run then copies them again; objects of the
  right size with a record that names the key pass it.
- **Impact:** After `keep_last` further runs no backup of the target restores the blobs that existed at the time
  of the forgery: the lines point at foreign objects and the genuine ones are swept by Quader itself. The damage
  shows at a restore, or at a deep verification that reads the storage keys.
- **Fix recommendation:** Accept as previous backup only one this installation wrote: the manifest's
  `installationId` equals `Facts`, its ID is a finished create run of the run table (or of the marker's lineage
  after an adoption) and not later than now. Refuse an inherited pool name that is not `-` and not an identifier
  of `snapInfo.StorageKeys`; let the spot check compare the size as `verify` does. With signed manifests
  (H-46) the first rule becomes the signature check.
- **Regression test:** Unit test in `internal/backup/create` with the in-memory target: one genuine backup, then a
  later directory with a manifest of another installation whose list renames one digest's pool; the run must not
  inherit the line (the digest is pinned and copied) or must fail before the manifest. Bytes, milliseconds.
- **Dependencies:** H-46, H-1314, H-555;
  [SR-002](#sr-002);
  [SR-162](#sr-162)
  (same rule: which manifests of the target the installation takes for its own)

<a id="sr-165"></a>

### SR-165: The copy's existence check takes any pool object of the listed size for the blob

- **Severity / CWE:** Low / CWE-354
- **Status:** Confirmed for the code (the check and its switch read). Not verified: how the blob store's `Put`
  of a streamed restore answers the wrong content (round 1 read it as hashed before it becomes visible).
- **Fixed:** 2026-12-24, by the same change as SR-159 (package SRL-BAKTABLE-1; R-BAK-006, Q-BAK-191). An object of the right
  size whose store reports another SHA-256 is no longer taken for the blob; it is copied over. What stays is H-558: where the
  store reports no checksum, the size decides.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/backup/create/copy.go:260-268` (`one`), `internal/backup/create/copy.go:312-336`
  (`existing`), `internal/backup/create/copy.go:458-482` (`confirmPool`, which does compare the checksum),
  `internal/backup/create/preflight.go:231-241` (`listTarget`, the switch),
  `internal/config/backup.go:152` (`check_existing`, default `auto`), `docs/spec/backup-and-restore.md:526-531,1228`
- **Description:** With the existence check on, a pin is confirmed without a copy when `HeadObject` finds an
  object under the blob's pool name whose size is the blob's size (for an encrypted copy: the stored size and a
  record that names the key). The content is not read, and the SHA-256 checksum the store reports for the object,
  which `confirmPool` compares after a copy of its own, is not looked at. The specification's reason is "a pool
  key is its content's digest", which holds only for objects Quader wrote. The check is on with
  `check_existing: always`, which the specification recommends for a target with Object Lock (the same setup
  H-46 names as mitigation), and with the default `auto` as soon as the target holds any object below a
  `backups/<id>/` directory without a manifest that is newer than the newest complete backup; one put of any
  key creates such a directory.
- **Trigger condition:** A principal that can put objects in the target and knows the digest and size of a blob
  before the backup copies it (content of public packages a remote repository will cache, a file the principal
  published itself). It puts an object of that size under `pool/sha256/..` and, with `auto`, one object below a
  later backup ID. No right to overwrite or delete is needed.
- **Impact:** The backup lists the blob as copied while the pool holds foreign bytes. A restore that streams
  fails at that blob; one that copies server-side stores the foreign bytes under the blob's name (H-558). On a
  target that refuses a write over an existing key the genuine copy can never be written.
- **Fix recommendation:** In `existing`, count a plain object only when the store reports a full-object SHA-256
  equal to the digest (`o.SHA256`, as `confirmPool` does); otherwise copy. Derive `auto` from this installation's
  own unfinished run (the run table, or the provisional blob list of a run ID it knows), not from any directory.
- **Regression test:** Unit test in `internal/backup/create` with the in-memory target: an object of the blob's
  size and other content under its pool name plus an incomplete later directory; after the run the pool object
  must hash to the digest. Bytes, milliseconds.
- **Dependencies:** H-46, H-558;
  [SR-164](#sr-164)

<a id="sr-166"></a>

### SR-166: A create run reads the target marker and the previous manifest without a size bound

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed (both reads and the target's `Get` read; nothing was run)
- **Fixed:** 2026-12-25, in two halves. The previous manifest, on 2026-12-23 with SR-002, by the change "backups are signed, and
  a restore takes only one that a trusted key signed": it is read through the bounded, checked opening. The target's marker, by
  the change "a restore with --json prints one JSON document on standard output, and one of an unsigned backup names the stores
  it reads the revocation journal from" (package SRF-BAK-2; R-BAK-002): every backup command reads it up to 64 KiB and takes a
  longer object for none. A unit test holds it.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/backup/create/preflight.go:166-186` (`readMarker`, `io.ReadAll(rc)`),
  `internal/backup/create/preflight.go:245-258` (`listTarget`, `io.ReadAll(rc)`),
  `internal/backup/create/finalize.go:44` (second marker read), `internal/blob/s3/s3target/target.go:268-279`
  (`Get` hands out the object's body as a stream)
- **Description:** Every other reader of these two objects bounds the read: 1 MiB for the marker
  (`internal/backup/retention/marker.go:33`, `internal/backup/verify/verify.go:411`) and 64 MiB for a manifest
  (`internal/backup/listing/scan.go:108`, `internal/backup/restore/restore.go:765`). The create run reads both
  whole into memory. The manifest it reads is the one of the newest directory with a `manifest.json`, which any
  writer to the target can place under a later ID.
- **Trigger condition:** A principal that can put one object in the target (a manifest of many gigabytes under a
  backup ID later than the newest), or that can replace the marker.
- **Impact:** Every create run ends when the pod's memory limit is reached, before it exports anything; no
  backup is written until an operator removes the object. `QuaderBackupStale` shows it after 1.5 intervals.
- **Fix recommendation:** Read the marker through `io.LimitReader(rc, 1<<20)` and the manifest through
  `listing.ReadManifest`, which bounds the read and also refuses a manifest whose `backupId` is not its directory.
- **Regression test:** Unit test in `internal/backup/create` with a target stub whose `Get` of the manifest returns
  a reader of 65 MiB of zeros: `listTarget` must return an error and read at most 64 MiB plus one byte.
- **Dependencies:**
  [SR-164](#sr-164)
  (shares the fix of reading the previous manifest through the listing package)

<a id="sr-290"></a>

### SR-290: ScrubJSON skips a stored document without a trigger substring that Scrub itself would still redact

- **Severity / CWE:** Info / CWE-532
- **Status:** Suspicion (the difference between the two functions is read; no producer was traced that stores a
  text of this shape in an audit detail or a backup run's error)
- **Fixed:** 2026-12-24, by the change "a secret in a stored error text is hidden in audit details and backup reports wherever
  the log would hide it" (package SRI-SCRUBJSON-1; R-OPS-013, Q-OPS-551). Every text of an audit event's details, a journal
  entry and a backup run's error and report passes the scrubber, decoded; the second list is gone. Its builder measured 34 µs
  for an event's details of 313 bytes and about 6 ms for a report of 64 KiB. What stays is in H-121: the first parameter of a
  form body quoted in a text is not recognised.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/observability/redact_json.go:10-24,30-33` (`scrubTriggers`, `ScrubJSON`),
  `internal/observability/redact.go:239-241` (`Scrubber.String`, query rule on `?`, `&` and `;`),
  `internal/backup/runstore.go:442,446` (a caller)
- **Description:** `ScrubJSON` answers a document unchanged unless it holds one of a fixed list of substrings. The
  list has `?` but neither `&` nor `;`. `Scrubber.String` redacts a sensitive parameter that follows `&` or `;`
  as well. A stored text that holds a fragment of a form-encoded body (a sensitive name after `&`, no `?`, no `@`,
  no "bearer" or "basic") is therefore redacted in a log line and kept in the stored JSON.
- **Trigger condition:** An error text of another system that quotes a form body and is stored through `ScrubJSON`.
- **Impact:** A credential of a form body could stand in an audit detail or a backup run's error readable by
  `audit:read` or `settings:read`. Reachability is not shown.
- **Fix recommendation:** Add `&` and `;` to `scrubTriggers`, or derive the trigger list from the rules of
  `Scrubber.String` in one place so the two cannot drift.
- **Regression test:** Unit test in `internal/observability`: `ScrubJSON` of `{"e":"a=1&password=x"}` must not hold
  the value. Bytes, microseconds.
- **Dependencies:** none

<a id="sr-291"></a>

### SR-291: The Ansible importer writes the source's version string unescaped into a multipart part header

- **Severity / CWE:** Info / CWE-93
- **Status:** Confirmed (source document to header traced; `mime/multipart.Writer.CreatePart` writes header values
  as given, read in the Go source; the limited effect is reasoned from the target handler, not run)
- **Fixed:** 2026-12-24, by the same change as SR-163 (package SRL-IMPORT-1; Q-IMP-50). The listed version is compared with the
  archive's own, which the format's grammar admits, before the header is built, so nothing of the source's text reaches it
  unchecked.
- **Module:** Backup, import, configuration, logging, CLI
- **Location:** `internal/importer/ansible.go:281-308` (`Plan`, version only checked for non-empty),
  `internal/importer/ansible.go:445-448` (`Publish`, `Content-Disposition` built by concatenation),
  `internal/importer/nuget.go:300-309` (`Plan`, version lower-cased, not validated, also placed in a URL)
- **Description:** No importer checks a version string of the source against the format's grammar. The Ansible
  importer puts it between the quotes of `filename="..."` of the part header and hands the header to
  `CreatePart`, which neither escapes quotes nor refuses carriage return and line feed. A version from the source
  can therefore end the header line or the header block of the part early. The effect stays small: the boundary
  holds 12 random bytes, so no further part can be forged; an early end of the headers moves bytes into the part's
  body, so the target's comparison with the `sha256` field fails; a second parameter makes the part unreadable.
  The result is a failed publish with a misleading error. The same unvalidated strings reach the report, which
  answers the question round 1 left open for `nuget.go` and `ansible.go` in
  [SR-160](#sr-160).
- **Trigger condition:** A hostile or compromised source registry lists a version with a quote or a control
  character for a collection the operator imports.
- **Impact:** None beyond a failed item today; the header is built from foreign text, so a later change of the
  target handler (reading the file name) or of the part layout would make it exploitable.
- **Fix recommendation:** Validate every version in `Plan` (SemVer for Galaxy, the NuGet version grammar, the npm
  one) and fail the version otherwise; build the header with `mime.FormatMediaType("form-data", params)`.
- **Regression test:** Unit test in `internal/importer`: `Plan` against a stub source whose version holds a quote
  or byte 0x0d must return an item error and no `Version`. Bytes, microseconds.
- **Dependencies:**
  [SR-163](#sr-163)
  (reading the archive's identity gives the canonical version to compare with)

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-46 | Manifest, table files and blob list are not authenticated; a target writer chooses rows, the table file names and `source.revocationJournal` | High | `internal/backup/restore/restore.go:281`, `internal/backup/restore/source.go:126`, `internal/backup/format/manifest.go` |
| H-48 | Without recipients the table files are readable by every reader of the target; client-side encryption is off by default | Medium | `internal/backup/format/clientside.go`, `internal/config/backup.go` |
| H-1314 | The pool names blobs by digest; manifest and pool are never age-encrypted | Low | `internal/backup/format/layout.go` |
| H-553 | A journal object can be overwritten or deleted with the runtime credential | Medium | `internal/journal/ship`, `internal/blob/s3/journalstore.go` |
| H-4751 | Whoever holds the key ring can sign journal entries | Low | `internal/journal/authenticator.go:121` |
| H-557 | The replay writes one summary audit event, none per object | Low | `internal/journal/replay/replayer.go:269` |
| H-558 | A blob copied server-side at restore is checked by size only | Medium | `internal/backup/restore/blobs.go` |
| H-47, H-555 | Backup credential handling and the remaining key questions of the restore, as the page states them | Low | `docs/security/backup-and-restore.md` |
| H-831 | A source registry whose digests are consistent with malicious bytes is imported | Medium | `internal/importer/client.go` |
| H-832 | Import credentials stand in the process environment; the mode of a credential file is not checked | Low | `cmd/quader/admin_import.go` |
| H-833 | The import state file is not protected against change | Low | `internal/importer/journal.go:40` |
| H-834 | The importing principal owns the imported names | Low | `internal/importer/runner.go` |
| H-2465 (closed by GAP-37 on 2026-12-26) | A package document of up to 256 MiB is decoded without a bound on the decoded structure | Low | `internal/importer/client.go:339` |
| H-41 | The health listener is unauthenticated and names checks and their reasons | Low | `internal/observability/health/handler.go:32` |
| H-71 | In single-role mode the audit table's append-only grants do not separate the writer | Medium | `docs/security/audit.md` |
| H-46 (`docs/spec/backup-and-restore.md`) | Met again: `checkMarker` of the restore trusts the manifest's installation ID; verify, listing and retention read unauthenticated manifests | High | `internal/backup/restore/checks.go:195-361`, `internal/backup/listing/scan.go`, `internal/backup/verify/verify.go` |
| H-558 (`docs/security/backup-and-restore.md`) | The as-is copy of a sealed object at restore is confirmed by size and record key | Medium | `internal/backup/restore/reuse.go`, `internal/backup/restore/sealed.go` |
| H-121 (`docs/security/audit.md`) | A secret of unknown shape in an event's details passes `ScrubJSON`; `Path`, `Reason` and `UserAgent` are clipped, not scrubbed | Low | `internal/audit/row.go`, `internal/audit/rows.go:1-120` |
| H-39 (`docs/security/audit.md`) | The audit table is not tamper-evident | Medium | `internal/audit/store.go` |
| H-122 (`docs/security/audit.md`) | A crash loses buffered asynchronous events and open summaries | Low | `internal/audit/dedup.go`, `internal/audit/recorder.go` |
| H-70 (`docs/security/data-and-secret-flow.md`) | The stdout log carries every record, the audit copy included | Low | `internal/audit/logcopy.go` |
| H-3630 (`docs/security/data-and-secret-flow.md`) | A credential of unknown shape reaches a support bundle | Low | `internal/support/redact.go`, `internal/support/collector.go` |
| H-55 (`docs/security/data-and-secret-flow.md`) | A key file changed under the same name | Low | `internal/config/load.go:150-330` |
| H-68 (`docs/security/transport-encryption.md`) | The temporary certificate of the operations listener | Low | `internal/app/wire_tls.go` |
| H-41 (`docs/security/roles-and-trust-boundaries.md`) | The operations listener is fenced by the ingress NetworkPolicy alone; `metrics.auth` defaults to `none` (the default is listed in `docs/security/settings.md`) | Low | `internal/config/metrics.go`, `internal/observability/metrics.go:225-270` |
| H-832 (`docs/security/import.md`) | The mode of a credential file is not checked; the same holds for every other secret file (no `Perm()` check in `internal/config`, `internal/secrets`, `internal/tlsfiles`, `cmd/quader`, `internal/backup`), which the pages state for the importer only | Low | `cmd/quader/admin_import.go`, `internal/config/secret.go` |
| H-2465 (`docs/security/import.md`; closed by GAP-37 on 2026-12-26) | Met again for the NuGet registration (64 MiB) and the Galaxy documents | Low | `internal/importer/nuget.go:292`, `internal/importer/ansible.go:301` |
| H-46 (`docs/spec/backup-and-restore.md`) | Met again on the create side: the previous backup is chosen and trusted from the target's listing | High | `internal/backup/create/preflight.go:207-260` |
| H-558 (`docs/spec/backup-and-restore.md`) | The restore's server-side copy confirms a pool object by size; the create side's existence check does the same | Medium | `internal/backup/restore/blobs.go:169-174`, `internal/backup/create/copy.go:331` |
| H-1314 (`docs/security/stored-content-visibility.md`) | The blob list is readable to every reader of the target, which gives a forger the digests and sizes | Low | `internal/backup/format/bloblist.go` |
| H-4751 and the table of `docs/security/backup-and-restore.md:424` | A signed entry `system.storage.keys_destroyed` destroys the storage keys of a connection the restoring configuration does not name | Low | `internal/app/wire_storage_keys.go:98-119` |
| H-833 (`docs/security/import.md`) | The import state file is opened with `O_CREATE` and mode 0600, an existing file keeps its mode and a link is followed | Low | `internal/importer/journal.go:35` |
| H-2061 (`docs/security/data-and-secret-flow.md`) | The request log's `path` redacts only the configured parameter names of a relative address | Low | `internal/observability/requestlog.go:212`, `internal/observability/redact.go:239-241` |
| `docs/security/bastion.md:161` | A declared Bastion token that was revoked is valid again when the configuration declares its value again; the run logs a warning | Low | `internal/app/migrate_bastions.go:88-91` |

Round 1: The High entry H-46 gets no finding of its own here: the three restore findings above are its consequences that the
page does not name (endpoint, decompression bound, terminal output) and they depend on it.

Round 2: H-46 is High and documented; it gets no finding of its own. The first finding above is a consequence its text does
not name and depends on it.

## Checked and found sound

| Defence | Where |
|---|---|
| A journal object is authenticated by HMAC-SHA-256 with `hmac.Equal` before it is decoded; installation and key/ID/time placement are checked | `internal/journal/authenticator.go`, `internal/journal/replay/reader.go` |
| The replay fails closed: missing key ends it, unknown event and panicking handler are skipped, each entry in its own transaction, foreign text quoted | `internal/journal/replay/replayer.go:79-221` |
| The blob list reader bounds the zstd window (64 MiB) and the line (1024 bytes) and verifies the order | `internal/backup/format/bloblist.go:209` |
| Manifest, marker and key files are read with a size limit | `internal/backup/restore/restore.go:765`, `internal/backup/retention/marker.go:33`, `internal/backup/listing/scan.go:108` |
| A streamed blob is hashed before it becomes visible; a table file's hash is compared before the load commits | `internal/backup/restore/blobs.go`, `internal/backup/restore/source.go` |
| Key ring: AES-256-GCM, random 96-bit nonce, AAD binds table, column and row; purpose keys by HKDF-SHA-256; errors hold no key material | `internal/secrets/keyring.go`, `internal/secrets/session_seal.go` |
| An inline secret in the YAML file is refused; the `Secret` type never serialises; the effective configuration is redacted | `internal/config/load.go:252-255`, `internal/config/secret.go`, `internal/config/effective.go` |
| Plain HTTP and unverified TLS need an explicit `allow_insecure` switch (database default `verify-full`, Valkey, tracing, storage and backup endpoints); user information in an endpoint is refused | `internal/config/database.go`, `internal/config/backup.go:120-284`, `internal/blob/s3/client.go:193` |
| Log records pass `replaceAttr` (sensitive keys, scrubber); JSON encoding escapes control characters; client-supplied fields are clipped; absolute URLs fail closed | `internal/observability/logger.go`, `internal/observability/redact.go`, `internal/observability/requestlog.go` |
| The tracing collector's TLS sets `InsecureSkipVerify` only together with a `VerifyConnection` that checks chain and host name | `internal/observability/otlp.go:86-110` |
| Support bundles: every text and JSON part passes the redaction, profiles lose labels, a part is bounded, role `admin` on list, create and download, the download is audited before the first byte | `internal/support/redact.go`, `internal/support/download.go`, `internal/api/v1/system_support_bundles_api.go`, `api/openapi.yaml` |
| Log-level API: read needs `settings:read`, override needs `settings:write`, an override is bounded by `log.override_max_duration` | `internal/api/v1/system_log_levels_api.go`, `internal/sysstate/log_levels.go` |
| A backup run's result and error are scrubbed when stored; the backups API answers from those rows | `internal/backup/runstore.go:442,446`, `internal/api/v1/backups_api.go` |
| An internal error answers the generic detail; the cause is only logged; `nosniff` is set | `internal/errs/problem.go` |
| A contained panic's error text names the work, never the panic value | `internal/panics/panics.go` |
| `/readyz` shows a sanitised reason, never an error's text | `internal/observability/health/handler.go` |
| Importer: credentials follow a hop policy (origin and named extra hosts only), digests are compared in constant time, answers are size-limited, state and report files are written 0600, no secret is taken as an argument | `internal/importer/client.go`, `cmd/quader/admin_import.go` |
| Terraform provider: token is `Sensitive`, repository secrets are write-only, no redirects, https except loopback, no switch that turns verification off, TLS 1.2 minimum | `internal/tfprovider/provider.go:71`, `internal/tfprovider/api.go:117`, `internal/tfprovider/repository.go:150,165` |
| CLI: `admin login`, `bastion token`, `storage keys export` take no secret as an argument; the key export prints sealed rows and writes an audit event | `cmd/quader/admin_login.go`, `cmd/quader/admin_bastion.go`, `cmd/quader/admin_storage_keys.go` |
| The documentation server sets timeouts, TLS 1.2 minimum, holds no secret but its TLS key and logs no client address | `cmd/quader-docs/main.go` |
| The listing reads a manifest with a bound of 64 MiB, refuses one whose `backupId` differs from its directory and fails the whole scan on a broken manifest | `internal/backup/listing/scan.go` |
| The sweep builds its protected set only from blob lists whose SHA-256 and count match the manifest, and ends at a pool key outside the layout or out of order | `internal/backup/retention/sweep.go:60-163`, `internal/backup/listing/bloblist.go`, `internal/backup/format/layout.go` (`ParsePool`) |
| Every delete request of retention is preceded by the lease fence; the marker is compared with installation ID and incarnation first | `internal/backup/retention/stage.go:202-242`, `internal/backup/retention/marker.go` |
| `verify` flags a manifest whose installation differs from the marker and compares each table file and the blob list with the manifest | `internal/backup/verify/verify.go` |
| The restore's table load quotes every identifier with `pgx.Identifier.Sanitize` and checks tables, columns and sequences against the schema, so manifest names cannot form SQL | `internal/meta/postgres/backup_load.go` |
| A sealed copy at restore is opened with its AEAD and fails closed; new data keys come from `crypto/rand` | `internal/backup/restore/sealed.go`, `internal/backup/restore/reuse.go` |
| Table classes: session, CLI login, upload session, idempotency and CI issuer key tables are transient and never exported | `internal/backup/tables/tables.go` and the owning packages' registrations |
| The shipper never deletes a journal object, records and counts a row it cannot encode, and writes no object above the 4 MiB bound the reader has | `internal/journal/ship/ship.go`, `internal/journal/ship/store.go`, `internal/journal/ship/outbox.go` |
| The replay groups parts only after each part is authenticated | `internal/journal/replay/parts.go`, `internal/journal/replay.go` |
| Audit rows: details and journal entry pass `ScrubJSON`, text columns are clipped and lose NUL, the outbox row is written in the event's transaction | `internal/audit/row.go`, `internal/audit/store.go`, `internal/audit/recorder.go` |
| The deduplication of asynchronous denials is bounded by the buffer size; the read-window claim is a SHA-256 of non-secret fields | `internal/audit/dedup.go`, `internal/audit/reads.go` |
| A denied decision's event holds reason, actions, repository, path, credential kind and certificate serial, no credential | `internal/authz/audit.go:1-150` |
| Importer: the source client sends credentials only to the origin and named hosts and never from https to http; the target client refuses another origin, the task URL included; a file without a digest is refused; the digest is compared before the publish; the npm manifest read is bounded | `internal/importer/client.go`, `internal/importer/npm.go:266-349`, `internal/importer/ansible.go:470-476`, `internal/importer/runner.go:355-464` |
| System state: banner and maintenance texts are bounded, every change writes an audit event, `RefuseWrite` fails closed on a read error | `internal/sysstate/store.go`, `internal/sysstate/maintenance_follower.go`, `internal/sysstate/theme.go` |
| The banner is rendered by interpolation; the only `[innerHTML]` binding of the client is the package readme | `web/src/app` (grep), `web/src/app/views/packages/package-readme.ts` |
| Support bundle parts: every file passes `Text` or the JSON redaction, the goroutine dump holds no values, the sessions query is limited to Quader's own connections with clipped statement text, a part is bounded | `internal/support/collector.go`, `internal/support/replica.go`, `internal/support/database.go`, `internal/support/cluster.go` |
| Spans: name, status, attributes and events pass the scrubber before export; no profiler label and no pprof or expvar route exists in production code | `internal/observability/otlp.go:140-349`, `internal/observability/redact.go`, `internal/observability/redact_json.go` |
| The metrics bearer token is read per scrape and compared in constant time | `internal/observability/metrics.go:225-270` |
| Configuration: every `allow_insecure` switch defaults to off, database and Valkey default to full verification, a TLS block needs certificate and key together, an inline secret is refused | `internal/config/tls.go`, `internal/config/load.go:150-330`, `internal/config/metrics.go` |
| Wiring: `managedAccess` refuses without a decider; the drain fixture routes exist only under a build tag; standing warnings name an empty `server.base_url` | `internal/app/access.go`, `internal/app/fixture_on.go`, `internal/app/fixture_off.go`, `internal/app/warnings.go` |
| Terraform provider: plain http only to loopback, `ca_file` adds to the system roots, retries are bounded | `internal/tfprovider/provider.go:50-234`, `internal/tfprovider/token.go`, `internal/tfprovider/api.go:90-277` |
| CLI: every secret is taken from a file or from standard input, no flag holds one; `admin secrets status` prints key IDs and counts; `config validate` prints the redacted effective configuration | `cmd/quader/admin.go`, `cmd/quader/admin_secrets.go`, `cmd/quader/admin_identity.go`, `cmd/quader/admin_scim.go`, `cmd/quader/admin_storage_offline.go:1-120` |
| The offline pull writes an object only under a name of the layout that is local to the target directory, into a new file of mode 0600 | `internal/blob/offline/pull.go:48,78-122` |
| The create run verifies the previous blob list against the SHA-256 and count of its manifest before the hold turns, hashes every streamed plain copy and aborts the upload on a mismatch, and holds a server-side copy to the source's entity tag | `internal/backup/create/diff.go:291-310`, `internal/backup/create/copy.go:576-618,506-543` |
| The marker is checked against installation and incarnation before the first write and again before the manifest; adoption needs the flag and the restored lineage | `internal/backup/create/preflight.go:99-163`, `internal/backup/create/finalize.go:44-53` |
| A table file is compressed, then encrypted to the recipients, then hashed as stored; nothing touches the local disk | `internal/backup/create/export.go:107-154` |
| The blob list writer and reader refuse a pool column outside `-`, a key identifier's alphabet and (provisional only) `+`, a negative size and a broken order | `internal/backup/format/bloblist.go:152-247` |
| The restore reads the manifest with a bound, refuses one whose ID is not its directory, and compares every embedded migration step by name and SHA-256 | `internal/backup/restore/checks.go:42-151` |
| The claim of the blob locations writes a fresh incarnation before step 3 and waits for a running predecessor | `internal/backup/restore/claim.go` |
| The adoption walk of a restore onto existing blob stores runs with deletions paused and deletes nothing | `internal/app/wire_restore_adopt.go` |
| A refused journal object is reported with its key quoted; a key the ring cannot authenticate stops the replay before the first entry unless named by flag; a result line quotes event and subject | `internal/journal/refusal.go`, `internal/journal/replay.go:250-259` |
| The credentials file of the journal reader refuses unknown keys and a connection named twice | `internal/journal/replay/open.go:44-65` |
| Configuration: file, environment and flag are applied in order, an unknown key or variable stops the load, a secret value inline in the file is refused, a secret set by value and by file is refused | `internal/config/load.go:98-388` |
| The effective configuration shows `[REDACTED]` for a secret value and redacts user information of URL-shaped values; `Secret` never serialises | `internal/config/effective.go`, `internal/config/secret.go` |
| No default password or key exists: the local administrator without a password file is refused; every credential is a file key; an upstream account's files are clean absolute paths read at use | `internal/config/login.go:396-412`, `internal/auth/oidc/breakglass.go:108`, `internal/config/upstream_accounts.go` |
| Outbound defaults: verification cannot be switched off, the trust store may not be empty, the deny list holds loopback, link-local and the metadata addresses; `trusted_proxies` refuses a /0 prefix | `internal/config/outbound.go:83-186`, `internal/config/server.go:32` |
| Tracing: an incoming trace context is continued only from `tracing.trusted_peers`, never from the edge proxy; the endpoint refuses user information | `internal/config/trace.go:14-50`, `internal/observability/tracing.go:154-184` |
| Declared SCIM and Bastion tokens are read from a file bounded to 1 KiB, checked before any write; errors name the path, never the value | `internal/app/migrate_scim.go`, `internal/app/migrate_bastions.go` |
| A key ring that is missing or malformed stops the process; the storage keys' holder is closed with the replica | `internal/app/wire_keys.go:17-22`, `internal/app/wire_storage_keys.go:28-34` |
| The key-ring report holds key IDs, counts and canary states, no key material | `internal/secrets/report.go` |
| The request log clips and scrubs path, user agent and extra fields, bounds method and host; the metrics label a method outside the nine known as `OTHER` and bound repository labels by a cap | `internal/observability/requestlog.go:170-246`, `internal/observability/metrics.go:283-290,391-411`, `internal/observability/capped.go` |
| Audit reads: filters are statement arguments, token and address filters are validated, a group cursor of another group is refused; published-file lists are cut at 1,000 | `internal/audit/rows.go:212-469`, `internal/audit/timeline.go`, `internal/audit/published.go` |
| Support bundles: a profile loses every string label and the strings only a label named, a dump loses the label header, a profile that does not parse is never written; the download's file name is built from the UUID; create, delete and download write audit events | `internal/support/profile_labels.go`, `internal/support/archive.go`, `internal/support/store.go:207-218,333-355`, `internal/support/download.go:38-60` |
| The backups API only reads, behind `settings:read` | `internal/api/v1/backups_api.go:21-134` |
| Importer: an address outside the source's origin and the named extra hosts is refused, https is never left for http, a gzip answer is unpacked with a bound, the npm identity is compared with the tarball's `package.json` | `internal/importer/client.go:251-289`, `internal/importer/order.go:86-103`, `internal/importer/npm.go:266-349` |
| The import state file refuses a file of another import and stores the redacted source and target | `internal/importer/journal.go:30-70` |
| Terraform provider: a write-only secret is sent only on create, on a changed version, on a changed destination or when the server holds none; diagnostics hold the server's problem text or 512 bytes of a body, never a request body | `internal/tfprovider/repository_secret.go`, `internal/tfprovider/diag.go` |
| CLI: `backup delete` parses the ID by its pattern and asks for confirmation; maintenance, restore-versions, post-restore and the key destruction write audit events; no command takes a secret as a flag (grep of every `fs.String`) | `cmd/quader/backup_delete.go`, `cmd/quader/backup_targetops.go`, `cmd/quader/admin_storage_keys_destroy.go:99-125`, `cmd/quader/admin_maintenance.go:75` |
| Worker slots, cache flush and the deletion pause validate their input and record an audit event in the transaction | `internal/sysstate/worker_slots.go:71-112`, `internal/sysstate/cache_flush.go:77-110`, `internal/maintenance/deletions.go:109-215` |
| The platform backup check reports and changes nothing; its statements hold no input | `internal/backup/platform/platform.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/app/*` except the files rounds 2 and 3 name (about 135 files): `steps.go`, `facts.go`, `identity.go`, `shutdown.go`, `wire_api.go`, `wire_endpoints.go`, `wire_scan_listener.go`, `wire_scanner*.go`, `wire_login.go`, `wire_identity.go`, `wire_authz.go`, `migrate_declared.go`, `migrate_signatures.go` and every per-format `wire_*.go` | Budget; wiring of other modules' handlers, which listener and role serves which route |
| The replay handlers behind `journal.HandlerFor` in the domain packages (35 registrations): the rule "only removes or narrows" per handler | Other modules' packages; only the storage keys' handler was read |
| `internal/config/{endpoints,storage,storage_connections,bastion_role,ci,auth_identity,authz,signatures,schema,finalize,value,jsonschema,rules,units}.go`, `login.go:1-385` and the small per-format files: validators not read, struct tags and defaults grepped | Budget; partly other modules' settings |
| `internal/backup/{runner,handle,slot,state,exit,pgfacts,pgsnapshot,pgevents,pooldamage,blobsource,verification}.go`, rest of `runstore.go` and `storagekeys.go`, `create/{create,run}.go`, `listing/lister.go`, `retention/runner.go`, `verify/verify.go:1-380`, `gauges/*`, `fixup/*`, `postrestore/postrestore.go:200-431`, `restore/restore.go:490-755`, `restore/ports.go` | Budget; lease and fence logic, fix-ups after a restore |
| `internal/audit/events_*.go` (54 files), `schema.go`, `uuid.go`, rest of `async.go`; whether each of the about 268 producers keeps secrets out of an event's details | Budget; spot checks only in all rounds |
| `internal/tfprovider/{ci_mapping,policy,project,member,members,fields_map,fields_schema,fields_named,values,theme,rules}.go`, the `*_data.go` files, the generated client; `cmd/terraform-provider-quader/main.go` | Budget; they read answers of the configured server |
| `cmd/quader/{admin_storage,admin_backupcheck,migrate,serve,registry,storage_connections,backup,backup_create,backup_verify}.go`, rest of `admin_postrestore.go`, `admin_restoreversions.go`, `admin_maintenance.go`, `admin_storage_offline.go:1-100` | Budget; only grepped for flags, file reads and audit events |
| `internal/observability/{ring,recorder,jobtrace,requestinfo,runtime,dbgauges,components}.go`, rest of `tracing.go` and of `health/health.go` | Budget |
| `internal/errs/{codes,errs,fields,bounds,content,member,revision,shape}.go` | Budget; no error text of the module's API files reaches a client (grep) |
| `internal/support/job.go`, `params.go:140-238`; `internal/secrets/{registry,status}.go`; `internal/importer/{assemble,types}.go`; `internal/journal/{ports,object}.go`, `internal/journal/held/held.go` | Budget |
| `docs/security/settings.md`, `docs/security/import.md` and `docs/security/audit.md` beyond their gap sections, `docs/security/backup-and-restore.md:1-190,205-425,458-512` | Budget; gap ids grepped, body not compared with the code |
| Where `Store.RefuseWrite` of the maintenance mode is enforced on the routes | HTTP server module |

## Notes

**Round 1.**

- The three TLS configurations set `MinVersion: tls.VersionTLS12` and no curve preferences. With Go 1.27 the default
  key exchange offers the hybrid X25519MLKEM768 group, so a post-quantum key exchange is used where the peer has it;
  nothing pins it. TLS 1.3 as the minimum for Quader's own client-to-server links would be the stricter choice.
- `internal/config/login.go:482` accepts an RSA public key for the local administrator's security key. This belongs to
  the identity module; whether WebAuthn authenticators force it was not checked here. It conflicts with the "no RSA"
  policy unless the ecosystem requires it.
- The restore's journal step is skipped when the manifest says `source.revocationJournal: false`
  (`internal/backup/restore/restore.go:281`). It is part of H-46, but the page's sentence "a forged manifest can
  choose rows, not objects" does not name it; the report line `journal: skipped` is the only sign. A flag that
  makes the operator state the expected value would close it independently of manifest authentication.
- `quader bastion token create` and `generate` print the token to standard output by design; a CI log that captures
  the command's output holds it.
- SECURITY_REPORT.md was not opened, as the round requires. No file of the repository was changed; no build, test or
  server was run.

**Round 2.**

- Round 1's rows of `## Checked and found sound` were not contradicted by anything read in this round.
- No secret file's mode is checked anywhere in the scope (grep for `Perm()` in `internal/config`,
  `internal/secrets`, `internal/tlsfiles`, `cmd/quader`, `internal/app`, `internal/backup` finds nothing).
  H-832 states it for the importer's credential files only; the key ring, the TLS key, the metrics token and the
  backup credentials have no gap id that says so. Under Kubernetes the Secret mount sets the mode; for a bare
  installation a startup warning for a group- or world-readable secret file would be cheap.
- `log.level` is not in the table of `docs/security/settings.md`; this belongs to
  [SR-157](#sr-157).
- Span links are not passed through the scrubber in `scrubExporter` (`internal/observability/otlp.go`); no code
  in the scope sets a link with attributes, so this is a remark, not a finding.
- Lead of SECURITY_REPORT.md "rules behind log-level override, banner, maintenance": the store's validation and
  audit events hold; the routes' permission check for banner and maintenance was not read (HTTP and API module).
- The severity of the first finding is Low because a holder of the put right can already overwrite existing
  objects of a bucket without versioning; what the finding adds is the delete by Quader's own credential on
  targets where a writer cannot overwrite or delete, and the missing plausibility check on a backup's age.
- No file of the repository was changed; no build, test or server was run.

**Round 3.**

- Open question of rounds 1 and 2, answered: the client of the restore's journal step is built with
  `outbound.PurposeObjectStore`, and `internal/outbound/factory.go:332-338` sets `egress = false` for that purpose
  ("the object store endpoint is operator configuration"). The address policy is therefore not applied to the
  endpoint a manifest names: loopback, link-local and internal https hosts are reachable. This widens
  [SR-158](#sr-158);
  the comment's premise does not hold for `internal/journal/replay/open.go:79-105`.
- Open question of round 2, answered: the retained backups are no holder that refuses `storage keys destroy`
  (`internal/blob/keys/destroy.go:265-296` lists replicas, state, copies, queue and sessions). A forged manifest
  can only change the report line "retained backups whose database holds these keys sealed"
  (`cmd/quader/admin_storage_keys_destroy.go:214-229`), which an operator reads before destroying.
- Further places of
  [SR-160](#sr-160):
  `internal/backup/restore/checks.go:137-148` prints the manifest's step names and release with `%s`.
- The create run takes `SnapshotAt` of the previous manifest as the lower bound of the corrupt copies it repairs
  (`internal/backup/create/repair.go:57`); a forged time in the future hides them. It belongs to the first Low
  finding above and needs no fix of its own.
- `checkEncryption` accepts a reported KMS key when either ID is a suffix of the other
  (`internal/backup/create/preflight.go:74`); with a short reported ID this is loose, but the value comes from
  the store the operator configured. No finding.
- Lead of SECURITY_REPORT.md "support bundle contents, traced per collected file": rounds 1 and 2 traced the
  collectors; this round read the profile and archive writers. Lead "whether audit rows hold secrets": still
  spot-checked only, see `## Not covered`.
- Nothing read in this round contradicts a row of `## Checked and found sound` of rounds 1 and 2.
- No file of the repository was changed; no build, test or server was run.
