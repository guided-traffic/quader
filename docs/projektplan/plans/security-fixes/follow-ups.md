# Security fixes · Follow-ups with a decision of their own

One part of [the plan of the security review's fixes](../security-fixes-plan.md#follow-ups-the-builders-reported): finds the
builders reported whose option is a decision about security. On 2026-12-24 one agent read and ran each find, a second checked
the facts again and decided. The order across the queue and what is in work stand in the plan; where this page and the plan
differ, the plan holds.

The commits the frames name (`7db69e12ed` SRF-CONDA-2, `499da55675` SRF-RPMBASE-1, `2987f2888a` SRF-ARCHIVE-1) are the builders'
own; the three packages landed the same day, as did what the frames call the branch `landing-sr`, so "built, not on `main`" is
out of date and every package below starts from `main`. "The decider" is the agent that decided, "the pre-assessment" the one
that read first.

### SRF-ANSBOUNDS-1: community.general and other widely used Ansible collections are no longer refused for a test file that compresses well or for a large meta/runtime.yml

- **Findings:** none of the report; reported by the builder of SRF-ARCHIVE-1 ("community.general 14.1.0 is refused because its
  meta/runtime.yml is over 64 KiB: by the code a Galaxy remote cannot serve it. theforeman.foreman 6.0.0 fails on the 100:1
  compression ratio."). The find is larger than reported: community.general also fails the ratio, so the newest release of each
  of its 15 majors is refused today, at a publish and in a remote's fill.
- **Size:** S: one option on three tar readers, the reading of one optional file, one error mapping, their unit tests and the
  pages that state the old numbers. No migration, no setting, no screen. Priority high: a Galaxy remote cannot serve the
  collection behind about 18 % of the Galaxy's downloads.
- **What is built:**
  1. **The compression ratio of a collection or role archive is the archive's, not an entry's.** The three passes that digest
     or walk every member set `untrusted.PassBounds(0, 0)`: `collection.ReadArchive` (publish, a remote's fill, the reindex, the
     documentation, the changelog, the signature store), `readCollection` of the signature check, and `checkRoleArchive`. The
     number stays 100:1; it is held for the inflated bytes so far against the compressed bytes consumed so far, with the one
     allowance of 128 KiB, as Q-ARCH-1401 decided for a pass that digests every entry. Unchanged: 10,000 entries, 2 GiB
     inflated (`signatures.max_content_size` for the signature check), the deadline, the bytes read into memory, the ratio of
     an entry for what is read into memory (`MANIFEST.json`, `FILES.json`) and for the zeros after the archive's end.
     `internal/formats/untrusted/tar.go` is not changed.
  2. **`meta/runtime.yml` never refuses an archive.** It is streamed through its digest like every other member and compared
     with `FILES.json`, whatever its size. A file of at most 1 MiB (its declared size) is also kept, in a buffer sized once from
     the header, as the tap keeps a member; so only the archive's ratio applies to it. Its `requires_ansible` is read when the
     file holds at most 40,000 YAML indicators, counted by `yamlscan.Indicators` before the tree is built, and at most 20,000
     nodes: the numbers of the documentation's YAML (R-ANS-031, Q-ANS-174), so the format has one set. A file past one of the
     three leaves the field empty with a warning that names the bound, as an anchor, an alias or a tag does today, and the
     archive is accepted. `collection.TapBytes` follows `MaxRuntimeBytes`: 46 MiB remain, above the generator's 40 MiB.
  3. **A bound of Quader's that a remote's archive crosses is called Quader's.** `InspectFill` and `checkRoleArchive` raise a
     crossed bound (`collection.Error.Bound`, `untrusted.IsTooLarge`) with the code `upstream_item_too_large` and a sentence
     that begins with Quader's refusal and carries the reader's detail, as `unreadTarball` of Hex does: class `bound`, side
     Quader, not retried. An archive refused for its structure or for a `FILES.json` that does not match keeps today's answer.
  4. **What stays refused, and is said so:** an archive that as a whole compresses by more than 100:1 beyond the first
     128 KiB (a small collection that ships a large file of zeros), more than 10,000 entries, more than 2 GiB inflated. H-851
     is widened to name the first.
- **Decisions** (the development agent's: a Q- block on `formats/ansible.md` that takes up Q-ANS-30's "Revisit if a real
  collection is refused", and a note at Q-ARCH-1401):

  *How the compression ratio is held for a collection or role archive*

  | Option | For | Against |
  |---|---|---|
  | (a) 100:1 over the whole stream so far, by `PassBounds(0, 0)` on the three passes (**chosen**) | admits every archive of the sample that the client installs: the 200 most downloaded collections need at most 21:1 as a whole [pre-assessment's run; five archives measured again by the decider]; the worst case stays what it is today, about 100 times the bytes sent [run]; stops the archive of many small files of zeros, which passes today (2.9 MB inflate to 1.18 GB in 1.7 s) [run]; no new mechanism, Q-ARCH-1401 decided the form | a small collection with one large file of zeros is still refused; one file may inflate far, where today the same total needs several entries |
  | (b) A higher number per entry, 1,000:1 | every bound keeps its form | theforeman.foreman needs 769:1, so the margin is a third; 1,000:1 is near what deflate can reach and bounds little; the many-small-files archive stays open; a format would raise a default, which `Tighten` and R-ARCH-028 forbid |
  | (c) The ratio of an entry only above an absolute size, for example 4 MiB | a one-line rule | 400 files of 4 MiB zeros in 1.6 MB pass and cost 1.68 GB [pre-assessment's run]; the floor is a number drawn from one collection; in `tar.go` it loosens every format |
  | (d) The whole-stream ratio in `Stream` for every format | one rule for everything that is streamed and not kept | the form is not looser everywhere: an archive of several small, very compressible files that passes today would be refused, and no real package of pub, Terraform or RubyGems was measured; needs their areas |
  | (e) No ratio for the pass, the 2 GiB and the deadline alone, as the client | nothing a client installs is refused | 1 MB sent costs 1 GiB and about 2.7 s of a core; Q-ARCH-1401 declined it |

  *What bounds `meta/runtime.yml`*

  | Option | For | Against |
  |---|---|---|
  | (a) Kept up to 1 MiB, read up to 40,000 indicators and 20,000 nodes, digested and ignored with a warning past any of them (**chosen**) | the largest real file is 229,667 bytes, 7,204 nodes and 4,177 indicators (community.general 8.6.11) [run]; an optional file from which one string of at most 256 characters is taken can no longer block a collection; the scan bounds the tree before it is built: 14 to 16 MB allocated for a hostile 1 MiB, against 132 MB without it and 8 MB for today's 64 KiB [run]; community.aws, community.azure and fortinet.fortimanager get their `requires_ansible` back | the tree of a hostile file costs about twice today's |
  | (b) Higher numbers, and a larger file still refuses the archive (256 KiB, 10,000 nodes) | the smallest diff | community.general 8.6.11 is at 230 KB of 256 KB; the next larger file refuses a whole collection again for a field nobody needs to install it |
  | (c) No tree: scan the text for the top-level key | no memory to bound | a second YAML reader of Quader's own, which Q-ANS-30 chose not to have |
  | (d) Leave it | nothing to build | refuses community.general 5, 6, 7, 8 and 14 and community.network |

  *How a crossed bound of a remote's archive is named*

  | Option | For | Against |
  |---|---|---|
  | (a) The existing code `upstream_item_too_large`, class `bound`, the sentence beginning with Quader's refusal (**chosen**) | R-UI-299: a refusal of Quader's is never called the upstream's; Hex does it so (`unreadTarball`); no new code, no new words on a screen | the reader's refusal carries no number, so the Downloads tab shows the sentence and no limit and value |
  | (b) Leave `upstream_failed` | nothing to build | after a `200` the queue classes it `upstream_invalid`, side upstream: the administrator is sent to the Galaxy for a bound of Quader's |
  | (c) A key of its own per bound with limit and value (`errs.WithBound`) | the tab shows the numbers | the shared tar reader would have to hand out numbers for every format: a package of its own |

  **Chosen:** (a), (a) and (a).

  **Why:** Features come first (rules.md, hard rule 10), and a rule that refuses the most used collection of the ecosystem needs
  a reason that the measurement does not give: the client installs these archives, and nothing in them is a bomb. The ratio
  protects processor time only, since `Stream` keeps nothing; what counts for that is the total inflated per byte sent, and the
  whole-stream form bounds exactly that. It is not looser in the worst case (today 5.9 MB inflate to 355 MiB without a refusal
  when the zeros are spread over 25 entries) and it closes what the per-entry allowance leaves open. It is the form Q-ARCH-1401
  already chose for "a pass that digests every entry"; Ansible's pass was built before `PassBounds` existed and never got it.
  R-ARCH-028 is not changed: the format raises no default. For `meta/runtime.yml`, Q-ANS-30 already turns every other fault of
  the file into an empty field and a warning; its size was the one fault that cost the collection, and Q-ANS-30 asks to revisit
  when a real collection is refused. The bound protects the memory of a YAML tree, so it belongs in front of the tree
  (Q-ANS-174's scan), not on the archive. Both parts must land together: with the runtime bound alone every refused archive
  stays refused (the four the decider ran; 19 of 215 reads by the pre-assessment). Option (d) is not taken here because the
  owner's rule that a decision at one format holds for every format (2026-11-19) cannot be met blind: the other formats' real
  packages have to be measured first, as a package of its own.

  **Checked in the code by the decider** (main 798e441779; the built commit 2987f2888a read with `git show`):
  - `MaxRuntimeBytes = 64 << 10` and `tr.ReadEntry(MaxRuntimeBytes)` in `ReadArchive`
    (`internal/formats/ansible/collection/archive.go:35`, `:212`): a larger file is `ReasonBound` and refuses the archive.
    `MaxRuntimeNodes = 1000` (`runtime.go:11`) is counted after `yaml.Unmarshal` has built the tree and only empties the field.
  - `Stream` (`internal/formats/untrusted/tar.go:359`) holds `curRead > Ratio*(consumed since the entry began) + 128 KiB`
    unless the reader was made with `PassBounds`, then `inflated > Ratio*consumed + 128 KiB` for the stream. `overRead` (`Read`,
    `ReadEntry`) and `finish` keep the ratio of an entry in both cases. `PassBounds(0, 0)` changes the ratio's form and no
    bound ("A bound that is not positive leaves the Limits' own"). Conan, CRAN and Hex set `PassBounds` today.
  - The three passes without it: `archive.go:167`, `internal/formats/ansible/remote_fill.go:248` (`checkRoleArchive`),
    `internal/signatures/scheme/openpgp/ansible.go:154` (`readCollection`). `collection.ReadFile` passes over members without
    `Stream` and reads a README below the allowance, so it needs no change.
  - `InspectFill` (`remote_fill.go:62`) and `checkRoleArchive` raise every refusal as `upstream_failed`; `codeRows` of
    `internal/proxy/failure.go:435` marks that code unspecific, and `fromAnswer` (`:347`) classes it `upstream_invalid` after a
    success. `upstream_item_too_large` has the class `bound` (`:486`). Read, not seen on the Downloads tab.
  - The bounds are not from earlier fixes: the reader's ratio is from aaf077ef12 (2026-10-30), the 64 KiB and 1,000 nodes from
    42f02e6bd2 (2026-11-10); `PassBounds` came with 301c93ea72 (2026-12-20). Q-ANS-30 and R-ANS-031 state the numbers,
    R-ARCH-028 the ratio.
  - By run, the real archives from galaxy.ansible.com against main's `ReadArchive` (a build overlay, nothing written to the
    checkout; the archives deleted afterwards): community.general 14.1.0 (`runtime.yml` 84,208 bytes), 8.6.11 (229,667 bytes)
    and community.network 5.1.0 (193,115 bytes) are refused for the file's size; theforeman.foreman 6.0.0 for
    `tests/test_playbooks/data/large_file_repo.iso`; community.aws 12.1.0 is accepted without its `requires_ansible` (1,144
    nodes). `ansible-galaxy` (core 2.15.8) installs theforeman.foreman 6.0.0 and community.general 14.1.0 from the same files.
  - By run, a prototype of points 1 and 2 as an overlay: with the runtime bound alone all four stay refused, the three others
    now for an entry's ratio (`iso_extract/files/test.iso`, `exos_fixtures/show_vlan`); with `PassBounds(0, 0)` all five are
    accepted with their `requires_ansible`. As a whole the five need at most about 18:1, measured at the ends of their
    entries. The unit tests of `ansible`, `ansible/collection` and `ansible/docgen` pass under the prototype.
  - By run, crafted archives: 9,000 files of 128 KiB zeros (2.9 MB) are inflated to their end today, 1.7 s, and refused at the
    second entry with the whole-stream ratio; one file of 512 MiB zeros is refused at once by both; 5 MiB of random bytes then
    512 MiB of zeros are refused today and inflated in 0.7 s by the new form; 25 entries of 200 KiB random bytes and 14 MiB of
    zeros (5.9 MB, 355 MiB inflated) pass the ratio in both forms in 0.27 s.
  - By run, the YAML tree: 64 KiB of a dense list 8.1 MB allocated; 1 MiB of it 132 MB; 1 MiB held to 40,000 indicators 14 to
    16 MB allocated and 8 MB live.
  - Where the pre-assessment was wrong or is changed: (1) its one cost of the whole-stream form, "a bomb behind real content
    inflates up to 100 times what came before it", is no new cost: today's form admits the same total once the zeros are spread
    over entries. (2) It keeps `meta/runtime.yml` without saying how; read with `ReadEntry` it would keep the ratio of an entry
    and could still refuse an archive, so the file is streamed and kept beside its digest. (3) The existing case "an oversized
    file is a bound crossed" passes under the prototype by accident, because its filler compresses and the stream's ratio
    refuses it: it has to be rebuilt with bytes that do not compress. (4) Its ratios of `test.iso` (133:1 to 144:1) are the
    largest value while the entry is read; at the entry's end the decider measured 122:1 for 14.1.0 and 65:1 for 8.6.11. The
    reader checks while it reads, and 8.6.11 is refused by run, so the statement stands. (5) It names no collision with the
    branch `landing-sr`, which changes `internal/proxy/failure.go` and `internal/errs/bounds.go`. (6) Option (d) is not only
    larger: it is not uniformly looser, see its row.
  - Not checked by the decider: the counts of the sample (200 collections, the 15 majors; its raw rows were read and agree with
    the five archives measured again); the signature check and `checkRoleArchive` with the option (by the code only); any real
    role archive; the Downloads tab; collections below rank 200 and private ones.
- **Where:**
  - `internal/formats/ansible/collection/archive.go`: `MaxRuntimeBytes`, the `RuntimeName` case of `ReadArchive`, the options
    of `NewTarGz`, the comments of `DefaultLimits` and of the package.
  - `internal/formats/ansible/collection/runtime.go`: `MaxRuntimeNodes`, the scan before `yaml.Unmarshal`, the warnings. The
    package is a leaf: its comment and `internal/archtest` (`layers.go`, `imports.go`) get the import of `yamlscan`.
  - `internal/formats/ansible/remote_fill.go`: `checkRoleArchive` (the option), the error of a crossed bound there and in
    `InspectFill`.
  - `internal/signatures/scheme/openpgp/ansible.go`: `readCollection` (the option).
  - No change in `internal/formats/untrusted`.
- **Tests:** unit only, archives built in the test from a few KB to a few hundred KB of compressed bytes, milliseconds each,
  well under a second for all; they run in `make test` and add to no integration or client leg.
  - `collection`: a member far past 100:1 behind ordinary content is accepted (64 KiB of random bytes, then 1 MiB of zeros);
    many small members of zeros are refused as a bound; the existing 16 MiB of zeros stay refused; a `meta/runtime.yml` above
    the old 64 KiB and 1,000 nodes gives its `requires_ansible`; one above 1 MiB of bytes that do not compress, one above the
    indicators and one above the nodes are each ignored with their warning, the archive is accepted and the file's digest is
    still compared with `FILES.json` (a wrong digest refuses). The case "an oversized file is a bound crossed" becomes these.
    `TapBytes` keeps its equation.
  - `openpgp`: one row, a collection with such a member verifies.
  - `ansible` (`remote_fill_test.go`): a crossed bound of a collection archive and of a role archive carries
    `upstream_item_too_large` and `proxy.Describe` classes it `bound`; a role archive with such a member is accepted; an
    inconsistent archive keeps `upstream_failed`.
  - No new integration case and no client case. A format added later costs nothing: the option is set by a format's own
    reader, and a format that needs it adds one row to its own reader's table.
- **What the builder proves with the real tool:** on a development instance, with `ansible-galaxy` of a current ansible-core:
  (1) `ansible-galaxy collection install` of community.general (newest, and 8.6.11), theforeman.foreman and community.network
  through a Galaxy remote: installed, the version's page shows Requires Ansible, the import or fill carries no warning.
  (2) `ansible-galaxy collection publish` of the community.general archive into a local repository, then `install` and
  `collection verify` from it. (3) A detached signature over that version's `MANIFEST.json`, posted, and `collection install
  --keyring`: the signature check reads the archive. (4) `ansible-galaxy role install` of the five most used roles through the
  remote, as before. (5) Once, not a test: the new reader over the newest version of the 200 most downloaded collections and
  the 20 most downloaded roles; expected refused is only the archive whose `FILES.json` lists a file it does not hold; the
  largest whole-stream ratio and the largest `meta/runtime.yml` go into the decision block. A real archive refused by the new
  form is reported before the landing, not landed.
- **Gate:** `ansiblelocal`, `ansibleremote`, `ansiblevirtual`, `signatures`, `conventions`
- **Docs:**
  - Spec: `formats/ansible.md` R-ANS-010 (the structure bullet: the ratio is the archive's; the `meta/runtime.yml` bullet),
    R-ANS-020 (the role archive), R-ANS-031 (the row of the three documents, a row for the ratio, the sentence on an
    upstream's crossed bound), Q-ANS-30 (a note that its revisit has come, pointing at the new block), a Q- block with the
    three tables and the measured numbers, H-851 widened to the archive that compresses by more than 100:1 as a whole.
    `architecture.md` R-ARCH-028 (Ansible beside Conan in the sentence on `PassBounds`) and a note at Q-ARCH-1401 that the
    form also serves a gzip archive whose single files compress far better than the whole. `signatures.md` R-SIG-031 where it
    names the reader's bounds.
  - Security: `docs/security/ansible.md` (the paragraph on the reader: "the compression ratio of every entry", "more than
    1,000 nodes"); `docs/security/ansible-remote.md` if it names the refusal of a filled archive.
  - Developer: `docs/developer/ansible.md` (the reader's paragraph), `formats.md` (the readers' table, if it lists the ratio
    per reader), `test-cost.md` (the new rows).
  - Manual: `formats/ansible-collections.md`, one sentence where the remote is described: an archive Quader refuses for a
    bound of its own is shown as Quader's in the downloads, with the bound. No new error code, so `reference/error-codes.md`
    changes only if the catalogue's sentence does.
- **Depends on / collides with:** after 2987f2888a (SRF-ARCHIVE-1, built, not on `main`), which rewrites `archive.go` and adds
  `ReservedNames` to the same `NewTarGz` line: this package is built on top of it. After the branch `landing-sr` (SRF-PROXY-1
  changes `describe` of `internal/proxy/failure.go` and `internal/errs/bounds.go`) if the builder touches either; with option
  (a) of the third table it touches neither. No hunk shared with 7db69e12ed (SRF-CONDA-2) or 499da55675 (SRF-RPMBASE-1).
  SRF-REALPKG-1 changes `tar.go`, which this package leaves alone. SRF-ANSMEM-1 (the generator's memory) and SRF-ANSROLES-1
  (the readers of role documents, bound keys for two refusals) are in the same format and in other files; SRF-ANSROLES-1
  should word its refusals as point 3 does. Follow-up, not part of this package: the streaming passes of pub, Terraform,
  RubyGems and the ClamAV database hold the ratio of an entry; their most used packages are measured, and the rule becomes
  the reader's for every format if the measurement allows it.
- **What a user or administrator notices:** community.general in every major, theforeman.foreman and community.network
  install through a Galaxy remote and can be published to a local repository; community.aws, community.azure and
  fortinet.fortimanager show their Requires Ansible. A collection whose `meta/runtime.yml` is beyond the new bounds is stored,
  with a warning and without that one field. An archive of the upstream that crosses a bound of Quader's is shown in the
  downloads as refused by Quader, not as an error of the upstream, and is not tried again. Nothing to set.
- **For the owner:** none. One line for the release notes: community.general, the most used collection, could not be served or
  published in any major and now can.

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
