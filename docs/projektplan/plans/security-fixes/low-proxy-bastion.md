# Security fixes · Low findings · group `proxy-bastion`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-SECRET-1 | SRL-CREDHOST-1 |
| SRL-CLAIMS-1 | SRL-AUTOCLAIM-1 |
| SRL-VIRTUAL-1 | SRL-PUBLISHPROBE-1 |
| SRL-BASTION-1 | SRL-BASTIONBODY-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-126 | A `sendCredentials` host pattern may be a bare wildcard, so the credential follows any host an upstream names | holds as reported | fix | SRL-CREDHOST-1 |
| SR-127 | Outbound proxy keeps its stored password across a change of scheme or port | holds as reported | fix | SRL-CREDHOST-1 |
| SR-128 | SSH module sources accept a sign-in key of any type and size and a SHA-1 host-key signature | holds differently | fix | SRL-SSH-1 |
| SR-129 | A failed connection-test stage shows a redirect's `Location` with the values of its query | holds differently | fix | SRL-CONNTEST-1 |
| SR-130 | The automatic claim of a first publish is skipped at 1000 claims and the publish goes on | holds as reported | fix | SRL-AUTOCLAIM-1 |
| SR-131 | The shadowing check asks a remote member's upstream for a name the member's delivery rules block | holds as reported | fix | SRL-PUBLISHPROBE-1 |
| SR-149 | A limits-only caller clears a Bastion registration's description with a null | holds as reported | fix | SRL-BASTIONREG-1 |
| SR-155 | Read routes with a body are forwarded outside the subject's budgets | holds differently | fix | SRL-BASTIONBODY-1 |

## Packages

### SRL-BASTIONBODY-1: A Bastion counts audits, advisory queries and token requests against the caller's budgets like every other read

- **Findings:** SR-155
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  - Rule: a read route that takes a body runs the same budget and credential steps as a forwarded GET (R-BAS-095, R-BAS-096, R-BAS-036).
  1. In the body-read flow (internal/bastion/engine/write.go): `stepBudget` directly after `stepCredentials`, on both orders (the token form's early credential step in `write`, every other route in `forwardWithBody`). A refusal uses `refuseBudget`, the format's own rate-limit answer.
  2. `chargeUpstream` after the per-address miss figure and before `requestBody` reads a byte.
  3. After the answer, when it is marked: the subject part of `recordAnswers` (forward.go), split into a helper both flows call. A token subject: `learnSubject`, and its credential answer is kept where the credential keeps answers. An invalid subject: `keepInvalid`, which counts the failed authentication, except for the registry's insufficient_scope. Decision: the shape and package answers are not kept from a body read, since the status of a refusal may differ between a POST and a GET; the helper holds only the subject switch.
  4. The answer stays class `pass`, nothing of its content is kept, and `endCharge` counts a 403 or a credentialed 401 as for a GET.
  5. In the mode Audit nothing is refused, as everywhere.
  6. If the main installation's answers to these routes turn out to carry no marking, the builder reports it instead of working around it: the marking is the main installation's side.
- **Where:** internal/bastion/engine/write.go (`write`, `forwardWithBody`), forward.go (`recordAnswers` and the helper split out of it).
- **Tests:** Unit in internal/bastion/engine with the `budgetSite` harness of budget_test.go and the POST double of write_test.go, bytes, the harness's own clock, milliseconds each: with one request per hour, an anonymous GET and then a POST to npm's advisories answers 429 and the main double saw one request; an admitted POST appears in the subject's usage with its upstream request; an unknown token's first POST is counted under its subject once the marked answer names it, and its second is refused; a POST whose answer is marked invalid counts one failed authentication, one marked insufficient_scope counts none; in the mode Audit the over-budget POST is forwarded. CI: milliseconds in the unit job; no integration case.
- **Gate:** Integration areas bastion, bastionshared, conventions.
- **Docs:** docs/spec/bastion.md: R-BAS-095 (the bullet on read routes with a body: budgets and the credential answer apply) and R-BAS-096 (no exemption); docs/developer/bastion.md (the step table, the row of body reads); docs/developer/bastion-limits.md where the charged steps are listed; docs/security/bastion.md (the failed-authentication timeout also counts body reads); docs/manual/bastion/limits-and-blocking.md (one sentence: audits and token requests count).
- **Depends on / collides with, by its decider:** No shared function with SRF-BASTION-2 (queue 22: lru.go, answerstore.go, engine.go) or SRF-BASTION-3 (queue 23: the catalogue). The helper calls `answers.put`, whose signature SRF-BASTION-2 may change: the later landing rebases that one call.
- **What a user or administrator notices:** `npm audit`, composer's advisories, the VS Code gallery query, Hugging Face's paths-info and the registry's token form show up in usage and are refused with the format's rate-limit answer once a subject is over its budget; wrong credentials tried on these routes lead to the existing timeout.
- **Shares files with** (not built side by side): SRF-BASTION-2
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-155** (holds differently): Read routes with a body are forwarded outside the subject's budgets

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a body read runs the same steps as a forwarded GET | In the body-read flow: `stepBudget` after the credential, with the token form's early credential step covered too. `chargeUpstream` after the miss figure and before a byte of the body is read. After the answer, when it is marked: `learnSubject` for a token subject and `keepInvalid` for an invalid one, with the insufficient_scope exception `recordAnswers` makes. The answer stays `pass` and nothing of its content is kept. | These requests appear in the usage a subject and the administrator see. A subject over its budget gets the format's own rate-limit answer for `npm audit` and `docker login` as for an install. In the mode Audit nothing is refused. Repeated wrong passwords by POST lead to the existing timeout. | The figures mean what R-BAS-096 says; no new rule, setting or figure. The default budgets are far above an audit per install. | `npm install` sends an audit after its fetches, so a subject exactly at its budget sees that call refused; by R-BAS-096 that is intended. |
  | B: the report's two calls only | `stepBudget` and `chargeUpstream` in `forwardWithBody`. | Anonymous callers and tokens the Bastion already knows are charged. | Two lines. | A token that sends only body reads is never learned and never charged; the failed-authentication hole stays. |
  | C: document the exemption | A gap on docs/security/usage-and-limits.md beside H-2369. | None. | No code. | The one read that always costs the main installation a request would be the one not counted. |

  **Chosen:** SRL-BASTION-1, option A. A read with a body runs the steps of a forwarded GET: `stepBudget` after the credential
  (the token form's early credential step included), `chargeUpstream` after the miss figure and before a byte of the body is
  read, and after a marked answer the subject part of `recordAnswers`, split into a helper both flows call: a token subject is
  learned, charged and its credential answer kept; an invalid one is kept and counted as a failed authentication, with the
  insufficient_scope exception. The shape and package answers are not kept from a body read: a refusal's status may differ
  between a POST and a GET. The answer stays `pass`.

  **Why:** R-BAS-096 says every request of the subject, and these are the reads that always cost the main installation a
  request. The functions exist and are only called from one more place. Without reading the marking the budget would hold for
  anonymous callers and known tokens only, and passwords could be tried through the token form outside the timeout.

  **Checked in the code by the decider:** Read internal/bastion/engine/request.go:186-207 (GET and HEAD run `stepCredentials`
  and `stepBudget`; every other method goes to `write`), write.go:19-83 (`forwardWithBody`: credential, the per-address miss
  figure, the body, `Main.Do`, `passThrough`; neither `stepBudget` nor `chargeUpstream`, and the answer's marking is never
  read), budget.go:63-112 (`stepBudget` charges a token only when the Bastion already holds its answer; `chargeUpstream` only
  counts a pending request when no charge exists; `learnSubject` is what charges an unknown token), forward.go:293-316
  (`recordAnswers`, called from `process` only: learns the subject, and `keepInvalid` counts the failed authentication),
  readflow.go:258-267. So the report's two calls would leave a token that only sends body reads uncharged, and a credential the
  main installation calls invalid on a body route is never counted toward the Bastion's failed-authentication timeout
  (R-BAS-036). The pre-assessment found both and is right. Not read: what the main installation itself counts, and that its
  answers to these POSTs carry the marking.


### SRL-AUTOCLAIM-1: A repository keeps protecting newly published names against a public package of the same name beyond its first thousand, and says so when it no longer can

- **Findings:** SR-130
- **Size:** M (up to a day)
- **Wave:** 2
- **What is built:**
  - Rule: manual and automatic claims are counted apart; a manual claim is never refused for the number of automatic ones; reaching the automatic bound is visible where claims are edited.
  1. Two constants in internal/repository/claims.go: `MaxClaims` = 1000 for manual claims (unchanged) and `MaxAutoClaims` = 10,000. The builder measures once the reload of the claim index (`ListNamespaceClaims` plus `buildClaimIndex`) with 10,000 and with 100,000 rows and writes the numbers down; if a reload with one full repository does not stay in the low tens of milliseconds, the bound is the largest round number that does. A measurement, not a test.
  2. `validateClaimWrite` counts manual claims only. Today a prefix claim, the remedy Q-REPO-106 names, is refused once 1000 automatic claims stand.
  3. The first publish reads no list of automatic claims: `AutoClaimState` returns the claims version, the membership, the manual patterns, whether the exact row of the name exists, and the number of automatic rows. `decideAutoClaim`: a manual pattern or the exact row covers the name is `covered`; the count plus the transaction's pending claims at the bound is `limit`. `writeAutoClaim`'s re-read after a moved version uses the same read. `HoldRepositoryForPublish` and the count in `raiseAtCommit` count automatic rows, so two publishes one below the bound still decide one after the other.
  4. Journal replay (journal_replay.go): `claimsEntryBound` stays the manual bound; the note above the limit compares each kind with its own bound.
  5. API: `GET …/claims` lists the manual claims and carries `auto` with `count` and `limit` (read-only); `?include=auto` adds the automatic claims (`maxItems` 11,000). Decision: the section Names re-reads this document while it is open, so the default answer must not grow with the automatic claims. `removeAuto` unchanged.
  6. Screen: the section Names takes its count from `auto.count` and, at the bound, shows a warning line in both locales: new names are no longer claimed by their first publish; a claim of a prefix protects them all. The publish itself is unchanged and its audit event keeps `autoClaim: limit`.
  7. Q-REPO-106 is amended (point 3 and option (a)); a gap with an H identifier on docs/security/repository-model.md says what holds past the bound.
- **Where:** internal/repository/claims.go (constants, `validateClaimWrite`, `Claims`), routing.go (`AutoClaim`, `decideAutoClaim`, `writeAutoClaim`, `raiseAtCommit`), journal_replay.go; internal/meta/postgres/queries/claims.sql (`AutoClaimState`, `HoldRepositoryForPublish`, `CountRepositoryClaims`) with the generated internal/meta/postgres/q; internal/api/v1 (the claims read); api/openapi.yaml (`RepositoryClaims`, the query parameter) with the generated copies; web/src/app/features/repositories/repository-names.ts, names-model.ts and the API client; the two locale files; the Terraform provider only if it reads automatic claims.
- **Tests:** Unit, internal/repository: a table for `decideAutoClaim` (covered by a manual pattern, covered by the exact row, at the bound, created), built in memory, microseconds; `validateClaimWrite` with 10,000 automatic names and one manual prefix passes. Integration, area repository, rows from generate_series, no payload: the existing cases 'crowded' (claims_test.go) and 'nearly-full' (autoclaim_race_test.go) move to the automatic bound, under one second each; one new case: 1000 manual claims and a new uncovered name create an automatic claim, and the read answers the count without listing them (about 0.2 s). The backup area's journal case that names `MaxClaims` is adjusted, not extended. Web unit: the warning line at count equal to limit, and none below. CI: about 1 to 2 s more in the repository shard for the larger generated sets; nothing per format.
- **Gate:** Integration areas repository, virtual, postgres, backup, api, tfprovider, conventions. Web: unit tests, the i18n check, and renders of the section Names below and at the bound (both schemes, wide and narrow, not committed).
- **Docs:** docs/spec/repositories-and-proxy.md: R-REPO-023 (the two bounds, the read), Q-REPO-106 with its row in docs/decisions.md, H-10 (the remedy always works; what is open past the bound); docs/security/repository-model.md (the new gap under 'What this does not cover'); docs/developer/virtual.md (the bounds, the narrow read, the measured reload); docs/manual/administer/repositories.md (the section Names); the description of the claims read in api/openapi.yaml.
- **Depends on / collides with, by its decider:** SRF-CLAIM-1 (queue 48, waits for the owner) changes internal/repository/claims.go (`reevaluateClaimed`) and reads claim scopes; other functions, the later landing rebases. SRF-FILES-1 (queue 16) changes other functions of internal/repository/routing.go (`routeAnyFormat`, `RemoteRefused`). api/openapi.yaml and the locale files are shared with several queued packages in separate places.
- **What a user or administrator notices:** Up to 10,000 names per repository are claimed by their first publish, whatever number of manual claims it has; a manual claim is no longer refused because of automatic ones; the section Names says when new names are no longer claimed and what protects them. The claims read of the API lists manual claims and reports the automatic ones as a count unless asked for them.
- **Lands after:** SRL-CLAIMOWNERS-1
- **Shares files with** (not built side by side): SRF-CLAIM-1, SRF-FILES-1, SRL-OWNERORACLE-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. It changes the answer of GET …/claims that SRL-CLAIMOWNERS-1 changes first (toClaimsRep, RepositoryClaims, names-model.ts): the reduced form for a plain reader (reservation owners null, ETag with the view) holds for the default answer and for ?include=auto alike, and the ETag also tells the two forms of the include apart.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-130** (holds as reported): The automatic claim of a first publish is skipped at 1000 claims and the publish goes on

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: automatic claims get a bound of their own, and reaching it is visible | Manual claims keep their 1000 (validateClaimWrite counts manual ones only). Automatic ones are bounded separately at 10,000. An automatic claim is always one exact name, so `AutoClaimState` reads only the manual patterns, the one exact row and a count, not every pattern as today. At the new bound the publish still goes on, but the section Names of the repository says that new names are no longer claimed and that a manual claim of the prefix protects them all; the read of the claims carries that as a warning code. | Publishing is unchanged. Up to 10,000 private names are protected instead of 1000 less the manual ones. An Owner sees the state and the remedy where claims are edited. | Closes the case for realistic installations. No publish fails. A first publish reads less than today. | The whole claim index is loaded again after every change of a claim (`Routing.index`), so an import of 10,000 names reloads a growing index each time. The builder has to measure that once and fix the number from it. Needs renders of the section and both locales. |
  | B: keep 1000 and make the limit visible | Only the warning and the sentence in the section Names; the unprotected state is written down as a gap on docs/security/repository-model.md. | The Owner learns of it if they open the section; the publisher does not. | Small, no change in the locked commit path. | The guard still stops for the installations that need it most. |
  | C: refuse the publish at the limit | 409 unless a claim covers the name (option (c) of Q-REPO-106). | `npm publish` or `dotnet nuget push` of the 1001st name fails until an Owner claims a prefix. | Never an unprotected name. | The publisher cannot fix it, an import stops in the middle, and Q-REPO-106 rejected it for that reason. |

  **Chosen:** SRL-CLAIMS-1, option A with two additions. Manual and automatic claims are counted apart: 1000 manual as today,
  10,000 automatic (the builder measures the index reload once and takes the largest round number that keeps it in the low tens
  of milliseconds, if 10,000 does not). A manual claim never fails for the number of automatic ones. The first publish decides
  on the manual patterns, the one exact row and a count, not on a list of all patterns. `GET …/claims` lists the manual claims
  and carries the automatic ones as a count with their bound; `?include=auto` lists them. At the bound the publish still goes
  on, and the section Names says that new names are no longer claimed and that a prefix claim protects them.

  **Why:** The bound exists to keep an index and a document small, not to decide who is protected; today the guard against
  dependency confusion stops silently for exactly the installations with the most private packages, and for unscoped names
  without a common prefix (NuGet, PyPI) no manual claim can replace it. Only making it visible leaves that open; refusing the
  publish was rejected in Q-REPO-106 because the publisher cannot fix it. Splitting the count moves the cliff out of ordinary
  reach and makes the remedy always available.

  **Checked in the code by the decider:** Read internal/repository/routing.go:1044-1062 (`decideAutoClaim` answers `limit` at
  `MaxClaims` = 1000, manual and automatic together, and the publish commits), :1100-1135 (`writeAutoClaim`), :1181-1210
  (`raiseAtCommit`), claims.go:36-37 and :682-700, routing.go:202-262 (`routeOf`: without a claim or a pin a remote member stays
  in the route of the name, so the upstream's versions are merged beside the private ones). Q-REPO-106
  (repositories-and-proxy.md:7988) is the development agent's decision. Pre-assessment right. Two things it missed: (1)
  `validateClaimWrite` counts the automatic claims against the same 1000, so at the limit the very remedy the decision names, a
  manual prefix claim, is refused with 422 unless automatic claims are removed first; (2) `GET …/claims` lists every claim
  (openapi.yaml:48689, maxItems 1000) and the section Names re-reads it while open (`live()`, repository-names.ts:418) only to
  count the automatic ones, so 10,000 automatic claims would make every poll about 1.5 MB. Also read: the claim index holds
  every claim of the installation and is rebuilt after each change (claims.go:199-235, `ListNamespaceClaims`); `AutoClaimState`
  returns every pattern of the repository per first publish. Not measured: the reload with 10,000 rows.


### SRL-CONNTEST-1: A failed connection test no longer shows the signed values of an address the server redirected to

- **Findings:** SR-129
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  - Rule: the exchange of a failed stage follows R-OPS-013 rule 7: an address the server handed back is shown without the values of its query, in the head and in the body.
  1. The probe gets the installation's scrubber from the round tripper (`rt.f.scrub`), so the configured redaction list holds here too.
  2. Head: `Location` and `Content-Location` are parsed as addresses (relative ones too) and shown through `Scrubber.HandedURL`; a value that does not parse reads `[redacted]`. Every other header that is shown goes through `Scrubber.String`, except `WWW-Authenticate` and `Proxy-Authenticate`, which stay as sent. Decision: the free-text rule would turn `Bearer realm=…` into `Bearer [redacted]…`, and a challenge is no credential.
  3. Body: for an answer with a 3xx status no body is shown (it repeats the target, and a relative target would pass the free-text rule). For any other answer the kept text goes through `Scrubber.String` before the test's own secrets are replaced; `cutSecretStart` stays.
  4. The headers `sensitiveHeader` names stay `[redacted]` as today. The comment on `Exchange` says what is shown.
- **Where:** internal/outbound/probe.go (`probe.sent`, `probe.answered`, `headFacts`), internal/outbound/conntest.go (`exchangeOf`), internal/outbound/roundtripper.go (hands the scrubber to the probe).
- **Tests:** Unit in internal/outbound (conntest_test.go) with httptest, bytes, milliseconds: an https stub answers `http.Redirect` to an `http://` address with `?X-Amz-Signature=s3cr3t&X-Amz-Expires=60`; the failed stage's exchange shows the target's path and the two names in `Location`, and `s3cr3t` neither in the head nor in the body. A second row: a relative `Location` with a query under the hop limit of one. A third row: a 401 with `WWW-Authenticate: Bearer realm="https://auth.example/token",service="x"` is shown unchanged. CI: milliseconds in the unit job.
- **Gate:** Integration areas proxy, upstream, ci, agent, conventions (every connection test shares the recorder).
- **Docs:** docs/security/egress.md: the section on the connection tests (what an exchange shows) and H-3925 (the forms it knows now include a handed-back address; what stays open is a secret in an unknown form in a non-redirect body); docs/spec/api-and-ui.md R-UI-288 only if it describes the exchange's content.
- **Depends on / collides with, by its decider:** None. SRF-PROXY-1 (queue 46) changes internal/outbound/factory.go and link.go, not these files; both may run side by side.
- **What a user or administrator notices:** In the details of a failed stage a redirect's target keeps its host, path and the names of its query; the values read [redacted], and a redirect answer shows no body.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-129** (holds differently): A failed connection-test stage shows a redirect's `Location` with the values of its query

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the exchange obeys the address rule in head and body | In the probe, `Location` and `Content-Location` go through the scrubber's `HandedURL` (names of the query stay, values read [redacted]; relative addresses too). Every other header value and the kept body text go through `Scrubber.String`, which already applies the address rule to absolute URLs in free text. The round tripper hands the probe its own scrubber, so the installation's redaction list holds here too. | A failed stage still shows where the upstream redirected to (scheme, host, path, query names); only the values are gone. Nothing else in the view changes. | No new rule, only the existing one applied where it was forgotten. Closes the body as well. Also covers Link and Refresh without a list of names. | The free-text scrubber also cuts other token-like text in an upstream's error page, which is wanted here. |
  | B: header only, as reported | `headFacts` cuts Location, Content-Location, Link and Refresh. | The head is clean; the body still shows the address. | Smallest change. | Does not close the finding. |

  **Chosen:** SRL-CONNTEST-1, a variant of option A. In a failed stage's exchange: `Location` and `Content-Location` are parsed
  (relative ones too) and shown through the installation scrubber's `HandedURL`, an unparsable one reads [redacted]; every other
  shown header value goes through `Scrubber.String`, except the two challenge headers `WWW-Authenticate` and
  `Proxy-Authenticate`, which stay as sent; the body of a 3xx answer is not shown at all; the body of any other answer goes
  through `Scrubber.String`. The test's own secrets are replaced as today.

  **Why:** A signed address is a credential issued to an account whose secret the tester may not read; the rule that hides its
  values exists and was only not applied here. Dropping a redirect's body closes relative and absolute targets alike and loses
  nothing: the body repeats the Location. The challenge headers are exempt because they carry no credential and the free-text
  rule would damage them.

  **Checked in the code by the decider:** The suspicion holds by reading, and is wider. internal/outbound/roundtripper.go:87,96
  (`pr.sent` with the scrubbed request address, `pr.answered`); probe.go:203-213 and :244-276 (`headFacts` copies every header
  but the ones `sensitiveHeader` names; Location is not one); conntest.go:260-272 puts `exchangeOf(p)` into a failed stage, and
  `redact` replaces only the test's own secrets. factory.go:376-392: `CheckRedirect` refuses https to http, too many hops and a
  foreign host, or returns ErrUseLastResponse, so the last exchange is the 3xx. Go's net/http client.go:725-727 reads up to 2
  KiB of a refused redirect's body, `keptBody` keeps the first KiB, and http.Redirect writes the target into an `<a href>`: the
  body leaks the same address. R-OPS-013 rule 7 (operations-and-observability.md:2251) already says every answer shows a
  handed-back address without query values, and `Scrubber.HandedURL` exists for it. Pre-assessment right so far. Wrong in its
  fix: `Scrubber.String` on every header value would turn `WWW-Authenticate: Bearer realm="…"` into `Bearer [redacted]"…` (the
  `bearer` pattern, internal/observability/redact.go:151), the most useful header of a failed test; and `String` only rewrites
  absolute http(s) addresses (`absoluteURL`), so a relative target in a body would stay.


### SRL-CREDHOST-1: A remote's credential is no longer sent to every host a too-wide wildcard matches, and an outbound proxy's stored password is asked for again when the proxy's scheme or port changes

- **Findings:** SR-126, SR-127
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  - Rule: a typed or kept secret goes only where its writer meant it to go.
  1. `hostpattern.Confined(p string) bool` in internal/hostpattern: a pattern without `*` or `?` passes. Otherwise the text after the last wildcard must start with `.` and hold at least two labels, and the last label must hold a letter. Passes: `*.example.com`, `registry-?.example.com`, `*.svc.cluster.local`, `*.co.uk`. Refused: `*`, `*.com`, `*.corp`, `*example.com`, `10.0.0.*`, `10.*.0.1`. Decision: no public suffix list (the answer would change with the list compiled into a release); shared-hosting domains stay the writer's decision and H-610 says so.
  2. Asked only for an entry with sendCredentials true, at both writers: `remoteResolver.url` (field error at /remote/extraHosts/<i>/pattern; it also covers hosts taken from a preset) and `checkPresetHosts` (at <at>/<i>/pattern). Entries without the tick stay as wide as today. No product preset is affected (the only ticked ones are `auth.docker.io` and `gitlab.com`).
  3. A new field reason `credential_pattern` (internal/errs/fields.go, the `FieldReason` list of api/openapi.yaml with the generated copies, web field-words.ts in both locales), sentence: a host that receives the credential is one host, or a pattern below one domain such as *.example.com. Decision: a new reason, because the screen shows one sentence per reason and neither `credential_host` (speaks of an untrusted host) nor `host` (does not say why the same pattern passes without the tick) fits.
  4. Proxy: in `checkPassword` the keep case holds a sealed password only when `old.Scheme == u.Scheme && old.Host == u.Host` (`ParseURL` already returns a lower-case host with an explicit port); otherwise `value_needed` at /password, the text naming the old and the new address. Decision: every change of the address asks again, also http to https, so there is one rule and it equals Q-REPO-503. The case of a stored reference is not touched.
  5. Screen: `passwordAskedAgain` of outbound-proxy-model.ts compares scheme, host and port (replace `hostOf` by the whole origin); the sentence `proxy.password.again` says 'another address', both locales.
  6. Q-REPO-572 is amended (its heading and option (a) say address, not host); the comment of `checkPassword` follows.
- **Where:** internal/hostpattern/hostpattern.go; internal/repository/validate_remote.go (`remoteResolver.url`), registry_presets.go (`checkPresetHosts`); internal/errs/fields.go; api/openapi.yaml (`FieldReason`, the description of `extraHosts`) and the generated internal/api/v1/gen, internal/tfprovider/gen, web/src/app/api/generated; web/src/app/shared/field-words.ts; internal/outboundproxies/proxies.go (`checkPassword`); web/src/app/features/settings/outbound-proxy-model.ts, outbound-proxy-editor.ts; web/src/locale/messages.xlf and messages.de.xlf.
- **Tests:** All unit, strings only. internal/hostpattern: a table of about twelve patterns for `Confined`, microseconds. internal/repository: three rows for a remote (`*` with the tick is 422 `credential_pattern` at /remote/extraHosts/0/pattern; `*.example.com` with the tick is stored; `*` without the tick is stored) and one row for a preset, milliseconds. internal/outboundproxies: in the existing table of proxies_test.go, same host with the other scheme and same host with another port each answer `/password value_needed`; the existing case 'a kept password on the same host' becomes the unchanged address; milliseconds. Web: one case in outbound-proxies.spec.ts for a changed port. No integration case, no data. CI: under one second in the unit jobs, nothing in any format's leg.
- **Gate:** Integration areas repository, api, upstream, proxy, conventions. Web: unit tests, the i18n check, and renders of the remote form with the refused host and of the proxy editor with the sentence (both schemes, wide and narrow, not committed).
- **Docs:** docs/spec/repositories-and-proxy.md: R-REPO-024 (extraHosts), R-REPO-033, R-REPO-037 and Q-REPO-572 with its row in docs/decisions.md; docs/security/remote-repositories.md (the hop-policy table and H-610: the list is confined by validation, a shared-hosting domain is not); docs/security/egress.md (H-3534: a kept password no longer follows a downgrade); docs/manual/administer/remote-repositories.md, upstream-registries.md and outbound-proxies.md.
- **Depends on / collides with, by its decider:** Collides with SRF-KEEP-1 (queue 45): same Go package internal/repository in other files (delegated.go, upstream_ops.go), and both change api/openapi.yaml, the two locale files, R-REPO-033 and docs/security/egress.md; the later landing rebases. If a package is cut for SR-258 and SR-297 (other groups; internal/repository/validate_remote.go `bound`, internal/outboundproxies/proxies.go `checkPassword`, internal/agent/settings.go), it changes the same function `checkPassword` and should join this package or land after it.
- **What a user or administrator notices:** A further host that receives the credential must be one host or a pattern below a named domain; `*`, `*.com` and address wildcards are refused there with a sentence that says so. Changing the scheme or port of an outbound proxy with a stored password asks for the password again.
- **Shares files with** (not built side by side): SRF-KEEP-1, SRL-SECRETREF-1, SRL-RECENTTRUST-1
- **Settled across the groups (this holds where it differs from the points above):** No merge with SRL-SECRETREF-1 (SR-258), which this package expected to change checkPassword: checked, it changes remoteResolver.bound and credential.binding and leaves the proxy's password alone. The two share internal/repository/validate_remote.go in different functions (url here, bound there).
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-126** (holds as reported): A `sendCredentials` host pattern may be a bare wildcard, so the credential follows any host an upstream names

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a credential pattern ends in a named domain | One function `hostpattern.Confined(p)`: a pattern without a wildcard passes. Otherwise what follows the last `*` or `?` must be `.` plus at least two labels (`*.example.com`, `registry-*.example.com`); this is the shape `BindsPattern` already demands of a reference. It is asked only where sendCredentials is true, in `remoteResolver.url` and in `checkPresetHosts`. The field error stands at /extraHosts/<i>/pattern with a sentence that names the rule. | Saving `*`, `*.com`, `*.corp`, `*example.com` or `10.0.0.*` with 'Receives the credential' ticked answers 422 at that field. Hosts without the tick may stay as wide as today. No product preset is touched: the only wildcard presets are NuGet's, and they receive no credential. | One pure rule at the two places patterns are written. It closes the bare wildcard, the TLD, the missing dot and the IP wildcard. It gives a typed secret the shape a mounted one already has. | `*.co.uk` and shared hosting (`*.blob.core.windows.net`) still pass. A one-label internal zone (`*.corp`) has to be listed host by host. |
  | B: as A, with the public suffix list | The tail must not itself be a public suffix, asked of golang.org/x/net/publicsuffix (golang.org/x/net is already in go.mod; the package is not used today). | As A, and `*.co.uk` is refused; multi-tenant hosts are refused where the list names them. | Also covers domains where anybody can rent a neighbouring name. | The answer then depends on a list compiled in at build time, so the same configuration can be accepted by one release and refused by the next. It may refuse a cloud registry's own wildcard. The refusal is harder to explain. Which of these hosts the list holds was not checked. |
  | C: a warning only | The write succeeds with a warning, as the plain-http upstream does today (WarnPlainHTTPUpstream). | The writer sees a note beside the saved remote. | Refuses nothing. | No real client or registry needs the pattern, so accepting it has no benefit, and a warning is easily missed. |

  **Chosen:** SRL-SECRET-1. `hostpattern.Confined(p)`: a pattern without a wildcard passes; otherwise the text after the last
  `*` or `?` must be `.` plus at least two labels, the last of which holds a letter (`*.example.com`, `registry-?.example.com`
  pass; `*`, `*.com`, `*.corp`, `*example.com`, `10.0.0.*`, `10.*.0.1` do not). Asked only where sendCredentials is true, in
  `remoteResolver.url` (422 at /remote/extraHosts/<i>/pattern) and in `checkPresetHosts`. A new field reason
  `credential_pattern` with its own sentence in both locales. No public suffix list; H-610 says that `*.co.uk` and shared
  hosting stay the writer's decision.

  **Why:** No real registry needs its credential host matched by fewer than two named labels, and a typo (`*` for
  `*.example.com`) today hands the account's password to any host a compromised upstream names. One pure function at the two
  places patterns are written closes it. A public suffix list would make the same configuration valid in one release and invalid
  in the next.

  **Checked in the code by the decider:** Read internal/hostpattern/hostpattern.go (`Check` is a character class only),
  internal/repository/validate_remote.go:210-230 (`remoteResolver.url` calls only `Check`), :351-361 (`bound`, the width rule
  `BindsPattern`, runs only for a mounted reference), internal/repository/registry_presets.go:117-135 (`checkPresetHosts`, same
  hole), internal/outbound/hop.go (`HostIn` uses path.Match, whose `*` spans dots; `hostAllowed` sends the credential to every
  https host that matches). Product presets: the only wildcard entries are NuGet's (`*.nuget.org`, `*.blob.core.windows.net`)
  and carry no sendCredentials; the only ticked ones are `auth.docker.io` and `gitlab.com`. Pre-assessment right on all of this.
  One addition: its rule (two labels after the last wildcard) still passes an address pattern such as `10.*.0.1`; the tail's
  last label must hold a letter. The UI shows a sentence per reason code (web/src/app/shared/field-words.ts), not the server's
  text, so reusing `credential_host` or `host` would show a sentence that does not explain the refusal.

  **SR-127** (holds as reported): Outbound proxy keeps its stored password across a change of scheme or port

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: same scheme, host and port, or the password again | `checkPassword` keeps a sealed password only when the parsed proxy URL is unchanged. `ParseURL` demands an explicit port and lower-cases the host, so scheme plus Host is the whole comparison and equals the stored URL. The screen's helper compares the same three. Q-REPO-572 is amended; a mounted reference stays bound by its folder. | An administrator who changes the scheme or port of a proxy with a stored password types it again: 422 secret_value_required at /password, and the screen asks as soon as the address differs. | One rule for every kept secret (Q-REPO-503). Nothing to reason about. The screen already has the prompt. | Moving a proxy from http to https also asks once, although that is the safer direction. |
  | B: refuse only the downgrade from https to http | The scheme is compared in one direction, the port not at all. | The password is asked for again only on a downgrade. | No typing when a proxy moves its port or gains TLS. | Leaves the other listener of a shared host open and adds a second, asymmetric rule. |

  **Chosen:** SRL-SECRET-1, option A. A sealed proxy password is kept only while scheme, host and port are unchanged; any other
  change of `proxyUrl` without the password answers 422 `secret_value_required` at /password. The screen compares the same three
  and its sentence says 'another address'. Q-REPO-572 is amended. A mounted reference stays bound by its folder as today (that
  is SR-258's question, not this group's).

  **Why:** The password was given for one listener. https to http sends it in clear, another port sends it to another service of
  the host, and the writer was never shown it. Comparing the whole address is simpler than today's code and is the rule upstream
  secrets already follow (Q-REPO-503). A one-direction rule (only the downgrade) leaves the other listener open and adds a
  second rule.

  **Checked in the code by the decider:** Read internal/outboundproxies/proxies.go:185-218: the keep case of `checkPassword`
  compares `old.Hostname()` with `u.Hostname()` only; `ParseURL` (:131-155) demands an explicit port and returns scheme plus
  lower-case host:port, so comparing Scheme and Host is the whole address.
  web/src/app/features/settings/outbound-proxy-model.ts:87-100 mirrors the host-only rule (`hostOf`, `passwordAskedAgain`), and
  the sentence `proxy.password.again` says 'another host'. Q-REPO-572 (docs/spec/repositories-and-proxy.md:13243) is the
  development agent's decision of 2026-12-14 and names 'a port or scheme change keeps it' as an advantage without weighing it.
  Pre-assessment right.


### SRL-PUBLISHPROBE-1: Publishing a new package no longer tells a remote's upstream a name that the remote's rules block

- **Findings:** SR-131
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  - Rule: whether a remote member serves a name is never asked of its upstream when the member's delivery rules do not deliver that name (R-CUR-002).
  1. `vremotes.Probe` (internal/formathost/virtual_remotes.go): before `Engine.Probe`, the delivery decision for the call's package and path is taken as a client's read takes it, with `memberUndelivered` asked without the caller's subject (a publish by a system subject is decided like any client's; the configuration check already passes none). A refusal answers `virtual.NotServed`; no request is built for the upstream.
  2. Covers both callers of `Resolver.serves`: the first publish (shadow.go) and the check of a configuration change (shadow_config.go).
  3. Decisions: `NotServed`, not `Undetermined` (a block must not stop the name's owners from publishing). The exact decision of the read path, not `Routing.KeepsAway`, which also matches the stem of a blocked prefix and would call a delivered public package not served. The stored state is still read first and a stored document still counts as served: it tells the upstream nothing and errs toward refusing.
  4. Formats that answer through `Names.ServesName` are not changed; by the contract they read a stored index and send no single name (not re-read per format here).
- **Where:** internal/formathost/virtual_remotes.go (`vremotes.Probe`, a small change of how `memberUndelivered` is called).
- **Tests:** Unit in internal/formathost beside virtual_remotes_verify_test.go, with its fake engine that records what it was asked; no upstream, bytes, milliseconds: a remote with a blocking section rule answers NotServed and the engine's Probe was not called; the same for the mode onlyAllowed without an allow; a name the rules deliver is asked once; the stem of a blocked prefix (`acme` with `acme-*` blocked) is asked once; a system subject gets the same answers. CI: milliseconds in the unit job; no integration case and nothing in a client's leg.
- **Gate:** Integration areas virtual, repository, npm, conventions.
- **Docs:** docs/spec/repositories-and-proxy.md: R-REPO-048 ('Whether R serves n': a name the member's rules do not deliver is not served and not asked; the bullet 'Not checked' no longer says 'as at a publish') and H-10 ('Probes disclose new names upstream': a block of the name also ends the probe; lifting a block later is not checked for shadowing, the automatic claim covers the name where it is on); docs/security/remote-curation.md (a row for the probe of a first publish in the guard table); docs/developer/virtual.md where the probe is described.
- **Depends on / collides with, by its decider:** None in the queue. SRF-SEARCH-1 is only suggested in gates-on-sibling-paths.md and not queued; if it is cut later it changes internal/formathost/query.go, not this function, and must not replace this decision by `KeepsAway`.
- **What a user or administrator notices:** A first publish of an internal name that a remote member blocks sends nothing to that remote's upstream, and is no longer refused with shadows_remote_package or 503 because of that remote.
- **Name:** the deciders' results and files call it `SRL-PROBE-1`.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-131** (holds as reported): The shadowing check asks a remote member's upstream for a name the member's delivery rules block

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a name the member's rules do not deliver is 'not served', without a request | In `vremotes.Probe`: when the built request carries `Undelivered`, answer `NotServed` before `Engine.Probe`. It is the decision the read path takes for the same member and path (step 5a), so it is exact on the name and covers a blocking rule and the mode onlyAllowed alike. The stored state is still read first and still counts as served. Both callers of `serves` are covered. | A first publish of a blocked internal name sends nothing upstream, and no longer fails while that upstream is down or because it holds the same public name. Consumers of the virtual repository lose nothing: that remote never gave them the name. | Three lines at the one place where the refusal is already computed and thrown away. Makes R-CUR-002 true. The block does what its page promises. | When someone later lifts the block, the remote offers the name beside the local one if the publishing repository has automatic claims switched off. A change of delivery rules asks no shadowing question today either; write that into H-10. |
  | B: 'undetermined' instead | The same place answers `Undetermined`. | A CI token with deploy only gets 503 shadow_check_unavailable for every new internal name that is blocked at the remote, for good. | The member keeps counting. | The block meant to protect a name would stop its owners from publishing it. |
  | C: ask `Routing.KeepsAway` in `Resolver.serves` (the report's sketch) | The search guard decides before the probe. | As A, but names that are only the stem of a blocked prefix also count as not served. | Reuses the guard of the searches. | Opens an unasked shadowing of a public package the remote does deliver. Q-CUR-278 option (c) rejected mixing the two questions for the same reason. |

  **Chosen:** SRL-VIRTUAL-1, option A. In `vremotes.Probe`: the member's delivery decision for the name is taken as a client's
  read of the same path takes it (`memberUndelivered`, asked without the caller's subject); when it refuses, the answer is
  `NotServed` and no request is sent. The stored state is still read first and still counts as served. Not `KeepsAway`.

  **Why:** A name the member delivers to nobody cannot be shadowed, so 'not served' is the true answer, and it makes R-CUR-002
  and the security page's promise hold: a blocked internal name is not sent upstream. It also ends the false refusal and the 503
  for such a name while that upstream is down. `Undetermined` would stop the name's owners from publishing for good.

  **Checked in the code by the decider:** Read internal/formathost/virtual_remotes.go:87-117 (`request` sets `Undelivered:
  memberUndelivered(...)`), :122-140, :243-265 (`Probe` builds that request and then calls `Engine.Probe(ctx, rq.Remote,
  rc.Path, rq.Adapter)`: the refusal is dropped and the GET goes out); internal/virtual/shadow.go:205-258 (`serves`: stored
  state first, then the probe) and shadow_config.go:128 (the configuration check calls the same `serves` with an empty caller);
  internal/proxy/metadata.go:62 and artifact.go:77 (the read path refuses on `Undelivered` before anything else);
  internal/repository/withheld.go:23-41 (`KeepsAway` also matches the stem of a blocked prefix). R-CUR-002
  (remote-curation.md:199) states the rule that is broken. Pre-assessment right, including that the report's `KeepsAway` sketch
  would wrongly call a delivered package not served. One addition: `memberUndelivered` returns nil for a system subject, so a
  first publish made by one would still probe; the probe's question is what the member delivers to clients and must not depend
  on the publisher.


### SRL-BASTIONREG-1: An administrator who may only set a Bastion's limits can no longer clear its description

- **Findings:** SR-149
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  - Rule: the permission a patch of a Bastion registration needs is decided on the parsed patch, on what will be written.
  1. A method on `bastionmain.Patch` beside the struct (internal/bastionmain/registrations.go) reports whether the patch changes anything but the limits: Description, Disable, Handover, GUI, Docs, HideRepositories or Egress is set. A later member is added there.
  2. `bastionPatchAllowed` (internal/api/v1/bastion_registrations_api.go) no longer looks at the raw members: limits:write is asked when `Limits` or `Preset` is set; endpoints:write is asked unless the patch sets limits and nothing else. A patch that changes nothing (`{}`, or only nulls that mean 'unchanged') needs endpoints:write as before. The local `present` helper goes.
  3. No change of what a null means for any member.
- **Where:** internal/api/v1/bastion_registrations_api.go (`bastionPatchAllowed`), internal/bastionmain/registrations.go (the method on `Patch`).
- **Tests:** Unit, no database, milliseconds: two lines in `TestR_BAS_093_ThePatchOfTheLimitsNeedsLimitsWrite` (internal/api/v1/bastion_configuration_test.go): limits:write alone with `{"limits":{"mode":"audit"},"description":null}` answers 403 before the service writes; limits:write alone with `{"limits":{"mode":"audit"},"egress":null,"switches":null}` is not refused for the permission. CI: nothing measurable.
- **Gate:** Integration areas bastionreg, conventions.
- **Docs:** None to change: Q-BAS-325 (docs/spec/bastion.md) already states the rule; the comment of `bastionPatchAllowed` follows the code.
- **Depends on / collides with, by its decider:** None. It shares no file with SRL-BASTION-1; one builder can take both in one landing (areas bastion and bastionreg).
- **What a user or administrator notices:** A PATCH with limits and `"description": null` from a caller without endpoints:write answers 403.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-149** (holds as reported): A limits-only caller clears a Bastion registration's description with a null

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: decide on the parsed patch | `limitsOnly` is true when the patch changes limits and Description, Disable, Handover, GUI, Docs, HideRepositories and Egress are all nil. A small method on `bastionmain.Patch` next to the struct names them, so a later member is added in one place. | The request answers 403 'endpoints:write is required'. A null that changes nothing (`"egress": null`) keeps passing with limits:write. | The decision rests on what will be written, so null and any later parser rule cannot split the two again. | None found. |

  **Chosen:** SRL-BASTIONREG-1. The decision rests on the parsed patch: a method on `bastionmain.Patch` says whether it changes
  anything but the limits (Description, Disable, Handover, GUI, Docs, HideRepositories, Egress), and `bastionPatchAllowed` asks
  limits:write when Limits or Preset is set and endpoints:write unless the patch changes limits only.

  **Why:** The permission is decided on what will be written, so a null, or any later rule of a parser, cannot split the
  decision from the act again. Ten lines, no behaviour changes for a caller who holds both permissions.

  **Checked in the code by the decider:** Read internal/api/v1/bastion_registrations_api.go:331-376 and :407-424:
  `bastionPatchAllowed` decides `limitsOnly` with `present(raw)`, false for null, while `patchString` (auth_patch.go:20-32)
  reads `"description": null` as a pointer to the empty string; `Disable` is already decided on the parsed patch;
  `patchSwitches`, `patchStrings` and `bastionLimitsPatch` read a null as nothing. `present(` is used in this function only.
  internal/bastionmain/registrations.go:153-172 (`Patch`). The existing test (bastion_configuration_test.go:39-55) has no null
  case. Pre-assessment right.


### SRL-SSH-1: SSH module sources no longer accept or make RSA signatures with SHA-1, and an RSA sign-in key shorter than 2048 bits is refused

- **Findings:** SR-128
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  - Rule: no SHA-1 signature in either direction of an SSH connection, and RSA sign-in keys from 2048 bits.
  1. `hostKeyAlgorithms` (internal/outbound/ssh.go): a pinned RSA key adds `rsa-sha2-512` and `rsa-sha2-256` only, never `ssh-rsa`.
  2. `sshTransport.RoundTrip`: an RSA signer is restricted with `ssh.NewSignerWithAlgorithms` to the same two before `ssh.PublicKeys`. Enforced in the transport so that it holds for the remote's key and a location's own `sshkey` alike. Against a server that announces no rsa-sha2 the sign-in fails instead of falling back to SHA-1, as a current OpenSSH does.
  3. One exported function in internal/outbound that reads a private key and says why it is refused (passphrase, unreadable, RSA below 2048 bits). `checkSSHKey` (internal/repository/remote_sources.go) uses it and answers the existing reason `weak_key` for the third; internal/proxy/upstream/source.go uses it for the stored key (:100) and for a location's `sshkey` (:194), whose refusal says that the key in the module's address is an RSA key below 2048 bits. Ed25519 and ECDSA unchanged.
  4. The two handshake failures get a sentence that names the cause (the host offers only RSA signatures with SHA-1, which Quader neither accepts nor makes; use an Ed25519 key or HTTPS), under the codes a handshake failure and a refused key have today. No new code.
  5. Decisions: 2048 bits, the floor `weak_key` already means; RSA is kept because some Git hosts take no other key type; pinned host keys keep their size, since the server owns that key.
- **Where:** internal/outbound/ssh.go (`hostKeyAlgorithms`, `sshTransport.RoundTrip`, the key function); internal/repository/remote_sources.go (`checkSSHKey`); internal/proxy/upstream/source.go (`SourceContext` and the load of the stored key).
- **Tests:** All unit, in process, no payload. internal/outbound: `hostKeyAlgorithms` of an RSA pin holds no `ssh-rsa` (microseconds); against the in-process SSH server of ssh_test.go, two rows with one generated 2048-bit RSA key: a server whose host key signs with `ssh-rsa` only fails the handshake, and a server that accepts only `ssh-rsa` for the sign-in is not signed in to (about 0.3 s together, the key generation). internal/repository: a 1024-bit RSA key generated in the test is refused with `weak_key`, a 2048-bit one and an Ed25519 one are accepted (about 0.2 s). The existing Ed25519 cases stay. CI: about half a second in the unit job; nothing in terraformremote or a client's leg.
- **Gate:** Integration areas terraformremote, repository, conventions.
- **Docs:** docs/spec/formats/terraform.md (R-TF-017 and Q-TF-105: the algorithms and the floor); docs/security/terraform.md (the source credentials rows); docs/manual/formats/terraform-module-sources.md (one sentence on key types: Ed25519 recommended, RSA from 2048 bits, a host must sign with SHA-2).
- **Depends on / collides with, by its decider:** Collides with SRF-KEEP-1 (queue 45) only in the documentation: both change R-TF-017 and Q-TF-105 of docs/spec/formats/terraform.md and docs/security/terraform.md around the source credentials; the later landing rebases. No shared Go file (SRF-KEEP-1 changes delegated.go and upstream_ops.go).
- **What a user or administrator notices:** An RSA key below 2048 bits is refused when an SSH source key is saved. A Git server that can only prove itself or accept a sign-in with RSA and SHA-1 fails over SSH with a sentence that says why.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-128** (holds differently): SSH module sources accept a sign-in key of any type and size and a SHA-1 host-key signature

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: no SHA-1 in either direction, RSA from 2048 bits | `hostKeyAlgorithms` offers only rsa-sha2-512 and rsa-sha2-256 for an RSA pin. `sshTransport.RoundTrip` wraps an RSA signer with `ssh.NewSignerWithAlgorithms(..., rsa-sha2-512, rsa-sha2-256)`, which also covers a location's own key. `checkSSHKey` refuses an RSA modulus below 2048 bits; Ed25519 and ECDSA stay as they are. | A stored RSA key shorter than 2048 bits answers 422 at the key's field. A Git server that can only sign with SHA-1 fails its fetch with a handshake error. Terraform's own git over a current OpenSSH fails there too. | Matches OpenSSH's default and Quader's existing 2048-bit floor. Keeps RSA for Git hosts that take no other key type (Azure DevOps and AWS CodeCommit are known for this; not verified here). | An old self-hosted Git server without rsa-sha2 cannot be used over SSH; HTTPS remains. |
  | B: refuse RSA sign-in keys outright | `checkSSHKey` accepts Ed25519 and ECDSA only. | A user of a Git host that takes only RSA keys cannot use SSH sources. | The shortest policy. | Refuses what real hosts require; no attack is closed that A leaves open. |
  | C: the report's 3072-bit floor | As A, with 3072 bits and a warning. | The common 2048-bit key (ssh-keygen's default for many years) is refused. | A longer margin. | Differs from the floor used elsewhere in Quader and refuses keys that Git hosts accept. |

  **Chosen:** SRL-SSH-1, option A. No SHA-1 in either direction: an RSA pin offers rsa-sha2-512 and rsa-sha2-256 only; the
  transport restricts an RSA sign-in signer to the same two, whatever key arrives. RSA sign-in keys need 2048 bits or more,
  checked by one function at the write (`weak_key` at the key's field) and for a location's own `sshkey`. Ed25519 and ECDSA
  unchanged. Pinned host keys keep their size: the server owns that key.

  **Why:** It matches what a current OpenSSH does by default (ssh-rsa off since 8.8, also for the sign-in when the server
  announces nothing), so nothing a current git client reaches is lost, and it uses the floor Quader already has. Refusing RSA
  outright would follow the policy more literally but lock out Git hosts that take no other key type; that is the 'ecosystem
  forces it' case. 3072 bits would refuse the 2048-bit keys such hosts issue.

  **Checked in the code by the decider:** Read internal/outbound/ssh.go:78-84 and :233-254: an RSA pin adds `ssh.KeyAlgoRSA`
  (SHA-1) to the host key algorithms, and the sign-in uses `ssh.PublicKeys(a.Signer)` with the plain signer.
  internal/repository/remote_sources.go:147-160: `checkSSHKey` takes whatever `ssh.ParsePrivateKey` reads. golang.org/x/crypto
  v0.61.0 (go.mod:74) read in the module cache: keys.go:1289 'DSA keys are not supported', so DSA is not reachable;
  client_auth.go:260-331 `pickSignatureAlgorithm` falls back to the key format `ssh-rsa` when the server sends no
  server-sig-algs or no common algorithm, so an RSA sign-in key can sign with SHA-1 too. That second road is missing in the
  report; the pre-assessment found it and is right. Three places parse a key: remote_sources.go:151,
  internal/proxy/upstream/source.go:100 and :194 (a location's own `sshkey`, never checked at a write). The 2048-bit floor
  already exists as `weak_key` (internal/repository/validate_hex.go:62). The owner's policy stands in the review's brief
  (SECURITY_REPORT.md:579: no RSA unless the ecosystem forces it). Not verified: that Azure DevOps still takes RSA keys only; it
  is my memory, not something read here.


## Notes

The decider: All eight findings hold in the checkout at 49a4e7d59a and none is fixed by today's landings. Nothing was built, run
or written; the Go module cache and the standard library were read for golang.org/x/crypto v0.61.0 and net/http. No question for
the owner: every choice follows an existing rule (R-CUR-002, R-OPS-013 rule 7, R-BAS-096, Q-BAS-325, Q-REPO-503) or amends a
decision of the development agent (Q-REPO-572, Q-REPO-106, the details of Q-TF-105). Where the pre-assessment was corrected: -
SR-129: `Scrubber.String` on every header would damage `WWW-Authenticate: Bearer realm=…`, and it does not cover a relative
address in a body. Chosen: `HandedURL` for Location and Content-Location, challenge headers untouched, no body for a 3xx. -
SR-130: at the limit today the remedy itself (a manual prefix claim) is refused, and the claims read is polled by the section
Names, so the automatic claims must leave its default answer. Both are in the package. - SR-126: the proposed rule passed
`10.*.0.1`; the tail's last label must hold a letter. A new field reason instead of reusing one, because the screen shows one
sentence per reason. - SR-131: a system subject would still have probed; the decision is asked without the subject. Its
additions to the report were confirmed: the body leak (SR-129), the SHA-1 fallback of the sign-in (SR-128), the `KeepsAway` trap
(SR-131), the unread marking and the missed failed authentication (SR-155). Not verified: - SR-128: which Git hosts take RSA
keys only or still sign with SHA-1 only (the reason RSA is kept is my memory of Azure DevOps, not something read here). -
SR-130: the cost of reloading the claim index with 10,000 rows; the builder measures it and fixes the number. - SR-155: that the
main installation marks its answers to body routes, and what it counts itself of failed sign-ins that arrive through a Bastion.
- SR-131: that each name-server format (Debian, RPM, Helm, Conda, apk, CRAN) sends no single name upstream. For the
orchestrator: - SR-258 and SR-297 lie in other groups and are the same rule as SRL-SECRET-1 (bounds-and-validation.md sketched
one package for the four). If they are judged `fix`, they should join SRL-SECRET-1 or land after it: SR-258 touches the same
`checkPassword`. - SRL-BASTIONREG-1 and SRL-BASTION-1 share no file and can go to one builder in one gate chain. SRL-SSH-1 and
SRL-CONNTEST-1 are both in internal/outbound in different files and can run side by side. - Three packages change sentences on a
screen (SRL-SECRET-1, SRL-CLAIMS-1) and need renders before they land (rules.md hard rule 11). - Each package that amends a
decision or adds a gap needs identifiers reserved (Q-REPO, H) as the plan's table 'In work' does.

The first reader: Everything here was read in the checkout at 49a4e7d59a; nothing was built or run. None of the eight findings
is already fixed: the five fixes landed on top of the plan touched none of these functions, as far as I read. Three findings
need more than the report's own fix: - SR-129: the redirect's body carries the signed address too, not only the Location header.
- SR-131: the report's sketch with `KeepsAway` would open a new, unasked shadowing for the stem of a blocked prefix. - SR-155:
without reading the answer's marking, unknown tokens are still never charged. The same gap lets failed credentials on body
routes escape the Bastion's timeout. That is a new observation and is not in the report's text for SR-155. Not verified: - Which
Git hosts accept only RSA keys, or still sign with SHA-1 (SR-128). - What the public suffix list holds for cloud hosts (SR-126,
option B). - The cost of reloading the claim index with 10,000 claims (SR-130). - What the main installation itself counts of
failed sign-ins that come through a Bastion (SR-155). - That each name-server format sends no single name upstream (SR-131). No
question for the owner. Every choice here is technical or follows from an existing rule, and the decisions to amend (Q-REPO-572,
Q-REPO-106) are the development agent's own. Q-TF-105 is the owner's in its choice (SSH, a key per remote, pinned host keys);
SR-128 changes only the details the development agent decided.
