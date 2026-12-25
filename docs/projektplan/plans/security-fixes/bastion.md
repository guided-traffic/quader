# Security fixes · The Bastion: unbounded keys, a pinned stale document, the catalogue batch read

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


Everything below was read at `089f8c4ae3`. No build, no test and no request was run. Neither the pinned interface text
(`internal/bastion/iface/testdata/interface.txt`) nor the interface version (33) changes in any package of this group. No package
touches Linux-only network code, a migration, the chart, the web application or an image.

## Verdicts

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-031 | holds | `internal/bastion/engine/entries.go` (`computeKey`, `keyFor`), `answerstore.go:59, 154, 165, 189, 377-390`, `engine.go:228, 250-253, 337-342`, `lru.go` | Wider than the report in two points. The key also holds the values of the learned `Vary` headers, not only the request target. The kept values grow with the caller's input too: a kept 403 or 404 holds a body up to 64 KiB, and a problem's `instance` is the request path (`internal/errs/problem.go:225`). The proposed limit of 8 KiB on the target would refuse legal paths: a path may have 4,096 decoded bytes (`internal/repository/path.go:16`), 12,288 percent-encoded |
| SR-032 | holds | `internal/bastion/engine/forward.go:206-239`, `internal/bastion/mainclient/client.go:636-665`, `internal/formathost/remote.go` (`modeOf`, `onlyIfCached`), `internal/proxy/metadata.go` (step 5), `internal/api/bastionmark/mark.go` (`classOf`) | Two deny lists that differ from each other; neither names `Cache-Control` or `Pragma` |
| SR-033 | holds | `internal/api/v1/bastion_catalogue_api.go:108-175`, `internal/bastionmain/catalogue/store.go:414`, `internal/meta/postgres/queries/bastion_catalogue.sql:109-113` | In addition: documentation documents are loaded and dropped while `docs` is off, and the answer is built in a second buffer before it is written |
| SR-150 (rider) | holds | `entries.go:100-106` (`saveEntry` cuts the key at the first NUL byte), callers `fill.go:35, 259`, `forward.go:587, 656` | The marks of a grant and of a Xet source hold a NUL byte themselves |
| SR-151 (rider) | holds | `internal/api/rawfiles/index.go:54` | The listing chooses HTML or JSON by `Accept` and sets no `Vary` |
| SR-152 (rider) | holds | `internal/bastion/gui/badges.go` (`badgeAddresses`, `badgeQuery`, `badgeStates`) | |
| SR-153 (rider) | holds | `forward.go:270` (`process`), `:519-570` (`onPrivate`), `readflow.go` (`fromAnonymousCopy`) | |
| SR-154 (rider) | holds | `forward.go:530-546`, `readflow.go` (`fromEntry`), `answerstore.go` (`answerVal`), `internal/bastionmain/feed.go` (`noFeedEntry`) | By reading only. The precondition (a document whose anonymous and full renditions are equal first and differ later) was not run |
| SR-156 (rider) | holds | `internal/httpserver/chain.go:320` (`RefuseLoops`), `internal/proxy/flight.go:260`, `metadata.go` (`metadataAnswer`) | Its first recommendation, dropping `Via`, would cost the loop detection through a Bastion (R-REPO-025) and widen H-2511; see the decision in SRF-BASTION-1 |

## Packages

### SRF-BASTION-1: A request header of one caller no longer decides which version of a document a Bastion serves to everyone else

- **Findings:** SR-032 (riders: SR-156, SR-151, SR-153, SR-154, SR-150)
- **Size:** M (up to a day). The allow list, the kit's duty and the documentation are half of it; the riders are a few lines each in
  the same functions. If it runs over, SR-150, SR-153 and SR-154 are the part to cut off: they land alone as a second change of the
  same files, after this one.
- **What is built:** Rule: a forward of a Bastion is the Bastion's own request. It carries the caller's credential and the few
  headers a read route answers by, and nothing else; and what a Bastion keeps is keyed by, and bound to, what the main installation said.
  1. **One allow list in place of two deny lists.** `mainclient` exports the list and applies it in `HTTPClient.forwardRequest`; the
     engine's `stripRequest` and `mainclient.stripped` go. The engine keeps what is its own decision: the method, the dropped
     credential of an anonymous registry token, the body. The list, from a grep of every request header a read route of the main
     installation reads:

     | Header | Why it is forwarded |
     |---|---|
     | `Authorization` | the caller's credential (Q-BAS-7) |
     | `Accept`, `Accept-Encoding` | choose the form; named in `Vary` |
     | `Content-Type`, `Content-Encoding` | only with a body (`readWithBody`) |
     | `SymbolChecksum` | a NuGet symbol file; named in `Vary` |
     | `Sec-Fetch-Mode`, `Sec-Fetch-Dest` | choose the challenge of a 401 only |
     | `Npm-Command`, `Npm-Session`, `X-Nuget-Session-Id` | fields of the request log only (R-NPM-005, R-NUGET-002) |
     | `Via` | reduced to the loop marks, see 3 |

     A name listed in the caller's `Connection` is still dropped. `Cache-Control`, `Pragma`, `Want-Repr-Digest` and every unknown
     header no longer pass. `User-Agent` does not reach the main installation today either.
  2. **The conformance kit holds the list.** Kit check 12 fails a format whose answer names in `Vary` a header a Bastion does not
     forward (`formattest.ForwardedHeaders()`), with a parity test in the engine as `TestR_BAS_099_TheKitKnowsTheHeadersABastionPasses`
     does for the response side. The test format's option `VaryUserAgent` moves to a forwarded header.
  3. **SR-156, the loop mark.** The Bastion passes on only the well-formed loop marks (`hopmark.Parse`), no other `Via` entry. At
     the main installation the marking stage gives the class `pass` to every document and every 404 it answers to a request that carries
     the installation's own mark (`hopmark.Self.Refuse` on the request's context): such an answer may be a stored copy whose refresh
     was refused as a loop, so it is nobody's to share. An artifact keeps its class, its bytes are content-addressed.
  4. **SR-151.** `rawfiles.index` sets `Vary: Accept` before both branches.
  5. **SR-153.** A private `200` teaches its `Vary` names as a shared one does, before the copy is kept; a copy whose `Vary` the
     Bastion cannot key on is not kept. A private answer only adds names to those known for a target and never removes one, and a
     `304` teaches nothing: a `304` without `Vary` must not unlearn what the `200` taught.
  6. **SR-154.** The URL answer of a document records the SHA-256 the `304` confirmed. `fromEntry` lets a URL answer serve a document
     entry only while the entry has that SHA-256; an artifact works as today. A private `200` for the key drops the URL answer.
     `followFill` already draws this line between artifacts and documents.
  7. **SR-150.** `saveEntry` is given the base key instead of searching for the first NUL byte, and writes the second entry only when
     the full key is longer than the base key.
- **Decisions:** (both for the development agent, decided by the recommendation)

  *Which headers go to the main installation?*

  | Option | For | Against |
  |---|---|---|
  | (a) Add `Cache-Control`, `Pragma` and `Via` to both deny lists | Two lines | The next header a route learns to read is open again; SR-032 and SR-156 are already two cases of one cause; two lists stay |
  | **(b) An allow list in the Bastion, held to the formats by the kit (recommended)** | Closes the class; the precedents are `bareTokenFormats()` and `passedHeaders()`, both lists of the Bastion that a test holds to the formats | A format that needs a new request header changes the Bastion's list as well; the kit says so at once when the header is in `Vary` |
  | (c) A member of the handshake's format table | The Bastion holds no list of its own | Interface version 34, both OpenAPI files and the builtin table, for one format's header |

  *What happens to the loop mark?*

  | Option | For | Against |
  |---|---|---|
  | (a) Drop `Via` | One line | R-REPO-025 says Quader's own hops pass the mark on. A remote whose `url` leads through a Bastion back to its installation would end at the read timeout instead of at its second hop: H-2511 gains a case that Quader itself causes |
  | (b) Forward it, and keep nothing of a request that carries any mark | The Bastion alone changes | Another installation's remote marks every request, so the most natural client of a public Bastion would never fill its cache |
  | **(c) Forward the marks; the main installation marks the answer to its own mark `pass` (recommended)** | Loops are still found, a foreign mark still fills the cache, and a forged own mark changes only its sender's answer | One option in the marking stage |
  | (d) The Bastion refuses the loop itself | Ends a hop earlier | It has to be told the installation's mark: a new member of the handshake |
- **Where:** `internal/bastion/mainclient/client.go` (`stripped`, `forwardRequest`); `internal/bastion/engine/forward.go`
  (`stripRequest`, `forwardRequest`, `process`, `onPrivate`, `putURL`, `storeDocument`), `readflow.go` (`fromEntry`), `entries.go`
  (`learnVary`, `saveEntry`), `fill.go` (the two callers of `saveEntry`), `answerstore.go` (one field of `answerVal`);
  `internal/hopmark/hopmark.go` (render parsed marks); `internal/api/bastionmark/mark.go` (`marking`, one option) and
  `internal/app/wire_bastion.go`; `internal/api/rawfiles/index.go`; `internal/formats/formattest/checks_shared.go`,
  `checks_bastion.go`, `testformat/format.go`
- **Tests:** all unit, bytes of data, milliseconds; no CI leg gains a second.
  - `mainclient`: a request with every header of the list and with `Cache-Control`, `Pragma`, a foreign `Via` entry, a loop mark, an
    unknown header and a name listed in `Connection` arrives with the list and the mark alone. This replaces the header cases of
    `TestR_BAS_021_AMissIsForwardedWithTheCallersCredentialAndTheListedHeaders`, whose expectation of `User-Agent` goes.
  - `engine`: the parity with the kit's list; two anonymous reads of a private document with two `Accept` values give two bodies; a
    private answer with `Vary: Authorization` keeps nothing; after a private `304` on one entry and a full reader's new `200`, the next
    anonymous read sends a conditional request; a grant's fill leaves no entry at the plain path.
  - `bastionmark`: a document answered to a request with the own mark is `pass`, with a foreign mark `shared`, an artifact stays `artifact`.
  - `rawfiles`: both forms carry `Vary: Accept`.
  - `formattest`: the test format with a `Vary` a Bastion does not forward fails check 12.
- **Gate:** `conventions`, `bastion`, `bastioncache`, `bastioniface`, `bastionshared`, `files`, `proxy`; the kit runs with
  `go test ./internal/formats/...`
- **Docs:** `docs/spec/bastion.md`: R-BAS-021 (the bullet "Request" becomes the list), R-BAS-013 (class `pass` for the own loop
  mark), R-BAS-018 (names learned from a private answer), R-BAS-020 and R-BAS-023 (a document's URL answer is bound to its SHA-256),
  R-BAS-058 (check 12's duty), two new Q-BAS blocks; `docs/spec/repositories-and-proxy.md` R-REPO-025 (a Bastion passes the marks on);
  `docs/security/bastion.md` ("What the request flow enforces"); `docs/developer/bastion.md` and `docs/developer/formats.md` (check 12,
  "a route that reads a new request header"). H-2511 and H-2512 stay as they are; H-2292 and H-2351 stay. No manual page changes: nothing
  a user sets or sees is different.
- **Depends on / collides with:** SRF-BASTION-2 shares `answerstore.go`: this one first. Another group that changes
  `internal/api/rawfiles/index.go` or the kit's `checks_shared.go` shares one hunk each. None of the builders at work, and not KEY-LIST.
- **For the owner:** none. His decision Q-BAS-7 (the caller's credential, the main installation decides) is untouched.

### SRF-BASTION-2: The memory of a Bastion no longer grows with the length of the addresses it is asked for

- **Findings:** SR-031 (riders: SR-152)
- **Size:** M (up to a day). The code is small; every store's tests and the documented figures move with it.
- **What is built:** Rule: no store in a replica's memory holds a caller's string as its key, and every store whose values a caller
  can make larger has a bound in bytes beside its bound in entries.
  1. `lruCache` hashes its keys itself (SHA-256, 32 bytes). That covers `answers.mem`, `neg`, `priv`, `vary`, `volatile` and `noOffer`
     at one place, and a store added later cannot repeat the finding. The shared records are already named by a hash of the same string
     (`hashKey`); `dropWhere` then takes the record's name from the key it is handed instead of hashing again.
  2. `answers.mem` and `neg` get a byte bound. The cost of an entry is a fixed overhead plus the kept body, the kept headers and the
     strings of the value. `privPut` counts its headers as well, which it leaves out today.
  3. `janitor` drops negative entries past `negative_period` and expired `noOffer` entries, as it does for the answers.
  4. The flights (`checks`, `fetches`) stay as they are: they are bounded by the requests in flight.
  5. **SR-152.** `badgeQuery` answers the "not found" picture for a repository, package, version or path longer than the
     catalogue's own bounds (`iface.MaxCatalogueSegmentBytes`, `iface.MaxCataloguePathBytes`): the catalogue cannot hold such a name. The
     marker for an unknown address stays, because reading the catalogue again for each request costs CPU (H-2326).
- **Decisions:** (both for the development agent, decided by the recommendation)

  *How is the key bounded?*

  | Option | For | Against |
  |---|---|---|
  | (a) Refuse a long target with `414` | The reviewer's proposal; also limits the access log | Below 12,288 bytes it refuses legal paths; above it the sum is still large; a new error code, and the kept bodies stay uncounted |
  | **(b) Hash the key in `lruCache` and bound the values in bytes (recommended)** | Closes keys and values, refuses nothing, one place | One SHA-256 per lookup, well below the cost of the request around it |

  *Where does the byte bound come from?*

  | Option | For | Against |
  |---|---|---|
  | (a) A new setting beside each entry bound | Tunable | Two settings nobody asked for |
  | **(b) Derived from the entry bound, 1 KiB per entry, at least 1 MiB (recommended)** | No setting; an operator who raises the entries raises both; about 200 MiB for the answers and 100 MiB for the negative entries at the defaults, within the chart's 2 GiB limit | An installation with unusually large refusals keeps fewer entries |
  | (c) A constant | Simplest | Contradicts an entry bound an operator raised |
- **Where:** `internal/bastion/engine/lru.go`, `answerstore.go` (`newAnswerStore`, `put`, `fromShared`, `dropWhere`, `negPut`,
  `negFromShared`, `privPut`), `engine.go` (`New`, `janitor`); `internal/bastion/gui/badges.go` (`badgeQuery`)
- **Tests:** all unit, milliseconds.
  - `lruCache`: a key of 60 KiB is held as 32 bytes, and two different keys stay two entries. Kilobytes.
  - Answers and negative entries: with the byte bound lowered to a few KiB, entries with bodies of 1 KiB keep the sum below it, and
    the least recently used goes first. Kilobytes.
  - The janitor drops a negative entry and a `noOffer` entry past their time (the harness's clock). Bytes.
  - The badge: a version of 513 bytes answers "not found" and adds no address. Bytes.
  - `TestR_BAS_019_TheCredentialKeyIsTheSHA256AndNoTokenIsKept` and the link test look for a secret inside the keys. With hashed keys
    they would pass without testing anything, so they check the values and the cache entries instead.
- **Gate:** `conventions`, `bastion`, `bastionshared`, `bastioncache`, `valkey`
- **Docs:** `docs/spec/bastion.md`: R-BAS-020 and R-BAS-024 (the byte bound), R-BAS-023 (what a private copy costs), a new Q-BAS block;
  the doc strings of `bastion.answers.max_entries` and `bastion.cache.negative_max_entries` in `internal/config/bastion_role.go` with the
  generated schemas, `docs/manual/reference/configuration.md` and `helm-values.md`; `docs/security/bastion.md` ("Where abuse is stopped");
  `docs/developer/bastion.md` ("Answers", line 713). H-452 (entries of evicted bytes on the disk) and H-2326 stay; no gap page holds
  this finding today, so nothing is closed.
- **Depends on / collides with:** after SRF-BASTION-1 (`answerstore.go`). None of the builders at work, and not KEY-LIST. SR-231 is the
  same shape in the main installation's badge cache (`internal/api/v1/status_badges_api.go`); it shares no file and belongs to the
  group of `internal/api/v1`.
- **For the owner:** none

### SRF-BASTION-3: Reading a Bastion's catalogue costs the main installation no more memory than the answer it sends

- **Findings:** SR-033 (riders: none)
- **Size:** M (up to a day). One query with its store method, one handler, three fakes.
- **What is built:** Rule: the database hands over only the bytes that are sent, and a replica counts what these reads hold.
  1. **The query cuts at the bound.** A new query takes the paths in the request's order (`unnest … WITH ORDINALITY`) and a running
     sum of `octet_length(gzip)`. It returns the SHA-256 and the size of every live path, and the compressed bytes only for the leading
     documents within the bound, the first document always. `ConanBinaries` in `conan.sql` is the pattern in the repository.
  2. **A store method for the batch** (paths and byte bound in, documents in order out). It tells a path the catalogue does not hold (a
     `missing` frame) from one past the cut (the answer ends before it). `Documents` stays for the single read and for the builder on
     the worker, which name few paths.
  3. **The handler** drops documentation paths before the query while `docs` is off, answers them as `missing`, and writes the frames
     to the response as it goes instead of into a second buffer. The answer then has no `Content-Length`; the Bastion reads frames until
     the end of the answer and does not need one, and a cut transfer still ends in an error.
  4. **The charge.** Before the query the handler charges `cataloguebounds.DocumentMaxBytes` (16 MiB) with `workmem.Charge`: it covers a
     batch of 8 MiB as well as one document of the largest size. The request body, up to about 20 MiB, is charged by its declared
     length before it is read. The single read takes the same charge.
- **Decisions:** (for the development agent, decided by the recommendation)

  *What bounds several batch reads at the same time?*

  | Option | For | Against |
  |---|---|---|
  | (a) Nothing beyond the token's read budget (50 a second, burst 200, H-438) | No code | 200 reads of 16 MiB are 3 GiB |
  | (b) One read at a time per token | Fits the Bastion, which sends one batch at a time | New state per replica and a new refusal; several registrations add up |
  | **(c) The memory guard's work charge (recommended)** | Exists, covers the whole replica, waits up to 2 s and then answers the `503 server_busy` the edge already gives | A Bastion's round can fail under memory pressure and runs again at its next poll, as it does today when the edge sheds |
- **Where:** `internal/meta/postgres/queries/bastion_catalogue.sql` and the generated `internal/meta/postgres/q/`;
  `internal/bastionmain/catalogue/store.go` (`Reader`, `DB`), `cataloguetest/memory.go`; `internal/api/v1/bastion_catalogue_api.go`
  (`BastionCatalogueDocuments`, `BastionCatalogueDocument`, `catalogueFrames`)
- **Tests:**
  - Unit, `internal/api/v1`, with the fake store: the store is asked with the bound and never for a documentation path while `docs` is
    off; frames keep the request's order; a missing path and a path past the cut differ; a refused charge answers `503` with nothing
    read. `TestR_BAS_101_TheBatchStopsAtItsBound` stays. Bytes, milliseconds.
  - Integration, area `bastion` (`catalogue_test.go`), against PostgreSQL: five documents of some hundred bytes and a bound of about two
    of them; asserts the order, the cut, the first document larger than the bound, and that no row past the cut carries bytes.
    Milliseconds on the stack that already runs.
- **Gate:** `conventions`, `bastion`, `bastioniface`; the check of the generated code. No migration: the query uses existing columns
- **Docs:** `docs/spec/bastion.md`: R-BAS-101 (the batch read), a new Q-BAS block; `docs/security/bastion.md` ("The public catalogue and
  the configuration on the wire": what the batch read costs); `docs/developer/bastion.md` (the store's method). H-438 stays (the shared
  read budget is another matter) and H-2305 stays (what the token may read does not change).
- **Depends on / collides with:** none of the group's packages. A group that adds a query regenerates `internal/meta/postgres/q/` too,
  in another file. None of the builders at work, and not KEY-LIST.
- **For the owner:** none

## Order

1. SRF-BASTION-1. It is the only one of the three an anonymous caller uses against other callers, and what it damages is the freshness
   of a remote's index, withdrawals and security releases included.
2. SRF-BASTION-2, after it, because both change `answerstore.go`.
3. SRF-BASTION-3 shares no file with the other two and can be built at the same time as either. Alone it comes last: it needs a
   Bastion's token.

## Not planned

Every finding of the group has a package. Riders looked at and left:

- **SR-155** (read routes with a body run outside the subject's budgets): `write.go`, `forwardWithBody` calls neither `stepBudget` nor
  `chargeUpstream`. It holds by reading, but it belongs to the budgets of R-BAS-095 and R-BAS-096, not to the forwarded headers.
- **SR-287** (the xorb number parser): another file of the engine, no shared mechanism.
- **SR-149, SR-288, SR-289, SR-323** (the registration's description, the feed cursor, what a Bastion reports): the main
  installation's side, none in a file of these packages. SR-288, SR-289 and SR-323 were left to one small later package (landed
  as SRI-BASTIONINTAKE-1 and SRI-BODYTEXT-1): what the holder of a Bastion's token may send is checked before it reaches the
  database.

## Notes

- **A check for the builder of SRF-BASTION-1.** `onPass` marks the key volatile for every caller, which switches collapsing off for it
  for a while. A caller who sends the own loop mark would do that to others, so an answer `pass` to a forward that carried marks should
  mark the key for that caller alone (`markVolatileFor`).
- **A second check.** When the main installation answers `304` with the class `pass` to the Bastion's own condition, `onPass` hands the
  `304` to a caller who sent no condition. That was reachable before (a shape that could not be computed); with point 3 the sender of
  an own mark reaches it. Forwarding once more without the condition is the clean answer.
- **The interface version.** `version.go` raises it for every change of the interface. These packages change neither a header, a type
  nor a route of `internal/bastion/iface`: a Bastion sends fewer of a caller's headers, and the main installation uses the class `pass`
  in one more case. Read as no raise; the builder confirms it with the guard test of the pinned text.
- **Read, not run:** the 304s of the document routes of npm, pub, Composer and NuGet and of PyPI's project pages carry their `Vary`;
  PyPI's provenance document sets none, and needs none as its form does not depend on a header. An artifact's 304 carries none
  (`test/integration/bastion/gzip_test.go`), which is why a `304` teaches nothing for a private copy.
- **Read, not run:** a `503` on the batch read ends the catalogue's round it hits and does not make the link unreachable: `Link.Note`
  (`internal/bastion/link/link.go`) acts only on a refused token, a version mismatch and a disable, and `sync.go` ends the round with an
  error.
- **Not verified:** the real memory of an entry (the 1 KiB per entry is a chosen figure, not a measurement); SR-154's precondition;
  that the list of request headers in SRF-BASTION-1 is complete. It comes from a grep. The kit catches a missing header only when the
  answer names it in `Vary`, so a header read without `Vary` rests on that grep.
- **Numbers.** The highest decision block seen on the page is Q-BAS-591 and the highest log entry ADR-917. The orchestrator reserves
  the numbers: four blocks for the three packages, one or two log entries.
