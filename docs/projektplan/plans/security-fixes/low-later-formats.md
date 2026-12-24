# Security fixes · Low findings · group `later-formats`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-GEMS-1 | SRL-GEMNAMES-1 |
| SRL-CONAN-1 | SRL-CONANPARSE-1 |
| SRL-HEX-1 | SRL-HEXMEM-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-196 | Conan recipe reader panics on a class-body line that holds no token | holds as reported | fix | SRL-CONANPARSE-1 |
| SR-197 | Conan search bounds the pattern's token count but not the size of a character set | holds as reported | fix | SRL-CONANPARSE-1 |
| SR-198 | A RubyGems full name with two readings is decided on a gem the file may not belong to | holds differently | fix | SRL-GEMNAMES-1 |
| SR-199 | VS Code extension REST search and query panic on an offset near the largest integer | holds as reported | ride | SRF-VSX-1, landed |
| SR-200 | Hex remote charges the memory guard by the compressed size of a registry file | holds as reported | fix | SRL-HEXMEM-1 |
| SR-201 | RubyGems takes original_platform from the specification unchecked and writes it into the specs files | holds differently | fix | SRL-GEMNAMES-1 |
| SR-202 | RubyGems remote stores a .gem its reader refused and no checksum held, with no row and no mark | holds as reported | fix | SRL-GEMNAMES-1 |

## Packages

### SRL-CONANPARSE-1: A Conan recipe with an empty continuation line no longer fails to upload, and a search with a very long character set costs no more than any other search.

- **Findings:** SR-196, SR-197
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. No logical line without tokens (SR-196). lex in conan/recipe/tokens.go hands a line to its reader only when it holds at least one token, at both places: where a newline ends the line and at the end of the file. No consumer changes. Decision: fix the lexer, not classLine, because the comment of logicalLine already promises it and every consumer may then index the first token.
  2. A fuzz target over recipe.Read (FuzzR_CONAN_027_Read) whose seeds are the regression texts and the two testdata recipes; it asserts that no input panics. The seeds run with the unit tests. Decision: no panics.Contain in recipeFacts; a reader bug must show as a failure, not as a revision stored without facts for good.
  3. A set is a table (SR-197). In conan/refs/pattern.go a [..] set is compiled once into 128 bits, one per ASCII character, with the case fold and the negation folded in; Pattern.one tests one bit; token.runes and token.ranges go. The table is built in one pass over the set's members: a member sets its own bit and, under ignorecase, the bits of the ASCII characters of its case fold; a range sets its ASCII part and the non-ASCII characters that fold into ASCII, taken once from unicode.SimpleFold. A character beyond ASCII is in no set; the comment says why that is exact (refs.New admits ASCII only, and both callers of Match pass a checked Ref).
  4. No bound on the pattern's length, no refusal and no context check per row: the work per reference is bounded by 200 tokens and 200 characters, and compiling is linear in the query, which the request line bounds.
- **Where:** internal/formats/conan/recipe/tokens.go, recipe_test.go; internal/formats/conan/refs/pattern.go, refs_test.go
- **Tests:**
  - All unit; no CI leg gains a measurable second.
  - conan/recipe, microseconds, under 200 bytes each: a ConanFile class whose body holds spaces and a backslash before an empty line, as the body's first line, between two attributes and at the end of the file; no panic, and the attributes around it are read. The same texts are the fuzz target's seeds.
  - conan/refs, milliseconds: the existing fnmatch table stays as it is. New: for a table of sets (plain, negated, ranges, a range across U+017F, the Kelvin sign as a member, an empty and an inverted range) the compiled table answers every ASCII character, with and without ignorecase, as a linear reference matcher kept in the test does. A pattern of '*' and one set of 50,000 characters (the size is what is tested) matches exactly what the short set of the same distinct characters matches. No timing assertion.
- **Gate:** conanlocal, conanremote, conanvirtual
- **Docs:** docs/spec/formats/conan.md: R-CONAN-003 (one clause: a set costs the same whatever its length) and the status line of R-CONAN-027 (the fuzz target); docs/developer/conan.md (the rows of recipe and of refs/pattern.go, where they describe the lexer and the matcher).
- **Depends on / collides with, by its decider:** None. SRF-CONANLINK-1 (conan/archive/archive.go, untrusted/tar.go) and SRF-LISTS-1 (conan/mirror.go) change other files of the format. SR-207 of another group lies in conan/search.go and query.go, which this package does not touch.
- **What a user or administrator notices:** A conanfile.py with a line of only indentation and a backslash in its class uploads and is proxied with its facts instead of answering 500. A search answers exactly as before, but for a pattern such as `[b-a!-z]`, which failed with a 500 and is read now (as built).
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-196** (holds as reported): Conan recipe reader panics on a class-body line that holds no token

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | a: no logical line without tokens | lex hands a line on only when it holds at least one token, at both places. That is what the comment of logicalLine already promises ('Blank lines and comments make none'). A small fuzz target over recipe.Read is added, as RubyGems has for its readers; its seeds run as unit tests. | Such a recipe uploads and proxies like any other and shows its facts. | Two conditions at the root. No consumer has to know about empty lines. The fuzz target looks for the next gap of the same kind. | A different, still unknown panic in the reader would again be a 500. |
  | b: a, and recipeFacts contains a panic as 'no facts' | In addition recipeFacts runs recipe.Read under panics.Contain and stores no facts when it panics. | As (a). A future reader bug costs the facts and not the upload. | Q-CONAN-41 says a gap of the reader never stops a client's upload. | A special containment for one format's reader. The bug would show only as a log line while the revision is stored without facts for good. |

  **Chosen:** SRL-CONAN-1, the pre-assessment's option (a): lex hands on only a logical line that holds at least one token, at
  both places (the `if start` branch and the end of the file), which is what the comment of logicalLine already promises. A fuzz
  target over recipe.Read with the regression texts as seeds asserts that no input panics. No panic containment in recipeFacts.

  **Why:** Two conditions at the root close it for every consumer of a line. Swallowing a panic in one format's reader would
  store a revision without facts for good and show a reader bug only as a log line; the fuzz target finds the next gap of the
  kind instead.

  **Checked in the code by the decider:** Read internal/formats/conan/recipe/tokens.go and recipe.go. lex() calls each(l.line)
  at `if start` and after the loop without looking at the tokens. For a line of indentation plus one backslash, indentation()
  returns blank=false, next() takes the backslash and the newline without a token and returns false, and the following newline
  (or the end of input) ends the logical line with toks empty. classLine guards toks[0] at recipe.go:169 and reads
  l.toks[0].text unguarded at :172 whenever the line's indentation equals the body's level, or it is the body's first line.
  Indentation 0 is harmless (statements takes an empty slice). recipeFacts (view.go:410) handles only ErrTooLarge and ErrSyntax;
  the three callers are complete.go:115, fill.go:221 and :368. No fuzz target exists in conan/recipe. The pre-assessment is
  right in every point I checked. Not run.

  **SR-197** (holds as reported): Conan search bounds the pattern's token count but not the size of a character set

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | a: compile a set into a 128-bit ASCII table | classOf's result is folded once at compile time into a table of 128 bits (case fold and negation included). The match is one bit test. runes and ranges leave the token. | None: every pattern matches exactly what it matches today. | No new bound, no refusal, Conan's fnmatch rule stays exact (R-CONAN-003, Q-CONAN-18). The cost per reference no longer depends on the query's length; compiling is linear in it. | Relies on references being ASCII, which New enforces. The table needs a defined answer for other characters (no member, so only a negated set matches). |
  | b: bound the length of the pattern | A pattern of more than 800 characters matches nothing (never) or answers 400. | A very long pattern finds nothing or is refused. No real client sends one: conan search and range resolution send <name>/*. | One line. | One more number to document. A set within the bound still costs hundreds of comparisons per character. 'Matches nothing' would be a wrong answer for a long but valid set. |

  **Chosen:** SRL-CONAN-1, option (a): a set is compiled once into a table of 128 bits, one per ASCII character, with the case
  fold and the negation folded in; a match is one bit test; runes and ranges leave the token. The table is built in one pass
  over the set's members (each member sets its own bit and, under ignorecase, the bits of the ASCII characters of its case fold;
  a range sets the bits of its ASCII part and of the non-ASCII characters that fold into ASCII, which are derived once from
  unicode.SimpleFold, not written as constants), so compiling is linear in the query. A character beyond ASCII is no member of
  any set, which the comment states with the reason (refs.New). No bound on the pattern's length and no check of the context per
  row: the work per reference is then bounded by 200 tokens and 200 characters whatever the query's length.

  **Why:** It removes the factor and changes no answer, so Conan's fnmatch rule (R-CONAN-003, Q-CONAN-18) stays exact and
  nothing a client sends is refused. A length bound would be one more number to document and would give a wrong answer for a
  long valid set.

  **Checked in the code by the decider:** Read internal/formats/conan/refs/pattern.go, refs.go, search.go and query.go.
  CompilePattern counts a [..] set as one fixed token whatever it holds; classOf copies every character into token.runes;
  token.in scans runes and ranges linearly and one() asks it again per case fold; matches returns to the last '*'; Match tries
  up to seven prefixes. handleSearch compiles q without a length check, searchRows pages over every row between Names() and
  bounds only the hits. Both callers of Match (search.go:80 through ParseVersionText, query.go:81 over readResults) hand it a
  Ref that passed refs.New, whose rule admits only [a-z0-9_+.-] with '/' and '@' and at most 200 characters, so the matcher only
  ever sees ASCII; the existing fnmatch test table uses ASCII references too. The pre-assessment is right. Its cost figure is
  low rather than high: a set that does not hold the character is scanned whole up to three times per position and prefix, so I
  calculate 10 to 20 million comparisons per reference for a 60,000-character set, not 5 million. Not measured.


### SRL-GEMNAMES-1: Delivery rules and permissions of a RubyGems repository act on the gem a platform file belongs to, the classic index lists every file under the name it is served by, and a gem a remote could not read is marked.

- **Findings:** SR-198, SR-201, SR-202
- **Size:** L (more than a day)
- **Wave:** 1
- **What is built:**
  - Rule: a gem file has one name, read the same way from its path, in the core's decisions and in every index; and what a remote stored without reading it says so.
  1. One reading per path (SR-198). names.ParseFull returns one reading and whether there is one: the shortest valid name whose rest is a version RubyGems writes as it stands and, after it, no platform or a valid one. ParseGemPath and ParseSpecPath follow. Decision: shortest name, because the longest (today's first reading) is wrong for every platform with an OS version (universal-darwin-20, x86_64-darwin-19, x86-mswin32-60).
  2. A platform starts with an ASCII letter (gemver's platformRule, 422 rubygems_invalid_platform). Without it foo-2-1.0-java would read as foo, version 2, platform 1.0-java. Decision: 'starts with a letter' instead of 'its first part is no version': simpler, and every cpu RubyGems writes starts with a letter.
  3. A gem whose own full name does not read back to its name, version and platform is refused where it enters, through one function of the names package: push, deploy and upload answer 422 with a sentence that says how the file name reads; Format.Inspect answers 422 content_refused; a remote's InspectFill answers 502 upstream_package_mismatch and stores nothing. A copy needs no check: its rows passed one.
  4. Everything that chose among readings goes: gemReading (handlers_local.go), heldReading (signatures.go), the loops of heldFile (spec.go), gemsOf and the len==1 case of LockRemoval (delete.go), copiedGems (copy.go), BeforeArtifact (remote.go), handleVirtualFile (virtual.go). matchFull and Classify use the one reading, so the route's package, the core's delivery decision, the populate coordinate and /files/ are right without a database read.
  5. Once, by hand, not a test: the builder reads rubygems.org's versions file and counts the full names that do not read back to their line's name, version and platform; the number goes into the decision block. If a gem in common use is among them, he reports before landing.
  6. The specs files name the served file (SR-201). specsTuples writes the file's platform, the one its .gem and .rz are served under. original_platform leaves rubygems_files (a new migration, the next free number at landing), the queries with the generated code, rows.File and rows.Listed, the data store and the build's fingerprint; buildRenderVersion goes up by one, since a build renders differently.
  7. The original platform is kept for the .rz only (gemfile readPlatform): the member original_platform, else the platform as written, each only when it holds nothing but ASCII letters, digits, '.', '_' and '-' and RubyGems' mapping of it (the legacy constants, else Gem::Platform's writing) gives the gem's platform; otherwise the gem's platform. No gem is refused for it. Decision: fall back instead of refusing, because RubyGems accepts such a gem and only its own .rz changes. The check covers the platform as written too: 'x86-/../linux' maps to x86-linux today and its raw text reaches the index.
  8. An unread gem is marked (SR-202). InspectFill returns an inspection whose payload carries the reader's code for a .gem gemfile.Read refuses as unprocessable; commitFill sets gem.unread to that code on the item, and gem.unchecked where heldToLine is false, then returns: no package, version or file row (Q-GEMS-42 stands). The builder checks that an inspection without a package makes the core write no row; if the core needs a name, it is the path's one reading.
- **Where:** internal/formats/rubygems/names/names.go; gemver/platform.go; gemfile/yaml.go; routes.go, handlers_local.go, handlers_remote.go, spec.go, specs.go, delete.go, copy.go, signatures.go, remote.go, virtual.go, push.go, deploy.go, format.go, hooks.go, hooks_remote.go, build.go; rows/rows.go; mem_test.go and the tests that set OriginalPlatform; internal/formatdata/rubygems/store.go; internal/meta/postgres/queries/rubygems.sql with the generated code, a new migration under internal/meta/postgres/migrations
- **Tests:**
  - All unit, bytes to a few hundred bytes, together under 0.3 s; no new integration test and no end-to-end case; no CI leg gains a measurable second.
  - rubygems/names, microseconds: a table with one reading each (sorbet-static-0.5.1-universal-darwin-20, x-1.0-x86_64-darwin-19, oldgem-0.9.1-x86-mswin32-60, foo-2-1.0-java, http-2-next-1.0.3, foo-2-1.0, nokogiri-1.19.7-x86_64-linux-gnu); the present two-readings assertion is replaced; a gem named foo-1.0-universal-darwin in version 20 does not read back. The fuzz target FuzzR_GEMS_002_ParsePaths also asserts that a reading written back as a path reads as itself.
  - rubygems/gemver, microseconds: 1.0-java and 1.0-darwin are refused; every platform of the existing table still passes.
  - rubygems, microseconds: Classify of gems/sorbet-static-0.5.1-universal-darwin-20.gem, of its .rz and of its attestations names the package sorbet-static and the version 0.5.1.
  - rubygems with the kit's in-memory remote, milliseconds: a delivery rule that blocks the gem refuses its universal-darwin-20 file on the first fetch; a push of a gem whose name does not read back answers 422; a fill of one answers 502 and stores nothing.
  - rubygems/gemfile, microseconds: platform i686-linux keeps i686-linux as its original; platform ruby with the member x86_64-linux, a member with a slash, a !binary member and the platform 'x86-/../linux' give the gem's platform.
  - rubygems, milliseconds: a gem of platform i686-linux is listed in specs.4.8.gz as x86-linux, and the .rz path built from that tuple answers 200.
  - rubygems, milliseconds, extending TestR_GEMS_015_ARemoteGemIsRecordedWithItsUpstreamLine (which today asserts a nil inspection for 'not a gem'): the same bytes filled without a held digest carry gem.unread and gem.unchecked, filled with a verified SHA-256 only gem.unread; neither writes a row.
- **Gate:** conventions, postgres, rubygemslocal, rubygemsremote, rubygemsvirtual, files
- **Docs:** docs/spec/formats/rubygems.md: R-GEMS-002 (one reading of a path), R-GEMS-003 (a platform starts with a letter; a gem's full name reads back), R-GEMS-004 (what is kept of original_platform), R-GEMS-006 (a tuple names the served platform, and where that differs from Gem::Indexer), R-GEMS-017 and Q-GEMS-42 (the unread gem's marks), H-4239 (names the unread case), a new decision block for the one reading with the options and the count of rubygems.org, and one new gap under the page's gaps: a gem whose name ends in a version and a platform can be neither stored nor proxied. docs/decisions.md (the index); docs/developer/rubygems.md (the table of rubygems_files without the column, names, the fill); docs/manual/formats/rubygems.md (one sentence each: the two properties of a remote's gem, and the refused names).
- **Depends on / collides with, by its decider:** Not side by side with any package that changes the format. After SRF-OWN-1 (rubygems/copy.go, hooks.go; built, landing) and SRF-GEMSIDX-1 (rubygems/build.go, handlers_remote.go, index/index.go). SRF-DECODE-2 (rubygems/remote.go, held.go, catalogue.go, hooks_remote.go) and SRF-TEXT-2 (rubygems/push.go, hooks_remote.go, queries/rubygems.sql) change other functions of the same files: this package should land before them, since SR-198 lets a delivery rule be passed, and whichever lands second rebases. SRF-FILES-1 shares the gate area files, no file. The migration number is taken at landing.
- **What a user or administrator notices:** Delivery rules, allow-lists and per-gem permissions act on the right gem for platform files with an OS version, from the first fetch of a remote and in the raw files view. The specs files list each file under the platform it is served by, so gem fetch finds gems with an old platform spelling. A gem a remote could not read carries gem.unread, and gem.unchecked where nothing held it. A gem whose name ends in a version and a platform, or whose platform starts with a digit, is refused with a sentence.
- **Shares files with** (not built side by side): SRF-TEXT-2
- **Settled across the groups (this holds where it differs from the points above):** No merge. Its mark gem.unread with the reader's code is the mark settled for every format (SRL-COPYMARK-1). Its decider wants it before SRF-DECODE-2 and SRF-TEXT-2, which change other functions of the same files: SR-198 lets a reader fetch what a delivery rule blocks.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-198** (holds differently): A RubyGems full name with two readings is decided on a gem the file may not belong to

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | a: one reading per path | Two rules in the leaf packages. (1) gemver.ParsePlatform refuses a platform whose first part is itself a version (1.0-java); no platform known to me starts that way. (2) names.ParseFull returns one reading, the shortest name whose rest is a version and a platform. A gem whose own full name does not read back to its name, version and platform is refused where it enters: 422 on push, deploy and copy, 502 upstream_package_mismatch on a fill. gemReading, heldReading and the loops over readings in spec.go, delete.go, copy.go, remote.go and virtual.go go away; Classify, the routes and /files/ are right without a database read. | Delivery rules, grants and downloads work for darwin-20 style files. A push of a gem named like 'foo-1.0-universal-darwin', or with a platform like 1.0-java, is refused with a sentence. | Closes it at the root for every caller of Classify, removes code and one database round trip, and spares the upstream a wrong info request. | A gem really named like the odd case cannot be stored. Touches about eight files of the format. |
  | b: decide by the stored row | The report's second half: route and Classify look the path up in the rows. | Right for stored files only. | No name is refused. | Classify is pure and has no port, and on a remote's first fetch there is no row, which is where the rule is bypassed. |
  | c: refuse a push with more than one reading | The report's first half. | Every platform gem with an OS version in its platform is refused on push. | One line. | Refuses what gem build and gem push really send, and does nothing for remotes. |

  **Chosen:** SRL-GEMS-1, option (a) with one change: the rule of point 2 is 'a platform starts with an ASCII letter', which is
  simpler than 'its first part is no version' and contains it. (1) names.ParseFull returns one reading: the shortest valid name
  whose rest is a version written as RubyGems writes it and, after it, no platform or a valid one. (2) gemver's platform rule
  refuses a platform that does not start with a letter, so foo-2-1.0-java reads as the gem foo-2. (3) A gem whose own full name
  does not read back to its name, version and platform is refused where it enters: 422 on push, deploy, upload and Inspect, 502
  upstream_package_mismatch and not stored on a remote's fill. (4) gemReading, heldReading and every loop over readings go;
  routes, Classify and /files/ decide on the one reading without a database read.

  **Why:** It is the only option that makes Classify right, which is pure and is what the core's delivery rules, the populate
  coordinate and /files/ decide on, also on a remote's first fetch where no row exists. It leaves less code and one database
  round trip less. What it refuses, a gem whose name ends in a version and a platform, or a platform that starts with a digit,
  is nothing gem build produces for a real gem as far as read; the builder counts the full names of rubygems.org once and writes
  the number into the decision block. The restriction is a naming rule that follows from the file layout, not a product choice.

  **Checked in the code by the decider:** Read names/names.go, gemver/platform.go, routes.go, handlers_local.go,
  handlers_remote.go, spec.go, delete.go, copy.go, remote.go (BeforeArtifact), format.go (Inspect), hooks_remote.go and
  internal/formathost/remote.go request(). ParseFull walks the '-' from the end, so its first reading is the longest name. I
  traced sorbet-static-0.5.1-universal-darwin-20: the first reading is the pure gem 'sorbet-static-0.5.1-universal-darwin' in
  version 20, because the name rule admits digits and dots and '20' is a version RubyGems writes as it stands; the same holds
  for x86_64-darwin-19 and x86-mswin32-60 (the gemfile test's own fixture is oldgem-0.9.1-x86-mswin32-60). matchFull and
  Classify take fs[0]. request() of formathost/remote.go puts Classify's package into the engine's request and into
  preq.Undelivered, and handleRemoteFile decides Authorize and formats.Undelivered on gemReading's result, which corrects the
  name only when the repository already holds a gem row of the right name. So the pre-assessment is right and the finding is
  wider than reported: no odd platform is needed. I also traced '1.0-java' through NewPlatform: cpu '1.0', os 'java', written
  back as '1.0-java', so ParsePlatform accepts it and the reported case holds too. The report's own fix (refuse a push whose
  name has two readings) would refuse what gem push really sends. Not verified: how many gems of rubygems.org carry an OS
  version in the platform (libv8 and sorbet-static do, from memory), and whether a remote writes a gem row when it stores an
  info file.

  **SR-201** (holds differently): RubyGems takes original_platform from the specification unchecked and writes it into the specs files

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | a: the index names the file; the original stays in the .rz, held to the platform's characters | specsTuples writes the file's platform, the one its .gem and .rz are served under. The column original_platform goes from rubygems_files (a new migration), the rows and the fingerprint. readPlatform keeps the member for the .rz only when RubyGems' mapping of it gives the gem's platform and it holds only ASCII letters, digits, '.', '_' and '-'; otherwise the platform as written stands. | gem fetch and gem install find legacy-spelled gems. The three specs files list x86-mswin32 where they listed mswin32. The .rz of every gem RubyGems 4 builds stays byte-equal. | One platform names a file everywhere (path, compact index, classic index), so no publisher's string can point elsewhere. Fixes a real client failure too, and there is one column less. | Differs from Gem::Indexer, which lists the original spelling; a migration for a small finding. |
  | b: check the member only | readPlatform refuses, or ignores, a member that does not map to the platform or breaks the character rule. The specs files keep listing it. | A crafted value no longer reaches the index. | A few lines, no migration. | Honest legacy spellings stay listed under a name that answers 404. |
  | c: ignore the member | The report's first proposal: the original platform is always the platform as written. | A gem RubyGems 4 built for mswin32 gets an .rz that differs from Ruby's. | The smallest change. | Rests on the old RubyGems and breaks R-GEMS-006's byte equality for such gems. |

  **Chosen:** SRL-GEMS-1, option (a) with the rule widened to the platform as written: (1) the three specs files list each file
  under the platform its .gem and .rz are served by; the column original_platform leaves rubygems_files, the rows and the
  build's fingerprint. (2) The specification keeps an original platform for the .rz alone: the member original_platform, else
  the platform as written, each only when it holds nothing but ASCII letters, digits, '.', '_' and '-' and RubyGems' mapping of
  it gives the gem's platform; otherwise the gem's platform. No gem is refused for it.

  **Why:** The flaw is that an index names a file by another string than the one it is served under. Listing the served name
  closes the crafted case, including the path characters a client would join into its cache path, and the honest legacy
  spellings together, and removes a column. Checking the member alone leaves the raw platform open and leaves honest gems listed
  under a name that answers 404.

  **Checked in the code by the decider:** Read gemfile/yaml.go (readPlatform, platform, str), specs.go, build.go:175 and :806,
  hooks.go:88, hooks_remote.go:115, the queries and migration 00313, and RubyGems 4 as installed (Homebrew Ruby 4.0.6:
  specification.rb yaml_initialize, platform=, name_tuple, original_name; name_tuple.rb; source.rb fetch_spec). The
  pre-assessment is right on both corrections of the report: yaml_initialize sets original_platform as written
  (instance_variable_set), and the client builds quick/Marshal.4.8/<name>-<version>-<tuple platform>.gemspec.rz from the tuple,
  while Quader serves the .rz only under the mapped platform, so an honest gem built for mswin32 or i686-darwin8 (both in
  gemfile_test.go) is listed under a name that answers 404. One thing it missed: the platform as written is not held to the
  platform's characters either. readPlatform checks only the mapped string, and NewPlatform's os patterns are not anchored, so
  'platform: x86-/../linux' maps to x86-linux, passes ParsePlatform, and the raw text becomes OriginalPlatform and the tuple's
  platform with no original_platform member at all. The report's fix (ignore the member) and the pre-assessment's option (b)
  would therefore not close it. build.go:806 already lists the mapped platform for a remote's entries that come from info lines,
  so today a built index is not even uniform. Read, not run.

  **SR-202** (holds as reported): RubyGems remote stores a .gem its reader refused and no checksum held, with no row and no mark

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | a: mark it | InspectFill returns a payload with the reader's code for a .gem it cannot read. commitFill sets gem.unread to that code on the item, and gem.unchecked as well where heldToLine is false, then stops as today. R-GEMS-017 and Q-GEMS-42 say so, and H-4239 names the unread case. | The download works as today. The file's properties show that it was not read and not checked, and both can be searched for. | Restores the invariant the page states, follows pub, and keeps an old private gem behind a static server installable (Q-GEMS-42 chose that server to stay usable). | The bytes are still served. The mark sits on the file, not on a version. |
  | b: refuse a file that is unread and unchecked | commitFill answers 502 with a sentence of Quader's own and stores nothing when nothing read the file and nothing held it. | An old gem of a static gem server that Quader's strict reader refuses cannot be installed through Quader, and the user has no way around it. The leading client's streamed answer is cut. | No unexamined bytes in the cache; the literal reason of Q-GEMS-42 ('while the checksum held it'). | Stops no attacker, who serves a readable gem instead, and refuses what gem itself may install. A new failure to word under the rule that a failed download says why. |
  | c: a version row from the path, as pub does | An unread .gem also gets its package, version and a minimal row, taken from the path. | The version appears in the screens, the clean-up and the inventory. | The most complete visibility. | There is no specification to fill the row, so .rz, facts and the held line would need special cases; Q-GEMS-42 decided against a row. |

  **Chosen:** SRL-GEMS-1, option (a): InspectFill returns a payload with the reader's code for a .gem it cannot read; commitFill
  sets the property gem.unread to that code on the stored item and gem.unchecked as well where heldToLine is false, then stops
  as today: no package, version or file row. R-GEMS-017 and Q-GEMS-42 say so and H-4239 names the unread case.

  **Why:** What is lost is the mark, not the storing: a hostile upstream can as well serve a readable gem, which is stored
  unchecked with its mark. Refusing would stop no attacker and would take away a gem that the gem client itself installs from a
  static gem server. The mark costs a few lines and restores the invariant the page states.

  **Checked in the code by the decider:** Read hooks_remote.go, remote.go BeforeArtifact, internal/formathost/remote.go
  InspectFill and pub/fill.go, and R-GEMS-017, Q-GEMS-42 and H-4239 of docs/spec/formats/rubygems.md. InspectFill returns nil,
  nil for every Unprocessable refusal of gemfile.Read; commitFill returns at once for a nil inspection, before heldToLine and
  gem.unchecked; BeforeArtifact announces no digest when no info file exists or the line names none. So a file held to nothing
  and read by nothing is stored and served with no mark, while R-GEMS-017 says gem.unchecked is absent exactly when the fill was
  held to a SHA-256. Q-GEMS-42 is a decision of the development agent, not of the owner, and its option (c), refusing an unread
  gem, was rejected there because an old public gem could no longer be installed. The pre-assessment is right. One detail it
  states too broadly: pub marks an unread archive only when the listing names it (fill.go:120 returns without a mark otherwise).


### SRL-HEXMEM-1: Reading a Hex registry file counts against a replica's memory by what it unpacks to, not by its compressed size.

- **Findings:** SR-200
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  - Rule: a read of an upstream's registry file charges the memory guard what it holds while it holds it, through the meter SRF-MEM-1 built (workmem.NewMeter, Add, Release).
  1. The fetched file is charged at its size before PrepareFill reads it into memory; the other four readers charge the document they were handed.
  2. The inflated bytes are charged while registry.Gunzip produces them, by the room its buffer grows to, before each piece is appended: a refusal of the guard ends the inflate. This is the part that runs before any signature is checked.
  3. A decode that returns a whole message (DecodePackage, and the Signed frame) charges 64 bytes per field it takes from its budget of Limits.Values plus the bytes it copies. A walk that hands entries on one by one (EachName) charges nothing per entry; what its caller keeps is the caller's, as the catalogue's list already counts. Decision: 64 bytes is a constant, no setting; the builder checks once with a synthetic package of 10,000 releases that the charge is not below the live heap of the decoded value and raises the constant if it is, with the figures in the decision block.
  4. The meter reaches the leaf through registry.Limits (nil charges nothing), so the leaf's function signatures stay; the key lists (64 KiB) are read without one. Step of the meter: 256 KiB.
  5. decodeCost and its five uses go (remote.go, mirror.go twice, catalogue.go, probe_hint.go). Each reader releases the meter where it released its charge before; a fill's rows and the catalogue's kept list are what remains and are small.
  6. A refusal out of PrepareFill is SRF-MEM-1's: 503 with Retry-After, not the upstream's failure.
- **Where:** internal/formats/hex/registry/registry.go (Limits, Gunzip), wire.go (reader), signed.go (OpenRSA, Unpack), keylists.go (Open), messages.go (the decode functions); internal/formats/hex/remote.go, verify.go, mirror.go, catalogue.go, probe_hint.go
- **Tests:**
  - All unit, with a recording charger (workmem.With); no CI leg gains a measurable second.
  - hex/registry, milliseconds: with Limits.Bytes lowered to 1 MiB, a gzip stream of about 1 KiB that inflates to 1 MiB is charged at least what it inflated; a charger with 64 KiB of room refuses it, and Gunzip returns that refusal without the output. A package of 1,000 tiny releases charges at least 64 bytes per field.
  - hex, milliseconds, the kit's fixture of a package of a few KB: PrepareFill charges under 1 MiB and has given everything back when it returns; a charger without room makes it return the guard's refusal.
- **Gate:** conventions, hexremote, hexvirtual, mirror
- **Docs:** docs/spec/formats/hex.md: R-HEX-016 (what a read charges), Q-HEX-46 (the bounds stay; the charge follows what is read), the derived figure of the table near line 703 (the guard's charge for a page of names), a short decision block with the per-field constant and its check; docs/developer/hex.md (how the registry reader charges, pointing at docs/developer/formats.md).
- **Depends on / collides with, by its decider:** After SRF-MEM-1 has landed (internal/workmem: the meter; internal/proxy and internal/httpserver/memory.go: the flight's ticket, without which a fill's charge counts nothing). It is built in its worktree as bc926b1c65 and changes no file under internal/formats/hex. No collision with another package of the plan.
- **What a user or administrator notices:** None in normal use. When a replica's memory is taken, a read of a Hex registry file waits and then answers 503 with Retry-After.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-200** (holds as reported): Hex remote charges the memory guard by the compressed size of a registry file

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | a: the reader charges what it builds, through SRF-MEM-1's meter | The registry package's Gunzip adds to the meter as the output grows, and its decoder adds a fixed number of bytes per field it takes from its budget. decodeCost and its five uses go away; the meter lives as long as the decoded file is used. | None in normal use: a package of 2 KB costs a few KB. When memory is taken the fill answers 503 with Retry-After, as SRF-MEM-1 defines. | The plan's own rule ('a meter replaces every charge computed from the compressed size'). Exact for small and large files, one place instead of five. | Needs SRF-MEM-1 first. |
  | b: a flat charge at the bounds | decodeCost returns twice 16 MiB plus the fields' bound times a size per field, as the report sketches. | Every read of a 2 KB package reserves well over 100 MiB; on a small replica mirror passes and parallel requests wait or answer 503 for nothing. | One line, possible today. | Punishes every real package for a case that never occurs, and it still counts nothing in a fill until SRF-MEM-1. |

  **Chosen:** SRL-HEX-1, a package of its own that lands after SRF-MEM-1 and uses its meter, the pre-assessment's option (a):
  the reader charges what it holds. The fetched file is charged at its size before it is read into memory; the inflated bytes
  are charged while Gunzip produces them, so a refusal of the guard ends the inflate; a decode that returns a whole message
  charges 64 bytes per field it takes from its budget plus the bytes it copies; a walk that hands entries on one by one
  (EachName) charges nothing per entry. decodeCost and its five uses go away.

  **Why:** A flat charge at the bounds would reserve well over 100 MiB for every 2 KB package and still count nothing in a fill
  before SRF-MEM-1. With the meter the charge is exact for small and large files and stands in one place instead of five.

  **Checked in the code by the decider:** Read internal/formats/hex/remote.go, mirror.go, catalogue.go, probe_hint.go,
  verify.go, registry/registry.go, registry/signed.go and registry/wire.go. decodeCost is min(64*size, 3*MaxDocumentBytes) of
  the compressed size and is charged at five places (remote.go:241, mirror.go:124 and :166, catalogue.go:117,
  probe_hint.go:177). registry.Gunzip inflates to lim.Bytes (16 MiB) with untrusted.ReadAll before any signature check (OpenRSA
  and KeyLists.Open both gunzip first). Today a fill's charge counts nothing: wire_proxy_engine.go:61 detaches a flight with
  httpserver.WithoutTicket. One point of the pre-assessment is out of date: SRF-MEM-1 is already built (commit bc926b1c65 in the
  worktree agent-af07c926d714b9a50, 'what a remote reads while it fills its cache counts against the replica's memory', not yet
  in landing-sr). It brings workmem.NewMeter(ctx, step), Add(n) and Release() and the flight's ticket, and its diff changes no
  file under internal/formats/hex. So a rider is too late.


## Not fixed by a change of its own

### SR-199: ride

**Landed:** 2026-12-23, with SRF-VSX-1; the report's row names the change.

VS Code extension REST search and query panic on an offset near the largest integer (holds as reported).

**Chosen:** SRF-VSX-1 (two-readers-disagree.md, queue 25, not started; it works in the same format and already gates vsxlocal
and conventions). It adds: both calls pass math.MaxInt32 as the bound bounded() already supports, and the special case -1 for
'no bound' leaves bounded(); a larger offset answers 400 'offset: parameter must not exceed 2147483647', the wording size
already has. Tests, unit in internal/formats/vsx, microseconds, in the table of TestR_VSX_010_TheParametersOfAQueryAreOpenVSXs
and its counterpart of the search: offset 9223372036854775807 and 2147483648 answer 400; 2147483647 with size 18 answers an
empty page with the total. Its gate gains vsxvirtual; R-VSX-010 gets the bound in one clause. If SRF-VSX-1 is taken before this
reaches its brief, it is an S package of its own (SRL-VSX-1, gate vsxlocal and vsxvirtual, no collision: SRF-VSX-1 changes
vsix/vsix.go and untrusted/zip.go).

**Why:** One value at two places, checked where the parameter is read; no helper for a value no client sends, and the number is
no longer passed on to a remote member's upstream either. A package and a gate of its own for two lines of log-noise would cost
more than the finding.

**Checked in the code by the decider:** Read internal/formats/vsx/restquery.go, restsearch.go, localsearch.go and
virtualsearch.go. restsearch.go:77 and restquery.go:184 read offset with bounded(q, "offset", 0, -1), where -1 means no upper
bound; localsearch.go:153 and restquery.go:296 cut xs[min(offset, n):min(offset+size, n)], whose sum wraps negative for an
offset within size of the largest int, so the slice panics, also on an empty list. virtualsearch.go:164-165 adds the same
values. The gallery's offset (localsearch.go:117) is a page number times a size of at most 100 and safe on 64 bit. The
pre-assessment is right. Not verified: that Open VSX reads offset as a 32-bit integer (from memory: a Spring int parameter,
which answers 400 for a larger value).

## Notes

The decider: Read only: nothing was built, run or measured; cost figures are calculated from the loops. Where the pre-assessment
was wrong or incomplete: - SR-200: a rider of SRF-MEM-1 is too late. That package is built (bc926b1c65, worktree
agent-af07c926d714b9a50, not yet in landing-sr) and its diff has no Hex file. SR-200 is therefore SRL-HEX-1, after it. - SR-201:
the platform as written is unchecked for characters too, not only the member original_platform. NewPlatform's os patterns are
not anchored, so 'platform: x86-/../linux' maps to x86-linux and its raw text reaches the specs files today. The report's fix
and option (b) would not have closed it; the chosen fix does, because the index no longer lists that string at all. - SR-197:
the calculated cost is rather 10 to 20 million comparisons per reference than 5 million. The verdict does not change. - SR-202:
pub marks an unread archive only when the listing names it, not in every case. SR-198 is more than a Low: real platform names
with an OS version trigger it, a delivery rule that blocks a gem does not hit on a remote's first fetch, and an allow-list
refuses an allowed gem's file. SRL-GEMS-1 should be built early, after SRF-OWN-1 and SRF-GEMSIDX-1 and before SRF-DECODE-2 and
SRF-TEXT-2. SR-199 rides with SRF-VSX-1, which no worktree has started. If that package is taken before the rider reaches its
brief, SR-199 is an S package of its own (SRL-VSX-1, gate vsxlocal and vsxvirtual). Not verified: - How many full names of
rubygems.org do not read back under the one-reading rule; the builder of SRL-GEMS-1 counts them once and reports before landing
if a gem in common use is among them. - That Open VSX reads the offset as a 32-bit integer (from memory). - Whether a remote
writes a gem row when it stores an info file; the fix does not depend on it. No finding needs the product owner: Q-GEMS-42 is a
decision of the development agent and stays as it is, and the names SRL-GEMS-1 refuses are a consequence of the file layout.

The first reader: Read only: nothing was built, run or measured. Cost figures are calculated from the loops. For the decider: -
SR-198 is more than its report says. Real platform names with an OS version (universal-darwin-20, x86_64-darwin-19,
x86-mswin32-60) already trigger it: the first fetch from a remote skips a delivery rule that blocks the gem, and an allow-list
refuses an allowed gem's file. The report's proposed push refusal would reject such gems. I would treat it above Low. - SR-201:
the report's memory of yaml_initialize matches RubyGems of Ruby 2.6, not the current one. I read both sources installed on this
machine (macOS system Ruby 2.6 and Homebrew Ruby 4.0.6). Its proposal to ignore the member would change the .rz of honest gems.
- SR-200: until SRF-MEM-1 lands, the charge in PrepareFill counts nothing at all. Not verified: - How often rubygems.org serves
files with an OS version in the platform (from memory). - That Open VSX reads the offset as a 32-bit integer (from memory). -
What gem does on Windows with a tuple whose platform holds path characters. No finding needs the product owner.
