# Security review · module 1: HTTP edge

Part of the [security review report](../SECURITY_REPORT.md): what 2 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/httpserver`, `internal/api/{edge,dispatch,login,rawfiles}`,
`internal/{webui,wellknown,docserver,docsite,statusbadge,avatar,legaltext,hopmark}`, of `internal/api/v1`: `cors.go`,
`bound_host.go`, `endpoint_ratelimit.go`, `ratelimit.go`, `idempotency.go`, `request_bounds.go`, `decode.go`, `etag.go`,
`path.go`, `paging.go`, `handlers.go`; `internal/auth/csrf_routes.go`.
Focus: how a request is classified and routed (surface and family of a path, decoded against escaped paths, what a stage skips
for a path it does not serve); host and forwarding headers and the client address; CORS; CSRF on session requests; cookies; the
general and per-endpoint rate limits; idempotency keys (replay across credentials); request bounds and decoding; compression of
answers that hold secrets; ETags; paging; the Content-Security-Policy and the other response headers; open redirects and return
URLs; the static UI and documentation servers (paths, traversal, caching); well-known documents; the status badge's SVG; avatar
upload and processing; headers and content types of raw file serving; the login pages.

## Findings

1 Medium · 3 Low · 2 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-005](#sr-005) | Medium | Confirmed | A path that holds `/-/npm/v1/oidc/` anywhere is classed as ci_exchange and passes stage 7 unlimited |
| [SR-063](#sr-063) | Low | Confirmed | The scan walk of a JPEG avatar stops at a byte the decoder skips, so the scan and visit bounds do not hold |
| [SR-064](#sr-064) | Low | Confirmed | The listeners accept RSA certificates and offer RSA-authenticated TLS 1.2 suites, and TLS 1.2 is the default |
| [SR-065](#sr-065) | Low | Confirmed | The connect start changes state on a GET and refuses only two values of Sec-Fetch-Site |
| [SR-259](#sr-259) | Info | Suspicion | A stored idempotent outcome is replayed to any credential of the same principal, and the query is not compared |
| [SR-260](#sr-260) | Info | Suspicion | The compression backstop for secrets looks at each write alone once gzip has started |

<a id="sr-005"></a>

### SR-005: A path that holds `/-/npm/v1/oidc/` anywhere is classed as ci_exchange and passes stage 7 unlimited

- **Severity / CWE:** Medium / CWE-863 (CWE-436, CWE-770)
- **Status:** Confirmed (the classification, the three stages that skip, the router and the `/files/` handler were
  read end to end; not measured on a running system; `/v2/` and the content route only reasoned, see below)
- **Fixed:** 2026-12-23, by the change "a path that merely contains npm's token-exchange path is limited and signed in like
  every other request" (package SRF-EDGE-1; R-EP-005, Q-ARCH-1570). It held: on the role `packages` a download whose path held
  the marker reached its handler with no charge, and a deploy beyond the burst answered 200. The exchange is recognised only at
  `/-/npm/v1/oidc/…` and right below `/api/npm/<project>/<repository>/` (`npmExchange`, `internal/httpserver/surface.go`), and
  an endpoint's router answers 404 for a family it does not serve before any handler runs.
- **Module:** HTTP edge
- **Location:** `internal/httpserver/surface.go:50` (`familyOfPath`), `internal/httpserver/surface.go:109`
  (`servesPath`), `internal/httpserver/surface.go:126` (`ServesRequest`), `internal/api/v1/ratelimit.go:163`,
  `internal/api/v1/ratelimit.go:198` and `:440` (`NewRateLimit`, `familyServed`), `internal/auth/stage.go:221`
  (`rulePaths`), `internal/api/rawfiles/handler.go:134` and `:179` (`ServeHTTP`, `serve`)
- **Description:** `familyOfPath` decides the route family of a request path with
  `strings.Contains(path, "/-/npm/v1/oidc/")`, and that case stands before the cases of `/api/v1/` and `/files/`.
  The marker is not anchored to a registry address (the authentication stage's `isExchangeRoute` is: it parses
  the address). So a path such as `/files/<project>/<repo>/<any>/-/npm/v1/oidc/<any>` is of the family
  `ci_exchange` for every stage that asks `Endpoint.ServesRequest`, while the router matches patterns, not
  request paths, and still sends it to the handler of `GET /files/{projectKey}/{repoKey}/{path...}`.
  Where the endpoint does not serve `ci_exchange` (`ServesRequest` false), stage 7 calls `next` at once
  (`!familyServed(r)`), the header and CORS stages treat the request as foreign, and `rulePaths` hands the
  authentication stage two empty paths. The design relies on the answer then being the one of an unknown path
  ("its answer, before and after authentication, is the one of GET /does-not-exist"). The dispatcher holds that
  (`dispatcher.go:388` answers 404), `rawfiles.Handler` does not: it never asks `ServesRequest`, authorizes the
  caller on the repository and serves a local repository's file. `limits.FromContext` is nil there, so the
  download is neither refused nor counted. `repository.CheckPath` accepts a segment `-`, so such an item path
  can exist. The same skip holds for `/api/v1/...` paths with the marker on a process that does not serve
  packages (`exchangeBelowRegistry` needs `Serves(packages)`): no `api_read`, `api_write` or `api_anonymous`
  class and none of the API's headers (`Cache-Control: no-store`, CSP, `Referrer-Policy`) on the answer.
- **Trigger condition:** Any caller the endpoint admits, anonymous included where the endpoint allows anonymous
  requests and the repository is public. Configuration: the chart's default topology (role `packages`, whose
  families are `packages` and `files`), or any endpoint whose surface holds `files` or `api` without
  `ci_exchange`. Not on role `all` or `web` with the full surface. The byte limits need a file at such a path
  in a local repository; a caller with the deploy action can create one through `/files/` (generic is no
  `RawDeployer`, so the PUT also reaches `h.put` unlimited). Requests for paths that do not exist need nothing.
- **Impact:** The request figures and download limits of the profiles and the class `api_package_write` do not
  apply to these requests: in `enforce` nothing refuses them, in `audit` nothing counts them. A caller reads a
  file at such a path without byte or request limit, and sends any number of requests that each cost the
  authentication, the repository lookup and the authorization (a database-backed path without a limit). A
  tenant can place its own downloads outside its quota. No access decision is skipped: authentication and the
  repository authorization still run.
- **Fix recommendation:** Anchor the classification, and make the handler fail closed like the dispatcher.
  ```go
  // surface.go: the exchange is a route below a registry address, not a substring
  func npmExchange(path string) bool {
      rest, ok := strings.CutPrefix(path, "/api/")
      if !ok || strings.HasPrefix(path, "/api/v1/") { return false }
      parts := strings.SplitN(rest, "/", 4) // <format>/<project>/<repo>/<rest>
      return len(parts) == 4 && strings.HasPrefix(parts[3], "-/npm/v1/oidc/")
  }
  // rawfiles.Handler.ServeHTTP and the API mux: the question the dispatcher asks
  if ep := httpserver.EndpointFrom(r.Context()); ep != nil && !ep.ServesRequest(r.URL.Path) { /* 404 */ }
  ```
  A test over the route table should assert that every request path a registered pattern can match has the
  family of its pattern.
- **Regression test:** `internal/httpserver`: table test, endpoint with surface `[packages, files]`:
  `ServesRequest("/files/p/r/a/-/npm/v1/oidc/b")` is true and `familyOfPath` is `files`; the same for an
  `/api/v1/projects/p/repositories/r/content/a/-/npm/v1/oidc/b` path and family `api`. `internal/api/v1`:
  stage 7 with a fake engine on such a `/files/` path calls the engine once. Bytes, milliseconds.
- **Dependencies:** R-EP-005, Q-ARCH-302, Q-ARCH-306, Q-HA-72 (b), H-1015 (mode `audit` has no request limit)

<a id="sr-063"></a>

### SR-063: The scan walk of a JPEG avatar stops at a byte the decoder skips, so the scan and visit bounds do not hold

- **Severity / CWE:** Low / CWE-436 (CWE-400)
- **Status:** Confirmed for the difference of the two parsers (both read: `walkJPEG` and Go 1.27.5
  `image/jpeg/reader.go:542`); the CPU cost is reasoned from the code and the documented figures, not measured
- **Fixed:** 2026-12-23, by the change "a crafted JPEG avatar can no longer hide its scans from the check that bounds decoding
  time and memory" (package SRL-AVATAR-1; R-API-055, Q-UI-174, Q-UI-2613). The walk steps over a byte between two segments as
  Go's decoder does, so it counts every scan the decoder reads. The regression test proposed below does not show the finding: a
  zero byte directly before a second scan still belongs to the first scan's data. The builder's tests put the byte before the
  first scan and after a segment between two scans. What this change left was H-4895, found by the builder: a second frame
  header replaces the shape the estimate is made of; a file of 33 KB was estimated at 20 MiB and allocated 80 MiB before the
  decoder refused it (measured). H-4895 is closed since the same day by the change that brought the pictures of projects and
  repositories: the walk refuses a second frame header before a decoding slot is taken
  ([Q-API-626](../../spec/api-and-ui.md#q-api-626--a-jpeg-with-a-second-frame-header-is-refused-before-a-slot-is-taken)).
- **Module:** HTTP edge
- **Location:** `internal/avatar/process.go:377` (`walkJPEG`, the return at `:383`), `internal/avatar/process.go:158`
  (`Process`), `internal/avatar/process.go:267` (`decode`)
- **Description:** `walkJPEG` counts the scans and the block visits of an upload before the decode and returns
  `ErrComplex` above `MaxScans` (64) or `MaxBlockVisits`. At a position where a marker is expected and the byte
  is not `0xFF` it returns the counts so far without an error ("left to the decoder to refuse"). The decoder
  does not refuse: `image/jpeg` treats bytes between segments as extraneous data and skips them until the next
  `0xFF`, then goes on with the segments that follow. A stray SOI marker (`0xFFD8`) is a second case: the walk
  steps over two bytes, the decoder reads a length and skips that many. So every scan after the first such
  byte is decoded but never counted, and `decodeCost` and the two bounds judge a file by a prefix of it.
- **Trigger condition:** Any signed-in user (kind user or break-glass) with `PUT /api/v1/users/me/avatar`, a body
  of at most 1 MiB, inside the write class of the rate limits. No special configuration.
- **Impact:** The only bound left is `DecodeTimeout`: a decode runs up to 5 s of CPU instead of the 0.47 s the
  security page states for the slowest accepted image (`docs/security/user-avatars.md`, H-560, H-640). Two such
  uploads hold both decode slots of a replica; other users' uploads get 503 `server_busy` for that time, and a
  steady stream keeps about two cores of each API replica busy. No memory safety or data impact.
- **Fix recommendation:** Let the walk follow the decoder or refuse what it cannot follow.
  ```go
  if data[off] != 0xFF {
      return sh, ErrCorrupt // or: off++; continue, as image/jpeg skips extraneous bytes
  }
  // and treat 0xD8 after the first two bytes as a segment with a length, as the decoder does
  ```
  Refusing is the smaller change: an encoder writes no bytes between segments before EOI.
- **Regression test:** `internal/avatar`: take the package's small progressive fixture, insert one zero byte
  before the second SOS marker and append more than `MaxScans` scan headers; `Process` must return
  `ErrCorrupt` or `ErrComplex`, never a picture. A second case with a stray `0xFFD8`. Kilobytes,
  milliseconds.
- **Dependencies:** H-560, H-640 (the documented bounds this finding weakens), Q-UI-174

<a id="sr-064"></a>

### SR-064: The listeners accept RSA certificates and offer RSA-authenticated TLS 1.2 suites, and TLS 1.2 is the default

- **Severity / CWE:** Low / CWE-327 (policy)
- **Status:** Confirmed (code read); which certificate an installation loads is the operator's
- **Fixed:** 2026-12-24, closed by documentation, by the change "the security pages say where TLS 1.2 and RSA are still
  accepted, why, and how to switch them off" (package SRL-CRYPTODOC-1; R-ARCH-035, H-5029). TLS 1.2 stays the default because
  some package clients end there, and an RSA certificate is served when the operator loads one. H-5029 names both, what holds
  anyway and the strict setting. Nothing in the product changed.
- **Module:** HTTP edge
- **Location:** `internal/httpserver/tls.go:142` (`tlsVersion`), `internal/httpserver/tls.go:156` (`cipherSuites`)
- **Description:** The owner's policy is no RSA and post-quantum where possible. `cipherSuites` lists the three
  `TLS_ECDHE_RSA_*` suites beside the ECDSA ones, nothing refuses an RSA key pair at load, and an empty
  `min_version` is TLS 1.2. A TLS 1.2 handshake has no hybrid post-quantum key exchange; TLS 1.3 gets Go's
  default groups (`CurvePreferences` is not set, so `X25519MLKEM768` is offered first by the Go default).
  The page `transport-encryption.md` says "no RSA key exchange", which is true, but RSA authentication stays.
- **Trigger condition:** An operator who loads an RSA certificate, or a client that negotiates TLS 1.2.
- **Impact:** No direct attack. A deviation from the stated policy: RSA signatures on the handshake, and
  recorded TLS 1.2 traffic is not protected against a later quantum attacker.
- **Fix recommendation:** Default `min_version` to 1.3; refuse or warn at load for a leaf whose public key is
  RSA; drop the `ECDHE_RSA` suites if TLS 1.2 stays, and say in the reference that TLS 1.2 then needs ECDSA.
- **Regression test:** `internal/httpserver`: `tlsVersion("")` is TLS 1.3; a listener built with an RSA pair of
  the test fixtures fails with a clear error (or logs the warning). Milliseconds.
- **Dependencies:** none

<a id="sr-065"></a>

### SR-065: The connect start changes state on a GET and refuses only two values of Sec-Fetch-Site

- **Severity / CWE:** Low / CWE-352 (cross-site request forgery)
- **Status:** Confirmed. Traced: the route, its one origin guard, the cookie that reaches it, the flow state and the
  callback's binding. Not verified: whether a provider grants without asking again (that is the provider's behaviour,
  not Quader's code), which decides whether the flow ends without a second act of the user.
- **Fixed:** 2026-12-24, by the change "connecting an account at a CI provider starts only from Quader's own pages, not from a
  link in a mail or on another site" (package SRL-CONNECT-1; R-AUTH-047, R-AUTH-012, Q-AUTH-702). The start stays a `GET` and
  goes on only when `session.SameOrigin` holds; anything else returns to Connected accounts with `connect=failed` and no flow
  cookie. Run by the builder with Chromium 156, Firefox 157 and WebKit 27.2 (Safari itself was not run): a click on Connect
  works in all three, the address opened directly and a link on another site fail. A new tab by ⌘-click fails in WebKit, which
  sends `none` there; that is left. What stays is H-4983: a link in a README on Quader itself still starts a connect
  (SRF-READMEAUTH-1).
- **Module:** HTTP edge
- **Location:** `internal/api/login/connect.go:32` (`HandleConnectStart`, the guard at line 39),
  `internal/api/login/login.go:108` (the route), `internal/ci/account/service.go:251` (`Start`), `:304` (`Callback`),
  `internal/auth/session/cookie.go:58` (the session cookie is `SameSite=Lax`), `internal/auth/csrf_routes.go`
  (`SessionMethodGaps` does not see the route).
- **Description:** `GET /auth/connect/{provider}/start` begins the connect of an account at a CI provider for the
  session of the cookie. The handler reads the session cookie itself, with `session.CookieValue`, because the
  authentication stage accepts no session below `/auth/`. So neither the CSRF token nor `session.SameOrigin` of
  `internal/auth/session/csrf.go:77` runs, and the start-up check `SessionMethodGaps` covers only routes of the stage.
  The handler's own guard refuses a request whose `Sec-Fetch-Site` is `cross-site` or `same-site` and lets every other
  value pass: `none`, `same-origin` and a request without the header. `Start` then seals a flow for the session and
  redirects to the provider with the app's client ID. `Callback` completes the connect when the state, the flow cookie
  and the same session come back, and stores the account link and the sealed provider access.
- **Trigger condition:** a signed-in user follows a link to the start route that no web page of another site issued:
  a link opened from a mail client, a chat application or a document (the browser sends `Sec-Fetch-Site: none`), or
  any navigation in a client that sends no fetch metadata. The session cookie travels, because the request is a
  top-level GET and the cookie is `SameSite=Lax`. Where the provider has already granted the app, or grants without a
  prompt, the callback follows without a further act of the user.
- **Impact:** the user's own provider account is connected to the user's Quader session and a provider access is
  stored for it, without the user having asked for it in the UI; the audit trail records `ci_account.connected` under
  the user's name. No account of another person can be connected this way: the flow is bound to the cookie of the
  browser that started it (`internal/ci/account/flow.go:67`) and to the session and principal that started it
  (`service.go:319`), and the break-glass session is refused. `return_to` passes `oidc.SafeReturnTo`.
- **Fix recommendation:** make the start a `POST` that passes the session's CSRF check, or keep the GET and require
  what `session.SameOrigin` requires: `Origin` equal to the base URL's origin, or `Sec-Fetch-Site: same-origin` with
  both absent refused. The UI starts the connect from its own page, so `same-origin` is what a legitimate start sends.
  Add the routes below `/auth/` that read the session cookie themselves to the start-up check, as a list of their own.
- **Regression test:** a handler test of `HandleConnectStart` with a valid session cookie and (a) no `Sec-Fetch-Site`,
  (b) `Sec-Fetch-Site: none`: both must redirect to the connected-accounts page with `connect=failed`, set no flow
  cookie and never call `Accounts.Start`; (c) `same-origin` still redirects to the provider.
- **Dependencies:** R-AUTH-047 and Q-AUTH-614 (`docs/spec/identity-and-authentication.md:4274` states the two refused
  values), R-AUTH-012. No `H-<n>` gap describes it. First reported as SEC-003.

<a id="sr-259"></a>

### SR-259: A stored idempotent outcome is replayed to any credential of the same principal, and the query is not compared

- **Severity / CWE:** Info / CWE-639
- **Status:** Suspicion (read: the key row is per principal ID, the comparison is method, pattern, escaped path
  and body hash, and the declared permission step runs for the presenting credential before the replay; not
  verified: whether any operation decides part of its access inside `Run`, or reads a query parameter)
- **Fixed:** 2026-12-25, by the change "a request repeated under the same Idempotency-Key with other parameters is refused
  instead of answered with the first request's outcome" (package SRI-IDEMPOTENCY-1; R-API-014, Q-API-1240). The method, the
  route, the query, `If-Match` and the body count, and adding a package's owner is decided for the caller's own token before the
  key is looked at. A unit test and cases of the integration areas `authz` and `api` hold it. A narrower token of the same
  person can still read a stored answer of an operation that decides more inside its change: the gap H-5052 of
  [api-edge.md](../../security/api-edge.md).
- **Module:** HTTP edge
- **Location:** `internal/api/v1/idempotency.go:147` (`Do`), `internal/api/v1/idempotency.go:179` (`idemRequest`),
  `internal/api/v1/authorize.go:289` (`authorize`)
- **Description:** A replay skips `op.Run` and writes the stored status and body. The row is found by principal
  ID and key, so a second credential of the same principal (a token with a narrower scope, a session, the
  same token through another endpoint) that passes the declared permission of the operation gets the outcome
  the first credential produced. A decision an operation takes inside `Run` (on a target named in the body) is
  not taken again for the second credential. The route of the comparison is `r.Pattern` and the escaped path:
  a retry with another query string is answered with the first outcome instead of the mismatch error.
- **Trigger condition:** A credential of the same principal that knows the key and sends the same body; keys are
  chosen by the client and are not secret by contract.
- **Impact:** At most the stored answer body of an operation the narrower credential could not have run. No
  case was found; the declared step covers the operations read.
- **Fix recommendation:** Add the credential's identity (token ID or session ID) and the raw query to the
  compared request, and answer a difference with the existing mismatch error.
- **Regression test:** `internal/api/v1`: the same key and body under two tokens of one user; the second request
  is a mismatch (or runs), not a replay. A second case with a changed query string. Milliseconds, one row.
- **Dependencies:** R-API-014

<a id="sr-260"></a>

### SR-260: The compression backstop for secrets looks at each write alone once gzip has started

- **Severity / CWE:** Info / CWE-200 (exposure of sensitive information; a defence-in-depth check with a hole)
- **Status:** Suspicion. The gap in the check is traced. Not found: a handler of today's tree that writes a
  compressible answer holding a secret in more than one write, so no answer is shown to leak.
- **Fixed:** 2026-12-25, by the change "a JSON file downloaded in the web interface arrives as it is stored, with its size, also
  when it holds a token" (package SRI-COMPRESS-1; R-API-017, Q-API-1160). The builder reproduced the live defect: a JSON file
  that holds a token was broken off at its download. The content routes and every transfer leave uncompressed now, and the check
  looks for a token across the writes of a compressed answer. Unit tests hold it.
- **Module:** HTTP edge
- **Location:** `internal/httpserver/compress.go:131` (the check of the current write after gzip has started), `:153`
  (`start`, the check of the held bytes), `internal/api/v1/answer_marks.go:193` (the wired `HoldsSecret`),
  `internal/api/v1/idempotency.go:417` (`holdsToken`).
- **Description:** the compression stage is the backstop behind the `Secret` mark: an answer whose bytes hold a
  Quader secret is not compressed even when its handler forgot the mark (the BREACH class). Before the first
  compressed byte the stage checks everything it held. After that it checks each `Write` on its own
  (`w.o.HoldsSecret(p)`). A secret whose bytes are split over two writes, or whose prefix `qdr_` lies in one write and
  whose body in the next, matches in neither, and the answer is compressed with the secret in it.
- **Trigger condition:** an answer of a compressible media type that is larger than `CompressMinBytes`, written in
  more than one `Write`, with a secret across a write boundary, and without the `Secret` mark. Today every JSON writer
  read writes its body in one `Write` (`internal/api/v1/handlers.go:486`, `internal/api/edge/json.go:14`), and the
  handlers that flush in pieces write CSV or JSON Lines, which `compressible` (`compress.go:78`) leaves out. The gap
  is dormant.
- **Impact:** none today. A later handler that streams JSON holding a secret (a `json.NewEncoder(w)` writes through a
  buffer and may split at any byte) would lose the backstop without any test noticing; the primary defence, the
  `Secret` mark, would still have to be forgotten as well.
- **Fix recommendation:** keep the last `longest secret - 1` bytes of the previous write in the writer and run
  `HoldsSecret` over that tail joined with the current write; or refuse compression for an answer that is written in
  more than one piece unless its handler marked it as holding no secret.
- **Regression test:** a unit test of `Compress` with a handler that writes `CompressMinBytes` of filler, then a token
  in two writes cut in its middle: the answer must not be completed as a compressed answer (today it is).
- **Dependencies:** H-3624 and H-115 (the documented limits of the compression rule). The earlier round names the
  weakness in its notes only. First reported as SEC-005.

Reported here as well and kept with another module's finding of the same flaw: "A stored file with a script media type satisfies
`script-src 'self'` of the UI and the manual" in [SR-192](module-17-web-ui-and-untrusted-markup.md#sr-192).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-3 | UI and package content share one origin; content headers are the only defence | Medium | `docs/spec/architecture.md:20090`, `internal/httpserver/content/content.go` |
| H-3623 | A handler cut off by its bound runs on outside the in-flight limit and the memory guard | Low | `docs/security/api-edge.md:126`, `internal/httpserver/bound.go` |
| H-3624 | A secret that is no Quader token relies on the mark of its property for no compression | Low | `docs/security/api-edge.md:134`, `internal/httpserver/compress.go` |
| H-115 | Nothing detects an operation that returns such a secret without the declaration | Low | `docs/security/api-edge.md:184` |
| H-2543 | The connection cap derives from `max_in_flight`, not from memory | Low | `docs/security/api-edge.md:141`, `internal/httpserver/conncap.go` |
| H-111 | Read and write budgets are per class, not per route | Low | `docs/security/api-edge.md:158`, `internal/api/v1/ratelimit.go` |
| H-112, H-113, H-43 | Counters restart after a Valkey failover; the fallback share is approximate and per replica | Low | `docs/security/api-edge.md:164`, `docs/spec/api-and-ui.md:45879` |
| H-114 | Anonymous callers behind one address share one bucket | Low | `docs/security/api-edge.md:178`, `internal/api/v1/ratelimit.go:355` |
| H-273 | A preflight is answered before authentication and is not counted by the rate limits | Low | `docs/security/api-edge.md:200`, `internal/api/v1/cors.go` |
| H-322 | Slow requests of one client take the memory slots of every client | Low | `docs/spec/architecture.md:20186`, `internal/httpserver/memory.go` |
| H-544, H-545 | `/ui/` and `/docs/` have no request limit; a stored asset name costs an object read per replica | Low | `docs/security/ui-asset-store.md:96`, `internal/webui/shared/shared.go`, `internal/docserver/docserver.go` |
| H-543 | A writer of the database can make every UI replica serve a script of its choosing | Medium | `docs/security/ui-asset-store.md:79` |
| H-2472 | Files below `/docs/_/` carry no Content-Security-Policy | Info | `docs/security/documentation.md:134`, `internal/docserver/docserver.go` |
| H-2303 | An operator's legal text is not checked: its links lead wherever it says | Info | `docs/security/legal-pages.md:63`, `internal/legaltext/legaltext.go` |
| H-68 | The operations listener serves a temporary self-signed certificate until its pair loads | Low | `docs/security/transport-encryption.md:261`, `internal/httpserver/tls_temporary.go:92` |
| H-65, H-66, H-67 | A rotated-out or expired certificate keeps serving; no revocation check for client certificates | Low | `docs/security/transport-encryption.md:226`, `internal/httpserver/tls.go` |
| H-559 to H-562 | Avatar: the picture is not inspected, decoded in the API process, alternating avatars fail an admin's conditional edit, a removed picture outlives its removal | Low | `docs/security/user-avatars.md:137`, `internal/avatar/process.go` |
| H-640, H-641 (H-641 closed by GAP-37 on 2026-12-26) | Avatar: only the decode has a deadline, looked at on reads; the deadline is wall time | Low | `docs/security/user-avatars.md:188`, `internal/avatar/process.go:267` |
| H-2491 to H-2501 | Status badges: first request reads live, rows grow with addresses, staleness, shared proxy budget | Low | `docs/security/status-badges.md:58`, `internal/statusbadge` |
| settings page, start-up warning | An empty `server.base_url` derives the base URL from the request's Host | Medium | `docs/security/settings.md:13`, `internal/httpserver/clientaddr.go`, `internal/app/warnings.go:16` |
| H-1015 | In mode `audit` a protocol path has no request limit | Low | `docs/security/usage-and-limits.md`, `internal/api/v1/ratelimit.go` |
| H-2571 | Code running inside an `api` replica sees the provider access of the sessions it serves | Info | `docs/security/connected-accounts.md:66` |
| Q-HA-322 | Without TLS the links between replicas are plain HTTP and no peer name is checked | Low | `internal/httpserver/link_tls.go` (comment), `docs/spec` Q-HA-322 |
| H-544 (narrowed) | A miss of the shared UI build costs one list read per second at most, 4096 remembered misses | Info | `internal/webui/shared/names.go:9` |
| H-322 class | A slow request body is bounded per chunk by the stall deadline, not by a total | Low | `internal/httpserver/server.go` (stall deadlines) |

## Checked and found sound

| Defence | Where |
|---|---|
| Path rules that limit read the decoded path, rules that open read the escaped one; an escape never opens a route | `internal/auth/stage.go:221`, `:1033`, `:1059` |
| The dispatcher answers 404 for a family the endpoint does not serve and cleans the path before authorization | `internal/api/dispatch/dispatcher.go:388`, `internal/repository/path.go:45` |
| A Bastion forward of an unserved family is answered 404 | `internal/bastionmain/recognize.go:50` |
| Route table checks at start-up: surface, doors, reserved `/v2` and `/.well-known`, probe mux | `internal/httpserver/routetable.go`, `doors.go`, `surface.go:136` |
| Client address: one header family, right-most untrusted hop, forwarded host only from a trusted peer and inside the configured set | `internal/httpserver/clientaddr.go` |
| Host check answers 421 for a host outside the endpoint's set; bound host of a repository | `internal/httpserver/clientaddr.go`, `internal/api/v1/bound_host.go` |
| CORS: exact origin list, no credentials header, only for requests with Authorization, nothing for an unserved family | `internal/api/v1/cors.go` |
| CSRF: constant-time compare of the token's SHA-256, same-origin check, start-up check of session routes without it | `internal/auth/session/csrf.go:70`, `internal/auth/csrf_routes.go` |
| Return URL: must start with `/ui/`, no `//`, no backslash, no control character, no scheme or host | `internal/auth/oidc/service.go:285` |
| Login pages: `html/template`, CSP `default-src 'none'`, frame denial, admission before the body is read | `internal/api/login/page.go`, `login.go` |
| Content writer: nosniff, CSP sandbox, attachment with an encoded name, CORP, re-applied at WriteHeader and Write | `internal/httpserver/content/content.go` |
| Directory index of `/files/`: escaped names, `default-src 'none'` | `internal/api/rawfiles/index.go` |
| Download link route: no-store, no-referrer, noindex, the path masked in logs | `internal/api/rawfiles/link.go` |
| UI: `fs.ValidPath` before any open, embedded file system, redirects built from fixed prefixes, nonce CSP with Trusted Types and `frame-ancestors 'none'` | `internal/webui/webui.go`, `csp.go` |
| Manual in the product and public docs site: gate for anonymous readers, nonce CSP with `trusted-types 'none'`, map lookup by path, no dotfiles or `.go` files | `internal/docserver/docserver.go`, `internal/docsite/handler.go`, `internal/manual/site.go:41` |
| Shared UI assets: only names of the hashed pattern, length and SHA-256 verified before serving | `internal/webui/shared/shared.go:86` |
| JSON decode: strict members, duplicates refused, depth 64, body limit, string backstop | `internal/api/v1/decode.go`, `request_bounds.go` |
| ETag and If-Match parsing; a 304 keeps the cache policy | `internal/api/v1/etag.go`, `internal/api/edge/conditional.go` |
| Paging: limit clamped to the configured maximum, unknown parameters refused, the cursor bound to filters and sort by a fingerprint (it is a seek key, not an authorization) | `internal/api/edge/list.go:87`, `internal/api/v1/paging.go` |
| Idempotency: an outcome with a secret is never stored; an undeclared Quader token in an outcome rolls back | `internal/api/v1/idempotency.go` |
| Compression: operations marked secret and answers that hold a Quader token go out uncompressed | `internal/httpserver/compress.go:131`, `:153` |
| Rate limits: anonymous bucket by IPv4 address or IPv6 /64, `package_write` by subject, the exchange has its own limiters | `internal/api/v1/ratelimit.go:355`, `endpoint_ratelimit.go` |
| TLS: client certificates verify against the configured CA only, never the system roots; link TLS checks the exact DNS name | `internal/httpserver/tls.go:120`, `link_tls.go` |
| Panic recovery and problem answers leak no internal detail; `nosniff` on every chain answer | `internal/httpserver/chain.go`, `context.go` |
| Avatar: type by content, declared type must match, dimensions and memory bounded before decode, re-encoded PNG only, served with sandbox CSP, CORP same-origin, by digest of an existing avatar row only | `internal/avatar/process.go`, `store.go:164`, `internal/api/v1/avatar_api.go:213` |
| Status badge: SVG built from embedded data only, text escaped, no request value in the picture, parameters strict | `internal/statusbadge/render.go`, `internal/api/v1/status_badges_api.go` |
| `/v2/` addressing: no percent in project or key, valid names only, empty segments refused, cleaned before match | `internal/api/dispatch/registry_target.go:90` |
| Sibling handover of formats: valid key, same project, remote class only, http(s) upstream only | `internal/api/dispatch/handover.go` |
| Session, CSRF and binding cookies: `__Host-` prefix, Secure, HttpOnly where the UI need not read, Lax or Strict, no Domain; secrets are 32 bytes of `crypto/rand`, only their SHA-256 is stored | `internal/auth/session/cookie.go:28`, `:58`, `:84` |
| CSRF check 2: `Origin` equals the base URL's origin, or `Origin` absent and `Sec-Fetch-Site: same-origin`; both absent is a refusal; the token compare is constant time | `internal/auth/session/csrf.go:66`, `:77` |
| Local login and its challenge apply `session.SameOrigin`; the error page is `html/template` under `default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`; the CLI poll hands the token out once, `no-store` | `internal/api/login/login.go:220`, `:245`, `internal/api/login/page.go`, `internal/api/login/cli.go` |
| A connect completes only with the state, the sealed flow cookie of the same browser, and the session and principal that started it; `return_to` passes `oidc.SafeReturnTo`; break-glass is refused | `internal/ci/account/service.go:251`, `:304`, `internal/ci/account/flow.go:67`, `:101` |
| Client address: right-most address no trusted proxy claims, one header family, `/0` refused; a forwarded host only from a trusted peer and inside the host set; a forwarded origin only if it is a configured base URL | `internal/httpserver/clientaddr.go` |
| Chain order (recover, trace, access log, admission, client address, preflight, Bastion, authentication, rate limit, router); `nosniff` on every answer; a panic ends as a problem without its text | `internal/httpserver/chain.go` |
| An incoming `traceparent` is taken only from `tracing.trusted_peers`, empty by default | `internal/config/trace.go:26` |
| Header read timeout, idle timeout and header size from the configuration; no h2c; an unread body after a refusal is read up to 8 MiB and 5 s, then the connection closes | `internal/httpserver/server.go`, `internal/httpserver/unread_body.go` |
| Client certificates are verified against the configured CA only (an empty pool, never the system roots); a link peer must present the exact DNS name, no wildcard, no CN | `internal/httpserver/tls.go`, `internal/httpserver/link_tls.go` |
| Connection cap, shutdown linger and reset, kernel send-buffer accounting, cgroup readings, memory admission: no request data is parsed; every count comes from the kernel or the runtime | `internal/httpserver/conncap.go`, `linger.go`, `linger_linux.go`, `kernelwriter.go`, `cgroup.go`, `memory.go:490` |
| The `/api/<format>/` dispatcher asks `ServesRequest` and fails closed for a family the endpoint does not serve | `internal/api/dispatch/dispatcher.go:388` |
| `/v2/` addressing: project and key with `%` refused; an OCI name component must start with `[a-z0-9]`, so no stored image name holds a `-` segment | `internal/api/dispatch/registry_target.go:119`, `internal/formats/oci/names.go:22` |
| Bound paths below `/.well-known/` are the formats' literal declared paths with the host binding per format | `internal/api/dispatch/bound.go` |
| The `/files/` hand-over runs the coarse check and the authorization before a redirect or a stream | `internal/api/dispatch/files.go`, `internal/api/dispatch/files_read.go` |
| Link route: one refusal for every link that opens nothing, the secret masked out of every problem, `no-referrer`, `noindex`, `private, no-store`; the name must be the file's own, the item ID must match | `internal/api/rawfiles/link.go:27`, `:41`, `:94`, `:122` |
| Folder index: every name HTML-escaped, every link `./` plus a percent-encoded segment (a name such as a URL scheme stays a relative path), served under `default-src 'none'` | `internal/api/rawfiles/index.go:76`, `:94` |
| Content writer: `nosniff`, the sandbox policy, the resource policy and `Content-Disposition: attachment` with an RFC 8187 name are set again at `WriteHeader`, first `Write` and `Flush` | `internal/httpserver/content/content.go:89` |
| Content routes of the UI serve a session only; uploads through `limitBody`; redirects built from the request's own escaped path | `internal/api/rawfiles/content.go`, `internal/api/rawfiles/handler.go` |
| The subject of a decision is built in one place with the endpoint's name (exposure ceiling); the scanner instance is withheld from an anonymous caller | `internal/api/edge/subject.go`, `internal/api/edge/access.go`, `internal/api/edge/malware.go` |
| The authorization step refuses an anonymous caller for every declaration that is not public, whatever the stage classified | `internal/api/v1/authorize.go:289`, `:437` |
| CORS: `Access-Control-Allow-Origin` only for an exactly listed origin and a request that carries `Authorization`; credentials never allowed | `internal/api/v1/cors.go` |
| Item paths: empty and dot segments, control characters, backslash, bidi controls, invalid UTF-8 and over-long paths refused | `internal/api/v1/path.go` |
| ETag and `If-Match`, paging cursors, the endpoint's rate class, the bound host: as the earlier round found them | `internal/api/v1/etag.go`, `paging.go`, `endpoint_ratelimit.go`, `bound_host.go` |
| Badge answers hold no request value; states come from fixed tables; served as `image/svg+xml` under the API's `default-src 'none'` | `internal/statusbadge/state.go`, `answer.go`, `store/store.go`, `internal/api/v1/status_badges_api.go` |
| EXIF reader: every offset and count is checked against the buffer before it is read | `internal/avatar/orient.go` |
| WebP: a VP8 or VP8L chunk whose size differs from the VP8X canvas is refused by the pinned decoder, so the pixel bound read by `DecodeConfig` is the bound of the decode | `golang.org/x/image v0.49.0` `webp/decode.go:86`, `:117`; `internal/avatar/process.go` |
| Hashed asset names by a fixed pattern and depth 2; the shared build cache is bounded (32 MiB a file, single flight); the keeper publishes only the embedded build; the build meta tag is escaped | `internal/webui/hashed.go`, `shared.go`, `shared/keeper.go`, `shared/names.go`, `build.go` |
| The built-in project `upstream` and its reconcile take no request input; a moved credential host removes the stored account | `internal/wellknown/wellknown.go`, `internal/wellknown/reconcile.go:233` |
| The documentation site is assembled from embedded files, the content type by extension, no request path reaches the file system | `internal/docsite/docsite.go:255` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| Which operations decide access inside `Run` of an idempotent operation, per credential (the open half of the earlier round's idempotency finding) | Lives in the handlers of other modules (management API) |
| `GET /auth/oidc/.../start` with `purpose=reauth`, which also reads the session cookie outside the stage (`internal/api/login/login.go:114`): what a start from outside changes | The flow's code is `internal/auth/oidc`, module of authentication |
| The allowance for an RSA signature of a security key (`internal/api/login/login.go:38`, comment) against the owner's cryptography policy | WebAuthn verification is in the authentication module |
| Whether a CI provider grants an app again without a prompt (decides the reach of the first finding) | Behaviour of a third party, not in the repository |

## Notes

**Round 1.**

- TLS facts: minimum version 1.2 unless `min_version: "1.3"`; TLS 1.2 suites are forward secret AEAD only, RSA
  key exchange and CBC are absent, RSA authentication is present; `CurvePreferences` is unset, so key exchange
  groups are those of Go 1.27 (TLS 1.3 offers the hybrid X25519MLKEM768, TLS 1.2 has no post-quantum group);
  client authentication modes `none`, `verify_if_given`, `require`, always against the configured CA and with
  an empty pool rather than the system roots while the CA has not loaded; the configuration is rebuilt per
  generation of the material, so a rotated pair is served to new handshakes; the operations listener starts
  with a one-hour ECDSA P-256 self-signed certificate (H-68); HTTP/2 needs the AES-128-GCM suites the list
  keeps.
- The first finding is a consequence of one substring test. The same file has the anchored form for ovsx
  (`vsxExchange` cuts prefix and suffix and counts the segments); npm's exchange deserves the same shape.
  The stages are right to skip a family the endpoint does not serve; what is missing is that the handlers
  below a prefix hold the same answer, which only the dispatcher does today.
- `Compress` asks `HoldsSecret` for each chunk a handler writes. A Quader token that is split over two writes
  after the compression started is not seen. The JSON writers read write an answer in one piece, so this is
  dormant; it sits beside H-3624 and H-115 and would matter for a handler that streams JSON with a token.
- The classes `read` and `write` count per token (`classify`, the spec's "by token"), `package_write` per
  subject. A user's budget in the two classes therefore grows with the number of active tokens, bounded by
  `auth.tokens.max_active_per_principal`. This is the specified keying, noted here because the spec chose the
  subject for `package_write` for exactly this reason.
- The loop marks of `internal/hopmark` can be forged by a client, but a forged mark only makes the sender's own
  request refused.
- The cursor of a list is not authenticated. It carries the seek key and the fingerprint of the query only;
  the readers apply the caller's filter to every page, so a forged cursor moves the position and nothing else.
- Nothing in the repository was changed. Commands used: `grep`, `sed -n`, `cat -n`, `wc`, `ls`, `go version`,
  `go env GOROOT` and reads of the Go standard library's source for the JPEG decoder.

**Round 2.**

- Nothing in the repository was changed. Commands used: `grep`, `ls`, `wc`, `find`, `cat -n`, `sed -n`, `go env
  GOMODCACHE`, and a read of the module cache for `golang.org/x/image`. No build, no test, no server.
- Wider reach of the earlier round's finding [SR-005](#sr-005), traced today and not a finding of its own:
  - `familyOfPath` (`internal/httpserver/surface.go:50`) tests the marker before the `/api/v1/` and `/files/` cases,
    and the router matches by pattern (`internal/httpserver/router.go:338`); only its fallback asks `servesPath`
    (`:378`). The ServeMux unescapes per segment, so an encoded slash carries the marker inside any single-segment
    path parameter of a management route.
  - On such a path, on an endpoint that does not serve `ci_exchange`, `rulePaths` (`internal/auth/stage.go:221`)
    returns no path: the session cookie is ignored (`:1033`), and the hard limit of `noCredential` (`:701`), "no
    anonymous unsafe method on the management API", is not applied. `AnswerStage`
    (`internal/api/v1/answer_marks.go:204`) skips the handler timeout and the compression stage.
  - No access gain was traced: `authorize` (`internal/api/v1/authorize.go:289`, `:437`) still refuses an anonymous
    caller for every declaration that is not public, and with the session ignored there is no CSRF path. What the
    marker buys is what the earlier finding says (no rate limit of stage 7) plus an unbounded handler time on those
    routes. The fix of that finding (anchor the marker as `qname.ParseAddress` does for the exchange routes) closes
    all of it.
  - The earlier round's open question is answered: `registryHandler` (`/v2/`) and `boundHandler` do not ask
    `ServesRequest`, but an OCI name component cannot start with `-` (`internal/formats/oci/names.go:22`), so a `/v2/`
    path with the marker reaches no blob and no manifest; it reaches `registryMatch` unlimited and is refused there.
- Routes below `/auth/` that read the session cookie themselves (connect start and callback, the OIDC start with
  `purpose=reauth`) are outside `auth.SessionMethodGaps` by construction: that check walks only the routes the
  authentication stage admits a session for. The first finding is the one case where this matters today.
- `settleUnreadBody` (`internal/httpserver/unread_body.go`) reads up to 8 MiB for up to 5 s on the handler's goroutine
  after the in-flight slot is released. The connection cap bounds the number; no finding.
- Client address: a client whose own address lies inside a configured trusted-proxy range names any client address.
  That is inherent in the rule; the range must hold the edge proxies only. Not a code flaw.
- Avatar: Quader does not compare the decoded image's bounds with the configuration it read before the decode; for
  WebP the equality is enforced by the decoder (see the sound row). A decoder upgrade that drops that check would
  open a memory bound; a one-line comparison after `Decode` would make the bound Quader's own.
- No flaw was found in code the earlier round called sound. Its five findings were read again where this round's
  traces touched them (`surface.go`, `idempotency.go`, `rawfiles/handler.go`, `compress.go`); none is refuted.
- The earlier report's row "not reviewed" for the HTTP edge (`SECURITY_REPORT.md:1826`) is now read in full by the
  two rounds together, `internal/httpserver/memory.go` and `linger*.go` included.
