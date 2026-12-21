# Registry files of hex.pm and of hex_core

## hex.pm

Fetched once from `https://repo.hex.pm` on 2026-12-21 at 02:15:01 UTC, one request each; `fetched` in the tests is that time, at which
the key lists and the freshness header are valid.

| File | URL | Bytes | SHA-256 |
|---|---|---:|---|
| `packages_jason` | `https://repo.hex.pm/packages/jason` | 2,275 | `f53c4834a4b7058ae206171ea58e247efb12fb684d7689d8715e7e0af0c2e451` |
| `packages_jason.freshness` | that response's `x-hex-freshness` header (`expires=1797903364`) | 235 | `906ee27e1bf7903ff89e324c8db0d25cbb398e4d5fb78de287fca7193c0102aa` |
| `keys_intermediate` | `https://repo.hex.pm/keys/intermediate` | 775 | `9725f6261f9b8716b57f28720d77d6ac96abb2a864742871f40acf614b0edef0` |
| `keys_signing` | `https://repo.hex.pm/keys/signing` | 418 | `2af3c4baa1d56783105302b6d0b189fb095acd381c5b363bcc706e0f21d81bae` |
| `public_key.pem` | `https://repo.hex.pm/public_key`, the RSA key of clients set up before root keys | 451 | `2d05e7aeaac9ce842ece26c81ad0fb53a70dfb233a7793cc44be29dc58982da6` |

## hex_core

[hex_core.escript](hex_core.escript) wrote `hex_core.txt` once, on 2026-12-21, in `erlang:29.2-slim`
(`sha256:bef861ec135904f9e0e3db5544764ae70e2b537c0ca2eb6cab24f19365497288`, `linux/arm64`) without a network, with hex_core 0.22.0's
`src/hex_pb_{names,versions,package,signed}.erl`, `hex_registry.erl` and `hex_core.erl` (commit `e15d3a2e3ad6`) compiled into `ebin`:

```sh
docker run --rm --network none -v "$PWD":/w -w /w \
  erlang@sha256:bef861ec135904f9e0e3db5544764ae70e2b537c0ca2eb6cab24f19365497288 \
  sh -c 'erlc -o ebin -I src src/*.erl && escript hex_core.escript /w/ebin golden /w/hex_core.txt'
```

| Line | What |
|---|---|
| `package`, `names`, `versions` | `hex_registry:encode_package/1`, `encode_names/1`, `encode_versions/1` of the messages the tests build too: two releases, dependencies optional and with an `app`, a retirement, an advisory with severity, score and alias |
| `chain_*` | A repository with root keys made in that run: three root keys (two P-384, one P-256) of which two sign `keys/intermediate`, a P-256 intermediate key, a P-384 signing key, a P-256 freshness key and a 2,048-bit RSA key; the `package` signed by the signing key and the RSA key (`build_package/3`), its freshness header (`build_freshness/3`), `chain_now` the run's time |

No private key is kept. The other direction was run once, not as a test: on 2026-12-21 a program wrote a package signed by this
package's `Build` with a 4,096-bit RSA key and a repository with root keys made by its builders; the escript's `check` mode answered
`ok` for `hex_registry:unpack_package/4` with the RSA key, `update_key_lists/3` with a threshold of 2, `decode_and_verify_signatures/3`
and `check_freshness/4`, and `{error,bad_signature}` for the package checked as `names`.
