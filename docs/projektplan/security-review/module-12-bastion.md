# Security review · module 12: Bastion

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/bastion` with every subpackage, `internal/bastionmain`, `internal/api/bastionmark`, `cmd/quader-bastion`,
`internal/api/v1/bastion_*.go`; `docs/security/{bastion,bastion-handover}.md`, `docs/spec/bastion.md` first, for the trust model
and the many documented gaps.
Focus: the link to the main installation (how the bastion proves itself, what a stolen credential reads or writes, replay, TLS,
feed integrity); what a taken-over bastion can make the main installation do; what an internet client can make the bastion do
(routing, cache keys and poisoning, cache filling as amplification, paths on disk from request input, reaching content not
published to this bastion, client credentials forwarded); the GUI pages (`html/template` or `text/template`, escaping of names,
descriptions and README, JSON-LD in `seo.go`, refusal pages reflecting input); handover (redirect targets, signed links); rate
limits and the client address; usage reported back (spoofed counters, injection); settings pushed from the main installation;
secrets on the bastion's disk.

## Findings

3 Medium · 8 Low · 3 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-031](#sr-031) | Medium | Confirmed | Request target of any length is the key of the Bastion's in-memory stores, which count entries only |
| [SR-032](#sr-032) | Medium | Confirmed | A caller's only-if-cached request header pins a remote's stale document in the Bastion for every caller |
| [SR-033](#sr-033) | Medium | Confirmed | The catalogue batch read loads every named document before it applies its byte bound |
| [SR-149](#sr-149) | Low | Confirmed | A limits-only caller clears a Bastion registration's description with a null |
| [SR-150](#sr-150) | Low | Confirmed | A download grant's fill and a Xet source file are also stored under the plain path's cache key |
| [SR-151](#sr-151) | Low | Confirmed | The /files/ folder listing varies by Accept without Vary, so the Bastion serves one form to all callers |
| [SR-152](#sr-152) | Low | Confirmed | The Bastion's badge state cache keys on request strings of any length, also for unknown addresses |
| [SR-153](#sr-153) | Low | Confirmed | A kept copy of a private-class document ignores the answer's Vary |
| [SR-154](#sr-154) | Low | Suspicion | The anonymous URL answer for a document is not bound to the bytes it confirmed |
| [SR-155](#sr-155) | Low | Confirmed | Read routes with a body are forwarded outside the subject's budgets |
| [SR-156](#sr-156) | Low | Confirmed | A caller's Via header is forwarded, and the installation's own loop mark in it pins a remote's stale document |
| [SR-287](#sr-287) | Info | Suspicion | The Bastion's xorb number parser accepts a sign and has no lower bound |
| [SR-288](#sr-288) | Info | Confirmed | A feed cursor with a non-UUID ID becomes a database error instead of invalid_cursor |
| [SR-289](#sr-289) | Info | Suspicion | A reported block's reason is stored without a length or value check |

<a id="sr-031"></a>

### SR-031: Request target of any length is the key of the Bastion's in-memory stores, which count entries only

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed for the path on the Bastion (entry, key, the stores and their bounds were read). Not
  verified: the memory a replica really uses (nothing was measured), the request-line limit of an ingress in
  front of the Bastion (the Bastion's own listener accepts `server.max_header_bytes`, default 65536), and that
  every format's route on the main installation marks a `404` with a long query as `absent`.
- **Fixed:** 2026-12-23, by the change "the memory of a Bastion no longer grows with the length of the addresses it is asked
  for" (package SRF-BASTION-2; R-BAS-020, R-BAS-023, R-BAS-024, R-API-087, Q-BAS-595, Q-BAS-596). All six stores of the Bastion
  keep the SHA-256 of a key, the forwarded header values in it included, and each store is bounded in bytes as well: 2 KiB for
  each entry it may hold, which is what the builder measured (the plan said 1 KiB), and at least 1 MiB. An expired "not found"
  leaves the memory within a minute. Found beside it: a kept address was a piece of the request line and kept the whole line in
  memory; it is copied now. Not measured: a whole replica under a flood of such requests.
- **Module:** Bastion
- **Location:** `internal/bastion/engine/request.go:245` (`newRq`, `q.target = r.RequestURI`),
  `internal/bastion/engine/entries.go:17` (`computeKey`), `internal/bastion/engine/answerstore.go:382`
  (`negPut`), `internal/bastion/engine/answerstore.go:189` (`urlKey`), `internal/bastion/engine/forward.go:359`
  (`putURL`), `internal/bastion/engine/forward.go:510` (`onAbsent`), `internal/bastion/engine/readflow.go:403`
  (`markVolatile`), `internal/bastion/engine/engine.go:228` and `:250-253` (the stores),
  `internal/bastion/engine/lru.go:45`
- **Description:** The cache key of a request is its request target exactly as received, with the values of
  the Vary headers appended. No step of the engine bounds its length, so a target is as long as the listener's
  header limit lets it be (64 KiB by default). That string is used whole as the map key of the negative
  entries (`e.neg`, 100,000 entries by default), of the URL answers (`credKey + "|" + cacheKey`, in the answer
  store of 200,000 entries), of the Vary registry (20,000), of the volatile registry (10,000) and of `noOffer`
  (10,000). Every one of these stores is created with an entry bound and a cost of 0 per entry, so the bound
  says nothing about bytes: 100,000 negative entries with 8 KiB keys are 0.8 GiB, with 64 KiB keys 6.4 GiB,
  against the chart's memory limit of 2Gi (`deploy/helm/quader-bastion/values.yaml:37`). The shared store
  already uses `hashKey(...)` for the same keys; only the replica's memory keeps the long form. Negative
  entries also have no purge by time: an entry past `negative_period` leaves only when it is asked for again
  or when the count evicts it, so the memory stays until 100,000 newer entries push it out.
- **Trigger condition:** Any caller that can make the main installation answer per distinct target: an
  anonymous caller where a public repository is read through the Bastion (a `404` marked `absent` per distinct
  long query, or an artifact answer per distinct query, which stores a URL answer), or any holder of a valid
  token. Each new key costs one forward, so the rate is the per-address miss limit (thousands per minute by
  the defaults) and the main installation's budget; several addresses add up. Nothing needs to be guessed.
- **Impact:** A replica's memory grows by the length of the target per request until the kernel kills it; with
  the defaults one address reaches the limit within tens of minutes, a few addresses faster, and every replica
  can be driven the same way. Availability of the Bastion only: no data is read or changed.
- **Fix recommendation:** Bound the target before step 3 and stop keying memory by it:

  ```go
  const maxTarget = 8 << 10
  if len(r.RequestURI) > maxTarget { /* 414, before any store or forward */ }
  // and in the stores: key by hashKey(cacheKey), or give each put its cost:
  e.neg.put(cacheKey, n, int64(len(cacheKey)+len(n.Refusal.Body)))
  ```

  Give `e.neg` and the answer store a byte bound beside the entry bound, and let the periodic `prune` also
  drop negative entries past `negative_period`.
- **Regression test:** `internal/bastion/engine`: the main installation's double answers `404` marked `absent`;
  send 50 reads whose query is 4 KiB each and assert either `414` or that the bytes held by `e.neg` (keys plus
  bodies) stay under the configured bound. Unit tier, a few hundred KiB, milliseconds.
- **Dependencies:** none; related documented gap H-452 (cache-key churn on disk, not memory)

<a id="sr-032"></a>

### SR-032: A caller's only-if-cached request header pins a remote's stale document in the Bastion for every caller

- **Severity / CWE:** Medium / CWE-349 (acceptance of extraneous untrusted data with trusted data)
- **Status:** Confirmed
- **Fixed:** 2026-12-23, by the change "a request header of one caller no longer decides which version of a document a Bastion
  serves to everyone else" (package SRF-BASTION-1; Q-BAS-592, Q-BAS-593). The builder traced the finding first: it held as
  written. A Bastion forwards only the request headers of one allow list (`mainclient.ForwardedHeader`) and keeps every answer
  under the values it forwarded.
- **Module:** Bastion
- **Location:** `internal/bastion/engine/forward.go:206-221` (`stripRequest`),
  `internal/bastion/mainclient/client.go:636-645` (`stripped`),
  `internal/formathost/remote.go:360` and `:428-447` (`modeOf`, `onlyIfCached`),
  `internal/proxy/metadata.go:97-106` (step 5), `internal/api/bastionmark/mark.go` (class by route kind and shape)
- **Description:** The Bastion forwards a miss or a revalidation with the caller's own request headers. Both
  strip lists drop the cookie, the range, the conditionals, the forwarded-for families and `Quader-*`, but not
  `Cache-Control` (and not `Pragma`). The main installation reads `Cache-Control: only-if-cached` of the
  forwarded request as the mode `proxy.OnlyIfCached` of a remote repository's read (`modeOf`), and in that mode
  the engine answers a stored document from storage without asking the upstream, however far past its TTL
  (`storedDocument(..., e.storedStatus(en))`). The answer is a 200 (or a 304 to the Bastion's own validator) of
  a Metadata route, so the marking stage marks it `shared` for a caller with a full shape, and the Bastion
  keeps or renews it under the path's key for `metadata_revalidate_after` and serves it to every caller.
  The Bastion refuses the cache view itself (`classifyPath` in `internal/bastion/engine/request.go:493-503`
  refuses `a.CacheView`); the request header reaches the same engine mode by another way. A caller who talks to
  the main installation directly gets the stale document only for himself; through the Bastion one caller's
  header decides what all callers are served, and it also keeps the main installation from refreshing its
  stored document, since the forward that would have asked the upstream did not.
- **Trigger condition:** A remote repository read through a Bastion; a caller with a full read shape on it
  (the anonymous caller on a public repository is enough) whose request leads the Bastion's fill or
  revalidation of a metadata document and carries `Cache-Control: only-if-cached`; the main installation holds
  the document, past its TTL. Repeating the request at each revalidation keeps the state. A document not
  stored is answered `504 not_cached_only_if_cached` (class `pass`, nothing kept), so there is no negative
  form of it.
- **Impact:** The index of a remote (a package's version list, a tag list, a simple index) can be held at an
  old state for every reader of the Bastion: new upstream versions, security releases among them, and upstream
  withdrawals stay hidden for as long as the caller keeps winning the revalidation. Integrity and freshness of
  what the edge serves, no disclosure. Not verified: no test was run; each format's handler was not read
  (the mode is set once in `formathost` for all of them); a virtual repository does not pass the mode on
  (`internal/formathost/virtual_remotes.go` sets none), so it looks unaffected.
- **Fix recommendation:** Drop the caller's `Cache-Control` and `Pragma` in `stripRequest` and in
  `mainclient.stripped`: a Bastion's forward is the Bastion's fetch, as the comment there already says of the
  range and the conditionals. Second line: `modeOf` ignores `only-if-cached` on a recognized Bastion forward.
  The general rule behind it: forward an allow list of request headers (the credential, `Accept`,
  `Accept-Encoding`, what a format's handshake entry names) in place of a deny list.
- **Regression test:** `internal/bastion/engine`: a forward of a request with `Cache-Control: only-if-cached`
  carries no `Cache-Control` at the fake main client (unit, milliseconds). `internal/bastion/mainclient`:
  `stripped("Cache-Control")` is true. Optional, `internal/formathost`: a recognized forward with the header is
  served in the normal mode.
- **Dependencies:** none

<a id="sr-033"></a>

### SR-033: The catalogue batch read loads every named document before it applies its byte bound

- **Severity / CWE:** Medium / CWE-770 (allocation of resources without limits)
- **Status:** Confirmed
- **Fixed:** 2026-12-23, by the change "reading a Bastion's public catalogue costs the main installation no more memory than the
  answer it sends" (package SRF-BASTION-3; R-BAS-101, Q-BAS-597). The sizes are read first, and only the documents that fit the
  answer are loaded; the first is always sent. Measured once by the builder, a batch of 5,000 paths over 67 MiB of documents: 72
  MiB and 1.0 s before, 11 MiB and 0.13 s after. The request's body is charged at five times its length (measured: 4.6 to 5.9
  times), and a replica without room answers `503 server_busy` after 2 s. Since SRF-CATSLOW-1 (Q-BAS-37540) the reads of one
  registration hold at most a quarter of a replica's work memory together. What stays is H-4886: the shares of several
  registrations add up.
- **Module:** Bastion
- **Location:** `internal/api/v1/bastion_catalogue_api.go:108-134` (`BastionCatalogueDocuments`),
  `internal/bastionmain/catalogue/store.go:414-424` (`(*DB).Documents`),
  `internal/meta/postgres/queries/bastion_catalogue.sql:109-113`,
  `internal/bastion/cataloguebounds/bounds.go` (`BatchMaxPaths = 5000`, `BatchMaxBytes = 8 MiB`,
  `DocumentMaxBytes = 16 MiB`)
- **Description:** `POST /api/v1/bastion/catalogue/documents` validates a batch of up to 5000 paths and then
  calls `Catalogue.Documents`, one query that selects the compressed bytes of every named document
  (`c.path = ANY(paths)`) into memory. Only afterwards `catalogueFrames` writes frames in the request's order
  and stops at 8 MiB, into a second buffer. The byte bound therefore bounds the answer, not what the replica
  of the main installation reads and holds for the request: up to 5000 documents of up to 16 MiB raw each.
  The interface's calls are charged to the token's read class (H-438: 50 requests a second, burst 200 by
  default), so many such reads can run at once.
- **Trigger condition:** A holder of a Bastion token (a leaked token Secret or a taken-over Bastion pod, the
  attacker of H-2305 and H-1340) of a registration whose catalogue is built, naming the largest documents in
  concurrent batches. The Bastion's own sync also asks `min(len(want), 5000)` paths per batch
  (`internal/bastion/catalogue/sync.go:128-158`), so a large first sync reads most documents many times over.
- **Impact:** Memory and database load of the main installation's replicas, up to an out-of-memory kill, from
  the DMZ side of the interface. Not verified: real sizes. The one measured catalogue of the docs held 45 MiB
  compressed in 37,376 documents, the largest 560 KiB raw; with such documents one batch stays in the tens of
  MiB, and the harm needs either large documents (contents listings, documentation files) or many
  concurrent batches.
- **Fix recommendation:** Read the sizes first (`SELECT path, sha256, size, octet_length(gzip)`) and fetch the
  bytes only of the leading paths that fit the bound (always at least one), or read the documents in request
  order in small chunks and stop at the bound. Bound the number of concurrent batch reads per token.
- **Regression test:** `internal/bastionmain/catalogue` (integration tier against the test database, tiny
  documents with a lowered bound) or a unit test of the handler with a fake store that counts the bytes it was
  asked to return: a batch of n paths with the bound at two documents reads the bytes of two, not n.
- **Dependencies:** H-438, H-2305

<a id="sr-149"></a>

### SR-149: A limits-only caller clears a Bastion registration's description with a null

- **Severity / CWE:** Low / CWE-863
- **Status:** Confirmed (handler, patch parser and `Registrations.Update` read; the operation's declared
  permission in `openapi.yaml` read: `authenticated: true`, so the handler is the only check)
- **Fixed:** 2026-12-25, by the change "an administrator who may only set a Bastion's limits can no longer clear its
  description" (package SRL-BASTIONREG-1; R-BAS-093, Q-BAS-1480). The permission is decided on what the change writes, so a null
  that clears the description asks for `endpoints:write`. A unit test holds every member of the change to it.
- **Module:** Bastion
- **Location:** `internal/api/v1/bastion_registrations_api.go:411` (`bastionPatchAllowed`, `limitsOnly`),
  `internal/api/v1/auth_patch.go:20` (`patchString`), `internal/bastionmain/registrations.go:527`
  (`Registrations.Update`)
- **Description:** `PATCH /api/v1/bastions/{name}` lets a caller with `limits:write` alone change the limits and
  nothing else. Whether the patch is "limits only" is decided on the raw JSON with `present(raw)`, which is
  false for a member that is `null`. The parser, however, reads `"description": null` as "set to the empty
  string" (`patchString` returns `refTo("")`). A patch with a `limits` object and `"description": null`
  therefore passes as limits-only, and `Update` writes the empty description and records `bastion.updated`.
  The same split (raw presence for the decision, parsed value for the act) guards `switches` and `egress`;
  for those the parsers were read and a `null` changes nothing today, but the check does not rest on that.
- **Trigger condition:** An authenticated caller who holds `limits:write` and not `endpoints:write`, on a
  registration that is not declared in the configuration (a declared one answers `409 managed_by_config`).
- **Impact:** The description an administrator gave a registration is deleted by a role that may only set
  limits; the audit trail names the caller. No access is gained.
- **Fix recommendation:** Decide on the parsed patch, not on the raw members:

  ```go
  limitsOnly := p.Limits != nil && p.Description == nil && p.Disable == nil && p.Switches == nil && p.Egress == nil
  ```

  or make `present` true for a member that is there with the value `null`.
- **Regression test:** `internal/api/v1`: a caller with only `limits:write` sends
  `{"limits":{},"description":null}`; expect `403` and the description unchanged. A few bytes, milliseconds.
- **Dependencies:** none

<a id="sr-150"></a>

### SR-150: A download grant's fill and a Xet source file are also stored under the plain path's cache key

- **Severity / CWE:** Low / CWE-668
- **Status:** Confirmed for the write (the keys, `saveEntry` and its four callers were read). No way to read
  bytes without a permission was found: `fromEntry` still asks for the entry's repository and a full shape, a
  package answer or a URL answer. Not verified in a test run: which answer a full reader gets for the plain
  path once the copy exists.
- **Fixed:** 2026-12-23, with SR-032, by the change "a request header of one caller no longer decides which version of a
  document a Bastion serves to everyone else" (package SRF-BASTION-1); it held as written.
- **Module:** Bastion
- **Location:** `internal/bastion/engine/entries.go:100-105` (`saveEntry`),
  `internal/bastion/engine/credential.go:194` (`grantMark`), `:201` (`grantTarget`),
  `internal/bastion/engine/xet.go:40` (`xetSourceMark`), `:116` (`xorbTarget`),
  `internal/bastion/engine/fill.go:35`, `:259`, `internal/bastion/engine/forward.go:587`, `:656`
- **Description:** `saveEntry` writes an entry a second time under the key cut at the first NUL byte, so that a
  replica that has not learned a target's Vary names finds them at the plain key. The NUL is taken to be the
  Vary separator. Two other targets carry a NUL of their own: a read with a download grant is keyed
  `<path>\x00grant`, and a Xet source file `/api/huggingface/<repo>/\x00xet/<sha256>`. For both, the cut is the
  plain path: the grant's entry is also written at `<path>` and the source file's at
  `/api/huggingface/<repo>/`. `docs/security/bastion.md` states the opposite for both: the grant's bytes are
  "kept apart from the path's reads without a grant", and the source file lives "under a target no request
  path can name". The plain key is a target a client can name. When the grant's target also has a Vary, the
  copy lands at the path and not at `<path>\x00grant`, so `learnVaryFromCache` never finds it for a grant.
- **Trigger condition:** Any read with a valid download grant that fills the cache, or any xorb read that makes
  the Bastion keep a source file. The second read is a caller with a full shape of that repository who asks for
  the plain path.
- **Impact:** A reader who may read the repository can be answered from an entry that belongs to another
  target: bytes with `200` where the main installation would answer that path in its own way (a redirect, a
  listing, a `404`), and an entry of the plain path is overwritten by the grant's. The separation the
  documentation promises does not hold; no reader without a permission gains anything as traced.
- **Fix recommendation:** Cut only where the Vary values begin, which the caller knows:

  ```go
  func (e *engine) saveEntry(ctx context.Context, base, key string, ent cache.Entry) error {
      err := e.d.Cache.StoreEntry(ctx, key, ent)
      if key != base && err == nil { _ = e.d.Cache.StoreEntry(ctx, base, ent) }
      return err
  }
  ```

  with `base` the request's `baseKey` (which holds the grant's or the source file's mark).
- **Regression test:** `internal/bastion/engine`: after a granted read that filled the cache,
  `e.loadEntry(ctx, path)` misses and `e.loadEntry(ctx, path+grantMark)` hits; after a xorb fill, the key
  `/api/huggingface/<repo>/` misses. Unit tier, bytes, milliseconds.
- **Dependencies:** none

<a id="sr-151"></a>

### SR-151: The /files/ folder listing varies by Accept without Vary, so the Bastion serves one form to all callers

- **Severity / CWE:** Low / CWE-436 (interpretation conflict)
- **Status:** Confirmed
- **Fixed:** 2026-12-23, with SR-032, by the change "a request header of one caller no longer decides which version of a
  document a Bastion serves to everyone else" (package SRF-BASTION-1); it held as written.
- **Module:** Bastion
- **Location:** `internal/api/rawfiles/index.go:53` (`index`), `internal/api/rawfiles/handler.go:268-285`
  (`routeOf`: a folder's GET is `files.list`, kind Metadata), `internal/bastion/engine/entries.go`
  (`computeKey`: the target and the values of the headers the answer's `Vary` names),
  `internal/bastion/engine/forward.go:206-221`
- **Description:** The listing of a folder under `/files/` is answered as HTML when the request's `Accept`
  prefers it (`httpserver.PrefersHTML`) and as JSON otherwise. Neither branch sets `Vary: Accept`. The
  Bastion forwards the caller's `Accept`, the answer is marked `shared` for a full shape, and the Bastion's
  key holds only the request target and the values of the headers the answer's `Vary` names (the compress
  middleware adds `Accept-Encoding`, nothing names `Accept`). So the form the first caller asked for is kept
  under the folder's key and served to every caller of the other form.
- **Trigger condition:** A generic repository read through a Bastion; a caller with a full shape (anonymous on
  a public one) whose request leads the fill of a folder's listing with the other `Accept` than the clients
  that follow.
- **Impact:** Scripts that read the JSON listing get HTML (or a browser gets JSON) until the entry is
  renewed; a caller can repeat it. The bytes are the main installation's own in both forms, so this is a wrong
  representation, not foreign content. Not verified: whether the two forms carry different validators, which
  decides whether a revalidation corrects the entry by itself.
- **Fix recommendation:** `rawfiles.index` sets `Vary: Accept` in both branches, so the Bastion learns the
  header and keys on it. Review the other handlers that negotiate on `Accept` for the same header (the grep of
  `"Vary"` in `internal/` found setters only in pypi, pub, npm, composer, nuget, the compress and CORS
  middleware, the web UI and the Bastion's own pages).
- **Regression test:** `internal/api/rawfiles`: the listing's answer carries `Vary: Accept` for both forms
  (unit, milliseconds).
- **Dependencies:** 
  [SR-032](#sr-032)
  (the same root: a forwarded request header changes the answer and is no part of the key)

<a id="sr-152"></a>

### SR-152: The Bastion's badge state cache keys on request strings of any length, also for unknown addresses

- **Severity / CWE:** Low / CWE-770 (allocation of resources without limits)
- **Status:** Confirmed
- **Fixed:** 2026-12-23, with SR-031, by the change "the memory of a Bastion no longer grows with the length of the addresses it
  is asked for" (package SRF-BASTION-2): a badge address longer than a catalogue path may be (4,096 bytes) is answered "not
  found" without a read of the catalogue and is not kept; before, five such requests cost eleven reads.
- **Module:** Bastion
- **Location:** `internal/bastion/gui/badges.go:34` (`badgeAddresses = 4096`), `:182-213` (`badgeStates`)
- **Description:** `badgeStates` keeps the states of a badge's address in `k.states[badgeAddr{...}]`, a map
  bounded by the number of entries (4096, then emptied) and not by bytes. The address is built of the
  request's repository, package, version and path strings as the caller sent them, and an address the
  catalogue does not show is stored too (`readBadge` returns none and the nil result is kept). An anonymous
  caller can so fill the map with 4096 keys of the longest request line the server accepts.
- **Trigger condition:** The Bastion's web interface on; anonymous requests of the badge route with long,
  distinct query values, within the per-address limits of the guard.
- **Impact:** Some MiB to some hundred MiB of heap per replica, depending on the server's header bound;
  the map is emptied at 4096 entries and at each new state of the catalogue, so it does not grow further.
- **Fix recommendation:** Refuse an address whose parts are longer than the catalogue's own bounds
  (`iface.MaxCatalogueSegmentBytes`) before the lookup, and do not keep an address the catalogue does not hold
  (or keep one shared marker for it).
- **Regression test:** `internal/bastion/gui`: a badge request with an over-long package name is refused and
  adds no entry; an unknown address adds none (unit, milliseconds).
- **Dependencies:** 
  [SR-031](#sr-031)

<a id="sr-153"></a>

### SR-153: A kept copy of a private-class document ignores the answer's Vary

- **Severity / CWE:** Low / CWE-436
- **Status:** Confirmed (traced by reading: the request's `Accept` and `Accept-Encoding` are forwarded, the answer
  of class private is kept under a key computed before the answer, the copy is served without a look at `Vary`).
  Not verified: no test was run; that the anonymous caller's shape on a public remote is partial is taken from
  Q-BAS-531 and the comment in `onPrivate`, not from the shape code; of the formats only npm's handlers were
  read, pypi and pub by grep.
- **Fixed:** 2026-12-23, with SR-032, by the change "a request header of one caller no longer decides which version of a
  document a Bastion serves to everyone else" (package SRF-BASTION-1); it held as written.
- **Module:** Bastion
- **Location:** `internal/bastion/engine/forward.go:519` (`onPrivate`, `privPut` at 526 and 566),
  `internal/bastion/engine/forward.go:270` (`process`: `learnVary` only for artifact, shared, handover),
  `internal/bastion/engine/readflow.go:221` (`fromAnonymousCopy`),
  `internal/bastion/engine/entries.go:54` (`varyNames`, `learnVary`),
  `internal/formats/npm/handlers_remote.go:105`, `internal/formats/npm/handlers_document.go:184`,
  `internal/formats/pypi/handlers_local.go:66`, `internal/formats/pub/listing.go:160`
- **Description:** The cache key is the request target plus the values of the header names the replica learned
  for that target. The names are learned in `process` only from an answer of class artifact, shared or
  handover, and from an entry at the plain key. `onPrivate` never calls `varyNames` or `learnVary`: it keeps the
  copy under `q.cacheKey` as it was before the answer. For a target whose names the replica has not learned
  (no full reader's fetch yet, or a document only partial readers ask for), that key is the bare target. The main
  installation's npm documents answer `Vary: Accept, Accept-Encoding`, pick the abbreviated or the full form by
  `Accept` and gzip by `Accept-Encoding`; pypi and pub answer `Vary: Accept`. The Bastion forwards both request
  headers (`stripRequest` keeps them). The anonymous caller's copy is one for all anonymous callers and is
  served for `metadata_revalidate_after` without a request (`fromAnonymousCopy`); `serveSource` replays the kept
  `Content-Type`, `Content-Encoding` and `Vary` but compares nothing. A token caller's copy is revalidated on
  every use, but the npm validator does not hold the encoding, so a 304 serves the kept encoding again.
  `varyNames` also refuses to keep an answer that varies by `Authorization`, `Cookie` or `*`; a private copy
  skips that check as well.
- **Trigger condition:** An anonymous request for a document of a public remote (or a virtual over one) on a
  replica that holds no Vary names for the target, with an `Accept` or `Accept-Encoding` of the caller's choice.
  Every anonymous caller of that replica then gets that form for the period, whatever it asked for: a gzip body
  for a client that named no gzip, or the abbreviated form where the full one was asked. The first caller after
  each expiry decides again.
- **Impact:** Integrity and availability of anonymous reads of metadata, not confidentiality: the bytes are
  the anonymous rendition in each case. A client that cannot decode gzip, or a tool that needs the full
  document, fails or misreads for up to the period (default 1 minute), and one request per period per target
  keeps it so. Same effect, other cause (here the main installation names the Vary and the Bastion drops it):
  [SR-151](#sr-151)
- **Fix recommendation:** In `onPrivate`, before a copy is kept, treat the answer's Vary as the shared path
  does:
  ```go
  names, ok := varyNames(resp.Header)
  if !ok { kept = false }            // varies by a credential or by *
  key := e.keyWith(q.baseKey, names, q.r.Header) // the copy's key holds the values
  e.privVary.put(q.cred.key+"\x00"+q.baseKey, names, 0)
  ```
  and look the copy up under the key built from those names. A simpler bound: keep no anonymous copy of an
  answer whose `Vary` names a header the key does not hold.
- **Regression test:** `internal/bastion/engine`, with the package's main double: the double answers class
  private with `Vary: Accept` and a body that echoes `Accept`; two anonymous reads of one target with two
  `Accept` values must give two bodies (two forwards). A second case with `Vary: Authorization` asserts that
  nothing is kept. Bytes, milliseconds.
- **Dependencies:** R-BAS-094, Q-BAS-531, H-2292, H-2351 (the kept copy itself is documented; its key is not),
  [SR-151](#sr-151)

<a id="sr-154"></a>

### SR-154: The anonymous URL answer for a document is not bound to the bytes it confirmed

- **Severity / CWE:** Low / CWE-863
- **Status:** Suspicion (verified by reading: the Bastion's whole flow from the 304 to the later serve of a
  replaced entry; that a publish yields no feed entry. Not verified: a repository in which the anonymous and
  the full rendition of one document are equal at first and differ later without a feed entry, which is the
  precondition; no test was run.)
- **Fixed:** 2026-12-23, with SR-032, by the change "a request header of one caller no longer decides which version of a
  document a Bastion serves to everyone else" (package SRF-BASTION-1); it held as written.
- **Module:** Bastion
- **Location:** `internal/bastion/engine/forward.go:530` (`onPrivate`, `putURL(q, sent, true, nil)` at 541),
  `internal/bastion/engine/readflow.go:86` (`fromEntry`, line 89),
  `internal/bastion/engine/answerstore.go` (`answerVal`: `Allowed`, `Refusal`, no validator),
  `internal/bastion/engine/fill.go:502` (`followFill` limits a URL answer to artifacts),
  `internal/bastionmain/feed.go:81` (`noFeedEntry`)
- **Description:** When the main installation answers 304 of class private to the Bastion's condition that
  named the shared entry's validator, the anonymous caller's rendition equals the entry's bytes, and the
  Bastion keeps `Allowed` as the anonymous URL answer for `answers.period` (default 5 minutes). The answer
  holds no validator and no hash. `fromEntry` then serves whatever entry stands at the key while the URL answer
  is valid and the entry is fresh. A full reader's later 200 replaces the entry at the same key with the full
  rendition (`onShared`, `storeDocument`, `saveEntry`) and makes it fresh; nothing drops the anonymous URL
  answer. A URL answer is dropped only by a feed entry of kind content or grants, and publishes
  (`artifact.deployed`, `package.published`, copies, moves) are in `noFeedEntry`. `fromEntry` runs before
  `fromAnonymousCopy`. So the anonymous callers are served the full reader's new rendition although the main
  installation confirmed only the old bytes for them. `followFill` already limits a URL answer to artifacts;
  `fromEntry` does not.
- **Trigger condition:** A document whose anonymous and full renditions coincide (the 304) and then diverge
  while the URL answer is valid: for example a virtual repository with a member the anonymous caller does not
  read, in which a version is published after the 304, followed by a full reader's fetch of the listing.
- **Impact:** Anonymous callers of the Bastion read a listing that names versions or files they may not see,
  for at most `answers.period` after the last 304 (longer by the grace period while the main installation is
  unreachable). Names and metadata only; an artifact's bytes still need their own answer.
- **Fix recommendation:** Bind the answer to what it confirmed and compare on use:
  ```go
  // onPrivate, 304 to the entry's validator
  e.putURLFor(q, sent, bl.ent.SHA256)
  // fromEntry
  urlOK := url != nil && url.Allowed && keptFor(q, url.Repository) &&
      (ent.Kind == cache.EntryArtifact || url.SHA256 == ent.SHA256)
  ```
  and drop the anonymous URL answer of a key when a 200 of class private arrives for it.
- **Regression test:** `internal/bastion/engine`, main double: anonymous read gets 304 private on entry E1;
  a full reader's read gets 200 shared with other bytes (E2); the next anonymous read inside the period must
  send a conditional request and must not be served E2's bytes. Bytes, milliseconds.
- **Dependencies:** Q-BAS-531, R-BAS-094, R-BAS-023

<a id="sr-155"></a>

### SR-155: Read routes with a body are forwarded outside the subject's budgets

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed (traced: `ServeHTTP` default branch, `write`, `forwardWithBody`, `Main.Do`; grep shows
  `stepBudget` only in `request.go:187`, `request.go:199`, `linkflow.go:136` and `chargeUpstream` only in
  `forward.go:43`). Not verified: no test was run; no statement in the spec or the security pages was found
  that exempts these routes.
- **Fixed:** 2026-12-24, by the change "a Bastion counts audits, advisory queries and registry sign-ins against the caller's
  limits, and wrong tokens tried there against its address" (package SRL-BASTIONBODY-1; R-BAS-036, R-BAS-095, R-BAS-096,
  Q-BAS-598). A read with a body takes the credential and budget steps of a `GET`, and its upstream request is charged before a
  byte of the body is read; the mode Audit only counts. The builder's tests failed before the change: such a read stood in no
  figure, and a rejected credential counted no failed authentication. By the builder's run against a real main installation the
  answers to npm's bulk advisories, Composer's advisories, the VS Code gallery, Hugging Face's path queries and `POST
  /v2/_token` carry the marking the Bastion reads; with the limit at 3 the fourth unknown token gets `429` and is not forwarded.
  Three points go beyond the plan. A credential kept as invalid is refused at the Bastion on these routes, as on a `GET`. Only a
  `401` rejects a credential, on a `GET` too: the main installation marks its throttle and an outage as invalid as well, so one
  audit during an outage would have made a valid token refused for five minutes. A malformed credential on these routes gets
  `401` instead of `503` while the main installation is unreachable. A token request counts in the budgets and makes no usage
  row, since it names no repository. Not run: a real client against an exhausted budget. The registry's core routes (`GET` and
  `HEAD` of `/v2/`, `/v2/_token` and `/v2/_catalog`) follow since SRF-BASTIONCORE-1 (2026-12-24, Q-BAS-599): a credential kept
  as invalid gets the Bastion's own `401` there too. Since SRF-BASTIONCOUNT-1 (2026-12-24, Q-BAS-600, Q-BAS-601) one rejected
  credential is one failed authentication per answer period, however many requests carry it at once, which closes H-5039. Since
  SRF-BASCHECKFORM-1 (2026-12-31, Q-BAS-115890) a Bastion refuses a token presented as a password itself while the main
  installation has passwords switched off, and counts no failure for it.
- **Module:** Bastion
- **Location:** `internal/bastion/engine/request.go:181` (`ServeHTTP`, default branch at 197),
  `internal/bastion/engine/write.go:19` (`write`), `internal/bastion/engine/write.go:42` (`forwardWithBody`),
  `internal/bastion/engine/budget.go:63` (`stepBudget`), `internal/bastion/engine/budget.go:102`
  (`chargeUpstream`); routes: `internal/formats/composer/bastion.go:17`, `internal/formats/vsx/bastion.go:15`,
  `internal/formats/npm/format.go:88`, `internal/formats/huggingface/format.go:160`
- **Description:** R-BAS-096 (`docs/spec/bastion.md:6180`) defines `requestsPerHour` as every request of the
  subject at the Bastion after step 4, `upstreamRequestsPerHour` as the requests the Bastion sends to the main
  installation for it, and `refusedPerHour` as the refusals that end in a block. A GET or HEAD runs
  `stepCredentials` and `stepBudget`, and `forward` runs `chargeUpstream`. A read route that takes a body
  (POST: composer's advisories, the VS Code gallery's `extensionquery`, npm's and Hugging Face's body reads,
  the registry token form) goes to `write` and `forwardWithBody`: credential, the per-address miss figure,
  then `Main.Do`. `q.charge` stays nil, so the request is in none of the subject's figures, `endCharge` counts
  no refusal of it, and `admitTransfer` passes. Each such request is one request to the main installation
  with a body of up to `max_forwarded_body`, and its answer is never kept (class pass).
- **Trigger condition:** A subject, anonymous or with a token, that has used up its requests or upstream
  requests of the hour, or that an administrator bounded tightly, sends POSTs to a declared body route.
- **Impact:** The budgets an administrator sets per subject do not hold for the one kind of read that always
  costs the main installation a request and a search. What still bounds it: the per-address miss figure, the
  slots and the anonymous ceiling of the client budget, and the body bound. The usage a subject is shown
  also lacks these requests.
- **Fix recommendation:** In `forwardWithBody`, after the credential:
  ```go
  if !e.stepBudget(q) || !e.chargeUpstream(q) {
      return
  }
  ```
  with the anonymous token form keeping its present order.
- **Regression test:** `internal/bastion/engine`: a subject whose `requestsPerHour` is 1 sends a GET, then a
  POST to a declared body route; the POST is refused with the budget's error and the main double saw one
  request. A second case asserts that an admitted POST counts in the subject's usage. Bytes, milliseconds.
- **Dependencies:** R-BAS-096, R-BAS-095

<a id="sr-156"></a>

### SR-156: A caller's Via header is forwarded, and the installation's own loop mark in it pins a remote's stale document

- **Severity / CWE:** Low / CWE-349 (acceptance of extraneous untrusted data with trusted data)
- **Status:** Confirmed
- **Fixed:** 2026-12-23, with SR-032, by the change "a request header of one caller no longer decides which version of a
  document a Bastion serves to everyone else" (package SRF-BASTION-1); it held as written.
- **Module:** Bastion
- **Location:** `internal/bastion/engine/forward.go:206-221` (`stripRequest`),
  `internal/bastion/mainclient/client.go:636-645` (`stripped`),
  `internal/httpserver/chain.go:320-333` (`RefuseLoops`), `internal/app/wire_endpoints.go:182` (`HopMarks`),
  `internal/proxy/flight.go:259-262` (`collapse`), `internal/proxy/metadata.go:272-276` (`metadataAnswer`),
  `internal/hopmark/hopmark.go:28-60`, `internal/outbound/roundtripper.go:76`
- **Description:** The Bastion forwards a miss or a revalidation with the caller's request headers, less a deny
  list. Neither list drops `Via`. The main installation reads `Via` first of all (`RefuseLoops` stands before the
  Bastion stage and before authentication) and puts every well-formed loop mark (`quader-` and 16 hexadecimal
  digits) into the request's context. When the marks hold the installation's own mark, the remote engine refuses
  the fetch before it joins a flight (`collapse`: `e.o.HopMark.Refuse(ctx)`), and `metadataAnswer` then treats the
  refusal as a failed refresh: `held.found && e.mayServeStale(...)` answers the stored copy, a 200 (or a 304 to
  the Bastion's own validator), although the upstream was never asked. `cache.maxStaleSeconds` is 0 by default
  (`internal/repository/validate_remote.go:445`), which `withinMaxStale` reads as no bound. The answer is a
  Metadata route's, so the marking stage marks it `shared` for a caller with a full shape, and the Bastion keeps
  or renews it under the path's key for `metadata_revalidate_after` and serves it to every caller. The loop
  mark is no secret: every `PurposeRemote` request of the installation carries it in `Via`
  (`roundtripper.go:76`), so every upstream a remote repository asks has seen it. A caller who talks to the main
  installation directly gets the stale copy for himself only; through the Bastion his header decides what all
  callers read. This is the second header of the same root as
  [SR-032](#sr-032);
  that finding's narrow fix (`Cache-Control`, `Pragma`) leaves this one open.
  A second effect of the same header: more than `MaxHops` (8) well-formed marks make `RefuseLoops` answer
  `502 upstream_loop` unmarked; `mainclient.accept` turns it into `UnreachableError`, `engine.fail` answers 502
  to that caller only, nothing is kept and the link is not marked unreachable. That part harms only the sender.
- **Trigger condition:** A remote repository read through a Bastion; the main installation holds the document
  past its TTL; a caller with a full read shape (the anonymous caller on a public repository is enough) whose
  request leads the Bastion's fill or revalidation and carries a `Via` with the installation's mark. The caller
  knows the mark if he operates or observes any upstream the installation fetches from, or may point a remote
  repository at a server of his own. Repeating the request at each revalidation keeps the state.
- **Impact:** As in the finding named above: a remote's index (version list, tag list, simple index) stays at an
  old state for every reader of the Bastion, so new upstream versions, security releases among them, and
  withdrawals stay hidden while the caller keeps winning the revalidation; the main installation's stored copy
  is not refreshed by those forwards. Integrity and freshness, no disclosure. Low and not Medium because the
  mark has to be known first. Not verified: no test was run; the class `shared` of the stale answer rests on
  rounds 2 and 3's reading of the marking stage; a virtual repository's path to its remote members was not
  followed; no public route was searched that would hand out the incarnation the mark is derived from.
- **Fix recommendation:** Drop `Via` in `stripRequest` and in `mainclient.stripped`: the Bastion is the client
  of the main installation, and a caller's intermediaries are not the main installation's hops. If loops
  through a Bastion are to be caught, the Bastion writes an entry of its own. Second line: on a recognized
  Bastion forward the main installation ignores received marks, or does not mark a copy served stale after a
  loop refusal as shareable. Better than both: forward an allow list of request headers (the credential,
  `Accept`, `Accept-Encoding`, what a format's handshake entry names) in place of the two deny lists.
- **Regression test:** `internal/bastion/engine`: a forward of a request with `Via` carries none at the fake
  main client. `internal/bastion/mainclient`: `stripped("Via")` is true. Both unit tests, bytes of data,
  milliseconds; no CI leg gains a second.
- **Dependencies:** 
  [SR-032](#sr-032)
  (same root, shares the allow-list fix); R-REPO-025 (loop mark), R-REPO-029 (stale serving), R-BAS-021.

<a id="sr-287"></a>

### SR-287: The Bastion's xorb number parser accepts a sign and has no lower bound

- **Severity / CWE:** Info / CWE-20
- **Status:** Suspicion. Verified: `xorbOf` checks length and a leading zero, then calls `strconv.ParseInt`,
  which accepts `+` and `-`; `serveXorb` refuses only `n >= xet.SynthXorbCount(size)`; the main installation's
  reader refuses `n < 0` as well. Not verified: that a spelling with a sign reaches `serveXorb` at all (the
  main installation's conditional request stands before it and should refuse), and what the range arithmetic
  does with a negative number.
- **Fixed:** 2026-12-25, by the change "a made-up feed position or block reason sent with a Bastion's token is refused as
  invalid instead of failing in the database or being stored" (package SRI-BASTIONINTAKE-1; R-HF-034, Q-BAS-851). The number is
  digits alone, the rule of the main installation's route. A unit test holds it. It was not reachable: the main installation's
  route refuses a sign before the Bastion answers.
- **Module:** Bastion
- **Location:** `internal/bastion/engine/xet.go:78-90` (`xorbOf`), `:136` (`serveXorb`); compare
  `internal/formats/huggingface/xet_read.go:416`
- **Description:** The Bastion and the main installation parse the same path element with different rules. The
  Bastion's is the looser one: a number with a sign parses, and a negative number passes the only bound. As
  traced, a xorb is served only after the main installation answered the exact path, so its check decides;
  the Bastion's own check is the second line and has a hole.
- **Trigger condition:** A caller who may read a Hugging Face repository through the Bastion and whose request
  for a signed number is answered by the main installation in a way the Bastion takes for a confirmation. No
  such answer was found.
- **Impact:** None shown. If the first check ever falls away (an answer served from a kept entry without a
  request), a negative number reaches the offset arithmetic of the xorb window.
- **Fix recommendation:** Accept digits only and refuse below zero:

  ```go
  for _, c := range num { if c < '0' || c > '9' { return "", 0, false } }
  if n < 0 || n >= xet.SynthXorbCount(size) { /* 404 */ }
  ```

- **Regression test:** `internal/bastion/engine`: table test of `xorbOf` with `+1`, `-1`, `01`, `1`; only `1`
  is accepted. Bytes, microseconds.
- **Dependencies:** none

<a id="sr-288"></a>

### SR-288: A feed cursor with a non-UUID ID becomes a database error instead of invalid_cursor

- **Severity / CWE:** Info / CWE-20 (improper input validation)
- **Status:** Confirmed
- **Fixed:** 2026-12-25, by the same change as SR-287 (package SRI-BASTIONINTAKE-1; R-BAS-015, Q-BAS-850). The main installation
  takes an entry's ID only as a lower-case UUID and a time only in the years 1 to 9999; anything else is `400 invalid_cursor`.
  Its builder ran both cursors on the test stack: `500` with the old code, `400` now. Unit tests hold it, and two cursors more
  in the integration area `bastioniface`.
- **Module:** Bastion
- **Location:** `internal/bastion/iface/cursor.go:49-70` (`ParseCursor`),
  `internal/bastionmain/feed.go:686-714` (`Read`, `read`),
  `internal/meta/postgres/queries/bastion_feed.sql` (`BastionFeedCursorState`:
  `sqlc.arg(cursor_id)::text::uuid`, `sqlc.arg(cursor_at)::text::timestamptz`)
- **Description:** `ParseCursor` accepts any base64url text of the form `<RFC 3339 time>|<non-empty text>`
  and does not check that the second part is a UUID. `Feed.read` hands it to the first query, where the cast
  fails, before `mustReset` could answer a reset. The error is no `errs.Error`, so `httpserver.Problem`
  answers it as an internal error and it is logged as one, where the spec's answer is `400 invalid_cursor`.
  The same holds for a time Go parses and PostgreSQL refuses (the year 0000); that part was read, not run.
- **Trigger condition:** A holder of a Bastion token sends `after` with such a cursor.
- **Impact:** A 5xx and an error log line per request from a caller input: noise in the error rate and the
  alerts, no data, no state change.
- **Fix recommendation:** `ParseCursor` refuses an ID that is no canonical UUID and a time outside the range
  the store holds (for example before 1970 or after 9999).
- **Regression test:** `internal/bastion/iface`: `ParseCursor` of an encoded `time|not-a-uuid` returns
  `ErrCursor` (unit, microseconds).
- **Dependencies:** none

<a id="sr-289"></a>

### SR-289: A reported block's reason is stored without a length or value check

- **Severity / CWE:** Info / CWE-20 (improper input validation)
- **Status:** Suspicion
- **Fixed:** 2026-12-25, by the same change as SR-287 (package SRI-BASTIONINTAKE-1; R-BAS-016, Q-BAS-851). A block's reason is
  one of the three words the guard writes, or the batch is refused with `422`. A unit test holds the guard's words and the list
  together.
- **Module:** Bastion
- **Location:** `internal/bastion/iface/usage.go:249-253` (`StatusBlock`), `:258-289`
  (`ReplicaStatus.Validate`), `internal/bastionmain/report.go:207` (`acceptStatus`)
- **Description:** `ReplicaStatus.Validate` checks a status's blocks for their number (100) and for a
  canonical prefix, and a handover failure's reason for its length (512 bytes), but not `StatusBlock.Reason`:
  neither a length nor the closed list of reasons the guard writes
  (`internal/bastion/guard/instance.go:277`). `acceptStatus` stores the status as JSON for the Bastions
  screen. The only bound is the body limit of the download intake.
- **Trigger condition:** A holder of a Bastion token reports a status whose blocks carry long or free text.
- **Impact:** None shown. Not verified: where the administrator's screens show the reason (the grep of
  `web/src/app/features/bastions` found the blocks' addresses, not the reason) and whether any reader treats
  it as one of a closed list. Stored free text from the DMZ side in an administrator's view is the risk to
  rule out; H-2282 already says the status is the Bastion's word.
- **Fix recommendation:** `Validate` holds the reason to the guard's closed list, or to a short bound of
  plain characters.
- **Regression test:** `internal/bastion/iface`: a status with a block whose reason is unknown or longer than
  the bound does not validate (unit, microseconds).
- **Dependencies:** H-2282

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-386 (`docs/spec/bastion.md`) | A holder of a Bastion token tests callers' credentials, names the caller's address and adds download events | Low | `internal/api/v1/bastion_check_api.go:159`, `internal/bastionmain/downloads.go:134` |
| H-2282 (`docs/spec/bastion.md`) | Usage and state of a replica are the Bastion's own word; the main installation only bounds them | Low | `internal/bastionmain/report.go:48` |
| H-2582 (`docs/spec/bastion.md`) | Served counts a Bastion reports move the statistics of the repositories distributed to it | Low | `internal/bastionmain/served.go:68` |
| H-439 (`docs/spec/bastion.md`) | The time of a download event is the Bastion's | Low | `internal/bastionmain/downloads.go:324` |
| H-446 (`docs/spec/bastion.md`) | The clients to the main installation and to a handover link run without the egress address policy | Low | `internal/bastion/mainclient/client.go:119`, `internal/bastion/handover/client.go:79` |
| H-2481 (`docs/spec/bastion.md`; closed by GAP-7 on 2026-12-26) | A shape answer is kept under the Bastion's caller without checking that the marking names that caller (dormant) | Low | `internal/bastion/engine/forward.go:299` |
| H-449 (`docs/spec/bastion.md`) | A range request costs a read of the whole object | Low | `internal/bastion/engine/serve.go:178`, `:229` |
| H-452 (`docs/spec/bastion.md`) | Entries of evicted bytes stay; a distinct query makes a new entry for the same bytes | Low | `internal/bastion/engine/entries.go:100` |
| H-2327, H-2335 (`docs/spec/bastion.md`) | A README is inserted into the page as rendered HTML (`template.HTML`); its safety is the sanitizer's | Low | `internal/bastion/gui/page/render.go:32` |
| H-428 (`docs/spec/bastion.md`) | The operations listener serves metrics without authentication | Low | `internal/bastion/server/server.go` (ops handler) |
| H-460 (closed by GAP-4a on 2026-12-26), H-387 (`docs/spec/bastion.md`) | The entry signing key and the Bastion token are bearer secrets on the Bastion; who holds them writes entries or speaks as the Bastion | Low | `internal/bastion/cache/sign.go:46`, `internal/bastion/mainclient/client.go` |
| H-2280 (`docs/spec/bastion.md`) | The main installation sets the Bastion's limits; a taken-over main installation loosens them | Low | `internal/bastion/settings` (not read) |
| H-458 (`docs/spec/bastion.md`) | The base URL a replica reports chooses among the listed addresses | Low | `internal/bastionmain/contact.go` |
| H-2443, H-2306, table at `docs/security/bastion.md:88` | The feed is not cut per registration: every Bastion token reads the revocations and change marks of the whole installation, a disabled one too | Low | `internal/bastionmain/feed.go:686` |
| H-1340 | A taken-over Bastion collects data keys through handover offers | Medium | `internal/api/bastionmark/mark.go:298-306` |
| H-2350 | Anyone can mint an anonymous registry token of a Bastion | Low | `internal/bastion/engine/registry.go:82` |
| H-2282 | The usage and the state a Bastion reports are its word | Low | `internal/bastionmain/report.go:119` |
| H-2326, H-2338 | Pages and searches over many addresses cost a Bastion's CPU | Low | `internal/bastion/catalogue/index.go:253` |
| H-2327, H-2335 | Authors' README HTML is shown on the Bastion's origin as the catalogue stored it | Low | `internal/bastion/gui/seo.go:460`, `:566` |
| H-460 (closed by GAP-4a on 2026-12-26) | Without a signing key the entries on the volume are not authenticated | Medium | `internal/bastion/cache/sign.go:76` |
| H-522 | The chart restricts no egress of the Bastion pods | Low | `deploy/helm/quader-bastion/templates/networkpolicy.yaml` |
| H-2305 | The Bastion token reads its registration's public catalogue in bulk | Low | `internal/api/v1/bastion_catalogue_api.go:108` |
| H-438 | The interface calls of a Bastion share the read budget of its token | Low | `internal/api/v1/bastion_catalogue_api.go`, `bastion_feed_api.go` |
| H-2480 (narrowed by GAP-7 on 2026-12-26) | A holder of a Bastion's token counts as one more deployment of the place | Low | `internal/bastionmain/contact.go`, `internal/meta/postgres/queries/bastion_contact.sql` |
| H-2481 (closed by GAP-7 on 2026-12-26) | A credential form the Bastion and the main installation read differently keeps a wrong answer (dormant) | Low | `internal/bastion/engine/forward.go` (`recordAnswers`), `internal/bastion/engine/credential.go` |
| H-2454, H-2455, H-2456 | Limits of the per-subject budgets across replicas and places | Low | `internal/bastion/engine/budget.go` |
| H-2292, H-2351 | The anonymous caller's copy of a document is served for the metadata period without a request | Low | `internal/bastion/engine/readflow.go:221` |
| H-2327, H-2335 | A catalogue README is rendered as HTML the main installation sanitised, trusted by the Bastion | Low | `internal/bastion/gui/seo.go:566` |
| H-2325 | The GUI's rebased pages trust the main installation's catalogue | Info | `internal/bastion/gui/rebase.go` |
| `docs/security/bastion.md:297` | Blocks and counters in Valkey are not signed; who writes Valkey blocks or unblocks | Medium | `internal/bastion/shared/valkey.go` (`valkeyBlocks`) |
| H-460, H-2316 (both closed by GAP-4a on 2026-12-26) | Without a signing key the entries and answers are not signed | Medium | `internal/bastion/server/server.go` (`buildDeps`) |
| H-2280 | The Bastion applies whatever settings the main installation pushes | Info | `internal/bastion/settings/holder.go` |
| H-1102 | A change of the malware settings gives no feed entry | Low | `internal/bastionmain/feed.go:81` |
| `docs/security/bastion.md:162`, Q-AUTHZ-235 | Declaring a token again lifts its revocation | Low | `internal/meta/postgres/queries/bastion_registration.sql:275` |
| H-2520 | While the main installation is unreachable, kept answers are served for the grace period | Low | `internal/bastion/answers/answers.go` |
| H-1340, H-1341 | Handover: limits of what the Bastion verifies of a store's answer | Low | `internal/bastion/handover/read.go` |
| H-2350 | The anonymous registry token is not verified, only its form | Info | `internal/bastion/engine/registry.go` |
| H-2305, H-438 | Unchanged from round 1 | Low | `docs/security/bastion.md` |
| H-2280 | The handshake's format table, configuration and switches are taken from whoever answers as the main installation; `iface` validates their form, not their origin | Medium | `docs/security/bastion.md:950` |
| H-2282 | `StateOf` of `internal/bastionmain/state.go` and the usage rows rest on what a Bastion reports | Low | `docs/security/bastion.md:973` |
| H-2291 | A registration without a matching egress network counts every caller as the Bastion's own address (`bastionForwarded` of `internal/app/wire_bastion.go`) | Low | `docs/security/bastion.md:1095` |
| H-2326, H-2338 | The documentation search of `internal/bastion/catalogue/docs.go` reads every entry that holds a common word | Low | `docs/security/bastion.md:1408`, `:1428` |
| H-386 | A token holder adds download events and served reports; `ServedReport.Validate` bounds their form only | Medium | `docs/spec/bastion.md:19091` |
| H-438 | The downloads call reads a body of about 22 MiB whole per batch inside the token's read budget (`downloadsBodyLimit`) | Low | `docs/spec/bastion.md:19230`, `:1173` |
| H-460 (closed by GAP-4a on 2026-12-26; the audit spool stays unsigned) | The reporter's spool lines and the catalogue's state record on the volume are not authenticated without a signing key | Medium | `docs/spec/bastion.md:19465` |
| H-389, H-2449 | Without Valkey the budgets, blocks and the usage buffer of this round's files count per replica | Low | `docs/spec/bastion.md:19136`, `docs/security/bastion.md:1673` |
| H-522 | The chart renders no egress rule for the Bastion pods | Medium | `docs/security/bastion.md:909` |

## Checked and found sound

| Defence | Where |
|---|---|
| A Bastion token is recognised before authentication; a request with one is held to the route families a Bastion may forward, everything else is refused | `internal/bastionmain/recognize.go` (`Recognize`, `forwardablePath`, `interfacePath`) |
| The interface routes (`handshake`, `check`, `feed`, `downloads`, `catalogue`) need a recognition with `Route`; a user credential alone never reaches them | `internal/api/v1/authorize.go` (`decide`, case `q.Bastion`), `internal/api/v1/bastion_services.go` |
| The caller's address a Bastion names is believed only when the connection comes from the registration's egress networks; `ParseEgress` refuses `/0`, host bits and more than 32 networks | `internal/bastionmain/recognition.go`, `internal/bastionmain/egress.go` |
| The headers `Quader-Bastion-Handover`, `-For-Head` and `-Source` are removed from every request that carries no recognised Bastion | `internal/bastionmain/recognize.go` |
| Rejected Bastion tokens are throttled per address before the token lookup | `internal/bastionmain/recognize.go`, `internal/bastionmain/authenticator.go` |
| A write through a Bastion is refused a second time behind the router (`403 read_only`), whatever the route table says | `internal/api/bastionmark/mark.go:150-330` (`Matched`, `writingKind`) |
| `absent` is marked only for a caller with a full read shape and a lookup that said absent, so a `404` kept by the Bastion tells an unauthorised caller nothing | `internal/api/bastionmark/mark.go` (`marking`, `classOf`) |
| `check` runs the caller's credential through the real authentication stage at the caller's address; it returns the subject, never a secret | `internal/api/v1/bastion_check_api.go:129-200` |
| Download events: batch size, event budget, a UUID ledger against replays, every field validated or clipped; actor ids that are not UUIDs become empty, text is clipped and NUL removed | `internal/bastionmain/downloads.go:134-380`, `internal/audit/row.go` (`toRow`) |
| A malformed audit row loses only itself: the writer falls back to one row at a time | `internal/audit/async.go` (`writeBatch`) |
| Served counts are written only for repositories joined to the reporting registration (`repository_bastion`) | `internal/meta/postgres/queries/bastion_downloads.sql` (`BastionServedStamp`), `internal/bastionmain/served.go` |
| Usage numbers are bounded (2^32 counts, 2^44 bytes) and replica rows are trimmed to the maximum per Bastion | `internal/bastionmain/report.go:48`, `internal/bastionmain/contact.go:60-200` |
| Token routes of a registration: create needs `endpoints:write`, revoke needs `endpoints:write` or `tokens:revoke`, checked in the handler where the operation is declared `authenticated` | `internal/api/v1/bastion_registrations_api.go:150-577`, `internal/api/v1/openapi.yaml` (`/bastions` paths) |
| The Bastion reads a credential from the request in the same order and by the same rules as the main installation (Authorization, download grant); the grant's form check equals the main installation's | `internal/bastion/engine/credential.go`, `internal/auth/stage.go:150-260`, `internal/bastion/iface/downloadgrant.go`, `internal/auth/downloadgrant/grant.go` |
| A download grant is verified by the main installation over host and path; the Bastion keeps its answer under a key of its own and never serves it on the form alone | `internal/bastion/engine/credential.go:193-213`, `internal/bastion/engine/linkflow.go` |
| Cookies, `X-Forwarded-*`, `Forwarded`, every `Quader-*` header, the conditional and range headers are not forwarded; the origin headers are written by the Bastion | `internal/bastion/mainclient/client.go` (`stripped`, `origin.apply`), `internal/bastion/engine/forward.go` (`stripRequest`) |
| No header a client can send is a credential at the main installation (no certificate-by-header path) | grep over `internal/` for forwarded client-certificate headers: none |
| The request target cannot hold a raw NUL (the HTTP parser refuses control characters), so a client cannot write the cache key's separator or one of the marks | `internal/bastion/engine/request.go:245`, `internal/bastion/engine/entries.go:22-36` |
| A kept entry is served only for the repository it was kept for and only with a full shape, a package answer or a URL answer of this caller; otherwise the main installation is asked | `internal/bastion/engine/readflow.go` (`fromEntry`, `keptFor`) |
| A response with `Vary: *`, `Authorization`, `Cookie` or `X-NuGet-ApiKey` is not kept | `internal/bastion/engine/entries.go:54-73` |
| Response headers pass an allowlist on replay and on pass-through; a `Location` that leaves the Bastion's own origin becomes `502` | `internal/bastion/engine/respond.go` (`replayHeader`, `keepHeader`, `locationError`) |
| Cached bytes are verified while served; the last 64 KiB are withheld until SHA-256 and length match; one range only | `internal/bastion/engine/serve.go:178-300` |
| Write-shaped reads: only the routes named `ReadsWithBody`, the body bounded by `max_forwarded_body` | `internal/bastion/engine/write.go` |
| No name on disk or in a bucket comes from request input: entries are named by the SHA-256 of the key, objects by their digest, replica and spool names by a strict pattern | `internal/bastion/cache/layout.go:30-140`, `internal/bastion/cache/volume.go:76-140`, `internal/bastion/cache/store.go`, `internal/bastion/cache/catalogue.go` |
| Entries are signed with HMAC-SHA-256 and verified on every lookup; a failed one is deleted and counted | `internal/bastion/cache/sign.go`, `internal/bastion/engine/entries.go:90` |
| The link to the main installation: `https` only, TLS 1.2 or newer, system roots plus the configured CA file, no redirect followed, no proxy | `internal/bastion/mainclient/client.go:52-125` |
| The handover link client: `https` only, no userinfo, the hosts of the Bastion and of the main installation refused, no redirect, no Quader header, the link kept out of errors, the data key destroyed | `internal/bastion/handover/client.go` |
| GUI pages are `html/template`; JSON-LD is written by `json.Encoder` with HTML escaping; the refusal page reflects no request input; CSP with a nonce and Trusted Types, `nosniff`, frame denial | `internal/bastion/gui/gui.go`, `internal/bastion/gui/page/render.go`, `internal/bastion/gui/page/refusal.go` |
| GUI data comes from the catalogue only: the path is made canonical and parsed, the snapshot must show the repository, a document's SHA-256 is verified before it is used | `internal/bastion/gui/data.go:1-330`, `:420-712`, `internal/bastion/catalogue/reader.go:215-330` |
| The client address comes from the resolver with the configured trusted proxies; the operations endpoints are on a listener of their own | `internal/bastion/server/server.go:655-735` |
| The stores of the engine are bounded by a count (see the first finding for what the count does not bound) | `internal/bastion/engine/lru.go`, `internal/bastion/engine/engine.go:206-253` |
| The marking is stripped from every answer of a request that is not a recognized Bastion forward, and before the stage writes its own | `internal/api/bastionmark/mark.go` (`Stage`, `stripWriter`, `markWriter.mark`) |
| `absent` only for a full shape and a proven absence; a handover only for an offered, non-routed forward; writing kinds are never marked for keeping | `internal/api/bastionmark/mark.go` (`marking`, `Matched`) |
| The marking's parser refuses an unknown class or shape, doubled or half package headers, limits without one token subject; a parse error keeps nothing | `internal/bastion/iface/marking.go:146-225`, `:361-453` |
| The entry key holds the target and each learned `Vary` header's value; every read computes the key after learning the names from the cache | `internal/bastion/engine/entries.go`, `internal/bastion/engine/readflow.go:33-55` |
| Step order of a request: host, block, path and token form, limits, refusal, disabled, credential, budget; the forwarded host only from a trusted peer | `internal/bastion/engine/request.go:60-674` |
| Path classification: registry addresses by the shared grammar, dot segments refused, bound prefixes compared byte for byte, core routes exact | `internal/bastion/engine/family.go` |
| The registry challenge's scope is built only of the distribution's name characters | `internal/bastion/engine/family.go:214-248` |
| Handover: strict decode, https link without userinfo or fragment, host not the Bastion's or the main installation's, expiry, size at most the offer, SHA-256 equal to the content address, key wiped | `internal/bastion/iface/handover.go`, `internal/bastion/engine/handover.go` |
| The catalogue path grammar on both sides: canonical escapes only, no dot or empty segment, no encoded slash, no control characters, bounded segments and path | `internal/bastion/iface/catalogue.go:440-691` |
| Batch frames: header line bounded at 8 KiB, strict decode, compressed size checked against the bound before the allocation | `internal/bastion/iface/catalogue.go:740-791` |
| The Bastion's documents are verified by SHA-256 before use; the catalogue builder reads as the anonymous caller under the registration's distribution ceiling | `internal/bastion/catalogue/sync.go:250-523`, `internal/bastionmain/catalogue/builder.go:284-445` |
| Pages: `html/template`, JSON-LD through the JSON encoder with HTML escaping, canonical and alternate URLs from the configured base URL, sitemap through `xml.EscapeText` | `internal/bastion/gui/seo.go`, `gui.go`, `crawl.go`, `gui/page/render.go`, `gui/page/address.go` |
| The guard answers before any page or read; IPv6 by /64; bounded maps; fail-open on a shared-state error is the documented choice | `internal/bastion/guard/instance.go`, `ceiling.go`, `keyedlock.go`, `guard.go` |
| Cache encryption and signing: HKDF-SHA-256 derivations of a 32-byte key, keyed names, MAC over domain, key and payload, constant-time compare | `internal/bastion/cache/crypt.go`, `sign.go` |
| The token file: syntax and checksum checked, only the 12-character hint is logged, errors never hold the content | `internal/bastion/mainclient/token.go`, `reload.go` |
| Interface endpoints of the main installation: handshake, check, feed, projects with declared permissions; status stored only for the replica of the recognition | `internal/api/v1/bastion_handshake_api.go`, `bastion_projects_api.go`, `internal/bastionmain/report.go` |
| Registration token and signed request forms: form checks only, unverified claims can only lower rights | `internal/bastion/iface/regtoken.go`, `signedrequest.go` |
| Main-side helpers: absence proof, spooled and in-flight fills, shape resolver, route, handover offer, distribution | `internal/bastionmain/absence.go`, `spooled.go`, `inflight.go`, `shape.go`, `shape_resolver.go`, `route.go`, `handover.go`, `distribution.go` |
| Chart: non-root, read-only root file system, no service account token, ingress policy | `deploy/helm/quader-bastion/templates/workload.yaml`, `networkpolicy.yaml`, `values.yaml` |
| Four validity rules of a kept answer (period, grace, token expiry, feed entry after obtaining, history start) | `internal/bastion/answers/answers.go` (`State.Check`, `FeedLog`) |
| Answers in Valkey are signed with HMAC over kind and key hash and verified on read | `internal/bastion/shared/valkey.go`, `internal/bastion/shared/shared.go` |
| Handshake, feed poll, reset, unknown feed kind applied as the widest drop (grants), same-origin check of the main address | `internal/bastion/link/link.go:120-758` |
| Stored settings are decoded strictly and validated (figures at least 1, shares 0 to 1, canonical prefixes) | `internal/bastion/settings/settings.go` (`LoadStored`), `internal/bastion/iface/configuration.go:250-445` |
| Object names of the cache come from validated parts; verifying reader withholds the last 64 KiB until hash and length match | `internal/bastion/cache/core.go`, `verify.go`, `bucket.go`, `foreign.go` |
| Sealed objects are bound to their key; spool has a byte budget | `internal/bastion/cache/sealed.go`, `spool.go`, `fill.go` |
| Handover read: SHA-256 compared in constant time at the end, exact length, encrypted read through blobcrypt | `internal/bastion/handover/read.go` |
| Catalogue frames are checked against the paths asked for | `internal/bastion/mainclient/catalogue.go` |
| Headers never forwarded: cookie, forwarded-for families, `Quader-*`, conditionals, range, NuGet API key, hop-by-hop | `internal/bastion/engine/forward.go:206` (`stripRequest`) |
| A shared answer that varies by `Authorization`, `Cookie`, the NuGet API key or `*` is not kept | `internal/bastion/engine/entries.go:54` (`varyNames`) |
| Registry token form bounded to 16 KiB; anonymous token and anonymous catalog handled without the main installation | `internal/bastion/engine/registry.go` |
| Credential order and `Authorization` parsing equal the main installation's stage for the forms the Bastion serves | `internal/bastion/engine/credential.go`, `internal/auth/stage.go:60-600` |
| A body read is refused over `max_forwarded_body` before a byte is read; the miss is admitted before the body | `internal/bastion/engine/write.go:19-60` |
| Rebase replaces an origin only where the authority really ends (`continuesAuthority`) | `internal/bastion/gui/rebase.go` |
| `template.HTML` only for the legal pages (sanitised at start) and the catalogue README (documented) | `internal/bastion/legal/legal.go`, `internal/bastion/gui/seo.go`, `internal/bastion/gui/data.go:325-425` |
| No `innerHTML` or `bypassSecurityTrust` in the Bastion's web sources (grep, non-spec files) | `web/src/bastion` |
| Token and signing key are read from files; nothing of them is logged | `internal/bastion/server/server.go:254-360`, `cmd/quader-bastion/main.go` |
| A reported download's path and user agent are clipped to 4096 bytes | `internal/bastion/engine/serve.go` (`downloadEvent`) |
| Registration, contact, declared tokens: token compared by hash, place bound to the token | `internal/bastionmain/registrations.go:1-530`, `contact.go`, `declared.go`, `internal/api/v1/bastion_handshake_api.go` |
| Marking classes: a document is shared only for a full read; absent only for a proven 404 with full shape | `internal/api/bastionmark/mark.go:150-451` |
| A malware finding gives a content entry by digest and forces a conditional request (lead of module 13) | `internal/bastionmain/feed.go:60-125`, `internal/bastion/engine/readflow.go` (`withdrawn`) |
| A registration's update, handover, egress, deletion and token calls validate, lock the row, check the revision, refuse a declared registration and write an audit event | `internal/bastionmain/registrations.go:520-921` |
| Limits are probed through `iface.Configuration.Validate`; a damaged stored column yields zero values a Bastion refuses | `internal/bastionmain/configuration.go` |
| Journal replays validate UUIDs and masked networks, hold at most `MaxEgress` and only narrow (remove egress, never disable more lightly) | `internal/bastionmain/egress_journal.go`, `distribution_replay.go`, `binding.go`, `stages.go` |
| The public catalogue reads every document as the anonymous caller through the registration; 401, 403 and 404 mean none | `internal/bastionmain/catalogue/builder.go` (`reader.get`), `internal/app/wire_bastion_catalogue.go:60-340` (`chainRenderer`) |
| The catalogue strips principals, triage members, scanner versions, counters and upstream URLs outside the formats' public presets; management links are rewritten or nulled; paths pass `ParseCataloguePath`; oversized documents are left out | `internal/bastionmain/catalogue/prepare.go`, `render.go`, `store.go:1-405` |
| Forwarded address and host count only when the request came from the registration's own networks; a Bastion check runs with no served rules | `internal/app/wire_bastion.go` (`bastionForwarded`, `bastionCheckStage`) |
| The downloads and services routes bound the body, decode strictly and admit only the registration's own route | `internal/api/v1/bastion_downloads_api.go`, `bastion_services.go` |
| Wire types decode strictly and validate: format table and body routes fail closed, served reports (UUID, SHA-256 form, counts, no duplicate), usage rows (at most 10,000, counts not negative), packages in one spelling, catalogue changes (rising seq, path, hash form, cursor) | `internal/bastion/iface/wire.go`, `contact.go`, `served.go`, `source.go`, `version.go`, `package.go`, `usage.go`, `catalogue.go:1-380`, `configuration.go:1-250` |
| Listeners have header, idle and stall timeouts, a header size bound and a connection cap; the client chain resolves the address with `server.trusted_proxies` only | `internal/bastion/server/server.go:1-260`, `360-822`, `connlog.go`, `shared.go`, `status.go` |
| The main client bounds interface bodies, classifies refusals and sets `Quader-Bastion-*` itself after dropping every caller `Quader-*` header; a caller cannot produce an interface mismatch | `internal/bastion/mainclient/client.go:120-700`, `mainclient.go` |
| Only a token refusal on the Bastion's own calls or an interface mismatch marks the link unreachable; a failing forward does not | `internal/bastion/link/guard.go`, `link.go:1-120`, `585-640` |
| Replayed and kept headers are allow lists; `Location` is checked; CORS headers are not replayed; a 401 is never kept and a `none` shape's 401 is written by the Bastion | `internal/bastion/engine/respond.go:109-355`, `forward.go:355-515` |
| HEAD fills, disable, package answers, single flight, background checks and the link route hold their bounds; a waiter decides again after a failed leader | `internal/bastion/engine/headfill.go`, `disable.go`, `packages.go`, `flight.go`, `background.go`, `quiet.go`, `shape.go`, `linkflow.go`, `readflow.go:255-404` |
| Budget counters are named by a SHA-256 of the subject, blocks and limited marks are capped, a refusal's undo releases its own count; the usage buffer folds past 100,000 rows | `internal/bastion/budget/budget.go:1-470`, `615-692`, `pace.go`, `internal/bastion/usage/usage.go` |
| The main-call slot budget cannot go negative, a waiter is granted or abandoned exactly once, anonymous callers hold their share only | `internal/bastion/mainclient/budget.go` |
| The token file reload keeps the token in use on a refused file and logs the hint only | `internal/bastion/mainclient/reload.go` |
| The served counters cap at 100,000 contents and count the rest as lost; the download buffer and the spool are bounded, a bad spool line is skipped | `internal/bastion/downloads/served.go`, `reporter.go:100-137`, `455-566`, `internal/bastion/cache/spool.go` |
| The catalogue's state record and shards decode strictly, name content addresses only and are opened with SHA-256 and size checks; sync verifies every frame | `internal/bastion/catalogue/state.go`, `catalogue.go`, `origin.go`, `grade.go`, `sync.go:1-255`, `docs.go` |
| Handover outcomes hold at most `MaxStatusHandovers` connections and clip a reason to 512 bytes | `internal/bastion/handover/outcomes.go` |
| The index page sets the nonce first, takes the theme from a closed list checked by a regex, and redirects only to `/ui/`; CSP, nosniff and COOP are set | `internal/webui/webui.go:250-474`, `internal/bastion/iface/configuration.go:57-90` |
| The Bastion's own web sources hold no HTML sink (`innerHTML`, `document.write`, `eval`, location writes) | `web/src/bastion` (grep), `web/src/bastion/data/http.ts`, `public/scheme.js` |
| CORS on `/api/v1/` answers `Vary: Origin` only for a configured origin, so the Bastion's key space does not grow with a caller's `Origin` | `internal/api/v1/cors.go:30-100` |
| The built-in format table and the built-in configuration are validated at start; the catalogue's formats document is re-encoded from typed fields | `internal/bastion/settings/formats.go`, `builtin.go`, `internal/bastionmain/catalogue/formats.go` |
| The catalogue trigger fires on `repo_config`, `authz`, scan, signature and Bastion areas and only enqueues the builder | `internal/app/wire_bastion_catalogue.go:340-494` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| Question: does an access change that alters neither the public set nor a unit's fingerprint (a pattern-scoped permission) leave that unit's documents in the public catalogue until something else changes? | The builder was read whole; the fingerprint SQL (`internal/meta/postgres/queries/bastion_catalogue.sql:115-175`) was not compared field by field with what the anonymous rendition depends on |
| Question: do further forwarded request headers change an answer the Bastion keeps? | `Accept`, `Accept-Encoding`, `Cache-Control`, `Via`, `Origin`, `Sec-Fetch-*` were followed; the formats' handlers were searched by grep, not read |
| Question: does a virtual repository pass a loop refusal of a remote member on as stale serving? | Only the remote engine's path was traced for this round's finding |
| Questions open from earlier rounds: which formats answer a private-class document with `Vary`; a setup where the anonymous and the full rendition diverge without a feed entry; whether every format marks a 404 with a long query absent; where the administrator's screens show a reported block's reason | Need the formats' rendition code and `web/src/app`, both other modules' |
| `internal/bastion/throughput/throughput.go` | Function list only; it paces bytes, takes no caller data |
| `internal/bastion/budget/budget.go:470-615` (leases, hour bytes, flush) | Not reached |
| `internal/bastion/shared/local.go`, `bytes.go`, `lru.go` bodies | Grep only; in-memory counters behind the budgets |
| `internal/bastion/downloads/reporter.go:137-455` | Send loop; its bounds and its spool were read |
| `internal/bastion/cache/room.go`, `fault.go`, `cache.go`, `bucket.go`, `foreign.go`, `verify.go` | Not reached in four rounds; rounds 1 and 3 read the store, the seal and the signature |
| `internal/bastion/server/server.go:260-360`, `internal/bastion/metrics/metrics.go`, `internal/bastion/gui/page/texts.go` | Wiring, metric names and texts |
| `web/src/bastion` pages beyond the grep for HTML sinks | They reuse components of `web/src/app`, another module |
| Bodies of `docs/security/bastion-handover.md` and `docs/spec/bastion.md` | Read by grep and by section |

## Notes

**Round 1.**

TLS and link facts, as read in `internal/bastion/mainclient/client.go` and `internal/bastion/handover/client.go`:

- `bastion.main.url` and `bastion.main.packages_url` must be `https`; the client refuses to start otherwise.
- Minimum TLS 1.2 (not 1.3) for the link and for handover links; trust is the system roots plus
  `bastion.main.ca_file`, read again without a restart. No pinning, no client certificate.
- The Bastion proves itself by a bearer token only (`qdr_bst_`, as `Authorization: Bearer` on interface calls
  and as `Quader-Bastion-Authorization` on forwards). There is no request signature, nonce or channel binding:
  a stolen token is usable from any address for the interface routes; only the caller-address claim is tied
  to the registration's egress networks. Replay protection of interface calls is TLS; download events and
  served reports are deduplicated by a UUID ledger.
- Feed entries carry no signature of their own: feed integrity is TLS plus the token.
- No redirect is followed by either client; the proxy of the environment is not used.
- No post-quantum key exchange is configured explicitly; what the Go runtime offers by default applies. The
  minimum of 1.2 admits handshakes without it.
- The GUI has no host check of its own (the engine's `stepHost` covers engine paths); it renders absolute URLs
  from its configured base URL, not from the request's Host, so no reflection was found.
- A value `md5()` in migration 00142 (`audit_download_key`) was met while tracing download events; it is a row
  key outside this module, not a security use.

**Round 2.**

- Round 1 called the forward's header handling sound for credentials and conditionals. That stands; the
  first two findings are about request headers it did not name (`Cache-Control`, `Accept`).
- Round 1's open question on the pages and the `Host` header: the pages do not check the host themselves, the
  engine's host step runs first, and every absolute URL a page writes comes from the configured base URL.
- Round 1's open question on `Accept-Encoding`: the caller's header is forwarded, the compress middleware
  answers `Vary: Accept-Encoding`, and the Bastion keys the variant on it. Sound.
- `internal/bastionmain/distribution.go:19-22` still says that nothing decides a request on the distribution
  yet; `internal/authz` enforces it (R-AUTHZ-043). A stale comment, no flaw.
- The signer's MAC input is `domain, 0, key, 0, payload`, and a cache key can itself hold a 0 byte (the
  `Vary` separator). No ambiguity was found, since the payload is JSON without a raw 0 byte, but a
  length-prefixed encoding would make that independent of the payload's form.
- A stale document is also kept as `shared` when the main installation serves it because the upstream
  failed; that is the documented stale-if-error behaviour and differs from the first finding in that no caller
  chooses it.
- No build, test or request was run; every statement is from reading the code at commit `304ce25f3f`.

**Round 3.**

- Addition to round 1's finding
  [SR-031](#sr-031):
  the store of private copies (`e.priv`) is bounded by bytes, but `privPut`
  (`internal/bastion/engine/answerstore.go:421`) counts `len(Body)+len(ETag)+256` per copy; the key (credential
  key plus request target) and the kept headers are not counted. Fix it with that finding.
- Not a finding, noted: a token sent as Basic password and as Bearer shares one credential key
  (`internal/bastion/engine/credential.go`), while the main installation refuses Basic when
  `auth.clients.basic.enabled` is off (`internal/auth/stage.go`, `byToken`). A refused Basic use keeps an
  invalid answer that also refuses the same token's Bearer use for the period. Only the token's holder can
  cause it; it belongs to the class H-2481 documents.
- Not a finding, noted: `settings.Exempt` (`internal/bastion/settings/settings.go`) looks an IPv6 address up
  by the first address of its /64. An exempt prefix longer than /64 that contains that first address exempts
  the whole /64; a prefix of /64 or shorter behaves as written. An administrator's setting, Info at most.
- `docs/projektplan/SECURITY_REPORT.md` holds no question of another module for module 12. Module 13's focus
  names a bypass of the malware gate through the Bastion: a finding gives a content entry by digest and the
  entry is not served without a conditional request; a change of the settings gives none (H-1102).
- The first finding's reach is bounded by what the replica already learned: once a full reader's fetch of the
  same target taught the Vary names, the anonymous copy's key holds the values.
- All statements come from reading the tree at the checked-out commit (`304ce25f3f`). No build, no test and no
  request was run.

**Round 4.**

- The finding of this round and round 2's `only-if-cached` finding have one root: the Bastion forwards a deny
  list of the caller's request headers (`stripRequest`, `stripped`), and the main installation reads some of
  them before it knows the request is a Bastion's forward. Fixing the headers one by one leaves the next one
  open; an allow list closes the class. Neither `docs/spec/bastion.md` nor `docs/security/bastion*.md` names
  `Via` (grep).
- `publicWiki` and `holders` of `internal/bastionmain/catalogue/builder.go` match `rp.name() == h.Key` or
  `rp.key == h.Key`. The API writes the qualified name (`internal/api/v1/packages_api.go:860`), so the bare-key
  branch is dead today. It would match a repository of another project with the same key if a holder ever
  carried a bare key; removing the branch costs nothing.
- `UsageReport.Validate` bounds the rows and their counts; the length of `Overflow` and of a row's strings is
  bounded by the body limit only. This is the word of a token holder (H-2282), so no finding.
- `internal/bastion/shared/local.go` keeps 100,000 keys per map and an evicted block starts again (Q-BAS-128,
  documented behaviour); read by grep only.
- Rounds 1 to 3 called `stripRequest` sound for the headers they followed. This round's finding is in that
  function; the earlier statement holds for the headers it lists, not for the ones it leaves out.
- After four rounds what is unread is counters, pacing, storage plumbing and texts. The open questions need the
  formats' handlers and the catalogue's fingerprint query compared with the rendition, which is work for the
  modules that own them (formats, meta) with this file as the lead.
