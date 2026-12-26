# Security review · sweep 1: A read or serve gate is applied on the main route and missing on a sibling path to the same bytes or names

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

Quader has several gates that stand behind the plain `read` decision: an endpoint's exposure rules (for OCI the digest rule
`hiddenDigest`), a remote's delivery rules (`rulesRefusal`, `memberUndelivered`, `Undelivered`), the examination's withheld set
(`hidesFor`, `examinedOf`/`withhold`), global claims with `remote_refusal` (`RemoteRefused`, `KeepsAway`), the format's
`ServeCheck`, and the malware, vulnerability and signature gates (`gatesDownload`, asked only for routes of kind `Download`).
Each is correctly asked on the format's own download route. The mistake: a second road to the same content or the same name does
not ask it. Roads found so far: the raw `/files/` view, copy/move/promote, blob mount and virtual link, a catch-all route
declared `Metadata` that passes upstream bytes, the search suggestions, a forwarded upstream search, the shadowing probe of a
first publish, the download queue and upstream catalogue, the access explanation, and a filter that passes a line it cannot
parse. The correct sibling asks the same gate with the same coordinate (endpoint, version, digest, name) before it serves,
lists, links or sends the name upstream; e.g. the OCI registry routes call `hiddenDigest` after `Authorize`, deploy-by-checksum
asks `servable`, the NuGet search has `mayForward`, the package list uses `examinedOf`/`withhold`. The sweep is a matrix: every
gate against every road, for every format.

First seen in: [SR-009](module-05-management-api-n-to-z.md#sr-009), [SR-013](module-06-registry-formats-and-uploads.md#sr-013),
[SR-030](module-10-stored-content-and-file-serving.md#sr-030), [SR-037](module-14-scanners-processes-format-host.md#sr-037),
[SR-073](module-03-authorization-core.md#sr-073), [SR-074](module-03-authorization-core.md#sr-074),
[SR-099](module-06-registry-formats-and-uploads.md#sr-099), [SR-106](module-07-language-formats.md#sr-106),
[SR-110](module-07-language-formats.md#sr-110), [SR-131](module-09-outbound-proxy-mirror-virtual.md#sr-131),
[SR-139](module-10-stored-content-and-file-serving.md#sr-139), [SR-172](module-14-scanners-processes-format-host.md#sr-172),
[SR-281](module-10-stored-content-and-file-serving.md#sr-281), [SR-304](module-18-formats-added-later.md#sr-304).

What the reviewer says it read: About 60 sibling places were listed (the generic file layer's roads, the forwarded queries of
eight formats, the virtual walk, the remote fetch sites grouped by handler, and the list surfaces of the examination's withheld
set) and about 40 of them were read; the rest, chiefly some 110 of the roughly 150 single Remote() fetch call sites and the OCI
exposure matrix beyond the remote handlers, stands under Not covered.

## Findings

5 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-206](#sr-206) | Low | Confirmed | A remote's cached copy of a name a global claim covers is served through /files/ and a generic virtual repository |
| [SR-207](#sr-207) | Low | Confirmed | A Conan recipe search of a remote addressed directly is passed to the upstream without the search guard |
| [SR-208](#sr-208) | Low | Confirmed | A VS Code extension search of a remote addressed directly is passed to the upstream without the search guard |
| [SR-209](#sr-209) | Low | Confirmed | A Go remote addressed directly asks its upstream for a branch's .info and a checksum lookup before its rules |
| [SR-210](#sr-210) | Low | Confirmed | The malware finds list names a file a request's examination stored to a reader who does not decide |
| [SR-309](#sr-309) | Info | Confirmed | The resolution explanation and a generic virtual's checksum read tell what a request's examination stored |

<a id="sr-206"></a>

### SR-206: A remote's cached copy of a name a global claim covers is served through /files/ and a generic virtual repository

- **Severity / CWE:** Low / CWE-863
- **Status:** Confirmed (read: `Host.Authorize` with the refusal, `files.Stat` and its neighbours without it, the
  virtual plan and cache tier without it, the explanation that asks it; the wiring of `/files/` for a remote of a
  name-based format was read in `internal/api/rawfiles/handler.go` and `internal/api/dispatch/files_read.go`. Not
  run.)
- **Fixed:** 2026-12-23, with SR-013, by the change "the raw files and the file browser hide what an endpoint's rules or a
  global name claim hide from a package client" (package SRF-FILES-1): files a remote stored of a name a local repository claims
  for the whole format are no longer served, listed or found by a search, nor through a generic virtual repository; who manages
  the remote still sees them in the file browser, so that they can be deleted. What stays: the package screens still list such a
  package to every reader (`internal/packages/view`; the plan's follow-up SRF-CLAIMVIEW-1, landed on 2026-12-26), and a manager is not told why a
  listed file answers 404 (SRF-FILEWHY-1).
- **Module:** Sweep: A read or serve gate is applied on the main route and missing on a sibling path to the same
  bytes or names
- **Location:**
  - the gate on the main route: `internal/formathost/host.go:356` (`Authorize`), `internal/formathost/host.go:420`
    (`rules`), `internal/formathost/ingest.go:392` (`routedMembers`), `internal/repository/routing.go:402`
    (`RemoteRefused`)
  - missing on the generic layer: `internal/files/download.go:49` (`Stat`), `internal/files/children.go`
    (`ItemInfo`, `Children`, `visibleRows`), `internal/files/search.go` (`Search`), `internal/files/sidecars.go:45`
    (`sidecarRead`), `internal/files/deploy_checksum.go:164` (`servable`), reached from
    `internal/api/rawfiles/handler.go:389` (`get`)
  - missing on the virtual walk of a generic virtual: `internal/virtual/engine.go:172` (`plan`, `Router.Route`
    only), `internal/repository/routing.go:328` (`routeAnyFormat`), `internal/virtual/artifact.go:206`
    (`cacheTier`), `internal/formathost/virtual.go:441` (`RemoteCached`)
  - the place that knows better: `internal/virtual/explain.go:169` (`decide` asks `Router.RemoteRefused`)
- **Description:** R-REPO-023 "Remote refusal" says that a remote, also when addressed directly, answers 404 for a
  name a `global` claim covers and does not serve its cached copies. `Host.Authorize` does that for every route of
  the format's protocol. The generic file layer does not: `grep RemoteRefused internal/files internal/api/rawfiles`
  is empty. `files.Stat` runs the decision point, the patterns (`admits`), the examination's withheld set
  (`hidesFor`), the format's `ServeCheck` and the download gates (`serveOf`), and then serves the stored item of a
  remote repository of a name-based format (npm, PyPI, NuGet, ...) by its path. The listing, the search, the
  sidecars and the checksum deploy's `servable` read the same items the same way. The second road is a generic
  virtual repository with members of any format (`AnyFormatMembers`): `routeAnyFormat` states that no claim acts in
  it and that "a member's global claims hold at the member itself (RemoteRefused)", but the walk never asks
  `RemoteRefused` for the member; `cacheTier` serves the stored file of a `StoredOnly` remote member. Q-REPO-543,
  Q-GENERIC-33 and the boundary written in H-3232 ("a `global` claim acts at the remote itself and holds") promise
  the opposite. `Resolver.Explain` asks the refusal and reports `refused-claimed` for the same member the walk
  serves from, so the explanation and the behaviour disagree.
- **Trigger condition:** `proxy.claims.remote_refusal` on, a `global` claim on a name, a remote of a name-based
  format that cached a file of that name before the claim (or through a road that does not ask it), and a caller
  with `read` on that remote, or on a generic virtual repository that has it as a member, on an endpoint that
  exposes the files view.
- **Impact:** The public package of a claimed name, the bytes a claim exists to keep away from the organisation's
  builds (dependency confusion), stays listed and downloadable by path. Clients of the format's own protocol are
  refused, so the reach is limited to a download by path and to tooling that reads `/files/`; hence Low.
- **Fix recommendation:** One helper in `internal/files` beside `hidesFor`, asked wherever `hidesFor` is asked
  (`Stat`, `visibleRows`, `Search`, `sidecarRead`, `servable`, `Hold`):
  `if repo.Class == repository.Remote && class.Package != "" { refused, err := s.router.RemoteRefused(ctx, repo,
  class.Package, via) }` and answer not found. In the virtual plan, drop a remote member whose classified name
  `RemoteRefused` covers, as `routedMembers` does (`internal/formathost/ingest.go:392`), also in `routeAnyFormat`'s
  road, where the member's own format classifies the path.
- **Regression test:** `internal/files`: in-process service with a fake router whose `RemoteRefused` answers true
  for one name; a remote npm repository holding a 10-byte item of that name; `Stat`, `Children` and `Search` must
  answer not found / not list it. `internal/virtual`: a files-protocol virtual with one `StoredOnly` remote member
  and the same fake; `Artifact` must not reach `RemoteCached`, and `Explain` and `Artifact` must agree.
  Milliseconds, bytes.
- **Dependencies:** [SR-013](module-06-registry-formats-and-uploads.md#sr-013) (the same layer skips another gate; one helper
  per gate in `files.Stat` fixes both),
  [SR-030](module-10-stored-content-and-file-serving.md#sr-030),
  [SR-074](module-03-authorization-core.md#sr-074); R-REPO-023,
  Q-REPO-543, Q-GENERIC-33, H-3232.

<a id="sr-207"></a>

### SR-207: A Conan recipe search of a remote addressed directly is passed to the upstream without the search guard

- **Severity / CWE:** Low / CWE-201
- **Status:** Confirmed (read: the route to `handleSearch`, `readAccess`, `searchUpstream`, `askUpstream`,
  `remote.Query` in `internal/formathost/query.go`, and the guarded sibling for a virtual member. Not run.)
- **Fixed:** 2026-12-25, by the same change as SR-110 (package SRL-SEARCHGUARD-1; R-CONAN-019, Q-CUR-1350): a version range is
  judged by the recipe's exact name, a pattern by each name it spells, and what is kept here is answered from the held
  references, marked partial. Unit tests hold it.
- **Module:** Sweep: A read or serve gate is applied on the main route and missing on a sibling path to the same
  bytes or names
- **Location:** `internal/formats/conan/search.go:41` (`handleSearch`, case `formats.Remote`),
  `internal/formats/conan/query.go:24` (`searchUpstream`), `internal/formats/conan/query.go:61` (`askUpstream`),
  `internal/formathost/query.go:22` (`Query`: no claims, no delivery rules, no guard); the correct sibling:
  `internal/formats/conan/virtual_read.go:188` (`searchMember` asks `Resolver().KeepsAway`)
- **Description:** R-CUR-002 "search guard" keeps a name that is protected, claimed, blocked or excluded from being
  sent to an upstream in a search. `remote.Query` applies none of it by design; each format must ask. Conan asks it
  only for a remote reached as a member of a virtual repository (`searchMember`, with `oneName(p)`). The same
  remote addressed directly runs `readAccess` (the decision and the read scope, no guard) and hands the caller's
  pattern to `askUpstream`, which sends it as the upstream's `q`. A Conan client resolves a version range with
  `q=<name>/*`, so the exact name of a recipe is the common case, not the exception.
- **Trigger condition:** Any caller with `read` on a Conan remote (anonymous on a public one) that searches, or
  whose client resolves a range of, a name a `global` claim covers or the remote's rules block or exclude.
- **Impact:** The internal name leaves the installation towards the public upstream (the leak the guard exists
  for), and the upstream's answer for it is taken in before the result filter. No bytes are served; Low.
- **Fix recommendation:** In `handleSearch` for `formats.Remote`, before `searchUpstream`:
  `if name := oneName(p); name != "" { if away, err := rq.Host.Resolver().KeepsAway(ctx, rq, rq.RepoRef(), name);
  err != nil || away { answer the local, filtered result only } }`. Better: move the guard into `remote.Query`,
  keyed by `Query.Package`, so no format can forget it.
- **Regression test:** `internal/formats/conan`: the format kit's fake host with `KeepsAway` true for one name and
  a counting `Query`; a search for `<name>/*` on a remote must not call `Query`. Milliseconds.
- **Dependencies:** [SR-110](module-07-language-formats.md#sr-110) (same flaw, same central fix in `remote.Query`),
  [SR-131](module-09-outbound-proxy-mirror-virtual.md#sr-131); R-CUR-002.

<a id="sr-208"></a>

### SR-208: A VS Code extension search of a remote addressed directly is passed to the upstream without the search guard

- **Severity / CWE:** Low / CWE-201
- **Status:** Confirmed (read: both search handlers of a directly addressed remote, `remote.Query`, and the guarded
  sibling of a virtual member. Not run.)
- **Fixed:** 2026-12-25, by the same change as SR-110 (package SRL-SEARCHGUARD-1; R-VSX-010, R-VSX-012, R-VSX-031, Q-VSX-1690):
  both searches ask the guard for each word, and a search kept here is an empty page. Unit tests hold it.
- **Module:** Sweep: A read or serve gate is applied on the main route and missing on a sibling path to the same
  bytes or names
- **Location:** `internal/formats/vsx/restsearch.go:51` (`handleSearch`), `internal/formats/vsx/gallery.go:220`
  (`search`, called from `:97`); the correct sibling: `internal/formats/vsx/virtualsearch.go:160` (`remoteHits`
  asks `Resolver().KeepsAway` for the text and again per returned id)
- **Description:** The two search roads of a VS Code extension remote (the REST search and the gallery query) send
  the caller's text to the upstream with `Remote().Query` and ask no guard. `grep KeepsAway internal/formats/vsx`
  finds the guard only in `virtualsearch.go`. A search text that is the id `<publisher>.<name>` of an extension a
  `global` claim covers, or that the remote's rules block, is therefore sent upstream when the remote is addressed
  directly and withheld when the same remote is a member of a virtual repository.
- **Trigger condition:** Any caller with `read` on a VS Code extension remote; the editor sends the exact id when
  it looks an extension up (the gallery filter by name).
- **Impact:** As for Conan: a guarded name is disclosed to the upstream; no bytes served. Low.
- **Fix recommendation:** Ask `rq.Host.Resolver().KeepsAway(ctx, rq, rq.RepoRef(), text)` before both `Query`
  calls and filter the returned ids as `remoteHits` does, or guard centrally in `remote.Query`.
- **Regression test:** `internal/formats/vsx`: fake host, `KeepsAway` true for one id, counting `Query`; the REST
  search and the gallery query for that id on a remote must not call `Query`. Milliseconds.
- **Dependencies:** [SR-110](module-07-language-formats.md#sr-110), [SR-207](#sr-207); R-CUR-002. H-4440
  (`docs/spec/formats/vsx.md`) is about the search's availability, not this.

<a id="sr-209"></a>

### SR-209: A Go remote addressed directly asks its upstream for a branch's .info and a checksum lookup before its rules

- **Severity / CWE:** Low / CWE-863
- **Status:** Confirmed for the order of the calls (read: `handleRemoteInfo`, `remoteQueryInfo`, `handleSumDB`,
  `remote.Query`, `remote.request` and the guarded virtual sibling). Suspicion for the weight: R-CUR-003 also says
  "a pass-through query (a search) is not refused; its results are filtered", and it was not verified whether the
  owner counts a `.info` of a branch and a checksum lookup as such a query.
- **Fixed:** 2026-12-25, by the same change as SR-110 (package SRL-SEARCHGUARD-1; R-GO-011, R-GO-014, Q-GO-1770): a branch's
  `.info` and a checksum lookup of what the rules refuse answer their `403` with the reason before anything is sent. A unit test
  holds it. By the package's decision both count as queries the rules decide, which the finding had left open.
- **Module:** Sweep: A read or serve gate is applied on the main route and missing on a sibling path to the same
  bytes or names
- **Location:** `internal/formats/go/handlers_remote.go:92` (`handleRemoteInfo`),
  `internal/formats/go/handlers_remote.go:119` (`remoteQueryInfo`: `Remote().Query` before
  `formats.Undelivered`), `internal/formats/go/relay.go:105` (`handleSumDB`: `private`, `Authorize`, then
  `Remote().Query`); correct siblings: `internal/formathost/remote.go:348` (`request` sets `Undelivered` before
  the upstream for `Metadata` and `Artifact`), `internal/formats/go/relay.go:258` (`virtualPrivate` asks
  `KeepsAway` for a relaying member)
- **Description:** R-CUR-003: "a remote never asks its upstream for a name that its rules do not deliver, on a
  client's request"; kit check 23 names a query too. For a canonical version the `.info` goes through
  `Remote().Metadata`, where `remote.request` refuses a rule-blocked module before any upstream request. For a
  non-canonical version (a branch, a commit, `latest` forms) `remoteQueryInfo` first asks the upstream through
  `Remote().Query` and only then asks `formats.Undelivered` for the resolved version. `handleSumDB` relays a
  `lookup/<module>@<version>` of a directly addressed remote after `Authorize` alone, which covers `global` claims
  and the exclude patterns but not the remote's delivery rules (a `block` rule, mode `onlyAllowed`); the virtual
  road asks `KeepsAway`, which covers them.
- **Trigger condition:** A caller with `read` on a Go remote whose rules block a module (or that runs in mode
  `onlyAllowed`), asking `<module>/@v/<branch>.info` or `sumdb/<host>/lookup/<module>@<version>`.
- **Impact:** The module path and version a rule keeps from the upstream are sent to the proxy upstream and to the
  checksum database; the answer of the checksum lookup is relayed to the caller. No module bytes. Low.
- **Fix recommendation:** In `remoteQueryInfo`, ask `formats.Undelivered(rq, module, "", rules.KindDocument)` (the
  package-level rule) before the query and keep the versioned check after it; in `handleSumDB`, ask
  `rq.Host.Resolver().KeepsAway(ctx, rq, rq.RepoRef(), module)` as `virtualPrivate` does and answer as for a
  private module.
- **Regression test:** `internal/formats/go`: fake host with a block rule on one module and a counting `Query`;
  `GET <module>/@v/main.info` and the sumdb lookup on a remote must not call `Query`. Milliseconds.
- **Dependencies:** [SR-131](module-09-outbound-proxy-mirror-virtual.md#sr-131), [SR-110](module-07-language-formats.md#sr-110);
  R-CUR-003 (kit check 23).

<a id="sr-210"></a>

### SR-210: The malware finds list names a file a request's examination stored to a reader who does not decide

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed for the malware finds list (read: `ListMalwareFinds`, `malwareFindsPage`,
  `malwareScopeOf`, `visible`, `partPaths`, `Store.Items`, the SQL `MalwareBlobItems` and `MalwareFindRepositories`;
  none reads the withheld set). Suspicion for the signature findings and gate lists: they share `malwareScopeOf`
  and `visible` (`signatures_findings.go:105`, `signatures_gate_lists.go:107`, `signatures_views.go:894`) and no
  file of them names the withheld set, but their stores were not read. Not verified either: under which settings
  an examination keeps a file whose scan ends `infected`; H-3701 says a stored copy with malware exists, and the
  states `unscannable` and `failed` are finds too.
- **Fixed:** 2026-12-24, by the change "the malware finds, the signature findings and the refused downloads no longer show a
  reader what was fetched to examine a request nobody has decided" (package SRL-FINDS-1; R-CUR-015, R-MAL-022, R-SIG-034,
  R-SIG-038, R-SIG-070, R-SIG-072, R-SIG-073, Q-MAL-178). The scope the lists share reads once per request what an open
  request's examination withholds and drops it for a caller who does not decide the remote's requests; content held only by such
  files answers `404`. The suspicion about the signature lists held: the builder's test failed on every surface named here.
  Covered too are a signature's original and the signature gate's preview and releases. An instance auditor and a security
  administrator without `manage` no longer see these rows either, as Q-CUR-283 decided. Not run: a real remote with an open
  request; the unit tests use fakes for what is withheld. What stays is H-5032 (SRF-IMAGEWITHHELD-1): a layer of an image names
  no tag, so it is shown by its digest while another tag of its image is delivered.
- **Module:** Sweep: A read or serve gate is applied on the main route and missing on a sibling path to the same
  bytes or names
- **Location:** `internal/api/v1/malware_api.go:308` (`ListMalwareFinds`), `:380` (`malwareFindsPage`), `:212`
  (`malwareScopeOf`), `:259` (`visible`), `:496`-`:510` (one find read alone);
  `internal/meta/postgres/queries/malware.sql:201` (`MalwareBlobItems`); the correct sibling:
  `internal/vuln/store/api.go:47` (`WithheldRows`, `WithheldPackages` in every findings query),
  `internal/files/download.go:86` (`hidesFor`), `internal/packages/view/service.go` (`examinedOf`, `withhold`)
- **Description:** Q-CUR-283: what a request's examination stored, "and its verdicts", are the deciders' alone;
  the table of surfaces names the findings lists. The vulnerability findings queries take the withheld rows and
  packages away. The malware finds list does not: it scopes by the repositories the caller reads (`ReadScopeOn`)
  and, for a partial reader, by path (`PathsAllowed`), then prints each item's repository, path, package and
  version with the verdict. An examined version's file whose verdict is a find is therefore listed to every reader
  of the remote, the asker included, before a decision.
- **Trigger condition:** A remote in mode `onlyAllowed` with `remote.delivery.examineOnRequest` on; a reader
  (not `manage`, not `admin`) asks for a version; its examination stores a file whose malware verdict is
  `infected`, `unscannable` or `failed`; the reader calls `GET /api/v1/malware/finds` (optionally with
  `repository=`).
- **Impact:** The reader learns that the upstream has the version, the file's path and its verdict, which the
  entry, the queue, the files view and the packages API keep back. H-3701 accepts one bit per entry through a
  client's `malware_found`; this list gives the same and more without a guess. Low.
- **Fix recommendation:** In `malwareScope.visible` (shared by the signature lists), drop an item whose package and
  version the withheld set of its repository names for this caller, with the same source the files layer uses
  (`withheldIn` of `internal/files/examined.go`, or the vuln store's `WithheldRows`), and do the same for a find
  read alone so that it answers 404.
- **Regression test:** `internal/api/v1` in process: one remote, one request entry with an examined version, one
  infected verdict on its 10-byte file; the list as a reader holds no item of it, as `manage` it holds it.
  Milliseconds, bytes.
- **Dependencies:** [SR-139](module-10-stored-content-and-file-serving.md#sr-139),
  [SR-281](module-10-stored-content-and-file-serving.md#sr-281) (the same set, other surfaces);
  Q-CUR-283, H-3701.

<a id="sr-309"></a>

### SR-309: The resolution explanation and a generic virtual's checksum read tell what a request's examination stored

- **Severity / CWE:** Info / CWE-200
- **Status:** Confirmed by reading for the three places (no withheld-set question on the road); Suspicion for the
  reach: who may call the explanation was not traced to the end, and for a member whose own format is generic the
  package name is empty, so the withheld set may be empty there by construction.
- **Fixed:** 2026-12-25, in two halves. The explanation of a resolution and the answer of the cache tier, by the change
  "'Explain a path' says when a remote repository's rules do not allow a package, and a refused file answers the same whether it
  is stored or not" (package SRI-RESOLUTION-1; R-REPO-019, R-CUR-003, R-CUR-004, Q-REPO-2271, Q-UI-3550): the rules of a remote
  member are asked before its cache is read. The checksum half, by the change "a checksum file no longer tells the digest of a
  file that a remote repository's rules refuse" (package SRI-CHECKSUM-1; R-GENERIC-025, R-GENERIC-030, R-MVN-012, R-MVN-016,
  Q-CUR-440), which was wider than reported: a Maven remote and the generic remote itself had the same road; since
  SRI-RESOLUTION-1 the checksum file of a refused file under `/files/` answers `404` as well. Unit tests hold both. What stays
  is the gap H-5065 of [remote-curation.md](../../security/remote-curation.md): a file whose name does not carry its version.
- **Module:** Sweep: A read or serve gate is applied on the main route and missing on a sibling path to the same
  bytes or names
- **Location:** `internal/virtual/explain.go:176` (`decide`: `Remotes.Cached` answers `DecisionHit` for a stored
  file), `internal/formats/generic/virtual.go:109` (`virtualChecksum`), `:196` (`storedChecksum`: the digests of a
  member's stored file after `ServeCheck` alone), `internal/virtual/artifact.go:206` (`cacheTier`: a stored but
  undelivered file answers the rules' 403, a file not stored 404); correct siblings:
  `internal/files/sidecars.go:64`, `internal/files/properties.go:163`, `internal/files/download.go:86` (`hidesFor`)
- **Description:** On the generic layer every read of an item asks `hidesFor` and answers as if the examined file
  did not exist. Three sibling answers do not ask it and so tell "stored" from "absent": the explanation of a
  resolution reports a hit at the remote member; a `.sha256`/`.sha1`/`.md5` read through a generic virtual prints
  the digest of the member's stored file; and the cache tier of the virtual walk answers the delivery refusal
  (403) for a stored, undelivered file where it answers 404 for one the member does not hold.
- **Trigger condition:** A reader of a virtual repository above a remote in mode `onlyAllowed` with examination on
  request, asking for the path of a version an open request examined.
- **Impact:** Existence (and for the checksum read the digest) of an examined file, before a decision. Three more
  channels of the kind H-3701 lists; not among its three. Info.
- **Fix recommendation:** Ask the withheld set where `tiers.servable` asks `ServeCheck`
  (`internal/formathost/virtual.go:412`) and in `storedBy` of `internal/formats/generic/virtual.go:153`; in
  `decide`, report a withheld stored file as a miss to a caller who does not decide.
- **Regression test:** `internal/formathost` or `internal/virtual`: a fake `Remotes.Cached` hit on a withheld
  version; `Explain` and the checksum read as a reader answer as for a file not stored. Milliseconds.
- **Dependencies:** [SR-139](module-10-stored-content-and-file-serving.md#sr-139),
  [SR-281](module-10-stored-content-and-file-serving.md#sr-281),
  [SR-210](#sr-210);
  Q-CUR-283, H-3701.

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-3232 (`docs/spec/formats/generic.md:2054`) | In a generic virtual with members of any format the `members` claims and pin rules do not act; the text adds that a `global` claim holds at the remote, which the first finding shows it does not | Low | `internal/repository/routing.go:328` |
| H-3701 (`docs/security/remote-curation.md:512`) | Three kept channels tell an asker of its examination (own usage, `malware_found` before `not_allowed`, `sort=grade`); the finds list and the three places of the last finding are not among them | Low | `internal/files/examined.go`, `internal/packages/view/service.go:225` |
| H-4440 (`docs/spec/formats/vsx.md:3165`) | The search of a VS Code extension virtual and its upstream availability; met while reading the search roads, not the guard | Low | `internal/formats/vsx/virtualsearch.go:158` |
| H-739 (`docs/security/deb-remote.md:161`) | A Debian remote passes a pdiff patch through as content, unverified; met while listing the pass-through roads | Low | `internal/formats/deb` (remote handlers, not re-read) |
| H-34 (`docs/spec/formats/npm.md:6375`) | The audit exchange sends the client's dependency names to the upstream | Low | `internal/formats/npm` (audit `Exchange`, skimmed) |
| H-1720 (`docs/security/remote-curation.md:342`) | A forwarded search tells the upstream's operator what people look for; the text says the search guard withholds the terms a rule protects, which the Conan and VS Code findings show it does not on the direct road | Low | `internal/formathost/query.go:22` |

## Checked and found sound

| Defence | Where |
|---|---|
| `Authorize` runs the decision, the patterns and `RemoteRefused` for every read target with a package on a remote | `internal/formathost/host.go:341` |
| `remote.request` sets `Undelivered` centrally for every `Artifact` and `Metadata` path that classifies into a package | `internal/formathost/remote.go:348` |
| `itemStore.Serve` runs `ServeCheck`, the vulnerability block, the signature gate, the delivery rules, and the malware gate for a `Download` route | `internal/formathost/ingest.go:578`, `internal/formathost/signature_gate.go:113` |
| A link or mount source walk asks `RemoteRefused` per remote member | `internal/formathost/ingest.go:373` |
| A virtual member's fetch and cache read ask the member's delivery rules (`memberUndelivered`) | `internal/formathost/virtual_remotes.go:122` |
| `files.Stat` asks the decision, the patterns, the withheld set, `ServeCheck` and the download gates in that order | `internal/files/download.go:49` |
| Listing, properties, search and sidecars of the files view ask the withheld set (`hidesFor`, `withheldIn`) | `internal/files/children.go`, `internal/files/properties.go:125`, `internal/files/search.go`, `internal/files/sidecars.go:64` |
| The link route resolves through `Stat` and so through every gate of it | `internal/api/rawfiles/link.go` |
| The checksum deploy asks the patterns, `ServeCheck` and the download hold of the source before it links | `internal/files/deploy_checksum.go:124` |
| `/files/` of a remote or virtual of a files-protocol format is handed to the format's own route | `internal/api/dispatch/files_read.go` |
| NuGet's forwarded search asks `KeepsAway` for every withheld name (`mayForward`) | `internal/formats/nuget/search_remote.go:126` |
| npm's search asks `KeepsAway` (`admits`) | `internal/formats/npm/search.go:342` |
| Conan's and VS Code's virtual search ask `KeepsAway` per remote member | `internal/formats/conan/virtual_read.go:176`, `internal/formats/vsx/virtualsearch.go:158` |
| Go's virtual checksum relay asks `KeepsAway` for relaying members (`virtualPrivate`) | `internal/formats/go/relay.go:228` |
| OCI remote tag list, referrers and referrer list run `gateRemote` (delivery and digest exposure) before the query | `internal/formats/oci/remote_handlers.go` |
| Ansible's role search filters its results by patterns, delivery and read scope; role packages are ids, the guard has no name to hold | `internal/formats/ansible/role_search.go` |
| VS Code asset reads of a member run `readable`, `storedVSIX` and `Items().Check` before the raw read | `internal/formats/vsx/assets.go:214` |
| NuGet's embedded files ask `ServeCheck` and `Items().Check` before the raw read | `internal/formats/nuget/handlers_embedded.go:189` |
| Hugging Face xet reads ask `Undelivered` and `Check` before `OpenRange` | `internal/formats/huggingface/xet_read.go:144` |
| `Authorize` precedes the remote handlers of apk, cargo, conan, conda and cran | `internal/formats/apk/handlers.go:20`, `internal/formats/cargo/handlers_local.go:18`, `internal/formats/conan/download.go:21`, `internal/formats/conda/handlers_local.go:24`, `internal/formats/cran/routes.go:125` |
| Conda's remote shard is filtered and its delivery asked (`remoteFilter`, `shardReadable`, `deliveredShard`) | `internal/formats/conda/handlers_remote.go:230` |
| Virtual index builds of deb and rpm route per name; conda and rubygems ask `KeepsAway` | `internal/app/wire_deb_virtual.go:64`, `internal/app/wire_rpm_virtual.go:55`, `internal/app/wire_conda_index.go:115`, `internal/app/wire_rubygems_index.go:90` |
| The upstream catalogue (search, children, package, versions, readme) asks the withheld set | `internal/remotecuration/catalogue/catalogue.go:244` |
| The upstream readme API asks `mayReadUpstreamWiki` and `hidden` before the engine | `internal/api/v1/upstream_readme_api.go` |
| The packages view takes the examined versions away (`examinedOf`, `withhold`) | `internal/packages/view/service.go:225` |
| The vulnerability findings queries take the withheld rows and packages away | `internal/vuln/store/api.go:47` |
| The proxy serves a stored hit and returns the delivery refusal only for a miss, as R-CUR-003 states | `internal/proxy/artifact.go:40` |
| `ServeCheck` of npm, NuGet, Ansible (tombstones), apk, deb, rpm (index hold), Conan (pending), OCI (manifest row) is asked on `Stat`, `Hold`, `servable`, `linkable` and the virtual tiers | `internal/formats/*/servecheck.go`, `internal/formathost/virtual.go:412` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| About 110 of the roughly 150 `Remote().Artifact/Metadata/Document/Cached/EnsureCurrent` call sites were not traced one by one to an `Authorize` in front: deb `serveContent`, generic `serveFile`, go `handleRemoteFile` and the version list, helm, maven `remoteChecksum` / `handleRemoteDocument` / the `matchDocument` catch-all, npm `remoteKeys`, nuget `remoteFetch`, pypi provenance, rpm remote handlers, rubygems `handleRemoteIndex`, terraform `remoteArchive` and its `Volatile` download routes, vsx `serveDocument`, huggingface handlers beyond xet, ollama, composer, pub, hex | time |
| The OCI exposure matrix (`hiddenDigest`, `hiddenReference`) beyond the remote handlers: catalog, the image database API, attestations, `oci_settings_api` | time; module reviewers hold two instances |
| `internal/items/copy.go`, `internal/files/copy.go`, `internal/files/trash.go` (restore), `internal/formathost/copy.go` | one instance already reported; the rest not re-read |
| `internal/formathost/download_links.go`, `grants.go`, `renditions.go`, `background_download.go`, `view.go` | time |
| `internal/api/v1/search_api.go`, `items_api.go`, `dependents_api.go`, `ansible_docs.go`, `terraform_docs.go`, `deb_contents.go`, `status_badges_api.go` against every gate | time |
| The stores behind the signature findings and gate lists, against the withheld set | time; named as a suspicion in the finds-list finding |
| The package icon and licence read (`internal/api/v1/package_embedded_api.go`) against the download gates | skimmed: it goes through the package scope, no download gate; not judged |
| Bastion APIs | other module |
| `RemoteRefused` against `Route` for a nested virtual with pin rules | not traced |
| npm audit `Exchange` and terraform `freshLocation` | skimmed only |
| Whether an examination keeps a file with an `infected` verdict under every setting | not verifiable without reading the examination worker to the end |
| Filters that return their input unchanged on a parse error, beyond the reported RubyGems one | not searched systematically |

## Notes

- The matrix: about 60 sibling places were listed (the generic layer's roads, the forwarded queries of eight
  formats, the virtual walk, the remote fetch sites by handler, the list surfaces of the withheld set); about 40
  were read. The rest stands under `## Not covered`.
- One central fix closes three of the findings and the reported Cargo one: `remote.Query` and `remote.Exchange`
  (`internal/formathost/query.go:22`, `internal/formathost/remote.go:280`) apply neither the search guard nor the
  delivery rules; every format has to remember. A guard keyed by `Query.Package` (and by a `Query.Guard` text for a
  search) in the wrapper would make the virtual and the direct road the same.
- The same holds for the generic layer: `internal/files` has one helper per gate (`admits`, `hidesFor`, `serveOf`)
  and none for the claim refusal and the endpoint exposure; both missing gates were found on it.
- Nothing was run; every statement is from reading. No file of the repository was changed.
