# Open VSX's `.sigzip` and key of one version

Fetched once, on 2026-12-21, from open-vsx.org for `markrobbins.keybindfocus` 1.0.1 (the version's document
`https://open-vsx.org/api/markrobbins/keybindfocus/1.0.1` names both as `files.signature` and `files.publicKey`):

| File | Bytes | SHA-256 | URL |
|---|---|---|---|
| `markrobbins.keybindfocus-1.0.1.sigzip` | 976 | `dd6bd813177493726c399da78cbe97b09643982a9ceb9f2ac955dc603827293b` | `https://open-vsx.org/api/markrobbins/keybindfocus/1.0.1/file/markrobbins.keybindfocus-1.0.1.sigzip` |
| [`open-vsx-14ccb407.pem`](../../openvsxkeys/open-vsx-14ccb407.pem) | 113 | `ef5759c51be559f00443ab7d568d26304430bdd422592bfa63e6ac584bfe983b` | `https://open-vsx.org/api/-/public-key/14ccb407-4e79-41ed-be5a-6d608325c45a` |

The `.sigzip` holds `.signature.sig` (64 bytes), `.signature.manifest` (905 bytes) and an empty `.signature.p7s`, deflated, as
`ExtensionVersionIntegrityService.java` of Open VSX 1.5.0 writes them. The key is one PEM block `PUBLIC KEY` with an Ed25519
`SubjectPublicKeyInfo`.

The `.vsix` it signs is 80,864 bytes, too large to keep: SHA-256 `4f8108416fc9fc34685d178e6b5e9360df2b40a38da772c7b373bd5bf2d47f0b`, the
`package` digest of `.signature.manifest`. On 2026-12-21 `Read`, `ParseKey` and `Verify` were run once against it: the signature verified;
with one byte of the `.vsix` flipped it was `ErrMismatch`.
