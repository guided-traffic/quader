# Repository signing keys

Perspective: who holds the key that makes the clients of a repository trust the index Quader builds for it, how it is created, kept,
rotated and restored, and what each party (a manager, a reader, the operator of the database, a holder of the journal) can do to it. The
keys are one custody for every format that declares them in its contract (`Descriptor.SigningKeys`, ADR-692; today Debian with the
kind `openpgp` and Alpine with the kind `rsa`, both with the rotation `co-sign`, RPM with the kind `openpgp` and Hex with the kind `rsa`,
both with the rotation `announce`): [internal/repokeys](../../internal/repokeys) (the custody [custody.go](../../internal/repokeys/custody.go), the
states [keyset.go](../../internal/repokeys/keyset.go), the replay [journal.go](../../internal/repokeys/journal.go), the re-seal walk
[reseal.go](../../internal/repokeys/reseal.go)), its statements ([repo_keys.sql](../../internal/meta/postgres/queries/repo_keys.sql)),
the management API ([signing_keys.go](../../internal/api/v1/signing_keys.go)), the format's public key route (Debian's
[handlers_keys.go](../../internal/formats/deb/handlers_keys.go), Alpine's
[handlers_keys.go](../../internal/formats/apk/handlers_keys.go), RPM's `handleKey` of [handlers.go](../../internal/formats/rpm/handlers.go)),
the OpenPGP library of the kind `openpgp` ([internal/openpgp](../../internal/openpgp)) and the kind `rsa` ([rsa.go](../../internal/repokeys/rsa.go)). The requirements are
[R-REPO-080](../spec/repositories-and-proxy.md#r-repo-080--signing-keys-of-a-repository-whose-format-signs-its-index),
[R-API-089](../spec/api-and-ui.md#r-api-089--the-signing-keys-of-a-repository) and, for what Debian's clients need,
[R-DEB-015 to R-DEB-018 and R-DEB-032](../spec/formats/debian.md#r-deb-015--signing-keys-one-per-repository-where-the-private-key-lives),
for Alpine's [R-APK-010 to R-APK-012](../spec/formats/alpine.md#r-apk-010--the-repositorys-signing-key), for RPM's
[R-RPM-006 to R-RPM-008](../spec/formats/rpm.md#r-rpm-006--the-metadata-signature-and-the-public-key);
the developer view is [repokeys.md](../developer/repokeys.md).

A client trusts a repository because it holds the repository's public key. Whoever can make Quader sign with that key, or learn it,
can make every client of the repository accept an index of their choosing. This page is therefore about the private key.

```mermaid
flowchart LR
  M[manager, API] -->|create, promote, retire, reinstate| C[custody internal/repokeys]
  H[create hook; a preset switched on] -->|first key| C
  C -->|sealed private key| DB[(repo_signing_keys)]
  C -->|journaled promote, retire| J[(journal, object store)]
  J -->|replay after a restore: withhold, never erase| C
  B[data port's index build] -->|Signers, one signing call| C
  E[RPM's cut on an endpoint with rules] -->|ExposedStore.SignRepoMD: Signers, one signing call| C
  A[apk's merge and cut on a request] -->|Store.Signers: Opaque signers, one merge or cut| C
  X[Hex's registry file on a request] -->|SignRegistry: Signers, one signature| C
  K[client] -->|signing-key.asc, repomd.xml.key, -/keys/| F[format route] -->|PublicBlock, key files| C
```

## Who may do what

| Operation | Permission | What changes | Event (journaled) |
|---|---|---|---|
| List the keys | `read` on the repository | nothing; the answer holds fingerprints, states, times and public certificates, never a private key; who created, promoted and retired a key only for an internal caller at the main installation's own door ([visibility.md](visibility.md#who-reads-what), Q-API-652) | none |
| Fetch `signing-key.asc` | `read` on the repository, decided on the file with no package ([R-DEB-004](../spec/formats/debian.md)) | nothing; the primary and the next certificate as one block, the SHA-256 as its ETag | none |
| Fetch RPM's `repomd.xml.key` of a root | `read` on the repository | nothing; the same bytes as `signing-key.asc` | none |
| Fetch Alpine's `-/keys/` and a key file | `read` on the repository | nothing; the list names the primary's and the next key's file, a file is one PEM public key, the SHA-256 as its ETag | none |
| Create the first key | the creation of the repository (`repositories:write-config` or project Owner) | the custody's hook generates the primary key in the creating transaction, so a repository with keys (local, virtual, a declaring format's remote) never exists without one | `repository.signing_key.created` |
| Create the first key of a preset | switching on the repository of the project `upstream` (`repositories:write-config`) | the key is made in the transaction that switches it on, once; a repository that holds a key in any state gets none, so a withheld key is never replaced unseen ([Q-REPO-249560](../spec/repositories-and-proxy.md#q-repo-249560--a-preset-gets-its-first-key-from-the-act-that-switches-it-on)) | `repository.signing_key.created`, by who switched it on |
| Create the next key (generate or import) | `manage`; a session after a recent sign-in (R-API-007) | a `next` key; the format's index is marked changed | `repository.signing_key.created` |
| Promote | `manage` | the next key becomes primary; the old primary is retired and its private key erased | `repository.signing_key.promoted` (journaled) |
| Retire the next key | `manage` | the next key is retired, its private key erased | `repository.signing_key.retired` (journaled) |
| Confirm the retirement of a withheld key | `manage` | the withheld key is retired, its private key erased | `repository.signing_key.retired` (journaled) |
| Reinstate a withheld key | `manage`; a session after a recent sign-in (R-API-007) | to `primary` when there is none, else to `next` when there is none | `repository.signing_key.reinstated` |

The permissions are declared in [api/openapi.yaml](../../api/openapi.yaml) and enforced before the handler runs; a reader or developer of
the project is refused with 403 on every change (integration test `TestR_API_089_ReadAndManagePermissions`). Only a local or virtual
repository of a format that declares keys has them, and a remote one where the format declares `remotes` (no format before Hex, Q-HEX-4):
such a remote signs what it stored after its format's checks of the upstream, so its key vouches for those checks, not for the upstream's
signature. Any other repository answers 422 `not_applicable`. The primary key cannot be retired
directly (409 `signing_key_state`), so a manager cannot leave a repository without a signing key by one call; the only road to that state is the replay
of a restore (below).

## Custody of the private key

- **Generation.** For the kind `openpgp`, Quader generates an OpenPGP v4 key, public-key algorithm 22 (EdDSALegacy) over Ed25519, with
  the system's random source, in the process that serves the request or creates the repository
  ([openpgp.Generate](../../internal/openpgp/secret.go)). Its creation time is the database's time when it is made, minus one hour, and its
  binding self-signature carries that time, so no signature Quader makes precedes its key. For the kind `rsa`, an RSA key of 4,096 bits
  from the same source ([rsa.go](../../internal/repokeys/rsa.go)); it has no creation time a client checks, and its fingerprint is the
  SHA-256 of its public part. Making such a key takes processor time, about 0.4 s of one processor at the median and up to 1.4 s on
  the development machine (2027-01-01, nine keys). At most half of a replica's processors, and at least one, make RSA keys at the
  same time, whichever project asks. A request beyond that waits for its turn, and one that ends while it waits makes no key. A
  creation keeps its turn from before its transaction to its end, for every key it makes; a next key for its own making alone
  ([Q-REPO-206130](../spec/repositories-and-proxy.md#q-repo-206130--rsa-keys-are-made-behind-one-gate-per-process)). A next key is
  generated with no transaction open, so neither a database connection nor the repository's row is held meanwhile, and its secret is
  cleared where it is not stored
  ([Q-REPO-61160](../spec/repositories-and-proxy.md#q-repo-61160--a-next-key-is-made-before-the-transaction-that-stores-it)). A
  repository's first key is generated inside the transaction that creates the repository (a preset's inside the one that switches it on),
  and that write waits for its turn before that
  transaction opens, so who waits holds no lock and no connection
  ([Q-REPO-234540](../spec/repositories-and-proxy.md#q-repo-234540--a-creation-has-the-place-of-its-first-key-before-its-transaction-opens)).
- **Sealing.** The secret key is stored in `repo_signing_keys.private_key`, sealed with the stored-secret key ring (AES-256-GCM) under the
  row's id as additional data ([data-and-secret-flow.md](data-and-secret-flow.md#the-stored-secret-key-ring)). The id is made before the
  insert, so a sealed value cannot be moved to another row or repository and still open (integration test
  `TestR_ARCH_021_APrivateKeyIsBoundToItsRow`). The column is in the sealed-column registry, so `quader admin secrets status`, the start-up
  canary and `secrets-reencrypt` cover it ([reseal.go](../../internal/repokeys/reseal.go)). A key sealed under another table does not open
here: the migration that made this table took Debian's keys as retired
([Q-REPO-641](../spec/repositories-and-proxy.md#q-repo-641--the-migration-takes-debians-keys-as-retired)).
- **Where it is opened.** Only the custody's `Signers`, called by the data port of the format that signs, and the self-test of
  `ParseSecret` at generation and import hold the plain secret. A format's code never does: it gets a signature from its data port, or,
  where its own writer takes a `crypto.Signer`, a signer that is no key type ([repokeys.Opaque](../../internal/repokeys/signer.go):
  `Public` and `Sign` alone, the key inside a closure)
  ([Q-ARCH-1503](../spec/architecture.md#q-arch-1503--a-formats-code-asks-its-data-port-for-a-signature-and-never-holds-an-opened-key)).

  | Format | What is signed | Where the key is opened | What the format's code gets |
  |---|---|---|---|
  | Debian | `InRelease`, `Release.gpg` of each suite | the data port's index build | nothing: the build runs in the port |
  | RPM | `repomd.xml` of each root | the data port's index build; `SignRepoMD` for an endpoint's cut | the signature |
  | Alpine and OpenWrt (apk) | `APKINDEX.tar.gz`, `Packages.adb` | the data port's index build; `Signers` for a virtual's merge and an endpoint's cut | `repokeys.Opaque` signers for one merge or cut, which apk's writers take |
  | Hex | `names`, `versions`, `packages/<name>` | the data port's `SignRegistry`, which signs only with the key whose PEM named the `ETag` ([Q-SIG-539](../spec/signatures.md#q-sig-539--hexs-port-signs-only-with-the-key-the-etag-named)) | the signature |

  The check `TestR_REPO_080_NoFormatHoldsAPrivateKey` ([formatkeys.go](../../internal/archtest/formatkeys.go),
  [Q-SIG-538](../spec/signatures.md#q-sig-538--the-check-refuses-key-types-the-custody-and-a-signer-from-a-port-by-type-and-name)) refuses
  a package under `internal/formats` that imports the custody; holds `*rsa.PrivateKey`, `*ecdsa.PrivateKey`, `ed25519.PrivateKey`,
  `repokeys.SigningKey` or `openpgp.Key`; carries a field `Secret`, `PrivateKey` or `Seed` of bytes; or declares a port method that returns
  a `crypto.Signer` other than apk's `Store.Signers`, whose value `TestR_APK_012_ThePortsSignersSignTheIndexesAsTheKeysDid` holds to
  `Opaque`. It holds Terraform's own keys (R-TF-008, signed by its port's `Sign`; an imported key goes from the API to the port in the port's own
  `NewKey`, never through the format's `rows`) and an Ollama remote's key (R-OLL-011, signed by its
  port's `SignTokenRequest`) the same way. Its limits are [H-4679](#h-4679--the-check-reads-types-and-names-not-what-a-value-holds).

  Signing on a request path: an Alpine virtual's merge (R-APK-018), an Alpine local's indexes cut for an endpoint with exposure rules
  ([R-APK-025](../spec/formats/alpine.md#r-apk-025--exposure-cleanup-quotas-malware-the-bastion), Q-APK-74), and RPM's `repomd.xml` of a
  root cut for an endpoint with exposure rules or for a virtual's caller who may not fill a remote member
  ([R-RPM-029](../spec/formats/rpm.md#r-rpm-029--endpoint-exposure), Q-RPM-93, Q-RPM-98); each cut once per replica and once per key in
  flight (Q-ARCH-1360). What is signed there is Quader's own rendering of what the index build published, cut by rules an administrator
  wrote and by what the members cache; the caller picks the endpoint and the directory or root, not the bytes
  ([H-4680](#h-4680--a-formats-code-can-have-bytes-of-its-choosing-signed)). The cut is signed with the key that signs the whole tree, so
  its signature does not name the endpoint
  ([H-4178](../spec/formats/rpm.md#h-4178--a-client-cannot-tell-an-endpoints-cut-from-the-whole-tree-by-its-signature),
  for apk [H-4192](../spec/formats/alpine.md#h-4192--a-client-cannot-tell-an-endpoints-cut-from-the-whole-directory-by-its-signature)).
  A Hex repository signs `names`, `versions` and `packages/<name>` on the request path, each the caller's view rendered from rows, once
  per input and replica: the replica keeps the signed file under the digest of the payload and the key, never the opened key, and a
  `304` signs nothing ([R-HEX-012](../spec/formats/hex.md#r-hex-012--the-registry-rendered-from-rows), Q-HEX-117 to Q-HEX-119; the first
  read of an input still signs, [H-4675](../spec/formats/hex.md#h-4675--the-first-read-of-an-input-signs-on-each-replica)). The secret
  is a byte slice that the API handler wipes after the call; see
  [H-735](#h-735--the-secret-key-of-an-import-and-its-passphrase-stay-in-process-memory-until-the-collector-frees-them).
- **Where it never goes.** Not into an API answer (the schema has no such member), an audit event (details hold fingerprints and states),
  a journal entry, a log line, an error text (the library's errors name a reason and never material), the configuration export, Valkey
  or a replica's disk. A key's `String`, `%v` and log value are its fingerprint. No API signs data a caller chooses: Quader is no signing
  oracle.
- **Import.** An uploaded secret key meets the kind's rules; for `openpgp` those of R-DEB-015, in the library before anything is stored: algorithm 22 over Ed25519 or
  RSA of at least 3072 bits, able to sign, not revoked, no expiry, created and bound no later than the database's time, no signing
  subkey, algorithm 27 and version 6 refused. A protected key is opened with the passphrase of the request, which is used once and not
  kept; the stored secret is the unprotected key, sealed. The cost of opening it is the key's choice, so an Argon2 protection above
  256 MiB, 8 passes or 16 lanes is refused before it runs, the key is opened outside the transaction that holds the repository's row,
  and one derivation runs at a time per process: a Maintainer cannot end an `api` replica with one import. Every refusal is 422 `signing_key_unsupported`. A fingerprint that any repository
  of any format holds in any state answers 409 `signing_key_known`, so a retired or withheld key cannot come back by import, and one key cannot serve two
  repositories.
  For the kind `rsa` the rules of R-APK-010: PKCS#1 or PKCS#8, RSA of 2,048 to 8,192 bits, a consistent key; an encrypted PKCS#8 key under
  PBES2 with PBKDF2 of at most 1,000,000 iterations and AES-CBC, its derivation one at a time per process like the Argon2 of `openpgp`;
  OpenSSL's `Proc-Type` encryption is refused.
- **Backups** carry the sealed key (export class `data`), so a restore with the key ring in escrow keeps the repository's signature
  identity ([backup-and-restore.md](backup-and-restore.md)).

## Rotation

A key change reaches a client only when its keyring file is replaced, so a rotation has an overlap in which the client can fetch both keys.
The next key is created (generated or imported) and the public block serves both certificates from the next build. What signs in the
overlap is the format's rotation model: `co-sign` (Debian, Alpine) signs every `InRelease` and `Release.gpg`, every `APKINDEX.tar.gz`
and `Packages.adb`, with the primary and the next key;
`announce` (RPM's, because its clients refuse a second signature, Q-RPM-9) signs with the primary alone. The overlap ends by a promotion (the next key becomes primary, the old key is retired and its
private key erased) or by retiring the next key. Both write a journaled event, and every key change calls the format's hook, which marks its
index changed (`change_seq` of every Debian suite, of every Alpine directory, of every RPM root, a virtual's included) and enqueues a build at
once, so the next build re-signs.
A virtual Alpine repository builds nothing: its key files are part of the key of each merge it keeps, so the next request after a key
change merges and signs with the keys now in force ([R-APK-018](../spec/formats/alpine.md#r-apk-018--virtual-merged-and-re-signed-indexes)); a
local's cut for an endpoint with rules is keyed by its key files the same way (Q-APK-74).

All changes of one repository's keys run one after the other: each starts by locking the repository row, and READ COMMITTED gives the
statement after it a fresh snapshot. Two requests that create a next key at once give one 201 and the rest 409 `signing_key_state`; two
promotions give one 200 (integration test `TestR_REPO_080_ConcurrentChangesLeaveOneNextKey`). The unique indexes (one primary and one next
key per repository, one row per fingerprint) are the second line: a violation answers 409, never 500.

What a Debian client sees at each step is the table of [R-DEB-017](../spec/formats/debian.md#r-deb-017--key-rotation-and-what-clients-see). A client
that never replaced its keyring file fails `apt-get update` after the promotion, which is the failure APT is built to show; Quader cannot
tell which clients that are ([H-621](../spec/formats/debian.md#h-621--quader-cannot-tell-which-clients-still-trust-only-a-retired-key)).
An RPM client sees the steps of [R-RPM-008](../spec/formats/rpm.md#r-rpm-008--rotation-announce-the-next-key-then-promote-it): one
whose key file is older than the promotion fails with "Signing key not found" or "Bad GPG signature" until it fetches the file again.

## The withheld state and the replay of a restore

A restore returns the database to a snapshot, so a key that was retired or replaced afterwards is live again. The journal records
`repository.signing_key.promoted` and `repository.signing_key.retired`, and the replay of a restore applies them with the rules every replay has: it
only restricts and deletes nothing. It sets the key `withheld`: it neither signs nor is served in `signing-key.asc`, and its sealed
private key stays. Only a signed entry is replayed ([backup-and-restore.md](backup-and-restore.md#the-revocation-journal)), and it is
checked against the restored database, which may hold another state than the source did:

| Entry | The restored repository holds | The replay does | Result |
|---|---|---|---|
| promoted (old A, new B) | A primary, B next | B primary, A withheld | applied |
| promoted | A primary, no B (created after the snapshot) | A withheld; the repository has no primary | applied, with a note naming the repository |
| promoted | B primary already | nothing | already in effect |
| promoted | a primary that is neither A nor B, or B withheld or retired | nothing | subject unknown |
| retired (A) | A primary or next | A withheld | applied |
| retired | A withheld or retired | nothing | already in effect |
| retired or promoted | no such key, a key of another repository, a remote without keys, a repository of a format that declares no keys | nothing | subject unknown |

A repository without a primary key publishes nothing new (the build fails with `no_signing_key`) while the generation published before
stays served, except where the replay took a file out: that index answers 503 and says that the repository has no usable signing key
([Q-ARCH-1534](../spec/architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index)). An administrator then confirms the retirement (`DELETE …/signing-keys/{fingerprint}`, which erases the private key) or
reinstates the key (`POST …/reinstate`). An entry therefore costs availability at most until an administrator acts, never a key; the
common case (a key created before the snapshot and promoted after it) is repaired by the replay itself. The entry's transaction raises
the format's index sequence and queues the build (Debian, RPM, Alpine), which the first replica runs, so no generation signed by the
withheld key is published after it; the restore's process holds no job registry and writes the declared index kind
([Q-ARCH-1512](../spec/architecture.md#q-arch-1512--the-replay-of-a-restore-queues-its-follow-up-work-as-declared-jobs)). Integration tests:
`TestR_DEB_032_ReplayOfAPromotionWithTheNewKeyPresent`, `…WithoutTheNewKey`, `…ReplayOfARetirement`, `…AMalformedKeyEntryIsSkipped`
(`repokeys`), and `TestR_DEB_032_APostRestoreReplaysAKeyPromotionWithTheCommand` (`deblocal`, through the binary).

## What this does not cover

- [H-620](../spec/formats/debian.md#h-620--a-holder-of-the-stored-secret-key-ring-and-a-database-copy-can-sign-for-every-debian-repository): a holder of the stored-secret key ring and a database copy can sign for every repository with keys.
- [H-621](../spec/formats/debian.md#h-621--quader-cannot-tell-which-clients-still-trust-only-a-retired-key): Quader cannot tell which clients still trust only a retired key.
- [H-4192](../spec/formats/alpine.md#h-4192--a-client-cannot-tell-an-endpoints-cut-from-the-whole-directory-by-its-signature): an apk client cannot tell an endpoint's cut from the whole directory by its signature.
- [H-622](../spec/formats/debian.md#h-622--a-signing-key-created-after-the-newest-backup-is-lost-by-a-restore): a signing key created after the newest backup is lost by a restore.
- [H-627](../spec/formats/debian.md#h-627--an-imported-signing-key-stays-known-to-whoever-imported-it): an imported signing key stays known to whoever imported it.
- [H-4751](backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies): whoever holds the key ring can sign a journal entry that withholds a repository's signing key at the next restore, until an administrator acts.

### H-5062 · An Alpine repository's v3 index is signed with its RSA key

Component: the signature of the v3 index ([Q-APK-4](../spec/formats/alpine.md#q-apk-4--an-rsa-4096-key-per-repository-signs-both-indexes)).
Subject: every Alpine repository that signs an index. Live. apk 3 and OpenWrt's apk would also take ECDSA P-256 there; Quader signs both
indexes with the repository's one RSA key, because the v2 index takes no curve. RSA 4096 over SHA-512 has no known weakness, and what
breaks RSA breaks the v2 index of the same repository anyway. What makes it real: a policy that forbids RSA for new signatures; nothing in
Quader switches it off for apk.

### H-735 · The secret key of an import and its passphrase stay in process memory until the collector frees them

An import arrives as a JSON string. The handler wipes the byte copy it hands to the store, and the store wipes the armored secret it
serializes for sealing, but the decoded request body and the Go strings made from it cannot be overwritten, and the module's parsed key
holds the private scalar until it is collected. A reader of the process's memory (a core dump, a debugger, a swap file on a node without
encrypted swap) can find a key that was imported, a passphrase that was sent, and the opened key of every build that is running. Live
whenever a key is imported or a build signs; real for an attacker who already reads a replica's memory, who also holds the stored-secret
key ring of that replica and so every sealed key it can open ([H-620](../spec/formats/debian.md#h-620--a-holder-of-the-stored-secret-key-ring-and-a-database-copy-can-sign-for-every-debian-repository)).

### H-765 · An imported secret key passes through the operator's browser

The screen's **Import a key** takes the armored secret key and its passphrase in two form fields and sends them once over the connection to
Quader. The page clears both fields after the answer and keeps no draft, but it cannot control the browser: the pasted text lives in the
field and in the page's memory until it is overwritten and collected, the operator's clipboard holds the key from the copy until it is
replaced, a browser extension with access to the page reads the fields, and a password manager or autofill may offer the passphrase
field to be saved (the field is `autocomplete="off"`, which not every manager honours). Live whenever the screen is used to import;
real for an operator whose browser or machine is not trusted with the signing identity of an archive. The API accepts the same
request from `curl` with the key read from a file, which keeps it out of a browser; the import is for an archive whose clients already
trust a key, so it is rare.

### H-4679 · The check reads types and names, not what a value holds

`CheckFormatKeys` reads the static types of the format packages. A `crypto.Signer` behind apk's allowed `Store.Signers` is no key type
because the port wraps it, which a unit test of the port holds, not the check; a private key passed as bytes under another field name, or
as a string, passes it; and code of the process that uses `unsafe` reads any memory, the opened keys of a running build included.
Live: no format does any of these today; run on the tree before the change that brought it, the check named Hex's `Store.Signer` and
Ollama's `rows.SignTokenRequest`; Debian's `SigningKey.Secret` and Terraform's `rows.NewKey`, which carried an imported secret as
`Armored`, were found by reading the formats, and the field rule came after (it would still not name `Armored`). Real
for a later change that hands a key to a format through a path the check does not name.

### H-4680 · A format's code can have bytes of its choosing signed

The rule keeps the key out of a format's reach, not the content: Hex's `SignRegistry`, RPM's `SignRepoMD` and apk's opaque signers sign
what the format's code hands them, while a merge or a cut runs. No API lets a caller choose the bytes, and what is signed is Quader's
rendering of rows and published indexes. Live on every request path that signs (Hex's registry, apk's merge and cut, RPM's cut); real for
a defect in a format's rendering that lets a caller steer the signed bytes, which would then carry the repository's signature.
