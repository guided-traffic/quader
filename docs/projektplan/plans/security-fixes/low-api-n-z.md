# Security fixes · Low findings · group `api-n-z`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-SETUP-1 | SRL-SNIPPET-1 |
| SRL-SIGLIST-1 | SRL-REPOFILTER-1 |
| SRL-USAGE-1 | SRL-LIMITVIEW-1 |
| SRL-RECENT-1 | SRL-RECENTTRUST-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-090 | The verify snippet of the client setup writes the package name unquoted into a shell command | holds as reported | fix | SRL-SNIPPET-1 |
| SR-091 | Signature list filters tell any signed-in caller whether a repository exists | holds as reported | fix | SRL-REPOFILTER-1 |
| SR-092 | The place filter of the limit blocks tells a project Owner whether a repository of another project exists | holds as reported | fix | SRL-LIMITVIEW-1 |
| SR-093 | A project Owner tells users of the instance from missing ones through the project's usage subject detail | holds as reported | fix | SRL-LIMITVIEW-1 |
| SR-094 | Trust anchors, signer blocks, outbound proxies, repository signing keys and support bundles need no recent sign-in | holds as reported | fix | SRL-RECENTTRUST-1 |
| SR-095 | The cursors of the signature refusal and release lists carry the digest of an entry the caller is not shown | holds as reported | fix | SRL-CURSOR-1 |
| SR-096 | A download start stores the package name and the version without a check of length or characters | holds as reported | ride | SRF-QUEUE-1, landed |

## Packages

### SRL-CURSOR-1: The position marker of a paged list can no longer be read or written by a client, so it reveals nothing about entries you may not see

- **Findings:** SR-095, SR-229, SR-230
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built (the part `api-n-z/SRL-CURSOR-1`):**
  - Rule: only the server reads a list cursor, and it reads only a cursor it wrote for the same filters and sort. Enforced in internal/api/edge, the one place that writes and parses it.
  1. EncodeCursor seals the key values with an authenticated cipher under a key the key ring derives for this purpose (KeyRing.Derive with a purpose string of its own, as wire_files.go derives the listing's); the key's ID stands readable in front, the list's fingerprint is bound data and no longer part of the body. decodeCursor opens it; a cursor that does not open, names a key the ring no longer holds, or was sealed for another fingerprint is 400 invalid_cursor, as every unusable cursor today. One format, no version, the plain shape is not read any more (pre-alpha, no compatibility).
  2. Decision on the cipher: a random nonce per cursor; XChaCha20-Poly1305 from golang.org/x/crypto (already in go.mod), whose nonce needs no count of cursors per key. No cipher of our own.
  3. The key reaches ParseList as an argument together with the configuration, not as package state, so a list without it does not compile; the call sites in internal/api/v1 and internal/api/rawfiles change mechanically. Tests get a fixed key from one helper. Every replica holds the same ring, so a cursor of one replica opens on every other (R-API-010's self-contained cursor stays true).
  4. Nothing changes in the lists themselves: refusalsPage, releasesPage, malwareFindsPage, signatureFindingsPage and the trash lists keep building the position from the last row read; it is no longer readable. Their comments say so.
  5. Out of scope, named in the builder's report: the usage lists (usage_api.go, usagePage) and the upstream catalogue (catalogueCursor) write cursors of their own; the first holds the place of a row the caller was shown, the second is the upstream's position. The HMAC seal inside the file listing's position stays as it is.
- **Where (the part `api-n-z/SRL-CURSOR-1`):** internal/api/edge/list.go (EncodeCursor, decodeCursor, ParseList) and a new file for the seal; internal/api/v1/paging.go and the ParseList call sites; internal/api/rawfiles/index.go; internal/app (the derived key and its wiring); internal/secrets/keyring.go (the comment that lists the purposes); internal/api/v1/conventions_test.go and apitest where a cursor is built by hand
- **Tests (the part `api-n-z/SRL-CURSOR-1`):**
  1. Unit, internal/api/edge: a cursor, base64-decoded, contains none of its key values (a hex digest, a time) and not the fingerprint; it opens with the same query; a changed byte, another filter, another sort, an unknown key ID and a cursor of the old plain shape each answer invalid_cursor; two cursors of the same position differ. Bytes, milliseconds.
  2. No new handler test: that no list's cursor is readable follows from the one encoder, and the walks of the lists are tested already.
  3. Integration: the existing keyset walks (the R-API-010 tests in api, packages, files, transfer, audit, identity, projects, authz, vulnapi, ociremote) pass unchanged, and the existing walk over more than one replica shows that every replica opens the cursor. Nothing added; no leg gains time.
- **Gate (the part `api-n-z/SRL-CURSOR-1`):** api, server, files, transfer, packages, audit, identity, projects, authz, vulnapi, ociremote, signatures, malware, repository, conventions
- **Docs (the part `api-n-z/SRL-CURSOR-1`):** docs/spec/api-and-ui.md R-API-010 (the cursor is sealed with the installation's key; the example; a walk that spans the removal of a key starts again) with one decision block that records the options; docs/spec/architecture.md R-ARCH-021 (the new purpose in the list of derived keys); docs/security/visibility.md and api-edge.md (one sentence each: a cursor shows nothing of a row the caller is not shown, and a client cannot write one); docs/security/data-and-secret-flow.md if it lists the derived keys; docs/developer/http-api.md and audit.md (where they describe the cursor); docs/manual/reference/api.md only if it calls the cursor decodable.
- **Depends on / collides with, by its decider (the part `api-n-z/SRL-CURSOR-1`):** After SRF-FILES-1, SRF-QUEUE-1 and SRF-COPY-1 of the existing plan, which rewrite list handlers and their cursors (internal/api/rawfiles/index.go, internal/api/v1/items_api.go, remote_downloads_api.go, download_syncs_api.go, trash_api.go), and after SRL-SIGLIST-1 (the three signature list files); against every other package that touches a handler of internal/api/v1 the conflict is the one ParseList line and the later landing rebases. It makes the fixes of SR-229 and SR-230 (other group) unnecessary and closes the cursor half of SR-322; a package cut for those is dropped or merged into this one, and SR-280 is read again afterwards.
- **What a user or administrator notices (the part `api-n-z/SRL-CURSOR-1`):** None; the cursor is longer and opaque.
- **What is built (the part `sweeps-scope/SRL-CURSOR-1`):**
  - Rule: a cursor is opaque in fact. Every cursor the edge issues is encrypted and authenticated; only a cursor this installation sealed opens.
  1. internal/api/edge: `EncodeCursor` seals the body it builds today (the sort-key values and the fingerprint) and `ParseList` opens it before the strict parse and the fingerprint check. A cursor that is malformed, was changed, or names a key the ring no longer holds is the existing 400 `invalid_cursor`.
  2. The seal: AES-256-GCM under a key the key ring derives for the purpose "quader list cursor v1" (`KeyRing.Derive`); the active key seals, every key of the ring opens. The nonce is the first 12 bytes of an HMAC-SHA-256 of the body under a second derived key. Decision: deterministic, so the same position gives the same cursor and a list read twice stays byte-equal (the live refresh of R-UI-213 re-reads lists); a repeated nonce can only repeat an identical cursor.
  3. The token stays one base64url string (key id, nonce, ciphertext inside), so URLs and the `Link` header carry it as before. One format, no version field (Q-ARCH-341).
  4. Wiring: `ParseList` takes a value that holds the page sizes and the cursor keys, built once in internal/app for the management API and the `/files/` index. Decision: an explicit parameter, although it touches every call of `ParseList` (67, one token each): R-ARCH-032 allows no package-level key, and a key taken from the request context could be missing unnoticed, which would break paging across replicas. That value has a constructor that requires keys; tests build theirs with a random key.
  5. No list changes: the malware finds, the signature findings, refusals and releases and both trash lists keep building the position from the last row read; the folder listing's own sealed position stays inside the cursor.
  - Not built: binding a cursor to the caller or the path. Confidentiality closes the findings, and a replayed cursor can only carry a position this installation issued for the same filters.
- **Where (the part `sweeps-scope/SRL-CURSOR-1`):** internal/api/edge/list.go and a new cursor.go; internal/api/v1/paging.go and the calls of `ParseList` across internal/api/v1; internal/api/rawfiles/index.go and handler.go; internal/app (the derivation and the wiring, beside the listing's in wire_files.go); internal/api/v1/conventions_test.go (:350-383, which decodes a cursor).
- **Tests (the part `sweeps-scope/SRL-CURSOR-1`):** Unit, internal/api/edge, milliseconds, a few bytes: a round trip; a changed byte, a foreign key and a key gone from the ring answer `invalid_cursor`; equal input gives an equal cursor; the decoded token contains none of the key values. Unit, internal/api/v1/conventions_test.go: the cases of R-API-010 rewritten for the sealed form (another fingerprint refused, the old plain JSON form refused). Unit, internal/api/v1: one page of the malware finds over three rows, the last one hidden: the cursor contains neither its digest nor its time and the next page continues after it. The trash lists need no case of their own: they issue their cursor through the same function. No new integration case; the paging cases of the areas run through the real key ring. Added CI time: under a second.
- **Gate (the part `sweeps-scope/SRL-CURSOR-1`):** conventions, api, files, search, malware, signatures, transfer
- **Docs (the part `sweeps-scope/SRL-CURSOR-1`):** docs/spec/api-and-ui.md R-API-010 (a cursor is sealed, what a client may assume, the restart after a key left the ring) and a decision block with the options; docs/spec/storage.md Q-STOR-62 (a pointer: the edge now seals every cursor) and R-STOR-022, R-STOR-023; docs/spec/malware-scanning.md R-MAL-022; docs/security/api-edge.md (the mechanism) and docs/security/data-and-secret-flow.md (the derived key's purpose); docs/developer/http-api.md, docs/developer/secrets.md, docs/developer/files.md.
- **Depends on / collides with, by its decider (the part `sweeps-scope/SRL-CURSOR-1`):** After SRF-QUEUE-1 (internal/api/v1/remote_downloads_api.go, download_syncs_api.go, upstream_catalogue_api.go: it reworks paging there and this package edits the same calls). Not beside any other package that edits list handlers in internal/api/v1; a package that landed earlier is rebased over. The package another group cuts for SR-095 needs no code once this has landed.
- **What a user or administrator notices (the part `sweeps-scope/SRL-CURSOR-1`):** None for a person. A script that decoded cursors no longer can. When the key that sealed a cursor has left the key ring, the list is started again.
- **Lands after:** SRL-REPOFILTER-1, SRL-LISTTEXT-1
- **Shares files with** (not built side by side): SRF-COPY-1, SRL-FINDS-1, SRL-ACTORNAMES-1, SRL-UPSTREAMADDR-1, SRL-OWNERORACLE-1, SRL-CLEANVIEW-1, SRL-ORIGIN-1
- **Settled across the groups (this holds where it differs from the points above):** One seal in internal/api/edge, built once. Where the parts differ: (1) Cipher: AES-256-GCM with sweeps-scope's deterministic nonce (the first 12 bytes of an HMAC-SHA-256 over the body under a second derived key), not XChaCha20-Poly1305. Checked in the tree: every other seal is AES-256-GCM (internal/secrets/keyring.go, session_seal.go, internal/auth/registrytoken/token.go, internal/auth/oidc/flowcookie.go) and nothing imports chacha20poly1305, so no second cipher enters; the derived nonce answers api-n-z's reason for XChaCha (no count of random nonces per key), and equal positions keep giving equal cursors, which internal/api/v1/conventions_test.go compares today. (2) The fingerprint stays inside the sealed body and is compared after the open (sweeps-scope). It is not bound data beside a nonce derived from the body alone (api-n-z's form): one position under two filters would then meet one nonce with different bound data, which GCM must never see. Only the key ID stands readable in front. (3) Both agree: the keys come from KeyRing.Derive under purposes of their own (distinct from items.CursorKeyInfo), reach ParseList as an explicit value built once in internal/app (67 call sites, one token each), a cursor that does not open or names a key the ring no longer holds is 400 invalid_cursor, one format without a version, the plain shape is no longer read. (4) api-n-z's edge of the scope holds and is named in the report: the usage lists (usagePage) and the upstream catalogue write cursors of their own and are not sealed here; the HMAC seal inside the file listing's position stays. (5) Not built: binding a cursor to the caller or the path. Closes SR-095, SR-229, SR-230 and the cursor half of SR-322; SR-280 is read again afterwards. Gate: the union of both lists (api, server, files, transfer, packages, search, audit, identity, projects, authz, vulnapi, ociremote, signatures, malware, repository, conventions).
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-095** (holds as reported): The cursors of the signature refusal and release lists carry the digest of an entry the caller is not shown

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: every list cursor is encrypted, in the one place that writes it | EncodeCursor and decodeCursor of internal/api/edge encrypt the JSON with an authenticated cipher under a key derived from the key ring for this purpose (as wire_files.go derives the listing's key), the key's ID in front and the list's fingerprint as bound data. The key is the same on every replica. A cursor of a key that left the ring answers 400 invalid_cursor, as any unusable cursor does today. | Nothing for a user or a client: the cursor is documented as opaque and grows by some 40 characters. A walk that spans the removal of an old key starts again. | No list has to know whether its last row was hidden, so SR-095, SR-229, SR-230 and the next list are closed together and stay closed. A client can no longer write a cursor of its own (most of SR-280). | R-API-010 is rewritten (it describes readable base64), ParseList and its about 50 callers get the key passed in, and tests that build a cursor by hand change. |
  | B: encrypt only in the lists that hide rows | One helper in internal/api/v1 with the same cipher, called by the refusals, the releases, the findings, the malware finds and the two trash lists. | None. | Five or six places and one key, no change of the shared parser. | Every new list has to remember it, and no test can tell that a list hides rows after its read. |
  | C: document it | A gap on docs/security/visibility.md: a caller who reads a repository in part can read the digest and time of hidden refusals and finds out of a cursor. | None. | No code; reading only parts of a repository is rare, and a digest alone opens nothing. | The gap also covers the finds of the malware scan and grows with every such list. |

  **Chosen:** Package SRL-CURSOR-1, the pre-assessment's option A: every cursor EncodeCursor writes is encrypted and
  authenticated in internal/api/edge with a key derived from the key ring for this purpose, the key's ID in front and the list's
  fingerprint as bound data; decodeCursor opens only what the server sealed for the same filters and sort, anything else is 400
  invalid_cursor. No list has to know whether its last row was hidden.

  **Why:** The rule sits where the cursor is written and needs no judgement per list, so the next list that drops rows after its
  read is covered without anybody remembering it; option B needs that memory in six places today and no test can check it. The
  same change closes SR-229 and SR-230 and keeps a hand-made cursor away from the SQL casts of SR-322. R-API-010 calls the
  cursor opaque already and no client reads it.

  **Checked in the code by the decider:** Read refusalsPage (signatures_gate_lists.go:103-133) and releasesPage
  (signatures_gate_releases.go:158-203): the cursor is built from the last row the store read (time, repository ID, hex SHA-256
  of the artifact) before the rows the caller may not see are dropped; the comments say so on purpose. EncodeCursor
  (internal/api/edge/list.go) is base64url of plain JSON. The pre-assessment's two corrections of the report hold: the seal of
  the file listing (internal/items/cursor.go:36-58) is an HMAC beside a readable id ('A client can read the id'), so copying it
  would not hide a digest; and reading on until a shown row is bounded and can end on a hidden one. The same construction stands
  in malwareFindsPage and signatureFindingsPage (SR-229) and the trash lists (SR-230). The key ring already derives a key per
  purpose (secrets.KeyRing.Derive, used at internal/app/wire_files.go:103), and only internal/api/v1 and internal/api/rawfiles
  call edge.ParseList. Not every nextCursor goes through EncodeCursor: the usage lists (usage_api.go:981) and the upstream
  catalogue (catalogueCursor) write their own.

  **SR-229** (holds as reported): The cursors of the malware finds and of the signature findings carry the position of a hidden entry

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: seal every list cursor in one place | EncodeCursor and decodeCursor of the edge encrypt the body with a key derived from the key ring for this purpose, authenticated, with a nonce derived from the content so that equal pages stay byte-equal. A cursor that does not open is the 400 invalid_cursor of today. | Nothing visible; a cursor is documented as opaque. After its key leaves the ring a client starts the list again. | One place closes SR-229 and SR-230 and every later list; no list has to remember a rule; it follows the folder listing. | Touches the shared list code and Q-ARCH-341's format; the convention test that decodes a cursor must change. |
  | B: seal only hidden positions | These lists seal the position when the last row read is hidden. | Nothing visible. | Smaller change per list. | At least four places today, and each new list must remember it; that is how this finding arose. |
  | C: continue from the last shown row | The cursor names only shown rows. | Long hidden runs are read again on each page, or a page never advances. | No cryptography. | Unbounded repeated reads; Q-STOR-62 rejected this. |
  | D: no code, document as a gap | State it at R-API-010. | Nothing changes. | No work. | Leaves SR-230's operation IDs readable as well. |

  **Chosen:** Package SRL-CURSOR-1, option A: every cursor the edge issues is encrypted and authenticated in `EncodeCursor` and
  opened in `ParseList`, under a key the key ring derives for this purpose. A cursor that does not open is today's 400
  `invalid_cursor`.

  **Why:** A digest in a client-held cursor can only be hidden by encrypting it, and one place closes this finding, SR-230,
  SR-095 and every later list; per-list sealing is how the class arose. Continuing from the last shown row was rejected by
  Q-STOR-62 for its cost.

  **Checked in the code by the decider:** `malwareFindsPage` (internal/api/v1/malware_api.go:380-420) and
  `signatureFindingsPage` (signatures_findings.go:100-131) build the cursor from the last row read before the hidden rows are
  dropped; `ListQuery.EncodeCursor` (internal/api/edge/list.go:222) is base64url of plain JSON. `refusalsPage`
  (signatures_gate_lists.go:118-124) and the release list (signatures_gate_releases.go:190-197) do the same (SR-095 of another
  group). List answers are `no-store` and carry no ETag over the body (handlers.go:486). The pre-assessment is wrong on one
  point: the folder listing does not hide its hidden position, it authenticates it; the id stays readable
  (internal/items/cursor.go:38-56, an HMAC). That is enough for a row id, not for a digest, so this needs encryption and follows
  option (b) of Q-STOR-62, not the code that exists. Also checked: R-ARCH-032 refuses package-level pointers, so the key cannot
  be a package variable; `ParseList` has 67 call sites in 40-odd files; the Bastion has its own cursor
  (internal/bastion/iface/cursor.go) and does not use this one. Not checked: how common a caller with a partial read scope is.

  **SR-230** (holds as reported): The cursors of the trash lists carry the id and time of a deletion the caller is not shown

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: seal every list cursor in one place | The same change as SR-229: the edge encrypts and authenticates the cursor's body. | Nothing visible to a user or client. | Closes this with no change in the trash code; the operation ID cannot be guessed otherwise. | Shared list code is touched. |
  | B: seal in the trash listings only | The two listings seal their positions with the folder listing's key and helper. | Nothing visible. | Smaller, and can land alone. | Leaves SR-229's lists and later ones as they are. |
  | C: no code, document as a gap | State it at R-STOR-022. | Nothing changes. | No work. | With SR-185 open it reveals a hidden repository's name. |

  **Chosen:** Package SRL-CURSOR-1: closed by the edge's sealed cursor with no change in the trash code.

  **Why:** The same change as SR-229. SR-185 stays its own group's to fix; with a sealed cursor the id it needs can no longer be
  read here.

  **Checked in the code by the decider:** `TrashOperations` and `TrashEntries` (internal/files/trash.go:83-175) read up to
  `trashScanRounds` rounds and set `Next` to the last row read when the rounds are used up; `trash_api.go:84` writes its time in
  microseconds and its UUID, `:199` the entry's id, into the plain cursor. Both lists are `authenticated: true`. The
  pre-assessment is right. Not checked by me: that a restore or removal by that id answers 403 with the repository's name
  (SR-185, another group).


### SRL-LIMITVIEW-1: A project Owner reads of the download limits and the usage pages only what concerns the own project, and can no longer find out which users, CI projects, projects and repositories exist outside it

- **Findings:** SR-092, SR-093, SR-227, SR-228
- **Size:** M (up to a day)
- **Wave:** 2
- **What is built (the part `api-n-z/SRL-USAGE-1`):**
  - Rule: an Owner without the capability learns only about the own project; a place or a subject outside it answers the same whether it exists or not.
  1. Blocks (SR-092). placeParam is split into a parse that returns the project key of project:<key> or repository:<project>/<key> (422 for another form) and the resolution. ListLimitBlocks answers today's 403 ('An Owner reads the blocks of its own project only.') when the caller neither holds limits:read nor owns that project, before Repos or Projects is asked. Inside the own project a missing repository is still a 404; a holder of limits:read sees no change.
  2. Subject detail (SR-093). The unused '_ bool' of subjectDetail becomes the decision 'the caller is an Owner without usage:read' (GetProjectUsageSubject asks s.holds for usage:read; GetUsageSubject passes false). For such a caller: a 404 of subjectOfParam, and a subject of any kind for which Usage.Subjects(Period30d, the project's scope, its kind, its ref) returns no row of that kind and ref, answer the same 404 with one sentence that names 30 days. The caller's own user is exempt. Decision: 30 days because it is the longest period the project's list offers, read with the list's own function, so every row of the list opens in every period; the report's reuse of ownerSeesSubject (24 hours) would break the 30-day view. Decision: every kind, not a list of kinds.
  3. ownerSeesSubject and ownerUnseenSubject of the explanation keep their 24 hours (R-LIM-035) and are not changed.
- **Where (the part `api-n-z/SRL-USAGE-1`):** internal/api/v1/usage_api.go (placeParam, ListLimitBlocks, GetProjectUsageSubject, subjectDetail, a second not-found sentence beside ownerUnseenSubject); api/openapi.yaml (the 403 of listLimitBlocks and the 404 of getProjectUsageSubject in their descriptions)
- **Tests (the part `api-n-z/SRL-USAGE-1`):**
  1. Unit, internal/api/v1, ListLimitBlocks with fakes as TestR_LIM_015 sets them up (Store: &store.Store{}, Engine: &limits.Engine{}, a fake ProjectAccess): an Owner of project a without limits:read asks place=repository:b/missing, repository:b/existing, project:b and project:missing; the four answers are the same 403 and the fake Repos and Projects were not called; repository:a/missing is 404; a place of another form is 422. Bytes, under 10 ms.
  2. Unit, internal/api/v1, GetProjectUsageSubject as an Owner without usage:read with fake Principals and CI and a usage.Reader over a runner that is not PostgreSQL's (it reads no rows): user/<existing> and user/<unknown> give the same 404 body, ci/<known issuer>:1 and ci/<unknown>:1 as well, the Owner's own user gives 200. Bytes, milliseconds.
  3. Integration, test/integration/limits, two subtests inside TestR_LIM_035_AnOwnersExplanationTellsNoRoleOfAnotherUser on the stack it already starts: after the reader's download the Owner's detail of user/reader is 200; a subject whose only usage row is three days old (one inserted row) opens with 200 while its explanation stays 404. JSON and one row, no further download; under half a second added to the leg limits.
- **Gate (the part `api-n-z/SRL-USAGE-1`):** limits, api, conventions
- **Docs (the part `api-n-z/SRL-USAGE-1`):** docs/spec/usage-and-limits.md: R-LIM-033 (the blocks decide on the project before the place is looked up), R-LIM-034 (an Owner's detail opens for a subject its project's usage of the last 30 days shows; any other name answers the same 404), one decision block for the 30 days; docs/security/usage-and-limits.md: what an Owner learns of subjects and places outside the project; docs/developer/usage-and-limits.md; docs/manual only where it describes the Owner's usage page (one sentence).
- **Depends on / collides with, by its decider (the part `api-n-z/SRL-USAGE-1`):** No package of the existing plan touches internal/api/v1/usage_api.go. Collides with whatever package another group cuts for SR-228 (ownerSeesSubject, kind ci) and SR-270 in the same file: one builder at a time, or one package.
- **What a user or administrator notices (the part `api-n-z/SRL-USAGE-1`):** An Owner who names a place or opens a subject outside the own project gets one answer whether it exists or not. Every row of the project's usage list still opens.
- **What is built (the part `sweeps-scope/SRL-LIMITS-1`):**
  1. Profiles: `profileRep` answers `usedBy`, `createdBy` and `updatedBy` null unless the caller holds `limits:read` on the installation; `ListLimitProfiles` and `answerProfile` ask once per answer. Key, name, description, figures and version stay for an Owner. `usedBy` becomes nullable in the schema and in the web type; the administrator's tab, the only reader, sits behind `limits:read`.
  2. Explanation: `ownerSeesSubject` applies its test to `KindCI` too: without `limits:read` a CI project is explained only when it used the repositories of the Owner's project in the last 24 hours, else `ownerUnseenSubject()`. Decision: the 404, not an answer without the name, because the explanation also renders the matched rules, whose `who` can name the same project.
- **Where (the part `sweeps-scope/SRL-LIMITS-1`):** internal/api/v1/limits_api.go (`profileRep`, `ListLimitProfiles`, `answerProfile`), internal/api/v1/usage_api.go (`ownerSeesSubject`), api/openapi.yaml (`LimitProfile.usedBy`, the two descriptions), web/src/app/api/limits-types.ts and features/limits/limits-profiles-tab.ts (the type and a null guard, nothing rendered differs).
- **Tests (the part `sweeps-scope/SRL-LIMITS-1`):** Unit, internal/api/v1, milliseconds: `profileRep` with and without `limits:read`; `ownerSeesSubject` for a CI subject with and without usage in the project, on the fake usage reader. Integration, area `limits`, two assertions in the existing test/integration/limits/explain_owner_test.go: an Owner explains a CI project that downloaded from its repository (200 with the path) and one that did not (404, no path); and the Owner's profile list has `usedBy` null. Data: usage rows of the fixtures, no artifact; about one second.
- **Gate (the part `sweeps-scope/SRL-LIMITS-1`):** limits, api, conventions
- **Docs (the part `sweeps-scope/SRL-LIMITS-1`):** docs/spec (the download limits page): R-LIM-031 (what an Owner reads of a profile), R-LIM-035 (the bound holds for a CI project too), R-API-082; docs/security/usage-and-limits.md; docs/developer/usage-and-limits.md; docs/manual/administer/download-limits.md if it describes the Owner's view.
- **Depends on / collides with, by its decider (the part `sweeps-scope/SRL-LIMITS-1`):** None of the queue by file. SRF-EXPLAIN-1 changes internal/authz/explain_service.go, another explanation. The package another group cuts for SR-085 (a rule's `who`, internal/api/v1/limits_api.go) changes the same file elsewhere: not side by side.
- **What a user or administrator notices (the part `sweeps-scope/SRL-LIMITS-1`):** A project Owner's API answers carry no installation-wide use counts and no administrators' names for a profile, and an Owner cannot explain the limits of a pipeline that has not used the project in the last 24 hours. No screen changes.
- **Lands after:** SRL-LIMITRULES-1
- **Shares files with** (not built side by side): SRL-LISTTEXT-1
- **Settled across the groups (this holds where it differs from the points above):** One rule in internal/api/v1/usage_api.go and limits_api.go: without limits:read (usage:read for the subject detail) an Owner learns only about the own project, and what lies outside answers the same whether it exists or not. Where the parts differ: (1) ownerSeesSubject. api-n-z leaves it alone, sweeps-scope widens it; sweeps-scope holds: KindCI joins its test, and the window stays 24 hours (R-LIM-035), which is what api-n-z meant to keep. (2) Windows, settled: the explanation 24 hours with its sentence (ownerUnseenSubject); the subject detail 30 days for every kind of subject (api-n-z), read with the helper SRL-LIMITRULES-1 builds, and a sentence of its own that names 30 days. Each window is that of the list in which the Owner already sees the subject, so every row of a list opens; a rule may therefore name a CI project whose explanation answers 404 after a day without use, and the 404's sentence says why. (3) Answers: a place outside the own project is today's 403 before Repos or Projects is asked (blocks); a subject the project does not know is 404; the caller's own user is exempt. (4) Profiles: usedBy, createdBy and updatedBy are null without limits:read, usedBy nullable in the schema. Gate: limits, api, conventions.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-092** (holds as reported): The place filter of the limit blocks tells a project Owner whether a repository of another project exists

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: decide on the project before looking anything up | placeParam is split: the first part reads the project key out of project:<key> or repository:<project>/<key> (422 for another form), then ListLimitBlocks refuses with today's 403 when the caller neither holds limits:read nor owns that project, and only then the place is resolved. | An Owner who names a place outside his project gets the same 403 whether it exists or not. In his own project a missing repository is still a 404. Nothing changes for a holder of limits:read. | The order ExplainLimits already has and R-LIM-033 describes. A few moved lines. | Nothing found. |

  **Chosen:** Package SRL-USAGE-1. placeParam is split: the first half only parses the place into its project key (422 for
  another form); ListLimitBlocks then answers today's 403 when the caller neither holds limits:read nor owns that project; only
  after that the place is resolved.

  **Why:** It is the order ExplainLimits has in the same file and R-LIM-033 describes; a few moved lines, no new rule.

  **Checked in the code by the decider:** Read internal/api/v1/usage_api.go: ListLimitBlocks (:181-197) calls placeParam first
  and checks s.owns(project) only on its success; placeParam (:146-164) resolves repository:<p>/<k> with l.Repos.ByName and
  returns its not-found error, and project:<key> through ownerPlaces (:116-119), which calls l.Projects first. LimitsServices
  documents Projects as answering NotFound for a missing key (limits_api.go:54), and internal/app/wire_limits.go:117 wires it; I
  did not read the project store below it. ExplainLimits (:449-456) checks ownership before any lookup. The operation declares
  projectRole: owner without a project. The pre-assessment is right, including the confirmed suspicion for project:<key>.

  **SR-093** (holds as reported): A project Owner tells users of the instance from missing ones through the project's usage subject detail

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: an Owner sees the detail of a subject his project's usage shows | The dead parameter becomes the decision. For a caller without usage:read, an error 404 of subjectOfParam and a subject of any kind without a row in the project within the longest period the list offers (30 days, one Usage.Subjects read with the project's scope and the subject) answer the same 404. The Owner himself is exempt, as in the explanation. The sentence names 30 days. ownerSeesSubject takes the kinds user, technicalToken and ci in the explanation, with its 24 hours as R-LIM-035 says. | Every row of the project's usage list still opens, in every period, also with the period switched to one without downloads. A hand-typed address of somebody who never used the project says that no such subject used it. | The bound is exactly what the list already shows, so no page of the UI breaks. One rule for both operations closes SR-228 with it. | One more read of the usage store for an Owner without usage:read, on a page that already makes five. |
  | B: reuse ownerSeesSubject unchanged (the report's fix) | Call it after subjectOfParam and map the 404. | A row of the 30-day list whose subject was idle for a day opens to a 404. | Three lines. | Breaks the 30-day view of the Owner's own project. |

  **Chosen:** Package SRL-USAGE-1. A variant of option A, simpler: for a caller without usage:read the project's detail opens
  only for a subject the project's usage list can show. In subjectDetail the dead parameter becomes that decision: a 404 of
  subjectOfParam, and a subject of ANY kind without a row from Usage.Subjects(Period30d, the project's scope, its kind, its
  ref), answer the same 404 ('No subject of this name used the repositories of this project in the last 30 days.'). The caller's
  own user is exempt. ownerSeesSubject of the explanation is not changed here; its kind ci is SR-228 of another group.

  **Why:** The bound is read with the same function the list uses, so list and detail cannot disagree, and one rule for every
  kind needs no list of kinds to keep right. It costs one more read for an Owner without usage:read on a page that makes five.

  **Checked in the code by the decider:** Read GetProjectUsageSubject (usage_api.go:1401-1412), subjectDetail (:1421-1441, last
  parameter an unused '_ bool'), subjectOfParam (:283-330: a user by name in the whole installation, 404 'No user has this
  name.'; a CI issuer by name) and detail (:1189-1281), which also answers the budgets resolved on the subject's role and groups
  where it has places. Nothing asks whether the subject used the project. The pre-assessment's objection to the report's fix is
  right: ownerSeesSubject asks Usage.Places, which reads 24 hours (internal/limits/usage/read.go:186-194), while the project's
  list offers the period 30d (Period.Window, read.go:25-32), so rows of that list would open to a 404. I also checked that the
  web UI links to the project's detail only from a row of that list (web/src/app/features/usage/usage-overview.ts:410), so a
  bound equal to the list breaks no page. usage.Reader returns no rows for a transaction that is not PostgreSQL's
  (read.go:85-91), which makes the two-404 case testable as a unit.

  **SR-227** (holds as reported): The profiles of the download limits show a project Owner installation-wide use counts and administrators

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: installation facts only for limits:read | usedBy, createdBy and updatedBy are null unless the caller holds limits:read on the installation; an Owner still gets the profile's name and values. | An Owner can pick a profile as today; the count and names are absent. | A few lines in one function; the UI does not use the fields for an Owner. | usedBy becomes nullable in the schema. |
  | B: count only the Owner's project | usedBy counts the rules of the caller's own project. | An Owner sees a number that fits their view. | More informative. | Needs a project in the request and another query for a number nobody asked for. |
  | C: no code, document as a gap | State it at R-LIM-031. | Nothing changes. | No work; the leak is small. | The fix is about as cheap as the note. |

  **Chosen:** Package SRL-LIMITS-1, option A: `usedBy`, `createdBy` and `updatedBy` are null unless the caller holds
  `limits:read` on the installation (`s.holds`, asked once per answer). `usedBy` becomes nullable in the schema and in the web
  type; the administrator's tab keeps its numbers.

  **Why:** A few lines in one function; an Owner needs key, name, description and figures to pick a profile, and no screen loses
  anything. Counting only the Owner's own project would need a second query for a number nobody asked for.

  **Checked in the code by the decider:** `profileRep` (internal/api/v1/limits_api.go:149-156) always sets `usedBy` (from
  `ProfileUsage`, installation-wide), `createdBy` and `updatedBy`; `ListLimitProfiles` (:172) and `answerProfile` (:256) answer
  with it. The declarations are `limits:read` with `projectRole: owner`, and `projectRoleAdmits` admits an Owner of any project
  when the operation names none (authorize.go:623-637). The only screen that reads `usedBy` is the administrator's tab
  (limits-profiles-tab.ts:20-21), whose area is guarded by `limits:read` (limits.routes.ts:4-5). The pre-assessment is right.

  **SR-228** (holds as reported): The limits explanation resolves the path of any CI project for a project Owner

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: bound CI subjects too | ownerSeesSubject applies its existing test (the subject was seen in the Owner's project within the window) to KindCI as well; otherwise the same 404. | An Owner can explain the limits of pipelines that used their project, as the UI does today. Others are not found. | One more kind in an existing check; exactly what R-LIM-035 says. | An Owner cannot look up a pipeline before its first request. |
  | B: answer without the name | Keep the answer and omit projectPath and issuer for an unseen subject. | An Owner can still compute limits for any ID. | Allows a look ahead. | A second behaviour beside users and tokens, and the answer still differs. |
  | C: no code, document as a gap | State it at R-LIM-035. | Nothing changes. | No work. | The spec already promises the opposite and the fix is a line. |

  **Chosen:** Package SRL-LIMITS-1, option A: `ownerSeesSubject` applies its existing test to `KindCI` as well: an Owner without
  `limits:read` explains a CI project only when it used the repositories of the Owner's project in the last 24 hours; otherwise
  the same 404 as for an unknown subject.

  **Why:** One more kind in an existing check, exactly what R-LIM-035 says, and the 404 also closes the path through the matched
  rules' names.

  **Checked in the code by the decider:** `ownerSeesSubject` (internal/api/v1/usage_api.go:489-507) returns nil for every kind
  but user and technical token; `subjectOfParam` (:307-316) accepts `ci/<issuer>:<any id>` and the answer's `subject` carries
  `projectPath` through `subjectRep` and `ciNames` (limits_names.go:52-64, :85-87). The usage rows hold CI subjects under the
  same reference `<issuer ID>:<project ID>` (`ciSuggestions`, usage_api.go:627-650, reads them with `subjectRep`), so the
  existing test `Usage.Places` works for the kind as it is. R-LIM-035 states the bound. The pre-assessment is right. One thing
  it did not weigh: an explanation also renders the rules that matched, whose `who` can name the same CI project, so answering
  without the subject's name (its option B) would not be enough.


### SRL-RECENTTRUST-1: Adding a trust anchor, lifting a signer block, changing an outbound proxy and creating or importing a signing key ask for a recent sign-in

- **Findings:** SR-094
- **Size:** M (up to a day)
- **Wave:** 2
- **What is built:**
  - Rule (R-API-007, extended by one row): a write through a session that makes Quader or its clients trust a signer or a key they did not trust, or that names the host every remote's traffic goes through, needs a recent sign-in. The shared authorization step enforces it wherever the document carries the mark; no handler changes.
  1. x-quader-recent-auth: true on createSignatureAnchor, updateSignatureAnchor, createProjectSignatureAnchor, updateProjectSignatureAnchor, deleteSignatureBlock, createOutboundProxy, updateOutboundProxy, createNextSigningKey, createTerraformSigningKey. The mark is on the whole operation (updateSignatureAnchor also asks for a change of title).
  2. Not marked, each with its reason written in the classification test: deleteSignatureAnchor, deleteProjectSignatureAnchor and createSignatureBlock (they narrow, and a block must be quick in an incident), countSignatureImpact (stores nothing), deleteOutboundProxy (refused while a remote names it; a default falls back to the configured path), promoteSigningKey (the next key is signed with or served since its create, so a promote hands a stolen session nothing), putLogLevelOverride and deleteLogLevelOverride (end by themselves, needed during a fault), createSupportBundle and downloadSupportBundle (a read of what the administrator reads anyway; a browser download cannot answer a 401 with a dialog). Decision against the report and the pre-assessment for promote; decision for the proxies on the precedent of R-REPO-073 (an address that redirects traffic).
  3. recent_auth_membership_test.go: the family security-settings:write joins the closed families, and every write under /api/v1/system/outbound-proxies is classified by path, so a new write there fails until it is filed as widening or not; the two key creates stand in the widening table. TestR_API_007_DocumentDeclaresRecentAuth lists the nine new ids. The other signing-key acts (retire, reinstate, resign, the Terraform promote) belong to SR-255 and are not classified here.
  4. Web UI: the anchor dialog (installation and project), the outbound proxy editor and the two key dialogs keep a draft on 401 reauthentication_required with the shared DraftStore and fill the form again after the sign-in, as signing-dialogs.ts does. A draft holds public input only: an anchor's title, note, kind, scope and public material; a proxy's name, address, user name, bypass list and default scopes; a key dialog's choice between generate and import. Never a proxy's password, a private key or a passphrase (R-UI-043, Q-SIG-174). Lifting a block has no input; its confirmation is clicked again.
  5. Renders before it lands (rule 11): the three restored forms, both schemes, wide and narrow, realistic data; not committed.
- **Where:** api/openapi.yaml (nine marks, the embedded copy and docs/developer/api-operations.md follow); internal/api/v1/recent_auth_membership_test.go, recent_auth_test.go; web/src/app/shared/signatures/anchor-dialog.ts, web/src/app/features/settings/outbound-proxy-editor.ts and outbound-proxy-model.ts, web/src/app/features/repositories/repository-signing-keys.ts and terraform-signing-keys.ts, their spec files
- **Tests:**
  1. Unit, internal/api/v1: the existing classification test with the wider families and the existing loop of the shared step (a stale session gets 401 reauthentication_required, a token is not asked) over the nine operations. The document and the shared step only; a few milliseconds per operation.
  2. Web unit specs, one per form in the existing spec files (signature-settings.spec.ts, outbound-proxies.spec.ts, the repositories' key specs): a save answered with 401 reauthentication_required keeps the draft, opening the form again fills it, and the stored draft holds no password, private key or passphrase. Fakes, milliseconds each.
  3. No new integration test and no client: the integration suites call these operations with tokens or fresh sessions.
- **Gate:** api, signatures, repokeys, terraformlocal, tfprovider, conventions; the web gate (unit specs, ui-states, the render checks)
- **Docs:** docs/spec/api-and-ui.md R-API-007 (rows Signatures, Outbound proxies and Signing keys, and one sentence naming what is deliberately not marked) with one decision block; docs/spec/signatures.md R-SIG-021 (the row 'Write an anchor…' says which writes need a recent authentication); docs/spec/repositories-and-proxy.md at R-REPO-037 (outbound proxies) and R-REPO-080 (the next key), docs/spec/formats/terraform.md at the signing key; docs/security/artifact-signatures.md, repository-signing-keys.md, egress.md and login-and-sessions.md (one sentence each); docs/developer/http-api.md if it lists the marked families; docs/manual: the pages on trust anchors, outbound proxies and repository signing keys say that the sign-in may be asked for.
- **Depends on / collides with, by its decider:** No package of the existing plan touches these files except api/openapi.yaml (several packages, separate places; the later landing rebases). It is the base of whatever package another group cuts for SR-251, SR-252, SR-253, SR-255 and SR-327: same table of R-API-007, same classification test, same mark; build them as one package or this one first.
- **What a user or administrator notices:** The dialog 'Confirm it is you' appears before these nine acts when the sign-in is older than the recent-sign-in window; after the sign-in the form is filled as it was, except a proxy's password and an imported private key. Tokens, pipelines and the Terraform provider are not asked.
- **Shares files with** (not built side by side): SRL-TFKEY-1, SRL-CREDHOST-1, SRL-RECENTREPO-1
- **Settled across the groups (this holds where it differs from the points above):** No merge (with SRL-RECENTSET-1 it would be two days); it lands first and SRL-RECENTSET-1 builds on its two test tables. Settled between the groups, who each made their choice depend on the other: the key acts end alike by one rule, the act that makes a key trusted asks. Marked: createNextSigningKey and createTerraformSigningKey (here), reinstateSigningKey (SRL-RECENTSET-1). Not marked, with the reason written in the classification test: promoteSigningKey and promoteTerraformSigningKey (the next key signs or is served since its create; checked for Terraform in internal/formatdata/terraform/rotation.go: every publish signs with both keys from the create on), retire and re-sign.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-094** (holds as reported): Trust anchors, signer blocks, outbound proxies, repository signing keys and support bundles need no recent sign-in

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: mark what widens trust, and make the question unavoidable | The mark goes on: create and update of an anchor (installation and project), delete of a signer block, create and update of an outbound proxy, create and promote of a repository's next signing key, and the same acts of a Terraform key. The classification test takes the writes of settings:write, security-settings:write, endpoints:write, vulnerabilities:triage and the key operations, each filed as widening or not with its reason, so a new write cannot be added unclassified. Not marked, with the reason in the test: deleting an anchor and creating a block (they narrow, and a block must be quick in an incident), log levels (needed during maintenance, end by themselves), support bundles (a read by the administrator, redacted). The table of R-API-007, R-SIG and the operations table follow. The forms keep their public input as a draft over the sign-in (Q-SIG-174), never a password or a private key. | An administrator whose sign-in is older than an hour is asked by the existing dialog before such a change and comes back to the form. A proxy's password or an imported private key is entered again. Tokens, pipelines and the Terraform provider are not asked. | R-API-007 already states the rule; the instance switch beside the anchors asks and the anchors do not. The test keeps the class closed. | Several dialogs have to keep a draft, which is the larger part of the work and needs renders. |
  | B: mark everything the report lists | As A, plus log levels, both support bundle operations, deleted anchors and new blocks. | The question also comes when a signer is blocked in a hurry, when logs are raised during a fault, and on a browser's download link, which cannot answer a 401 with a dialog. | No case to argue about. | Asks where nothing is widened; the GET would be the first marked read. |
  | C: document it | A gap on docs/security/login-and-sessions.md that names the unmarked operations. | None. | No work, and H-18 limits what the mark is worth. | The rule stays arbitrary: the weaker sibling asks, the stronger does not. |

  **Chosen:** Package SRL-RECENT-1. Marked with x-quader-recent-auth: createSignatureAnchor, updateSignatureAnchor,
  createProjectSignatureAnchor, updateProjectSignatureAnchor (a signer counts as verified), deleteSignatureBlock (a blocked
  signer counts again), createOutboundProxy, updateOutboundProxy (names the host that carries every remote's traffic, as
  R-REPO-073's address), createNextSigningKey, createTerraformSigningKey (may import a key the caller holds, which clients are
  then handed). Not marked, each with its reason in the classification test: deleting an anchor and creating a block (they
  narrow, and a block must be quick in an incident), countSignatureImpact (stores nothing), deleteOutboundProxy (refused while a
  remote names it), promoteSigningKey (the key is published since its create), log-level overrides (end by themselves) and
  support bundles (a read, and a browser download cannot answer a 401). The classification test closes the family
  security-settings:write and the writes under /system/outbound-proxies. The forms keep their public input as a draft over the
  sign-in, never a password, private key or passphrase (Q-SIG-174).

  **Why:** R-API-007 already states the rule and its table has grown by the development agent's decisions; today the weaker
  sibling (the project-anchors switch) asks and the anchor itself does not. Not the owner's choice: no rule of his is narrowed,
  a token is never asked, and the question appears only after the recent-sign-in window. Option B would ask where nothing is
  widened; documenting it would leave the rule arbitrary.

  **Checked in the code by the decider:** Parsed api/openapi.yaml: createSignatureAnchor, updateSignatureAnchor,
  deleteSignatureAnchor, the three of a project, createSignatureBlock, deleteSignatureBlock, the three outbound-proxy writes,
  the eight repository and Terraform signing-key writes, both log-level writes and the support-bundle operations carry no
  x-quader-recent-auth; updateSignatureSettings and the six writes of the signing identity do. recent_auth_membership_test.go
  closes only the families identities, roles, policies, projects and ci. docs/spec/signatures.md:1097 names the recent sign-in
  for the switch only, and Q-SIG-39 does not discuss it. Every extension of R-API-007's table so far was decided by the
  development agent (docs/decisions.md, Q-API-40, Q-API-350, Q-AUTHZ-281, Q-SIG-174), and R-REPO-073 already marks a write
  because it redirects upstream traffic. In the UI the dialog opens centrally (core/http/interceptors.ts:173), the sign-in is a
  redirect, and only signing-dialogs.ts keeps a draft over it; anchor-dialog.ts, outbound-proxy-editor.ts,
  repository-signing-keys.ts and terraform-signing-keys.ts do not. Where I differ from the pre-assessment: createNextSigningKey
  publishes the next key at once (co-sign signs with it, announce serves it; api/openapi.yaml:27792-27796) and can import a
  private key the caller knows, so the widening act is the create; a promote of a key that already exists hands a stolen session
  nothing.


Parts of this group that are built in a package of another group's file:

- `api-n-z/SRL-SIGLIST-1`: [SRL-REPOFILTER-1](low-api-a-m.md)
- `api-n-z/SRL-SETUP-1`: [SRL-SNIPPET-1](low-web.md)

## Not fixed by a change of its own

### SR-096: ride

**Landed:** 2026-12-23, with SRF-QUEUE-1; the report's row names the change.

A download start stores the package name and the version without a check of length or characters (holds as reported).

**Chosen:** SRF-QUEUE-1 (queued, not started; it rewrites the handlers of remote_downloads_api.go and download_syncs_api.go)
adds one function, called by preview, start and sync after the target's format is known and before mayStart: (1) name: at most
rules.MaxNameLength bytes, no control character; for a format with a name rule it must pass that rule and hold none of *?[]{};
422 invalid_name at /name, as the requests answer. (2) version: at most rules.MaxVersionLength bytes, no control character; not
held to the format's version grammar, since a tag or a revision is started too; 422 invalid_version at /version. (3) section: at
most 1,024 bytes, no control character; 422 at /section. The name is stored as given. maxLength on the three members of
RemoteDownloadRequest in api/openapi.yaml. One unit table in internal/api/v1 beside remote_downloads_preview_test.go: a name of
1,025 bytes, a version of 257, a name and a version with a control character, a name with '*' on npm, a section of 1,025, each
422 at its field for start, preview and sync with the queue's fake never called; '@acme/a' 1.0.0 passes and a path with brackets
passes on a generic remote. A kilobyte at most, milliseconds. No mapping of the database error is added.

**Why:** Both group files of the plan place SR-096 in the file SRF-QUEUE-1 rewrites, and a package of its own would pay a second
gate of the areas repository and api for about twenty lines. If SRF-QUEUE-1 has started before this reaches its brief, the same
content is a package S directly after it.

**Checked in the code by the decider:** Read parseDownloadRequest (internal/api/v1/remote_downloads_api.go:308-355): name,
version and section are checked for presence only; the three callers are the preview (:524), the start (:595) and the sync
(download_syncs_api.go:148). startDownload hands in.Name and in.Version to queue.Service.Add unchanged. Migration 00114 holds
remote_download.name to 1 to 1,024 and version to 256 characters and the bulk's subject to 1,024. downloadError maps the queue's
own errors only; that a CHECK violation or a NUL ends as a 500 is read, not run, as in the report and the pre-assessment. The
siblings check: requests.canonical (internal/remotecuration/requests/requests.go:246-260) and the rules' store
(rules/store/store.go:197-214) ask Catalog.NormalizeName, refuse *?[]{}, bound by rules.MaxNameLength 1,024 and MaxVersionLength
256, and the store refuses control characters. One point the pre-assessment missed: NormalizeName passes every text for a format
without a name rule (internal/formats/catalog/catalog.go:1074-1080), where the name is a path that may hold brackets, so the
pattern characters may be refused only where the format has a name rule.

## Notes

The decider: All seven findings hold in the checkout (HEAD 49a4e7d59a); everything was read, nothing was built or run. Six are
fixed in five packages, SR-096 rides with SRF-QUEUE-1. No question for the owner: the one closest to him, SR-094, applies
R-API-007, whose table has so far been extended by the development agent's decisions, and R-REPO-073 is the precedent for a
write that redirects traffic. Where I differ from the pre-assessment: - SR-090: only the quoting at the sink. Refusing a pattern
as a package is SR-190's fix and belongs to that group; the npm caveat does not apply (npm's name rule passes no pattern). -
SR-093: the 30-day bound for every kind of subject, not for a list of kinds, and the explanation's ownerSeesSubject is left
alone (SR-228 is another group's). - SR-094: promoteSigningKey is not marked (the next key is published at its create, so the
create is the widening act); the proxies are marked on R-REPO-073's precedent. Log levels, support bundles, deleted anchors and
new blocks stay unmarked, as the pre-assessment proposed. - SR-096: the pattern characters are refused only for a format with a
name rule; for a format without one the name is a path that may hold brackets. Overlaps with other groups the orchestrator has
to settle before builders start: - SR-083 (malware finds) is the fourth copy of SR-091's block: SRL-SIGLIST-1's helper serves
it. - SR-228 and SR-270 lie in usage_api.go beside SRL-USAGE-1. - SR-229 and SR-230 are closed by SRL-CURSOR-1, and SR-322's
cursors can no longer be hand-made; SR-280 should be read again after it. - SR-251, SR-252, SR-253, SR-255 and SR-327 share
R-API-007's table and the classification test with SRL-RECENT-1. If SR-255's reader marks the Terraform promote,
promoteSigningKey should follow the same decision so the two formats do not differ. - SR-189, SR-190, SR-191 and SR-269 lie
beside SRL-SETUP-1. Not verified: - That a CHECK violation or a NUL of the download start ends as a 500 (SR-096): read from the
absence of a mapping, not run. - The project store below LimitsServices.Projects (SR-092): its NotFound is taken from the
field's documented contract and the wiring line. - How SRF-TEXT-1 (in work) touches the signature API files; no file of it is
named in the plan under internal/api/v1. - The size of the draft work in the four forms of SRL-RECENT-1 is estimated from the
pattern in signing-dialogs.ts; it decides whether that package stays within a day. - Whether the fakes of the signature stores
treat a negative repository ID as a filter (SRL-SIGLIST-1, point 3, is the builder's check).

The first reader: All seven findings hold in today's code. None of the named API files changed between the report's commit
4cbed434e1 and the checkout's HEAD 49a4e7d59a. Everything was read, nothing was run. Where the report's text needs a correction:
- SR-091: the status for an unknown name is 422 today, not 400. - SR-092: the open suspicion about place=project:<key> is
confirmed. - SR-093: the proposed fix would break the 30-day view of an Owner's own project, because ownerSeesSubject looks back
24 hours only. - SR-095: the HMAC seal of the file listing would not hide the digest; the position has to be encrypted. Not
checked: - Whether real npm names with '!' or '*' reach the client setup through the UI (SR-090, option A). - The exact error
body of the database refusals (SR-096). - Which of the forms for anchors, blocks, proxies and keys already keep a draft over a
new sign-in (SR-094); that decides most of its size. No choice here needs the product owner. The one closest to him is SR-094,
which adds a sign-in question for administrators; R-API-007 already states that rule.
