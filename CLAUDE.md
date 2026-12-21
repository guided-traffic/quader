# Quader — working rules for agents

Start at [docs/projektplan/README.md](docs/projektplan/README.md): the working rules are in
[rules.md](docs/projektplan/rules.md), what is open and the next items in [open.md](docs/projektplan/open.md). This file holds
the stage and product rules below; rules.md does not repeat them.

## Stage: pre-alpha, no backward compatibility

Quader is pre-alpha. It has no users and no running installations (owner, 2026-11-06).

Until the first stable release there is **no backward compatibility**, by the owner's rule:

- Change an API, a URL, a configuration key, the database schema or a stored format the way that is technically best.
  Breaking changes are expected; nobody's client, script or installation has to keep working.
- Do not add what only an older version or an existing client would need: no deprecations, aliases, fallbacks, shims,
  version switches, two-step rollouts, data migration paths or "keep the old field for now".
- Do not argue for a design with "clients do not notice" or "existing installations keep working". Those are not costs
  before the first stable release.
- A breaking change still updates the spec, the documentation and the tests in the same change.

The rule ends with the first stable release; from then on reliability and compatibility come first.

## Stage: CI and releases until the first stable release

By the owner's decisions of 2026-11-10 ([releasing.md](docs/developer/releasing.md#until-the-first-stable-release)):

- Only a minimal set of jobs gates Semantic Release (Q-ARCH-457). `integration`, `s3-conformance`, the `e2e` legs a change
  starts and the two coverage jobs that need them run on a push and hold nothing back.
- Do not hold a release for one of those. A red pipeline is still yours to work on: find the cause and fix it, also after the release is out (owner, 2026-11-10). Run the tests that matter for a change locally.
- Tests run before a release. Nothing runs against published artifacts (Q-HA-281): a failure there would come too late.
- Job and step names say what they do: no requirement codes such as `(E0.1)`, no tool versions, no "on kind". An e2e job is `e2e (<set>)`.
- An e2e set is cut by what it tests, not by feature: what a format does belongs to that format's set.
- A format's e2e leg runs on a push or a pull request only when that format's own code changed. A change of shared code runs
  the tiers below and the leg of one reference client (npm); a change under `web/` alone starts no format's leg; every
  format's client runs in the nightly (owner, 2026-11-20, after the measurement
  of [test-cost.md](docs/developer/test-cost.md): a push that started every format's leg would cost about 939 runner minutes
  with 25 formats). What only another format's client shows of a change of shared code is found in the nightly.

The full gate returns with the first stable release.

## Tests stay runnable

By the owner's decision of 2026-11-20: "Unsere Tests dauern im Moment schon sehr sehr lange. Und es kommen noch bestimmt 20
weitere Registry Arten dazu. Du musst die Tests so strukturieren, dass es auch ausführbar bleibt. Es kann nicht einfach alles
immer fetter werden und mehr und mehr Daten schieben. Wir schaffen das einfach von unserer Infrastruktur irgendwann nicht mehr."

- **Once, at the cheapest tier.** A behaviour is tested once, at the cheapest tier that can show it: a unit test, the format
  contract's kit, an integration test in process against the stack, and only then a client on the kind cluster. What is the same
  for every format is tested without a format's client.
- **A format adds a constant.** A new format adds a small, constant amount of test time and nothing to another format's leg: one
  small case per thing its client does differently, in its own set. No end-to-end set or matrix whose cost grows with the number
  of formats, and no leg that loads the client images of every format.
- **No more data than the assertion needs.** Payloads are bytes to kilobytes unless size is what is tested. "Many" (layers,
  versions, packages) means many tiny ones, and only where the count is the point.
- **A measurement is not a test.** A measurement is run once and its numbers are written down; it becomes a test only if it runs
  in seconds and asserts something that can regress.
- **Say what it costs.** A change that adds tests says the tier, the run time and the data of each, and the seconds every CI leg
  gains. Before a new set or leg is proposed: what does it cost with 25 formats?

## Product: simple by default, details on demand

By the owner's decisions of 2026-11-12 (T-21, [R-UI-067](docs/spec/api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)). Quader is for people who
want to keep and fetch their artifacts, not for people who want to configure a repository manager. "Keep it simple, for every
repository type, but allow detailed settings."

- **The plain path first.** The standard flow of every repository, for every format and every class, gives a plain user a simple way
  to manage their artifacts: only what that repository needs to work. Access is the members and the visibility level (private,
  internal, public); nothing else about access belongs in the standard flow.
- **Details on demand.** A setting that makes sense but that only an expert needs (include and exclude patterns, disabling,
  hiding existence, administrator notes, mirror and protocol tuning) stays, in a detail view or behind an advanced-settings
  disclosure. It is never a step of the creation flow or part of the main form.
- **Remote repositories:** the connection can be tested before the repository is saved, where the upstream is entered.
  The well-known public upstreams of the format are offered as one-click choices; for OCI (Docker) these are Docker Hub, Quay,
  GitHub (ghcr.io) and GitLab.
- **A remote's restrictions end where the data is stored** (owner, 2026-12-10: "Einschränkungen die Remotes auferlegen Hebeln wir
  konsequent aus, sobald die Daten bei uns liegen gelten unsere Freigaben."): what an upstream allows decides only what the remote may
  fetch with the account it is configured with; once an artifact is stored in Quader, Quader's members, visibility and permissions
  alone decide who reads it, a gated model the account accepted included
  ([Q-HF-15](docs/spec/formats/huggingface.md#q-hf-15--a-gated-model-is-read-with-the-remotes-one-hub-account)).
- **A default is a value in the field**, editable, not a hint beside an empty field.
- **A field is as wide as its expected input.** A number of seconds needs no room for billions.
- **A title names the thing:** "New Ansible repository", "New OCI repository", "New NuGet repository", not "New repository".
- **A search never leads into the admin area** (owner, 2026-11-12): a search from the main area ends in the main area. Only a live
  suggestion that is marked as a page of the admin area, and shown only to an instance administrator, may lead there.
- **No view needs a reload** (owner, 2026-11-24: "… von mir zu keinem Zeitpunkt erwartet wird dass ich F5 drücke um eine Ansicht zu
  aktualisieren"): a view that shows what the server changes without the viewer's act reads it again by itself, in place, while it is
  seen, fast while something on it runs ([R-UI-213](docs/spec/api-and-ui.md#r-ui-213--no-view-needs-a-reload), `live()` of
  `web/src/app/core/live-refresh.ts`).
- **One scrollbar per page** (owner, 2026-11-25: "Optimal wäre wenn es wirklich nur eine Scrollbar pro Seite gibt, die äußerste. Alles
  andere ist zu vermeiden."): the page scrolls, nothing in it scrolls up and down by itself; a list of any length grows the page, a list
  opened in a row is bounded and links to the whole; never two scrollbars nested, never one for a list that fills the screen
  ([R-UI-215](docs/spec/api-and-ui.md#r-ui-215--one-scrollbar-per-page), the render check `inner-scroll`).
- **Every load shows the spinner** (owner, 2026-11-25: "Ich hätte gerne dass das Laden immer von einem Spinner begleitet wird. Den Spinner
  will ich mir aber aussuchen", and of the four shown: "Quader spinner sieht gut aus, aber bitte 3 reihen Steine und damit viereckig."): a
  load, a list's new question and an act that waits for the server show the mark's three rows of stones with the sentence of what loads,
  never a spinner of their own and never the answer of the question before ([R-UI-217](docs/spec/api-and-ui.md#r-ui-217--every-load-shows-the-spinner-the-owner-picked),
  `<quader-loading>`, `[quaderBusy]` of `web/src/app/shared/ui/`).
- **A hash is a detail** (owner, 2026-12-11: "Hashes sind nie das "einfache", keine Mensch ließt einen Hash und denkt, achso das ist
  diese Version. … Hashes sind ab sofort immer Detail. Natürlich wollen wir hashes anbieten wo immer sie gebraucht werden. … Hashes auf
  technischer Ebene gerne und jede sinnvolle Art, aber im UI immer ein Detail des Artefakts."): in the UI a commit hash, a digest, a
  checksum or a fingerprint never names or labels anything (no column, title, heading, breadcrumb step or link text); a thing is named by
  what a person recognises (a version, a tag, a branch, a date) and the hash stands in its details, with a copy action. Protocols, APIs,
  setup snippets and URLs keep every hash they need, and a client gets the hash it asks for before a download wherever the protocol allows
  ([R-UI-283](docs/spec/api-and-ui.md#r-ui-283--a-hash-is-a-detail), the render check `hash-primary`).
- **A connection test shows its stages** (owner, 2026-12-17, after "The endpoint could not be reached." was all a failed test of the
  assistant's endpoint said: "Für eine Admin-Einstellung sind mir das zu wenig Informationen um das Problem richtig einzuschätzen. … Ich
  möchte das ein Verbindungstest in mehrere Abschnitte (wie auf dem Screenshot) unterteilt wird und seperat dargestellt wird.
  Natürlich angepasst an die jeweils zu testende Verbindung. Bei einem LLM-Endpunkt muss zum Beispiel als letzter Schritt immer ein
  echter API-Test gegen den Model Endpunkt ausgeführt werden, enthalt sein soll hier ein Toolaufruf zum Bestätigen dass das Model in
  der Lage ist Tools zu verwenden. … Das bei Verbindungstest, ein solcher View benutzt und bereitgetellt wird, soll Standard sein und
  bei jedem Verbindungstest den ein Admin wählen kann pflicht sein ohne dass ich es nochmal extra erwähne."): every connection test an administrator can start shows each stage
  of the connection on its own, in order, each with its result and what it learned (the address and the policy, DNS, TCP or the
  proxy, TLS with the certificate, then the protocol's own stages), a failed stage with its last request and answer and the stages
  after it marked as not reached. The stages fit the connection tested; a language model's test always ends with a real request to
  the model that offers a tool and passes only on a tool call. A new connection test gets this view from the start
  ([R-UI-288](docs/spec/api-and-ui.md#r-ui-288--a-connection-test-shows-its-stages), `<quader-connection-test>`).
- **A failed download from a remote says why** (owner, 2026-12-20, after a model's download read only "Fehler des Upstreams ·
  `upstream_failed`", attempt 4 of 5, though Quader had refused it on its own bound: "Ich finde auch den Fehler absolut nichts-sagend. Es
  muss möglich sein, am Fehler zu erkennen, was das Problem war. So hilft es nichts und am Ende brauch man wieder zugriff auf das
  Container-Log von Quader was man in einer produktiven Umgebung nicht jedem geben möchte … Mach es bitte möglich wichtige und
  hilfreiche technische details zu downloads von Remote-Servern in Browser zu erfahren."): a failure says in one plain sentence what
  went wrong, whose it was (the upstream, the connection, or Quader itself) and what helps; a refusal of Quader's is never called the
  upstream's, and a failure that every attempt must repeat is not retried. Its technical details stand one click away in the browser:
  the stages in order with the failed one's request and answer, the bytes, each attempt and why it is retried or not, the code and the
  trace ID, the upstream's own words to who acts on them. This holds wherever a download from a remote is shown
  ([R-UI-299](docs/spec/api-and-ui.md#r-ui-299--a-failed-download-from-a-remote-says-why-with-its-technical-details-on-demand)).
- **A bare number says what it is** (owner, 2026-12-21, of a running download's "12.5 GiB of 30.1 GiB · 22.5 MiB/s · 9 min 7 s": "Diese
  Werte brauchen Tooltips … Sonst weiß man nicht was sie bedeuten oder kann nur raten", and: "Das soll eine allgemeine Regel werden, wenn
  die Zahl aber an anderer Stelle auf der gleichen Seite schon hinreichend erklärt wurde, muss es nicht wiederholt werden."): every number
  the UI shows without a label (a size, a speed, a time, a count, a share) has a tooltip and an accessible name that say in a short
  sentence what it is, with its value ("Downloaded so far: 12.5 GiB of 30.1 GiB", "Running for 9 min 7 s"), on hover, on keyboard focus
  and by a tap; a number the same page already explains (its column's heading, a label beside it, a sentence of the same card) needs none,
  and the explanation is not repeated ([R-UI-300](docs/spec/api-and-ui.md#r-ui-300--a-bare-number-says-what-it-is), `[quaderTooltip]`,
  `<quader-transfer-figures>`).
- **Every UI change is rendered and looked at before it lands** (hard rule 11 of [rules.md](docs/projektplan/rules.md#2--hard-rules)): both schemes, wide and
  narrow, realistic data. The renders are never committed.

## Naming: a unit that runs a tool carries the tool's name

By the owner's decision of 2026-11-21: "Also immer so benennen, dass man sieht um welches Tool es sich handelt und das man später
evtl mal mehrere Tools nebeneinander laufen lassen kann."

- A kind of pod that exists to run one third-party tool, and everything named after it (Deployment, Service, certificate, Secret,
  the block of the chart's values), is named `<purpose>-scanner-<tool>`: `vuln-scanner-trivy`, `malware-scanner-clamav`. A second
  tool for the same purpose gets a name of its own beside it and replaces nothing.
- The same name stands wherever an operator, an auditor or a user reads the unit (owner, the same day, about names that had been
  left: "Das ist alles wichtig und muss umgesetzt werden"): the value of a metric's label, the log field `component`, a readiness
  check (`vulnScannerTrivy`, `malwareScannerClamav`), the actor of an audit event or a usage record, and the screens that list the
  unit's replicas.
- What is the same whichever tool does the work (the job, the queue, the gate, a verdict, a setting) is named by its purpose
  alone.
