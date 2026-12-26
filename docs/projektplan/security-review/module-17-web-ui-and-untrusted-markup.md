# Security review · module 17: Web UI and untrusted markup

Part of the [security review report](../SECURITY_REPORT.md): what 2 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `web/src` and the build configuration under `web/`, `internal/formats/untrusted`, every caller of goldmark and
bluemonday, `internal/webui`, `internal/formats/{guide,setup}.go`, `internal/api/v1/setup_snippets.go`;
`docs/security/{untrusted-markup,documentation,ui-asset-store,user-avatars}.md`.
Focus: Angular sinks (`[innerHTML]`, `bypassSecurityTrust*`, direct DOM writes, programmatic `href`, `window.open`, `location`),
untrusted SVG, client-side markdown, rendering of README, descriptions, vulnerability texts, assistant output, audit details and
property values; iframes; `postMessage` without an origin check; return URLs in the router; where credentials live in the
browser, secrets in URLs; the CSRF token sent to other origins; runtime third-party resources; values of another user
interpolated into shell snippets a reader copies; the sanitiser policy (elements, attributes, schemes, `style`, clobbering),
sanitise-then-transform order, sanitised documents served from the application origin; the quality of the
Content-Security-Policy and Trusted Types.

## Findings

1 Medium · 7 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-040](#sr-040) | Medium | Confirmed | The shared zip reader bounds its own scan of the central directory, not the one archive/zip then parses |
| [SR-189](#sr-189) | Low | Confirmed | Client setup quotes a value as a bare shell word although the template places it inside a quoted string |
| [SR-190](#sr-190) | Low | Confirmed | Client setup takes any text with a pattern character as a package and substitutes placeholders in sequence |
| [SR-191](#sr-191) | Low | Confirmed | Client setup writes the package and the version unescaped into snippets of build and script languages |
| [SR-192](#sr-192) | Low | Confirmed | The UI's `script-src 'self'` admits every stored file an uploader gave a script type |
| [SR-193](#sr-193) | Low | Confirmed | A hashed file of the UI is served with the type of its extension and without a Content-Security-Policy |
| [SR-194](#sr-194) | Low | Suspicion | The shared JSON reader accepts duplicate member names and matches members without regard to letter case |
| [SR-195](#sr-195) | Low | Confirmed | README text and names reach the page with bidirectional controls, and the UI isolates none |
| [SR-303](#sr-303) | Info | Confirmed | Sanitized upstream HTML has no bound on its size after the image rule ran |

<a id="sr-040"></a>

### SR-040: The shared zip reader bounds its own scan of the central directory, not the one archive/zip then parses

- **Severity / CWE:** Medium / CWE-770 (allocation without limits), CWE-436 (interpretation conflict)
- **Status:** Confirmed for the code path (read against the Go 1.27.5 source of `archive/zip`); the memory
  factor is estimated from the struct sizes, not measured. Round 1 listed this reader as sound ("central
  directory scanned and bounded before `archive/zip`"); the scan is sound, its binding to `archive/zip` is not.
- **Fixed:** 2026-12-23, by the change "a zip archive whose table of contents can be read in two ways is refused before it is
  opened" (package SRF-ZIP-1; R-ARCH-028, R-NUGET-005, Q-ARCH-1573, Q-ARCH-1574, Q-NUGET-89). Measured by the builder: an
  archive of 47 MB with a million extra headers took 270 MB before it was refused, and is refused now after 74 KB. An archive
  with bytes between its table of contents and its end record, with a second end record, or with two end records that disagree
  is refused from its last bytes, in every format that reads zips and in NuGet's own reader; a zip64 record counts whenever its
  locator is there, so a package between 2 and 4 GiB as Python writes it stays readable. Of 8,873 real archives compared none is
  newly refused. Seen beside it and not this finding's: the shared bound of 10,000 entries refuses a few real wheels
  (`torch-2.0.1+cu118` has 10,092; read, not run); since SRF-PYENTRIES-1 Python has a bound of its own (Q-PYPI-380).
- **Module:** Web UI and untrusted markup
- **Location:** `internal/formats/untrusted/zip.go:132-146` (`openZip`), `:410-440` (`scanCentral`),
  `:445-496` (`endRecord`), `:594-619` (`checkLocal`); the standard library's
  `archive/zip/reader.go:124-161` (`init`), `:600-618` (base offset), `:673-689` (`findSignatureInBlock`).
  The same flaw closed for one format: `internal/formats/nuget/nupkg/scan.go:118-126`,
  `internal/formats/nuget/nupkg/nupkg.go:91-111`.
- **Description:** `NewZip` promises that "an archive with millions of entries costs one bounded scan, not
  their memory". `scanCentral` reads exactly the `total` records the end record names, inside the `cdSize`
  bytes it names, and refuses more than `Limits.Entries` (10,000 by default). `openZip` then calls
  `zip.NewReader(src, size)` and only afterwards compares `len(zr.File)` with the scan's count. The two
  readers do not read the same directory in two cases, and the scan does not refuse either:
  1. *Records behind the directory.* `scanCentral` checks `cdOff > size-cdSize` only; it does not require
     that the end record (or the zip64 record and its locator) begins where the directory ends. `archive/zip`
     ignores the directory's size and the full count: it reads central headers "until we encounter a bad one"
     and compares 16 bits of the count afterwards. When bytes stand between the directory and the end record
     its base offset comes out positive, and it falls back to 0 because a valid header stands at the raw
     offset. Central headers placed after `cdOff+cdSize` are therefore all parsed, one `zip.File` each, before
     line 144 refuses the archive.
  2. *A second end record.* `endRecord` takes the end record whose comment ends exactly at the end of the
     file. `findSignatureInBlock` takes the last signature whose record and comment merely fit. An end-record
     signature inside the comment of the first one makes `archive/zip` read the directory that one names,
     which the scan never saw.
  In both cases the number of entries `archive/zip` allocates is bounded by the archive's size (one per 46
  bytes), not by `Limits.Entries`. Beyond memory, `openZip` binds the two readings by count and by `f.Name`
  alone. Flags, method, sizes and the data offset are taken from `archive/zip`'s entries, and `checkLocal`
  compared the local headers of the scan's records. With a second directory of the same names in the same
  order, the entries opened later are ones no local-header check ran on. The NuGet reader has both fixes
  (Q-NUGET-89, its audit finding F-26): it refuses a further end-record signature and compares flags, method,
  sizes and `DataOffset()` per entry. The shared reader was left as it was; no page of `docs/security` or
  `docs/spec` records that as a gap.
- **Trigger condition:** A zip archive reaches `untrusted.NewZip` (24 call sites: Terraform modules and
  providers, PyPI wheels, Go module zips, Maven jars, Composer archives, VS Code extensions, signature
  views, NuGet signature reading) or `NewZipDeclared` (advisory archives). The sender is a holder of `deploy`
  on a repository of such a format, or an upstream behind a remote (artifacts up to
  `outbound.max_artifact_bytes`, 10 GiB by default). The archive holds a small valid directory and either
  many further central headers between it and the end record, or a second end record in the comment.
  Not verified: whether each caller has charged the memory guard for more than the archive's size before
  `NewZip`, and the resident memory of a run.
- **Impact:** Heap of several times the archive's bytes per inspection (a 46-byte record becomes a `zip.File`
  of roughly 200 bytes with its header fields), held until `zip.NewReader` returns, on the API or worker
  process that inspects; several uploads at once multiply it. The entry bound of R-ARCH-028 does not hold for
  the parse it was written for. Second, an archive with two directories of equal names passes the reader that
  is documented to refuse "what two readers could resolve differently": Quader inspects the bodies of one
  directory while a client that picks the end record by the other rule reads the other. Which clients do so
  was not verified; the malware scanner's walk picks the last signature as `archive/zip` does
  (`docs/security/malware-scanning.md:522`).
- **Fix recommendation:** Carry Q-NUGET-89 into `untrusted/zip.go`: refuse any end-record signature after the
  chosen one; require the directory to end exactly where the end record, or the zip64 end record followed by
  its locator, begins; in `openZip` compare flags, method, both sizes and `DataOffset()` of every entry with
  the scan's record and refuse a difference. Then let the NuGet reader use the shared scan.
- **Regression test:** Unit tests in `internal/formats/untrusted`, bytes and milliseconds: (1) one entry, a
  thousand further central headers behind the directory, a `ReaderAt` that counts reads: `NewZip` answers
  `Refused` and no read touches the appended region; (2) a second end record inside the comment naming
  another directory: `Refused`; (3) two directories with the same names and other local offsets: `Refused`.
- **Dependencies:** Q-NUGET-89 and R-ARCH-028 of the spec. Independent of round 1's findings. Module 14's
  "The zip walk of the malware scanner keeps a name of up to 64 KiB for each of 65,536 noted local headers"
  is another reader of the same bytes.

<a id="sr-189"></a>

### SR-189: Client setup quotes a value as a bare shell word although the template places it inside a quoted string

- **Severity / CWE:** Low / CWE-78
- **Status:** Confirmed (the path from the query parameter to the answered snippet is traced; that a value which breaks
  the quoting reaches a reader through the UI is not: the UI sends the name and version of a stored version only, and
  the stored versions of CRAN and pub are parsed by their format; the other formats' version grammars were not
  checked)
- **Fixed:** 2026-12-24, by the change "a command or build file line shown for a package holds its name and version as plain
  values, or the request is refused" (package SRL-SNIPPET-1; R-API-030, R-ARCH-008, R-ARCH-010, Q-API-634). A template that
  writes a value inside quotes of its own says so (`SetupTemplate.InString`), and a value there is written only when it is
  plain: letters, marks, digits, connectors and `@ / . + : = ~ ^ -`. Any other is `422` naming the parameter. The builder's new
  tests failed first for the reason the finding names. It compared 34,200 lines, every template with 7 packages and 4 versions,
  before and after: only CRAN and pub's local install differ, with a name neither format can store. pub's local install was run
  with a real Dart client; the CRAN commands were not run with a real R client, nor a PowerShell or cmd snippet in its own
  shell.
- **Module:** Web UI and untrusted markup
- **Location:** `internal/api/v1/setup_snippets.go:386` (`substitutePackage`), `:612` (`shellSafe`), `:621`
  (`shellQuote`); `internal/api/v1/packages_api.go:1081` (`setupValues`); templates
  `internal/formats/cran/setup.go:81`, `:85`, `:92` and `internal/formats/pub/setup.go:67`
- **Description:** `shellQuote` returns a value of safe characters as it is and wraps every other value in single
  quotes. That is correct only where the placeholder stands as a word of its own. Three CRAN install templates place
  `<package>` inside `Rscript -e '...("<package>")'`, a single-quoted shell string, and their `VersionSpec` puts the
  version into the same string; the single quotes `shellQuote` adds end the template's own string, so the "quoted" value
  is the one part of the line the shell reads unquoted. The pub template `pub add "<package>:{hosted: ..., version:
  <version>}"` places both inside a double-quoted string, where the added single quotes are literal characters and a
  command substitution in the value is still expanded. `version` is checked by `setupValues` only (256 bytes, no control
  character, no token shape, no leading `-`); no format's version rule sees it. `package` passes the format's
  `Normalize`, which for CRAN accepts any string that holds a pattern character (see the next finding).
- **Trigger condition:** `GET /api/v1/projects/{p}/repositories/{r}/client-setup` with `client=r`, `renv` or `pak` on a
  CRAN repository, or `client=dart`/`flutter` on a local pub repository, and a `version` (or for CRAN a `package`) that
  holds a shell metacharacter. Any reader of the repository can ask; the harm needs a person who runs the answered line
  for a value someone else chose.
- **Impact:** The answer is presented as a line to paste. With a value under another party's control the pasted line
  runs that party's command on the reader's machine. R-API-030 promises that the API "quotes whatever it substitutes".
- **Fix recommendation:** Validate `version` with the format (a `Versions.Valid` of the descriptor, as `package` uses
  the name rule) and refuse what the format would never store. Make the quoting context a property of the template: a
  template whose placeholder stands inside a string declares it (`Context: "sq"` / `"dq"`), and the API escapes for that
  context (`'\''` inside single quotes; refuse `$`, `` ` ``, `"`, `\` inside double quotes) instead of wrapping. The kit
  (check 8) should run every install template with a hostile value and parse the result with a POSIX word splitter.
- **Regression test:** `internal/api/v1`, table test over every format's install templates of `Lang: "shell"`:
  render with package and version `a b;c$(d)'e"f` (where the name rule lets it through, else the version alone), split
  the line with a small POSIX lexer, assert the value arrives as exactly one argument or part of one, and that no
  unquoted `;`, `$(` or backtick remains. Bytes, microseconds per template.
- **Dependencies:**
  [SR-190](#sr-190);
  [SR-191](#sr-191);
  R-API-030, Q-NPM-50

<details>
<summary>The same flaw as module 5 (Management API handlers, files n to z) reported it: "Install snippets quote the package and the version for a bare shell word, also inside a template's quotes or code"</summary>

The duplicate check's note: The dropped finding's three numbered flaws in `substitutePackage`/`quoterFor` are this finding and
its two neighbours of the same file ("Client setup writes the package and the version unescaped into snippets of build and
script languages", "Client setup takes any text with a pattern character as a package and substitutes placeholders in
sequence"), which stay; take over the UI caller (web/src/app/views/packages/client-command.ts:36-56), that 21 name rules pass a
pattern, that a plain caret constraint already breaks pub's command, the link to the verify-snippet finding of m05-r1 and
Q-API-189.

- **Severity / CWE:** Low / CWE-78 (CWE-116, CWE-94)
- **Status:** Confirmed for the API (traced from the query parameters `package` and `version` of
  `GET .../client-setup` to the snippet text). Suspicion for the path through the UI: the web client passes the
  name and the version of a stored or upstream-listed version (`web/src/app/views/packages/client-command.ts:36-56`);
  whether a format's ingest or a remote's metadata can hold a name or version with the characters below was not
  traced (other modules). Round 1 called the quoting sound ("every substitution quoted for its language"); it is
  not, for the cases below.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/setup_snippets.go:386-417` (`substitutePackage`), `:558-570` (`quoterFor`),
  `internal/api/v1/packages_api.go:1081-1106` (`setupValues`), `:1209-1219` (the name rule),
  `internal/formats/cran/setup.go:81-89`, `internal/formats/pub/setup.go:67`,
  `internal/formats/maven/setup.go:151`, `:166-167`, `internal/formats/terraform/setup.go:84-98`,
  `internal/formats/hex/setup.go:78-79`, `internal/formats/huggingface/setup.go:26-27`, `:31-37`
- **Description:** `version` is held to four generic checks only (256 bytes, no control character, no token
  shape, no leading `-`); no format checks it. `package` passes the format's name rule, and 21 of the name rules
  accept any string that holds one of the pattern characters ``*?[]{},!\`` (for example
  `internal/formats/cran/format.go:127`, `maven/format.go:133`, `pub/format.go:163`). `substitutePackage` then
  writes `quoterFor(t.Lang)(value)` in place of `<package>` and `<version>`. Three flaws follow:
  1. `shellQuote` returns a single-quoted word. Templates of language `shell` place the placeholder inside
     their own quotes: CRAN's `Rscript -e 'remotes::install_version("<package>")'` with the version form
     `", "<version>`, and pub's `pub add "<package>:{hosted: ..., version: <version>}"`. A value that needs quoting
     closes the template's single quotes (CRAN), so the rest of the value is read by the shell; inside pub's double
     quotes the single quotes are literal and a command substitution in the value is run. A harmless caret
     constraint already breaks pub's command.
  2. For every other language `quoterFor` returns the value unchanged. The install snippets of language `text`
     and `python` are code: `build.gradle` (`implementation '<package>:<version>'`), `build.sbt`, `mix.exs`,
     `rebar.config`, Terraform's `version = "<version>"` and `<package-leaf> = {`, and the datasets script
     (`load_dataset("<package>", revision="<version>")`). A quote character in the value ends the string and the
     rest is code of a build script the reader runs.
  3. The replacement runs in passes: `<package-head>` and `<package-leaf>` first, then `<package>`, then
     `<version>` over the whole content (`:398-405`). A package that holds the text `<version>` (or a leaf that
     holds `<package>`) gets the second value's own quotes inside its quotes, which ends them (Maven's
     `mvn dependency:get -Dartifact=<package>:<version>`).
- **Trigger condition:** a caller with `read` on a repository asks the API directly (the answer goes to
  itself), or a person opens a version whose stored name or version text an uploader with `deploy` or an
  upstream registry chose, and copies the shown install command or file snippet. No configuration is needed.
- **Impact:** a command or a build file the page offers with a copy action carries a second command or code
  that runs on the reader's machine. No server-side effect.
- **Fix recommendation:** check `version` with the format's version rule where it has one and refuse `<`, `>`
  and quote characters otherwise; refuse a `package` that is a pattern and not a name in `clientSetup`; declare
  per template the context of each placeholder (bare word, inside double quotes, inside single quotes, a string of
  a file's language) and quote for that context, refusing a value the context cannot carry; substitute in one
  pass (`strings.NewReplacer` with all pairs) so no inserted value is scanned again.
- **Regression test:** `internal/api/v1`, table test of `renderSnippets` over every install template of
  `formats.All()` with a version and a package that hold a single quote, a double quote, `$(`, a space and the
  text `<version>`: the rendered snippet must tokenize (shell) or parse (the file's quoting) to exactly one
  value equal to the input, or the request must be refused. Bytes, milliseconds.
- **Dependencies:** [SR-090](module-05-management-api-n-to-z.md#sr-090)
  (same input, another sink); [SR-269](module-05-management-api-n-to-z.md#sr-269); R-API-030,
  Q-API-189

</details>

<a id="sr-190"></a>

### SR-190: Client setup takes any text with a pattern character as a package and substitutes placeholders in sequence

- **Severity / CWE:** Low / CWE-74
- **Status:** Confirmed (code path traced to the answered snippet; delivery to a reader other than the caller not
  verified, as in the finding before)
- **Fixed:** 2026-12-24, by the same change as SR-189 (package SRL-SNIPPET-1; R-API-030, Q-API-635). All placeholders of a
  template are replaced in one pass, so a value that spells one is not read again. The format's name rule still takes a pattern;
  a quoted command holds it as one word, and a snippet that is a string or a file refuses it.
- **Module:** Web UI and untrusted markup
- **Location:** `internal/api/v1/packages_api.go:1214` (`clientSetup`, `names.Normalize(pkg)`);
  `internal/formats/maven/format.go:133` and `:156` (`Normalize`, `hasPattern`); `internal/formats/cran/format.go:127`;
  the same rule in `internal/formats/{apk,go,rpm,helm}/format.go`; `internal/api/v1/setup_snippets.go:386`
  (`substitutePackage`); `internal/formats/maven/setup.go:166`
- **Description:** `clientSetup` treats the format's name rule as the validation of `package` "before it reaches a
  snippet". That rule is the one of the permission patterns (R-AUTHZ-005): for Maven, CRAN, apk, Go, rpm and Helm it
  returns `ok` for every string that holds one of `*?[]{},!\`, whatever else it holds. So `package` is in effect free
  text for these formats. Second, `substitutePackage` replaces `<package-head>` and `<package-leaf>` first, then
  `<package>`, then `<version>`, each over the whole text, so a placeholder's literal inside an already substituted and
  quoted value is replaced again. For `maven.install` (`mvn dependency:get -Dartifact=<package>:<version>`, shell) a
  package that holds the text `<version>` is single-quoted as a whole, and the quoted version is then written into the
  middle of that quoted word: its quotes close the outer ones and the version stands unquoted.
- **Trigger condition:** The client setup of a Maven repository with a `package` that holds a pattern character and the
  literal `<version>`, and a `version` with a shell metacharacter. Same caller and same limits as the finding before.
- **Impact:** As the finding before: a pasted install line that runs a command of the value's author. It also defeats
  the comment's assurance in `packages_api.go:1210-1212` for every non-shell snippet of these formats.
- **Fix recommendation:** Give the descriptor a strict name check for concrete names (`Names.Valid(name)`, no pattern
  pass-through) and use it here. Replace the sequential `ReplaceAll` calls by one `strings.NewReplacer` pass over the
  template with all placeholders (as `substituteFile` already does), so a substituted value is never scanned again.
- **Regression test:** `internal/api/v1`: `substitutePackage` over a shell template that writes `<version>` itself with
  package `g:a,<version>` and version `x y`; assert the output holds the version once and inside one shell word. And
  `clientSetup` for a Maven repository with `package=a,b` answers 422. Microseconds.
- **Dependencies:**
  [SR-189](#sr-189);
  R-AUTHZ-005, R-API-030

<a id="sr-191"></a>

### SR-191: Client setup writes the package and the version unescaped into snippets of build and script languages

- **Severity / CWE:** Low / CWE-94
- **Status:** Confirmed (traced to the answered snippet; delivery to a reader other than the caller not verified)
- **Fixed:** 2026-12-24, by the same change as SR-189 (package SRL-SNIPPET-1; R-API-030, Q-API-636). The rule of plain values
  holds for every language except shell, PowerShell, cmd and XML, which quote or escape; it is the default for a language added
  later. The builder found the real names it read in the formats' own registries plain, CRAN's whole list of 52,424 and 25,926
  Open VSX extension IDs among them.
- **Module:** Web UI and untrusted markup
- **Location:** `internal/api/v1/setup_snippets.go:559` (`quoterFor`, the default returns the value as it is);
  `internal/formats/setup.go:34` (the `Lang` comment: "substitutes into python and text as it is");
  `internal/formats/huggingface/setup.go:26-27` (`load_dataset("<package>", revision="<version>")`, python);
  `internal/formats/maven/setup.go:151`, `:167` (sbt, Gradle); `internal/formats/hex/setup.go:78-79` (mix.exs,
  rebar.config); `internal/formats/terraform/setup.go:85-99`; `internal/formats/ansible/setup.go:91`, `:102`;
  `internal/formats/nuget/setup.go:109-112`
- **Description:** For a template of `Lang` `text`, `python`, `yaml` or `ini` the API substitutes `package` and
  `version` without any escaping, into string literals of a programming or build language: a Python script the UI
  offers as a file to download, `build.gradle`, `build.sbt`, `mix.exs`, `rebar.config`, a Terraform block,
  `requirements.yml`, C# and Cake directives. `version` is never checked by the format; `package` is free text for
  Maven (finding before). A quote character in the value ends the literal and what follows is code of the build file.
  The comment at
  `huggingface/setup.go:34` relies on "the ID and the commit hold no quote", which holds for stored values, not for the
  request's.
- **Trigger condition:** The client setup of a Hugging Face, Maven, Hex, Terraform, Ansible or NuGet repository with a
  `version` (Maven: also a `package`) that holds the quote character of the snippet's language. Any reader can ask.
- **Impact:** A snippet that, pasted into a build file or run as the offered script, executes code of the value's
  author at the next build. Limited to one line: control characters are refused.
- **Fix recommendation:** Validate `version` per format. Add quoters for the string literals that exist (`python`,
  `groovy-sq`, `scala`, `elixir`, `hcl`, `yaml-dq`) or, simpler and enough before the first release, refuse for these
  languages every value outside `[A-Za-z0-9@/._+:~=-]`; declare the literal's kind on the template so the kit checks it.
- **Regression test:** `internal/api/v1`: for every install template whose `Lang` is not shell, powershell, cmd or xml,
  render with a version of `1"'\` and assert 422, or that the output re-parses (Python `ast`-free check: the quote
  count of the line is unchanged against the render with version `1`). Microseconds.
- **Dependencies:**
  [SR-189](#sr-189);
  [SR-190](#sr-190)

<a id="sr-192"></a>

### SR-192: The UI's `script-src 'self'` admits every stored file an uploader gave a script type

- **Severity / CWE:** Low / CWE-693
- **Status:** Confirmed (policy, stored media type and served headers read; no injection point that lets a page name
  such a file was found, so this is a missing second layer, not an exploit)
- **Fixed:** 2026-12-25, by the change "a file somebody uploaded can no longer count as one of Quader's own scripts or styles,
  and a file of the web interface or the documentation opened by itself runs nothing" (package SRL-CSP-1; R-UI-001, R-API-054,
  R-ARCH-039, R-BAS-117, Q-UI-3432). The pages of the interface, of `/docs` and of a Bastion admit a script or a stylesheet by
  the response's nonce alone. Unit tests hold it. Its builder walked 54 pages in three browsers: every script and stylesheet of
  Quader loaded, and a stored script a page was made to name was refused.
- **Module:** Web UI and untrusted markup
- **Location:** `internal/webui/csp.go:21-24` (`buildCSP`); `internal/api/rawfiles/handler.go:633-658` (`mediaType`,
  the deploy's `Content-Type` is stored); `internal/api/edge/content.go:90` (served as `Content-Type`);
  `internal/httpserver/content/content.go:89-103` (headers of a file); `internal/config/server.go:28`
  (`content_base_url`, read by `internal/downloadlinks/hosts.go:33` only)
- **Description:** Files of repositories are served from the origin of the UI (`/files/...`, `/api/v1/.../content/...`):
  the separate content origin `server.content_base_url` is a configuration key that no serving code reads. A deploy
  stores the media type its request names, so an uploader can store a file as `text/javascript` or `text/css`. The
  file's answer carries `nosniff`, `Content-Disposition: attachment`, `Content-Security-Policy: sandbox` and
  `Cross-Origin-Resource-Policy: same-origin`; none of these stops the UI's own document from loading it as a script
  or a stylesheet: `nosniff` passes a script type, the disposition and the answer's own policy do not apply to a
  subresource, and the request is same-origin. The document's policy allows it with `'self'`. The policy therefore
  does not separate Quader's code from uploaded bytes; Trusted Types covers DOM sinks, not a `script` element that the
  HTML parser reads (the Bastion writes rendered README HTML into the served document,
  `internal/bastion/gui/page/render.go:157`).
- **Trigger condition:** A holder of deploy on any repository of the installation stores a file with a script type. It
  matters only together with a way to make a page of the UI origin name that file (an HTML injection, a writer of
  `ui_assets`, a future sanitizer defect).
- **Impact:** A markup injection that the policy should reduce to harmless markup becomes script in the session of the
  reader, with the reader's rights.
- **Fix recommendation:** Name scripts and styles by a nonce or by hashes instead of `'self'` (the build already puts
  the nonce on its tags: `script-src 'nonce-%s' 'strict-dynamic'`), or serve repository content from a second origin and
  make `content_base_url` real. As a cheap third layer, answer a stored file whose request has `Sec-Fetch-Dest: script`,
  `style` or `worker` with 403.
- **Regression test:** `internal/webui`: the policy of a document holds no `'self'` in `script-src`. `internal/api/edge`
  (or the format kit's content case): a GET of a stored file with `Sec-Fetch-Dest: script` is refused. Milliseconds.
- **Dependencies:**
  [SR-193](#sr-193);
  H-543, R-UI-001, R-ARCH-007

<details>
<summary>The same flaw as module 1 (HTTP edge) reported it: "A stored file with a script media type satisfies `script-src 'self'` of the UI and the manual"</summary>

The duplicate check's note: Both report that a /files/ deploy stores a script media type (rawfiles/handler.go:633,
edge/content.go:90) which the UI's `script-src 'self'` then accepts as a subresource; the kept finding should take over that the
manual's policy (internal/manual/site.go:41) has the same 'self', the session-cookie content route, and the dependencies H-3 and
R-ARCH-029.

- **Severity / CWE:** Low / CWE-1021 (CWE-79, defence in depth)
- **Status:** Confirmed for the server side (the stored type is served as sent, the content headers were read);
  the browser's handling is reasoned from the specifications, no injection point in a same-origin page is known
- **Module:** HTTP edge
- **Location:** `internal/api/rawfiles/handler.go:633` (`mediaType`), `internal/api/edge/content.go:90`
  (`ServeItem`), `internal/httpserver/content/content.go` (`Wrap`, `enforce`), `internal/webui/csp.go`,
  `internal/manual/site.go:41`
- **Description:** A deploy through `/files/` stores any media type that parses, `text/javascript` and
  `text/css` included, and the file is served with that type from the UI's origin (`/files/...` and the
  content route `/api/v1/projects/.../content/...`, which the session cookie authenticates). The content
  headers (`nosniff`, CSP `sandbox; default-src 'none'`, `Content-Disposition: attachment`, CORP) protect a
  navigation to the file. None of them stops the file from being loaded as a subresource: `nosniff` admits a
  script with a JavaScript type, a response's own CSP does not apply to a subresource, and `attachment` is
  ignored for one. The UI's and the manual's CSP allow `script-src 'self'`, so any uploaded file is a script
  source the policy accepts. H-3 names the shared origin, but lists only stripped or ignored headers as the
  ways content becomes script.
- **Trigger condition:** A caller with the deploy action on one generic repository (or a public repository's
  file) plus a markup injection into a same-origin HTML document. The second half is not known to exist: the
  CSP then no longer contains it, which is its purpose.
- **Impact:** The CSP stops being a second line against script injection on the UI's origin: an injected
  `script` element with a same-origin source runs with the session of the viewer.
- **Fix recommendation:** Serve content routes with a type no browser executes when the fetch is a script or
  style load, or never serve active types from the UI's origin.
  ```go
  // edge.ServeItem, before the type is set
  switch r.Header.Get("Sec-Fetch-Dest") {
  case "script", "style", "worker", "sharedworker", "serviceworker":
      return errs.E(errs.Forbidden, errs.CodeForbidden, "Content is not served as a script or a style.")
  }
  ```
  Beside it, or instead: map JavaScript and CSS types of stored content to `text/plain` at serving time, or
  move content to its own origin (R-ARCH-029, `server.content_base_url` has no serving code yet).
- **Regression test:** `internal/api/edge` (or the format kit's content-header case): a stored item with the type
  `text/javascript`, requested with `Sec-Fetch-Dest: script`, is refused or answered with a type that is not a
  JavaScript type. Bytes, milliseconds.
- **Dependencies:** H-3, R-ARCH-007, R-ARCH-029

</details>

<a id="sr-193"></a>

### SR-193: A hashed file of the UI is served with the type of its extension and without a Content-Security-Policy

- **Severity / CWE:** Low / CWE-693
- **Status:** Confirmed (code read; a file of another party's choosing under a hashed name needs write access to the
  database, the documented H-543)
- **Fixed:** 2026-12-25, by the same change as SR-192 (package SRL-CSP-1; R-UI-001, Q-UI-3433). Every file below `/ui/` and
  `/docs/_/` carries a policy under which it runs and loads nothing when it is opened by itself, which ends H-2472. A unit test
  holds it. During a rolling upgrade a changed row of the shared asset store can still reach a page of the other release: what
  H-543 of [ui-asset-store.md](../../security/ui-asset-store.md) keeps.
- **Module:** Web UI and untrusted markup
- **Location:** `internal/webui/webui.go:379-390` (`serveFile`), `:441-466` (`contentType`, falls back to
  `mime.TypeByExtension`); `internal/webui/hashed.go:23` (`hashedName`, any extension of 1 to 8 characters);
  `internal/webui/shared.go:179` (`serveShared`)
- **Description:** Only documents (`serveIndex`) get the policy. Every other file under `/ui/<locale>/` is answered with
  the media type its extension names and `nosniff`, nothing else. The hashed pattern admits any extension, so a name
  such as `<x>-<8 characters>.html` or `.svg` that the shared store holds is served as an HTML or SVG document of the
  application origin with no policy at all. H-2472 writes this down for `/docs/_/`; for `/ui/` it is not written, and
  H-543 says of the same store that "the writer still needs a way to make a browser load it": for an `.html` or `.svg`
  name a plain link is that way.
- **Trigger condition:** A row in `ui_assets` under a hashed name with a document extension (a writer of the database,
  H-543), then any visitor who opens the address; no session of the writer's is needed.
- **Impact:** Script in the origin of the UI for whoever follows the link.
- **Fix recommendation:** In `serveFile` set `Content-Security-Policy: default-src 'none'; frame-ancestors 'none';
  sandbox` on every file (a script, a stylesheet and a font load as subresources regardless), and serve only the
  extensions the build writes (`js`, `mjs`, `css`, `woff2`, `json`, `map`, `svg`, `ico`, `png`, `webp`, `txt`); let
  `IsHashed` or the publisher refuse any other. The public documentation site already does the first
  (`internal/docsite/handler.go`).
- **Regression test:** `internal/webui`: a `Shared` fake that answers `x-ABCDEFGH.html`; assert 404, and for an
  allowed file assert the policy header. Milliseconds.
- **Dependencies:**
  [SR-192](#sr-192);
  H-543, H-2472

<a id="sr-194"></a>

### SR-194: The shared JSON reader accepts duplicate member names and matches members without regard to letter case

- **Severity / CWE:** Low / CWE-436
- **Status:** Suspicion (the reader's behaviour is verified; that a client and Quader then disagree on an identity that
  an access decision or a name claim rests on was not traced in any format; npm's publish has a scan of its own)
- **Fixed:** 2026-12-24, with SR-022, by the change "one uploaded conda package can no longer break a channel's index, and a
  virtual channel takes each package only from the member it belongs to" (package SRF-CONDA-1; R-ARCH-028, Q-ARCH-1593), for the
  callers it matters to: `untrusted.CompactJSON` refuses a repeated name at every level for a value Quader writes into a
  document of its own, as `untrusted.JSONObject` reads exact names where Quader decides (Q-ARCH-1587, SRF-VSX-1).
  `UnmarshalJSON` stays as it was for callers that only show what they read, and its comment says so.
- **Module:** Web UI and untrusted markup
- **Location:** `internal/formats/untrusted/json.go:17-47` (`CheckJSON`), `:61-73` (`UnmarshalJSON`); one of 61 callers
  as an example: `internal/formats/vsx/vsix/vsix.go:140-159` (`readPackage`: `publisher`, `name`, `version`)
- **Description:** The package's contract says that "a structure that two readers could resolve differently" is
  refused. `CheckJSON` bounds depth and count only, and `UnmarshalJSON` uses `encoding/json`, which takes the last of
  two equal member names and matches a struct field to a member name in any letter case. A document that holds
  `publisher` and a second member spelled in another case gives Quader the last one and gives a JavaScript reader the
  exactly spelled one. Whether that matters is each caller's question; the helper leaves it open for all of them.
- **Trigger condition:** A publisher (or an upstream behind a remote) who writes a metadata document that a format reads
  with `untrusted.UnmarshalJSON` into a struct, where the client reads the same document itself.
- **Impact:** Quader may record, authorize or display another publisher, name or version than the client acts on. Not
  verified for any format.
- **Fix recommendation:** Add the duplicate and case-fold check to `CheckJSON` (one pass with a stack of name sets,
  folded with `strings.ToLower`; bounded by `JSONMembers`), refused as 422, with an opt-out for a caller that reads a
  map on purpose. `encoding/json/v2` semantics (case-sensitive, duplicate names refused) do the same once available.
- **Regression test:** `internal/formats/untrusted`: `UnmarshalJSON` of `{"name":"a","Name":"b"}` and of
  `{"name":"a","name":"b"}` into `struct{ Name string }` is `Refused`. Bytes, microseconds.
- **Dependencies:** none

<a id="sr-195"></a>

### SR-195: README text and names reach the page with bidirectional controls, and the UI isolates none

- **Severity / CWE:** Low / CWE-451 (misrepresentation of information in the user interface)
- **Status:** Confirmed for the missing second line (grep over the whole UI and the renderer); the paths by
  which a name with such a character is stored are module 19's findings and were not traced again.
- **Fixed:** 2026-12-25, by the change "a command or code sample in a README reads in the order it is copied, and a sanitized
  page over 1 MiB is shown as its source" (package SRL-READMEBIDI-1; R-UI-008, Q-UI-3430): code and preformatted text of a
  rendered document lose their direction marks, prose keeps them. A unit test holds it. Names are checked where they enter, as
  before, and the screens isolate none, by the package's decision. The request's half was closed on 2026-12-24, by the same
  change as SR-189 (package SRL-SNIPPET-1; R-API-030, Q-API-638): a value of a client setup's request that holds a direction
  mark is refused with `422`.
- **Module:** Web UI and untrusted markup
- **Location:** `internal/packages/readme/render.go` (no call of `internal/bidi`; the vulnerability texts
  are filtered, `docs/security/vulnerability-scanning.md:307`), `web/src/app/shared/package-readme.ts`
  (the one `[innerHTML]` sink), `web/src/styles` and `web/src/app` (no `unicode-bidi`, no `bdi` element, no
  handling of U+202A to U+202E or U+2066 to U+2069 anywhere), `internal/api/v1/packages_api.go:1097`
  (`setupValues` refuses only `r < 0x20` and `0x7f`).
- **Description:** Quader's rule against a name "whose display order differs from its bytes"
  (`docs/security/repository-model.md:334`) is enforced on the server only, where a path, an npm name or a
  display name is checked. Three places lack it. (1) A rendered README, of an upload or of an upstream,
  keeps every bidirectional control, also inside a code block: goldmark, the allowlist and the finisher pass
  them, so an install command in a README can read differently from the bytes a user selects and pastes.
  (2) The UI interpolates names (versions, tags, file names, package names) as plain text without
  `unicode-bidi: isolate` or a visible mark, so wherever the server check is missed the page shows the
  reordered text. (3) The client-setup values `package`, `version`, `scope` take the controls into a snippet
  that is offered for copying.
- **Trigger condition:** (1) A holder of `deploy`, or an upstream, supplies a README with an override
  character in a code block. (2) A name stored around the server's check, as module 19 found for a Hugging
  Face tag, a commit's file path and a path a format builds. (3) A link to the setup page of a format whose
  page takes a package from the address; round 1's setup findings cover how such a link is delivered.
- **Impact:** A reader is shown another command or file name than the bytes hold (the "Trojan Source" class).
  No script runs and no right is gained; the harm needs a user who copies or trusts the shown text.
- **Fix recommendation:** In the renderer, replace the controls of `internal/bidi` inside `pre` and `code`
  by a visible mark, as the vulnerability texts already drop them. In the UI, give the elements that show a
  name chosen by another party `unicode-bidi: isolate` (one shared class or directive) and add a render
  check beside `hash-primary`. Refuse `bidi.Contains` in `setupValues`.
- **Regression test:** `internal/packages/readme`: a unit test that renders a fenced block holding U+202E and
  asserts the output holds no such rune. `internal/api/v1`: `setupValues` refuses a version with U+202E.
  Both bytes, milliseconds.
- **Dependencies:** Module 19's "The bidirectional-control check leaves other invisible and line-breaking
  characters in names", "A local Hugging Face model takes a tag name from the request body unchecked and
  any number of names", "File paths of a local Hugging Face commit come from the request body and skip the
  path rules" and "The item store applies no path rule to a path a format builds" supply the names of (2).

<a id="sr-303"></a>

### SR-303: Sanitized upstream HTML has no bound on its size after the image rule ran

- **Severity / CWE:** Info / CWE-770
- **Status:** Confirmed (code read; the growth factor is estimated from the strings the finisher writes, not measured)
- **Fixed:** 2026-12-25, by the same change as SR-195 (a rider of the package SRL-READMEBIDI-1; R-UI-008, Q-UI-3431): a
  sanitized result over 1 MiB is answered, and cached, as its escaped source. A unit test holds it.
- **Module:** Web UI and untrusted markup
- **Location:** `internal/packages/readme/render.go:220-228` (`SanitizeHTML`), `:234-246` (`SanitizeHTMLLinked`),
  `:251-259` (`RenderHTML`), `:508-518` (`image`, an image becomes a link with a label)
- **Description:** A Markdown rendering is held to `MaxHTMLBytes` (1 MiB) by `passes`. The three HTML entries bound the
  input only. The finisher turns every image of an origin that is not listed into
  `<a href rel><span class="external-image">External image</span></a>`, about five times the bytes of a short `img`
  element, so an input at the bound gives several MiB, which is kept in `readme_renderings` (32 MiB) and sent.
- **Trigger condition:** An upstream Galaxy's `readme_html` or documentation HTML, or a publisher's HTML README, made of
  short image elements.
- **Impact:** Answers several times the documented largest document; a handful of such texts turn over the rendering
  cache.
- **Fix recommendation:** After `finish`, if `len(out) > MaxHTMLBytes` return `plain(cutRunes(src, ...))` with
  `Truncated`, as `passes` does.
- **Regression test:** `internal/packages/readme`: `RenderHTML` of 40,000 `<img src=http://a.b>` (0.8 MiB) answers at
  most `MaxHTMLBytes`. One case, tens of milliseconds.
- **Dependencies:** H-539

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-298 (`docs/security/untrusted-markup.md`) | a rendering over its time limit runs to its end in its slot | Low | `internal/packages/readme/work.go:92` |
| H-539 (`docs/spec/architecture.md`) | the rendering cache grows outside the memory charges | Low | `internal/packages/readme/work.go:82` |
| H-543 (`docs/security/ui-asset-store.md`) | a writer of the database makes every UI replica serve a file of its choosing; met again, see the finding on hashed files for what the text understates | Medium | `internal/webui/shared.go:179` |
| H-544 (`docs/security/ui-asset-store.md`) | `/ui/` has no request limit, a held name costs an object read | Low | `internal/webui/shared.go:80` |
| H-545 (`docs/security/ui-asset-store.md`) | the files of a release stay servable for a week | Low | `internal/webui/shared/keeper.go` |
| H-2472 (`docs/security/documentation.md`) | files below `/docs/_/` carry no policy; the same holds below `/ui/` | Low | `internal/webui/webui.go:379` |
| H-297 (`docs/security/tokens-and-credentials.md`) | a token on the setup page is readable by what runs in the page | Low | `web/src/app/features/setup/client-setup.ts` |
| H-559 | An uploaded avatar's picture is not inspected for what it shows | Low | `docs/security/user-avatars.md:137` |
| H-560 | The avatar image is decoded inside the API process | Low | `docs/security/user-avatars.md:149` |
| H-561 | A removed or replaced avatar outlives its removal in the bucket and in browsers | Low | `docs/security/user-avatars.md:176` |
| H-562 | A user who alternates avatars makes an administrator's conditional edit fail | Info | `docs/security/user-avatars.md:163` |
| H-640, H-641 (H-641 closed by GAP-37 on 2026-12-26) | The avatar decode's deadline is wall time and is looked at only when the decoder reads | Low | `docs/security/user-avatars.md:188`, `:207` |
| H-3904 | A text a tool read can make the assistant prepare a form the user saves without reading it | Low | `docs/security/agent.md:269`, met in `web/src/app/core/agent-view.ts` |
| H-3905 | A link in an assistant's answer can carry data out on the user's click | Low | `docs/security/agent.md:282` |
| H-3906 | The assistant's history stays in local storage after a session ended without sign-out until Quader is next loaded | Low | `docs/security/agent.md:290`, met in `web/src/app/core/session-store.ts:308-322` |
| H-3956 | A name on the view that another person chose reaches the model with the user's question | Low | `docs/security/agent.md:347` |
| Q-NUGET-89 (decision, not a gap) | The NuGet reader refuses a second end record and holds entries to the checked data offset; the shared reader does not (finding 1) | see finding | `docs/spec/formats/nuget.md:6134` |

## Checked and found sound

| Defence | Where |
|---|---|
| One `[innerHTML]` in the whole UI, bound through Angular's sanitizer; no `bypassSecurityTrust*`, no `outerHTML`, `insertAdjacentHTML`, `document.write`, `eval`, `new Function`, `srcdoc` or iframe | `web/src/app/views/packages/package-readme.ts:76` |
| Every Markdown and HTML text of another party goes goldmark, then bluemonday allowlist, then the finisher; no caller of goldmark with foreign text skips the sanitizer (the manual renders the binary's own pages) | `internal/packages/readme/render.go:325`, `internal/manual/render.go` |
| Allowlist: no `style`, `class` only `language-*` on `code`, `id` and `name` only with the prefix `user-content-` (no clobbering), `script`, `style`, `svg`, `math`, `iframe`, `form`, `template` dropped with content | `internal/packages/readme/render.go:362-382` |
| Link targets: only `#`, http, https with a host, mailto; `rel` set, `target` removed; relative targets removed unless a caller's rule keeps them, and the one rule in use is a closed regular expression | `internal/packages/readme/render.go:445-482`, `internal/formats/ansible/docgen/markup.go:148-163` |
| Images: only exact https origins of the operator's list stay; own origins refused at start; userinfo, backslash and control characters in a source fail `url.Parse` and the image is removed; `srcset` removed | `internal/packages/readme/render.go:490-520`, `:124-148` |
| The finisher writes elements and text nodes only and serializes with `x/net/html`; nothing is concatenated after sanitizing | `internal/packages/readme/render.go:385-403` |
| A model card's relative image resolves through a map of stored files of the same commit to the content route, never to an upstream | `internal/api/v1/packages_api.go:1032` |
| Client pass after the bind: link and image schemes checked again, documentation links held to a closed grammar and turned into router URLs | `web/src/app/views/packages/package-readme.ts:96-143`, `docs-model.ts:38-52` |
| Assistant output is parsed into blocks and bound as text; raw HTML stays characters, images become text, foreign links are http or https without userinfo and show their address | `web/src/app/features/agent/agent-markdown.ts` |
| Document policy: no `unsafe-inline`, no `unsafe-eval`, nonce for styles only, `object-src 'none'`, `base-uri 'self'`, `form-action 'self'`, `frame-ancestors 'none'`, Trusted Types with Angular's two policies, no wildcard image origin | `internal/webui/csp.go:11-43` |
| The nonce is `crypto/rand.Text()` (130 random bits) per response and is put in before the slots are filled; the theme slot takes `[a-z]{1,16}` only; the build meta is escaped | `internal/webui/webui.go:392-431`, `build.go:49` |
| Locale redirect keeps the path under `/ui/<locale>/`; no open redirect from path or query | `internal/webui/webui.go:255-298` |
| Stored content: `nosniff`, `sandbox; default-src 'none'`, attachment with an RFC 8187 name, same-origin resource policy for a session; applied again at the status line | `internal/httpserver/content/content.go:89-103` |
| Embedded icon and licence: PNG or JPEG by magic bytes, UTF-8 text, sandbox policy; SVG refused | `internal/api/v1/package_embedded_api.go:38-55`, `:98-104` |
| Return target after sign-in: server-relative path only, no `//`, no backslash, no control character | `web/src/app/core/browser-navigation.ts:25-33` |
| The CLI login page follows only an http loopback address with the path `/login` | `web/src/app/features/cli-login/cli-login.ts:84-92` |
| CSRF header is added by Angular's XSRF support, which leaves out absolute and cross-origin URLs; all API calls are relative; cookie `__Host-` | `web/src/app/app.config.ts:45`, `web/src/app/api/csrf.ts` |
| No `postMessage` to or from windows; one `BroadcastChannel` (same origin) carries the word `signed-out` only | `web/src/app/core/session-store.ts:91-99` |
| Browser storage holds preferences, drafts of forms without secrets and the assistant's conversation, removed at sign-out; no token in storage or URL found | `web/src/app/core/storage.ts`, `shared/drafts.ts`, `core/session-store.ts:308` |
| No runtime third-party resource: fonts and icons are in the build, `connect-src 'self'` | `web/angular.json`, `web/src/index.html` |
| External links from package metadata pass `safeHttpUrl` (http, https) before they are bound; `window.open` only for a constant | `web/src/app/features/packages/package-links.ts:9`, `features/search/search-field.ts:586` |
| A file's path in a snippet is percent-encoded to unreserved characters; the saved name is one quoted argument; one replacer pass | `internal/api/v1/setup_snippets.go:436-490` |
| Snippet addresses come from the configured base URL, never from the request's `Host`; token shapes refused in input and output | `internal/api/v1/packages_api.go:1342-1349`, `setup_snippets.go:628-633` |
| Status badge SVG: fixed words, every text escaped for element and attribute | `internal/statusbadge/render.go:91-123`, `:199` |
| Zip: central directory scanned and bounded before `archive/zip`, names compared with local headers, duplicates, links, encryption and other methods refused, declared sizes and ratio checked before inflating | `internal/formats/untrusted/zip.go:120-260`, `:380-470` |
| XML: every directive refused (no DTD, no entity), depth bound, encodings other than UTF-8 refused | `internal/formats/untrusted/xml.go:23-58` |
| Byte bounds fail loudly instead of truncating | `internal/formats/untrusted/bounded.go:23-50` |
| Bastion's server-rendered page: `html/template` for head and body; JSON-LD through `json.Encoder` with HTML escaping; every member plain text except the README; links built with `url.PathEscape`; path segments refuse empty, `.`, `..`, undecodable, `/` and NUL | `internal/bastion/gui/page/render.go`, `internal/bastion/gui/page/address.go` |
| The only raw HTML of the Bastion page is the legal text or a README rendered by the main installation's sanitizer; a docs entry only for an entry the tree holds | `internal/bastion/gui/seo.go:460`, `:566`, `internal/bastion/legal/legal.go` |
| Catalogue rewrite after sanitizing: origins and `/api/v1/` prefixes replaced by plain strings; the image rule matches only inside a `src` attribute value, which cannot hold a quote | `internal/bastionmain/catalogue/prepare.go` |
| Bastion refusal pages: constant CSS, nonce from `rand.Text()`, closed locale set, CSP `default-src 'none'` with `script-src 'self'` and a nonce for the style; data answers `default-src 'none'; frame-ancestors 'none'` | `internal/bastion/gui/page/refusal.go`, `internal/bastion/gui/refusal.go`, `internal/bastion/gui/gui.go:70` |
| Bastion's browser code: no HTML sink, GET-only JSON below `/ui/data/v1/`, every path segment through `seg()`, the scheme script reads one closed value | `web/src/bastion/**` |
| Client-side path traversal: `seg()` percent-encodes and throws for `.` and `..` | `web/src/app/api/query.ts` |
| Avatar: media type checked before the read, body bound, owner must be a user or break-glass account, served as `image/png` with `nosniff`, `default-src 'none'; sandbox` and CORP same-origin; only a digest a user row names is served, bytes verified by size and SHA-256; EXIF walk bounds-checked | `internal/api/v1/avatar_api.go`, `internal/avatar/store.go`, `internal/avatar/orient.go` |
| Banner: text and `https` links without userinfo only, bound as text and `[href]` | `web/src/app/shared/banner.ts`, `web/src/app/shared/banner-text.ts` |
| Legal text: one renderer and policy, cache keyed by digest and policy, shown through the README view | `internal/legaltext/legaltext.go`, `internal/app/wire_markup.go`, `web/src/app/shared/legal-text.ts` |
| Lead SEC-027, browser side: the token is filled into a snippet only on the client-setup page, whose request carries a closed client, credentials, a registered Bastion, a listed address and a root of a fixed grammar, never a package, version, scope or path | `web/src/app/features/setup/client-setup.ts:441`, `internal/api/v1/packages_api.go:1416-1454` |
| Guides: `text/template` over data without a credential, `missingkey=error`, output through the sanitizer, token-shape check on source and HTML, client and class from closed lists; the view's post-processing uses text nodes and `createElement` | `internal/api/v1/guide_api.go:160-368`, `internal/formats/guide.go`, `web/src/app/features/guides/guide-view.ts` |
| Snippet data of other parties: Go prefixes through the `shell` function; an Ansible role's display name held to `[A-Za-z0-9._-]{1,64}`; facts from repository settings and index units; the public key and the preset switch read from the server's own state | `internal/formats/go/setup.go:60`, `internal/formats/ansible/remote_target.go:184`, `internal/api/v1/setup_facts.go`, `setup_public_key.go`, `setup_upstream.go` |
| Every HTML member of the API passes the one renderer: upstream READMEs, Terraform provider docs, vulnerability details, Ansible docs, legal text; the Terraform licence link kept only as `https` with a host, at most 2048 bytes | `internal/api/v1/upstream_readme_api.go:97-109`, `terraform_docs.go:180`, `vulnerabilities_api.go:520-524`, `ansible_docs.go:519`, `legal_api.go:37`, `internal/formats/terraform/providerdocs/fetch.go:204` |
| README shape estimate: one linear pass with guarded indexes before goldmark; a source above the bound answers escaped text | `internal/packages/readme/shape.go` |
| UI: one HTML sink; foreign `href` values through a guard or Angular's sanitizer; Blob downloads as `text/csv` or `text/plain` with revoked object URLs; `location` changes only to own paths or server-supplied sign-in and sign-out addresses; upload tokens sent to same-origin paths only; storage touched in one file; no service worker, no cookie access, no window message listener | `web/src/app/**` (grep over all, about 45 files read), `web/src/app/core/storage.ts`, `web/src/app/api/huggingface-api.ts` |
| Assistant in the browser: navigation only to routes of the generated registry, parameters percent-encoded; a fill goes through the form's own model, never submits, and refuses secret members; at most 8 action rounds; the history under the user's key is removed at sign-out and at the next load without a session | `web/src/app/core/agent-view.ts`, `agent-fill.ts`, `agent-chat.ts`, `agent-registry.ts`, `session-store.ts:308-322` |
| Tar reader: entry count, name length and total, duplicates by cleaned path, hard links, devices and sparse entries refused, symlinks only when contained, inflated cap, ratio per entry and stream, padding and trailing data checked | `internal/formats/untrusted/tar.go`, `tar_codec.go` |
| xz block reader: dictionary bound before the decoder, integers of at most 9 bytes, index, footer and checks verified; the windowed Zstandard reader bounds the window | `internal/formats/untrusted/xzblocks.go`, `internal/formats/untrusted/zstd.go` (`NewZstdReaderWindow`) |
| MessagePack: every declared length held to the remaining bytes, depth and value bounds, one value only | `internal/formats/untrusted/msgpack.go` |
| OpenPGP packet walk: 256 KiB input, 1024 packets, every length checked against the rest | `internal/formats/untrusted/openpgp.go` |
| Zip entry reads: cut at the declared size, ratio and stream bound checked before inflating, zip64 fields bounds-checked | `internal/formats/untrusted/zip.go:186-400`, `:500-590` |
| Shared UI asset store: only a hashed name the list holds is looked up, size and digest length checked, bytes verified by length and SHA-256 in memory; writes only from start-up and the hourly renewal | `internal/webui/shared/shared.go`, `internal/webui/shared/names.go`, `internal/webui/hashed.go` |
| Locale negotiation without a panic on any header; sign-in page through `html/template` with `default-src 'none'`, `form-action 'none'`, `no-store` | `internal/webui/locale.go`, `internal/api/login/page.go` |
| Docs-site scripts: `createElement` and `textContent` only, same-origin requests | `web/src/docs/*.ts` |
| Build: production with hashed output, no source maps, fonts and critical CSS not inlined; exact version pins and no install scripts of the project's own | `web/angular.json`, `web/package.json` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| Version and name grammars of the formats other than Maven, Hex, pub and CRAN, as far as they decide what reaches a setup snippet | Decides through which formats round 1's three setup findings can be delivered; 25 formats, time |
| Whether each caller of `untrusted.NewZip` has charged the memory guard for more than the archive's size; the resident memory of finding 1 | Needs a run; static review only |
| Which third-party zip readers pick the first end record that ends at the file's end | Needs the clients' sources; decides the client side of finding 1 |
| `web/package-lock.json` (resolved hosts, integrity), `web/scripts/*.mjs`, `web/proxy.conf.mjs`, `web/eslint.config.js` | Build chain, no request input; time |
| The component files of `web/src/app` one by one (about 900; all grepped for sinks, links, storage and navigation, about 45 read) | A logic flaw of one view that no grep shows stays possible |
| `web/src/app/shared/agent-fill-map.ts`, `web/src/app/core/agent-registry.generated.ts` | Generated or declarative tables; the code that reads them was read |
| Guide Markdown templates of each format (`internal/formats/*/guide*.go`) and `internal/formats/setup.go` beyond `SetupData` and `SetupFuncs` | Trusted templates; only the data they receive was traced |
| `internal/packages/readme/work.go`, `internal/manual/*`, `internal/docssearch/chunk.go`, `internal/docserver` | Trusted input (the release's own manual) or scheduling of the renderer |
| `internal/bastion/gui/{gui.go,data.go,crawl.go,crawl_docs.go,rebase.go,badges.go}`, `internal/bastion/gui/page/texts.go` beyond the CSP constants and the page's fill | The Bastion's module; only its markup path belongs here |
| `internal/webui/shared/keeper.go` | Start-up and timer code, no request input |

## Notes

**Round 1.**

- The Content-Security-Policy of UI documents in full (`internal/webui/csp.go:21`): `default-src 'self'; script-src
  'self'; style-src 'self' 'nonce-<n>'; img-src 'self' data: <listed https origins>; font-src 'self'; connect-src
  'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; require-trusted-types-for
  'script'; trusted-types angular angular#bundler`. Documents also get `X-Content-Type-Options: nosniff`,
  `Referrer-Policy: same-origin`, `Cross-Origin-Opener-Policy: same-origin`. No `frame-src` or `worker-src`: both fall
  back to `'self'`. The Bastion's is stricter (`default-src 'none'`, `form-action 'none'`), the manual's has
  `trusted-types 'none'`.
- `server.content_base_url` exists in the configuration and its validation, and no handler serves content by it: one
  origin holds the UI, the API and every stored file.
- `internal/formats/untrusted` is the archive and document reader package of the formats, not markup; it was read in
  part (zip opening, JSON, XML, limits) and belongs in depth to the format host's review.
- The UI images removed in `afterRenderEffect` are removed after the browser started to load them; this is harmless
  only because the server already removed them. A change that lets the server pass an image must not rely on the
  client's pass.
- The assistant's in-app links carry a label the model chose (`agent-markdown.ts:68`), while foreign links show their
  address. A text the assistant read can so label a link to any screen of the installation, with query parameters. The
  screens read open by GET and act on a further click only; it was not checked for every route.

**Round 2.**

- `internal/formats/untrusted/xz.go` (`NewXZReaderMax`) and `zstd.go` (`NewZstdReaderMax`) were read and the
  allocation by the declared dictionary or window was confirmed in the libraries; module 8 holds both
  ("xz streams of uploads and upstream answers are decoded with the dictionary their header declares",
  "Zstandard streams of upstream metadata are decoded with the window their frame declares"). Not repeated.
- `internal/api/v1/setup_verify.go:111-119` writes the package into a `cosign` line without quoting; module
  5's round 1 holds that finding. It belongs with [SR-189](#sr-189) and should be fixed in the same change.
- Lead SEC-027 stays Info: the server still accepts the literal `{{token}}` in `version`, but no page of the
  browser fills a token into a snippet whose values a request chose (row above).
- The MessagePack reader does not refuse a map with one key twice; like the JSON reader of round 1
  ([SR-194](#sr-194)) the question is the caller's and was not traced per caller.
- An Ansible role's display name may begin with `-` and does not pass `setupValues`' rule against a leading
  dash; the grammar leaves no shell character, so no finding.
- The assistant's view sent with each turn holds the route with all query parameters and the open form's
  values without its secret members; a route with a one-time value in its query would reach the model
  endpoint. No such route was found among those read (`/cli-login/{publicId}` carries a public identifier and
  the approval needs the user's click).
- The README shape estimate covers three measured quadratic shapes of goldmark v1.8.7; whether a fourth
  exists cannot be shown by reading. H-298 (round 1) covers a rendering that runs over its limit.
