# Security review · sweep 10: A caller's, a publisher's or an upstream's value is written into a served URL, document, command or report without the escaping of that output's language

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

Quader generates text other people or clients consume: install and verify snippets (shell, Gradle, sbt, mix.exs, Terraform,
Python, YAML), CI pipeline snippets, a curl test command, package index documents and the URLs in them, multipart headers, CSV
reports, CLI reports, rendered README HTML. The mistake: a value from a query parameter, a stored name or version, a mapping
literal, an administrator's setting or an upstream document is placed by `%s` or string concatenation, or quoted for a context
the template does not have (a bare shell word placed inside the template's own quotes; `quoterFor` returns the value unchanged
for every language but shell; placeholders substituted in sequence over already substituted text). The value itself was only
held to a weak rule: the permission-pattern `Normalize` that accepts anything containing `*?[]{},!\`, 'no control character', or
no rule at all for `version`. For URLs and index files the value (an upstream version key, an `original_platform`, a dependency
name) is not held to the format's grammar before it shapes a path, a query or an index line. The correct sibling validates
against the format's real grammar and escapes for the sink: `%q` for the mapping name and base URL in the CI snippet,
query-escaping of the GitHub audience, `csvSafe` in the audit, vulnerability and usage exports, `strconv.Quote` in the journal
replay report, the npm tarball route's `VersionOfFile`, the mirror plan that drops non-SemVer keys, `internal/bidi` on request
paths.

First seen in: [SR-080](module-04-management-api-a-to-m.md#sr-080), [SR-090](module-05-management-api-n-to-z.md#sr-090),
[SR-108](module-07-language-formats.md#sr-108), [SR-160](module-13-backup-import-configuration-logging-cli.md#sr-160),
[SR-175](module-15-ci-federation-assistant-docs-search.md#sr-175), [SR-189](module-17-web-ui-and-untrusted-markup.md#sr-189),
[SR-190](module-17-web-ui-and-untrusted-markup.md#sr-190), [SR-191](module-17-web-ui-and-untrusted-markup.md#sr-191),
[SR-195](module-17-web-ui-and-untrusted-markup.md#sr-195), [SR-201](module-18-formats-added-later.md#sr-201),
[SR-263](module-02-authentication.md#sr-263), [SR-269](module-05-management-api-n-to-z.md#sr-269),
[SR-278](module-10-stored-content-and-file-serving.md#sr-278),
[SR-291](module-13-backup-import-configuration-logging-cli.md#sr-291).

What the reviewer says it read: About 75 sibling places listed (snippet data fields, other generators, index and URL writers per
format, header builders, CLI reports, UI command builders), about 65 of them read (21 of the 26 template files only by their
template actions and address lines); the rest stand under "Not covered", and nothing was run, so client-side parsing of the
crafted values is unverified.

## Findings

3 Low · 2 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-242](#sr-242) | Low | Confirmed | The client setup holds `scope` to no grammar and writes it unquoted into .npmrc, .yarnrc.yml and APT sources |
| [SR-243](#sr-243) | Low | Confirmed | NuGet v2 entries join a dependency group's targetFramework, unchecked, into the `Dependencies` property |
| [SR-244](#sr-244) | Low | Confirmed | backup verify, the offline storage tool and the import's progress print foreign names to the terminal |
| [SR-318](#sr-318) | Info | Suspicion | The UI's "same request with curl" puts the project of the page's address into a single-quoted word unescaped |
| [SR-319](#sr-319) | Info | Suspicion | Setup templates and the CI snippet write the configured base URL into shell text without a quoting function |

<a id="sr-242"></a>

### SR-242: The client setup holds `scope` to no grammar and writes it unquoted into .npmrc, .yarnrc.yml and APT sources

- **Severity / CWE:** Low / CWE-74 (CWE-116, CWE-20)
- **Status:** Confirmed for the API (traced from the query parameter to the rendered snippet). Not verified: how
  npm, pnpm, Yarn and APT read each crafted line (reasoned from the file formats, nothing was run); a path through
  the web client that takes `scope` from a link was not found (`web/src/app/features/setup/client-setup.ts` passes
  none).
- **Fixed:** 2026-12-24, by the change "a command or build file line shown for a package holds its name and version as plain
  values, or the request is refused" (package SRL-SNIPPET-1; R-API-030, Q-API-637). `scope` takes letters, digits and `. _ ~ +
  -` after one optional `@`; any other is `422` naming it. The `+` is there for a Debian suite, which the APT templates write
  from the same value.
- **Module:** Sweep: A caller's, a publisher's or an upstream's value is written into a served URL, document,
  command or report without the escaping of that output's language
- **Location:** `internal/api/v1/packages_api.go:1089-1091` (`setupValues`), `:1184-1190` (`clientSetup`, the only
  rule of `scope`), `:1204-1208`; `internal/api/v1/setup_snippets.go:171-177` (`renderSnippets`, `d.Variant = scope`);
  `internal/formats/npm/setup.go:23` (`@{{.Variant}}:registry=`), `:32-35` (`npmScopes:` key);
  `internal/formats/deb/setup_local.go:21` (`tplSuite`), `:42`, `:50`; `internal/formats/deb/setup_remote.go:20`
- **Description:** `scope` is checked for 256 bytes, control characters and a token shape, then one leading `@` is
  cut and the rest must be non-empty and hold no `/` and no `@`. Nothing else: a colon, `=`, `?`, `#`, a space, a
  quote, braces and `$` pass. The value becomes `SetupData.Variant` of every configure template that reads it, and
  the templates write it with no quoting function: as the key of an ini line (`@<scope>:registry=<url>`), as a YAML
  mapping key (`  <scope>:` below `npmScopes:`), and, because the Debian format reads the same field as its suite,
  as `Suites: <scope>` and as a word of the one-line `deb [...] <url> <scope> main`. The error text calls the value
  "an npm scope", but neither npm's scope rule (`internal/formats/npm/name`) nor Debian's suite rule
  (`rows.ValidSuite`) sees it. In the ini line everything after the first `=` is the value, so a scope that holds
  `:registry=` and a URL text puts its own text in front of Quader's address as the registry of that scope. In the
  YAML file a scope with `: ` or ` #` changes the mapping. In the APT forms the value can add words (suites,
  components), not lines. The sibling values of the same answer are held to a grammar: `root` to rpm's folder rule
  (`SetupRoot`), `path` to `repository.CleanPath` plus percent-encoding, the token variable to
  `[A-Za-z_][A-Za-z0-9_]*`.
- **Trigger condition:** `GET /api/v1/projects/{p}/repositories/{r}/client-setup?client=npm` (or `pnpm`, `yarn`,
  `yarn-classic`, `apt`) with a crafted `scope`, by any reader of the repository. The answer goes to the caller;
  harm needs a second person who copies a snippet whose scope someone else chose (another client of the API, a
  future page that takes the scope from a link).
- **Impact:** A configuration file offered for copying that binds a scope's packages to an address its author
  chose (npm, pnpm, Yarn 1), or a broken or altered `.yarnrc.yml` or APT source. No server-side effect. The token
  line stays keyed to Quader's own host.
- **Fix recommendation:** Let the format validate the variant: a `ValidVariant(string) bool` on the descriptor (npm:
  the scope rule of new names; deb: `ValidSuite`), called in `clientSetup` in place of the `/@` test, and 422
  otherwise. Quote the YAML key (`"{{.Variant}}"` through a YAML quoter such as helm's `appendQuoted`).
- **Regression test:** `internal/api/v1`, handler test over the fake reader: `scope` with a colon, an `=` or a
  space answers 422 for an npm and for a deb repository; a kit check that renders every template that reads
  `.Variant` with a value of `a: b #` and asserts the line count and the key of the first line are unchanged.
  Bytes, microseconds.
- **Dependencies:**
  [SR-190](module-17-web-ui-and-untrusted-markup.md#sr-190);
  [SR-191](module-17-web-ui-and-untrusted-markup.md#sr-191);
  [SR-269](module-05-management-api-n-to-z.md#sr-269); R-API-030, Q-API-235, R-DEB-029

<a id="sr-243"></a>

### SR-243: NuGet v2 entries join a dependency group's targetFramework, unchecked, into the `Dependencies` property

- **Severity / CWE:** Low / CWE-74 (CWE-20)
- **Status:** Confirmed for the path from an uploaded `.nuspec` to the bytes of the v2 entry. Not verified: how each
  v2 client (NuGet's v2 reader, PowerShellGet, PSResourceGet, Chocolatey) splits the property (from memory: at `|`,
  then at `:`); whether a copy from a remote into a local repository reads the package again was not traced.
- **Fixed:** 2026-12-25, by the change "a NuGet package whose dependency group names a framework with a separator in it is
  refused at the push" (package SRL-NUGETDEPS-1; R-NUGET-005, R-NUGET-041, Q-NUGET-930). A copy into a local repository is held
  to the same rule. Unit tests and a case of the integration area `nuget` hold it.
- **Module:** Sweep: A caller's, a publisher's or an upstream's value is written into a served URL, document,
  command or report without the escaping of that output's language
- **Location:** `internal/formats/nuget/odata/write.go:125-145` (`Dependencies`), `:112` (`EntryOf`);
  `internal/formats/nuget/nuspec/nuspec.go:505` (`targetFramework` read verbatim), `:245-252` (`attr`);
  `internal/formats/nuget/publish.go:77-89` (`readLocal`: the dependency's ID and range are checked, the group's
  framework is not), `:178-183`; `internal/formats/nuget/remote/catalog.go:149-174` (a remote's groups: ID only
  non-empty, range and framework verbatim); `internal/formats/nuget/v2_store.go:430`
- **Description:** The v2 feed's property `d:Dependencies` is one string, `<id>:<range>:<framework>` joined by `|`.
  `Dependencies` builds it by concatenation. On a push the dependency's ID is held to NuGet's ID grammar and its
  range to the range grammar, so neither can hold a separator; the group's `targetFramework` is taken as the
  attribute's text and is the last field of every part. A framework text that holds `|` and `:` therefore adds
  further `<id>:<range>:<framework>` parts to the property. The v3 registration and the package page show the
  same group as one framework string and its real dependencies (JSON, structured), so the two views of one version
  disagree: a v2 client is told of dependencies that Quader's dependency view, its rules and a reviewer of the
  page do not see. For a remote the same function runs over the upstream's leaf, whose IDs and ranges are not
  checked either; there the upstream is the author of the whole answer, so nothing is gained. The correct sibling
  in the tree is RubyGems, whose info line is the same kind of joined text and whose every part is checked before
  it is written (`gemfile/yaml.go:515` `names.Valid` for a dependency, `gemver` for each constraint).
- **Trigger condition:** A user with deploy on a local NuGet repository pushes a package whose `.nuspec` has a
  dependency group with a crafted `targetFramework`. Readers of the v2 feed (`Packages()`, `FindPackagesById()`,
  `Search()`) receive the entry.
- **Impact:** Limited to the publisher's own package as far as verified: dependencies a v2 client resolves that the
  registration, the UI and Quader's dependency facts do not list. No effect on other packages.
- **Fix recommendation:** Check the framework at the push and in the remote's leaf reader, and refuse to write a
  part that holds a separator:
  ```go
  // a target framework moniker: letters, digits, '.', '-', '+', ',', '=', ' ' (".NETFramework,Version=v4.7.2")
  func validFramework(s string) bool { return len(s) <= 256 && !strings.ContainsAny(s, "|:\r\n") && printable(s) }
  ```
  and in `Dependencies` drop a group or dependency whose ID, range or framework holds `|` or `:`.
- **Regression test:** `internal/formats/nuget/odata`, unit: `Dependencies` over a group whose framework holds `|`
  and `:` yields exactly as many `|`-separated parts as the group has dependencies; `internal/formats/nuget`,
  `readLocal` refuses such a `.nuspec` with `nuget_invalid_nuspec`. Bytes, microseconds.
- **Dependencies:**
  [SR-201](module-18-formats-added-later.md#sr-201) (the
  same shape: an unchecked member of the specification reaches an index); R-NUGET-041, Q-NUGET-235 (the spec
  says the framework is written "as the `.nuspec` names it", and names no rule for its characters)

<a id="sr-244"></a>

### SR-244: backup verify, the offline storage tool and the import's progress print foreign names to the terminal

- **Severity / CWE:** Low / CWE-150
- **Status:** Confirmed (each value traced from its source to the `Fprintf`). These files were outside what the
  module's rounds read (their "Not covered" tables name them).
- **Fixed:** 2026-12-25, by the same change as SR-160 (package SRL-TERMINAL-1; R-BAK-003, R-BAK-019, R-IMP-006, Q-BAK-900). A
  foreign name that is not printable is quoted on its own line, and a manifest that gives a table or the blob list another file
  name than a backup writes is not valid. Unit tests hold it.
- **Module:** Sweep: A caller's, a publisher's or an upstream's value is written into a served URL, document,
  command or report without the escaping of that output's language
- **Location:** `cmd/quader/backup_verify.go:84` (`"%s %s\n", f.Kind, f.Object`) with
  `internal/backup/verify/verify.go:446` (`key := v.Layout.Dir(id) + t.File`) and
  `internal/backup/format/manifest.go:243-257` (`Validate`: a table's file only must not be empty);
  `cmd/quader/admin_storage_offline.go:324-341` (`writeResult`, `r.Name`) with
  `internal/blob/offline/read.go:113-120` (`check`: a name outside the layout is reported with its name) and
  `internal/blob/offline/source.go:70`, `:253` (names of the bucket's listing or of the directory's files);
  `internal/importer/runner.go:239` (`progress`, `p.Name`) with `:206-213` (`discover`: names of the source's
  search answer)
- **Description:** Three more reports of the command line write a string of another party with `%s`:
  1. `quader backup verify` prints one line per finding with the object's key. For a table file the key ends in
     the manifest's `tables[].file`, which the manifest's check holds to "not empty" only. The manifest is read
     from the backup target and is not authenticated (H-46).
  2. `quader admin storage offline list` and `verify` walk every object below the prefix and print a line for each,
     also for a name that is not of the layout (`name_mismatch`), with the name as the store or the directory
     gave it. An object key of S3 and a file name may hold ESC and other control characters.
  3. `quader admin import --search` takes package names from the source registry's search answer and prints
     `<name>: n imported, ...` as progress, before any format rule has seen the name.
  The JSON forms of the same reports are safe (the JSON encoder escapes control characters), and the journal
  replay quotes with `%q` (`internal/journal/refusal.go:75-79`).
- **Trigger condition:** A backup target that holds a manifest with a crafted table file name (whoever can write
  to the target); an object or file with a crafted name below the store's prefix or in the pulled directory; a
  source registry that answers a search with a crafted name. The operator runs the command without `--json`.
- **Impact:** Rewritten or hidden lines on the operator's terminal or in a job's log (a finding made to look like
  another, a forged totals line). No code runs in Quader.
- **Fix recommendation:** The one output helper the earlier finding asks for, used at these three sites too:
  print a foreign string with `%q` (or replace every rune below 0x20, 0x7f and 0x80-0x9f). Hold `tables[].file`
  to the names the backup writes (`^[a-z0-9_]+\.[a-z0-9.]+$`, no slash) in `Manifest.Validate`.
- **Regression test:** `cmd/quader`, unit: `writeResult` with a name that holds byte 0x1b writes no byte below
  0x20 but the final newline; `internal/backup/format`: `DecodeManifest` refuses a table whose file holds a
  slash or a control character; `internal/importer`: `progress` with such a name likewise. Bytes, microseconds.
- **Dependencies:**
  [SR-160](module-13-backup-import-configuration-logging-cli.md#sr-160)
  (same fix, further sites); H-46 for the manifest

<a id="sr-318"></a>

### SR-318: The UI's "same request with curl" puts the project of the page's address into a single-quoted word unescaped

- **Severity / CWE:** Info / CWE-116 (CWE-78)
- **Status:** Suspicion. Verified in the code: the route parameter reaches `curlOf` and is concatenated between
  single quotes; the route has no guard or matcher on `:project`; the form's own comment says it stays usable when
  the server refuses the project. Not verified: a render of the page for a project that does not exist (nothing
  was run), so whether the disclosure with the command is reachable there.
- **Fixed:** 2026-12-25, by the change "a base URL whose host is no DNS name or IP address stops the start, and the curl command
  shown for a request quotes every value" (package SRI-SHELLTEXT-1; R-UI-080, Q-UI-2720). The address, each header and the body
  are one quoted shell word each, by one function, and the create pages encode the project in the path. Unit tests of the web
  hold it; the command of a real project reads as before.
- **Module:** Sweep: A caller's, a publisher's or an upstream's value is written into a served URL, document,
  command or report without the escaping of that output's language
- **Location:** `web/src/app/features/repositories/repository-model.ts:336-350` (`curlOf`: `'${url}'`,
  `-H '${h}'`); `web/src/app/features/repositories/repository-create.ts:159`, `:204`, `:481-485`;
  `web/src/app/features/repositories/repository-set-create.ts:123`, `:302-306`;
  `web/src/app/features/projects/project-context.routes.ts` (`path: ':project'`, no guard)
- **Description:** The create pages show the request they would send as a `quader_curl` command with a copy
  action. `curlOf` escapes single quotes in the body only; the URL and the headers are placed between single quotes
  as they are. The URL is the configured base URL plus `/api/v1/projects/<project>/repositories`, and `<project>`
  is the route parameter of `/projects/:project/repositories/new/:format`, which the router decodes and nothing
  holds to the project key grammar. A single quote in that segment ends the quoted word. The sibling in the same
  feature quotes correctly (`repository-file.ts:192`, `:201`, `shellQuote` of the URL and of the saved name).
- **Trigger condition:** A person follows a link to the create page of a "project" whose path segment holds a
  quote and shell text, fills the form, opens "Show as API request" and runs the copied command. The page names
  the odd project in its heading, so the reader sees it.
- **Impact:** A second command in a line the UI offers for copying. Needs several deliberate steps of the reader.
- **Fix recommendation:** Quote in `curlOf` with the function the file view uses, and build the path with
  `encodeURIComponent` plus an escape of the quote:
  `` `quader_curl --fail -X ${method} ${shellQuote(url)}` ``, headers likewise; refuse to render the command while
  the project is no project key.
- **Regression test:** `web/src/app/features/repositories/repository-model.spec.ts`: `curlOf('POST', "https://h/x'y",
  {})` holds no unescaped single quote inside the URL word (split by a small POSIX lexer: one argument).
  Microseconds.
- **Dependencies:** [SR-278](module-10-stored-content-and-file-serving.md#sr-278) (the same
  construction on the server side)

<a id="sr-319"></a>

### SR-319: Setup templates and the CI snippet write the configured base URL into shell text without a quoting function

- **Severity / CWE:** Info / CWE-116
- **Status:** Suspicion. Verified: the templates and the two lines of the CI snippet; that the configuration
  checks a base URL's host for DNS-name characters only when the endpoint checks hosts. Not verified by a run:
  that Go's `url.Parse` accepts `$`, `(`, `)`, a quote and `;` in a host (read from memory of `net/url`, the same
  premise as the test link's finding).
- **Fixed:** 2026-12-25, by the same change as SR-318 (package SRI-SHELLTEXT-1; R-OPS-005, Q-OPS-600). The host of every
  configured origin is a DNS name or an IP address without a zone, or Quader does not start and names the key and the host, so
  the unquoted places of the templates are sound. A unit test holds it for seven places of an origin.
- **Module:** Sweep: A caller's, a publisher's or an upstream's value is written into a served URL, document,
  command or report without the escaping of that output's language
- **Location:** `internal/config/server.go:86-104` (`checkOrigin`), `internal/config/endpoints.go:197`, `:483-490`
  (`validHostName` only under `CheckHost`); templates that place `{{.RegistryURL}}` inside their own quotes or bare
  in a shell, PowerShell or YAML line: `internal/formats/generic/setup.go:30`,
  `internal/formats/pub/setup.go:53`, `:57`, `:67`, `:69`, `internal/formats/apk/setup.go:48`, `:52`,
  `internal/formats/terraform/setup.go:106`, `:119`,
  `internal/formats/ansible/setup.go:55`, `internal/formats/pypi/setup.go:54` (`{{hostname .RegistryURL}}` bare);
  `internal/ci/mappings_snippet_providers.go:84`, `:90`, `:96` (`registry=`, the auth line, `npm publish --registry`)
- **Description:** Most templates pass the registry URL through `shell`, `powershell`, `cmd` or `xml`. About thirty
  places do not: they write it inside the template's own double quotes, where a shell still expands `$( )` and a
  backtick, or as a bare word. The CI snippet does the same in three lines although it writes the same value with
  `%q` as `QUADER_URL` a few lines above. The value is `server.base_url` (or an entry of
  `server.additional_base_urls`) plus project and repository keys; the keys are safe by grammar. The host of the
  base URL is held to a DNS name only when the default endpoint has further hosts or a wildcard host; otherwise
  `checkOrigin` takes what `url.Parse` takes.
- **Trigger condition:** The operator's own configuration file names a base URL whose host holds shell syntax. No
  caller of the API can set it, and such a host resolves for no client, so this is a second line that is missing,
  not an attack path.
- **Impact:** None today. The quoting of the snippets rests on a rule that is not enforced for every installation.
- **Fix recommendation:** Call `validHostName` (or accept an IP literal) for `base_url` and every additional base
  URL whether or not hosts are checked. Then the unquoted places are sound by grammar, and kit check 8 can assert
  that a template writes `RegistryURL` bare or in double quotes only.
- **Regression test:** `internal/config`: a `server.base_url` whose host holds `$` or a quote fails validation with
  the default endpoint alone. Microseconds.
- **Dependencies:** [SR-278](module-10-stored-content-and-file-serving.md#sr-278);
  [SR-175](module-15-ci-federation-assistant-docs-search.md#sr-175); R-API-030

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-46 (`docs/spec/backup-and-restore.md`) | Met again: the manifest `backup verify` reads is not authenticated, so its table file names are another party's text | High (documented; reported by module 13) | `internal/backup/verify/verify.go:427-446` |

## Checked and found sound

| Defence | Where |
|---|---|
| The addresses of every snippet come from the configured base URL, never from the request's Host; no base URL is a 503 | `internal/api/v1/packages_api.go` (`setupBase`, `registryAt`, `bastionBase`) |
| A Bastion's address is one of the reported base URLs that is also an entry of the configuration; the name is held to a regular expression | `internal/api/v1/packages_api.go` (`bastionBase`, `bastionName`) |
| `root` of the client setup: at most 16 segments, each of path characters and the clients' variables, no dot segment | `internal/formats/rpm/setup.go` (`SetupRoot`, `rootSegment`) |
| `path` and `sha256` of the client setup: `CleanPath`, every byte outside the unreserved set percent-encoded, the saved name quoted as one argument, `./` before a leading dash, one replacer pass | `internal/api/v1/packages_api.go` (`setupFile`), `internal/api/v1/setup_snippets.go` (`substituteFile`, `escapeFilePath`, `quoteArgument`) |
| The generic templates place `<name>` as a bare word and `<path>` inside double quotes only after percent-encoding | `internal/formats/generic/setup.go` |
| The token variable of `credentials=env` is an environment variable name by the configuration's check | `internal/config/ui.go:99` |
| The display name of an Ansible role that replaces the package in an install snippet is `<owner>.<name>` of two words of `[A-Za-z0-9._-]{1,64}` | `internal/formats/ansible/roles.go` (`roleFacts`, `roleWordOK`), `remote_fill.go:198-211` |
| `Username`, `LocalPrefixes`, the key URLs and the publish addresses go through `shell` in the templates | `internal/formats/deb/setup_local.go`, `rpm/setup.go`, `go/setup.go` (grep of every template action) |
| The verify snippet quotes the identity and the trusted root's address; project and repository keys are by grammar (the unquoted image is reported) | `internal/api/v1/setup_verify.go` |
| Guides see repository names, classes, clients and configured addresses only; the client is one of the format's list | `internal/api/v1/guide_api.go`, `internal/formats/guide.go` |
| CI snippet: mapping name and issuer through `%q`, the GitHub audience query-escaped, literal repositories only when they parse as a key selector and exist with the format | `internal/ci/mappings_snippet.go` (`literalRepositories`), `mappings_snippet_providers.go` |
| CI issuer and mapping names are `^[a-z0-9][a-z0-9._-]{1,63}$`, so the unescaped `Location` of the provisioning and delegation answers is sound | `internal/ci/issuers_validate.go:23`, `mappings_validate.go:94`, `internal/api/v1/ci_provisioning_api.go:95` |
| PyPI pages: every attribute and text HTML-escaped, digests re-encoded as hexadecimal, the file URL path-escaped, an upstream file kept only when its name parses as a wheel or sdist of the project | `internal/formats/pypi/index/index.go`, `index/parse.go`, `remote.go` (`upstreamPage`) |
| Composer remote: the version segment and the token are a token or a hash; the dist is written through `json.Marshal` | `internal/formats/composer/rewrite.go`, `dist.go` (`tokenOr`), `routes.go` (`distPath`) |
| pub remote: version by `validVersion`, archive URL built by Quader, digest decoded | `internal/formats/pub/rewrite.go` |
| RubyGems info line: dependency names by `names.Valid`, constraints by `gemver`, the checked platform | `internal/formats/rubygems/index/index.go` (`FromSpec`), `gemfile/yaml.go:506-535` |
| Debian Packages: the stored paragraph parsed again, computed fields dropped, the paragraph validated before it is written | `internal/formats/deb/index/packages.go`, `control/control.go` (`Bytes`) |
| CRAN: a record that would not read back is refused, never written; an upstream entry needs a valid name, a version, a File and Path inside the root that parse as a path of the layout | `internal/formats/cran/dcf/render.go` (`Check`), `upstream.go` (`take`) |
| Maven metadata: coordinates of plain bytes, element text escaped and checked as XML text | `internal/formats/maven/metadata/metadata.go` |
| RPM primary: a relocated `href` is escaped as an attribute | `internal/formats/rpm/repodata/attached.go` (`RelocatePrimary`), `upstream.go` (`Relocate`) |
| Helm index: every scalar and every annotation key a double-quoted YAML scalar with control characters escaped | `internal/formats/helm/index/write.go` (`appendQuoted`) |
| Go proxy: every line of an upstream list by `version.Check` | `internal/formats/go/upstream_versions.go` |
| NuGet registration and v2 addresses: IDs and versions path-escaped, versions parsed; a pushed dependency's ID and range by grammar | `internal/formats/nuget/registration/registration.go:90-106`, `odata/write.go:220-230`, `publish.go:77-89` |
| VSX addresses: namespace, name and version path-escaped | `internal/formats/vsx/restrender.go`, `render.go:368` |
| OCI `Link`: escaped path and query-escaped `last` | `internal/formats/oci/handlers_tags.go:77` |
| Redirects to UI pages: every segment path-escaped; the commit of a model page is 40 hexadecimal digits by the route | `internal/formats/hex/info.go:203`, `vsx/control.go:95`, `huggingface/routes_l3.go:236-250` (`pageRoute`) |
| `WWW-Authenticate`: quoted-string escaping in the registry challenge and in pub's message | `internal/auth/registrytoken/challenge.go` (`quote`), `internal/errs/shape.go` (`PubChallenge`) |
| `Content-Disposition` of the API: constants, a hexadecimal digest, an existing audit row's ID, `strconv.Quote` of a base name, a file name with quotes removed; file downloads through RFC 8187 encoding | `internal/api/v1/package_embedded_api.go:102`, `audit_api.go:356`, `attestation_api.go:60`, `signatures_views.go:879`, `system_support_bundles_api.go:152`, `internal/httpserver/content/content.go:96` |
| Paging links: the cursor through `url.Values.Encode` | `internal/api/v1/paging.go:91` |
| `backup restore` prints a parsed backup ID, configured connection IDs and journal lines whose key is `%q` | `cmd/quader/backup_restore.go`, `internal/journal/refusal.go:72` |
| `storage offline pull` prints only names of the layout; `get` prints the operator's own argument; key IDs by `ValidKeyID` | `internal/blob/offline/pull.go:47-51`, `read.go:132` |
| The file view's curl commands quote the URL and the saved name | `web/src/app/features/repositories/content/repository-file.ts:192-201` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| 21 of the 26 template files line by line (only their template actions and address lines were listed by grep and read); the placement of `<package>` and `<version>` per template | The package and version placement is held by five reported findings; time |
| README and markup HTML (`internal/packages/readme/render.go`, `internal/bastion/gui/page/render.go`, the one `[innerHTML]`), the status badge SVG | Read by modules 10, 12 and 17 and listed there as sound or reported; not read again |
| `internal/downloadlinks/testlink.go`, `internal/api/v1/cleanup_api.go` CSV, `internal/importer/{npm,ansible,nuget}.go` | Reported instances; not read again |
| Index and URL writers of apk, conda, cargo, hex, conan, ollama, huggingface listings, terraform mirror documents, rubygems specs files and a remote's passed-through info and versions files | apk, conda and rubygems specs are reported or read by module 8 and 18; the rest by time. JSON and protobuf encoders make an injection unlikely there, a path built from an upstream version was not excluded |
| Whether a copy or promotion from a NuGet remote into a local repository reads the `.nuspec` again (`internal/formats/nuget/copy.go`) | time; it decides whether a remote's unchecked dependency IDs can reach a local repository's v2 feed |
| `cmd/quader/{admin_storage.go (error texts of the object store),admin_storage_keys*.go,admin_restoreversions.go,admin_postrestore.go,admin_identity.go,admin_secrets.go,admin_maintenance.go}` and `internal/backup/restore/restore.go:731-751` | time; they print connection IDs, digests and error texts of the operator's own stores |
| `web/src/app/features/vulnerabilities/vulnerability-sources.ts` and `features/settings/malware-settings.ts` (mirror commands built from a source's `reference`, `repository` and `ecosystem`) | The builders were read; the rules of those configuration values were not traced |
| How npm, pnpm, Yarn, APT and the NuGet v2 clients read the crafted texts | Not verifiable statically; nothing was run |
| Every `Location` header of `internal/api/v1` one by one | The helpers and the name grammars behind them were read; the numeric and UUID ones by their type |

## Notes

- The five findings above are siblings of the reported instances; none repeats a reported location. The reported
  package and version findings stand as written: this sweep found no further path by which a stored name reaches a
  snippet unchecked (the one indirect path, an Ansible role's display name, is held to a strict word rule).
- The `scope` parameter is the one request value of the client setup that reaches a template through
  `text/template` and not through `substitutePackage`, which is why the kit's check of the package quoting does
  not see it. A second such field would have the same gap: the fix belongs at the place `SetupData.Variant` is set.
- The class has one structural cause in the snippet code: a template's `Lang` names the file, not the context of
  each placeholder. The sound sites are the ones where the value is held to a grammar before it is written
  (`root`, `path`, keys, role words), not the ones that rely on quoting.
