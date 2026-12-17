# Repository signing keys (`internal/repokeys`)

The custody of the keys that sign a format's index, for every format that declares them in its contract: the table `repo_signing_keys`,
the states, the sealing, the journal and its replay, the re-seal walk and the creation hook. The requirements are
[R-REPO-080](../spec/repositories-and-proxy.md#r-repo-080--signing-keys-of-a-repository-whose-format-signs-its-index),
[R-API-089](../spec/api-and-ui.md#r-api-089--the-signing-keys-of-a-repository) and
[R-UI-290](../spec/api-and-ui.md#r-ui-290--the-signing-keys-panel); the decision is
[ADR-692](../decisions.md#adr-692--the-format-contract-declares-a-formats-signing-keys); the security view is
[repository-signing-keys.md](../security/repository-signing-keys.md). Debian is the one declaring format today ([deb.md](deb.md#signing-keys)).

```mermaid
flowchart TB
  D["formats.Descriptor.SigningKeys<br/>{kind, rotation}"] --> W[app.bindRepoKeys]
  P["format's data port<br/>KeysChanged, RepositoryCreated"] --> W
  W -->|repokeys.Bind| B[(bindings per format)]
  W -->|RegisterCreateHook once per format| H[create hook → Last().OnCreated]
  API[api/v1 signing_keys.go] --> C[Custody]
  H --> C
  BLD[format's index build] -->|Signers| C
  ASC[format's signing-key.asc] -->|PublicBlock| C
  C --> K[Kind: openpgp]
  C --> T[(repo_signing_keys)]
  C -->|Format.Changed| P
  J[journal replay] -->|withhold, promote| C
```

## Files

| File | Responsibility |
|---|---|
| [kind.go](../../internal/repokeys/kind.go) | `Kind` (generate, import, fingerprint form, public block), `Material`, `ErrRefused`, the kind registry `KindOf` |
| [openpgp.go](../../internal/repokeys/openpgp.go) | the kind `openpgp` over [internal/openpgp](../../internal/openpgp): Ed25519 generation, Debian's import rules (R-DEB-015) |
| [format.go](../../internal/repokeys/format.go) | `Format` (kind, rotation, the port's `Changed` and `Created`), `Bind`, `Declared`; a repository has keys when its format is bound and it is local or virtual |
| [keyset.go](../../internal/repokeys/keyset.go) | `Rotation` (`co-sign`, `announce`), `Key`, `SigningKey`, and the pure state rules: what signs and what is served per model, the plans of create, promote, retire, reinstate and of the replay's two entries |
| [custody.go](../../internal/repokeys/custody.go) | `Custody`: `OnCreated`, `List`, `PublicBlock`, `Signers`, `CreateNext`, `Promote`, `Retire`, `Reinstate`; each change locks the repository row, reads the keys `FOR UPDATE`, writes, calls `Format.Changed`, records the audit event and the journal entry in one transaction; `New` keeps the custody composed last for `Last()` |
| [store.go](../../internal/repokeys/store.go) | `rowStore`, the seam over the sqlc statements of [repo_keys.sql](../../internal/meta/postgres/queries/repo_keys.sql) that the unit tests replace |
| [journal.go](../../internal/repokeys/journal.go) | the replay handler of `repository.signing_key.promoted` and `.retired` (withholds, never erases) |
| [tables.go](../../internal/repokeys/tables.go) | the table's export class and `SealedColumn`, registered with the stored-secret registry |
| [reseal.go](../../internal/repokeys/reseal.go) | `Reseal`, the walk of `secrets-reencrypt` over the sealed column |
| [app/wire_repokeys.go](../../internal/app/wire_repokeys.go) | `bindRepoKeys`: binds each declaring format to its kind and port, registers its creation hook once per process |
| [api/v1/signing_keys.go](../../internal/api/v1/signing_keys.go) | the five operations `…/signing-keys` through `SigningKeyCustody` |
| [00296_repo_signing_keys.sql](../../internal/meta/postgres/migrations/00296_repo_signing_keys.sql) | the table, the per-kind check `repo_signing_keys_kind`, Debian's keys taken over as retired (Q-REPO-641) |
| [repository-signing-keys.ts](../../web/src/app/features/repositories/repository-signing-keys.ts) | the panel; its texts follow the rotation the list answers and its key file address is `signing-key.asc` below the protocol path (Q-UI-2300) |

## How to give a format signing keys

1. Declare `SigningKeys: &formats.SigningKeys{Kind: formats.KeyKindOpenPGP, Rotation: …}` in the format's `Descriptor` and update the
   contract (`go test ./internal/formats -run TestR_ARCH_025 -update-contract`).
2. Give the data port `KeysChanged(ctx, tx, repoID)` (raise the index's change sequence, enqueue a build without delay) and, if the
   format needs a step after a new repository's first key, `RepositoryCreated(ctx, tx, repoID, class)`. Pass the custody to the port
   (`Signers` for the build, `PublicBlock` for `signing-key.asc`); `bindRepoKeys` refuses a declaring format whose port lacks `KeysChanged`.
3. Serve `signing-key.asc` below the repository's protocol path; the panel names that address.
4. Add the format's cases to the integration area [repokeys](../../test/integration/repokeys) (one small case per thing it does
   differently), and the panel's render for the format.

A new kind (Alpine's `rsa`) implements `Kind`, registers itself in `init`, and a migration widens `repo_signing_keys_kind` by its branch.

## Tests

| Tier | Where | What | Time, data |
|---|---|---|---|
| unit | [custody_test.go](../../internal/repokeys/custody_test.go) | both rotation models over a fake kind and an in-memory row store: the first key, co-sign and announce signers and block, promotion, retirement, a known fingerprint, the replay, the row binding of a sealed key | 0.4 s, no I/O |
| unit | [signing_keys_test.go](../../internal/api/v1/signing_keys_test.go) | the handlers over a fake custody | under 1 s |
| integration | [repokeys](../../test/integration/repokeys), [postgres](../../test/integration/postgres/repo_keys_test.go) | Debian's cases through the production composition root; the migration's constraints and the re-seal walk | about 15 s and 2 s |
| web unit | `repository-signing-keys.spec.ts` | the panel, co-sign and announce, the key file address | under 2 s |
