# Security fixes · Info findings

One page of [the plan of the security review's fixes](../security-fixes-plan.md#the-info-findings): the Info findings no earlier
package had fixed. The [review](../../SECURITY_REPORT.md) left 71 Info findings; 12 were fixed on `main` when the other 59 were
decided, and those stand here. Landed since, on 2026-12-24 and 2026-12-25: SRI-AUTH-1, SRI-AUTH-2, SRI-SCRUBJSON-1,
SRI-RAWDEPLOY-1, SRI-CIREPLAY-1, SRI-OSVLIMIT-1, SRI-AGENTTOOLS-1, SRI-SHELLTEXT-1, SRI-PENDINGLINK-1, SRI-CHECKSUM-1,
SRI-AUTHZ-1, SRI-BASTIONINTAKE-1, SRI-BODYTEXT-1, SRI-PUBLISTING-1, SRI-CURATION-1, SRI-ITEMPATH-1, SRI-HFCOMMIT-1,
SRI-GOSUMDB-1, SRI-JWK-1, SRI-BLOBWRITE-1, SRI-SQLTEXT-1, SRI-HASHKEY-1, SRI-COMPRESS-1, SRI-SIGREAD-1, SRI-OWNERS-1,
SRI-IDEMPOTENCY-1, SRI-CIPIN-1, SRI-ACCOUNTS-1, SRI-OUTBOUND-1, SRI-RESOLUTION-1, SRI-SIGVIEW-1 and SRI-DOCUMENT-1, the
sentences of SR-292, SR-299 and SR-306, and all eleven riders, SR-308 with SRL-LISTTEXT-1, SR-291 with SRL-IMPORT-1, SR-302 with
SRL-RELEASEJOBS-1, SR-273 with SRL-PYPIFORM-1, SR-270 with SRL-LIMITVIEW-1, SR-278 with SRL-STORE-1, SR-297 with SRL-CREDHOST-1,
SR-303 with SRL-READMEBIDI-1, SR-327 with SRL-RECENTSET-1, and SR-280 and SR-322 with SRL-CURSOR-1. No package of this page is
left to build. SRL-UPSTREAMADDR-1, SRL-ACTORNAMES-1, SRL-FILEDETAIL-1, SRL-AUTOCLAIM-1, SRF-PUBWALK-1, SRF-PUBRATIO-1,
SRF-GEMSHA1-1, SRL-AGENT-1, SRF-AGENTEVENT-1, SRL-PGP-1, SRL-LOG-1, SRL-CITEMPLATE-1, SRL-CRYPTODOC-1, SRL-IDLINK-1,
SRL-LIMITRULES-1, SRL-LIMITVIEW-1, SRL-HFBOUNDS-1, SRL-STORE-1, SRL-CONNTEST-1, SRL-PUBLISHPROBE-1, SRL-GROUPGUARD-1,
SRL-OWNERORACLE-1, SRL-CREDHOST-1 and SRL-POLICYCOUNT-1, which some packages below wait for or share files with, have landed
too; where this page and the plan differ, the plan holds.

They were decided on 2026-12-24 at main `7ea550aa7d`, in eleven groups by the review's modules and sweeps. For each group a
first reader assessed every finding and wrote its options; the development agent's deciding agent checked the facts again in the
code and decided. Read only: nothing of Quader was built or run, and what stayed unverified is said in the package or in the
[Notes](#notes). Each decision stands until the owner objects; none of them needed a question to him. This page is a plan: a
package marks its findings in the report when it lands, and its builder writes each decision, with the options named here, as a
decision block of the specification.

| Verdict | Findings | What happens |
|---|---|---|
| fix | 45 | 31 packages, 27 S and 4 M ([below](#packages)). SR-309 has two of them |
| ride | 11 | With a package that already exists ([below](#riders)) |
| document | 3 | No code, all written: SR-292, SR-299 and SR-306 ([below](#closed-by-documentation)) |

## Verdicts

"Holds differently" means that the flaw is there but its reach or its cause is another than the report says; the package's "Why"
names the difference.

| Finding | What it is | Reading | Verdict | Why |
|---|---|---|---|---|
| [SR-259](../../security-review/module-01-http-edge.md#sr-259) | A stored idempotent outcome is replayed to any credential of the same principal, and the query is not compared | holds differently | fixed by SRI-IDEMPOTENCY-1 | a wrong stored answer is real, and comparing query and precondition refuses no real client |
| [SR-260](../../security-review/module-01-http-edge.md#sr-260) | The compression backstop for secrets looks at each write alone once gzip has started | holds differently | fixed by SRI-COMPRESS-1 | a file downloaded in the UI passes the compression today, against the specification |
| [SR-261](../../security-review/module-02-authentication.md#sr-261) | The ID token's payload is decoded without the duplicate-member check its header gets | holds as reported | fixed by SRI-AUTH-1 | one reader for signed claims in place of two |
| [SR-262](../../security-review/module-02-authentication.md#sr-262) | Without `server.base_url` the URL of Ollama's signed token request is built from the request's Host header | holds as reported | fixed by SRI-AUTH-1 | the address a signature is bound to must not be the sender's choice |
| [SR-263](../../security-review/module-02-authentication.md#sr-263) | The return path after sign-in admits dot segments and leaves /ui/ | holds differently | fixed by SRI-AUTH-1 | one check makes the stated contract true, the fragment included |
| [SR-264](../../security-review/module-02-authentication.md#sr-264) | A token lifetime in seconds overflows before its bounds are checked | holds as reported | fixed by SRI-AUTH-1 | the number is cut before the product, and the existing refusal does the rest |
| [SR-266](../../security-review/module-03-authorization-core.md#sr-266) | A CI subject without a bundle reads internal, and a repository document that does not parse fails open | holds differently | fixed by SRI-AUTHZ-1 | the decision point fails closed on its own |
| [SR-267](../../security-review/module-03-authorization-core.md#sr-267) | A virtual repository's route matches include and exclude patterns on the name as passed | holds as reported | fixed by SRI-AUTHZ-1 | one line makes the function independent of its callers |
| [SR-268](../../security-review/module-03-authorization-core.md#sr-268) | The delivery decider over the snapshot answers delivered when the repository cannot be read | holds differently | fixed by SRI-CURATION-1 | a failed lookup is neither a yes nor a no, so it is answered as a failure |
| [SR-270](../../security-review/module-05-management-api-n-to-z.md#sr-270) | A project's usage list marks a subject as blocked for a block at a place of another project | holds as reported | fixed with SRL-LIMITVIEW-1 | the same file and the same rule: an Owner learns only what concerns the own project |
| [SR-272](../../security-review/module-06-registry-formats-and-uploads.md#sr-272) | A Hugging Face commit and a commit's file listing are decided on the model's document path, not on each file's path | holds differently | fixed by SRI-HFCOMMIT-1 | a write is decided on every file it changes, a standing rule this format missed |
| [SR-273](../../security-review/module-07-language-formats.md#sr-273) | A PyPI upload spools the file before the permission on its project is decided | holds as reported | fixed with SRL-PYPIFORM-1 | the same loop, and the early refusal needs that package's bounded drain |
| [SR-274](../../security-review/module-09-outbound-proxy-mirror-virtual.md#sr-274) | The address policy reads an embedded IPv4 address only from IPv4-mapped and configured NAT64 forms | holds as reported | fixed by SRI-OUTBOUND-1 | no package registry lives on these address forms, and a listed prefix is judged as before |
| [SR-275](../../security-review/module-09-outbound-proxy-mirror-virtual.md#sr-275) | A remote's client certificate is also offered to an `https://` outbound proxy that asks for one | holds as reported | fixed by SRI-OUTBOUND-1 | the owner's rule: the certificate goes to the target and to no other host |
| [SR-276](../../security-review/module-09-outbound-proxy-mirror-virtual.md#sr-276) | A proxy's own address is exempt from a remote's private-address refusal also when it is dialled as a target | holds as reported | fixed by SRI-OUTBOUND-1 | the exemption belongs to the connection to the proxy, not to its address |
| [SR-278](../../security-review/module-10-stored-content-and-file-serving.md#sr-278) | The test link's curl command quotes the URL without escaping single quotes | holds as reported | fixed with SRL-STORE-1 | a few lines in the one parser the save and the test share, in the same Go package |
| [SR-279](../../security-review/module-10-stored-content-and-file-serving.md#sr-279) | A multipart or sealed write is recorded as verified without a compare against the ingest digest | holds as reported | fixed by SRI-BLOBWRITE-1 | the two writers without the comparison write the largest and every encrypted file |
| [SR-280](../../security-review/module-10-stored-content-and-file-serving.md#sr-280) | A file search's hidden position is sealed for no query, no repository and no caller | holds as reported | fixed with SRL-CURSOR-1 | the seal of the whole cursor closes it without code of its own |
| [SR-282](../../security-review/module-11-cryptography-and-signing.md#sr-282) | No signature Quader makes or checks is post-quantum, though the toolchain ships ML-DSA | holds differently | fixed by SRI-GOSUMDB-1 | the linked module reads the second key, so the gap's closing condition is met |
| [SR-283](../../security-review/module-11-cryptography-and-signing.md#sr-283) | Critical notations of an OpenPGP signature are not judged | holds as reported | fixed by SRI-SIGREAD-1 | a condition Quader does not understand must not read as valid |
| [SR-284](../../security-review/module-11-cryptography-and-signing.md#sr-284) | The CMS content-type attribute is required but its value is never compared | holds as reported | fixed by SRI-SIGREAD-1 | about ten lines, and every real signature in the fixtures keeps its verdict |
| [SR-285](../../security-review/module-11-cryptography-and-signing.md#sr-285) | A cleartext message read from a content blob is not held to begin with its header | holds differently | fixed by SRI-SIGREAD-1 | the lenient second read is reached only by files that must be refused |
| [SR-286](../../security-review/module-11-cryptography-and-signing.md#sr-286) | An RSA key of a JWK Set has no upper bound on its modulus | holds as reported | fixed by SRI-JWK-1 | the one RSA reader without a maximum gets the bound of the others |
| [SR-287](../../security-review/module-12-bastion.md#sr-287) | The Bastion's xorb number parser accepts a sign and has no lower bound | holds differently | fixed by SRI-BASTIONINTAKE-1 | not reachable; three lines end a silent dependency on another route's check |
| [SR-288](../../security-review/module-12-bastion.md#sr-288) | A feed cursor with a non-UUID ID becomes a database error instead of invalid_cursor | holds as reported | fixed by SRI-BASTIONINTAKE-1 | the specification already promises the 400 |
| [SR-289](../../security-review/module-12-bastion.md#sr-289) | A reported block's reason is stored without a length or value check | holds as reported | fixed by SRI-BASTIONINTAKE-1 | the specification already calls the list closed |
| [SR-290](../../security-review/module-13-backup-import-configuration-logging-cli.md#sr-290) | ScrubJSON skips a stored document without a trigger substring that Scrub itself would still redact | holds as reported | fixed by SRI-SCRUBJSON-1 | a second list cannot mirror the scrubber's rules on escaped text |
| [SR-291](../../security-review/module-13-backup-import-configuration-logging-cli.md#sr-291) | The Ansible importer writes the source's version string unescaped into a multipart part header | holds as reported | fixed with SRL-IMPORT-1 | its comparison with the archive's own version closes it before the header is built |
| [SR-292](../../security-review/module-14-scanners-processes-format-host.md#sr-292) | The check of the definition index's signature accepts non-zero padding before the separator | holds as reported | documentation, written | the check is the one the scanner's engine makes, and a stricter one could refuse genuine definitions |
| [SR-293](../../security-review/module-14-scanners-processes-format-host.md#sr-293) | A range with several limit events is evaluated as below every limit, where the OSV schema asks for below any | holds differently | fixed by SRI-OSVLIMIT-1 | a missed match is silent, and one rule at the writer serves every reader |
| [SR-294](../../security-review/module-15-ci-federation-assistant-docs-search.md#sr-294) | The form-value redaction loops without end when a secret's pointer cannot be removed | holds as reported | fixed by SRI-AGENTTOOLS-1 | the loop goes away, and one filter is left for one rule |
| [SR-295](../../security-review/module-15-ci-federation-assistant-docs-search.md#sr-295) | A pin leaf with ignoreCase counts as a pin and as inside a delegation's IDs | holds differently | fixed by SRI-CIPIN-1 | the save must mean what the exchange does; the owner's rule says "the exact branch" |
| [SR-296](../../security-review/module-15-ci-federation-assistant-docs-search.md#sr-296) | The single-use record of a subject token ends with a raised clock skew or the issuer's recreation | holds as reported | fixed by SRI-CIREPLAY-1 | the record must outlive every moment the token can be accepted |
| [SR-297](../../security-review/module-15-ci-federation-assistant-docs-search.md#sr-297) | A stored assistant key follows the endpoint to another port of the same host | holds as reported | fixed with SRL-CREDHOST-1 | the same rule for a stored secret, and the same sentence on the screen |
| [SR-298](../../security-review/module-16-sql-coordination-deployment-secrets.md#sr-298) | A raw project key is the operand of a LIKE in the limit subjects' suggestion | holds as reported | fixed by SRI-SQLTEXT-1 | one line, and a source rule keeps the next statement from repeating it |
| [SR-299](../../security-review/module-16-sql-coordination-deployment-secrets.md#sr-299) | The local UI development database has a fixed password in the repository | holds as reported | documentation, written | seed data on a loopback port of a developer's own machine |
| [SR-300](../../security-review/module-16-sql-coordination-deployment-secrets.md#sr-300) | The readable-rows key of the package view joins name and version with U+001F, and no rule keeps it out of either | holds differently | fixed by SRI-SQLTEXT-1 | the reported collision does not occur, but no enforced rule said why |
| [SR-301](../../security-review/module-16-sql-coordination-deployment-secrets.md#sr-301) | MD5 decides the uniqueness of a property value and the key of an audit row | holds as reported | fixed by SRI-HASHKEY-1 | a property value can be dropped without an error |
| [SR-302](../../security-review/module-16-sql-coordination-deployment-secrets.md#sr-302) | The release job installs npm packages with their scripts while the App's write token is stored in the checkout | holds as reported | fixed with SRL-RELEASEJOBS-1 | one flag in the job that package changes, under the same rule |
| [SR-303](../../security-review/module-17-web-ui-and-untrusted-markup.md#sr-303) | Sanitized upstream HTML has no bound on its size after the image rule ran | holds as reported | fixed with SRL-READMEBIDI-1 | a few lines in the same file, and the renderer's version is raised once |
| [SR-305](../../security-review/module-19-shared-format-machinery.md#sr-305) | The item store applies no path rule to a path a format builds | holds as reported | fixed by SRI-ITEMPATH-1 | the rule holds for requested paths and not yet for built ones |
| [SR-306](../../security-review/module-19-shared-format-machinery.md#sr-306) | The bidirectional-control check leaves other invisible and line-breaking characters in names | holds as reported | documentation, written | a refusal would close nothing: a display name is not unique, and look-alikes are an accepted gap |
| [SR-307](../../security-review/module-19-shared-format-machinery.md#sr-307) | The e-mail domain of a pending link is compared under the Unicode case fold, which joins two distinct domains | holds as reported | fixed by SRI-PENDINGLINK-1 | the check decides who gets an account, so it compares exactly |
| [SR-308](../../security-review/module-19-shared-format-machinery.md#sr-308) | A NUL byte in a list filter passes the fold and reaches PostgreSQL as a text parameter | holds as reported | fixed with SRL-LISTTEXT-1 | the same lines at the one place every list passes |
| [SR-309](../../security-review/sweep-01-gate-skipped-on-sibling-path.md#sr-309) | The resolution explanation and a generic virtual's checksum read tell what a request's examination stored | holds differently | the checksums fixed by SRI-CHECKSUM-1, the rest by SRI-RESOLUTION-1 | the rules are asked before the cache, in the explanation, the tiers and the checksums |
| [SR-310](../../security-review/sweep-02-fine-decision-skipped-or-wrong-coordinate.md#sr-310) | PyPI, Helm, RubyGems and pub spool and parse a /files/ deploy before the decision on the package its path names | holds as reported | fixed by SRI-RAWDEPLOY-1 | the order most formats already have |
| [SR-313](../../security-review/sweep-06-answer-wider-than-callers-scope.md#sr-313) | The owners of a package name who added each owner to every reader | holds as reported | fixed by SRI-OWNERS-1 | the plan's rule for the names of people who acted |
| [SR-314](../../security-review/sweep-06-answer-wider-than-callers-scope.md#sr-314) | A project's anchor list shows each installation anchor's signature count of the whole installation | holds as reported | fixed by SRI-SIGVIEW-1 | the number is the installation's and not the project's |
| [SR-315](../../security-review/sweep-06-answer-wider-than-callers-scope.md#sr-315) | The signatures answer names the anchors a repository's gate accepts to every reader | holds differently | fixed by SRI-SIGVIEW-1 | repository configuration goes to who may read that configuration |
| [SR-316](../../security-review/sweep-07-per-item-bound-without-sum-bound.md#sr-316) | Service accounts of a project and links of a repository are created without a bound on their number | holds differently | fixed by SRI-ACCOUNTS-1 | repository accounts feed every replica's index; the links of files become a documented gap |
| [SR-317](../../security-review/sweep-09-two-readers-disagree.md#sr-317) | A pub remote decides a version on the entry's version and serves the upstream's pubspec, which names its own | holds as reported | fixed by SRI-PUBLISTING-1 | the rule the archive is already held to, applied to the listing |
| [SR-318](../../security-review/sweep-10-unescaped-value-in-generated-output.md#sr-318) | The UI's "same request with curl" puts the project of the page's address into a single-quoted word unescaped | holds as reported | fixed by SRI-SHELLTEXT-1 | one quoting function for every value of the shown command |
| [SR-319](../../security-review/sweep-10-unescaped-value-in-generated-output.md#sr-319) | Setup templates and the CI snippet write the configured base URL into shell text without a quoting function | holds as reported | fixed by SRI-SHELLTEXT-1 | one check at the start makes every unquoted place sound |
| [SR-320](../../security-review/sweep-11-unvalidated-value-into-postgres.md#sr-320) | The management API keeps U+0000 in body strings that are bounded by length only | holds as reported | fixed by SRI-BODYTEXT-1 | one check in the one scan every body passes |
| [SR-322](../../security-review/sweep-11-unvalidated-value-into-postgres.md#sr-322) | List cursors of jobs, delivery rules and cleanup hand their key values to SQL casts unchecked | holds as reported | fixed with SRL-CURSOR-1 | one more input to the cursor's seal binds it to its list |
| [SR-323](../../security-review/sweep-11-unvalidated-value-into-postgres.md#sr-323) | A Bastion's served rows and status texts go to jsonb with U+0000 kept, and the refused batch is sent again | holds as reported | fixed by SRI-BODYTEXT-1 | the same check refuses the batch once, with an answer the Bastion takes as final |
| [SR-324](../../security-review/sweep-11-unvalidated-value-into-postgres.md#sr-324) | A sign-in and a CI token exchange store the User-Agent with bytes that are no UTF-8 | holds differently | fixed by SRI-AUTH-2 | the writer cleans, the project's decided rule |
| [SR-325](../../security-review/sweep-12-caller-number-unchecked.md#sr-325) | A CI issuer's maxTtlSeconds is multiplied into a duration before its bounds are compared | holds as reported | fixed by SRI-AUTH-2 | the number is compared before it is multiplied |
| [SR-327](../../security-review/sweep-13-missing-recent-auth-on-sensitive-write.md#sr-327) | Emptying every trash can for good needs no recent sign-in, deleting one repository does | holds as reported | fixed with SRL-RECENTSET-1 | what takes away the whole installation's undo needs a recent sign-in, on a page that package changes |

## Packages

### SRI-IDEMPOTENCY-1: A request repeated under the same Idempotency-Key with a changed query or precondition is refused instead of answered with the first request's outcome, and a token that may not manage a package's owners is refused also when it repeats a known key

- **State:** landed on 2026-12-25 (Q-API-1240, H-5052).
- **Findings:** SR-259
- **Size:** S (half a day)
- **What is built:** Under one key, the same request is the same method, route, query, `If-Match` and body; anything else is 422
  `idempotency_key_reused`. The key belongs to the principal, not to the credential.
  1. The request hash of `Do` covers the canonical query (the order of parameters does not matter), the trimmed `If-Match` value
     and the canonical body, separated so that no two different requests hash alike. It is one pure function. No schema change.
     Every query parameter counts, not only the declared ones.
  2. The 422 text and its entry in the code catalogue name "method, route, query, precondition or body".
  3. Adding a package owner is decided before the key: a read-only method beside `AddOwnerTx` runs before `idem.Do`, and its
     refusal is answered directly and never stored. `AddOwnerTx` keeps its check under the lock and stays the authority. The
     cost is one more read per added owner.
  4. Not built: the token or session in the comparison. R-API-014 scopes the key to the principal, and a retry after a new
     sign-in or a rotated token must replay.
  5. The rule "an operation decides the caller's access before `Do`" is written down. What it does not reach becomes a gap (see
     Docs).
  6. Two comments in the web dialogs say what a resend under the old key now answers. No screen changes.
- **Where:** `internal/api/v1/idempotency.go`, `internal/api/v1/ownership_api.go`, `internal/authz/ownership.go`,
  `internal/errs/codes.go`; the descriptions in `api/openapi.yaml` with the generated copies; comments in
  `web/src/app/features/repositories/shadowing-dialog.ts` and `terms-dialog.ts`.
- **Tests:**
  - Unit, `internal/api/v1`: a table over the hash function. Another query or another `If-Match` differs, the same query in
    another order is equal, a query and a precondition with the same text differ. Bytes, microseconds.
  - Integration, area authz, inside `TestR_AUTHZ_019_ANarrowedTokenChangesOwnersOnlyWhereItsScopeListsManage`: a token with
    manage adds an owner under a key; a narrowed token of the same person repeats key and body and gets 403 without a replay.
    Two or three requests, under 0.5 s.
  - Integration, area api: `repository_delete_shadowing_test.go` expects the 422 for a confirmation sent under the refused key.
    No new request.
- **Gate:** api, authz, upstream, ci, transfer, projects, repository, tfprovider
- **Docs:** `docs/spec/api-and-ui.md` R-API-014 with a new decision block; `docs/spec/repositories-and-proxy.md` where it
  describes the confirmation; `docs/developer/http-api.md` ("Idempotency in detail"); `docs/security/api-edge.md` ("Stored
  outcomes", and a new gap: an answer shaped by the first credential, or a decision a service takes inside the transaction, is
  not repeated for a replay); the generated error-code page.
- **Depends on / collides with:** `internal/authz/ownership.go` is changed by SRL-OWNERORACLE-1, SRL-AUTOCLAIM-1 and
  SRL-ANSSIG-1: it lands after whichever is in work first, or rebases. `internal/api/v1/ownership_api.go` is shared with
  SRI-OWNERS-1.
- **What a user or administrator notices:** The same key with a changed query or `If-Match` answers 422. Adding an owner with a
  token that may not answers 403 also under a known key. The UI and the Terraform provider already take a new key in these
  cases.
- **Why:** The risk is close to nil (same principal, must know the key), but the wrong answers are real: a 201 for a CI mapping
  that was never created in the asked tier, or a stale 409 or 412. Read differently from the report: `If-Match` has the same
  defect as the query, and binding the key to the credential would break the retry the key exists for.

### SRI-COMPRESS-1: A JSON file downloaded in the web interface arrives exactly as stored, with its size, and a token split across two parts of a compressed answer is now caught

- **State:** landed on 2026-12-25 (Q-API-1160).
- **Findings:** SR-260
- **Size:** S (half a day)
- **What is built:** Compression touches only the management API's own JSON answers. The check of an answer's bytes for a Quader
  token sees every token, also one cut across two writes.
  1. `AnswerStage` passes by the compression for an operation that answers a secret, one marked `x-quader-duration: transfer`,
     and every request of the content routes. These answers leave as written: no gzip, no `Vary`, `Content-Length` kept. The
     content routes are named besides the mark because the HEAD of a file has no mark and must keep its time bound.
  2. `compressWriter` keeps the end of what it compressed, one byte less than the longest secret, and checks it together with
     the start of the next write. A match ends the answer as today. The HTTP layer learns only a length, nothing about tokens.
  3. Not built: compression of large JSON files on the content route. The specification never promised it.
- **Where:** `internal/httpserver/compress.go`, `internal/api/v1/answer_marks.go` and their tests.
- **Tests:** Unit only.
  - `internal/httpserver`: a marker secret cut over two and over three writes ends the answer and is reported once; filler in
    many writes decompresses to the same bytes. About 2 KiB, microseconds.
  - `internal/api/v1`: a 2 KiB JSON file that holds a token in its second piece leaves the content route complete, with its
    length and without `Content-Encoding` and `Vary`; the HEAD carries no `Vary` either. Milliseconds.
- **Gate:** files, api, roles, transfer, conventions
- **Docs:** `docs/spec/api-and-ui.md` R-API-017 and Q-API-560; `docs/security/api-edge.md` ("Compressed answers");
  `docs/developer/http-api.md` where it describes the answer stage.
- **Depends on / collides with:** None in code. It shares two documentation pages with SRI-IDEMPOTENCY-1, in other sections.
- **What a user or administrator notices:** The browser knows the size of a JSON file it downloads, and a file that contains a
  Quader token downloads instead of breaking.
- **Why:** Read differently from the report: the flaw is not dormant. The UI's own file download runs through the compression
  today, against R-API-017. The exemption removes the live effect; the check across writes, about fifteen lines, keeps the
  backstop true for a later handler.

### SRI-AUTH-1: Sign-in and the token settings refuse four inputs they used to accept: a sign-in answer that names a claim twice, a return address that leaves the web interface, an Ollama key's request on an installation without a configured address, and a token lifetime too large to store

- **State:** landed on 2026-12-24 (Q-AUTH-810 to Q-AUTH-813).
- **Findings:** SR-261, SR-262, SR-263, SR-264
- **Size:** S (half a day)
- **What is built:**
  1. SR-261: one reader for signed claims. The payload of an ID token and the userinfo answer are read by `jws.DecodeObject`:
     one JSON object, each member named once at any depth, valid UTF-8, nothing after it. The reasons stay `id_token_invalid`
     and `userinfo_failed`; the cause goes to the log.
  2. SR-262: a signed token request is verified only against an address of the configuration. The authentication stage gets an
     option that answers the configured origin; `signedURL` never reads the request's host. Without a configured address the
     answer is 401 before any key lookup, and it names `server.base_url`. The refusal is not counted as a failed credential,
     because none was checked.
  3. SR-263: the return address after sign-in stays under `/ui/`. `SafeReturnTo` answers `/ui/` when a segment before the first
     `?`, the fragment included, is a dot segment in plain or percent-encoded spelling. Nothing else is decoded, so an encoded
     slash in a scoped package name stays admitted. One rule for every place of the segment.
  4. SR-264: seconds are cut to the allowed range before they become a duration, in the handler and in the check of a rotation's
     overlap; the existing validation then refuses the value with its bounds. The API description states minimum 60 and
     maximum 3153600000.
- **Where:** `internal/auth/oidc/idtoken.go`, `internal/auth/oidc/service.go`, `internal/auth/stage.go`,
  `internal/app/wire_identity.go`, `internal/api/v1/authsettings_api.go`, `internal/auth/token/rotate.go`, `api/openapi.yaml`
  with the generated copies.
- **Tests:** All unit, bytes, micro- to milliseconds. No CI leg gains measurable time.
  - `internal/auth/oidc`: a member named twice, at the top or nested, and data after the object are refused; a long number stays
    exact. Rows of `TestR_AUTH_005_SafeReturnTo` for dot segments in each spelling and in the fragment, and for the addresses
    that must be kept.
  - `internal/auth`: a correctly signed request on a stage without a configured origin gets 401, no key is looked up and no
    failure is counted; the existing cases pass on the new option.
  - `internal/app`: the wiring answers an origin only when the base URL comes from the configuration.
  - `internal/api/v1` and `internal/auth/token`: a number of seconds whose product would wrap is refused with the bounds at the
    field, also for the overlap.
- **Gate:** login, identity, ci, ollamalocal, ollamavirtual, bastion, api, conventions
- **Docs:** `docs/spec/identity-and-authentication.md` R-AUTH-005, R-AUTH-006 and R-AUTH-050;
  `docs/spec/operations-and-observability.md` R-OPS-005 (without `server.base_url` an Ollama key does not sign in);
  `docs/security/login-and-sessions.md`; `docs/security/tokens-and-credentials.md`; the manual only where it describes this
  behaviour.
- **Depends on / collides with:** `api/openapi.yaml` is shared with most packages: the later landing regenerates. The same rule
  as point 4 for a CI issuer is SRI-AUTH-2, in another file.
- **What a user or administrator notices:** A sign-in fails when the identity provider names a claim twice. A sign-in link whose
  return address holds a dot segment ends at the start page. Without `server.base_url`, which only a development instance lacks,
  an Ollama key's request answers 401 and names the setting. An absurd token lifetime is refused with 422 and the allowed range.
- **Why:** Each is one check at the one place every caller passes, with an existing refusal. SR-263 is read differently from the
  report: the fragment is part of what is sent, and the report's fix would refuse addresses with an encoded slash.

### SRI-AUTHZ-1: Three defaults of the permission check and of a virtual repository's routing now refuse where they used to admit in a state that should never occur; nobody notices a change today

- **State:** landed on 2026-12-25 (Q-AUTHZ-541, Q-REPO-811).
- **Findings:** SR-266, SR-267
- **Size:** S (half a day)
- **What is built:**
  1. SR-266: a CI subject without its bundle is not internal. The grant path already holds nothing for such a subject.
  2. SR-266: a repository whose stored document does not parse is disabled and hidden in the authorization index, the state the
     repository layer gives the same row.
  3. SR-267: `routeOf` uses the folded name for the include and exclude patterns too, so the whole function decides on one
     spelling whatever its caller passed. No check in the format kit: SRL-PATTERNFOLD-1 owns that one.
  4. Test fixtures that build a CI subject without a bundle and expect it to read internal repositories get a bundle. A test
     that asserts the open default asserts the closed one afterwards.
- **Where:** `internal/authz/visibility.go`, `internal/authz/index.go`, `internal/repository/routing.go`; tests and fixtures in
  `internal/authz`, `internal/virtual` and `internal/repository`.
- **Tests:** All unit, no payload, micro- to milliseconds.
  - `internal/authz`: a CI subject with no bundle is not internal; a repository with an unreadable document is refused as
    disabled, and a refused read answers as a missing repository does.
  - `internal/repository`: an exclude pattern of a virtual repository and of a member holds for a name in another spelling.
- **Gate:** authz, ci, virtual, repository, npm
- **Docs:** `docs/spec/authorization.md` R-AUTHZ-030 and the sentence on an unreadable repository document;
  `docs/security/visibility.md` or `docs/security/permissions.md` where they describe the index;
  `docs/spec/repositories-and-proxy.md` R-REPO-005 only if it says on which spelling a pattern is matched.
- **Depends on / collides with:** Not side by side with SRL-OWNERORACLE-1 if that package touches the fixtures of
  `internal/authz`. No order otherwise.
- **What a user or administrator notices:** None.
- **Why:** Three lines make the decision point fail closed on its own. SR-266 is read differently from the report: a repository
  with an unreadable document is not served, because the repository layer disables it; only the index's own flag was open.

### SRI-CURATION-1: When a remote's delivery rules cannot be read for a moment, the download queue, the catalogue and a sync wait and retry instead of treating every version as allowed

- **State:** landed on 2026-12-25 (Q-CUR-110 amended).
- **Findings:** SR-268
- **Size:** M (up to a day)
- **What is built:**
  1. The port answers the failure: `remotecuration.Decider` becomes one method, `Rules(ctx, repoID) (Rules, error)`; `Rules`
     decides on a version or a package.
  2. The decider over the snapshot returns the reader's error. A repository that is gone, one that is no remote and a decider
     without a reader keep "everything delivered": nothing of a missing repository is fetched, and a job's step for it must not
     retry for ever.
  3. The API asks once, where the request loads its repository, and passes the rules on. A failed lookup is the request's 503
     with its retry hint.
  4. A sync's step asks once before its loop and returns the error, so the step is retried and nothing is queued.
  5. The list of withheld versions asks once per repository and returns the error.
  6. Q-CUR-110, a decision of the development agent, is amended: one lookup per request or step in place of one per version.
- **Where:** `internal/remotecuration/contracts.go`, `internal/remotecuration/queue/sync.go`,
  `internal/remotecuration/requests/list.go`, `internal/repository/delivery.go`, `internal/api/v1/remote_downloads_api.go`,
  `download_syncs_api.go`, `upstream_catalogue_api.go`; the tests' fakes; the wiring in `internal/app` where a type changes.
- **Tests:** All unit, no payload, milliseconds.
  - `internal/repository`: a reader's failure is returned, a missing repository delivers everything, a block rule refuses its
    version.
  - `internal/remotecuration/queue`: a step whose rules cannot be read returns the error and queues no row.
  - `internal/api/v1`: with rules that cannot be read, a start by a person with only the populate right answers 503 and starts
    nothing; the catalogue's lookup answers 503.
  - The error path of the withheld list has no test of its own: the compiler enforces that the error is handled.
- **Gate:** repository, mirror, npm, ociremote, querybudget, api
- **Docs:** `docs/spec/remote-curation.md` (Q-CUR-110, and who may start a download); `docs/developer/remote-curation.md` (the
  port); `docs/security/remote-curation.md` (what is answered when the snapshot cannot be read).
- **Depends on / collides with:** After SRL-UPSTREAMADDR-1 (`internal/api/v1/remote_downloads_api.go`). Not side by side with
  SRL-CURSOR-1. SRF-REQNAME-1, SRF-PUBCANON-1 and SRF-MATCHCANON-1 touch neighbouring functions: the later landing rebases.
- **What a user or administrator notices:** While the configuration snapshot cannot be read, the download queue, the sync
  preview and the upstream catalogue answer 503 with a retry hint instead of calling every version delivered.
- **Why:** It gives neither a wrong yes nor a wrong no. Answering "not delivered" on a failure was rejected: a sync's step would
  plan nothing and end as if it had succeeded. Read differently from the report: a sync stores no blocked version, because the
  fill decides again; a download a person starts would have been fetched and stored for examination, though not served.

### SRI-OUTBOUND-1: A remote's client certificate is no longer offered to an https outbound proxy, the proxy's own address is no longer reachable as a target of a remote without private addresses, and the address policy refuses 6to4, Teredo, IPv4-translated and unlisted local-use NAT64 addresses

- **State:** landed on 2026-12-25 (Q-REPO-2270, Q-REPO-10 amended).
- **Findings:** SR-274, SR-275, SR-276
- **Size:** M (up to a day)
- **What is built:**
  1. A route record. Each round trip carries a fresh record in its context, each redirect hop its own. `checkedProxy` writes
     into it the proxy this attempt takes, or clears it for a direct request. A request that gets a proxy and has no record is
     refused with an internal error.
  2. SR-276: the exemption from the private-address refusal follows the role of the connection. The dialer without that check is
     taken only for the address of the record's proxy; the address policy applies to it as before. The set of proxy addresses
     that only grew is removed. Not a refusal of bypass patterns: that would refuse a common setting.
  3. SR-275: Quader makes the TLS connection to an https proxy itself, with the usual roots and minimum version, the proxy's
     host as server name, no client certificate and the client's handshake timeout. Only a handshake with a target reaches the
     certificate getters. A connection test shows the proxy's handshake as today. Not a per-request flag: two dials of one
     request would race on it.
  4. SR-274: three ranges join the default of `proxy.outbound.address_policy.deny_cidrs`: `2002::/16`, `2001::/32` and
     `::ffff:0:0:0/96`.
  5. SR-274: an address in `64:ff9b:1::/48` that no prefix of `nat64_prefixes` holds is refused, and the text names that
     setting. `allow_cidrs` lifts it as every range. It is a fixed rule and no deny entry, because a deny entry would also
     refuse a prefix the operator listed.
- **Where:** `internal/outbound/roundtripper.go`, `factory.go`, `proxies.go`, `policy.go`, `certificates.go` (comments only),
  `internal/config/outbound.go` with the generated schema and configuration reference.
- **Tests:** All unit, bytes, together well under one second.
  - `TestEgressPolicy`: an address of each of the four forms is refused, the neighbouring public ranges pass, a listed prefix is
    judged by its embedded address, and `allow_cidrs` lifts the rule. Microseconds.
  - A proxied request of a client without private addresses passes; after it a direct request to the proxy's own address is
    refused and the listener sees no further connection; a proxy of the environment on a private address is dialled.
    Milliseconds.
  - A TLS proxy and a TLS upstream that both ask for a certificate: the proxy records none, the upstream records one. Tens of
    milliseconds. The first test of an https proxy in this package.
  - A connection test through an https proxy still shows the TLS stage; a proxy that never answers the handshake fails within
    the timeout, about 100 ms.
- **Gate:** conventions, proxy, upstream, repository, genericremote, ociremote
- **Docs:** `docs/spec/repositories-and-proxy.md` R-REPO-034, R-REPO-037, R-REPO-038 and Q-REPO-10, with a decision block for
  the proxy leg that names the owner's Q-REPO-593; `docs/security/egress.md` (the default ranges, the checks, what a proxy
  receives, H-78 with one sentence on a local-use prefix shorter than /96); `docs/developer/observability.md`; the generated
  configuration reference and `docs/manual/administer/outbound-proxies.md` if it lists the ranges.
- **Depends on / collides with:** Not side by side with SRL-CONNTEST-1 (`roundtripper.go`, `conntest.go`). SRL-SSH-1 receives
  the dial function: the later landing runs the other's tests. SRL-CREDHOST-1 and SRL-SECRETREF-1 share documentation pages
  only.
- **What a user or administrator notices:** An https proxy that insists on a client certificate refuses the connection, and the
  connection test shows that as the proxy's failure. A generic remote without private addresses can no longer be pointed at the
  proxy's own address; a proxy from the environment on a private address now works for it. An upstream that resolves only to one
  of the refused forms answers `egress_denied`. On a cluster that translates through a prefix inside `64:ff9b:1::/48`, upstreams
  are refused until that prefix stands in `nat64_prefixes`. An installation that sets `deny_cidrs` itself keeps its list.
- **Why:** SR-275 restores the owner's rule that the client presents its certificate to no other host, by structure and not by a
  flag. Of the four address forms, the local-use one is the most likely to be in real use, so it is closed in code and not left
  as a gap.

### SRI-HFCOMMIT-1: A Hugging Face upload of a file at a path your permission excludes is refused, before the file is sent

- **State:** landed on 2026-12-25 (Q-HF-732, H-5061).
- **Findings:** SR-272
- **Size:** S (half a day)
- **What is built:**
  1. A commit needs deploy on the model, as today, and on the stored path of every file its operations add, replace or remove.
     Files carried over unchanged are not asked: the commit does not change them, and asking would refuse a README fix on a
     model that holds an excluded file.
  2. The commit decides these paths in batches before anything is spooled or stored. The first one not held answers the usual
     403 with its audit event. The decision is repeated when the commit is built again.
  3. The action is deploy for a removed path as well: the earlier commit keeps the file, so nothing stored is removed.
  4. The preupload request asks the same early, so a client is refused before it uploads. The commit is the decision that
     counts.
  5. Not built: a filter of the file listing. By the owner's Q-AUTHZ-255 a document lists everything of a package to who may
     read the package.
- **Where:** `internal/formats/huggingface/commit.go`, `internal/formats/huggingface/preupload.go` and their tests.
- **Tests:** All unit, `internal/formats/huggingface` on the kit's host, files of a few bytes, milliseconds: a commit that adds,
  deletes or uploads by LFS an excluded file answers 403 and leaves the branch unchanged, also through its folder; a commit that
  changes only the README passes and records no decision for the excluded file; preupload answers 403 for an excluded path and
  200 without one.
- **Gate:** huggingfacelocal, huggingfacevirtual, conventions
- **Docs:** `docs/spec/formats/huggingface.md` R-HF-024 and R-HF-025 with a decision block; `docs/spec/authorization.md`
  (Q-AUTHZ-256 names the format); `docs/security/huggingface.md` with a new gap: a path pattern the save takes refuses a file's
  download and upload, while the listing still names the file with its size and hash; the developer page; one sentence in the
  manual where path patterns are explained.
- **Depends on / collides with:** After SRL-HFBOUNDS-1 (`commit.go`), or built by the same builder; never side by side.
- **What a user or administrator notices:** An upload of a file at an excluded path ends with 403, at the preupload or at the
  commit. Without a path pattern in a grant nothing changes.
- **Why:** Q-AUTHZ-256 already says that a write is decided on every file it writes or removes; this format came later and did
  not follow it. Read differently from the report: the listing half is the owner's rule and no flaw.

### SRI-BLOBWRITE-1: A large or encrypted upload whose temporary copy on the server was damaged before it reached the object store now fails and can be repeated, instead of being stored as a verified file

- **State:** landed on 2026-12-25 (Q-STOR-1380).
- **Findings:** SR-279
- **Size:** S (half a day)
- **What is built:** A copy written from the spool with a payload checksum is completed only when the plaintext read in the
  checksum pass hashes to the upload's SHA-256.
  1. In a multipart write, the first pass of each part runs in part order and feeds the part's checksum and one SHA-256 over the
     whole content from the same read. The sends stay parallel.
  2. An encrypted write, multipart or single, hashes the plaintext as the encryption reads it. A pass that hashed other than
     exactly the expected bytes, or out of order, fails the write.
  3. The sum is compared before the last part, or the single request, is sent. A difference is an error of its own, and the open
     upload is aborted.
  4. The error is fatal for the request: no other connection is tried, because each would read the same spool. It does not count
     against a connection's circuit. The answer is the 500 a failing spool gives today, and one log line names the cause.
  5. With `payload_checksum: none` nothing changes: there is no first pass, and the copy is not marked verified.
  6. No setting, no metric, no further read of the spool. The cost is one more SHA-256 per byte of such a write. The builder
     measures it once and writes the number into the specification.
- **Where:** `internal/blob/transfer.go`, `internal/blob/sealedwrite.go`, `internal/blob/errors.go` or `sealedwrite.go` for the
  error.
- **Tests:** All unit, `internal/blob` with the in-memory store. One byte of the spool file changes between ingest and commit:
  the commit fails, no object, no open upload and no row remain. Plain multipart with about 10 KiB, encrypted single with 2 KiB,
  encrypted multipart with about 130 KiB; milliseconds each. The existing cases show that the reordered loop writes the same
  objects.
- **Gate:** blob, uploads, storageverify, conventions
- **Docs:** `docs/spec/storage.md` R-STOR-006, R-STOR-080 and, if its wording needs it, R-STOR-052;
  `docs/security/object-store-connections.md`; `docs/developer/blob-store.md`; `docs/developer/stored-content-encryption.md`.
- **Depends on / collides with:** Not side by side with SRL-STORE-1 (the same documentation pages; other code). SRL-CURSOR-1
  shares `docs/spec/storage.md`.
- **What a user or administrator notices:** Nothing in normal operation. When the scratch volume returns other bytes than were
  uploaded, the upload fails and can be repeated.
- **Why:** Every sibling writer has this comparison, and the two without it write the largest files and every encrypted one.
  Without it the damage is found by the scrub, when the client that could upload again is gone.

### SRI-GOSUMDB-1: A Go remote stores a module only when the checksum database's answer carries both signatures of sum.golang.org, the post-quantum one included

- **State:** landed on 2026-12-25 (Q-GO-860; H-3387 ended).
- **Findings:** SR-282
- **Size:** S (half a day)
- **What is built:**
  1. A record of a checksum database named by a known name is taken only when the tree note of its lookup answer carries a valid
     signature of every key the go command carries for that name. For `sum.golang.org` these are an ML-DSA-44 and an Ed25519
     key.
  2. The check stands where a lookup answer is read, before the client library sees it, because every tree head comes out of
     such an answer. A missing or wrong signature is 502 `upstream_integrity_mismatch`; no record and no head is stored.
  3. A database named by an explicit key is checked with that key alone, as the go command does.
  4. The oldest key stays the client's key and the key of the stored rows, so nothing stored is renamed. No migration.
  5. No fallback to Ed25519 alone for a build without ML-DSA; Quader has no such build. Not one client per key: the same
     guarantee for a second head row and a second proof.
  6. The relay of a checksum database (R-GO-014) is unchanged: it passes bytes on and the client verifies them.
  7. H-3387 is removed wherever it is named, and the rows that name an older version of the module are corrected.
- **Where:** `internal/formats/go/settings.go`, `internal/formats/go/sumdb.go` and their tests.
- **Tests:** Unit, `internal/formats/go`, with the in-memory log, a few KB, milliseconds: a note with both signatures is
  verified and kept; one without the ML-DSA line, or with one of another key, is refused and nothing is stored; every shipped
  key parses and carries the database's name.
- **Gate:** goremote, govirtual
- **Docs:** `docs/spec/formats/go.md` R-GO-012 and the verified rows; `docs/developer/go.md`;
  `docs/security/remote-repositories.md` if it names the check; the row of H-3387 in `docs/projektplan/plans/gaps-triage/G5.md`.
- **Depends on / collides with:** None. The sentence on the hybrid key exchange of TLS is SRL-CRYPTODOC-1's.
- **What a user or administrator notices:** None in normal use.
- **Why:** The gap's own closing condition is met: the linked module reads the key. Read differently from the report: signed
  backups already use a post-quantum signature, and the live answer carries both lines.

### SRI-SIGREAD-1: A signature is called valid only when Quader read it whole: an OpenPGP signature with a binding condition Quader does not know, a chart provenance that is not one clean signed message, and a NuGet signature whose declared content type does not match are no longer valid

- **State:** landed on 2026-12-25 (Q-SIG-1250 to Q-SIG-1252).
- **Findings:** SR-283, SR-284, SR-285
- **Size:** S (half a day)
- **What is built:**
  1. SR-283: an OpenPGP signature packet that carries a notation marked critical is not read, because Quader knows no notation.
     The error names the notation, quoted and cut. Alone it is "no signature Quader reads"; beside others it is skipped and the
     others count. The artifact check answers unsupported, `version_unsupported`, with the reason. No new reason code, and not
     "invalid": nothing was altered.
  2. SR-285: the signed text of an inline signature is the message the object itself is. Anything else is malformed,
     `content_unreadable`. The second, lenient read of the blob is deleted.
  3. SR-284: the content type of a NuGet signature's signed data must be the one the format uses, otherwise malformed, and the
     primary signer's content-type attribute must equal it, otherwise invalid.
  4. SR-284: a timestamp token's content-type attribute, when present, must name a timestamp. Its presence is not newly
     required, because no survey of authorities was made.
  5. SR-284: a countersignature's content-type attribute is not judged. nuget.org's repository countersignature carries one
     although the standard has none there, so a rule would refuse every package of nuget.org. The specification records the
     fact.
  6. Not covered: critical notations on a key's own binding signatures.
- **Where:** `internal/openpgp/packets.go`, `internal/signatures/scheme/openpgp/content.go`,
  `internal/signatures/scheme/nugetcms/cms.go`, `nugetcms.go`, `timestamp.go`.
- **Tests:** All unit, milliseconds, about 1 KB to a few KB.
  - `internal/openpgp`: a signature with a critical notation does not verify and the error names it; the same notation not
    critical verifies; a second plain signature beside the critical one verifies.
  - `internal/signatures/scheme/openpgp`: the artifact check answers unsupported for it; in
    `TestR_OCI_060_AChartsProvenanceIsHeldToItsChartLayer` a provenance that is not one clean signed message is malformed, the
    untouched one stays valid.
  - `internal/signatures/scheme/nugetcms`: another content type is malformed, two that differ are invalid, a timestamp that
    names another type is `timestamp_invalid`. The committed real signatures keep their verdicts.
- **Gate:** signatures, nuget, oci, ociremote, helmlocal, debremote, rpmremote, terraformremote
- **Docs:** `docs/spec/signatures.md` (the unsupported row, R-SIG-006, Q-SIG-116, Q-SIG-470); `docs/spec/formats/debian.md`
  R-DEB-020 and Q-DEB-35; `docs/spec/formats/oci.md` R-OCI-060; `docs/security/artifact-signatures.md`;
  `docs/developer/signatures.md`.
- **Depends on / collides with:** Not side by side with SRL-PGP-1 (the same package and the same paragraphs). SRF-GEMSHA1-1 and
  SRF-SCHEMEWORDS-1 change the same rows of `docs/spec/signatures.md`: the later landing rebases.
- **What a user or administrator notices:** An artifact signed only with a critical notation shows "not supported" with the
  reason, and a remote's metadata signed only that way is refused. A chart whose provenance is not one clean signed message
  shows an unreadable signature and no longer passes a signature gate. Signatures of gpg, helm, dotnet, NuGet and nuget.org as
  they sign today keep their verdict.
- **Why:** One rule at the one reader every path shares. SR-285 is read differently from the report: the lenient read is reached
  through the object's own content, and only by files that must be refused, so removing it is less code than a further test.

### SRI-JWK-1: A login provider's or CI issuer's RSA key above 8192 bits is ignored and named in the key status, so it can no longer cost CPU at every login or token exchange

- **State:** landed on 2026-12-25 (Q-CI-770).
- **Findings:** SR-286
- **Size:** S (half a day)
- **What is built:**
  1. An RSA key of a JWK Set has 2048 to 8192 bits, the bound of every other RSA reader in Quader. It is checked when the set is
     read and again when a key is used.
  2. A larger key is ignored with a reason of its own, `rsa_key_too_large`; "too small" would mislead in the key status. The UI
     shows the code as it is, so no text changes.
  3. A key with an even exponent or modulus is `invalid_key_material`: it can never verify, so the status should not list it as
     usable.
  4. No setting and no migration: a stored key set is judged again when it is read.
- **Where:** `internal/auth/jws/verify.go`, `internal/auth/jws/jwk.go`, `internal/auth/jws/jws_test.go`.
- **Tests:** Unit, entries in the existing table of ignored keys, about 3 KB, microseconds, no key generated: 8200 bits is
  ignored with the new reason, 8192 bits is usable, an even exponent is invalid.
- **Gate:** ci, login
- **Docs:** `docs/spec/ci-federation.md` R-CI-003; `docs/spec/identity-and-authentication.md` where it states the 2048-bit rule;
  `docs/security/ci-federation.md`; `docs/security/login-and-sessions.md`; `docs/developer/ci-federation.md`.
- **Depends on / collides with:** None.
- **What a user or administrator notices:** The key status of a CI issuer lists such a key as ignored. A login or exchange
  signed with it fails as for an unknown key. No provider known to publish keys above 4096 bits; not surveyed.
- **Why:** Three lines close the one RSA reader without a maximum.

### SRI-BASTIONINTAKE-1: A made-up feed position or block reason sent with a Bastion's token is refused as invalid instead of failing in the database or being stored

- **State:** landed on 2026-12-25 (Q-BAS-850, Q-BAS-851).
- **Findings:** SR-287, SR-288, SR-289
- **Size:** S (half a day)
- **What is built:** What the holder of a Bastion's token sends is held to the form its writer produces before it reaches the
  database or a screen.
  1. SR-288: an entry cursor's ID must be the canonical lowercase UUID, and a cursor's time must lie in the years 1 to 9999.
     Anything else is the existing 400 `invalid_cursor`. The check stands on the main installation, not in the shared interface:
     the cursor is opaque to the Bastion, and the UUID form belongs to the main installation's table.
  2. SR-289: a block's reason must be `refusals`, `failed_auth` or `refused_requests`; otherwise the batch is answered 422, as
     for every broken bound. The list is unexported, so the interface version stays. The screen's fallback stays.
  3. SR-287: a xorb number is digits only. No second bound: a negative number can no longer exist.
- **Where:** `internal/bastionmain/feed.go`, `internal/bastion/iface/usage.go`, `internal/bastion/engine/xet.go`, a test in
  `internal/bastion/guard`, `test/integration/bastioniface/feed_test.go`.
- **Tests:** Unit, bytes, microseconds: a table each for the cursor, the reasons and the xorb number; a status with each reason
  constant of the Bastion's own code validates, so the two lists cannot drift. Integration, area bastioniface: two more strings
  in the loop of `TestR_BAS_015_TheFeedNamesIDsOnlyAndAMalformedCursorIsRefused`, two requests, milliseconds; this tier shows
  that the database is not reached.
- **Gate:** bastioniface, bastionreg, bastion
- **Docs:** `docs/spec/bastion.md` R-BAS-015 with a decision block, and the closed list of reasons; `docs/security/bastion.md`
  (what a Bastion reports, H-2282); `docs/developer/bastion.md`.
- **Depends on / collides with:** SRI-BODYTEXT-1 closes SR-323 without changing `usage.go`, so either order. The file lists of
  SRL-BASTIONREG-1 and SRF-BASTIONCOUNT-1 are compared when they start.
- **What a user or administrator notices:** Nothing with a genuine Bastion. A made-up cursor gets 400 and no error line in the
  log.
- **Why:** The specification already promises the 400 and calls the list of reasons closed. SR-287 is not reachable, because the
  main installation's route takes digits only; the three lines end a silent dependency on that route.

### SRI-SCRUBJSON-1: A secret in a stored error text is hidden in audit details and backup run records wherever the log would hide it, also behind '&' or ';' and in escaped form

- **State:** landed on 2026-12-24 (Q-OPS-551).
- **Findings:** SR-290
- **Size:** S (half a day)
- **What is built:**
  1. Every string value of a stored JSON record passes the scrubber; no second list decides whether it runs. The list of trigger
     substrings is removed.
  2. A document in which nothing changed is stored byte for byte as it came; a changed one is encoded again, as today.
  3. A document that is no JSON is an error whether or not it held a trigger. Both callers hand valid JSON; the builder confirms
     it per call site.
  4. Not a longer trigger list: a producer may escape any character, so a test on raw bytes cannot mirror the scrubber.
  5. The builder measures the cost once, on a download event's details and on a 64 KiB document. A measurement, not a test.
- **Where:** `internal/observability/redact_json.go` and its test.
- **Tests:** Unit, more cases in `TestR_OPS_013_ScrubJSONScrubsEveryStringValue`: values behind each separator and in escaped
  form are hidden, a document without a secret comes back unchanged, a broken document is an error. Bytes, microseconds.
- **Gate:** audit, backup
- **Docs:** `docs/spec/operations-and-observability.md` R-OPS-013 rule 9; `docs/security/audit.md` H-121, which also names what
  the scrubber still does not recognise: the first parameter of a form body quoted in a text; `docs/developer/observability.md`;
  `docs/developer/audit.md`.
- **Depends on / collides with:** None. SRL-LOG-1 and SRL-CONNTEST-1 change or use other files of the same package.
- **What a user or administrator notices:** Such a value reads `[REDACTED]` in an audit event's details and in a backup run's
  error.
- **Why:** The finding exists because a second list has to mirror the scrubber's rules. The report's fix, a longer list, would
  not cover escaped text. No producer that stores such a text was found.

### SRI-OSVLIMIT-1: An advisory whose affected range names several upper limits, or '*' as a limit, now matches every version it covers

- **State:** landed on 2026-12-25 (Q-VULN-500).
- **Findings:** SR-293
- **Size:** S (half a day)
- **What is built:** By the OSV schema a version is inside a range when it is below any limit, and `*` is infinity.
  1. The rule holds once, where a record is read: a limit of `*` drops every limit of the range; otherwise only the highest one
     stays. A stored range then holds at most one limit.
  2. A limit that does not parse leaves the range unevaluable, as today.
  3. Every adapter version is raised by one, as the matcher's own rule asks when the decoder changes what is stored.
  4. The matcher and the renderers of npm, Composer and NuGet are not changed: with one limit each is right.
- **Where:** `internal/vuln/osv/record.go`, `internal/vuln/match/adapter_version.go`, a comment in
  `internal/vuln/match/affects.go`.
- **Tests:** Unit, `internal/vuln/osv/osv_test.go`, a record read and then matched, hundreds of bytes, microseconds: two limits
  in either order, `*` as a limit with and without a lower bound, a limit that does not parse. No case per format.
- **Gate:** vulnsync, vulnfindings, vulnaudit
- **Docs:** `docs/spec/vulnerability-scanning.md` R-VULN-006 and R-VULN-009 with a decision block;
  `docs/developer/vulnerabilities.md`.
- **Depends on / collides with:** SRF-MATCHCANON-1 has landed; it raised the matcher's version and no adapter's.
- **What a user or administrator notices:** Such an advisory gives findings, blocks and client audit results for the versions
  between its limits. After the update each ecosystem's advisories are imported again in full once.
- **Why:** One rule at the one writer in place of five readers that must agree. Read differently from the report: the renderers
  stop at the first limit as well, and `*` made a range unevaluable. Whether a published advisory uses either form is not
  verified.

### SRI-AGENTTOOLS-1: The assistant reads an open form's values through the same filter as an API answer, so a secret in it can no longer make a request spin without end

- **State:** landed on 2026-12-25 (R-AGENT-005).
- **Findings:** SR-294
- **Size:** S (half a day)
- **What is built:**
  1. A member whose schema is a secret field is removed from what the model reads, in one walk over the value, wherever the
     schema places it: a property, a free key or a list element.
  2. The form's values end with the filter the read answers already pass. The loop that removed one secret at a time is deleted,
     with its helper.
  3. The search for a secret's place stays for the one sentence of a refused fill, where it is asked once.
  4. A list whose elements are secret fields is returned empty. None exists in the API today.
  5. No bounded loop: a bound that ends early would need a second rule for what happens to the form.
- **Where:** `internal/agent/tools/tools.go`, `internal/agent/tools/secret.go`, `internal/agent/tools/testdata/openapi.yaml`,
  `internal/agent/tools/tools_test.go`.
- **Tests:** Unit, beside `TestR_AGENT_005_TheViewStateKeepsOnlyWhatTheInputDescribesAtAnyDepth`: secrets under free keys, also
  keys with a slash, are gone and the call returns; a list of secrets comes back empty. About 200 bytes, under a millisecond.
- **Gate:** agent, conventions
- **Docs:** `docs/security/agent.md` (one filter for form values and read answers); `docs/developer/agent.md`.
- **Depends on / collides with:** None in code. SRL-AGENT-1, SRF-AGENTEVENT-1, SRF-AGENTTEST-1 and the rider SR-297 touch other
  paragraphs of `docs/security/agent.md`.
- **What a user or administrator notices:** None. The flaw is dormant: no schema of the API places a secret where the loop
  fails.
- **Why:** About 30 lines and the loop go away, and one filter is left for one rule.

### SRI-CIPIN-1: A CI mapping's pin on a repository, a branch, an environment or an identity is compared exactly: a condition with "Ignore case" no longer counts as a pin

- **State:** landed on 2026-12-25 (Q-CI-850).
- **Findings:** SR-295
- **Size:** S (half a day)
- **What is built:**
  1. A top-level equals or in condition with `ignoreCase` is no pin. One predicate serves the pin check, the equality check and
     the delegation check, so the save refuses it with the existing codes `pin_required`, `unpinned_write`,
     `unconfirmed_write_unpinned` and `outside_delegation`. The re-checks of stored mappings use the same functions.
  2. The modifier stays free on every other condition. No refusal at the condition itself: the grammar check knows no issuer's
     roles and would refuse harmless read-only mappings.
  3. The refusals' details say "without ignoreCase", with the generated error-code reference.
  4. The mapping editor follows the same rule. It shows one new sentence, English and German, only when "Ignore case" is ticked
     on a claim the rules pin: a pin is compared exactly, so this condition does not count as a pin. The existing pin sentences
     stay as they are.
  5. Stored mappings are not converted (stage rule).
- **Where:** `internal/ci/claims/condition.go`, `delegation.go`, `check.go`, `provisioning.go`, `internal/errs/codes.go`;
  `web/src/app/features/ci/ci-model.ts`, `mapping-editor.ts`, `mapping-editor.html`, the two locale files.
- **Tests:** All unit, conditions of about 100 bytes, under a second in the unit jobs.
  - `internal/ci/claims`: rows for the pin facts, the delegation, a public issuer's pin and a write pinned by its branch; the
    "requires true" fact is unchanged.
  - Web: the model's three functions skip such a condition and add an exact one beside it; the editor's existing case also
    expects the new sentence.
- **Gate:** ci, conventions; the generators; the web's unit tests and i18n check; renders of the mapping editor with the new
  sentence, looked at and not committed
- **Docs:** `docs/spec/ci-federation.md` R-CI-005, R-CI-010, R-CI-023, R-CI-032 and the paragraph of the modifier, with a
  decision block; `docs/security/ci-federation.md`; `docs/developer/ci-federation.md`; `docs/manual/use/ci-pipelines.md`; the
  generated error-code page.
- **Depends on / collides with:** After SRL-CITEMPLATE-1 and SRF-CIGRANT-1, not side by side (`internal/ci/claims/check.go`).
  The locale files are shared with every package that adds a sentence.
- **What a user or administrator notices:** Whoever ticks "Ignore case" on the condition that pins a mapping gets the existing
  pin refusal, and the editor says why beside the condition.
- **Why:** The owner's R-CI-032 says "the exact branch". Read differently from the report: the flaw also reaches the branch pin,
  where upper and lower case name different branches, so it deserves more than its rating. It still needs a mapping whose author
  ticked the modifier there.

### SRI-CIREPLAY-1: A CI system's ID token that was already exchanged stays refused when an administrator raises the issuer's clock skew

- **State:** landed on 2026-12-25 (Q-CI-250, H-5037).
- **Findings:** SR-296
- **Size:** S (half a day)
- **What is built:**
  1. The record of a used ID token outlives every moment the token can still be accepted. The clean-up deletes a row once the
     token's expiry, plus 300 s, the largest skew an issuer can have, plus the configured retention have passed.
  2. The statement loses its join on the issuers and compares with one point in time.
  3. One constant for the 300 s, shared with the validation of an issuer.
  4. No higher minimum of the setting and no new setting.
  5. An issuer deleted and created again: no code. R-CI-018 gets one sentence, and the specification a gap: such an issuer has
     forgotten which ID tokens it exchanged, so one already used can be exchanged once more until it expires. It takes a holder
     of `ci:write` who recreates the issuer and its mappings within minutes, and it gives nothing that holder could not grant.
- **Where:** `internal/meta/postgres/queries/ci_issuances.sql` with the generated code, `internal/ci/issuances.go`,
  `internal/ci/issuers_validate.go`, `internal/ci/services.go` (comment), `internal/config/ci.go` (doc text) with its schema,
  `deploy/helm/quader/values.yaml` (comment), `test/integration/ci/retention_test.go`.
- **Tests:** Integration, area ci, no new test: `TestR_CI_030_TheReplayCleanupDeletesWhatHasPassedInBatches` gains one row that
  is past the old bound and inside the new one, and it must stay. One row, no measurable time.
- **Gate:** ci, postgres, conventions; the generators
- **Docs:** `docs/spec/ci-federation.md` R-CI-018, R-CI-030, the new gap and a decision block; `docs/security/ci-federation.md`;
  `docs/developer/ci-federation.md`; `docs/developer/configuration.md`; the generated references.
- **Depends on / collides with:** Not side by side with SRI-AUTH-2 (`internal/ci/issuers_validate.go`, other functions or
  lines). Other sections of `docs/spec/ci-federation.md` are shared with SRL-CITEMPLATE-1 and SRI-CIPIN-1.
- **What a user or administrator notices:** None.
- **Why:** It closes the first case for every value of the setting with less SQL than today. Keying the records by the issuer's
  text would change the primary key, every exchange and the restore; refusing by the time of issue would fail the pipeline
  someone runs while setting an issuer up.

### SRI-SQLTEXT-1: The token suggestions for a project's download limits compare the project key literally, and a package name with a control character is refused wherever a package is stored

- **State:** landed on 2026-12-25 (Q-HA-1100, Q-HA-1101).
- **Findings:** SR-298, SR-300
- **Size:** S (half a day)
- **What is built:**
  1. SR-298: the statement compares with `starts_with` and uses no pattern, so it is safe whatever a project key may hold later.
  2. SR-298: a source rule in `internal/archtest` refuses a LIKE whose pattern is concatenated in the statement, in the query
     files and in Go's SQL literals. The repository has no other one, so there is no list of exceptions.
  3. SR-300: `packages.Insert`, the one call that writes a package row, refuses a name that holds a control character, before
     the statement runs. The name only: the version is the last part of the joined key.
  4. SR-300: comments at the joined keys say why the text is unambiguous.
  5. Not built: a check in the schema, a rule on versions, a comparison of three columns.
- **Where:** `internal/meta/postgres/queries/limits.sql` with the generated code, `internal/archtest/sqlrules.go` with its
  fixtures, `internal/packages/folds.go`; comments in `internal/packages/view/service.go` and `internal/vuln/store/api.go`.
- **Tests:**
  - Unit, `internal/archtest`: a concatenated pattern is a violation, an escaped argument is not, the repository has none.
    Milliseconds.
  - Integration, area limits, one case: an administrator who sends a pattern character as the project gets no token, and with
    the project's key gets its token. The first test of this narrowing. Two rows, two requests, about 0.3 s expected.
  - Unit, `internal/packages`: a name with the separator is refused before any statement; ordinary names of several scripts
    pass. Microseconds.
- **Gate:** limits, packages; `make generate` leaves no diff
- **Docs:** the developer page that lists the source rules of `internal/archtest`; `docs/developer/database.md` or
  `docs/spec/api-and-ui.md` at R-API-029 (a package name holds no control character, and the key rests on it).
- **Depends on / collides with:** Not side by side with a package that adds a rule to `internal/archtest/sqlrules.go`.
  SRL-LIMITRULES-1, SRL-LIMITVIEW-1 and SRL-LISTTEXT-1 work in other files.
- **What a user or administrator notices:** Nothing for real requests.
- **Why:** What a statement may show must not rest on a character a text happens not to contain. SR-300 is read differently from
  the report: the reported collision does not occur, but no enforced rule said why. Further formats would each have to keep an
  unwritten one.

### SRI-HASHKEY-1: Two different values of a property on a file are always both kept, and the audit log's rows are no longer grouped by an MD5

- **State:** landed on 2026-12-25 (Q-STOR-1381).
- **Findings:** SR-301
- **Size:** S (half a day)
- **What is built:** Where Quader itself chose a hash to decide whether two texts are the same, it is SHA-256.
  1. One migration builds the unique index of the property values over SHA-256 of the value, through a small immutable SQL
     function. The builder tries the direct expression first and keeps the function only if PostgreSQL refuses it.
  2. The same migration defines `audit_row_key` and its index again with the first 16 bytes of a SHA-256 of the same text, so
     the uuid type and every statement stay.
  3. No data step (stage rule). No query changes.
  4. Not built: a change of the MD5 marks over Quader's own counters, of the MD5 digests clients ask for, or a source rule
     against `md5(`.
- **Where:** `internal/meta/postgres/migrations` (one new file, the next free number at landing),
  `test/integration/postgres/registry_test.go`.
- **Tests:** Integration, area postgres, beside the existing uniqueness case, milliseconds: two different texts with one MD5 are
  stored as two values of one item and key, the same value twice still violates the index; neither definition in the migrated
  schema calls `md5`. No new case in files or audit.
- **Gate:** postgres, files, audit, backup, conventions
- **Docs:** `docs/spec/storage.md` (the schema block); `docs/developer/database.md`; `docs/developer/audit.md`.
- **Depends on / collides with:** The later of two migrations takes the next number. Not side by side with SRF-LONGTEXT-1. A
  package that defines `audit_row_key` again starts from this one's body.
- **What a user or administrator notices:** Two different values of one property key are always both stored; today the second of
  two values with one MD5 is dropped without an error. The audit screen groups as before.
- **Why:** One migration removes both, and nothing is left to explain on a security page.

### SRI-ITEMPATH-1: A package whose name and version would give a file path Quader does not allow is refused at the upload instead of being stored where nobody can fetch it

- **State:** landed on 2026-12-25 (Q-ARCH-1960, H-5059).
- **Findings:** SR-305; it also writes the sentence of [SR-306](#sr-306-documentation)
- **Size:** S (half a day)
- **What is built:**
  1. Every file or folder path the item store writes a new row for passes `repository.CheckPath` (R-ARCH-005), whoever built the
     path: the lead of a commit, every companion, every published file and every new folder. It is the first check, so nothing
     is written for a refused path.
  2. Removals stay unchecked: a file that stands under a bad path must stay removable.
  3. The format kit's in-memory host applies the same rule, so every format's conformance run is held to it without new data.
  4. A format whose existing test turns red then refuses earlier, with its own message. The store's rule is never loosened. The
     builder names each such format.
  5. Not built: a path type that only its constructor can make, about 500 literals for the same effect. Not part of it: copy,
     move and restore (see [Notes](#notes)).
- **Where:** `internal/items/commit.go`, `internal/items/publish.go`, `internal/formats/formattest/store.go`, `decided.go`; a
  format's validator only where point 4 finds one.
- **Tests:** Unit, `internal/items`, one table without a database: each kind of refused path, as lead, companion, published file
  and new folder, answers `invalid_path`; a removal is still accepted. Under 0.05 s. Unit, `internal/formats/formattest`: the
  kit's host refuses the same paths. Milliseconds.
- **Gate:** conventions, files, uploads, itempublish, transfer, proxy, mirror, npm, nuget, ocilocal, ociremote, deblocal,
  debremote, rpmlocal, apklocal, mavenlocal, golocal, huggingfacelocal
- **Docs:** `docs/spec/architecture.md` R-ARCH-005; `docs/security/repository-model.md` (H-133, with the sentence of SR-306);
  `docs/developer/formats.md`; `docs/developer/items.md`.
- **Depends on / collides with:** SRL-FILEDETAIL-1 has landed and added the row on property keys to the table under H-133; the
  clause about them is written as a fact.
- **What a user or administrator notices:** A publish or a fill whose built path breaks the path rules answers 400
  `invalid_path`. Nothing a real client could fetch afterwards is refused.
- **Why:** The security page already says that the rule holds for every stored path. A few lines at the one place every new file
  passes make it true for every format, present and later.

### SRI-PENDINGLINK-1: An account created in advance for a sign-in at a public provider can only be claimed with exactly the stored e-mail domain

- **State:** landed on 2026-12-25 (Q-AUTH-900).
- **Findings:** SR-307
- **Size:** S (half a day)
- **What is built:**
  1. Two addresses name one mailbox when their local parts are equal and their domains are equal after only the ASCII letters A
     to Z are lowered, the case rule of DNS. No Unicode case folding, no normalisation, no IDNA conversion.
  2. A domain that differs in another way no longer matches. The login gets the existing answer `pending_link_unverified`, and
     the administrator links by the subject or corrects the stored address.
- **Where:** `internal/auth/principal/pending.go`, `internal/auth/principal/pending_test.go`.
- **Tests:** Unit, rows in the table of `TestR_AUTH_007_APendingLinkAtAPublicIssuerNeedsAVerifiedEqualAddress`: a domain that
  only a Unicode fold would join does not claim, one that differs in ASCII case still does. Bytes, microseconds.
- **Gate:** conventions, identity, login
- **Docs:** `docs/spec/identity-and-authentication.md` ("Who claims a pending link", Q-AUTH-667);
  `docs/security/login-and-sessions.md`, `docs/developer/identity.md` and the manual where they describe the comparison.
- **Depends on / collides with:** None.
- **What a user or administrator notices:** At a public provider, a verified address whose domain differs from the stored one in
  a non-ASCII letter answers `pending_link_unverified`.
- **Why:** This check decides who gets an account. The fix is three lines and fails to the safe side, with an answer that says
  what to do. IDNA's lookup profile would also refuse names a private mail domain may have. That a public provider verifies such
  an address is not verified.

### SRI-RESOLUTION-1: 'Explain a path' of a virtual repository says when a remote member's rules do not allow the package, and a refused file answers the same whether Quader has stored it or not

- **State:** landed on 2026-12-25 (Q-REPO-2271, Q-UI-3550, H-5065).
- **Findings:** SR-309, the explanation and the cache tier; the checksums were SRI-CHECKSUM-1's, which has landed. The finding
  is closed when this package lands.
- **Size:** M (up to a day)
- **What is built:** What a remote member's delivery rules refuse is answered as refused before the member's cache is looked at
  (R-REPO-019, R-CUR-004).
  1. The member's cache question returns the refusal its request already builds, before any read of the stored state.
  2. The explanation has the new decision `not-allowed`, after a refused claim and before a hit, for documents and artifacts
     alike. It joins the API's list of values.
  3. The screen says "Refused: its delivery rules do not allow this package or version", English and German.
  4. The walk of the tiers asks the rules first too. A caller who may not fill the cache gets the same 403
     `not_allowed_in_repository` for a stored and an unstored file.
  5. The rules and not the list of withheld versions: the rules are in the replica's memory, so no statement is added, and the
     explanation becomes right for every refused file.
  6. What stays, written as a gap: a file whose name does not carry its version, such as a Debian pool file, is decided here by
     its package alone. For a rule on versions, stored and not stored still differ for a caller who may not fill.
  7. To decide with it, reported by SRI-CHECKSUM-1's builder from reading: the generic files layer (`sidecarRead` of
     `internal/files/sidecars.go`) withholds the checksum of a file that waits for an examination, and not of every file the
     rules refuse. `UndeliveredFile` of `internal/formats/delivery.go` is the decision to ask (Q-CUR-440).
- **Where:** `internal/virtual/explain.go`, `internal/virtual/types.go`, `internal/formathost/virtual_remotes.go`,
  `internal/formathost/virtual.go`, `api/openapi.yaml` with the generated code,
  `web/src/app/features/repositories/virtual-members.ts` and the locale files.
- **Tests:** Unit, under 0.1 s: a member whose rules refuse reads `not-allowed`, one without rules is unchanged; the cache is
  not asked for a refused file; the refusal is the same for a stored and an unstored file. One web row for the new words. No new
  integration case.
- **Gate:** conventions, virtual, genericvirtual, npm, debvirtual, ocivirtual, api; the web's unit tests; renders of "Explain a
  path"
- **Docs:** `docs/spec/repositories-and-proxy.md` R-REPO-019; `docs/spec/remote-curation.md` R-CUR-004;
  `docs/security/remote-curation.md` with the gap of point 6; `docs/developer/virtual.md`;
  `docs/manual/administer/repositories.md` and its picture if it shows the list; the words' decision block in
  `docs/spec/api-and-ui.md`.
- **Depends on / collides with:** Not side by side with SRL-PUBLISHPROBE-1 (`internal/formathost/virtual_remotes.go`). It shares
  no file with SRI-CHECKSUM-1.
- **What a user or administrator notices:** The explanation names the rules where it said "Holds it and would serve it" or "Does
  not hold it". A reader who may not fill gets the 403 that names the rule where the answer was 404.
- **Why:** It builds what R-REPO-019 already says and corrects an answer that is wrong today.

### SRI-CHECKSUM-1: A checksum file no longer gives the digest of a file that a remote repository's rules do not deliver

- **State:** landed on 2026-12-25 (Q-CUR-440).
- **Findings:** SR-309, the checksums
- **Size:** S (half a day)
- **What is built:** An answer made of a stored file's digest is given only where the rules of the repository that stores the
  file deliver that file. Otherwise the answer is the one of a file that is not stored.
  1. One helper in `internal/formats/delivery.go` asks the rules by path or by package and version. It refuses nothing for a
     repository without rules, a read of the system and a path that names no package.
  2. Generic through a virtual repository: a remote member whose rules refuse the file is passed over before its cache is read;
     another member may still answer.
  3. Generic remote: a refused file's checksum keeps the upstream's 404.
  4. Maven, remote and virtual: the rules are asked before the cache is read.
  5. Points 3 and 4 were found by reading and not run. The builder writes each test first and sees it fail; a point whose test
     is green before the change is dropped and named.
  6. The rules are asked in the format, not inside the cache question: many callers use that one as "is it stored".
- **Where:** `internal/formats/delivery.go`, `internal/formats/generic/virtual.go`, `internal/formats/generic/checksum.go`,
  `internal/formats/maven/handlers_remote.go`, `internal/formats/maven/handlers_virtual.go`.
- **Tests:** Unit, `internal/formats/generic` and `internal/formats/maven` on the kit's host, bytes, under 0.1 s: the checksum
  of a stored file the rules refuse is not given, on the remote and through a virtual repository; a delivered file's is
  unchanged. If the kit cannot give a member rules, one assertion each in genericvirtual and mavenremote instead.
- **Gate:** conventions, genericremote, genericvirtual, mavenremote, mavenvirtual
- **Docs:** `docs/spec/formats/generic.md` R-GENERIC-025 and R-GENERIC-030; `docs/spec/formats/maven.md` R-MVN-012, R-MVN-014
  and R-MVN-016; `docs/security/remote-curation.md`; `docs/developer/maven.md`.
- **Depends on / collides with:** None.
- **What a user or administrator notices:** The checksum of a refused file answers as the file itself does: 403 naming the rule
  on a Maven remote, 404 on a generic remote or through a virtual repository.
- **Why:** Wider than reported: Maven and the generic remote itself have the same road.

### SRI-RAWDEPLOY-1: A PyPI file, Helm chart, gem or Dart package you may not publish is refused before its upload through /files/ is taken

- **State:** landed on 2026-12-24 (Q-PYPI-112, Q-HELM-80, Q-GEMS-100, Q-PUB-100).
- **Findings:** SR-310
- **Size:** S (half a day)
- **What is built:**
  1. A deploy through `/files/` whose path names the package and version is decided on that package, version and path before a
     byte of the body is spooled: PyPI, Helm's archive and provenance file, RubyGems and pub. The decision on what the archive
     itself says stays where it is.
  2. The early target equals the later one when the archive is what its path names, so the decision is recorded once.
  3. A path that names no package keeps today's order: the answer must read the archive to name the right path. The
     specification therefore says it as an earlier refusal, not as a bound on resources.
  4. The formats' own publish routes are not changed. PyPI's form is the rider SR-273.
  5. No check in the format kit: it knows no such deploy today, and one unit test per road shows the order. The checklist for a
     new format gets the line.
- **Where:** `internal/formats/pypi/upload.go`, `internal/formats/helm/upload.go`, `internal/formats/helm/upload_prov.go`,
  `internal/formats/rubygems/deploy.go`, `internal/formats/pub/deploy.go`.
- **Tests:** Unit, one per road, five in all, on the kit's host with the existing fixtures, under 0.2 s together: a refused
  package answers with no byte spooled, a permitted one is stored and decided once, a path that names no package answers the
  canonical path as before.
- **Gate:** conventions, files, pypilocal, pypivirtual, helmlocal, helmvirtual, rubygemslocal, rubygemsvirtual, publocal,
  pubvirtual
- **Docs:** `docs/spec/formats/pypi.md` R-PYPI-011; `docs/spec/formats/helm.md` R-HELM-011; `docs/spec/formats/rubygems.md`
  R-GEMS-011; `docs/spec/formats/pub.md` R-PUB-011; `docs/developer/formats.md`.
- **Depends on / collides with:** Not side by side with SRL-PYPIFORM-1 (`internal/formats/pypi/upload.go`) and SRL-FORMS-1
  (Helm's upload files); either order. When SRL-PYPIFORM-1 with SR-273 has landed first, PyPI's deploy calls the decision
  function that rider builds.
- **What a user or administrator notices:** A refused deploy through `/files/` answers at once instead of after the whole
  upload.
- **Why:** About five lines per road give the order eight other formats already have.

### SRI-OWNERS-1: Who added an owner to a package name is shown only to people of the company

- **State:** landed on 2026-12-25 (Q-AUTHZ-1142).
- **Findings:** SR-313
- **Size:** S (half a day)
- **What is built:**
  1. `addedBy` of a package's owner goes to an internal caller at the main installation's own door; everyone else reads null.
     This is the plan's rule for names of people who acted.
  2. The answer to adding an owner, the effective read and the permission explanation keep the name: their callers manage the
     package or read the policies.
  3. Owner, display name, reason and date stay for every reader. The schema's shape does not change, only its description.
- **Where:** `internal/api/v1/ownership_api.go`, `internal/api/v1/effective_api.go`, `api/openapi.yaml` with the generated
  copies.
- **Tests:** Unit, `internal/api/v1`, one table for an outside and an internal audience. Microseconds. The existing integration
  case on the answer to an add stays green.
- **Gate:** authz, api, conventions
- **Docs:** `docs/spec/authorization.md` R-AUTHZ-019 with a decision block; `docs/security/visibility.md`;
  `docs/developer/authorization.md`.
- **Depends on / collides with:** After SRL-ACTORNAMES-1, which writes the rule this one extends.
  `internal/api/v1/ownership_api.go` is shared with SRI-IDEMPOTENCY-1.
- **What a user or administrator notices:** Anonymous visitors, external users and requests through a Bastion read `addedBy`
  null. No screen changes.
- **Why:** The same helper and the same audience as SRL-ACTORNAMES-1 and SRL-PROJECTREAD-1.

### SRI-SIGVIEW-1: A project's page no longer shows how many signatures of the whole installation a trust anchor knows, and the trust anchors a repository's gate accepts are shown only to who may see its settings, also at a Bastion

- **State:** landed on 2026-12-25 (Q-SIG-2080).
- **Findings:** SR-314, SR-315
- **Size:** M (up to a day)
- **What is built:**
  1. SR-314: the number of signatures of an installation's anchor is null in a project's list. The table of the installation's
     anchors on the project's page leaves the column out; the project's own table and the administrator's page keep it. No count
     per project: a new statement for a number nobody asked for.
  2. SR-315: the anchors a repository's gate accepts are part of its configuration. They go to who manages the repository or
     reads its configuration, decided per repository of the answer with the test that already exists for claims, moved to a
     neutral name.
  3. SR-315: for everyone else the list is null and never empty, because empty means "any anchor", and the anchors are not read.
     Whether the gate serves only verified artifacts, the decision and its reason stay for every reader.
  4. The screen leaves the line "Accepted trust anchors" out for null.
  5. No change at the Bastion: its documents are the anonymous answer, which then holds null.
- **Where:** `internal/api/v1/signatures_api.go`, `signatures_gate_members.go`, `signatures_views.go`, `claims_api.go`;
  `api/openapi.yaml` with the generated code; `web/src/app/shared/signatures/anchor-table.ts`,
  `web/src/app/features/projects/project-signature-anchors.ts`, `web/src/app/views/signatures/signature-gate.ts`.
- **Tests:** Under a second in all.
  - Unit, `internal/api/v1`: the count is null in the reduced form; the gate view for a caller who is not told holds no
    reference and no title, with the same decision and reason.
  - Integration, area signatures: one assertion in `TestR_SIG_070_ReleasesPreviewImpactAndTheAPI`, a plain reader reads null,
    the manager the list. Under 0.1 s.
  - Web unit: the table with and without the column; the gate with null and with an empty list.
- **Gate:** signatures, bastion, api, conventions, projects; the web gate; renders of the project's anchors page and of a
  refused version's signatures as a plain reader and as a manager, looked at and not committed
- **Docs:** `docs/spec/signatures.md` R-SIG-021, R-SIG-037, R-SIG-073, R-SIG-074, Q-SIG-228 and Q-SIG-229 with a new decision
  block; `docs/spec/bastion.md` R-BAS-106; `docs/security/visibility.md`; `docs/security/artifact-signatures.md`;
  `docs/developer/signatures.md`; `docs/manual/security/signatures.md`.
- **Depends on / collides with:** After SRL-ACTORNAMES-1, SRL-UPSTREAMADDR-1 and SRL-AUTOCLAIM-1, whose files it changes. Not
  side by side with SRL-ORIGIN-1.
- **What a user or administrator notices:** In a project's settings the table of the installation's anchors has no column
  "Signatures". A reader who neither manages the repository nor reads its configuration no longer sees "Accepted trust anchors",
  also on Bastion pages.
- **Why:** The repository document already withholds the same list from the same reader. Read differently from the report: the
  Bastion's own filter does not cover this list, so the rule at the source closes that road too.

### SRI-ACCOUNTS-1: A project holds at most 1,000 service accounts, those of its repositories included

- **State:** landed on 2026-12-25 (Q-AUTH-2030, H-5025).
- **Findings:** SR-316
- **Size:** S (half a day)
- **What is built:**
  1. A project holds at most 1,000 service accounts, its own and its repositories' together. A constant, no setting, as for
     policies and limit rules.
  2. Both create paths count in the write's transaction and refuse with 409 `service_account_limit_reached`. The sentence names
     the number and says to delete an account first. Nothing is written.
  3. Accounts of the instance and the SCIM account are not counted. No new lock: creates at the same moment may pass the bound
     by their number.
  4. The links of a repository get no bound in code: it would refuse real use for a risk that is rows written by a signed-in
     person. They are written down as a gap.
- **Where:** `internal/auth/principal/serviceaccounts.go`, `internal/auth/principal/repoaccounts.go`,
  `internal/meta/postgres/queries/identity.sql` with the generated code, `internal/errs/codes.go`, `api/openapi.yaml` with the
  generated copies.
- **Tests:** Integration, area identity, one case beside `repository_accounts_test.go`: 999 accounts filled by SQL, the 1,000th
  passes, one more of the project and one of a repository are refused and leave no row, an account of the instance still passes,
  and after a delete a create passes. Rows of bytes, about 0.2 s.
- **Gate:** identity, idapi, authz, postgres, api, conventions
- **Docs:** `docs/spec/identity-and-authentication.md` R-AUTH-046 with a decision block;
  `docs/security/tokens-and-credentials.md` H-400; `docs/security/permissions.md`; `docs/security/file-links.md` with a new gap:
  a repository's links are not counted, ended ones are kept, and a list shows the newest 1,000; the manual's error-code page and
  its page on service accounts.
- **Depends on / collides with:** It takes the wording of the 409 from SRL-POLICYCOUNT-1 if that has landed. SRL-GROUPGUARD-1
  and SRL-IDLINK-1 change other statements of `identity.sql`: the later landing rebases.
- **What a user or administrator notices:** The 1,001st service account of a project is refused with a sentence that names the
  bound.
- **Why:** The accounts of repositories feed the authorization index of every replica, which the report did not count. A link
  pauses when its creator loses deploy, ends with its file, and each creation is audited.

### SRI-PUBLISTING-1: A pub remote no longer lists a version whose pubspec names another package or another version

- **State:** landed on 2026-12-25 (Q-PUB-310).
- **Findings:** SR-317
- **Size:** S (half a day)
- **What is built:**
  1. An entry of an upstream's listing is served only when its pubspec states the listing's package and the entry's version. The
     rule stands in the one reader of a fetched and of a stored listing.
  2. Name and version are read by exact member names, each at most once. An entry without one of them, or with one named twice,
     is left out and counted.
  3. The version is compared with pub's own equality and not as text, because pub.dev lists 0.0.1 for a pubspec that says 0.0.01
     (Q-PUB-60).
  4. The one entry is left out, not the whole listing (R-PUB-014): one bad entry must not stop a package.
  5. The builder reads a handful of real listings of pub.dev once and writes down how many entries were left out; none is
     expected. A measurement, not a test.
- **Where:** `internal/formats/pub/rewrite.go`; fixtures of `internal/formats/pub` that use an empty pubspec get a name and a
  version.
- **Tests:** Unit, rows in the table of the listing reader, a few hundred bytes, microseconds: another name or version, a member
  missing or named twice is left out and counted; an equal version in another spelling is kept.
- **Gate:** pubremote, pubvirtual, publocal, mirror, conventions
- **Docs:** `docs/spec/formats/pub.md` R-PUB-014 and R-PUB-015 with a decision block; `docs/developer/pub.md`.
- **Depends on / collides with:** After SRF-PUBWALK-1 and SRF-PUBRATIO-1, which change the same package and page. Independent of
  SRL-JSONMEMBERS-1.
- **What a user or administrator notices:** Nothing for pub.dev. An entry that states another package or version is not listed,
  and its archive answers 404.
- **Why:** The archive is already held to the same rule at the fill. About ten lines apply it to the listing, so the delivery
  rules, the address and the entry speak of one version.

### SRI-SHELLTEXT-1: The curl command shown for a repository request keeps every value in one quoted word, and Quader refuses to start with a base URL whose host is no DNS name or IP address

- **State:** landed on 2026-12-25 (Q-OPS-600, Q-UI-2720).
- **Findings:** SR-318, SR-319
- **Size:** S (half a day)
- **What is built:**
  1. SR-318: every value the shown command holds, the address, each header and the body, is one quoted shell word, by one shared
     function. The two create pages encode the project in the path. The command for a real project stays byte for byte what it
     is today.
  2. SR-319: the host of every configured origin is a DNS name or an IP address without a zone. It covers `server.base_url`,
     `additional_base_urls`, an endpoint's `base_url` and `ui_base_url`, and a Bastion's `base_url` and main URLs in one place.
     A bad host is reported once.
  3. An underscore, a trailing dot and an international name that is not in its `xn--` form are refused.
  4. No quoting in the roughly thirty places of the setup templates: the grammar of the host makes them sound, present and
     later.
- **Where:** `web/src/app/features/repositories/repository-model.ts`, `repository-create.ts`, `repository-set-create.ts` and
  `web/src/app/features/repositories/content/repository-file.ts` (the function moves to a shared file under
  `web/src/app/shared`); `internal/config/server.go`, `internal/config/endpoints.go`.
- **Tests:** Web unit, microseconds: a value with a quote in the address, a header or the body gives one argument with its
  original text; a plain case equals today's text. Go unit, `internal/config`, microseconds: a host with a character no DNS name
  holds, a trailing dot or a zone is refused for each of the settings and reported once; names, IP addresses with a port and an
  `xn--` name pass.
- **Gate:** conventions, server, endpoints, bastion, bastionsetup; the web gate
- **Docs:** `docs/spec/operations-and-observability.md` R-OPS-005 with a decision block; `docs/spec/api-and-ui.md` ("Show as API
  request"); `docs/security/endpoints-and-exposure.md`; `docs/developer/configuration.md`; the manual's configuration reference.
- **Depends on / collides with:** None must land first. SRL-CITEMPLATE-1 need not quote the base URL once this holds. The rider
  SR-278 exports the same host grammar from `internal/config/endpoints.go`: the first to land exports it, the other calls it.
- **What a user or administrator notices:** A start with a base URL whose host is no DNS name or IP address stops with a
  sentence that names the key and the host.
- **Why:** One check at the start makes every unquoted place sound and tells the operator of a mistyped address at once.
  R-OPS-005 already stops the start for every other malformed origin.

### SRI-BODYTEXT-1: A request to the management API with a NUL character in a text is refused with the field's name instead of ending in an internal error, and a Bastion's report with such a text is refused once instead of being sent again and again

- **State:** landed on 2026-12-25 (Q-API-640 extended).
- **Findings:** SR-320, SR-323
- **Size:** S (half a day)
- **What is built:**
  1. No string of a JSON body of the management API holds U+0000, neither a value nor a member name, at any depth. The one scan
     every body passes refuses it with 400 `malformed_request`, the member's pointer and the reason `plain_text`, the answer a
     list filter gives.
  2. Only U+0000. The database takes the other control characters, and refusing them would judge passwords and key material by a
     rule for descriptions.
  3. In the scan and not over the raw body: the scan names the field and lets pass what a browser really sends.
  4. The builder confirms that every body of `internal/api/v1` passes the scan before it is used.
  5. The Bastion cleans and cuts the path and the user agent of a download event where it writes the event. Without this, point
     1 would turn one odd request of a Bastion's client into a lost batch of audit events.
  6. No second check in the Bastion's interface: the batch is refused before it is stored, and the Bastion treats a 400 as
     final.
- **Where:** `internal/api/v1/decode.go`, `internal/bastion/engine/serve.go` and their tests;
  `internal/api/v1/remote_downloads_preview_test.go`.
- **Tests:** Unit, bytes to kilobytes, milliseconds.
  - `internal/api/v1`: U+0000 in a value, nested, in a list, in a member name and in a merge patch is refused at its pointer;
    ordinary text passes. Three rows for a Bastion's batch.
  - `internal/bastion/engine`: an event holds valid UTF-8, no U+0000 and at most the allowed length.
  - That a 400 is not sent again is tested already.
- **Gate:** api, conventions, projects, bastion, bastioniface
- **Docs:** `docs/spec/api-and-ui.md` R-API-003 and the decision block Q-API-640, extended to bodies; `docs/spec/bastion.md`
  R-BAS-016 and R-BAS-039; `docs/spec/architecture.md` Q-ARCH-1596 (one row); `docs/security/api-edge.md`;
  `docs/security/bastion.md`; `docs/developer/http-api.md`.
- **Depends on / collides with:** After SRL-LISTTEXT-1, which brings Q-API-640. SRI-AUTH-2 and SRF-TEXT-3 add a row to the same
  table of Q-ARCH-1596: the later landing rebases.
- **What a user or administrator notices:** A request with a NUL character in a text answers 400 and names the field. Nothing
  changes for normal use.
- **Why:** One check closes the class for every present and later operation, and it covers every text of the Bastion's interface
  as well.

### SRI-AUTH-2: A sign-in, a command-line login or a CI token exchange no longer fails when the client's User-Agent holds broken characters, and a CI issuer's token lifetime outside the allowed range is refused however large the number is

- **State:** landed on 2026-12-24 (Q-ARCH-1710, Q-CI-260).
- **Findings:** SR-324, SR-325
- **Size:** S (half a day)
- **Name:** its decision called it `SRI-AUTH-1`, a name another group had taken; it is SRI-AUTH-2.
- **What is built:**
  1. SR-324: a User-Agent is stored as valid UTF-8 without U+0000, cut by characters, by the code that writes its row
     (Q-ARCH-1596): the session, the command-line login and the CI exchange. Three private helpers go. The bounds stay 512, 512
     and 1024 but count characters.
  2. Not cleaned earlier in the request's chain: the sign-in and the command-line login read the header themselves, and a later
     reader would bring the flaw back.
  3. SR-325: a CI issuer's `maxTtlSeconds` is compared in whole seconds before anything is multiplied. The answer stays 422
     `out_of_range`. The one place serves the API, the issuers of the configuration and the restore.
  4. No maximum in the API description: the bound that acts is the installation's configuration.
- **Where:** `internal/auth/session/store.go`, `internal/auth/clilogin/store.go`, `internal/ci/exchange_tx.go`,
  `internal/ci/issuers_validate.go` and their tests.
- **Tests:**
  - Unit, `internal/ci`: one more row, a number whose product would wrap is `out_of_range`. Microseconds.
  - One case per writer at the cheapest tier that sees the stored value: a header with an invalid byte, and one whose cut would
    split a character, are stored as valid UTF-8. Unit where possible, otherwise one test in the area login and one case in the
    area ci; bytes, at most about two seconds in both legs.
- **Gate:** login, identity, ci, conventions
- **Docs:** `docs/spec/architecture.md` Q-ARCH-1596 (one row); `docs/developer/database.md`; `docs/spec/ci-federation.md`
  R-CI-002 only if its text needs the sentence.
- **Depends on / collides with:** Not side by side with SRI-CIREPLAY-1 (`internal/ci/issuers_validate.go`). SRI-BODYTEXT-1 and
  SRF-TEXT-3 edit the same table of Q-ARCH-1596.
- **What a user or administrator notices:** A client with a User-Agent of broken or very long characters can sign in and
  exchange a CI token; the session list shows a replacement character there. An absurd lifetime of a CI issuer is refused with
  the existing message.
- **Why:** The project's rule is that the writer cleans. Read differently from the report: there are three such writers, not
  two, and the report's place for the fix would reach only one.

## Riders

Eleven findings ride with a package of the plan. Each goes into that package's brief, and the report marks it at that package's
landing.

| Finding | Package | Its page |
|---|---|---|
| SR-270 | SRL-LIMITVIEW-1 | [low-api-n-z.md](low-api-n-z.md) |
| SR-273 | SRL-PYPIFORM-1 | [low-language.md](low-language.md) |
| SR-278 | SRL-STORE-1 | [low-content.md](low-content.md) |
| SR-280, SR-322 | SRL-CURSOR-1 | [low-api-n-z.md](low-api-n-z.md) |
| SR-291 | SRL-IMPORT-1 | [low-backup-ci.md](low-backup-ci.md) |
| SR-297 | SRL-CREDHOST-1 | [low-proxy-bastion.md](low-proxy-bastion.md) |
| SR-302 | SRL-RELEASEJOBS-1 | [low-sql-deploy.md](low-sql-deploy.md) |
| SR-303 | SRL-READMEBIDI-1 | [low-web.md](low-web.md) |
| SR-308 | SRL-LISTTEXT-1 | [low-crypto-scanners.md](low-crypto-scanners.md) |
| SR-327 | SRL-RECENTSET-1 | [low-sweeps-recent-auth.md](low-sweeps-recent-auth.md) |

### SR-270: rides with SRL-LIMITVIEW-1

- **What it adds:** A row of a usage list is "blocked" only while a block is active at one of the places the subject's usage in
  that scope was charged to, the places the subject's detail already shows. The administrator's overview of the whole instance
  counts every block, as today. The reader hands over the places it already reads; the active blocks are read without the cap of
  10,000 rows. No SQL changes.
- **Tests:** Unit, the pure function that decides the mark, microseconds. Integration, area limits, one case inside an existing
  test: a block in another project leaves the row unmarked, one at the subject's place marks it. Two rows, under 0.5 s.
- **Gate:** limits, api, conventions
- **Docs:** `docs/spec/usage-and-limits.md` R-LIM-034; the description in `api/openapi.yaml`;
  `docs/security/usage-and-limits.md`; `docs/developer/usage-and-limits.md`.
- **What a user or administrator notices:** In a project's usage list and its CSV, a block somewhere else no longer shows.
- **Why this rule:** The report's own proposal would hide a block that does refuse the subject in the project (R-LIM-025,
  Q-LIM-15).

### SR-273: rides with SRL-PYPIFORM-1

- **What it adds:** When the file's part begins and the form has already given its action, protocol, name and version, the
  upload is decided before the file is taken: the cheap checks of these fields and of the file name, then the permission on each
  path and the ownership of the project. What was decided early is not decided again. A form that sends the file first keeps
  today's order; no order is refused. The refusal returns while that package's bounded reader is armed, so the rest of the file
  is not read.
- **Tests:** Unit, `internal/formats/pypi` on the kit's host, a wheel of a few hundred bytes, milliseconds: a refused project
  answers with nothing spooled, also for a project somebody else owns; with the file first it answers the same code; a permitted
  wheel records each decision once.
- **Gate:** pypilocal, pypivirtual, conventions
- **Docs:** `docs/spec/formats/pypi.md` R-PYPI-009 with a decision block; one sentence on the security page that carries the
  upload.
- **What a user or administrator notices:** An upload to a project the caller may not publish to is refused at once, with the
  same code and sentence.
- **Not verified:** the field order of every client; the rule refuses none.

### SR-278: rides with SRL-STORE-1

- **What it adds:** The public address of a storage connection is accepted only when its host is a DNS name, by the grammar the
  configuration already uses, or an IP address without a zone. Anything else is the existing field error, at the save and at the
  test. The command shown for the test link stays as it is, with a comment that names what it rests on. No quoting helper: it
  adds nothing once the host is a real host.
- **Tests:** Unit, `internal/downloadlinks`, more rows in the existing table: hosts with a character no DNS name holds, a zone,
  an underscore or a trailing dot are refused; names and IP addresses with a port pass. Microseconds.
- **Gate:** the package's own
- **Docs:** `docs/spec/storage.md` R-STOR-074; one clause in `docs/manual/administer/download-links.md`.
- **What a user or administrator notices:** An address whose host is no DNS name or IP address, or an international name not in
  its `xn--` form, gets the field error.
- **Collides with:** nothing any more. SRI-SHELLTEXT-1 has landed and left `validHostName` of `internal/config/endpoints.go`
  inside its package, so this one exports it.

### SR-280: rides with SRL-CURSOR-1

- **What it adds:** No code. The package seals the whole cursor with its filters and sort, so a position cannot be carried into
  another search. It adds the finding to its list and rewrites the paragraph "The cursor names no hidden row" of
  `docs/security/search.md`: the cursor is not bound to the caller, and one passed on gives another caller only the place to
  continue its own list.
- **Tests:** None of its own: the package's unit cases in `internal/api/edge` show it.
- **What a user or administrator notices:** None.

### SR-322: rides with SRL-CURSOR-1

- **What it adds:** The route of the request joins the fingerprint inside the sealed cursor. A cursor then opens only in the
  list that issued it; elsewhere it is 400 `invalid_cursor`. This changes that package's point "Not built: binding a cursor to
  the caller or the path": bound to the operation, still not to the caller. If a list's cursor legitimately crosses two routes,
  the builder names it. No handler changes.
- **Tests:** One more row in the package's unit table: a cursor of one route is refused under another with the same filters and
  sort. Microseconds.
- **Gate:** the package's own and cleanup
- **What a user or administrator notices:** None.

### SR-291: rides with SRL-IMPORT-1

- **What it adds:** Its point 6, which compares the listed namespace, name and version with the archive's own, already closes
  the finding: the version's grammar holds no quote and no line break, and a field with a line break is refused before the
  header is built. One row in its unit table: the item ends as `identity_mismatch` and the target sees no request.
- **What a user or administrator notices:** The import report names such a version as failed; nothing is sent.

### SR-297: rides with SRL-CREDHOST-1

- **What it adds:** A sealed key of the assistant's endpoint is kept only while scheme, host and port stay; a changed path keeps
  it. Otherwise the answer is 422 `value_needed` at `/apiKey`, and the text names the old and the new address. A key given as a
  mounted file is bound by its folder alone (Q-REPO-493). The test of the endpoint follows the same rules. The screen compares
  the same address and says "another address", in both languages. One exported function for "same origin", no further copy.
- **Tests:** Unit, `internal/agent`: another port asks again, the default port written out does not, a mounted key is kept
  inside its folder's domain. One request in an existing integration case of the area agent: a test with a stored key against
  another port answers 422 and the endpoint sees no request. One web case.
- **Gate:** the package's own and agent; a render of the assistant's settings, with the package's own
- **Docs:** R-AGENT-001 and Q-AGENT-28 in `docs/spec/agent.md`; `docs/decisions.md`; `docs/security/agent.md`;
  `docs/manual/administer/assistant.md`.
- **What a user or administrator notices:** Who changes the scheme or port of the endpoint types the key again or removes it.
- **If the package has already started:** these points are a package of their own, SRI-AGENTKEY-1 (S), directly after it.

### SR-302: rides with SRL-RELEASEJOBS-1

- **What it adds:** The release tooling is installed with `npm ci --ignore-scripts` in the job semantic-release and in the
  Makefile's `test-release-tooling`, so its signatures are verified before any package's code runs. A test over the parsed
  workflows holds every `npm ci` of a job with the App's token to the flag, and asserts that there is such a job. No package of
  the lock file has an install script today.
- **Tests:** Unit, `internal/tools/ciworkflows`, milliseconds. The builder runs `make test-release-tooling` once.
- **Docs:** `docs/developer/releasing.md`.
- **What a user or administrator notices:** None.
- **If the package has already started:** a package of its own, S, no integration area.

### SR-303: rides with SRL-READMEBIDI-1

- **What it adds:** A sanitized result over 1 MiB becomes the escaped, cut source text, on every path that returns HTML and
  before it is cached. `RenderHTML` marks it as truncated. Not a second parse of a cut source.
- **Tests:** Unit, `internal/packages/readme`: about 0.2 MiB of HTML whose sanitized form would pass the bound answers at most 1
  MiB on each path. Expected well under a second, not measured.
- **Docs:** `docs/security/untrusted-markup.md`; `docs/spec/api-and-ui.md` R-UI-008.
- **What a user or administrator notices:** A README or documentation page that grows past 1 MiB when sanitized is shown as its
  cut source, as an HTML text over 1 MiB is today.
- **If the package has already started:** the rider goes to SRF-READMEAUTH-1, which then raises the renderer's version itself.

### SR-308: rides with SRL-LISTTEXT-1

- **What it adds:** Nothing in code: the package's check of every declared list filter refuses a value that is no UTF-8 or holds
  U+0000 with 400 and the parameter's name. Its landing marks SR-308 in the report and names it in the package's row of the
  plan.
- **What a user or administrator notices:** A list request with such a filter answers 400 instead of an internal error.

### SR-327: rides with SRL-RECENTSET-1

- **What it adds:** Emptying the trash can for the installation and changing the storage settings, which say whether and how
  long deletions are kept, ask for a recent sign-in, as deleting one repository does. Whole operations, by R-API-007 and
  Q-API-350. Removing named entries stays without the question: it is everyday work on paths the caller may delete anyway. The
  trash and the capacity section of the storage page keep their unsaved values across the sign-in, under a draft key per
  section, the one SRL-RECENTREPO-1 plans.
- **Tests:** Both operations join that package's tables: a stale session is asked, a token is not.
- **Docs:** `docs/spec/api-and-ui.md` R-API-007; `docs/spec/storage.md` R-STOR-022 and R-STOR-023;
  `docs/manual/use/trash-can.md`; one sentence in `docs/security/login-and-sessions.md`.
- **What a user or administrator notices:** An administrator whose sign-in is older than the window sees "Confirm it is you" and
  finds the form as it was. Tokens, pipelines and the Terraform provider are not asked.

### SRI-DOCUMENT-1: The pages say what three Low findings without a package of their own come down to

- **State:** landed on 2026-12-25 (H-5062, H-5063, H-5064; H-552 extended).
- **Findings:** SR-121, SR-134 and SR-140, all Low; their verdict is "document", and no package held them.
- **Size:** S, documentation only. Added on 2026-12-25.
- **What is written:** the sentences each finding's section names under "Chosen": SR-121 in [low-os-infra.md](low-os-infra.md)
  (two new gaps, on the RSA key of an Alpine v3 index and on a file whose upstream names only a SHA-1), SR-134 and SR-140 in
  [low-content.md](low-content.md) (a paragraph in H-552; a new gap on [audit.md](../../../security/audit.md)). The three new
  `H-` numbers are taken when it starts. The builder reads each fact again in the code first.
- **Gate:** the coverage tool with `-check` and `-links`. No code, no test.

## Closed by documentation

### SR-292: documentation

The check of the definition index's signature accepts non-zero padding before the separator.

- **What is written:** One clause at the `.cld` row of R-MAL-033 in `docs/spec/malware-scanning.md`: the check asks of the
  padding exactly what the engine's own check asks and no more; the final hash binds the index and its salt, and a stricter
  check could refuse a genuine set. The same sentence as a comment at the separator's line in
  `internal/malware/database/verify.go`. No gap: the behaviour is the documented rule.
- **When:** written on 2026-12-25.
- **Why:** A block that passes takes the publisher's private key. A stricter check removes no risk, and an installation whose
  genuine definitions are refused stays on old ones.

### SR-299: documentation

The local UI development database has a fixed password in the repository.

- **What is written:** In `docs/developer/web-ui.md`, "Local UI development", at the row on the secret files: PostgreSQL, Valkey
  and the S3 store of the profile use fixed credentials that stand in the repository, as the integration stack's do; only the
  key ring, the local administrator's password and the sign-in provider's client secret are random per checkout. The three
  services listen on the loopback address and hold seed data, so the profile is for a machine whose local users may all read
  that data, not for a shared host. The head comment of `deploy/ui-dev/compose.yaml` says the same in two lines. No gap on a
  security page: it is a developer's profile and no mechanism of the product.
- **When:** written on 2026-12-25.
- **Why:** Random values for all three would bring a new way to break a profile whose volumes outlive its state directory. That
  costs more than the risk it removes.

### SR-306: documentation

The bidirectional-control check leaves other invisible and line-breaking characters in names.

- **What is written:** In `docs/security/repository-model.md`, H-133, after the sentence on the admitted joiners: the other
  characters that are not displayed (the soft hyphen, the word joiner and the invisible operators, the line and paragraph
  separators, the tag characters) are admitted in paths, display names, token descriptions and preset labels as well. They
  reorder nothing; they can make two names look alike, as letters of another script can. A display name is not unique: the key
  identifies a project, the username a person. One clause adds that a property key refuses them, because a key is an identifier
  with reserved namespaces; it is true since SRL-FILEDETAIL-1 landed.
- **When:** written on 2026-12-25, with SRI-ITEMPATH-1, which edits the same section.
- **Why:** A refusal would close nothing. The same display name can be given twice, and for paths H-133 already accepts
  look-alikes and keeps a client's bytes. It would refuse pasted text and some emoji.

## Notes

**Order.** No package of this page waits for all the others, and most can start at once. What two of them share, read from their
file lists:

| Files | Packages | What follows |
|---|---|---|
| `internal/api/v1/ownership_api.go` | SRI-IDEMPOTENCY-1, SRI-OWNERS-1 | not side by side, either order |
| `internal/config/endpoints.go` | SRI-SHELLTEXT-1, SR-278 with SRL-STORE-1, both landed | SRL-STORE-1 exported the host grammar |
| `internal/formats/pypi/upload.go` | SRI-RAWDEPLOY-1, SR-273 with SRL-PYPIFORM-1 | not side by side; the later one uses the other's decision function |
| `internal/errs/codes.go` | SRI-ACCOUNTS-1, SRI-CIPIN-1, SRI-IDEMPOTENCY-1 | the later landing rebases |
| `internal/config/schema.json` | SRI-CIREPLAY-1, SRI-OUTBOUND-1 | generated: the later landing generates again |
| `api/openapi.yaml` and its generated copies | SRI-ACCOUNTS-1, SRI-AUTH-1, SRI-IDEMPOTENCY-1, SRI-OWNERS-1, SRI-RESOLUTION-1, SRI-SIGVIEW-1 | the later landing generates again |
| The locale files | SRI-CIPIN-1, SRI-RESOLUTION-1 | the later landing rebases |

**Screens.** SRI-RESOLUTION-1, SRI-SIGVIEW-1, SRI-CIPIN-1 and the riders SR-297 and SR-327 changed a screen and were rendered
and looked at before they landed. None waits for the owner's look (his word of 2026-12-24, in the plan). The others change none.

**Identifiers.** The new gaps (SRI-IDEMPOTENCY-1, SRI-HFCOMMIT-1, SRI-CIREPLAY-1, SRI-RESOLUTION-1, SRI-ACCOUNTS-1) and the
decision blocks take the next free numbers when a package starts. SRI-GOSUMDB-1 removed H-3387.

**Not verified,** and left to the builder where it matters:

- Whether any cluster routes one of the address forms of SR-274, and how a real proxy that asks for a certificate behaves
  (SR-275).
- The cost of decoding every record (SR-290). That of the added hashing (SR-279) is measured (Q-STOR-1380).
- Which test fixtures rely on a CI subject without a bundle beyond the ones a search found (SR-266).

**Seen on the way,** not part of any package:

- A copy and a move compose target paths outside the item store's commit, and nothing checks their length: H-5059, which the
  follow-up SRF-COPYPATH-1 mended. A restore brings back paths that were stored before.
- The number of repositories of a project is not bounded: the follow-up SRF-REPOCOUNT-1 takes it.
- Some forms of the UI keep one Idempotency-Key for their whole life, so a corrected form may meet `idempotency_key_reused`. To
  be looked at in the running UI.
- The check of an answer's bytes looks for Quader's own spelling of a token and not for the one of the Hugging Face routes.
  Whether any answer of the management API carries that one was not checked.
- The help text of the column "Signatures" speaks of the installation's scope also for a project's own anchors: the follow-up
  SRF-ANCHORHELP-1 mended it.
