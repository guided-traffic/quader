# Quader · Security review report

Defensive review of the whole source tree at the code of commit `4cbed434e1`, ended 2026-12-23. Static review only: no code was
changed, nothing was built, run or sent to a running system. The review itself fixed nothing: the findings are collected here so
that a later session can hand them to several builders in parallel; [what was fixed since](#fixed) is marked. Each finding has
its place, its trigger, its fix and its test, and names the findings it depends on.

The report is this page and the directory [security-review/](security-review/): this page holds how the review ran, its limits
and the list of every finding; one file per module and per sweep holds the findings in full, the documented gaps met again, what
was checked and found sound, and what was not read. [security-review/cryptography.md](security-review/cryptography.md) lists
every asymmetric, MD5 and SHA-1 use met.

## Result

329 findings: 4 High, 58 Medium, 196 Low, 71 Info.

| Severity | Confirmed | Suspicion | Together |
|---|---|---|---|
| Critical | 0 | 0 | 0 |
| High | 4 | 0 | 4 |
| Medium | 54 | 4 | 58 |
| Low | 169 | 27 | 196 |
| Info | 49 | 22 | 71 |
| **All** | 276 | 53 | 329 |

`Confirmed` means the reviewer traced the whole path in the code, from the entry to the missing or wrong check to the sink; it
does not mean the flaw was shown on a running system. `Suspicion` says in its text what could not be verified. A severity is its
reviewer's judgement and was not levelled across reviewers.

## How the review ran

By the owner's words of 2026-12-23: "NEIN STOP!!!! Kannst von Vorne anfangen." (the review starts again from module 1, so every
module is read at one state of the code), "Du kannst nun kompllet parallel arbeiten." and "Jetzt also erstmal alles Sammeln ohne
direkt zu fixen."

1. **Modules.** The tree is cut into 19 modules; the scope and the focus of each stand at the head of its file. Every module got
   a reviewer of its own that did not know the earlier run's findings.
2. **Rounds.** After a module's first round a further reviewer read what the rounds before it had left unread, until a reviewer
   saw no use in another round, four rounds at most. Five modules reached that bound with parts unread (6, 8, 14, 16 and 18).
3. **The earlier run.** The second round of modules 1 to 10 traced the findings of the run of 2026-12-18 (`SEC-001` to
   `SEC-057`, at commit `49704f74cf`) again at today's code: [the earlier run's
   findings](#the-earlier-runs-findings-at-todays-code).
4. **Sweeps.** A reader named the flaw classes the modules' findings share, 14 of them, and one reviewer per class searched the
   whole tree for further places of that class.
5. **Duplicates.** A last reader compared all 348 findings: 19 described a flaw another finding already held. Each of those
   stands, as it was written, inside the finding that was kept.
6. **No second check.** A finding is entered as its reviewer reported it; it is not checked a second time here, the fixing
   session does that (owner, 2026-12-18).

The identifiers are final. They carry the prefix `SR-` because `SEC-<n>` is the feature catalogue's id space ([security scanning
and curation](../features/security-scanning-and-curation.md)). The findings are numbered by severity, then by module: a lower
number is never less severe than a higher one.

### Modules

| # | Module | Rounds | Findings | High | Medium | Low | Info | Bound reached |
|---|---|---|---|---|---|---|---|---|
| 1 | [HTTP edge](security-review/module-01-http-edge.md) | 2 | 6 |  | 1 | 3 | 2 |  |
| 2 | [Authentication](security-review/module-02-authentication.md) | 2 | 11 | 1 | 1 | 5 | 4 |  |
| 3 | [Authorization core](security-review/module-03-authorization-core.md) | 4 | 15 |  | 2 | 9 | 4 |  |
| 4 | [Management API handlers, files a to m](security-review/module-04-management-api-a-to-m.md) | 2 | 10 |  |  | 10 |  |  |
| 5 | [Management API handlers, files n to z](security-review/module-05-management-api-n-to-z.md) | 3 | 11 |  | 1 | 7 | 3 |  |
| 6 | [Registry formats and uploads](security-review/module-06-registry-formats-and-uploads.md) | 4 | 14 |  | 4 | 9 | 1 | four rounds, parts still unread |
| 7 | [Language formats](security-review/module-07-language-formats.md) | 4 | 11 |  | 1 | 9 | 1 |  |
| 8 | [OS and infrastructure formats](security-review/module-08-os-and-infrastructure-formats.md) | 4 | 23 |  | 12 | 11 |  | four rounds, parts still unread |
| 9 | [Outbound requests, proxy, mirror, virtual](security-review/module-09-outbound-proxy-mirror-virtual.md) | 4 | 13 |  | 3 | 6 | 4 |  |
| 10 | [Stored content and file serving](security-review/module-10-stored-content-and-file-serving.md) | 4 | 17 |  | 1 | 12 | 4 |  |
| 11 | [Cryptography, repo-wide, and the signing packages](security-review/module-11-cryptography-and-signing.md) | 2 | 10 |  |  | 5 | 5 |  |
| 12 | [Bastion](security-review/module-12-bastion.md) | 4 | 14 |  | 3 | 8 | 3 |  |
| 13 | [Backup, import, configuration, logging, CLI](security-review/module-13-backup-import-configuration-logging-cli.md) | 3 | 13 | 1 |  | 10 | 2 |  |
| 14 | [Scanners, external processes, the format host](security-review/module-14-scanners-processes-format-host.md) | 4 | 14 | 1 | 5 | 6 | 2 | four rounds, parts still unread |
| 15 | [CI federation, the assistant, documentation search](security-review/module-15-ci-federation-assistant-docs-search.md) | 2 | 9 |  | 1 | 4 | 4 |  |
| 16 | [SQL and coordination, deployment artefacts, secrets in the repository](security-review/module-16-sql-coordination-deployment-secrets.md) | 4 | 17 |  |  | 12 | 5 | four rounds, parts still unread |
| 17 | [Web UI and untrusted markup](security-review/module-17-web-ui-and-untrusted-markup.md) | 2 | 9 |  | 1 | 7 | 1 |  |
| 18 | [Formats added after the first commit](security-review/module-18-formats-added-later.md) | 4 | 15 |  | 6 | 8 | 1 | four rounds, parts still unread |
| 19 | [Shared format machinery and packages no module names](security-review/module-19-shared-format-machinery.md) | 2 | 8 |  | 2 | 2 | 4 |  |

### Sweeps

| # | Flaw class | Findings | High | Medium | Low | Info |
|---|---|---|---|---|---|---|
| 1 | [A read or serve gate is applied on the main route and missing on a sibling path to the same bytes or names](security-review/sweep-01-gate-skipped-on-sibling-path.md) | 6 |  |  | 5 | 1 |
| 2 | [The fine-grained authorization or ownership decision is skipped, taken late or taken on another coordinate on one branch of a format handler](security-review/sweep-02-fine-decision-skipped-or-wrong-coordinate.md) | 2 |  |  |  | 2 |
| 3 | [A filter, an id or a reference is resolved before the access decision, so the answer tells a hidden thing from a missing one](security-review/sweep-03-existence-oracle-before-decision.md) | 5 |  |  | 5 |  |
| 4 | [What a foreign document decodes to is not bounded by, or charged for, more than its byte size](security-review/sweep-04-decoded-size-not-bounded-by-input.md) | 9 |  | 6 | 3 |  |
| 5 | [Work that grows faster than the input (or runs per request over stored data) in a loop that never looks at the context](security-review/sweep-05-superlinear-work-no-context.md) | 6 |  | 1 | 4 | 1 |
| 6 | [An answer, error or cursor carries fields that reach beyond what the operation's permission covers](security-review/sweep-06-answer-wider-than-callers-scope.md) | 11 |  |  | 8 | 3 |
| 7 | [Each item is bounded but their number or sum is not: multipart parts, batch members, rows per scope, cache entries counted not weighed](security-review/sweep-07-per-item-bound-without-sum-bound.md) | 5 |  |  | 4 | 1 |
| 8 | [A second write path (copy, move, promote, import, remote fill) does not apply the rules the format's publish applies](security-review/sweep-08-copy-hook-not-like-publish.md) | 4 |  | 1 | 3 |  |
| 9 | [Quader decides on one reading of a document and a client (or a second parser in Quader) takes another](security-review/sweep-09-two-readers-disagree.md) | 9 |  | 4 | 4 | 1 |
| 10 | [A caller's, a publisher's or an upstream's value is written into a served URL, document, command or report without the escaping of that output's language](security-review/sweep-10-unescaped-value-in-generated-output.md) | 5 |  |  | 3 | 2 |
| 11 | [A foreign text or number reaches a PostgreSQL parameter or cast in a form the database refuses, so a transaction, a batch or a sweep fails instead of the input being refused](security-review/sweep-11-unvalidated-value-into-postgres.md) | 10 |  | 1 | 4 | 5 |
| 12 | [A number from a cursor, a query, a header or a file is used in arithmetic or as an index without a lower and upper bound](security-review/sweep-12-caller-number-unchecked.md) | 6 | 1 | 1 | 2 | 2 |
| 13 | [A write that mints a credential, changes what is trusted or redirects where secrets go carries no recent-authentication mark although its siblings do](security-review/sweep-13-missing-recent-auth-on-sensitive-write.md) | 7 |  |  | 6 | 1 |
| 14 | [A stored secret is kept when a write changes who receives it or who directs its use](security-review/sweep-14-kept-credential-survives-target-change.md) | 4 |  |  | 2 | 2 |

## Limits of the review

- **Static reading only.** No finding was reproduced; no client was run against a server. Where a finding rests on how a client
  reads a document, that behaviour is the reviewer's knowledge of the client, not an observation.
- **Not everything was read.** Each file ends with *Not reviewed*: the files and questions still open when its last round ended.
  Modules 6, 8, 14, 16 and 18 stopped at four rounds with security-relevant parts unread; a sweep says at its head how many of
  the places it listed it read.
- **No second check.** Neither the findings nor the rows under *Checked and found sound* were verified by a second reader. Later
  rounds did overturn single rows an earlier round had called sound; such a row then stands beside the finding that contradicts
  it, and the finding says so.
- **Documented gaps are not findings.** A flaw the project has already written down (an `H-` id on the security pages or in the
  spec) stands in the table *Documented gaps the review met again* of its file, with the reviewer's severity; only where it was
  judged High, or where the code goes beyond what the gap's text says, a finding names it.
- **The code moves.** The lines named are those of commit `4cbed434e1`.

## Fixed

**Every finding that gets a fix is fixed: 319 of the 329,** 4 High, 58 Medium, 186 Low and 71 Info, from 2026-12-23 to
2026-12-25. The other ten get none. Eight are written down as gaps, with no change of the code, and their rows stay as they
were: SR-075 (H-394), SR-082 (H-5060), SR-097 (H-5017), SR-121 (H-5062, H-5063), SR-134 (H-552), SR-140 (H-5064), SR-178
(H-5035) and SR-256 (H-18). Two do not hold: SR-099, as [oci-uploads.md](../security/oci-uploads.md) says why, and SR-241
([second readings](#second-readings)). So the list is through since 2026-12-25; what is still built are rows found on the way,
which stand in [the plan](plans/security-fixes-plan.md#the-queue).

A fixed finding keeps its text; its row below says `Fixed` and its text names the change and, where something stays open, the
gap that holds it. Fixed: the four High (SR-001 to SR-004), the 58 Medium (SR-005, SR-006, SR-007, SR-008, SR-009, SR-010,
SR-011, SR-012, SR-013, SR-014, SR-015, SR-016, SR-017, SR-018, SR-019, SR-020, SR-021, SR-022, SR-023, SR-024, SR-025, SR-026,
SR-027, SR-028, SR-029, SR-030, SR-031, SR-032, SR-033, SR-034, SR-035, SR-036, SR-037, SR-038, SR-039, SR-040, SR-041, SR-042,
SR-043, SR-044, SR-045, SR-046, SR-047, SR-048, SR-049, SR-050, SR-051, SR-052, SR-053, SR-054, SR-055, SR-056, SR-057, SR-058,
SR-059, SR-060, SR-061 and SR-062) and 257 Low and Info (SR-063, SR-064, SR-065, SR-066, SR-067, SR-068, SR-069, SR-070, SR-071,
SR-072, SR-073, SR-074, SR-076, SR-077, SR-078, SR-079, SR-080, SR-081, SR-083, SR-084, SR-085, SR-086, SR-087, SR-088, SR-089,
SR-090, SR-091, SR-092, SR-093, SR-094, SR-095, SR-096, SR-098, SR-100, SR-101, SR-102, SR-103, SR-104, SR-105, SR-106, SR-107,
SR-108, SR-109, SR-110, SR-111, SR-112, SR-113, SR-114, SR-115, SR-116, SR-117, SR-118, SR-119, SR-120, SR-122, SR-123, SR-124,
SR-125, SR-126, SR-127, SR-128, SR-129, SR-130, SR-131, SR-132, SR-133, SR-135, SR-136, SR-137, SR-138, SR-139, SR-141, SR-142,
SR-143, SR-144, SR-145, SR-146, SR-147, SR-148, SR-149, SR-150, SR-151, SR-152, SR-153, SR-154, SR-155, SR-156, SR-157, SR-158,
SR-159, SR-160, SR-161, SR-162, SR-163, SR-164, SR-165, SR-166, SR-167, SR-168, SR-169, SR-170, SR-171, SR-172, SR-173, SR-174,
SR-175, SR-176, SR-177, SR-179, SR-180, SR-181, SR-182, SR-183, SR-184, SR-185, SR-186, SR-187, SR-188, SR-189, SR-190, SR-191,
SR-192, SR-193, SR-194, SR-195, SR-196, SR-197, SR-198, SR-199, SR-200, SR-201, SR-202, SR-203, SR-204, SR-205, SR-206, SR-207,
SR-208, SR-209, SR-210, SR-211, SR-212, SR-213, SR-214, SR-215, SR-216, SR-217, SR-218, SR-219, SR-220, SR-221, SR-222, SR-223,
SR-224, SR-225, SR-226, SR-227, SR-228, SR-229, SR-230, SR-231, SR-232, SR-233, SR-234, SR-235, SR-236, SR-237, SR-238, SR-239,
SR-240, SR-242, SR-243, SR-244, SR-245, SR-246, SR-247, SR-248, SR-249, SR-250, SR-251, SR-252, SR-253, SR-254, SR-255, SR-257,
SR-258, SR-259, SR-260, SR-261, SR-262, SR-263, SR-264, SR-265, SR-266, SR-267, SR-268, SR-269, SR-270, SR-271, SR-272, SR-273,
SR-274, SR-275, SR-276, SR-277, SR-278, SR-279, SR-280, SR-281, SR-282, SR-283, SR-284, SR-285, SR-286, SR-287, SR-288, SR-289,
SR-290, SR-291, SR-292, SR-293, SR-294, SR-295, SR-296, SR-297, SR-298, SR-299, SR-300, SR-301, SR-302, SR-303, SR-304, SR-305,
SR-306, SR-307, SR-308, SR-309, SR-310, SR-311, SR-312, SR-313, SR-314, SR-315, SR-316, SR-317, SR-318, SR-319, SR-320, SR-321,
SR-322, SR-323, SR-324, SR-325, SR-326, SR-327, SR-328 and SR-329). What the fixes' builders found on the way is worked off as
follow-ups of the plan, [plans/security-fixes-plan.md](plans/security-fixes-plan.md).

## Second readings

The planners of the fixes traced the 58 Medium findings again in the code on 2026-12-23
([plans/security-fixes-plan.md](plans/security-fixes-plan.md#the-second-reading)): 51 hold as reported, 7 hold differently (SR-028, SR-035,
SR-040, SR-041, SR-044, SR-054, SR-058), none falls. Two Low findings read as riders do not hold: SR-099 (an endpoint with exposure
rules is read-only, so the mount is refused at its own decision) and SR-241 (Composer does not apply the key the finding names from a
repository's document; its other two keys were not followed). The findings below stand as their reviewers wrote them; the plan holds
what differs. The four High findings are traced by their builders before they change anything.

The 154 Low findings no package of the Medium plan took were read again on 2026-12-23 by two agents, one after the other
([plans/security-fixes-plan.md](plans/security-fixes-plan.md#the-low-findings)): 120 hold as reported, 32 hold differently, 2 do
not hold. 137 are fixed in 92 packages, the others are documented, ride with a package or fall; the plan's
group files name each.

## Summary

| ID | Severity | Status | Title | Module | File |
|---|---|---|---|---|---|
| [SR-001](security-review/module-02-authentication.md#sr-001) | High | Fixed | A holder of identities:write links a login identity to the local administrator and signs in as it | 2 | `internal/auth/principal/manager.go` |
| [SR-002](security-review/module-13-backup-import-configuration-logging-cli.md#sr-002) | High | Fixed | Backup manifests, table files and blob lists carry no signature (documented as H-46) | 13 | `internal/backup/format/manifest.go` |
| [SR-003](security-review/module-14-scanners-processes-format-host.md#sr-003) | High | Fixed | The pickle walk does not count MARK opcodes against its value bound, so a small blob exhausts the worker's memory | 14 | `internal/malware/modelcheck/pickle.go` |
| [SR-004](security-review/sweep-12-caller-number-unchecked.md#sr-004) | High | Fixed | A tar entry read into memory panics the worker when a zip inside it names an offset outside the entry | sweep 12 | `internal/malware/modelcheck/tar.go` |
| [SR-005](security-review/module-01-http-edge.md#sr-005) | Medium | Fixed | A path that holds `/-/npm/v1/oidc/` anywhere is classed as ci_exchange and passes stage 7 unlimited | 1 | `internal/httpserver/surface.go` |
| [SR-006](security-review/module-02-authentication.md#sr-006) | Medium | Fixed | Shared session lookup drops the security key of a local administrator session | 2 | `internal/auth/session/store.go` |
| [SR-007](security-review/module-03-authorization-core.md#sr-007) | Medium | Fixed | Rejected selector texts of a token scope check are kept without a bound in the decision point's cache | 3 | `internal/authz/decide.go` |
| [SR-008](security-review/module-03-authorization-core.md#sr-008) | Medium | Fixed | The refusal of a token scope's path pattern names a repository the caller may not read | 3 | `internal/api/v1/tokens_api.go` |
| [SR-009](security-review/module-05-management-api-n-to-z.md#sr-009) | Medium | Fixed | The download queue and the upstream catalogue of a remote decide read for the whole repository, never per name | 5 | `internal/api/v1/remote_downloads_api.go` |
| [SR-010](security-review/module-06-registry-formats-and-uploads.md#sr-010) | Medium | Fixed | LFS batch mints one signed URL per part with no bound on the parts of a whole batch | 6 | `internal/formats/huggingface/lfs.go` |
| [SR-011](security-review/module-06-registry-formats-and-uploads.md#sr-011) | Medium | Fixed | An Ollama model list is read, parsed and kept once per child entry, with no bound on repeats or on the closure | 6 | `internal/formats/ollama/handlers_manifest.go` |
| [SR-012](security-review/module-06-registry-formats-and-uploads.md#sr-012) | Medium | Fixed | A Hub upstream's documents are bounded in bytes only and decoded whole, the model info again on every read | 6 | `internal/formats/huggingface/handlers.go` |
| [SR-013](security-review/module-06-registry-formats-and-uploads.md#sr-013) | Medium | Fixed | The raw files view serves an OCI manifest or blob by digest that the endpoint's exposure rules hide | 6 | `internal/formats/oci/servecheck.go` |
| [SR-014](security-review/module-07-language-formats.md#sr-014) | Medium | Fixed | npm unpublish PUT keeps every key of a 128 MiB body in memory and compares them under the package lock | 7 | `internal/formats/npm/handlers_unpublish.go` |
| [SR-015](security-review/module-08-os-and-infrastructure-formats.md#sr-015) | Medium | Fixed | An RPM header's file list expands to gigabytes of path strings | 8 | `internal/formats/rpm/rpmfile/rpmfile.go` |
| [SR-016](security-review/module-08-os-and-infrastructure-formats.md#sr-016) | Medium | Fixed | An RPM header's string arrays are walked once per index entry before overlaps are refused | 8 | `internal/formats/rpm/rpmfile/header.go` |
| [SR-017](security-review/module-08-os-and-infrastructure-formats.md#sr-017) | Medium | Fixed | A v3 apk index makes its reader allocate by the declared count and copy one blob per entry | 8 | `internal/formats/apk/adb/decode.go` |
| [SR-018](security-review/module-08-os-and-infrastructure-formats.md#sr-018) | Medium | Fixed | xz streams of uploads and upstream answers are decoded with the dictionary their header declares | 8 | `internal/formats/deb/debfile/debfile.go` |
| [SR-019](security-review/module-08-os-and-infrastructure-formats.md#sr-019) | Medium | Fixed | An RPM whose header ARCH ends in a dot is stored without a decision on its package, version or path | 8 | `internal/formats/rpm/upload.go` |
| [SR-020](security-review/module-08-os-and-infrastructure-formats.md#sr-020) | Medium | Fixed | A module metadata file is parsed into a whole YAML node tree, an upload's and a virtual's remote member's | 8 | `internal/formats/rpm/repodata/attached.go` |
| [SR-021](security-review/module-08-os-and-infrastructure-formats.md#sr-021) | Medium | Fixed | The rows of an upstream's primary are collected in memory up to the 4 GiB the file may decompress to | 8 | `internal/formatdata/rpm/remote_parse.go` |
| [SR-022](security-review/module-08-os-and-infrastructure-formats.md#sr-022) | Medium | Fixed | Members of an uploaded conda index.json reach the shared repodata.json byte for byte | 8 | `internal/formats/conda/condapkg/record.go` |
| [SR-023](security-review/module-08-os-and-infrastructure-formats.md#sr-023) | Medium | Fixed | A classic conda record is held to its file name by a case-insensitive, last-wins reading of its name | 8 | `internal/formats/conda/repodata/merge.go` |
| [SR-024](security-review/module-08-os-and-infrastructure-formats.md#sr-024) | Medium | Fixed | A Terraform upstream's version list is deduplicated by a linear search per entry, at every request | 8 | `internal/formats/terraform/remote_modules.go` |
| [SR-025](security-review/module-08-os-and-infrastructure-formats.md#sr-025) | Medium | Fixed | An entry that names one documentation fragment many times multiplies the fragment's notes before any bound | 8 | `internal/formats/ansible/docgen/fragments.go` |
| [SR-026](security-review/module-08-os-and-infrastructure-formats.md#sr-026) | Medium | Fixed | A changelog entry of one URL and trailing parentheses costs quadratic time in the changelog renderer | 8 | `internal/formats/ansible/docgen/changelog.go` |
| [SR-027](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-027) | Medium | Fixed | Kept `remote.sources` keys stay stored when a write changes `remote.url` | 9 | `internal/repository/delegated.go` |
| [SR-028](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-028) | Medium | Fixed | A remote's `limits.maxMetadataBytes` and `limits.maxArtifactBytes` have no ceiling and replace the system value | 9 | `internal/repository/validate_remote.go` |
| [SR-029](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-029) | Medium | Fixed | Upstream response headers are stored without a length bound (`ETag`, `Content-Type`, the answered address) | 9 | `internal/outbound/factory.go` |
| [SR-030](security-review/module-10-stored-content-and-file-serving.md#sr-030) | Medium | Fixed | A copy or move carries a file past the download gates of its source | 10 | `internal/files/copy.go` |
| [SR-031](security-review/module-12-bastion.md#sr-031) | Medium | Fixed | Request target of any length is the key of the Bastion's in-memory stores, which count entries only | 12 | `internal/bastion/engine/request.go` |
| [SR-032](security-review/module-12-bastion.md#sr-032) | Medium | Fixed | A caller's only-if-cached request header pins a remote's stale document in the Bastion for every caller | 12 | `internal/bastion/engine/forward.go` |
| [SR-033](security-review/module-12-bastion.md#sr-033) | Medium | Fixed | The catalogue batch read loads every named document before it applies its byte bound | 12 | `internal/api/v1/bastion_catalogue_api.go` |
| [SR-034](security-review/module-14-scanners-processes-format-host.md#sr-034) | Medium | Fixed | The zip walk of the malware scanner keeps a name of up to 64 KiB for each of 65,536 noted local headers | 14 | `internal/malware/unpack/zip.go` |
| [SR-035](security-review/module-14-scanners-processes-format-host.md#sr-035) | Medium | Fixed | The image layout sums layer sizes without an overflow check, so max_image_size and the spool hold can be passed | 14 | `internal/vuln/imagescan/layout.go` |
| [SR-036](security-review/module-14-scanners-processes-format-host.md#sr-036) | Medium | Fixed | A blob that passes any bound of ClamAV or of the unpacking is recorded clean when the model check reads it clean | 14 | `internal/malware/malware.go` |
| [SR-037](security-review/module-14-scanners-processes-format-host.md#sr-037) | Medium | Fixed | An image manifest with a model's artifactType is never scanned and passes the pull gate | 14 | `internal/formats/oci/signatures_gate.go` |
| [SR-038](security-review/module-14-scanners-processes-format-host.md#sr-038) | Medium | Fixed | A namespace claim of any local repository makes a name internal in every other local repository | 14 | `internal/vuln/evaluate/scope.go` |
| [SR-039](security-review/module-15-ci-federation-assistant-docs-search.md#sr-039) | Medium | Fixed | The journal replay does not compare what a provisioning choice administers | 15 | `internal/ci/journal_replay.go` |
| [SR-040](security-review/module-17-web-ui-and-untrusted-markup.md#sr-040) | Medium | Fixed | The shared zip reader bounds its own scan of the central directory, not the one archive/zip then parses | 17 | `internal/formats/untrusted/zip.go` |
| [SR-041](security-review/module-18-formats-added-later.md#sr-041) | Medium | Fixed | CRAN remote charges the memory guard by the compressed size of an upstream archive.rds and not at all in PrepareFill | 18 | `internal/formats/cran/upstream.go` |
| [SR-042](security-review/module-18-formats-added-later.md#sr-042) | Medium | Fixed | Conan archive check resolves each link in quadratic time and never looks at its deadline | 18 | `internal/formats/conan/archive/archive.go` |
| [SR-043](security-review/module-18-formats-added-later.md#sr-043) | Medium | Fixed | Composer remote keeps every expanded entry of a minified upstream document under a charge of its size | 18 | `internal/formats/composer/minify/minify.go` |
| [SR-044](security-review/module-18-formats-added-later.md#sr-044) | Medium | Fixed | RubyGems index build writes a state line its own reader refuses, after which every build of the repository fails | 18 | `internal/formats/rubygems/build.go` |
| [SR-045](security-review/module-18-formats-added-later.md#sr-045) | Medium | Fixed | RubyGems index build folds a remote member's versions in quadratic time, with no deadline and no memory charge | 18 | `internal/formats/rubygems/index/index.go` |
| [SR-046](security-review/module-18-formats-added-later.md#sr-046) | Medium | Fixed | RubyGems, Hex and Conan add a file to a version the target holds without the ownership decision | 18 | `internal/formats/rubygems/copy.go` |
| [SR-047](security-review/module-19-shared-format-machinery.md#sr-047) | Medium | Fixed | A local Hugging Face model takes a tag name from the request body unchecked and any number of names | 19 | `internal/formats/huggingface/refs_write.go` |
| [SR-048](security-review/module-19-shared-format-machinery.md#sr-048) | Medium | Fixed | A retention-days setting written as `7.0` passes the schema and fails the sweep of every repository | 19 | `internal/meta/postgres/queries/oci_untagged.sql` |
| [SR-049](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-049) | Medium | Fixed | A NuGet registration or version list is decoded whole before its page, leaf and entry bounds are compared | sweep 4 | `internal/formats/nuget/remote/documents.go` |
| [SR-050](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-050) | Medium | Fixed | A RubyGems remote's info file becomes one string header and one entry per line, at the fill and at every read | sweep 4 | `internal/formats/rubygems/remote.go` |
| [SR-051](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-051) | Medium | Fixed | A pub upstream listing makes its reader reserve one entry per element of `versions`, at every read | sweep 4 | `internal/formats/pub/rewrite.go` |
| [SR-052](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-052) | Medium | Fixed | A Cargo remote's index file is split into one slice header per line at every read, with no charge | sweep 4 | `internal/formats/cargo/remote_index.go` |
| [SR-053](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-053) | Medium | Fixed | The line bound of a sums file or a manifest is compared after the whole file is split into lines | sweep 4 | `internal/formats/terraform/mirror_docs.go` |
| [SR-054](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-054) | Medium | Fixed | A v2 APKINDEX is split into one slice header per paragraph before its signature is checked | sweep 4 | `internal/formats/apk/apkindex/apkindex.go` |
| [SR-055](security-review/sweep-05-superlinear-work-no-context.md#sr-055) | Medium | Fixed | A PyPI upstream page's versions are deduplicated by a linear search per file, on every page read and file fetch | sweep 5 | `internal/formats/pypi/remote.go` |
| [SR-056](security-review/sweep-08-copy-hook-not-like-publish.md#sr-056) | Medium | Fixed | npm, NuGet, Helm and PyPI add a file to a version the target holds without the ownership decision | sweep 8 | `internal/formats/helm/copy.go` |
| [SR-057](security-review/sweep-09-two-readers-disagree.md#sr-057) | Medium | Fixed | A second info member of an upstream's classic conda index passes the base_url check and is served as stored | sweep 9 | `internal/formats/conda/remote.go` |
| [SR-058](security-review/sweep-09-two-readers-disagree.md#sr-058) | Medium | Fixed | The shared zip and tar readers take two names that differ only in letter case as two entries | sweep 9 | `internal/formats/untrusted/zip.go` |
| [SR-059](security-review/sweep-09-two-readers-disagree.md#sr-059) | Medium | Fixed | A plain RPM remote serves an upstream primary whose packages name an xml:base, and its own rows skip them | sweep 9 | `internal/formats/rpm/remote.go` |
| [SR-060](security-review/sweep-09-two-readers-disagree.md#sr-060) | Medium | Fixed | An upstream's v3 apk index keeps its pkgname-spec, on a remote and as the first holder of a virtual's merge | sweep 9 | `internal/formats/apk/remote.go` |
| [SR-061](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-061) | Medium | Fixed | The signature check job stops at a signature whose statement or certificate text PostgreSQL refuses | sweep 11 | `internal/signatures/scheme/sigstore/bundle.go` |
| [SR-062](security-review/sweep-12-caller-number-unchecked.md#sr-062) | Medium | Fixed | The zip walk of the scanner adds a member's declared size to its offset before comparing with the blob's size | sweep 12 | `internal/malware/unpack/zip.go` |
| [SR-063](security-review/module-01-http-edge.md#sr-063) | Low | Fixed | The scan walk of a JPEG avatar stops at a byte the decoder skips, so the scan and visit bounds do not hold | 1 | `internal/avatar/process.go` |
| [SR-064](security-review/module-01-http-edge.md#sr-064) | Low | Fixed | The listeners accept RSA certificates and offer RSA-authenticated TLS 1.2 suites, and TLS 1.2 is the default | 1 | `internal/httpserver/tls.go` |
| [SR-065](security-review/module-01-http-edge.md#sr-065) | Low | Fixed | The connect start changes state on a GET and refuses only two values of Sec-Fetch-Site | 1 | `internal/api/login/connect.go` |
| [SR-066](security-review/module-02-authentication.md#sr-066) | Low | Fixed | The failed-credential throttle counts an IPv6 client per address, not per /64 | 2 | `internal/auth/stage.go` |
| [SR-067](security-review/module-02-authentication.md#sr-067) | Low | Fixed | `email_verified` is read from the fixed claim while the address comes from the configurable e-mail claim | 2 | `internal/auth/oidc/claims.go` |
| [SR-068](security-review/module-02-authentication.md#sr-068) | Low | Fixed | An approved command-line login still mints its token after the approver's sessions ended and tokens were revoked | 2 | `internal/auth/clilogin/service.go` |
| [SR-069](security-review/module-02-authentication.md#sr-069) | Low | Fixed | RSA (RS256) is accepted for the local administrator's security key | 2 | `internal/auth/oidc/securitykey.go` |
| [SR-070](security-review/module-02-authentication.md#sr-070) | Low | Fixed | A group that marks its members external takes a role holder without roles:write | 2 | `internal/auth/principal/groups.go` |
| [SR-071](security-review/module-03-authorization-core.md#sr-071) | Low | Fixed | An anonymous caller tells an existing project key from a missing one by GET /projects/{key} | 3 | `internal/api/v1/projects_api.go` |
| [SR-072](security-review/module-03-authorization-core.md#sr-072) | Low | Fixed | An Owner's policy write and validation tell another project's service account from a missing principal | 3 | `internal/authz/validate.go` |
| [SR-073](security-review/module-03-authorization-core.md#sr-073) | Low | Fixed | The explanation of a caller's own access is decided without the exposure of the endpoint it arrives on | 3 | `internal/authz/explain_service.go` |
| [SR-074](security-review/module-03-authorization-core.md#sr-074) | Low | Fixed | A wiki read addressed to a virtual repository is admitted by the artifacts gate alone | 3 | `internal/authz/decide.go` |
| [SR-075](security-review/module-03-authorization-core.md#sr-075) | Low | Confirmed | A holder of identities:write alone reaches the role Owner of a project through a member group | 3 | `internal/auth/principal/guards.go` |
| [SR-076](security-review/module-03-authorization-core.md#sr-076) | Low | Fixed | A stored default level public is given to new projects and repositories while public is unavailable | 3 | `internal/project/visibility.go` |
| [SR-077](security-review/module-03-authorization-core.md#sr-077) | Low | Fixed | An Owner's remote write tells the names of client certificates and outbound proxies, and a certificate's hosts | 3 | `internal/repository/outbound_proxy.go` |
| [SR-078](security-review/module-03-authorization-core.md#sr-078) | Low | Fixed | An Ansible name pattern with an upper-case letter is not folded and matches no name | 3 | `internal/formats/ansible/names.go` |
| [SR-079](security-review/module-03-authorization-core.md#sr-079) | Low | Fixed | An anonymous caller reads the Owner references and the creator of every public project | 3 | `internal/api/v1/projects_api.go` |
| [SR-080](security-review/module-04-management-api-a-to-m.md#sr-080) | Low | Fixed | The cleanup run report (CSV) is written without formula protection | 4 | `internal/api/v1/cleanup_api.go` |
| [SR-081](security-review/module-04-management-api-a-to-m.md#sr-081) | Low | Fixed | Posting or removing an Ansible version's signature skips the package ownership rule | 4 | `internal/api/v1/ansible_signatures.go` |
| [SR-082](security-review/module-04-management-api-a-to-m.md#sr-082) | Low | Confirmed | One Ansible import task of a virtual repository's deployment target is read without a read decision on the target | 4 | `internal/api/v1/ansible_upload.go` |
| [SR-083](security-review/module-04-management-api-a-to-m.md#sr-083) | Low | Fixed | The repository filter of the malware finds tells an existing hidden repository from a missing one | 4 | `internal/api/v1/malware_api.go` |
| [SR-084](security-review/module-04-management-api-a-to-m.md#sr-084) | Low | Fixed | The latest-version lookup of a generic repository lists every version folder without a bound | 4 | `internal/api/v1/generic_latest.go` |
| [SR-085](security-review/module-04-management-api-a-to-m.md#sr-085) | Low | Fixed | A limit rule's `who` resolves technical tokens and CI projects of other projects for a project Owner | 4 | `internal/api/v1/limits_api.go` |
| [SR-086](security-review/module-04-management-api-a-to-m.md#sr-086) | Low | Fixed | The claims of a repository name a reservation's owners and who added them to every reader | 4 | `internal/api/v1/claims_api.go` |
| [SR-087](security-review/module-04-management-api-a-to-m.md#sr-087) | Low | Fixed | A project Owner creates limit rules without a bound on their number, and every limits call loads all of them | 4 | `internal/api/v1/limits_api.go` |
| [SR-088](security-review/module-04-management-api-a-to-m.md#sr-088) | Low | Fixed | The rule list of a repository shows an instance-wide cleanup rule whole, with its selectors and totals | 4 | `internal/api/v1/cleanup_api.go` |
| [SR-089](security-review/module-04-management-api-a-to-m.md#sr-089) | Low | Fixed | The index state wait takes a change number the unit never reaches, so any reader holds a request and polls | 4 | `internal/api/v1/index_state.go` |
| [SR-090](security-review/module-05-management-api-n-to-z.md#sr-090) | Low | Fixed | The verify snippet of the client setup writes the package name unquoted into a shell command | 5 | `internal/api/v1/setup_verify.go` |
| [SR-091](security-review/module-05-management-api-n-to-z.md#sr-091) | Low | Fixed | Signature list filters tell any signed-in caller whether a repository exists | 5 | `internal/api/v1/signatures_findings.go` |
| [SR-092](security-review/module-05-management-api-n-to-z.md#sr-092) | Low | Fixed | The place filter of the limit blocks tells a project Owner whether a repository of another project exists | 5 | `internal/api/v1/usage_api.go` |
| [SR-093](security-review/module-05-management-api-n-to-z.md#sr-093) | Low | Fixed | A project Owner tells users of the instance from missing ones through the project's usage subject detail | 5 | `internal/api/v1/usage_api.go` |
| [SR-094](security-review/module-05-management-api-n-to-z.md#sr-094) | Low | Fixed | Trust anchors, signer blocks, outbound proxies, repository signing keys and support bundles need no recent sign-in | 5 | `internal/api/v1/openapi.yaml` |
| [SR-095](security-review/module-05-management-api-n-to-z.md#sr-095) | Low | Fixed | The cursors of the signature refusal and release lists carry the digest of an entry the caller is not shown | 5 | `internal/api/v1/signatures_gate_lists.go` |
| [SR-096](security-review/module-05-management-api-n-to-z.md#sr-096) | Low | Fixed | A download start stores the package name and the version without a check of length or characters | 5 | `internal/api/v1/remote_downloads_api.go` |
| [SR-097](security-review/module-06-registry-formats-and-uploads.md#sr-097) | Low | Confirmed | A Xet shard may name one small xorb without limit, so kilobytes make a replica decode gigabytes | 6 | `internal/formats/huggingface/xet_write.go` |
| [SR-098](security-review/module-06-registry-formats-and-uploads.md#sr-098) | Low | Fixed | Deleting a whole Hugging Face model through the Hub's delete route asks no package ownership | 6 | `internal/formats/huggingface/repos.go` |
| [SR-099](security-review/module-06-registry-formats-and-uploads.md#sr-099) | Low | Suspicion | A blob mount and a virtual push's link never ask the endpoint's digest exposure of the source | 6 | `internal/formathost/ingest.go` |
| [SR-100](security-review/module-06-registry-formats-and-uploads.md#sr-100) | Low | Fixed | Ollama's mount and its bodyless digest answer are not held to the registry token's grant | 6 | `internal/api/registry/enforce.go` |
| [SR-101](security-review/module-06-registry-formats-and-uploads.md#sr-101) | Low | Fixed | A Xet reconstruction builds a term and a signed link per xorb of the size an upstream's listing declares | 6 | `internal/formats/huggingface/xet_read.go` |
| [SR-102](security-review/module-06-registry-formats-and-uploads.md#sr-102) | Low | Fixed | A chart copied out of a remote is listed in a local repository with the upstream index's claims | 6 | `internal/formats/helm/remote_fill.go` |
| [SR-103](security-review/module-06-registry-formats-and-uploads.md#sr-103) | Low | Fixed | The xorb sessions of one Xet upload pass the open-session cap unbounded and are counted under the repository lock | 6 | `internal/meta/postgres/queries/uploads.sql` |
| [SR-104](security-review/module-06-registry-formats-and-uploads.md#sr-104) | Low | Fixed | A Hub commit scans its whole listing for every deletedFolder line, up to billions of path comparisons per request | 6 | `internal/formats/huggingface/commit.go` |
| [SR-105](security-review/module-06-registry-formats-and-uploads.md#sr-105) | Low | Fixed | A Quay level cursor with a negative skip panics the catalogue handler | 6 | `internal/formats/oci/catalogue.go` |
| [SR-106](security-review/module-07-language-formats.md#sr-106) | Low | Fixed | A NuGet remote addressed directly serves and fetches symbol files without the decision point | 7 | `internal/formats/nuget/handlers_symbols_serve.go` |
| [SR-107](security-review/module-07-language-formats.md#sr-107) | Low | Fixed | The PyPI upload form has no bound on the whole body: repeated fields, empty parts and part headers cost nothing | 7 | `internal/formats/pypi/upload.go` |
| [SR-108](security-review/module-07-language-formats.md#sr-108) | Low | Fixed | npm remote: a version key of an upstream document is not held to SemVer and goes unescaped into served URLs | 7 | `internal/formats/npm/remote/check.go` |
| [SR-109](security-review/module-07-language-formats.md#sr-109) | Low | Fixed | npm and PyPI remotes: one upstream document yields an unbounded number of rows, URL-map statements and audit events | 7 | `internal/formats/npm/remote/check.go` |
| [SR-110](security-review/module-07-language-formats.md#sr-110) | Low | Fixed | A Cargo search is passed to the upstream with the caller's words also when they name a claimed crate | 7 | `internal/formats/cargo/search.go` |
| [SR-111](security-review/module-07-language-formats.md#sr-111) | Low | Fixed | NuGet remote: the address rule for an upstream's unknown catalog-entry members sees only http(s) and exact-case keys | 7 | `internal/formats/nuget/remote/catalog.go` |
| [SR-112](security-review/module-07-language-formats.md#sr-112) | Low | Fixed | A copy into a local Maven repository ignores the target's maven.versionPolicy | 7 | `internal/formats/maven/copy.go` |
| [SR-113](security-review/module-07-language-formats.md#sr-113) | Low | Fixed | A NuGet symbol key is answered from any package of the repository, so another package's PDB can replace or hide it | 7 | `internal/formats/nuget/handlers_symbols_serve.go` |
| [SR-114](security-review/module-07-language-formats.md#sr-114) | Low | Fixed | A version copied out of a remote becomes a local version without the content rules of a publish | 7 | `internal/formats/npm/copy.go` |
| [SR-115](security-review/module-08-os-and-infrastructure-formats.md#sr-115) | Low | Fixed | A v3 apk package whose dependency name holds an operator is stored and stops its directory's index | 8 | `internal/formats/apk/version/dependency.go` |
| [SR-116](security-review/module-08-os-and-infrastructure-formats.md#sr-116) | Low | Fixed | The archive of a Git commit's tree has no bound on its expanded bytes | 8 | `internal/formats/terraform/git_pack.go` |
| [SR-117](security-review/module-08-os-and-infrastructure-formats.md#sr-117) | Low | Fixed | Terraform's publish routes decide the package's deploy right after the body is spooled and parsed | 8 | `internal/formats/terraform/upload.go` |
| [SR-118](security-review/module-08-os-and-infrastructure-formats.md#sr-118) | Low | Fixed | Terraform repositories sign with a generated RSA key although the clients are said to read ECDSA | 8 | `internal/formatdata/terraform/keys.go` |
| [SR-119](security-review/module-08-os-and-infrastructure-formats.md#sr-119) | Low | Fixed | A second location element of an upstream package survives the relocation in a virtual RPM repository | 8 | `internal/formats/rpm/repodata/upstream.go` |
| [SR-120](security-review/module-08-os-and-infrastructure-formats.md#sr-120) | Low | Fixed | Ansible MANIFEST.json and FILES.json are decoded with case-insensitive, merging member names | 8 | `internal/formats/ansible/collection/archive.go` |
| [SR-121](security-review/module-08-os-and-infrastructure-formats.md#sr-121) | Low | Confirmed | apk v3 indexes are signed with RSA, and an RPM remote takes SHA-1 as a file's only binding | 8 | `internal/formats/apk/adb/sign.go` |
| [SR-122](security-review/module-08-os-and-infrastructure-formats.md#sr-122) | Low | Fixed | Zstandard streams of upstream metadata are decoded with the window their frame declares | 8 | `internal/formats/untrusted/zstd.go` |
| [SR-123](security-review/module-08-os-and-infrastructure-formats.md#sr-123) | Low | Fixed | A conda remote without a shard index scans its whole classic index for every file it has not stored | 8 | `internal/formats/conda/remote.go` |
| [SR-124](security-review/module-08-os-and-infrastructure-formats.md#sr-124) | Low | Fixed | Text of an Ansible upstream or upload reaches PostgreSQL with NUL characters and an unbounded content name | 8 | `internal/formats/ansible/roles.go` |
| [SR-125](security-review/module-08-os-and-infrastructure-formats.md#sr-125) | Low | Fixed | Text of an apk package, a conda about file and an RPM's SOURCERPM reaches PostgreSQL unchecked | 8 | `internal/formats/apk/apkfile/pkginfo.go` |
| [SR-126](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-126) | Low | Fixed | A `sendCredentials` host pattern may be a bare wildcard, so the credential follows any host an upstream names | 9 | `internal/repository/validate_remote.go` |
| [SR-127](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-127) | Low | Fixed | Outbound proxy keeps its stored password across a change of scheme or port | 9 | `internal/outboundproxies/proxies.go` |
| [SR-128](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-128) | Low | Fixed | SSH module sources accept a sign-in key of any type and size and a SHA-1 host-key signature | 9 | `internal/outbound/ssh.go` |
| [SR-129](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-129) | Low | Fixed | A failed connection-test stage shows a redirect's `Location` with the values of its query | 9 | `internal/outbound/probe.go` |
| [SR-130](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-130) | Low | Fixed | The automatic claim of a first publish is skipped at 1000 claims and the publish goes on | 9 | `internal/repository/routing.go` |
| [SR-131](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-131) | Low | Fixed | The shadowing check asks a remote member's upstream for a name the member's delivery rules block | 9 | `internal/formathost/virtual_remotes.go` |
| [SR-132](security-review/module-10-stored-content-and-file-serving.md#sr-132) | Low | Fixed | Property keys accept look-alikes of the reserved namespaces | 10 | `internal/properties/properties.go` |
| [SR-133](security-review/module-10-stored-content-and-file-serving.md#sr-133) | Low | Fixed | A download link asks the store for the item's recorded media type, which H-1279 counts as octet-stream | 10 | `internal/downloadlinks/links.go` |
| [SR-134](security-review/module-10-stored-content-and-file-serving.md#sr-134) | Low | Confirmed | A cleanup preview's bytesFreed tells whether content exists in another repository | 10 | `internal/meta/postgres/queries/cleanup.sql` |
| [SR-135](security-review/module-10-stored-content-and-file-serving.md#sr-135) | Low | Fixed | A repository's property-set list names every repository each set is assigned to | 10 | `internal/api/v1/properties_api.go` |
| [SR-136](security-review/module-10-stored-content-and-file-serving.md#sr-136) | Low | Fixed | A copy's messages name source files the caller may not read | 10 | `internal/files/copy.go` |
| [SR-137](security-review/module-10-stored-content-and-file-serving.md#sr-137) | Low | Fixed | The multipart uploads of Ansible and Helm have no bound over the whole body | 10 | `internal/formats/ansible/publish.go` |
| [SR-138](security-review/module-10-stored-content-and-file-serving.md#sr-138) | Low | Fixed | The STS endpoint of a storage connection is accepted over plain http | 10 | `internal/config/storage_connections.go` |
| [SR-139](security-review/module-10-stored-content-and-file-serving.md#sr-139) | Low | Fixed | The package suggestions name a package that a request's examination withholds | 10 | `internal/packages/view/suggest.go` |
| [SR-140](security-review/module-10-stored-content-and-file-serving.md#sr-140) | Low | Confirmed | A ranged download that starts after byte 0 leaves no download event, no statistics and no link use | 10 | `internal/api/edge/content.go` |
| [SR-141](security-review/module-10-stored-content-and-file-serving.md#sr-141) | Low | Fixed | The download statistics of a file name its last downloader to every reader of the file | 10 | `internal/files/children.go` |
| [SR-142](security-review/module-10-stored-content-and-file-serving.md#sr-142) | Low | Fixed | The orphan sweep aborts multipart uploads at keys outside Quader's layout | 10 | `internal/blob/sweep.go` |
| [SR-143](security-review/module-10-stored-content-and-file-serving.md#sr-143) | Low | Fixed | The usage buffer's key bound does not hold across failed flushes | 10 | `internal/limits/usage/buffer.go` |
| [SR-144](security-review/module-11-cryptography-and-signing.md#sr-144) | Low | Fixed | A Sigstore bundle is known to a trust root without a log entry and without a certificate-transparency check | 11 | `internal/signatures/scheme/sigstore/judge.go` |
| [SR-145](security-review/module-11-cryptography-and-signing.md#sr-145) | Low | Fixed | Quader makes and accepts RSA keys for its own signing identity | 11 | `internal/signing/keytype.go` |
| [SR-146](security-review/module-11-cryptography-and-signing.md#sr-146) | Low | Fixed | The chart offers RSA from 2048 bits for Quader's own TLS and signing certificates | 11 | `deploy/helm/quader/values.yaml` |
| [SR-147](security-review/module-11-cryptography-and-signing.md#sr-147) | Low | Fixed | A DSA key of any size passes as an upstream archive key | 11 | `internal/openpgp/certs.go` |
| [SR-148](security-review/module-11-cryptography-and-signing.md#sr-148) | Low | Fixed | The refresh of the public trust root starts at the embedded TUF root each time and keeps no trusted metadata | 11 | `internal/signatures/shipped/refresh.go` |
| [SR-149](security-review/module-12-bastion.md#sr-149) | Low | Fixed | A limits-only caller clears a Bastion registration's description with a null | 12 | `internal/api/v1/bastion_registrations_api.go` |
| [SR-150](security-review/module-12-bastion.md#sr-150) | Low | Fixed | A download grant's fill and a Xet source file are also stored under the plain path's cache key | 12 | `internal/bastion/engine/entries.go` |
| [SR-151](security-review/module-12-bastion.md#sr-151) | Low | Fixed | The /files/ folder listing varies by Accept without Vary, so the Bastion serves one form to all callers | 12 | `internal/api/rawfiles/index.go` |
| [SR-152](security-review/module-12-bastion.md#sr-152) | Low | Fixed | The Bastion's badge state cache keys on request strings of any length, also for unknown addresses | 12 | `internal/bastion/gui/badges.go` |
| [SR-153](security-review/module-12-bastion.md#sr-153) | Low | Fixed | A kept copy of a private-class document ignores the answer's Vary | 12 | `internal/bastion/engine/forward.go` |
| [SR-154](security-review/module-12-bastion.md#sr-154) | Low | Fixed | The anonymous URL answer for a document is not bound to the bytes it confirmed | 12 | `internal/bastion/engine/forward.go` |
| [SR-155](security-review/module-12-bastion.md#sr-155) | Low | Fixed | Read routes with a body are forwarded outside the subject's budgets | 12 | `internal/bastion/engine/request.go` |
| [SR-156](security-review/module-12-bastion.md#sr-156) | Low | Fixed | A caller's Via header is forwarded, and the installation's own loop mark in it pins a remote's stale document | 12 | `internal/bastion/engine/forward.go` |
| [SR-157](security-review/module-13-backup-import-configuration-logging-cli.md#sr-157) | Low | Fixed | The audit log copy and the request log are INFO records that log.level warn or error silences | 13 | `internal/app/wire_audit.go` |
| [SR-158](security-review/module-13-backup-import-configuration-logging-cli.md#sr-158) | Low | Fixed | A restore sends requests signed with its blob-store or journal credential to the endpoint the manifest names | 13 | `cmd/quader/backup_restore.go` |
| [SR-159](security-review/module-13-backup-import-configuration-logging-cli.md#sr-159) | Low | Fixed | A restore decompresses table files from the backup target without a bound on the decompressed size | 13 | `internal/backup/restore/source.go` |
| [SR-160](security-review/module-13-backup-import-configuration-logging-cli.md#sr-160) | Low | Fixed | CLI reports print strings of a source registry and of backup manifests to the terminal with control characters | 13 | `internal/importer/npm.go` |
| [SR-161](security-review/module-13-backup-import-configuration-logging-cli.md#sr-161) | Low | Fixed | Backup encryption accepts only classical X25519 age recipients although the linked age release has a hybrid one | 13 | `internal/backup/format/clientside.go` |
| [SR-162](security-review/module-13-backup-import-configuration-logging-cli.md#sr-162) | Low | Fixed | Retention takes a backup directory's ID as its age, so manifests with IDs in the future evict the genuine backups | 13 | `internal/backup/retention/policy.go` |
| [SR-163](security-review/module-13-backup-import-configuration-logging-cli.md#sr-163) | Low | Fixed | The NuGet and Ansible importers publish an archive without comparing its own name and version with the listing | 13 | `internal/importer/nuget.go` |
| [SR-164](security-review/module-13-backup-import-configuration-logging-cli.md#sr-164) | Low | Fixed | A create run inherits the pool object names of the newest manifest in the target without checking who wrote it | 13 | `internal/backup/create/preflight.go` |
| [SR-165](security-review/module-13-backup-import-configuration-logging-cli.md#sr-165) | Low | Fixed | The copy's existence check takes any pool object of the listed size for the blob | 13 | `internal/backup/create/copy.go` |
| [SR-166](security-review/module-13-backup-import-configuration-logging-cli.md#sr-166) | Low | Fixed | A create run reads the target marker and the previous manifest without a size bound | 13 | `internal/backup/create/preflight.go` |
| [SR-167](security-review/module-14-scanners-processes-format-host.md#sr-167) | Low | Fixed | A tar inside a tar is split by the malware scanner without a depth bound | 14 | `internal/malware/unpack/unpack.go` |
| [SR-168](security-review/module-14-scanners-processes-format-host.md#sr-168) | Low | Fixed | The image layer check does not count the holes of sparse tar entries | 14 | `internal/vuln/imagescan/layout.go` |
| [SR-169](security-review/module-14-scanners-processes-format-host.md#sr-169) | Low | Fixed | The worker holds a scanner's whole analysis in memory, 256 MiB per run and two runs at a time | 14 | `internal/vuln/imagescan/client.go` |
| [SR-170](security-review/module-14-scanners-processes-format-host.md#sr-170) | Low | Fixed | The split of a large tar computes an entry's end without an overflow check and plans ranges outside the blob | 14 | `internal/malware/modelcheck/tar.go` |
| [SR-171](security-review/module-14-scanners-processes-format-host.md#sr-171) | Low | Fixed | Properties sent with a format upload that reads its body first are admitted by a repository-level annotate decision | 14 | `internal/formathost/properties.go` |
| [SR-172](security-review/module-14-scanners-processes-format-host.md#sr-172) | Low | Fixed | A remote RPM repository passes any other upstream file through a Metadata route, past the malware gate | 14 | `internal/formats/rpm/routes.go` |
| [SR-173](security-review/module-15-ci-federation-assistant-docs-search.md#sr-173) | Low | Fixed | A repositories template counts the slash between project and key as its anchor | 15 | `internal/ci/claims/template.go` |
| [SR-174](security-review/module-15-ci-federation-assistant-docs-search.md#sr-174) | Low | Fixed | One address can hold the docs search's request slots with slow request bodies | 15 | `internal/docssearch/endpoint.go` |
| [SR-175](security-review/module-15-ci-federation-assistant-docs-search.md#sr-175) | Low | Fixed | The CI snippet writes a pinned branch, an environment and the audience into YAML without quoting | 15 | `internal/ci/mappings_snippet_providers.go` |
| [SR-176](security-review/module-15-ci-federation-assistant-docs-search.md#sr-176) | Low | Fixed | An answer of the model endpoint or of the docs search is held in memory without a size bound | 15 | `internal/agent/loop.go` |
| [SR-177](security-review/module-16-sql-coordination-deployment-secrets.md#sr-177) | Low | Fixed | The dedup key of a queued copy, move or trash restore names neither who asked nor how, and can collide | 16 | `internal/files/copy.go` |
| [SR-178](security-review/module-16-sql-coordination-deployment-secrets.md#sr-178) | Low | Confirmed | The Helm push plugin and four dev charts are downloaded without a digest held in the repository | 16 | `Makefile` |
| [SR-179](security-review/module-16-sql-coordination-deployment-secrets.md#sr-179) | Low | Fixed | The compose file runs Quader's own image by a movable tag | 16 | `deploy/compose/compose.yaml` |
| [SR-180](security-review/module-16-sql-coordination-deployment-secrets.md#sr-180) | Low | Fixed | The build stages of the release image are referenced by tag without a digest | 16 | `Containerfile` |
| [SR-181](security-review/module-16-sql-coordination-deployment-secrets.md#sr-181) | Low | Fixed | A file search glob may hold hundreds of wildcards, and its expression is matched against every file the caller reads | 16 | `internal/api/v1/search_items_api.go` |
| [SR-182](security-review/module-16-sql-coordination-deployment-secrets.md#sr-182) | Low | Fixed | An audit event whose details hold U+0000 is refused by the table and dropped | 16 | `internal/audit/row.go` |
| [SR-183](security-review/module-16-sql-coordination-deployment-secrets.md#sr-183) | Low | Fixed | The release build of the Terraform provider compiles from a module cache restored without verification | 16 | `.github/workflows/build.yml` |
| [SR-184](security-review/module-16-sql-coordination-deployment-secrets.md#sr-184) | Low | Fixed | The SCIM connector can be named in a permission policy, and no guard refuses it | 16 | `internal/meta/postgres/migrations/00215_scim_connector.sql` |
| [SR-185](security-review/module-16-sql-coordination-deployment-secrets.md#sr-185) | Low | Fixed | A trash can restore or removal by entry id tells any signed-in caller the name of a repository it cannot see | 16 | `internal/api/v1/openapi.yaml` |
| [SR-186](security-review/module-16-sql-coordination-deployment-secrets.md#sr-186) | Low | Fixed | Go module updates are merged and released on green CI without review or a waiting time | 16 | `renovate.json` |
| [SR-187](security-review/module-16-sql-coordination-deployment-secrets.md#sr-187) | Low | Fixed | The release job publishes files of a downloaded artifact without refusing symbolic links | 16 | `tools/publish-coverage-record.sh` |
| [SR-188](security-review/module-16-sql-coordination-deployment-secrets.md#sr-188) | Low | Fixed | A job's end and the upstream downloads list go to jsonb with U+0000 kept, and a refused write is repeated | 16 | `internal/jobs/worker.go` |
| [SR-189](security-review/module-17-web-ui-and-untrusted-markup.md#sr-189) | Low | Fixed | Client setup quotes a value as a bare shell word although the template places it inside a quoted string | 17 | `internal/api/v1/setup_snippets.go` |
| [SR-190](security-review/module-17-web-ui-and-untrusted-markup.md#sr-190) | Low | Fixed | Client setup takes any text with a pattern character as a package and substitutes placeholders in sequence | 17 | `internal/api/v1/packages_api.go` |
| [SR-191](security-review/module-17-web-ui-and-untrusted-markup.md#sr-191) | Low | Fixed | Client setup writes the package and the version unescaped into snippets of build and script languages | 17 | `internal/api/v1/setup_snippets.go` |
| [SR-192](security-review/module-17-web-ui-and-untrusted-markup.md#sr-192) | Low | Fixed | The UI's `script-src 'self'` admits every stored file an uploader gave a script type | 17 | `internal/webui/csp.go` |
| [SR-193](security-review/module-17-web-ui-and-untrusted-markup.md#sr-193) | Low | Fixed | A hashed file of the UI is served with the type of its extension and without a Content-Security-Policy | 17 | `internal/webui/webui.go` |
| [SR-194](security-review/module-17-web-ui-and-untrusted-markup.md#sr-194) | Low | Fixed | The shared JSON reader accepts duplicate member names and matches members without regard to letter case | 17 | `internal/formats/untrusted/json.go` |
| [SR-195](security-review/module-17-web-ui-and-untrusted-markup.md#sr-195) | Low | Fixed | README text and names reach the page with bidirectional controls, and the UI isolates none | 17 | `internal/packages/readme/render.go` |
| [SR-196](security-review/module-18-formats-added-later.md#sr-196) | Low | Fixed | Conan recipe reader panics on a class-body line that holds no token | 18 | `internal/formats/conan/recipe/recipe.go` |
| [SR-197](security-review/module-18-formats-added-later.md#sr-197) | Low | Fixed | Conan search bounds the pattern's token count but not the size of a character set | 18 | `internal/formats/conan/refs/pattern.go` |
| [SR-198](security-review/module-18-formats-added-later.md#sr-198) | Low | Fixed | A RubyGems full name with two readings is decided on a gem the file may not belong to | 18 | `internal/formats/rubygems/names/names.go` |
| [SR-199](security-review/module-18-formats-added-later.md#sr-199) | Low | Fixed | VS Code extension REST search and query panic on an offset near the largest integer | 18 | `internal/formats/vsx/localsearch.go` |
| [SR-200](security-review/module-18-formats-added-later.md#sr-200) | Low | Fixed | Hex remote charges the memory guard by the compressed size of a registry file | 18 | `internal/formats/hex/remote.go` |
| [SR-201](security-review/module-18-formats-added-later.md#sr-201) | Low | Fixed | RubyGems takes original_platform from the specification unchecked and writes it into the specs files | 18 | `internal/formats/rubygems/gemfile/yaml.go` |
| [SR-202](security-review/module-18-formats-added-later.md#sr-202) | Low | Fixed | RubyGems remote stores a .gem its reader refused and no checksum held, with no row and no mark | 18 | `internal/formats/rubygems/hooks_remote.go` |
| [SR-203](security-review/module-18-formats-added-later.md#sr-203) | Low | Fixed | CRAN virtual merges its members' indexes into one matrix with no bound on its cells and no memory charge | 18 | `internal/formats/cran/served.go` |
| [SR-204](security-review/module-19-shared-format-machinery.md#sr-204) | Low | Fixed | File paths of a local Hugging Face commit come from the request body and skip the path rules | 19 | `internal/formats/huggingface/commit.go` |
| [SR-205](security-review/module-19-shared-format-machinery.md#sr-205) | Low | Fixed | Package list search text has no length bound and becomes a regular expression in every format's statement | 19 | `internal/api/v1/packages_api.go` |
| [SR-206](security-review/sweep-01-gate-skipped-on-sibling-path.md#sr-206) | Low | Fixed | A remote's cached copy of a name a global claim covers is served through /files/ and a generic virtual repository | sweep 1 | `internal/formathost/host.go` |
| [SR-207](security-review/sweep-01-gate-skipped-on-sibling-path.md#sr-207) | Low | Fixed | A Conan recipe search of a remote addressed directly is passed to the upstream without the search guard | sweep 1 | `internal/formats/conan/search.go` |
| [SR-208](security-review/sweep-01-gate-skipped-on-sibling-path.md#sr-208) | Low | Fixed | A VS Code extension search of a remote addressed directly is passed to the upstream without the search guard | sweep 1 | `internal/formats/vsx/restsearch.go` |
| [SR-209](security-review/sweep-01-gate-skipped-on-sibling-path.md#sr-209) | Low | Fixed | A Go remote addressed directly asks its upstream for a branch's .info and a checksum lookup before its rules | sweep 1 | `internal/formats/go/handlers_remote.go` |
| [SR-210](security-review/sweep-01-gate-skipped-on-sibling-path.md#sr-210) | Low | Fixed | The malware finds list names a file a request's examination stored to a reader who does not decide | sweep 1 | `internal/api/v1/malware_api.go` |
| [SR-211](security-review/sweep-03-existence-oracle-before-decision.md#sr-211) | Low | Fixed | A copy or move tells any signed-in caller the existence, class and format of a hidden target repository | sweep 3 | `internal/files/copy.go` |
| [SR-212](security-review/sweep-03-existence-oracle-before-decision.md#sr-212) | Low | Fixed | A trash-can request by repository tells any signed-in caller whether the repository exists | sweep 3 | `internal/files/trash.go` |
| [SR-213](security-review/sweep-03-existence-oracle-before-decision.md#sr-213) | Low | Fixed | The owner filter of the token list tells a service account of another project from a missing one | sweep 3 | `internal/api/v1/tokens_api.go` |
| [SR-214](security-review/sweep-03-existence-oracle-before-decision.md#sr-214) | Low | Fixed | The policy list of a project never sets the Owner's hiding, so its principal filter is an oracle | sweep 3 | `internal/api/v1/project_policies_api.go` |
| [SR-215](security-review/sweep-03-existence-oracle-before-decision.md#sr-215) | Low | Fixed | Routes that pass the coarse check for an anonymous caller tell which keys name a repository | sweep 3 | `internal/api/dispatch/dispatcher.go` |
| [SR-216](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-216) | Low | Fixed | The image layer check decodes a zstd layer with the window its frame declares | sweep 4 | `internal/vuln/imagescan/layout.go` |
| [SR-217](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-217) | Low | Fixed | The decoded form of an npm audit body is outside H-301's figure: names are counted after the decode | sweep 4 | `internal/formats/npm/handlers_audit.go` |
| [SR-218](security-review/sweep-04-decoded-size-not-bounded-by-input.md#sr-218) | Low | Fixed | Terraform and Ansible upstream documents are decoded by plain json.Unmarshal, with no bound on their values | sweep 4 | `internal/formats/terraform/mirror_docs.go` |
| [SR-219](security-review/sweep-05-superlinear-work-no-context.md#sr-219) | Low | Fixed | A Go upstream's version list is deduplicated by a linear search per line, at every request | sweep 5 | `internal/formats/go/handlers_remote.go` |
| [SR-220](security-review/sweep-05-superlinear-work-no-context.md#sr-220) | Low | Fixed | Mirror plans of Conan and CRAN deduplicate an upstream's entries by a linear search and ignore their context | sweep 5 | `internal/formats/conan/mirror.go` |
| [SR-221](security-review/sweep-05-superlinear-work-no-context.md#sr-221) | Low | Fixed | The Debian coordinate list is deduplicated by a linear search before its count is bounded | sweep 5 | `internal/formats/deb/coordinates.go` |
| [SR-222](security-review/sweep-05-superlinear-work-no-context.md#sr-222) | Low | Fixed | Ten more list endpoints and the VS Code REST search pass a text of any length into textfold.Pattern | sweep 5 | `internal/api/edge/list.go` |
| [SR-223](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-223) | Low | Fixed | The description of a file and the origin of its signatures show the upstream address the settings withhold | sweep 6 | `internal/api/edge/links.go` |
| [SR-224](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-224) | Low | Fixed | The signing key list of a repository names who created, promoted and retired each key to every reader | sweep 6 | `internal/api/v1/signing_keys.go` |
| [SR-225](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-225) | Low | Fixed | The malware member and the release lists name who released an artifact to every reader and to anonymous | sweep 6 | `internal/api/edge/malware.go` |
| [SR-226](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-226) | Low | Fixed | The description of a file and the origin of its signatures name the uploader to every reader | sweep 6 | `internal/api/edge/links.go` |
| [SR-227](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-227) | Low | Fixed | The profiles of the download limits show a project Owner installation-wide use counts and administrators | sweep 6 | `internal/api/v1/limits_api.go` |
| [SR-228](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-228) | Low | Fixed | The limits explanation resolves the path of any CI project for a project Owner | sweep 6 | `internal/api/v1/usage_api.go` |
| [SR-229](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-229) | Low | Fixed | The cursors of the malware finds and of the signature findings carry the position of a hidden entry | sweep 6 | `internal/api/v1/malware_api.go` |
| [SR-230](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-230) | Low | Fixed | The cursors of the trash lists carry the id and time of a deletion the caller is not shown | sweep 6 | `internal/files/trash.go` |
| [SR-231](security-review/sweep-07-per-item-bound-without-sum-bound.md#sr-231) | Low | Fixed | The status badge's refusal cache on the main installation counts entries, and its key holds a version of any length | sweep 7 | `internal/api/v1/status_badges_api.go` |
| [SR-232](security-review/sweep-07-per-item-bound-without-sum-bound.md#sr-232) | Low | Fixed | A VS Code extension remote does not hold a page of versions to the page size it asked for | sweep 7 | `internal/formats/vsx/documents.go` |
| [SR-233](security-review/sweep-07-per-item-bound-without-sum-bound.md#sr-233) | Low | Fixed | A project Owner creates permission policies without a bound on their number, and every replica compiles each | sweep 7 | `internal/api/v1/project_policies_api.go` |
| [SR-234](security-review/sweep-07-per-item-bound-without-sum-bound.md#sr-234) | Low | Fixed | Cleanup rules of one repository are not counted, and their runs fill the installation's one run queue | sweep 7 | `internal/cleanup/service.go` |
| [SR-235](security-review/sweep-08-copy-hook-not-like-publish.md#sr-235) | Low | Fixed | A Debian package file the upload's reader refuses is copied out of a remote and listed by a local repository | sweep 8 | `internal/formats/deb/remote_fill.go` |
| [SR-236](security-review/sweep-08-copy-hook-not-like-publish.md#sr-236) | Low | Fixed | pub, Composer and Helm provenance files copied out of a remote become local without the archive checks of a publish | sweep 8 | `internal/formats/pub/fill.go` |
| [SR-237](security-review/sweep-08-copy-hook-not-like-publish.md#sr-237) | Low | Fixed | A copy or move carries a file larger than the target's storage.maxUploadSize into it | sweep 8 | `internal/files/copy.go` |
| [SR-238](security-review/sweep-09-two-readers-disagree.md#sr-238) | Low | Fixed | A .vsix is held to its namespace by a case-insensitive, last-wins reading of package.json | sweep 9 | `internal/formats/vsx/vsix/vsix.go` |
| [SR-239](security-review/sweep-09-two-readers-disagree.md#sr-239) | Low | Fixed | A Cargo remote serves an upstream's index lines as they came and decides each by a case-insensitive reading | sweep 9 | `internal/formats/cargo/index/line.go` |
| [SR-240](security-review/sweep-09-two-readers-disagree.md#sr-240) | Low | Fixed | An npm remote checks a version entry's name and version on a case-insensitive reading and serves the entry's own | sweep 9 | `internal/formats/npm/remote/check.go` |
| [SR-241](security-review/sweep-09-two-readers-disagree.md#sr-241) | Low | Suspicion | A Composer remote passes an upstream entry's transport-options and its kin beside the dist Quader wrote | sweep 9 | `internal/formats/composer/rewrite.go` |
| [SR-242](security-review/sweep-10-unescaped-value-in-generated-output.md#sr-242) | Low | Fixed | The client setup holds `scope` to no grammar and writes it unquoted into .npmrc, .yarnrc.yml and APT sources | sweep 10 | `internal/api/v1/packages_api.go` |
| [SR-243](security-review/sweep-10-unescaped-value-in-generated-output.md#sr-243) | Low | Fixed | NuGet v2 entries join a dependency group's targetFramework, unchecked, into the `Dependencies` property | sweep 10 | `internal/formats/nuget/odata/write.go` |
| [SR-244](security-review/sweep-10-unescaped-value-in-generated-output.md#sr-244) | Low | Fixed | backup verify, the offline storage tool and the import's progress print foreign names to the terminal | sweep 10 | `cmd/quader/backup_verify.go` |
| [SR-245](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-245) | Low | Fixed | A Helm chart's annotations reach jsonb unsanitized, and one upstream entry fails the fill of a remote's index | sweep 11 | `internal/formats/helm/chart/chart.go` |
| [SR-246](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-246) | Low | Fixed | A PyPI remote stores the upstream's yank reason without a bound or a character rule | sweep 11 | `internal/formats/pypi/index/parse.go` |
| [SR-247](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-247) | Low | Fixed | Version facts and properties of PyPI, Cargo and RubyGems reach jsonb with U+0000 kept | sweep 11 | `internal/packages/writer.go` |
| [SR-248](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-248) | Low | Fixed | The shared dependency rows are cleaned for length only, so a NUL or a non-UTF-8 byte fails the write | sweep 11 | `internal/packages/dependents/dependents.go` |
| [SR-249](security-review/sweep-12-caller-number-unchecked.md#sr-249) | Low | Fixed | A SCIM list narrows startIndex to 32 bits without an upper bound | sweep 12 | `internal/scim/service.go` |
| [SR-250](security-review/sweep-12-caller-number-unchecked.md#sr-250) | Low | Fixed | The Ollama manifest sums declared sizes without saturating, unlike the OCI manifest | sweep 12 | `internal/formats/ollama/manifest.go` |
| [SR-251](security-review/sweep-13-missing-recent-auth-on-sensitive-write.md#sr-251) | Low | Fixed | A repository write moves a remote's upstream, weakens its gates or adds a Bastion without a recent sign-in | sweep 13 | `api/openapi.yaml` |
| [SR-252](security-review/sweep-13-missing-recent-auth-on-sensitive-write.md#sr-252) | Low | Fixed | The malware switch, link addresses, the assistant's endpoint and a Bastion's projects need no recent sign-in | sweep 13 | `api/openapi.yaml` |
| [SR-253](security-review/sweep-13-missing-recent-auth-on-sensitive-write.md#sr-253) | Low | Fixed | Deleting a group that marks its members external makes them internal without a recent sign-in or roles:write | sweep 13 | `api/openapi.yaml` |
| [SR-254](security-review/sweep-13-missing-recent-auth-on-sensitive-write.md#sr-254) | Low | Fixed | A holder of identities:write links a login identity to a project Owner and signs in as it | sweep 13 | `internal/auth/principal/manager.go` |
| [SR-255](security-review/sweep-13-missing-recent-auth-on-sensitive-write.md#sr-255) | Low | Fixed | Releases past the malware and signature gates and four more signing-key acts need no recent sign-in | sweep 13 | `api/openapi.yaml` |
| [SR-256](security-review/sweep-13-missing-recent-auth-on-sensitive-write.md#sr-256) | Low | Suspicion | The re-authentication start is a session-cookie GET that no origin guard protects | sweep 13 | `internal/api/login/login.go` |
| [SR-257](security-review/sweep-14-kept-credential-survives-target-change.md#sr-257) | Low | Fixed | The address operation of a well-known repository keeps the account with `{"set": true}` while the address moves | sweep 14 | `internal/api/v1/upstream_repositories_api.go` |
| [SR-258](security-review/sweep-14-kept-credential-survives-target-change.md#sr-258) | Low | Fixed | A mounted secret (`secretRef`) is bound to its domain, not to https or a port | sweep 14 | `internal/repository/secret_ref.go` |
| [SR-259](security-review/module-01-http-edge.md#sr-259) | Info | Fixed | A stored idempotent outcome is replayed to any credential of the same principal, and the query is not compared | 1 | `internal/api/v1/idempotency.go` |
| [SR-260](security-review/module-01-http-edge.md#sr-260) | Info | Fixed | The compression backstop for secrets looks at each write alone once gzip has started | 1 | `internal/httpserver/compress.go` |
| [SR-261](security-review/module-02-authentication.md#sr-261) | Info | Fixed | The ID token's payload is decoded without the duplicate-member check its header gets | 2 | `internal/auth/oidc/idtoken.go` |
| [SR-262](security-review/module-02-authentication.md#sr-262) | Info | Fixed | Without `server.base_url` the URL of Ollama's signed token request is built from the request's Host header | 2 | `internal/auth/stage.go` |
| [SR-263](security-review/module-02-authentication.md#sr-263) | Info | Fixed | The return path after sign-in admits dot segments and leaves /ui/ | 2 | `internal/auth/oidc/service.go` |
| [SR-264](security-review/module-02-authentication.md#sr-264) | Info | Fixed | A token lifetime in seconds overflows before its bounds are checked | 2 | `internal/api/v1/authsettings_api.go` |
| [SR-265](security-review/module-03-authorization-core.md#sr-265) | Info | Fixed | A declaration of a system role other than admin would admit a token with admin: true of a non-administrator | 3 | `internal/authz/decide.go` |
| [SR-266](security-review/module-03-authorization-core.md#sr-266) | Info | Fixed | A CI subject without a bundle reads internal, and a repository document that does not parse fails open | 3 | `internal/authz/visibility.go` |
| [SR-267](security-review/module-03-authorization-core.md#sr-267) | Info | Fixed | A virtual repository's route matches include and exclude patterns on the name as passed | 3 | `internal/repository/routing.go` |
| [SR-268](security-review/module-03-authorization-core.md#sr-268) | Info | Fixed | The delivery decider over the snapshot answers delivered when the repository cannot be read | 3 | `internal/repository/delivery.go` |
| [SR-269](security-review/module-05-management-api-n-to-z.md#sr-269) | Info | Fixed | The client setup accepts the token placeholder in request values | 5 | `internal/api/v1/packages_api.go` |
| [SR-270](security-review/module-05-management-api-n-to-z.md#sr-270) | Info | Fixed | A project's usage list marks a subject as blocked for a block at a place of another project | 5 | `internal/api/v1/usage_api.go` |
| [SR-271](security-review/module-05-management-api-n-to-z.md#sr-271) | Info | Fixed | The 409 of an already queued download shows a queue row hidden from the caller | 5 | `internal/api/v1/remote_downloads_api.go` |
| [SR-272](security-review/module-06-registry-formats-and-uploads.md#sr-272) | Info | Fixed | A Hugging Face commit and a commit's file listing are decided on the model's document path, not on each file's path | 6 | `internal/formats/huggingface/commit.go` |
| [SR-273](security-review/module-07-language-formats.md#sr-273) | Info | Fixed | A PyPI upload spools the file before the permission on its project is decided | 7 | `internal/formats/pypi/upload.go` |
| [SR-274](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-274) | Info | Fixed | The address policy reads an embedded IPv4 address only from IPv4-mapped and configured NAT64 forms | 9 | `internal/outbound/policy.go` |
| [SR-275](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-275) | Info | Fixed | A remote's client certificate is also offered to an `https://` outbound proxy that asks for one | 9 | `internal/outbound/factory.go` |
| [SR-276](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-276) | Info | Fixed | A proxy's own address is exempt from a remote's private-address refusal also when it is dialled as a target | 9 | `internal/outbound/factory.go` |
| [SR-277](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-277) | Info | Fixed | The blocked-content-type check passes an answer whose `Content-Type` has a malformed parameter | 9 | `internal/proxy/fetch.go` |
| [SR-278](security-review/module-10-stored-content-and-file-serving.md#sr-278) | Info | Fixed | The test link's curl command quotes the URL without escaping single quotes | 10 | `internal/downloadlinks/testlink.go` |
| [SR-279](security-review/module-10-stored-content-and-file-serving.md#sr-279) | Info | Fixed | A multipart or sealed write is recorded as verified without a compare against the ingest digest | 10 | `internal/blob/transfer.go` |
| [SR-280](security-review/module-10-stored-content-and-file-serving.md#sr-280) | Info | Fixed | A file search's hidden position is sealed for no query, no repository and no caller | 10 | `internal/items/search.go` |
| [SR-281](security-review/module-10-stored-content-and-file-serving.md#sr-281) | Info | Fixed | A folder above more than 200 files of withheld versions is shown to a reader | 10 | `internal/files/examined.go` |
| [SR-282](security-review/module-11-cryptography-and-signing.md#sr-282) | Info | Fixed | No signature Quader makes or checks is post-quantum, though the toolchain ships ML-DSA | 11 | `docs/spec/formats/go.md` |
| [SR-283](security-review/module-11-cryptography-and-signing.md#sr-283) | Info | Fixed | Critical notations of an OpenPGP signature are not judged | 11 | `internal/openpgp/verify.go` |
| [SR-284](security-review/module-11-cryptography-and-signing.md#sr-284) | Info | Fixed | The CMS content-type attribute is required but its value is never compared | 11 | `internal/signatures/scheme/nugetcms/nugetcms.go` |
| [SR-285](security-review/module-11-cryptography-and-signing.md#sr-285) | Info | Fixed | A cleartext message read from a content blob is not held to begin with its header | 11 | `internal/signatures/scheme/openpgp/content.go` |
| [SR-286](security-review/module-11-cryptography-and-signing.md#sr-286) | Info | Fixed | An RSA key of a JWK Set has no upper bound on its modulus | 11 | `internal/auth/jws/jwk.go` |
| [SR-287](security-review/module-12-bastion.md#sr-287) | Info | Fixed | The Bastion's xorb number parser accepts a sign and has no lower bound | 12 | `internal/bastion/engine/xet.go` |
| [SR-288](security-review/module-12-bastion.md#sr-288) | Info | Fixed | A feed cursor with a non-UUID ID becomes a database error instead of invalid_cursor | 12 | `internal/bastion/iface/cursor.go` |
| [SR-289](security-review/module-12-bastion.md#sr-289) | Info | Fixed | A reported block's reason is stored without a length or value check | 12 | `internal/bastion/iface/usage.go` |
| [SR-290](security-review/module-13-backup-import-configuration-logging-cli.md#sr-290) | Info | Fixed | ScrubJSON skips a stored document without a trigger substring that Scrub itself would still redact | 13 | `internal/observability/redact_json.go` |
| [SR-291](security-review/module-13-backup-import-configuration-logging-cli.md#sr-291) | Info | Fixed | The Ansible importer writes the source's version string unescaped into a multipart part header | 13 | `internal/importer/ansible.go` |
| [SR-292](security-review/module-14-scanners-processes-format-host.md#sr-292) | Info | Fixed | The check of the definition index's signature accepts non-zero padding before the separator | 14 | `internal/malware/database/verify.go` |
| [SR-293](security-review/module-14-scanners-processes-format-host.md#sr-293) | Info | Fixed | A range with several limit events is evaluated as below every limit, where the OSV schema asks for below any | 14 | `internal/vuln/match/affects.go` |
| [SR-294](security-review/module-15-ci-federation-assistant-docs-search.md#sr-294) | Info | Fixed | The form-value redaction loops without end when a secret's pointer cannot be removed | 15 | `internal/agent/tools/tools.go` |
| [SR-295](security-review/module-15-ci-federation-assistant-docs-search.md#sr-295) | Info | Fixed | A pin leaf with ignoreCase counts as a pin and as inside a delegation's IDs | 15 | `internal/ci/claims/condition.go` |
| [SR-296](security-review/module-15-ci-federation-assistant-docs-search.md#sr-296) | Info | Fixed | The single-use record of a subject token ends with a raised clock skew or the issuer's recreation | 15 | `internal/meta/postgres/queries/ci_issuances.sql` |
| [SR-297](security-review/module-15-ci-federation-assistant-docs-search.md#sr-297) | Info | Fixed | A stored assistant key follows the endpoint to another port of the same host | 15 | `internal/agent/settings.go` |
| [SR-298](security-review/module-16-sql-coordination-deployment-secrets.md#sr-298) | Info | Fixed | A raw project key is the operand of a LIKE in the limit subjects' suggestion | 16 | `internal/meta/postgres/queries/limits.sql` |
| [SR-299](security-review/module-16-sql-coordination-deployment-secrets.md#sr-299) | Info | Fixed | The local UI development database has a fixed password in the repository | 16 | `deploy/ui-dev/compose.yaml` |
| [SR-300](security-review/module-16-sql-coordination-deployment-secrets.md#sr-300) | Info | Fixed | The readable-rows key of the package view joins name and version with U+001F, and no rule keeps it out of either | 16 | `internal/packages/view/service.go` |
| [SR-301](security-review/module-16-sql-coordination-deployment-secrets.md#sr-301) | Info | Fixed | MD5 decides the uniqueness of a property value and the key of an audit row | 16 | `internal/meta/postgres/migrations/00002_storage_core.sql` |
| [SR-302](security-review/module-16-sql-coordination-deployment-secrets.md#sr-302) | Info | Fixed | The release job installs npm packages with their scripts while the App's write token is stored in the checkout | 16 | `.github/workflows/release.yml` |
| [SR-303](security-review/module-17-web-ui-and-untrusted-markup.md#sr-303) | Info | Fixed | Sanitized upstream HTML has no bound on its size after the image rule ran | 17 | `internal/packages/readme/render.go` |
| [SR-304](security-review/module-18-formats-added-later.md#sr-304) | Info | Fixed | RubyGems remote serves a versions line it cannot read unfiltered to a caller whose view hides versions | 18 | `internal/formats/rubygems/handlers_remote.go` |
| [SR-305](security-review/module-19-shared-format-machinery.md#sr-305) | Info | Fixed | The item store applies no path rule to a path a format builds | 19 | `internal/formats/formats.go` |
| [SR-306](security-review/module-19-shared-format-machinery.md#sr-306) | Info | Fixed | The bidirectional-control check leaves other invisible and line-breaking characters in names | 19 | `internal/bidi/bidi.go` |
| [SR-307](security-review/module-19-shared-format-machinery.md#sr-307) | Info | Fixed | The e-mail domain of a pending link is compared under the Unicode case fold, which joins two distinct domains | 19 | `internal/auth/principal/pending.go` |
| [SR-308](security-review/module-19-shared-format-machinery.md#sr-308) | Info | Fixed | A NUL byte in a list filter passes the fold and reaches PostgreSQL as a text parameter | 19 | `internal/api/edge/list.go` |
| [SR-309](security-review/sweep-01-gate-skipped-on-sibling-path.md#sr-309) | Info | Fixed | The resolution explanation and a generic virtual's checksum read tell what a request's examination stored | sweep 1 | `internal/virtual/explain.go` |
| [SR-310](security-review/sweep-02-fine-decision-skipped-or-wrong-coordinate.md#sr-310) | Info | Fixed | PyPI, Helm, RubyGems and pub spool and parse a /files/ deploy before the decision on the package its path names | sweep 2 | `internal/formats/pypi/upload.go` |
| [SR-311](security-review/sweep-02-fine-decision-skipped-or-wrong-coordinate.md#sr-311) | Info | Fixed | A Helm provenance file joins a held version on an ownership answer taken before the commit transaction | sweep 2 | `internal/formats/helm/upload_prov.go` |
| [SR-312](security-review/sweep-05-superlinear-work-no-context.md#sr-312) | Info | Fixed | A pub remote's listing is scanned once for every version the remote holds, at every read of the listing | sweep 5 | `internal/formats/pub/held.go` |
| [SR-313](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-313) | Info | Fixed | The owners of a package name who added each owner to every reader | sweep 6 | `internal/api/v1/ownership_api.go` |
| [SR-314](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-314) | Info | Fixed | A project's anchor list shows each installation anchor's signature count of the whole installation | sweep 6 | `internal/api/v1/signatures_api.go` |
| [SR-315](security-review/sweep-06-answer-wider-than-callers-scope.md#sr-315) | Info | Fixed | The signatures answer names the anchors a repository's gate accepts to every reader | sweep 6 | `internal/api/v1/signatures_gate_members.go` |
| [SR-316](security-review/sweep-07-per-item-bound-without-sum-bound.md#sr-316) | Info | Fixed | Service accounts of a project and links of a repository are created without a bound on their number | sweep 7 | `internal/auth/principal/serviceaccounts.go` |
| [SR-317](security-review/sweep-09-two-readers-disagree.md#sr-317) | Info | Fixed | A pub remote decides a version on the entry's version and serves the upstream's pubspec, which names its own | sweep 9 | `internal/formats/pub/rewrite.go` |
| [SR-318](security-review/sweep-10-unescaped-value-in-generated-output.md#sr-318) | Info | Fixed | The UI's "same request with curl" puts the project of the page's address into a single-quoted word unescaped | sweep 10 | `web/src/app/features/repositories/repository-model.ts` |
| [SR-319](security-review/sweep-10-unescaped-value-in-generated-output.md#sr-319) | Info | Fixed | Setup templates and the CI snippet write the configured base URL into shell text without a quoting function | sweep 10 | `internal/config/server.go` |
| [SR-320](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-320) | Info | Fixed | The management API keeps U+0000 in body strings that are bounded by length only | sweep 11 | `internal/api/v1/decode.go` |
| [SR-321](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-321) | Info | Fixed | A Hugging Face commit's summary and description and a tag's message are bounded by length only | sweep 11 | `internal/formats/huggingface/commit.go` |
| [SR-322](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-322) | Info | Fixed | List cursors of jobs, delivery rules and cleanup hand their key values to SQL casts unchecked | sweep 11 | `internal/api/edge/list.go` |
| [SR-323](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-323) | Info | Fixed | A Bastion's served rows and status texts go to jsonb with U+0000 kept, and the refused batch is sent again | sweep 11 | `internal/bastion/iface/served.go` |
| [SR-324](security-review/sweep-11-unvalidated-value-into-postgres.md#sr-324) | Info | Fixed | A sign-in and a CI token exchange store the User-Agent with bytes that are no UTF-8 | sweep 11 | `internal/httpserver/chain.go` |
| [SR-325](security-review/sweep-12-caller-number-unchecked.md#sr-325) | Info | Fixed | A CI issuer's maxTtlSeconds is multiplied into a duration before its bounds are compared | sweep 12 | `internal/ci/issuers_validate.go` |
| [SR-326](security-review/sweep-12-caller-number-unchecked.md#sr-326) | Info | Fixed | An upstream's RateLimit-Reset is multiplied into a duration before the 6 h cap is applied | sweep 12 | `internal/proxy/upstream/ratelimit.go` |
| [SR-327](security-review/sweep-13-missing-recent-auth-on-sensitive-write.md#sr-327) | Info | Fixed | Emptying every trash can for good needs no recent sign-in, deleting one repository does | sweep 13 | `api/openapi.yaml` |
| [SR-328](security-review/sweep-14-kept-credential-survives-target-change.md#sr-328) | Info | Fixed | An Ollama remote's own key keeps signing for whatever upstream a write names | sweep 14 | `internal/formatdata/ollama/remote.go` |
| [SR-329](security-review/sweep-14-kept-credential-survives-target-change.md#sr-329) | Info | Fixed | A kept credential passes the move check when the stored `remote` section does not load | sweep 14 | `internal/repository/delegated.go` |

## The earlier run's findings at today's code

The run of 2026-12-18 read modules 1 to 9 at commit `49704f74cf` and module 10 on 2026-12-23; its findings `SEC-001` to
`SEC-057` are in this file's history (`git show 304ce25f3f:docs/projektplan/SECURITY_REPORT.md`). The second round of each of
those modules traced them again. What still holds is a finding above, under its `SR-` id.

<details>
<summary>57 earlier findings and what became of each</summary>

| Earlier id | Module | Verdict | Reason |
|---|---|---|---|
| SEC-001 | 1 | holds: [SR-005](security-review/module-01-http-edge.md#sr-005) | `internal/httpserver/surface.go:50` still tests the marker with `strings.Contains` before the other cases; `internal/api/v1/ratelimit.go:440` passes the family unlimited |
| SEC-002 | 1 | holds: [SR-192](security-review/module-17-web-ui-and-untrusted-markup.md#sr-192) | `internal/api/rawfiles/handler.go:633` (`mediaType`) keeps any parseable type; `internal/api/edge/content.go:90` serves it from the UI's origin |
| SEC-003 | 1 | holds: [SR-065](security-review/module-01-http-edge.md#sr-065) | `internal/api/login/connect.go:39` refuses `cross-site` and `same-site` only; `none` and an absent header reach `Start` |
| SEC-004 | 1 | holds: [SR-259](security-review/module-01-http-edge.md#sr-259) | `internal/api/v1/idempotency.go:147` keys the row by principal and key; `:315` compares method, route and body hash, no credential, no query |
| SEC-005 | 1 | holds: [SR-260](security-review/module-01-http-edge.md#sr-260) | `internal/httpserver/compress.go:131` checks the current write alone; dormant, every JSON writer writes once |
| SEC-006 | 2 | holds: [SR-001](security-review/module-02-authentication.md#sr-001) | `internal/auth/principal/manager.go:712` and `guards.go:24`: the guard reads role bindings only, the local administrator has none; `provisioner.go:160` and `session/store.go:244` complete the path. The earlier run's open point (`sync_username`) is traced: the login renames the principal until `oidc/breakglass.go:277` restores it at a start |
| SEC-007 | 2 | holds: [SR-006](security-review/module-02-authentication.md#sr-006) | `internal/auth/session/store.go:457` (`copyForRequest` copies the entry without `breakGlassKey`), read against `:123` |
| SEC-008 | 2 | holds: [SR-066](security-review/module-02-authentication.md#sr-066) | `internal/auth/stage.go:549` (round 1's lines; not traced again this round) |
| SEC-009 | 2 | holds: [SR-286](security-review/module-11-cryptography-and-signing.md#sr-286) | `internal/auth/jws/jwk.go:197` (round 1's lines; not traced again this round) |
| SEC-010 | 3 | holds: [SR-073](security-review/module-03-authorization-core.md#sr-073) | The explain part is unchanged: `internal/authz/explain_service.go:117`, `:164-180`, `internal/authz/exposure.go:475-478`. The part about the effective read and the owned packages is true in the code (`internal/authz/effective.go:157-160`, `internal/authz/ownership.go:1134-1180`) but is the specification's choice (R-EP-014, `docs/spec/endpoints.md:1281-1283`) and is not a finding |
| SEC-011 | 3 | holds: [SR-075](security-review/module-03-authorization-core.md#sr-075) | `guardRoleHolder` still asks system role bindings only: `internal/auth/principal/guards.go:24-33`, `internal/auth/principal/groups.go:582-593` |
| SEC-012 | 3 | holds: [SR-072](security-review/module-03-authorization-core.md#sr-072) | Round 1 traced it today: `internal/authz/validate.go:119` |
| SEC-013 | 3 | holds: [SR-071](security-review/module-03-authorization-core.md#sr-071) | Round 1 traced it today: `internal/api/v1/projects_api.go:526-541` |
| SEC-014 | 3 | holds: [SR-076](security-review/module-03-authorization-core.md#sr-076) | `internal/project/visibility.go:37-39`, `internal/repository/visibility.go:55`, `:95-96`; changed in one detail: `createProject` asks for a recent authentication today |
| SEC-015 | 3 | holds: [SR-266](security-review/module-03-authorization-core.md#sr-266) | The code is as described and still latent: `internal/authz/visibility.go:73-81`, `internal/authz/index.go:508-511` |
| SEC-016 | 4 | holds: [SR-085](security-review/module-04-management-api-a-to-m.md#sr-085) | `internal/api/v1/limits_api.go:488-506` takes any token UUID and any project ID of an existing issuer; `:556-566` renders name, account and project path from the unscoped queries `internal/meta/postgres/queries/limits.sql:187` and `:207`. Round 1 did not report it. Severity set to Low here (names only, Owner role needed) |
| SEC-017 | 4 | holds: [SR-080](security-review/module-04-management-api-a-to-m.md#sr-080) | `internal/api/v1/cleanup_api.go:946` hands `cw.Write` to `Service.Report` (`internal/cleanup/run.go:1272-1299`), which writes the cells as stored; `csvSafe` (`audit_api.go:537`) is not on the path |
| SEC-018 | 4 | holds: [SR-083](security-review/module-04-management-api-a-to-m.md#sr-083) | `internal/api/v1/malware_api.go:350-365`: `m.Repos.ByName` before any decision, "names no repository" for a missing name only |
| SEC-019 | 4 | holds: [SR-082](security-review/module-04-management-api-a-to-m.md#sr-082) | `internal/api/v1/ansible_upload.go:15-28` reads the task of `ansibleTarget(…, true)` without `readsRepository`; accepted without an id in `docs/security/ansible.md:126` |
| SEC-020 | 4 | holds: [SR-086](security-review/module-04-management-api-a-to-m.md#sr-086) | Two parts. Claims: `internal/api/v1/claims_api.go:57-71` and `:99-117`, reported here. Statistics: `internal/api/v1/items_api.go:279-311`, reported in round 1 as [SR-141](security-review/module-10-stored-content-and-file-serving.md#sr-141) |
| SEC-021 | 4 | holds: documented decision Q-API-215, no finding (row of Documented gaps) | `internal/api/v1/jobs_api.go:127-134` and `:241-256` show a job by `created_by` alone; `docs/security/tokens-and-credentials.md:229-233` states that reading stays open to a narrowed token. What each job kind writes into `result` and `error` is still not traced |
| SEC-022 | 5 | holds: [SR-093](security-review/module-05-management-api-n-to-z.md#sr-093) | `internal/api/v1/usage_api.go:1421-1441` calls `subjectOfParam` and `detail` with no `ownerSeesSubject`; the 404 is at `:295` |
| SEC-023 | 5 | holds: [SR-185](security-review/module-16-sql-coordination-deployment-secrets.md#sr-185) | `internal/files/trash.go:302` (404 for no match), `:324`, `:359` (403 naming the repository); ids up to 10,000 at `internal/api/v1/trash_api.go:271-287` |
| SEC-024 | 5 | holds: [SR-091](security-review/module-05-management-api-n-to-z.md#sr-091) and [SR-092](security-review/module-05-management-api-n-to-z.md#sr-092) | `internal/api/v1/signatures_gate_lists.go:78-82`, `signatures_gate_releases.go:96-100` ("names no repository"); `usage_api.go:157-160` before the ownership check at `:190` |
| SEC-025 | 5 | holds: [SR-094](security-review/module-05-management-api-n-to-z.md#sr-094) | `internal/api/v1/openapi.yaml:24765`, `:3152`, `:27782`, `:1192` carry no `x-quader-recent-auth`; `authorize.go:319` asks only with the mark |
| SEC-026 | 5 | holds: [SR-145](security-review/module-11-cryptography-and-signing.md#sr-145) | `internal/signing/keytype.go:34-36`, `:153`; the Terraform and apk keys are client-forced and stand in the inventory |
| SEC-027 | 5 | holds: [SR-269](security-review/module-05-management-api-n-to-z.md#sr-269) | Server side as described (`internal/api/v1/packages_api.go:1081-1106`); the suspected browser path does not exist: `web/src/app/features/setup/client-setup.ts:345-353` passes no `package`, `version` or `scope`, so Info |
| SEC-028 | 6 | holds: [SR-010](security-review/module-06-registry-formats-and-uploads.md#sr-010) | the loop over every part is unchanged and nothing sums a batch: `internal/formats/huggingface/lfs.go:306` |
| SEC-029 | 6 | holds: [SR-011](security-review/module-06-registry-formats-and-uploads.md#sr-011) | `readChildren` reads per entry, no repeat check, no closure cap: `internal/formats/ollama/handlers_manifest.go:389`; the bound is 10,000 today (`internal/formats/ollama/manifest.go:40`) |
| SEC-030 | 6 | holds: [SR-100](security-review/module-06-registry-formats-and-uploads.md#sr-100) | the mount check is wired to `oci.upload.start` alone: `internal/app/wire_registry.go:65`, `internal/api/registry/enforce.go:365`; `internal/formats/ollama/push.go:248`, `:172` |
| SEC-031 | 6 | holds: [SR-097](security-review/module-06-registry-formats-and-uploads.md#sr-097) | a cached xorb is written again without spending a reload: `internal/formats/huggingface/xet_write.go:372`, `:386` |
| SEC-032 | 6 | refuted | `sameHost` ignores the scheme (`internal/formats/ollama/remotekey.go:128`), but the signature never leaves in clear: `internal/proxy/authenticator.go:503` hands it to the hop policy, and `internal/outbound/hop.go:102`, `:131`, `:141` give no credential to a non-https hop or to another scheme, host or port |
| SEC-032 (the part asked of this module) | 9 | does not hold as a flaw; defence in depth only | `internal/proxy/authenticator.go:268-300` asks `Client.Allowed` before the token request; `internal/proxy/upstream/client.go:104-111` refuses http for an https origin |
| SEC-033 | 7 | holds: [SR-107](security-review/module-07-language-formats.md#sr-107) | `internal/formats/pypi/upload.go:160-177` loops without a part count, `:173` lifts the header limit, `:209-220` and `:222-228` charge unknown fields only |
| SEC-034 | 7 | holds: [SR-108](security-review/module-07-language-formats.md#sr-108) | `internal/formats/npm/remote/check.go:200-213` checks the key against the entry only; `internal/formats/npm/remote/rewrite.go:61` and `:91` concatenate it |
| SEC-035 | 7 | holds: [SR-273](security-review/module-07-language-formats.md#sr-273) | `internal/formats/pypi/upload.go:94` reads the form (spool at `:190`) before `publish` authorizes at `:334` |
| SEC-036 | 8 | holds: [SR-017](security-review/module-08-os-and-infrastructure-formats.md#sr-017) | `internal/formats/apk/adb/decode.go:120` reserves by the declared count, `decode.go:180` copies the commit blob per entry; the parse still precedes the signature check |
| SEC-037 | 8 | holds: [SR-019](security-review/module-08-os-and-infrastructure-formats.md#sr-019) | `internal/formats/rpm/upload.go:163` to 170 authorizes only a name `fileForm` splits; `paths.go:252` refuses an empty arch; round 1's note called it sound |
| SEC-038 | 8 | holds: [SR-116](security-review/module-08-os-and-infrastructure-formats.md#sr-116) | `internal/formats/terraform/git_pack.go:455` writes a blob per tree entry with no byte count; `git_pack.go:481` still runs outside the request's context |
| SEC-039 | 8 | holds: [SR-022](security-review/module-08-os-and-infrastructure-formats.md#sr-022) | `internal/formats/conda/condapkg/record.go:76` keeps raw members, `record.go:307` writes them as they are |
| SEC-040 | 8 | holds: [SR-121](security-review/module-08-os-and-infrastructure-formats.md#sr-121) | `internal/formats/apk/adb/sign.go:101`, `internal/formats/rpm/repodata/upstream.go:45`; its apk v2 SHA-1 part is documented as H-4164, its Terraform part is round 1's finding on the RSA key |
| SEC-041 | 8 | holds: [SR-120](security-review/module-08-os-and-infrastructure-formats.md#sr-120) | `internal/formats/ansible/collection/archive.go:345` and `archive.go:460` decode into structs |
| SEC-042 | 8 | holds: [SR-119](security-review/module-08-os-and-infrastructure-formats.md#sr-119) | `internal/formats/rpm/repodata/upstream.go:214` overwrites the location with each repetition, `upstream.go:241` keeps the last span only |
| SEC-043 | 9 | holds: documented gap H-6 (with H-282, H-393, H-516), no finding | the default deny list holds no private range (`internal/config/outbound.go:108`), only a generic remote with `privateAddresses` off refuses them (`internal/proxy/upstream/clients.go:546-548`, `internal/repository/validate_remote.go:423-433`); judged Medium here, so it stands in Documented gaps of this file and of round 1 |
| SEC-044 | 9 | holds: [SR-027](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-027) | `internal/repository/delegated.go:57-61`, `:83-93`: the SSH flag is `knownHostsWiden`, the S3 flag `sendHostsWiden`, the GCS key never moves; none reads the URL |
| SEC-045 | 9 | holds: [SR-129](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-129) | `internal/outbound/probe.go:203-213`, `:244-276`: `Location` is not a sensitive header; the open step is traced in Notes (`internal/outbound/conntest.go:260-270`, `internal/api/v1/conntest_stream.go:55-60`) |
| SEC-046 | 9 | holds: [SR-130](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-130) | `internal/repository/routing.go:1059-1061` |
| SEC-047 | 9 | holds: [SR-127](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-127) | `internal/outboundproxies/proxies.go:209-213`: only the host name is compared |
| SEC-048 | 9 | holds: [SR-275](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-275) | `internal/outbound/factory.go:457-484`; Go's `transport.go:1920-1934` uses `TLSClientConfig` for the proxy's handshake |
| SEC-049 | 9 | holds: [SR-276](security-review/module-09-outbound-proxy-mirror-virtual.md#sr-276) | `internal/outbound/factory.go:437-446`; `internal/outboundproxies/proxies.go:221-240` admits a bypass pattern that matches the proxy's host |
| SEC-050 | 10 | holds: [SR-030](security-review/module-10-stored-content-and-file-serving.md#sr-030) | `internal/files/copy.go:528` decides the source with `PathsAllowed` only; the only `admits` is the target's at `:611`; no `servable`, `hidesFor`, `ServeCheck` or `rulesRefusal` in the file |
| SEC-051 | 10 | holds: [SR-134](security-review/module-10-stored-content-and-file-serving.md#sr-134) | `internal/meta/postgres/queries/cleanup.sql:284-300`: the `EXISTS` over `items` has no repository filter |
| SEC-052 | 10 | holds: [SR-135](security-review/module-10-stored-content-and-file-serving.md#sr-135) | `internal/api/v1/properties_api.go:146-157` copies `Repositories` into the answer of the route at `:333-348` |
| SEC-053 | 10 | holds: [SR-136](security-review/module-10-stored-content-and-file-serving.md#sr-136) | `internal/files/copy.go:581-595`: `Path: f.Source` with "not permitted on the source" |
| SEC-054 | 10 | holds: [SR-177](security-review/module-16-sql-coordination-deployment-secrets.md#sr-177) | `internal/files/copy.go:655`, `internal/files/trash.go:574`, `internal/items/delete.go:574` |
| SEC-055 | 10 | holds: [SR-137](security-review/module-10-stored-content-and-file-serving.md#sr-137) | `internal/formats/ansible/publish.go:117-172` sets no `Bound`; `internal/formats/helm/upload.go:155-190` charges unknown parts only |
| SEC-056 | 10 | holds: [SR-138](security-review/module-10-stored-content-and-file-serving.md#sr-138) | `internal/config/storage_connections.go:74-75` checks user information only; used at `internal/blob/s3/credentials.go:71-87` |
| SEC-057 | 10 | holds: [SR-279](security-review/module-10-stored-content-and-file-serving.md#sr-279) | `internal/blob/transfer.go:131-144` and `internal/blob/sealedwrite.go:82-107` set `verified` from `c.Verifies()` |

</details>

## The reviewers' brief

Every reviewer worked under this brief, with its module's scope (at the head of the module's file) or its flaw class (at the
head of the sweep's file). The result files it names were the reviewers' working files outside the repository; this report is
built from them.

<details>
<summary>The brief</summary>

### Brief: defensive security review of Quader (read-only, findings are only collected)

Repository:  (Go backend, ~1M lines; Angular UI under web/). Review the checked-out tree as it is:
branch main, the code of commit 4cbed434e1 (later commits change one plan file only).
Quader is a self-hosted artifact repository manager (OCI, npm, Maven, PyPI, deb, rpm and many more formats, as local,
remote/proxy and virtual repositories). It is pre-alpha with no installation in use. The maintainer asked for a defensive
security review whose findings are fixed later in a separate session. Nothing is fixed now. Trust boundaries: the public
HTTP API, file uploads, upstream registries (untrusted answers), scanner and plugin processes, the Bastion.

#### Hard rules
- READ-ONLY for the repository. Change no file in it, create no file in it, run no git command that changes state. Other
  reviewers read the same checkout at the same time.
- The only file you write is your result file, at the path your task names, outside the repository.
- Do not run builds, `go test`, `npm`, servers or anything against a running system. Static review with Read/Grep/Glob;
  shell only for read-only commands (grep, ls, wc, git log, git show, `go doc`, `go version`).
- Write no working exploit and no attack payload. A description of the trigger condition, or a sketch of a unit test that
  would show the flaw in the local test setup, is the evidence.
- Never print or copy a secret value you find: name the file, the line and the kind of secret only.
- Do not spawn further agents.

#### Method
- Trace untrusted input from its entry point to the sink. Read the middleware and stages in front of a handler before you
  claim a missing check: much is enforced centrally (authentication stage, authorization enforcement point, request
  bounds, egress policy, the format host).
- Every finding must be verified in the code you read. `Confirmed` only if you traced the whole path
  (entry -> missing or incorrect check -> sink). Otherwise `Suspicion`, saying exactly what you could not verify.
  Never drop an uncertain finding silently, and never present an assumption as a fact.
- The project documents its known gaps under docs/security/*.md and docs/spec/**/*.md with ids like `H-123`. Grep that id
  space before you report (`grep -rn "<keyword>" docs/security docs/spec`). A flaw that is already written down there as a
  known or accepted gap goes into the table `## Documented gaps`, not into the findings; only a documented gap of severity
  High or Critical also gets a finding. Prefer undocumented code-level flaws.
- A path named in your scope may have moved; if it does not exist, find where its code went and review it there.
- No style nits, no generic best-practice advice without a concrete code location, no findings in `*_test.go` or test
  helpers unless production code imports them.
- Severity: Critical / High / Medium / Low / Info, honestly. An unauthenticated remote compromise is Critical; a
  defence-in-depth gap is Low or Info. The owner's crypto policy: no RSA, post-quantum schemes where possible; a deviation
  the ecosystem does not force is a Low (policy) finding.
- No cap on the number of findings: report everything that holds. Depth before breadth: read the paths that take
  untrusted input or decide access first, and say honestly what you did not read.

#### Your result file (Markdown, English, exactly these sections in this order; a section with nothing holds the word `none`)

```
#### Findings

### <short title that names the flaw, one line, no id>

- **Severity / CWE:** <Critical|High|Medium|Low|Info> / CWE-<n>
- **Status:** Confirmed | Suspicion (what was and was not verified)
- **Module:** <the module name your scope file gives>
- **Location:** `path/file.go:line` (function names; several locations allowed)
- **Description:** what is wrong and why
- **Trigger condition:** who can trigger it, with which role or credential, under which configuration (no payloads)
- **Impact:** what an attacker gains
- **Fix recommendation:** concrete, with a short code sketch where it helps
- **Regression test:** description or sketch of a test, with the package it belongs in, cheap (bytes, milliseconds)
- **Dependencies:** other findings it depends on or shares a fix with, written as [[exact title of that finding]];
  requirement or gap ids that touch it; or `none`

#### Documented gaps

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-<id> (`<file>`) | what the review met again | Low | `path/file.go:line` |

#### Checked and found sound

| Defence | Where |
|---|---|
| one line per defence you read and found to hold | `path/file.go` |

#### Not covered

| Not read | Why |
|---|---|
| files or questions of your scope you did not read or could not answer | time / other module / not verifiable statically |

#### Cryptography inventory

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `path/file.go:line` | every MD5, SHA-1 and asymmetric use you met in non-test code | what it is for | own / third-party / test |

#### Notes

anything your module's scope asks for beyond the sections above (for example the TLS facts), or `none`
```

Class of an inventory row: `own` (Quader generates or chooses the key or the algorithm), `third-party` (the ecosystem
dictates it; name the minimum sizes and hashes enforced), `test` (a test helper; say whether production code imports it).
Lines of at most 120 characters in the findings, plain characters in code spans (`<name>`, not HTML entities), no table
cell with a raw `|` in it.

Your final message is not prose: it is the structured result your task asks for (the path of your file, the index of your
findings, what is still not covered).

</details>
