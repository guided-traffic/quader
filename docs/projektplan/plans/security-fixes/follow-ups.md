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
[signatures.md](../../../spec/signatures.md); SRF-RATIO-2 in Q-ARCH-4300 of [architecture.md](../../../spec/architecture.md) and
Q-NPM-3460 of [npm.md](../../../spec/formats/npm.md); SRF-LONGPATH-1 in Q-GENERIC-53 of
[generic.md](../../../spec/formats/generic.md) and Q-STOR-870 of [storage.md](../../../spec/storage.md).

The commits the frames name (`8b107a9332` SRF-TARLINK-1, `a8e674d2e6` SRL-BASTIONBODY-1, `1909eef0bf` SRF-TFSYMLINK-1,
`a6f5e595a8` SRF-GEMREFUSED-1, `a27d7b8004` SRF-PUBWALK-1) are the builders' own; these packages landed the same day, as did
what the frames call the branch `landing-sr`, so "built, not on `main`" is out of date and every package below starts from
`main`. "The decider" is the agent that decided, "the pre-assessment" the one that read first.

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
  pointer to the project is a support decision the owner has not taken. All of it is the development agent's: it follows
  R-CUR-034 and R-UI-299, changes no code a client reads and refuses no package more or less.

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
- **For the owner:** nothing to decide before the build. It is a UI change: the sentences are rendered in both languages and
  looked at before it lands, and it does not wait for him (his word of 2026-12-24, in the plan). Left out on purpose, and his to
  add if he wants it: a sentence that tells an administrator whom to report such a package to.
