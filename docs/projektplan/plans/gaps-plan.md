# Item 9 · The open H gaps, planned as one effort

**State (2026-12-26): planned on 2026-12-21; five of its 89 packages have landed, GAP-48 with chain 71 ("Ja, GAP-48 ist
freigegeben"), GAP-49 with chain 30, GAP-23 with chain 31 and GAP-50 and GAP-39 with chain 33, which also landed the parts
GAP-22a, GAP-51a and GAP-18b; chain 34 lands the parts GAP-51c, GAP-21a and GAP-21c. The triage of 2026-12-26 [added
eight](#the-30-headings-triaged-on-2026-12-26), GAP-90 to GAP-97, so 92 packages are left, about 168 builder-days [I]. The owner
released them into the current fix run on 2026-12-25** ("Ist hiermit teil der aktuellen Session. Plan das also in den aktuellen
fix lauf mit ein.", [step 4](#continue-in-a-separate-session)); 90 are to build, since GAP-47 and GAP-96 go into packages of
[the fix run](security-fixes-plan.md). GAP-14 is in work, GAP-90 is built and held for an addendum, and GAP-21b, GAP-4a, GAP-73a
and GAP-18a are decided and wait for a builder. A planner took the count again on 2026-12-25 (step 5) and placed them [beside
the run's other packages](#read-against-main-on-2026-12-25). The 1,410 open `H-…` headings of `05ce724f4` are triaged and
consolidated: 1,045 ACCEPT, 215 CLOSE, 90 DORMANT, 36 DUP, 10 STALE, 9 OWNER, 5 PLANNED. 89 packages of 173.5 builder-days [I]
(80 code packages of 163.5 days, 9 documentation packages of 10 days), **one question for the owner** (the parked items,
[question 1](#questions-for-the-owner)). Once every package has landed about 935 headings remain [I]: the 829 accepted limits
that stay, the 90 dormant gaps, the 9 parked OWNER rows and 8 headings of other verdicts narrowed to their rest.

The owner, 2026-12-21: "Starte die Planung für die H-Lücken", and the same hour: "Das Ergebnis der H-Lücken muss unbedingt in einer
seperaten Datei dokumentiert werden, damit es in einer seperaten Session weiter bearbeitet weren kann." This file and the folder
[gaps-triage/](gaps-triage/) are that record: a session that starts here needs nothing from the session that wrote them. Item 9 of
[open.md](../open.md) points here; its origin is the owner's decision of 2026-12-17
([decisions.md](../decisions.md#2026-12-17--two-gaps-of-the-cargo-remote-now-every-other-gap-later-as-one-effort-after-the-new-registries)).

## Continue in a separate session

1. Read [CLAUDE.md](../../../CLAUDE.md), [rules.md](../rules.md) and this file whole. The triage files are read per package, not
   whole: a package's brief takes its section below and the triage rows of its gaps (their evidence carries the `file:line`).
2. The state line above says where the work stands. Since 2026-12-25 every package is released (step 4), and none waits for a
   discussion of its own. They are built in the order of [the current run](#read-against-main-on-2026-12-25), at most four
   builders at a time, by the rules of [rules.md](../rules.md) (briefs, landing, gate). A package may start once the packages it
   depends on have landed, and never beside a package of its "Not at once with" column (they change the same files). A package's
   **First step**, where it has one, settles a point the triage left open before its change is written; if the point turns out
   otherwise, the builder reports it and the package is re-cut here first.
3. A package that lands deletes its row and its section here, the closed gaps' headings on their spec and security pages, the links
   to them (`grep -rn 'H-<n>' docs/`), and their rows in the triage files, in the same change. A narrowed heading is rewritten to
   its rest, keeps its number, and keeps its row with a note. What a package changes in behaviour updates `docs/` and
   `docs/manual/` in the same change.
4. **The 88 packages are released into the current fix run** (the owner, 2026-12-25: "Ist hiermit teil der aktuellen Session.
   Plan das also in den aktuellen fix lauf mit ein. Wir wollen uns die ganze nächste Woche um die Fixes kümmern.",
   [decisions.md](../decisions.md#2026-12-25--the-88-packages-of-the-gaps-plan-belong-to-the-current-fix-run)). They are planned
   into [the order of that run](security-fixes-plan.md#the-order-of-the-follow-ups), [lane by
   lane](#read-against-main-on-2026-12-25), and at most four builders work at once, as before. No package waits for a discussion
   of its own any more. What only he can decide is still put to him, one question at a time: the parked OWNER rows and the
   [question on the parked items](#questions-for-the-owner). What a package changes is shown to him as the finds on the way are.
   Until that day another rule held (the owner, 2026-12-21: "Punkt 9: Jede der 89 Lücken muss mit mir leider einzeln besprochen
   werden. Aber nicht jetzt. Bitte dokumentiere alles und fahre mit deinen anderen Aufgaben fort."): each package was to be
   discussed with him before it was built.
5. Before the first package, and again before the documentation packages, the [count](#count) is taken again on `main`. A heading
   added since `05ce724f4` is triaged with the columns of [gaps-triage/README.md](gaps-triage/README.md) into its group's file and
   planned here; a heading that went has its row deleted.
6. [SECURITY_REPORT.md](../SECURITY_REPORT.md) (on `main` since `fa7f1a7dd`), the security review of
   2026-12-21, is a separate effort: its findings are not folded into this plan, and this plan does not change it.

## Count

On `05ce724f4` (main of 2026-12-21) the spec and security pages hold **1,410** open `H-…` headings: 775 on spec pages, 635 on
security pages, 311 numbered H-4000 and above (75 on 2026-12-17). On 2026-12-17 there were 1,177. Counted as every line
`^#{2,4} H-[0-9]+` outside code fences in `docs/spec/**` and `docs/security/**` [V]; each number occurs once [V], and the six
triage files hold exactly one row for each of the 1,410 [V].

On `306fe391d` (main when this plan was written, four commits after `05ce724f4`) the count is the same: no heading added, none
removed, none retitled [V] ([changes](#changes-since-05ce724f4)).

## Read against main on 2026-12-25

A planner read this plan against `main` (`432039f96f`) and against the files of every bundle and package of [the fix
run](security-fixes-plan.md#the-order-of-the-follow-ups). Nothing was built or tested for it; hours are estimates [I].

**The count:** 1,527 open headings, 847 on spec pages and 680 on security pages, against 1,410 at the triage. 139 were added and
22 are gone. 58 of the added stand in [the changes](#changes-since-05ce724f4) already; 81 have no triage row. The planner
proposes 24 of them PLANNED, 19 ACCEPT, 7 DORMANT and 1 CLOSE (H-4987); the other 30 [were triaged on
2026-12-26](#the-30-headings-triaged-on-2026-12-26). Chain 29 removes H-4917 and H-5059 and adds H-5081, H-5082, H-5083 and
H-5085; chain 30 removes H-4283, H-4304, H-4775 and H-5055, narrows H-3304 and adds H-5086 and H-5089; chain 31 removes H-4066,
H-4067, H-4069, H-4937 and H-5020 and adds H-5091; chain 32 removes H-5086, narrows H-4199, rewrites H-3048 and adds H-5094 and
H-5096, which left 1,524 open headings; chain 33 removes H-650, H-1178, H-3761, H-4029, H-4053 and H-5054, narrows or rewrites
H-67, H-1177, H-1180, H-4354, H-4393 and H-5024, and adds H-5098 and H-5099, which left 1,520; chain 34 removes H-4014, H-4159,
H-4162 and H-4163, extends H-4120, rewrites H-5018 and adds H-5101, which leaves 1,517.

**The packages:** other work has finished none of them. GAP-47 is taken over by SRF-RANGEWAIT-1. Nine are narrower than their
sections say (GAP-2, GAP-3, GAP-10, GAP-33, GAP-35, GAP-37, GAP-41, GAP-55 and GAP-77), 78 are unchanged. 87 are to build: 38 of
size S, 38 M and 11 L. The large ones (GAP-1, GAP-4, GAP-17, GAP-21, GAP-22, GAP-51, GAP-60, GAP-67, GAP-71, GAP-72 and GAP-73)
are cut into 23 parts, so there are 99 builds. The decisions of 2026-12-26 made two packages of GAP-18, of which GAP-18b has
landed, and a third part of GAP-21, of which only GAP-21b is left. Decided packages of the run take single gaps over:
SRF-LOGINNAMES-1 H-2720 from GAP-10, the bundles FAILWORDS and BOUNDWORDS H-4538 from GAP-41, SRF-RPMBUILDSTREAM-1 and
SRF-VIRTSHARED-1 H-4017 and H-4137 from GAP-55. SRF-FORMATCACHE-1 comes before GAP-53, GAP-54, GAP-60, GAP-20 and GAP-45.

**The time** [I]; no package of this plan had been built when it was read, so the first few show whether it holds. GAP-49,
planned with 1.5 builder-days, took one builder about an hour, without its part on H-4199, which SRF-UPSTREAMPACE-1 took. The
run without this plan: 87 items, 107 builder hours, 47 hours by the clock. With it: 186 items, 276 hours, 95 hours by the clock,
or 135 if everything takes half as long again. So these packages add about 2.0 to 3.4 days, and the whole run ends after about
4.0 to 5.6 days if it goes on through the nights. What limits it is the number of builders, not the landing.

**The lanes.** Packages that change the same files follow one another; the fourteen lanes run beside each other. The order in a
lane, with this plan's packages alone:

| Lane | Order |
|---|---|
| CI and tests | GAP-38, GAP-65, GAP-64, GAP-80 |
| Malware, models, images, advisories | GAP-90, GAP-26, GAP-27, GAP-29, GAP-16, GAP-30, GAP-46, GAP-28, GAP-43, GAP-77, GAP-72a, GAP-68 |
| Single formats (only the packages of one format follow each other) | GAP-17a, GAP-14, GAP-18a, GAP-17b, GAP-19, GAP-58, GAP-62, GAP-44, GAP-35, GAP-13, GAP-75, GAP-72b, GAP-71b, GAP-79, GAP-93 |
| The shared readers of archives | GAP-24 (after GAP-90), GAP-22b, GAP-25, GAP-92 |
| Sign-in, endpoints, limits | GAP-10, GAP-33, GAP-9, GAP-45 |
| Alpine | GAP-15, GAP-20, GAP-52, GAP-55, GAP-78 |
| RubyGems, npm, Maven, pub | GAP-3, GAP-59, GAP-61, GAP-73a, GAP-73b |
| Screens (only the packages of one screen follow each other) | GAP-32, GAP-40, GAP-67a, GAP-69, GAP-70, GAP-66, GAP-71a, GAP-67b, GAP-97 |
| Bastion | GAP-7, GAP-34, GAP-5, GAP-4a, GAP-4b, GAP-8, GAP-57, GAP-42, GAP-63 |
| RPM and Debian | GAP-21b, GAP-41, GAP-2, GAP-31, GAP-56, GAP-76, GAP-74; GAP-94 in any free slot |
| Conda and CRAN | GAP-51b, GAP-36, GAP-53, GAP-60b, GAP-95, GAP-60a, GAP-54; GAP-96, inside SRF-FORMATCACHE-1 |
| Downloads from a remote | GAP-47, inside SRF-RANGEWAIT-1 |
| Restore, storage, files | GAP-37, GAP-12, GAP-6, GAP-1a, GAP-11, GAP-1b; GAP-91 after the bundle CLAIMS |
| Documentation | GAP-81 to GAP-89 |

**Free to start, no two of them share a file:** GAP-7 (a migration, and the Bastion's interface), GAP-37, GAP-10, GAP-36,
GAP-41, GAP-35, GAP-74, GAP-12 and GAP-67a. GAP-90, which lets something real through, comes before them; it is built, and its
addendum is in work. The others start as soon as what they wait for stands in an assembled chain: GAP-51b after the bundle
CONDA, and GAP-22b after the bundle FAILWORDS and GAP-24.

**Decided by the deciding agent on 2026-12-26:** GAP-90 and GAP-14, in work, and GAP-21b, GAP-4a, GAP-73a and GAP-18a, which
wait for a builder, GAP-18a and GAP-21b also for the owner's answer to the first question below. What each builds, and what the
plan had otherwise, stands in its section. **Left to decide:** GAP-53, once SRF-FORMATCACHE-1 has landed (GAP-54 follows its
answer).

**For the owner, one at a time.** Only the first holds anything back: one measurement of GAP-64, GAP-18a and GAP-21b.

| Question | Recommended |
|---|---|
| Whether a measurement at public registries may name a contact address, and which (the question of SRF-MAVENENTRIES-1, open in [open.md](../open.md#4--waiting-for-the-owner)) | yes, with an address he names |
| H-2170: a Debian package's page says that it runs scripts at installation | yes, with the scripts' text |
| H-891: the shared documentation fragments of an Ansible collection | merge those of collections the installation holds, name the others |
| H-2120 and H-2141: a role's page shows its platforms, its licence and its entry points | leave it parked |
| H-2183: an upload of an Ansible collection is checked as Galaxy's own import checks it | leave it parked |
| H-35: a cached NuGet package is compared with a digest of its upstream | leave it parked |
| H-22: a change of permissions needs a second person | leave it parked |

No questions any more: H-46 (signed backups, built by the security fixes) and H-746 (landed). Eleven parked headings are not
asked and come back when he names one: H-1, H-2, H-803, H-810, H-821, H-1188, H-1189, H-1192, H-1215, H-2081 and H-2200.

### The 30 headings triaged on 2026-12-26

One reader read the 30 headings that had no row on `main` (`3787abe478`); nothing was built or run for it. All of them stand: 9
CLOSE, 5 PLANNED, two of them in part, and 16 ACCEPT. No question for the owner came of them. Of the three that were to come
first because they name something real that Quader refuses, H-4871 gets a package, H-4986 is shown by the connection test, and
H-4973 stays as Q-GEMS-60 decided it: no real gem is known to be refused.

| Heading | Verdict | What follows |
|---|---|---|
| [H-4871](../../security/malware-scanning.md#h-4871--a-large-pytorch-archive-that-holds-more-than-torchsave-writes-stays-unscannable) | CLOSE | GAP-90, built, its addendum in work |
| [H-4969](../../spec/vulnerability-scanning.md#h-4969--a-debian-or-alpine-name-is-not-evaluated-again-when-a-claim-changes) | CLOSE | GAP-91 |
| [H-4988](../../spec/architecture.md#h-4988--a-link-whose-target-passes-through-another-link-is-admitted) | CLOSE | GAP-92 |
| [H-5007](../../spec/architecture.md#h-5007--a-record-of-a-pax-header-that-go-passes-over-is-not-judged) | CLOSE | GAP-92 |
| [H-5033](../../security/nuget-publish.md#h-5033--a-symbol-key-is-not-bound-to-the-package-whose-assembly-it-names) | CLOSE | GAP-93 |
| [H-5010](../../security/deb-index.md#h-5010--a-reader-can-hold-a-request-while-a-units-build-is-outstanding) | CLOSE | GAP-94 |
| [H-4955](../../spec/formats/conda.md#h-4955--a-member-quader-does-not-check-can-keep-pixi-from-a-package) | CLOSE | GAP-95 |
| [H-5015](../../spec/formats/conda.md#h-5015--classic-indexes-past-a-replicas-bounds-are-read-again) | CLOSE | its first part GAP-96; the second is dormant |
| [H-5025](../../security/file-links.md#h-5025--the-links-of-a-repository-are-not-counted-and-its-list-shows-the-newest-1000) | CLOSE | the list GAP-97; the missing bound is accepted |
| [H-4815](../../security/api-edge.md#h-4815--a-process-without-client-endpoints-has-no-memory-guard) | PLANNED | SRF-MEM-2 |
| [H-4886](../../security/bastion.md#h-4886--a-bastion-token-can-hold-a-replicas-work-memory-with-slow-reads-of-its-catalogue) | PLANNED | SRF-CATSLOW-1 |
| [H-4983](../../security/connected-accounts.md#h-4983--a-link-in-a-text-a-publisher-wrote-starts-a-connect-from-quaders-own-page) | PLANNED | SRF-READMEAUTH-1 |
| [H-4986](../../spec/formats/rpm.md#h-4986--a-repository-whose-metadata-name-another-server-is-not-served) | PLANNED in part | SRF-RPMSTAGE-1 shows it in the connection test; the rest is accepted |
| [H-4805](../../spec/architecture.md#h-4805--no-check-finds-a-write-that-hands-the-database-foreign-text-as-it-came) | PLANNED in part | SRF-TEXT-3; the rest is accepted |
| [H-4776](../../security/malware-scanning.md#h-4776--a-burst-of-files-that-need-much-memory-holds-up-the-checks-behind-them), [H-4852](../../security/image-scanning.md#h-4852--a-runtime-that-reads-a-layer-by-a-second-description-or-with-another-reader-runs-what-the-scan-did-not-read), [H-4973](../../spec/formats/rubygems.md#h-4973--a-gem-whose-name-ends-in-a-version-and-a-platform-is-neither-stored-nor-proxied), [H-4981](../../security/command-line-login.md#h-4981--an-approval-given-while-the-approvers-credentials-are-withdrawn-still-mints-its-token), [H-5002](../../spec/formats/rpm.md#h-5002--a-form-of-primary-stored-while-no-snapshot-held-it-is-served-as-stored), [H-5017](../../spec/formats/huggingface.md#h-5017--a-small-shard-can-make-a-replica-write-a-file-of-the-largest-size), [H-5027](../../security/search.md#h-5027--a-long-path-glob-still-costs-up-to-ninety-times-a-usual-one), [H-5035](../../security/data-and-secret-flow.md#h-5035--the-helm-push-plugin-and-four-charts-of-the-dev-profile-are-fetched-without-a-digest-of-the-repositorys-own), [H-5037](../../spec/ci-federation.md#h-5037--an-issuer-created-again-has-forgotten-the-id-tokens-it-exchanged), [H-5045](../../security/repository-model.md#h-5045--a-name-first-published-at-the-bound-of-the-automatic-claims-is-not-claimed), [H-5047](../../security/agent.md#h-5047--what-a-turn-holds-in-memory-is-bounded-and-not-charged-to-the-replicas-memory-guard), [H-5049](../../security/file-transfer.md#h-5049--a-version-copied-out-of-an-npm-cargo-or-composer-remote-keeps-the-facts-its-upstream-stated), [H-5052](../../security/api-edge.md#h-5052--a-replay-does-not-ask-again-what-the-operation-asked-inside-its-change), [H-5060](../../spec/formats/ansible.md#h-5060--an-import-task-read-through-a-virtual-repository-asks-no-read-on-the-deployment-target), [H-5064](../../security/audit.md#h-5064--a-download-that-leaves-out-the-first-byte-or-is-cut-writes-no-download-event), [H-5065](../../security/remote-curation.md#h-5065--a-file-whose-name-does-not-carry-its-version-still-tells-a-reader-who-may-not-fill-whether-it-is-stored) | ACCEPT | they stay, each as a limit its page or a decision gives the reason for |

The nine CLOSE headings make eight packages, [GAP-90 to GAP-97](#f--from-the-triage-of-2026-12-26), in this order. Their sizes
are the reader's estimates, that of GAP-90 its decision's. None adds a leg, a set or a cost that grows with the number of
formats.

## Triage

Six read-only triagers read one group of pages each at `05ce724f4` and decided every heading: STALE (the code already closes it),
CLOSE (it needs code), PLANNED (an open package of another plan closes it), ACCEPT (a limit worth keeping), DORMANT (it cannot
happen today; the trigger is named), DUP (another heading names the same mechanism) or OWNER (only the owner can decide it). Every
STALE row and every CLOSE row of class security or data carries the `file:line` that shows it [V]. Every file's header says that
all its headings were read [V]. The counts below are after the consolidation; each file's corrected rows say so in their evidence.

| Group | Pages | Headings | Triage file, after the consolidation |
|---|---|---|---|
| G1 | Access edges: the bastion, CI federation, Terraform, delegated administration, SCIM | 222 | [G1.md](gaps-triage/G1.md): 172 ACCEPT, 30 CLOSE, 10 DORMANT, 8 DUP, 2 STALE; H-385 narrowed instead of deleted |
| G2 | Supply chain: malware and vulnerability scanning, signatures, curation | 205 | [G2.md](gaps-triage/G2.md): 165 ACCEPT, 24 CLOSE, 6 DORMANT, 7 DUP, 2 STALE, 1 PLANNED; H-1178 closes with G3's H-67 |
| G3 | Platform core: data, secrets, storage, transport, identity, authorization | 201 | [G3.md](gaps-triage/G3.md): 144 ACCEPT, 22 CLOSE, 24 DORMANT, 6 DUP, 3 STALE, 2 OWNER; H-67 DORMANT → CLOSE, H-567 ACCEPT → STALE |
| G4 | Platform features and surfaces: API and UI, endpoints, downloads, links, uploads, search, usage, the agent, repositories and proxy, operations, HA | 260 | [G4.md](gaps-triage/G4.md): 199 ACCEPT, 35 CLOSE, 24 DORMANT, 1 DUP, 1 STALE; H-4010 ACCEPT → STALE |
| G5 | Formats built before 2026-12-17 (Ansible, Debian, generic, Go, Helm, Hugging Face, Maven, npm, NuGet, OCI, Ollama, pub, PyPI, Terraform registry) and their security pages | 285 | [G5.md](gaps-triage/G5.md): 223 ACCEPT, 35 CLOSE, 10 DORMANT, 10 DUP, 7 OWNER; H-4475 OWNER → ACCEPT (the owner's Option B) |
| G6 | Formats of 2026-12-17 onward (Alpine, Cargo, Composer, Conan, Conda, CRAN, Hex, RPM, RubyGems, editor extensions) | 237 | [G6.md](gaps-triage/G6.md): 142 ACCEPT, 69 CLOSE, 16 DORMANT, 4 DUP, 2 STALE, 4 PLANNED; H-4459 OWNER → PLANNED (HEX-6); read while CRAN, the editor extensions and Hex are still being built |
| **All** | | **1,410** | 1,045 ACCEPT, 215 CLOSE, 90 DORMANT, 36 DUP, 10 STALE, 9 OWNER, 5 PLANNED |

**How the groups were reconciled.** Where two groups read one mechanism differently, the reading the code supports holds [V unless
marked]:

- **H-67 (G3, DORMANT) and H-1178 (G2, CLOSE)** are the same TLS handshake without a revocation list
  (`internal/httpserver/tls.go`; `client_ca_file` in `internal/config/endpoints.go:83-98`). G2 reads it as live once a client CA
  is configured, G3 as dormant by default; a configurable switch an operator sets is live by the rule every group applied, so
  both were CLOSE, in one package, GAP-39, which landed with chain 33: H-1178 is closed and H-67 narrowed.
- **H-385 (G1, CLOSE)** would have been deleted; its own row keeps two cases with the revalidation period, and a person's removal is
  journaled but yields no feed entry (`internal/bastionmain/feed.go:94`). [GAP-8](#gap-8--bastion-feed-block) narrows it; H-1380 (G1)
  and H-2484 (G3), its duplicates, go into its rest ([GAP-82](#gap-82--duplicates-merged)).
- **H-4459 (G6, OWNER)** rested on "their pipelines publish with a Quader token today". The generic exchange R-CI-007
  (`docs/spec/ci-federation.md`, `internal/ci/exchange.go`) already trades a pipeline's OIDC token for a short-lived Quader token
  for every format, and npm's own exchange R-NPM-022 is built; what is open is a client's own exchange. Decided below, no question.
- **Duplicates across groups** (15 of the 36) go into the other group's heading, whose verdict holds: H-4033 (G6) is H-569's case
  (G3) and goes with [GAP-1](#gap-1--restore-narrowings); H-2484 (G3) joins H-385 (G1); H-4049 (G6) is Helm's H-3303 (G5), H-4435
  (G6) the platform's H-311 (G2), H-4164 (G2) Alpine's H-4025 (G6); H-585, H-606, H-629 and H-3203 (G5) were the journal's H-553 (G3) and ended with chain 82;
  [GAP-82](#gap-82--duplicates-merged) lists every pair. Within G5, H-3204 (Ollama) was H-644's case; both ended
  with chain 79; H-4448 (G6) stays with VSX-11 of its own plan.
- **H-555 (G3, DUP)** is a duplicate only in its part (1), which is H-46; its parts (2) and (3) stay as an accepted limit. It is
  narrowed, not deleted.
- **No heading was left undecided.** The OWNER rows the brief of 2026-12-21 settled are written as decided: H-4475 (the owner's
  Option B) and H-4480 (Option A, DL-WHY-8); the rest are the parked items of the one question.

The six files proposed 82 candidate packages of about 161 builder-days [I]. This plan keeps their substance and cuts them again
so that each is one to three builder-days, owns its files, and comes in the order below.

## Decided by the development agent

Decided by the owner's rules, without a question to him; each can be revised by the development agent if the code shows otherwise.

| Question | Decision | Why |
|---|---|---|
| Which accepted limits stay under their heading, and which move into the normative text? | Every accepted limit on a security page stays. On a spec page, one of class security, data, availability or test stays; one of class ux, correctness, ops or doc becomes a sentence of the requirement it limits or of the page's `## Deferred`, and its heading goes (217 headings, [GAP-83](#gap-83--limits-access-and-core) to [GAP-89](#gap-89--limits-formats-in-build)). The parked items and H-4475 stay as they are. | The spec's rule puts "security-relevant gaps that stay open" under `What this does not cover` (`docs/spec/README.md:463-468` [V]): a decided behaviour that carries no risk is a requirement's sentence. A security page lists every open gap of its mechanism (`docs/security/README.md:21-27` [V]). The parked items are "kept with a line in the docs" by the owner's choice (open.md); H-4475 stays by his Option B. |
| Trusted publishing beyond npm (G6's question on H-4459 and H-4448) | A client's own OIDC exchange is built over `internal/ci` as npm's R-NPM-022 is: Mix's in HEX-6, ovsx's in VSX-11; every other format's pipeline uses the generic exchange R-CI-007. H-4459 becomes PLANNED (HEX-6); H-4448 stays with VSX-11. The development agent puts this into the briefs of HEX-6 and VSX-11. | The triager's own recommendation (b). Its premise was narrower than the code: R-CI-007 already gives every pipeline a short-lived token (`internal/ci/exchange.go` [V]), so no long-lived token is forced on any format, and what is open is only a client's own endpoint. A decision at one format holds for every format ([rules.md](../rules.md#5--decisions-and-the-owners-answers)). |
| H-67 (G3, dormant) and H-1178 (G2, live): one verdict | Both CLOSE in GAP-39, landed with chain 33: one CRL file beside each client CA bundle, read and reloaded with it, a listed serial refused in the handshake. | The same handshake and the same missing check (`internal/httpserver/tls.go` [V]); live once an operator sets a client CA, which every group counts as live. |
| What a restore's replay does with a setting tightened after the snapshot (H-569) and an upstream key removed after it (H-4033) | A tightened setting disables the repository for an administrator's review; a removed upstream key is re-applied, for every format, by Debian's pattern ([GAP-1](#gap-1--restore-narrowings)). | Disabling for review is what the replay already does where a re-application could widen (`internal/repository/narrowed.go:26-49` [V]); a key list is exact and only narrows, so Debian already re-applies it (`internal/repository/journal_replay.go:955-964` [V]). |
| Where the Bastion's mandatory signing key (H-1318) and the dev store's identities (G3-P5) go | H-1318 joined [GAP-4](#gap-4--bastion-keys), and stays open by the decision of 2026-12-26; the dev store's identities are a package of their own ([GAP-38](#gap-38--dev-store-identities)). | H-1318 is the same key in the same values file as H-460 (`deploy/helm/quader-bastion/values.yaml:183-187` [V]); the dev store touches other files, so it can run beside it. |
| Is H-385 closed by feeding the automatic block? | No: narrowed ([GAP-8](#gap-8--bastion-feed-block)); H-1380 and H-2484 go into its rest ([GAP-82](#gap-82--duplicates-merged)). | A person's removal is journaled but yields no feed entry (`internal/bastionmain/feed.go:94` [V]); an upstream removal and a member removal stay with the revalidation period, as G1's row says. |
| H-93: the default of the local administrator's sign-in | The binary's default of `auth.break_glass.enabled` becomes `false`, and `true` without `password_file` refuses the start; Q-AUTH-33 is revised in the same change ([GAP-9](#gap-9--sessions-and-local-sign-in)). | Q-AUTH-33 is a decision of the development agent (`docs/spec/identity-and-authentication.md`), not the owner's; the chart already renders `false` without its Secret (`deploy/helm/quader/values.yaml:812` [V]); R-AUTH-014 as written and "simple by default" agree. |
| Do the other searches get the ladder (H-2613) and an edit-distance rung (H-2614)? | Yes, CLOSE in [GAP-67](#gap-67--search-ladder); H-2616 (eight similar words) stays accepted. | The owner's bar of 2026-12-06 ("die best mögliche Suche") holds for every search (G4's rows); the edit-distance rung is measured once at 1,000,000 files before it lands, as a measurement and not a test. |
| H-2060, H-4010 and H-567: keep or delete? | Delete ([GAP-81](#gap-81--stale-and-wrong-texts)). | H-2060: the code redacts (`internal/observability/redact.go:108-116` [V]); what its text keeps is about the owner's installation, not the product. H-4010: a one-time step of an update, and the pre-alpha rule builds no migration path. H-567: tested once at the cheapest tier, as CLAUDE.md asks; G3's own row says the heading can go. |
| Do H-2927 (a follower waits without a byte) and H-2928 (a range waits for the whole) go together? | H-2927 CLOSE ([GAP-47](#gap-47--followers-stream)); H-2928 stays accepted. | Streaming the leader's spool keeps its last bytes held to verification, as the leader's client gets them; a range would hand out bytes before the whole is verified, which R-REPO-078 forbids on purpose (G4's rows). |
| CRAN, the editor extensions and Hex are still being built: whose are their gaps? | A gap that an open package of their plan closes stays PLANNED there (H-4518 VSX-7, H-4519 VSX-6, H-4533 HEX-8, H-4459 HEX-6). The packages here that touch those formats wait for the named packages ([GAP-35](#gap-35--vsx-remote-trust), [GAP-36](#gap-36--cran-signatures), [GAP-57](#gap-57--bastion-pairs-and-shapes), [GAP-62](#gap-62--vsx-reads), [GAP-54](#gap-54--kept-rendering-cran-gems), [GAP-55](#gap-55--memory-guard-reads)); their accepted limits move last ([GAP-89](#gap-89--limits-formats-in-build)). | Two plans that change the same files at once conflict at landing; their plans' packages were cut first (the brief of 2026-12-21). |
| Where the fuzzing of the formats' readers runs (H-4154 and the like gaps of RPM, Conda and the editor extensions) | One job of the existing nightly workflow (`performance.yml`, scheduled `17 2 * * *` [V]) with a fixed total budget, rotating over every format's `Fuzz*` targets ([GAP-65](#gap-65--nightly-fuzz)). | A format adds a constant and no leg (CLAUDE.md "Tests stay runnable"); a fixed budget costs the same with 25 formats. |
| How a duplicate goes | The duplicate heading goes, a sentence only it held joins the heading it duplicates, and every link is pointed there ([GAP-82](#gap-82--duplicates-merged)). H-555 is narrowed instead: its part (1) is H-46, its parts (2) and (3) stay. | One mechanism, one heading with one number, linked from where it is needed ([docs/security/README.md](../../security/README.md)). |

## Packages

**Order.** Data and security first (A), then correctness and availability (B), then CI and tests (C), then screens (D), then the
documentation packages and the deletions of stale headings (E). Inside a tier: what is live before what is dormant, what another
package depends on before it, and the cheaper of two equal packages first. The builder-days are the triagers' sizes summed and
rounded [I]. CRAN's, the editor extensions' and Hex's gaps that a package of their own plan closes stay with that plan (PLANNED);
the packages here that touch those formats wait for the packages of those plans named in their "Depends on".

**Tests.** Each section names the tier, the run time and the data of its tests and the seconds each CI leg gains, by the rule
"Tests stay runnable" of [CLAUDE.md](../../../CLAUDE.md#tests-stay-runnable). No package adds a set or a leg; a format's case runs in
its own set. All times are estimates [I] until the package has run them.

| ID | Name | Gaps | Days [I] | Depends on | Not at once with |
|---|---|---|---|---|---|
| **A** | **Data and security** | | | | |
| [GAP-1](#gap-1--restore-narrowings) | RESTORE-NARROWINGS | H-569, H-2460, H-885, H-1002; with H-4033 | 3 | — | — |
| [GAP-2](#gap-2--restore-withhold) | RESTORE-WITHHOLD | H-630; narrows H-50 | 2 | — | — |
| [GAP-3](#gap-3--restore-replays-pushes) | RESTORE-REPLAYS-PUSHES | H-51 (H-644 and H-3204 ended with chain 79) | 3, fewer without them | — | — |
| [GAP-4](#gap-4--bastion-keys) | BASTION-KEYS | H-460, H-451, H-2316; narrows H-2280, H-428 | 3 | — | GAP-32, GAP-42, GAP-43 |
| [GAP-5](#gap-5--bastion-reports) | BASTION-REPORTS | H-2576; narrows H-2282 | 2 | — | — |
| [GAP-6](#gap-6--storage-reads) | STORAGE-READS | H-3742; narrows H-1252, H-558 | 1 | — | — |
| [GAP-7](#gap-7--bastion-edge-trust) | BASTION-EDGE-TRUST | H-2480, H-445, H-436, H-2481 | 2 | — | GAP-8, GAP-34 |
| [GAP-8](#gap-8--bastion-feed-block) | BASTION-FEED-BLOCK | narrows H-385, H-1380 | 1.5 | — | GAP-7, GAP-34 |
| [GAP-9](#gap-9--sessions-and-local-sign-in) | SESSIONS-AND-LOCAL-SIGN-IN | H-93, H-3593, H-2521, H-2588, H-328 | 2.5 | — | — |
| [GAP-10](#gap-10--grants-and-addresses) | GRANTS-AND-ADDRESSES | H-3003, H-2720, H-78 | 1.5 | — | — |
| [GAP-11](#gap-11--backup-checks) | BACKUP-CHECKS | H-564, H-792, H-793 | 2 | — | — |
| [GAP-12](#gap-12--links-after-failover) | LINKS-AFTER-FAILOVER | H-3644 | 1.5 | — | — |
| [GAP-13](#gap-13--ansible-docs) | ANSIBLE-DOCS | H-900, H-901, H-2473, H-3596, H-865 | 2.5 | — | — |
| [GAP-14](#gap-14--generic-remote) | GENERIC-REMOTE | H-3231, H-3233 | 2 | — | — |
| [GAP-15](#gap-15--apk-remote) | APK-REMOTE | H-4028, H-4032 | 2 | — | — |
| [GAP-16](#gap-16--scanner-robustness) | SCANNER-ROBUSTNESS | H-2474, H-1661 | 1.75 | — | — |
| [GAP-17](#gap-17--terraform-remote-trust) | TERRAFORM-REMOTE-TRUST | H-3734, H-3738, H-3583, H-3046 | 3 | — | — |
| [GAP-18](#gap-18--gates-hold-stored) | GATES-HOLD-STORED | H-4303 | 1.5 | — | — |
| [GAP-19](#gap-19--nuget-and-pub-answers) | NUGET-AND-PUB-ANSWERS | H-3575, H-4321, H-345 | 2.5 | — | — |
| [GAP-20](#gap-20--shadowing-asks-upstream) | SHADOWING-ASKS-UPSTREAM | H-4036, H-4110, H-4123 | 2.5 | — | — |
| [GAP-21](#gap-21--advisory-coverage) | ADVISORY-COVERAGE | narrows H-4003 | 1.5 | — | — |
| [GAP-22](#gap-22--archive-walk) | ARCHIVE-WALK | H-4051 | 2 | GAP-24 | GAP-25, GAP-41 |
| [GAP-24](#gap-24--malware-walk-depth) | MALWARE-WALK-DEPTH | H-2541, H-4057 | 1.75 | — | — |
| [GAP-25](#gap-25--malware-walk-inner) | MALWARE-WALK-INNER | H-2540 | 2.75 | GAP-24 | GAP-22, GAP-41 |
| [GAP-26](#gap-26--model-check-forms) | MODEL-CHECK-FORMS | H-3061; narrows H-3062 | 2 | — | — |
| [GAP-27](#gap-27--model-check-nested) | MODEL-CHECK-NESTED | H-3062, H-3145 | 2.5 | GAP-26 | — |
| [GAP-28](#gap-28--signature-trust) | SIGNATURE-TRUST | H-2478, H-2477, H-2476, H-1205 | 2 | — | — |
| [GAP-29](#gap-29--advisory-sync) | ADVISORY-SYNC | H-575, H-523 | 1.75 | — | — |
| [GAP-30](#gap-30--image-blocks-and-releases) | IMAGE-BLOCKS-AND-RELEASES | H-811, H-4387, H-2840 | 1.5 | — | — |
| [GAP-31](#gap-31--rpm-roots) | RPM-ROOTS | H-4179, H-4009, H-4018, H-4127 | 2 | — | GAP-56, GAP-76 |
| [GAP-32](#gap-32--provider-drift) | PROVIDER-DRIFT | H-3021, H-3022, H-3018, H-3031, H-4380 | 2.5 | — | GAP-4 |
| [GAP-33](#gap-33--access-small) | ACCESS-SMALL | H-2731, H-416, H-3800, H-3040 | 2 | — | — |
| [GAP-34](#gap-34--link-audit) | LINK-AUDIT | H-2878, H-3614 | 1 | — | GAP-7, GAP-8 |
| [GAP-35](#gap-35--vsx-remote-trust) | VSX-REMOTE-TRUST | H-4511, H-4520, H-4439 | 3 | VSX-6 and VSX-7 landed (they own `signatures.go`, `filter.go` and the release age) | GAP-62, GAP-63 |
| [GAP-36](#gap-36--cran-signatures) | CRAN-SIGNATURES | H-4506, H-4560 | 1 | CRAN-8 and CRAN-9 landed (`served.go` and the virtual's equal rule) | — |
| [GAP-37](#gap-37--small-bounds) | SMALL-BOUNDS | H-2465, H-592, H-641 | 2 | — | — |
| [GAP-38](#gap-38--dev-store-identities) | DEV-STORE-IDENTITIES | H-566, H-768 | 1 | — | — |
| [GAP-40](#gap-40--badges-per-endpoint) | BADGES-PER-ENDPOINT | H-2495, H-2501, H-2500 | 1.5 | — | — |
| [GAP-41](#gap-41--shared-reader-bounds) | SHARED-READER-BOUNDS | H-2468, H-4538 | 1 | DL-WHY's last package landed (it owns the failure classes) | GAP-22, GAP-25 |
| **B** | **Correctness and availability** | | | | |
| [GAP-42](#gap-42--bastion-catalogue) | BASTION-CATALOGUE | H-2310, H-2339 | 2 | — | GAP-4 |
| [GAP-43](#gap-43--bastion-small) | BASTION-SMALL | H-2544, H-2275, H-2276 | 1.5 | — | GAP-4, GAP-57, GAP-59 |
| [GAP-44](#gap-44--curation-lookup) | CURATION-LOOKUP | H-4273, H-4260 | 1 | — | — |
| [GAP-45](#gap-45--replica-self-protection) | REPLICA-SELF-PROTECTION | H-2543, H-323 | 1 | — | — |
| [GAP-46](#gap-46--shared-limits) | SHARED-LIMITS | H-2260, H-2263 | 1 | — | — |
| [GAP-47](#gap-47--followers-stream) | FOLLOWERS-STREAM | H-2927 | 3 | — | — |
| [GAP-51](#gap-51--skip-unreadable-entry) | SKIP-UNREADABLE-ENTRY | H-4055 | 1 | — | — |
| [GAP-52](#gap-52--one-clock-stamps) | ONE-CLOCK-STAMPS | H-4119, H-4218 | 2.5 | — | — |
| [GAP-53](#gap-53--kept-filtered-rendering) | KEPT-FILTERED-RENDERING | H-4044, H-4113, H-4130 | 3 | — | — |
| [GAP-54](#gap-54--kept-rendering-cran-gems) | KEPT-RENDERING-CRAN-GEMS | H-4537, H-4238 | 3 | GAP-53, and CRAN's last package landed | — |
| [GAP-55](#gap-55--memory-guard-reads) | MEMORY-GUARD-READS | H-4035, H-4017, H-4137 | 3 | — | GAP-56 |
| [GAP-56](#gap-56--rpm-long-work) | RPM-LONG-WORK | H-4012, H-4182 | 2 | — | GAP-31, GAP-55, GAP-76 |
| [GAP-57](#gap-57--bastion-pairs-and-shapes) | BASTION-PAIRS-AND-SHAPES | H-4016, H-4456 | 2 | HEX-6 landed (the shape's user) | GAP-43 |
| [GAP-58](#gap-58--conan-revisions) | CONAN-REVISIONS | H-4343, H-4344, H-4395 | 2.5 | — | — |
| [GAP-59](#gap-59--gems-virtual) | GEMS-VIRTUAL | H-4231, H-4236, H-4281 | 2.5 | — | GAP-43 |
| [GAP-60](#gap-60--conda-copy-and-specs) | CONDA-COPY-AND-SPECS | H-4040, H-4102, H-4150, H-4151 | 3 | — | — |
| [GAP-61](#gap-61--gems-yank-and-probe) | GEMS-YANK-AND-PROBE | H-4237, H-4279 | 1 | — | — |
| [GAP-62](#gap-62--vsx-reads) | VSX-READS | H-4541, H-4547, H-4441 | 1.5 | VSX-8 landed (the mirror) | GAP-35 |
| **C** | **CI and tests** | | | | |
| [GAP-63](#gap-63--kit-planned-reads) | KIT-PLANNED-READS | H-1390 | 1.5 | — | GAP-35 |
| [GAP-64](#gap-64--proofs-and-measurements) | PROOFS-AND-MEASUREMENTS | H-791, H-3923, H-2497, H-2264 | 2 | — | — |
| [GAP-65](#gap-65--nightly-fuzz) | NIGHTLY-FUZZ | H-4154 | 1.5 | — | — |
| **D** | **Screens** | | | | |
| [GAP-66](#gap-66--admin-finds) | ADMIN-FINDS | H-2830, H-2831, H-1001, H-2650 | 2.5 | — | — |
| [GAP-67](#gap-67--search-ladder) | SEARCH-LADDER | H-2613, H-2614 | 3 | — | — |
| [GAP-68](#gap-68--helm-dependencies-in-oci) | HELM-DEPENDENCIES-IN-OCI | H-2221 | 1.5 | — | GAP-72 |
| [GAP-69](#gap-69--screens-lists) | SCREENS-LISTS | H-2691, H-2661, H-2700, H-4091 | 2 | — | — |
| [GAP-70](#gap-70--screens-versions) | SCREENS-VERSIONS | H-1930, H-1848, H-2143 | 1.5 | — | — |
| [GAP-71](#gap-71--format-screens) | FORMAT-SCREENS | H-713, H-3426, H-4285, H-4266, H-2182, H-3554 | 3 | — | — |
| [GAP-72](#gap-72--image-and-chart-pages) | IMAGE-AND-CHART-PAGES | H-3141, H-3301 | 3 | — | GAP-68 |
| [GAP-73](#gap-73--maven-catalog-and-flutter) | MAVEN-CATALOG-AND-FLUTTER | H-3415, H-4325 | 3 | — | — |
| [GAP-74](#gap-74--debian-mirror-extras) | DEBIAN-MIRROR-EXTRAS | H-628 | 1.5 | — | — |
| [GAP-75](#gap-75--facts-at-fill) | FACTS-AT-FILL | H-4135, H-4278 | 2 | — | — |
| [GAP-76](#gap-76--rpm-remote-view) | RPM-REMOTE-VIEW | H-4145 | 2 | — | GAP-31, GAP-56 |
| [GAP-77](#gap-77--cargo-view) | CARGO-VIEW | H-4133, H-4134, H-4141 | 1.5 | — | — |
| [GAP-78](#gap-78--apk-screens) | APK-SCREENS | H-4147, H-4148, H-4138 | 1.5 | — | — |
| [GAP-79](#gap-79--preset-headers) | PRESET-HEADERS | H-4225, H-4048 | 1 | — | — |
| [GAP-80](#gap-80--render-and-lint-checks) | RENDER-AND-LINT-CHECKS | H-4143, H-4144 | 1 | GAP-69 and GAP-70 (their screens pass first) | — |
| **E** | **Documentation and stale headings** | | | | |
| [GAP-81](#gap-81--stale-and-wrong-texts) | STALE-AND-WRONG-TEXTS | H-442, H-2060, H-2800, H-4011, H-4241, H-567, H-4010; narrows H-2314, H-1003, H-1194 | 1 | — (no code package closes the headings it touches); never beside another documentation package | — |
| [GAP-82](#gap-82--duplicates-merged) | DUPLICATES-MERGED | narrows H-555; 32 headings | 1.5 | GAP-8 (for H-1380 and H-2484); never beside another documentation package | — |
| [GAP-83](#gap-83--limits-access-and-core) | LIMITS-ACCESS-AND-CORE | 22 headings | 1 | GAP-82; never beside another documentation package | — |
| [GAP-84](#gap-84--limits-supply-chain) | LIMITS-SUPPLY-CHAIN | 20 headings | 1 | GAP-82; never beside another documentation package | — |
| [GAP-85](#gap-85--limits-surfaces) | LIMITS-SURFACES | 31 headings | 1 | GAP-82; never beside another documentation package | — |
| [GAP-86](#gap-86--limits-older-formats-1) | LIMITS-OLDER-FORMATS-1 | 46 headings | 1.5 | GAP-82; never beside another documentation package | — |
| [GAP-87](#gap-87--limits-older-formats-2) | LIMITS-OLDER-FORMATS-2 | 33 headings | 1 | GAP-82; never beside another documentation package | — |
| [GAP-88](#gap-88--limits-newer-formats) | LIMITS-NEWER-FORMATS | 35 headings | 1 | GAP-82; never beside another documentation package | — |
| [GAP-89](#gap-89--limits-formats-in-build) | LIMITS-FORMATS-IN-BUILD | 30 headings | 1 | the plans of CRAN, the editor extensions and Hex built whole; GAP-82; never beside another documentation package | — |
| **F** | **From the triage of 2026-12-26** | | | | |
| [GAP-90](#gap-90--scanner-file-bound) | SCANNER-FILE-BOUND | narrows H-4871 | 1.5 | — | GAP-16, GAP-24, GAP-27 |
| [GAP-91](#gap-91--claim-rescan-os) | CLAIM-RESCAN-OS | H-4969 | 0.5 | the bundle CLAIMS of the fix run | GAP-8, GAP-21 |
| [GAP-92](#gap-92--tar-links-and-records) | TAR-LINKS-AND-RECORDS | H-4988, H-5007 | 1.5 | GAP-22b | GAP-25 |
| [GAP-93](#gap-93--nuget-symbol-binding) | NUGET-SYMBOL-BINDING | H-5033 | 1.5 | — | GAP-19 |
| [GAP-94](#gap-94--index-wait-end) | INDEX-WAIT-END | H-5010 | 0.5 | — | GAP-56 |
| [GAP-95](#gap-95--conda-record-content) | CONDA-RECORD-CONTENT | narrows H-4955 | 0.5 | GAP-60b | GAP-22b, GAP-51b |
| [GAP-96](#gap-96--conda-classic-budget) | CONDA-CLASSIC-BUDGET | narrows H-5015 | 0.5 | — | — |
| [GAP-97](#gap-97--links-list) | LINKS-LIST | narrows H-5025 | 0.5 | — | GAP-12, GAP-34 |

### A · Data and security

<details><summary>41 packages, 85 builder-days [I]: GAP-1 to GAP-41</summary>

#### GAP-1 · RESTORE-NARROWINGS

A restore re-applies every narrowing made after its snapshot.

- **Closes:** [H-569](../../security/backup-and-restore.md#h-569--upstream-storage-and-format-settings-of-a-repository-come-back-with-a-restore), [H-2460](../../security/visibility.md#h-2460--a-restore-to-before-someone-joined-a-group-that-marks-its-members-external-leaves-them-internal), [H-885](../../security/visibility.md#h-885--the-installations-default-level-is-not-journaled), [H-1002](../../security/visibility.md#h-1002--the-restricted-levels-are-not-journaled).
- **Goes with it** (duplicates): [H-4033](../../spec/formats/alpine.md#h-4033--a-key-taken-out-of-apkupstreamkeys-comes-back-with-a-restore).
- **Change:** (1) A repository update that tightens how Quader reaches or what it accepts from an upstream or a client (the upstream's `url`, `extraHosts` and `sendCredentials`, `forwardAuthOnRedirect`, a rotated credential, `integrity.*`, `availability.mode: offline`, the `mirror` section, `storage.maxUploadSize`, npm's `serveRemovedVersions`, `latestGuard` and `audit.*`, NuGet's `forwardSearch`, `vulnerabilityInfo` and `deleteMode`) writes the part `settingsTightened`; the replay disables the repository for an administrator's review, as it does already where a re-application could widen. (2) Debian's part `debUpstreamKeysRemoved` becomes the part for every format's upstream key list (apk's `apk.upstreamKeys`, RPM's keys; editor extensions' after GAP-35), re-applied by the replay as Debian's is. (3) A lowering of the installation's default level and (4) a restriction of a level write a `visibility` entry the replay sets again. (5) An addition to a group that marks its members external journals the member; the replay sets that person's own external flag, so no group grant comes back. Every entry narrows; none widens.
- **Files:** `internal/repository/narrowed.go`, `internal/repository/journal_replay.go` (the key part, `runKeysRemovedHooks`), `internal/visibility/visibility.go` and a replay handler beside it, `internal/auth/principal/groups.go`, `internal/auth/principal/journal_replay.go`, the apk and RPM key hooks; spec `backup-and-restore.md` (Q-REPO-246), `repositories-and-proxy.md` (R-REPO-061), `authorization.md`, `formats/alpine.md`, `formats/rpm.md`; security `backup-and-restore.md`, `visibility.md`.
- **Tests:** unit per part (the diff that writes it, the replay that applies it): ms, a few hundred bytes of JSON; one integration case in the journal and restore area that restores, replays and finds the repository disabled, the person external and an apk key gone again: about 2 s, bytes.
- **What CI gains:** `make test` under 1 s; the integration leg of the restore area about 2 s; no e2e.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G3 · G3-P1, with G6's H-4033.

#### GAP-2 · RESTORE-WITHHOLD

A restore withholds a NuGet version deleted for cause and keeps Debian's rollback floor.

- **Closes:** [H-630](../../spec/formats/debian.md#h-630--a-restore-without-remote-caches-forgets-the-newest-upstream-release-a-remote-had-seen).
- **Narrows** (the heading stays with its rest): [H-50](../../spec/formats/nuget.md#h-50--a-restore-revives-nuget-versions-deleted-after-the-backups-snapshot-and-can-free-lost-version-numbers).
- **Change:** NuGet's replay withholds a version a journaled deletion names (a mark the serve check refuses, lifted by a new `quader admin nuget reinstate` or confirmed by a delete), as npm, OCI and Ollama did until chains 77 and 79 moved them to the platform's journal (JOURNAL-NUGET did the same for NuGet with chain 80: its half of this package is done without the mark and the command, and H-630 is left); the stale reason "the trash can is P1" leaves the code and R-NUGET-033. H-50 keeps its accepted rest (numbers freed by an unshipped, disabled or skipped journal). Debian's rollback floor (`floor_date`) moves from the cache table `deb_remote_releases`, which the purger drops after a restore without remote caches, to a table the restore keeps; the remote reads it when it stores a release.
- **Files:** `internal/formatdata/nuget/journal_replay.go`, `internal/formats/nuget/servecheck.go`, the admin command beside `quader admin oci reinstate`, a migration, `internal/formatdata/deb/` (the release record), `internal/backup/fixup/deb.go`; spec `formats/nuget.md`, `formats/debian.md`; security `nuget-publish.md`, `deb-remote.md`.
- **Tests:** unit, about 0.2 s; integration `nuget` (a restore case, about 1 s) and `debremote` (the floor after a purge, about 1 s), bytes.
- **What CI gains:** `make test` +0.2 s; integration +2 s on the legs of `nuget` and `debremote`.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G5 · G5-RESTORE-1.

#### GAP-3 · RESTORE-REPLAYS-PUSHES

A restore keeps a manifest pushed again and npm's tag and deprecation changes.

- **Closes:** [H-51](../../spec/formats/npm.md#h-51--a-restore-reverts-npm-metadata-changes-made-after-the-backups-snapshot). H-644 (OCI) and H-3204 (Ollama), a manifest pushed again after its deletion, ended with JOURNAL-OCI and
  JOURNAL-OLLAMA (chain 79) as a consequence of the platform's journal; what this package says about the two formats is done.
- **Change:** A manifest push is journaled for OCI and Ollama, and the replay skips a deletion that a later push of the same digest follows. npm journals `dist_tag.set`, `dist_tag.delete` and `deprecate` and replays them in time order after a restore, so a tag moved off a harmful release stays moved. The new entries share the accepted limit of H-553 (a journal object written with the runtime credential).
- **Files:** `internal/formats/oci/handlers_manifest.go`, `internal/formatdata/oci/journal_replay.go`, the Ollama twins, `internal/formatdata/npm/journal_replay.go`, the audit event registry (`internal/audit/events_*.go`); spec `formats/oci.md`, `formats/ollama.md`, `formats/npm.md`; security `oci-content.md`, `ollama-content.md`.
- **Tests:** unit, about 0.3 s; integration `oci` and `npm`, one restore case each, about 1.5 s each, bytes.
- **What CI gains:** `make test` +0.3 s; integration +3 s on the legs of `oci` and `npm`.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G5 · G5-RESTORE-2.

#### GAP-4 · BASTION-KEYS

Every Bastion signs and authenticates what it keeps, by default.

- **Closes:** GAP-4a: [H-460](../../spec/bastion.md#h-460--without-a-signing-key-the-entries-on-the-volume-are-not-authenticated), [H-2316](../../security/bastion.md#h-2316--without-a-signing-key-the-catalogues-state-record-is-not-authenticated). GAP-4b: [H-451](../../spec/bastion.md#h-451--a-ranged-read-of-a-cached-artifact-is-not-verified).
- **Narrows** (the heading stays with its rest), GAP-4a: [H-2280](../../security/bastion.md#h-2280--whoever-answers-as-the-main-installation-sets-a-bastions-limits-and-switches), [H-428](../../spec/bastion.md#h-428--the-ops-listener-of-a-bastion-serves-its-metrics-without-authentication). **Left open:** [H-1318](../../security/stored-content-visibility.md#h-1318--the-bastions-cache-shows-sizes-counts-and-times-and-stays-plain-without-a-key), by the owner's choice of 2026-11-22 that the cache key is off by default (decision 13 (a), R-BAS-061, ADR-245).
- **Decided by the deciding agent on 2026-12-26:** GAP-4a, size M, no migration, no screen. All five gaps hold; the plan's way to close them does not. A chart that generates a Secret contradicts R-BAS-045, ADR-079 and Q-HA-8 (b), and a cache key by default contradicts the owner's choice.
- **Change, GAP-4a:** The signing key is a required Secret for every cache backend; a rendering without it fails and prints the one command that creates it, as the main chart does for its encryption key. The cache library's mode without a signer goes (Q-BAS-98). The cache key stays off, and the install notes say whether the cache is plain or encrypted. The Bastion role gets `metrics.auth`, none or static, none by default. `deploy/ui-dev/bastion.sh` and `hack/bastion-measure/run.sh`, which start a Bastion without a key, change with it.
- **Change, GAP-4b:** The first ranged read of a kept object per validation does the whole verifying read where no cache key is set, which is the default; with one, `serveXorbEntry` reads authenticated segments.
- **Order:** GAP-4a after SRF-LOGUPSTREAM-1 and the bundle BASTION, before GAP-4b and GAP-42.
- **Files:** `internal/config/bastion_role.go`, `deploy/helm/quader-bastion/` (values, the Secret template, NOTES, the chart's README), `internal/bastion/engine/xet.go`, `internal/bastion/cache/store.go`; spec `bastion.md`; security `bastion.md`, `stored-content-visibility.md`; the manual's Bastion sizing page. The chart change is rendered against the owner's Bastion values before the landing (rules.md §6).
- **Tests:** config unit (ms); the chart's render test (seconds, no cluster); engine unit: a replaced kept object refused at a xorb range (ms, KiB).
- **What CI gains:** `make test` about +1 s (the render test); no integration, no e2e.
- **Builder-days [I]:** 3. **Depends on:** —. **Not at once with:** GAP-32, GAP-42, GAP-43.
- **From:** G1 · BAS-KEYS, with G3-P5's H-1318.

#### GAP-5 · BASTION-REPORTS

A Bastion's counts survive a crash and a lost answer.

- **Closes:** [H-2576](../../spec/bastion.md#h-2576--a-bastion-replica-that-ends-without-its-drain-loses-its-count-of-cache-hits-since-its-last-report).
- **Narrows** (the heading stays with its rest): [H-2282](../../security/bastion.md#h-2282--the-usage-and-the-state-a-bastion-reports-are-its-word).
- **Change:** A replica writes a start marker into its cache backend that its drain removes; a replica that finds a marker without a drain reports a loss at the last report's time, so `notDownloadedForDays` holds back instead of removing a version used only in the lost window. A usage batch carries an ID the intake holds once, as `served` does; H-2282 narrows to its part 1 (the Bastion's word, by design).
- **Files:** `internal/bastion/usage/`, the served reporter of `internal/bastion/`, `internal/bastionmain/report.go`, `internal/bastionmain/served.go`, a migration for the held IDs; spec `bastion.md`, `usage-and-limits.md`; security `bastion.md`.
- **Tests:** unit of the reporter and the intake (ms); integration `bastion`: a resent usage batch stores its rows once (about 1 s, bytes).
- **What CI gains:** `make test` under 1 s; integration +1 s on the `bastion` leg.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G1 · BAS-REPORTS.

#### GAP-6 · STORAGE-READS

A ranged read prefers a verified copy; a copy job's fetches are charged.

- **Closes:** [H-3742](../../spec/storage.md#h-3742--a-copy-jobs-fetches-through-a-remote-are-charged-to-nobody).
- **Narrows** (the heading stays with its rest): [H-1252](../../security/object-store-connections.md#h-1252--a-server-side-copy-or-an-adopted-object-counts-as-present-before-it-is-read), [H-558](../../spec/backup-and-restore.md#h-558--a-server-side-copy-into-the-blob-store-is-checked-by-size-not-by-content).
- **Change:** A ranged read orders the copies with `VerifiedAt` set before those never verified (`readOrder` takes the range into account); what stays of H-1252 is a blob none of whose copies is verified (an adoption after a restore) until the scrub, and H-558 loses the same case. The fetches of an `items-copy` job through a remote are charged to the subject the job carries, as a request's are.
- **Files:** `internal/blob/connections.go`, `internal/blob/download.go`, the copy job's fetch (`items-copy`) and the download limits' charge; spec `storage.md`; security `object-store-connections.md`.
- **Tests:** unit (ms): the order of copies for a ranged and a whole read; the job's charge on the caller's key.
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G3 · G3-P4.

#### GAP-7 · BASTION-EDGE-TRUST

What a token holder and a marking can make a Bastion believe.

- **Closes:** [H-2480](../../security/bastion.md#h-2480--a-stolen-bastion-token-counts-as-one-more-deployment-through-another-base-url-of-the-main-installation), [H-445](../../spec/bastion.md#h-445--a-bastion-clock-ahead-of-the-main-installations-shortens-the-feed-lookback), [H-436](../../spec/bastion.md#h-436--deleting-a-registration-deletes-its-token-rows-so-a-later-use-of-a-deleted-token-is-unknown-and-not-logged), [H-2481](../../security/bastion.md#h-2481--a-read-shape-is-kept-under-the-bastions-caller-without-checking-that-the-marking-names-that-caller).
- **Change:** A read shape is kept only when the marking's subject matches the request's credential (anonymous to anonymous, token to token). A deployment is counted only from a contact inside the registration's `egress` networks when it lists any. The feed's empty answer carries the main installation's database time as the next synthetic cursor, as its reset does (`internal/bastionmain/feed.go:671`). Deleting a registration keeps its revoked token rows (its principal stays as ended) until `auth.tokens.retention_after_end`, so a later use writes `token.rejected`.
- **Files:** `internal/bastion/engine/forward.go`, `internal/bastionmain/contact.go`, `internal/meta/postgres/queries/bastion_contact.sql`, `internal/bastion/link/link.go`, `internal/bastionmain/feed.go`, `internal/bastionmain/registrations.go`, a migration; spec `bastion.md`; security `bastion.md`.
- **Tests:** engine and link unit (ms); integration `bastion`: a deleted registration's token presented writes `token.rejected` (about 1 s, bytes); `postgres`: the live-deployment count with a contact outside the networks (about 1 s).
- **What CI gains:** `make test` under 1 s; integration +2 s on the `bastion` and `postgres` legs.
- **Builder-days [I]:** 2. **Depends on:** —. **Not at once with:** GAP-8, GAP-34.
- **From:** G1 · BAS-EDGE-TRUST.

#### GAP-8 · BASTION-FEED-BLOCK

An automatic download block reaches every Bastion within seconds.

- **Narrows** (the heading stays with its rest): [H-385](../../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period), [H-1380](../../spec/bastion.md#h-1380--changes-the-feed-does-not-carry-reach-registry-token-and-package-narrowed-readers-within-the-revalidation-periods-no-longer-at-their-next-read).
- **Change:** The vulnerability evaluation writes a transactional, journaled event when a stored version becomes blocked by an advisory (malicious, or by the repository's policy), and the feed maps it to a `content` entry; `TestR_BAS_015_EveryJournaledEventIsClassified` holds the list. H-385 and H-1380 lose their automatic-block case and stay for the cases the feed does not carry (a version removed upstream of a remote member, a member removed from a virtual repository, a deleted repository, a deleted generic file: `artifact.deleted` is journaled, not fed, `internal/bastionmain/feed.go:94`), bounded by the revalidation periods.
- **Files:** `internal/vuln/` (the evaluation, the enforcement), `internal/audit/events_vuln.go`, `internal/bastionmain/feed.go`; spec `bastion.md`, `vulnerability-scanning.md`; security `vulnerability-scanning.md`.
- **Tests:** feed unit (ms); integration `bastion`: a version marked malicious by a synced advisory is refused at a Bastion within the feed's bound (about 1 s, bytes).
- **What CI gains:** `make test` under 1 s; integration +1 s on the `bastion` leg.
- **Builder-days [I]:** 1.5. **Depends on:** —. **Not at once with:** GAP-7, GAP-34.
- **From:** G1 · BAS-FEED-BLOCK.

#### GAP-9 · SESSIONS-AND-LOCAL-SIGN-IN

The local administrator is off unless configured, and only a person keeps a session alive.

- **Closes:** [H-93](../../security/login-and-sessions.md#h-93--an-enabled-local-administrator-without-a-password-file-starts-silently), [H-3593](../../security/login-and-sessions.md#h-3593--a-tab-left-open-and-seen-keeps-its-session-until-the-absolute-deadline), [H-2521](../../security/login-and-sessions.md#h-2521--a-sign-in-through-an-older-replica-during-the-rollout-that-removes-a-provider-keeps-its-synchronized-groups), [H-2588](../../security/login-and-sessions.md#h-2588--a-cloned-security-key-is-not-detected), [H-328](../../security/login-and-sessions.md#h-328--well-formed-random-session-cookies-each-cost-an-indexed-query-and-are-not-counted-as-failed-credentials).
- **Change:** `auth.break_glass.enabled` defaults to `false` in the binary, and `enabled: true` without `password_file` refuses the start (R-AUTH-014 as written; Q-AUTH-33 revised, see the decisions). The UI's polls (`live()`, the banner store) carry a background mark that the authentication stage resolves with `Store.Peek`, so only a person's request moves the idle deadline. A well-formed session cookie that finds no session counts toward R-AUTH-038's per-address failure throttle, on the stage and on the `/ui/` redirect. The worker repeats `endRemovedLoginProviders` once at its start. The security key's signature counter is stored per key; a non-zero counter that does not grow fires an alert and an audit detail, with no refusal (passkeys report 0).
- **First step:** list the dev and test configurations that leave `auth.break_glass.enabled` unset and lean on `true` (the chart renders `false` without a Secret, `deploy/helm/quader/values.yaml:812`).
- **Files:** `internal/config/login.go`, `internal/auth/oidc/breakglass.go`, `internal/auth/oidc/securitykey.go`, a migration (one table of counters), `internal/auth/session/store.go`, `internal/auth/stage.go`, `internal/app/ui_locale.go`, `internal/app/migrate_declared.go` and the worker's start, `web/src/app/core/live-refresh.ts`, `web/src/app/core/banner-store.ts`, the dev and test configurations that lean on the binary default; spec `identity-and-authentication.md`; security `login-and-sessions.md`; the manual's sign-in page.
- **Tests:** unit (ms each): the configuration's refusal, the stage with the mark, the throttle's count, the counter rule, the removal at start; one Vitest of the mark; no integration case.
- **What CI gains:** `make test` under 1 s; `make web-test` under 1 s.
- **Builder-days [I]:** 2.5. **Depends on:** —.
- **From:** G3 · G3-P2.

#### GAP-10 · GRANTS-AND-ADDRESSES

A download grant needs the database too; the command-line login names no key; NAT64 at every RFC 6052 length.

- **Closes:** [H-3003](../../security/tokens-and-credentials.md#h-3003--a-holder-of-the-key-ring-mints-a-download-grant-for-any-token-it-knows-the-id-of), [H-2720](../../spec/identity-and-authentication.md#h-2720--the-command-line-login-tells-an-unauthenticated-caller-whether-a-repository-key-exists), [H-78](../../security/egress.md#h-78--a-nat64-prefix-shorter-than-96-is-not-checked).
- **Change:** A download grant's MAC also covers the token's stored secret hash, as a registry token does, so minting one needs the database besides the key ring. The npm identity routes answer the same for an unknown repository key as for a known one (the command-line login is host-wide), so an anonymous caller learns no key. `address_policy.nat64_prefixes` takes RFC 6052's prefix lengths (/32, /40, /48, /56, /64, /96) and reads the IPv4 address at each length's place, skipping bits 64 to 71.
- **First step:** trace where an identity route answers `404` for an unknown key (G3 inferred it from the gap's text).
- **Files:** `internal/auth/downloadgrant/grant.go`, `internal/auth/grant.go`, `internal/formats/npm/routes.go` and the dispatcher's identity-route resolution, `internal/config/outbound.go`, `internal/outbound/policy.go`; spec `identity-and-authentication.md`; security `tokens-and-credentials.md`, `egress.md`.
- **Tests:** unit (ms): a grant with a changed hash refused; an unknown and a known key answered alike; one case per NAT64 length.
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G3 · G3-P3.

#### GAP-11 · BACKUP-CHECKS

The platform check shows that a base backup exists, and a restore does not stall.

- **Closes:** [H-564](../../spec/ha-and-helm.md#h-564--the-platform-check-does-not-show-that-a-base-backup-exists-or-a-restore-works), [H-792](../../spec/ha-and-helm.md#h-792--a-restore-pod-whose-database-connection-hangs-is-not-shown-to-end), [H-793](../../spec/ha-and-helm.md#h-793--a-changed-object-store-secret-was-not-shown-to-reach-the-pods).
- **Change:** `backup-check` gains a check of the newest base backup's age against the window and holds a lifecycle rule to the whole bucket. The restore's PostgreSQL connection gets keepalives and `tcp_user_timeout` or a stall bound. A unit test pins that a `static` S3 connection signs with a rotated file (H-793's suspicion that the SDK caches the credential does not hold, G4's note).
- **Files:** `internal/backup/platform/platform.go`, the restore Job's connection, `internal/blob/s3/credentials.go` (test only); spec `ha-and-helm.md`, `backup-and-restore.md`; security `backup-and-restore.md`.
- **Tests:** unit against a fake archive and a fake clock (ms); S3 client unit with a stub that checks the signature's key ID (ms).
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G4 · G4-5.

#### GAP-12 · LINKS-AFTER-FAILOVER

No signed link points at a missing object after a failover.

- **Closes:** [H-3644](../../security/download-links.md#h-3644--after-a-failover-onto-a-bucket-the-store-replicates-a-link-may-name-an-object-that-has-not-arrived).
- **Change:** At a recovery release no download link is issued until `quader admin storage verify` reports no missing object, or `post-restore` marks the missing copies; such a request streams through Quader or answers `503`.
- **Files:** `internal/downloadlinks/`, `post-restore`; spec `ha-and-helm.md` (R-HA-026), `storage.md`; security `download-links.md`, `object-store-connections.md`.
- **Tests:** integration in process: a copy row whose object is absent; the request streams and answers `503` (about 1 s, bytes).
- **What CI gains:** integration +1 s on the area of the download links.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G4 · G4-6.

#### GAP-13 · ANSIBLE-DOCS

An Ansible remote's documentation rows leave with their archive, and its answers are bounded.

- **Closes:** [H-900](../../security/ansible-documentation.md#h-900--a-remote-versions-documentation-outlives-the-eviction-of-its-archive), [H-901](../../security/ansible-documentation.md#h-901--a-virtual-repository-falls-through-to-a-later-members-documentation), [H-2473](../../security/ansible-documentation.md#h-2473--a-full-answer-of-a-remotes-docs-blob-reads-and-parses-the-stored-document-and-is-up-to-42-mb), [H-3596](../../spec/formats/ansible.md#h-3596--a-client-that-waits-for-the-task-of-galaxys-patch-finds-none), [H-865](../../spec/formats/ansible.md#h-865--the-dependencies-of-the-client-images-are-pinned-by-version-not-by-hash).
- **Change:** The statement that drops documentation rows also drops those whose docs-blob entry and archive are both gone (a sweep in the cleanup; `ansible_remote.sql:88-99` keeps them while the archive is cached and nothing removes them later). A member that holds the version stops the virtual's docs walk. Parallel full builds of `docs-blob/` are bounded per replica. The PATCH answers `202` with a completed task. The client images of the Ansible e2e set pin by hash.
- **Files:** `internal/meta/postgres/queries/ansible_remote.sql`, `internal/formats/ansible/handlers_docs.go`, `deprecation.go`, `routes.go`, `test/e2e/ansibleclients/`; spec `formats/ansible.md`; security `ansible-documentation.md`, `ansible-remote.md`.
- **Tests:** unit, about 0.3 s; integration `ansibleremote` (statements, ms) and `ansiblelocal` (about 0.5 s); an image build of the pinned clients.
- **What CI gains:** `make test` +0.3 s; integration +0.5 s; the Ansible e2e leg unchanged in time.
- **Builder-days [I]:** 2.5. **Depends on:** —.
- **From:** G5 · G5-ANSIBLE.

#### GAP-14 · GENERIC-REMOTE

A generic remote re-checks files that change in place, and fetches their signatures.

- **Closes:** [H-3231](../../spec/formats/generic.md#h-3231--a-file-that-changes-without-a-redirect-is-served-as-first-fetched), [H-3233](../../spec/formats/generic.md#h-3233--a-generic-remotes-file-shows-no-signature-until-a-client-fetched-the-file-beside-it).
- **Decided by the deciding agent on 2026-12-26:** size L, two parts of size M each, no migration; the format contract's version goes up by one, and one switch joins the advanced settings (rendered). Both gaps hold. In work.
- **Change, part A (H-3231):** A stored file of a generic remote is asked for again once per metadata period, and only when it is read. Where the upstream states another file, the stored one goes with its checksum and signature files, an audit event is written, and the same request fetches the new one. One detail switch, `generic.followChanges`, on by default; no patterns.
- **Change, part B (H-3233), which can be handed on as GAP-14b:** Under a signature gate the fetch of the signature files is queued before the gate judges. Without a gate nothing is fetched by itself.
- **Order:** one after another with anything in `internal/formats/generic/` (GAP-73b) or `internal/signatures/gate/`. Of two packages that raise the contract's version the second takes the next number and writes `contract.txt` again.
- **Files:** `internal/formats/generic/remote.go`, `settings.schema.json`, `signatures.go`, the remote's advanced settings under `web/`; spec `formats/generic.md`; security `remote-repositories.md`.
- **Tests:** unit, about 0.2 s; integration `genericremote` against the stub (about 1 s, bytes); renders of the advanced settings, both schemes, wide and narrow.
- **What CI gains:** `make test` +0.2 s; integration +1 s.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G5 · G5-GENERIC.

#### GAP-15 · APK-REMOTE

An apk v3 package's files are held to their hashes, and a key change refetches the index.

- **Closes:** [H-4028](../../spec/formats/alpine.md#h-4028--a-v3-packages-data-is-not-checked-against-its-file-hashes), [H-4032](../../spec/formats/alpine.md#h-4032--after-a-change-of-the-keys-a-stored-index-they-do-not-verify-answers-502-until-it-expires).
- **Change:** The v3 reader hashes each file of the `DATA` blocks and refuses (`422`) a file whose hash differs from the ADB's file list. A stored index that the changed `apk.upstreamKeys` do not verify is fetched once before the answer `502`.
- **Files:** `internal/formats/apk/adb/decode.go`, `read.go`, `internal/formats/apk/handlers_remote.go`; spec `formats/alpine.md`.
- **Tests:** unit: a crafted v3 package with one changed byte in `DATA` (0.1 s, under 4 KB); integration `apkremote`: a key change (about 1 s).
- **What CI gains:** `make test` +0.1 s; integration +1 s on the `apkremote` leg.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G6 · P-APK-REMOTE.

#### GAP-16 · SCANNER-ROBUSTNESS

One `clamd` cannot hold new signatures back, and a full disk is no scan failure.

- **Closes:** [H-2474](../../security/malware-scanning.md#h-2474--one-taken-over-clamd-can-keep-new-signatures-from-every-malware-scanner), [H-1661](../../spec/malware-scanning.md#h-1661--a-failure-of-clamds-temporary-volume-reads-as-a-scan-of-the-content-that-failed).
- **Change:** A refusal of a definition set the task verified puts the previous set back only when a second ready replica (or the only one) refuses it too; a lone refusal restarts that `clamd` and is audited. `clamd`'s texts of a failed temporary file are a disk failure that spends no attempt and makes the replica unready, as `scanner_disk_failed` of the image scanning. H-1141's dormant fix (a refusal at a pod's start reported by the loader) may ride along.
- **Files:** `internal/malware/database/task.go` (`DatabaseRefused`), `internal/malware/job/controller.go`, `internal/malware/clamd/clamd.go`, `internal/malware/scanner`; spec `malware-scanning.md`; security `malware-scanning.md`, `clamav-definitions.md`.
- **Tests:** unit, under 2 s: a fake row with two replicas, the fake `clamd`'s error texts.
- **What CI gains:** `make test` +2 s.
- **Builder-days [I]:** 1.75. **Depends on:** —.
- **From:** G2 · G2-MAL-ROBUST.

#### GAP-17 · TERRAFORM-REMOTE-TRUST

What a Terraform remote fetches is bound by a collision-safe hash and its allowed prefixes.

- **Closes:** [H-3734](../../security/terraform.md#h-3734--a-git-locations-tree-is-bound-by-sha-1-without-collision-detection), [H-3738](../../security/terraform.md#h-3738--a-remotes-source-keys-read-whatever-its-upstream-names-on-their-hosts), [H-3583](../../security/terraform.md#h-3583--the-covering-sha256sums-of-a-remotes-zip-is-the-one-stored-now), [H-3046](../../security/terraform.md#h-3046--a-signed-location-is-fetched-from-the-stored-download-answer-until-it-is-revalidated).
- **Change:** Git objects are hashed with a SHA-1 that detects collisions (the pure-Go port of `sha1collisiondetection`, a new dependency) and an object whose hash reports an attack is refused. Each source key takes an optional allow-list of bucket and repository prefixes (advanced settings; empty keeps today's behaviour). `Covering` checks that the stored `SHA256SUMS` still names the zip. A `401` or `403` from a module location revalidates the stored download answer once.
- **Files:** `internal/formats/terraform/` (`git_pack.go`, `signatures.go`, the module sources), `go.mod`, the remote's advanced settings under `web/src/app/features/repositories/`; spec `formats/terraform.md`; security `terraform.md`; the manual's module sources page.
- **Tests:** unit per change (ms; the collision fixture is a known prefix pair, KiB); web unit and renders of the advanced settings, both schemes, wide and narrow.
- **What CI gains:** `make test` under 1 s; `make web-test` under 1 s.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G1 · TF-REMOTE-TRUST.

#### GAP-18 · GATES-HOLD-STORED

A renamed model or dataset of the Hugging Face hub is one package under its current name. Go's `require` landed with chain 33.

- **Closes:** [H-4303](../../spec/formats/huggingface.md#h-4303--a-datasets-legacy-one-segment-name-is-a-package-of-its-own).
- **Decided by the deciding agent on 2026-12-26:** two packages. GAP-18b has landed (Q-GO-5320, Q-GO-5321): under `require` Go's own addresses, a virtual repository's too, serve no stored version the checksum database has not verified. The files address and a copy still do ([H-5098](../../spec/formats/go.md#h-5098--under-require-the-files-address-and-a-copy-serve-a-stored-version-that-was-never-verified), the row SRF-GOFILESGATE-1).
- **Change, GAP-18a (H-4303), size M, no migration, no screen, wider than planned:** It concerns every renamed or moved model and dataset, not only the old names of one part. The remote answers a former name with a redirect to the same route under the current name, and stores under the former one only which name it has now. A rule or a claim on the former name is matched before the upstream is asked: it can refuse and admits nothing. The request that follows is decided on the current name.
- **Order:** GAP-18a not beside a package that changes `internal/proxy/metadata.go` or the format's remote, handlers, virtual and catalogue files, nor beside GAP-71b.
- **First step, GAP-18a:** a few anonymous requests to the public hub settle how it answers a former name, and are written down as verified facts. They wait for the owner's answer on the contact address ([open.md](../open.md#4--waiting-for-the-owner)).
- **Files:** `internal/formats/huggingface/remote.go`; spec `formats/huggingface.md`.
- **Tests:** unit, about 0.1 s; integration `huggingfaceremote` (about 0.5 s).
- **What CI gains:** `make test` +0.1 s; integration +0.5 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G5 · G5-GATES.

#### GAP-19 · NUGET-AND-PUB-ANSWERS

NuGet's upstream vulnerability pages and search follow what the caller may read; pub counts withdrawals.

- **Closes:** [H-3575](../../security/nuget-remote.md#h-3575--an-upstreams-vulnerability-pages-are-not-narrowed-by-the-claims-of-local-repositories), [H-4321](../../spec/formats/pub.md#h-4321--a-client-keeps-an-advisory-withdrawn-beside-another-of-the-same-package), [H-345](../../security/endpoints-and-exposure.md#h-345--the-rank-of-a-nuget-search-result-can-follow-the-id-casing-of-a-hidden-version).
- **Change:** A NuGet remote's upstream vulnerability page drops the IDs that local members' claims withhold (R-VULN-018), as Quader's own page does. NuGet's search takes its rank tier and its shown `id` from the newest version the caller may read, also under an endpoint's exposure (H-345 is narrowed already where the row filter applies, `nuget_search.sql:232-235`). pub's `advisoriesUpdated` counts the newest withdrawal.
- **First step:** settle whether an endpoint's exposure is part of `readable` in the NuGet search (G4's open point).
- **Files:** `internal/formats/nuget/vuln_upstream.go`, `internal/meta/postgres/queries/nuget_search.sql`, `internal/formatdata/nuget/search.go`, `internal/formats/pub/advisories.go`; spec `formats/nuget.md`, `formats/pub.md`; security `nuget-remote.md`, `endpoints-and-exposure.md`.
- **Tests:** unit, about 0.2 s; integration `nuget`: a page of a few entries, and a package with two casings, one hidden (about 1 s each).
- **What CI gains:** `make test` +0.2 s; integration +2 s on the `nuget` leg.
- **Builder-days [I]:** 2.5. **Depends on:** —.
- **From:** G5 · G5-ADVISORIES, with G4-4.

#### GAP-20 · SHADOWING-ASKS-UPSTREAM

The shadowing check asks the upstream where a remote stored nothing yet.

- **Closes:** [H-4036](../../spec/formats/alpine.md#h-4036--the-shadowing-check-does-not-ask-an-upstream-directory-a-remote-never-fetched), [H-4110](../../spec/formats/conda.md#h-4110--a-remote-that-has-read-no-index-of-a-subdir-does-not-stop-a-first-publish-of-a-name-it-serves), [H-4123](../../spec/formats/cargo.md#h-4123--a-crate-name-of-mixed-spellings-is-checked-in-two-of-them).
- **Change:** Where a remote member stored no index for the publish's directory (apk) or subdir (conda), the check fetches it through the remote. Cargo's check asks the upstream's API lookup, which folds `-` and `_`, when every spelling answers `404`.
- **First step:** read once whether crates.io's API lookup folds `-` and `_`.
- **Files:** `internal/formats/apk/remote_names.go`, `internal/formats/conda/shadow.go`, `internal/formats/cargo/catalogue.go`; spec `formats/alpine.md`, `formats/conda.md`, `formats/cargo.md`, `repositories-and-proxy.md` (R-REPO-048).
- **Tests:** integration `apkvirtual`, `condavirtual`, `cargoremote`: one case each against their stubs, about 1 s each, a few hundred bytes.
- **What CI gains:** integration +3 s over three legs.
- **Builder-days [I]:** 2.5. **Depends on:** —.
- **From:** G6 · P-SHADOW.

#### GAP-21 · ADVISORY-COVERAGE

openSUSE's packages are compared with its advisories. The parts on Alpine's branches and on the first download landed with chain 34.

- **Narrows,** GAP-21b: [H-4003](../../spec/formats/rpm.md#h-4003--only-remotes-of-rocky-linux-and-almalinux-are-matched-against-advisories).
- **Landed, GAP-21a** (Q-APK-11840): a directory of an Alpine repository names a release only where the imported data have an entry of that branch; everything else reads as not checked.
- **Landed, GAP-21c** (Q-RPM-9830, Q-APK-11880): an RPM no row of the remote names is compared by the version in its file name before its fetch, and an Alpine package whose row names no origin is judged by its stored file before the client gets a byte. An RPM whose file name gives no version is not checked before its fetch ([H-5101](../../security/vulnerability-scanning.md#h-5101--an-rpm-whose-file-name-gives-no-version-is-not-checked-before-its-fetch)).
- **Decided by the deciding agent on 2026-12-26:** three packages, no migration in any. All four gaps hold.
- **Change, GAP-21b, size M:** openSUSE joins the distributions whose RPM packages are compared, by the name of the binary package in its release. The screen's reason for the others is corrected. A package of a compared remote whose release names no major version reads as not checked too. It also takes the reason in `report-summary.ts`, which speaks only of directories that name no release, and the epoch that a version from a file name lacks (GAP-21c's builder).
- **Order:** after the bundle RPMLOCK, and not beside GAP-29 or GAP-8. GAP-51c, GAP-21a and GAP-21c, which it waited for, have landed.
- **First step, GAP-21b:** one record of each kind, the licence and the size of the archive are read at the public source, once the owner has answered on the contact address ([open.md](../open.md#4--waiting-for-the-owner)). If the licence does not carry it, openSUSE is left out and the page says why, or it becomes a question to the owner.
- **Files:** `internal/formats/rpm/vuln.go` and `advisorykey`, `internal/config/vulnerabilities.go`, the vulnerability store's ecosystem query, `report-summary.ts` of the web interface; spec `vulnerability-scanning.md`, `formats/rpm.md`.
- **Tests:** unit: the key of a package of openSUSE (0.1 s); integration `rpmremote`: one scan case from the test source, one record (about 1 s).
- **What CI gains:** `make test` +0.1 s; integration +1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G6 · P-ADVISORY-COVER.

#### GAP-22 · ARCHIVE-WALK

A conda package's archive is read whole. That a hard link reads as its file landed with chain 33.

- **Closes:** [H-4051](../../spec/formats/conda.md#h-4051--an-entry-of-a-tarbz2-after-its-info-run-is-not-seen).
- **Landed, GAP-22a** (Q-ARCH-10800): the shared tar reader takes a hard link to an earlier file as that file for a format that asks, and Conan and conda ask. Links out of a package stay refused ([H-4354](../../spec/formats/conan.md#h-4354--links-out-of-a-package-are-refused), narrowed).
- **Change, GAP-22b:** A conda `.tar.bz2` is walked to its end within R-ARCH-028's bounds, and a second `info/index.json` or a refused entry refuses the file. It replaces Q-CONDA-26, which stops after `info/` for the cost of large files; where the walk stops stands in `readTarBz2`.
- **Files:** `internal/formats/untrusted` (the tar reader), `internal/formats/conda/condapkg/package.go`; spec `formats/conda.md`, `architecture.md` (R-ARCH-028).
- **Tests:** unit: one crafted archive of a few hundred bytes, 0.1 s.
- **What CI gains:** `make test` +0.1 s.
- **Builder-days [I]:** 2. **Depends on:** GAP-24, and the bundle FAILWORDS of the fix run. **Not at once with:** GAP-25, GAP-41.
- **From:** G6 · P-ARCHIVE-WALK.

#### GAP-24 · MALWARE-WALK-DEPTH

The malware walk reads past three levels and refuses an ambiguous zip.

- **Closes:** [H-2541](../../security/malware-scanning.md#h-2541--below-three-levels-a-gzip-xz-or-bzip2-stream-is-handed-to-clamd-whole), [H-4057](../../security/malware-scanning.md#h-4057--a-zip-reader-other-than-pythons-zipfile-may-find-members-the-scanner-does-not-read).
- **Change:** At depth three and below a gzip, xz or bzip2 stream is decompressed and its bytes handed on, `unpack_depth` when they begin with zstd or `ar` (`internal/malware/unpack/unpack.go:185`). A zip whose readers can disagree (several end records, bytes before it, disagreeing zip64 fields, a member only past the noted-header bound) is `unscannable` with `ambiguous_archive`.
- **Files:** `internal/malware/unpack/unpack.go`, `zip.go`; spec `malware-scanning.md` (R-MAL-007, Q-MAL-166); security `malware-scanning.md`.
- **Tests:** unit, under 2 s: five crafted archives under 4 KiB built in the test.
- **What CI gains:** `make test` +2 s.
- **Builder-days [I]:** 1.75. **Depends on:** —.
- **From:** G2 · G2-MAL-WALK.

#### GAP-25 · MALWARE-WALK-INNER

The malware walk opens zips and cpio at any level, and the streams ClamAV cannot read.

- **Closes:** [H-2540](../../security/malware-scanning.md#h-2540--a-zstd-stream-or-an-ar-archive-inside-a-zip-7z-or-cpio-is-read-by-nothing).
- **Change:** The walk streams every zip it meets by its local headers (stored, deflated, method 93), every cpio (newc, odc), and lz4, lzip and `compress` streams; zstd and `ar` inside them are opened. 7z and brotli (no magic) stay in the gap's text. The new decoders go into `internal/formats/untrusted` beside the zstd and xz readers.
- **Files:** `internal/malware/unpack` (a zip streamer beside `zip.go`, `cpio.go`), the decoders in `internal/formats/untrusted`; spec `malware-scanning.md`; security `malware-scanning.md`.
- **Tests:** unit, under 3 s: nested fixtures under 8 KiB built in the test.
- **What CI gains:** `make test` +3 s.
- **Builder-days [I]:** 2.75. **Depends on:** GAP-24. **Not at once with:** GAP-22, GAP-41.
- **From:** G2 · G2-MAL-INNER.

#### GAP-26 · MODEL-CHECK-FORMS

The model check judges GGUF chat templates, NumPy and Keras.

- **Closes:** [H-3061](../../security/malware-scanning.md#h-3061--a-gguf-files-chat-template-is-not-judged).
- **Narrows** (the heading stays with its rest): [H-3062](../../security/malware-scanning.md#h-3062--forms-of-a-model-file-the-model-check-does-not-read-are-judged-by-clamav-alone).
- **Change:** A GGUF `tokenizer.chat_template` that reaches interpreter internals is malicious; a `.npy` of objects and a `.npz` are walked as the pickle after their header; a `.keras` zip whose `config.json` holds a `Lambda` layer is malicious. H-3062 keeps its part 2 for GAP-27.
- **Files:** `internal/malware/modelcheck` (`gguf.go`, a `numpy.go`, a `keras.go`, `dangerous.go`); spec `malware-scanning.md` (R-MAL-044); security `malware-scanning.md`.
- **Tests:** unit, under 2 s: headers of a few hundred bytes, a two-entry zip.
- **What CI gains:** `make test` +2 s.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G2 · G2-MODEL-FORMS-1.

#### GAP-27 · MODEL-CHECK-NESTED

A pickle inside an archive is judged, and DDUF is split by range.

- **Closes:** [H-3062](../../security/malware-scanning.md#h-3062--forms-of-a-model-file-the-model-check-does-not-read-are-judged-by-clamav-alone), [H-3145](../../security/malware-scanning.md#h-3145--a-model-in-a-compressed-tar-or-a-dduf-file-above-clamavs-limits-stays-unscannable).
- **Change:** A pickle inside a `.tar.gz` or a zip that is not PyTorch's is walked. A zip of stored entries (DDUF) is split as a tar is: large stored members go to the model check by range, the rest to ClamAV.
- **Files:** `internal/malware/modelcheck` (`tar.go`, `zip.go`), `internal/malware/scanner/service.go` (`scanRanges`); spec `malware-scanning.md`; security `malware-scanning.md`.
- **Tests:** unit, under 2 s: stored zips of KB members with a lowered `max_file_size`.
- **What CI gains:** `make test` +2 s.
- **Builder-days [I]:** 2.5. **Depends on:** GAP-26.
- **From:** G2 · G2-MODEL-FORMS-2.

#### GAP-28 · SIGNATURE-TRUST

The trust step judges what it stores: expiry, a foreign timestamp authority, the count of anchors, npm's validator.

- **Closes:** [H-2478](../../security/artifact-signatures.md#h-2478--a-notation-signatures-signed-expiry-is-shown-and-never-judged), [H-2477](../../security/artifact-signatures.md#h-2477--an-installations-own-trust-root-that-knows-the-public-timestamp-authority-under-another-chain-turns-its-timestamps-invalid), [H-2476](../../security/artifact-signatures.md#h-2476--a-projects-anchors-are-not-counted-and-each-costs-the-installations-one-trust-job), [H-1205](../../spec/signatures.md#h-1205--between-a-change-of-the-identities-and-the-jobs-next-run-two-renditions-share-a-validator).
- **Change:** A Notation signature past its signed expiry reads `expired`. A root whose timestamp authority names a public leaf under another chain is refused at save. At most 32 anchors per project. An npm document's validator includes a digest of the identities its statement read.
- **Files:** `internal/signatures/scheme/notation`, `internal/signatures/anchors/sigstore.go`, `internal/signatures/store/anchors.go`, the npm document rendition of `internal/formats/npm`; spec `signatures.md`; security `artifact-signatures.md`.
- **Tests:** unit, under 2 s: fixtures generated in the test.
- **What CI gains:** `make test` +2 s.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G2 · G2-SIG-TRUST.

#### GAP-29 · ADVISORY-SYNC

An oversized advisory still blocks, and a lost worker is a failure of its sync.

- **Closes:** [H-575](../../security/vulnerability-scanning.md#h-575--a-record-that-is-rejected-is-not-applied), [H-523](../../security/vulnerability-scanning.md#h-523--a-sync-whose-worker-dies-records-no-failure).
- **Change:** A record rejected for its size is read again as a stream that keeps the identifier, kind, withdrawal and the `affected` names and ranges, and is applied in that form. The reaper's verdict on a sync attempt records `worker_lost` on the first ecosystem its checkpoint does not list as done.
- **Files:** `internal/vuln/sync` (`run.go`, `failure.go`, a reduced reader), the jobs reaper hook; spec `vulnerability-scanning.md`; security `vulnerability-scanning.md`.
- **Tests:** unit, under 3 s: a 9 MiB synthetic record built in memory (size is what is tested), a fake checkpoint.
- **What CI gains:** `make test` +3 s.
- **Builder-days [I]:** 1.75. **Depends on:** —.
- **From:** G2 · G2-VULN-SYNC.

#### GAP-30 · IMAGE-BLOCKS-AND-RELEASES

An image's block holds on `/files/`; the analyser version says what it read; a Debian remote names its releases.

- **Closes:** [H-811](../../security/image-scanning.md#h-811--the-block-of-an-image-is-the-block-of-its-manifest), [H-4387](../../security/image-scanning.md#h-4387--an-analysis-stays-when-only-a-library-of-the-analyser-changed), [H-2840](../../spec/vulnerability-scanning.md#h-2840--a-debian-remotes-suites-and-a-debian-version-name-no-release).
- **Change:** OCI's `ServeCheck` asks `RefuseImage` for a manifest or tag item, so `/files/` refuses a blocked image as the registry route does (`internal/formats/oci/handlers_manifest.go:188-192`; `servecheck.go` asks no block). The analyser version adds the libraries that read layers and package databases and a revision of Quader's analysis settings. A Debian remote's page and version card name each suite's release and its end of life.
- **First step:** a unit test of `/files/` on a blocked manifest; if it is refused already, H-811's sentence is STALE instead (G2's open point).
- **Files:** `internal/formats/oci/servecheck.go`, `internal/vuln/imagescan/grype.go`, `cmd/quader-grype`, the Debian remote's page under `web/`; spec `vulnerability-scanning.md`, `formats/debian.md`; security `image-scanning.md`.
- **Tests:** unit, under 2 s; renders of the Debian card, both schemes, wide and narrow.
- **What CI gains:** `make test` +2 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G2 · G2-VULN-SMALL.

#### GAP-31 · RPM-ROOTS

An RPM remote's roots are visible and its keys asked.

- **Closes:** [H-4179](../../spec/formats/rpm.md#h-4179--a-signing-upstreams-remote-without-keys-is-named-only-after-a-fill-stored-its-signature), [H-4009](../../spec/formats/rpm.md#h-4009--nothing-tells-a-client-that-a-remotes-signed-metadata-are-old), [H-4018](../../spec/formats/rpm.md#h-4018--a-remotes-refused-metadata-are-recorded-but-shown-nowhere), [H-4127](../../spec/formats/rpm.md#h-4127--the-connection-test-of-a-trees-top-that-is-no-preset-fails).
- **Change:** The index state API and the remote's screen list its roots (revision, last change, a refusal and its key). The setup snippet of a remote without keys whose upstream signs says that it rests on TLS. The connection test's file to try (Q-REPO-546) names a root's `repomd.xml`.
- **Files:** `internal/formats/rpm/setup.go`, `remote_unchecked.go`, the index state API (R-API-090), `web/src/app/` (the remote's index panel), `internal/proxy/upstream`; spec `formats/rpm.md`, `api-and-ui.md`.
- **Tests:** unit: the state's rows, the snippet, the probe (0.3 s); web unit under 1 s; renders of the remote's panel, both schemes, wide and narrow.
- **What CI gains:** `make test` +0.3 s; `make web-test` under 1 s.
- **Builder-days [I]:** 2. **Depends on:** —. **Not at once with:** GAP-56, GAP-76.
- **From:** G6 · P-RPM-ROOTS.

#### GAP-32 · PROVIDER-DRIFT

Quader's Terraform provider sees and shows what changed outside it.

- **Closes:** [H-3021](../../spec/terraform-provider.md#h-3021--a-stored-password-or-sensitive-header-replaced-outside-terraform-is-no-drift), [H-3022](../../spec/terraform-provider.md#h-3022--a-nullable-member-cannot-be-cleared-from-the-code), [H-3018](../../spec/terraform-provider.md#h-3018--an-update-whose-answer-was-lost-fails-as-changed-outside-terraform), [H-3031](../../spec/terraform-provider.md#h-3031--an-object-the-pipeline-imported-or-never-changed-carries-no-marker), [H-4380](../../spec/terraform-provider.md#h-4380--the-installations-theme-a-pipeline-sets-carries-no-marker).
- **Change:** The server keeps a write-only value's version and clears it when another writer replaces the value (H-3021, a password replaced outside Terraform, is drift). An absent nullable member plans a clear. A `412` after the provider's own retried update re-reads and succeeds when it matches. An import and an unchanged apply write the marker. The installation's theme carries a marker and the **Theme** section shows the pipeline's notice.
- **Files:** `internal/tfprovider/`, `internal/api/v1/` (the repository's write-only fields, the markers), the admin area's **Theme** under `web/`; spec `terraform-provider.md`, `api-and-ui.md`.
- **Tests:** unit of the provider against a stub server (ms); API unit (ms); web unit and renders of **Theme**.
- **What CI gains:** `make test` under 1 s; `make web-test` under 1 s.
- **Builder-days [I]:** 2.5. **Depends on:** —. **Not at once with:** GAP-4.
- **From:** G1 · TF-PROVIDER-DRIFT.

#### GAP-33 · ACCESS-SMALL

SCIM alone on an endpoint, an issuance's honest count, a trashed version's key, the presets' hosts.

- **Closes:** [H-2731](../../security/scim-provisioning.md#h-2731--the-scim-endpoint-must-be-reachable-from-the-identity-provider), [H-416](../../security/ci-federation.md#h-416--the-request-count-of-an-issuance-record-leaves-out-allowed-reads-that-are-not-audited), [H-3800](../../security/terraform.md#h-3800--after-a-backup-restore-a-version-that-lay-in-the-trash-across-a-promotion-names-the-retired-key), [H-3040](../../security/terraform.md#h-3040--the-extra-hosts-of-the-two-presets-are-not-confirmed-against-the-registries-live-answers).
- **Change:** A route family `scim` for `/api/v1/scim/v2/…` beside `ci_exchange`, so an endpoint can serve SCIM alone to the identity provider. The issuance's count is named `auditedRequests` with its sentence. The replay enqueues the re-signing job for each Terraform provider version it restores from the trash. One check of the presets' extra hosts against the live registries, the list corrected [R].
- **Files:** `internal/httpserver/surface.go`, `internal/config/` (endpoint surfaces), `internal/ci/issuances.go`, the CI view under `web/`, `internal/formats/terraform/` (the replay, the presets); spec `endpoints.md`, `ci-federation.md`, `formats/terraform.md`; security `scim-provisioning.md`, `ci-federation.md`, `terraform.md`.
- **Tests:** surface and config unit (ms); web unit and renders of the CI view; integration `terraform`: a restored trashed version names the current key (about 1 s, bytes).
- **What CI gains:** `make test` under 1 s; integration +1 s; `make web-test` under 1 s.
- **Builder-days [I]:** 2. **Depends on:** —. **Not at once with:** —.
- **From:** G1 · ACCESS-SMALL.

#### GAP-34 · LINK-AUDIT

Who obtains a file through a link is recorded, and a Bastion drops a link whose creator lost access.

- **Closes:** [H-2878](../../security/file-links.md#h-2878--a-bastion-serves-a-link-whose-creator-lost-access-until-its-kept-answer-ends), [H-3614](../../security/file-transfer.md#h-3614--a-link-by-checksum-records-no-download-of-the-file-it-was-decided-on).
- **Change:** A Bastion's kept link answer carries its creator's principal ID, and a `principal` feed entry naming the creator drops it, as a `grants` entry does. A deploy by checksum writes `artifact.downloaded` on the linked source and counts it when `audit.record_downloads` is on.
- **Files:** `internal/bastion/iface/marking.go`, `internal/bastion/engine/linkflow.go`, `internal/bastionmain/feed.go` (the entry), `internal/files/deploy_checksum.go`; security `file-links.md`, `file-transfer.md`; spec `bastion.md`.
- **Tests:** unit: `TestR_BAS_139_…` turned around (ms); integration `audit`: one linked deploy (about 1 s, bytes).
- **What CI gains:** `make test` under 1 s; integration +1 s.
- **Builder-days [I]:** 1. **Depends on:** —. **Not at once with:** GAP-7, GAP-8.
- **From:** G4 · G4-1.

#### GAP-35 · VSX-REMOTE-TRUST

An Open VSX remote trusts only the keys and hosts it was told to.

- **Closes:** [H-4511](../../spec/formats/vsx.md#h-4511--open-vsxs-key-comes-from-the-upstream-it-vouches-for), [H-4520](../../spec/formats/vsx.md#h-4520--a-remote-follows-a-redirect-to-any-host), [H-4439](../../spec/formats/vsx.md#h-4439--the-release-age-holds-no-exception-per-extension).
- **Change:** `vsx.upstreamKeys` pins the keys that may sign (the preset carries open-vsx.org's), and a removed key joins GAP-1's journaled key part. Redirects go only to the upstream's host and its `extraHosts`. A version's documents and web resources are admitted and paced by the download limits as its `.vsix` is (the malware gate already decides them, `internal/formats/vsx/assets.go:200-210`; H-4540's text narrows to the limits). An advanced-settings list of extension IDs that the release age skips (H-4439).
- **Files:** `internal/formats/vsx/` (`settings`, `presets`, `signatures`, `remote`, `routes`, `assets`, `releaseage`), `settings.schema.json`; spec `formats/vsx.md`.
- **Tests:** unit: a key outside the list, a redirect to a foreign host, the skip list (0.4 s); integration `vsxremote`: one case with the stub's second key, about 1 s, one tiny `.vsix`.
- **What CI gains:** `make test` +0.4 s; integration +1 s.
- **Builder-days [I]:** 3. **Depends on:** VSX-6 and VSX-7 landed (they own `signatures.go`, `filter.go` and the release age). **Not at once with:** GAP-62, GAP-63.
- **From:** G6 · P-VSX-TRUST, with the fold of H-4439.

#### GAP-36 · CRAN-SIGNATURES

A CRAN signature does not cover hidden members, and a reader without fill gets stored entries only.

- **Closes:** [H-4506](../../spec/formats/cran.md#h-4506--a-hidden-file-of-a-package-is-outside-its-sums-and-its-signature), [H-4560](../../spec/formats/cran.md#h-4560--a-direct-remote-shows-a-reader-who-may-not-fill-it-entries-it-cannot-fetch).
- **Change:** A signature over `SHA256` of a file with hidden members reads "not verified" and names them. A caller without fill on a direct remote gets the stored entries only.
- **Files:** `internal/formats/cran/pkgfile/sha256.go`, `signatures.go`, `served.go`; spec `formats/cran.md`.
- **Tests:** unit: a package with a hidden member (0.1 s); integration `cranremote`: a reader without fill (about 1 s).
- **What CI gains:** `make test` +0.1 s; integration +1 s.
- **Builder-days [I]:** 1. **Depends on:** CRAN-8 and CRAN-9 landed (`served.go` and the virtual's equal rule).
- **From:** G6 · P-CRAN-SIG.

#### GAP-37 · SMALL-BOUNDS

Small bounds: the importer's documents, anonymous upload sessions, a busy avatar decode.

- **Closes:** [H-2465](../../security/import.md#h-2465--a-sources-package-document-of-up-to-256-mib-is-decoded-with-no-bound-on-its-members), [H-592](../../security/upload-sessions.md#h-592--the-sessions-of-anonymous-callers-are-one-principals-they-share-each-others-sessions-and-one-cap), [H-641](../../security/user-avatars.md#h-641--the-deadline-is-wall-time-so-a-pod-that-is-starved-of-cpu-refuses-large-images).
- **Change:** The importer decodes a source document with a depth and member bound. An anonymous upload session's scope and cap are keyed by the client address (`/64`). An avatar decode stopped by its deadline answers a code that says the server was busy.
- **Files:** `internal/importer/client.go`, `internal/uploads/`, `internal/avatar/process.go`; security `import.md`, `upload-sessions.md`, `user-avatars.md`.
- **Tests:** unit each (ms, KiB).
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G4 · G4-9 with G4-3.

#### GAP-38 · DEV-STORE-IDENTITIES

The development stack's object store separates its roles.

- **Closes:** [H-566](../../spec/backup-and-restore.md#h-566--the-drill-uses-one-s3-login-for-the-blob-store-the-backup-target-and-the-restore), [H-768](../../security/data-and-secret-flow.md#h-768--the-dev-stack-archives-postgresql-with-the-blob-buckets-login).
- **Change:** The dev SeaweedFS gets one identity per role with bucket-scoped actions (the blob store; the backup target's writer; the restore's reader; the PITR archive), and `values-dev.yaml`, `values-restore.yaml` and `pitr.yaml` use them, so the existing drill shows R-BAK-015's and R-HA-023's separation.
- **First step:** start the dev SeaweedFS once with scoped actions to settle that it honours `Read:<bucket>` (G3 inferred it).
- **Files:** `deploy/dev/s3.yaml`, `deploy/dev/values-dev.yaml`, `deploy/dev/values-restore.yaml`, `deploy/dev/pitr.yaml`; security `data-and-secret-flow.md`; spec `backup-and-restore.md`; `docs/developer/local-profile.md`.
- **Tests:** no new test: the drill already runs and gains no time.
- **What CI gains:** none.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G3 · G3-P5 without H-1318.

#### GAP-40 · BADGES-PER-ENDPOINT

A status badge is read on the endpoint it names.

- **Closes:** [H-2495](../../security/status-badges.md#h-2495--the-job-reads-every-kept-address-as-the-default-endpoints-anonymous-caller), [H-2501](../../security/status-badges.md#h-2501--the-mark-is-the-door-the-page-is-read-from-the-snippet-names-the-base-url), [H-2500](../../security/status-badges.md#h-2500--a-snippet-may-name-a-bastion-whose-web-interface-is-off).
- **Change:** The badge job keys a kept picture by endpoint and address and reads it on that endpoint. The snippet names the endpoint the page is read through, and only Bastions whose web interface serves.
- **First step:** settle in the registration's fields how the main installation knows a Bastion's web interface (H-2500).
- **Files:** `internal/app/wire_status_badges.go`, `internal/statusbadge/`, `web/src/app/views/packages/status-badge-menu.ts`; security `status-badges.md`; spec `api-and-ui.md`.
- **Tests:** integration in process: two endpoints, one version hidden on one (about 1 s, bytes); web unit of the snippet (ms); renders of the panel.
- **What CI gains:** integration +1 s; `make web-test` under 1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G4 · G4-2.

#### GAP-41 · SHARED-READER-BOUNDS

A pool file whose name does not parse meets the rules, and a shared reader's bound carries its mark.

- **Closes:** [H-2468](../../security/remote-curation.md#h-2468--a-debian-pool-file-whose-name-does-not-parse-is-decided-by-no-rule), [H-4538](../../spec/remote-curation.md#h-4538--a-bound-of-the-shared-readers-carries-no-mark).
- **Change:** With any delivery rule on a Debian remote, a `pool/` file whose name does not parse is refused, and the classification folds case. The bounds of `internal/formats/untrusted` raise `payload_too_large` with `errs.WithBound` (name, limit, the count it stopped at), so the queue classes it `bound`, side Quader.
- **Files:** `internal/formathost/delivery_file.go`, `internal/formats/deb/paths.go`, `internal/formats/untrusted`; spec `remote-curation.md`; security `remote-curation.md`.
- **Tests:** unit (ms).
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1. **Depends on:** DL-WHY's last package landed (it owns the failure classes). **Not at once with:** GAP-22, GAP-25.
- **From:** G2 · G2-CUR-BOUNDS.

</details>

### B · Correctness and availability

<details><summary>21 packages, 43.5 builder-days [I]: GAP-42 to GAP-62</summary>

#### GAP-42 · BASTION-CATALOGUE

The Bastion catalogue's check times follow a rescan, and its documentation index is bounded.

- **Closes:** [H-2310](../../security/bastion.md#h-2310--a-versions-state-keeps-the-times-of-its-findings-check-from-its-packages-last-render), [H-2339](../../security/bastion.md#h-2339--a-replica-holds-every-public-packages-newest-documentation-entries-in-memory).
- **Change:** A vulnerability rescan or sync writes each affected public version's state with the check's time and database, as the malware rescan does (Q-MAL-133). The documentation index gets a bound of entries or bytes, a default in the field, counted and alerted when it cuts.
- **Files:** `internal/bastionmain/catalogue/`, `internal/bastion/catalogue/`, `internal/config/bastion_role.go`; spec `bastion.md`; security `bastion.md`.
- **Tests:** unit (ms); integration `bastion`: a rescan moves "checked at" of one version's state (about 2 s, bytes).
- **What CI gains:** `make test` under 1 s; integration +2 s.
- **Builder-days [I]:** 2. **Depends on:** —. **Not at once with:** GAP-4.
- **From:** G1 · BAS-CATALOGUE.

#### GAP-43 · BASTION-SMALL

Three small Bastion and limits fixes.

- **Closes:** [H-2544](../../security/bastion.md#h-2544--through-a-virtual-repository-an-official-image-of-docker-hub-typed-short-names-two-packages), [H-2275](../../spec/bastion.md#h-2275--the-main-installations-ratelimit-field-tells-a-nuget-or-galaxy-client-the-whole-wait), [H-2276](../../spec/bastion.md#h-2276--a-dotnet-restore-of-more-than-1000-packages-from-one-address-meets-the-edges-defaults).
- **Change:** A virtual OCI repository decides an official image's short name as the one package `library/<name>` when a member is a Docker Hub remote (Q-OCI-279). The limits' writer caps the RateLimit `t` at the format's `Retry-After` cap. One measurement, run once on a quiet host and written into the page: a signed-in `dotnet restore` of 1,000 packages through a Bastion behind its edge; the default rises if it passes 2,500 a second.
- **Files:** `internal/formats/oci/` (the virtual's decision), `internal/bastionmain/shape.go`, `internal/limits/httplimit/httplimit.go`, `deploy/helm/quader-bastion/values.yaml`; spec `bastion.md`, `formats/oci.md`; `docs/developer/bastion.md`.
- **Tests:** unit (ms) each; the measurement is no test (about 10 minutes once; it counts as a builder while it loads the host).
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —. **Not at once with:** GAP-4, GAP-57, GAP-59.
- **From:** G1 · BAS-SMALL.

#### GAP-44 · CURATION-LOOKUP

A catalogue lookup reads past a failed level and at a named root.

- **Closes:** [H-4273](../../spec/remote-curation.md#h-4273--a-level-whose-read-failed-holds-a-lookups-later-levels-for-an-hour), [H-4260](../../spec/remote-curation.md#h-4260--a-lookup-on-an-rpm-or-apk-remote-reads-only-the-roots-or-directories-the-remote-names).
- **Change:** A level that failed within the hour is passed over and named beside the answer. An advanced field "Read another root or directory" behind the disclosure (open.md's ROOT-FIELD).
- **Files:** the catalogue lookup of `internal/remotecuration`, `web/src/app/features/repositories/upstream`; spec `remote-curation.md`.
- **Tests:** unit (ms); renders of the tab, both schemes, wide and narrow.
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G2 · G2-CUR-LOOKUP.

#### GAP-45 · REPLICA-SELF-PROTECTION

A replica bounds its connections by memory and leaves a stuck heap gate.

- **Closes:** [H-2543](../../security/api-edge.md#h-2543--the-connection-cap-derives-from-max_in_flight-not-from-memory), [H-323](../../spec/architecture.md#h-323--a-replica-that-retains-memory-above-the-low-water-mark-refuses-every-request).
- **Change:** The connection cap is the smaller of 4 × `max_in_flight` and a share of the Go memory limit divided by 32.8 KiB. A heap gate closed past a bound of minutes turns the replica not live.
- **Files:** `internal/httpserver/conncap.go`, the heap gate, the liveness probe; spec `architecture.md`, `ha-and-helm.md`.
- **Tests:** unit of both with a fake clock and a fake limit (ms).
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G4 · G4-7.

#### GAP-46 · SHARED-LIMITS

One subject's transfers and Docker Hub's anonymous allowance are bounded.

- **Closes:** [H-2260](../../spec/usage-and-limits.md#h-2260--a-technical-tokens-transfers-can-hold-most-of-a-further-endpoints-request-slots-on-one-replica), [H-2263](../../spec/usage-and-limits.md#h-2263--an-anonymous-caller-can-spend-the-pulls-of-a-remote-of-docker-hub-for-every-caller-of-the-remote).
- **Change:** One subject's parallel transfers on a replica are bounded by half of the endpoint's `max_in_flight`. The Docker Hub preset without a credential fills the remote's anonymous `upstreamRequestsPerHour` ceiling with a share of Docker Hub's anonymous allowance.
- **Files:** the limits (R-LIM-024), `internal/formats/oci/format.go` (the presets); spec `usage-and-limits.md`; security `usage-and-limits.md`.
- **Tests:** unit (ms) each.
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G4 · G4-8.

#### GAP-47 · FOLLOWERS-STREAM

A client waiting on another's fetch streams the leader's spool.

- **Closes:** [H-2927](../../spec/repositories-and-proxy.md#h-2927--a-client-waits-without-a-byte-for-an-artifact-another-client-is-fetching-or-any-fetch-is-committing).
- **Change:** A follower and a waiter of a flight read the leader's spool as it grows, the last bytes held to verification as rule 2 of R-REPO-078 does for the leader's client. H-2928 (a range waits for the whole) stays accepted.
- **Files:** `internal/proxy/` (the flights); spec `repositories-and-proxy.md`.
- **Tests:** integration in process with a slow stub (KiB, about 2 s); unit of the spool reader (ms).
- **What CI gains:** `make test` under 1 s; integration +2 s.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G4 · G4-10.

#### GAP-51 · SKIP-UNREADABLE-ENTRY

One unreadable index entry does not take the rest (conda). Alpine's part landed with chain 33, RPM's with chain 34.

- **Closes:** GAP-51b: [H-4055](../../spec/formats/conda.md#h-4055--one-record-past-256-kib-fails-the-build-of-a-classic-index).
- **Landed, GAP-51a** (Q-APK-8170): an entry of an upstream's Alpine index that does not read is left out and counted, and the whole index is refused only where nothing of it reads or a bound of the whole file is met.
- **Landed, GAP-51c** (Q-RPM-9710): an entry of an upstream's RPM lists that does not read is left out and counted in the log, a name counts by its namespace and not by its prefix, and a virtual repository lists a package when all three of its entries read. The modules file is still refused whole (Q-RPM-210).
- **Change, GAP-51b:** The same rule, the owner's of H-4109 (CARGO-6), for the index reader of conda: an entry outside the grammar or past a per-entry bound is skipped and counted.
- **Order:** GAP-51b after the bundle CONDA.
- **Files:** `internal/formats/conda/repodata`; spec `formats/conda.md`.
- **Tests:** unit: one bad entry among two good ones (0.1 s, bytes).
- **What CI gains:** `make test` +0.1 s.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G6 · P-SKIP-ENTRY.

#### GAP-52 · ONE-CLOCK-STAMPS

`Last-Modified` of apk and Composer comes from one clock.

- **Closes:** [H-4119](../../spec/formats/alpine.md#h-4119--another-replica-dates-a-merged-index-by-its-own-clock), [H-4218](../../spec/formats/composer.md#h-4218--two-replicas-date-documents-by-their-own-clocks).
- **Change:** The per-replica stamp books become one table dated by the database's clock, keyed by the document's key and its content sum.
- **Files:** `internal/formats/apk/virtual.go`, `internal/formats/composer/dates.go`, a migration, a data port; spec `formats/alpine.md`, `formats/composer.md`.
- **Tests:** unit: two "replicas" over one store date one change alike (0.2 s); integration `apkvirtual`, `composerlocal`: one case each (about 1 s each).
- **What CI gains:** `make test` +0.2 s; integration +2 s.
- **Builder-days [I]:** 2.5. **Depends on:** —.
- **From:** G6 · P-STAMP.

#### GAP-53 · KEPT-FILTERED-RENDERING

A caller's filtered rendering is kept and shared by callers of one read set.

- **Closes:** [H-4044](../../spec/formats/conda.md#h-4044--a-caller-whose-read-depends-on-the-name-gets-a-large-classic-index-filtered-per-request), [H-4113](../../spec/formats/conda.md#h-4113--a-caller-whose-read-depends-on-the-name-gets-the-shard-index-rendered-per-request), [H-4130](../../spec/formats/conda.md#h-4130--a-caller-who-may-not-read-every-member-of-a-virtual-gets-its-classic-index-merged-per-request).
- **Change:** The rendition cache takes a key of the caller's read set (the grant set's fingerprint) beside the source's digest, so name-scoped callers share a rendering; conda's classic index, shard index and per-request merge use it.
- **Files:** the rendition cache of the formats' host, `internal/formats/conda/filter.go`, `handlers_built.go`, `virtual.go`; spec `formats/conda.md`, `architecture.md`.
- **Tests:** unit: two callers of one read set hit one rendering (0.2 s); integration `condaremote`: a name-scoped caller twice (about 1 s, a stub channel of a few names).
- **What CI gains:** `make test` +0.2 s; integration +1 s.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G6 · P-RENDER-1.

#### GAP-54 · KEPT-RENDERING-CRAN-GEMS

CRAN and RubyGems serve the kept filtered rendering with its ETag.

- **Closes:** [H-4537](../../spec/formats/cran.md#h-4537--a-caller-whose-read-depends-on-the-name-renders-each-list), [H-4238](../../spec/formats/rubygems.md#h-4238--a-caller-with-hidden-names-fetches-the-whole-versions-on-every-run).
- **Change:** CRAN's filtered index and `archive.rds`, and RubyGems' `versions`, come from GAP-53's cache with their ETag, so `304` and Bundler's `Range` work for a name-scoped caller.
- **Files:** `internal/formats/cran/filter.go`, `render.go`, `internal/formats/rubygems/handlers_remote.go`, `handlers_built.go`; spec `formats/cran.md`, `formats/rubygems.md`.
- **Tests:** integration `cranlocal`, `gemsremote`: a name-scoped caller asks twice (about 1 s each).
- **What CI gains:** integration +2 s.
- **Builder-days [I]:** 3. **Depends on:** GAP-53, and CRAN's last package landed.
- **From:** G6 · P-RENDER-2.

#### GAP-55 · MEMORY-GUARD-READS

Large reads of apk and RPM are charged to the memory guard.

- **Closes:** [H-4035](../../spec/formats/alpine.md#h-4035--the-connection-test-reads-an-upstreams-index-outside-the-memory-guard), [H-4017](../../spec/formats/rpm.md#h-4017--a-build-holds-one-roots-metadata-in-memory), [H-4137](../../spec/formats/rpm.md#h-4137--a-virtuals-build-holds-a-members-file-and-the-merged-files-in-memory).
- **Change:** The connection test's index read (apk) and the RPM build's and virtual build's frames are charged to `internal/workmem`, and so are the decode of an uploaded v3 package and the copies a virtual's merge makes of its entries (apk, reported by SRF-APKIDX-1's builder on 2026-12-23).
- **Files:** `internal/formats/apk/remote_probe.go`, `internal/formats/rpm/build`; spec `formats/alpine.md`, `formats/rpm.md`.
- **Tests:** unit: each charge with a tiny guard refuses (0.3 s).
- **What CI gains:** `make test` +0.5 s.
- **Builder-days [I]:** 3. **Depends on:** —. **Not at once with:** GAP-56.
- **From:** G6 · P-MEMGUARD.

#### GAP-56 · RPM-LONG-WORK

RPM's long work leaves the request.

- **Closes:** [H-4012](../../spec/formats/rpm.md#h-4012--a-change-of-the-folder-depth-holds-the-repository-while-it-moves-every-row), [H-4182](../../spec/formats/rpm.md#h-4182--a-cut-file-above-the-caches-bound-and-every-cut-after-an-hour-is-cut-again).
- **Change:** A change of the folder depth moves the rows in batches by a job after the update, the repository's build waiting for it. A per-replica bound on cuts running at once.
- **Files:** `internal/app/wire_rpm_index.go`, `internal/formatdata/rpm`, the cut in `internal/formats/rpm`; spec `formats/rpm.md`.
- **Tests:** unit: the bound (0.1 s); integration `rpmlocal`: a depth change of a repository of three packages (about 1 s).
- **What CI gains:** `make test` +0.1 s; integration +1 s.
- **Builder-days [I]:** 2. **Depends on:** —. **Not at once with:** GAP-31, GAP-55, GAP-76.
- **From:** G6 · P-RPM-LOAD.

#### GAP-57 · BASTION-PAIRS-AND-SHAPES

A Bastion keeps a format's paired documents together and Hex's error shape.

- **Closes:** [H-4016](../../spec/formats/rpm.md#h-4016--through-a-bastion-a-repomdxml-can-meet-the-signature-of-another-generation), [H-4456](../../spec/formats/hex.md#h-4456--through-a-bastion-mix-prints-only-the-status).
- **Change:** A format declares paired documents (`repomd.xml` with its `.asc`) that the Bastion fills and revalidates together. A seventh error shape, `erlang-term`, for Mix.
- **Files:** `internal/bastion`, `internal/formats/catalog/bastion.go`, the RPM and Hex descriptors; spec `bastion.md`, `formats/rpm.md`, `formats/hex.md`.
- **Tests:** unit in the Bastion: a pair revalidated together, the shape rendered (0.3 s).
- **What CI gains:** `make test` +0.3 s.
- **Builder-days [I]:** 2. **Depends on:** HEX-6 landed (the shape's user). **Not at once with:** GAP-43.
- **From:** G6 · P-BASTION.

#### GAP-58 · CONAN-REVISIONS

Conan's revisions are kept in bounds.

- **Closes:** [H-4343](../../spec/formats/conan.md#h-4343--an-unfinished-upload-keeps-its-files), [H-4344](../../spec/formats/conan.md#h-4344--no-rule-keeps-the-newest-revisions-of-a-version), [H-4395](../../spec/formats/conan.md#h-4395--a-copy-out-of-a-remote-brings-no-metadata-file-and-looks-for-archives-under-their-tgz-names-alone).
- **Change:** A sweep moves unfinished revisions older than a period to the trash can. A cleanup rule part keeps a version's newest N recipe revisions (advanced settings). A copy out of a remote takes `metadata/` and looks for `.txz` and `.tzst`.
- **Files:** `internal/formats/conan/complete.go`, `cleanup.go`, `copy.go`, the cleanup rule's schema; spec `formats/conan.md`.
- **Tests:** unit: the sweep's choice, the rule (0.2 s); integration `conanlocal`, `conanremote`: one case each (about 2 s).
- **What CI gains:** `make test` +0.2 s; integration +2 s.
- **Builder-days [I]:** 2.5. **Depends on:** —.
- **From:** G6 · P-CONAN-REVISIONS.

#### GAP-59 · GEMS-VIRTUAL

A RubyGems virtual follows its members at once.

- **Closes:** [H-4231](../../spec/formats/rubygems.md#h-4231--the-first-request-to-a-new-virtual-repository-waits-for-its-build), [H-4236](../../spec/formats/rubygems.md#h-4236--a-gem-new-in-a-member-reaches-a-virtual-a-build-interval-late), [H-4281](../../spec/formats/rubygems.md#h-4281--a-virtuals-info-can-come-from-another-member-than-its-versions-line).
- **Change:** Creating a virtual or a filtered remote enqueues its first build. A change in a member enqueues the builds of the virtuals that list it, as RPM's hook does. `info`, `.rz` and `.gem` come from the member the build chose.
- **Files:** `internal/formats/rubygems/build.go`, `virtual.go`, `hooks.go`; spec `formats/rubygems.md`.
- **Tests:** integration `gemsvirtual`: a push, then an install through the virtual (about 2 s, gems of a few hundred bytes).
- **What CI gains:** integration +2 s.
- **Builder-days [I]:** 2.5. **Depends on:** —. **Not at once with:** GAP-43.
- **From:** G6 · P-GEMS-VIRTUAL.

#### GAP-60 · CONDA-COPY-AND-SPECS

Conda's reserved key, copy, match specs and facts.

- **Closes:** [H-4040](../../spec/formats/conda.md#h-4040--a-project-with-the-key-t-cannot-carry-a-channel-conda-reads), [H-4102](../../spec/formats/conda.md#h-4102--a-copy-or-a-move-into-a-conda-repository-is-refused), [H-4150](../../spec/formats/conda.md#h-4150--a-match-spec-with-parentheses-or-a-pattern-is-read-as-unknown), [H-4151](../../spec/formats/conda.md#h-4151--the-facts-of-aboutjson-are-those-of-the-last-file-that-had-any).
- **Change:** The project key `t` is reserved. A copy into a channel reads the file before the commit and writes its record. The match spec reads parentheses and an inner `*`. A version's facts are recomputed on a removal and a restore.
- **Files:** the project key rules, `internal/formats/conda/copy.go`, `version`, `hooks.go`; spec `formats/conda.md`, `api-and-ui.md` (the reserved keys).
- **Tests:** unit: conda's own match-spec cases as a table, the facts (0.3 s); integration `condalocal`: a copy between channels (about 1 s).
- **What CI gains:** `make test` +0.3 s; integration +1 s.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G6 · P-CONDA.

#### GAP-61 · GEMS-YANK-AND-PROBE

`gem yank --platform` yanks one file; the connection test asks the index host.

- **Closes:** [H-4237](../../spec/formats/rubygems.md#h-4237--a-platforms-file-of-a-multi-platform-version-cannot-be-yanked-alone), [H-4279](../../spec/formats/rubygems.md#h-4279--the-connection-test-does-not-reach-indexrubygemsorg).
- **Change:** `gem yank --platform` yanks one platform's file. The connection test asks `index.rubygems.org` in a stage of its own.
- **Files:** `internal/formats/rubygems/yank.go`, `probe.go`; spec `formats/rubygems.md`.
- **Tests:** unit (0.2 s); integration `gemslocal`: a platform yank (about 1 s).
- **What CI gains:** `make test` +0.2 s; integration +1 s.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G6 · P-GEMS-SMALL.

#### GAP-62 · VSX-READS

Cheaper web resources, the versions route, a paced mirror (editor extensions).

- **Closes:** [H-4541](../../spec/formats/vsx.md#h-4541--a-web-resource-reads-the-stored-vsixs-directory-each-time), [H-4547](../../spec/formats/vsx.md#h-4547--open-vsxs-api-beyond-the-read-routes-is-not-served), [H-4441](../../spec/formats/vsx.md#h-4441--quader-keeps-no-count-of-the-upstreams-rate-limit).
- **Change:** A stored `.vsix`'s zip directory is kept per replica, bounded. `api/{ns}/{ext}/versions` is served from rows. A mirror pass is paced by the upstream's rate-limit headers.
- **Files:** `internal/formats/vsx/assets.go`, `restapi.go`, `routes.go`, `internal/mirror`; spec `formats/vsx.md`.
- **Tests:** unit: the kept directory, the route, the pacing at a fixed clock (0.3 s).
- **What CI gains:** `make test` +0.3 s.
- **Builder-days [I]:** 1.5. **Depends on:** VSX-8 landed (the mirror). **Not at once with:** GAP-35.
- **From:** G6 · P-VSX-READS.

</details>

### C · CI and tests

<details><summary>3 packages, 5 builder-days [I]: GAP-63 to GAP-65</summary>

#### GAP-63 · KIT-PLANNED-READS

Kit check 21 covers planned virtual reads.

- **Closes:** [H-1390](../../spec/bastion.md#h-1390--kit-check-21-does-not-serve-a-virtual-read-that-plans-its-members).
- **Change:** A kit resolver answers `Plan` with the case's members, served as their own hosts, so OCI's manifests and tag lists and Debian's indexes through a virtual are compared by check 21.
- **Files:** `internal/formats/formattest/`; spec `bastion.md`.
- **Tests:** kit unit, ms per format; a constant per format that plans (two today).
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —. **Not at once with:** GAP-35.
- **From:** G1 · KIT-PLAN.

#### GAP-64 · PROOFS-AND-MEASUREMENTS

Proofs of an alert and of Podman's mirror, and two measurements written down.

- **Closes:** [H-791](../../spec/ha-and-helm.md#h-791--the-sentinel-alert-is-tested-as-a-rule-not-as-an-alert-of-a-running-installation), [H-3923](../../spec/endpoints.md#h-3923--a-pull-through-mirror-with-a-path-is-shown-by-its-requests-not-by-containerd-podman-or-cri-o), [H-2497](../../security/status-badges.md#h-2497--what-githubs-image-proxy-does-with-the-answer-is-not-known-here), [H-2264](../../spec/usage-and-limits.md#h-2264--the-upstream-cost-of-an-act-was-counted-at-the-test-stubs-not-at-the-public-registries).
- **Change:** `TestAlerts_R_OPS_046_ValkeyOutage` waits for `QuaderValkeySentinelsDegraded` firing. One case in the OCI set: Podman pulls through a path mirror. One measurement each, run once on a quiet host and written into the pages: GitHub's image proxy against a badge, and each format's first act against its public registry.
- **Files:** `test/e2e` sets `alerts` and OCI; security `status-badges.md`; spec `usage-and-limits.md`, `operations-and-observability.md`.
- **Tests:** nightly `alerts`: +1 to 2 minutes; the OCI leg: about +20 s (one small image, Podman does it differently); the measurements are no tests.
- **What CI gains:** OCI e2e leg +20 s; nightly +2 minutes; no other format's leg.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G4 · G4-13.

#### GAP-65 · NIGHTLY-FUZZ

One nightly fuzz job for every format's readers, at a fixed budget.

- **Closes:** [H-4154](../../spec/formats/alpine.md#h-4154--no-nightly-run-fuzzes-apks-readers).
- **Change:** One job of the existing nightly workflow (`performance.yml`) runs the `Fuzz*` targets of every format in rotation within a fixed total budget (about 15 runner-minutes), so its cost stays constant with 25 formats; a crasher becomes a seed.
- **Files:** `.github/workflows/performance.yml`, a small runner under `internal/tools/`, `docs/developer/test-cost.md`.
- **Tests:** the nightly job only, a fixed budget; no push leg.
- **What CI gains:** nightly +15 runner-minutes, constant; no push leg.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G6 · P-FUZZ.

</details>

### D · Screens

<details><summary>15 packages, 30 builder-days [I]: GAP-66 to GAP-80</summary>

#### GAP-66 · ADMIN-FINDS

Property sets, a subtree's count, a visibility filter, the CI identity that owns a name.

- **Closes:** [H-2830](../../spec/storage.md#h-2830--a-projects-owner-chooses-a-repositorys-sets-only-among-those-it-already-has), [H-2831](../../spec/storage.md#h-2831--a-folders-change-below-it-names-no-count-before-it-is-saved), [H-1001](../../security/visibility.md#h-1001--restricting-a-level-closes-nothing-that-has-it), [H-2650](../../spec/authorization.md#h-2650--the-effective-read-cannot-say-which-ci-job-owns-a-name).
- **Change:** Property sets are listed without their repositories to a holder of `manage`. A bounded count of a folder's subtree is shown before **Also apply to everything below** is saved. The projects list takes a `visibility` filter. The effective read names the CI project identity that owns a name and reads `publish: owner` for it.
- **Files:** `internal/api/v1` (property sets, properties, the projects list, the effective read) and `openapi.yaml`, `web/` (repository settings, the folder editor, the projects list); spec `storage.md`, `api-and-ui.md`, `authorization.md`.
- **Tests:** unit and in-process API tests (ms); Vitest; renders of the touched screens, both schemes, wide and narrow.
- **What CI gains:** `make test` under 1 s; `make web-test` about 1 s.
- **Builder-days [I]:** 2.5. **Depends on:** —.
- **From:** G3 · G3-P6.

#### GAP-67 · SEARCH-LADDER

Every search gets the similar rung and an edit-distance rung.

- **Closes:** [H-2613](../../spec/api-and-ui.md#h-2613--the-other-searches-are-not-on-the-ladder-yet), [H-2614](../../spec/api-and-ui.md#h-2614--two-letters-swapped-in-a-short-word-are-not-found-as-a-similar-name).
- **Change:** Repositories, projects, users, groups, service accounts, tokens and the docs search get the similar rung of Q-API-500; an edit-distance rung (`fuzzystrmatch`) over the vocabulary finds a swap. A measurement once at 1,000,000 files, written down.
- **First step:** check that CloudNativePG's image ships `fuzzystrmatch` and that the database owner may create it.
- **Files:** `internal/api/v1/search_api.go`, `internal/meta/postgres/queries/search.sql`, a migration for the extension; spec `api-and-ui.md`.
- **Tests:** integration `search`, tiny rows (about 1 s per search kind); the measurement is no test.
- **What CI gains:** integration +7 s on the `search` leg.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G4 · G4-11.

#### GAP-68 · HELM-DEPENDENCIES-IN-OCI

A Helm chart's dependencies in an OCI repository show under **Used by**.

- **Closes:** [H-2221](../../spec/api-and-ui.md#h-2221--a-helm-chart-in-an-oci-repository-lists-its-dependencies-as-text).
- **Change:** The OCI format reads a chart artifact's `Chart.yaml` and records a dependency whose address is this installation's as a name for **Used by**.
- **Files:** `internal/formats/oci/` (the view's data); spec `formats/oci.md`, `formats/helm.md`.
- **Tests:** unit with a chart made by `helm package` (a fixture, KiB); integration about 1 s.
- **What CI gains:** `make test` under 1 s; integration +1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —. **Not at once with:** GAP-72.
- **From:** G4 · G4-12.

#### GAP-69 · SCREENS-LISTS

Lists and fields: the Files drawer's filter, members by search, the owners' IDs, the cards' least width.

- **Closes:** [H-2691](../../spec/api-and-ui.md#h-2691--the-drawers-repositories-are-a-list-of-every-readable-repository), [H-2661](../../spec/api-and-ui.md#h-2661--a-maintainers-person-field-loads-every-member-of-the-project-at-once), [H-2700](../../spec/api-and-ui.md#h-2700--an-owner-outside-the-projects-members-shows-the-avatar-its-reference-seeds), [H-4091](../../spec/api-and-ui.md#h-4091--every-lists-cards-share-one-least-width).
- **Change:** The Files drawer's repository filter becomes a matching field. The members read takes `q` and pages. The owners' read carries the principal's ID. A list declares its cards' least width.
- **Files:** `web/src/app/` (the Files drawer, the person field, the owners block, the data table), `GET /api/v1/projects/{projectKey}/members`; spec `api-and-ui.md`.
- **Tests:** web unit (ms); integration `members` (about 1 s); renders of the touched screens, both schemes, wide and narrow.
- **What CI gains:** integration +1 s; `make web-test` about 1 s.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G4 · G4-14.

#### GAP-70 · SCREENS-VERSIONS

Versions and images: a tag filter on the server, a failed signature check's badge, the changelog flag.

- **Closes:** [H-1930](../../spec/api-and-ui.md#h-1930--an-images-tags-past-the-hundred-its-row-names-are-not-shown-and-not-found-by-the-filter), [H-1848](../../spec/api-and-ui.md#h-1848--a-signature-check-that-failed-keeps-a-versions-page-on-the-fast-reads-for-minutes), [H-2143](../../spec/api-and-ui.md#h-2143--a-versions-changelog-is-announced-from-one-holder).
- **Change:** The list by content takes a tag filter on the server (Q-API-432). A failed signature check gets a badge state of its own, at the slow cadence. The changelog flag is true where any readable holder has one (R-UI-060).
- **Files:** the list by content, `SignatureBadgeState`, the R-UI-060 view; spec `api-and-ui.md`, `signatures.md`.
- **Tests:** integration in process: one manifest with 150 tags (about 1 s); unit Go and web (ms); renders.
- **What CI gains:** integration +1 s; `make web-test` under 1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G4 · G4-15.

#### GAP-71 · FORMAT-SCREENS

Small screen fixes of the older formats.

- **Closes:** [H-713](../../security/oci-remote.md#h-713--a-skipped-tag-is-not-shown-on-the-repositorys-status), [H-3426](../../spec/formats/maven.md#h-3426--a-relocation-is-shown-but-not-followed), [H-4285](../../spec/formats/oci.md#h-4285--the-package-lists-filters-and-its-sort-grade-still-read-a-build-cache-as-an-images-latest), [H-4266](../../spec/formats/nuget.md#h-4266--a-guarded-lookup-of-a-v2-id-whose-feed-the-remote-holds-in-part-answers-nothing-held), [H-2182](../../spec/formats/ansible.md#h-2182--the-screens-upload-needs-the-packages-family-on-the-uis-own-endpoint), [H-3554](../../spec/formats/huggingface.md#h-3554--a-name-the-upstream-deleted-keeps-its-last-commit-from-every-cleanup-rule).
- **Change:** A mirror's skipped versions on its status. **Moved to** links (Maven). The list's latest passes over a build cache. A partly held v2 feed answers its held pages. An upload is offered only where the page's endpoint serves its family (every format's upload dialog). An upstream-deleted Hugging Face name stops protecting its commit.
- **Files:** `internal/mirror/end.go`, the mirror status screen, `web/src/app/views/packages/maven-facts.ts`, `internal/meta/postgres/queries/package_view.sql`, `internal/formats/nuget/` (the lookup), the upload dialogs, `internal/formats/huggingface/cleanup.go`; spec `api-and-ui.md`, `formats/maven.md`, `formats/nuget.md`, `formats/huggingface.md`, `repositories-and-proxy.md`.
- **Tests:** web unit (about 1 s); integration statement tests (ms), `huggingfaceremote` (about 1 s); renders of the touched screens, both schemes, wide and narrow.
- **What CI gains:** integration +1 s; `make web-test` +1 s.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G5 · G5-SCREENS-1.

#### GAP-72 · IMAGE-AND-CHART-PAGES

What a page shows of an image's layer and a chart's images.

- **Closes:** [H-3141](../../spec/formats/oci.md#h-3141--a-tar-layers-entries-are-not-listed), [H-3301](../../spec/formats/helm.md#h-3301--the-images-of-a-chart-are-read-from-its-annotation-only-and-linked-to-no-finding).
- **Change:** The tab **Files** lists a tar layer's entries from the model check's walk. A chart's annotated images link the OCI repository that holds them and their grade.
- **Files:** `internal/formats/oci/view.go`, `internal/formats/helm/view.go`; spec `formats/oci.md`, `formats/helm.md`.
- **Tests:** unit; integration `oci`, `helm` (about 1 s each); renders.
- **What CI gains:** integration +2 s.
- **Builder-days [I]:** 3. **Depends on:** —. **Not at once with:** GAP-68.
- **From:** G5 · G5-FEATURES-1.

#### GAP-73 · MAVEN-CATALOG-AND-FLUTTER

Maven's archetype catalog and Flutter's storage.

- **Closes:** [H-3415](../../spec/formats/maven.md#h-3415--no-maven-index-and-no-archetype-catalog), [H-4325](../../spec/formats/pub.md#h-4325--flutters-sdk-downloads-are-not-served-by-the-format).
- **Decided by the deciding agent on 2026-12-26:** GAP-73a, the catalogue, size L, one migration (a column and a partial index, nothing filled), no screen, no change of the format contract. H-3415 holds. Two premises of the plan did not: a catalogue somebody uploads is refused today, and the packaging alone does not tell every archetype.
- **Change, GAP-73a:** `archetype-catalog.xml` is a computed document in every class. A local repository lists the archetypes it holds that the caller may read; a remote serves its upstream's catalogue, cut to what it would serve that caller, or what it holds; a virtual repository merges its members' parts in their order. An archetype is marked when its JAR is stored. An upload stays refused, with a sentence that says why and what to do instead. The catalogue alone gets a larger bound and is read as a stream.
- **Change, GAP-73b:** a generic remote preset of Flutter's storage with its setup line.
- **Order:** GAP-73a after the bundle REALFILES and SRF-REREAD-1; not in one chain with another migration unless the lander numbers them again.
- **First step:** write the spec lines first (R-MVN, R-PUB).
- **Files:** `internal/formats/maven/`, the generic presets, `internal/formats/pub/setup.go`; spec `formats/maven.md` (R-MVN), `formats/pub.md` (R-PUB), `formats/generic.md`.
- **Tests:** unit; integration `maven`, `genericremote` (about 0.5 s each).
- **What CI gains:** integration +1 s.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G5 · G5-FEATURES-2 without H-628.

#### GAP-74 · DEBIAN-MIRROR-EXTRAS

A Debian mirror keeps `dep11` and `cnf`.

- **Closes:** [H-628](../../spec/formats/debian.md#h-628--an-offline-mirror-serves-only-clients-whose-index-targets-it-keeps).
- **Change:** A Debian mirror keeps the `dep11` and `cnf` files of its suites (Q-DEB-17).
- **Files:** `internal/formats/deb/mirror.go`; spec `formats/debian.md`; security `deb-mirror.md`.
- **Tests:** unit; integration `debremote` (about 0.5 s).
- **What CI gains:** integration +0.5 s.
- **Builder-days [I]:** 1.5. **Depends on:** —. **Not at once with:** —.
- **From:** G5 · G5-FEATURES-2, H-628 split out.

#### GAP-75 · FACTS-AT-FILL

A Cargo remote's crate and a Composer version get their facts once at the fill.

- **Closes:** [H-4135](../../spec/formats/cargo.md#h-4135--a-remotes-crate-shows-no-description-license-or-readme), [H-4278](../../spec/formats/composer.md#h-4278--a-version-whose-archive-is-larger-than-16-mib-shows-no-readme).
- **Change:** A Cargo remote's fill reads the stored `.crate`'s `Cargo.toml` and README into its facts. Composer reads a version's README once at the upload or fill into its row.
- **Files:** `internal/formats/cargo` (the remote fill, `view.go`), `internal/formats/composer` (the view, the upload, the fill); spec `formats/cargo.md`, `formats/composer.md`.
- **Tests:** unit (0.2 s); integration `cargoremote`, `composerlocal`: one case each (about 1 s); renders of the version page.
- **What CI gains:** `make test` +0.2 s; integration +2 s.
- **Builder-days [I]:** 2. **Depends on:** —. **Not at once with:** —.
- **From:** G6 · P-FACTS-AT-FILL.

#### GAP-76 · RPM-REMOTE-VIEW

A remote's RPM version is described.

- **Closes:** [H-4145](../../spec/formats/rpm.md#h-4145--a-remotes-version-is-not-described).
- **Change:** The remote's parse keeps a version's entries of `primary` and `other` for `repodata.Describe`.
- **Files:** `internal/formatdata/rpm` (the remote parse), `internal/formats/rpm/remote.go`, `view.go`; spec `formats/rpm.md`.
- **Tests:** unit (0.2 s); integration `rpmremote`: a remote version's page data (about 1 s); renders of the version page.
- **What CI gains:** `make test` +0.2 s; integration +1 s.
- **Builder-days [I]:** 2. **Depends on:** —. **Not at once with:** GAP-31, GAP-56.
- **From:** G6 · P-RPM-REMOTE-VIEW.

#### GAP-77 · CARGO-VIEW

Cargo's search count, a literal with build metadata, a RUSTSEC record's licence.

- **Closes:** [H-4133](../../spec/formats/cargo.md#h-4133--a-virtuals-search-counts-a-crate-once-per-member), [H-4134](../../spec/formats/cargo.md#h-4134--a-version-with-build-metadata-is-named-by-a-glob-or-a-range-never-a-literal), [H-4141](../../spec/formats/cargo.md#h-4141--a-rustsec--record-names-both-of-rustsecs-licences-not-its-own).
- **Change:** A virtual's search counts distinct names after claims. A literal version with build metadata is accepted by the exposure validator. A RUSTSEC record names its own licence.
- **Files:** `internal/formats/cargo/search_virtual.go`, `exposure.go`, `internal/vuln/advisory/source.go`, the OSV import; spec `formats/cargo.md`, `vulnerability-scanning.md`.
- **Tests:** unit (0.3 s).
- **What CI gains:** `make test` +0.3 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G6 · P-CARGO-VIEW.

#### GAP-78 · APK-SCREENS

apk's setup line and per-architecture facts.

- **Closes:** [H-4147](../../spec/formats/alpine.md#h-4147--the-setups-line-names-the-hosts-branch-not-where-a-local-repositorys-packages-stand), [H-4148](../../spec/formats/alpine.md#h-4148--a-versions-facts-are-those-of-its-first-file), [H-4138](../../spec/formats/alpine.md#h-4138--a-noarch-package-of-an-openwrt-feed-is-recorded-under-the-feeds-name).
- **Change:** A local's or virtual's snippet names the directories its rows hold. A version shows per-architecture facts where its files differ. A `noarch` package of an OpenWrt feed is recorded as `noarch`.
- **Files:** `internal/formats/apk/setup.go`, `view.go`, `upload.go`; spec `formats/alpine.md`.
- **Tests:** unit (0.3 s); renders of the version page and the setup, both schemes, wide and narrow.
- **What CI gains:** `make test` +0.3 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G6 · P-APK-SCREENS.

#### GAP-79 · PRESET-HEADERS

A preset sends what its upstream asks (Packagist's contact, Anaconda's terms header).

- **Closes:** [H-4225](../../spec/formats/composer.md#h-4225--the-project-upstreams-packagist-sends-packagist-no-contact), [H-4048](../../spec/formats/conda.md#h-4048--anacondas-acceptance-header-does-not-reach-anaconda-through-a-remote).
- **Change:** `upstream/packagist` sends a contact from an installation setting. A remote of `repo.anaconda.com` made from the preset whose terms were accepted (Q-CONDA-13) sends `Anaconda-ToS-Accept`.
- **First step:** check once whether Anaconda refuses a request without its header (G6's open point).
- **Files:** the presets of `internal/formats/composer` and `internal/formats/conda`, an installation setting; spec `formats/composer.md`, `formats/conda.md`.
- **Tests:** unit: the request's headers (0.2 s).
- **What CI gains:** `make test` +0.2 s.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G6 · P-PRESET-HEADERS.

#### GAP-80 · RENDER-AND-LINT-CHECKS

A render check for the space after a list, and an i18n lint for a label after a colon.

- **Closes:** [H-4143](../../spec/api-and-ui.md#h-4143--an-action-against-the-box-above-it-is-found-by-no-check), [H-4144](../../spec/api-and-ui.md#h-4144--a-label-and-its-count-in-a-template-are-kept-by-hand).
- **Change:** A render check that an action or box after a list or card keeps the paragraph space. The i18n lint fails a template label whose interpolation follows a colon and a plain space.
- **Files:** the render checks, the i18n lint; spec `api-and-ui.md`.
- **Tests:** unit of each check on fixtures (ms).
- **What CI gains:** `make test` under 1 s; the layout legs run the new check.
- **Builder-days [I]:** 1. **Depends on:** GAP-69 and GAP-70 (their screens pass first).
- **From:** G4 · G4-16.

</details>

### E · Documentation and stale headings

<details><summary>9 packages, 10 builder-days [I]: GAP-81 to GAP-89</summary>

#### GAP-81 · STALE-AND-WRONG-TEXTS

Headings the code already closed go, and texts the triage found wrong are corrected.

- **Deletes:** [H-442](../../spec/bastion.md#h-442--a-401-states-the-subject-as-invalid-whether-the-credential-was-rejected-or-none-was-sent), [H-2060](../../security/data-and-secret-flow.md#h-2060--an-address-stored-before-rule-7-keeps-its-query), [H-2800](../../spec/backup-and-restore.md#h-2800--resume-deletions-does-not-check-that-the-old-installation-is-stopped), [H-4011](../../spec/formats/rpm.md#h-4011--a-change-of-the-folder-depth-is-taken-without-its-check), [H-4241](../../spec/formats/rubygems.md#h-4241--versions-names-a-version-a-delivery-rule-refuses), [H-567](../../spec/backup-and-restore.md#h-567--hand-written-journal-objects-are-tried-at-replay-level-not-through-the-restore-job-on-a-cluster), [H-4010](../../spec/repositories-and-proxy.md#h-4010--after-the-update-that-brings-r-repo-080-a-debian-repository-has-no-signing-key-until-a-manager-rotates).
- **Narrows:** [H-2314](../../security/bastion.md#h-2314--a-narrowing-reaches-a-bastions-pages-only-at-its-next-poll-after-the-run), [H-1003](../../security/image-scanning.md#h-1003--the-analyser-is-an-upstream-build-with-the-vulnerabilities-of-its-day), [H-1194](../../security/artifact-signatures.md#h-1194--a-gate-that-accepts-any-anchor-passes-what-any-identity-of-the-public-sigstore-signed).
- **Change:** Delete the seven headings that are stale and narrow the three that keep a rest (rows below). Correct the texts the triagers found wrong where no code package touches them: H-451's "the engine does not use `Cache.OpenRange`" and H-3648's "verified on every read" (both wrong for xorb reads, `internal/bastion/engine/xet.go:185-196`) unless GAP-4 has landed; H-432's state (live: `edgeLimit.enabled` is `true` by default, `deploy/helm/quader-bastion/values.yaml:296`); the three misfiled bullets under H-2995 and the stray sentences at the end of H-3034 (`terraform-provider.md`); H-1108's and H-1661's states and the missing marks of H-811, H-814 to H-817 and H-873 (G2's notes); H-1277's stale sentence on pub (`TestR_PUB_024_R_STOR_071_PubChecksALink` exists, `test/e2e/pub_test.go:391`); H-329's two named loops (twenty exist); H-3624 narrowed to a secret under a neutral name; H-2224's list of four formats; H-326's bullet on tokens of before the rule; H-3233's count of signature kinds (five, if GAP-14 has not landed); H-2118 moved beside H-2117; H-3226 and H-4397 joined into one heading; `### Q-CONDA-73` moved from conda's `What this does not cover` to its decisions; the states of the headings that stay and still say "dormant until CARGO-3, CONDA-6 or GEMS-2" (G6's rows read `dormant → live`; those packages landed), and Hex's headings that say **Live** before their HEX package has landed (G6's rows read `live → dormant until HEX-n`), if Hex is not whole by then.
- **Files:** the spec and security pages of the rows named; `docs/security/README.md`'s index of gaps (generated by `go run ./internal/tools/coverage`).
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1. **Depends on:** — (no code package closes the headings it touches); never beside another documentation package.
- **From:** every group's notes.

#### GAP-82 · DUPLICATES-MERGED

One mechanism, one heading.

- **Narrows:** [H-555](../../spec/backup-and-restore.md#h-555--the-run-history-is-only-as-trustworthy-as-the-backup-role).
- **Change:** Each duplicate heading below goes; a sentence only it held joins the heading it duplicates, and every link to it is pointed there. H-555 is narrowed instead: its part (1) becomes a link to H-46, its parts (2) and (3) stay. H-1380 and H-2484 join H-385 as narrowed by GAP-8.
- **Files:** the spec and security pages of the rows named, every page that links them (`grep -rn 'H-<n>' docs/`).
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1.5. **Depends on:** GAP-8 (for H-1380 and H-2484); never beside another documentation package.
- **From:** the DUP rows of every group.

| Duplicate (goes) | Kept heading |
|---|---|
| [H-2520](../../security/bastion.md#h-2520--a-bastion-that-cannot-reach-the-main-installation-serves-a-repository-disabled-meanwhile-until-its-grace-ends) | [H-383](../../spec/bastion.md#h-383--during-the-grace-period-a-token-revoked-at-the-main-installation-reads-on-at-the-bastion) |
| [H-1341](../../security/bastion-handover.md#h-1341--a-handed-data-key-and-write-access-to-the-bucket-make-segments-of-that-object-that-a-ranged-read-accepts) | [H-1301](../../security/stored-content-format.md#h-1301--a-holder-of-a-storage-key-can-write-objects-that-authenticate) |
| [H-1344](../../security/bastion-handover.md#h-1344--a-handover-shows-a-bastion-where-the-main-installations-objects-lie) | [H-1281](../../security/download-links.md#h-1281--a-link-names-the-stores-address-its-bucket-the-object-key-and-the-signing-keys-id) |
| [H-389](../../spec/bastion.md#h-389--without-valkey-a-block-and-a-counter-hold-on-one-replica-only) | [H-2449](../../security/bastion.md#h-2449--without-valkey-every-limit-and-block-counts-per-replica) |
| [H-1380](../../spec/bastion.md#h-1380--changes-the-feed-does-not-carry-reach-registry-token-and-package-narrowed-readers-within-the-revalidation-periods-no-longer-at-their-next-read) | [H-385](../../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period), [H-1102](../../spec/bastion.md#h-1102--the-bastion-serves-what-it-cached-for-up-to-ten-minutes-after-the-switch-is-turned-on) |
| [H-2272](../../spec/bastion.md#h-2272--a-churn-of-distinct-artifacts-still-evicts-the-working-set-and-crosses-the-transfer-network) | [H-2290](../../security/bastion.md#h-2290--the-protected-markers-are-neither-signed-nor-hard-to-earn), [H-2289](../../security/bastion.md#h-2289--a-bastion-that-was-taken-over-ignores-its-throughput-cap) |
| [H-3565](../../security/ci-federation.md#h-3565--a-projects-pipeline-can-give-lasting-access-in-its-project) | [H-2981](../../spec/ci-federation.md#h-2981--a-provisioning-pipeline-can-give-lasting-access-to-others) |
| [H-3566](../../security/ci-federation.md#h-3566--whoever-may-push-the-pinned-branch-acts-as-the-projects-owner) | [H-2982](../../spec/ci-federation.md#h-2982--whoever-may-push-the-pinned-branch-provisions-the-installation) |
| [H-2403](../../security/malware-scanning.md#h-2403--the-scan-controllers-capacity-follows-what-the-clusters-dns-lists) | [H-1108](../../security/malware-scanning.md#h-1108--with-tlsenabled-false-the-malware-scanners-links-are-not-authenticated) |
| [H-478](../../security/vulnerability-scanning.md#h-478--the-integrity-guards-bound-a-damaged-source-not-a-malicious-one) | [H-309](../../spec/vulnerability-scanning.md#h-309--advisory-data-is-not-signed) |
| [H-479](../../security/vulnerability-scanning.md#h-479--the-sources-reach-their-address-through-a-proxy-the-egress-rules-cannot-see) | [H-40](../../spec/operations-and-observability.md#h-40--outbound-address-checks-are-weaker-through-an-outbound-proxy) |
| [H-487](../../security/vulnerability-scanning.md#h-487--the-nuget-pages-absences-tell-internal-names-apart) | [H-486](../../security/vulnerability-scanning.md#h-486--a-reader-of-an-npm-repository-can-tell-internal-names-from-the-audit) |
| [H-4276](../../security/vulnerability-scanning.md#h-4276--a-reader-of-a-composer-repository-can-tell-internal-names-from-the-advisories) | [H-486](../../security/vulnerability-scanning.md#h-486--a-reader-of-an-npm-repository-can-tell-internal-names-from-the-audit) |
| [H-4164](../../security/artifact-signatures.md#h-4164--an-apk-packages-signature-over-sha-1-reads-verified) | [H-4025](../../spec/formats/alpine.md#h-4025--a-v2-package-is-held-to-a-sha-1-identity) |
| [H-1186](../../spec/signatures.md#h-1186--a-policy-engine-that-demands-a-log-or-a-timestamp-cannot-verify-quaders-attestations) | [H-1189](../../security/artifact-signatures.md#h-1189--the-time-and-the-facts-of-an-attestation-are-quaders-own-claim) |
| [H-13](../../spec/storage.md#h-13--deduplication-reveals-the-existence-of-known-content-through-upload-timing) | [H-552](../../spec/storage.md#h-552--a-deduplication-hit-across-projects-can-be-told-apart-by-its-timing) |
| [H-3925](../../security/egress.md#h-3925--a-connection-tests-exchange-hides-a-secret-only-in-the-forms-it-knows) | [H-2000](../../security/data-and-secret-flow.md#h-2000--a-credential-an-upstream-returns-in-a-form-not-foreseen-is-shown) |
| [H-393](../../spec/authorization.md#h-393--a-project-administrator-with-managerepositories-probes-the-addresses-the-outbound-rules-allow) | [H-282](../../security/egress.md#h-282--the-upstream-test-tells-its-caller-what-it-sees-of-an-address) |
| [H-2484](../../security/visibility.md#h-2484--a-deleted-unlisted-file-is-served-by-a-bastion-until-it-revalidates) | [H-385](../../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period) |
| [H-121](../../security/audit.md#h-121--a-secret-the-scrubber-does-not-recognise-is-stored-in-event-details) | [H-3630](../../security/data-and-secret-flow.md#h-3630--a-credential-of-an-unknown-shape-in-free-text-reaches-a-support-bundle) |
| [H-43](../../spec/api-and-ui.md#h-43--general-api-rate-limits-are-per-replica) | [H-113](../../security/api-edge.md#h-113--the-fallback-share-is-approximate), [H-112](../../security/api-edge.md#h-112--a-counter-lost-in-a-valkey-failover-restarts-and-valkey-write-access-moves-the-limits) |
| [H-3519](../../security/huggingface.md#h-3519--a-xorb-link-reads-its-range-of-a-file-for-whoever-holds-it-until-it-expires) | [H-2961](../../security/terraform.md#h-2961--a-download-grant-works-for-whoever-holds-its-url-until-it-expires) |
| [H-2466](../../security/oci-manifests.md#h-2466--a-holder-of-deploy-without-read-learns-from-a-manifest-push-which-blobs-an-image-holds-and-their-sizes) | [H-209](../../security/file-transfer.md#h-209--a-holder-of-deploy-without-read-learns-whether-a-file-exists) |
| [H-2464](../../security/oci-registry.md#h-2464--one-anonymous-token-request-makes-a-replica-look-up-to-16-unknown-repository-names-in-postgresql) | [H-155](../../security/file-transfer.md#h-155--the-first-request-for-an-unknown-repository-key-costs-a-query-that-a-known-key-does-not) |
| [H-4180](../../spec/formats/helm.md#h-4180--a-caller-with-read-of-some-charts-and-deploy-of-others-fills-a-frozen-helm-remotes-index) | [H-4183](../../spec/formats/ansible.md#h-4183--a-caller-with-read-of-some-roles-and-deploy-of-others-fills-a-frozen-ansible-remotes-api-root-role-lookup-and-role-search) |
| [H-4252](../../spec/formats/maven.md#h-4252--an-sbt-plugin-found-only-in-an-ivy-repository-does-not-resolve) | [H-3413](../../spec/formats/maven.md#h-3413--ivy-layouts-are-not-served) |
| [H-4049](../../spec/formats/conda.md#h-4049--a-local-index-above-an-eighth-of-the-rendition-budget-is-rendered-on-every-request) | [H-3303](../../spec/formats/helm.md#h-3303--a-large-local-index-is-rendered-whole-after-every-change-on-every-replica) |
| [H-4435](../../spec/formats/vsx.md#h-4435--a-blocked-newest-version-is-still-listed) | [H-311](../../spec/vulnerability-scanning.md#h-311--a-block-refuses-the-download-not-the-resolution-or-an-earlier-install) |

#### GAP-83 · LIMITS-ACCESS-AND-CORE

The accepted limits of the access edges and the platform core (G1, G3) move into their pages' normative text.

- **Change:** For each heading below (a spec page's accepted limit of class ux, correctness, ops or doc): the limit is written as a sentence into the requirement it limits, with the decision it rests on (the row's evidence names it), or into the page's `## Deferred` where it is a feature not built; the heading goes, and the link the security page of its mechanism keeps under its number goes with it. A row whose text turns out to carry a risk a reader must weigh stays and is named in the report.
- **Files:** the spec pages of the rows below and the security pages that link them.
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1. **Depends on:** GAP-82; never beside another documentation package.
- **From:** the ACCEPT rows of the group, by the rule of the decisions.

| Page | Headings that move into the text |
|---|---|
| `spec/bastion.md` | [H-384](../../spec/bastion.md#h-384--a-version-newly-published-appears-at-the-bastion-only-after-the-metadata-period), [H-391](../../spec/bastion.md#h-391--download-events-lost-to-a-full-buffer-a-crash-or-an-ephemeral-spool-are-missing-from-the-audit), [H-437](../../spec/bastion.md#h-437--a-bastion-tokens-last-use-is-one-value-per-token-at-the-granularity-of-the-last-used-buffer), [H-439](../../spec/bastion.md#h-439--download-events-enter-the-audit-trail-with-the-time-the-bastion-reports), [H-441](../../spec/bastion.md#h-441--absent-rests-on-the-notes-of-the-cores-lookups-not-on-the-routes), [H-454](../../spec/bastion.md#h-454--the-gauge-of-blocked-addresses-counts-the-blocks-a-replica-knows), [H-1243](../../spec/bastion.md#h-1243--a-plain-index-path-of-a-debian-remote-without-by-hash-can-disagree-with-the-inrelease-a-bastion-serves), [H-1247](../../spec/bastion.md#h-1247--the-certificate-admission-of-the-clamav-definitions-does-not-reach-a-bastion), [H-1290](../../spec/bastion.md#h-1290--a-miss-streamed-before-the-object-store-refused-its-commit-is-marked-as-counted), [H-1325](../../spec/bastion.md#h-1325--a-change-of-the-cache-key-loses-the-download-events-spooled-under-the-old-layout), [H-1480](../../spec/bastion.md#h-1480--the-bastions-screen-shows-what-the-main-installation-can-sign-not-what-a-bastion-can-read), [H-2274](../../spec/bastion.md#h-2274--the-main-installation-counts-no-handover-and-the-bastion-counts-only-its-fills-by-class), [H-2407](../../spec/bastion.md#h-2407--a-bastions-grade-in-a-list-says-nothing-of-when-and-against-which-database-it-was-checked), [H-3735](../../spec/bastion.md#h-3735--during-a-rolling-update-that-moves-a-bound-host-a-bastion-can-follow-a-replica-with-the-old-binding) |
| `spec/terraform-provider.md` | [H-2984](../../spec/terraform-provider.md#h-2984--a-provider-and-a-server-of-different-versions-only-warn), [H-3032](../../spec/terraform-provider.md#h-3032--the-notice-names-the-choice-not-the-code-that-declares-the-object-today) |
| `spec/backup-and-restore.md` | [H-557](../../spec/backup-and-restore.md#h-557--a-replay-writes-no-audit-event-per-changed-object) |
| `spec/storage.md` | [H-2578](../../spec/storage.md#h-2578--an-instance-wide-cleanup-rule-reaches-a-repository-created-again-under-an-included-name), [H-2810](../../spec/storage.md#h-2810--properties-at-deploy-through-a-registry-address-need-the-header), [H-3526](../../spec/storage.md#h-3526--a-configuration-change-while-a-copy-runs-fails-the-whole-copy) |
| `spec/authorization.md` | [H-398](../../spec/authorization.md#h-398--a-failed-project-delete-can-leave-the-project-without-some-of-its-policies), [H-2651](../../spec/authorization.md#h-2651--the-effective-read-names-a-group-not-its-members) |

#### GAP-84 · LIMITS-SUPPLY-CHAIN

The accepted limits of the supply chain (G2) move into their pages' normative text.

- **Change:** For each heading below (a spec page's accepted limit of class ux, correctness, ops or doc): the limit is written as a sentence into the requirement it limits, with the decision it rests on (the row's evidence names it), or into the page's `## Deferred` where it is a feature not built; the heading goes, and the link the security page of its mechanism keeps under its number goes with it. A row whose text turns out to carry a risk a reader must weigh stays and is named in the report.
- **Files:** the spec pages of the rows below and the security pages that link them.
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1. **Depends on:** GAP-82; never beside another documentation package.
- **From:** the ACCEPT rows of the group, by the rule of the decisions.

| Page | Headings that move into the text |
|---|---|
| `spec/malware-scanning.md` | [H-2405](../../spec/malware-scanning.md#h-2405--the-coverage-and-the-settings-backlog-are-minutes-old) |
| `spec/vulnerability-scanning.md` | [H-981](../../spec/vulnerability-scanning.md#h-981--a-packages-grade-is-its-latest-versions), [H-2630](../../spec/vulnerability-scanning.md#h-2630--an-ending-dismissal-tells-nobody-in-advance), [H-2912](../../spec/vulnerability-scanning.md#h-2912--a-debian-advisory-that-names-a-claimed-package-records-no-claimed-name-match) |
| `spec/signatures.md` | [H-1176](../../spec/signatures.md#h-1176--without-a-current-p-256-signing-identity-npm-audit-signatures-through-a-virtual-npm-repository-reports-local-packages-as-missing-a-registry-signature), [H-1183](../../spec/signatures.md#h-1183--npm-audit-signatures-reports-a-local-version-as-missing-until-quader-has-signed-it), [H-1184](../../spec/signatures.md#h-1184--npm-audit-signatures-needs-the-public-sigstore-tuf-repository-before-it-asks-quader), [H-1185](../../spec/signatures.md#h-1185--an-image-with-an-older-cosign-signature-gets-quaders-attestation-only-through-the-api), [H-1204](../../spec/signatures.md#h-1204--after-a-retirement-a-cached-document-carries-a-signature-whose-key-the-keys-endpoint-no-longer-lists), [H-1224](../../spec/signatures.md#h-1224--a-virtual-repositorys-member-refused-and-the-version-list-show-one-gate-each), [H-1238](../../spec/signatures.md#h-1238--under-a-refused-image-index-the-tags-file-names-no-platforms-decision), [H-1540](../../spec/signatures.md#h-1540--docker-podman-and-the-kubelet-show-no-text-while-a-signature-is-being-checked), [H-1541](../../spec/signatures.md#h-1541--ansible-galaxy-shows-only-the-status-of-a-refusal-of-an-archive-that-no-repository-stored-before) |
| `spec/remote-curation.md` | [H-1884](../../spec/remote-curation.md#h-1884--an-account-that-lifts-an-upstreams-limit-is-offered-only-where-the-preset-says-so), [H-1975](../../spec/remote-curation.md#h-1975--the-rows-latest-and-the-opened-packages-latest-tag-come-from-two-answers), [H-2022](../../spec/remote-curation.md#h-2022--a-switchs-row-shows-the-servers-answer-for-at-most-30-s-while-the-catalogue-lags), [H-2023](../../spec/remote-curation.md#h-2023--the-summary-counts-against-the-replicas-snapshot-allow-stored-against-the-stored-rules), [H-2031](../../spec/remote-curation.md#h-2031--a-moved-tags-earlier-images-stay), [H-4268](../../spec/remote-curation.md#h-4268--a-reader-in-onlyallowed-finds-a-role-whose-allow-names-its-id-only-by-that-id), [H-4483](../../spec/remote-curation.md#h-4483--a-fetch-that-is-no-exchange-of-the-engine-keeps-the-class-its-format-gives) |

#### GAP-85 · LIMITS-SURFACES

The accepted limits of the platform's features and surfaces (G4) move into their pages' normative text.

- **Change:** For each heading below (a spec page's accepted limit of class ux, correctness, ops or doc): the limit is written as a sentence into the requirement it limits, with the decision it rests on (the row's evidence names it), or into the page's `## Deferred` where it is a feature not built; the heading goes, and the link the security page of its mechanism keeps under its number goes with it. A row whose text turns out to carry a risk a reader must weigh stays and is named in the report.
- **Files:** the spec pages of the rows below and the security pages that link them.
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1. **Depends on:** GAP-82; never beside another documentation package.
- **From:** the ACCEPT rows of the group, by the rule of the decisions.

| Page | Headings that move into the text |
|---|---|
| `spec/api-and-ui.md` | [H-320](../../spec/api-and-ui.md#h-320--a-guide-can-state-what-quader-no-longer-does), [H-879](../../spec/api-and-ui.md#h-879--an-owners-terms-can-change-after-the-day-they-were-read), [H-980](../../spec/api-and-ui.md#h-980--a-sort-by-grade-follows-a-change-after-the-grade-job), [H-1964](../../spec/api-and-ui.md#h-1964--a-read-made-at-a-persons-act-is-read-again-at-the-next-act), [H-2001](../../spec/api-and-ui.md#h-2001--the-list-of-ci-issuers-says-a-key-fetchs-failure-in-a-sentence-only), [H-2082](../../spec/api-and-ui.md#h-2082--the-switch-between-the-versions-lists-the-ten-newest-only), [H-2151](../../spec/api-and-ui.md#h-2151--a-reader-of-the-configuration-without-the-policies-read-sees-no-principal-who-may-publish), [H-2152](../../spec/api-and-ui.md#h-2152--the-page-of-a-name-shows-the-claims-of-the-repositories-whose-configuration-the-reader-may-read), [H-2165](../../spec/api-and-ui.md#h-2165--the-tab-upstream-does-not-mark-a-deprecated-helm-chart), [H-2240](../../spec/api-and-ui.md#h-2240--an-open-screen-keeps-its-build-until-its-next-navigation), [H-2570](../../spec/api-and-ui.md#h-2570--a-dependency-a-remote-has-not-cached-yet-is-text-though-the-client-would-find-it), [H-2610](../../spec/api-and-ui.md#h-2610--an-images-layer-found-by-its-checksum-is-its-blob-row-not-the-images-that-use-it), [H-2616](../../spec/api-and-ui.md#h-2616--the-similar-rung-follows-the-8-words-of-all-names-most-like-the-text-readable-or-not) |
| `spec/ha-and-helm.md` | [H-693](../../spec/ha-and-helm.md#h-693--a-connection-held-at-the-close-deadline-is-named-by-pool-not-by-holder), [H-804](../../spec/ha-and-helm.md#h-804--a-change-of-the-ca-source-reaches-the-pods-at-the-kubelets-pace), [H-1050](../../spec/ha-and-helm.md#h-1050--only-the-probe-write-and-the-take-script-are-checked-at-start-another-missing-command-shows-at-its-first-use), [H-1051](../../spec/ha-and-helm.md#h-1051--a-mistyped-valkey-or-sentinel-address-is-silence-and-the-replica-becomes-ready-degraded-after-the-bound) |
| `spec/operations-and-observability.md` | [H-1995](../../spec/operations-and-observability.md#h-1995--a-scanner-that-ends-in-order-while-no-scan-listener-can-take-its-sign-off-is-listed-as-lost-for-a-day), [H-2250](../../spec/operations-and-observability.md#h-2250--a-mirror-passs-image-stands-among-the-finished-with-its-manifests-until-its-layers-begin), [H-2251](../../spec/operations-and-observability.md#h-2251--one-callers-pulls-of-two-tags-of-one-image-at-once-are-one-download), [H-2252](../../spec/operations-and-observability.md#h-2252--a-clients-pull-of-an-image-shows-no-progress-bar), [H-2253](../../spec/operations-and-observability.md#h-2253--a-versions-files-fetched-one-after-the-other-by-a-client-are-two-downloads), [H-2254](../../spec/operations-and-observability.md#h-2254--a-pull-of-a-manifest-two-tags-share-is-named-by-the-tag-validated-last), [H-2265](../../spec/operations-and-observability.md#h-2265--two-downloads-of-one-unit-by-one-caller-within-a-minute-are-one-row), [H-2266](../../spec/operations-and-observability.md#h-2266--a-download-whose-items-pause-for-more-than-a-minute-is-two-rows), [H-2267](../../spec/operations-and-observability.md#h-2267--a-pull-whose-client-resolves-the-tag-with-head-is-named-by-its-digest-and-a-row-that-begins-with-a-blob-by-the-blobs), [H-2341](../../spec/operations-and-observability.md#h-2341--two-changes-of-one-unit-by-one-caller-within-a-minute-are-one-row), [H-2342](../../spec/operations-and-observability.md#h-2342--files-a-client-uploads-into-several-folders-are-a-row-per-folder), [H-2343](../../spec/operations-and-observability.md#h-2343--a-retention-run-that-pauses-is-a-row-per-stretch) |
| `spec/repositories-and-proxy.md` | [H-504](../../spec/repositories-and-proxy.md#h-504--npms-replication-host-is-contacted-although-it-is-not-an-extrahosts-entry), [H-2002](../../spec/repositories-and-proxy.md#h-2002--the-test-of-a-token-registry-without-an-account-does-not-tell-whether-it-lets-one-in) |

#### GAP-86 · LIMITS-OLDER-FORMATS-1

The accepted limits of Ansible, Debian, generic, Go, Helm, Hugging Face and Maven (G5) move into their pages' normative text.

- **Change:** For each heading below (a spec page's accepted limit of class ux, correctness, ops or doc): the limit is written as a sentence into the requirement it limits, with the decision it rests on (the row's evidence names it), or into the page's `## Deferred` where it is a feature not built; the heading goes, and the link the security page of its mechanism keeps under its number goes with it. A row whose text turns out to carry a risk a reader must weigh stays and is named in the report.
- **Files:** the spec pages of the rows below and the security pages that link them.
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1.5. **Depends on:** GAP-82; never beside another documentation package.
- **From:** the ACCEPT rows of the group, by the rule of the decisions.

| Page | Headings that move into the text |
|---|---|
| `spec/formats/ansible.md` | [H-845](../../spec/formats/ansible.md#h-845--galaxy-namespaces-are-not-entities-of-quader), [H-861](../../spec/formats/ansible.md#h-861--the-digest-conflict-counter-counts-a-merge-that-is-built-not-a-request), [H-863](../../spec/formats/ansible.md#h-863--a-role-lookup-is-answered-by-one-member-and-the-ids-inside-a-role-document-are-the-upstreams), [H-867](../../spec/formats/ansible.md#h-867--a-netrc-line-for-the-host-wins-over-the-token-for-every-request), [H-893](../../spec/formats/ansible.md#h-893--an-upstreams-html-and-the-sanitizer-policy-can-differ-in-what-they-keep), [H-2100](../../spec/formats/ansible.md#h-2100--a-link-to-an-option-of-another-entry-is-checked-against-the-tree-not-against-that-entrys-options), [H-2121](../../spec/formats/ansible.md#h-2121--a-role-search-counts-and-pages-as-the-upstream-did), [H-2122](../../spec/formats/ansible.md#h-2122--a-role-sorts-among-the-packages-by-its-package-name-not-by-its-owner-and-name), [H-2155](../../spec/formats/ansible.md#h-2155--a-hit-of-the-upstreams-search-shows-no-download-count), [H-2164](../../spec/formats/ansible.md#h-2164--a-role-read-through-a-remote-is-not-marked-deprecated), [H-3505](../../spec/formats/ansible.md#h-3505--a-restored-version-past-the-requests-bound-is-served-once-the-reindex-has-run), [H-3547](../../spec/formats/ansible.md#h-3547--a-version-copied-from-a-remote-past-the-requests-bound-shows-its-documentation-once-the-targets-reindex-has-run) |
| `spec/formats/debian.md` | [H-722](../../spec/formats/debian.md#h-722--a-repository-whose-builds-fail-keeps-serving-its-last-generation), [H-1971](../../spec/formats/debian.md#h-1971--a-pre-release-spelled-with-a-tilde-is-a-packages-latest-version-on-the-screens), [H-2093](../../spec/formats/debian.md#h-2093--a-refused-package-file-shows-the-index-rows-facts-only), [H-2094](../../spec/formats/debian.md#h-2094--the-row-of-a-cached-package-file-is-written-seconds-after-its-fill), [H-2130](../../spec/formats/debian.md#h-2130--a-package-file-over-the-readers-bounds-shows-no-changelog-copyright-or-file-list), [H-2131](../../spec/formats/debian.md#h-2131--a-package-whose-documentation-directory-is-a-link-shows-the-targets-changelog-one-click-away), [H-2132](../../spec/formats/debian.md#h-2132--only-the-first-10000-files-of-a-package-are-listed-and-searchable), [H-2134](../../spec/formats/debian.md#h-2134--a-relations-name-apt-would-resolve-is-text-where-no-repository-of-the-version-holds-a-package-of-that-name) |
| `spec/formats/generic.md` | [H-3599](../../spec/formats/generic.md#h-3599--keep-the-newest-n-of-a-module-counts-the-versions-a-run-saw-when-it-started), [H-3690](../../spec/formats/generic.md#h-3690--a-host-past-the-redirect-that-states-no-sha-256-gives-no-digest-until-the-file-is-stored) |
| `spec/formats/go.md` | [H-3389](../../spec/formats/go.md#h-3389--retractions-and-deprecations-are-read-from-the-newest-version-a-repository-holds) |
| `spec/formats/helm.md` | [H-3335](../../spec/formats/helm.md#h-3335--a-refused-provenance-file-leaves-the-chart-the-screen-uploaded-without-one) |
| `spec/formats/huggingface.md` | [H-2923](../../spec/formats/huggingface.md#h-2923--a-branch-that-moves-between-a-clients-head-and-its-get-serves-the-new-commits-file), [H-2924](../../spec/formats/huggingface.md#h-2924--desktop-apps-that-ignore-hf_endpoint-cannot-use-quader), [H-3067](../../spec/formats/huggingface.md#h-3067--llamacpp-can-fetch-another-commit-of-main-than-hf-for-one-period-after-a-push), [H-3516](../../spec/formats/huggingface.md#h-3516--a-xet-upload-leaves-a-cache-directory-per-upload-in-the-client-and-an-interrupted-one-starts-again), [H-3523](../../spec/formats/huggingface.md#h-3523--a-local-models-gross-size-counts-an-unchanged-file-once-per-commit), [H-3636](../../spec/formats/huggingface.md#h-3636--a-later-shard-of-a-xet-upload-cannot-read-a-xorb-an-earlier-shard-read), [H-3844](../../spec/formats/huggingface.md#h-3844--a-file-above-50-gb-cannot-be-downloaded-with-huggingface_hub-through-a-remote-that-passes-files-through) |
| `spec/formats/maven.md` | [H-3410](../../spec/formats/maven.md#h-3410--a-range-resolve-during-a-releases-deploy-can-name-a-version-whose-jar-has-not-arrived), [H-3411](../../spec/formats/maven.md#h-3411--a-document-and-its-checksum-read-across-a-deploy-differ), [H-3413](../../spec/formats/maven.md#h-3413--ivy-layouts-are-not-served), [H-3416](../../spec/formats/maven.md#h-3416--a-repository-that-hides-its-existence-gets-no-credentials-from-maven), [H-3417](../../spec/formats/maven.md#h-3417--a-legacy-pom-whose-coordinates-differ-from-its-path-cannot-be-deployed), [H-3420](../../spec/formats/maven.md#h-3420--java-is-read-from-the-first-64-classes-of-the-main-jar-only), [H-3422](../../spec/formats/maven.md#h-3422--an-interrupted-deploy-leaves-a-partial-version), [H-3423](../../spec/formats/maven.md#h-3423--a-plugin-prefix-is-the-newest-versions), [H-3424](../../spec/formats/maven.md#h-3424--gradle-module-metadata-is-stored-but-not-read), [H-3427](../../spec/formats/maven.md#h-3427--a-jar-of-more-than-10000-entries-declares-no-java-and-no-plugin-prefix), [H-3443](../../spec/formats/maven.md#h-3443--an-artifact-named-like-a-snapshot-version-has-no-document-beside-that-snapshot), [H-4250](../../spec/formats/maven.md#h-4250--two-publishes-of-one-snapshot-by-one-principal-at-once-can-share-builds), [H-4251](../../spec/formats/maven.md#h-4251--a-remote-whose-upstream-holds-base-version-files-without-a-snapshot-document-answers-404-for-them), [H-4253](../../spec/formats/maven.md#h-4253--an-sbt-plugins-legacy-names-are-served-by-a-remote-alone), [H-4255](../../spec/formats/maven.md#h-4255--two-publishes-of-one-snapshot-by-two-principals-at-once-spread-over-builds) |

#### GAP-87 · LIMITS-OLDER-FORMATS-2

The accepted limits of npm, NuGet, OCI, Ollama, pub, PyPI and Terraform (G5) move into their pages' normative text.

- **Change:** For each heading below (a spec page's accepted limit of class ux, correctness, ops or doc): the limit is written as a sentence into the requirement it limits, with the decision it rests on (the row's evidence names it), or into the page's `## Deferred` where it is a feature not built; the heading goes, and the link the security page of its mechanism keeps under its number goes with it. A row whose text turns out to carry a risk a reader must weigh stays and is named in the report.
- **Files:** the spec pages of the rows below and the security pages that link them.
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1. **Depends on:** GAP-82; never beside another documentation package.
- **From:** the ACCEPT rows of the group, by the rule of the decisions.

| Page | Headings that move into the text |
|---|---|
| `spec/formats/npm.md` | [H-2091](../../spec/formats/npm.md#h-2091--the-row-of-a-cached-version-is-written-seconds-after-its-fill), [H-3571](../../spec/formats/npm.md#h-3571--a-tarball-whose-bytes-lack-their-integrity-is-reported-only-in-the-reindexs-result), [H-3603](../../spec/formats/npm.md#h-3603--yarn-4-fetches-a-rewritten-external-dependency-without-a-credential) |
| `spec/formats/nuget.md` | [H-1680](../../spec/formats/nuget.md#h-1680--a-remote-shows-no-readme-and-no-license-of-a-package-it-has-not-cached), [H-4196](../../spec/formats/nuget.md#h-4196--powershellget-cannot-find-or-install-from-a-repository-that-asks-for-a-credential), [H-4197](../../spec/formats/nuget.md#h-4197--a-command-search-finds-only-modules-whose-tags-name-their-commands), [H-4198](../../spec/formats/nuget.md#h-4198--a-powershell-gallery-version-whose-announced-hash-is-wrong-is-refused), [H-4200](../../spec/formats/nuget.md#h-4200--the-community-repositorys-moderation-is-not-shown-through-quader), [H-4203](../../spec/formats/nuget.md#h-4203--a-search-in-the-other-protocol-of-a-remote-shows-only-what-the-remote-holds), [H-4204](../../spec/formats/nuget.md#h-4204--psresourceget-reads-a-dependency-group-without-dependencies-as-a-dependency-on-its-framework), [H-4205](../../spec/formats/nuget.md#h-4205--a-remotes-v2-search-page-holds-at-most-8-of-its-upstreams-pages) |
| `spec/formats/oci.md` | [H-608](../../spec/formats/oci.md#h-608--pushes-and-removals-take-their-locks-in-different-orders-and-rely-on-the-retry), [H-828](../../spec/formats/oci.md#h-828--the-tags-a-remote-lists-are-the-tags-its-cache-holds-not-the-tags-its-upstream-has), [H-2117](../../spec/formats/oci.md#h-2117--a-deprecated-chart-is-not-marked-in-the-tab-upstream-before-it-is-cached), [H-3140](../../spec/formats/oci.md#h-3140--docker-model-runner-before-v1211-cannot-sign-in-to-a-quader-on-a-private-network), [H-3142](../../spec/formats/oci.md#h-3142--ramalama-reads-a-modelpack-artifact-only-from-a-public-repository), [H-3195](../../spec/formats/oci.md#h-3195--docker-model-runner-speaks-plain-http-to-a-registry-named-localhost), [H-3371](../../spec/formats/oci.md#h-3371--a-remotes-referrer-is-not-exposed-until-it-is-stored) |
| `spec/formats/ollama.md` | [H-3110](../../spec/formats/ollama.md#h-3110--a-quader-at-a-private-address-needs-a-proxy-for-ollama-pull), [H-3112](../../spec/formats/ollama.md#h-3112--ollama-prints-only-the-status-for-a-blob-refused-at-its-head), [H-3113](../../spec/formats/ollama.md#h-3113--a-private-model-of-hugging-face-is-not-read), [H-3114](../../spec/formats/ollama.md#h-3114--an-upstreams-tags-are-listed-only-at-the-preset-ollama), [H-4258](../../spec/formats/ollama.md#h-4258--the-tags-ollamacom-lists-are-read-from-a-web-page), [H-4394](../../spec/formats/ollama.md#h-4394--a-listed-tag-the-lookup-did-not-read-may-hold-two-formats) |
| `spec/formats/pub.md` | [H-4320](../../spec/formats/pub.md#h-4320--an-upstream-without-the-package-meta-fails-the-connection-test), [H-4323](../../spec/formats/pub.md#h-4323--a-version-is-published-before-the-clients-finalize), [H-4324](../../spec/formats/pub.md#h-4324--the-client-prints-its-own-credential-advice-before-a-refusals-reason), [H-4327](../../spec/formats/pub.md#h-4327--a-remotes-archive-quader-does-not-read-has-only-its-listings-row), [H-4330](../../spec/formats/pub.md#h-4330--a-search-of-pubdev-reaches-its-first-ten-names), [H-4331](../../spec/formats/pub.md#h-4331--the-connection-test-reads-the-first-64-kib-of-the-listing-of-meta) |
| `spec/formats/pypi.md` | [H-3273](../../spec/formats/pypi.md#h-3273--a-remotes-file-is-described-by-metadata-quader-reads-from-the-file-not-by-the-page), [H-3312](../../spec/formats/pypi.md#h-3312--attestations-are-taken-only-from-a-github-or-gitlab-ci-jobs-upload), [H-3770](../../spec/formats/pypi.md#h-3770--a-copy-out-of-a-remote-the-upstream-does-not-answer-lists-a-wheel-without-core-metadata) |

#### GAP-88 · LIMITS-NEWER-FORMATS

The accepted limits of Alpine, Cargo, Composer, Conan, Conda, RPM and RubyGems (G6) move into their pages' normative text.

- **Change:** For each heading below (a spec page's accepted limit of class ux, correctness, ops or doc): the limit is written as a sentence into the requirement it limits, with the decision it rests on (the row's evidence names it), or into the page's `## Deferred` where it is a feature not built; the heading goes, and the link the security page of its mechanism keeps under its number goes with it. A row whose text turns out to carry a risk a reader must weigh stays and is named in the report.
- **Files:** the spec pages of the rows below and the security pages that link them.
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1. **Depends on:** GAP-82; never beside another documentation package.
- **From:** the ACCEPT rows of the group, by the rule of the decisions.

| Page | Headings that move into the text |
|---|---|
| `spec/formats/alpine.md` | [H-4023](../../spec/formats/alpine.md#h-4023--quader-cannot-tell-which-clients-still-trust-only-a-retired-key), [H-4026](../../spec/formats/alpine.md#h-4026--a-distributions-key-change-waits-for-a-release-of-quader), [H-4031](../../spec/formats/alpine.md#h-4031--apk-does-not-wait-for-a-malware-check-that-is-still-running), [H-4139](../../spec/formats/alpine.md#h-4139--a-virtual-repositorys-openwrt-feed-lists-no-local-members-packages) |
| `spec/formats/cargo.md` | [H-4061](../../spec/formats/cargo.md#h-4061--a-crate-read-outside-the-virtual-may-miss-what-another-member-holds), [H-4062](../../spec/formats/cargo.md#h-4062--a-public-repositorys-hidden-crates-cannot-be-read-with-cargo), [H-4063](../../spec/formats/cargo.md#h-4063--a-remotes-yank-and-new-versions-reach-clients-a-period-late), [H-4065](../../spec/formats/cargo.md#h-4065--a-second-spelling-of-a-canonical-name-in-another-member-is-left-out-silently), [H-4124](../../spec/formats/cargo.md#h-4124--the-catalogues-search-shows-the-first-100-hits), [H-4140](../../spec/formats/cargo.md#h-4140--two-repositories-of-one-key-in-two-projects-get-one-registry-name) |
| `spec/formats/composer.md` | [H-4211](../../spec/formats/composer.md#h-4211--a-version-whose-upstream-offers-only-source-is-left-out), [H-4212](../../spec/formats/composer.md#h-4212--an-archive-on-a-host-outside-the-remotes-hosts-answers-502), [H-4217](../../spec/formats/composer.md#h-4217--a-local-holds-no-dev-branches), [H-4222](../../spec/formats/composer.md#h-4222--composer-search-finds-nothing-through-quader), [H-4223](../../spec/formats/composer.md#h-4223--drupal-7s-registry-is-no-preset) |
| `spec/formats/conan.md` | [H-4341](../../spec/formats/conan.md#h-4341--a-claimed-names-binaries-come-from-the-local-alone), [H-4342](../../spec/formats/conan.md#h-4342--an-upload-through-a-virtual-skips-what-another-member-lists), [H-4348](../../spec/formats/conan.md#h-4348--facts-a-recipe-computes-are-not-shown), [H-4351](../../spec/formats/conan.md#h-4351--names-with-upper-case-are-refused), [H-4402](../../spec/formats/conan.md#h-4402--a-version-shows-the-facts-of-its-newest-recipe-revision-alone), [H-4403](../../spec/formats/conan.md#h-4403--a-binarys-name-leaves-out-the-settings-a-person-rarely-picks-it-by) |
| `spec/formats/conda.md` | [H-4043](../../spec/formats/conda.md#h-4043--a-local-channel-has-no-patch-instructions), [H-4045](../../spec/formats/conda.md#h-4045--a-virtuals-and-a-filtered-remotes-classic-index-lag-their-members), [H-4052](../../spec/formats/conda.md#h-4052--a-file-whose-version-only-condas-order-reads-is-refused), [H-4054](../../spec/formats/conda.md#h-4054--a-record-whose-file-name-quader-cannot-read-is-left-out-of-a-built-index), [H-4059](../../spec/formats/conda.md#h-4059--a-name-whose-files-the-caller-reads-in-part-is-hidden-whole), [H-4106](../../spec/formats/conda.md#h-4106--a-version-the-upstream-dropped-is-served-by-its-file-but-listed-in-no-index), [H-4131](../../spec/formats/conda.md#h-4131--the-build-takes-a-filtered-remotes-names-from-its-classic-index-the-shard-index-from-its-shards) |
| `spec/formats/rpm.md` | [H-4000](../../spec/formats/rpm.md#h-4000--a-client-whose-key-file-is-older-than-the-promotion-fails-until-it-fetches-the-key), [H-4002](../../spec/formats/rpm.md#h-4002--a-client-in-fips-mode-may-refuse-an-ed25519-key), [H-4006](../../spec/formats/rpm.md#h-4006--a-virtual-serves-a-remote-members-tree-only-at-the-paths-it-lists), [H-4013](../../spec/formats/rpm.md#h-4013--weak-dependencies-in-rpms-form-before-412-are-not-read), [H-4015](../../spec/formats/rpm.md#h-4015--a-virtual-cannot-extend-a-distributions-group), [H-4146](../../spec/formats/rpm.md#h-4146--the-packages-that-depend-on-an-rpm-package-are-not-listed), [H-4188](../../spec/formats/rpm.md#h-4188--a-callers-right-to-fill-is-decided-on-a-roots-metadata-not-per-package) |

#### GAP-89 · LIMITS-FORMATS-IN-BUILD

The accepted limits of CRAN, editor extensions and Hex (G6) move into their pages' normative text.

- **Change:** For each heading below (a spec page's accepted limit of class ux, correctness, ops or doc): the limit is written as a sentence into the requirement it limits, with the decision it rests on (the row's evidence names it), or into the page's `## Deferred` where it is a feature not built; the heading goes, and the link the security page of its mechanism keeps under its number goes with it. A row whose text turns out to carry a risk a reader must weigh stays and is named in the report.
- **Files:** the spec pages of the rows below and the security pages that link them.
- **Tests:** `go run ./internal/tools/coverage -check` and `-links`.
- **What CI gains:** none ([skip ci]).
- **Builder-days [I]:** 1. **Depends on:** the plans of CRAN, the editor extensions and Hex built whole; GAP-82; never beside another documentation package.
- **From:** the ACCEPT rows of the group, by the rule of the decisions.

| Page | Headings that move into the text |
|---|---|
| `spec/formats/cran.md` | [H-4410](../../spec/formats/cran.md#h-4410--an-older-r-does-not-see-a-package-whose-newest-version-needs-a-newer-r), [H-4415](../../spec/formats/cran.md#h-4415--the-bioconductor-presets-follow-the-newest-r), [H-4416](../../spec/formats/cran.md#h-4416--biocmanager-is-not-served), [H-4417](../../spec/formats/cran.md#h-4417--r-before-46-has-no-netrc), [H-4419](../../spec/formats/cran.md#h-4419--paks-system-requirements-database-stays-as-shipped), [H-4420](../../spec/formats/cran.md#h-4420--paks-metadata2gz-is-not-served), [H-4421](../../spec/formats/cran.md#h-4421--a-package-with-authorsr-alone-shows-no-authors), [H-4423](../../spec/formats/cran.md#h-4423--a-virtual-takes-a-name-from-one-member), [H-4427](../../spec/formats/cran.md#h-4427--a-binary-without-a-platform-and-encodings-beyond-three), [H-4507](../../spec/formats/cran.md#h-4507--a-latin1-descriptions-bytes-0x80-to-0x9f-read-as-windows-1252), [H-4535](../../spec/formats/cran.md#h-4535--an-index-shows-a-license-r-would-not-standardize), [H-4543](../../spec/formats/cran.md#h-4543--an-r-46-binary-of-xz-bzip2-or-zstandard-is-not-read-on-the-screen), [H-4565](../../spec/formats/cran.md#h-4565--a-binarys-own-description-is-not-shown) |
| `spec/formats/hex.md` | [H-4451](../../spec/formats/hex.md#h-4451--a-key-change-reconfigures-every-client), [H-4452](../../spec/formats/hex.md#h-4452--organization-repositories-of-hexpm-are-not-proxied), [H-4453](../../spec/formats/hex.md#h-4453--gleam-cannot-use-quader), [H-4455](../../spec/formats/hex.md#h-4455--a-remotes-names-and-versions-list-only-what-it-holds), [H-4457](../../spec/formats/hex.md#h-4457--owners-keys-organizations-and-package-search-of-the-api-are-not-served), [H-4458](../../spec/formats/hex.md#h-4458--documentation-is-stored-not-rendered), [H-4460](../../spec/formats/hex.md#h-4460--staged-publishing-is-not-served), [H-4461](../../spec/formats/hex.md#h-4461--organization-dependency-policies-are-not-served), [H-4465](../../spec/formats/hex.md#h-4465--no-hint-of-a-new-hex-client) |
| `spec/formats/vsx.md` | [H-4430](../../spec/formats/vsx.md#h-4430--vs-code-itself-is-not-served), [H-4434](../../spec/formats/vsx.md#h-4434--a-marketplace-uuid-is-resolved-by-nobody), [H-4438](../../spec/formats/vsx.md#h-4438--ratings-reviews-and-install-counts-are-not-served), [H-4449](../../spec/formats/vsx.md#h-4449--the-virtuals-search-ranks-no-hits-across-its-members), [H-4539](../../spec/formats/vsx.md#h-4539--quaders-uuid-of-an-extension-a-repository-has-not-read-is-asked-upstream), [H-4548](../../spec/formats/vsx.md#h-4548--a-rest-query-of-a-namespace-is-refused), [H-4549](../../spec/formats/vsx.md#h-4549--an-object-lacks-the-members-the-rows-do-not-hold) |

</details>


### F · From the triage of 2026-12-26

What was read and decided stands [above](#the-30-headings-triaged-on-2026-12-26). Days and sizes are estimates [I].

<details><summary>8 packages, 7 builder-days [I]: GAP-90 to GAP-97</summary>

#### GAP-90 · SCANNER-FILE-BOUND

The malware scanner's bound on the files of one archive is a setting of Quader's.

- **Narrows:** [H-4871](../../security/malware-scanning.md#h-4871--a-large-pytorch-archive-that-holds-more-than-torchsave-writes-stays-unscannable).
- **Change, size M:** Decided by the deciding agent on 2026-12-26 (Q-MAL-8780, Q-MAL-8781; `H-5100` reserved). Built, and held for an addendum, decided the same night and in work: a scan whose scanner process went away while it held the content spends an attempt, so content that ends the scanner is marked failed after the configured attempts and listed, instead of being sent again without end; the scanner's container clears its temporary directory at its start. The bound becomes a setting with a default, rendered into the scanner's configuration by the chart, the Compose setup and the profile for the interface, and a part of the limits' fingerprint, so what was held at the old bound is scanned again once. The way not taken, that the clean result of the model check stands in at this bound, was declined because of the owner's Q-MAL-10. It carries a migration, since the longer fingerprint does not fit its column; a sentence of the screen gains a value (rendered). The other two parts of H-4871 stay.
- **Order:** first of the eight, since a real file is held back. Before GAP-24 and GAP-27, may run beside GAP-26; not beside what changes `internal/malware/malware.go` or its job. SRF-SCANZIPUNREAD-1 of [the fix run](security-fixes-plan.md) follows it, since both change the same files.
- **Tests:** unit, under 1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —. **Not at once with:** GAP-16, GAP-24, GAP-27.

#### GAP-91 · CLAIM-RESCAN-OS

A Debian or Alpine name is evaluated again when a claim on it changes.

- **Closes:** [H-4969](../../spec/vulnerability-scanning.md#h-4969--a-debian-or-alpine-name-is-not-evaluated-again-when-a-claim-changes).
- **Change, size S:** A change of a claim queues the evaluation of these two formats' names too, limited to them.
- **Order:** behind the bundle CLAIMS, which changes the same statements.
- **Tests:** unit, and one integration case in process.
- **Builder-days [I]:** 0.5. **Depends on:** the bundle CLAIMS of the fix run. **Not at once with:** GAP-8, GAP-21.

#### GAP-92 · TAR-LINKS-AND-RECORDS

The shared tar reader judges the links and the header records the two headings name.

- **Closes:** [H-4988](../../spec/architecture.md#h-4988--a-link-whose-target-passes-through-another-link-is-admitted), [H-5007](../../spec/architecture.md#h-5007--a-record-of-a-pax-header-that-go-passes-over-is-not-judged).
- **Change, size M:** Both are judged by the reader every format shares. Two surveys come first and are written down, one of real packages: a rule that refuses one of them is not taken.
- **Order:** after GAP-22b; not beside GAP-25, SRF-RATIOSLACK-1, SRF-DECODERCHARGE-1 or the bundles CHARGE-3, REALFILES and BOUNDWORDS, which change the same files.
- **Tests:** unit, milliseconds.
- **Builder-days [I]:** 1.5. **Depends on:** GAP-22b. **Not at once with:** GAP-25.

#### GAP-93 · NUGET-SYMBOL-BINDING

A symbol key is bound to the package whose assembly it names.

- **Closes:** [H-5033](../../security/nuget-publish.md#h-5033--a-symbol-key-is-not-bound-to-the-package-whose-assembly-it-names).
- **Change, size M:** The push of a symbol file checks the binding; which way is taken is the first step.
- **Order:** not beside SRF-NUGETCOUNT-1, SRF-VERDICTKEEP-1, SRF-NUPKGSIZE-1 or the bundle COPY.
- **Tests:** unit, and one integration case in process.
- **Builder-days [I]:** 1.5. **Depends on:** —. **Not at once with:** GAP-19.

#### GAP-94 · INDEX-WAIT-END

A request that waits for an index ends when the build has failed.

- **Closes:** [H-5010](../../security/deb-index.md#h-5010--a-reader-can-hold-a-request-while-a-units-build-is-outstanding).
- **Change, size S:** The wait knows two ends today; the state of a unit knows a third, failed. The wait asks it.
- **Order:** in any free slot of the lane; not beside the bundle RPMDEB, SRF-DEBBUILDMEM-1 or SRF-RPMBUILDSTREAM-1.
- **Tests:** unit, milliseconds.
- **Builder-days [I]:** 0.5. **Depends on:** —. **Not at once with:** GAP-56.

#### GAP-95 · CONDA-RECORD-CONTENT

The members of a conda record that the heading names are checked by their content too.

- **Narrows:** [H-4955](../../spec/formats/conda.md#h-4955--a-member-quader-does-not-check-can-keep-pixi-from-a-package).
- **Change, size S:** Each check is held against the public indexes first, so that it refuses nothing real. The heading is narrowed to its rest.
- **Order:** after GAP-60b; not beside the bundle CONDA.
- **Tests:** unit, milliseconds.
- **Builder-days [I]:** 0.5. **Depends on:** GAP-60b. **Not at once with:** GAP-22b, GAP-51b.

#### GAP-96 · CONDA-CLASSIC-BUDGET

A classic conda index past a replica's bounds is not read again for every request.

- **Narrows:** [H-5015](../../spec/formats/conda.md#h-5015--classic-indexes-past-a-replicas-bounds-are-read-again).
- **Change, size S:** The first part of the heading. The second is dormant and stays.
- **Order:** inside SRF-FORMATCACHE-1 with SRF-CONDACHOICE-1, before GAP-53; a package of its own only if that one leaves it.
- **Tests:** unit, milliseconds.
- **Builder-days [I]:** 0.5. **Depends on:** —. **Not at once with:** —.

#### GAP-97 · LINKS-LIST

The list of a repository's links shows all of them.

- **Narrows:** [H-5025](../../security/file-links.md#h-5025--the-links-of-a-repository-are-not-counted-and-its-list-shows-the-newest-1000).
- **Change, size S:** The list is read page by page and says how many there are. That a repository's links have no bound stays an accepted limit. A UI change: rendered and looked at.
- **Order:** in any free slot of the lane.
- **Tests:** unit, one web unit case; the renders of one screen.
- **Builder-days [I]:** 0.5. **Depends on:** —. **Not at once with:** GAP-12, GAP-34.

</details>

## Dormant triggers

The 90 dormant gaps stay as they are written. Each turns live when its trigger happens; the change that makes it happen reads this
table and either closes the gap in the same change or marks the heading live. Triggers are the triagers' [I] unless the row says
[V].

<details><summary>90 dormant gaps and their triggers</summary>

| Gap | Page | Trigger: what makes it live |
|---|---|---|
| [H-2309](../../security/bastion.md#h-2309--the-strip-knows-the-members-the-main-installation-writes-today) | `security/bastion.md` | a new member naming an internal identity in a package, version or signatures answer; not happened: unit and integration tests scan for the fixtures' principals and hosts [I] |
| [H-2315](../../security/bastion.md#h-2315--a-replica-holds-the-catalogues-map-of-paths-and-its-index-in-memory) | `security/bastion.md` | a public catalogue of about 100,000 versions (about 200 MB); no installation has one [I] |
| [H-2317](../../security/bastion.md#h-2317--a-catalogue-above-its-share-is-kept-and-the-cache-may-pass-its-size) | `security/bastion.md` | more than about 290,000 public versions at the 4 GiB default; alert `QuaderBastionCatalogueOverBound` [I] |
| [H-2325](../../security/bastion.md#h-2325--the-web-interface-shares-its-origin-with-the-package-api) | `security/bastion.md` | author HTML that runs on the page (H-2327's three layers failing); a host of its own needs several base URLs per Bastion (deferred) |
| [H-2327](../../security/bastion.md#h-2327--authors-html-is-shown-on-the-bastions-origin) | `security/bastion.md` | a flaw in the server allowlist, Angular's sanitizer and Trusted Types together; the salt re-renders on any renderer change (R-BAS-124) |
| [H-2335](../../security/bastion.md#h-2335--the-readme-in-a-pages-text-is-the-catalogues-stored-html-inserted-as-it-was-rendered) | `security/bastion.md` | a flaw in the main installation's allowlist plus a way past the page's CSP and Trusted Types |
| [H-468](../../spec/bastion.md#h-468--the-download-budget-is-per-registration-so-many-registrations-at-their-budget-still-fill-the-audit-buffer) | `spec/bastion.md` | many registrations reporting at their budget together; not happened (no installation has several) [I] |
| [H-1383](../../spec/bastion.md#h-1383--per-package-sharing-rests-on-the-cores-notes-and-kit-check-21) | `spec/bastion.md` | a route that decides another package after its status line and that no fixture exercises; every format passes check 21 [I] |
| [H-411](../../security/ci-federation.md#h-411--an-issuer-administrator-can-probe-addresses-that-the-egress-policy-allows) | `security/ci-federation.md` | an `allow_cidrs` entry over an internal range; not set by default [I]. Same class as H-282 and H-3924 (egress.md, other group) |
| [H-2885](../../spec/ci-federation.md#h-2885--github-may-send-fork-pull-requests-of-a-private-repository-a-token) | `spec/ci-federation.md` | a repository owner turns on GitHub's setting for fork pull requests and a mapping matches `pull_request`; not observed [I] |
| [H-3087](../../security/malware-scanning.md#h-3087--a-subclass-of-joblibs-array-wrapper-makes-joblib-read-bytes-the-walk-reads-as-opcodes) | `security/malware-scanning.md` | a library that subclasses `NumpyArrayWrapper`; none is known [I] |
| [H-1141](../../spec/malware-scanning.md#h-1141--a-version-clamd-refuses-at-a-malware-scanners-start-keeps-that-pod-unready) | `spec/malware-scanning.md` | a set `clamd` refuses at load; none seen outside the tests. If it happens, the fix is S: the loader reports a refusal at start as the job does [I: from the gap's text and the decision or plan it names, read in docs/] |
| [H-1163](../../security/clamav-definitions.md#h-1163--quader-checks-the-legacy-signature-and-not-the-detached-one) | `security/clamav-definitions.md` | ClamAV publishing without the legacy signature, or an MD5 second preimage; then CLOSE M (verify `.cvd.sign`) |
| [H-816](../../security/image-scanning.md#h-816--a-narrowed-read-grant-does-not-reach-an-images-findings) | `security/image-scanning.md` | exposure rules for OCI, still deferred (Q-OCI-23 (a)); fails closed until then |
| [H-1233](../../security/artifact-signatures.md#h-1233--a-timestamp-of-a-sigstore-bundle-or-a-notation-signature-whose-authority-names-its-signer-by-its-key-is-not-read) | `security/artifact-signatures.md` | a timestamp authority answering with `SignerInfo` version 3 and a signing tool that does not parse it; the tools share the readers [I] |
| [H-2034](../../spec/remote-curation.md#h-2034--a-dispatch-without-the-remote-engine-does-not-see-that-a-repository-is-offline) | `spec/remote-curation.md` | a role that claims the queue `dispatch` without the engine; only a worker and `all` claim it (wire_remote_downloads.go:345-347 [V]) |
| [H-70](../../security/data-and-secret-flow.md#h-70--the-standard-output-log-carries-every-record-in-full) | `security/data-and-secret-flow.md` | a new log attribute with unclipped client data or a value no scrubber pattern matches. requestlog clips UA/path/host today [I] |
| [H-530](../../security/data-and-secret-flow.md#h-530--the-mirror-status-shows-the-engines-failure-text-as-stored) | `security/data-and-secret-flow.md` | an engine message built from an upstream's answer with a secret the scrubber does not know. Engine builds messages from hosts (R-REPO-056) [I] |
| [H-1961](../../security/data-and-secret-flow.md#h-1961--a-credential-in-a-query-parameter-of-another-name-is-shown) | `security/data-and-secret-flow.md` | a UI call that authenticates by its query. None found: no `token=`/`access_token` query in `web/src/app/api` (grep) [V] |
| [H-2000](../../security/data-and-secret-flow.md#h-2000--a-credential-an-upstream-returns-in-a-form-not-foreseen-is-shown) | `security/data-and-secret-flow.md` | an upstream or proxy reflecting `Authorization` cut, re-encoded or derived. None known [I] |
| [H-2061](../../security/data-and-secret-flow.md#h-2061--a-credential-in-a-relative-address-under-a-name-off-the-list-is-shown-in-free-text) | `security/data-and-secret-flow.md` | an error text naming an upstream's address relative to its host with a credential in its query [I] |
| [H-2062](../../security/data-and-secret-flow.md#h-2062--an-address-an-upstream-named-and-quader-asked-first-keeps-the-values-of-quaders-own-parameter-names) | `security/data-and-secret-flow.md` | an upstream signing addresses under `name`/`q`/`scope`. None of the formats' upstreams known to [I] |
| [H-2063](../../security/data-and-secret-flow.md#h-2063--a-problems-detail-that-an-upstreams-text-went-into-is-scrubbed-where-it-is-composed-not-where-it-is-written) | `security/data-and-secret-flow.md` | a new detail built from `err.Error()` after a redirect [I] |
| [H-2064](../../security/data-and-secret-flow.md#h-2064--the-address-of-a-file-an-upstreams-document-named-is-kept-whole-for-its-fetch) | `security/data-and-secret-flow.md` | a private registry signing tarball addresses in its documents; the stored document holds the same address anyway [I] |
| [H-3730](../../security/data-and-secret-flow.md#h-3730--a-dependencys-profiling-label-stands-in-a-crashs-traceback-on-standard-error) | `security/data-and-secret-flow.md` | a dependency labelling a goroutine with handed data, plus a panic in it. Not happened: no `pprof.Do`/`SetGoroutineLabels` outside the archtest fixture (`internal/archtest/pproflabels.go:16`, grep of `internal`/`cmd`) [V] |
| [H-1255](../../security/object-store-connections.md#h-1255--a-store-that-applies-a-delete-after-acknowledging-it-is-not-proven-harmless-to-a-later-write) | `security/object-store-connections.md` | a store seen to apply a queued delete to an object written after the acknowledgement; self-heals via fall-over and reconciliation [I] |
| [H-1260](../../security/object-store-connections.md#h-1260--a-store-that-applies-an-overwrite-late-can-hide-a-second-installations-marker) | `security/object-store-connections.md` | two installations on one bucket/prefix whose first starts overlap within seconds on an eventually consistent store [I] |
| [H-2437](../../security/object-store-connections.md#h-2437--a-year-of-the-history-is-read-in-the-worst-case-from-tens-of-thousands-of-rows) | `security/object-store-connections.md` | months of constant failures; bounded at 100 intervals per connection, replica and day [I] |
| [H-1307](../../security/stored-content-keys.md#h-1307--a-leaked-storage-key-is-answered-by-a-refill-that-takes-as-long-as-the-data) | `security/stored-content-keys.md` | a storage key leaks [I] |
| [H-1310](../../security/stored-content-keys.md#h-1310--a-database-restored-to-a-point-before-a-generation-was-drawn-cannot-read-that-generations-objects-without-the-export) | `security/stored-content-keys.md` | a generation drawn after the last backup and a restore before it; the command reminds to export [I] |
| [H-1373](../../security/stored-content-keys.md#h-1373--the-check-of-the-backups-sees-only-the-newest-listing-of-the-configured-target) | `security/stored-content-keys.md` | an operator moved the backup target or keeps backups made by other means, then destroys keys [I] |
| [H-1301](../../security/stored-content-format.md#h-1301--a-holder-of-a-storage-key-can-write-objects-that-authenticate) | `security/stored-content-format.md` | a storage key leaks; whole reads still refuse at the digest [I] |
| [H-1302](../../security/stored-content-format.md#h-1302--the-commitment-binds-a-record-to-one-data-key-not-a-body-to-one-record) | `security/stored-content-format.md` | a body read under more than one record (keys per project, decision 3) [I] |
| [H-568](../../spec/backup-and-restore.md#h-568--the-restore-across-releases-and-across-postgresql-major-versions-is-not-run-by-the-drill) | `spec/backup-and-restore.md` | the first stable release; before it a changed migration needs a new database (Q-ARCH-340) [I] |
| [H-3170](../../spec/storage.md#h-3170--a-hugging-face-file-in-git-above-one-part-is-refused-when-the-part-size-is-lowered) | `spec/storage.md` | `storage.uploads.part_size` set between 5 and 10 MiB (default 16 MiB). Cheap close if it fires: hash `blob <size>\0`+content in the staging pass [I] |
| [H-102](../../security/permissions.md#h-102--a-caller-that-decides-several-coordinates-without-begin-can-straddle-an-index-swap) | `security/permissions.md` | new code calling `Decide` more than once per request; today's callers begin one index (`internal/api/edge/access.go`, `internal/formathost/state.go`) [I] |
| [H-686](../../security/permissions.md#h-686--a-removal-refused-for-a-file-its-route-does-not-name-tells-that-the-file-exists) | `security/permissions.md` | a format storing more files under a version's folder (R-NUGET-021's symbols); reveals existence, never content [I] |
| [H-2475](../../security/permissions.md#h-2475--a-user-declared-before-anyone-signed-in-is-bound-to-whoever-signs-in-first-with-that-username) | `security/permissions.md` | a declaration of a user who has not signed in, at a provider whose users choose their username claim; the same trust as H-2881 [I] |
| [H-3010](../../spec/authorization.md#h-3010--a-narrowed-choice-is-bound-by-the-project-of-the-path) | `spec/authorization.md` | a provisioning operation that takes a second project in its body. Cheap guard if wanted: a spec-driven unit test over `openapi.yaml` that fails on such an operation [I] |
| [H-881](../../security/visibility.md#h-881--anyone-can-make-a-public-remote-repository-fetch-from-its-upstream) | `security/visibility.md` | a `public` remote with `cacheFillAction: read`; the write warns `public_populates_remote` [I] |
| [H-3936](../../security/agent.md#h-3936--a-secret-under-a-name-that-says-nothing-in-the-free-content-of-an-answer) | `security/agent.md` | one of the 23 free objects of a JSON GET carries a secret under a neutral name; none known (count of 2026-12-16 in the gap); stored secrets read back as `{"set": true}` [I] |
| [H-115](../../security/api-edge.md#h-115--nothing-detects-an-operation-that-returns-a-secret-other-than-a-quader-token-without-declaring-it) | `security/api-edge.md` | an operation that returns a generated password or key behind `Idempotency-Key`; none today (gap text) [I]; a closing check would join the answer stage's `x-quader-secret` mark to `Outcome.SecretID` |
| [H-809](../../security/api-edge.md#h-809--a-background-writer-that-does-not-mark-itself-is-not-refused-in-the-read-only-mode) | `security/api-edge.md` | a background task that deletes or rewrites content without `Mutating` (`internal/jobs/kinds.go:72-75`); 16 of the specs set it, the others were not read [I]. Settle by reading each `TaskSpec` without it |
| [H-3623](../../security/api-edge.md#h-3623--a-handler-cut-off-by-its-bound-runs-on-outside-the-in-flight-limit-and-the-memory-guard) | `security/api-edge.md` | a `/api/v1/` handler that computes ≥ 30 s without a context check; none known (gap text) [I]; settle by a grep of CPU-bound handlers |
| [H-3624](../../security/api-edge.md#h-3624--a-secret-that-is-no-quader-token-relies-on-the-mark-of-its-property) | `security/api-edge.md` | a secret under a neutral name, H-3936's mechanism; a property whose name says secret and carries no mark already fails `TestR_AGENT_005_EverySecretOfTheAPIDocumentIsMarked` [V] |
| [H-166](../../security/endpoints-and-exposure.md#h-166--a-job-that-acts-on-behalf-of-a-request-decides-without-the-requests-endpoint) | `security/endpoints-and-exposure.md` | a job that serves a request's content later without the endpoint in its subject; the one such job (item delete) carries it (gap text, `authz.JobSubject`) [I] |
| [H-295](../../security/endpoints-and-exposure.md#h-295--a-version-list-no-kit-fixture-names-is-filtered-only-where-its-handler-calls-the-filter) | `security/endpoints-and-exposure.md` | a document route added without a fixture entry; every narrowing format's lists are in a fixture (gap text, LO-98 landed) [I] |
| [H-529](../../security/mirror.md#h-529--the-message-of-a-failed-attempt-is-reduced-for-urls-only) | `security/mirror.md` | a format or host that puts an upstream's body or a header into an error text; none known (gap text) [I] |
| [H-303](../../security/repository-model.md#h-303--a-format-setting-is-stored-and-returned-as-given-so-a-formats-schema-must-not-hold-a-secret) | `security/repository-model.md` | an unmarked credential in a `settings.schema.json`; of the 13 schemas only ansible's (a token endpoint URL, a client ID) and npm's (an audit registry address) name such words, none holds a secret (grep) [V] |
| [H-329](../../security/repository-model.md#h-329--a-format-that-reads-a-member-without-rqmember-skips-the-per-member-read-check) | `security/repository-model.md` | a format that reads a member's content in one of its twenty loops over `rq.Repo.Members()` without the member read check (`rq.Member` does not authorize, `internal/formats/route.go:619-631` [V]); only pypi's loop was read, and it decides per path [V]. Settle by reading each loop |
| [H-877](../../spec/api-and-ui.md#h-877--the-oci-logo-rests-on-a-non-commercial-use-under-the-linux-foundations-terms) | `spec/api-and-ui.md` | Quader sold or run as a paid service, or a request of the Linux Foundation (gap text; the leftover sweep's P5 for H-3336) [V] |
| [H-878](../../spec/api-and-ui.md#h-878--the-owner-and-the-terms-of-the-nuget-mark-are-not-published) | `spec/api-and-ui.md` | a holder stating the logo needs a licence; then Quader's own icon (gap text) [I] |
| [H-1860](../../spec/api-and-ui.md#h-1860--a-heading-narrower-than-20-letters-and-a-heading-of-a-screen-outside-the-german-pass-are-held-by-no-check) | `spec/api-and-ui.md` | a heading in a column under 250 px; none in the survey of 2026-11-25 (gap text) [I] |
| [H-1965](../../spec/api-and-ui.md#h-1965--the-rule-of-a-kept-failure-reads-text-not-types) | `spec/api-and-ui.md` | a screen that brings a failure to its notice another way; none on 2026-11-25 (gap text) [I] |
| [H-2005](../../spec/api-and-ui.md#h-2005--the-command-menus-of-nuget-ansible-galaxy-and-generic-files-are-not-pictured) | `spec/api-and-ui.md` | a command of a third form or a panel taller than a phone's window (gap text) [I] |
| [H-2050](../../spec/api-and-ui.md#h-2050--a-busy-button-without-a-flag-takes-its-act-from-the-apps-calls) | `spec/api-and-ui.md` | an act that writes on a timer after a button's press; no screen does (gap text) [I] |
| [H-2052](../../spec/api-and-ui.md#h-2052--the-first-paints-sentence-is-outside-the-translation-files) | `spec/api-and-ui.md` | a third language; English and German only [I] |
| [H-2391](../../spec/api-and-ui.md#h-2391--a-screens-first-load-is-measured-only-where-a-walk-holds-it) | `spec/api-and-ui.md` | a screen that puts its page-size load deeper than two hosts; none of the 41 does (gap text) [I] |
| [H-3336](../../spec/api-and-ui.md#h-3336--the-helm-logo-rests-on-the-linux-foundations-terms-alone) | `spec/api-and-ui.md` | Quader sold or a paid service, or a request of the LF or CNCF (leftover-plan.md P5) [V] |
| [H-4189](../../spec/api-and-ui.md#h-4189--why-a-call-a-walk-routes-went-unanswered-and-reached-the-server-is-not-known) | `spec/api-and-ui.md` | the next occurrence, which since Q-UI-2381 fails its screen at once with `egress_denied`; no registry is reached either way (gap text) [I] |
| [H-1470](../../spec/architecture.md#h-1470--a-stack-of-the-in-process-harness-carries-what-the-templates-migration-wrote-with-the-time-of-its-run) | `spec/architecture.md` | a test that asserts a seeded row's age or compares built-in profile ids across stacks; none known (gap text) [I] |
| [H-1891](../../spec/architecture.md#h-1891--the-ui-development-profiles-malware-scanner-is-proven-on-docker-desktop-for-macos-only) | `spec/architecture.md` | a developer running the profile on Linux; nobody does (gap text) [I] |
| [H-3703](../../spec/architecture.md#h-3703--a-version-bump-of-an-amd64-only-image-takes-its-index-when-renovate-cannot-read-the-current-digest) | `spec/architecture.md` | a registry that fails Renovate's read of the current digest; both pins are amd64 manifests (checked 2026-12-15, gap text) [I] |
| [H-42](../../spec/operations-and-observability.md#h-42--secret-masking-in-the-delivery-log-matches-known-encodings-only) | `spec/operations-and-observability.md` | webhooks built; the outbox waits for them (`internal/audit/events_proxy.go:13-17`) [V] |
| [H-842](../../spec/formats/ansible.md#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service) | `spec/formats/ansible.md` | a remote pointed at Automation Hub; not happened: waits on the owner's Red Hat offline token (open.md §4) |
| [H-846](../../spec/formats/ansible.md#h-846--the-size-of-a-full-mirror-of-the-public-galaxy-is-not-measured) | `spec/formats/ansible.md` | an operator configures an unbounded mirror; a measurement, run once when it is wanted |
| [H-850](../../spec/formats/ansible.md#h-850--each-replica-exchanges-the-refresh-token-for-itself) | `spec/formats/ansible.md` | a realm that limits sessions, unknown until H-842's run with the owner's token (open.md §4) |
| [H-858](../../spec/formats/ansible.md#h-858--the-role-archive-limit-is-one-value-per-process) | `spec/formats/ansible.md` | replicas of different limits in one process (tests only) |
| [H-3517](../../spec/formats/huggingface.md#h-3517--a-hf_xet-that-checks-hashes-on-download-refuses-quaders-synthesized-xorbs) | `spec/formats/huggingface.md` | an hf_xet release that checks Xet hashes on download; xet-core 1.8.2 checks lengths only [V-code, on the page]; Q-HF-67 (b) is the answer; whether a newer release checks was not read [I] |
| [H-3414](../../spec/formats/maven.md#h-3414--a-sigstore-bundle-beside-a-file-is-not-verified) | `spec/formats/maven.md` | Maven Central or Maven's tools adopting Sigstore bundles; whether Central serves them today was not read [I]; the generic format's verifier (R-GENERIC-023) is the part to reuse |
| [H-2891](../../spec/formats/nuget.md#h-2891--a-reader-fix-does-not-reach-a-remotes-cached-nuget-packages) | `spec/formats/nuget.md` | a release that changes a cached package's facts while an installation is in use |
| [H-4201](../../spec/formats/nuget.md#h-4201--a-module-or-a-chocolatey-package-of-a-local-repository-can-show-a-nugetorg-advisory) | `spec/formats/nuget.md` | a module ID equal to a nuget.org ID with an OSV advisory; no data source separates them |
| [H-645](../../spec/formats/oci.md#h-645--a-list-with-more-than-10000-consecutive-tags-or-names-the-caller-may-not-read-is-refused) | `spec/formats/oci.md` | a grant that hides 10,000 consecutive tags of one name or catalog names |
| [H-3740](../../spec/formats/oci.md#h-3740--a-foreign-layer-the-manifests-row-does-not-record-is-not-seen-when-the-manifest-is-served) | `spec/formats/oci.md` | data stored before R-OCI-056 or restored from an older backup; pre-alpha, no installation is in use |
| [H-4030](../../spec/formats/alpine.md#h-4030--an-index-signed-by-another-key-kind-than-rsa-or-ecdsa-p-256-is-not-verified) | `spec/formats/alpine.md` | an upstream that signs `Packages.adb` with another curve or Ed25519; none known (Alpine RSA, OpenWrt P-256) [I] |
| [H-4213](../../spec/formats/composer.md#h-4213--one-credential-per-remote-githubs-api-limit-cannot-be-raised-apart) | `spec/formats/composer.md` | GitHub counting archive redirects against the anonymous limit; not observed (page's V-live: `x-ratelimit-used: 0`) |
| [H-4220](../../spec/formats/composer.md#h-4220--a-dist-other-than-zip-or-tar-is-left-out) | `spec/formats/composer.md` | an entry of type `gzip`, `xz`, `phar`, `rar` or `7z`; none seen (page's V-live) |
| [H-4284](../../spec/formats/composer.md#h-4284--an-archive-the-screen-cannot-read-and-whose-composerjson-names-no-version-cannot-be-uploaded-on-the-screen) | `spec/formats/composer.md` | a zip the browser cannot read whose `composer.json` names no version; `composer archive` writes neither (page) |
| [H-4400](../../spec/formats/conan.md#h-4400--a-remote-whose-search-answers-404-shadows-nothing) | `spec/formats/conan.md` | a Conan server used as a remote that serves no search; ConanCenter serves it (page's V-live 2026-12-20) |
| [H-4047](../../spec/formats/conda.md#h-4047--sigstore-attestations-of-conda-files-are-neither-kept-nor-served) | `spec/formats/conda.md` | conda-forge publishing attestations; none published (page's V-live) |
| [H-4103](../../spec/formats/conda.md#h-4103--a-channel-whose-classic-index-names-a-base_url-is-not-served-to-a-client-without-shards) | `spec/formats/conda.md` | a channel used through a remote that writes `base_url` (CEP-15); none of the presets does [I] |
| [H-4411](../../spec/formats/cran.md#h-4411--a-remote-of-a-service-that-chooses-its-bytes-by-the-clients-agent-stores-what-quader-is-sent) | `spec/formats/cran.md` | a remote of a service that picks Linux binaries by the agent (none of the presets) [I] |
| [H-4490](../../spec/formats/cran.md#h-4490--a-description-r-reads-with-a-repeated-field-or-an-unusual-field-name-is-refused) | `spec/formats/cran.md` | such a file uploaded or listed upstream; `R CMD build` writes none [I] |
| [H-4491](../../spec/formats/cran.md#h-4491--a-dependency-on-a-revision-of-rs-sources-is-not-read) | `spec/formats/cran.md` | a package with `R (>= r<rev>)` arrives [I] |
| [H-4561](../../spec/formats/cran.md#h-4561--an-upstream-file-of-a-version-r-holds-equal-to-a-stored-one-is-refused) | `spec/formats/cran.md` | an upstream directory with `1.0-1` and `1.0.1` of one name [I] |
| [H-4564](../../spec/formats/cran.md#h-4564--a-dependency-field-r-refuses-names-no-dependency) | `spec/formats/cran.md` | a stored file whose dependency field the reader refuses (H-4491) [I] |
| [H-4463](../../spec/formats/hex.md#h-4463--quaders-files-carry-no-freshness) | `spec/formats/hex.md` | a path between client and Quader without TLS that replays older signed files [I] |
| [H-4522](../../spec/formats/hex.md#h-4522--a-metadataconfig-with-an-atom-the-client-does-not-know-is-taken) | `spec/formats/hex.md` | a hand-made tarball with another atom; Hex's writer writes `true`, `false`, `undefined` only (Q-HEX-41) [I] |
| [H-4532](../../spec/formats/hex.md#h-4532--a-registry-key-of-a-family-other-than-ecdsa-is-skipped) | `spec/formats/hex.md` | hex.pm adding a key of another family; every key is ECDSA P-384 (page's V-live 2026-12-21) |
| [H-4177](../../spec/formats/rpm.md#h-4177--a-record-of-rocky-linux-that-names-its-cves-in-related-only-carries-no-kev-or-epss-flag) | `spec/formats/rpm.md` | the catalog listing one of the 26 records' CVEs; none on 2026-12-18 (page's V) [I whether since] |

</details>

## Accepted limits

The 1,045 accepted limits are split by one rule, which the development agent decided under the owner's documentation rules
([its row](#decided-by-the-development-agent)):

| Where it goes | Count | Which |
|---|---|---|
| Stays a documented gap under its heading | 494 | every accepted limit on a security page: the page lists the open gaps of its mechanism ([docs/security/README.md](../../security/README.md)) |
| Stays a documented gap under its heading | 335 | an accepted limit on a spec page of class security, data, availability or test: a risk or a missing proof a reader must weigh; and the five that the owner's choices keep as they are (H-2200, H-2081, H-821, H-803 parked, H-4475 by his Option B) |
| Moves into the normative text; the heading goes | 216 | an accepted limit on a spec page of class ux, correctness, ops or doc: a decided behaviour, written as a sentence of the requirement it limits or into the page's `## Deferred` (37 spec pages have one [V]) |

The 216 move in seven documentation packages, one per area, at the end: [GAP-83](#gap-83--limits-access-and-core), [GAP-84](#gap-84--limits-supply-chain), [GAP-85](#gap-85--limits-surfaces), [GAP-86](#gap-86--limits-older-formats-1), [GAP-87](#gap-87--limits-older-formats-2), [GAP-88](#gap-88--limits-newer-formats), [GAP-89](#gap-89--limits-formats-in-build). Each package's section lists its headings
per page. A builder who finds a moving heading that carries a risk a reader must weigh keeps it and says so in the report.

## Questions for the owner

### 1 · Does item 9 pull any of the parked items?

Eighteen hardenings and format features stand under "Parked, pulled only when he names one" in [open.md](../open.md) by his choice
of 2026-12-06; item 9 says "every other gap", and a choice of his stands until he reverses it in so many words. Nine of them are
OWNER rows here (H-46, H-22, H-746 since pulled and closed, H-891, H-2120, H-2141, H-2183, H-2170, H-35); the others the triagers kept as accepted limits
because they are parked. No package of this plan depends on the answer.

**Answered in part (the owner, 2026-12-21):** H-746 is pulled ("Ja, H-746 reinnehmen, nach GAP-48 einplanen"), as the package
DEB-RESUME, landed with chain 71. The other three marked "pull" wait for his word.

| Option | What it means |
|---|---|
| (a) All stay parked | Item 9 builds the 89 packages above; every parked heading stays as it is |
| (b) Pull the three marked "pull" below, keep the rest parked | three packages more, about 4.5 builder-days [I], built after the packages of their tier |
| (c) Pull a different set | he names the items; each becomes a package here before it is built |

| Parked item | Gap | Cost if pulled [I] | Recommendation |
|---|---|---|---|
| #29 signed backup manifests | [H-46](../../spec/backup-and-restore.md#h-46--backup-integrity-is-not-authenticated) | M, about 1.5 days: a manifest signed with a key sealed under the key ring, checked at restore | **pull**: a forged backup is a path to an `admin` binding through a restore; it also settles part (1) of H-555 and the precondition of H-558 |
| #120 merged doc fragments | [H-891](../../spec/formats/ansible.md#h-891--fragments-of-ansiblebuiltin-and-of-other-collections-are-not-merged-into-a-generated-entry) | M, about 1.5 days, in G5's option (b): merge the fragments of collections the installation holds, name `ansible.builtin`'s without their text | **pull (b)**: most file modules extend `ansible.builtin.files`; (b) bundles no other project's text, so no licence question arises |
| #126 Debian maintainer scripts | [H-2170](../../spec/formats/debian.md#h-2170--a-packages-maintainer-scripts-are-not-read-so-its-page-cannot-say-that-it-runs-code-on-install) | M, about 1.5 days: list `preinst`, `postinst`, `prerm`, `postrm` from the control archive under R-ARCH-028's bounds | **pull**: npm's page already says that a version runs an install script (R-UI-221), and a decision at one format holds for every format; the contents job already opens the archive |
| #31 two-person rule | [H-22](../../spec/authorization.md#h-22--no-two-person-rule-for-permission-changes) | L: pending changes approved by a second administrator | keep: an approval step in every permission change goes against "simple by default" |
| #33 spool encryption | [H-2](../../spec/architecture.md#h-2--the-upload-spool-is-not-encrypted-by-quader) | — | keep: the node's disk encryption covers it |
| #34 parser sandbox | [H-1](../../spec/architecture.md#h-1--format-code-runs-in-process-without-isolation) | L [I] | keep: the `scanner` role already isolates image analysis, and R-ARCH-028 bounds memory, time and expansion |
| #47 to #50 signing keys and attestations | [H-1188](../../security/artifact-signatures.md#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database), [H-1215](../../security/artifact-signatures.md#h-1215--a-remotes-and-a-virtuals-images-carry-quaders-attestation-only-through-the-api), [H-1189](../../security/artifact-signatures.md#h-1189--the-time-and-the-facts-of-an-attestation-are-quaders-own-claim), [H-1192](../../security/artifact-signatures.md#h-1192--the-signing-key-is-in-memory-and-in-a-secret-or-the-database-not-in-hardware) | L each [I] | keep: each is a policy beyond the default (a time witness, keys in hardware, Quader's receipt among a remote's referrers), and the Helm way already avoids H-1188 (its own text) |
| #101 the reference environment | [H-821](../../spec/architecture.md#h-821--most-targets-of-r-arch-027-are-not-measured-because-the-reference-environment-does-not-exist), [H-803](../../spec/ha-and-helm.md#h-803--the-sizing-profiles-are-not-measured) | money: a reference cluster | keep: it costs money only he can spend |
| #37 NuGet upstream digest | [H-35](../../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest) | L, one upstream request per miss | keep: every package of nuget.org carries its repository signature, which Quader verifies (R-SIG-029) and the signature gate enforces |
| #41 Java archives in the image scan | [H-810](../../security/image-scanning.md#h-810--java-archives-are-not-analysed) | — | keep: the default tool, Grype, reads them (`deploy/helm/quader/values.yaml:226-229` [V]); only a Trivy image lacks them |
| #110 OCI, Debian and generic documentation | [H-2081](../../spec/api-and-ui.md#h-2081--documentation-that-belongs-to-oci-debian-and-generic-files-is-not-shown-as-documentation) | M each kind [I] | keep: each kind of documentation needs a reader of its own and his decision whether it is regularly present (its own text) |
| #118 Galaxy import checks | [H-2183](../../spec/formats/ansible.md#h-2183--the-import-does-not-check-a-licence-against-spdx-the-sanity-ignore-files-or-the-execution-environments-files) | M, and an SPDX list to keep current | keep: the checks refuse or warn about nothing a client needs |
| #125 role metadata | [H-2120](../../spec/formats/ansible.md#h-2120--a-roles-minimum-ansible-version-platforms-and-licence-are-not-shown), [H-2141](../../spec/formats/ansible.md#h-2141--a-remotes-role-has-no-entry-points) | M each | keep: roles are Galaxy's legacy path, served by translation (Q-ANS-6) |
| #127 Debian upstream descriptions | [H-2200](../../spec/remote-curation.md#h-2200--a-debian-package-of-the-upstream-shows-no-long-description-homepage-or-relations) | M [I], with a schema change and the parse of `Translation-en` | keep: the tab already says these are shown once a version is stored (its own text) |

**Recommendation: (b).** The three marked "pull" each close a gap a user or an administrator meets (a forged backup, empty
documentation tables, a package page that does not say it runs code) at M cost without a new step in
the plain path; the rest either cost money, add a step against "simple by default", or prove a second time what a check already
proves.

## Spot checks

57 rows read against the code at `05ce724f4` (the files named are unchanged on `306fe391d` unless the row says otherwise),
weighted to STALE and to CLOSE of class security and data, and every row the first ten packages rest on. Where a row disagreed, its
triage file is corrected and says so.

| Row | What was read | Where | Result |
|---|---|---|---|
| [H-569](../../security/backup-and-restore.md#h-569--upstream-storage-and-format-settings-of-a-repository-come-back-with-a-restore) | the diff a repository update writes | `internal/repository/narrowed.go:26-49` | agreed [V] |
| [H-4033](../../spec/formats/alpine.md#h-4033--a-key-taken-out-of-apkupstreamkeys-comes-back-with-a-restore) | the key part of the replay | `internal/repository/journal_replay.go:955-964` | agreed: Debian's alone; extended in GAP-1 [V] |
| [H-885](../../security/visibility.md#h-885--the-installations-default-level-is-not-journaled) | the journaled visibility events | `internal/visibility/visibility.go:320-327` | agreed (also H-1002) [V] |
| [H-2460](../../security/visibility.md#h-2460--a-restore-to-before-someone-joined-a-group-that-marks-its-members-external-leaves-them-internal) | the principal's replay | `internal/auth/principal/journal_replay.go:24` | agreed [V] |
| [H-50](../../spec/formats/nuget.md#h-50--a-restore-revives-nuget-versions-deleted-after-the-backups-snapshot-and-can-free-lost-version-numbers) | NuGet's replay | `internal/formatdata/nuget/journal_replay.go:16-20`, `:236-242` | agreed; narrowed by GAP-2 [V] |
| [H-630](../../spec/formats/debian.md#h-630--a-restore-without-remote-caches-forgets-the-newest-upstream-release-a-remote-had-seen) | the release record and the restore's fixup | `internal/meta/postgres/migrations/00062_deb_remote.sql:9-19`, `internal/backup/fixup/deb.go:17-20` | agreed [V] |
| H-644 (ended with chain 79) | OCI's replay | `internal/formatdata/oci/journal_replay.go:30` | agreed [V] |
| H-3204 (ended with chain 79) | Ollama's replay | `internal/formatdata/ollama/journal_replay.go:26-31` | agreed: it registers only the deletion [V] |
| [H-51](../../spec/formats/npm.md#h-51--a-restore-reverts-npm-metadata-changes-made-after-the-backups-snapshot) | npm's replay | `internal/formatdata/npm/journal_replay.go:27-33` | agreed [V] |
| [H-460](../../spec/bastion.md#h-460--without-a-signing-key-the-entries-on-the-volume-are-not-authenticated) | the Bastion role's key rule and the chart | `internal/config/bastion_role.go:397-398`, `deploy/helm/quader-bastion/values.yaml:183-184` | agreed (also H-2316) [V] |
| [H-451](../../spec/bastion.md#h-451--a-ranged-read-of-a-cached-artifact-is-not-verified) | the xorb read and the cache's range read | `internal/bastion/engine/xet.go:185-196`, `internal/bastion/cache/store.go:370-373` | agreed on the mechanism; the heading's sentence on `OpenRange` is wrong for xorb reads, corrected in GAP-4 or GAP-81 [V] |
| [H-428](../../spec/bastion.md#h-428--the-ops-listener-of-a-bastion-serves-its-metrics-without-authentication) | the role's validation | `internal/config/bastion_role.go:452-457` | agreed [V] |
| [H-1318](../../security/stored-content-visibility.md#h-1318--the-bastions-cache-shows-sizes-counts-and-times-and-stays-plain-without-a-key) | the chart's key values | `deploy/helm/quader-bastion/values.yaml:186-187` | agreed; merged into GAP-4 [V] |
| [H-2576](../../spec/bastion.md#h-2576--a-bastion-replica-that-ends-without-its-drain-loses-its-count-of-cache-hits-since-its-last-report) | the usage buffer | `internal/bastion/usage/usage.go:61` | agreed: held in memory only [V] |
| [H-2282](../../security/bastion.md#h-2282--the-usage-and-the-state-a-bastion-reports-are-its-word) | the usage report's shape | `internal/bastion/iface/usage.go:27-31` | agreed: no report ID [V] |
| [H-2481](../../security/bastion.md#h-2481--a-read-shape-is-kept-under-the-bastions-caller-without-checking-that-the-marking-names-that-caller) | the forward's credential | `internal/bastion/engine/forward.go:321-327`, `internal/bastion/engine/credential.go:53` | agreed [V] |
| [H-2480](../../security/bastion.md#h-2480--a-stolen-bastion-token-counts-as-one-more-deployment-through-another-base-url-of-the-main-installation) | the main installation's contact | `internal/bastionmain/contact.go:110-128` | agreed [V] |
| [H-445](../../spec/bastion.md#h-445--a-bastion-clock-ahead-of-the-main-installations-shortens-the-feed-lookback) | the link's check and the feed | `internal/bastion/link/link.go:492-496`, `internal/bastionmain/feed.go:670` | agreed [V] |
| [H-436](../../spec/bastion.md#h-436--deleting-a-registration-deletes-its-token-rows-so-a-later-use-of-a-deleted-token-is-unknown-and-not-logged) | the identity and Bastion tables, the registration | `internal/meta/postgres/migrations/00007_identity.sql:139`, `00032_bastion.sql:22`, `internal/bastionmain/registrations.go:830` | agreed [V] |
| [H-385](../../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period) | the feed's events and what yields no entry | `internal/bastionmain/feed.go:64`, `:94`, `:265-266` | **corrected**: narrowed, not deleted (a person's removal yields no entry); G1.md says so [V] |
| [H-1380](../../spec/bastion.md#h-1380--changes-the-feed-does-not-carry-reach-registry-token-and-package-narrowed-readers-within-the-revalidation-periods-no-longer-at-their-next-read) | as H-385 | `internal/bastionmain/feed.go:94` | **corrected** with H-385: goes into its rest [V] |
| [H-93](../../security/login-and-sessions.md#h-93--an-enabled-local-administrator-without-a-password-file-starts-silently) | the binary default and the password file | `internal/config/login.go:396`, `internal/auth/oidc/breakglass.go:106-107` | agreed [V] |
| [H-3593](../../security/login-and-sessions.md#h-3593--a-tab-left-open-and-seen-keeps-its-session-until-the-absolute-deadline) | the session's idle deadline | `internal/auth/session/store.go:288-300` | agreed [V] |
| [H-2588](../../security/login-and-sessions.md#h-2588--a-cloned-security-key-is-not-detected) | the security key's counter | `internal/auth/oidc/securitykey.go:136-138` | agreed [V] |
| [H-2521](../../security/login-and-sessions.md#h-2521--a-sign-in-through-an-older-replica-during-the-rollout-that-removes-a-provider-keeps-its-synchronized-groups) | the removal of login providers at start | `internal/app/migrate_declared.go:60` | agreed [V] |
| [H-328](../../security/login-and-sessions.md#h-328--well-formed-random-session-cookies-each-cost-an-indexed-query-and-are-not-counted-as-failed-credentials) | the session branch of the stage and the throttle | `internal/auth/stage.go:649-655` (no count on `ErrInvalid`), `:541` (the throttle on tokens only) | agreed [V] |
| [H-3742](../../spec/storage.md#h-3742--a-copy-jobs-fetches-through-a-remote-are-charged-to-nobody) | the copy's charge and the job's caller | `internal/files/copy.go:446-450`, `:723`; `internal/api/v1/copy_api.go:88` | agreed: the job's caller carries no charge [V] |
| [H-3003](../../security/tokens-and-credentials.md#h-3003--a-holder-of-the-key-ring-mints-a-download-grant-for-any-token-it-knows-the-id-of) | the download grant | `internal/auth/downloadgrant/grant.go:208-215` | agreed [V] |
| [H-2720](../../spec/identity-and-authentication.md#h-2720--the-command-line-login-tells-an-unauthenticated-caller-whether-a-repository-key-exists) | npm's routes | `internal/formats/npm/routes.go:107-113` | agreed; where the `404` is answered is not traced (GAP-10's first step) [V] |
| [H-78](../../security/egress.md#h-78--a-nat64-prefix-shorter-than-96-is-not-checked) | the outbound policy | `internal/config/outbound.go:173-175`, `internal/outbound/policy.go:131-136` | agreed [V] |
| [H-1252](../../security/object-store-connections.md#h-1252--a-server-side-copy-or-an-adopted-object-counts-as-present-before-it-is-read) | the order of a ranged read | `internal/blob/connections.go:300-320` | agreed [V] |
| [H-2314](../../security/bastion.md#h-2314--a-narrowing-reaches-a-bastions-pages-only-at-its-next-poll-after-the-run) | the catalogue's record (STALE) | `internal/bastion/catalogue/catalogue.go:121-123` | agreed: narrow [V] |
| [H-442](../../spec/bastion.md#h-442--a-401-states-the-subject-as-invalid-whether-the-credential-was-rejected-or-none-was-sent) | the read flow (STALE) | `internal/bastion/engine/readflow.go:257-266` | agreed: delete [V] |
| [H-1003](../../security/image-scanning.md#h-1003--the-analyser-is-an-upstream-build-with-the-vulnerabilities-of-its-day) | the scanner default (STALE) | `deploy/helm/quader/values.yaml:226-229` | agreed: narrow (Grype is the default) [V] |
| [H-1194](../../security/artifact-signatures.md#h-1194--a-gate-that-accepts-any-anchor-passes-what-any-identity-of-the-public-sigstore-signed) | npm's and PyPI's signature checks (STALE) | `internal/formats/npm/signatures.go:260-267`, `internal/formats/pypi/signatures.go:92-97` | agreed: narrow [V] |
| [H-2060](../../security/data-and-secret-flow.md#h-2060--an-address-stored-before-rule-7-keeps-its-query) | the redaction (STALE) | `internal/observability/redact.go:108-116` | agreed: delete; its rest is about the owner's installation [V] |
| [H-2800](../../spec/backup-and-restore.md#h-2800--resume-deletions-does-not-check-that-the-old-installation-is-stopped) | the deletions' maintenance (STALE) | `internal/maintenance/deletions.go:48-56` | agreed: delete [V] |
| [H-4011](../../spec/formats/rpm.md#h-4011--a-change-of-the-folder-depth-is-taken-without-its-check) | RPM's index wiring (STALE) | `internal/app/wire_rpm_index.go:168-175` | agreed: delete [V] |
| [H-4241](../../spec/formats/rubygems.md#h-4241--versions-names-a-version-a-delivery-rule-refuses) | RubyGems' build (STALE) | `internal/formats/rubygems/build.go:37-48` | agreed: delete; the heading itself says closed [V] |
| [H-4028](../../spec/formats/alpine.md#h-4028--a-v3-packages-data-is-not-checked-against-its-file-hashes) | apk's decoder | `internal/formats/apk/adb/decode.go:28-32` | agreed [V] |
| [H-3231](../../spec/formats/generic.md#h-3231--a-file-that-changes-without-a-redirect-is-served-as-first-fetched) | the generic remote | `internal/formats/generic/remote.go:17-19` | agreed [V] |
| [H-900](../../security/ansible-documentation.md#h-900--a-remote-versions-documentation-outlives-the-eviction-of-its-archive) | the Ansible remote's queries | `internal/meta/postgres/queries/ansible_remote.sql:88-99` | agreed [V] |
| [H-564](../../spec/ha-and-helm.md#h-564--the-platform-check-does-not-show-that-a-base-backup-exists-or-a-restore-works) | the platform backup | `internal/backup/platform/platform.go:28-34` | agreed [V] |
| H-3761, closed by GAP-18b | Go's verification | `internal/formats/go/verify.go:130-145` | agreed [V] |
| [H-3734](../../security/terraform.md#h-3734--a-git-locations-tree-is-bound-by-sha-1-without-collision-detection) | the Terraform git pack and `go.mod` | `internal/formats/terraform/git_pack.go:10`, `:109`; no `sha1cd` in `go.mod` | agreed [V] |
| [H-3575](../../security/nuget-remote.md#h-3575--an-upstreams-vulnerability-pages-are-not-narrowed-by-the-claims-of-local-repositories) | NuGet's upstream vulnerability page | `internal/formats/nuget/vuln_upstream.go:313-316` | agreed [V] |
| [H-811](../../security/image-scanning.md#h-811--the-block-of-an-image-is-the-block-of-its-manifest) | OCI's manifest handler and serve check | `internal/formats/oci/handlers_manifest.go:188-192`; `internal/formats/oci/servecheck.go` has no refusal of a blocked image's files | agreed; GAP-30's first step proves it with a unit test [V] |
| [H-2541](../../security/malware-scanning.md#h-2541--below-three-levels-a-gzip-xz-or-bzip2-stream-is-handed-to-clamd-whole) | the malware unpacker | `internal/malware/unpack/unpack.go:185` | agreed [V] |
| [H-4123](../../spec/formats/cargo.md#h-4123--a-crate-name-of-mixed-spellings-is-checked-in-two-of-them) | Cargo's catalogue | `internal/formats/cargo/catalogue.go:171-176` | agreed [V] |
| [H-1277](../../security/download-links.md#h-1277--a-links-bytes-are-checked-by-the-client-alone) | pub's e2e case | `test/e2e/pub_test.go:391` | agreed: the case exists; the heading's sentence is stale (GAP-81) [V] |
| [H-67](../../security/transport-encryption.md#h-67--a-revoked-client-certificate-is-refused-only-from-a-list-the-operator-delivers) | the TLS handshake and the client CA setting | `internal/httpserver/tls.go`, `internal/config/endpoints.go:83-98` | **corrected**: DORMANT → CLOSE, with H-1178 (G3.md, G2.md say so) [V] |
| [H-4459](../../spec/formats/hex.md#h-4459--publishing-with-a-workload-identity-is-not-served) | the generic CI exchange | `docs/spec/ci-federation.md:14`, `internal/ci/exchange.go` | **corrected**: the premise; OWNER → PLANNED (HEX-6) [V] |
| [H-567](../../spec/backup-and-restore.md#h-567--hand-written-journal-objects-are-tried-at-replay-level-not-through-the-restore-job-on-a-cluster) | G3's own row | — | **corrected**: ACCEPT → STALE [I] |
| [H-4010](../../spec/repositories-and-proxy.md#h-4010--after-the-update-that-brings-r-repo-080-a-debian-repository-has-no-signing-key-until-a-manager-rotates) | G4's own row | — | **corrected**: ACCEPT → STALE [I]; whether the owner's installation has its keys is not checked |
| [H-4475](../../spec/formats/nuget.md#h-4475--nugetorgs-terms-name-microsofts-own-offerings-for-microsofts-products-only) | the owner's answer of 2026-12-21 | — | **corrected**: OWNER → ACCEPT (his Option B) [V] |

## Changes since `05ce724f4`

`main` is at `306fe391d`, four commits later [V]:

| Commit | What | Effect on the headings |
|---|---|---|
| `1c0ad4649` | the plans of failed downloads and CRAN drop the packages that landing brought | none; CRAN's plan no longer lists CRAN-7 and CRAN-10 |
| `fa7f1a7dd` | the security review's report (SECURITY_REPORT.md) | none (a separate effort, [step 6](#continue-in-a-separate-session)) |
| `d89eecd3e` | the translation files follow the sources of the landed screens | none |
| `306fe391d` | a CRAN remote names an index or `archive.rds` past its bound as Quader's refusal | none added or removed; it changes the bounds [GAP-55](#gap-55--memory-guard-reads) waits for |

Chain 65 (DL-WHY-6, CRAN-9, CRAN-8), brought to `main` with this plan, changes two headings [V]: CRAN-8 withdrew
H-4413 (an R-universe remote needs its file host as an extra host: a remote follows a redirect to any host the egress rules admit,
[Q-CRAN-78](../../spec/formats/cran.md#q-cran-78--no-hint-names-a-file-host-a-remote-follows-a-redirect-to-any-host)), so its row is
deleted; CRAN-8 added
[H-4571](../../spec/formats/cran.md#h-4571--the-connection-test-fetches-one-package-file) (the connection test fetches one package
file, up to 64 MiB, into the upstream's traffic), triaged ACCEPT that stays: the test proves the file path once, and every file the
remote fetches is held to its sum at its first install (R-CRAN-017). The count stays 1,410.

Chain 66 (VSX-7, VSX-6, DL-WHY-8, SWITCH-1, SIG-WORDS), brought to `main` with the owner's word that every package is discussed
with him, changes nine headings [V]. Removed, their rows deleted: H-4480 (DL-WHY-8, the PLANNED row), H-4518 (VSX-7) and H-4519
(VSX-6), both PLANNED, and H-4540 (VSX-7 split the asset route: a version's documents and web resources are metadata, the `.vsix`
alone a download), which [GAP-35](#gap-35--vsx-remote-trust) no longer closes; its days are estimated again when it is discussed.
Added, triaged here into [G6.md](gaps-triage/G6.md) and [G2.md](gaps-triage/G2.md): H-4577 ACCEPT (a publisher blocked but for one
extension is not in the control manifest, which makes an editor remove all it names), H-4578 ACCEPT until VSX-9 or VSX-10 measures
VS Code for the Web (a web resource's first read fills the `.vsix` under the metadata limits), H-4579 ACCEPT (the release age counts
from the upstream's own timestamp), H-4580 PLANNED by VSX-8 (re-check a stored `no_key` signature when its key arrives), H-4583
PLANNED by DL-WHY-9 (the tab **Upstream** names an internal upstream's host to every reader). The count is 1,411.

Chain 67 (CRAN-11, HEX-3, HEX-5, HEX-1) and chain 68 (CRAN-FIX, DL-WHY-9) change six headings [V]. Removed, its row deleted:
H-4583 (DL-WHY-9 withholds an internal upstream's host from a plain reader). Added, triaged into [G6.md](gaps-triage/G6.md) and
[G4.md](gaps-triage/G4.md): H-4590 PLANNED (CRAN's Current mark on a remote, a follow-up in CRAN's plan), H-4591 ACCEPT (an online
remote that cannot reach its upstream fails closed beside a first upload, R-REPO-048), H-4592 PLANNED by OFFLINE-NAMES (an offline
Debian or RPM remote with no stored index still refuses a first upload beside it), H-4600 PLANNED (HEX-11 decides whether an
exposure by requirement admits Mix's pre-releases), H-4601 PLANNED (HEX-8 measures hard links and devices in real tarballs before
the refusal is kept or eased). None of the six belongs to a GAP package. The count is 1,415.

Chain 69 (BLOB-WHY, BLOB-WHY-2, VSX-8, CRAN-12) changes three headings [V]. Retitled: H-4580, which VSX-8 narrowed to a key added
as a trust anchor later (a key document the remote stores re-queues its `no_key` signatures), now ACCEPT. Added, triaged into
[G6.md](gaps-triage/G6.md): H-4613 ACCEPT (renv sends a package's name and version to `crandb.r-pkg.org` on a restore of an archived
version, a private package's too; only the user's egress rules can stop a client's own request) and H-4614 ACCEPT (pak fetches
Bioconductor's system requirements from github.com). The count is 1,417.

Chain 70 (HEX-6, VSX-9, RED-67, SIG-ROOT-AGE, DL-PROGRESS) adds seven headings [V], triaged into [G6.md](gaps-triage/G6.md) and
[G4.md](gaps-triage/G4.md): H-4581 ACCEPT (a remote's extension shows its readme and icon once its `.vsix` is stored), H-4582 ACCEPT
(no list of the extensions that name one), H-4602 PLANNED by ANON-ROUTE (Mix's daily version check has no credential), H-4603
PLANNED after HEX-11 (Hex signs its registry documents at every read), H-4607 PLANNED (Open VSX's pre-release mark in the lists of
versions), H-4608 PLANNED by VSX-11 (an extension repository's own wiki level) and H-4619 PLANNED by LIST-JUMP (a stacked list
moves its opened details 200 ms after a measurement). The owner's words of the same day change two verdicts: H-3144 from ACCEPT to
PLANNED by FILL-RESUME, H-746 from OWNER to PLANNED by DEB-RESUME ([open.md](../open.md#1--next-in-this-order), item 8). None of the
nine belongs to a GAP package. The count is 1,424.

Chain 71 (VSX-10, GAP-48, DEB-RESUME, FILL-RESUME, WORKER-SLOTS) changes nine headings [V]. Removed, their rows deleted: H-2467,
H-726, H-742 (GAP-48), H-746 (DEB-RESUME) and H-3144 (FILL-RESUME). Added, triaged into [G6.md](gaps-triage/G6.md),
[G5.md](gaps-triage/G5.md) and [G3.md](gaps-triage/G3.md): H-4626 ACCEPT (code-server reads a private repository's control manifest
without its token; naming the blocked extensions to everybody would tell more), H-4630 ACCEPT (a Debian mirror that keeps only the
newest versions stores its first package after its last index), H-4632 ACCEPT (a client whose request continues a cut fill waits until
the file is whole; the fill goes on when it gives up) and H-4633 ACCEPT (an upstream without a length, a strong validator and a known
digest is fetched again from its first byte, since joined parts could mix two versions). The count is 1,423.

Chain 72 (VSX-11, VSX-12, HEX-7, HEX-8, HEX-9, HEX-11) changes thirteen headings [V]. Removed, their rows deleted: H-4608 (VSX-11: an
extension repository has a wiki level of its own), H-4533 (HEX-8 keeps the key lists) and H-4600 (HEX-11: a range is read as Mix reads
it). Added, triaged into [G6.md](gaps-triage/G6.md): H-4637, H-4638, H-4647, H-4648, H-4650, H-4657 and H-4658 ACCEPT, H-4640 PLANNED by
HEX-12, H-4644 and H-4645 PLANNED by HEX-REPLACE (the owner's answers of the same evening). H-4601 goes from PLANNED to
ACCEPT with HEX-8's measurement. None of them belongs to a GAP package. The count is 1,430.

Chain 73 (DOCS-WEBP, VSX-13, HEX-10, HEX-REPLACE, ANON-ROUTE, HEX-CACHE, OFFLINE-NAMES, LIST-JUMP, NUM-WHY) changes fourteen headings
[V]. Removed, their rows deleted: H-4590 and H-4619 (LIST-JUMP), H-4592 (OFFLINE-NAMES), H-4602 (ANON-ROUTE), H-4603 (HEX-CACHE) and
H-4644 (HEX-REPLACE, the owner's "Option C"). Retitled: H-4645, now the outage that HEX-REPLACE leaves, ACCEPT by the owner's answer.
Added: H-4661, H-4662, H-4669 and H-4675 ACCEPT and H-4660 PLANNED as a follow-up in [G6.md](gaps-triage/G6.md), H-4665 and H-4673
ACCEPT in [G4.md](gaps-triage/G4.md). None of them belongs to a GAP package. The count is 1,431.

Chain 74 (HEX-12, HEX-13, SIGN-PORT, VSX-TRUST, VSX-TOKENURL, FILL-TRUTH, PRE-MARK, SETTING-WORDS, CONAN-12, MIRROR-PRE, POLISH-1) changes
thirteen headings [V]. Removed, its row deleted: H-4607 (PRE-MARK). Retitled: H-4448 (VSX-TRUST served trusted publishing; the publish
checks are left, ACCEPT) and H-4640 (HEX-12 decided it, ACCEPT). Added: H-4679 and H-4680 ACCEPT in [G2.md](gaps-triage/G2.md), H-4671
and H-4672 PLANNED for WORDS-2 in [G4.md](gaps-triage/G4.md), H-4678, H-4684, H-4686, H-4687 and H-4695 ACCEPT and H-4685 OWNER in
[G6.md](gaps-triage/G6.md). H-4677 (VSX-TRUST) and H-4688 (PRE-MARK) came and went inside the chain. H-4660 keeps its heading, closed by
POLISH-1 but for a Bastion that hides repositories: its row is ACCEPT. None of them belongs to a GAP package. The count is 1,440.

Chain 75 (MAVEN-STREAM, CAT-PRE, CONAN-13, POLISH-2, VSX-CRED, TIDY-1, HEX-14, WORDS-2, RENDER-TOOLS, WORDS-3, TIDY-2, WORDS-4,
RENDER-FIX, RESTORE-KEYS, REPLAY-KINDS, POLISH-3) changes ten headings [V]. Removed, their rows deleted: H-4672 (WORDS-3) and H-4686
(HEX-14). Narrowed: H-4671 (WORDS-2, ACCEPT) and H-3800 (REPLAY-KINDS: the replay queues the reindex, a window is left, ACCEPT).
Added: H-4681 ACCEPT and H-4682 and H-4689 PLANNED for RENDER-CHECKS in [G4.md](gaps-triage/G4.md), H-4674 and H-4696 ACCEPT in
[G6.md](gaps-triage/G6.md), H-4698 ACCEPT in [G3.md](gaps-triage/G3.md). H-4697 (TIDY-2) came and went inside the chain. H-4685 is
ACCEPT on the owner's word of 2026-12-22. None of them belongs to a GAP package. The count is 1,444.

Chain 76 (ANSIBLE-TOMB, CODES-SYNC, STATUS-422) adds two headings [V]: H-4699 PLANNED for STATUS-RULES in [G4.md](gaps-triage/G4.md)
and H-4700 PLANNED for ANSIBLE-JOURNAL in [G5.md](gaps-triage/G5.md). Neither belongs to a GAP package. The count is 1,446.

Chain 77 (ANSIBLE-JOURNAL, JOURNAL-NPM, RENDER-CHECKS, STATUS-RULES, POLISH-4) changes eight headings [V]. Removed, their rows deleted:
H-4682 and H-4689 (RENDER-CHECKS) and H-4700 (ANSIBLE-JOURNAL). Narrowed: H-4699 (STATUS-RULES, ACCEPT). Added: H-4701 ACCEPT and H-4702
PLANNED for POLISH-5 in [G4.md](gaps-triage/G4.md), H-4704 and H-4705 PLANNED for JOURNAL-DEB and its successors in
[G3.md](gaps-triage/G3.md), H-4708 DUP of H-553 in [G5.md](gaps-triage/G5.md). None of them belongs to a GAP package; H-51 of GAP-3 lost its
part on moves to JOURNAL-NPM. The count is 1,448.

Chain 78 (JOURNAL-DEB, CLIENT-KEYS, POLISH-5, INDEX-WAIT, BASTION-MENU) changes four headings [V]. Added: H-4709 DUP of H-553 in
[G5.md](gaps-triage/G5.md), H-4711 ACCEPT and H-4716 PLANNED for INDEX-WAIT-2 in [G4.md](gaps-triage/G4.md). Retitled and narrowed: H-4702
(POLISH-5, six codes instead of nine, ACCEPT). H-4710 (JOURNAL-DEB) came and went inside the chain. None of them belongs to a GAP package.
The count is 1,451.

Chain 79 (JOURNAL-OCI, INDEX-WAIT-2, PG-INIT, POLISH-6, RESTORE-FULL, JOURNAL-OLLAMA) changes six headings [V]. Removed, their rows deleted:
H-644 and H-3204 of GAP-3, which keeps H-51 (JOURNAL-OCI, JOURNAL-OLLAMA), and H-4716 (INDEX-WAIT-2). Added: H-4714 and H-4723 DUP of H-553
and H-4722 PLANNED in [G5.md](gaps-triage/G5.md). H-4715 (JOURNAL-OCI) came and went inside the chain. The count is 1,451.

Chain 80 (JOURNAL-NUGET, POLISH-7, SHARED-LAYER, POLISH-8, SYMBOL-PUSH, FILL-TWICE) changes seven headings [V]. Removed, their rows deleted: H-4705
(JOURNAL-NUGET) and H-4722 (SHARED-LAYER). Added: H-4725 PLANNED for GAP-3 (NuGet's counterpart of H-51), H-4731 (Ollama's counterpart of
H-643), H-4732 and H-4735 in [G5.md](gaps-triage/G5.md). H-4726 (JOURNAL-NUGET) came and went inside the chain. Added too: H-4742
PLANNED for TAKEOVER, its row with the other gaps of repositories-and-proxy.md. The count is 1,454.

With chain 81 (2026-12-22): H-4747 (HELD-WAIT) ACCEPT in [G4.md](gaps-triage/G4.md); H-4742 and H-4735 are narrowed. H-4736
(TRASH-TWICE) and H-4743 (TAKEOVER) came and went inside the chain. The count is 1,455.

With chain 82 (2026-12-23): JOURNAL-SIGN (the owner's "B") ended H-585, H-606, H-629, H-1375, H-3203, H-4708, H-4709, H-4714 and H-4723
and narrowed H-553. Added, all ACCEPT: H-4749, H-4750 and H-4751 (JOURNAL-SIGN) in [G3.md](gaps-triage/G3.md), H-4740 (POLISH-9, which
narrowed H-4701) in [G4.md](gaps-triage/G4.md). Four of the ended ones were pairs of GAP-82 and left its table. The count is 1,450.

What the chains of the fix run changed since stands under [the count of 2026-12-25](#read-against-main-on-2026-12-25). Headings
otherwise added, removed or retitled: none [V]. The first package's builder takes the count again ([step
5](#continue-in-a-separate-session)).

## Stale plan state lines

The triagers found these plans' state lines behind `main`. They are not edited here; the development agent corrects them in a
change of their own.

| Plan | Its state line says | What `main` shows |
|---|---|---|
| [sbt-plan.md](sbt-plan.md) | (2026-12-18) specified, nothing built | built whole with chain 36 (open.md's resume [V]) |
| [nuget2-plan.md](nuget2-plan.md) | (2026-12-18) specified, nothing built | built whole with chain 35 (open.md's resume [V]) |
| [composer-plan.md](composer-plan.md) | (2026-12-18) specified, nothing built | built whole with chain 36 (open.md's resume [V]) |
| [rubygems-plan.md](rubygems-plan.md) | (2026-12-18) specified, nothing built | built whole with chain 37 (open.md's resume [V]) |
| [formats-completion-plan.md](formats-completion-plan.md) | (2026-12-14) being built | every FC package landed (G4's notes) [I] |
| [leftover-plan.md](leftover-plan.md) | in work since 2026-12-15 | every LO package landed (G4's notes) [I]; LO-111 is live (H-3742 [V]) |
| [cran-plan.md](cran-plan.md) | listed CRAN-7 and CRAN-10, which had landed | corrected on `main` by `1c0ad4649` [V] |

Beside these, [open.md](../open.md)'s "Global features kept for later" still lists npm trusted publishing, which is built (R-NPM-022);
open.md is not edited by this plan.
