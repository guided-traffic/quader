# metadata.config as hex_core reads it

| File | Origin |
|---|---|
| `cases/jason-1.4.4.config` (854 bytes) | The `metadata.config` of hex.pm's `tarballs/jason-1.4.4.tar` (outer SHA-256 `c5eb0cab…`), fetched once on 2026-12-20; the older requirement form |
| `cases/acme_tiny-0.1.0.config` (445 bytes) | The `metadata.config` `mix hex.publish package` of Mix 1.20.5 with Hex 2.8.0 wrote on 2026-12-20 in `elixir:1.20.5-otp-29-slim` (`sha256:26c1b699eeb46518c8782681d42d60464002f4f8edc103ae01c5321c1cf28831`) for a test package (outer SHA-256 `c8d560ea…`) |
| `cases/hex_core-create.config` | What `hex_tarball:create/2` of hex_core 0.22.0 writes for the map in [hex_core.escript](hex_core.escript), the call of `mix hex.build`: the newer requirement form, a UTF-8 binary with escapes, a binary of bytes |
| `cases/ok-*`, `bad-*`, `strict-*`, `lax-*`, `kv-*` | Written for the test: every token, escape, binary segment and container hex_core's reader takes, the forms it refuses, the bounds and forms this reader refuses beyond it, the atom it reads as text, the key-value check |
| `hex_core.txt`, `etf/*.etf` | hex_core 0.22.0's verdict on each case, and for each case whose terms it read `term_to_binary/1` of them |

[hex_core.escript](hex_core.escript) wrote `cases/hex_core-create.config`, `hex_core.txt` and `etf/` once, on 2026-12-21, in
`erlang:29.2-slim` (`sha256:bef861ec135904f9e0e3db5544764ae70e2b537c0ca2eb6cab24f19365497288`, `linux/arm64`, Erlang/OTP 29.2) without a
network, with the source of hex_core 0.22.0 (hexpm/hex_core, commit `e15d3a2e3ad6`) in `/hex_core`:

```sh
docker run --rm --network none -v <hex_core>:/hex_core:ro -v "$PWD":/t \
  erlang@sha256:bef861ec135904f9e0e3db5544764ae70e2b537c0ca2eb6cab24f19365497288 sh -ec '
    mkdir /tmp/ebin
    erlc -o /tmp/ebin /hex_core/src/safe_erl_term.xrl && erlc -o /tmp/ebin /tmp/ebin/safe_erl_term.erl
    erlc -DTEST -I /hex_core/src -o /tmp/ebin /hex_core/src/*.erl
    ERL_FLAGS="-pa /tmp/ebin" escript /t/hex_core.escript /t'
```

No test runs Erlang.
