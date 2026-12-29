# Quader · Working rules

Every rule that governs how Quader is developed, for the development agent and for every subagent it starts. The owner's words
stand in German as he wrote them, with their date. The stage rules (pre-alpha without backward compatibility, CI and releases
until the first stable release, tests stay runnable, simple by default, one scrollbar, the spinner, naming a unit after its tool)
are in [CLAUDE.md](../../CLAUDE.md) and are not repeated here. What is open is in [open.md](open.md); where to start is
[README.md](README.md).

## 1 · Mandate

The owner has authorized, for every run:

- Develop autonomously: decide design questions and record them (section 5).
- Commit directly on `main` and push to `origin main`. Tags and GitHub releases are made by the pipeline (Semantic Release),
  never by hand.
- Orchestrate subagents in parallel (section 3).

Ask him first before: force pushes, rewriting history, deleting branches (also the `origin/p7-*` branches), tags, releases or
data, changing repository settings or secrets, installing software that needs admin rights or changes the machine outside the
repository (name the exact command instead), and anything that costs money.

## 2 · Hard rules

These go into every subagent's brief.

1. **No attribution.** No `Co-Authored-By` or any other trailer, and no statement that an AI, an assistant or a language model
   wrote, decided or reviewed anything, in commits, tags, release notes, pull requests, code, comments or docs; nor the name of
   the model or vendor the development runs on. The decider of a design question is written as "the development agent". Which
   model a subagent runs on is the owner's to say (2026-11-20); its name stays out of the repository. The product's agent feature
   ([agent-plan.md](plans/agent-plan.md)) is a feature like any other (the owner, 2026-12-14, "Option a"): its code, spec,
   documentation and plan name the model API it speaks and the embedding model it ships, with its licence, as any dependency.
2. **White-label.** The feature catalog was derived from a commercial artifact repository product the owner compares against.
   Never name or cite it, never hint at it: no product or vendor names, no "the source says", no copied wording, no vendor paths
   or field names. Before every commit run the white-label scan over the whole repository (excluding `.git`); it must print
   nothing. Its pattern is kept outside this public repository, in the development agent's local memory. Third-party standards
   and ecosystems (npm, NuGet, GitLab, OCI, Kubernetes, PostgreSQL, Valkey, RFCs) may be named.
3. **Versions, no major release.** Quader stays on major version 0 ([ADR-124](../decisions.md#adr-124--releases-stay-on-major-version-0));
   Semantic Release sets every version from the conventional commits ([release flow](../developer/releasing.md#release-flow)).
   No `!` and no `BREAKING CHANGE` text in any commit or merge message: a breaking change is a plain `feat:` or `fix:` that
   describes the break in its body (the owner, 2026-11-17: "DU MACHST KEINEN MAJOR RELEASE !!! VERBOTEN !!!").
4. **Spec first.** [docs/spec/](../spec/README.md) is the source of truth. Requirement IDs (`R-…`) appear in test names or
   comments and in commit bodies. A deviation is decided and written back into the spec in the same change.
5. **One version per tool, the newer one.** Every tool is pinned once and read from that pin by local builds and CI. Where the
   machine and a pin differ, the older side moves to the newer version, never the reverse and never a second version beside it
   (the owner, 2026-12-07: "Lokale Werkzeuge die älter sind immer updaten. Älte CI immer auf neuere Version updaten").
   `make versions-check` shows the difference.
6. **Documentation in the same change.** Code and its documentation move together: README, [docs/developer/](../developer/README.md),
   [docs/security/](../security/README.md), spec, and this plan. English for code, comments, commits and docs; German for
   messages to the owner. Docs are "so lang wie nötig, so kurz wie möglich" and illustrated (the owner, 2026-11-28: "Außerdem
   wünsche ich mir mehr Illustrationen auf den einzelnen Doku-Seiten, weil es sonst so leblos aussieht"): a page a change touches
   is shortened where it says more than a reader needs, and a flow or a structure is shown as a table or a diagram. A change of what
   a format does, and a new format, also updates every page that lists formats per mechanism (the manual, `docs/developer/`,
   `docs/security/`; the checklist of [formats.md](../developer/formats.md) names them), and a format a user can create has its manual
   page from its first package (the owner, 2026-12-20: "Es ist eine Pflichtaufgabe in jedem Feature oder Fix auch den docs-ordner und
   natürlich auch die docs ebenfalls zu aktualisieren. Sonst läuft und das alles aus einandern."; `TestR_UI_050` holds the page).
   Documentation says what is, not what was: a closed finding or gap does not stay on a page, and git keeps the past (the owner,
   2026-12-29: "Dokumentation vergangener Zustände erfolgt über Git, nicht die Doku.").
7. **No shortcuts to green.** Never skip, disable or weaken a test or a check, never `--no-verify`. A red CI job may be re-run up
   to three times (`gh run rerun <run-id> --failed`, the owner, 2026-11-09); the red runs of a job that turned green are a
   finding in [open.md](open.md). A job still red after the third re-run is fixed at its cause. Local runs are not repeated until
   they pass. The only exception is the owner's: the compatibility checks are off until the first stable release
   ([Q-ARCH-340](../spec/architecture.md#q-arch-340--no-backward-compatibility-until-the-first-stable-release)).
8. **No force push, no history rewrite, no amend on `main`.** A plan entry is always a new commit; check `git status -sb`
   after every commit (two amends of a pushed commit, 2026-12-01).
9. **No backward compatibility until the first stable release** ([CLAUDE.md](../../CLAUDE.md)). An applied migration is never
   edited: a schema change is a new migration, numbered at the landing in landing order, gapless
   (`TestR_ARCH_026_AMigrationOnMainIsNeverEdited`, [database.md](../developer/database.md)).
10. **Features first, at most four builders, findings only when they block** (the owner, 2026-11-08).
    - Each builder owns a whole feature end to end. More than four overload the host and turn tests into false failures.
      Planners and researches do not count (the owner, 2026-11-22: "Ja, Planen under Recherchen zählen nicht gegen die 4"); a
      long integration run of the development agent counts as one, and so does the lander's gate while it runs (the owner, 2026-12-19:
      "Wenn das Gate Last erzeugt, zählt es als builder."). Every format gets a planner of its own, beside the builders (the
      owner, 2026-12-17: "Die Planer für die Formate können ja frei neben den buildern laufen, sie benötigen ja nicht besonders viel
      CPU. Jedes Format sollte natürlich einen eigenen Planer bekommen.").
    - **Four slots mean four agents building** (the owner, 2026-12-03: "Wieso arbeiten nur 2 Agents? Haben wir ansonsten nichts
      mehr offen?"): an agent that has reported, waits for its landing or only for its gate frees its slot, which is refilled at
      once from the decided queue. A blocker found while four run takes the place of one, never a fifth.
    - No review subagents (code reviewer, security auditor, penetration tester, architecture reviewer, re-check round). The one
      exception is the owner's order of 2026-12-01 to check fixes published by comparable products against Quader.
    - A finding is fixed at once only when it blocks: `main`'s CI is red or data can be lost. No installation is in use, so no
      security gap counts as live: it is fixed where it belongs, calmly (the owner, 2026-11-12). A gap in a feature's own new
      behaviour is closed before that feature lands. Every other finding gets a line in [open.md](open.md).
    - What a builder reports as seen and not changed is reworked at once (the owner, 2026-11-21: "Vom Builder gemeldet, nicht
      geändert: direkt nacharbeiten. Das ist alles wichtig und muss umgesetzt werden").
    - No `-count=N` loops, no repeated `-race` runs as a gate or a proof. Never wait: push, watch CI in the background, keep
      building.
11. **A UI change is rendered and looked at before it lands** (the owner, 2026-11-12). The builder renders every screen it
    changed (`make ui-renders`: light and dark, wide and narrow, short and long names, several rows and an empty state), opens the
    pictures and judges them against the [checklist](../developer/ui-style-guide.md#checklist); its report names what it found
    and the paths. A test that checks a value is not a look at the screen. Renders are never committed. The development agent
    looks at every render itself and names a defect before the owner has to (the owner, 2026-11-18: "Can you not see something
    like this yourself?"). A picture shown to the owner is compared with the product's source first.

## 3 · How the work runs

### Builders and briefs

- **Build work goes to subagents** (the owner, 2026-12-02: "Das was du da gerade machst, ist eigentlich Subagent arbeit"): once
  a change is understood, a builder takes its code, tests, renders and gates. The coordinating thread keeps the diagnosis, the
  answer to the owner, the preview and the landing; a one-line fix may stay inline.
- **Every subagent runs on the model and effort the owner named**: planners at effort xhigh, builders at high (the owner,
  2026-11-25). A builder whose package is mainly tests (the kit move, removing or moving tests, a new kit check) runs at xhigh
  (the owner, 2026-12-09: "Insbesonder für gute und umfangreiche Tests sollten wir teilweise auf xhigh gehen. Also nur
  ausgewählte Subagents, die sich vorrangig um testing kümmern sollen gerne mal mit xhigh starten"); a feature's builder stays at
  high. A subagent started on another model by mistake is stopped and restarted, unless nearly done.
- **Open items are started, not listed** (the owner, 2026-12-07: "R-CI-023 und R-CI-024: DANN PRÜFE !!!! WARAUF WARTEST DU
  DENN???"): what the development agent can do itself goes to a builder as soon as a slot is free. Only a real decision or act of
  the owner is listed as waiting on him, and every claimed owner-blocker is checked first (Docker Hub creates a repository on the
  first push).
- **The brief.** Every builder brief carries the rule block of [builder-brief.md](builder-brief.md) (no `!` or BREAKING text, stop
  only your own processes by PID, the builder's gate list, the report format) and these lessons:
  - a builder type with a shell; no agents of its own; scratch files under a directory of its own, never in the worktree it
    commits from (check `git log main..HEAD --stat`);
  - the worktree starts with `git merge --ff-only <sha named in the brief>`; identifier blocks (R-, Q-, H- numbers) are reserved
    per builder in the brief;
  - integration tests run with `test/integration/run.sh <packages>` from the worktree (it takes a free instance of the main
    checkout's stack); never `make integration-up`/`-down` or `up.sh` from a worktree, never a worktree's own `down.sh`, never UI
    instance 1 (the owner's);
  - a builder runs no `npx` of its own; the repository's own targets (`make ui-renders`) are allowed with `UI_NO_INSTALL=1`,
    which lets the packages be cloned from another checkout and forbids the install;
  - a kind cluster gets a name, an image tag and a kubeconfig of its own;
  - a change of what a task, job, statement or registry walks or lists, of a stored document, an API answer, a route, a label or
    a sentence of a screen greps `test/integration` and all of `web/e2e` for the old value and runs the whole integration area of
    that resource, without `-run`; a brief that adds a table names the area `conventions`;
  - a management operation is tested on the role `api`, not only `web`;
  - a reader of a third party's format is proven with a fixture the real tool made;
  - a test with a clock of its own, or one that asks again after an answer was cut, does not depend on the order of its
    goroutines: it waits for what it needs instead of assuming it; the builder runs it with few CPUs, with many and with the
    race detector, and the report says under which it ran;
  - a new method of the format contract joins the developer page's lists; the copy of the chart's values file equals the chart's;
  - every edit under `web/` ends with `make web-i18n` and `make web-i18n-check`; after stacking web packages, regenerate once on
    the top.

### The lander's gate

Before every push to `main`, also of a fix, on the merged tree (what a builder ran on its own base does not stand for it):

| Gate | When |
|---|---|
| build, `go vet ./...`, `make lint`, `make cyclo`, `make generate-check`, `make versions-check` | always |
| `go run ./internal/tools/coverage -check` and `-links` | always |
| `make test` (race and coverage of every package, as CI) | always, once, at the landing |
| `make web-test`, `make web-i18n-check`, `make ui-layout-test` | a change under `web/` |
| `test/integration/run.sh` for every touched area, with `conventions` and `postgres` | a change the areas reach; a migration also runs `upstream` |
| `make ui-renders` of the touched screens only, English and German, chosen by the touched components; `make docs-shots` for the touched shots | a UI change |
| `make image` | a change of the Containerfile, `.dockerignore` or an embedded bundle |
| the white-label scan | always |

A rework (a label, a text) runs only its files' gates (the owner, 2026-12-03: "…lässt du aber nicht wieder die komplette
test-suite laufen, richtig? Das wäre ja ein overkill"; 2026-12-07: "Wozu die ganzen UI-Renders? Wir haben doch nicht das komplette
Programm überarbeitet oder?"). CI's layout legs check every screen after the push and do not hold the release. A specification is
landed like code (its blocks are inputs of tests). Nothing is landed into the main checkout while a UI-profile build runs from it.

### Landing pattern

- A builder returns one or more commits on the current `main`; the lander rebases or cherry-picks them, fixes a semantic
  conflict inside the commit that caused it, runs the gate and pushes. Landings that are ready together are pushed together.
- Conflict resolvers are chained with `&&`; `messages.de.xlf` is never merged with `--union` (the merge keeps the target of
  every unit the picked commit did not change); ADR records of [decisions.md](../decisions.md) are hand-written, only its index is
  generated.
- A docs shot (`docs/manual/shots/`) that the picked commit and `main` both changed is rendered again on the merged tree
  (`make docs-shots`), never taken from one side: `91e5d4264` kept an older `search-open` over `fa936e8d0`'s and turned `main`
  red (2026-12-08).
- A worktree no longer needed is removed without asking, with its local branch when every commit is on `main` (the owner,
  2026-11-20: "Alte Worktrees die nicht mehr gebraucht werden können abgeräumt werden. Immer. Automatisch."; 2026-12-02: "Bitte
  auch die lokalen Branches entfernen wenn nicht mehr benötigt"). A dirty worktree, one locked by a running session, and a branch
  with commits not on `main` stay and are named. Branches on `origin` are deleted only on his word.
- **The sweep is the landing's last step, not a morning's chore** (the owner, 2026-12-17, after the night of 2026-12-16 had left 75
  builders' worktrees for his word: "Das aufräumen alter Worktrees gehört bei jeder Aufgabe mit dazu. Wieso müssen wir das jetzt am
  Morgen erst noch nachholen. Das kostet uns wertvolle Zeit, die in der Nacht zur Verfügung stand."). Once a chain's run has passed
  its gating jobs, `hack/lander/sweep.sh <worktree>...` removes each of its builders' worktrees with its UI instance and data, its
  kind cluster, its `dev-<worktree>` images and its local branch, and what earlier removals left behind; `--landed` takes every
  worktree whose branch has landed whole. Every check-in of the night runs `hack/lander/sweep.sh --landed`, and a report names each
  worktree it kept and why, never a cleanup left for his word.

## 4 · Push, CI, release

- **Commit messages are release notes** (the owner, 2026-11-08): the subject is a plain-language sentence telling a user what is
  new or fixed; the body explains it in two or three sentences and names the IDs on its last line. `feat:` adds, `fix:` repairs,
  `docs:`/`chore:` the rest.
- **Docs-only commits end with `[skip ci]`** (2026-11-17) and start no run. In a push with code they stand below the code
  commits. A `[skip ci]` commit pushed between a code push and its Semantic Release costs that release, so after a code push
  nothing is pushed until its Semantic Release job has ended.
- **A mended test goes out at once** (the owner, 2026-12-29: "Option A";
  [decisions.md](decisions.md#2026-12-29--a-mended-test-is-pushed-at-once-when-only-a-test-is-red-on-main)): when only a test is
  red on `main`, its mend is a push of its own and does not wait for the next chain. All four have to hold: the change touches
  test code only; the cause is shown, not assumed; its own checks are green locally; and the release run of the push before has
  ended.
- **Watch CI per job** (2026-11-07): poll `gh api repos/guided-traffic/quader/actions/runs/<id>/jobs` every 60 s in the
  background and act on the first red job; read a running job's log through `gh api …/jobs/<id>/logs`. A watcher's filter is run
  once by hand against the live run and armed only on exit 0 (jq joins with `,`; two silent monitors, 2026-11-30).
- **What gates a release:** only the minimal jobs of `Test and Release` ([releasing.md](../developer/releasing.md#until-the-first-stable-release)).
  A red `integration`, `e2e` or layout leg holds nothing back and is still worked on until its cause is fixed. The long legs run in
  `HA and Performance (nightly)`; a red one is a finding. Nothing waits for a nightly, and what it shows red is fixed (the owner,
  2026-12-12: "Wir warten nie auf den nightly. Wir fixen nur die Fehler die er offenbart."; 2026-12-16: "Auf einen roten nigtly
  wird reagiert, wir fixen ihn, aber wir haben keine Zeit auf einen Mega Ci Lauf zu warten der 6 Stunden braucht."). A fix of a red
  leg is shown by a dispatch of that leg alone (`gh workflow run performance.yml -f sets=<leg>,…`), started once the fix is released,
  not by the next nightly; no decision and no package is planned "after the next nightly". Nor does a landing wait for a whole
  non-gating leg run locally: the gate renders the screens a change touches, and the layout legs after the push show the rest (a
  full local render set held a push for an hour on 2026-12-12).
- **Pipeline windows** (the owner, 2026-11-18: "You may push, but the result is of no interest in that time."): pipeline results are
  attended between 17:00 and 20:00 and between 22:00 and 08:00 local time. In the rest of the day the development agent runs the
  local gates, pushes what has landed without waiting, and keeps the UI development profile up with the newest state for him to
  look at.
- **After a release:** check `gh release view`, the image on Docker Hub and the chart; then read the owner's installation (next
  section). Releases and the evidence record are the pipeline's; the release number goes into no plan (the owner, 2026-11-02).
- **Pipelines follow the owner's standard** of `guided-traffic/valkey-operator` and `guided-traffic/cogpit`: Test and Release with
  Semantic Release, Release Docker & Helm, Renovate (the owner, 2026-10-29: "nightly? ci? preview? kenn ich alles nicht. Wir machen
  das so: valkey-operator oder cogpit."). No invented workflow kinds.
- **Less dependence on GitHub** (the owner, 2026-11-29: "Ich will mittelfristig meine Abhängigkeit von GitHub abbauen. Muss als
  Container bereitgestellt werden."): nothing new depends on GitHub beyond the Actions that release; a site or service Quader
  publishes ships as an image and a chart, never as GitHub Pages. The Helm chart repository stays on GitHub Pages (the owner,
  2026-12-10, asked where the three charts should live: "GitHub Pages bleibt"; [Q-HA-11](../spec/ha-and-helm.md#q-ha-11--publishing-location-of-images-and-chart)).
- **The runners' image** (`container-images`) takes no commit without the owner's word, with one standing exception: when GitHub's
  hosted `ubuntu-24.04` image moves to a newer zstd, the development agent builds it into the runners' image, releases it and moves
  the runners' tag after a nightly has ended (the owner, 2026-12-05: "zstd update selbstständig nachziehen").

## 5 · Decisions and the owner's answers

- **Open questions are decided by the [decision pipeline](decision-pipeline.md)** and reported to him (the owner, 2026-12-29:
  "Alles was noch offen entschieden werden muss, muss automatisch im Sinne des Produktes entschiedenen werden."). When he says
  "Entscheidungspipeline", that page is meant: its stages, the yardstick and what follows a verdict. He changes an answer when
  something strikes him (2026-11-22: "Dokumentiere einfach alle Fragen und die von dir gewählte Antwort als deine Antwort.
  Ändern tun wir es erst wenn mir etwas negativ auffällt."). The answer is the best option for the product, not what is already
  built (the same evening: "Du hast bei allen deinen Fragen deinen Favoriten gewählt richtig? Also nicht 'was schon gebaut
  wurde' sondern was du als beste option gewählt hättest wollen wir umsetzen."). It is recorded as a decision block in the
  owning spec page (status "Decided by the development agent", options table, choice, rationale, "it stands until the owner
  objects") with its row in [decisions.md](../decisions.md).
- **What he hears** (2026-11-22: "Ohh man, also diese zwei Sachen hätte ich sehr gerne gewusst, nicht die 24 anderen völlig
  irrelevanten."): an answer that changes what he chose or what is built, a correction of something he was told, what needs an act
  of his, and a deferral at the time it is taken. A question whose answer follows from the product's purpose or a rule he gave is
  never put to him (2026-12-02: "A, und wehe ich bekomme so ein KACK Frage nochmal die meine Zeit verschwendet").
- **What only he can do or reverse still goes to him**, one at a time (his review of 2026-11-06): the options researched against
  `main`, weighed, the recommendation marked with its reason; what depends on it is not built before the answer. "Bitte
  auslesen" means that his answers are read back from the interactive page he gave them in (2026-11-19).
- **His rule is built exactly as written** (the owner, 2026-11-29: "newUsersExternal ist eine absolute Schwachsinnsoption … Es
  wird genau so gebaut wie ich es damals geschrieben habe."): no setting, default or override he did not ask for. When a decision
  changes what an existing setting does, the setting stays and its default changes (2026-12-03: "Es gibt schon eine Option und du
  baust sie anstatt den default richtig zu setzen."). A choice he made stands until he reverses it in so many words.
- **What he says to remove is removed completely, and only that** (the owner, 2026-12-18, at three Helm registries left as
  **No longer offered**: "wenn ich sage, diese sollen gelöscht werden, meine ich nicht 'bau es so dass man es sieht was mal
  funktionierte, aber nun nicht mehr funktioniert'. Ich meine damit DU SOLLST RESTLOS AUSBAUEN / LÖSCHEN!!!"; and when the whole
  mechanism was about to go: "NUR DIE HELM REPOS"): what he names leaves code, data on every installation, spec, manual and tests,
  with no tombstone, placeholder or "no longer" state of its own. The mechanisms around it stay, even when they then serve nothing
  today.
- **A decision at one format holds for every format** (the owner, 2026-11-19: "Alles was wir hier für OCI besprechen gilt auch
  für alle anderen Registries die bereits gebaut sind und für zukünftige Registries."): it is specified for the format contract
  and built for every format; a protocol that cannot do it is an open question of its own.
- **Parked is not decided** (the owner, 2026-11-02: "das hier ist aber keine Bestätigung, dass das Feature auch umgesetzt werden
  soll."): an idea parked in [FULL.md](FULL.md) is a topic to discuss, at ⚪, never planned or built before he has discussed it.
- **Check a claimed benefit against his constraints** (the owner, 2026-11-04: "Welchen Sinn macht diese Rolle? Hört sich künstlich
  an"): before proposing a new role, service or seam, write each gain as "holds because <code or constraint>", drop the ones that
  fail, count the certain costs, prefer an existing mechanism.
- **Where his answers are recorded, from now on:** his words go verbatim, with the date, into the decision block of the spec page
  they decide ("Decided by the owner on <date>: "<his words>""), with the row in [decisions.md](../decisions.md). A word that
  decides plan or process and has no spec page goes into [decisions.md of this plan](decisions.md) and, where it is a rule, into this
  file. A preview's approval ("freigeben") needs no record beyond the landing's commit.
- **UI previews**: a UI change is shown to him as a private preview page before it lands and lands on his "freigeben"; criticism
  means rework and a new preview. At night a change whose option he already chose lands after the agent's own look, and its
  preview is shown in the morning. **The security fixes are the exception** (the owner, 2026-12-24: "Alles freigegeben, jetzt
  und in Zukunft für das Security Audit. Bitte alle was du unterwegs findest bearbeiten aber auch präsentieren."): a UI change
  of a package of [their plan](plans/security-fixes-plan.md) lands after the agent has rendered it and looked at it, and what is
  found on the way is worked on and shown to him. **Until 2027-01-04 this holds for every view** (the owner, 2026-12-27: "Alle
  UI-Ansichten freigeben bis 4.1. Bitte selbstständig arbeiten.",
  [decisions.md](decisions.md#2026-12-27--every-view-is-released-until-2027-01-04)).

## 6 · The owner's installation and repositories

- **The newest release runs on his cluster, and that is the development agent's task** (the owner, 2026-11-21: "Es ist deine
  Aufgabe nach jedem Release dafür zu sorgen, dass die neuste Version auf meinem cluster landet."). His installation follows every
  release through the chart version `*` of his deployment repository. After `Release Docker & Helm` the development agent reads it
  (chart version, Deployments ready on the new image, certificates, an answer through the ingress) and says which version runs. A
  chart change his values do not satisfy is rendered against his values before the landing and committed and pushed in the
  installation's directory `apps/quader` of his deployment repository ("Ja, du darfst in apps/quader commiten."); the rest of that
  repository needs his word per commit. The cluster changes through that repository only; the kubeconfig is for reading. A reset
  of the installation's content where an upgrade needs one is not tragic at this stage and is named to him first.
- **Until the first stable release the development agent may delete his installation's old data** (the owner, 2026-12-09, of the
  old database and objects: "ist aktuell für dich jederzeit zur Löschung freigegeben. Diese Freigabe erlöscht, mit erscheinen der
  v1.0.0"; of leftover Secrets: "bitte übernimm du das selbstständig. Quader ist aktuell nicht in Benutzung durch mich. Der
  Kubernetes-Aufbau ist für Tests und Validierung da, aktuell noch keine Nutzung."): unused databases, objects and leftovers of
  the installation are removed without asking, through `apps/quader` of his deployment repository like every other change.
- **Secrets**: never obtain, issue or print a secret value; read only the key names of a Secret manifest (a token was printed on
  2026-12-01). A Secret he fills is a placeholder `s-<name>.unenc.yml` with its `sops` command.
- **The owner's toolstack first** (2026-10-29: "if we build software for me, then first with my toolstack"): the
  `guided-traffic` operators (internal secrets, Valkey, Dex, S3 provisioning), CloudNativePG, HAProxy Ingress. A deviation names its
  gap.
- **`deploy/compose` is kept current** (the owner, 2026-12-04: "Bitte nach deploy/compose pflegen"): one process per service, the
  smallest footprint, no HA, ClamAV switchable off.
- **The README is a billboard** (the owner, 2026-11-30: "Ich möchte, dass die Readme.md zu einer Art Werbetafel wird. … Alle
  Inhalte daraus, wandern irgendwo in die docs oder sind dort schon zufinden und werden gelöscht."): banner, features, the
  compatibility table of every current and planned format, the Helm install, the Bastion's summary. For Quader this replaces the
  general README layout.
- **ClamAV issue 725** (the owner, 2026-11-25: "Merk dir das als offenen Punkt, den wir immer mal wieder abklopfen sollten um den
  Fortschritt zu überprüfen"): the false alarm on Go programs he reported at `Cisco-Talos/clamav` is read at the start of every
  run and whenever `CLAMAV_IMAGE` moves, and he is told in one line what changed. A maintainer's question gets a draft he posts
  himself. With a release that repairs it: raise the pin, the fixture must scan clean, rescan the digests it held, drop the note on
  Go programs from the release dialog and the security page.

## 7 · Pace, nights and plan upkeep

- **Night mode** (the owner, 2026-11-18: "Triff die für unser Projekt optimalen Entscheidungen selbstständig."; 2026-12-05: "Ich
  erwarte dass morgen wirklich alles gelandet ist und du nicht morgen früh noch schnell ne Doku aktualisieren willst."): at night
  the agent decides alone for the product, and by morning everything is landed (code, docs, plan). What only he can close is named.
  A timer checks every 30 minutes that the work goes on, by looking itself, not through a watcher (2026-11-19: "Ich möchte auf
  keinen Fall morgen aufwachen und du hast vergessen nach dem subagent weiter zu machen."); it ends when nothing is open.
  Its prompt: "Night-mode check (rules.md §7): look yourself whether the work goes on. List the running builders/planners and
  background watchers of this session; for every agent that has reported, land or refill its slot from the decided queue (open.md
  §1); check CI of the last push per job; keep docs/projektplan current. If nothing is open any more, delete this cron job."
- **The plan is current at every step** (the owner, 2026-12-09: "Bitte halte stehts die Dateien unter docs/projektplan auf dem
  aktuellen Stand. Insbesondere nach dem abarbeiten einer Aufgabe sind die Referenzen auf diese Aufgabe auch im Projektplan und ggf.
  der Doku nachzuziehen"): the landing that finishes a task carries, in the same push, every reference to it brought up to date: its
  item in [open.md](open.md) deleted, its step, section or package row in [plans/](plans/README.md) deleted, the state lines and
  [plans/README.md](plans/README.md) current, links to closed `H-` anchors gone, and the documentation that names it corrected.
  Before the push, a grep of `docs/` for the task's identifiers (package, step, `H-`, `Q-`) finds no stale mention. A builder's
  start and end move the state lines the same day. After every push the main checkout is fast-forwarded, so the owner reads the
  current plan there.
- **New formats start when the format gate is met, not on a date** (the owner, 2026-12-06: "Wir wollen am Donnerstag anfangen die
  fehlenden Registries zu implementieren und dazu wollen wir jetzt alle globalen Features fertig stellen."; 2026-12-08: "Wir
  verschieben die neuen Formate definitiv wenn die vorgelagerten Arbeite nicht korrekt aufgearbeitet sind."): the format
  readiness plan's steps were worked off in their order and its gate held on 2026-12-10, checked item by item (the plan is in git
  history). The next formats of [FULL.md](FULL.md) are planned and built in its order, each a phase of its own (its spec page
  written from [its catalog page](../features/formats/README.md), FULL.md 🟡 at start and 🟢 with evidence).
- **The plan is kept current, always** (the owner, 2026-11-20: "halte bitte immer die docs/projektplan/promt.md auf Stand", that
  file's open work now in [open.md](open.md); [promt.md](promt.md) is again the start of a session, references only): every
  decision of his, every landing, every start and end of a builder's work and every finding goes into [open.md](open.md) in the
  same step, and what no longer holds is taken out in that step; closed items are deleted, not collected ("Abgeschlossenes kann
  gelöscht werden", 2026-12-08). Anything untested or to refactor that is not mended in its package is one line there too;
  listing starts nothing.
- **What becomes a row of the queue** (the owner, 2026-12-29: "Option 2: Kleines wird im Paket mitgefixt. Ein Paket lässt nichts
  liegen. Ein nur gelesener Fund braucht erst einen roten Test.",
  [decisions.md](decisions.md#2026-12-29--what-becomes-a-row-of-the-queue)): a small find in a package's own files (words, a
  test, documentation, hardening) is mended before the package lands and is no row. A package leaves nothing behind: what its
  frame names is built, or the frame is cut smaller before the build. A find that rests on reading alone becomes a row only
  after a failing test or a run shows it. A bug or a security find that is shown stays a row, whatever its weight.
- **Small packages are built together** (the owner, 2026-12-29): no builder's slot, gate and pipeline for one small package
  alone. A bundle is 10 to 14 hours of building by the packages' sizes, 16 at most, and has at most six members of one
  subsystem, built one after another in one worktree, each a commit of its own; the slow gates run once, on the last commit. At
  most one member brings a migration and two change a screen. What must not be built side by side stands in one bundle in its
  order; what must not land together does not. A member that does not hold is left out.
- **The repair of a red CI run is a subagent's work** (the owner, 2026-12-30): it reads the logs, finds the cause and mends it.
  The development agent coordinates.
- **Nothing binding lives outside git** (the owner, 2026-12-08, before a week away from his office: "Leider haben wir einen Haufen
  lokale Memory-Files die du dir angelegt hast, einen .dev-Ordner der nicht eingecheckt wird und docs/projektplan ist auch nicht
  aufgeräumt. Du musst mir helfen, dass Repo so zu gestalten, dass ich über mein MacBook die Entwicklung fortsetzen kann."): a rule,
  a plan an open item depends on, or a script a gate runs is committed (rules here, plans as spec or plan pages, scripts under
  `hack/`). `.dev/` holds only what may be lost: logs, scratch, stack state.
- **Report to the owner** in German, short: what was built, how it was verified (runs, tests), the decisions taken (IDs), what
  is open, what needs him. Asked where things stand, the answer begins with the number of packages of the
  run that are still open (2026-12-29); [open.md](open.md#1--next-in-this-order) begins with it too.
