# Security fixes · Follow-ups with a decision of their own

One part of [the plan of the security review's fixes](../security-fixes-plan.md#follow-ups-the-builders-reported): finds the
builders reported whose option is a decision about security. On 2026-12-24 one agent read and ran each find, a second
checked the facts again and decided. The order across the queue and what is in work stand in the plan; where this page and
the plan differ, the plan holds. A frame leaves this page when its package lands; what it decided stands then in the
specification: SRF-ANSBOUNDS-1 in Q-ANS-176 to Q-ANS-178 of [ansible.md](../../../spec/formats/ansible.md); SRF-TARLINK-1 in
Q-ARCH-1597 of [architecture.md](../../../spec/architecture.md) and Q-PUB-59 of [pub.md](../../../spec/formats/pub.md);
SRF-CONDAZSTD-1 in Q-ARCH-1598, and Q-CONDA-81 and Q-CONDA-82 of [conda.md](../../../spec/formats/conda.md);
SRF-CONDARELATIONS-1 in Q-CONDA-83 and Q-CONDA-84 there; SRF-PUBVERSION-1, whose frame never stood here, in Q-PUB-60 of
[pub.md](../../../spec/formats/pub.md); SRF-TARGLOBAL-1 in Q-ARCH-1599 of [architecture.md](../../../spec/architecture.md)
and in Q-ANS-179 of [ansible.md](../../../spec/formats/ansible.md); SRF-TARLOCAL-1, whose frame never stood here, in
Q-ARCH-1600 and Q-GEMS-62; SRF-REFETCH-1 in Q-REPO-744 and Q-REPO-745 of
[repositories-and-proxy.md](../../../spec/repositories-and-proxy.md); SRF-NPMDOT-1 in Q-NPM-141 of
[npm.md](../../../spec/formats/npm.md) and SRF-NPMREMOTELINK-1 in Q-NPM-142 there; SRF-REALPKG-1 in Q-ARCH-1601 and in
Q-HELM-46 of [helm.md](../../../spec/formats/helm.md); SRF-PUBLOCALVERSION-1 in Q-PUB-61; SRF-RPMZCKSAME-1 in Q-RPM-216 of
[rpm.md](../../../spec/formats/rpm.md); SRF-CONDAINFO-1 in Q-CONDA-86 and SRF-CONDADETECT-1 in Q-CONDA-87 of
[conda.md](../../../spec/formats/conda.md).

The commits the frames name (`7db69e12ed` SRF-CONDA-2, `499da55675` SRF-RPMBASE-1, `2987f2888a` SRF-ARCHIVE-1, `69f422abb2`
SRF-ANSBOUNDS-1, `8b107a9332` SRF-TARLINK-1, `f84a9ca03b` SRF-RPMZCK-1, `bd9461e477` SRF-PUBVERSION-1, `5831852091`
SRF-TARGLOBAL-1, `f0f3462ce7` and `e45e147f60` SRF-TARLOCAL-1, `a26a1c6ecd` SRF-REFETCH-1, `083a208bdb` SRF-NPMDOT-1,
`4c49decbfe` and `0a75478aae` SRF-REALPKG-1, `31418a0eea` SRF-PUBLOCALVERSION-1, `6b280e5d5b` SRF-RPMZCKSAME-1, `c2dffcd59f`
SRL-CONDACACHE-1, `fe72a6857e` SRF-NPMREMOTELINK-1, `c7abb27637` SRF-CONDAINFO-1, `f699227c11` SRF-CONDADETECT-1) are the
builders' own; these packages landed the same day, as did what the frames call the branch `landing-sr`, so "built, not on
`main`" is out of date and every package below starts from `main`. `cfab4f996b` is the first build of SRF-GEMPLATFORM-1,
replaced by `f769b772d9`, which is not landed. "The decider" is the agent that decided, "the pre-assessment" the one that
read first.

### SRF-GEMPLATFORM-1: Gems named by their content address or under an old platform spelling can be fetched through a remote

- **Findings:** none of the report; the gap H-4974 of `formats/rubygems.md`, seen by run by the decider of SRF-PUBVERSION-1
  (`hpricot-0.6-mswin32`, `hpricot-0.8.3-i386-mswin32`). The find holds and is wider than its name. Of the 1,956 files of the
  public registry a remote has no path for, 489 are no old spellings: they are files the registry names by their content address
  (`prometheus-client-mmap-1.9.0-a6fa4896.gem`), a naming its Compact Index API guide describes and that gems published since
  2026-08 use. By the gem client's public source, a client that knows content addresses prefers such a file when it matches
  the running Ruby and has no second name to ask for; a Quader remote answers `404` for it. The other 1,467 are what the gap
  describes: a platform as the gem itself spelled it (`mswin32`, `i386-mingw32`, `jruby`, `i686-linux`, `x86_64-netbsd`).
- **Size:** M: about 70 lines in the reader and the fill (the decider's prototype of `names/names.go` and `hooks_remote.go`:
  64 in, 8 out), about as much again for the index line's field, the catalogue, the mirror plan, the built specs files and the
  view, two lines outside the format, unit tests with gems of about 4 KB, two integration cases extended, the pages. No
  migration, no setting, no new error code, no new screen element or sentence.
- **What is built:**
  1. **The rule: what the last part of a file name may be.** A gem's file is `<name>-<version>.gem` or
     `<name>-<version>-<last part>.gem`. `names.ParseFull` keeps its one reading (the shortest name whose rest is a version and
     a last part it accepts, Q-GEMS-60) and accepts as the last part:
     - a platform as RubyGems writes it today (unchanged, `gemver.ParsePlatform`);
     - a content address: 8 to 64 lower-case hexadecimal digits;
     - a platform in a spelling of its own: at most 64 characters of letters, digits, `.`, `_` and `-`, in which every part
       between hyphens begins with a letter (`mswin32`, `i386-mingw32`, `jruby`, `x86_64-darwin10.7.0`, `x86_64-netbsd`,
       `universal-hpux`);
     - one closed family with a number part: `x86-mingw32`, `x86-mswin32`, `x64-mingw32` or `x64-mingw-ucrt`, followed by one
       or two Ruby versions of dotted numbers (`x86-mingw32-1.9.1`, `x64-mingw-ucrt-3.2-3.2.2`).

     `gemver.ParsePlatform` stays as strict as it is for a specification, a dependency and a push. The same reading serves the
     `.gem`, its `quick/Marshal.4.8/….gemspec.rz`, `Classify` (package and version of a path for access, delivery rules and
     exposure), `UpstreamRequest`, `BeforeArtifact` and `ReadsBack`, in every class.
  2. **What the fill holds a fetched file to** (`InspectFill`). Name and version of the specification are the path's, as
     today. The last part of the path is one of:
     - the specification's platform (today's check);
     - the platform as the specification itself wrote it (`gemfile.Spec.OriginalPlatform`), character for character;
     - a content address that is the beginning of the SHA-256 of the file's own bytes, on a gem that is not a pure gem.

     Everything else stays `502 upstream_package_mismatch` with today's sentence and nothing stored: another gem, another
     version, another platform, another spelling of the same platform than the gem's own (`i386-mswin32` for a gem that wrote
     `mswin32`), an address of other bytes, of another gem's or another version's file, an address on a pure gem. A file
     Quader does not read (Q-GEMS-42) is still stored as it came, but one at an address path is held to the address first: its
     SHA-256 begins with it, or it is `502`.
  3. **A name the upstream does not list stays `404` at the gate**, without a fetch: `acme-1.0-x86-mswin32.gem` where the
     upstream lists `1.0-mswin32`. A client that asks today's spelling first and the gem's own name after the failure depends
     on that `404`; it holds today and must keep holding.
  4. **What is recorded.** The file's row keeps the last part of the path in `platform`, which is how the upstream's `info`
     file lists the file (`mswin32`, `6a6bdd36`), and the line keeps the upstream's bytes, `platform:` included. Every join of
     the remote is by that text: the held lines of the served `info`, the gate's line of `BeforeArtifact`, delete, restore and
     copy. The line Quader writes itself when the stored `info` does not list the file (`index.FromSpec`) names the path's last
     part and, for an address, the key `platform:` with the specification's platform. No migration: the column takes 1 to 64
     characters and is defined as the platform the file is served at.
  5. **The index line knows `platform:`.** `index.InfoLine` reads the key and writes it back as it stood, before
     `created_at`, so a line that Quader renders again (a version copied into a local, a virtual's `info`, a remote with rules)
     keeps it. Without the key a client no longer recognises the row as a content-addressed file.
  6. **An address is never shown as a platform** (R-UI-283). The version's view (`platforms`, a dependency's platforms),
     `include=platforms` and the remote's catalogue name a file at an address by its real platform: the specification's for a
     stored file, the line's `platform:` value for the catalogue. A file under a spelling of its own is named as the upstream
     lists it. Each name stands once in the two lines that join them (the gem page's platforms of a version, the version
     page's fact **Platforms**). The version's lead file, whose summary, license, yank state and required Ruby stand for the
     version, is the pure gem, else the first file that is not at an address, else the first.
  7. **Specs files Quader builds or renders leave files at an address out**, as the public registry's do (`listedOfServed`,
     `specs.go`). `versions` and `info` keep them: that is where a client finds them.
  8. **The mirror plan and the version probe leave out a line whose file name does not read as that gem's file.** On main
     `MirrorPlan` builds a path of every `info` line unchecked; after this package that concerns the few lines of point 9.
  9. **What stays refused**, written as the H- gap that replaces H-4974: 64 of the 1,893,317 files the public registry listed on
     2026-12-24, in ten gems. Their last part holds a part that begins with a digit and is no platform of today
     (`universal-rubinius-1.2`, `universal-ruby-1.8.7`, `java-17`, `1.1.1`, `universal-.net-2.0`), so the name reads as another
     gem's (62) or not at all (2, `universal-.net`). Two more read and are refused by the fill: `asciidoctor-reducer`
     `1.0.0-beta.1` and `1.0.0-rc.1`, versions the registry lists with a hyphen; that is a find of its own (SRF-GEMHYPHEN-1).
  10. **Not built here**, each a row of the plan (SRF-GEMLOCAL-1, SRF-GEMLABEL-1): a local repository takes one file per
      platform and version, so several builds of one platform, one per Ruby, cannot be pushed to it; a local stores platforms
      the gem library reads as unknown under one name (`x86_64-windows` and `x86_64-netbsd` both as `x86_64-unknown`); a label
      "platform, Ruby" per file in the version's list of files; an e2e case, which waits for a client image whose RubyGems knows
      content addresses.
- **Decisions** (the development agent's: Q- blocks on `formats/rubygems.md`, applied in R-GEMS-002 to R-GEMS-006, R-GEMS-015
  and R-GEMS-024):

  *How a remote comes to serve a file whose name does not end in a platform of today*

  | Option | For | Against |
  |---|---|---|
  | (a) Read the last part from the path by a rule, and hold the fetched file to what its name says (**chosen**) | one reader and one check for every class and every place that reads a path; the core keeps deciding package and version from the path alone; no lookup, no contract change, no migration; prototype of 64 lines run over 125 real files and every listed file name [run] | the key column `platform` holds an address or an old spelling for such a file, so every place that shows a platform must be looked at (points 6 and 7) |
  | (b) Content addresses only; old spellings stay a gap | the half that fails for a current client and grows | leaves 1,403 real files refused that the same function reads for a few lines more; the gap needs its text, its test and a second visit |
  | (c) Take the split of a file name from the upstream's `info` file instead of the path | the registry's own answer; could serve all 1,956 | `Classify` and the route's package decide access, delivery rules and exposure from the path before any document is read; it needs a contract change and a lookup per candidate name, which Q-GEMS-60 weighed and left; gains 64 files over (a) |
  | (d) Keep the gap and correct its text | nothing to build | a version with address files cannot be installed through a remote on a matching Ruby, and their number grows; hiding the lines would change the upstream's `info` and still break a lock file that names an address |

  *Which last parts the reader accepts* (every file name of the registry's `versions` read back, 1,893,317 files)

  | Option | Right | Reads as another gem | No reading | Read rightly on main, now wrong | Against |
  |---|---|---|---|---|---|
  | main: a platform of today | 1,891,338 | 91 | 1,865 | – | the gap |
  | (a) plus address and a closed pattern of old spellings (the pre-assessment's) | 1,893,178 | 62 | 54 | 0 | a list to maintain that knows only the public registry's history; refuses `x86_64-netbsd`, `x86_64-windows`, `universal-hpux` and the Windows files with a Ruby version, 52 files |
  | (b) plus address and any spelling whose OS the gem library knows | 1,893,181 | 63 | 50 | 2 | breaks a gem that works today (`shopify-proxy-2-jit`) |
  | (c) plus address, every spelling whose parts begin with a letter, and the Windows platforms with a Ruby version (**chosen**) | 1,893,230 | 62 | 2 | 0 | a gem named `foo-1.0` in a version of eight or more digits reads as `foo` 1.0 at an address (the address's cost, the same in (a)); none is listed |
  | (d) plus anything that begins with a letter | 1,892,987 | 307 | 0 | 302 | breaks 302 files that work today |

  *What the fill holds the last part to*

  | Option | For | Against |
  |---|---|---|
  | (a) The specification's platform, the specification's own spelling of it exactly, or an address that begins the file's SHA-256 on a platform gem (**chosen**) | what the registry does: it names the file by the specification's original platform; holds for 113 of 113 real platform gems read [run]; one file has one name, so no second path can store the same file under another row | none seen |
  | (b) Any spelling RubyGems maps to the specification's platform (the pre-assessment's) | no reliance on the registry's naming | accepts `i386-mswin32` for a gem that wrote `mswin32`, a file the upstream does not have under that name; cannot tell `x86_64-netbsd` from `x86_64-windows`, which both map to `x86_64-unknown` [run] |
  | (c) Name and version only; the line's checksum binds the rest | least code | the checksum is the same upstream's word, and a file without a line has none; the check exists so that an upstream cannot serve another platform's file under a path |

  *What is recorded and shown for such a file*

  | Option | For | Against |
  |---|---|---|
  | (a) The row keeps the path's last part; a label is that part, and for an address the real platform (**chosen**) | the row's key is the upstream's line and the served path, so held lines, delete, restore and copy join without a mapping [read, run]; several address files of one platform are several rows; no migration | each place that shows a platform is checked once (points 6 and 7) |
  | (b) The row keeps the specification's platform | the column always reads as a platform | 24 address files of one version on six platforms would be six rows; the served path and the upstream's line no longer name the row [read] |
  | (c) A second column for the last part | both texts side by side | a migration and a wider key for what the specification the row keeps already says; the migration that dropped `original_platform` defined `platform` as the one the file is served at |

  *Whether a local repository takes such files by a push in this package*

  | Option | For | Against |
  |---|---|---|
  | (a) No: finds of their own (**chosen**) | a push stores a gem under today's spelling, and line, path and file agree [run]; publishing by content address is a feature with choices of its own (the key of a row, the `409` of a second file, what `gem push` answers), which the public registry itself keeps behind a switch per account | a local still answers `409` to a second build of one platform for another Ruby |
  | (b) Content-addressed publishing to a local, here | one behaviour in every class | size L; holds up the remote's fix for a case nobody reported |

  **Chosen:** (a), (c), (a), (a) and (a).

  **Why:** Features come first (rules.md, hard rule 10), and these are real files the public registry serves and a client
  installs; refusing them protects nothing, because the path names them and the fill still binds the file to its name. The
  content addresses are the urgent half: they are current, they grow, and a client has no fallback for them. The old spellings
  come with the same two functions. The reading is the place to be careful, because package and version of a path decide
  access and delivery rules, and Q-GEMS-60 holds that a path has one reading. The chosen rule is not a list of what the public
  registry happened to collect but a property that can be proven: a true file name is name, version and last part, a version
  holds no hyphen and begins with a digit, so a shorter name can only be read when the last part swallows the true version; a
  last part none of whose parts begins with a digit therefore never gives a name a second reading. That is why it reads more
  real files than the closed list and breaks none, also for another gem server's spellings. Only the address and the closed
  Windows family can coincide with a version, and both are bounded: the address by its form, the family by four platforms. The
  fill is exact where the pre-assessment mapped: the registry names a file by the gem's own spelling, all 113 real platform
  gems agree, and an exact check leaves one path per file. The row keeps the path's part because everything a remote joins is
  the upstream's text. It is the development agent's decision: it refines the agent's own Q-GEMS-60 and R-GEMS-003, follows
  the owner's rule that a hash is a detail, and changes no decision of the owner.

  **Checked in the code by the decider** (main `d37cd97c9f`, by reading and in a scratch copy of its tree;
  `internal/formats/rubygems` and `formats/rubygems.md` are the same in the landing tip `6cb0470b66` and in `f84a9ca03b`):
  - Read, why the path is refused. `names.ParseFull` is the one reader of a file name; the last part must pass
    `gemver.ParsePlatform`, which wants a letter first and `NewPlatform(s).String() == s`. `matchFull` (`routes.go`) then has
    no route, and `Classify`, `classifyRemote`, `UpstreamRequest`, `BeforeArtifact` and `ReadsBack` share the reader.
    `InspectFill` compares `names.GemPath(spec.Full())` with the path, and the specification's platform is already mapped
    (`mappedPlatform`, `gemfile/yaml.go`), so a file at an old spelling or an address would be `502` even with a route.
    `gemfile.Spec.OriginalPlatform` keeps the gem's own spelling.
  - Read, what joins by the row's platform: `commitFill` and `upstreamLine` (`hooks_remote.go`), the held lines (`held.go`),
    `copy.go` (the target path is parsed and compared with `r.Platform`), `delete.go` (`gemPathOf(r)`), `push.go`
    (`fileKey.platform`). `rubygems_files.platform` is `text` of 1 to 64 characters in the key. `index.ParseInfoLine` skips
    unknown keys and `RenderInfo` writes only the known ones. `MirrorPlan` makes `names.GemPath` of every line.
    `describe` (`view.go`) takes the pure gem as lead, else the first row by platform text, which for a version with address
    files is an address file and its pinned Ruby; `platformsOf` and `dependenciesOf` name `f.Platform`. `Package`
    (`catalogue.go`) lists each line's suffix as a platform. `listedOfServed` (`build.go`) puts every entry's suffix into the
    specs files. `Runtimes` (`internal/formatdata/rubygems/facts.go`) is a union over the files and a version is graded on
    "cannot run on any supported release" (R-VULN-038), so an address file's pinned Ruby can only add a need, never narrow
    the version: no change there.
  - By run, the registry's `versions` on 2026-12-24 (25,434,631 bytes, 1,893,317 live files of 200,515 gems, 23 with a name
    R-GEMS-003 refuses) through main's reader and through nine variants of the rule: the table above. Refused on main: 1,956
    in 68 spellings: 489 content addresses (15 gems: `pico_phone` 160, `re2` 90, `rubydex` 60, `lobzique` 52,
    `gitlab-glfm-markdown` 30, `prometheus-client-mmap` 24, `kobako` 21), 1,356 old spellings whose OS the gem library knows
    (188 gems), 106 whose OS it reads as unknown (22 gems), 5 with a digit first. By spelling: `mswin32` 380, `i386-mingw32`
    305, `i386-mswin32` 288, `jruby` 218, `i686-linux` 49, `universal-rubinius-1.2` 38, `i586-linux` 25,
    `x86_64-darwin10.7.0` 15, `x86_64-windows` 12, `i486-linux` 11, `x86_64-netbsd` 9. The chosen rule reads 1,892 of the
    1,956; the 64 left are `libnotify` 19, `rbx-require-relative` 11, `rbx-trepanning` 11, `rbx-linecache` 7, `version_test`
    4, `rbx-tracer` 3, `test1234567890` 3, `rb8-trepanning` 2, `iron-term-ansicolor` 3, `ji2p` 1. The Windows family is 14
    files (`iseq` 12, `wxruby3` 2). The pre-assessment's counts reproduce.
  - By run, real files of the public registry, fetched once and deleted: 125 in two samples (25 picked, 7 address files among
    them; 100 at random among the refused, at most 200 KB each, over more than 60 spellings). Main stores none as a gem: 94
    have no route, 30 are `502` at the fill, 1 reads as another gem and is stored unread. For every platform gem Quader reads,
    113 files, the path's last part is `OriginalPlatform` exactly. With the prototype 103 are stored, each held to its line's
    checksum where a line exists; 4 of them unread by Q-GEMS-42 (a YAML tag, an invalid dependency name twice, `1-2-3-4`);
    refused are the files of point 9.
  - By run, the prototype (64 lines in, 8 out, in the reader and the fill): every unit test of
    `./internal/formats/rubygems/...` passes except one assertion that must change (`names_test.go:57` lists
    `gems/rack-1.0-i686-linux.gem` as no path), and one test call takes the new argument (`remote_bound_test.go`). Crafted
    gems of 4 KB. Stored: an address of 8, 12 and 64 digits, a platform of today, the gem's
    own `mswin32`, `i686-linux` and `x86_64-netbsd`, and `x86-mswin32` for a gem that wrote `mswin32`. No route: an address of
    7 digits that begins with a digit. `502`: an address in upper case, of other bytes, of another gem, of another version, on
    a pure gem; `i386-mswin32` for a gem that wrote `mswin32`; `i586-linux` for an `i686-linux` gem; an old spelling on a pure
    gem, on another platform's file, another gem's, another version's; `x86_64-netbsd` for an `x86_64-windows` gem. Readings
    kept: `jruby-jars-9.4.0`, `mswin32-tools-1.0`, `shopify-proxy-2-jit-3.6.5-aarch64-linux-musl`,
    `sorbet-static-0.5.1-universal-darwin-20`, `foo-2-deadbeef-1.0`. Changed, as the tables say: `foo-1.0-20261224` reads as
    `foo` 1.0 at an address.
  - By run, over the in-memory host: a remote whose upstream lists a pure gem, a platform gem, an address file and a `mswin32`
    file stores and serves the four, each held to its line; the rows keep `ruby`, `arm64-darwin`, `6a6bdd36` and `mswin32` and
    the upstream's line; `info` is the upstream's bytes; after the upstream drops three lines the held lines are served with
    `platform:`; `gems/acme-1.0-x86-mswin32.gem` is `404` at the gate; both `.rz` paths route; `Classify` names package `acme`
    and version `1.0` for the address path. A local on the same code (its push is not touched): `mswin32` is stored as
    `1.0-x86-mswin32`, `jruby` as `1.0-java`, `x86_64-windows` as `1.0-x86_64-unknown`, then `x86_64-netbsd` is `409`, and a
    second `arm64-darwin` build for another Ruby is `409`.
  - Read in public sources and by one request each on 2026-12-24. The Compact Index API guide
    (guides.rubygems.org/rubygems-org-compact-index-api): the part after the version is a suffix, "for a content-addressable
    gem it is the content address", and "the platform key is present only for content-addressable gems"; such rows pin one
    Ruby with `ruby:~> X.Y.0` and require `rubygems:>= 4.1.0.a`. The registry's public source (`app/models/version.rb`,
    `pusher.rb`): the address is `[0-9a-f]{8,64}`, the first eight hexadecimal digits of the SHA-256, longer until unique; a
    file is named by the specification's original platform; pushes by content address stand behind a switch per account. The
    live `info/prometheus-client-mmap`: version 1.9.0 has 24 address lines beside six platform lines and the pure gem, each
    address the beginning of its line's checksum. In 8 `info` files with such lines, 210 `platform:` values, all plain. The
    live `latest_specs.4.8.gz` (203,453 entries) and `prerelease_specs.4.8.gz` (96,456): no address, and old spellings as the
    gem wrote them (`mswin32` 85, `i386-mswin32` 35, `i386-mingw32` 24). The gem client's public source
    (`content_address.rb`, `resolver/api_specification.rb`, `remote_fetcher.rb`): a row is content-addressed when its suffix
    has the address's form, `platform:` is present and one Ruby is pinned; such a file built for the running Ruby ranks first;
    a download asks `gems/<full name>.gem`, and after a failure the original name, where the platform was written otherwise,
    and nothing where the file is content-addressed. Bundler's public source: a lock file lists the addresses.
  - Read, the gem library's platform rules (`Gem::Platform`, its public source) against the 68 refused spellings: Quader's
    `NewPlatform` and `mappedPlatform` give the library's reading for every one. By those rules an `x86_64-netbsd` gem and a
    NetBSD machine both read as `x86_64-unknown` and match, so "nobody can install it by platform" does not hold for these
    files.
  - Where the pre-assessment was wrong or is changed. Its trace, its counts and its prototype's behaviour hold wherever I
    checked them. Changed: (1) the closed pattern of old spellings becomes the rule of parts that begin with a letter, plus the
    Windows family: 52 more real files, no reading broken, and no list of one registry's history. (2) The fill's `Maps` (any
    spelling RubyGems maps to the platform) becomes the gem's own spelling exactly. (3) "The files with an unknown OS match no
    platform properly" is wrong for `x86_64-netbsd` and its like. (4) It names the display of platforms but missed the
    version's lead file, and it proposed only a test for the mirror plan, which needs the filter of point 8. (5) Its "three
    lines write `platform:= arm64-darwin`" I did not see in 210 values; the field is kept as written, so both pass. (6) "By
    its source the registry leaves address files out of its specs files" now holds by the two live files. (7) Size M, not S
    to M.
  - Not checked by the decider: a gem client or Bundler through Quader, which is the builder's proof below; the integration
    areas and PostgreSQL; the mirror engine (that a planned path without a route fails its gem's pass is read in
    `internal/mirror/fill.go` by the pre-assessment); a virtual and a remote with rules by run; delete, restore and copy of
    such rows by run; the registry's download counts and publish dates (the pre-assessment: 526 of the 1,956 files are of the
    last five years, 489 of them addresses; downloads of the old files are all-time sums that say nothing of today); the
    registry's `specs.4.8.gz`; upstreams other than the public registry; the parts of the package the prototype does not hold
    (points 4's own line, 5 to 8, and the address check of an unread file), which are derived from the reading above.
- **Where:**
  - `internal/formats/rubygems/names/names.go`: `ParseFull`, a new exported `Address`, the two rules; the comments of
    `ReadsBack` and `ParseGemPath`.
  - `internal/formats/rubygems/hooks_remote.go`: `InspectFill` (the check, also for an unread file at an address),
    `filledGem`, `commitFill`, `upstreamLine`, the line of `index.FromSpec`.
  - `internal/formats/rubygems/index/index.go`: `InfoLine` (the key `platform:`), `ParseInfoLine`, the writer, `FromSpec`.
  - `internal/formats/rubygems/catalogue.go` (`catalogueLine`, `Package`, `VersionProbe`), `mirror.go` (`MirrorPlan`),
    `build.go` (`listedOfServed`), `specs.go`, `view.go` (`describe`, `platformsOf`, `dependenciesOf`).
  - `internal/packages/view/service.go` (`platformsOf`: each name once) and
    `web/src/app/views/packages/rubygems-facts.ts` (`rubygemsPlatforms`: each name once).
  - No change in `gemver/platform.go`, `gemfile`, `push.go`, `internal/formatdata/rubygems/facts.go`, the queries, the
    migrations, `internal/proxy`, `internal/errs`, or `web/src/app/api/rubygems-api.ts` (the upload dialog's reading of a
    file name is SRF-GEMPATHUI-1's).
- **Tests:** at the cheapest tier; gems of `gemtest`, about 4 KB each, milliseconds per case. The builder measures and writes
  each into `test-cost.md`; estimated: the unit packages gain well under a second, each integration area a second or two, no
  e2e leg anything, and a format added later adds nothing.
  - Unit, `names`: one table. Read: addresses of 8, 12 and 64 digits, one of digits only; spellings of their own (`mswin32`,
    `i386-mingw32`, `jruby`, `x86_64-darwin10.7.0`, `x86_64-netbsd`, `Ruby`); the Windows family with one and two Ruby
    versions; `rack-1.0-i686-linux` moves from "no path" to "read". No path or another reading, as stated: 7 digits, upper
    case with a digit first, 65 digits, `universal-rubinius-1.2`, `java-17`, `universal-.net`. Readings kept: the five names
    of the run above. The existing fuzz of the round trip covers the new parts.
  - Unit, the remote (`remote_test.go`): the crafted cases of the run above as one table, stored against `502`; the rows and
    lines keep the path's part; the held line keeps `platform:` after the upstream dropped it; today's spelling of a file the
    upstream lists under the gem's own is `404` without a fetch; an unread file at an address of other bytes is `502`; the
    line Quader writes itself names the path's part and `platform:`.
  - Unit, `index`: a line with `platform:` reads and writes back byte for byte, also `platform:= x`.
  - Unit, copy, virtual and reading (`copy_test.go`, `virtual_test.go`, `reading_test.go`): a version copied into a local
    keeps its address file's name and `platform:`; a virtual's `info` keeps the key; a delivery rule on a gem holds for its
    file at an address of digits only.
  - Unit, mirror and catalogue: every planned path reads as the planned gem's file, and a line of point 9 is left out; the
    catalogue names each platform once and no address.
  - Unit, view and built specs: lead file, platforms and dependency platforms of a version with a pure gem, two platform
    files and three address files; the built specs files hold no address and keep `mswin32`.
  - Unit, web: `rubygemsPlatforms` names a platform once.
  - Integration: `rubygemsremote`, one address file and one file under its own spelling at the stub, in the existing case of
    a fetched gem (rows, served `info`, the two `404` and `502` that need the real statements); `rubygemsvirtual`, the address
    file through the virtual in an existing case. No new area, no new e2e case.
- **What the builder proves with the real tool:** with a gem client and a Bundler that know content addresses, through a
  remote of the public registry on a build of main with the package: the install of one version that has address files on a
  matching Ruby (`content_addressable_test` has files of 4 KB; else `prometheus-client-mmap` 1.9.0), a Bundler install that
  writes a lock file with the addresses, and the locked install from an empty cache; a fetch by platform for one file
  under its own spelling (`camcapture` is 6 KB; the first name `404`, the gem's own `200`); the same install through a virtual
  over the remote; a mirror pass of one tiny gem with address files, complete without a failed item. Pictures of the gem's
  page, the version's page and the remote's catalogue for that gem from that run, both schemes, wide and narrow, with the
  render check `hash-primary` clean. And once, not a test: the reader over the registry's `versions`, with the numbers of the
  table into the Q- block.
- **Gate:** `rubygemsremote`, `rubygemsvirtual`, `rubygemslocal`, `mirror`, `conventions`; the web's unit tests and the render
  checks for the one function.
- **Docs:**
  - Spec: `formats/rubygems.md` R-GEMS-002 (the layout: the last part of a file name), R-GEMS-003 (what the last part may
    be; a specification's platform stays strict), R-GEMS-004 (what the fill holds a file to), R-GEMS-005 and R-GEMS-006 (the
    key `platform:` of an `info` line; specs files without address files), R-GEMS-015 (the remote), R-GEMS-024 (the view: the
    lead file, an address is no platform), the remote's mirror and catalogue requirements where they say which files are
    planned and listed; Q-GEMS-60's sentence of the measurement; a note at Q-GEMS-61 (in a remote the platform a file is
    served at is the upstream's spelling, and a file at an address stands in no specs file); Q- blocks with the five tables
    and the numbers; H-4974 rewritten to the 64 files and the two hyphen versions; H-4973 widened by its two new cases (a gem
    named `foo-1.0` in a version of eight or more digits; a gem whose name ends in a version and a Windows platform); an H-
    gap for the local (several builds of one platform). The row in `docs/decisions.md`.
  - Developer: `docs/developer/rubygems.md` (the rows of `names`, `hooks_remote.go`, `index`, `view.go`, the table's column),
    `test-cost.md`.
  - Manual: `docs/manual/formats/rubygems.md` and the guide pages `what-remote.md`, `troubleshooting.md` and `lockfiles.md`
    of `internal/formats/rubygems/guide`: a remote serves files named by content address and by a gem's own platform
    spelling; what the `404` of today's spelling means; which files stay refused.
  - Security: `docs/security/remote-repositories.md`, the two rows "a `.gem`: its specification against its path" say what
    the path's last part is held to.
  - Plan: the package's rows; `security-fixes-plan.md` and `security-review/module-18-formats-added-later.md` where they cite
    H-4974; the finds of point 10 as lines of `open.md`.
- **Depends on / collides with:** nothing it must wait for; it starts from main. No file is shared with the landing chain,
  SRF-RPMZCK-1, the tar reader's packages, SRF-PUBVERSION-1, SRF-PUBWALK-1 or SRF-REFETCH-1. SRF-GEMSMEM-1 (queued) changes
  how `build.go` holds the lists of the specs files; whichever lands second carries the one filter over. SRF-GEMPATHUI-1
  changes the upload dialog's reading of a file name in the web and should take this package's rule for the last part.
  SRF-RATIO-1 and SRF-LONGTEXT-1 touch the gem's reader and the properties, not these lines. All of them share the page
  `formats/rubygems.md`.
- **What a user or administrator notices:** a version that the public registry offers with files named by content address
  (`prometheus-client-mmap` 1.9.0, `gitlab-glfm-markdown` 0.1.9, `opendal` 0.2.0, `rubydex`, `kobako`, `pico_phone`) installs
  through a RubyGems remote and through a virtual over it with a client that picks such a file; until now that install ended in
  `404`. A lock file that names content addresses installs. Old platform files such as `hpricot-0.6-mswin32.gem` or
  `pry-0.10.1-i386-mingw32.gem` are fetched; until now a client got `404`. A mirror pass of such a gem no longer fails on these
  files. A gem's and a version's page name each platform once and never a content address; the address stands in the file's
  name. Nothing to set.
- **For the owner:** none. One line for the release notes: gems named by their content address, and gems under an old platform
  spelling, can be fetched through a remote.

### SRF-PUBWALK-1: A pub remote stores an upstream's archive only when Quader read it to its end

- **Findings:** none of the report; reported by the builder of SRF-TARLINK-1 as the gap H-4998 of `docs/spec/formats/pub.md`
  ("Quader stops at the first [rule] and stores the archive as it came with `pub.unread`, so the entry after it is not seen").
  The find is wider than reported: not only a harmless rule ends the read before such an entry. Every rule and every bound of
  the reader does, the link rules themselves included, and so will every rule the shared reader gets later.
- **Size:** S: about 55 lines in two files (the decider's prototype: 55 in, 21 out), unit tests with archives of at most 13 KB,
  one changed fixture of an integration area, the pages. No migration, no setting, no screen.
- **What is built:**
  1. **The rule.** A pub remote stores an upstream's archive only when Quader walked it to its end and every entry is within
     the rules and bounds of R-PUB-004. One kind of archive is stored although Quader does not read it: an archive that was
     walked so and whose `pubspec.yaml` alone Quader does not take, because it is past 256 KiB, because the YAML reader refuses
     it, or because it names a package or a version pub's grammar refuses. It keeps the row of its listing and `pub.unread`
     (Q-PUB-44). Every other archive the reader refuses is `502` and is not stored.
  2. **A pubspec past its bound ends no walk.** `walk` of `pub/archive` passes over a `pubspec.yaml` larger than 256 KiB
     (streamed and discarded, within the stream's own bounds) and reads on to the archive's end; `Read` refuses the archive
     after the walk, with today's sentence. That refusal and the refusal of `pubspec.Parse` carry a cause the fill asks for
     (`ErrPubspec`, beside `ErrTooLarge`). A rule broken later in the archive wins: the refusal is then that rule's and carries
     no such cause. A publish answers `422 pub_invalid_archive` as before; only the order of two refusals in one archive
     changes.
  3. **The fill's answers.**

     | What Quader finds in an upstream's archive | As built by SRF-TARLINK-1 | After this package |
     |---|---|---|
     | It reads, and its pubspec names the path | stored with its facts | the same |
     | It reads, and its pubspec names another package or version | `502 upstream_package_mismatch` | the same |
     | Walked to its end, every entry within the rules; the pubspec is past 256 KiB, is YAML the reader refuses, or names what pub's grammar refuses | stored, `pub.unread` | the same |
     | An entry a client would write through a link of the archive | `502 upstream_package_mismatch` | `502 content_refused` |
     | Any other rule of R-PUB-004 or of the shared reader: a name used twice, a hard link, a link out of the package or at its own folder, a name with `\` or `:`, a name outside the package, another entry type, a second spelling of `pubspec.yaml`, `pubspec.yaml` as a link, no `pubspec.yaml`, bytes after the archive's end or after its gzip stream, an archive that is cut off | stored, `pub.unread` | `502 content_refused` |
     | A bound: 100 MiB as sent, 256 MiB unpacked, 10,000 entries, 100:1, the bytes of the names and of the link targets | stored, `pub.unread` | `502 upstream_item_too_large` |
     | The reader's deadline, the memory guard, a failure of the spool | the fetch fails, nothing stored | the same |

  4. **The two refusals say whose they are.** Both sentences begin with Quader's refusal, name the path and carry the reader's
     detail (`Quader refused the upstream's archive at packages/demo/versions/1.0.0.tar.gz; it is not stored. The archive is
     not one Quader reads: entry "h" is a hard link.`). The reader's error stays the cause, so `untrusted.ErrThroughLink` is
     still found under it. The fill tells a bound from a rule by the cause chain (an error of the kind TooLarge below the
     refusal), because `refusal` of `archive.go` folds both into `422 pub_invalid_archive`. The branch for `ErrThroughLink` in
     pub's fill goes away; the one in `internal/proxy/failure.go` stays for conda, Hex, Ansible and Conan.
  5. **The gap is closed, and what remains is said.** H-4998 is removed. H-4327 is cut down to the pubspec. An H- gap says
     what a remote no longer serves: a real archive past a bound or a rule of Quader's, with the one case that is near (the
     public registry admits 65,536 files in an archive, Quader 10,000; the largest real archive seen holds 6,828).
  6. **Not built here**, each a row of the plan: pub's bound of entries against the public registry's (SRF-PUBENTRIES-1); the
     `502` of a real archive whose pubspec spells its version otherwise than the listing (SRF-PUBVERSION-1, landed since); a
     refused fill that is fetched again at every request (SRF-REFETCH-1); the class of a reader's refusal in the fills of the
     other formats (SRF-REFUSEDDOC-1).
- **Decisions** (the development agent's: a Q- block on `formats/pub.md` that narrows Q-PUB-41 and Q-PUB-44 and takes Q-PUB-59
  in as one of its cases, and the row of the remote in Q-ARCH-1597's table):

  *What a pub remote does with an archive its reader refuses*

  | Option | For | Against |
  |---|---|---|
  | (a) Only the pubspec may be unread: the walk goes to the archive's end, a refusal of the pubspec's content alone is stored with `pub.unread`, every other refusal is `502` (**chosen**) | what is stored was read to its end, so nothing hides behind the first broken rule, whichever rule it is, also one the shared reader gets later (SRF-TARLOCAL-1 adds one); one pass, no second reader, nothing asked of a reader after it refused; refuses none of 1,783 real archives once the padding of SRF-REALPKG-1 is read [run: 578 the decider's, 1,205 the pre-assessment's]; keeps Q-PUB-41 for the case it names first, a pubspec past a bound; conda, Hex, Ansible, CRAN, apk, Go, Terraform and VSX answer `502` for what their reader refuses [read: Hex by the decider, the others by the pre-assessment] | narrows Q-PUB-41 and Q-PUB-44: a real archive past a bound or a rule other than the pubspec's fails through Quader instead of losing its README; without SRF-REALPKG-1 that is one archive in nine [run]; the nearest bound is the 10,000 entries (6,828 seen) |
  | (b) A second, tolerant pass over a refused archive that looks at names, types and links alone; `502` only for an entry through a link | Q-PUB-41 stands for every other refusal; no real archive lost | a second reader of the same archive that must take the widest reading wherever two readers of an archive may differ and must follow the first reader for good; the pre-assessment's prototype of it misses one of the decider's archives [run]; it needs bounds of its own and a `502` for what it cannot finish, so the exception is not even whole; a refused archive is inflated twice; the next rule whose point is the unpacker is open again |
  | (c) `502` for every archive the reader refuses | the least code: `pub.unread`, its row and the branch of `commitFill` go | a version whose pubspec alone Quader does not take is lost although every entry was read: the case Q-PUB-41 was decided for; no protection beyond (a) |
  | (d) The shared reader goes on after a refusal and collects what it refused | one pass, Q-PUB-41 in full | the reader's state after a refusal is not defined; going on past a bound is what the bound forbids; it changes the reader of every format for one fill |
  | (e) Keep the gap documented, with the wider wording | nothing to build, no version lost | one entry in front defeats Q-PUB-59: 19 of 25 crafted archives of at most 55 KB are stored and served [run]; the rule then keeps out only an archive nobody tried to hide |

  *How the refusals are named*

  | Option | For | Against |
  |---|---|---|
  | (a) `502 content_refused` for a rule and `502 upstream_item_too_large` for a bound, the sentence beginning with Quader's refusal (**chosen**) | both codes have their class already: `content_refused` and `bound`, side Quader, another attempt "repeats" [run through `Describe`]; no change in `internal/proxy`; Hex names a bound so (`unreadTarball`), and SRF-ANSBOUNDS-1 decided the same for Ansible | `content_refused` is `422` at an upload and `502` here, which the catalogue's text has to say; the code Q-PUB-59 gave the link changes a day after it was built |
  | (b) `502 upstream_package_mismatch` for all, as built for the link and as conda and Hex answer | the link's answer stays | every rule but the link's is classed `upstream_unexpected`, side upstream [run]: the Downloads tab calls a refusal of Quader's the upstream's, which R-UI-299 forbids |
  | (c) `upstream_package_mismatch`, and the engine classes every reader's refusal as Quader's | also right for conda, Hex, NuGet and VSX | changes the failure class of every format's fill: a find of its own, not this package |

  **Chosen:** (a) and (a).

  **Why:** Q-PUB-59 says that a pub remote hands out no archive it knows to hold an entry written through a link. It can only
  know that of an archive it read to the end, and the reader stops at the first rule an archive breaks, so the promise holds
  only if "stored without being read" is kept for archives whose walk ended well. Option (a) states exactly that and needs no
  list of the ways to stop a reader early, which is why it also holds for the rules the shared reader gets after this one. The
  price is the safety net of Q-PUB-41: a rule of Quader's that turns out too strict for real archives no longer costs a README,
  it costs the download. The measurement says what that is today: none of 1,783 real archives of the public registry once the
  zero padding is read, no link, no hard link, no name used twice and no name outside the package in any of them, and the public
  registry's own check of a new package refuses those too. Where a real archive is refused after all, the answer is the one this
  queue gave twice already (SRF-ANSBOUNDS-1, SRF-REALPKG-1): the rule that refuses it is revisited, and the refusal is loud,
  with the entry and the rule in the failed download, instead of a silent missing README, which is how the padded archives, one
  in six of a sample, stayed unread until a builder looked. A second reader, option (b), pays with a permanent twin of code
  that guards the unpacker, for an exception no real archive of the sample needs. Option (c) gives up a harmless version for
  nothing. The codes follow R-UI-299: the refusal is Quader's and is called so. It is the development agent's decision: it
  narrows the agent's own Q-PUB-41, Q-PUB-44 and Q-PUB-59, and no decision of the owner.

  **Checked in the code by the decider** (the worktree's commit `8b107a9332` on `7eb5b8a543`, by reading and in a scratch copy
  of its tree):
  - Read: `TarReader.Next` returns the first refusal of `admit` and pub's `walk` returns at once. `admit` has counted the entry
    and may have kept its name when it refuses, and nothing says that `Next` may be called again; after a stream error, the
    inflated cap or the deadline the reader's state is sticky. `pubspec.Parse` and "no pubspec" are judged after the walk,
    "bytes after the end" in `finish`. `InspectFill` answers `502` under `untrusted.ErrThroughLink` and stores every other
    Unprocessable, Invalid or TooLarge error with `pub.unread`. The reader's deadline passes through `refusal` as the context's
    error, so the fill fails and nothing is stored (read, not run).
  - By run, crafted archives (the pre-assessment's 20 with an entry below a link and five of mine, each with another rule or
    bound of R-PUB-004 broken before that entry, or none): as built 19 of the 25 are stored with `pub.unread` and six are `502`;
    the 19 are at most 55 KB. With the prototype all 25 are `502` and none is stored. Of 14 archives that break one rule and
    hold no such entry, the prototype stores three (a pubspec past its bound, one the YAML reader refuses, one whose name pub
    refuses) and answers `502` for the rest, among them zeros after the gzip stream, no pubspec and a cut archive.
  - By run, real archives of the public registry, fetched once and deleted: 550 of 318 packages, published 2013-02-19 to
    2026-12-24. 449 are the latest and the first version of 244 names outside the pre-assessment's sample, each at most
    1.2 MB; 101 are versions of 1.2 to 15 MB that the pre-assessment skipped. The reader as it stands refuses 60 (10.9 %), all
    for zeros after the gzip stream; with those zeros cut off it refuses none. None holds a symbolic link, a hard link,
    another entry type, a name twice, `\` or `:` in a name, a name outside the package, or two names that differ in letter
    case only. Most entries 2,726, most declared bytes 58.7 MB. With the ratio lowered to 50:1 none is refused, at 25:1 seven
    are (a Lottie file, a `NOTICES` file, generated Dart), so the 100:1 has a margin of two in this sample.
  - By run, the whole fill inspection over the 550 (zeros cut off), as built and with the prototype alike: 547 read, three are
    `502 upstream_package_mismatch` because the pubspec spells the version with a leading zero (`20.04.0`, `0.0.01`,
    `2.10.02+1`) where the listing names `20.4.0`, `0.0.1`, `2.10.2+1`. SRF-PUBVERSION-1, landed since, reads these three.
  - By run, 28 packages picked for many files (icons, emoji, flags, generated clients; latest version, at most 15 MB): all
    read; most entries 6,828 (`twemoji` 0.4.3), most declared bytes 138 MB.
  - Read in the public registry's public source on 2026-12-24: its check of a new package refuses a link of either kind, a name
    used twice, an absolute name, a name through `..`, a name that is not normalized and data after the archive, and bounds it
    at 100 MiB as sent, 256 MiB unpacked and 65,536 files. Quader's bound of entries is 10,000. A prototype with the registry's
    number through `PassBounds` reads all 578 archives, and breaks the unit test that the caller's limits apply, so it is more
    than one line.
  - By run, `Describe` of `internal/proxy`: `upstream_package_mismatch` over a plain refusal gives class
    `upstream_unexpected`, side upstream; `content_refused` gives `content_refused`, side Quader; `upstream_item_too_large`
    gives `bound`, side Quader; each with the recourse "repeats". `TestR_CUR_034_EveryUpstreamCodeHasItsClass` passes with the
    prototype.
  - By run, the unit tests of `internal/formats/pub/...` with the prototype: three fail, each as expected.
    `TestR_PUB_016_AnArchiveWrittenThroughItsOwnLinkIsNotStored` on the code, the test of the row of an archive Quader does
    not read on its fixture (a name with `:`), `TestR_PUB_004_ThePubspecIsBounded` on my sentence only.
  - By run, the cost: the fill inspection of the 550 archives (620 MB) takes 15 s on one core of a busy host, 26 ms an
    archive. The rule adds no pass. An archive with a pubspec past its bound is now walked to its end, within the bounds that
    hold every walk.
  - Read, the other formats' fills. By the decider: Hex answers `502` (`unreadTarball`); Conan too, but an archive past a
    bound of its check is stored with `conan.unchecked` (`pastBounds`, Q-CONAN-49, H-4391); PyPI (`return nil, nil`) and
    RubyGems (`gem.unread`) store what their reader refuses; the Helm remote has no `InspectFill`. By the pre-assessment, not
    read again: conda, Ansible, CRAN, apk, Go, Terraform and VSX answer `502`; Debian and Maven store; npm, Cargo and Composer
    have no fill inspection. pub is the only fill that holds a refusal that is never stored beside a branch that stores what
    the reader refuses.
  - Read, the engine: `fillRefused` (`internal/proxy/artifact.go`) stores nothing, writes no negative entry and does not
    count toward the circuit; `test/integration/proxy/hook_test.go` asserts the second upstream request ("no negative
    entry"). The negative cache holds an upstream's `404` and `410` only.
  - Where the pre-assessment was wrong or is changed: its numbers are of `archive.Read` alone, the whole fill answers `502`
    for three real archives; its prototype gives every refusal `upstream_package_mismatch` and cannot tell a bound from a
    rule by the error's kind; it turns a pubspec whose name pub refuses into `502`, which stays stored here (the walk ended
    well, and the identity check is the other find's); its second pass (option b) also misses one of my
    archives; it read no archive over 1.2 MB and not the registry's bounds. Confirmed of it by my own runs: its 20 crafted
    archives give the same answers, the share of padded archives is of the same order (10.9 % against 17.6 %), no real
    archive holds a link.
  - Not checked by the decider: real archives over 16 MB (17 of the 252 large versions were over it, 134 were not asked);
    upstreams other than the public registry; the real code of SRF-REALPKG-1 (I cut the zeros off instead); the integration
    areas; any client against these archives; the failure on the Downloads tab; whether a check of the catalogue or of the
    reference pages wants a code raised with one kind only.
- **Where:**
  - `internal/formats/pub/archive/archive.go`: `Read`, `walk` (pass over a pubspec past its bound), the cause `ErrPubspec`, the
    package comment.
  - `internal/formats/pub/fill.go`: `InspectFill`, the head comment with its diagram. `commitFill` stays.
  - `internal/errs/codes.go`: the catalogue texts of `upstream_package_mismatch` (loses its pub sentence), `content_refused`
    (a pub remote answers it with `502` for an upstream's archive) and `upstream_item_too_large` (a bound of a format's
    reader).
  - No change in `internal/formats/untrusted` and none in `internal/proxy`. If a check refuses `content_refused` with an
    upstream kind, the builder reports it and does not bend the check; the fallback is the branch of `failure.go` widened to
    pub's refusal.
- **Tests:** unit, archives of at most 13 KB, milliseconds; no CI leg gains a second, and a format added later adds nothing.
  - `pub` (`remote_test.go`), one table in place of the two tests of today. Stored with `pub.unread`: a pubspec past its bound,
    a pubspec the YAML reader refuses, a pubspec whose name pub refuses. `502 content_refused`, nothing stored: an entry below a
    link (with `ErrThroughLink` under it); a pubspec past its bound before an entry below a link; another rule of R-PUB-004
    broken before an entry below a link; a hard link; a name used twice; no pubspec; bytes after the archive's end. `502
    upstream_item_too_large`: an entry past the ratio (an archive of 4 KB). Every `502` begins with Quader's refusal and names
    the path.
  - `pub/archive` (`archive_test.go`): the refusals of the pubspec's content carry `ErrPubspec` and keep their sentences; a
    pubspec past its bound followed by a broken rule is refused for that rule, without the cause; no row of the refusal table
    carries it (one assertion in its loop).
  - `proxy`: two rows where `Describe` is tested, pub's two errors give `content_refused` and `bound`, side Quader, "repeats".
  - Integration `pubremote` (`catalogue_test.go`): the fixture `acme_odd` changes from a name with `:` to a pubspec the
    reader refuses; no new case, no new data. The builder greps `test/integration` and `web/e2e` for `pub.unread`,
    `upstream_package_mismatch` and `acme_odd`.
- **What the builder proves with the real tool:** (1) through a pub remote of a local stub: an archive whose pubspec is past 256
  KiB is served, is stored and carries `pub.unread`; an archive that breaks another rule before an entry below a link answers
  `502`, nothing is stored, and the failed download names Quader, the rule and "not retried" (R-UI-299). (2) Once, not a test,
  on a tree that holds SRF-REALPKG-1: the fill inspection over a few hundred real archives of the public registry, archives over
  16 MB among them; expected none refused by the reader. The numbers go into the decision block; a real archive that is refused
  is reported before the landing, not landed.
- **Gate:** `pubremote`, `publocal`, `conventions`.
- **Docs:**
  - Spec: `formats/pub.md` R-PUB-016 (the table of point 3 in place of the sentence; the test names of its status line),
    R-PUB-004 (a pubspec past its bound ends no walk), a Q- block with the tables and the runs, notes at Q-PUB-41, Q-PUB-44
    and Q-PUB-59 (narrowed by it; the link's code), the security notes "An archive extracts safely" and "What a remote stores
    is what its listing names", H-4327 cut down to the pubspec, H-4998 removed with every link to it, an H- gap for what a
    remote no longer serves. `architecture.md` Q-ARCH-1597: the row of the remote for pub. `remote-curation.md` R-CUR-034 where
    it names pub's code.
  - Security: `docs/security/remote-repositories.md` (the row of what a fill refuses and the row of `pub`).
  - Developer: `docs/developer/pub.md` (the row of `fill.go` and the paragraph below it), `test-cost.md` (the rows of the new
    tests; the sentence of SRF-TARLINK-1's section that names Q-PUB-59).
  - Manual: `docs/manual/formats/pub.md` (what a remote refuses and with which code; what the mark of an unread archive
    means), `reference/error-codes.md` through the catalogue.
  - Plan: the package's rows.
- **Depends on / collides with:** after SRF-TARLINK-1 (`8b107a9332`, built, not on `main`): the same branch of `InspectFill`,
  its test and Q-PUB-59. After SRF-REALPKG-1, landed since, as a hard condition: without its padding rule this package answers
  `502` for about one real archive in nine (60 of 550; 212 of 1,205 in the pre-assessment's sample). No hunk shared with
  SRF-TARGLOBAL-1 and SRF-TARLOCAL-1, which change the shared reader and not `pub/archive` or `pub/fill.go`; their new refusals
  are `502` at a pub remote through this rule, and none of 420 real pub archives holds what SRF-TARLOCAL-1 refuses (its
  decider's run). After SRF-REFETCH-1, landed since, whose failed download of a client it shows. SRF-PUBVERSION-1, landed since,
  changed the comparison of the path in `InspectFill`. SRL-COPYREAD-1 reads `pub.unread` at a copy and stays true.
  SRL-HELMFILL-1 gives the Helm fill a reader and stores what it refuses: what a chart gets that the link rule refuses is to be
  stated there.
- **What a user or administrator notices:** a pub remote answers `502` for an upstream's archive that breaks a rule or a bound
  of Quader's, with a sentence that says Quader refused it and which entry and rule; the Downloads tab shows the refusal as
  Quader's, not retried. Until now such an archive was stored and marked, without README, changelog and license. An archive
  whose `pubspec.yaml` alone Quader does not read is stored and marked as before. No real archive of 1,783 is refused. Nothing
  to set.
- **For the owner:** none. One line for the release notes: a pub remote no longer stores an archive it could not read to its
  end.

### SRF-RPMPRIMARYDB-1: The pages say which package lists of an RPM remote Quader reads, and that the SQLite databases beside them are passed on unread

- **Findings:** none of the report; noted by the decider of SRF-RPMZCKSAME-1 on 2026-12-24: 47 of 75 real RPM roots name the
  SQLite form of the package list in `repomd.xml` (`primary_db`, with `filelists_db` and `other_db`), a remote passes these
  files on unread while it reads and checks the XML form, and whether a client Quader serves reads them was not known. The facts
  hold. By their public sources the clients of R-RPM-023 (dnf 4, dnf5, `yum` as a link to dnf, zypper) download the lists they
  name by type, and the SQLite form is not among them; `dnf reposync --download-metadata`, by its documentation, downloads all
  repository metadata. What is missing is a written sentence, not a check: two sentences of the pages are wider than what the
  code does, and the SQLite form is named nowhere.
- **Size:** S: no change of behaviour. Comments in two Go files, one unit test over a 2.3 KB database the real tool wrote, one
  line of the fixture script, the pages. No migration, no setting, no screen, no error code, nothing in
  `internal/formatdata/rpm`, the parse job or the engine.
- **What is built:**
  1. **The rule, written down.** An RPM remote reads and checks the XML lists of a root, in their plain and their zchunk form.
     The SQLite form of the lists (`primary_db`, `filelists_db`, `other_db`) is passed on as the file `repomd.xml` names: held
     to the digest its name carries and to the checksum `repomd.xml` states, and not read.
  2. **What Quader decides, it decides from the XML list alone:** the check for another server (Q-RPM-212), the rows of a
     remote, the package list before anything is cached, the shadowing check and the digest of a package's fill. The SQLite form
     is a complete second list with columns of its own for name, arch, epoch, version, release, checksum, location and base
     address [read in three real files]; nothing Quader reads ties it to the XML list.
  3. **Quader's own roots name no database** (unchanged, Q-RPM-5): a local and a virtual repository write `primary`, `filelists`
     and `other` and the attached documents. So a virtual repository over a remote serves a root without the form.
  4. **Whom the statement is made for.** The clients of R-RPM-023. R-RPM-023 and the manual gain the sentence that the yum of
     Enterprise Linux 7 and older is not served, which today stands only in the table of Q-RPM-5.
  5. **The gap.** An H- gap on `formats/rpm.md`: a remote passes the SQLite form of the lists on without reading it; who reads
     it, what makes it matter, what would end it (text under Docs).
  6. **Two sentences made exact.** Q-RPM-215's "No metadata file a client reads is passed on unexamined", and the head comment
     of `remote_addresses.go`, "Every form of a file is examined".
  7. **One unit case** that holds the behaviour with a database createrepo_c wrote (Tests).
  8. **Not built:** no refusal of the files, no edit of `repomd.xml`, no reader of the form, no hint on a screen.
- **Decisions** (the development agent's: a Q- block on `formats/rpm.md`, applied in R-RPM-016 and R-RPM-023):

  *What a remote does with the SQLite form of the lists*

  | Option | For | Against |
  |---|---|---|
  | (a) It passes the files on as `repomd.xml` names them, held to their checksum and unread, and the gap is written (**chosen**) | no client Quader serves downloads the form to install a package [the clients' public sources, read by the decider; the builder's run through Quader proves it]; 0 of 75 real roots change; `dnf reposync --download-metadata` through a remote keeps giving a whole copy; `repomd.xml` stays byte for byte, so the upstream's signature still fits (18 of the 47 roots answer one); it is the one option under which nothing that works today stops working | a second list of the packages goes through Quader unread, and a copy made through a remote carries it on |
  | (b) It refuses the three files at their fill (`502`) | nothing unread passes in this form; about 10 lines (a prototype); no storage for the files (1.57 GB over the 47 roots, if every one were asked for) | 141 files of 47 of 75 roots answer `502`, 23 roots of four presets among them (Rocky 3, AlmaLinux 3, Fedora 11, EPEL 6); a served client loses a documented command: `dnf reposync --download-metadata`, which by its documentation downloads all repository metadata, cannot complete a copy of these roots; a working feature is taken away to close what no served client reads |
  | (c) It serves a `repomd.xml` without the three entries | the served clients need none of the three entries, and a copy holds what the document names; the served root looks like Quader's own | gives up the byte-for-byte rule of a remote (R-RPM-015, Q-RPM-18), the reason Q-RPM-216 gave against the same for the zchunk entries (its option (e)); 47 of 75 documents edited; for the 18 that have a signature it no longer fits, all six Rocky and AlmaLinux roots among them, presets that carry keys; limited to unsigned roots it serves 29 roots one way and 18 another; the files stay fetchable by name |
  | (d) It reads `primary_db` and holds it to the XML list | the one option that would make the form as checked as the XML list, for any client; in each of 29 real roots compared (77,392 packages) the database lists the packages of the XML list, so none would be refused | a reader of a database file beside the client's database library, and a reader beside a client's has to read at least as widely (Q-RPM-213): Quader would have to read every structure of the file that the library reads; the file needs random access, so it is spooled decompressed (69 MB for Rocky 8 AppStream's `primary_db` [measured], more than a GiB for the largest [derived]); the XML list has to be fetched and parsed before a database is served; `filelists_db` and `other_db` stay unread or cost the same again; all of it for a client Quader does not serve |

  *For which clients "what a client reads is what Quader examined" is said*

  | Option | For | Against |
  |---|---|---|
  | (a) The clients of R-RPM-023; the yum of Enterprise Linux 7 and older stays not served, and R-RPM-023 and the manual say so (**chosen**) | it is Q-RPM-5's decision, which stands: Quader's own roots are zstd lists without databases; RHEL 7 and its rebuilds are past the end of their general support [from memory, not checked]; the statement is true for every client the e2e set and the spec's runs cover | such a host can still read a remote, which passes the upstream's bytes; nothing but the pages tells its administrator that Quader checks for the clients it serves only |
  | (b) Every client that can read a remote's bytes | a sentence without an exception | needs option (d) above; would serve that client through a remote alone, while a local and a virtual repository stay unreadable for it (zstd lists [derived, not run]) |

  *How the behaviour is held*

  | Option | For | Against |
  |---|---|---|
  | (a) One unit case over a database createrepo_c wrote (**chosen**) | the cheapest tier that shows it; holds what option (b) of the first table would have broken (every file `repomd.xml` names that is no list is served as named); milliseconds, 2.3 KB | one more committed fixture |
  | (b) The existing row of placeholder text alone (`"primary_db": false` in `TestR_RPM_016_AListThatIsNoXMLIsRefused`) | nothing to add | opens no real file in a decompressor, and says nothing of the checksum or of `repomd.xml` |
  | (c) A case with `dnf reposync` in the e2e set | the real command | a leg's seconds for what the unit tier shows (CLAUDE.md, "Once, at the cheapest tier") |

  **Chosen:** (a), (a) and (a).

  **Why:** the question the find left open was who reads the form, and the answer is: none of the clients Quader serves. The
  zchunk form was the opposite case, read by dnf5 and zypper, so it got a reader (Q-RPM-214). Here every option but (a) takes
  something that works away from somebody: (b) a documented command of dnf 4 and dnf5 on 47 of 75 real roots, four presets
  among them; (c) the signature of 18 roots, or one rule for signed roots and another for unsigned ones, and an earlier
  decision with it (Q-RPM-18; Q-RPM-216 turned the same idea down two packages ago); (d) is a large reader of a further binary
  format, built for a client Quader does not serve. Features come first (rules.md, hard rule 10), and
  no installation is in use, so no gap counts as live (the owner, 2026-11-12): the gap is stated with who reaches it and what
  would end it. What would change the answer is a decision to serve clients older than RHEL 8, and that would start at
  Q-RPM-5, not here. It is the development agent's decision: it keeps Q-RPM-5 and Q-RPM-18, applies Q-RPM-212's sentence to
  the clients it was made for, and changes no decision of the owner. The pages are corrected because a page that says "no
  metadata file a client reads is passed on unexamined" promises more than the code does (rules.md, hard rule 6: honest about
  gaps).

  **Checked in the code by the decider** (the tree of `b4f69e4bc5`, an earlier form of SRF-RPMZCKSAME-1's `6b280e5d5b`; it
  stands on `58f8cc6930` of the landing chain; `main` is `6cb0470b66`):
  - Read, `repomd.xml`: `takeSnapshot` -> `checkPair` -> `readRepoMD` (`internal/formats/rpm/remote_snapshot.go`, `remote.go`)
    -> `repodata.ReadRepoMD` (`repodata/upstream.go`). A data element of any type passes when its location is a metadata file
    of the root's `repodata/` and its checksum is SHA-1 or SHA-2 in hex. `Rewrite` returns the document unchanged.
  - Read, a database file: `IsList` is true for `primary`, `filelists`, `other` and their `_zck` forms only, so `Named` is the
    zero value for a `_db` type. `CheckAddresses` (`repodata/addresses.go`) decompresses by the extension (`Decompress` reads
    `.zst`, `.xz`, `.gz`, `.bz2`), reads to the first byte that is no white space, finds no `<` and returns nil, because the
    file is no list. Its comment names "a database". `BeforeArtifact` announces the digest of the name and the checksum of the
    snapshot; `PrepareFill` hashes a file whose name carries none against the snapshot's checksum.
  - Read, what Quader decides from: `readPrimary` (`internal/formatdata/rpm/remote_parse.go`) and a virtual repository's
    `merge` and `follow` (`virtual_build.go`) walk `md.Lists(...)`, which is the plain form, then the zchunk form; `attached`
    reads `updateinfo`, the group types and `modules`. Nothing walks every data element to fetch it, so a remote stores a
    database only when a client asks for it. `primariesOf` (`remote_catalogue.go`) counts `primary_db` as a stored form of an
    offline remote, which then answers "not known" (fail-closed).
  - By run, a test of the decider's in the tree's copy, over four real roots fetched on 2026-12-24 and deleted (GitHub CLI,
    RPM Fusion nonfree updates 43, EPEL 10 testing, NVIDIA CUDA for RHEL 9): ten database files in the four compressions real
    roots use (`.bz2`, `.xz`, `.zst`, `.gz`; 0.9 KB to 1.1 MB). `repomd.xml` is served `200` and byte-equal, with its three
    entries; `Named` is the zero value for each file; `InspectFill` returns nil; a `GET` through the in-memory twin gives the
    upstream's bytes; the same bytes under a name without a digest pass `PrepareFill`, and with one bit changed they are `502
    upstream_integrity_mismatch`. `TestR_RPM_016_AListThatIsNoXMLIsRefused` passes.
  - By run, `sqlite3` over three of the `primary_db` files: 4, 101 and 623 packages; the table `packages` has `location_href`,
    `location_base`, `checksum_type` and `pkgId` among its 26 columns; no row names a base or an absolute address; each file
    holds 11 tables, 14 indexes and one trigger.
  - By run, the pre-assessment's count script over its 75 `repomd.xml` files: 47 name all three databases, none names one
    without the others or without an XML `primary`; the databases are `.bz2` in 20 roots, `.xz` in 13, `.zst` in 13 and `.gz`
    in one; the XML `primary` of the 47 is `.gz` in 27, `.zst` in 14, `.xz` in 6; 23 of the 47 are roots of four presets. Its
    numbers hold. The 18 answers for `repomd.xml.asc` are the pre-assessment's count, not fetched again.
  - Which client asks for the form: not run by the decider; it is the builder's proof below. What the clients' public sources
    and documentation say is the next point.
  - Read in public sources on 2026-12-24 (fetched once, deleted). createrepo_c `src/cmd_parser.c`: `--database` is deprecated,
    `--no-database` the default. libdnf `libdnf/repo/Repo.cpp`: the list of what is downloaded is `primary` and the optional
    types by name, and `downloadMetadata` sets `LR_RPMMD_FULL`. dnf5 `libdnf5/repo/repo_downloader.cpp`: `LR_RPMMD_FULL` only
    where all metadata are asked for. The reposync pages of dnf-plugins-core and dnf5: `--download-metadata`, "Download all
    repository metadata."
  - Where the pre-assessment was wrong or is changed. Its trace and its numbers hold wherever I checked them. Changed: (1)
    "Manual: nothing needed" does not hold: the manual names the clients and says what a remote refuses, so the sentence of
    what it passes on unread and of the client that is not supported belongs there (the owner, 2026-12-20: every fix updates
    `docs/manual`). (2) Q-RPM-215's sentence is not made true by "no client Quader serves": that block decides compressions,
    and a database is opened and passes because it is no XML. The sentence is cut down to what the block decides, and the
    statement about clients goes into the new block. (3) Option (d) fails on more than its size: see its row. (4) Its
    neighbour find holds by reading (`merge` and `follow`: `if len(lists) == 0 { continue }`) and stays a find of its own.
  - Not checked by the decider: any client, which is the builder's proof below; libzypp's source; the real engine, the database
    and the object store (the adapter and the in-memory twin were run); the 18 largest roots' databases against their XML lists,
    and `filelists_db` and `other_db` of any root; what a client older than those of R-RPM-023 does.
- **Where:**
  - `internal/formats/rpm/remote_addresses.go`: the head comment. "Every form of a file is examined" becomes what is true: the
    XML forms and the zchunk forms are read; the SQLite form of a list is passed on as named, held to its checksum, unread (the
    Q- block, the H- gap). One line of its diagram for `primary_db`.
  - `internal/formats/rpm/repodata/addresses.go`: the comment of `CheckAddresses` names "a database" already; it gains the
    Q- block and the gap.
  - `internal/formats/rpm/remote_addresses_test.go`: the new case (Tests).
  - `internal/formats/rpm/testdata/build-in-image.sh` (run by `make-fixtures.sh`): one more run of createrepo_c with
    `--database`, of which `primary.sqlite.bz2` is kept as `testdata/createrepo/primary.sqlite.bz2`.
  - No change in `internal/formatdata/rpm`, `internal/proxy`, `internal/errs`, the database or `web/`.
  - The pre-assessment's prototype of option (b) is not used.
- **Tests:** one unit case, `formats/rpm`, milliseconds, a fixture of 2.3 KB; no CI leg gains a measurable second, and a
  format added later adds nothing.
  - `TestR_RPM_016_TheSQLiteFormOfAListIsPassedOnAsNamed` (the builder may name it better), beside
    `TestR_RPM_016_TheTwoFormsOfPrimaryAreOneText`, over the adapter and the in-memory twin: a root whose `repomd.xml` names
    `primary` and the three `_db` types. `repomd.xml` is served `200` and byte-equal with its entries. The database createrepo_c
    wrote passes under each of the three types, under a name with its digest (`InspectFill`) and without (`PrepareFill`); with
    one byte changed under a name without a digest it is `502 upstream_integrity_mismatch`; `BeforeArtifact` announces the
    digest of its name and the checksum of the snapshot. The same database as `.gz` (the test's `gzipped`), and as `.zst` and
    `.xz` where the package's tests already have a writer, passes too: the four compressions real roots use. No new dependency
    for the test.
  - The row `"primary_db": false` of `TestR_RPM_016_AListThatIsNoXMLIsRefused` stays.
  - No integration case and no e2e case: nothing of a fill changes.
- **What the builder proves with the real tool:** (1) the fixture is the file createrepo_c wrote with `--database` in the pinned
  image of `make-fixtures.sh`, not one made by hand. (2) Once, not a test: through an RPM remote of the builder's own instance
  whose upstream is a small root built with `createrepo_c --database`, each of the three client images the e2e set pins
  (AlmaLinux 10, Fedora, openSUSE Leap 16) installs one package, and the remote then stores no database; `dnf reposync
  --download-metadata` of the AlmaLinux and the Fedora image ends with exit 0, its copy holds the three databases with the
  digests their names carry, and the remote stores them. The result goes into the spec's table of client behaviour with the
  page's tags. (3) No run with a client older than RHEL 8: it is not served.
- **Gate:** the unit packages `./internal/formats/rpm/...`; `go run ./internal/tools/coverage -check` and `-links`; the test
  that holds the manual's pages; the white-label scan. No integration area: no behaviour of a fill, a route or a stored
  document changes. The commit carries a test and a fixture, so it is `test:` without `[skip ci]`, not `docs:`; no release
  follows from it and none is needed.
- **Docs:**
  - Spec, `formats/rpm.md`:
    - The table "Client behaviour this page relies on": one row for who asks for the SQLite form (no client of R-RPM-023 for an
      install, a file lookup or a changelog; `dnf reposync --download-metadata` fetches every file `repomd.xml` names and fails
      when one is refused), tagged by the builder's run; one row [V-doc] for createrepo_c's `--database` (deprecated, off by
      default).
    - R-RPM-016, the bullet "No other server": "A file whose content is no XML passes" names the SQLite form of the lists as
      such a file, held to its name and to the checksum `repomd.xml` states, not read, with the Q- block and the gap; its line
      in the status paragraph; one acceptance criterion (the unit case).
    - R-RPM-023: one sentence below the table: the yum of Enterprise Linux 7 and older is not served (Q-RPM-5).
    - A Q- block "The SQLite form of a list is passed on as named, not read", with the three tables, the counts over the 75
      roots (47 name the form; 23 roots of four presets; what each option changes), and who asks for the form.
    - Q-RPM-215, option (a), "For": "No metadata file a client reads is passed on unexamined" becomes what the block decides:
      no file of `repodata/` passes because Quader could not open its compression.
    - Security notes, "A remote sends its clients nowhere else": the clause that the SQLite form of the lists, which no client
      of R-RPM-023 reads, is passed on unread (the gap).
    - The H- gap, after H-5002: "A remote passes the SQLite form of the package lists on without reading it". Component: the
      examination of a remote's metadata (R-RPM-016, the Q- block). Subject: `primary_db`, `filelists_db` and `other_db` of a
      root whose `repomd.xml` names them, 47 of 75 real roots. Each is the file the upstream names (its name's digest, the
      snapshot's checksum); its content is not read, so the check for another server, the rows, the shadowing check and the
      comparison with the XML list do not reach it. No client of R-RPM-023 reads it; `dnf reposync --download-metadata` copies
      it. Live. What makes it real: a client older than those of R-RPM-023, which Quader does not serve, together with an
      upstream that means harm or forged metadata where nothing but TLS protects them (H-4001). What would end it: a decision to
      serve those clients, with a reader that holds the form to the XML list; for one installation, a virtual repository over
      the remote, whose root Quader writes and which names no database.
    - `docs/decisions.md`: the block's row.
  - Security: `docs/security/remote-repositories.md`, the `rpm` row of what a fill inspects: its last column gains the SQLite
    form of the lists, unread, with the link to the gap; the page's list of gaps where it names the RPM ones.
  - Developer: `docs/developer/rpm.md` (the row of `remote_addresses.go` and `repodata/addresses.go`; the new fixture where
    the page lists those of `testdata/createrepo`; the test table); `test-cost.md` (the case: unit, milliseconds, 2.3 KB).
  - Manual: `docs/manual/formats/rpm.md`, after "It also does for a package list whose zchunk form is another list than the
    plain one.", three short sentences: a remote passes the SQLite databases some upstreams offer beside their package lists
    on as they are and does not read them; dnf and zypper do not use them, and `dnf reposync --download-metadata` copies them;
    the yum of Enterprise Linux 7 and older is not supported.
  - Plan: the package's rows.
- **Depends on / collides with:** after SRF-RPMZCKSAME-1 (`6b280e5d5b`, landed), which stands on SRF-RPMZCK-1 (`58f8cc6930`, in
  the landing chain `9c90e3089a`): it rewrote every place this package edits (R-RPM-016, Q-RPM-215's neighbours, the comments of
  `CheckAddresses` and `remote_addresses.go`, H-5002, the `rpm` row of `remote-repositories.md`, the manual's two sentences,
  `remote_addresses_test.go`). With the waiting packages it shares only `docs/decisions.md` and `docs/developer/test-cost.md`
  (every one of them, other rows) and `docs/security/remote-repositories.md` (`a26a1c6ecd`, `cfab4f996b`: other rows and a new
  section) [read: the files each commit names]. No file of `internal/formats/rpm` is touched by the landing chain or by a
  waiting package other than SRF-RPMZCKSAME-1. SRF-RPMSTAGE-1 and SRF-REFUSEDDOC-1 (queued) are not touched: no signature and no
  refusal changes.
- **What a user or administrator notices:** nothing in what Quader does. An RPM remote serves every root as before, the
  databases included. The manual and the security page now say that a remote does not read the SQLite databases, that dnf and
  zypper do not use them, and that the yum of Enterprise Linux 7 and older is not supported.
- **For the owner:** none.

### SRF-GEMREFUSED-1: Gems the gem client installs, current releases of csv, date, racc, strscan and webrick among them, can be pushed and get their version in a remote

- **Findings:** none of the report; reported by the builder of the shared tar reader's header guard on 2026-12-24 ("9 of 557
  real gems are refused by existing rules"). Its list of files was not kept. The pre-assessment and the decider found the causes
  again on larger samples: four, all in the one reader of a `.gem`.
- **Size:** S. About 90 lines in the gem reader, one option of the shared tar reader, the e-mail list of the `.rz` writer; unit
  tests; the pages that state the old rules. One commit.
- **What is built:**
  1. **A key may be written as Psych's `!binary` text.** `fields` of the gem reader reads a mapping's key as it reads a string
     value: YAML's string, or `!binary` (and `!!binary`) decoded. Keys are compared decoded, so one key in both spellings is a
     key given twice and refuses the gem, as two equal keys do today. It holds for every mapping the reader reads: the algorithm
     names and the member names of `checksums.yaml.gz`, the specification, its metadata. A key that is a number, a list or
     broken base64 stays refused. The digest check is unchanged: an algorithm other than SHA1, SHA256 and SHA512 is refused, a
     digest that differs is `ErrChecksum`.
  2. **A nil among the e-mail addresses keeps its place.** `email` may be a list that holds nil at some places. The
     specification Quader keeps records those places, the `.rz` of a local repository writes nil there, and the version's page
     lists the addresses alone. A nil entry of `authors` or `licenses` is left out. `cert_chain` stays strict: a nil there
     refuses the gem. How the places are kept in `gemfile.Strings` is the builder's; the form must be one that cannot contradict
     itself (the decider's prototype kept indexes beside the strings, which a stored row could get wrong), and the writer never
     fails on a stored row.
  3. **An empty platform is `ruby`.** `platform: ""` is read as the pure gem's platform, as R-GEMS-004 already says the platform
     is read ("as `Gem::Specification#platform=` reads it"). The original platform of such a gem is `ruby` too.
  4. **One CR LF may end a gem.** A new option of the shared tar reader, set by `gemfile.Read` and `gemfile.ReadSignatures` and
     by no other format: after the zeros that end a plain tar, exactly the two bytes CR LF and then the end of the file are
     admitted. Everything else stays refused with today's sentence: any other byte, a lone LF, CR LF twice, CR LF followed by
     zeros or by anything else. Without the option nothing changes for any format.
  5. **The sentences that call an unread gem an old one are corrected.** R-GEMS-017, Q-GEMS-42 and the comment of `InspectFill`
     say a gem Quader does not read is "an old one whose specification `gem build` no longer writes". The specification of csv
     3.3.9 names RubyGems 4.0.20 as its builder. They say afterwards what is true: a gem the reader's bounds or grammar refuse.
  6. **What stays as it is.** Every other rule of R-GEMS-004 and Q-GEMS-35: the closed list of tags, the bounds, the entries a
     gem may hold, no extension header, one gzip member per entry with nothing after it, the platform `current`, the date, the
     three checksum algorithms. Q-GEMS-42 stays: a gem a remote cannot read is stored without a version, with `gem.unread`.
- **Decisions** (the development agent's: three Q- blocks on `formats/rubygems.md`; the empty platform needs none, it is
  R-GEMS-004 as written). The counts: "the 4,104" are the pre-assessment's distinct real gems (the latest, the first and one
  older version of the 640 most downloaded names, and 1,849 files drawn from all listed ones), "the 1,339" the decider's (the
  latest release of 639 of those names, 638 files drawn with another seed from the 1,893,442 listed, and the 71 files the
  pre-assessment named). By the gem library's public source each of the four forms is one it reads (below).

  *A key written as `!binary`*

  | Option | Refuses of the samples | For | Against |
  |---|---|---|---|
  | (a) Every key is read as a string value is, `!binary` decoded and compared decoded (**chosen**) | 0 | one rule for keys and values; `str` reads `!binary` values already; a key in both spellings is refused as a key given twice is | a metadata key can hold bytes that are no text, as a value can today; the stored specification is cleaned of them in one place |
  | (b) Only in `checksums.yaml.gz` | 0 (by a scan of the 46 files, not run) | the narrowest change that reads the sample | two rules for one YAML reader; a metadata key written so by the same old Psych stays refused, with no gain |
  | (c) Keep the refusal | 46 of the 4,104; 12 of the decider's 1,277 drawn files (9 of 638 random ones, 1.4 %) | nothing to build | refuses about one gem file in seventy, built 2013 to 2018: jwt 1.5.4, diff-lcs 1.2.5, mime-types 2.1, open4 1.3.4, systemu 2.6.5; a signed one is "malformed" to the signature check |

  *A nil among the entries of a list of texts*

  | Option | Refuses of the samples | For | Against |
  |---|---|---|---|
  | (a) In `email` the nil keeps its place, in `authors` and `licenses` it is left out, in `cert_chain` it refuses (**chosen**) | 0 | the place carries meaning: csv 3.3.9 names two authors and, as their addresses, nil and one address; the `.rz` holds the list as the gem does, which Q-GEMS-36 promises for a gem a current RubyGems built | a few lines more in the kept specification and the `.rz` writer |
  | (b) Left out everywhere but `cert_chain` (the pre-assessment's) | 0 | the least code | the `.rz` of a local pairs the one address with the first author; Q-GEMS-36's sentence is no longer true for current releases of five gems Ruby ships |
  | (c) Read as an empty string | 0 | keeps the place without a new field | an address that is no address on the page and in the `.rz`; not what the gem holds |
  | (d) Keep the refusal | 14 of the 4,104; 5 of the 639 latest releases; 177 of the 193 versions of csv, date, racc, strscan and webrick | nothing to build | current releases of gems every Ruby installation holds cannot be pushed and have no version in a remote |

  *Bytes after the end of the tar*

  | Option | Refuses of the samples | For | Against |
  |---|---|---|---|
  | (a) Exactly one CR LF as the file's last two bytes, for a gem only (**chosen**) | 0 | the five real files end in exactly 1,024 zeros and CR LF; two fixed bytes have one reading and no room for a second format; every other format keeps "only zeros" | one more option on the shared reader, for gems of 2005 to 2007 |
  | (b) Any rest shorter than one tar block | 0 | a structural reason instead of two named bytes | admits what no real gem holds, and bytes no reader of Quader looks at |
  | (c) Stop at the end marker and ignore the rest | 0 | refuses nothing the client reads | bytes no reader of Quader looks at; what R-ARCH-028 exists to refuse |
  | (d) Keep the refusal | 5 of the 4,104 (escape 0.0.1 and 0.0.4, mocha 0.5.1, rspec 0.5.6, meta_project 0.4.13) | no shared code touched | escape 0.0.4 is the latest release of one of the 640 most downloaded gems; two bytes that no tar reader reads protect nothing |

  **Chosen:** (a), (a) and (a), and the empty platform as R-GEMS-004 says, in one package.

  **Why:** a real, installable gem that Quader refuses is a defect unless the rule protects something that matters more, and
  none of these four does. The rules on keys and on list entries were never decided: R-GEMS-004 does not state them, it names
  SHA1 of older RubyGems as accepted, and `str` reads `!binary` values, so only keys were left out. The empty platform
  contradicts the page as written. What the rules are for stays: a key twice in any spelling is refused, the digests are
  compared as before, a nil certificate is refused, and after a gem's end two fixed bytes are admitted and nothing else. The nil
  keeps its place because it is information (which author has no address) and because the format page promises Ruby's bytes for
  a gem a current RubyGems built; leaving it out would be the cheaper code and the wrong `.rz`. The weight of the package is on
  the remote side: today every version of webrick, csv, date, racc and strscan is stored without a version, so no version page,
  no licence, no dependency and no vulnerability block of a stored download reaches it.

  **Checked in the code by the decider** (a scratch copy of 9c90e3089a with the code of cfab4f996b and the tar reader of
  4c49decbfe; both apply without a conflict):
  - One reader: `gemfile.Read` is called by the push, the deploy and the screen's upload (`push.go:254`), `Inspect`
    (`format.go:120`), a remote's fill (`hooks_remote.go:70`) and the signature scheme (`gemx509.go:113`); `ReadSignatures`
    (`gemfile.go:143`) walks the tar a second time for `signatures.go:75`. No other code walks a `.gem`.
  - Keys: `fields` (`gemfile/yaml.go:152`) admits only a key tagged `!!str`; `str` (`:182`) decodes `!binary` for values.
    `verify` (`gemfile.go:282`, `:295`) reads the algorithms and the members through `fields`. In open4 1.3.4, diff-lcs 1.2.5
    and jwt 1.5.4 the algorithm name is `!binary "U0hBMQ=="` and each digest `!binary |-`; jwt has SHA1 in `!binary` and SHA512
    plain in one file. A scan of the 46 such gems of the 4,104: every one has a `!binary` algorithm name, none a `!binary`
    member name, none a `!binary` key in `metadata.gz`.
  - Nil entries: `strings1` (`yaml.go:223`) calls `str` on every entry; `authors`, `licenses` and `cert_chain` share it through
    `strs`. csv 3.3.9 (its specification names RubyGems 4.0.20) holds a nil and one address in `email`, webrick 1.9.2 (3.6.9)
    two nils and one address beside three authors, date 3.7.1 a nil alone, racc 1.8.1 and strscan 3.2.1 a nil first. `Strings`
    (`spec.go:47`) is read by the `.rz` writer (`marshal.go:289`) and the page (`view.go:233`) only; the stored specification is
    cleaned as a whole (`formatdata/rubygems/store.go:151`).
  - The end of the tar: `finish` of 4c49decbfe (`untrusted/tar.go:470`) refuses the first byte after the zeros that is not zero;
    Q-ARCH-1601 there says "after a plain tar … no byte may follow". All five gems parsed: each ends in 1,024 zeros and CR LF,
    built by RubyGems 0.8.11 to 0.9.2, dated 2005 to 2007.
  - The empty platform: `mappedPlatform("")` (`yaml.go:321`) falls to `gemver.NewPlatform("")`, whose last line gives the os
    `unknown` (`platform.go:121`). In a remote `servedAs` (`hooks_remote.go:102`) then compares the path's `ruby` with `unknown`
    and `InspectFill` answers `502 upstream_package_mismatch` (`:86`). faker 0.1.0, polyglot 0.1.0 and googlereader 0.0.3 hold
    `platform: ""`, written by RubyGems 0.9.5 in late 2007. `yank.go:194` returns before `canonicalPlatform` for an empty
    platform, and `marshal.go:247` gets stored platforms only.
  - A remote and an unread gem: `InspectFill` turns a `422` of the reader into `gem.unread` (`:72` to `:77`), `commitFill`
    records only the properties (`:133`). `Enforcer.Decide` returns the empty block for version 0
    (`vuln/enforce/enforce.go:140`), and a stored file's download asks it with the item's version (`files/download.go:198`,
    `formathost/signature_gate.go:136`).
  - By run, before: of the 639 latest releases 9 are refused (csv 3.3.9, date 3.7.1, racc 1.8.1, strscan 3.2.1, webrick 1.9.2;
    open4 1.3.4, polyglot 0.3.5, systemu 2.6.5; escape 0.0.4), of the 638 random files 9, all for `!binary` names; of the 71
    named files 65 are refused and 3 named `-unknown`. A remote's fill stores the 65 unread and turns the 3 away with `502`.
  - By run, the prototype (93 lines in): 0 of the 1,339 refused, every fill stored with its version, the three empty platforms
    under their own names. Three files are still stored by a push under another name, as Q-GEMS-64 says (ed25519 `jruby`, pry
    `i386-mswin32`, rjb `mswin32`). The unit tests of `./internal/formats/rubygems/...`, `./internal/formats/untrusted/` and
    `./internal/signatures/scheme/gemx509/` pass unchanged. The pre-assessment's 16 crafted cases behave as it says: a lone LF,
    CR LF twice, CR LF then zeros or a second gem, a stray `x`, one algorithm in both spellings, MD5, broken base64, a nil
    certificate and a number as a key are refused; a wrong digest under a `!binary` name is still `ErrChecksum`.
  - Read, the gem client's public source: `Gem::Platform.new` maps `ruby`, nil and the empty string to `ruby`; the five gems
    with CR LF at their end are read; `yaml_initialize` sets the members as the YAML holds them, so a nil in `email` stays a
    nil; `authors=` keeps strings only and `license=` stores what it is given; `Gem::Package#verify_checksums` looks each
    algorithm up by its name; Psych decodes `!binary`, also for a key. So the library reads each of the four forms.
  - The `.rz`: with the nil places kept, the prototype writes the e-mail list of csv 3.3.9 as nil and the address, in the order
    of its two authors; with the nil left out the address would stand at the first author's place.
  - Where the pre-assessment was wrong or is changed: a nil e-mail entry is kept, not dropped (its option A would write a `.rz`
    that pairs an address with the wrong author); three Q- blocks, not two; meta_project 0.4.13 ends as the other four do, now
    parsed whole; the gems with CR LF are of 2005 to 2007, not "about 2007"; the strictness of `cert_chain` is a parameter (its
    prototype tested the field's label, as it said itself). Its counts, its trace and its four causes hold: 20, 13 and 4
    refusals in the first set, 26, 1 and 1 in the second, and 177 of 193 versions of the five gems.
  - Not checked by the decider: the builder's own nine files; a gem client against a running Quader (the builder's proof below);
    the integration areas; the 4,104 files themselves (only the results of their read); gems over 12 MB (one of the 640) and
    random files over 1.5 MB (62 of 700); a nil in `authors` or `licenses` in a real gem (none in either sample); the years of
    the gems with `!binary` names beyond three files (2013, 2014 and 2016; "2013 to 2018" is the pre-assessment's); that the
    gate before a remote's first fetch decides by name and version, as the pre-assessment read.
- **Where:** `internal/formats/rubygems/gemfile/yaml.go` (`fields`, `strings1` and `strs` with what a nil entry is,
  `mappedPlatform`), `spec.go` (`Strings`), `gemfile.go` (the option in `Read` and `ReadSignatures`, the package comment);
  `internal/formats/rubygems/marshal/marshal.go` (`email`); `internal/formats/rubygems/view.go` only if the form of `Strings`
  changes; `internal/formats/rubygems/hooks_remote.go` (the comment of `InspectFill`); `internal/formats/untrusted/tar.go` (a
  `TarOption`, `finish`). No migration: the stored specification gains an optional member.
- **Tests:** unit only, gems under 1 KB built in the test and two files the real tool made; milliseconds each, under a second
  for all; no integration case, no client leg, nothing per format.
  - `rubygems/gemfile`, read: `!binary` algorithm names with the right digests, in the exact form of the real files; a nil
    first, a nil between and only a nil in `email`, with the places kept; a nil in `authors` and in `licenses` left out;
    `platform: ""` is `ruby` with the original platform `ruby`; a gem that ends in CR LF, through `Read` and `ReadSignatures`.
  - `rubygems/gemfile`, refused: a wrong digest under a `!binary` name (`ErrChecksum`); one algorithm, and one specification
    member, in both spellings ("twice"); a `!binary` key of broken base64; a nil in `cert_chain`; LF alone, CR LF twice, CR LF
    and zeros, CR LF and a second gem. The rows "a key that is no string" and "data after the tar" stay as they are.
  - `rubygems/gemfile/testdata`: one gem `gem build` wrote from a specification with `email = [nil, "dev@example.com"]`
    (`make.rb` extended, about 4 KB) joins `TestR_GEMS_004_TheGemsOfTestdataRead`.
  - `rubygems/marshal`: the `.rz` of that gem equals the one Ruby wrote (a fixture of a few hundred bytes beside the others).
  - `untrusted` (`tar_end_test.go` of 4c49decbfe): CR LF after a plain tar is refused without the option and admitted with it;
    with it one byte more, CR LF before the zeros, and CR LF after a gzip-compressed tar are refused.
  - `rubygems` (`last_part_test.go` of cfab4f996b): a remote stores a gem with an empty platform at the pure gem's path; a gem
    with `!binary` names gets its version and no `gem.unread`.
  - `signatures/scheme/gemx509`: one row, a signed gem whose `checksums.yaml.gz` uses `!binary` names is read.
  - Cost: the unit tier gains under a second in every CI leg that runs it. With 25 formats nothing more: the option is off for
    every other format.
- **What the builder proves with the real tool:** against its own instance, with the gem client.
  1. Through a remote of rubygems.org: install webrick 1.9.2, open4 1.3.4, escape 0.0.4 and faker 0.1.0. Each installs, each has
     its version's page and no `gem.unread`; faker answered `502` before.
  2. Into a local repository: `gem push` the same four files and csv 3.3.9 as downloaded (`422` before for four of them), then
     install each from the local. The local's `.rz` of csv 3.3.9 holds the e-mail list with its nil place, as the gem does.
  3. A signed gem with `!binary` names (diff-lcs 1.2.5) pushed to a local: its signatures are detected and judged, not
     "malformed".
  4. Once, not a test: the reader over the latest release of at least the 500 most downloaded gems and over every version of
     csv, date, racc, strscan and webrick; none refused is expected, and the counts go into the decision blocks. A refusal for a
     fifth cause is reported before the landing, not landed around.
- **Gate:** `rubygemslocal`, `rubygemsremote`, `rubygemsvirtual`, `conventions`. The other formats read through the shared
  reader with the option off; their unit tests in `make test` cover them.
- **Docs:**
  - Spec `formats/rubygems.md`: R-GEMS-004 (a key or a value may be `!binary` text; a nil place in `email`, a nil left out of
    `authors` and `licenses`; the empty platform; one CR LF at the end; the acceptance rows); R-GEMS-006 (`email` in the `.rz`
    with its nil places); R-GEMS-017 and Q-GEMS-42 (the sentence on old gems); the table of client behaviour (the four facts,
    with their source); three Q- blocks; one H- gap: a gem a remote stored unread has no version, so the vulnerability block of
    a stored download does not reach it, with H-4239's last sentence pointing there.
  - Spec `architecture.md`: R-ARCH-028 (the sentence on `NewTarGz`: a gem's reader admits one CR LF) and the sentence of
    Q-ARCH-1601 on a plain tar.
  - `docs/decisions.md` (the rows); `docs/developer/rubygems.md` (the reader's rules); `docs/developer/formats.md` (the row
    "After the archive" of the readers' table); `docs/developer/test-cost.md` (the new rows).
  - Security: `docs/security/remote-repositories.md` where it speaks of a RubyGems remote's unread gem.
  - Manual `formats/rubygems.md`: the sentence on `gem.unread` (what such a gem is, and that removing the cached file reads it
    again after an upgrade). The guide's troubleshooting page only if it names one of these refusals.
- **Depends on / collides with:** built on the tip that holds chain 13 (9c90e3089a: the header guard, `NoExtensionHeaders`),
  SRF-GEMPLATFORM-1 (cfab4f996b, and its rework for the Files tab) and SRF-REALPKG-1 (4c49decbfe, which rewrites `finish` and
  adds `tar_end_test.go`; 083a208bdb stands below it). Shared files: `internal/formats/untrusted/tar.go` and `tar_end_test.go`
  (4c49decbfe; SRF-TFSYMLINK-1 if it touches the reader's options), `hooks_remote.go` and
  `last_part_test.go` (cfab4f996b), `docs/spec/formats/rubygems.md`, `docs/spec/architecture.md`, `docs/decisions.md`,
  `docs/developer/test-cost.md`, `docs/developer/rubygems.md`, `docs/manual/formats/rubygems.md`. SRF-REFETCH-1 (a26a1c6ecd) is
  no collision: what a replica remembers of a refusal is gone with the restart of an upgrade.
- **What a user or administrator notices:** `gem push`, a deploy and the screen's upload take csv, date, racc, strscan and
  webrick in their current releases, gems built from 2013 to 2018 whose checksums are written as `!binary`, and a few gems of
  2005 to 2007; until now `422 rubygems_invalid_gem`. In a remote these gems get their version: its page, licence, dependencies,
  cleanup and the vulnerability block of later downloads; a version an advisory blocks is then refused where it was served.
  faker 0.1.0 and gems like it install through a remote (`502` before) and are stored by a push under their own file name. No
  screen and no setting changes. A gem a remote stored unread before the upgrade stays so until its cached file is removed.
- **For the owner:** nothing to decide. An installation whose RubyGems remote already holds one of these gems shows it without a
  version until the cached file is removed there. One line for the release notes: real gems that were refused or left without a
  version are read.

### SRF-TFSYMLINK-1: Terraform modules whose repository holds symbolic links, such as Google's `vm`, `lb-http` and `cloud-nat` and IBM's modules, can be installed through a remote

- **Findings:** none of the report; reported by the builder of the shared tar reader's guard ("4 of 300 real Terraform modules
  are refused for symbolic links"). The find holds and is larger than reported. Of the 300 most downloaded modules of the public
  Terraform registry, latest version each, Quader refuses 20 of the 299 that could be fetched, and 34 of 599 of the first 600:
  every one for a symbolic link, none for another reason [pre-assessment's sample; eight of its archives fetched and read again
  by the decider]. The first refused module stands at rank 36. The obvious fix, to admit the links and hand them on, is wrong:
  the clients create no link when they unpack an archive, so such a module would arrive with an empty file in the place of every
  link.
- **Size:** M: a resolver of links (about 250 lines) for the two writers, a second pass in the rewrite of GitHub's and
  Mercurial's archive, the Git tree's case, one option on two readers, unit tests with archives below 2 KiB, the pages. No
  migration, no setting, no screen. One commit. Priority high: one in fifteen of the most used modules cannot be installed
  through a remote, and a client has no way past the remote (Q-TF-100).
- **What is built:**
  1. **A link becomes what it names, in the archives Quader writes itself.** These are three: the rewrite of GitHub's archive,
     the rewrite of a Mercurial archive (both `repackModule`) and the archive of a Git commit's tree (`writeTree`). A relative
     link is resolved against its own folder, step by step and through other links, at most 40 links on the way. A link to a
     file is stored as a regular file with that file's content and mode. A link to a folder is stored as that folder with
     everything below it, the links below it resolved the same way. The stored archive holds no link, so the rule of a stored
     archive that Quader wrote stays "regular files and directories only".
  2. **Refused**, `502 upstream_failed`, nothing stored. The sentence names the entry as the repository names it, without
     GitHub's top directory, and the link's target:
     - a link with an absolute target, and one that leaves the repository. "Inside" is measured from the repository's root: in
       GitHub's and Mercurial's archive that is the top directory, not the archive's root, so `../y` in a link at the
       repository's root is refused;
     - a link to a folder that holds the link itself (its parent, an ancestor, the root);
     - a link at the name of another entry, and an entry below a link (the shared reader's rule, Q-ARCH-1597);
     - a link whose target the archive does not hold, when the link's name is that of a configuration file (`*.tf`, `*.tf.json`,
       `*.tofu`, `*.tofu.json`). The sentence says that the archive does not hold the target and that a Git submodule's files
       are not part of it.
  3. **Left out.** Any other link whose target the archive does not hold is left out of the stored archive: a target that is
     missing, a link to itself, a ring of links, a chain of more than 40. One log line per archive names how many links were
     left out and the first of them.
  4. **The bounds hold for the copies.** The copies count with the archive's own entries against the format's 10,000 entries and
     1 GiB of expanded bytes, and they are counted before the first copy is written, so links that double a folder again and
     again end at the bound and not in the store. `writeTree` counts every byte it writes against the same 1 GiB, also for a
     tree without a link: today it has no bound of bytes, and a tree may name one large blob under 10,000 names.
  5. **How the rewrite reaches a link's target.** The upstream's body is a stream, and a link may stand before or after what it
     names. The rewrite keeps the upstream's compressed bytes while they pass, up to 64 MiB, the bound the Git path already
     holds in memory (`defaultGitBounds.Bytes`). The first pass writes every file and folder as today and notes the links. Only
     if the archive holds a link a second pass reads the kept bytes and writes the copies. An archive without a link gives the
     bytes it gives today, and one above 64 MiB streams through as today with nothing kept. An archive above 64 MiB that holds a
     link is refused with a sentence that says so. The content of a target is held once for all its copies and counts against
     the reader's bound of bytes in memory. The builder may reach the targets another way that is bounded as tightly; the cases
     under Tests decide.
  6. **The same upstream bytes give the same stored bytes**, with links as without: the copies are written in a fixed order.
  7. **The Git tree.** An entry of mode `120000` is a blob whose content is the target. The commit's objects are in memory, so
     the target is looked up in the tree and written in the link's place, by the same resolver and the same rules. A submodule
     and a `.git` entry stay refused.
  8. **An archive stored as its upstream served it may hold contained links.** This is the archive of an HTTPS address, of an S3
     or a GCS object, and a `tar.xz` or `tar.bz2` that Quader only compresses again. `readRemoteArchive` reads it with
     `untrusted.ContainedSymlinks()`: a relative link that stays inside the archive is admitted and the archive is stored
     unchanged; an absolute link, one that leaves the archive, a hard link and an entry below a link stay refused. Quader never
     follows a link when it reads: `tarNames` gets a case for a link, which has no content, and a README or a configuration file
     that is a link is not shown and not counted on the module's page. A link in a zip stays refused: the shared zip reader has
     no option for it.
  9. **An upload stays refused, with a sentence that says what to do:** "The archive is refused: "modules/net/variables.tf" is a
     symbolic link. Terraform and OpenTofu create no link when they unpack an archive. Pack the files the links name (tar -h;
     zip without -y)." It is `422 terraform_invalid_archive` as today, for a tar and for a zip, also through a virtual
     repository.
  10. **The reindex reads what a fill stored.** `moduledoc.FromTarGz` takes `untrusted.GlobalHeaders()` and
      `untrusted.ContainedSymlinks()`: a version copied from a remote into a local repository may hold the header `git archive`
      writes first, and now a contained link. Without the options the reindex documents such a version as nothing.
  11. **The gap.** One H- gap on `docs/security/terraform.md`, with a line in `open.md`: what Quader stores of a GitHub
      repository is not its clone in two points. The files of a Git submodule are not in GitHub's archive (that holds today, for
      every repository with a submodule), and a link whose target the archive does not hold is left out. A note at H-4988 of
      `architecture.md`: a Terraform archive stored as served may hold a link whose target passes through another link; the
      format's clients create no link, a person who unpacks the archive by hand does.
- **Decisions** (the development agent's: a Q- block on `formats/terraform.md` that a link of a repository becomes a copy, with
  the first, the second and the fourth table; a Q- block there for the archives stored as served and the upload, with the third
  table; notes at R-TF-004, R-TF-017, Q-TF-60, Q-TF-61, Q-TF-102 and Q-TF-110):

  *What a link of a repository becomes in an archive Quader writes*

  | Option | For | Against |
  |---|---|---|
  | (a) A copy of what it names: a file for a link to a file, the folder with everything below it for a link to a folder (**chosen**) | at every path the client reads what it reads in a clone [run: a crafted module and two real ones install at a path below a linked folder]; refuses 0 of the 34 [pre-assessment's prototype; 7 of them run again by the decider]; the stored archive keeps the rule "no link", so the scan, the reindex, the copy and the page need no rule for links; Quader writes these archives itself already (Q-TF-61, Q-TF-102), so no upstream bytes are given up; the page shows the README, the inputs and the outputs of a linked file as those of its target | the largest option; the rewrite keeps the upstream's body until its end; the archive grows by the copies (0 to 23 % in the sample [pre-assessment]) |
  | (b) Kept as a link (`ContainedSymlinks`, a link entry written) | the smallest change; refuses 0 of the 34; the option seven other formats' readers set | the clients create no link from an archive: a link in a tar is unpacked as an empty file [read in the unpacker's public source; run with the client]. 16 of the 34 hold links that lead somewhere: a path below a linked folder cannot be installed, a linked configuration file is empty. The install reports nothing and the configuration fails later, or a file read by a template is empty: worse than today's refusal, and against Q-TF-60 |
  | (c) Refused as today, with a sentence that names the file and the reason | very small; no wrong module can be served | 20 of 299 and 34 of 599 of the most used modules stay refused, and a client cannot go past the remote (Q-TF-100); the reason for the refusal can be removed |
  | (d) Every link left out | small; no link in the store | a linked configuration file is missing without a word: 691 of the 768 links are named as configuration files; a path below a linked folder is not found |

  *A link whose target the archive does not hold*

  | Option | For | Against |
  |---|---|---|
  | (a) Left out and logged; refused when its name is that of a configuration file (**chosen**) | 19 of the 34 hold such links, 55 in all, and none is a configuration file: 18 modules of `terraform-ibm-modules` link `Makefile`, `ci` and `.pre-commit-config.yaml` into a Git submodule that GitHub's archive leaves out, one module links a notes file; Terraform reads none of them; a missing configuration file is the one case that can change a plan without an error, and it is refused with the reason | a difference from the clone stays for these files (the H- gap); a module with such a link to a configuration file in a folder nobody uses is refused: none in the sample |
  | (b) Refused always | never serves an archive that lacks an entry the repository has | 10 of 299 and 19 of 599 stay refused for a Makefile and a CI folder; GitHub's archive already lacks a submodule's files today, so the strictness holds a line Quader does not hold |
  | (c) Left out always | no refusal at all | a configuration file whose target lies in a submodule is in the clone and would be missing here: the plan can lose resources without an error |
  | (d) Written as an empty file | what a client makes of a link in an archive | states content the repository does not have; an empty configuration file hides the same loss as (c) |

  *An archive stored as its upstream served it, and an upload*

  | Option | For | Against |
  |---|---|---|
  | (a) Stored as served with contained links admitted, never followed by Quader and not shown on the page; an upload refused with a sentence that says what to do (**chosen**) | the client gets from Quader the bytes it gets from the upstream, and makes the same of them, so Q-TF-60's rule holds without a rewrite; a module that installs directly is no longer refused; an upload's publisher can act before the immutable version exists (R-TF-003), with one flag of the packer | two rules in one format, which the pages show as one table; no real archive of this kind was measured: all 600 locations of the public registry are GitHub's |
  | (b) Both admitted | one rule | a published version with links is immutable and installs with empty files, and nobody is told; the publisher is the one who could have packed it right |
  | (c) Both refused as today, with a better sentence | no link in the store at all | refuses an upstream's archive that a client installs directly, for a rule that changes nothing of what the client gets |
  | (d) Copies in these too | one behaviour for every source | the stored bytes are no longer the upstream's or the publisher's: a location's `checksum=` and the digest answered to the publisher would name other bytes, and a client would install other content through Quader than directly |

  *How the rewrite reaches a link's target*

  | Option | For | Against |
  |---|---|---|
  | (a) The upstream's compressed bytes are kept while they pass, up to 64 MiB; a second pass only when the archive holds a link (**chosen**) | no second request; an archive without a link gives today's bytes; the bound is the one the Git path holds in memory already; the largest of the 600 archives is 9.7 MB and the largest with a link 0.9 MB, the median 43 KB [pre-assessment's sample] | the rewrite no longer keeps nothing: up to 64 MiB per running fill |
  | (b) Fetch the archive a second time | nothing kept | a second request per module with links; at a branch or a tag the second answer may be another tree |
  | (c) Keep every file's content until the archive's end | one pass | up to the format's 1 GiB in memory |
  | (d) Fetch a repository with links over Git instead | the Git path has the objects in memory | the links are known only after the first fetch; the Git path refuses a submodule, which 18 of the 34 hold |

  **Chosen:** (a), (a), (a) and (a).

  **Why:** Features come first (rules.md, hard rule 10), and a module the public registry serves and the client installs must
  not be refused unless the rule protects more than it costs. It did protect something. Q-TF-60 states the rule: "Quader serves
  a version itself only when what it serves is the tree the client would have fetched from the location", and "the translation
  must never change what a configuration installs". For a `git::` location the client clones, and the clone holds the links;
  Quader answers with an archive, and the client creates no link from an archive [read, run]. So a link handed on would break
  the module at the user, without a word at the install. The refusal avoided that by taking the whole module away. A copy
  removes the reason instead of the module: at every path of the tree the client finds the bytes it finds in the clone. It costs
  no principle, because Quader writes these archives itself since Q-TF-61 and Q-TF-102. A link without a target is left out
  because every one in the sample is a file Terraform never reads, and refusing there would keep half of the defect; the one
  exception is a configuration file, whose absence can change a plan silently, and no module of the sample has that case. An
  archive stored as served is no translation: refusing it protects nothing the client would not get anyway. An upload is the one
  place where a person can still act, and where a silent result would be immutable, so it keeps the refusal and gets the reason
  and the remedy in its sentence. The shared option `ContainedSymlinks` exists for formats whose own client creates the links
  and checks them (Q-ANS-91); Terraform's clients create none, so the same rule would be the wrong one here, and the owner's
  rule that a decision at one format holds for every format (2026-11-19) is met by its reason, not by its letter. No decision of
  the owner is changed: Q-TF-100 and Q-TF-101 stand. R-TF-004's link rule, Q-TF-60, Q-TF-61 and Q-TF-102 are the development
  agent's; this package keeps the first for uploads and for what Quader writes, and replaces "a symbolic link is refused" of
  Q-TF-102.

  **Checked in the code by the decider** (the tree the package is built on; runs on 2026-12-24 in a copy of it):
  - Which rule refuses: R-TF-004 ("regular files and directories only (no symbolic or hard link, no device)"), repeated in
    R-TF-017 for every stored archive and for a Git tree, and in Q-TF-102. In the code: `TarReader.admit`
    (`internal/formats/untrusted/tar.go`, the case `tar.TypeSymlink` without the option: `entry "…" is a link`); `writeTree`
    (`internal/formats/terraform/git_pack.go`, mode `120000`, a sentence of its own); the shared zip reader for a zip.
  - `repackModule` (`module_repack.go`) reads with `GlobalHeaders` only and writes to a pipe as it reads: nothing of the
    upstream is kept. GitHub's and Mercurial's archive go through it (`acceptModuleArchive` of `remote_modules.go`).
    `readRemoteArchive` reads every stored archive of a remote again, whatever its source, through `tarNames` with
    `GlobalHeaders` or through `zipNames`, and drops the names: a remote's archive needs no configuration file at its root.
    `hasRootConfig` is called by the upload alone. A `tar.xz` and a `tar.bz2` are only compressed again (`transcodeArchive`), so
    their links reach `readRemoteArchive` as an HTTPS archive's do.
  - `tarNames` (`archive.go`) has no case for a link: with the option alone it calls `Stream` for a link and the reader answers
    "the current entry has no content" [run on seven real archives]. `moduledoc.FromTarGz` skips a link already and sets no
    option; the reindex of a local repository calls it (`internal/formatdata/terraform/reindex.go`). The copy of a version links
    files and reads no byte (`copy.go`).
  - `treeArchive` and `writeTree` bound the entries (10,000) and the depth (64), and no bytes: a file is written once per name
    that names its blob. What comes before the stored archive's check is then bounded only by what the engine takes of a fill,
    which the decider did not read.
  - The shared reader's link rules (`tar_links.go`, `Entry.Linkname`, `Entry.Mode`, `ErrThroughLink`) are on `main` already; it
    measures a link's target from the archive's root, so in GitHub's archive a link `../y` at the repository's root counts as
    inside [run: the pre-assessment's prototype leaves it out as missing]. The scan's unpacker passes a link over
    (`internal/malware/unpack/unpack.go`, `carriesContent`).
  - By reading the clients' unpacker (go-getter's public source, `decompress_tar.go` and `decompress_zip.go`): a tar entry that
    is no directory is written with `copyReader(path, tarR, mode, …)`, whatever its type, so a link, which has no content,
    becomes an empty regular file; a zip entry's bytes are written, which for a link are the target's path.
  - By run, the real reader over eight real archives, fetched once from `codeload.github.com` at the commits the registry's
    download answers name and deleted afterwards: `repackModule` refuses `terraform-google-modules/vm/google` 15.4.1,
    `terraform-ibm-modules/cbr/ibm` 1.37.8, `kube-hetzner/kube-hetzner/hcloud` 3.4.0, `chainguard-dev/common/infra` 1.132.4,
    `claranet/detectors/signalfx` 1.35.0, `fpco/foundation/aws` 0.9.16 and `moritzzimmer/lambda/aws` 8.7.0, each with `entry "…"
    is a link`, and reads `terraform-aws-modules/kms/aws` 4.2.2. The sizes are those of the pre-assessment's sample. The `502`
    cuts the entry's name at 80 bytes, behind GitHub's top directory of some 60, so the sentence does not show which file it is.
  - By run, the pre-assessment's two prototypes over the same eight: with the links kept none is refused and the page of
    `claranet/detectors` counts 3,161 inputs of its submodules; with copies none is refused, every written archive passes
    today's strict check without any option, the same page counts 3,905, `cbr` gets 5 copies and leaves 3 links out,
    `fpco/foundation` gets 524 copies (610 to 750 KB), and the archive without a link has the same length as today's.
  - By run, the Terraform client against a file server on the loopback address and a local Git repository, a module of five
    entries with `modules/net/variables.tf -> ../../shared/variables.tf` and `profiles -> modules`: from the tar.gz with links
    both links are unpacked as empty regular files, the install fails on the caller's argument for the linked variable, and
    `//profiles/net` is not found; from the tar.gz with copies and from the clone the module is valid at both paths, and the
    clone keeps the links. The same client on the prototypes' archives of two real modules: `//profiles/fscloud` of `cbr` and
    `//tf-modules/ami-ubuntu` of `fpco/foundation` fail with the links kept (`Makefile`, `ci` and `tf-modules` are empty files)
    and install with copies, the profile of `cbr` with its sources `../../modules/…` resolved.
  - By the pre-assessment's kept sample (its tables recomputed by the decider): 600 modules, 189 MB, all 600 locations of the
    form `git::https://github.com/…?ref=<commit>`, one not fetched (`404` at GitHub). 768 links in 34 modules: 710 to a file, 3
    to a folder, 55 without a target; all relative and inside the repository, none absolute, no hard link; 174 lead through
    another link; 691 are named as configuration files, and none of those lacks its target. Links below `modules/`, `profiles/`
    or `common/`, or a linked folder at the root, in four modules (`chainguard-dev/common`, `claranet/detectors`,
    `fpco/foundation`, `cbr`); in the others in `test/`, `examples/` or at the root. 18 of the 600 hold a `.gitmodules`, all
    among the 34. The 20 of the first 300 carry 3.1 % of its downloads.
  - Where the pre-assessment was wrong or is changed: (1) "it needs the link rules of the shared tar reader from that chain":
    the link rules are on `main`; the chain brings the guard over the header blocks and changes comments and sentences in the
    files this package edits. (2) "init reports success, then validate fails": in the decider's run of the same shape the
    install itself fails; either way the module is broken. (3) "`hasRootConfig` ignores links" is needed nowhere: only the
    upload calls it, and the upload keeps refusing links. (4) "user-visible sentences with a German form": the guide is embedded
    English Markdown and the error catalogue's text is English; no German form of either was found. (5) "a remembered refusal
    may outlive the update": the package that remembers refusals keeps them five minutes in a replica's memory, and a restart
    asks the upstream again (its commit message). (6) Its prototype writes no folder entry for a linked folder and leaves `../y`
    at the repository's root out as missing; the frame asks for the folder and for the refusal. (7) Added: `writeTree` has no
    bound of bytes, which the counter of point 4 closes. (8) The fourth table is added: the pre-assessment set the kept body
    without options.
  - Not checked by the decider: the counts of the 600 beyond the eight fetched again; the pre-assessment's look at 100 provider
    zips (386 entries, no link); OpenTofu (no binary on the machine; its unpacker is the same library by the spec's table of
    client behaviour); an install through a running Quader; the Git tree's form and the kept body, which no prototype built;
    whether a Mercurial archive holds links as a tar's links; a real HTTPS archive with a link; an as-served archive whose link
    stands after entries below its name, which the shared reader admits and the client would fail on; what the engine bounds of
    a fill's body before the inspection.
- **Where:**
  - `internal/formats/terraform/module_repack.go`: `repackModule` (the option, the links noted, the second pass),
    `stripTopDirectory` and `acceptGitHubArchive` (the kept body, the log line), the head comment ("The rewrite streams: nothing
    is kept in memory…" no longer holds). A new file beside it, for example `module_links.go`: the resolver, used by both
    writers: names, types and link targets in; for each link the entries it stands for, "not held", or a refusal out.
  - `internal/formats/terraform/git_pack.go`: `writeTree` (mode `120000`, the count of bytes), `treeArchive`, the head comment.
  - `internal/formats/terraform/archive.go`: `tarNames` (a link has no content), the upload's sentence in `readArchive` or
    `archiveError`. `remote_modules.go`: `readRemoteArchive` (the option, the comment).
  - `internal/formats/terraform/moduledoc/moduledoc.go`: `FromTarGz` (the two options).
  - `test/terraformstub/corpus.go` and `test/gitstub/gitstub.go`: one link each (the Git test server writes no mode `120000`
    today).
  - No change in `internal/formats/untrusted`, `provider_zip.go`, `providerdocs/read.go`, `virtual_*.go`, `copy.go`, `web/`.
- **Tests:** unit for everything new: about 45 rows, archives below 2 KiB and packs below 4 KiB built in the test, milliseconds
  each, well under a second for all; they run in `make test`. No new integration case and no new client case; with 25 formats
  the cost is the same, since the rule is Terraform's own.
  - `terraform`, the rewrite (a table over `repackModule`): a link to a file before and after its target; to a folder with a
    subfolder (the folder entries are written); through another link, and a path that steps through a linked folder; a link
    without a target, to itself, a ring of two, a chain of 41: left out, the rest stored; the same four named `x.tf`: refused,
    the sentence names the entry and the target; absolute, `../../y`, and `../y` at the repository's root: refused, the sentence
    without the top directory; a link to its parent and to the root; a link at the name of a folder with entries; an entry below
    a link; folders that double through links, refused at the entry bound; copies past a lowered byte bound; a kept body above a
    lowered bound with a link (refused with its sentence) and without one (stored as today); two runs give the same bytes; an
    archive without a link gives the bytes of today's fixture; Mercurial's skipped record with a link beside it.
  - `terraform`, the Git tree (the table of `git_source_test.go`): a link to a blob, to a tree, through another link, without a
    target, without a target and named `x.tf`, leaving the root, to its ancestor; one blob under many names past a lowered byte
    bound. Today's row "a symbolic link" (`git_source_test.go:235`) changes.
  - `terraform`, stored as served: an HTTPS tar.gz with a contained link is stored unchanged; its linked README is not shown and
    its linked `.tf` not counted; an absolute link, one that leaves and an entry below a link answer `502`; a zip with a link
    answers `502` as today (`remote_location_test.go:347` stays). Today's rows `remote_modules_test.go:604` and `:613` change.
  - `terraform`, the upload: a tar and a zip with a link answer `422` with the new sentence (`archive_test.go:74` and `:76`,
    `upload_test.go:85`).
  - The page's data: the README and the inputs of a linked file in a rewritten archive are those of its target.
  - `moduledoc`: `FromTarGz` reads an archive that starts with the header of `git archive` and holds a contained link.
  - Integration, no new case: one module of the test upstream's corpus gets a link to a file that its caller needs (the monorepo
    module `modules/subnet`, with a configuration file that is a link into `../shared`), and one repository of the Git test
    server gets one; the existing cases of `terraformremote` compare the served archive. End-to-end, no new case: both clients
    already install that monorepo module in the set `terraform`, and the install fails without the copy. One more entry per
    archive, no seconds.
- **What the builder proves with the real tool:** on a development instance, with the pinned Terraform and OpenTofu, through a
  remote of `registry.terraform.io`:
  1. One configuration that uses `terraform-google-modules/vm/google` 15.4.1, `terraform-ibm-modules/cbr/ibm//profiles/fscloud`
     1.37.8, `fpco/foundation/aws//tf-modules/ami-ubuntu` 0.9.16, `kube-hetzner/kube-hetzner/hcloud` 3.4.0 and
     `claranet/detectors/signalfx` 1.35.0 (one of its submodules): the install of the modules succeeds with both clients, a
     second install costs the upstream no request, and each version's page shows its README and inputs.
  2. The same configuration installed directly from the registry, and the two module folders compared with links followed: the
     differences are the `.git` folder, the files of a submodule and the links left out, nothing else. This is the proof of
     Q-TF-60's rule; a difference beyond these is reported before the landing.
  3. Once, not a test: the new rewrite over the latest version of the 600 most downloaded modules (the registry's search sorted
     by downloads); expected is none refused, 16 modules with copies and 19 with links left out (one module with both). The
     counts go into the decision block; a real module that is refused is reported before the landing, not landed.
  4. `curl -T` of a module packed with a link: `422` with the sentence; packed with `tar -h`: `201`, and both clients install
     it.
- **Gate:** `terraformremote`, `terraformlocal`, `terraformvirtual`, `conventions`
- **Docs:**
  - Spec, `formats/terraform.md`: R-TF-004 (the link rule is the upload's, with its sentence); R-TF-017 (the bullet "The
    archive": links become copies in the three archives Quader writes, an archive stored as served may hold contained links, the
    sentence "Every stored archive is checked as an uploaded one is" reworded, the table of what is refused and what is left
    out; the acceptance criteria); R-TF-022 (what the page shows of a link: the target's content in a written archive, nothing
    in one stored as served); the two Q- blocks with the four tables and the sample's numbers; notes at Q-TF-60, Q-TF-61 (the
    body is kept up to the bound), Q-TF-102 (links resolved, bytes bounded) and Q-TF-110. `architecture.md`: the subject of
    H-4988. The rows in `decisions.md`.
  - Security: `docs/security/terraform.md`, "The archive" (links: the upload's rule and its reason) and "A remote's modules"
    (the three written archives, the Git fetch's sentence "no submodule (refused, as is a symbolic link…)", the archives stored
    as served); the H- gap of point 11 with its entry in `docs/security/README.md`.
  - Developer: `docs/developer/terraform.md` (the rows of `module_repack.go`, `git_pack.go`, `archive.go`, the new file),
    `test-cost.md` (the new rows).
  - Manual: `formats/terraform.md` (the row of the upload's refusals with what to do; one sentence at the remote: a repository's
    links are stored as the files they name). The guide: `guide/publish.md` (the bullet on a module's archive) and
    `guide/troubleshooting.md` (the row of the `502`). The text of `terraform_invalid_archive` in `internal/errs/codes.go` and
    with it `reference/error-codes.md`.
  - The pages state Quader's rule, what its own code does and what real modules hold. What the clients do with a link of an
    archive is said in general words with their unpacker's public source as the source; no client's version with a result of a
    run.
- **Depends on / collides with:** built on the landing chain's tip, which changes comments of `module_repack.go` and
  `remote_modules.go` and the same bullet of R-TF-017; the link rules it uses are on `main`. No code shared with the packages
  that wait for the next chain: the two commits of SRF-REALPKG-1 that change `internal/formats/untrusted/tar.go` touch a file
  this package does not edit, and the option for equal copies is not set for modules. SRF-REFETCH-1, which remembers refusals,
  changes one sentence of "A remote's modules" in `docs/security/terraform.md`: a text conflict in one paragraph, either order;
  its memory needs nothing here, since this package's refusals are built as the existing ones (`invalidArchive`, the reader's
  refusals and bounds), so a download's failure names Quader as the one that refused. Every package adds rows to `decisions.md`
  and `test-cost.md`. No migration.
- **What a user or administrator notices:** `terraform init` and `tofu init` through a remote install modules whose repository
  holds symbolic links; today they answer `502`. Among the 300 most used modules these are eight of `terraform-google-modules`
  (`vm`, `lb-http`, `cloud-nat`, `cloud-dns`, `address`, `log-export`, `container-vm`, `vpc-service-controls`),
  `GoogleCloudPlatform/lb-http`, nine of `terraform-ibm-modules`, `kube-hetzner` and `chainguard-dev/common`. A version's page
  shows the README, the inputs and the outputs of a linked file. A link whose target GitHub's archive does not hold (a link into
  a Git submodule) is not part of the stored module. An HTTPS archive with links inside it is stored and served as it is. An
  upload with a link is refused as before, and the answer now says why and how to pack the module. Nothing to set.
- **For the owner:** none to decide. One line for the release notes: Terraform modules whose repository holds symbolic links can
  be installed through a remote. One thing to know: for such a module Quader stores the repository's tree with the linked files
  in the links' places, and without the links that point into a Git submodule; that difference from a clone is recorded as a
  gap.
