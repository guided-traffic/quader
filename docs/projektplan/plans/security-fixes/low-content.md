# Security fixes · Low findings · group `content`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-API-1 | SRL-FILEDETAIL-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-132 | Property keys accept look-alikes of the reserved namespaces | holds as reported | fix | SRL-FILEDETAIL-1 |
| SR-133 | A download link asks the store for the item's recorded media type, which H-1279 counts as octet-stream | holds differently | fix | SRL-STORE-1 |
| SR-134 | A cleanup preview's bytesFreed tells whether content exists in another repository | holds as reported | document | documented, no code |
| SR-135 | A repository's property-set list names every repository each set is assigned to | holds as reported | fix | SRL-FILEDETAIL-1 |
| SR-137 | The multipart uploads of Ansible and Helm have no bound over the whole body | holds as reported | fix | SRL-FORMS-1 |
| SR-138 | The STS endpoint of a storage connection is accepted over plain http | holds as reported | fix | SRL-STORE-1 |
| SR-139 | The package suggestions name a package that a request's examination withholds | holds as reported | fix | SRL-SUGGEST-1 |
| SR-140 | A ranged download that starts after byte 0 leaves no download event, no statistics and no link use | holds as reported | document | documented, no code |
| SR-141 | The download statistics of a file name its last downloader to every reader of the file | holds as reported | fix | SRL-FILEDETAIL-1 |
| SR-142 | The orphan sweep aborts multipart uploads at keys outside Quader's layout | holds as reported | fix | SRL-STORE-1 |
| SR-143 | The usage buffer's key bound does not hold across failed flushes | holds as reported | fix | SRL-STORE-1 |

## Packages

### SRL-FILEDETAIL-1: A plain reader of a file no longer sees who downloaded it last or which other repositories share its property sets, and a property key can no longer imitate one that Quader sets.

- **Findings:** SR-132, SR-135, SR-141
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built:** 1. Property keys (SR-132), in internal/properties only. CheckKey also refuses a character of the Unicode categories Cf, Zl, Zp, reason "contains a character that is not displayed". Reserved.Owner matches a namespace at the key's start without regard to letter case, rune by rune with simple folding; Refusal stays 422 reserved_property. Decided: no NFC requirement, no NFKC, no homoglyph table (they refuse harmless keys and still miss other scripts); the joiners are refused too, because a key is an identifier. The web's keyProblem (kind 'character') and reservedPrefixOf follow the same rules. 2. A repository's property sets (SR-135). GET and PUT …/repositories/{repoKey}/property-sets answer a new schema with name, description and properties only; PropertySet with repositories, revision and timestamps stays on /api/v1/property-sets. Decided: leave the member out, do not filter it by caller. 3. Download statistics (SR-141). GetItemStats writes `lastDownloader` only for a caller who holds manage on the file or identities:read, asked with Access.Check or Holds (silent, no denial event); otherwise the member is absent. downloads and lastDownloadAt stay for every reader. The file's Details renders the row only when the member is present. Decided: the name stays for who runs the repository; it is not removed. SR-086 (claims) is not part of this package.
- **Where:** internal/properties/properties.go (CheckKey, Reserved.Owner), properties_test.go; internal/api/v1/properties_api.go (a second representation), internal/api/v1/items_api.go (GetItemStats, via filesAccess); api/openapi.yaml (the two property-set operations and a new schema; ItemStats) with the generated Go and TypeScript; web/src/app/features/properties/property-rules.ts and its spec, web/src/app/api/properties-api.ts and fakes, web/src/app/features/repositories/content/repository-file.ts, web/src/app/api/testing/fakes-catalog.ts
- **Tests:** Unit, internal/properties, rows added to TestR_STOR_020_KeysAndValues and the reserved test: `Quader.x`, `NPM.x`, a Kelvin-sign spelling, a zero-width space before the dot, U+202E and U+FEFF in a key are refused; `npmx`, `build.name`, `ü`, `Qa Status` pass. Bytes, microseconds. Vitest: two rows for keyProblem, one for the Details without the member. Milliseconds. Integration, test/integration/files/properties_test.go, one assertion more in the existing case: a set assigned to a second repository; the first repository's GET and PUT answers hold no `repositories`. No bytes, milliseconds on the running stack. Integration, test/integration/transfer/items_test.go at :533, the existing case changed: a reader's stats answer has no member lastDownloader, a manager's has `user:reader`. Bytes, milliseconds. No end-to-end test. Each integration area gains under a second.
- **Gate:** files, transfer, api, conventions; the web's unit tests and checks; the render of a file's Details as a plain reader and as a manager, both schemes, wide and narrow, looked at before it lands (rule 11)
- **Docs:** docs/spec/storage.md R-STOR-020 (the key rule and the case-blind namespaces), R-STOR-021 (the repository route's answer), R-STOR-015 (who gets lastDownloader); docs/security/item-properties.md (the two rules, and a gap with a new H number: a key in letters of another script that look like a reserved namespace is a client's key); docs/security/repository-model.md (a row 'Property keys: refused' in the table of bidirectional controls); docs/security/visibility.md (who reads the last downloader); docs/manual where the file's Details and properties are described
- **Depends on / collides with, by its decider:** No package of the plan changes internal/properties, properties_api.go or GetItemStats. api/openapi.yaml and its generated files are touched in other places by SRF-PROXY-1, SRF-KEEP-1 and others: the later landing regenerates. SRF-FILES-1 changes internal/files/children.go and properties.go (the service below these handlers), not the handlers: no order needed, rebase if both are open.
- **What a user or administrator notices:** A plain reader sees a file's download count and last download time without the downloader's name. API clients of a repository's property-sets route get name, description and properties only. A property key with an invisible character or a reserved namespace in another letter case is refused.
- **Shares files with** (not built side by side): SRL-UPSTREAMADDR-1, SRL-ORIGIN-1
- **Settled across the groups (this holds where it differs from the points above):** No merge. Settled between groups: its audience for lastDownloader stands (who downloaded is usage data of a person: manage on the file or identities:read), but a withheld member is null, not absent: ItemStats keeps lastDownloader required and nullable as it is today, and the file's Details shows the row only for a value.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-132** (holds as reported): Property keys accept look-alikes of the reserved namespaces

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: keys show what they are, reserved namespaces ignore case | CheckKey also refuses characters that are not displayed (Unicode Cf, which includes the bidi controls, Zl, Zp). Reserved.Owner compares the key's prefix in lower case. Both stay in internal/properties, so API, header, matrix parameters and sets follow. No NFKC and no homoglyph table. | A key with an invisible character is a 400 or 422 as every malformed key; 'Npm.foo' answers 422 reserved_property. Ordinary keys are unchanged. | About ten lines at the one place; brings property keys under the existing rule for user-chosen names; closes the cases a reader cannot see. | Letters of other scripts that look Latin stay possible. A team's own 'Maven.xyz' key is refused. |
  | B: the report's full folding (NFKC, NFC required, case fold) | As A, plus normal form required and the comparison on the NFKC case-folded key. | As A; a key in decomposed form (macOS input) is refused. | Also catches full-width letters. | Still misses Cyrillic look-alikes, so the extra rule closes little, and it refuses harmless keys typed in another normal form. |
  | C: no code, one gap on item-properties.md | A paragraph under 'What this does not cover'. | None. | The impact is display only and the UI already separates the groups. | Leaves property keys as the one user-chosen name that admits bidi controls, against R-ARCH-005; the fix is as short as the paragraph. |

  **Chosen:** Package SRL-API-1. In internal/properties only: (1) CheckKey also refuses a character of the Unicode categories
  Cf, Zl and Zp (bidirectional controls, zero-width characters, U+FEFF, soft hyphen, line and paragraph separator) with one
  reason, "contains a character that is not displayed"; (2) Reserved.Owner compares the key's start with each namespace without
  regard to letter case, rune by rune with Unicode simple folding (what strings.EqualFold does), so `Quader.x`, `NPM.x` and a
  key with the Kelvin sign answer 422 reserved_property. No NFC requirement and no NFKC or homoglyph table. The web's keyProblem
  and reservedPrefixOf follow the same two rules. Letters of another script that look Latin stay a client's key: one gap with a
  new H number under 'What this does not cover' of docs/security/item-properties.md.

  **Why:** About ten lines at the one place every input path passes; it puts property keys under the rule all other user-chosen
  names follow and closes the two look-alikes a reader cannot see or that differ only by case. A key is an identifier, not a
  file name from elsewhere, so refusing the joiners costs nothing real; the report's NFC requirement would refuse harmless keys
  typed on macOS and still miss Cyrillic.

  **Checked in the code by the decider:** Read internal/properties/properties.go: CheckKey (57-71) refuses only empty, invalid
  UTF-8, over 255 runes, `= , ; |` and C0/C1; Reserved.Owner (129-140) is a byte-wise strings.HasPrefix. Callers:
  patch.go:72/167, header.go:32, matrix.go:40, sets/sets.go:462-468, and also internal/api/v1/search_items_api.go:151 (the
  search's property filter, which the pre-assessment did not list). All 25 format prefixes are lower-case ASCII (format.go of
  each). internal/bidi/bidi.go and the table of docs/security/repository-model.md: bidi controls are refused in every other
  user-chosen name; property keys have no row. The same page admits U+200B and U+FEFF in paths on purpose, so a rule for keys
  that refuses all format characters is stricter than the path rule; that is a choice, not a consequence of R-ARCH-005. web
  property-rules.ts: keyProblem has the kind 'character' already; splitProperties groups byte-wise. Pre-assessment right on
  every fact.

  **SR-135** (holds as reported): A repository's property-set list names every repository each set is assigned to

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the repository's own list carries no repositories | A schema of its own for the repository-scoped GET and PUT (name, description, properties) without repositories, revision and timestamps; PropertySet with repositories stays on /api/v1/property-sets (repositories:read-config). | Nothing on any screen changes. API clients of the repository route no longer see repositories. | Cannot leak by construction; it is the representation GAP-66 needs for listing sets to a manager without their repositories (H-2830). | One more schema and a regenerated client. |
  | B: filter repositories by what the caller may read | The handler keeps only names the caller's read scope admits. | A reader sees which readable repositories share the set. | No schema change. | A decision per name for a member nobody uses here; a partial list looks complete. |

  **Chosen:** Package SRL-API-1. The repository-scoped GET and PUT answer a schema of their own (name, description, properties)
  without `repositories`, `revision` and the timestamps; PropertySet with `repositories` stays on /api/v1/property-sets, which
  needs repositories:read-config. The handler builds the new representation; no filtering by caller.

  **Why:** The member has no consumer on this route, so leaving it out cannot leak and needs no decision per name; a filtered
  list would look complete and is not. GAP-66 needs the same representation later.

  **Checked in the code by the decider:** internal/api/v1/properties_api.go:146-157 (propertySetRep copies in.Repositories),
  :333-348 (ListRepositoryPropertySets) and :351-376 (SetRepositoryPropertySets) both answer propertySetList.
  api/openapi.yaml:15726-15733: the GET declares action read, the PUT manage; schema PropertySet requires `repositories`. Web:
  no consumer of `repositories` on the repository route under web/src/app/features/properties (grep). H-2830 and GAP-66 exist as
  the pre-assessment says. Pre-assessment right. Not traced: the anonymous caller through the authentication stage.

  **SR-141** (holds as reported): The download statistics of a file name its last downloader to every reader of the file

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the name goes to who manages the repository | GetItemStats answers lastDownloader only to a caller with manage on the repository or identities:read and leaves the member out otherwise; downloads and lastDownloadAt stay for every reader. The UI shows the row only when the member is there. | A plain reader sees the count and the time of the last download, no name; a manager and an auditor see what they see today. | Follows the rule that names of people need a right of their own (H-392); keeps the useful numbers; fewer facts on the plain user's page. | A developer without manage cannot see which pipeline still uses an old file. |
  | B: drop the name altogether | Column, query and row go. | Nobody sees the last downloader outside the audit trail and the usage overview. | The least personal data. | A manager loses the quickest answer to 'who still uses this' before a deletion. |
  | C: document it | A row on visibility.md. | None. | No code. | Publishes account names and behaviour to anonymous readers; the fix is small. |

  **Chosen:** Package SRL-API-1. GetItemStats answers the member `lastDownloader` only to a caller who holds `manage` on the
  file or the capability `identities:read`, asked silently; for every other reader the member is absent (null keeps meaning 'no
  name recorded'). `downloads` and `lastDownloadAt` stay for every reader. The file's Details shows the row 'Last downloader'
  only when the member is there. ItemStats in openapi: the member optional, the description says who gets it. SR-086 (claims,
  another group) has the same shape and is not built here.

  **Why:** The counts serve every reader; the name is another person's behaviour and, on a public repository, an account name
  handed to anonymous callers. The spec's own sentence that these are personal data and the rule that principals' names need a
  right of their own (H-392) settle the direction, and the read permission was never the owner's decision, so this is not his to
  answer. Removing the name altogether would take the quickest answer to 'who still uses this' from who runs the repository.

  **Checked in the code by the decider:** internal/api/v1/items_api.go:284-315 writes st.LastDownloader to whoever passes
  files.Service.Stats (read on the path, children.go:44-53); files.sql:267-272 builds kind:name. api/openapi.yaml:16407-16411
  declares action read. web repository-file.ts:71-72 shows 'Last downloader' to every reader; the same component already gates
  'Effective permissions' on policies:read or manage on the file (:172-178). docs/spec/storage.md:8234 calls download statistics
  personal data; R-STOR-015's 'Permission: read' and Q-UI-1006 are the development agent's, not the owner's.
  test/integration/transfer/items_test.go:533 asserts the name for a reader today. Pre-assessment right. Added: the check must
  be silent (Access.Check, the question of the permission check route), since Access.Decide would write a denial for every plain
  reader's stats read. Not traced: the anonymous caller through the authentication stage.


### SRL-SUGGEST-1: The search field no longer suggests a package that is still being examined on request in a remote repository.

- **Findings:** SR-139
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:** 1. rc.Withheld keeps the id of every stored version it withholds; requests.Service.Withheld passes the version_id CatalogueStoredVersions already returns (a tag's is the negative id of its cache entry, which package_version_listing uses too). An added method, so the callers of NewWithheld stay as they are. 2. view.Service.Suggest takes Decides (as ScopeRequest), calls examinedOf for the remotes among the repositories the caller reads and does not decide, and appends those ids to the withheld list that suggestStatements, suggestWiki and markDeprecated already take. 3. readable refuses a candidate for which Withheld.Package(name) holds, and a wiki candidate whose version Withheld.Version holds, checked before the 'read whole' shortcut: this covers a version stored between the two reads. 4. suggestPackages passes the decider as packages_api.go:134 does. Decided: ids through the existing argument, not a per-candidate check alone (withheld names would use up the statements' row limit and the remote would lose its deprecation marks). No new SQL. The read adds two statements to a suggestion of a caller who reads a remote he does not decide, as the package list has them; the query budget's figure does not move, as built: its test reads local repositories as an administrator.
- **Where:** internal/remotecuration/withheld.go, internal/remotecuration/requests/list.go (Withheld); internal/packages/view/suggest.go (Suggest, readable, the SuggestQuery or a parameter for Decides); internal/api/v1/search_api.go (suggestPackages); test/integration/querybudget if its figure for the suggestions moves
- **Tests:** Unit, internal/remotecuration/withheld_test.go: the ids of withheld versions are returned, those of delivered ones are not. Microseconds. Integration, test/integration/search/suggest_test.go, one case: a remote with one package whose only version an examination row withholds, and a second package with a delivered version; a reader's suggestions hold the second only, a holder of manage both. Rows only, no bytes, well under a second on the running stack. No end-to-end test.
- **Gate:** search, packages, querybudget, api, conventions
- **Docs:** docs/spec/api-and-ui.md R-API-061 and R-API-064 (the suggestions leave out what an examination withholds, as the package list); docs/security/remote-curation.md (the suggestions join the views that keep it; H-3701's table is unchanged) and docs/security/search.md
- **Depends on / collides with, by its decider:** SRF-FILES-1 (internal/files/examined.go and its callers) and SRF-QUEUE-1 (internal/remotecuration/queue) read rc.Withheld but do not change internal/remotecuration/withheld.go or requests/list.go as planned; this package only adds to that type, so it can land before or after either. SR-210 and SR-309, which the plan names beside SR-139 as one follow-up of SRF-FILES-1, belong to other groups and are not built here.
- **What a user or administrator notices:** A reader of a remote that examines on request no longer finds a requested package in the search field before it is allowed; who decides the requests still does.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-139** (holds as reported): The package suggestions name a package that a request's examination withholds

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the examined versions join the ids the suggestions leave out | rc.Withheld keeps the ids of the withheld versions it already reads; Suggest takes Decides as ScopeRequest does, asks examinedOf for its remotes and adds those ids to the withheld argument. All four statements, the wiki rung and the deprecation mark then follow. readable also refuses a name for which Withheld.Package holds, for a version being stored right now. | A reader no longer gets the suggestion until the request is allowed; a decider does. A package with a delivered version is suggested as before. | One list, no new SQL; the packages of the remote that are not pending keep their ranking and deprecation mark. | Two more statements per suggestion for a caller who reads such a remote. |
  | B: the report's fix, a check per candidate | Drop the remote from whole and check examined[repo].Package(name) in readable, and Version in the wiki rung. | As A, but every suggestion from a remote with a pending request loses its deprecation mark. | No change of rc.Withheld. | Withheld names use up the statements' candidate limit, and the side effect on the mark. |
  | C: add the channel to H-3701 | One more row in the table. | None. | The leak is as narrow as the three listed. | Those stay for a reason each; this one has none. |

  **Chosen:** Package SRL-SUGGEST-1, the pre-assessment's option A. rc.Withheld keeps the id of each stored version it withholds
  (an added method, the callers of NewWithheld stay); Suggest takes Decides as ScopeRequest does, calls examinedOf for the
  remotes the caller reads and does not decide, and adds those ids to the withheld list all four statements, the wiki rung and
  the deprecation mark use. readable also refuses a candidate for which Withheld.Package(name) holds, and a wiki candidate whose
  version Withheld.Version holds, for a version stored between the two reads. No new SQL.

  **Why:** The statements already leave versions out by id and the ids are already read, so the suggestions then agree with the
  package list by construction; the report's per-candidate check would use up the statements' row limit on withheld names and
  lose the deprecation mark for the whole remote.

  **Checked in the code by the decider:** internal/packages/view/suggest.go:82-150: Suggest reads suggestWithheld (versions a
  format does not serve) only; readable answers true for every candidate of a repository read whole; s.examined is used only in
  service.go:274-328 (Scope). internal/api/v1/search_api.go:340-376 passes no decider.
  internal/meta/postgres/queries/search.sql: statements A to C keep a package with a row of package_version_listing whose id is
  not in `withheld`; that view holds a remote tag under the negative id of its cache entry, and CatalogueStoredVersions
  (upstream_catalogue.sql:13-20) returns exactly those ids, which requests/list.go:233-240 drops. markDeprecated
  (suggest.go:250) and the wiki rung take the same id list. Pre-assessment right.


### SRL-FORMS-1: A Helm or Ansible publish form is read no further than an upload may be long, however many parts it holds.

- **Findings:** SR-137
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:** 1. Helm, readUpload and readProvUpload: the multipart reader runs over rq.Host.Ingest().Bound(ctx, rq, rq.Body, rq.ContentLength), exactly as pub (publish.go:125) and RubyGems (push.go:118); a declared length over the limit is 413 before a byte. readError lets an errs error pass (as pub's formError), so the bound answers 413, not 400. 2. Ansible, readPublish, multipart branch: the raw body is capped at 2 x MaxArchiveBytes + 1 MiB with the format's existing `limited` reader (the preamble limit stays inside it), and a Content-Length above that is 413 before a byte. Decided: not Ingest().Bound here, because ansible-galaxy sends the archive base64-encoded (1.37 times) and a repository limit close to the archive's size would refuse a real publish; the factor two is fixed, no setting. The cap counts raw bytes, so a file part of nothing but line breaks ends at it. 3. Ansible: a second part `sha256` is 400; unknown parts spend one budget of 1 MiB (Helm's discard) instead of 64 KiB each and a drain by the parser. Decided against a shared form reader for every format: the per-handler bound is the rule two formats already have and closes the finding in half a day. If the decider of SR-107 (PyPI's readForm, another group) sends it here, PyPI gets point 1 unchanged.
- **Where:** internal/formats/helm/upload.go (readUpload, readError), internal/formats/helm/upload_prov.go (readProvUpload); internal/formats/ansible/publish.go (readPublish, the constants)
- **Tests:** Unit on each format's test host, the bound set to kilobytes: Helm, a form of empty unknown parts past the bound answers 413 and a counting body shows the read stops within one buffer of it, for api/charts and api/prov; a declared Content-Length over the bound answers 413 with zero bytes read. Ansible: the same with unknown parts; a base64 file part of only CRLF past the cap answers 413; a second sha256 part answers 400; a real-shaped form (sha256, then a base64 file of a few hundred bytes) still publishes, which the existing publish tests already show. Kilobytes, milliseconds each. No integration or end-to-end test added: helmlocal and ansiblelocal run the existing uploads unchanged.
- **Gate:** helmlocal, ansiblelocal, conventions
- **Docs:** docs/spec/formats/helm.md (the upload requirement: the form as a whole within the upload limit), docs/spec/formats/ansible.md R-ANS-008 step 1 (the cap, sha256 once, the 1 MiB of other parts); docs/security/file-transfer.md (one sentence: every publish form is bounded as a whole); the formats' manual pages only if they name a limit
- **Depends on / collides with, by its decider:** None of the plan changes these three files. SRF-HOST-1 changes internal/formathost/ingest.go (the Ingestor this package only calls): no shared line. SRF-ARCHIVE-1 and SRF-ANSDOC-1 work in the Helm and Ansible archive readers, not in the upload forms.
- **What a user or administrator notices:** A Helm or Ansible publish form larger than the bound is answered 413, and an Ansible publish with two sha256 parts 400. The real clients are unaffected.
- **Shares files with** (not built side by side): SRL-HELMFILL-1, SRL-COPYREAD-1
- **Settled across the groups (this holds where it differs from the points above):** No merge with SRL-PYPIFORM-1: PyPI is not taken here; its decider kept PyPI's own 16 MiB rule and declined the whole-body bound.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-137** (holds as reported): The multipart uploads of Ansible and Helm have no bound over the whole body

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one shared form reader with a budget for everything outside the file | A small reader (for example internal/formats/uploadform) over mime/multipart: 64 KiB preamble, then one form budget charged for every part's headers (with a fixed minimum per part) and for every body that is not the file, an unknown part read through that budget and never drained past it; a known part comes once. Helm's two uploads and Ansible use it, and PyPI (SR-107) with its 16 MiB budget. Ansible also caps the raw bytes of a base64 file part at twice its archive bound. | Helm's cm-push and curl -F, ansible-galaxy, twine, uv and Poetry are unaffected. A form past the budget is 413, a repeated known part 400. | One rule instead of copies of the same loop and limiter; a later format gets it for free; does not touch the file's own limit. | A new small package and changes in three formats. |
  | B: Ingest().Bound in each handler | The report's fix, as Cargo, RubyGems and pub have it, plus an allowance for base64 in Ansible. | A file at exactly the upload limit is refused in a form, because the form's frame counts too. | A few lines per handler, an existing mechanism. | A request may still parse up to 10 GiB of empty parts at the default limit; needs a special case for Ansible; the copied loops stay. |
  | C: document under H-322 | No code; slow requests holding slots is a known gap. | None. | A low effect, needs deploy. | H-322 is about slow requests within a bound; here there is none, and the bound is cheap. |

  **Chosen:** Package SRL-FORMS-1, the per-handler bound, not the pre-assessment's shared form reader. Rule: a publish form is
  never read past a fixed number of bytes, whatever it is made of. Helm (readUpload, readProvUpload): the multipart reader runs
  over Ingest().Bound(rq.Body, rq.ContentLength), as pub and RubyGems. Ansible (readPublish, multipart only): the raw body is
  capped at twice the archive bound plus 1 MiB, refused before a byte when Content-Length says more; the part `sha256` comes
  once (400 on a second), and unknown parts spend one 1 MiB budget instead of 64 KiB each and a drain. The bound's 413 passes
  through both formats' error mapping.

  **Why:** It closes the finding with the mechanism two formats already use: empty parts, part headers, repeated parts, drained
  parts and the base64 newline run are all raw bytes under one cap. The pre-assessment's objection, 10 GiB of empty parts at the
  default, is no more than one allowed upload costs, and a file byte costs more (four digests and the spool) than a parsed
  boundary. The factor two covers base64 (1.37). A shared reader is tidier but a day's work in four formats for no further
  closure.

  **Checked in the code by the decider:** internal/formats/ansible/publish.go:116-172: the 64 KiB preamble limit is lifted at
  the first part, no count of parts or header bytes, `sha256` may repeat, an unknown part is read to 64 KiB and the parser
  drains the rest; filePartBody decodes base64 (ansible-core's form), whose newline filter keeps reading.
  internal/formats/helm/upload.go:153-190 and upload_prov.go:160-195: the same loop, only unknown parts' bodies spend
  maxFormBytes. Pre-assessment right on these, and right that the report's bound at the upload limit would refuse a real base64
  publish near that limit. What it missed: internal/formats/pub/publish.go:125 and internal/formats/rubygems/push.go:118 run the
  same multipart loop over `rq.Host.Ingest().Bound(...)`, so bounding the whole form at the upload limit is the rule the
  repository already has for forms. internal/blob/store.go:131-159: Bound refuses a declared length over the limit before a byte
  and fails the read that crosses it (default 10 GiB). Helm's readError (upload.go:434) turns every parser error into 400, so
  the bound's 413 must pass through as pub's formError does. Ansible's archive bound defaults to 1 GiB (bind.go:92).


### SRL-STORE-1: A signed download link always answers as a plain download, the object store's token address must be https, the store's clean-up leaves other software's unfinished uploads alone, and the usage buffer keeps its bound through a database outage.

- **Findings:** SR-133, SR-138, SR-142, SR-143
- **Size:** M (up to a day)
- **Wave:** 2
- **What is built:** Four changes of a few lines each. 1. Links (SR-133): Links.Sign signs response-content-type `application/octet-stream` for every link, a constant in internal/downloadlinks; the item's recorded type is no longer signed. Decided: no list of inert types. The link check, the handover's link and Quader's own streamed answers do not change. 2. STS address (SR-138): checkEndpointURL on `sts_endpoint` of a storage connection (validateConnection) and of the backup target (Backup.Validate), each with the allow_insecure_endpoint of the endpoint beside it; CheckCredentialElements requires an absolute https URL with no opt-in. Decided: no new key. The switches' doc strings say they cover the STS address. 3. Sweep (SR-142): abortUploads skips an upload whose key is not below blobFamily(conn), <prefix>/_uploads/, _probe/ or _journal/, counts it in ForeignKeys and logs it through foreignKey; the family set is one helper shared with `foreign`. With deletions off the count of would-be aborts follows the same filter. 4. Usage buffer (SR-143): one helper each for a row and an event applies Add's rule (existing key added to, new key at MaxKeys into its overflow row, counted); Add and the merge after a failed flush use it. Decided: no flush deadline.
- **Where:** internal/downloadlinks/links.go (Sign), links_test.go; internal/config/storage_connections.go (validateConnection), internal/config/backup.go (Validate, CheckCredentialElements), the doc strings of the two switches and the generated configuration reference; internal/blob/sweep.go (abortUploads, foreign), sweep_test.go; internal/limits/usage/buffer.go (Add, Flush), buffer_test.go
- **Tests:** All unit. internal/downloadlinks beside links_test.go:257: Sign on an item with MediaType text/html yields response-content-type=application/octet-stream. No bytes, milliseconds. internal/config: a table over the connection, the backup target and a credential element with https, http, http with the switch, and no scheme; the expected message names the key. Microseconds. internal/blob with the in-memory store: an old upload at <prefix>/other/file stays and ForeignKeys is 1, one at <prefix>/sha256/ab/cd/<digest> is aborted; the same with an empty prefix. Two uploads of a few bytes, milliseconds. internal/limits/usage: MaxKeys 4, a runner whose InTx adds four new keys and fails with a plain error; after three flushes at most four keys beside the overflow rows, and the summed requests equal those added. Milliseconds. No integration or end-to-end test added.
- **Gate:** blob, publocal (the two areas whose tests drive signed links), uploads, storageverify, backup, limits, conventions
- **Docs:** docs/spec/storage.md R-STOR-072 and Q-STOR-287 (the link asks for application/octet-stream; the decision block amended with the reason), R-STOR-026 (uploads are aborted below the connection's families) with R-STOR-059, R-STOR-030/031 (sts_endpoint under the endpoint's rule); docs/security/download-links.md H-1279 and H-1350 (their sentence on the type, now true as written); docs/security/object-store-connections.md (foreign uploads are left; the STS address); docs/security/transport-encryption.md (the STS address); docs/spec/usage-and-limits.md R-LIM-028 (the bound holds across failed flushes, twice the bound while a flush runs); docs/spec/backup-and-restore.md where backup.source.connections is specified; the generated configuration reference
- **Depends on / collides with, by its decider:** None of the plan changes these files. SRF-PROXY-1 edits doc texts in internal/config/outbound.go, so both regenerate the configuration reference: the later landing regenerates. SRF-NUM-1 (in work) does not touch internal/limits/usage.
- **What a user or administrator notices:** A download by signed link answers Content-Type application/octet-stream. An installation with an http or scheme-less sts_endpoint and no allow_insecure_endpoint does not start and names the key. The orphan sweep's result counts foreign unfinished uploads instead of aborting them. During a long database outage some usage appears under 'overflow'.
- **Shares files with** (not built side by side): SRL-BAKENC-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-133** (holds differently): A download link asks the store for the item's recorded media type, which H-1279 counts as octet-stream

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: every link asks for application/octet-stream | Links.Sign signs the constant application/octet-stream instead of the item's type. The route's clients check a digest, so the type carries no information for them. Q-STOR-287 (the planner's, not the owner's) is amended. The link check stays as it is, it uses its own probe type. | Clients of the qualifying routes get octet-stream from the store, as with an OCI blob today. Quader's own streamed answers keep the item's type. | One line; H-1279's and H-1350's sentences become true again; no list to maintain. | The link's answer differs from the streamed one in one header. That containerd, Cargo, Composer, Mix, rebar3, pub, Terraform and ansible-galaxy ignore the blob's type follows from what they do (digest check), it was not run here. |
  | B: a short list of inert types passes, everything else is octet-stream | An allowlist (gzip, zip, tar, octet-stream) in downloadlinks. | As today for ordinary archives. | The header stays informative. | A list every new format must remember, for clients that do not read it. |
  | C: correct H-1279 and H-1350 only | The pages say that a link answers the recorded type, which for a remote is the upstream's. | None. | No code. | Costs as much text as A costs code and keeps the weaker state. |

  **Chosen:** Package SRL-STORE-1. Links.Sign signs the constant `application/octet-stream` as response-content-type for every
  link, never the item's recorded type. Nothing else changes: disposition and cache control as today, the link check keeps its
  own probe type, Quader's own streamed answers keep the item's type, the handover's link (handover.go:215) signs no type as
  before. R-STOR-072 and Q-STOR-287 are amended, H-1279 and H-1350 keep their sentence, which is then true.

  **Why:** One line, no list of inert types to maintain. Every client of a qualifying route checks a digest and gets
  application/octet-stream from Docker Hub's and crates.io's own redirects today; a local OCI blob already answers that type.

  **Checked in the code by the decider:** internal/downloadlinks/links.go:323 signs `ContentType: it.MediaTypeOrDefault()`;
  internal/blob/s3/client.go:504 turns it into response-content-type. internal/proxy/artifact.go:525 stores
  `resp.Header.Get("Content-Type")` of the upstream as the item's MediaType, so a remote's upstream chooses the type a link
  answers. The formats with a ClientDigest route are terraform, hex, oci, pub, cargo, composer, ansible (grep of
  Route.ClientDigest); generic is not among them. OCI blob uploads commit the constant blobContentType
  (handlers_upload.go:140/147/280, handlers_mount.go:68). docs/security/download-links.md H-1279 and H-1350 and R-STOR-072 rest
  on the stored application/octet-stream; Q-STOR-287 is the planner's, not the owner's. Pre-assessment right. Not traced by
  either of us: the other six formats' upload constants one by one, and whether an OCI manifest (client-declared media type,
  handlers_manifest.go:338) can be reached through the blob route; the constant makes both moot.

  **SR-138** (holds as reported): The STS endpoint of a storage connection is accepted over plain http

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the endpoint's rule applies to sts_endpoint | checkEndpointURL on sts_endpoint of a connection and of the backup target with the same allow_insecure_endpoint; CheckCredentialElements applies it with http refused, as its elements carry no such switch. | An http or scheme-less sts_endpoint stops the start with a message naming the key. A development MinIO on http keeps working, since its endpoint already needs the switch. An element of backup.source.connections with an http STS is refused; leaving the element out uses the connection's own credential. | Three lines, one rule for both addresses of one store, no new key. | The switch now covers two addresses; its description must say so. An http STS in a credential element has no opt-in. |
  | B: http for the STS refused always | No opt-in for sts_endpoint anywhere. | An evaluation MinIO on plain http cannot use webIdentity. | The strictest and simplest rule. | Breaks a coherent development set-up whose store already runs on http by choice. |

  **Chosen:** Package SRL-STORE-1. checkEndpointURL applies to `sts_endpoint` of a storage connection and of the backup target
  with the same `allow_insecure_endpoint` as the endpoint beside it; an element of backup.source.connections (and the journal
  reader's credentials file, which shares CheckCredentialElements) must name an absolute https URL, with no opt-in. No new key.
  The doc strings of both switches say that they cover the STS address too.

  **Why:** Three lines, one rule for the two addresses of one store. The STS of an S3-compatible store is the store's own
  address, so an evaluation MinIO on http keeps working under the switch it already sets; a credential element with an http STS
  is a set-up nobody has and would need plumbing the connection's switch into two callers.

  **Checked in the code by the decider:** internal/config/storage_connections.go:73-75: rejectUserinfo on endpoint and
  sts_endpoint, checkEndpointURL on endpoint only. internal/config/backup.go:205-215: the same for the backup target;
  CheckCredentialElements (:121) checks user information only. checkEndpointURL (storage.go:582-593) refuses a value without
  scheme or host and http without the switch. Pre-assessment right. Not checked by me: internal/blob/s3/credentials.go's use as
  BaseEndpoint and that no shipped values set sts_endpoint.

  **SR-142** (holds as reported): The orphan sweep aborts multipart uploads at keys outside Quader's layout

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: abort only below Quader's own families | abortUploads skips an upload whose key is not below sha256/, keyed/, _uploads/, _journal/ or _probe/ of the connection's prefix, counts it in foreignKeys and logs it as a foreign object. The listing stays one listing with the prefix, filtered in the code. | The sweep's result may count a few foreign keys more; foreign uploads stay. | A few lines; uploads follow the sentence the objects follow; one set of families for both. | Rubbish uploads of other software are not cleaned, which was never Quader's to do. |
  | B: document that a prefix is Quader's alone | A sentence in R-STOR-026 and object-store-connections.md. | None. | No code. | Contradicts R-STOR-059, and data is lost in a layout the start check accepts. |

  **Chosen:** Package SRL-STORE-1. abortUploads aborts an upload only when its key lies below one of the connection's families,
  the same set `foreign` uses (one shared helper: blobFamily(conn), <prefix>/_uploads/, _probe/, _journal/); any other old
  upload is left, counted in foreignKeys and logged through foreignKey. The listing stays one listing below the prefix, filtered
  in the code. R-STOR-026 says 'below the connection's families', which ends its contradiction with R-STOR-059.

  **Why:** A few lines; uploads then follow the sentence the objects follow. Documenting 'the prefix is Quader's alone' would
  contradict R-STOR-059 and lose another software's data in a layout the start check accepts.

  **Checked in the code by the decider:** internal/blob/sweep.go:811-846: abortUploads lists every upload below '<prefix>/' (the
  whole bucket without a prefix) and tests only the age; :378-432: foreign and foreignKey count and log every key outside
  blobFamily(conn), _uploads/, _probe/, _journal/ and delete none. Pre-assessment right. Not checked by me: the four places
  Quader starts multipart uploads, and the spec's two sentences (R-STOR-026 against R-STOR-059).

  **SR-143** (holds as reported): The usage buffer's key bound does not hold across failed flushes

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a kept batch goes back through the buffer's own rule | One helper puts a row (and an event) into the map: an existing key is added to, a new one past MaxKeys goes to the overflow row and is counted. Add and Flush both use it. | In a long outage with many addresses some usage is recorded under 'overflow' instead of the address, as R-LIM-028 already says. | A few lines; makes the spec's sentence true. | While a flush runs, the batch in flight and the new keys together still reach twice the bound; the spec should say so. |
  | B: drop the kept batch when the buffer is full | A failed batch that does not fit is discarded. | Usage of the outage is missing. | Slightly simpler. | Loses counts that A keeps. |

  **Chosen:** Package SRL-STORE-1. One helper puts a row, and one an event, into the buffer by the rule Add has: an existing key
  is added to, a new key at MaxKeys goes to its overflow row (ref = overflow, no credential) and counts in
  quader_limits_usage_overflow_total. Add and the merge after a failed flush both use it. No deadline of its own for the flush.
  R-LIM-028 says that while a flush runs the batch in flight and the new keys together can reach twice the bound.

  **Why:** A few lines that make the spec's sentence true; counts are kept under 'overflow' instead of dropped.

  **Checked in the code by the decider:** internal/limits/usage/buffer.go:153-190: Add holds MaxKeys by merging a new key into
  the overflow row; :271-295: Flush takes the maps out, leaves empty ones, and after a failed writePart puts every row and event
  of `rest` back without the check. Pre-assessment right on the code. Not checked by me: its statement that the database layer
  bounds a flush at about 30 s, and that a charge is created before any database read; neither changes the fix.


## Not fixed by a change of its own

### SR-134: document

A cleanup preview's bytesFreed tells whether content exists in another repository (holds as reported).

**Chosen:** No code. docs/spec/storage.md, H-552 gets a second paragraph: "The same answer comes exactly, and can be asked
again, from a cleanup rule's preview and run report: `bytesFreed` (R-STOR-042) counts an item's content only when no other item
of the installation holds it, so a holder of `manage` and `delete` on a repository who stores bytes it has and previews a rule
over them reads 0 while another repository holds them. It needs the exact bytes and more rights than the upload; it was not
decided separately. Closing it means counting within the rule's repository, and the figure would then no longer say what the
store regains." R-STOR-042's sentence on bytesFreed gets "of the whole installation (H-552)". The one-line summaries of H-552 in
docs/security/file-transfer.md:361 and stored-content-visibility.md:38 add "and, exactly, a cleanup preview's bytesFreed".

**Why:** The information is the one the owner accepted, the channel needs strictly more rights than the accepted one (the caller
must still upload the bytes), and the fix makes the figure wrong where cleanup is used most: after a promotion by copy, or with
base layers shared between repositories, a repository-scoped figure reports bytes as freed that the store keeps. It would also
change the metric, the run report, three statements and a UI text for a Low finding.

**Checked in the code by the decider:** internal/meta/postgres/queries/cleanup.sql:284-301 (CleanupVersionsFreed,
CleanupItemsFreed) and :539-543 (CleanupCachedItems.shared): the EXISTS over items and remote_cache_entries has no repository
filter. internal/api/v1/cleanup_api.go:75-90 and :1238: the draft preview needs manage and delete on the repository.
docs/spec/storage.md H-552 and Q-STOR-154: the owner accepted on 2026-11-06 that a holder of the exact bytes learns whether
another project holds them ("the caller needs the exact bytes already"). H-13 says only that deploy by checksum does not leak
it; the pre-assessment's "H-13 states the product's line that an API answer does not leak it" overstates the page. R-STOR-042
defines bytesFreed as what collection frees. Pre-assessment right on the code, and it named option B as defensible; I take B.

### SR-140: document

A ranged download that starts after byte 0 leaves no download event, no statistics and no link use (holds as reported).

**Chosen:** No code. docs/security/audit.md, 'What this does not cover', a new gap (next free H number): "A download in parts
that leaves out the first byte, or one the client cuts, writes no `artifact.downloaded`". Component: Store.Served through
ServeItem (R-STOR-015's rule, a body from byte 0 written whole). Subject: whoever may read a file. Live with
audit.record_downloads on. What still records it: the request log with the range, the usage store's bytes per caller and
repository, and `authz.audit.reads: all`, which records every allowed read at its decision. What makes it real: an installation
that audits downloads but not reads and a reader who wants a copy unseen; also an interrupted pull that resumes. The same answer
moves no download count, no last download (cleanup's 'not downloaded for N days') and no link use: one sentence each in
docs/spec/operations-and-observability.md R-OPS-015 ("one per item served from its first byte to its end"), docs/spec/storage.md
R-STOR-015 and docs/security/file-links.md H-2498.

**Why:** The product already has the complete mechanism for attributing every read, and it does not depend on the range.
Recording partial answers means a second kind of download event inside the row view the owner decided, a folding rule with its
own volume problem for clients that fetch in ranges (Ollama, Hugging Face), and changes in the serve function, two hosts and the
audit writer: about a day with a wide gate, for a setting that is off by default and a reader who may read the file anyway. The
reviewer's fix, an event per 206, floods the bounded buffer.

**Checked in the code by the decider:** internal/api/edge/content.go:167-183: a body the client cuts returns nil without the
hook, and Served runs only for start == 0 after the whole body; internal/items/stats.go:226-262: Served is the one writer of
statistics and of artifact.downloaded. internal/api/rawfiles/link.go:135: a link's use is the same hook. The pre-assessment's
facts hold, the cut body included. What it did not weigh: (1) docs/spec/authorization.md:4446 (Q-AUTHZ-5) and H-23 name
`authz.audit.reads: all` as the setting for installations that must attribute every download; internal/authz/audit.go:93 records
the allowed read at the decision, before any range is looked at. (2) artifact.downloaded events are joined into the audit log's
rows by their unit (audit.sql:216-321, R-OPS-055, the owner's ADR-297), which count items and bytes; partial events of the same
type and summary rows with repeat_of would enter that, so option A is not S. (3) internal/audit/dedup.go opens a window at an
event's completion, so a model fetched in sequential ranges over twenty minutes writes about forty rows instead of one.

## Notes

The decider: Read-only: nothing was built, run or written; every statement about code is from reading the checkout at
49a4e7d59a. Where I left the pre-assessment's recommendation: - SR-134: document, not the repository-scoped figure. The owner
accepted the information itself (H-552, 2026-11-06), this channel needs more rights than the accepted one, and a scoped
bytesFreed would be wrong after every promotion by copy. - SR-140: document, not partial download events. `authz.audit.reads:
all` is the product's mechanism for attributing every read and does not depend on the range; partial events would enter the
audit log's row view (R-OPS-055, ADR-297) and are about a day, not S. - SR-137: the per-handler bound (as pub and RubyGems
already have), not a shared form reader; S instead of M. Two findings are documentation only (SR-134, SR-140) and belong to no
package. Their sentences stand in `chosen`; SR-140 needs one new H number on docs/security/audit.md. Whoever writes them
reserves it in the plan's table; SRL-STORE-1's builder can take both along, since it edits docs/spec/storage.md anyway. Findings
of other groups that touch these packages, for the orchestrator: - SR-107 (PyPI's upload form, module 7) is the same loop as
SR-137. If its decider chooses a fix, the same line (Ingest().Bound over the form) fits SRL-FORMS-1; two builders should not
each build a form reader. - SR-086 (claims name owners, module 4) has the shape of SR-141 and is not in SRL-API-1. - SR-210 and
SR-309 are named by the plan beside SR-139; SRL-SUGGEST-1 does not take them. No owner question. SR-141 changes what a plain
reader sees, but the spec's own statement that download statistics are personal data and the rule for principals' names (H-392)
settle it, and the old 'Permission: read' was the development agent's. Not verified: - That each link client ignores
Content-Type (inferred from the digest check and from what the public registries' own redirects answer; not run). - That an
anonymous caller reaches /stats and the repository's property-sets route (read from the declarations only). - The
pre-assessment's statement that the database layer ends a usage flush after about 30 s; the fix does not depend on it. - The
four places Quader starts multipart uploads (SR-142); the family set is taken from `foreign` in the same file. - Whether the
test hosts of Helm and Ansible let a test lower the upload bound to kilobytes; the builder of SRL-FORMS-1 finds the seam or sets
the repository's limit.

The first reader: Read-only: nothing was built, run or tested; statements about code are from reading the checkout at
49a4e7d59a. The last commits touching the files checked with git log (storage connections, sweep, usage buffer, edge content,
suggestions, Helm and Ansible upload) are older feature or fix commits, not today's security fixes; none of the eleven findings
is already fixed. Corrections for the report: - SR-133: the recorded type is an upstream's (internal/proxy/artifact.go:525),
never a local uploader's. - SR-137: Ansible's base64 file part can run without end on newlines, and bounding the body at the
upload limit would refuse real ansible-galaxy uploads near that limit. - SR-140: a download cut by the client is unrecorded as
well, and a Bastion reports every range, unlike the main installation. - SR-143: a flush is already bounded by the database
layer. Not verified: - That each link client ignores Content-Type (inferred from their digest check). - That an anonymous caller
really gets 200 on /stats and on the repository's property-sets route (read from the declaration and the visibility pages, not
traced through the authentication stage). - Which integration area drives signed links (a search of test/integration for the
signed query found none). No owner question: SR-141 changes what a plain reader sees, but the spec's own statement that download
statistics are personal data and the rule for principals' names (H-392) settle the direction. SR-134 has an owner's word nearby
(H-552, accepted 2026-11-06, timing only); option B stays within it if the decider prefers no change.
