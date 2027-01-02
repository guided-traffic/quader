# The Hex format

Status: the leaves of the term formats, the registry, the names, versions and requirements and the package tarball (packages HEX-2 to
HEX-5 of [hex-plan.md](../projektplan/plans/hex-plan.md)), the format with the classes local (HEX-6, HEX-7), remote (HEX-8; its
connection test, search and mirror HEX-9) and virtual (HEX-10) are built: every route, the publish and the deploy by path, the registry
rendered from rows and signed with the repository's key once per input (HEX-CACHE), `public_key`, the installs file, documentation, retirement, revert, the package's
information, copies; advisories, dependents, release lines and exposure (HEX-11) for every class; the setup, the guide and the screens
(HEX-12); the e2e set `hex` with Mix and rebar3 (HEX-13); a tarball by a signed link of the object store (HEX-14). The requirements are in [spec/formats/hex.md](../spec/formats/hex.md).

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
  meta["metadata.config"] --> p["erlterm.Parse<br/>UTF-8 or Latin-1, safe_erl_term's tokens,<br/>erl_parse's terms, token by token; 1 MiB, 32 levels"] --> t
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
the time; [the remote](#the-class-remote) fetches, keeps the lists and checks `name` and `repository` (Q-HEX-45). It reads a changed list
at the next period, not at once (Q-HEX-71).

| File | Responsibility |
|---|---|
| [registry.go](../../internal/formats/hex/registry/registry.go) | The limits, the errors, the bounded `Gunzip` (Q-HEX-46); `Limits.Charge`, which the unpacking asks before its buffer grows and a decode that answers a whole message per field (Q-HEX-170); nil charges nothing |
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
| What does the leaf not check? | The upstream's `name` and `repository`, the names and versions as strings, and where the lists are kept: the remote's part |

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
| Does `Match` decide what Mix resolves? | `Match(v, true)` does, but for the preference: Hex's solver takes a release where one fits. `Match(v, false)` is Elixir's `Version.match?` with Hex's `allow_pre: false`, which hides a version Mix would take (Q-HEX-80) |

## The package tarball

`tarball.Read` takes a tarball once, as a stream, and never writes a byte of it anywhere. Both tars go through `untrusted`'s reader; the
members may come in any order.

```mermaid
flowchart LR
  in["tarball<br/>16 MiB"] --> src["source<br/>counted, outer SHA-256"] --> outer["outer tar<br/>4 members, once each"]
  outer --> v["VERSION = 3"] & c["CHECKSUM"] & m["metadata.config<br/>erlterm, 1 MiB, 128 KiB beside files"]
  outer --> ct["contents.tar.gz<br/>10,000 entries, 128 MiB, 100:1"] --> rd["README<br/>64 KiB"]
  v & m & ct --> inner["inner SHA-256"] --> c
```

| File | Responsibility |
|---|---|
| [tarball.go](../../internal/formats/hex/tarball/tarball.go) | `Read`, the limits, the members and their bounds, both checksums, `FormatChecksum` |
| [contents.go](../../internal/formats/hex/tarball/contents.go) | The walk of `contents.tar.gz`: the client's path rule, the README, its bounds marked (Q-HEX-54, Q-HEX-55); the rules an archive's entry is held to |
| [docs.go](../../internal/formats/hex/tarball/docs.go) | `CheckDocs`: a documentation tarball by the same rules, its bounds under keys of their own (R-HEX-013) |
| [metadata.go](../../internal/formats/hex/tarball/metadata.go) | The fields of `metadata.config` after hex_core's `normalize_metadata/1`; `Metadata.Check` against the path and `hexver`; `ReadPublished`'s looser reading of a tarball the upstream published (Q-HEX-73) |

| Question | Answer |
|---|---|
| Why two bounds for `metadata.config`? | Its list `files` is read and not stored, and is what makes the file large; the other fields are kept per release, 128 KiB at most (`Limits.MetadataKept`, Q-HEX-600) |
| What if `contents.tar.gz` comes before `metadata.config`? | Its compressed bytes are held, at most the tarball's 16 MiB, and hashed once the other two are there |
| Which errors carry a bound? | Every `413`: the tarball's bytes, a member's, the unpacked bytes, the entries, the ratio, the levels of `metadata.config` (`errs.BoundOf`) |
| Does `Read` check the name and the version? | No: `Metadata.Check` does, against the path; a new package's name is the publish's to hold to `hexver.CheckNewName`. It holds every `app` to `hexver.ValidApp`; of an upstream's release `appName` ([verify.go](../../internal/formats/hex/verify.go)) leaves another one out (Q-HEX-23620) |
| What does it refuse that the client takes? | A hard link and a device in `contents.tar.gz` (H-4601), more than 10,000 entries, a ratio past 100:1 beyond 64 MiB |

## The class local

```mermaid
flowchart LR
  c["POST …/api/packages/acme_tiny/releases<br/>PUT /files/…/tarballs/acme_tiny-0.1.0.tar"] --> sp["spool<br/>16 MiB, 413 first"]
  sp --> r["tarball.Read + checkRelease<br/>422 with its field"]
  r --> a["Authorize deploy<br/>on name, version, path"]
  a --> o["ownership, shadowing"] --> cm["Commit CreateOnly<br/>same bytes 201, other 422"]
  cm --> h["OnCommit: version row,<br/>hex_releases row, audit"]
  g["GET names, versions, packages/&lt;name&gt;"] --> rows[("hex_releases<br/>joined to live items")] --> in["the input's digest<br/>payload, key, build"]
  in --> e["ETag, 304"]
  in --> rc{"rendition cache"} -- miss --> sig["registry.Build<br/>the primary RSA key"]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/hex/format.go), [routes.go](../../internal/formats/hex/routes.go), [paths.go](../../internal/formats/hex/paths.go) | The descriptor, every route of R-HEX-002 with its kind and the scheme `bare`, the path grammar and `Classify` |
| [publish.go](../../internal/formats/hex/publish.go), [deploy.go](../../internal/formats/hex/deploy.go) | The publish as Mix sends it and the `RawDeployer`: the bound before the spool, the read, the checks, the commit (R-HEX-010, R-HEX-011) |
| [hooks.go](../../internal/formats/hex/hooks.go) | `OnCommit` writes the version and the release row, or joins a documentation to its release, under the package's lock; a removal drops the row only when it is for good, a trash keeps it (Q-HEX-12), and takes the documentation along (`Cascade`); a restore joins it again (Q-HEX-67) |
| [render.go](../../internal/formats/hex/render.go), [auth.go](../../internal/formats/hex/auth.go) | `names`, `versions`, `packages/<name>` from the rows the caller may read, signed once per input (`writeSigned`); `public_key` |
| [errors.go](../../internal/formats/hex/errors.go) | The term body below `api/`, one line of text elsewhere, the challenge (R-HEX-008) |
| [routes.go](../../internal/formats/hex/routes.go), `hex.installs.get` | The empty installs file as the route's constant answer: no handler, no lookup, no credential read, the same bytes for every name (Q-HEX-113, [A path answered without a credential](formats.md#a-path-answered-without-a-credential)) |
| [docs.go](../../internal/formats/hex/docs.go) | A release's documentation: publish over the one found (`MayReplace`, Q-HEX-61), serve, delete (R-HEX-013) |
| [retire.go](../../internal/formats/hex/retire.go) | `mix hex.retire` and the platform's yank in one function; `yankText` and `retirementOf` turn the one into the other (Q-HEX-62) |
| [revert.go](../../internal/formats/hex/revert.go) | `mix hex.publish --revert`: the tarball to the trash, the documentation after it (Q-HEX-18) |
| [info.go](../../internal/formats/hex/info.go) | What `mix hex.info` prints of a package and a release, and `users/me` (R-HEX-015) |
| [copy.go](../../internal/formats/hex/copy.go) | `OnItemsCopied`: a copy decides what a publish decides, writes the source's row with its retirement and joins the documentation (R-HEX-014) |
| [rows/rows.go](../../internal/formats/hex/rows/rows.go), [store.go](../../internal/formats/hex/store.go) | The data port's values and interface |
| [formatdata/hex/store.go](../../internal/formatdata/hex/store.go) | The port over `hex_releases` and the key custody: `PublicKey` reads the primary key's PEM, `SignRegistry` opens the key for one signature and returns the signature alone (Q-ARCH-1503), `RecordPublished` the audit |

### A release after its publish

```mermaid
stateDiagram-v2
  [*] --> served: publish, copy
  served --> served: documentation published, replaced, deleted
  served --> retired: retire, yank
  retired --> served: unretire, undo the yank
  served --> trash: revert, delete (documentation too)
  retired --> trash: revert, delete
  trash --> served: restore (its retirement kept)
  trash --> [*]: purge, the version is free again
```

| Question | Answer |
|---|---|
| Who writes what? | `deploy`: publish, documentation over documentation, retire, unretire. `delete`: revert, the documentation's delete; a revert asks for it on both paths |
| Why may documentation be replaced with `deploy` when a tarball may not? | `Commit.MayReplace` names the SHA-256 found before the publish; another one stored meanwhile is a `409` (Q-HEX-61) |
| Why does a removal of a tarball take the package's row first? | A publish writes its file and then takes the row; `LockRemoval` keeps every writer in that order |
| Where do the screens get "Retired"? | `yankedWord`, `yankActs`, the yank's dialog and the page's banner, by format (Q-UI-2424) |
| Why does the yank's reason parse `security: `? | The screen edits one text, Hex has a reason and a message; the row keeps both (Q-HEX-62) |
| Where is the 140-character cut? | In what a client gets, `clientMessage`; the row holds the platform's 512 (00339) |
| Why does `retirement` of a release's information always stand there? | Mix reads a map without it as retired (Q-HEX-64) |

### The tables

[00332_hex](../../internal/meta/postgres/migrations/00332_hex.sql) adds `hex_releases`, a row per release (both checksums, the
requirements and metadata as JSON, the README, the retirement, `precedence` for Elixir's order), keyed by repository, name and version, its
tarball an item it points at (`ON DELETE SET NULL`); `hex_packages`, when a remote read a package and the fields Quader does not know;
`hex_key_lists`, the upstream's key lists as they came, the ones the next are held to. A remote's release without an item is one its
upstream lists and nobody fetched.
A trashed release keeps its row: the queries join live items, so it leaves the registry and still holds its version.

| Question | Answer |
|---|---|
| How is the registry cached? | The signed file is the replica's rendition under the digest of its input: the payload as rendered for the caller, the primary key's PEM, `renderVersion` and the toolchain (`signedInput`, Q-HEX-117). Each event that changes a row, an advisory or the key is another input; nothing is invalidated. The digest is the `ETag`, so a `304` signs nothing (Q-HEX-118). The bound is `cache.rendition_bytes`, shared with every format, least recently used out, an hour at most (Q-HEX-119) |
| When do I raise `renderVersion`? | When the bytes of one payload change: the `Signed` message, its gzip, the signature's form |
| Why may the key not change between the `ETag` and the signature? | The file would carry another key's signature under the input's `ETag`; the port's `SignRegistry` compares the opened key with the PEM read first and signs nothing (`rows.ErrSigningKeyChanged`), which `signFile` answers `503` with `Retry-After` (Q-SIG-539) |
| Why does the format never see the key? | It asks the port for the signature and builds the file (`registry.File`); the archtest `TestR_REPO_080_NoFormatHoldsAPrivateKey` refuses a key type or a `crypto.Signer` from a port method in the format (Q-ARCH-1503) |
| Why does a token without a scheme fail on a path that is no route? | The dispatcher asks the matched route for its scheme; no route, no scheme (R-HEX-007) |
| Why does `ScreenPublisher` name no route? | The screen's **Upload package** deploys by path: it reads `name` and `version` of `metadata.config` in the browser and puts the tarball at `tarballs/<name>-<version>.tar` (Q-HEX-126) |
| Why may a signed link of the object store serve a tarball, and not documentation? | `tarballClientDigest` of [routes.go](../../internal/formats/hex/routes.go): Mix and rebar3 follow the `307` without the token and refuse bytes whose SHA-256 is not the outer checksum of `packages/<name>` (the set `hex`'s case 3, [Q-HEX-57](../spec/formats/hex.md#q-hex-57--a-tarballs-route-declares-a-client-digest-once-mix-and-rebar3-show-the-check)); documentation has no checksum in the registry. The switch of R-STOR-070 stays the administrator's |

## The class remote

```mermaid
flowchart LR
  g["GET packages/jason"] --> k["keys/intermediate, keys/signing<br/>root keys, version, expiry"] --> p["packages/jason<br/>its x-hex-freshness as a first line"]
  p --> c["PrepareFill<br/>signature, freshness, name, repository"]
  c -- "a check fails" --> e["502 hex_upstream_unverified<br/>nothing stored"]
  c --> rows[("hex_packages,<br/>hex_releases")] --> s["rendered per caller,<br/>signed with the remote's key"]
  t["GET tarballs/jason-1.4.4.tar"] --> l["listed release?<br/>else 404, nothing asked"] --> f["one fetch<br/>held to the outer checksum"] --> i["InspectFill<br/>inner checksum, name, version"] --> h["the row holds the item"]
```

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/hex/remote.go) | The descriptor's facts of a remote (its `UpstreamEvidence`: the three key settings) and the adapter: the upstream's paths, the freshness line, `PrepareFill`, `OnFill` (the keys read again, `sameKeys`; a held release the upstream replaced removed through `FillEvent.DropFiles`, `replaceHeld`), the checksum announced before a tarball's fetch, the versions listed, the rows the cache's cleanup drops and, after a change of the keys, the key lists |
| [verify.go](../../internal/formats/hex/verify.go) | Each check with its sentence, the bounds marked, the verified package as rows (R-HEX-016); `readMeter` and `chargedRead`, with which every reader of a registry file charges the memory guard ([Memory of a read](formats.md)) and hands on its refusal as it is (Q-HEX-170) |
| [remote_serve.go](../../internal/formats/hex/remote_serve.go) | `packages/<name>`, tarballs and documentation of a remote; the probe of a `HEAD` |
| [fill.go](../../internal/formats/hex/fill.go) | A fetched tarball read and held to its release; the version, the row and the dependencies written with it; a documentation joined to the same version, whichever comes first (R-HEX-017) |
| [settings.go](../../internal/formats/hex/settings.go), [presets.go](../../internal/formats/hex/presets.go) | The member `hex`, its keys parsed; the preset hex.pm with its root keys |
| [catalogue.go](../../internal/formats/hex/catalogue.go) | `Search` over the upstream's verified `names`, kept as names and times for the catalogue's period (hint `hexNames`, Q-HEX-91); the lookup of a package by its exact name; a stored key list or package that no longer verifies is read anew once; the guide `hex` for an upstream without `names` |
| [mirror.go](../../internal/formats/hex/mirror.go) | `discover.Lister`: `MirrorNames` (`listing`: the upstream's `names`; `names`: the exact include patterns), `MirrorPlan` (each release's tarball, the newest first, Q-HEX-92) |
| [probe_hint.go](../../internal/formats/hex/probe_hint.go) | The connection test: `ProbeHint` (a web page, no `names`) and the own stages `keys` and `names` (`ProbeStager`, Q-HEX-90) with the checks of `verify.go` |
| [validate_hex.go](../../internal/repository/validate_hex.go) | A save refuses a remote without a key and a key that does not read |
| [formatdata/hex/remote.go](../../internal/formatdata/hex/remote.go) | The statements of [hex_remote.sql](../../internal/meta/postgres/queries/hex_remote.sql), the purge of a restore |

| Question | Answer |
|---|---|
| Why does no byte the upstream signed reach a client? | The client trusts the remote's key alone; the package is rendered from rows (Q-HEX-2). `Rewrite` is the identity and serves nothing |
| Why a line before the stored file? | `PrepareFill` sees bytes only, and the freshness is a header (Q-HEX-70) |
| What if the upstream drops a release, or the package? | A release whose tarball is stored stays listed; a package the upstream deleted is listed as it was last read (R-REPO-029) |
| What if the upstream replaces a held release? | The fill of the `Package` locks the package, removes the held tarball (its version and documentation by the storage hook), writes `proxy.upstream_replaced` and then the upstream's rows, in one transaction (Q-HEX-74, Q-HEX-108); a tarball's fill of the old file finds the new checksum in `HoldRelease` and is refused |
| What does a change of the keys drop? | The update's hook (`upstreamChanged` of [upstream_evidence.go](../../internal/app/upstream_evidence.go)) deletes every metadata entry of the remote and calls `DropDocumentRows` with `Evidence`: the packages' rows and the key lists go; the held tarballs stay (Q-HEX-110). The catalogue's keys carry the settings' values (`Repository.UpstreamEvidence`), so its search misses too |
| Why is `names` verified again for each page of a pass? | The stored file is the pass's only state: a cut pass goes on after the last name, and hex.pm's list takes 16 ms (Q-HEX-92) |
| How often does a pass ask for `names`? | Once per attempt, then after 600 s; the search asks with an `ETag` after `proxy.catalogue.cache_ttl` |
| Does the bound of `erlterm`'s quoted text ever end a read? | No: a character is visited at most twice, where the bound allows four a byte, so it carries no key of `errs`; a test shows it |

## The class virtual

One file, [virtual.go](../../internal/formats/hex/virtual.go). The core merges nothing (`Strategy` is `FirstMatch` for every path, `Merge` and
`LocalDocument` are never asked): the handlers read the members' rows at each request (Q-HEX-100).

```mermaid
flowchart LR
  rq["packages/&lt;name&gt;"] --> pl["virtualMembers<br/>Resolver.Plan: claims, pins, patterns,<br/>the caller's read, MayFill"]
  pl --> rd["read, per member<br/>local: PackageReleases<br/>remote: remoteListing"]
  rd --> dv["delivers<br/>the member's rules"] --> ch["choose<br/>rank, then position"]
  wh["Withheld<br/>found infected"] --> ch
  ch --> sh["shown<br/>the caller, on the virtual<br/>and on the member"] --> sg["advise, writeSigned<br/>the virtual's key"]
  tb["tarballs/, docs/"] --> mo["memberOf<br/>what is held, then upstreams"] --> mf["memberFile<br/>the member's own handler"]
  wr["a write"] --> wt["writeTarget"] --> loc["the local's handler<br/>on the deploy target"]
```

| Function | What |
|---|---|
| `virtualPackage` | A name's releases, each with its member; `heldOnly` asks no upstream |
| `offer`, `rank`, `choose` | The choice of R-REPO-019: a local's, a stored, a listed release, then the member's position (Q-HEX-101) |
| `shown` | The caller's permission and the endpoint's rules, after the choice: what they hide comes from no other member |
| `virtualListed`, `nameGate` | `names` and `versions`: every member's held releases, a name from the members its `packages/<name>` would ask |
| `virtualDetails` | `api/packages/…`: the held releases, each described by its member (Q-HEX-103) |
| `handleVirtualFile` | A tarball and a documentation by the member's handler; `Quader-Resolved-From`, and none on an endpoint with rules |
| `writeTarget` | Every write's request: the deploy target's, or `405 no_deploy_target` |

| Question | Answer |
|---|---|
| Why is an infected release an offer at all? | It takes its version, so that no later member's bytes stand in for it, as the member's `403` ends the core's walk |
| What does a failed remote do? | `read` falls back to what it stores and keeps the failure: `Cache-Status: quader; detail=partial`, and the answer when nobody serves what was asked |
| Why does a tarball ask the held releases first? | Any held one ranks before any listed one, so no upstream is asked for a stored file |
| Why does the information answer `404` for a rule's refusal? | Mix asks it before a publish and reads `404` as a new package |
| Who signs? | The virtual's own key, which its creation makes, as a local's does |

## What screens, scanners and endpoints know

```mermaid
flowchart LR
  rel[("hex_releases")] --> vw["view.go Describe<br/>package, dependencies, checksums"]
  rel --> fd["facts.go PutDependencies<br/>&quot;&quot; and optional"] --> ub["Used by, dependsOn"]
  osv[("the installation's OSV data<br/>Hex")] --> ad["advisories.go<br/>one advisory per CVE"]
  ad --> pk["packages/&lt;name&gt;, versions"]
  osv --> sc["findings and the block<br/>(the platform's)"]
  ex["exposure.go<br/>names, versions, a requirement"] --> rd["readable (auth.go)"] --> pk
```

| Piece | Where | Rule |
|---|---|---|
| A release's facts | `describe` of [view.go](../../internal/formats/hex/view.go) | what the publish read of `metadata.config`; links as the publisher wrote them, so a screen checks their scheme; both checksums as details; `documentation` a boolean |
| The search | `Find`, query `HexViewFind` | the description, without an index (H-4650) |
| Dependencies | `Dependencies` of [facts.go](../../internal/formatdata/hex/facts.go) | a row per requirement; whoever writes a row of `hex_releases` calls `PutDependencies` in the same transaction |
| Ranges and exposure | [dependencies.go](../../internal/formats/hex/dependencies.go), [exposure.go](../../internal/formats/hex/exposure.go) | the order alone, as Mix's solver (Q-HEX-80); the rule's `prereleases` decides on a pre-release |
| Release lines | [cleanup.go](../../internal/formats/hex/cleanup.go) | the three numbers, one line per package |
| Advisories | [advisories.go](../../internal/formats/hex/advisories.go) | `advise` for a `Package`, `withAdvisories` for `Versions`, over the releases the caller sees; nothing while the data is off or not complete, of an internal name the upstream's copies alone (Q-VULN-41140; H-4464) |

| Question | Answer |
|---|---|
| Why one advisory where hex.pm lists two? | The foundation's and GitHub's records of a CVE are one finding in Quader's report (Q-HEX-83) |
| Why does a new advisory change the `ETag`? | It is part of the payload, so of the input whose digest the `ETag` is; Mix asks again with `If-None-Match` and gets the new file |
| Why does a local repository answer none by default? | A package published to it counts as internal; `matchPublicAdvisories: always` matches it (R-VULN-010) |

## Setup, guide and pages

| Piece | Where | Rule |
|---|---|---|
| Clients | `clients` of [setup.go](../../internal/formats/hex/setup.go) | two tabs: Mix and rebar3, each configuring the repository as `hexpm` (R-HEX-022) |
| Token | `<client>.env.configure` | `export HEX_REPOS_KEY=…`, only for a private repository with a credential; Mix and rebar3 send it without a scheme |
| Mix | `mix.repo.configure` | `curl` of `public_key`, then `mix hex.repo set hexpm … --no-oauth-exchange`; never `--auth-key` or `HEX_MIRROR` (Q-HEX-9, Q-HEX-33) |
| rebar3 | `rebar3.config.configure` | the global `rebar.config` with the primary key's text from `SetupData.PublicKey`, which the API reads from the custody only for a template that names it (`setup_public_key.go`, Q-HEX-122) |
| Install, publish | `<client>.install`, `<client>.remote.install`, `mix.publish` | the deps line with `<package>` and `<version>`; the publish exports `HEX_API_KEY` on its own line (Q-HEX-125) |
| Guide | [guide.go](../../internal/formats/hex/guide.go), [guide/](../../internal/formats/hex/guide) | ten sections; the CI job's lines use `${{.TokenEnvVar}}` |
| The page's facts | [hex-facts.ts](../../web/src/app/views/packages/hex-facts.ts) | Requires (Elixir), Package details, links checked for their scheme, the requirements in order with `optional`, the documentation's path; the inner checksum a detail of the tarball (R-UI-283) |
| README | `describe` of [view.go](../../internal/formats/hex/view.go) | wiki content (`Facts.Wiki`, Q-HEX-121): the text only with `ViewReadme`, `readmeCut` with it |
| Upload | [hex-upload-dialog.ts](../../web/src/app/features/repositories/content/hex-upload-dialog.ts), [hex-api.ts](../../web/src/app/api/hex-api.ts) | an upload token, then `PUT /files/…/tarballs/<name>-<version>.tar` |
| Key file, fingerprint | `keyFiles`, `hashes` of [repository-signing-keys.ts](../../web/src/app/features/repositories/repository-signing-keys.ts) | the primary's `public_key` alone; `sshFingerprint`, the form Mix prints, as a detail (Q-HEX-124) |

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit, `etf` | `TestR_HEX_008_*` (six) and `FuzzR_HEX_008_Decode` in [etf_test.go](../../internal/formats/hex/etf/etf_test.go): every shape against OTP 29.2's bytes, the retire body, Latin-1 atoms, the refused kinds, the bounds | [testdata](../../internal/formats/hex/etf/testdata/README.md): `term_to_binary/1` of 14 terms, of the Latin-1 atoms of older releases and of 10 refused terms, 2.7 KB |
| Unit, `erlterm` | `TestR_HEX_005_*` (five) and `FuzzR_HEX_005_Parse` in [erlterm_test.go](../../internal/formats/hex/erlterm/erlterm_test.go): 37 cases against hex_core 0.22.0's verdict and terms, jason's and hex_core's metadata, the bounds | [testdata](../../internal/formats/hex/erlterm/testdata/README.md): two `metadata.config` from real tarballs, one hex_core wrote, 34 written for the test; each under 2 KB |
| Unit, `hexver` | `TestR_HEX_003_*` (seven) and `FuzzR_HEX_003_ParseRequirement` in [hexver_test.go](../../internal/formats/hex/hexver/hexver_test.go): Elixir's verdicts, hex.pm's release and requirement rules, the names at their bounds, reserved and older, an application's name | [testdata](../../internal/formats/hex/hexver/testdata/README.md): 305 cases ported from Elixir 1.20.5's `version_test.exs` and beyond, with Elixir's recorded verdict, 19 KB |
| Unit, `tarball` | `TestR_HEX_005_*` (eight) and `FuzzR_HEX_005_Read` in [tarball_test.go](../../internal/formats/hex/tarball/tarball_test.go): jason 1.4.4 with both checksums, its metadata and README; both requirement forms; the members in any order; 18 refusals; 7 bounds marked; a list of 9,000 files; the README's choice and cut; `Check` | [testdata](../../internal/formats/hex/tarball/testdata/README.md): hex.pm's `jason-1.4.4.tar`, 26 KB; the other tarballs built in the test, a few hundred bytes, the ratio's 1 MiB of zeros packed into about 1 KiB, a `metadata.config` of 414 KB and two past its bounds |
| Unit, `registry` | `TestR_HEX_004_*` (five), `TestR_HEX_016_*` (four) and `FuzzR_HEX_004_Decode` in [registry_test.go](../../internal/formats/hex/registry/registry_test.go) and [hexpm_test.go](../../internal/formats/hex/registry/hexpm_test.go): hex.pm's files read, written again and verified both ways; hex_core's encoding and its signed repository; unknown fields; the refusals and bounds; root keys made in the test | [testdata](../../internal/formats/hex/registry/testdata/README.md): hex.pm's `packages/jason`, key lists, freshness header and RSA key, 4.2 KB; hex_core 0.22.0's payloads and a signed repository, 6.7 KB |
| Unit, `hex` | `TestR_HEX_010_*`, `TestR_HEX_005_*`, `TestR_HEX_012_*` in [publish_test.go](../../internal/formats/hex/publish_test.go): the publish's answers and refusals with their fields, the bound before the spool, the registry verified and rendered twice to the same bytes | tarballs of [hextest](../../internal/formats/hex/hextest/hextest.go), about 5 KB |
| Unit, `hex` | `TestR_HEX_012_*` (three), `TestR_HEX_016_ARemotesResourceFollowsItsRows`, `TestR_HEX_019_AVirtualsResourceFollowsItsMembers` in [render_cache_test.go](../../internal/formats/hex/render_cache_test.go): the twin counts its signatures; one per input, none for a `304` or after an eviction's `304`, one per event of R-HEX-012's table, none for an unrelated change, two views two inputs, a key promoted during the read `503` | tarballs of a few hundred bytes; 0.2 s |
| Unit, `hex` | `TestR_HEX_013_*`, `TestR_HEX_014_*` (two), `TestR_HEX_015_*` (four) in [api_test.go](../../internal/formats/hex/api_test.go): the information's terms and its snippets, a retirement's body at its bounds, the yank's text both ways, the refusals of a documentation; `TestR_HEX_013_*` in [tarball_test.go](../../internal/formats/hex/tarball/tarball_test.go): its five bounds with their keys | terms and gzipped tars of a few hundred bytes; 64 KiB of one byte, zeros packed into about 1 KiB |
| Unit, `formatdata/hex` | `TestR_HEX_006_ThePortSignsARegistryResourceAsTheKeyDid` in [sign_test.go](../../internal/formatdata/hex/sign_test.go): the file signed through the port is the file the key itself signed, byte for byte; the secrets cleared; another key's PEM and no key refused | two RSA keys of 2,048 bits made in the test; about 0.05 s |
| Unit, `hex`, `formatdata/hex` | `TestR_HEX_024_*` in [advisories_test.go](../../internal/formats/hex/advisories_test.go), [view_test.go](../../internal/formats/hex/view_test.go) and [facts_test.go](../../internal/formatdata/hex/facts_test.go): two records of one CVE as one advisory, the releases they affect, when none is answered, a release's facts, the dependencies | [testdata/osv](../../internal/formats/hex/testdata/README.md): the foundation's and GitHub's record of `CVE-2026-8468`, 5.6 and 4.9 KB |
| Kit | `TestR_HEX_001_Conformance` and `FuzzR_ARCH_028_Match` in [conformance_test.go](../../internal/formats/hex/conformance_test.go), over an in-memory twin of the port ([mem_test.go](../../internal/formats/hex/mem_test.go)) | the same |
| Unit, the remote | `TestR_HEX_016_*`, `TestR_HEX_017_*` and `TestR_REPO_065_WhatAProbeOfHexIs` in [remote_test.go](../../internal/formats/hex/remote_test.go) and [remote_held_test.go](../../internal/formats/hex/remote_held_test.go): each failed check stores nothing, hex.pm's `packages/jason` served under Quader's key, a tarball held to its release, a replaced release removed and recorded, a fill checked with other keys refused, the key lists dropped after a change of the keys; `TestR_HEX_016_ARemotesKeysAreRequiredAndRead` in [validate_hex_test.go](../../internal/repository/validate_hex_test.go) | the registry's fixtures and `hextest`'s signer |
| Unit, the remote's test, search and mirror | `TestR_HEX_018_*` in [probe_hint_test.go](../../internal/formats/hex/probe_hint_test.go) (each hint, each stage's pass and failures) and [mirror_test.go](../../internal/formats/hex/mirror_test.go) (the search's order, a lookup whose stored copy lost its key, the pages, the plan); `TestR_HEX_018_NamesReadOneByOne` in [registry_test.go](../../internal/formats/hex/registry/registry_test.go) | lists of three to five names, signed by `hextest` |
| Kit, the remote | the same test's fixtures in [remote_conformance_test.go](../../internal/formats/hex/remote_conformance_test.go) | an upstream in memory |
| Stub | [hexstub](../../test/hexstub/stub.go): a Hex repository on TLS that counts its requests, signed with keys made for the run; a fault breaks one check | releases of about 5 KB |
| Unit, `test/hexstub` | `TestR_HEX_027_TheE2EStubServesItsPackageAndItsControl` in [stub_test.go](../../test/hexstub/stub_test.go): the e2e stub's package without a publication time, its control API (root keys, replace, reset) behind its token | one package of a few hundred bytes in two builds; 0.6 s |
| Integration | `TestR_HEX_016_And_R_HEX_017_ARemoteReadsAHexRepository` in [hexremote](../../test/integration/hexremote/remote_test.go): one read per period, a tarball once, a held release, a changed tarball, a `HEAD`, eight broken checks, an upstream with one key, a release the upstream replaced, the purge of a restore, a change of the keys | six packages; about 8.5 s |
| Integration | three cases of the same test in [catalogue_test.go](../../test/integration/hexremote/catalogue_test.go): the connection test over the stub, a mirror pass of two patterns, a search and a lookup | the same packages; about 1.5 s |
| Unit, the virtual | `TestR_HEX_019_*` (three), `TestR_HEX_020_*` and `TestR_REPO_065_WhatAProbeOfHexIsThroughAVirtualRepository` in [virtual_test.go](../../internal/formats/hex/virtual_test.go): each member's part in the choice, a remote that fails, the lists, every write without a deploy target; its `exposedVirtual` is the kit's case of an endpoint | a local and two remotes in memory, tarballs of a few hundred bytes; 0.2 s |
| Integration | `TestR_HEX_019_And_R_HEX_020_OneRegistryOverALocalAndARemote` in [hexvirtual](../../test/integration/hexvirtual/virtual_test.go): each release and its bytes from its member under the virtual's key, a claimed name, a member and a name the caller may not read, an infected release, a remote that is down, every write on the deploy target | four releases of the stub and five tarballs; about 3 s beside the installation |
| Integration | `TestR_HEX_006_To_R_HEX_012_ALocalRepository` in [hexlocal](../../test/integration/hexlocal/repository_test.go): Mix's request, every refusal, the deploy, the credentials, the key of each repository, the trash, a reader of one name, a resource signed once per input (the rendition cache's misses in `/metrics`) | the same; about 6 s |
| Integration | [docs_test.go](../../test/integration/hexlocal/docs_test.go) (`TestR_HEX_013_*`): documentation published, served, replaced, deleted and gone with its release; [retire_test.go](../../test/integration/hexlocal/retire_test.go) (`TestR_HEX_014_R_HEX_015_*`): a retirement in the next `Package`, the platform's yank, revert and restore, the information, copy and move with documentation | the same tarballs and a documentation of two pages under 2 KB; about 0.4 s and 0.9 s beside the repositories they create |
| Integration | [scan_test.go](../../test/integration/hexlocal/scan_test.go) (`TestR_HEX_024_R_HEX_025_*`): a finding and the registry's advisories on a replica with Quader's data and none on one without, the version's facts, the search, dependents, an endpoint's requirement with and without pre-releases | eight tarballs of about 5 KB, two advisories; the subtests 0.4 s, a second replica |
| Unit, setup | `TestR_HEX_022_Snippets` and `TestR_HEX_022_TheGuideGivesACIJobItsLines` in [setup_test.go](../../internal/formats/hex/setup_test.go): every class in four modes (private, public, credential mode none, no primary key), each snippet's exact text, no forbidden flag or variable; `TestR_HEX_022_TheSetupWritesThePrimaryKey` in [setup_public_key_test.go](../../internal/api/v1/setup_public_key_test.go); `TestR_HEX_006_TheFingerprintIsTheOneMixPrints` in [rsa_test.go](../../internal/repokeys/rsa_test.go) | strings and hex.pm's 451-byte key; under 0.1 s |
| Web unit | [hex-facts.spec.ts](../../web/src/app/views/packages/hex-facts.spec.ts), [hex-api.spec.ts](../../web/src/app/api/hex-api.spec.ts), [hex-upload-dialog.spec.ts](../../web/src/app/features/repositories/content/hex-upload-dialog.spec.ts), one case each in `repository-content.spec.ts` and `repository-signing-keys.spec.ts` | metadata literals and tars of a few hundred bytes |
| Renders | `hex-*`, `setup-hex-*`, `package-hex`, `package-version-hex-*`, `repository-settings-hex` of [screens.ts](../../web/e2e/renders/screens.ts) over the seed of [hex.ts](../../web/e2e/renders/hex.ts) | seven releases of about 5 KB; the remote `hex-cache` fetches one of a source the seed deletes after |
| e2e | [test/e2e/hex_test.go](../../test/e2e/hex_test.go): Mix and rebar3 in their pod against a virtual over a local and a remote of the stub in the cluster ([e2e.md](e2e.md#the-hex-tests)) | `acme_hello`, which Mix builds, and the stub's `tiny` in two builds, a few hundred bytes each; one tarball of 5 KB for the signed link |

Below the e2e tier no test runs Erlang or Elixir: the scripts in each `testdata` wrote the answers once in the pinned image.
