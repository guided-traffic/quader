# Security fixes · Follow-ups with a decision of their own

One part of [the plan of the security review's fixes](../security-fixes-plan.md#follow-ups-the-builders-reported): finds the
builders reported whose option is a decision about security. On 2026-12-24 one agent read and ran each find, a second checked
the facts again and decided. The order across the queue and what is in work stand in the plan; where this page and the plan
differ, the plan holds. A frame leaves this page when its package lands; what it decided stands then in the specification:
SRF-ANSBOUNDS-1 in Q-ANS-176 to Q-ANS-178 of [ansible.md](../../../spec/formats/ansible.md); SRF-TARLINK-1 in Q-ARCH-1597 of
[architecture.md](../../../spec/architecture.md) and Q-PUB-59 of [pub.md](../../../spec/formats/pub.md); SRF-CONDAZSTD-1 in
Q-ARCH-1598, and Q-CONDA-81 and Q-CONDA-82 of [conda.md](../../../spec/formats/conda.md); SRF-CONDARELATIONS-1 in Q-CONDA-83 and
Q-CONDA-84 there.

The commits the frames name (`7db69e12ed` SRF-CONDA-2, `499da55675` SRF-RPMBASE-1, `2987f2888a` SRF-ARCHIVE-1, `69f422abb2`
SRF-ANSBOUNDS-1, `8b107a9332` SRF-TARLINK-1) are the builders' own; the five packages landed the same day, as did what the
frames call the branch `landing-sr`, so "built, not on `main`" is out of date and every package below starts from `main`. "The
decider" is the agent that decided, "the pre-assessment" the one that read first.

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
     `502` of a real archive whose pubspec spells its version otherwise than the listing (SRF-PUBVERSION-1); a refused fill that
     is fetched again at every request (SRF-REFETCH-1); the class of a reader's refusal in the fills of the other formats
     (SRF-REFUSEDDOC-1).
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
    `2.10.02+1`) where the listing names `20.4.0`, `0.0.1`, `2.10.2+1`. That is today's answer on `main` and a find of its own.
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
  its test and Q-PUB-59. After SRF-REALPKG-1, as a hard condition: without its padding rule this package answers `502` for
  about one real archive in nine (60 of 550; 212 of 1,205 in the pre-assessment's sample). No hunk shared with
  SRF-TARGLOBAL-1 and SRF-TARLOCAL-1, which change the shared reader and not `pub/archive` or `pub/fill.go`; their new
  refusals are `502` at a pub remote through this rule, and none of 420 real pub archives holds what SRF-TARLOCAL-1 refuses
  (its decider's run). SRL-COPYREAD-1 reads `pub.unread` at a copy and stays true. SRL-HELMFILL-1 gives the Helm fill a reader
  and stores what it refuses: what a chart gets that the link rule refuses is to be stated there.
- **What a user or administrator notices:** a pub remote answers `502` for an upstream's archive that breaks a rule or a bound
  of Quader's, with a sentence that says Quader refused it and which entry and rule; the Downloads tab shows the refusal as
  Quader's, not retried. Until now such an archive was stored and marked, without README, changelog and license. An archive
  whose `pubspec.yaml` alone Quader does not read is stored and marked as before. No real archive of 1,783 is refused. Nothing
  to set.
- **For the owner:** none. One line for the release notes: a pub remote no longer stores an archive it could not read to its
  end.
