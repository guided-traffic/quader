# Security review · module 5: Management API handlers, files n to z

Part of the [security review report](../SECURITY_REPORT.md): what 3 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: The same for `n` to `z`: `npm_versions.go`, `oci_settings_api.go`, `ollama_*.go`, `outbound_proxies_api.go`,
`overview_api.go`, `package_embedded_api.go`, `packages_*.go`, `patch.go`, `properties_api.go`, `registry_presets_api.go`,
`reindex.go`, `remote_downloads_api.go`, `resolution_api.go`, `scanners_api.go`, `search_*.go`, `services.go`, `setup_*.go`,
`signatures_*.go`, `signing_*.go`, `status_badges_api.go`, `storage_*.go`, `store.go`, `system_*.go`, `tasks_api.go`,
`terraform_*.go`, `trash_api.go`, `upstream_*.go`, `usage_api.go`, `vulnerabilities_*.go`, `yank_api.go`.
Focus: as module 4, and: storage connections, `system_*`, outbound proxies, signing keys, scanners, log levels and support
bundles gated to instance administrators; answers leaking object-store keys, proxy passwords, upstream credentials, private
keys; search and overview returning rows the caller may not read (filter after the page, counts as oracle); template use and
embedded tokens in setup snippets; SSRF in `setup_verify.go`, `setup_upstream.go`, `upstream_*.go` and the connection tests;
upstream README markup; trash, restore and yank across repositories; key generation algorithm and size in `signing_keys.go`.
The file list is of an earlier commit: also take every non-test, non-generated file of `internal/api/v1` in your letter range
that exists today and that no other module's scope names (list the directory).

## Findings

1 Medium · 7 Low · 3 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-009](#sr-009) | Medium | Confirmed | The download queue and the upstream catalogue of a remote decide read for the whole repository, never per name |
| [SR-090](#sr-090) | Low | Confirmed | The verify snippet of the client setup writes the package name unquoted into a shell command |
| [SR-091](#sr-091) | Low | Confirmed | Signature list filters tell any signed-in caller whether a repository exists |
| [SR-092](#sr-092) | Low | Confirmed | The place filter of the limit blocks tells a project Owner whether a repository of another project exists |
| [SR-093](#sr-093) | Low | Confirmed | A project Owner tells users of the instance from missing ones through the project's usage subject detail |
| [SR-094](#sr-094) | Low | Confirmed | Trust anchors, signer blocks, outbound proxies, repository signing keys and support bundles need no recent sign-in |
| [SR-095](#sr-095) | Low | Confirmed | The cursors of the signature refusal and release lists carry the digest of an entry the caller is not shown |
| [SR-096](#sr-096) | Low | Confirmed | A download start stores the package name and the version without a check of length or characters |
| [SR-269](#sr-269) | Info | Confirmed | The client setup accepts the token placeholder in request values |
| [SR-270](#sr-270) | Info | Confirmed | A project's usage list marks a subject as blocked for a block at a place of another project |
| [SR-271](#sr-271) | Info | Confirmed | The 409 of an already queued download shows a queue row hidden from the caller |

<a id="sr-009"></a>

### SR-009: The download queue and the upstream catalogue of a remote decide read for the whole repository, never per name

- **Severity / CWE:** Medium / CWE-863 (with CWE-200)
- **Status:** Confirmed (traced by reading: the operations' declaration `authenticated: true`, the one decision
  `downloadReader`, the engine's rule for a coordinate without package and path, the views that list every row; the
  writers of probe and client rows. Not run. Not verified: how often a remote is unlisted or read through a narrowed
  grant in practice.) Round 1 lists "Remote downloads: read decision first" and "Upstream catalogue: read decision
  first" as sound; the decision is taken first, but it is the wrong coordinate for what the answers then show.
- **Fixed:** 2026-12-23, by the change "the download queue and the upstream catalogue of a remote show you only the packages you
  may read" (package SRF-QUEUE-1; R-CUR-005, R-CUR-009, R-CUR-010, R-CUR-012, R-CUR-027, R-GENERIC-018, Q-CUR-343). Rows, bulks,
  syncs and catalogue hits are decided by the read of their name (`internal/api/v1/queue_names.go`): the queue's distinct names
  are read once, up to 100,000, and the readable ones are handed to the list, the counts, the cursor and "retry all failed"; the
  catalogue decides a name before the upstream is asked and again on the answer's name; a hidden name reads like a missing one.
  A reader of an unlisted generic remote by its level alone gets 404 from the lists. H-1722 is narrowed. What stays is H-4859: a
  manager with a narrowed token can still start or preview a name that token does not read (left, as decided), and in the mode
  `allExceptBlocked` asking for a version a rule blocks still asks the upstream about a name the caller may not read (the plan's
  follow-up SRF-REQNAME-1). Not measured: a real queue near 100,000 names.
- **Module:** Management API handlers, files n to z
- **Location:**
  - `internal/api/v1/remote_downloads_api.go:94-96` (`downloadReader`), `:202-216` (`downloadSetup`),
    `:834-859` (`failureView`, member `file`), `:1025` (`ListRemoteDownloads`), `:1141` (`GetRemoteDownload`),
    `:1342` (`GetRemoteDownloadBulk`), `:1363` (`ListRemoteDownloadBulks`), and `downloadView` (members `name`,
    `version`, `state`, `failure`)
  - `internal/api/v1/upstream_catalogue_api.go:81-115` (`catalogueSetup`, call at `:90`), `:462` (`hitRows`),
    `:529` (`hiddenPackage`), `:552` (`packageRow`), `:690` (`storedOf`)
  - `internal/authz/decide.go:451-456` (`unlistedReads`), `internal/authz/pattern.go:218-221` (`matchesIn`)
  - `internal/remotecuration/queue/client.go:94-113` (`ClientFailure`: a row named by the file's path),
    `internal/app/wire_remote_downloads.go:337` (probe rows, `Name: d.RowName()`)
- **Description:** Every read of the queue and of the catalogue starts with one decision:
  `Coordinate{Repository: key, Kind: KindMetadata, Actions: [Read]}`, with no `Package`, no `Path` and no `Listing`.
  The engine treats such a coordinate as repository level. Two rules follow from that, both written for other callers:
  1. `matchesIn` returns true for a repository-level coordinate whenever the subject holds any grant in the
     repository, so a grant narrowed to some packages or paths passes.
  2. `unlistedReads` admits the level (`internal`, `public`) of an unlisted repository for a metadata read that is no
     listing, no search and names no path or package. It was meant for "the repository exists and this is its
     configuration", not for a list of names.
  After the decision the handlers list every row of the repository. Only the origin `request` is hidden from a caller
  who does not hold manage; `name`, `version`, `state`, the bulk a row belongs to and `failure.file` go to every
  caller that passed. The catalogue does the same for every upstream name, with the stored state (`storedOf`), open
  requests and verdicts per hit. The packages list, the vulnerability report and the status badges of the same module
  use `ReadScopeOn` and row filters for exactly this case; the queue and the catalogue do not. On a format without
  package names (generic) a row's name is the path of the file: `downloadOnProbe` (default true) writes a probe row
  for a client's lookup, and `ClientFailure` writes a row for a client's failed fetch.
- **Trigger condition:**
  - (a) A signed-in user without any role in the project, on an unlisted generic remote whose level is `internal`
    (or `public`): `GET .../downloads` and `GET .../download-bulks` answer 200 with the paths other clients probed or
    failed to fetch. R-GENERIC-018 and `docs/security/visibility.md` promise that such a caller reads a file whose
    path it knows and learns nothing else; a listing answers 404 `deny.unlisted` everywhere else.
  - (b) A subject (user, group member, technical token) whose read grant on a remote is narrowed to a package or
    path pattern: the queue's lists and single reads, and the catalogue's search, levels and package lookup, answer
    for every name of the repository.
- **Impact:** (a) The path is the only secret of an unlisted file (H-2483). A level reader takes the paths from the
  queue and then fetches the files with the same level, which is the access the unlisted switch exists to prevent.
  (b) The names, versions, download states and failure texts of packages outside the grant, and through the
  catalogue which of the upstream's packages are stored, requested or under examination. H-1722 argues that a reader
  "could already fetch every one of those packages"; that does not hold for a narrowed grant.
- **Fix recommendation:** Decide what is shown, not only the door.
  - Lists: ask the list as a listing (`Listing: true`), so an unlisted level answers 404 as every other listing of
    the repository does, and filter the rows by the caller's read of each name (the read scope the packages list
    uses, or one `Decide` per row with `Package` or `Path`). A caller that holds manage keeps the whole list.
  - Single reads (`GetRemoteDownload`, `GetRemoteDownloadBulk`): decide with the row's name, answer 404 on a refusal.
  - Catalogue: decide each hit and the looked-up package with `Package: name`; count the rest as the mode
    `onlyAllowed` already does (`hiddenPackage`).
  ```go
  func rowReader(ctx context.Context, acc *edge.Access, key qname.Repo, t downloadTarget, r queue.Row) bool {
      c := authz.Coordinate{Repository: key, Kind: authz.KindMetadata, Actions: []authz.Action{authz.Read}}
      if namesPackages(t.Format) { c.Package = r.Name } else { c.Path = r.Name } // sketch: the format's kind of name
      return acc.Decide(ctx, c).Allowed()
  }
  ```
- **Regression test:** `internal/api/v1`, handler tests with the fake queue and the in-memory decision point, bytes
  and milliseconds: (1) a subject with read on the pattern `a*`, rows `a1` and `b1`: the list holds `a1` only and
  `GET .../downloads/<id of b1>` answers 404; (2) an unlisted generic remote of level `internal`, a signed-in caller
  without a role: the list answers 404, a holder of manage reads it; (3) the catalogue search of case (1) shows hits
  named `a...` and counts the others.
- **Dependencies:** [SR-271](#sr-271) (same view,
  same fix point); R-GENERIC-018, R-CUR-005, R-CUR-009, H-1722, H-2483. The same `downloadReader` decides
  `internal/api/v1/delivery_requests_api.go:45` (module 4's file) and the download syncs (through `downloadSetup`):
  one fix covers them.

<a id="sr-090"></a>

### SR-090: The verify snippet of the client setup writes the package name unquoted into a shell command

- **Severity / CWE:** Low / CWE-78 (CWE-116)
- **Status:** Confirmed (code path traced from the query parameter to the snippet line; that a UI path lets
  another person choose the `package` value was only partly checked: the two callers found pass a stored name)
- **Fixed:** 2026-12-24, by the change "a command or build file line shown for a package holds its name and version as plain
  values, or the request is refused" (package SRL-SNIPPET-1; R-SIG-055, Q-API-639). The verify command quotes the prefix and the
  image as one shell word; the digest's placeholder stays outside. The builder's new tests failed first.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/setup_verify.go:111-119` (`verifySnippet`),
  `internal/api/v1/packages_api.go:1081-1106` (`setupValues`), `internal/api/v1/packages_api.go:1209-1219`
  (`clientSetup`), `internal/formats/oci/names.go:49-54` (`names.Normalize`)
- **Description:** `GET .../client-setup` takes `package` from the query. `setupValues` refuses only a value
  over 256 bytes, a control character, a token shape and a leading `-`. `clientSetup` then asks the format's
  name rule. The OCI rule returns `s, true` for every string that holds one of the pattern characters
  ``*?[]{},!\`` without checking the image grammar. Install templates quote the value (`shell`, `quote(pkg)`).
  `verifySnippet` does not: it appends `in.Data.ImagePrefix + "/" + image + "@sha256:" + ...` with
  `image = in.Package` as a raw line of a `cosign verify-attestation` command. A value with a pattern character
  and shell metacharacters (`;`, `$( )`, a backtick, a space, `&`) therefore reaches a command line the page
  offers with a copy action.
- **Trigger condition:** a caller with `read` on an OCI repository (the operation is `action: read`), a signing
  identity is current, the repository is not a Bastion's and the format attests. The answer goes to the caller
  itself, so harm needs a second person who opens or copies a snippet whose `package` an attacker chose (a
  link or a view that passes a name from the URL; not found in the two UI callers read).
- **Impact:** a command a user pastes into a shell can carry a second command. No server-side effect.
- **Fix recommendation:** quote the reference as the install snippets do, and keep the reader's placeholders
  outside the quotes only where they are fixed text:
  `lines = append(lines, "  "+shellQuote(in.Data.ImagePrefix+"/"+image)+"@sha256:"+verifyDigestRef)`.
  In addition refuse in `clientSetup` a `package` that is a pattern and not a name when the snippet is for one
  artifact (`ValidName` for OCI).
- **Regression test:** `internal/api/v1`, unit test of `verifySnippet` with `setupInput{Package: "a*;b c"}` and
  an `ImagePrefix`: the last line must hold the value inside single quotes and no unquoted `;` or space. Bytes,
  microseconds.
- **Dependencies:** R-API-030; none

<a id="sr-091"></a>

### SR-091: Signature list filters tell any signed-in caller whether a repository exists

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed (the three query builders and their declarations read; the 400 and the empty 200 follow
  from the code, no run was made)
- **Fixed:** 2026-12-24, by the change "filtering the malware finds or the signature lists by a repository no longer tells a
  hidden repository from one that does not exist" (package SRL-REPOFILTER-1; R-AUTHZ-016, R-API-011, R-SIG-034, R-SIG-073,
  Q-API-630). The signature findings, the refused downloads and the releases read the filter through the one helper of
  [SR-083](module-04-management-api-a-to-m.md#sr-083), so a missing name and a hidden one get the same empty page. The
  integration area `signatures` holds one case over the three lists. The security audit, opened with the address of a deleted
  repository, shows an empty list instead of an error.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/signatures_findings.go:77` (`signatureFindingsQuery`),
  `internal/api/v1/signatures_gate_lists.go:78` (`refusalsQuery`),
  `internal/api/v1/signatures_gate_releases.go:96` (`releasesQuery`)
- **Description:** `GET /api/v1/signatures/findings`, `/signatures/refusals` and `/signatures/releases` are
  declared `authenticated`. Their filter `repository=<project>/<key>` is resolved with `sv.Repos.ByName` on the
  replica's snapshot before any decision. A name no repository has answers 400 with the field detail "names no
  repository". A repository that exists and that the caller cannot see passes the lookup, and the list answers
  200 with an empty page because the rows are then filtered by what the caller reads. The two answers differ
  for every caller.
- **Trigger condition:** any signed-in user (an external user included) or token these operations admit; the
  signature store is wired (else 503). No role is needed.
- **Impact:** existence of private repositories and of project keys by guessing names (R-AUTHZ-016 hides them
  elsewhere with the 404 of a missing one).
- **Fix recommendation:** answer an unknown name like an unreadable one: on `errs.NotFound` set a filter that
  matches nothing (`fq.RepoID = -1`) and return the empty page; or resolve the name through `readableOf` and
  treat "not readable" and "not found" alike.
- **Regression test:** `internal/api/v1`, handler test with a fake `Repos`: the same caller asks with a missing
  name and with the name of a repository it does not read; status and body must be equal. Bytes,
  milliseconds.
- **Dependencies:** same pattern as the finding below; R-AUTHZ-016;
  [SR-092](#sr-092)

<a id="sr-092"></a>

### SR-092: The place filter of the limit blocks tells a project Owner whether a repository of another project exists

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed for `place=repository:<project>/<key>` (lookup before the ownership check, both
  answers read in the code). Suspicion for `place=project:<key>`: `ownerPlaces` calls `l.Projects` before the
  ownership check as well, but the error of an unknown project key was not traced.
- **Fixed:** 2026-12-25, by the change "a project's Owner reads in the download limits and the usage only what concerns the own
  project" (package SRL-LIMITVIEW-1; R-LIM-033, Q-LIM-664). The project is read from the filter's text and the caller's right to
  it decided before anything is looked up: a place outside the caller's projects is one `403`, whether it exists or not, for
  `project:` as for `repository:`. A unit test holds it.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/usage_api.go:146-164` (`placeParam`), `internal/api/v1/usage_api.go:179-195`
  (`ListLimitBlocks`)
- **Description:** `GET /api/v1/limits/blocks` admits a holder of `limits:read` or an Owner of any project
  (the declaration names no project). For a caller without `limits:read` the handler first runs `placeParam`,
  which resolves the repository with `l.Repos.ByName` and returns its not-found error, and only then checks
  `s.owns(ctx, project)` and answers 403 "An Owner reads the blocks of its own project only.". A missing
  repository is a 404, an existing one of a foreign project a 403. `ExplainLimits` in the same file checks
  ownership first and does not have the flaw.
- **Trigger condition:** a user who is Owner of at least one project and holds no `limits:read`.
- **Impact:** existence of repositories (and probably of projects) the caller cannot see.
- **Fix recommendation:** parse the project key out of the place first, refuse with the 403 when the caller
  neither reads limits nor owns that project, and resolve the place only afterwards.
- **Regression test:** `internal/api/v1`, handler test: an Owner of project `a` asks for
  `place=repository:b/missing` and `place=repository:b/existing`; both must answer the same 403. Bytes,
  milliseconds.
- **Dependencies:** [SR-091](#sr-091);
  R-LIM-025, R-AUTHZ-016

<a id="sr-093"></a>

### SR-093: A project Owner tells users of the instance from missing ones through the project's usage subject detail

- **Severity / CWE:** Low / CWE-203 (CWE-639)
- **Status:** Confirmed (handler traced from the path values to the answer; `Principals.ByName` was not read:
  whether it also answers disabled users and the local administrator is not verified). Round 1 saw this and wrote
  it into its notes as no finding; the trace below is why it is one.
- **Fixed:** 2026-12-25, by the same change as SR-092 (package SRL-LIMITVIEW-1; R-LIM-034, Q-LIM-662). Without `usage:read` an
  Owner opens itself and a subject of any kind that the project's usage of the last 30 days shows, the longest period of its
  list; everything else is one `404`. A unit test and cases of the integration area `limits` hold it.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/usage_api.go:1401-1412` (`GetProjectUsageSubject`), `:1421-1441`
  (`subjectDetail`, the last parameter is an unused `_ bool`), `:283-330` (`subjectOfParam`), `:1189-1281`
  (`detail`), `internal/api/v1/limits_names.go:69-97` (`subjectRep`)
- **Description:** the operation admits `usage:read` or the role Owner of the project. `subjectOfParam` resolves
  `user/<name>`, `technicalToken/<id>` and `ci/<issuer>:<project>` against the whole installation: an unknown user
  is 404 "No user has this name.", an unknown issuer 404 "No CI issuer has this name.". For a subject that exists
  `detail` answers 200 with its representation (user name and display name; a technical token's name, account
  and level; the issuer's name), with empty figures when the subject never used the project. The sibling
  `ExplainLimits` closes exactly this (`ownerSeesSubject`, `ownerUnseenSubject`, `:465-471`, `:489-513`); the
  detail has no such bound.
- **Trigger condition:** an Owner of any one project without `usage:read` or `identities:read`.
- **Impact:** user names and display names of the installation by guessing, CI issuer names, and for a known
  technical-token id (a UUID, not guessable) its name, account and level. The principal lookup an Owner has for
  its member list offers active users by a prefix of two characters, so the gain over it is the exact-name test,
  principals that lookup never offers, the issuers and the tokens.
- **Fix recommendation:** in `GetProjectUsageSubject`, after `subjectOfParam`, call
  `s.ownerSeesSubject(ctx, l, projectKey, subj)` when the caller holds no `usage:read`, and map the 404 of
  `subjectOfParam` to `ownerUnseenSubject()` on that path; replace the dead `_ bool` by that decision.
- **Regression test:** `internal/api/v1`, beside the tests of R-LIM-035: an Owner of project `a` asks
  `/projects/a/usage/subjects/user/<existing user without usage in a>` and `/user/<unknown>`; both answers must be
  the same 404. Bytes, milliseconds.
- **Dependencies:** R-LIM-034, R-LIM-035, Q-LIM-50;
  [SR-092](#sr-092).
  First reported as SEC-022.

<a id="sr-094"></a>

### SR-094: Trust anchors, signer blocks, outbound proxies, repository signing keys and support bundles need no recent sign-in

- **Severity / CWE:** Low / CWE-306
- **Status:** Confirmed for the declarations and for the central step (`RecentAuth` is asked only where the
  operation carries the mark; no handler of these operations asks itself). For the anchors and the blocks the
  specification says so on purpose (`docs/spec/signatures.md:1097`: "the switch with a recent authentication");
  for the others no decision was found. Round 1's table of sound defences says anchors and blocks need a recent
  sign-in; they do not.
- **Fixed:** 2026-12-25, by the change "adding a trust anchor, an outbound proxy or a signing key asks for a recent sign-in"
  (package SRL-RECENTTRUST-1; R-API-007, Q-API-1400). A unit test holds every marked operation. By the package's decision
  promoting a key, removing an anchor, blocking a signer, the log levels and the support bundles ask for nothing: they add no
  trust, or hold no secret.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/openapi.yaml:24765` (`createSignatureAnchor`), `:24854`, `:24912`, `:24977`
  (`createProjectSignatureAnchor`), `:25038`, `:25096`, `:25152` (`createSignatureBlock`), `:25220`, `:3152`
  (`createOutboundProxy`), `:3253`, `:3311`, `:27782` (`createNextSigningKey`), `:27831` (`promoteSigningKey`),
  `:27566` (`createTerraformSigningKey`), `:1043` (`putLogLevelOverride`), `:1192` (`createSupportBundle`), `:1311`
  (`downloadSupportBundle`); `internal/api/v1/authorize.go:317-320`
- **Description:** R-API-007 (`docs/spec/api-and-ui.md:350`) asks for a recent sign-in so that a stolen or
  forgotten session cannot mint credentials or widen what a principal may do. `updateSignatureSettings` and every
  operation of the signing identity carry `x-quader-recent-auth: true`. The operations above do not: a trust
  anchor decides which signer counts as verified and passes the gate, removing a block lets a blocked signer pass
  again, an outbound proxy decides which host carries the upstream traffic (and its credentials), a promoted
  repository key signs the index clients trust, a support bundle collects configuration, logs and profiles.
- **Trigger condition:** an unattended or hijacked browser session of an administrator or security
  administrator (anchors, blocks), of a project Owner while project anchors are on (project anchors), of an
  administrator (proxies, log levels, bundles), of a holder of `manage` (repository signing keys).
- **Impact:** lasting changes of trust without the identity provider's round trip.
- **Fix recommendation:** mark the writes of anchors and blocks, the writes of outbound proxies, the create,
  import and promote of repository and Terraform signing keys and the create and download of support bundles
  with `x-quader-recent-auth: true`; extend the table of R-API-007 and the classification test in the same change.
- **Regression test:** `internal/api/v1`, the test that compares the document's marks with the table of
  R-API-007: each listed operation answers 401 `reauthentication_required` for a session older than the window.
  Bytes, milliseconds.
- **Dependencies:** R-API-007, R-AUTH-011, R-AUTHZ-037. First reported as SEC-025.

<a id="sr-095"></a>

### SR-095: The cursors of the signature refusal and release lists carry the digest of an entry the caller is not shown

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed (both pages and the cursor's encoding read). Not verified: how common a caller with
  read on a part of a repository is in an installation.
- **Fixed:** 2026-12-25, by the change "the position marker of a paged list tells nothing about entries you may not see, and
  only Quader can write one" (package SRL-CURSOR-1; R-API-010, Q-API-2110): the cursor of every list is encrypted with a key of
  the installation's key ring and opens only in the list, with the filters and the sort it was issued for. Unit tests hold it.
  `GET /api/v1/package-owners` had the same flaw and is closed the same way. The usage lists and the upstream catalogue keep
  cursors of their own, unsealed: they name a row the caller was shown and the upstream's position.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/signatures_gate_lists.go:116-134` (`refusalsPage`),
  `internal/api/v1/signatures_gate_releases.go:185-203` (`releasesPage`), `internal/api/edge/list.go:222-225`
  (`EncodeCursor`: base64url of plain JSON)
- **Description:** both lists read a page from the store for every repository the caller reads in full or in
  part and then drop the entries whose path the caller may not read. The cursor of the next page is built from
  the last row the store read, "whether or not the caller sees it": its time, the numeric repository id and the
  SHA-256 of the artifact. The cursor is not sealed, so the caller decodes it.
- **Trigger condition:** a signed-in caller whose read of a repository is limited to some paths, and a refused
  download or a release of an artifact outside them that ends a page (the caller chooses `limit`, from 1).
- **Impact:** with `limit=1` the caller walks the list and reads, for every hidden entry, the digest of the
  artifact, the time of its last refusal or of its release and the repository it is in: which content is stored
  where it may not read, testable against files it knows.
- **Fix recommendation:** build the cursor from the last row the caller was shown and read on in the handler
  until the page is full or the store is exhausted (bounded), or seal the cursor of these two lists.
- **Regression test:** `internal/api/v1`, handler test with a fake store of one hidden and one shown refusal
  and `limit=1`: no cursor the caller receives decodes to the hidden row's digest. Bytes, milliseconds.
- **Dependencies:** [SR-091](#sr-091); R-SIG-073,
  R-MAL-022

<a id="sr-096"></a>

### SR-096: A download start stores the package name and the version without a check of length or characters

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed for the missing check (handler, service and insert read; the table's CHECK constraints read).
  Suspicion for the status code: that the constraint violation and a NUL byte surface as 500 is inferred from the
  absence of any mapping of the PostgreSQL error on this path (`downloadError` maps the queue's own errors only); it
  was not run. Not verified: what the `VersionProbe` of each of the 25 formats does with a name it does not accept
  once a worker picks the row up (npm, Go, PyPI and Cargo were read and refuse it).
- **Fixed:** 2026-12-23, with SR-009, by the change "the download queue and the upstream catalogue of a remote show you only the
  packages you may read" (package SRF-QUEUE-1): one function (`checkDownloadNames`) is called by preview, start and sync before
  the right to start is asked; a name, version or sub-section no package of the format can have answers 422 at `/name`,
  `/version` or `/section`.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/remote_downloads_api.go:308-359` (`parseDownloadRequest`), `:490-515` (`mayStart`),
  `:584` (`StartRemoteDownload`), `:644-667` (`startDownload`); `internal/remotecuration/queue/service.go:125-160`
  (`add`); `internal/remotecuration/queue/store_pg.go:158` (`Insert`);
  `internal/meta/postgres/migrations/00114_remote_curation.sql:96-97` (the CHECKs of `remote_download`)
- **Description:** For the level `version` the body's `name` and `version` are only checked for presence. They go
  unchanged to the rules' decision, to the populate decision and into the row. The table holds a name to 1,024 and a
  version to 256 characters; nothing in front of the insert does. The other entries of the same data are bounded:
  the catalogue lookup by `catalogue.CheckName` (512 bytes), a delivery request by the format's name rule. A package
  bulk's `name` takes the same way into `StartBulk`.
- **Trigger condition:** A caller who may populate the remote (in mode `allExceptBlocked` any name the rules do not
  block is delivered, so `mayStart` passes for an invented name), with a name or version up to the body limit, or
  one that holds a NUL or other control characters.
- **Impact:** A request that should be a 422 ends as an internal error with a rolled-back transaction after the
  repository lock was taken; a name with control characters or of 1,024 characters is stored, counts toward
  `MaxWaiting`, is shown in the queue's list of every reader and is handed to the format's upstream code. No access
  is gained.
- **Fix recommendation:** In `parseDownloadRequest`, hold `name`, `version` and `section` to the table's bounds and
  refuse control characters, then ask the format's own name rule where it has one (as the delivery request does),
  before `mayStart`; answer 422 with the field. Map a constraint violation of the insert to `validation_failed`
  as a second line.
- **Regression test:** `internal/api/v1`, unit test of `parseDownloadRequest`: a name of 1,025 characters, a version
  of 257 characters and a name holding a control character each answer 422 at `/name` or `/version`; no store needed.
- **Dependencies:** none

<a id="sr-269"></a>

### SR-269: The client setup accepts the token placeholder in request values

- **Severity / CWE:** Info / CWE-74
- **Status:** Confirmed for the server (a value that holds the text of the placeholder passes `setupValues` and
  stands in the snippet). The browser path the earlier run suspected does not exist today: the one caller of
  `fillSnippet` passes `client`, `credentials`, `bastion`, `address` and `root` only, `root` is held to rpm's
  folder grammar and `address` to a listed base URL, and the callers that pass `package` and `version` ask with
  `credentials=none` and fill no token.
- **Fixed:** 2026-12-24, by the same change as SR-090 (package SRL-SNIPPET-1; R-API-030, Q-API-638). A package, version, scope,
  kind or client that holds the token's placeholder is refused with `422`. What stays: a file really named with that text still
  reaches a generic snippet through `path`.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/packages_api.go:1081-1106` (`setupValues`), `internal/api/v1/setup_snippets.go:32`
  (`tokenPlaceholder`), `:182-197` (credentials rewritten before the package is substituted),
  `web/src/app/features/setup/client-setup.ts:45-49` (`fillToken` replaces every occurrence), `:340-354`
- **Description:** with `credentials=placeholder` the answer marks where the token goes with the literal
  placeholder, and the contract tells a client to replace every occurrence (R-API-030, R-UI-016). `package`,
  `version` and `scope` may hold the same text (the braces pass most formats' name rule as pattern characters),
  and a `scope` that holds the template's token reference is rewritten to the placeholder like the template's
  own. A client that follows the contract and passes such values would write the token where a version or a name
  stands, for example into an argument sent to an upstream.
- **Trigger condition:** none in the shipped web client; a future page or another client of the API that both
  passes a value from a link and fills the token.
- **Impact:** none today; a token in the wrong place of a command once such a client exists.
- **Fix recommendation:** refuse a value that holds `{{` or one of `formats.SetupTokenRefs()` in `setupValues`,
  and let the answer's marks, not a text search, say where the token goes.
- **Regression test:** `internal/api/v1`, unit test of `setupValues`: a `version` equal to the placeholder is
  refused with 422. Microseconds.
- **Dependencies:**
  [SR-189](module-17-web-ui-and-untrusted-markup.md#sr-189);
  H-297. First reported as SEC-027.

<a id="sr-270"></a>

### SR-270: A project's usage list marks a subject as blocked for a block at a place of another project

- **Severity / CWE:** Info / CWE-200
- **Status:** Confirmed (the read of the blocks is not narrowed by the list's scope)
- **Fixed:** 2026-12-25, by the same change as SR-092 (a rider of the package SRL-LIMITVIEW-1; R-LIM-034, Q-LIM-666). In the
  list of a project, a repository or a place a block marks a row only at a place the subject's rows there recorded in the last
  24 hours, the instance's budget included; the list of the whole installation counts every block. The blocks are read without
  the cap of 10,000. A unit test and a case of the integration area `limits` hold it.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/usage_api.go:829-839`, `:854-867` (`usageRows`), reached from
  `ListProjectUsage` (`:1150-1162`) and `ExportProjectUsage` (`:1165-1176`)
- **Description:** `usageRows` reads every active block of the installation (`l.Store.Blocks(ctx, true, nil,
  10_000)`) and marks a row `blocked` with `blockedUntil` when the subject has a block at any place. The list of a
  project is otherwise held to the project's repositories, and `ListLimitBlocks` shows an Owner the blocks of its
  own places only.
- **Trigger condition:** an Owner of a project whose repositories a subject used, while that subject is
  blocked at a repository or a project the Owner does not own.
- **Impact:** the Owner learns that the user, token, CI project or address is blocked elsewhere and until when.
  Beyond 10,000 active blocks the mark is silently incomplete.
- **Fix recommendation:** pass the scope's place keys (`ownerPlaces`) to `Blocks` when the scope names
  repositories.
- **Regression test:** `internal/api/v1`, handler test with a fake store: a block at a repository of project `b`
  must not change the row of the same subject in the list of project `a`. Bytes, milliseconds.
- **Dependencies:** R-LIM-034; none

<a id="sr-271"></a>

### SR-271: The 409 of an already queued download shows a queue row hidden from the caller

- **Severity / CWE:** Info / CWE-200
- **Status:** Confirmed for the code path (`queue.Service.Add` answers the active row of any origin, the handler
  renders it without `rowHidden`). Suspicion for reach: a caller who is no manager starts a download only of a
  version the rules deliver, and whether a request's examination is ever queued for such a version was not traced.
- **Fixed:** 2026-12-23, with SR-009, by the change "the download queue and the upstream catalogue of a remote show you only the
  packages you may read" (package SRF-QUEUE-1): `409 already_queued` shows the row, its ID and its state only to a caller who is
  shown that row; `409 already_synced` and the preview's `existing` leave out the ID of a hidden sync.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/remote_downloads_api.go:710-724` (`downloadError`), `:741-768`
  (`downloadView`), `:1403-1405` (`rowHidden`), `internal/remotecuration/queue/service.go:130-133`
- **Description:** a row of origin `request` is hidden from everyone who may not decide the repository's
  requests, the asker included, "since what the run met would say whether the upstream has the name"
  (`hiddenOrigin`, `:104-112`); the reads by id and the lists answer 404 or leave it out. `downloadError` answers
  409 `already_queued` with the full view of the conflicting row (its id, origin, request id, state, attempts,
  counts and bytes) to whoever started the second download.
- **Trigger condition:** a caller with the right to populate asks for a version for which a request's
  examination is queued or running.
- **Impact:** the existence of a pending request for the version and the progress of its run.
- **Fix recommendation:** in `downloadError`, answer the 409 without the `download` extension and without the
  row's id when `s.rowHidden(ctx, acc, t, qe.Row)`.
- **Regression test:** `internal/api/v1`, handler test with a fake queue that answers a `QueuedError` of origin
  `request` to a caller without `manage`: the problem document holds no `download` member. Bytes, milliseconds.
- **Dependencies:** R-CUR-012, Q-CUR-283; none

Reported here as well and kept with another module's finding of the same flaw: "Trash restore and removal by entry id name the
repository of entries the caller cannot see" in [SR-185](module-16-sql-coordination-deployment-secrets.md#sr-185); "The storage
quota read of a project tells an anonymous caller which project keys exist" in [SR-071](module-03-authorization-core.md#sr-071);
"Install snippets quote the package and the version for a bare shell word, also inside a template's quotes or code" in
[SR-189](module-17-web-ui-and-untrusted-markup.md#sr-189); "The signing identity offers and accepts RSA keys the ecosystem does
not force" in [SR-145](module-11-cryptography-and-signing.md#sr-145).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-735 | The secret key of an import and its passphrase stay in process memory until collected | Low | `docs/security/repository-signing-keys.md:198`, met in `internal/api/v1/signing_keys.go` |
| H-765 | An imported secret key passes through the operator's browser | Low | `docs/security/repository-signing-keys.md:207` |
| H-1210 | An imported signing key passes through the administrator's browser | Low | `docs/security/artifact-signatures.md:552`, met in `internal/api/v1/signing_api.go` |
| H-1167 | A project Owner's anchor is shown to every reader of the project's repositories | Low | `docs/security/artifact-signatures.md:294`, met in `ListProjectSignatureAnchors` |
| H-1193 | `cosign verify` with Quader's identity accepts Quader's receipt as a signature of the image | Low | `docs/security/artifact-signatures.md:455`, met in `setup_verify.go` |
| H-1225 | The impact of a block of an identity is a lower bound beyond the preview limit | Info | `docs/security/artifact-signatures.md:527`, met in `CountSignatureImpact` |
| H-1011 | A project Owner reads the addresses of the anonymous callers of its repositories | Low | `docs/security/usage-and-limits.md:193`, met in `usage_api.go` |
| H-2615 | The time of a file search grows with files the caller may not list | Low | `docs/security/search.md:140`, met in `search_items_api.go` |
| H-985 | The time of a suggestion depends on names the caller cannot read | Low | `docs/security/search.md:148`, met in `search_api.go` |
| H-986 | Search texts are in the request log with the principal | Low | `docs/security/search.md:165` |
| H-2491, H-2492 | A badge address's first request reads live, and the kept rows grow with the addresses asked for | Low | `docs/security/status-badges.md:58`, `:67`, met in `status_badges_api.go` |
| H-3508 | A deleted file stays stored until the trash can's retention passed | Low | `docs/security/file-transfer.md:435`, met in `trash_api.go` |
| H-1722 | The catalogue shows what the upstream credential sees | Low | `docs/security/remote-curation.md:350`, met in `upstream_catalogue_api.go` |
| H-4481, H-4482 | The starter of a row reads an internal upstream's words; a secret the scrub does not know reaches them | Low | `docs/security/remote-curation.md:563`, `:572`, met in `remote_downloads_api.go` |
| H-2300 | The open findings of a public image tell an attacker where to aim | Low | `docs/security/vulnerability-scanning.md:419`, met in `vulnerabilities_api.go` |
| H-298 | A rendering over its time limit runs to its end in its slot | Low | `docs/security/untrusted-markup.md:80`, met where READMEs are rendered |
| H-297 (`docs/security/tokens-and-credentials.md:496`) | A token on the setup page is readable by anything that runs in the page until the page is left | Low | `web/src/app/features/setup/client-setup.ts:45-61` |
| H-3024 (`docs/security/terraform.md:518`) | A token the setup writes into the CLI configuration stays there | Low | `internal/formats/terraform/setup.go` (configure snippets) |
| H-1223 (`docs/security/artifact-signatures.md:517`) | A release keeps passing an artifact after its signer is blocked; the impact lists such releases apart | Low | `internal/api/v1/signatures_gate_lists.go:176-187`, `signatures_gate_releases.go:346-404` |
| H-1167 (`docs/security/artifact-signatures.md:294`) | A repository's gate view names the titles of the anchors it chose, a project Owner's included | Low | `internal/api/v1/signatures_gate_members.go` (`gateAnchors`) |
| H-282 (`docs/security/egress.md:381`) | The upstream test hands its caller, a project Owner included, the first bytes and headers of a failed stage's answer | Low | `internal/api/v1/upstream_api.go` (`TestUpstream`, `TestRepositoryUpstream`) |
| Q-REPO-572 (`docs/spec/repositories-and-proxy.md:13243`) | A kept outbound-proxy password follows a change of the proxy URL's scheme or port; only a change of the host asks for it again. The decision's table does not weigh a change from `https` to `http`, after which the password travels as Basic in clear text. Module 9 round 1 reports the same as a finding | Low | `internal/outboundproxies/proxies.go:209-213` (`checkPassword`), `internal/outboundproxies/store.go:254` |
| H-1722 (`docs/security/remote-curation.md:350`) | The catalogue answers with the view of the upstream account to every reader; see the first finding for the case its argument does not cover | Low | `internal/api/v1/upstream_catalogue_api.go:190`, `:224`, `:330` |
| H-1725 (`docs/security/remote-curation.md:376`) | A holder of manage starts bulks up to the bulk's bound without a ceiling over several bulks | Low | `internal/api/v1/remote_downloads_api.go:644` (`startDownload`, `StartBulk`) |
| H-1729 (`docs/security/remote-curation.md:412`) | A reader sees a stored version that is not delivered, with its verdicts, before a decision | Info | `internal/api/v1/upstream_catalogue_api.go:552` (`packageRow`) |
| H-1883 (`docs/security/remote-curation.md:480`) | A reader of the queue sees that the upstream's quota is used up and when it returns | Info | `internal/api/v1/remote_downloads_api.go` (`limitView`) |
| H-3701 (`docs/security/remote-curation.md:512`) | An asker learns of its examination through what the row does not show | Info | `internal/api/v1/remote_downloads_api.go` (`HideOrigin`, `downloadView`) |
| H-4481, H-4482 (`docs/security/remote-curation.md:563`, `:572`) | The starter of a row reads the upstream's words of a failure; a secret the scrub does not know reaches that reader | Low | `internal/api/v1/remote_downloads_api.go:834-859` (`failureView`, `withheldDetail`) |
| H-2483, H-2485 (`docs/security/visibility.md:239`, `:255`) | The path of an unlisted file is its only secret and stands in logs, audit events and webhook deliveries. The queue is not named there (first finding) | Low | `internal/authz/decide.go:451` |
| H-1167 (`docs/security/artifact-signatures.md:294`) | A project Owner's anchor is shown to every reader of the project's repositories | Info | `internal/api/v1/signatures_gate_members.go` (`gateAnchors`) |

Round 1: The severities of this table are my estimate from the heading and the code that meets the gap; the texts of the
gaps were not all read to the end.

Round 2: The severities are my estimate from the heading and the code that meets the gap.

## Checked and found sound

| Defence | Where |
|---|---|
| Every operation of the module's handlers carries a declaration the central step enforces before the handler; 199 handlers mapped to their `x-quader-permission` | `internal/api/v1/authorize.go`, `internal/api/v1/openapi.yaml` |
| Admin-only gating: support bundles, cache flush, deletion resume and trash purge need `role: admin`; storage, scanners, tasks, system state, outbound proxies need `settings:read` or `settings:write`; signature settings, anchors, blocks and the signing identity need `security-settings:write` with a recent sign-in | `openapi.yaml` declarations of the operations of `system_*`, `storage_*`, `outbound_proxies_api.go`, `signatures_api.go`, `signing_api.go` |
| An outbound proxy's password is answered as `{"set": true}` or its reference only; a proxy URL with user info is refused; a stored password is not kept across a change of the proxy's host | `internal/api/v1/outbound_proxies_api.go:32-49`, `internal/outboundproxies/proxies.go:142`, `:185-211` |
| An upstream account's password is rendered through `SecretField.MarshalJSON`, which never writes a value | `internal/api/v1/upstream_repositories_api.go:142-192`, `internal/repository/remote.go:337-344` |
| A storage connection's view holds endpoint, bucket, prefix, the credential's source and key generations, no access key and no key material | `internal/api/v1/storage_connections_api.go:95-154` |
| Signing key answers hold public parts only; an import's buffers are cleared after use | `internal/api/v1/signing_keys.go`, `internal/api/v1/terraform_keys.go`, `internal/api/v1/signing_api.go` |
| A project route reaches only that project's anchors (`ofProject`), the scope of a new anchor is fixed by the route, a patch cannot change scope or project, the store refuses a project anchor's write while the switch is off | `internal/api/v1/signatures_api.go:484-522`, `:563-570`, `:615-667`, `internal/signatures/store/anchors.go:197-205` |
| Package reads decide through the caller's read scope before anything is loaded; hidden and missing answer the same 404; README and advisory markup pass the sanitising renderer | `internal/api/v1/packages_api.go` (`packageScope`), `upstream_readme_api.go`, `vulnerabilities_api.go`, `terraform_docs.go` |
| Embedded icon and licence: PNG or JPEG by magic bytes, UTF-8 text only, `nosniff`, a sandboxing CSP | `internal/api/v1/package_embedded_api.go` |
| Search: every kind is filtered by its list rule before ranking and the cut; admin kinds need their capability; a path glob is compiled with every literal escaped and bounded to 1024 bytes | `internal/api/v1/search_api.go`, `internal/api/v1/search_items_api.go` |
| Remote downloads: read decision first (404 for a hidden repository), starts by `mayStart`, rows of origin `request` hidden from non-managers, addresses and the upstream's words only to who may read them | `internal/api/v1/remote_downloads_api.go` (`downloadSetup`, `rowHidden`, `failureView`) |
| Upstream catalogue: read decision first, only delivered packages for non-managers in mode onlyAllowed, upstream host only to managers and config readers, cursor bounded to 4096 bytes; Composer's cursor never leaves the configured place | `internal/api/v1/upstream_catalogue_api.go`, `internal/formats/composer` (`readSearchCursor`) |
| Upstream connection tests are limited per principal and need `repositories:write-config` or the project's Owner | `internal/api/v1/upstream_api.go` (`mayTestUpstream`) |
| Setup snippets: compiled-in templates with `missingkey=error`, every substitution quoted for its language, the output checked for a token shape, addresses from the configured base URL and never from the Host header, presets named only when the snippet's client may read them | `internal/api/v1/setup_snippets.go`, `setup_upstream.go`, `setup_prefixes.go`, `packages_api.go:1081-1106` |
| Trash: the listing shows an entry only with `deploy` or `manage` on its path; a restore needs `deploy` and `delete` on every path, a removal `delete` or `manage` | `internal/api/v1/trash_api.go`, `internal/files/trash.go` |
| Yank and its clearing decide `deploy` on the named repository before the package is read | `internal/api/v1/yank_api.go`, `internal/api/v1/deprecation_api.go:114` |
| Vulnerability reads pass the report's scope; triage needs the capability and the read scope; CSV cells pass `csvSafe`; anonymous callers get no triage reasons | `internal/api/v1/vulnerabilities_api.go`, `vulnerabilities_views_api.go:90-622`, `audit_api.go:537` |
| Usage CSV export writes names through `csvSafe`; an Owner's explanation answers an unseen subject like an unknown one; an Owner lifts only blocks of its own project; block ids are UUIDs | `internal/api/v1/usage_api.go:226-264`, `:489-513`, `:997-1037`, `internal/limits/store/store.go:668` |
| Status badges decide as the endpoint's anonymous caller in memory, every refusal answers the same picture and caching, no request value reaches the picture, rows are kept only for addresses that name something public, the refusal cache is bounded | `internal/api/v1/status_badges_api.go`, `internal/cache/cache.go:66`, `:138` |
| Signature objects: digest check, anonymous gate, holders seen by the caller, the same 404 for hidden and missing, served as attachment with `nosniff` and a sandboxing CSP | `internal/api/v1/signatures_views.go:740-1060` |
| Signature releases: creating and withdrawing need `vulnerabilities:triage` and the gate's read on the repository, whose 404 text equals the 404 of a missing repository | `internal/api/v1/signatures_gate.go:74-178`, `signatures_gate_releases.go:420-445` |
| Ollama keys: only `ssh-ed25519` is accepted, a key is the caller's own token row, the remote key answers its public half | `internal/api/v1/ollama_keys_api.go`, `ollama_remote_key.go` |
| A Terraform provider's licence URL is stored only with scheme `https` and a host | `internal/formats/terraform/providerdocs/fetch.go:204` |
| The repository quota read runs the anonymous gate before the decision | `internal/api/v1/storage_quota_api.go` (`GetRepositoryStorageQuota`, `readableRepository`) |
| A gate's preview, a release and the release lists decide per stored item with the question the download asks (`Files.ReadsThrough`); a virtual repository's members count only when its own gate admits the caller; a release the caller reads no file of is left out | `internal/api/v1/signatures_gate.go:154-277`, `:472-525`, `signatures_gate_releases.go:236-331` |
| Creating and withdrawing a release need `vulnerabilities:triage` and the read of the repository (404 without it); a block's withdrawals ask the same per named release | `internal/api/v1/signatures_gate.go:409-419`, `signatures_gate_releases.go:409-445` |
| The impact of a change asks the change's own right: the capability, or for an anchor of a project that project's Owner; the released artifacts are listed only in repositories the caller reads | `internal/api/v1/signatures_gate_lists.go:241-263`, `signatures_gate_releases.go:346-404` |
| A version's signatures are read for the repositories the package view holds the version in for the caller; items are looked up through the files service as the caller, a forbidden path counts as absent | `internal/api/v1/signatures_views.go:366-471`, `:476-528`, `:681-718` |
| The upstream address of a stored item is kept without user info and without query values before any view shows it | `internal/items/commit.go:353-366`, `internal/api/v1/signatures_views.go:263-289` |
| The setup facts of a remote give a reader no upstream URL: rpm answers a preset's folder names and key file, Composer and RubyGems one boolean; `root` is held to rpm's folder grammar (16 segments, 1,024 bytes, no quote or brace) and refused for other formats | `internal/api/v1/setup_facts.go:17-43`, `internal/formats/rpm/setup.go:197-221`, `:266-300`, `composer/setup.go:87-97`, `rubygems/setup.go:90-98` |
| A Bastion's address in a setup must equal one of the reported base URLs that the configuration lists; the name is held to `^[a-z][a-z0-9-]{0,19}$` | `internal/api/v1/packages_api.go:1390-1456` |
| The usage cursor is decoded strictly (unknown members refused, sort and direction compared), used only as a place in an in-memory order; `limit` is cut to 200; the project scope is built from the path's project key alone | `internal/api/v1/usage_api.go:696-708`, `:710-768`, `:951-962`, `:1042-1060` |
| An Owner's suggestion of limit subjects needs its own project (403 for none or a foreign one, the same for a missing project); an Owner's explanation checks ownership before the repository is resolved | `internal/api/v1/usage_api.go:577-614`, `:438-482` |
| Merge patch: strict syntax check with a nesting bound before the merge, numbers kept as literals, a patch that is no object refused, unknown members answered with their pointer, immutable members compared | `internal/api/v1/patch.go` |
| Tasks: a task is named from the registry, parameters are decoded strictly into the task's own type and validated, a task without parameters refuses any member; the trigger is audited | `internal/api/v1/tasks_api.go`, `services.go:95-142` |
| System state, log levels, worker slots, proxy offline switch, cache flush, deletion pause, locks, scanners, overview, OCI settings, registry presets: bodies decoded strictly, no secret in an answer, each behind `settings:read`, `settings:write`, `repositories:read-config`, `repositories:write-config` or `role: admin` | `internal/api/v1/system_*.go`, `scanners_api.go`, `overview_api.go`, `oci_settings_api.go`, `registry_presets_api.go` |
| Support bundles: ids are UUIDs of the path type, the download is `no-store` with a quote-free file name, every operation is `role: admin` | `internal/api/v1/system_support_bundles_api.go` |
| Damaged blobs: connection id held to a pattern, digest and cursor parsed to 32 bytes, a recheck is audited; storage settings need `If-Match` | `internal/api/v1/storage_damaged_api.go`, `storage_settings_api.go` |
| The panel of upstream downloads needs `content:metadata-read`; what an upstream wrote and the addresses go only to a manager, the starter or a reader of the configuration, decided per repository | `internal/api/v1/upstream_downloads_api.go` (`panelReaders`) |
| A reindex needs `manage`; its status hides who triggered it and the replica from a caller who is neither the starter nor a holder of `settings:read`; the body must be empty | `internal/api/v1/reindex.go` |
| The npm version read resolves the caller's access first and runs the format's lookup with the caller's subject and index | `internal/api/v1/npm_versions.go` |
| The resolution explanation needs `read` on the virtual repository and hands the caller's subject and index to the engine; the path passes `repository.CleanPath` | `internal/api/v1/resolution_api.go` |
| Item properties: the path passes `CheckItemPath`, reserved keys are refused before the write, the files service decides `annotate`; the instance's sets need the configuration capabilities | `internal/api/v1/properties_api.go:27-136`, `:185-314` |
| A view refresh of a remote's package runs only where the caller may populate on view | `internal/api/v1/packages_refresh.go` |
| Upstream tests: `repositories:write-config` or project Owner of the path's project, a budget per caller (`mayTestUpstream`), an unsaved test runs the write rules of a create (`remoteWriteRules`), `{"set": true}` refused, the optional probe path canonical and at most 1,024 bytes and only for formats without package names | `internal/api/v1/upstream_api.go`, `internal/repository/upstream.go` |
| Delegated remote rules: an Owner names no `secretRef`, proxy mode, client certificate, source network or private addresses; a stored credential is asked for again on any change of the URL or of the hosts it goes to | `internal/repository/delegated.go` |
| A secret reference is `<domain>/<name>` without traversal and bound to the host or one below it | `internal/repository/secret_ref.go` |
| Well-known upstream repositories: address and account writes need a recent sign-in and If-Match, no view holds a secret value | `internal/api/v1/upstream_repositories_api.go` |
| Storage connection views hold endpoint, bucket, prefix, credential source and key ids, never a key or a secret | `internal/api/v1/storage_connections_api.go` |
| Outbound proxies: URL is scheme, host and port only with no user information, the username holds no colon, line break or NUL, a reference is bound to the proxy's host, the password is never read back | `internal/api/v1/outbound_proxies_api.go`, `internal/outboundproxies/proxies.go:131-215` |
| Signature settings, anchors and blocks: instance writes need `security-settings:write`; a project anchor is written only through its project (`ofProject`), inputs bounded | `internal/api/v1/signatures_api.go` (whole file) |
| Signature findings: scope from `malwareScopeOf`, every entry passes `sc.visible` | `internal/api/v1/signatures_findings.go` |
| Covering signatures, receipts, version list, platforms and gate members read only rows the package view already filtered | `internal/api/v1/signatures_covering.go`, `signatures_receipt.go`, `signatures_versionlist.go`, `signatures_gate_platforms.go`, `signatures_gate_members.go`, `signatures_services.go` |
| Gate preview: `repositories:read-config` or project Owner, anchors bounded by `gateset.MaxAnchors`; releases are created and removed by `vulnerabilities:triage` only, after a read decision on the target | `internal/api/v1/signatures_gate.go:1-160`, `:270-548` |
| Impact count: `security-settings:write` or the Owner of the project (`requireImpactRight`), the change bounded | `internal/api/v1/signatures_gate_lists.go:136-285` |
| Signature views: the CI origin shows an allowlist of claims, an upstream URL is scrubbed of user information | `internal/api/v1/signatures_views.go:1-370`, `:525-744` |
| The setup's public key, the search ranking and the upstream signature read (`repositories:read-config` or Owner) | `internal/api/v1/setup_public_key.go`, `search_match.go`, `upstream_signatures.go` |
| Storage history and overview: `settings:read` to read, `settings:write` to acknowledge, the note at most 500 characters, audited in the same transaction | `internal/api/v1/storage_history_api.go`, `storage_overview_api.go` |
| A project's quota is set and removed by `limits:write` only | `internal/api/v1/storage_quota_api.go:64-250` |
| Remote downloads: retry, cancel and a bulk's cancel need manage or the row's starter (`mayActOnRow`); a failure's upstream words go to the starter and to holders of the configuration read only (`failureReader`, `withheldDetail`) | `internal/api/v1/remote_downloads_api.go` |
| The upstream README of a package is decided with a package coordinate (`WikiReadableOn`) | `internal/api/v1/upstream_readme_api.go` |
| A catalogue cursor is base64url of at most 4,096 bytes, opaque to the handler | `internal/api/v1/upstream_catalogue_api.go:775-786` |
| Packages list and filters use the caller's read scope (`ReadScopeOn`); a narrowed grant and an unlisted level read no foreign row | `internal/api/v1/packages_api.go:97-140`, `:241-510` |
| Vulnerability report, triage and advisory read go through the read scope; an advisory nobody of the caller's scope holds answers 404; `detailsHTML` is sanitised | `internal/api/v1/vulnerabilities_api.go:53-250`, `:421-570`, `:632-881`, `vulnerabilities_views_api.go:1-92` |
| `GetMyLimits` decides before it explains | `internal/api/v1/usage_api.go:516-576` |
| Properties and resolution take explicit paths, the files service decides each | `internal/api/v1/properties_api.go:20-80`, `resolution_api.go:60-114` |
| An imported OpenPGP key's Argon2 parameters are bounded (256 MiB, 8 passes, 16 lanes) before the derivation; PBKDF2 of an imported RSA key at most 1,000,000 iterations, one derivation at a time | `internal/openpgp/secret.go:224-285`, `internal/repokeys/rsa.go:39-43` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/signatures/gate` `lost` and the store's `GateImpact`: does `POST /api/v1/signatures/impact` keep `ByRepository` and `ReleasedCount` to the project of a project anchor for that project's Owner (`impact.go` read to line 140) | other module's package |
| Per format: what the `VersionProbe` and catalogue code of the formats other than npm, Go, PyPI and Cargo do with a name the download start did not check (second finding); and whether a stored or upstream-listed name or version can hold quote characters (reach of round 2's snippet finding) | other modules (formats) |
| `internal/authz` `PathsAllowed` for a repository the caller cannot see (last step of round 1's trash finding); `acc.Decide` for a repository that does not exist (`usage_api.go:548-557`) | other module (authorization) |
| Catalogue cursor parsing inside the formats other than Composer (the handler passes 4,096 opaque bytes) | other modules (formats) |
| `internal/signatures/store` `Views`: are a signature's attachments limited to the repositories of the query | other module |
| `conntest_stream.go` stages and the probers' egress policy, `virtual.Resolver.Explain`, the support bundle's redaction (`internal/support`), `internal/sysstate`, `Principals.ByName` | other modules |
| Cost of a 1,024-byte path glob in PostgreSQL (packages and search filters) | not verifiable statically |
| How a PostgreSQL CHECK violation of `remote_download` is answered (500 assumed, second finding) | not verifiable statically |

## Notes

**Round 1.**

- One `grep` over `docs/` for the text "names no repository" printed two matching lines of
  `docs/projektplan/SECURITY_REPORT.md` (lines 648 and 775) before I excluded the file. The file was not opened.
  The signature-filter finding had been derived from the code before that command.
- `subjectDetail` (`internal/api/v1/usage_api.go:1421`) takes an Owner flag it does not use (`_ bool`).
  `GET /api/v1/projects/{projectKey}/usage/subjects/user/<name>` answers an Owner 404 "No user has this name."
  for an unknown name and 200 with the display name for any user of the instance, whether or not it used the
  project. R-LIM-035 hides exactly this for the explanation (`ownerSeesSubject`). It is no finding here because
  an Owner looks up principals for its member list anyway (`lookupProjectPrincipals`), and because the detail
  shows no role, no group and no rule without usage in the project. The same read by a technical token's id
  answers its name, account and level; the ids are not guessable.
- `LiftLimitBlock` and `requireImpactRight` answer 404 for an id nobody has and 403 for one of another project.
  Block ids are UUIDs and anchor ids say nothing by themselves, so this was not written as a finding.
- `gateRepository` answers 422 for a deb or system repository before `requireGateRead`, and `releasable`
  answers 409 `already_released` before it checks that the caller reads an item. Both reach only holders of
  `vulnerabilities:triage` or a configuration right.
- `GET /api/v1/system/maintenance` shows every signed-in caller the name of who switched the mode (`by`).
- Repository signing key operations (create, import, promote, retire) are `action: manage` without a recent
  sign-in and admit CI tokens as every action-form operation does; `docs/security/repository-signing-keys.md`
  states this as the design.
- The operation map was built by reading `internal/api/v1/openapi.yaml` with a script outside the repository
  (`<scratch>/m05work/`); nothing in the repository was changed and
  nothing was built or run.

**Round 2.**

- `GET .../repositories/{repoKey}/property-sets` answers every set with all repositories it is assigned to
  (`internal/api/v1/properties_api.go:146-150`, `:333-348`, declared `action: read`). This is SEC-052 of the earlier
  run, filed under the module of stored content; the code stands as described, and I left it to that module.
- `GetMyLimits` skips the read decision when no decision point is wired (`usage_api.go:552-556`,
  `else if acc != nil`); other handlers answer `errNoDecisionPoint()` there. Not reachable with the server's
  wiring as far as I read; a fail-open default all the same.
- A reader of a file's signatures sees the upstream address the file was fetched from
  (`signatures_views.go:279-280`), while the catalogue shows the upstream host to managers only. The address is
  scrubbed and R-SIG-010 asks for the origin, so it is no finding; the two views differ in who learns the host.
- `PUT /api/v1/system/banner`, `/system/theme`, `/system/time-format`, `/storage/settings` and `/oci/settings`
  carry `x-quader-ci: provisioning`: a CI token of a provisioning mapping that holds `settings:write` may write
  them.
- A project anchor's filter of `GET /api/v1/signatures/releases` takes any anchor id; the answer stays within
  the releases the caller reads.
- The helper script of this round lies outside the repository
  (`<scratch>/m05r2-ops.sh`, it greps `openapi.yaml`); nothing in the
  repository was changed, built or run.

**Round 3.**

- Flaw in code an earlier round called sound: the first finding. Round 1's rows "Remote downloads: read decision
  first" and "Upstream catalogue: read decision first" hold as far as they go; the decision is a repository-level
  coordinate, which the engine answers for a narrowed grant and for the level of an unlisted repository.
- The outbound-proxy password and a change of scheme or port: round 1 called the host rule sound. It is a written
  decision (Q-REPO-572, "a port or scheme change keeps it"), so it stands in the table above, not as a finding here.
  Module 9 round 1 reports it as "Outbound proxy keeps its stored password across a change of scheme or port". The
  repository's rule for the same case (Q-REPO-503) asks for the value on any change of the URL; the two differ.
- `updateAnchor` and `DeleteProjectSignatureAnchor` (`internal/api/v1/signatures_api.go`) answer "No trust anchor
  has this ID." for an id that does not exist and "The project has no trust anchor with this ID." for an anchor of
  the instance or of another project. Ids are sequential numbers, so a project Owner can tell which ids exist.
  Info; round 1 waived a like case, and anchors of the instance are shown to readers anyway (H-1167 for a project's).
- The cursor of the signature findings (`internal/api/v1/signatures_findings.go`) is built from the last row the
  store read, which may be a finding the caller is not shown: it carries that row's time and signature id. Same
  pattern as round 2's finding below, with less in it (no digest); fix it with that finding:
  [SR-095](#sr-095)
- `requireRecentAuth` returns nil for a credential that is no session (`internal/api/v1/tokens_api.go:196-212`), so
  the recent sign-in of the upstream repositories' address and account writes binds sessions only. This is the
  design of R-API-007 and module 2's ground; named here because round 2's recent-sign-in finding builds on it.
- The storage findings (`storage_history_api.go`) show project, repository and path of damaged blobs to every
  holder of `settings:read`. An administrator's capability by design; worth one sentence where the capability is
  described.
- The preview of one version by a caller with the populate right runs the catalogue with `Explicit: true`, which
  the page's table calls "a decider's explicit act". No flaw found in what it returns; the wording and the code
  differ.
- Leads of `docs/projektplan/SECURITY_REPORT.md` for this module: H-282 was met and is in the table; "four of 628
  operations missing from the permission table" was not re-counted in this round (rounds 1 and 2 read the
  declarations of every operation they cite; the ones read here are named in the table above).
