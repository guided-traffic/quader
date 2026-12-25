# Security review · sweep 6: An answer, error or cursor carries fields that reach beyond what the operation's permission covers

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

The access decision is right, but the representation is built by a function written for a wider audience, or reads the whole
installation, so a caller who holds `read` or `manage` on one repository (or is Owner of one project, or anonymous on a public
level) receives data of other repositories, projects or principals. Forms found: an instance-wide object rendered whole in a
repository-scoped list (selectors naming other projects, installation-wide counters, administrators' names); a member that lists
every repository an object is assigned to; principal references (`owners`, `createdBy`, `addedBy`, `lastDownloader`) in answers
open to every reader or to anonymous; a flag computed from all blocks or all items of the installation; a 409/403/422 body or a
plan message that renders the conflicting or refused row the caller could not list; a pagination cursor or sealed position built
from the last row the store read, hidden rows included, and not bound to query, repository or caller. The correct sibling
narrows the representation to the caller: `oneForCaller` and `projectReads` withhold counts, `SuggestLimitSubjects` narrows to
the Owner's project, `rowHidden` hides request rows in lists, the instance-wide property-set list needs
`repositories:read-config` (H-2830), a folder listing seals its position over repository, folder and id.

First seen in: [SR-079](module-03-authorization-core.md#sr-079), [SR-085](module-04-management-api-a-to-m.md#sr-085),
[SR-086](module-04-management-api-a-to-m.md#sr-086), [SR-088](module-04-management-api-a-to-m.md#sr-088),
[SR-095](module-05-management-api-n-to-z.md#sr-095), [SR-129](module-09-outbound-proxy-mirror-virtual.md#sr-129),
[SR-134](module-10-stored-content-and-file-serving.md#sr-134), [SR-135](module-10-stored-content-and-file-serving.md#sr-135),
[SR-136](module-10-stored-content-and-file-serving.md#sr-136), [SR-141](module-10-stored-content-and-file-serving.md#sr-141),
[SR-270](module-05-management-api-n-to-z.md#sr-270), [SR-271](module-05-management-api-n-to-z.md#sr-271),
[SR-280](module-10-stored-content-and-file-serving.md#sr-280).

What the reviewer says it read: From the 630 operations of api/openapi.yaml (195 scoped GET operations) and the 109
representation functions of internal/api/v1 I listed about 60 sibling places and read about 45 of them; the rest (token and
service-account answers, package list counters, vulnerability lists, CI view, catalogue and sync lists, format protocol error
bodies) stand under "Not covered" in the result file.

## Findings

8 Low · 3 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-223](#sr-223) | Low | Confirmed | The description of a file and the origin of its signatures show the upstream address the settings withhold |
| [SR-224](#sr-224) | Low | Confirmed | The signing key list of a repository names who created, promoted and retired each key to every reader |
| [SR-225](#sr-225) | Low | Confirmed | The malware member and the release lists name who released an artifact to every reader and to anonymous |
| [SR-226](#sr-226) | Low | Confirmed | The description of a file and the origin of its signatures name the uploader to every reader |
| [SR-227](#sr-227) | Low | Confirmed | The profiles of the download limits show a project Owner installation-wide use counts and administrators |
| [SR-228](#sr-228) | Low | Confirmed | The limits explanation resolves the path of any CI project for a project Owner |
| [SR-229](#sr-229) | Low | Confirmed | The cursors of the malware finds and of the signature findings carry the position of a hidden entry |
| [SR-230](#sr-230) | Low | Confirmed | The cursors of the trash lists carry the id and time of a deletion the caller is not shown |
| [SR-313](#sr-313) | Info | Confirmed | The owners of a package name who added each owner to every reader |
| [SR-314](#sr-314) | Info | Confirmed | A project's anchor list shows each installation anchor's signature count of the whole installation |
| [SR-315](#sr-315) | Info | Confirmed | The signatures answer names the anchors a repository's gate accepts to every reader |

<a id="sr-223"></a>

### SR-223: The description of a file and the origin of its signatures show the upstream address the settings withhold

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed (declarations, handlers, `DescribeItem`, `signatureOrigin`, the store's `upstreamAddress` and
  the sibling `failureReader` read). Not verified: which stage admits the anonymous caller on a public remote; the
  declarations are `action: read` and `public: true`, which the earlier findings of this class trace to that caller.
- **Fixed:** 2026-12-24, by the change "the address a remote repository fetched a file from is shown only to who may see its
  settings, unless it fetches from a well-known public registry" (package SRL-UPSTREAMADDR-1; R-STOR-016, R-SIG-010, R-SIG-035,
  R-SIG-051, R-BAS-106, Q-CUR-344). A file's description and the origin of its signatures name the address only to who manages
  the file's repository or reads its configuration, and to everybody where the upstream is a preset; the signed receipt names it
  only for a preset. A unit table over six callers and four repositories holds it. Since SRF-ADDRAUDIT-1, landed the same day,
  the question whether to show it records no refusal in the audit log. What stays is H-5042, in three cases: a copied file shows
  the address to the managers and configuration readers of the repository it lies in now, a remote changed from an internal
  upstream to a preset shows the old addresses, and a receipt issued before keeps what it says (SRF-ADDRSTORED-1).
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/edge/links.go:135-141` (`DescribeItem`, `UpstreamURL`),
  `internal/api/v1/items_api.go:86-100` (`GetItem`), `internal/api/v1/signatures_views.go:279-280`
  (`signatureOrigin`, kind `fetched`), `:612` and `:830` (its two callers), `internal/items/commit.go:357`
  (`upstreamAddress`: user info and foreign query values go, scheme, host, port and path stay);
  `api/openapi.yaml:15406` (`getItem`, `action: read`), `:24455` (`getPackageVersionSignatures`, `public: true`),
  `:24556` (`getFileSignatures`, `action: read`)
- **Description:** The owner decided on 2026-12-21 (Q-CUR-325) that there is one rule for an upstream's address:
  a reader who neither manages the repository nor reads its configuration does not see it. The consumer view of
  a repository leaves `remote.url` out (`ConsumerView`, R-REPO-010), a failed download answers `address` null
  with `addressWithheld` (`failureReader`, `remote_downloads_api.go:800`), the cache entries need
  `repositories:read-config` or `manage`. The description of a cached file and the origin of its signatures are
  built without that rule: both answer the stored `upstreamUrl` (scheme, host, port and path of the file at the
  upstream) to every caller the read admits. Each file of a remote repository so names the host the settings
  hide, and the path layout of the upstream.
- **Trigger condition:** any reader of a file a remote repository cached; no credential where the repository's
  level is public and the endpoint admits anonymous callers; every signed-in user on an internal repository.
- **Impact:** the internal host and port of a company's upstream (`artifacts.corp.example:8443`, the example of
  Q-CUR-325) and its path layout reach readers the settings keep them from.
- **Fix recommendation:** decide once per answer what `failureReader` decides (manager of the repository or reader
  of its configuration) and answer `upstreamUrl` null with the preset's name otherwise, in `GetItem` and in
  `signatureOrigin`; keep the address for a well-known public registry (the rule of R-BAS-106's strip).
- **Regression test:** `internal/api/v1`, beside the tests of R-STOR-016: a reader without `manage` and without
  `repositories:read-config` reads `items?path=` of a cached file and the file's signatures; `upstreamUrl` is null
  in both; a holder of `manage` still reads it. One file of bytes, milliseconds.
- **Dependencies:** Q-CUR-325, R-REPO-010, R-STOR-016, R-SIG-035, R-BAS-106;
  [SR-129](module-09-outbound-proxy-mirror-virtual.md#sr-129);
  [SR-226](#sr-226)

<a id="sr-224"></a>

### SR-224: The signing key list of a repository names who created, promoted and retired each key to every reader

- **Severity / CWE:** Low / CWE-359
- **Status:** Confirmed (declaration, `ListSigningKeys`, `signingKeyRep`, `RepoKeysOf` read: no narrowing by the
  caller). Not verified: the anonymous stage on a public repository (as above).
- **Fixed:** 2026-12-24, by the change "who rotated a signing key, who released a blocked file and why are shown only to people
  of the company" (package SRL-ACTORNAMES-1; R-API-089, Q-API-652). Who created, promoted and retired a key is `null` unless the
  caller is internal and at the main installation's own door; the states and times stay for every reader. A unit test holds it
  for an internal and an outside caller.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/v1/signing_keys.go:46-56` (`signingKeyRep`: `CreatedBy`, `PromotedBy`, `RetiredBy`),
  `:87` (`ListSigningKeys`); `internal/meta/postgres/queries/repo_keys.sql:27-40` (`RepoKeysOf`, the names as
  `<kind>:<name>`); `api/openapi.yaml:27747` (`listSigningKeys`, `action: read`)
- **Description:** `GET …/signing-keys` needs `read` on the repository. A reader needs the public keys and their
  states to verify an index. The answer also names, per key, the principal who created it, who made it primary and
  who retired it. These are the holders of `manage` or administrators who run the key rotation. The sibling list
  of a Terraform repository (`terraformKeyRep`, `terraform_keys.go:158`) answers the same key facts without any
  principal.
- **Trigger condition:** any reader of a local or virtual repository of a format with signing keys (Debian, RPM,
  apk, Hex); no credential on a public repository.
- **Impact:** the account names of the people who hold the signing keys of a repository, with the times they
  acted: the targets to pick for phishing or password guessing when the aim is a signed index.
- **Fix recommendation:** answer the three members only to a holder of `manage` on the repository or of
  `repositories:read-config`; null for every other reader.
- **Regression test:** `internal/api/v1`: a reader without `manage` lists the keys of a repository with one
  promoted and one retired key; `createdBy`, `promotedBy` and `retiredBy` are null; a manager reads them.
  Milliseconds.
- **Dependencies:** R-REPO-080, R-API-089;
  [SR-086](module-04-management-api-a-to-m.md#sr-086);
  [SR-141](module-10-stored-content-and-file-serving.md#sr-141)

<a id="sr-225"></a>

### SR-225: The malware member and the release lists name who released an artifact to every reader and to anonymous

- **Severity / CWE:** Low / CWE-359
- **Status:** Confirmed (`DescribeMalware`, `malwareContexts`, the callers and `GetMalwareBlob` read; the same
  function withholds the replica from a caller who is not internal). Not verified: what the UI shows of it.
- **Fixed:** 2026-12-24, by the same change as SR-224 (package SRL-ACTORNAMES-1; R-MAL-021, R-MAL-022, R-MAL-039, R-SIG-070,
  R-SIG-073, R-SIG-074, Q-MAL-179). Who released a file or an artifact, and the written reason, follow the same rule, for the
  malware scan and for a signature gate alike; that a file is released, and when, stays for every reader. Unit tests hold it for
  the member and for each kind of release. An external auditor reads `null` for its own release too, and the audit log keeps the
  name and the reason.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/edge/malware.go:91-102` (`DescribeMalware`: `ReleasedBy` for every caller, beside
  `mc.Replica` at `:113`), `internal/api/v1/malware_member.go:109` (the replica rule), `:161-200`
  (`malwareStatusRep`, `malwareSummaryRep`); callers `items_api.go:107`, `malware_lists.go:124-142`,
  `search_items_api.go:514`; `internal/api/v1/malware_api.go:456-463` (`malwareReleaseRep`: `Reason`,
  `ReleasedBy`), `:486-529` (`GetMalwareBlob`, `public: true`), `:425` (`malwareFindRep`);
  `internal/api/v1/signatures_gate.go:400-404` (`releaseRep`), `signatures_gate_lists.go:146`
- **Description:** A release of an infected or unscannable blob needs `vulnerabilities:triage` and
  `content:metadata-read`; whoever releases is an administrator. The member `malware` of a file's description, of
  a package version's files (a public read), of a folder's page and of a file search names that principal
  (`releasedBy`, `<kind>:<name>`) to every caller. `GET /api/v1/malware/blobs/{sha256}` is public and adds the
  release's free-text `reason`. The lists of a signature gate's releases and refusals name `releasedBy` and
  `reason` to every signed-in reader of the repository. The same code knows the rule it lacks here:
  `scannerInstance` is null for a caller who is not internal (Q-MAL-131), the vulnerability answers drop the
  triage members for an anonymous caller (`findingFor`, Q-VULN-280), and the Bastion's strip sets `releasedBy`
  null (R-BAS-106).
- **Trigger condition:** any reader of a repository that holds a released blob; no credential on a public
  repository.
- **Impact:** the names of the accounts that may override the malware gate, and their written reasons, leave the
  installation: the accounts worth taking over to get a refused file served.
- **Fix recommendation:** in `DescribeMalware` and `malwareReleaseRep` set `ReleasedBy` (and the blob answer's
  `Reason`) only when the subject is internal, as `mc.Replica` is decided; pass the same flag to `releaseRep`.
- **Regression test:** `internal/api/edge`: `DescribeMalware` of a released verdict with a context of an anonymous
  caller has `Released` true and `ReleasedBy` nil. `internal/api/v1`: the public blob answer of an anonymous
  caller holds no `releasedBy` and no `reason`. Microseconds.
- **Dependencies:** Q-MAL-131, Q-VULN-280, R-MAL-021, R-BAS-106 (H-2309 names the member for the Bastion only);
  [SR-141](module-10-stored-content-and-file-serving.md#sr-141);
  [SR-079](module-03-authorization-core.md#sr-079)

<a id="sr-226"></a>

### SR-226: The description of a file and the origin of its signatures name the uploader to every reader

- **Severity / CWE:** Low / CWE-359
- **Status:** Confirmed in code (both representations read, no narrowing by the caller). The members are
  specified (R-STOR-016 shows `created.by`, R-SIG-010 "shows it as origin"); the specification does not say for
  whom, and no page of `docs/security` names the anonymous case of the main installation.
- **Fixed:** 2026-12-25, by the owner's answer of 2026-12-23, "Option b", in two changes. "Who uploaded a file is shown only to
  people of the company, and Quader's signed receipt names only the kind of account" (package SRL-ORIGIN-1; R-SIG-010,
  R-SIG-051, R-STOR-016, Q-SIG-2240 to Q-SIG-2254), and for npm's five places "who published a version of a local npm repository
  is shown only to people of the company" (package SRL-ORIGIN-2; R-NPM-010, Q-NPM-1830 to Q-NPM-1832), which closes the gap
  H-5058. An anonymous visitor, an external user, a job of a public CI and every caller through a Bastion read "Uploaded" and
  the time. A receipt signed before keeps what it says until it is made again (Q-SIG-2248). Unit tests and four integration
  areas hold it.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/edge/links.go:138-139` (`DescribeItem`: `Created.By`, `Modified.By`),
  `internal/api/v1/items_api.go:86-100` (`GetItem`, `action: read`); `internal/api/v1/signatures_views.go:263-288`
  (`signatureOrigin`: `PrincipalKind`, `PrincipalName`, `Ci`), `:293-330` (`originCIRep`: `actor_login`,
  `workflow`, `sha`, `ref`, the repository path of the job); callers `:612` (a version's signatures, `public: true`)
  and `:830` (a file's, `action: read`)
- **Description:** The description of a file names the principal who created it and who changed it last. The
  signatures answer of a version and of a file names who uploaded the first file, and for a CI upload the job's
  claim snapshot (the login of the person who triggered the pipeline, the pipeline's repository path, ref and
  workflow). Both answers go to every caller the read admits. The Bastion's catalogue removes exactly these
  members before it serves anonymous visitors (R-BAS-106: `principalKind`, `principalName`, `ci`, every value
  that is a principal's reference); the main installation's own public reads do not, so the same anonymous
  visitor reads them one door further in.
- **Trigger condition:** any reader of a stored file; no credential on a public repository whose endpoint admits
  anonymous callers.
- **Impact:** account names, service account and CI mapping names, CI repository paths and the logins of the
  people who trigger release pipelines: the map of who publishes what.
- **Fix recommendation:** answer `created.by`, `modified.by` and the origin's principal and `ci` members to an
  internal subject only (`authz.Subject.Internal()`, the rule of Q-MAL-131); an anonymous and an external caller
  get the kind `uploaded` and the time.
- **Regression test:** `internal/api/v1`: an anonymous caller reads the description and the signatures of a file
  of a public repository uploaded with a personal token; no member holds the uploader's name. Milliseconds.
- **Dependencies:** R-STOR-016, R-SIG-010, R-SIG-035, R-BAS-106, Q-BAS-364;
  [SR-141](module-10-stored-content-and-file-serving.md#sr-141);
  [SR-223](#sr-223)

<a id="sr-227"></a>

### SR-227: The profiles of the download limits show a project Owner installation-wide use counts and administrators

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed (declaration, `projectRoleAdmits` without a project, both handlers, `profileRep`,
  `LimitProfileUsage` read).
- **Fixed:** 2026-12-25, by the change "a project's Owner reads in the download limits and the usage only what concerns the own
  project" (package SRL-LIMITVIEW-1; R-LIM-031, Q-LIM-663). `usedBy`, `createdBy` and `updatedBy` of a profile are `null` for a
  caller without `limits:read`. A unit test and a case of the integration area `limits` hold it.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/v1/limits_api.go:149-156` (`profileRep`: `usedBy`, `createdBy`, `updatedBy`), `:172`
  (`ListLimitProfiles`), `:256-286` (`answerProfile`, `GetLimitProfile`);
  `internal/meta/postgres/queries/limits.sql:14-19` (`LimitProfileUsage`, counts over every place);
  `internal/api/v1/authorize.go:623-637` (an Owner of any project is admitted); `api/openapi.yaml:29041`, `:29130`
  (`limits:read` with `projectRole: owner`)
- **Description:** The profiles are instance-wide objects. An Owner of any one project reads them, because its
  rule dialog offers them. The representation is the administrator's: `usedBy.assignments` and
  `usedBy.projectMaximums` count the rules and project maxima of the whole installation that name the profile,
  and `createdBy` and `updatedBy` name the administrators who wrote it. An Owner needs key, name, description
  and figures. The file's own neighbour says the narrow form: `ruleRef` names a profile "without reading the
  profiles" (Q-LIM-53), and the lists of rules are held to the place of the path (`samePlace`).
- **Trigger condition:** an Owner of one project without `limits:read`.
- **Impact:** how many rules and project maxima exist in other projects per profile (and, by repeating the read,
  when another project gets a maximum), and the account names of the administrators of the limits.
- **Fix recommendation:** in `profileRep` leave `usedBy`, `createdBy` and `updatedBy` out (null) unless the caller
  holds `limits:read`; `ListLimitProfiles` and `answerProfile` ask `s.holds` once.
- **Regression test:** `internal/api/v1`, beside the tests of R-LIM-031: an Owner without `limits:read` lists the
  profiles while another project holds a rule of one; `usedBy` and the two names are null; a holder of
  `limits:read` reads them. Milliseconds.
- **Dependencies:** R-LIM-031, R-API-082, Q-LIM-53;
  [SR-088](module-04-management-api-a-to-m.md#sr-088);
  [SR-085](module-04-management-api-a-to-m.md#sr-085)

<a id="sr-228"></a>

### SR-228: The limits explanation resolves the path of any CI project for a project Owner

- **Severity / CWE:** Low / CWE-639
- **Status:** Confirmed (`ExplainLimits`, `ownerSeesSubject`, `subjectOfParam`, `explain`, `subjectRep`,
  `Store.Names` and `LimitCIProjects` read). Not verified: how dense the repository IDs of a given issuer are;
  GitLab's and GitHub's are sequential numbers.
- **Fixed:** 2026-12-25, by the same change as SR-227 (package SRL-LIMITVIEW-1; R-LIM-035, Q-LIM-665). A CI project is explained
  to an Owner only when it used the project's repositories in the last 24 hours, like a user and a technical token; everything
  else is the same `404`. A unit test and a case of the integration area `limits` hold it.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/v1/usage_api.go:438-476` (`ExplainLimits`), `:489-492` (`ownerSeesSubject` returns nil
  for every kind but user and technical token), `:307-316` (`subjectOfParam`, kind `ci`), `:359-378` (`explain`
  collects the subject's names); `internal/api/v1/limits_names.go:52-64` (`ciNames`), `:85-87` (`projectPath`);
  `internal/limits/store/names.go:99-105`; `internal/meta/postgres/queries/limits.sql:207-219` (`LimitCIProjects`,
  no project condition)
- **Description:** An Owner without `limits:read` may explain the limits of a subject at a repository of its
  project. `ownerSeesSubject` bounds a user and a technical token to subjects that used the project in the last
  24 hours, "so the answer says nothing of who exists". A CI subject passes unbounded: `ci/<issuer>:<id>` is
  resolved against the issuances of the whole installation, and the answer's `subject` carries the issuer's name
  and `projectPath`, the path of the CI repository the newest issuance named. `SuggestLimitSubjects` states the
  rule this breaks: an Owner gets only the CI projects that downloaded from its repositories, "since the
  issuances of other projects are not its to read" (Q-LIM-50).
- **Trigger condition:** an Owner of one project; a known issuer name (its own project's CI page lists the
  issuers); repository IDs tried in order.
- **Impact:** the paths of the CI repositories of every project that ever got a CI token (`group/secret-service`),
  and which IDs exist at the issuer.
- **Fix recommendation:** apply `ownerSeesSubject` to the kind `ci` as well (the same `Usage.Places` question), so
  a CI project without usage in the Owner's project answers `ownerUnseenSubject()`.
- **Regression test:** `internal/api/v1`, beside the tests of R-LIM-035: an Owner of project `a` explains
  `ci/<issuer>:<id of a CI repository that only project b's mapping used>`; the answer is the 404 of an unknown
  subject and holds no path. Milliseconds.
- **Dependencies:** R-LIM-034, R-LIM-035, Q-LIM-50;
  [SR-085](module-04-management-api-a-to-m.md#sr-085);
  [SR-093](module-05-management-api-n-to-z.md#sr-093)

<a id="sr-229"></a>

### SR-229: The cursors of the malware finds and of the signature findings carry the position of a hidden entry

- **Severity / CWE:** Low / CWE-201
- **Status:** Confirmed (both pages, the scope and `EncodeCursor` read). Not verified: how common a caller is who
  reads a repository in part; only such a caller meets hidden entries here.
- **Fixed:** 2026-12-25, by the same change as SR-095 (package SRL-CURSOR-1; R-API-010, Q-API-2110). A unit test holds the seal,
  where every list writes its cursor.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/v1/malware_api.go:380-420` (`malwareFindsPage`, the cursor at `:400`: found time and
  the blob's SHA-256), `internal/api/v1/signatures_findings.go:100-131` (the cursor at `:120`: found time and the
  signature's id); `internal/api/edge/list.go:222-225` (`EncodeCursor`: base64url of plain JSON)
- **Description:** Both pages read the entries of the repositories the caller reads in full or in part and then
  drop the entries whose paths the caller may not read. The comment says the choice: "The cursor is the last
  find the store read, whether or not the caller sees one of its items". The cursor is not sealed, so the caller
  decodes it and learns, for a find it is not shown, the time it was found and the SHA-256 of the infected or
  unscannable blob (or the id of the signature with a finding). The folder listing shows the correct form: a
  position that ends on a hidden row is an HMAC over repository, folder and id (`items/cursor.go`).
- **Trigger condition:** a signed-in caller whose read of a repository covers some paths only, paging with
  `limit=1` so that each page ends on the next entry, shown or not.
- **Impact:** digests and times of malware finds under paths closed to the caller; a digest is enough to look the
  content up elsewhere and to ask the installation about it by digest.
- **Fix recommendation:** build the cursor from the last entry the caller is shown and read on (bounded) until the
  page is full, or seal the position as the folder listing does; one helper for these two pages and the two the
  reported finding names.
- **Regression test:** `internal/api/v1`: two finds, the newer under a path the caller may not read; with
  `limit=1` no cursor the caller receives decodes to the hidden find's digest or id. Bytes, milliseconds.
- **Dependencies:** R-MAL-022;
  [SR-095](module-05-management-api-n-to-z.md#sr-095);
  [SR-280](module-10-stored-content-and-file-serving.md#sr-280);
  [SR-230](#sr-230)

<a id="sr-230"></a>

### SR-230: The cursors of the trash lists carry the id and time of a deletion the caller is not shown

- **Severity / CWE:** Low / CWE-201
- **Status:** Confirmed (both service pages and both handlers read). Not verified: whether a restore or a removal
  by `operationId` answers for a hidden deletion as the reported finding shows for entry ids.
- **Fixed:** 2026-12-25, by the same change as SR-095 (package SRL-CURSOR-1; R-API-010, Q-API-2110). A unit test holds the seal,
  where every list writes its cursor.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/files/trash.go:83-125` (`TrashOperations`: `out.Next = &last` at `:118-122`, the last row
  the store read), `:135-175` (`TrashEntries`: `out.Next = in.AfterID` at `:169-171`);
  `internal/api/v1/trash_api.go:84` (the cursor: the deletion's time in microseconds and its UUID), `:199` (the
  entry's id)
- **Description:** A trash list is instance-wide and shows a caller the entries on whose path it holds `deploy`
  or `manage`. A page reads up to eight rounds of `limit+1` rows and skips the hidden ones. When the rounds are
  used up, the next position is the last row read, hidden or not, and the handler writes it into the unsealed
  cursor: for the deletions the UUID of the operation and the microsecond it happened, for the entries the id of
  the entry. With `limit=1` eight rounds are 16 rows, so a caller who sees little reaches a hidden row at once.
- **Trigger condition:** any signed-in caller who lists the trash can with a small `limit` while other
  repositories hold newer deletions.
- **Impact:** that something was deleted elsewhere and when, to the microsecond, and the ids that the trash
  operations by id take (the reported finding names what those answer).
- **Fix recommendation:** seal the position of a page that ends on a hidden row (the listing's
  `hiddenPosition`), or keep the position server-side as a time only for the deletions and a sealed id for the
  entries.
- **Regression test:** `internal/files`: 20 deletions the caller may not see and none it may; a page with
  `Limit: 1` returns a next position that does not equal any hidden row's id. Rows of bytes, milliseconds.
- **Dependencies:** R-STOR-022, R-STOR-023;
  [SR-185](module-16-sql-coordination-deployment-secrets.md#sr-185);
  [SR-185](module-16-sql-coordination-deployment-secrets.md#sr-185);
  [SR-229](#sr-229)

<a id="sr-313"></a>

### SR-313: The owners of a package name who added each owner to every reader

- **Severity / CWE:** Info / CWE-359
- **Status:** Confirmed in code; the answer's shape is the specification's (R-AUTHZ-019 lists `addedBy` under
  "`read` on the coordinate"), so this is a decision to look at again, not a defect of the build.
- **Fixed:** 2026-12-25, by the change "who added an owner to a package name is no longer told to visitors, external users and
  requests through a Bastion" (package SRI-OWNERS-1; R-AUTHZ-019, Q-AUTHZ-1142). The owners themselves stay readable. A unit
  test holds it.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/v1/ownership_api.go:51-58` (`packageOwnerOf`: `AddedBy`), `:61-83`
  (`GetPackageOwners`); `internal/authz/ownership.go:788-815` (`Ownership.Owners`: a `read` decision, no narrowing);
  `api/openapi.yaml:21939` (`getPackageOwners`, `action: read`)
- **Description:** The owners of a name are shown to every reader by design (a package's page names them). Each
  entry also names the principal who added the owner: a holder of `manage`, of `content:bypass` or another owner.
  It is the member the reported finding on the claims of a repository asks to narrow, in the sibling answer.
- **Trigger condition:** any reader of a package of a repository that checks ownership; anonymous on a public
  repository.
- **Impact:** names of the managers of a repository, beyond its owners.
- **Fix recommendation:** answer `addedBy` to a caller who may change the owners (an owner, `manage`,
  `content:bypass`) or holds `policies:read`; null for every other reader. Change R-AUTHZ-019 with it.
- **Regression test:** `internal/api/v1`: a reader who is no owner reads the owners of a pre-assigned name;
  `addedBy` is null. Milliseconds.
- **Dependencies:** R-AUTHZ-019, R-API-048;
  [SR-086](module-04-management-api-a-to-m.md#sr-086)

<a id="sr-314"></a>

### SR-314: A project's anchor list shows each installation anchor's signature count of the whole installation

- **Severity / CWE:** Info / CWE-200
- **Status:** Confirmed (handler, `signatureAnchorRep`, the statement `SignatureAnchors` read).
- **Fixed:** 2026-12-25, by the change "a project's page no longer shows how many signatures of the whole installation a trust
  anchor knows, and the trust anchors a repository accepts are shown only to who may see its settings" (package SRI-SIGVIEW-1;
  R-SIG-021, R-SIG-037, Q-SIG-2080): the count is `null` in a project's list, and the project's page has no such column for the
  installation's anchors. Unit tests hold it.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/v1/signatures_api.go:155-169` (`signatureAnchorRep`: `Signatures` is set before the
  `withMaterial` cut), `:603-608` (`ListProjectSignatureAnchors`, the installation's anchors);
  `internal/meta/postgres/queries/signature_trust.sql:46-55` (the count over `signature_trust` rows of the
  installation's scope); `api/openapi.yaml:24944` (`settings:read` with `projectRole: reader`)
- **Description:** Every member of a project reads its anchors and, "without their material, note and creator",
  the installation's anchors that judge in the project too. The reduced form still carries `signatures`: the
  number of signatures the anchor knows in the installation's scope, counted over every repository of every
  project. A project's own anchors count in the project's scope; the installation's do not narrow.
- **Trigger condition:** a member (Reader) of any project.
- **Impact:** how many artifacts of the whole installation each trust anchor signs, and its change over time: a
  small signal of other projects' activity. No name, no artifact.
- **Fix recommendation:** in `signatureAnchorRep` set `Signatures` only with `withMaterial`, or count an
  installation anchor's signatures over the project's repositories for this list.
- **Regression test:** `internal/api/v1`: a signature under an installation anchor in project `b`; a Reader of
  project `a` lists `a`'s anchors; the installation entry's `signatures` is 0 or absent. Milliseconds.
- **Dependencies:** R-SIG-021, R-SIG-037;
  [SR-088](module-04-management-api-a-to-m.md#sr-088)

<a id="sr-315"></a>

### SR-315: The signatures answer names the anchors a repository's gate accepts to every reader

- **Severity / CWE:** Info / CWE-200
- **Status:** Confirmed in code; two decisions of the specification disagree (R-SIG-073 puts `anchors` into the
  answer, Q-SIG-228 says "the anchors stay the writer's"), so which one holds is the owner's to say.
- **Fixed:** 2026-12-25, by the same change as SR-314 (package SRI-SIGVIEW-1; R-SIG-073, R-SIG-074, Q-SIG-2080). Who manages the
  repository or reads its configuration is told the accepted anchors; every other reader gets `null`, a Bastion included, and
  the gate's decision with its reason as before. Unit tests and a request of the integration area `signatures` hold it.
- **Module:** Sweep: An answer, error or cursor carries fields that reach beyond what the operation's permission covers
- **Location:** `internal/api/v1/signatures_gate_members.go:119-152` (`gateViewRep`), `:158-190` (`gateAnchors`:
  `Ref`, `Title`, `Kind`, `Scope` of each configured anchor); callers `signatures_views.go:827` (a file's
  signatures, `action: read`) and the version's entry (`public: true`); `internal/repository/document.go:244-246`
  (the consumer view: the gate "without the anchors it accepts")
- **Description:** `signatures.anchors` is part of a repository's configuration. The consumer view of a reader
  who may not read the configuration carries only `signatureGate`, and the client setup names the anchors'
  titles only to a reader of the full document (Q-SIG-228). The member `gate` of the signatures answer of a
  file or a version renders the same list with each anchor's reference, title and kind to every caller,
  anonymous on a public repository included. The Bastion's strip removes an anchor's `title` unless its scope
  is `shipped` (R-BAS-106).
- **Trigger condition:** any reader of a file of a repository whose gate names anchors.
- **Impact:** the keys and titles of the installation's and the project's internal trust anchors
  (`configuration/gitlab-ci-signing`), which tell an outsider which signer to imitate or compromise.
- **Fix recommendation:** fill `gate.anchors` only for a caller who reads the configuration or holds `manage`;
  every other caller gets the decision, the reason and `passedBy`.
- **Regression test:** `internal/api/v1`: a reader without `repositories:read-config` reads the signatures of a
  file of a gated repository; `gate.anchors` is empty, `gate.decision` stays. Milliseconds.
- **Dependencies:** R-SIG-073, R-SIG-074, Q-SIG-228, R-REPO-010, R-BAS-106; `none` of the reported instances

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-2309 (`docs/security/bastion.md`) | The strip knows `releasedBy`, a signature's `origin` and `upstreamUrl` as members that name an internal identity; it covers the Bastion's documents only, the main installation's own public reads are the findings above | Low | `internal/api/edge/malware.go:102`, `internal/api/v1/signatures_views.go:263` |
| Q-REPO-232 (`docs/spec/repositories-and-proxy.md`) | A restricted Owner's refused move names the global policies whose key selector names the repository | Info | `internal/project/move.go:256-266`, `:287-299` |
| R-OPS-024 (`api/openapi.yaml:426`) | The maintenance mode names who switched it on to every authenticated caller, by the operation's own description | Info | `internal/api/v1/system_state_api.go:40-53` |
| R-SIG-037 (`api/openapi.yaml:24947`) | The installation's anchors are shown to a project's members without material, note and creator (the finding above is the counter that stayed) | Info | `internal/api/v1/signatures_api.go:603-608` |

## Checked and found sound

| Defence | Where |
|---|---|
| A project's Bastion list is a narrow form (name, disabled, web interface, listed addresses), never `toBastion` | `internal/api/v1/bastion_projects_api.go:80-96` |
| A registration is rendered whole only for `endpoints:read`; `toBastionLimits` drops tokens, contacts, switches | `internal/api/v1/bastion_registrations_api.go:49-136` |
| A repository's read answers the consumer view unless the caller reads the configuration; no `remote`, no members, no notes | `internal/api/v1/repositories_api.go:1101-1180`, `internal/repository/document.go:228-285` |
| A Terraform repository's key list carries no principal | `internal/api/v1/terraform_keys.go:158-172` |
| The key of an Ollama remote answers its public half, fingerprint and time | `internal/api/v1/ollama_remote_key.go` |
| A repository's cleanup routes reach only rules of that repository (`CleanupRuleGet` by `repo_id`); runs, marks and exceptions are read by that rule's id | `internal/api/v1/cleanup_api.go:302-314`, `:650-698`, `internal/meta/postgres/queries/cleanup.sql:20-24` |
| A cleanup run is read by a manager of its repository only when its scope is the repository; every other run needs the role admin | `internal/api/v1/cleanup_api.go:830-856` |
| Delivery rules with notes and creator go to `manage` or `repositories:read-config` only | `internal/api/v1/delivery_rules_api.go:55-71` |
| A download row's starter is named to managers and to that person; a failure's addresses follow the consumer view | `internal/api/v1/remote_downloads_api.go:773-803`, `upstream_downloads_api.go:63-84` |
| Jobs: a caller without `settings:read` lists and reads only the jobs it started | `internal/api/v1/jobs_api.go:124-131`, `:234-250` |
| Project members are the project's own; the principal lookup offers instance service accounts only to `identities:read` | `internal/api/v1/projects_api.go:653-741` |
| Limit rules are listed by the place of the path; blocks need the Owner's own place; the explanation bounds users and technical tokens (not CI, see the finding) | `internal/api/v1/limits_api.go:622-656`, `usage_api.go:179-196`, `:489-507` |
| Subject suggestions narrow tokens and CI projects to the Owner's project | `internal/api/v1/usage_api.go:577-640` |
| A project's storage quota is read by members and `projects:read`; `quotaRep` holds figures only | `internal/api/v1/storage_quota_api.go:44-80` |
| Project CI: mappings by the project's tier, issuers as choices without keys or secrets | `internal/api/v1/ci_project_api.go:76-128` |
| Dependents of a version are read inside the caller's package scope, with withheld versions removed | `internal/api/v1/dependents_api.go:42-55`, `internal/packages/view/dependents.go:99-145` |
| A malware blob and a signature object answer 404 unless the caller sees a holder's path | `internal/api/v1/malware_api.go:496-513`, `signatures_views.go:840-870` |
| A folder page's rows carry no principal and no upstream address | `internal/items/children.go:38-57` |
| Revocation by value answers a token's owner to an administrator only | `internal/api/v1/tokens_api.go:823-871` |
| Roles are the fixed set; the trash settings, the download-link switch and the version answer hold no principal | `internal/api/v1/authz_api.go:464-474`, `trash_api.go:343-354`, `download_links_api.go:65-79` |
| Repository defaults answer a document without key and the preset choices | `internal/api/v1/repository_defaults_api.go` |
| The receipt attestation is decided as the item's read and served as an attachment | `internal/api/v1/attestation_api.go` |
| No statement other than the reported cleanup ones asks "does another item hold this blob" | `internal/meta/postgres/queries/*.sql` (grep for `blob_sha256` self joins) |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| Token answers (`toOwner`, `toScope`, `toTechnicalToken`), service accounts of a project or repository for an Owner | time; module 2 holds the read rules |
| Package list, package and version answers beyond `versionOf` (download counts, `repositories`, `marks`, `metadata` with a format's publisher such as npm's `_npmUser`) | time; `internal/packages/view/service.go` not traced |
| Vulnerability lists, summary, trend and export for a caller with a partial read; the finding detail's `statusChangedBy` for signed-in readers | time |
| `GET /authz/effective`, `GET /authz/me`, `listOwnedPackages`, the permission explanation | other module (3) lists them sound; not re-read |
| Search suggestions and the documentation search | modules 5 and 16 |
| Usage lists and exports of a project (`usageRows`, `usagePage`), `budgetRep` | partly read; module 5 holds two findings there |
| Remote download bulks, syncs, the upstream catalogue and README answers beyond `starter` and `failureReader` | time |
| Mirror state and failures, cache entries, file links, delivery requests (`rowHidden`) | other modules list them sound; not re-read |
| CI view (`ci_view_api.go`), delegations, issuances of a project, snippets | time |
| `getUpstreamSignatures`, `previewRepositorySignatureGate`, `getDeliveryRulesSummary`, `getIndexState`, `getRepositoryReindex`, client setup, guides, status badges | time |
| SCIM reads | other module |
| Error bodies of the format protocols (`internal/formats/*`) and of `internal/items`, `internal/files` beyond the grep's list | time; only the management API's conflicts were read |
| Whether the UI renders the members the findings name | not verifiable statically here |
| The anonymous stage itself (which endpoints admit a caller without a credential) | other module (1, 3); taken from the declarations |

## Notes

- Method: the operation index of `api/openapi.yaml` was read by a script (630 operations); 195 GET operations are
  decided by something narrower than an instance permission (`authenticated`, `public`, an action, a project
  role). Those and the 109 representation functions of `internal/api/v1` were the list; about 60 places came
  out of it, about 45 were read.
- One rule would close six of the findings: a representation takes the caller's standing (anonymous, external,
  internal, manager, configuration reader) as an argument, as `toRep(st, notes, …)`, `signatureAnchorRep(a,
  withMaterial)` and `MalwareContext.Replica` already do, and no `*Rep` function sets a principal's reference, an
  upstream address or an installation-wide count without it. A census test over the generated types could hold
  the member names `*By`, `upstreamUrl`, `usedBy`, `signatures` to that rule.
- `listAnsibleImportTasks` (`action: read`) answers `createdBy` of each import task
  (`internal/api/v1/ansible_tasks.go:34-42`): the principal's id, not a name; the store's comment says the Galaxy
  document does not show the column. Same fix as the uploader finding; too small for a finding of its own.
- `GetNpmVersion` answers `publishedBy` to every reader (`internal/api/v1/npm_versions.go:35`); the npm protocol
  serves the same name in the packument, so it is the ecosystem's, not an extra of the management API.
- The trash lists name `trashedBy` to callers with `deploy` or `manage` on the path, the file links `createdBy`
  and `revokedBy` to callers with `deploy`: both inside the circle that acts on them.
- `LiftLimitBlock` answers 404 for an unknown block id and 403 for a block of another project
  (`internal/api/v1/usage_api.go:232-246`); the id is a UUID, so nothing is enumerable.
