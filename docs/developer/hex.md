# The Hex format

Status: the leaves of the term formats are built (package HEX-2 of [hex-plan.md](../projektplan/plans/hex-plan.md)); the format itself,
its classes, the registry and the tarball come with HEX-1 and HEX-3 to HEX-13. The requirements are in
[spec/formats/hex.md](../spec/formats/hex.md).

Two facts to have in your head first:

- **Hex speaks two Erlang term forms.** The API's bodies are the binary external term format (`application/vnd.hex+erlang`), a tarball's
  `metadata.config` is terms as text. Both are untrusted, and neither is ever handed to an Erlang runtime: Quader has none.
- **The text is read as hex_core reads it, not as Erlang does** (Q-HEX-40). The clients' lexer `safe_erl_term` knows no float, comment or
  `\x` escape; a file Quader takes, a client takes, but for an atom its runtime lacks (H-4522).

## The leaves

```mermaid
flowchart LR
  body["an API body<br/>application/vnd.hex+erlang"] --> dec["etf.Decode<br/>64 KiB, 32 levels"] --> t[("etf.Term<br/>Atom, int64, string,<br/>List, Tuple, Map")]
  meta["metadata.config"] --> p["erlterm.Parse<br/>UTF-8 or Latin-1, safe_erl_term's tokens,<br/>erl_parse's terms; 128 KiB, 32 levels"] --> t
  p --> rc["erlterm.ReadConfig<br/>{&lt;&lt;key&gt;&gt;, Value} once each"]
  t --> enc["etf.Encode<br/>term_to_binary's bytes"]
```

The leaves import nothing of Quader but each other; `erlterm` returns `etf`'s terms, so a tarball's metadata and an API body are one
model.

| Leaf | File | Responsibility |
|---|---|---|
| `etf` | [etf.go](../../internal/formats/hex/etf/etf.go) | The term types, the limits, the errors, the tags of OTP 29.2 |
| | [decode.go](../../internal/formats/hex/etf/decode.go) | A body within bounds: no length past the bytes left, atoms as text, a key twice and every kind outside the subset refused (R-HEX-008, Q-HEX-42) |
| | [encode.go](../../internal/formats/hex/etf/encode.go) | `term_to_binary/1`'s bytes: the smallest integer form, a list of bytes as a charlist, maps in Erlang's term order |
| `erlterm` | [erlterm.go](../../internal/formats/hex/erlterm/erlterm.go) | `Parse`, `ReadConfig`, the text's decoding with hex_core's Latin-1 fallback (R-HEX-005) |
| | [lex.go](../../internal/formats/hex/erlterm/lex.go) | `safe_erl_term`'s tokens, its escapes and the longest match of a quoted text |
| | [parse.go](../../internal/formats/hex/erlterm/parse.go) | The terms `erl_parse:parse_term/1` makes of them; binaries with Erlang's truncation and `/utf8` |

| Question | Answer |
|---|---|
| What does each reader refuse beyond the client? | A key twice, an integer outside int64, a segment type other than `utf8`, a non-binary key of `metadata.config` (Q-HEX-41); the bounds |
| What does `erlterm` take that the client does not? | An atom the client's runtime lacks: Quader reads it as text (H-4522) |
| Why may `Encode`'s map order differ from Erlang's? | For atom keys and maps over 32 keys Erlang writes an order of its internals; no reader depends on it, and Hex's bodies key by binaries |

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit, `etf` | `TestR_HEX_008_*` (six) and `FuzzR_HEX_008_Decode` in [etf_test.go](../../internal/formats/hex/etf/etf_test.go): every shape against OTP 29.2's bytes, the retire body, Latin-1 atoms, the refused kinds, the bounds | [testdata](../../internal/formats/hex/etf/testdata/README.md): `term_to_binary/1` of 14 terms, of the Latin-1 atoms of older releases and of 10 refused terms, 2.7 KB |
| Unit, `erlterm` | `TestR_HEX_005_*` (five) and `FuzzR_HEX_005_Parse` in [erlterm_test.go](../../internal/formats/hex/erlterm/erlterm_test.go): 37 cases against hex_core 0.22.0's verdict and terms, jason's and hex_core's metadata, the bounds | [testdata](../../internal/formats/hex/erlterm/testdata/README.md): two `metadata.config` from real tarballs, one hex_core wrote, 34 written for the test; each under 2 KB |

No test runs Erlang: the escripts in each `testdata` wrote the answers once in the pinned image. The format has no kit, integration or e2e
case yet (HEX-6, HEX-13).
