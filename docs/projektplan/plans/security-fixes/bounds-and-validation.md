# Security fixes · Remote settings, kept credentials, stored upstream headers, and values the database refuses

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


Read on 2026-12-23 at `089f8c4ae3` (main). Everything below was read, nothing was built or run.

## Verdicts

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-027 | holds | `internal/repository/delegated.go:43-72`, `:83-93`, `:105-140`, `:184-191`; the use of the keys: `internal/proxy/upstream/source.go:144-156`, `:187-227`, `:236-244`; `internal/formats/terraform/remote_modules.go:414-487` | `credentialMoves` compares `url` for the password only. The SSH key moves only with a new pinned host, the S3 secret only with a new `sendCredentials` host, the Google key never (`of()` answers false). The upstream's download answer names the object the key fetches, so the upstream is who directs the key. Beyond the report: a new `extraHosts` entry that is an AWS S3 or Google storage host receives the signature or the token without `sendCredentials`, and is not compared either. |
| SR-028 | holds differently | `internal/proxy/fetch.go:811-829`; `internal/formathost/remote.go:367`, `virtual_remotes.go:112`, `query.go:51`; `internal/formats/terraform/remote.go:151`; `internal/formats/generic/remote.go:72-80`; `internal/proxy/metadata.go:511`, `:636-641`; `internal/config/outbound.go:28-29` | 22 of the 24 formats bound every document by their own `MaxDocumentBytes` (at most 256 MiB, conda), whatever the setting says. Only Terraform and generic declare none, and both refuse in `PrepareFill` before anything is read into memory (16 MiB, 12 KiB): there a high value reaches the spool, not the memory. What holds: an operator who lowers `proxy.max_metadata_bytes` is overruled by an Owner, up to the format's bound, and a fill reads the whole document into memory for a cache that then throws it away. **`limits.maxArtifactBytes` above the system value is no defect:** OCI, Hugging Face and Ollama store 150 GiB as the value in the field while `proxy.max_artifact_bytes` is 10 GiB (Q-HF-11, Q-HF-68, Q-OLL-11, Q-OCI-305), and artifacts are streamed. The report's recommendation to cap both would break those three formats; its text should be corrected for artifacts. |
| SR-029 | holds | `internal/outbound/factory.go:447-469`, `internal/outbound/link.go:45`; `internal/proxy/metadata.go:540`, `:728`, `:759-761`, `:803-808`, `:849-858`; `internal/proxy/artifact.go:523-525`, `:781`; `internal/proxy/resume.go:284-285`; migrations `00014:38-39`, `00002:73,82`, `00055:59` | No transport of Quader sets `MaxResponseHeaderBytes` (Go's default: 10 MiB). Two effects beyond the report, neither needs a hostile upstream: a media type longer than 255 characters violates the CHECK of `remote_cache_entries.media_type` and fails the document's fill on every attempt, and an `ETag` with a byte from 0x80 (allowed by HTTP as obs-text) is refused by the `text` column as no UTF-8, with the same result. |
| SR-010 | holds | `internal/formats/huggingface/lfs.go:27-30`, `:122-150`, `:154-207`, `:272-317`; `internal/uploads/bound.go:36-56`; `internal/config/storage.go:367-368`; `internal/formathost/grants.go:122-147` | At the defaults (`uploads.max_size` 150 GiB, `part_size` 16 MiB) one object has up to 9,600 parts and a batch of 1 MiB 1,000 objects: 9.6 million signed URLs, all in memory before the first byte is written. A repeated object is signed again. The reviewer's cap of 20,000 parts would refuse real uploads: a batch of the pinned client holds 256 objects (spec page, line 128), and 256 files of 5 GB are about 76,500 parts of 16 MiB. |
| SR-048 | holds | `internal/meta/postgres/queries/oci_untagged.sql:11-12`, `maven_sweep.sql:9-10`, `oci_tag_history.sql:24-25`; `internal/formatdata/oci/sweep.go:162-169`, `internal/formatdata/maven/sweep.go:167-172`; `internal/repository/document.go:289-324`, `:390-407`; `internal/repository/validate.go:177-189`; `internal/formats/catalog/settings.go:172-199` | As reported. More of the same root: the two other integer settings are read in Go into an `int`, where `2.0` fails the whole decode and the reader silently takes the defaults: `rpm.depth` (`internal/formats/rpm/settings.go:31-41`) and `vsx.minimumReleaseAge` (`internal/formats/vsx/settings.go:25-39`), so a remote told to wait 30 days waits 7. A fix in SQL alone would leave those. |
| SR-061 | holds | `internal/signatures/job/job.go:381-431`, `:467-509`; `internal/signatures/scheme/sigstore/bundle.go:129-153`, `read.go:62-104`, `:127-140`; `internal/signatures/scheme/all/all.go:92-160`; `internal/signatures/store/store.go:466-486`; `internal/meta/postgres/queries/signatures.sql:222-235`, `signature_trust.sql:569`, `:624`; migration `00092:36`, `:44` | Wider than reported, without any U+0000: `predicate_type` carries a CHECK of 512 characters and `signer` one of 64 KiB, and no scheme bounds either, so a long predicate type or long subject names stop the job the same way. A kept bundle with the escape in a member the parser skips passes the write (`bytea`) and then fails the trust job's `SignatureHeld` and npm's `SignaturePublicProvenance`, which cast it to `jsonb`. The step before the checks has the same shape: `Discoverer.Discover` (`internal/formathost/discover.go:45-54`) ends the run at the first item whose recording fails, with the cursor left before it. |
| SR-329 (rider) | holds | `internal/repository/delegated.go:51-61`, `:144` | The branch lets every kept value through; the neighbour `pathMoves := stored == nil \|\| …` takes the careful side. No path to it found, as the report says. |
| SR-257 (rider) | holds | `internal/repository/upstream_ops.go:866-927` (the refusal at `:890` asks for `!accountSet`), `:1029-1041`; `delegated.go:44` | The keep marker inside `account.password` passes as a new account. |
| SR-328 (rider) | holds as described, no impact found | `internal/formatdata/ollama/remote.go:50-71`; `internal/app/wire_formats.go:1063-1078` | Answered by a recorded decision, not by code: see SRF-KEEP-1. |
| SR-277 (rider) | holds | `internal/proxy/fetch.go:787-807`, `internal/proxy/metadata.go:819-825` | `mime.ParseMediaType` returns the type together with the error of a malformed parameter; both functions drop it. |
| SR-326 (rider) | holds | `internal/proxy/upstream/ratelimit.go:255-261`; the clamped siblings `:168`, `:231` | One missing `min` before the product. |
| SR-245 (rider) | holds | `internal/formats/helm/chart/chart.go:211-234`; `internal/meta/postgres/queries/helm.sql:27`, `helm_remote.sql:16` | `sanitize` leaves the annotations out. |
| SR-246 (rider) | holds | `internal/formats/pypi/index/parse.go:94`, `:108-118`, `:186-187`; `internal/formats/pypi/remote_yank.go:28-99`; migration `00247:10` | A reason of more than 512 characters is enough; the index's page then cannot be fetched at all. |
| SR-247 (rider) | holds | `internal/packages/writer.go:312-330`, `:355-364`; `internal/formats/rubygems/push.go:257`, `hooks_remote.go:68`; `queries/rubygems.sql:43` | `json.Valid` also accepts an unpaired surrogate escape, which `jsonb` refuses as it refuses the escape of U+0000. |
| SR-248 (rider) | holds | `internal/packages/dependents/dependents.go:52-78`; `internal/packages/runtimes/runtimes.go:88-107` | As reported. |
| SR-182 (rider) | holds | `internal/audit/row.go:120-141`, `:184-196`; `internal/audit/recorder.go:167` | A caller keeps its own refused request out of the audit trail; the text columns are cleaned, the details are not. |

## Packages

### SRF-KEEP-1: A stored SSH, S3 or Google key of a remote is asked for again when the remote's address or the hosts it can reach change

- **Findings:** SR-027 (riders: SR-257, SR-329, SR-328)
- **Size:** M: one Go function with its table, one refusal in the address operation, one line in the Terraform provider, a hint at three
  fields of one screen with renders, and five pages of documentation.
- **What is built:** the rule afterwards: *a kept secret stays only while everything that decides where it goes stays*. For a source key
  that is the upstream (its answers name what is fetched) and the hosts the key can reach.
  1. `remoteWriteRules` computes one move per key. The correct sibling is `credentialHostsWiden`, which compares the address first:
     - `ssh`: the `url` changed, or `knownHostsWiden`;
     - `s3`: the `url` changed, or `sendHostsWiden`, or a new `extraHosts` entry can match an Amazon S3 host (Decisions 2);
     - `gcs` (new): the `url` changed, or a new `extraHosts` entry matches `www.googleapis.com` or `storage.googleapis.com`.
     `credentialMoves.of` answers for the Google field, and `credentialMovesDetail` names which of the reasons applies.
  2. SR-329: on an update whose stored section does not load every move is true ("cannot compare" means "ask again").
  3. SR-257: `writeAddress` refuses the keep marker in `account.password` when the hosts that receive the credential change: 422
     `secret_value_required` at `/account/password`, with the comparison it already makes for a missing `account`.
     `SetUpstreamAccount` moves nothing and may keep the marker.
  4. The Terraform provider sends its write-only values again when a destination changes; `credentialDestinations()` lacks
     `/remote/sources/ssh/knownHosts` today, so a plan that adds a host key fails with the 422. It is added.
  5. The screen: `<quader-source-access>` takes the answer of `passwordAskedAgain` generalised to "the address differs from the stored
     one" and shows at each stored key the sentence the password field shows ("type it again to save, or remove it"); the placeholder
     "Stored. Leave empty to keep it." goes in that state. A host change is answered by the server's 422 at the field, as for the password.
- **Decisions:**

  1. When a changed address asks for a source key again:

     | Option | For | Against |
     |---|---|---|
     | (a) Any change of `url`, as for the password (recommended) | One rule for every kept secret (Q-REPO-503); another path of the same host can be another tenant's registry | An administrator who corrects a path types up to three keys |
     | (b) Only another origin | Less typing | Two rules side by side; the upstream of another path still directs the key |
     | (c) Leave it and document it with H-3738 | No work | The writer, not only a hostile upstream, then picks what a key it cannot read fetches |

     Decided as (a); the decision amends Q-REPO-503 and Q-TF-105 to Q-TF-107.

  2. Which new further host asks for the S3 or the Google key again:

     | Option | For | Against |
     |---|---|---|
     | (a) An entry that can match a host the key is sent to (recommended) | A click on "GitHub" does not ask for an S3 secret | A small matcher: the Google hosts are two fixed names; for S3 the pattern's literal tail is compared with `amazonaws.com` and `amazonaws.com.cn` |
     | (b) Any new entry (`pathHostsWiden`) | No matcher | Every one-click source host asks for keys it has nothing to do with |

     Decided as (a). A pattern the matcher cannot place (a bare wildcard) counts as a match.

  3. SR-328, the key an Ollama remote generates for itself: a changed address keeps it. Reason: it is no secret a person gave, it never
     leaves Quader, and what it signs names the token address of the host that asked, so a signature for a new host is worth nothing at
     the old one. Written into Q-REPO-503 as a named exception; a new key on every change would silently break the registration at the
     upstream.
- **Where:** `internal/repository/delegated.go` (`remoteWriteRules`, `credentialMoves`, `credentialMovesDetail`, the matcher),
  `internal/repository/upstream_ops.go` (`writeAddress`), `internal/tfprovider/repository_secret.go`,
  `web/src/app/features/repositories/upstream-model.ts`, `upstream-settings.ts`, `upstream/source-access.ts`, the two locale files,
  `api/openapi.yaml` (description of `sources`, about line 47739, and of the address operation, about 21078) with the generated copies.
- **Tests:** unit, no data beyond strings, milliseconds each:
  - `internal/repository`: the table of `TestR_TF_017_AKeptSourceKeyThatWouldGoElsewhereIsGivenAgain` rewritten (it asserts today that
    the Google key never moves): per key the address, a pinned host, a `sendCredentials` host, an S3 or Google pattern, a GitHub host
    (kept), a removal (kept); a stored section that does not load;
  - `internal/repository`: `SetUpstreamAddress` with the keep marker, moved (422 at `/account/password`) and not moved (accepted);
  - `internal/tfprovider`: one row more in the destinations test;
  - web unit: the hint for each stored key, none for a key that is not stored. Renders: the upstream details of a Terraform remote with
    three stored keys and a changed address, both schemes, wide and narrow.
  Cost: `make test` and `make web-test` under 0.1 s each; no integration case (the 422's path through the API is held by
  `test/integration/api/remote_credential_test.go`).
- **Gate:** integration `conventions`, `api`, `repository`, `terraformremote`, `tfprovider`; web gate with `web-i18n-check`,
  `web-test` and the renders of the repository settings; `generate-check` for the OpenAPI copies.
- **Docs:** spec R-REPO-033 (its table of what asks again), Q-REPO-503, `formats/terraform.md` R-TF-017 and Q-TF-105 to Q-TF-107;
  `docs/security/egress.md` (about line 198), `data-and-secret-flow.md` (about 113 to 126), `terraform.md` (about 369 to 377, which today
  names a new pinned host only); the manual's page of Terraform remotes where the module sources stand. H-3738 (a hostile upstream reads
  with the keys whatever it names on their hosts, `docs/security/terraform.md`) stayed open: GAP-17 closed it with allow-lists
  in chain 46; this package takes away only the writer's part.
- **Depends on / collides with:** nothing blocks it. GAP-17 (TERRAFORM-REMOTE-TRUST) changed the same screen component. Any
  package that takes SR-126 or SR-258 works in the same Go package, in other files. No overlap with SR-001, SR-002, SR-003-004 or
  KEY-LIST.
- **For the owner:** none.

### SRF-PROXY-1: What an upstream sends beside a file is bounded, and a remote can no longer raise the installation's document limit

- **Findings:** SR-029, SR-028 (riders: SR-277, SR-326)
- **Size:** M: small changes in two files of the engine that both findings touch, one line per transport, two declarations and one contract
  check; most of the time is the tests and five pages. They are one package because both change `fetch.go` and `metadata.go`.
- **What is built:**
  1. **The head is bounded where it is read.** `MaxResponseHeaderBytes` of 256 KiB in the transport of the outbound factory (every
     purpose uses it) and of the Bastion's link: a constant beside the other transport constants, no setting.
  2. **What the engine keeps of a head is bounded in one place.** One function of `internal/proxy` cleans the answer's head right after
     the exchange (`sendOnce`, beside `recordAnswer`), so the fill, the 304's renewal, the aliases, an artifact's entry, the stage of a cut
     download, a pass-through and a format's own `AcceptResponse` all see the same values:
     - `ETag`: kept when it is at most 1 KiB of the characters HTTP names for it in ASCII, otherwise dropped, so the next refresh fetches
       the document whole and never asks with `If-None-Match`;
     - `Content-Type`: as sent when it is at most 255 characters of printable ASCII; else its type without parameters; else none. The
       type counts also when a parameter is malformed (SR-277): `contentTypeBlocked` and `mediaType` use the type the parser returned.
     - The address the answer came from (`finalAddress`) is stored whole up to 8 KiB; a longer one, or one with bytes that are no ASCII in
       its query, is stored as scheme and host. It is a record of the origin (the cache's listing, the origin of a signature, the receipt
       statement); no fetch is built from it.
  3. **The document limit is a ceiling.** `limit()` takes the smallest of the repository's value, the system's and the format's for a
     metadata document. An artifact's limit stays the repository's value, else the system's.
  4. **Every remote format bounds its documents.** `formats.Validate` refuses a format with a remote adapter that declares no
     `MaxDocumentBytes`; Terraform declares its 16 MiB and generic its 12 KiB, so the bound holds while the bytes arrive and not only in
     `PrepareFill`. The contract's comment ("the smaller of it and `proxy.max_metadata_bytes` applies") becomes true for every format.
  5. **No read for nothing.** `fillDocument` reads the spooled document into memory only when `keepBytes` will keep it (at most an
     eighth of `proxy.metadata_cache_bytes`).
  6. SR-326: `resetOf` clamps the seconds before the product, through one helper for the three headers that carry seconds.
- **Decisions:**

  1. What a remote's `limits.maxMetadataBytes` above the system's value does:

     | Option | For | Against |
     |---|---|---|
     | (a) The smaller applies at the fetch; the API's description says so (recommended) | Holds also after the operator lowers the setting; no stored document becomes invalid | An Owner sees a higher number stored than applies |
     | (b) 422 at the write (the report) | Visible at once | The ceiling is configuration: after a change the next unrelated write of that remote is refused, and the repository service would need the proxy's settings |
     | (c) Drop the member | One knob less | A remote that wants a lower limit loses it |

     Decided as (a). The screen does not show this member, so no UI change.

  2. `limits.maxArtifactBytes`: unchanged. The three model and image formats store 150 GiB as their default above the system's 10 GiB, by
     decisions the installation relies on. What an operator has against a remote that stores too much is the storage quota, the spool's
     admission and the fetch slots; `docs/security/remote-repositories.md` says so in one sentence.

  3. Where the bound of the stored values is held:

     | Option | For | Against |
     |---|---|---|
     | (a) In the engine alone, by the one function above (recommended) | A bad value is dropped and the file is served | A later writer that reads a head another way is not caught |
     | (b) In addition a CHECK on the four columns (the report) | Fails closed | A CHECK that fires is exactly today's fault with a long media type: the fill fails on every attempt. It also needs a migration and its two areas |

     Decided as (a); the unit test drives every writer.

  4. An `ETag` over the bound: dropped, not a failed fetch. A document fetched once more costs bytes; a refused one costs the user the
     package.
- **Where:** `internal/outbound/factory.go`, `internal/outbound/link.go`; `internal/proxy/fetch.go` (`sendOnce`, `limit`,
  `contentTypeBlocked`), `internal/proxy/metadata.go` (`fillDocument`, `finalAddress`, `mediaType`), `internal/proxy/upstream/ratelimit.go`;
  `internal/formats/formats.go` (`Validate`), the descriptors of `internal/formats/terraform` and `internal/formats/generic`;
  `internal/config/outbound.go` (two doc texts), `api/openapi.yaml` (about 47891).
- **Tests:** unit, all in process with `proxytest` or `httptest`:
  - `internal/outbound`: an answer with a 1 MiB header value fails the request (1 MiB sent over loopback, some milliseconds);
  - `internal/proxy`: a table over the writers (a document, its 304, an alias, an artifact, a staged fill) with an `ETag` of 2 KiB and
    one with a byte 0xE9, a `Content-Type` of 300 characters, a redirect to an address of 9 KiB: the entry is stored, the next refresh
    asks without a validator (kilobytes, under 50 ms);
  - `internal/proxy`: `limit()` as a table; a document over the cache's share is not read from the spool again (a counting reader, a cache
    of 8 KiB, 2 KiB of document);
  - `internal/proxy`: `text/html; charset` on a tarball path answers `upstream_content_type_blocked`;
  - `internal/formats`: `Validate` refuses a remote format without the bound; `internal/proxy/upstream`: the reset of 9223372037 seconds.
  Cost: `make test` under 0.3 s; no leg grows with a format.
- **Gate:** integration `conventions`, `proxy`, `upstream`, `npm`, `ociremote`, `huggingfaceremote`, `genericremote`, `terraformremote`,
  `mirror`; `generate-check` (the configuration's reference and the OpenAPI copies). The change is shared engine code, so on the push the
  npm leg of the end-to-end tests runs, as for every such change.
- **Docs:** spec R-REPO-040 (which value applies, per kind), R-REPO-042 (a malformed parameter), R-REPO-025 or R-REPO-041 for what is kept
  of a head, one new decision block; `formats/npm.md` (about 1466). Security: `remote-repositories.md` (about line 128, and the head's
  bounds beside the body's), `nuget-remote.md` (45, 142), `npm.md` (252). `docs/developer/proxy.md` (the one place a head is read) and
  `docs/developer/formats.md` (the descriptor's bound is required). H-1730 (a catalogue call holds a whole document in memory) stays.
- **Depends on / collides with:** no other package of this group. Packages of other groups on the cost of decoding an upstream's
  documents (SR-012, SR-049 to SR-055, SR-218) work in the formats; one that changes `internal/proxy/metadata.go` should land after this
  one. No overlap with the builders at work.
- **For the owner:** none.

### SRF-LFS-1: The list of upload addresses for a large model is written piece by piece and has a bound

- **Findings:** SR-010 (riders: none)
- **Size:** S: one handler and its tests.
- **What is built:** the rule afterwards: *one batch costs a bounded number of signatures and the memory of one object's answer*.
  1. First pass, before a byte is answered: each object is decided as today (malformed, already held, over the session's bound), its parts
     are counted, and the running sum is held to 100,000 parts a batch. An object past the sum gets its own `error` with 413, whose text
     names the ways out: fewer files in one commit, or a larger `storage.uploads.part_size`. An object the batch already named with the
     same size is answered without actions, which the client reads as "nothing to send"; the first mention carries the upload.
  2. Second pass: the answer is written object by object, `transfer` after `objects`, each entry signed when its turn comes. The memory is
     one object's entry (at most 10,000 URLs, about 4 MiB), charged to the replica's memory guard with `workmem.Charge` for the largest
     object of the batch, as the Xet upload beside it does (`xet_write.go:227`).
  3. An error of the signer after the status line ends the connection, not a half answer that parses.
- **Decisions:**

  | Option | For | Against |
  |---|---|---|
  | (a) Written as it is signed, and at most 100,000 parts a batch (recommended) | 256 files of 5 GB (76,500 parts) pass at the default part size; the worst batch costs well under a second of signing instead of a minute and gigabytes | A single commit of more than about 1.5 TiB in one batch needs a larger part size |
  | (b) The report's 20,000 parts | A smaller answer | Refuses the uploads the protocol is for |
  | (c) Written as it is signed, no sum | Nothing refused | 9.6 million signatures for one request of 1 MiB stay possible |
  | (d) A part size that grows with the object | At most 1,000 parts an object | Changes the session's part positions and the wait of an early part (Q-HF-71); worth its own decision when real uploads pass (a) |

  Decided as (a). A constant, no setting: `storage.uploads.part_size` is the knob.
- **Where:** `internal/formats/huggingface/lfs.go` (`lfsBatch`, `batch.entry`, the constants).
- **Tests:** unit in `internal/formats/huggingface`, with the conformance kit's host: a batch of two objects whose declared sizes give
  120,000 parts at the smallest part size: the first is answered, the second carries 413, and the writer never holds more than one
  entry (a counting signer and a counting writer; sizes are declared, no bytes sent; the answer is about 15 MiB unless the test's URL
  signer returns short strings, which it should: then about 2 MiB, under 100 ms); a repeated object has actions once;
  `TestR_HF_027_TheBatchAnswersEachObject` keeps its rows. No new integration case: `TestR_HF_028_ObjectsAreUploadedByLFSAndCommitted` and
  the batch's statement count run as they are.
- **Gate:** integration `conventions`, `huggingfacelocal`, `bastion` (its Xet case asks a batch).
- **Docs:** `docs/spec/formats/huggingface.md` R-HF-027 (the table: the sum, a repeated object), R-HF-038 (the row "LFS batch"), one
  decision block; `docs/security/huggingface.md` ("What stands between the bytes and a stored file"). `docs/manual/formats/hugging-face.md`
  only if it lists the limits of an upload.
- **Depends on / collides with:** packages of other groups in the same format touch other files (SR-047 `refs_write.go`, SR-012
  `handlers.go`). None of the builders at work.
- **For the owner:** none.

### SRF-NUM-1: A number written as 7.0 in a repository's settings no longer stops the clean-up of every repository

- **Findings:** SR-048 (riders: none)
- **Size:** S: one function, three SQL expressions, one rule of the architecture tests.
- **What is built:** two rules, each sufficient alone:
  1. **A stored setting has one form.** `canonicalObject`, through which every format's settings pass before they are checked and stored,
     writes a number whose value is a whole number as a plain integer (`7.0` and `7e0` become `7`). The literal is bounded before it is
     evaluated (length, and a value within 2^53), any other number stays as sent and the schema judges it. This also mends the two readers
     in Go that fall back to their defaults.
  2. **A statement over every tenant's rows cannot fail on one row.** The three statements cast the member only where its text is one to
     four digits; anything else counts as "not set", the installation's value. The correct sibling is `quota.sql`, which casts through
     `numeric`; the digit test goes further, because it cannot overflow.
  3. The scan of the SQL files in `internal/archtest` (the one that holds the case-fold rule) refuses a cast of a format's settings member
     to a number without that test, so the next format's sweep has the rule from the start.
- **Decisions:**

  | Option | For | Against |
  |---|---|---|
  | (a) Store the plain form, and make the statements unable to raise (recommended) | A client that sends floats keeps working; JSON Schema says `7.0` is an integer; the Go readers are mended too | Two places |
  | (b) 422 for `7.0` | Strict | Refuses what the published schema accepts |
  | (c) SQL only | One place | `rpm.depth` and `vsx.minimumReleaseAge` keep falling back silently |

  Decided as (a). No migration of rows stored before (pre-alpha); the statements read them as "not set".
- **Where:** `internal/repository/document.go` (`canonicalObject`); `internal/meta/postgres/queries/oci_untagged.sql`,
  `maven_sweep.sql`, `oci_tag_history.sql` with their generated code; `internal/archtest`.
- **Tests:** unit in `internal/repository`: a table of literals (`7`, `7.0`, `7e0`, `7.5`, a very long and a very large one) through a
  create and a merge patch, bytes, microseconds; `internal/archtest`: a fixture with and one without the guard. Integration: the row
  written around the service goes into the case that already holds "one name that fails keeps no other from the sweep"
  (`test/integration/ocilocal/untagged_test.go:204`), and one row into `test/integration/mavenlocal/sweep_test.go`: two rows, no blobs,
  under 50 ms together, no new set.
- **Gate:** integration `conventions`, `repository`, `ocilocal`, `mavenlocal`; `generate-check` (the generated queries). No migration, so
  no `postgres` or `upstream`.
- **Docs:** spec R-REPO-008 or R-ARCH-008 (the stored form of a setting), a sentence in R-OCI-018 and R-MVN-009; `docs/developer/repository-documents.md`
  and `docs/developer/database.md` (the rule for casts of settings). No gap is touched.
- **Depends on / collides with:** none. SRF-KEEP-1 is in the same Go package, in other files.
- **For the owner:** none.

### SRF-TEXT-1: One signature with unusual text no longer stops the checking of all others

- **Findings:** SR-061 (riders: none)
- **Size:** M: a small shared package, the check in the dispatch of the schemes, the two places where a run stops at one row, tests at
  three levels.
- **What is built:**
  1. **The shared rule for text the database takes:** a leaf package, `internal/storedtext`, standard library only, beside
     `internal/textfold`. `Clean` (bytes that are no UTF-8 and U+0000 become U+FFFD, the rule `internal/auth/principal/claimstate.go`
     already has), `Cut` (the same, at most n characters), `JSON` (a document with every string so cleaned, unpaired surrogate escapes
     included; returned as it is when it holds no escape at all), `Storable` (whether a document would pass unchanged). Its entries in the
     lists of `internal/archtest` (layers, what a format may import).
  2. **The result of every scheme is checked in one place.** `settle` of `internal/signatures/scheme/all`, through which every verdict of
     every scheme passes and which already turns a panic into `malformed`, refuses a result the row cannot hold: U+0000 in the predicate
     type, the signer, a key identifier or the evidence is `malformed` with `content_unreadable`; a predicate type over 512 characters or a
     signer over 48 KiB (what the column writes out of it stays under its 64 KiB) is `malformed` with `limits_exceeded`. Bytes that are no
     UTF-8 in a key identifier (old certificates in Latin-1) become U+FFFD and do not refuse a real signature. The upload of attestations
     (`CheckUpload`) passes the same function.
  3. **One row never ends the run.** In `one`, a write the database refuses for its data (`postgres.IsDataError`, offered by the signature
     store, which already imports it) takes the path of a check that could not run: attempts, back-off, `failed` after the last, retried
     daily, a warning with the signature's number and the SQLSTATE. `Discover` logs and passes the item, so its cursor moves on (today R-SIG-011 and the function's comment say a store error ends the pass; both are amended for an error of the data). Every other error of the database
     ends the run as today. The correct sibling is the usage buffer (`internal/limits/usage/buffer.go:347-383`).
- **Decisions:**

  1. A statement or a certificate with U+0000:

     | Option | For | Against |
     |---|---|---|
     | (a) `malformed`, `content_unreadable` (recommended, the report's) | No real signer writes it; what is shown is what was signed | — |
     | (b) Cleaned and judged | Shows something | A valid signature would show a text that is not the signed one |

  2. A write refused although the check above passed (a case nobody foresaw):

     | Option | For | Against |
     |---|---|---|
     | (a) As a check that could not run (recommended) | Claims nothing about the signature; the existing back-off, the gauge and the daily retry apply; the gate refuses it as not checked | Five attempts before it rests |
     | (b) `malformed` at once | One attempt | Blames the signature for what may be a fault of Quader's |

  Both decided as (a).
- **Where:** new `internal/storedtext`; `internal/archtest` (its lists); `internal/signatures/scheme/all/all.go`;
  `internal/signatures/job/job.go` (`one`); `internal/signatures/store` (the test for a refused write); `internal/formathost/discover.go`.
- **Tests:** unit: `internal/storedtext`, a table (an escape, an escaped backslash before `u0000`, an unpaired surrogate, bytes that are no
  UTF-8, a cut inside a character), microseconds; `internal/signatures/scheme/all`, one result per rule through a stub verifier, and one
  DSSE statement of a few hundred bytes through the sigstore scheme with the helpers its tests have; `internal/signatures/job`, with the
  fake store: a refused write defers its row, the second row is checked, the run ends without an error; `internal/formathost`: the pass
  goes on behind a refused item. Integration `signatures`: one case in `trust_test.go`, two rows of two repositories, the first with a
  predicate type of 600 characters: the real columns, the run ends, the second is checked (bytes, about 0.2 s).
- **Gate:** integration `conventions`, `signatures`. No migration.
- **Docs:** `docs/spec/signatures.md` R-SIG-011 (one row never ends a run), R-SIG-013 (two rows in the table of bounds), R-SIG-005, one
  decision block; `docs/security/artifact-signatures.md` (what a hostile signature can reach; H-1166 stays: it is about the parsers'
  process); `docs/developer/signatures.md`, `docs/developer/database.md` (the rule for foreign text and the new package).
- **Depends on / collides with:** SRF-TEXT-2 uses its package. A package of another group on SR-144 changes `judge.go`, another file.
  SR-003-004 builds "a panic contained per row" for the malware worker: the same idea in another job, no shared file.
- **For the owner:** none.

### SRF-TEXT-2: A package whose description holds a character the database refuses can be stored, and no such character keeps an event out of the audit trail

- **Findings:** none of the Medium ones (riders: SR-182, SR-245, SR-246, SR-247, SR-248). It is cut off SRF-TEXT-1 because it changes the
  shared writer of every format and needs those formats' gates; it holds only Low findings and can wait or be dropped without
  touching another package.
- **Size:** S to M: five places, each a call into `internal/storedtext`; the gate is the larger part.
- **What is built:** the rule afterwards: *what Quader reads out of a package for its screens is cleaned at the one place that writes it*.
  1. `packages.Writer`: the attributes of a version and the properties of a file pass `storedtext.JSON` before the statement (SR-247).
  2. `dependents.clean` and `runtimes.clean`: every text is cleaned before it is measured and compared (SR-248).
  3. RubyGems' specification, which has a column of its own, at its two `json.Marshal` places (SR-247).
  4. Helm's `sanitize` covers the annotations, names and values (SR-245).
  5. PyPI: the reason of a yank is cleaned and cut to the column's 512 characters where the page is parsed, in both forms (SR-246). A long
     reason of an honest maintainer makes a project's page unfetchable today, which makes this the most useful line of the package.
  6. The audit writer: the details and the journal entry of an event are cleaned after the scrubber (SR-182).
- **Decisions:** refuse or clean at the shared writer:

  | Option | For | Against |
  |---|---|---|
  | (a) Clean: U+FFFD in the shown fact, the file itself untouched (recommended) | A remote can store what its upstream serves; no format is left out | The page shows a replacement character |
  | (b) Refuse at the writer | An upload gets an error | A remote's file stays unfetchable for good, and the refusal comes after the bytes are stored and names no field |

  Decided as (a); a format that wants to refuse an upload keeps its own check before the writer.
- **Where:** `internal/packages/writer.go`, `internal/packages/dependents/dependents.go`, `internal/packages/runtimes/runtimes.go`,
  `internal/formats/rubygems/push.go`, `hooks_remote.go`, `internal/formats/helm/chart/chart.go`, `internal/formats/pypi/index/parse.go`,
  `internal/audit/row.go`.
- **Tests:** unit, bytes and microseconds, one table per place: the writer's two functions, the two `clean`, `sanitize`, the parsed page in
  both forms (600 characters, U+0000), `toRow` of an event with U+0000 in its details. One integration case for all of it, in
  `packages`: a version with such attributes, properties and dependencies is written and read back (one transaction, about 50 ms). No
  case per format.
- **Gate:** integration `conventions`, `packages`, `audit`, `pypiremote`, `helmremote`, `rubygemslocal`, `rubygemsremote`, `npm`.
- **Docs:** spec: the requirement of the shared package model (cleaned facts), `formats/pypi.md` R-PYPI-012 (the cut);
  `docs/security/audit.md` (about 129 to 134: "removes NUL bytes" becomes true for the details); `docs/developer/packages.md` and
  `docs/developer/audit.md`.
- **Depends on / collides with:** after SRF-TEXT-1 (the shared package). SR-001 and SR-002 add audit events but do not change
  `internal/audit/row.go` as far as planned: check at landing. Packages of other groups on RubyGems, Helm and PyPI (SR-044 to SR-046,
  SR-050, SR-055, SR-056) work in other files of those formats, but `hooks_remote.go` of RubyGems may meet SR-202.
- **For the owner:** none.

## Order

1. **SRF-NUM-1** first: the smallest change against the widest effect (one project's Owner stops the clean-up of all).
2. **SRF-TEXT-1**: the same kind of effect across projects; it also carries the shared package.
3. **SRF-KEEP-1** and **SRF-PROXY-1**, in either order or side by side: no shared file.
4. **SRF-LFS-1**: independent, needs a token with deploy.
5. **SRF-TEXT-2** last, after SRF-TEXT-1.

SRF-NUM-1, SRF-TEXT-1, SRF-KEEP-1, SRF-PROXY-1 and SRF-LFS-1 share no file and can be built at the same time; only SRF-TEXT-2 waits.

## Not planned

Every Medium finding of the group has a package. Looked at and left, none of them in a function a package above changes:

- **SR-126, SR-127, SR-258, SR-297** (Low, Info): the other instances of "a kept or mounted secret follows a change of its target". Four
  files of their own. Worth one small package when the Low findings are taken: the proxy's password and the assistant's key compare
  scheme, host and port as the transport does (amending Q-REPO-572 and Q-AGENT-28); `sendCredentials` takes no pattern whose wildcard
  is not below a named domain (narrows H-610); a mounted reference is refused on a plain `http` address. The folder binding itself is the
  owner's decision of 2026-11-29 (Q-REPO-493); the package would add the scheme and leave the port, written down there.
- **SR-275, SR-138, SR-158**: same class, unrelated code (a client certificate at a proxy, a storage connection, a restore).
- **SR-124, SR-125** (Ansible; apk, conda, RPM): text columns of single formats. With `internal/storedtext` in place each is one call where
  the row is built; they belong to whoever next works in those formats.
- **SR-320, SR-322, SR-308, SR-288, SR-096** (the management API's bodies, cursors and filters): the caller's own request fails, nobody
  else's. One package for the API's decoder and the cursors, using `storedtext.Storable`.
- **SR-188, SR-323, SR-289, SR-324**: other writers of the same shape (a job's end, the downloads list, a Bastion's reports, the
  `User-Agent` at sign-in). SR-324 lies in `internal/auth/session/store.go`, which the SR-001 builder is changing now.
- **SR-321**: the texts of a Hugging Face commit; it belongs with SR-047, the tag's name in the same request path.
- **SR-011**: the same "bound per item, none on the sum" in Ollama's model list; another function and another group.

## Notes

- **Corrections for the report.** SR-028: the artifact half is decided product behaviour, and a document's memory use was bounded per
  format already; the severity for what is left is nearer to Low. SR-010: the proposed cap refuses real uploads. SR-029: the two failed
  fills (a long media type, an `ETag` with a byte from 0x80) are missing. SR-048: the two readers in Go are missing. SR-061: the two
  length checks of the table and the cast of the evidence are missing.
- **Not verified, only read or known:** that PostgreSQL refuses `7.0::int`, U+0000 in `text` and its escape in `jsonb` (documented
  behaviour, not run here); that the pinned Hugging Face client skips an entry without actions when the batch names an object twice, and
  what it prints for an object's `error` (the spec page marks the first as read in the client's code for a stored object; the builder
  should read both in the pinned version before SRF-LFS-1 fixes the wording); the cost of one signature and the size of one URL, on which
  "well under a second" and "about 4 MiB" rest; that no real registry sends a head above 256 KiB.
- **The stored origin address.** The readers found of the stored address are the cache's listing, the origin of a signature (its discovery
  asks only whether it is empty), the receipt statement, and the resume of a cut download (`internal/proxy/resume.go:196`), which sets it
  as the resumed answer's address. The field `URL` that `getEntry` fills (`internal/proxy/store.go:94`) has no reader in the package. So the
  origin alone is enough for an address over the bound; the builder confirms that no format resolves a relative link against the resumed
  answer's address.
- **`unstoredDocument`** (`internal/proxy/metadata.go:653`) holds a document in memory when the object store is down, and `bytesOf` reads a
  document per reader. Both stay bounded by the format's bound and are left: charging them belongs to the packages on the cost of
  decoding upstream documents.
- **Left open on purpose:** H-610, H-970, H-1166, H-1730, H-3534 and H-3738. No package closes a gap; SRF-KEEP-1 takes the writer's part out
  of what H-3738 describes.
- New decision blocks take their numbers at landing (`docs/projektplan/open.md` lists the free ones). No package here has a migration.
