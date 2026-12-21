# Versions and requirements as Elixir reads them

| File | What |
|---|---|
| `cases.txt` | 305 cases, one per line, tab-separated: `version`, `compare`, `requirement` and `match` with their strings. Ported from Elixir's own tests, `lib/elixir/test/elixir/version_test.exs` at the tag `v1.20.5` (commit `4a28692668be`): every case of `compare/2`, `parse/1`, `to_string/1`, the lexer, `match?/2` (`==`, `!=`, `>`, `>=`, `<`, `<=`, `~>`, `allow_pre`, `and`, `or`, `and/or`) and `parse_requirement/1`, and the doctests and the `allow_pre` table of `lib/elixir/lib/version.ex`; then cases beyond them (empty strings, `v1.0.0`, spaces, a second `+`, the 14-digit bound, `~>` at its bounds, operators Elixir does not know) |
| `elixir.txt` | Each line of `cases.txt` with Elixir 1.20.5's verdict: `Version.parse/1` (the numbers, the identifiers as `n<number>` or `s<text>`, the build, `to_string/1`), `Version.compare/2`, `Version.parse_requirement/1`, and `Version.match?/3` with `allow_pre: true` and `false`; `error` where Elixir refuses or raises |
| `elixir.exs` | The script that wrote `elixir.txt` |

[elixir.exs](elixir.exs) wrote `elixir.txt` once, on 2026-12-21, in `elixir:1.20.5-otp-29-slim`
(`sha256:26c1b699eeb46518c8782681d42d60464002f4f8edc103ae01c5321c1cf28831`, `linux/arm64`) without a network:

```sh
docker run --rm --network none -v "$PWD":/t \
  elixir@sha256:26c1b699eeb46518c8782681d42d60464002f4f8edc103ae01c5321c1cf28831 elixir /t/elixir.exs /t
```

No test runs Elixir. The one difference the tests allow is Q-HEX-51's: a requirement with `!=` or `!`, which Elixir reads with a
deprecation warning, is refused.
