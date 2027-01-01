# Cosign's older layout

What the pinned cosign (`E2E_OCICLIENTS_COSIGN_IMAGE` of [versions.env](../../../../../tools/versions.env)) writes with
`--new-bundle-format=false`, recorded on 2027-01-01 against a registry without a network, with a key made for the recording and thrown
away. `TestR_SIG_063_CosignsOlderLayoutIsAnAttachmentOnceItsLayersAreRead` reads the files.

| File | What |
|---|---|
| `signature.json` | the manifest `cosign sign` pushes to the tag `sha256-<hex>.sig`: an image config, one simple-signing layer |
| `signature-layer.json` | its layer, the signed payload |
| `attestation.json` | the manifest `cosign attest` pushes to the tag `sha256-<hex>.att`: an image config, one DSSE layer |
| `attestation-layer.json` | its layer, the envelope |
