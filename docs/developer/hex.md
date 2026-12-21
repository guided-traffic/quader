# The Hex format

Status: the leaves of the term formats, the registry, the names, versions and requirements and the package tarball are built (packages
HEX-2 to HEX-5 of [hex-plan.md](../projektplan/plans/hex-plan.md)); the format itself and its classes come with HEX-1 and HEX-6 to
HEX-13. The requirements are in [spec/formats/hex.md](../spec/formats/hex.md).

Two facts to have in your head first:

- **Hex speaks two Erlang term forms.** The API's bodies are the binary external term format (`application/vnd.hex+erlang`), a tarball's
  `metadata.config` is terms as text. Both are untrusted, and neither is ever handed to an Erlang runtime: Quader has none.
- **The text is read as hex_core reads it, not as Erlang does** (Q-HEX-40). The clients' lexer `safe_erl_term` knows no float, comment or
  `\x` escape; a file Quader takes, a client takes, but for an atom its runtime lacks (H-4522).
- **A registry file is signed one of two ways.** Quader's own repositories sign with one RSA key (`signature`); hex.pm signs with
  root keys, key lists and a freshness header (`signatures`), and a remote of it checks those before it stores anything (Q-HEX-3, Q-HEX-21).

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

## The registry

```mermaid
flowchart LR
  f["a registry file<br/>gzip(Signed)"] --> u["Unpack / Gunzip<br/>16 MiB, 16 signatures"] --> s[("Signed")]
  s -- "Quader's repositories" --> v1["VerifyRSA<br/>SHA-512, PKCS#1 v1.5"]
  s -- "hex.pm" --> v2["KeyLists.Verify<br/>the signing keys, the resource's prefix"]
  kl["keys/intermediate, keys/signing"] --> ul["UpdateKeyLists / LoadKeyLists<br/>root keys, threshold, versions, expiry"] --> v2
  v2 --> fr["KeyLists.CheckFreshness<br/>x-hex-freshness"]
  v1 & v2 --> p["DecodePackage / DecodeNames / DecodeVersions<br/>unknown fields kept"]
```

`registry` imports `errs`, `untrusted`, `protowire` and the standard library. Every check is a function of the files, the stored lists and
the time; the remote (HEX-8) fetches, keeps the lists, retries once after an update and checks `name` and `repository` (Q-HEX-45).

| File | Responsibility |
|---|---|
| [registry.go](../../internal/formats/hex/registry/registry.go) | The limits, the errors, the bounded `Gunzip` (Q-HEX-46) |
| [wire.go](../../internal/formats/hex/registry/wire.go) | The field reader: a field twice, a wrong wire type, a group refused; unknown fields kept as their bytes (Q-HEX-44) |
| [messages.go](../../internal/formats/hex/registry/messages.go) | `Names`, `Versions`, `Package` and their parts, written in hex_core's field order |
| [signed.go](../../internal/formats/hex/registry/signed.go) | `Signed`, `Build` and `VerifyRSA` with one RSA key, the public key's PEM forms |
| [keys.go](../../internal/formats/hex/registry/keys.go) | The key list messages, ECDSA P-256 and P-384 in their one encoding, the signature entries, the trusted root keys |
| [keylists.go](../../internal/formats/hex/registry/keylists.go) | `UpdateKeyLists`, `LoadKeyLists`, `Verify`, `Open`: hex_core's `update_key_lists/3` and `unpack_key_lists/2` |
| [freshness.go](../../internal/formats/hex/registry/freshness.go) | The `x-hex-freshness` header read as hex_core reads it, `CheckFreshness` |
| [build.go](../../internal/formats/hex/registry/build.go) | Key lists, files signed by signing keys and the freshness header, for the stub and the tests (Q-HEX-47) |
| [hexpm.go](../../internal/formats/hex/registry/hexpm.go) | hex.pm's three root keys, threshold 2, lowest key list version 3 |

| Question | Answer |
|---|---|
| Why is a file written again not always the same bytes? | Unknown fields move behind the known ones, an optional field set to its default is dropped, a packed field is written as the `.proto` declares it; hex.pm's files come out byte for byte |
| Why constant-time comparisons of public keys? | No secret is compared; one rule for every comparison of a key (R-AUTH-023's check) |
| What does the leaf not check? | The upstream's `name` and `repository`, the names and versions as strings, and where the lists are kept (HEX-8; H-4533) |

## Names, versions and requirements

`hexver` imports the standard library alone. Its rules are hex.pm's for names and Elixir 1.20.5's `Version` for the rest, ported function
by function.

| Function | What |
|---|---|
| `ValidName`, `CheckNewName`, `Reserved` | hex.pm's rule for a new name; `CheckNewName` refuses its 107 reserved names too (a publish, Q-HEX-52) |
| `ValidLegacyName` | The older names hex.pm still lists (`addressBook`, `wax_`): what a route and a remote read (Q-HEX-53) |
| `Parse`, `Compare`, `Precedence` | Elixir's `Version.parse` and `compare`; `Precedence` is hex.pm's `sort_key`, bytes in `Compare`'s order |
| `CheckRelease` | A release's version: no build metadata, a pre-release of at most 64 bytes (Q-HEX-50) |
| `ParseRequirement`, `Requirement.Match` | Elixir's lexer and `match_op?/3`; `!=`, `!` and more than 255 bytes refused (Q-HEX-51); `Match(v, false)` is Hex's `allow_pre` |

| Question | Answer |
|---|---|
| Why not `vsx/version` or another SemVer reader? | Elixir orders pre-release identifiers as Erlang orders lists, caps numbers at 14 digits, and reads `~>` without a patch |
| Why two name rules? | hex.pm still serves 17 packages of an older rule; a remote must read them, a publish must not make new ones |
| Does `Match` decide what Mix resolves? | No: it is Elixir's `Version.match?`; Hex 2.8.0's solver admits a pre-release a range covers and prefers releases (H-4600) |

## The package tarball

`tarball.Read` takes a tarball once, as a stream, and never writes a byte of it anywhere. Both tars go through `untrusted`'s reader; the
members may come in any order.

```mermaid
flowchart LR
  in["tarball<br/>16 MiB"] --> src["source<br/>counted, outer SHA-256"] --> outer["outer tar<br/>4 members, once each"]
  outer --> v["VERSION = 3"] & c["CHECKSUM"] & m["metadata.config<br/>erlterm, 128 KiB"]
  outer --> ct["contents.tar.gz<br/>10,000 entries, 128 MiB, 100:1"] --> rd["README<br/>64 KiB"]
  v & m & ct --> inner["inner SHA-256"] --> c
```

| File | Responsibility |
|---|---|
| [tarball.go](../../internal/formats/hex/tarball/tarball.go) | `Read`, the limits, the members and their bounds, both checksums, `FormatChecksum` |
| [contents.go](../../internal/formats/hex/tarball/contents.go) | The walk of `contents.tar.gz`: the client's path rule, the README, its bounds marked (Q-HEX-54, Q-HEX-55) |
| [metadata.go](../../internal/formats/hex/tarball/metadata.go) | The fields of `metadata.config` after hex_core's `normalize_metadata/1`; `Metadata.Check` against the path and `hexver` |

| Question | Answer |
|---|---|
| What if `contents.tar.gz` comes before `metadata.config`? | Its compressed bytes are held, at most the tarball's 16 MiB, and hashed once the other two are there |
| Which errors carry a bound? | Every `413`: the tarball's bytes, a member's, the unpacked bytes, the entries, the ratio, the levels of `metadata.config` (`errs.BoundOf`) |
| Does `Read` check the name and the version? | No: `Metadata.Check` does, against the path; a new package's name is the publish's to hold to `hexver.CheckNewName` |
| What does it refuse that the client takes? | A hard link and a device in `contents.tar.gz` (H-4601), more than 10,000 entries, a ratio past 100:1 |

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit, `etf` | `TestR_HEX_008_*` (six) and `FuzzR_HEX_008_Decode` in [etf_test.go](../../internal/formats/hex/etf/etf_test.go): every shape against OTP 29.2's bytes, the retire body, Latin-1 atoms, the refused kinds, the bounds | [testdata](../../internal/formats/hex/etf/testdata/README.md): `term_to_binary/1` of 14 terms, of the Latin-1 atoms of older releases and of 10 refused terms, 2.7 KB |
| Unit, `erlterm` | `TestR_HEX_005_*` (five) and `FuzzR_HEX_005_Parse` in [erlterm_test.go](../../internal/formats/hex/erlterm/erlterm_test.go): 37 cases against hex_core 0.22.0's verdict and terms, jason's and hex_core's metadata, the bounds | [testdata](../../internal/formats/hex/erlterm/testdata/README.md): two `metadata.config` from real tarballs, one hex_core wrote, 34 written for the test; each under 2 KB |
| Unit, `hexver` | `TestR_HEX_003_*` (six) and `FuzzR_HEX_003_ParseRequirement` in [hexver_test.go](../../internal/formats/hex/hexver/hexver_test.go): Elixir's verdicts, hex.pm's release and requirement rules, the names at their bounds, reserved and older | [testdata](../../internal/formats/hex/hexver/testdata/README.md): 305 cases ported from Elixir 1.20.5's `version_test.exs` and beyond, with Elixir's recorded verdict, 19 KB |
| Unit, `tarball` | `TestR_HEX_005_*` (seven) and `FuzzR_HEX_005_Read` in [tarball_test.go](../../internal/formats/hex/tarball/tarball_test.go): jason 1.4.4 with both checksums, its metadata and README; both requirement forms; the members in any order; 18 refusals; 7 bounds marked; the README's choice and cut; `Check` | [testdata](../../internal/formats/hex/tarball/testdata/README.md): hex.pm's `jason-1.4.4.tar`, 26 KB; the other tarballs built in the test, a few hundred bytes, the ratio's 1 MiB of zeros packed into about 1 KiB |
| Unit, `registry` | `TestR_HEX_004_*` (five), `TestR_HEX_016_*` (four) and `FuzzR_HEX_004_Decode` in [registry_test.go](../../internal/formats/hex/registry/registry_test.go) and [hexpm_test.go](../../internal/formats/hex/registry/hexpm_test.go): hex.pm's files read, written again and verified both ways; hex_core's encoding and its signed repository; unknown fields; the refusals and bounds; root keys made in the test | [testdata](../../internal/formats/hex/registry/testdata/README.md): hex.pm's `packages/jason`, key lists, freshness header and RSA key, 4.2 KB; hex_core 0.22.0's payloads and a signed repository, 6.7 KB |

No test runs Erlang or Elixir: the scripts in each `testdata` wrote the answers once in the pinned image. The format has no kit, integration or e2e
case yet (HEX-6, HEX-13).
