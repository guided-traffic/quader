# Security review · module 19: Shared format machinery and packages no module names

Part of the [security review report](../SECURITY_REPORT.md): what 2 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/formats/{all,indexbuild,versionkey}`, `internal/formatdata/{indexjob,layersweep}`,
`internal/{bidi,textfold,servefacts,buildinfo}`, of `internal/tools` and the top-level `tools/` and `perf/` only what production
code imports, a release ships or a CI workflow runs; then every directory under `internal/` and `cmd/` that the scope of no
module 1 to 18 names (list them and compare).
Focus: index builds and index jobs (whose authority a background build runs with, input from stored rows treated as trusted,
unbounded work per job, panics); the sweep of layers and blobs deleting what is still referenced; version keys and text folding
used for identity or ordering (collisions, Unicode confusables, bidirectional control characters shown in the UI or written to
logs); facts served about the build; tools a release runs on untrusted input.

## Findings

2 Medium · 2 Low · 4 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-047](#sr-047) | Medium | Confirmed | A local Hugging Face model takes a tag name from the request body unchecked and any number of names |
| [SR-048](#sr-048) | Medium | Confirmed | A retention-days setting written as `7.0` passes the schema and fails the sweep of every repository |
| [SR-204](#sr-204) | Low | Confirmed | File paths of a local Hugging Face commit come from the request body and skip the path rules |
| [SR-205](#sr-205) | Low | Confirmed | Package list search text has no length bound and becomes a regular expression in every format's statement |
| [SR-305](#sr-305) | Info | Confirmed | The item store applies no path rule to a path a format builds |
| [SR-306](#sr-306) | Info | Confirmed | The bidirectional-control check leaves other invisible and line-breaking characters in names |
| [SR-307](#sr-307) | Info | Suspicion | The e-mail domain of a pending link is compared under the Unicode case fold, which joins two distinct domains |
| [SR-308](#sr-308) | Info | Suspicion | A NUL byte in a list filter passes the fold and reaches PostgreSQL as a text parameter |

<a id="sr-047"></a>

### SR-047: A local Hugging Face model takes a tag name from the request body unchecked and any number of names

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (traced: route, the name check, the insert, the two readers that fail above 10,000 names, the
  path cleaning that makes such a name unaddressable. Not traced: what `internal/cleanup/run.go` does with the error
  of `CleanupProtected` beyond returning it, and how the web UI renders the name)
- **Fixed:** 2026-12-23, by the change "tags, branches and file names of a Hugging Face model follow the same rules as every
  other path, and a model holds at most 10,000 branches and tags" (package SRF-HF-1; R-HF-002, R-HF-026, R-HF-036, R-HF-038,
  Q-HF-184, Q-HF-185, Q-HF-186). A tag's name keeps the rules of a name in a URL (400), a name past 10,000 is refused with 422
  `huggingface_too_many_refs`, as is a restore that would pass the bound, and a tag's message has at most 4 KiB. Found beside
  it: the names a deleted model left in the trash counted towards the bound of a cleanup run; they count no more. No real client
  was run. What stays: the trash can has no sentence of its own for that code (SRF-TRASHTEXT-1), and a refused name is repeated
  whole in the error message (the plan's SRL-HFBOUNDS-1).
- **Module:** Shared format machinery and packages no module names
- **Location:** `internal/formats/huggingface/refs_write.go:27` (`validRefName`), `:200` (`tagCreate`, the name is
  `body.Tag`), `:131` (`createName`, no count); `internal/formats/huggingface/names.go:129` (`ValidRevision`);
  `internal/formats/huggingface/local.go:619` (`localRefs`, 413 above `rows.MaxLocalRefs`);
  `internal/formats/huggingface/cleanup.go:71` (`localProtected`, fails the call above `rows.MaxLocalRefs`);
  `internal/meta/postgres/migrations/00268_huggingface_local.sql:38` (no bound but 255 bytes a name, 64 KiB a message);
  `internal/api/dispatch/dispatcher.go:398` and `internal/formats/route.go:359` (`repository.CleanPath` on every
  request path)
- **Description:** Every name a client sends in a request path passes `repository.CleanPath` in the dispatcher: no
  bidirectional control (`internal/bidi`), no empty, `.` or `..` segment. `POST api/models/{id}/tag/{rev}` takes the new
  tag's name from the JSON body instead, and `validRefName` holds it only to `ValidRevision`: no control character
  of class Cc, no backslash, not the whole string `.` or `..`, at most 255 bytes. A name with a bidirectional control,
  with a `..` or an empty segment inside it is stored. `DELETE api/models/{id}/tag/{tag}` and every read by that name
  carry it in the path, where `CleanPath` refuses it, so the row can be neither read nor deleted by its name; it goes
  only with the whole model (`repos.go:290`) or with its commit. Separately, `createName` counts nothing: a model
  takes any number of branches and tags, each tag with a message of up to 64 KiB, while `localRefs` answers 413 and
  `localProtected` returns an error as soon as a model has more than 10,000 names.
- **Trigger condition:** A caller with `deploy` on a model of a local Hugging Face repository (the action
  `tagCreate` and `branchCreate` ask for). No administrator right, no special configuration.
- **Impact:** (1) Tags that list in `refs` and in the UI and that nobody can delete or resolve; with a bidirectional
  control a tag displays as another name than its bytes spell, which the path rule exists to prevent. Each such tag
  also protects its commit from every cleanup rule for good. (2) Above 10,000 names the model's `refs` read fails
  for every client, and the protection read of a cleanup run fails for the page of models it was asked for, so a
  writer of one model stops the cleanup of others in the repository. (3) Up to 64 KiB of row data per request that no
  quota counts.
- **Fix recommendation:** Hold a new name to the path rule before the transaction, and count under the package lock:
  ```go
  func validRefName(name string) bool {
      _, isCommit := CommitOf(name)
      return ValidRevision(name) && !isCommit && !strings.HasPrefix(name, "refs/") &&
          repository.CheckPath(name) == nil // no bidi control, no empty, "." or ".." segment
  }
  // createName, after EnsureLocked: refuse with 422 when the model holds rows.MaxLocalRefs names already.
  ```
  Bound the sum of a model's tag messages, or count them against the repository's quota.
- **Regression test:** package `internal/formats/huggingface`, unit: `validRefName` refuses a name with U+202E,
  `a/../b`, `a//b` and a trailing `/`; a table test of `createName` against the format kit's store that the name
  10,001 of a model is refused and `localRefs` still answers. Bytes, milliseconds, no client.
- **Dependencies:** [SR-204](#sr-204);
  R-HF-002, R-HF-026, Q-HF-77, R-ARCH-005

<a id="sr-048"></a>

### SR-048: A retention-days setting written as `7.0` passes the schema and fails the sweep of every repository

- **Severity / CWE:** Medium / CWE-704 (with CWE-20)
- **Status:** Confirmed (traced in code: the body's bytes, the schema check, the canonical form that keeps the number
  literal, the stored `config`, the three statements that cast it, the sweeps that end on the statement's error. Two
  facts are PostgreSQL's documented behaviour and were not run: jsonb keeps the fraction of `7.0`, and the cast of the
  text `7.0` to `int` raises `invalid input syntax for type integer`)
- **Fixed:** 2026-12-23, by the change "a retention written as 7.0 no longer stops the clean-up of every repository" (package
  SRF-NUM-1; R-REPO-008, R-ARCH-008, R-OCI-018, R-MVN-009, Q-REPO-735, Q-ARCH-1563). The builder reproduced it on the real stack
  (both sweeps failed with SQLSTATE 22P02) and found two more casts of the kind, of `rpm.depth` in `rpm_index.sql`. A whole
  number is stored as a plain integer however it was sent, the five casts run only where the text is one to four digits, and an
  architecture test (`internal/archtest/settingscast.go`) refuses a number cast of a format's setting without that test. A row
  stored before the fix counts as not set until its repository is next saved.
- **Module:** Shared format machinery and packages no module names
- **Location:** `internal/meta/postgres/queries/oci_untagged.sql:11` (`OCIUntaggedRepositories`),
  `internal/meta/postgres/queries/maven_sweep.sql:9` (`MavenSweepRepositories`),
  `internal/meta/postgres/queries/oci_tag_history.sql:24` (`OCIEarlierImages`);
  `internal/formatdata/oci/sweep.go:162` (`Sweeper.Sweep`), `internal/formatdata/maven/sweep.go:167` (`Sweeper.Sweep`);
  `internal/formats/catalog/settings.go:172` (`ValidateSettings`); `internal/repository/document.go:390`
  (`canonicalObject`, `UseNumber`), `:312`, `:316`; `internal/repository/validate.go:177` (`validateFormatSettings`);
  `internal/api/v1/repositories_api.go:337` (`documentBody`), `:1191`, `:1207`; `internal/api/v1/patch.go:74`
  (`decodeNumbers`); `internal/formats/oci/settings.schema.json:47`, `internal/formats/maven/settings.schema.json`
  (`snapshotBuildRetentionDays`)
- **Description:** The format members of a repository document (`oci`, `maven`, ...) are `json.RawMessage`. They are
  checked only against the format's JSON Schema and are never decoded into a typed Go value before they are stored.
  The schema gives `untaggedManifestRetentionDays` and `snapshotBuildRetentionDays` as `"type": "integer"`, 1 to 3650.
  The validator (`santhosh-tekuri/jsonschema/v6` v6.0.3, `validator.go:99` and `util.go:272` `isInteger`) accepts
  every number whose value is integral, so `7.0` is an integer for it, as JSON Schema 2020-12 defines. `canonicalObject`
  decodes with `UseNumber` and marshals the `json.Number` back, so the literal `7.0` is what `marshalConfig` writes to
  `repositories.config`; the merge patch (`decodeNumbers`) keeps literals the same way. The sweeps then read the value
  in SQL: `CASE WHEN jsonb_typeof(...) = 'number' THEN (r.config -> 'oci' ->> '...')::int END`. The guard tests only
  that the member is a number; `->>` yields the text `7.0`, and the cast of that text to `int` is an error, not a
  rounding. The statement lists the local repositories of the whole installation in one result, so one such row fails
  it for all of them, and `Sweeper.Sweep` returns before it swept anything (`oci/sweep.go:162-168`,
  `maven/sweep.go:167-172`). The comments beside the readers say the schema refuses any other value
  (`maven/sweep.go:151`), which holds for the range but not for the literal's form. The typed endpoint of the
  installation's own value (`internal/api/v1/oci_settings_api.go:24`, `*int`) is not affected.
- **Trigger condition:** The owner of any one project (`repositories:write-config`, `projectRole: owner`,
  `api/openapi.yaml:12059`) creates, replaces or patches a local OCI repository with the member in that form, or a
  local Maven repository with it and `snapshotBuildSweep` on. No administrator right, no special configuration. A
  Terraform or hand-written client that sends a float does it by accident.
- **Impact:** A project owner stops housekeeping for every tenant: `oci-sweep` fails on every hourly run, so untagged
  manifests and unreferenced blob items of every local OCI repository are never reclaimed (storage and quota grow,
  what a person untagged to have it removed stays pullable by digest); `maven-sweep` fails the same way for every
  repository that turned it on. It lasts until an administrator finds the row behind a failing job whose error
  names no repository. In the owner's own repository `OCIEarlierImages` fails too, so the page of a tag's earlier
  images errors. No data is read or changed across a boundary; the loss is availability of the sweeps.
- **Fix recommendation:** Close it on both sides. (1) On write, refuse an integer member whose literal is no plain
  integer, or store the canonical one: in `canonicalObject` (or after `ValidateSettings`) rewrite a `json.Number`
  whose `big.Rat` is integral to its integer form, so the stored document never holds `7.0` or `7e0`. (2) Make the
  statements unable to fail on a row: cast only what is an integer literal, for example
  ```sql
  CASE WHEN (r.config -> 'oci' ->> 'untaggedManifestRetentionDays') ~ '^[0-9]{1,4}$'
       THEN (r.config -> 'oci' ->> 'untaggedManifestRetentionDays')::int END
  ```
  the same in `MavenSweepRepositories` and `OCIEarlierImages`. A statement that walks every tenant's rows should not
  depend on a write-time check for not raising. Review the other casts of `config` members with the same eye
  (`quota.sql:62` already casts through `numeric`; the members of `virtual` and `remote` are typed in Go).
- **Regression test:** `internal/repository` (unit, bytes): a document with `{"oci":{"untaggedManifestRetentionDays":
  7.0}}` is refused or its stored `config` holds `7`; the same for the Maven member and for a merge patch. In the
  integration tier that already runs `oci-sweep` in process: one repository row whose `config` holds the member as
  `7.0` (written around the service) does not fail `OCIUntaggedRepositories`, and a second repository is still swept.
  Two rows, no blob data, milliseconds.
- **Dependencies:** none; touches R-OCI-018, R-MVN-009, R-ARCH-008

<a id="sr-204"></a>

### SR-204: File paths of a local Hugging Face commit come from the request body and skip the path rules

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed for the local commit (traced: NDJSON line, `checkCommitPath`, `FilePath`, the commit through
  the host into `items.Store.Commit`, which checks nothing of the path). Suspicion for a remote's listing: verified
  only that `checkEntry` uses the same validator; the path from the upstream's answer to the UI was not traced
- **Fixed:** 2026-12-23, with SR-047, by the change "tags, branches and file names of a Hugging Face model follow the same rules
  as every other path, and a model holds at most 10,000 branches and tags" (package SRF-HF-1; R-HF-002, R-HF-025, Q-HF-184), for
  everything a client commits. A remote's listing keeps the looser rule on purpose: one odd file name of an upstream takes no
  whole model away, and the file itself is neither served nor stored. What stays: the table of a commit's files shows the
  direction marks of such a name (SRF-HFBIDI-1).
- **Module:** Shared format machinery and packages no module names
- **Location:** `internal/formats/huggingface/commit.go:278` (`checkCommitPath`), `:217`, `:233`, `:256` (the
  operations), `:481` to `:484` (`formats.Path{Path: FilePath(...)}`); `internal/formats/huggingface/names.go:143`
  (`ValidFilePath`); `internal/formats/huggingface/local.go:230` (`checkLocalCommit`);
  `internal/formats/huggingface/listing.go:222` (`checkEntry`, a remote's listing);
  `internal/formathost/ingest.go:410` (`ingestor.Commit`); `internal/items/commit.go:208` (`Store.Commit`)
- **Description:** `docs/security/repository-model.md` states that the bidirectional controls "are refused in every
  path" and that a segment has at most 255 bytes. Both rules live in `repository.CleanPath`, which only a request
  path passes. The commit route of a local model reads each file's path from a line of its NDJSON body;
  `ValidFilePath` refuses Cc characters, a backslash, empty, `.` and `..` segments and more than 1,024 bytes, and
  nothing else. The path becomes the item path `models/{id}/{commit}/{path}` through a literal `formats.Path`, and
  neither the host nor the item store applies a rule to it. A file is therefore stored at a path with U+202E in
  it, or with one segment of up to 1,024 bytes.
- **Trigger condition:** A caller with `deploy` on a local Hugging Face model, with any pinned client or a plain
  HTTP request to `api/models/{id}/commit/{rev}`. For the remote case: an upstream that lists such a path.
- **Impact:** A file whose listed name reads in another order than its bytes (`...<U+202E>fdp.exe` lists as
  `...exe.pdf`), in the tree answer and wherever the UI lists the commit: the spoof the path rule closes for every
  other format. The item is at a path that no item route and no `resolve` request can name again (both refuse the
  path), so it is reachable only through listings and through a later commit's delete operation. Item rows that
  break an invariant other code may rely on (a segment of at most 255 bytes).
- **Fix recommendation:** `ValidFilePath` returns `repository.CheckPath(p) == nil` in addition to its own bounds, so
  the commit route, `checkLocalCommit` and a remote's `checkEntry` share the platform's rule.
- **Regression test:** package `internal/formats/huggingface`, unit `TestR_HF_002_NamesAndRevisions`: `ValidFilePath`
  refuses a path with U+202E and a segment of 256 bytes; one case of the commit reader that a line with such a path
  answers 400. Bytes, milliseconds.
- **Dependencies:** [SR-305](#sr-305); R-HF-002, R-ARCH-005, H-133

<a id="sr-205"></a>

### SR-205: Package list search text has no length bound and becomes a regular expression in every format's statement

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the missing bound and the path from the query string to the statements; Suspicion for the
  size of the effect (the database's cost of a pattern of megabytes was reasoned from the code, not measured)
- **Fixed:** 2026-12-24, by the change "a very long search text no longer keeps the database busy for seconds" (package
  SRL-LISTTEXT-1; R-API-011, R-HA-013, Q-API-640). A list's search text holds at most 256 characters, more is `422` naming the
  parameter, and a pattern above 1,024 code points matches nothing. By the builder's run a text of 50,000 characters is refused
  in milliseconds, where the answer was `503` after about 5 s. With it the search fields of the UI cut a longer text and say so
  (R-UI-095, Q-UI-2626). What stays: two fields have no bound of their own yet and show the server's refusal (SRF-FIELDBOUND-1).
- **Module:** Shared format machinery and packages no module names
- **Location:** `internal/api/v1/packages_api.go:261` (`packageFilter`, `q` and `keyword`), `:368` (`ListPackages`);
  `internal/api/edge/list.go:87` (`ParseList`, no bound on a filter's value); `internal/packages/view/service.go:583`
  (`findRanked`, `findWiki`, `find`), `:636`; `internal/formathost/view.go:287`; `internal/textfold/textfold.go:104`
  (`Pattern`); the statements `ApkFindVersions`, `CargoViewFind`, `CondaViewFind`, `HelmViewFind`, `MavenViewFind`
  (`internal/formatdata/maven/facts.go:184`), `OCIFindVersions` (`internal/formatdata/oci/store_manifests.go:228`),
  `DebFindVersions` (`internal/formatdata/deb/view_store.go:120`); `internal/config/server.go:17`
  (`max_header_bytes`, default 65536, the only bound)
- **Description:** `GET /api/v1/packages?q=` passes the text unbounded to the package view. The view folds it and asks
  each format that has a `ViewFind` for the versions whose description or other text holds it. Each of those wraps the
  text with `textfold.Pattern`, which writes every code point as a bracket expression of all its fold variants (14 to
  about 40 bytes a character) for PostgreSQL's `~`. Other entries of the same machinery are bounded: the suggestions at
  100 characters (`internal/api/v1/search_api.go:60`), the remote catalogue at 128 runes
  (`internal/remotecuration/catalogue/catalogue.go:56`), the deb contents search at 256 bytes. The package list has no
  bound of its own, so the request line's limit is the bound: about 64 KiB of text becomes a pattern of roughly 1 to
  2.5 MiB, sent once per format statement (about twenty) and compiled and matched by the database against every
  candidate row of the caller's scope.
- **Trigger condition:** Any caller who may list packages: every signed-in user, and an anonymous caller where public
  repositories are served to anonymous callers. One request; the general rate limit is the only brake.
- **Impact:** Database CPU and memory out of proportion to the request, on the shared metadata database, repeatable
  in parallel up to the rate limit. No data is disclosed. Until measured this is a resource bound that is missing,
  not a proven outage.
- **Fix recommendation:** Bound the text where it enters: in `packageFilter` refuse `q` and `keyword` above the bound
  the suggestions use (100 characters, or 256 bytes) with `RefusedParam(errs.AtMost(...))`; better, give `ListSpec` a
  maximum length per filter value that `ParseList` enforces for every list. As a second line let `textfold.Pattern`
  refuse (or cut) text above a constant, so a new caller cannot forget it.
- **Regression test:** `internal/api/v1` (unit): `ListPackages` with a `q` of the bound plus one character answers
  422 and reaches no store (a store stub that fails the test when called). `internal/textfold`: `Pattern` of a text
  above the constant is refused. Bytes, microseconds.
- **Dependencies:** [SR-308](#sr-308) shares
  the place of the fix (`ParseList`)

<a id="sr-305"></a>

### SR-305: The item store applies no path rule to a path a format builds

- **Severity / CWE:** Info / CWE-20
- **Status:** Confirmed (read: `formats.Path` is `repository.Cleaned`, a struct any format fills; `ingestor.commit`
  and `items.Store.Commit` check only that the path is not empty and no folder; no format under `internal/formats`
  calls `repository.CheckPath`). Not verified: the name and version validators of the formats other than Hugging
  Face that build paths from a body, an archive's metadata or an upstream's document
- **Fixed:** 2026-12-25, by the change "an upload whose name and version make a file path no request could name is refused
  instead of being stored where nobody can fetch it" (package SRI-ITEMPATH-1; R-ARCH-005, R-STOR-005, Q-ARCH-1960). The item
  store asks `repository.CheckPath` for every file and folder it writes, before anything is stored; a removal is not held to it.
  The format kit's host applies the same rule. Its builder found one format that stored such a path: an npm publish with a name
  of 200 and a version of 66 characters answered `201` and now `400 invalid_path`. Unit tests hold it. What stays is H-5059: a
  copy or a move in a generic repository can compose a path above 4,096 bytes; the plan's follow-up SRF-COPYPATH-1 takes it.
- **Module:** Shared format machinery and packages no module names
- **Location:** `internal/formats/formats.go:123` (`Path = repository.Cleaned`); `internal/formathost/ingest.go:410`
  (`ingestor.commit`); `internal/items/commit.go:208` (`Store.Commit`); `internal/items/publish.go:67` (`Publish`)
- **Description:** The canonical-path rules (UTF-8, no backslash, no control character, no bidirectional control, no
  empty, `.` or `..` segment, 4,096 bytes a path, 255 a segment) are enforced where a request path is cleaned. The
  type that carries a cleaned path is an open struct, so a format that derives an item path from anything else (a
  JSON body, a manifest inside an upload, an upstream index, a stored row a build reads) hands the store a path
  nobody checked. Debian's remote parser carries its own copy of the rule
  (`internal/formatdata/deb/remote_parse.go:563`); Hugging Face's commit does not. The store is the one place every
  write passes.
- **Trigger condition:** Any format route that builds a path from input other than the request path; today
  confirmed for a local Hugging Face commit.
- **Impact:** Defence in depth only: one missed validator in one of 25 formats stores a path the platform's rules
  forbid, and the kit's traversal cases do not see it because they send request paths.
- **Fix recommendation:** `items.Store.Commit`, `Publish` and the fill path call `repository.CheckPath(spec.Path.Path)`
  for the lead and every companion and answer `invalid_path`; or make `repository.Cleaned` constructible only by
  `CleanPath` and `CheckPath` (an unexported field with a constructor), so the compiler finds every literal.
- **Regression test:** package `internal/items`, unit: `Commit` with a companion path holding U+202E, an empty
  segment and a 256-byte segment answers `invalid_path` and writes no row. An architecture check in
  `internal/archtest` that no package under `internal/formats` writes a `repository.Cleaned` literal.
- **Dependencies:** [SR-204](#sr-204);
  R-ARCH-005

<a id="sr-306"></a>

### SR-306: The bidirectional-control check leaves other invisible and line-breaking characters in names

- **Severity / CWE:** Info / CWE-451
- **Status:** Confirmed for the set the two functions refuse (read: `bidi.IsControl`, `repository.CheckPath`,
  `api/v1` `path.go`). Not verified: a sink where U+2028 or U+2029 breaks a line (Go's JSON encoders escape both)
- **Fixed:** 2026-12-25, closed by documentation, by the change "the security page says which characters that are not displayed
  a path and a display name may hold" (H-133 of [repository-model.md](../../security/repository-model.md)). They reorder
  nothing, and a display name is not unique: the key identifies a project, the username a person. A property key refuses them
  since SRL-FILEDETAIL-1. Nothing in the product changed.
- **Module:** Shared format machinery and packages no module names
- **Location:** `internal/bidi/bidi.go:13` (`IsControl`); `internal/repository/path.go:78` (`CheckPath`);
  `internal/api/v1/path.go:61`; callers `internal/project/crud.go:30`, `internal/auth/token/service.go:277`,
  `internal/auth/principal/manager.go:338`, `internal/repository/registry_presets.go:87`
- **Description:** `IsControl` is exactly Unicode's Bidi_Control set, and the path rule adds class Cc. Every other
  character of class Cf and the separators of classes Zl and Zp pass: U+2028 and U+2029, the word joiner and the
  invisible operators U+2060 to U+2064, the soft hyphen U+00AD, the tag characters U+E0020 to U+E007F, the
  variation selectors. H-133 names the joiners, U+200B and U+FEFF for paths and accepts them; it does not name the
  line separators or the tag characters, and it does not cover display names, token descriptions and preset labels,
  which use the same check. The sanitiser of advisory texts (`internal/vuln/osv/record.go:366`) already removes all
  of Cf, Zl and Zp.
- **Trigger condition:** Whoever may choose a path (deploy), a project's display name (project owner), a token's
  description (any user), or an identity provider that sends a display name.
- **Impact:** Two names that render the same and differ in bytes (a second `Release` project beside the first, a
  token description that hides text), and a name that holds a Unicode line break in any plain-text rendering that
  does not escape it.
- **Fix recommendation:** Keep the bidirectional rule and add a second predicate for names that are no paths
  (display names, descriptions, labels): refuse Cf other than U+200C and U+200D, and Zl and Zp. For paths, refuse Zl
  and Zp and the tag block, and write the rest down under H-133.
- **Regression test:** package `internal/bidi` (or a new leaf beside it), a table of the code points above against
  the predicate; one case each in `internal/project` and `internal/auth/token`. Bytes, microseconds.
- **Dependencies:** H-133 (`docs/security/repository-model.md`); R-ARCH-005, R-AUTH-016, R-AUTH-022

<a id="sr-307"></a>

### SR-307: The e-mail domain of a pending link is compared under the Unicode case fold, which joins two distinct domains

- **Severity / CWE:** Info / CWE-178
- **Status:** Suspicion (verified: `SameAddress` folds the domain with `textfold.Fold`, and `Fold` maps final sigma
  U+03C2 to U+03C3, see `fold.cases.json`. Not verified: that a stored address or a provider's `email` claim ever
  carries a domain in Unicode form instead of its `xn--` form, and that a public provider verifies such an address)
- **Fixed:** 2026-12-25, by the change "an account created in advance at a public sign-in provider is claimed only from the
  exact e-mail domain an administrator stored" (package SRI-PENDINGLINK-1; R-AUTH-007, Q-AUTH-667, Q-AUTH-900). The two domains
  are compared without regard to the case of the letters A to Z alone. A unit test holds it. A person whose verified address
  writes the domain another way reads that the account waits, and an administrator corrects the address.
- **Module:** Shared format machinery and packages no module names
- **Location:** `internal/auth/principal/pending.go:43` (`SameAddress`), `:33` (`pendingClaimable`);
  `internal/textfold/textfold.go:25` (`Fold`), `:46` (`foldRune`)
- **Description:** At a public issuer a first login may claim a pending link only with `email_verified` and an
  address "equal to the stored one". The domains are compared after `textfold.Fold`, the fold made for search. For
  ASCII that is the case-insensitivity of DNS. Outside ASCII it is not the mapping of domain names: under IDNA 2008
  `ς` and `σ` label two different registrable domains, and the simple case fold makes them one. Every other class of
  the fold either agrees with the IDNA mapping or keeps the letters apart (`ß`).
- **Trigger condition:** A pending link of a user whose stored address has a Greek domain written in Unicode, a
  public issuer, and a stranger who controls the sibling domain and the same local part and username.
- **Impact:** The stranger completes the pending link and signs in as the user the administrator created. Narrow:
  it needs an unusual address and a registry that hands the sibling domain to another party.
- **Fix recommendation:** Compare domains as DNS does: convert both with `idna.Lookup.ToASCII` (golang.org/x/net/idna)
  and compare the results with `strings.EqualFold`; an address whose domain does not convert equals nothing.
- **Regression test:** package `internal/auth/principal`, unit: `SameAddress` of `a@σοφος.gr` and `a@σοφοσ.gr`
  is false, of `a@Example.COM` and `a@example.com` stays true. Microseconds.
- **Dependencies:** Q-AUTH-667, Q-HA-511; module 2 owns the file

<a id="sr-308"></a>

### SR-308: A NUL byte in a list filter passes the fold and reaches PostgreSQL as a text parameter

- **Severity / CWE:** Info / CWE-20
- **Status:** Suspicion (verified: `url.ParseQuery` decodes `%00`; `ParseList` keeps the value; `textfold.Fold` keeps
  U+0000; `service.go:636` binds the folded text as a text parameter; no code in `internal/meta/postgres`,
  `internal/errs` or `internal/httpserver` maps SQLSTATE 22021. Not verified, because nothing may be run: that
  PostgreSQL refuses the parameter and that the handler answers 500 with an error log line)
- **Fixed:** 2026-12-24, by the same change as SR-205 (package SRL-LISTTEXT-1; R-API-011, Q-API-640): a filter with a NUL or
  broken UTF-8 is refused with `400` naming the parameter; by the builder's run it ended in `500` before.
- **Module:** Shared format machinery and packages no module names
- **Location:** `internal/api/edge/list.go:88` (`ParseList`); `internal/api/v1/packages_api.go:261` (`packageFilter`);
  `internal/textfold/textfold.go` (`Fold`, `asciiLower`); `internal/packages/view/service.go:636`
- **Description:** PostgreSQL stores no NUL in `text` and refuses a text parameter that holds one. The project knows
  this where it writes rows (`docs/security/audit.md:132` strips NUL from header values before the audit insert). The
  list parser applies no character rule to a filter's value, and the fold is defined on every code point including
  U+0000, so a search text with a NUL reaches the statements of the package list as a parameter. The expected result
  is a database error that no layer classifies, hence an internal error to the caller in place of a 400 or 422.
- **Trigger condition:** Any caller who may list packages, as in the finding above; one request.
- **Impact:** An unauthenticated or low-privileged caller can produce internal errors and error-level log lines at
  will, which wears out error-rate alerts. No data effect.
- **Fix recommendation:** In `ParseList`, refuse a filter value that holds a control character (at least U+0000) or
  is no valid UTF-8 with `UnreadParam(name, ...)`, for every list at once.
- **Regression test:** `internal/api/edge` (unit): `ParseList` of a declared filter whose value holds U+0000 returns
  the 400 of `UnreadParam`. Bytes, microseconds.
- **Dependencies:** shares the place of the fix with
  [SR-205](#sr-205)

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-133 (`docs/security/repository-model.md`) | Paths are compared byte for byte; joiners, U+200B and U+FEFF are admitted, so two paths can look alike | Low | `internal/repository/path.go:78`, `internal/bidi/bidi.go:13` |
| H-643 (`docs/security/oci-content.md`) | The sweep's grace counts from the creation of the blob item, so a blob reused after the grace can be swept before its manifest arrives | Low | `internal/formatdata/layersweep/layersweep.go:275` (`StillUnnamed` with `before`) |
| H-4731 (`docs/security/ollama-content.md`) | The same for a layer of an Ollama model | Low | `internal/meta/postgres/queries/ollama.sql:213` |
| H-4735 (`docs/security/oci-content.md`) | A stored manifest without its row keeps every file of its name until a person pushes again | Low | `internal/formatdata/layersweep/layersweep.go:116` (`Holds.Check`), `:135` (`Heal`) |
| H-4679 (`docs/security/repository-signing-keys.md`) | The architecture check on key material reads types and names, not what a value holds | Low | `internal/archtest/formatkeys.go:26` |
| H-4068 (`docs/spec/formats/cargo.md`) | `CargoSearch` reads every live version with its description of up to 1,000 crates for one search | Low | `internal/meta/postgres/queries/cargo.sql` (`CargoSearch`), `internal/formats/cargo/search.go:91` |

## Checked and found sound

| Defence | Where |
|---|---|
| The set of `IsControl` is exactly Unicode's Bidi_Control (U+061C, U+200E, U+200F, U+202A to U+202E, U+2066 to U+2069); `Strip` and `Contains` use it alone | `internal/bidi/bidi.go` |
| `Fold` is idempotent, replaces invalid UTF-8 by U+FFFD before it folds, and keeps `İ`, `ı` and `ß` apart; the username rule refuses every non-ASCII claim before it folds | `internal/textfold/textfold.go`, `internal/auth/oidc/claims.go:141` |
| No operator of tsquery, LIKE or a PostgreSQL regular expression can come from a request: words hold letters, marks and digits only, LIKE escapes `%`, `_` and the backslash, every code point of a pattern is a `\u` or `\U` escape inside a bracket | `internal/textfold/textfold.go` (`PrefixQuery`, `Pattern`), `internal/textfold/match.go` (`Contains`, `WordStart`, `WholeWords`, `RegexpLiteral`) |
| `PrefixBounds` skips the surrogates and reports a text with no upper bound instead of an open range | `internal/textfold/match.go:234` |
| A version key is self-delimiting (0x00 is written 0x00 0xFF, a text ends 0x00 0x01), a string that is no version has its own class byte, the raw bytes at the end make two strings two keys | `internal/formats/versionkey/versionkey.go` |
| The wait list of an index state read is at most 64 units, a change number is a non-negative int64, and all waits of one request end at one deadline below the handler's bound | `internal/formats/indexbuild/waitfor.go`, `internal/api/v1/index_state.go:194` |
| A wait holds no transaction and reads at most every 250 ms | `internal/formatdata/indexjob/units.go:45` |
| A raise and the build's enqueue run in the pre-commit step of the transaction that made the change and rewind with a savepoint; the pending raises live in the attempt, so a retried transaction starts empty | `internal/formatdata/indexjob/raise.go` |
| A build publishes through the item store's port in one transaction with its own rows; a newer build that published first is `unchanged`, not a second publication; a hold is lifted only with the token the build's snapshot read | `internal/formatdata/indexjob/publish.go`, `internal/formatdata/indexjob/hold.go:62`, `internal/meta/postgres/queries/index_holds.sql` |
| An index job reads its repository from the job's target key and its arguments from two booleans; anything else fails permanently | `internal/formatdata/indexjob/frame.go:139` |
| The apk build works for a local repository only, reads units and rows in one REPEATABLE READ snapshot, signs nothing without a primary key and clears the opened secrets | `internal/formatdata/apk/build.go`, `internal/formatdata/apk/index.go:165` |
| The sweep removes under the lock every manifest push takes first, asks the source again inside that transaction, honours the deletion pause, leaves a name whose manifest has no row, journals the removal, and retries file by file when the format's hook refuses one | `internal/formatdata/layersweep/layersweep.go:254` |
| The Ollama statements count a manifest in the trash can and an unfinished upload session as naming a blob, in the scan and in the re-check | `internal/meta/postgres/queries/ollama.sql:191`, `:213` |
| The Maven snapshot sweep is off by default, never takes the newest build, decides under the package row's lock, is bounded at 10,000 files a run and holds a repository whose Bastion downloads are unknown | `internal/formatdata/maven/sweep.go` |
| The tile cache and the stored tree head of a Go checksum database are keyed by the verifier key, so two databases of one name share nothing | `internal/formats/go/sumdb.go:121`, `:165`, `internal/formatdata/go/sumdb.go` |
| The stores of apk, cargo, clamav, conda, go, helm, huggingface, maven and pypi reach the database through generated, parameterised statements only; no SQL text is assembled | `internal/formatdata/{apk,cargo,clamav,conda,go,helm,huggingface,maven,pypi}/*.go` |
| Stored documents and indexes are read with a bound (`io.LimitReader` to the row's size or the caller's limit) | `internal/formatdata/cargo/remote.go:50`, `internal/formatdata/pypi/remote_copy.go`, `internal/formatdata/pypi/facts.go:202`, `internal/formatdata/huggingface/store.go:368` |
| A subdir of a Conda build request is `noarch` or at most 32 characters of `[a-z0-9]+-[a-z0-9]+`, and a platform subdir no member lists is 404 before a build is asked for | `internal/formats/conda/condapkg/names.go:73`, `internal/formats/conda/handlers_virtual.go:346` |
| The version facts are served to authenticated callers unless `system.public_version` is set, whose default is false | `internal/api/v1/handlers.go:517`, `internal/config/system.go:8` |
| No non-test file outside the tools, the kit and the tests imports `internal/tools`, `tools`, `perf`, `internal/archtest` or `internal/formats/formattest` | grep over `*.go` |
| A release asset is fetched with the job's token sent to github.com only, never to the redirect target, never on the command line; the caller compares the SHA-256 with the pin | `tools/github-download.sh`, `Makefile:162` |
| Reports carried from earlier runs come only from completed runs of this repository's main (no pull request), of this commit or an ancestor; the token goes to curl on stdin | `tools/fetch-e2e-reports.sh`, `tools/publish-coverage-record.sh` |
| The SBOM generator is pulled from the run's plain-HTTP registry by its digest | `tools/sbom-generator/registry.sh` |
| The gate over govulncheck refuses an output without the configuration message, accepts an advisory only while it has no fix and fails on an entry that matches nothing; the accepted list is empty | `internal/tools/govulnaccept/main.go`, `cmd/quader-grype/govulncheck-accepted.yaml` |
| Statements that take version ids only (`ApkViewRows`, `ClamavVersions`, `HuggingFaceLocalFiles`, `HuggingFaceVersionFile`, `HuggingFaceStoredDocuments`, the `*VersionAttributes`, `CargoViewVersions`, `GomodViewVersions`, `HelmViewVersions`, `MavenViewFiles`, `MavenViewBuilds`, `PyPICoreMetadataSources`, `CondaViewFiles`) get their ids from the package view's rows of the caller's scope or from a lookup that binds the repository; this answers round 1's open question | `internal/packages/view/service.go` (`fillFromMetadata`), `internal/formatdata/huggingface/local.go` |
| Every write and every lookup statement of the nine data ports binds `repo_id`; all are sqlc parameters, no SQL text is assembled | `internal/meta/postgres/queries/{apk,apk_index,apk_remote,cargo,clamav,conda,gomod*,helm*,huggingface,huggingface_local,maven*,pypi}.sql` |
| The data ports are thin wrappers with bounded reads: `io.LimitReader` on stored blobs, `StoredIndex` checks limit plus one, Hugging Face documents bounded by `rows.MaxDocuments` and `rows.MaxDocumentBytes`, audit file lists capped at 1,000 | `internal/formatdata/{apk,cargo,clamav,conda,go,helm,huggingface,maven,pypi}/*.go` |
| The job `helm-describe` reads stored blobs only; a content error becomes a value, a stream error a retry, a classified error is permanent | `internal/formatdata/helm/describe.go` |
| Remote catalogue searches bound the text before `textfold.Pattern` (128 runes), suggestions at 100 characters | `internal/remotecuration/catalogue/catalogue.go:56`, `internal/api/v1/search_api.go:60` |
| A job handler's panic is recovered, recorded as a failed attempt and retried up to `MaxAttempts`; goroutines of the data ports start through `panics.Go`. This answers the old report's open lead about `internal/formatdata/*` | `internal/jobs/worker.go:533`, `internal/formatdata/conda/build.go` |
| Index job frame: the target comes from the run's key, the arguments are two booleans, holds are lifted by token | `internal/formatdata/indexjob/{frame,hold,pending,raise,publish,units}.go` |
| Layer sweep frame: lock of the package row, re-check in the removing transaction, deletion pause, holds for a name whose manifest has no row, per-file retry on `Referenced` | `internal/formatdata/layersweep/layersweep.go` |
| OCI sweep source (unread in round 1 and by module 6): references per repository, name and digest; unfinished upload sessions count as references; the trash keeps reachability; attachment tags follow their subject; a root goes only when its whole closure is due; a run is bounded at 10,000 manifests; a Bastion with unknown pulls holds the repository | `internal/formatdata/oci/{store_sweep,sweep,sweep_untagged,untagged,served}.go`, `internal/meta/postgres/queries/oci_untagged.sql` |
| Ollama sweep source: same conditions in the scan and in the re-check, upload sessions and trashed manifests count | `internal/formatdata/ollama/sweep.go`, `internal/meta/postgres/queries/ollama.sql` (`OllamaUnnamedBlobs`, `OllamaBlobStillUnnamed`) |
| Maven snapshot sweep: decision and removal in one transaction under the package row's lock, the newest build never due, a build due only when superseded and unused for the window, 0 or out-of-range days read as the default, Bastion hold | `internal/formatdata/maven/sweep.go` (`sweepVersion`, `dueBuilds`, `Window`) |
| Purge of remote caches after a restore takes repository ids only from a statement that binds `class = 'remote'` and the format | `internal/formatdata/{go,maven,pypi,conda}/remote_purge.go`, `internal/meta/postgres/queries/backup_formats.sql:51` |
| Route matching cleans the escaped path with `repository.CleanPath` before any template matches; `ServeRoute` recovers a handler's panic | `internal/formats/route.go`, `internal/formats/serve.go` |
| Delivery rules fail closed: an endpoint with rules and no view exposes nothing; a joined view needs both; the member walk is depth-bounded | `internal/formats/delivery.go` |
| The in-package test of a path pattern is derived from the format's own `Classify`, an uncompilable pattern is left to the syntax check | `internal/formats/inpackage.go` |
| Setup template functions build from the installation's own address and a validated repository key; `registryName` leaves only shell-safe characters | `internal/formats/setup.go:313-428` |
| Build facts and serve facts hold no state and no secret; the version is shown through the gated `PublicVersion` | `internal/buildinfo/buildinfo.go`, `internal/servefacts/servefacts.go` |
| Index retention keeps a fixed number of superseded generations, date pick is pure | `internal/formats/indexbuild/{date,retention,outcome}.go` |
| The registration list of formats is a list of imports only | `internal/formats/all/all.go` |
| CI and release tools work on the build's own outputs or pinned inputs; `step-report.sh` refuses quote, backslash and control characters; the neighbours tool sends its token only to `GITHUB_API_URL`; the anchors refresh verifies through TUF | `tools/sbom-generator/{creators,package,model-refs,scan}.sh`, `tools/model-spdx/main.go`, `tools/step-report.sh`, `tools/nightly-load-guard.sh`, `tools/check-server-pins.sh`, `tools/neighbours/main.go`, `internal/tools/shippedanchors/main.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| The name and version validators of each format that builds an item path from a body, an archive or an upstream document, against `repository.CheckPath` (about 40 files with `formats.Path{Path:` or `repository.Cleaned{Path:` literals) | other modules (6, 7, 18); the central gap is round 1's [SR-305](#sr-305) |
| `internal/formats/{formats,remote,host,hooks,signatures,virtual,view,catalogue,copy,guide}.go` and `setup.go:1-295`: read as function lists only; they are the contract's declarations and the checks a registration runs at start | time; module 6 names them and read them only where a handler led there |
| `internal/formatdata/pypi/{store,facts}.go` beyond the parts read, `internal/app/wire_conda_index.go` (which authority the Conda index job runs with) | time / other module |
| The database's cost of a search pattern of megabytes, PostgreSQL's answer to a NUL parameter and to the cast of `7.0` | not verifiable statically, nothing may be run |
| Whether every format bounds a version's length below what the sort key's index entry takes | time; fails only the publisher's own publish |
| `internal/formats/formattest`, `internal/archtest` | test helpers, no production importer |
| Bodies of `internal/tools/{coverage,refdocs,tfdocs,apiareas,covermerge,osvexpect,settingtexts,trivydbfixture,sigstorefixtures,ciworkflows,devprofile,e2eevidence,bastionformats}`, `tools/{blobvectors,nugetvectors,bastionmeasure}`, `tools/check-docs-search-pins.sh`, `tools/sbom-generator/{check,check-pins}.sh`, `perf/` | developer and CI generators on the repository's own files; headers read only |
| How the web UI renders a name with invisible characters | module 17 |

## Notes

**Round 1.**

Directories under `internal/` and `cmd/` that the scope of no module 1 to 18 names, compared against the scope files:
`internal/archtest`, `internal/bidi`, `internal/buildinfo`, `internal/servefacts`, `internal/textfold`, `internal/tools`,
`internal/formats/{all,formattest,indexbuild,testdata,versionkey}`,
`internal/formatdata/{indexjob,layersweep}` and the stores
`internal/formatdata/{apk,cargo,clamav,conda,go,helm,huggingface,maven,pypi}`: modules 6, 7 and 8 name the format
packages of these nine but not their stores. Every directory under `cmd/` is named by a module (12, 13, 14, 15).

Authority of the background work read here: an index build, the layer sweep and the Maven sweep run with no caller.
They act as the system on one repository named by the job's target, read rows of that repository only and write
through the item store's publication or removal port. A publication is not audited and passes no storage hook
(`internal/items/publish.go:60`); a path that holds a client's file takes the generated content. The Conda build of a
virtual repository merges every member from stored configuration (Q-CONDA-56) and is served only to a caller whose
members are the build's (Q-CONDA-57, `internal/formats/conda/handlers_built.go:54`); module 8 owns that decision.

Work per job: the apk build reads the live rows of every due directory of a repository in one statement and holds
them in memory; nothing bounds it but the repository's size. `versionkey.Number` caps the digit count at 65,535 and
still appends every digit, so a number of more digits would break the order; no caller can reach it while a version
is a path segment or is bounded by its format (pep440 states its bound).

The Maven sweep removes without `RemoveSpec.Journal` (`internal/formatdata/maven/sweep.go:287`), unlike the layer
sweep. After a restore that replays the journal the removed builds are back until the next hourly run finds them due
again. Nothing that was withdrawn is served by it, so it is no finding.

`indexjob.HoldPending` calls `above` without a nil check for a unit with `Merge` set
(`internal/formatdata/indexjob/pending.go:43`); apk passes nil and never sets `Merge`, Debian and RPM pass a
function, so no path reaches the nil call today.

The outbound factory names the exact version in its `User-Agent` (`quader/<version>`,
`internal/outbound/factory.go:640`), so every upstream learns the release an installation runs; module 9 owns the
header.

**Round 2.**

- Round 1's five findings stand; nothing read in this round contradicts them and none is repeated here.
- The finding on the retention setting crosses modules: the document path is module 2's, the OCI sweep module 6's,
  the Maven sweep module 7's. It is reported here because the sweeps are this module's focus and neither round of
  those modules holds it (titles of all result files `m01` to `m18` were checked).
- The same pattern (a format member validated only by the schema, then read by SQL or by a typed Go decode) deserves
  one pass over every integer member of every `settings.schema.json`: a reader that decodes the member into a
  struct with an `int` field gets an error from `encoding/json` for `7.0` and, where it then falls back to the
  defaults for the whole member, drops the repository's other settings of that member. Not traced per format.
- Observations that are no finding: a version page of an sdist-only PyPI release reads the stored archive up to
  `PKG-INFO` on every view under `untrusted.DefaultLimits()` with a 20 s timeout and no cache
  (`internal/formatdata/pypi/facts.go`); `MavenGroupJARs` reads every main JAR row of a group per request;
  `GomodViewMarks` reads the marks of every live version of the package; `MavenViewBuilds` returns the uploader's
  principal name to every reader of the version, as `docs/spec/formats/maven.md:405` specifies.
- A route template's parameter is unescaped per segment, so `%2F` yields a slash inside a parameter; each format's
  name validator owns that, which is the first row of `## Not covered`.
- Another round of this module would read contract declarations, test helpers and developer tools; the unread code
  that takes untrusted input (the per-format validators) lies in other modules' scopes.
