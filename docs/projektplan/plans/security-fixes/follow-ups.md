# Security fixes · Follow-ups with a decision of their own

One part of [the plan of the security review's fixes](../security-fixes-plan.md#follow-ups-the-builders-reported): finds the
builders reported whose option is a decision about security. On 2026-12-24 one agent read and ran each find, a second checked
the facts again and decided. The order across the queue and what is in work stand in the plan; where this page and the plan
differ, the plan holds. A frame leaves this page when its package lands; what it decided stands then in the specification:
SRF-ANSBOUNDS-1 in Q-ANS-176 to Q-ANS-178 of [ansible.md](../../../spec/formats/ansible.md); SRF-TARLINK-1 in Q-ARCH-1597 of
[architecture.md](../../../spec/architecture.md) and Q-PUB-59 of [pub.md](../../../spec/formats/pub.md); SRF-CONDAZSTD-1 in
Q-ARCH-1598, and Q-CONDA-81 and Q-CONDA-82 of [conda.md](../../../spec/formats/conda.md); SRF-CONDARELATIONS-1 in Q-CONDA-83 and
Q-CONDA-84 there; SRF-PUBVERSION-1, whose frame never stood here, in Q-PUB-60 of [pub.md](../../../spec/formats/pub.md);
SRF-TARGLOBAL-1 in Q-ARCH-1599 of [architecture.md](../../../spec/architecture.md) and in Q-ANS-179 of
[ansible.md](../../../spec/formats/ansible.md); SRF-TARLOCAL-1, whose frame never stood here, in Q-ARCH-1600 and Q-GEMS-62;
SRF-REFETCH-1 in Q-REPO-744 and Q-REPO-745 of [repositories-and-proxy.md](../../../spec/repositories-and-proxy.md); SRF-NPMDOT-1
in Q-NPM-141 of [npm.md](../../../spec/formats/npm.md) and SRF-NPMREMOTELINK-1 in Q-NPM-142 there; SRF-REALPKG-1 in Q-ARCH-1601
and in Q-HELM-46 of [helm.md](../../../spec/formats/helm.md); SRF-PUBLOCALVERSION-1 in Q-PUB-61; SRF-RPMZCKSAME-1 in Q-RPM-216
of [rpm.md](../../../spec/formats/rpm.md); SRF-CONDAINFO-1 in Q-CONDA-86 and SRF-CONDADETECT-1 in Q-CONDA-87 of
[conda.md](../../../spec/formats/conda.md); SRF-TFSYMLINK-1 in Q-TF-121 and Q-TF-122 of
[terraform.md](../../../spec/formats/terraform.md); SRF-RPMPRIMARYDB-1 in Q-RPM-217 of [rpm.md](../../../spec/formats/rpm.md);
SRF-GEMPLATFORM-1 in Q-GEMS-63 and Q-GEMS-64, and SRF-GEMREFUSED-1 in Q-GEMS-65 to Q-GEMS-67 of
[rubygems.md](../../../spec/formats/rubygems.md); SRF-BASTIONCORE-1 in Q-BAS-599 of [bastion.md](../../../spec/bastion.md), and
there SRF-BASTIONCOUNT-1, whose frame never stood here, in Q-BAS-600 and Q-BAS-601, SRF-LONGPATH-2 in Q-BAS-602, and
SRF-BASTIONREPEAT-1 in Q-BAS-603 to Q-BAS-605; SRF-CLAIMLEN-1 in Q-REPO-746 of
[repositories-and-proxy.md](../../../spec/repositories-and-proxy.md) and Q-MVN-64 of [maven.md](../../../spec/formats/maven.md);
SRF-BADGEPATH-1, whose frame never stood here either, in Q-API-650 and Q-API-651 of
[api-and-ui.md](../../../spec/api-and-ui.md); SRF-PUBWALK-1 in Q-PUB-62 and Q-PUB-63 and SRF-PUBRATIO-1 in Q-PUB-64 of
[pub.md](../../../spec/formats/pub.md); SRF-AGENTEVENT-1 in Q-AGENT-75 to Q-AGENT-77 of [agent.md](../../../spec/agent.md);
SRF-GEMSHA1-1 in Q-GEMS-68 of [rubygems.md](../../../spec/formats/rubygems.md) and Q-SIG-542 of
[signatures.md](../../../spec/signatures.md).

The commits the frames name (`8b107a9332` SRF-TARLINK-1, `a8e674d2e6` SRL-BASTIONBODY-1, `1909eef0bf` SRF-TFSYMLINK-1,
`a6f5e595a8` SRF-GEMREFUSED-1, `a27d7b8004` SRF-PUBWALK-1) are the builders' own; these packages landed the same day, as did
what the frames call the branch `landing-sr`, so "built, not on `main`" is out of date and every package below starts from
`main`. SRF-LONGPATH-1's frame was read at `177a303060`, landed too. "The decider" is the agent that decided, "the
pre-assessment" the one that read first.

### SRF-RATIO-1: Packages with one file that compresses very well, flutter_pdfview among them, are no longer refused, and 24 old npm versions can be published

- **State:** two packages. Part 1, SRF-PUBRATIO-1, landed on 2026-12-24 with SRF-PUBWALK-1 (Q-PUB-62 to Q-PUB-64). Its builder
  recounted the pre-assessment's records: 80 of 1,397 real archives were refused before, none is now, and fetched nine real
  archives again: 5 were read before, 9 are now. Part 2 is the row SRF-RATIO-2 of the plan and can start. What the points below
  say of part 1 is built.
- **Findings:** none of the report; reported by the builder of SRF-ANSBOUNDS-1 from reading (its frame left "the streaming
  passes of pub, Terraform, RubyGems and the ClamAV database" for a measurement), and by runs of the builders of SRF-REALPKG-1
  and SRF-PUBWALK-1 and of SRF-NPMOLD-1's decider. The find falls apart by format:
  - **pub: it holds and is wider than reported.** The reader refuses 80 of 1,397 real archives [pre-assessment's run]: 62
    versions of `flutter_pdfview` (every release from 1.0.0+10 of December 2019 up to 2.0.0-beta.5 of 2026-12-10; 2.0.0 never
    was refused, as the builder of part 1 corrected), 17 of `flutter_soloud` (1.0.0 to 2.0.2) and `flutter_taglib` 1.3.1, each
    for one PDF or WAV file of its example or test folder. As archives they compress by 1.4:1 to 5.9:1. The two packages count
    494,577 and 252,522 downloads in 30 days (the public registry's score, read on 2026-12-24). SRF-PUBWALK-1 turns each refusal
    into a `502` of a remote.
  - **npm: the 28 refused versions hold, the named cause does not.** npm's reader holds the ratio over the whole tarball
    already (Q-NPM-54); what refuses them is its allowance of 8 MiB.
  - **Terraform and the ClamAV database: the per-file form is there and refuses no real package** (0 of 998 module archives, 0
    of 3 databases [pre-assessment's run]). What it leaves open is the other side: a small archive of many small files of zeros
    inflates to the format's whole bound.
  - **RubyGems: it does not hold.** A `.gem` is read as a plain tar, so no ratio can be crossed.
- **Size:** two parts. Part 1 (pub) is S: one option on one call, three unit rows, the pages. Part 2 (the shared reader, npm) is
  M: 4 lines in and 8 out in `tar.go` and one constant (the decider's prototype), four call sites that lose an option, tests in
  five packages, the pages of five formats and `architecture.md`. No migration, no setting, no screen.
- **What is built:**
  1. **The rule, for every tar reader.** What a reader streams and does not keep is held to the archive's ratio: the bytes
     inflated so far against 100 times the compressed bytes consumed so far, beyond 128 KiB. What it reads into memory keeps the
     ratio of an entry. The number stays 100:1. This is Q-ARCH-1401's form, which Conan, CRAN, Hex and, since Q-ANS-176, Ansible
     have; this package makes it the reader's own instead of an option a format has to remember.

     | Reader | Ratio after this package | What a pass keeps in memory | Entries | Inflated | Time |
     |---|---|---|---|---|---|
     | pub, `archive.Read` (publish, deploy, upload, a remote's fill) | the archive's; an entry's for `pubspec.yaml` and for the first 512 KiB of README, CHANGELOG and license | 256 KiB and three texts of 512 KiB | 10,000 | 256 MiB, and 100 MiB as sent | 30 s |
     | Terraform module, tar.gz (upload, a remote's rewrite and inspection, the reindex) | the archive's | the READMEs and `.tf` files within the caps of R-TF-022 | 10,000 | 1 GiB | 30 s |
     | Terraform module and provider, zip | an entry's declared ratio, unchanged: a zip compresses each entry by itself | unchanged | 10,000; 64 for a provider | 1 GiB; 2 GiB for a provider | 30 s |
     | ClamAV database (`cvd.ReadMembers`) | the archive's; a crossed bound costs the member list, never the database | the index, at most 1 MiB | 1,000 | 2 GiB | 5 min |
     | RubyGems `.gem` | none can hold: the tar is not compressed, `data.tar.gz` is digested as stored and never inflated | `metadata.gz` 1 MiB as stored and 4 MiB inflated, `checksums.yaml.gz` 64 KiB | 16 | not inflated | 30 s |
     | npm tarball (`tarball.Validate`) | the archive's already (Q-NPM-54), its allowance 64 MiB in place of 8 MiB; an entry's for `package.json` | `package.json`, 64 KiB of README, the names | 100,000 | 2 GiB | the request's |

  2. **Part 1, pub alone, a package of its own that lands with SRF-PUBWALK-1.** `untrusted.PassBounds(0, 0)` on the one
     `NewTarGz` call of `archive.Read`. It changes the form of the ratio and no bound. Publish, deploy, upload and a remote's
     fill change together, since all read through that call. A refusal reads "the archive compresses by more than 100:1 at
     entry …", the sentence Ansible and Conan answer.
  3. **Part 2, the reader's rule.** `TarReader.Stream` holds the archive's ratio in every reader; the field `pass` and the
     branch for an entry's ratio in `Stream` go. `PassBounds` keeps what its name says, the bounds of entries and of inflated
     bytes; the four calls `PassBounds(0, 0)` (pub's of part 1, Ansible's three) are removed, since they then do nothing.
     Terraform's three tar passes and the ClamAV database get the form without a line of their own, and together, so a reindex
     cannot refuse what the upload took. `Read`, `ReadEntry` and the zeros after an archive's end keep the ratio of an entry.
     RubyGems changes in nothing: on a plain tar the inflated bytes are the consumed bytes.
  4. **Part 2, npm.** `totalRatioSlack` of `npm/tarball` goes from 8 MiB to 64 MiB. 24 of the 28 refused versions are then
     read: 16 of `jsdom`, 7 of `fast-csv` and `forever` 0.9.0. The four of `mongodb` (0.9.1 to 0.9.4: 1.9 MB that inflate to
     1.5 GB, a database's data files) stay refused. This answers the first question of SRF-NPMOLD-1.
  5. **What stays refused, and is said so** on each format's page:
     - an archive that as a whole compresses by more than 100:1 beyond the first 128 KiB at some point of the read. The read
       order counts: a large file of zeros among the first entries of a small archive is refused, the same file behind enough
       other content is not. The nearest real archive is `flutter_pdfview` 1.0.0+11, which reaches 67.6:1 while its PDF is read
       [run]; the same PDF at about twice its size would be refused;
     - a README, CHANGELOG, license or `pubspec.yaml` of a pub package that by itself compresses by more than 100:1 beyond
       128 KiB (kept in memory, so an entry's ratio; none of 1,397 real archives);
     - a Terraform module packed as zip with one such file, which the same module packed as tar.gz no longer is;
     - the four `mongodb` versions at an npm publish; an npm remote serves them, since it inspects no tarball at its fill.
  6. **Not built here**, each a find of its own (SRF-RATIOSLACK-1, SRF-RATIOPASSED-1 and SRF-TFPROVIDERZIP-1): the allowance of
     128 KiB of the archive's ratio, which was sized for an entry; entries a walk passes over without streaming them, which no
     ratio holds; the bound of 64 entries of a provider's zip, which refuses a real provider.
- **Decisions** (the development agent's: a Q- block on `formats/pub.md`; a Q- block on `architecture.md` that narrows
  Q-ARCH-1401's last sentence, with notes at Q-ANS-176 and on `formats/terraform.md`; a Q- block on `formats/npm.md` that takes
  up Q-NPM-54's "revisit when a legitimate package is refused"):

  *How the ratio is held for a pub archive (part 1)*

  | Option | For | Against |
  |---|---|---|
  | (a) 100:1 over the whole archive read so far, by `PassBounds(0, 0)` on pub's one call (**chosen**) | reads all 1,397 real archives, where 80 are refused [pre-assessment's run; nine archives read again by the decider, the five refused ones among them]; one line, no change of the shared reader, so SRF-PUBWALK-1 does not wait; the form Q-ARCH-1401 decided and Q-ANS-176 took; stops the small archive of many small files of zeros, which passes today and inflates to the bound of 256 MiB [run]; the worst case stays 100 times the bytes sent, up to 256 MiB | the read order counts: the nearest real archive is at 67.6:1 of 100 [run]; three small files of one repeated pattern, 192 KiB in all, are refused, where each passed by itself [run] |
  | (b) 100:1 against the archive's whole length, which every caller knows since the archive is spooled | the order no longer counts; the nearest real archive would be at 15.4:1 [pre-assessment's run]; the same worst case | needs a change of the shared reader and of `Read`'s signature with three callers; a second form beside the one Ansible, Conan, CRAN and Hex have; Terraform's rewrite streams an answer of unknown length and could not take it; no real archive needs it today |
  | (c) No ratio for pub's pass, the 256 MiB and 100 MiB alone | refuses nothing the public registry accepts; for pub the ratio guards little: 250 MiB of zeros inflate in about 0.1 s [run] | a format may only tighten a default (R-ARCH-028); Q-ARCH-1401 and Q-ANS-176 declined it; a new option of the shared reader for one format |
  | (d) A higher number per file | every bound keeps its form | `corrupted.pdf` of `flutter_pdfview` compresses by 297:1 [run], so the number would have to be near what deflate can reach at all; the archive of many small files of zeros stays open; a format may not raise a default |
  | (e) Leave it, with the gap stated (H-5026 of SRF-PUBWALK-1) | nothing to build | with SRF-PUBWALK-1 a remote answers `502` for every release of `flutter_pdfview` from December 2019 up to 2.0.0-beta.5 of 2026-12-10 |

  *Where the rule lives for the other passes that stream (part 2)*

  | Option | For | Against |
  |---|---|---|
  | (a) In the reader: `Stream` holds the archive's ratio for every format; `PassBounds` sets bounds only (**chosen**) | the form follows what is done with the bytes, kept or not, which is what Q-ARCH-1401 meant; Ansible, pub and Terraform were built without the option, and Ansible and pub refused real packages until someone measured; the next format cannot forget it; Terraform's three passes change in one place, and no file of SRF-TFSYMLINK-1 is touched; refuses no real package: 0 of 998 Terraform modules before and after, the three ClamAV databases, 200 gems [pre-assessment's run, whose switch was this very rule]; the unit tests of `terraform`, `clamav`, `rubygems/gemfile`, `pub`, `hex` and the format kit pass under it [run]; closes the small archive of small files of zeros for Terraform and ClamAV, which inflates to the format's whole bound and costs a remote's rewrite seconds [run] | changes the shared reader; Terraform's margin for real modules falls from about 7 to 3.7 (27.2:1, `terraform-aws-modules/security-group` 6.0.0) [run], since many alike small files compress well together; two tests of `untrusted` pin the old form; four calls of `PassBounds(0, 0)` go, so the areas of Ansible and pub join the gate |
  | (b) The option on Terraform's three passes; ClamAV and RubyGems unchanged (the pre-assessment's) | no change of the shared reader | the three have to be kept alike by hand; collides with the rewrite SRF-TFSYMLINK-1 built (`module_repack.go`, `archive.go`, `moduledoc.go`); the last reader with the entry's form, ClamAV's, stays for no reason; the next format starts without the option again |
  | (c) The option on every reader the find names, RubyGems included | one sweep | the line on RubyGems would do nothing and suggest a protection that is not there |
  | (d) Leave Terraform and ClamAV: no real package is refused | nothing to build | the owner's rule that a decision at one format holds for every format (2026-11-19), which Q-ANS-176 put off only until the measurement existed; the entry's form admits 128 KiB of free inflation for each of up to 10,000 entries |

  *npm's allowance (part 2)*

  | Option | For | Against |
  |---|---|---|
  | (a) 64 MiB (**chosen**) | 24 of 28 read; the largest allowance a real version needs is 30.5 MiB (`fast-csv` 0.2.3) [run], so the margin is two; costs nothing that counts: a publish may inflate 2 GiB anyway (20 MB sent), 64 MiB are 3 % of it and about 50 ms [pre-assessment's run] | the test's archive of zeros grows from 64 to 80 MiB |
  | (b) 32 MiB (the pre-assessment's) | 24 of 28 read; the test's archive stays | `fast-csv` passes with 1.5 MiB to spare, 5 %: a default fitted to one package refuses the next |
  | (c) The ratio against the tarball's whole length, 8 MiB | no new number | reads 17 of 28 [pre-assessment's run]: `fast-csv` stays refused |
  | (d) A higher ratio, or a configuration key | reads `mongodb` too at 1,000:1 | Q-NPM-54 declined both: a deflate stream cannot pass about 1,032:1, and a key lets an installation weaken a bound |
  | (e) Leave it | nothing to build | 24 versions the registry serves cannot be published, and after SRL-COPYMARK-1 not promoted |

  *Whether pub's part is a package of its own*

  | Option | For | Against |
  |---|---|---|
  | (a) Yes: part 1 is built on SRF-PUBWALK-1's commit and lands with it in one chain (**chosen**) | one line and its pages; SRF-PUBWALK-1's pages already hold the sentences to correct (Q-PUB-62's count, H-5026, the row of R-PUB-016, the manual's row), so one builder corrects them and nothing is rebased twice | the line is removed again by part 2 |
  | (b) Part 1 first on `main`, SRF-PUBWALK-1 rebased onto it | no commit ever answers `502` for these archives | SRF-PUBWALK-1's builder has to change five places and resolve the hunk of `archive.Read` |
  | (c) The whole package before SRF-PUBWALK-1 | one landing | SRF-PUBWALK-1 waits for a change of the shared reader and for the gate of six formats |

  **Chosen:** (a), (a), (a) and (a).

  **Why:** Features come first (rules.md, hard rule 10), and a rule that refuses seven years of releases of a package with half
  a million downloads a month needs a reason. The measurement gives none: nothing in these archives is a bomb, and the public
  registry serves each. In a gzip tar the unit of compression is the stream, not the file. A file's "own" compressed bytes are
  an artifact of where the inflater stood, while the total inflated per byte sent is what a pass that keeps nothing costs, and
  the archive's ratio bounds exactly that. Its worst case is not larger than today's: the entry's form adds 128 KiB of free
  inflation for every entry, the archive's form once. For pub this is a form already decided and one line, so it goes first and
  SRF-PUBWALK-1 never lands without it.

  For the other formats the measurement that Q-ANS-176 waited for now exists, and it allows the rule everywhere: no real
  Terraform module, ClamAV database or gem is refused under either form. Then the question is only where the rule lives. An
  option that a format's author has to know was left out three times, and twice real packages paid for it. `Stream` is by
  its contract the pass that keeps nothing, so the form belongs to the method. That also takes Terraform's three passes out of
  each other's way and out of the files SRF-TFSYMLINK-1 rewrote. The price is a smaller margin for one shape, many alike small
  files, which is Terraform's own shape: 3.7 where it was about 7. That is enough, and it is stated.

  npm has the archive's form already. Q-NPM-54 says what to do when a legitimate package is refused: a measured default, not a
  removal. The measure is 30.5 MiB for the largest real version; 32 MiB would sit 5 % above it, and the cost of the allowance is
  not what limits it, since any publish may inflate 2 GiB for 20 MB sent. So the number is the next power of two with a real
  margin. The `mongodb` versions are what the cap is for and stay refused.

  It is the development agent's decision throughout: it applies Q-ARCH-1401 and Q-ANS-176, takes up Q-NPM-54's own revisit
  clause, changes no screen and no setting, and no decision of the owner.

  **Checked in the code by the decider** (`main` at `fc16546f1d`; SRF-PUBWALK-1 read at `a27d7b8004`, SRF-TFSYMLINK-1 at
  `1909eef0bf`; runs in a scratch copy of `fc16546f1d`, nothing written to a checkout):
  - Read, the shared reader (`internal/formats/untrusted/tar.go`): `Stream` holds `curRead > Ratio*(consumed since the entry
    began) + 128 KiB` unless the reader was made with `PassBounds`, then `inflated > Ratio*consumed + 128 KiB`; the field
    `pass` is read nowhere else. `Read`, `ReadEntry` (`overRead`) and `finish` hold the entry's form in both cases.
    `PassBounds(0, 0)` changes no bound. What `Next` passes over is counted by the inflated cap alone.
  - Read, every caller of `Stream` outside `untrusted`: Terraform (`archive.go`, `module_repack.go`, `moduledoc.go`), pub,
    ClamAV (`cvd/members.go`) and RubyGems (`gemfile.go`) without `PassBounds`; Ansible (three), Conan, CRAN and Hex with it.
    So after part 1 the reader's rule changes Terraform and ClamAV and nothing else. On a plain tar (`Uncompressed`: a `.gem`,
    a `.cld`, Hex's outer tar) the inflated count is the consumed count, so neither form can refuse.
  - Read, pub: one `NewTarGz` call in `archive.Read`; callers `read` of `publish.go`, `InspectFill` of `fill.go`, `Inspect` of
    `format.go`, each on a spooled archive. `keep` reads the three texts through `Read` (entry's ratio) and streams their rest
    and every other file. `pubspec.yaml` goes through `ReadEntry`.
  - Read, npm (`npm/tarball/tarball.go`): `inflatedReader` refuses at `inflated > MaxTotalRatio*consumed + totalRatioSlack`
    (100, 8 MiB); the entry's ratio holds `package.json` alone. Callers: the publish, the reindex, the description of a
    remote's cached version.
  - Read, RubyGems: both readers pass `Uncompressed()`; `data.tar.gz` goes through `Stream` into the digests as stored;
    `gunzip` bounds `metadata.gz` at 4 MiB and `checksums.yaml.gz` at 64 KiB.
  - By run, nine real pub archives fetched once from the public registry: `flutter_pdfview`
    1.0.0+11 and 1.3.2, `flutter_soloud` 1.0.0 and `flutter_taglib` 1.3.1 are refused as built, each for one file, and read
    with the archive's ratio; `flutter_pdfview` 2.8.0, `html` 0.15.8, `http` 1.2.2, `ludo_engine` 0.4.0 and
    `path_provider_android` 2.3.2 are read both ways. Sizes and verdicts equal the pre-assessment's rows of the same files.
  - By run, the running ratio at every check of the reader, not only at an entry's end: `flutter_pdfview` 1.0.0+11 reaches
    67.6:1 while `example/assets/corrupted.pdf` is read (976,291 bytes, 297:1 by itself, 13.6 KB consumed before it) and is
    then 603 KiB below the bound. The pre-assessment's 53.6:1 is measured at the ends of entries and too low.
  - By run, crafted pub archives: a small archive of many small files of zeros that inflates to 250 MiB is read as built in
    120 ms and refused at once with the archive's ratio; one file of 250 MiB of zeros behind a hundredth of its size in noise
    is refused as built and read in 87 ms with it; 20 KB of noise and then 1 MiB of zeros are read with it, the same file in
    front is refused; a `README.md` of 400 KiB of zeros is refused in both forms with the entry's sentence; three files of
    64 KiB of a 16-byte pattern are read as built and refused with it.
  - By run, Terraform, crafted: a small archive of many small files of zeros that inflates to 1,000 MiB passes the upload's
    pass in 0.39 s and the remote's rewrite in 2.2 s as built and is refused at the second file with the archive's ratio; one
    file of 1,000 MiB of zeros behind a hundredth of its size in noise is refused as built and rewritten in 1.8 s with it.
    The reindex (`moduledoc.FromTarGz`) reads the first archive in 0.35 s in both forms: it passes over the entries it does
    not want, so no ratio is asked there.
  - By run, five real module archives as a remote reads them (the rewrite, then the stored archive): all read in both forms;
    the highest running ratio is 27.2:1 (`terraform-aws-modules/security-group` 6.0.0), then 23.6:1 and 19.2:1.
  - By run, the reader's rule as a switch in the copy: the unit tests of `terraform/...`, `clamav/...`, `rubygems/gemfile`,
    `pub/...`, `hex/...` and `formattest/...` pass; in `untrusted` two fail as they must,
    `TestR_ARCH_028_StreamKeepsNothingAndStaysBounded` (its three files of a pattern) and
    `TestR_ARCH_028_APassHoldsTheRatioOfTheWholeStream` (its first assertion, the entry by itself).
  - By run, npm, four of the 28 fetched once: the allowance a running 100:1 needs is 30.5 MiB for `fast-csv` 0.2.3, 23.4 MiB
    for `jsdom` 0.1.22, 9.8 MiB for `jsdom` 0.2.8 and 8.2 MiB for `forever` 0.9.0; all four are refused at 8 MiB and read at
    32 and at 64 MiB. Unit tests of `npm/tarball`: at 32 MiB the row of 16 MiB of zeros at a ratio of 10 fails; at 64 MiB the
    archive of 64 MiB of zeros is read too, so it has to grow.
  - Read, SRF-PUBWALK-1 (`a27d7b8004`, which stands on `fc16546f1d`): its two rows "an entry past the ratio" and "a pubspec
    past its bound and the ratio" assert the words "compresses by more than 100:1", which both sentences hold, and both
    archives (2 MiB of one byte) cross the archive's ratio too. So no row fails; their names want the new wording. Not run
    by the decider; the pre-assessment ran pub's unit tests on that commit with the option.
  - Read, SRF-TFSYMLINK-1 (`1909eef0bf`): it rewrites `module_repack.go` and changes `archive.go` and `moduledoc.go`, and no
    file of `internal/formats/untrusted`.
  - Where the pre-assessment was wrong or is changed: (1) the margin of pub's nearest archive is 67.6:1, not 53.6:1. (2)
    "Current" packages: the refused versions are not the newest of their packages, which are read as built; they are every
    release of `flutter_pdfview` from 1.0.0+10 of December 2019 up to 2.0.0-beta.5 of 2026-12-10. (3) It takes the option per
    call and leaves ClamAV; its own measurement was run with a switch in the reader, which is the rule chosen here. (4) "The
    three Terraform passes have to change together" holds for the option, not for the rule; and the reindex asks no ratio for
    what it passes over. (5) npm: 32 MiB leaves 5 % over `fast-csv`; 64 MiB is taken. (6) It names no collision with
    SRF-TFSYMLINK-1. Confirmed of it: the counts of the nine pub and four npm files read again, npm's form, RubyGems, the 72
    entries of the provider zip (by a range request of its end record).
  - Not checked by the decider: the counts over 1,397 pub archives, 998 modules, 299 provider zips, 200 gems and three
    ClamAV databases (the pre-assessment's records were read, not run again); the 24 npm versions not fetched; any integration
    area; any client; the Downloads tab; modules from other forges than GitHub; pub archives over 30 MiB.
- **Where:**
  - Part 1: `internal/formats/pub/archive/archive.go` (the `NewTarGz` call of `Read`, the package comment).
  - Part 2: `internal/formats/untrusted/tar.go` (`Stream`, `PassBounds`, the field `pass`, the comments of `TarOption`,
    `Stream` and `overRead`); the option removed in `pub/archive/archive.go`, `ansible/collection/archive.go`,
    `ansible/remote_fill.go` and `internal/signatures/scheme/openpgp/ansible.go`, with the comments that name it; the
    comments on the ratio in `terraform/archive.go`, `terraform/module_repack.go`, `terraform/moduledoc/moduledoc.go` and
    `clamav/cvd/members.go`; `internal/formats/npm/tarball/tarball.go` (`totalRatioSlack` and its comment).
  - No change in Terraform's or ClamAV's code beyond comments, none in `rubygems`, none in `internal/proxy`.
- **Tests:** unit only, archives of a few KB as sent, milliseconds each; no integration case, no client case, no CI leg gains
  a second but for npm's one archive; a format added later adds nothing.
  - Part 1, `pub/archive` (`archive_test.go`), three rows: 64 KiB of noise and then a file of 1 MiB of zeros is read; forty
    files of 127 KiB of zeros are refused with "the archive compresses by more than 100:1"; a `README.md` of 400 KiB of
    zeros stays refused with the entry's sentence. In `pub` (`remote_test.go`) SRF-PUBWALK-1's two rows get names that say
    "archive".
  - Part 2, `untrusted`: the two tests above become one table. `Stream` without any option reads a well-compressing entry
    behind noise and refuses several small entries that cross together, for gzip and for Zstandard; `ReadEntry` of the same
    entry refuses with the entry's sentence. The fixture of `StreamKeepsNothingAndStaysBounded` becomes bytes that do not
    compress.
  - Part 2, `terraform` and `terraform/moduledoc`: one table over the upload, the rewrite and the reindex with the two
    archives of part 1's rows: the first is read by all three, the second refused by the upload (`413`) and by the rewrite.
  - Part 2, `clamav/cvd`: one row, a database of small members of zeros has no member list (`Read` false).
  - Part 2, `npm/tarball`: the subtest "S-4" builds 80 MiB of zeros in place of 64 MiB and reads 48 MiB of zeros in place of
    4 MiB; the row at a ratio of 10 reads the large archive. The subtest takes 0.6 s today without the race detector [run];
    the builder says what it takes after, and writes the two archives with gzip's fastest level if that is more than a
    second longer under the race detector.
  - The builder greps `test/integration` and `web/e2e` for "compresses by more than" and "expands by more than".
- **What the builder proves with the real tool:**
  - Part 1: (1) the pub client fetches `flutter_pdfview` 1.3.2 and `flutter_soloud` 1.0.0 through a pub remote of the public
    registry on a development instance: installed, stored, the README on the version's page, no `pub.unread`. (2) The
    archive of `flutter_pdfview` 1.3.2 uploaded into a local pub repository and installed from it. (3) Once, not a test: the
    reader over the archives the pre-assessment read, or a sample of several hundred with the 80 among them; expected none
    refused. The count and the highest running ratio go into the Q- block; a real archive that is refused is reported before
    the landing, not landed.
  - Part 2: (1) the Terraform client installs `terraform-aws-modules/security-group/aws` through a Terraform remote, which
    rewrites GitHub's archive. (2) Once: the upload's pass, the rewrite and the reindex over several hundred of the most
    used module archives; expected none refused for the ratio; the highest running ratio goes into the Q- block. (3) The
    database update on a development instance reads `main`, `daily` and `bytecode` with their member lists. (4) The npm
    client publishes the registry's tarballs of `fast-csv` 0.2.3, `jsdom` 0.2.8 and `forever` 0.9.0 into a local repository
    and installs them from it; `mongodb` 0.9.4 answers `413` with the sentence. (5) Once: the 28 versions; expected 24 read.
- **Gate:** part 1: `publocal`, `pubremote`, `conventions`. Part 2: `terraformlocal`, `terraformremote`, `malware`, `npm`,
  `publocal`, `pubremote`, `ansiblelocal`, `ansibleremote`, `signatures`, `conventions`.
- **Docs:**
  - Part 1, on the pages as SRF-PUBWALK-1 leaves them. Spec `formats/pub.md`: R-PUB-004 (the ratio is the archive's; an
    entry's for what is kept), the row of R-PUB-016 ("100:1" becomes "100:1 over the whole archive"), a Q- block with the
    first table and the counts, Q-PUB-62 (its paragraph "the fill 2 of a second sample of 370" becomes none), H-5026 (dormant
    for the ratio; what makes it real is point 5's first two cases, with the 67.6:1). `architecture.md`: R-ARCH-028 names pub
    beside Ansible. Manual `formats/pub.md`: "a file that compresses by more than 100:1" becomes the archive as a whole.
    Developer `pub.md` and `test-cost.md`: the rows of the new tests.
  - Part 2. Spec `architecture.md`: R-ARCH-028 (the bullet of the ratio and the sentence on `PassBounds`: what is streamed
    holds the archive's ratio, what is read into memory an entry's; no list of formats any more), a Q- block with the second
    table, a note at Q-ARCH-1401. `formats/ansible.md`: Q-ANS-176's "Built" line. `formats/pub.md`: the same line of part
    1's block. `formats/terraform.md`: R-TF-004 and R-TF-017 where they name the bounds, a note with the 998 modules, an H-
    gap for the module packed as zip and for the archive that compresses by more than 100:1 as a whole.
    `formats/clamav.md` R-CLAMAV-003 and `malware-scanning.md` where they name the bounds of the member read.
    `formats/npm.md`: R-NPM-007 step 3, a Q- block with the third table and a note at Q-NPM-54, the table of the 84 refused
    versions under Q-NPM-142 (28 become 4), an H- gap for the four.
  - Security: `docs/security/terraform.md` ("a compression ratio of 100 per entry" and the paragraph on the fetched
    archive); `docs/security/npm.md` and `clamav-definitions.md` if they name the number.
  - Developer: `formats.md` (the row "Ratio" of the readers' table, the row of `tar.go`, and in the checklist "How to add a
    format" nothing to remember any more), `ansible.md` (the sentence that names `PassBounds(0, 0)`), `npm.md` ("plus
    8 MiB"), `terraform.md`, `test-cost.md`.
  - Manual: `formats/terraform.md` and `formats/npm.md` only where they name the ratio; `reference/error-codes.md` does not
    change, since no code and no catalogue sentence does.
  - Plan: the row of SRF-RATIO-1 (its sentence names RubyGems, which drops out), the row of SRF-NPMOLD-1 (the ratio is
    settled: 24 of 28), and the three finds of point 6.
- **Depends on / collides with:**
  - Part 1 is built on `a27d7b8004` (SRF-PUBWALK-1, which stands on `fc16546f1d`) and lands in the same chain; SRF-PUBWALK-1
    never lands without it. If it is built on `main` first instead, SRF-PUBWALK-1's builder changes Q-PUB-62, H-5026, the
    row of R-PUB-016, the manual's row and the names of its two test rows, and resolves the hunk of `archive.Read`.
  - Part 2 comes after part 1, and after SRF-TFSYMLINK-1 (`1909eef0bf`, chain 15) for the pages and tests of Terraform only:
    no code file is shared. It changes `Stream` and the field list of `tar.go`. SRF-GEMREFUSED-1 (`a6f5e595a8`) adds an
    option, a field and a branch of `finish` there: no line of `Stream`, a neighbouring hunk in the field list at most.
    SRL-BASTIONBODY-1 (`a8e674d2e6`) touches none of these files [read: the commits' stats].
  - SRF-PUBENTRIES-1 will give pub's call `PassBounds(n, 0)` for its bound of entries: the same line as part 1; after part 2
    it sets the bound alone.
  - SRF-NPMOLD-1: its first question is answered here; its other rules (a `package.json` that is no JSON, a first component
    `.`, and so on) stay its own. SRL-COPYMARK-1 then refuses the promotion of 4 versions for the ratio, not 28.
- **What a user or administrator notices:** `flutter_pdfview` in every release, the early releases of `flutter_soloud` and
  other pub packages with a test file that compresses very well can be fetched through a pub remote and published to a local
  repository. 24 old npm versions that the registry serves (`jsdom`, `fast-csv`, `forever`) can be published and promoted. A
  refused archive names the archive, not a file: "the archive compresses by more than 100:1 at entry …". A Terraform module
  or a ClamAV database made of many small files of zeros is refused where it was read. Nothing to set.
- **For the owner:** none. One line for the release notes: flutter_pdfview, a Flutter package with half a million downloads a
  month, could not be published in any release from December 2019 up to 2.0.0-beta.5; it now reads, also through a remote.

### SRF-LONGPATH-1: A file can be stored at every path the rule allows: a path has at most 2,048 bytes, and a longer one is refused with a sentence, never with an internal error

- **State:** built on 2026-12-24 (`702b1edbda` a copy of SRF-LONGPATH-2, `023540701a`, `5af569cacb`; Q-GENERIC-53, Q-STOR-870)
  and not landed: SRF-BADGEPATH-1's migration 00354 cannot be edited any more, so the check of `status_badge.subject` moves by a
  migration of this package. SRF-LONGPATH-2, whose frame stood here with it, has landed (Q-BAS-602, H-5048): the defect it ends
  was live before this package, not only with it, as its builder showed by a run. As built it differs from the frame in four
  points: `BastionDownloadEvent.path` stays at 4,096 bytes, since it is a whole request path; the rule for a cursor holds for
  every listing; a version's refusal names the version, not the file; and R-STOR-003, which said 1,024 bytes and NFC, is
  corrected, since the code held neither.
- **Findings:** none of the report; found by the decider and the pre-assessment of SRF-BADGEPATH-1, by a run. The upload of a
  file whose path is legal by the documented rule (`repository.MaxPathBytes`, 4,096 bytes) answers `500` when the path does
  not compress (random names, CJK text): from 1,341 bytes when the last segment has one byte, from 1,469 when it has 255. The
  replica logs `index row size 2888 exceeds btree version 4 maximum 2704 for index "items_children"`. The find is larger than
  that index:
  - `items_children (repo_id, parent_path, path)` and `items_child_folders` hold the folder's path twice, which is why they
    give up first. With them repaired the next key gives up at 2,685 bytes (`items_live_path`), and every other key that
    holds a path between 2,676 and 2,685. So the documented 4,096 bytes were never storable; they work only for text that
    compresses, which no rule says and no client can know.
  - It is the same for every format, since all store their files in `items`, and the constant is also the bound of every
    format's request path below the repository (the dispatcher and `formats.MatchRoutes` clean the path with it).
  - A copy or a move writes target paths nobody checks: a folder whose file has a path of 3,022 bytes, copied below a target
    of 2,011 bytes, stores a file at a path of 5,032 bytes (`200`, `files: 1`). The listing shows it; `GET` and `DELETE` of
    it answer `400 invalid_path`, so no route reads or removes it but the removal of a folder above it.
  - The journal of removals holds a path bound of its own, 1,024 bytes (`internal/items/journal.go`,
    `internal/formatdata/deb/journal_replay.go`, both commented as "a canonical path's bound"). The replay after a restore
    skips an entry as malformed when one of its files has a longer path, with every other file of that entry: files a
    person removed are live again after a restore. Live today for paths of 1,025 bytes and more.
  - The Bastion's catalogue keys its rows by the percent-escaped path. Once `items` takes longer paths, an ordinary upload makes
    the catalogue of its whole repository fail to write on every run. SRF-LONGPATH-2, landed, ended that.
- **Size:** M. One migration, three statements with their generated code, one check in the item store at about eight
  places, two constants of the journal, about a dozen values of the API document, one field of the web, the pages. No
  setting, no screen, no new table or column.
- **What is built:**
  1. **The rule.** A path in a repository has at most 2,048 bytes of UTF-8; a segment has at most 255, as before.
     `repository.MaxPathBytes` becomes 2048. It bounds what the store holds and every route's path below the repository,
     for every format and class. Every path the rule allows is stored, read, listed, linked, copied, trashed and restored,
     whatever it is made of. The two sentences (`CheckPath`, `CheckItemPath`) are built from the constant and name the
     path's own length: "the path is longer than 2048 bytes: it has 2311".
  2. **The store refuses too.** `items.Store` checks the length of every path a write may store for the first time:
     `Commit`, `CommitLinked`, `LinkIn`, `CreateFolder`, `Publish`, and each target of `PlanCopy`, `PlanVersion` and `Copy`.
     A longer one is `400 invalid_path` with the sentence of point 1, written by the format's own error writer as every
     refusal is. A copy or a move is refused whole in its plan, before anything is written, and names the first source
     whose target is too long. The store checks the length only; the other rules of a path stay the routes'.
  3. **The children indexes hold the name, not the path again.** A function `item_name(path, parent_path)` (SQL,
     `IMMUTABLE`, `COLLATE "C"`) gives a path's last segment. `items_children` and `items_child_folders` become
     `(repo_id, parent_path, item_name(path, parent_path))` with their conditions unchanged. Within one folder the byte
     order of the names is the byte order of the paths, so `ListChildrenDirect`, `ListChildFoldersDirect` and `OCITagPage`
     order and continue by `item_name(...)` and return what they return today. A key is then never longer than the path
     itself. No column is added to `items`. A cursor of a level's listing that is neither empty nor below the listed
     folder answers `400 invalid_cursor` (`cursorPath`), since the comparison by name no longer places it.
  4. **The table says the bound.** The migration deletes the rows of `items` whose path is longer than 2,048 bytes, live and
     trashed, then adds `CHECK (octet_length(path) <= 2048)`. `file_link.path` (4,096 characters today) and `index_holds.unit`
     (4,096 characters) get the same bound in bytes; the links at such paths are deleted with them. SRF-BADGEPATH-1 has landed,
     so the check of `status_badge.subject` becomes `1 + 2048`; its test takes the constant already. The check is the last line,
     not the answer: point 2 refuses first.
  5. **The journal reads what the store holds.** `maxEntryPath` and the Debian replay's `maxPathBytes` are
     `repository.MaxPathBytes`. This is a commit of its own, the first, and may land ahead of the rest: it is right with
     4,096 and with 2,048.
  6. **The copies of the number follow the constant.** `MaxListDepth` (half the bound, so 1,024) with the API's `maxDepth`;
     the `maxLength: 4096` values of `api/openapi.yaml` that are paths in a repository (each of the about twelve is read: a
     token, a credential, a user agent and the Bastion's document path are not); `internal/audit/events_deb.go`; the path
     field of the permission explain page; the kit's two over-long inputs (`formattest/checks.go`) and the guide's test,
     written from the constant.
  7. **A guard for the next table.** A test of the area `conventions` finds, by a query of the catalogue and not by a list,
     every btree index whose key has a text column named `path` or ending in `_path`, builds a twin of the key and inserts
     a path of `repository.MaxPathBytes` bytes of random letters beside the longest companions the code writes. A list in
     the test holds only the columns with a smaller bound of their own, each with its reason (the Bastion's document path,
     a format's own path rule). The key of the folder deletion's job (`items-delete:<repository>:<path>`) is asserted the
     same way through an exported function.
  8. **Not built here**, each said under "For the owner" or in the decision file's notes: keys by a hash with a prefix
     index, which would keep 4,096 bytes; a longer text bound for a Bastion's document path; the `500` of a Maven deploy
     whose `groupId` is longer than its row's check; a sweep of every other text in a key.
- **Decisions** (the development agent's: Q-GENERIC-2 on `generic.md` is replaced by a Q- block with the first table; a Q-
  block on `storage.md` under R-STOR-003 holds the others; their rows in `decisions.md`):

  *What bound a path has, and how its keys hold it*

  | Option | For | Against |
  |---|---|---|
  | (a) 2,048 bytes; the children indexes by the name (**chosen**) | every legal path is storable in every key, with about 630 bytes left for what stands beside a path in a key [run: every key takes 2,048 and 2,560 bytes of random letters and of CJK text, the first gives up at 2,676]; three statements change, about 350 stay; the listing costs the same [run, 1,011,300 rows: a page of 1,000 reads 1,016 buffers now and 1,014 by the name, generic plans; 20,000 inserts take 181 and 184 ms]; the children index is smaller (101 MB against 123 MB); a statement someone forgets to rewrite reads its folder, not the table [run: 5,044 buffers for a folder of 5,000 files] | the documented bound goes down by half; a path of 2,049 to 4,096 bytes that compresses is stored today and is refused afterwards; no real path measured comes within a factor of six (the longest 304 bytes) |
  | (b) Keep 4,096 bytes: `items` and every other path table keyed by a SHA-256 of the path, a second index over the path's first 600 characters for ranges and order | no path is refused that the rule allows today | about 130 statements on `items` and about 45 on `remote_cache_entries` must name the hash or the prefix [the pre-assessment's count; by my run of its script 92 equality, 36 range, 44 ordered, 4 conflict targets on `items`]; one that is forgotten stays correct and scans the table [the pre-assessment's run: 23,754 buffers for one path at 524,191 rows], now and in every later format, so it needs a guard of its own for good; the table grows by a third [its run: 185 MB against 136 MB]; a subtree page costs a third more [its run: 169 against 125 buffers]; all of it for paths nobody was found to have |
  | (c) 1,340 bytes, the schema as it is | no migration | the bound is set by an index that stores the folder twice for no use; Hugging Face's own rule (a file path of 1,024 bytes below a model's prefix) no longer fits; CJK paths end near 440 characters |
  | (d) Repair the children indexes, keep 4,096 in the rule, refuse what an index does not take | nothing documented changes | whether a path is taken depends on how well it compresses: a rule no client can check before the upload, and a refusal that names no bound |
  | (e) 2,560 bytes | 512 bytes more | leaves about 120 bytes beside a path in a key: the sidecar's key and the deletion job's key use about 45 and 35 of them today, and a column added later has none |
  | (f) Folders as rows, an item keyed by its folder's id and its name | no index bounds a path; a folder moves with one row | rewrites nearly every statement on the largest table and makes subtree order a recursive read; not prototyped; out of proportion |

  *Where a path over the bound is refused*

  | Option | For | Against |
  |---|---|---|
  | (a) At the routes and in the item store, the table's check behind both (**chosen**) | a copy, a move, a generated file and a format's computed path are held to the same bound as an upload, with the same code and sentence; nothing reaches the check | one more comparison per written path; about eight call sites |
  | (b) At the routes, and a check of the table | two lines | a copy below a deep target is not a route's path [run: 5,032 bytes stored today]; with a check it answers `500` from SQLSTATE 23514, which is the find in another place |
  | (c) At the routes only | nothing to build | leaves the stored path no route can read or delete |

  *What becomes of a file stored today at a longer path*

  | Option | For | Against |
  |---|---|---|
  | (a) The migration deletes the rows over the bound and then adds the check (**chosen**) | the upgrade never fails on data; afterwards no row exists that no route can address; pre-alpha, no installation is in use | a file at such a path is gone after the upgrade, without a question; none is expected (the rows over 4,096 bytes can only come from the copy above) |
  | (b) A check that is not validated | no row is touched | a kept long row can no longer be changed: trashing it updates the row and fails the check with `500` |
  | (c) No check on `items` | no migration of data | the one table every format writes would be the only path table without a bound of its own |
  | (d) The migration fails when it finds such a row | nothing is deleted silently | a replica that does not start, for a file nobody can address |

  *The form of the children index*

  | Option | For | Against |
  |---|---|---|
  | (a) An expression index over `item_name(path, parent_path)` (**chosen**) | no column and no write to the table: the migration builds two indexes; the planner matches the expression in custom and generic plans [run] | the three statements must spell the expression; a statement that orders by `path` in one folder sorts that folder |
  | (b) A stored generated column `name` | statements say `i.name` | 15 MB more table per half million rows [the pre-assessment's run]; rewrites the largest table once |
  | (c) `(repo_id, sha256 of the parent, name)` | the shortest key | a column the statements must fill; nothing gained once the bound is 2,048 |

  **Chosen:** (a) in each table; the journal's bound from the constant as a commit of its own; SRF-LONGPATH-2 before this
  package.

  **Why:** the documented 4,096 bytes are true only for text that compresses, so the question is not whether to lower a
  bound that works but which bound to make true. Making 4,096 true costs a hash column on the largest table, a second
  index, a rewrite of about 175 statements and a rule for every statement written later whose breach shows only as a slow
  query. Making 2,048 true costs three statements and makes an index smaller. What 2,048 refuses is no file anybody was
  found to have: the longest real path of about 7.3 million measured is 304 bytes (the pre-assessment's corpora), and my
  own samples end at 122, 135, 114 and 244 bytes. The bound is twice what the large object stores take as a key and what
  macOS takes as a whole path, and half of Linux's (their documentation, not checked here). The formats' own rules that were
  read lie below it (Hugging Face stores about 1,300 bytes, Debian, RPM, apk and Conan 1,024), and Maven's row holds a path
  of 2,048 characters, the same figure. Features first is met: nothing real is refused, and what is allowed works in
  every key, for every format. The refusal belongs into the store as well as the routes because the run shows a path the
  routes never saw: a copy's target. Q-GENERIC-2 named the kit's 4 KiB as its reason and said it would be revisited for a
  real client; this revisits it for the database, and the kit's bound moves with it. It is the development agent's
  decision: Q-GENERIC-2 was its own, the owner never chose the figure, and he hears of it in one line.

  **Checked in the code by the decider** (`main` at `177a303060`, by reading; by run in a scratch copy of that
  tree on the integration stack through `test/integration/run.sh`, and in a scratch PostgreSQL 18.7 with all 353
  migrations applied; scripts and logs are kept beside
  the decision, outside the repository):
  - By run, the unchanged tree: `PUT` below `/files/` of random letters in segments of 200: 1,300 bytes `201`; 1,450 and
    2,048 bytes `500`, the log names `items_children` (row sizes 2,888 and 3,040). The copy of the findings: `200`, one
    file, its path 5,032 bytes, listed, `GET` and `DELETE` `400 invalid_path` ("longer than 4096 bytes").
  - By run, today's edge of `items_children` on a twin of its key: the longest path of random letters it takes is 1,340
    bytes with a last segment of one byte, 1,369 with 60, 1,468 with 255.
  - By run, twins of the keys with 72 paths (random letters and CJK text; segments of 200, a last segment of 1 and of 255
    bytes; 1,339 to 4,096 bytes): at 2,048 and 2,560 every key but today's `items_children` takes every path. The first
    refusals: 2,676 bytes `pending_sidecars_pkey` and the deletion job's key on `job`; 2,677 `file_link_repository`; 2,684
    `remote_cache_entries_pkey` (with a variant of four bytes) and the name index in some shapes; 2,685 `items_live_path`,
    `items_trash`, `remote_url_map_pkey`, `upload_sessions_fill_stage`, `index_holds_pkey`, `maven_files_pkey`,
    `huggingface_commit_files_pkey`.
  - By run, the pre-assessment's probe of all 321 btree indexes with a text key, repeated: the same figures, 480 text key
    columns, each taking between 2,612 and 2,692 bytes alone, the median 2,682.
  - By run, 1,011,300 rows (100 repositories of 10,000 files, the size of the file search's measurement; a folder of 5,000
    files and 50 folders of 100 in each), generic plans forced: `ListChildrenDirect`, a page of 1,000 from the middle of
    the large folder, 1,016 buffers on today's index and 1,014 by the name, both an index scan with the cursor in the
    index condition; the folders of a level 5 buffers both; `FolderHasChildren` an index-only scan, 5 buffers; the shape of
    `OCITagsPointingAt` (one folder, a digest, `ORDER BY path`, no limit) 82 buffers both, with a sort of what it found; a
    subtree page by the path's range 766 buffers, unchanged; the statement left as it is on the name index 5,044 buffers
    and a sort. Index sizes: live paths 101 MB both, children 123 MB now and 101 MB by the name. 20,000 inserts in one
    transaction: 181 ms now, 184 ms with the name indexes.
  - Read: the statements. `parent_path` stands in 37 lines of the query files; three statements order and continue in one
    folder (`ListChildrenDirect`, `ListChildFoldersDirect`, `OCITagPage`); `OCITagsPointingAt`, `OllamaTagsPointingAt` and
    `CleanupCachedItems` order by `path` without a limit over what a folder holds; every other use is an
    equality on the folder. Ranges, prefixes and subtree order read `items_live_path` and `items_trash`, which stay.
  - Read: the bound's users. `CleanPath` is called by the dispatcher before a format's `Match`, by `MatchRoutes`, the raw
    files handler, the management API (`CheckItemPath`, `packages_api.go`) and `formathost`; the kit's check 2 sends 4,097
    bytes and 2,100 folders. No function of `internal/items` checks a path's length; `TargetOf` joins a copy's target and
    the source's rest; `items` has no check of `path`.
  - Read: the journal. `maxEntryPath = 1024` and `maxPathBytes = 1024`; `decodeOne` answers "the entry names a file
    without a path or a digest" for the whole entry; `removalEntries` writes a removed file's path as it is. The existing
    test `a path beyond the bound` holds the skip.
  - Read: the formats' own rules below the bound: Hugging Face a file path of 1,024 bytes and a model ID of 193, a
    listing's cursor of 1,024 beside it in `remote_cache_entries` (together about 2,300); Debian's `Filename` 1,024; the
    signature gate cuts a refused path at 2,048 bytes (`gate.go`), which the bound now makes exact.
  - By run, real paths, my own samples: the host's Go module cache as download paths, 44,163 files, the longest 122 bytes;
    one npm dependency tree, 35,617 files, 135; two Hugging Face models' trees, 113 files, 114; two Maven groups with 2,623
    artifacts, the longest `artifactId` 74 characters, a snapshot's signature checksum built from it 244.
  - Where the pre-assessment was wrong or is changed: its edge (about 1,350 to 1,425) is 1,341 to 1,469; it bounds a path
    at the routes and by a check of the table only, which turns the copy above into a `500`, so the store's refusal is
    added; it has the owner's installation counted before the rollout where the migration can delete; it raises the text
    bound of a Bastion's document path, which stays (SRF-LONGPATH-2); it does not say that the constant bounds every
    format's request path, so R-ARCH-005, R-ARCH-010 and the kit's inputs are missing from its list; its guard works from
    a list where a query of the catalogue finds the next table by itself; a Maven deploy it expected to fail at the path's
    check fails earlier (below). Confirmed of it by my runs or reading: the cause, the three statements, that every other
    key stops near 2,680, the journal, the catalogue, the measurements' order of magnitude.
  - From the pre-assessment's runs, not repeated: its prototype of option (a) on the integration stack (paths of exactly
    2,048 bytes of random letters, Chinese text, text with spaces and signs and 1,024 nested folders each `201`, read,
    listed, copied, overwritten, deleted and found in the trash; one byte more `400`; a folder paged by 7 in order for
    files, folders and both; no index error in the log); the corpora (6.3 million files of Debian packages, the longest
    304 bytes; 68,829 Debian `Filename`s 179; 629,752 files of Go modules 168; seven source trees 238); the hash design's
    figures; a journal entry with one path of 1,025 bytes skipped whole.
  - Not checked by the decider: the store's refusal and the migration as code (described, not prototyped); the tag list of
    an OCI repository through the changed statement; a restore from the trash, a folder deletion as a job, a remote, a
    virtual repository and any format but generic at a long path; a link at a long path; whether a trigger of `items`
    objects to the migration's delete; `make generate` with the function (the pre-assessment's prototype generated);
    every format's name and version rule against its own keys.
- **Where:**
  - `internal/repository/path.go`, `internal/api/v1/path.go`: the constant, the two sentences from it.
  - `internal/items/`: one function for the length, called in `commit.go` (`Commit`, `CommitLinked`, `LinkIn`,
    `CreateFolder`), `publish.go` (`Publish`), `copy.go` (`PlanCopy`, `PlanVersion`, and `Copy` per unit as the last
    guard); `children.go` (`MaxListDepth` follows; `cursorPath` refuses a cursor outside the folder).
  - `internal/meta/postgres/migrations/<next free number>_path_bound.sql` (new; the number is taken at the landing, `main` ends
    at 00356): `item_name`; drop and create the two indexes; the delete; the checks of `items`, `file_link` and `index_holds`;
    if it applies, `status_badge`. The pre-assessment's prototype built the indexes inside the step's transaction; 00264 built
    its index without one, and the builder follows what the migration checks ask. `testdata/migration-checksums.txt` gets its
    line.
  - `internal/meta/postgres/queries/files.sql` (`ListChildrenDirect`, `ListChildFoldersDirect`, the comment that names
    the measurement of the folders' index), `oci_lists.sql` (`OCITagPage`); then `make generate`.
  - `internal/items/journal.go`, `internal/formatdata/deb/journal_replay.go`: the bound from the constant (first commit).
  - `api/openapi.yaml` with its generated code, `internal/audit/events_deb.go`,
    `web/src/app/features/permissions/explain-page.ts`, `internal/formats/formattest/checks.go`,
    `internal/formats/generic/guide_test.go`.
  - The pre-assessment's prototype of the migration, the statements and the constant is kept beside the decision,
    outside the repository.
- **Tests:** each behaviour once, at the cheapest tier; no client, nothing per format, nothing that grows with the number
  of formats (with 25 formats the cost is the same).
  - Unit, `internal/repository` and `internal/api/v1`: the existing path tests, with a path of exactly the bound accepted
    and one byte more refused with the sentence; microseconds, a few KB.
  - Unit, `internal/items`: `planFiles` and the version plan refuse a target over the bound and name its source; the
    journal accepts an entry whose path has exactly `repository.MaxPathBytes` bytes and refuses one byte more.
    Milliseconds.
  - Kit, every format's conformance run: check 2's two inputs are written from the constant. No new case, no added time.
  - Integration, area `files`, as steps of the existing listing test: one path of exactly the bound, random letters with a
    last segment of one byte (the worst case of the old index), is uploaded, read, listed, linked, trashed and restored;
    one byte more is `400 invalid_path`; a copy of its folder below a target that makes the path too long is `400` and
    stores nothing; the folder is deleted; a folder of 25 names with signs and an umlaut is paged by 7 in order
    for files, folders and both; a cursor of another folder is `400 invalid_cursor`. About 60 requests and 5 KB; estimated
    at 1 to 2 s of the leg `integration` (the decider's probe with a replica's start took 7.0 s whole), the builder
    measures it.
  - Integration, area `conventions`: the guard of point 7. One insert per index found, about a dozen; under a second.
  - The areas `oci` and `ocilocal` already page tags; they run whole in the gate and gain nothing.
  - Not a test: the migration's delete (a step that cannot regress; proven once, below) and the plans (written into the
    pages from the runs above).
- **What the builder proves with the real tool:** on its own instance, with curl: a file below `/files/` at a path of
  exactly 2,048 bytes of random letters is stored, read and listed; 2,049 bytes answer `400 invalid_path` with the
  sentence; the same two through one format's route (a Maven deploy); the copy of the findings answers `400` and the
  target folder holds nothing; the `500` and the log line of the same upload on `main`. With the registry client the
  area `oci` uses: five tags pushed, listed in pages of two, in order. Once, on a copy of a database at the step before:
  a row of `items` with a path of 3,000 bytes, live, and one trashed; after the migration both are gone, the usage
  counters and the blob's references are right, and the replica starts. The outputs go into the report.
- **Gate:** build, vet, lint, cyclo, `make generate-check`; the unit tests of `internal/repository`, `internal/items`,
  `internal/api/v1`, `internal/formats/...` (the kit of every format), `internal/formatdata/deb`,
  `internal/meta/postgres`; the areas `files`, `transfer`, `oci`, `ocilocal`, `ociremote`, `ollamalocal`, `debremote`,
  `mavenlocal`, `genericremote`, `querybudget`, `restoreversions`, `backup`, `conventions`, `postgres` and, for the
  migration, `upstream` (the index is read by statements of each); `make web-test`
  and `make web-i18n-check`. The builder greps `test/integration`, `web/e2e` and `web/src` for `4096` and reads each hit.
- **Docs:**
  - Spec: `formats/generic.md` (R-GENERIC-002 the figure; Q-GENERIC-2 replaced by the new block with the first table and
    the measurements); `storage.md` (R-STOR-003: the two index definitions, the function, the check, the store's refusal;
    R-STOR-017: `maxDepth` at most 1,024 and the cursor; the journal's bound at R-STOR-022; a Q- block with the other three
    tables and the plans); `architecture.md` (R-ARCH-005 and check 2 of R-ARCH-010: the bound in place of 4 KiB);
    `api-and-ui.md` (R-API-004, the bounds table's row "A path in a repository", the length rule near the badge's
    paragraph); `operations-and-observability.md` only where it quotes a path's bound; `docs/decisions.md`.
  - Developer: `repositories.md` (the rule), `http-api.md` (`CheckItemPath`), `database.md` (the children indexes: the
    section of the folders' index, the function, the plans), `files.md`, `formats.md` where it names the kit's check,
    `test-cost.md` (the rows of the tests above).
  - Security: `file-transfer.md` and `repository-model.md` (the figure, and that the store refuses a copy's target);
    `status-badges.md` if it still names 4,096.
  - Manual: `formats/files.md` gets one sentence: a path has at most 2,048 bytes and a folder or file name 255;
    `reference/error-codes.md` keeps its row.
  - Plan: the package's rows and this frame leave with the landing; `open.md`.
- **Depends on / collides with:** SRF-LONGPATH-2 and SRF-BADGEPATH-1 have landed; this package moves `status_badge`'s check to
  `1 + repository.MaxPathBytes`. It takes a migration number and rewrites `models.go` of the generated code, so it rebases
  behind every migration that lands first. `api/openapi.yaml`, `queries/files.sql`, `internal/items/copy.go` and the pages of
  R-STOR-003 are shared with whatever changes them next. No package of the queue is known to change the children statements.
- **What a user or administrator notices:** an upload, a deploy or a remote's download at a long path made of random
  names or of Chinese, Japanese or Korean text works where it answered an internal error. A path may have 2,048 bytes
  where the documentation said 4,096; a longer one is refused at once with "the path is longer than 2048 bytes", for every
  format, also for a copy or a move whose target would be longer. After a restore, files that were removed at paths over
  1,024 bytes stay removed. The upgrade removes files stored at a path over 2,048 bytes; none is expected. Nothing to
  set, no screen changes; the explain page's path field takes 2,048 characters.
- **For the owner:** nothing to decide. One line to know, because a documented limit goes down: a path in a repository may have
  2,048 bytes instead of 4,096. The old figure never held for names that do not compress (an upload failed with an internal
  error from about 1,340 bytes); the new one holds for every path, and the longest real path found in about 7.3 million is 304
  bytes. Also to know, each a row for the plan and not built here: a Maven deploy whose `groupId` is longer than 1,024
  characters answers an internal error (`maven_files_group_id_check`, by my run); a public file whose path is mostly non-ASCII
  and longer than about 1,300 bytes is missing from a Bastion's web interface (H-5048; Q-BAS-602 says why it stays so).

### SRF-BOUNDSENTENCE-1: A download refused at a limit of Quader's own names the limit and says who can raise it, if anyone

- **Findings:** none of the report; reported by the builder of SRF-PUBWALK-1 (commit `a27d7b8004`, H-5026 of
  `docs/spec/formats/pub.md`): a pub or Ansible remote that refuses an upstream's archive at a bound of Quader's reader shows
  "The file is larger than the repository's limit allows, so it was not stored. A Maintainer or Owner can raise the limit in the
  repository's settings." No setting of the repository changes that bound. The find is wider than reported, in three ways. (1)
  The sentence hangs on the code `upstream_item_too_large` (and on `payload_too_large` and `npm_too_large`), and the code has
  five kinds of cause: the repository's or the installation's artifact limit, a limit an operator sets, an archive reader's
  bound, a document reader's bound, and a wrapper around whatever bound a reader met. The sentence is true for the first alone.
  (2) The same archive bound under another code is called the upstream's: Conda, CRAN, VS Code extensions and NuGet say "The
  upstream answered with another package than the one asked for", Go and Terraform that the upstream's answer is not what the
  protocol says, Alpine that the package does not match its checksum. R-UI-299 forbids that. (3) Real packages meet it: two of
  370 archives of the public pub registry (`flutter_pdfview` 1.3.2, `flutter_soloud` 1.0.0) are refused for one test file that
  compresses by more than 100:1. This package changes the words, not what is refused; SRF-PUBRATIO-1, landed, ended that
  refusal.
- **Size:** M. One mechanism (about 150 lines: the keys, who raises a bound, the readers' marks, the failure's description),
  about 35 one-line sites, twelve new keys with their words in two languages, the sentences of the screen, the API's two
  members, unit tests, renders, the pages. No migration, no setting, no new screen.
- **What is built:**
  1. **The rule.** A failed download names a remedy only where its bound says who can raise it. A code alone never promises
     one. Every refusal at a limit of Quader's carries the bound's mark (`errs.WithBound`) from where the limit is decided, as
     R-CUR-034 already says, and the mark now also says who raises it: nobody, an operator with the name of the setting, or a
     Maintainer or Owner with the repository's field. `upstream_item_too_large`, `payload_too_large` and `npm_too_large`
     without a bound read one neutral sentence: "A limit of Quader's own refused what the upstream sent, so it was not stored.
     The technical details name the limit." So a site nobody marked yet says too little, never something false.
  2. **Who raises a bound.** `errs.BoundKey` gets a third member beside the key and the words: who raises it (`nobody`,
     `operator` or `repository`, with the setting's or the field's name; the zero value is "not said"). A mark may override its
     key's value (`nuget.archive.*` below). `describe` of `internal/proxy/failure.go` writes both into the failure's bound, the
     queue keeps them with the failure, and the API answers them as `bound.raisedBy` (enum `nobody`, `operator`, `repository`,
     or null) and `bound.setting` (string or null). The server's sentence (`raises` of `internal/remotecuration/sentence.go`)
     and the screen read the same two values. In this package every new key says it, and so do `upstream_document_bytes`
     (`nobody`: each of its eight marks takes a constant of the code), `repository_document_bytes` and
     `installation_document_bytes` (as their sentences say today). `image_manifest_bytes` and `model_manifest_bytes`, which the
     sites of point 7 use, say `nobody` only if the builder finds a constant at each of their marks; one mark of the first takes
     `lim.Bound()`, which the core may lower to the installation's document limit. The other keys stay "not said" and keep
     their sentence.
  3. **The archive readers mark their bounds**, once, in `internal/formats/untrusted` (`tar.go`, `zip.go`, `ar.go`), with six
     keys: `archive_entries`, `archive_unpacked_bytes` (what a pass may inflate), `archive_read_bytes` (what a reader holds in
     memory), `archive_entry_bytes`, `archive_name_bytes` (names and link targets) and `archive_ratio`. All are `nobody`: the
     shared readers' defaults are constants and a format may only lower them (`Limits.Tighten`). The builder confirms per
     format that no fill hands them a configured limit (none was found in the formats' `Limits` literals that were read); one
     that does says so at its mark. A mark of the ratio or of one entry's size also carries the entry's name, and the
     failure's `detail` ends with it ("The reader stood at the entry "example/assets/corrupted.pdf"."): today the detail names
     the entry, and a mark alone would lose it. The name stays out of the plain sentence and out of the API's `bound`.
  4. **The readers of their own.** NuGet's (`nupkg`: entries, declared bytes, ratio, the `.nuspec`'s size, the names) and
     Alpine's (`apkfile`: the control member's entries, a member's bytes and ratio, `.PKGINFO`) mark with the same six keys. The
     wrappers of both fills keep the reader's error as the cause already. NuGet's limits are settings: its entries are
     `operator` with `nuget.archive.max_entries`, its declared bytes `operator` with `nuget.archive.max_uncompressed_bytes`; its
     ratio and its `.nuspec` bound are `nobody` at 100 and 1 MiB (the settings' own maximum) and `operator` with their setting
     where an operator lowered them.
  5. **The artifact limit is marked too.** `refusal` of `internal/proxy/limit.go` marks an artifact above its limit with
     `repository_artifact_bytes` or `installation_artifact_bytes`, and `withinLimit` of the Hugging Face remote with the first.
     Both are `repository` with `limits.maxArtifactBytes`: the repository's own value overrides the installation's, also
     upwards (Q-REPO-742). The step stays `body`. This takes back one clause of Q-REPO-742 ("an artifact's carries none, since
     the screens word its code").
  6. **The limits an operator sets**, four keys, each `operator` with its setting: `spool_bytes` (`storage.spool.max_bytes`,
     `beyondSpool`), `staged_fill_bytes` (`proxy.staged_fills.max_bytes`, `stagedRefused`), `staged_fill_parts_bytes`
     (`storage.uploads.part_size`, `stagedFailure`) and `role_archive_bytes` (`ansible.role_archive_max_bytes`, the role
     archive's announced size and its `limitedBody`). The engine's three keep the step `body`, as the artifact limit has it.
  7. **The sites of the code**, swept (D is the reader's or the format's fixed bound of a document):

     | Site | Cause | Mark today | After |
     |---|---|---|---|
     | `proxy/limit.go` `refusal` for an artifact (announced size, or the bytes read) | the repository's limit, else the installation's | none | the two artifact keys |
     | `huggingface/remote.go` `withinLimit` | the repository's limit | none | `repository_artifact_bytes` |
     | `proxy/fetch.go` `beyondSpool`, `proxy/staged_bound.go` `stagedRefused`, `proxy/staged.go` `stagedFailure` | an operator's setting | none | the three engine keys |
     | `ansible/remote.go` `roleArchiveTooLarge`, `limitedBody` | an operator's setting | none | `role_archive_bytes` |
     | `ansible/remote_fill.go` `boundCrossed` (collection and role), `pub/fill.go` `refusedArchive` | the shared archive reader | none (the cause is kept) | by point 3 |
     | Conda, CRAN, VS Code extensions (`upstream_package_mismatch`), Go (`upstream_error`), Terraform (`upstream_failed`) | the shared archive reader, under another code | none (the cause is kept) | by point 3 |
     | NuGet (`upstream_package_mismatch`), Alpine (`apk_identity_mismatch`) | the format's own archive reader | none (the cause is kept) | by point 4 |
     | `hex/fill.go` `unreadTarball`, `hex/verify.go` | Hex's own reader | marked | stays; its two ratio keys take the ratio's sentence form |
     | `apk/remote.go` `indexTooLarge`, `composer/remote.go` `documentTooLarge`, `conda/remote.go` `tooLarge`, `conan/documents.go` `answerTooLarge`, `pub/remote.go` `documentTooLarge`, `rubygems/remote.go` `documentTooLarge`, `rpm/remote.go` (`repomd.xml`), `formatdata/rpm/remote_parse.go` (a package list), `ansible/remote.go` `PrepareFill`, `ansible/roles.go` (a role's README), `npm/handlers_remote.go`, `formathost/remote.go`, NuGet's six (`remote.go`, `remote_v2.go`, `virtual_remote.go`, `remote/v2feed.go`, `remote/budget.go`, `remote/documents.go`), `composer/rewrite.go` | D | none | `upstream_document_bytes` with the site's limit and the size it saw |
     | `oci/remote.go` `boundedBody` and the read of a child manifest, `ollama/remote.go` `AcceptResponse` and the read of a manifest | D | none (their siblings in the same file are marked) | `image_manifest_bytes`, `model_manifest_bytes` |
     | `rpm/remote_addresses.go` `checkAddresses`, `cran/upstream.go` (the wrapper of a reader's refusal) | whatever bound the reader met: decoded bytes, a window, a depth | by the reader, or none | not here: the readers are SRF-BOUNDKEYS-1's; until then the neutral sentence |
     | `cran/remote.go`, `cran/render.go`, `cran/upstream.go` `indexTooLarge`, the two `probe_hint.go`, `vsx/remote.go`, `helm/remote.go`, `oci/remote.go` (announced size, `readAll`), `oci/mirror_plan.go`, `ollama/remote.go` `PrepareFill`, `proxy/classify.go` (the head), a document through `refusal` | D, or the limit named | marked | unchanged |
     | `oci/catalogue_tags.go` `errTooManyTags` | D; a signal its caller reads by the code | none | `tag_list_entries`, if the builder finds it in a failure; else left |
     | `npm/handlers_audit.go` (the advisory provider's answer) | D; an audit request, no download | none | left |

     Rubygems, Debian, PyPI, Maven and Conan store an archive past a bound of their reader (with a mark of their own or
     without), so no download fails; generic, Hugging Face and OCI blobs have no archive reader; Cargo, Composer, npm and Helm
     inspect no archive at a fill [the pre-assessment's reading and runs, not repeated].
  8. **The sentences of the screen** (`boundSentence` of `download-words.ts`): what was refused, then the ending. A size is
     written as a size (`formatSize`), a ratio and a bound whose reader stops at the limit as "more than", never as a count one
     above the limit (Q-CUR-317: the value is where the reader stopped). Drafts for the renders and the owner's look:

     | Bound | English | German |
     |---|---|---|
     | `archive_ratio`, Hex's two ratio keys | Quader refused the archive the upstream sent: it, or one file in it, unpacks to more than 100 times its packed size. | Quader hat das Archiv des Upstreams abgelehnt: Es, oder eine Datei darin, entpackt sich auf mehr als das 100-Fache seiner gepackten Größe. |
     | `archive_entries` | … it holds more than 10,000 entries. | … es enthält mehr als 10.000 Einträge. |
     | `archive_unpacked_bytes` | … it unpacks to more than 2.0 GiB. | … es entpackt sich auf mehr als 2,0 GiB. |
     | `archive_read_bytes` | … the files Quader reads from it are larger than 64.0 MiB together. | … die Dateien, die Quader daraus liest, sind zusammen größer als 64,0 MiB. |
     | `archive_entry_bytes` | … a file Quader reads from it is larger than 1.0 MiB. | … eine Datei, die Quader daraus liest, ist größer als 1,0 MiB. |
     | `archive_name_bytes` | … the names of its entries are longer than 16.0 MiB together. | … die Namen seiner Einträge sind zusammen länger als 16,0 MiB. |
     | `repository_artifact_bytes` | The file is larger than the 10.0 GiB the repository allows, so it was not stored. A Maintainer or Owner can raise the limit in the repository's settings. | Die Datei ist größer als die 10,0 GiB, die das Repository erlaubt; sie wurde nicht gespeichert. Ein Maintainer oder Eigentümer kann die Grenze in den Einstellungen des Repositorys anheben. |
     | `installation_artifact_bytes` | The file is larger than the 10.0 GiB this installation allows where a repository sets no limit of its own, so it was not stored. A Maintainer or Owner can set a higher limit in the repository's settings. | Die Datei ist größer als die 10,0 GiB, die diese Installation erlaubt, wo ein Repository keine eigene Grenze setzt; sie wurde nicht gespeichert. Ein Maintainer oder Eigentümer kann in den Einstellungen des Repositorys eine höhere Grenze setzen. |
     | `spool_bytes` | The file is larger than all the space this installation has for one download in progress (20.0 GiB), so it is never stored. | Die Datei ist größer als der gesamte Platz, den diese Installation für einen laufenden Download hat (20,0 GiB); sie wird nie gespeichert. |
     | `staged_fill_bytes`, `staged_fill_parts_bytes` | The file is larger than the most this installation takes of one large download (…), so it is never stored. | Die Datei ist größer als das, was diese Installation von einem großen Download höchstens annimmt (…); sie wird nie gespeichert. |
     | `role_archive_bytes` | The role's archive is larger than the 256.0 MiB this installation fetches of one. | Das Archiv der Rolle ist größer als die 256,0 MiB, die diese Installation davon abruft. |
     | ending `nobody` | No setting raises this limit. | Keine Einstellung hebt diese Grenze an. |
     | ending `operator` | An operator can raise it as `storage.spool.max_bytes`. | Ein Betreiber kann sie als `storage.spool.max_bytes` anheben. |
     | no bound | A limit of Quader's own refused what the upstream sent, so it was not stored. The technical details name the limit. | Eine eigene Grenze von Quader hat abgelehnt, was der Upstream gesendet hat; es wurde nicht gespeichert. Die technischen Details nennen die Grenze. |

     A key with the generic sentence and a `raisedBy` gets the ending after it ("Quader refused what the upstream sent: … more
     than Quader's limit of …. No setting raises this limit."). The setting's name is set as a value, as a host is. The
     server's English sentence says the same three endings and never "101 times".
  9. **The stage names.** A refusal by a reader is at the step `parse` ("Reading what the upstream sent"): a marked bound of a
     fill gets it from `describe` already, and the row of `content_refused` in `codeRows` moves from `verify` to `parse`, with
     the answer's address, status and bytes as the link refusal has them. `upstream_content_type_blocked` stays at `verify`,
     where it is true. The engine's refusals of a size (artifact limit, spool, staged fills) stay at `body`.
  10. **Two things that follow from the class.** (a) `endsLimit` of `internal/remotecuration/queue/limit.go` takes a failure
      whose answer was a success (class `bound` or `upstream_invalid` with a status of 2xx) as an answer without a limit, as
      Q-CUR-172 words it: five formats' archive bounds move from `upstream_unexpected` or `integrity`, which end a hold, to
      `bound`, which did not. (b) The engine remembers a refusal of class `bound` at once (`noteRefusal`), where a refusal
      called the upstream's was remembered after the second transfer of the same bytes; that is intended and is said in the
      pages.
  11. **Not built here**, each with its place: the bounds of the document readers (a nesting depth, a MessagePack document,
      `ReadAll` and `Limit`, a Zstandard or xz window, Composer's entry, Alpine's index) are SRF-BOUNDKEYS-1's, which then only
      adds keys with their `raisedBy`; the class of a reader's rule (a name twice, a damaged archive) is SRF-REFUSEDDOC-1's; the
      ratio per file that refuses real packages is SRF-PUBRATIO-1's and SRF-RATIO-2's, pub's entries SRF-PUBENTRIES-1's; who
      raises each of the about sixty other keys, and sizes written as sizes in the generic sentence, are a find of their own
      (SRF-BOUNDWHO-1).
- **Decisions** (the development agent's: a Q- block on `remote-curation.md` under R-CUR-034 that also narrows H-4538, a note at
  Q-REPO-742 of `repositories-and-proxy.md`, the sentence list of R-UI-299):

  *How the screen learns that a bound of a reader was crossed*

  | Option | For | Against |
  |---|---|---|
  | (a) The bound's mark, set where the bound is crossed, found through every wrapper (**chosen**) | it is R-CUR-034's own rule, and H-4538 names "the mark set once in `untrusted`" as what closes it; no code a client reads changes; it repairs the seven formats that blame the upstream as well, since a mark outranks the wrapper's code [run: pub and Ansible by the decider, the others by the pre-assessment]; a format that uses the shared readers is right without doing anything; the numbers reach the screen | the widest list of files; twelve keys in four places each |
  | (b) A code of its own for a reader's bound | one code, one sentence; a script tells the causes apart by the code | a second mechanism beside the mark that exists for this; Conda, CRAN, NuGet, VS Code extensions, Go, Terraform and Alpine answer other codes, so each needs its code changed or a special case; no numbers; a new format can forget it |
  | (c) The screen picks a second sentence from the words of `detail` | web only | builds on the server's English text, which Q-CUR-169 and Q-CUR-330 (b) refuse; breaks without a failing build; side, step and class stay wrong |
  | (d) Only take the remedy out of the code's sentence | one sentence | the reader still does not learn which limit; the upstream is still blamed in seven formats; kept here as the fallback only |

  *When the screen names a remedy*

  | Option | For | Against |
  |---|---|---|
  | (a) Only where the bound says who raises it; the code alone reads neutral; the artifact limit is marked like every other limit (**chosen**) | a site nobody marked says too little, never something false, also the readers SRF-BOUNDKEYS-1 has not reached and a bound added later; the artifact limit's sentence gains the limit's value; one rule for every limit | takes back a clause of Q-REPO-742, a day old; two keys more; one unit test changes its assertion [run] |
  | (b) The code's sentence stays the artifact limit's; a census holds that every other raise carries a mark (the pre-assessment's) | Q-REPO-742 untouched | five sites wrap whatever bound a reader met (`rpm`, `cran`, `hex`, `pub`, `ansible`), which no census of sites can hold; `payload_too_large` shares the sentence and is never the artifact limit in a download; the false advice returns with the next unmarked bound |
  | (c) No remedy anywhere | nothing can be false | R-UI-299 asks for what helps; where a setting exists the sentence should name it |

  *What the sentence says helps where nobody can raise the limit*

  | Option | For | Against |
  |---|---|---|
  | (a) "No setting raises this limit." (**chosen**) | true; saves the search through the settings; `refusal` of `limit.go` says it so already ("which no setting raises"); "Not retried: every attempt would end the same" stands below it | names nobody to turn to |
  | (b) (a) and "An administrator can report the package to the Quader project." | names a next step | the owner has set no support channel for an installation's users; a sentence of every installation would point at the project's tracker |
  | (c) Nothing after the limit | shortest | the reader looks for a setting that does not exist, which is the find |

  *Which remotes and sites this package covers*

  | Option | For | Against |
  |---|---|---|
  | (a) Every remote: the shared archive readers, NuGet's and Alpine's own, the engine's limits, the documents' sites; one package (**chosen**) | "a decision at one format holds for every format" (the owner, 2026-11-19); the owner looks at the sentences once; the documents' sites are one line each with keys that exist | M instead of S; about 35 sites |
  | (b) The shared archive readers only, as reported | smallest | NuGet and Alpine keep blaming the upstream; an operator's limit reads the neutral sentence although its setting is known; a second UI package for the rest |
  | (c) Merged with SRF-BOUNDKEYS-1 | H-4538 closes whole | that package's marks meet the formats that read any mark as "more lines or versions than it takes" (`errs.BoundOf` in Cargo, RubyGems, Composer, pub, NuGet, CRAN's RDS): a question of its own |

  *How who raises a bound reaches the screen*

  | Option | For | Against |
  |---|---|---|
  | (a) Two members of the API's `bound`, from the key's entry in `bounds.go` or the mark (**chosen**) | one place states it for the server's sentence, a script and the screen; a mark can differ from its key (NuGet's settings); the screen words three endings once | the API's schema and the kept failure gain two members |
  | (b) A table in the screen, per key | no API change | the server's `raises` and the screen's table say the same thing twice; a key cannot differ by format |

  *The stage names*

  | Option | For | Against |
  |---|---|---|
  | (a) Corrected here: a reader's refusal is at `parse`, the engine's refusal of a size at `body` (**chosen**) | for a bound it comes with the mark; for `content_refused` it is one row; "Checking digest, size and media type" is false for a structure | the same table as SRF-REFUSEDDOC-1, so the two do not run side by side |
  | (b) Left to SRF-REFUSEDDOC-1 | one package less in `codeRows` | the reported wrong step stays; that package's subject is the class, not the step |

  **Chosen:** (a) in each.

  **Why:** the question "a code or a second sentence" has a third answer that the code already holds. R-CUR-034 says that a
  bound of Quader's carries its mark from where it is decided through every wrapper, the engine classes it `bound`, side Quader,
  whatever code the wrapper chose, and the screen words the key. Hex does so and reads right today. The shared readers do not,
  which is the gap H-4538, and the sentence the builder met is what that gap looks like on the screen. A code of its own would
  be a second way to say the same and would leave seven formats calling Quader's refusal the upstream's. The second decision is
  the one the pre-assessment did not take: as long as a code promises a remedy, every bound nobody marked inherits it, and five
  wrappers pass on whatever their reader met. Turned around, a missing mark costs a vague sentence and the technical details,
  never a wrong instruction. Marking the artifact limit for that is small and gives its sentence the number it lacked. What
  helps where nothing can be set is to say so: the reader stops searching, and the row already says that it is not retried. A
  pointer to the project is a support decision the owner has not taken, and the preview shows him the sentence. All of it is
  the development agent's: it follows R-CUR-034 and R-UI-299, changes no code a client reads and refuses no package more or
  less.

  **Checked in the code by the decider** (a scratch copy of `a27d7b8004`, which is the landing branch `fc16546f1d` with
  SRF-PUBWALK-1):
  - Read: `limitSentence` of `download-words.ts` words `upstream_item_too_large`, `payload_too_large` and `npm_too_large` with
    the one sentence; `failureSentence` prefers `boundSentence` where the failure has a bound; `boundSentence` has two keys with
    an ending of their own (`repository_document_bytes`, `installation_document_bytes`) and says nothing of a remedy for the
    others. The repository's settings form has the field "Largest file in bytes" (`limits.maxArtifactBytes`); it has none for
    `limits.maxMetadataBytes`.
  - Read: `describe` takes the class from a mark anywhere in the cause chain before it looks at the code, sets the step `parse`
    for a marked refusal after a success that no exchange carries, and drops the wrapper's words. `codeRows` has
    `content_refused` at `verify`; `failedStage` of `internal/api/v1/downloadstages.go` shows `verify` and `parse` as the stage
    "Verification" and `body` as "Transfer". `boundView` of `remote_downloads_api.go` is the one place the API's `bound` is
    made. `errs.Error.Bound` is read by `internal/proxy` alone, so a publish through the same readers answers as before.
  - Read: `admitBody` of `internal/proxy/fetch.go` asks the format (`AcceptResponse`) before it compares the announced length
    with its own limit. So a document announced above the format's bound gets the format's unmarked refusal, and one sent
    without a length gets the engine's marked one (`upstream_document_bytes`, "which no setting raises") for the same bound.
  - Read: every site of the table in point 7; `internal/config/nuget.go` (`max_entries` up to 1,000,000,
    `max_uncompressed_bytes` up to 1 TiB, `max_compression_ratio` and `max_nuspec_bytes` at most their defaults of 100 and
    1 MiB) and `internal/config/ansible.go` (`role_archive_max_bytes`, 256 MiB, up to 4 GiB); `BeyondSpoolError.Raise`; the
    limits of the shared readers (10,000 entries, 64 MiB read, 100:1, 1 MiB an entry, 2 GiB inflated, 16 MiB of names) and
    `Limits.Tighten`; the eight uses of `upstream_document_bytes`, all constants.
  - By run, as built: a pub archive of 4.3 KB with a file of zeros, one of 66.5 KB with 10,001 entries and an Ansible
    collection of 2.6 KB with a file of zeros each end `upstream_item_too_large`, class `bound`, side Quader, no bound; the
    detail names the entry.
  - By run, with the pre-assessment's prototype and three additions of mine (the entry kept in the mark, the artifact limit's
    two keys, the keys in the list): the same three carry `archive_ratio` 100 or `archive_entries` 10,000, and the detail ends
    "The reader stood at the entry "z.bin"." The real archive `flutter_pdfview` 1.3.2 (4,839,806 bytes, fetched once from the
    public registry and deleted) ends `archive_ratio`, and the detail names `example/assets/corrupted.pdf`.
  - By run, the unit tests of `errs`, `untrusted`, `proxy`, `remotecuration` and the formats pub, Ansible, Alpine, Go,
    Terraform, CRAN, Conda, VS Code extensions, NuGet, Hugging Face and Hex with that prototype: 79 packages pass, one test
    fails, as it must: `TestR_REPO_040_TheSmallestLimitOfADocumentAppliesAndIsNamed` asserts that an artifact's refusal carries
    no bound. The kit's check of changed bytes (check 28) passes in each of those formats.
  - From the pre-assessment's runs, not repeated: with the marks, CRAN, Conda, VS Code extensions, Go and Terraform end class
    `bound`, side Quader, step `parse` under their own codes; NuGet and Alpine are unchanged until their readers mark; a
    document announced as 1 TiB is unmarked in eight formats and marked in five.
  - Where the pre-assessment was wrong or is changed: it kept the code's sentence for the artifact limit and proposed a census
    of the raises, which cannot hold the five wrappers and overlooks that `payload_too_large` shares the sentence; its PyPI row
    (an over-long page as `upstream_error`) is the content type of its test answer, which `AcceptResponse` of PyPI refuses
    before any size (PyPI marks the size in `PrepareFill`); it read pub's row before the change, which is now run; it put what a
    reader holds in memory and what a pass inflates under one key, two bounds with numbers of 64 MiB and 2 GiB; its
    "separate find" (a reader's rule called another package) is the plan's SRF-REFUSEDDOC-1 already; it missed that Hex's
    sentence says "101 times" and that `endsLimit` leaves out `upstream_invalid` too. Confirmed of it: the trace, the stage
    names, the loss of the entry's name, NuGet's and Alpine's own readers, the operator's four limits.
  - Not checked by the decider: any download end to end through the queue, the database and an HTTP upstream; any screen (no
    render was made, the sentences are drafts); the marks in NuGet's and Alpine's readers and what the kit's check 28 says of
    Alpine with them; the integration areas; `internal/api/v1` and the web's tests with the prototype; how often real packages
    of formats other than pub cross a bound; whether a remembered refusal, answered without a request, keeps the step of the
    refusal it remembers.
- **Where:**
  - `internal/errs/bounds.go` (the keys, who raises each), `internal/errs/errs.go` (`Bound`, the options).
  - `internal/formats/untrusted/tar.go`, `zip.go`, `ar.go`, a small file with the refusals; `internal/formats/nuget/nupkg/`
    (`head.go`, `nupkg.go`, `scan.go`), `internal/formats/apk/apkfile/apkfile.go`.
  - `internal/proxy/limit.go`, `fetch.go`, `staged.go`, `staged_bound.go`, `failure.go` (`describe`, `codeRows`);
    `internal/remotecuration/contracts.go` (`FailureBound`), `sentence.go` (`raises`, the ratio's words),
    `queue/limit.go` (`endsLimit`); `internal/api/v1/remote_downloads_api.go` (`boundView`).
  - The sites of point 7 in the formats and in `internal/formathost/remote.go`, `internal/formatdata/rpm/remote_parse.go`.
  - `api/openapi.yaml` (`RemoteDownloadBound`, the enum `RemoteDownloadBoundKey`), then `make generate`.
  - `web/src/app/features/repositories/downloads/download-words.ts` and its spec; the German messages; `make web-i18n`.
  - `web/e2e/renders/downloads.ts`: rows for an archive's ratio, an archive's entries with NuGet's setting, the two artifact
    limits, the spool, a code without a bound, and `content_refused`; its existing row with `upstream_item_too_large` gets a
    bound.
  - `internal/errs/codes.go`: the catalogue text of `upstream_item_too_large` (every cause is named by the failure's bound).
- **Tests:** all unit, bytes to kilobytes; `make test` gains under 2 s, the web's unit tests under 1 s; no integration test,
  no client leg, nothing that grows with the number of formats beyond one row of a table.
  - `untrusted`: one table over every bound of tar, zip and ar, with the caller's limits lowered so that four entries or a few
    kilobytes cross them; each refusal carries its key, the limit, and the entry where one is known (ms). The same for `nupkg`
    and `apkfile`.
  - `proxy`: in `TestR_CUR_034_AFailureSaysWhoseItIs`, a reader's marked refusal under each wrapper's code
    (`upstream_item_too_large`, `upstream_package_mismatch`, `apk_identity_mismatch`, `upstream_error`) is `bound`, Quader,
    `parse`, "repeats", with `raisedBy`; `content_refused` is at `parse` with the answer's facts; the spool's and the staged
    fills' refusals carry their key at `body`. `TestR_REPO_040_…` asserts the artifact's two keys. One table over the remote
    formats that inspect an archive at a fill, one archive of a few kilobytes past the ratio each, through the format's own
    fill check: a new format adds one row (under 1 s; no archive of 10,001 entries).
  - A census in the style of `TestR_CUR_034_EveryBoundNamesAKeyOfTheList`: a raise of `upstream_item_too_large` in the code
    carries a mark or keeps a cause; every key of this package states who raises it.
  - `queue`: `endsLimit` for `bound` and `upstream_invalid` after a success, and not for a bound without an answer.
  - `api/v1`: `bound.raisedBy` and `bound.setting`; `TestR_CUR_034_TheBoundKeysOfTheAPIAreTheCodes` holds the enum.
  - vitest: each key's sentence in both forms of the ending; no code of `limitSentence` names a remedy without a bound; a key
    of a newer server reads without a name, as today.
- **What the builder proves with the real tool:** in the browser of its own UI instance, English and German. (1) A pub remote
  of a local stub that serves the real archive of `flutter_pdfview` 1.3.2 (fetched once from the public registry, deleted
  afterwards): a client's fetch of the archive is answered `502`, the tab Downloads shows the ratio's sentence with "No setting
  raises this limit.", the step "Reading what the upstream sent", "Not retried", and the technical details name
  `example/assets/corrupted.pdf`. (2) A file above a repository's `limits.maxArtifactBytes`: the sentence names the limit's
  value and the settings. (3) The renders of the tab Downloads (rows closed and opened) and of the top bar's downloads panel:
  English and German, light and dark, wide and narrow, judged against the checklist; the render checks stay clean.
- **Gate:** the builder greps `test/integration` and `web/e2e` for the old sentence and for assertions on a failure's class,
  step or bound, and runs the areas with a hit, at least `proxy`, `mirrorapi`, `upstream`, `pubremote`, `ansibleremote`,
  `huggingfaceremote` and `conventions`; `make generate-check`; `make web-test`, `make web-i18n-check`, `make ui-layout-test`;
  `make ui-renders` of the downloads screens. If the kit's check 28 refuses an Alpine fixture once `apkfile` marks, the builder
  reports it and does not bend the check.
- **Docs:**
  - Spec: `remote-curation.md` R-CUR-034 ("A bound is Quader's" gains who raises it; the status line; the Q- block with the
    tables and the runs), H-4538 narrowed to the document readers (depth, values of a MessagePack document, byte counts,
    windows); `repositories-and-proxy.md` Q-REPO-742 (the artifact's keys) and R-REPO-040; `api-and-ui.md` R-UI-299 (the
    sentences, "a remedy only where the bound names who raises it"); `formats/pub.md` H-5026 (its sentence about the tab
    Downloads goes), `formats/ansible.md` Q-ANS-178.
  - Developer: `formats.md` ("A bound of a remote's download carries a key": who raises it; a format whose archive limits are a
    setting says so at its mark), `proxy.md` (the paragraph that names the unmarked bounds), `remote-curation.md`,
    `test-cost.md` (the rows of the new tests).
  - Security: `remote-repositories.md` where it names how a refused fill is shown.
  - Manual: `reference/error-codes.md` through the catalogue; `operate/runbook.md` (the row of the spool: the sentence now
    names the setting); `formats/pub.md` and `formats/files-remote-and-virtual.md` where they describe the code.
  - Plan: the package's rows; SRF-BOUNDKEYS-1's row (it adds keys with `raisedBy`, the sentence form exists); `gaps-plan.md`
    GAP-41 (H-4538 is narrowed, not closed).
- **Depends on / collides with:** after SRF-PUBWALK-1 (`refusedArchive` of pub, the catalogue text of the code) and after
  SRF-GEMREFUSED-1 (`untrusted/tar.go`), both landed. Before SRF-BOUNDKEYS-1, and never beside it: the same list of keys, enum,
  words and German messages, and it builds on `raisedBy`. Not beside SRF-REFUSEDDOC-1 and SRF-REFUSALKIND-1 (`codeRows` and
  `describe` of `failure.go`, the download words) nor beside SRF-RATIO-2 and SRF-PUBENTRIES-1 where they touch
  `untrusted/tar.go` or a test that names the ratio's refusal; either order. SRF-BUSYTEXT-1 adds a sentence elsewhere in
  `download-words.ts`: the later one rebases and runs `make web-i18n` again. `api/openapi.yaml`, `internal/errs/bounds.go` and
  `messages.de.xlf` are touched by several packages: the later landing rebases.
- **What a user or administrator notices:** a download that Quader refused at a limit of its own says on the tab Downloads, in
  the top bar's panel, on the tab Upstream and in a mirror's failed packages which limit it was, in plain words, and who can
  raise it: nobody, an operator with the setting's name, or a Maintainer or Owner in the repository's settings. The sentence
  about raising the repository's limit appears only where that limit was the cause, and then with its value. For an archive
  Quader's reader refused, Conda, CRAN, NuGet, VS Code extension, Go, Terraform and Alpine remotes no longer say that the
  upstream sent another package or broke the protocol. The step reads "Reading what the upstream sent", and the technical
  details name the file in the archive. The API's `bound` has `raisedBy` and `setting`. What is refused, and every code a
  client reads, stays as it is.
- **For the owner:** nothing to decide before the build. It is a UI change: the preview with the renders of the sentences in
  both languages goes to him before it lands, and it lands on his "freigeben". Left out on purpose, and his to add at the
  preview if he wants it: a sentence that tells an administrator whom to report such a package to.
