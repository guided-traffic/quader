# Repository signing keys (`internal/repokeys`)

The custody of the keys that sign a format's index, for every format that declares them in its contract: the table `repo_signing_keys`,
the states, the sealing, the journal and its replay, the re-seal walk and the creation hook. The requirements are
[R-REPO-080](../spec/repositories-and-proxy.md#r-repo-080--signing-keys-of-a-repository-whose-format-signs-its-index),
[R-API-089](../spec/api-and-ui.md#r-api-089--the-signing-keys-of-a-repository) and
[R-UI-290](../spec/api-and-ui.md#r-ui-290--the-signing-keys-panel); the decision is
[ADR-692](../decisions.md#adr-692--the-format-contract-declares-a-formats-signing-keys); the security view is
[repository-signing-keys.md](../security/repository-signing-keys.md). Debian declares the kind `openpgp` ([deb.md](deb.md#signing-keys)), Alpine the kind `rsa` ([apk.md](apk.md#the-indexes-and-the-key)).

```mermaid
flowchart TB
  D["formats.Descriptor.SigningKeys<br/>{kind, rotation, remotes}"] --> W[app.bindRepoKeys]
  P["format's data port<br/>KeysChanged, RepositoryCreated"] --> W
  W -->|repokeys.Bind| B[(bindings per format)]
  W -->|RegisterCreateHook once per format| H[create hook → Last().OnCreated]
  W -->|RegisterCreatePlace once per format| R[ReservePlace, before the transaction]
  U[presetKeyHook, a preset switched on] -->|Last().OnSwitchedOn| C
  API[api/v1 signing_keys.go] --> C[Custody]
  H --> C
  BLD["format's data port<br/>build, cut, merge, SignRegistry"] -->|Signers| C
  BLD -->|"a signature, or Opaque signers (apk)"| F[format's code]
  ASC[format's signing-key.asc, -/keys/] -->|PublicBlock, List| C
  C --> K[Kind: openpgp, rsa]
  C --> T[(repo_signing_keys)]
  C -->|Format.Changed| P
  J[journal replay] -->|withhold, promote| C
```

## Files

| File | Responsibility |
|---|---|
| [kind.go](../../internal/repokeys/kind.go) | `Kind` (generate, import, fingerprint form, public block), `Owner` (the repository a key is made for, which names its key file), `Material`, `ErrRefused`, the kind registry `KindOf` |
| [openpgp.go](../../internal/repokeys/openpgp.go) | the kind `openpgp` over [internal/openpgp](../../internal/openpgp): Ed25519 generation, Debian's import rules (R-DEB-015) |
| [rsa.go](../../internal/repokeys/rsa.go) | the kind `rsa` (R-APK-010, Q-REPO-658): 4,096-bit generation, the import of PKCS#1 and PKCS#8 (PBES2 with PBKDF2 and AES-CBC, one derivation at a time), the SHA-256 fingerprint, `RSAKeyID`, `RSAKeyName` (`<repository key>-<8 hex>.rsa.pub`); `generateGate`, the process's places for keys made at once, which a kind that is `gated` shares with every other (Q-REPO-206130) |
| [place.go](../../internal/repokeys/place.go) | `gated`, and `ReservePlace`: the wait of a creation for the place of its first key, before its transaction opens; the place travels in the context ([Q-REPO-234540](../spec/repositories-and-proxy.md#q-repo-234540--a-creation-has-the-place-of-its-first-key-before-its-transaction-opens)) |
| [signer.go](../../internal/repokeys/signer.go) | `Opaque` (a `crypto.Signer` with `Public` and `Sign` alone, the key in a closure) and `OpenRSASigner`, which reads an RSA secret into it and clears the secret (Q-ARCH-1503) |
| [format.go](../../internal/repokeys/format.go) | `Format` (kind, rotation, `Remotes`, the port's `Changed` and `Created`), `Bind`, `Declared`; a repository has keys when its format is bound and it is local or virtual, or remote where the format declares `Remotes` (ADR-835) |
| [keyset.go](../../internal/repokeys/keyset.go) | `Rotation` (`co-sign`, `announce`), `Key`, `SigningKey`, and the pure state rules: what signs and what is served per model, the plans of create, promote, retire, reinstate and of the replay's two entries |
| [custody.go](../../internal/repokeys/custody.go) | `Custody`: `OnCreated`, `OnSwitchedOn` (the first key of a preset that never had one, [Q-REPO-249560](../spec/repositories-and-proxy.md#q-repo-249560--a-preset-gets-its-first-key-from-the-act-that-switches-it-on)), `List`, `PublicBlock`, `Signers`, `CreateNext`, `Promote`, `Retire`, `Reinstate`; each change locks the repository row, reads the keys `FOR UPDATE`, writes, calls `Format.Changed`, records the audit event and the journal entry in one transaction; `CreateNext` generates or opens its key before that transaction (`nextMaterial`, Q-REPO-61160), `OnCreated` generates inside the creation's, in the place `ReservePlace` put on its context, and fails without one; `Follow` makes a custody the one `Last()` returns; `New` changes nothing of the process (Q-ARCH-1497) |
| [store.go](../../internal/repokeys/store.go) | `rowStore`, the seam over the sqlc statements of [repo_keys.sql](../../internal/meta/postgres/queries/repo_keys.sql) that the unit tests replace |
| [journal.go](../../internal/repokeys/journal.go) | the replay handler of `repository.signing_key.promoted` and `.retired` (withholds, never erases) |
| [tables.go](../../internal/repokeys/tables.go) | the table's export class and `SealedColumn`, registered with the stored-secret registry |
| [reseal.go](../../internal/repokeys/reseal.go) | `Reseal`, the walk of `secrets-reencrypt` over the sealed column |
| [app/wire_repokeys.go](../../internal/app/wire_repokeys.go) | `bindProcessHooks`: binds the repository hooks of the process to a replica's ports, never to a task's or the restore's item store's; `BindReplayHooks`: the three the replay reaches (the signing-key bindings, Debian's and Hex's hooks of removed upstream keys), for the restore's commands (Q-ARCH-1511), over ports whose queue writes the declared index kinds (`jobs.DeclaredQueue`, Q-ARCH-1512); `bindRepoKeys`: binds each declaring format to its kind and port (`bindKeyFormats`), registers its creation hook and its wait (`RegisterCreatePlace`) once per process; `presetKeyHook`: the update hook that makes a preset's first key |
| [api/v1/signing_keys.go](../../internal/api/v1/signing_keys.go) | the five operations `…/signing-keys` through `SigningKeyCustody`; `signingKeyRep` names who changed a key to a caller `internalCaller` admits (Q-API-652) |
| [00296_repo_signing_keys.sql](../../internal/meta/postgres/migrations/00296_repo_signing_keys.sql) | the table, the per-kind check `repo_signing_keys_kind`, Debian's keys taken over as retired (Q-REPO-641) |
| [00300_apk_index.sql](../../internal/meta/postgres/migrations/00300_apk_index.sql) | the check's branch of the kind `rsa` (64 lower-case hex digits, no binding time, 2,048 to 8,192 bits, the key file's name) |
| [repository-signing-keys.ts](../../web/src/app/features/repositories/repository-signing-keys.ts) | the panel; its texts follow the rotation the list answers and its key file address is `signing-key.asc` below the protocol path (Q-UI-2300), which is not yet Alpine's `-/keys/` |

## How to give a format signing keys

1. Declare `SigningKeys: &formats.SigningKeys{Kind: formats.KeyKindOpenPGP, Rotation: …}` in the format's `Descriptor`, with
   `Remotes: true` only where a remote signs what it renders itself (Hex, Q-HEX-4): a remote that passes its upstream's signed index
   through has no keys. Update the contract (`go test ./internal/formats -run TestR_ARCH_025 -update-contract`).
2. Give the data port `KeysChanged(ctx, tx, repoID)` (raise the index's change sequence, enqueue a build without delay) and, if the
   format needs a step after a new repository's first key, `RepositoryCreated(ctx, tx, repoID, class)`. Pass the custody to the port
   (`Signers` for the build, `PublicBlock` for `signing-key.asc`); `bindRepoKeys` refuses a declaring format whose port lacks `KeysChanged`.
   The port signs: the format's code gets a signature (a method such as Hex's `SignRegistry`, RPM's `SignRepoMD`) or, where its own
   writer takes a `crypto.Signer`, `repokeys.Opaque` signers named in `FormatSignersAllowed` of
   [formatkeys.go](../../internal/archtest/formatkeys.go); the format never imports `internal/repokeys` (Q-ARCH-1503).
3. Serve `signing-key.asc` below the repository's protocol path; the panel names that address.
4. Add the format's cases to the integration area [repokeys](../../test/integration/repokeys) (one small case per thing it does
   differently), and the panel's render for the format.

A new kind (OpenWrt's ECDSA keys next) implements `Kind`, registers itself in `init`, adds its `formats.KeyKind`, and a migration widens
`repo_signing_keys_kind` by its branch, as `rsa` did.

## Tests

| Tier | Where | What | Time, data |
|---|---|---|---|
| unit | [custody_test.go](../../internal/repokeys/custody_test.go) | both rotation models over a fake kind and an in-memory row store: the first key, co-sign and announce signers and block, promotion, retirement, a known fingerprint, the replay, the row binding of a sealed key | 0.4 s, no I/O |
| unit | [generate_test.go](../../internal/repokeys/generate_test.go) | a next key is generated with no transaction open and once for a repeated one, not at all for a refused or ended request; an unstored secret is cleared; a costly kind's key waits for a place of its gate, a caller who gives up gets no key | milliseconds, no I/O |
| unit | [remote_test.go](../../internal/repokeys/remote_test.go), [signing_keys_test.go](../../internal/formats/signing_keys_test.go) | a remote of a test format that declares `Remotes` gets its key and rotates it, any other remote stays `not_applicable`; a repository without a key gets its first when it is switched on, one with a withheld key none; `Register` takes `Remotes` only with the class remote | milliseconds, no I/O |
| unit | [wire_repokeys_test.go](../../internal/app/wire_repokeys_test.go) | no repository the product creates switched on is of a format with keys | milliseconds, no I/O |
| unit | [rsa_test.go](../../internal/repokeys/rsa_test.go) | the kind `rsa`: a generated key verifies, the import's forms and refusals, the key id against apk's | 0.8 s, generated keys of 1,024, 2,048 and 4,096 bits |
| unit | [signer_test.go](../../internal/repokeys/signer_test.go) | `Opaque` of an RSA, ECDSA and Ed25519 key is no key type, prints no private number, signs as the key; `OpenRSASigner` clears the secret | 0.2 s, keys made in the test |
| unit | [formatkeys_test.go](../../internal/archtest/formatkeys_test.go) | no format package imports the custody, holds a private key type or a `Secret` field of bytes, or gets a `crypto.Signer` from a port method that is not allowed | the fixture 0.4 s; the tree shares the package's typed load |
| unit | [signing_keys_test.go](../../internal/api/v1/signing_keys_test.go) | the handlers over a fake custody | under 1 s |
| integration | [repokeys](../../test/integration/repokeys), [postgres](../../test/integration/postgres/repo_keys_test.go) | Debian's cases through the production composition root, a preset's key on each way to switch it on ([preset_key_test.go](../../test/integration/repokeys/preset_key_test.go)); the migration's constraints and the re-seal walk | about 20 s and 2 s |
| web unit | `repository-signing-keys.spec.ts`; `repository-detail.spec.ts` | the panel, co-sign and announce, the key file address; the panel on a remote of a format that declares `remotes` | under 2 s; 0.4 s |
