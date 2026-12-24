# Security fixes · Low findings · group `crypto-scanners`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-IMGSCAN-1 | SRL-ANALYSIS-1 |
| SRL-RPM-1 | SRL-RPMFILES-1 |
| SRL-LIST-1 | SRL-LISTTEXT-1 |
| SRL-CHART-1 | SRL-CHARTKEYS-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-144 | A Sigstore bundle is known to a trust root without a log entry and without a certificate-transparency check | holds as reported | fix | SRL-SIGSTORE-1 |
| SR-145 | Quader makes and accepts RSA keys for its own signing identity | holds as reported | fix | SRL-SIGNKEY-1 |
| SR-146 | The chart offers RSA from 2048 bits for Quader's own TLS and signing certificates | holds differently | fix | SRL-CHARTKEYS-1, SRL-SIGNKEY-1 |
| SR-147 | A DSA key of any size passes as an upstream archive key | holds as reported | fix | SRL-PGP-1 |
| SR-148 | The refresh of the public trust root starts at the embedded TUF root each time and keeps no trusted metadata | holds as reported | fix | SRL-TUF-1 |
| SR-169 | The worker holds a scanner's whole analysis in memory, 256 MiB per run and two runs at a time | holds as reported | fix | SRL-ANALYSIS-1 |
| SR-172 | A remote RPM repository passes any other upstream file through a Metadata route, past the malware gate | holds as reported | fix | SRL-RPMFILES-1 |
| SR-205 | Package list search text has no length bound and becomes a regular expression in every format's statement | holds as reported | fix | SRL-LISTTEXT-1 |

## Packages

### SRL-ANALYSIS-1: An image with an enormous package list can no longer exhaust the memory of the worker that receives its analysis.

- **Findings:** SR-169
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. Rule: the worker holds of a scanner's answer no more than what it stores, the scanner's gzip of at most 64 MiB (MaxStoredAnalysisBytes), and checks the document while it arrives. Enforced in readAnalysis of internal/vuln/imagescan/client.go.
  2. The answer must carry Content-Encoding: gzip (the scanner always sends it); another answer is analyser_failed.
  3. The compressed bytes are kept as they arrive, collected in pieces and joined once (no doubling buffer), at most 64 MiB; more is report_too_large, final, and the rest is not read. These bytes are what PutSBOM stores: 'kept as answered' of R-VULN-043 becomes literal.
  4. The same bytes are unpacked as a stream into the walk: one gzip member with nothing after it, at most 256 MiB decoded (report_too_large), one JSON document with nothing after it, CycloneDX with a specVersion, at most 1,000,000 components.
  5. The nesting bound of 32 is counted in the walk's own recursion; bomDepth over the raw bytes goes.
  6. One string or number of the document is at most 4 MiB, enforced by a small reader in front of the JSON decoder, because the decoder holds a whole token; more is analyser_failed with the bound in the sentence. Decision: 4 MiB, far above anything an analyser writes into a component, small enough that the decoder's buffer stays a few MiB.
  7. analyse of service.go loses gzipBytes and the late size comparison; Analysis carries the compressed bytes, the decoded size (for the log line) and the package count.
  8. The codes, their finality and the scanner's side are unchanged. The comment on the worker's memory in the chart's values says what one call holds: up to three times the stored bound for the moment it is stored, times the calls in flight (as built: the database driver copies it twice more).
- **Where:** internal/vuln/imagescan/client.go (readAnalysis, Analysis), analysis.go (CheckAnalysis on a reader, the walker's depth, the token bound), service.go (analyse; gzipBytes removed) and their tests; the comment at worker.resources in deploy/helm/quader/values.yaml.
- **Tests:** Unit, internal/vuln/imagescan, bounds lowered through the existing unexported variant, kilobytes, milliseconds each: (1) the stored bytes are the answered gzip byte for byte and the packages are counted; (2) an answer whose compressed size passes the bound ends report_too_large and the body is read no further (a counting reader); (3) nesting of 33, one string above the token bound, data after the document and a second gzip member are each refused with their code; (4) an answer without gzip is analyser_failed. The existing cases of TestR_VULN_043 keep their documents. No integration case is added; the leg vulnimage gains nothing.
- **Gate:** vulnimage
- **Docs:** docs/spec/vulnerability-scanning.md (R-VULN-043: the bounds and where each applies, the token bound; R-VULN-041: the answer is gzip; one new Q-VULN block); docs/decisions.md; docs/developer/vulnerabilities.md; docs/security/image-scanning.md where it says what the worker does with the scanner's answer; docs/manual/reference/helm-values.md if the worker's memory comment is rendered there.
- **Depends on / collides with, by its decider:** SRF-IMG-1 (queued) changes internal/vuln/imagescan/layout.go, another file of the same package and the same area vulnimage: not side by side, the later landing rebases. SRF-PANIC-1 (queued) changes service.go around line 360, another function: the later landing rebases. SRF-MALMEM-1 (queued) lands after this one, so that the chart's memory check counts this figure and rebases the values comment.
- **What a user or administrator notices:** Nothing for real images; a worker is no longer killed by two oversized analyses arriving together.
- **Shares files with** (not built side by side): SRF-PANIC-1, SRL-CHARTKEYS-1, SRL-BAKENC-1, SRL-SIGNKEY-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-169** (holds as reported): The worker holds a scanner's whole analysis in memory, 256 MiB per run and two runs at a time

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: keep the scanner's gzip and check it as a stream | readAnalysis demands Content-Encoding: gzip and keeps the compressed bytes as they arrive, at most 64 MiB (MaxStoredAnalysisBytes; more is report_too_large). At the same time it unpacks them through the bounded reader into the walk. The depth check becomes part of that reader and also refuses one string above a constant, say 1 MiB, since a JSON decoder buffers a whole token. The kept bytes are what PutSBOM stores. | Nothing for real images. A run holds at most 64 MiB instead of several hundred. The refusals and codes stay. | No spool, no setting, no second compression, less code in service.go. 'Kept as answered' (R-VULN-043) becomes literally true. The bound that mattered at the end is now applied at the start. | The stored gzip is then written by the scanner and not by the worker; the only reader that unpacks it is a scanner pod, with the same bounds. |
  | B: spool file | The answer goes into a file of the worker's spool, which is walked and compressed from there. | Nothing visible. | Small change of the walk. | Needs room in the spool budget and its validation in the chart, clean-up after a crash, and still the second compression into memory. |
  | C: lower the bound to 64 MiB decoded | MaxAnalysisBytes becomes 64 MiB on both sides. | An image with a very long package list ends as report_too_large and shows no findings. | One constant. | Refuses large real images (how large their analyses get was not measured) and still holds about three copies in memory. |

  **Chosen:** Option A, in SRL-IMGSCAN-1: the worker keeps the scanner's gzip as answered, at most 64 MiB (more is
  report_too_large, final), and checks the document as a stream while it arrives: one gzip member, at most 256 MiB decoded, one
  JSON document with nothing after it, nesting of at most 32 counted in the walk, and no single string or number above 4 MiB (my
  constant; the pre-assessment said 'say 1 MiB'). An answer without Content-Encoding: gzip is analyser_failed. gzipBytes and
  bomDepth go.

  **Why:** Anyone who may push images can make the worker hold several hundred MiB per run, two runs at a time, in a pod limited
  to 1 GiB that runs every other background job. The fix removes work (an unpack and a second compression) instead of adding a
  spool or a setting, and the peak then follows from one constant that already bounds what is stored, so the missing measurement
  is no longer needed. 4 MiB for one token leaves a wide margin over anything Trivy, Syft or Grype write into a component and
  still keeps the decoder's buffer small.

  **Checked in the code by the decider:** Read internal/vuln/imagescan/client.go readAnalysis (259-289): io.ReadAll of up to
  MaxAnalysisBytes+1 (256 MiB, client.go:75) decoded bytes. service.go analyse (541-560): CheckAnalysis over the []byte, then
  gzipBytes into a second buffer (647-657), and only then the comparison with MaxStoredAnalysisBytes (64 MiB, detect.go:64).
  analysis.go: bomDepth scans the whole []byte before the token walk. vulnerabilities.images.concurrency defaults to 2
  (config/vulnerabilities.go:41); the worker's memory limit in the chart is 1Gi and its comment counts one analyser of the
  detection, not this (values.yaml:180). The scanner always answers gzip (internal/vuln/scanner/scanner.go send, 469-501) and
  the client sets Accept-Encoding itself (client.go:221), so Go's transport does not unpack and the header reaches readAnalysis.
  The pre-assessment is right. Two things it does not say: encoding/json's Decoder holds a whole token, so without a bound on
  one string a single 256 MiB string still fills memory in a streamed walk (it names the bound, I confirm it is needed); and a
  growing buffer for the kept bytes doubles, so the kept gzip must be collected in pieces. Still unmeasured: the size of the
  analysis a crafted image really yields.


### SRL-LISTTEXT-1: A search text in any list is at most 256 characters and can no longer make the database compile a pattern of megabytes, a filter with a broken character is refused instead of causing an internal error, and a SCIM list request with an absurd start index answers an empty page

- **Findings:** SR-205, SR-222, SR-249, SR-308. As built, with a second commit: the UI's search fields hold the bound themselves, cut a longer text and say so (Q-UI-2626).
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built (the part `crypto-scanners/SRL-LIST-1`):**
  1. Rule one, every list: a filter value is valid UTF-8 and holds no NUL; else 400 malformed_request that names the parameter (UnreadParam). Enforced in ParseList of internal/api/edge/list.go for every declared filter, before the fingerprint and the cursor.
  2. Rule two, search text: the filters q and keyword hold at most 256 characters (runes); else 422 validation_failed with AtMost(name, 256, characters). Enforced in ParseList by the filter's name. Decision: by name, not a bound on every filter (path and package filters are legitimately long) and not a field of ListSpec (every list would have to set it). 256 is the number the malware and signature lists already state.
  3. The two handlers with their own 256 check (malware_api.go, signatures_findings.go) lose it. A list with a stricter bound it enforces itself (the documentation search, the suggestions) keeps it.
  4. The usage lists read q beside ParseList (usage_api.go around line 732, four operations): they apply the same two rules through one exported helper of the edge package.
  5. The VS Code REST search (internal/formats/vsx/restsearch.go, restSearchParams) refuses query and category above the format's MaxValue (511 characters) with its own invalid-query answer, as the gallery query does.
  6. The API description says maxLength 256 on every q and keyword of a list that has no stricter enforced bound; the delivery rules' 1024 becomes 256. Where the description names a lower number that the handler does not enforce (a Bastion's projects, a project's principals: 128), the builder makes the handler enforce it or the description say 256, so that description and code agree. The generated server and web types are regenerated.
  7. Not built: a refusal inside textfold.Pattern (it has no error to return and about 46 callers) and an architecture test.
- **Where (the part `crypto-scanners/SRL-LIST-1`):** internal/api/edge/list.go; internal/api/v1/malware_api.go, signatures_findings.go, usage_api.go; internal/formats/vsx/restsearch.go; api/openapi.yaml and internal/api/v1/openapi.yaml with the generated code and web/src/app/api/generated/schema.d.ts.
- **Tests (the part `crypto-scanners/SRL-LIST-1`):** Unit, internal/api/edge, bytes, microseconds: ParseList with a q of 257 characters answers 422 with the pointer q; 256 characters of umlauts pass; a q, and a filter of another name, with a NUL or with invalid UTF-8 answer 400 naming the parameter; a path filter of 1,000 characters passes. Unit, internal/api/v1: the usage list refuses a q of 257 characters. Unit, internal/formats/vsx: restSearchParams refuses a query of 512 characters and takes 511. The existing cases of the malware and signature lists show that their 256 still holds. No integration case is added; no CI leg gains a second.
- **Gate (the part `crypto-scanners/SRL-LIST-1`):** api, packages, search, malware, signatures, vsxlocal, conventions
- **Docs (the part `crypto-scanners/SRL-LIST-1`):** docs/spec/api-and-ui.md (R-API-011: the two rules and their answers; one new Q-API block); docs/decisions.md; docs/developer/http-api.md (the list conventions); docs/security/api-edge.md (the bound on search text, under the request bounds); docs/spec/formats/vsx.md where the REST search's parameters are listed.
- **Depends on / collides with, by its decider (the part `crypto-scanners/SRL-LIST-1`):** api/openapi.yaml and internal/api/v1/openapi.yaml are changed by several queued packages in other places: the later landing rebases and regenerates. SRF-TEXT-2 (queued) is the same character rule on writes, in other files. SRF-FILES-1 and SRF-QUEUE-1 (queued) change list handlers of internal/api/v1 in other functions.
- **What a user or administrator notices (the part `crypto-scanners/SRL-LIST-1`):** A search text above 256 characters is refused with a sentence that names the bound; a filter value with a NUL or broken UTF-8 answers 400 with the parameter's name instead of an internal error.
- **What is built (the part `sweeps-gates/SRL-LISTQUERY-1`):**
  - The rule: a search text is bounded where it is read, and no text of any length becomes a pattern for the database.
  1. **`ParseList`** refuses a value of the filters `q` and `keyword` over 256 characters with 422 (`RefusedParam(errs.AtMost(name, 256, errs.UnitCharacters))`), for every list that declares them. The two private checks go (`malware_api.go:347`, `signatures_findings.go:66`). Decision: 256, the number two lists already use. Decision: only the search text, because other filters carry comma lists of names a bound would refuse.
  2. **VS Code REST search.** `restSearchParams` refuses `query` and `category` over `query.MaxValue` (511) with `invalidQuery`, as the gallery does.
  3. **`textfold.Pattern`** gives a pattern no text matches for a folded text over 1024 code points; an empty text stays no filter. Decision: match nothing, not a cut, which would match other rows. 1024 lies above every edge bound, so a bounded caller never meets it. It closes the searches of the formats' own protocols (cargo's `q` was shown open). The builder reads the callers for one that negates the pattern; none is expected.
  4. **OpenAPI.** `maxLength: 256` at every `q` and `keyword` of a list; the generated copies follow.
  5. **SCIM.** `page`: `start = min(max(n, 1), math.MaxInt32)`.
  - No row limit for `VsxSearch`: with the text bounded it is the search the format orders and counts.
- **Where (the part `sweeps-gates/SRL-LISTQUERY-1`):** `internal/api/edge/list.go`; `internal/api/v1/malware_api.go`, `signatures_findings.go`; `internal/formats/vsx/restsearch.go`; `internal/textfold/textfold.go`; `internal/scim/service.go`; `api/openapi.yaml` with the generated clients.
- **Tests (the part `sweeps-gates/SRL-LISTQUERY-1`):**
  - Unit, under 3 KB, microseconds to milliseconds:
  - `internal/api/edge`: `q` of 256 characters passes, 257 is 422 naming `q`; `keyword` the same; a `repository` comma list of 300 characters passes.
  - `internal/formats/vsx`: a `query` of 512 characters is refused.
  - `internal/textfold`: 1024 code points give the usual pattern, 1025 the one that matches nothing, an empty text the empty pattern.
  - `internal/scim`: `startIndex` 0, 2147483649 and 4294967297 give a start from 1 to `MaxInt32`.
  - Integration `cargolocal`, one request: `api/v1/crates?q=` of 2,000 characters answers 200 with no crate, which shows that PostgreSQL takes the pattern. 2 KB, under 0.1 s on the running stack.
- **Gate (the part `sweeps-gates/SRL-LISTQUERY-1`):** Integration `api`, `packages`, `malware`, `signatures`, `vulnapi`, `identity`, `cargolocal`, `vsxlocal`, `vsxremote`, `vsxvirtual`, `tfprovider`, `conventions`; `generate-check`.
- **Docs (the part `sweeps-gates/SRL-LISTQUERY-1`):** Spec: `api-and-ui.md` R-API-011 (the bound of a search text), `formats/vsx.md` R-VSX-010, `identity-and-authentication.md` R-AUTH-039 (paging past the end). Security: `docs/security/api-edge.md`. Developer: `http-api.md`, `search.md` (the pattern's bound). Manual: `docs/manual/reference/api.md`.
- **Depends on / collides with, by its decider (the part `sweeps-gates/SRL-LISTQUERY-1`):** SRL-FINDS-1 changes other functions of `malware_api.go`: not side by side, either order. `api/openapi.yaml` is touched by several packages of the plan in other places: the later landing rebases. A package that takes SR-205 or SR-308 has the same place of the fix (`ParseList`).
- **What a user or administrator notices (the part `sweeps-gates/SRL-LISTQUERY-1`):** A search text over 256 characters in a list is refused with a sentence naming the bound; the VS Code REST search refuses a `query` over 511 characters. A search of a format's client with a text over 1024 characters finds nothing.
- **Shares files with** (not built side by side): SRL-REPOFILTER-1, SRL-FINDS-1, SRL-ACTORNAMES-1, SRL-SEARCHGUARD-1, SRL-LIMITRULES-1, SRL-LIMITVIEW-1
- **Settled across the groups (this holds where it differs from the points above):** Built once in ParseList of internal/api/edge/list.go. Both parts agree: the filters q and keyword hold at most 256 characters, else 422 through RefusedParam(errs.AtMost(name, 256, characters)), by the filter's name and for every list; the private checks of malware_api.go (:347) and signatures_findings.go (:66) go; VS Code's REST search refuses query and category above 511 with its own invalid-query answer. Where they differ: (1) crypto-scanners' first rule is added: every declared filter value is valid UTF-8 without NUL, else 400 malformed_request naming the parameter, before the fingerprint and the cursor; its exported helper serves the usage lists, which read q beside ParseList (usage_api.go around :732). (2) textfold.Pattern: sweeps-gates holds. A folded text over 1024 code points gives a pattern no text matches; crypto-scanners declined a refusal there because the function has no error to return, and this needs none. It closes the searches of the formats' own protocols (cargo's q). The builder reads the callers for one that negates the pattern. (3) OpenAPI: crypto-scanners' wording holds: maxLength 256 on every q and keyword that has no stricter enforced bound; where the description names a lower number the handler does not enforce (128 at a Bastion's projects and a project's principals) the handler enforces it or the description says 256; the delivery rules' 1024 becomes 256. (4) SCIM's start index (SR-249) rides unchanged: start = min(max(n, 1), math.MaxInt32). Closes SR-205, SR-222 and SR-249, and by crypto-scanners' reading SR-308 (the NUL in a filter) of another group. Gate: the union (api, packages, search, malware, signatures, vulnapi, identity, cargolocal, vsxlocal, vsxremote, vsxvirtual, tfprovider, conventions, generate-check).
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-205** (holds as reported): Package list search text has no length bound and becomes a regular expression in every format's statement

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one bound for search text where every list is read | ParseList holds the filters q and keyword to 256 characters, valid UTF-8 and no NUL, and answers 422 validation_failed with AtMost, for every list at once. The two handlers with their own 256 check lose it. The lists' stricter bounds (100 for the documentation search) stay. The VS Code REST search, which does not use ParseList, applies its format's MaxValue (511) to query and category. The API description says maxLength: 256 on every q of a list. | A search text above 256 characters is refused with a sentence that names the bound. No real search is that long. | Nobody can forget it in a new list. Closes SR-205, SR-222 and SR-308 together with one number that is in use already. | A rule by filter name; a list that calls its search text otherwise must be added. |
  | B: a bound for every filter value | ParseList refuses any filter value above 256 characters. | Also long lists in one parameter (repository, name, version with comma-separated values) would be refused. | The simplest sentence. | Breaks requests the UI may send: several filters carry comma-separated lists. |
  | C: only packageFilter | The check stands in ListPackages alone. | As A for this list. | Three lines. | Leaves the eight or so other lists of SR-222 to be fixed one by one. |

  **Chosen:** Option A with the character rule widened to every filter, in SRL-LIST-1. In ParseList: (1) every filter value is
  valid UTF-8 and holds no NUL, else 400 malformed_request naming the parameter; (2) the search text filters q and keyword hold
  at most 256 characters, else 422 validation_failed with AtMost. The two handlers with their own 256 check lose it; a list with
  a stricter enforced bound keeps it. The usage lists, which read q beside ParseList, apply the same two rules. The VS Code REST
  search applies its format's 511 to query and category. The API description says maxLength 256 on every q and keyword of a list
  that has no stricter enforced bound, the delivery rules' 1024 included. No refusal inside textfold.Pattern and no architecture
  test.

  **Why:** One rule where every list is read, with the number two lists already state, so a new list cannot forget it. An
  anonymous caller of a public installation can otherwise make the shared database compile patterns of megabytes, once per
  format. The same lines close SR-222 and SR-308, which belong to other groups.

  **Checked in the code by the decider:** Read internal/api/edge/list.go ParseList (87-141): filter values are copied as sent,
  with no length or character rule. packages_api.go:264 hands q and keyword on. The siblings: malware_api.go:347 and
  signatures_findings.go:66 already refuse q above 256 characters (the pre-assessment is right that SR-222's list is wrong on
  these two); usage_api.go:732 reads q beside ParseList and folds it unbounded; internal/formats/vsx/restsearch.go 108-112
  copies query and category as sent while the same format's gallery query bounds a value at 511 (query/query.go:33). New from
  me: api/openapi.yaml already declares a maxLength for some q parameters that the handlers do not enforce: 1024 for the
  delivery rules (26338), 128 for a Bastion's projects (22600); the packages list, users, groups, service accounts, repositories
  and usage declare none. The path from the view to textfold.Pattern and the database's cost were not traced or measured by me.
  A bound on every filter value (option B) would refuse real requests: path and package filters are legitimately long.

  **SR-222** (holds differently): Ten more list endpoints and the VS Code REST search pass a text of any length into textfold.Pattern

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: ParseList bounds the search text of every list | `ParseList` refuses `q` and `keyword` over 256 characters with 422, and any filter value that holds NUL or is no valid UTF-8 with 400 (closes SR-308). The two private checks go. `restSearchParams` applies `query.MaxValue` to `query` and `category`. api/openapi.yaml names the bound. | A search text over 256 characters is refused with a sentence that names the bound. No package, user or repository search needs more; a comma list in another filter is not touched. | One rule for all 61 list specs, the number two lists already use; a new list has it from the start. | The document changes at every `q`, so the generated clients are regenerated. |
  | B: a bound on every filter value | The report's proposal: 256 bytes for each declared filter, configurable per list. | A long comma list (`repository=a,b,c,...`) or a long package name is refused. | Covers equality filters too. | Refuses real requests of the screens; equality filters cost the database nothing extra. A switch per list to maintain. |
  | C: cut inside textfold.Pattern | The pattern is built from the first n characters only. | A long text silently matches more than it says. | One function, every caller. | Wrong answers instead of a refusal; Terms that name exact values (`exactPattern`) would match other names. |

  **Chosen:** SRL-LISTQUERY-1. - `ParseList` refuses a `q` or `keyword` over 256 characters with 422; the two private checks go.
  - `restSearchParams` refuses `query` and `category` over 511 characters. - `textfold.Pattern` gives a pattern that matches
  nothing for a text over 1024 code points, as the second line for searches that pass no list parser. No row limit for
  `VsxSearch`.

  **Why:** The bound sits where all lists read their text, with the number two lists already use. The second line is one
  constant in one function with 105 callers and closes the searches of the formats' own protocols, of which one was shown open.
  A cut inside the pattern would match other rows; matching nothing does not.

  **Checked in the code by the decider:** `internal/api/edge/list.go` `ParseList` bounds no filter value; `textfold.Pattern`
  writes a bracket per code point. Two of the ten named lists are bounded already (`malware_api.go:347`,
  `signatures_findings.go:66`, 256 characters), as the pre-assessment says. `vsx/restsearch.go` `restSearchParams` copies
  `query` and `category` unchecked while the gallery bounds a value at 511 (`query.MaxValue`). Wider than both say: a format's
  own search passes no list parser. Cargo's `api/v1/crates?q=` (`cargo/search.go` `handleSearch`) hands `q` unbounded to
  `formatdata/cargo/facts.go`, which wraps it with `textfold.Pattern`; an anonymous reader of a public repository reaches it.
  Filters other than the search text carry comma lists (`splitValues` in `repositories_api.go`), so the report's bound on every
  filter value would refuse real requests. The database's cost was not measured by anyone.

  **SR-249** (holds as reported): A SCIM list narrows startIndex to 32 bits without an upper bound

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: clamp startIndex where it is read | `start = min(max(n, 1), math.MaxInt32)` in `page`. The store's comment is then true. | A `startIndex` past the end answers 200 with the total and no resources, as RFC 7644 paging expects. No provider sends such a number. | One line; covers users and groups. | The answer names the clamped `startIndex` instead of the one sent; no client depends on it. |
  | B: refuse it | 400 `invalidValue` above the bound. | A provider that pages past the end gets an error instead of an empty page. | Explicit. | RFC 7644 lets a client ask past the end; an empty page is the right answer. |

  **Chosen:** SRL-LISTQUERY-1: `start = min(max(n, 1), math.MaxInt32)` in `page`. A `startIndex` past the end answers 200 with
  the total and no resources.

  **Why:** One line; the empty page is what RFC 7644 expects of a client that pages past the end. A refusal would be an error
  for a legal request.

  **Checked in the code by the decider:** `internal/scim/service.go` `page`: `start = max(n, 1)` with no upper bound;
  `internal/auth/principal/scim.go:150` and `:418` narrow with `int32(skip)` under the comment "bounded by the handler".
  Pre-assessment right. That PostgreSQL refuses a negative offset is documented behaviour and was not run.


### SRL-CHARTKEYS-1: The certificates the Helm chart requests for Quader's own listeners and links are always ECDSA.

- **Findings:** SR-146
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule: a TLS key the chart has cert-manager make is ECDSA. Enforced in the values' schema and the certificate template of the main chart.
  2. tls.certManager.privateKey loses the member 'algorithm'. 'size' stays: 256 (the value in the field) or 384. The schema allows nothing else in the block, so a leftover 'algorithm: RSA' and a size of 2048 fail the render with the schema's message.
  3. templates/certificates.yaml writes algorithm: ECDSA and loses the branch that adds 'key encipherment' for an RSA key.
  4. The values comment says that a pair with another key type comes through tls.existingSecrets, which the chart never creates. Decision: no Ed25519, against the report's suggestion.
  5. Not touched: signing.identity.certManager.privateKey and its schema. That block follows the owner's answer on SR-145 and is built with that package.
  6. The decision is recorded as an amendment of Q-HA-347, which had fixed ECDSA 256 before the choice was added.
- **Where:** deploy/helm/quader/values.yaml (the tls.certManager block), values.schema.json (the same block), templates/certificates.yaml; test/chart/tls_test.go.
- **Tests:** Chart render test, test/chart/tls_test.go, no cluster, well under a second each: tls.certManager.privateKey.algorithm=RSA fails the render naming the member; size 384 renders ECDSA 384 without key encipherment; size 2048 is refused. They replace the case that renders RSA 3072 today (the extra names and IP addresses it also shows keep their own render), so the chart tests gain nothing.
- **Gate:** No integration area beyond conventions (the documentation's value tables); the chart's own checks: make chart-test and make chart-lint.
- **Docs:** docs/spec/ha-and-helm.md (R-HA-063's sentence on the usages and the private key, the copy of the values at lines 5445 to 5447, an amendment note at Q-HA-347); docs/decisions.md; docs/manual/reference/helm-values.md (rows 618 and 619); docs/security/transport-encryption.md (the values table at line 154 and one sentence that the chart's own certificates are ECDSA and an RSA pair can only be brought).
- **Depends on / collides with, by its decider:** SRF-MALMEM-1 (queued) changes another block of deploy/helm/quader/values.yaml and values.schema.json: the later landing rebases. The package that follows the owner's answer on SR-145 changes the signing block of the same two files and templates/signing-certificate.yaml: it lands after this one.
- **What a user or administrator notices:** The Helm value tls.certManager.privateKey.algorithm is gone; an installation that set it fails at helm template with the schema's message, and brings RSA pairs through tls.existingSecrets if it needs them.
- **Shares files with** (not built side by side): SRF-MALMEM-1, SRL-BAKENC-1, SRL-ANALYSIS-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-146** (holds differently): The chart offers RSA from 2048 bits for Quader's own TLS and signing certificates

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the chart asks for ECDSA only | The key's algorithm value goes from tls.certManager and signing.identity.certManager. The size stays, 256 or 384, and the schema refuses anything else. The templates write algorithm: ECDSA, and the branch for key encipherment goes. A listener pair with an RSA key can still be brought through tls.existingSecrets. | One value fewer in each block. An issuer that signs only RSA requests (a Vault role whose key_type is rsa) must be set to accept ECDSA, or the operator brings his own Secrets for TLS. | The same as Quader's other charts already do. Less to explain and test. | An operator with an RSA-only Vault role meets a failed certificate request at installation. The values comment has to say so. |
  | B: raise the floor to 3072 bits | The schema drops 2048 and keeps RSA 3072 and 4096. | RSA-only issuers keep working with larger keys. | Breaks no issuer that signs RSA today. | Still RSA by Quader's own offer. The policy finding stays open. |
  | C: leave it and name it an exception | One sentence on docs/security/transport-encryption.md. | Nothing changes. | No work. | Keeps two code paths for a choice with no known user. |

  **Chosen:** The TLS half in SRL-CHART-1: tls.certManager.privateKey loses 'algorithm'; 'size' stays with 256 (default) or 384;
  the schema refuses any other member or size; the template writes algorithm ECDSA and loses the key-encipherment branch. An
  operator whose issuer signs RSA requests only brings his pairs through tls.existingSecrets, which the values comment says. The
  signing half (signing.identity.certManager.privateKey) is not touched here: it follows the owner's answer to SR-145 and is
  built with that package (ECDSA only on answers a and b, unchanged on c).

  **Why:** No client of a listener needs an RSA certificate, the three charts beside this one already fix ECDSA, and the value
  was added without a decision behind it. Removing it also removes the unchecked pair the schema lets through today.

  **Checked in the code by the decider:** Read deploy/helm/quader/values.yaml 716-719 and 954-957, templates/certificates.yaml
  34-41 (the 'key encipherment' branch for RSA), templates/signing-certificate.yaml 40-42 and values.schema.json for both
  blocks. The pre-assessment is wrong on one point: only the signing block's schema refuses wrong pairs (its allOf); the TLS
  block's schema holds two independent enums (algorithm ECDSA|RSA, size 256|384|2048|3072|4096) and no pair rule, so 'ECDSA with
  2048' passes the schema today and fails only at cert-manager. It is right on the rest: the default is ECDSA 256;
  test/chart/tls_test.go 170-181 renders RSA 3072; the sister chart quader-bastion fixes ECDSA 256 (templates/certificate.yaml
  25-27). Q-HA-347 (docs/spec/ha-and-helm.md 12963) decided the TLS pairs with 'the private key (ECDSA 256)': the RSA choice of
  the TLS block rests on no decision of the owner, unlike the signing block (Q-SIG-428, which follows Q-SIG-53). The report's
  suggestion to add Ed25519 is wrong for the signing key (R-SIG-045 refuses it); for server certificates I did not check it.


### SRL-PGP-1: An OpenPGP key that is too weak to trust, a DSA key below 2048 bits, no longer verifies a remote's metadata or a provider.

- **Findings:** SR-147
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule: a signing key below the strength floor signs nothing. Too weak is RSA with a modulus below 2048 bits (as today), DSA with P below 2048 bits or Q below 224 bits, and ElGamal. Decision: the floor of RSA, not 'DSA never'. Reason: HashiCorp's registry accepts DSA keys from publishers and Terraform verifies them (docs/spec/formats/terraform.md:103), so refusing every DSA key would refuse a provider a real client installs; a DSA key of 2048 bits is as strong as the RSA key accepted beside it.
  2. One predicate in internal/openpgp answers whether a public key is too weak and why.
  3. signingKeys leaves a too-weak key out, so VerifyClear and VerifyDetached never verify with one: also for a set saved earlier (ParseStoredCertificates) and for the keys a Terraform registry returns with each answer.
  4. The strict check at save (checkCertificateAs) refuses a certificate one of whose signing-capable keys is too weak, with the reason in place of 'cannot sign': 'certificate X has a DSA key below 2048 bits'. The check runs before the 'cannot sign' test so that the reason is the true one.
  5. No parameter, no rule per format. weak() of internal/signatures/scheme/openpgp is not changed: it marks a DSA signature as weak in a signature's details and refuses nothing.
  6. The doc comments of ParseCertificates and checkCertificateAs say the rule.
- **Where:** internal/openpgp/certs.go (signingKeys, checkCertificateAs), openpgp.go (the floor's constants) and their tests; internal/openpgp/testdata (two static certificates with one detached signature each, with a README line on how they were made).
- **Tests:** Unit, internal/openpgp, static fixtures of about 2 to 3 KB each, milliseconds: (1) a DSA-1024 certificate: ParseCertificates refuses it with the reason; read with ParseStoredCertificates, VerifyDetached of its SHA-256 signature does not verify; (2) a DSA-2048 certificate with Q of 256 bits: ParseCertificates takes it and its signature verifies (the Terraform case keeps working); (3) the predicate's table over RSA 1024 and 2048, DSA with a short Q, ElGamal. No integration case; no CI leg gains a second.
- **Gate:** debremote, rpmremote, terraformremote, repokeys, signatures
- **Docs:** docs/spec/formats/debian.md (R-DEB-020, Q-DEB-35), docs/spec/formats/rpm.md (R-RPM-017), docs/spec/formats/terraform.md (R-TF-016, and one line at the table row of line 103: DSA from 2048 bits), the anchor rule of docs/spec/signatures.md where it lists what an OpenPGP anchor's keys must be; docs/security/deb-remote.md (line 85, the key rule) and docs/security/terraform.md; docs/manual/formats/apt-packages.md and rpm.md where they name the 2048-bit rule.
- **Depends on / collides with, by its decider:** None. SRF-RPMBASE-1 and SRF-APKIDX-1 change the remotes' verification in other files; SRF-TEXT-1 (in work) changes internal/signatures/scheme, not internal/openpgp.
- **What a user or administrator notices:** Saving a remote, a repository key or a trust anchor with a DSA key below 2048 bits is refused with the reason; a Terraform provider signed only with such a key is refused through a remote.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-147** (holds as reported): A DSA key of any size passes as an upstream archive key

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a DSA or ElGamal key signs nothing | The rule sits in signingKeys, so it holds both at save and at verification, for a set saved before as well. checkCertificateAs says the reason instead of 'cannot sign': 'certificate X signs with DSA, which is too weak; ask the archive for its RSA or Ed25519 key'. | Saving such a key answers invalid_value with that sentence. A signature by one verifies nothing. A Terraform provider signed only with DSA is refused through a mirror, with the reason in the answer. | One place, one rule for every OpenPGP path in Quader, no setting. | HashiCorp's registry still accepts DSA keys from publishers (docs/spec/formats/terraform.md:103), so an old provider could fail through Quader where the Terraform CLI takes it. How many exist was not measured. |
  | B: as A, but Terraform keeps DSA | ParseCertificates takes the list of accepted algorithms; the Terraform mirror adds DSA. | Old DSA-signed providers keep installing through Quader. | Refuses nothing the Terraform CLI takes. | A parameter and a second rule for a case nobody has shown. Quader then vouches for the zip towards mirror clients, which check the hash only. |

  **Chosen:** A variant of my own, in SRL-PGP-1: the strength floor that holds for RSA holds for DSA. A signing key is too weak
  when it is RSA with a modulus below 2048 bits, DSA with P below 2048 bits or Q below 224 bits, or ElGamal. One predicate in
  internal/openpgp; signingKeys leaves such a key out, so no signature verifies with it, also for a set saved earlier and for
  the keys a Terraform registry returns; the strict check at save refuses the certificate with the reason ('certificate X has a
  DSA key below 2048 bits'). No parameter and no rule per format. weak() of the signature observations stays as it is: there a
  DSA signature is shown as weak and refuses nothing.

  **Why:** The flaw is an 80-bit key verifying a remote's index; a size floor closes exactly that with the constant already in
  use. Refusing DSA of every size would refuse what a real client accepts from the public Terraform registry, for no gain there:
  those keys come from the same upstream answer as the file they verify. A DSA key of 2048 bits or more is as strong as the RSA
  key Quader accepts beside it.

  **Checked in the code by the decider:** Read internal/openpgp/certs.go: checkCertificateAs (76-106) refuses by strength only
  an RSA key below MinUpstreamRSABits (2048, openpgp.go:46); signingKeys (116-129) and canSign (secret.go:200-205) admit a DSA
  key by its binding flag or by PubKeyAlgo.CanSign, and go-crypto v1.5.2 CanSign (packet.go:550) includes DSA. verifySignatures
  (verify.go:253-295) takes its keys from signingKeys, for VerifyClear and VerifyDetached alike; the only strength rule there is
  the hash. weak() of internal/signatures/scheme/openpgp/verify.go (103-114) refuses a DSA signature outright. Callers of the
  strict parse: repository/validate_deb.go:61, rpm/remote_probe.go:195, rpm/remote_shipped.go:60, terraform/mirror_verify.go:36
  (on every fetch, with the keys the upstream's own download answer returned), repokeys/openpgp.go:67,
  signatures/anchors/openpgp.go:30. go-crypto's BitLength answers P's size for DSA (public_key.go:1298). The pre-assessment is
  right on the path. I differ on the rule: docs/spec/formats/terraform.md:103 records that HashiCorp's registry accepts DSA keys
  from publishers and that Terraform's library verifies them, so 'DSA signs nothing' would refuse a provider the Terraform CLI
  installs; the pre-assessment names this itself and could not measure how many exist, and neither could I. The gpg check of the
  shipped rings was not repeated by me.


### SRL-RPMFILES-1: An RPM remote serves only packages, repository metadata, key files and the two text files an installer reads, so no file of an upstream reaches a client unscanned.

- **Findings:** SR-172
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  1. Rule: from 'any other path' a remote serves only what Quader has read as what it is; every other file of the upstream's tree answers 404 and is not stored. It holds whatever the malware gate's setting is.
  2. Served: (a) a file whose bytes are an ASCII-armored OpenPGP public key block that internal/openpgp reads (ParseStoredCertificates: structure and bounds, no secret key material, no judgement of validity or strength, which the client makes), whatever its name, at most 256 KiB (the module's own bound); (b) .treeinfo and .discinfo, by exactly these names, at most 256 KiB, valid UTF-8 without NUL. Another dot file is served only if it is a key.
  3. Decision: the key by its content, not by a list of names. Reason: vendors name key files freely, so a list refuses real ones, and a list passes any small file that merely carries such a name.
  4. Enforced in the remote adapter of internal/formats/rpm/remote.go, the one place the remote's route and a virtual repository's read of a remote member pass: AcceptResponse refuses an answer for such a path whose Content-Length is above the bound before a byte is read; PrepareFill reads the fetched bytes and refuses what is neither, so nothing else is ever stored.
  5. The refusal is 404 rpm_not_found: 'An RPM remote serves packages, repository metadata, .treeinfo and key files. Fetch other files of the tree through a generic remote.' The builder confirms the engine carries this status from both hooks and, where the engine allows it without new machinery, remembers the refusal for the remote's period like an upstream 404; if it cannot, he says so in his report.
  6. serveRemoteDocument and serveVirtualFile set the media type themselves for such a path: application/pgp-keys or text/plain; charset=utf-8, never the upstream's.
  7. Unchanged: packages, repodata files, repomd.xml and its signature, signing-key.asc, the three attached document names (comps.xml, modules.yaml, updateinfo.xml), member paths, and the 404 of a local repository. media.1/media answers 404 on a remote too, as it does on a local and a virtual one, which zypper accepts.
  8. Q-RPM-34 is amended (a new decision block of the security review replaces choice (a): boot images never worked through the 16 MiB bound; a generic remote serves them scanned and gated), Q-RPM-54 and Q-RPM-71 follow, H-4019 goes because the behaviour is now the rule of R-RPM-014.
- **Where:** internal/formats/rpm/remote.go (AcceptResponse, PrepareFill), paths.go (a helper that names the two dot files), remote_handlers.go (serveRemoteDocument), handlers_virtual.go (serveVirtualFile), routes.go (the route's comment and examples), errors.go; their tests; the cases of test/integration/rpmremote and rpmvirtual that fetch another file.
- **Tests:** Unit, internal/formats/rpm, bytes to a few KB, milliseconds: a table over the two hooks: an armored key under the names RPM-GPG-KEY-Rocky-10, gpg and .key passes; .treeinfo with INI text passes; images/boot.iso bytes, a shell script named tools/run.sh, a script named RPM-GPG-KEY-x and binary bytes named .treeinfo are refused with the 404 and its sentence; a Content-Length above the bound is refused before the body is read (a reader that fails the test when read). One case each for the media type on the remote and through a virtual. Integration: the existing cases of rpmremote and rpmvirtual that fetch a key file and .treeinfo stay, the one that fetches another file expects the 404; no new case, no leg gains time.
- **Gate:** rpmremote, rpmvirtual, conventions
- **Docs:** docs/spec/formats/rpm.md (R-RPM-014's row 'any other path', R-RPM-015 or R-RPM-016 where the document fill is described, Q-RPM-34 amended by a new Q-RPM block, Q-RPM-54, Q-RPM-71, H-4019 removed); docs/decisions.md; docs/security/malware-scanning.md (what a remote serves without a scan: metadata Quader parses, keys it reads as keys, the two text files; the reference beside H-3610); docs/security/remote-repositories.md where it lists what an RPM remote passes; docs/developer/rpm.md; docs/manual/formats/rpm.md (one sentence: other files of a distribution tree come through a generic remote).
- **Depends on / collides with, by its decider:** SRF-RPMBASE-1 (landed) changed PrepareFill of internal/formats/rpm/remote.go and added fill inspection there: this package builds on it. SRF-MEM-1 (queued) changes how a fill's PrepareFill is charged (internal/proxy/metadata.go, formats.RemoteContext): if it is in work when this starts, this package lands after it. SRF-PROXY-1 (landed, internal/proxy/fetch.go) bounds documents in the engine: no shared file.
- **What a user or administrator notices:** A path of an RPM remote, or of a virtual repository over one, that is no package, metadata, key file, .treeinfo or .discinfo answers 404 with a sentence that names the generic remote. dnf and zypper notice nothing.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-172** (holds as reported): A remote RPM repository passes any other upstream file through a Metadata route, past the malware gate

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a remote passes only a tree's own text files and keys | parsePath splits kindOther. Passed as today are .treeinfo, .discinfo, files below media.1/, and key files (RPM-GPG-KEY*, *.asc, *.gpg, *.key, *.pub), bounded at 1 MiB. Any other path of a remote, or through a virtual one, answers 404 before the upstream is asked, with the sentence that an RPM remote serves packages, metadata and keys and that a generic remote serves other files. | dnf and zypper notice nothing. Someone who fetched a small extra file through the remote gets a 404 that says where to go. A generic remote of the same tree serves boot images and ISOs without the 16 MiB bound, scanned and gated. | One rule whatever the gate's setting, enforced in one function. H-4019 goes. It keeps the use that works, the keys. | Amends Q-RPM-34. A key file with an unusual name (no extension) would be refused; the list has to be checked against the gpgkey addresses of common repositories. |
  | B: refuse the other files only where the gate is strict | The catch-all splits into two routes, and the second is marked as never scanned. The host refuses it with 403 malware_not_checked where malwareStrict holds for the addressed or the holding repository. Precedent: Q-REPO-595 refuses pass-through on a strict repository. | Nothing changes without the switch. With it, such a file is refused with the malware gate's words. | Keeps every file for those who did not ask for the gate. | A new mark in the format contract, a check in the kit and two call paths for one format. Without the switch the files stay unscanned and need a gap entry. |
  | C: store such a file as an item | Fetch it as an artifact with a period, so scan and gate apply. | Everything stays reachable and is scanned. | The most complete answer. | The engine's artifacts never expire and carry a known digest, while these files change under the same name. That is a new kind of cached item for files no client asks for. |
  | D: document it | An H- gap on docs/security/malware-scanning.md beside H-3610. | Nothing changes. | No work. | The switch promises that only checked content is served; an open path contradicts it. |

  **Chosen:** A variant of my own, in SRL-RPM-1: a remote serves from 'any other path' only what Quader has read as what it is.
  (1) A file whose bytes are an ASCII-armored OpenPGP public key block that internal/openpgp reads (structure only, no judgement
  of the key), whatever its name, at most 256 KiB, served as application/pgp-keys. (2) .treeinfo and .discinfo, by these two
  names, at most 256 KiB, valid UTF-8 without NUL, served as text/plain. Every other file answers 404 rpm_not_found with a
  sentence that an RPM remote serves packages, repository metadata, .treeinfo and key files and that a generic remote serves any
  other file of the tree; nothing of it is stored. Enforced in the remote adapter (AcceptResponse refuses a longer answer by its
  Content-Length before a byte is read, PrepareFill checks the bytes before anything is stored), so a virtual repository gets
  the same through its members. The three attached document names and repodata files keep their rules.

  **Why:** The switch 'only checked content' must not have a road around it, and this road has no working use beyond keys and
  the two text files an installer reads: boot images fail on the 16 MiB bound anyway, and a generic remote serves them scanned
  and gated. Checking the content instead of the name closes the hole whole and refuses no key file a client asks for. It amends
  the development agent's decision Q-RPM-34, not one of the owner's, and takes nothing away that dnf or zypper fetch.

  **Checked in the code by the decider:** Read internal/formats/rpm/routes.go 124-128 (routeFileGet, '/{path...}', Kind
  Metadata, matches kindOther), paths.go parsePath (81-124: every valid path that is nothing else is kindOther, and any last
  segment of a dot plus a valid segment too, dotFile 170), handlers.go handleFile (173-183), remote_handlers.go serveRemote
  (27-46) and serveRemoteDocument (86-103: the upstream's bytes are written with the upstream's media type or octet-stream),
  handlers_virtual.go serveVirtualFile (255-275), remote.go UpstreamRequest (72-90), AcceptResponse (94-99) and PrepareFill
  (116-137, which stores every other document 'as it came'). MaxDocumentBytes is 16 MiB (format.go:40). Read Q-RPM-34, Q-RPM-54,
  Q-RPM-71, R-RPM-014 and H-4019 in docs/spec/formats/rpm.md: the pass-through is the development agent's decision of
  2026-12-17, and H-4019 confirms that a larger file of a tree fails, so the 'network install' reason does not hold. I did not
  read gatesDownload or the malware hook myself. The pre-assessment is right on the path. What it missed: Quader's own setup
  snippets never send a client to a passed-through key file (setup.go 133-180: signing-key.asc, or the key file the distribution
  installs), and the adapter's hooks are the one place both the remote's route and a virtual's read of a remote member pass. I
  differ on the rule: a list of key file names both refuses real ones (vendors name them 'gpg', 'gpgkey',
  'GPG-KEY-elasticsearch'; from my knowledge of those repositories, not fetched) and passes any file of up to the bound that
  merely has such a name. By the route templates RPM is the only format with a bare '/{path...}' of kind Metadata; the vsx asset
  and unpkg routes with a path tail were not traced.


### SRL-SIGNKEY-1: Quader's own signing identity takes an ECDSA P-256 or P-384 key only; an RSA key is refused, and the message names the accepted types

- **Findings:** SR-145, SR-146 (the signing half: `signing.identity.certManager.privateKey`; the TLS half is SRL-CHARTKEYS-1)
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  1. Rule: the key of Quader's own signing identity is ECDSA P-256 or P-384. One list holds it: `signing.KeyTypes()` in
     internal/signing/keytype.go. The constants `KeyRSA2048`, `KeyRSA3072` and `KeyRSA4096`, their cases in `KeyType.Algorithm`
     and the function `RequestKeyTypes` go; `ParseKeyType` ranges over `KeyTypes`. The CA is not restricted: `Chain.Check` and
     `buildPath` (material.go) keep building the path with crypto/x509, so an intermediate or root with an RSA key passes.
  2. The one check. `signing.KeyTypeOf` refuses an RSA public key with the check `CheckKeyType` ("key_type"). Its `case
     *rsa.PublicKey` is reduced to the nil check and the refusal with the key's bits; crypto/rsa stays imported in keytype.go
     for that case only, and `keyName` (material.go) is unchanged. Two constants hold the words: `acceptedText`, "an identity's
     key is ECDSA P-256 or P-384", which every refusal of a key type ends with, and a second one with the clause on the CA,
     appended only where the key is RSA (this case and the PKCS#1 block of point 4). An RSA key reads: "the key is RSA of 3072
     bits; an identity's key is ECDSA P-256 or P-384, and only this key: the CA that issues its certificate may have an RSA
     key". An Ed25519 or P-521 key reads the first part alone. Every door below goes through `KeyTypeOf`, so no door has a rule
     of its own.
  3. The key request (POST /api/v1/signing/identity/key). `KeyRequest.Normalized` (request.go) refuses keyType "rsa-3072" (and
     any other value) with 422 `validation_failed`, field /keyType, code `not_one_of`, allowed ["ecdsa-p256","ecdsa-p384"],
     detail `must be one of "ecdsa-p256", "ecdsa-p384"`. `signing.NewKey` loses the `rsa.GenerateKey` case; Quader generates no
     RSA key anywhere in internal/signing. `Store.CreateKey` (store/store.go) is unchanged.
  4. The import (POST /api/v1/signing/identity/import). `signing.ParseKey` (importkey.go): a PKCS#8 RSA key is refused by
     `KeyTypeOf`. A PEM block "RSA PRIVATE KEY" (PKCS#1, an RSA-only form) is refused by its block type with `CheckKeyType`,
     without being parsed (`x509.ParsePKCS1PrivateKey` goes): "the key is RSA (a PKCS#1 block); " and the two constants. That
     refusal stands before the check for OpenSSL's legacy encryption (the `Proc-Type` header), so an RSA key in PKCS#1 answers
     key_type whether it is encrypted or not, and nobody is told to convert a key that is refused afterwards. The list of
     accepted blocks in the last refusal loses "RSA PRIVATE KEY"; the size refusal no longer names an RSA key ("the private key
     is larger than 16 KiB; an ECDSA key in PEM is a few hundred bytes"). The bound `maxKeyPEM` stays 16 KiB. The API answers
     422 `validation_failed`, field /key, reason `signing_key_type`, detail "<sentence> (key_type)" (`Store.Import`,
     `invalid()`).
  5. The uploaded certificate (PUT /api/v1/signing/identity/certificate). Unchanged code. `Chain.Check` checks the pending key's
     type first, then the pair: a leaf whose key is RSA while the pending key is ECDSA answers 422 `signing_key_mismatch` as
     today ("The certificate is not for the pending key ..."). A chain under an RSA CA is taken.
  6. The key file and Secret of the Helm values. `key.ReadFile` (internal/signing/key/key.go) reads through `ParseKey`, so an
     RSA tls.key (PKCS#1, as cert-manager wrote it, or PKCS#8) is refused. The worker's `Watcher.files` (job/watcher.go) records
     it as today: check key_type, the admin page's refusal with the sentence, the audit event `signing.identity.refused` once
     per content, a warning in the log. The worker starts and runs its other jobs. internal/config/signing.go: the doc text of
     `signing.identity.key_file` names "ECDSA P-256 or P-384, unencrypted PKCS#8 or SEC 1".
  7. The chart's own certificate request. deploy/helm/quader: `signing.identity.certManager.privateKey` loses the member
     `algorithm`; `size` stays, 256 (the value in the field) or 384. values.schema.json: the block allows `size` with enum [256,
     384] and nothing else (`additionalProperties` false stays, the `allOf` pairing goes), so a leftover `algorithm: RSA` or
     `size: 3072` fails helm template, install and upgrade with the schema's message naming the member.
     templates/signing-certificate.yaml writes `algorithm: ECDSA` and the size; `rotationPolicy` stays Always. The comment of
     `signing.identity.existingSecret` and its schema description name "tls.key: ECDSA P-256 or P-384; the CA's own key may be
     RSA". Same shape as SRL-CHARTKEYS-1 gives `tls.certManager.privateKey`.
  8. Signing per scheme. The receipt attestation (`bundle.Sign`, internal/signing/bundle) had its RSA branch only through
     `KeyTypeOf` and `KeyType.Hash` (PKCS#1 v1.5 over SHA-256 by `crypto.Signer`); with `KeyTypeOf` refusing RSA it signs with
     P-256 over SHA-256 or P-384 over SHA-384 and nothing else. npm's registry signature (`signing.SignNPM`, `NPMKeyID`,
     npmsign) never had an RSA branch: P-256 alone. `KeyType.SignsNPM`, `Identity.SignsNPM`, `NPMKeys`, `NPMServed` and
     `npmCurrent` stay as they are: a P-384 identity still signs no npm package (Q-SIG-429; H-2886 shrinks to P-384). Only
     comments change in bundle.go, request.go (`CertificateRequest`), signing.go and key.go.
  9. Verification of Quader's own signatures. Quader verifies none of them: `RecordIssued` (internal/signatures/store/issued.go)
     writes them valid and never due. Clients verify with trusted-root.json and chain.pem (`signing.TrustedRoot`, `ChainPEM`),
     which go by the identity's state and carry CA certificates of any key type. Nothing changes there.
  10. Rotation, retiring, re-signing. `Store.placement`, `SwitchDue`, `Remove`, `Retire`, `RegisterFiles`, `bringBack`, the
      discovery and `SigningWakeRetired` statements and `key.Reseal` hold no key-type code and are not changed. A renewal by
      cert-manager brings a new ECDSA key and is announced as today.
  11. A stored RSA identity is not migrated and signs nothing afterwards: no migration, no new state, no code for it. What such
      an installation sees is in the decision "A stored RSA identity after the update". `identityOf` (store.go) keeps reading
      the type from `public_key` through `KeyTypeOfDER`, which answers "" for an RSA row.
  12. The API description. api/openapi.yaml: `SigningKeyType` enum [ecdsa-p256, ecdsa-p384] with its description;
      `SigningKeyRequest.keyType` enum [ecdsa-p256, ecdsa-p384], default ecdsa-p256 (kept inline; one list in Go); the
      description of `SigningIdentityImport.key` names an ECDSA P-256 or P-384 key. `make generate` writes
      internal/api/v1/openapi.yaml, internal/api/v1/gen/api.gen.go and web/src/app/api/generated/schema.d.ts. The audit events'
      schema (internal/audit/events_signing.go) narrows `keyType` to the two values.
  13. The screens (web/src/app). shared/signatures/signing-words.ts: `SIGNING_REQUEST_KEY_TYPES` is ['ecdsa-p256',
      'ecdsa-p384'], `signingKeyTypeText` loses the three RSA cases. features/settings/signing-dialogs.ts: the select **Key
      type** under **More options** has two entries, "ECDSA P-256" in the field, its hint unchanged; the import dialog's hint
      under **Private key** starts "An ECDSA P-256 or P-384 key as PKCS#8 or SEC 1, encrypted or not." shared/field-words.ts:
      `signing.check.key_type` reads "The key is of another type: a signing key is ECDSA P-256 or P-384. Your CA's own key may
      be RSA." The fact **Key** of signing-identity.html is unchanged. `make web-i18n` and `make web-i18n-check` at the end; the
      German targets proposed are "Der Schlüssel hat einen anderen Typ: ein Signaturschlüssel ist ECDSA P-256 oder P-384. Der
      eigene Schlüssel Ihrer CA darf RSA sein." and "Ein ECDSA-P-256- oder -P-384-Schlüssel als PKCS#8 oder SEC 1, verschlüsselt
      oder nicht. …".
  14. The Terraform provider carries no signing identity and no key-type enum (internal/tfprovider holds only the generated
      field reasons): nothing to change; `make generate` shows it.
  15. Before it lands the owner is asked whether his installation holds an RSA signing identity: one that is current, announced
      or pending with an RSA key type, as GET /api/v1/signing/identity shows it (read only). His Helm values name no signing
      identity; whether one was uploaded is not verified. If there is one, it is replaced or removed on his word before the
      push, so the state of point 11 never appears unannounced.
- **Where:**
  - Go: internal/signing/keytype.go (`KeyTypes`, `KeyTypeOf`, `ParseKeyType`, `NewKey`, `Algorithm`, `acceptedText` and the CA
    clause; `RequestKeyTypes` removed), importkey.go (`ParseKey`), request.go (`Normalized`, comments), material.go, signing.go,
    bundle/bundle.go and key/key.go (comments only), signingtest/signingtest.go with testdata/rsa-1024.pem deleted;
    internal/config/signing.go (doc text); internal/audit/events_signing.go; internal/api/v1/signing_api.go (no logic change;
    its test).
  - API: api/openapi.yaml and the generated internal/api/v1/openapi.yaml, internal/api/v1/gen/api.gen.go,
    web/src/app/api/generated/schema.d.ts.
  - Web: web/src/app/shared/signatures/signing-words.ts, web/src/app/features/settings/signing-dialogs.ts (with its doc comment
    at line 57), web/src/app/shared/field-words.ts, web/src/locale/messages*.xlf,
    web/src/app/features/settings/signing-identity.spec.ts, settings.agent.spec.ts, signing.states.spec.ts,
    web/e2e/renders/signing.ts, web/e2e/renders/screens.ts (line 5649, the walk's doc comment, comment only).
  - Chart: deploy/helm/quader/values.yaml (the signing block), values.schema.json (the same block),
    templates/signing-certificate.yaml (with its comment at line 5 that cites Q-SIG-428); the copy of the values in
    docs/developer/helm-chart.md and docs/spec/ha-and-helm.md.
  - Tests: internal/signing/{keytype,material,npm,states}_test.go, bundle/bundle_test.go, key/key_test.go, job/job_test.go,
    internal/api/v1/signing_api_test.go, test/chart/signing_test.go, test/integration/signing/signing_test.go and
    helpers_test.go.
  - No migration, no change under internal/signatures, internal/repokeys, internal/openpgp, internal/tfprovider, deploy/compose.
    Left alone because the key is another's or a client forces its type: the schemes that verify others' signatures
    (internal/signatures/scheme and anchors), the repository keys of apk, Terraform, Hex, Debian and RPM, the listener
    certificates (SRL-CHARTKEYS-1), internal/config/login.go, internal/auth, and migration 00223, whose comment names RSA and
    whose nullable npm key ID P-384 still needs.
- **Tests:**
  - Nothing was run; times are the specification's recorded ones (R-SIG-058) or estimates.
  - Unit, internal/signing, with the fixtures of signingtest/testdata, no key generated except the helper's P-256, each about
    0.01 s:
  1. keytype_test: P-256 and P-384 are read as their types with their hash; RSA of 2048 and 4096 bits (a modulus without a key),
     RSA 3072 (the fixture), P-521, Ed25519 and no key are refused with key_type; the RSA detail holds "RSA of 3072 bits",
     "ECDSA P-256 or P-384" and "the CA that issues its certificate may have an RSA key", and the Ed25519 detail does not hold
     the clause on the CA. `KeyTypes()` is exactly the two. `ParseKeyType("rsa-3072")` is refused. `NewKey("rsa-3072")` errors
     without generating.
  2. material_test: `ParseKey` of the RSA fixture in PKCS#8 answers key_type; a block "RSA PRIVATE KEY" with 8 bytes of filler
     answers key_type (it is not parsed), and the same block with a `Proc-Type` header answers key_type too, not malformed; no
     refusal holds key material. `Normalized` with keyType rsa-3072 answers the field error /keyType, not_one_of, two allowed
     values. `Chain.Check`: an ECDSA P-256 leaf under a CA whose root and intermediate keys are the RSA 3072 fixture passes
     (`signingtest.NewCA` gets an option for the CA's key); about 0.02 s for three RSA signatures. Not verified: that one
     fixture for both CA keys builds a path in crypto/x509; if it does not, the intermediate alone gets the RSA key.
  3. npm_test, states_test: the cases "an RSA identity" become "a P-384 identity"; nothing added.
  - Unit, internal/signing/key, milliseconds: `ReadFile` of the RSA fixture as PKCS#1 answers key_type and names the check,
    never the key; `Open` of the RSA fixture sealed under the test ring answers an error that names the identity and the type
    (what a stored RSA identity's key does after the update).
  - Unit, internal/signing/bundle, about 0.05 s as today: the table is P-256, P-384 and a P-256 leaf under the RSA CA, each
    verified with sigstore-go against the trusted root Quader builds; `Sign` with the RSA fixture signs nothing. It replaces the
    RSA 3072 case. That sigstore-go verifies the leaf under the RSA CA is expected and not verified; this test shows it.
  - Unit, internal/signing/job, 0.3 s as today: the watcher's refused pair uses the RSA 3072 fixture in place of RSA 1024.
  - Unit, internal/api/v1, milliseconds: the key request carries ecdsa-p384 to the store; the fake's previous identity is P-384.
  - Unit, internal/audit, under a second, existing: the events' schemas.
  - Chart, test/chart/signing_test.go, no cluster, about 0.3 s: `privateKey.algorithm=RSA` fails the render naming "algorithm";
    `size=3072` fails naming "size"; `size=384` renders ECDSA 384; the default renders ECDSA 256. It replaces today's subtest of
    three renders. The exact text of Helm's schema messages is not verified.
  - Integration, area signing, `TestR_SIG_046`, about 8 s as today, certificates of a kilobyte: the refused pair is the RSA 3072
    fixture in PKCS#1 (key_type, one signing.identity.refused, the old pair keeps signing); the pair that becomes current
    without an npm key ID is P-384. No test added.
  - Web unit, signing-identity.spec.ts, milliseconds: the select's options are exactly "ECDSA P-256" and "ECDSA P-384", P-256 in
    the field, P-384 is sent; the fact **Key** of a P-384 identity. settings.agent.spec.ts fills ecdsa-p384.
    signing.states.spec.ts: the import's key refused with signing_key_type.
  - CI: no leg, no set and no fixture growth; rsa-1024.pem (916 bytes) goes. Every leg gains 0 s within measuring noise. With 25
    formats the cost is the same: nothing here is per format.
- **Gate:**
  - Integration areas: signing, signatures, api, conventions, postgres. No -run filter in signing.
  - Chart: make chart-test and make chart-lint; the lander renders the chart against the owner's values of his deployment
    repository (they name no `signing.identity`).
  - Web: make web-test, make web-i18n then make web-i18n-check, make ui-layout-test, make ui-states (the dialogs of the signing
    identity, English and German).
  - Renders, looked at by the builder, never committed, and shown to the owner as a preview before the change lands
    ([rules.md](../../rules.md#5--decisions-and-the-owners-answers)): `make ui-renders GREP=admin-settings-signing`, English and
    German, light and dark, 1440 and 390 px, as the administrator: the states "create" (**More options** open, **Key type**
    "ECDSA P-256"), "helm" (a P-384 identity with the line that npm packages are not signed) and "helm-refused" (its reason
    changed to the key_type refusal with the new sentence). From ui-states with pictures: "Import key and certificate, as it
    opens" (the new hint) and "its key refused" (the new sentence under the field). A native select's open list is not in a
    screenshot; the web unit test holds the two entries. No docs shot shows these screens.
  - Always: build, go vet, make lint, make cyclo, make generate-check, make versions-check, coverage -check and -links, make
    test, the white-label scan.
  - Before the gate: grep test/integration and web/e2e for "rsa-", "RSA 3072", "KeyRSA" and "privateKey.algorithm", and docs/
    for the anchors of Q-SIG-53 and Q-SIG-425 after they are renamed.
- **Docs:** two new Q-SIG numbers come from the package's brief; no new H, no R and no migration number.
  - docs/spec/signatures.md, Q-SIG-53: status "Decided by the owner on 2026-12-23: "Option A passt für mich"", with the
    question's three options and his remark of 2026-12-09 kept as context; the heading becomes "The signing key is ECDSA P-256
    or P-384; npm signs with P-256 only" and every link to its anchor follows (docs/decisions.md, docs/developer/database.md,
    docs/security/artifact-signatures.md, signatures.md).
  - The blocks beside it: Q-SIG-425 is amended (P-256 in the field and P-384 to choose; heading and links follow; its "400 at
    /keyType" is corrected to 422 validation_failed, which the code answers). Q-SIG-426 and Q-SIG-428 get the status "Superseded
    by the owner's decision of 2026-12-23 (Q-SIG-53)" and keep their headings as records. Q-SIG-427: the sentence and the PKCS#1
    block's refusal. Two new blocks: "A stored identity with an RSA key is not carried over" and "An RSA key from the Helm
    values: the chart's member fails the render, a Secret's key is refused by the worker".
  - Requirements there: R-SIG-045 (the Key row, the acceptance criteria), R-SIG-046 (RSA 3072 refused, P-384 current), R-SIG-047
    (step 1, the import, the unit criteria), R-SIG-052 (line 2749), R-SIG-056 (unchanged text checked), R-SIG-058 (the testdata
    sentence at line 3184 and the measured paragraph at line 3226; the dated measurement at line 3208 stays as a record and the
    new one is written beside it), H-1176 if it names RSA.
  - docs/spec/api-and-ui.md: Q-UI-1867 (two entries), Q-UI-1868 (the example "RSA 3072" becomes "ECDSA P-384"), the import hint
    if Q-UI-2557's table lists it. docs/spec/ha-and-helm.md: R-HA-071 (lines 881 to 910), the copy of the values (5648 to 5661),
    Q-HA-385 (13540 to 13546, amended).
  - docs/decisions.md: the rows of Q-SIG-53, 425, 426, 427, 428, of the two new blocks and of Q-UI-1867 and Q-UI-1868 come with
    `make generate`; the amendment paragraph of the ADR at line 1976 gets a line for 2026-12-23 by hand.
  - docs/security/artifact-signatures.md, section "Quader's own signature (stage 2)": the key is ECDSA P-256 or P-384, the CA's
    own key may be RSA; and "An identity whose stored key is of another type signs nothing; what it signed stays served until it
    is replaced or retired." The page says it in the present tense, without a date or a version; what an installation sees after
    the update stands in the new Q-SIG block and in the commit's body only. H-2886 shrinks to P-384.
    docs/security/transport-encryption.md is SRL-CHARTKEYS-1's.
  - Manual: docs/manual/security/signatures.md, section "Signing identity": "Key type under More options offers P-384; only the
    default P-256 signs npm packages", and "The key is ECDSA P-256 or P-384; your CA's own key may be RSA." No "no longer" text.
    Generated and committed with `make generate`: docs/manual/reference/helm-values.md (rows 845, 856, 857),
    docs/manual/reference/configuration.md (row 955), the configuration schema.
  - Developer pages: docs/developer/signatures.md (lines 555, 596, 677, 681), helm-chart.md (290, the values copy at 1323 to
    1335), configuration.md (513), http-api.md (318), database.md (the link at 1195).
  - The commit's subject for the release notes: "fix: Quader's own signing identity takes an ECDSA P-256 or P-384 key only; an
    RSA key is refused with the accepted types named". Its body says that a CA with an RSA key can still issue the certificate,
    that the Helm value `signing.identity.certManager.privateKey.algorithm` is gone, and what an installation with an RSA
    identity sees.
- **Depends on / collides with, by its decider:** After SRL-CHARTKEYS-1: both change deploy/helm/quader/values.yaml and
  values.schema.json (different blocks), docs/spec/ha-and-helm.md, docs/developer/helm-chart.md,
  docs/manual/reference/helm-values.md and test/chart. SRF-MALMEM-1, SRL-BAKENC-1 and SRL-ANALYSIS-1 change the same two chart
  files: the later landing rebases. SRL-SIGSTORE-1, SRL-TUF-1 and SRL-PGP-1 share only documentation pages
  (docs/spec/signatures.md, docs/security/artifact-signatures.md, docs/decisions.md). Every package that touches
  api/openapi.yaml or the two locale files regenerates once on the top. SRL-TFKEY-1 shares the RSA policy and documentation
  pages but no code.
- **What a user or administrator notices:**
  - Admin area, Settings, Signatures: **Key type** under **More options** of "Create signing key" offers ECDSA P-256 (in the
    field) and ECDSA P-384; RSA 3072 is gone. An imported RSA key is refused under the key field: "The key is of another type: a
    signing key is ECDSA P-256 or P-384. Your CA's own key may be RSA." The import's hint names the accepted key. A certificate
    from a CA whose own key is RSA is still taken.
  - API: keyType "rsa-3072" answers 422 validation_failed at /keyType with the two allowed values; an RSA key at the import
    answers 422 at /key with the reason signing_key_type.
  - Helm: `signing.identity.certManager.privateKey.algorithm` is gone; a values file that sets it, or a size other than 256 or
    384, fails helm template with the schema's message. An existing Secret with an RSA tls.key is refused by the worker; the
    admin page shows the refusal with the sentence, and Quader signs nothing from it.
  - An installation that already holds an RSA identity: it stays listed, signs nothing more, and is replaced by hand.
- **Lands after:** SRL-CHARTKEYS-1
- **Shares files with** (not built side by side): SRF-MALMEM-1, SRL-BAKENC-1, SRL-ANALYSIS-1
- **Decisions** (the first is the owner's; the others were made by the deciding agent and checked by a second reader; each
  becomes a decision block of the specification):

  **SR-145** (holds as reported): Quader makes and accepts RSA keys for its own signing identity

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | (a) ECDSA P-256 or P-384 only (recommended) | The key type choice under **More options** has two entries; an RSA key is refused at the request, the import and from the Helm values, with a sentence that names the accepted types. | A company CA can still issue the certificate, also a CA whose own key is RSA: only Quader's key has to be ECDSA. | Follows his policy of no RSA where no client forces it; removes code and a second behaviour to explain; restricts only Quader's key, not the company's CA. | A CA team whose code-signing profile allows RSA keys only must add an ECDSA profile, or that installation signs nothing. Reverses the RSA part of the decision of 2026-12-09. |
  | (b) Quader makes ECDSA only, a brought RSA key of 3072 or 4096 bits is taken | Quader makes no RSA key itself; an import or an existing Secret may hold one. | An installation with an RSA-only CA profile imports its own key. | Nobody is locked out. | All RSA code stays for a rare case; such a key passes through a browser or a disk. |
  | (c) Keep the decision of 2026-12-09 as an accepted exception | RSA for the identity is recorded as an accepted exception on the security page. | Nothing changes. | No work. | An exception no client forces, down to 2048 bits. |

  **Decided by the owner on 2026-12-23:** "Option A passt für mich". RSA is refused at the request, at the import and from the
  Helm values. It reverses the RSA part of the decision of 2026-12-09 (Q-SIG-53, part (b)), which had followed his remark that
  other companies may issue internal certificates. His words are recorded verbatim in Q-SIG-53. The policy is written for the
  signing identity (Q-SIG-53 and the security page), not as a general rule.

  **Checked in the code by the decider and a second reader** (at `00334fb3c6`; nothing was built or run): every use of the RSA
  constants, `RequestKeyTypes`, `KeyTypes`, `KeyTypeOf`, `ParseKeyType`, `NewKey` and `acceptedText` lies in a file named above.
  The key reaches Quader only through `CreateKey`, `Import`, `UploadCertificate` and the watcher's key file; no CLI command,
  compose file or dev profile gives a signing identity. `bundle.Sign` has no RSA code of its own. The key type is no column of
  the database. No other chart, value set or test sets `signing.identity.certManager.privateKey`. Q-SIG-53, Q-SIG-425 to 428,
  Q-HA-385 and Q-UI-1867 to 1869 were the development agent's and stood until the owner objects.

  **Not verified:** that cert-manager issues a new key when a Certificate's `privateKey` changes from RSA to ECDSA (known of
  cert-manager, not read); how the generator treats a schema reference with a default beside it (hence the inline enum stays);
  whether a stored audit event is checked against its schema when it is read; whether the web tests hold rules for the wording
  of field words that the new sentence would break. Line numbers under docs/ may move with earlier landings.

  **The error code and the sentence of the refusal**

  | Option | For | Against |
  |---|---|---|
  | (a) The existing check key_type everywhere, the accepted types from one constant, the clause on the CA from a second one where the key is RSA | One check for the import, the pending key, the key file and the Secret (Q-SIG-427 stays true). Codes that exist: 422 validation_failed with reason signing_key_type at /key or /chain; the files' refusal "... (key_type)" with signing.identity.refused; 422 validation_failed, not_one_of at /keyType for the request. The sentence names what it got and the accepted types, and for an RSA key that the CA may have one. | The request's refusal is the generic list sentence, without the remark on the CA. |
  | (b) A new top-level code such as signing_key_rsa | A client can tell RSA from another wrong type by the code. | A second code for one rule; a new entry in the error reference, the web's words and the Terraform client for a case the list already explains. |
  | (c) The accepted types only, no remark on the CA | Shorter. | The option the owner chose says a company CA with an RSA key can still issue; an administrator who reads "no RSA" would think the CA must change. |

  **Chosen:** (a).

  **Why:** It reuses what exists and answers the question the refusal raises. An Ed25519 key does not raise the question of the
  CA, so its refusal does not answer it. The page has one reason and so one sentence for every wrong type
  (`signing.check.key_type`).

  **A stored RSA identity after the update**

  | Option | For | Against |
  |---|---|---|
  | (a) Nothing is built for it; the existing rules decide what happens | No code and no migration for data only an older version wrote (the stage rule; the sibling packages of this plan decide the same way). Every effect is one an existing block already defines (Q-SIG-522, Q-SIG-523, R-SIG-046, R-SIG-057). | The row keeps the state current while it signs nothing, against the spirit of the owner's rule of 2026-12-18 on what is removed (rules.md, section 5); accepted because no installation is known to hold one. Its **Key** fact is empty and the API answers keyType "" for it, outside the enum; the job's runs fail until the administrator replaces the identity. |
  | (b) A migration retires every stored RSA identity and deletes a pending RSA key | A clean state at once: the page shows no identity, nothing an RSA key signed is served, and the next identity signs everything again. | A migration of stored data, which the stage rule excludes; it matches RSA by bytes of the DER in SQL; receipts vanish until a new identity is installed. |
  | (c) A read-side rule: an identity whose key is of no accepted type is shown as unusable | The screen says why nothing is signed. | A new value in the API and a new state on the screen that exist only for old rows: the tombstone the owner's rule of 2026-12-18 forbids. |

  **Chosen:** (a). The owner is asked before the landing (point 15).

  **Why:** Quader is pre-alpha without installations in use, and the owner's Helm values name no signing identity. What such an
  installation sees:

  - An uploaded RSA identity stays current. `key.Open` refuses its key with the key_type sentence, so the job `signing` fails
    its run, signs nothing, work queues up, the job page shows a failed `signing` job with the sentence after each wake, and
    QuaderSigningIdentityNotLoaded fires after 15 minutes. The signatures page shows the identity as current with subject and
    validity, an empty **Key** value and the line that npm packages are not signed, and offers **Replace** and **Remove** as
    always. The administrator creates a new key; the new identity is announced, switches, and the RSA one becomes previous,
    which he may retire.
  - An RSA identity of the Helm values stays current, every worker refuses the files with the sentence on the page
    (signing.identity.refused once), and no worker holds the key. An ECDSA pair in the Secret is announced and switched without
    a restart.
  - A pending RSA key answers 422 at /chain with signing_key_type when its certificate is uploaded; **Discard** and a new key
    follow.

  **Signatures an RSA identity made earlier**

  | Option | For | Against |
  |---|---|---|
  | (a) They stay as stored and served while their identity is current or previous | No code. They still verify for a client: cosign and sigstore-go take an RSA leaf, the trusted root keeps listing that chain by the identity's state, and Quader checks no signature it made itself. They are made again by the next current identity through discovery, and **Retire** withdraws them at once. | Until the administrator replaces or retires the identity, Quader serves receipts signed with an RSA key. |
  | (b) Stop serving them with the update | Nothing RSA-signed of Quader's is served from the first minute. | The serving statements go by state; the key type is not a column, so this needs a migration or a new column for old rows only. Files lose their receipt until a new identity exists. |

  **Chosen:** (a).

  **Why:** The finding is policy, not a break: an RSA signature of 2048 bits or more is not forged today. The existing rotation
  already replaces them, and the administrator has **Retire** for the moment he wants them gone. Said in the same new Q-SIG
  block and on docs/security/artifact-signatures.md.

  **An RSA key in the chart's values: render or start**

  | Option | For | Against |
  |---|---|---|
  | (a) The chart's own member fails the render; a key inside an existing Secret is refused by the worker's look and shown on the admin page | The schema stops what the values themselves say (algorithm, size) before anything is installed. A Secret's content is not readable at render time, and the worker's refusal already exists with the page, the audit event and the alert. The worker keeps running its other jobs. | With an existing Secret the operator learns it after the rollout, on the admin page or from the alert, not from helm. |
  | (b) The worker refuses to start with an RSA key file | Loud: the rollout stops. | A signing misconfiguration would stop scans, cleanups and every other job of the worker, and a Secret that cert-manager swaps later would crash running workers. |
  | (c) A hook Job reads the Secret before the upgrade and fails the release | Found at helm upgrade. | A new Job with the right to read the Secret, for a check the worker makes anyway; nothing under helm template. |

  **Chosen:** (a).

  **Why:** Each kind of input is refused at the earliest point that can see it, with means that exist. The sentence that names
  the accepted types reaches the operator on the admin page and in the audit event; the schema's message names the member, and
  the values comment and the reference name the types.

  **The shape of `signing.identity.certManager.privateKey`**

  | Option | For | Against |
  |---|---|---|
  | (a) The member algorithm goes; size stays with 256 (in the field) or 384 | The same shape SRL-CHARTKEYS-1 gives the TLS block; a value that can only be ECDSA is no value. P-384 stays possible for a CA profile that asks for it. | A values file that says algorithm: ECDSA fails the render too and must drop the line. |
  | (b) Keep algorithm with the one value ECDSA | Old values with ECDSA keep rendering. | A setting with one legal value; keeping it for old values files is the compatibility the stage rule forbids. |
  | (c) Fix ECDSA 256, no member at all | Nothing to set. | Takes P-384 away from the chart although the identity accepts it. |

  **Chosen:** (a).

  **Why:** One shape for both certificate blocks of the chart, and the schema refuses RSA by construction.

  **The default key type in the field**

  | Option | For | Against |
  |---|---|---|
  | (a) ECDSA P-256 in the field, ECDSA P-384 to choose | The only type that also signs npm packages; unchanged from today; a default is a value in the field. | None found. |
  | (b) ECDSA P-384 in the field | The larger curve. | Local npm packages would be unsigned by default (H-2886). |
  | (c) No field: always P-256, P-384 only by import or the Helm values | One field fewer behind **More options**. | The option the owner chose names a choice with two entries; a CA profile that asks for P-384 would force the key through a browser. |

  **Chosen:** (a).

  **Why:** The option he chose says the choice has two entries; P-256 is the type every verifier and npm take. The API's default
  stays ecdsa-p256.

  **One list of key types or two**

  | Option | For | Against |
  |---|---|---|
  | (a) One list, `KeyTypes`; `RequestKeyTypes` goes | The two lists are equal now; a second function with the same content invites them to drift. | Q-SIG-425's distinction between what a request makes and what is accepted disappears from the code. |
  | (b) Keep both functions with the same two values | Smaller diff; follows the first assessment's wording. | Dead distinction. |

  **Chosen:** (a).

  **Why:** What a request makes and what is accepted are the same set after the owner's choice. The API's request keeps its own
  inline enum with the default.

  **A PKCS#1 block ("RSA PRIVATE KEY") at the import and in the key file**

  | Option | For | Against |
  |---|---|---|
  | (a) Refused by its block type as key_type, without parsing, before the check for legacy encryption | The form holds RSA keys only, so the type is known from the header; the administrator reads the same sentence as for a PKCS#8 RSA key; no RSA parser stays in the path. cert-manager wrote RSA keys in this form. | The sentence cannot name the key's size. |
  | (b) Refused as malformed: "the PEM block is RSA PRIVATE KEY; give ..." | No special case. | Says the form is wrong where the key type is; the reader would convert it to PKCS#8 and be refused again. |
  | (c) Parse it, then refuse through `KeyTypeOf` | Names the bits. | Keeps `x509.ParsePKCS1PrivateKey` for a key that is always refused. |

  **Chosen:** (a).

  **Why:** One refusal per cause, and the least RSA code that still tells the reader what to ask the CA for.

  **The import dialog names the accepted key before a refusal**

  | Option | For | Against |
  |---|---|---|
  | (a) The hint under **Private key** starts with "An ECDSA P-256 or P-384 key as PKCS#8 or SEC 1, encrypted or not." | The administrator learns the type before sending a key; one clause in a hint that exists. | A slightly longer hint; a UI text change to render. |
  | (b) Leave the hint; the refusal says it | No UI change beyond the select and the sentence. | The first thing an administrator with an RSA pair sees is a refusal. |

  **Chosen:** (a).

  **Why:** The import is where a company's RSA pair would arrive; saying the type where the key is pasted is the plain path.
  Rendered and shown to the owner with the rest.

  **How the reversed decision blocks are kept**

  | Option | For | Against |
  |---|---|---|
  | (a) Q-SIG-53 becomes the owner's decision with a true heading; Q-SIG-425 and 427 are amended; Q-SIG-426 and 428 are marked Superseded and keep their headings | The record shows what was decided and when it was reversed, as other superseded blocks of the specification do; no heading claims RSA is accepted. | Two anchors change and their links must follow (four files). |
  | (b) Delete Q-SIG-426 and Q-SIG-428 | Nothing about RSA left in the decisions. | The history of why the chart's value existed is lost; rows of docs/decisions.md and links break. |
  | (c) Amendment notes only, headings unchanged | No link changes. | The heading of Q-SIG-53 would still say "or RSA". |

  **Chosen:** (a).

  **Why:** Follows the specification's own convention for a superseded decision and the rule that the owner's words stand
  verbatim in the block they decide.

  **The tests of a key that is not P-256 and of a refused pair**

  | Option | For | Against |
  |---|---|---|
  | (a) The integration test's non-P-256 pair becomes P-384, its refused pair the RSA 3072 fixture; one RSA fixture is left, rsa-1024.pem goes | The behaviours that stay (no npm key ID, no npm work, discovery signs later) keep their one integration proof at the same 8 s; the refusal is shown with the key size Quader used to make itself. | None in run time. |
  | (b) Drop the non-P-256 leg from the integration test | About 2 s less in the area signing. | Q-SIG-429 and the empty keys document under a P-384 identity would have no test against the stack. |

  **Chosen:** (a).

  **Why:** Each behaviour stays tested once at the tier that shows it, with no added time and less data.

### SRL-SIGSTORE-1: A keyless signature counts as verified only with the public log entry and certificate proof its trust root asks for.

- **Findings:** SR-144
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule: what a Sigstore bundle must prove is decided by the trust root it is judged against, never by the bundle. Enforced in Judge of internal/signatures/scheme/sigstore/judge.go, the one place the trust step judges a bundle.
  2. The options: WithObserverTimestamps(1) always, as today; WithTransparencyLog(1) when the root lists at least one Rekor log; WithSignedCertificateTimestamps(1) when the root lists at least one CT log. knowsLog is removed.
  3. A root without a log (a private Sigstore that does not log) keeps the timestamp-only path. Reason: the root's owner said what his deployment has.
  4. First step of the builder: run the existing real PyPI sample (TestR_SIG_080, judged against the shipped root) and every other real bundle the tree holds with both requirements. Decision made in advance: if a real sample fails on the SCT step alone, the SCT requirement is left out and written as a gap under 'What this does not cover' of docs/security/artifact-signatures.md; the log requirement lands in either case.
  5. sigstoretest gains a root variant with the virtual Sigstore's timestamp authority and one with its CT log, and a bundle signed with a timestamp and no log entry (VirtualSigstore already offers TimestampResponse, TimestampingAuthorities and CTLogs).
  6. The spec says the rule in R-SIG-007 and R-SIG-008 with one new Q-SIG block (decided in the security review); the builder reserves its identifiers at the start.
- **Where:** internal/signatures/scheme/sigstore/judge.go; internal/signatures/scheme/sigstore/sigstoretest/sigstoretest.go; the package's tests.
- **Tests:** Unit, internal/signatures/scheme/sigstore, bytes, milliseconds each: (1) a root with a log, an authority and a timestamp authority, a bundle with a valid chain and a timestamp but no log entry: Known is false; (2) the same bundle under a root without a log: Known is true, proof 'timestamp'; (3) a root with a CT log and a leaf without an SCT: Known is false. The positive case with log entry and SCT is the existing real PyPI sample, unchanged. No integration case is added; no CI leg gains a second.
- **Gate:** signatures, signing
- **Docs:** docs/spec/signatures.md (R-SIG-007, R-SIG-008, one new Q-SIG block); docs/decisions.md (its index row); docs/security/artifact-signatures.md ('What a verdict rests on'); docs/manual/security/signatures.md (one sentence at the Sigstore identity anchor: a trust root that lists a log requires the log entry); docs/developer/signatures.md if it describes Judge.
- **Depends on / collides with, by its decider:** SRF-TEXT-1 (in work): no shared code file (its planner names judge.go as another file), but both add Q-SIG blocks to docs/spec/signatures.md and rows to docs/decisions.md and edit docs/security/artifact-signatures.md; this package reserves its identifiers after Q-SIG-542 and H-4809 and rebases the pages. Not side by side with SRL-TUF-1 (the same three pages).
- **What a user or administrator notices:** A keyless signature without an entry in a log its trust root lists reads 'Signed, signer not trusted' and no longer passes a gate that asks for verified signatures.
- **Shares files with** (not built side by side): SRL-TUF-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-144** (holds as reported): A Sigstore bundle is known to a trust root without a log entry and without a certificate-transparency check

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the trust root decides | In Judge, require one verified log entry when the root lists a Rekor log, and one SCT when it lists a CT log. knowsLog goes. A root without logs (a private Sigstore, Quader's own identity) keeps the timestamp-only path. R-SIG-007 and R-SIG-008 say it. | A keyless signature without a log entry reads 'Signed, signer not trusted' under a root that has a log, as cosign refuses it by default. Signatures from npm, PyPI and cosign's defaults carry both. | Two conditions, no setting, one branch less. It is the configuration sigstore-go documents. The signer's own document no longer relaxes the check. | A company root pasted from the public one but used with unlogged signing would have to drop its logs from the document. Very old Fulcio certificates without an embedded SCT are no longer known (from my knowledge of Fulcio, not checked). |
  | B: the log entry only, no SCT | As A without the CT rule. Write down that a certificate missing from CT passes. | As A, but no signature is refused for a missing SCT. | sigstore-go's own PyPI example demands the log and not the SCT. No risk with certificates that lack an embedded SCT. | A certificate made with a stolen authority key and never published stays invisible in CT. One line saved for a second gap. |
  | C: document it | An H- gap on docs/security/artifact-signatures.md. | Nothing changes. | No work. | The fix is smaller than the page's text, and the gap undermines what the gate onlyVerified promises. |

  **Chosen:** Option A, in SRL-SIGSTORE-1. The trust root decides what a bundle must prove, never the bundle: Judge requires one
  verified log entry when the root lists a Rekor log (len(RekorLogs()) > 0) and one verified signed certificate timestamp when
  the root lists a CT log (len(CTLogs()) > 0); knowsLog goes. A root without logs keeps the timestamp-only path. One decision
  made in advance for the builder: he first runs the existing real PyPI sample (and any real npm or cosign sample the tree
  holds) against the shipped root with both requirements. If a real sample fails on the SCT step alone, the SCT requirement is
  left out and written as a gap on docs/security/artifact-signatures.md; the log requirement lands in either case.

  **Why:** A few lines, and it is the configuration the reference verifiers use for the public Sigstore. Today the signer's own
  document switches the log requirement off, which removes exactly what a gate with onlyVerified is supposed to rest on: that
  the signing is publicly recorded. npm, PyPI and cosign's defaults produce both proofs, so no real client is refused.
  Documenting it instead would cost more words than the fix.

  **Checked in the code by the decider:** Read internal/signatures/scheme/sigstore/judge.go whole: Judge (114-152) always sets
  WithObserverTimestamps(1) and adds WithTransparencyLog(1) only when knowsLog (171-182) finds an entry of a log the root knows
  in the bundle itself. No other verifier option is set anywhere under internal/ or cmd/ (grep). Read sigstore-go v1.4.0
  pkg/verify/signed_entity.go: SCTs are verified only under requireSCTs (702, 718), log entries only under requireTlogEntries
  (850), and requireObserverTimestamps counts one RFC 3161 timestamp as enough (895-911). pkg/verify/tlog.go 92-96: an entry of
  a log the root does not know is skipped, so under WithTransparencyLog(1) such a bundle misses the threshold. Caller:
  internal/signatures/trust/trust.go sigstoreKnows (419-438). The pre-assessment is right on every decisive fact. Two additions:
  (1) sigstore-go's VirtualSigstore, which sigstoretest wraps, already offers TimestampResponse, TimestampingAuthorities and
  CTLogs, so the three test cases need no new machinery; its leaves carry no SCT, so the positive SCT case can only be the real
  PyPI sample that pep740_test.go already judges against the shipped root. (2) Quader's own identity root
  (internal/signing/root.go:62) lists certificate authorities only, no log and no timestamp authority, so it never passes Judge
  today either; the pre-assessment's 'Quader's own identity keeps the timestamp-only path' is imprecise, and how its signatures
  become trusted was not traced by me. Not run: whether the real sample's SCT verifies.


### SRL-TUF-1: The update of the public Sigstore root can no longer be turned back to an older root or key list.

- **Findings:** SR-148
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built:**
  1. Rule: a refresh starts its root chain from the newest TUF root Quader ever verified, and fails when it verifies an older version of the snapshot, the targets metadata or npm's delegated role than Quader verified before or than the release ships. Equal versions pass.
  2. What is kept: three rows more in signature_trust_roots, 'tuf/root.json', 'tuf/targets.json' and 'tuf/registry.npmjs.org.json', each with the metadata's bytes as served and its version in the number column. Decision: rows of the existing table, not new columns. It already is name, document, number and time, travels with the backup, and its readers look rows up by name. One migration widens the name CHECK; the builder confirms no reader lists every row to a screen.
  3. Refresh (internal/signatures/shipped): Refreshed gains the newest verified root's bytes and version and the versions of targets and of the role registry.npmjs.org, read from the updater's trusted metadata; the root's bytes are those the fetcher received. RunTrustRoot passes as RefreshOptions.Root the newest by version of the kept root, the release's newest shipped root (data/tuf) and sigstore-go's embedded one.
  4. The comparison is a pure function in internal/signatures/shipped (have, release, got: a typed rollback error that names the role and both versions). The floor of each role is the higher of the kept version and the release's (read from the shipped metadata, not from file names).
  5. StoreTrustRoot runs the comparison first, before it clears the last failure. A rollback stores nothing; the job records it as every failed refresh (the existing code refresh_failed, the event at most once a day) with the sentence 'the update repository served older metadata (targets version 13) than Quader verified before (14)'. No new event type and no setting.
  6. A successful refresh writes each of the three rows whose version rose, also when the snapshot itself is not newer.
  7. After a restore the floor is the backup's and the release's, which is older, never wrong.
  8. tuftest gains a second root version signed by the first one's keys with a rotated online key.
- **Where:** internal/signatures/shipped/refresh.go, shipped.go, release.go; internal/signatures/shipped/tuftest/tuftest.go; internal/signatures/job/trust.go (RunTrustRoot); internal/signatures/store/roots.go; internal/meta/postgres/queries/signature_trust.sql with the generated code; one migration under internal/meta/postgres/migrations (the name CHECK).
- **Tests:** Unit, internal/signatures/shipped with tuftest, a repository of a few hundred bytes, milliseconds each: (1) after a refresh at root version 2, a repository that answers 404 for 2.root.json and signs a higher snapshot with version 1's rotated-out key is refused when the refresh starts from the kept root; (2) Refreshed carries the root and the three versions; (3) the comparison's table: older snapshot, older targets, older npm role each refused with its sentence, equal and higher pass, the release's versions count as a floor. Integration, one case in signatures, bytes, under a second: a refresh with an older targets version leaves the rows and the root in use as they were and sets the last failure; the next good refresh clears it and writes the rows. The leg of the area signatures gains under a second.
- **Gate:** signatures, postgres, conventions
- **Docs:** docs/spec/signatures.md (R-SIG-017: start root, kept metadata, the rollback rule; R-SIG-040 where it explains tuf_version_number; the schema listing of signature_trust_roots; one new Q-SIG block); docs/decisions.md; docs/security/artifact-signatures.md (the trust root's refresh; a mirror that lags fails until it catches up); docs/developer/signatures.md and docs/developer/database.md if they list the table; docs/manual/security/signatures.md (one sentence at Public Sigstore root: what the new failure means and that a mirror behind the public repository causes it).
- **Depends on / collides with, by its decider:** SRL-SIGSTORE-1 (the same pages: docs/spec/signatures.md, docs/security/artifact-signatures.md) and SRF-TEXT-1 (in work; the same pages and docs/decisions.md): identifiers after theirs. The migration takes the next free number at landing; a package that lands a migration first makes this one renumber.
- **What a user or administrator notices:** Nothing in normal use. A repository or mirror that serves older metadata than Quader already verified shows as the Last failure of the section Public Sigstore root, and the root in use stays.
- **Shares files with** (not built side by side): SRL-SIGSTORE-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-148** (holds as reported): The refresh of the public trust root starts at the embedded TUF root each time and keeps no trusted metadata

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: keep what was verified and never go back | signature_trust_roots gets a row for the newest verified TUF root and the versions of targets.json and of the npm role. A refresh starts from the newer of the stored root and the release's shipped root, which RefreshOptions.Root already allows. It fails when the version of targets or of the npm role is below the stored one. The root is written on every successful refresh, not only when the snapshot is newer. | Nothing in normal use. A rollback shows as the Last failure of the section Public Sigstore root, with a sentence that the repository served older metadata, and the root in use stays. | This is TUF's own client rule, and it closes the finding whole. The table, the transaction and the failure display exist. | A migration and three more values to keep, against an attacker who needs rotated-out keys. |
  | B: the release is the floor | The refresh starts from the shipped 16.root.json instead of sigstore-go's embedded root, and refuses versions of targets and the npm role below the release's. snapshot.json records these versions at the build. Nothing is stored in the database. | As A, but only against going back behind the installed release. | A few lines, no migration. The window shrinks from 'since sigstore-go's release' to 'since Quader's release'. | A rotation after the installed release stays reversible. That remainder has to be written down as a gap. |
  | C: document it | An H- gap beside H-1170 on docs/security/artifact-signatures.md. | Nothing changes. | The attack needs keys that are hard to get. | The release already carries a newer root than the one used. Leaving that unused is hard to justify. |

  **Chosen:** Option A, in SRL-TUF-1, with the store shaped as rows not columns: Quader keeps the newest TUF root it verified
  and the versions of the targets metadata and of npm's delegated role, starts every refresh from the newest of the kept root,
  the release's shipped root and the embedded one, and fails a refresh that verifies an older snapshot, targets or npm-role
  version than it verified before or than the release ships. Details in the package.

  **Why:** A TUF client that keeps nothing has no rollback protection: the party that answers for the repository decides how far
  the root chain goes. The case this guards is the one TUF's root rotation exists for, an online key withdrawn after a
  compromise, and it is the public root behind every keyless verdict. The parameter, the table, the failure display and the test
  repository exist, so it costs about a day and leaves no gap to write down. Option B (the release as the floor) leaves exactly
  the rotation after the installed release open.

  **Checked in the code by the decider:** Read internal/signatures/shipped/refresh.go whole: refresh (29-72) starts from
  tuf.DefaultRoot() unless RefreshOptions.Root is set, with DisableLocalCache, and returns only the two targets and the
  snapshot's version. internal/signatures/job/trust.go RunTrustRoot (339-367) passes URL, Client and Now, never Root.
  internal/signatures/store/roots.go StoreTrustRoot (36-76) compares the snapshot's version alone with the stored one and the
  release's. Two details the pre-assessment does not name: StoreTrustRoot clears the last failure (SignatureTrustRootSucceeded)
  before it compares anything, and a refresh whose snapshot is older than the stored one counts as a success that confirmed the
  root in use. The release embeds data/tuf/15.root.json and 16.root.json and release.go's comment calls them 'the root versions
  after the one sigstore-go embeds', which fits the claim that every run starts two roots behind; I did not open sigstore-go's
  embedded root or go-tuf's loadRoot. The table signature_trust_roots (migration 00098, renamed in 00100) is name, document,
  number, time with a CHECK on two names; its readers look rows up by name (store/trust.go 92-98, 327-337; roots.go). The
  pre-assessment is right. The attack itself was not run by anyone.


## Notes

The question named below was answered by the owner on 2026-12-23; the package's section holds the answer.

The decider: Read only: nothing was built, run, generated or written in the checkout; no git command that changes state; no
secret value was met. One question for the owner, SR-145. Its package (SRL-SIGNKEY-1, about M) is cut after his answer and
carries the signing half of SR-146; SRL-CHART-1 does the TLS half now and does not wait. Where I left the pre-assessment's
recommendation: - SR-147: the RSA floor applied to DSA (2048 bits, Q of 224) instead of refusing every DSA key, because the
public Terraform registry accepts DSA keys and Terraform verifies them. - SR-172: a key file is recognised by its content, not
by a list of names; .treeinfo and .discinfo stay by name; everything else is 404. The enforcement moves from parsePath to the
remote adapter's hooks. - SR-169: the token bound is 4 MiB, not 1 MiB. - SR-146: the pre-assessment's statement that the schema
already refuses wrong pairs holds for the signing block only; the TLS block's schema has no pair rule. - SR-148: option A as
recommended, stored as three rows of the existing table instead of new columns, with the comparison placed before the last
failure is cleared. SRL-LIST-1 also closes SR-222 (the ten lists through ParseList, and the VS Code REST search, which the
package includes) and SR-308 (the NUL in a filter), which belong to other groups of this assessment: whoever decides those two
should mark them as riding with SRL-LIST-1 instead of cutting a second package over internal/api/edge/list.go. Not in the
package and not traced by me: GET .../upstream/search, whose q declares maxLength 1024 and does not go through the path SR-205
describes. Not checked, and so not claimed: - SR-144: whether the real PyPI sample's SCT verifies under sigstore-go (the
builder's first step, with the fallback decided in the package); how Quader's own identity's signatures become trusted (its root
lists no log and no timestamp authority, so it does not pass Judge today either). - SR-147: how many Terraform providers are
signed with a DSA key, of any size; the gpg listing of the shipped key rings was not repeated. - SR-148: sigstore-go's embedded
root version and go-tuf's loadRoot were taken from the review and the release's own comment, not opened; the attack was not run.
- SR-169: the size of the analysis a crafted image really yields. - SR-172: gatesDownload and the malware hook were taken from
the review; the vendor key file names are from my knowledge, not fetched; the vsx asset and unpkg routes of kind Metadata with a
path tail were not traced for the same question; whether the proxy engine carries a 404 from AcceptResponse and PrepareFill and
can remember it is the builder's first check. - SR-205: the database's cost of a long pattern. Order suggestion inside this
group: SRL-LIST-1 and SRL-PGP-1 first (an anonymous caller reaches the first; both collide with nothing), then SRL-IMGSCAN-1
(before SRF-MALMEM-1), SRL-SIGSTORE-1 then SRL-TUF-1 (after SRF-TEXT-1 has landed, same pages), SRL-RPM-1 (around SRF-RPMBASE-1
and SRF-MEM-1), SRL-CHART-1 any time. Every package reserves its Q- and H- identifiers at its start, after H-4809.

The first reader: Read only; nothing was built, run or changed in the checkout. Outside it I made two checks: gpg listed the
armored key files of the checkout for DSA keys, and I fetched Google's public Linux signing key file. What reading could not
show: - SR-169: the size of an analysis a crafted image really yields. - SR-205: the database's cost of a long pattern. -
SR-144: whether the real PyPI sample's SCT verifies. - SR-147: how many Terraform providers are signed with DSA only. - SR-148:
the attack itself. Corrections for the report: - SR-146: the values' schema was not read by its reviewer. It already refuses
wrong pairs of algorithm and size, and adding Ed25519 as the report suggests would be wrong. - SR-222: the lists of malware
finds and signature finds are bounded at 256 characters already. - SR-172: the reason 'network install' of Q-RPM-34 does not
hold with the 16 MiB bound (H-4019). Only SR-145 has a question for the owner. His recorded policy (no RSA) and the decision
taken on 2026-12-09 after his answer about other companies' certificates point in different directions.
