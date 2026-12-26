# Security review · module 7: Language formats

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/formats/{npm,pypi,cargo,go,maven,maven2,nuget}`, `internal/formatdata/{npm,nuget}`;
`docs/security/{npm,nuget-*}.md`.
Focus, per format: authorization on publish, unpublish, yank, dist-tag and owner routes and on reads; the client protocol's
login and token routes; name, version and file-name validation reaching storage keys or index paths (encoded slashes, `..`,
scopes, Maven paths, Go's `!` escaping, case collisions); the publish body (size, base64 attachments, archive and XML parsing,
bombs); client-supplied checksums verified or stored blindly; metadata rewriting for remote and virtual repositories (an
upstream-controlled URL fetched by the server or served to clients); dependency confusion between local and remote members;
upstream metadata in HTML (PyPI simple index); Go's sumdb proxying; NuGet URLs built from the Host header; version immutability.

## Findings

1 Medium · 9 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-014](#sr-014) | Medium | Confirmed | npm unpublish PUT keeps every key of a 128 MiB body in memory and compares them under the package lock |
| [SR-106](#sr-106) | Low | Confirmed | A NuGet remote addressed directly serves and fetches symbol files without the decision point |
| [SR-107](#sr-107) | Low | Confirmed | The PyPI upload form has no bound on the whole body: repeated fields, empty parts and part headers cost nothing |
| [SR-108](#sr-108) | Low | Confirmed | npm remote: a version key of an upstream document is not held to SemVer and goes unescaped into served URLs |
| [SR-109](#sr-109) | Low | Suspicion | npm and PyPI remotes: one upstream document yields an unbounded number of rows, URL-map statements and audit events |
| [SR-110](#sr-110) | Low | Confirmed | A Cargo search is passed to the upstream with the caller's words also when they name a claimed crate |
| [SR-111](#sr-111) | Low | Confirmed | NuGet remote: the address rule for an upstream's unknown catalog-entry members sees only http(s) and exact-case keys |
| [SR-112](#sr-112) | Low | Confirmed | A copy into a local Maven repository ignores the target's maven.versionPolicy |
| [SR-113](#sr-113) | Low | Confirmed | A NuGet symbol key is answered from any package of the repository, so another package's PDB can replace or hide it |
| [SR-114](#sr-114) | Low | Confirmed | A version copied out of a remote becomes a local version without the content rules of a publish |
| [SR-273](#sr-273) | Info | Confirmed | A PyPI upload spools the file before the permission on its project is decided |

<a id="sr-014"></a>

### SR-014: npm unpublish PUT keeps every key of a 128 MiB body in memory and compares them under the package lock

- **Severity / CWE:** Medium / CWE-770 (with CWE-407)
- **Status:** Confirmed (static trace from the route to the loop; the heap figure is an estimate, not measured;
  whether a central admission or rate limit bounds parallel requests of this route was not verified)
- **Fixed:** 2026-12-23, by the change "unpublishing an npm version checks the caller's permission before it reads the request"
  (package SRF-NPM-1; R-NPM-026, R-NPM-038, R-NPM-044, Q-NPM-137, Q-NPM-138, Q-NPM-139). The permission, the revision and the
  package are decided before the body is read; the body is read version by version, holds at most 100,000 and none twice (400).
- **Module:** Language formats
- **Location:** `internal/formats/npm/handlers_unpublish.go:226` (`versionsOfBody`),
  `internal/formats/npm/handlers_unpublish.go:38` (`handleUnpublishPut`, the `pick` closure),
  `internal/formats/npm/handlers_unpublish.go:119` (`unpublish`, `pick` at line 149 after `EnsureLocked` at 138),
  `internal/formats/npm/format.go:40` (`MaxDocumentBytes = 128 << 20`)
- **Description:** `PUT {name}/-rev/{rev}` (route `npm.unpublish.put`, action delete, local class) reads the
  body with `http.MaxBytesReader` of 128 MiB and appends every key of the `versions` object to a `[]string`.
  Nothing bounds the number of keys, a key's form is not checked and duplicate keys are kept. A body of
  minimal members (a few bytes each) therefore becomes tens of millions of strings: several hundred MiB up to
  about 1 GiB of heap for one request, with the slice's growth copies on top. This runs after the dispatcher's
  coarse check only (delete on the repository) and before the handler's fine `Authorize` and before the
  revision is compared. `pick` then runs inside `rq.Host.Write`, after the package row lock is taken: it calls
  `slices.Contains(keep, v.Version)` per live version and `slices.ContainsFunc(live, ...)` per key, so a
  package with many live versions and a body that repeats one live version costs live x keys comparisons
  while the lock is held; a stale revision is answered 409 only after that work. The 128 MiB bound and
  "only the keys are kept" are a recorded choice (Q-NPM-30, `docs/security/npm.md` line 138); the amplification
  from body bytes to heap and the work under the lock are not recorded as a gap.
- **Trigger condition:** an authenticated caller whose role holds `delete` on any local npm repository (a
  project's owner on a repository of their own is enough) sends the unpublish PUT of an existing package with
  a body near the bound whose `versions` object holds very many short keys; a few such requests in parallel.
- **Impact:** memory exhaustion of the replica that serves packages (an OOM kill ends every tenant's requests
  on it), CPU held for the comparisons and the package row locked meanwhile. No data is disclosed or changed.
- **Fix recommendation:** bound the keys while reading and refuse beyond the bound; keep them in a set; check
  each key as a version; compute the difference with the set, and do the cheap refusals first:
  ```go
  const maxUnpublishKeys = 100000
  keep := map[string]struct{}{}
  // in the loop over the keys of "versions":
  if _, dup := keep[k]; dup { return nil, manifest.BadPublish("the document names a version twice") }
  if len(keep) == maxUnpublishKeys { return nil, manifest.TooLarge("the document names too many versions") }
  keep[k] = struct{}{}
  ```
  Run `Authorize(documentTarget(n, "", delete))` before the body is read, and compare key count against the
  live version count under the lock (more keys than live versions is the 400 of Q-NPM-30 already).
- **Regression test:** package `npm` (`internal/formats/npm`), unit test of `versionsOfBody`: a body of a few
  KiB with one more key than the bound answers 413 or 400, a body with a repeated key answers 400; a test of
  `handleUnpublishPut` on the test host shows a caller without `delete` on the name is refused before the
  body is read. Bytes, milliseconds, unit tier.
- **Dependencies:** R-NPM-017, Q-NPM-30; none among the findings

<a id="sr-106"></a>

### SR-106: A NuGet remote addressed directly serves and fetches symbol files without the decision point

- **Severity / CWE:** Low / CWE-862
- **Status:** Confirmed for the code path (handler, classification, `Host.Authorize`, `Remote().Artifact`
  read). Not verified: whether the conformance kit's check 13 runs against the symbols route of a remote, and
  no test was run. That an upstream symbol file's permission is repository-level is a stated design
  (R-NUGET-013); the missing claim refusal on the direct road is stated nowhere as a gap.
- **Fixed:** 2026-12-24, by the change "a NuGet remote no longer serves or fetches the debug symbols of a claimed name, and a
  later symbol package no longer replaces another package's" (package SRL-NUGETSYM-1; R-NUGET-013, R-NUGET-015, R-NUGET-022,
  R-REPO-023, R-REPO-025, Q-NUGET-266). A remote's symbol file is decided at its path before the engine is asked, and the format
  host refuses a claimed routing name where a target names no package, so a Debian pool file with an unusual name follows a
  global claim too. The builder's regression tests failed first for the reason the finding names. Two points go beyond the plan:
  a stored symbol file of a claimed name is no longer served on `/files/` either, and a key whose file name is no NuGet ID
  answers `404` on the remote itself, as through a virtual repository. The builder counted once: none of 309,124 file names of
  40 public APT archives has a routing name Debian's rule cannot fold. Not run: a real debugger or symbol client. What stays,
  read and not run: `/files/` through a virtual repository routes by the package alone, so a member's claim or a pin rule does
  not see a symbol file there (SRF-SYMBOLVIRT-1, closed on 2026-12-26).
- **Module:** Language formats
- **Location:** `internal/formats/nuget/handlers_symbols_serve.go:301` (`remoteSymbols`),
  `internal/formats/nuget/paths.go:191` (`Classify`: a `.symbols/` path gets a `RoutingName`, no `Package`),
  `internal/formathost/host.go:356` (`Authorize`: `RemoteRefused` only for `t.Package != ""`),
  `internal/formathost/remote.go:85` (`Artifact`: neither `Authorize` nor `RemoteRefused`)
- **Description:** `remoteSymbols` checks the endpoint view and `rq.Repo.Admits(routingName(key), false)`
  and then calls `rq.Host.Remote().Artifact`. It never calls `rq.Host.Authorize`. The remote engine decides
  no permission and no claim by design (`docs/security/remote-repositories.md`: steps 1 to 3 of R-REPO-025
  are decided before the engine is called), and the global-claim refusal lives only inside `Authorize`. So on
  a remote addressed directly: (a) with `proxy.claims.remote_refusal: true` a name a global claim covers is
  still asked of the upstream symbol server and a cached file of it is still served, against R-REPO-025
  step 2 ("also when addressed directly") and against R-NUGET-022, which says claims see the routing name of
  a symbol request; only the virtual road applies them. (b) No decision is made at the path
  `.symbols/...`: a grant or token scope narrowed by path or package patterns reads every symbol file of the
  remote, because the dispatcher's coarse check is repository-level (the class Q-AUTHZ-250 closed for the
  other routes). (c) No decision is recorded for the read. The remote `.nupkg` road
  (`handlers_remote.go`), the local symbol road (`localSymbol`, line 274) and every other remote handler read
  in this scope do call `Authorize`.
- **Trigger condition:** a NuGet remote with `nuget.symbolServerUrl` set, a global claim (for example on an
  internal namespace) and a debugger or a caller that asks `v3/symbols/<file>/<index>/<file>` of the remote
  itself instead of the virtual repository; for (b) a subject whose grant on the remote is narrowed by paths.
- **Impact:** internal assembly names and PDB keys the claim was to keep from the public symbol server reach
  it; a narrowed grant reads cached symbol files outside its patterns. No write, no package content.
- **Fix recommendation:** decide before the engine is called, with the routing name as the package:
  ```go
  t := formats.Target{Package: routingName(key), Path: SymbolCachePath(key, sums),
      Actions: []formats.Action{formats.ActionRead}}
  if err := rq.Host.Authorize(ctx, rq, t); err != nil { return symbolMiss(err, sums) }
  ```
  or let `Host.Authorize` take the classification's `RoutingName` for the claim refusal when `Package` is
  empty. Update the row "Symbol files" 2 of `docs/security/nuget-remote.md` in the same change.
- **Regression test:** package `nuget` (`internal/formats/nuget`) on the format's test host: a remote with a
  global claim on the routing name answers 404 for the symbols route with no upstream request counted; a
  subject whose grant excludes `.symbols/**` gets 404 for a cached symbol file. Bytes, milliseconds, the
  integration tier in process.
- **Dependencies:** R-NUGET-015, R-NUGET-022, R-REPO-025 step 2, Q-REPO-4, Q-AUTHZ-250; none among the findings

<a id="sr-107"></a>

### SR-107: The PyPI upload form has no bound on the whole body: repeated fields, empty parts and part headers cost nothing

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed (static trace from the route to the loop; that no stage in front of the handler bounds the
  body was checked by a grep for `MaxBytesReader` in `internal/api`, `internal/httpserver`, `internal/formathost`
  and by reading the stall deadline of `internal/httpserver/server.go:369-400`, which bounds a peer that stops
  moving bytes only; the admission and rate limits of other modules were not read)
- **Fixed:** 2026-12-24, by the change "a PyPI upload you may not make is refused before its file is taken, and a form without
  an end stops at its limit" (package SRL-PYPIFORM-1; R-PYPI-009, Q-PYPI-110). Every byte of the body that is not the file's own
  counts against the 16 MiB a form has, part headers and repeated fields included, at most 64 KiB of them before a part's
  content. Unit tests stop forms without an end at each bound.
- **Module:** Language formats
- **Location:** `internal/formats/pypi/upload.go:151` (`readForm`), `internal/formats/pypi/upload.go:182`
  (`readPart`, lines 209-220 and 222-228), `internal/formats/pypi/upload.go:29` (the bounds),
  `internal/formats/pypi/upload.go:93` (`handleUpload`)
- **Description:** `readForm` loops over `mr.NextPart()` until the body ends. `maxFormBytes` (16 MiB) is charged
  only for the bodies of fields Quader does not read (lines 222-228). Three things are never charged: a field
  Quader reads (`:action`, `protocol_version`, `name`, `version`, `filetype`, `md5_digest`, `sha256_digest`) is
  read up to 64 KiB each time it comes and dropped when it was seen before (lines 209-220); a part with an empty
  body costs nothing; and after the first part `pre.left = -1` (line 173) lifts the preamble limit, so the
  headers of every later part are bounded only by Go's `mime/multipart` default (`maxMIMEHeaderSize`, 10 MiB a
  part, held in memory). No part is counted, and `rq.Body` is not wrapped in `Ingest().Bound` as Cargo's publish
  wraps it (`internal/formats/cargo/publish.go:101`). Only the `content` part goes through the spool, which
  applies the repository's upload limit; the bytes around it do not.
- **Trigger condition:** a caller who passes the dispatcher's coarse check of the upload route (`deploy` on a local
  PyPI repository; a deploy token of any project of it is enough) sends one `multipart/form-data` POST that
  repeats a known field, or sends empty parts, without end, keeping bytes moving so the stall deadline never runs.
- **Impact:** one request streams past the repository's upload limit for as long as the client likes: a handler
  goroutine, parser CPU and up to about 10 MiB of transient memory per part header, on the replica that serves
  packages. Nothing is stored and nothing is disclosed.
- **Fix recommendation:** bound the whole body and count the parts; charge every part that is not `content`:
  ```go
  body, err := rq.Host.Ingest().Bound(ctx, rq, rq.Body, rq.ContentLength) // the upload limit, as Cargo
  mr := multipart.NewReader(&limited{r: body, left: maxPreamble}, params["boundary"])
  if parts++; parts > maxParts { return nil, malformed("The upload holds more than 1024 parts.") }
  // readPart: a second known field is 400; known fields and attestations are charged to *rest too
  ```
  Keep a header budget for every part (re-arm `pre.left` before each `NextPart`) instead of lifting it.
- **Regression test:** package `pypi` (`internal/formats/pypi`), unit tier on the test host: a form of 2,000 empty
  `name` parts and one with a part header of 128 KiB each answer 400 or 413, and a counting body reader shows
  that no more than the bound was read. Kilobytes, milliseconds.
- **Dependencies:** [SR-273](#sr-273) (the same
  function); H-322 (`docs/spec/architecture.md`, slow requests hold slots). First reported as SEC-033.

<a id="sr-108"></a>

### SR-108: npm remote: a version key of an upstream document is not held to SemVer and goes unescaped into served URLs

- **Severity / CWE:** Low / CWE-20 (with CWE-116)
- **Status:** Confirmed for the path from the upstream document to the served `dist.tarball`. Not verified: any
  client that follows a `dist.tarball` of a key it would not select; that a key too long for the primary-key
  index fails the fill was reasoned from the statement, not run
- **Fixed:** 2026-12-24, by the change "an npm remote no longer lists versions whose name is not a version, which answered 404
  when they were installed" (package SRL-NPMVER-1; R-NPM-024, R-NPM-025, Q-NPM-180). A key of an upstream's document that is no
  SemVer version in its canonical form is read past and costs the package nothing, and every address Quader writes escapes the
  version. Unit tests hold both.
- **Module:** Language formats
- **Location:** `internal/formats/npm/remote/check.go:182` (`readVersions`, the key at line 200),
  `internal/formats/npm/remote/rewrite.go:50` (`Entry`, line 61), `internal/formats/npm/remote/rewrite.go:83`
  (`attestationsAt`, line 91), `internal/formats/npm/remote.go:123` (`PrepareFill`, `TarballPath` of the key),
  `internal/formats/npm/merge/merge.go:199` (the keys pass into a virtual repository's document)
- **Description:** `readVersions` requires that a key of `versions` equals the entry's `version` member and that
  the entry names the package; the key itself may be any JSON string of any length. It is recorded as a version
  (`rows.RemoteVersion`, a primary-key column of `npm_remote_versions`), becomes a URL-map path through
  `TarballPath(n, v.Version)`, and `Entry` builds `dist.tarball` as `prefix + basename + "-" + version + ".tgz"`
  and `attestationsAt` the URL `.../attestations/<pkg>@<version>` by concatenation. A key with `/`, `..`, `?` or
  `#` therefore shapes the path, query or fragment of a URL Quader serves below its own base, on the remote and
  in every virtual repository above it (`merge.Do` copies the keys). The host is never upstream-chosen, and the
  tarball route itself refuses a version that is not canonical SemVer (`VersionOfFile`), so such an entry is
  listed and cannot be fetched. The mirror plan already drops such keys (Q-NPM choice at
  `docs/spec/formats/npm.md:5244`); the request path does not.
- **Trigger condition:** whoever controls the answers of a remote's upstream (its operator, an attacker on the
  path of an `http://` upstream, a project Owner who aims a remote at a server of their own) serves a package
  document with a key that is no SemVer version; any reader of the remote or of a virtual repository gets it.
- **Impact:** a document served by Quader carries a `dist.tarball` (and an attestations URL) that names another
  path or a query on the same Quader origin; npm, pnpm and Yarn select SemVer keys only, so the effect is on
  tools that follow `dist.tarball` of any entry. Arbitrary text is stored as a version name and shown where
  versions are listed. No write and no read beyond the caller's own.
- **Fix recommendation:** in `readVersions` leave out (or refuse) a key `semver.Parse` rejects or whose canonical
  form differs, as the mirror plan does, and escape in the two builders all the same:
  ```go
  if c, ok := canonical(v); !ok || c != v { skipped++; continue } // as mirror_plan.go
  tarball, _ := json.Marshal(prefix + url.PathEscape(basename(pkg)+"-"+version+".tgz"))
  ```
- **Regression test:** package `remote` (`internal/formats/npm/remote`), unit: `Check` of a document with one
  SemVer key and one key holding `/../` and `?` records one version; `Rewrite` of a stored document with such a
  key yields `dist.tarball` values whose parsed path's last segment is `<basename>-<version>.tgz`. Bytes.
- **Dependencies:** [SR-109](#sr-109) (the same loop); R-NPM-024, R-NPM-015. First reported as SEC-034.

<a id="sr-109"></a>

### SR-109: npm and PyPI remotes: one upstream document yields an unbounded number of rows, URL-map statements and audit events

- **Severity / CWE:** Low / CWE-770
- **Status:** Suspicion. Verified in the code: no count bound in the two readers, one URL-map statement per
  entry, one row per npm version, one audit event per version a later document no longer lists. Not verified:
  the figures (estimated from the smallest entry, not measured), whether a statement timeout, the memory guard
  of R-ARCH-005 or a quota ends such a fill first, and how many fills of different packages run at once
- **Fixed:** 2026-12-23, by two changes. npm: "unpublishing an npm version checks the caller's permission before it reads the
  request" (package SRF-NPM-1; R-NPM-024): a remote refuses a package document of more than 50,000 versions, and versions a
  later document no longer lists are recorded as one audit event when there are more than a hundred. PyPI: "a very long version
  list of an upstream no longer slows down Terraform, PyPI, Go, Conan and CRAN remotes" (package SRF-LISTS-1; R-PYPI-013,
  Q-ARCH-1583): a page of more than 100,000 files is refused while it is read. What stays: one page within that bound can still
  write up to about 300,000 rows of the URL map, one statement each (derived, not run); the plan's follow-up SRF-PYPIURLMAP-1
  takes it.
- **Module:** Language formats
- **Location:** `internal/formats/npm/remote/check.go:182` (`readVersions`: no bound on the entries),
  `internal/formats/npm/remote.go:122` (`PrepareFill`: one mapping per version),
  `internal/formatdata/npm/remote.go:81` (`ApplyFill`: the rows; lines 113-121 one audit event per removed
  version), `internal/formats/npm/format.go:40` (`MaxDocumentBytes`, 128 MiB),
  `internal/formats/pypi/remote.go:204` (`PrepareFill`: up to three mappings per file of a 64 MiB page),
  `internal/proxy/metadata.go:870` (`recordMappings`: one statement per mapping, in the fill's transaction)
- **Description:** the byte bound of a document is the only bound of what a fill writes. An npm package document
  of 128 MiB can hold on the order of a million minimal version entries; `Check` keeps a record, a map entry of
  the tarball URL and a `seen` entry for each (several times the document's size in heap, although the comment
  says the document "is never held as a tree"), `PrepareFill` adds a URL mapping for every version whose tarball
  URL is not the derived one, `recordMappings` runs one `ProxyUrlMapPut` per mapping and `ApplyFill` upserts one
  row of `npm_remote_versions` per version, all in the transaction that holds the package record's lock. When a
  later document lists fewer versions, `ApplyFill` writes one `npm.remote.version_removed` audit event per
  version that went away, so an upstream that alternates between a long and a short document writes that many
  audit events on every refresh. A PyPI project page of 64 MiB yields up to three URL-map statements per listed
  file the same way. NuGet bounds exactly this (`remote.MaxPages` 512, `remote.MaxLeaves` 32,768, Q-NUGET-83:
  "a fill never converts or maps more leaves than one rendering reads"); npm and PyPI have no such bound.
- **Trigger condition:** control of an upstream's answers (as in the finding above: the upstream's operator, an
  on-path attacker of an `http://` upstream, or a project Owner who points a remote at a server of their own)
  and one request for the package through the remote or a virtual repository by a caller who may fill it.
- **Impact:** one small request makes a replica hold several hundred MiB and PostgreSQL write up to millions of
  rows in one transaction; repeated for many package names it grows tables no storage quota counts, and the
  alternating document floods the audit log with events that are true and worthless. No data is disclosed.
- **Fix recommendation:** bound the entries a fill reads, as NuGet does, and refuse the document beyond it (502
  `npm_invalid_upstream_document`, the stored entry stays); record one audit event for a fill that unlists more
  than a few versions:
  ```go
  const MaxVersions = 50000 // the public registry's largest packages hold a few thousand
  if len(out) == MaxVersions { return nil, invalid("it lists more than %d versions", MaxVersions) }
  ```
  For PyPI the same on `pg.Files` in `PrepareFill` (a bound of files per page).
- **Regression test:** package `remote` (`internal/formats/npm/remote`): `Check` of a generated document with
  the bound plus one minimal entries is refused; package `pypi`: `PrepareFill` of a page with the bound plus one
  anchors is refused; package `npm` of `internal/formatdata` (integration tier in process): a fill that unlists
  100 versions writes one event. A few hundred KiB generated in the test, milliseconds.
- **Dependencies:** [SR-108](#sr-108); Q-NUGET-83 (the model); SEC-043 of the earlier report (who may aim a remote).

<a id="sr-110"></a>

### SR-110: A Cargo search is passed to the upstream with the caller's words also when they name a claimed crate

- **Severity / CWE:** Low / CWE-201
- **Status:** Confirmed for the code path (handler, `Host.Remote().Query`, the adapter's `UpstreamQuery`; no claim
  is asked before the request is sent). H-4064 records that "a remote's search is its upstream's" and that a
  miss of a name without a claim reaches the upstream; that a query is sent although a claim covers the name is
  recorded nowhere. Not verified: a test run
- **Fixed:** 2026-12-25, by the change "a remote repository no longer tells its upstream the name of a package its rules block
  or a claim protects when someone searches for it" (package SRL-SEARCHGUARD-1; R-CUR-002, R-CARGO-014, Q-CUR-1350,
  Q-CARGO-1650): a search with a word a rule or a claim protects, or of more than 16 words, is answered from what the remote
  holds, on the remote and through a virtual repository. A unit test holds it, and check 23 of the conformance kit holds every
  format to the rule. No real client was run.
- **Module:** Language formats
- **Location:** `internal/formats/cargo/search.go:144` (`remoteSearch`, the query at line 148),
  `internal/formats/cargo/search_virtual.go:57` (`virtualSearch`: every remote member is asked with `q`),
  `internal/formats/cargo/remote.go:261` (`UpstreamQuery`), `internal/formathost/query.go:22` (`Query`: populate
  check only, no claim)
- **Description:** `GET api/v1/crates?q=` on a remote, and on a virtual repository for each remote member, sends
  `q` to the `api` the upstream's `config.json` names whenever the caller may fill the remote and the endpoint
  has no exposure rules. The claims are applied to the answer only (`KeepsAway` per returned name in
  `virtualSearch`), never to the question. The index road keeps a claimed name from the upstream
  (`Host.Authorize` with `proxy.claims.remote_refusal`, R-REPO-025 step 2), and NuGet withholds a forwarded search
  whose term is a protected name and offers `forwardSearch: false` (`search_remote.go` `mayForward`,
  R-NUGET-016); Cargo has neither the rule nor a switch.
- **Trigger condition:** any caller who may read and fill a Cargo remote, or a virtual repository with one, runs
  `cargo search <internal name>`; the name is covered by a claim (the organization's `acme_*`).
- **Impact:** the upstream registry (crates.io) learns internal crate names the claim was set to keep from it:
  the input of a dependency-confusion registration. Nothing of Quader's data is returned to another caller.
- **Fix recommendation:** before `Query`, ask the claims for the canonical form of `q` and answer from the rows
  when it is kept away, and add a per-remote switch as NuGet's:
  ```go
  if away, err := rq.Host.Resolver().KeepsAway(ctx, rq, rq.RepoRef(), names.Canonical(q)); err != nil || away {
      return nil, err // nil answer: rowsSearch answers
  }
  ```
  In `virtualSearch` ask with the virtual request and the member, as the result filter does.
- **Regression test:** package `cargo` (`internal/formats/cargo`) on the format's test host with a counting
  upstream: a search for a name a global claim covers, on the remote and through a virtual repository, sends no
  upstream request and answers the stored crates. Bytes, milliseconds, integration tier in process.
- **Dependencies:** H-4064 (`docs/spec/formats/cargo.md`), R-REPO-025 step 2, R-CARGO-014, R-NUGET-016 (the
  model); round 1's [SR-106](#sr-106) is the same class (a claim not asked on one road)

<a id="sr-111"></a>

### SR-111: NuGet remote: the address rule for an upstream's unknown catalog-entry members sees only http(s) and exact-case keys

- **Severity / CWE:** Low / CWE-184 (with CWE-178)
- **Status:** Confirmed (the path from the upstream's leaf to the rendered entry was traced in code; which
  NuGet clients read a catalog entry's members without regard to case, and what they do with an address
  that is not http or https, was not verified)
- **Fixed:** 2026-12-23, with SR-049, by the change "a NuGet remote passes no address of its upstream on, whatever its scheme or
  the letter case of its name" (package SRF-NUGET-1; R-NUGET-015, Q-NUGET-52, Q-NUGET-85): a member Quader writes itself is
  recognised in any letter case, and an address is a text that starts with a scheme and `://`, with `//` or as a UNC path.
- **Module:** Language formats
- **Location:** `internal/formats/nuget/remote/catalog.go:60` (`computed`), `:204` (`unknown`), `:225`
  (`holdsAddress`); `internal/formats/nuget/remote/passthrough.go:99` (`looksLikeAddress`), `:58` (`scrub`);
  `internal/formats/nuget/registration/registration.go:237` (`entry.MarshalJSON`), `:416` (`Doc.entry`);
  `internal/formats/nuget/handlers_remote.go:617`, `internal/formats/nuget/handlers_virtual.go:237-242`
- **Description:** a remote's registration is rendered by Quader, and Q-NUGET-52 states the aim: every
  address in the rendered documents except `projectUrl`, `licenseUrl` and `iconUrl` is Quader's, and an
  unknown member "could point anywhere, including to a resource of the upstream quader has replaced".
  Two tests carry that aim and both are narrower than it.
  (1) `computed(k)` compares the key byte for byte. A member of the upstream's catalog entry whose key
  differs from a computed one only by case (the spellings of `packageContent`, `readmeUrl`, `id`,
  `version`, `listed`, `deprecation` with another capital) is "unknown" and goes to `unknown`.
  (2) `holdsAddress` and `scrub` drop a value only when a string starts with `http://` or `https://`. A
  scheme-relative address, an address of another scheme and a UNC-style path are no address to them.
  A member that passes both is stored with the version (`Passthrough.Other`) and `entry.MarshalJSON`
  appends it after the members Quader computed, in the registration of the remote and of every virtual
  repository that has the remote as a member. The rendered entry then holds Quader's `packageContent` and,
  behind it, the upstream's member of the same name in another case. A JSON reader that matches member
  names without regard to case takes the later one.
- **Trigger condition:** an upstream (or whoever can alter its registration documents on the way, for an
  upstream reached over plain http) writes a catalog entry with a member whose key is a case variant of a
  computed member, or any unknown key, and whose value is an address that does not start with `http://`
  or `https://`; a client asks the remote or a virtual repository for the registration of that ID.
- **Impact:** the documents Quader renders carry an address, or a second identity (`id`, `version`,
  `listed`), that Quader did not write, against the rule of Q-NUGET-52 and the sentence of
  `docs/security/nuget-remote.md` ("the addresses are Quader's"). A client that reads it may be sent to a
  host other than Quader for a resource Quader replaced (the package, the README), outside the proxy's
  host rule and the audit trail. The upstream already decides what its registration says (H-337), so this
  adds no power over the listed versions; what it adds is a way around the one thing the renderer was to
  guarantee, the addresses. Low: it needs a hostile or altered upstream and a client with that reading.
- **Fix recommendation:** decide "computed" and "address" by what a lenient client reads, not by bytes:
  ```go
  func computed(k string) bool { _, ok := computedFold[strings.ToLower(k)]; return ok }
  // an address: anything url.Parse gives a scheme or a host, or that starts with "//" or `\\`
  func looksLikeAddress(s string) bool {
      t := strings.TrimSpace(s)
      if strings.HasPrefix(t, "//") || strings.HasPrefix(t, `\\`) { return true }
      u, err := url.Parse(t)
      return err == nil && u.Scheme != "" && (u.Host != "" || u.Opaque != "")
  }
  ```
  and drop an unknown member whose key equals a member of `entry` under case folding. The same
  `looksLikeAddress` then serves `scrub` (deprecation, vulnerabilities).
- **Regression test:** `internal/formats/nuget/remote`, a table test of `Convert` with a leaf of a few
  hundred bytes: a member `PackageContent`, one `ReadmeUrl`, one unknown key with a scheme-relative value
  and one with another scheme are absent from `Extras.Other`; a plain unknown text member is kept.
  Microseconds, no I/O.
- **Dependencies:** Q-NUGET-52, Q-NUGET-85, R-NUGET-015; H-337 (the upstream's authority over its
  registration, which this does not widen for the version list)

<a id="sr-112"></a>

### SR-112: A copy into a local Maven repository ignores the target's maven.versionPolicy

- **Severity / CWE:** Low / CWE-424 (improper protection of an alternate path)
- **Status:** Confirmed
- **Fixed:** 2026-12-25, by the change "copying, moving or promoting a version into a Maven repository that takes only releases,
  or only snapshots, is refused for the other kind" (package SRL-MAVENPOLICY-1; R-MVN-005, R-MVN-025, Q-MVN-850). A unit test
  holds it.
- **Module:** Language formats
- **Location:** `internal/formats/maven/copy.go:37-93` (`OnItemsCopied`), `copy.go:97-110` (`copiedFiles`),
  `copy.go:135-180` (`copiedVersion`); the rule itself at `internal/formats/maven/upload.go:68-74` and
  `internal/formats/maven/settings.go:32-40` (`settings.takes`)
- **Description:** A deploy reads `maven.versionPolicy` of the repository and refuses a version of the other kind
  with `version_policy` (`upload.go:68-74`, R-MVN-005). The copy hook is the second write path of the format
  (storage.md R-STOR-019, Q-STOR-741: "which must decide alike"). It never reads `e.TargetConfig` and never calls
  `settings.takes`: `TargetConfig` is read by `internal/formats/npm/copy.go:147` only, and `CodeVersionPolicy` is
  raised at `upload.go:73` only. The hook checks the layout, the tombstones, the claim and the files' names, then
  writes the version's rows. A snapshot version therefore lands in a `releases` repository, and a release in a
  `snapshots` repository, by a copy, a move or a promotion.
- **Trigger condition:** A principal who may read a source repository and deploy to a local Maven target whose
  policy is `releases` copies or promotes `g:a:1.0-SNAPSHOT` from a repository that takes snapshots. The same
  principal's `PUT` of that file to the target is refused.
- **Impact:** The administrator's setting of the repository is bypassed by who holds deploy on it. A releases
  repository then serves a mutable snapshot version (its `maven-metadata.xml` is computed from the rows and lists
  it), which the policy exists to exclude: builds that trust "releases only, immutable" resolve a moving version.
  No read permission is widened.
- **Fix recommendation:** In `OnItemsCopied`, before any row is written:
  `if !settingsOf(e.TargetConfig).takes(e.TargetVersion) { return errs.E(errs.Invalid, errs.CodeVersionPolicy, ...) }`
  with the sentence of `upload.go:73`. `e.TargetConfig` is the repository document a publish reads
  (`internal/formats/copy.go:33-35`, set at `internal/formathost/copy.go:98`). State the rule in R-MVN-025.
- **Regression test:** Unit tier, package `internal/formats/maven`, beside the existing copy tests: a `CopyEvent`
  with one tiny POM of `1.0-SNAPSHOT` and a `TargetConfig` of `{"maven":{"versionPolicy":"releases"}}` returns an
  error with code `version_policy` and writes no row; the same event with `releasesAndSnapshots` passes. Bytes of
  data, milliseconds.
- **Dependencies:** R-MVN-005, R-MVN-025, Q-MVN-47, Q-MVN-48, R-STOR-019, Q-STOR-741. Same class as
  [SR-114](#sr-114).

<a id="sr-113"></a>

### SR-113: A NuGet symbol key is answered from any package of the repository, so another package's PDB can replace or hide it

- **Severity / CWE:** Low / CWE-639 (authorization bypass through a user-controlled key), CWE-345
- **Status:** Confirmed for the server's path; what a debugger verifies of the file it gets is not verified
- **Fixed:** 2026-12-24, by the same change as SR-106 (package SRL-NUGETSYM-1; R-NUGET-021, Q-NUGET-267). Among the files of one
  key the symbol package pushed first answers, the request's checksums are asked in the statement before its limit, and a
  Windows PDB of the age the key conventions keep for Portable PDBs is unparseable. The builder's integration case, two packages
  and 101 foreign rows, failed before the change. Counted once by the builder: 20 symbol packages of much used packages hold 89
  PDBs, all Portable; 36 older packages hold 37 Windows PDBs, none of the refused age. What stays is H-5033: a key is not bound
  to the package whose assembly it names, so whoever pushes a key's file first answers the requests that name no checksum.
- **Module:** Language formats
- **Location:** `internal/formats/nuget/handlers_symbols_serve.go:254-292` (`localSymbol`),
  `internal/meta/postgres/queries/nuget_symbols.sql:78-98` (`NuGetSymbolFiles`),
  `internal/formatdata/nuget/symbols.go:244-298` (`publish`), `internal/formats/nuget/symbols/pdb.go:39-42` (`Key`),
  `internal/formats/nuget/symbols/symbols.go:86-115` (`Validate`)
- **Description:** A symbol file's key is `<file name>/<GUID and age>/<file name>`. The index job takes the GUID
  and the age from the PDB's own bytes and the name from the archive entry (`symbols.go:244-298`, `pdb.go:39-42`).
  `Validate` checks the extension and the 32-byte signature of each entry; nothing binds a PDB to the assembly or to
  the ID of the package it was pushed with. The read statement selects by repository and key across all packages,
  newest version first by sort key, `LIMIT 100`. `localSymbol` serves the first row whose checksum the request's
  `SymbolChecksum` header admits and whose version the caller may read. A request without that header admits every
  row. So the key space is shared by every package of the repository (and by the local members a virtual
  repository asks), while the write is decided per package.
- **Trigger condition:** Two principals hold deploy on different packages of one local NuGet repository. The second
  pushes a symbol package of its own package, at a high version number, that holds a PDB with the file name, GUID
  and age of the first package's PDB (all three are readable from the first package's assembly). (a) A debugger
  that sends no `SymbolChecksum` (Windows PDBs have none; some tools send none) gets the second principal's file for
  the first package's key. (b) With the header, 100 higher versions that hold the key push the genuine row past
  `LIMIT 100`: the key answers 404.
- **Impact:** A writer of one package decides the debug information another package's users load: wrong symbols,
  and source addresses the PDB names (source link) that a debugger may fetch; or the symbols are hidden. The
  package files themselves are not touched. The spec records "the newest version's file is served" for several
  versions of one package (nuget.md, R-NUGET-021) and says nothing of another ID.
- **Fix recommendation:** Bind a key to a package. At index time record the owning package of a key (the first
  package that held it, or the package whose `.nupkg` holds the assembly with that GUID) and refuse or mark a file of
  another ID (`index_error` naming the conflict); in `NuGetSymbolFiles` select the key's rows of the owning package
  only. Apply the checksum filter in the statement, before the limit, so that foreign rows cannot exhaust it.
- **Regression test:** Integration tier in process, package `internal/formatdata/nuget` (the store's tests against
  PostgreSQL): two packages with one-version symbol packages of a few hundred bytes whose PDB stubs share name, GUID
  and age; assert that `SymbolFiles` for the key returns the first package's file only and that the second's index
  ends with the conflict. One more case: 101 rows of a foreign package do not hide the owner's row. Under a second.
- **Dependencies:** R-NUGET-020, R-NUGET-021, R-NUGET-034, Q-NUGET-177. Relates to
  [SR-106](#sr-106) (round 1).

<a id="sr-114"></a>

### SR-114: A version copied out of a remote becomes a local version without the content rules of a publish

- **Severity / CWE:** Low / CWE-424, CWE-345 (insufficient verification of data authenticity)
- **Status:** Confirmed for npm (whole path traced); PyPI, Maven and Cargo confirmed at the fill and copy hooks
- **Fixed:** 2026-12-25, by the change "a version with a file that an upload would refuse is no longer copied out of a remote
  repository into a local one" (package SRL-COPYMARK-1; R-STOR-019, Q-STOR-2210). The remotes of npm, PyPI and Maven mark a file
  whose upload would be refused, and a copy of its version answers `422 upload_would_be_refused`. Unit tests and a case of the
  integration area `npm` hold it. A version copied out of an npm or a Cargo remote still keeps the facts its upstream stated:
  the gap H-5049 of [file-transfer.md](../../security/file-transfer.md).
- **Module:** Language formats
- **Location:** npm: `internal/formats/npm/copy.go:103-157` (`storeCopied`), `copy.go:198-211` (`storedCopy`),
  `internal/formatdata/npm/describe.go:141-254` (`DescribeCached`, `describedRow`), `describe.go:390-416`
  (`cachedRow`), `internal/meta/postgres/queries/npm_local.sql:69-75` (`NPMCopySource`), against the publish at
  `internal/formats/npm/publish.go:115-135`. PyPI: `internal/formats/pypi/remote_fill.go:32-48`,
  `hooks_remote.go:22-106`, `copy.go:245-279`. Maven: `internal/formats/maven/remote_fill.go`, `copy.go:37-93`.
  Cargo: `internal/formats/cargo/hooks_remote.go:32-99`, `copy.go`, against `publish.go:176`.
- **Description:** A publish to a local repository reads the uploaded bytes and refuses what breaks the format's
  content rules. npm: `validateTarball` with the configured limits, `manifest.CheckIdentity`, and
  `manifest.Mismatches` with `npm.publish.manifestConsistency` (default `reject`), so that the served document and
  the tarball agree (npm.md security note: "keeps document and tarball in step"). A remote's fill applies none of
  this, by design: a remote serves what its upstream serves. The row of a cached npm version takes its manifest from
  the upstream document's entry first and from the tarball's `package.json` only when there is no entry; a tarball
  the publish reader refuses still gets a row (`describedRow`, `Scanned` false). The copy hook then makes a local
  version from that row: `NPMCopySource` has no condition on `scanned`, and `storedCopy` stores the row's manifest
  with name, version and digests set by the server. No byte of the tarball is read (R-STOR-019). The local version
  thus serves the upstream's entry (dependencies, `bin`, install scripts, engines) beside a tarball whose
  `package.json` may say otherwise, or a tarball the publish rules refuse. The same shape in the other formats:
  PyPI's `InspectFill` returns no inspection for a file whose metadata the reader refuses or that names another
  project or version, the row is written anyway and the copy takes it; a fetched Maven POM "is read for the
  version's facts and never checked" against its coordinates, which a deploy checks; a Cargo fill takes the index
  line as the version's facts and never reads the `.crate`, which a publish reads against its JSON
  (`cargo_manifest_mismatch`). Go and NuGet fills refuse or write no row for what their inspection refuses, so their
  copies are not affected.
- **Trigger condition:** (a) An upstream publisher ships a version whose registry entry and tarball manifest
  differ; a user with deploy on a local repository copies or promotes it from the remote. (b) A project member who
  may create a remote aims it at a server of their own and copies from it into a local repository they may deploy
  to, which stores what a direct publish of the same bytes is refused for.
- **Impact:** A local repository, the tier a virtual repository prefers and the place promotions end in, holds a
  version that breaks the rules its publishes enforce: a served manifest that hides dependencies or install scripts
  the tarball has (or the reverse), a tarball beyond the publish limits, a PyPI file without readable metadata, a
  POM or crate whose content names other coordinates. Reviews and policies that read the served document see other
  facts than the client installs. The same bytes were readable through the remote before, so nothing new reaches a
  client that used the remote; what is lost is the guarantee of the local class.
- **Fix recommendation:** Let the copy decide as the publish decides on what the source's rows already know, with
  no byte read: npm copies only a version whose row says the publish reader accepted the tarball (`scanned`), stores
  the tarball's `package.json` facts kept at the describe (keep them beside the entry), and applies
  `manifest.Mismatches` with the target's consistency mode to entry against tarball manifest. PyPI refuses a file
  whose source row carries no inspected metadata. Maven and Cargo record at the fill whether the POM or the crate
  named the path's coordinates and refuse the copy of one that did not. State the rule in Q-STOR-741 and in each
  format's copy requirement.
- **Regression test:** Unit tier, one small case per affected format in its own package (bytes of data each,
  milliseconds): npm in `internal/formats/npm` - a `CopySource` whose manifest has a `scripts.install` the tarball
  facts lack is refused with `npm_manifest_mismatch`, and a row with `scanned` false is refused; PyPI, Maven and
  Cargo - a source row marked as not inspected refuses the copy with a conflict.
- **Dependencies:** R-STOR-019, Q-STOR-741, Q-STOR-765, R-NPM-007, Q-NPM-97, R-PYPI-013, R-MVN-025, R-CARGO-007.
  Same class as [SR-112](#sr-112).

<a id="sr-273"></a>

### SR-273: A PyPI upload spools the file before the permission on its project is decided

- **Severity / CWE:** Info / CWE-400
- **Status:** Confirmed (order traced in the handler; Q-PYPI-24 of `docs/spec/formats/pypi.md` records the order
  for the digests only, no gap id was found for the permission)
- **Fixed:** 2026-12-24, by the same change as SR-107 (package SRL-PYPIFORM-1; R-PYPI-009, Q-PYPI-111). A form that names the
  project and the version before its file, as Twine's does, is decided before the file is taken. What stays: a form that sends
  the file first is decided after it, because the upload API does not fix the order.
- **Module:** Language formats
- **Location:** `internal/formats/pypi/upload.go:93` (`handleUpload`), `internal/formats/pypi/upload.go:190`
  (`readPart`, the spool of `content`), `internal/formats/pypi/upload.go:328` (`publish`: `Authorize` at 334,
  `CheckOwnership` at 359)
- **Description:** `handleUpload` reads the whole form first, which spools the `content` part and then reads the
  archive's metadata (`checkForm`, `read`), and only then calls `publish`, where the fine decision on the project
  and its paths and the ownership check run. Only the dispatcher's repository-level `deploy` check precedes the
  spool. Twine writes `name` before `content`, so the decision could be made before the file is taken; npm,
  Cargo, Go and Maven decide before the body (found sound in round 1). The same shape is the recorded gap H-334
  for NuGet, where the ID is inside the package; PyPI's form names the project outside the file.
- **Trigger condition:** a caller with `deploy` on a local PyPI repository whose grant, token scope or the
  project's ownership excludes the named project uploads a file of the repository's upload limit.
- **Impact:** spool space, hashing and one archive pass per refused upload, bounded by the upload limit; no
  disclosure and nothing stored.
- **Fix recommendation:** when `name` (and `version`) arrive before `content`, run `Authorize` on the project and
  `CheckOwnership` before the part is spooled; keep today's order for a form that sends `content` first.
- **Regression test:** package `pypi`, unit tier on the test host: a form with `name` first for a project the
  caller may not deploy answers 403 or 404 with zero bytes handed to the spool (a counting spool). Bytes,
  milliseconds.
- **Dependencies:** [SR-107](#sr-107) (one change of `readForm` serves both); Q-PYPI-24, H-334. First reported as SEC-035.

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-334 (docs/security/nuget-publish.md) | A push is spooled and read in full before the permission on its declared ID is decided; the symbol push follows the same order | Low | `internal/formats/nuget/handlers_publish.go`, `internal/formats/nuget/handlers_symbols.go:76` |
| H-333 (docs/security/nuget-publish.md) | Unlisting is no withdrawal: an unlisted version stays downloadable | Info | `internal/formats/nuget/handlers_delete.go` |
| H-3250 (docs/spec/formats/pypi.md) | A remote's file whose upstream page names no SHA-256 is stored unverified | Low | `internal/formats/pypi/remote.go` (`BeforeArtifact`) |
| H-3252 (docs/spec/formats/pypi.md) | An unclaimed project name is merged from every member of a virtual repository | Low | `internal/formats/pypi/virtual.go` |
| H-4064 (docs/spec/formats/cargo.md) | An unclaimed crate name is merged from every member | Low | `internal/formats/cargo/virtual.go` |
| H-3383 (docs/spec/formats/go.md) | An unclaimed module path is served from every member | Low | `internal/formats/go/handlers_virtual.go` |
| H-3387, H-3388 (docs/spec/formats/go.md) | The checksum database is trusted by its Ed25519 key alone; the tree head is kept per installation | Low (policy, ecosystem-forced) | `internal/formats/go/sumdb.go` |
| H-34 (docs/spec/formats/npm.md) | Forwarding an audit discloses the dependency set that is not withheld to the provider | Low | `internal/formats/npm/handlers_audit.go` |
| H-31 (docs/spec/formats/npm.md) | A trusted-publishing exchange widens what a CI identity may do to the package it is bound to | Low | `internal/formats/npm/trusted_publishing.go` |
| H-3418 (docs/spec/formats/maven.md) | A remote's file without an upstream `.sha1` is stored unchecked; where one exists SHA-1 is the only integrity an upstream gives | Low | `internal/formats/maven/remote.go` (`BeforeArtifact`, `upstreamSum`) |
| H-3455 (docs/spec/formats/maven.md) | A remote's snapshot document is passed as the upstream wrote it and names builds the caller may not read | Low | `internal/formats/maven/handlers_remote.go` (`handleRemoteDocument`, `body = raw`) |
| H-3414 (docs/spec/formats/maven.md) | A Sigstore bundle beside a Maven file is stored and not verified | Info | `internal/formats/maven/signatures.go` (not read) |
| H-4064 (`docs/spec/formats/cargo.md`) | A remote's search answers the upstream's list and `max_version`, which can name a version a delivery rule holds back | Low | `internal/formats/cargo/search.go:144` |
| H-3455 (`docs/spec/formats/maven.md`) | Through a virtual repository too, a remote member's snapshot document is answered as the upstream wrote it | Low | `internal/formats/maven/handlers_virtual.go:316` (`snapshot.document`) |
| H-3261 (`docs/spec/formats/pypi.md`) | The project list of a local repository reads every live file's row, once more per member of a virtual repository | Low | `internal/formats/pypi/handlers_local.go:83`, `handlers_virtual.go:30` |
| H-322 (`docs/spec/architecture.md`) | No whole-request deadline: only a peer that stops moving bytes is cut, which the first finding relies on | Low | `internal/httpserver/server.go:369` |
| Q-GO-46 (`docs/spec/formats/go.md`, a recorded choice, no H id) | A remote's module zip streams to the leading client before it is checked; only the last 64 KiB wait for the check | Info | `internal/formats/go/remote_fill.go:49` |
| Q-SIG-34 (`docs/spec/signatures.md`, a recorded choice, no H id) | A virtual repository's keys document is the union over every enabled member, whatever members the caller may read | Info | `internal/formats/npm/handlers_signatures.go:179` |
| Q-NUGET-84 (docs/spec/formats/nuget.md, recorded choice) | Content of a NuGet remote that no reader takes for a package is cached and served as it came, without rows | Info | `internal/formats/nuget/remote_fill.go:107` (`notAPackage`) |
| Q-VULN-19, Q-VULN-71 (docs/spec/vulnerability-scanning.md, recorded choice) | The local audit's notice and the NuGet vulnerability page tell a reader which names the installation treats as internal; refused only on the cache view and on endpoints with rules | Low | `internal/formats/npm/handlers_audit_local.go:75`, `internal/formats/nuget/vuln_documents.go:98-114` |
| docs/spec/formats/npm.md, "a part of a document is the document" (recorded choice) | A path pattern narrows documents and files, not the versions inside a document the caller may read | Info | `internal/formats/npm/handlers_document.go` (`authorizeRead`), `internal/formats/nuget/documents.go:57` |
| Q-NUGET-76 | A v2 `Packages()` query without an ID reads up to 200,000 versions per request within the scan budget | Info | `internal/formats/nuget/v2_store.go` (`readAll`, `take`) |
| Q-NUGET-237 | One ID's v2 feed costs up to 1024 upstream requests and 32 MiB | Info | `internal/formats/nuget/remote_v2.go:204`, `internal/formats/nuget/virtual_remote.go:46` |
| H-337 (docs/security/nuget-remote.md) | The registration of a remote is what the upstream says, not what the package declares; `projectUrl`, `licenseUrl`, `iconUrl` and the declared `id` are passed as the upstream wrote them | Low | `internal/formats/nuget/remote/catalog.go:73` (`Convert`) |
| H-3252 (docs/spec/formats/pypi.md) | An unclaimed project name is merged from every member of a virtual repository, first member per file name | Low | `internal/formats/pypi/virtual.go:229` (`mergeFiles`) |
| H-2230 | The icon and the licence file of a NuGet package are read for the screen without the checks of a download | Low | `docs/security/nuget-package-facts.md:37` |
| H-3575 | Vulnerability pages of an upstream are passed on without narrowing by claims | Low | `docs/security/nuget-remote.md:241`, `internal/formats/nuget/vuln_upstream.go` |
| H-337 | `projectUrl`, `iconUrl` and `licenseUrl` of a forwarded search hit pass as the upstream sent them | Low | `internal/formats/nuget/search_remote.go:561-565` |
| Q-NPM-97 | A copied npm version keeps the source's publisher in `_npmUser` (recorded choice) | Info | `internal/formats/npm/copy.go:203-209` |
| Q-MVN-53 | On a rules endpoint the group level answers alone where no artifact is named | Info | `internal/formats/maven/exposure.go:24-39` |
| R-NUGET-021 (text) | For a key several versions hold, the newest version's file is served; the half of the symbol finding that is recorded | Info | `docs/spec/formats/nuget.md:2001-2006` |

## Checked and found sound

| Defence | Where |
|---|---|
| Every route of kind Download, Metadata, Computed and Volatile is wrapped: `nosniff`, CSP `sandbox; default-src 'none'`, CORP, attachment for downloads; a client- or upstream-chosen media type cannot run script on Quader's origin (the comment in `auditHeaders` that a volatile route has no wrapper is stale) | `internal/formats/serve.go`, `internal/httpserver/content/content.go` |
| An upstream-named URL is fetched only for http/https and a host the upstream client allows, never https to http; recorded URL maps drop userinfo and fragment | `internal/proxy/fetch.go` (`buildRequest`), `internal/proxy/upstream/client.go` (`Allowed`), `internal/proxy/metadata.go` (`recordMappings`) |
| Formats build links through `Host.Links`, which reads the request's resolved base and not the Host header (the resolution itself is central and was not reviewed here) | `internal/formathost/links.go`, `internal/formats/nuget/handlers_registration.go` |
| PyPI: normalized names, file-name and version grammar in the matchers; HTML index escaped; digests only as valid hex; upload digest compared in constant time; publish authorizes file and companion paths, ownership, name taken, shadow check; remote file bound to the page's SHA-256; every upstream URL rewritten to a relative Quader URL | `internal/formats/pypi/routes.go`, `names/names.go`, `dist/filename.go`, `index/index.go`, `upload.go`, `remote.go`, `handlers_remote.go` |
| Cargo: crates.io name rules and canonical index path; publish frame bounded, JSON head at most 2 MiB, deploy and ownership before the body is spooled; crate archive walked by the shared bounded reader (trailing data refused, entries below `<name>-<version>/`); remote `.crate` bound to the index line's cksum; `dl` of the upstream config through the engine's allow-list; yank and owners authorized | `internal/formats/cargo/publish.go`, `names/names.go`, `index/publish.go`, `crate/crate.go`, `remote.go`, `discovery.go`, `yank.go`, `owners.go` |
| Go: module paths and versions by x/mod's rules incl. `!` escaping and the case-confusion refusal; publish authorizes zip and mod paths and ownership before the body; zip bounds (size, entries, ratio); `.mod`/`.zip`/`.info`/list reads authorized on every class; sumdb answers verified by x/mod's client, private module lookups answered without an upstream request | `internal/formats/go/routes.go`, `modpath/modpath.go`, `upload.go`, `modzip/modzip.go`, `handlers_local.go`, `handlers_remote.go`, `handlers_virtual.go`, `sumdb.go`, `relay.go` |
| npm: names decoded once per segment, no `%`, `\`, control bytes or dot segments; publish authorizes and checks ownership before the body, body capped, streaming scanner limits, `dist.integrity`/`shasum` checked against the spooled bytes, tarball and sigstore paths decided; dist-tag, deprecate and unpublish authorized with the claim under the row lock; login, whoami and logout disclose no account; audit names withheld for local, claimed, pinned and unreadable packages, body bounded incl. gzip; remote tarball URLs rewritten below the serving registry | `internal/formats/npm/match.go`, `name/name.go`, `publish.go`, `publish/request.go`, `publish/scan.go`, `handlers_disttags.go`, `handlers_deprecate.go`, `handlers_unpublish.go`, `handlers_login.go`, `handlers_audit.go`, `remote/rewrite.go` |
| npm tarball validation: compressed and inflated bounds, total ratio, entry count, gzip header guard, single gzip member, no data after the archive | `internal/formats/npm/tarball/tarball.go` (`Validate`, lines 1-330) |
| npm external dependencies: the hand-over serves only a key the virtual repository's settings name, and the dispatcher decides the caller's read of that repository again; rewritten specs must round-trip to the same upstream path | `internal/formats/npm/external.go`, `internal/formats/handover.go` |
| Maven: layout parser admits only letters, digits and `. _ + -` per segment, no `.`/`..` artifact, no dot in a group segment, version without a trailing dot, names at most 255 bytes, `.index`/`.meta` refused; segments decoded once and a decoded slash refused; deploy authorizes the path and ownership before the body is spooled; a checksum file's deploy is authorized on its file's path, body at most 4096 bytes; a client's maven-metadata.xml is authorized, bounded to 4 MiB and discarded; a stored path never takes other bytes; reads of files, documents and snapshot names authorized per path on local and remote; documents list only files the caller may read | `internal/formats/maven2/layout/layout.go`, `maven2/version/version.go`, `internal/formats/maven/routes.go`, `upload.go`, `handlers_local.go`, `handlers_remote.go`, `documents.go` (lines 1-200), `internal/formathost/sidecars.go` |
| Maven XML: POM and upstream metadata read within `untrusted` bounds (size, shared XML rules), property interpolation bounded by steps, depth and resolved bytes, cycles refused; upstream metadata values that are no version or build stamp are dropped | `internal/formats/maven/pom/pom.go` (lines 100-354), `metadata/read.go` |
| NuGet: ID, version and file normalization in `Match`; delete and relist authorized with the claim; push authorizes nupkg and nuspec paths, ownership, tombstones; symbol push authorizes the snupkg path and ownership before the version is looked up; symbol keys validated and cache paths keyed by checksums; local symbol reads authorized per version | `internal/formats/nuget/match.go`, `id/id.go`, `paths.go`, `handlers_delete.go`, `publish.go`, `handlers_symbols.go`, `handlers_symbols_serve.go` |
| NuGet archive reading: entry count, central directory size, per-entry and total read bounds, ratio, a 30 s deadline, duplicate folded names refused, a second parse of the central directory must agree with archive/zip | `internal/formats/nuget/nupkg/nupkg.go`, `nupkg/limits.go` |
| NuGet OData: `$filter` at most 4096 bytes and 32 levels, `$top` at most 6000; an upstream feed bounded by bytes, entries, depth and properties | `internal/formats/nuget/odata/filter.go`, `odata/query.go`, `odata/read.go` (bounds only) |
| NuGet remote search: read scope, withheld queries not forwarded, results filtered per caller (first 200 lines) | `internal/formats/nuget/search_remote.go` |
| formatdata: no SQL text built from input; full-text queries built from folded words of letters, digits and marks only | `internal/formatdata/nuget/search.go`, `search_fold.go`, `internal/textfold/textfold.go`, grep over `internal/formatdata/npm` and `internal/formatdata/nuget` |
| Version immutability: same bytes are a retry, other bytes are refused, a removed version's number or path stays taken (tombstones), re-checked in the commit under the package row lock | pypi `upload.go`, cargo `publish.go`, go `upload.go`, npm `publish.go`, nuget `publish.go`, maven `upload.go` (`held`) |
| NuGet remote documents and files: `Authorize` on the canonical path, the endpoint's view and the delivery rules before the stored documents are read or the upstream is asked; rendition keys carry endpoint, exposure fingerprint, base URL and the stored digests | `internal/formats/nuget/handlers_remote.go` |
| NuGet virtual documents, files and embedded files: `Authorize` on the virtual repository first; members come from the plan, which decides each member's read on the member's own coordinate (`MemberUsableOn`); the merge fingerprint hashes the merged bytes and the plan | `internal/formats/nuget/handlers_virtual.go`, `handlers_embedded.go`, `internal/virtual/engine.go:163-212`, `internal/virtual/metadata.go:309` |
| NuGet embedded files: served only as PNG or JPEG by magic bytes or as UTF-8 text with a fixed type, at most 1 MiB, after the three checks of the package's download | `internal/formats/nuget/handlers_embedded.go` |
| NuGet v2 feed: every query that reads one ID authorizes as the v3 registration does; an unreadable ID is an ID without versions; XML is written through `xml.EscapeText` and addresses through `url.PathEscape` | `internal/formats/nuget/handlers_v2.go`, `handlers_v2_remote.go`, `handlers_v2_virtual.go`, `odata/write.go` |
| NuGet archive scan: end record found once (a second signature refused), zip64 fields range-checked, entry count, central-directory size, name bytes, declared total, local header names compared, overlap refused | `internal/formats/nuget/nupkg/scan.go` |
| NuGet entry names: UTF-8, no control bytes, backslash folded, one percent-decoding checked beside the raw form, no absolute, drive, empty, dot or trailing-dot segment; file list kept within 20 names of 256 bytes | `internal/formats/nuget/nupkg/names.go`, `nupkg/contents.go` |
| NuGet upstream documents: gzip inflation bounded, at most 512 pages and 32,768 leaves, `ContentURL` (absolute http/https, no userinfo, fragment dropped) for every upstream-named address, pass-through of deprecation and advisories scrubbed of addresses and `@` members | `internal/formats/nuget/remote/documents.go`, `remote/passthrough.go`, `remote/vulnerabilities.go`, `vuln_upstream.go` (lines 40-130) |
| NuGet forwarded search: not forwarded when a term is a name the claims keep away, when forwarding is off, on the cache view and for a caller who may not fill | `internal/formats/nuget/search_remote.go` (`mayForward`) |
| PDB identification: fixed-size reads, stream count at most 64, directory at most 64 MiB, every offset checked against the file's size | `internal/formats/nuget/symbols/pdb.go` (lines 1-260) |
| npm remote and virtual reads: document, version document, tarball and attestations authorize before the engine is called; the README is keyed by the caller's wiki answer; the private member that names the README's member is not taken from an upstream document (fixed list of top-level members in a merge) | `internal/formats/npm/handlers_remote.go`, `handlers_virtual.go`, `handlers_document.go` (lines 1-200), `handlers_tarball.go`, `handlers_signatures.go`, `merge/merge.go` |
| npm remote tarball integrity: the strongest digest of `dist.integrity` the spool computes, `shasum` only without one, an integrity of sha384 alone refused; a tarball that is not cached waits for a current document | `internal/formats/npm/remote.go` (`BeforeArtifactWith`, `announcedDigests`) |
| npm deploy through `/files/`: the package of the path is authorized and its ownership asked before the body, the tarball must name the path it was sent to, and `publishVersion` authorizes the tarball and bundle paths again; any other raw commit is refused in `OnCommit` | `internal/formats/npm/deploy.go`, `publish.go:178-190`, `hooks.go:66-80` |
| npm tarball entries: one first component, clean relative UTF-8 names without backslash or control bytes, only files, folders and links, no sparse file, links held inside the package lexically and against link chains, case twins of `package.json` refused, bookkeeping capped | `internal/formats/npm/tarball/tarball.go` (lines 330-710) |
| npm trusted-publishing exchange: name held to the rules of a new name before the exchange, the token decision is the core's, every answer `no-store`; whoami and ping answer an authenticated subject only | `internal/formats/npm/trusted_publishing.go`, `handlers_identity.go` |
| npm range parsing bounded to 4096 bytes | `internal/formats/npm/semver/range.go:15,56` |
| PyPI pages: a local page lists only files `PathsAllowed` admits; a virtual page filters each file in the member it comes from; a virtual provenance is taken from the member the page takes the file from and decided on its path there; yank needs deploy and the ownership claim under the package lock | `internal/formats/pypi/handlers_local.go`, `handlers_virtual.go`, `yank.go` |
| PyPI upstream page: HTML read by tokenizer, hashes kept only as 64 hex digits, a file kept only when its name parses as a distribution of the project and holds no slash; the URL map takes resolved absolute URLs, the served page only relative Quader URLs | `internal/formats/pypi/index/parse.go`, `remote.go` (lines 177-330) |
| PyPI core metadata: one metadata file at the archive's top, entries outside the archive refused, 4 MiB and 64 KiB line bounds, name and version must agree with the file name, continuation lines joined once | `internal/formats/pypi/dist/metadata.go` |
| Cargo remote index: each upstream line must parse within bounds, name the crate, a SemVer version and a 64-hex cksum; the read is authorized on the index path and each line kept only when its `.crate` is readable; removal hooks lock the package rows in name order | `internal/formats/cargo/remote_index.go`, `index/line.go`, `delete.go` |
| Cargo search results: filtered per caller (`readable`, `PathsAllowed`), a virtual repository asks only members the read scope admits and drops names the claims keep from a member; the upstream answer bounded to 4 MiB; `api` of the upstream's config held to absolute http/https without userinfo and sent through the client's host rule | `internal/formats/cargo/search.go`, `search_virtual.go`, `discovery.go` (lines 60-90), `internal/proxy/query.go:164` |
| Go remote integrity: a fetched zip or `.mod` is stored only when its `h1:` equals the verified record or the plan looked the version up; a version the plan should look up and did not is refused; a stored file the database contradicts is not served | `internal/formats/go/verify.go`, `remote_fill.go` |
| Maven virtual reads: every handler authorizes on the virtual repository; versions, builds and checksum files are decided in the member they come from (plan on the file's path, `PathsAllowed` on the member request); the build a base-version name resolves to is authorized on its own path | `internal/formats/maven/handlers_virtual.go` |
| Maven base-version deploy: deploy authorized on the name and on the stamped path, the build chosen again under the package lock, a base-version checksum declared only on the caller's own stamped build and authorized again by the host | `internal/formats/maven/stamp.go`, `upload.go:40-103`, `internal/formathost/sidecars.go:20-61` |
| JAR and `.asc` reading: through the bounded zip reader, descriptor at most 1 MiB through the shared XML rules, eight bytes of at most 64 classes, at most 16 signatures named per `.asc` | `internal/formats/maven/jar/jar.go`, `signatures.go` |
| formatdata: no statement text built from input besides the full-text query round 1 read; a fill's version rows are written by one array statement | grep over `internal/formatdata/npm`, `internal/formatdata/nuget`; `internal/formatdata/npm/remote.go` (lines 1-121) |
| NuGet `.nuspec`: 1 MiB and depth 64, UTF-8 or UTF-16 with a matching declaration only, a DOCTYPE refused (no entities), one root, duplicates of `metadata`, `id`, `version`, `license`, `dependencies`, `packageTypes` refused, Chocolatey addresses held to absolute http/https | `internal/formats/nuget/nuspec/nuspec.go` |
| NuGet metadata links are links in the web UI only for http/https | `web/src/app/features/packages/package-links.ts` (`safeHttpUrl`) |
| OData `$filter`: 4096 bytes, 32 parentheses, closed sets of properties, operators and functions, evaluated in Go on rows and never sent as text; query parameters by allow-list, duplicates refused, `$top` and `$skip` bounded | `internal/formats/nuget/odata/filter.go`, `internal/formats/nuget/odata/query.go` |
| OData feed reader for an upstream's v2 answer: strict decoder, depth 32, DTD and processing instructions refused, entries and properties per entry bounded | `internal/formats/nuget/odata/read.go` |
| NuGet service index of an upstream: 64 KiB, resource addresses absolute http/https with a host and without user info, README template checked when expanded | `internal/formats/nuget/remote/discovery.go` |
| NuGet v2 feed of an upstream: 32 MiB and 1024 pages per ID, entries of another ID dropped, content and next addresses through `ContentURL`, a SHA-512 kept only at 64 bytes and bound to the fill | `internal/formats/nuget/remote/v2feed.go`, `internal/formats/nuget/remote_v2.go` (`BeforeArtifact`) |
| NuGet remote requests are built from the service index and the canonical path only; every document kind is validated and bounded before it is stored; a package's declared ID and version are held to the path | `internal/formats/nuget/remote.go` (`parseTarget`, `UpstreamRequest`, `PrepareFill`), `internal/formats/nuget/remote_fill.go` (`InspectFill`) |
| NuGet registration and version list of an upstream: byte budget over index and pages, at most `MaxLeaves` versions, a version that does not parse left out, `deprecation` and `vulnerabilities` without `@id`/`@type` | `internal/formats/nuget/remote/budget.go:71`, `internal/formats/nuget/remote/versionlist.go:13`, `internal/formats/nuget/remote/catalog.go`, `internal/formats/nuget/remote/passthrough.go` |
| NuGet registration renderer: every address from `Feed` with `url.PathEscape`; no key of a passed-through member can equal a rendered key byte for byte | `internal/formats/nuget/registration/registration.go` |
| NuGet virtual merge: per version the best tier then the member order; a restricted caller gets a remote member's cached versions and stored pages only; delivery rules per member | `internal/formats/nuget/merge/merge.go:139` (`Do`), `internal/formats/nuget/virtual_remote.go`, `internal/formats/nuget/held.go` |
| NuGet search (v3, v2, autocomplete): query and term bounds, a scan budget shared by the members, read scope, patterns, delivery, exposure and claims decided per version before counting; a forwarded search is not sent for a withheld name and its answers pass the same checks | `internal/formats/nuget/handlers_search.go`, `internal/formats/nuget/search_virtual.go`, `internal/formats/nuget/search_v2.go`, `internal/formats/nuget/v2_store.go`, `internal/formats/nuget/search_autocomplete.go:25`, `internal/formats/nuget/search/params.go` |
| NuGet documents: `Authorize` on the canonical document path before any lookup; the rendition key holds repository, revision, base URL, endpoint and exposure fingerprint | `internal/formats/nuget/documents.go` |
| NuGet vulnerability pages: internal names withheld, refused on the cache view and on endpoints with rules, the merged index bounded | `internal/formats/nuget/vuln_documents.go`, `internal/formats/nuget/vuln_upstream.go:125-363` |
| Portable PDB (MSF) reading: directory, stream count and every range checked against the file size | `internal/formats/nuget/symbols/pdb.go:150-351` |
| NuGet signature detection reads `.signature.p7s` within `MaxSignatureRaw`, at most 8 countersignatures, and decides nothing (a role hint only) | `internal/formats/nuget/signatures.go:91`, `:149` |
| Every NuGet write route is for the local class with the API key | `internal/formats/nuget/routes.go` |
| npm search: terms, size, offset and scan bounded; exposure, delivery, patterns, claims and the per-row read decided before counting; a hidden version's text decides no hit | `internal/formats/npm/search.go` |
| npm publish scanner: metadata budget, key and string bounds, depth, duplicate members and attachments refused, base64 streamed under `MaxDecoded` | `internal/formats/npm/publish/scan.go:130-759` |
| npm local audit: 500 versions per name and 200,000 in all, header value without CR/LF, internal names withheld | `internal/formats/npm/handlers_audit_local.go` |
| npm package document: read authorized before any lookup, rendition keyed by endpoint and exposure, a document for a write never cached; server fields replace the client's, `dist.tarball`, signatures and attestations set at render time | `internal/formats/npm/handlers_document.go:60-366`, `internal/formats/npm/manifest/stored.go`, `internal/formats/npm/document/document.go:202-228` |
| npm deprecate: deploy and claim under the package lock, per-version `Authorize`, `_rev` check, message bounded | `internal/formats/npm/handlers_deprecate.go`, `internal/formats/npm/deprecation.go` |
| npm commit hook accepts a publish, a sigstore bundle or a fill and refuses a raw upload | `internal/formats/npm/hooks.go:1-140` |
| npm ranges: 4096 bytes, RE2 expressions compiled once; manifest normalization linear in the bounded metadata | `internal/formats/npm/semver/range.go:15`, `:55`, `internal/formats/npm/semver/tokens.go:92`, `internal/formats/npm/manifest/steps.go:1-200` |
| npm signature detection: documents read under the default bound, at most `maxAttestations` bundles and `maxRegistrySignatures` per version, each within `MaxSignatureRaw`; attestation paths parsed with the name and version rules | `internal/formats/npm/signatures.go:60-329` |
| npm stored document read back as a stream under `maxDocumentBytes`, a tarball re-read through `tarball.Validate`; no statement text built from input | `internal/formatdata/npm/describe.go:255-458` |
| PyPI commit hook accepts an upload, a companion or a fill; the name is re-checked under the package lock; `Claim` in the commit | `internal/formats/pypi/hooks.go`, `internal/formats/pypi/hooks_remote.go` |
| PyPI attestations and provenance: bounded objects, checked by the host against the spooled SHA-256, stored only when the check passed; detection bounded | `internal/formats/pypi/attestations.go`, `internal/formats/pypi/signatures.go`, `internal/formats/pypi/signatures_fetch.go` |
| PyPI remote yank follows the stored page for held files only, under the package lock, and records no event | `internal/formats/pypi/remote_yank.go:28`, `:45` |
| PyPI project list of an upstream: JSON by token or HTML by tokenizer, the API major version checked, names taken as text and passed on, nothing evaluated | `internal/formats/pypi/index/list.go:38`, `:105` |
| PyPI content negotiation: closed list of offers, q values outside 0..1 count as 0 | `internal/formats/pypi/index/negotiate.go` |
| PyPI virtual merge: file names that parse for the project only, delivery rules per remote member, a restricted caller gets cached versions only, member order decides a file name | `internal/formats/pypi/virtual.go:205`, `:229` |
| PyPI redirect `Location` built from the validated and normalized name after `Authorize` | `internal/formats/pypi/routes.go:120-315`, `internal/formats/pypi/names/names.go` |
| Go `go.mod` reading (16 MiB, lax parser), zip checks (module line, case-fold and duplicate refusal, bounded reader), publish and delete hooks, copy re-checking the h1 hashes and version-once | `internal/formats/go/gomodfile/gomodfile.go`, `internal/formats/go/modzip/modzip.go:325-544`, `internal/formats/go/delete.go`, `internal/formats/go/hooks.go`, `internal/formats/go/copy.go` |
| Go remote: only protocol paths reach the upstream, addresses built from the upstream URL and the parsed path, a `.info` held to the module's version rules and to the asked version, documents within 1 MiB | `internal/formats/go/remote.go:133`, `:161` |
| Cargo manifest pre-scan (depth, key parts, total key path) before the TOML decoder | `internal/formats/cargo/crate/tomlscan.go`, `internal/formats/cargo/crate/manifest.go` |
| Cargo owners routes answer 403, `me` redirects to the installation's own page; a crate download is authorized before the class is looked at | `internal/formats/cargo/owners.go`, `internal/formats/cargo/handlers_local.go:18` |
| Cargo virtual index: authorized, then per member readable; at most three spellings of a name are merged | `internal/formats/cargo/virtual.go:1-330`, `internal/formats/cargo/catalogue.go:173` |
| Version strings are bounded before parsing in every format | `internal/formats/cargo/semver/version.go:36`, `internal/formats/cargo/semver/req.go:53`, `internal/formats/pypi/pep440/version.go:70`, `internal/formats/pypi/pep440/specifier.go:55`, `internal/formats/go/version/version.go:40`, `internal/formats/maven2/version/version.go:35` |
| Maven base-version deploy authorizes the name path and the stamped path and re-chooses the build under the package lock; the commit hook accepts an upload or a fill, refuses replaced bytes, claims in the commit | `internal/formats/maven/stamp.go`, `internal/formats/maven/hooks.go`, `internal/formats/maven/remote_fill.go` |
| Maven virtual metadata: each version from the first member in order, remote parts filtered by version rules, version policy, delivery rules and, for a restricted caller, the cache | `internal/formats/maven/virtual.go` |
| Maven metadata writer escapes text and refuses non-XML characters; plugin names and goal prefixes are validated before they are written | `internal/formats/maven/metadata/metadata.go:1-120`, `:225-353`, `internal/formats/maven/documents.go:200-320`, `internal/formats/maven/facts.go:47` |
| Every publish of the scope's formats asks `ShadowCheck`; copies are checked centrally | `internal/formats/pypi/upload.go:453`, `internal/formats/go/upload.go:370`, `internal/formats/cargo/publish.go:269`, `internal/formats/maven/upload.go:312`, `internal/formats/nuget/handlers_publish.go:211`, `internal/formats/npm/publish.go:433` |
| Regular expressions in scope are Go RE2; redirects in scope are the two named above | grep over `internal/formats/{npm,pypi,cargo,go,maven,maven2,nuget}` |
| NuGet flat container: read decided on package, version and path; hidden versions 404; media type fixed | `internal/formats/nuget/handlers_flat.go` |
| NuGet commit hook accepts only a push, the nuspec, a symbol commit or a fill; version and tombstone under the package lock; claim and shadow check in the commit | `internal/formats/nuget/hooks.go` |
| NuGet copy: local target only, ID validated, tombstone verdict, claim as the caller, a remote's unread package has no row to copy | `internal/formats/nuget/copy.go` |
| NuGet removal writes the tombstone, refuses a generated file of a staying version, cascades PDBs; restore clears it | `internal/formats/nuget/hooks_remove.go` |
| NuGet deprecation: local class only, closed reason set, message at most 1024 characters, alternate validated, deploy and claim under the lock | `internal/formats/nuget/deprecation.go`, `internal/api/v1/deprecation_api.go:95-108` |
| NuGet exposure, delivery and serve check fail closed (no row or tombstone is 404) | `internal/formats/nuget/exposure.go`, `delivery.go`, `servecheck.go` |
| NuGet service index is built from the configured links, not the Host header; rules endpoints advertise no publish | `internal/formats/nuget/index.go` |
| NuGet virtual documents: read decided first, rendition key holds endpoint, exposure fingerprint and merge fingerprint; partial merges not cached; body bound | `internal/formats/nuget/handlers_virtual.go`, `virtual.go` |
| NuGet forwarded search: answer bound 8 MiB, typed hits carry no unknown member, filtered by patterns, delivery rules, claims and read scope | `internal/formats/nuget/search_remote.go:195-622` |
| NuGet symbol package content: allowed extensions and a signature sniff of each PDB; index job with archive limits and a spool budget | `internal/formats/nuget/symbols/symbols.go`, `internal/formatdata/nuget/symbols.go` |
| NuGet archive head and stream reads hold the declared ratio before inflating; CRC and length at the end | `internal/formats/nuget/nupkg/head.go` |
| NuGet mirror feed, listing and plan: addresses through the engine's host rules, page and byte budgets, cursors validated, IDs through the scope | `internal/formats/nuget/mirror.go`, `mirror_feed.go`, `mirror_listing.go`, `mirror_plan.go` |
| NuGet upstream vulnerability pages: names validated, digests hex-checked | `internal/formats/nuget/vuln_upstream.go:1-128` |
| NuGet advisory adapter validates names and versions; registration vulnerabilities come from Quader's data, internal names list none | `internal/formats/nuget/vuln.go` |
| NuGet describe job and v2 catalogue: one byte budget for index and pages, page count bound, entry bound 2 MiB, all reads through the engine | `internal/formats/nuget/remote_describe.go`, `catalogue_v2.go:205-346`, `catalogue_about.go:90-130` |
| NuGet reindex: stored packages re-read through the push's reader, refusals counted, rewrites in one transaction; embedded files bounded | `internal/formatdata/nuget/reparse.go`, `symbols_reindex.go`, `embedded.go`, `nuspec_job.go:60-240`, `nuspec_now.go` |
| Journal replay entries are claims: strings bounded, digest shape checked, local repository of the format only, nothing granted or stored | `internal/formatdata/npm/journal_replay.go:54-115`, `internal/formatdata/nuget/journal_replay.go:52-100` |
| npm commit, claim, removal and restore hooks; README gated by the wiki's read rule | `internal/formats/npm/hooks.go:130-295`, `hooks_remove.go`, `wiki.go` |
| npm lookup and remote documents: read scope, exposure, delivery rules and claims; held versions fingerprinted | `internal/formats/npm/lookup.go`, `handlers_remote.go:230-462`, `exposure.go`, `delivery.go` |
| npm mirror: replication host fixed, names normalized and admitted by the scope; plan keeps canonical versions only | `internal/formats/npm/mirror.go`, `mirror_feed.go`, `mirror_plan.go` |
| npm catalogue: search text 2 to 64 characters, query escaped, hit names parsed, scope validated, replication host fixed | `internal/formats/npm/catalogue.go`, `catalogue_about.go`, `catalogue_read.go` |
| npm manifest comparison normalizes both sides; identity of the tarball always enforced at publish | `internal/formats/npm/manifest/compare.go`, `publish.go:115-135` |
| npm store: publish checks tombstone and name fold; search columns cleaned and bounded; reindex verifies SHA-512 before it trusts a tarball | `internal/formatdata/npm/store.go`, `search.go:30-180`, `reindex.go:317-424` |
| Cargo hooks, copy (cksum of the lead equals the line's, claim), index, filter, virtual merge, exposure | `internal/formats/cargo/hooks.go`, `copy.go`, `index.go`, `filter.go`, `virtual.go:325-455`, `exposure.go` |
| Cargo and Go mirrors: names from literal include patterns only, validated and admitted by the scope | `internal/formats/cargo/mirror.go`, `internal/formats/go/mirror.go` |
| Go version list of an upstream: size bound, UTF-8 and NUL check, every line a canonical version of the module | `internal/formats/go/upstream_versions.go` |
| Go virtual, filter and exposure (ranges at most 256 bytes) | `internal/formats/go/virtual.go`, `filter.go`, `exposure.go` |
| Maven removal hooks, exposure per coordinate, mirror, catalogue (documents through the engine, reader limits) | `internal/formats/maven/hooks_remove.go`, `exposure.go`, `mirror.go:40-213`, `catalogue.go`, `catalogue_read.go` |
| Maven metadata writer checks coordinates, versions and classifier text before it writes XML | `internal/formats/maven/metadata/metadata.go:120-225` |
| PyPI copy refuses a file of another project or version and a file without a live source row; name collisions by digest | `internal/formats/pypi/copy.go:135-440` |
| Lookup texts of all formats: linear-time expressions, names validated by the format's own rule before use | `internal/formats/*/catalogue_read.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/formatdata/nuget/store.go`, `copy.go`, `v2.go`, `read.go`, `view.go`, `describe.go`, `restore_purge.go`, `journal_replay.go:100-234`, `nuspec_job.go:1-60` | Data port: statement wrappers over validated values; time went to hooks, copies and jobs that parse bytes |
| `internal/formatdata/npm/reindex.go` outside 317-424, `journal_replay.go:116-255`, `read.go`, `view.go`, `lookup.go`, `restore_purge.go`, `dependencies.go`, `runtimes.go`, `remote.go:121-240`, `search.go:180-end` | Same |
| `internal/formats/nuget/catalogue.go` and `catalogue_v2.go:1-205` (grep of the upstream reads only), `catalogue_read.go`, `catalogue_about.go:1-90`, `view*.go`, `document/document.go`, `description.go`, `registration/metadata.go`, `version/`, `rows/`, `search/autocomplete.go`, `search/document.go`, `id/tokens.go`, `settings.go`, `setup.go`, `vuln_upstream.go` (round 3 read 125-363) | Renderers, UI adapters and bounded parsers |
| `internal/formats/npm/manifest/steps.go:200-429`, `manifest/keywords.go`, `manifest.go`, `repository.go`, `version.go`, `semver/range.go:330-615`, `semver/tag.go`, `tokens.go`, `version.go`, `document/` outside 202-228, `tags.go`, `rows/`, `view.go`, `signatures.go:1-60`, `settings.go`, `rev.go`, `paths.go` | Parsers whose length bounds earlier rounds checked; internals not read line by line |
| `internal/formats/pypi/pep440/` beyond the bounds, `facts.go`, `store.go`, `view.go`, `mirror.go:1-60`, `text.go`, `catalogue.go` (grep only) | Same |
| `internal/formats/cargo/semver/` beyond the bounds, `view.go`, `catalogue.go` outside 161-205 (grep only), `config.go`, `signatures.go` | Same |
| `internal/formats/go/version/version.go` beyond the bound, `settings.go`, `catalogue.go` (grep only), `view.go` | Same |
| `internal/formats/maven/facts.go` beyond 47, `metadata/metadata.go:1-120` and `225-353`, `mirror.go:1-40`, `view.go`, `setup.go`; `internal/formats/maven2/version/generic.go`, `sortkey.go` | Same |
| Body text of `docs/security/npm.md` and `docs/security/nuget-*.md` outside the gap sections | Read for gaps only |
| What Visual Studio, WinDbg and `dotnet-symbol` verify of a served PDB without `SymbolChecksum` | Client behaviour, outside the repository (H-2855 says the clients were not run) |
| The copy engine `internal/items/copy.go` and `internal/formathost/copy.go` beyond the fields grepped; the byte default of `discover.Upstream.Get` with a limit of 0 (npm catalogue search) | Other modules |

## Notes

**Round 1.**

- Not opened, as the task says: `docs/projektplan/SECURITY_REPORT.md`.
- No command changed the repository; nothing was built or run.
- Two lesser observations, below a finding: the PyPI upload form counts neither parts nor repeated known
  fields (`internal/formats/pypi/upload.go`, `readForm`); memory stays bounded and only the stream's length is
  open. The Go sumdb relay passes any `tile/` path without `..` to the database's host
  (`internal/formats/go/relay.go`); the host is fixed and the answer is verified by the client.
- The first finding touches a recorded choice (Q-NPM-30); the fix keeps the choice and only bounds the keys.
- The second finding's part (b) overlaps the stated repository-level permission of upstream symbol files
  (R-NUGET-013); part (a), the claim refusal, is the core and contradicts R-REPO-025 step 2 and R-NUGET-022.

**Round 2.**

- Task A: SEC-033, SEC-034 and SEC-035 hold in today's tree; each is a finding above with today's lines.
- A flaw in code an earlier round called sound: round 1 lists `remote/rewrite.go` under "remote tarball URLs
  rewritten below the serving registry" (true for the host) and Cargo's `search.go` under what it did not read;
  the third finding qualifies the first (the path below the registry is upstream-shaped), the fifth is new.
  The earlier report's row "Reads and lists filtered per caller ... search included" is not contradicted: the
  Cargo finding is about the question sent upstream, not the answer.
- The fourth finding is a Suspicion on purpose: the missing count bound is read, the damage figures are not
  measured. A measurement (one generated document, one fill, heap and rows) belongs to the fixing session.
- Lesser observations, below a finding: `MetadataPath`'s upstream address is the file's URL with `.metadata`
  appended as text, so a file URL with a query gets the suffix in its query
  (`internal/formats/pypi/remote.go:221`); a functional miss, the fetch stays host-checked. An npm tarball is
  served `private, max-age=31536000, immutable` (`handlers_tarball.go:15`), so a client keeps it after a
  takedown (H-33 covers the takedown delay). The Maven base-version deploy keys a build by `rq.Subject.ID`
  (`stamp.go:94`, `:133`); whether an anonymous deploy can share one build between callers depends on what
  that id is for the anonymous subject, which was not read.
- No command changed the repository; nothing was built or run.

**Round 3.**

- Round 3 was the coverage round. It read what round 2 listed as unread, security-relevant files first, and
  found one new flaw. No code an earlier round called sound was found flawed.
- Earlier findings are not repeated. One more instance of an earlier one was met:
  `detectRegistrySignatures` (`internal/formats/npm/signatures.go:130`) yields up to
  `maxRegistrySignatures` candidates for every version of an upstream document without a bound on the
  versions, the same shape as
  [SR-109](#sr-109).
- The finding above touches a documented behaviour: `docs/security/nuget-remote.md` says an unknown member
  is kept "only when it holds no string that looks like an `http` or `https` address". The test is as
  documented; what is not documented is that it is narrower than the rule it serves, and that the list of
  computed members is compared by exact case. The three web links for people and the declared `id` of an
  upstream's entry pass unchecked by design (H-337); only `advisoryUrl` is held to http/https.
- Round 2's open note on the Maven base-version deploy: `authz.Subject.ID` is the principal row's ID and
  empty for an anonymous caller (`internal/authz/authz.go:101-105`); the jobs of one CI mapping share a
  build. No boundary is crossed in the format's code. Observation, functional only: `openBuild` compares a
  build's `Uploader` with `Subject.ID` while the commit hook writes `c.Actor`; that both are the same value
  was not verified.
- Observation, not a finding: in the npm publish scanner a `\u000a` escape inside attachment data is
  charged neither to the metadata budget nor to `MaxDecoded`, since the base64 decoder drops newlines; the
  body's `MaxBytesReader` still bounds it.
- `docs/projektplan/SECURITY_REPORT.md` was searched for "module 7" and "modules": the hits are the focus
  line, SEC-055 (multipart of other formats) and the list of core mechanisms audited elsewhere; none leaves
  a question for this module beyond those in `## Not covered`.
- Nothing in the repository was changed; nothing was built, run or sent. Read-only commands only.

**Round 4.**

- `docs/projektplan/SECURITY_REPORT.md` was searched for "module 7" and "modules": it holds no question for this
  module beyond what the earlier rounds list (core mechanisms relied on and audited in their own modules).
- Round 3's open question on forwarded NuGet search hits is answered: the answer is decoded into a typed
  struct, so no unknown member of an upstream's hit is carried to the client (`search_remote.go:195-622`).
- No flaw was found in code an earlier round called sound. The third finding qualifies round 1's row on version
  immutability and publish rules only in that a copy out of a remote was not part of what that row covered.
- Observation, no finding: `filterVersionDocument` of `internal/formats/npm/exposure.go:159` decodes `version`
  with Go's case-insensitive member match, but no production caller reaches it; every caller passes a package
  document (`handlers_remote.go:433,441`, `delivery.go:53`). If it gets a caller, it should read members as
  `JSON.parse` does, like the package-document branch.
- Observation, no finding: the NuGet symbol index job opens the archive with default limits
  (`nupkg.Limits{}`), a push with the configured `nuget.archive` limits. Both are bounded.
- The first and the third finding are one class: the copy hook is a second write path that decides less than the
  publish. A kit check of the format contract ("what the publish refuses, the copy refuses") would hold it for
  every format at a constant cost.
- Review was static and read-only: no file of the repository was changed, nothing was built or run.
