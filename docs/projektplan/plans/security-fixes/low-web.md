# Security fixes · Low findings · group `web`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-SETUP-1 | SRL-SNIPPET-1 |
| SRL-README-1 | SRL-READMEBIDI-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-189 | Client setup quotes a value as a bare shell word although the template places it inside a quoted string | holds as reported | fix | SRL-SNIPPET-1 |
| SR-190 | Client setup takes any text with a pattern character as a package and substitutes placeholders in sequence | holds as reported | fix | SRL-SNIPPET-1 |
| SR-191 | Client setup writes the package and the version unescaped into snippets of build and script languages | holds as reported | fix | SRL-SNIPPET-1 |
| SR-192 | The UI's `script-src 'self'` admits every stored file an uploader gave a script type | holds as reported | fix | SRL-CSP-1 |
| SR-193 | A hashed file of the UI is served with the type of its extension and without a Content-Security-Policy | holds as reported | fix | SRL-CSP-1 |
| SR-195 | README text and names reach the page with bidirectional controls, and the UI isolates none | holds differently | fix | SRL-SNIPPET-1 |

## Packages

### SRL-SNIPPET-1: An install, verify or build-file line that Quader writes for a package carries the package, the version, the image name and the scope as harmless values or the request is refused

- **Findings:** SR-090, SR-189, SR-190, SR-191, SR-195, SR-242
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built (the part `web/SRL-SETUP-1`):**
  - Rule: a value of the request that reaches a client-setup snippet is one quoted word of a command, or a plain value inside a string or a file, or the request is refused with 422 naming the parameter; and it is written in one pass.
  1. formats.SetupTemplate gets `InString bool` (the template writes <package> and <version> inside a string of its own). Set on CRAN's install templates (r, renv, pak; local/virtual and remote) and on pub's `.local.install`. Every install template whose Lang is not shell, powershell, cmd or xml is a string context without declaring it; that is also the default for a language added later.
  2. The plain set: Unicode letters, marks (Mn), decimal digits, connector punctuation (Pc, which holds '_') and @ / . + : = ~ ^ -. Unicode, not ASCII: a NuGet remote stores upstream IDs of non-ASCII letters (R-NUGET-003) and the dotnet client's answer holds text directives.
  3. substitutePackage: in a string context the package and the version are written as they are when they are of the plain set, else it returns a refusal (422, parameter package or version, existing reason for syntax); the refusal must reach the client as 422 through renderSnippets and errs.Wrap, not as 500. In a bare-word context today's quoters stay (quoterFor keeps shell, powershell, cmd, xml; quoteArgument of substituteFile is unchanged).
  4. A display name (the Ansible role's) that is not of the plain set in a string context is treated as absent: the template's PackageExample stands. No 422 for a value the caller did not send.
  5. One pass: the replacement of <package> (quoted name plus the VersionSpec with the version put in, or name@version by default), <package-head>, <package-leaf> and <version> are computed first and applied with one strings.NewReplacer, as substituteFile does.
  6. clientSetup: scope, after its '@', must be ASCII letters, digits and . _ ~ - (npm's scope grammar), else 422; it is written unquoted into .npmrc and .yarnrc.yml. The comment that calls the name rule a validation is corrected: the rule passes a pattern, and the snippet's own rule makes that harmless.
  7. setupValues additionally refuses a value that holds a bidirectional control (bidi.Contains, SR-195 part 3) and a value that holds the token placeholder `{{token}}` (SR-269, Info, same function, one line each). As built, `kind` and `client` are held to both as well (Q-API-638).
  8. Rider if module 5's group has not cut its own package for it: SR-090, one shellQuote around ImagePrefix/image in verifySnippet (setup_verify.go:119), digest placeholder outside the quotes.
  9. Kit check 8: InString is allowed only on an install template of Lang shell that places the package. No static scan for quotes; the sh run below is the proof.
  - Not built: per-context escaping, a version validator per format, a strict name check on 25 descriptors.
- **Where (the part `web/SRL-SETUP-1`):** internal/formats/setup.go (SetupTemplate.InString, the Lang comment); internal/api/v1/setup_snippets.go (substitutePackage, renderSnippets, quoterFor's comment); internal/api/v1/packages_api.go (setupValues, clientSetup scope and comment); internal/api/v1/setup_verify.go (rider SR-090); internal/formats/cran/setup.go, internal/formats/pub/setup.go (InString); internal/formats/huggingface/setup.go (comment); internal/formats/formattest/checks.go (versionSpec) and its kit_test; api/openapi.yaml (the 422 of package, version and scope in the operation's description, generated code with it)
- **Tests (the part `web/SRL-SETUP-1`):**
  - All unit tier, package internal/api/v1 unless said.
  - (a) Every shell install template of formats.All(), every class: rendered with a hostile version (a space, ';', both quotes, a command substitution of a canary) and run in sh with a temporary PATH of stub executables named after the first word of each line (stubs, not shell functions: dash refuses a hyphen in a function name). Assert: the canary never ran, and the value arrives whole inside one argument or the render was refused. This also fails for a template that writes its own quotes without InString. Data: a few hundred bytes per template. Expected, not measured: about 1 to 2 s for roughly 80 templates, one sh each.
  - (b) Every install template of formats.All() in a string context: version `1"'\` and `1 2` are refused with 422 naming version; `1.2.3-rc.1+b` and a package of non-ASCII letters come out unchanged. Bytes, milliseconds.
  - (c) substitutePackage over a shell template that writes <version> itself, package `g:a,<version>`, version `x y`: the version stands once, outside the package's word, and the package's word is unchanged. Microseconds.
  - (d) setupValues: a version with U+202E, a package with `{{token}}` refused; clientSetup: scope `a:b` and `a b` refused, `team-a` accepted. Microseconds.
  - (e) A role's display name outside the set renders the example. Microseconds.
  - (f) internal/formats/formattest kit_test: InString on a configure template fails check 8. Milliseconds.
  - (g) Rider: verifySnippet with package `a*;b c` holds the reference in one quoted word. Microseconds.
  - CI: about 2 s more in the unit-test job, nothing in any e2e or integration leg.
- **Gate (the part `web/SRL-SETUP-1`):** Integration areas packages, bastionsetup, nuget, rpmlocal, signing (the five that ask client-setup). No UI change, so no renders.
- **Docs (the part `web/SRL-SETUP-1`):** docs/spec/api-and-ui.md R-API-030 (the rule of the three cases, the 422s, scope's grammar); docs/spec/architecture.md (SetupTemplate.InString, kit check 8); docs/developer/formats.md (how a format writes an install template: bare word or InString); docs/developer/packages.md where it describes the snippets; docs/security/tokens-and-credentials.md, section 'Tokens in the browser: the client setup page' (what a request's values may hold, the token placeholder refused); docs/manual/reference/api.md if it lists the operation's refusals
- **Depends on / collides with, by its decider (the part `web/SRL-SETUP-1`):** No package of security-fixes-plan.md touches these files. Collides with whatever package module 5's Low group cuts for SR-090 (internal/api/v1/setup_verify.go, packages_api.go setupValues): one of the two takes it, not both. api/openapi.yaml is touched by several queued packages in other places; the later landing rebases.
- **What a user or administrator notices (the part `web/SRL-SETUP-1`):** Commands shown for stored versions are unchanged. pub's local install with ^1.2.0 works. An API caller gets 422 for a package or version with a quote, space or shell character where the snippet is a string or a file, for a scope outside npm's scope characters, and for any value holding an invisible direction mark or the token placeholder.
- **What is built (the part `api-n-z/SRL-SETUP-1`):**
  1. Rule: every value the server writes into the verify snippet stands as one shell word. In verifySnippet the image line becomes "  "+shellQuote(in.Data.ImagePrefix+"/"+image)+"@sha256:"+verifyDigestRef; the digest placeholder stays outside the quotes because it is fixed text the reader replaces. Decision: quote at the sink and nothing else; shellQuote is correct here because the reference is a word of its own (unlike the templates of SR-189).
  2. No check is added in clientSetup. Which text is a package name of a format is SR-190's question (another group) and is decided there.
  3. The builder reads the other lines verifySnippet builds and reports any further value of the request that reaches one unquoted; none was found in this reading (the route uses url.PathEscape on server-held keys).
- **Where (the part `api-n-z/SRL-SETUP-1`):** internal/api/v1/setup_verify.go (verifySnippet); internal/api/v1/setup_verify_test.go
- **Tests (the part `api-n-z/SRL-SETUP-1`):** Unit, internal/api/v1/setup_verify_test.go, two cases of verifySnippet with an ImagePrefix: Package "a*;b c" gives a last line that holds the whole reference inside single quotes and no ';' or space outside them; Package "team/app" gives the content byte for byte as before the change. Bytes, microseconds. Adds nothing to any CI leg beyond that.
- **Gate (the part `api-n-z/SRL-SETUP-1`):** api, packages, signing
- **Docs (the part `api-n-z/SRL-SETUP-1`):** docs/spec/api-and-ui.md R-API-030: one clause that the verify command quotes the artifact's reference as a shell word. No manual page changes.
- **Depends on / collides with, by its decider (the part `api-n-z/SRL-SETUP-1`):** No package of the existing plan touches these files. Collides with whatever package takes SR-189, SR-190, SR-191 and SR-269 (internal/api/v1/setup_snippets.go, packages_api.go clientSetup, the same test files): if one is cut, this line is a point of it; otherwise this lands first.
- **What a user or administrator notices (the part `api-n-z/SRL-SETUP-1`):** None for real image names.
- **Shares files with** (not built side by side): SRL-PATTERNFOLD-1
- **Settled across the groups (this holds where it differs from the points above):** web's package is the frame. (1) api-n-z's one line is its point 8, unchanged: shellQuote around ImagePrefix+'/'+image in verifySnippet of internal/api/v1/setup_verify.go, the digest placeholder outside the quotes; its point 3 (read the other lines verifySnippet builds) is kept. (2) The scope rule is built once in clientSetup (internal/api/v1/packages_api.go, today's check for '/' and '@'), with sweeps-bounds' pattern: after one leading '@', [A-Za-z0-9._~+-]+, no rule for the first character. web's set without '+' is dropped. Checked: the APT templates take the scope as the suite (internal/formats/deb/setup_local.go) and Quader's own suite grammar admits '+' (internal/formats/deb/rows/coordinates.go), so the narrower set would refuse a real suite. The description of `scope` in api/openapi.yaml gets the pattern and the sentence about the suite. The scope pattern and the description of `scope` in api/openapi.yaml are points 5 and 6 of sweeps-bounds/SRL-API-1, built here; its points 1 to 4 (SR-231) are SRL-STATUSBADGE-1. Closes SR-090, SR-189, SR-190, SR-191, SR-242, the request half of SR-195 and web's rider SR-269 (Info). Gate: packages, bastionsetup, nuget, rpmlocal, signing, api, conventions.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-090** (holds as reported): The verify snippet of the client setup writes the package name unquoted into a shell command

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: refuse a pattern as a package, and quote at the sink | clientSetup refuses a package that holds a pattern character, as 422 on package with the existing reason ReasonPackageName. One helper beside the name rule does it for every format. verifySnippet additionally passes the image reference (prefix, name) through shellQuote and appends '@sha256:<digest>' outside. | Nothing changes for a real image name: every name of the OCI grammar is in shellQuote's safe set, so the snippet reads the same. A hand-made request with '*' or ';' gets a 422 that names the parameter. | It closes the cause for every format of the client setup at one place, and the second flaw of SR-190 with it. The quoting is one line and holds if a later format's names are looser. | Old npm names may hold '!' or '*'. For those formats the check must refuse only what the format's own grammar refuses, or such a package loses its snippet. The builder has to look at npm before choosing the characters (delivery rules refuse only *?[]{}). |
  | B: quote at the sink only | shellQuote around prefix and name in verifySnippet, nothing else. | None for real names. | One line, no refusal. | The client setup keeps taking free text as a package name, so SR-190 stays open and needs its own change in the same function. |

  **Chosen:** Package SRL-SETUP-1. Quote at the sink only: the line becomes "
  "+shellQuote(in.Data.ImagePrefix+"/"+image)+"@sha256:"+verifyDigestRef. The reference stands as a shell word of its own, so
  shellQuote is correct there. No refusal is added in clientSetup: which text counts as a package name is SR-190's question and
  is decided with it.

  **Why:** One line closes the finding at the place the flaw is, for every format with an image prefix, and stays right if the
  name check is tightened later. The harm needs a second person who copies a command from an answer asked with a crafted value;
  nothing in the UI builds such a request, so more than the one line is not justified here.

  **Checked in the code by the decider:** Read internal/api/v1/setup_verify.go:111-119: the image line is built as
  in.Data.ImagePrefix+"/"+image+"@sha256:<digest>" with image = in.Package, raw, while identity and predicate type two lines
  above go through shellQuote. Read setupValues (packages_api.go:1081-1106: 256 bytes, no control character, no token shape, no
  leading '-') and clientSetup (:1209-1219, the format's Names.Normalize is the only check). Read
  internal/formats/oci/names.go:49-54: any text with one of *?[]{},!\ returns (s, true) without the grammar. shellQuote and
  shellSafe at setup_snippets.go:612-626 leave every name of the OCI grammar unquoted. snippetMarks only searches the content,
  so a quoted value breaks nothing. The pre-assessment is right. Its caveat about npm does not apply: npm's Normalize is
  name.Parse and passes no pattern (internal/formats/npm/format.go:153). Its option A (refuse a pattern in clientSetup) is the
  fix of SR-190, a finding of another group.

  **SR-189** (holds as reported): Client setup quotes a value as a bare shell word although the template places it inside a quoted string

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a placeholder is either a shell word or part of the template's own string | formats.SetupTemplate gets one boolean (for example Literal: 'the template places the package and the version inside a string or a line of its own'). CRAN's three installs and pub's local install set it; it is implied for text, python, yaml and ini (SR-191). For such a template substitutePackage writes the value as it is, and only when it consists of letters, digits and @ / . _ + : = ~ ^ -. Any other value is refused with 422 naming the parameter. A bare-word template keeps today's quoting. Enforced in one place, substitutePackage. Kit check 8 fails a shell template that places a placeholder between quotes without declaring it. | Every command shown for a stored version stays the same. pub with ^1.2.0 now gives a working command. An API caller who asks for a CRAN version with a quote or a space gets 422 naming version. | One rule for shell strings and for build files, enforced where the text is written. Nothing depends on 25 formats' version grammars. The kit catches the next format that writes such a template. | One more field on the template. A pub version range with spaces (>=1.0.0 <2.0.0) is refused for the local install; no caller asks for one. |
  | B: escape for each context | A template declares single-quoted or double-quoted context and the API escapes accordingly ('\'' inside single quotes; backslashes inside double quotes). | Odd values are carried instead of refused. | Refuses nothing. | CRAN's value sits in an R string inside a shell string, so it needs two nested escapings. That is new, error-prone code for values no format can store. |
  | C: check the version with each format's own rule | A version validator on the descriptor of all 25 formats, called in clientSetup. | 422 for a value the format would never store. | The strictest input check. | npm's tag or range is a legal version here (Q-NPM-50), and Hugging Face and Composer versions can be branch names holding quotes, so it does not close the hole by itself. 25 formats are touched. |

  **Chosen:** Package SRL-SETUP-1, option A with three changes. (1) formats.SetupTemplate gets InString bool: the template
  writes the package and the version inside a string of its own. CRAN's six install templates and pub's local install set it;
  every install template whose Lang is not shell, powershell, cmd or xml is treated as InString. (2) In a string context
  substitutePackage writes the value unquoted and only if every character is a Unicode letter, mark (Mn), decimal digit,
  connector (Pc) or one of @ / . + : = ~ ^ -; otherwise 422 naming package or version. Unicode letters, not ASCII, so a stored
  NuGet ID is never refused. (3) A display name outside the set is treated as absent (the template's example stands), never a
  422 for a parameter the caller did not send. Bare-word templates keep today's quoting. No per-context escaping, no per-format
  version validator. Whether a shell template declares its quotes is proven by one test that runs every shell install template
  in sh, not by a static scan in the kit.

  **Why:** One rule at the place that writes the text closes the shell string case and SR-191 together. No stored name or
  version of the nine formats with such templates falls outside the set (read: CRAN, pub, Hex, Terraform, Ansible, vsx, Maven's
  layout bytes, NuGet's ID and SemVer rules, Hugging Face commits). Nested escaping for an R string inside a shell string would
  be new code for values no format stores.

  **Checked in the code by the decider:** Read at 49a4e7d59a: setupValues (internal/api/v1/packages_api.go:1081) checks length,
  control characters, token shape and a leading '-' only; clientSetup passes package and version to renderSnippets ->
  substitutePackage (setup_snippets.go:386) -> quoterFor("shell") = shellQuote, which single-quotes as if the placeholder were a
  word. CRAN's three installs (internal/formats/cran/setup.go:81,85,92) write Rscript -e '...("<package>")' with VersionSpec `",
  "<version>`; pub's local install (pub/setup.go:67) writes pub add "<package>:{hosted: ..., version: <version>}". I read every
  other shell, PowerShell and cmd install template: the placeholder is a bare word or part of one (conan --requires=, OCI refs,
  a shell comment in llama.cpp's), where the quoting is right. Pre-assessment right on all of this and on the UI caller
  (web/src/app/views/packages/client-command.ts sends a listed version's name and version). Wrong in one decisive point: its
  ASCII-only character rule would refuse a stored name. A NuGet remote keeps upstream IDs of Unicode letters
  (internal/formats/nuget/id/id.go ValidateUpstream, R-NUGET-003), and the dotnet client's answer holds text directives beside
  its shell commands, so a version page of such a package would show an error instead of its commands. It also missed that the
  Ansible role's display name goes through the same substitution (renderSnippets, name = in.DisplayName); I read that it is held
  to [A-Za-z0-9._-] (roleWordOK).

  **SR-190** (holds as reported): Client setup takes any text with a pattern character as a package and substitutes placeholders in sequence

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one replacement pass, and the place that writes the value decides | substitutePackage replaces all placeholders (<package>, <package-head>, <package-leaf>, <version>, the VersionSpec already joined) in one strings.NewReplacer pass, so an inserted value is never read again. With SR-189's rule a pattern is then harmless: quoted as one word in a command, refused inside a string. The comment in clientSetup that calls the name rule a validation is corrected. | None for a stored package. A pattern such as a,b on Maven gives a correctly quoted but useless command. | A few lines, no interface change, and the same form as substituteFile beside it. | The answer to a pattern is a command that finds nothing instead of a clear 422. |
  | B: A plus a strict name check per format | catalog.Names gets Valid(name) for a concrete name in every format; clientSetup answers 422 for a pattern. | A caller who sends a pattern gets a clear 422. | The name rule and the pattern rule are no longer mixed in this caller. | An interface change in 25 formats for an input only a hand-written request sends, with no further security gain once A stands. |

  **Chosen:** Package SRL-SETUP-1, option A: substitutePackage builds the replacement of <package> (name plus the VersionSpec
  with the version already put in), of <package-head>, <package-leaf> and <version> first and applies them in one
  strings.NewReplacer pass, so an inserted value is never read again. No strict name check per format: a generic refusal of
  pattern characters would refuse legacy npm names that hold ! or *, and a Valid(name) on 25 descriptors adds no protection once
  the pass is single and string contexts take plain values only. The comment in clientSetup is corrected to say what the name
  rule does and does not guarantee.

  **Why:** The single pass removes the way out of the quotes; a pattern in a bare-word command is then one quoted argument that
  finds nothing. That costs a few lines against an interface change in every format.

  **Checked in the code by the decider:** clientSetup (packages_api.go:1209-1219) takes names.Normalize as the validation, and
  its comment says so. Read: cran/format.go:127, maven/format.go:133, hex, pub, vsx, nuget/match.go:364 and
  terraform/names.go:83 all return ok for any string holding one of *?[]{},!\; apk, go, helm, rpm and pypi use the same
  hasPattern helper. substitutePackage replaces head and leaf, then <package>, then <version>, each over the whole text
  (setup_snippets.go:398-405), while substituteFile beside it uses one strings.NewReplacer. Pre-assessment right. One fact it
  did not state: the character set of SR-189's rule holds no pattern character, so in a string context the package is always a
  real name of the format; only bare-word shell templates can still receive a pattern, quoted as one word.

  **SR-191** (holds as reported): Client setup writes the package and the version unescaped into snippets of build and script languages

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: SR-189's rule for all four languages | For text, python, yaml and ini the package and version are written only when they consist of letters, digits and @ / . _ + : = ~ ^ -; otherwise 422 naming the parameter. No escaping per build language. Same line of code as SR-189. | No change for stored versions. A hand-written request with a quote in the version gets 422. | The report itself calls this enough before the first release. No quoting rules for Groovy, Scala, Elixir, Erlang, HCL and C# to keep correct. | A Hugging Face branch with an unusual character would get 422 for the datasets client instead of a script; hf download, a shell command, still works. |
  | B: a quoter per language | String-literal quoters for python, groovy, scala, elixir, erlang, hcl and yaml, chosen by a new declaration on each template. | Unusual values are carried. | Refuses nothing. | Seven quoting functions for values that do not occur; NuGet's directives have no escaping at all, so a refusal is needed anyway. |

  **Chosen:** Package SRL-SETUP-1: the string-context rule of SR-189 applies to every install template of Lang text, python,
  yaml and ini without any declaration, and is the default for any future language. No quoter per build language. In addition
  scope (after its '@') must consist of ASCII letters, digits and . _ ~ - (npm's own scope grammar), else 422, because it is
  written unquoted into configuration files. The comment in huggingface/setup.go and on SetupTemplate.Lang are rewritten to
  state the rule.

  **Why:** One character rule covers Groovy, Scala, Elixir, Erlang, HCL, YAML, Python and C# directives, some of which have no
  escaping at all. No stored value needs more than the set.

  **Checked in the code by the decider:** quoterFor (setup_snippets.go:559) returns the value unchanged for every language but
  shell, powershell, cmd and xml. Templates read: Hugging Face load_dataset (python, huggingface/setup.go:26), Maven's Gradle
  and sbt lines (maven/setup.go:151,167), Hex mix.exs and rebar.config (hex/setup.go:78), Terraform's three blocks
  (terraform/setup.go:84-150), Ansible's two requirements.yml (ansible/setup.go:91,102), NuGet's #r, #:package, #addin, #tool
  and #:sdk lines (nuget/setup.go:109-134), vsx's ID line. Pre-assessment right. The point it left untraced I read: a Hugging
  Face version is a commit (format.go:487 and handlers.go set Version to the commit, the catalogue lists commits), so no tag or
  branch reaches load_dataset as a version. Beyond the finding I found the same sink for scope: clientSetup only refuses '/' and
  '@' in it, and npm's templates write {{.Variant}} unquoted into .npmrc and .yarnrc.yml (npm/setup.go:23,32).

  **SR-195** (holds differently): README text and names reach the page with bidirectional controls, and the UI isolates none

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: code shows the order of its characters, names are checked where they enter | The renderer's finisher drops bidirectional controls (bidi.Strip) from text inside pre, code, kbd and samp, and from the plain-text fallback, which is one pre; Version goes to 4. package-readme.scss gives those elements unicode-bidi: isolate, so an override in the prose before inline code cannot turn it round. setupValues refuses bidi.Contains. Names in the UI get no new rule: they are refused at the entrance, which SRF-HF-1 completes. | A command in a README always reads in the order it is copied. Hebrew and Arabic prose is unchanged; a plain-text README loses its invisible direction marks. | Small. It follows the existing decision (prose admitted, names refused) and closes the one place where the order decides what a person runs. It covers READMEs, advisories, Ansible documentation, upstream documents and the Bastion, because all use this renderer. | A code sample that shows such a character on purpose loses it. The page does not say something was removed. |
  | B: show a visible mark instead of dropping | As A, but each control in code becomes a visible sign such as [U+202E]. | A reader sees that the text held a control. | Honest about the attempt. | The mark is copied into the reader's shell with the command. Advisory texts already drop them, so two behaviours would exist. |
  | C: A plus isolation of every name in the UI and a render check | One directive or class on every element that shows a name chosen by another party, and a check beside hash-primary. | None visible for normal names. | A second line if a server check is missed. | Many templates touched and a check that must know which text is a name. The missed checks are being closed at their source, and isolating a name does not undo an override inside it. |

  **Chosen:** Two places. Package SRL-README-1: the renderer's finisher removes the bidirectional controls of internal/bidi from
  every text node inside pre, code, kbd and samp, and plain() removes them from the escaped-text fallback and RenderText;
  readme.Version goes from 3 to 4. Prose keeps them. Dropped, not replaced by a visible mark: a mark would be copied into the
  reader's shell with the command, and advisory texts already drop them. Package SRL-SETUP-1: setupValues refuses a value that
  holds a bidirectional control (bidi.Contains). Names in the UI get no new rule and no isolation: they are checked where they
  enter, and SRF-HF-1 closes the known holes there; it has nothing to add for this finding.

  **Why:** It closes the one case where display order decides what a person runs, in the one renderer every README, advisory,
  Ansible document and Bastion page goes through, and follows the existing decision for prose and names. Isolating every name in
  the UI touches many templates and does not undo an override inside a name.

  **Checked in the code by the decider:** (1) internal/packages/readme/render.go never calls internal/bidi; the finisher
  (render.go:415-439) and plain() pass every control, also inside pre and code. For prose this is written down: the table under
  H-133 (docs/security/repository-model.md:347) admits the controls in descriptions and documentation because right-to-left
  prose uses them. Its reason does not cover code, so the gap is code and preformatted text. (2) web/src has no unicode-bidi,
  bdi or dir=auto (grep). Names are refused where they enter (the same table); the known holes are SR-204 and SR-047, which
  SRF-HF-1 (landed on 2026-12-23) took. (3) setupValues refuses only r < 0x20 and 0x7f. Pre-assessment right on the reading. I do
  not take its stylesheet line: an override in the prose before inline code reverses the whole run, so the shown text is the
  mirror of the bytes and cannot read as a plausible other command; controls inside the code are what make a command read
  differently, and those are removed. Without the stylesheet line the change is server-side only.

  **SR-242** (holds as reported): The client setup holds `scope` to no grammar and writes it unquoted into .npmrc, .yarnrc.yml and APT sources

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one grammar for the value, in the one handler | After the leading `@` is cut, `clientSetup` accepts only `[A-Za-z0-9][A-Za-z0-9._~+-]*`: npm's scopes (the importer's rule) and Debian's suites in one pattern. Anything else is the existing 422 naming `scope`. The API document gets the pattern and says that for APT it is the suite. | A real scope or suite works as before. A value with a colon, `=`, a space, a quote or `#` is refused. | Two lines, no new method for 25 formats, and none of the allowed characters means anything in an ini line, a YAML key, a shell word or an APT source. | The core knows a grammar that belongs to two formats; a third format whose variant needs another character has to widen it. |
  | B: each format validates its variant | A `ValidVariant` on the format's descriptor (npm: its scope rule; Debian: `ValidSuite`), called in `clientSetup`, plus a quoted YAML key and a kit check (the report's fix). | The same refusals, exact per format. | The rule lies with the format; an unusual suite is refused exactly as at an upload. | An addition to the format contract for two users, one declaration more that can be forgotten. |

  **Chosen:** Package SRL-API-1. After the leading `@` is cut, `clientSetup` accepts only `[A-Za-z0-9._~+-]+` (no rule for the
  first character); anything else is the existing 422 naming `scope`. `scope` of `getClientSetup` in `api/openapi.yaml` gets the
  pattern and says that APT takes it as the suite.

  **Why:** One pattern at the only entrance closes every template now and later; none of the allowed characters means anything
  in an ini line, a YAML key, a shell word or an APT source. A per-format validator would add a method to the format contract
  for two users.

  **Checked in the code by the decider:** Read `internal/api/v1/packages_api.go`: `setupValues` (1080) holds `scope` to 256
  bytes, no control character, no token shape; `clientSetup` (1184) cuts one `@` and refuses only empty, `/` and `@`.
  `setup_snippets.go` sets it as `SetupData.Variant`. The templates write it bare: `@{{.Variant}}:registry=` and `
  {{.Variant}}:` in `internal/formats/npm/setup.go`, `Suites:` and the one-line source in `internal/formats/deb/setup_local.go`
  and `setup_remote.go`; only these two formats read `.Variant`. The web client sends no `scope` (Q-API-235 says so; no caller
  under `web/src/app/features/setup`). Debian's own suite grammar is `^[a-z0-9][a-z0-9._+-]{0,63}$`. The pre-assessment is right
  on the finding. Its pattern is too narrow: it demands a letter or digit first, and npm has scopes that start with `-` or `_`
  (`@-xun`, `@_sh`; from memory, not looked up).


### SRL-CSP-1: A file somebody uploaded can no longer count as one of Quader's own scripts or styles, and a file of the UI or the documentation opened by itself runs nothing

- **Findings:** SR-192, SR-193
- **Size:** M (up to a day)
- **Wave:** 2
- **What is built:**
  - Rule 1 (SR-192): a page of the UI, of /docs (and the public documentation site) and of a Bastion runs a script and applies a stylesheet only when the tag carries the nonce of that response; the origin alone admits neither.
  1. script-src 'nonce-%s' and style-src 'nonce-%s' replace 'self' (and 'self' 'nonce-%s') in internal/webui/csp.go buildCSP, internal/manual/site.go csp and internal/bastion/gui/gui.go CSP. Everything else of the three policies stays. No 'strict-dynamic': the entry scripts carry the nonce, and static and dynamic imports inherit it.
  2. internal/manual/layout.html: nonce="{{.NonceSlot}}" on the script tag and the stylesheet link; the comments and any count of the slot's occurrences follow.
  3. webui.New, where it already requires the nonce placeholder in an index.html, also fails for an index whose script, stylesheet-link or modulepreload-link tag lacks it: a build that writes a tag without the nonce fails at start and in a unit test, not in a browser.
  4. Shown before landing, as a run and not as a kept test: the UI (a lazy route and a second navigation), a /docs page with a diagram and the search, and a Bastion page, each in Chromium, Firefox and WebKit against the built binary, with no securitypolicyviolation event.
  5. Fallback, decided: a lazy chunk blocked in one engine -> add 'strict-dynamic' to script-src of all three and repeat point 4; a stylesheet that cannot carry the nonce on one surface -> that surface keeps 'self' in style-src and its security page says so. If 'strict-dynamic' fails too, stop and report.
  - Rule 2 (SR-193): every answer below /ui/ and /docs/_/ that is a file carries a policy under which it runs and loads nothing when opened as a document.
  6. One exported constant in internal/webui: "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; sandbox". webui.serveFile and docserver.serveFile set it on every file (hashed or not, bundle or shared store); internal/docsite uses it in place of its own fileCSP. On a Bastion it replaces the weaker header secure() set before. No extension list in hashedName.
  7. Looked at once in point 4's run: the format logos and the brand SVGs still show as images in the three engines.
- **Where:** internal/webui/csp.go, internal/webui/webui.go (serveFile, New's index check, the constant); internal/manual/site.go, internal/manual/layout.html; internal/bastion/gui/gui.go (CSP; refusal.go uses it); internal/docserver/docserver.go (serveFile); internal/docsite/handler.go (fileCSP removed). Tests that spell the old policy: internal/webui/webui_test.go:108, internal/docserver/docserver_test.go:240, internal/docsite/docsite_test.go:257 and :289, internal/bastion/gui/gui_test.go:378, seo_test.go:447
- **Tests:**
  - All unit tier, bytes, milliseconds each.
  - (a) internal/webui: the document's policy holds the response's nonce in script-src and style-src and no 'self' in either; every script, stylesheet and modulepreload tag of the served index carries that nonce; New fails for an index with a script tag without the placeholder.
  - (b) internal/docserver and internal/docsite: the same two assertions for a documentation page (the layout's script and stylesheet carry the nonce).
  - (c) internal/bastion/gui: the page's and the refusal page's policy hold the nonce in script-src and style-src.
  - (d) internal/webui: a Shared fake that answers `x-ABCDEFGH.html` and an ordinary chunk of the bundle; both answers carry the file policy with sandbox. internal/docserver: the same for a file below /docs/_/. internal/docsite: its existing assertion compares with the shared constant.
  - No new browser test: every journey of web/e2e already asserts that no securitypolicyviolation event occurs (web/e2e/support.ts), in Chromium; Firefox and WebKit are the one-off run of point 4. CI: under 1 s more in the unit-test job.
- **Gate:** Integration areas api, uiassets, docssearch, bastion. The web e2e journeys once locally in Chromium (they fail on any policy violation), plus the one-off run in three engines. No visible change, so no renders beyond what the gate selects.
- **Docs:** docs/spec/api-and-ui.md R-UI-001 (the document policy near line 4556, the headers of a file) and the /docs policy (R-API-054, near line 2503); docs/spec/bastion.md R-BAS-117 (the page's policy, the policy of a file); docs/spec/architecture.md H-3 (an uploaded file is no script source of a page any more); docs/security/ui-asset-store.md ('What a request can read' line on script-src 'self', and H-543: a planted file is neither named by a page nor a document that runs); docs/security/documentation.md (the table row of /docs/_/<file>, the policy list, H-2472 removed, also from docs/security/README.md if it lists it); docs/security/tokens-and-credentials.md H-297 (the policy's words); docs/security/bastion.md (the JSON-LD row and H-2335: 'runs no script without the page's nonce' instead of 'no inline script'); docs/developer/web-ui.md and docs/developer/manual.md where they describe the policy and the nonce
- **Depends on / collides with, by its decider:** SRF-BASTION-2 (queued) changes internal/bastion/gui/badges.go and docs/security/bastion.md: different code, the later landing rebases the page. No other package of the plan touches the document policies or the file handlers.
- **What a user or administrator notices:** Nothing on any page. The Content-Security-Policy header of pages names a nonce for scripts and styles instead of 'self'; files below /ui/ and /docs/_/ carry a policy of their own.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-192** (holds as reported): The UI's `script-src 'self'` admits every stored file an uploader gave a script type

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: scripts by nonce, not by origin | script-src 'nonce-<n>' 'strict-dynamic' instead of 'self' in the three policies, with the nonce each document already gets, and nonce attributes on the manual's script and stylesheet tags. style-src drops 'self' too where the build's stylesheet link carries the nonce. The lazily loaded chunks are imported by a nonced script, which 'strict-dynamic' admits. | Nothing visible. No setting. | An uploaded file is no longer a permitted script source, whatever its type or path. The parts are already in the build. It also narrows H-543 (a script placed in the asset store) to pages that name it with the nonce. | Whether every lazy chunk and modulepreload loads under it in Chrome, Firefox and Safari is reasoned from the standard, not run here; the builder shows it first. A proxy that caches documents would break the page, but documents are already no-cache with a nonce. |
  | B: refuse a stored file requested as a script or a style | edge.ServeItem answers 403 when Sec-Fetch-Dest is script, style or worker. | A team that keeps a JavaScript or CSS file in a public generic repository and loads it from a page on a sibling host gets 403. | A few lines, and it covers every page at once. | Refuses a use that works today, and other routes that serve content need the same check. |
  | C: a separate content origin | Build R-ARCH-029. | A second host name and certificate for administrators. | Also closes the rest of H-3. | Large, optional and off by default, so most installations would keep the gap. |

  **Chosen:** Package SRL-CSP-1, option A without 'strict-dynamic': script-src 'nonce-<n>' and style-src 'nonce-<n>' in the
  three policies, with the nonce each document already gets; layout.html gets the nonce on its script and stylesheet tags.
  Static and dynamic imports inherit the nonce of the script that imports them, so 'strict-dynamic' is not needed and would only
  admit more. webui.New fails for an index.html whose script, stylesheet or modulepreload tag lacks the nonce placeholder.
  Fallback, decided now: if lazy chunks fail in Chromium, Firefox or WebKit, add 'strict-dynamic' to script-src; if a stylesheet
  cannot carry the nonce on one surface, that surface keeps 'self' in style-src and says so on its security page. Only if
  'strict-dynamic' fails too does the finding come back.

  **Why:** It removes an uploaded file as a permitted script or style source at the policy, with parts the build already writes,
  and refuses nothing. The Sec-Fetch-Dest refusal would break a same-site use that works; a separate content origin is large and
  off by default.

  **Checked in the code by the decider:** Three document policies say script-src 'self': internal/webui/csp.go:20,
  internal/manual/site.go:41 (used by /docs and the public site) and internal/bastion/gui/gui.go:70; grep finds no fourth.
  rawfiles mediaType (handler.go:633) stores any parseable type, edge/content.go:90 serves it. The content wrapper sets
  Cross-Origin-Resource-Policy same-site for token and anonymous answers and same-origin only for session answers
  (internal/httpserver/content/content.go), so a page on a sibling host can load a public file as a script today: the
  pre-assessment's objection to refusing by Sec-Fetch-Dest holds. The nonce on the build's tags I confirmed in a locally built
  Bastion index (internal/bastion/gui/dist/en/index.html: nonce on script, stylesheet and modulepreload); the UI's own index in
  this checkout is the 544-byte stub, so that half rests on the same Angular builder, not on a file I read.
  internal/manual/layout.html has no nonce on its script and stylesheet tags. web/src creates no worker, no script element and
  no iframe; lazy routes use import(). The slots are filled after the nonce went in (webui.go:398) and the manual refuses a page
  that holds a slot (manual/render.go:155), so content cannot take the nonce. Pre-assessment missed docs/security/bastion.md,
  whose H-2335 and JSON-LD row rest on 'runs no inline script'.

  **SR-193** (holds as reported): A hashed file of the UI is served with the type of its extension and without a Content-Security-Policy

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: every file answer carries a policy | One constant, set in webui.serveFile and docserver.serveFile and used by docsite: default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; sandbox. Scripts, styles, fonts and images still load as parts of a page, because the policy applies only when the file is opened as a document. | None. A file opened at its own address still shows and runs nothing. | Two headers close it for the UI, the Bastion and /docs, whatever the extension; H-2472 goes away and H-543 becomes true again. | Twelve bundled logo and brand SVGs match a search for style elements or attributes, hence the style-src part. That they still show as images in Firefox is to be looked at once. |
  | B: only the build's extensions | hashedName admits only the extensions the builds write (js, css, woff2, webp), in Go and in web/scripts/hashed.mjs. | None. | An .html name never reaches the store. | A second list to keep equal in two languages, and a build that adds a file type fails; it adds little once A stands. |
  | C: document it | Correct H-543 and H-2472 only. | None. | No code. | The fix is two lines, so documenting costs as much. |

  **Chosen:** Package SRL-CSP-1, option A: one exported constant in internal/webui, "default-src 'none'; style-src
  'unsafe-inline'; frame-ancestors 'none'; sandbox", set by webui.serveFile and docserver.serveFile on every file and used by
  docsite in place of its own constant. No list of extensions. style-src 'unsafe-inline' stays in because a sandboxed document
  that can load nothing gains nothing from it, while without it an engine that applies an image's policy to an SVG's own styles
  would change the logos; I could not run that, so the policy is the one that cannot change a picture.

  **Why:** One header covers every extension and every file of the three surfaces, removes the documented gap H-2472 and makes
  H-543's sentence true again. An extension list would be a second list to keep equal in Go and in the build script.

  **Checked in the code by the decider:** webui.serveFile (webui.go:379) sets the content type by extension, nosniff and
  Cache-Control, no policy; hashedName (hashed.go:23) admits any extension of 1 to 8 characters and contentType falls back to
  mime.TypeByExtension. docserver.serveFile (docserver.go:401) has the same gap, documented as H-2472. docsite already sends
  'default-src 'none'; frame-ancestors 'none'; sandbox' on every answer that is no document (handler.go:18). docserver and
  docsite both import webui. Pre-assessment right, with one correction: on a Bastion the gap is already nearly closed, because
  gui.ServeHTTP calls secure() first (gui.go:211), which sets 'default-src 'none'; frame-ancestors 'none'' on every answer
  before the shared handler serves a file. The open surfaces are /ui/ and /docs/_/ of the main installation. Twelve SVGs under
  web/ hold a style element or attribute (counted).


### SRL-READMEBIDI-1: A command or code sample in a README reads in the order it is copied: invisible direction marks are removed from code

- **Findings:** SR-195
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  - Rule: text that a rendered document shows as code or preformatted text holds no bidirectional control (the set of internal/bidi: U+061C, U+200E, U+200F, U+202A to U+202E, U+2066 to U+2069). Prose keeps them, by the decision written under H-133.
  1. finisher.element (internal/packages/readme/render.go) gets a case for pre, code, kbd and samp: bidi.Strip on every text node below the element. The fragment is parsed, so a control written as a character reference is removed too.
  2. plain() strips the controls: the escaped-text fallback (too large, too slow, a parse failure) and RenderText (a description in a markup Quader does not render) are one pre element.
  3. readme.Version 3 -> 4, so stored renderings, ETags and the Bastion catalogue's rendering key change and documents are rendered again.
  4. Dropped, not shown as a visible mark: a mark would be copied with the command, and advisory texts already drop them. No stylesheet change and no isolation of names in the UI: names are refused where they enter, which SRF-HF-1 completes.
- **Where:** internal/packages/readme/render.go (finisher.element, plain, Version); its tests in internal/packages/readme
- **Tests:** Unit, internal/packages/readme, bytes, milliseconds: a fenced block and inline code holding U+202E and U+2066 come out without them; the same written as &#x202E; through SanitizeHTML; a paragraph with U+200F keeps it; RenderText of a text with U+202E drops it; a kbd element is stripped. CI: milliseconds in the unit-test job.
- **Gate:** Integration areas packages, bastion, pypilocal, ansibleremote (README answers, the catalogue's stored HTML, the plain-text description, sanitized upstream HTML). Server-side only; the gate renders a README screen only if its selection asks for it.
- **Docs:** docs/security/untrusted-markup.md (what the renderer does with direction marks: kept in prose, removed in code and preformatted text); docs/security/repository-model.md, the table under H-133 (the documentation row gets the exception for code); docs/spec/api-and-ui.md R-UI-008; docs/manual/use/packages.md if it describes how a README is shown
- **Depends on / collides with, by its decider:** None in the plan. SRF-HF-1 (landed) closed the name half of the finding at the entrance and changes other files.
- **What a user or administrator notices:** A code block, inline code or a plain-text description loses invisible direction marks; everything else of a README, right-to-left prose included, is unchanged. Open pages fetch the README once more after the upgrade because its version changed.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-195** (holds differently): README text and names reach the page with bidirectional controls, and the UI isolates none

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: code shows the order of its characters, names are checked where they enter | The renderer's finisher drops bidirectional controls (bidi.Strip) from text inside pre, code, kbd and samp, and from the plain-text fallback, which is one pre; Version goes to 4. package-readme.scss gives those elements unicode-bidi: isolate, so an override in the prose before inline code cannot turn it round. setupValues refuses bidi.Contains. Names in the UI get no new rule: they are refused at the entrance, which SRF-HF-1 completes. | A command in a README always reads in the order it is copied. Hebrew and Arabic prose is unchanged; a plain-text README loses its invisible direction marks. | Small. It follows the existing decision (prose admitted, names refused) and closes the one place where the order decides what a person runs. It covers READMEs, advisories, Ansible documentation, upstream documents and the Bastion, because all use this renderer. | A code sample that shows such a character on purpose loses it. The page does not say something was removed. |
  | B: show a visible mark instead of dropping | As A, but each control in code becomes a visible sign such as [U+202E]. | A reader sees that the text held a control. | Honest about the attempt. | The mark is copied into the reader's shell with the command. Advisory texts already drop them, so two behaviours would exist. |
  | C: A plus isolation of every name in the UI and a render check | One directive or class on every element that shows a name chosen by another party, and a check beside hash-primary. | None visible for normal names. | A second line if a server check is missed. | Many templates touched and a check that must know which text is a name. The missed checks are being closed at their source, and isolating a name does not undo an override inside it. |

  **Chosen:** Two places. Package SRL-README-1: the renderer's finisher removes the bidirectional controls of internal/bidi from
  every text node inside pre, code, kbd and samp, and plain() removes them from the escaped-text fallback and RenderText;
  readme.Version goes from 3 to 4. Prose keeps them. Dropped, not replaced by a visible mark: a mark would be copied into the
  reader's shell with the command, and advisory texts already drop them. Package SRL-SETUP-1: setupValues refuses a value that
  holds a bidirectional control (bidi.Contains). Names in the UI get no new rule and no isolation: they are checked where they
  enter, and SRF-HF-1 closes the known holes there; it has nothing to add for this finding.

  **Why:** It closes the one case where display order decides what a person runs, in the one renderer every README, advisory,
  Ansible document and Bastion page goes through, and follows the existing decision for prose and names. Isolating every name in
  the UI touches many templates and does not undo an override inside a name.

  **Checked in the code by the decider:** (1) internal/packages/readme/render.go never calls internal/bidi; the finisher
  (render.go:415-439) and plain() pass every control, also inside pre and code. For prose this is written down: the table under
  H-133 (docs/security/repository-model.md:347) admits the controls in descriptions and documentation because right-to-left
  prose uses them. Its reason does not cover code, so the gap is code and preformatted text. (2) web/src has no unicode-bidi,
  bdi or dir=auto (grep). Names are refused where they enter (the same table); the known holes are SR-204 and SR-047, which
  SRF-HF-1 (landed on 2026-12-23) took. (3) setupValues refuses only r < 0x20 and 0x7f. Pre-assessment right on the reading. I do
  not take its stylesheet line: an override in the prose before inline code reverses the whole run, so the shown text is the
  mirror of the bytes and cannot read as a plausible other command; controls inside the code are what make a command read
  differently, and those are removed. Without the stylesheet line the change is server-side only.


## Notes

The decider: Everything was read in the checkout at 49a4e7d59a; nothing was built or run. No finding needs the owner: no chosen
option changes what a user or administrator sees for stored content, apart from direction marks dropped from code and plain-text
descriptions, which follows the reason already written under H-133. Where I left the pre-assessment: (1) its ASCII-only
character rule would have turned the command panel of a cached NuGet package with a non-ASCII ID into an error, so the set is
Unicode letters, marks, digits and connectors; (2) 'strict-dynamic' is not taken, nonce alone is tighter and imports inherit the
nonce; (3) the stylesheet line for SR-195 is not taken, which keeps that package server-side; (4) the kit's static quote scan is
replaced by one sh run over all formats; (5) scope is held to npm's grammar, a sink the findings did not name. Unverified, and a
builder shows it before landing SRL-CSP-1: lazy chunks and modulepreload links under a nonce-only script-src in Chromium,
Firefox and WebKit, and the SVG logos under the file policy. The UI's own built index.html is not in this checkout (a stub is);
the nonce on build tags was confirmed in a locally built Bastion index only. Two findings outside this group are written into
SRL-SETUP-1 as riders because they are the same function and input: SR-269 (Info, one line in setupValues) and SR-090 (Low,
module 5, one shellQuote in setup_verify.go). SR-090 is another group's to judge: if that group cut its own package or dropped
it, point 8 of SRL-SETUP-1 falls away. SR-195 is closed by two packages (SRL-README-1 for the renderer, SRL-SETUP-1 for the
request values); its name half stays with SRF-HF-1, which needs no addition.

The first reader: Everything was read, nothing was run. Two points a builder must show first: that the lazy chunks and
modulepreload links load under a nonce-only script-src in Chromium, Firefox and WebKit, and that the bundled SVG logos still
show as images with the file policy. Not traced: whether a Hugging Face tag can reach the load_dataset snippet as a version. No
finding here needs the owner: each recommended option leaves what users and administrators see for stored content unchanged,
apart from bidirectional controls dropped from code and plain-text READMEs. server.content_base_url is a configuration key
without serving code; the architecture page already says so.
