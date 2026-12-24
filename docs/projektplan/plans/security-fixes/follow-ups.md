# Security fixes · Follow-ups with a decision of their own

One part of [the plan of the security review's fixes](../security-fixes-plan.md#follow-ups-the-builders-reported): finds the
builders reported whose option is a decision about security. On 2026-12-24 one agent read and ran each find, a second checked
the facts again and decided. The order across the queue and what is in work stand in the plan; where this page and the plan
differ, the plan holds. A frame leaves this page when its package lands; what it decided stands then in the specification
(SRF-ANSBOUNDS-1: Q-ANS-176 to Q-ANS-178 of [ansible.md](../../../spec/formats/ansible.md)).

The commits the frames name (`7db69e12ed` SRF-CONDA-2, `499da55675` SRF-RPMBASE-1, `2987f2888a` SRF-ARCHIVE-1, `69f422abb2`
SRF-ANSBOUNDS-1) are the builders' own; the four packages landed the same day, as did what the frames call the branch
`landing-sr`, so "built, not on `main`" is out of date and every package below starts from `main`. "The decider" is the agent
that decided, "the pre-assessment" the one that read first.

### SRF-TARLINK-1: A package whose archive would write a file through one of its own links when it is unpacked is refused

- **Findings:** none of the report; reported by the builder of SRF-ARCHIVE-1 (`2987f2888a`) as the gap H-4988 of
  `docs/spec/architecture.md` ("live today for PyPI sdists, pub and Conda: an entry below a link (info/a -> ., then
  info/a/index.json) can overwrite the metadata
  file Quader read.").
- **Size:** S: one rule in the shared tar reader with its bookkeeping (about 40 lines), one branch in pub's fill, tests of a
  few hundred bytes, the pages that state what a link may do.
- **What is built:**
  1. **The rule.** An archive that is read with links admitted holds no entry an unpacker would write through one of its
     links. Refused, at that entry, during the walk:
     - an entry of any kind (a file, a folder, another link) whose name lies below an earlier link;
     - a file or a folder whose name is an earlier link's name in another spelling.
  2. **How names are compared:** as a client's file system may take them. The cleaned name, without a slash in front, with `\`
     read as `/`, folded with the fold the reserved-name guard of SRF-ARCHIVE-1 uses (`foldName`: composed form, letter case,
     the dots and spaces a name ends in, what follows a colon). A link whose cleaned name is the archive's own root is refused.
  3. **What stays admitted:** a link beside its target; a link to a folder that holds files; a link whose target is another
     link; a link that comes after the entries below its name (Ansible and Conan refuse that one with their own check at the
     end of the walk, which stays); and a second link whose name differs from an earlier link's only in spelling. That last
     one replaces the first link on a disk that folds names and writes through nothing; ncurses holds three such pairs.
  4. **Where it is enforced:** in `admit` of `untrusted.TarReader`, as part of `ContainedSymlinks`. No new option and no line
     in any format's reader: PyPI source distributions, pub, conda (`info/` of both file types), Hex (`contents.tar.gz` and the
     docs tarball), Helm charts (also in OCI), Ansible collections, roles and the signature check, and Conan have it, and so
     has every format that admits links later.
  5. **What it costs.** The check is one pass over the entry's name (a tree of the links' folded segments, or something
     equal), not one lookup per folder that hashes the whole prefix. What the rule keeps of the links' names counts against the
     16 MiB of the names. An archive without a link pays nothing.
  6. **The answer.** The refusal names the entry and the link (`entry "alias/x.dart" lies below the link "alias"`, `entry
     "foo" is another spelling of the link "Foo"`), and each format answers as for any archive it does not read:
     `invalid_distribution`, `422 pub_invalid_archive`, `conda_invalid_package`, `invalid_chart`, `400 conan_invalid_archive`,
     Hex's and Ansible's own. The refusal carries a cause a caller can ask for, as `ErrWindow` does for a bound.
  7. **At a remote.** conda, Hex, Ansible and Conan answer `502` and store nothing, as for any archive they refuse; PyPI
     stores the file as it came and shows no facts of it, as for any distribution it does not read. **pub changes:** an
     upstream's archive refused by this rule is `502 upstream_package_mismatch` and is not stored, with a sentence that says
     Quader refused it and why. Every other archive Quader does not read keeps the row of its listing and `pub.unread`
     (Q-PUB-41, Q-PUB-44).
  8. **The gap is rewritten.** H-4988 is cut down to what remains (see Docs), and H-4051's wrong sentence is corrected.
- **Decisions** (the development agent's: a Q- block on `architecture.md` for the rule, a Q- block on `formats/pub.md` that
  narrows Q-PUB-41 and Q-PUB-44 for the remote):

  *What is refused, and where*

  | Option | For | Against |
  |---|---|---|
  | (a) In the shared tar reader, with `ContainedSymlinks`: an entry below an earlier link, and a file or folder at a link's name in another spelling; a second link of another spelling stays admitted (**chosen**) | closes every write through a link at one place, for the twelve call sites of seven formats and every later one; Q-ANS-91 decided the rule together with the admission of links, and the formats that switched the option on later never got it; refuses none of 2,678 real packages and none of 40 link-heavy ones [run] | Conan's refusal of a member below an earlier link gets the shared sentence (one test row); a Linux-only package with a link `Foo` beside a file or folder `foo` is refused (none in 2,718) |
  | (b) As (a), but every entry at a link's name in another spelling (the pre-assessment's rule) | one sentence shorter | refuses ncurses 6.6 of conda-forge wherever its whole tree is walked: three pairs of links that differ only in letter case [run]; a second link writes through nothing |
  | (c) The rule per format, in PyPI, pub and conda | each format words its refusal | three more copies of a rule that exists three times (npm, Ansible, Conan); Hex stays open; a later format has to remember it |
  | (d) Refuse only what reaches a file Quader reads, by resolving every entry through the links | the narrowest refusal | admits nothing real that (a) refuses; needs a bounded resolver; leaves every other write through a link open |
  | (e) pub refuses every link | simplest for pub; the public registry is reported to take no link in a new package [read, not checked] | pub alone, the other formats still need (a); an older archive of the public registry with a harmless link would lose its page at a remote, or publish and fill get two rules; may follow later |
  | (f) Keep it as a documented gap | nothing to build | Quader stores and serves an archive whose unpacking may write through its own links |

  *A pub remote and an upstream's archive this rule refuses*

  | Option | For | Against |
  |---|---|---|
  | (a) `502`, not stored, the sentence says why (**chosen**) | Quader hands no client an archive it knows to write through a link when unpacked; conda, Hex, Ansible and Conan answer so already; no real archive is hit (0 of 300 hold a link at all) | one exception to "stored as it came"; a version an upstream serves fails through Quader |
  | (b) Stored as it came with `pub.unread`, as every unread archive (the pre-assessment's) | no code; Q-PUB-41 as it stands; a client without Quader gets the same bytes | the rule then protects a local repository only; Q-PUB-41 was decided for archives "every client installs", where a client refuses or skips by itself what Quader refuses; Quader does not rely on that for this one |
  | (c) `502` for every archive Quader does not read | one rule | reverses Q-PUB-41 for real, harmless archives (a pubspec past a bound) |

  **Chosen:** (a) and (a).

  **Why:** Quader admits links because real packages hold them (Q-ANS-91, Q-PUB-36), and the decision that admitted them said in
  the same breath that nothing may lie below a link. The formats that took the option later got the admission without that rule;
  putting it into the option itself is the owner's "a decision at one format holds for every format" (2026-11-19) for a rule
  that already exists three times. It is not a new bound that refuses real packages: no builder tried writes such an entry
  (setuptools, `dart pub publish`, conda-package-handling [pre-assessment]; `mix hex.build`, `helm package` [run]), and no real
  package of 2,718 holds one. The reason to build it now is pub: a pub package runs no code at its install, so a write through
  a link would be more than its publisher can do otherwise. For PyPI, conda and Hex the gain is smaller (their packages run the
  publisher's code at the install) and is the one the gap named: what is unpacked may differ from the file Quader read. The
  second link of another spelling is admitted because it writes through nothing and a real package holds it
  (Q-ARCH-1586 kept `Makefile` beside `makefile` for the same reason). At the remote, Q-PUB-41's reason does not carry: it
  was given for archives a client refuses or skips by itself, and Quader does not rely on that here. The development agent
  revisits the fold if a real package is refused for a link beside a file or folder of its name in another letter case.

  **Checked in the code by the decider** (main `798e441779`, and `b3291c6718` for what changed since; `2987f2888a` by
  `git show` and in a scratch copy):
  - `admit` (`internal/formats/untrusted/tar.go`) checks a link's own target lexically (`containedTarget`) and a name used
    twice, nothing about an entry below a link; every hard link is refused. Twelve call sites set `ContainedSymlinks`: Ansible
    (three), the chart reader, Conan, conda (two), Hex (two), pub, PyPI, and the Ansible signature check.
  - The rule exists three times: npm `place` ("lies below a file or a link"), Ansible `checkLinkSteps`, Conan `linked`. The
    last two run after the walk and also refuse a link that comes after the entry. Q-ANS-91 names the rule as part of admitting
    links; Conan resolves targets through other links on purpose, so that second rule of Q-ANS-91 cannot be shared.
  - At a remote, read: conda `inspectFile` and Hex `unreadTarball` answer `502 upstream_package_mismatch`; Ansible's
    collection and role fill `502`; Conan `502 upstream_integrity_mismatch`; pub `InspectFill` stores the archive with
    `pub.unread`; PyPI `InspectFill` does read the source distribution and stores it without facts when the read fails; only
    Helm's upload uses the strict chart reader.
  - By run, Quader's readers at `2987f2888a`: the crafted link archives of PyPI, pub and conda read as good (pub's `a -> .` is
    refused by pub's own rule). With the prototype rule each is refused, a package with links and nothing below them reads.
  - By run, builders: `mix hex.build` and Helm 4.3.3's `helm package` write no entry below a link for a project with a
    linked folder.
  - By run, real packages: the readers with and without the rule over the pre-assessment's 2,678 files (1,743 source
    distributions, 300 pub archives, 450 `.conda`, 185 `.tar.bz2`) give the same output: 2,671 read, 7 refused by other rules.
    A scan of my own over their tar headers: links in 17 source distributions, no pub archive, 114 pkg members, 1 `info`
    member and 32 `.tar.bz2`; no hard link; no entry at or below a link in any spelling. 40 link-heavy conda-forge packages,
    fetched once and deleted, their pkg members walked whole (10,649 entries, 1,278 links): the chosen rule refuses none,
    rule (b) refuses ncurses 6.6 at `share/terminfo/68/hp70092A`.
  - By run, the unit tests of `untrusted`, `ansible/collection`, `pub/archive`, `pypi/dist`, `condapkg`, `hex/tarball` and
    `chartarchive` pass with the prototype; `TestR_CONAN_012_AnArchiveConanDoesNotWriteIsRefused` fails on its sentence only.
  - By run, the cost: a prototype with one lookup per folder takes 1.07 s against 0.19 s for 4,000 names of 4 KB, 2,040
    folders deep, behind one link; the 16 MiB of the names allow no more. Hence point 5.
  - Where the pre-assessment was wrong or is changed: PyPI's fill does read the source
    distribution; "no entry has a link's name in another letter case" holds for its sample and not for ncurses, so its rule is
    narrowed; a write through a link needs no link as a folder (a file at the link's name in another spelling is one); the
    pub remote does not keep storing such an archive.
  - Not checked by the decider: how each client unpacks on macOS or Windows; setuptools,
    `dart pub publish` and conda-package-handling as builders; real Hex tarballs (H-4601 counts 85 without a link), charts,
    collections, role archives and Conan packages; that the public registry refuses links (read, not checked); the
    integration areas.
- **Where:**
  - `internal/formats/untrusted/tar.go`: `TarReader` (the links' names), `admit`, the comments of `ContainedSymlinks` and
    `TarReader`; `errors.go` (the cause). `foldName` is in `reserved.go`.
  - `internal/formats/pub/fill.go`: `InspectFill` (the one branch) and its comment. No change in `pub/archive`.
  - `internal/formats/conan/archive/archive_test.go` (the row's sentence). `linked` and Ansible's `checkLinkSteps` stay as they
    are. No change in the readers of PyPI, conda, Hex, Helm and Ansible.
- **Tests:** unit only, archives below 1 KB, milliseconds; no CI leg gains a second.
  - `untrusted` (`tar_links_test.go`, one table). Refused: a file, a folder and a link below a link; the same below a link in
    another letter case; `a\x` and `/a/x` below the link `a`; a file and a folder at a link's name in another letter case; a
    link at the root. Admitted: a link beside its target, a link to a folder that holds files, a link to a link, a link after
    the entries below its name, a second link in another letter case. The links' names count against the bound of the names.
  - `pub/archive`: one row in the refusal table, a link below a link. `pub` (`remote_test.go`): `InspectFill` of that archive
    is `502 upstream_package_mismatch` with the cause, and the existing case of an unread archive keeps `pub.unread`.
  - `conan/archive`: the row "a member beneath a link" expects the shared sentence, and a second row with the member before
    the link holds Conan's own.
  - No integration case and no client leg. A format added later adds nothing: the rule comes with the option.
- **What the builder proves with the real tool:** (1) the pub client against a local Quader: the publish of an archive with a
  link below a link is refused with the sentence; through a pub remote whose upstream serves it the download is `502`, nothing
  is stored, and the download's page says why and whose refusal it is (R-UI-299). (2) Once, not a test: the readers with the
  rule over a few hundred real packages per format that admits links, the whole trees of link-heavy packages among them
  (ncurses must read), expected none refused; the numbers go into the decision block. (3) Once: the worst case of point 5,
  with and without a link, written into `test-cost.md`. (4) conda-package-handling with a `.conda` whose pkg member holds
  `info/index.json`, before H-4051's sentence is rewritten.
- **Gate:** `pypilocal`, `pypiremote`, `publocal`, `pubremote`, `condalocal`, `condaremote`, `hexlocal`, `hexremote`,
  `helmlocal`, `helmremote`, `ocilocal`, `ansiblelocal`, `ansibleremote`, `conanlocal`, `conanremote`, `signatures`,
  `conventions`.
- **Docs:**
  - Spec: `architecture.md` R-ARCH-028 (what `ContainedSymlinks` admits and refuses), a Q- block with the tables and the runs,
    and H-4988 cut down to what remains: outside npm and Ansible a link whose target passes through another link is admitted
    and may point out of the package once it is made on a disk; nothing is written through it. `formats/pub.md` R-PUB-004,
    R-PUB-016, the client's row on `extractTarGz`, the security note "An archive extracts safely", a Q- block and a note at
    Q-PUB-41 and Q-PUB-44. `formats/conda.md` R-CONDA-004 and H-4051 (a `.conda` has the gap too, through its pkg member; the
    reader is called today, not "dormant"). One clause each in `formats/pypi.md` R-PYPI-005, `hex.md` R-HEX-005, `helm.md`
    R-HELM-005, `conan.md` R-CONAN-012 and `ansible.md` (R-ANS-031 for roles, a note at Q-ANS-91).
  - Security: `docs/security/remote-repositories.md` (the row of what a fill inspects and refuses), `docs/security/ansible.md`
    where it states the link rules.
  - Developer: `formats.md` (the row of `tar.go` and the readers' table), `test-cost.md` (the new rows and the measurement).
  - Manual: `formats/pub.md` (the row of `pub_invalid_archive`, one sentence on the remote), `formats/conda.md`, `hex.md` and
    `conan.md` where they list refusals; `reference/error-codes.md` through the catalogue if a sentence changes.
  - The pages and tests state Quader's rule only: they name no client and no client version, and give no archive beyond the
    rule's own cases.
- **Depends on / collides with:** after `2987f2888a` (SRF-ARCHIVE-1, built, not on `main`): the same function `admit`, where it
  adds the reserved-name check, and the gap this package rewrites. SRF-REALPKG-1 (decided) changes `admit`, `Next` and `finish`
  of the same file and R-PUB-004's text: whoever lands second rebases. SRF-ANSBOUNDS-1 changes Ansible's `NewTarGz` line, which
  this package does not touch. No hunk shared with SRF-CONDA-2 (`7db69e12ed`) or SRF-RPMBASE-1 (`499da55675`), which change
  neither the tar reader nor `pub/archive`, `pub/fill.go` or `conan/archive`. `main` moved to `b3291c6718` while this was
  decided (the former branch `landing-sr` landed); of the files named here it changed none, and `internal/proxy/failure.go`,
  which it did change, is touched only if the builder gives the pub refusal a class of its own. The branch `landing-sr` as it
  stands now carries SRF-CONDA-2 and SRF-RPMBASE-1 again and none of these files. SRL-HELMFILL-1 later brings the rule to a Helm
  remote's fill.
- **What a user or administrator notices:** an upload of an archive with a file below one of its links is refused with a
  sentence that names the entry and the link, in every format whose archives may hold links. A pub remote answers `502` for
  such an archive of its upstream and stores nothing. No real package is known to be refused. Nothing to set.
- **For the owner:** none.

### SRF-TARGLOBAL-1: A role from Ansible Galaxy can be installed through a remote, and an archive whose global header would make an installer unpack other files than Quader checked is refused

- **Findings:** none of the report; reported by the builder of SRF-ANSBOUNDS-1 (`69f422abb2`) as the gap H-4996 of
  `docs/security/ansible-remote.md` ("`git archive` writes a PAX global header with the commit first, and the reader refuses an
  entry of that type, so `ansible-galaxy role install` through a remote of the public Galaxy fails with `upstream_failed`"),
  with a second part: the reader's option that would admit that header, `GlobalHeaders`, passes over the header's records, and
  an unpacker that applies a global header's records to the entries after it, as POSIX describes, then reads another archive
  than Quader does. The find holds, and the place of the header matters as much as its records.
- **Size:** S: one rule in the shared tar reader (about 25 lines in place of a loop of 5), one option on the role check, the
  test upstream's role generator, unit tests of archives below 2 KiB, the pages that describe the option. No migration, no
  setting, no screen. Priority high: no role of the public Galaxy can be installed through a remote today.
- **What is built:**
  1. **The rule.** A reader made with `untrusted.GlobalHeaders` passes over one PAX global header (type `g`), and only in the
     form `git archive` writes it:
     - it is the first header of the archive: nothing stands before it, also no local extension header (PAX type `x`, a GNU long
       name or long link);
     - its records are exactly one, named `comment`, whatever its value;
     - its records are at most one block (512 bytes).

     It counts against `Limits.Entries` and is never handed out, as today.
  2. **Refused, with the option set:** a global header with any other record beside or in place of `comment` (`path`,
     `linkpath`, `size`, `mtime`, `uid`, `gid`, `uname`, `gname`, `atime`, `ctime`, `hdrcharset`, `GNU.sparse.*`, a vendor's own
     key), one without a record, a second global header, a global header after an entry, one behind a local extension header,
     and one whose records are larger than one block. The sentence names the record, or says that the header is not the first of
     the archive. Without the option every global header stays refused as an entry of an unsupported type.
  3. **How "first" is checked.** Quader's reader gets a global header from the tar reader below it without a local extension
     header that stood before it, so "no entry seen yet" does not show the place. The reader checks the inflated bytes consumed
     when the header is returned: at most 1,024, the header's block and one block of records. With exactly one record `comment`
     the records are at least 12 bytes, so a block before the header pushes the count past 1,024. Both parts are needed
     together: the count is exact only when the header holds a record [run]. The builder may check the place another way that is
     as exact (the type of the archive's first block, read before the tar reader); the cases under Tests decide.
  4. **Roles take the option.** `checkRoleArchive` adds `untrusted.GlobalHeaders()`. Nothing else of the role check changes:
     links that stay in the role's directory, the bounds, the ratio of the archive.
  5. **PyPI and Terraform get the rule without a change of their own.** The source distribution reader (`readTar`), the check of
     an HTTPS module archive (`readRemoteArchive`) and the rewrite of GitHub's archive (`repackModule`) set the option already;
     their comments say what it admits. What a refused archive costs stays what it is for every archive these readers refuse: a
     role and a module of a remote answer `502` and nothing is stored; a PyPI upload answers `400 invalid_distribution`; a PyPI
     remote stores the file as its upstream sent it, without its facts (R-PYPI-005). An uploaded Terraform module, npm and every
     other format keep refusing every global header.
  6. **The test upstream writes a role archive as GitHub does.** `ansiblegen.Role` writes the global header with a commit in its
     comment first, as the Terraform test upstream does already. The integration case compares the served bytes with the
     generator's, and the end-to-end case installs the test upstream's role with the real client, so both read the form GitHub
     serves without a new case.
  7. **The gaps.** The gap SRF-ANSBOUNDS-1 recorded for roles is removed with every link to it. What this package leaves open is
     recorded as an H- gap where the shared reader's gaps stand (`docs/spec/architecture.md`), with a line in `open.md`, unless
     its own package has landed first: two local extension headers before one entry, without any global header, are read
     differently by Quader's reader and by other unpackers.
- **Decisions** (the development agent's: a Q- block on `architecture.md` for the rule, which narrows what Q-TF-65 called
  "passes over a global header"; a Q- block on `formats/ansible.md` that roles take the option; a note at Q-TF-65):

  *Which global header the option admits*

  | Option | For | Against |
  |---|---|---|
  | (a) One header, first in the archive, the one record `comment`, at most one block; everything else refused (**chosen**) | every real global header measured has this form: 111 of 111 role archives and 7 of 7 module archives of three forges [pre-assessment], 24 of 24 role archives fetched again [run]; every unpacker and client run reads such an archive as Quader does [run]; it closes both ways the readers differ, the records and the place; the size bound falls out of the place check, no number of its own | refuses a global `mtime`, which changes no name and which `git archive` writes only for a commit dated after the year 2242 [pre-assessment, from git's source]; refuses a global header without records, which every reader ignores |
  | (b) Any record but `comment` refused, at any place, any number of headers (the reporting builder's recommendation) | the smallest change | does not reach its aim: a `comment`-only global header behind a local extension header is read with another name by the unpackers that apply the local header, and a client then installs a file Quader did not check [run]; no real archive needs the freedom |
  | (c) Also admit records that change no name, size or link (`mtime`, the owner fields) | admits the far-future `git archive` | a list to keep true for every unpacker (`hdrcharset` changes how names are decoded, an owner applies when root unpacks); no real archive holds one |
  | (d) Hold the comment's value to what git writes (40 or 64 hex digits) | the narrowest rule | protects nothing: no reader acts on the value, and every reader run takes a record by its length; refuses a forge that writes another comment; the Terraform test upstream and the existing test write other values |
  | (e) Leave the option as it is and let roles set it | one line | Quader's check and a client that applies the records then read two archives, also for roles [run]; a gap in a feature's own new behaviour is closed before the feature lands (rules.md, hard rule 10) |

  *For which readers the rule holds*

  | Option | For | Against |
  |---|---|---|
  | (a) The option has one rule, for every reader that sets it: roles, PyPI source distributions, Terraform's HTTPS archives and its rewrite of GitHub's (**chosen**) | one rule in one place; PyPI has the disagreement today with a client that applies the records [run] and loses no real file: no source distribution carries a global header, 0 of 618 [pre-assessment] and 0 of 85 fetched again [run]; Terraform loses none of the 7 module archives; a decision at one format holds for every format (the owner, 2026-11-19) | for Terraform's HTTPS check it closes nothing a client shows today, since its client reads as Quader does [run], and an archive some tool wrote with another global record would be refused: none was measured |
  | (b) A second, strict option for roles alone | no other format's rule changes; the smallest gate | two options for one header, the loose one without a real archive that needs it; the disagreement of the PyPI reader with its client stays and needs a gap of its own |
  | (c) Strict for roles and PyPI, loose for Terraform | each format exactly its client's reading | two rules for one header; not every Terraform client was run; the freedom is used by no measured archive |
  | (d) Rewrite the role archive as it arrives, as the Terraform remote does for GitHub's | check and client read the same whatever the headers say, also for the neighbouring case | much larger: a role holds links and modes that the rewrite would have to carry; helps roles only; PyPI cannot do it, its index names each file's digest |
  | (e) Take the option away from PyPI | no source distribution measured carries a global header | refuses a file every client installs and every reader reads alike, for no gain once the rule is strict |

  **Chosen:** (a) and (a).

  **Why:** Features come first (rules.md, hard rule 10): roles through a remote of the public Galaxy do not work at all, and the
  one header in the way has, in every real archive measured, a form that every unpacker reads alike. The reader exists so that
  Quader and a client read one archive (R-ARCH-028: "archive entries that two readers could resolve differently" are refused),
  and Q-NPM-18 had already named this header as such a case ("a global PAX header changes later entries in some readers").
  Q-TF-65 opened the header for `git archive`, "the commit in its comment", and decided nothing about its records or its place:
  the option was built wider than the case it was decided for. Narrowing it to that case costs no real package and makes the
  option safe to give to roles, whose client applies a global header's records. The place belongs to the rule because Quader's
  reader does not see a local extension header that stands before a global one, so a check of the records alone leaves the same
  disagreement open. The rule goes to every reader that sets the option because a looser second option would have no archive
  that needs it, and PyPI has the disagreement today. Q-TF-65's declined option (b), the header in every reader, stays declined:
  a format asks for it. In a PyPI remote the rule does not keep such a file from a client; it keeps Quader from stating facts of
  an archive it reads otherwise than the client, and a source distribution runs its publisher's code at the install anyway.
  `mtime` and a header without records are not admitted because no real archive has them and the place check is exact only with
  one record; the block is revisited if a real archive is refused. No decision of the owner is changed.

  **Checked in the code by the decider** (the landing tip `7eb5b8a543`, which became `main` while this was decided; `69f422abb2`
  for the role check; runs on 2026-12-24 in a scratch copy of `69f422abb2`, nothing written to the checkout):
  - `GlobalHeaders` (`internal/formats/untrusted/tar.go:87-90`) and the loop in `Next` (`:198`): while the entry is of type `g`
    the reader counts it and reads on. It never looks at `PAXRecords`, and it takes the header at any place and any number of
    times up to `Limits.Entries`. Without the option `admit` refuses the type.
  - The tar reader below Quader's (`archive/tar`, read in its source): a header of type `g` is handed out at once with its
    records, which are applied to no later entry, and a local extension header read before it is not kept.
  - Three readers set the option: `internal/formats/pypi/dist/metadata.go:154` (`readTar`, since `c13b1ea556`, the format's
    first upload, one day after the option came with `499a8205aa`; no sentence of the PyPI pages names it),
    `internal/formats/terraform/remote_modules.go:640` (the HTTPS archive, stored as served) and `module_repack.go:80`
    (GitHub's, written anew without the header). `checkRoleArchive` (`internal/formats/ansible/remote_fill.go:257`, its reader
    at `:260`, in `69f422abb2`) does not. `InspectFill` of PyPI's remote returns no inspection for a file its reader refuses,
    and the file is stored (`remote_fill.go:35-46`). `moduledoc.FromTarGz` reads without the option, but only archives of a
    local repository (`formatdata/terraform/reindex.go`), which hold no global header.
  - By run, real archives (fetched once from their public hosts, deleted afterwards): the newest version of the 24 most
    downloaded roles of the Galaxy's ranking each starts with one global header of 52 bytes of records, `comment` only, and
    holds no local extension header; `checkRoleArchive` as built in `69f422abb2` accepts 0 of 24, with the option as it is today
    24, with the rule 24. The newest source distribution (below 1.5 MB) of 85 well-known PyPI projects: none carries a global
    header, 64 carry local `x` headers (`mtime`), none two extension headers before one entry; the PyPI reader reads 85 of 85
    with and without the rule.
  - By run, 21 crafted archives of at most 2 KiB through Quader's reader and four other unpackers. `comment` first, with 40 and
    with 64 hex digits, is read alike by all. Quader's reader applies no record of a global header. An unpacker that applies
    them reads: with `path` or `GNU.sparse.name` another name for every later entry, with `size` another size, with `linkpath`
    another link target; `mtime`, `uid`, `uname` and `hdrcharset` changed no name and no size in the runs. A `comment`-only
    global header behind a local extension header: the other unpackers apply the local header, Quader's reader does not.
  - By run, four clients, each from local files without network: for `comment` first every one installs what Quader read. For
    another record, and for a `comment`-only header behind a local extension header, the Ansible client and one PyPI installer
    install a file under another name or with another size than Quader checked; a second PyPI installer and the Terraform client
    read as Quader does. So PyPI has the disagreement today, and Terraform has none.
  - By run, a prototype of the rule in the scratch copy (`Next`, 25 lines), with the option set for roles: of the 21 crafted
    archives it reads the three that every reader reads alike (no global header; `comment` first with 40 and with 64 digits) and
    the two local headers in a row, which no rule of this package reaches; it refuses the others naming the record or the place.
    The unit tests of `untrusted`, `ansible` and its sub-packages, `pypi`, `pypi/dist`, `terraform`, the three formats' data
    packages and both test upstreams pass.
  - Where the pre-assessment was wrong or is changed: (1) the place check of its prototype was not exact for a global header
    without records [run]; the rule is therefore "exactly one record, `comment`". (2) It compared names only; a global `size`
    and `linkpath` are applied too by the unpackers that apply `path`. (3) The neighbouring case of two local headers in a row
    was run by it through listings only; by the decider's run with the clients it holds for roles and source distributions, and
    it is not closed here. (4) The decision's home is the shared reader's page with a note at Q-TF-65, not the Ansible and
    Terraform pages alone. (5) One Terraform row is added to the tests, since that format's rule changes too. Confirmed of it by
    the decider's own runs: the form of every real global header, no global header in source distributions, the four points of
    the find.
  - Not checked by the decider: the pre-assessment's counts (111 roles, 618 source distributions, 7 module archives; the 24 and
    85 fetched again agree); `git archive`'s `mtime` record and a SHA-256 repository's 64 digits (read in the pre-assessment; a
    header of 76 bytes of records was run); a second Terraform client; an install through a running Quader; the integration
    areas and the end-to-end leg; collections with two local headers; extraction with the command-line unpackers (listings
    only).
- **Where:**
  - `internal/formats/untrusted/tar.go`: `Next` (the loop over global headers becomes the one check, in front of the
    `StopBefore` test as today), a small method for the rule, the comments of `GlobalHeaders` and of `TarReader`.
  - `internal/formats/ansible/remote_fill.go`: `checkRoleArchive` (the option, its comment).
  - `internal/formats/pypi/dist/metadata.go` (`readTar`), `internal/formats/terraform/remote_modules.go` (`readRemoteArchive`)
    and `module_repack.go` (`repackModule`): comments only.
  - `test/ansiblestub/ansiblegen/ansiblegen.go` (`Role`): the global header first.
  - No change in `internal/malware/unpack` (it passes the type over and reads names as Quader's reader does) and none in npm's
    own reader.
- **Tests:** unit only, archives below 2 KiB built in the test, milliseconds each, well under a second for all; they run in
  `make test` and add nothing to an integration or client leg. The archives with a local extension header are written block by
  block, since the tar writer of the standard library writes none by hand.
  - `untrusted` (`tar_global_test.go`): read with the option: `comment` first with 40 hex digits, with 64, and with the short
    value of today's test; the header counts against the entries (today's case). Refused with the option, each with its
    sentence: `comment` beside `mtime`; `path`, `linkpath`, `size`, `GNU.sparse.name` and `uid` alone; no record; two global
    headers in a row; a global header after an entry; a local `x` header before it; a GNU long name before it; a local extension
    header without content before a global header without records; a comment of 600 bytes. Without the option: refused as today.
  - `ansible`: `checkRoleArchive` reads an archive as `git archive` writes it, with a link inside; one whose global header holds
    `path` is `upstream_failed` and names the record. `ansiblegen`: the first header of a role archive is the global header with
    the commit.
  - `pypi/dist` (`TestR_PYPI_005_TheMetadataIsReadFromTheDistribution`, `TestR_PYPI_005_ArchivesTheReaderRefuses`): one row
    each, `comment` first is read and another record is `invalid_distribution`.
  - `terraform`: the forge's archive of today's test stays; one row, an HTTPS archive whose global header holds `path` is
    refused with `502`.
  - No new integration case and no client case: the changed generator puts the header into the existing `ansibleremote` case and
    the existing end-to-end role install, at two blocks per archive. A format added later costs nothing; one that sets the
    option adds one row to its own reader's table.
- **What the builder proves with the real tool:** on a development instance, with `ansible-galaxy` of a current ansible-core:
  (1) `ansible-galaxy role install` of the five most used roles (`geerlingguy.docker`, `geerlingguy.java`, `datadog.datadog`,
  `geerlingguy.nginx`, `geerlingguy.pip`) through a remote of the public Galaxy: installed, the download shows no failure, a
  second install costs the upstream no request. (2) Once, not a test: `checkRoleArchive` with the option over the newest version
  of the 100 most downloaded roles; expected is none refused for its global header; the count goes into the decision block, and
  a real archive the rule refuses is reported before the landing, not landed. (3) As before, because their reader's rule
  changed: `pip install` of a source distribution through a PyPI remote and `twine upload` of one to a local repository;
  `terraform init` of a module whose source is a GitHub repository through a Terraform remote.
- **Gate:** `ansibleremote`, `ansiblevirtual`, `pypilocal`, `pypiremote`, `terraformremote`, `conventions`
- **Docs:**
  - Spec: `architecture.md` R-ARCH-028 (the sentence on `NewTarGz`: a PAX global header only where a format asks for it and only
    in the one form) and a Q- block with the two tables and the measured numbers; `formats/ansible.md` R-ANS-020 (the bullet
    "Archive": the header GitHub writes first is passed over, by the shared rule) and a Q- block that roles take the option;
    `formats/terraform.md` Q-TF-65 (a note: what the option admits is now the shared block's) and R-TF-017 (the sentence on the
    HTTPS archive's check); `formats/pypi.md` R-PYPI-005 (one sentence: a source distribution may start with the header of `git
    archive`; the option is undocumented there today); the rows in `decisions.md`.
  - Security: `ansible-remote.md`, the gap for the refused role archives removed, and its entry in `docs/security/README.md`;
    `terraform.md` (the sentence "passes over only the PAX global header of `git archive`": first, `comment` only). The H- gap
    of point 7 on `docs/spec/architecture.md`.
  - Developer: `formats.md` (the option in the row of `tar.go`, the row "Entry types" of the readers' table),
    `ansible-remote.md` (the row of `remote_fill.go`: the shape of a role archive; the generator's row), `terraform.md` (the
    rows that name the header), `test-cost.md` (the new rows).
  - Manual: `formats/ansible-collections.md` describes `ansible-galaxy role install geerlingguy.pip` through a remote as
    working; it becomes true, and no sentence has to change unless it names the refusal.
  - The pages and the tests state Quader's rule and name the records it refuses; they name no client's or library's version and
    give no archive beyond the rule's own cases.
- **Depends on / collides with:** `main` is `7eb5b8a543` since the landing of 2026-12-24. After SRF-ANSBOUNDS-1 (`69f422abb2`):
  it changes the same line of `checkRoleArchive` and the bullet "Archive" of R-ANS-020, and it creates the gap this package
  removes. After SRF-TARLINK-1: it changes `admit` and the comment of `ContainedSymlinks` in the same file, no hunk of `Next`.
  Before SRF-REALPKG-1, which is larger and changes `finish`, `Next`, `admit`, `Read` and `Stream`: this package's hunk in
  `Next` is the loop in front of the `StopBefore` test, and SRF-REALPKG-1 is built on top of it; if SRF-REALPKG-1 is already in
  work, the two are built side by side and the second to land resolves that one hunk. There is no conflict of meaning: a global
  header is never handed out and never a twin. SRF-ANSROLES-1 is in the same format and in other files. The neighbouring find
  (two local extension headers before one entry) is a package of its own after this one: it concerns every caller of `NewTarGz`,
  needs the real packages of each format measured, and needs the order of the header blocks, which the tar reader below Quader's
  does not hand out; if it builds a guard over the header blocks, the place check of this package moves into it.
- **What a user or administrator notices:** `ansible-galaxy role install` through a remote of Ansible Galaxy works; today every
  role fails with `upstream_failed`. Nothing to set. An archive whose global header is not of the one admitted form is refused
  with a sentence that names the record or the place: a role and a Terraform module of a remote answer `502` and nothing is
  stored, a PyPI upload answers `400 invalid_distribution`, and a PyPI remote stores such a file without its facts. No real
  package is known to be refused.
- **For the owner:** none to decide. One line for the release notes: roles of Ansible Galaxy can be installed through a remote.

### SRF-CONDAZSTD-1: Conda packages written by older build tools, a large part of Anaconda's main channel among them, can be cached, uploaded and scanned

- **Findings:** none of the report; reported by the builder of SRF-ARCHIVE-1 ("4 of 240 `.conda` files declare a Zstandard
  window over 64 MiB and are refused"). The pre-assessment found the second cause, an empty `metadata.json`, and the real size
  of the problem.
- **Size:** M: about a hundred lines in the shared Zstandard reader (a frame's header and block headers, read before the
  module's decoder), its use by two readers, a charge and one relaxed check in conda's package reader; spec and security pages
  of three mechanisms. Small by test time: unit tests only.
- **What is built:**
  1. **The rule.** A Zstandard stream is held to the memory its decoding needs, not to what its header claims. A reader that
     reads "by need" decodes a frame with a window of at most its bound (64 MiB), whatever the frame declares, and refuses it
     only when its content really reaches back further than the bound. The decoder never allocates more than today.
  2. **The reader**, in `internal/formats/untrusted/zstd.go`, as a mode of its own beside today's strict one. It reads the first
     frame's header itself and hands the module's decoder a header whose window descriptor it wrote:
     - the window is the smallest of what the frame declares, the reader's bound, and, where the whole frame ends within a look
       of at most 1 MiB of compressed bytes, what its blocks can decompress to (a raw or run-length block its size, a compressed
       block 128 KiB). The look is taken for a frame without a stated size that declares more than 1 MiB; both numbers are
       constants;
     - a frame of one segment that states a size above the bound gets a window descriptor of the bound in the same way (its
       single-segment bit cleared, one byte inserted), so the rule has no exception by the frame's shape;
     - a match that reaches back further than the window ends the read as `TooLarge` under `ErrWindow`, with a sentence that
       says the content needs more than the bound to decompress, not that a header declares it. The module's error for it is
       untyped ("match offset … bigger than current history"); the reader recognises it on a frame it cut, and a test holds the
       module's words, so a module update that rewords them fails the test instead of renaming the refusal. Every byte handed
       out before is right;
     - a later frame of the same stream is not rewritten: one that declares more than the bound stays refused. No file seen has
       a second frame.
     A mistake in this parsing can refuse a stream; it cannot make the decoder hold more (the module holds the window it was
     given) and it cannot change a byte (the module checks every match against that window).
  3. **Who reads by need:** the tar codec `ZstdCompressed` (the package readers of conda, CRAN and Conan, whose bound is
     `Limits.UncompressedBytes`) and the malware scanner's walk (`MaxWindow`). **Who stays strict, as today:** `NewZstdReader`,
     `NewZstdReaderMax`, `NewZstdReaderWindow` for the indexes of conda, RPM, Debian and CRAN and the members of a `.deb`, and
     the walk of an image's layers. For a layer the declared window is the danger itself: the analyser decodes the layer again
     with a decoder of its own, which allocates what the header says (vulnerability-scanning.md R-VULN-036). CRAN's and
     Conan's package readers get the reading by need with the codec; they charge nothing, as today.
  4. **The charge.** Conda's package reader charges what the decoder of the info member allocates (twice the window below 2 MiB,
     else the window and 1 MiB, the module's rule in its low-memory mode, and the look's buffer) to the work memory of the
     request or of the remote's fetch before the decoder is opened, and gives it back when the read ends, on every path. The
     reader learns the figure from the tar codec through an option that is called before the allocation. A charge that finds no
     room is `503 server_busy`, as for every charged read (Q-ARCH-1080, Q-ARCH-1566), not a refusal of the file.
  5. **An empty `metadata.json`.** A `.conda` whose `metadata.json` is exactly zero bytes is read as format version 2. Anything
     else is checked as today (white space, `{}`, another version, a missing member stay refused). The three members, their
     names and the info member's checks are unchanged.
- **Decisions** (the development agent's; recorded as a Q- block beside Q-ARCH-1560 for the reader and its callers, a Q- block
  beside Q-CONDA-25 for `metadata.json` and the charge):

  *How a frame that declares more than the bound is read*

  | Option | For | Against |
  |---|---|---|
  | (a) By need: the bound's window at most, sized by the frame's blocks where a short look shows its end (**chosen**) | the bound of Q-ARCH-1560 holds unchanged for what the decoder allocates; a 6 kB package costs 0.4 MiB instead of 65 MiB [run by the decider]; the same idea as Q-ARCH-1561's for an xz block that states its size | about a hundred lines that read a frame's header and blocks, with a fuzz target; a stream that really reaches too far back is refused in its middle, not at its start |
  | (b) The bound's window for every such frame, no sizing | about 25 lines | every read of an old package allocates 65 MiB [run by the decider]; charged, an upload of one does not fit a replica whose caches are full (about 48 MiB free at 1 GiB, Q-ARCH-1566) and ends `503`, and a fetch takes the one pass while the door refuses; not charged, 32 reads at once took 3.2 GB [the pre-assessment's run] |
  | (c) A bound of 128 MiB for conda and the scanner | no parsing; what the `zstd` tool reads without a flag; the only option that scans a package whose content reaches back over 64 MiB | 129 MiB a read, also for 6 kB; for the info member it buys nothing, its content is held to 64 MiB anyway; the scanner's pod is sized for 64 MiB decoders |
  | (d) Keep the refusal, word it better | nothing in the decoder's path | ordinary packages of a preset channel stay unusable: every sampled `.conda` of Anaconda's main channel built until October 2022 [the pre-assessment's sample], and conda-forge's of 18 to 30 November 2022 |

  *Which readers read by need*

  | Option | For | Against |
  |---|---|---|
  | (a) Every caller of the shared reader (the pre-assessment's) | one place, no second mode | an image layer that declares any window passes Quader's walk and reaches the analyser's own decoder, which allocates it: the bound would stop protecting the scanner's pod; four tests of today's rule change |
  | (b) The package tar codec and the malware walk; indexes, `.deb` members and image layers stay strict (**chosen**) | by need only where Quader's decoder is the only one in Quader's processes that pays for the window; every stream read today outside these two is read byte for byte and allocation for allocation as before; the strict tests stay | two modes in one file; a `.deb` written with `dpkg-deb -Zzstd -z22` stays refused until a real one is shown |
  | (c) Conda's info member alone | smallest change | the scanner then calls the same packages unscannable (their `pkg` member declares the same window), so a strict policy refuses what the remote just stored |

  *What the read counts against the replica's memory*

  | Option | For | Against |
  |---|---|---|
  | (a) Conda's package reader charges the decoder's allocation (**chosen**) | the fix makes a common, harmless download allocate up to 65 MiB where a refusal cost nothing; charged, no number of them passes the guard unseen, and a stream that declares exactly 64 MiB for a few bytes is seen too | a read can now wait, 2 s in a request and 30 s in a fetch, and end `503`; one more allowed import of the conda rule libraries |
  | (b) No charge, as today | nothing to build | the 1 in 100 old packages whose info member is larger than the look take 65 MiB each, unseen until a GC cycle |
  | (c) Every reader of the shared decoders charges, in this package | closes the same hole for `.deb` members, CRAN and Conan archives and the indexes | a change of every format's read path for a find about one; it is a package of its own (see the notes) |

  *An empty `metadata.json`*

  | Option | For | Against |
  |---|---|---|
  | (a) Exactly zero bytes is read as version 2 (**chosen**) | it is what conda-package-handling 1.7.0 wrote (a temporary file added to the zip before it was flushed; its changelog for 1.8.0: "No longer generate emtpy metadata.json in v2 packages") [read in its source]; mamba has a branch for it and goes on [read]; the members and the info member are checked as before | one more accepted shape of the file |
  | (b) `metadata.json` is not read at all | what conda-package-streaming and rattler do [read: neither names the member where it reads] | gives up a check Q-CONDA-25 chose, for content no real file needs |
  | (c) It stays refused | none | about two thirds of the old files of Anaconda's main channel stay refused after the window is fixed (671 of 936 sampled [the pre-assessment's]; both files the decider fetched) |

  *The name of the refusal that remains*

  | Option | For | Against |
  |---|---|---|
  | (a) A bound key for the window, the API's enum and the screen's words in this package | R-UI-299 is met here | a change under `web/` with its renders and gates in a reader fix; the same three files SRF-BOUNDKEYS-1 changes for its keys |
  | (b) The sentence is made true here; the key, for the window and the dictionary of every reader, goes to SRF-BOUNDKEYS-1 (**chosen**) | one change of the enum and the screen for all keys of the shared readers; after this package the window refuses almost no conda file any more | until that package lands, a fill refused for this bound still reads as the upstream's (H-4538, as today) |

  **Chosen:** (a), (b), (a), (a), (b).

  **Why:** the bound of 64 MiB is right and stays; the mistake is taking the header's claim for the need. The four reported info
  members hold 22 to 45 kB and declare 128 MiB, because conda-package-handling compressed at level 22 without stating the size
  until 2.0.2 (1 December 2022); the `zstd` tool reads them with 2.6 MiB resident. Anaconda's main channel is one of the owner's
  presets (Q-CONDA-13), and a preset whose ordinary packages are refused is not the simple path the product promises. Sizing is
  not an extra: without it the charge that keeps the replica safe makes these very files fail with `503` on a replica with full
  caches. The image walk is left out for a reason of its own, and that is where this decision leaves the pre-assessment. Nothing
  here is the owner's: no setting, no promise traded, and both rules changed (Q-ARCH-1560, Q-CONDA-25) are the development
  agent's.

  **Checked in the code by the decider** (read at `798e441779`; main moved to `b3291c6718` meanwhile, and no file of this
  package but `internal/errs/bounds.go` differs between the two):
  - `tar_codec.go` `ZstdCompressed` calls `NewZstdReaderWindow(r, limit, l.UncompressedBytes)`; its callers are
    `conda/condapkg/package.go:198`, `cran/pkgfile/pkgfile.go:177` and `conan/archive/archive.go:162`. `zstd.go` opens the
    module with one goroutine, low-memory mode and `WithDecoderMaxWindow`. In the module (klauspost/compress 1.20.2)
    `framedec.go` refuses a larger window in `reset` and sets `allocFrameBuffer` to the window and 1 MiB (twice the window below
    2 MiB); `history.go` `ensureBlock` allocates it before the first block; `seqdec.go`, `seqdec_generic.go` and the assembly's
    `errorMatchOffTooBig` refuse a match past the history or the window in every path. The module has no option that cuts a
    window.
  - `malware/unpack/unpack.go:267` opens the same reader with `MaxWindow`; `budgetReader` turns `ErrWindow` into
    `unreadable_content`. `vuln/imagescan/layout.go:410` opens it for a layer, and R-VULN-036 says the analyser reads the layer
    after the walk. `conda/remote_fill.go` `inspectFile` turns the refusal into `upstream_package_mismatch` ("is not the conda
    package its path names"). Nothing below `internal/formats/conda` charges `workmem`; a request's and a fetch's ticket ride in
    the context (`httpserver/memory.go` `ChargeWork`, `Flight`). `archtest/layers.go` holds `untrusted` to `errs` and the
    standard library and lets the RubyGems and pub rule libraries import `workmem`.
  - Run (a copy of the tree outside the repository): `condapkg.Read` refuses jsonschema 4.17.3, dask 2022.11.1, python_abi 3.10
    and re2 2022.06.01 of conda-forge with "a frame of the stream declares a window of more than 67108864 bytes". Each member is
    one frame without a stated size, window 134,217,728; the info members are 4.3 to 8.5 kB and one to three blocks. With the
    descriptor rewritten to 64 MiB a read allocates 65.2 MiB; sized by the blocks 0.42 to 0.95 MiB for the info members and 0.4
    to 5.8 MiB for the `pkg` members; the bytes equal those of `zstd -d` 1.6.0. `zstd --memory=64MiB` refuses the files as
    Quader does. Piped, the tool declares 8, 32, 64 and 128 MiB at levels 19 to 22; from a file of 100 bytes level 22 declares
    100 bytes: the row of Q-ARCH-1560 that names "a file above 64 MiB" is too narrow. A stream that declares 8 MiB with a match
    3 MiB back ends, decoded with 2 MiB or 1 MiB, with the module's "match offset" error after 3,145,728 right bytes, with and
    without a checksum; with 4 MiB it reads whole. Two files of Anaconda's main channel (`_pytorch_select-0.1-cpu_0`,
    `fonts-anaconda-1-h8fa9717_0`) have a `metadata.json` of 0 bytes and declare 128 MiB; `Read` refuses them with
    "metadata.json is not a JSON object". The downloads were deleted.
  - Read in the tools' sources: conda-package-handling `conda_fmt.py` at 1.7.0, 2.0.1 (level 22, no size), 2.0.2 (level 19) and
    2.1.0 (`size=size`), its changelog; conda-build's default level 19; mamba's `package_handling.cpp`.
  - Not checked by the decider: the pre-assessment's counts (about 27,400 of 90,225 `linux-64` and 4,050 of 5,776 `noarch` files
    of Anaconda's main channel, about 3,900 of conda-forge), its run over 163 files, its 3.2 GB for 32 readers and the far match
    of mongo-tools 3.6.9. From its sample list: 90% of the 1,056 affected info members are within 64 KiB compressed and 98.9%
    within 1 MiB, which is why the look is 1 MiB. No client was run.
- **Where:** `internal/formats/untrusted/zstd.go` (the mode, the header and block walk, the mapping of the far match),
  `tar_codec.go` (`ZstdCompressed`, the option that reports the allocation), `errors.go` (the sentence), `xz.go` (the comment of
  `MaxWindow`); `internal/formats/conda/condapkg/package.go` (`walkInfo`: the charge; `checkMetadata`: zero bytes);
  `internal/archtest/layers.go` (the conda rule libraries may import `workmem`); `internal/malware/unpack/unpack.go` (`decoder`,
  the comment of `MaxWindow`, the sentence in `budgetReader`). Not changed: `vuln/imagescan/layout.go`, the index readers,
  `deb/debfile`, `conda/remote_fill.go`.
- **Tests:** all unit, milliseconds, streams of bytes to a few KiB; no integration case and no end-to-end case is added, and no
  CI leg gains a second.
  - `untrusted` (new cases beside `window_test.go`, whose strict cases stay as they are): a frame of some hundred bytes that
    declares 128 MiB reads by need with under 1 MiB allocated (an assertion on the bytes allocated); a frame larger than the
    look reads with the bound's window; a match past a small bound (the bound is a parameter, so a few KiB suffice) is
    `ErrWindow` with the new sentence, and the bytes before it are right; a frame of one segment above the bound; a bound that
    is no power of two; a second frame that declares too much stays refused; a damaged stream on a cut frame stays damage; the
    module's words for the far match. A fuzz target with a short seed list: what the by-need reader returns equals what the
    module returns with a large window, or it is a refusal.
  - `untrusted/tar_codec_test.go`: the Zstandard case of `TestR_ARCH_028_ZstdBzip2AndXzCompressedTars` now reads a tar whose
    frame declares more, and the option reports the allocation before it is made.
  - `conda/condapkg`: two fixtures the real tools wrote, 2 to 6 kB each (below): both read; a `metadata.json` of one blank, of
    `{}` and of version 3 stay refused; a recording charger (`formattest`) sees the charge and its release, also when the read
    fails; a charger that refuses ends the read with its error, not with `conda_invalid_package`.
  - `conda`: the first fixture through `inspectFile` is stored.
  - `malware/unpack`: `TestR_MAL_008_AWindowPastMaxWindowIsUnreadable` becomes two cases: a small frame that declares more is
    walked, and a match past the bound is `unreadable_content` (with a small bound set in the test).
  - A format added later that reads a Zstandard tar gets the rule with `ZstdCompressed` and adds no test.
- **What the builder proves with the real tool:**
  1. The fixtures: one small package written by conda-package-handling 1.7.0 (level 22, an empty `metadata.json`) and one by
     2.0.1 (level 22, no size), made in the conda client image by a script kept beside them; the script's output shows both
     declare 128 MiB.
  2. In the same image, once: conda, mamba and pixi each install both fixtures from a plain static channel. The versions and
     results go into the table "Client behaviour" of `conda.md` as [V-run]. A client that refuses the empty `metadata.json` is
     reported before the landing.
  3. Once, downloaded and deleted: the four reported files, at least 150 old files of Anaconda's main channel (some with an info
     member above 64 KiB and above 1 MiB) and mongo-tools 3.6.9 through `condapkg.Read` and the scanner's walk: how many read,
     how many are scanned, the bytes allocated per read, and the decoded bytes against `zstd -d`. Expected: every file read,
     every file scanned but those whose content reaches back over 64 MiB.
  4. Once, a measurement written into the Q- block: 32 readers at once over those files under a guard of 1 GiB with the charge:
     the heap in use, the number of `503`, and what a file of the 65 MiB class waits.
- **Gate:** `condalocal`, `condaremote`, `cranlocal`, `cranremote`, `conanlocal`, `conanremote`, `malware`, `conventions`; the
  unit tests of `internal/vuln/imagescan` unchanged and green.
- **Docs:**
  - `docs/spec/architecture.md`: R-ARCH-028 (the bullet on the window: a package's Zstandard tar and the scanner's walk read by
    need, the other readers by the declared window, and why a layer is among them), Q-ARCH-1560 (the row on level 22 corrected:
    a stream written without its size declares 128 MiB at level 22 whatever it holds), a Q- block beside it with the tables
    above and the measurement.
  - `docs/spec/formats/conda.md`: R-CONDA-004 (the bounds of a `.conda`, the empty `metadata.json`), Q-CONDA-25 (narrowed by a
    Q- block), the security bullet "A package file is read within bounds", rows in "Client behaviour" (what each version of
    conda-package-handling writes; the three clients on the fixtures). `docs/spec/formats/cran.md` and `conan.md` where they
    describe their Zstandard archive's window.
  - `docs/spec/malware-scanning.md`: R-MAL-007, R-MAL-008 and the row of `unreadable_content`; Q-CONDA-22's sentence on the
    zip's members where it names the window. `docs/spec/vulnerability-scanning.md` R-VULN-036: one sentence that the layer's
    bound is the declared window, and why.
  - `docs/security/malware-scanning.md` (the row "no decoder holds more than a window of 64 MiB" and its test names) with **an
    H- gap** in its last section: a file whose content really reaches back more than 64 MiB is not scanned (mongo-tools 3.6.9 by
    the pre-assessment's run). `docs/security/image-scanning.md`: unchanged in substance, one clause.
    `docs/security/deb-contents.md`: unchanged.
  - `docs/developer/formats.md` (the row of `zstd.go` in the helpers' table, the option of the tar codec),
    `docs/developer/conda.md` (the reader, the charge, the fixtures' script).
  - `docs/manual/formats/conda.md`: nothing to add unless it lists refused packages; the builder checks and says so.
- **Depends on / collides with:** build on `2987f2888a` (SRF-ARCHIVE-1: `condapkg/package.go` `walkInfo`, `untrusted/tar.go`)
  and after `7db69e12ed` (SRF-CONDA-2, same format and spec page; no shared function). `499da55675` (SRF-RPMBASE-1): no shared
  file. The packages of `landing-sr` are on main since `b3291c6718`. SRF-BOUNDKEYS-1 takes the bound key of the window and the
  dictionary and the sentence of conda's `inspectFile` for a bound; it touches `untrusted/errors.go` after this package.
  SRF-FILLCHARGE-1 charges in the engine, not in this reader. SRF-RPMZCK-1 builds on the strict reader of `zstd.go`: no shared
  hunk.
- **What a user or administrator notices:** packages of Anaconda's main channel built until October 2022 and conda-forge's
  `.conda` files of 18 to 30 November 2022 install through a remote and can be uploaded; before, a remote refused them as
  `upstream_package_mismatch` (by the code a `502` or a cut transfer; not run) and an upload answered `400`. The malware scanner
  checks them instead of calling them unscannable. No setting. An info member whose content really reaches back more than
  64 MiB is still refused, now with a sentence that says so; under load a read may wait and end `503 server_busy`.
- **For the owner:** none to decide. One line for him: old packages of Anaconda's main channel and of conda-forge's first two
  weeks of `.conda` files now work through Quader, with no setting and no more memory per replica.

### SRF-CONDARELATIONS-1: A conda channel served by Quader no longer tells pixi to read another repository as well

- **Findings:** none of the report; reported by the builder of SRF-CONDA-2 (`7db69e12ed`): a remote passes its upstream's
  `info.channel_relations` (CEP 42) on, and pixi follows a relative reference into another repository of the same installation.
- **Size:** S, at its upper end: one more member in a rewrite that exists, one streaming copy of a classic index without one
  member, one branch in one handler. No table, no migration, no screen.
- **What is built:**
  1. **The rule.** An index a Quader repository serves names no other channel: the `info` of its shard index and of its classic
     index holds no member `channel_relations`, for every class, every caller and every set of delivery rules. Channels are
     combined where the installation or the user says so: in a virtual repository, or in the client's own channel list.
  2. **The shard index of a remote.** `RewriteIndexBases` leaves every member of that exact name out of `info`, whatever its
     kind (an object, a text, a number), and says that it did; the map header counts one member less. `rewriteIndex` returns the
     stored bytes only when both bases are `""` and nothing was left out. Shards are untouched, so their hashes stay true
     (Q-CONDA-8).
  3. **The classic index of a remote.** A stored index whose `info` names the member is sent as a copy without it: the member
     cut out of `info` by its exact name as a client reads it (a name written with an escape included), every other byte as the
     upstream wrote it, also `removed`, `repodata_version` and sections Quader does not know. `repodata.json` is cut while it is
     inflated; `.zst` is compressed again while it is sent (`repodata.NewCompressor`, as the filtered index is). Such an answer
     has no `Content-Length` and an ETag form of its own. An index that does not name the member is served as stored, byte for
     byte, as today.
  4. **Knowing which it is.** `info` leads in the presets' indexes and in every index that declares the member (it stands at
     bytes 42 to 44 of prefix.dev's), so the handler reads the head. For an index whose `info` stands behind its records (8 old
     channels of the 43 that answered the pre-assessment) the answer is found by one pass and kept per document digest in the
     replica. How it is kept is the builder's choice; what must hold: no request is answered with the
     member, and an index whose leading `info` does not name it costs no more than a read of its head.
  5. **`RenderVersion` rises**, so no cached rendition and no client's ETag keeps an index with the member.
  6. **Nothing to build for the other paths, a test pins each:** a remote under delivery rules, a caller whose read depends on
     the name, a virtual, a local and the built classic index write their own `info` and never held the member. An upload cannot
     set it: `info` is Quader's, and a member of that name in a package's `index.json` stays in its record, where no client
     reads it.
  7. **Not refused.** The index is stored and served; no `502`, no finding on the remote. The member carries no file address,
     CEP 42 allows it, and conda and mamba ignore it.
- **Decisions** (the development agent's; a Q- block on `conda.md`, which amends Q-CONDA-8 and Q-CONDA-9):

  *What a remote does with its upstream's channel relations*

  | Option | For | Against |
  |---|---|---|
  | (a) Pass it on and document it | no work; CEP 42 intact; the upstream's bytes and validators stay; in the project `upstream` the presets `bioconda` and `conda-forge` are siblings with the channels' own names (R-CONDA-021, Q-CONDA-73), so there `../conda-forge` would be the right repository | everywhere else the target is whatever repository has that key, also in another project (`../../q/sec`); the upstream decides it, not the administrator; the same remote stops saying it once it has a delivery rule or the caller's read is narrower; a member of the wrong kind makes pixi refuse the whole channel while Quader serves it; no preset declares one today |
  | (b) Leave it out of every index a remote serves (**chosen**) | one answer for every class, caller, rule set and client; the reference was written about the upstream's host and is not true in Quader's namespace; same treatment as `base_url` of the shard index; refuses no channel; the wrong-kind case disappears | a pixi user of a declaring channel lists conda-forge as conda and mamba users do; a classic index of such a channel is no longer the upstream's bytes: `.zst` is compressed again per answered request |
  | (c) Refuse the index with `502`, as for `base_url` | smallest code; loud | takes 7 of 35 public channels read away from every client (prefix.dev's bioconda, five robostack channels, pixi-build-backends) for a member that names no file and that two of three clients ignore; anaconda.org's bioconda preset would stop on the day it adopts the CEP |
  | (d) Keep `../<key>` only, or rewrite the reference to the repository that has the referenced upstream | keeps pixi's comfort; the rewrite gives the reference its true meaning | the first still rests on equal keys and differs by caller and rule; the second is a feature: the index would depend on the caller and on other repositories' settings, the rendition cache no longer holds, and it composes channels beside the virtual repository and its name claims |

  **Chosen:** (b). **Why:** the member is a statement about the upstream's own host. Quader already empties `base_url` and
  `shards_base_url` for that reason, and four of its six serving paths never passed the relation, so today one remote says two
  things. The threat alone is low: the target repository is still decided by the caller's own read, nothing returns to the
  upstream, and whoever controls the upstream controls every name of the declaring channel already. What decides is that an
  untrusted document picks further repositories of the installation for a client, with a priority, without the administrator or
  the user having named them. The virtual repository is Quader's way to combine channels (Q-CONDA-14): it serves all three
  clients and applies the claims. (a)'s one good case, the presets, does not exist yet: neither `conda.anaconda.org/bioconda`
  nor `conda-forge` declares a relation.

  *How the classic index loses the member*

  | Option | For | Against |
  |---|---|---|
  | (a) A copy without the member while it is sent; `.zst` compressed again (**chosen**) | stores what the upstream sent and renders at the answer, as Q-CONDA-8 does; every other byte and section kept; only declaring indexes pay | about 0.2 to 0.7 s of one core per `.zst` answer of a bioconda-sized index [the pre-assessment's one run]; no `Content-Length` |
  | (b) `repodata.json` cut while inflated, `.zst` answers `404` for such an index | no compression; every client takes a `404` of `.zst` [V-run, R-CONDA-013] | the client loads 55 MB instead of 8 MB |
  | (c) The remote's build, as under delivery rules | validators and a length; no cost per request | a job and a stored build per subdir; `removed`, `repodata_version` and `v3` are lost; the index lags (H-4045) |
  | (d) Cut at the fill, in `AcceptResponse`, and store the copy | one door for every reader; nothing per request | a copy stored under an older rule stays until the upstream changes; an `info` behind the records needs a second way; the stored digest is no longer the upstream's |
  | (e) The shard index only | one line | CEP 42 demands both forms agree; pixi reads the classic index when an upstream has no shards [the pre-assessment's run]; a rule on one of two sibling paths |

  **Chosen:** (a). **Why:** only clients that read no shards ask for it (conda before 26.5.0, mamba without a shard index), a
  `304` costs nothing, and all 7 declaring channels serve shards. If the builder measures more than about 5 s for an index of
  the size of conda-forge's `linux-64`, the fallback is (b) for that index, not (c).

  *One name or a list of known members*

  | Option | For | Against |
  |---|---|---|
  | (a) Leave out `channel_relations` alone (**chosen**) | exactly what was examined and run; every other member of a later CEP still reaches the client | the next member that names a channel passes until it is seen |
  | (b) Write `info` from a list of known members | closed against later members | drops members nobody examined, such as `virtual_package_detectors`, which rattler reads; that is a decision of its own |

  **Chosen:** (a). A line in `open.md` asks for a look at `virtual_package_detectors`; its answer decides whether `info` becomes
  a list.

  **Checked in the code by the decider** (at `7db69e12ed`, read; where marked, run in a scratch module of that commit's codecs):
  - `repodata/shards.go` `rewriteInfo`: only `base_url` and `shards_base_url` become `""`, every other member is copied raw.
    Run: `RewriteIndexBases` keeps the member; with both bases `""` the output equals the input, so `rewriteIndex` (`remote.go`)
    returns the stored bytes.
  - `handlers_remote.go` `handleRemoteRepodata`: without rules and without a filter the stored document is copied or only
    inflated.
  - `repodata/address.go` `addressName` knows `url`, `urls` and `base_url`. Run: `CheckAddresses` passes
    `{"base":"../../q/sec"}`, an absolute base, the text `"../sib"` and an `info` behind the records; it refuses an `info` that
    names the member twice, so a stored index names it at most once.
  - `delivery.go` `renderDelivered`, `handlers_remote.go` `filterIndex`, `delivery.go` `writeFilteredClassic`, `virtual.go`
    `index`, `index.go:174`, `shards.go` `writeInfo`, `repodata.go` `NewWriter`: each writes an `info` of its own. Run:
    `ReadShardIndex` plus `WriteShardIndex` drops the member.
  - CEP 42, fetched from conda/ceps: Accepted 2026-04-17; a reference must start with `../` and `../..` is valid; both index
    forms must agree; the user's order wins; whether a client may load a channel without consent is left open.
  - Fetched on 2026-12-24, the first 400 bytes each: prefix.dev's `bioconda/noarch` and `robostack-jazzy/linux-64` declare
    `"base": "../conda-forge"` as the second member of `info`; prefix.dev's `conda-forge`, and `conda.anaconda.org`'s `bioconda`
    and `conda-forge`, hold `subdir` alone. prefix.dev answers with a redirect to `packages.prefix.dev`.
  - rattler's main branch, read: relations are followed by default, `../../x` is accepted, an absolute reference is refused.
  - Not checked by the decider: the runs of pixi 0.87.0, conda 26.9.4 and mamba 2.9.0 (the pre-assessment's, against a stub with
    Quader-shaped paths, not against Quader), the count of 7 in 35 channels, the cost figures, and what a Bastion serves of a
    remote's index.
- **Where:** `internal/formats/conda/repodata/shards.go` (`RewriteIndexBases`, `rewriteInfo`); `repodata/repodata.go` or a small
  file beside it (the copy of a classic index without the member, on the reader's own scanner);
  `internal/formats/conda/remote.go` (`rewriteIndex`, the comment of `Rewrite`); `handlers_remote.go` (`handleRemoteRepodata`,
  `docETag`'s form); `index.go` (`RenderVersion`); `condatest/channel.go` and `test/condastub/stub.go` (an option that writes
  the member into both forms).
- **Tests:** cheapest tier, bytes, microseconds unless said. A format added later costs nothing: every test is conda's own.
  - Unit, `repodata`: `TestR_CONDA_012_TheUpstreamBasesAreRewritten` extended: the member is gone as an object and as a text,
    the other members of `info` are kept, the result reads with `ReadShardIndex`. The classic copy, one table: `info` first,
    `info` behind the records, the member first, last and alone in `info`, of the wrong kind, its name written with an escape,
    the same text inside a record and inside a string kept, pretty-printed as prefix.dev writes it, fed one byte at a time;
    `removed`, `repodata_version` and a `v3` section kept byte for byte; no member means the same bytes; every result passes
    `CheckAddresses`. `WriteShardIndex` and `Writer` write no such member (one assertion each in their existing tests).
  - Unit, `conda`: `TestR_CONDA_012_AServedShardIndexNamesNoBase` extended with an index whose bases are `""` already and that
    names a relation (the fast path), and one without it that stays the stored bytes.
  - Integration, `condaremote`: one more assertion in an existing case over the stub, whose channel declares a base: the shard
    index, `repodata.json` and `repodata.json.zst` name no relation, and a second `GET` with each ETag is `304`. Under a second,
    under 2 KiB. No new set, no e2e case.
  - CI: the job `unit tests` and the area `condaremote` gain under a second each; no leg gains anything else.
- **What the builder proves with the real tool:** with pixi of the conda client image against a running Quader (the integration
  stack and the stub): a remote whose upstream declares `"base": "../sib"`, where `sib` is a second repository of the project
  that holds the wanted name in an older version. Before the change pixi asks `sib` and takes its version; after it pixi asks
  for no second channel and takes the declaring channel's. The same with an upstream without a shard index (the classic index
  alone), and with the member as a text: pixi refuses the channel before and reads it after. conda and mamba of the image once,
  before the change: neither asks for `sib`. The versions and answers go into the table "Client behaviour" of `conda.md` as
  [V-run]. Once, not kept: the copy over prefix.dev's `bioconda/noarch/repodata.json.zst` (about 8 MB, downloaded, deleted
  afterwards): the result differs from the original by the member alone, with the seconds for the inflated and the compressed
  form; and what a Bastion serves of such a remote.
- **Gate:** `condaremote`, `condavirtual`, `condalocal` (`RenderVersion` is shared), `conventions`
- **Docs:** `docs/spec/formats/conda.md`: R-CONDA-012 ("Only these two members are rewritten" names the third), R-CONDA-013
  ("served as stored" gets its exception and the measured seconds), one sentence in R-CONDA-006 that Quader's own indexes name
  no other channel, the rows of the client table, a pointer from Q-CONDA-8 and Q-CONDA-9 to a new Q- block with the three tables
  above, the security note "No index sends a client past Quader" widened by one sentence, and an H- gap: a channel's declared
  relations are not passed on, live for pixi with a remote of a declaring channel, with the way out.
  `docs/security/remote-repositories.md` (what a Conda remote changes in a document it passes on); `docs/developer/conda.md`
  (the remote class, Tests); `docs/developer/test-cost.md` (the tests added); `docs/manual/formats/conda.md` and
  `internal/formats/conda/guide/what-remote.md` or `troubleshooting.md`: one sentence each, that a channel built on another one
  (bioconda, robostack) needs conda-forge beside it, best as a virtual repository with conda-forge first.
  `docs/projektplan/open.md`: the line on `virtual_package_detectors`.
- **Depends on / collides with:** after SRF-CONDA-2 (`7db69e12ed`, built, not on main): the same `shards.go`, `repodata.go` and
  `remote.go`, and it relies on that commit's strict reading of `info` at the fill. SRF-ARCHIVE-1 (`2987f2888a`) touches
  `condapkg/package.go` and four lines of `conda.md`: no shared function. SRF-RPMBASE-1 (`499da55675`) and `landing-sr` change
  `docs/decisions.md` and `docs/security/remote-repositories.md`: text conflicts at the landing, read one by one. No other
  package raises conda's `RenderVersion` (it is 1 on main, on `landing-sr` and in the three commits).
- **What a user or administrator notices:** pixi reads exactly the channels its manifest lists, as conda and mamba always did.
  Who uses a remote of a channel that declares a base (today prefix.dev's bioconda and robostack channels) and relied on a
  repository with the key `conda-forge` beside it lists that repository, or asks for a virtual repository with conda-forge
  first. An administrator sets nothing: no upstream decides any more which other repositories of the installation a client
  reads. A client without shards that asks such a channel's `repodata.json.zst` waits for a compression. The five presets do not
  change: none declares a relation.
- **For the owner:** none

### SRF-REALPKG-1: Old pub and npm packages that end in zero padding, and charts with the same file packed twice, are read

- **Findings:** none of the report; reported by the builder of SRF-ARCHIVE-1 ("pub: html_unescape 2.0.0 and english_words 4.0.0
  carry data after the gzip stream. Helm: elastic-agent 9.6.0 holds one file name twice, so its upload is refused.").
- **Size:** M: two rules of the shared tar reader, the same first rule in npm's own reader, one option set in the chart reader,
  the sentences of two refusals, the pages that state the old rules. Built as two commits, the padding first.
- **What is built:**
  1. **Zero padding after the gzip stream is read as padding.** `finish` of the shared tar reader reads what follows the gzip
     stream to the end of the file and refuses the first byte that is not zero; zeros alone pass. Everything else stays refused:
     any other byte, a second gzip member (also an empty one), zeros followed by a member. The rule holds for a gzip-compressed
     tar only; a plain tar and one compressed with Zstandard, bzip2 or xz keep "nothing after the stream". The zeros are stored
     bytes, not inflated ones: they count against the size bound of the upload or the fill and against nothing else, and there
     is no bound of their own. The loop reads below the counting reader, so it checks the context itself. A digest or a size a
     format takes of the archive still covers the whole file (pub's SHA-256 and size, npm's SHA-1 and SHA-512).
  2. **The same rule in npm's own reader** (`Validate`, after `drainZeros`): one rule for every gzip-compressed tar Quader
     reads.
  3. **A file a chart archive holds twice with the same content counts once.** A new option of the tar reader, set by the chart
     reader on both of its walks: a second entry whose cleaned name was seen before is admitted when both entries are regular
     files, spell the name alike, and have the same size and the same SHA-256. It is consumed inside `Next` and never handed
     out. Refused as before: a second entry with other content, with another spelling of the name, or one that is a link or a
     directory; every other rule of the reader holds for the twin as for any entry, and it counts against the entries and the
     declared bytes. Without the option nothing changes: pub, and every other format, keeps refusing a name used twice.
  4. **What the hashing may not change.** The reader hashes what `Read`, `ReadEntry` and `Stream` hand out and drains the rest
     of an entry at the next `Next`. The drained bytes are held to the inflated cap alone, as skipped content is today: not to
     the ratio of an entry, and not to the bytes read into memory. A chart that reads today reads afterwards.
  5. **The two sentences.** The refusal of bytes after the stream says that only zero padding may follow it. The refusal of a
     differing twin names the file and says that its two copies differ; for a file below `charts/` the Helm upload adds what
     helps: a dependency lies in `charts/` both unpacked and as an archive, remove one and run `helm package` again.
  6. **Every caller is read once.** The builder reads each caller of `untrusted.NewTarGz` (21 files on `main`, the ClamAV
     database and the Ansible signature among them) and writes into the decision block, one sentence each, why zeros after the
     stream change nothing of what that caller's client reads.
- **Decisions** (the development agent's: a Q- block on `architecture.md` for the padding, which narrows Q-NPM-18's "no trailing
  bytes", and a Q- block on `formats/helm.md` for the twin):

  *What follows the gzip stream*

  | Option | For | Against |
  |---|---|---|
  | (a) Zeros to the end of the file pass, in every gzip-compressed tar; anything else is refused (**chosen**) | reads the 24 % of the sampled versions of pub's 300 most used packages that carry it [pre-assessment; a spot check of 18 archives agrees]; one reading: `dart pub get`, npm, bsdtar, Python and Go's gzip all yield the same files [run]; no amplification, the size bound holds them | a reader that reads the gzip stream to its very end may stop with an error (Go's gzip with several members, `gzip -t` exits 2): it fails, it does not read other files |
  | (b) Also an empty second gzip member | tolerant of one more writer | none found in 450 whole archives; a member is what `tar -i` and readers of several members go on to read |
  | (c) Ignore everything after the first stream, as the clients do | nothing a client installs is refused | a second member's files are seen by one reader and not by another, which is what R-ARCH-028 refuses |
  | (d) Keep the refusal and say it better | no reader changes | refuses widely used versions (`provider` 4.3.3, `path` 1.6.4, `dio` 3.0.10, `bloc` 6.1.0) for bytes no reader reads as anything; a published version cannot be repacked |
  | (e) A fixed bound on the padding (one record, 10 KiB) | a number to state | a number of its own, which Q-ARCH-1395 declined for the zeros inside the stream; a writer with a larger record is refused though the bytes cost nothing |

  *A name used twice in a chart archive*

  | Option | For | Against |
  |---|---|---|
  | (a) A regular file repeated with the same spelling and the same bytes counts once, on both walks of the chart reader; pub and the others keep the refusal (**chosen**) | whichever copy a reader takes, it reads the same bytes, so R-ARCH-028's reason holds; `helm package` writes such archives and Helm installs them [run]; all real twins seen were equal | the walk hashes every file it passes, about 1.5 ms a chart [pre-assessment's measurement]; 32 bytes kept per file, at most 10,000 |
  | (b) The same, on the strict walk only | the page's walk unchanged | two rules for one archive type; the rule of point 4 is needed for the strict walk anyway, and with it nothing separates the walks |
  | (c) Let twins pass below `charts/` whatever their bytes | also admits what `helm package` writes from an old unpacked dependency beside a new archive | Helm itself has no single winner there: it renders the last copy and prints the first README [run]; a scanner and the install may see different files |
  | (d) The last of two names wins, as tar | little code | same as (c), for the chart's own `Chart.yaml` too |
  | (e) Keep the refusal | no reader changes | `rook-ceph`, `openebs` and `elastic-agent` cannot be uploaded, and once the remote's fill uses the upload's reader not promoted either, although Helm reads them one way |

  **Chosen:** (a) and (a).

  **Why:** both rules exist so that Quader and a client read one archive (R-ARCH-028; Q-NPM-18 for npm). Zeros after the stream
  and a byte-equal twin have exactly one reading; what has two (other bytes, a second member, a twin with other content) stays
  refused, so the bound still protects what it protected. The refusals hit real, widely used packages and protect against
  nothing in them. Q-PUB-41 already holds that a version the upstream serves and every client installs is usable through Quader;
  Q-NPM-18 says it is revisited when a client's archive is refused. pub keeps its refusal of a name twice because `dart pub`
  refuses it too (R-PUB-004). The padding rule goes to every gzip-compressed tar, since a decision at one format holds for every
  format (the owner, 2026-11-19); it does not go to the other compressions, for which no real package was found.

  **Checked in the code by the decider** (main 798e441779, and a scratch copy of 2987f2888a):
  - `finish` (`internal/formats/untrusted/tar.go:438`) takes zeros inside the stream (Q-ARCH-1395) and then refuses any byte
    after it (`:456`); `admit` (`:285`) refuses a second entry of a cleaned name whatever its content. npm's reader has its own
    copy (`internal/formats/npm/tarball/tarball.go:309`). No decision block speaks of zeros after the stream: R-ARCH-028 and
    Q-ARCH-1395 are about the zeros after the tar's end, Q-NPM-18 about "a second gzip member or trailing bytes".
  - pub: an upload answers `422 pub_invalid_archive` (`archive.go` `refusal`); a remote stores the archive with its listing's
    row and `pub.unread` (`fill.go:86`, Q-PUB-44). Helm: `readChart` (`upload.go:254`) answers `invalid_chart` naming the entry;
    the walk without `Chart.yaml` stops at README and values, so the pages of these charts read today.
  - By run, the real packages: `html_unescape` 2.0.0 (30,720 bytes, 7,445 zeros after the stream) and `english_words` 4.0.0
    (2,365,440 bytes, 85 zeros) are refused by Quader's reader and installed by `dart pub get` of Dart 3.14.4 from pub.dev.
    `underscore` 1.2.2 (8,355 zeros) is refused by npm's reader and installed by npm 11.21.3. `elastic-agent` 9.6.0 holds 24
    names twice and `rook-ceph` 1.21.5 nine, every pair byte-equal and spelled alike, all below `charts/<dependency>/`; both are
    refused by the strict walk, and Helm 4.3.3 shows, lints and renders `elastic-agent`.
  - By run, crafted: Dart refuses a path twice with equal bytes ("Tar file contained duplicate path"). Helm with differing twins
    takes the last for `show chart` and for rendering, the first for `show readme`, and prints both for `show values`. With the
    padding rule in the scratch copy both pub packages read, and other bytes, an empty member, a second member and zeros
    followed by a member are refused.
  - Where the pre-assessment was wrong or is changed: `helm show values` prints both copies, not the first; SRF-CONANLINK-1 is
    on `main` already (d20107b6bc) and is no collision; the option is set on both walks, not the strict one alone; the twin must
    be spelled as the first, since it never reaches the chart reader's own check of names; H-4327 needs no change.
  - Not checked by the decider: the counts of the samples (1,000 and 300 pub names, 291 charts, the other registries); GNU tar;
    `openebs`; that `helm package` writes differing twins; the prototype of the twin rule and its cost.
- **Where:** `internal/formats/untrusted/tar.go` (`finish`; a new `TarOption`, `Next`, `admit`, `Read`, `Stream`, the comment of
  `TarReader`); `internal/formats/npm/tarball/tarball.go` (`Validate`); `internal/formats/chartarchive/chartarchive.go` (`Read`:
  the option on both walks; the sentence of a differing twin); `internal/formats/helm/upload.go` (`readChart`, the hint) and the
  catalogue text of `invalid_chart`. No change in `internal/formats/pub`. RubyGems' `gunzip` of a gem's members has a rule of
  its own and is left alone: no real gem was measured.
- **Tests:** unit only, archives of a few hundred bytes, milliseconds each; about a second for all packages together.
  - `untrusted`: zeros after the stream are read; another byte, an empty member, a second member and zeros followed by a member
    are refused; a plain tar and a Zstandard one with a byte after the stream stay refused. With the option an equal twin is
    handed out once and counted twice; a differing twin, one of another size, one spelled otherwise, a link twin and a directory
    twin are refused; without the option an equal twin is refused; a file passed over that compresses past the ratio still
    passes.
  - `pub/archive`: one row, a padded archive is read and its SHA-256 and size are those of the whole file. The rows "data after
    the archive" and "a path twice" stay.
  - `npm/tarball`: one row beside "bytes after the gzip stream are refused".
  - `chartarchive`: an equal twin is read on both walks; a differing twin is refused with the file's name; the case "a README
    after a large file" of `TestR_OCI_042_TheStoredDocumentSaysWhatTheArchiveDecided` stays as it is.
  - `helm`: one row, the upload's sentence for a differing twin below `charts/` carries the hint.
  - No new integration case and no client leg. A format added later adds nothing: the padding rule is the shared reader's, and a
    format sets the twin option only if its own client reads such an archive.
- **What the builder proves with the real tool:** (1) `dart pub get` from a local Quader repository for an uploaded padded
  archive and through a pub remote for `html_unescape` 2.0.0: installed, the version's page shows README, CHANGELOG and license,
  no `pub.unread`. (2) `helm push` or the upload of `elastic-agent` 9.6.0 and `rook-ceph` 1.21.5, then `helm pull` and `helm
  template` from Quader. (3) `helm package` of a chart with a dependency both unpacked and packed in `charts/`, two versions:
  the upload is refused with the sentence, and the sentence is true of that archive. (4) Once, not a test: the new readers over
  a few hundred archives of pub's most used names and the 300 most starred charts, expected none refused for these two reasons;
  the numbers go into the decision blocks.
- **Gate:** `publocal`, `pubremote`, `helmlocal`, `helmremote`, `ocilocal`, `npm`, `conventions`. The other formats that read
  through the shared reader are covered by their unit tests in `make test`; their behaviour changes only for an archive that
  ends in zeros.
- **Docs:**
  - Spec: `architecture.md` R-ARCH-028 (the sentence on `NewTarGz`: zeros after the gzip stream; the sentence on duplicate
    names: the chart archive's rule is its format page's) and a Q- block; `formats/npm.md` R-NPM-007 ("one gzip member, with no
    byte after it") and a note at Q-NPM-18; `formats/pub.md` R-PUB-004 (padding is read; a path twice stays refused, as the
    client); `formats/helm.md` R-HELM-005 and a Q- block; `formats/oci.md` R-OCI-042 (the same reader). No new H- gap; H-4327
    stays as it is.
  - Security: `docs/security/npm.md` row 6.
  - Developer: `formats.md` (the rows "Names" and "After the archive" of the readers' table), `npm.md` (the reader stack), the
    Helm page's reader section, `test-cost.md` (the new rows).
  - Manual: `formats/helm-charts.md` (one sentence: a chart with a dependency packed twice is stored when the copies are equal,
    and what to do when they differ); `reference/error-codes.md` through the catalogue (`invalid_chart`, `npm_bad_publish`,
    `pub_invalid_archive`: only zero padding after the archive).
- **Depends on / collides with:** after 2987f2888a (SRF-ARCHIVE-1, built, not on `main`), which changes `admit` and
  `chartarchive.go`: this package is built on top of it. No hunk shared with 7db69e12ed (SRF-CONDA-2), 499da55675
  (SRF-RPMBASE-1) or the branch `landing-sr`, which do not touch the tar reader. Before SRL-HELMFILL-1 (the upload's reader on
  every remote fill) and SRL-COPYREAD-1 (no promotion of a `pub.unread` archive): those two would turn today's missing README on
  a remote into a refused promotion of these packages.
- **What a user or administrator notices:** older versions of pub packages from a remote show their README, changelog, license
  and SDK and can be uploaded; `rook-ceph`, `openebs`, `elastic-agent` and charts packed like them can be uploaded to a Helm
  repository. A chart whose two copies of a file differ is refused with the file's name and what to do. Old npm tarballs that
  end in zeros are read. Nothing to set.
- **For the owner:** none. One line for the release notes: packages that were refused for padding or for a file packed twice are
  now stored.
