# Security fixes · Low findings · group `registry`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-HF-1 | SRL-HFBOUNDS-1 |
| SRL-UPLOADS-1 | SRL-UPLOADSESS-1 |
| SRL-REGISTRY-1 | SRL-MOUNT-1 |
| SRL-HELM-1 | SRL-HELMFILL-1 |
| SRL-OCICAT-1 | SRL-QUAYCURSOR-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-097 | A Xet shard may name one small xorb without limit, so kilobytes make a replica decode gigabytes | holds as reported | document | documented, no code |
| SR-099 | A blob mount and a virtual push's link never ask the endpoint's digest exposure of the source | does not hold | document | documented, no code |
| SR-100 | Ollama's mount and its bodyless digest answer are not held to the registry token's grant | holds differently | fix | SRL-MOUNT-1 |
| SR-101 | A Xet reconstruction builds a term and a signed link per xorb of the size an upstream's listing declares | holds as reported | fix | SRL-HFBOUNDS-1 |
| SR-102 | A chart copied out of a remote is listed in a local repository with the upstream index's claims | holds as reported | fix | SRL-HELMFILL-1 |
| SR-103 | The xorb sessions of one Xet upload pass the open-session cap unbounded and are counted under the repository lock | holds as reported | fix | SRL-UPLOADSESS-1 |
| SR-104 | A Hub commit scans its whole listing for every deletedFolder line, up to billions of path comparisons per request | holds as reported | fix | SRL-HFBOUNDS-1 |
| SR-105 | A Quay level cursor with a negative skip panics the catalogue handler | holds as reported | fix | SRL-QUAYCURSOR-1 |

## Packages

### SRL-HFBOUNDS-1: One download request or one commit to a Hugging Face repository can no longer make Quader build an answer of gigabytes in memory or walk a model's file list thousands of times.

- **Findings:** SR-101, SR-104
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. A reconstruction's answer has a bound of its own (xet_read.go, xetReconstruction, after fileRange): the asked range spans at most 16,384 synthesized xorbs (16,384 x 65,536,000 bytes, about 1.07 TB; an answer of about 13 MB). A wider range answers 413 too_large in local, remote and virtual alike, with a sentence naming the bound and saying to ask for a range of the file. Decisions: not 416 (a client may read it as the end of the file), not upstream_item_too_large (it is Quader's bound, not the upstream's and not the remote's limit); the bound does not read remote.limits.maxArtifactBytes, which may be null.
  2. Nothing is computed for an answer that is not sent: storedXetItem and the pass-through refusal run before reconstruct and before any link is signed.
  3. The answer counts against the request's work memory: workmem.Charge of 2 KiB per xorb before reconstruct, released after the body is written.
  4. withinLimit and the remote's settings are not changed (a limit above the system value is wanted behaviour, SR-028's reading).
  5. A commit's folder deletions have a budget (commit.go, applyOps): each deletedFolder adds len(listing) to a counter before deletePrefix; above 100,000,000 the commit answers 400 through refuseCommit ('its folder deletions walk more than 100,000,000 files; delete fewer folders per commit'). Decision: a budget, not a cap of 1,000 lines (it refuses strictly less for the same worst case) and not a tree of folders (a rewrite of a function SRF-HF-1 changes).
  6. applyOps asks ctx.Err() before each operation.
  7. Both bounds are unexported values a test can lower.
  8. SR-097 gets no code: this package writes its gap and corrects the sentence of the security page (see its finding).
  9. Added on 2026-12-23, reported by SRF-HF-1's builder (read, not run): a refused name is repeated whole in the error message and in the header `X-Error-Message`, and a line of a commit may have 16 MiB. The message cuts the name.
- **Where:** internal/formats/huggingface/xet_read.go (xetReconstruction, a constant), internal/formats/huggingface/commit.go (applyOps, a constant); tests in xet_read_test.go and write_test.go
- **Tests:** Unit, internal/formats/huggingface, all in milliseconds, bytes of data. (a) xet_read_test.go: a remote with a nil artifact limit and a listing entry of 2^53-1 bytes, no Range: 413 too_large, and the fake host minted no grant and recorded no probe; the same entry with Range bytes=0-1048575 answers 200 with one term. (b) A remote that passes files through and does not store the file: the refusal of today, with no grant minted (the order). (c) write_test.go: applyOps with the budget lowered to 50 over a listing of 10 files in 10 folders: five deletedFolder lines pass, the sixth is 400 naming the bound; a cancelled context ends applyOps with the context's error. No integration case, no e2e case; no CI leg gains a measurable second.
- **Gate:** Unit tests of internal/formats/huggingface; integration areas huggingfacelocal, huggingfaceremote, conventions (documentation).
- **Docs:** docs/spec/formats/huggingface.md: R-HF-034 (the bound, the order, the charge), R-HF-025 (the budget, the context), two rows of R-HF-038's table (a reconstruction's answer: 16,384 xorbs, 413; commit: the files its deletedFolder lines walk: 100,000,000, 400), the new gap for SR-097 after H-3637 with the next free H identifier and a pointer from R-HF-031. docs/security/huggingface.md: the Xet bullet's sentence corrected, the two bounds named under untrusted input, the new gap linked under 'What this does not cover'. docs/manual: the Hugging Face page's list of limits, if it names the commit's or Xet's bounds.
- **Depends on / collides with, by its decider:** SRF-HF-1 changes internal/formats/huggingface/commit.go (checkCommitPath and other hunks): land after it or rebase one hunk. SRF-LFS-1 and SRF-HFDOC-1 edit other rows and sections of docs/spec/formats/huggingface.md (R-HF-038's table): the later landing rebases. No shared code file with SRF-HFDOC-1 (handlers.go, remote.go, listing.go) or SRF-LFS-1 (lfs.go). SRL-UPLOADS-1 edits one row of the same table.
- **What a user or administrator notices:** A Xet reconstruction of more than about 1 TB of a file in one request answers 413. A commit whose folder deletions together walk more than 100,000,000 listed files answers 400. Neither is met by a real model or by huggingface_hub's own commands.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-101** (holds as reported): A Xet reconstruction builds a term and a signed link per xorb of the size an upstream's listing declares

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: bound the answer itself | In xetReconstruction, after fileRange: refuse when the asked range spans more than 16,384 synthesized xorbs (about 1 TiB, an answer of some MB). A remote answers 502 upstream_item_too_large, a local repository 413; a Range within the bound is served. Move reconstruct and the signing of links behind storedXetItem and the pass-through check, so nothing is computed for an answer that is not sent. | Nothing for real files. hf_xet asks by Range, and a file of that size is far above the 150 GiB default. | The bound does not depend on a setting that may be absent, takes a few lines, and holds for remote and local alike. | One more constant. A caller without a Range on a file above 1 TiB is refused. |
  | B: withinLimit reads a null as the system value | Give the format the effective limit through the host, and refuse at the HEAD what the engine would refuse at the fetch. | A null remote refuses a file above proxy.max_artifact_bytes already at the HEAD instead of at the download. | The setting means the same in both places. | A new host question, and it does not bound the answer when the limit was raised far. |

  **Chosen:** SRL-HF-1. A reconstruction answers at most 16,384 synthesized xorbs (about 1.07 TB of file, an answer of about 13
  MB): after fileRange a wider range answers 413 too_large in every repository class, naming the bound and saying to ask for a
  range; a Range within the bound is served for a file of any size. storedXetItem and the pass-through refusal move ahead of
  reconstruct and the signing, and the answer is charged to the request's work memory (2 KiB per xorb) before it is built.
  withinLimit and the settings stay.

  **Why:** The bound is on the answer itself, so it holds whatever a remote's limit says, also for null and for a limit raised
  far (which SR-028's reading keeps as wanted behaviour). No file a Hub serves comes near 1 TB, and hf_xet asks by Range.

  **Checked in the code by the decider:** internal/formats/huggingface/xet_read.go xetReconstruction: xetFileOf, then fileRange,
  then reconstruct builds every term in memory, then one signed link per entry, and only then storedXetItem and the pass-through
  refusal, then json.Marshal. remote.go withinLimit returns nil for a nil Limits.MaxArtifactBytes; listing.go MaxSize is 2^53-1;
  internal/repository/validate_remote.go keeps an explicit null as nil. Right as pre-assessed. I differ on the answer code: 416
  must not be used (a client may read it as the end of the file), and upstream_item_too_large would call Quader's own bound the
  upstream's.

  **SR-104** (holds as reported): A Hub commit scans its whole listing for every deletedFolder line, up to billions of path comparisons per request

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a commit deletes at most 1,000 folders | commitReader.Next counts deletedFolder lines and refuses the 1,001st with 400, before any later line is staged. applyOps asks the context before each folder. One row in the R-HF-038 table. | None expected in real use: a commit of the Hub client deletes a folder with one line per folder the user names (from general knowledge, not checked in the client's source here). A script with more folders in one commit gets a clear 400 and splits it. | A few lines. It is the same kind of bound as every other line of that table, and the worst case falls from about 5 x 10^9 to 10^8 steps. | A fixed limit where an algorithm could do without one. |
  | B: delete by range instead of by scan | applyOps sorts the union of the head's paths and the commit's paths once, keeps a bit per path for 'present', and a deletedFolder clears the bits between two binary searches. | None at all. | No limit, exact, and the result is already sorted for buildCommit. | 40 to 60 lines with an ordering subtlety in place of a readable map, for a request shape no client sends. |

  **Chosen:** SRL-HF-1. A budget of walked files instead of a cap on lines: in applyOps each deletedFolder adds the listing's
  length to a counter, and above 100,000,000 the commit answers 400 naming the bound and saying to delete fewer folders per
  commit. applyOps asks the context before each operation.

  **Why:** The budget admits everything the 1,000-line cap would (1,000 folders of a model of 100,000 files) and never refuses a
  commit on a model of up to 1,000 files, for the same worst case of about 10^8 steps and three lines of code. huggingface_hub
  writes one deletedFolder line per folder a caller names, so only a script that deletes thousands of folders of a very large
  repository in one commit meets it, and it gets a clear 400.

  **Checked in the code by the decider:** internal/formats/huggingface/commit.go: commitReader.Next admits 100,000 operations
  and counts no kind; applyOps loads up to 100,001 files into a map and each opDeleteFolder calls deletePrefix, a walk of the
  whole map with strings.HasPrefix; no context is asked; commit() builds up to three times. Right as pre-assessed. I take
  another option than its 1,000-line cap. The exact variant it sketched (sorted paths with a bit per path) stays quadratic when
  a file is added back between two deletions of its folder; only a tree of folders with counts is exact, about 50 lines in a
  function SRF-HF-1 also changes.


### SRL-MOUNT-1: A registry token for one Ollama model can no longer link a blob out of another model that the token does not cover.

- **Findings:** SR-100
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. The rule (Q-OCI-102, now for every format below /v2/): a registry token's upload start with mount and from links only when its grant holds pull on the source; otherwise the enforcement point drops both parameters and the handler opens an ordinary session (202), the answer of a source that is not there.
  2. EnforcerOptions.MountRoute and MountSource are replaced by MountSources, a resolver per route name. mountScope and withoutUnreadableMount look the resolver up by the matched route. Register fails at start for a resolver whose route is not mounted.
  3. The source's scope is rendered with the matched route's name grammar: the source target carries the route, so Ollama's names are not judged by OCI's.
  4. ollama.MountSource(from, bound) returns the bound repository and FoldName(from), not ok for a from that is no name (a file path). handleMount reads from through the same function, so the enforcement point and the handler name the same source.
  5. The composition root passes oci.MountSource for oci.upload.start and ollama.MountSource for ollama.upload.start.
  6. handleHeld is not changed, and R-OLL-008 says why: the tensor path's bodyless POST is sent with a push token, and a push grant learns the same from the manifest PUT (MANIFEST_BLOB_UNKNOWN).
  7. Before the gate the builder confirms the pinned client: Ollama splits a challenge's scope at spaces and asks for each entry (server/auth.go, read at main); one run of the e2e set of Ollama locally, and if the set pushes no layer with from, one push of a derived model by hand as a measurement. The answer of the mount POST is read from the access log.
  8. SR-099's sentence on docs/security/oci-uploads.md (see its finding).
- **Where:** internal/api/registry/enforce.go (EnforcerOptions, mountScope, withoutUnreadableMount), register.go, internal/app/wire_registry.go, internal/formats/ollama/push.go (MountSource, handleMount); tests in internal/api/registry/mount_test.go, internal/formats/ollama, test/integration/ollamalocal
- **Tests:** Unit, internal/api/registry/mount_test.go, bytes, milliseconds: the two existing tests get a second route with its own resolver; a grant of push on one name strips the mount, a grant that adds pull on the source keeps it, and the challenge names both scopes with the source spelled by the route's grammar. Unit, internal/formats/ollama: a table for MountSource (upper case folds, a file path is no source, from equal to the target). Integration, area ollamalocal, inside the existing bound-host test, blobs of bytes, about 1 s more: a registry token with push on one name mounts from another name and gets 202 with nothing linked; with pull on the source it gets 201. This is the one case that sees the composition root's wiring. No new e2e case; the leg e2e (ollama) starts because Ollama's code changed and holds nothing back.
- **Gate:** Unit tests of internal/api/registry and internal/formats/ollama; integration areas registry, ollamalocal, ollamavirtual, ocilocal, conventions.
- **Docs:** docs/spec/formats/ollama.md (R-OLL-008 Mounts: the token needs pull on the source; why the bodyless digest answer asks none), docs/spec/formats/oci.md (Q-OCI-102: the check is per route), docs/security/oci-uploads.md ('The grant on the source' for every format below /v2/; the row for SR-099 in 'What decides what'), the Ollama security page's part on registry tokens if it has one, docs/developer: the registry root's page and the checklist for a format with a bound registry (a route that takes mount registers its resolver).
- **Depends on / collides with, by its decider:** No shared file with a queued package: SRF-OLLAMA-1 changes internal/formats/ollama/{handlers_manifest,hooks,virtual,manifest,facts}.go, SRF-OCI-1 and SRF-IMG-1 other files of internal/formats/oci. SRL-OCICAT-1 is independent.
- **What a user or administrator notices:** A token narrowed to push on one Ollama model that names another model as a mount source gets an ordinary upload session instead of the linked blob. ollama push of a model derived from another one still mounts its base layers.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-100** (holds differently): Ollama's mount and its bodyless digest answer are not held to the registry token's grant

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the mount source belongs to the route | Replace EnforcerOptions.MountRoute and MountSource by a source resolver per route name, a map or a field on registry.Route. The composition root passes oci.MountSource for oci.upload.start and an Ollama resolver (FoldName of `from`, the bound repository) for ollama.upload.start. mountScope and withoutUnreadableMount look the resolver up by the matched route, so the grant check and the challenge cover both. handleHeld stays as it is, with a sentence in the spec saying why. | A push-only token's mount becomes an ordinary upload (202), as for OCI. `ollama push` keeps mounting: its POST follows a HEAD with a pull token, so it is challenged afresh, and the challenge now names pull on the source as well. | The rule Q-OCI-102 states for /v2/ holds for every format there, and a further bound format cannot be forgotten silently. | It relies on the Ollama client requesting every scope of a challenge that names two, separated by a space. The builder checks the client's source first. If it did not, a derived model's base layers would be uploaded instead of mounted. |
  | B: A, and pull asked for the bodyless digest too | Additionally answer 201 in handleHeld only when the grant holds pull. | The real client's bodyless POST with its push-only token answers 202 and it sends the tensor again. | It is literal to the report. | It harms the real client to hide an answer the manifest PUT gives anyway. |
  | C: document it | A gap on the Ollama security page. | None. | The reach is narrow. | The fix is small, and the page for OCI promises the check. |

  **Chosen:** SRL-REGISTRY-1. The rule of Q-OCI-102 holds for every format below /v2/: a registry token's upload start with
  mount and from links only when the grant holds pull on the source, else both parameters are dropped and the handler opens an
  ordinary session. EnforcerOptions.MountRoute and MountSource become a resolver per route name; the composition root passes
  oci.MountSource and a new ollama.MountSource (the bound repository and FoldName of from), which handleMount uses too. The
  source's scope is rendered with the matched route's grammar. handleHeld stays as it is.

  **Why:** One rule at the one enforcement point, keyed by route, so a further bound format registers its resolver beside its
  route. The real client asks every scope of the challenge, so nothing it sends is refused. The bodyless digest answer gives a
  push grant nothing the manifest PUT does not already answer.

  **Checked in the code by the decider:** internal/app/wire_registry.go:65 passes MountRoute 'oci.upload.start' and
  oci.MountSource alone; internal/api/registry/enforce.go mountScope and withoutUnreadableMount return at once for any other
  route; register.go mounts Ollama's routes through BoundRegistryRoutes; internal/formats/ollama/push.go handleMount links the
  blob of another name after mayDeploy on the target only, the read decided as the principal. The mount half holds as reported.
  handleHeld is code-true, and I agree it is left: the tensor path sends only that bodyless POST with a push token, so asking
  pull there makes the real client upload again what the name holds. The pre-assessment's open point I read in Ollama's source
  (main, server/auth.go:36): the client splits a challenge's scope at spaces and asks the token service for each entry, and
  upload.go sends the mount on the POST that gets its own challenge. So a challenge naming push on the target and pull on the
  source yields a token with both, and real mounts keep working. One detail it missed: mountScope renders the source's scope
  through scopeOf without the route, so it would use OCI's lower-case grammar for an Ollama name.


### SRL-QUAYCURSOR-1: A crafted page cursor for the catalogue of a Quay remote shows the first page instead of an error 500.

- **Findings:** SR-105
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. The rule: a cursor Quader did not write starts at the namespace's first page. In quayNamespace a cursor that does not read as JSON, or whose skip is negative, is the zero cursor; the comment's rule for an unreadable cursor now covers both. One condition.
  2. No refusal with 400: the function keeps one rule.
  3. No kit check for every format: the other cursors were read by the first reader and refuse negative numbers or carry names only.
- **Where:** internal/formats/oci/catalogue.go (quayNamespace); test in internal/formats/oci/catalogue_test.go
- **Tests:** Unit, internal/formats/oci/catalogue_test.go with the fake upstream, bytes, milliseconds: Children of a Quay namespace with the cursor {"skip":-1} answers the first page and the same hits as no cursor; a cursor of broken JSON does the same. No integration or e2e case.
- **Gate:** Unit tests of internal/formats/oci; integration areas ociremote and upstream.
- **Docs:** None beyond the function's comment; a half sentence in the cursor rule of the spec (R-CUR-009) only if it lists what a format does with a cursor it did not write.
- **Depends on / collides with, by its decider:** None. SRF-QUEUE-1 changes internal/api/v1/upstream_catalogue_api.go, not this file; SRF-OCI-1 and SRF-IMG-1 change other files of internal/formats/oci.
- **What a user or administrator notices:** A forged cursor shows the first page of the namespace; no 500 and no stack trace in the log.
- **Settled across the groups (this holds where it differs from the points above):** No merge. Left as decided: an unreadable or negative catalogue cursor starts at the first page, although a list cursor Quader did not write answers 400 invalid_cursor (R-API-010, SRL-CURSOR-1). The catalogue's cursor is the upstream's position, is not sealed by SRL-CURSOR-1, and quayNamespace already reads an unreadable cursor as the first page.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-105** (holds as reported): A Quay level cursor with a negative skip panics the catalogue handler

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a cursor Quader did not write starts at the first page | In quayNamespace: when the cursor does not read or Skip is negative, use the zero cursor. This is the rule the line's comment already states for an unreadable cursor. | A forged cursor shows the first page. Real paging is unchanged. | One condition, and the function keeps a single rule. | None of weight. |
  | B: refuse it with 400 on the field cursor | Return the invalid-cursor refusal. | A forged cursor answers 400. | More explicit. | It differs from the function's own rule for a cursor that does not read. |

  **Chosen:** SRL-OCICAT-1. In quayNamespace a cursor that does not read, or whose skip is negative, is the zero cursor: the
  namespace's first page. One condition.

  **Why:** It completes the rule the function's own comment states for a cursor that does not read; a 400 would be a second rule
  for the same case.

  **Checked in the code by the decider:** internal/formats/oci/catalogue.go quayNamespace (lines 469 to 498): json.Unmarshal
  into quayCursor with the error dropped, then skip := min(cur.Skip, len(rows)) and rows[skip:]; a negative Skip panics after
  the one upstream request. The cursor comes from the API's parameter (internal/api/v1/upstream_catalogue_api.go). Right as
  pre-assessed. I did not read the other formats' cursors again, nor the chain's recover stage.


### SRL-UPLOADSESS-1: One caller can no longer open upload sessions without end by sending a Hugging Face upload in thousands of tiny pieces, and such an upload no longer slows down everyone else's uploads to the repository.

- **Findings:** SR-103
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. The rule: a principal holds at most max(16,384, storage.uploads.max_staged_bytes / 16 MiB) live request sessions (open, completing, assembled) across all repositories; 16,384 at the default of 256 GiB. No new setting: the number follows the operator's byte limit.
  2. Where: UploadStagedBytes returns count(*) beside the sum (same rows, same index upload_sessions_staged_per_principal); pgRows.staged and the fake rows return both; Service.start refuses at the bound with 429 rate_limited, Retry-After 30 s, a sentence that says the caller's open uploads across every repository are too many, and a reason value of its own in the rejection metric. Append keeps asking the bytes only: a chunk adds no session.
  3. It is read before the start, like the bytes (Q-STOR-561): starts in flight may pass it by a few.
  4. UploadInsertSession: the admission is written as CASE WHEN the start joins a live group of the principal THEN true ELSE the count below max_open END, so a joiner never runs the count with the regular expression and the order does not depend on the planner. Same results as today.
  5. The builder runs EXPLAIN (ANALYZE) of the insert once on a table of some thousand rows of one principal and writes the two times (joiner, new group) into the decision's text: a measurement, not a test.
  6. H-590's sentences about the number of sessions and the cost of a start are corrected.
- **Where:** internal/meta/postgres/queries/uploads.sql (UploadStagedBytes, UploadInsertSession) and the generated package q; internal/uploads/rows.go (staged), service.go (start, admitStaged), append.go, memrows_test.go (the fake rows); no migration
- **Tests:** Unit, internal/uploads/staged_test.go against the fake rows, the bound lowered to 3 by a test seam, sessions of bytes, milliseconds: the fourth start of one group answers 429 with Retry-After; another principal still starts; an ended session frees a place; an Append to a held session at the bound still passes. Integration, area uploads, one case of about a second: three sessions of a few bytes of one principal in two repositories, the statement answers their sum and the count 3; the existing case of a start that joins a live group above max_open stays green (added there with max_open 1 and two members if none exists). The integration shard of uploads gains about 1 s.
- **Gate:** Unit tests of internal/uploads; integration areas uploads, huggingfacelocal, ocilocal, querybudget, conventions.
- **Docs:** docs/security/upload-sessions.md (H-590); docs/spec/storage.md (R-STOR-011, Q-STOR-176, Q-STOR-561: the count read with the bytes); docs/decisions.md (ADR-541: a group's members count toward the principal's bound); docs/spec/formats/huggingface.md (R-HF-038's row of the sessions open, H-3521's neighbourhood); the doc text of storage.uploads.max_staged_bytes in internal/config/storage.go and the configuration reference generated from it; the manual's page on upload limits if it names the two keys.
- **Depends on / collides with, by its decider:** No package of the existing plan changes internal/uploads or uploads.sql. SRL-HF-1 edits another row of R-HF-038's table in docs/spec/formats/huggingface.md: the later landing rebases.
- **What a user or administrator notices:** A caller with 16,384 open uploads (at the default) gets 429 for a further start until one ends or expires. Uploads of other callers to a repository no longer wait behind one caller's many sessions.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-103** (holds as reported): The xorb sessions of one Xet upload pass the open-session cap unbounded and are counted under the repository lock

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: bound the principal's live sessions in the question asked anyway | UploadStagedBytes returns count(*) beside the sum. admitStaged refuses with the 429 it already has when the principal holds max(16,384, max_staged_bytes / 16 MiB) live sessions across all repositories. In UploadInsertSession the EXISTS of the group stands before the count, so a start that joins a live group finds it at once and the regular expressions over all rows run only for a start that opens a new group or session. | No real client notices. The default 256 GiB hold about 4,096 full xorbs, and hf_xet fills xorbs up to 64 MiB before it sends them. | No migration, no setting and no new query. It bounds every format's sessions, not only groups, and the bound follows the operator's byte limit. | Like the byte bound it is read before the start, so requests in flight overshoot by a few (Q-STOR-561 accepts that). PostgreSQL usually evaluates OR from left to right but does not guarantee it: the builder checks with EXPLAIN and uses a CASE if needed. |
  | B: a group column and a cap per group | A migration adds the group as an indexed column written from GroupOf, and the insert counts the group's members against a cap under the lock. | The same. | The cap is exact and no regular expression remains. | A migration and one more index on a hot table, and a caller may still open 100 groups per repository. |
  | C: document it in H-590 | Correct the sentence only. | None. | No code. | H-590 promises the bound, and one principal can slow the repository for others. |

  **Chosen:** SRL-UPLOADS-1. A principal holds at most max(16,384, storage.uploads.max_staged_bytes / 16 MiB) live request
  sessions across all repositories; a start beyond it answers 429 with Retry-After, a chunk of an open session is not refused by
  it. The number comes from UploadStagedBytes, which returns count(*) beside the sum it already reads before every start. In
  UploadInsertSession a start that joins a live group is admitted by the EXISTS first (a CASE, so the order is guaranteed), and
  the count with the regular expression runs only for a start that opens a group or a single session.

  **Why:** The bound sits in a statement that already runs before every start, outside the repository lock, needs no migration
  and no setting, follows the operator's byte limit, and covers every format's sessions. With it the count under the lock is
  bounded too.

  **Checked in the code by the decider:** internal/meta/postgres/queries/uploads.sql UploadInsertSession: the count with
  regexp_replace over the principal's live rows of the repository stands left of the OR, the group's EXISTS right of it, so the
  count runs for every start, under UploadLockRepository (internal/uploads/rows.go insert). internal/uploads/service.go start
  checks the binding's length, the declared size and admitStaged, never a number of members; admitStaged is called at a start
  and an Append only. xet_write.go hold opens one held session per distinct xorb hash. internal/config/storage.go:
  max_open_sessions 100, max_staged_bytes 256 GiB with a minimum of 1 MiB. Right as pre-assessed. Checked in xet-core's source
  that the proposed number refuses no real upload: file_upload_session.rs aggregates the new data of all files of a session into
  shared xorbs, so their number is about the bytes over 64 MiB; the largest file at the defaults is about 2,400.


### SRL-HELMFILL-1: A Helm chart copied from a remote into a local repository is listed with what its own Chart.yaml says, and a file that is no readable chart is no longer copied.

- **Findings:** SR-102
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  1. The rule: a local Helm repository lists only versions whose archive Quader read as an upload reads it; a copy decides this without reading a byte, from the source's row.
  2. The remote's fill reads the archive: the Helm remote adapter implements FillInspector and FillStreamer (the download still streams; the hook runs before the last bytes go out) and runs the upload's readChart on the spooled archive with the file name of the path and the upload's limits.
  3. A read archive: commitFill stores the facts of its Chart.yaml as an upload does (version attributes, PutVersionFacts, helm_versions.chart), keeps deprecated: true when the stored index entry says so (another Quader's platform deprecation stands only there), and writes README and values into chart_files in the same transaction.
  4. An archive that does not read, has no Chart.yaml, or names another chart or version: stored and served as today (a remote serves what its upstream serves; no 502, since Helm itself installs such a file), with the facts fillFacts gives today and chart_files.unreadable set (the existing words 'invalid' and 'too-large'; another name or version is 'invalid'). A failure of the spool or the context fails the fetch and stores nothing.
  5. The copy: OnItemsCopied refuses a version whose source row has no chart_files or has unreadable set, with the upload's invalid_chart and a sentence that names the chart, the source and the reason, before any row of the target is written. Decision: the upload's own code, because Q-HELM-38 decides a copy as an upload of the same archive. storeCopied no longer queues a read.
  6. The job helm-describe, its statements and Helm's entry of the task describe are removed: after 2 to 4 no row is left unread, there is no old data to read (pre-alpha), and the job reads README and values without Chart.yaml, so it would mark a non-chart as read.
  7. Q-HELM-42 is amended by a new decision of the development agent (the fill reads inline; the objection of its option (b) is met by FillStreamer and by storing instead of refusing); Q-HELM-38's ground is corrected. Q-HELM-41 is not touched.
  8. The .prov of a copied version is not changed here (SR-236 belongs to another group).
- **Where:** internal/formats/helm/remote.go (InspectsFill, InspectFill, StreamsFill), remote_fill.go (commitFill, fillFacts), upload.go (readChart shared), copy.go (OnItemsCopied, storeCopied), view.go and store.go (the port: QueueDescribe removed, the source row's read state added), the test stores; internal/formatdata/helm (describe.go removed, the store); internal/meta/postgres/queries/helm.sql and helm_describe.sql with the generated q; internal/app/wire_remote_describe.go; no migration (the column stays)
- **Tests:** Unit, internal/formats/helm, charts of a few hundred bytes, milliseconds. copy_test.go: (a) a fill whose index entry names a dependency and a description the archive's Chart.yaml lacks, then a copy: the local index entry states the archive's; (b) an archive that names another chart: the remote serves it, its row is unreadable, the copy answers invalid_chart and writes nothing; (c) an entry with deprecated: true keeps it beside the archive's facts. remote_test.go: the case TestR_HELM_021_ARemotesArchiveIsReadByTheJobItsFillQueues becomes 'a remote's archive is read by its fill' (the row holds README and values after the fill, no job queued). The format kit runs its FillInspector checks on the adapter. Integration, area helmremote: TestR_HELM_013_ARemoteServesAnUpstreamIndex expects the three rows read at the fill and no job; no new case, and the area loses the wait for the job. No e2e case.
- **Gate:** Unit tests of internal/formats/helm and internal/formatdata/helm; integration areas helmremote, helmlocal, helmvirtual, files (copy), postgres, querybudget, conventions.
- **Docs:** docs/spec/formats/helm.md: R-HELM-012 (the copy's rule), R-HELM-013 (the fill reads the archive; what an unread one gets), R-HELM-021 (who reads README and values), Q-HELM-38 (ground corrected), Q-HELM-42 (amended, with the new decision), the test plan's rows; docs/decisions.md ADR-670; the Helm security page (a remote's facts and a copy); docs/developer: the Helm page and the list of jobs and tasks (helm-describe gone); docs/manual: the Helm page (a remote's chart shows its text at once; a copy of a file that is no chart is refused).
- **Depends on / collides with, by its decider:** SRF-OWN-1 changes internal/formats/helm/copy.go (completeCopied, the claim before the held branch) and helm/upload_prov.go: it lands first. SRF-COPY-1 and SRF-FILES-1 change internal/files, not the format's copier. Whatever package another group cuts for SR-236's Helm half (the copied .prov) changes the same hook in copy.go: the two land one after the other.
- **What a user or administrator notices:** A chart version in a remote shows its README and values as soon as it is stored, and the remote's index and the version's page state what the archive's Chart.yaml says. A copy out of a remote of a file that is no readable chart, or whose Chart.yaml names another chart or version, is refused with the reason. The job helm-describe no longer appears among the jobs.
- **Lands after:** SRL-COPYMARK-1, SRF-REALPKG-1
- **Shares files with** (not built side by side): SRL-FORMS-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. Settled between groups (which answer a copy gets that an upload would refuse): the copy's refusal of point 5 uses the one copy code SRL-COPYMARK-1 adds, with its sentence 'An upload of <file> would be refused: <reason>', not the upload's invalid_chart. Checked: neither invalid_chart nor version_policy is in the closed CopyCode list of api/openapi.yaml, and this package's `where` names neither that list nor copy-model.ts, so it would have failed TestR_STOR_019_EveryCodeACopierRefusesWithIsInTheAPIsList. Its own decision stands for where the fact is kept: the source row's read state (chart_files, chart_files.unreadable), no item property. SRL-COPYREAD-1 changes the same hook for the .prov and lands after this one.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-102** (holds as reported): A chart copied out of a remote is listed in a local repository with the upstream index's claims

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the fill reads the archive, the copy takes only a read one | The Helm remote adapter implements FillInspector (and FillStreamer, so the download still streams) and runs the upload's readChart on the spooled archive. commitFill stores the archive's facts plus README and values, and keeps the index entry's `deprecated: true`, which another Quader's platform deprecation writes only there. An archive that does not read, or names another chart, is stored and served as today but marked with an item property (helm.unread, as pub.unread). OnItemsCopied from a remote refuses a marked version with 422 copy_not_supported and the reader's sentence, as Conan does. A copied .prov is held to checkProvenance there too, which is SR-236's Helm half. | Clients of a remote notice nothing. A remote's version shows its README at once, and its index states what the archive says for a stored version. A copy of an unreadable or mislabelled chart is refused with the reason. | No byte is read in the copy (R-STOR-019 holds) and Q-HELM-38's ground becomes true. It is the pattern most formats already have, and the archive is walked once instead of again by the helm-describe job. | It amends Q-HELM-42 (decided by the development agent), which left the read to a job so that a failed read would not fail a client's download. Marking instead of refusing answers that concern. |
  | B: the job corrects the facts later | helm-describe also reads Chart.yaml and rewrites the facts of the target's row. The copy refuses a version whose source row is still unread. | A copy made right after a download fails until the job has run. | No change to the fill. | It puts a race in front of the user, and a local version may be listed with wrong facts first or change afterwards. |
  | C: document it | A gap beside H-3300 on the Helm page. | None. | Integrity of metadata only, and the digest is right. | A local repository's promise stays weaker than its spec says, and the same gap would have to be written for each format. |

  **Chosen:** SRL-HELM-1. The remote's fill reads the archive with the upload's readChart (FillInspector and FillStreamer): a
  read archive's version gets the facts of its own Chart.yaml (the index entry's deprecated: true kept) and its README and
  values in the fill's transaction; an archive that does not read as an upload would, or names another chart or version, is
  stored and served as today with the entry's facts and chart_files.unreadable set. A copy takes only a version whose source row
  says its archive was read; any other is refused with the upload's invalid_chart and the reason, before a row of the target is
  written. The job helm-describe and Helm's part of the task describe are removed.

  **Why:** The fill is where the bytes are at hand and where most formats already read them, so the copy decides without a byte
  (R-STOR-019) and Q-HELM-38's ground becomes true. Reading in a job afterwards would put a race in front of the person who
  copies. Leaving the job would keep a second writer that marks a non-chart as read.

  **Checked in the code by the decider:** internal/formats/helm/remote_fill.go: commitFill takes the facts from fillFacts, which
  reads the stored upstream index entry and never the archive; remote.go's adapter has no InspectFill. copy.go storeCopied
  writes e.SourceVersion.Attributes and HelmCopyVersion copies the row's chart and chart_files. upload.go readChart refuses an
  archive without Chart.yaml or with another name or version. Right as pre-assessed. Three things it did not use: (1)
  chartarchive.Docs.Unreadable already exists in helm_versions.chart_files and the chart's page already words it, so no new item
  property is needed; (2) the copy hook gets no item properties (formats.CopyEvent), so the mark has to live in the row; (3)
  helm-describe (internal/formatdata/helm/describe.go) reads README and values only, so it would record a file without
  Chart.yaml as read. pub (internal/formats/pub/fill.go) and PyPI are the precedent for reading at the fill with FillInspector
  and FillStreamer; a content refusal there stores the file as it came. Q-HELM-38 and Q-HELM-42 are the development agent's
  decisions; Q-HELM-41's owner part is not touched.


## Not fixed by a change of its own

### SR-097: document

A Xet shard may name one small xorb without limit, so kilobytes make a replica decode gigabytes (holds as reported).

**Chosen:** No code. Written with SRL-HF-1's documentation. (1) docs/security/huggingface.md, the Xet bullet of 'What stands
between the bytes and a stored file': replace 'so a few bytes of shard cannot make the reassembly read gigabytes' by what H-3637
bounds (how often a shard reads its xorbs from their sessions) and say that what a shard's files decode to is bounded per file
by the session's bound and at each file's start by the staged bytes, not by the bytes uploaded. (2) A new gap with the next free
H identifier in docs/spec/formats/huggingface.md after H-3637, linked under 'What this does not cover' of
docs/security/huggingface.md: a holder of deploy on a model makes Quader decode, hash and stage a file of up to
storage.uploads.max_size from a shard of kilobytes, repeatably (a wrong SHA-256 frees the stage) and in parallel (the staged
bytes are asked at a file's start only); no bound on decoded bytes per uploaded byte is set because hf_xet sends this shape for
a file of one repeated chunk [V-code, the two xet-core files]; what makes it real: holders of deploy who are not trusted, or a
leaked Xet write token; outside Quader a rate limit on the write routes and a storage quota.

**Why:** Xet's deduplication is the amplification: the server cannot tell a file of zeros from the crafted shard before it has
hashed every byte. Any ratio or repeat rule refuses a real client's upload, which a fix must not do. The work stays bounded per
file and needs deploy; nothing is disclosed and nothing wrong is stored.

**Checked in the code by the decider:** Read internal/formats/huggingface/xet_write.go (shard, shardXorbs, reassemble,
xorbCache.get/load) and xet/shard.go (checkSegment, File.Size). Confirmed: only load() spends xorbReloads, a cache hit costs
nothing, nothing bounds how often a file names one chunk range, and every byte is decoded, hashed and staged before the SHA-256
is compared. The pre-assessment is right on the path. It is wrong on the ceiling: Assemble (internal/uploads/held.go) never asks
admitStaged again, only start and Append do, so parallel shards each pass the check at zero and stage a full file each
(Q-STOR-561 accepts bodies in flight). The decisive fact it left unchecked I read in xet-core's source (main, not the pinned
1.8.2; read, not run): xet_data/src/deduplication/file_deduplication.rs and defrag_prevention.rs. A file of identical chunks
(zeros) is sent as one xorb of one chunk and one segment per chunk naming it again: allow_dedup_on_next_range(1) returns true at
a rolling average of 1.0, because the refusal needs dedup_range_size < chunks_per_range. So the attack's shard is exactly what
hf_xet sends for a real file, and the recommended bound (1,000 x stored bytes, floor 1 GiB) refuses every such file above 1 GiB.
R-HF-031 already states that a shard can name one chunk many times and the file is bounded by its own size.

### SR-099: document

A blob mount and a virtual push's link never ask the endpoint's digest exposure of the source (does not hold).

**Chosen:** No code. One row in the table 'What decides what' of docs/security/oci-uploads.md, written with SRL-REGISTRY-1,
which edits that page: the link asks no digest exposure of its source because a mount is a write and an endpoint with exposure
rules refuses every write as read-only (R-EP-013) before the link; a change that lets such an endpoint take writes must ask the
format's digest exposure of the source. The report's row is marked 'does not hold' at that landing.

**Why:** Unreachable by a central rule that binds every subject and is tested. A format hook for a state no request can reach
would be untestable contract surface; one sentence beside the mechanism keeps a later change from reopening it.

**Checked in the code by the decider:** internal/authz/exposure.go ExposureCeiling.Admits: on an endpoint in mode rules every
action but Read is CeilingReadOnly before any rule is read; an endpoint the configuration lacks is mode rules;
exposure_repository.go does the same. internal/authz/decide.go ceilingRefuses applies it first, for every subject.
internal/formats/oci/handlers_mount.go handleMount authorizes deploy on the target through the same request before
Ingest().Link, so it is refused there; a virtual push is a write too. internal/authz/e13_test.go:434 holds the rule ('a write on
an endpoint with exposure rules is 403 read-only'). linkSource (internal/formathost/ingest.go) does build the source request
without an exposure view, as reported, and its comment says why. The pre-assessment and the plan's second reading are right.

## Notes

The decider: All repository paths are relative to the landing checkout (HEAD 49a4e7d59a).
Everything was read, nothing built, run or measured, and nothing in the checkout was changed. Where I leave the pre-assessment:
- SR-097: document instead of its bound A. The bound refuses what hf_xet sends for a file of one repeated chunk (a file of zeros
above 1 GiB); no ratio can tell that file from the attack. - SR-104: a budget of walked files instead of a cap of 1,000
deletedFolder lines. - SR-101: 413 too_large for every repository class instead of 502 for a remote; a work-memory charge added.
- SR-102: the mark is the existing chart_files.unreadable of the row, not a new item property; the refusal is the upload's
invalid_chart; the job helm-describe goes. - SR-100: one integration case added, because only it sees the wiring that caused the
finding. - SR-099: one row on the security page instead of a plain drop. Client sources read from the public repositories, each
at main and not at the version the spec pins (hf_xet 1.8.2, Ollama 0.40.22). The requests named only the public files; the copies
lay in the deciding session's scratch folder and are not kept. -
xet-core: xet_data/src/deduplication/file_deduplication.rs, defrag_prevention.rs, xet_data/src/processing/file_upload_session.rs
- Ollama: server/auth.go, server/upload.go Not checked, for the builders: - SR-100: that the pinned Ollama asks every scope of a
challenge (point 7 of SRL-REGISTRY-1 is the run). - SR-103: PostgreSQL's plan and times for the insert (point 5 of
SRL-UPLOADS-1). - SR-104: CPU time of the worst case, derived as about 10^8 map steps per build. - SR-102: that no path besides
commitFill writes a remote's Helm row; I found none (mirror mode goes through the same fill). No finding needs the owner. The
decisions amended (Q-HELM-38, Q-HELM-42, ADR-541, H-590, Q-OCI-102's reach) are the development agent's; Q-HELM-41's owner part
is untouched. Seen beside the findings, not part of any package: a file reassembled from a Xet shard is held under the model's
plain binding (xet_write.go reassemble), so it counts toward storage.uploads.max_open_sessions (100 per caller and repository).
A commit of more than 100 large files uploaded by Xet may meet that cap. Read only, not shown. Order: SRL-OCICAT-1,
SRL-UPLOADS-1 and SRL-REGISTRY-1 can start at once and side by side. SRL-HF-1 follows SRF-HF-1 (commit.go). SRL-HELM-1 follows
SRF-OWN-1 (helm/copy.go).

The first reader: All findings were read statically in the landing-sr checkout; nothing was built, run or measured. No finding
needs the owner: earlier decisions or precedent settle each choice (Q-OCI-102, H-3637, Conan's copy rule, the R-HF-038 table).
Statements about clients that the builder must check in the client's source or with one run, because I did not: - how hf_xet
1.8.2 lays out constant or highly repetitive files (SR-097's factor) - that Ollama requests every scope of a challenge that
names two (SR-100) - how many deletedFolder lines huggingface_hub writes in one commit (SR-104) The decisions that would be
amended (Q-HELM-42 for SR-102, ADR-541 and H-590 for SR-103) were made by the development agent, not by the owner. Q-HELM-41,
which the owner decided in part, is not touched.
