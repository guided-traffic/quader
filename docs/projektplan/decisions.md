# Quader · The owner's decisions outside the spec

The owner's words that decide plan or process, or that have no decision block of their own in the [spec](../spec/README.md).
Every other answer of his stands, verbatim and dated, in the decision block of the spec page it decides, with its row in
[decisions.md](../decisions.md). How answers are recorded from now on: [rules.md](rules.md#5--decisions-and-the-owners-answers).
An entry whose result reaches the spec moves there and is deleted here. What the [decision pipeline](decision-pipeline.md) decides
without him stands in the decision blocks too; only what it decided not to build is listed here, under 2026-12-29.

## 2027-01-02 · The packages that were left are built after all; the plan starts nothing new

The owner in the morning: "Wir fangen jetzt keine neuen Pakete mehr an. Bitte die laufenden abschließen, alles dokumentieren".
At noon, when twelve were open: "12 Pakete offen jetzt doch direkt angehen, das klingt überschaubar". What comes after them
stands in [open.md](open.md#1--next-in-this-order).

## 2027-01-02 · A file the scanner calls encrypted by mistake is released by a person

The malware scanner can take a clean RAR archive for an encrypted one. The owner: "RAR-Fehlalarm: wir bleiben bei A, noch ein
ClamAV Pod ist mir zu teuer". A person releases such a file; there is no second scanner beside the first.

## 2027-01-02 · Old branches, Dependabot alerts, the contact address, an account of the Hub

The owner: "alte Branches auf GitHub löschen", "Dependabot-Warnungen einschalten", "huggingface token habe ich, wo
bereitstellen?", and of the contact address, which stands in no file here: "Du darfst die Mail … gerne benutzen für den Test."
The named branches are deleted, the alerts are on, the measurements may send the address, and the account was given for one live
probe of the Hub's answers.

## 2027-01-02 · The two reports to other projects are published

The owner published both himself: [resf/distro-tools#108](https://github.com/resf/distro-tools/issues/108) and
[google/osv.dev#6649](https://github.com/google/osv.dev/issues/6649). Nothing more is to be done for either here.

## 2027-01-01 · The status badges take the usual shape of a badge

Quader's badge in a README stood apart from the badges beside it. The owner saw rendered sheets of three looks and took the
usual shape in the darker colours: "Die dunkleren Töne, Form passt so". It replaces the look he had chosen on 2026-12-01
([Q-VULN-300](../spec/vulnerability-scanning.md#q-vuln-300--the-status-badges-picture-is-the-owners-design-b-drawn-from-the-products-own-drawings));
the crest and the glyphs stay in the web interface.

## 2026-12-31 · No performance tests until the fixes of the run have landed

The owner: "Wir lassen die Performance Test weg bis die Fixes gelandet sind. Wir müssen hier voran kommen und können nicht ständig
performance-tests machen. Es dauert zu lange."

The workflow "HA and Performance (nightly)" (`performance.yml`) is switched off since that day, and with it the long
high-availability sets, the upgrade, the Kubernetes versions and every format's client. The checks of a push are untouched. It is
switched on again and runs once in full as the first item of [open.md](open.md#1--next-in-this-order).

## 2026-12-31 · A refused first download stays as he decided on 2026-12-22

To hold the first byte of a large download back for up to a second, so that a refusal can still be told with its reason, is not
built. He had answered that question before: ["a", leave
it](#2026-12-22--a-streamed-download-refused-at-its-end-gives-its-first-client-no-reason). Later requests and the page of the
failed download name the reason.

## 2026-12-30 · The page of the Bastions says whose a state is, and replaced replicas are collapsed

The owner, of the admin page of the Bastions: "Auf der Seite der Bastionen fehlen mir Details dazu, ob die Deployments einen
geteilten Zustand haben (gemeinsamer Valkey) oder jede Instanz einen seperaten Zustand hält. Hat jede Bastion ihren eigenen
Zustand, müssen sicherheitsrelevante Kennzahlen zum Zustand seperat veröffentlicht werden. Teilen sie sich einen Zustand über
einen zentralen Valkey, soll der gemeinsame Zustand dargestellt werden."

And a little later: "Außerdem wünsche ich, dass alte Replikate die nach einem Upgrade ersetzt wurden, zugeklappt dargestellt
werden, damit man von der Liste vergangener Bastions nicht so erschlagen wird."

Both are built. The development agent reads the second sentence so: the replicas that run now are listed open, the replaced ones
stand under one collapsed line, bounded when it is opened, and the figures count the running ones. A silent replica that nothing
replaced stays in the open list, since it is what the page warns of.

## 2026-12-30 · The main installation watches its Bastions

The owner: "Quader soll heuristisch die angeschlossenen Bastionen überwachen, wenn ein Bastion sich nicht mehr an seine
eingestellten Settings hält, weil er zum Beispiel gehakt wurde und jetzt über ihn Angriffe laufen, muss das von Quader bemerkt
werden. Wenn eine Bastion API Calls gegen Quader nutzt, die nicht dem vorgesehenen Verhalten eines Bastion entsprechen, muss das
bemerkt werden, das muss zu Audit Events und zu Alarmen führen."

What is built: the main installation judges by what it sees itself, not by what a Bastion reports of itself. Certain signs, likely
signs and signs that come through a Bastion from its callers each write an audit event and raise an alarm. No sign disables a
Bastion by itself: the call is refused, and a person decides on the Bastion's card. The limits a Bastion was handed are watched and
not enforced.

## 2026-12-29 · What the decision pipeline decided not to build

Questions that were decided without him and change nothing, so that they are not opened again. He can reverse any of them.

- **Remotes.** No local name is sent to a new upstream address before somebody has confirmed it
  ([Q-REPO-8380](../spec/repositories-and-proxy.md#q-repo-8380--another-upstream-address-of-a-remote-member-asks-first-and-the-new-upstream-is-not-asked-before-the-address-is-stored)).
  A take-over of a large file that begins again stays as it is until its share of the traffic is measured
  ([H-4742](../spec/repositories-and-proxy.md#h-4742--a-take-over-of-a-large-file-that-is-not-staged-fetches-it-from-its-first-byte-again)).
  A download that begins between a fetch's last byte and its commit fetches the file itself. A stored secret is bound to its
  repository and field, not to its destination.
- **Go.** A remote does not keep the checksum database's proofs: a build whose `go.sum` is complete asks nothing.
- **Names.** A name somebody confirmed is asked about again at each enabling; the lasting form of "this name is ours" is the
  claim. A name that was local before the upstream listed it stays local
  ([H-10](../spec/repositories-and-proxy.md#h-10--a-publish-the-shadowing-check-allows-or-cannot-see-shadows-public-packages-for-every-consumer)).
  No list a person fills shortens what a first upload is compared with.
- **Deleted versions** keep their numbers for good, so that a number never comes back with other bytes.
- **Lists.** The cache of rendered documents has no share for each repository. An RPM or Alpine list is not kept whole in a
  replica's memory. A merged Alpine index that grows too large is not foreseen at the upload; the plain index and every package stay
  served. `composer search` finds nothing
  ([Q-COMPOSER-30](../spec/formats/composer.md#q-composer-30--no-search-list-or-providers-api)). The SQLite form of an RPM list is
  passed on unread
  ([H-5022](../spec/formats/rpm.md#h-5022--a-remote-passes-the-sqlite-form-of-the-package-lists-on-without-reading-it)).
- **Install scripts** hold no package back; that is a condition of the curation policies he parked.
- **Scanning.** Not every kind of archive inside a zip is opened
  ([H-2540](../security/malware-scanning.md#h-2540--a-zstd-stream-or-an-ar-archive-in-an-archive-clamav-opens-inside-a-zip-or-in-a-7z-is-read-by-nothing)).
- **TLS 1.2** stays the default floor, since 1.3 alone would refuse clients Quader supports
  ([H-5029](../security/transport-encryption.md#h-5029--a-listener-accepts-tls-12-and-an-rsa-certificate-by-default)).
- **Tests.** The bound on what the vulnerability evaluation adds to a publish (V-4) stays; a push counts the round trips, the
  nightly gates the median. The nightly fuzzing starts from the committed examples each night. The p99 of a failover (P-13, P-14)
  is asserted in the nightly alone.

## 2026-12-29 · Open questions are decided by the decision pipeline

The owner, in the evening: "Alles was noch offen entschieden werden muss, muss automatisch im Sinne des Produktes entschiedenen
werden." A little later he had the procedure written down as a standing instruction, in the repository:
[decision-pipeline.md](decision-pipeline.md). It covers open questions only. What he decided or parked stands, and his own acts
stay his.

## 2026-12-29 · What becomes a row of the queue

The rules put to him: small finds are mended in their package; a package leaves nothing behind; a find from reading alone needs a
failing test first; and, as a further one, only a bug or a security find of medium weight or more becomes a row. The owner:
"Option 2: Kleines wird im Paket mitgefixt. Ein Paket lässt nichts liegen. Ein nur gelesener Fund braucht erst einen roten Test."

So a small find in a package's own files (words, a test, documentation, hardening) is no row. A shown bug or security find stays
one, whatever its weight, since he did not take the further rule. The rule stands in
[rules.md](rules.md#7--pace-nights-and-plan-upkeep), and it narrows [his word of
2026-12-25](#2026-12-25--the-run-that-closes-the-gaps-what-he-released) for what is found from then on.

## 2026-12-29 · The gaps run ends with the follow-up queue; then the documentation, then W-42

The owner ordered what follows the run: all documentation is brought up to date, and closed security findings are removed from it
everywhere, so that it becomes smaller and clearer. "Dokumentation vergangener Zustände erfolgt über Git, nicht die Doku." After
that the run for W-42 may be prepared; it starts on his word alone. Asked what ends the run: "Auch die Folge-Queue leer,
selbstverständlich."

## 2026-12-29 · Switching on an Alpine or Conda remote may fetch its package lists before the confirmation

The change that turns such a remote on compares the names held beside it with the registry's lists, and it fetches the lists it
does not have. The options put to him: (a) they are fetched before the confirmation and stay stored, also where the
administrator cancels; (b) they are fetched and thrown away; (c) nothing is asked before the confirmation, and every name is
listed as not checked. The owner: "Option a". That is how it is built
([Q-REPO-8360](../spec/repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings)).

## 2026-12-29 · A mended test is pushed at once when only a test is red on `main`

A landing released nothing because two tests were red, and its content waited for the next one. The options put to him: (A) a
change of tests alone goes out as a push of its own, so the release does not wait; (B) one push for each landing, as before. The
owner: "Option A". It holds only where all four are true: the change touches test code only; the cause is shown, not assumed;
its own checks are green locally; and the release run of the push before has ended. The rule stands in
[rules.md](rules.md#4--push-ci-release).

## 2026-12-29 · A remote does not tell Anaconda that its terms were accepted

The question was whether a remote of Anaconda's channels, whose terms somebody confirmed in Quader, sends Anaconda the header
that says they were accepted. The options put to him: (1) nothing is sent; (2) every such remote sends it, and the confirmation
is stored with the repository; (3) the same, only where an administrator switches it on in the remote's advanced settings. The
owner: "Option 1 · Nichts senden". Nothing is built, and
[H-4048](../spec/formats/conda.md#h-4048--anacondas-acceptance-header-does-not-reach-anaconda-through-a-remote) stays with that
said. If Anaconda comes to require the header, (3) is what is built.

## 2026-12-27 · Every view is released until 2027-01-04

The owner: "Alle UI-Ansichten freigeben bis 4.1. Bitte selbstständig arbeiten." Until 2027-01-04 no view waits for him, whatever
package it belongs to. It is still rendered and looked at by the development agent before it lands (hard rule 11 of
[rules.md](rules.md#2--hard-rules)). After that day the rule before holds again
([rules.md](rules.md#5--decisions-and-the-owners-answers)).

## 2026-12-27 · A Docker Hub remote without an account starts with a limit for callers who are not signed in

He had decided on 2026-11-19 that a remote's ceilings are unset by default. The options put to him for a remote of Docker Hub
without an account: (a) it starts with a ceiling; (b) his earlier decision stands for this remote too; (c) no default, and
the form offers the value as a one-click choice. The owner: "Option a". The value stands in the field, can be changed or
emptied, and goes when the remote gets an account
([Q-LIM-17251](../spec/usage-and-limits.md#q-lim-17251--a-docker-hub-remote-without-an-account-starts-with-an-anonymous-ceiling)).

## 2026-12-26 · The expiry of a trust anchor shows the state of its set

The column **Expires** of the trust anchors showed the first expiry of a set of several keys or certificates, also where another
member was valid. The owner: "Spalte zeigt den Zustand des Satzes, bitte bauen". While one member is valid, the column shows the
next expiry among the valid ones without the warning colour, and a small line says how many have expired and that they are kept for
older signatures. The warning stands only where every member has expired.

## 2026-12-26 · The option of a state backend in Quader leaves the specification

Open since 2026-12-19: whether the option not taken in
[Q-TF-19](../spec/formats/terraform.md#q-tf-19--the-provisioning-pipeline-keeps-its-state-in-an-s3-bucket-beside-quader), a
state backend in Quader, stays there as the record of why there is none. The development agent recommended to keep it. The
owner: "Raus". The specification names no state backend in Quader.

## 2026-12-26 · A tag of sha and a hash is a commit tag

A tag wholly of hex digits is a commit tag
([Q-OCI-356](../spec/formats/oci.md#q-oci-356--a-tag-that-is-a-hash-is-a-commit-tag-a-detail-never-a-name)); one of the form
`sha-<hex>`, which a common pipeline action writes by default, counted as a name and led an image's page. The owner: "Ja, genau
`sha-<hex>`". A tag of `sha-` followed by 7 to 64 hex digits is a commit tag: it stands behind the row "Commit tags", is never a
name and never Latest. Not taken: every word that ends in a dash and a hash, which would hide names a person chose.

## 2026-12-26 · Pins that belong together move in one pull request

Asked on 2026-12-23: whether a pin with a release date waits for the undated pin that `make versions-check` ties to it. The
owner in the morning of 2026-12-26: "option b", one group for each such pair, which waits the seven days of the dated half. That
could not be built: the pairs were groups already, and Renovate leaves a member that still waits out of its group and opens the
pull request with the rest. Shown that, he answered at 10:15: "minimumGroupSize + Syft ohne Wartezeit".

- **Go, the cert-manager chart and the HAProxy Ingress chart:** no pull request of a new version opens before every pin of the
  set is ready.
- **Syft:** the wait comes off its version, as he decided on 2026-12-20 that a new analyser reaches its review on the day of its
  release.

Not taken: both halves read from one dated source, and leaving it as it was, with a pull request that is red for about seven
days. The sets, their counts and the case the count does not catch stand in
[releasing.md](../developer/releasing.md#pins-that-belong-together), the options in
[ADR-130](../decisions.md#adr-130--the-organisations-ci-and-release-standard).

## 2026-12-26 · Named tags stand first on a package's page

Open since 2026-12-19
([Q-UI-2395](../spec/api-and-ui.md#q-ui-2395--an-images-commit-tags-stand-behind-a-button-or-a-disclosure-and-a-thing-they-alone-name-reads-commit-tag)):
whether a build that only a commit tag names may stand above an older version with a name. The owner: "option b". The versions a
name names stand first. Builds that only a commit tag names stand below them behind one row "Commit tags" with their count, as
the tab Upstream has it; an image of commit tags alone lists them directly.

## 2026-12-26 · A generic remote without a gate fetches no signature files by itself

It was put to the owner: "option a". Without a signature gate nothing judges such files, and every stored file would cost
further requests to its upstream. So it stands as it was built
([Q-GENERIC-3801](../spec/formats/generic.md#q-generic-3801--a-gate-asks-for-the-signature-files-beside-a-file)), and it is his
decision now.

## 2026-12-26 · Four builders stay

He was shown the calculation, 95 hours with four builders and 82 with five, and the recommendation of five. The owner: "VIER
BUILDER". At most four work at once and the lander's gate counts as one of them, as [rules.md](rules.md#2--hard-rules), rule 10,
has it. The question is not put again.

## 2026-12-26 · Four of the parked gaps are built, three stay parked

Each parked gap was put to him on its own.

- **A Debian package's maintainer scripts:** "Hinweis oben und Text in den Details, bitte bauen: option a". Built: a note in the
  head of the version's page says which scripts the package runs as root, and the details show their text.
- **The shared documentation fragments of an Ansible collection:** "option b". Built: the fragments of the collections the
  installation holds are merged and the others named; no text of `ansible.builtin` is shipped in Quader.
- **The facts of an Ansible role:** "option a", against the recommendation to leave them parked. Built: its page shows the minimum
  Ansible version, the platforms, the licence and the entry points.
- **H-2183, the checks of Galaxy's own import:** "option c". It stays parked.
- **H-35, a cached NuGet package against a digest of its upstream's catalogue:** "option b". The repository signature Quader
  verifies (R-SIG-029) and the signature gate stand for it, and it stays parked.
- **H-22, a second person for a change of permissions:** "option c". Every change stays in the audit log in its own transaction,
  and it stays parked.

## 2026-12-26 · A contact address may go with every measurement at a public registry

The public registries of Cargo, Composer and Maven ask automated clients for a contact address. The owner: "Option A", with a
contact address of his. Asked then whether that holds for these hosts only or for every measurement of the kind: "option a", for
every one. So a measurement at a public registry or mirror may send the address. It is a few read requests that the package's
brief names, and never an install. The address stands in no file of the repository.

## 2026-12-25 · The run that closes the gaps: what he released

The owner, in this order: "Ich will das du alles fertig baust, auch was du jetzt unterwegs noch gefunden hast.", "Okay, dann bitte
alles was du unterwegs gefunden hast einplanen und umsetzen.", "B, wir machen erstmal die anderen Restliste fertig.", "Alles bis
W42 freigegeben", and of the packages of the gaps plan: "Ist hiermit teil der aktuellen Session. Plan das also in den aktuellen fix
lauf mit ein. Wir wollen uns die ganze nächste Woche um die Fixes kümmern."

What was shown to him with "it stands until he objects" stands by that word. It does not start W-42 and does not change how many
builders work at once.

## 2026-12-25 · Civitai as a source of models: planned, and three answers

The owner: "Bitte den Support von AI-Modellen von civitai.com und civitai.red einplanen". The plan is written:
[civitai-plan.md](plans/civitai-plan.md). It recommends one format with remotes only. The two sites are one service, so they are
two one-click upstreams of that format. It is built after the run that closes the gaps, until he says otherwise.

Its three questions were put to him one at a time. The terms of the sites: "Option A", both are one-click choices, with a note
on the terms and a confirmation when the remote is created, and a new version of the terms asks again. The content level a new
remote starts with: "Option a", PG-13 for civitai.com and no bound for civitai.red, a value in the field that can be changed.
The classes: "a", a remote alone. The class virtual is not built; it can follow later without a rebuild.

## 2026-12-25 · Microsoft updates (W-42): the three answers, the start postponed without a date

The three questions of [the plan's section J](plans/w42-plan.md#j-decisions-for-the-owner) were put to him one at a time.
Whether and when the second proof runs on his hardware: "Option A, du kannst während der Entwicklung jederzeit mit Windows VMs
arbeiten. Ich denke das ist für die Entwicklung wichtig" (before the first server route is built and after the first usable
version). How updates are approved: "Option B, aber mit einstellbarem Zeitfenster. Ich finde es aber wichtig, dass ich das
Zeitfenster ausschalten kann. Und wir brauchen einen Weg alte Updates die niemand mehr braucht auch wieder zu löschen. Also ein
Clean-Up" (a rule per repository; the wait is a setting with a switch of its own; the cleanup shows a preview and the size, and
no task withdraws a person's approval by itself, which is the development agent's reading, told to him). Whether Microsoft's
checksum counts as "checked": "B" (yes, named as such). Asked then whether W-42 starts beside the rest of the list, he said: "B,
wir machen erstmal die anderen Restliste fertig. Dann verschieben wir den Start von W42 auf unbestimmt." The word for test
machines is read as holding for the time of the development.

## 2026-12-24 · The screens of the security fixes land without his look

The owner: "Alles freigegeben, jetzt und in Zukunft für das Security Audit. Bitte alle was du unterwegs findest bearbeiten aber
auch präsentieren. Wenn ich Frage was seit dem letzten Mal passiert ist, erklären was aus der Liste und was an Findings
"unterwegs" bearbeitet wurde." So a UI change of a security fix lands without waiting for him; it is still rendered and looked at
by the development agent (hard rule 11). It covers the security fixes, not other UI work.

## 2026-12-24 · Microsoft updates (W-42): the result recorded, the build after the security fixes

Given the result of the first proof with three options, the owner: "Ergebnis in den Plan, W-42 bleibt geparkt, danach setzen wir es
um. Bitte alle Testergebnisse sauber dokumentieren", and he ordered a build plan. The result is recorded in full
([w42-p0-results.md](plans/w42-p0-results.md)); [the plan](plans/w42-plan.md) says how it is built. The start was postponed the
next day ([above](#2026-12-25--microsoft-updates-w-42-the-three-answers-the-start-postponed-without-a-date)).

## 2026-12-24 · The way from a finished package to the push stays as it is

He was shown proposals for more builders at a time and a shorter way to the push, with their effects. The owner: "Wir lassen
erstmal alles wie es ist." The lander's gate, the lander's steps, the builders' own gates and the cap of four builders stay.

## 2026-12-22 · A streamed download refused at its end gives its first client no reason

Asked with options at noon of 2026-12-22: a fill that streams (Go's zip, Debian's package file, a `.vsix`, Maven's main JAR) and is
refused at its end reaches its first client as a cut transfer. Options: (a) leave it; (b) hold every fill whose check can refuse. The
recommendation was (a): the file never arrives whole, every later request and the failed download's page name the reason, and (b) makes
every good first download of a large file wait. The owner: "a"
([Q-REPO-726](../spec/repositories-and-proxy.md#q-repo-726--the-streamed-first-answer-of-a-miss-passes-the-gate-of-its-digest-before-its-tail)).

## 2026-12-22 · ovsx's token in a URL stays the client's behind a Bastion and on a closed endpoint

Asked with options on the morning of 2026-12-22: on an endpoint with `auth.anonymous: false` and behind a Bastion, `api/version`
answers `401`, and ovsx then puts its token into the URL of its publish
([H-4685](../spec/formats/vsx.md#h-4685--behind-a-bastion-and-on-a-closed-endpoint-ovsx-still-puts-its-token-into-the-url)).
Options: (a) the route answers its constant there too, an exception to Q-REPO-724 for that one route; (b) leave it. The recommendation
was (a). The owner: "Option B, wir sind nicht verantwortlich für schlecht konfigurierte Reverse-Proxys oder schlecht konfiguriertes
Logging": what a proxy in front of Quader or a log keeps of a URL is its operator's to configure; Quader's own request log redacts the
token, and H-4685 stays a documented gap.

## 2026-12-21 · Long downloads are resumable and run beside each other

"Besonders die langläufer transaktionen müssen so gebaut sein, dass der Zustand des Downloads ohne viel Verlust wieder aufgenommen
werden kann. Es wäre mir auch wichtig, dass ein Worker mehrere Threads sollcher Downloads ausführen kann, um nicht durch ein Downlaod
blockiert werden zu können. Max Threads soll im Helm Chart einstellbar sein, und zwischen max-threads und 1 kann ein Admin zur
Laufzeit wählen. Irgendwie wäre eine Anzeigt der Aggregierten Download geschwindigkeit pro Worker auch ganz nett im Admin Backend."
And of the chart's check of a worker's memory: "Aber sie muss abschaltbar sein, über ein Helm Flag kann es abgeschaltet werden.
Default ist natütlich ein". Built: `worker.slots` and `worker.slotsMemoryCheck` of the chart, and the number of slots and the speed
of each worker on the system status page.

## 2026-12-21 · The night's questions answered; item 9's planning starts

Asked one at a time, each with options and a recommendation, the owner chose:

- **NuGet** (whether §3 of nuget.org's terms covers a repository that serves its packages): "Option B": nobody writes to
  nuget.org's support;
  [H-4475](../spec/formats/nuget.md#h-4475--nugetorgs-terms-name-microsofts-own-offerings-for-microsofts-products-only) stays a
  documented gap.
- **Conda's upload**: "Option A": the success sentence keeps the build string (`h1234567_0`).
- **A file whose stored copies are all damaged**: "Option A": the answer says why in the format's own error form with the request
  ID, and a remote fetches the file again from its upstream instead of failing.
- **CRAN's search order**: "Option A": after the exact name, byte order stays, as Conda's and RPM's.

And: "SIG-WORDS mit einplanen": a file with only a registry's signature never reads "no signature" above it.

## 2026-12-20 · The next formats: CRAN, editor extensions, Hex; and four small items

Asked which registries to plan next, the development agent recommended CRAN first (R packages, an index in the Debian control
format Quader reads already), then editor extensions (remote only, with Open VSX as the upstream: the Visual Studio
Marketplace's terms allow its offerings only in Microsoft's products, and whether an unmodified VS Code can be pointed at Quader
is to be settled first), then Hex, Nix later, Swift and agent skills waiting, CocoaPods and Bower not at all. The owner: "CRAN,
Editor-Erweiterungen und Hex so einplanen". The three are built.

Then, of the four points that waited for his word: "Auch Punkt 2,3 und 4 einplanen". That is: (2) apk and Conda get the
**Upload** button on the page their upload API already offers; (3) the project switcher drops its visibility icon so a name of
about 20 characters fits (option (a) of 2026-12-19), and then, asked which icon: "Das Symbol in der Seitenleiste bleibt, solange
ich das nicht visuell bestätigen kann." So the icon stays until he has seen renders with and without it; (4) Renovate proposes
Syft and Grype on any day, as it does the release image's base.

## 2026-12-20 · A Nix registry deduplicates at least as well as Attic

The owner, after the answer why a Nix cache takes so much space (every package brings its run-time closure, a small change low in the
graph gives everything above it a new hash, and equal-looking archives differ by the hashes inside them): "Wenn wir irgendwann die
Registry für nix bauen erwarte ich dass wir mindestens wie Attic deduplizieren."

What it means for the plan of that format, which is not scheduled: Attic stores an equal NAR once over all caches and cuts every other
into content-defined chunks (FastCDC), each stored once. Quader stores whole files only, by content address, for every format (Xet
uploads of Hugging Face are put together again before they are stored, [huggingface.md](../spec/formats/huggingface.md)). So the format
needs a chunked form in the blob store first, with its answers for verification, scanning, quota, encryption, signed links, replicas and
garbage collection. The archives arrive compressed, so they are chunked after decompression. The plan starts with a measurement on a
real project: the bytes a build adds with whole files, and with chunks.

## 2026-12-19 · Terraform state backend, version-control archives and Git LFS are not offered

The owner: "Folgende Formate die ich in der README.md gesehen habe, habe ich nicht vor zu unterstützen. Sie sollen bitte aus
unseren docs entfernt werden: * Terraform state backend * Version-control archives * Git LFS"

The three left the README, the format catalog (`git-lfs.md` and `vcs.md` whole, the state backend's entries of `terraform.md`, the
source-control operations of the content API, every list that named them), the spec's catalog coverage, the manual, the roadmap and
FULL.md; the Terraform registry, Quader's provider and a user's own state, Hugging Face's LFS and Xet, and every other format's use of
a version-control host stayed.

## 2026-12-18 · The next formats: NuGet v2, Composer, RubyGems, sbt

The owner: "Wir können morgen leider noch nicht an den Security-Tickets arbeiten. Das machen wir nächste Woche. Wir werden
deshlab erstmal noch ein paar Formate einplanen." He proposed NuGet v2 (Chocolatey, PowerShell), Gradle/Ivy/sbt, PHP Composer
and Swift. The development agent recommended NuGet v2 first (the smallest step: the `.nupkg`, the storage and the NuGet format
are built; it opens the PowerShell Gallery and Chocolatey's community repository), Composer, sbt alone of the third (Gradle is
served by the Maven format already; Ivy layouts are rare today) and RubyGems in Swift's place (Swift's registry protocol has no
central public registry to proxy; packages come from Git). His answer: "Ich folge deiner Empfehlung und nehmen RubyGems in den
Plan". Order: NuGet v2, Composer, RubyGems, sbt; Ivy and Swift later.

## 2026-12-18 · The three Helm registries taken out are removed; the retire mechanism stays

The owner, at the rows **No longer offered** of `upstream/argo`, `upstream/grafana` and `upstream/jetstack`: "Helm repos
"no longer offered" sollen verschwinden. Wir arbeiten gerade mitten in der BETA Phase die Eckpunkte der Applikation ab, wenn ich sage,
diese sollen gelöscht werden, meine ich nicht "bau es so dass man es sieht was mal funktionierte, aber nun nicht mehr funktioniert". Ich
meine damit DU SOLLST RESTLOS AUSBAUEN / LÖSCHEN!!!" When the development agent set out to remove the whole retire mechanism: "NEIN, DU
SOLLST DAS AUSBAUEN WAS ICH DIR GESAGT HABE UND NICHT NOCH FEATURES DIE DU SCHON GEBAUT HAST UND WIR IN DER ZUKUNFT VIELLEICHT WIEDER
BRAUCHEN !!! … NUR DIE HELM REPOS". The three repositories go from every installation with their traces in spec, manual and tests;
R-REPO-067 step 5 (retire, tombstone, purge), R-REPO-071, R-UI-187 and R-UI-190 stay. The rule it gives is in
[rules.md](rules.md#5--decisions-and-the-owners-answers).

## 2026-12-17 · Helm keeps one upstream preset, Prometheus Community

The owner, looking at the upstream registries: "Helm Defaults in den Upstreams sind nicht richtig sinnvoll. Davon gibt es einfach zu
viele und keiner davon ist richtig führend. Oder vielleicht nur kube-prometheus, der ist wirklich stark verbreitet". Offered (a)
Prometheus Community alone, still the default, or (b) no Helm preset at all, he answered "A"
([Q-HELM-17](../spec/formats/helm.md#q-helm-17--the-preset-prometheus-community-alone)).

## 2026-12-15 and 2026-12-16 · How a night runs

Words of his for single nights that hold beyond them:

- On the check-ins while nobody is there: "Wenn du halbstündlich laufen würdest zahlen ich erheblich mehr für cold caches. Bitte
  immer halbstündlich". A longer gap costs more than the check; tokens are saved inside a check.
- On the end of a queue: "… aufhören, Morgenbericht vorbereiten". When what is decided has landed, the night ends with a
  report; no new package fills a free slot.
- On the nightly workflow once the planned work is done: "Wenn alle geplanten Aufgaben abgeschlossen sind, startest du bitte
  manuell den nightly und begleitest ihn".

## 2026-12-16 · Firefox's and WebKit's libraries in the runner image; nothing waits for a nightly

The owner, on the question whether the runner image carries the system libraries of Firefox and WebKit: "Ja, Firefox- und
WebKit-Libs ins Runner-Image aufnehmen". A job installed them from Ubuntu's archive at every run and failed on a mirror that was in
the middle of its sync. `.github/scripts/playwright-install.sh` keeps its retry for a library the image lacks.

The same day: "Wir warten in der aktuellen Projektphase nicht auf den nightly. Auf einen roten nigtly wird reagiert, wir fixen ihn,
aber wir haben keine Zeit auf einen Mega Ci Lauf zu warten der 6 Stunden braucht." Recorded in
[rules.md](rules.md#4--push-ci-release): a fix of a red leg is shown by a dispatch of that leg alone.

## 2026-12-16 · The assistant: usage per user, who may use it, anonymous users, the view it answers in

The owner: "Mir sind noch Dinge zum Agent eingefallen.
- ein Admin muss die Usage pro User (token in / out) nachvollziehen können.
- es muss möglich sein den Agent Chat für alle User freizugeben oder zu sperren und mit white/black-lists für spezifische User zu
  konkretisieren
- es müssen auch anonyme user freigegeben oder gesperrt werden können, damit sie sich beim einrichten von public repos unterstützen
  lassen können
- der Agent muss wissen wohin der Nutzer gerade Navigiert hat und muss daduech in der Lage seine eine Nutzerfrage im aktuellen
  Kontext zu beantworten"

Built; the details the development agent decided stand in [agent.md](../spec/agent.md).

## 2026-12-15 · The leftover sweep and its answers

"Was ist mit den bewusst offen gelassenen Punkten? Wir sollten diese angehen und abschließen." Every point that had been left,
accepted or not run was closed in code, by a measurement, by his answer, or named as his act.

Two rules he stated while answering, which hold beyond their question:

- **Insecure infrastructure on the user's side is not Quader's problem** (on H-3655): "Wir kümmern uns nicht um Probleme die entstehen
  weil Nutzer unsicher Infrastruktur aufbauen. Ein Host bei dem sich mehrere User einen User teilen. Oder ein Host mit einem Admin der
  jedes gespeicherte Secret der User auf dem Host lesen darf ist nicht unser Problem!" A gap whose only cause is a shared account or an
  administrator of the client's machine who reads its users' secrets is accepted, not built against.
- **No client is sent outside Quader**: "Das darf natürlich gar nicht passieren. Damit terraform modules remote als nicht fertig
  umgesetzt. Unter keinen Umständen wird ein Client an einen Remote außerhalb von Quader weitergeleitet. Ein Download eines
  Terraform modules muss durch Quader-interne Daten abgedeckt werden." No answer of a remote, a virtual repository or a Bastion
  names an address outside Quader for an artifact's bytes. His answers to the questions that followed read the rule: bytes
  passed through without being stored are allowed, since the client talks only to Quader; a local repository's setup keeps the
  client's other sources, and its guide names the project's virtual repository for everything else; an address an author wrote
  into a package's own content stays the author's.

His answers, each with its options and the recommendation:

| Question | His answer | What holds |
|---|---|---|
| A remote's screens show a yank, deprecation or unlisting as last filled | "(b) Ansicht lädt nach" | A view of a stale page fills it again in the background and shows the new state in place |
| Bytes passed through without being stored (generic `storeArtifacts: false`, the Go checksum database's relay) | "(a) Erlaubt" | As built |
| Which module sources a Terraform remote fetches itself, after his question "Wieso können wir das nicht supporten? Können wir ein über ssh ausgeliefertes module nicht über https ausliefern?" | "SSH + S3 + GCS (Empfohlen)", then "Wieso können wir keine hg:: oder http Links mit Zugangsdaten verarbeiten?" | All of them are fetched; only a local path, an hg server without archives and a failed fetch stay refused |
| Whether a module version Quader never stored, whose source cannot be fetched, stays in the remote's version list | "(a) Zeigen wie Registry" | The list is the registry's, the download answers `502` with the reason ([Q-TF-101](../spec/formats/terraform.md#q-tf-101--the-version-list-stays-the-upstreams-a-refused-version-is-refused-at-its-download)) |

## 2026-12-14 · A restored copy keeps the source's tokens; the release job stays self-hosted; a Bastion's sizing for Hugging Face

Answered by the owner one at a time:

| Question | His answer | What holds |
|---|---|---|
| What a copy restored from a backup does with the source's Quader tokens: end them, keep them, or decide by the base URL | "Option b": keep them, always | The gap stays as the accepted rest of a copy the source's callers reach ([H-2883](../security/backup-and-restore.md#h-2883--a-copy-restored-from-a-backup-accepts-the-originals-quader-tokens)) |
| Where Semantic Release runs: self-hosted, on a GitHub-hosted runner, or on a reserved self-hosted runner | "A": it stays self-hosted | Nothing changes |
| What a Bastion keeps of a large Hugging Face file: a sizing note, a lower Xet threshold, or a cache by xorb | "Option a": a sizing note; the defaults stay | The chart's values and the manual say which three values to raise for models ([H-3649](../security/bastion.md#h-3649--a-xet-read-file-above-the-bastions-largest-object-is-read-from-the-main-installation-for-every-xorb)) |

## 2026-12-14 · The agent harness, worked out for the next session

The owner asked to be interviewed about the assistant of Quader and of quader-docs and to agree the approach before anything is
built ("Ich möchte aber dass du mich bezüglich dieses Vorhabens interviews und wir das Vorgehen absprechen"). What his answers
decide is in [agent.md](../spec/agent.md); the narrowed rule 1 is in [rules.md](rules.md#2--hard-rules).

## 2026-12-14 · The small runners' Docker containers in the pod's budget

Asked whether the small runner class (`runs-on: self-hosted`) runs its Docker containers within the pod's own budget, as the large
class does, with two CPUs requested instead of one: "(a) small wie large". At full load some small pods wait instead of stalling on
a crowded node.

## 2026-12-13 · This session completes what is begun, no new registry

The owner: "Wir fangen keine Registries an die zu "later" gehören. Diese Session ist für die vollständige Umsetzung der begonnenen
Registries und allem was sonst noch offen oder liegen geblieben ist. Alle angefangenen Formate sollen vollständig umgesetzt werden.
Alles was offen ist und nicht direkt einer neuen Registry zugeordnet werden kann aber im allgemeinen Scope ist, sollst du als Tasks
planen und bearbeiten lassen."

It did not release the topics of [FULL.md](FULL.md) nobody had begun (webhooks, configuration as code, replication) nor the
features he parked; they wait for his word.

## 2026-12-12 · Promotion is built with M8's copy and move

Asked whether promotion, the platform's copy of a version with **Copy to…** for every format
([Q-STOR-740](../spec/storage.md#q-stor-740--a-promotion-is-the-copy-of-a-version-whose-closure-the-format-names)), is built at
once, with copy and move, or for OCI alone: "Mit M8". The copy engine is built once for every format. With it he heard that tag
resolution by push time ([Q-OCI-316](../spec/formats/oci.md#q-oci-316--no-tag-resolution-by-push-time)) and labels as properties
([Q-OCI-317](../spec/formats/oci.md#q-oci-317--labels-stay-content-of-the-configuration-not-properties)) are not offered.

## 2026-12-12 · The German versions tables stay blocks at 1024 px

Shown three German versions tables that stand as blocks at 1024 px while the column Repositories shows
(`deprecation-nuget-versions`, `yank-npm-versions`, `package-nuget-widest-row`): leave them as the table's designed fallback, take
option (c) of [Q-UI-2057](../spec/api-and-ui.md#q-ui-2057--a-table-of-versions-with-the-column-repositories-keeps-8-px-each-side) (the
repositories as a line under the version), or hide the column under 64 rem. The owner chose to leave them ("So lassen"): the blocks
stay, his column of Q-UI-450 is unchanged, and nothing is built.

## 2026-12-11 · Grype beside Trivy, one scanner per installation

The owner: "Ein sehr gut Ausgebildeter Kollege hat empfohlen für Vulnerability-Scans auf eine andere Software zu setzen. Ich
will Trivy aber gar nicht vollständig droppen sondern nur verschiedene Optionen anbieten." The colleague's words: "für scan kann
ich das Gespann aus syft und grype empfehlen". Shown the research (only OCI images go to a scanner; Grype's strengths: Java
archives read offline, a binary catalog, malware advisories, EPSS and KEV; its costs: a database of 3.8 GB imported that is not
published as OCI, a database open of seconds per process, a silent zero on a foreign analysis without a distro hint) and the
options (a) an alternative per installation, (b) both at once, (c) one Syft analysis that both tools match, (d) a choice per
repository, the owner: "Opton A: Alternative pro Installation". Asked then whether a scanner per format would be better, and
shown that only OCI images go to a scanner, the owner: "grype wird neuer standard wenn der Nutzer nichts festlegt." and that
Trivy is not dropped: the operator picks one, `vuln-scanner-grype` is the default, `vuln-scanner-trivy` stays selectable, and
scans are kept for each tool.

## 2026-12-11 · Five answers: the model check, llama.cpp's token, the release tag, a Windows job, a module's bytes

Asked one at a time, with options:

- **What the model check counts as malware.** Shown that every pickle import outside the weights-only list made a file `infected`, so
  that transformers' `training_args.bin` and scikit-learn files would be refused as malware, the owner: "WTF? Was soll das denn? Es ist
  natürlich nur infected was auch infected ist." Only an import that can run code, start a process, load code, reach the
  network or touch the file system makes a file `infected`; any other import is recorded as a detail of the verdict.
- **llama.cpp and a repository that is not public**: "(b) Hub-Schreibweise". Quader takes its own token in the
  Hub's spelling (`hf_qdrpat…`) on the format's routes, and the setup prints it.
- **Who may tag a release that publishes the provider**: "(b) So lassen". Write access to the repository stays the boundary.
- **A CI job for Windows clients:** "(a) Jetzt nicht". No Windows job before the beta; the Windows rows wait for a person on Windows.
- **A module version's bytes through a virtual repository**: "(a) So lassen". `local.autoClaim`, on by default, is the
  protection; the gap stays documented for a member with it off and for a remote as the later member.

## 2026-12-11 · A model's card, a module's README and a provider's documentation

The owner: "Hugging Faces hat zu den meinsten Modellen eine "Model Card", die ich als eine Art Doku verstehe. Ähnlich wie bei
Ansible würde ich erwarten, dass wir diese Model Card auch bei betrachten des Models abbilden." Asked then "dann gilt das auch
für terraform? Wurde dort an eine Doku Seite gedacht?": it had not been; a module's README is shown from its archive since. A
provider's zip holds only its executable, so the choice was put to him: (a) a link to the upstream registry's page, (b) fetch
the pages through the upstream registry's documentation API, (c) a local provider's publish carries an archive of its `docs/`
folder, shown as pages. The owner: "Option C, und bereite bitte vor später auch den docs ordner von upstream providern
herunterzuladen". Both are built.

## 2026-12-11 · A hash is a detail

Seeing the Hugging Face model page list commits by their short hash, the owner: "Wir hatten mal besprochen, einfache UI, details
auf verlangen. Jetzt sehe ich wieder Hashes als Standard-Merkmal. Das gefällt mir nicht. … Bitte untersuche das nochmal und
versuche (wenn möglich eine besser art der identifizierung zu finden). Hashes sind ab sofort immer Detail. Natürlich wollen wir
hashes anbieten wo immer sie gebraucht werden. Wenn ein Protocol es erlaubt, präsentieren wir einem berechtigtem Client gerne
vor dem Download den Hash den er benötigt oder wüncht. Hashes auf technischer Ebene gerne und jede sinnvolle Art, aber im UI
immer ein Detail des Artefakts." The product rule is in [CLAUDE.md](../../CLAUDE.md).

## 2026-12-10 · Block T is built now

The owner: "Die Einschränkung der Session vom 2026-12-10 ("nur analysieren und planen, keine Umsetzung") ist aufgehoben: setze
jetzt Block T um." With it: "Besonderes Augenmerk auf die Tests: inhaltlich korrekt, sinnvoll, schnell, eine Format-Leg nach den
Regeln aus CLAUDE.md". Built; [FULL.md](FULL.md#t--terraform-for-provisioning-quader-before-block-l) says what.

## 2026-12-10 · Terraform before the LLM registries, first planned only

The owner: "Ich habe festgestellt, dass wir für unseren Quader noch ein Terraform Module/Provider brauchen um damit die
provisionierung über die Pipeline laufen kann. Dafür müssen wir neben dem Provider/Module an sich aber auch die Registry dafür
aufbauen. Das werden wir noch vor hugging face u.ä. einschieben. Wir werden uns darum als nächstes kümmern. Also vor den llm
registries. Das wird aber bitte in dieser Session nur analysiert und geplant. In dieser Session keine Umsetzung von neuen
Registries oder dem Terraform Part!" Block T of [FULL.md](FULL.md#t--terraform-for-provisioning-quader-before-block-l) comes
before block L.

His further words of the same day, each applied on the page it decides:

- Provisioning with a CI token: "Bedenke bitte dass wir für die Provisionierung von Quader zwar Token Auth unterstützen, aber es soll
  auch wieder möglich sein, die Provisionierung Ci-Token based vorzunehmen. Hierfür kann im Admin Panel eine Pipeline gewählt
  werden." The provider signs in with a token or as the pipeline an administrator chooses in the admin area
  ([terraform-provider.md](../spec/terraform-provider.md), R-CI-040).
- Where the provider is published (Q-TFP-10): "Vielleicht später ein Release im public repo. Erstmal nur intern in unsere Quader
  Instanz. Solange wir hier noch mit v0 aufbauen, kümmern wir uns noch nicht um Terraform public."
- Helm values against Terraform (Q-TFP-11): "Helm ist weiter führend. Was in Helm definiert ist kann nicht geändert werden. Die
  Abdeckung die uns Helm aber im Moment liefert ist nicht so umfangreich wie es Terraform einmal tun wird. Einstellungen die in
  Terraform durchgeführt werden bekommen nicht die sperre wie sie die Helm Values durchführen. Helm Values über alles." Then: "Wir
  können auch gerne diskutieren ob terraform values geschützt sein sollten oder ggf. Nur manche. Da will ich mich nicht hart festlegen
  wenn du das anders siehst." Of the options put to him he chose a marker without a lock (R-TFP-013), and for a restriction of a
  marked object in the screen a notice in its confirmation, not a hold (Q-TFP-12, the gap H-2995).
- The pipeline's state (Q-TF-19): an `s3` backend in a bucket of its own beside Quader, not in Quader.
- The registry's phases: "Phase A und B vor HF".
- Hugging Face: a model file is checked by a check of Quader's own whose verdict counts (Q-HF-16), and a remote reads with one
  account's token, gated models that account accepted included (Q-HF-15): "Einschränkungen die Remotes auferlegen Hebeln wir
  konsequent aus, sobald die Daten bei uns liegen gelten unsere Freigaben." The rule stands in [CLAUDE.md](../../CLAUDE.md) under
  "Product".

## 2026-12-10 · The nightlies are not attended

The owner: "Du musst bitte weiter an den offenen Punkten arbeiten. Wir müssen diese Abschließen. Ignoriere bitte die Nightlies."
The nightlies are not waited for; since 2026-12-12 what one shows red is fixed ("Wir warten nie auf den nightly. Wir fixen nur die
Fehler die er offenbart.", [rules.md](rules.md#4--push-ci-release)).

## 2026-12-09 · The security gaps of 2026-12-01 are closed, and two questions that answer themselves

The owner: "Die "Sieben Sicherheitslücken vom 2026-12-01" können jetzt bearbeitet und geschlossen werden. Arbeite alles ab (außer
die ausstehenden Formate) was wir vorher noch erledigen sollten."

- Is a CI issuer public
  ([H-1052](../security/visibility.md#h-1052--a-technical-token-or-a-private-cis-token-reads-every-internal-repository-not-only-what-it-was-made-for)):
  "kommt auf die CI an. Ein öffentliche CI ja eine private wie ein internes Gitlab natürlich nicht. (was für eine dumme frage)".
  Does a mapping admit fork pipelines: "Nein, natürlich nicht." A question whose answer follows from the product's purpose is not
  put to him ([rules.md](rules.md#5--decisions-and-the-owners-answers)).
- Does his company's CA issue ECDSA P-256 code-signing certificates
  ([Q-SIG-53](../spec/signatures.md#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)): "Das hier ist
  OpenSource, Free 4 all, es gibt keine "Firma", aber ich hoffe natürlich dass es andere Firmen nutzen werden. Diese können dann
  ggf. auch interne Zertifikate ausstellen."

## 2026-12-08 · New formats only after the work before them is done

The owner: "Wir verschieben die neuen Formate definitiv wenn die vorgelagerten Arbeite nicht korrekt aufgearbeitet sind. Deshalb
solltest du bitte genau ausarbeiten welche Steps wir noch zutun haben, bevor wir neue Formate entwickeln können und diese auch
skalieren können." The gate held on 2026-12-10; the rule is in [rules.md](rules.md#7--pace-nights-and-plan-upkeep).

## 2026-12-06 · New formats from Thursday, the global features first

The owner: "Bitte wird brauchen neue Aufgaben die du erledigen kannst um das Projekt weiter zu bringen. Wir wollen am Donnerstag
anfangen die fehlenden Registries zu implementieren und dazu wollen wir jetzt alle globalen Features fertig stellen. Bitte gebinne
mit der Vorlage von Entscheidungen damit du deine Arbeit fortsetzen kann."

Presented: 17 parked global positions; (a) build eight a team or an operator meets (#68, #79, #32, #113, #25, #43, #111, #99) and
keep nine hardenings parked with a line in the docs, recommended. The owner: "Ja bitte plane jetzt die umsetzung der 8 Punkte".
Then the global features of FULL.md block C, (b) every open item that fits by Wednesday. The owner: "Schreibe dir bitte alle diese
tollen Features auf. Wir dürfen sie nicht vergessen und kommen darauf zurück. Ansonderen Option b bitte". What did not fit is the
list for later in [open.md](open.md#global-features-kept-for-later).

## 2026-12-06 · The planning round of the global features

**Valkey D1**, is a managed Valkey behind a primary endpoint a production topology: (a) yes, beside Sentinel (INV-12 and ADR-092
widened, `highAvailability.enforce` accepts `mode: endpoint`, Sentinel stays the reference CI runs), recommended; (b) built but
refused by `enforce`; (c) not built. The owner: "a) Ja, neben Sentinel." Recorded as
[Q-HA-540](../spec/ha-and-helm.md#q-ha-540--a-managed-valkey-behind-a-primary-endpoint-is-a-production-topology-beside-sentinel).

Decided by the development agent in the same round, under his rules:

- delegated policy management (R-AUTHZ-025) as project policies with one fixed rule: a manager the project's Owner named may add
  and remove entries of that policy with at most the actions it holds there, never `manage`, never its own entry; no mode setting;
  instance-wide policies stay with administrators
  ([Q-AUTHZ-420](../spec/authorization.md#q-authz-420--delegated-policy-management-is-one-fixed-rule-for-a-projects-policies));
- a restore onto existing blob stores leaves a visible deletion pause (Settings › Storage, a gauge, an alert after 24 h) that an
  instance administrator ends with a confirmed "Resume deletions" (Q-BAK-130);
- a time-limited dismissal returns the finding to its status before the dismissal, and its default period is 90 days for "Risk
  accepted" and permanent for the other reasons, a value in the field (Q-VULN-320, Q-VULN-321);
- the command-line login is npm's web and legacy login plus the device grant on one approval page.

**Storage O1**, what a repository cap adds beside the cleanup rules' "keep the newest N": (a) no separate caps, recommended; (b) a
cleanup rule may also run after each push; (c) caps as specified; (d) a hard cap refusing the push. The owner: "Option A,
vielleicht sprechen wir ein andermal nochmal darüber" (Q-STOR-643; the topic is on the list for later). Decided by the development
agent in the same round: checksum files get no setting; every checksum file is answered from Quader's own digests and an uploaded
one that differs is refused with 409; a setting comes only if a format's planner finds a client that needs it (his rule: no knob
unasked; Q-STOR-640).

## 2026-12-03 · The local administrator is called that

The owner, at the previews of that morning: "23b hast du "breaking glass konto" genannt, der Name ist schlecht gewählt. Es ist
einfach das "lokaler Administrator"-Konto. Ein Admin der eben nicht über OIDC kommt." Wherever a person reads it (screens, the
manual, messages, the spec's prose) the account is "Lokaler Administrator" / "Local administrator". Configuration keys, the
command and code identifiers keep `break-glass` until he says otherwise.

## 2026-12-05 · Cleanup rules over every format (#82)

The owner, widening #82: "Speicher aufräumen beziehe ich auf alle Formate. Es muss möglichkeiten geben, Artefakte über bestimmte
Regeln zu löschen: - längere Zeit nicht mehr herunter geladen - nicht die aktuelle major Version - älterer Patch-Level einer älteren
Minor-Version so was in der Art, du findest bestimmt sinnvolle Regeln. Das ganze muss als Permanente Regel oder einmalige Regel
auszuspielen sein. Es muss möglich sein, direkt zu löschen oder als "geplante löschung" zu markieren und dann auf Kopfdruck oder
Zeitpunkt die geplante Löschung durchzuführen." Built as the cleanup rules
([ADR-332](../decisions.md#adr-332--cleanup-rules-one-engine-over-every-formats-versions)).

## 2026-12-02 · Microsoft updates for isolated Windows Servers (W-42), parked

Setting: Quader has internet, the Windows Servers do not. Of three designs the owner chose 2: "Wenn dann Weg 2, Quader ist allein,
WSUS wird nicht beigestellt" (Quader syncs from Microsoft and serves the servers itself over MS-WUSP, content pull-through; about
16 to 20 person-weeks). Then: "Soll aber nur auf explizite Freigabe oder Wunsch von mir gebaut werden. Alles andere hat erstmal
Vorrang." Nothing is specified, built or asked until he says so; a proof with two Windows Server machines comes before any code.

## 2026-12-01 · The badges' preview on a light strip

Whether the status badges' preview in the panel stands on a light strip in the dark scheme. The owner: "Option A klingt sinnvoll"
(the token `--quader-status-badge-ground`; the light scheme unchanged).

## 2026-11-30 · No guided walkthrough

The owner: "Phase 8: bei der ich alle Integrationen selbst ausprobiere findet nicht statt. UI walkthroughs mache ich schon die
ganze Zeit. Das mache ich nicht als Walktrough nochmal. Alle anderen Punkte, sind deine Aufgabe und sollen in diesem Lauf erledigt
werden." What a walkthrough was meant to show is shown by tests; what no test shows is written down as not verified
([open.md](open.md#not-verified)); a decision that waited "for the walkthrough" stands until he objects.

## 2026-11-28 · Local LLM models first after the beta features

The owner: "Der ganze LLM Part den du ausgearbeitet hast gehört in die FULL.md. Es soll das erste Thema sein, dass wir nach den
BETA-Features abarbeiten." Block L of [FULL.md](FULL.md#l--local-llm-models-first-after-the-beta-features), research in
[llm-models.md](llm-models.md).

## 2026-11-25 · Ansible collections stay "not checked" for vulnerabilities

His question: "Ansible package werden nicht gescant? Sind das keine Python implementierungen die auch Schwachstellen enthalten
können oder wieso hast du hier so entschieden?" Options: (a) collections stay "not checked" and the screen says why; (b) a source
of Quader's own from the national vulnerability database, matched by text; (c) the image scanner over the archive's content. The
owner: "Wir bleiben erstmal bei A, ich komme aber nochmal auf diese Entscheidung zurück, aber nicht jetzt."
([Q-ANS-15](../spec/formats/ansible.md#q-ans-15--no-vulnerability-adapter-the-state-is-not_covered)). He reopens it, not the
development agent.

## 2026-11-20 · Format logos

The owner: "b, aber das machen wir später": he asks npm, Inc. and Red Hat for permission to show the logos of npm and Ansible
Galaxy, later; the development agent drafts the two requests when he says so; until an answer both keep the neutral glyph
([Q-UI-225](../spec/api-and-ui.md#q-ui-225--a-format-shows-its-owners-logo-where-the-owners-terms-allow-it-else-the-neutral-glyph)).
