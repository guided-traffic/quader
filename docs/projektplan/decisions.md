# Quader · The owner's decisions outside the spec

The owner's words that decide open or recent work and have no decision block of their own in the [spec](../spec/README.md).
Every other answer of his stands, verbatim and dated, in the decision block of the spec page it decides, with its row in
[decisions.md](../decisions.md). How answers are recorded from now on: [rules.md](rules.md#5--decisions-and-the-owners-answers).
An entry whose result reaches the spec moves there and is deleted here. What the [decision pipeline](decision-pipeline.md) decided
without him stands here the same way until its package writes the decision block; those entries say so in their title.

## 2027-01-02 · No new package is started

The owner: "Wir fangen jetzt keine neuen Pakete mehr an. Bitte die laufenden abschließen, alles dokumentieren".

What is being built that day is finished and lands. Everything else of the run waits for his word to go on: the rest of the
documentation pass, the closing of the run with its nightly workflow and its measurements, the preparation of W-42 and the
clean-up. [open.md](open.md#1--next-in-this-order) names the order.

## 2027-01-01 · The status badges take the usual shape of a badge

Quader's badge in a README stood apart from the badges beside it. The owner saw rendered sheets of three looks and took the
usual shape in the darker colours: "Die dunkleren Töne, Form passt so". It replaces the look he had chosen on 2026-12-01
([Q-VULN-300](../spec/vulnerability-scanning.md#q-vuln-300--the-status-badges-picture-is-the-owners-design-b-drawn-from-the-products-own-drawings)).
The package is SRF-BADGELOOK-1 of [the queue](plans/security-fixes-plan.md#the-queue); the crest and the glyphs stay in the web
interface.

## 2026-12-31 · No performance tests until the fixes of the run have landed

The owner: "Wir lassen die Performance Test weg bis die Fixes gelandet sind. Wir müssen hier voran kommen und können nicht ständig
performance-tests machen. Es dauert zu lange."

The workflow "HA and Performance (nightly)" (`performance.yml`) is switched off since that day. It carries more than
measurements: the long high-availability sets, the upgrade, the Kubernetes versions and every format's client run on no night
until it is back. The checks of a push are untouched. After the run the workflow is switched on again and runs once in full; the
issues it would confirm, #65 to #82, wait for that run. The measurements that need a quiet host wait too, but for one: the first
step of the watching of the Bastions, the measurement of a healthy one, which he allowed on 2027-01-01 for that night ("Ja,
darfst du machen").

## 2026-12-31 · A refused first download stays as he decided on 2026-12-22

- **SRF-FIRSTREFUSAL-1 is closed and not built.** The package was to hold the first byte of a large download back for up to a
  second, so that a refusal can still be told with its reason. He had answered that question before the package was planned:
  ["a", leave it](#2026-12-22--a-streamed-download-refused-at-its-end-gives-its-first-client-no-reason). The decision of
  2026-12-25 for the package did not name his and falls with it. Later requests and the page of the failed download name the
  reason, as before.

## 2026-12-31 · What the decision pipeline decided: the rest of the queue is read, and these rows need no package

Every row of [the queue](plans/security-fixes-plan.md#the-queue) that gets a package has its bundle now
([the order](open.md#the-bundles-in-the-order-of-their-start)). The rows below were read against the code on 2026-12-31, by reading
alone. Each holds already or is right as it is, so nothing is built; he can reverse any of them.

- **A cut of an RPM index that fails** is kept for nobody: the next request makes it again, at most three at a time in a replica
  (SRF-CUTREPEAT-1).
- **The heading above a list's cards on a narrow screen** carries the help of its column, as decided (Q-UI-2560;
  SRF-CLEANHEAD-1).
- **RubyGems:** a remote keeps a file under the name its upstream lists, so another spelling of the platform gets the same
  answer here as there (Q-GEMS-64; SRF-GEMREMOTESPELLING-1), and its rules are applied to every request, whatever part of the
  repository its caller may read (SRF-GEMREMOTEFILTER-1).
- **The check before a file is served** reads its rows together with the file's own for npm, and one row more for Go, by the
  decision Q-GO-10790 (SRF-SERVEREADS-1).
- **A CRAN build that finds no memory** says so of the replica and not of one request, so everyone who waited for it gets the
  same answer and may ask again (SRF-CRANWAITERBUSY-1).
- **The address of a checksum database** holds its name alone, so a virtual Go repository answers from its first member with
  that name, and the client checks each answer with its own key (SRF-GOSUMSAMENAME-1).
- **A layer's row** shows the name its publisher gave it, and the list shows what the layer holds; only reading the layer tells
  whether the two agree (SRF-ONEFILELAYER-1).
- **The conditions of a Conan cleanup rule:** the one ticked last stays, and the heading above them says whether the rule
  selects versions or revisions (SRF-CONANRULEFORM-1).
- **The `RateLimit` field** keeps to a format's longest wait on every path of a host bound to a repository, since no format that
  declares one has a path of its own there (SRF-RATELIMITHOST-1).
- **The claim of an idempotency key** holds the key's row until the request ends, and both statements read one clock, so a
  stored answer cannot expire between them (SRF-IDEMPOTENTEXPIRED-1).
- **Only a generic repository can be unlisted,** and that format has no search of its own, so no request meets the difference
  SRF-SEARCHKINDSHAPE-1 named.
- **Three rows about tests:** an analyser's run ends only after the watch of its writes has ended (SRF-WRITEWATCHRACE-1); a
  virtual npm repository hands on its member's files and opens no archive, so the tests of installs through it cover these
  packages too (SRF-NPMVIRTUAL-1); and the tests that count every audit event send no request that is refused before they count
  (SRF-AUDITCOUNT-1).
- **A repository stored before a setting existed** asks for one index too many at its next save, once, and never serves an old
  one (Q-REPO-45790; SRF-SERVINGDEFAULTS-1).
- **A save that waits for a lock** keeps the database's words in the log and answers with Quader's own sentence
  (SRF-BUSYCAUSE-1); where a write and a save of its repository meet in opposite order, the database ends one and it runs again,
  as documented (SRF-WRITEHOLDSREPO-1), and so do the two changes of a Debian repository that can wait for each other
  (SRF-DEBFORGETORDER-1).
- **The count of automatic claims,** at most 10,000 for a repository, reads that repository's own rows and nothing else
  (SRF-AUTOCLAIMCOUNT-1).
- **Files fetched in parts:** one whose announced length is above what a caller may have stored at a time is refused before its
  body, and nothing is remembered of it on purpose (SRF-STAGEDREFUSAL-1). They are counted for each project of a CI job, and
  fetch slots and spool room for the same caller, on purpose (Q-REPO-38310; SRF-CALLERSHAREKEY-1). A fetch that starts another
  one counts on the share of the caller who asked for the first (SRF-NESTEDSHARE-1). A file whose known digest does not match is
  refused, coded or not, and a coded answer is never continued in parts (SRF-STAGEDENCODED-1).
- **The shadowing check** has a lost index fetched again (SRF-SHADOWLOSTINDEX-1).
- **Signatures an older release stored** get no path of their own before the first stable release; a changed trust anchor checks
  the stored ones again, as before (SRF-SIGRECHECK-1). A verifier's own note is a technical detail: it stands in English below
  **Technical details** and is marked as English (R-UI-214; SRF-VERIFIERNOTEDE-1).
- **At a Bastion** the documents of its public catalogue are read in batches only (SRF-CATSINGLEREAD-1), and the tests of its
  token rotation wait for the line of the log (SRF-RELOADLOGORDER-1).
- **On a host bound to a repository** no document of one repository is confirmed as another's: every validator is made of the
  document's bytes or of a key that names the repository (SRF-BOUNDVALIDATOR-1).
- **A request of the system itself** never takes the shape of query that SRF-FIXEDSHAPESYSTEM-1 names; its decisions are made
  before a scope is read.
- **NuGet's registration** names a package by one spelling of its ID (SRF-NUGETREGID-1).
- **A member of a virtual repository whose fetch waits too long in the queue** counts as one that failed, by one rule for every
  format (SRF-VIRTUALQUEUE-1).
- **RPM:** a virtual repository writes its index from the packages it read, so text beside them reaches no client
  (SRF-RPMROOTTEXT-1), and the page of a version reads the record of one package, however many files the version has
  (SRF-RPMVERSIONFILES-1).
- **A download under way while a well-known repository is retired** may leave a cached file, which nobody is served there and
  which ages out like every other (SRF-RETIRELATEFILL-1).

## 2026-12-31 · What the decision pipeline decided: one more row that needs no package

- **The path a Debian index lists** is held to 1,024 characters with its directory, and so is a path of a Release file; a
  package of an RPM index whose path is longer than Quader stores is left out since SRF-QUADERUPSTREAM-1, as one no client could
  ask for (R-DEB-022, R-RPM-016; SRF-LISTEDPATH-1). He can reverse it.

## 2026-12-31 · What the decision pipeline decided: more rows that need no package

Eight rows of [the queue](plans/security-fixes-plan.md#the-queue) were read against the code on 2026-12-31. Each holds already or
is right as it is, so nothing is built; he can reverse any of them.

- **The addresses of a PyPI page's files** are written up to 1,000 a statement (`recordMappings` of
  `internal/proxy/metadata.go`; SRF-PYPIURLMAP-1).
- **The owner and the name of an Ansible role** have 1 to 64 characters, a collection's two names at most 64 each, and a longer
  one is refused before anything is looked up or stored (R-ANS-020; SRF-ANSNAMELEN-1).
- **The limits' operations** decide the permission on the project of the path before a repository's name is looked up, and
  whoever passes may read every repository of the project (SRF-LIMITPLACE-1).
- **An ask for a blocked version** needs the right to download the package, and is decided before the upstream is asked
  ([Q-CUR-36950](../spec/remote-curation.md#q-cur-36950--an-ask-needs-read-of-the-artifact-it-asks-for); SRF-REQNAME-1).
- **The second read of an archive runs after the scanner has answered with a limit, too:** it checks the files one by one, and
  malware found there makes the archive infected instead of not checkable (SRF-SCANSECONDREADAFTERLIMIT-1).
- **A `HEAD` of a file that is not stored** is answered from the upstream's `HEAD`, in every format (R-REPO-025). For a
  package's file it starts the download behind the answer (R-REPO-065); a block is applied before a byte is served
  (SRF-HEADHELD-1).
- **An npm address below `-/external/` at a Bastion** asks the main installation each time, which alone knows whether the
  virtual repository still names the remote and whether the caller may read it. The answer is a `304`, and the file comes from
  the Bastion (Q-BAS-580; SRF-BASTIONEXTERNALHIT-1).
- **A download that ends after its remote got another address** is what SRF-ADDRREVALIDATE-1 took; the row was named twice
  (SRF-FILLUPSTREAMMOVED-1).

## 2026-12-30 · The page of the Bastions says whose a state is, and replaced replicas are collapsed

The owner, of the admin page of the Bastions: "Auf der Seite der Bastionen fehlen mir Details dazu, ob die Deployments einen
geteilten Zustand haben (gemeinsamer Valkey) oder jede Instanz einen seperaten Zustand hält. Hat jede Bastion ihren eigenen
Zustand, müssen sicherheitsrelevante Kennzahlen zum Zustand seperat veröffentlicht werden. Teilen sie sich einen Zustand über
einen zentralen Valkey, soll der gemeinsame Zustand dargestellt werden."

And a little later: "Außerdem wünsche ich, dass alte Replikate die nach einem Upgrade ersetzt wurden, zugeklappt dargestellt
werden, damit man von der Liste vergangener Bastions nicht so erschlagen wird."

Both are the package SRF-BASTIONSTATESHOWN-1. It landed with chain 73, with SRF-BASTIONREPLICACOUNT-1, by which the page counts
the replicas that run now. The development agent reads the second sentence so: the replicas that run now are listed open, the
replaced ones stand under one collapsed line, bounded when it is opened, and the figures count the running ones. A silent
replica that nothing replaced stays in the open list, since it is what the page warns of.

## 2026-12-30 · The main installation watches its Bastions

The owner: "Quader soll heuristisch die angeschlossenen Bastionen überwachen, wenn ein Bastion sich nicht mehr an seine
eingestellten Settings hält, weil er zum Beispiel gehakt wurde und jetzt über ihn Angriffe laufen, muss das von Quader bemerkt
werden. Wenn eine Bastion API Calls gegen Quader nutzt, die nicht dem vorgesehenen Verhalten eines Bastion entsprechen, muss das
bemerkt werden, das muss zu Audit Events und zu Alarmen führen."

It became five packages and a measurement, which was made on 2027-01-01: the first, SRF-BASTIONFORWARD-1, landed with chain 73,
SRF-BASTIONSIGNS-1 with chain 75, SRF-BASTIONSIGNCARD-1 with chain 76, and the limits a Bastion was handed and the likely signs
with chain 90. What is built:

- **What it judges by:** what the main installation sees itself, not what a Bastion reports of itself.
- **Three kinds of signs, each with an audit event and an alarm:** certain ones, a call that no Bastion makes for example, which
  stand until a person acknowledges them; likely ones; and signs that come through a Bastion from its callers, which never say
  that the Bastion itself behaves oddly.
- **No sign acts by itself.** A call that no Bastion makes is refused; the event is written and the alarm raised, and a person
  disables the Bastion.
- **The limits a Bastion was handed** are watched and not enforced. Their thresholds rest on a measurement of a healthy Bastion.

- **A sign never disables a Bastion by itself:** the main installation refuses the call a sign names, a disable cuts every
  client of the Bastion off, and an administrator disables it on its card.
- **A Bastion's own report is not compared with the main installation's count:** the two differ on a healthy Bastion too, since
  a report arrives later and names what was served, and the main installation judges by its own count. The measurement of a
  healthy Bastion writes the difference down as one number.

## 2026-12-30 · What the decision pipeline decided: rows that need no package

Eleven rows of [the queue](plans/security-fixes-plan.md#the-queue) and three open points of [open.md](open.md) were read against
the code on 2026-12-30. Each holds already or was decided without a change, so nothing is built; he can reverse any of them.

- **Does a remote refuse a model for the size of a small file?** No: not for its configuration, its template or another small
  file. The bound of 4 MiB holds for a manifest alone, no setting raises it, and with SRF-BOUNDSENTENCE-1 the screen names it
  (SRF-OLLKEY-1).
- **The first signing key of a repository** stays in the transaction that creates it (Q-REPO-61160): the repository and its key
  are stored together or not at all, no other change waits for a repository that does not exist yet, and SRF-KEYGENBOUND-1
  bounds how many RSA keys a replica makes at once (SRF-FIRSTKEYTX-1).
- **Does a publish read every member of a zip to its end?** Of a zip's content a publish reads only the members the format needs
  for its facts; a member no format needs is stored unread, so a member that was already damaged when the archive was packed is
  reported by the client that unpacks it, not at the publish. The sentence comes to R-ARCH-028 with SRF-READCHARGE-1
  (SRF-ZIPREADONCE-1).
- **How long storing a large staged file takes, before a replica has stored its first one:** a cautious figure is assumed
  (Q-REPO-731), and the first stored file replaces it. A wrong guess makes another replica fetch a very large file itself; every
  client gets its file either way (SRF-STAGEDSETTLE-1).
- **The key of a nested virtual repository needs no chain of its own:** a member list never names a nested virtual repository
  itself, only the repositories below it, and those carry the whole chain. What a Bastion may keep is asked level by level
  (SRF-NESTEDKEYCHAIN-1).
- **What a Bastion's endpoint keeps of an image's digests** changes with no setting: it is computed from the tags, manifests and
  references a repository stores, a new upstream address removes none of them, and every tag fetched from it raises the revision
  that is part of the key (SRF-REACHKEYSETTINGS-1).
- **A catalogue answer that is being written when its Bastion is disabled** was read whole before its first byte, so nothing is
  read for the Bastion after that. Every later request is refused (R-BAS-133; SRF-CATREVOKEOPEN-1).
- **Whoever runs the storage hears of a stored file whose bytes no longer have their checksum:** the malware check reads a file
  as a download does, so the copy is marked damaged, and the metric, the audit event `system.storage.blob_damaged`, the storage
  page and the list of damaged files show it. Where `storage.download.verify` is off, the scrub reports it within its period
  (SRF-DIGESTTOLD-1).
- **No loop of a link to a scanner ends with the start-up's context:** each runs on a context of its own that only the
  component's stop ends (SRF-SCANNERSTOP-1).
- **`packages.adb` and `packages.adb.asc` of OpenWrt** are no pair in the sense of R-BAS-023, whose rule rests on the main
  installation replacing both halves in one step. An Alpine remote fetches each for itself, with its own period (R-APK-015), and
  a virtual or a local repository has no `.asc` (SRF-APKADBPAIR-1).
- **What the first download of a Terraform provider fetches beside it** is meant and bounded (R-TF-024): the version's
  documentation, in a job of its own and never on the install's path, one request at a time, at most 5,000 pages and 30 minutes
  an attempt (SRF-TFDOCSFILL-1).
- **A provider's documentation that was left in part** is taken up again by the daily task `describe` (Q-TF-116), and a page the
  upstream does not serve leaves the count (Q-TF-117).
- **The mark of a deleted version on a stored file** stands only where the run that deleted the version names the file, so a
  manifest two tags share carries no mark of one of them.
- **The change log's rows are written by one function**, in the last stage before the audit rows and in one order (R-ARCH-018),
  so they come after every lock a first publish takes and wait for none another transaction holds.

## 2026-12-29 · What the decision pipeline decided: the questions that waited for the owner

The questions that were open on the evening of 2026-12-29 went through the [decision pipeline](decision-pipeline.md), grouped by
the code they share. The entries down to the one on the renders and the pipeline say what each got; he can reverse any of them.
What is built stands as a package in [the queue](plans/security-fixes-plan.md#the-order-of-the-follow-ups).

- **Is a clean file refused once its last check has failed?** No where the scanner failed, yes where the stored bytes are at
  fault: a broken scanner would otherwise stop downloads of files that were found clean (SRF-CLEANFAILED-1). As built it holds
  for one such check: the file is checked again a day later, and a second check without a result makes it not checkable
  ([Q-MAL-68190](../spec/malware-scanning.md#q-mal-68190--a-clean-verdict-outlives-one-check-without-a-result)).
- **Does a client's audit name the advisories of versions copied from an upstream?** Yes; the versions the installation
  published itself stay withheld, which is what his rule of 2026-12-02 protects (SRF-AUDITCOPIED-1).
- **The bound of the entries of a Maven package:** the one Go modules have, at once, without a measurement; Cargo's and
  Composer's wait for his contact (SRF-MAVENENTRIES-1).
- **Does a Go remote keep the checksum database's proofs?** Not built: a build whose `go.sum` is complete asks nothing. H-3385
  stays and will name what would narrow it.
- **Does a rule hold a package back for its install scripts?** Not built now: it is a condition of the curation policies he
  parked, which come with a dry run and a waiver, and a version's page shows the fact already.
- **Does a screen list a repository's links?** Yes, a closed section "Shared links" on its page (SRF-LINKSOFREPO-1).
- **Is a name that a person has confirmed asked about again?** Yes, at every enabling, because the upstream may have changed
  since; the lasting form of "this name is ours" is the claim.
- **The line a signing library writes past the log:** nothing is built. It is a fixed text without data, the manual describes
  it, and it goes with the library's release that drops it.
- **Are the two names of an official image one image?** For a remote of Docker Hub alone, never for a virtual repository as a
  whole, so a stored pattern keeps its meaning when a member is added (Q-OCI-29060).
- **May Quader ask a new upstream address for the names of local packages before it is stored?** No, as built: no local name
  goes to a host nobody confirmed (Q-REPO-8380).
- **The bound on what the evaluation adds to a publish (V-4):** it stays. A push counts the round trips, which shows a second
  one at once, and the nightly gates the median; the p99 is written down (SRF-TAILGATES-1).
- **Does GAP-64 wait for the measurement of the image proxy?** No. It was taken on 2027-01-01 with the badge the README of
  Quader shows, and H-2497 is closed.
- **Eight small rows:** closed. A CRAN package with a path too long for its archive waits for a real one; a sync run that ran
  twice may count twice, and the metric says so; a pickle compressed with zstd stays in H-3062; one platform of a gem alone was
  decided before (Q-GEMS-12791); the second probe of Hex errs on the safe side; a claim of every name is a rare act; the count
  of a Conda merge is in the job's log; and a restore into a full Alpine directory ends whole and names the files at the second
  try.
- **Failures seen once** go into one bounded table with the documentation pass, and a second occurrence makes a package of it.

## 2026-12-29 · What the decision pipeline decided: the shadowing check

How a first upload and a configuration change compare local names with an upstream's.

- **How old may a stored index be?** One that is due is renewed before the check says that a name is not served, for all six
  formats in one package, so that no format is weaker than another; between a renewed release and its reading the names read
  before decide (SRF-SHADOWINDEXAGE-1).
- **What does a `403` for a folder say?** With a proof that the folder is not there it settles the folder, without one it stays
  open (SRF-SHADOWFORBIDDEN-1).
- **What does a confirmation cover?** The names in front of what they were shown in front of, and nothing beyond
  (SRF-SHADOWCONFIRMCHANGE-1).
- **Two changes of one virtual repository at the same moment:** checked one after the other, so that the second sees the first
  (SRF-SHADOWTWOCHANGES-1).
- **One question for many names:** the names of a Conda index are kept by its digest; the format contract does not change for it
  (SRF-SHADOWCONFIGBATCH-1).
- **An upstream that refuses one form of an index:** the other form is read (SRF-INDEXFORMREFUSED-1).
- **A list that is replaced while the names are read:** nothing is built; the answer was right at a moment inside the check.
- **A name that was local before the upstream listed it:** nothing is built; the local package keeps its name by design, and
  H-10 says so.
- **Whose share do the check's fetches count toward?** Nobody's: they are the installation's own reads, bounded per remote
  (H-5150).

## 2026-12-29 · What the decision pipeline decided: names, folders and the rules of virtual repositories

What a remote's folders and a repository's patterns mean.

- **Does a Conda remote get such a list?** No: a list a person fills can silently shorten what a first upload is compared with.
- **Do a virtual repository's own patterns apply to its merged lists and its search?** Yes, in the core and for every format
  (SRF-VIRTEXCLUDETERM-1).
- **A claim on one name of an official image:** holds for the Docker Hub member under both names, by one lookup for every reader
  (SRF-SPELLEDCLAIM-1).
- **A Conda lookup that meets a refused folder** goes on with the next (SRF-INDEXFORMREFUSED-1).
- **A merged Alpine index that grows too large** is not foreseen at the upload: a sum there would make one repository depend on
  its neighbours and tell how full they are. The plain index and every package stay served.
- **The names of Composer's filter lists and of a virtual VS Code repository's own extensions:** an accepted limit; they name no
  package a caller may not see through.

## 2026-12-29 · What the decision pipeline decided: remotes, mirrors and upstream addresses

What happens around a fetch and a changed address.

- **Who gets a freed fetch slot?** The request that has waited longest and can run (SRF-SLOTQUEUEORDER-1).
- **A mirror's pass after another address:** begins anew, whole and at once (SRF-PASSROWHELD-1).
- **A part far into a file on another replica:** waits for the running fetch as long as that moves (SRF-PARTFOLLOWS-1), after
  the fetch of a staged file has a pace no client sets (SRF-STAGEDPACE-1).
- **A download that begins between the last byte of a fetch and its commit:** fetches the file itself, as today; waiting would
  trade its first byte for a silence.
- **A mirror restored without its list of folders:** stays enabled and reports the difference (Q-REPO-8300).
- **Is a stored secret bound to its destination?** No: who writes the database is trusted. It is bound to its repository and
  field, and a test keeps its opening at two places.
- **H-4742, a take-over that begins again:** the heading stays; a measured share of the upstream's traffic comes before any
  change.

## 2026-12-29 · What the decision pipeline decided: repository changes, copies and pass-through

The order of locks, and what a copy asks and records.

- **A change of one well-known repository** holds the repository first and reads then (SRF-SINGLEPATHREADLOCK-1); the two orders
  of its locks meet in no state a save allows.
- **Five places that hold a repository's row in share:** all stay; a save may change something under each.
- **Does a copy fetch a version it refuses?** No, it asks the target first (SRF-COPYFETCHORDER-1). A question that is asked for
  a screen is recorded as no refusal; the two records of a copy stay, since each decides by the rights of its time.
- **Which remotes can pass artifacts through?** The seven formats that cannot yet get it; one that cannot do it says why
  (SRF-PASSTHROUGH-1, SRF-PASSTHROUGH-2). A file a format fetches for itself is nobody's download (SRF-OWNFETCHCOUNT-1).
- **What does the metric of the shadowing check count?** Checks, not names; its description says so and nothing alerts on it.
- **Are the rows of deleted versions pruned?** No: they keep a number from coming back with other bytes, which a lock file
  relies on. The question opens again with a measured package of tens of thousands of such rows.
- **First publishes into one repository** share their checks and raise the version last; that is built (Q-REPO-624).

## 2026-12-29 · What the decision pipeline decided: signatures and trust

What is trusted, and what says so.

- **A shipped anchor that was switched off** stays off after a restore (SRF-SHIPPEDOFFREPLAY-1).
- **A signature that found no key** is checked again when a remote with keys attaches it for the first time (with
  SRF-UPSTREAMKEYSRECHECK-1).
- **Switching signing off** withdraws no key; the switch says what it leaves behind (SRF-SIGWORDS-1).
- **A badge after a signature's end date** follows at the next hourly run, which the manual says; gates and lists judge at the
  date itself.
- **H-5029, the default of TLS 1.2:** stays, because 1.3 alone would refuse clients Quader supports.

## 2026-12-29 · What the decision pipeline decided: backup and restore

What a restore and its replay do.

- **Which setting decides after two replays?** The last one journaled (SRF-REPLAYAGAIN-1).
- **An account that was disabled after the backup and is unknown to it** is created disabled, so that its next sign-in makes no
  active one (SRF-LATEACCOUNT-1).
- **How does a restore notice missing or replaced backups?** Each completed backup leaves a record in the journal
  (SRF-BACKUPWITNESS-1).
- **Does an alert watch the oldest recoverable point?** Yes (SRF-RECOVERABLEPOINT-1). After a recovery under the same cluster
  name it fires for a bounded time, on purpose.
- **A credential that is saved again with its old value** replaces nothing and is not journaled (Q-REPO-61150).

## 2026-12-29 · What the decision pipeline decided: the Bastion

What a Bastion learns and shows.

- **A new member of a virtual repository** reaches every Bastion at its next poll (SRF-MEMBERADDEDFEED-1), and so does a rollout
  that narrows the default endpoint (SRF-CONFIGSHAPEFEED-1).
- **A script on a Bastion's page** is shown as the package carries it; an address of the main installation is masked
  (SRF-BASTIONSCRIPTTEXT-1).
- **Which replica uses which token?** The card says it, and the question before **Invalidate** names a replica that has been
  silent since the old one (SRF-TOKENREPLICA-1).
- **A download that would not fit on the disk** is passed through from its first byte instead of being cut (SRF-SPOOLRESERVE-1).

## 2026-12-29 · What the decision pipeline decided: Conda and cached lists

How lists are made, kept and compared.

- **A copy of many versions** writes a package's list once and raises the revision once, right before the commit
  (SRF-CONDACOPYSHARDS-1); the package rows come first in every copy, restore and large removal (SRF-COPYLOCKORDER-1).
- **An index made for one caller** has a pace of its own, lists what that caller may read, and answers `404` for a folder that
  shows nothing (SRF-CONDAMERGEPACE-1).
- **May a list's `ETag` move with a package the caller is not shown?** One rule says when, for every format
  (SRF-VALIDATORRULE-1).
- **The cache of rendered documents** counts the memory a document takes (SRF-RENDITIONWEIGHT-1). It gets no share per
  repository: most of it would stay unused where one large repository is in front of everything.

## 2026-12-29 · What the decision pipeline decided: formats and records

Single questions of single formats.

- **A chart's provenance file under the policy `require`** is fetched and held to the archive's checksum in the index
  (SRF-HELMPROVREQUIRE-1).
- **`info` of a gem whose last version is gone** answers the empty document while the list names it (SRF-GEMEMPTYINFO-1).
- **Who confirmed an upstream's terms** is kept as long as the remote exists; nothing of it is sent (SRF-TERMSEVENTKEEP-1).
- **A mount of an OCI layer** is recorded at its source and not counted, since clients mount as a matter of routine
  (SRF-MOUNTAUDIT-1).
- **An RPM upstream that goes back to older metadata** is followed with a warning, since a faulty release may be taken back
  (SRF-RPMREVISIONBACK-1).
- **The choice Flutter SDK** sets the two folders the SDK reads, editable (SRF-FLUTTERRULES-1).
- **Not built:** RPM's and Alpine's documents kept whole in each replica's memory, since the stored rows answer and outlive a
  restart; `composer search`, which the protocol makes optional (Q-COMPOSER-30); a rule for examples of links in comments; a
  second look at a cut list of an RPM remote, since no replica serves while a restore's replay runs (Q-HA-157). H-5022 stays as
  Q-RPM-217 left it.

## 2026-12-29 · What the decision pipeline decided: malware and image checks

What a check opens, and what it says.

- **A sparse entry larger than the scanner may unpack** is judged by its content: the scanner gets that tar as it is
  (SRF-SPARSECHECK-1). His ceiling of a file inside an archive (Q-MAL-10) is read as one on the bytes of the content; he was
  told and may object.
- **Every kind of archive inside a zip** is not opened: in the survey of 2027-01-01 ten clean archives turned, Go's toolchain
  among them; H-2540 keeps that row (SRF-ZIPMEMBERKINDS-1, closed without a change of the scanner).
- **A model saved by an old joblib** is no find where it names its array files plainly beside it, in an archive as well
  (SRF-OLDJOBLIB-1).
- **The memory limit of `clamd`'s container** follows the scans at a time on a measured figure, or the page says why not
  (SRF-CLAMDMEMSLOTS-1).
- **An image without packages** has no best grade; it says that no packages were
  found (SRF-NOPACKAGES-1).

## 2026-12-29 · What the decision pipeline decided: the renders and the pipeline

Tests and runs.

- **The shift of a first visit's page and the reloads of the render walks:** one package, one helper, one wait
  (SRF-LOADSTILL-1).
- **Is the nightly fuzzing's corpus kept?** No: each night starts from the committed examples, and an input that breaks a reader
  becomes one (Q-ARCH-33440).
- **The chart's Gateway and the drain under load:** nothing is built; the nightly's edge set and the rule of Q-HA-572 hold them.
- **The p99 of a failover (P-13, P-14)** stays asserted in the nightly's set, which no push starts.

## 2026-12-29 · Open questions are decided by the decision pipeline

The owner, in the evening: "Alles was noch offen entschieden werden muss, muss automatisch im Sinne des Produktes entschiedenen
werden." A little later he had the procedure written down as a standing instruction, in the repository. He added that the
architect's part is to be kept small, and that everything else, the building of a verdict included, is the developer's and the
builders' work. The stages, his yardstick for security beside the core functions, what follows a verdict, and what happens when
the work meets a fact the verdict did not consider stand on one page: [decision-pipeline.md](decision-pipeline.md).

The development agent reads it so: it covers open questions only. What he decided or parked stands, and his own acts stay his:
the contact address in the environment, a report to a publisher, the branches on the remote.

## 2026-12-29 · What becomes a row of the queue

The queue of the follow-ups grew faster than it was worked off: over the chains 59 to 66 every landed package brought 2.9 new
rows. The rules put to him: small finds are mended in their package; a package leaves nothing behind; a find from reading alone
needs a failing test first; and, as a further one, only a bug or a security find of medium weight or more becomes a row. The
owner: "Option 2: Kleines wird im Paket mitgefixt. Ein Paket lässt nichts liegen. Ein nur gelesener Fund braucht erst einen
roten Test."

So a small find in a package's own files (words, a test, documentation, hardening) is no row. A shown bug or security find stays
one, whatever its weight, since he did not take the further rule. He was told that the queue may still not empty: by the plan's
estimate 0.6 to 1.2 new rows for each landed package. The rate is counted again after two days and told to him. The rows written
before that evening stay. The rule stands in [rules.md](rules.md#7--pace-nights-and-plan-upkeep), and it narrows
[his word of 2026-12-25](#2026-12-25--everything-found-on-the-way-is-planned-and-built-the-whole-list-first) for what is found
from now on.

## 2026-12-29 · The gaps run ends with the follow-up queue; then the documentation, then W-42

The owner ordered what follows the gaps run: subagents bring all documentation up to date, and closed security findings are
removed from it everywhere, so that it becomes smaller and clearer. "Dokumentation vergangener Zustände erfolgt über Git, nicht
die Doku." After that the W-42 run may be prepared, and the prompt for its start is given to him; it starts on his word alone.

Asked what ends the gaps run, the 100 packages of [its plan](plans/gaps-plan.md) or the queue of the follow-ups too, he
answered: "Auch die Folge-Queue leer, selbstverständlich. Dazu hätte ich aber erstmal gerne eine Zustandsanalyse wieviel Arbeit
da auf uns wartet." He ordered a plan that gathers everything, cuts it into packages and lays the scope open to him. He got it
the same evening; its figures stand in [open.md](open.md#1--next-in-this-order).

## 2026-12-29 · Switching on an Alpine or Conda remote may fetch its package lists before the confirmation

The change that turns such a remote on compares the names held beside it with the registry's lists, and it fetches the lists it
does not have. The options put to him: (a) they are fetched before the confirmation and stay stored, also where the
administrator cancels; (b) they are fetched and thrown away; (c) nothing is asked before the confirmation, and every name is
listed as not checked. The owner: "Option a". That is how it was built, with chain 65
([Q-REPO-8360](../spec/repositories-and-proxy.md#q-repo-8360--a-configuration-change-has-the-directories-of-the-held-names-read-with-the-remotes-stored-settings)).

## 2026-12-29 · A mended test is pushed at once when only a test is red on `main`

The question had stood open since 2026-12-26: chain 38 released nothing because two tests were red, and its content waited for
chain 39. The options put to him: (A) a change of tests alone goes out as a push of its own, so the release does not wait for
the next chain; (B) one push for each chain, as before. The owner: "Option A". It holds only where all four are true: the change
touches test code only; the cause is shown, not assumed; its own checks are green locally; and the release run of the push
before has ended. The rule stands in [rules.md](rules.md#4--push-ci-release).

## 2026-12-29 · A remote does not tell Anaconda that its terms were accepted

The question was whether a remote of Anaconda's channels, whose terms somebody confirmed in Quader, sends Anaconda the header
that says they were accepted (GAP-79b of [the gaps plan](plans/gaps-plan.md)). The options put to him: (1) nothing is sent; (2)
every such remote sends it, and the confirmation is stored with the repository; (3) the same, only where an administrator
switches it on in the remote's advanced settings. The owner: "Option 1 · Nichts senden". Nothing is built, and
[H-4048](../spec/formats/conda.md#h-4048--anacondas-acceptance-header-does-not-reach-anaconda-through-a-remote) stays with that
said. If Anaconda comes to require the header, (3) is what is built. The pages say so with chain 64 (Q-CONDA-60830).

## 2026-12-27 · Every view is released until 2027-01-04

The renders of two packages waited for his look (GAP-100 and SRF-ANCHOREXPIRY-1). The owner: "Alle UI-Ansichten freigeben bis
4.1. Bitte selbstständig arbeiten." Until 2027-01-04 no view waits for him, whatever package it belongs to. It is still rendered
and looked at by the development agent before it lands (hard rule 11 of [rules.md](rules.md#2--hard-rules)). After that day the
rule before holds again ([rules.md](rules.md#5--decisions-and-the-owners-answers)).

## 2026-12-27 · A Docker Hub remote without an account starts with a limit for callers who are not signed in

The second part of GAP-46 was built and held back, since he had decided on 2026-11-19 that a remote's ceilings are unset by
default. The options put to him: (a) it lands as built; (b) his earlier decision stands for this remote too; (c) no default, and
the form offers the value as a one-click choice. The owner: "Option a". The value stands in the field, can be changed or
emptied, and goes when the remote gets an account
([Q-LIM-17251](../spec/usage-and-limits.md#q-lim-17251--a-docker-hub-remote-without-an-account-starts-with-an-anonymous-ceiling)).
It landed with chain 50.

## 2026-12-26 · The expiry of a trust anchor shows the state of its set

He asked whether the shipped trust anchors on his installation are right, since two of them read as expired. They are: the
column **Expires** showed the first expiry of a set of several keys or certificates, of which at least one is valid; the expired
ones are kept to judge older signatures. The owner: "Spalte zeigt den Zustand des Satzes, bitte bauen". While one member is
valid, the column shows the next expiry among the valid ones without the warning colour, and a small line says how many have
expired and that they are kept for older signatures. The warning stands only where every member has expired. Not taken: also
each member with its own date behind the row, and an explanation in the manual alone. It landed with chain 50 as
SRF-ANCHOREXPIRY-1 of [the fix run](plans/security-fixes-plan.md).

## 2026-12-26 · The option of a state backend in Quader leaves the specification

Open since 2026-12-19: whether the option not taken in
[Q-TF-19](../spec/formats/terraform.md#q-tf-19--the-provisioning-pipeline-keeps-its-state-in-an-s3-bucket-beside-quader), a
state backend in Quader, stays there as the record of why there is none. The development agent recommended to keep it. The
owner: "Raus". The row left the table with chain 36 (SRF-TF19ROW-1), and the specification names no state backend in Quader any
more.

## 2026-12-26 · No signing identity with an RSA key on his installation

Open since 2026-12-23: whether his installation holds a signing identity with an RSA key that was made in the web interface.
Such an identity stays listed and signs nothing since v0.401.0
([Q-SIG-2201](../spec/signatures.md#q-sig-2201--a-stored-identity-with-an-rsa-key-is-not-carried-over)). The owner, who alone
reads that page: "Nein, keine RSA-Identität". Nothing of his installation is touched, and nothing is to be done.

## 2026-12-26 · A tag of sha and a hash is a commit tag

A tag wholly of hex digits is a commit tag
([Q-OCI-356](../spec/formats/oci.md#q-oci-356--a-tag-that-is-a-hash-is-a-commit-tag-a-detail-never-a-name)); one of the form
`sha-<hex>`, which a common pipeline action writes by default, counted as a name and led an image's page. The owner: "Ja, genau
`sha-<hex>`". A tag of `sha-` followed by 7 to 64 hex digits is a commit tag: it stands behind the row "Commit tags", is never a
name and never Latest. Not taken: every word that ends in a dash and a hash, which would hide names a person chose. It landed
with chain 36 as SRF-SHATAGS-1; the cleanup lists name such a tag without its hash too.

## 2026-12-26 · The renders of a Debian package's scripts and of an image's page are released

He saw the renders of GAP-98 (the note in the head of a Debian version's page, and the text of its scripts in the details) and
of SRF-COMMITTAGORDER-1 (the images a tag names first, the builds of commit tags behind one row). The owner: "freigegeben." Both
landed with chain 36 as he saw them.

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
days. It landed with chain 36 as SRF-RENOVATEPAIRS-1; the sets, their counts and the case the count does not catch stand in
[releasing.md](../developer/releasing.md#pins-that-belong-together), the options in
[ADR-130](../decisions.md#adr-130--the-organisations-ci-and-release-standard).

## 2026-12-26 · Named tags stand first on a package's page

Open since 2026-12-19
([Q-UI-2395](../spec/api-and-ui.md#q-ui-2395--an-images-commit-tags-stand-behind-a-button-or-a-disclosure-and-a-thing-they-alone-name-reads-commit-tag)):
whether a build that only a commit tag names may stand above an older version with a name. The owner: "option b". The versions a
name names stand first. Builds that only a commit tag names stand below them behind one row "Commit tags" with their count, as
the tab Upstream has it; an image of commit tags alone lists them directly. It landed with chain 36 as SRF-COMMITTAGORDER-1,
after he had [seen the renders](#2026-12-26--the-renders-of-a-debian-packages-scripts-and-of-an-images-page-are-released).

## 2026-12-26 · A generic remote without a gate fetches no signature files by itself

The deciding agent had recommended it for GAP-14, and it was put to the owner: "option a". Without a signature gate nothing
judges such files, and every stored file would cost further requests to its upstream. So it stands as it was built
([Q-GENERIC-3801](../spec/formats/generic.md#q-generic-3801--a-gate-asks-for-the-signature-files-beside-a-file)), and it is his
decision now.

## 2026-12-26 · Four builders stay

Asked on 2026-12-24 whether up to six builders may work at once. He was shown the planner's calculation, 95 hours with four
builders and 82 with five, and the recommendation of five. The owner: "VIER BUILDER". At most four work at once and the lander's
gate counts as one of them, as [rules.md](rules.md#2--hard-rules), rule 10, has it. The question is not put again.

## 2026-12-26 · Four of the parked gaps are built, three stay parked

The question of [the gaps plan](plans/gaps-plan.md#questions-for-the-owner), whether item 9 pulls any of the parked items, was
put to him one item at a time. It is answered whole.

- **H-2170, a Debian package's maintainer scripts:** "Hinweis oben und Text in den Details, bitte bauen: option a". A note in
  the head of the version's page says which scripts the package runs as root, and the details show their text. GAP-98, landed
  with chain 36 after he had [seen the
  renders](#2026-12-26--the-renders-of-a-debian-packages-scripts-and-of-an-images-page-are-released).
- **H-891, the shared documentation fragments of an Ansible collection:** "option b". The fragments of the collections the
  installation holds are merged and the others named; no text of `ansible.builtin` is shipped in Quader. GAP-99, landed with
  chain 37.
- **H-2120 and H-2141, the facts of an Ansible role:** "option a", against the recommendation to leave them parked. The page of
  a role shows its minimum Ansible version, its platforms, its licence and its entry points. GAP-100, landed with chain 50.
- **H-2183, the checks of Galaxy's own import:** "option c". They are not built, and it stays parked.
- **H-35, a cached NuGet package against a digest of its upstream's catalogue:** "option b". The repository signature Quader
  verifies (R-SIG-029) and the signature gate stand for it, and it stays parked.
- **H-22, a second person for a change of permissions:** "option c". Every change stays in the audit log in its own transaction,
  and it stays parked.

## 2026-12-26 · A contact address may go with every measurement at a public registry

Asked on 2026-12-25, since the public registries of Cargo, Composer and Maven ask automated clients for a contact address and
none had been sent. The owner: "Option A", with a contact address of the owner's company. Asked then whether that holds for
these hosts only or for every measurement of the kind: "option a", for every one.

So a measurement at a public registry or mirror may send the address. It is a few read requests that the package's brief names,
and never an install. The address stands in no file of the repository. What waited for it goes on: the bounds of the three
formats (SRF-ENTRIESMEASURE-1), GAP-18a, GAP-21b, and the bound on the text of a maintainer script in GAP-98; the last three
have landed.

## 2026-12-25 · The pages say which client logins work at a Bastion

Decided by the deciding agent, not by him, and his to reverse. It follows his recorded rule that a Bastion starts no login and
opens no browser flow (R-BAS-003). It was built on 2026-12-26 as SRF-BASTIONLOGIN-1 and landed with chain 36.

- **A Bastion passes no start of a login on**
  ([Q-BAS-5950](../spec/bastion.md#q-bas-5950--a-bastion-passes-no-start-of-a-login-on)). The approval is a page of the main
  installation, which a person outside cannot reach. The manual lists which logins work there, because they hand over a token,
  and what to do in the place of the others.
- **A refused login gets the sentence of every refused write**
  ([Q-BAS-5951](../spec/bastion.md#q-bas-5951--a-refused-login-gets-the-sentence-of-every-refused-write)). A sentence of its own
  would need a new member of the Bastion's interface for the routes of one family of clients.

## 2026-12-25 · The 88 packages of the gaps plan belong to the current fix run

At 17:19 the owner wrote "Alles bis W42 freigegeben" ([below](#2026-12-25--everything-until-the-start-of-w-42-is-released)).
The development agent read that as the list of the follow-ups only. It told him that the 88 packages of
[gaps-plan.md](plans/gaps-plan.md) stay outside, because of his rule of 2026-12-21 that each is discussed with him on its own
("Aber nicht jetzt"), and that one sentence of his would release them. At 17:24 he asked: "Was ist das: 88 Pakete des
Gaps-Plans", and got the plan's numbers. At about 17:30 he answered: "Ist hiermit teil der aktuellen Session. Plan das also in
den aktuellen fix lauf mit ein. Wir wollen uns die ganze nächste Woche um die Fixes kümmern."

So the 88 packages are released into the current fix run and are planned into [its
order](plans/security-fixes-plan.md#the-order-of-the-follow-ups); a planner took the count of the open gaps again on `main` the
same day ([the result](plans/gaps-plan.md#read-against-main-on-2026-12-25)). This word replaces his rule of 2026-12-21: no
package waits for a discussion of its own. What only he can decide, the parked OWNER rows and the plan's question for him, is
still put to him, one at a time (answered since, [above](#2026-12-26--four-of-the-parked-gaps-are-built-three-stay-parked)).
What a package changes is shown to him as the finds on the way are. At most four builders work at once, as before, and W-42
stays postponed.

## 2026-12-25 · Civitai as a source of models: planned, and three answers

The owner: "Bitte den Support von AI-Modellen von civitai.com und civitai.red einplanen". The plan is written:
[civitai-plan.md](plans/civitai-plan.md). It recommends one format with remotes only. The two sites are one service, so they are
two one-click upstreams of that format. The development agent's default, until he says otherwise: it is built after the current
fix run, the packages of the gaps plan included.

Its three questions were put to him one at a time. The terms of the sites: "Option A", both are one-click choices, with a note
on the terms and a confirmation when the remote is created, and a new version of the terms asks again. The content level a new
remote starts with: "Option a", PG-13 for civitai.com and no bound for civitai.red, a value in the field that can be changed.
The classes: "a", a remote alone. The class virtual is not built; it can follow later without a rebuild.

## 2026-12-25 · Everything until the start of W-42 is released

After the notes on the state of that afternoon, the owner: "Alles bis W42 freigegeben". The development agent reads it so:
everything shown to him so far and everything of [the list of the
follow-ups](plans/security-fixes-plan.md#the-order-of-the-follow-ups) is released, screens included, and what he was told with
"it stands until he objects" stands. That covers 1,000 active repositories per project, the memory limit of 2Gi of the role
`api`, the readiness threshold of 2 and the migration that removes files with a path longer than 2,048 bytes. It does not start
W-42 and does not change how many builders work at once. The packages of [gaps-plan.md](plans/gaps-plan.md) were not read into
it; he released them himself a little later
([above](#2026-12-25--the-88-packages-of-the-gaps-plan-belong-to-the-current-fix-run)).

## 2026-12-25 · Everything found on the way is planned and built, the whole list first

When the list of the security review was through, the owner: "Ich will das du alles fertig baust, auch was du jetzt unterwegs
noch gefunden hast.", and a little later: "Okay, dann bitte alles was du unterwegs gefunden hast einplanen und umsetzen." So
every row a builder, a decider or a landing reported is planned and built; a row that needs a choice goes to the deciding agent
first, and only what nobody but him can answer is asked. The order stands in [the
plan](plans/security-fixes-plan.md#the-order-of-the-follow-ups). Nothing else starts before the list is through: "B, wir machen
erstmal die anderen Restliste fertig." The packages of [gaps-plan.md](plans/gaps-plan.md) were not part of it at first; since
the evening of the same day they are ([above](#2026-12-25--the-88-packages-of-the-gaps-plan-belong-to-the-current-fix-run)).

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
machines is read as holding for the time of the development, so nothing was left running.

## 2026-12-24 · The screens of the security fixes land without his look

Three packages of the security fixes waited for his look at their screens. The owner: "Alles freigegeben, jetzt und in Zukunft
für das Security Audit. Bitte alle was du unterwegs findest bearbeiten aber auch präsentieren. Wenn ich Frage was seit dem
letzten Mal passiert ist, erklären was aus der Liste und was an Findings "unterwegs" bearbeitet wurde." So a UI change of a
package of [the plan](plans/security-fixes-plan.md) lands without waiting for him; it is still rendered and looked at by the
development agent (hard rule 11). What a builder or a landing finds on the way is worked on without asking and shown to him, and
an answer on the state says what of the report's list was fixed and what beside it. It covers the security fixes, not other UI
work.

## 2026-12-24 · Microsoft updates (W-42): the result recorded, the build after the security fixes

Given the result of the proof P0 with three options, the owner: "Ergebnis in den Plan, W-42 bleibt geparkt, danach setzen wir es
um. Bitte alle Testergebnisse sauber dokumentieren", and he ordered a build plan. So the result is recorded in full
([w42-p0-results.md](plans/w42-p0-results.md)), W-42 stays parked while the security fixes run, and it is built after them by
[its plan](plans/w42-plan.md). The plan's three questions for him ([its section J](plans/w42-plan.md#j-decisions-for-the-owner))
were answered on 2026-12-25 ([above](#2026-12-25--microsoft-updates-w-42-the-three-answers-the-start-postponed-without-a-date)).
This ends the state of 2026-12-02 ([below](#2026-12-02--microsoft-updates-for-isolated-windows-servers-w-42-parked)), in which
the build waited for his word.

## 2026-12-24 · The way from a finished package to the push stays as it is

He had ordered proposals for more builders at a time and a shorter way to the push, with their effects explained and nothing
built. They were worked out from measurements of the last chains and shown to him. The owner: "Wir lassen erstmal alles wie es
ist." The lander's gate, the lander's steps, the builders' own gates and the cap of four builders stay.

## 2026-12-23 · The security review: collected first, then the four High

The owner's words of the day, in their order. "Jetzt also erstmal alles Sammeln ohne direkt zu fixen.": the review collects and
fixes nothing. "Du kannst nun kompllet parallel arbeiten.": the rule of 2026-12-18 of one reviewer at a time ends. "NEIN STOP!!!!
Kannst von Vorne anfangen.": the review starts again from module 1 on the model and effort he named, so every module is read at
one state of the code ([SECURITY_REPORT.md](SECURITY_REPORT.md)). Asked after the report when the findings are fixed, with the
options the four High now, everything in one run, or later: "Ja, direkt mit den 4 high beginnen.", with builders at effort xhigh
on the model he named, "Gerne auch als seperate agents wenn passend". One of the four, SR-002, is the hardening #29 he parked on
2026-12-06 ([H-46](../spec/backup-and-restore.md#h-46--backup-integrity-is-not-authenticated)); the development agent reads his word
as pulling it, and told him so. "Lass uns gleich die nächsten Finding-fixes planen": the Medium findings are planned
([plans/security-fixes-plan.md](plans/security-fixes-plan.md)). Asked when its queue starts, with the options now, after the four
High, or after his reordering: "Option A", every builder of the queue at effort high on the model he named. For the Low and Info
findings no package takes he has said nothing.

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

## 2026-12-21 · The night's questions answered; item 9's planning starts

Asked one at a time on the morning of 2026-12-21, each with options and a recommendation, the owner chose:

- **NuGet, H-4475** (whether §3 of nuget.org's terms covers a repository that serves its packages): "Option B": nobody writes to
  support@nuget.org; H-4475 stays a documented gap on its page.
- **Conda's upload**: "Option A": the success sentence keeps the build string (`h1234567_0`).
- **BLOB-WHY**: "Option A": a package finds out what a client gets for a blob whose stored copies are all damaged; the answer says
  why in the format's own error form with the request ID, and a remote fetches the blob again from its upstream instead of failing
  ([open.md](open.md#1--next-in-this-order), item 4).
- **CRAN's search order**: "Option A": after the exact name, byte order stays, as Conda's and RPM's.

His other answers of the morning stand in the spec and the plans they decide (H-4480 in Q-CUR-325, the switcher in Q-UI-2495, VS Code
and the local extension's signature in [vsx-plan.md](plans/vsx-plan.md), Hex's organisations in [hex-plan.md](plans/hex-plan.md)).

Then: "Starte die Planung für die H-Lücken" (item 9), and: "Das Ergebnis der H-Lücken muss unbedingt in einer seperaten Datei
dokumentiert werden, damit es in einer seperaten Session weiter bearbeitet weren kann." The plan is its own file,
`plans/gaps-plan.md`, with one triage file per group, written so that a session that has not seen this one continues from it. And:
"SIG-WORDS mit einplanen" (a file with only a registry's signature never reads "no signature" above it). And of the security review's
report on the branch `security-review`: it moves to main unedited and is worked in a run of its own later; the branch is deleted.

Once the plan stood (89 packages, one question): "Punkt 9: Jede der 89 Lücken muss mit mir leider einzeln besprochen werden.
Aber nicht jetzt. Bitte dokumentiere alles und fahre mit deinen anderen Aufgaben fort." Every package of
[gaps-plan.md](plans/gaps-plan.md) was to be put to him on its own, when he asks for it, and built only on his word on it. His
word of 2026-12-25 replaces this ([above](#2026-12-25--the-88-packages-of-the-gaps-plan-belong-to-the-current-fix-run)).

## 2026-12-20 · The next formats: CRAN, editor extensions, Hex; and four small items

Asked which registries to plan next, the development agent recommended CRAN first (R packages, an index in the Debian control format
Quader reads already), then editor extensions (remote only, with Open VSX as the upstream: the Visual Studio Marketplace's terms allow its
offerings only in Microsoft's products, and whether an unmodified VS Code can be pointed at Quader is to be settled first), then Hex, Nix
later, Swift and agent skills waiting, CocoaPods and Bower not at all. The owner: "CRAN, Editor-Erweiterungen und Hex so einplanen".
They are built after Conan and after the open `H-…` gaps (item 9), in that order; each gets its own planner now.

Then, of the four points that waited for his word: "Auch Punkt 2,3 und 4 einplanen". That is: (2) apk and Conda get the **Upload**
button on the page their upload API already offers; (3) the project switcher drops its visibility icon so a name of about 20 characters
fits (option (a) of 2026-12-19), and then, asked which icon: "Das Symbol in der Seitenleiste bleibt, solange ich das nicht visuell
bestätigen kann." So the icon stays until he has seen renders with and without it; (4) Renovate proposes Syft and Grype on any day, as it does the release image's base; the remote branches
whose work is on main are deleted; the 32 unused render uploads of the forms' comparison page are deleted.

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

The owner: "Folgende Formate die ich in der README.md gesehen habe, habe ich nicht vor zu unterstützen. Sie sollen bitte aus unseren
docs entfernt werden:
* Terraform state backend
* Version-control archives
* Git LFS"

The three left the README, the format catalog (`git-lfs.md` and `vcs.md` whole, the state backend's entries of `terraform.md`, the
source-control operations of the content API, every list that named them), the spec's catalog coverage, the manual, the roadmap and
FULL.md; the Terraform registry, Quader's provider and a user's own state, Hugging Face's LFS and Xet, and every other format's use of
a version-control host stayed. Built by DOCS-DROP.

## 2026-12-18 · The next formats: NuGet v2, Composer, RubyGems, sbt

The owner: "Wir können morgen leider noch nicht an den Security-Tickets arbeiten. Das machen wir nächste Woche. Wir werden deshlab
erstmal noch ein paar Formate einplanen." He proposed NuGet v2 (Chocolatey, PowerShell), Gradle/Ivy/sbt, PHP Composer and Swift. The
development agent recommended NuGet v2 first (the smallest step: the `.nupkg`, the storage and the NuGet format are built; it opens the
PowerShell Gallery and Chocolatey's community repository), Composer, sbt alone of the third (Gradle is served by the Maven format and
its e2e set already; sbt's base-version snapshots are refused, maven.md H-3412; Ivy layouts, H-3413, are rare today) and RubyGems in
Swift's place (Swift's registry protocol has no central public registry to proxy; packages come from Git). His answer: "Ich folge
deiner Empfehlung und nehmen RubyGems in den Plan". Order: NuGet v2, Composer, RubyGems, sbt; Ivy and Swift later. Item 9, the open
gaps, moves to next week.

## 2026-12-18 · The three Helm registries taken out are removed; the retire mechanism stays

The owner, at the rows **No longer offered** of `upstream/argo`, `upstream/grafana` and `upstream/jetstack` on his installation: "Helm repos
"no longer offered" sollen verschwinden. Wir arbeiten gerade mitten in der BETA Phase die Eckpunkte der Applikation ab, wenn ich sage,
diese sollen gelöscht werden, meine ich nicht "bau es so dass man es sieht was mal funktionierte, aber nun nicht mehr funktioniert". Ich
meine damit DU SOLLST RESTLOS AUSBAUEN / LÖSCHEN!!!" When the development agent set out to remove the whole retire mechanism: "NEIN, DU
SOLLST DAS AUSBAUEN WAS ICH DIR GESAGT HABE UND NICHT NOCH FEATURES DIE DU SCHON GEBAUT HAST UND WIR IN DER ZUKUNFT VIELLEICHT WIEDER
BRAUCHEN !!! … NUR DIE HELM REPOS". The three repositories go from every installation with their traces in spec, manual and tests;
R-REPO-067 step 5 (retire, tombstone, purge), R-REPO-071, R-UI-187 and R-UI-190 stay. Built by HELM-GONE. The rule it gives is in
[rules.md](rules.md#5--decisions-and-the-owners-answers).

## 2026-12-17 · Helm keeps one upstream preset, Prometheus Community

The owner, looking at the upstream registries: "Helm Defaults in den Upstreams sind nicht richtig sinnvoll. Davon gibt es einfach zu
viele und keiner davon ist richtig führend. Oder vielleicht nur kube-prometheus, der ist wirklich stark verbreitet". Offered (a) Prometheus
Community alone, still the default, or (b) no Helm preset at all, he answered "A". Jetstack, Argo and Grafana are no longer declared; the
reconcile of R-REPO-067 retires their preset repositories on an installation that holds them. Built by HELM-PRESET
([helm.md](../spec/formats/helm.md) Q-HELM-17), landing with the next chain.

## 2026-12-17 · Two gaps of the Cargo remote now; every other gap later, as one effort after the new registries

The owner, asked how many gaps are open besides those the format planners and builders found: "Alle gefundenen Lücken schließen.
Wieviele Lücken sind sonst noch offen?", and on the answer (1177 open `H-…` headings on the spec and security pages, 958 of them
live, 75 numbered H-4000 and above): "Die beiden aufgeführten Lücken schließen. Alle anderen Lücken machen wir ein andermal. Da
müssen wir einmal dediziert herangehen. Schreibe das auf als nächstes Thema nach unseren aktuellen neuen Registries."
The two are H-4109 (one index line of the upstream that Quader cannot read makes the whole crate unreadable through a Cargo remote)
and H-4116 (a crate with `-` or `_` in its name that the upstream deletes is not marked as gone), closed in CARGO-6
([cargo-plan.md](plans/cargo-plan.md)). Every other gap is the next topic after the RPM, Alpine, Conda and Cargo registries
([open.md](open.md#1--next-in-this-order), item 9).

Confirmed on 2026-12-18, when the development agent asked whether item 9 follows in the same session: "Offene Lücken wie Punkt 9 sind
nicht teil dieser Session" and "Also wir machen alle Features und Fixes fertig die sich auf die aktuellen Registries beziehen. Der
große Rundumschlag über alle offenen H-Tickets ist aber nicht Teil dieser Session." The gaps the format builders find, those of the
four new formats included, wait for item 9; a gap is closed in the session only where it is the defect a package of these formats was
started for. This entry answers the question; it is not asked again.

## 2026-12-16 late evening · The decided queue to its end, then stop and a morning report

The owner, about 22:40, asked what is open for the night and offered (a) stopping after LO-103, (b) a small sweep of open.md §2's
newer rests, (c) something new: "Nach LO-103 aufhören, Morgenbericht vorbereiten".

- What is built or decided lands: LO-153, AG-12, LO-154, V-4's leg, the runner image; then LO-103's measurements on a quiet host.
- No new package fills a free slot. After the measurements the work stops, the morning report is written and the night's check-in
  ends.

The owner, a little later: "Wenn alle geplanten Aufgaben abgeschlossen sind, startest du bitte manuell den nightly und begleitest
ihn". So once the queue above has landed, the nightly (HA and Performance, every leg) is dispatched by hand and followed to its end; a
red leg is worked as any red CI is, its fix shown by a dispatch of that leg alone; the morning report comes after.

## 2026-12-16 · Firefox's and WebKit's libraries in the runner image; nothing waits for a nightly

The owner, on the question whether the runner image `guidedtraffic/actions-runner` should carry the system libraries of Firefox and
WebKit: "Ja, Firefox- und WebKit-Libs ins Runner-Image aufnehmen". The fixture job of Test and Release 49849598060 had failed on an
Ubuntu mirror in the middle of its sync, because the image carried Chromium's libraries only and the job installs all three engines'
from the archive on every run. Done in `guided-traffic/container-images` feefd54 (45 packages, Playwright 1.64's list for Ubuntu
24.04); the scale sets of `flux-runner` move to the new tag once no long leg runs. `.github/scripts/playwright-install.sh` keeps its
retry after 60 s as the fallback for a library the image lacks.

The owner, the same day: "Wir warten in der aktuellen Projektphase nicht auf den nightly. Auf einen roten nigtly wird reagiert, wir
fixen ihn, aber wir haben keine Zeit auf einen Mega Ci Lauf zu warten der 6 Stunden braucht." Recorded in
[rules.md](rules.md#4--push-ci-release) beside his words of 2026-12-12: a fix of a red leg is shown by a dispatch of that leg alone.

## 2026-12-16 · The assistant: usage per user, who may use it, anonymous users, the view it answers in

The owner: "Mir sind noch Dinge zum Agent eingefallen.
- ein Admin muss die Usage pro User (token in / out) nachvollziehen können.
- es muss möglich sein den Agent Chat für alle User freizugeben oder zu sperren und mit white/black-lists für spezifische User zu
  konkretisieren
- es müssen auch anonyme user freigegeben oder gesperrt werden können, damit sie sich beim einrichten von public repos unterstützen
  lassen können
- der Agent muss wissen wohin der Nutzer gerade Navigiert hat und muss daduech in der Lage seine eine Nutzerfrage im aktuellen
  Kontext zu beantworten"

What the branches of AG-7 and AG-8 hold today, and what follows (packages AG-10 and AG-11 of
[agent-plan.md](plans/agent-plan.md)); the details below are decided by the development agent and stand until the owner objects:

- **Usage per user:** `agent_usage` counts one sum of tokens per user and day and deletes a user's earlier days. It counts prompt and
  completion tokens apart, keeps the days for a retention of the setting (90 days `# default (proposed)`), and an administrator reads
  it per user and period in the admin area and through the API (anonymous callers as one row).
- **Who may use the chat:** a switch for every signed-in user (on by default once an endpoint is set), an allow list and a deny list of
  users and groups; with the switch on the deny list takes users out, with it off the allow list lets users in; a user on both lists is
  denied.
- **Anonymous users:** a switch of their own, off by default. An anonymous turn reads with an anonymous reader's rights (public
  content only), prepares nothing that needs a sign-in, and has its own limits: per client address and one shared daily budget of
  tokens for all anonymous callers, both in the setting.
- **The view it answers in:** each turn's view (the page, the project, repository or package it shows, the open dialog and form) is in
  the model's context of that turn without a tool call, with the pages the user opened since the previous turn; `ui_state` stays for
  the open form's values.

## 2026-12-16 night · The tokens are reset; four builders again

The owner, about 02:20: "Okay, unsere Tokens wurden zurückgesetzt. Die Arbeit kann somit beginnen."

- From then four builders at a time: the leftover packages of [leftover-plan.md](plans/leftover-plan.md) first (data and security
  first), the agent harness of [agent-plan.md](plans/agent-plan.md) after them, AG-1 and AG-2 first.
- What a builder reports as seen and not changed is reworked at once (2026-11-21); a reworking builder holds its slot.

## 2026-12-15 late evening · Fewer tokens until 03:00, the nightly first; then four builders, the leftovers before the agent harness

The owner, about 22:30: "Wir müssen bis 3Uhr etwas sparsamer mit tokens sein. Ich denke, wir lassen jetzt die builder zuende laufen und
gehen danach auf die Durchführung des nightly. Ab 3Uhr sind dann alle arbeiten mit 4 buildern freigegeben, sowohl die restarbeiten als
auch danach der ui harness." And on the check-ins: "Wenn du halbstündlich laufen würdest zahlen ich erheblich mehr für cold caches.
Bitte immer halbstündlich".

- Until 03:00 Europe/Berlin no builder starts; the running ones finish, their work lands, then the nightly is dispatched and followed.
- From 03:00 four builders again: the leftover packages first, the agent harness ([agent-plan.md](plans/agent-plan.md)) after them.
- The development agent's check-ins run every half hour, also while tokens are saved: a longer gap lets the cache go cold, which costs
  more than the check. Tokens are saved inside a check.

## 2026-12-15 evening · The open builders, then the nightly; the agent harness from 03:00

The owner, starting the night's run: "Bitte kümmere dich nun um die verbleibenden Aufgaben aus docs/projektplan/plans/leftover-plan.md
Die Agent Harness aus Quader ist noch nicht Teil der Aufgabe. Bitte setze zunächst die noch offenen Builder um und beginne danach mit
der nightly Aufgabe. Ab 3 Uhr Nachts (Europe/Berlin) ist dann auch die Agent Harness zur Umsetzung freigegeben."

- The leftover plan's build packages go first, in the plan's
  order: data and security, correctness, CI and tests, screens, the documentation last. Small packages of one area go to one builder
  together. Four builders at a time: his "Geh auf 4 builder" of the same evening replaced the morning's "2 builder bitte".
- Then the nightly task of the morning's instruction (the entry below): once every push is released and no run is queued or running,
  the development agent dispatches `performance.yml`, follows it and works its red legs; the packages that read a nightly (LO-11,
  LO-57, LO-101) read that run.
- From 03:00 Europe/Berlin on 2026-12-16 the agent harness ([agent-plan.md](plans/agent-plan.md), open.md §1 item 6) may be built.

## 2026-12-15 · The leftover sweep and its answers

His instructions of the day: "Bitte nachdem alle pushen als Release gelandet sind und die ci des Projektes ohne Aufgaben ist, den
nightly selbstständig starten und begleiten" (the development agent dispatches `performance.yml` once the last push is released and no
run is queued or running, and works its red legs; the run of 2026-12-15 is 49520075384, on v0.307.3); "Was ist mit den bewusst offen
gelassenen Punkten? Wir sollten diese angehen und abschließen." (every point left, accepted or not run is closed in code, by a
measurement, by his answer, or named as his act or an external wait: [leftover-plan.md](plans/leftover-plan.md), open.md §1 item 8);
"2 builder bitte" (at most two builders at a time; four since his "Geh auf 4 builder" of the same evening, the entry above).

Two rules he stated while answering, which hold beyond their question:

- **Insecure infrastructure on the user's side is not Quader's problem** (on H-3655): "Wir kümmern uns nicht um Probleme die entstehen
  weil Nutzer unsicher Infrastruktur aufbauen. Ein Host bei dem sich mehrere User einen User teilen. Oder ein Host mit einem Admin der
  jedes gespeicherte Secret der User auf dem Host lesen darf ist nicht unser Problem!" A gap whose only cause is a shared account or an
  administrator of the client's machine who reads its users' secrets is accepted, not built against.
- **No client is sent outside Quader** (on H-2963): "Das darf natürlich gar nicht passieren. Damit terraform modules remote als nicht
  fertig umgesetzt. Unter keinen Umständen wird ein Client an einen Remote außerhalb von Quader weitergeleitet. Ein Download eines
  Terraform modules muss durch Quader-interne Daten abgedeckt werden." No answer of a remote, a virtual repository or a Bastion names an
  address outside Quader for an artifact's bytes. LO-110 builds it for Terraform modules; a search of every format found three more
  cases (LO-120 to LO-122). His answers to that search's four questions read the rule: bytes passed through without being stored are
  allowed, since the client talks only to Quader; a local repository's setup keeps the client's other sources, and its guide names the
  project's virtual repository for everything else; an address an author wrote into a package's own content stays the author's.

The questions, one at a time, each with its options and the recommendation:

| Question | His answer | What follows |
|---|---|---|
| H-3698: a remote's screens show a yank, deprecation or unlisting as last filled | "(b) Ansicht lädt nach" | LO-63: a view of a stale page refills it in the background and shows the new state in place |
| Bytes passed through without being stored (generic `storeArtifacts: false`, the Go checksum database's relay) | "(a) Erlaubt" | as built |
| After LO-110, his question "Wieso können wir das nicht supporten? Können wir ein über ssh ausgeliefertes module nicht über https ausliefern?": which module sources a Terraform remote fetches itself | "SSH + S3 + GCS (Empfohlen)", then "Wieso können wir keine hg:: oder http Links mit Zugangsdaten verarbeiten?" | LO-112 fetches all of them; only a local path, an hg server without archives and a failed fetch stay refused |
| Q-TF-101: whether a module version Quader never stored, whose source cannot be fetched, stays in the remote's version list | "(a) Zeigen wie Registry", after his question whether versions the upstream removed are offered (they are, once stored: Q-TF-99) | as built: the list is the registry's, the download answers `502` with the reason |

## 2026-12-14 · A restored copy keeps the source's tokens; the release job stays self-hosted; a Bastion's sizing for Hugging Face

Three questions of the sweep (open.md §1 item 7), answered by the owner the same evening, one at a time:

| Question | His answer | What follows |
|---|---|---|
| What a copy restored from a backup does with the source's Quader tokens ([H-2883](../security/backup-and-restore.md#h-2883--a-copy-restored-from-a-backup-accepts-the-originals-quader-tokens)): end them, keep them, or decide by the base URL | "Option b": keep them, always | no change of the product; the gap stays as the accepted rest of a copy the source's callers reach; SW-22 writes the decision into the backup spec and the manual |
| Where Semantic Release runs: self-hosted (half of a release's time is waiting for a runner), on a GitHub-hosted runner, or a reserved self-hosted runner | "A": it stays self-hosted | nothing changes |
| What a Bastion keeps of a large Hugging Face file ([H-3649](../security/bastion.md#h-3649--a-xet-read-file-above-the-bastions-largest-object-is-read-from-the-main-installation-for-every-xorb)): a sizing note, a lower Xet threshold, or a cache by xorb | "Option a": a sizing note; the defaults stay | SW-22: the chart's values and the manual say which three values to raise for models, Xet-read files included |

## 2026-12-14 · The agent harness, worked out for the next session

The owner asked to be interviewed about an agent harness for Quader and quader-docs and to agree the approach before anything is
built ("Ich möchte aber dass du mich bezüglich dieses Vorhabens interviews und wir das Vorgehen absprechen"). His thirteen answers of
2026-12-14, verbatim, and the plan they decide are in [agent-plan.md](plans/agent-plan.md); the narrowed rule 1 is in
[rules.md](rules.md#2--hard-rules). They move into the spec with AG-2.

## 2026-12-14 · The small runners' Docker containers in the pod's budget

Asked whether the small runner class (`wds18-small`, `runs-on: self-hosted`) should run its Docker containers in the pod's cgroup
as the large class does since 2026-11-18, with two CPUs requested instead of one, the owner chose that option ("(a) small wie large").
Applied in his flux-runner as 88a6df1 (`runners/app/scale-set-small.yml`, its README): `dockerd` with `--cgroup-parent` set to the
pod's cgroup, the Docker containers' `cpu.weight` 200 inside the pod, `runner` and `dind` one CPU each. By request
6 x 10 + 24 x 2 = 108 of 96 CPUs: at full load some small pods wait Pending instead of stalling on a crowded node, as five of six
UI layout legs and an integration shard did in run 49151232121.

## 2026-12-13 · This session completes what is begun, no new registry

The owner, during the session of 2026-12-13: "Wir fangen keine Registries an die zu "later" gehören. Diese Session ist für die
vollständige Umsetzung der begonnenen Registries und allem was sonst noch offen oder liegen geblieben ist. Alle angefangenen Formate
sollen vollständig umgesetzt werden. Alles was offen ist und nicht direkt einer neuen Registry zugeordnet werden kann aber im
allgemeinen Scope ist, sollst du als Tasks planen und bearbeiten lassen."

Read as: no format of FULL.md block D is begun (Hugging Face datasets and ModelScope included). Every format Quader serves is built
whole, with what its spec, its plan and FULL.md leave open, Hugging Face's local and virtual classes (L3, which had waited for his
word) and npm's and NuGet's rest of M6 included. Everything else that is open (open.md §2 and §3, the open parts of FULL.md's 🟡
items) is planned as packages and built. Not read into it: the ⚪ topics nobody began (webhooks, configuration as code,
replication, …) and the features he parked; they wait for his word.

## 2026-12-12 · Promotion is built with M8's copy and move

Shown, when F4's rest was planned ([oci-plan.md](plans/oci-plan.md#questions-for-the-owner)): build promotion, the platform's copy of a
version with **Copy to…** for every format ([Q-STOR-740](../spec/storage.md)), now in F4 (OC-P2, OC-8, about 6.5 builder-days before
Go and Maven), with M8's copy and move, or for OCI alone on the reserved route `images/promote`. The owner chose M8 ("Mit M8"): block
B's order stands, the copy engine is built once for every format in M8, OC-P2 and OC-8 wait for it, and until then OC-3's guide names
the client-side copy (`oras cp -r`, `docker buildx imagetools create`). With it he heard the plan's two deferrals: tag resolution by
push time (PKG-DOCKER-040, Q-OCI-316) and labels as properties (PKG-DOCKER-042, Q-OCI-317) are not offered.

## 2026-12-12 · The German versions tables stay blocks at 1024 px

Shown, when VT-1 found three German versions tables that stand as blocks at 1024 px while the column Repositories shows
(`deprecation-nuget-versions`, `yank-npm-versions`, `package-nuget-widest-row`): leave them as the table's designed fallback, take
option (c) of [Q-UI-2057](../spec/api-and-ui.md#q-ui-2057--a-table-of-versions-with-the-column-repositories-keeps-8-px-each-side) (the
repositories as a line under the version), or hide the column under 64 rem. The owner chose to leave them ("So lassen"): the blocks
stay, his column of Q-UI-450 is unchanged, and nothing is built.

## 2026-12-12 · The follow-ups of L2 and L4 first, then block B

Shown, when L2 and L4 were built, the three ways on: (1) block B, generic remote and virtual and then PyPI, (2) L3, Hugging Face local
and virtual, (3) first the follow-ups the builders of L2 and L4 left (H-3214, H-3171, H-3206, H-3210, the upload codes named for OCI),
the owner: "Die Nacharbeiten müssen zuerst erledigt werden (Option 3), danach machen wir mit Option 1 weiter." The follow-ups LF-1 to
LF-4 are built first; then block B in its order, F1 (generic remote and virtual) and F2 (PyPI), each after its spec page and plan. L3
waits for his word.

## 2026-12-11 · Ollama and OCI model artifacts in this session

The owner, at the start of the evening's run (VULN-GRYPE, HF-SORT): "Ollama models & Model artifacts on OCI sind diesmal mit im Scope
dieser Session. Bitte plane das mit ein". Block L's L2 (Ollama, a format of its own on the OCI format's internals) and L4 (model
artifacts in the existing OCI format) are planned and built in this session, each after its plan (spec page, packages, tests and their
CI cost) as L1 was, at most four builders at a time. L3 (Hugging Face local and virtual) and block B still wait for his word.

## 2026-12-11 · Grype beside Trivy, one scanner per installation

The owner: "Ein sehr gut Ausgebildeter Kollege hat empfohlen für Vulnerability-Scans auf eine andere Software zu setzen. Ich will Trivy
aber gar nicht vollständig droppen sondern nur verschiedene Optionen anbieten." The colleague's words: "für scan kann ich das Gespann aus
syft und grype empfehlen". Shown the research (only OCI images go to a scanner; Grype's strengths: Java archives read offline, a binary
catalog, malware advisories, EPSS and KEV; its costs: a database of 3.8 GB imported that is not published as OCI, a database open of
seconds per process, a silent zero on a foreign analysis without a distro hint) and the options (a) an alternative per installation, (b)
both at once, (c) one Syft analysis that both tools match, (d) a choice per repository, the owner: "Opton A: Alternative pro
Installation". Asked then whether a scanner per format would be better, and shown that only OCI images go to a scanner, the owner: "grype
wird neuer standard wenn der Nutzer nichts festlegt. Auch unser quader.k8s-main.wds18.net wechselt den scanner. trivy wird nicht
gedroppt." Package VULN-GRYPE builds `vuln-scanner-grype` beside `vuln-scanner-trivy`; the operator picks one, Grype is the default,
Trivy stays selectable, and scans are kept per tool so that both at once stays a configuration change. The owner's installation runs
Grype after the release.

## 2026-12-11 · Five answers: the model check, llama.cpp's token, the release tag, a Windows job, a module's bytes

Asked one at a time, with options:

- **What the model check counts as malware.** Shown that every pickle import outside the weights-only list made a file `infected`, so
  that transformers' `training_args.bin` and scikit-learn files would be refused as malware, the owner: "WTF? Was soll das denn? Es ist
  natürlich nur infected was auch infected ist." Package MAL-MC2: only an import that can run code, start a process, load code, reach the
  network or touch the file system makes a file `infected`; any other import is recorded as a detail of the verdict, and the verdicts made
  by the old rule are corrected by their next scan (no migration of stored verdicts, by the pre-alpha rule).
- **llama.cpp and a repository that is not public** (H-3068): "(b) Hub-Schreibweise". Package HF-TOK: Quader takes its own token in the
  Hub's spelling (`hf_qdrpat…`) on the format's routes, and the setup prints it.
- **Who may tag a release that publishes the provider** (H-3034): "(b) So lassen". Write access to the repository stays the boundary.
- **A CI job for Windows clients:** "(a) Jetzt nicht". No Windows job before the beta; the Windows rows wait for a person on Windows.
- **A module version's bytes through a virtual repository** (H-3048): "(a) So lassen". `local.autoClaim`, on by default, is the
  protection; the gap stays documented for a member with it off and for a remote as the later member.

## 2026-12-11 · A model's card, a module's README and a provider's documentation

The owner: "Hugging Faces hat zu den meinsten Modellen eine "Model Card", die ich als eine Art Doku verstehe. Ähnlich wie bei Ansible würde
ich erwarten, dass wir diese Model Card auch bei betrachten des Models abbilden." Package HF-7 builds it. Asked then "dann gilt das auch für
terraform? Wurde dort an eine Doku Seite gedacht?": it had not been; package TF-DOC shows a module's README from its archive. A provider's
zip holds only its executable, so the choice was put to him: (a) a link to the upstream registry's page, (b) fetch the pages through the
upstream registry's documentation API, (c) a local provider's publish carries an archive of its `docs/` folder, shown as pages. The owner:
"Option C, und bereite bitte vor später auch den docs ordner von upstream providern herunterzuladen". Package TF-PDOC builds (c) with a store
that does not depend on where the pages came from, researches where both public registries serve a version's pages, and specifies the
remote's fetch as a later package.

## 2026-12-11 · A hash is a detail

Seeing the Hugging Face model page list commits by their short hash, the owner: "Wir hatten mal besprochen, einfache UI, details auf
verlangen. Jetzt sehe ich wieder Hashes als Standard-Merkmal. Das gefällt mir nicht. … Bitte untersuche das nochmal und versuche (wenn
möglich eine besser art der identifizierung zu finden). Hashes sind ab sofort immer Detail. Natürlich wollen wir hashes anbieten wo immer
sie gebraucht werden. Wenn ein Protocol es erlaubt, präsentieren wir einem berechtigtem Client gerne vor dem Download den Hash den er
benötigt oder wüncht. Hashes auf technischer Ebene gerne und jede sinnvolle Art, aber im UI immer ein Detail des Artefakts." Recorded as a
product rule in [CLAUDE.md](../../CLAUDE.md). Package UI-HASH writes it into the spec, adds a render check that holds every screen to it,
fixes the screens that break it and names a held Hugging Face commit by the branches and tags that point at it now, else by the one it was
fetched under ("formerly main"), with the upstream's date; its hash moves to the commit's details.

## 2026-12-11 · Block L starts now

Block T landed in full on 2026-12-11 (v0.250.0). Asked whether block L starts in the same session, whose leave had named block T only, the
owner chose "Block L starten": Hugging Face L1 is built after its plan, at most four builders at a time,
landed as block T was.

## 2026-12-10 · Block T is built now

The owner, in the next session of the same day: "Die Einschränkung der Session vom 2026-12-10 ("nur analysieren und planen, keine
Umsetzung") ist aufgehoben: setze jetzt Block T um." The registry is built after its plan, phase A (TF-1 to TF-5) and then phase B
(TF-6 to TF-9) in the order of its §4; the provider and the module after theirs (TFP-1 to TFP-8), TFP-6 and TFP-7 only once the
registry's provider and module protocols (TF-4, TF-3) have landed. "Builder sind erlaubt, höchstens vier gleichzeitig, keine
Review-Subagents. … Feature-Builder effort high, Builder, die vor allem Tests bauen, effort xhigh. Besonderes Augenmerk auf die Tests:
inhaltlich korrekt, sinnvoll, schnell, eine Format-Leg nach den Regeln aus CLAUDE.md" ([rules.md](rules.md#2--hard-rules), rule 10;
[CLAUDE.md](../../CLAUDE.md), "Tests stay runnable").

## 2026-12-10 · Terraform before the LLM registries, first planned only

The owner: "Ich habe festgestellt, dass wir für unseren Quader noch ein Terraform Module/Provider brauchen um damit die
provisionierung über die Pipeline laufen kann. Dafür müssen wir neben dem Provider/Module an sich aber auch die Registry dafür
aufbauen. Das werden wir noch vor hugging face u.ä. einschieben. Wir werden uns darum als nächstes kümmern. Also vor den llm
registries. Das wird aber bitte in dieser Session nur analysiert und geplant. In dieser Session keine Umsetzung von neuen
Registries oder dem Terraform Part!" Block T of [FULL.md](FULL.md#t--terraform-for-provisioning-quader-before-block-l) comes
before block L. That session analysed and planned the Terraform provider, its module and the Terraform registry (spec pages and
plans) and built none of them; the entry above lifts that.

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
Fehler die er offenbart.", [rules.md](rules.md#4--push-ci-release)). Step 1 of
the format readiness plan and its gate's G1 counted the pushes alone
([rules.md](rules.md#4--push-ci-release)). His answers of the same day on the Helm charts and on H-1052 (a) stand in
[Q-HA-11](../spec/ha-and-helm.md#q-ha-11--publishing-location-of-images-and-chart) and in
[authorization.md](../spec/authorization.md).

## 2026-12-09 · The security gaps of 2026-12-01 are to be closed, and the open questions of his installation

The owner: "Die "Sieben Sicherheitslücken vom 2026-12-01" können jetzt bearbeitet und geschlossen werden. Arbeite alles ab (außer
die ausstehenden Formate) was wir vorher noch erledigen sollten." H-2513 to H-2519 are decided by the development agent and built,
H-1052 (a) by his answer of 2026-12-10; everything open before the new formats is worked off.

His answers to the questions of section 4 of [open.md](open.md), each moving to the spec block it decides once built:

- Is a CI issuer public (H-1052): "kommt auf die CI an. Ein öffentliche CI ja eine private wie ein internes Gitlab natürlich nicht.
  (was für eine dumme frage)". Does a mapping admit fork pipelines: "Nein, natürlich nicht." A question whose answer follows from
  the product's purpose is not put to him ([rules.md](rules.md#5--decisions-and-the-owners-answers)).
- Does his company CA issue ECDSA P-256 code-signing certificates (Q-SIG-53): "Das hier ist OpenSource, Free 4 all, es gibt keine
  "Firma", aber ich hoffe natürlich dass es andere Firmen nutzen werden. Diese können dann ggf. auch interne Zertifikate
  ausstellen."
- Where his Alertmanager sends an alert: to a Telegram channel.
- His object gateway: "Ceph-Objektgateway machen wir NICHT public!" The Bastion's direct reads from the store stay off on his
  installation.
- The old database `quader` and the objects under `quader-blobs/quader/`: "ist aktuell für dich jederzeit zur Löschung freigegeben.
  Diese Freigabe erlöscht, mit erscheinen der v1.0.0" (the rule: [rules.md](rules.md#6--the-owners-installation-and-repositories)).
  Dropped on 2026-12-09 through his deployment repository.
- The three unused certificate Secrets: "bitte übernimm du das selbstständig. Quader ist aktuell nicht in Benutzung durch mich. Der
  Kubernetes-Aufbau ist für Tests und Validierung da, aktuell noch keine Nutzung."

## 2026-12-08 · New formats only after the work before them is done

The owner: "Wir verschieben die neuen Formate definitiv wenn die vorgelagerten Arbeite nicht korrekt aufgearbeitet sind. Deshalb
solltest du bitte genau ausarbeiten welche Steps wir noch zutun haben, bevor wir neue Formate entwickeln können und diese auch
skalieren können." The start date of 2026-12-10 was replaced by the gate of the format readiness plan, which held on
2026-12-10; the rule is in [rules.md](rules.md#7--pace-nights-and-plan-upkeep).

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
agent in the same plan: checksum files get no setting; every checksum file is answered from Quader's own digests and an uploaded
one that differs is refused with 409; a setting comes only if a format's planner finds a client that needs it (his rule: no knob
unasked; Q-STOR-640).

## 2026-12-03 · The local administrator is called that

The owner, at the previews of that morning: "23b hast du "breaking glass konto" genannt, der Name ist schlecht gewählt. Es ist
einfach das "lokaler Administrator"-Konto. Ein Admin der eben nicht über OIDC kommt."
Wherever a person reads it (screens, the manual, messages, the spec's prose) the account is "Lokaler Administrator" / "Local
administrator". Configuration keys, the command and code identifiers keep `break-glass` until he says otherwise.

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
