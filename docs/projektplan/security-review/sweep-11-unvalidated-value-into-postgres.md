# Security review · sweep 11: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database refuses, so a transaction, a batch or a sweep fails instead of the input being refused

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

PostgreSQL refuses a NUL byte in `text`, the escape `\u0000` in `jsonb`, bytes that are no UTF-8, a value over a column's
`CHECK`, and a cast such as `('7.0')::int`, `::uuid` or `::timestamptz` of a text of another form. The mistake: a value from an
upload's metadata, an upstream document or header, a request body, a query filter or a cursor is made 'valid UTF-8' and
length-bounded at most (`strings.ToValidUTF8` keeps NUL; `json.Valid` accepts the NUL escape; JSON Schema `integer` accepts
`7.0` and the stored literal is kept by `UseNumber`), and is then bound as a parameter of an insert that runs inside the commit
of the publish or the fill, of a `::text::jsonb` batch, or is cast in SQL. The effects are worse than a 400: the fill of a
remote document fails on every request, an audit event is dropped, a job's settle is refused and the job runs again up to
`max_attempts`, a publication queue is blocked every two seconds, one repository's setting fails the sweep of all repositories,
a cursor error surfaces as 500. The correct sibling cleans or refuses before the statement: `debfile.text` (valid UTF-8, no
control character), Terraform `providerdocs.noNUL` and `moduledoc.Text`, the audit writer's `clip` for text columns,
`cleanExcerpt` in `internal/proxy/failure.go`, `repository.CheckPath`, `catalogue.CheckName`, the typed `*int` of
`oci_settings_api.go`.

First seen in: [SR-029](module-09-outbound-proxy-mirror-virtual.md#sr-029),
[SR-047](module-19-shared-format-machinery.md#sr-047), [SR-048](module-19-shared-format-machinery.md#sr-048),
[SR-096](module-05-management-api-n-to-z.md#sr-096), [SR-124](module-08-os-and-infrastructure-formats.md#sr-124),
[SR-125](module-08-os-and-infrastructure-formats.md#sr-125), [SR-182](module-16-sql-coordination-deployment-secrets.md#sr-182),
[SR-188](module-16-sql-coordination-deployment-secrets.md#sr-188), [SR-288](module-12-bastion.md#sr-288),
[SR-300](module-16-sql-coordination-deployment-secrets.md#sr-300), [SR-308](module-19-shared-format-machinery.md#sr-308).

What the reviewer says it read: About 78 sibling places listed (the places of the ten findings, 25 rows of sound defences, 12
rows of places not reached), about 54 of them read through to the SQL statement; the rest (most of the 444 jsonb casts, the uuid
casts behind plain-string path parameters, about a dozen formats' facts) are named under Not covered.

## Findings

1 Medium · 4 Low · 5 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-061](#sr-061) | Medium | Confirmed | The signature check job stops at a signature whose statement or certificate text PostgreSQL refuses |
| [SR-245](#sr-245) | Low | Confirmed | A Helm chart's annotations reach jsonb unsanitized, and one upstream entry fails the fill of a remote's index |
| [SR-246](#sr-246) | Low | Confirmed | A PyPI remote stores the upstream's yank reason without a bound or a character rule |
| [SR-247](#sr-247) | Low | Confirmed | Version facts and properties of PyPI, Cargo and RubyGems reach jsonb with U+0000 kept |
| [SR-248](#sr-248) | Low | Confirmed | The shared dependency rows are cleaned for length only, so a NUL or a non-UTF-8 byte fails the write |
| [SR-320](#sr-320) | Info | Confirmed | The management API keeps U+0000 in body strings that are bounded by length only |
| [SR-321](#sr-321) | Info | Confirmed | A Hugging Face commit's summary and description and a tag's message are bounded by length only |
| [SR-322](#sr-322) | Info | Confirmed | List cursors of jobs, delivery rules and cleanup hand their key values to SQL casts unchecked |
| [SR-323](#sr-323) | Info | Confirmed | A Bastion's served rows and status texts go to jsonb with U+0000 kept, and the refused batch is sent again |
| [SR-324](#sr-324) | Info | Confirmed | A sign-in and a CI token exchange store the User-Agent with bytes that are no UTF-8 |

<a id="sr-061"></a>

### SR-061: The signature check job stops at a signature whose statement or certificate text PostgreSQL refuses

- **Severity / CWE:** Medium / CWE-20 (improper input validation), CWE-755 (improper handling of an
  exceptional condition)
- **Status:** Confirmed (path read; the refusal by PostgreSQL not run)
- **Fixed:** 2026-12-23, by the change "one signature with unusual text no longer stops the checking of all others" (package
  SRF-TEXT-1; R-SIG-005, R-SIG-011, R-SIG-013, R-ARCH-028, Q-SIG-540, Q-SIG-541, Q-ARCH-1564). Seen failing on the real stack
  before the fix (SQLSTATE 23514). A result its row cannot hold becomes `malformed` with a reason (`held`,
  `internal/signatures/scheme/all`), a write the database refuses for its data costs that one row an attempt, and the search for
  signatures passes a file it cannot record. What stays is H-4805: a writer outside the signature check (a commit hook, a fill)
  that records a signature with refused text still fails its own transaction. SRF-TEXT-2, landed on 2026-12-24, cleaned what is
  read out of a package; its report names no writer of a signature, so SRF-TEXT-3 looks at those.
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/signatures/scheme/sigstore/bundle.go:61-71`, `:129-153`;
  `internal/signatures/scheme/sigstore/read.go:62-104`, `:139`; `internal/signatures/store/store.go:466-486`;
  `internal/meta/postgres/queries/signatures.sql:222-232`; `internal/signatures/job/job.go:381-431`,
  `:468-509`; `internal/meta/postgres/queries/signature_trust.sql:248-268`
- **Description:** The sigstore scheme decodes the in-toto statement of a signature object with
  `json.Unmarshal` (`bundle.go:129-153`) and copies `predicateType`, the subjects' names, the Docker reference
  and the certificate's name strings into the result (`read.go:62-104`) with no character rule. `read` runs
  before the integrity check, so the text is the object's, not a verified signer's. `SetResult` writes
  `predicate_type` as `text` and the signer as `jsonb` (`signatures.sql:222-232`). A statement whose
  `predicateType` holds U+0000 (JSON allows the escape, Go decodes it to the character) is refused as `text`;
  a subject name or certificate string with it is refused as `jsonb`, because `json.Marshal` writes the
  escape back. `one` returns that error as "an error of the job's own" (`job.go:466`, `:499-507`): the
  transaction rolls back, the row is neither marked malformed nor deferred. `loop` stops taking new rows at
  the first error (`job.go:388`, `:423-425`) and `RunVerify` fails. `SignatureDueRows` orders by priority,
  `not_before` and ID (`signature_trust.sql:248-268`), so the same row is due first in the next run.
  No file of `internal/signatures` cleans text before a write (grep for `ToValidUTF8`, `\x00`, `clip`).
- **Trigger condition:** A signature object (a bundle, a DSSE envelope or a cosign payload) stored in any
  repository, by a writer of that repository or by a remote's upstream, whose statement or certificate text
  holds U+0000. Its check is then due like any other.
- **Impact:** Every run of `signature-verify` ends at that row with an error after the checks already in
  flight. With one such row the job does at most `signatures.concurrency - 1` other checks per run; with as
  many such rows as the concurrency it does none. Signatures of every project wait; a repository with
  `signatures.onlyVerified` gets no newly verified artifact. One project's writer reaches a job all projects
  share.
- **Fix recommendation:** Treat text of a signature object as foreign at the read: refuse a statement,
  reference or certificate string with a control character as `content_unreadable` (state malformed), bound
  its length, and build the signer JSON only from cleaned text. Independently, let `one` set a row aside when
  the write fails with a data error (`postgres.IsDataError`, as the usage buffer does) instead of failing the
  run.
- **Regression test:** In `internal/signatures/job`, a due row whose stored object is a DSSE statement with
  U+0000 in `predicateType`; assert the run ends without error, the row is malformed and a second due row of
  another repository is checked in the same run.
- **Dependencies:** Same pattern as [SR-188](module-16-sql-coordination-deployment-secrets.md#sr-188) and
  [SR-182](module-16-sql-coordination-deployment-secrets.md#sr-182).

<a id="sr-245"></a>

### SR-245: A Helm chart's annotations reach jsonb unsanitized, and one upstream entry fails the fill of a remote's index

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed (path read; the refusal by PostgreSQL not run)
- **Fixed:** 2026-12-24, by the change "a package whose description, dependencies or annotations hold a NUL character is stored
  instead of failing" (package SRF-TEXT-2; R-HELM-005, Q-ARCH-1596). `sanitize` cleans the names and values of the annotations
  and keeps their line breaks; only U+0000 is reachable, since YAML refuses invalid UTF-8. The builder saw the upload answer 500
  before and be accepted after; a remote's fill with such an entry was not run.
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/formats/helm/chart/chart.go:83`, `:157-227`; `internal/formats/helm/chart/decode.go:187`,
  `:301-330`; `internal/formats/helm/remote.go:255-330`; `internal/meta/postgres/queries/helm_remote.sql:11-21`;
  `internal/formats/helm/upload.go:227`; `internal/meta/postgres/queries/helm.sql:27`
- **Description:** `sanitize` (`chart.go:211-227`) cleans the name, description, home, icon, condition, tags,
  versions, sources, keywords, maintainers and dependencies of a chart, but not `Annotations`
  (`map[string]string`, read by `textMap`). YAML's double-quoted escape for U+0000 decodes to the character.
  `entryRow` marshals the whole chart (`remote.go:255-275`) and `PutRemoteEntries` casts every element of the
  batch to `jsonb` in one statement (`helm_remote.sql:11-21`) inside `OnFill`, which runs in the fill's
  transaction. An upload stores `json.Marshal(m)` as `chart::jsonb` (`upload.go:227`, `helm.sql:27`).
- **Trigger condition:** One entry of an upstream's `index.yaml`, or the `Chart.yaml` of an uploaded chart,
  with U+0000 in an annotation's key or value.
- **Impact:** The fill of the remote's index fails on every attempt, for every chart of that upstream, as
  long as the entry stands. An upload ends in a database error instead of a refusal with the field's name.
  Not traced: what the proxy engine answers after a failed `OnFill` (a stale index or an error).
- **Fix recommendation:** Run the annotations through the rule the other fields get (`chartarchive.Sanitize`
  or a refusal in `validate`), keys included, and bound their count and length there.
- **Regression test:** In `internal/formats/helm/chart`, decode a `Chart.yaml` whose annotation value holds
  U+0000 and assert the marshalled chart holds no `\u0000`; in the remote's fill test, one such entry among
  good ones does not fail the fill.
- **Dependencies:** Same sink class as [SR-124](module-08-os-and-infrastructure-formats.md#sr-124).

<a id="sr-246"></a>

### SR-246: A PyPI remote stores the upstream's yank reason without a bound or a character rule

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed (path read; the refusal by PostgreSQL not run)
- **Fixed:** 2026-12-23, by the change "a very long version list of an upstream no longer slows down Terraform, PyPI, Go, Conan
  and CRAN remotes" (package SRF-LISTS-1; R-PYPI-012, Q-ARCH-1585): the reason is kept as valid UTF-8 without control characters
  and cut at 512 characters where the page is parsed.
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/formats/pypi/index/parse.go:94`, `:108-118`, `:186-187`;
  `internal/formats/pypi/remote_yank.go:28-99`; `internal/formatdata/pypi/store.go:324-347`;
  `internal/meta/postgres/queries/pypi.sql:95`; `migrations/00247_pypi_yanks.sql:10`
- **Description:** The reason of a yanked file is read from the upstream's page (`yanked` of the JSON form,
  `data-yanked` of the HTML form) as it stands. `recordPageYanks` (in `OnFill` of the page) and
  `recordFileYank` (in the commit of a file's fill) hand it to `SetRemoteYanks`, which writes
  `unnest(reasons::text[])`. The column carries `CHECK (char_length(reason) <= 512)`. No step cuts the reason
  to 512 characters, removes U+0000 (JSON form) or repairs bytes that are no UTF-8 (HTML form).
- **Trigger condition:** An upstream page whose yank reason is longer than 512 characters, holds U+0000 or
  holds bytes that are no UTF-8, for a project of which the remote holds a file, or the fill of a file of the
  yanked version.
- **Impact:** The page's fill and the file's fill fail in their transaction, on every attempt. A long reason
  needs no hostile upstream: the field is free text of the package's maintainer on a public index.
- **Fix recommendation:** Clean the reason where the page is parsed: `strings.ToValidUTF8`, drop control
  characters, cut to 512 characters on a character boundary (as `cleanExcerpt` of
  `internal/proxy/failure.go` does for an upstream's words).
- **Regression test:** In `internal/formats/pypi`, a page with a 600-character reason and one with U+0000;
  assert `heldYanks` returns reasons of at most 512 characters without control characters.
- **Dependencies:** Same pattern as [SR-029](module-09-outbound-proxy-mirror-virtual.md#sr-029).

<a id="sr-247"></a>

### SR-247: Version facts and properties of PyPI, Cargo and RubyGems reach jsonb with U+0000 kept

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed for the three formats named (path read; the refusal by PostgreSQL not run)
- **Fixed:** 2026-12-24, by the change "a package whose description, dependencies or annotations hold a NUL character is stored
  instead of failing" (package SRF-TEXT-2; R-ARCH-009, R-ARCH-028, Q-ARCH-1596): the shared writer cleans a version's attributes
  and a file's properties, and the package's file stays as published. Two places the plan had missed are cleaned with it,
  Cargo's own column of a crate's facts and PyPI's Requires-Python, beside the gem's specification. The builder uploaded such
  packages of PyPI, Cargo and RubyGems through a real replica: 500 before, accepted after. A remote's fill was not run with such
  text; it takes the same writer. What stays is H-4805, narrowed: no check finds a writer that forgets the rule. Texts above a
  column's length still fail an upload (SRF-LONGTEXT-1).
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/packages/writer.go:196-222`, `:312-330`, `:355-364`;
  `internal/meta/postgres/queries/packages.sql:108-122`, `:188-193`;
  `internal/formats/pypi/dist/metadata.go:254-300`, `:336-374`; `internal/formats/pypi/facts.go:46-56`,
  `:124-134`; `internal/formats/pypi/upload.go:479-485`; `internal/formats/cargo/index/publish.go:61-95`;
  `internal/formats/cargo/publish.go:186-193`; `internal/formats/cargo/index/line.go:119-132`;
  `internal/formats/cargo/hooks_remote.go:54`; `internal/formats/rubygems/gemfile/yaml.go:172-189`,
  `:356-378`; `internal/formats/rubygems/push.go:257`; `internal/formats/rubygems/hooks_remote.go:68`
- **Description:** The shared writer accepts a version's attributes when `json.Valid` holds
  (`writer.go:355-364`) and marshals properties without `properties.CheckValue` (`writer.go:312-330`); both go
  to `::text::jsonb`. `json.Valid` accepts the escape `\u0000`, PostgreSQL does not. So each format has to
  clean its own text, and three do not. PyPI reads the headers of `METADATA` as raw bytes
  (`metadata.go:336-374`); `fact` trims and cuts only, and the summary becomes the property `pypi.summary`.
  Cargo's `ParsePublish` checks name, version, `rust_version` and dependencies, not description, license,
  keywords, categories, authors, the three URLs or `links`; a remote takes `rust_version` and `links` of the
  upstream's index line as given. RubyGems marshals the whole gem specification, whose strings (`!!str`,
  `!binary`) carry no character rule, into `spec jsonb` and `gem.licenses`.
- **Trigger condition:** An upload, or a file fetched from an upstream, whose metadata text holds U+0000:
  a `METADATA` header, a field of Cargo's publish JSON or index line, a string of a gem's specification.
- **Impact:** The upload ends in a database error instead of a refusal that names the field; the commit of a
  remote file's fill fails on every attempt, so that file cannot be fetched through the remote. No other
  package is affected.
- **Fix recommendation:** Close it at the shared sink: let `attributes` and `SetProperties` refuse (or
  clean) U+0000 in any decoded string, so a format that forgets its own rule fails with a refusal. The
  correct siblings clean per format (Composer `view.go:299-320`, pub `view.go:251`, hex `verify.go:351-366`,
  npm `publish/request.go:176`).
- **Regression test:** In `internal/packages`, `InsertVersion` with attributes that hold the escape for
  U+0000 returns a refusal before the statement; per format, an upload fixture with U+0000 in the summary
  (PyPI), the description (Cargo) and the specification's summary (RubyGems) ends in a 4xx.
- **Dependencies:** Same root as [SR-125](module-08-os-and-infrastructure-formats.md#sr-125) and
  [SR-124](module-08-os-and-infrastructure-formats.md#sr-124); this finding names the shared sink and three more formats.

<a id="sr-248"></a>

### SR-248: The shared dependency rows are cleaned for length only, so a NUL or a non-UTF-8 byte fails the write

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed for PyPI and for a Cargo remote (path read; the refusal by PostgreSQL not run); the
  other producers are listed under Not covered
- **Fixed:** 2026-12-24, with SR-247, by the change "a package whose description, dependencies or annotations hold a NUL
  character is stored instead of failing" (package SRF-TEXT-2; Q-ARCH-1596): `clean` of `dependents` and of `runtimes` puts
  U+FFFD in the place of what the database refuses, before a text is measured and compared. A row is kept and not dropped,
  against the recommendation below.
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/packages/dependents/dependents.go:49-79`, `:94-127`;
  `internal/meta/postgres/queries/package_dependencies.sql:30-39`; `internal/formatdata/pypi/facts.go:45-59`;
  `internal/formats/pypi/dist/requirement.go:61-75`; `internal/formatdata/cargo/facts.go:42-64`;
  `internal/packages/runtimes/runtimes.go:88-104`
- **Description:** `dependents.clean` drops empty names and cuts name, kind and range to a length; it does
  not look at the characters. `Put` writes them as `text[]` parameters. Here the Go strings go to the
  database directly, not through JSON, so bytes that are no UTF-8 survive as well as U+0000. PyPI's range of
  a direct reference is `"@ " + r.URL`, and the URL of a requirement is any run of bytes without a space or
  a tab. Cargo's range is `d.Req`, which a remote takes from the upstream's index line unvalidated.
  `runtimes.clean` checks `utf8.ValidString` of the declared runtime but not U+0000.
- **Trigger condition:** A distribution whose `Requires-Dist` holds a direct reference with U+0000 or a byte
  that is no UTF-8; an upstream Cargo index line whose `req` holds one.
- **Impact:** As in the finding before: the upload's or the fill's transaction fails with a database error;
  a remote's file cannot be stored. One package, not the repository.
- **Fix recommendation:** Make `dependents.clean` and `runtimes.clean` the one place of the rule: drop a row
  (or refuse the write) whose name, kind or range is not valid UTF-8 or holds a control character.
- **Regression test:** In `internal/packages/dependents`, `Put` with a range that holds U+0000 and one with
  the byte 0xFF; assert no statement receives them.
- **Dependencies:** Shares the fix with [SR-247](#sr-247).

<a id="sr-320"></a>

### SR-320: The management API keeps U+0000 in body strings that are bounded by length only

- **Severity / CWE:** Info / CWE-20
- **Status:** Confirmed for a project's description, a token's description and a yank's reason; the other
  fields named are the same rule seen in code but not followed to their statement
- **Fixed:** 2026-12-25, by the change "a request to the management API with a NUL character in a text is refused with the
  field's name instead of ending in an internal error" (package SRI-BODYTEXT-1; R-API-003, Q-API-640). The one scan every JSON
  body passes refuses U+0000 in a value or a member's name with `400` and the field's pointer. Only U+0000: the database takes
  the other control characters. The operation that tests an upstream did not pass the scan and does now. A unit test holds it.
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/api/v1/decode.go:76-93`, `:166`; `internal/api/v1/request_bounds.go:354-362`;
  `internal/project/crud.go:22-45`, `:111-113`; `internal/meta/postgres/queries/project.sql:63-69`;
  `internal/auth/token/service.go:272-283`, `:608`; `internal/meta/postgres/queries/identity.sql:659-662`;
  `internal/api/v1/yank_api.go:34-35`, `:67`
- **Description:** `StrictUnmarshal` and the string backstop of `request_bounds.go` check syntax, unknown
  members and length. Neither refuses a string with U+0000, which a JSON body carries as an escape. Fields
  with a rule of their own are safe (`properties.CheckKey`, `plainText` of the malware and signature
  handlers, names with a pattern); free texts are not. Followed to the statement: a project's description
  (`crud.go` checks length and bidirectional controls), a token's description (`checkDescription`), the
  reason of a yank (rune count only; Cargo, PyPI, RubyGems, pub). Same length-only rule, not followed to the
  statement: `internal/repository/validate.go:96,99`, `internal/bastionmain/registrations.go:205,869`,
  `internal/ci/mappings_validate.go:100`, `internal/ci/issuers_validate.go:130`, `internal/ci/delegations.go:235`,
  `internal/authz/validate.go:352`, `internal/authz/exposure_service.go:341`, `internal/support/params.go:112-115`,
  `internal/properties/sets/sets.go:449`, `internal/sysstate/store.go:395-398,478`,
  `internal/remotecuration/requests/requests.go:280,571,697`, `internal/remotecuration/rules/store/store.go:168`,
  `internal/proxy/offline/offline.go:311`, `internal/vuln/triage/triage.go:137`.
- **Trigger condition:** An authenticated caller with the permission for the write sends a body whose free
  text holds the escape for U+0000.
- **Impact:** The caller's own request ends in an internal error and an error log line instead of a 400
  with the field. No other caller is affected; the cost is noise in the error rate and one rule missing in
  the one place that could hold it for every handler.
- **Fix recommendation:** Refuse U+0000 (and other C0 controls except tab, line feed and carriage return)
  in every string of a management API body in the backstop of `request_bounds.go`, with the field's pointer.
- **Regression test:** In `internal/api/v1`, a table test over the routes of the OpenAPI document: a body
  with U+0000 in each string member answers 400 with that member's pointer.
- **Dependencies:** Root of [SR-308](module-19-shared-format-machinery.md#sr-308) on the body side; related to
  [SR-096](module-05-management-api-n-to-z.md#sr-096).

<a id="sr-321"></a>

### SR-321: A Hugging Face commit's summary and description and a tag's message are bounded by length only

- **Severity / CWE:** Info / CWE-20
- **Status:** Confirmed (path read; the refusal by PostgreSQL not run)
- **Fixed:** 2026-12-23, with SR-047, by the change "tags, branches and file names of a Hugging Face model follow the same rules
  as every other path, and a model holds at most 10,000 branches and tags" (package SRF-HF-1; R-HF-025, R-HF-038, Q-HF-186): a
  control character other than tab, line feed and carriage return in one of the three texts is refused with 400 where the length
  is checked.
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/formats/huggingface/commit.go:158-175`, `:462`; `internal/formats/huggingface/local.go:151`;
  `internal/formatdata/huggingface/local.go:34`, `:65`;
  `internal/meta/postgres/queries/huggingface_local.sql:8-10`; `internal/formats/huggingface/refs_write.go:200-214`;
  `migrations/00268_huggingface_local.sql:20-21`, `:44`
- **Description:** The header of a commit is decoded from the client's JSON line; its summary is bounded at
  1024 bytes and its description at 64 KiB, the message of a tag by `maxTagMessage`. None has a character
  rule, and all three are written as `text`. The paths of the same commit are checked (`checkCommitPath`,
  `ValidFilePath` refuse control characters).
- **Trigger condition:** A writer of a local Hugging Face repository commits with U+0000 in the summary or
  the description, or creates a tag with it in the message.
- **Impact:** The writer's own commit or tag ends in a database error after the files were taken, instead
  of a 400. No other caller is affected.
- **Fix recommendation:** Refuse a control character other than tab and line feed in the three texts where
  their length is checked.
- **Regression test:** In `internal/formats/huggingface`, a commit whose summary holds U+0000 answers 400
  and writes no row.
- **Dependencies:** Beside [SR-047](module-19-shared-format-machinery.md#sr-047), which is the tag's name.

<a id="sr-322"></a>

### SR-322: List cursors of jobs, delivery rules and cleanup hand their key values to SQL casts unchecked

- **Severity / CWE:** Info / CWE-20
- **Status:** Confirmed (path read; the refusal by PostgreSQL not run)
- **Fixed:** 2026-12-25, by the same change as SR-095 (a rider of the package SRL-CURSOR-1; R-API-010, Q-API-2110): only a
  cursor Quader sealed for the same list opens, so no value a client wrote reaches a statement. Everything else is `400
  invalid_cursor`. A unit test holds it.
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/api/edge/list.go` (`decodeCursor`); `internal/api/v1/jobs_api.go:148`, `:189-191`;
  `internal/meta/postgres/queries/api.sql:64`; `internal/api/v1/delivery_rules_api.go:133-143`;
  `internal/remotecuration/rules/store/store.go:588-597`;
  `internal/meta/postgres/queries/delivery_rules.sql:67-68`; `internal/api/v1/cleanup_api.go:478`, `:493-503`,
  `:524`, `:563`; `internal/meta/postgres/queries/cleanup.sql:116`, `:388`, `:470`
- **Description:** A list cursor is base64url JSON with the key values and a fingerprint of the query; it
  is not signed, so a caller can write one. Each handler has to check the key values it hands to SQL. The
  jobs list passes the time and the ID to `after_at::text::timestamptz` and `after_id::text::uuid` as given;
  the delivery rules list does the same; the three cleanup lists parse the time but pass the ID as given to
  `after_id::text::uuid`. Lists whose key is a text hand it on as given, so only U+0000 is refused there:
  `groups_api.go:203`, `auth_services.go:160`, `bastion_projects_api.go:32`, `cache_api.go:251`,
  `ownership_api.go:148`, `vulnerabilities_views_api.go:380`, `cleanup_api.go:337`, `ansible_tombstones.go:38`
  (all in `internal/api/v1` or the Ansible format).
- **Trigger condition:** A caller who may read the list sends a cursor it built itself, with the query's
  fingerprint and a key that is no UUID or no timestamp.
- **Impact:** The caller's own request answers an internal error instead of `invalid_cursor`. Read-only
  statements, no transaction of another caller.
- **Fix recommendation:** Give `edge` a typed cursor key (`UUID`, `Time`, `Text` without control characters)
  so a handler cannot forget the check, as `trash_api.go:92-101` and `backups_api.go:406-417` do by hand.
- **Regression test:** In `internal/api/v1`, for each list a cursor with a correct fingerprint and the key
  `x` answers 400 `invalid_cursor`.
- **Dependencies:** More instances of [SR-288](module-12-bastion.md#sr-288).

<a id="sr-323"></a>

### SR-323: A Bastion's served rows and status texts go to jsonb with U+0000 kept, and the refused batch is sent again

- **Severity / CWE:** Info / CWE-20
- **Status:** Confirmed for the path (only a holder of a Bastion's token can trigger it; a Bastion of this
  code writes closed texts, `internal/bastion/handover/outcomes.go:52-56`)
- **Fixed:** 2026-12-25, by the same change as SR-320 (package SRI-BODYTEXT-1; R-BAS-016, R-BAS-039, Q-ARCH-1596). A report with
  U+0000 in any text is refused with `400` before it is stored, which a Bastion does not send again. A Bastion replaces the
  character in the path and the user agent it reports, so no client's request costs a batch. Unit tests hold it.
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/bastion/iface/served.go:60-93`; `internal/bastionmain/served.go:44-125`;
  `internal/meta/postgres/queries/bastion_downloads.sql:22-23`; `internal/bastion/iface/usage.go:258-330`;
  `internal/bastionmain/report.go:207-234`; `internal/meta/postgres/queries/bastion_contact.sql:104-111`;
  `internal/bastionmain/downloads.go:136-178`
- **Description:** `ServedReport.Validate` checks that a repository's name is not empty and at most 1024
  bytes; `ReplicaStatus.Validate` checks lengths of the handover and failure texts. Both are marshalled and
  cast (`rows::text::jsonb`, `status::text::jsonb`). A text with U+0000 passes validation and is refused by
  the cast. `Accept` fails the batch on that error, and the Bastion keeps a failed batch and sends it again.
  The usage rows of the same report are safe: the usage buffer bisects on a data error and sets the key
  aside (`internal/limits/usage/buffer.go:347-383`).
- **Trigger condition:** A report signed with a Bastion's token whose served row or status text holds
  U+0000: a Bastion of another build, or a token in the wrong hands.
- **Impact:** That Bastion's reports are refused with an internal error until its spool drops the batch; its
  download counts and status stay stale. The main installation's other writes are not touched.
- **Fix recommendation:** Let the two `Validate` functions refuse a control character in every text they
  bound, so the answer is a 400 the Bastion does not repeat.
- **Regression test:** In `internal/bastion/iface`, `Validate` of a served report and of a status with
  U+0000 in a text returns an error.
- **Dependencies:** Beside [SR-289](module-12-bastion.md#sr-289) of the
  Bastion module's review; same repeat as [SR-188](module-16-sql-coordination-deployment-secrets.md#sr-188).

<a id="sr-324"></a>

### SR-324: A sign-in and a CI token exchange store the User-Agent with bytes that are no UTF-8

- **Severity / CWE:** Info / CWE-20
- **Status:** Confirmed for the path (Go's server lets header bytes from 0x80 pass:
  `httpguts.ValidHeaderFieldValue` refuses control bytes only; the refusal by PostgreSQL not run)
- **Fixed:** 2026-12-24, by the change "a sign-in, a command-line login or a CI token exchange no longer fails when the client's
  User-Agent holds broken characters" (package SRI-AUTH-2; R-ARCH-028, Q-ARCH-1596, Q-ARCH-1710). The three writers of a
  User-Agent store valid UTF-8, cut by characters; one step each in the integration areas `login` and `ci` holds it. The
  `client_id` of the device login went to a text column in the same way; since 2026-12-25 one that is no UTF-8 is refused with
  `invalid_request` (SRF-DEVICEID-1, R-AUTH-036).
- **Module:** Sweep: A foreign text or number reaches a PostgreSQL parameter or cast in a form the database
  refuses, so a transaction, a batch or a sweep fails instead of the input being refused
- **Location:** `internal/httpserver/chain.go:356`; `internal/api/login/login.go:153`, `:267`;
  `internal/auth/session/store.go:661`, `:744-749`; `internal/meta/postgres/queries/login.sql:125-134`;
  `internal/ci/exchange_tx.go:455`, `:509-519`; `internal/meta/postgres/queries/ci_exchange.sql:76`
- **Description:** The chain copies `r.UserAgent()` as received. The session store cuts it to 512 bytes
  with a byte slice (`truncate`), which can end inside a character, and writes it as `text`. `boundedAgent`
  of the CI exchange cuts on a character boundary only when the header is longer than 1024 bytes; a shorter
  header with bytes that are no UTF-8 is returned unchanged and written as `text`. The audit writer's `clip`
  and the request log's `clipField` do repair the same header.
- **Trigger condition:** A sign-in or a token exchange whose `User-Agent` holds a byte sequence that is no
  UTF-8, or a sign-in whose `User-Agent` is longer than 512 bytes with a multi-byte character across byte
  512.
- **Impact:** That caller's own sign-in or exchange ends in an internal error after the provider's answer
  was already used (the authorization code is spent). No other caller is affected.
- **Fix recommendation:** Clean the header once where the chain reads it (`strings.ToValidUTF8`, cut on a
  character boundary), so every later writer gets a storable text.
- **Regression test:** In `internal/auth/session`, `Create` with a `UserAgent` of 511 ASCII bytes followed
  by a two-byte character stores valid UTF-8; in `internal/ci`, `boundedAgent` of the byte 0xFF returns
  valid UTF-8.
- **Dependencies:** The correct sibling is the audit writer's `clip`; compare
  [SR-182](module-16-sql-coordination-deployment-secrets.md#sr-182).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

None.

## Checked and found sound

| Defence | Where |
|---|---|
| `storage.quota` is parsed with `strconv.ParseInt` before it is stored; the SQL casts through numeric | `internal/repository/storage.go:52-61`, `internal/meta/postgres/queries/quota.sql:62` |
| `mergedMetadataTtlSeconds` is a typed `*int` | `internal/repository/virtual.go:49`, `internal/meta/postgres/queries/deb_virtual.sql:59` |
| `notFoundTtlSeconds` is typed and marshalled again before it is stored | `internal/repository/remote.go:292`, `internal/repository/validate_remote.go:94`, `:444-450`, `internal/meta/postgres/queries/rpm_virtual.sql:71` |
| A token's last-used address is parsed with `netip` and its zone dropped before `::inet` | `internal/auth/token/lastused.go:66-74`, `internal/meta/postgres/queries/identity.sql:764` |
| The client address of the chain has no IPv6 zone, so the `::inet` casts of sign-in, CI and Bastion contact hold | `internal/httpserver/clientaddr.go:185-188`, `:342-350` |
| The usage buffer bisects a batch on a data error and sets the refused key aside | `internal/limits/usage/buffer.go:347-383`, `internal/limits/usage/cleanup.go` |
| A Bastion's usage rows are bounded before the buffer | `internal/bastionmain/report.go:107-175` (`boundedUsage`) |
| A Bastion's download event is checked against a UUID pattern before `::uuid` | `internal/bastionmain/downloads.go:323-354` (`validEvent`, `kinds`), `internal/bastionmain/spooled.go` |
| Claims of a principal: U+0000 and bytes that are no UTF-8 become U+FFFD before jsonb | `internal/auth/principal/claimstate.go:93-104` |
| The audit writer clips text on a character boundary, removes U+0000 and drops a row on a data error only | `internal/audit/row.go:186-196`, `internal/audit/recorder.go:167` |
| An upstream's words in a failure are cleaned and cut | `internal/proxy/failure.go` (`cleanExcerpt`) |
| Helm's `sanitize` for every text field but the annotations; the chart archive reader drops non-printables | `internal/formats/helm/chart/chart.go:211-227`, `internal/formats/chartarchive/images.go:97`, `chartarchive.go:203-217` |
| Composer and pub clean a version's attributes of U+0000 | `internal/formats/composer/view.go:299-320`, `internal/formats/pub/view.go:251` |
| Hex checks the metadata's text and the retirement message | `internal/formats/hex/verify.go:351-366`, `internal/formats/hex/retire.go:134-135` |
| VS Code extensions, npm, NuGet and OCI check their facts before the write | `internal/formats/vsx/checks.go:143`, `internal/formats/npm/publish/request.go:176`, `internal/formatdata/npm/store.go:454`, `internal/formatdata/nuget/store.go:114`, `internal/formats/oci/manifest/config.go:234`, `manifest.go:295` |
| npm's dependency rows are checked before `dependents.Put` | `internal/formatdata/npm/dependencies.go:58` |
| Property keys and values of the management API | `internal/properties` (`CheckKey`, `CheckValue`) |
| Free texts of the malware and signature handlers go through `plainText` | `internal/api/v1/malware_api.go:550-555`, `internal/api/v1/signatures_api.go:273-278` |
| Hugging Face revisions and file paths refuse control characters; the parent commit is checked as hex | `internal/formats/huggingface/names.go:129-158`, `internal/formats/huggingface/commit.go` |
| Cursor keys checked before the cast: trash, backups, CI issuances (`principal.IsID`), findings, storage history, malware, signature findings and gates, Ollama keys, tokens, damaged storage | `internal/api/v1/trash_api.go:92-101`, `backups_api.go:406-417`, `internal/ci/issuances.go:395-402`, `internal/vuln/report/findings.go:191-196`, `storage_history_api.go:252`, `malware_api.go:366-375`, `signatures_findings.go:86-95`, `ollama_keys_api.go:114`, `tokens_api.go:509`, `storage_damaged_api.go:64-72` |
| The Ansible tasks cursor checks the UUID; the items children cursor refuses U+0000 | `internal/formatdata/ansible/local_store.go:489-493`, `internal/items/children.go:177` |
| Cursors that compare `id::text` with the text and cast nothing | `internal/meta/postgres/queries/delivery_requests.sql:97`, `remote_downloads.sql:166`, `:310-312`, `:456-458`, `internal/audit/store.go:232` |
| A fill's binding is cut on a character boundary | `internal/uploads/fill.go:279-289` (`fillBinding`) |
| Text of an upstream's package page for the catalogue is made valid UTF-8 and cut by characters; it is shown, not stored | `internal/mirror/discover/about.go:156-162`, `:198-204` |
| The CLI sign-in cuts its `User-Agent` on a character boundary | `internal/auth/clilogin/store.go:68-76` |
| The named siblings of the task, read as the reference: `debfile.text`, `providerdocs.noNUL`, `moduledoc.Text`, `repository.CheckPath`, `catalogue.CheckName`, typed `*int` of `oci_settings_api.go` | `internal/formats/deb`, `internal/formats/terraform`, `internal/repository`, `internal/catalogue`, `internal/api/v1/oci_settings_api.go` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| About 430 of the 444 statements that cast a parameter to `jsonb` | Sampled by writer (packages, signatures, Helm, Cargo, RubyGems, Bastion, jobs); the rest not opened one by one |
| The `::text::uuid` parameters behind path and query parameters that `api/openapi.yaml` types as a plain string (`id`, `bulkId`, `downloadId`, `syncId`, `principalRef`, query `actor`, `principal`, `resourceId`, `traceId`) | Hundreds of sites; only the cursor paths and the ones named above were followed |
| Facts, properties and table text of Go, Conan, CRAN, Maven, Debian, RPM beyond `SOURCERPM`, conda beyond the about file, NuGet tables, npm tables, OCI annotations, Ollama, Terraform beyond the two named siblings, VS Code tables, ClamAV, Composer's tables and remote, pub's pubspec values | Time; PyPI, Cargo, RubyGems, Helm and Hugging Face were followed in full |
| The other producers of `dependents.Dependency`: conda, Maven, Composer, Go, RubyGems, Ansible, hex, CRAN, Debian, Helm, pub, NuGet, Conan | Only PyPI, Cargo and npm were followed to the row |
| `SignatureInsertRows` (`subject_names::text[]`, the publisher as `jsonb`) and `convert_from(evidence, 'UTF8')::jsonb` (`signature_trust.sql:569`, `:624`) | Seen, not followed to their inputs |
| The OpenPGP, raw key and npm registry signature schemes | Only the sigstore scheme was read for the text it returns |
| SCIM, the sign-in's claims beyond `claimstate.go`, the CI exchange's claims (`ci_exchange.sql:73`) | Not reached |
| The assistant's turns, the vulnerability sync, the texts of a malware verdict | Not reached |
| `worker_load.sql:38`, `deb_virtual.sql:138`, `malware_database.sql:40`, `files.sql:281`, `cleanup.sql:212`, `:307`, `audit.sql:249` | Cast sites listed from the grep, not opened |
| Format settings whose schema says `"type": "integer"` and that are read in Go rather than cast in SQL | Only the retention, quota and TTL settings were followed |
| What the proxy engine answers after a failed `OnFill` (a stale entry or an error) | Named in two findings as not traced |
| Whether a body with bytes that are no UTF-8 can reach a `text` parameter outside JSON (form bodies, multipart field values, path segments after decoding) | Only JSON bodies, headers and archive metadata were followed |

## Notes

- The class has four roots, and a fix at each closes its instances together: the two JSON decoders and the
  length backstop of the management API have no rule for U+0000; `packages.attributes` trusts `json.Valid`;
  `dependents.clean` and `runtimes.clean` look at length (and UTF-8) only; a list cursor is unsigned and its
  keys are checked per handler.
- Only two writers map a data error of PostgreSQL (SQLSTATE class 22) to "set this input aside": the audit
  writer and the usage buffer. Every job that writes foreign text in a loop over due rows needs the same
  rule or a clean input; the signature check job is the one found without either.
- Go's `encoding/json` turns bytes that are no UTF-8 into U+FFFD on both decode and encode, so a value that
  goes through JSON can only carry U+0000; a Go string handed to a `text` or `text[]` parameter directly can
  carry both.
- Sibling places: 78 listed (the places of the ten findings, the rows of the sound table and of the Not
  covered table), 54 read to the statement.
