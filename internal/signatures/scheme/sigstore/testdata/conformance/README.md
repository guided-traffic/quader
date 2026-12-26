# Bundles of Sigstore's conformance suite with a key on P-384

Fetched once, on 2026-12-26, from the branch `main` of the repository `sigstore/sigstore-conformance`, whose tree that day had the hash
`c1624868f2fc2ad15a67159304d70e8d74703294`: the folders `test/assets/bundle-verify/<folder>/`. Each bundle has an entry of
the newer transparency log (hashedrekord 0.0.2) and a timestamp; each folder holds the trusted root the suite verifies it with.

| File | Bytes | SHA-256 |
|---|---|---|
| `rekor2-dsse-sha256-subject-ephemeral-p384-key/bundle.sigstore.json` (an envelope) | 5,701 | `9299db6d17dcfc13776c3ee66b4b67aacac06fee8214c7442b5a4bdcf139cff7` |
| `rekor2-dsse-sha256-subject-ephemeral-p384-key/trusted_root.json` | 6,815 | `71e01d178ea8d23d998f01bcde0ca9aa09c50d23b51e74024b54eb5296404ad8` |
| `rekor2-ephemeral-ecdsa-p384/bundle.sigstore.json` (a message signature) | 6,117 | `8788a30de86e4a04000b7968416764a9e3c8a0bba3fd9a8a777b1ee12d183825` |
| `rekor2-ephemeral-ecdsa-p384/trusted_root.json` | 12,722 | `44deb991d4bbf2150751ccee235d9810bce4434383c26d8898c1bcadbace6ed8` |
| `rekor2-server-ecdsa-p384/bundle.sigstore.json` (a message signature) | 5,027 | `81fa5951aaad8e60da5f9d890e4bb01cecc7ac55f1c6b5fac7f2074ff537fc30` |
| `rekor2-server-ecdsa-p384/trusted_root.json` | 6,815 | `42840c6880d627b4269dc7e04dca34667ded15f0d0f99eba6f998deeb75f4e3f` |

The files are kept unchanged. The artifact the suite signs was not fetched. The suite's readme states that it is licensed under the Apache
2.0 License; the tree holds no licence file of its own.
