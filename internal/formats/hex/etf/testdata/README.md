# Terms as Erlang/OTP writes them

[term_to_binary.escript](term_to_binary.escript) wrote both files once, on 2026-12-21, in `erlang:29.2-slim`
(`sha256:bef861ec135904f9e0e3db5544764ae70e2b537c0ca2eb6cab24f19365497288`, `linux/arm64`, Erlang/OTP 29.2) without a network:

```sh
docker run --rm --network none -v "$PWD":/t \
  erlang@sha256:bef861ec135904f9e0e3db5544764ae70e2b537c0ca2eb6cab24f19365497288 \
  escript /t/term_to_binary.escript /t
```

| File | What |
|---|---|
| `accepted.txt` | `term_to_binary/1` of the shapes of Hex's API bodies: an error, a refused publish's `errors`, a publish's answer, `users/me`, the retire body (53 bytes: the map Hex 2.8.0's `Hex.API.Release.retire/5` builds for `mix hex.retire acme_tiny 0.1.0 security --message broken`, which hex_core 0.22.0's `hex_api:encode_body/1` encodes with the same call), every integer form, charlists, atoms, tuples, a map of mixed keys; `older_atoms_latin1` is the Latin-1 atoms Erlang wrote before OTP 26 |
| `refused.txt` | A fun, an export, a reference, a pid, a port, a float, a compressed term, an integer past int64, an improper list and a bitstring, each as OTP 29.2 wrote it; the reference and the fun carry the values of their run, so a run writes other bytes for them |

No test runs Erlang. A large big integer (`LARGE_BIG_EXT`, at least 256 bytes) is built in the test, as its fixture would pass 2 KB.
