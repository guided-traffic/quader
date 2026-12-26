# Security fixes · Work that grows faster than its input, and a RubyGems index build that stops itself

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


Read at main `5b419c7bc1` to `089f8c4ae3` (only plan pages changed between the two). Nothing was built or run: every run time and
every size below is computed or estimated, and marked so where it decides something.

## Verdicts

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-024 (Medium) | holds | `internal/formats/terraform/remote_modules.go:213-228`, `remote_module_handlers.go:55-63`, `mirror_handlers.go:154-190`, `virtual_mirror.go:79-90`, `virtual.go:292` | `parseModuleVersions`, `remoteList`, `mirrorIndex` and `virtualMirrorIndex` search the list built so far for every entry. The only bound is 16 MiB of document. `remoteList` is shared, so a virtual repository's merge pays too. The correct sibling stands in the same package: `parseUpstreamVersions` (`mirror_docs.go:40`) keeps a `seen` map |
| SR-055 (Medium) | holds | `internal/formats/pypi/remote.go:314-341`, `handlers_remote.go:65-82`, `handlers_local.go:158`, `index/parse.go:71-105`, `:129-165` | `upstreamPage` looks file names up in a map and versions in a list. `withHeld` searches all files per held file. No reader bounds the number of files; 64 MiB of page is the only bound, and the stored page is parsed again at each read, each file fetch and each virtual merge |
| SR-025 (Medium) | holds | `internal/formats/ansible/docgen/fragments.go:106-150`, `docgen.go:409-447`, `shape.go:18` | A fragment is merged once per time it is named, and notes and see-also are copied and appended each time. The 1 MiB bound of an entry (`Limits.Entry`) is compared after the merge and after `json.Marshal`. Neighbour: many different large fragments named by each of up to 5,000 entries cost the same way without any repetition |
| SR-026 (Medium) | holds, with two neighbours the report does not name | `internal/formats/ansible/docgen/changelog.go:534-550`, `:199-204`, `shape.go:39-46`, `:79` | `bareURL` counts all parentheses twice per character it strips. New: `validPrefix` (`:199`) validates the whole prefix again for each byte it drops; a `CHANGELOG.md` or `.rst` over 4 MiB with an invalid byte near its start costs megabytes times millions, because `over` skips the UTF-8 refusal at `:170`. New: `parseYAMLWithin` and `parseYAMLExpanded` build the whole node tree before they count nodes |
| SR-042 (Medium) | holds, plus memory | `internal/formats/conan/archive/archive.go:148-250`, `internal/formats/untrusted/tar.go:230-300` | `resolve` hashes every leading folder of the path in each of 40 rounds, per link, and `linked` never looks at its context. Not in the report: link targets (up to 4 KiB each) are counted against no bound, so a pass can keep some 400 MB of them; `maxNameTotal` counts entry names only |
| SR-044 (Medium) | holds differently | `internal/formats/rubygems/build.go:636-656`, `:667-676`, `:813-823`, `:226-236`; `handlers_built.go:285-312` | It breaks earlier than reported. From 1 MiB of one field on, `parseEntries` returns nothing without an error (it reads through `ParseVersionsLine`, bound 1 MiB): the name reads back empty, a filtered caller loses it, and the next tail is applied to nothing. From 2 MiB of the line on, every run fails as reported, and only a reindex gets past the read, which then writes the same line again |
| SR-045 (Medium) | holds, plus one neighbour | `internal/formats/rubygems/index/index.go:161-191`, `build.go:436-440`, `:553-567`, `:606-617`, `:749-768` | `Fold`, `appendLine` and `serve` are quadratic in the entries of one name; `readTail` has no byte bound (`readAll` has 64 MiB). New: `versionsLines` ignores the scanner's error, so one upstream line over 1 MiB silently ends the reading while the cursor moves to the end of the file: every gem after that line is missing until a whole read |
| SR-219 (Low, rider) | holds | `internal/formats/go/handlers_remote.go:212`, `:225-234`, `virtual.go:174` | 1 MiB of list bounds it; same shape |
| SR-220 (Low, rider) | holds | `internal/formats/conan/mirror.go:96-100`, `internal/formats/cran/mirror.go:103-109` | Same shape; the CRAN index is already bounded at 200,000 entries |
| SR-221 (Low, rider) | holds | `internal/formats/deb/coordinates.go:19-54` | The count (32) is compared after the loop |
| SR-218 (Low, rider) | holds | `internal/formats/terraform/mirror_docs.go:40-44`, `remote_modules.go:213-217`, `virtual.go:160-175`; `internal/formats/ansible/remote_docs.go:150-161`, `:260-271` | Plain `json.Unmarshal`, no count of values. The report's wider arch test is not taken (see Not planned) |
| SR-246 (Low, rider) | holds | `internal/formats/pypi/index/parse.go:94`, `:108-118`, `:186-187` | The yank reason is passed on as sent |
| SR-304 (Info, rider) | holds | `internal/formats/rubygems/handlers_remote.go:275-279` | `viewLine` returns a line it cannot read as it came |
| SR-109 (Low, narrowed) | holds for the PyPI half | `internal/formats/pypi/remote.go:204-229` | Up to three URL-map statements per listed file, no count bound. The npm half was not read here |

## Packages

### SRF-ANSDOC-1: The documentation and the changelog of an Ansible collection take time in proportion to their size, whatever the archive writes

- **Findings:** SR-025, SR-026 (riders: none)
- **Size:** S (up to half a day): four functions of one package, each with a ready test pattern beside it
- **What is built:** the rule that holds afterwards: what the generator does for an entry is bounded before it is done, by the bounds
  the entry and the version already have.
  1. **A fragment is merged once per entry.** `fragmentOf` also returns the key it resolves (`name\x00attr`), and `mergeFragments`
     keeps the keys it merged: `ns.coll.name` and `ns.coll.name.documentation` are the same fragment. A repeated name is dropped from
     `extends_documentation_fragment` like a merged one.
  2. **A merge is refused before it is made.** `readFragment` records the size of the shaped fragment once (the length of its JSON).
     `mergeFragments` adds sizes up and stops where the sum of an entry passes `Limits.Entry` (1 MiB) or the sum of a version passes
     `Limits.BytesPerVersion` (16 MiB): an entry or a version past these is never stored with its documentation anyway. A fragment not
     merged stays listed, with the existing warning `docs_fragment_not_read` and a message naming the bound. No new constant.
  3. **`bareURL` counts the parentheses once** and lowers the count as it strips; the rest of `mdInline`, `backquoted`, `roleAt` and
     `codeSpan` was read and is linear once this holds.
  4. **`validPrefix` in one pass**: walk with `utf8.DecodeRune` to the first invalid rune and cut there.
  5. **The tree is refused before it is built**: `parseYAMLWithin` and `parseYAMLExpanded` compare `yamlscan.Indicators` with twice
     their node bound first. The correct sibling is `internal/formats/rubygems/gemfile/yaml.go:64-68`.
  6. `docgen.Version` 6 to 7: its comment asks for it with every change of what the generator makes of a source.
- **Decisions:**

  | How a repeated fragment reads | Strengths | Weaknesses |
  |---|---|---|
  | (a) Merged once per entry **(recommended)** | Closes the finding at its cause; no reader wants the same note twice; options, attributes and requirements already merge as a set | Differs from ansible-doc for a name written twice, where it appends the notes twice |
  | (b) Merged each time, only the size bound of point 2 | Same as ansible-doc | A 5 KiB fragment named 200 times fills the entry's bound with repetitions |
  | (c) Refuse the entry | Simplest | A harmless slip of an author costs the whole page |

  | How prose is told from nodes (point 5) | Strengths | Weaknesses |
  |---|---|---|
  | (a) Refuse above twice the node bound **(recommended)** | Every node but the root begins at an indicator; 40,000 indicators in the 512 KiB of a literal is one per 13 bytes, which is no prose. The tree stays below about 30 MB for a literal and 150 MB for a changelog [computed] | A second number to explain |
  | (b) Refuse above the node bound, as RubyGems does | One number | Commas of prose count: a long real changelog comes near it |
  | (c) Leave it, the byte bound holds | Nothing to do | 4 MiB of changelog can become more than a million nodes, some hundred megabytes [computed], outside the ingest bound of R-ARCH-028 |

  A context parameter on `Build`: not taken. After points 1 to 5 the generator's work is bounded by bytes, and its three callers
  would change for nothing.
- **Where:** `internal/formats/ansible/docgen/fragments.go` (`fragmentOf`, `readFragment`, `mergeFragments`), `changelog.go`
  (`bareURL`, `validPrefix`), `shape.go` (`parseYAMLWithin`, `parseYAMLExpanded`), `docgen.go` (`Version`)
- **Tests:** all unit, in `docgen`, next to `changelog_cost_test.go` and `growth_test.go`:
  - one fragment of 50 notes named 200 times gives 50 notes; the two spellings of one fragment merge once. Under 5 KB, under 10 ms
  - with `Limits.Entry` lowered to 4 KiB, a second fragment stays listed with the warning. Under 10 KB, under 10 ms
  - `growth` over `mdInline` of a URL with trailing parentheses, and over `validPrefix` with an invalid byte early. 16 KB and
    128 KB, some 10 ms each
  - `parseYAMLWithin` refuses an over-dense text without a tree (bound lowered). Under 5 KB, under 5 ms

  Every CI leg gains nothing but the unit step, well under a second.
- **Gate:** `ansiblelocal`, `ansibleremote`, `conventions`
- **Docs:** `docs/spec/formats/ansible.md`: R-ANS-051 ("Several fragments merge in the order named" gains "each once" and the
  bound), R-ANS-053, the bounds table of R-ANS-031, a new decision block beside Q-ANS-96 (next free number today: Q-ANS-173).
  `docs/security/untrusted-markup.md:74` says the changelog's conversion is linear, about 70 ms: false today, true after the
  package. `docs/security/ansible-documentation.md`, rows 3a, 3b and 4. `docs/developer/ansible-docs.md`. Gap H-891
  (`docs/spec/formats/ansible.md`; parked with the owner as #120 then): left as it is; GAP-99 closed it on 2026-12-26.
- **Depends on / collides with:** no shared file with another package of this group. SR-020's package (another group) uses the same
  `yamlscan` approach in `internal/formats/rpm`: same mechanism, no shared file. SR-120 and SR-124 are Ansible findings in other files
  (`collection/archive.go`, `roles.go`). None with SR-001, SR-002, SR-003-004 or KEY-LIST.
- **For the owner:** none

### SRF-GEMSIDX-1: The index of a RubyGems repository keeps being built, whatever number of versions a remote lists for one gem

- **Findings:** SR-044, SR-045 (riders: SR-304)
- **Size:** M (up to a day): one format, but the state's writer, both of its readers and the fold change together
- **What is built:** the rule that holds afterwards: the build never writes a line that a reader of it refuses, and a run costs in
  proportion to what its members list.
  1. **A name takes as many lines as it needs.** `stateOf` cuts a name's `raw` and `entries` into several state lines where either
     passes about 256 KiB of text, each but the last marked `more`. The build's own `versions` is cut the same way, each line with the
     name's MD5: several lines of one gem are what that file is made of, a client folds them, and a Quader remote that reads this
     repository stays below its own 1 MiB per line.
  2. **One reader of the state**, used by the job (`readServed`) and by `serveBuiltFiltered`, reads it with a `json.Decoder` and
     without a bound per line: the bytes are Quader's own. `parseEntries` splits the list itself instead of going through
     `ParseVersionsLine`. State files that fail today read again, so no reindex and no migration is needed.
  3. **`serveBuiltFiltered` writes the pieces as they come**: every piece that is marked `more`, and every piece after one the view cut,
     carries `zeroMD5`; the last carries the real one only when nothing was left out. `names` lists a name once. The handler holds one
     piece, not one name.
  4. **A state whose content does not read is no old build**: the run goes on as a reindex does, whole. An error of the store or the
     end of the context still ends the run.
  5. **Linear work.** `Fold` keeps the place of each version and platform in a map, marks a removed entry and compacts once at the end
     (an entry added again moves to the end, as today). `appendLine` and `serve` compare through sets.
  6. **Bounds for what a remote member lists**, since a job charges no work memory: `readTail` gets the 64 MiB that `readAll` has, and
     both refuse more than 5,000,000 entries of one file, with today's refusal ("larger than the most a build reads"); the old build
     stays served. The context is read every few thousand lines and names.
  7. **One line reader for an upstream's `versions`** (`versionsLines`, `serveFiltered`): a line over 1 MiB is skipped to its end and
     the rest is read, instead of ending the file there.
  8. **`viewLine` leaves out a line it cannot read** (SR-304): the caller's view cannot be applied to it.
- **Decisions:**

  | A name with very many versions | Strengths | Weaknesses |
  |---|---|---|
  | (a) Several lines per name **(recommended)** | Writer and reader agree by construction; nothing is lost; the filtered handler's memory falls instead of growing; the format's own way of growing | The filtered handler has to carry the MD5 rule of point 3 |
  | (b) Raise or drop the reader's bound only | Two lines | A filtered request holds a whole name, up to twice 64 MiB, uncharged; a downstream Quader remote drops the line |
  | (c) A bound of entries per name; past it the member holds the name and nobody serves it | Small memory | A gem disappears for users; the "held but not served" state has to be stored too, or a later member would answer for the name (name confusion) |
  | (d) The run fails | Smallest | One gem of an upstream stops the index of the whole repository, which is the finding |

  | How many entries of one file | Strengths | Weaknesses |
  |---|---|---|
  | (a) 5,000,000, a package variable a test lowers **(recommended)** | About 200 MB of entries at the most; about two and a half times what the 25 MB of rubygems.org hold at an estimated 12 bytes an entry, the same margin as the 64 MiB bound has over the file | The estimate must be counted once against a real file before the number is written into the spec |
  | (b) The 64 MiB alone | No new number | 64 MiB of the shortest entries are over 1 GB in memory [computed] |

  A bound of files per gem for a local repository (as Composer's `MaxVersions`): not taken. Its versions come from rows a publisher
  wrote one at a time, and after points 1 and 5 their number costs nothing special.
- **Where:** `internal/formats/rubygems/build.go` (`stateOf`, `readServed`, `readState`, `parseEntries`, `appendLine`, `serve`,
  `readTail`, `readAll`, `versionsLines`, `files`), `handlers_built.go` (`serveBuiltFiltered`), `handlers_remote.go` (`serveFiltered`,
  `viewLine`), `index/index.go` (`Fold`)
- **Tests:** all unit, over the in-memory twin (`mem_test.go`, `build_test.go`) and the `index` package:
  - two runs with a name whose state passes the piece size (lowered to 1 KiB): the second run reads every entry back, the versions file
    folds to the same state, a filtered caller gets every version it may see, `names` lists the gem once. A few KB, under 50 ms
  - the MD5 rule: a view that hides an entry of the first, of the last and of no piece. Under 1 KB, under 10 ms
  - a state with damaged content gives a whole run; a store error does not. Under 1 KB, under 10 ms
  - `Fold` against a small table (add, remove, add again, last MD5), and its cost by the `growth` helper with 2,000 and 16,000 entries
    of one name. Under 200 KB generated, under 100 ms
  - an upstream line over the (lowered) bound between two gems: both gems are read, by the build and by a filtered caller; a line that
    does not read is not sent to a caller with hidden versions. Under 5 KB, under 10 ms
  - the entry bound (lowered) and a cancelled context end the run, the old build stays. Under 1 KB, under 10 ms

  `growth` stands in `docgen`'s test files today; the builder moves it beside `test/cputime` rather than copying it.
- **Gate:** `rubygemsvirtual`, `rubygemsremote`, `conventions`
- **Docs:** `docs/spec/formats/rubygems.md`: R-GEMS-020 (the build and its state), R-GEMS-016 (what a remote reads), the bounds table
  (line 132), a decision block for the two tables above (next free number today: Q-GEMS-56). Q-GEMS-25 and Q-GEMS-52 stay true and are
  cited. `docs/developer/rubygems.md` and `docs/developer/index-builds.md` where they describe the state. Gaps H-4236 and H-4238 (same
  spec page): both left.
- **Depends on / collides with:** SR-050's package (another planner: a remote's `info` file) changes `index/index.go` and the remote's
  handlers too, in other functions (`ParseInfo`): this package first, since a stopped index is the worse state, then SR-050 on top.
  SR-046 (`copy.go`): no shared file. The gap packages GAP-54 and GAP-59 of `docs/projektplan/plans/gaps-plan.md`
  (not started) would rebuild `serveFiltered`, `serveBuiltFiltered` and the build's triggers; they find the state in its new form. If
  SRF-ANSDOC-1 is built at the same time, agree who moves `growth`. None with SR-001, SR-002, SR-003-004 or KEY-LIST.
- **For the owner:** none

### SRF-CONANLINK-1: Checking the links of a Conan package takes bounded time and stops at its deadline

- **Findings:** SR-042 (riders: none)
- **Size:** S (up to half a day): one function of the check and one count in the shared tar reader
- **What is built:** the rule that holds afterwards: the pass over an archive, the links included, ends at the deadline of its limits
  and at a fixed amount of work.
  1. **Targets are counted.** `TarReader.admit` adds up the link targets it hands out and refuses more than `maxNameTotal` (16 MiB), in
     a counter of their own so that an archive's names keep their full bound. This serves every reader that admits links (PyPI, Hex,
     conda, Ansible, Helm, pub, the Ansible signature check).
  2. **A budget for resolving.** The archive's `bounds` get a third member, about 1 GiB: `resolve` takes the length of each prefix it
     looks up and of each path it joins, plus a fixed cost per step, from one budget of the whole archive. Past it the pass answers
     `untrusted.TooLarge`, which the callers already understand: `400 conan_invalid_archive` for an upload; a remote stores the file
     marked `conan.unchecked`, as with the other bounds (Q-CONAN-49).
  3. **The context is read** once per link in `linked`.
- **Decisions:**

  | How the work is bounded | Strengths | Weaknesses |
  |---|---|---|
  | (a) Budget, counted targets and the context **(recommended)** | A fixed ceiling, on the order of a second of one core [computed]; the refusal of an archive depends on the archive and not on the host's load; small change | One more constant. An extreme honest archive (100,000 links of 100 bytes) uses an estimated 150 to 300 MB of the 1 GiB |
  | (b) The context alone | One line | Up to 30 s of a core for a few megabytes, again for each upload; the same archive passes on one host and fails on another |
  | (c) Keep the resolved result of each link | Fast for chains | A long path under many different links stays quadratic |
  | (d) A tree of path components | Linear | Up to millions of nodes and over 1 GB in the worst case [computed]; much more code |

- **Where:** `internal/formats/conan/archive/archive.go` (`bounds`, `walk`, `linked`, `resolve`), `internal/formats/untrusted/tar.go`
  (`admit`, the reader's counters)
- **Tests:** unit:
  - `conan/archive`: a chain of 40 links with 200 links to its head under a lowered budget is refused as a bound crossed, and passes
    under the real one with the same `ToFolder` marks as today; a cancelled context ends `linked`. A few KB, under 20 ms
  - `untrusted`: link targets over a lowered total are refused, the same archive below it is read. A few KB, under 5 ms
- **Gate:** `conanlocal`, `conanremote`, `conventions`; the unit tests of the other readers with `ContainedSymlinks`
- **Docs:** `docs/spec/formats/conan.md`: R-CONAN-012, R-CONAN-018, Q-CONAN-39, a new decision block (next free number today:
  Q-CONAN-80). `docs/spec/architecture.md` R-ARCH-028 (link targets count). `docs/security/remote-repositories.md`,
  `docs/developer/conan.md`. Gaps H-4355 and H-4391 (`docs/spec/formats/conan.md`; "a package past the bounds of the archive check is
  refused", "… is not compared"): both stay as accepted limits, and their text names the new bound.
- **Depends on / collides with:** SR-040 and SR-058 (other groups) change `internal/formats/untrusted/zip.go`, and SR-058 also the name
  check of `tar.go` `admit`: two separate hunks in one function; whoever lands second rebases. SR-053 names a Conan manifest
  reader, another package (`conan/manifest`). None with SR-001, SR-002, SR-003-004 or KEY-LIST.
- **For the owner:** none

### SRF-LISTS-1: A long version list of an upstream no longer slows down Terraform, PyPI, Go, Conan and CRAN remotes

- **Findings:** SR-024, SR-055 (riders: SR-219, SR-220, SR-221, SR-218, SR-246; narrows SR-109 to its npm half)
- **Size:** M (up to a day): about a dozen small places in seven formats, plus one bound key through the API, the screen's words and
  the docs
- **What is built:** the rule that holds afterwards: a list from outside is bounded in its entries where it is read, before it is built,
  and an entry seen before is found in a map.
  1. **A `seen` map at every place that searches its own result**: Terraform `parseModuleVersions`, `remoteList`, `mirrorIndex`,
     `virtualMirrorIndex`; PyPI `upstreamPage`, `withHeld` (files and versions), `projectPage` (its rows are
     sorted by version, so comparing with the last one is enough); Go `listed`, `remoteListed`,
     `memberVersions`; the mirror plans of Conan and CRAN. The delivery rules are asked once per distinct version, as today.
  2. **Bounds of entries**, package variables a test lowers: 100,000 files of a PyPI project page, 20,000 versions of a Terraform
     module or provider. PyPI's `files` is read one element at a time, as `index/list.go` of the same package reads the project list,
     so the count is compared before a list exists; the HTML form counts its anchors. Go keeps its 1 MiB, Conan and CRAN have bounds.
  3. **One bound key**, `upstream_list_entries` ("entries of a list of the upstream"), for these refusals, so the failed download says
     that Quader's own bound stopped it and does not try again (R-CUR-034). The two document bounds beside them
     (`terraform/remote.go`, "at most 16 MiB"; `pypi/remote.go`, "larger than 64 MiB") carry no bound today and get the existing key
     `upstream_document_bytes`.
  4. **Upstream documents are decoded through `untrusted.UnmarshalJSON`** with at most 500,000 values: Terraform `parseUpstreamVersions`,
     `parseModuleVersions`, `parseUpstreamDownload`, `parseList` of the virtual merge; Ansible `parseRoleVersions`, `renderRoleLookup`,
     `parseUpstreamCollection` (SR-218).
  5. **`CoordinateList` refuses more than 32 pairs before its loop** (SR-221); duplicates then count, as the API's `maxItems: 32` says.
  6. **A yank reason is cleaned where the page is parsed** (SR-246): valid UTF-8, no control characters, at most 512 characters.
- **Decisions:**

  | How "each once" is written | Strengths | Weaknesses |
  |---|---|---|
  | (a) A `seen` map at each place **(recommended)** | The idiom each of these packages already uses in the function next door; two lines | Nothing stops the next linear search |
  | (b) A small shared package | One name for the idiom | A package and an import for two lines; it does not stop the next one either |
  | (c) Sort and `slices.Compact` | No map | Changes the upstream's order, which `upstreamPage` and `remoteList` promise to keep |

  | The numbers | Strengths | Weaknesses |
  |---|---|---|
  | (a) 100,000 files, 20,000 versions **(recommended)** | A real file entry takes about 600 bytes [estimated], so 64 MiB hold about as many real files as the bound admits: it only stops lists of tiny entries. The largest Terraform provider has about 400 versions (`mirror_docs.go:20`) | One PyPI page may still write up to 300,000 URL-map statements in a transaction |
  | (b) 32,768, as NuGet (Q-NUGET-83, Q-NUGET-107) | One number for all | The largest project pages of PyPI were not counted; a refusal of an honest project is worse than a slow one |

  Keeping the parsed page between requests, and a context parameter through these functions: not taken. The work is linear and bounded
  after points 1, 2 and 4, and a cache of parsed pages is memory no request is charged for.
- **Where:** `internal/formats/terraform/{remote_modules,remote_module_handlers,mirror_handlers,virtual_mirror,virtual,mirror_docs,remote}.go`;
  `internal/formats/pypi/{remote,handlers_remote,handlers_local}.go`, `pypi/index/parse.go`;
  `internal/formats/go/{handlers_remote,virtual}.go`; `internal/formats/conan/mirror.go`; `internal/formats/cran/mirror.go`;
  `internal/formats/deb/coordinates.go`; `internal/formats/ansible/remote_docs.go`;
  `internal/errs/bounds.go`, `api/openapi.yaml` with its generated files, `web/src/app/features/repositories/downloads/download-words.ts`
  with the translations
- **Tests:** all unit, one per package, bounds lowered to 10 entries:
  - Terraform, PyPI (JSON and HTML), the two Ansible readers: one entry above the bound is refused, with the key, at the bound it is
    read, order and first entry kept. Bytes to 2 KB, under 5 ms each
  - `withHeld`, `remoteList`, `mirrorIndex`, `listed`, both mirror plans: a duplicate in the upstream's list and among the held versions
    appears once. Existing table tests get a row. Under 1 KB, under 5 ms each
  - one cost test with `growth`, for `upstreamPage` (the largest document bound of the group), 2,000 and 16,000 files. About 1 MB
    generated in memory, under 200 ms
  - deb: 33 pairs with duplicates are refused; PyPI: a reason of 600 characters and one with a control character. Under 2 KB, under 5 ms
  - the closed lists of bound keys and of the screen's words are held by the tests that exist
- **Gate:** `terraformremote`, `terraformvirtual`, `pypilocal`, `pypiremote`, `pypivirtual`, `goremote`, `govirtual`, `conanremote`,
  `cranremote`, `deblocal`, `ansibleremote`, `conventions`; `make generate-check`, `make web-test`, `make web-i18n-check`. No new
  screen; the words of one more bound appear in the existing failure view, which is rendered once and looked at.
- **Docs:** `docs/spec/formats/terraform.md` R-TF-016, R-TF-017, R-TF-020 and a decision block (next free today: Q-TF-120);
  `docs/spec/formats/pypi.md` R-PYPI-013, R-PYPI-012 for the yank reason, and a decision block (Q-PYPI-71); `docs/spec/formats/go.md`
  R-GO-011 (one sentence); `docs/spec/formats/debian.md` R-DEB-009; `docs/spec/formats/ansible.md` R-ANS-020;
  `docs/spec/remote-curation.md` R-CUR-034 with Q-CUR-330; `docs/developer/formats.md` (the list of keys, the rule of point 2);
  `docs/manual/reference/error-codes.md`; `docs/security/remote-repositories.md`. No documented gap (`H-`) covers these cases, so none
  closes. H-3250 (PyPI without SHA-256) is not touched.
- **Depends on / collides with:** SR-053's package changes `parseSums` in `terraform/mirror_docs.go`, another function of the same file.
  SR-109's npm half, SR-050 and SR-051 (other planners) will want a bound key for "too many entries": this package adds the shared one,
  so it lands first or the others add it under the same name. SR-056 (`pypi/copy.go`) and SR-120, SR-124 (Ansible, other files): no
  shared file. None with SR-001, SR-002, SR-003-004 or KEY-LIST.
- **For the owner:** none

## Order

1. **SRF-ANSDOC-1**: the smallest change against the worst effect; one small archive can hold a replica's core and memory, by a publish as
   well as by a remote's fill.
2. **SRF-GEMSIDX-1**: the only finding of the group after which a repository stays broken by itself. Before SR-050's package.
3. **SRF-CONANLINK-1**: small; bounded by 30 s per upload already.
4. **SRF-LISTS-1**: the widest; before the packages of other groups that reuse its bound key.

No package of this group waits for another: they share no production file, and two or three builders can work at once.

## Not planned

- Findings of the group without a package: none.
- Riders looked at and left:
  - SR-312 (pub, linear searches of a listing): in the function SR-051's package rewrites; it belongs there.
  - SR-109, npm half (rows, URL mappings and one audit event per removed version): other files and an integration test of its own.
  - SR-218, the wider part: an arch test that forbids plain `json.Unmarshal` on upstream documents would today name some hundred places
    in Ansible, Terraform and VS Code extensions; it needs a package of its own.
  - SR-222 and SR-205 (text patterns), SR-104 (Hugging Face commit), SR-123 (conda), SR-196, SR-197 and SR-207 (Conan recipe, pattern,
    search): other files, other causes.

## Notes

- **To correct in the report:** SR-044 starts at 1 MiB of one field with silently lost entries, not at 2 MiB with a failure. SR-026 has a
  second quadratic function in the same file (`validPrefix`). SR-042 also keeps uncounted link targets. SR-045's reader stops silently at
  an over-long line.
- Every other loop in the repository that drops bytes until a text is valid UTF-8 was read: each works on a small bounded piece or on
  text that is valid already. Only `changelog.go` is open.
- **Decision numbers** above are the next free ones by today's headings; the builder takes the number at landing.
- **Not verified:**
  - all run times and memory figures (computed from the code; nothing was run)
  - the number of entries of rubygems.org's `versions` (12 bytes an entry is an estimate) and the largest real PyPI project page; both
    are to be counted once by the builder before the bounds are written into the spec
  - what a stuck index job does when its lease ends: the context ends at the timeout, the handler's goroutine keeps its slot until it
    returns, and the reaper that may hand the job to a second worker was not read
  - how a format package logs from a job: `build.go` logs nothing today. Point 4 of SRF-GEMSIDX-1 deserves one warning; the builder
    finds the logger the job's wiring holds
- Old state files need no care: they hold the full text, only the reader dropped it. After the update the next run reads them.
