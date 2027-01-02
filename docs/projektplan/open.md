# Quader · What is open

Only what is open, as of 2026-12-31. An item that is done is deleted in the commit that closes it, never moved to a "closed"
list ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). Gaps (`H-…`) live on their spec and security pages; an item here
names one only when the plan tracks it as work. The open plans are in [plans/](plans/README.md).

## 1 · Next, in this order

**Resume here.** Chains 75 to 90 are released (items 1, 2 and 4). **The security review's four High findings**
([SECURITY_REPORT.md](SECURITY_REPORT.md); the owner, 2026-12-23: "Ja, direkt mit den 4 high beginnen.") landed on 2026-12-23,
SR-002 as signed backups (Ed25519 and ML-DSA-65, both required; the key in the backup pod only), which ends the parked hardening
#29. His installation keeps the backup lane off, so it needs no signing key yet; when he switches it on, the key is a Secret he
fills (`backup.signing.existingSecret`, made with `quader backup keygen`), and a backup no trusted key signed is refused from
then on.

**20 packages of the run are open** (counted at 10:37 on 2027-01-02, with chain 90 on `main`): two stand in chain 91, eleven are
the documentation's, five are measurements, one is a reading that nobody builds, and one waits for an act of his. With chain 91
18 are left. Beside the run stand 60 more, 37 of them in chain 91.

**Chain 90 landed on 2027-01-02**, with eighty-seven commits and twelve migrations, 00434 to 00445, and is released as v0.442.0.
What the gates of chains 82 to 90 showed stands in [section 3](#3--findings-of-tests-and-ci). It holds SRF-OWNFILEBLOCK-1 (a
version copied from a remote that a file of the repository's own joins); SRF-MEMBERTRUST-2 and SRF-TSAOFF-1 (which project's
trust a signature is shown with, and what rests on a timestamping authority); SRF-GRADESCANSLOW-1 (the grades of an image with
thousands of tags); SRF-LEADREMOVED-2 (the findings of a stored version); SRF-RESTOREOWNER-1 (who restores a version from the
trash can and removes it for good), SRF-SERVEDTHROUGH-1 (which virtual repositories a package's page names), and
SRF-COMPOSERHASHVER-1 (the version of a Composer remote's archive); nine integration cases for what had only been read until
then; the limits a Bastion was handed, watched at the main installation; SRF-HELMPROVREQUIRE-1, SRF-HEADREFUSEDFILE-1,
SRF-PUBADVISORYRANGE-1 and SRF-MAVENENTRIES-1 (what a remote fetches and how it answers for Helm, for a `HEAD`, for pub and for
Maven); SRF-LATEACCOUNT-1 (the accounts younger than a restored backup), SRF-BLOCKREASON-1 and SRF-ANCHORNOTE-1 (who reads the
words of the signature settings), and SRF-FILEWHY-1 (why a listed file is not served); SRF-V2FEEDBIG-1, SRF-V2SHADOWPAGE-1,
SRF-V2FRESHPIN-1 and SRF-V2LATESTFLAGS-1 (the long feed of a NuGet v2 package, a version published after it was read, and the
NuGet v2 flags); SRF-RPMSCRIPTFLAGS-1, SRF-BASTIONSCRIPTLABEL-1 and SRF-SCRIPTSREADTESTS-1 (what a page says of a package's
scripts), and SRF-CATALOGUETOTAL-1, SRF-BASTIONRULELATE-1 and SRF-PUBLICSETFIRST-1 (the Bastion catalogue); SRF-RPMVIRTRULES-1,
SRF-VIRTSHARED-1, SRF-RPMVIRTREMOTE-1 and SRF-RPMNOLIST-1 (the folders of a virtual RPM repository), and SRF-GEMEMPTYINFO-1 (the
compact index of a gem that is no longer served); SRF-SIGNEDINBURST-1, SRF-HOURLYBUILDS-1, SRF-EDGEDEFAULT-1 and SRF-MAINHOURS-1
(the request figures a restore of 1,000 packages and a loop of builds meet), and SRF-FILLPAYER-1 (whom the bytes of a Bastion's
fetch count for); SRF-DETACHHOOKS-1 (the index of a virtual repository whose member is deleted), SRF-SHADOWCHECKAUDIT-1 (the
audit of an index fetched for the shadowing check), SRF-COPYDEPLOY-1 and SRF-COPYCONFIRM-1 (a version copied out of a remote
repository), and SRF-SAVEGATETESTS-1 and SRF-RESTOREJOBTESTS-1 (tests alone); SRF-CARDOVERMARK-1 (where a details card stands),
SRF-HASHFOLDERS-1 (the names of commits and manifests in the files browser), and SRF-COPYTAGLINK-1 (a tag of an image or a model
that a copy moves); SRF-KEYTEXT-3 (the longest texts of the remaining keys of the database), SRF-HEXPMKEY-1 (the signing key of
the preset of hex.pm), and SRF-DELEGATIONAUDIT-1 (CI delegations); SRF-PROJECTTIME-1 (timestamping authorities where a
repository has chosen its trust anchors), SRF-TRUSTORDER-1 (the order in which the trust of the signatures is computed), and
SRF-TRUSTROWKEPT-1 (a signature's verdict at an attachment); SRF-TRASHCOMMITNAME-1 (the name of a deleted commit of a model),
and SRF-FILETAGNAMES-1 (the files browser); SRF-PLACEBACK-1 (the place of a finished transfer), and SRF-PROVWITHDRAWN-1 (the
provenance file of a chart its upstream no longer lists); SRF-SIGNINGFACTS-1 (the facts of the signing identity),
SRF-EDITORNAME-1 (the settings of the installation), SRF-TRIAGENAMES-1 (triage), and SRF-REPLAYSTART-1 and SRF-REPLAYACTOR-1
(the start after a restore); a full object store; and the likely signs of a Bastion in wrong hands and of an attack that passes
through it.

**Chain 91 stands on it, in fifty-seven commits, with one migration, 00446:** SRF-PRIORITYSWITCH-1 (what making a repository a
priority member asks), SRF-FINDINGRACE-1 (a finding written while its version is deleted), SRF-RECONCILEHOOKS-1 (the virtual
repositories over a changed RPM or RubyGems preset), and SRF-FORMATSKEYS-1 (the settings of a well-known upstream in the
creation form); SRF-PASSTHROUGH-1 and SRF-PASSTHROUGH-2 (remotes that serve without keeping a copy, for every format with
remotes), SRF-CONDAFIRSTPUBLISH-1 (the index revision of a Conda upload), and SRF-DIRECTLEAVE-1 (a request that fetches on its
own); SRF-JOBTRIGGER-1 (the list of jobs), and SRF-NAMESREST-1 (the downloads of the top bar); SRF-HANDOVERROOM-1 (when a
Bastion offers to read a file from the object store); what the client runs of 2027-01-02 showed; SRF-TRASHFILETIME-1 (the names
of the files of a deleted model or Conan package); what the live reads and a sign-in through Dex showed; SRF-CATALOGUEFAILED-1
and SRF-CATALOGUELISTREAD-1 (a package the Bastion's catalogue cannot bring up to date), and SRF-RUNNOWWAITING-1 (**Run now** of
a task whose job waits); SRF-INDEXBUILDAGAIN-1 (an index build that meets a full or missing object store); SRF-FULLSTOREMISS-1
(a new download from a remote repository while the object store is full); SRF-CANCELKEPT-1 (a cancellation asked for while a
job's run fails); SRF-RELATIVETIME-1 (a relative time is true of the date beside it); SRF-POPULATERULES-1 (remote repositories),
SRF-GLOBALCLAIMDELETE-1 (claims of names), and SRF-SHADOWNAMES-1 (virtual repositories); SRF-HEXAPPNAME-1 (the application name
of a Hex release); SRF-SHADOWAUDIT-1 (the audit of a change of a repository); SRF-FINDINGRACE-2, SRF-RESOLVESTALE-1 and
SRF-FETCHEDMARK-1 (the findings of a stored version); SRF-TOKENREFUSAL-1 (the sign-in through an identity provider),
SRF-VIRTUALFILTER-1 and SRF-WITHHELDNAME-1 (the lists of packages and versions), and SRF-LISTCACHEHEADER-1 (the lists of pub and
CRAN); and SRF-PROVIDERDOCTEXT-1 (the documentation of Terraform providers), SRF-ISSUANCEVIEW-1 (CI trusts), SRF-MALSWITCHREAD-1
(the malware check's settings), SRF-OCITAGCHILDREN-1 (the tags of images), SRF-OLLAMATEXTS-1 (the texts of Ollama models), and
SRF-HFCOMMITSIZE-1 (the commits of Hugging Face repositories).

**No performance tests until the fixes of the run have landed** (the owner, 2026-12-31,
[decisions.md](decisions.md#2026-12-31--no-performance-tests-until-the-fixes-of-the-run-have-landed)): the nightly workflow "HA
and Performance (nightly)" is switched off, and with it the long high-availability sets, the upgrade, the Kubernetes versions
and every format's client. After the run it is switched on again and runs once in full; the issues #65 to #82 wait for that run.

What the packages of chains 67 to 91 change stands in [section 4](#4--waiting-for-the-owner). **No new package is started** (the
owner, 2027-01-02, [decisions.md](decisions.md#2027-01-02--no-new-package-is-started)): what is in work is finished (item 1),
and items 2 to 6 wait for his word to go on. They come in this order:

1. what is being built: SRF-NEVERSTOREDDOC-1 and SRF-REFUSALAUDIT-1. Both land with chain 92, and with them the five parts of
   the documentation pass that are finished;
2. **the rest of the documentation pass**, in four parts: the API and the UI, operations, the agent and the roadmap; the
   Bastion, repositories, curation and endpoints; the other developer pages, the decision log and the comments in the code; and
   this folder last, with which the security review's report is deleted;
3. **SRF-UISTATESCACHE-1:** `make ui-states` fails at times with a syntax error while it imports `web/init-compiler.js`, where
   the cache of the dependencies is empty. Its cause is found first. SRF-DEADLOCKCOUNT-1, which changes one test, goes with it;
4. **the closing of the run:** the nightly workflow "HA and Performance (nightly)" is switched on again and runs once in full,
   and the issues #65 to #82 are read against that run; then what needs a quiet host: SRF-VULNTAILSHIFT-1, SRF-CLAMDMEMSLOTS-1
   and GAP-64b of the gaps plan, of which each format's first act at the public registries is left. SRF-ENTRIESMEASURE-1 waits
   for an act of his (section 4);
5. **W-42:** its run is prepared and the prompt for its start is given to him. It starts on his word alone;
6. **the clean-up:** the branches and working copies of the run are removed.

How the follow-ups were ordered stands in [the plan](plans/security-fixes-plan.md#the-order-of-the-follow-ups), and the lanes of
the gaps plan in [plans/gaps-plan.md](plans/gaps-plan.md#read-against-main-on-2026-12-25).

**What ends the run, and what comes after it** (the owner, 2026-12-29,
[decisions.md](decisions.md#2026-12-29--the-gaps-run-ends-with-the-follow-up-queue-then-the-documentation-then-w-42)): it ends
when the 100 packages of the gaps plan and the follow-up queue are done. Then the documentation is brought up to date and made
smaller, by subagents: every page says what is, and closed security findings are removed everywhere. Then the W-42 run is
prepared and the prompt for its start is given to him. W-42 starts on his word alone.

**What was left of the run on 2026-12-29, laid open to him that evening:** 663 items, which are the 649 rows the queue held
then, 17 that no page held yet and the rest of the gaps plan in five lines, eight of them named twice. By weight 2 are high, 157
medium and 504 low. They are cut into 245 packages: the 34 bundles, 31 that were decided, 127 new bundles, 34 after a decision
and 19 after a reading; 113 of them need a security reading. Beside the run stand 120 items in 43 packages, from sections 2, 3
and "Not verified" below and from the gap headings. If nothing new came, the run would take 11 to 30 days around the clock [I].
But over the chains 59 to 66 every landed package brought 2.9 new rows, and at that rate the queue never empties. His answer is
the rule of [what becomes a row](rules.md#7--pace-nights-and-plan-upkeep). By the plan's estimate 0.6 to 1.2 new rows for each
landed package remain with it [I], so the queue may still not empty: the rate is counted again after two days and told to him.

**The owner's installation** runs v0.442.0 (chain 90, on 2027-01-02, all pods ready): **319 of the 329 findings are fixed
there.** Setting `image.tag` alone on a released chart changes only the name; the digest still decides what is pulled. How the
card "Version" looks on his dashboard only he can see. **To check on it, on his word:** whether `user_identity` holds a row of
the local administrator (SR-001's builder: a hit would mean the flaw was used or tried; the new trigger refuses new rows only).
It needs a query in his database, so it is named to him first.

**What changed on his installation without him:** v0.402.0's chart refuses a worker limit below 1393Mi with his values. The
development agent raised that limit from 1Gi to 1536Mi, the chart's new default, in his deployment repository at 01:09 on
2026-12-26, before that chart was released (section 4). **Since v0.403.0 there:** a gem that a remote stored without reading it
before that version gets its version once its cached file is deleted and fetched again (with chain 39, by itself where Quader's
reader takes it by now), and every stored version is matched against the advisories once more at the next sync (the matcher's
version rose). **Since v0.404.0 there:** every file that is held as not checkable is scanned again once, and a stored file of a
generic remote is compared with its upstream's once an hour when it is read. **Since v0.405.0 there:** every stored Debian file
is read once more for its scripts, in the background, and the sync of the advisories fetches openSUSE's too; a zip that was
checked before gets the check of every member at its next scan. **Since v0.406.0 there:** the documentation of the stored
Ansible collections is built once more in the background, and an artifact that holds a zip gets the check of that zip's files at
its next scan. **Since v0.407.0 there:** the Bastion's chart asks for the Secret of its signing key, which his values name; a
Maven archetype that was stored before stands in the catalogue only once its JAR is removed and stored again; and the files its
remotes stored and marked as unread are read once more from its own store, in the background. The interface between the main
installation and its Bastion is version 34 on both. Not looked up: whether his registration lists its networks, from which GAP-7
counts the deployments. **Since v0.408.0 there:** a remote for VS Code extensions that existed before has no signing key until
one is added in its settings, and works as before; the documentation of an Ansible collection that was stored before is found by
a misspelled name only once it is built again. **Since v0.408.1 there:** a Go remote set to `require` refuses a stored version
its database never verified until somebody downloads it through the remote's Go address (whether he has such a remote was not
looked up); a stored malware verdict changes at the file's next scan, or at once with "Scan everything again"; a package an RPM
remote stored without its epoch keeps that version until its cached file is removed; and a stored signature is judged by the new
rules once its version is checked again. **Since v0.409.0 there:** the sync of the advisories stops for one ecosystem if its
archive's headers disagree, and the sync's status says so; no such archive was seen. **Since v0.409.1 there:** migration 00376
has installed the PostgreSQL extension `fuzzystrmatch`; large copies and moves work there again, since his worker is a replica
of its own; and a stored malware verdict takes the new depth and the new kinds at the file's next scan. **Since v0.410.0
there:** migration 00377 has added a table and a column for the sign-in. His values name the Secret of the local administrator,
so the chart keeps that account on (read in the rendered configuration) and nothing is to be set; they set no further endpoint
and no user sync, so GAP-33 changes nothing there (read in his values on 2026-12-27). **Since v0.410.1 there:** migration 00378
has run, the two pods of his malware scanner rolled once, and their own container's memory limit is 1536Mi where it was 1Gi; his
values set neither the limit nor the slots (read on 2026-12-27). **Since v0.411.0 there:** nothing to set and no migration.
**Since v0.412.0 there:** two migrations, 00379 and 00380, and nothing to set; every stored image that Grype analysed is
analysed once more in the background. **Since v0.413.0 there:** four migrations, 00381 to 00384, and nothing to set; the
interface between the main installation and its Bastion is version 36, and the first sync of the advisories after it imports
those of crates.io once in full. **Since v0.414.0 there** (read on 2026-12-28 at 06:24: both releases are ready on chart
0.414.0, and every pod of Quader's own runs it with no restart): four migrations, 00385 to 00388, and nothing to set; the built
indexes of RubyGems, Debian, RPM and conda are built once more, and the cached archives of Ansible roles are read once in the
background. A crate or a Composer version stored before shows its new facts once it is stored again, and a Docker Hub remote
that existed before gets no limit by itself. **Since v0.415.0 there** (read on 2026-12-28 at 07:49): three migrations, 00389 to
00391, and nothing to set; the stored pictures of the status badges are dropped and drawn again when they are asked for, and a
repository that serves only verified artifacts stops serving one whose only passing signature is past its signer's end date. The
interface between the main installation and its Bastion is version 37, and both were upgraded together. **Since v0.415.1 there**
(read on 2026-12-28 at 11:42): one migration, 00392, and nothing to set; the dates below which a Debian remote refuses an older
release are dropped, since the address they came from was not stored, and the next verified release of each folder sets them
again. **Since v0.415.2 there** (read on 2026-12-28 at 12:38): one migration, 00393, and nothing to set. **Since v0.415.3
there** (read on 2026-12-28 at 13:49): one migration, 00394, and nothing to set. **Since v0.416.0 there** (read on 2026-12-28 at
15:08): one migration, 00395, and nothing to set; the packages his RPM remotes hold are described in the background. **Since
v0.417.0 there** (read on 2026-12-28 at 17:07): no migration and nothing to set; whether his values declare a recovery window,
from which the alerts on base backups follow, was not looked up. **Since v0.418.0 there** (read on 2026-12-28 at 19:17): one
migration, 00396, an index, and nothing to set. **Since v0.419.0 there** (read on 2026-12-28 at 20:55): one migration, 00397, a
table, and nothing to set. **Since v0.420.0 there** (read on 2026-12-28 at 23:05): one migration, 00398, a table, and nothing to
set. **Since v0.421.0 there** (read on 2026-12-29 at 02:03): no migration. His values set 512Mi as the memory limit of the api
and of the packages pods, which this chart refuses: with full caches such a pod would stand at the mark from which a replica
turns work away. The development agent raised both limits to 1Gi in his deployment repository at 23:14 on 2026-12-28, before
that chart was released; the requests stayed. **Since v0.422.0 there** (read on 2026-12-29 at 04:38): no migration and nothing
to set; the new key `proxy.staged_fills.read_window` stands at 256 MiB, and the package lists Quader builds for virtual Conda
repositories and for Conda remotes with rules are written once more. **Since v0.423.0 there** (read on 2026-12-29 at 09:34): one
migration, 00399, a column, and nothing to set; the runtimes of the stored Conda packages are read once more in the background.
**Since v0.423.1 there** (read on 2026-12-29 at 12:53): no migration and nothing to set. **Since v0.424.0 there** (read on
2026-12-29 at 14:14): no migration and nothing to set. Not looked up: whether he has a virtual RubyGems repository; where a
member had left one before that version, its built index can still hold that member's lines until the month's first build or a
reindex. **Since v0.424.1 there** (read on 2026-12-29 at 16:43): no migration and nothing to set; its Bastion builds its
catalogue once more. **Since v0.425.0 there** (read on 2026-12-29 at 21:49): one migration, 00400, which moves the stored
scripts of Debian packages into the tables every format uses, and nothing to set; its Bastion builds its catalogue once more
after it too. **Since v0.425.1 there** (read on its pods in the night of 2026-12-30): no migration and nothing to set. **Since
v0.426.0 there** (chain 68, read on its pods on 2026-12-30): one migration, 00401, and nothing to set; every RPM package its
remotes stored is read once more in the background, for its scripts. **Since v0.426.1 there** (chain 69, read the same way): no
migration and nothing to set; a remote asks once more for what it remembered as missing. **Since v0.426.2 there** (chain 70,
read the same way): one migration, 00402, and nothing to set. **Since v0.426.3 there** (chain 71, read the same way): no
migration and nothing to set. **Since v0.427.0 there** (chain 72, read the same way): one migration, 00403, and nothing to set.
**Since v0.428.0 there** (chain 73, read the same way): one migration, 00404, and nothing to set; the interface between the main
installation and its Bastions is version 39, and both were upgraded together. **Since v0.429.0 there** (chain 74, read the same
way): one migration, 00405, and nothing to set. **Since v0.430.0 there** (chain 75, read the same way on 2026-12-31): one
migration, 00406, and nothing to set. **Since v0.431.0 there** (chain 76, read the same way on 2026-12-31): one migration,
00407, and nothing to set; the dependencies of the stored versions are read once more in the background. **Since v0.431.1
there** (chain 77, read the same way on 2026-12-31): no migration and nothing to set; the interface between the main
installation and its Bastions is version 40, and both were upgraded together. **Since v0.432.0 there** (chain 78, read the same
way on 2026-12-31): one migration, 00408, and nothing to set. **Since v0.433.0 there** (chain 79, read the same way on
2026-12-31): one migration, 00409, and nothing to set; the interface between the main installation and its Bastions is version
41, and both were upgraded together. **Since v0.433.1 there** (chain 80, read the same way on 2026-12-31): one migration, 00410,
and nothing to set. **Since v0.434.0 there** (chain 81, read the same way on 2026-12-31): no migration and nothing to set.
**Since v0.435.0 there** (chain 82, read the same way on 2026-12-31): one migration, 00411, and nothing to set. **Since v0.435.1
there** (chain 83, read the same way on 2027-01-01): two migrations, 00412 and 00413, and nothing to set. **Since v0.436.0
there** (chain 84, on 2027-01-01): four migrations, 00414 to 00417, and nothing to set. **Since v0.437.0 there** (chain 85, on
2027-01-01): five migrations, 00418 to 00422, and nothing to set; its chart refuses the former memory limits of the serving
pods, which were raised before. **Since v0.438.1 there** (chain 86, on 2027-01-01): three migrations, 00423 to 00425, and
nothing to set; under v0.438.0 the new scanner pods never got ready and the former ones went on. **Since v0.440.0 there** (chain
88, on 2027-01-01): four migrations, 00427 to 00430, and nothing to set. **Since v0.442.0 there** (chain 90, on 2027-01-02):
twelve migrations, 00434 to 00445; his worker's memory limit is 1792Mi, raised by the development agent before the update, since
the chart refuses less than 1685Mi; and the trust of the stored signatures is computed once more in the background. **What waits
for it:** chain 91, with one migration, 00446, and nothing to set.

**Planned on 2026-12-23** (the owner: "Lass uns gleich die nächsten Finding-fixes planen"):
[plans/security-fixes-plan.md](plans/security-fixes-plan.md) cuts the 58 Medium findings into 49 packages (about 52
builder-days) with 50 Low and Info findings as riders, in one queue; every Medium finding was traced again and holds. Its queue
runs on his word of the same day ("Option A, immer … high agenten": the free slot takes the next package, its builder at effort
high on the model he named); what is in work stands in [the plan](plans/security-fixes-plan.md#in-work); one thousand two
hundred and one packages have landed. **The list is through: every finding that gets a fix is fixed, 319 of the 329.** Of the
other ten, 8 are written down as gaps (SR-075, SR-082, SR-097, SR-121, SR-134, SR-140, SR-178, SR-256) and 2 do not hold
(SR-099, SR-241). What is left are the follow-ups the builders reported and what is found on the way. By his words of 2026-12-25
all of it is built, before anything else starts
([decisions.md](decisions.md#2026-12-25--everything-found-on-the-way-is-planned-and-built-the-whole-list-first)): 45 rows, in 2
bundles and the decided packages beside them, in [one order](plans/security-fixes-plan.md#the-order-of-the-follow-ups). Since
the same day the packages of [plans/gaps-plan.md](plans/gaps-plan.md) belong to this run as well (item 6 below, "Item 9");
GAP-49, GAP-23, GAP-50, GAP-39, GAP-90, GAP-13, GAP-14, GAP-18, GAP-21, GAP-98, GAP-99, GAP-37, GAP-7, GAP-10, GAP-36, GAP-41,
GAP-35, GAP-74, GAP-12, GAP-6, GAP-24, GAP-25, GAP-15, GAP-67, GAP-33, GAP-9, GAP-38, GAP-65, GAP-26, GAP-3, GAP-17, GAP-27,
GAP-61, GAP-29, GAP-19, GAP-16, GAP-59, GAP-30, GAP-44, GAP-45, GAP-62, GAP-77, GAP-34, GAP-5, GAP-68, GAP-58, GAP-63, GAP-42,
GAP-75, GAP-2, GAP-46, GAP-100, GAP-8, GAP-28, GAP-31, GAP-40, GAP-78, GAP-57, GAP-81, GAP-82, GAP-83, GAP-94, GAP-84, GAP-85,
GAP-86, GAP-92, GAP-93, GAP-97, GAP-32, GAP-56, GAP-87, GAP-88, GAP-89, GAP-69, GAP-76, GAP-1, GAP-11, GAP-70, GAP-55, GAP-66,
GAP-91, GAP-52, GAP-72, GAP-73, GAP-71, GAP-4, GAP-96, GAP-51, GAP-47, GAP-80, GAP-20, GAP-53, GAP-54, GAP-60, GAP-79 and GAP-95
have landed, GAP-22 ended with its first part, the triage of 2026-12-26 added eight and his answers of the same day three, and 2
are left. By his word of 2026-12-24 ("löse die Findings") the packages that close findings went first; the 59 Info findings
still open were decided that day: 45 get a fix in 31 packages ([the plan](plans/security-fixes-plan.md#the-info-findings)) and
11 ride with a package that exists, all landed, 3 are closed by documentation, all written, and no question of them waits for
him. Their options are decided before a builder starts, by his word of the same day ("Versuche die richtige Option für unsere
Software selbstständig zu finden, wenn es nicht offensichtlich ist, komm mit den Fragen auf mich zu"): by an agent on the model
he named for deciding, built by one on the model he named for building
([the decisions](plans/security-fixes-plan.md#the-decisions)); no question of the Medium findings waits for him. **The 154 Low
findings no package took** were assessed by one agent and decided by a second on 2026-12-23, by his word of that day: 137 are
fixed, in 92 packages of [the plan](plans/security-fixes-plan.md#the-low-findings), all landed; 11 are documented, all written,
5 ride with a package of the first queue, all landed, and 1 falls (SR-241). No question of them is open; his answers of
2026-12-23: SR-226 "Option b" (SRL-ORIGIN-1, SRL-ORIGIN-2), SR-145 "Option A passt für mich" (SRL-SIGNKEY-1), SR-186 "7 Tage für
Go-Module und GitHub Actions", "Ja, 7 Tage auch für Go-Version und versions.env Pins" and "Option A" for the pins without a
release date (SRL-RENOVATE-1, landed); he released SRL-PROJECTREAD-1's screens with "Vorschau Projektnamen freigeben" and
SRF-COPY-1's dialog with "Vorschau Kopieren-Dialog freigeben", and on 2026-12-24, with "Vorschauen ICON-3, KEEP-1 und EROFS-2
freigeben", the icons of projects and repositories, SRF-KEEP-1's key fields and SRF-EROFS-2's label, with "Vorschau REPOFILTER-1
freigeben" the empty list of SRL-REPOFILTER-1, with "Vorschau GEMPLATFORM-1 freigeben" how the files of a gem are named
(SRF-GEMPLATFORM-1), and with "Alles freigegeben" the previews of SRF-PUBWALK-1 with SRF-PUBRATIO-1, SRL-AGENT-1,
SRF-AGENTEVENT-1, SRL-CLEANQUEUE-1, SRF-GEMSHA1-1 and SRL-LISTTEXT-1. **Since 2026-12-24 no UI change of these packages waits
for his look** ("Alles freigegeben, jetzt und in Zukunft für das Security Audit. Bitte alle was du unterwegs findest bearbeiten
aber auch präsentieren."): it is rendered and looked at by the development agent and lands, and what is found on the way is
worked on and shown to him; the rule holds for the security fixes, not for other UI work. Then, in order:

- **KEY-LIST** (the owner, 2026-12-23: "KEY-LIST soll in der nächsten Session umgesetzt werden"): a backup asks only for the keys it needs.
  Read in the code on 2026-12-23:
  - The manifest's `secrets.keyIds` is the keys of the sealed values *and* of every row of `secret_key_canary` (`sealedKeyIDs`,
    `internal/backup/pgsnapshot.go`). A canary row is never deleted, so a retired key stays in the list for good.
  - Check 3 of a restore asks twice: for the manifest's list and for the key of each canary row in the backup (`checkKeys`,
    `internal/backup/restore/checks.go`). Mending the list alone changes nothing.
  - The start of a replica (`verifyKeyRingCanaries`, `internal/app/wire_api.go`) and the check after the load (`verifyKeys`,
    `internal/backup/restore/restore.go`) have the right rule already: a key is asked for when sealed values are left under it, and a canary
    is opened only for a key the ring holds.
  - To decide with the owner: whether the list also names the active key when nothing is sealed under it. The backup pod holds no key ring
    (R-BAK-012), and `activated_at` records only a key's first activation, so after a return to an older key the newest `activated_at` is not
    the active key. The manifest's check refuses an empty list (`internal/backup/format/manifest.go`).
  - The keys that signed journal entries are asked for by the replay itself (Q-HA-590) and stay as they are.
  - With it: R-BAK-003, R-BAK-020 check 3 and R-BAK-028 with its criterion, `EscrowWarnings` (it can warn of a retired key only then), and
    `docs/manual/operate/key-ring.md`, whose table says that a restore asks for every key Quader ever used.
- **The nightly run** ("HA and Performance (all legs)") was red on 2026-12-22, 2026-12-24 and 2026-12-25, and cancelled on
  2026-12-23. Read on 2026-12-25: four causes, none a defect of the product. The backup case demands that no usage change is
  waiting after a restore, and the journal's replay rightly writes one, so this case stayed red every night until chain 29. A
  burst through the edge met seconds in which one replica was out after one lost readiness probe. One browser journey met a
  network change on the runner. V-4 of the vulnerability scanning's performance run was missed on four of seven nights and V-5a
  once. On 2026-12-22 eight client legs also found no images in the cache. Chain 29 mends the first four causes and keeps the
  load's token file out of the artifacts (SRF-NIGHTRECOUNT-1, SRF-NIGHTEDGE-1, SRF-NIGHTNET-1, SRF-NIGHTP99-1 and
  SRF-NIGHTTOKEN-1); a leg builds what the cache has lost since 2026-12-22. **No bound changed.** Every end-to-end change of the
  five ran on no cluster yet; only the nightly shows them. **The night of 2026-12-26** (run 51923755664, on chain 34's commit)
  had 85 jobs passed and one red, V-4 alone: the evaluation a publish commit adds took 10.009 ms at p99 against 5 ms (rounds
  10.01, 21.93 and 9.95 ms, the median 3.07 ms). Every other value met its target: V-1 1.31 min, V-2 0.82 min, V-3 0.20 min,
  V-5a, V-5b, V-6 97 ms, V-7a 31 ms, V-7b 154 ms, V-8 12 ms and V-9 0.19 GiB. Every end-to-end leg passed, those of the backup,
  the failover and the upgrade included. V-4 ran from 13:56:43 to 13:58:12 UTC, two minutes after chain 36's push had started 37
  jobs on the same runner class (13:54:33 UTC): for the count of nights it is a miss with a neighbour's start in its window.
  Nothing was repeated and no bound changed. Since chain 30 a replica leaves the edge only after two failed readiness probes in
  a row (SRF-READYTHRESHOLD-1). **Why probes are lost on the runners' clusters is open:** the cluster events of four nights hold
  23 probe timeouts, none twice in a row on one probe. They hit liveness probes and another product's pod too, so the cause is
  read as the runners' and not Quader's. **The night of 2026-12-27** (run 52084691232, on chain 44's commit; it had not ended at
  14:40) has one red leg, `e2e (npm-ha)`, and the cause is the test. The mirror pass through the switchover of PostgreSQL and
  the failover of Valkey was complete, with 100 packages and 100 items, and the test said that its upstream had never served
  three of the files. The test creates the remote and sets its upstream's counters back only then; a new remote's mirror is due
  at once, so the pass had begun, and the three files served before the reset were missing in the count. Read in the test
  upstream's log; the moment of the reset itself is not logged and follows from the delay that starts with it. No file was lost,
  and no package of chain 45 or later is in that commit. SRF-NPMHARESETORDER-1 mends the test and the others that had the same
  order, the long OCI mirror test among them, where it could hide an error. Its run on its branch (52116997348, the sets
  `npm-ha`, `npm` and `oci-long`) ended green, the legs `ha-suite`, `ha-faults` and `ha-pooler` of the same job too. **It did
  not meet the race:** each of the seven passes was started by the test's own request and none by the minute's dispatch. So the
  run shows that the new order breaks nothing; what stands for the fix is the cause read in the red run and the order itself.
  The test's log says now who started a pass, so a later night that meets the race shows it. It landed with chain 48. **The
  night of 2026-12-30** (on chain 70's state) ended with one red job, `Vulnerability scanning performance`, for V-4 alone: 5.244
  ms against 5 ms by the rule that held before chain 71. By the rule that chain brought, the median of all samples, the same
  samples read 1.29 ms. **When the issues of that job may be closed:** after the first nightly on chain 72's state
  (`99f3818b2a`) or later with V-4 at most 5 ms by the median, V-5a at most 1 ms and every other row met. Then all of them are
  closed with its link; #75, which is V-5a's, a gap of 2026-12-24 and 2026-12-25 that has not come back since, with that reason
  of its own. That the slowest publishes take longer since the middle of December is a measurement of its own,
  SRF-VULNTAILSHIFT-1, since the new rule does not show it.
- **Not checked of chain 82:** a restore on a cluster with signed journal entries. Entries written before v0.396.0 carry no signature: a
  restore reports them and does not replay them, so a restore to a point before that rollout misses the revocations of that time; a new
  backup ends that for every later restore. The owner knows.
- Then the other follow-ups of item 7.
- **Item 9** belongs to the current run since the owner's word of 2026-12-25 (item 6 below).
- **Free identifiers:** the next are Q-ARCH from 1603 (1591, 1592 and 1595 are free below it; 1680 to 1683, 1710, 1960, 2670,
  4300, 5540, 7330, 7331, 10760 to 10763, 10800, 14990, 20740, 26810, 33160, 33440, 33800, 40690, 40700, 41240, 41250, 48830,
  48850, 48930, 56650, 64480, 64490, 72460, 72510, 72520, 80570, 88660, 97070, 105540, 114060, 122640, 122780, 131440, 131450,
  140440, 140600, 140610, 140630, 140640, 140650, 149870, 150030, 150040, 150080, 150140, 159670, 169330, 169340, 179560,
  180850, 192340, 192350, 205390, 205420, 207040, 219290, 219300, 219790, 219560, 220150 and 15530 are used), H from 5310 (5285
  to 5289, 5291 to 5295, 5028, 5036, 5040, 5043, 5051, 5053, 5056, 5057, 5066, 5067, 5069, 5071 to 5080, 5084, 5087, 5088, 5090,
  5092, 5093, 5095, 5097, 5106, 5108, 5113, 5115, 5116, 5119, 5122, 5123, 5125, 5127, 5130 to 5139, 5141, 5143, 5144, 5146 to
  5149, 5151 to 5155, 5157 to 5165, 5167 to 5169, 5171 to 5173, 5178, 5181, 5184, 5189, 5191 to 5197, 5199 to 5202, 5205, 5206,
  5209, 5211, 5212, 5215, 5216, 5222 to 5227, 5229, 5230, 5233 to 5240, 5242 to 5255, 5257, 5258, 5265, 5266, 5268, 5272, 4999,
  5003, 5004, 5006, 5008, 5009, 5011 and 5014 are free below it), Q-HA from 592 (1100, 1101, 2130, 2131, 3800, 4320, 4960, 8270,
  12860, 19320, 27140, 35010, 35020, 43040, 51880, 62140, 63320, 63450, 77060, 77110, 77310 and 91940 are used), Q-BAK from 155
  (190 to 192, 900, 1970, 1971, 8520 and 17350 are used), Q-NUGET from 269 (268 is free below it, 930, 3840, 8150, 13580, 20170,
  27240, 27250, 27260, 34920, 42900, 52770, 66200, 66230, 66240, 66300 and 81120 are used), Q-OLL from 85 (15530 is used), Q-UI
  from 2627 (2720, 3430 to 3433, 3550, 7500, 8320 to 8322, 8410, 8411, 13410, 20610, 28100, 28110, 35810 and, in steps of ten,
  43610 to 43630, 51470 and 51480, and 51530, 51531, 51540, 59600, 59601, 68050, 68060, 76560, 85430, 85440, 94880, 104530,
  104680, 114460, 115200, 125460, 125465, 125475, 125480, 125485, 125490, 125540, 125575, 128010, 128480, 128490, 128500,
  128540, 141890, 141891, 142330, 142340, 143050, 142690, 142700, 142850, 142860, 142890, 142900, 143390, 143400, 158560, 158580
  and 174090 are used), Q-CUR from 347 (345 and 346 are free below it, 440, 1350, 2660, 9860, 18550, 18710, 27530, 27540, 36950,
  46470, 46530, 56420, 66930, 79730, 92810, 93310, 94100, 94110, 108150 and 123680 are used), Q-STOR from 875 (871 is free below
  it, 1220, 1221, 1340 to 1343, 1380, 1381, 1420, 2210, 3800, 8240, 8300, 8750, 8790, 9110, 9230, 15180, 15190, 21380, 21500,
  21501, 21860, 21870, 21880, 36060, 36070, 43600, 51500, 51501, 60750, 70150, 70210, 79970, 79990, 80000, 90170, 90180, 90200,
  91480, 104190, 104200 and, in steps of ten, 28720 to 28760, and 192670 and 192680, and 115255, and 207270, and 207320, and
  15330 are used), Q-REPO from 748 (810, 811, 1400, 1401, 1440, 2270, 2271, 5220, 5380, 8170, 8240, 8300, 8360, 8370, 8380,
  8390, 8400, 8410 to 8413, 8570, 8610, 13400, 13410, 13420, 18850, 24640, 31350, 31360, 31370, 31380, 38640, 45760, 45790 and,
  in steps of ten, 38290 to 38330 and 53350 to 53370, and 61150 to 61180, and 69030, 69060, 69110, 77070, 77140, 77150, 85320,
  85600, 93830, 102370, 102450, 111790, 121420, 121430, 131280, 131340, 131350, 131440, 131470, 142090, 142110, 153550, 153590,
  153600, 166280, 166360, 179180, 192010, 192540, 190590, 205360, 205630, 206130, 206350, 206360, 206370, 219730, 219780,
  234540, 233810, 233980, 234560, 249560, 15340, 15350, 248680, 248690, 249700, 249710 and 249730 are used), Q-MVN from 65 (850,
  5720, 13650 and 27750 are used), Q-TF from 123 (160, 790, 2420, 8650, 14790, 15400, 15410, 15420, 22290, 22300, 35560, 36010
  and 51480 are used), Q-VULN from 405 (500, 3850, 9560, 16500, 16510, 16590, 16600, 16610, 24480, 32400, 41130, 41140, 41210,
  51170, 64150, 64160, 64170, 64180, 64190, 64580, 14900, 78630, 79610, 15330, 78610, 93710, 94670, 15380, 15540, 15570 and
  109880 are used), Q-MAL from 180 (1840, 5150, 8780 to 8782, 11610, 11620, 12610, 12620, 16770, 16780, 21410, 21420, 26850,
  26860, 26870, 26930, 26970, 32960, 32970, 39080, 39090, 45550, 45600, 45610, 45620, 52450, 52460, 59570, 59580, 68190, 77090,
  77100 and, in steps of ten, 88230 to 88270, and 101810, and 116770, and 132200 are used), Q-AUTH from 705 (750, 810 to 813,
  900, 1290, 1360, 2030, 3980, 8170, 8180, 13850, 20120 to 20124, 27980, 36550, 36551, 45840, 58710, 72710 and 88200 are used),
  Q-CI after 260 (200, 201, 250, 770, 850, 7080, 22090, 22310 and 37750 are used), Q-OPS after 551 (600, 1230, 2260, 5530, 9800,
  20110, 21280, 34420, 34430, 34470 and 12670 are used), Q-IMP after 50 (5040 is used), Q-BAS from 606 (850, 851, 1480, 5950,
  5951, 6310, 10460, 15530 to 15533, 22810, 22830, 30160, 30161, 37520, 37530, 37540, 44950, 44960, 45060, 52670, 60700, 69350,
  69360, 69370, 78240 to 78243, 78250, 78260, 78270 and, in steps of ten, 87320 to 87350, and 96560, 96570, 96610, 96630,
  106140, 106170, 106180, 115890, 115910, 115920, 115930, 126250, 136530, 137430, 137440, 151330, 151331, 151980, 152060,
  151200, 166510, 166520, 166521, 167100, 167130, 167140, 167280, 182330, 182390, 182400, 182335 and 182340 are used), Q-AGENT
  from 78 (8850, 8860 and 18430 are used), Q-SIG from 543 (610, 620, 1250 to 1252, 2080, 2200 to 2202, 2240 to 2254, 3440, 4040,
  8370, 8420, 8430, 8750, 8751, 14380, 20770, 36110 and, in steps of ten, 28240 to 28270, and 45710, 45720, 55600, 66270, 66850,
  66870, 66880, 68640, 68440, 68460, 80720, 80730, 80740, 80750, 81550, 77920, 77930, 95510, 95520, 96210, 109500, 109510,
  110100, 124350, 15300, 125110, 138360, 139340, 139341, 139350, 139600, 154460 and 154470 are used), Q-NPM from 143 (140 is
  free below it, 180, 850, 1830 to 1832, 3460, 7690, 14280, 23700, 33570, 44605, 46410 and 59780 are used), Q-CARGO from 69
  (740, 1650, 2760, 5750 to 5752, 8430, 13020, 13021, 20420 and 28420 are used), Q-VSX from 120 (780, 1690, 2800, 4430, 9660 to
  9663, 16920, 16930 and 31060 are used), Q-PYPI after 112 (380, 7170, 8410 and 17870 are used), Q-HEX after 170 (600 and 8120,
  and 23620 are used), Q-LIM from 317 (660 to 666, 780, 4170, 4171, 10040, 17250, 17251, 24840, 34980, 45400, 15190 and 60490
  are used), Q-ANS from 181 (180 is free below it, 220, 250, 251, 1360, 5390 to 5394, 9940, 14850, 19880, 20240, 30180, 40730,
  41580, 55510, 55520 and 56140 are used), Q-DEB from 308 (304 to 307 are free below it, 380, 1170, 1320, 1321, 2720, 6670 to
  6677, 7390, 11860, 12660, 17210, 17220, 17230, 23060 to 23062, 30090, 37510, 45090, 53720, 63060 and, in steps of ten, 73920
  to 73960, and 76160, 76170, 76180, 76400, 76730, 76740, 76760, 90140, 91000, 105270, 105280 and 105950 are used), Q-OCI from
  371 (920, 921, 2590, 5740, 13060, 21020, 29060, 37920, 47190, 47280, 57050, 57110, 70660 and 86080 are used), Q-RPM from 218
  (211 is free below it, 680, 1750, 1870 to 1873, 2900, 4250, 6120, 9710, 9830 and, in steps of ten, 13820 to 13860, 20090 to
  20110 and 27610 to 27630, and 14500 to 14502, 35380, 35381, 43190 and, in steps of ten, 51690 to 51720, and 51830, 60580,
  60590, 60600, 70720, 72130, 85330, 85340, 100050, 100060, 100120, 98720, 99680, 114530, 114540, 114560, 114730 and 114800 are
  used), Q-APK from 86 (85 is free below it, 120, 1590 to 1593, 4660 to 4663, 8170, 8190, 8260, 11840, 11880, 16630, 16631,
  22660, 22661, 29940, 37450 to 37452, 45340, 45341, 45390, 53340, 61900, 71250 and, in steps of ten, 82790 to 82820, and 93760
  and 93770, and 108070, 108080 and 122410 are used), Q-GEMS from 69 (100, 2010, 5800, 8430, 12790, 12791, 19940, 19941, 28260,
  38490 and, in steps of ten, 38870 to 38940, and 52540, and 66970 are used), Q-CONAN from 84 (81 is free below it, 1190, 3180,
  10490, 10500, 10510, 20230, 34970 and 49100 are used), Q-CONDA from 88 (78 is free below it, 1590, 1591, 4620, 8170, 8240,
  8280, 12060, 20050, 20060 and, in steps of ten, 28080 to 28100, and 36150, 36220, 36240, 44240, 52480, 52490, 60750, 60770,
  60790, 60830, 69390, 78090, 87330 and, in steps of ten, 98880 to 98910, and 109730, 109740, 109750, 109760, 111830, 111840,
  125220 and 139330 are used), Q-PUB from 65 (100, 310, 2380, 2420, 2421, 9490, 18940 and, in steps of ten, 29510 to 29530, and
  43620, and 59100 are used), Q-GO from 47 (350, 780, 781, 860, 1770, 3600, 5320, 5321, 10790 to 10792, 16940, 16941, 17100,
  23370 to 23373 and 34070, and 36600 and 36620 are used), Q-HELM from 47 (80, 110, 900, 901, 3810, 11660, 20980, 20981, 31990,
  15280 and 46060 are used), Q-GENERIC from 54 (3800, 3801, 11750, 21220, 31150, 41830, 41840, 41860 and 42390 are used), Q-CRAN
  from 124 (5270, 5271, 13290, 21610, 30940 and 45670 are used), Q-HF from 190 (730 to 732, 2440, 3640, 7510, 15490, 25990,
  26000, 40760 and 56220 are used), Q-API from 653 (641 to 649 are free below it, 1160, 1240, 1400 to 1402, 2110, 7100, 7500,
  7501, 13410, 13411, 20900, 20901, 20960, 28600, 36300, 44100, 51940, 52000, 60450, 69930, 94810, 109330, 14910, 15270, 109820
  and 125340 are used), Q-AUTHZ from 474 (471 is free below it, 540, 541, 550, 1140 to 1142, 1180, 1220, 1300, 9100, 9160,
  17000, 25210, 33690, 42960, 52950, 53040, 66410, 15370, 15390 and 15550 are used), ADR from 959, migrations from 00447.
  Q-EP-3280, Q-EP-6670, Q-EP-11780, Q-EP-18010, Q-EP-25990, Q-EP-34700, Q-EP-44200, Q-EP-44290, Q-EP-53990, Q-EP-64020,
  Q-EP-65420, Q-EP-78360, Q-EP-79180, Q-COMPOSER-7450, Q-COMPOSER-7451, Q-COMPOSER-15390, Q-COMPOSER-28910 and, in steps of ten,
  Q-TFP-7780 to Q-TFP-7810, Q-TFP-17370, Q-TFP-27900 and Q-TFP-30630 are used. Builders at work leave a distance of tens above
  the highest number, so a prefix can have gaps; look before taking one. What the security fixes left unused below those stands
  in [security-fixes-plan.md](plans/security-fixes-plan.md#in-work). Unused from before: Q-ARCH-1520, 1521, 1525, 1527, 1538,
  1540, 1547, 1552 and 1553, H-4666, H-4667, H-4668, H-4670, H-4676, H-4683, H-4690 to H-4692, H-4703, H-4706, H-4707, H-4712,
  H-4713, H-4717 to H-4721, H-4724, H-4727 to H-4730, H-4733, H-4734, H-4741, H-4745, H-4746, H-4748, H-4752, Q-OCI-363,
  Q-UI-2549, Q-UI-2556, Q-UI-2561, Q-UI-2599 and Q-UI-2603.

1. **Landed and checked** (each released, its images built, the owner's installation on it with every Deployment ready and no error):
   chain 57 (v0.374.0) to chain 61 (v0.378.0): Conan whole, CRAN-1 to CRAN-4, OLL-FACTS, DEB-QUAD, HEX-2, RED-59, README-1; SW-14 in
   the owner's Flux repository (`3b683cc`); chain 62 (v0.379.0: DL-WHY-1, DL-WHY-4, HEX-4, CRAN-5); chain 63 (v0.380.0: DL-WHY-2,
   DL-WHY-3, CRAN-6, VSX-1 to VSX-5: a failed download keeps its exchanges, trace and earlier attempts and the API answers them to
   their readers; R packages uploaded, deleted, copied and signed on a local CRAN repository; a remote of Open VSX for VS Code and its
   relatives); chain 64 (v0.381.0: DL-WHY-7, DL-WHY-5, CRAN-7, CRAN-10, RED-62), chain 65 (v0.382.0: DL-WHY-6, CRAN-9, CRAN-8),
   chain 66 (v0.383.0: VSX-7, VSX-6, DL-WHY-8, SWITCH-1, SIG-WORDS), chain 67 (v0.384.0: CRAN-11, HEX-3, HEX-5, HEX-1),
   chain 68 (v0.385.0: CRAN-FIX, DL-WHY-9) chain 69 (v0.386.0: BLOB-WHY, BLOB-WHY-2, VSX-8, CRAN-12),
   chain 70 (v0.387.0: HEX-6, VSX-9, RED-67, SIG-ROOT-AGE, DL-PROGRESS), chain 71 (v0.388.0: VSX-10, GAP-48 and the long
   downloads of item 8), chain 72 (v0.389.0: VSX-11, VSX-12, HEX-7, HEX-8, HEX-9, HEX-11) , chain 73 (v0.390.0: DOCS-WEBP, VSX-13,
   HEX-10, HEX-REPLACE, ANON-ROUTE, HEX-CACHE, OFFLINE-NAMES, LIST-JUMP, NUM-WHY) chain 74 (v0.391.0: HEX-12, HEX-13, SIGN-PORT,
   VSX-TRUST, VSX-TOKENURL, FILL-TRUTH, PRE-MARK, SETTING-WORDS, CONAN-12, MIRROR-PRE, POLISH-1, RED-74), chain 75 (v0.392.0) to
   chain 82 (v0.396.0), in item 4.
2. **Red jobs after a release.** A chain that changes an answer several formats share needs the integration area of every format that
   reads it in its gate. Chain 68 lacked `npm` (fixed by chain 69), chain 69 lacked `nuget` (its test looked for the old words of a
   lost file; fixed by chain 70). Chain 67's red render job had two causes in the tests, fixed by RED-67 with chain 70.
   Chain 71's first run held its release back; three commits on it fixed the causes: a connection test that broke off when a second
   TLS handshake started beside the first (a fault of the product, older than the chain), the pinned `jq` of the NuGet clients image that
   Ubuntu's security update had replaced, and a check of the set `vsx` that took Node's ETIMEDOUT for an open network.
   Chain 72's chart reached the Helm repository only on a second run of the Pages build: GitHub's own API answered 503 to the first.
   Chain 74's first run held its release back: a mirror test hung where the pause landed before the read of its second index, and
   `vulnblock` still expected the reasons SETTING-WORDS no longer sends, an area its gate lacked; RED-74's two test commits fixed both
   (v0.391.0), and every gate runs `vulnblock` and the mirror's unit tests as CI runs them.
   Chain 77's release had no chart for 45 minutes: GitHub's API refused one request of "Release Docker & Helm", the chart's job was
   skipped, and `hack/lander/watch.sh` follows Test and Release only. A rerun of the failed jobs published it, and since chain
   79 the script follows that run too.
   Chain 79's run had `e2e (oci)` red: a client took a layer over from the worker's background download of the same image, which the
   upstream sees as two requests; the product did what Q-REPO-510 decides, and the check now counts where only clients fetch (Q-OCI-361).
   The logs of the pods that served are in the leg's artifact under `evidence/kept-pod-logs/`, not in the cluster state, whose pods had
   been replaced since.
   Chain 81's run had one layout job red: a render's walk opened folds one after another without waiting for each to stand still, a
   fault of the walk; chain 82 mended the four places that did so. A render of a ring with retired keys, added late to chain 82, found
   that the next step of a rotation did not say which key file can go.
3. **DL-WHY** ([plans/dl-why-plan.md](plans/dl-why-plan.md), ordered by the owner on 2026-12-20: "Es muss möglich sein, am Fehler zu
   erkennen, was das Problem war … wichtige und hilfreiche technische details zu downloads von Remote-Servern in Browser zu erfahren"):
   DL-WHY-1 to DL-WHY-8 landed (chains 62 to 66); DL-WHY-9 (one sentence for a failure in every place, a bound named by a key of a
   closed list in the reader's language, H-4583 withheld) landed with chain 68: DL-WHY is built whole. BLOB-WHY (the owner's "Option A"
   of 2026-12-21: a file whose every stored copy is damaged answers `blob_unreadable` in its format's error form with the request ID;
   a remote fetches it again) and BLOB-WHY-2 (what it left: a small file damaged at the same length
   answers in the same request, amending Q-STOR-232 by the development agent's decision; the web's sentence; the storage page's word;
   a mirror pass names the damage) landed with chain 69.
4. **Chains 74 and after.** The security review ([SECURITY_REPORT.md](SECURITY_REPORT.md) with
   [security-review/](security-review/)) ended 2026-12-23: 329 findings at the code of `4cbed434e1` (4 High, 58 Medium, 196 Low,
   71 Info), collected and not fixed on his word ("Jetzt also erstmal alles Sammeln ohne direkt zu fixen."). No finding was checked a
   second time and five modules have parts unread (6, 8, 14, 16, 18). The four High landed the same day, the rest is in
   the queue (the head of this section). **Chain 75:** MAVEN-STREAM (a Maven remote's first client receives a main JAR while it
   arrives), CAT-PRE
   (the upstream catalogue and a download decide a pre-release by the mirror's rule), CONAN-13 (a Conan remote marks each revision its
   upstream no longer lists; H-4696), POLISH-2 (dialogs wide enough for a German request ID, a column's help in the card layout, the
   render seed's key times), VSX-CRED (the stage Credential of a VS Code extension remote's test reads the search; H-4674), TIDY-1 (six
   follow-ups of item 7, and `quader migrate` no longer takes the process hooks over), HEX-14 (`curl` in the Hex client image; Mix and
   rebar3 follow a redirect and refuse altered bytes), WORDS-2, WORDS-3 and WORDS-4 (what SETTING-WORDS left: H-4672 ended, H-4671
   narrowed, German titles), RENDER-TOOLS and RENDER-FIX (the render checks; H-4681, H-4682, H-4689), TIDY-2 (catalogue identifiers
   under one heading, the replay's hooks), RESTORE-KEYS (a restore replays a signing key's change and queues its index), REPLAY-KINDS
   (every job kind a format queues is declared; H-4698) and POLISH-3 (the CI screens' empty grant, a registry's signature on a file's
   page, an extension's blocked dependency). **Chain 76:** CODES-SYNC (the docs, the API description and the screens name only the
   refusal codes the server sends, two checks hold them to it, and a refused avatar shows its sentence again), ANSIBLE-TOMB (a
   restore's replay tells a restore's clearing of an Ansible tombstone from an administrator's: a version restored from the trash is
   listed again, a deleted one's bytes are not served; H-4700) and STATUS-422 (the error code list names the status each code is sent
   with; the ceilings of a local repository and Debian's signature gate answer 422; H-4699). **Chain 77:** ANSIBLE-JOURNAL
   and JOURNAL-NPM (after a restore every local Ansible and npm version is listed, served or withheld as at the source, unless the backup
   holds no copy of its bytes; `quader admin npm reinstate` is gone, the trash can is the way back; ADR-917, migration 00341; H-4700 ended,
   H-4704, H-4705 and H-4708 new), RENDER-CHECKS (a German header that keeps a list as cards and a press on what still moves fail a render;
   H-4682 and H-4689 ended, H-4701 new), STATUS-RULES (every refusal of the management API has the status of its kind and names what it
   refuses, a check without exceptions holds it; H-4699 narrowed, H-4702 new) and POLISH-4 (the acts of a Bastion's card stay inside it on
   a phone, marks and hints stand with a gap, a mirror's example in each format's own names). **Chain 78:** JOURNAL-DEB (after a restore a
   local Debian repository lists and serves what the source did; migration 00342; H-4709 new), INDEX-WAIT (no index of a Debian, RPM or
   Alpine repository names a file a restore took out, a held index answers 503; migration 00343; H-4716 new), CLIENT-KEYS (the cache key of
   an e2e set's client images covers that set alone, and a leg builds an image the cache lost; H-4711 new), POLISH-5 (a refused field comes
   into view, a mirror says whether its format takes patterns, a render check for a card's edge; H-4702 narrowed) and BASTION-MENU (the
   Bastion's mode is a toggle, its language a list; the browser's language, then the installation's `config.ui.default_locale`, then
   English: [R-UI-227](../spec/api-and-ui.md#r-ui-227--the-bastions-application-its-addresses-and-its-shell)). **Chain 79:** JOURNAL-OCI and
   JOURNAL-OLLAMA (after a restore a local OCI or Ollama repository serves every tag, manifest, referrer and model as the source did, except
   what the backup never held; `quader admin oci reinstate` and `quader admin ollama reinstate` are gone; migrations 00344 and 00345, format
   contract 34; H-644 and H-3204 ended as a consequence, H-4714, H-4722 and H-4723 new), INDEX-WAIT-2 and RESTORE-FULL (both restore commands
   build every package index in full and withhold an index whose build was pending; Quader's own backups adopt their target again after a
   point-in-time restore; H-4716 ended), PG-INIT (the PostgreSQL of a Compose setup no longer restarts itself when a health check outlives
   its time) and POLISH-6 (the watcher follows the publishing run, whose tags need no answer of GitHub's API; the endpoints as a table; the
   list of all policies shows two projects' policies of one name). **Chain 80:**
   JOURNAL-NUGET (after a restore a local NuGet repository shows every version the backup holds as the source did; H-4705 ended, H-4725
   new), SYMBOL-PUSH (a symbol package in the trash can no longer blocks the push of the next one; every format's deletions follow the one
   journal and `Descriptor.RemovalJournal` is gone, format contract 35; migration 00347), SHARED-LAYER (a layer only deleted Ollama models
   shared leaves with the hourly task `ollama-sweep`; an image or a model deleted twice comes back whole after one deletion was purged; no
   sweep removes a layer below a name that holds a manifest without its record, and a push repairs that record; H-4722 ended, H-4731,
   H-4732 and H-4735 new), FILL-TWICE (the image e2e checks count at a remote only the clients fetch through; what a take-over costs
   is written down; H-4742 new), POLISH-7 and POLISH-8 (the lists of policies, service accounts, users, groups and usage sort by what they show
   and in both directions, an order the API does not have does not compile, a second click closes a menu in Safari, headings and radios
   line up; the nightly's drill `backup-pitr` ends with a backup into its old target; migration 00346). **Chain 81:** TRASH-TWICE (a file deleted twice comes back
   whole in every format, kit check 36, and two files of one version deleted on different days no longer stop the purge of the whole
   installation), TRASH-REST (a deletion that cannot be removed is shown to the administrators with its reason and tried again, and stops
   nobody else's; an image or a model whose stored manifest lost its row is served again after the hourly sweep; the trash can's index and
   the untagged images' query; H-4736 ended, H-4735 narrowed; migration 00348), TAKEOVER (a client waits at most 2 s for a background download
   that is almost done, Q-REPO-731; H-4742 narrowed) and HELD-WAIT (one that gets no byte before the commit anyway waits as long as that
   download moves, Q-REPO-733 and 734; H-4747 new). **Chain 82:** JOURNAL-SIGN (the owner's "B" of
   2026-12-22: every entry of the restore's journal is signed with a key derived from the key ring; a restore applies signed entries alone,
   reports every other object and stops before it changes anything when the ring lacks a key, `--without-journal-key` is the way on; the
   post-restore Job mounts the key ring; the system status says until when a retired key is needed. He was shown A, leave it, and C,
   consecutive numbers that reveal a missing entry, beside it. Nine gaps ended, H-553 narrowed, H-4749 to H-4751 new; migration 00350) and
   POLISH-9 (the list of users sorts by the name it shows, every list takes exactly the orders its description names, client certificates
   stand in the usage overview, the press check for open calls is built and off; H-4701 narrowed, H-4740 new; migration 00349). **Shown to the owner to
   know:** renv sends a package's name and version to `crandb.r-pkg.org` on a restore of an archived version, a private package's
   too; Quader cannot stop a client's own request (H-4613, accepted).
5. **The owner's answers of 2026-12-21**, every question of the night answered: a failure's address follows the consumer view
   (H-4480, "Option A", DL-WHY-8); the project switcher loses its visibility icon ("Option A", SWITCH-1); VS Code is not offered until
   a run with an eligible account shows it works, and a local extension gets no registry signature for now
   ([vsx-plan.md](plans/vsx-plan.md)); Hex's organisation repositories are deferred ([hex-plan.md](plans/hex-plan.md)); nobody
   writes to support@nuget.org, H-4475 stays a documented gap ("Option B"); the Conda upload's success sentence keeps the build string
   `h1234567_0` ("Option A"); BLOB-WHY ("Option A", item 4); CRAN's search keeps byte order after the exact name, as Conda and RPM
   ("Option A"). Shown to him to know: VSX-2's streaming Ed25519 check on `filippo.io/edwards25519` (Q-VSX-39), Conan's version page
   with its tab **Revisions** and the deletion of an unfinished upload through its folder (Q-CONAN-72, Q-CONAN-73). In the
   afternoon: **DL-PROGRESS**, after his running model download showed only an old failure: the queue's columns State and Failure
   become **Status** ("Download im Gange…"), a running row shows a progress bar and its figures, and every bare number says what it is
   in a tooltip ("Das soll eine allgemeine Regel werden, wenn die Zahl aber an anderer Stelle auf der gleichen Seite schon hinreichend
   erklärt wurde, muss es nicht wiederholt werden.", R-UI-300). **SIG-ROOT-AGE**, after the alert `QuaderSignatureTrustRootStale` ("Ja,
   SIG-ROOT-AGE einplanen: Option A"): the root's age counts from the last refresh that confirmed it, Q-SIG-536.
   In the evening, the two gaps of Hex's remote put to him one at a time: H-4644, a release hex.pm lets its publisher replace, "Option C":
   the remote takes the replaced release by itself (against the recommendation to leave it; it amends Q-HEX-74), and H-4645, a new key in
   the settings, "Neuer Schlüssel verwirft die alten Listen sofort": the lists checked with the old key go at once, as they do for a changed
   address; an outage still serves what was checked, without the bound of the signed freshness. And of the bare "50" beside the title **Upstream registries**: "Eine nicht näher erleuterte Zahl. Wir hatten
   darüber gesprochen.", and "Es soll seperat die Anzahl der Registry-Formate und die Anzahl der mitgelieferten Zentralen Registry
   angezeigt werden.": NUM-WHY shows both figures with their words, gives every bare number of the app its sentence, and makes a count
   beside a title impossible without one. Its renders and VSX-13's were sent to him the same night; the German plural "zentrale
   Registrys" (the dictionary's) he confirmed on 2026-12-22: "\"zentrale Registrys\" passt".
   On 2026-12-22, H-4685 (ovsx's token in a URL behind a Bastion and on a closed endpoint): "Option B, wir sind nicht verantwortlich
   für schlecht konfigurierte Reverse-Proxys oder schlecht konfiguriertes Logging" ([decisions.md](decisions.md#2026-12-22--ovsxs-token-in-a-url-stays-the-clients-behind-a-bastion-and-on-a-closed-endpoint)).
6. **Item 9, the open gaps, released into the current fix run** (the owner, 2026-12-25: "Ist hiermit teil der aktuellen Session.
   Plan das also in den aktuellen fix lauf mit ein. Wir wollen uns die ganze nächste Woche um die Fixes kümmern.",
   [decisions.md](decisions.md#2026-12-25--the-88-packages-of-the-gaps-plan-belong-to-the-current-fix-run)). The plan is
   [plans/gaps-plan.md](plans/gaps-plan.md): on 2026-12-21 six read-only triagers decided all 1,410 open headings at
   `05ce724f4`, one file per group ([plans/gaps-triage/](plans/gaps-triage/README.md)), and a consolidating planner checked 57
   rows in the code and wrote 89 packages, GAP-1 to GAP-89, about 173.5 builder-days [I], data and security first. GAP-48 landed
   with chain 71, GAP-49 with chain 30, GAP-23 with chain 31, GAP-50 and GAP-39 with chain 33 GAP-90, GAP-13, GAP-14 and GAP-18
   with chain 35, GAP-21 and GAP-98 with chain 36, GAP-99 with chain 37, GAP-37, GAP-7, GAP-10, GAP-36 and GAP-41 with chain 39,
   GAP-35, GAP-74 and GAP-12 with chain 40, GAP-6 with chain 42, GAP-24, GAP-25, GAP-15 and the rest of GAP-67 with chain 43,
   GAP-33 and GAP-9 with chain 44, GAP-38, GAP-65, GAP-26 and GAP-3 with chain 45, GAP-17 and GAP-27 with chain 46, GAP-61,
   GAP-29 and GAP-19 with chain 47, GAP-16, GAP-59, GAP-30 and GAP-44 with chain 48, GAP-45, GAP-62, GAP-77, GAP-34, GAP-5,
   GAP-68, GAP-58 and GAP-63 with chain 49, GAP-42, GAP-75, GAP-2, the rest of GAP-46 and GAP-100 with chain 50, GAP-8, GAP-28,
   GAP-31, GAP-40, GAP-78 and GAP-57 with chain 51, GAP-81, GAP-82, GAP-83 and GAP-94 with chain 52, GAP-84, GAP-85, GAP-86,
   GAP-92, GAP-93 and GAP-97 with chain 53, GAP-32, GAP-56, GAP-87, GAP-88 and GAP-89 with chain 54, GAP-69 and GAP-76 with
   chain 55, GAP-1, GAP-11 and GAP-70 with chain 56, GAP-55, GAP-66 and GAP-91 with chain 57, GAP-52, GAP-72 and GAP-73 with
   chain 58, GAP-71 with chain 59, GAP-4 and GAP-96 with chain 60, GAP-51 with chain 61, GAP-47 with chain 62, GAP-20 and GAP-80
   with chain 63, GAP-53, GAP-54, GAP-60, GAP-79 and GAP-95 with chain 64, and beside the packages H-746 and H-3144 (item 8);
   GAP-22 ended with its first part; 2 are left, with the eight the triage of 2026-12-26 added and the three he pulled the same
   day. A planner read them against `main` on 2026-12-25 ([the result](plans/gaps-plan.md#read-against-main-on-2026-12-25)):
   1,527 open headings that day (1,167 with chain 91), 81 of them without a triage row; 87 packages to build then in 99 builds,
   in fourteen lanes beside the list of the follow-ups, at most four builders at once. They add about 2.0 to 3.4 days, and the
   whole run ends after about 4.0 to 5.6 days if it goes on through the nights [I]. GAP-49 took one builder about an hour.
   GAP-22a and GAP-51a, which let something real through, and GAP-18b landed with chain 33. With chain 34 landed GAP-51c,
   GAP-21a and GAP-21c, with chain 38 GAP-4a and GAP-73a, with chain 40 GAP-67a, with chain 48 the first part of GAP-46, with
   chain 55 GAP-1a, with chain 56 GAP-72b, with chain 59 GAP-20a, with chain 60 GAP-79a, with chain 61 GAP-53a, with chain 62
   GAP-60b ([the sections](plans/gaps-plan.md#packages)). The 30 headings nobody had triaged
   [were read the same night](plans/gaps-plan.md#the-30-headings-triaged-on-2026-12-26): 16 stay as accepted limits, 5 belong to
   packages of the plan, and 9 make the new packages GAP-90 to GAP-97. No package waits for a discussion of its own any more;
   that rule of his of 2026-12-21 is replaced. The plan's question on the parked items is answered whole
   ([decisions.md](decisions.md#2026-12-26--four-of-the-parked-gaps-are-built-three-stay-parked)), and what a package changes is
   shown to him.
7. **Follow-ups found tonight:** a changelog shown as Markdown (FOLLOW-1's item 3, its own package); an upstream's deprecation in the
   control manifest goes to the owner with VSX-9's screens; the manual's page of remote downloads is at its word limit;
   DebRemoteHoldsName and RpmRemoteHoldsName are tested offline only; the manual's page of upstream registries does not name the two
   figures (at its word limit); from chain 74:
   a streamed fill's cut answer is not checked per real client, nor behind a Bastion; the plan's rest of a suite whose release expired
   (with H-744). From chain 75: the
   dialog-width lint rule reads the source only. From chain 77:
   the press check judges animations only (H-4701, one measured pass over every screen first); a token rotation's and the
   download preview's refusals stand in the general notice, left so.
   From chain 78: the check of a card's edge does not see a card without a border, left so until one exists; the
   Bastion's top bar is checked in Chromium only. From chain 79:
   From chain 80:
   large files of a format that streams and is not staged are still cut and fetched
   again (H-4742): read `quader_remote_takeover_discarded_bytes_total` of an installation before anything more is built. From chain 81: a failing batch of
   metadata documents still ends its repository's part of `remote-cache-cleanup`, and a failed sweep's result does not say what it removed,
   though comments of the OCI, Maven and Ollama sweeps say so. From chain 82:
   The press check for
   open calls goes on for good once two or three whole passes with `UI_RENDERS_PRESS_CALLS=1` name nothing (H-4701). The usage overview shows
   no arrow for its default order.
8. **Long downloads, resumable and beside each other** (the owner, 2026-12-21: "Besonders die langläufer transaktionen müssen so gebaut
   sein, dass der Zustand des Downloads ohne viel Verlust wieder aufgenommen werden kann. Es wäre mir auch wichtig, dass ein Worker
   mehrere Threads sollcher Downloads ausführen kann, um nicht durch ein Downlaod blockiert werden zu können. Max Threads soll im Helm
   Chart einstellbar sein, und zwischen max-threads und 1 kann ein Admin zur Laufzeit wählen. Irgendwie wäre eine Anzeigt der
   Aggregierten Download geschwindigkeit pro Worker auch ganz nett im Admin Backend.", and: "H-3144 auch reinnehmen"). Four packages,
   all landed with chain 71: GAP-48 (a Debian index is parsed in short transactions with a cursor), DEB-RESUME (H-746: a cut index
   step continues at the cursor, and packages are stored while later indexes are read), FILL-RESUME (H-3144: a large file's fill cut
   by a rollout, a dead worker or a client that goes first continues from the parts already stored) and WORKER-SLOTS (`worker.slots`
   in the chart as the maximum, an administrator's choice from 1 to it at run time on the system status page, the speed, busy slots
   and queue per worker; an upstream's background share divided among the workers; the chart refuses a worker whose memory limit does
   not hold every long run at its peak, unless `worker.slotsMemoryCheck` is off: "Aber sie muss abschaltbar sein, über ein Helm Flag
   kann es abgeschaltet werden. Default ist natütlich ein"). The owner raised his workers' limit to 1Gi for it. **Left:** the memory
   of a `mirror` slot is measured on an npm pass alone, and a Debian pass now parses an index while it stores packages (to measure);
   image scanning's 512 MiB in a worker is not in the check; a run on a cluster with a real rollout.

**The session before.** The session that started on 2026-12-17 at 23:20 ended on 2026-12-20 at about 17:30, on the owner's word ("Wir
wollen diese Session jetzt gleich schließen"), with chain 54 landed (the themes Cold and Warm; v0.371.0). In this order:

1. **Chains 55 and 56 are checked** (2026-12-20, v0.372.0 and v0.373.0): every job green but chain 56's `e2e (access-long)`, whose 76 tests
   passed and whose upload of the k6 logs failed on the artifact service's `ECONNRESET`; fixed in chain 57 (diagnostic uploads carry
   `continue-on-error`, `uploads_test.go`). The owner's installation, its Bastion and quader-docs run v0.373.0, all Deployments ready.
2. **What RENDER-RACE left** (landed, v0.371.1: findings of equal severity list last found first; a render fails when its screen changes
   something on the server): reads that change something, such as the images of a model's card, which count as downloads, are not watched;
   answer them in the browser when a shot flips.
3. **Chain 57** (`landing-chain57` in worktree `landing3`, in the gate since 21:50): PUB-11, CONAN-6 and CONAN-5 joined, the upload fix,
   DOCS-GEN, the generated pages again and the test cost sections numbered once each. OLL-FACTS follows as chain 58, after the owner has
   seen its page.
4. Then at low priority CONAN-7 to CONAN-11; the follow-ups DOCS-GEN (the per-format tables generated from `formats.CapabilitiesOf`), `HELP_TOPICS` for every format, a developer
   page for Hugging Face, and the other "Left:" lines of the notes below; SW-14 (pin the `apps/quader` digests in the owner's Flux
   repository; delta is back since 2026-12-20); UI-SMALL. The plans of CRAN, editor extensions and Hex are being written (planners,
   2026-12-20); they are built after Conan and after item 9, in that order.
5. Item 9, the open `H-…` gaps, is next week and starts on the owner's word.

Rules the owner set in this session (also in rules.md and builder-brief.md where they bind builders): every feature or fix updates
`docs/` and `docs/manual` in the same change, cross-cutting format lists included, in short sentences; the lander is the manager —
building and auditing go to builders, briefed, landed and reported; a decision about colours or looks goes to him as a private page of
real renders of each option, never as values in a message; a `docs:` chain releases nothing (only `fix` and `feat` do), so a
docs-only change reaches quader-docs with the next release. Decided by him on 2026-12-20 ([decisions.md](decisions.md)): the formats CRAN, editor extensions
and Hex are planned; Renovate proposes Syft and Grype on any day (with chain 57); the landed remote branches are deleted (14, see
the in-work note); the apk and Conda **Upload** button is the package UI-SMALL, the project switcher without its visibility icon is rendered for him first and changes only on his look;
the points under "Open with the owner's
word" below. The workstation: after a restart the integration stack needs `make integration-up` in the main checkout; another
project's Playwright can remove 1.64.1's browsers (`cd web && npx playwright install chromium firefox webkit`); a landing worktree
needs `make terraform` once for the `tfprovider` integration step.

**Its first part.** The session that started on 2026-12-17 at 23:20 ("mach bitte bei docs/projektplan/open.md weiter, unter „Resume
here“") ended on 2026-12-18 at about 15:50 with item 8 built whole: the RPM, apk, conda and Cargo plans and the features and fixes
their packages left, chains 6 to 18, v0.338.0 to v0.347.1, which the owner's installation runs. The next topic is item 9, the open
gaps; it starts on the owner's word. Item 8's new registries and the UI fixes:

- **Landed:** chain 6 (UI-8, HELM-P under the name HELM-PRESET, CARGO-9, APK-8; v0.338.0), chain 7 (RPM-11, CONDA-11; v0.339.0), chain
  8 (RPM-12 and APK-10, the e2e sets `rpm` and `apk`; FIX-2; v0.339.1), chain 9 (CONDA-12, RPM-9; v0.340.0), chain 10 (FIX-4, APK-6;
  v0.341.0), chain 11 (APK-7, CONDA-14, RPM-13 and the fix of chain 10's red `e2e (rpm)`; v0.342.0), chain 12 (CONDA-13: the e2e set `conda`, port 8130, the setup naming a preset channel only while it is on, Q-CONDA-71 to
  Q-CONDA-73, ADR-717, H-4169 closed; CARGO-10: the e2e set `cargo`, port 8131, Q-CARGO-68; `format-conda` in lane 2, `format-cargo`
  in lane 3 after `format-rpm`; v0.342.1) and chain 13 (SIG-UK: the remotes' upstream keys of RPM and apk check their packages'
  signatures, the shipped anchors `rocky-keys`, `almalinux-keys` and `centos-stream-keys`, Q-SIG-515, Q-SIG-516, H-4165 and H-4168
  closed; CONDA-VN: a caller who reads only some names is served them through a Conda virtual and a Cargo virtual's search, and the
  resolution explanation decides such a member as the request does, `PathInfo.NameFiltered`, Q-CONDA-74, Q-CONDA-75, Q-AUTHZ-456,
  ADR-319 extended; the lander's watcher follows the Test and Release run, §3; v0.343.0) and chain 14 (FIX-3: a card's name keeps
  its room and a long action moves under it, the renders' timer wait, Hugging Face's `private`, Q-UI-2374 to Q-UI-2377, H-4161
  closed; PGP-V3: version 3 OpenPGP signatures read by one shared reader, openSUSE's preset with its key and the anchor
  `opensuse-keys`, CentOS Stream 9's packages verified, a signature without fingerprint named by its key ID, Q-RPM-89, Q-RPM-90,
  Q-SIG-517, ADR-720, H-4126 closed, H-4173 narrowed to AlmaLinux 8,
  H-4176 new; VULN-REL: the KEV and EPSS joins read a record's
  `upstream` CVEs, a CVE in the findings search and the export's `upstream` column, migration 00309, Q-VULN-391, Q-VULN-392,
  ADR-721, H-4158 closed, H-4177 new; v0.344.0) and chain 15 (RPM-EP: an endpoint with rules serves an RPM local's or virtual's
  metadata cut to what it exposes and signed at the request, a remote exposed whole, `ExposureDimensions.Whole` and `.Documents`, on an
  endpoint that does not fill a virtual's cut lists only what its remote members cache, Q-RPM-91 to Q-RPM-93, Q-RPM-96, Q-EP-115,
  Q-ARCH-1358, ADR-722, H-4160 closed, H-4136 narrowed, H-4178 and H-4182 new; SUSE-KEYS: SUSE's three package keys as the anchor
  `suse-keys` and openSUSE's two Backports keys in `opensuse-keys` and the preset, Q-RPM-97, Q-SIG-519, Q-SIG-520, H-4176 closed;
  NAME-INDEX: Helm's `index.yaml` and an Ansible remote's root, lookup and search filtered by name for a caller who reads only some, a
  policy that narrows a Debian, RPM or apk repository by package warns, R-AUTHZ-045, `catalog.Facts.WholeIndex`, Q-HELM-43, Q-HELM-44,
  Q-ANS-168, Q-AUTHZ-457, Q-AUTHZ-458, ADR-724, H-4174 narrowed, H-4180 and H-4183 new; v0.345.0) and chain 16 (KIT-CEIL: the
  format kit decides a request on an endpoint with rules with the server's own code, `authz.RepositoryExposure`, Q-ARCH-1359, H-4185
  to H-4187 new; RPM-KEYS-FORM: an RPM remote's connection test names an upstream that signs while no key is entered and offers the key
  that verifies it, the one Quader ships first, a version 3 signature counted as signed, the remote's settings page says so,
  Q-RPM-94, Q-RPM-95, Q-RPM-100, Q-REPO-678, Q-UI-2378, Q-UI-2379, ADR-723, H-4152 closed, H-4179 new; RPM-CUT: the cached-only cut
  for a caller who may not fill and on an endpoint that does not fill, one cut per key in flight (`RenditionCache.Load`), the
  members' caches followed once per period, Q-RPM-98, Q-RPM-99, Q-ARCH-1360, ADR-725, H-4136 closed, H-4182 narrowed, H-4188 new;
  EP-FIX: a rule of a format without the versions dimension, apk's packages and ClamAV's databases served on an endpoint with rules,
  Go's checksum relay there and for a caller whose grants name modules, `ExposureDimensions.RepositoryPaths`, Q-EP-117, Q-EP-118,
  Q-AUTHZ-460, ADR-726, H-4186, H-4187 and H-4190 closed, H-4185 narrowed; UI-HANG: the npm remote's tab Upstream renders as two
  screens, a render's call to the internet fails its screen, `UI_LOOPBACK_ONLY`, Q-UI-2380, Q-UI-2381, H-4189 new; the lander's
  watcher reports a cancelled job; v0.346.0) and chain 17 (APK-EP: an endpoint with rules serves a local or virtual apk repository's
  `APKINDEX.tar.gz` and `Packages.adb` cut to what it exposes and signed, one cut per key in flight, a remote exposed whole, the
  versions dimension, a virtual lists a remote member's stored packages to a caller who may not fill it, the kit's host joins renders
  in flight, Q-APK-74 to Q-APK-76, H-4185 closed, H-4192 new; NAME-WARN: token scopes and a CI mapping's grants that name packages of
  a Debian, RPM or apk repository get R-AUTHZ-045's warning, the token form and a device's command-line login before the token
  exists, `POST /api/v1/authz/validate-token-scope`, the warning counts only what the token's owner or the mapping's saver may read,
  the manual's permissions page, the hint under the self-renewal box no longer over its label, Q-AUTHZ-459, Q-AUTHZ-461; v0.347.0)
  and chain 18 (SIG-WAKE: the run of a job waits for every enqueue that shared its row, whatever the row's mode, so a signature check,
  a signing or a malware scan an upload asks for no longer waits for the next scheduled run, for every format; a scheduled task's job
  carries its kind's dedup mode; a test that waits for a signature verdict names the signatures and their jobs when it times out;
  Q-ARCH-1361; v0.347.1) and chain 19 (HELM-GONE: `upstream/jetstack`, `upstream/argo` and `upstream/grafana` are removed from every
  installation: migration 00310 relabels exactly these three retired presets as system repositories, and the reconcile of the same
  `quader migrate` removes them by the deletion every repository has, with `repository.deleted`, their virtual members detached and the
  deletion job; the retire mechanism is unchanged, `retiredPresetIDs` empty; Q-HELM-45; v0.347.2, on the owner's installation the three removed with `repository.deleted`) and
  chain 20 (ANACONDA-MARK: a provider's terms beside a registry are a red mark of the visibility icon's size whose tooltip is the note
  and which links the terms, no added height, Q-UI-2322; GEMS-1: a token sent without a scheme is named `bare_token` in metrics, logs
  and the audit, and a Bastion reads it for RubyGems too, ADR-740; GEMS-2: the remote engine refreshes a document its upstream only
  appends to by its new tail, `formats.AppendOnlyDocuments`, a `200` stored whole, ADR-741; COMPOSER-1: Composer's names, versions,
  constraints, minified metadata lists, archives and entries read as Composer's own code reads them, Q-COMPOSER-33; NV2-1: the leaf
  `nuget/odata` reads v2 queries and writes the service document, `$metadata`, feeds and entries, Q-NUGET-233 to Q-NUGET-236,
  H-4204; v0.348.0) and chain 21 (GEMS-3: RubyGems' leaves read a `.gem` within its bounds and write the compact index, the specs files
  and the `.rz` as Ruby writes them, Q-GEMS-34 to Q-GEMS-36; NV2-3: NuGet packages of PowerShell and Chocolatey are recognised as such,
  `owners`, Chocolatey's five URLs and its scripts kept; NV2-4: a NuGet remote serves a v2 upstream such as the PowerShell Gallery or
  Chocolatey, and a v2 remote beside a local shadows a first push through the optional `formats.ShadowProber`, its gap H-4207 closed
  before landing, Q-NUGET-237 to Q-NUGET-239, ADR-731, H-4206; SBT-2: Quader stamps each base-version publish of sbt 1 as a build,
  `snapshot_not_timestamped` gone, H-3412 closed, H-4255, migration 00311; SBT-3: the setup contract's `<package-head>`, Q-ARCH-1380,
  ADR-745; v0.349.0) and chain 22 (NV2-2: a local NuGet repository answers the v2 feed, so PowerShell and Chocolatey clients find,
  install, push and delete its packages; COMPOSER-2: a local Composer repository takes archives by upload and serves them to Composer,
  Q-COMPOSER-34, migration 00312; the two test fixes of chain 20's CI; v0.350.0) and chain 23 (GEMS-4: a local RubyGems repository
  takes `gem push` and serves the index Bundler and `gem install` read, with yank and unyank, Q-GEMS-37, Q-GEMS-38, migration 00313;
  NV2-5: every NuGet remote and virtual repository answers the v2 feed, Q-NUGET-240, H-4205, H-4206 closed; NV2-6: the PowerShell
  Gallery and Chocolatey are presets of NuGet, Q-NUGET-245, ADR-748; v0.351.0) and chain 24 (OLL-LOOKUP: an Ollama lookup by name
  lists the tags ollama.com shows and marks a cloud model, which runs at the provider; a model's parameter count is written with its
  word; Q-OLL-65 to Q-OLL-68, Q-UI-2387, Q-UI-2388, ADR-750, H-4258, H-3114 narrowed to the other upstreams; NV2-7: PowerShell and
  Chocolatey get their setup and install commands, a Chocolatey package's page its addresses and scripts, Q-NUGET-249, Q-NUGET-250,
  ADR-749; v0.352.0) and chain 25 (SBT-1: a Maven remote serves an sbt plugin's legacy file names, a local refuses them; COMPOSER-3:
  abandoned, delete, restore, copy and move of Composer versions, Q-COMPOSER-35, migration 00314; SBT-4: sbt's own setup tab and
  guide; LOOKUP-AUDIT: a first lookup on a remote finds what its upstream offers, a pasted install command or package page included,
  156 lookups over 32 presets measured, Q-CUR-286 to Q-CUR-295, Q-UI-2389, Q-UI-2390, ADR-751, ADR-752, H-4259 to H-4262; released
  with chain 26, its own run having lost a runner, §2) and chain 26 (OLL-LOOKUP's third commit: a cloud model's row offers no download
  into the cache; GEMS-5: a local RubyGems repository deletes, restores, copies and moves its gems and checks their signatures as the
  scheme `gem-x509`, Q-GEMS-39, Q-GEMS-40, migration 00315; GITLAB-TLS: a remote on macOS trusts an upstream the system trusts, also
  when `SSL_CERT_FILE` names another bundle, Q-REPO-680, ADR-753, H-4263; v0.353.0, with chain 25) and chain 27 (HELM-INDEX: a Helm
  remote that holds no index yet reads its upstream's index once for lookups and search and keeps it parsed per replica until it
  changes, storing nothing, Q-CUR-296, ADR-754, H-4259 closed, H-4261 narrowed; v0.354.0) and chain 28 (COMPOSER-4: a Composer remote
  serves Packagist, Drupal or any Composer repository, every archive fetched once and kept, Q-COMPOSER-36, Q-COMPOSER-37, ADR-735,
  H-4224, migration 00316; INDEX-ON-DEMAND: a first lookup on a Debian, RPM or Alpine remote reads the package index it needs, Q-CUR-297,
  Q-CUR-298, Q-UI-2391, ADR-755, H-4265, H-4260 narrowed; NUGET-READ: a NuGet remote finds what nuget.org, the PowerShell Gallery and
  Chocolatey offer, a pasted command or page included, Q-NUGET-251 to Q-NUGET-253, ADR-756, H-4266, H-4262 closed; v0.355.0) and
  chain 29 (COMPOSER-READ: a Composer remote finds a package from a pasted command or page, and the Drupal preset answers, Q-COMPOSER-38,
  Q-COMPOSER-39; NPM-FLUSH-LOGIN: the npm end-to-end login types each answer once npm asks for it; the UI development backend names
  the file of its break-glass password instead of printing it; v0.356.0) and chain 30 (CI-WEB-OOM: the web tests take as many workers
  as the job's memory holds; RENOVATE: Renovate opens its weekly updates again and raises the release image's base on any day;
  LOOKUP-POLISH: an image's signature, attestation and SBOM tags flag the tag they belong to instead of standing first as versions, a
  role is shown by its owner and name, the texts say `422`, Q-OCI-353, Q-ANS-169, ADR-757, H-4268; v0.357.0) and chain 31 (OLL-SHADOW:
  a first push no longer takes the name of a model ollama.com lists without a `latest` tag, Q-OLL-69, Q-OLL-70, ADR-758, H-4271;
  NUGET-FOLLOW: a Chocolatey package's description shows as its README, a lookup on a v2 feed reads the pages the remote holds,
  Q-NUGET-254, Q-NUGET-255, H-4266 narrowed; OCI-PAGES: an image with thousands of tags is found on the first lookup and read on where
  its read stopped, Q-OCI-354, Q-OCI-355, Q-CUR-299, Q-UI-2392, ADR-759, H-4272; v0.358.0) and chain 32 (SPEC-STATUS: the
  specification's index and route table say which formats are built; LOOKUP-ROOTS: a lookup on an RPM or Alpine remote reads its roots
  or directories one after another until one lists the package, Q-CUR-301, Q-CUR-302, Q-UI-2394, Q-RPM-101, Q-APK-77, ADR-760, H-4273,
  format contract 28; COMPOSER-5: a Composer remote searches Packagist and Drupal and names versions as Packagist does, Q-COMPOSER-40 to
  Q-COMPOSER-42, H-4225, ADR-761, H-4224 closed; the README counts twenty formats; its release skipped after a timed-out cache restore of the lint, released with chain 33) and chain 33 (HASH-TAGS: an image's tags
  that are commit hashes, such as the hundreds of ghcr.io's `sigstore/cosign/cosign`, stand as a detail and not as version names,
  Q-OCI-356, Q-UI-2395, ADR-764; COMPOSER-6: Composer reads the security advisories of a Quader repository, so an update skips affected
  versions and `composer audit` lists them, Q-COMPOSER-43, Q-COMPOSER-44, H-4276; v0.359.0) and chain 34 (GEMS-6 to GEMS-9: a RubyGems
  remote caches rubygems.org for `gem` and Bundler with its connection test, search and mirror, a gem version shows its dependencies,
  Ruby, platforms and advisories, and a virtual serves one index a job appends to, Q-GEMS-41–44, Q-GEMS-49–54, ADR-763, H-4279, H-4281,
  migration 00317; COMPOSER-7 and COMPOSER-8: a Composer version's dependencies, README and PHP grade, and the Composer virtual,
  Q-COMPOSER-45, Q-COMPOSER-46, Q-COMPOSER-48–50, H-4278; REPO-OFF: a registry switched off in the admin area is shown nowhere in the
  main area, Q-UI-2396, Q-UI-2397, ADR-770; DOCS-DROP: Terraform state backends, version-control archives and Git LFS leave the
  documentation; STAMP-FIX: a Composer remote dates a changed document after the one before; a package's name in a repository's list
  breaks after its slash; its release skipped on the translation files' stale location notes, released with chain 35) and chain 35
  (NV2-8: PowerShell and Chocolatey run their setup snippets against the v2 feed in the e2e set `nuget`, H-4283; COMPOSER-9: Composer's
  setup, the upload with its version field and the abandoned package's banner, Q-COMPOSER-51–53, H-4284; LATEST-COMMIT: an image's
  Latest is its newest named tag, a commit tag only where it has no other, Q-OCI-357, H-4285; UI-FOLLOW: the list badge says Composer's
  "Abandoned", the Bastion names PowerShell and Chocolatey; its release skipped on three web unit tests that a Composer test broke by
  renaming a shared fixture, red only with the pipeline's three workers, released with chain 36) and chain 36 (GEMS-10: RubyGems' setup
  for Bundler and `gem`, the upload, the version list's platforms; SBT-5: sbt's case in the e2e set `maven`, Q-MVN-62; COMPOSER-10: the
  e2e set `composer`; GEMS-REINDEX: a reindex of a virtual RubyGems repository, or of a remote with rules, rewrites its build whole,
  Q-REPO-681, ADR-775; BASTION-CATALOGUE: a Bastion reads its formats and clients from the main installation's catalogue, so no public
  repository's Set up client waits for good, Q-BAS-590; a package fixture of the web tests adds a copy, and the lander's gate runs the web
  tests with the pipeline's three workers; v0.360.0) and chain 37 (SPEC-STATUS-2: the formats' requirement status lines against the
  code; SPEC-FOLLOW: a remote apk repository without keys answers `apk_no_keys`, a RubyGems remote's fill records dependencies and
  Ruby, the promotion of a next signing key says for how many days it was announced, Q-UI-2406; RPM-REINDEX: a virtual RPM
  repository's reindex is accepted, and the index panel offers a rebuild only where the server accepts it, Q-RPM-102, Q-UI-2405;
  GEMS-11: the e2e set `rubygems`; v0.361.0) and chain 38 (NV2-FOLLOW: a NuGet v2 remote's fill queues no describe job, the view
  refresh reads the feed's pages, the `.nuspec` comes from the cached `.nupkg`, Q-NUGET-256, Q-NUGET-257; INDEX-PANEL: the section
  Indexes stands where the server answers with a state or a rebuild, `<quader-index-rebuild>`, the catalogue's field `reindex`,
  Q-REPO-682, Q-UI-2407; GEMS-RACE: a gem a RubyGems remote checked is recorded as checked and one it did not check as unchecked, by
  the digests the fill was held to (`CommitEvent.Verified`, Q-GEMS-55, Q-ARCH-1381, ADR-783); the plans of Hugging Face datasets,
  Conan and pub; v0.362.0) and chain 39 (INDEX-FOLLOW: the Indexes section's hint says what it shows, one read of `GET …/reindex`
  per page, the path explainer's example fits the format, Q-UI-2408; EXPLAIN-PATH: the explanation of a path reads the file the format
  stores, `formats.StoredPather`, H-4296 closed, Q-REPO-689, ADR-797; HELD-FOLLOW: a Composer remote records an archive only with an
  entry that names the checksum it was checked against, the kit's check 28 holds every planned fill to the announced digests,
  Q-COMPOSER-54, Q-ARCH-1388; HFDS-1: Hugging Face datasets' kind, names, paths and route twins; the internal level says that external
  users read it as members or through a policy, not that they are barred (the owner, 2026-12-19: "Alle internen haben Zugriff, externe
  müssen separat hinzugefügt werden. Sie sind nicht per se verboten, nur nicht automatisch includiert"); released with chain 40) and chain 40
  (COMPOSER-SAMEADDR: a Composer remote serves, decides and records each version of an upstream archive at an address of its own,
  Q-COMPOSER-55; ANNOUNCE-DIGESTS: an Alpine remote no longer accepts a checksum policy that refuses every package, the kit fails a
  format that admits `require` but announces no digest, NuGet v3's choice written, Q-APK-78, Q-NUGET-258, Q-ARCH-1389; STORED-PATH-2:
  npm and Hugging Face say which file they store for a client's path, the kit's `storedPlans` holds every virtual format, a refusal
  offers no Retry on any screen, Q-REPO-690, Q-NPM-129, Q-HF-182, Q-UI-2409; the image's web stage copies the examples table the
  path explainer imports, which chain 39's release image could not find, and a unit test of R-ARCH-003 finds such an import; v0.363.0)
  and chain 41 (EXPLAIN-FOLLOW: the explanation names the stored file it read, npm's external path is refused as handed on, the file
  page's and the documentation search's refusals say what to change, Q-REPO-691, Q-UI-2410, Q-NPM-130; KIT-TAMPER: the format kit
  shows per format which check refuses other bytes under a planned file's name, Q-ARCH-1390; HFDS-2: a Hugging Face remote reads
  datasets and fetches only a dataset's card ahead; CARD-COPY: a version page shows the card another repository holds of the same
  commit, `formats.ViewData.ContentKey`, Q-UI-2411, ADR-803; HFDS-3: a local Hugging Face repository takes datasets beside its models,
  migration 00318; v0.364.0) and chain 42 (HFDS-4: Hugging Face datasets through a virtual repository and the catalogue,
  `model_exists` renamed `package_exists`, Q-HF-151; CARD-FOLLOW: a version page shows what another repository's copy of the same
  crate, npm tarball or Ollama model holds, `ViewData.Incomplete`, Q-UI-2413, ADR-805, H-4372; KIT-ENCODED: the kit asks a path with
  an encoded "/" as a client sends it; NPM-COPY: a version copied out of an npm remote keeps its README, the describe job stores the
  README's text, H-2092 closed, Q-NPM-131; v0.365.0) and chain 43 (HFDS-5: a Hugging Face dataset's version shows its licence, tasks
  and number of rows, a search of one kind that answers `404` ends that kind only; COPY-WORDS: a copy refused because its remote
  source is not described yet queues that description itself, Q-NPM-132; HFDS-7: the Hugging Face end-to-end set reads a dataset and
  uploads one with `hf`; COPY-CODE: such a copy answers the code `not_described_yet` and the copy dialog offers to copy again,
  Q-NPM-133, Q-UI-2414; v0.366.0) and chain 44 (AUDIT-FILTER: the audit log's refused filter says what reads the list again, its
  filter chips are never cut, the layout check `label-cut` finds a control's words cut by an ellipsis, Q-UI-2412; HFDS-6: a Hugging Face
  dataset gets its own pages, its upload and the client setup with `datasets`, Q-HF-152; COPY-NOTYET: a version the copy dialog waits
  for says "not yet" instead of a red "refused", Q-UI-2415; v0.367.0) and chain 45 (PUB-1: the Bastion answers in the error shape
  `pub`, the interface version 31, ADR-792; PUB-3: the leaves `pubspec` and `archive` read a package archive and its pubspec as the
  client does, Q-PUB-34–36; PUB-2: the leaves `names` and `pubver` read names, versions and constraints, Q-PUB-37; v0.368.0) and chain 46 (YAMLSCAN: RubyGems and pub bound a YAML document's tree with one shared leaf;
  SIG-WAKE: a file stored a moment after another no longer waits up to ten minutes for its receipt attestation, the signing job reads
  its due rows and its next waiting row in one transaction, Q-SIG-521; v0.368.1) and chain 47 (HFDS-FOLLOW: a version's commands button
  is named by the version's name, never a commit's hash, and the render check `hash-primary` reads accessible names; a Python script of
  the setup is coloured as Python; a panel below its button is as tall as its tab; the datasets' e2e case takes its commands from the
  setup, Q-UI-2417; SIG-FOLLOW: a signing key that fails to open is tried again by the job's backoff within seconds, Q-SIG-522; a
  mirror pass's fill and the grade job's waker no longer miss work that comes due while they read, Q-ARCH-1391; v0.369.0) and chain 48
  (COPY-NAME: the copy dialog names an image's commit tag by its name, never by its hash, R-UI-013, Q-UI-2395; COMMIT-TAG-WORDS: an image
  pushed today is "Commit-Tag von heute 20:59 Uhr", "Commit tag from today 20:59", Q-UI-2418; SIG-HELD: a worker started after the
  signing key's files changed leaves the run to a worker that holds the current key, and a woken signing job has 3 attempts, not 10,
  Q-SIG-523; v0.369.1) and chain 49 (LABEL-SCOPE: the layout checks `clipped` and `label-cut` measure the whole page and count links,
  options and menu items, and a cut name in the project switcher, a search suggestion or a picker's option offers its whole text,
  Q-UI-2416; ATTEMPTS and KIND-DECL: a job kind written outside a replica's registry is declared once at package level, checked by an
  architecture test, so a malware scan or a signature check an upload starts has the 3 attempts of its scheduled run, Q-ARCH-1392,
  ADR-810; TODAY-WORDS: a time of today reads "today" inside a sentence and "Heute" after a colon, Q-UI-2419, Q-HF-183; NEXT-RUN: a
  cleanup rule's next run reads "Next run"; v0.369.2) and chain 50 (pub with the classes local and remote: `dart pub publish` and
  `dart pub get` against a local repository, deploy by path, retraction, discontinuation, delete with its tombstone, copy and move,
  pub.dev or any hosted pub repository as a remote with every archive checked against the listing's SHA-256, PUB-4 to PUB-6, migration
  00319; PUB-4-FIX: an archive followed by zeros is refused at once and a Dart package unpacking to more than 256 MiB as pub.dev refuses
  it, Q-ARCH-1395, Q-PUB-50; CI-TAIL: a stalled runner no longer fails a push on a latency tail, Q-ARCH-1394, Q-CI-148; KIT-BOUNDS:
  `make test-kit-bounds` runs every format's kit, Q-ARCH-1396; ADV-SEARCH: a search of the security dashboard by advisory reads that
  advisory's findings, 40 rows where it read 100,000, Q-VULN-393; test-cost.md numbers each section once; v0.370.0) and chain 51 (the documentation caught up with the code, the owner's order of
  2026-12-20: the manual's page for Dart and Flutter packages; every page of the manual, `docs/developer/`, `docs/security/` and the
  README that lists formats names all of them or says "every format"; `TestR_UI_050` fails when a registered format has no manual page;
  the checklist "how to add a format" names the pages a format owes; DOCS-MANUAL and DOCS-DEV; no release of its own: a `docs:` commit
  releases nothing under the conventionalcommits preset) and chain 52 (VULN-PYPI: a remote of pypi.org is matched against public
  advisories by default, `pypi` in `vulnerabilities.matching.public_upstreams`; its release published chain 51's manual; v0.370.1) and chain 53 (SYFT-UP: the image scanning's analyser on Grype v0.124.0 and
  Syft v1.58.0, whose Debian archive reader `anchore/ar` replaces `blakesmith/ar` and its advisory without a fix, GHSA-8r27-mm5g-38ww;
  H-3314 closed, `govulncheck-accepted.yaml` of `quader-grype` empty; v0.370.2) and chain 54 (THEME-1, THEME-CONTRAST, THEME-FU,
  THEME-SEV, THEME-SEV2, the owner's order of 2026-12-20: the themes Cold and Warm differ in colour only, every form is Warm's in both;
  a reader picks Cold, Warm or the default in the preferences, kept with the account; the installation's default from the Helm values,
  Terraform or General settings by R-API-037, unset Warm; `data-theme` cold/warm, `data-scheme` light/dark, Q-UI-2421; the Bastion
  follows it, H-4381 closed; the owner chose every form and kept Warm's light High mark `#9c1e18`, dark `#fe7769`; R-UI-293,
  R-UI-294, migration 00320; v0.371.0). The RPM, apk, conda and
  Cargo plans are built whole; with chain 35 NuGet v2's plan too, with chain 36 sbt's and Composer's, with chain 37 RubyGems', and item
  10 with it.
- **Scope of this session** (the owner, 2026-12-18, about 11:30: "Also wir machen alle Features und Fixes fertig die sich auf die
  aktuellen Registries beziehen. Der große Rundumschlag über alle offenen H-Tickets ist aber nicht Teil dieser Session"): the features
  and fixes of the RPM, apk, conda and Cargo packages land; the open `H-…` gaps, those of these formats included, are item 9's
  effort ([decisions.md](decisions.md#2026-12-17--two-gaps-of-the-cargo-remote-now-every-other-gap-later-as-one-effort-after-the-new-registries)).
- **Four builders again, and the open features get finished** (the owner, 2026-12-20 at about 17:00: "Außerdem sind nun wieder alle 4
  Builder freigegeben und es sollen die offenen Features fertig gebaut werden."): the pause of that morning is over. The open features are
  pub (PUB-9 to PUB-11) and Conan (CONAN-3 to CONAN-11), with the follow-ups of step 4 above between them.
- **In work, 2026-12-20, 23:55:** chain 57 (`9788cc25b`, v0.374.0) in CI's legs. README-1 landed (`ff50493763`: ten short feature
  lines that link the manual and the catalogue, the formats in work and planned next marked, the Bastion's banner with "BY QUADER" under
  its name, the owner's choice on the renders). Chain 58 in the lander's gate (`landing-chain58` in worktree `landing58b`): CONAN-7 and
  CONAN-8 without OLL-FACTS, so CONAN-11 can start on main; the two builders' render repositories both named `conanRepos`, CONAN-7's now
  `conanCenterRepos`. Left by CONAN-8 for after this chain: one subtest of a deploy-only user's first upload of a name a remote member
  serves (`403 shadows_remote_package`), the files tab's hash paths (R-UI-283, CONAN-10). Builders: UI-SMALL (`ui-small`: part A the
  **Upload** button for apk and Conda; part B renders only of the project switcher with and without its visibility icon, nothing committed
  of it; part C the owner's "Es fehlt Platz zwischen 'Externer Benutzer' und 'Mit dem Identitätsanbieter verknüpfen'. Bitte nochmal
  überprüfen": the gap after a checkbox in every form; Q-UI-2450–2454, H-4470–4474, Q-ARCH-1425, ADR-840, 841); CONAN-9 (`conan-9`);
  OLL-FACTS (`oll-facts`, its page to the owner before it lands, then chain 59). Planner: editor extensions adds local and virtual
  (VSX-11 onwards) and the owner's "Option A" for Q-VSX-19. Next in the queue: CONAN-11 once chain 58 is on main, CONAN-10 after CONAN-9,
  SW-14.
- **Editor extensions planned** ([vsx-plan.md](plans/vsx-plan.md), [vsx.md](../spec/formats/vsx.md); R-VSX-001–026, Q-VSX-1–24,
  H-4430–4445; VSX-1 to VSX-10, 25 builder-days, longest chain about 15 days): a remote of Open VSX only; an unmodified VS Code cannot be
  pointed at Quader by its user (its CLI ignores the gallery setting, run; its desktop app takes another gallery only for a signed-in
  business or work account, not run, R-VSX-005); Cursor, renamed Grok Build on 2026-11-30, documents no setting for another gallery; the
  Marketplace's terms forbid a feed of its extensions for other editors, so no Marketplace preset. VSCodium, Kiro and Theia send no
  credential (the repository must be public); code-server sends a token. Open VSX signs each `.vsix` (Ed25519), checked at the first
  fetch; OSV's `VSCode` ecosystem holds 21 malicious-package records. The owner, 2026-12-20: "Ja, lokal und virtuell nach VSX-10 einplanen" — the planner
  adds them as VSX-11 onwards. Questions for the owner, one at a time: a minimum release age of 7 days for this format (recommended, a remote setting in the details);
  an eligible account for one run of VS Code (recommended: VS Code not offered until such a run).
- **CRAN planned** ([cran-plan.md](plans/cran-plan.md), [cran.md](../spec/formats/cran.md); R-CRAN-001–028, Q-CRAN-1–37,
  H-4410–4427; CRAN-1 to CRAN-12, 30 builder-days, longest chain about 18 days; no question for the owner): R 4.6.2 with renv 1.3.1,
  remotes 2.5.0 and pak 0.11.2 run against a logging stand-in; presets the CRAN cloud mirror (default) and Bioconductor 3.24's three
  repositories, pinned and raised by a release (Q-CRAN-23); a virtual takes each name from its first member (Q-CRAN-27); the index lists the
  newest version of each name, as CRAN does (Q-CRAN-8); the client image (`r-base` 4.6.2, about 405 MB) loads only in CRAN's own leg and
  the nightly. Not checked: pak's install of an older version by number, pak's `METADATA2.gz` against a private repository, amd64.
- **Hex planned** ([hex-plan.md](plans/hex-plan.md), [hex.md](../spec/formats/hex.md); R-HEX-001–027, Q-HEX-1–39, H-4450–4465;
  HEX-1 to HEX-13, 29.5 builder-days, longest chain about 15.5 days; HEX-1 gives a remote its own signing key, ADR-835, contract raised):
  Mix 1.20.5 with Hex 2.8.0 and rebar3 3.28.1 run against a logging stand-in; rebar3 refuses a tarball without an `ETag`. Question for
  the owner: hex.pm's organisation repositories (PKG-HEX-006) deferred until a user asks or a key is available (recommended).
  **OLL-FACTS, the owner's order of 2026-12-20**, with a picture of the tab Upstream of an Ollama model: "'In den Cache laden' ist für mich
  nicht klar genug als Button erkennbar. Außerdem hätte ich es lieber als kleinen Download Button ganz rechts mit dem tooltip 'In den Cache
  laden'.", "Mir fehlt eine Spalte für den ungefähren Speicherplatz der Artefakte", and the model's size and MLX or GGUF in the list. Found
  by the research before it: ollama.com's tags page, read already, gives the rounded size, the context window, the inputs and an MLX mark; a tag
  that is a manifest list showed no size; a model of more than 1,024 layers (the MLX ones have over 1,500) is refused by the manifest
  reader. Ollama's terms (section 4) forbid automated access without permission: of the two options shown the owner took "option a", the page
  stays read when a person looks a model up, with the terms named at the preset. Asked how far that goes, he took the second of three: "Ollama frage: Option B. Wir
  sprechen hier aber nur über den Sonderfall von Ollama, richtig?", "Dann Option 2". So the page is read at a person's lookup and its
  preview alone: a run refreshes the tags Quader knows through the registry, and the first push's shadowing check no longer reads the page
  (a public model without `latest` is then not noticed, H-4397). Ollama alone is meant; every other format's check stays. After it: Hugging Face's sizes by
  `?blobs=true`; the pre-release badge on the tab Upstream for Maven, PyPI, Cargo, Composer, Helm, Go and Terraform.
  **In chain 56** (`landing-chain56-b`, in the gate): CONAN-3, CONAN-4, SYNC-EDIT (Q-CUR-303, Q-CUR-304, migration 00324; the owner on
  2026-12-20: "Bearbeiten Dialog freigegeben") and PUB-10 (Q-PUB-54 to 57, Q-UI-2424, Q-UI-2425; shown to him as a private preview page, no
  objection). PUB-10 left: Go's "Yanked" beside pub's "Retracted"; a changelog is shown as raw text; a long name breaks inside a word in a
  page's heading.
  **Built, to land as chain 57** with CONAN-5 and OLL-FACTS: CONAN-6 (`conan-6`, `05bc29b0f`, 2 commits, no migration; the class remote, run
  with Conan 2.35.0 against ConanCenter; Q-CONAN-48, 49, 51, 52, H-4391, H-4392, Q-ARCH-1402, ADR-814). Left to CONAN-7: the mirror pass
  fetches every recipe file (closes H-4392 for mirrored names), the connection test's hint, a lookup that reads `zlib/1.3.1` and a pasted
  `conan install --requires=…` (pub has no such reader either); to CONAN-8: the class virtual, its probe routes; to CONAN-9: the property
  `conan.unchecked` on a screen (H-4391); to CONAN-10: a version's files grouped by revision, without hashes.
  **Built for chain 57 too** (picked on `landing-chain57`): PUB-11 (`pub-11`, `7178c106b`, 5 commits; the e2e set `pub` with `dart pub` 3.14.4:
  publish, get, retraction, a revoked token, an altered archive, the sentence of a virtual without a target; Q-UI-2429: a search cut by the
  upstream says so; unused: Q-PUB-58 to 61, H-4398, H-4399, Q-ARCH-1404, ADR-817). pub is whole with it. Left: the leg's minutes on CI and the
  nightly's `format-pub` (9 is an estimate), the PowerShell snippet, `flutter pub` itself; two sections 81 and two 82 in test-cost.md are
  renumbered at landing.
  **Built beside it:** CONAN-5 (`conan-5`, `fcc84f0a3`, 2 commits, no migration; removing, restoring, copying and the signing plugin's mark,
  run with Conan 2.35.0; Q-CONAN-53 to 56, H-4395, Q-ARCH-1403; H-4384 and H-4385 closed). Left to CONAN-9 and CONAN-10: a trash entry names
  a revision's time; **Delete** on the revision and binary blocks; a version's Files and Signatures tabs without hashes (R-UI-283).
  **CONAN-4 and CONAN-3**, of chain 56: CONAN-4, the reads of a local repository (`conan install`, `search`, `list`,
  `download`, run with Conan 2.35.0; Q-CONAN-46, 47, H-4386; left: the revision view without hashes and the setup with CONAN-10, the version's
  download number over its revisions with CONAN-9) and CONAN-3 (the login and `conan upload` into a local
  repository, Q-CONAN-42 to Q-CONAN-45, H-4384, H-4385, ADR-813, Q-ARCH-1401, migration 00323). It does not land alone: the creation form
  offers every registered format, and every format before it landed with working reads (decided by the development agent, 2026-12-20).
  A run of Conan 2.35.0 showed login, upload, a repeated upload, `--force`, an xz upload and the refusal's sentence; boost's real archive
  (22.4 MB, 206 MB inflated) took 1.6 to 3.9 s, so the 30 s bound stays (H-4355). Left: CONAN-5 settles H-4384 (a manifest restored beside
  an unfinished upload) and H-4385 (one file of a revision deleted by its path); CONAN-9 weighs a `400` for a full quota, since Conan hides
  the body of the `507`.
  **Landed with chain 55** (v0.372.0) besides the branches below:
  - DOCS-55 (the cross-format pages against what PUB-7 and PUB-8 built; every one of the 20 formats with the class remote accepts its
    creation form's defaults, checked through `repository.validate`, not over HTTP). Left: `docs/developer/mirror.md` names only npm and
    NuGet as formats that list names for a mirror (with DOCS-GEN).
  - PUB-9 (the class virtual of pub, Q-PUB-51 to Q-PUB-53, H-4382). A retraction or a discontinuation is not redirected to the deployment
    target, as for every format's virtual: the version shown may belong to another member. Not run with a `dart` client yet (PUB-11: one
    `get` and one `publish` through a virtual, and the sentence of `405 no_deploy_target`).
  - ANALYSER-VER (a stored analysis names Grype and Syft in one value, `0.124.0+syft.1.58.0`; a new Grype alone still outdates it, since 19
    of 21 Grype releases of March to December 2026 raised Syft as well, Q-VULN-396;
    since chain 48 the value names the libraries that read an image too, Q-VULN-16600).
  **SYNC-EDIT, decided by the owner on 2026-12-20:** a download kept in sync can be edited. He asked: "Warum kann ich bei einer aktuell
  gehaltenen Version die Regel im Nachhinein nicht noch einmal anpassen (edit) ? Es löschen und neu angelegen zu müssen finde ich nicht
  gut.", and of the options shown he took the one recommended: "Ja, bitte den Bearbeiten-Dialog mit Vorschau so bauen". It replaces
  Q-CUR-248's first half (the development agent's). **Edit…** in the row's menu opens the dialog that sets a sync up, filled in, with its
  preview; the range, the newest so many, the pre-releases and the byte bound change, the package stays; the history, the pause and who set
  it up stay; after the save a run starts at once, none while the sync is paused, and a run in progress ends with the bounds it started
  with; narrower bounds remove nothing. For the same dialog he said the same day, with a picture of the ticked box **Vorabversionen
  einschließen**: "Soll default aus sein": a new download and a new sync leave pre-releases out unless the box is ticked; the mirror's
  own setting of that kind, which he did not name, stays on. Reserved: Q-CUR-303, Q-CUR-304, Q-UI-2423, H-4388, migration 00324 if one is
  needed.
  **Stacked as chain 55 on `landing-chain55`** (21 commits with the three above, migrations renumbered to 00321 and 00322; build, unit tests of the touched
  packages and `generate-check` green on it, the lander's gate not run yet), from: ADV-SEARCH-2 (branch `landing-chain51`, 3 commits: migration 00320's index (renumbered 00321 at landing: 00320 is THEME-1's) for
  the advisory lookup by identifier, Q-VULN-394, H-4378); PERFGATE (`perfgate`, `41d9429e2` on it: `test/perfgate`, one switch and one
  nearest-rank percentile for every test, Q-ARCH-1397); PUB-FOLD (`pub-fold`, `bff2f6749`: PUB-7 and PUB-8 folded, ADR-811; its base
  lacks main's `754f6d378`, pick by subject); CONAN-1 and CONAN-2 (`conan-2`, `650014ea9`, `08e07f46b`); VULN-Q (`vuln-q`, `4933251d7` and `b46546ec5` on ADV-SEARCH-2:
  the free-text search reads the records and findings it matches through two `pg_trgm` indexes, migration 00321 (renumbered 00322 at landing), Q-VULN-395, H-4379).
  Chain 55's pages of `docs/developer/` (`vulnerabilities.md`, `build-and-test.md`, `database.md`, `formats.md`) were also changed by
  chain 51: merge both sides.
  **Next, at low priority:** PUB-9, then PUB-10 (it extends chain 51's manual page for pub, keeps the render id `new-pub-remote` that
  PUB-7 and DOCS-MANUAL both added, takes the shot `new-pub` again) and PUB-11; CONAN-3.
  THEME-WARM (branch `theme-warm`, the owner's experiment of 2026-12-19) landed as THEME-1 with chain 54; its branch stays for the
  owner's word on deleting it.
- **Next:** item 10 is built whole with chain 37 (its follow-ups landed with chains 38 to 54, more land with chain 55); item 9 next
  week (the owner, 2026-12-18: "Wir können morgen leider noch nicht an den Security-Tickets arbeiten. Das machen wir nächste Woche.");
  after every other task, at low priority, the formats Hugging Face datasets, Dart/Flutter pub and Conan, in this order (the owner,
  2026-12-19: "Ich folge deiner Empfehlung für die nächsten Pakete. Diese haben aber niedrige Priorität und kommen erst nach allen
  anderen Aufgaben."), each planned first like the formats of item 10 (the three plans landed with chain 38;
  HFDS-1 to HFDS-7 landed with chains 39 and 41 to 44, their follow-up with chain 47; PUB-1 to PUB-3 landed with chain 45, PUB-4 to PUB-6 and PUB-4-FIX with chain 50; pub follows Hugging Face datasets, Conan follows pub);
  what the packages of item 8 left is in §2.
- **Next free identifiers:** ADR-729, Q-UI-2384, H-4193, migration 00317 (given to COMPOSER-5, if it needs one), Q-REPO-680, Q-ARCH-1362, Q-API-615, Q-RPM-101, Q-EP-119,
  Q-APK-77, Q-CONDA-76, Q-CARGO-71, Q-VULN-393, Q-SIG-521, Q-HELM-46, Q-AUTHZ-462, R-AUTHZ-046. Reserved and unused: Q-RPM-77, Q-UI-2361 to Q-UI-2363,
  Q-REPO-672 (RPM-11), Q-ARCH-1347, ADR-708 (APK-8), Q-VULN-385, Q-SIG-511, Q-REPO-675, Q-ARCH-1348, Q-API-611, ADR-710 (CONDA-11),
  Q-REPO-674, H-4149 (FIX-2), Q-ARCH-1349, ADR-711, H-4153 (RPM-12), Q-APK-63, Q-APK-64, Q-ARCH-1350, ADR-712, H-4155 (APK-10),
  ADR-713, H-4156, H-4157 (CONDA-12), Q-RPM-85, Q-RPM-86, Q-VULN-388, Q-ARCH-1351, Q-ARCH-1352, Q-REPO-676, Q-API-613 (RPM-9),
  Q-CONDA-67, Q-RPM-81, Q-UI-2372, Q-UI-2373 (FIX-4), Q-APK-67, Q-APK-68, Q-VULN-389, Q-VULN-390, ADR-715 (APK-6), Q-SIG-514, Q-APK-69
  to Q-APK-72, ADR-716 (APK-7), Q-CONDA-69, Q-CONDA-70, Q-REPO-677, H-4167 (CONDA-14), Q-RPM-87 (RPM-13), Q-CARGO-69, Q-CARGO-70,
  H-4171, H-4172, Q-ARCH-1354, ADR-718 (CARGO-10), H-4170 (CONDA-13), Q-RPM-88, Q-APK-73, ADR-719 (SIG-UK), Q-ARCH-1355, Q-API-614,
  H-4175 (CONDA-VN), Q-SIG-518, Q-ARCH-1356 (PGP-V3), Q-ARCH-1357 (VULN-REL), H-4181 (RPM-KEYS-FORM), H-4184 (SUSE-KEYS), Q-EP-116
  (KIT-CEIL), ADR-727 (APK-EP), Q-UI-2382, H-4191 (NAME-WARN); unused by HELM-GONE: Q-REPO-679, ADR-728; unused by ANACONDA-MARK: Q-UI-2383.
  **Item 10's identifiers:** used by the plans R-NUGET-040–052, Q-NUGET-216–232, H-4195–4203; R-COMPOSER-001–029, Q-COMPOSER-1–32,
  H-4210–4223; R-GEMS-001–028, Q-GEMS-1–33, H-4230–4238; R-MVN-027–031, Q-MVN-54–61, H-4250–4254, Q-ARCH-1380, ADR-745 (SBT-3);
  used by builders: COMPOSER-1 Q-COMPOSER-33; GEMS-1 ADR-740; GEMS-2 ADR-741; GEMS-3 Q-GEMS-34–36; NV2-1 Q-NUGET-233–236, H-4204;
  NV2-4 Q-NUGET-237–239, ADR-731, H-4206 (H-4207 opened and closed in the package); SBT-2 H-4255, migration 00311; SBT-3 only the
  plan's Q-ARCH-1380 and ADR-745; COMPOSER-2 Q-COMPOSER-34, migration 00312; NV2-5 Q-NUGET-240, H-4205 (H-4206 closed); NV2-6
  Q-NUGET-245, ADR-748; GEMS-4 Q-GEMS-37, Q-GEMS-38, migration 00313; NV2-7 Q-NUGET-249, Q-NUGET-250, ADR-749; OLL-LOOKUP
  Q-OLL-65–68, Q-UI-2387, Q-UI-2388, ADR-750, H-4258; NV2-2 and NV2-3 none. Reserved for builders: LOOKUP-AUDIT Q-CUR-286–295,
  Q-UI-2389–2392, ADR-751, ADR-752, H-4259–4262 (Q-UI-2391 and Q-UI-2392 unused, given on to INDEX-ON-DEMAND); COMPOSER-3 (built)
  Q-COMPOSER-35, migration 00314; SBT-1 and SBT-4 (built) only the plan's R-MVN-029, R-MVN-030, Q-MVN-58–60, H-4253; GEMS-5 (built)
  Q-GEMS-39, Q-GEMS-40, migration 00315; GITLAB-TLS (built) Q-REPO-680, ADR-753, H-4263; COMPOSER-4 (built) Q-COMPOSER-36,
  Q-COMPOSER-37, H-4224, ADR-735, migration 00316; HELM-INDEX (built) Q-CUR-296, ADR-754; INDEX-ON-DEMAND (built) Q-CUR-297, Q-CUR-298,
  Q-UI-2391, ADR-755, H-4265; NUGET-READ (built) Q-NUGET-251–253, ADR-756, H-4266; COMPOSER-READ (built) Q-COMPOSER-38,
  Q-COMPOSER-39; NPM-FLUSH-LOGIN (built) none; CI-WEB-OOM (built) none; RENOVATE (built) none; LOOKUP-POLISH (built) Q-OCI-353,
  Q-ANS-169, H-4268, ADR-757; NUGET-FOLLOW (built) Q-NUGET-254, Q-NUGET-255; OLL-SHADOW (built) Q-OLL-69, Q-OLL-70, ADR-758,
  H-4271; OCI-PAGES (built) Q-OCI-354, Q-OCI-355, Q-CUR-299, Q-UI-2392, ADR-759, H-4272; LOOKUP-ROOTS (built) Q-CUR-301,
  Q-CUR-302, Q-UI-2394, Q-RPM-101, Q-APK-77, ADR-760, H-4273; SPEC-STATUS (built) none; COMPOSER-5 (built) Q-COMPOSER-40–42, H-4225,
  ADR-761; HASH-TAGS (built) Q-OCI-356, Q-UI-2395, ADR-764 (written by the lander from the builder's draft); COMPOSER-6 (built)
  Q-COMPOSER-43, Q-COMPOSER-44, H-4276; GEMS-6 (built) Q-GEMS-41–44, H-4239, H-4241, ADR-763; GEMS-8 (built) none
  (Q-GEMS-28 revised); COMPOSER-7 (built) Q-COMPOSER-45, Q-COMPOSER-46, H-4278; GEMS-7 (built) Q-GEMS-49–51,
  H-4279; COMPOSER-8 (built) Q-COMPOSER-48–50; DOCS-DROP (built) none; REPO-OFF (built) Q-UI-2396, Q-UI-2397, ADR-770;
  GEMS-9 (built) Q-GEMS-52–54, H-4281, migration 00317; NV2-8 (built) H-4283; COMPOSER-9 (built) Q-COMPOSER-51–53, H-4284;
  LATEST-COMMIT (built) Q-OCI-357, H-4285; SBT-5 (built) Q-MVN-62; GEMS-10 and UI-FOLLOW (built) none; BASTION-CATALOGUE (built)
  Q-BAS-590; GEMS-REINDEX (built) Q-REPO-681, ADR-775; COMPOSER-10, GEMS-11 and SPEC-STATUS-2 (built) none; RPM-REINDEX (built)
  Q-RPM-102, Q-UI-2405; SPEC-FOLLOW (built) Q-UI-2406; INDEX-PANEL (built) Q-REPO-682, Q-UI-2407; NV2-FOLLOW
  (built) Q-NUGET-256, Q-NUGET-257; GEMS-RACE (built) Q-GEMS-55, Q-ARCH-1381, ADR-783; INDEX-FOLLOW (built) Q-UI-2408 (and
  H-4296, the gap it found, closed by EXPLAIN-PATH); HELD-FOLLOW (built) Q-COMPOSER-54, Q-ARCH-1388; EXPLAIN-PATH (built) Q-REPO-689,
  ADR-797; HFDS-1 (built) none; COMPOSER-SAMEADDR (built) Q-COMPOSER-55; ANNOUNCE-DIGESTS (built) Q-APK-78,
  Q-NUGET-258, Q-ARCH-1389; STORED-PATH-2 (built) Q-REPO-690, Q-NPM-129, Q-HF-182, Q-UI-2409; KIT-TAMPER (built) Q-ARCH-1390;
  EXPLAIN-FOLLOW (built) Q-REPO-691, Q-UI-2410, Q-NPM-130; HFDS-2 (built) none of its own; CARD-COPY (built) Q-UI-2411, ADR-803; CARD-FOLLOW (built)
  Q-UI-2413, H-4372, ADR-805; HFDS-3 (built) migration 00318; HFDS-4 (built) Q-HF-151; KIT-ENCODED (built) none; NPM-COPY (built)
  Q-NPM-131; HFDS-5 (built) none; COPY-WORDS (built) Q-NPM-132; HFDS-7 (built) none; COPY-CODE (built) Q-UI-2414, Q-NPM-133; AUDIT-FILTER
  (built) Q-UI-2412; HFDS-6 (built) Q-HF-152; COPY-NOTYET (built) Q-UI-2415; LABEL-SCOPE (built) Q-UI-2416;
  PUB-1 (built) ADR-792; PUB-3 (built) Q-PUB-34–36; PUB-2 (built) Q-PUB-37;
  YAMLSCAN (built) none; SIG-WAKE (built) Q-SIG-521; HFDS-FOLLOW (built) Q-UI-2417; PUB-4 (built) Q-PUB-38–40,
  migration 00319; SIG-FOLLOW (built) Q-SIG-522, Q-ARCH-1391; COPY-NAME (built) none; SIG-HELD (built) Q-SIG-523; COMMIT-TAG-WORDS (built)
  Q-UI-2418; ATTEMPTS (built) Q-ARCH-1392, ADR-810; TODAY-WORDS (built) Q-UI-2419, Q-HF-183; KIND-DECL (built) none; PUB-6 (built)
  Q-PUB-41–43, H-4327, ADR-793; CI-TAIL (built) Q-ARCH-1394, Q-CI-148; NEXT-RUN (built) none; PUB-4-FIX (built) Q-PUB-50,
  Q-ARCH-1395; KIT-BOUNDS (built) Q-ARCH-1396; PUB-5 (built) none of its own; ADV-SEARCH (built) Q-VULN-393; ADV-SEARCH-2 (built) Q-VULN-394, H-4378, migration 00321;
  PERFGATE (built) Q-ARCH-1397; VULN-Q (built) Q-VULN-395, H-4379, migration 00322; THEME-1 R-UI-293, R-UI-294, Q-UI-2420, Q-UI-2421, H-4380, H-4381
  (closed by THEME-FU), migration 00320; PUB-FOLD (built) ADR-811;
  CONAN-2 (built) Q-CONAN-39–41, H-4354, H-4355, Q-ARCH-1386; DOCS-MANUAL and DOCS-DEV (built) none; VULN-PYPI (built) none;
  PUB-7 Q-PUB-44–46, H-4330–4332, Q-REPO-685, Q-ARCH-1384.
  **The low-priority formats' identifiers:** Hugging Face datasets' plan used R-HF-040–051, Q-HF-137–150, H-4300–4305, and the rest of
  its block stays with its packages (R-HF-052–069, Q-HF-151–180, H-4306–4319, ADR-790, ADR-791, Q-ARCH-1382, Q-ARCH-1383, Q-REPO-683,
  Q-REPO-684); pub's plan used R-PUB-001–027, Q-PUB-1–33, H-4320–4326, PUB-1 to PUB-4 and PUB-6 used ADR-792, ADR-793, Q-PUB-34–43,
  H-4327 and migration 00319, PUB-4-FIX used Q-PUB-50, PUB-5 none of its own, PUB-7 holds Q-PUB-44–46, H-4330–4332, Q-REPO-685 and
  Q-ARCH-1384, PUB-8 is to take
  Q-PUB-47–49, H-4333–4335, Q-ARCH-1385 and Q-REPO-686, and the rest of its block stays with its packages (R-PUB-028–040, H-4327–4339, ADR-793, Q-ARCH-1384, Q-ARCH-1385, Q-REPO-685, Q-REPO-686); Conan's
  plan used R-CONAN-001–030, Q-CONAN-1–38, H-4340–4353, and
  the rest of its block stays with its packages (R-CONAN-031–040, Q-CONAN-39–50, H-4354–4359, ADR-794, ADR-795, Q-ARCH-1386,
  Q-ARCH-1387, Q-REPO-687, Q-REPO-688). Every other number of the planners' and the builders' blocks
  is free again; a new block starts above ADR-811, Q-ARCH-1397, H-4381, Q-REPO-691, Q-CUR-302, Q-NUGET-258, Q-OLL-70, Q-OCI-357,
  Q-UI-2421, Q-BAS-590, Q-COMPOSER-55, Q-GEMS-55, Q-MVN-62, Q-RPM-102, Q-APK-78, Q-GO-46, Q-NPM-133, Q-HF-183, Q-CARGO-70, Q-PYPI-70,
  Q-DEB-171, Q-SIG-523, Q-MAL-166, Q-CI-148, Q-VULN-395, migration 00322 and the shared numbers named here.
- **Waits for the owner's look at renders (2026-12-20), option (a) of UI-SMALL:** the project switcher's button has about 130 px for the project's name beside its letter, its
  visibility icon and its chevron, so "Platform engineering" reads "Platform engine…" (LABEL-SCOPE gave every cut name its whole text
  on hover). Asked on 2026-12-19: (a) the visibility icon leaves the button, about 22 px, names of about 20 characters fit
  (recommended: visibility is a detail of the project, not its name); (b) a wider sidebar, 15 to 16.5 rem; (c) the name on two lines;
  (d) as it is. Open with the owner's word: the Go 1.27.5 compiler crash CONDA-10's builder met is reported upstream only on his word.
  RENOVATE's recommendation (chain 30): Renovate merges its own pull requests only inside its schedule, Monday, so a group
  that gets new versions every week can be pushed again before its checks are green and never merge; a ruleset on `main` that requires
  the check `Test and Release`, with the administrators and the automation App on its bypass list so direct pushes and releases go on,
  would let GitHub merge them (`platformAutomerge`). A repository setting, so his. CI-WEB-OOM's recommendation for `flux-runner`: a
  memory limit on the runner container itself (10Gi, as the pod has), so a job sees its limit and `WEB_TEST_MEMORY` in the workflow is
  no longer needed. The workstation: `fseventsd` leaked to 108 GB in 10.5 days (the full swap that powered Docker Desktop's VM off at
  04:37 on 2026-12-19, his UI instance 1 with it, left stopped); he restarted it and allowed exactly `killall fseventsd` without a
  password (`/etc/sudoers.d/fseventsd-restart`), and the LaunchAgent `local.fseventsd-guard` restarts it above 8 GB every 10 minutes
  (log `~/Library/Logs/fseventsd-guard.log`).

1. **Block L**, built since 2026-12-11 ([decisions.md](decisions.md#2026-12-11--block-l-starts-now)): Hugging Face L1 landed in full on
   2026-12-11 (FULL.md L1 🟢), the OCI model artifacts L4 and Ollama L2 on 2026-12-12 (FULL.md L4 🟢, L2 🟢; L2 and L4 were this
   session's scope, [decisions.md](decisions.md#2026-12-11--ollama-and-oci-model-artifacts-in-this-session)). L3, Hugging Face's local and
   virtual classes, is the rest of a begun format and is planned in item 5 ([decisions.md](decisions.md#2026-12-13--this-session-completes-what-is-begun-no-new-registry)).
   - MAL-MC2 landed on 2026-12-11: only what is malicious is `infected` (the model check's rule, the owner's answer of 2026-12-11).
   - **A hash is a detail** ([decisions.md](decisions.md#2026-12-11--a-hash-is-a-detail)): UI-HASH landed on 2026-12-11
     ([R-UI-283](../spec/api-and-ui.md#r-ui-283--a-hash-is-a-detail), the render check `hash-primary`, a Hugging Face commit named
     by its branches and tags); UI-HASH2 (keys, stored blobs, builds and audit entries named in a person's words, H-3074 closed, the
     render check without exemptions) and HF-LATEST (a model's Latest is the commit its default branch names, H-3073 closed) landed
     on 2026-12-11.
   - **Documentation of the formats** ([decisions.md](decisions.md#2026-12-11--a-models-card-a-modules-readme-and-a-providers-documentation)):
     TF-DOC (a module's README), HF-7 (a model's card) and TF-PDOC (a provider's documentation published with it) landed on
     2026-12-11.
   - The follow-ups of L2 and L4 landed on 2026-12-12 ([decisions.md](decisions.md#2026-12-12--the-follow-ups-of-l2-and-l4-first-then-block-b)):
     LF-1 (an upload session reads a declared length at its start), LF-2 (a replica bounds the fills it stages, `proxy.staged_fills.*`),
     LF-3 (the shadowing check probes the tag a push names; a remote's Ollama tags on the package screens) and LF-4 (the optional
     interfaces in two tables a test holds to the code; Helm's own sections of the image guide).
   - HF-TOK landed on 2026-12-11: llama.cpp reads a private repository with a Quader token in the Hub's spelling (H-3068 closed).
2. **Block B**, built on 2026-12-13, F4's promotion with M8-4 on 2026-12-14 (item 4), in its order: F1 generic remote and virtual, then F2 PyPI (then Helm, OCI/Docker, Go, Maven). Each format was a phase:
   its spec page from its catalog page, a plan, FULL.md 🟡 then 🟢, one row in
   `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`.
   - **F1 · Generic remote and virtual:** specified on 2026-12-12 ([generic-plan.md](plans/generic-plan.md), nine packages,
     GN-P7 and GN-P4b). Landed on 2026-12-12: GN-P2 (a virtual repository of the files protocol takes members of every format, each decided by
     its own), GN-P1 (the hand-over of a `/files/` format's remote and virtual reads, contract 23), GN-P5 (a virtual's folder lists
     its members' folders merged), GN-P3 (a write through a virtual's `/files/` address is its deploy target's write), GN-1 (the
     remote class, the preset `github`, a name that moves), GN-P6 (private addresses only with an administrator's flag) and GN-P7
     (every format answers `405 no_deploy_target` for a virtual without a target), GN-P4 (a remote without package names is
     narrowed by path sections, the upstream test tries one file), GN-2 (the virtual class over members of every format) and GN-P4b
     (a remote without package names refuses an examination's settings and a mirror's scope) and GN-3 (the screens, the setup and
     the guide per class, the manual): F1 is built whole. GN-4 (what GN-3's report left: the member picker grows the page,
     `packageNames` in the API, a path remote's Downloads tab, and an npm version's install commands that offered a generic
     virtual over its repository) landed on 2026-12-12. The owner chose on 2026-12-12 that a generic remote
     reaches private addresses only with an administrator's flag (Q-GENERIC-40), and that GitHub's release downloads are the
     format's preset `github` whose `latest` path follows the newest release (Q-GENERIC-41, Q-GENERIC-42).
   - **F2 · PyPI:** specified on 2026-12-12 ([pypi-plan.md](plans/pypi-plan.md), twelve packages, 18.5 builder-days); PY-1 (PEP 440
     and PEP 503, the leaves), PY-P1 (a file named by its package's document is fetched after that document), PY-2 (a local
     repository takes uploads from Twine and through `/files/`), PY-P2 (a version is yanked with a reason through the API),
     PY-P3 (the yank's mark, banner, dialog and act on the version's page), PY-3 (a local repository's index pages in HTML and
     JSON, the reads and PyPI's yank), PY-6 (a version described from its core metadata, matched against advisories and its
     Python's end of life; the default sync of osv.dev now also fetches `PyPI/all.zip`, 38.7 MB on 2026-12-12 against npm's 224 MB),
     PY-4 (the remote of pypi.org: both page forms, the files on their other host, the facts of a fetched version, the purger)
     PY-8 (a remote as a mirror of the projects its scope names or the upstream's list admits) and PY-5 (a virtual repository merges
     its members' pages by file name and takes uploads into its deploy target), PY-14 (a mirror and a download ahead store a wheel's
     announced core metadata, so an installer finds it offline) and PY-7 (the setup and guide of pip, uv and Poetry, a version's
     files, the upload on the screen, the creation flows) and PY-9 (the e2e set: pip, uv, Poetry and Twine on the kind cluster, the leg `e2e (pypi)` and the nightly's
     `format-pypi`) landed on 2026-12-12; PY-16 (the setup's uv and Twine snippets as the clients behave, the spec's client facts as
     the pinned clients sent them) and PY-15 (a remote version's README block only where a stored file holds it) landed on 2026-12-12. The owner chose on 2026-12-12 that PEP 740 attestations are kept, verified against the publisher's identity and served
     ([Q-PYPI-38](../spec/formats/pypi.md#q-pypi-38--pep-740-attestations-are-kept-verified-against-the-publishers-identity-and-served)):
     specified on 2026-12-12 ([R-PYPI-026](../spec/formats/pypi.md) to R-PYPI-030, R-SIG-080 to R-SIG-084 of
     [signatures.md](../spec/signatures.md)) and planned as eight packages in [pypi-plan.md](plans/pypi-plan.md) (PY-P4 to PY-P7,
     PY-10 to PY-13, about 10.5 builder-days against the 4 named when the owner chose; the offline check of an upload, the remote, the
     virtual, the screens and npm's provenance held to its `repository` were not counted then); PY-P4 (the scheme `pep740`, a
     signature held to the publisher its statement names) landed on 2026-12-12; PY-P5 (an upload's attestations checked offline against the roots of
     its repository's scope, the statement written from the CI job's token) landed on 2026-12-12; PY-P7 (npm's provenance held to its
     `repository`, for a local repository; a remote's is PY-17) landed on 2026-12-12; PY-10 (PyPI's local class takes and checks
     attestations, kept as the file's provenance) landed on 2026-12-12; PY-11 (the pages name the provenance, `api-version` 1.3)
     landed on 2026-12-12; PY-17 (a remote's npm provenance held to its `repository`, H-3318 closed) landed on 2026-12-12; PY-12 (a
     remote's provenance; a provenance under the signature gate is served once verified) landed on 2026-12-12; PY-13 (a virtual's
     provenance) landed on 2026-12-12; PY-18 (a stored signature document detected again once its file arrives, npm's attestations
     document with it) landed on 2026-12-12; PY-P6 (**Published from** in every format's signature details, a PyPI file's
     attestation badge, the guide) landed on 2026-12-12: F2 is built whole. PY-19 (npm's guide on what it serves of attestations, the
     signature kinds' German words) landed on 2026-12-12. PY-20 landed on 2026-12-12: a local npm document names `dist.attestations`
     for every version whose provenance the endpoint serves, and a verdict raises the package's revision in its transaction, so
     `npm audit signatures` checks a local package's provenance (Q-SIG-103 revisited); one term "publish attestation" for PyPI's kind.
     PY-21 landed on 2026-12-13: the trust step follows the held provenances once per anchor epoch (`signature_settings.held_epoch`), so
     a block or unblock of their signer moves the document too (H-3345 closed); `npm audit signatures` verifies a local package's
     provenance in npm's e2e set (a real package, abbrev@3.0.1, since npm checks only against the public Sigstore root). Left, written
     in R-SIG-028: the seconds between a block and the trust step's run, in which the document still names what the endpoint refuses.
   - **F3 · Helm charts (index-based repositories):** specified on 2026-12-12 ([helm-plan.md](plans/helm-plan.md), eleven
     packages, 19.5 builder-days, no question for the owner; a format of its own `helm` beside the OCI flavor, uploads through
     ChartMuseum's `api/charts` that `helm cm-push` uses, an index computed from the stored charts). Its builders take the slots
     F2 frees, HELM-P2 and HELM-1 first (they depend on nothing); HELM-1 (chart names, Helm's versions and constraints, `Chart.yaml`
     read as Helm reads it, the index's streaming writer) and HELM-P2 (the chart archive's reader shared with OCI, `Chart.yaml` and
     `requirements.yaml` read) landed on 2026-12-12; HELM-2 (the format with the class local, ChartMuseum's upload API, an archive
     served) landed on 2026-12-12; HELM-P1 (the proxy reads the document that names an artifact's address, which HELM-4's remote needs; the format contract at
     version 24) landed on 2026-12-12; HELM-3 (the local index, `.prov`, the delete and its cascade) landed on 2026-12-12; HELM-7 (a chart's
     view, its runtimes and dependencies) landed on 2026-12-12; HELM-4 (the remote) landed on 2026-12-12; HELM-5 (the presets, the shadowing check, the mirror; the hint and the search
     built, switched on with HELM-8's sentences) landed on 2026-12-12; HELM-6 (the virtual) landed on 2026-12-12; HELM-9 (the e2e set
     `helm`: `helm`, the push plugin and `helm template` against the three classes, the leg `e2e (helm)`, the nightly's `format-helm`)
     landed on 2026-12-12; HELM-8 (the screens, the setup, the guide, the screen's upload, the remote's hint and search) landed on
     2026-12-12. HELM-10 landed on 2026-12-12: a first push through a virtual over a remote whose index was never read waits for
     the fill (the platform's NameServer bridge, for Debian too: Q-REPO-270 revised), `internal/openpgp` is shared code in the legs,
     Helm shows its own logo (the Linux Foundation's terms, H-3336), a signed version's block says "Archive size": F3 is built whole.
   - **F4 · OCI and Docker, with F5 (Helm charts as OCI artifacts):** the format `oci` is built (FULL.md F4 🟢); what FULL.md leaves
     open (the clients BuildKit caches, ORAS and Cosign beyond referrers; WebAssembly modules; tag caps and kept tag revisions,
     promotion, foreign layers, tag resolution by push time, labels and layer history; F5's chart artifact type and `helm push`/`helm
     install oci://` through a virtual) is specified and planned since 2026-12-12 ([oci-plan.md](plans/oci-plan.md), eleven packages,
     14.5 builder-days without promotion): ORAS, labels and layer history, Cosign beyond referrers are built, tag caps settled by
     Q-STOR-643. OC-1 landed on
     2026-12-12: an index entry is what its media type says (BuildKit's older cache form is stored, its size is its entries'), a layer is
     foreign by its media type only and its `urls` are never fetched (H-672 closed). OC-2 landed on 2026-12-12: an attachment tag whose
     new manifest keeps the old one's layers moves with `deploy` (a second `cosign sign`), and its commit replaces only the content it
     was decided for (ADR-455). OC-3 landed on 2026-12-12: a build cache of either form is kind `build-cache`, no image, never scanned
     and never its package's latest, with Buildx's two commands; a WebAssembly artifact is kind `wasm` with its config's facts and
     `wkg`'s snippets (Q-OCI-326, Q-OCI-327); the guide names how a client promotes an image. OC-P1 and OC-5 landed on 2026-12-13: Helm's
     image list and provenance readers are the shared leaf `chartarchive`'s (Q-ARCH-1210), and helm signs in, pushes a signed chart and
     installs the newest version with `--verify` through a virtual OCI repository (about 2 s of `e2e (oci)`, no change to Quader).
     OC-6 landed on 2026-12-13: an endpoint with exposure rules serves OCI by tag globs and ranges, and a digest only when an exposed
     tag reaches it (the reach kept per name, revision and fingerprint, each read bounded at 100,000 rows: measured, about 9,000 images
     of two platforms with a referrer, 0.2 s and under 40 MB for the first request); the catalog lists the names a rule admits
     (Q-OCI-332), `latest` passes as a version that is no pre-release (Q-OCI-331). OC-7 landed on 2026-12-13: a tag's version page lists
     the images the tag named before (the item store hands its hooks the content a commit replaced, ADR-456; table `oci_tag_history`,
     migration 00254), each pullable by its digest while the retention keeps it; the guide's part "Set a tag back". OC-4 landed on 2026-12-13: an OCI
     chart's version page shows its **Images** and **Provenance**; the provenance layer is the publisher's OpenPGP signature of the
     manifest, held to the chart layer's SHA-256 (Q-SIG-473) and judged by the signature gate. OC-9 landed the same day: a remote fetches a
     chart's provenance layer with its signatures, and a layer not stored yet is a check that could not run, taken up again (Q-OCI-335;
     H-3374 closed). OC-10 landed the same day: the race was real (a remote stores a cosign or Notation signature manifest before its
     layer); a missing layer is a check that could not run, and the layer's commit makes it due through the manifests that name it
     (`formats.SignatureCarriers`, ADR-461, Q-SIG-474). OC-12 landed the same day: a check in
     flight no longer writes its back-off over the arrival of its layer or image (both races proven by a failing store test first; a row
     stuck as `subject_missing` had been taken up only by another commit of the same blob); the row counts its arrivals and a deferral
     writes only if none came since its read (Q-SIG-494, migration 00257). OC-11 landed the same day: an object recorded
     before it is stored is a check that could not run for every scheme, made due by its commit (Q-SIG-496, H-3393 closed), and a
     Notation referrer of a referrers tag is checked, no longer recorded as `unknown`. OC-13 landed the same day: a scheme only becomes
     more exact (a known one over `unknown`, `notation-cose` over `notation-jws`), and an object renamed so is checked anew at once, a check
     in flight of the old scheme writing nothing (Q-SIG-497, H-3444 closed). OC-P2 and OC-8 (promotion) are built with M8's copy and move, by the owner's answer of 2026-12-12.
   - **F6 · Go modules:** specified on 2026-12-13 ([go-plan.md](plans/go-plan.md), ten packages GO-1 to GO-10, 20 builder-days, no
     platform package; a format of its own at `/api/go/`, its Go package `gomod`; a version published by `PUT` of its zip and published
     once; a remote speaks the module proxy protocol only, checks `.zip` and `.mod` against sum.golang.org and relays the checksum
     database; the e2e set `go` runs the runner's own `go`, no client image). Modules that live only in GitLab reach Quader by a
     publish from their pipeline, the owner's answer of 2026-12-13 ("(a) CI publiziert", Q-GO-9). GO-1 landed on 2026-12-13: the leaves
     `modpath`, `version`, `modzip` and `gomodfile` under `internal/formats/go/`, checked against x/mod's own zip, hash and order in
     every test; x/mod direct at v0.43.0 in both modules. GO-2 landed on 2026-12-13: a local Go repository takes a module zip by `PUT` or
     `/files/` and serves the go command's list, `@latest`, `.info`, `.mod` and `.zip` (table `gomod_versions`, migration 00255); a
     version is published once, by the `h1:` hashes of its zip and `go.mod`. GO-3 landed on 2026-12-13: a version or a whole module is deleted
     with its cascade, a deleted version comes back only with its own files (the tombstone, H-3390 closed, Q-GO-25, H-3391), and every
     module zip gets Quader's receipt attestation. GO-7 landed on 2026-12-13: a module's retractions show as yanked
     versions and its deprecation as the module's (Q-GO-29), a version names the modules it requires, Go modules are matched against
     OSV's Go advisories and proxy.golang.org counts as a public upstream, and an endpoint's rules admit Go versions by range. GO-4 landed on 2026-12-13: a
     remote speaks the module proxy protocol to its upstream (lists, `@latest` and `.info` fresh 600 s, `.mod` and `.zip` once, a fill
     stored as sent or not at all; Q-GO-27, Q-GO-28), with a counting stub `test/gostub`; its measurement of 39 popular module zips found
     one refused by the reader's ratio bound (klauspost/compress, a test file at 121.9:1), so Q-GO-24 is revised to option (b): the
     `h1:` pass is R-ARCH-028's streaming pass with the format's own declared bounds. GO-5 landed on 2026-12-13: a remote checks every
     module version against the checksum database through x/mod's client before storing it (`go.checksumDatabase` and `go.privatePaths`
     read as `GOSUMDB` and `GONOSUMDB`, a record per version, migration 00258) and relays the database to clients; `require` is the
     format's own (ADR-471, Q-GO-32). GO-6 landed the same day: the preset `golang`
     (proxy.golang.org, `sum.golang.org` its second host and checksum database) with its repository in the project `upstream`, a
     connection test that tells a web site from a module proxy, and a mirror pass of the modules its include names. GO-8 landed the same
     day: the virtual merges its members' lists after claims, takes a version from the first member that has it, takes publishes for
     its deploy target and relays the checksum database through its first remote member, refusing a module a member keeps private
     (Q-GO-35, Q-GO-36). GO-10 landed the same day: the e2e set `go` runs the real go command (no client image) against a virtual
     on the kind cluster, fetching a published and a remote module and checking them through the virtual's relay of the stub's
     checksum database, and a fetch without credentials fails with Quader's one-line answer; a change of Go's own files (the word
     `gomod` for shared files) starts the leg, the nightly runs `format-go` in its third lane (about 9 runner-minutes, derived).
     GO-9 landed the same day: the setup page's `go` snippets for the three classes (`.netrc` keyed by host and port, `GOPROXY`,
     `GONOSUMDB` with the prefixes of the modules the local members hold, the publish by `git archive` and `curl`, Q-GO-37), the guide,
     the creation flow with the module mirror's preset and its settings as values in their fields (every format's preset settings, so
     Debian's form now prefills its keys), the version page's module, requirements, retraction, deprecation and checksum blocks, the
     upload on the screen that reads module and version from the zip (Q-GO-38), the manual's page and the renders (ADR-473). GO-11
     landed the same day: a Go virtual is created on the screen with the platform's generic flow, and its setup page and guide are
     rendered (`new-go-virtual`, `setup-go-virtual`). F6 is built; what is left is in [go-plan.md](plans/go-plan.md)'s "What … left".
   - **F7 · Maven (with Gradle basics):** specified on 2026-12-13 ([maven-plan.md](plans/maven-plan.md), twelve packages MVN-P1 and
     MVN-1 to MVN-11, 21 builder-days; a format of its own at `/api/maven/`, Maven 2 layout only; a release file never changes,
     snapshots are timestamped builds; `maven-metadata.xml` computed from rows on every read; Maven Central, Google and the Gradle plugin
     portal as presets; one client image for Maven and Gradle). A sweep of a snapshot's superseded builds exists and is off by default, the
     owner's answer of 2026-12-13 (Q-MVN-27, after "(b) 7 Tage" and the case of a build a `pom.xml` pins by its stamp); turned on, its
     window holds 7 days after the last read. MVN-1 landed on 2026-12-13: the leaves `layout`, `version`, `pom`, `metadata` and `jar`
     under `internal/formats/maven/`; the version order is a port of Maven Resolver 2.0.27, 0 differences in 205,984 comparisons against
     the resolver itself, the golden documents read and written back byte-identical by Maven 3.10.3. MVN-2 landed on 2026-12-13: a local Maven
     repository takes one `PUT` per file as Maven and Gradle deploy, keeps a release file once, checks a POM against its path and serves
     each file with its checksum files; a checksum file on the format's route is taken by the format host (ADR-470, Q-MVN-29; tables
     `maven_files` and `maven_builds`, migration 00256). MVN-3 landed on 2026-12-13: the three metadata
     documents are computed at each read from the files the caller may read (strong `ETag`, `304`, their checksum files, byte for byte
     MVN-1's golden files), a base-version name reads the newest build, a removed file keeps its tombstone and comes back by restore, and
     `.asc` is a publisher's OpenPGP signature (Q-MVN-30, H-3443). MVN-4 landed the same day: a remote fetches a file once and keeps
     it, revalidates documents and checksum files after 600 s, remembers an upstream's `404` for 300 s, checks every fetched file
     against the upstream's `.sha1` before storing (`502 upstream_integrity_mismatch`), renders an artifact's document from the
     upstream's versions and the ones it holds, and records what it fetches as a deploy does (Q-MVN-31, Q-MVN-32, H-3454, H-3455).
     MVN-5 landed the same day: the presets `maven-central` (the default), `google` and `gradle-plugins`, each with the hosts it
     redirects to, a preset that names the file its connection test asks for (Google's, ADR-472, Q-MVN-33), a connection test that tells
     a web site from a Maven repository, and a version's download of its POM, its packaging's main file and Gradle's module, which a
     mirror pass stores for the literal `groupId:artifactId` its include names (Q-MVN-34). MVN-7 landed the same day: a version's POM facts, files and
     dependencies by scope for the version page, the Java line a main JAR's class files need (a local's deploy and a remote's fetch)
     judged against Java's end of life, Maven's ranges and version lines, and the advisories of OSV's ecosystem `Maven` (Q-MVN-35).
     MVN-6 landed the same day: a virtual merges its members' artifact documents (per version the first member that has it, a remote
     member skipped by its `versionPolicy`, a caller who may not fill a remote sees what it stored), assembles a group's document from
     its members at each read (Q-MVN-37, H-3464), takes a snapshot version's document whole from the first member that has it and sends
     a deploy to its target. MVN-8 landed the same day: an endpoint's exposure rules narrow a Maven
     repository's packages, paths, versions (Maven's ranges, Q-MVN-41) and pre-releases, a group's document is decided as its folder's
     artifact (Q-MVN-42, H-3470), and a hidden file answers as a missing one; on a remote of every format a hidden file and one missing
     upstream still answer different `404` texts (the shared remote engine's, a small platform package). MVN-9 landed the same day: the task
     `maven-sweep` removes, hourly and only where a local turns `maven.snapshotBuildSweep` on (off by default, the window's field holding
     7 days, the owner's Q-MVN-27), a snapshot build superseded and unread for the window, never the newest or a release, holds while a
     Bastion's download reports are behind, offers a dry run and lists a version's earlier builds (Q-MVN-39, Q-MVN-40). MVN-11 landed
     the same day: the e2e set `maven` (Maven and Gradle deploy to and resolve from a virtual, a snapshot's two builds, a release's
     second deploy refused, Gradle's `1.+`; about 9 runner minutes, only on a change of Maven's own files, and in the nightly), the
     dev edge's certificate for a handshake without SNI (Q-MVN-43). FU-1 landed the
     same day: a Maven group's document costs two statements whatever the group's size (`GroupPluginFacts`, H-3442 closed), a remote's
     file missing upstream answers the not-found of a hidden one, the engine's other `404` texts too (`errs.UpstreamMissing`, the
     cause in the log), and a guide table's error code stays one word (R-UI-125). MVN-10 landed the same
     day: the setup of Maven (`settings.xml` with one credential `quader`, a mirror for a remote and a virtual, a profile with snapshots on)
     and Gradle (Groovy, the token in `gradle.properties`), the guide, the creation flow with the presets and the advanced settings, the
     version page with the POM's facts, files by their coordinates, dependencies by scope and **Earlier builds** (Q-MVN-45, Q-MVN-46).
     F7 is built; what is left is in [maven-plan.md](plans/maven-plan.md)'s "What … left".
     `mavenvirtual` was red once MVN-7's fill hook read the main JAR: a version counted as stored by any hooked file; now a format
     names its lead files (`LeadFillInspector`, ADR-474, Q-MVN-38). MVN-P1 landed on 2026-12-13: Java (`eclipse-temurin`) is a
     product of the end-of-life data, a line judged as a .NET target is. OC-10 landed on 2026-12-13 (in F4's bullet).
3. **Faster tests and releases** (the owner, 2026-12-12: "Bitte kümmere dich weiter um die Beschleunigung der Tests"), without
   lowering what a test asserts ([build-and-test.md](../developer/build-and-test.md#the-unit-runs-time)): a new worktree's lint
   starts from the main checkout's cache and goimports runs as its own command (both landed on 2026-12-12); the unit job is bound
   by its runner's CPUs, so the order of its packages changed nothing and only less work shortens it. UT-1 landed on 2026-12-12: nine of the heaviest unit tests and packages cost about 1,067 → 274 CPU-s on the development
   machine in the job's mode, no assertion weakened, each change held by a mutation that still fails ([build-and-test.md](../developer/build-and-test.md#the-unit-runs-time));
   what the unit job gains in CI is derived (at most about 100 s of its window) until the next push's job measures it. UT-2 landed on 2026-12-12: a test binary writes the
   coverage blocks of the packages it links, not all 213,420 of the module (`test/coverage/exec.sh`), the generator's tests read the
   documents once, the source scans filter before their expressions; `make test` about 2,400 → 1,200 CPU-s with the same blocks, and
   the two slow render screens 105 → 35 s and 85 → 60 s ([build-and-test.md](../developer/build-and-test.md#the-unit-runs-time),
   test-cost.md §3.5e). UT-3 landed on 2026-12-12: the integration tier writes its coverage in Go's binary form and merges it once
   (shard c's 16 binaries 44–59 → 27–30 s), the held switch of `admin-upstream-busy` is a held load `settle` knows (94 → 6 s), api/v1,
   testformat and archtest parse and generate their shared inputs once (106 → 74, 80 → 56, 110 → 100 CPU-s), `backup` seeds 60,000
   audit rows instead of 250,000 and uploads its seed eight at a time (about 31 s of shard c), and the walk of
   `admin-upstream-registry-cache` keeps its polled job routed; measured on the development machine, CI's gains derived
   ([test-cost.md](../developer/test-cost.md) §41). UT-4 landed on 2026-12-13: the layout checks' fixtures share one page per worker (`make ui-layout-test` about 54 → 26 s; the
   three engines' checks 15/39/35 → 10/8/7 s), a render's resize that begins no call waits for three quiet frames, not for 400 ms of
   quiet (the slow screens 80 → 54 s, 66 → 40 s, 57 → 38 s, every recorded field identical), the CI scripts' tests write their git
   history in one `git fast-import` (97 → 74 CPU-s) and `registrytoken/blob` is the vuln leg's; measured on the development machine,
   CI's gains derived. UT-5 landed on 2026-12-13: the integration shards are cut by
   the seconds their areas took (`test/integration/weights.txt`, heaviest first into the lightest shard; a new area weighs the median),
   the run reuses the binaries its build linked and the areas share one quader binary (pauses between packages 37 → 0.3 s, shard d's
   packages 2,109 → about 1,683 s, derived), a shard stopped by its limit names the package it was in, and a render of hand-chosen
   screens compares every docs shot the change reaches; the two stale shots are regenerated. UT-6 landed on 2026-12-13: a walk's act waits
   for the screen's frames where no call can begin any more (the act waits of seven screens 8–20 s → 2–10 s, every recorded field of 456
   pictures identical), a call carries the document that began it (Firefox's flake of `requests.spec.ts`, about 1 in 300, gone in 600
   runs), the two `ciworkflows` tests 6–9 → 2.8 and 2.1 → 0.6 CPU-s; `namespace-oci-deep`'s red was the product's: a list measured its
   columns before a late icon font, now measured again on every font load (`data-table.ts`, `tab-strip.ts`). UT-7 landed on
   2026-12-13: a screen's load waits for the screen's frames once its calls have answered, not for 400 ms of quiet (a load's wait 632 →
   356 ms median over 81 loads, every recorded field of 582 pictures identical), `loadWorkflows` parses once per test binary (31 callers
   12 → 2.4 CPU-s), `valkey`'s clients watch the same two failovers (`TestFailover` 68 → 24 s), `proxy`'s environments clone the
   migrated template (the area 484–614 → 176–201 s) and `vulnapi`'s scale seed writes only what it asserts (the area 93–102 → 77–90 s);
   measured on the development machine, CI's gains derived (shard a about 230 s, c 45 s, d 15 s until the weights are refreshed). The
   weights were refreshed from Test and Release 49102030418 (the shards' packages 1,450 to 1,593 s there, planned now 1,546 to 1,550 s;
   UT-7's gains show after the next refresh). UT-8
   landed on 2026-12-13: the areas `authz`, `audit`, `bastioniface`, `bastionreg`, `login`, `virtual` and the stack clone the migrated
   template (the areas 106–263 → 26–85 s locally; CI's shards a about 135 s, b 145, c 155, d 25 less, derived), two slow tests wait only
   for what they assert, the Bastion leg runs its two sites side by side, builds the mismatch's images during the grace period and keeps
   its cluster (about 6.5 of 33 min, derived, not yet run on kind), and `settle` counts a call answered between two looks (2,667 pictures
   compared). UT-9 landed the same day: the Bastion's test world claims jobs every 200 ms (`TestR_BAS_104` 24–57 → 20–24 s, `109` 25–40 → 21–25 s
   locally; the catalogue's 5 s debounce kept, a product setting only tests would use is no option), `backup`'s nine resumption points
   restore side by side, four at a time, each into an empty database of its own (`testenv.StackOptions.Empty`; 46–69 → 18–24 s; the
   lock table bounds the four), the check that a load gives up after five rounds loads a chain of twenty calls (201 runs under load, no
   'frames'), and `e2e (access-long)` starts in the scatter profile and builds its suite while the cluster comes up (about 3.3 min
   less, `e2e (push)` about 2.8, derived, not yet run on a runner). UT-10 landed the same day: `TestR_BAK_021_KillNine`'s three kills restore side by side under one cap of four (`restoreSlot`; 48–108 → 28–54 s locally), access-long raises `starts_per_address` to 120 through the leg's `make dev-up` and paces its logins from the release's ConfigMap (about 165 s, derived), E1.13's uploads and first download share one rollout (about 60 s, derived), and the layout legs start the dev server beside the backend builds and seed their files and image layers eight at a time (`seedContent` 96–100 → 43–50 s locally, about 50 s each of the six legs, derived; no leg run on a runner yet). Not taken: `GORACE=atexit_sleep_ms=0`, which would save
   the one second every test binary built with coverage sleeps at its exit (about 47 s of the job), because it lowers what the race
   detector reports of goroutines still running at exit, and the owner asked for speed without lowering what a test asserts.
   UT-11 landed on 2026-12-13: `backup`'s installations and journal twins clone the migrated template (the area 360–370 → 256–283 s
   locally; shard a about 135 s less, derived), the render seed collects a link's downloads at its end (the link phase 10–24 → 0.3 s;
   about 15 s a layout leg, derived), three states of the npm remote's walk change their query in place (5–9 → 0.4–0.6 s each), and
   WebKit's flake of `requests.spec.ts` was the test's: under load the act's 200 ms call had been answered before the first look, so
   five cases hold their call 2.5 s (at background priority 12 and 16 of 32 runs failed before, 0 of 32 after; the fixtures job about
   17 s longer).
   UT-12 landed on 2026-12-13: `Stack.WaitJob` follows a job while it moves and fails at once with its state; `TestR_VULN_034` (the
   end-of-life sync had held the vuln queue's slot 4.2 s in CI), `TestR_OCI_040_AConfigurationLeftUnread…`, the Bastion's feed reset
   and restore and `TestMemoryAdmission` (the pool's wait past the harness's 3 s retry bound, reproduced) wait for what they assert,
   and the backup target's SSE refusal is a unit test without five retries (shard a about 15–20 s less, derived). UT-13 landed on 2026-12-14:
   an image whose scan delay ends while a scan run reads the schedule is scanned at once, not at the next schedule
   (`VulnImageNextNew` skipped the row), and the integration stacks refuse the advisory sources at once instead of waiting for a name
   lookup of their `.invalid` hosts, which held the vuln queue. UT-14 landed on
   2026-12-14: Semantic Release waits for 18 jobs side by side on the small pool, and of its 1,842–1,935 s from push to release
   992–1,151 s were waits for a runner (runs 49366659482, 49375386632; test-cost.md §50); the shards are cut by run 49375386632's
   seconds (planned 1,557 → 1,387 s, the slowest about 60 s sooner, derived), an integration stack schedules no advisory sync (a new
   worker's first 6 s: 29 → 8 WARN or ERROR lines; Q-ARCH-1277), and the kit's time bounds run in `build-no-node` behind its build
   (the unit job 47–60 s shorter, derived; Q-ARCH-1278). `OSV_MODE=off` and `KEV_MODE=off` stop nothing a store does (a store reads only
   the stored advisories and KEV rows): 61 of the 66 and 5 of the 6 settings went, the rest stay where off is what the test means (LO-97).
4. **M8 · copy, move, the trash can and promotion** (the owner's choice of 2026-12-12, [decisions.md](decisions.md#2026-12-12--promotion-is-built-with-m8s-copy-and-move)):
   planned on 2026-12-13 ([m8-plan.md](plans/m8-plan.md): eighteen packages, 39 builder-days, no question for the owner; Q-STOR-741 to
   Q-STOR-750, Q-UI-2076, Q-UI-2077, ADR-480, ADR-481). Two lanes: A M8-1 (the formats cascade on every reason, before the trash), M8-P1
   (the trash engine), M8-P2 (restore), M8-P5 (the screens); B M8-P3 (the copy and move engine), M8-2 (npm), M8-4 (OCI's promotion, OC-8),
   M8-P4 (the dialog); then the copiers of the other formats and M8-P6. M8-1 landed on 2026-12-13: Helm, Go, PyPI, Maven, OCI and Ollama
   take their companions, tags and referrers along on every reason (`delete`, `trash`, `move`, `purge`), OCI's untagged sweep counts
   what the trash holds as live, a purge leaves a path stored again alone (Q-STOR-757), Ansible's `OnItemsRestored` drops a restored
   archive's tombstone (Q-STOR-756), kit check 9 replays every removal per reason (H-3320, H-3391, H-3324, H-852 closed; H-3505 new,
   FU-8's). M8-P3 landed on 2026-12-13: `POST /api/v1/content/copy` and `/move` and a version's `…/copy`, each unit in a
   savepoint of one transaction, `dryRun`, the jobs `items-copy` and `items-move` above the synchronous bound, a move removing with reason
   `move` after the source format's removal check, the contract's `ItemsCopier`, `VersionCopier` and `NoCopy`, kit check 31
   (Q-STOR-751 to Q-STOR-755, H-3500). M8-2 landed on 2026-12-14: npm's copier and
   promotion; a copy's shadowing check is the publish's, once per name before the transaction (Q-STOR-761), the target's writer decides
   claims and ownership for the copy's caller (Q-STOR-762), a refused unit discards what its hooks registered (Q-STOR-763); H-3500
   closed. M8-P1 landed on 2026-12-14: a person's delete, a protocol delete and a cleanup rule's removal in a local repository move the
   files to the repository's trash can, one `trash_operations` row per deletion; an overwrite keeps the replaced content there
   (Q-STOR-746); the collection run purges expired entries by whole operation (Q-STOR-757); the trash is the deletion, so OCI and
   Ollama journal at the trash (Q-STOR-760); `trash {enabled, retentionDays}` in the storage settings (on, 14 days; Q-STOR-749,
   Q-API-531); trashed bytes count in the usage; every query over `items` names `trashed_at` (Q-STOR-750, archtest); a version's folder
   takes its generated items along (H-3513 closed, ADR-484). It fixed M8-P3's `ReplaceWithCopy`, which still set a dropped column: every
   overwrite by a copy had answered `500` since M8-P3, and no test had overwritten by a copy. M8-4 landed on 2026-12-14: a
   container image's tag or digest is copied and promoted with its closure (index children, blobs, referrers, attachment tags; at most
   4096 manifests; Q-OCI-336 to Q-OCI-338), a remote copies only what it cached (`oci_not_cached`, Q-STOR-764), a copied signature
   becomes an attachment of the target's carrier without the installation's trust (Q-STOR-765), every copy is judged by the target's
   vulnerability policy, malware scan, image scan and grades as a publish there (Q-VULN-369, Q-MAL-158, ADR-489), and npm's copy moves
   `latest` by the target's guard (Q-NPM-101). What it left: a copy from a remote source is tested at the unit tier only, the grade's
   poke not at all. M8-P2 landed on 2026-12-14: the trash can lists, restores and
   removes for good (`/api/v1/trash-can/operations`, `/items`, `/restorations`, `DELETE /items`, `/purge` as the job `trash-purge`);
   a restore takes whole units, by package within a deletion, each in a savepoint and admitted by the patterns, the quota and the
   shadowing check; a version published again stays in the trash; `artifact.restored`, `artifact.purged` (Q-STOR-747, Q-STOR-767 to
   Q-STOR-769; H-3260 closed); OCI and Ollama journal what a restore brings back (Q-OCI-339, Q-OLL-60); a restore brings a signature
   attachment back (Q-SIG-498). What it left: the Ansible reindex after a restore stays whole (H-3505, Q-ANS-155). M8-3 landed on
   2026-12-14: a NuGet version is copied and moved as a push into the target decides (`nuget_version_exists`,
   `nuget_symbol_package_exists`, `nuget_version_deleted`, the ID's owner, a move's tombstone), its symbols served by key in the target
   (Q-NUGET-187 to Q-NUGET-189); a copied generated item stays generated (Q-STOR-770). M8-P4 landed on 2026-12-14: **Copy to…** and
   **Move to…** in a file's and a folder's menu and **Copy to…** in a version's, one dialog with the target (the first local one by
   default), a folder browse, a dry run reported by version and refusals in the reader's language, **Advanced** for a format that
   renames (Q-UI-2082 to Q-UI-2084, Q-STOR-766). The copiers of the other formats landed on 2026-12-14: Maven every snapshot build
   included (M8-5), PyPI with its companions (M8-6, ADR-494, and `Descriptor.CopyRenames`: only a format that states it renames, OCI
   and Ollama),
   Helm with its `.prov` (M8-7), Go keeping its checksums (M8-8), Debian into the target's distributions (M8-9, Q-DEB-158, Q-DEB-159),
   Ansible with its documentation (M8-10, Q-ANS-156, Q-ANS-157), Terraform signed with the target's keys (M8-11, Q-TF-84, Q-TF-85) and
   Ollama under another name or tag (M8-12, Q-OLL-61, Q-OLL-62, `ollama_not_cached`). What they left: a move of an Ollama tag whose
   closure another kept tag shares answers `409 ollama_referenced` for the whole request, a status `content/move` does not list (OCI very
   likely the same; to make a source's refusal a unit's refusal, or let the format's cascade take what nothing else names); the copy
   dialog maps `ollama_not_cached` and Terraform's refusals to "The target refused it."; a public Go module copied into a virtual's member
   counts as private to the checksum relay (H-3545); an
   Ansible version copied from a remote takes no upstream signature along (H-3548) and shows its documentation after the target's reindex
   (H-3547); a refused Debian unit can leave a spurious index build (`pendingRaises` survives the savepoint); a copied Terraform version
   whose row is lost cannot be reindexed (H-3549); `package.published` details are not held to the event's schema. M8-P5 landed on
   2026-12-14: the repository's **Trash can** page (More actions), the administrators' `/admin/trash` with **Empty trash can**, and
   Settings › Storage › Trash; one row per deletion named by what was deleted (an image by its tag, Q-API-540), its files with their
   checksums in the details, a restore's reason and **Restore and replace** in the row, a restore job's progress live; the delete dialog
   says how long a deletion is kept; `GET /api/v1/trash-can/settings` for every signed-in caller (Q-API-539, Q-UI-2085, Q-UI-2086). M8-P6
   landed on 2026-12-14: `Register` refuses a format with package names and the class local that has neither a copier nor `NoCopy`
   (ADR-480 built, R-STOR-019 and R-STOR-119 built); a savepoint rewinds every transaction value a kept hook holds (`meta.Rewindable`,
   Q-STOR-776), which fixed Debian's spurious index build and a skipped revision raise of the package writer after a refused unit;
   npm's and Debian's restores are journaled (Q-STOR-777; since chains 77 and 78 through the platform's journal, Q-NPM-134 and Q-DEB-302; H-3538 closed). The leftovers
   went to two packages beside each other, M8-L1 (the server's) and M8-L2 (the screens').
   M8-L1 landed on 2026-12-14: a move leaves in the source what another kept tag still names and reports it per unit (`kept_in_source`,
   `MoveKeeper`, Q-STOR-778, ADR-506), a public Go module copied into a local repository stays checked through a virtual's relay (Q-GO-42,
   H-3545 closed), a signature file in the trash no longer counts as attached (Q-STOR-779, H-3509 closed), an Ansible restore or copy
   reindexes only the archives without rows (Q-ANS-159, H-3505 narrowed), every format writes `package.published` in its one documented
   shape, kit check 31's dead branch is gone. Open with its reason: H-3549
   (Terraform: a backup repairs what a lost row needs); M8-L3 landed the same day: an Ansible version copied from a remote keeps the
   signatures its upstream published as the target's own rows (Q-ANS-160, H-3548 closed), a NuGet version copied from a remote gets its
   `.nuspec` by the job `nuget-nuspec-extract` (Q-NUGET-193, H-3541 closed), and a move whose source removal still conflicts refuses only
   that unit (tested). M8 is built whole; what stays open of it is H-3549 with its reason. M8-L2 landed the same day: the copy dialog says why each item was refused, one sentence per code of a closed list `CopyCode` that a
   test holds to every copier's refusals (Q-UI-2090); targets of files are asked for `deploy` without a path, which the permission check
   already answers as "anywhere in this repository" (Q-API-549, H-3537 closed; H-3551 was no gap, Q-UI-2085 corrected); a virtual target
   that writes into the source is left out before the dry run (`deployTarget`, Q-API-550, H-3536 closed); a deletion's files have a page
   of their own (Q-UI-2091, H-3552 closed); the browse asks `files=false` (Q-STOR-780, migration 00264); the capacity section keeps what
   is typed; the property sets' trail shows the list; secrets.md counts 11 sealed columns. `ListChildFoldersDirect` reads its
   partial index alone (RS-38, measured on 4,500 files in 320 folders).
5. **What is begun, built whole; what is left, worked off** (the owner, 2026-12-13, [decisions.md](decisions.md#2026-12-13--this-session-completes-what-is-begun-no-new-registry)): no format of block D is
   begun. Planned on 2026-12-13 in two plans: [formats-completion-plan.md](plans/formats-completion-plan.md) (every begun format
   whole, Hugging Face's L3 included: 40 packages FC-1 to FC-42, 76 builder-days, FC-6 only on the owner's answer to Q-NPM-68, §4) and
   [rest-plan.md](plans/rest-plan.md) (the platform's, the operations' and the test machinery's open rest: 25 packages RS-1 to RS-25,
   50 builder-days, no question). **How a slot is filled:** an M8 package whose dependency has landed first; otherwise, in turn, the
   next package of the formats plan and of the rest plan, each in its plan's lane order. FC-23 and RS-21/RS-22 never run at once (both
   in `internal/bastion`). FU-8 landed on 2026-12-13: a NuGet version's folder is deleted in one request (its `.nuspec` an
   ordinary item, Q-NUGET-185), a model card the upstream fails to serve fails no download (Q-HF-60), a suggestion is marked deprecated
   by its format's named latest; npm's download buttons do not wrap in German (390 px breaks the file page's row the same in English).
   What it left: H-3513 (a version with indexed symbols still answers `409`) and the unused `Companion.Generated`, both handed to
   M8-P1; H-3505 (the Ansible reindex after a restore reads every archive) waits for the next small package, since M8-1 was not on
   FU-8's base. FC-10 landed on 2026-12-13: Hugging Face's local and virtual classes are specified
   (R-HF-020 to R-HF-039, Q-HF-62 to Q-HF-81, ADR-486, [security/huggingface.md](../security/huggingface.md)); read in the clients'
   sources: `hf_xet` checks no hash on a download, so xorbs are synthesized from the stored file and FC-16's chunk index and BLAKE3
   fall away; a repository holds 150 GiB a file, the most an upload session takes. FC-11 to FC-20 change as its report says (FC-12
   and FC-13 grow, FC-14 and FC-16 shrink). FC-1 landed on 2026-12-14: `npm search`
   and `pnpm search` find a repository's packages (`-/v1/search` with `scope:`, `keywords:` and prefixes, a virtual searching its
   members in order, a remote only what it stores, each name through the caller's read and the resolver's claims; Q-NPM-99, Q-NPM-100,
   ADR-488); a package whose `latest` a view hides is not listed (H-3530), a search deciding names one by one reads at most 50,000
   matches (H-3531); its kind scenario runs first in the npm leg. RS-1 landed on
   2026-12-14: named outbound proxies under Settings › Outbound proxies and `/api/v1/system/outbound-proxies` (`409 proxy_in_use`,
   `proxy_default_taken`, a sealed password, bypass hosts, one default per scope `repositories` and `system`), chosen per request by a
   remote's mode or the purpose's default, else the environment; `Proxy-Authorization` goes to the proxy only; a replica that cannot read
   the table does not start (Q-REPO-571 to Q-REPO-573, Q-API-536 to Q-API-538, Q-UI-2080, Q-UI-2081, ADR-490, H-3534, H-3535). FC-21
   landed on
   2026-12-14: a cleanup rule never removes the
   commit a branch, a tag or a named revision of a Hugging Face remote's stored documents names, `main` included, read as the model's page
   reads them (`formats.ProtectedRef`, R-HF-004, Q-HF-82, Q-HF-83, ADR-499); a deleted tag a client resolved kept its last commit
   (H-3554, closed by GAP-71b with chain 59).
   FC-26 landed on 2026-12-14: a Terraform provider's zip is a route of its own that declares its clients' digest check, so with
   signed links
   switched on the zip may go by a link of the object store while `SHA256SUMS` and its signatures always stream through Quader's check
   (R-STOR-071, Q-TF-86); the terraform set gains Q-TF-38's case of an overwritten object, which each of the three clients must refuse.
   RS-7 landed on 2026-12-14: `batch-create`, `batch-update`, `batch-get` and `batch-delete`
   under a project's repositories, each entry a savepoint of one transaction, a write batch all or nothing with every refused entry
   pointed at, `repositories.batch_limit` bounding the count (R-REPO-014, R-API-023, Q-REPO-574 to Q-REPO-576, Q-API-542, Q-API-543,
   H-3555, H-3556, ADR-500). FC-3 landed on 2026-12-14: `GET …/npm/packages/{packageName}/versions/{version}` answers a version's
   checksums, size and publisher from what the repository stores, a virtual from the member the tarball would come from (R-NPM-039,
   Q-NPM-104). FC-33 landed the same day: an Ansible collection's `highest_version` is its highest release, a pre-release only without one
   (Q-ANS-158, H-1970 closed). RS-13 landed the same day: `GET /api/v1/system/locks` names each coordination lock's replica and class,
   and `…/system/log-levels/override` raises log levels on every replica for a while, reverted by each replica's own timer (R-OPS-012,
   R-OPS-026, R-API-045, Q-OPS-481, Q-OPS-482, Q-API-544, ADR-502); no screen, the spec names only operations. RS-19 landed on 2026-12-14:
   a project's Owner chooses a pipeline that administers the project (`/api/v1/projects/{key}/ci/provisioning`, a section of the
   project's CI page), with the Owner's role on the operations that declare a project role and only while its writer is still Owner,
   checked on every request (R-CI-041, Q-CI-141 to Q-CI-143, Q-UI-2088, Q-UI-2089, H-3565, H-3566, migration 00263); a delegate gets the
   snippet of a delegated mapping (R-CI-027). FC-2 landed the same day: npm's reindex (`npm-reindex`, a checkpoint per batch, the section
   **Package metadata** of a local repository; R-NPM-035, Q-NPM-106, Q-NPM-107, H-3571). What it left: `npm-reindex.ts` copies
   `nuget-reindex.ts` (one shared panel before a third format needs one). FC-7 and FC-8 landed on
   2026-12-14: a NuGet remote or virtual repository passes on its upstream's vulnerability information (`nuget.vulnerabilityInfo:
   upstream`, the default on remote and virtual repositories while scanning is off; a virtual renames its members' pages and takes at
   most 16; R-NUGET-023, Q-NUGET-190, Q-NUGET-191, H-3575), and where the mode is `local` every registration entry lists the advisories of
   its version from Quader's data, replacing an upstream's list (R-VULN-032, Q-VULN-370). What they left: no test shows Quader's list
   replacing an upstream's on a remote. RS-2 landed the same day: the runtime offline switch
   (`/api/v1/system/proxy-offline` with `If-Match`, `409 offline_by_configuration`, the section **Offline** of Settings › Storage, every
   replica within the poll through `upstream_state`; switching on is journaled for a restore; R-REPO-031, R-UI-034, Q-REPO-577, Q-REPO-578,
   Q-API-551, Q-UI-2094, ADR-509, migration 00265). It stops remote repositories, mirrors and the upstream test, not the installation's
   other outbound clients (H-3574: the advisory sync, CI's and OIDC's keys, the signature trust roots); since LO-81 it also cuts the
   fetches already running. RS-8 landed the same day: a new repository starts as a **repository set**, a local, a remote of a well-known upstream and a
   virtual over both in one transaction (`POST …/repositories/quick-setup`, each part a savepoint of RS-7's batch, a refused part named
   by its pointer and rolling back all three; the chooser offers the set first, the keys under **Advanced settings**, the title "New npm
   repository set"; R-REPO-015, R-API-023, R-UI-023, Q-REPO-579 (a remote is created, superseding Q-REPO-385), Q-REPO-580, Q-API-552,
   Q-UI-2095, Q-UI-2096, ADR-512).
   FC-37, FC-38, FC-39 and FC-35 landed the same day: Maven's setup writes `${env.QUADER_TOKEN}`, the form Maven 4 expands (read in its
   source; Q-MVN-49, H-3474 closed); a Debian remote's settings remove its upstream keys after a confirmation (R-DEB-020, Q-UI-2097); an
   OCI virtual behind an endpoint with a tag range is run through in the `oci` area (R-OCI-057); PyPI's removals take no removal locker,
   since its fill and copy lock an item row before the package row (Q-PYPI-60; Q-HELM-29's reasoning corrected). What they left: no
   integration step for the Debian removal (a PATCH of `null`, a mirror's `422`), for the next package in that area. FC-14 landed the same
   day: the leaf `internal/formats/huggingface/xet/` reads Xet's chunks (schemes 0 to 2, LZ4 by `github.com/pierrec/lz4/v4`, BSD), xorbs
   and shards within their bounds and writes scheme-0 chunks, with fixtures recorded once with hf_xet 1.8.2 against a local stub
   (`hack/xet-fixtures/`; R-HF-032, Q-HF-84); hf_xet uploads xorbs and shards without their footers. FC-24 and FC-25 landed the same
   day: a Terraform virtual serves a module archive from the member
   whose download answer named it (`?qdr_member=`, Q-TF-87, H-3049 closed); a remote's upstream signature of `SHA256SUMS` is a
   signature of the role `registry`, checked with the keys of the stored download answer, listed in the panel and judged by the gate, so a
   remote with `onlyVerified` serves a provider only once it is released (R-TF-016, Q-SIG-499, H-3041 closed, H-3583); the restore runbook
   says to repeat every key promotion made after the backup (H-3044 closed). What they left: whether OpenTofu and Terraform keep the
   archive's query (the `terraform` e2e set shows it); a remote's provider zip gets no receipt attestation (R-SIG-044 names every zip).
   RS-14 landed the same day: `POST /api/v1/system/caches/flush` empties every in-process cache on every replica through the area `cache`
   and invalidates every remote's misses, no Valkey key (R-OPS-047, Q-OPS-483, Q-OPS-484, Q-API-553); a remote's or virtual's settings
   carry **Cache** with **Invalidate cache**, everything by default, prefix and scope under **Advanced** (R-UI-011, Q-UI-2098, Q-UI-2099:
   no button for the installation-wide flush). What it left: the manual's repository pages stand at their word limit. RS-9 and RS-10
   landed the same day: the spec's status lines say what is built (R-API-048, R-UI-028, R-SIG-028, Q-CUR-22, the command-line logins;
   R-STOR-008 and R-HA-013/022 excepted), the import has no end-to-end test by the owner's rule of 2026-11-20; a virtual repository lists
   another virtual of its format, `effectiveMembers` expands depth first with each entry's chain, `virtual_cycle` and `virtual_too_deep`
   (`repositories.max_virtual_depth`, default 5), two saves cannot close a cycle (`pg_advisory_xact_lock(4, 1)`), the picker offers
   virtual candidates and shows the order through them (R-REPO-018's model, R-UI-022, Q-REPO-581 to Q-REPO-583, Q-API-554, Q-UI-2101).
   Requests do not pass a nested virtual until RS-11: routing leaves a virtual member out, and the readers R-REPO-018 names read the flat
   list. What it left: the repositories manual page is at its word limit.
   FC-36, FC-34 and FC-40 landed the same day: a local Maven repository's page uploads a POM and its files, each `PUT` at its path through
   `/files/`, the coordinates read from the POM and its parent, a snapshot refused (R-MVN-006, Q-MVN-50); Galaxy's `PATCH` of a
   collection's `deprecated` goes through R-API-085's operation and answers at once, where galaxy_ng answers a task (R-ANS-060, Q-ANS-161,
   H-2163 closed, H-3596); the format pages' status lines say what is built, and the upstream registries page lists every format's
   (FC-40). What they left: R-OPS-049's Terraform row names a mirror unit no Terraform code lists. FC-5 landed the same day: npm
   trusted publishing, the exchange at the host root (npm 11) and
   below every npm registry URL (pnpm 11, Yarn 4) into the generic CI exchange, a token bound to the one package for read and deploy,
   `403 scope_not_granted` without deploy of it, `npm.trusted_publishing` (`enabled`, `token_ttl` 15m), the chart's edge rule for the
   registry-relative route on HAProxy and the Gateway API (R-NPM-022, Q-NPM-108, Q-NPM-109, Q-CI-144, Q-HA-553, H-31 live, H-3591); what
   each client sends is read in its source.
   RS-20 landed the same day: whoami gives a session's end, a non-modal dialog five minutes before it offers **Sign in again**
   (WCAG 2.2.1), and `/admin/settings/auth` shows the lockout rule with **Unlock** beside the lock and says that multi-factor
   authentication and password rules belong to the identity provider; `/admin/settings/sign-in` is gone, one page holds sign-in
   (R-AUTH-028, R-UI-002, R-UI-032, R-AUTH-040, Q-AUTH-686, Q-AUTH-687, Q-UI-2104, Q-UI-2105, H-3593). A version cell's verified badge says
   **Verified** alone, its visibility on the line below, so a German PyPI table fits at 1,024 px (Q-UI-2106; §3's finding closed).
   RS-3 landed the same day: client certificates under Settings (`/api/v1/system/client-certificates`, a sealed key, the chain bounded at
   64 KiB, stored and deleted, never changed), a remote names one and presents it, `quader_client_certificate_expiry_timestamp_seconds`
   with the 14-day warning, a TLS alert from the upstream is `502 upstream_tls_failed` outside the circuit; `remote.headers` with the
   names the spec refuses, a sensitive value kept under the header's name; the object store's `proxy_credentials_file` sent through the
   outbound layer, the chart mounting it from a Secret; migration 00266 (R-REPO-034, R-REPO-036, R-STOR-034, Q-REPO-584 to Q-REPO-586,
   Q-API-556, Q-STOR-782, Q-UI-2102, Q-UI-2103, H-3589, H-3590). What it left: the Terraform provider has no `headers`
   (no write-only argument inside a list of objects).
   **The owner answered the open questions on 2026-12-14** (asked one at a time): Q-HF-78 (a), every file of a commit is an item of
   its version, gross counted per commit (FC-11 starts); Q-NPM-68 stays (a), "Wie heute ist denke ich erstmal okay.", and asked again
   the same day (d), "Sofort klare Ablehnung" (FC-6); H-3590 (a), a client certificate stores the hosts it may be presented to (RS-26, with RS-3's rest); Q-HA-72 (b), `packages`
   serves npm's exchange below a registry URL on every edge, the regular-expression rule goes (FC-43); the small runner class runs its
   Docker containers in the pod's budget with two CPUs requested (flux-runner 88a6df1, [decisions.md](decisions.md#2026-12-14--the-small-runners-docker-containers-in-the-pods-budget)).
   FC-4, RS-11, FC-41, FC-42, RS-21 and RS-22 landed the same day. FC-4: a virtual npm repository rewrites tarball-URL dependencies to
   `-/external/<remote>/…` for the generic remotes of its project it names (`externalDependencies`, a detail setting), served by that
   remote for the caller through the host's hand-over to a files serving (R-NPM-034, Q-NPM-111 to Q-NPM-113, ADR-525). RS-11: a request
   resolves through a nested virtual repository, each virtual on the chain admitting it by its patterns, pins and gate; every reader of
   the member list reads the effective list (R-REPO-018, Q-REPO-587 to Q-REPO-590, Q-VULN-371; H-351 and H-327 closed). FC-41: a generic
   repository in the Maven 2 layout (`generic.moduleLayout`) keeps the newest versions of each module by a cleanup rule and answers a
   module's latest version (R-GENERIC-012, Q-GENERIC-48, Q-GENERIC-49, ADR-523, Maven's layout and version leaves shared as
   `internal/formats/maven2`); FC-42: a generic remote answers the SHA-256 its upstream states for a file it has not stored
   (R-GENERIC-013, Q-GENERIC-50). RS-21: Terraform's discovery and an Ollama pull work through a Bastion on a bound host (R-BAS-057,
   R-AUTH-050, interface version 26; H-3000 and H-3118 closed); RS-22: an anonymous `/v2/_catalog` at a Bastion is answered from the
   public catalogue, never forwarded (R-BAS-099, Q-BAS-563 to Q-BAS-565, ADR-524). What they left: Yarn 4 sends no credentials for a
   tarball URL, so a private generic remote fails with Yarn (R-NPM-034); a mistyped key of `externalDependencies` is skipped silently
   (Q-NPM-112); H-3600 (a redirected file has no digest until stored);
   §2's two items of FC-41.
   FC-23, RS-26, FC-11 and RS-4 landed the same day. FC-23: a Bastion's list of a Hugging Face model's commits names each by its
   branches and tags, dates it and opens on the newest, the catalogue builder reading every list with `include=refs` and
   `include=declaredSize`, and a ref that moves to a stored commit renders the model again (R-BAS-104, R-BAS-105, Q-HF-91, Q-BAS-566;
   interface version stays 26). RS-26: a client certificate stores the hosts it may be presented to, 1 to 20 patterns fixed at
   creation, a remote whose upstream host matches none refused with `422 certificate_host_refused`; a client with a certificate has
   two transports, one that never presents it (H-3589 and H-3590 closed); the storage page links **Client certificates**;
   `QuaderClientCertificateExpiring` warns from 14 days before the end (R-REPO-034, R-UI-034, Q-REPO-593 by the owner's (a),
   Q-REPO-594, Q-API-558, Q-UI-2112, Q-UI-2113, Q-OPS-485, ADR-526, migration 00267). FC-11: Hugging Face's class local stores each
   commit with its files, branches and tags and answers model info, tree, paths-info, refs, the revisions and `resolve` from them; all
   21 routes of L3 are declared, a write not yet built answers 501, a Xet read or a page 404; a commit's files are removed together
   (R-HF-001, R-HF-020, R-HF-021, R-HF-036 in part, Q-HF-78 by the owner's (a), Q-HF-86 to Q-HF-88, migration 00268). RS-4: a generic
   remote with `cache.storeArtifacts: false` streams each file to its client, hashed on the way and the last part held back until the
   digest matches, and stores nothing; a format opts in by its descriptor's `PassThrough` and kit check 32, a repository whose malware
   or signature gate needs a stored copy refuses it at save (R-REPO-044, Q-REPO-595 to Q-REPO-597, Q-UI-2114, ADR-528, H-3610,
   H-3611). What they left is in §2.
   RS-12, FC-6, FC-43 and FC-12 landed the same day. RS-12: a file is deployed from content Quader stores without its bytes
   (`Quader-Deploy-By-Checksum: ?1` with a SHA-256 `Repr-Digest` and an empty body, or transparently on `Expect: 100-continue`;
   `404 content_not_found` alike for content unknown and unreadable), and the file search takes `property=key=value`, at most ten
   pairs, with a **Property** field in the Files search (R-STOR-008, R-API-026, R-API-028, R-UI-015, Q-STOR-783 to Q-STOR-785,
   Q-API-559, Q-UI-2116, H-3613). FC-6: pnpm's unpublish or deprecation through a virtual repository is refused at once with
   `400 npm_virtual_rev` naming the deployment target, the merge's `_rev` recognised by its form `0-<hex>` (R-NPM-009, Q-NPM-68 (d));
   FC-43: `packages` serves npm's exchange below a registry URL on every edge, the regular-expression edge rule is gone, every path
   `Prefix` again (R-HA-037, R-NPM-022, Q-HA-72 (b), ADR-155 amended, Q-HA-553 superseded, H-3591 closed). FC-12: Hugging Face's
   local class takes `create_repo`, `delete_repo`, preupload, the NDJSON commit with `parentCommit` (`412` when stale), branches and
   tags from its clients, kept and LFS files linked by digest through the new `Ingestor.Stored` (R-HF-021 to R-HF-026, R-HF-036,
   Q-HF-92 to Q-HF-95, H-3617 to H-3619, ADR-532; contract version stays 24). The collapse test of the `e2e (npm)` set counts only a
   lock the flight adds. What they left is in §2.
   RS-15, RS-5, RS-23, FC-16 and FC-17 landed the same day. RS-15: `/api/v1/` compresses JSON answers of 1 KiB and more with gzip when
   the client accepts it, never an answer that can carry a secret: the property that carries one is marked `x-quader-secret` in the API
   document and every operation reaching it is found (19 today), with a check of the bytes for a Quader token behind it; a synchronous
   handler that has not answered within `api.handler_timeout` (30 s) gets `503 handler_timeout`, an operation marked
   `x-quader-duration` excepted; a raw download names its content type from Quader's own table of file names, no longer from Go's
   `mime` package (R-API-017, R-OPS-034, Q-API-560 to Q-API-562, Q-OPS-486, Q-OPS-487, H-3623, H-3624, ADR-534). RS-5: a remote's
   metadata document a client uses is noted per replica and written once a minute; `remote-cache-cleanup` removes the documents unused
   past the period with the rules that keep files (R-REPO-046, R-STOR-045, Q-REPO-600, Q-REPO-601; H-2583 closed, H-3627). RS-23: the
   model check reads joblib's seven compressed containers; kit check 33 holds a format's file properties to its namespace; a Bastion
   shows a model card's images and names a model's commits in its crawler text; the client-certificate field offers only certificates
   for the upstream's host, one host-pattern rule (`internal/hostpattern`) serving every check; turning pass-through on is refused at
   save under the installation's malware switch (Q-REPO-598, revising Q-REPO-595); the cleanup editor offers release lines for Maven,
   Helm, PyPI and Go as the server accepts them; a format setting's choice is as wide as its longest value (R-MAL-044, R-STOR-020,
   R-BAS-107, R-BAS-121, R-REPO-034, R-REPO-044, R-STOR-038, Q-MAL-159, Q-BAS-568, Q-BAS-569, Q-UI-2117, Q-UI-2118). FC-16 and FC-17:
   `huggingface_hub` reads a file above `huggingface.xet_read_threshold` by Xet from both classes, its read token a registry token of
   its own kind, its xorbs synthesized from the stored file under the download limits (R-HF-029, R-HF-033, R-HF-034, Q-HF-68,
   Q-HF-97 to Q-HF-101, ADR-535; H-2921 closed, H-3625, H-3626). What they left is in §2. FC-13, FC-27, RS-17 and RS-16 landed
   the same day. FC-13: a local Hugging Face repository takes LFS uploads: the batch answers each object (no action for one stored or
   already uploaded, one URL with `verify` up to a part, numbered parts and a completion above), the transfers write into an upload
   session found by the object's SHA-256 under an upload grant of the request's token, and a commit's `lfsFile` line takes the caller's
   assembled upload and ends its session in the same transaction (R-HF-021, R-HF-025, R-HF-027, R-HF-028, R-HF-038, Q-HF-102, Q-HF-103,
   ADR-537; ADR-486's upload grant built, H-3518 live). FC-27: a remote serves a Terraform module of a GitHub repository's subdirectory
   itself, the archive stored whole and answered as `archive.tar.gz//<dir>`, through a virtual too (R-TF-017, R-TF-020, Q-TF-60 revised
   to (b), ADR-539; H-3632). RS-17: the chart creates its Gateway, sets the Services' traffic policy, source ranges and
   IP families, and gives every Deployment of the roles init containers, sidecars and a lifecycle; the rendered objects are validated
   against strict schemas; the migration refuses a backup role without its grants (R-HA-014, R-HA-028, R-HA-038, R-HA-044, R-HA-046,
   R-HA-053, R-BAK-015, Q-HA-556 to Q-HA-558, Q-BAK-132, H-3633, H-3634). RS-16: an administrator collects a support bundle of every
   replica's diagnostics, redacted by what a value is, and downloads it as one tar; a bundle expires after seven days (R-OPS-019,
   R-OPS-027, R-API-045, Q-OPS-489 to Q-OPS-491, Q-API-563, Q-API-564, migration 00269, H-3630, H-3631). What they left is in §2.
   FC-18, RS-6 and FC-15 landed the same day. FC-18: a Hugging Face virtual repository resolves each model to one member (claims and
   pins, then a local member, a remote whose cache holds it, the remotes' upstreams) and runs every write on its deployment target, its
   answers naming the virtual; the first create of a model a remote member serves needs `manage` and is audited (R-HF-021, R-HF-022,
   R-HF-035, R-REPO-048, R-REPO-065, Q-HF-112; H-3617 closed, H-3641). RS-6: an endpoint that does not restrict serves one rendition of
   a filtered document; a file's page shows the type its download is served with; a management API timeout that the shutdown cannot
   wait out stops the start; a size's default reads in its largest exact unit; a remote's cleanup says cached content; the manual shows
   npm trusted publishing from a GitLab job (R-EP-018, R-OPS-034, R-API-017, R-OPS-028, R-STOR-045, R-NPM-022, Q-API-565). FC-15:
   `hf_xet` uploads into a local repository: the Xet token gains its write half, the CAS routes hold an upload's xorbs as upload
   sessions of one group, and a shard's files are reassembled into sessions the commit takes (R-HF-029 to R-HF-031, R-STOR-011,
   R-STOR-117, Q-HF-107 to Q-HF-109, ADR-541; H-3635 to H-3637, H-3646). What they left is in §2.
   RS-18 and FC-20 landed the same day. RS-18: a database ahead of its bucket answers `503`, never `404`, for a local download (the
   lag window's integration case in `files`); the cross-site failover measured once with two kind clusters: RTO 30 to 34 s, the
   database's RPO 0 (R-HA-026, Q-HA-559 to Q-HA-561). FC-20: the set `huggingface` gains one case of five steps with `hf`:
   an upload by the LFS batch and one by Xet, a branch and a tag, a 2 MiB read by Xet and a read through a virtual repository; every
   step passed against the server as it stood (R-HF-039, R-HF-026, R-HF-028, R-HF-030, R-HF-034, R-HF-035; about 11 s locally).
   RS-24 landed the same day: the shot `upstream-registries` had never been compared by any render (its screen's walk never took
   the state the shot names), so a render now fails for a docs shot of its screen whose state it never compares; the cleanup seed
   repairs a rule a reused instance's schedule ran; the members screen's renders open the remove dialog; a byte count is no longer
   masked as a digest (R-UI-276, Q-UI-2128, Q-UI-2129). The gate's purge before every render run went with LO-99 (chain 47).
   RS-27 landed the same day: the chart's own Gateway carries Quader on its HTTPS listeners alone (`sectionName`; an HTTP listener
   only with `gateway.create.routeHTTPListeners`, for TLS ended in front of it; Q-HA-562, H-3634 closed); the chart refuses an API
   role's handler timeout that the pod would refuse at start (R-API-017); an archtest rule refuses pprof labels in Quader's code
   (R-OPS-027); `quader admin storage verify` ends a connection after three copies in a row found its store
   unreachable, reports the copies not checked and goes on with the others (R-STOR-058, Q-STOR-786; Q-HA-561 notes it and keeps (a));
   an LFS batch measured once: two or three statements an object (R-HF-027). FC-19 landed the same day: a local or virtual Hugging
   Face repository's toolbar has **Upload files** (one commit of chosen files or a folder, sent through the format's own write routes
   with the caller's upload token, a file above 1 GB left to `hf upload`); a local commit is named by its branches and tags, else by
   its summary and date, its hash in Details; the setup and guide show `hf upload` and both ways a file travels; the model's and the
   commit's URL redirect to their pages; a stored file's download URL, and so a Bastion's, is its `resolve` URL (`DownloadPather`);
   the first create of a model writes `package.published` (R-HF-021, R-HF-022, R-HF-037, R-API-029, R-ARCH-008, Q-HF-113 to
   Q-HF-116, Q-UI-2124, ADR-543; H-3641 closed, H-3626 narrowed to the Bastion's Xet).
   RS-28, FC-30, FC-28 and FC-29 landed the same day. RS-28: the remote cache cleanup drops the rows a removed metadata document
   produced, in the transaction that removes the entry (`formats.DocumentRowsDropper`, kit check 34; npm keeps a cached tarball's
   version facts, Helm's index takes its entries, Debian's rows go with an index's last stored copy; R-STOR-045, Q-STOR-787,
   Q-STOR-788, ADR-551; H-3627 closed, H-3650, H-3651). FC-30: `terraform login` and `tofu login` sign in through the approval page,
   the authorization code grant with PKCE and a loopback redirect, `login.v1` in the discovery document; the login issues a personal
   access token that reads every Terraform repository (R-AUTH-036, R-TF-002, Q-TF-91 to Q-TF-93, Q-AUTH-688 to Q-AUTH-690,
   Q-API-566, Q-API-567, Q-UI-2132, Q-UI-2133, ADR-550, H-3654, H-3655, migration 00270). FC-28: a module version shows the READMEs
   of its submodules and examples, each a view addressed by `//modules/<name>` (migration 00271; H-3632 closed). FC-29: its inputs and
   outputs from the `.tf` files, read with `hashicorp/hcl/v2` bounded and without evaluation, and `required_version` declared as the
   runtimes `terraform` and `opentofu` (R-TF-022, Q-TF-16 revised, Q-TF-88 to Q-TF-90, R-VULN-038, ADR-548).
   FC-44, FC-46 and RS-29 landed the same day. FC-44: an LFS batch looks up its objects in one statement of each kind, 3 or 4
   statements a batch (measured for 1,000 objects: 2,002 to 3,004 statements and 12 to 22 s before, 0.17 to 0.69 s after; R-HF-027,
   ADR-546). FC-46: every commit to a local model writes `package.published`; the view passes each version's repository and class,
   so a local model's page names the commit `main` points at; a commit no ref names shows its summary; the render seed holds a local
   model of three commits and a virtual, and the docs shots' mask takes `kB` (R-HF-014, R-HF-022, R-HF-026, R-HF-037, R-HF-039,
   Q-HF-117). RS-29: a format declares each probe as one file or its version, and the kit holds each to what it downloads (R-REPO-065,
   ADR-552); a file search by a property reads the files that carry the pairs first (a value no file carries: 22 ms to 0.1 ms at
   100,000 files; one every file carries: 62 to 100 ms; the plan measured beside R-API-028, Q-API-559); the empty answer of such a
   search is rendered; deploy by checksum's cases run on the property cases' stack (0.9 s alone, 0.3 s there). RS-25: a render state
   no longer waits after the window shrinks back (5,029 waits of 246.6 s became bare resizes of 11 s in a full pass; derived 12 to 14 s
   a CI render leg); every recorded field but sizes and per-run URLs was identical across two full passes on fresh instances.
   RS-30, FC-31 and FC-45 landed the same day. RS-30 (with FC-32): the package search and its suggestions find a version by its wiki
   text only for a caller who may read that wiki (`formats.ViewWikiFinder`, kit check 15's wiki part, a wiki-only match ranked below
   every other); Terraform finds a provider by a resource's name, `aws_s3_bucket` finds `hashicorp/aws` (R-API-029, Q-API-568,
   Q-API-569, Q-TF-82 revised, H-3656, ADR-555, migration 00272). FC-31: a remote of the OpenTofu Registry fetches its providers'
   documentation in the job `terraform-provider-docs` after the first zip, only under an OSI-approved licence, at most 5,000 pages;
   a remote of registry.terraform.io fetches none, since its terms forbid scraping and storing a significant portion of its content
   (R-TF-024, Q-TF-94 to Q-TF-98, H-3652, H-3653, migration 00273). FC-45: a Bastion serves a Hugging Face file read by Xet: it
   forwards the token and the reconstruction, keeps the file once and synthesizes its xorbs, and refuses a Xet upload at its first
   request; the main installation refuses a forwarded read of a writing route (`403 read_only`; R-HF-034, R-BAS-019, R-BAS-021,
   R-BAS-095, Q-BAS-570 to Q-BAS-572, Q-HF-118, H-3626 closed, H-3648, H-3649, ADR-554, interface version 27).
   FC-47, FC-48, RS-31, FC-49 and RS-32 landed the same day. FC-47: Ansible declares the rows its fill writes from documents and
   drops them with the removed document, a held collection's or role's rows kept (Q-ANS-162, H-3650 closed, kit check 34 runs for
   Ansible). FC-48: a Debian package whose index rows went queues the parse of the indexes that could list it and waits at most
   10 s before its digest is checked (Q-DEB-160, Q-DEB-161, H-3651 closed). FC-49: a flat Debian remote's indexes were never parsed,
   since the parse read them by hash at a path with a `.` segment that the client path rules refuse; a flat directory's index is
   now read at its plain path, so its package files are verified; a scope's parse runs again only after the not-found period
   (R-DEB-021, R-DEB-023, Q-DEB-162, Q-DEB-163, H-3659). RS-31: a local or virtual Hugging Face setup names a model of the
   repository (Q-HF-121); a suggestion asks about the latest version with its repository and class; a list's chip row keeps its
   first chip before "+N more" (Q-UI-2134); the Hugging Face kit fixture plans four files; kit check 15 fails a description
   search that finds wiki text; the UI development profile gives the anonymous class the read budget, so a render pass meets no
   `429` (Q-UI-686); the German npm file page is a render state. RS-32: the description search's SQL of npm, NuGet and Ansible is
   held to finding no version by its wiki text, and Ansible's in-memory port searches as its SQL does (Q-API-570, H-3656 closed).
   FC-50, RS-33, RS-35, FC-51, RS-34, RS-37 and FC-52 landed the same day. FC-50: APT 3.0.4, 2.8.4 and 2.6.2 ask a flat directory
   for its index by hash (measured against the stub), so a flat directory's by-hash path is a by-hash file of the remote; a path
   the client path rules refuse is refused as `invalid_path` (Q-DEB-162 revised, Q-REPO-602, H-3659 closed). RS-33: no leak, the
   gates already treated a model card as wiki content; Hugging Face's catalogue fact `Wiki` is set, kit check 15 runs for it and
   for NuGet for real (Q-HF-122). RS-35: a Bastion's catalogue asks for a version's documentation tree only where the version
   announces it (Q-BAS-574). FC-51: the housekeeping removes the SHA-512 by-hash copies APT fetches, matched by the stored file's
   SHA-256 (Q-DEB-164). RS-34: the Bastion engine's tests wait for the work their requests left running. RS-37: a Bastion's fill
   owns its request from the main installation's answer on, so a client that leaves then no longer costs the fill (Q-BAS-573).
   FC-52: the Debian gate's memory of parses is the replica's, not the process's, and a stored SHA-512 copy keeps its index's rows
   (Q-DEB-165).
   RS-36 and FC-53 landed the same day, with a fix of the render check `clipped`. RS-36: a render walk's act notes at each of its
   still frames whether a finite animation runs and looks once more after one ran, so what an animation's end begins is waited for
   also when the animation ended during the watch. FC-53: the Debian gate tells a parse that failed and waits for its retry from one
   that ended; it neither waits for nor remembers the former, so the next fill moves the retry to now (Q-DEB-163). The check
   `clipped` counts the gap of the row a cut text shares with the next control as spacing, not as room (R-UI-173).
   RS-38 landed the same day without a change of the product: Hugging Face journals neither a removal nor a restore, so a replay
   withholds nothing a restore brought back (held by `TestR_HF_025_…`); its lookup by SHA-256 and `ListChildFoldersDirect` read
   indexes (plans beside the statements). FC-54, RS-41, RS-40 and RS-39 landed the same day. FC-54: the handler bound starts before
   a Debian index state's wait, and both were 30 s, so a wait that ran to its maximum was always cut off with `503 handler_timeout`
   (chain 19's red `e2e (deb)`); `Bound` hands its cut to the handler as a context value and the wait ends before it with the state
   it reached (Q-DEB-167, R-DEB-014, R-API-017). RS-41: a remote's block keeps a namespace it covers whole from the upstream in
   search, level listings (answered from what is stored) and site links (H-2470, H-2469, H-3485 closed; Q-CUR-278, Q-CUR-279); the
   explanation of an external-marking group answers for an external member (H-2740 closed, Q-AUTHZ-451). RS-40: a cleanup run's
   preview and report name every version its rule matched but kept,
   with the reason and its detail (latest, exception, withheld, a dist-tag, a suite's newest, a ref), counted in `kept` (migration
   00274; Q-STOR-790, Q-STOR-791, Q-API-571, Q-UI-2136). RS-39: a crafted pickle held a scan slot 20 to 38 minutes, past the call's
   16-minute deadline, while the next upload waited; the walk now reads at most 2^27 opcodes of a blob and ends `past_bound`, the
   worst case measured 30 s, a weights pickle about 10 GB/s as before (Q-MAL-160, Q-MAL-161, ADR-563; H-3666 stays: a row keeps its
   slot until its walk ends). SW-2: a `/files/` read of a package-format virtual repository serves the file its members store, each
   member decided as a read through the virtual repository, a remote member from what it stores only (H-3234 closed, Q-STOR-795).
6. **The agent harness, built whole on 2026-12-16** (AG-1 to AG-12, the last in chain 65; the owner, 2026-12-14: "Es soll also
   ausgearbeitet aber nicht bearbeitet werden"): planned in [agent-plan.md](plans/agent-plan.md) with his thirteen decisions: a chat in Quader's UI on the model endpoint
   the instance administrator enters, which reads, navigates and fills every view and form while the user's click saves; the manual's
   hybrid search in a docs-search pod of its own (PostgreSQL with pgvector and Quader's own `docs-search` binary on hugot), started on
   request, and centrally at `quader-docs.guided-traffic.com/mcp` for every agent, rate-limited. Nine packages AG-1 to AG-9, about
   21 builder-days. **How a slot is filled:** AG-1 (the measurement) and AG-2 (the spec) first, then each package once the packages
   its row names have landed. Built after the formats and rest plans' packages that still run.
7. **The sweep of 2026-12-14** (the owner: "Bitte starte nochmal einen Suchlauf nach offenen Features und Bugs der bestehenden
   Komponenten"): four read-only searchers read the spec's promises, the platform's and the formats' open gaps, CI, the issues and the
   owner's installation; 65 findings became [sweep-plan.md](plans/sweep-plan.md): 21 packages SW-1 to SW-21, about 37 builder-days,
   eight questions decided by the development agent. RS-38 to RS-41 and UT-14 run beside it (RS-41
   is the sweep's first: a namespace block that still told the upstream the namespace, and the effective read's explanation of an
   external-marking group). **How a slot is filled:** the sweep's packages in its table's order, each once the package its row names
   has landed; two packages that own the same files never at once. SW-1, SW-2, SW-3, SW-12, SW-14, SW-22 and SW-23 landed on
   2026-12-14, SW-4, SW-5, SW-6a, SW-6b, SW-8, SW-9, SW-10, SW-11 and SW-13 on 2026-12-15, then SW-7, SW-17, SW-18, SW-20,
   SW-21 and SW-25, then SW-19, SW-24, SW-26, SW-27, SW-28, SW-30, SW-32, SW-33 and SW-34, then SW-31, SW-35 to SW-39 and
   SW-41, then SW-15, SW-16, SW-29 and SW-42 to SW-46, then SW-40 and SW-47, then SW-48 and SW-49, then SW-50 and SW-51, then SW-52: the sweep and its follow-ups are done. SW-52: npm's and NuGet's search and a
   Bastion's documentation search find a word PostgreSQL's parser splits (`00e3f8`: `00e3` and `f8`), by itself and by its start,
   because the question goes through the parser the vector went through; the architecture test refuses a cast to `tsquery`
   (Q-NPM-115, Q-NUGET-198, ADR-619). SW-51: a client's take-over of a background download
   opens no yield window, on another replica through the signal `flight_takeover` that names the one download, so a first pull no
   longer holds the remote's background work back for 30 s (Q-REPO-604). SW-50: a remote's signature fetch
   starts right after a pull, because a client's download no longer holds it back for half a minute (Q-SIG-501). SW-48: a Helm
   or Go remote's cached version lists who depends on it as soon as it is stored, and Go, Helm, PyPI and OCI repositories offer
   their wiki level, which decides who reads a version's README (R-API-086, R-AUTHZ-034). SW-49: a virtual repository's version
   page and its signature gate read the attachments in every member the caller reads the version through, as a pull does, so a
   signature its local member holds for an image another member serves counts (Q-SIG-500). SW-40: sizes and counts
   stand at the end of their column in every table, held by the render check `column-side`; a column holds its declared least width
   only up to its widest value, so the upstreams' list no longer wraps; the cleanup's words follow its unit, tags or files
   (Q-STOR-804, Q-UI-2155; H-2173 deleted). SW-47: the item lookup of a download runs only the parts its request asks for, each
   on a plan its connection keeps, and costs the database about half the statement time (migration 00282; Q-ARCH-1297).
   The builders that were in work ran to their end; from here one builder at a time (the owner, 2026-12-15:
   "Vorhandenes laufen lassen dann erstmal auf 1 Builder reduzieren.").
   SW-29 and SW-44: a download asks the database once, outside a transaction and bounded by its context's deadline, for a lookup
   planned once per connection (the PL/pgSQL function `live_item`, migration 00280; Q-HA-565, Q-ARCH-1292), and the scan pressure
   read after every flush of the download statistics no longer compiles with JIT (migration 00281; Q-HA-566). SW-42: the tab
   Upstream follows SW-38's licence rule for a NuGet upstream, and a version whose README is missing or empty opens on its first tab
   with content (Q-NUGET-197, Q-UI-2156). SW-43: a render pass's sheet and report count only what the pass rendered (Q-UI-2157).
   SW-45: a docs shot's snapshot no longer changes with the hour it is taken at, and a Hugging Face model without a card says so in
   the card's words (Q-HF-125). SW-16: the coverage check refuses a test that holds a built requirement as not built, and 31
   built requirements are named by the tests that hold them (Q-ARCH-1293). SW-15: the specification and the security pages say
   what the code does today (nine closed gaps deleted; the Bastion's, Helm's and Maven's gaps the code made live marked so;
   R-AUTHZ-034's wiki table names every format; the requirements nothing builds yet say so), and Go's module lists and OCI's tags
   lists of every class are tested for naming only what an endpoint exposes (R-GO-021, R-OCI-057; H-295 dormant). SW-46: the
   built requirements SW-16 found without a test have one (R-HF-015, R-SIG-027), and the coverage record reads the built web
   interface's tests and each leg of the nightly platform matrix (R-BAS-116, R-UI-001, R-HA-049). SW-41: the vulnerability findings lists leave out what a request's examination found for a reader who may not
   decide, and a refused examination is stored as a code the deciders' tab says in their language (migration 00279; Q-VULN-374,
   Q-CUR-284, Q-UI-2154; H-3701 narrowed). SW-35: a cleanup rule on a remote Ollama repository removes cached model tags as one on OCI does (Q-OLL-64), the
   scheduled-deletion figure counts a marked cached tag's manifest (Q-STOR-802, H-3691 closed), and a cleanup table's sizes and
   counts stand at the end of their column. SW-36: `make versions-check` refuses a dev-profile chart whose images are another
   release (cert-manager, internal-secrets-operator, HAProxy Ingress, Envoy Gateway), each in one Renovate group, and an amd64-only
   operator image keeps its amd64 manifest's digest (Q-ARCH-1291, H-3703). SW-37: no render asks a public registry, and a pass whose
   server did fails (`web/scripts/render-egress.mjs`, Q-UI-2149). SW-38: a NuGet version's licence never links NuGet's deprecation
   notice, which had hidden the link to its licence file (Q-NUGET-196, H-3704). SW-39: what a request's examination found is shown
   to the deciders alone; the asker reads **Waiting for a decision** (Q-CUR-283, H-3700 closed, H-3701). SW-31: a package's file
   shows its version's scheduled deletion, and **Keep** and the rule's link are offered where the mark deletes (Q-STOR-803,
   Q-UI-2153, H-3689 closed). SW-19: a cleanup rule on a remote OCI repository removes cached tags by its selectors as the cache's own eviction does
   (migration 00278; Q-OCI-342, Q-OCI-343), and a cached tag shows its manifest's properties (H-2577, H-2811 closed). SW-24: a
   replica a restore displaced writes nothing to the object stores (Q-BAK-137, H-3671 closed); an overwrite is journaled with what it
   replaced, and a removal's journal keeps each version whole (Q-STOR-800; H-3672 narrowed). SW-34: a move journals its source's
   removal, so a restore does not serve a moved file at its old place (Q-STOR-801, H-3692 closed). SW-26: the dev profile runs the
   Valkey operator 1.15.13, the version of the owner's cluster, every tier reads one SeaweedFS pin, and `make versions-check`
   refuses a second (`tools/check-server-pins.sh`, Q-ARCH-1290). SW-27: a NuGet version's page offers an icon or licence file only
   within its limits (Q-NUGET-195). SW-28: the icons of the user and group chips and the muted badges read in the dark scheme
   (1.37:1 before), and every render picture is checked for the contrast of its text and icons (Q-UI-2147). SW-30: a PyPI remote's
   version screens mark a release its upstream yanked, **Yanked upstream.** on its page (Q-PYPI-63). SW-32: in `onlyAllowed` a
   reader's ask answers `201` for any name and asks the upstream nothing; the decider's allow checks the name (Q-CUR-282, H-3688
   closed). SW-33: a column of times holds the widest time of the reader's form, so the cleanup tab's runs keep their form at
   midnight (Q-UI-2145). SW-7: a file whose version a cleanup rule marks shows **Deletion scheduled** (R-UI-282), and a
   version held in several repositories shows each repository's mark (H-2584, H-2580 closed). SW-17: a finding carries its CVE's
   EPSS score and percentile, synced by the task `vuln-sync-epss` (migration 00277), with the filter `epssFrom`, the sort `-epss`
   and FIRST's attribution; off by default, the operator turns it on (the owner's Q-VULN-21 (a), ADR-583). SW-18: R-OPS-022 is merged
   into R-REPO-016; a reindex of a remote repository, or of a virtual repository whose format builds no index of its own, answers
   `400`, and a Debian virtual repository keeps its `202` (ADR-584). SW-20: an `onlyAllowed` remote's exact-name lookup answers a
   reader as search does and a decider everything, a name a block covers is answered from what is stored, and `npm search` names
   the newest version the caller may see (H-1721, H-3669, H-3530 closed; ADR-585). SW-21: a generic remote's `HEAD` follows a
   redirect to another host as the `GET` does, without the remote's credential (H-3600 closed). SW-25: a Bastion keeps the counted
   mark of an answer whose commit failed until it checks the artifact again, at most `artifact_revalidate_after` (10 min by
   default): the cost is audit events of deliveries that happened, and every other way was dearer (Q-BAS-578; H-1290 narrowed). SW-4: a chart's README and values are read once per
   archive digest for OCI and Helm (a shared cache of 1,024 entries and 16 MiB; H-2462 closed), and an Ansible remote's
   `docs-blob/` answers a revalidation from the stored document's digest. SW-5: a Bastion carries its release's format table, so a
   fresh replica answers each format in its own way before its first handshake (H-2359 closed); an answer the main installation did
   not store is not marked counted; a broken TLS handshake logs at `DEBUG` without the address. SW-6a: a Bastion token's lifetime
   and a new CI issuer's audiences start with their defaults; a Maintainer is offered **Reserved for** only where package ownership
   is on (H-2660 closed). SW-6b: a file search hit of a disabled repository offers no address or command (H-2690 closed);
   `GET …/items` names a file's package and the file page links its version (H-2611 closed); the login approval compares the
   networks npm's poll is bound to (H-2760 narrowed); an image's rows read Pushed, Copied or Fetched (H-2172 closed). SW-8: a Hugging Face ID takes 96 characters a segment as huggingface_hub 2.7.0 does (migration 00276), and
   a file above the Xet threshold downloads with `downloadOnProbe` off (H-3625 closed). SW-9: a copy out of a PyPI remote keeps the
   upstream's yank and brings its wheels' core metadata (H-3543, H-3544 closed). SW-10: a tag an Ollama remote stores keeps a
   writer's first push of the name out of a virtual repository (H-3226 closed); an Ansible remote's address check is the fetch's
   rule (H-2471 closed). SW-11: a NuGet icon or licence outside its limits is not linked (H-1681 closed). SW-13: the HA legs'
   warm-ups failed on the shared host's CPU, not on the product: the npm load is paced and k6's tarballs are small (Q-HA-563), and
   PgBouncer's `bouncer config error` at connect is retried (Q-HA-564). SW-1: a restore onto existing object stores writes a new
   incarnation into each connection marker; the installation it replaced stops deleting, its next start is refused, and **Resume
   deletions** waits while its sign of life is fresh (Q-BAK-133 to Q-BAK-135; H-2750, H-2800 closed). SW-3: every format's removal
   and restore from the trash is journaled, the formats with a journal of their own keep it (`Descriptor.RemovalJournal`; six then, four since chain 77, none since chain 80), and a
   backup's replay withholds and lifts through the trash can (migration 00275; Q-STOR-792, ADR-569; H-3665 closed). SW-12: the
   nightly vulnerability measurement seeds its versions as the product stores them and files its regression issue through the REST
   API; an npm login of the e2e tests ends with its client or its time limit; the object store's readiness probe logs its own
   requests at `DEBUG` (Q-OPS-492). SW-14: one pin each for Valkey (9.2.2) and PostgreSQL (18.7) in every test tier, and `make
   versions-check` refuses a second (Q-ARCH-1280). SW-22: the owner's answers on a restored copy's tokens and a Bastion's sizing for
   Hugging Face stand in the spec, the manual and the Bastion chart's values. SW-23 (new, from the nightly): R-BAK-029's scenario 9
   reads each backup's numbers from its run record instead of a finished Job's log, and requires every blob in a fresh target.
8. **The leftover sweep of 2026-12-15** (the owner: "Was ist mit den bewusst offen gelassenen Punkten? Wir sollten diese angehen und
   abschließen."; [decisions.md](decisions.md#2026-12-15--the-leftover-sweep-and-its-answers)): three read-only planners checked every
   point this plan recorded as left, accepted or not run against the code, a fourth searched every format for an answer that sends a
   client outside Quader (the owner's rule of the same day); 289 points, 136 already closed, about 70 packages LO-1 to LO-125 in
   [leftover-plan.md](plans/leftover-plan.md), and 22 answers of the owner. **How a slot is filled:** four builders; the plan's order,
   data and security first; never two that own the same files. Landed: LO-1 (a support bundle's profiles and goroutine dumps carry no
   profiling label, Q-OPS-494, H-3631 closed, H-3730), LO-2 (a Terraform remote serves a held module version after the upstream removed
   it, Q-TF-99), LO-40 with LO-80 (a restore keeps a version cut into several journal entries removed, and reports a move it finds done
   as done, Q-STOR-805 to Q-STOR-807, Q-BAK-138, H-3672 closed), LO-42 (a download a remote serves without storing it is audited,
   Q-REPO-605, H-1290 narrowed), LO-83 (a crafted pickle stops with its check and no longer holds the replica's slot after ClamAV
   answered, Q-MAL-162, Q-MAL-163, ADR-622, H-3666 narrowed to H-3733), then LO-84 (a Bastion follows a bound host moved to another
   repository at the main installation's next start, and serves nothing it kept for the old repository to a read of the new one, which
   until then it did for up to ten minutes; Q-BAS-579, Q-BAS-580, H-1248 closed, H-3735 the rolling update's minute) and LO-110 (a
   Terraform remote serves every module version from its own store and never sends a client elsewhere: a GitHub location, an HTTPS
   archive and Git over HTTPS at a ref are fetched and stored, Git by a client of Quader's own, measured against github.com, gitlab.com
   and bitbucket.org; Q-TF-100 to Q-TF-103, ADR-623, H-2963 closed, H-3734), LO-121 (an Ansible role answer a remote serves names no GitHub
   repository and no version `source`, so ansible-galaxy has no address of its own to fetch a version Quader does not list; Q-ANS-165),
   LO-122 (the go command checks modules against the checksum database only through Quader: the setup names the database with the
   repository's address, and a `supported` question a repository cannot relay answers `403 go_sumdb_not_relayed` instead of the 404 on
   which the go command went to sum.golang.org itself; Q-GO-43, Q-GO-44), LO-120 (an OCI image with a layer of a foreign media type
   is refused where its manifest enters, at a push, a remote's fill and a mirror's plan, and is no longer served, copied or restored
   when it was stored before; an index serves its other platforms; every layer with `urls` must be uploaded; Q-OCI-344 to Q-OCI-347,
   H-600 and H-3340 closed, H-3740 what the serve-side check cannot see) and LO-111 (a chart copied or promoted out of a Helm
   remote fetches its missing `.prov` through the remote as the caller's read before the copy's transaction, by the owner's answer; an
   upstream `404` copies the chart unsigned, any other failure refuses the version with `helm_provenance_unavailable`, so an unsigned
   chart of an offline remote is not copied until the upstream answers; Q-HELM-41, Q-STOR-808, ADR-628, H-3546 closed, H-3742, a
   copy job's fetch charged to nobody, closed since by GAP-6), LO-3 (a Hugging Face model restored from the trash keeps the
   branches and tags that named an empty commit: `delete_repo` trashes the commits that hold no file with the files of their
   history, Q-HF-126; a commit's body is read as it arrives and each file spooled once, 200 one-byte files stage 200 bytes
   instead of 17,263, Q-HF-127, ADR-629; H-3618 and H-3619 closed, H-3744 and H-3745 found),
   LO-112 (a Terraform remote fetches and stores the module sources LO-110 still refused, by the
   owner's answers: SSH with a key and pinned host keys per remote, the forges' SSH addresses over HTTPS, `s3::` signed in house,
   `gcs::` with a service account's token minted in house, `hg::` through hgweb's archive endpoint, plain `http://` marked on the
   version, a credential in the address used for that fetch alone, `.tar.xz` and `.tar.bz2` stored as tar.gz; R-TF-017, Q-TF-104 to
   Q-TF-110, ADR-626, H-3738 a source key reads whatever the upstream names on its hosts, H-3739 an http source without `checksum=`),
   LO-6 (the file links' list and details are sent compressed: they answer a `FileLink` without `url` and `address`, create and reveal a
   `RevealedFileLink`; the reveal of an ended link answers 404; Q-API-576, Q-API-577) and LO-126 (a model removed on the screen goes to
   the trash can whole: the removal that takes a model's last file trashes its commits that hold no file, as `delete_repo` does; the
   same hook closes a backup's replay of the deletion; Q-HF-128, H-3744 and H-3745 closed), LO-47 (a version copied, promoted or moved
   between two local repositories reads as copied: the arrival is stored on the version row, `package_versions.arrived_by`, migration
   00283, filled as the derived read named it; Q-STOR-797 moved to its option (b), Q-STOR-810 the arrival per writer, H-3680 closed),
   LO-5 (a virtual repository's signature gate preview and release decide per path as the caller's pull does: the preview had named,
   counted and judged files outside a path-pattern grant, a release through a virtual repository answered 404 to everyone; Q-SIG-502,
   Q-SIG-503, the consequence on the security page), LO-8 (a batch of cluster signals too large for one message is sent as several
   instead of one coarse message: a burst of more than 14 takeovers had stopped every background download of the receiving process,
   and `mirror_yield`, `metadata_changed` and the verdict areas lost their payloads the same way; Q-ARCH-1299) and LO-129 (a local or
   remote repository's gate preview counts and names only what the caller may read, as LO-5 made the virtual one: a caller with
   `repositories:read-config` and no read had seen every item; Q-SIG-504), LO-64 (this file forgets the points the sweep found closed),
   LO-130 (the lists of signature releases name a release only by a file the caller reads and leave out the rest; a virtual repository's
   releases, which no caller had seen in the installation's list, are listed; Q-SIG-505, H-3748 closed) with LO-131 (the gate preview
   says under its state line that it counts only what the reader may read, always, since a partial count cannot be told from a whole
   one without disclosing hidden items; Q-SIG-506), LO-81 (turning the offline switch on, or read-only maintenance without cache
   filling, cuts the upstream fetches already running: nothing that arrives after the replica's epoch ends is stored, the waiting
   client gets `not_cached_offline`; a replica follows within its poll, 1 s for the switch; Q-REPO-606, Q-OPS-495, H-3573 closed) and
   LO-41 (a replica a restore displaced logs once and stops shipping the journal instead of failing a job every 5 s; Q-BAK-139),
   then LO-89 (a Go remote sends a module zip as it arrives and holds its last 64 KiB until the zip's check passed; a record counts only
   for the checksum database and policy it was taken under, so a database set later or `require` looks stored versions up again; a
   stored file the database contradicts is refused and writes `proxy.integrity_mismatch`; Q-GO-45, Q-GO-46, ADR-636, H-3384 and H-3446
   closed, H-3761 what a reader who may not fill still reads), LO-86 (a page loaded in one tab no longer signs out a sign-in just
   completed in another: only `whoami?forgetEnded=true`, sent after "Continue without signing in" or the ended-session dialog, clears
   an ended session's cookie; Q-AUTH-410 and Q-UI-713 revised, H-1004 closed), LO-87 (nothing to build: the export was already oldest
   first, `3f201d5e8` fixed the test that compared times as text), LO-44 (a copy out of a PyPI remote whose page is past its period and
   whose upstream does not answer in 30 s is refused with `pypi_page_stale`; a current page is read without asking the upstream, which
   every copy had done; Q-PYPI-64, H-3683 closed, H-3770), LO-43 (a NuGet registration and search link a licence file Quader does not
   serve at the version's page in Quader, never NuGet's deprecation notice; `LinkBuilder.Page`; Q-NUGET-199, ADR-642, H-3704 closed)
   and LO-88 (a version restored from the trash or copied into a local Ansible repository is in the documents when the request answers:
   the request reindexes up to four versions of 32 MiB in 5 s after its commit, the rest stays queued; a version without documentation
   records an empty set and is not read again; Q-ANS-166, Q-ANS-167, H-3505 and H-3547 narrowed to past the bound), LO-48 (a file
   shows a cleanup rule's scheduled deletion only where the run deletes it, and a run lists at most
   `cleanup.max_kept_items_per_run` kept versions; Q-STOR-815, Q-STOR-816), LO-135 (a file restored from the trash keeps its malware
   verdict, a rescan reaches a file in the trash, and a Bastion stops serving a file found infected there; Q-MAL-164, Q-MAL-165,
   Q-BAS-581), LO-133 (a restored Terraform provider version names the signing key in use when the restore answers, and a backup's
   replay brings it back instead of failing; Q-TF-59 revised, Q-TF-111, H-3800) and LO-134 (a version restored from the trash is
   signed and attested at once, a copied file right after the copy, a file overwritten in place gets the attestation of its new
   bytes; Q-SIG-507, Q-SIG-508), LO-92 (a virtual npm repository refuses an external dependency key that names no generic remote of
   its project, Q-NPM-112 revised, Q-NPM-121, Q-NPM-122) with LO-46 (malicious findings first by exploit probability, a reindex refuses a
   body; Q-VULN-375, Q-API-580, H-3686 closed), LO-85 (a Terraform remote's provider zips attested) with LO-53 (a provider's documentation
   left incomplete is completed by the task `describe` and says when it will stay incomplete; Q-TF-116 to Q-TF-118), LO-132 (a NuGet
   version copied from a remote has its `.nuspec` when the copy answers; Q-NUGET-193 revised), LO-140 (every link to a page of the web
   interface is the page's address, and a further endpoint names the address its links use or none; Q-EP-111 to Q-EP-113, H-3785
   closed), LO-90 (Maven deploys take matrix parameters as properties, `/files/` takes Maven's checksum files and `maven-metadata.xml`;
   ADR-665, Q-MVN-51, Q-MVN-52, H-3428, H-3429 and H-3820 closed) with LO-91 (a Maven virtual's group document marked partial, a rule by
   package names serves the group's document, `maven-sweep`'s metric and default entry; Q-MVN-53, H-3464, H-3470 closed), LO-49 (a
   chart's page reads its README and values from the stored row; ADR-670, Q-OCI-348, Q-OCI-349, Q-HELM-42, H-3677 and H-2115 closed)
   and LO-50 (a Bastion answers a kept Hugging Face file's HEAD with the Xet signals and the linked identity and size, and counts an
   abandoned handover; Q-HF-132, Q-BAS-583) with LO-51 (a Bastion shows a Terraform provider's documentation and a module's examples,
   each version's documentation a catalogue unit of its own, interface version 29; Q-BAS-584 to Q-BAS-586). Chain 44: LO-141 (an endpoint's keys in the
   configuration's schema, its `uiBaseUrl` in the management API and on its page, the manual; ADR-674, Q-EP-114) with LO-7 (the
   management API's handler timeout defaults to 25 s and is held to the shutdown timeout on every start; Q-API-581), LO-9 (a search
   for a word the database splits in two finds that word, not its parts as separate prefixes; migration 00287, Q-NPM-124) and LO-54
   (a provider documentation's search suggestion offers the newest versions; Q-API-569). Chain 45: LO-143 (the nightly's point-in-time
   drill expects what Q-STOR-792 withholds and deletes the restore's marker, Q-BAK-133) and LO-55 with LO-17 (a Bastion proven to
   apply a virtual's raw file rules and its malware switch, a module's submodule and example reaching its web interface; a Terraform
   input's type and default wrap line by line under their own text, their columns as wide as their longest line). Chain 46: LO-4 (a
   package that only ended runtime releases can run is graded at its runtime's end of life: a Terraform constraint, a range below the
   oldest line of node-semver, PEP 440 and Ansible's readers, and a line the data marks ended without a date, io.js among them;
   migration 00288, Q-VULN-378, Q-VULN-379, H-3848 and H-3849 closed), LO-93 (the Terraform provider sets a remote's custom headers,
   the sensitive values a write-only map; Q-TFP-44, ADR-678) and LO-94 with LO-95 (tests: a copy out of an OCI remote, NuGet's own
   advisories on a remote, a Debian remote's keys removed by `PATCH null`, Terraform and OpenTofu installing through a virtual).
   Chain 47: LO-12 (the nightly sends a ping and a small file through the Gateway the chart creates itself), LO-100 (a Renovate
   update of Maven or Gradle for the test clients writes the new checksum itself) and LO-99 (the nightly's lane minutes and the
   tests' speed-ups measured on the runners, test-cost.md §51; the gate renders without a purge before them).
   Chain 48: LO-96 with LO-144 (a request waits for Valkey no longer than `valkey.command_timeout`, also while a connection to it
   is made again: every call ends at the timeout whatever the client library does, Q-HA-569, ADR-679; each replica reports up to
   which epoch it applied every change area's changes; the kills of a restore wait at gates the test holds, the vulnerability tests
   wait until every replica applied the changed settings, the end-to-end helpers send a first publish again that the shadowing check
   could not decide).
   Chain 49: LO-10 (a remote of every format can pass artifacts through without storing them; the settings of a remote without a
   copy hold the choices that need one read-only with the reason, and its box says what the format's clients lose), LO-142 (signing
   keys, platforms, layers, downloads and builds are named by what a person recognises, their hashes behind the checksums button and
   copyable whole; an endpoint's surface no longer cut off on a phone) and LO-16 (a Hugging Face model file of any size can be
   uploaded from the screen; a refused file's reason stays in view in the upload dialogs).
   Chain 50: LO-14 with LO-59 (no file of 1.37 million that are no model begins like a pickle; real weights walk at most 0.012 % of the
   opcode bound), LO-97 (the stacks keep the advisory and KEV sources on; a Bastion that read a late commit behind its synthetic feed
   cursor resets when that commit is lost, Q-BAS-587), LO-60 (the findings page's extra read for a remote's reader costs 5 ms and stays)
   with LO-58 (a cleanup run reads the formats' protected versions once per page, ADR-681: a rule over every package 16.9 → 1.2 s in
   npm, 14.8 → 1.5 s in Debian), LO-102 (what lengthened the lint, the image scan and the layout legs, test-cost.md §52; one Go build
   cache of the day for the lint and GoSec, Q-ARCH-1303) and LO-104 (one reindex panel for npm and NuGet; a class guide shows the XML
   address as written).
   Chain 51: a client no longer waits half a minute for a file it takes over from a remote's background download (a leader that left
   while it took the flight lock leaves no lock, Q-REPO-618; every remote and the Bastion's leases had the race), LO-127 (a Terraform
   remote offers the well-known module sources as one-click further hosts, Q-TF-119) with LO-128 (a module fetched over plain `http://`
   is marked on its page, per repository's copy, Q-UI-2184) and LO-52 (a Debian remote whose upstream keeps failing waits for the
   parse's retry; one parse of an index of 63,000 packages costs 2.7 to 3.2 s of CPU, so replicas do not share it).
   Chain 52: LO-98 (the format kit's check 35 holds every document of an endpoint with rules, a virtual's merged documents and a NuGet
   remote's registration page to the versions it may name; H-295 narrowed to a route added later without a fixture entry; Q-ARCH-1304 to
   Q-ARCH-1307), LO-62 (the approval page of a command-line login names a start over the other address family, H-2760 closed; deleting
   from a mirror and a cleanup rule on one say that the next pass fetches it again; a long commit name keeps its time; the rules' When
   holds its stamp; a run's kept versions are rendered) and LO-56 with LO-11 (a render waits for a running animation before its quiet;
   the vulnerability measurement seeds the folds; a package that a replay or a reinstate brings back is found by the search again: one
   write path folds every package row and an architecture rule keeps it the only one, Q-HA-571; A7 closed: no handler was cut in 80
   integration shard logs of 20 runs on main, and 15 s would cost about 240 s of the area's tests).
   Chain 53: LO-124 with LO-125 (a dependency address a package's author wrote is recorded as fetched past Quader for npm and PyPI,
   H-3892 and H-3893; the gaps the owner chose to keep say so on their own pages, with his answers), LO-123 (a local repository's guide
   names the project's virtual repository for everything its client still reads elsewhere, Q-UI-2194, ADR-682), LO-13 with LO-61 (a
   Bastion keeps a model file from its first download through a remote, Q-BAS-588; a download that breaks off after its first bytes is
   in the request log and its metrics; pnpm 11.29.1 and 12.29.0 unpublish through a virtual repository), the measurement AG-1 (granite
   on hugot's pure Go backend for the manual's search, Q-AGENT-14) and AG-2 (the spec [agent.md](../spec/agent.md) and the security
   page [agent.md](../security/agent.md)), and the render harness's wait for a fade a resize starts frames late (chain 52's red fixture
   job).
   Chain 54: LO-15 (at 390 px no data table scrolls sideways, measured over 1,227 pairs; a detail card or a command panel keeps 16 px
   from both edges of a phone's window, one correction of the CDK's private placement for all overlays, Q-UI-2192; a stacked list
   without sort buttons shows no empty head row, Q-UI-2193), LO-18 (closed gaps lose their headings: 30 removed, H-10, H-1176 and
   H-3067 narrowed to what remains; the Terraform page 1,500 → 1,361 words) and LO-146 (the virtual class's guide of APT, OCI and
   Ollama says how the client's own defaults come through Quader, Q-UI-2199; Docker's `registry-mirrors` on a host bound to a virtual
   repository and containerd's and Podman's path mirrors shown by their requests, the binaries not run: H-3923; the OCI guide's endpoint
   section only with exposure rules).
   Chain 55: GONE-1 (a version its upstream no longer offers carries "No longer upstream" on its row and page, learned only from
   requests Quader makes anyway, cleared when it is listed again, R-REPO-079).
   Chain 56: LO-63 (a remote's package and version screens renew the stale upstream pages their marks and states come from, every
   format; the cookie-carrying read fills nothing the remote does not store, Q-REPO-626).
   Chain 57: LO-145 with LO-57 (the nightly's red legs: first publishes into one repository share their pre-commit checks and raise the
   claims version last, a coalesced enqueue shares the waiting job's row and a waiting job stays claimable, no advisory lock hashes a
   name into its key (`lock_names`, Q-ARCH-1314), a delete that changes a virtual repository takes the locks of its save, the drain
   legs held to the larger of the warm-up's and the post-drain window's p99 (Q-HA-572); the local stack: a failover test puts the
   Valkey roles back and `locked.sh` recreates an instance left swapped, the postgres area clones the template).
   Chain 58: AG-7 (the agent's server half: the model endpoint's setting, the turn that streams its answer, one turn of a user at a
   time on every replica, the docs search verified against a CA bundle of its own) and AG-8 (the tool registry: every view, form and
   read of the UI and the API, never a secret field; every secret of the API document marked).
   Chain 59: AG-3, AG-4 and AG-5 (each release ships a search over its manual: the binary `docs-search` with its index built once per
   release, its own chart that Quader's chart starts on request, Quader verifying it with the CA of its own certificate, and a public
   MCP endpoint with limits per client address) with AG-INT's proof on a cluster (a first install with the docs search no longer
   waits for its migration; the UI profile's Bastion starts beside a backend with the docs search declared), and a failed install of
   the browsers' system libraries in CI runs once more (an Ubuntu mirror in its sync failed chain 58's fixture job).
   Chain 60: LO-105 (the plan, the spec and the manual say what is built: FULL.md, the API document's `yanked`, R-EP-018's ETag, the
   manual's repository pages below their budget, and every closed gap's citation in comments and test names renamed to the decision
   that closed it), and a coalesced enqueue's test compares its run with the moment its commit began (it had failed chain 58's shard c
   by 0.27 ms).
   Chain 61: LO-148 (the signature gate's untested paths: a virtual repository's preview asks its own gate, Q-SIG-509; a policy that
   names only virtual repositories refuses package and path patterns; the copy dialog offers no copy after a dry run that refused all of
   it), LO-149 (every integration test of a cluster limiter runs against Valkey, and one that only proved the fallback fails) and LO-152
   (the docs search drops a refilled bucket on a timer every minute, so an address is held at most its refill plus a minute, 100 s with
   the defaults, Q-AGENT-63); the render seed queues a repository's cleanup runs in its own order (a long-lived instance had shown
   them swapped).
   Chain 62: AG-10 (who may use the assistant and what each used: the switch for every signed-in user, allow and deny lists of users
   and groups, visitors with their own limits, the usage per user and period with prompt and completion tokens apart), AG-9 (the chat
   panel beside the page that streams its answer and fills the form of a new repository or project for the user to save; the side bar
   opens only the current page's group, Q-UI-2228) and AG-11 (the view the assistant answers in, the panel for visitors, the model
   service named), LO-150 (V-4: the evaluation a publish adds waits for the database once instead of twice, Q-VULN-384), LO-151 (the
   harness's migrated template always carries the runtime role's grants: on CI's fresh server it was built before `quader_app`
   existed, which had turned shard c red since chain 58) and LO-103a (Maven and Gradle retry a `503 malware_check_pending` by
   themselves, measured against a stack: 190 s and 78 s at the 25 s wait).
   Chain 63: LO-147 (every subtest's helpers report against the subtest: about 6,900 calls rewritten and a check in
   `internal/archtest`; it found real lifetime faults in the areas `login` and `coordination`); a visitor's address refusal may name up
   to an hour and a quarter, the cluster limiter's sliding window (the agent test had allowed an hour and failed in the first quarter
   hour of every UTC hour); the e2e legs build with Buildx's docker driver, so no BuildKit image comes from Docker Hub before the
   login (Docker Hub had locked a runner's address out of chain 62's e2e (ci) and e2e (vuln)); the project journey opens the folded
   Access group (Q-UI-2228) before it looks for the project's access entries.
   Chain 64: LO-153 (the web tests without Angular's warnings, and a warning that marks a fault fails its test: the test fakes declare
   their injectability, two lists keep rows apart that share a name or a path, jsdom gets a canvas and a layout box, so an axe rule
   that had never run now checks every control's name against its words and five controls were fixed; the German specs load the whole
   translation file; `make web-test` prints 830 lines where it printed 265,160).
   Chain 65: AG-12 (every form of the registry takes a fill, and the agent harness is built whole: one helper over a form's signals
   with the secrets taken from the API document's marks, a hand-written hook where the map cannot serve, an opener for each dialog;
   220 forms, the list of forms without a fill is empty; the panel closes after a fill where it covers the page, Q-AGENT-65, and
   loads as a chunk of its own).
   Chain 66: LO-154 (recording a token's last use skips a row another replica holds instead of waiting out the lock timeout,
   Q-ARCH-1329; a transaction or a lease connection that a replica gives up on is closed at once rather than left to the driver's
   cancel request, so its rows and its lease are free at once, Q-HA-582: another session takes a lost lease 0.2 s after its cut,
   where it could wait for the driver's cleanup deadline of 15 s), and LO-103's measurements on a quiet host: `helmvirtual` 2.5 s
   warm and 6.4 s on a fresh stack that first builds its template, the read of who depends on a package 65 ms and the list it filters
   171 ms, a held download 628 to 632 KiB of heap and stacks on macOS and 627 to 643 KiB in five CI runs against the guard's 640 KiB
   and the test's 704.
   **In work since the evening of 2026-12-15** (the owner: "Bitte setze zunächst die noch offenen Builder um und beginne danach mit
   der nightly Aufgabe", [decisions.md](decisions.md#2026-12-15-evening--the-open-builders-then-the-nightly-the-agent-harness-from-0300)):
   four builders again since about 02:20 on 2026-12-16 (the owner: "Okay, unsere Tokens wurden zurückgesetzt. Die Arbeit kann somit
   beginnen.", [decisions.md](decisions.md#2026-12-16-night--the-tokens-are-reset-four-builders-again)): ended on the morning of
   2026-12-17 with the nightly dispatched by hand after chain 66 (49940575233, green, below) and the morning report
   ([decisions.md](decisions.md#2026-12-16-late-evening--the-decided-queue-to-its-end-then-stop-and-a-morning-report)).
   **In work since 2026-12-17, about 10:30:** the connection tests in stages of the owner's rule of that morning
   ([connection-test-plan.md](plans/connection-test-plan.md), R-UI-288): CT-1 landed first, CT-2 and CT-3 on it the same day.
   Beside them UI-1 (no word beside a switch, Q-UI-2267; a visibility icon's tooltip says its level's meaning, Q-UI-2268), landed,
   and UI-2 (Upstream registries as cards where the table would stack, the owner's pick of option A on the design canvas; one hover unit for a
   stacked row), landed. UI-3, landed the same afternoon: every list that stacks shows its rows as cards side by side, in the shared data table
   (the owner's option (a) the same day, after screenshots of Repositories, Projects and the project Upstream). UI-4, landed in the evening: the
   repository list stays a table down to about 945 px with the side bar, the size's meter under the size, and stacks as compact cards
   with **Set up client** as an icon on the key's line (the owner's drafts C and B1 on the design canvas; the list of every project
   keeps its cards below about 1,134 px, his "Option A"). UI-5, landed the same evening, brings the icon and the compact card to the guides, the search, a Bastion's list and the projects
   list; UI-6, landed at night, fixes what their renders showed beside them (the page header's button at 600 px, `docs-home`'s toggle, a fact
   without a value; `docs-home`'s search placeholder is cut at 600 px, accepted by the development agent), UI-7 a list of identifiers that wrapped
   inside an item, FIX-1 a version page built without its repository's class (a yanked Cargo version showed no yank on its own page), UI-8 a token card's check box, count and re-encrypt button, landed in chain 6 on 2026-12-18. The owner at 13:40:
   "Die UI Fixes haben Vorrang. Versuche bitte sie zu bevorzugen": a UI fix takes the next free slot and lands before a format's
   package; CONDA-4's verification waits for a slot. Four format planners since about 12:40, one each for RPM, Alpine, Conda and Cargo (the owner: "Ja, RPM, Alpine,
   Conda, Cargo passt mir. Schreib den Plan dafür."; Opkg left the list because OpenWrt 25.12 moved to apk): all four planned the
   same day ([rpm-plan.md](plans/rpm-plan.md), [apk-plan.md](plans/apk-plan.md), [conda-plan.md](plans/conda-plan.md),
   [cargo-plan.md](plans/cargo-plan.md)), about 110 builder-days; RPM-1 and RPM-2 (the shared signing keys and index builds) come
   first, APK-3 waits for them, RPM-7 for CT-2. Builders at about 13:00: RPM-1, RPM-3, APK-1 (with OpenWrt's ECDSA key and package)
   and CONDA-4; landed in the afternoon RPM-1 to RPM-4, APK-1 to APK-3, CONDA-1 to CONDA-6, CARGO-1 and CARGO-2. In the evening RPM-5, RPM-6, RPM-10, APK-4,
   APK-5, CONDA-7, CONDA-8, CONDA-10 and CARGO-3 to CARGO-6 (H-4109 and H-4116 closed by the owner's word); at night RPM-7, RPM-8, APK-9,
   CONDA-9, CARGO-7 and CARGO-8. To check, from
   RPM-4's builder and not verified: Debian's hook may read `deb_binaries` after the cascade of a permanent delete has removed them. For the owner after the release that brings RPM-1: each Debian local and virtual repository of his installation signs
   nothing until a manager creates and promotes a next key (H-4010, no gap of the product since GAP-81). The owner decided Q-APK-16 the same day: "Ja, OpenWrt nehmen wir mit rein" (in the format `apk`). The owner decided Q-CONDA-13 the
   same day: Anaconda's `main`, `r` and `msys2` are presets with a note and a link to Anaconda's terms, switched on only after a
   confirmation the API requires and the audit log records ("Anaconda-Dialog genau so wie du es beschrieben hast ! Perfekt"; CONDA-8). Open for the owner, from CT-3: a staged **Test connection** on a saved CI issuer's Keys tab, since an
   issuer declared in the chart's values cannot be tested today; not built without his word. AG-6 runs the manual's search for agents at `quader-docs.guided-traffic.com/mcp` since 2026-12-16; its privacy
   notice says an address is forgotten at the latest two minutes after its last request since v0.325.1 (the owner's flux repository
   5bb3ba3).
   Planned from the builders' reports, decided by the development agent on 2026-12-15:
   LO-127 (the well-known hosts of module sources offered as one-click further hosts) and LO-128 (a version fetched over plain
   `http://` carries a visible mark in its details, not only the reserved property), both from LO-112's report; LO-132 to LO-135
   (a copy or restore that leaves work to a queued job a client meets at once, in NuGet, Terraform, npm's signing and every format's
   malware verdict), from LO-88's report by a planner, and LO-140 (links to the web interface's pages), from LO-43's report.
9. **The open gaps, one dedicated effort after the new registries** (the owner, 2026-12-17: "Alle anderen Lücken machen wir ein
   andermal. Da müssen wir einmal dediziert herangehen. Schreibe das auf als nächstes Thema nach unseren aktuellen neuen Registries.",
   [decisions.md](decisions.md#2026-12-17--two-gaps-of-the-cargo-remote-now-every-other-gap-later-as-one-effort-after-the-new-registries)):
   the next topic once the RPM, Alpine, Conda and Cargo plans of item 8 are built. On 2026-12-17 the spec and security pages held
   1177 open `H-…` headings: 958 live, 160 dormant, 59 without a mark; 620 on the security pages, 557 on the spec pages; 75 of them
   numbered H-4000 and above. Until then a builder still closes the gaps its own package names, and a new gap is written on its page
   as before; only the sweep over all of them waits. **Planned on 2026-12-21** on the owner's word: 1,410 open headings on
   `05ce724f4`, [plans/gaps-plan.md](plans/gaps-plan.md) (§1, item 6).
10. **The formats of 2026-12-18: NuGet v2, Composer, RubyGems, sbt** ([decisions.md](decisions.md#2026-12-18--the-next-formats-nuget-v2-composer-rubygems-sbt)):
   planned the same evening by one planner each, about 85 builder-days in all, no question for the owner:
   [nuget2-plan.md](plans/nuget2-plan.md) (NV2-1 to NV2-8, 23.5 days; v2 a second protocol of `nuget`),
   [composer-plan.md](plans/composer-plan.md) (COMPOSER-1 to COMPOSER-10, 24 days), [rubygems-plan.md](plans/rubygems-plan.md) (GEMS-1
   to GEMS-11, 28 days) and [sbt-plan.md](plans/sbt-plan.md) (SBT-1 to SBT-5, 9 days). Landed with chain 20 (v0.348.0): GEMS-1, GEMS-2,
   COMPOSER-1, NV2-1; with chain 21 (v0.349.0): GEMS-3, NV2-3, NV2-4, SBT-2, SBT-3; with chain 22 (v0.350.0): NV2-2, COMPOSER-2;
   with chain 23 (v0.351.0): GEMS-4, NV2-5, NV2-6; with chain 24 (v0.352.0): NV2-7; with chains 25 and 26 (v0.353.0): SBT-1,
   COMPOSER-3, SBT-4, GEMS-5; with chain 28: COMPOSER-4 (the remote; it pulled the lookup, the version probe, the name guide and the
   probe forward from COMPOSER-5, whose search stays); with chain 29: COMPOSER-READ (a pasted command or page; the Drupal preset,
   whose every lookup answered `502`); with chain 32: COMPOSER-5 (search, presets, the connection test's stages, the
   shadowing check, the mirror's names, versions as `1.2.0`); with chain 33: COMPOSER-6 (the advisories); with chain 34: GEMS-6 to GEMS-9,
   COMPOSER-7, COMPOSER-8; with chain 35: NV2-8 (NuGet v2 is whole), COMPOSER-9; with chain 36: GEMS-10, SBT-5 (sbt is whole),
   COMPOSER-10 (Composer is whole); with chain 37: GEMS-11 (RubyGems is whole, and item 10 with it); with chain 38 the
   follow-up NV2-FOLLOW (below, NV2-5's line).
   Shared files to schedule: the coverage counts, the R-REPO-062 preset table, `e2e-legs.sh` and the
   nightly lanes (four formats add about 8 minutes each to lanes 2 and 3 at about 199 minutes), `ContractVersion` (SBT-3 raises it; GEMS-2's
   interface is optional and left it at 27), the migration numbers.

### The bundles, in the order of their start

Small packages are built together ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)); a bundle that is one package alone
carries that package's name. What each package builds stands in its row of
[the plan](plans/security-fixes-plan.md#follow-ups-the-builders-reported). Both are in work, and nothing new is started.

- **One after another** are built the bundles that write one of the generated files again: the record of the format contract
  ("contract"), the API file or the interface of the Bastion. Those in work go first. The bundles without such a mark run beside
  them.
- **Migrations:** the next one is 00447. The bundles that bring one are marked in the table. One chain may carry two of them
  where they change different tables and functions.

| | Bundle | Packages, in the order they are built | Waits for | Brings |
|---|---|---|---|---|
| 1 | SRF-NEVERSTOREDDOC-1 | SRF-NEVERSTOREDDOC-1 | in work | |
| 2 | SRF-REFUSALAUDIT-1 | SRF-REFUSALAUDIT-1 | in work | |

## 2 · Open work

- **The manual's page on Hugging Face lost three statements** to its limit of 1,500 words (SRF-HF-1, 2026-12-23): that a rule is
  "as `huggingface_hub` allows", that the files of a commit without a card are still served, and that a file read by Xet
  downloads through a Bastion too. The next pass over the manual checks whether a reader misses one.
- **`ddtrace`'s page on pypi.org is at 47 % of the bound of a PyPI page** (31.3 MB of 64 MiB, 47,691 of 100,000 files, measured
  on 2026-12-23 by SRF-LISTS-1's builder), and it grows with every release. Both bounds are raised before it gets there
  ([Q-ARCH-1583](../spec/architecture.md#q-arch-1583--a-pypi-page-is-read-up-to-100000-files-a-terraform-list-up-to-20000-versions)).
- **What item 10's builders left** (2026-12-18; each point goes into the brief of the package named):
  - GEMS-1: a bare token on a RubyGems read path through a Bastion is refused by main and cached as invalid under `Bare <token>` for
    the answer's period, so the same token sent bare is refused on Cargo's paths at that Bastion too. Only the token's holder can cause
    it (gem and Bundler send Basic on reads), and Cargo has the same on an unmatched path; the builder recommends leaving it.
  - COMPOSER-1: a kept `time`
    is stored as written, R-COMPOSER-005 says RFC 3339 (COMPOSER-2 rewrites it to RFC 3339 UTC when it stores the entry).
    `.github/scripts/e2e-legs.sh` has no `composer` or `rubygems` set yet, so a change under their format folders starts the npm
    reference leg as shared code; the package that adds a format's e2e set adds it to `FORMATS`.
  - NV2-1: `EntryOf` writes Owners and Chocolatey's five URLs empty until `rows.Metadata` holds them (NV2-3); NV2-2 connected them (chain 22).
    No real client has read the documents yet: NV2-2's client case on the stub is the first real read. Q-ARCH-278 in
    `docs/spec/architecture.md` still speaks of six fuzz targets, stale before NV2-1; with NV2-4's `FuzzReadFeed` there are ten.
  - GEMS-3: `OriginalPlatform` is stored by GEMS-4 (in its brief). `data.tar.gz` is not unpacked at a push and stays so (R-GEMS-025's
    scans); a specification without `rubygems_version` or `date` is written with nil and `1980-01-02`, as `gem build` never omits them.
  - NV2-3: the kind examples of `formats.SetupTemplate.Kind` name only the .NET kinds (NV2-7 widens them with its forms). A remote's
    versions stored before NV2-3 keep no owners and no URLs, because the reindex re-parses local repositories only (Q-NUGET-182); left.
  - NV2-4: a virtual over a v2 member, H-4206 and the v3 paths that see a v2 remote as empty are in NV2-5's brief; the connection
    test's hint (`web/src/app/shared/ui/connection-test-words.ts:81`, both xlf files) still names only a v3 index (NV2-6, with a render).
    No request went to the live galleries: the literal `()` in the path, the quotes of a skiptoken link and the discovery without
    `Accept` are first met by NV2-8's e2e. A first page longer than the
    probe's 4 MiB answers 503, closed (SRF-V2SHADOWPAGE-1).
  - SBT-2: sbt's troubleshooting rows render first with SBT-4's client. The 503 after five rounds of a stamp chosen again stays. The
    older `mavenlocal` rows of `docs/developer/maven.md` say shard b where `make integration-shards` puts it on a; corrected the next
    time the page is edited. A subject without a principal ID would open a build per file (read in the code; a CI token's mapping
    owner has one).
  - NV2-2 (chain 22): `LastEdited` is always null, no column holds the last unlist or relist; a small follow-up when a
    client is seen reading it.
  - COMPOSER-2 (chain 22): COMPOSER-3 is next (a deleted archive leaves its `composer_versions` row live). COMPOSER-4 moves the
    rows to purged, COMPOSER-9's upload dialog takes the version field, COMPOSER-10 takes `composer` off the lists of formats without a
    leg.
  - NV2-5 (chain 23): `DescribeCached` (the job `nuget-remote-describe`), the curation catalogue, `view_refresh` and the `.nuspec`
    route still saw a v2 remote as holding nothing (NV2-FOLLOW, chain 38; the catalogue already worked). H-4205: the
    galleries' search page size is measured in NV2-8's run; above 8 upstream pages a client paging by `$skip` misses entries.
  - NV2-6 (chain 23): R-REPO-066's acceptance text in `repositories-and-proxy.md` says "16 today", stale before NV2-6. The guide
    `what-remote.md` shows only a v3 example (NV2-7). Gallery hosts match exactly; the builder recommends leaving it.
  - GEMS-4 (chain 23): the class is local only: GEMS-6 and GEMS-9 edit `format.go` and `routes.go`; `view.go` exists for GEMS-8.
    Its integration cases (`test/integration/rubygemslocal/local_test.go`) were left out of its commit because the owner's global
    `~/.gitignore` ignores `local_*`; the gate's lint found the helpers unused, the lander added the file (6.5 s, green), and the
    builder brief now has builders check `git status --ignored`.
  - GEMS-5 (chain 26): `CopyCode` gained `rubygems_name_taken` and `rubygems_version_exists`. The stale status words of
    `docs/spec/README.md` are corrected by SPEC-STATUS (chain 32), which left: requirement lines marked "in part" whose text
    lists every part as built (R-RPM-002, -008, -014, -016, -028, R-APK-001, -003, -004, -007, -008, R-CARGO-001, -012, -015,
    R-NUGET-045) and conda lines that likely contradict the code (R-CONDA-002, -004, -006), each to check against its package
    (SPEC-STATUS-2, queued); `architecture.md`'s listing of the contract still says `ContractVersion = 26`.
  - GITLAB-TLS (chain 26): `x509sslcertoverrideplatform` is a GODEBUG setting Go drops in a later release (the builder names Go 1.31);
    a build on macOS that inherits `SSL_CERT_FILE` then needs another answer (the release image runs on Linux and is not affected).
  - COMPOSER-3 (chain 25): an abandoned Composer package shows the banner's word "collection" and is not offered the deprecation
    action, because `package-version.ts` names the formats it offers it to (COMPOSER-9 adds both). The copy codes
    `composer_version_exists` and `composer_too_many_versions` joined `CopyCode` in the API.
  - SBT-1 (chain 25): a legacy-named file in a generic repository with the Maven module layout belongs to no module (as before; left).
    sbt resolving a plugin through Quader is SBT-5's case.
  - SBT-4 (chain 25): `what-local.md` and `what-remote.md` say "Maven and Gradle read …", still true; left. No sbt has run against
    Quader yet (SBT-5).
  - NV2-7 (chain 24): the Bastion's static client list (`web/src/bastion/data/formats.ts`) names three NuGet clients, without
    PowerShell and Chocolatey, until a Bastion is known to serve the v2 feed (NV2-8 checks it). PowerShell's guide keeps the section
    title "Restore and install packages" (its ID stays). NV2-8 (chain 35) ran every snippet against PSResourceGet,
    PowerShellGet and Chocolatey; UI-FOLLOW (chain 35) added the two clients to the Bastion's list, and since BASTION-CATALOGUE (chain
    36) the Bastion reads every format's clients from the catalogue's document `formats`, without a list of its own.
  - BASTION-CATALOGUE (chain 36): its builder saw the hang on the code before: Set up client of a public PyPI or Cargo repository at a
    Bastion spun "Loading the client setup." for good. A format whose server names no client says so (RubyGems named none before
    GEMS-10). The web tests' fakes `GENERIC_FORMAT` and `OCI_FORMAT` name fewer clients than the server (left).
  - SBT-5 (chain 36): the nightly lane `format-maven` is to be measured again with sbt's case (about 50 to 63 seconds alone). That the
    setup snippets' ids differ between `setup.go` and the API (`sbt.credentials.configure` and `sbt.configure.credentials`) is the
    API's rule for every format (`snippetID`, Q-API-160), not a fault.
  - COMPOSER-10 (chain 36): each packages replica kept its stamp book in memory, so after a switch of replica Composer got `200`
    where `304` would do (H-4218); closed by GAP-52 with chain 58, one table dates the documents for every replica.
  - RPM-REINDEX (chain 37): a virtual apk repository's index panel reads `apk_index_dirs`, which a virtual never has, and says no
    directory has packages yet (INDEX-PANEL). The npm and NuGet panel "Package metadata" keeps its own rule, which matches the API.
  - SPEC-STATUS-2 (chain 37): several conda `H-…` entries still say "Dormant until CONDA-6 lands", landed long ago; each needs its
    live-or-dormant judgement (item 9).
  - NV2-FOLLOW (chain 38): a virtual repository with a v2 member answers `404` for a `.nuspec` it would have to read from that
    member (no client was seen asking for it); a remote's renewal reads every page of the feed, so a feed of n pages costs n requests
    (to be watched against Chocolatey's rate limit, `429`).
  - INDEX-PANEL (chain 38): its builder left three points of the screen, built as INDEX-FOLLOW (chain 39).
  - GEMS-RACE (chain 38): a gem whose info line names no checksum is now recorded `gem.unchecked`, as Q-GEMS-42 and H-4239 said; no
    backfill of gems stored before. Its two points (Composer's same window, the kit's check 28) went to HELD-FOLLOW.
  - HELD-FOLLOW (chain 39): the kit's check 28 now holds 14 formats to the digests their gates announce; apk, Go, Hugging Face and
    NuGet announce none (ANNOUNCE-DIGESTS, chain 40: Alpine, Go and Hugging Face hold their fills by checks of their own; only NuGet v3
    stores what the upstream sends, H-35); two entries of a Composer document at one archive address recorded the version by their
    order (COMPOSER-SAMEADDR, chain 40: measured, a blocked version was served; each version has an address of its own now).
  - EXPLAIN-PATH (chain 39): npm's `-/package/<name>/dist-tags` and Hugging Face's revision paths still explain as no package or as
    the client's path, measured with an all-format kit run; a refusal of the explanation offers a Retry that cannot help
    (STORED-PATH-2, chain 40).
  - COMPOSER-SAMEADDR (chain 40): a remote's archive address now carries the version (`dist/<name>/<version>/<reference>.<type>`), so a
    lock written against the old address gets `404` (pre-alpha); the e2e set `composer` runs it on the push.
  - ANNOUNCE-DIGESTS (chain 40): an Alpine remote set to `require` refused every package before the fetch (fixed: the three policies
    that cannot apply answer `422`, Q-APK-78). A NuGet v3 remote checks a package by its name and version alone (H-35, Q-NUGET-258,
    option (c)): R-NUGET-029's read of the catalog leaf (`packageHash`, two requests a miss) closes it, item 9. Alpine's own signature
    inside the `.apk` is not checked: the builder judged it no gap, the signed index binding the control checksum (told the owner).
    Its points: a kit case of tampered bytes (KIT-TAMPER, chain 41); the CDN lag after a NuGet package is re-signed, measured when
    R-NUGET-029 is built.
  - STORED-PATH-2 (chain 40): `refusedAsAsked()` of the shared error notice takes Retry from every refusal (`400`, `405`, `406`, `413`,
    `414`, `415`, `422`) on every screen; only "Explain a path" was rendered. Its three points were built as EXPLAIN-FOLLOW (chain 41).
  - HFDS-1 (chain 39): a dataset's info probe hands over no file (HFDS-2's brief); a virtual repository still says "the model" and the
    catalogue refuses dataset packages (HFDS-4's brief). The format now builds its routes once (`New`): a match took 26 µs with the
    twins, 1.5 µs now.
  - KIT-TAMPER (chain 41): of the formats that plan a fill, only NuGet v3's `.nupkg` (H-35) and Go's `.mod` (H-3386) store bytes an
    upstream changed under a planned file's name; the kit declares both as documented gaps (item 9).
  - HFDS-2 (chain 41): R-HF-044 is built, R-HF-043 partly (the Xet reads of a remote's dataset came with HFDS-3); the card a version
    page showed came from the oldest copy, which may hold none (CARD-COPY, chain 41).
  - EXPLAIN-FOLLOW (chain 41): npm's `external` path is now refused by the explanation as handed on (a client gets that file through
    the generic remote it names); the audit log's counts line promised a read again that a refused filter never makes, and its
    outcome chip was cut at 1440 px (AUDIT-FILTER, in work).
  - CARD-COPY and CARD-FOLLOW (chains 41 and 42): a copy borrows only from a copy of the same content whose wiki the reader may read.
    A remote's Hugging Face commit is the hash its upstream names, so an upstream that names another repository's commit makes that
    repository's card describe its copy (H-4372, no leak, item 9). A remote's crate still has no description in lists and search
    (H-4135, Q-CARGO-61 (b), item 9).
  - HFDS-3 (chain 41): the kit's check 30 failed on a revision with an encoded "/"; KIT-ENCODED (chain 42) found the kit decoding it
    before the format, measured Hugging Face's answers through `net/http` alike for a missing and a hidden ref: no R-AUTHZ-016 leak.
  - NPM-COPY (chain 42): a remote's version now stores its README's text when the describe job reads its tarball; a version described
    before keeps none and shows no README until it is cached again (pre-alpha: no migration). On the owner's installation the npm
    remotes' versions cached before this release show no README (told the owner; a reset or re-caching brings them back).
  - HFDS-5 (chain 43): when only the datasets' search of an upstream answers `404`, the first page is half filled (the models asked
    for half before the datasets answered); nothing is lost, filling it would cost a second request (left, the builder's
    recommendation).
  - HFDS-7 (chain 43): the header comment of `deploy/dev/e2e.sh` does not name the datasets' case yet (add the words when the file is
    next touched); the case's `hf download` line comes from the setup since HFDS-FOLLOW (chain 47).
  - HFDS-FOLLOW (chain 47): on the tab Upstream every commit tag of an image is named "Commit tag" for a screen reader, the same name
    for each, never the hash (R-UI-283); the `Use` block of a card is not coloured as the setup's windows are (both left, the builder's
    recommendation).
  - AUDIT-FILTER (chain 44): the German word of the EPSS chip is "EPSS mindestens" (told the owner; he may want another).
  - COPY-NOTYET (chain 44): a copy of a path with no version rows would count `not_described_yet` under "Refused: N files"; no format
    reaches it today (left, the builder's recommendation; split the count where a format first does).
  - PUB-1 (chain 45): the Bastion's interface version is 31; if another change of the interface lands first, PUB-1's number moves at
    landing (the constant, `interface.txt`, the eight `x-quader-bastion-interface` values of both OpenAPI files, R-BAS-009, ADR-792).
    PUB-4's `WriteError` calls `errs.PubChallenge` and its own unit test holds the header: the kit's check 19 reads the body only. No
    `dart pub` ran against the shape (read from the client's source).
  - PUB-3 (chain 45): 12 of the 365 documents of the comparison that Dart's reader takes are refused here (listed in
    `pubspec_test.go`; the reader is the one the pinned SDK builds with since chain 34, Q-PUB-2420); a stored pubspec has the same
    values as in pub.dev's listing (compared on 2027-01-01 with three archives) and not its order of keys, which a reader of JSON
    does not see. PUB-2 (chain 45): a bad name, version or constraint answers `400`,
    a bad archive `422`; PUB-4 kept the rule for the upload: `400` wherever a name, version or constraint is met, the upload's
    pubspec included, `422` only for an archive the reader cannot read (Q-PUB-38). The YAML pre-scan PUB-3 copied from RubyGems is one leaf with YAMLSCAN
    (chain 46).
  - Chain 44's CI (run 50522742629): `integration (shard c)` failed once in `TestR_SIG_053_AFilesAttestationWaitsForItsVerdictAndFollowsTheMalwareState`,
    the second file's attestation not within 20 s; shard c had passed in the 13 runs of `main` before, and the push touched no signing
    code. SIG-WAKE (chain 46) found the cause: the signing job read its due rows and its next waiting row in two transactions, at two
    `now()`, and a row whose time fell between them was in neither and woke nothing (one transaction now, Q-SIG-521, reproduced 6 of
    10 red with the gap widened, 10 of 10 green after). SIG-FOLLOW (chain 47) retries a key that fails to open by the job's backoff
    (Q-SIG-522) and read every other job for the same two reads: the mirror pass's fill and the grade job's waker lost a wake the same
    way and are fixed (Q-ARCH-1391, a rule in R-ARCH-016); the others are woken by their work's commit or their task, or read once.
  - SIG-FOLLOW (chain 47): a grade wake a replica owes is lost if the replica stops within its five seconds; it matters only if the
    waiting job also read before the write, and the next write repairs it (left, the builder's recommendation). Its run of the
    integration area `vulnapi` failed once in `TestR_VULN_028_TheSearchesOfTheDashboardAtScale` (the alias search's median 327 ms
    against 300 ms, at a load average of 37 on the shared machine) and passed when run again; a failure of that bound under such load is
    not read as a regression. Its open point, a worker without the current identity's key, went to SIG-HELD (chain 48): such a skip
    already wakes the job at the end of an announce period, and a plain error would fail the job whenever no worker holds the key (every
    worker restarted during the period, as a Helm upgrade does); a worker without the key of the files' current identity now fails the
    run while attempts are left and skips on the last (Q-SIG-523). A retry reaches a worker that holds the key by chance only; the window
    is at most one announce period and opens only when a worker restarts during a rotation (left, the builder's recommendation).
  - PUB-4 (lands with PUB-4-FIX): only the class local is declared, since `formats.Register` refuses a class whose adapter the format does not
    return; PUB-6 declares remote and PUB-9 virtual in `format.go` and `routes.go` (the plan's file lists corrected). PUB-4 built the
    three requests of `dart pub publish`, a version once, the tombstone check, ownership and shadowing, and R-STOR-071's row, which the
    plan gave PUB-5 (PUB-5 rescoped to 1.5 days). The README kept for a version's page may count as wiki content (Q-AUTHZ-270, as
    Composer sets it) where R-PUB-001 says pub has none: PUB-8 decides it, following Composer. The quota still answers `507`; R-PUB-021's
    `403` is PUB-8's. The Postgres store has no unit test of its own; `publocal` covers it (left, the builder's recommendation). No
    `dart` or `flutter` client ran yet (PUB-11).
  - DOCS-MANUAL and DOCS-DEV (landed with chain 51): each format's package had updated only its own pages; the pages that list formats
    fell weeks behind and pub had no manual page. Left: generate the per-format tables (mirror, pass-through, copy, version lines,
    exposure, signatures, vulnerability scanning, dependency ranges, probe hints) from `formats.CapabilitiesOf` into one reference page
    held by `make generate-check` (DOCS-GEN, both builders' recommendation); `pypi` was missing from the vulnerability scanning's
    `public_upstreams` (VULN-PYPI, landed with chain 52); a docs-only chain reaches quader-docs only with the next `fix` or `feat`
    release; pub shows **Used by** (`LINKED_DEPENDENCIES`) but reads no dependency ranges (PUB-9); `HELP_TOPICS` has guide
    lines for 6 formats (add the rest with a test shaped like the manual's guard); no developer page for Hugging Face; R-REPO-072's
    error-writer test in 6 formats only (settle it in the kit); stale comments in `package-detail-view.ts:258` (Debian is scanned) and
    `content-shape.ts` (Composer is declared); `setPackageDeprecation`'s description in `openapi.yaml` leaves out pub; R-VULN-038's
    runtime list leaves out Java, Ruby and Conda's Python; R-SIG-002 has a row for Conan, not registered yet. Not checked page by page:
    the manual's pages outside `formats/` beyond their format lists; seven security pages (stored-content-format, upstream-downloads,
    deb-mirror, ui-asset-store, oci-uploads, legal-pages, status-badges). The machine has two Playwright pins (1.64.1 here, a newer one
    elsewhere): the newer goes in place everywhere.
  - SYFT-UP (landed with chain 53): a new Grype makes every scanner answer `analysis_outdated` to a stored analysis, so each image
    is analysed again within about a day (Q-VULN-199). Left:
    Grype v0.124.0 against the published database 6.1.11 was first seen on the owner's installation, not in a test; example data
    still names Grype 0.122.1 (realistic, left). Open with the owner: Renovate's group for Syft and Grype outside the Monday window.
  - THEME-1 to THEME-SEV2 (landed with chain 54): Cold's forms are Warm's now (pills with an outline, the footer strip, chips, radii
    6/8/12, search 10 px, side bar titles upper case, the chosen segment's outline in both schemes); round-by-meaning shapes stay round.
    The owner rejected every new light High mark on a page of renders and kept `#9c1e18` (a link-like look accepted; `palette.spec.ts`
    holds that pair at 6, every other at 9). Left: the contrast tables are computed, not measured; Cold not rendered in Firefox or WebKit; the public quader-docs shows Warm
    from this release on. Comparison pages (private): the forms `68135283-36b6-4d19-a1f8-15cd33e1bcf1`, the High mark
    `265cf73b-6ba8-4bb3-b91a-c5dc11937def` (32 unused render uploads on the first, kept until the owner says).
  - PUB-FOLD (built, chain 55): the copy carried the search attributes already, not the dependencies (fixed); the fill built a
    row from a nil pubspec for an archive Quader does not read (fixed). Left: the upstream lookup says "Yanked" for pub's
    retraction (PUB-10, a word per format); pub reads no pasted `dart pub add`, `flutter pub add` or pub.dev address (PUB-10).
  - PERFGATE (built, chain 55): the old percentile copies were not nearest rank; some p99s are one rank stricter now.
    Hand-written medians and the measurement tools' own percentiles are left (no p99, no test).
  - ADV-SEARCH-2 (built, chain 55): the lookup by identifier uses migration 00320's index on every supported PostgreSQL; the hash
    join is left.
  - VULN-Q (built, chain 55): a rare text reads 33 to 60 rows in under 1 ms where it read 100,000 findings in 142 to 247 ms; the advisory
    import V-1 went from 0.50 to about 0.9 minutes (target 15); pg_trgm under the C classification makes no trigram of the Kelvin sign
    and the long s, so `vuln_trgm_fold` folds them. Left: a text without a trigram (`zz`) tests each finding, 400 ms where it took about
    150 (H-4378, accepted); the findings index costs 55 to 95 µs a written finding (try `fastupdate` on if an evaluation writes
    thousands); a text whose trigrams every record holds reads every such record (H-4379, measure at the run's size first). V-4 on the
    final build not measured.
  - CONAN-1 and CONAN-2 (built, chain 55): a manifest is bounded at 16 MiB and 100,000 lines (boost's is 1.3 MB); Conan leaves
    links to folders and empty folders out of its manifest (Q-CONAN-40). CONAN-3: boost's real xz archive read once before the
    30 s bound moves (H-4355), and the path `name/version/user/_`; CONAN-6 reads search results with `refs.ParseResult`;
    CONAN-9's `ViewAdapter.Compare` uses `refs.CompareVersionTexts` and `VersionKey`, its ranges `Range.Contains`.
  - ADV-SEARCH (chain 50): PostgreSQL turns an `IN` subquery into a join before it simplifies `'' = ''`, so under the `OR` it stayed a
    subplan tested on every row of the sort index; the advisory's findings are now one array of identifiers, read by the primary key.
    Only PostgreSQL 18.7 ran; an advisory with tens of thousands of findings sorts all of them on every page (left, the accepted cost of
    Q-VULN-111's choice); the project search's 25,051 rows come from the test data's shape (left). Its points on the lookup by
    identifier, the free-text search and the other reads of the switch went to ADV-SEARCH-2.
  - CI-TAIL (landed with chain 50): P-13's nightly p99 of 200 samples is now the third largest, no longer the maximum, so one outlier no longer
    decides it. The Valkey breaker's test gives each call 150 ms of slack and could still fail on a stall (left: watched; if a failure
    shows a whole batch late together, the slack becomes a share of `command_timeout`). Its other open points went to ADV-SEARCH.
  - KIT-BOUNDS (landed with chain 50): the kit's own test of check 6's bounds, `TestR_ARCH_028_Check6Bounds`, is not in the run; it checks that the
    kit catches a defect, not a format's bound (left, the builder's recommendation).
  - PUB-4-FIX (landed with chain 50): its failure shows only with `-coverpkg`, which `make test` passes: every byte of the old loop counted an
    atomic coverage counter. A brief of a package with a format kit asks for `go test -race -cover -covermode=atomic -coverpkg=...`.
    `docs/spec/formats/pub.md` is changed by PUB-4-FIX and PUB-6 at Q-PUB-50 and Q-PUB-41–43: blocks stay in number order at landing.
  - PUB-5 (landed with chain 50): R-PUB-012's permission is deploy on the package with its ownership, not manage on the repository, as R-API-085
    has it; a claim never refuses a publish (R-REPO-023), the ownership refusal does; a tombstone's 90 days count from the delete or the
    trash's purge; a discontinuation is cleared lazily by the next first version. `ViewData.Yanked` and `Deprecation` from pub's rows went
    to PUB-8 (PUB-5's `heldDiscontinuation` is folded with PUB-8's mapping at landing). PUB-10's screen upload follows the
    `canonicalPath` of a `422 content_refused`.
  - LABEL-SCOPE (landed with chain 49): a cut text that is not a control (a table cell) with no room beside it and no title is found by no check;
    no finding shows one today (left: a probe like LABEL-SCOPE's first, if one is suspected). A dev server started with `make ui-dev`
    keeps its watch, so a local pass beside it can still reload (left, the builder's recommendation).
  - ATTEMPTS and KIND-DECL (landed with chain 49): the e2e driver keeps its own `RegisterKind` for its probe, the `items` delete and trash kinds stay
    undeclared until a second writer appears, an unused function literal around a declaration escapes the architecture test, and
    `quader migrate`'s enqueuer has no unit test of its own (all left, the builders' recommendations).
  - PUB-6 (lands with PUB-4-FIX): PUB-8 sets Quader's own `advisoriesUpdated` in the remote's listing too (`held.go`, after
    `rewriteListing`); PUB-5 and PUB-8 read a remote's retraction and discontinuation from pub's rows (`pub_versions.retracted`,
    `pub_packages.discontinued`, Q-PUB-43), not the platform's yank and deprecation state; H-4327 (an archive Quader cannot read is stored
    without a row, so it is not held when the upstream drops it) goes to PUB-7: a minimal row from the listing's facts. The comment of
    migration 00319 still says "a local repository took" and is mended when PUB-4 lands (unreleased). `pubremote`'s seconds go into
    PUB-11's section of test-cost.md. PUB-6 changed the remote lookup's name guide (`pub`) without a UI instance: it is rendered at landing.
  - Builders' gates run `go test ./internal/...` without the race detector; CI's `make test` runs with it, atomic coverage and `-coverpkg`, and the
    kit's time bounds stretch by five there. PUB-4's kit passed in 0.34 s without it and took 25.01 s with it: a brief of a package with
    a format kit now asks for the kit under `-race`.
  - COPY-NAME (chain 48): a copy renamed to another hash names both sides "Commit tag" in the dry run's report; only the fingerprint
    button tells them apart (left, the builder's recommendation).
  - The plan of pub (chain 38): PUB-1 changes the Bastion (an error shape `pub`, `InterfaceVersion` 30 to 31) and needs its slot;
    `flutter pub` was not run, the spec assumes it sends what `dart pub` sends. The plan of Conan (chain 38): the two decisions closest
    to the owner's are Q-CONAN-26 (a virtual's `latest` from its first member) and R-CONAN-021's claim (a local's name hides a remote's
    binaries of the same revision).
  - The plan of Hugging Face datasets (chain 38): H-4301, `hf datasets parquet` sends the Quader token it is given to the Hub's
    dataset viewer, live today for anyone who sets `HF_ENDPOINT` and `HF_TOKEN` as the setup says (the planner's reading of the client,
    not run; item 9); H-4300, `load_dataset` sends it to `datasets-server.<host>`, live once datasets are built. FULL.md's row
    says planned since chain 38; the root README's row "🗓️ later" turns into the format's when HFDS-6 lands (the plan's table).
  - GEMS-REINDEX (chain 36): the reindex of a Conda virtual and of a RubyGems virtual or remote with rules is in the API but on no
    screen (a package of its own, queued); a Conda remote with rules still answers `400` (Q-REPO-668's choice, now one line in its
    `KeepsIndex` if it should change). A virtual RPM repository's index panel offered a reindex the API refused: RPM-REINDEX.
  - GEMS-10 (chain 36):  a gemspec and a Gemfile are parts of a file and are copied, since chain 88 (SRF-SNIPPETPART-1).
  - GEMS-9 (chain 34): a reindex of a virtual RubyGems repository, or of a remote with rules, answers `400` "merges at each request"
    (repositories-and-proxy.md), no longer true there: it should enqueue `rubygems-index` with a whole read, as conda's does
    (queued: GEMS-REINDEX). The platform of the built specs files is checked by GEMS-11's `gem install` of a native gem.
  - NV2-8 (chain 35): the Chocolatey image is pulled by `e2e.sh`, not by `client-images.sh`, so the legs that load the NuGet
    clients' tar do not grow by 916 MB.
  - REPO-OFF (chain 34): the integration stack's stand-in reader now carries the upstream facts, so `presetOn` and Q-AUTHZ-306 see
    real preset state in every area; the six areas it touched ran locally, the push runs the rest.
- **The first lookup on a remote** (the owner, 2026-12-18 evening, quoted in §1): an Ollama lookup without a tag asked only for
  `latest`; `glm-5.4` has no `latest`, only `glm-5.4:cloud`, a cloud model whose manifest has no layers and whose config names
  `remote_host` ollama.com (its 60.2K downloads are pulls of that 302-byte stub). OLL-LOOKUP reads the tags from ollama.com and marks a
  cloud model (chain 24; it also writes a parameter count with its word, "744B parameters", which before read like a size, on every
  model's page; the shadowing check of Q-OLL-51 and H-4397 could read the same tag list, a follow-up package once the list has
  proved itself, a failed page read then being undetermined, never a refusal); LOOKUP-AUDIT tries every other format's presets with the names a person copies from the upstream's site or install
  command, one request each, and fixes what fails (NuGet measured only, its builders are in the files; chain 25). What it left, in the
  order it is worked: GITLAB-TLS (chain 26: the GitLab registry preset failed only on macOS, where Go 1.27 lets `SSL_CERT_FILE` replace
  the platform's trust store and the agents' environment names `/etc/ssl/cert.pem`; `go.mod` sets `x509sslcertoverrideplatform=0`;
  the Linux image trusts the chain), HELM-INDEX (chain 27: the index read once and kept parsed per replica, not stored, because a
  GET a session cookie sends fills nothing, R-AUTHZ-008 and Q-REPO-626), INDEX-ON-DEMAND (chain 28: the lookup names the level to read;
  a lookup the person typed starts the existing Read the index request, one opened from an address offers it as a button; Debian's
  `curl`, Rocky's `bash` and Alpine's `curl` found after one read of 13, 3 and 0.4 s), NUGET-READ (chain 28: 34 of 34 lookups found
  against 3 before, the PowerShell Gallery's and Chocolatey's v2 catalogue with search; Chocolatey answers `Search()` whole only with
  `targetFramework=''`, which also mends the search a client passes through), COMPOSER-READ (chain 29: every copied form of Packagist and
  Drupal found; Drupal's `~dev` document lists only Git sources and made every lookup of the preset `502`), LOOKUP-POLISH (chain 30: an image's `sha256-…` referrers, signature, attestation and SBOM tags are no versions and flag the tag they belong to
  where Docker Hub's or Quay's API gives digests; a role found by `owner.name` is shown by that name with `role/10923` as the one rules
  see; the texts say `422` where the API answers it; the no-search hint tells to paste an install command or a page address too),
  OLL-SHADOW (chain 31: the shadowing check of a remote at ollama.com reads the model's tags page once the manifests of
  the pushed tag and of `latest` are not served, so a first push of `glm-5.4:mytag` beside it is refused; a page that cannot be read is
  undetermined, Q-OLL-69, Q-OLL-70, ADR-758, H-3226 narrowed, H-4271), OCI-PAGES (chain 31: ghcr.io's `sigstore/cosign/cosign`, which
  answered `429` on every try, shows 3,021 versions on the first lookup with "Showing N of M read so far" and is whole about 30 s later;
  the read is kept per replica and read on where the budget stopped it, Docker Hub's tags list read in pages of 10,000) and
  LOOKUP-ROOTS (built, lands with chain 32: a miss on an RPM or Alpine remote names the next root or directory the remote names whose
  index is not read, so Rocky's AppStream after BaseOS, Alpine's `community` after `main`; the tab lists the roots and directories with
  their state and Read the index; a failed read answers `409 index_read_failed` for an hour, with Try again, Q-CUR-301, Q-CUR-302,
  Q-UI-2394, Q-RPM-101, Q-APK-77, ADR-760, H-4260 and H-4265 narrowed, H-4273).
  LOOKUP-AUDIT's and COMPOSER-READ's builders each printed their own throwaway UI instance's local break-glass password once from that
  instance's `serve.sh` log while measuring; both instances and their data are purged, no other secret was read. The log prints it
  for the developer's sign-in; since chain 29 it names the file instead.
- **Renovate never moved the runtime base image** (GITLAB-TLS's finding, 2026-12-19): `.github/workflows/renovate.yml` runs green every
  day, `RUNTIME_BASE_IMAGE` keeps its digest of 2026-10-29 and no Renovate pull request exists; its log lists lookup failures of the
  test fixtures' invented npm packages. RENOVATE (chain 30) found why: `renovate.json` opened branches only "before
  6am on monday" in Berlin, and the daily 02:00 cron starts 0.8 to 21.4 hours late, so none of 50 runs since 2026-10-31 fell into the
  window (replayed through Renovate's own schedule check); only security pull requests, which ignore the schedule, were opened. Passing
  the file as `configurationFile` also made it the global configuration, so every custom manager ran twice. Now the window is all of
  Monday, the base image is a group of its own that may open on any day, and kube-prometheus-stack is held whole on its chart 92 and
  operator v0.94 (the arm64 hold) instead of the operator being raised alone. H-4263 narrowed. Open: the merge outside the window (above,
  with the owner's word), why the lookup of `aquasecurity/trivy-action` fails (needs a token to see), and whether the operator is
  published for arm64 again.
- **What the lookup packages left** (2026-12-19, each point goes into the brief of the package named):
  - HELM-INDEX (chain 27): the e2e set `helm` (its stub now sends an ETag) was not run before landing.
  - INDEX-ON-DEMAND: H-4265, a failed read is started again by the next typed lookup (the builder recommends answering it within
    its period as a `409` answers a waiting one); H-4260 narrowed, the RPM and apk tabs offer no Read the index at another root
    or directory (recommended: list them with the action beside each, as Debian's levels are). Q-CUR-297's option (b) links
    Q-CUR-296. LOOKUP-ROOTS (built, chain 32) takes both. GAP-44 (chain 48) took what they had left: the tab has a field for a
    root or directory no preset names, and a failed level no longer holds the levels after it.
  - NUGET-READ: H-4266, a lookup the search guard withholds of a v2 ID with more than one page answers "nothing held", and later pages
    are always asked of the upstream (NUGET-V2-PAGES: read page n through the URL map, one unit test of `VersionProbe` and `MirrorPlan`
    on a fresh two-page v2 remote, and Az's "Dependencies 104" against its raw entry). Chocolatey's descriptions are Markdown and the
    tab shows them raw. NUGET-FOLLOW (chain 31) reads the pages the remote holds for a lookup the guard withholds
    (H-4266 narrowed then, and closed by GAP-71b with chain 59), shows a Chocolatey description as its README through the
    untrusted-markup policy (Q-NUGET-254, Q-NUGET-255), and found Az's 104 dependencies correct.
  - COMPOSER-4: H-4224 closed by COMPOSER-5 (chain 32). No virtual class yet (COMPOSER-8). `composerremote 10` in `weights.txt` is a local run's figure.
  - COMPOSER-READ: `composer require vendor/pkg 1.2.3` reads the name only (left).
  - COMPOSER-5 (chain 32): Packagist asks for a contact in the `User-Agent`; the project `upstream`'s `packagist` sends one
    since GAP-79a (chain 60, H-4225 closed), once an administrator has set it.
  - COMPOSER-6: Composer sends `packages[0]=…` (PHP's `http_build_query`), not the `packages[]` the spec said; the handler reads both,
    found by running Composer 2.10.2 against the rendering. The answer is rendered per request without a cache (Q-COMPOSER-43);
    the advisories must withhold names an endpoint's exposure hides once Composer is served on one (COMPOSER-7).
  - LOOKUP-POLISH: an image with more than 500 tags on Docker Hub (Bitnami's, Chainguard's: mostly attachment tags) is listed from the
    tags list, which has no digests, so its tags carry no flags; ghcr.io's `sigstore/cosign/cosign` answered `429
    catalogue_budget_exhausted` on every try and a retry on Quay's `coreos/etcd` read every page again (OCI-PAGES, chain 31). The hints of
    single upstreams (ghcr.io, GitLab, a registry without a preset, npm, NuGet and Galaxy without search) still say only "enter the exact
    name" (HINTS-2, queued). A role allowed only as `role/<id>` stays hidden from an `onlyAllowed` reader who types
    `owner.name` (left, documented; it was H-4268, and R-CUR-009 says it since GAP-84).
  - OCI-PAGES: ghcr.io tags hundreds of cosign's images with 40-hex commit hashes, which the lists showed as version names (HASH-TAGS,
    built, chain 33: a tag wholly of 7 to 64 hex characters with a digit and a letter is a commit tag, listed after the named ones under
    "Commit tags (N)", in the checksums card of its image's row, and named "Commit tag of <time>" on its page, Q-OCI-356, Q-UI-2395; a
    stored list's Latest, a key of the database, can still be a commit tag, named "Commit tag" by the screen: LATEST-COMMIT, built, chain 35: an image's Latest is its newest named tag,
    Q-OCI-357; H-4285, closed by GAP-71a with chain 59: the list's filters `deprecated` and `signed` and its sort `grade` read a build cache as Latest); a whole list of cosign takes about three lookups' worth of the person's budget (30 a minute), which the screen says; another
    replica reads its own (H-4272). The lander's gate 34 met a render answer of chain 29 without the `partial` OCI-PAGES adds, as gate 33
    did with `displayName`, gate 35 with both and gate 36 with HASH-TAGS's `commitTags`, gate 37 with a name broken inside itself in the German list of a
    Composer virtual (mended by the lander: a name breaks after its slash) and gate 38 with the end-of-life count both RubyGems and
    Composer had raised from 26 to 28, merged without a conflict (30 with both), and with two docs shots whose link text had split
    into pieces (the name's pieces are plain text again); chain 34's release then stopped on location notes of the translation files
    that the lander's last web fix had moved (`make web-i18n` runs again after every web fix); chain 35's release stopped on three web unit tests that a Composer test broke by
    renaming the shared Ansible fixture, red only where the pipeline's three workers put the files together (the fixtures add copies,
    the gate runs the web tests with the pipeline's `WEB_TEST_MEMORY=10Gi`); gate 40's `ui-layout-test` failed once on Firefox's
    resize check under the host's load, green five times alone; gate 41's `test` stopped on the RPM manual page, 1505 words against
    R-UI-276's 1500, after RPM-REINDEX and SPEC-FOLLOW had each added a sentence (shortened by the lander); gate 42
    green at its first run; gates 44 to 47 too; gate 48's `ui-states` stopped on the Hugging Face upload dialog's states, which still
    filled the field **Model** that HFDS-6 had renamed **ID** (mended by the lander); gates 49 and 50 green at their first run; gate 51's integration step was given the areas' names, not
    their paths, and failed at its setup (the lander's slip, run again with the paths: green); gate 52 failed in pub's check 6 under the race
    detector (PUB-4 left the chain); gate 53's renders could not start: the UI instance's database held migration 00319 from gate 52, which
    the chain without PUB-4 does not know (instance purged, renders run again); gate 54's `test` stopped on the Hugging Face manual page,
    1503 words against R-UI-276's 1500, after TODAY-WORDS named today's commit in its table (shortened by the lander); gate 55's `test` stopped on the checksum of migration 00319, whose comment the lander had mended (its line written again: 00319 had not reached main); gate 56's `ui-layout-test` failed on every Firefox case: another project's newer Playwright had removed 1.64.1's Firefox and WebKit from the shared browser cache (installed again with `npx playwright install chromium firefox webkit`, the prerequisite `ui-layout-test` names), and its English renders on `new-pub-remote`: a pub remote's defaults answer 422 before PUB-7's preset (the manual's shot shows the local's form; checked with chain 53); gate 57 green; gate 58's integration step found no stack serving after the machine's restart (started again with `make integration-up`); gate 59 green; gate 60 green (no integration area: no integration test runs the analyser's binary; `make test-analysers` ran in the builder's container); gate 61's integration step lacked the pinned Terraform CLI in landing2 (`make terraform`; tfprovider then green) and its English renders found two Warm contrast pairs below 4.5:1 in the manual (THEME-CONTRAST); gate 62 green but for one render, the CI issuers docs shot that caught the assistant fill's issuer of another worker (RENDER-RACE); after THEME-SEV2 the security screens, the CI issuers and the docs-shot comparison were rendered again, green. chain 39's release stopped on the job `image`: the path explainer's screen imported
    `internal/api/v1/explain_examples.json`, which the Containerfile's web stage did not copy, and every other web build ran in the
    whole checkout (copied by name, a unit test of R-ARCH-003 now reads the UI's imports that leave `web/`); gate 43's English renders stopped on the manual's assistant panel shot, stale after the lander's wording
    of the internal level (renewed); gate 35 also found the optional-interface count of R-ARCH-008 and the kit's lookup
    check above the complexity bound once LOOKUP-ROOTS and COMPOSER-5 met (mended by the lander): a package that adds a required field
    or a counted interface meets the packages that landed after its base only at landing.
- **Chain 25's CI** (run 50418944804): `web (Angular)` lost its runner in `make web-test` at 00:42Z, so Semantic Release was skipped
  and chain 25 is released with chain 26. The kernel log of `k8s-runner-omega` shows a memory cgroup out-of-memory kill at the small
  runner pod's limit of 10 GiB: eight Vitest workers of 0.7 to 1.4 GiB each and esbuild's 1 GiB; Runner.Worker was killed with them.
  14 runs before had passed. CI-WEB-OOM (chain 30) found the cause: the job already ran eight workers
  (`VITEST_MAX_WORKERS`), and with `isolate: false` each worker keeps what every file it ran loaded, so they grow through the run.
  `web/scripts/test-workers.mjs` now derives the workers from the memory the job has (`WEB_TEST_MEMORY: 10Gi` in the two jobs, since the
  container does not see the pod's limit): three workers, 6.3 GB at the peak. The state screens run at most eight pages at once; at
  twelve a cold run failed once with a `SyntaxError` importing Angular's `init-compiler.js`, as the lander's gate 32 did once (green
  run alone). The lander's gate 33 (chain 30) lost its integration set and its renders to the stopped Docker VM (above, with the
  owner's word) and ran them again green after the restart; its `web-lint` found a render answer of chain 29 without the
  `displayName` chain 30 adds, mended by the lander. `e2e (npm)` failed for the first time in 22 runs: in `R-NPM-046 E2.10 valkey FLUSHALL during the scenario list`, `npm11
  login --auth-type=legacy` with a password that is no token hung until the test's 2-minute bound, no `401`. NPM-FLUSH-LOGIN (built,
  chain 29) found the cause in the test: it typed its answers at fixed moments, npm reached its prompt later, and Node's readline kept
  the first line and dropped the password, so the request never left the client (the edge's haproxy log shows none; a local npm 11
  under a slow start repeats it line for line). The harness now types each answer once its prompt appears and adds a transcript of
  prompts, never of answers, to a failure.
- **Chain 20's CI** (run 50376736090): `e2e (bastion)`, `e2e (vuln)` and `e2e (nuget)` failed at the checkout (the runners could not
  reach github.com:443 at 20:07); run again: bastion and vuln green, nuget covered by chain 21's green run. `UI layout checks (screens, part 6 of 6)`: the walk of `files-signatures` clicked the
  section Signatures after a reload that had kept it open, and closed it; `e2e (access-long)`: the revocation case's nine requests
  reached two of three replicas before the revocation (about one run in twelve). Both tests are fixed in chain 22 (the walk opens the
  section only when it is closed; the token is used until every replica served it, at most 60 times).
- **What SIG-WAKE left** (its builder, 2026-12-18; landed with chain 18):
  - The tests of ansiblelocal, files, helmlocal, oci, ociremote, pypiremote, signing, terraformremote and upstream that read the
    signature tables were not checked for a wait on a verdict without `testenv.SignatureDiagnosis`.

- **What APK-EP and NAME-WARN left** (their builders, 2026-12-18; landed with chain 17):
  - APK-EP: H-4192 (a client cannot tell an endpoint's cut from the whole directory by its signature, as RPM's H-4178; a key per
    endpoint is the one fix, decided for both formats at once). A cut of Alpine v3.25 `main` x86_64 (6,101 entries) took 163 ms
    and about 30 MiB of heap for both files, measured once.
  - NAME-WARN: a policy's validation lists every repository it covers to a holder of `policies:read` (R-AUTHZ-021, by design); a CI
    inline grant whose repository is a template gets no warning (H-4174); the owner of a service account's token resolved for an
    administrator who issues it is tested at the handler's tier only.

- **What KIT-CEIL, RPM-KEYS-FORM, RPM-CUT, EP-FIX and UI-HANG left** (their builders, 2026-12-18; landed with chain 16):
  - KIT-CEIL: H-4185 (closed by APK-EP in chain 17); H-4186 and H-4187 closed by EP-FIX. About 1 s more in the unit leg.
  - RPM-KEYS-FORM: H-4179 closed by GAP-31; the offer of a shipped key ran against a live openSUSE host on 2027-01-02, and a
    real zypper or dnf client did not (Leap 15.6's published `repomd.xml.key` expired on 2026-06-19, the preset's copy was
    renewed to 2030-05-26).
  - RPM-CUT: H-4182 narrowed (a cut above the cache's bound, and every cut after an hour, is cut again; a cut of BaseOS took 4.58 s and
    allocated 1,148 MB in all, EPEL 12.10 s and 2,293 MB with a peak of about 150 MiB of heap, measured; about seven concurrent cuts
    reach the heap gate, derived), closed by GAP-56: a replica runs at most three cuts at a time; the right to fill is decided per root, not per package (R-RPM-019). Another format moves an expensive
    rendition to `RenditionCache.Load` when it is next touched, no sweep.
  - EP-FIX: real apk, freshclam and go clients ran against an endpoint with rules on 2027-01-02; not run: the explanation
    endpoint.
  - UI-HANG: H-4189 (a README lookup of `repository-npm-upstream-readme` reached registry.npmjs.org; the guard now fails such a screen,
    the cause is open); `admin-system` and `admin-settings-malware` take about 204 s as admin, watched.

- **What RPM-EP, SUSE-KEYS and NAME-INDEX left** (their builders, 2026-12-18; landed with chain 15):
  - RPM-EP: H-4136's rest and H-4182 (RPM-CUT in §1; closed by GAP-56); a virtual's cut takes no package from a later member where the merge took it from
    a remote that has not cached it (Q-RPM-96's Against, nothing fails); what the cut's two statements cost on a large cache is not
    measured; the kit's ceiling (KIT-CEIL in §1); apk's `APKINDEX` on an endpoint with rules (APK-EP in §1).
  - SUSE-KEYS: Leap 15.6's 24 `lp155` packages were not sampled (by their release tag, openSUSE's key). The shares of Leap's
    packages per key are file counts; which key signs a release kind is derived from 32 packages read.
  - NAME-INDEX: H-4183 (a frozen Ansible remote fills its root, lookup and search for a caller who reads some roles) is derived from the
    code, not run; token scopes, CI mappings and the manual's permissions page: NAME-WARN in chain 17.

- **What FIX-3, PGP-V3 and VULN-REL left** (their builders, 2026-12-18; landed with chain 14):
  - FIX-3: a short name beside actions about 10 rem wide loses a line ("README.md" in a 342 px card, "ada" with "Zuweisung
    aufheben"), and two rows of one list can place their action differently (Q-UI-2377's cost, accepted).
  - PGP-V3: H-4176 (closed by SUSE-KEYS in chain 15); the openSUSE key's second source today was keys.openpgp.org (src.opensuse.org answered 403);
    Ansible's posted signatures stay refused in version 3, no producer known (R-SIG-031).
  - VULN-REL: the adapter version 2 makes the owner's installation import every ecosystem in full once after the release; H-4177
    (26 Rocky Linux records name their CVE only in `related`, none in KEV on 2026-12-18; dormant); the findings search's cost is the
    scan of the summaries (about 200 ms at 100,000 findings, measured), not the CVE branch.

- **What SIG-UK and CONDA-VN left** (their builders, 2026-12-18; landed with chain 13):
  - SIG-UK: H-4173 (CentOS Stream 9's version 3 signature packets, PGP-V3 in §1; AlmaLinux 8's packages
    built before 2024, signed with a subkey that has expired); one package per release was read live.
  - CONDA-VN: H-4174 (narrowed by NAME-INDEX in chain 15); the resolution explanation is called over HTTP in a stack since chain
    86.

- **What CONDA-13 and CARGO-10 left** (their builders, 2026-12-18; landed with chain 12): the legs' runner minutes (about 9
  each) and the nightly minutes of `format-conda` (10) and `format-cargo` (9) are estimates until a run on `main` and the first nightly
  measure them; CONDA-13 found Miniforge without curl and publishes with the test's own `PUT` (Q-CONDA-72), and its runs 3 to 5 failed
  on the host (PostgreSQL's liveness probes, a failover) while two kind clusters ran.

- **What APK-7, CONDA-14 and RPM-13 left** (their builders, 2026-12-18; landing with chain 11):
  - APK-7: a package of an apk remote reads "Signed · signer not trusted" until an administrator adds an anchor (H-4165, SIG-UK in
    §1); that state is decided for every format by one code (`internal/signatures/job/trust.go`) and tested there once, so apk gets no
    case of its own; the v3 fixture's signature block is spliced in by the test, not made by `apk`.
  - CONDA-14: H-4166 accepted as documented (a caller who reads some names and may deploy others fills a remote's indexes on a remote
    whose `cacheFillAction` is `deploy`); the virtual's name-scoped member is CONDA-VN in §1.
  - RPM-13: H-4168 open (SIG-UK in §1); whether CentOS Stream signs its packages with the key of its metadata is not checked.

- **What CONDA-12, FIX-4 and APK-6 left** (their builders, 2026-12-18):
  - CONDA-12: a new format with refused keys shows the server's English reason until `refusedKeyText` has its case (FIX-4 made it a
    test; conda is the only format with refused keys and has it); the "Not checked" mark of a remote's unlisted file has no end-to-end case from a real remote (accepted: the property is
    tested in `condaremote`, the mark in the browser).
  - FIX-4: the RPM snippet marks only `hello-1.0-1` as the part to replace (the kit requires a mark to stand in the template; the rest
    comes from the folder's facts, Q-RPM-80); `__glibc` stands in both Linux builds' groups, a step "shared by some builds" was not
    built. Both accepted.
  - APK-6: H-4162 (a third party's directory named like a branch is matched as Alpine's; `matchPublicAdvisories` turns it
    off, as R-APK-023 says) and H-4163, both closed in chain 34 (GAP-21a, GAP-21c); the decision is a Q, not an ADR (no contract
    surface changed).

- **What RPM-12, APK-10, FIX-2 and RPM-9 left** (their builders, 2026-12-18):
  - RPM-12: H-4152 (a remote of no preset without upstream keys is set up with `repo_gpgcheck=0`), RPM-KEYS-FORM in §1.
    Fedora's rpm 6.1 refuses an unsigned package to `rpm -i`; dnf5 with `gpgcheck=0` installs it (a client-behaviour row on the page).
  - APK-10: H-4154 (no nightly run fuzzes apk's readers) stays open by the builder's recommendation: a job per format would grow with
    the formats; one rotating fuzz job if fuzzing is wanted. `format-apk`'s 10 minutes and `format-rpm`'s 11 are derived until a
    nightly writes them. The OpenWrt `x86-64` image never ran in the set (amd64 runs it first in CI).
  - FIX-2: its time rule needed a narrow exemption in the check `broken` (a time wider than its own capped box may break), kept: it is
    the rule's own consequence. Hugging Face's `private` and the check's offender and the stacked card's frame went to FIX-3.
  - RPM-9: `DependencyRanges` not declared (a requirement names a capability, not a package; R-RPM-028) and endpoint exposure not
    built (H-4160, closed by RPM-EP in chain 15); H-4158 (closed by VULN-REL in chain 14) and H-4159 (a version the remote's rows do not list was not checked before
    its fetch; closed by GAP-21c in chain 34). The two packages it recommends are in Next.

- **What RPM-11 and APK-8 left** (their builders, 2026-12-18):
  - RPM-11: the creation form names RPM's `paths` setting in `repository-create.ts` instead of reading it from the settings schema; a
    fact of the schema once a second format needs it. zypper and a remote without upstream keys: settled by RPM-12 (Q-RPM-79).
  - APK-8: H-4147 (a local repository whose packages stand outside `v<branch>/main` needs its setup line edited by hand) and
    H-4148 (a version shows the facts of its first file by path) stayed open, accepted by the builder's recommendation; GAP-78
    closed both with chain 51.

- **What LO-89, LO-86, LO-44, LO-43 and LO-88 left** (their builders, 2026-12-15):
  - Not run: the go command against a streamed zip cut before its end (the cut is derived to be a failed download); Visual
    Studio reading the new `licenseUrl` (H-1682); the copy dialog's new refusal `pypi_page_stale` has no render seed and was not
    rendered.
  - A sign-in completed in another tab during the round trip of the person's own "Continue without signing in" is still cleared, as a
    sign-out sent at that instant would be (stated on the login security page, no H entry).
  - Copying an Ansible version whose archive yields no documentation reads that archive once in the target.

- **What chain 43 left** (its builders, 2026-12-15); LO-141 closed what LO-140 left, LO-142 the screens seen beside LO-51:
  - LO-49: an OCI push reads a chart's content layer even when another manifest holds its text already (at most about 76 ms of the
    pusher's own request).

- **What LO-48, LO-135, LO-133 and LO-134 left** (their builders, 2026-12-15):
  - With the kept versions' fold open, the cleanup run's report shows two pairs of tables whose first two columns read the same in
    different column groups (`cleanup-sample` beside `cleanup-kept` and `cleanup-marks`, 1440 and 1024 px, R-UI-277); no committed
    render opened the fold before. LO-62 adds that render state and fixes the groups in `cleanup-tables.ts`.

- **What LO-130 and LO-81 left** (their builders, 2026-12-15):
  - A configurator whose read hides every refused file is not asked before the
    gate goes on; kept, since the preview now says its count is partial (Q-SIG-506).
  - Accepted (Q-REPO-606): another replica stores a running fetch until its poll sees the switch, up to `cluster.epoch_poll_interval`
    (1 s); read-only maintenance is followed within 30 s or at its change note. A displaced replica's shipper stays stopped until the
    process restarts, as a displaced replica is to be replaced.

- **What FC-18, RS-6 and FC-15 left** (their builders, 2026-12-14):
  - A chart value whose grace period the API role would refuse fails `helm template`
    since RS-27. A start whose grace period is unknown is not checked (accepted: the 25 s default would refuse the defaults).
- **What RS-28, FC-30, FC-28 and FC-29 left** (their builders, 2026-12-14):
  - H-3654 (another user of the machine can listen on the loopback port) and H-3655 (the login's token is not bound to the host and
    the client stores it in plain text) follow from what the clients do; accepted.
  - The live end-of-life sync of the products `terraform` and `opentofu` ran on 2027-01-02, and a constraint like `~> 1.5.0`
    shows the end of life for both (Q-VULN-304). Not checked: whether a Bastion's catalogue carries `metadata.moduleDocs`. The
    Terraform manual page stands at about 1,497 of its 1,500 words.
- **What FC-19, FC-44, FC-46 and RS-29 left** (their builders, 2026-12-14):
  - The screen's upload hashes a file whole in memory, so it refuses a file above 1 GB; accepted (`hf upload` takes any size), a
    streaming hash only if large uploads from the screen are asked for.
- **What FC-13, FC-27, RS-17 and RS-16 left** (their builders, 2026-12-14):
  - `hf` ran against the routes (FC-20); huggingface.js's five parts at once ran on 2027-01-02 (2.19.1).
  - The chart's Gateway, the Service values and the extension points are held at the render and schema tier (Q-HA-558); a nightly
    case with a Gateway controller only if the nightly can pay for it.
  - H-3630 (a credential of an unknown shape in free text) is accepted: shapes are added as they turn up.
- **What RS-12, FC-6, FC-43 and FC-12 left** (their builders, 2026-12-14):
  - pnpm printing the `400` body of FC-6 is
    read in its source, not run.
- **FU-6 landed on 2026-12-13** (a Debian remote's and an upstream registry's keys listed by user ID and date, `archive-keys.ts`;
  the render check `tall-page`; the confirmation before access is taken away names the pipeline; a format's `FileProperties`, so a
  provider version shows kind, namespace and type and each zip its platform and `h1:`, ADR-477). **What it left:** H-3488 (the fixture
  of `tall-page`
  fails only with the clip removed too, the effect of `contain: paint` alone was not reproduced outside the page) (the builder of
  FU-6, 2026-12-13).
- **FU-7 landed on 2026-12-13** (a Go virtual's GONOSUMDB hint reaches only a caller who may read the module; the audit log names an
  Ollama key by its description and a revoked token as a created one, the fingerprint a detail; a model card on the Upstream tab keeps
  its images' text; a malware find's file name from `fileWords`; the Downloads tab's failure filter as wide as its longest class; an
  earlier image's details button beside its row's text; Q-GO-39, Q-UI-2066, Q-UI-2067, ADR-478). **What it left:** the 126 regions
  that scroll sideways were not reproduced: at 1,024 px and wider they are the designed tables of the reference
  (`docs-reference div.table-wrap`), the rest are tables and tab strips at 390 px (the builder of FU-7, 2026-12-13).

- **What SW-52 left** (its builder, 2026-12-15): the question marks every part of a split word as a prefix, so `f8` alone finds
  `00e3f8` and `1e5x` finds the text `1e55 xylophone` (measured); kept, as it needs that rare shape of word and a fitting neighbour.
- **What SW-15, SW-16, SW-29 and SW-42 to SW-46 left** (their builders, 2026-12-15); the follow-ups are SW-47 to SW-49 of
  [sweep-plan.md](plans/sweep-plan.md):
  - The nightly platform matrix's report step and its artifact have not run in CI yet; the first nightly after this chain shows
    whether a failed or timed-out leg still writes its report (SW-46).
- **What SW-31, SW-35 to SW-39 and SW-41 left** (their builders, 2026-12-15); the follow-ups are SW-40, SW-42 and SW-43 of
  [sweep-plan.md](plans/sweep-plan.md):
  - H-3701: the asker's own
    usage and a client's `malware_found` still answer one guess per request about its examination (recorded, accepted).
  - H-3701 gained a row SW-41 read in the code and did not test: the packages list sorted by grade uses a grade stored for the
    newest version, an examined one included, so a package whose stored grade names a withheld version sorts as ungraded; closing
    it would grade per caller at every read, so it stays recorded.
  - The Bastion handover's docs shot failed once in a full English pass (SW-43).
  - Upstream releases wait for their Renovate groups (the secret generator 1.6.21, HAProxy Ingress 0.16.4, Envoy Gateway
    v1.10.1); their chart's SHA-256 pin needs a hand edit in those pull requests.

- **What SW-19, SW-24, SW-26, SW-27, SW-28, SW-30, SW-32, SW-33 and SW-34 left** (their builders, 2026-12-15); the follow-ups are
  SW-35 to SW-39 of [sweep-plan.md](plans/sweep-plan.md):
  - SW-28's contrast check runs on all 749 screens and was measured on 373: the next layout run shows the rest, and a finding is
    fixed at its cause.
  - Accepted: a PyPI remote shows an upstream's
    yank as of its page's last fill (H-3698); a mirror-mode remote fetches a removed tag again on its next pass.

- **What SW-7, SW-17, SW-18, SW-20, SW-21 and SW-25 left** (their builders, 2026-12-15); the follow-ups are SW-31 and SW-32 of
  [sweep-plan.md](plans/sweep-plan.md):
  - For the owner to know: GitHub's release redirect states no SHA-256, and its asset host answers a `HEAD` with an MD5 only
    (measured 2026-12-15, one `HEAD` each), so a generic remote of GitHub releases still learns a file's digest by fetching it
    (R-GENERIC-013 says so since GAP-86; it was H-3690).
  - H-3686: a finding without a CVE has no EPSS score. A body sent to `POST …/reindex` is read and ignored, so `{"dryRun": true}`
    reindexes (not destructive). Both accepted.

- **What SW-4, SW-5, SW-6a, SW-6b, SW-8, SW-9, SW-10, SW-11 and SW-13 left** (their builders, 2026-12-15); the follow-ups are SW-24 to
  SW-30 of [sweep-plan.md](plans/sweep-plan.md):
  - SW-13 lowered R-HA-059's load (8 `npm ci` loops at most every 32 s, tarballs of 128 to 640 KiB instead of 1 to 5 MB); the next
    nightly shows whether the HA legs fit the 10 cores a runner guarantees.
  - H-3677: more charts than the cache holds, viewed in turn, cost one inflation a view; concurrent first views each inflate
    (no single-flight). Accepted.
  - H-1290's rest: a miss streamed before its commit failed has sent the counted mark already; SW-25 kept it, bounded by the
    revalidation (Q-BAS-578); a sentence of the rule since GAP-83.
    H-3678: a fresh replica before a main installation of another release knows its own release's formats until the handshake.
  - H-4397, which holds H-3226's rest: a model without `latest` the remote never fetched is seen by the pushed tag only (no upstream lists tags,
    R-OLL-016); accepted.
  - SW-13: the runner pod of `npm-ha` reached its 28 GiB in the Valkey outage of 12-14 (k6's virtual users suspected; the next
    nightly's `pod-memory.csv` shows it).

- **What SW-1, SW-3, SW-12, SW-14 and SW-22 left** (their builders, 2026-12-14):
  - SW-12: the measurement's V-5b failed once locally (a repository snapshot refilled on a download path, 5 statements); the first
    nightly shows whether it holds. Issues #58 and #59 are closed with the first green `vuln-perf` run's link: 49940575233 of
    2026-12-17 (above).

- **What FC-54, RS-41, RS-40 and RS-39 left** (their builders, 2026-12-14):
  - A site link loses its search text on every remote that can protect a term (Q-CUR-279); accepted until someone asks for a
    per-term check.
  - Kept rows are not capped by `cleanup.max_versions_per_run`.

- **What RS-30, FC-31 and FC-45 left** (their builders, 2026-12-14):
  - The suggestions' wiki step names at most 200 versions a format, so a wiki text more versions share may leave newer ones
    unsuggested; the list answers `tooBroad` instead.
  - A live fetch from api.opentofu.org ran on 2027-01-02, and its answers name no limit; whether it throttles one client beyond
    its CDN is not known.
  - A real `hf download` through a Bastion ran on 2027-01-02; an `hf upload` ends there at its first writing request, before the
    LFS upload's POST. A HEAD a Bastion answers from a file it kept through a plain GET carries no Xet signal (recorded under
    H-3649).
- **What FC-47, FC-48, RS-31, FC-49 and RS-32 left** (their builders, 2026-12-14):
  - Each replica remembers its own parses (Q-DEB-163), so N replicas parse a scope up to N times a period: one parse of an index of
    63,000 packages costs 2.7 to 3.2 s of CPU (measured by LO-52, `debian.md`), so it stays per replica.
- **What FC-50, RS-33, RS-35, FC-51, RS-34, RS-37 and FC-52 left** (their builders, 2026-12-14):
  - An upstream release that names other bytes for a path in `SHA256` and in `SHA512` loses its SHA-512 copy at the housekeeping
    (Q-DEB-164); accepted, an upstream fault.
  - A Bastion's catalogue builds no Terraform documentation (announced by other members); left until a package asks for it. A
    client that leaves in the instant the transport hands back the answer still ends the fill (Q-BAS-573's option (c) would cost a
    slot per departed client); an abandoned handover records no outcome. All accepted.
- **A Rekor v2 log entry carries an inclusion proof and no promise, and the upload's check refuses it as `log_entry_invalid`**
  (PY-P5, 2026-12-12: an inclusion proof signs no time, so the check takes the time from the promise): once publishers' attestations
  carry such entries, a signed timestamp (RFC 3161) is the time source to accept beside the promise (the builder of PY-P5's
  recommendation; not yet seen in a PyPI provenance).

## 3 · Findings of tests and CI

- **The test of a clean-up run's unfinished claims does not depend on how fast the host is, with chain 84.** A row that another
  run holds was dated so that a slow second run could take it as well; it is dated ahead now. Test code alone.
- **The tests of five areas wait for what they deny instead of for a time, with chain 85**, and the tests that take a day from
  the clock hold on every day. The images of the render seed name their layers, so that the image scan reads them, and the
  lander's gate ends the data an older seed left. The test upstreams of npm, NuGet and Hex announce the length of a file, as
  SRF-STUBLENGTH-1 asked. SRF-STUBRACE-1 ends without a change: the test it names orders what it reads. Test code and the render
  seed alone.
- **The full run at night keeps no password, no session and no token in what it uploads, with chain 86** (SRF-NIGHTTRACE-1 and
  SRF-ARTIFACTFILES-1), and the requests of a failed journey stand in a file of their own. The release images are scanned by the
  pinned scanner itself (SRF-ACTIONPIN-1), Node.js has one pin (SRF-NODEPINONE-1), and a slow cache ends no build job
  (SRF-JOBBOUNDS-2; the other steps have theirs with chain 87). The full run at night has not run with it yet.
- **A release's tag of an image is set once, with chain 87, also when its run is started again** (SRF-BUILDRERUNTAGS-1; the
  moving tags have their rule with chain 88, SRF-MOVINGTAGS-1). Every step of a job that holds a release has a bound of its own
  (SRF-JOBBOUNDS-3), every reader with a fuzz target has its turn at night (SRF-FUZZREST-1), and a nightly run started for some
  sets builds only their images (SRF-NIGHTLYIMAGES-1). The full run at night has not run with it yet.
- **The integration tests hold every audit event to the schema its type publishes, with chain 87** (SRF-AUDITSCHEMATEST-1). The
  object store of their stack stops within a second (SRF-STOREGRACE-1), two runs of one shard write files of their own
  (SRF-ITSHARDSHARE-1), and the scale test of the vulnerability searches measures what they read and not how fast the machine is
  (SRF-SCALETIMEOUT-1). Test code alone.
- **An end-to-end test reads a status in the words its client uses, with chain 87's second mend**, and a check of a code
  sample's width counts in characters. Both tests were red in the push run of chain 87 and the product had no part in either.
- **The unit tests that load the module with its types hold less memory, with chain 88,** and the job says at its end how much
  its tests held. No assertion changed. A run whose container is ended at its limit still says nothing.
- **The images' moving tags stay on the newest release of their range, with chain 88** (SRF-MOVINGTAGS-1), and a rerun of an
  earlier release leaves GitHub's mark "Latest" where it is. Every step that installs Helm ends after five minutes
  (SRF-HELMSETUPTIMEOUT-1). No release has run with either yet.
- **Chain 90 passed its gate but for one integration test, and it was pushed at 09:16 on 2027-01-02 (87 commits).** The test of
  an image's scan in a repository that is held (`vulnimage`) waited for the repository's snapshot and not for the index of the
  grants. The test was mended under the chain's tip before the push, and its area ran whole and green on the mended tree. Test
  code alone.
- **Chain 89 passed its gate, and it was pushed at 01:27 on 2027-01-02 (68 commits).** A test of the vulnerability report held a
  year as it is written and failed with the new one, on every tree; it was mended under the chain's tip before the push. Test
  code alone.
- **Chain 87 passed its gate but for one integration area, one unit test of the web and one screen, and it was pushed at 14:39
  on 2027-01-01 (58 commits).** Two were tests that expected what the chain had changed, and a code sample was wider than its
  card on a phone; each was mended before the push. In its push run two tests were red, and the job of the unit tests ended
  without a word, for its memory as is likely and not shown, so nothing was released. The two tests were mended by themselves,
  the unit tests ran green with them, and the release is v0.439.0.
- **Chain 86 passed its gate but for one picture of the manual, and it was pushed at 09:57 on 2027-01-01 (58 commits).** The
  chain had changed a sentence of that page, and the picture was taken again. The screens were looked at. Its release, v0.438.0,
  had a fault no check before a release shows: the image of Grype's scanner could not open one kind of its data, so the new
  scanner pods never got ready. The end-to-end job `vuln` found it, the mend was pushed by itself, and the release is v0.438.1.
  Two tests were red as well and were mended with chain 87. The owner's installation runs v0.438.1.
- **Chain 85 passed its gate but for one test, and it was pushed at 05:39 on 2027-01-01 (57 commits).** The red test searches
  the vulnerability dashboard at scale and got no answer within its five seconds while the machine had no CPU left; the
  statement itself needs 8 ms, and the product had no part in it (SRF-SCALETIMEOUT-1). The screens were looked at. In its push
  run one unit test was red, which counted the buffers the spool keeps for the next file; its mend was pushed by itself, and it
  is released as v0.437.0.
- **Chain 84 passed its gate, and it was pushed at 02:09 on 2027-01-01 (41 commits), and released as v0.436.0 with the mend of a
  test behind it.** One job of its push run was red, the unit tests: a test of the Bastion's sign-in raced with itself
  (SRF-PASSWORDFORMTEST-1). The mend was pushed by itself, and that run ended without a failed job.
- **Chain 83 passed its gate, and it was pushed in the late evening of 2026-12-31 (34 commits), and released as v0.435.1.**
  Nothing in its gate was red, and its push run ended without a failed job.
- **Chain 82 passed its gate, and it was pushed in the evening of 2026-12-31 (32 commits), and released as v0.435.0.** Nothing
  in its gate was red, and its push run ended without a failed job.
- **Chain 81 was pushed on 2026-12-31 (24 commits), and released as v0.434.0.** In its gate one integration area, `repository`,
  was red: a stand-in of the test had no answer for a question the claims API asks since that chain. The test was mended, the
  area ran green, and the product had no part in it. The push run ended without a failed job, and the owner's installation runs
  it.
- **A test of the downloads that join does not depend on how fast Valkey answers, with chain 83.** Three of its cases gave up on
  a slow call and then passed without having shown anything; they wait now, and fail where they cannot decide. Test code alone.
- **Chain 80 passed its gate, and it was pushed at 15:21 on 2026-12-31 (18 commits), and released as v0.433.1.** The gate ran 32
  integration areas, the unit tests and the screens in English and German, and no check failed. The screens were looked at. The
  push run ended without a failed job, and the owner's installation runs it.
- **A test of a Bastion's anonymous requests keeps one time with Valkey, with chain 82.** Two replicas of the test ran on a
  clock of the test and Valkey on its own, so on a busy machine a counter could end before the window it counted. The test's
  clock now moves with the real one, and the bound is checked at every request (R-BAS-035). The product had no part in it.
- **The format contract's check of a reader's time gives the same answer for a file of any size, with chain 82.** A tiny file
  could be read before the time it was given had passed; now that time has passed before the read begins. Test code alone.
- **The wire test of quick setup says what the answer was, with chain 82.** It read the set before the status, so an answer that
  was no 201 ended the test without its words. Test code alone.
- **The web lint checks more, with chain 82:** the types of the interface's tests, and that no template writes a style
  attribute. A pass of the screens asked for by hand can hold every fold half open, which finds a press into a page that moves.
- **Two tests of the screens ask what they mean, with chain 81.** A test that changes the size of the window waits for the
  page's own event of it, before it judges what the page shows; and the pictures are taken with scroll bars that take their
  width, whatever the machine's setting is, as on the runner. The product had no part in either.
- **Docker Buildx is pinned at 0.39.1, with chain 81**, in place of 0.38.1, the version Homebrew installs now.
- **Chain 79 passed its gate but for one unit test, and it was pushed at 12:41 on 2026-12-31 (16 commits), and released as
  v0.433.0.** The gate ran 31 integration areas, the unit tests and the screens in English and German. The red test let a
  request join a running download and did not wait until the request held the arriving file, so the download's result could
  answer it, which is right; the tests wait for the file now. After that mend the package ran again with the race detector, and
  the whole gate did not. The cards of the Bastions, the scripts of a Debian package on a Bastion, the page **Explain a path**
  and the setup of an OCI repository were looked at. The push run ended without a failed job.
- **A render is judged before the answers its walk made up are removed, with chain 80.** A page that reads a running job again
  and again asked the server as soon as those answers were gone, and the server knows no such job. A screen that was right could
  fail by it; the product had no part in it.
- **Chain 78 passed its gate, and it was pushed at 09:07 on 2026-12-31 (14 commits), and released as v0.432.0.** The gate ran 53
  integration areas, the unit tests and the screens in English and German. One screen was red in both languages: the seed of the
  renders found a remote whose terms had been confirmed before migration 00408 and recorded no confirmation. The seed confirms
  them anew now, the screen was green in both languages on the same database, and the other screens were looked at. It was not
  run again on a fresh database. The push run ended without a failed job, and the owner's installation runs it.
- **Two tests wait for what they check, with chain 79.** The test of the signature gate waits until the replica holds a new
  anchor or block, within the propagation bound; the docs shot of the dashboard compares without the time of a dependency's
  check. Two jobs of runs for dependency updates were red by the timing of these tests; the product and the updates had no part
  in it. Not shown: why one probe of Valkey failed on the runner.
- **Chain 77 passed its gate, and it was pushed at 04:31 on 2026-12-31 (15 commits), and released as v0.431.1.** The gate ran 35
  integration areas, the unit tests and the screens in English and German, and no check failed. The screens of the assistant and
  of the tab **Upstream** were looked at. The push run ended without a failed job, the legs of RPM, Debian, Terraform, NuGet and
  Ansible among them, and the owner's installation runs it.
- **Chain 76 passed its gate, and it was pushed at 01:47 on 2026-12-31 (18 commits), and released as v0.431.0.** The gate ran 42
  integration areas, the unit tests and the screens in English and German, and no check failed. The signs on a Bastion's card,
  the description of a package in a list and the dialog of a share link were looked at. The run that publishes the images and
  the charts ended without a failed job. The push run ended without a failed job.
- **Chain 75 passed its gate, and it was pushed at 00:13 on 2026-12-31 (21 commits), and released as v0.430.0.** The gate ran 45
  integration areas, the unit tests and the screens in English and German, and no check failed. The screens of the audit log
  were looked at. The push run ended without a failed job.
- **Chain 74 passed its gate, and it was pushed at 21:21 on 2026-12-30 (16 commits), and released as v0.429.0.** The gate ran 25
  integration areas, the unit tests and the screens in English and German. Two checks were red. A unit test of a backup's lease
  measured with too little time; it was mended, and what was read beside it, a renewal that a missed heartbeat dropped, is
  mended with chain 75. The layout check of the screens did not know the toggle of an RPM package's script where its long name
  wraps; the page was right, and the check was mended. The screens were looked at.
- **Chain 73 passed its gate, and it was pushed at 19:12 on 2026-12-30 (20 commits).** The gate ran 36 integration areas, the
  unit tests and the screens in English and German. One area was red, `coordination`: the test of a worker that stops read the
  job it had given back after another worker may have claimed it. The product was right, and the test was mended before the
  push. The screens were looked at in both languages; five the selection had left out were rendered by hand before the push. The
  unit tests of its push run were red in two places, both in the tests; they were mended in two commits of their own
  (`ce81442511`, `24574ad1e3`), and v0.428.0 is released from them. The run was red in two render jobs too, by the layout check
  that chain 74 mends.
- **Chain 72 passed its gate, and it was pushed at 15:23 on 2026-12-30 (17 commits), and released as v0.427.0.** The gate ran 26
  integration areas, the unit tests and the screens in English and German, and no check failed. The chain's five screens were
  looked at in both languages. The push run and the run that publishes the images and the charts ended without a failed job, and
  the owner's installation runs it, its Bastions included.
- **Chain 71 passed its gate, and it was pushed at 12:45 on 2026-12-30 (15 commits), and released as v0.426.3.** The gate ran 32
  integration areas, the unit tests and the screens in English and German. It showed two faults, both mended in the chain before
  the push: with many writers at once an enqueue could end with an error, which its own change of the job queue had made more
  likely (Q-ARCH-131440), and the test harness wrote a service account's token in two steps between which the daily cleanup of
  tokens could run. The screens of the audit log were looked at. Beside an opened event the column of its target is narrow, so
  the slash of a project and its repository can stand on a line of its own at 1440 px; the next change of the audit list takes
  it. The push run and the run that publishes the images and the charts ended without a failed job, and the owner's installation
  runs it.
- **Chain 70 passed its gate, and it was pushed at 08:36 on 2026-12-30 (12 commits).** The gate ran 33 integration areas and the
  screens in English and German, and no check failed. Its selection of the screens had left out the one the chain changes, the
  page of a file with a malware mark; that screen was rendered by hand in both languages before the push, at every width and in
  both colour schemes, without a finding of the layout, and looked at. Why the selection (`web/scripts/render-selection.mjs`)
  left it out is still to be read. v0.426.2 is released from it. **One integration test of its run is red:**
  `TestR_HF_011_AFileOf49GB`, in the case `admitted_on_a_spool_of_1_GiB` of the area `huggingfaceremote`, whose download ended
  without a byte. Its other 48 jobs passed, and so did the run that publishes the images and the charts. Chain 71 mends it: an
  answer that has begun hands its client the first bytes before it is cut (R-REPO-026), and the test passed in chain 71's run.
- **Chain 69 passed its gate but for two integration tests, whose own bounds were too narrow, and it was pushed on 2026-12-30 (5
  commits), and Semantic Release brought v0.426.1.** One test, in the area `postgres`, gave a question less time for an open
  connection than a new connection needs; the other, in the area `virtual`, gave the second run of a change beside a silent
  remote member too little of its handler's bound. Each cause was shown by a delay put in on purpose, and the mended test passes
  under the same delay. The mend is a `test:` commit of the chain and changes test code alone. The screens in English and German
  were rendered, none failed and no finding of the layout; the page of a cached CRAN version and the stage **Index** of a Conda
  remote's connection test were looked at. The push run and the run that publishes the images and the charts ended without a
  failed job, and the owner's installation runs it.
- **Chain 68 passed its gate, and it was pushed on 2026-12-30 (6 commits), and Semantic Release brought v0.426.0.** Its push run
  and the run that publishes the images and the charts ended without a failed job, the leg `oci` with Podman through a mirror
  with a path among them; the owner's installation ran it. Looked at in both languages: the page of an RPM package with its
  scripts and without, the page of a Debian package with its maintainer scripts, and the signature settings with a public
  Sigstore root that is held after a restore. Still to see: the leg `alerts` of the next nightly, which shows the other test of
  GAP-64a.
- **Chain 67 passed its gate, and it was pushed at 23:31 on 2026-12-29 (7 commits).** The gate ran 14 integration areas and the
  screens in English and German; none failed, and there was no finding of the layout. The render passes ran again after the
  first ended before a screen: their seed gives a remote another upstream address, which asks for a confirmation since this
  chain, and the seed now confirms as the web's dialog does. The three states of that dialog the chain changed were looked at in
  both languages. Its push run ended with two red jobs. The job that builds the image lost its connection to the package
  registry, in a step that holds nothing of the chain; it was started again once, alone, and passed. Released as v0.425.1, and
  every other job ended green. The other was `TestR_DEB_010_AStoppedBuildLeavesThePreviousGeneration` (area `deblocal`): its
  helper counted reads of the index's state without a pause, and after a failed build the wait answers a failed suite at once,
  by its rule
  ([Q-API-28600](../spec/api-and-ui.md#q-api-28600--a-wait-for-an-index-ends-when-its-build-failed-and-none-is-due)). The helper
  now pauses and asks again until a time of its own has passed. That mend is test code alone and landed on its own, before chain
  68: its run ended without a failed job, and it is released as v0.425.2.
- **Chain 66 passed its gate at 20:52 on 2026-12-29, and it was pushed at 21:02 (7 commits), and Semantic Release brought
  v0.425.0.** Its push run and the run that publishes the images and the charts ended without a failed job, and the owner's
  installation ran it at 21:49. The gate ran 32 integration areas and the screens in English and German, none failed and no
  finding of the layout. The screens the chain changed were looked at in both languages.

- **Chain 65 passed its gate, and it was pushed at 16:06 on 2026-12-29 (6 commits), and Semantic Release brought v0.424.1.** Its
  push run and the run that publishes the images and the charts ended without a failed job, and the owner's installation ran it
  at 16:43. The gate ran eleven integration areas and the screens in English and German, none failed and no finding of the
  layout. Looked at: the badge of a blocked and of an expired signature on a version's page, the same reason on the tab
  **Files**, the side bar of the admin area, and a signed OCI repository.

- **Chain 64 passed its gate, and it was pushed at 13:18 on 2026-12-29 (10 commits), and Semantic Release brought v0.424.0.**
  Its push run and the run that publishes the images and the charts ended without a failed job, and the owner's installation ran
  it at 14:14. The gate ran thirteen integration areas and the screens in English and German, none failed and no finding of the
  layout. Looked at: the pages of a Conda package and of its version, with the menu of its files and a file that is not checked,
  and the copy dialog of an npm version. The Conda copy dialog and its refusals stand in no screen of the render check.

- **Chain 63 passed its gate, and it was pushed at 11:58 on 2026-12-29 (19 commits), and Semantic Release brought v0.423.1.**
  The run that publishes the images and the charts ended without a failed job, and the owner's installation ran it at 12:53. No
  job of its push run had failed when it was read then; the job that collects the coverage evidence was still running. The gate
  ran twelve integration areas and the screens in English and German, none failed and no finding of the layout. Looked at: the
  trash can with a refused restore, the download limits, the confirmation of the malware check, the storage settings near a full
  store, a group with external members and the setup page of a local Alpine repository.

- **Chain 62 passed its gate, and it was pushed at 08:27 on 2026-12-29 (16 commits), and Semantic Release brought v0.423.0.**
  Its push run and the run that publishes the images and the charts ended without a failed job, and the owner's installation ran
  it at 09:34. The gate ran 35 integration areas and the screens in English and German, none failed and no finding of the
  layout. Looked at: the preview of a new exposure rule where one kind of member shows the name and where it hides it.

- **Chain 61's gate was green, and it was pushed at 03:56 on 2026-12-29 (8 commits), and Semantic Release brought v0.422.0.**
  Its push run and the run that publishes the images and the charts ended without a failed job, and the owner's installation ran
  it at 04:38. Every step of the gate was ok, 14 integration areas among them. The chain changes no screen, so the gate made the
  pictures of the manual's site alone, in English, none failed and no finding of the layout.

- **Chain 60's gate was green, and it was pushed at 01:19 on 2026-12-29 (6 commits), and Semantic Release brought v0.421.0.**
  Its push run and the run that publishes the images and the charts ended without a failed job, the layout checks included, and
  the owner's installation ran it at 02:03. Every step of the gate was ok, 16 integration areas among them, 94 screens in
  English and 55 in German, none failed and no finding of the layout. Looked at: the contact address in the general settings, an
  entry it refuses, and the hint on the page of a registry that asks for one.

- **Chain 59's gate was green, and it was pushed at 22:23 on 2026-12-28 (9 commits), and Semantic Release brought v0.420.0.**
  Its push run and the run that publishes the images and the charts ended without a failed job, and the owner's installation ran
  it at 23:05. Every step of the gate was ok, 19 integration areas among them, 155 screens in English and 47 in German, none
  failed and no finding of the layout. Looked at: a mirror's settings with **Versions left out**, the details of a Maven version
  that moved, a RubyGems repository on a host that takes no upload with the hosts that do, and the connection test of a new
  Conda remote that failed at its eighth stage.

- **Chain 58's gate was green, and it was pushed at 20:13 on 2026-12-28 (5 commits), and Semantic Release brought v0.419.0 at
  20:33.** The run that publishes the images and the charts ended without a failed job, and the owner's installation ran it at
  20:55. Every step of the gate was ok, 20 integration areas among them, 175 screens in English and 46 in German, none failed
  and no finding of the layout. Looked at: the list **Upstream registries**, the creation form of a generic remote with its two
  well-known registries, and the files of a layer on a model's page. In the push run every job passed or was skipped but one,
  **UI layout checks (screens, part 2 of 6)**: on the creation form of a Debian remote the check `press-moved` named a press
  into a box that was still opening. The check is right: the walk through that form presses before the form stands still. The
  chain did not touch that form or its walk. SRF-DEBTESTSETTLE-1 mended the walk and landed with chain 60. The npm cache was
  restored in its own step in every job that has it (SRF-NODESETUPHANG-1); the cache was not slow in this run, so the bound of
  that step has not been seen at work.

- **Chain 57's gate was green, and it was pushed at 18:36 on 2026-12-28 (9 commits), and Semantic Release brought v0.418.0 at
  18:58.** Its push run and the run that publishes the images and the charts ended without a failed job, and the owner's
  installation ran it at 19:17. The gate ran from 17:12:47 to 18:35:49: every step was ok, 25 integration areas among them, 132
  screens in English and 47 in German, none failed and no finding of the layout. Looked at: the projects with the filter by
  visibility, the properties of a folder in its details, and the owners of a package with twelve principals.

- **Chain 56's gate was green, and it was pushed at 16:21 on 2026-12-28 (9 commits), and Semantic Release brought v0.417.0 at
  16:42.** The run that publishes the images and the charts ended without a failed or cancelled job, and the owner's
  installation ran it at 17:07. Its push run ended with one failed job, "UI layout checks (fixtures and dialog states)", which
  gates no release: in the step that sets up Node.js the restore of the npm cache stood still and was given up, the step then
  ended at its bound, and no test of the job ran. Why the download slowed was not read. SRF-NODESETUPHANG-1 of chain 58 restores
  that cache in a step of its own, which has a bound and cannot end the job (Q-ARCH-72460); it is on `main` since chain 58's
  push. The gate ran from 15:08:08 to 16:20:20: every step was ok, 25 integration areas among them, 172 screens in English and
  48 in German, none failed and no finding of the layout. Looked at: the images on a Helm chart's page, the tags of an image
  filtered by a tag, a signature check that failed, and a collection's changelog.

- **Chain 55's gate was green, it was pushed at 14:20 on 2026-12-28 (9 commits), and Semantic Release brought v0.416.0 at 14:42.**
  The run that publishes the images and the charts ended without a failed or cancelled job, and the owner's installation ran it
  at 15:08. Its push run ended with one failed job, a part of the UI's layout checks, which gates no release. The walk of a
  Debian version's page opened one maintainer script after another without waiting, so a press could fall on a toggle that the
  script above still moved. The page is right, and chain 55 did not touch it. SRF-DEBSCRIPTSPRESS-1 lets the walk wait before
  each script (Q-UI-51540); it is on `main` since chain 57's push. The gate ran from 12:49:06 to 14:20:03: every step was ok, 25
  integration areas among them, 167 screens in English and 49 in German, none failed and no finding of the layout. Looked at:
  the members of a project with the filter field, and a package's owners. The version page of a remote RPM repository has no
  screen of its own in the renders; it was rendered and looked at when it was built.

- **Chain 54's gate was green, and it was pushed at 12:44 on 2026-12-28 (7 commits).** The gate ran from 11:14:25 to 12:01:36:
  every step was ok, 11 integration areas among them, 11 screens in English and 3 in German, none failed and no finding of the
  layout. Looked at: the notice that a pipeline manages the installation's theme. Its push run and the run that publishes the
  images and the charts ended without a failed or cancelled job. Semantic Release brought **v0.415.3** at 13:08, and the owner's
  installation ran it at 13:49.

- **Chain 53 was pushed at 11:40 on 2026-12-28 (8 commits), and Semantic Release brought v0.415.2 at 12:04.** Its push run
  (52277796147) and the run that publishes the images and the charts (52281383380) ended without a failed or cancelled job, and
  the owner's installation ran it at 12:38. Its gate ran from 09:17:26 to 10:29:57: every step was ok but the integration tests,
  where 20 of 21 areas passed and `apklocal` did not; that area ran a second time, alone on the same commit, and was ok. The
  cause is not that chain's: a signing key was made inside the request, which SRF-KEYGENLOCK-1 changes with chain 54. 178
  screens in English and 43 in German, none failed and no finding of the layout. Looked at: the dialog of a file's links, in
  both languages.

- **Chain 52's gate was green, and it was pushed at 09:03 on 2026-12-28 (11 commits).** The gate ran from 07:08:46 to 08:53:52:
  18 of its 19 steps were ok, 33 integration areas among them, 175 screens in English and 46 in German, none failed and no
  finding of the layout. The area `tfprovider` had ended at once, because the checkout did not have the pinned Terraform CLI
  (SRF-GATETERRAFORM-1); with the CLI in place it ran alone on the same commit and was ok in 58 s. Looked at, rendered by hand
  in both languages: the notice of a page whose repositories cannot be read. In its push run (52253119367) the job "Code
  Linting" was ended by its own time bound while the runners were shared (SRF-LINTBOUND-1); the linter found nothing, and the
  gate's own run of it on the same commit was green. Semantic Release needs that job and was skipped. No other job failed. The
  job was run again once and was green, and Semantic Release brought **v0.415.1**. The run that publishes the images and the
  charts (52275955509) ended without a failed or cancelled job, and the owner's installation ran it at 11:42. Chain 55 mends
  both, the missing CLI and the job's bound.

- **Chain 51's gate was green, and it was pushed at 07:08 on 2026-12-28 (9 commits).** The gate ran from 05:39:19 to 06:50:32:
  all 19 steps were ok, 26 integration areas among them, 170 screens in English and 51 in German, none failed and no finding of
  the layout. Looked at, in both languages, some of them rendered by hand after the gate: a signature past its signer's end date
  and the sentences of the refusals, the panel **Badge**, a package's page on a Bastion, the setup of an RPM remote and its
  settings with the list of folders, the details of an Alpine package per architecture and the setup of an OpenWrt feed. One
  render showed a layout finding the chain had not brought: at 1024 px the list of a Debian remote's suites stands as cards in
  German (SRF-DEBEOLHEADER-1), and no check had shown it (SRF-RENDERSELECTDE-1). Its push run (52236996041) and the run that
  publishes the images and the charts (52239846343) ended without a failed or cancelled job. Semantic Release brought
  **v0.415.0**, and the owner's installation ran it at 07:49.

- **Chain 50's second gate was green, and it was pushed on 2026-12-28 (17 commits).** The gate ran from 03:36:53 to 05:21:57 on
  2026-12-28: every step was ok, 56 integration areas among them, 175 screens in English and 46 in German, none failed and no
  finding of the layout. The first gate had been red in one area, `ocilocal`, for a fault the chain had brought: a change of a
  remote whose stored row holds no remote section ended with a server error, since the starting ceiling was read from that
  section. Quader's own writes always store it; only a row written straight into the database lacks it. Such a remote starts
  with no ceiling now ([R-LIM-015](../spec/usage-and-limits.md#r-lim-015--the-ceilings-of-a-remote-repository)); the mend is
  part of GAP-46's second commit. Looked at, in both languages: the list of trust anchors with the state of each set, a
  project's anchors, and the indexes of a virtual Debian repository with the sentences of a failed build. The screens the gate
  does not render (the page and the documentation of an Ansible role, a Cargo and a Composer version, an OCI remote's settings)
  were rendered by hand. Its push run (52225064912) ended without a failed or cancelled job; both shards that were red on chain
  49's run were green on it. Semantic Release brought **v0.414.0**, and the run that publishes the images and the charts
  (52227807844) ended without a failed or cancelled job too. The owner's installation ran it at 06:24.

- **Chain 49's gate was green, and it was pushed at 00:06 on 2026-12-28 (22 commits).** The gate ran on the new tip from
  22:27:53 to 23:58:07 on 2026-12-27: every step was ok, 38 integration areas among them, 177 screens in English and 44 in
  German, none failed and no finding of the layout. Looked at, in both languages, both schemes, wide and narrow: the section
  **Used by** of a chart's version page, a cleanup run with the versions it kept and why, a cleanup rule for Conan's revisions
  and its form, and the list of packages filtered by what depends on a chart, which was rendered by hand after the gate. No
  render key shows the cleanup run's reason for a Bastion's lost count, the licence line of a RustSec advisory, and the trash
  can's cause and the copy's note of Conan; unit and integration tests cover them. Its push run (52185686074) ended with 52 jobs
  passed, 20 skipped and two red, which gate no release; chain 50 mended both. `integration (shard c)`, the area
  `rubygemsremote`: the test's fault alone. It counted the requests to an index host beside an index build that the case before
  had queued; it waits for that build now (SRF-GEMSINDEXWAIT-1). `integration (shard b)`, the area `files`: a fault of the
  product. A flush of the download counts that came while the buffer's own loop was writing its batch returned without waiting
  for it, and at a stop the batch of that moment could be lost, against
  [R-STOR-015](../spec/storage.md#r-stor-015--download-statistics); a flush waits now, in the buffer of the repositories' last
  activity too (SRF-FLUSHORDER-1,
  [Q-STOR-43600](../spec/storage.md#q-stor-43600--a-flush-of-a-buffer-waits-for-the-batch-its-loop-is-writing)). Semantic
  Release brought **v0.413.0**, and the run that publishes the images and the charts ended green. His installation runs it (read
  at 00:53).

- **Chain 48's second gate was green, and it was pushed at 21:46:15 on 2026-12-27 (11 commits).** The gate ran on the new tip
  from 20:55:30 to 21:34:10: the unit tests in 659 s, the chart's in 39 s, the integration area `conventions` in 14 s, 169
  screens in English and 52 in German, none failed, no finding of the layout and no host outside the machine asked. These were
  the first passes over every screen with the mended seed. The 39 integration areas had passed in the first run on the same
  product code. The chain's own screens were rendered by hand after the gate, 27 in English and 22 in German, none failed and no
  finding. Looked at: a Debian version's details and a Debian remote's settings with the end of life of the suites, the malware
  settings with the scanners' replicas, the upstream tab of an RPM and of an Alpine remote with another root, a lookup that left
  a failed folder out, and the system status, in both languages, both schemes, wide and narrow. Its push run (52169099069) ended
  green: 54 jobs passed, 20 were skipped and none failed. Semantic Release brought **v0.412.0**, and the run that publishes the
  images and the charts (52171780279) ended green. His installation runs it (read at 22:53).

- **Chain 48's first gate was red at both render passes, by the seed of the render check and not by a screen** (2026-12-27). The
  gate ran from 18:33:32 to 20:22:32: every check up to and including the integration run was green, the unit tests in 869 s and
  the 39 integration areas in 3,816 s. Both passes, 169 screens in English and 52 in German, showed no failed screen; the
  harness failed them because the server had tried to call a host outside the machine
  ([Q-UI-2149](../spec/api-and-ui.md#q-ui-2149--no-render-reaches-the-internet-and-a-pass-whose-quader-asked-a-host-outside-the-machine-fails)).
  The seed puts the remote of rubygems.org online. Since GAP-59 that change builds the index of the virtual repository above it
  at once, and the build asked the remote's upstream for its versions file. The egress guard of the render profile refused the
  connection, so no request left the machine; the name was resolved. The product does what GAP-59 built. SRF-RENDERSEEDEGRESS-1,
  landed with this chain, lets the remote store the versions of the installation's own local repository before it goes online,
  and a second pass on the same database puts a public remote offline before any other change. Shown by its builder: the pass
  over the RubyGems screens was red before the change by the same refusal, and green after it in English and in German; a pass
  over every screen was not run. The gate ran again on the new tip, green (the item above). Left from it:
  SRF-GEMSBUILDTRIGGER-1.

- **Chain 47's second gate was green, and it was pushed at 18:32:58 on 2026-12-27 (9 commits).** The gate ran on the new tip
  from 17:46:19 to 18:32:31: the unit tests in 745 s, the integration area `proxy` in 208 s, with the test that had been red,
  177 screens in English and 44 in German, none failed and no finding of the layout. The other 39 areas had passed in the first
  run on the same product code. Its push run (52145705598) ended green: 48 jobs passed, 23 were skipped and none failed.
  Semantic Release brought **v0.411.0** at 18:55, which carries chain 46's commits too, and the run that publishes the images
  and the charts (52148328717) ended without a failed job. His installation runs it (read at 19:14).

- **Chain 47's first gate was red at one integration test, and the test was at fault** (2026-12-27). The gate ran from 15:44:58
  to 17:24:52: the unit tests in 941 s, the web's in 132 s, the chart's in 44 s, 177 screens in English and 44 in German, none
  failed and no finding of the layout; 39 of 40 integration areas passed in a run of 3,284 s. In the area `proxy`,
  `TestR_REPO_040_TheUpstreamBoundHoldsWhileEveryCommitIsHeld` got a `503` for one request in the case of a replica limit of 3.
  The test's twenty requests leave the fetch queue one at a time there
  ([Q-REPO-496](../spec/repositories-and-proxy.md#q-repo-496--a-repositorys-share-of-a-replicas-fetch-slots-is-capped-at-a-quarter-of-them)),
  and each waits no longer than the queue's own timeout (`proxy.queue_timeout_seconds`, 10 by default), so on a slow machine the
  last ones are refused, as the setting says. Shown by a run with a slowed upstream: the old test is red with the queue's
  refusal, the new one green. That the gate's `503` was this one is not proven, because the gate's log names only the status.
  SRF-SLOTSCOMMIT503-1, landed with chain 47, gives the test's replicas a longer timeout and reports a refused request with its
  answer. The product did not change, and neither SRF-FETCHSLOTSHARE-1 nor SRF-CUTREJOIN-1 has a part in it. The chain's own
  screens were rendered by hand after the gate, 10 in English and 10 in German, none failed and no finding. Looked at: a
  RubyGems remote's settings with the connection test and its stage **Index**, in German, light, wide; and a gem's versions with
  their platforms and a withdrawn one, in English, dark, wide. The gate ran again on the new tip, green (the item above). Left
  from it: SRF-SLOTQUEUEORDER-1; SRF-PROXYTESTCLOCKS-1 lands with chain 49 in SRF-TESTWAITS-1.

- **Chain 46's gate was green, and it was pushed at 13:50 on 2026-12-27 (7 commits).** The gate ran from 12:28:13 to 13:41:33:
  the unit tests in 794 s, the web's in 132 s, the chart's in 35 s, 37 integration areas in 1,879 s, those of all 22 remotes
  among them, 161 screens in English and 50 in German, none failed and no finding of the layout. The chain's own screens were
  rendered by hand after it, 10 in English and 9 in German, none failed and no finding. Looked at: the copy dialog's dry run for
  a PyPI release with a stale project page, in German, light, at 390 px; and a Terraform remote's settings with stored source
  keys and the three lists, in English, dark, at 1440 px. **Its push run (52111136513) ended red at 14:31, and nothing was
  released:** 35 jobs passed, 33 were skipped, Semantic Release among them, and 2 failed. `unit tests` failed at
  `TestR_REPO_041_ARefusalThatMayPassIsAskedAgainOnce`, in the case of a transfer damaged once, and the test is right. When
  Quader refuses a file whose answer to the client has begun, it cuts that answer. The client could ask again before the failed
  fetch was put away; its request then joined that fetch and got its failure, and the upstream was not asked again. For the
  first client of a whole file this is new with SRF-FIRSTCLIENTPACE-1; for a further client and for a part of a file it is
  older. No wrong byte was delivered or stored, and the request after that one worked. SRF-CUTREJOIN-1 mends it, landed with
  chain 47: the cut reaches the client when the fetch has ended. Its test, red before and green after, holds the moment open and
  shows that the second request had joined the old fetch. `image (host architecture, no push)` failed at a connection the npm
  registry's side or the network had reset during the image build's `npm ci`, which is no fault of the code or of a test; the
  build had no retry of its own for it then; chain 72 brings one (SRF-IMAGENPMRETRY-1). The run was not started again: it would
  have released a known defect or failed by chance. Chain 47's push ran both jobs anew, both green, and v0.411.0 carries both
  chains; chain 46 has no version of its own.
- **A second test of chain 46 could fail by chance** (2026-12-27):
  `TestR_REPO_025_ATransferItsOwnClientSlowedIsNoFailureOfTheUpstream`, in the case where the upstream took most of the time.
  The test's upstream moved the test's clock while the fetch could still be timing a write to its client, so the upstream's time
  counted as the client's. SRF-SLOWCLIENTCLOCK-1, landed with chain 47, lets the upstream wait until every write has been timed.
  **What follows:** both tests depended on the order of goroutines, and the gate's one `make test` had passed both. A test with
  a clock of its own, or one that asks again after a cut, is run under more than one order, and its builder says under which
  ([rules.md](rules.md#builders-and-briefs)).

- **Chain 45's gate was green, and it was pushed at 11:32 on 2026-12-27 (11 commits).** The gate ran from 10:04:16 to 11:20:35:
  the unit tests in 865 s, the web's in 146 s, the chart's in 44 s, 19 integration areas in 1,952 s, 174 screens in English and
  47 in German, none failed and no finding of the layout. Migration 00378 ran there against a database. The chain's own screens
  were rendered by hand after it, 47 in English and 43 in German, none failed and no finding. Looked at: the malware details of
  a large GGUF file, in German, dark, at 390 px; the trash can with a restore that was not taken, in English, light, at 1440 px;
  and the copy dialog's report of Go modules no checksum database verified, in German, light, at 390 px. Semantic Release
  brought **v0.410.1** at 11:52, and the run that publishes the images and the charts (52097595568) ended green; it upgraded on
  his installation, where migration 00378 ran (read at 12:24). Its push run (52095439588) ended green as well, and no job
  failed.

- **Chain 44's gate was green, and it was pushed at 09:06:07 on 2026-12-27 (10 commits).** The gate ran from 07:12:03 to
  08:54:27: the unit tests in 726 s, the web's in 125 s, 26 integration areas in 3,605 s, 169 screens in English and 52 in
  German, none failed and no finding of the layout. Migration 00377 ran there against a database. The chain's own screens were
  rendered by hand after it, 31 in English and 21 in German, none failed and no finding. Looked at, in German: the
  authentication settings with two security keys, dark, at 390 px; the page after a session the system ended; and the details of
  an issued CI token at 390 px. Its push run (52079061251) ended green, chain 44 came out as **v0.410.0** at 09:29, and the run
  that publishes the images and the charts (52081460069) ended green too.

- **Two packages of chain 45 were shown in the pipeline before they landed** (2026-12-27). A change of the development profile
  or of a workflow cannot be run whole on the development machine, which pulls no image, so the nightly workflow was dispatched
  on each package's own branch ([Dispatching a branch](../developer/releasing.md#dispatching-a-branch)). GAP-38 (run
  52068489918): the sets `backup`, `bastion`, `bastion-long` and `upgrade` passed with a login per role. GAP-65 (run
  52077134035): the new job fuzzed its share of the targets in 13 min 57 s, and every one passed. **The first run also showed
  that `e2e (upgrade-release)` is red on `main` since 2026-12-09:** the test asks for at least one background migration, and the
  binary declares none since that day. The upgrade itself passed there: from v0.409.1, under load. The leg runs only on a
  dispatch that names it, so nobody had seen it. SRF-UPGRADERELEASETEST-1 mended the test, landed with chain 46, and the set is
  green again: on its branch it passed whole (run 52079283158: the upgrade from v0.409.1 and the rollback). That branch run ran
  beside the push run of `main`, which is another workflow. That one runs beside a nightly of `main` was seen later that day:
  SRF-FETCHSLOTSHARE-1 was shown the same way before it landed with chain 47 (run 52100094756 of the set `npm` on its branch,
  12:14 to 12:44, green), while the scheduled run 52084691232 had jobs in progress.

- **Chain 43's gate was green, and it was pushed at 06:24:58 on 2026-12-27 (7 commits).** The gate ran from 04:51:55 to
  06:09:58: the unit tests in 690 s, the web's in 131 s, 25 integration areas in 2,063 s, 176 screens in English and 45 in
  German, none failed and no finding of the layout. Migration 00376 ran there against a database. The chain's own screens were
  rendered by hand after it, 45 in English and 32 in German, none failed and no finding. Looked at, in German: the search
  field's similar names, dark, at 390 px; and the report of a copy with the note under a Go version, dark. Semantic Release
  brought **v0.409.1** at 06:46, and the run that publishes the images and the charts (52064639375) ended green; it upgraded on
  his installation, where migration 00376 ran (read at 07:06). Its push run (52062526859) ended green as well: 46 jobs passed,
  24 were skipped and none failed.

- **Chain 42's gate was green, and it was pushed at 04:12:44 on 2026-12-27 (7 commits).** The gate ran from 02:45:00 to
  03:29:26: the unit tests in 683 s, the web's in 164 s, 89 screens in English and 46 in German, none failed and no finding of
  the layout. Its integration step had been given the areas in a wrong form and ran no test; it was run by itself on the same
  commit with the gate's command from 03:29:40 to 04:05:52, 17 areas in 2,172 s, none failed. The chain's own screens were
  rendered by hand after it, 7 in English and 5 in German, none failed and no finding. Looked at: the connection test of a new
  Debian remote with the failed stage of the signature, dark and in German; the settings of a Debian remote with the note and
  the setting for expired releases, at 390 px; and a Debian virtual repository's settings with its indexes, dark and in German.
  Semantic Release brought **v0.409.0** at 04:36, and the run that publishes the images and the charts (52051510067) ended
  green; it upgraded on his installation (read at 04:52). Its push run (52049056706) ended green as well: 45 jobs passed, 25
  were skipped and none failed.

- **Chain 41's gate was green, and it was pushed at 02:14:09 on 2026-12-27 (9 commits).** The gate ran from 00:58:09 to
  02:03:16: the unit tests in 770 s, the web's in 105 s, 19 integration areas in 1,311 s, 173 screens in English and 47 in
  German, none failed and no finding of the layout. Migration 00375 ran there against a database. The chain's own screens were
  rendered by hand after it, 30 in English and 27 in German, none failed and no finding. Looked at: an opened find of the
  malware list, dark, with the sentence of the later check; the page of a file with a find, in German, whose later check could
  not check the file; and the details of a file's mark at 390 px. Semantic Release brought **v0.408.1** at 02:35, and the run
  that publishes the images and the charts (52038700311) ended green; it upgraded on his installation (read at 02:53). Its push
  run (52036584138) ended green as well: 49 jobs passed, 22 were skipped and none failed.

- **Chain 40's gate was green, and it was pushed at 00:17:40 on 2026-12-27 (14 commits).** The gate ran from 22:39:28 to
  00:04:38: the unit tests in 846 s, the web's in 141 s, 26 integration areas in 2,541 s, 148 screens in English and 48 in
  German, none failed and no finding of the layout. Migration 00374 ran there against a database. The screens its selection had
  left out were rendered by hand after it, 45 in English and 34 in German, none failed and no finding. Looked at: a new Open VSX
  remote whose connection test stops at the stage "Signing key", that remote's settings, dark and in German, and its advanced
  settings at 390 px, the search results in German, and the search of the roles at 390 px. Semantic Release brought **v0.408.0**
  at 00:36:28, and the run that publishes the images and the charts (52025885540) ended green; it upgraded on his installation,
  where migration 00374 ran (read at 00:53). Its push run (52023751832) ended green as well: 50 jobs passed, 22 were skipped and
  none failed.

- **Chain 39's gate was green, and it was pushed at 21:35:05 on 2026-12-26 (17 commits).** The gate ran from 20:09 to 21:23: the
  unit tests in 786 s, the web's in 117 s, 29 integration areas in 1,822 s, 132 screens in English and 45 in German, none failed
  and no finding of the layout. Migration 00373 ran there against a database. The screens its selection had left out were
  rendered by hand after it, 24 in English and 18 in German, none failed and no finding. Three states have no render: the CRAN
  page's "Not verified: files without a signature", the event "Token rejected" of a deleted Bastion's token, and the new
  sentence of the dialog that cuts a picture; for them the builders' own pictures were looked at. Its push run (52005040656)
  ended green, with 59 jobs passed and 17 skipped (read at 22:19): `unit tests` and `e2e (bastion)`, red for chain 38, passed,
  so the mended tests hold in CI. Semantic Release brought **v0.407.0** at 21:56:06, the first version that holds chains 38
  and 39. The run that publishes the images and the charts (52007466765) ended green too. The Bastion's chart, which asks for a
  signing key since GAP-4a, upgraded on his installation (read at 22:19).

- **Chain 39 mended a third test of the same kind as chain 38's two** (SRF-TAKEOVERTEST-1).
  `TestR_REPO_078_AHeldClientWaitsForABackgroundFetchAsLongAsItMoves` had failed once beside other work: the upstream was asked
  3 times, not 2. The cause was shown: the test's store never found an entry, so a client that looked after the second fetch had
  ended led a third. Made late on purpose, it failed with exactly that line. Now the store of the test commits once one client
  leads the new fetch and the other has joined it. The product stores its entry before a fetch ends (read), and nothing in it
  changed.

- **Chain 38's gate was green, and it was pushed at 18:49:51 on 2026-12-26 (7 commits).** The gate ran from 17:35 to 18:49: the
  unit tests in 726 s, the web's in 121 s, 26 integration packages in 1,902 s, 173 screens in English and 48 in German, none
  failed and no finding of the layout. Migration 00372 ran there against a database. No screen was rendered by hand after it,
  since the chain changed no template, style or seed of one. The Bastion of the render profile signs now, and its nine pictures
  in the gate were made with it; one was looked at.

- **Chain 38's push run (51985208020) ended with two red jobs, so Semantic Release was skipped and no version came of it.** 45
  jobs passed and 25 were skipped (read at 19:28). `main` holds the chain, and the owner's installation stayed on v0.406.0;
  v0.407.0 brought the chain with the next push. Both faults were the tests', and chain 39 mended them. `unit tests`:
  `TestR_LIM_006_AReaderOfAnArrivingFilePaysItsOwnBytes` (SRF-RANGEWAIT-1) let the upstream go on without waiting for its second
  reader. A reader that runs only after the fetch has ended fetches the file itself and pays for it. Made late on purpose, it
  failed with exactly the line of the run; that the runner was that slow is derived. The product books it right (read). `e2e
  (bastion)`: `TestBastion_R_BAS_049_ChartRender` renders the Bastion's chart with its required values, and its list did not
  name the signing key, which GAP-4a had made one. The cluster's own Bastion was installed with its key, and the other tests of
  the set passed. The test needs the cluster, so no local check had seen it; every other render and install in the repository
  names the key (read).

- **Chain 37's gate was green, and it was pushed at 16:56:19 on 2026-12-26 (10 commits).** The gate ran from 15:32 to 16:40: the
  unit tests in 708 s, the web's in 122 s, 28 integration packages in 1,517 s, 175 screens in English and 46 in German, none
  failed and no finding of the layout. The screens the chain changed were rendered by hand after it, 46 in English and 36 in
  German, none failed and no finding. Semantic Release published v0.406.0 at 17:17. The push run (51971510487) ended green, with
  56 jobs passed, 19 skipped and none failed, and the release run (51973900693) passed in all five jobs. At 17:41 the owner's
  installation ran it.

- **Chain 36's push (run 51957320416, 2026-12-26, 14:54):** 52 jobs passed, 21 were skipped, none was red. `integration (shard
  a)`, red on chain 35's push, passed, still with the old form of the test on a slow Valkey. Semantic Release published
  v0.405.0, and its release run (51959482863) passed in all five jobs.

- **Chain 36 was held after a green gate, for one German page (2026-12-26).** Its gate ended green at 13:43. The render pass had
  not picked every screen the chain changed, so the development agent rendered the rest by hand: the page of an image stood as
  cards at a width of 1,024 px in German, where a table belongs. The cause was SRF-SHATAGS-1: a long branch tag now leads its
  row, and its cell got a least width of 24 characters, so the table needed 725 px and had 697. With 14 characters it needs 633
  px, or 693 with the column Repositories. The fix went into that commit before the push. On the new tip ran the checks of the
  generated files and of the web interface, its unit and layout tests, the manual's and the architecture tests, the coverage,
  and the renders of every package, deprecation and image cleanup screen (345 English and 273 German, none failed, no finding of
  the layout). `make test`, `make lint` and the integration areas did not run again, since no Go file had changed. Not verified
  by a run: that the column was narrower before for this reason. **Why the gate did not see it:** its selection of screens
  reached the page and cut it for time, about 299 minutes of rendering against a budget of 20 (SRF-RENDERSELECT-1). The push
  followed at 14:54.

- **Chain 35's push (run 51932989127, 2026-12-26, 11:12, 16 commits)** ended with 48 jobs passed, 24 skipped and one red,
  `integration (shard a)` (below). `e2e (vuln)`, `e2e (huggingface)` and `e2e (ansible)` are green; the last one built the
  images of the Ansible clients by hash, which no local run had shown. The release run of v0.404.0 (51935541946) ended without a
  failed job; the red job did not hold it. The scheduled run of all legs on chain 34's commit (51923755664) ended with 85 jobs
  passed and one red, for V-4 alone ("The nightly run" in [section 1](#1--next-in-this-order)).

- **The red job of chain 35's push was a test that timed a starved process; the client keeps its bound.**
  `TestR_HA_057_SlowValkeyBoundsEachRequest` measured 9,094 requests of three commands: the longest command took 689.8 ms at
  `command_timeout` 500 ms, 39.8 ms past the test's slack of 150 ms, and the longest request 1.19 s. SRF-VALKEYBOUND-2 (chain
  37) looked for the cause
  ([Q-HA-12860](../spec/ha-and-helm.md#q-ha-12860--a-call-under-a-slow-valkey-is-held-to-command_timeout-by-the-time-the-process-ran)).
  The roads in the client on which a command could wait past its timeout are closed since Q-HA-569; what is left is a timer that
  fires late, or a caller that is woken late, because the process gets no CPU. Measured, 20 runs each: on the host as it was,
  with two CPUs, and beside 20 busy loops no command passed 650 ms (the longest 519.8 ms); in a container with 40 ms of CPU a
  second 10 of 20 runs passed it (the longest 959.9 ms), and beside a process with 256 times its weight one of 20. With the
  bound of Q-HA-569 taken out, 3 of 40 runs passed it, since the client's library then held the command 500 ms more. **Not
  proven:** the run in CI recorded no instants inside the client, so that a stall caused its 689.8 ms is concluded from the
  measurements and the code. The test now holds a command to the same 650 ms, counted over the time its process ran, and logs
  the clock's time and the longest stall beside it.

- **A builder's render run installed the web packages from the public npm registry (2026-12-26).** It ran `npm ci` in the
  builder's own worktree: 570 packages, by the lock file, so the locked versions. The brief set `UI_NO_INSTALL=1`, but the
  package was built on a commit before chain 35, where nothing reads that variable, and the cloned packages looked older than
  the lock file. The main checkout's packages were not touched. Since then a package is built on chain 35 or later, where the
  variable stops an install.

- **Chain 35's gate had one red render, and the host was the cause (2026-12-26).** Of 177 screens of the English pass one
  failed: at a width of 1024 px the tab Signatures of a version did not show its state within 15 seconds. The backend's log
  shows why: from 09:46 to 09:48 UTC every endpoint was slow, 40 to 50 requests a minute took more than two seconds, the two
  reads of that page took 9.4 and 5.1 seconds, and in the same minutes Valkey was reported degraded, a readiness check failed
  and a lease was lost; the same page at 1440 px had answered within 0.3 seconds 30 seconds earlier. Three builders and a
  deciding agent worked beside the gate, at a load of about 50 on 20 cores. The screen was rendered again on the same commit and
  passed. Not verified: which process starved the host.

- **A builder's render run emptied the web packages of the main checkout (2026-12-26, 06:11).** The builder's brief allowed its
  worktree to link `web/node_modules` to the main checkout's, and `renders.sh` ran `npm ci` by itself, since the lock file of a
  fresh worktree is newer than the packages. Through the link that emptied the main checkout's directory. It was restored at
  06:27 by a copy on the same disk, without the network, and checked. Only untracked files were touched, for 16 minutes; the
  gate, which ran in a worktree with packages of its own, was not. Whether that install asked the registry or npm's cache is not
  known. Since then no brief allows a link, and SRF-RENDERSNPMCI-1 (chain 35) ends the cause: one script takes the packages,
  refuses a link, clones the main checkout's packages into a worktree with the same lock file, and with `UI_NO_INSTALL=1` stops
  instead of installing.

- **Chain 34's push (run 51911187862, 2026-12-26):** 52 jobs passed, 21 were skipped, none was red; `e2e (access-long)`, red on
  chain 33's push, is green. The release run of v0.403.1 (51914192970) ended green in all its five jobs.

- **Chain 33's push (run 51895350844, 2026-12-26):** one job of 76 was red, `e2e (access-long)`; it held no release. The journey
  of the projects opened the section Details, reloaded the page and pressed the section's switch again. The page remembers an
  open section (R-UI-067), so the second press closed it. Nothing noticed until chain 33's helper expected the section to be
  open after a press. The page and the helper are right; chain 34 mended the journey, and the job is green on that push.

- **v0.402.0's release run (51883883253, 2026-12-26) ended red in one job,** the Docker Scout report of the released images;
  everything was published. The cause was a package of this fix run: SRF-SCOUTRETRY-1 (v0.401.2) had moved the five scans into a
  job of their own without the login to Docker Hub that stood before them, so the images were pulled without the account, and
  the job passed only while the runners' shared address had anonymous pulls left. Chain 33 put the login back, and the report
  job of v0.403.0 was green (run 51897480403). A green run does not prove that the pull counts against the account. v0.402.0
  stays without its report: a rerun would take that release's workflow and pull without the account again.

- **Chain 32's push (run 51881840089, 2026-12-26):** 84 jobs, none red (76 passed, 8 were skipped).

- **Chain 18's run (50310419056, 49704f74c, 2026-12-18):** every job passed on the first run; Semantic Release published v0.347.1,
  which the owner's installation runs since about 15:45. The lander's watcher was silent once for 30 minutes while
  `integration (shard a)` of chain 16 was red (13:00 to 13:30); run by hand at once it named the job, so the cause is not the script;
  the lander also checks each run itself at every check-in.

- **Chain 17's run (50291907597, 3143e7c6d, 2026-12-18):** every job passed on the first run; Semantic Release published v0.347.0,
  which the owner's installation runs since about 14:10. Chain 18's gate (gate 21: SIG-WAKE, with the integration areas
  coordination, signatures, signing, malware, rpmlocal and bastion) passed whole; it showed no screen.

- **Chain 16's run (50286953007, b70a0d9e5, 2026-12-18):** Semantic Release published v0.346.0 at 12:57. `integration (shard a)`
  failed once: `TestR_RPM_030_TheGatePassesASignedPackageAndRefusesAnUnsignedOne` found no signature 20 s after the upload, the
  test's first failure. SIG-WAKE found the cause (chain 18, Q-ARCH-1361): the scheduler had written `signature-verify`'s job as
  `exclusive`, the upload's wake-up shared that queued row, and only a `coalesce` row waited for the enqueues that shared it, so the
  run read before the upload's commit and the next run was the schedule's, five minutes later. The rerun passed: one red run. Chain 15's
  `e2e (access-long)` passed on its rerun: one red run. Chain 17's gate (gate 20: APK-EP and NAME-WARN) passed whole.

- **Chain 15's run (50266788840, 51dbd8b4f, 2026-12-18):** Semantic Release published v0.345.0, which the owner's installation runs
  since about 11:50; every other job passed but `e2e (access-long)`, which the runner cancelled at its 90 minutes: `actions/setup-node` hung 76 minutes after it had restored its npm cache, a
  timeout of GitHub's cache service just before (attempt 1 of 5), the first such hang; the rerun at 12:31 passed. The lander's watcher counted the
  cancelled job as no failure and said the run ended without one; it now reports every conclusion that is no pass (chain 16). Chain 16's gates: gate 17 (KIT-CEIL, RPM-KEYS-FORM) passed whole; gate 18 (with RPM-CUT) passed
  but for `ui-states` once (Vite's dependency cache: "Failed to import test file web/init-compiler.js", a SyntaxError, 27 of 35 files
  not loaded, their 75 loaded tests passed), green alone at once (35 files, 205 tests); gate 19 (with EP-FIX and UI-HANG) passed whole. Locally
  `TestR_BAK_013_LongStatementsOfTheRestoreAreProgress` failed once beside `make lint` and passed three times alone (EP-FIX's builder).

- **Chain 14's run (50255785821, 12155f652, 2026-12-18):** Semantic Release published v0.344.0. Four jobs failed, all on timeouts:
  `e2e (push)` (`TestE99Scatter`, 100 requests/s: one replica served 19 % where 28 to 38 % is the bound, k6's p95 5.4 s and maximum
  10.8 s; the first failure in twelve runs); `UI layout checks (screens, part 1 of 6)` (`admin-usage-caller` as auditor: no `main h1`
  within 15 s at 390 px, the screen 2.5 minutes, its neighbours 10 to 22 s); part 3 (`repository-npm-upstream-readme` as power, the
  README not visible within 15 s; `admin-settings-storage-offline` as admin, no answer to `proxy-offline` within 15 s); part 4
  (`repository-npm-remote-upstream` as power, the 5-minute test timeout as on chain 12's run, and `files-mirror-delete` as admin, the
  folder's menu not clickable within 15 s). The rerun passed all four: one red run each. The second 5-minute timeout of one screen was
  UI-HANG's (chain 16: the screen's size on slow runners, Q-UI-2380). Chain 15's gates passed whole: gate 15 (RPM-EP), gate 16
  (RPM-EP, SUSE-KEYS and NAME-INDEX).

- **Chain 5's run (50158385935, 910b70502, 2026-12-17):** Semantic Release published v0.336.0. `e2e (access-long)`, red on chain 4's
  run because UI-4 renamed the link "Set up client" and the test still looked for the old name, passed with UI-5's update.
  `e2e (npm) / leg`, red once on chain 4's run (`TestNPMReplicas`, valkey FLUSHALL, `npm login --auth-type=legacy` hung about 120 s after
  "Username:" without a 401; the first failure in ten runs), passed. Two jobs failed and were run again when the session ended, result
  not seen: `integration (shard b)`, whose tests passed and whose `make integration-down` failed because the runner's `seaweedfs`
  container held a zombie process; and `e2e (bastion)`, whose two-replica volume Bastion served a warm `npm ci`, pnpm, Yarn 4 and dotnet
  restore partly from the main installation (`TestBastion_R_BAS_049_ColdAndWarmCache/volume`, "a path the npm clients filled over
  HTTP/1.1 reached another replica over HTTP/2 (R-BAS-033)", and `RoutingByPath`), while the bucket Bastion passed; green on the four
  runs before, and chain 5 changed no Bastion code. Both reruns passed: one red run each.
- **Chain 12's run (50236515250, f277a3635, 2026-12-18):** Semantic Release published v0.342.1; `e2e (cargo)` and `e2e (conda)`
  passed on their first run on `main`. `UI layout checks (screens, part 4 of 6)` and `part 5` failed once: the screen
  `repository-npm-remote-upstream` (power and admin) ran into the 5-minute test timeout with the mirror dialog "Every version of
  gitlab-ai-provider" open; the rerun passed both, and chain 13's run passed them too. Cause not verified: a read reaching the real
  registry (the case `routes.ts` names, nightly 49678236850) or the runner's load; one red run, watched. The lander's watcher had taken the Renovate run of the same commit for it and said "ended without a failed job"
  while Test and Release still ran: `hack/lander/watch.sh` now asks for `release.yml` alone. Chain 13's gate passed whole. Chain 13's run (50242244140): Semantic Release published v0.343.0;
  every job passed, `e2e (npm)` last at 09:36. Chain 14's gate (FIX-3, then PGP-V3 and VULN-REL on it) passed whole.
- **Chain 11's run (50229039088, 674eebe5b, 2026-12-18):** every job passed, `e2e (rpm)` with the fixed test among them; Semantic
  Release published v0.342.0, which the owner's installation runs. Chain 12's gate passed whole.
- **Chain 10's run (50222480628, 43ca515b0, 2026-12-18):** `e2e (rpm) / leg` failed: FIX-4 names the publish example for the folder
  (`hello-1.0-1.el10.noarch.rpm` for the set's root `el10/noarch`, Q-RPM-80) and `test/e2e/rpm_test.go` still expected
  `hello-1.0-1.el10.x86_64.rpm` ("the publish snippet names no …"); neither FIX-4's builder nor the gate runs a client. Fixed in chain
  11 (the test expects the folder's name; the virtual's snippet for that root rendered in a unit check); every other job passed,
  Semantic Release published v0.341.0. Chain 11's gate passed whole.
- **Two kind clusters at once do not fit (2026-12-18, chain 10's gate):** `vulnapi` failed twice with the stack's own symptoms
  (`TestR_VULN_020_TheFirstPageAtScale` 5,062 ms past the 5 s bound, then `TestR_VULN_020_Scatter` `authz_stale`; object-store probes
  and the change-log poll timing out) while CONDA-13's and CARGO-10's kind clusters ran beside it. Measured in the Docker VM: 16 GiB,
  the two clusters about 4 GiB each, swap full (40 kB free), memory pressure "full" 16 % over five minutes. With CARGO-10's cluster
  deleted (6.2 GiB available) `vulnapi` passed. Since then e2e builders take the kind cluster one at a time. The same gate's
  `renders-de` met a 503 `database_timeout` on `finding-dismiss` in the same stall (rerun passed), and its first integration run named
  the areas without `./test/integration/…/`, the lander's slip.
- **Chain 9's run (50214025505, 019a8674b, 2026-12-18):** every job passed; Semantic Release published v0.340.0, which the owner's
  installation ran at about 05:30.
- **Chain 8's run (50206809753, ec2a1f92a, 2026-12-18):** every job passed, the new legs `e2e (rpm)` in 7.2 and `e2e (apk)` in 6.7
  minutes; Semantic Release published v0.339.1.
- **Chain 9's gate (2026-12-18):** `coverage-links` failed: at the stacking of RPM-9 the lander resolved four conflicts of
  `docs/decisions.md` as index rows unseen, and one was ADR-714's hand-written section; restored before the push (APK-6's builder found
  the five dangling links). Since then each conflict there is read, and the headings of each picked version are compared with the
  result.
- **Chain 8's gate (2026-12-18):** `ui-states` failed once: 24 of 35 files could not import `web/init-compiler.js` ("SyntaxError:
  Unexpected identifier 'name'") beside a load of 40, the 122 tests that ran passed; the rerun passed all 35 files. Once; watched.
- **Chain 7's run (50198724754, 2b2a9703a, 2026-12-18):** every job passed; Semantic Release published v0.339.0. Its gate met
  `apklocal`'s one-build assertion with a second generation beside a load of 35 (the rerun passed; Next holds the fix).
- **Chain 6's run (50191805430, aaa5b381e, 2026-12-18):** every job passed; Semantic Release published v0.338.0, which the owner's
  installation ran at about 02:20.
- **The run of the session's plan commit (50170593259, 26e8c7860, 2026-12-17):** Semantic Release published v0.337.0, which the owner's
  installation ran at 00:20. `integration (shard a)` failed `TestR_VULN_011_QueuedAdvisoriesOfAnUnknownEcosystemStayQueued`: it queued
  crates.io as the ecosystem no format reads, and CARGO-7 gave Cargo an adapter, so the replica worked the row off; chain 6 queues
  Hackage instead. `UI layout checks (fixtures and dialog states)` failed once in Firefox, `requests.spec.ts:445` ("settle waits for
  every call of a chain"): 15 of 20 calls when `settle` ended; passed on the rerun. Not verified, the likely cause: `settle` counts a
  call begun and an open call, not a timer due between two calls (the fixture's 100 ms `setTimeout`), so a timer a loaded runner fires
  more than 400 ms late ends the quiet; `quiet` of `settleAct` already waits for timers due within `SOON_MS`. To fix in the batch of
  findings, with a fixture that delays the timer.

- **Chain 53's run (49778556095, 2f8fd8c50, 2026-12-16):** every job passed; Semantic Release published v0.320.0.
- **Chain 52's run (49768271967, da9dd4fa6, 2026-12-16):** Semantic Release published v0.319.0. `UI layout checks (fixtures and
  dialog states)` failed `requests.spec.ts:249` ("a resize waits for the fade it starts"): the render harness asked for running
  animations right after the window changed, before the resize's event started the fade, so on a loaded runner the still frames passed
  while it ran and the wait answered `frames`; chain 53's gate met the same case. Since chain 53 the still frames come first and a
  finite animation that ran in them is waited for (`web/e2e/renders/settle.ts`); its fixture starts the fade two frames late and failed
  24 of 30 runs without the fix.
- **v0.318.0's release (49765131118, 05d00c2a6, 2026-12-16):** `Build Docker Image` failed once: `ng build` ended with `SIGSEGV`
  on a small runner; the rerun of the failed job passed and published the image, the chart and the Terraform provider. It came a
  second time with v0.401.0's release on 2026-12-25 (run 51805091263), 52 s into the application's build, and the rerun passed
  again. **The cause is not found.** Since chain 30 the image's web stage uses the same build of Node.js, the same bound of
  workers and no build cache, as the job that checks the bundle before a release does (SRF-NGBUILDSEGV-1), and a build that
  crashes again prints what it ran on: the C library, the workers and the memory. Three things changed at once, so nobody will
  know which one ended it. Nothing is repeated by itself: a red image build is still completed by a rerun. The amd64 build of
  the changed stage shows first in chain 30's release. The release runs of v0.401.0 and v0.401.1 ended red although everything
  was published: a step that cleans up after the chart's job looked for a local action whose folder the job had replaced. Chain
  29 mended it (SRF-CHARTJOBPOST-1), and v0.401.2's run ended without a red job.
- **The nightly of 2026-12-17 (49940575233, dispatched by hand on 94c952fd1, v0.327.1):** all 64 jobs green, 00:21 to 05:07 UTC.
  `Vulnerability scanning performance` met every target of R-VULN-028, V-4 at 4.136 ms against 5 ms (rounds 5.69, 4.14 and 3.08 ms,
  median 1.44 ms; LO-150's fewer round trips), V-5 with V-5b held; `Latency` passed `TestR_DEB_010_DelayBound` (900 uploads on
  10,000 files, delay p99 1.76 s against 6 s). Issues #58 and #59 are closed with its link on the owner's word (2026-12-17); V-4 held in one of
  the two runs since LO-150 (below).
- **The nightly of 2026-12-16 (49678236850, dispatched by hand on d64c096df, v0.313.0):** `UI layout checks (every screen, part 1
  of 6)` passed its 204 screens with no layout finding but failed its render walk: the backend asked `registry.npmjs.org` for
  `gitlab-ai-provider` through a remote's upstream search (Q-UI-2149); LO-142 seeds it. `e2e (backup)` failed its point-in-time
  drill: the test expected a file deleted after the restore point to come back, which Q-STOR-792 withholds, and left the restore's
  marker behind (Q-BAK-133); LO-143 fixed the test. It ended at 06:12 UTC: `e2e (drain-load-e)` and the pooler legs passed;
  `e2e (drain-load-b)` and `e2e (drain-load-c)` failed their p99 beside a full host (below); `Latency` failed
  `TestR_DEB_010_DelayBound` (area `deblocal`, both subtests after 120 s, the backend answering 503 `database_timeout` and
  `database_unavailable`); `Vulnerability scanning performance` missed V-4 (the evaluation a publish commit adds: p99 6.72 ms against
  5 ms, rounds 6.52, 7.97 and 6.72 ms). LO-145 reads the rows of LO-57 and works the two new reds.
- **Chain 48's run (49729497454, db8ffdd2d, 2026-12-16):** Semantic Release published v0.316.0. `UI layout checks (screens, part 2
  of 6)` failed in its seed: the read of a blob of `qwen3` through the remote `ollama-docs-cache` waited 30 s and was cancelled, and the
  remote's upstream request for that blob started 90 ms after the cancel and took 23 ms (audit actor `background-download`). It is the
  second hang of that read (chain 36's run, below): a flight lock no hold owned, fixed in chain 51 (Q-REPO-618).
- **Chain 51's run (49756328563, e4b937452, 2026-12-16):** `unit tests` failed `TestR_DEB_022`'s retry case: the test ran the retry
  for 10 ms and then asked for the file, and on the loaded runner the fill came after the retry's end, found the row and waited for
  nothing, so the scope was not remembered and the next file queued a parse ("QueueParses ran 2 times"; a 50 ms sleep reproduces it).
  The retry takes 500 ms since 05d00c2a6, which released chain 51. Chain 52's gate failed `deblocal` once at a machine load of about
  38 (database and handler timeouts in `TestR_DEB_010_DelayBound` and `TestR_DEB_009`, beside a kind run of the npm set); alone at the
  same load it passed, and LO-145 works the cause.
- **Chain 49's run (49737423715, f9a57eef4, 2026-12-16):** Semantic Release succeeded. `e2e (deb)` failed: the journey of the signing
  keys looked for a next key's menu named by its fingerprint, which LO-142 had named by the key's creation date (R-UI-283); the
  journey opens the menu of the row marked Next since chain 50.
- **Chain 44's run (49705847774, 0d1d533e0, 2026-12-16):** Semantic Release published v0.314.0. `integration (shard a)` failed
  `TestR_HA_057_SlowValkeyBoundsEachRequest` in the area `valkey`: one command waited 999 ms past `valkey.command_timeout` (500 ms)
  while the primary paused all commands; the chain touched no Valkey code and the run before it passed, so it comes and goes
  (again in b81b73d07's run 49714786548). LO-144 found the cause in the client library: a command whose connection another caller's
  timeout closed is sent again, and a command waits without a deadline for the connection another caller is making; since chain 48
  every Valkey call ends at the timeout (Q-HA-569).
- **Chain 51's gate (2026-12-16):** the English render of `admin-dashboard` failed once: `GET /api/v1/users/me`, the storage overview
  and the upstream downloads' summary answered 503 at a machine load of about 30, and the verification mark never showed. Rendered
  alone on the same tree it passed, and the other 152 screens of the pass did, so it is counted as load; a second failure is traced.
- **Chain 58's run (49849598060, 9ef0ef5ed, 2026-12-16):** Semantic Release published v0.324.0. `UI layout checks (fixtures and
  dialog states)` failed before its tests: Playwright's install of Firefox's and WebKit's system libraries read `noble-updates`'
  index from an Ubuntu mirror in the middle of its sync ("File has unexpected size … Mirror sync in progress?") and found none of
  them. The install runs once more after 60 s since ebf870f32, and the runner image carries the libraries since container-images
  feefd54 ([decisions.md](decisions.md#2026-12-16--firefoxs-and-webkits-libraries-in-the-runner-image-nothing-waits-for-a-nightly)).
  `integration (shard c)` failed twice: a coalesced enqueue's run started 0.27 ms before the moment the test took as its commit
  (the test's measurement, fixed in chain 60), and the area `postgres`'s `TestBookkeepingPrivileges` and
  `TestM1Migrations/R-OPS-015` found `quader_app` without any privilege in their database, in both attempts of chain 58 and in
  chain 59's run (49859384549); the lander's local gate of the same trees passed them. LO-151 finds what differs in CI.
- **Chain 58's gate (2026-12-16):** `ui-states` failed "A package switched on whose versions have settings of their own: Keep or
  Reset": AG-7 made a confirmation's `agentForm` required, and the states spec 0c6e4f3af added opened the dialog without it (the
  dialog's constructor threw). The spec's data is checked against `ConfirmData` since 1cf4db88f, so the compiler finds the next one.
- **Chain 56's gate (2026-12-16):** the render `package-nuget-widest-row as plain` (English, 1440 px, light) found the version
  list's grade "1,145 vulnerabilities · 112 fixable" in two lines while "Version" kept 8 px, short by under a pixel ("needs 0 px
  more"), with the host at full load; rendered alone it passed with no finding. To watch: a second time is a finding of the cramped
  check's rounding or of the column's width under load.
- **Chain 48's gate (2026-12-16):** `TestEndpointFailover` (area `valkey`) failed once: the client did not meet the replica behind
  the endpoint within 15 s, at a machine load of about 29. It passed 13 times alone and twice in the whole area on the same tree, and
  10 times on the tree before the chain, so it is counted as load; a second failure is traced.
- **Chain 45's run (49712154733, a44324b44, 2026-12-16):** `unit tests` failed `TestR_MAL_044_AWalkStopsWithItsCheck`: the walk ended
  with the deadline's error, as it should, but after 1.39 s against a ceiling of 1 s (0.06 s on a developer's machine, race detector
  included); the unit job's race and coverage run on a loaded runner. Semantic Release skipped. b81b73d07 holds the test to 5 s, well
  below the 9.0 s of a walk that never looks at its context; the error stays what shows the context ended it.
- **The nightly's `e2e (drain-load-b)` (49678236850):** every client command exited 0, but R-HA-059's p99 from the first eviction
  until 2 minutes after the drain was 4.47 s against twice the warm-up's 68 ms. Cause, measured from its artifacts: a neighbour, not
  the product. The drain's first 110 s held 125 ms (the Valkey failover included); from 03:44:00 the requests were slow on all three
  remaining replicas and every kind alike, after a push's `Test and Release` run (49712154733) had started 33 jobs at 03:42:06: the
  host's 32 CPUs at 29.8 to 31.9 cores, CPU pressure 54 to 95 %, load up to 383, the leg's pod down from about 15 cores to 7 to 8.
  The minute after the drain window was as slow (3.87 s). The reds of 2026-12-14 were the warm-up itself (before Q-HA-563); those of
  2026-12-15 were R-STOR-046's collection run (6f27fced4) and, in `drain-load-e`, the same full host (460 ms against 70 ms, 3.3 s
  after the window). LO-145 holds the variants to twice the larger of the warm-up's and the post-drain window's p99 (Q-HA-572, the
  rule of the drain per role) and keeps the latency per second of k6 and of each replica (Q-HA-573): the replicas' own logs were cut
  by the evidence recorder's 32 MiB at 03:40:52. Not run on a cluster yet. Under the new rule `drain-load-pooler` of 2026-12-15 still
  fails (157 ms against 2 × 76 ms, 75 ms after the window, its host not full): its slow seconds came with the eviction and with the
  end of the four 400 MiB upload probes, when `quader-s3` rose from 1.0 to 2.7 cores. To watch: a second such night is a finding of
  the upload's commit on a single S3 pod.
- **The nightly's `e2e (drain-load-c)` (49678236850):** red on the same condition, 2.28 s outside the switchover against twice the
  warm-up's 449 ms, every other condition held. The host was full from the leg's start (26 to 31 cores, pressure 47 to 76 % in the
  warm-up, up to 91 % and load 243 in the drain window) with nine kind legs of three pushes beside it, four started inside the drain
  window; a miss beside kind legs opens nothing (Q-ARCH-1062). The replicas' own logs, kept for part of the leg, measured their k6
  requests at a fraction of what k6 measured of them (warm-up p99 113 to 131 ms against 437 to 457 ms; the replacement replica p50
  40 to 75 ms against 210 to 500 ms in the drain window): the wait was outside the replicas' handlers. Red under Q-HA-572 as well
  (525 ms after the window): a neighbour that peaks inside the drain window is what that rule does not cover.
- **LO-57, the rows read in the nightly 49678236850 (d64c096df, v0.313.0):** row 18 green: the six "every screen" parts rendered
  1,221 screens in 18,075 shots with no finding and no `contrast` (part 1 red only for its render walk, LO-142). Row 52 green:
  `npm-ha`'s pod memory peaked at 15.5 GiB of 28 (anon at most 6.8 GiB, no OOM kill). Row 41 answered by measurement: the npm load
  of `npm-ha` took 8 to 10 cores in its warm-up and fits the large runner's 10; the full load of the drain variants took 9 to 19,
  about 15, and does not; `npm-ha`, `drain-roles` and `drain-load-pooler` green, `drain-load-b` and `-c` red on latency beside a
  full host (above), no leg timed out. Row 4 not decided: the report step ran in CI and wrote a pass report
  into each of the four `e2e-platform-report-k8s-*` artifacts, but no platform leg failed, and a leg cancelled at its timeout writes
  none by design (`tools/step-report.sh`). Row 12 not decidable from a nightly: no nightly takes docs shots; the screen it shoots
  (`admin-bastions`, reasons) rendered without a finding at three widths in both schemes. `e2e (drain-load-e)` green: warm-up p99
  141 ms, drain window 130 ms, the drain 1m59s, R-ARCH-024's load 108 `npm ci` and 527 `dotnet restore`, six kind legs beside it.
  Row 58 red: `Vulnerability scanning performance` failed on V-4 alone (the evaluation added to a publish commit, p99 6.718 ms against
  5 ms; rounds 6.52, 7.97 and 6.72 ms, median 2.10 ms, max 10.22 ms), V-5b held (every cached download exactly one statement on both
  replicas), so issues #58 and #59 stay open: there is no green `vuln-perf` link yet. `Latency` failed on
  `TestR_DEB_010_DelayBound` (601 and 640 of 900 uploads published, both modes); the cause is in LO-145's commits after this one.
- **R-ARCH-024's floor of 100 `npm ci` a drain run (LO-145, measured in both nightlies with the paced npm load, 49520075384 and
  49678236850):** the full-load legs ran 104 to 117: `drain-load-pooler` 107 and 117, `drain-load-b` 109 and 104, `-c` 112 and 112,
  `-e` 106 and 108, and variant A (`nuget-ha`), the shortest, 108 on a starved night (its pod's host at 87.5 % CPU) and 107 on a
  quiet one (37.4 %). The count follows 8 loops × the load's run time ÷ 32 s (425 to 470 s); the most starved run, `drain-load-b`
  beside a full host (95.3 %), lost 11.5 % of its nominal 117.5. Variant A does not clear 115 on a starved night, so the risk stays
  open. Smallest change, not built: `npm ci` at most every 26 s instead of 32 (nominal 132 for variant A, about 117 starved), about
  0.9 cores more for the npm load of each full-load leg (derived: 3.8 cores at one command every 4 s), no leg runs longer; the dotnet
  pacing of `338fd24df` frees about 4 to 5 cores of the same legs. The alternative, a load 90 s longer at 32 s, costs 90 s of each of
  the five full-load legs a night.
- **`TestR_DEB_010_DelayBound` red in the nightlies of 2026-12-14 to 12-16 (LO-145,
  [Q-HA-574](../spec/ha-and-helm.md#q-ha-574--no-statement-is-costed-past-jit_above_cost-on-an-empty-installation)):** the
  pre-commit step of every first publish ran `MembershipsOfMember`, which `7fa000e3d` had made cost 210,122 on an empty
  installation, so PostgreSQL compiled it before every run while the step held the repository's row; the uploads queued on the
  row until `BumpClaimsVersion` hit the 5 s statement timeout. It and `CountUpstreamListedBy` are rewritten, and
  `TestNoStatementIsCompiledOnAnEmptyInstallation` (area `postgres`) fails on the next statement costed past `jit_above_cost`.
  On the integration stack after it, both modes held at a host load of 11 to 22; above 22 the host still misses, with the row's
  holder idle in its transaction waiting for its replica. The `latency` leg dispatched alone on v0.323.1 (49846553769, with
  `vuln-perf` and `backup`) held the bound on the runner, and `backup` passed. One run after the fix (instance 2, load 22 to 24)
  lost only its first upload, `load0001` (503 `database_timeout` after 6.77 s, `BumpClaimsVersion` cancelled at the 5 s
  statement timeout, 899 of 900 published). Ten runs of the with-Valkey case alone under the gate (2026-12-16, instances 1 and
  2, host load 19 to 96 at their starts and ends, some beside this package's own measurements) did not lose the first upload
  alone again: one lost a single upload the same way (`load0211`, load 20 to 28), one passed (p99 3.58 s), one missed the p99
  only (7.57 s), two lost only index waits (503 `handler_timeout`), four whose host load had risen to 39 to 96 by their end lost
  35 to 68 uploads from `load0681` on, and one at 51 to 57 lost 581 from `load0002` on. The lock samples (every 0.3 s) of the
  single loss show no long holder: the repository's row passed from one first publish's pre-commit step to the next every 0.5 to
  1 s, the holder idle in its transaction between its statements (last seen `InsertAutoClaim`, `InsertJob`,
  `LockWaitingJobByKey`, `AdjustWaitingJob`, `InsertAuditEvents`, `InsertRevocationOutbox`, `MembershipsOfMember`), with 3 to 12
  uploads waiting on `BumpClaimsVersion`, and the last in the queue passed 5 s. `writeAutoClaim`
  ([routing.go](../../internal/repository/routing.go)) takes the row first by design and holds it to the commit, so the queue's
  wait is its depth times the hold, which a loaded host lengthens (derived, not measured per load). Since then first publishes
  into one repository share their checks and raise the version last (Q-REPO-624).
- **Chain 46's gate (2026-12-16):** the new `TestR_DEB_020_ThePatchOfNullRemovesTheKeysUnlessTheRemoteIsAMirrorOrAVirtualMember`
  failed every run (its builder had reported the area green): the first read after the removal answered 502 for about 20 ms, while
  the serving replica still held the keys and the stored release was no longer marked verified (Q-REPO-606's window). The test now
  waits for the release to be served.
- **The scheduled HA and Performance run of 2026-12-15 (49655900158, on v0.312.0)** ended green in 31 minutes because every leg's
  step "Select the leg" skipped it: on the schedule a leg runs only without a recent full run. It tested nothing; the nightly is
  dispatched by hand once chains 42 and 43 are released.
- **Not run at the session's close (2026-12-15):** the nightly after the last release. The next nightly shows the fixes of
  `e2e (backup)` (the point-in-time drill empties the trash can, 95fd69969) and of the drain sets' R-STOR-046 (the drain's collection
  run, 6f27fced4), and whether the quota notice of `UI layout checks (every screen, part 6 of 6)` fails again.
- **Chain 38's run (7e0125b1f, 2026-12-15):** Semantic Release published v0.310.0, which the owner's installation runs (both releases
  Ready, every deployment updated, the migration job complete). `integration (shard d)` failed `TestRemoteSettings` (area
  `repository`): the remote of R-REPO-024 created with only a URL reads back every member with its default, and LO-112 added
  `remote.sources` (default `null`) without the test's expected document; neither LO-112's builder nor the lander's gate ran that area.
  The expected document now names it (chain 39).
- **HA and Performance 49520075384, the drain sets:** `e2e (nuget-ha)` (drain variant A) failed the same way as `drain-load-pooler`
  below: its first round's `gc-full` run had already ended on the worker the drain evicts, and the run the drain met ended with it.
- **HA and Performance 49520075384, the drain sets:** `e2e (drain-load-pooler)` failed R-STOR-046: the `gc-full` run the drain is to meet
  in flight found no candidate (`candidates:0`) and ended in the second of the first eviction, so it finished on the evicted worker
  ("want a worker other than the evicted quader-worker-674c6c9f84-zvmw7"). The test makes its garbage by deleting files through
  `/files/`, and since the trash can (746f5c57e, 2026-12-13) a deleted file's row holds its blob for 14 days, as in the backup drill's
  failure: a run with no candidate skips its 30 s `delete_settle` wait. Every drain variant shares the code (A in `nuget-ha`, B, C, D,
  E). The test now empties the trash can of the files it deletes (`garbageBlobs`, `test/e2e/drain_storage_test.go`); not run before
  the next nightly.
- **Chain 36's run (95fd69969, 2026-12-15):** every job passed; Semantic Release published v0.308.0, which the owner's installation
  runs. The lander gate of chain 37 failed once in the setup of the English renders: the seed of the Ollama cleanup screens
  (`seedOllamaCacheTags`, `web/e2e/renders/ollama-cleanup.ts`) waited 30 s for a blob of the second model tag through the remote
  `ollama-docs-cache` (`pullOllamaModel`, `web/e2e/renders/ollama.ts:167`). The German pass of the same gate served every blob of
  both tags in about 5 ms from the stored object, and a second English pass was green. It hung again in run 49729497454 (UI layout
  checks, part 2 of 6: the q8 config blob answered after 29,998 ms, then fetched in 23 ms as `waiter`), and it was a flight lock no
  hold owned: the client's read pre-empted the background download its tag's probe had queued (R-REPO-065, R-REPO-078 rule 1) while
  that download's `SET … NX` was on its way; `Acquire` returned with the cancellation, the server still set the key, and the client
  waited out `cluster.flight_lock_ttl` (30 s). Every remote and the Bastion's leases had the race. Fixed in package fix-ollama-hang
  ([Q-REPO-618](../spec/repositories-and-proxy.md#q-repo-618--a-leader-that-leaves-while-it-takes-the-flight-lock-leaves-no-lock)):
  the `SET` runs to its answer and a key taken for a caller that left is released `failed` at once.

- **HA and Performance 49520075384 (728bbc5ff, the nightly of 2026-12-15):** `e2e (backup)` failed in the point-in-time restore drill,
  as in the cancelled run of 2026-12-14: the collector never deleted the object of the file the drill deletes after t ("timed out
  after 3m0s"). Since the trash can (746f5c57e, 2026-12-13) a delete through `/files/` keeps the file as a trashed row that holds its
  blob for 14 days; the drill now empties the trash can of that file as the backup drill's load does (the trash can has no API yet,
  R-STOR-022 is P1). Not run before the next nightly.
  `UI layout checks (every screen, part 6 of 6)` failed one render of 202: `repository-quota-notice` as admin at 1024 px timed out
  waiting for the storage-quota answer after the walk's second reload (`answerWith`, `web/e2e/renders/screens.ts`), and the page
  showed the unchanged answer; the same walk passed at 1440 px and the first two states at 1024 px, and four local passes of the screen
  were green. Cause not found; to watch in the next nightly.

- **Chain 33's run (2cf97d136, 2026-12-15):** `unit tests` failed on `TestR_BAS_039_ABatchGoesAtBatchSizeAndAPartialOneAtTheFlushInterval`
  ("a partial batch was sent before the flush interval: 13"): a flush that a full batch starts sends the whole buffer, as R-BAS-039
  says, and the test added three events right after it saw the full batch, while that flush could still run. The test now holds
  the partial batch before any batch is full (30 runs with `-race` green; it fails when every event starts a flush). The
  container scan passed in chains 32 and 33; Semantic Release skipped in both (32: main was ahead; 33: the failed job).
- **Chain 30's run (d70fd816c, 2026-12-15):** `Container Scan (Trivy, built image)` failed in the image's web stage: `npm run
  build:embed` ended with exit 1 and no message after its second "Building...", beside the image's Grype build. The same
  Containerfile built in the same run's `image (host architecture, no push)` on another small runner, and `build:embed` passes
  on the commit locally; Semantic Release was skipped. Chain 31's run (5ee8d47ab) failed the same way after 52 s of the web
  build, beside the Grype build again, and skipped its release too; the job had passed in the 16 runs since 2026-12-14. The
  script ran the Angular CLI through npx, which turns a build ended by a signal into exit 1 without a word; it now runs `ng`
  directly and names the signal (measured with a `kill -9`: "ended with the signal SIGKILL"). Not verified: that the kernel's
  OOM killer ended it. Since 2026-12-14 a small runner's Docker runs inside the pod's memory limit of 10 GiB, and the image's Go,
  Grype and Angular builds run side by side there; the next red run names the signal.
- **The nightly of 2026-12-14 (49350391071, at 35fe235df):** `e2e (backup)` failed for the first time: R-BAK-029's scenario 9
  read `0 blobs, 0 bytes` for the stream-mode backup. A test bug: the result was cut from `kubectl logs` of a finished Job, whose
  last lines can be missing, and a missing result read as zeros; the same leg copied 684 to 695 blobs in stream mode on 12-11 to
  12-13, and stream mode copied every blob on the integration stack. SW-23 reads the run record (chain 23); the 12-15 nightly
  shows the real numbers. `drain-roles`, `npm-ha`, `drain-load-pooler` and `ha-pooler` failed on the shared host's CPU (SW-13).

- **`helmvirtual`'s "about 4 s" of the spec still wants a quiet measurement** (4.4 s in a landing gate at load 30, 2026-12-13). The
  nightly's format minutes are measured since LO-99 (nightly 49350391071, test-cost.md §40 and §51).
- **The integration stack's database answered 503 "the database is not available: context deadline exceeded" three times on
  2026-12-12, each at a machine load of about 40** and each passing alone on the same tree: `TestProtocol` of `oci` (the builder of
  OM-5), `TestR_DEB_027_…` of `debvirtual` in the gate of HELM-10 (the replica's readiness checks of the database, the schema and the
  object store timed out together; the area took 575 s against 127 s; alone 34 s) and `TestR_ARCH_024_…` of `files` in the gate of OC-2
  (its setup's policy; alone 28 s), and once a statement timeout of `OCIBuildCacheLatest` (since LATEST-COMMIT `OCINamedLatest`) (EXPLAIN about 1 ms) in a render run of
  the builder of OC-3 at load 87: load, not code; watched in CI, where the runners carry no such load.
- **Step 4 of `backup`'s KillNine has about 0.4 s instead of 1.9 s to catch the restore's load** since UT-3 seeds 60,000 audit rows
  (the builder estimates a flake under 1 % a run, not seen in CI): watched in CI; if it fails on the restore phase, the seed rises to
  120,000 rows (about 4 s a run).
- **Four runs of `main` at once overran the runners on the evening of 2026-12-12** (the runs of four landings started between 17:01 and 18:51 and
  the nightly set, on two thirds of the runner capacity while delta is lost): in run 49012529735 the integration shards b and c and two
  screen parts were stopped by their 45-minute limit, two parts failed (an npm publish of the seed, `web/e2e/renders/used-by.ts:62`,
  passed its 30 s; a click and a screenshot passed their 15 s), Quader took 3 minutes to start and the database answered with i/o
  timeouts; run 49010042355 lost shard c and four screen parts the same way; run 49027831456 lost shard d to its limit at 45 minutes,
  every package it had reported green (`ci` 265 s, `vulnsync` 185 s, `vulnfindings` 139 s). Nothing points at the code: a run of `main` runs to its end
  by decision, so the lander pushes landings together while the capacity is short. Once in one log PostgreSQL wrote "SSL error:
  decryption failed or bad record mac" and "unexpected EOF on client connection with an open transaction": not seen before; if it
  recurs outside such a load, it is looked into.
- **The Ollama nightly set's minutes are derived** (9, from `e2e (huggingface)`'s 7.2 to 8.6 min on main; the set measured 5 s, the
  whole step 34 to 38 s on kind): the first nightly replaces them in `nightlyMinutes` and test-cost.md §17 (the builder of OL-6, 2026-12-12).
- **The Hugging Face nightly set's minutes are derived** (about 9 from Terraform's leg of the same shape; the push leg measured 7 min 47 s
  in CI on 2026-12-11, its client images 1 min 52 s): the first nightly replaces them in `nightlyMinutes` and test-cost.md §17.
- **A Debian publish's commit step runs one at a time per repository** (Q-ARCH-1118): 10 to 15 ms at normal load, 200 to 300 ms on a
  starved host; at host load 38 to 52, 5 or 6 of 50 parallel uploads still met the 5 s timeouts (measured by the builder,
  2026-12-10; `TestR_DEB_010_FiftyParallelUploadsThroughThreeReplicas` runs with the session's timeouts since). Shorter needs shared
  locks for the queue's coalesced jobs or an insert-only change table for suites; left until a run at R-DEB-010's reference load
  shows a need (the reference environment, #101, is parked).
- **The first publish's 503 `shadow_check_unavailable` and its clients** (the builder of Q-REPO-530, 2026-12-10): the Go e2e
  helpers and `ansible-galaxy` do not retry it (npm does); every e2e set waits until each replica reads a new repository, but
  not after a PATCH of an existing virtual repository's members (`vuln_env_test.go` `ensureRepo`). Nothing failed; if a leg
  fails with it, wait for the configuration version on every replica.
- **The runners' image lacks the browser libraries** of Firefox and WebKit, so the layout job falls back to apt (F-150, F-154) and
  an apt outage turns it red (again in 48324172976: `libcups2t64` answered 404 from security.ubuntu.com, green on a rerun). The fix
  is in the owner's runner image (`container-images`, his word per commit).

## 4 · Waiting for the owner

The owner answered the three questions of 2026-12-14 the same evening (H-2883 "Option b", the release job "A", H-3649 "Option
a"; [decisions.md](decisions.md)). What waits for him now stands below, by its date.

**Open questions are decided by the [decision pipeline](decision-pipeline.md)** since 2026-12-29 and reported to him; what only
he can do or reverse still goes to him, one at a time ([rules.md](rules.md#5--decisions-and-the-owners-answers)). Every question
that was open that evening has gone through it, those that had waited for him included:
[what was decided](decisions.md#2026-12-29--what-the-decision-pipeline-decided-the-questions-that-waited-for-the-owner). He can
reverse each. What waits for him now are his own acts, at the end of this section.

**No view waits for his look until 2027-01-04**
([decisions.md](decisions.md#2026-12-27--every-view-is-released-until-2027-01-04)): it is rendered, looked at and landed.

**To know, with a decision of 2026-12-29; he may object:** the package that judges a sparse entry of a tar by its content
(SRF-SPARSECHECK-1, on `main` with chain 70) reads his decision on the limits of the malware check
([Q-MAL-10](../spec/malware-scanning.md#q-mal-10--limits)) so that the ceiling of a file inside an archive is one on the bytes
of its content. He was told on 2026-12-29.

Decided in the nights of 2026-12-25 to 2026-12-27 without him (night mode,
[rules.md](rules.md#7--pace-nights-and-plan-upkeep)), and by the deciding agent or a builder on 2026-12-26 between them, his to
reverse:

- **The one-click choice of the Chocolatey community feed carries a pace of 15 requests a minute**, editable
  (SRF-UPSTREAMPACE-1's second commit, landed with chain 32). Why: that feed limits the requests of one address by the minute,
  and a value in the field protects from the first request. The number stands below the limit the upstream's own page gives;
  what the upstream counts is not measured. Every other remote has no pace by default, as his decision Q-LIM-16 of 2026-11-19
  has it for the ceilings. He can reverse it: the field is empty in this choice too, and the page says to set it; or it is empty
  until the limit is measured, which his answer on the contact address allows.
- **A journal entry is stored as it was written, or its change is refused**, and it is never rewritten (SRF-JOURNALSCRUBNAME-1,
  landed with chain 32; H-5096). Why: a restore replays the journal, and an entry the scrubber of the audit log has changed
  brings back something else than was there. So a credential somebody types into a name field stands in the journal as it stands
  in the database, and the remedy is to revoke it. Whoever reads the bucket can read the journal, as before (Q-HA-588). He can
  reverse it towards a sealed entry, which was weighed and not chosen.
- **A generic remote follows its upstream** (GAP-14, landed with chain 35;
  [Q-GENERIC-3800](../spec/formats/generic.md#q-generic-3800--a-stored-file-follows-the-upstreams-once-per-period-when-it-is-read)):
  a stored file that is read is compared with the upstream's once per metadata period, one hour by default, by one small
  request. Where they differ, the stored file goes with its checksum and signature files, the audit log says so, and the reader
  gets the new file; an upstream that does not answer changes nothing. Why: a file changed in place was served as first fetched,
  and nobody noticed. It replaces Q-GENERIC-23, a decision of the development agent. He can reverse it: the switch
  `generic.followChanges`, "Follow files the upstream changes", is on by default and could be off by default.
- **Every Bastion needs a signing key, and its chart generates none** (GAP-4a, landed with chain 38;
  [Q-BAS-6310](../spec/bastion.md#q-bas-6310--the-signing-key-comes-from-a-secret-the-operator-names-and-no-render-makes-one),
  [Q-BAS-98](../spec/bastion.md#q-bas-98--every-cache-is-opened-with-a-signer-and-the-signing-key-is-required-for-every-backend)).
  A Bastion signs every record it serves from, whatever holds its cache, and does not start without the key. **Before the chart
  is upgraded** the operator creates a Secret and names it in `secrets.signingKey.existingSecret`; a render without it fails and
  prints the command. Why: the chart renders no Secret by an earlier decision (R-BAS-045), and a key made at each render would
  change with it. What a cache kept without a signature counts as missing and is fetched again. The audit spool is not signed.
  **His installation has the key already:** his values name the Secret, and the new chart renders with them (read in his
  deployment repository and rendered locally). Beside versions and checksums one thing differs: the configuration says `metrics:
  auth: none`, the default of the new choice between none and a token. Not verified: the rollout itself, the end-to-end sets
  `bastion` and `oci`, and the upgrade test from the release before. The cache key stays off by default, by his own decision 13
  (a) of 2026-11-22, so
  [H-1318](../security/stored-content-visibility.md#h-1318--the-bastions-cache-shows-sizes-counts-and-times-and-stays-plain-without-a-key)
  stays open. That default is his alone to reverse: off, as recommended and as he chose, or required unless it is declined.
- **A loaded revocation list stays in use** (GAP-39, landed with chain 33): when its file breaks or its next update passes, the
  listener goes on with the list it has, with a gauge and an alert. A list that never loaded refuses every client certificate
  and holds the replica's readiness. Why: the strict way would close the listener for every client after one missed delivery. He
  can reverse it: a list past its time refuses every client certificate too. It applies only where a list is configured.
- **An archive of many files is checked for malware instead of being held for their number** (GAP-90, the package of H-4871,
  landed with chain 35;
  [Q-MAL-8780](../spec/malware-scanning.md#q-mal-8780--the-files-clamd-reads-of-one-part-are-a-setting-of-quaders)). The bound
  is the setting `malware.scanner.max_files`, 1,000,000 by default. Why: the bound was the scanner's own default, which Quader
  never set, and it held back real archives of more than one format. Two things to know: after the upgrade every file that is
  held as not checkable is scanned again once, and a large archive costs more scan time. The other way, that the clean result of
  the model check stands in, was not taken, because he chose limits near the scanner's ceiling
  ([Q-MAL-10](../spec/malware-scanning.md#q-mal-10--limits)). He can reverse it towards that way, or name another default.
- **A scan whose scanner process went away spends an attempt** (the addendum to GAP-90, landed with chain 35;
  [Q-MAL-8782](../spec/malware-scanning.md#q-mal-8782--a-scan-whose-clamd-ended-with-its-content-spends-an-attempt)). After the
  configured attempts the content is marked failed and listed, instead of being sent again without end. A scan that ran beside
  it on that replica spends an attempt too. The defaults of the limits stay as they were
  ([H-5100](../security/malware-scanning.md#h-5100--an-archive-can-need-more-memory-than-clamd-has)). He can reverse it.
- **The scanner's reading of zip archives** (SRF-SCANZIPUNREAD-1, landed with chain 35;
  [Q-MAL-12610](../spec/malware-scanning.md#q-mal-12610--every-member-of-a-zip-that-can-be-read-in-more-than-one-way-is-a-part)):
  a zip that uses zip64, has bytes before it or states another count than its directory holds is handed to the scanner whole,
  and then Quader reads its members itself and hands over each. What it cannot read is not checkable, never clean. Why: such a
  zip can be read in more than one way. He can reverse it.
- **A malware check may take up to 20 minutes with the default settings** (SRF-SCANZIPUNREAD-1, the builder's choice, which
  differs from what was decided for the package;
  [Q-MAL-12620](../spec/malware-scanning.md#q-mal-12620--a-blob-token-lives-as-long-as-the-scanner-may-work-on-the-call)). The
  token with which the scanner reads the one file lives as long: 20 minutes with the defaults, an hour at most, 10 minutes
  before. Why: a range asked for later was refused, and the check began again. He can reverse it towards the old lifetime; a zip
  whose check takes longer is then not checkable.
- **Every member of a zip is a file of its own for the scanner** (SRF-SCANZIPLOCAL-1, landed with chain 36;
  [Q-MAL-16770](../spec/malware-scanning.md#q-mal-16770--every-member-of-every-zip-blob-is-a-part)). Every artifact that is a
  zip has every member its directory names read by Quader's own reader and handed to ClamAV as a file of its own, whatever the
  artifact begins with; before, only a zip of a list of forms was read so. A member packed by another method than store or
  deflate makes the zip not checkable. The price: a zip takes longer to check. A PyTorch file of 3,400 small tensors took up to
  10.4 seconds on a loaded machine, where it took about 5 before. Of 8,107 real archives none is refused that was not before. He
  can reverse it.
- **A large PyTorch model stays the model check's alone, as before** (SRF-SCANZIPLOCAL-1;
  [Q-MAL-16780](../spec/malware-scanning.md#q-mal-16780--a-large-pytorch-archive-is-the-model-checks-alone)). It holds for a
  whole PyTorch archive above `malware.scanner.max_file_size` (1 GiB by default), bare or the last file of a tar: its verdict
  and its seconds stay, and what its tensors hold is read by no signature
  ([H-3060](../security/malware-scanning.md#h-3060--a-model-file-above-clamavs-limits-is-clean-by-its-structure-alone)). Any
  other zip above that bound takes minutes per check and stays not checkable, unless a file in it is known malware. Not
  verified: no real PyTorch file of 1 GiB or more was scanned, only files made for it, and no run from worker to scanner had a
  file above 1 GiB. He can reverse it.
- **The files of a zip inside an artifact are checked each on its own** (SRF-SCANZIPNESTED-1, landed with chain 37;
  [Q-MAL-21410](../spec/malware-scanning.md#q-mal-21410--a-zip-inside-the-blob-is-read-member-by-member-as-the-blob-is),
  [Q-MAL-21420](../spec/malware-scanning.md#q-mal-21420--a-zip-above-the-scanners-bound-inside-a-blob-is-read-by-member-and-stays-not-checkable)).
  It holds for a zip inside an image's layer, an archive or another zip, down to the second level; since GAP-24, landed with
  chain 43, a zip below them is read so too, to the sixteenth level. Why: such a zip is read by the same reader and the same
  rule as an artifact that is a zip. The price: an archive of many jars is read up to three more times, and its check takes
  longer. Measured: a web application of 80 jars took 131 seconds instead of 127, and a layer that holds it 145 and 177 in two
  runs instead of 131. A compressed layer with a zip too large to hand over whole takes about 100 seconds instead of 3, and its
  verdict stays the limit's. Not verified: the archives were assembled from real jars, no real image was scanned, and that
  `malware.scanner.max_scan_time` ends the further reads is shown by a unit test only. He can reverse it.
- **An Ansible module's page takes over options from any Ansible repository its reader may read** (GAP-99, landed with chain 37;
  [Q-ANS-9940](../spec/formats/ansible.md#q-ans-9940--an-entry-takes-over-the-fragments-of-other-collections-when-it-is-read-from-any-repository-its-reader-may-read)).
  Quader looks in the documentation's own repository first, then in the other members of the virtual repositories the reader
  gets the version through, then in the project's other repositories, then in every other Ansible repository. Why: he asked for
  the collections the installation holds. The page names the collection, its version and its repository in one line. The price:
  a collection's name belongs to nobody across repositories, so whoever may deploy to any Ansible repository a reader may read
  can publish the collection a fragment is named after, and its text then stands on that reader's page
  ([H-5107](../security/ansible-documentation.md#h-5107--what-an-entry-takes-over-from-another-collection-is-that-collections-publishers-word-and-only-the-page-shows-it));
  no install takes anything from it. He can narrow the lookup: without its two outer rings, the project's other repositories and
  every other Ansible repository, most of that is closed, and more fragments stay named and not merged. Also chosen by the
  builder: a version outside the declared dependency is not merged, a Bastion's catalogue merges nothing, the search does not
  find options that are taken over, and nothing is fetched for it. `ansible-galaxy` and `ansible-doc` ran on 2027-01-02. Not
  measured: the time the lookup takes on a large installation.
- **A remote of an archive can accept keys that have expired since** (SRF-EXPIREDARCHIVE-1, landed with chain 37;
  [Q-RPM-14500](../spec/formats/rpm.md#q-rpm-14500--a-remote-of-an-archive-accepts-keys-that-have-expired-since-by-a-setting-of-its-own)):
  the advanced setting of an RPM or a Debian remote, off by default, with a warning as long as it is on. It is the first setting
  that relaxes a check of a signature
  ([H-5110](../security/deb-remote.md#h-5110--a-remote-that-accepts-expired-keys-has-no-expiry-to-bound-a-lost-key)). An expired
  key verifies what it signed while it was valid; a revoked or weak key still verifies nothing. Why: once the only key of an
  archive has expired, the way out was to remove the keys, which checks less. Four points to know: switched off again, what an
  expired key verified is verified again, and the change is refused as `expired` where every key has expired; the remotes of the
  well-known registries keep it off; a restore to an earlier state can bring the setting back, with its warning; and the audit
  event names the format's block of settings, not this one (read, not run). He can reverse it.
- **A signature whose key Quader does not read is "not supported", also beside a key that fails** (SRF-SIGSTOREP384-1, landed
  with chain 37; [Q-SIG-8751](../spec/signatures.md#q-sig-8751--a-key-quader-does-not-read-is-named-not-called-weak)). Where a
  signature's hint names a key Quader does not read and no key the check holds verifies the signature, the page says "not
  supported" and not "invalid", also beside a named key that does not match; a key that verifies wins over the unread one. It is
  the builder's choice, and he can reverse it. Genuine signatures of P-384 and P-521 keys read as invalid before and verify now.
  Not verified: what newer versions of cosign write for a certificate with a P-384 key, and the bundles of hosted key services;
  both need requests to public hosts.
- **An Alpine package that is stored and marked keeps its origin** (SRF-APKFILLINFO-1, landed with chain 37;
  [Q-APK-16631](../spec/formats/alpine.md#q-apk-16631--a-fetched-package-an-upload-would-refuse-for-its-entry-is-served-and-marked-and-its-texts-are-not-kept)).
  A fetched package whose entry an upload would refuse is served, and its row keeps only what names the file. The decision had
  the origin empty too; the development agent kept it where it is a valid package name, since Alpine's advisories are matched by
  the origin, and a subpackage would otherwise be judged by its own name. Not run: such a package against the real database. A
  package stored before keeps its texts until it is fetched again. He can reverse it.
- **The test of a slow Valkey leaves out the time its machine gave it no CPU** (SRF-VALKEYBOUND-2, landed with chain 37;
  [Q-HA-12860](../spec/ha-and-helm.md#q-ha-12860--a-call-under-a-slow-valkey-is-held-to-command_timeout-by-the-time-the-process-ran)).
  The bound itself did not change. Its limit: a command that is held 500 ms too long is missed in a run whose stalls cover about
  350 ms of it; a unit test holds the mechanism without load. The next failure's log tells a fault of the client from a starved
  runner. He can reverse it.
- **A file of a remote is read by everybody while it arrives** (SRF-RANGEWAIT-1, landed with chain 38;
  [Q-REPO-13400](../spec/repositories-and-proxy.md#q-repo-13400--a-file-is-read-while-it-arrives-by-every-request-of-the-replica-that-fetches-it),
  [Q-REPO-13410](../spec/repositories-and-proxy.md#q-repo-13410--everything-but-a-files-last-64-kib-may-leave-before-the-checks-to-a-part-as-to-the-whole),
  [Q-REPO-13420](../spec/repositories-and-proxy.md#q-repo-13420--a-reader-holds-the-spooled-file-until-it-ends-each-write-within-a-minute)).
  On the replica that fetches a file, a request for a part of it and every further client get its bytes as they come; its last
  64 KiB leave only once the file is checked and stored. Where Quader refuses the file, whoever has begun is cut off, and the
  others hear the reason. Why: a client that asked for a part got no byte before the whole file had arrived, and gave up on a
  slow upstream (seen with dnf5 and a package list of 36 MB). What stays: a file above 16 MiB that no check of its format reads
  streams to the first client only; a request that reaches another replica waits up to 120 seconds and then fetches the file
  again; and a client that joins a part of a refused fetch with parts of a later one holds bytes of both
  ([H-5111](../security/remote-repositories.md#h-5111--parts-of-a-refused-fetch-and-of-a-later-one-can-meet-in-one-client)). A
  reader must keep a minimum pace, and since SRF-ARRIVINGHOLD-1 (chain 44, its item below) what it reads counts toward its
  caller's share of the spool. While the object store is down the readers get the checked file from the spool. Not run: any real
  client. He can reverse it.
- **Maven's archetype catalogue is computed, and an upload of one stays refused** (GAP-73a, landed with chain 38;
  [Q-MVN-5720](../spec/formats/maven.md#q-mvn-5720--a-repositorys-archetype-catalogxml-is-computed-from-what-the-caller-can-fetch-in-every-class)).
  A local repository lists the archetypes it holds, a remote its upstream's catalogue without what it would refuse that caller,
  a virtual its members' parts. The development agent had refused the catalogue on 2026-12-13. A caller who may not fill a
  remote sees only what the remote holds. The catalogue alone may pass 4 MiB: it is read as a stream of at most 128 MiB and
  1,000,000 entries. An archetype stored before the change is not listed until its JAR is removed and stored again
  ([H-5109](../spec/formats/maven.md#h-5109--an-archetype-stored-before-the-mark-or-one-its-upstream-no-longer-lists-is-missing-from-the-catalogue)).
  Where the figures come from: a copy of Maven Central's catalogue of 2025-08-16 that lay on the build host, 17 MB with 69,346
  entries. Maven 3.9.16 with the archetype plugin 3.4.0 read the catalogue through a virtual repository and made a project;
  every repository of that run was mirrored to the builder's own stack, and the proxy logged six requests, all for that stack.
  That setting and that log are the evidence that nothing went to a public host; the network was not captured. Not verified: the
  plugin's built-in list for the case without a catalogue, and that the new column comes back from a backup has no assertion of
  its own. He can reverse it.
- **What Quader keeps of a remote Ansible collection or role goes with its archive** (SRF-ANSIBLELEFTOVER-1, landed with chain
  38;
  [Q-ANS-14850](../spec/formats/ansible.md#q-ans-14850--what-a-remote-keeps-beside-an-archive-goes-with-the-last-of-what-it-was-read-from)).
  When a cached archive is removed, its version leaves the list in the same step. The upstream's deprecation of a collection and
  the description, facts and README of a role go with the last of the archive and the stored document they were read from. All
  of it comes back when the archive is fetched again, its documentation too. Why: a version without a file stayed listed.
  Limits: a role's facts are matched to a stored lookup by owner and name
  ([H-5112](../spec/formats/ansible.md#h-5112--the-facts-of-a-role-are-matched-to-a-stored-lookup-by-owner-and-name)), which is
  dormant with the public Galaxy. Not run: a real client and real role archives; the order of the locks beside a cleanup is
  shown since chain 90 (a removal waits for the cleanup, in both orders); not run: a fill of a role lookup beside a removal. The
  pictures of the state after the change were made by deleting rows of the seed; the integration test shows the removal itself.
  He can reverse it.
- **What a remote could not read is read again after an upgrade** (SRF-REREAD-1, landed with chain 39;
  [Q-STOR-8750](../spec/storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)).
  Once for each release, and after a change of the reader's limits, the task `describe` reads every file a remote marked as
  unread once more, from Quader's own store and never from the upstream. It runs when a worker starts and daily. Where the
  reader takes the file now, its version gets its facts and can be promoted. A file that stays refused only gets the new stamp.
  Seven formats mark such files: Alpine, Debian, Maven, npm, pub, PyPI and RubyGems. Why: a version kept its missing facts, and
  its copy was refused for a reason that no longer held. Shown by a run: a second pass queues nothing, an older release leaves a
  newer stamp alone, and the second read ends as a first fetch does; from the task to the filled version it was run for npm, and
  since chain 90 the second read for Alpine, Cargo and Composer too, where nothing is removed, fetched, announced or charged on
  the way. Not run: RPM's second read. The task does not wait until every replica runs the new version. Finding the due files
  took 11 ms a batch in a database of 1.6 million properties (measured once). Not run: a running installation. To know: a run of
  `describe` that is interrupted goes on where it stopped, and what came before that place waits for the next daily run; it was
  so before. He can reverse it.
- **Three small bounds** (GAP-37, landed with chain 39;
  [Q-IMP-5040](../spec/import.md#q-imp-5040--a-sources-document-is-decoded-within-a-bound-on-its-nesting-and-on-the-values-the-importer-keeps),
  [Q-STOR-8790](../spec/storage.md#q-stor-8790--an-anonymous-callers-upload-sessions-belong-to-its-address),
  [Q-API-7100](../spec/api-and-ui.md#q-api-7100--a-decode-stopped-by-its-deadline-is-a-busy-server-not-a-refused-image)). The
  import from another registry checks a package's document before it decodes it: 64 levels of nesting, and 2,000,000 values in
  the levels it keeps one by one. A package over that is reported with `source_error`, and the import goes on. A plain bound
  would refuse large real packages: one of npm with 4,997 versions holds 554,961 values in its short document, of which 50,117
  count this way. The upload sessions of a caller without a credential belong to its address. No request reaches that today,
  since such a caller never writes (R-AUTHZ-003); the plan chose to build it all the same. A picture that a busy server could
  not decode in time is answered with `503 server_busy`, and the person reads "The server is too busy to process the image right
  now. Try again in a moment." instead of the advice to choose a simpler one. Found beside it and fixed: a Dart remote refused a
  listing with many entries as nested too deeply. He can reverse each.
- **What a Bastion and its token are believed** (GAP-7, landed with chain 39;
  [Q-BAS-15530](../spec/bastion.md#q-bas-15530--an-answer-that-names-another-caller-is-passed-on-and-not-kept),
  [Q-BAS-15531](../spec/bastion.md#q-bas-15531--a-contact-counts-as-a-deployment-only-from-the-networks-its-registration-lists),
  [Q-BAS-15532](../spec/bastion.md#q-bas-15532--the-feeds-empty-answer-carries-the-main-installations-time),
  [Q-BAS-15533](../spec/bastion.md#q-bas-15533--the-tokens-of-a-deleted-registration-stay-known-as-revoked-in-a-table-of-their-own)).
  Once a registration lists its networks, a Bastion that calls from any other address is no longer counted as a deployment, and
  the card warns of it; a deployment whose network nobody listed takes the full figures beside the others, so every network
  belongs in the list. While a registration lists none, every address counts as before
  ([H-2480](../security/bastion.md#h-2480--a-stolen-bastion-token-counts-as-one-more-deployment-through-another-base-url-of-the-main-installation)).
  The use of a deleted Bastion's token shows in the audit log as "Token rejected", at most once an hour, for as long as ended
  tokens are kept (90 days by default); the name of the registration is free at once. A Bastion keeps nothing of an answer that
  names another caller than the request (no client is known that causes it), and it takes the time of the main installation for
  its feed instead of its own clock. Why such a Bastion is only not counted, and not refused: one whose address changed would
  stop serving. Shown by a run: the migration, the audit event and each new test, which failed before its fix; what a Bastion
  does with an answer for another caller was run in unit tests only. He can reverse each.
- **A download link needs the token it was made with** (GAP-10, landed with chain 39;
  [Q-EP-11780](../spec/endpoints.md#q-ep-11780--a-grant-carries-two-macs-one-checked-without-a-lookup-one-over-the-tokens-stored-hash)).
  The signature of a link covers the stored hash of its token too, so whoever copied the installation's key ring alone makes no
  link. Download links handed out before the upgrade stop working; they live five minutes by default, and a client asks for a
  new one. With it, the address policy reads the IPv4 address in a NAT64 prefix of every length the standard names (`/32`,
  `/40`, `/48`, `/56`, `/64`, `/96`), not of `/96` alone. That matters only in a cluster that translates addresses and lists its
  prefix. Shown by unit tests and one request against the database. He can reverse each.
- **A signed R package with files its signature leaves out reads "Not verified: files without a signature"** (GAP-36, landed
  with chain 39;
  [Q-CRAN-5270](../spec/formats/cran.md#q-cran-5270--a-signature-that-leaves-files-of-the-package-out-is-not-verified-and-says-which),
  [Q-CRAN-5271](../spec/formats/cran.md#q-cran-5271--a-direct-remote-lists-what-it-stores-to-a-caller-who-may-not-fill-it)). R's
  list of sums names no hidden file, so such a package read "Verified" although nobody had signed those files. Now the page and
  a signature gate say why, and the technical details name the first three. The package is taken, and its signature is not
  called invalid, because R's own build tool keeps such files. A repository that serves only verified packages refuses it. A
  signature stored as verified before the upgrade is not checked again. A reader who may not fetch new packages through a CRAN
  remote is listed what the remote stores, no longer entries whose download is refused. Rendered and looked at by the
  development agent; not run: a real R client. He can reverse each.
- **A Debian remote's rules read a file's name whatever its case** (GAP-41, landed with chain 39;
  [Q-DEB-11860](../spec/formats/debian.md#q-deb-11860--a-pool-files-name-is-read-whatever-its-case)). `hello_1.0_amd64.DEB`
  meets the rules of `hello`. A name of another form, as some public archives use, gives no package and stayed undecided. The
  plan had wanted every such name refused; that refuses source packages and those archives' own files, so it was not built.
  SRF-DEBNAMEFORM-1, landed with chain 40, decides such a file by its package (its own item below). Shown by unit tests. He can
  reverse it.
- **A remote for VS Code extensions trusts the keys and hosts it was given** (GAP-35, landed with chain 40;
  [Q-VSX-9660](../spec/formats/vsx.md#q-vsx-9660--a-remotes-upstream-keys-say-who-may-sign-and-the-preset-carries-open-vsxs),
  [Q-VSX-9661](../spec/formats/vsx.md#q-vsx-9661--a-redirect-leads-only-to-the-upstreams-host-and-its-extra-hosts),
  [Q-VSX-9662](../spec/formats/vsx.md#q-vsx-9662--the-release-age-has-exceptions-by-exact-extension-id),
  [Q-VSX-9663](../spec/formats/vsx.md#q-vsx-9663--the-connection-test-reads-the-signing-key-and-offers-it)). A new remote of
  Open VSX starts with that registry's one key in its settings and stores a signed extension only when a key of its settings
  verifies it. Why: until now the key came from the upstream it vouches for. Read on 2026-12-26 for 120 versions of 20
  extensions; a sample: all of them name that one key. **If the registry changes its key,** the remote refuses new versions with
  a code of their own, and the connection test, which has the new stage "Signing key", shows the new key and offers it with one
  click; what is stored stays served. A version without a signature is still taken and says so. A redirect leads only to the
  registry's own host and the repository's further hosts. A list in the advanced settings lets single extensions pass the
  minimum release age. A remote that exists already has no key until one is added. The pictures were made for him at 19:59 that
  day; they hold nothing back. Not run: a real editor, the end-to-end set `vsx`, and the check of a real signature of the
  sample. He can reverse each: without the key in the choice, new remotes trust the registry's word as before.
- **A Debian mirror keeps the files a desktop and Ubuntu's command-not-found ask for** (GAP-74, landed with chain 40;
  [Q-DEB-12660](../spec/formats/debian.md#q-deb-12660--a-mirror-keeps-the-dep11-and-cnf-files-its-releases-list-without-a-setting)):
  the software catalogue's metadata and icons and the lists of commands, for the architectures it mirrors, without a setting.
  Why: an update reported errors while the upstream was away, although every package installed. **The gap is narrowed, not
  closed:** the mirror keeps no `Contents-*` files, so a machine with `apt-file` still gets errors then
  ([H-628](../spec/formats/debian.md#h-628--an-offline-mirror-fails-the-update-of-a-client-with-apt-file)). Shown by a run
  against the test's upstream, stopped; not run: a real apt client. He can reverse it towards a setting, which was weighed and
  not taken for a few small files.
- **After a failover or a restore the download links may be off** (GAP-12, landed with chain 40;
  [Q-STOR-9110](../spec/storage.md#q-stor-9110--a-post-restore-switches-the-links-off-unless-it-found-every-copy)). `quader
  admin post-restore` asks the store for every copy anyway; unless it finds them all, it switches the download links of the
  whole installation off, and one missing copy is enough. Every download then goes through Quader. **An administrator switches
  the links on again**; the command's output, the settings page, the audit log and the manual say so. Why: a link sent a client
  to a file that had not arrived, and the client took the store's `404` for good, where Quader answers `503`. Shown by a run:
  before, the download was sent to the missing object; after, it answered `503` and the settings showed the links off. Since
  chain 90 a Bastion's download in that state is shown by a run too. He can reverse it towards marking the missing copies, which
  was not taken because the repair looks at the copies that count as present.
- **Every search finds a name that is misspelled by a letter** (GAP-67a, landed with chain 40;
  [Q-API-7500](../spec/api-and-ui.md#q-api-7500--the-kinds-read-row-by-row-compare-the-text-with-the-names-themselves),
  [Q-API-7501](../spec/api-and-ui.md#q-api-7501--a-list-in-the-order-of-the-name-answers-similar-names-only-when-no-name-holds-the-text),
  [Q-ANS-20240](../spec/formats/ansible.md#q-ans-20240--the-documentations-similar-names-come-from-the-vocabulary-which-its-writer-fills)):
  projects, repositories, people, groups, service accounts, tokens and the documentation of Ansible collections, with one letter
  missing, added or wrong. It was reliable from about six letters; the second part of the package, GAP-67b with chain 43, finds
  shorter words and swapped letters too (its item below). Similar names are shown only where nothing holds the text, or below
  what does. **What the Enter key takes changed with it, beyond the plan:** in a field for a person or a group it no longer
  takes the only match when that is merely similar, so a rule never names somebody else than was typed; in the audit log's
  search it takes the first match that holds the text. Documentation stored before the upgrade is found by a misspelling only
  once it is built again. The filters of the admin area's lists and a Bastion's own searches are unchanged. Rendered and looked
  at by the development agent. He can reverse each.
- **A Debian remote's rules decide a package file whatever its name is** (SRF-DEBNAMEFORM-1, landed with chain 40;
  [Q-DEB-17210](../spec/formats/debian.md#q-deb-17210--a-package-file-of-another-name-is-decided-by-the-package-its-index-or-its-control-data-names),
  [Q-DEB-17220](../spec/formats/debian.md#q-deb-17220--a-package-file-below-dists-is-delivered-as-one-of-the-pool),
  [Q-DEB-17230](../spec/formats/debian.md#q-deb-17230--the-package-of-a-removed-cached-file-is-read-from-its-version)). It
  closes the gap that was live on remotes of some public archives. The package is the one the archive's index names and, once
  the file is stored, the one its own control data names. **A file no index lists:** in the mode `onlyAllowed` it is refused
  with `403` and nothing is asked upstream; where a block stands in the mode `allExceptBlocked` it is fetched, held back and
  decided by its control data, and refused with `404` when those cannot be read; without rules it is delivered as before. A
  client that asks before the index is read waits for it, 10 seconds at most. An archive that keeps its packages below `dists/`
  could not be used through a remote and now can. A version leaves the list together with its cached file. **Not cleaned up:** a
  version that a running installation already lists without its file stays listed. Shown by runs against built archives, each
  red before its fix; derived and not run: that every public archive measured on 2026-12-24 keeps working. Not run: a real apt
  client and the end-to-end set `deb`. He can reverse each.
- **A name a local repository claims is hidden on the package screens and in the finds too, not only in the files** (the bundle
  SIGHT, landed with chain 40;
  [Q-REPO-18850](../spec/repositories-and-proxy.md#q-repo-18850--the-package-screens-show-a-claimed-name-of-a-remote-to-who-manages-it-and-where-a-pin-rule-serves-it),
  [Q-MAL-26850](../spec/malware-scanning.md#q-mal-26850--what-shows-a-stored-file-through-malwares-scope-leaves-out-a-claimed-name-of-a-remote),
  [Q-MAL-26860](../spec/malware-scanning.md#q-mal-26860--a-filter-of-the-finds-is-met-by-a-file-the-caller-sees),
  [Q-MAL-26870](../spec/malware-scanning.md#q-mal-26870--the-scan-controllers-queue-and-the-oldest-checks-name-a-file-the-caller-sees),
  [Q-NUGET-13580](../spec/formats/nuget.md#q-nuget-13580--files-through-a-virtual-repository-routes-a-symbol-file-by-its-routing-name),
  [Q-STOR-9230](../spec/storage.md#q-stor-9230--a-trash-request-asks-whether-the-caller-sees-the-repository-not-the-path)). What
  a remote stored of such a name is served to nobody, unless a virtual repository's pin rule leaves the name to the remote; now
  the package screens, the suggestions, the malware finds, a file's status, the signature findings, the refused downloads and
  the gate's preview leave it out too. Who manages the remote still sees it, to delete it, and so do readers of a virtual
  repository that pins it, on the package screens. **What he would notice:** an instance auditor who does not manage the remote
  no longer sees the malware finds of those files either, as in the files view. The other way, finds that stay visible as a
  security matter, was weighed: the file reaches nobody, and a reader would learn from a find what the files hide. Closed with
  it: a filter of the finds is met only by a file the caller sees; the scan controller's queue and its oldest checks name only
  such a file, else "A file"; a symbol file on the files view of a virtual repository follows claims and pin rules; and who may
  deploy only part of a repository finds its own entries in the trash below a path too. No migration, no setting, no new screen.
  Each was shown by a test that failed before its fix. Read and not run: the vulnerability screens probably still listed such a
  name; they leave it out with chain 81 (SRF-VULNCLAIM-1). He can reverse each.
- **Under `require` a Go remote hands out no stored version its checksum database never verified, on any road**
  (SRF-GOFILESGATE-1, landed with chain 41;
  [Q-GO-10790](../spec/formats/go.md#q-go-10790--the-formats-serve-check-holds-every-route-to-require),
  [Q-GO-10791](../spec/formats/go.md#q-go-10791--a-stored-file-the-database-has-not-verified-is-403-go_not_verified),
  [Q-GO-10792](../spec/formats/go.md#q-go-10792--a-lookup-verifies-every-stored-file-of-the-version)). Until now Go's own
  address asked for the record, and the files address and a copy did not. Such a file answers `403 go_not_verified`, which names
  what is missing and what helps; the copy dialog shows it. Why the check stands in the format and not at each road: a road that
  is added later is covered too. The price is one more statement for each stored file served. A download through the remote's Go
  address has the version checked, and a check compares every stored file of the version. What stays open: a `.mod` is compared
  when it is stored and at a check, not each time it is served
  ([H-5117](../spec/formats/go.md#h-5117--a-mod-is-compared-when-it-is-stored-and-at-a-lookup-not-when-it-is-served)). Shown by
  a run: without the new check the files address and a copy handed the files out. Read only: the signed link, the download link,
  the hold and a deploy by checksum. He can reverse it.
- **An artifact that carries broken archives as its test data can be checked for malware** (SRF-SCANBROKENINNER-1, landed with
  chain 41;
  [Q-MAL-26930](../spec/malware-scanning.md#q-mal-26930--a-broken-file-inside-an-artifact-is-checked-as-the-file-it-is)). Until
  now one broken archive inside ended the check of the whole artifact as "Not checkable", and where only checked artifacts are
  served it was refused. Now the scanner gets the broken file as it lies there, and the check goes on; what was found before the
  break counts. Why: a client unpacks exactly those bytes, and what comes after them was handed to nobody. The artifact's own
  broken archive, and every limit, answer as before. What stays open: what only a repair of a damaged inner archive would bring
  out is checked as far as the scanner reads the raw file
  ([H-5118](../security/malware-scanning.md#h-5118--a-broken-archive-inside-an-artifact-is-read-no-further-than-clamav-reads-it)).
  Stored verdicts change with the next scan. Not run: the end-to-end case, and a real image with a toolchain inside. He can
  reverse it.
- **A package fetched first through a new RPM remote keeps its epoch** (SRF-RPMEPOCHCACHED-1, landed with chain 41;
  [Q-RPM-20090](../spec/formats/rpm.md#q-rpm-20090--a-cached-package-no-row-names-is-identified-by-its-header),
  [Q-RPM-20100](../spec/formats/rpm.md#q-rpm-20100--before-a-fetch-a-block-on-the-file-names-version-waits-for-the-stored-file),
  [Q-RPM-20110](../spec/formats/rpm.md#q-rpm-20110--a-cached-package-whose-header-does-not-read-is-stored-and-marked)). The
  first packages a client asks for are stored before Quader has read the folder's metadata, and got the version of their file
  name, which has no epoch: one package showed two versions, and a mended one could be refused as if it were not. Now the
  package's own header names it, and a block that rests on the file name's version alone waits for the stored file, which
  decides. The price: a package that is blocked in the end is fetched first. **Still refused on the file name's version:** a
  package that is never stored, because the remote passes packages through or the object store does not answer. **What stays
  open** ([H-5120](../spec/formats/rpm.md#h-5120--a-cached-package-can-keep-the-version-of-its-file-name)): a package whose
  header Quader could not read, or whose row went away during its fetch, keeps its file name's version until its cached file is
  removed. Versions stored before this are not corrected. Read only: the count in report mode, and the retry after a deadlock.
  How the distributions' advisories state epochs was measured on 2027-01-01 (SRF-EPOCHMEASURE-1); what it found is mended with
  chain 88 (SRF-ROCKYEPOCH-1, SRF-ALMAMODULES-1). He can reverse it.
- **Which keys of a Sigstore signature verify** (SRF-RSASIZES-1 with SRF-ED25519LATER-1, landed with chain 41;
  [Q-SIG-14380](../spec/signatures.md#q-sig-14380--a-key-gives-a-sigstore-signature-one-answer-wherever-it-is-known)): an RSA
  key of any size from 2,048 to 8,192 bits, by key and by certificate, and an Ed25519 key also when it is added after the
  signature was stored. Why: the check and the trust step held the same key to different rules, so a genuine signature stayed
  untrusted. It amends two decisions of the development agent of 2026-12-25 (Q-SIG-8750, Q-SIG-8751). What stays open: a
  Sigstore identity as the anchor knows an RSA certificate of the three usual sizes only
  ([H-5121](../security/artifact-signatures.md#h-5121--a-sigstore-identity-anchor-knows-an-rsa-certificate-of-the-three-usual-sizes-only));
  no signer that makes another is known. **The library's line on standard error is documented, not removed**
  (SRF-SIGSTORESTDERR-1). Nothing more is built for it, by decision of 2026-12-29: it goes with the library's release that drops
  the line. **A test with real samples** (SRF-REKORV2CURVE-1): three bundles of the signing project's public conformance suite,
  kept unchanged, are `valid`. For the two that sign a message it shows that the signature and its time are proven, not that it
  matches its artifact, since the suite's artifact is not kept. He can reverse it.
- **A find of malware stays until a check finds nothing or somebody releases the file** (SRF-FAILEDOVERINFECTED-1, landed with
  chain 41; [Q-MAL-26970](../spec/malware-scanning.md#q-mal-26970--a-find-stays-until-a-check-finds-nothing-or-a-release)).
  Until now a later check that failed, or that could not read the file, replaced the find, and the file was served again where
  unchecked files are served. Now that check stands beside the find: the file's page, the details of the mark and the opened
  find say when it was and why it changed nothing. Why: a failed check says less than a match in the same bytes. **The price:**
  a false positive whose later checks fail or meet a limit stays refused until one reads the file and finds nothing, or an
  auditor releases it. A change of the scan limits checks a kept find again too (SRF-KEPTFINDLIMITS-1, chain 83). Shown by a
  run: before, the download went from `403` to `200` after a failed check. Rendered and looked at by the development agent. One
  migration, 00375. He can reverse it.
- **`terraform login` and `tofu login` work while the client still holds a token that has run out** (SRF-TFLOGINSTALE-1, landed
  with chain 41;
  [Q-AUTH-13850](../spec/identity-and-authentication.md#q-auth-13850--a-login-is-not-stopped-by-the-credential-it-replaces)).
  The document a client reads first answers a refused token as it answers a caller without one, where the endpoint offers that
  login; the refusal still counts against guessing and stands in the audit log. An ended session of the browser no longer stops
  the approval page. **What he would notice:** `init` with such a token at a repository that is not public says that the host
  offers no registry, where it was a `401`; the guide's table of errors has the row. With a verified client certificate a
  refused token is answered as anonymous there, never as the certificate's subject; the download limits record such a request as
  anonymous; and on a closed endpoint that offers no login the browser's step answers `401` to a signed-in browser too, where it
  was `400`. Shown by a run of the whole login against the server. **Not run:** a real `terraform` or `tofu`. He can reverse it.
- **A version copied out of a remote keeps its public findings when its name is claimed** (SRF-COPYFINDINGS-1, landed with chain
  41;
  [Q-VULN-9560](../spec/vulnerability-scanning.md#q-vuln-9560--a-version-copied-out-of-a-remote-is-matched-whatever-the-claims-say)).
  Until now a claim, an automatic one too, made every version of the name internal: the copy's findings ended without a triage,
  and a blocked copy could be downloaded. Now a claim makes internal only the repository's own versions. Why: a claim says whose
  name it is here, and nothing about bytes that came from the upstream. One name can therefore show findings on its copies and
  "internal" on its own versions. The audits of clients are unchanged (the question above). A mark that ended can act for a
  minute more. Shown by tests that failed before the fix; since chain 90 a copied Debian package is shown to be matched by its
  source; Alpine and RPM take no copies out of a remote. No migration, no screen. He can reverse it.
- **A zip package whose headers disagree about a file is refused instead of stored** (SRF-ZIPDESCRIPTOR-1, landed with chain 42;
  [Q-ARCH-20740](../spec/architecture.md#q-arch-20740--the-shared-zip-reader-refuses-a-member-whose-headers-or-data-descriptor-disagree)).
  A zip says in more than one place how a file is compressed, how long it is and whether it is encrypted; until now only the
  sizes were compared, and only in two of these places. Why: what a reader finds by the directory and what one finds front to
  back must be the same archive. A file whose sizes stand behind its data costs one more read. **What he should know:** an
  advisory archive of the vulnerability sync that breaks the rule now ends the whole run of its ecosystem (`archive_limit`),
  where before only the one record was rejected; the sync's status shows it. Looked at among real archives: 8,231 in the caches
  of the build tools on the development machine, with 2.67 million files, and archives written with eight archivers, to a file
  and into a pipe; none is newly refused. Not looked at: a CRAN package for Windows, and a Composer archive as a code host
  serves it. What stays open: at the upload the files are not unpacked to check what their headers state
  ([H-5124](../spec/architecture.md#h-5124--a-zips-members-are-not-inflated-at-the-upload-to-check-what-their-headers-state)).
  NuGet's own reader has these rules since chain 88 (SRF-NUPKGSIZE-1). He can reverse it.
- **A virtual repository serves a file from its next member when the first one cannot check the copy it holds**
  (SRF-VIRTUALCACHE502-1, landed with chain 42;
  [Q-REPO-24640](../spec/repositories-and-proxy.md#q-repo-24640--a-member-whose-check-of-a-stored-item-fails-is-passed-over-as-one-whose-fetch-fails)).
  Until now such a failed check ended the download with `502`, though the same failure at a file the member did not hold let the
  search go on. When no member serves the file, the first failure is the answer, as before. Why: a virtual repository exists so
  that one member's trouble is not the client's, and what the client gets passed another member's check. It reaches three
  formats: Go, where the checksum database contradicts the file, and under `require` also where it cannot be asked, lacks the
  version or none is named; npm, only with `serveRemovedVersions` off; and Ansible Galaxy, where no digest is recorded and the
  version's document cannot be read. Shown by a run for Go: with the checksum database down a virtual repository of two members
  answered `200` from the second, and one with a single member `502`; a file the database contradicts wrote one security event.
  Since chain 90 it is shown by a run for npm and Ansible Galaxy too. The files address of a virtual repository goes on the same
  way since chain 44 (SRF-FILESWALKON-1, its item below). He can reverse it.
- **A block after refused requests holds on every replica, also when Valkey fails while it is set** (SRF-BLOCKDELAY-1 with
  SRF-BLOCKMARKERLOST-1, landed with chain 42;
  [Q-LIM-10040](../spec/usage-and-limits.md#q-lim-10040--a-block-valkey-did-not-take-stays-due-and-is-recorded-once-valkey-holds-it)).
  Until now such a block stood on one replica alone and ended there too once Valkey answered, while the list showed it as
  active. Now it is sent again until Valkey holds it, with its original end. The requirement names the time a block begins: the
  second flush after the refusal, at most two flush intervals and a round trip later. **While a block waits for Valkey it is in
  no list and cannot be lifted.** Why: a lift through another replica cannot reach a waiting block, so it would be set again
  after somebody lifted it. Not verified: a real Valkey that fails at exactly that flush; a unit test's store stood for it. It
  is a decision of the development agent and stands until he objects.
- **A remote of an archived Debian suite can serve releases that have expired** (SRF-DEBVALIDUNTIL-1, landed with chain 42;
  [Q-DEB-23060](../spec/formats/debian.md#q-deb-23060--a-remote-of-an-archive-takes-releases-past-their-valid-until-by-a-setting-of-its-own),
  [Q-DEB-23061](../spec/formats/debian.md#q-deb-23061--a-member-that-takes-releases-past-their-valid-until-gives-the-virtual-repository-no-date),
  [Q-DEB-23062](../spec/formats/debian.md#q-deb-23062--the-connection-test-states-the-valid-until-and-fails-on-one-that-has-passed)).
  A second checkbox in the advanced settings, **Accept releases past their Valid-Until** (`deb.acceptExpiredReleases`), beside
  the one for expired keys: off by default, only with keys, with a standing warning while it is on. Until now the only way was
  to remove the keys, which ends the check of the signature; with the checkbox the signature, the suite's name and the age
  against the newest release seen are still checked. A virtual repository takes no date from such a member. With the setting
  off, a refused release now names its date and the setting, and a mirror goes on with its other suites. **What he should
  know:** the hint before the remote is saved comes only with the presets that ask for a suite, today the three of Ubuntu; for
  an archive's own address it comes with the first refused fetch. Since chain 89 Debian's archive of old releases is a preset
  too (SRF-DEBARCHIVECHOICE-1). Since chain 89 switching the setting off withdraws a stored release past its date
  (SRF-DEBEXPIREDOFF-1). What stays open: with the setting on, a release that something on the way holds back or replays is not
  noticed
  ([H-5126](../security/deb-remote.md#h-5126--a-remote-that-takes-releases-past-their-valid-until-does-not-notice-one-held-back-or-replayed)).
  Rendered and looked at by the development agent. Not run: a real archive and a real apt client. He can reverse it.
- **A partial download and a download link take a checked copy first, and a large copy counts toward its caller's limits**
  (GAP-6, landed with chain 42;
  [Q-STOR-15180](../spec/storage.md#q-stor-15180--a-read-quader-does-not-check-takes-a-verified-copy-first),
  [Q-STOR-15190](../spec/storage.md#q-stor-15190--what-a-copys-job-fetches-is-charged-to-who-asked-for-the-copy)). Where a file
  lies in several object stores, a read whose bytes Quader does not check took the first store's copy, also when nobody had read
  that copy yet. Such a read may now leave the nearest store until its copy was checked. What a copy that runs as a job fetches
  from an upstream was charged to nobody; now it is charged to the user, the technical token or the CI project that asked for
  it, by the limits of the moment. An administrator counts as one also with a token that carries less. On an installation whose
  worker is a replica of its own the charge takes effect with chain 43, since large copies did not run there before
  (SRF-WORKERCOPYHOST-1, its item below). He can reverse the order of the reads and the charge.
- **The malware check opens more of what lies inside an artifact** (GAP-24 with SRF-TARFIRSTHEADER-1, and GAP-25, landed with
  chain 43;
  [Q-MAL-32960](../spec/malware-scanning.md#q-mal-32960--a-compressed-file-and-a-zip-below-the-third-level-are-opened),
  [Q-MAL-32970](../spec/malware-scanning.md#q-mal-32970--the-first-headers-checksum-tells-a-tar),
  [Q-MAL-39080](../spec/malware-scanning.md#q-mal-39080--a-zips-member-is-opened-where-clamav-cannot-read-it),
  [Q-MAL-39090](../spec/malware-scanning.md#q-mal-39090--cpio-archives-and-lz4-lzip-and-compress-streams-are-opened)).
  Compressed files and zips are opened to the sixteenth level, where they were handed to ClamAV whole below the third; lz4, lzip
  and `compress` files and cpio archives are opened too; and of a zip's files Quader opens those ClamAV cannot read. **What he
  should know:** an artifact that holds a zstd file or an `ar` archive that deep, which read clean until now, can read "could
  not be checked", because nothing had read that content. Why not every kind inside a zip: real packages would be refused for
  their test data; of the archives looked at on the development machine the chosen rule newly refuses one. What stays open: an
  archive that ClamAV opens itself inside a zip, 7z, the binary form of cpio, and brotli
  ([H-2540](../security/malware-scanning.md#h-2540--a-zstd-stream-or-an-ar-archive-in-an-archive-clamav-opens-inside-a-zip-or-in-a-7z-is-read-by-nothing)).
  Opening every kind was measured again on 2027-01-01 and is not built: ten packages that are read today would be refused, Go's
  toolchain among them (SRF-ZIPMEMBERKINDS-1, closed). He can reverse each.
- **A large copy, move or restore also runs where the worker is a replica of its own** (SRF-WORKERCOPYHOST-1, landed with chain
  43; [Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)). Above 10,000
  items (`storage.delete.max_sync_items`) such an operation runs as a job, and with a worker of its own, as Quader's chart runs
  it, the job failed or refused the versions of a remote; nothing was copied and nothing was lost. Now it decides there what the
  request would, and the list of the downloads from upstreams names who asked for it. Shown by runs with two replicas. Not run:
  a source with a signature gate, and what Conan fetches on the way. A small copy that must first fetch from the upstream
  becomes such a job too since chain 45 (SRF-APICOPYUPSTREAM-1, its item below). He can reverse it.
- **A copied Go version that no checksum database verified says so** (SRF-GOCOPYLOOKUP-1, landed with chain 43;
  [Q-GO-16940](../spec/formats/go.md#q-go-16940--a-copy-of-a-version-no-checksum-database-verified-is-done-and-says-so),
  [Q-GO-16941](../spec/formats/go.md#q-go-16941--the-note-stands-at-the-version-and-the-same-copy-again-brings-the-record)). The
  copy is done; the preview and the report name it under the version and say what changes it, and the dialog stays open then.
  The same copy again brings the verification once the remote has it, where it did nothing before. Why not refused: a private
  module is in no such database, and copying one out of a remote is the ordinary case. Rendered and looked at by the development
  agent. He can reverse it.
- **Every search finds a short word with one slip** (GAP-67b, landed with chain 43;
  [Q-API-13410](../spec/api-and-ui.md#q-api-13410--a-word-one-edit-away-is-found-by-an-edit-distance-beside-the-trigrams),
  [Q-API-13411](../spec/api-and-ui.md#q-api-13411--a-misspelled-word-is-found-only-when-it-is-the-whole-text),
  [Q-UI-13410](../spec/api-and-ui.md#q-ui-13410--every-suggestion-that-only-resembles-the-text-says-similar-name)). One letter
  missing, too many, wrong or swapped with its neighbour, in a word of 4 to 41 characters; every suggestion that only resembles
  the text says "Similar name". **What he should know:** a text of four letters now also finds the words one letter apart from
  it, below every name that holds the text; and the database needs PostgreSQL's extension `fuzzystrmatch`, which the migration
  installs. What stays open: a slip in a text of several words finds nothing
  ([H-5128](../spec/api-and-ui.md#h-5128--a-misspelled-word-in-a-text-of-several-words-finds-nothing)). Rendered and looked at
  by the development agent. He can reverse each.
- **An Alpine package is held to its own list of files, and new upstream keys take effect at once** (GAP-15, landed with chain
  43; [Q-APK-22660](../spec/formats/alpine.md#q-apk-22660--a-v3-packages-data-are-held-to-the-file-list-of-its-adb-block),
  [Q-APK-22661](../spec/formats/alpine.md#q-apk-22661--a-stored-index-the-new-keys-do-not-verify-is-fetched-again-before-the-answer)).
  A package of the newer apk format whose files do not match the list it carries is refused, at an upload and from a remote.
  After a change of a remote's keys, an index the new keys do not verify is fetched again at the next request, where clients
  heard `502` for up to the index's period, 10 minutes by default. Not run: a real Alpine client, and two replicas. He can
  reverse each.
- **What one caller downloads through remotes counts toward its share of a replica's temporary storage** (SRF-ARRIVINGHOLD-1,
  landed with chain 44;
  [Q-STOR-21380](../spec/storage.md#q-stor-21380--a-callers-share-of-the-spool-covers-what-it-uploads-fetches-and-reads-while-it-arrives)).
  The setting `storage.spool.max_principal_percent`, which held a caller's uploads, now also covers the files Quader fetches for
  that caller and the arriving files it reads. **What he should know:** a caller beyond its share gets `503` with `Retry-After`
  for a download through a remote, and the answer says that the refusal is Quader's own and names the setting; a reader beyond
  it waits and gets the stored file whole. Callers without an account share by their address. Why not a faster minimum pace: it
  would cut real clients on slow lines. What stays open: several callers together can still fill the spool
  ([H-14](../spec/storage.md#h-14--one-principal-holds-its-share-of-every-replicas-spool-and-many-principals-together-the-whole)).
  Not run: what real clients do at that answer, a large copy that runs as a job, and the Bastion's own spool. He can reverse it.
- **An endpoint can serve the identity provider's user sync alone, and two smaller corrections of access** (GAP-33, landed with
  chain 44; [Q-EP-18010](../spec/endpoints.md#q-ep-18010--scim-is-a-route-family-of-its-own),
  [Q-CI-7080](../spec/ci-federation.md#q-ci-7080--the-usage-of-an-issuance-counts-the-audited-requests-and-says-so),
  [Q-TF-8650](../spec/formats/terraform.md#q-tf-8650--a-preset-lists-the-hosts-an-answer-names-not-those-a-redirect-reaches)).
  An endpoint with the surface `scim` serves the user sync and nothing else. **What he should know:** an endpoint with the
  surface `api` alone no longer serves it; his installation sets no further endpoint and no user sync, so nothing changes there.
  The details of an issued CI token say how many of its requests the audit log holds, and that allowed reads are counted only
  while `authz.audit.reads` is `all`; until now the number read as every use. The presets for a Terraform and an OpenTofu remote
  no longer list two hosts that no answer of their registries names; a download is redirected there as before. The issuance and
  the endpoint page were rendered and looked at by the development agent. Not run: a real identity provider. He can reverse
  each.
- **The files address of a virtual repository serves a file from the next member when the first one holds it back**
  (SRF-FILESWALKON-1, landed with chain 44;
  [Q-STOR-21500](../spec/storage.md#q-stor-21500--the-files-address-of-a-virtual-repository-goes-on-past-a-member-by-the-rule-of-the-formats-address),
  [Q-STOR-21501](../spec/storage.md#q-stor-21501--what-was-found-in-a-members-file-is-said-before-its-delivery-rules-let-a-files-read-go-on),
  [Q-GO-17100](../spec/formats/go.md#q-go-17100--a-version-not-verified-is-held-back-so-a-virtual-repository-goes-on)). The
  address the web interface and a Bastion use now goes on by the rule the package managers' addresses have. It goes on where a
  member withdrew the version, where a remote's delivery rules refuse it, where a version still waits for its check, and where a
  remote cannot check or find its stored copy. It ends at malware, a vulnerability block, the signature gate, a pending check
  and a local repository's lost file. When no member serves the file, the first failure is the answer, else the first refusal.
  Only members that hold the file are asked, so nothing is fetched. One difference stays: this address says what was found in a
  file before it asks the delivery rules. He can reverse it.
- **Sessions and the local sign-in** (GAP-9, landed with chain 44;
  [Q-AUTH-20120](../spec/identity-and-authentication.md#q-auth-20120--the-local-administrator-is-off-unless-the-configuration-turns-it-on-and-on-needs-a-password-file),
  [Q-AUTH-20121](../spec/identity-and-authentication.md#q-auth-20121--a-background-mark-of-the-ui-keeps-its-own-reads-from-counting-as-activity),
  [Q-AUTH-20122](../spec/identity-and-authentication.md#q-auth-20122--a-session-cookie-that-names-no-session-counts-as-a-rejected-credential),
  [Q-AUTH-20123](../spec/identity-and-authentication.md#q-auth-20123--a-worker-repeats-the-end-of-a-removed-provider-once-no-replica-lists-it-any-more),
  [Q-AUTH-20124](../spec/identity-and-authentication.md#q-auth-20124--a-signature-counter-that-does-not-grow-is-reported-not-refused)).
  **What he should know:** an open tab nobody uses no longer keeps a person signed in past the idle time, one hour by default
  with a warning five minutes before; who only reads for that long, without a click, a key or a scroll, is signed out too. A
  configuration written by hand has no local administrator unless it asks for one, and one that asks without a password file is
  refused at the start; a chart installation that names the Secret keeps the account, as his does. Groups that a removed login
  provider gave during an upgrade go once the old pods are gone. A cookie Quader never gave out counts as a refused credential
  of its address. A security key of the local administrator whose counter does not grow is let in, marked in the audit log, and
  raises the alert `QuaderSecurityKeyCounterStalled`. Why not refused: that account is the way back in during an outage. Not
  run: a real rollout and a hardware key. He can reverse each.
- **The signature gate's preview counts artifacts, not the files that go with them** (SRF-GATECLASSIFYAPI-1, landed with chain
  44;
  [Q-SIG-20770](../spec/signatures.md#q-sig-20770--every-role-that-holds-the-gate-binds-the-classification-to-the-format-host-it-builds)).
  Where the web interface and its API are a replica of their own, the preview counted signature files, attachments, layers and
  configs as unsigned artifacts, and a download or a copy of them there was refused. Now that replica judges as the others do.
  Nothing was handed out that the gate holds back. He can reverse it.
- **A copied Go version counts as verified only by the checksum database that verified it** (SRF-GOCOPYRECORD-1, landed with
  chain 45; [Q-GO-23370](../spec/formats/go.md#q-go-23370--a-record-carries-the-identity-of-the-database-that-made-it),
  [Q-GO-23371](../spec/formats/go.md#q-go-23371--a-copy-brings-a-record-only-of-the-target-versions-own-hashes-and-replaces-the-one-held),
  [Q-GO-23372](../spec/formats/go.md#q-go-23372--a-copy-again-brings-a-record-for-who-may-change-the-module),
  [Q-GO-23373](../spec/formats/go.md#q-go-23373--the-note-asks-for-any-databases-record-the-relay-for-its-own)). The record of a
  verification names its database, and a virtual repository counts only a record of the database it relays. A copy brings a
  record only with the version's own hashes, and a repeated copy brings one only for an owner of the module or who manages the
  target. **What he should know:** a Go remote whose checksum database is set by its key looks each stored version up once more
  at its next download, and a version copied earlier from such a remote is private at a virtual repository until it is copied
  again. A remote that names a known database by its name sees no change. He can reverse it.
- **A copy, a move or a restore that first has to ask an upstream runs as its job** (SRF-APICOPYUPSTREAM-1, landed with chain
  45; [Q-ARCH-33160](../spec/architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job)). Where
  the web interface and its API are a replica of their own, as Quader's chart runs them, such a small operation failed at every
  try. Now it is handed to the worker, as a large one is, and the trash can's row says what a restore left behind and why.
  **What he should know:** the management API can answer `202` with a job for a small copy too. Why not fetched by that replica
  itself: it holds the secrets of the sign-in and serves no client's fetch. Rendered and looked at by the development agent. He
  can reverse it.
- **The malware scanner's memory limit fits its slots** (SRF-SCANMEMPEAK-1, landed with chain 45;
  [Q-HA-19320](../spec/ha-and-helm.md#q-ha-19320--the-malware-scanners-memory-limit-holds-its-slots-at-the-bounds-of-the-walk),
  [Q-MAL-45550](../spec/malware-scanning.md#q-mal-45550--what-is-noted-for-a-further-read-is-bounded)). The container that reads
  the archives gets 1536Mi by default where it had 1Gi; its request stays. **What he should know:** his two scanner pods roll
  once. The chart refuses a limit that `config.malware.scanner.slots` does not fit and names the least that does; without the
  chart the scanner logs an error at its start and starts. Why not a smaller walk: artifacts that are read today would not be
  checkable. What stays open: the memory of `clamd` beside it is not held to the slots
  ([H-5100](../security/malware-scanning.md#h-5100--an-archive-can-need-more-memory-than-clamd-has), SRF-CLAMDMEMSLOTS-1). He
  can reverse it.
- **NumPy and Keras files and the chat template of a GGUF file are checked for code** (GAP-26, landed with chain 45;
  [Q-MAL-45600](../spec/malware-scanning.md#q-mal-45600--a-chat-template-is-malicious-by-the-names-its-code-uses),
  [Q-MAL-45610](../spec/malware-scanning.md#q-mal-45610--a-zip-with-arrays-or-a-configuration-beside-other-members-counts-only-where-it-is-malicious),
  [Q-MAL-45620](../spec/malware-scanning.md#q-mal-45620--a-keras-file-is-malicious-by-a-layer-that-carries-code)). **What he
  should know:** a GGUF, NumPy or Keras file that carries code is refused with a sentence that says what was found; an honest
  Keras model with a layer of that kind is refused too, until an auditor releases it. Why not judged further: the check cannot
  tell harmless code from harmful, an auditor can. What stays open: a name a template puts together while it is rendered
  ([H-5140](../security/malware-scanning.md#h-5140--a-name-a-chat-template-puts-together-while-it-is-rendered-is-not-judged)),
  and the forms
  [H-3062](../security/malware-scanning.md#h-3062--forms-of-a-model-file-the-model-check-does-not-read-are-judged-by-clamav-alone)
  lists. Public templates that use tools and real Keras files read clean (2027-01-01). He can reverse each.
- **After a restore npm's tags and deprecations and NuGet's unlisted and deprecated versions are as last set** (GAP-3, landed
  with chain 45;
  [Q-NPM-14280](../spec/formats/npm.md#q-npm-14280--a-restore-repeats-npms-dist-tags-and-deprecations-act-by-act),
  [Q-NUGET-20170](../spec/formats/nuget.md#q-nuget-20170--a-restore-repeats-nugets-listing-and-deprecations-in-their-order)). A
  restore repeats these acts from the journal, in their order, and only on a version it serves with the same bytes. The yanks
  and deprecations of the other formats are repeated too (SRF-MARKSJOURNAL-1, chain 83). **What he should know:** npm versions
  newer than the backup are lost as before
  ([H-51](../spec/formats/npm.md#h-51--a-restore-loses-the-npm-versions-newer-than-the-backup-and-the-acts-its-journal-does-not-hold)).
  He can reverse it.
- **A copy that could not fetch a file from its source remote says why** (SRF-COPYFETCHSIDE-1, landed with chain 45;
  [Q-STOR-21860](../spec/storage.md#q-stor-21860--why-a-copys-fetch-failed-is-classified-once-in-the-format-host-and-its-details-end-at-the-trace-id),
  [Q-STOR-21870](../spec/storage.md#q-stor-21870--a-copys-fetch-is-done-exactly-when-the-remote-holds-the-file),
  [Q-STOR-21880](../spec/storage.md#q-stor-21880--a-copys-job-repeats-no-failed-fetch)). The copy dialog says of a refused chart
  or Conan revision what the copy lacks, why the fetch failed, whether it was the upstream, the connection or Quader, and
  whether copying again can help; its technical details are one click away. **What he should know:** the copy's API result has a
  member `fetch`; `helm_provenance_unavailable` is a conflict now and no failure of an upstream; and a file that was fetched and
  could not be stored refuses the version, where the copy went on without the file. Why the details end at the trace ID: more
  people may copy than may read an upstream's address and words. Why a job does not repeat the fetch: the request and the job
  answer the same. PyPI's stale page says the same since chain 46 (SRF-PYPICOPYSIDE-1, its item below). Rendered and looked at
  by the development agent. He can reverse each.
- **The nightly fuzzes the readers of every format** (GAP-65, landed with chain 45;
  [Q-ARCH-33440](../spec/architecture.md#q-arch-33440--the-formats-fuzz-targets-run-every-night-in-one-job-of-a-fixed-budget-a-share-of-them-a-night)).
  One job a night takes the next share of the targets within a fixed time, about 15 runner minutes; a new format makes the round
  longer and not the night. Its first full round found two things and neither a crash nor a hang; both are mended. The
  development stack's object store has a login per role since the same chain (GAP-38,
  [Q-BAK-8520](../spec/backup-and-restore.md#q-bak-8520--the-dev-object-store-has-one-login-per-role)). He can reverse each.
- **A slow first download no longer slows a fetch for everyone else** (SRF-FIRSTCLIENTPACE-1, landed with chain 46;
  [Q-REPO-31350](../spec/repositories-and-proxy.md#q-repo-31350--a-spooled-file-is-fetched-at-the-upstreams-pace-and-every-client-reads-it-from-the-spool),
  [Q-REPO-31360](../spec/repositories-and-proxy.md#q-repo-31360--a-spooled-fill-writes-to-no-client-whatever-its-first-client-asked-with),
  [Q-REPO-31370](../spec/repositories-and-proxy.md#q-repo-31370--a-transfer-its-own-client-slowed-does-not-count-toward-the-circuit),
  [Q-REPO-31380](../spec/repositories-and-proxy.md#q-repo-31380--the-first-client-of-a-staged-fill-keeps-pacing-it-as-an-open-gap)).
  A file a remote keeps in the replica's temporary storage is fetched at the upstream's pace, and its first client reads the
  arriving file like every other. **What he should know:** a large layer or model file, which is staged in the object store, was
  still fetched at its first client's pace; with chain 70 that holds only above the read window
  ([H-5145](../spec/repositories-and-proxy.md#h-5145--the-first-client-of-a-staged-fill-above-the-window-paces-it),
  SRF-STAGEDPACE-1). No setting and no screen. He can reverse it.
- **A Terraform module installs again when the address its upstream gave has ended** (GAP-17, landed with chain 46;
  [Q-TF-15410](../spec/formats/terraform.md#q-tf-15410--a-location-that-refuses-the-fetch-is-asked-for-once-more),
  [Q-TF-15400](../spec/formats/terraform.md#q-tf-15400--an-object-made-for-a-sha-1-collision-refuses-the-commit),
  [Q-TF-15420](../spec/formats/terraform.md#q-tf-15420--a-remotes-zip-is-covered-only-while-the-stored-sha256sums-names-it)).
  Quader asks the upstream once more and fetches from the new address, once; until now the install failed until the metadata
  period ended. The details of a provider's zip name the upstream's `SHA256SUMS` only while it still lists the zip. **What he
  should know:** the binary has a new dependency for the hashes of Git, `github.com/pjbgf/sha1cd`; a Git commit with an object
  made for a collision is refused. Why a module of its own: Go's SHA-1 does not notice such an object, and a port of Quader's
  own would be cryptographic code to keep. He can reverse each.
- **Each source key of a Terraform remote takes a list of what it may read** (GAP-17, landed with chain 46;
  [Q-TF-22290](../spec/formats/terraform.md#q-tf-22290--a-source-key-reads-only-what-its-allow-list-names),
  [Q-TF-22300](../spec/formats/terraform.md#q-tf-22300--a-wider-allow-list-asks-for-its-key-again)). The SSH, the S3 and the
  Google key have it in the Upstream details, under Access to module sources. An empty list, the default, sets no limit. **What
  he should know:** an S3 or Google object outside the list is fetched without the key, as a public one, and a Git repository
  outside it is refused before a connection; a list that gets wider or is emptied asks for its key again. An entry names whole
  parts of a path: `acme` does not name `acme-private`. The sentence under a key that must be typed again is reworded, on every
  form that shares it. Not run: a real S3, Google or Git host. Rendered and looked at by the development agent. He can reverse
  each.
- **A model packed in an archive is checked like one that lies open** (GAP-27, landed with chain 46;
  [Q-MAL-52450](../spec/malware-scanning.md#q-mal-52450--a-file-in-an-archive-is-checked-as-one-that-lies-open-and-counts-only-where-it-is-malicious),
  [Q-MAL-52460](../spec/malware-scanning.md#q-mal-52460--a-zip-of-stored-members-is-split-as-a-tar-is)). The model check reads
  the files of zips, wheels and compressed tars and of one archive inside them. Only a malicious file counts; anything else
  leaves ClamAV's verdict. A model of several weight files in one zip of stored files (DDUF) no longer stays not checkable for
  its size. **What he should know:** a package whose test data holds a malicious pickle is refused until an auditor releases it;
  and the worker reads every compressed archive a second time from the object store, at a repeated scan too. Why in the worker:
  the check, its bounds and its verdict are there, and the scanner pod's memory for a slot does not change. What stays open: the
  forms
  [H-3062](../security/malware-scanning.md#h-3062--forms-of-a-model-file-the-model-check-does-not-read-are-judged-by-clamav-alone)
  lists, and
  [H-3145](../security/malware-scanning.md#h-3145--a-model-in-a-compressed-tar-above-clamavs-limits-stays-unscannable). Not run:
  a real DDUF file. He can reverse it.
- **A PyPI release that is not copied for a stale project page says why** (SRF-PYPICOPYSIDE-1, landed with chain 46;
  [Q-PYPI-7170](../spec/formats/pypi.md#q-pypi-7170--a-copy-says-why-the-page-was-not-renewed-through-the-one-classification-and-the-refusal-is-a-conflict)).
  The copy dialog says whether it was the upstream, the connection or Quader, an offline remote for example, and whether copying
  again can help; its technical details are one click away. **What he should know:** the refusal `pypi_page_stale` is a conflict
  now (`409`) and no failure of an upstream. Rendered and looked at by the development agent. He can reverse it.
- **One caller's downloads through a remote no longer keep everyone else's waiting** (SRF-FETCHSLOTSHARE-1, landed with chain
  47;
  [Q-REPO-38290](../spec/repositories-and-proxy.md#q-repo-38290--the-client-fetches-of-one-caller-hold-a-part-of-a-repositorys-fetches-and-of-the-replicas-slots),
  [Q-REPO-38300](../spec/repositories-and-proxy.md#q-repo-38300--one-callers-part-is-three-quarters-and-a-setting),
  [Q-REPO-38310](../spec/repositories-and-proxy.md#q-repo-38310--a-callers-part-counts-under-the-key-of-its-spool-share),
  [Q-REPO-38320](../spec/repositories-and-proxy.md#q-repo-38320--a-fetch-beyond-its-callers-part-ends-as-503-fetch_queue_timeout-with-its-own-sentence),
  [Q-REPO-38330](../spec/repositories-and-proxy.md#q-repo-38330--a-fetch-that-waits-for-its-callers-part-gives-way-to-another-caller)).
  One caller holds at most three quarters of what a remote fetches at a time on a replica, and of all fetches of the replica;
  the setting is `proxy.max_caller_fetch_percent`, from 1 to 100. A further download waits for one of the caller's own to end,
  and after the queue's time it gets a `503` that says so. **What he should know:** a caller at its part may read that `503` at
  once when another caller wants the same file, which is then fetched for the other one; the part is counted on each replica,
  and several callers together can still fill a remote's fetches
  ([H-5150](../spec/repositories-and-proxy.md#h-5150--a-callers-part-of-the-fetch-slots-is-each-replicas-own)); a large file was
  still fetched at its first client's pace, and is with chain 70 only above the read window
  ([H-5145](../spec/repositories-and-proxy.md#h-5145--the-first-client-of-a-staged-fill-above-the-window-paces-it),
  SRF-STAGEDPACE-1). Why three quarters: half would let ordinary installs wait more often. A counter tells the refusals apart,
  and the alert `QuaderFetchQueueFull` reads it (SRF-FETCHQUEUEALERT-1, chain 83). No screen. He can reverse each.
- **One broken platform build of a gem can be withdrawn alone** (GAP-61, landed with chain 47;
  [Q-GEMS-12791](../spec/formats/rubygems.md#q-gems-12791--gem-yank---platform-yanks-that-platforms-file-alone),
  [Q-GEMS-12790](../spec/formats/rubygems.md#q-gems-12790--the-connection-test-asks-the-index-host-in-a-stage-of-its-own)). `gem
  yank --platform` takes that platform's file out of the index and leaves the others; the version's page names the yanked
  platforms, and the version counts as yanked once every file of it is. The connection test of a remote of rubygems.org has a
  stage **Index** that asks the index host. **What he should know:** **Undo yank** lists every platform again, one alone cannot
  be listed again; the Files tab marks the file of a yanked platform with chain 84 (SRF-GEMYANKEDFILE-1); a remote of
  rubygems.org whose further hosts leave the index host out now fails its connection test, as its reads would; and the error
  code `rubygems_yank_platform` is gone. Not run: a real `gem` client and the public index host. Rendered and looked at by the
  development agent. He can reverse each.
- **An advisory too long to be held whole blocks the package it names** (GAP-29, landed with chain 47;
  [Q-VULN-16500](../spec/vulnerability-scanning.md#q-vuln-16500--a-record-above-max_record_size-is-read-as-a-stream-and-applied-with-its-names-and-ranges),
  [Q-VULN-16510](../spec/vulnerability-scanning.md#q-vuln-16510--the-reapers-verdict-on-a-sync-records-worker_lost-on-the-first-ecosystem-that-is-not-done)).
  It is read as a stream and applied with its names, ranges and withdrawal. When the worker of a sync dies, the advisory sources
  page shows `worker_lost` on its source. **What he should know:** a record that was rejected before is applied at the next full
  sync that reads a changed archive; a record that lists more versions than the limit holds is applied without the rest and
  still counts as rejected; what stays unapplied stands in
  [H-575](../security/vulnerability-scanning.md#h-575--a-record-that-is-rejected-is-not-applied). The plan had
  this gap closed; it is narrowed. No new setting and no migration. He can reverse each.
- **A NuGet search places and names a package by the newest version the person may read** (GAP-19, landed with chain 47;
  [Q-NUGET-27240](../spec/formats/nuget.md#q-nuget-27240--a-package-ranks-by-the-latest-version-the-caller-may-read),
  [Q-NUGET-27250](../spec/formats/nuget.md#q-nuget-27250--a-search-shows-the-id-as-the-latest-version-the-caller-may-read-declares-it),
  [Q-NUGET-27260](../spec/formats/nuget.md#q-nuget-27260--an-upstreams-vulnerability-page-leaves-out-the-internal-names-through-a-virtual-repository),
  [Q-PUB-9490](../spec/formats/pub.md#q-pub-9490--a-withdrawal-moves-the-time-of-the-advisories-that-are-left)). A restore
  through a virtual repository in the mode `upstream` no longer warns about an internal package because a public one has the
  same name. The time of a pub package's advisories moves when one of several is withdrawn. **What he should know:** a remote's
  own page of vulnerabilities stays as the upstream sent it, by the rule his open question Q-VULN-301 is about; and who may read
  such a virtual repository can tell its internal names from what the page leaves out, as with Quader's own page
  ([H-486](../security/vulnerability-scanning.md#h-486--a-reader-can-tell-internal-names-from-what-an-audit-or-an-advisory-page-withholds)). Not run: `dotnet`
  and `dart`. No screen. He can reverse each.
- **A download through a remote that was cut can be asked again at once** (SRF-CUTREJOIN-1, landed with chain 47;
  [Q-REPO-31350](../spec/repositories-and-proxy.md#q-repo-31350--a-spooled-file-is-fetched-at-the-upstreams-pace-and-every-client-reads-it-from-the-spool)).
  When Quader refuses a file its client is already receiving, it cuts the answer once the refused fetch has ended, so the
  client's next request asks the upstream anew. No screen, no setting. He can reverse it.
- **A full disk on a malware scanner shows as a full disk, and one scanner no longer keeps new virus signatures from the
  others** (GAP-16, landed with chain 48;
  [Q-MAL-59570](../spec/malware-scanning.md#q-mal-59570--a-clamd-that-cannot-write-its-temporary-files-is-a-full-disk-of-its-replica),
  [Q-MAL-59580](../spec/malware-scanning.md#q-mal-59580--two-scanners-or-the-only-one-put-a-signature-set-back)). A scanner that
  cannot write its temporary files spends no attempt of an artifact: the check goes to another scanner, and the first takes no
  work until its disk takes files again. A signature set that Quader verified and one scanner alone refuses stays in use; that
  scanner rests, starts its ClamAV again, and the audit log names it. **What he should know:** the set before comes back only
  when a second scanner refuses the new one within 15 minutes, or the only one does; so this needs two scanners, the chart's
  default, and what is left stands in
  [H-1105](../security/malware-scanning.md#h-1105--a-taken-over-clamd-reaches-every-artifact-its-pod-scans-at-the-same-time).
  The settings page of the malware scanning names both reasons. Not run: a cluster. Rendered and looked at by the development
  agent. He can reverse each.
- **A gem pushed to a repository can be installed through its virtual repository at once** (GAP-59, landed with chain 48;
  [Q-GEMS-19940](../spec/formats/rubygems.md#q-gems-19940--a-change-builds-the-virtuals-index-at-once-and-a-read-keeps-the-interval),
  [Q-GEMS-19941](../spec/formats/rubygems.md#q-gems-19941--a-virtuals-info-rz-and-gem-come-from-the-member-the-build-chose)).
  The virtual's index is built when the repository is created and with every change of a member's gems, settings, rules or
  claims, and what it says of a gem comes from one member. **What he should know:** `rubygems.virtual_index_interval` keeps its
  name and spaces only the builds that a read asks for; pushes in a row leave a pause between two builds, as long as the last
  one took and at most that interval (SRF-GEMBUILDBURST-1, chain 84). One migration,
  00379. Not run: a real `gem` client. No screen. He can reverse each.
- **A blocked image is refused on every way that hands out its manifest** (GAP-30, landed with chain 48;
  [Q-VULN-16590](../spec/vulnerability-scanning.md#q-vuln-16590--an-images-manifest-is-asked-for-by-its-digest-on-files-too),
  [Q-VULN-16600](../spec/vulnerability-scanning.md#q-vuln-16600--the-analysers-version-of-grype-names-the-libraries-that-read-an-image-and-the-revision-of-quaders-settings)).
  One decision holds for a pull, a download of the stored file, a copy and a move; layers, which images share, are still served
  by their digest. A stored image is analysed again when a library that reads it changes, and not only with a new Grype or Syft,
  so every stored image is analysed once more after this release. One migration, 00380. He can reverse each.
- **A Debian remote and a Debian package say when the release of their suites ends** (GAP-30, landed with chain 48;
  [Q-DEB-30090](../spec/formats/debian.md#q-deb-30090--a-debian-remote-names-the-suites-it-holds-with-the-end-of-life-of-their-releases),
  [Q-VULN-16610](../spec/vulnerability-scanning.md#q-vuln-16610--a-debian-version-names-the-releases-of-its-suites-in-its-package-details)).
  The remote's settings list the suites it holds under **Indexes**, each with its release and the end of life, and a version's
  package details name the releases of its suites. **What he should know:** the date appears once a release has ended; no grade
  changes; a suite with a name of its own, `stable` or `sid`, says nothing; and the page of a Bastion changes on the day a
  release ends. Rendered and looked at by the development agent. He can reverse each.
- **One caller's downloads can no longer take every request slot of an endpoint** (the first part of GAP-46, landed with chain
  48;
  [Q-LIM-17250](../spec/usage-and-limits.md#q-lim-17250--one-subjects-transfers-hold-at-most-half-of-an-endpoints-request-slots-on-a-replica)).
  They hold at most half of the endpoint's slots on a replica. One beyond waits up to ten seconds and then gets a `429`; in the
  mode `audit` it is only recorded. **What he should know:** it holds for an administrator and for the profile without limits
  too, since it protects the replica; an installation that wants more for one token raises the endpoint's `max_in_flight`. No
  screen, no setting. He can reverse it.
- **Downloads through a remote whose upstream names no file size are no longer refused when many run at once**
  (SRF-STAGEDNOLENGTH-1, landed with chain 48;
  [Q-STOR-28720](../spec/storage.md#q-stor-28720--a-staged-fill-of-unknown-length-reserves-what-has-arrived-and-one-part-ahead),
  [Q-STOR-28730](../spec/storage.md#q-stor-28730--the-first-part-of-a-file-of-unknown-length-counts-on-its-callers-share-of-the-spool),
  [Q-STOR-28740](../spec/storage.md#q-stor-28740--the-room-of-a-fill-of-unknown-length-grows-by-one-part),
  [Q-STOR-28750](../spec/storage.md#q-stor-28750--a-fill-that-finds-no-room-for-its-next-part-is-refused-not-held),
  [Q-STOR-28760](../spec/storage.md#q-stor-28760--the-refusal-for-a-callers-share-of-the-staged-fills-answers-no-other-caller)).
  Such a file reserves what has arrived of it and one part ahead, where it reserved the largest size the remote takes. **What he
  should know:** a fill can now be refused after bytes have arrived, with a `503`, and the next request fetches the file from
  its start; and one caller's refusal no longer answers another who waits for the same file. No screen, no setting. He can
  reverse each.
- **A search in an upstream goes on when one of its folders did not answer** (GAP-44, landed with chain 48;
  [Q-CUR-9860](../spec/remote-curation.md#q-cur-9860--a-lookup-passes-over-a-level-whose-read-failed-lately-and-names-it),
  [Q-UI-20610](../spec/api-and-ui.md#q-ui-20610--a-lookup-names-the-levels-it-left-out-and-the-tab-reads-a-root-or-directory-it-does-not-list)).
  Looking a package up by name in an RPM or Alpine remote names each folder it left out, with the reason, the time it is read
  again and a button to read it at once. A root or directory the tab does not list can be entered by its path below **Read
  another root** or **Read another directory**. **What he should know:** a package opened from an address shows no such notice;
  and a Debian remote's lookup names one suite, so it has no next one to go on to. Rendered and looked at by the development
  agent. He can reverse each.
- **A replica that has run out of memory room restarts by itself** (GAP-45, landed with chain 49;
  [Q-ARCH-40690](../spec/architecture.md#q-arch-40690--the-connections-of-a-process-share-a-tenth-of-its-go-memory-limit),
  [Q-ARCH-40700](../spec/architecture.md#q-arch-40700--a-replica-whose-heap-gate-stays-closed-on-retained-memory-reports-itself-not-live)).
  Before, it refused every request until somebody noticed. It restarts about six minutes after it ran out of room for good; one
  that is only busy with long transfers is left alone. The connections clients keep open take at most a tenth of a replica's
  memory: a new one beyond that takes the place of an idle one or waits, and none is refused. **What he should know:** the
  restart needs the platform's liveness probe, which the chart sets, and it was not run on a cluster. No screen, no setting. He
  can reverse each.
- **A mirror slows down before its upstream's limit is used up** (GAP-62, landed with chain 49;
  [Q-REPO-38640](../spec/repositories-and-proxy.md#q-repo-38640--a-mirror-pass-leaves-the-last-tenth-of-its-upstreams-limit-to-the-clients)).
  A pass pauses once a tenth of the limit is left, until the limit is renewed; the rest stays for the clients that share the
  address or the account. It holds for every mirrored format. **What he should know:** an upstream that names no limit in its
  answers is waited out as before, when it refuses a request. No screen, no setting. He can reverse it.
- **The page of a VS Code extension and its files are read faster, and `ovsx` can list an extension's versions** (GAP-62, landed
  with chain 49;
  [Q-VSX-16920](../spec/formats/vsx.md#q-vsx-16920--a-replica-keeps-the-zip-directories-of-the-vsix-files-read-last),
  [Q-VSX-16930](../spec/formats/vsx.md#q-vsx-16930--the-list-of-an-extensions-versions-is-a-page-of-the-kept-versions-without-aliases)).
  The list names the versions the repository's rules let through. **What he should know:** the form of that list was compared
  with Open VSX's answer on 2027-01-01 and is the same. No screen. He can reverse each.
- **An endpoint's rule can name a crate's version with its build metadata, and a RustSec advisory names its own licence**
  (GAP-77, landed with chain 49;
  [Q-CARGO-13020](../spec/formats/cargo.md#q-cargo-13020--a-rule-names-a-version-with-its-build-metadata),
  [Q-CARGO-13021](../spec/formats/cargo.md#q-cargo-13021--a-rustsec--record-names-the-licence-it-states)). A rule that lists
  `0.1.0+zstd.1.5.6` was refused before; it decides that version alone. The licence appears after the next sync, which reads the
  advisories of crates.io once in full. **What he should know:** the search of a virtual Cargo repository can still count too
  many crates for a broad query
  ([H-4133](../spec/formats/cargo.md#h-4133--a-virtuals-search-counts-the-crates-past-an-upstreams-page-as-the-upstream-does),
  an accepted limit). One migration, 00381. He can reverse each.
- **A shared link stops working on a Bastion once the person who made it loses access** (GAP-34, landed with chain 49;
  [Q-BAS-22830](../spec/bastion.md#q-bas-22830--the-marking-of-a-link-names-its-creator)). The Bastion drops what it keeps of
  that person's links with the next change it hears from the main installation, and asks again. **What he should know:** a
  Bastion that cannot reach the main installation serves such a link until its grace period ends, as before
  ([H-2502](../security/file-links.md#h-2502--a-bastion-that-cannot-reach-the-main-installation-serves-a-link-revoked-meanwhile-until-its-grace-ends)).
  No screen. He can reverse it.
- **An upload by checksum counts as a download of the file its bytes came from** (GAP-34, landed with chain 49;
  [Q-STOR-36060](../spec/storage.md#q-stor-36060--a-deploy-by-checksum-is-a-download-of-its-source)). The count is always kept,
  and the audit log names the download where downloads are recorded. A cleanup rule "not downloaded for N days" sees the use. No
  screen. He can reverse it.
- **A version downloaded only through a Bastion is not cleaned up because a Bastion replica crashed** (GAP-5, landed with chain
  49;
  [Q-BAS-30160](../spec/bastion.md#q-bas-30160--a-running-replica-keeps-a-marker-in-the-cache-backend-and-one-nobody-renews-reports-a-loss),
  [Q-BAS-30161](../spec/bastion.md#q-bas-30161--a-batch-of-a-bastions-report-is-numbered-and-the-main-installation-takes-each-number-once)).
  The replica's lost counts are noticed and reported, and a usage report that is sent again is counted once. **What he should
  know:** after such a crash a rule "not downloaded for N days" deletes nothing in that Bastion's repositories until N days have
  passed, and each run lists them as skipped with the reason. What stays stands in
  [H-2576](../spec/bastion.md#h-2576--a-bastion-reports-its-cache-hits-per-registration-and-content-not-per-replica-and-file).
  One migration, 00382. No render shows the new reason. He can reverse each.
- **The page of a Helm chart in an OCI repository shows which charts here build on it** (GAP-68, landed with chain 49;
  [Q-OCI-13060](../spec/formats/oci.md#q-oci-13060--a-charts-dependency-in-oci-is-the-image-name-its-address-leads-to-on-this-installation)).
  The section **Used by** stands on the tab **Details** after the dependencies, and the package list can be filtered by them. A
  dependency counts when its `oci://` address is one of this installation's. **What he should know:** a chart in a Helm
  repository and one in an OCI repository do not find each other
  ([H-5166](../spec/formats/oci.md#h-5166--a-charts-dependency-on-a-chart-of-the-other-kind-of-repository-is-not-under-used-by)),
  and a chart that a remote cached is not listed as one that builds on another. He can reverse each.
- **An unfinished upload of a Conan package goes to the trash can by itself** (GAP-58, landed with chain 49;
  [Q-CONAN-10490](../spec/formats/conan.md#q-conan-10490--an-unfinished-upload-goes-to-the-trash-can-seven-days-after-its-last-file)).
  It goes seven days after its last file; its files counted in the quota until somebody deleted them. The trash can names the
  cause, and what is there can be restored. **What he should know:** the seven days are fixed, there is no setting. One
  migration, 00383. No render shows the cause. He can reverse it.
- **A cleanup rule can keep only the newest recipe revisions of each Conan version** (GAP-58, landed with chain 49;
  [Q-CONAN-10510](../spec/formats/conan.md#q-conan-10510--a-rule-that-keeps-the-newest-revisions-has-the-recipe-revision-as-its-unit)).
  It stands under **Advanced settings** of the rule and for Conan alone. Preview, scheduled deletion, **Keep** and the report
  work as for versions, and every version keeps at least its newest revision. **What he should know:** such a rule removes
  revisions, not versions; a second rule does that. One migration, 00384. He can reverse it.
- **A copy of a Conan package out of a remote brings its metadata files along** (GAP-58, landed with chain 49;
  [Q-CONAN-10500](../spec/formats/conan.md#q-conan-10500--a-copy-out-of-a-remote-asks-the-upstream-which-files-a-revision-has),
  [Q-STOR-36070](../spec/storage.md#q-stor-36070--a-copy-out-of-a-remote-reads-the-upstreams-list-first-and-takes-the-documents-its-format-names)).
  It also finds the archives in each compression Conan writes. A metadata file that cannot be had is named in a note, and the
  version is copied without it. **What he should know:** one copy brings at most 100 such files of a revision; the same copy
  again brings the next. He can reverse it.
- **A person who may read one package of a virtual repository gets its file there** (GAP-63, landed with chain 49;
  [Q-APK-29940](../spec/formats/alpine.md#q-apk-29940--a-remote-member-fetches-its-index-only-for-a-caller-who-may-read-the-index)).
  That holds for the symbol file of a NuGet package and for an Alpine package. **What he should know:** an Alpine package of a
  remote is found this way once the remote's index is stored, which it is after the first read of the index. No screen, no
  setting. He can reverse it.
- **The reads of a Bastion's catalogue leave the other callers their memory** (SRF-CATSLOW-1, landed with chain 49;
  [Q-BAS-37540](../spec/bastion.md#q-bas-37540--what-the-catalogue-reads-of-one-registration-hold-is-a-share-of-the-replicas-work-memory)).
  The reads with one Bastion's token hold at most a quarter of a replica's work memory together; one beyond that waits shortly
  and is answered `503 server_busy`. **What he should know:** a Bastion itself reads one batch at a time and does not meet the
  bound; the shares of several Bastions add up
  ([H-4886](../security/bastion.md#h-4886--the-bastion-tokens-of-several-registrations-add-up-in-a-replicas-work-memory)). No
  screen, no setting. He can reverse it.
- **A Bastion says when a version was last checked for vulnerabilities, and its documentation search has a bound** (GAP-42,
  landed with chain 50;
  [Q-BAS-44950](../spec/bastion.md#q-bas-44950--a-newer-check-for-vulnerabilities-writes-the-versions-states-once-an-hour-after-everything-else),
  [Q-BAS-44960](../spec/bastion.md#q-bas-44960--the-documentation-index-is-bounded-by-its-memory-and-leaves-out-the-packages-with-the-largest-documentation)).
  The time follows a check that found the same as the one before, for the advisories once an hour. The index of the public
  packages' documentation takes at most 128 MiB of a replica's memory, a value of the Bastion's chart
  (`config.bastion.gui.docs_index_max_bytes`). **What he should know:** beyond it the packages with the largest documentation
  are missing from the search and the sitemap, their own pages keep it, and the alert `QuaderBastionDocsIndexCut` fires. No
  screen. He can reverse each.
- **A crate from a Cargo remote shows its description, licence and README, and a Composer version its README however large its
  archive is** (GAP-75, landed with chain 50;
  [Q-CARGO-20420](../spec/formats/cargo.md#q-cargo-20420--a-remotes-crate-is-described-by-its-own-cargotoml-and-readme-read-once-at-the-fill),
  [Q-COMPOSER-7450](../spec/formats/composer.md#q-composer-7450--a-versions-readme-is-read-once-and-kept-in-its-row),
  [Q-COMPOSER-7451](../spec/formats/composer.md#q-composer-7451--a-remote-marks-an-archive-quaders-reader-refuses-not-one-whose-composerjson-says-something-else)).
  The search finds such a crate by its description. **What he should know:** what was stored before shows this once it is stored
  again; a file Quader cannot read is still served as the upstream sent it, and only its copy out of the remote is refused. One
  migration, 00385. No render shows a crate a remote fetched. He can reverse each.
- **After a restore without the caches a Debian remote still refuses an older release than the newest it had verified** (GAP-2,
  landed with chain 50;
  [Q-DEB-37510](../spec/formats/debian.md#q-deb-37510--the-rollback-floors-survive-a-restore-without-remote-caches-and-a-release-below-one-is-refused-where-none-is-stored)).
  A virtual repository above it says what helps. **What he should know:** the date is the backup's, so what was verified after
  the backup is not known
  ([H-5170](../spec/formats/debian.md#h-5170--a-restore-takes-a-remotes-rollback-floor-back-to-the-backups)); and a remote that
  is pointed at another archive kept its date until SRF-DEBFLOORURL-1 landed with chain 52. One migration, 00386. He can reverse it.
- **A Docker Hub remote without an account starts with an hourly limit for callers who are not signed in** (the second part of
  GAP-46, landed with chain 50 by his "Option a";
  [Q-LIM-17251](../spec/usage-and-limits.md#q-lim-17251--a-docker-hub-remote-without-an-account-starts-with-an-anonymous-ceiling)).
  380 upstream requests an hour stand in the field, can be changed or emptied, and go when the remote gets an account. **What he
  should know:** the figure is derived from Docker Hub's published limit and not measured, and a remote that existed before gets
  none by itself. Saving one of the two ceilings leaves the other alone now.
- **A Conda package that takes too long to read is refused with a sentence that says so** (SRF-READERDEADLINE-1, landed with
  chain 50;
  [Q-ARCH-41240](../spec/architecture.md#q-arch-41240--the-shared-tar-reader-asks-its-context-before-every-read-of-decompressed-bytes)).
  It was a server error before. The same file may pass later on a less busy server. No screen, no setting. He can reverse it.
- **A change of a repository's settings no longer waits for an upstream that does not answer** (SRF-MEMBERPROBEWAIT-1, landed
  with chain 50;
  [Q-REPO-45760](../spec/repositories-and-proxy.md#q-repo-45760--the-asking-of-a-configuration-change-ends-at-one-bound-and-what-is-late-is-confirmed-unchecked)).
  Quader asks the remote members for names for at most ten seconds; what is open then stands in the confirmation as not checked,
  and one sentence says that a remote did not answer in time. **What he should know:** whoever confirms saves the change without
  that check. He can reverse it.
- **Editing a repository's description or notes builds no index** (SRF-GEMSBUILDTRIGGER-1, landed with chain 50;
  [Q-REPO-45790](../spec/repositories-and-proxy.md#q-repo-45790--a-second-counter-says-which-changes-of-a-repository-a-built-index-must-follow)).
  Every other change builds as before. One migration, 00387; after the upgrade each built index is built once more. No screen,
  no setting. He can reverse it.
- **A trust anchor warns only once all its keys or certificates have expired** (SRF-ANCHOREXPIRY-1, landed with chain 50;
  [Q-UI-1876](../spec/api-and-ui.md#q-ui-1876--an-expiry-that-has-passed-is-amber-with-expired-under-it-for-a-trust-anchor-and-a-signing-identity-alike)).
  Before that the column shows the next expiry, and a line says how many expired ones are kept for older signatures. Built as he
  decided on 2026-12-26.
- **The page of an Ansible role shows its licence, its minimum Ansible version, its platforms and its entry points** (GAP-100,
  landed with chain 50;
  [Q-ANS-19880](../spec/formats/ansible.md#q-ans-19880--what-a-roles-archive-says-of-it-is-kept-in-a-row-of-the-archive)).
  Quader reads them from the role's archive; what an archive does not name is not shown. **What he should know:** the
  documentation search does not find a role's entry points
  ([H-5114](../spec/formats/ansible.md#h-5114--the-documentation-search-across-collections-does-not-find-the-entry-points-of-a-role-read-through-a-remote)).
  A role inside a collection read through a remote shows its own with chain 85 (SRF-COLLECTIONROLEDOC-1). One migration, 00388. Built as he decided on 2026-12-26.
- **A replica that stops no longer loses the download counts and the last activity it was just writing** (SRF-FLUSHORDER-1,
  landed with chain 50;
  [Q-STOR-43600](../spec/storage.md#q-stor-43600--a-flush-of-a-buffer-waits-for-the-batch-its-loop-is-writing)). A red job of
  chain 49's run showed it. **What he should know:** if the database does not take them before the deadline, the replica logs
  how many downloads and repositories were lost, and a crash loses at most one interval, as before. No screen, no setting. He
  can reverse it.
- **A signature past the end date its signer set reads as expired** (GAP-28, landed with chain 51;
  [Q-SIG-28240](../spec/signatures.md#q-sig-28240--a-signature-past-the-end-date-its-signer-set-is-judged-when-it-is-read),
  [Q-SIG-28250](../spec/signatures.md#q-sig-28250--an-own-trust-root-is-held-to-the-public-roots-timestamp-authorities-when-it-is-saved),
  [Q-SIG-28260](../spec/signatures.md#q-sig-28260--a-project-holds-at-most-32-trust-anchors-a-constant)). A repository that
  serves only verified artifacts no longer hands such an artifact out, unless another signature passes; the version's tab
  **Signatures** says that it has expired, with the date. A Sigstore trust root of the installation's own that names the public
  timestamp authority under another chain is refused when it is saved. A project holds at most 32 trust anchors. **What he
  should know:** only a Notation signature can carry such a date; a Bastion that holds the artifact serves it for up to ten
  minutes longer
  ([H-5175](../security/artifact-signatures.md#h-5175--a-bastion-serves-a-gated-artifact-for-up-to-ten-minutes-after-its-signatures-end-date));
  and with chain 65 the badge says "expired" in lists and in the page's head too (below). One migration, 00389. He can reverse
  each.
- **The settings of an RPM remote list its folders and why an update was refused** (GAP-31, landed with chain 51;
  [Q-RPM-27610](../spec/formats/rpm.md#q-rpm-27610--a-remote-names-the-folders-it-holds-with-their-revision-and-a-refusal),
  [Q-RPM-27620](../spec/formats/rpm.md#q-rpm-27620--the-setup-of-a-remote-without-keys-says-what-its-metadata-rests-on),
  [Q-RPM-27630](../spec/formats/rpm.md#q-rpm-27630--the-connection-test-of-a-trees-top-takes-a-folder-of-the-tree)). The section
  **Indexes** shows each folder's revision, its last change and, where newer metadata of the upstream was refused, since when,
  why and which key it names. The client setup of a remote without upstream keys begins with a comment that its metadata rests
  on TLS. The connection test of a mirror's top folder can be tried at one of its folders. **What he should know:** a remote
  takes an older signed state of its upstream again, and nothing refuses it
  ([H-5179](../spec/formats/rpm.md#h-5179--a-remote-takes-an-older-signed-repomdxml-again)); with chain 72 the section says
  since when and from which date (SRF-RPMREVISIONBACK-1). One migration, 00390. He can reverse each.
- **A status badge shows what a visitor of its address sees** (GAP-40, landed with chain 51;
  [Q-API-20900](../spec/api-and-ui.md#q-api-20900--a-kept-badge-belongs-to-the-endpoint-it-was-asked-on),
  [Q-API-20901](../spec/api-and-ui.md#q-api-20901--a-repositorys-bastions-say-whether-their-web-interface-is-on)). An endpoint
  that hides a version no longer shows that version's state, and the snippet of the panel **Badge** names a Bastion only while
  its web interface is on. One migration, 00391. He can reverse each.
- **A save of a repository's settings that meets many uploads says so** (SRF-REPOSAVELOCK-1, landed with chain 51;
  [Q-ARCH-41250](../spec/architecture.md#q-arch-41250--a-save-or-a-delete-keeps-waiting-for-the-writes-open-in-its-repository-and-says-so-when-the-wait-runs-out)).
  The answer is that the repository is being written to, that nothing was changed and that trying again in a moment helps; it
  blamed the database before. A deletion answers the same. With chain 66 a save goes before the uploads that come after it
  (below). He can reverse it.
- **A repeated request hears that the first is still running only while it runs** (SRF-IDEMPOTENTLOCKWAIT-1, landed with chain
  51;
  [Q-API-20960](../spec/api-and-ui.md#q-api-20960--only-the-wait-for-the-keys-row-answers-that-the-first-request-is-still-running)).
  It matters to scripts that send an `Idempotency-Key`. No screen, no setting. He can reverse it.
- **A version an advisory marks malicious leaves every Bastion within seconds** (GAP-8, landed with chain 51). It was so before;
  a test shows it now, and
  [H-385](../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period)
  lists the changes a Bastion learns only at its next check of a file, ten minutes by default. Nothing to decide.
- **The setup of an Alpine repository names its own folders** (GAP-78, landed with chain 51;
  [Q-APK-37450](../spec/formats/alpine.md#q-apk-37450--the-setups-lines-name-the-directories-the-repository-holds-a-release-by-the-hosts),
  [Q-APK-37451](../spec/formats/alpine.md#q-apk-37451--a-version-names-a-fact-once-where-its-files-agree-else-per-file),
  [Q-APK-37452](../spec/formats/alpine.md#q-apk-37452--a-noarch-package-of-a-feed-is-recorded-as-noarch)). The snippet has a
  line for each folder the packages stand in, at most 16; a folder of a release is written with the release of the host that
  runs it. Of a virtual repository it names the folders of the local members the reader may read. A version's details show a
  size, a build time or a dependency with its architecture where the files differ. **What he should know:** a host whose release
  has no packages in the repository still gets a line, and `apk update` finds no index there
  ([H-5174](../spec/formats/alpine.md#h-5174--a-host-of-a-release-the-repository-holds-nothing-for-gets-a-line-without-an-index)).
  No migration. He can reverse each.
- **A signed RPM or Debian index read through a Bastion comes with its own signature** (GAP-57, landed with chain 51;
  [Q-BAS-45060](../spec/bastion.md#q-bas-45060--a-bastion-keeps-a-document-and-its-signature-as-one-pair),
  [Q-HEX-8120](../spec/formats/hex.md#q-hex-8120--a-bastion-answers-below-api-in-erlang-terms)). A Bastion could serve the index
  of one build with the signature of another for up to a minute. A publish with Mix at a Bastion now says why it was refused,
  where it printed the status alone. **What he should know:** the main installation and the Bastion are upgraded together, since
  their interface is version 37. Two replicas of a Bastion with a cache of their own can still differ for a short time
  ([H-5176](../spec/bastion.md#h-5176--two-replicas-with-a-cache-of-their-own-can-serve-the-halves-of-a-pair-from-two-generations)).
  He can reverse each.
- **A Debian remote pointed at a new address takes the releases there are, also older ones** (SRF-DEBFLOORURL-1, landed with
  chain 52; Q-DEB-45090, R-DEB-019). A Debian remote with upstream keys never replaces a verified release by an older one. That
  protection belongs to the address now: the first verified release of a new address is served and starts it anew, and an older
  release of the same address is refused as before. The rule said the opposite: only a new repository started without a date. A
  release that was still being fetched from the old address when it changed is not stored; the stored copy is served, or the
  request is answered with 503 and a time to retry. The audit names who changed the remote and when, and the old and the new
  server (SRF-ADDRESSAUDIT-1, chain 83). apt itself was not run. One migration, 00392. He can reverse it.
- **A change that waited too long for another one says so** (SRF-LOCKWAITWORDS-1 with SRF-TIMEOUTSENTENCES-1, landed with chain
  52; Q-ARCH-48850). A save, a move, a deletion, a write of claims or of an endpoint's rules whose wait runs out answers
  `repository_busy` or the new code `change_in_progress`, which names what it waited for; nothing is stored, and the database is
  no longer blamed. In the browser seven answers have a sentence of their own, where all read "The server is not ready to
  answer". **Worth his read, the German ones:** `change_in_progress` "Eine andere Änderung, auf die diese warten muss, wurde
  noch gespeichert, daher war diese nicht rechtzeitig möglich. Es wurde nichts geändert. Versuchen Sie es gleich noch einmal.";
  `database_timeout` "Diese Anfrage wurde nicht rechtzeitig fertig: Die Datenbank war langsam, oder eine andere Änderung stand
  im Weg. Versuchen Sie es gleich noch einmal. Bleibt es dabei, sollte ein Administrator die Auslastung der Datenbank prüfen.";
  `handler_timeout` "Der Server hat für diese Anfrage zu lange gebraucht und sie abgebrochen. Eine begonnene Änderung kann
  gespeichert sein oder nicht: Prüfen Sie den aktuellen Stand, bevor Sie es erneut versuchen."; `database_unavailable` "Quader
  erreicht seine Datenbank gerade nicht. Versuchen Sie es gleich noch einmal. Bleibt es dabei, sollte ein Administrator die
  Datenbank prüfen."; `object_store_unavailable` "Quader erreicht seinen Dateispeicher gerade nicht. Versuchen Sie es gleich
  noch einmal. Bleibt es dabei, sollte ein Administrator den Objektspeicher prüfen."; `server_busy` "Der Server bearbeitet
  gerade so viele Anfragen, wie er kann. Versuchen Sie es gleich noch einmal."; `shutting_down` "Dieser Server wird gerade neu
  gestartet. Versuchen Sie es gleich noch einmal." The waits left out then say so too with chain 86 (SRF-LOCKWAITREST-1). He can
  reverse each.
- **A confirmed settings change is not asked for again because an upstream answered other names** (SRF-SHADOWTOKENRETRY-1,
  landed with chain 52; Q-REPO-53370, R-REPO-048). A change that puts local packages in front of a remote's is confirmed by
  name, and the confirmation covers every name the question listed. The question comes back only for a name it had not listed
  yet. The value the management API and the Terraform provider take is longer than before, at most 2,048 characters. No screen
  changes. He can reverse it.
- **A request that Quader itself ended is not blamed on the upstream** (SRF-CANCELCAUSECIRCUIT-1, landed with chain 52;
  Q-REPO-53350, Q-REPO-53360). It counts toward no circuit of the remote, and its answer says that the request ended before the
  upstream answered. What the upstream does within the remote's own time limits counts as before. No screen, no setting. He can
  reverse it.
- **A replica that is being stopped keeps counting its downloads against the limits until it stops** (SRF-FLUSHORDER-2, landed
  with chain 52; Q-ARCH-48830, Q-LIM-24840). A stop also waits for the last uses and the downloads it is writing. No screen, no
  setting. Nothing to decide.
- **An audit event carries the moment its change took effect** (SRF-FEEDLOOKBACK-1, landed with chain 52; Q-BAS-52670). It
  carried the start of the change before, so a long change could stand in the audit before shorter ones that took effect
  earlier, and a Bastion's feed relied on the length of every change. All events of one change have one time now. **What he
  should know:** an entry whose commit becomes visible later than the feed's look-back covers is still not returned; the
  Bastion's answer then ends with its next check of the file (H-5182). He can reverse it.
- **A wait for a package index ends at once when the index cannot be built** (GAP-94, landed with chain 52; Q-API-28600,
  R-API-090, R-DEB-014). Who asks a Debian, RPM or Alpine repository for its index with `waitFor`, a pipeline as a rule, waited
  the full time when the build had failed. The answer comes at once now, with the state `failed` and its reason, if no build of
  the repository runs or is due before the wait's end. While a failed build is about to be tried again, or a newer change is
  about to be built, it waits as before. He can reverse it.
- **What Quader does not cover is described once, and only what is still open** (GAP-81, GAP-82 and GAP-83, landed with chain
  52). Fifty-nine headings are gone: eight were closed or no longer apply, twenty-nine named what another heading names, and
  twenty-two are accepted limits of a Bastion, the Terraform provider, the storage, the backup and the permissions, which stand
  as sentences in the rules they limit now. Nothing in the product changes but one text: the Bastion chart's alert for a full
  audit buffer names the rule that explains it. Nothing is to decide.
- **A NuGet symbol package is served only when its symbol files belong to its package** (GAP-93, landed with chain 53;
  Q-NUGET-34920, R-NUGET-021). Each `.pdb` is compared with the assemblies of the version's own package, and one that none of
  them names keeps the whole symbol package from being served. A package `dotnet pack` builds passes: all 20 real pairs read for
  it did. **What he should know:** who pushes such a symbol package is not told, the log and the metric of failed indexings name
  it, and since chain 88 the page of the version says it (SRF-NUGETSYMBOLWHY-1); symbol packages indexed before are not read
  again; and two packages that each ship an assembly with one key can still answer for each other, so separate repositories stay
  the boundary between publishers who do not trust each other (H-5033). He can reverse it.
- **A package archive whose file headers can be read in two ways is refused** (GAP-92b, landed with chain 53; Q-ARCH-48930,
  R-ARCH-028). It holds for every format whose packages are tar archives, at an upload and at a remote's download, so that the
  names, links and sizes Quader read are the ones an unpacker writes. None of 939 real packages read for it is refused. An R
  package may hold no extension header at all; the refusal says how to pack it. A header that sets an attribute of a file is
  still taken and not judged (H-5007). He can reverse it.
- **A package archive whose link leads out of the package through another of its links is refused** (GAP-92a, landed with chain
  53; Q-ARCH-56650, R-ARCH-028, R-TF-017). A link's target was compared with the package's folder as text; it is followed
  through the package's other links now. A link that stays inside is taken as before, also through another one, and none of 939
  real packages read for it is refused. One that leads through more than 40 links or back into itself is refused too. It holds
  at an upload and at a remote's download. He can reverse it.
- **The dialog of a file's links shows all of them** (GAP-97, landed with chain 53; Q-UI-35810, R-UI-278, R-API-088). **Share by
  link** says beside its heading how many links the file has, shows those nobody revoked first and loads 50 at a time with
  **Load more**; the list ended at the newest 1,000 before. How many links a file may have is still not bounded (H-5025). He can
  reverse it.
- **Ninety-five more accepted limits stand in the rules they limit** (GAP-84, GAP-85 and GAP-86, landed with chain 53): those of
  scanning, signatures, remote curation, the web interface, the audit log, the downloads, the chart and the formats Ansible,
  Debian, generic, Go, Helm, Hugging Face and Maven. Two further gaps did not hold and are closed. Nothing in the product
  changes, and nothing is to decide.
- **A change of an RPM repository's folder depth is saved at once** (GAP-56, landed with chain 54; Q-RPM-35380, Q-RPM-35381,
  R-RPM-002). The save checks the change and answers; the repository's index job then moves the packages into their new folders
  and builds them. Uploads go on meanwhile, into the new folders, and the old folders stay served until the new ones are built.
  A move that fails leaves its reason with the state of the index, and a reindex goes on with it. **What he should know:** a
  client's address changes with the depth as before, and the new folders are there only once the move and the build are done. A
  replica also makes at most three cuts of RPM metadata at a time for endpoints with rules; a further one waits. He can reverse
  both.
- **Terraform sees what was changed outside it** (GAP-32, landed with chain 54; Q-TFP-7780, Q-TFP-7790, Q-TFP-7800, Q-TFP-7810,
  R-UI-294). A password, a sensitive header or a source key of a remote that somebody replaced in the screen shows in the next
  plan, and the apply sends the code's value again. A setting that may be empty, such as a virtual repository's deploy target,
  is cleared when the code leaves it out of its block. An update whose answer was lost no longer fails. The installation's theme
  says on its page which pipeline set it, and stays editable. **What he should know:** after an import the first plan is no
  longer empty, it shows the marker `managed_by_pipeline`; a value set in the screen for such a setting is cleared by the next
  apply when the code gives its block without it; two limits of a remote take `0` for that with chain 85 (SRF-TFNOPACE-1); and a
  secret replaced under the version the code gives is not seen (H-5183). He can reverse each.
- **Other changes of a repository no longer wait while its next signing key is made** (SRF-KEYGENLOCK-1, landed with chain 54;
  Q-REPO-61160, R-REPO-080). Quader makes the key before the transaction that stores it, so neither the repository nor a
  connection to the database is held meanwhile. The request still answers with the key. The first key of a repository is made
  while the repository is created, and
  [stays so](decisions.md#2026-12-30--what-the-decision-pipeline-decided-rows-that-need-no-package) (SRF-FIRSTKEYTX-1). Nothing
  is to set, and he can reverse it.
- **Ninety-seven more accepted limits stand in the rules they limit** (GAP-87, GAP-88 and GAP-89, landed with chain 54): those
  of npm, NuGet, OCI, Ollama, pub, PyPI, Alpine, Cargo, Composer, Conan, Conda, RPM, CRAN, Hex and the editor extensions. With
  them the documentation lane of the gaps plan is through. Sentences the code does not bear were corrected on the way. Nothing
  in the product changes, and nothing is to decide.
- **After a restore a repository stays closed where a setting had been tightened since the backup** (GAP-1a, landed with chain
  55; Q-REPO-61150, Q-REPO-61180, R-REPO-061). It holds for the upstream's address, the hosts that get its credential, the
  credential itself, the integrity settings, the offline mode, the limits and the formats' own switches. The restore prints each
  repository with what to set, and an administrator opens it again. An upstream key taken out since the backup is taken out
  again, for Debian, RPM, Alpine, the editor extensions and Hex. **What he should know:** a remote that is left without an
  upstream key is disabled too, a Debian pull-through remote included, which only a mirror or a member of a virtual repository
  was before; and a Hex remote whose root keys fall below two. The remotes of the project `upstream` stay open, since their keys
  come with the release, apart from a mirror and a member of a virtual Debian repository. He can reverse it.
- **A version that a remote RPM repository fetched shows what an uploaded one shows** (GAP-76, landed with chain 55;
  Q-RPM-43190, R-RPM-026): the summary, the licence, the dependencies and the changes, seconds after the first fetch, on a
  Bastion too. Quader reads them from the stored file and does not ask the upstream. The packages fetched before are described
  in the background after the upgrade. He can reverse it.
- **A large project's members are searched, and so is the filter Repository of the file search** (GAP-69, landed with chain 55;
  Q-API-44100, Q-AUTHZ-9100, Q-UI-43610, Q-UI-43620, Q-UI-43630). The filter is a field that lists the matching repositories
  instead of a check box for each. An owner of a package who is no member of the project is shown with the right name and
  picture, to whoever may see the project's people. **What he should know:** at 1,024 px **Jobs** shows one card a line, so a
  **Result** reads in two lines instead of up to five, and the page is longer by that. He can reverse each.
- **A replaced secret key of an object store is used at once** (GAP-11, landed with chain 56; R-STOR-031, R-HA-007). Quader went
  on signing with the old key until the day ended or the pod restarted when only the secret access key was replaced. **What he
  should know:** a restore no longer hangs on a database that accepts the connection and then answers nothing, and the platform
  check no longer alarms for a lifecycle rule of another application's prefix (Q-HA-27140). Nothing is to set.
- **An alert tells when PostgreSQL's newest base backup is too old** (GAP-11b, landed with chain 56; Q-HA-35010, R-HA-023).
  Quader cannot see base backups itself, so the warning comes from the chart's alert rules: `QuaderDatabaseBaseBackupStale` when
  the newest one is older than the declared recovery window or none exists, `QuaderDatabaseBaseBackupUnwatched` when no metric
  tells its age. It works with CloudNativePG's Barman Cloud plugin once the PostgreSQL pods are scraped, and takes one value for
  another tool. **What he should know:** both exist only where `backup.recovery_window` is declared, and the production example
  declares none. Nothing shows that a restore works (H-564). He can reverse it.
- **After a restore a person stays external whom a group had made external** (GAP-1b, landed with chain 56; Q-AUTH-27980,
  Q-AUTHZ-9160, R-AUTH-044, R-AUTHZ-036). The restore marks the person themselves and names them; it brings no membership back.
  It also lowers the default visibility level again and restricts again the levels that were restricted since the backup. **What
  he should know:** the mark stays by the person's own flag, so an administrator adds them to the group again and then clears
  **External user**. An account created after the backup is not known to the restored installation (H-5180). He can reverse it.
- **The page of a Helm chart leads to the images it uses** (GAP-72b, landed with chain 56; Q-HELM-11660, R-HELM-022). **Images**
  on **Details** is a table once one of them is held here: each held image is a link, with its repository, its vulnerability
  grade and its malware scan, and a pinned digest stands behind the fingerprint button. **What he should know:** images that a
  chart names only in its templates or values are not found, and an image copied into a local repository under a new name is not
  found by its old one. An image nobody holds and one the reader may not open look the same. He can reverse it.
- **An image is found by any of its tags, and a signature check that failed says so** (GAP-70, landed with chain 56;
  Q-API-51940, Q-UI-51470, Q-UI-51480, Q-SIG-36110). **Filter tags** also finds the tags behind "+ more". A failed check reads
  **Could not be checked** with the daily retry, where it read "Not checked yet". A collection's changelog is offered where any
  repository the reader may read keeps one, and the page names that repository. **What he should know:** the failed check has no
  badge of its own, since the four badges are his decision (Q-SIG-16), and a Bastion filters only the tags its catalogue names.
  He can reverse each.
- **Storing a file no longer takes longer the more names a format has claimed by itself, and a restore that runs again leaves
  what is already narrower** (the bundle CLAIMS, landed with chain 57; Q-VULN-24480, Q-REPO-69030, Q-HA-35020, R-HA-054). The
  vulnerability check of a stored file, the replay of claims after a restore and the removal of many automatic claims ask only
  for the claims they need. A restore that is resumed, or one taken minutes after two tightenings of one object, used to switch
  that object off; it stays on now, and the report calls both changes `already in effect`. **What he should know:** a trust
  anchor counts by the keys and certificates it stores: one that is switched off loses what the change removed and stays off
  (R-SIG-041). The `suspended` lines of the first run are the ones to look at. He can reverse it.
- **After a changed name claim the findings of Debian and Alpine packages follow within seconds** (GAP-91, landed with chain 57;
  Q-VULN-32400, R-VULN-010), as for every other format, also when the members of a virtual repository change. They waited for
  the next scan before. **What he should know:** a claim that a first publish sets by itself starts such a check with chain 81
  (SRF-AUTOCLAIMEVAL-1). He can reverse it.
- **A connection test says when Quader itself has no memory free for it** (GAP-55, landed with chain 57; Q-REPO-69060,
  Q-APK-45340, Q-APK-45341). The stage says so, and that this says nothing about the address. What the test reads, an uploaded
  or fetched v3 package and the merge of a virtual Alpine repository count against the memory a replica may use, and one without
  room answers "try again". Nothing is to set. He can reverse it.
- **The projects are filtered by visibility, and a recursive change of properties says how much it reaches** (GAP-66, landed
  with chain 57; Q-API-52000, Q-UI-51530, Q-UI-51531, Q-STOR-51500, Q-STOR-51501, Q-AUTHZ-17000). The start page has a choice
  **Visibility** where the projects differ in it. In a folder's editor **Also apply to everything below** says how many files
  and folders it reaches before anything is saved; past the bound of one change **Save properties** stays off. Whoever manages a
  repository chooses among all property sets. **Who may publish the next version** names the CI project whose jobs own the name.
  **What he should know:** the manager does not see where else a set is used, and the built-in project `upstream` is in no
  filtered list. He can reverse each.
- **A client of Alpine or Composer gets "unchanged" from every replica** (GAP-52, landed with chain 58; Q-APK-45390,
  Q-COMPOSER-15390). With several replicas a client downloaded an unchanged index or document again when another replica
  answered, since each replica dated it by its own clock. The database dates them now, once for all replicas. **What he should
  know:** a caller who gains or loses a member of a virtual Alpine repository may keep the index of before until the new one
  changes (H-5185). After a restore each document is dated anew, which costs a client one full answer. Nothing is to set. He can
  reverse it.
- **A generic remote offers what the Flutter SDK downloads for itself** (GAP-73b, landed with chain 58; Q-GENERIC-11750,
  R-GENERIC-026). **New generic repository**, Remote, has **Flutter SDK** beside **GitHub releases**, and the project `upstream`
  a repository of it that is switched off. Its client setup shows the line for the SDK while the repository can be read without
  a token; else its guide says what is missing. **What he should know:** the address is the root of a public storage, so such a
  remote reaches every public file of it and not Flutter's alone (H-5186). The delivery mode **Only what is allowed** closes
  that, and with chain 81 a remote created from the choice starts in it, with a rule for each folder of the SDK
  (SRF-FLUTTERRULES-1). He can reverse it.
- **The page of an image or a model lists the files in a layer** (GAP-72a, landed with chain 58; Q-OCI-21020, R-OCI-041). On the
  tab **Files** a layer that is an uncompressed tar, such as a folder of a KitOps model, has **Show files**: its files stand
  below the table with their sizes, 100 at first. Only who may download the layer sees them, and a layer a check still holds
  back says so. **What he should know:** the files in a compressed layer, which most images have, are not listed (H-5187), and a
  Bastion's page offers no list. He can reverse it.
- **The first upload of an Alpine package or of a crate is checked against public names nobody has fetched yet** (GAP-20a,
  landed with chain 59; Q-APK-53340, Q-CARGO-28420, ADR-940, R-REPO-048). Where a remote member had stored nothing yet, such an
  upload passed beside a public package of the same name. Quader now has the remote fetch the index of an Alpine upload's
  directory, and asks the registry for a crate whose name can mix `-` and `_`. **What he should know:** the first Alpine upload
  into a directory nobody read can wait for that fetch, and while the upstream gives no usable answer an uploader who does not
  manage the repository gets "try again". A Cargo registry whose web API lies on another host needs that host among the remote's
  further hosts. Left are a name the upstream lists in another directory only (H-4036) and a private registry without the lookup
  of a crate (H-4123). He can reverse it.
- **The page of a mirror says which versions it left out and why** (GAP-71a, landed with chain 59; Q-REPO-69110, R-REPO-056).
  **Versions left out** counts them, and **Show them** lists each with a plain reason; the format's own sentence stands under
  **Technical details**. A Maven version its publisher moved links to the new place where the reader may open it (Q-MVN-13650).
  The filters and the sort by grade of the package list read an image's newest tag as the list shows it, never a build cache.
  **What he should know:** only a mirror of container images leaves versions out today, and the list keeps at most 1,000
  versions of a package. He can reverse each.
- **An upload is offered only on a host that takes it** (GAP-71b, landed with chain 59; Q-EP-25990, Q-NUGET-42900, ADR-941,
  Q-HF-15490). On a host that takes no uploads the page says so in one sentence and names the hosts that do. A NuGet name that
  is kept from its upstream shows the versions the remote holds and says that they are only part of the list. A cleanup rule can
  remove a Hugging Face commit whose name was deleted upstream. **What he should know:** a signed-in reader on one endpoint is
  told the hosts of the other endpoints that take a publish; a visitor who is not signed in is told none, and an endpoint with
  exposure rules is never named. He can reverse each.
- **The connection test of a Conda remote says when a further host is missing** (the bundle CONDA, landed with chain 59;
  Q-CONDA-20050, Q-CONDA-20060, R-CONDA-016). A channel may keep its package lists or its files on another host. The new stage
  **Index** names that host and the setting before the repository is saved; until now the test passed and the clients got an
  error. An upload's list and an index that is compressed while it is sent count against the memory a replica may use, and one
  without room answers "try again". **What he should know:** the stage reads the index of `noarch` alone, so a host that only
  another platform's index names is not found; a deletion and a restore still write a list uncounted (H-5188). Nothing is to
  set. He can reverse it.
- **What Quader keeps in memory of R and Conda package lists has a budget of its own, and an api pod gets 2Gi by default**
  (SRF-FORMATCACHE-1 with SRF-CONDACHOICE-1 and GAP-96, landed with chain 60; Q-ARCH-72510, Q-ARCH-72520, Q-HA-43040,
  Q-CONDA-28080 to Q-CONDA-28100, Q-CRAN-13290, ADR-942). Each format kept the lists it had read beside the caches that count.
  They now lie in one cache of 128 MiB, `cache.reading_bytes`, which remotes of the same upstream share. **What he should
  know:** the default memory limit of the api pod rises from 1280Mi to 2Gi, and the chart refuses a limit that is too small for
  the caches and names the least that passes. A virtual Conda repository whose members hold more names than Quader merges
  answers with that reason. Left are lists that pass the budget of all formats together (H-5015). He can reverse the size and
  the limit in the values.
- **A Bastion checks each part of a kept Hugging Face file before it hands it on** (GAP-4b, landed with chain 60, with which
  GAP-4 is whole; Q-BAS-60700). It did so for whole files only. A file that was changed in the store is deleted and fetched
  again. **What he should know:** after a restart the first read in parts of a kept file waits for one read of the whole file;
  the replica that fetched the file needs none. Nothing is to set.
- **A refused NuGet or Ansible Galaxy request names one longest wait** (GAP-43a's first change, landed with chain 60;
  R-LIM-020). At a download limit or a block the field RateLimit named the whole wait beside a `Retry-After` of 30 seconds; both
  now keep the format's longest wait. Uploads and an endpoint's own limits do so with chain 85 (SRF-RATELIMITCLASSES-1).
- **An administrator sets one contact address for the public registries that ask for one** (GAP-79a, landed with chain 60;
  R-REPO-11280, Q-REPO-77070, ADR-943). It stands under **Settings**, **General**, and is empty by default. Packagist is the one
  registry of the presets that asks today. Quader names the address only to that registry's own hosts and only over https.
  **What he should know:** while it is empty nothing is sent, as today; the page of a registry that asks says so and leads to
  the setting. Quader does not check that somebody reads the mailbox (H-5190). A change of the address is an audit event. He can
  reverse it.
- **A large file from a remote is read by everybody while it is still arriving** (SRF-RANGESTAGED-1 with SRF-WINDOWSHARE-1,
  landed with chain 61; Q-REPO-77140, Q-REPO-77150). Files above 16 MiB that no check of their format reads (generic files, the
  layers of images, large model files) reached the first client only; a request for a part and every further client waited for
  the whole file. The replica that fetches now keeps the newest 256 MiB on its own disk for them
  (`proxy.staged_fills.read_window`; `0` switches it off). The last 64 KiB still leave only once the file is checked. **What he
  should know:** a large download that a client starts is also written once to the replica's own disk, up to that size. Who is
  still downloading when the file is stored reads the rest from the object store. An upload that needs the room gets it, and the
  reader then waits for the stored file. Another replica cannot read those bytes; a whole
  download there makes a transfer of its own (chain 62, below). He can reverse it, or set another size.
- **Callers with the same rights share the filtered package lists of a Conda remote** (GAP-53a with SRF-READSETVALIDATOR-1,
  landed with chain 61; Q-CONDA-36150, Q-ARCH-80570, Q-ARCH-88660, Q-CONDA-44240, ADR-944). Whoever may read only some packages
  got a list filtered anew at every request; now it is kept, and an unchanged one is not downloaded again. **What he should
  know:** after a change of the key ring's active key each client of such a list downloads it once more. A virtual repository's
  list is kept so with chain 64 (below), and that of a pipeline's identity with chain 85 (SRF-CIREADSET-1, below). Nothing is to
  set. He can reverse it.
- **One unreadable record of a Conda channel's index no longer takes the rest** (GAP-51b, landed with chain 61, with which
  GAP-51 is whole; Q-CONDA-36220). It is left out alone, as in the lists of Alpine and RPM. **What he should know:** how many
  were left out stands in the log, and with chain 86 in the connection test (SRF-CONDASKIPPEDSHOWN-1). He can reverse it.
- **A run of the garbage collector finishes what it began** (SRF-GCSETTLEDRAIN-1, landed with chain 61; R-STOR-024). A run that
  deleted much could leave rows of it for the next run, and an upload of the same content then waited for that run. Nothing is
  to set.
- **A whole download of a large file starts on another replica too** (SRF-RANGEOTHERREPLICA-1 with SRF-HOLDERPACE-1, landed with
  chain 62, with which GAP-47 is whole; Q-REPO-85320). It waited up to two minutes for the replica that was already fetching the
  file. Now that replica says when its fetch takes longer than that, and the other one fetches the file beside it at once.
  **What he should know:** the upstream then sends the file twice, and the tab **Downloads** can list it twice. A request for a
  part at the file's start waits at most `proxy.fetch_wait_timeout_seconds` and is then fetched by its own replica, as before. A
  part that begins at or after `storage.uploads.part_size`, a resumed download too, waits on while the other replica's fetch
  moves and no client slows it, and is served from the stored file (Q-REPO-142110). A later fetch goes on with what an earlier
  one left only if the upstream sent a validator. Nothing is to set. He can reverse it.
- **An official image's two names are one image in a virtual repository with a Docker Hub member** (GAP-43a's second change with
  SRF-SPELLEDMEMBER-1 and SRF-SPELLEDGUARD-1, landed with chain 62; Q-OCI-29060). `nginx` and `library/nginx` are one image for
  an exposure rule, a token's scope and the repository's patterns, for that member alone. The check of an endpoint's rules says
  in a sentence when a name is shown or hidden for one kind of member only. **What he should know:** with chain 72 a claim and a
  pin rule on either name hold for both (SRF-SPELLEDCLAIM-1). The question above on the other members stays his.
- **A search through a virtual repository follows the permissions of the virtual repositories nested in it**
  (SRF-ROWSNESTEDGATE-1, landed with chain 62; Q-AUTHZ-25210). It leaves out a member it reaches first through a nested virtual
  repository the caller may not read. Who may read that member finds it at its own address. He can reverse it.
- **A Bastion's host that moves to another repository** (SRF-BASTIONKEPTFOR-1, SRF-BASTIONPASSFLIGHT-1 and SRF-BASTIONLABEL-1,
  landed with chain 62; Q-BAS-580). What the Bastion kept for the old repository answers no read of the new one before the main
  installation has decided it. **What he should know:** the first read of each path after the move costs one request more to the
  main installation. A file the Bastion passes on without keeping it makes nobody else wait. Nothing is to set.
- **A Conda version shows the facts of the files it still has** (GAP-60b, landed with chain 62; Q-CONDA-52480, Q-CONDA-52490).
  Summary, license and links follow the newest file that has any, also after a deletion and a restore. "Used by" now answers for
  dependencies written with parentheses or with a build. **What he should know:** a file stored before this version has no facts
  of its own. Such a version shows none after its next upload, deletion or restore, until a file with facts is uploaded again.
  He can reverse it.
- **The first upload of a Conda or Alpine package name is compared with the upstream's package lists** (GAP-20b with
  SRF-SHADOWSUBDIR-1, SRF-SHADOWDOUBT-1, SRF-APKSHADOWDIR-1, SRF-SHADOWRESTORE-1, SRF-APKSHADOWDIR-2 and SRF-SHADOWHELDMEMBER-1,
  landed with chain 63, with which GAP-20 is whole; Q-CONDA-8170, Q-APK-8190, Q-REPO-8240). Where a remote beside the
  repository has not stored a list yet, Quader fetches it first and keeps it. Conda's lists are those of `noarch`, of six
  platforms and of the upload's own folder; Alpine's those of the upload's own folder and of the folders the remote names. A
  restore from the trash is compared the same way. **What he should know:** the very first upload of a new name beside a new
  remote waits for those lists once, at most 10 seconds. Where that is not enough it is answered `503` with a time to wait, and
  the next try goes on from what was fetched. After an upload that could not be compared, Quader does not ask the upstream for
  those lists again before that time is over, a minute at most; an upload meanwhile is answered `503` with the rest of it. One
  who may manage the repository uploads all the same. He can reverse it.
- **A Conda channel or an Alpine folder that never settles** (the same packages; `H-5208`, `H-5210`). A Conda channel whose host
  answers `403` for a platform it does not have settles with chain 83 (SRF-SHADOWFORBIDDEN-1). One that answers `403` for every
  platform Quader asks for refuses every first upload of a new name by one who may only upload, until someone who may manage the
  repository uploads the name or claims it. An Alpine folder a remote names and that cannot be read does the same. For Alpine
  the way out is the setting of the tree's folders, since chain 89 (SRF-APKDIRSETTING-1).
- **The folders an Alpine remote names** (SRF-APKSHADOWDIR-1 and SRF-APKSHADOWDIR-2, landed with chain 63; Q-APK-8260). The list
  under **Mirror › Directories** says now also what a first upload is compared with, in either mode, and a change of it is
  journaled. A remote whose address ends at a repository can name `x86_64`. Since chain 89 the folders of the tree have a
  setting of their own, in either mode, and the connection test offers the ones it finds (SRF-APKDIRSETTING-1,
  SRF-APKUNKNOWNTREE-1). A remote of another tree than Alpine's that names no folder is still compared with the upload's own
  folder and what the remote stored, and with nothing else (`H-4036` stays open for it).
- **After a restore an Alpine remote stays open** (SRF-SHADOWHELDMEMBER-1, landed with chain 63; Q-REPO-8300, Q-STOR-8300).
  Where its list of folders is not the one a journaled change set, the replay warns and names that list; only a mirror whose
  restored list holds a folder taken off since is disabled. **What he should know:** the warning is read in the replay's output
  and in the restore's report, not on the repository's page. A restore from the trash that runs as a job gives all entries of a
  name one answer: a name it could not compare is skipped for the whole attempt. He can reverse it.
- **A button or a field no longer stands against the list, the card or the notice before it** (GAP-80, landed with chain 63;
  Q-UI-59600, Q-UI-59601), on 22 places, and a figure no longer starts a new line without its label. A check of the renders and
  one of the texts hold it. Nothing is to set.
- **A version of a Conda package is copied into another local Conda repository** (GAP-60a, landed with chain 64, with which
  GAP-60 is whole; Q-CONDA-60770). A version's page has the menu with **Copy to…**, and a file or a folder is moved in the raw
  files. The target asks of a copy what it asks of an upload, and the dialog says in one sentence why a version is refused.
  **What he should know:** a remote's file whose upload would be refused is not copied; the remote goes on serving it. While a
  large copy runs, uploads to the target wait for it (H-4100). He can reverse it.
- **A Conda upload whose record holds an entry that is none is refused** (GAP-95, landed with chain 64; Q-CONDA-60790). It is
  about `constrains`, `extra_depends`, `purls` and a `noarch` written with a capital letter; the answer names the field and the
  entry. A remote stores such a file of its upstream as before. He can reverse it.
- **Callers with the same rights share the filtered index of a virtual Conda repository** (GAP-53b with SRF-CONDABUILTCHOICE-1,
  landed with chain 64, with which GAP-53 is whole; Q-CONDA-60750, Q-CONDA-8280). Whoever may read only some packages sees a
  publish, a claim or a deletion in `repodata.json` at once and no longer waits for a first build. **What he should know:** a
  changed index costs such a caller one merge of the members' indexes. While that merge fails, because a member's index does not
  read or the merge passes its bounds, the request fails, where a caller who reads everything is still served the older build.
  After a change of the key ring's active key clients download such an index once more. Nothing is to set. He can reverse it.
- **The lists of CRAN and RubyGems repositories are kept in the same way** (GAP-54, landed with chain 64; Q-CRAN-21610,
  Q-GEMS-28260). An unchanged one is not sent again to a caller who may read only some of its packages. **What he should know:**
  such a caller downloads the list once more when a package it is not shown changes. After a member leaves a RubyGems virtual
  repository or is switched off, every client fetches `versions` whole once, and until the next build nobody is sent the stored
  index as it is. He can reverse it.
- **Quader does not tell Anaconda that its terms were accepted** (GAP-79b, landed with chain 64, with which GAP-79 is ended;
  Q-CONDA-60830), as he decided on 2026-12-29. The pages say so. **What he should know:** the decision is about what Quader
  sends by itself. A remote a team makes can carry a header that a person writes, this one included; the preset repositories'
  headers are fixed.
- **A signature's badge says why it is not trusted** (SRF-BADGEEXPIRED-1, landed with chain 65; Q-SIG-8370). In every list, in
  a page's head, in a status badge and on a Bastion's pages **Signed** is followed by "signer not trusted", "signer blocked" or
  "expired", as the tab **Signatures** says it. The API carries the reason beside the state, in `untrustedReason`. **What he
  should know:** a status badge and a Bastion show an end date from their next hourly run after it has passed
  (SRF-BADGEENDDATE-1), and a Bastion builds its catalogue once more after the update. He can reverse it.
- **The side bar and an open section stand at once when a page loads** (SRF-RELOADSETTLE-1, landed with chain 65; Q-UI-8320,
  Q-UI-8321, Q-UI-8322). They slid in and pushed the page beside or below them. They slide as before when somebody opens or
  closes them, and a check of the renders holds it. **What he should know, and can reverse:** a section slides only from the
  viewer's first act on it. One that opens by itself therefore stands open at once too: after a refused save, by a filter's
  match, by the assistant's fill, and a group of the side bar when somebody goes to a page in it.
- **Switching on an Alpine or Conda remote compares the names held beside it with the registry's package lists**
  (SRF-SHADOWCONFIGSETS-1, landed with chain 65; Q-REPO-8360), as a first upload does, and so does every other change that puts
  local packages in front of such a remote. **What he should know:** **Switch on** and **Enable** can wait for the registry, 10
  seconds at most, and a list they fetched stays stored also where he then cancels
  ([his choice of 2026-12-29](decisions.md#2026-12-29--switching-on-an-alpine-or-conda-remote-may-fetch-its-package-lists-before-the-confirmation)).
  Where the same change also moves the remote's address, credentials or format settings, its names are listed as not checked:
  the settings are saved first, then the rest. What is not checked can be confirmed, so a silent registry holds nothing back. A
  batch with a refused entry reports every refused entry, asks no remote and asks for no confirmation (SRF-SHADOWBATCHROUNDS-1,
  chain 84). He can reverse it.
- **Enabling a virtual repository can show the confirmation dialog** (SRF-SHADOWVIRTUALENABLE-1, landed with chain 65;
  Q-REPO-8390). It is compared as a new one with the same members would be; while it is off, no change of it asks. **What he
  should know:** names he confirmed before it was switched off are listed again, all in one dialog. Where no local name stands
  in front of a registry's, nothing is asked. He can reverse it.
- **A version's page says what its package runs when it is installed or built** (SRF-INSTALLSCRIPTS-1 and SRF-INSTALLSCRIPTS-6,
  landed with chain 66; Q-UI-8410, Q-UI-8411, Q-PYPI-8410, Q-GEMS-8430, Q-CARGO-8430, ADR-948). One note, from facts Quader
  holds: the source distributions of PyPI, the source packages of CRAN, the plugins of Composer, the packages of Hex and the
  recipes of Conan, a gem's native extension, and a crate's build script or procedural macro. **What he should know:** Conan and
  Hex show the same line on every version, and a gem or a crate that was stored before says nothing until it is stored or
  fetched again. He can reverse it.
- **The scripts a package file carries are kept in one place for every format** (SRF-INSTALLSCRIPTS-2, landed with chain 66;
  Q-UI-68050, Q-UI-68060, Q-API-60450, ADR-949). Debian's are the first in it, RPM's came with chain 68, Alpine's and Conda's
  with chain 84. The API reads them at `…/versions/{version}/scripts`, and a backup holds them. **What he should know:** a
  Bastion shows the scripts of the one package file it holds and offers no choice of the architecture; since chain 90 it names
  that file (SRF-BASTIONSCRIPTLABEL-1). One migration, 00400. He can reverse it.
- **A restore no longer brings back what was taken from a trust anchor after the backup** (SRF-ANCHORJOURNAL-1, landed with
  chain 66; Q-SIG-8420): a certificate, a key, or a restriction as wide as it was before. Every change that does more than add
  is journaled, whether the anchor is on or off. **What he should know:** where the restored anchor and the journaled state
  cannot be brought together, the restore switches the anchor off and says so, and the page "Limitations" of the manual says
  what to do then. An anchor whose material would not fit an entry of the journal is refused when it is saved. New open gap:
  H-5214, a suspended anchor still stores what it held. He can reverse it.
- **A save of a repository's settings, and its deletion, no longer wait for every upload** (SRF-REPOSAVEGATE-1, landed with
  chain 66; Q-ARCH-97070, ADR-950). They wait for the writes that decided by the settings and are about to be stored, and go
  before every such write that comes after them. A save of a local RPM or Debian repository does not wait for its open uploads
  either (SRF-DEBSTEPSETTINGS-1, chain 83). **What he should know:** the deletion of a virtual repository still waits for them.
  A download that meets such a change is tried again, and its row says so: "Quader war in diesem Moment mit dem Repository
  beschäftigt, deshalb wurde die Datei nicht gespeichert. Am Upstream liegt es nicht; ein späterer Versuch kann gelingen." New
  open gaps: H-5213, a version stored while the scanning settings change, and H-5218, a download that is stored after the
  upstream's address changed. He can reverse it.
- **A retention that is saved holds for a clean-up that is running** (SRF-SWEEPRETENTIONREAD-1, landed with chain 67;
  Q-ARCH-114060): for the earlier snapshot builds of Maven, for untagged images and for the unused cache of a remote. A run that
  finds another retention than the one it started with removes nothing more of that repository. **What he should know:** a save
  of a retention can wait for one removal, and a shorter time holds from a later run. The first save ever of the installation's
  value for untagged images is ordered with a removal in flight too (SRF-OCIRETENTIONFIRSTSET-1, chain 83). He can reverse it.
- **A configuration change asks a remote with its stored settings alone** (SRF-SHADOWCONFIGSTORED-1, landed with chain 67;
  Q-REPO-8370). Where the same change also carries the remote's address, credentials or format settings, its names are listed as
  not checked. **What he should know:** a credential value that is sent again counts as a change, also where it is the stored
  one; whoever wants the names compared saves the upstream settings first. He can reverse it.
- **A client for an upstream is built for the stored configuration alone** (SRF-CLIENTCREDVERSION-1, landed with chain 67;
  Q-REPO-8400). **What he should know:** a download in the moment a remote's settings are saved can answer 503 once, with the
  time after which it is sent again. New open gap: H-5217, a background run goes on with what it had read when the address of
  its upstream changes (a mirror no longer does, with chain 80). He can reverse it.
- **A new upstream address of a remote behind local packages asks for a confirmation** (SRF-SHADOWADDRESSCHANGE-1, landed with
  chain 67; Q-REPO-8380). Every name held in front of the remote is listed as not checked, and the dialog says how to have the
  names asked about first. **What he should know:** the confirmation holds for that repository at that address alone; a remote
  that is switched off takes another address without a question, and the question comes when it is switched on. He can reverse
  it.
- **An update decides about the well-known registries from what is stored when it holds them** (SRF-RECONCILEPLANLOCK-1, landed
  with chain 67; Q-REPO-93830). A change an administrator saves while an update runs is kept. **What he should know:** a key of
  the configuration that names no remote registry stops the update before a pod rolls, as before; one that was removed meanwhile
  is left out. He can reverse it.
- **The page of an RPM package names the scripts it runs as root and shows their text** (SRF-INSTALLSCRIPTS-3, landed with chain
  68; R-RPM-8530, Q-RPM-51690 to Q-RPM-51720, Q-UI-76560): the scriptlets and triggers, under the links and in Details, with
  when each runs and by which program, for an uploaded package and for a cached one seconds after its first download. **What he
  should know:** a package that was uploaded before says that its scripts are being read until it is stored again; a source
  package stands after the others in a version's files; a file whose scripts have more than 512 KiB together says that they
  could not be read. He can reverse it.
- **A restore no longer brings back a public trust root that was withdrawn after the backup** (SRF-TRUSTROOTRESTORE-1, landed
  with chain 68; Q-SIG-8430): the public Sigstore root, npm's registry keys or both stay out of use until a refresh has
  succeeded, which the restore queues, or a release ships that state. **What he should know:** signatures that need them read as
  not trusted until then, and the signature settings say why and what ends it; an installation without a way to the refresh
  waits for a release. One migration, 00401. New open gap: H-5219 (narrowed with chain 78). He can reverse it.
- **A removed repository leaves no owner of its packages behind** (SRF-DELETELATEOWNER-1, landed with chain 68; Q-AUTHZ-33690),
  also of a package that was stored while the removal ran. He can reverse it.
- **A request that changes or deletes several repositories locks all of them first** (SRF-BATCHLOCKORDER-1, landed with chain
  68; Q-REPO-102370), in the order every other change keeps. **What he should know:** where its repositories keep being created
  again or listed anew while it locks them, it answers `503` with `Retry-After` and stores nothing. He can reverse it.
- **Another upstream address of a Helm, CRAN, Debian, RPM, Alpine or Conda remote drops the package index stored from the
  address before** (SRF-SHADOWOLDEVIDENCE-1, landed with chain 69; Q-REPO-85600), so the check for shadowed names goes by what
  the new address serves. For every format a remembered "not found" and a running fetch count for the address they asked alone.
  **What he should know:** a client whose request for an index runs while the address changes gets `503` with `Retry-After`
  once; stored package files stay; the address is stored in a spelling that reads back as itself. H-5218 is narrower: it holds
  for files, and for the documents of the other formats. He can reverse it.
- **A build that keeps sending a wrong or expired token no longer locks out the others behind its address**
  (SRF-THROTTLEREPEAT-1, landed with chain 69; Q-AUTH-36550, Q-AUTH-36551, which revise Q-AUTH-20). A rejected token counts
  once per replica and minute, and the replica answers its repeats with `401` without a query. A credential refused by its form
  or its signature, or because the endpoint does not take its kind, counts nothing. **What he should know:** the setting
  `auth.rate_limit.failures_per_address` and its description stay as they are. An Ollama key or a declared token that was
  refused before it was stored is accepted once the change has reached the replica. He can reverse it.
- **A Conda or an Alpine remote reads a folder's other package list where its upstream refuses one with `403`**
  (SRF-INDEXFORMREFUSED-1, landed with chain 69; Q-CONDA-69390, Q-APK-61900, ADR-951). A credential the upstream refuses still
  shows as itself, since then no list is read; a search, a lookup and a virtual repository skip a folder that is refused as a
  whole once they read another one. **What he should know:** a search or a lookup spends up to 21 requests of the catalogue's
  budget on a Conda remote whose folders are refused, again at each call the catalogue's cache does not answer;
  SRF-REFUSEDFOLDERNOTE-1, on `main` with chain 70, ends the repeats. A mirror of an Alpine remote ends its pass with the
  refusal of a folder it names. The connection test of a Conda remote shows the answer for the shard index. He can reverse it.
- **A defect in one item's work of a background job ends that item alone** (SRF-PANIC-1, on `main` with chain 70;
  Q-ARCH-122640): a scan, a signature's check, a signing, an advisory, a copy or a delete of a blob, and the refresh of a CI
  issuer's keys end as that item's failure, with its attempts and its back-off, and the others go on. A backup, its verification
  or a restore ends as failed. **What he should know:** such a refresh reads `internal_error`, for which the web has no sentence
  of its own yet. He can reverse it.
- **A cleanup run, the start of the next one and the stop of all runs take their locks in one order** (SRF-CLEANLOCK-1, on
  `main` with chain 70), so none of them waits for another in a circle.
- **A slow first client no longer holds up the fetch of a large remote file within the read window** (SRF-STAGEDPACE-1, on
  `main` with chain 70; Q-REPO-102450). The first client of a file that goes to the object store in parts reads it as every
  other does, and the fetch waits for that client only where the window (`proxy.staged_fills.read_window`) would pass it. **What
  he should know:** the window counts on its caller's part of the temporary storage while that client reads; an upload or an
  uncached file of the same caller that does not fit beside it gets `503` with `Retry-After`. H-5145 is narrower. No new setting
  and no screen. He can reverse it.
- **The index of a large Debian repository and the lists of a large RPM folder are built in batches** (SRF-DEBBUILDMEM-1 and
  SRF-RPMBUILDSTREAM-1, on `main` with chain 70; Q-DEB-53720, Q-RPM-51830). The build writes them into the replica's temporary
  storage, and the published RPM files are the same byte for byte. **What he should know:** the replica that builds needs room
  there for the lists of one suite or folder; a build that finds none fails, and with chain 86 waits for room first; what was
  published stays. H-5083 and H-4017 are closed and H-4137 is narrower. New open gaps: H-5231 and H-5232, that room counts on no
  caller's share (SRF-BUILDSPOOLSHARE-1). He can reverse it.
- **A very large sparse file in a tar no longer ends the malware check of the whole artifact** (SRF-SPARSECHECK-1, on `main`
  with chain 70; Q-MAL-26930): Quader checks what lies behind it, and hands a tar inside the artifact to the scanner as it is.
  In the artifact's own tar and in a package's payload it is a limit passed, as before. New open gap: H-5228. He can reverse it.
- **A model that an old version of joblib saved is no longer called malicious when it only names its array files beside it**
  (SRF-OLDJOBLIB-1, on `main` with chain 70; Q-MAL-52450), wherever it lies. One that names anything else is malicious, in an
  archive as well, and a file named `.npy` that holds a pickle is checked as one. He can reverse it.
- **A file found clean stays downloadable when one later malware check of it ends without a result** (SRF-CLEANFAILED-1, on
  `main` with chain 70; Q-MAL-68190). It is checked again a day later, and a second check without a result makes it not
  checkable; a check that could not get the content never does. **What he should know:** the page of such a file says "Within a
  day" for its next check. A file that a disabled repository shares with another one is checked in the other one. One migration,
  00402. He can reverse it.
- **A zip of array files is checked file by file when one file in it is no array** (SRF-NPZMEMBER-1, on `main` with chain 70;
  Q-MAL-45610). The archives NumPy writes keep their result. He can reverse it.
- **A search of a Conda or an Alpine remote no longer asks at every call for the folders its upstream refuses or does not have**
  (SRF-REFUSEDFOLDERNOTE-1, on `main` with chain 70; Q-CUR-18550). Each replica remembers such a folder for the time set for
  missing files (`cache.notFoundTtlSeconds`), and a search that reached its request budget goes on where it stopped. The search
  of a Conda remote also finds the packages of a platform that has no shard index beside others that have one
  (SRF-CONDALOOKUP-1, on `main` with chain 70). **What he should know:** a folder the upstream adds or gives access to is seen
  after that time, or at once after a saved change of the remote's settings. No new setting and no screen. He can reverse it.
- **A Bastion asks the main installation again when a member joins a virtual repository, when a remote gets another upstream
  address, and when a rollout narrows whom the default endpoint answers** (SRF-MEMBERADDEDFEED-1 and SRF-CONFIGSHAPEFEED-1, on
  `main` with chain 71; Q-BAS-69350, Q-BAS-69360). Every Bastion learns it at its next poll. The change of the default endpoint
  stands in the audit log as "Access of the default endpoint changed" (`endpoint.access.changed`), and the event of a
  repository's update names the members it added. **What he should know:** while a rollout runs, its old replicas answer by the
  old configuration, as they do for the main installation's own clients. H-385 is narrower. No new setting. He can reverse it.
- **A Bastion no longer cuts a large download on its way because its temporary storage is full** (SRF-SPOOLRESERVE-1, on `main`
  with chain 71; Q-BAS-69370). A file takes its whole size there before its first byte; one that does not fit reaches its client
  whole from the main installation and is kept again once there is room. **What he should know:** while large files arrive,
  others beside them can be served without being kept; a larger `bastion.cache.spool_max_bytes` keeps more, and
  `quader_bastion_cache_errors_total{op="spool"}` counts them. H-450 is narrower and has a new title. He can reverse it.
- **A Conda index made for a caller who may read only some packages is made at a bounded pace** (SRF-CONDAMERGEPACE-1 with
  SRF-CONDAFILTERREV-1 and SRF-CONDASUBDIR404-1, on `main` with chain 71; Q-CONDA-78090). A replica makes at most three such
  classic indexes at a time that it holds whole, and a further one waits. **What he should know:** a platform's folder of a
  virtual repository answers `404` to a caller who is shown nothing in it, as a local repository's does. He can reverse it.
- **A Conda index and a CRAN package list made for such a caller are named and dated by the packages they list**
  (SRF-VALIDATORRULE-1, on `main` with chain 71; Q-EP-34700), so a client downloads a local Conda repository's index again only
  when a package it lists has changed. One rule for the lists of every format stands on the endpoints page. He can reverse it.
- **A package list that a replica keeps counts with the memory it takes** (SRF-RENDITIONWEIGHT-1 with SRF-RENDITIONMIDDLE-1, on
  `main` with chain 71; Q-ARCH-122780). **What he should know:** one list may take an eighth of `cache.rendition_bytes`; a
  larger one is made again at each download, and the reference of the setting says so now. The default stays. He can reverse it.
- **A conversation with the assistant goes on after a message in which it asked for more tools than one turn runs, and a
  question that makes it read very much is answered from what it read so far** (SRF-AGENTHISTORY-1 and SRF-AGENTHELD-1, on
  `main` with chain 71; Q-AGENT-8850, Q-AGENT-8860). What its tools read for one question is held together to the amount a
  conversation may carry. No setting and no screen. He can reverse it.
- **A background job that starts at the moment a change asks for it no longer misses that change** (SRF-JOBWAKE-1, on `main`
  with chain 71; Q-ARCH-131440).
- **A client's audit names the advisories of versions copied from an upstream, also under a name the repository claims**
  (SRF-AUDITCOPIED-1, on `main` with chain 71; Q-VULN-41130, Q-VULN-41140, ADR-952), for npm, pub, Composer, NuGet and Hex. Each
  such version is named one by one, to a caller who may read it; the repository's own versions stay withheld, by his rule of
  2026-12-02. The time pub's listing gives follows every change within the hour since chain 90 (SRF-PUBADVISORYRANGE-1). He can
  reverse it.
- **An RPM package whose header repeats an entry, or carries a very long script, is taken** (SRF-RPMHEADERREAL-1, on `main` with
  chain 72; Q-RPM-60580). An entry that repeats another with the same type, count and data is read once; one that differs stays
  refused. A script of more than 128 KiB is named on the package's page without its text. **What he should know:** every package
  his RPM remotes stored is read once more in the background. H-5220 is closed. He can reverse it.
- **An RPM remote says when its upstream went back to older metadata** (SRF-RPMREVISIONBACK-1, on `main` with chain 72;
  Q-RPM-60590). It goes on taking them, so clients keep installing; the section **Indexes** of its settings marks the folder
  **Older than before**, with since when and the date it had. **What he should know:** nothing is refused and no notification is
  sent; `quader_rpm_index_rollbacks_total` counts it, and H-5179 names what stays unseen. One migration, 00403. He can reverse
  it.
- **The page of an RPM version shows a long list of requirements or provides by its kinds** (SRF-RPMDESCRIBE-1, on `main` with
  chain 72; Q-RPM-60600). Up to 200 entries are shown whole. Of a longer list, as a kernel package's, the entries that name the
  package stand first, then ten of each kind, 200 in all, and the page says how many more each kind has. The repository's index
  lists every one. He can reverse it.
- **Malware that ClamAV finds in a file makes the artifact infected whatever ends the check after it** (SRF-FINDBEFOREBOUND-1,
  on `main` with chain 72), where the artifact read "Not checkable" before. An artifact without a find keeps its answer. **What
  he should know:** a stored verdict changes at the file's next scan. He can reverse it.
- **A malware check goes on where its read was cut, and a scanner whose ClamAV lost its signature database says so**
  (SRF-SPLITATTEMPT-1 and SRF-LOADERBACKFAIL-1, on `main` with chain 72; Q-MAL-77090, Q-MAL-77100). Such a scanner is not ready
  and checks nothing until ClamAV confirms the last database or a newer one, which it brings back by itself; no artifact is
  recorded as failed for it. **What he should know:** an installation with one scanner checks nothing meanwhile, as before. He
  can reverse each.
- **The lists and searches of a virtual repository follow its own include and exclude patterns** (SRF-VIRTEXCLUDETERM-1, on
  `main` with chain 72; Q-CUR-18710), for every format, a nested virtual repository's patterns included. A word an exclude
  pattern keeps is not sent to a member's upstream; an include list filters the lists and keeps no word. **What he should
  know:** an Ansible role such a pattern, a claim or a pin rule refuses is neither listed nor served; the package lists Quader
  builds for Conda are built once more. He can reverse it.
- **A claim or a pin rule on `nginx` or `library/nginx` holds for both at a Docker Hub member** (SRF-SPELLEDCLAIM-1, on `main`
  with chain 72; Q-OCI-37920), in the routing, the searches and the shadowing checks. **Explain a path** names the rule that
  decides a member where it is another one. H-5203 is closed. He can reverse it.
- **npm's checksum lookup finds a stored version in a repository with an include pattern** (SRF-NPMLOOKUPINCLUDE-1, on `main`
  with chain 72).
- **openSUSE's key for the Backports of Leap 15.6 ends on 2027-05-09 and stays in the openSUSE preset** (read at openSUSE on
  2026-12-30: it is served there without a new date; on `main` with chain 72). From that day a remote of that archive needs
  **Accept signatures of expired keys**; the manual's page on RPM says so. Nothing turns red for it before.
- **A release takes a download that breaks off, builds with one pinned BuildKit, and scans every image it publishes**
  (SRF-IMAGENPMRETRY-1, SRF-BUILDKITPIN-1, SRF-DOCSIMAGESCAN-1 and SRF-SCOUTTOKEN-1, on `main` with chain 72). The jobs that
  only read images hold the token that cannot publish. **What he should know:** a serious finding with a fix in an image of the
  documentation or of its search now holds a release back too. He can reverse each.
- **A new picture is no longer refused as "server busy" while the server has room for it** (SRF-AVATARTESTCLOCK-1, on `main`
  with chain 72).
- **The answer that a job of this kind is already there says what holds** (the job queue, on `main` with chain 72;
  Q-ARCH-131450): the job was queued or running when the request asked. The codes stay.
- **A download refused at a limit of Quader's names the limit and says who can raise it** (SRF-BOUNDSENTENCE-1 and
  SRF-CATWORDING-1, on `main` with chain 73; Q-CUR-27530, Q-CUR-27540): a Maintainer or Owner in the repository's settings, an
  operator with the setting's name, or "No setting raises this limit." It stands on the tab Downloads, in the panel of the
  downloads and in the answer of the API, for the size of a file and for what an archive unpacks to; browsing an upstream names
  the limit its answer crossed. No package is refused more or less. He can reverse it.
- **The page of the Bastions counts the replicas that run now, and says whose the limits, the blocks and the cache are**
  (SRF-BASTIONREPLICACOUNT-1 and SRF-BASTIONSTATESHOWN-1, by
  [his order](decisions.md#2026-12-30--the-page-of-the-bastions-says-whose-a-state-is-and-replaced-replicas-are-collapsed), on
  `main` with chain 73; Q-BAS-78240 to Q-BAS-78270, Q-UI-85430, Q-UI-85440). With a shared Valkey the figures stand once;
  without one the card shows the highest figure of one replica, and each replica's own under **Replicas**. Replaced replicas
  stand behind one closed line for 7 days. A replica that is not heard, cannot reach Valkey, or runs another version or an older
  configuration is named. **What he should know:** "Disable not confirmed" no longer ends by the passing of time: only the
  replica's confirmation or goodbye ends it, its deployment running its full number, or an administrator who enables or deletes
  the Bastion. New open gap: H-5256. One migration, 00404. He can reverse each.
- **The main installation answers a Bastion only what a Bastion of its version sends** (SRF-BASTIONFORWARD-1, the first package
  of [his order](decisions.md#2026-12-30--the-main-installation-watches-its-bastions), on `main` with chain 73; Q-BAS-87320 to
  Q-BAS-87350), judged by the function the Bastion itself uses, before a caller's credential is looked at. What it refuses is
  counted by its reason in `quader_bastion_refused_requests_total`. An APT source with the directory `./` works through a
  Bastion. **What he should know:** no read of a client changes; a Bastion and its main installation are upgraded together, the
  interface is version 39; the configuration section `bastions.check` is gone, and a file that still names it does not load (his
  does not). He can reverse each.
- **The right a read needs follows what is read, on every route** (SRF-METAREADCONTENT-1, on `main` with chain 73;
  Q-ARCH-140600, Q-ARCH-140610). `content:metadata-read`, the auditor's right, reads package lists, versions and a version's
  documents; it downloads no stored file and no part of one. A stored file a format serves passes the malware gate and the
  download limits whatever kind its route is; an index, a manifest by its tag and ClamAV's database stay documents. **What he
  should know:** nobody who may download is refused. He can reverse it.
- **A write that lost to other changes on every repeat is answered as one to send again** (SRF-RETRYSPENT-1, on `main` with
  chain 73; Q-ARCH-140440): `503` with `Retry-After`, and that this change was not stored. `quader_db_retries_exhausted_total`
  counts them. He can reverse it.
- **A run of the garbage collection finishes what another run left, also when the object store did not answer some of its own
  deletes** (SRF-GCOWNCLAIMS-1, on `main` with chain 73). It deletes nothing it did not delete before.
- **An upload by checksum records the read of its source where allowed reads are recorded** (SRF-CHECKSUMREADAUDIT-1, on `main`
  with chain 73; Q-STOR-36060). The source is decided as a download of that file, before anything is stored, and a file whose
  download is refused is answered as unknown content. He can reverse it.
- **A remote's largest file size that is taken away stays away** (SRF-PATCHNULLLIMIT-1, on `main` with chain 73; Q-UI-1950): an
  empty field is the installation's limit, for every format, in the settings and in a patch with `null`. **What he should
  know:** a remote of OCI, Hugging Face or Ollama whose field was emptied before that version holds the format's default until
  the field is emptied once more.
- **A restore says what the revocation journal knows of the chosen backup and of newer ones** (SRF-BACKUPWITNESS-1, on `main`
  with chain 74; Q-BAK-17350). Each completed backup is recorded in the journal with its time and the SHA-256 of its manifest. A
  restore, one with `--check` too, compares the chosen backup with its record before anything is written: another manifest is
  refused unless he accepts it with `--accept-unauthenticated`, and a missing record and newer backups are said, with whether
  the target still holds the newest. **What he should know:** a backup that was completed before that version has no record, and
  the restore says so. H-4765 and H-4766 are narrowed. One migration, 00405. He can reverse it.
- **After a restore a remote whose address was changed and changed back since the backup stays open** (SRF-REPLAYAGAIN-1 with
  SRF-REPLAYSETTINGLAST-1, on `main` with chain 74; Q-REPO-61150): the last journaled value of a setting decides. A setting that
  was tightened and loosened again still closes the repository, since a loosening is not journaled.
- **An alert warns when the oldest point PostgreSQL can be recovered to moves inside the declared recovery window**
  (SRF-RECOVERABLEPOINT-1, on `main` with chain 74; Q-HA-51880): `QuaderDatabaseRecoveryWindowShort`, by the chart's new value
  `metrics.prometheusRule.firstRecoverabilityPoint`. **What he should know:** it is rendered only where
  `config.backup.recovery_window` is declared; after a recovery into a cluster of the same name it fires for up to eight days.
  He can reverse it.
- **A download over HTTP/2 is no longer cut because the upstream pauses** (SRF-STAGEDDEADLINE-1, on `main` with chain 74;
  Q-ARCH-403): the stall timeout bounds each write to a client and nothing between two writes. **What he should know:**
  `server.transfer_stall_timeout` is at least 1 s now, and a configuration that sets less does not load. He can reverse it.
- **A lost file that is fetched again answers a used-up download limit with `429`** (SRF-REFILLLIMIT-1, on `main` with chain
  74), with the time until the limit has room, as any fetch does.
- **An endpoint with exposure rules names no member of a virtual repository** in a refusal, a failure or a folder's list
  (SRF-FILESRULENAME-1, on `main` with chain 74; Q-EP-56), at the files address and in an image's pull. The audit log records a
  refusal for the member whose rule made it, as before.
- **A first upload of an R package is compared with every package list the CRAN remote stores**, the lists of built packages
  included (SRF-CRANSHADOWBIN-1, on `main` with chain 74; Q-CRAN-77). New open gap: H-5262. He can reverse it.
- **A Composer document and a CRAN index list each version once, also when the database connection is lost while they are read**
  (SRF-ROWSINTX-1, on `main` with chain 74). The index of a virtual Helm repository asks for the claims after it has read its
  rows.
- **A copy, a move, a deletion or a restore of many Conda packages keeps an upload waiting for its commit alone**
  (SRF-CONDACOPYSHARDS-1 with SRF-CONDACOPYORDER-1, on `main` with chain 74; Q-CONDA-87330): each package list is written once,
  right before the commit. A version whose package list would be too large is refused alone. He can reverse it.
- **A copy, a move, a restore and a permanent removal of several Helm charts, R packages or RPM packages take their packages'
  locks first, in one order** (SRF-COPYLOCKORDER-1, on `main` with chain 74; Q-STOR-60750). He can reverse it.
- **The web interface is built with Angular 22.3 and updated packages, none of which runs a script while it is installed**
  (SRF-WEBAUDIT-1 and SRF-NPMALLOWSCRIPTS-1, on `main` with chain 74; Q-ARCH-140640, Q-ARCH-140650). A push writes the
  advisories on those packages into the summary of its job and holds nothing back. He can reverse each.
- **A landing renders first the screens that were made to show what it changed, in both languages** (SRF-RENDERSELECT-1 with
  SRF-RENDERSELECTDE-1, on `main` with chain 74; Q-ARCH-140630), and names those its 20 minutes left out.
- **Quader notices when a Bastion does what no healthy Bastion does** (SRF-BASTIONSIGNS-1, on `main` with chain 75; his order of
  2026-12-30; Q-BAS-96560, Q-BAS-96570). Four things open a sign on the Bastion's registration: a call no Bastion makes, its
  token used as an ordinary credential, work under a name that never made a handshake, and lasting use of what was switched off.
  A sign is written to the audit log and raises an alert, a critical one for these four; it stays until an administrator
  acknowledges it, and it disables nothing by itself. **What he should know:** the Bastion's card shows them since chain 76. New
  open gaps: H-5259 to H-5261. One migration, 00406. He can reverse each.
- **A Bastion goes on serving when the main installation leaves one handshake unanswered** (SRF-BASTIONHANDSHAKE503-1, on `main`
  with chain 75; Q-BAS-96630). It counts the main installation as unreachable only after `bastion.main.unreachable_after`, as
  for the change log; a refused token still acts at once. A request that found no free database connection says in the log who
  held them. He can reverse it.
- **A technical token that gets a new secret while the daily cleanup runs stays** (SRF-TOKENCLEANUPRACE-1, on `main` with chain
  75; Q-AUTH-45840), and a secret of the configuration, one of the settings page and a token of the command line pass beside the
  cleanup.
- **A download goes on while a delivery rule of its remote changes** (SRF-PROXYFLUSHTEST-1, on `main` with chain 75). A change
  of the remote's configuration itself drops its connections as before.
- **The right to read metadata reads documents and no stored file, on every route** (SRF-METAREADCONTENT-2, on `main` with chain
  75; Q-ARCH-149870). A route that hands out a stored file without having asked for it answers `500`, and the kit of the formats
  checks every format for it.
- **A read by the auditor counts as no download** (SRF-TAGMANIFESTREAD-1, on `main` with chain 75; Q-AUTHZ-42960, Q-OCI-47190):
  the manifest of an image's or a model's tag stays readable, and a manifest that carries the content of a file is refused as
  that file is. **What he should know:** a Bastion can still report such a read as a download (H-5267, new). He can reverse it.
- **An endpoint with exposure rules names no member of a virtual repository in any format's error** (SRF-MEMBERNAMES-1, on
  `main` with chain 75; Q-EP-56), the status and the code stay; the replica's log holds the member's own sentence. npm's search
  links there in the project of the addressed repository and orders hits of equal score by name. The management API follows with
  chain 77.
- **A chart that a namespace claim covers leaves a Helm remote's index at the next request** (SRF-HELMROWS-1, on `main` with
  chain 75; Q-HELM-20980, Q-HELM-20981), where it stayed until the upstream's index changed. He can reverse it.
- **A first upload beside a CRAN or a Conda remote passes again once a list the storage has lost is fetched anew**
  (SRF-CRANLISTREFILL-1 with SRF-CONDALOSTINDEX-1, on `main` with chain 75; Q-CRAN-30940). New open gaps: H-5263 and H-5264, for
  a list that is lost and cannot be fetched. He can reverse it.
- **A backup run keeps its lease when the database misses one heartbeat** (R-BAK-013, on `main` with chain 75). A run that
  stalls ends as before.
- **A Bastion's card shows what it did that no Bastion does** (SRF-BASTIONSIGNCARD-1, on `main` with chain 76; his order of
  2026-12-30; Q-UI-94880). The folded card names an open sign before every other warning; inside, each sign says what happened,
  how often and what helps, and an administrator acknowledges it there. The three alerts and the manual lead to the card. He can
  reverse it.
- **A signing key that is withdrawn while an index is built signs nothing more** (SRF-VIRTKEYSLATE-1 with SRF-DEBNOKEYSTATE-1,
  on `main` with chain 76; Q-DEB-63060, Q-REPO-111790), in apt, RPM and Alpine repositories. A rebuild that fails is shown as
  failed on every index of the repository. He can reverse it.
- **After a change of its upstream keys an Alpine remote fetches a package only by an index the new keys verify**
  (SRF-APKSTALEROWS-1, on `main` with chain 76; Q-APK-71250). Without one the answer is `502 apk_upstream_signature_invalid`;
  what the remote stored before is served as before. He can reverse it.
- **A page of an image's tags names a next page only if the caller finds a tag there** (SRF-OCITAGSLINK-1, on `main` with chain
  76; Q-OCI-47280).
- **A list of packages carries at most 500 characters of a description** (SRF-APKVERSIONTEXT-1, on `main` with chain 76;
  Q-API-94810), in every format; the package's own page shows it whole. He can reverse it.
- **A failing object store or a damaged stored file is no longer answered as an unavailable database** (SRF-TXEOFRETRY-1, on
  `main` with chain 76; Q-ARCH-150030); the log names the cause.
- **What a remote records of a fetched file is what the stored document of its upstream says at that moment** (SRF-FILLREADSTX-1
  with SRF-FILLWINDOW-1, on `main` with chain 76; Q-ARCH-150040, Q-ARCH-150140), a yank that arrives meanwhile included. If the
  document is replaced three times during one fetch, the answer is a temporary failure and nothing is stored. H-4929 is closed.
  He can reverse each.
- **A pub package may hold 65,536 files, a very long text in a package's metadata is cut for the display instead of refused, and
  a file with the longest possible name has its checksum files** (SRF-PUBENTRIES-1, SRF-LONGTEXT-1, SRF-CHECKSUMNAME-1 with
  SRF-MAVENPREFIX-1, on `main` with chain 76; Q-PUB-18940, Q-STOR-70210, Q-PYPI-17870, Q-GENERIC-21220). He can reverse each.
- **A package with a very long name is found where it is used** (SRF-LONGNAME-1, on `main` with chain 76; Q-API-69930): the
  dependencies, the filters and the page of a remote's upstream take names of up to 1,024 bytes. One migration, 00407; the
  dependencies of the stored versions are read once more in the background.
- **A link to a file works only while its creator may also download the file** (SRF-LINKNEEDSREAD-1, on `main` with chain 76;
  Q-STOR-70150). **What he should know:** a link whose creator may publish and not download is shown as paused. He can reverse
  it.
- **Only who may download a package from a remote may ask that it be allowed** (SRF-REQUESTFETCH-1, on `main` with chain 76;
  Q-CUR-36950). **What he should know:** an auditor files no request, nor does a reader whose grant or token narrows paths; both
  see the button until chain 77. He can reverse it.
- **The package document of an npm remote carries no inline tarballs** (SRF-NPMATTACH-1, on `main` with chain 76; Q-NPM-23700).
  Every npm client reads each package document once more.
- **An answer that a stop cuts off after its handler returned is counted and logged** (SRF-CUTNOTCOUNTED-1, on `main` with chain
  76; Q-ARCH-150080), so `quader_http_transfers_cut_total` can rise at a restart where it stayed at zero.
- **A stored file counts against the download limits of a Bastion on every route** (SRF-BASTIONTRANSFER-1, on `main` with chain
  77; Q-BAS-106140), a Maven file asked by its `-SNAPSHOT` name included, and a pull a Bastion answers from a caller's own copy
  stands in the download statistics and the audit trail. The interface to a Bastion becomes version 40, so the main installation
  and its Bastions are upgraded together. He can reverse it.
- **The management API of an endpoint with exposure rules names no member of a virtual repository** (SRF-MEMBERNAMESAPI-1, on
  `main` with chain 77; Q-EP-44200), but in the configuration, to who may read it. **What he should know:** the API serves
  Quader's attestation of a member's file there only at a repository that has a rule of its own. New open gaps: H-5269 and
  H-5271, the referrers of an image (closed with chain 79). An endpoint that exposes everything answers as before. He can
  reverse it.
- **A package's path in the index of a virtual RPM or Debian repository holds a tag in the place of the member's name**
  (SRF-RPMMEMBERPATH-1, on `main` with chain 77; Q-EP-44290), on every endpoint, so a member's rename moves no path; the archive
  address of a Terraform module, the vulnerability pages of NuGet and the id of an Ansible role do the same. **What he should
  know:** after the update the RPM indexes are built anew within a minute and the Debian ones within five; until then, and for a
  client until it refreshes its lists, a package path of the old form answers `404`. New open gap: H-5270. He can reverse it.
- **A key taken out of the key ring ends what a Bastion kept for the registry tokens it signed** (SRF-KEYRINGFEED-1, on `main`
  with chain 77; Q-BAS-106170): every Bastion asks again at its next poll. One row of H-385 is gone. He can reverse it.
- **A Bastion is told of every member whose group membership changed** (SRF-FEEDSCRUB-1, on `main` with chain 77; Q-BAS-106180),
  by the member's ID, which the audit event names beside the name. He can reverse it.
- **A CI mapping and the policy it lists stand side by side in Terraform without a change in every plan**
  (SRF-MAPPINGPOLICYPLAN-1, on `main` with chain 77; Q-TFP-17370). The policy shows the mapping in the new attribute
  `mapping_entries`; an entry that gives a mapping more than `read` is a change as before. He can reverse it.
- **A long conversation with the assistant goes on** (SRF-AGENTREPLYSIZE-1, on `main` with chain 77; Q-AGENT-18430), where it
  took no further message once it had grown too large. The assistant then reads the later part, and a line in the panel shows
  where it begins. He can reverse it.
- **The tab Upstream offers a request and a download only to who may download the package** (SRF-REQUESTBUTTON-1, on `main` with
  chain 77; Q-CUR-46530); an auditor sees neither. He can reverse it.
- **After a restore the public trust roots come back into use only once a refresh has reached the state they are held for**
  (SRF-TRUSTFLOORRESTORE-1 and SRF-TRUSTROOTNUMBER-1, on `main` with chain 78; Q-SIG-45710, Q-SIG-45720). Until then **Last
  failure** in the signature settings says which version is missing. An installation that already knows newer keys of the update
  repository holds them no longer than it must. What stays is H-5219, narrowed. He can reverse it.
- **The page says what switching Quader's signing off leaves behind** (SRF-SIGWORDS-1 and SRF-SIGNOFFKEYS-1, on `main` with
  chain 78): the npm keys stay listed, so a version published meanwhile reads as missing a signature until signing is on again
  and Quader has signed it. Words alone; the page, the configuration reference and the manual say it. He can reverse it.
- **A remote whose provider attaches terms says who confirmed which version of them, and when** (SRF-TERMSEVENTKEEP-1, on `main`
  with chain 78; Q-REPO-121420), under **Upstream details** of its settings, for as long as it exists. Nothing of it is sent to
  the provider. **What he should know:** the record begins with this release; a remote confirmed before shows none until its
  terms are confirmed again. One migration, 00408. He can reverse it.
- **A project holds at most 1,000 repositories** (SRF-REPOCOUNT-1, on `main` with chain 78; Q-REPO-121430), as he released it on
  2026-12-25. One more, or a move into a full project, is refused with a sentence that says what helps; a project that holds
  more keeps them. He can reverse it.
- **A repository's page lists every link to its files** (SRF-LINKSOFREPO-1, on `main` with chain 78; Q-UI-104530), in the closed
  section **Shared links**, for who may deploy there, with **Revoke**. The section stands only while a file has a link. He can
  reverse it.
- **A file that Quader itself refuses is shown as Quader's refusal, whatever its format** (SRF-REFUSALKIND-1 and
  SRF-REFUSEDDOC-1, on `main` with chain 78; Q-CUR-46470), with the reader's reason in the technical details. **What he should
  know:** a replica answers for five minutes from the refusal, so a file its upstream corrects waits that long at most;
  **Retry** asks at once. He can reverse it.
- **A file Quader does not read within 30 seconds is refused at that limit, in every format** (SRF-DEADLINEANSWER-1,
  SRF-PYPIDEADLINE-1 and SRF-ZIPOPENDEADLINE-1, on `main` with chain 78; Q-ARCH-159670). A failed download names the limit and
  is tried again; the time of the transfer does not count. He can reverse it.
- **What Quader keeps in memory while it reads a package counts against the replica's memory** (SRF-READCHARGE-1,
  SRF-PARSECHARGE-1 and SRF-ANSMEM-1, on `main` with chain 78; Q-ARCH-169330, Q-ARCH-169340, Q-ANS-175): the entries of an
  archive, the manifest of an image or a model, and the documentation of an Ansible collection. **What he should know:** a
  replica without room answers `503` with a retry, and nothing is refused or marked for it; no limit of a package changes.
  H-4883 is closed and H-4836 narrowed. New open gap: H-5274, the readers of npm and NuGet (closed with chain 80). He can
  reverse it.
- **A model list whose models name more than 100,000 files together is refused** (SRF-OLLREFS-1, on `main` with chain 78;
  Q-OLL-82), with a shared file counted for each model, at a push and at a copy, and the copy dialog says so. H-4882 is closed.
  He can reverse it.
- **A download in the audit log and in the statistics is a file its caller received** (SRF-OWNFETCHCOUNT-1, on `main` with chain
  79; Q-STOR-79970). A file a format reads from an upstream to answer another request is decided, checked and stored as before
  and counts as nobody's download. He can reverse it.
- **With the recording of downloads on, a repository's audit log names who mounted a layer of it into another repository**
  (SRF-MOUNTAUDIT-1, on `main` with chain 79; Q-OCI-57050). The event is a download marked as a mount; it counts in no statistic
  and does not name where the layer went. He can reverse it.
- **A copy that its target refuses is refused before anything is fetched from the upstream** (SRF-COPYFETCHORDER-1,
  SRF-SEESQUIET-1 and SRF-COPYAUDITTWICE-1, on `main` with chain 79; Q-STOR-79990). The target is asked for the right to deploy,
  its patterns and its upload limit; the audit log holds a refusal once for the request and once for a job that decides again,
  and a look at a repository leaves no record. He can reverse it.
- **On an endpoint with exposure rules Quader's own attestation of a member's file is served through a virtual repository only
  where a rule is on that member** (SRF-OCIREFMEMBER-1, on `main` with chain 79; Q-EP-53990), in the API, among an image's
  referrers, by digest and in the file view; a publisher's own signatures are not touched. **What he should know:** a cluster
  policy that demands Quader's attestation at the virtual repository's address needs a rule for the local repository that holds
  the images. An endpoint that exposes everything answers as before. H-5271 is closed. New open gap: H-5273. One migration,
  00409. He can reverse it.
- **A copied, promoted or moved image gets an attestation of Quader's own at its target** (SRF-RECEIPTCOPY-1, on `main` with
  chain 79; Q-OCI-57110), and the source's stays behind; a move deletes it with the image. A publisher's signatures, SBOMs and
  attestations go along unchanged. He can reverse it.
- **Where the main installation accepts no token as a password, every Bastion refuses one itself** (SRF-BASCHECKFORM-1, on
  `main` with chain 79; Q-BAS-115890), without asking and without counting a failed sign-in; the same token sent as `Bearer`
  works. H-5046 is closed. **What he should know:** the interface to a Bastion becomes version 41, so both sides are upgraded
  together. He can reverse it.
- **A Conan client is told to wait at most 30 seconds at a time** (SRF-CONANWAIT-1, on `main` with chain 79; Q-CONAN-20230), as
  NuGet's and Ansible's are; the sentence still names the whole wait. He can reverse it.
- **While a Bastion's token is being renewed, its card says which replicas use which token** (SRF-TOKENREPLICA-1, on `main` with
  chain 79; Q-BAS-115910), and the question before **Invalidate** names the replicas that still use it and those without a
  contact since. He can reverse it.
- **A Bastion shows a package's scripts, changelog and license as the package carries them** (SRF-BASTIONSCRIPTTEXT-1 and
  SRF-BASTIONHISTORY-1, on `main` with chain 79; Q-BAS-115920), and an image's build history, user and environment too. An
  address of the main installation in them reads `[internal address]`, and the page says how many there were. He can reverse it.
- **A Bastion's card warns when more replicas run than its limits are divided by** (SRF-BASTIONOVERNUMBER-1, on `main` with
  chain 79; Q-BAS-115930), with both numbers and what to do; it stands on the tab **Blocks** too. Only a Bastion without a
  Valkey of its own can show it, after ten minutes. He can reverse it.
- **An RPM or a Debian remote can have a virtual repository of another Quader as its upstream** (SRF-QUADERUPSTREAM-1, on `main`
  with chain 80; R-RPM-016, R-DEB-022): it fetches the members' packages too and checks each against the index. **What he should
  know:** the roles of an Ansible repository are found that way with chain 86 (SRF-ANSROLEUPSTREAM-1). He can reverse it.
- **A RubyGems or a Conan version that its upstream no longer lists carries the mark "no longer upstream" at once**
  (SRF-DELISTMARK-1, on `main` with chain 80; Q-REPO-131280), also where its file is stored after the list. He can reverse it.
- **A file of a Terraform module that cannot be read costs the module no README** (SRF-MODULEREADME-1, on `main` with chain 80;
  R-TF-022); the tab **Inputs** names a `.tf` file that was not read, with the reason. He can reverse it.
- **What Quader keeps of an npm or a NuGet package's entries while it reads them counts against the replica's memory**
  (SRF-OWNREADERS-1, on `main` with chain 80; Q-NPM-33570, Q-NUGET-52770), as in every other format; a replica without room
  answers `503` with a retry. **What he should know:** a NuGet remote refuses a fetched package with several `.nuspec` files at
  its root. H-5274 is closed. He can reverse it.
- **After a restore a newer release of Quader brings the public Sigstore root and npm's registry keys back into use, whatever
  their number** (SRF-TRUSTRENUMBER-1, on `main` with chain 80; Q-SIG-55600), where it was built after the refresh the restore
  waits for. New open gap: H-5275. One migration, 00410. He can reverse it.
- **A property's key shows every character it holds** (SRF-KEYBLANK-1 and SRF-VALUEBIDI-1, on `main` with chain 80;
  Q-STOR-80000): a key with an invisible character, a space other than the plain one or a space at an end is refused, and one
  that is stored can still be searched for. A value stays free text, and the page draws a character that changes the direction
  of the text as a small mark with its name. He can reverse it.
- **A page no longer moves when its icons arrive on a first visit** (SRF-LOADSTILL-1 with SRF-ICONFONTSHIFT-1, on `main` with
  chain 80; Q-UI-104680). An icon has its room from the start. He can reverse it.
- **The Compose setup starts Quader only once its database answers over TCP** (with SRF-UIDEVREADY-1, on `main` with chain 80;
  Q-ARCH-1541), so the first start on an empty volume waits for the database itself. He can reverse it.
- **Downloads that wait for a remote's free fetch slot get it in the order they came** (SRF-SLOTQUEUEORDER-1, on `main` with
  chain 80; Q-REPO-131340); one that waits for its repository's share holds no other repository's download back. He can reverse
  it.
- **Another upstream address of a remote starts its mirror from nothing** (SRF-PASSROWHELD-1, on `main` with chain 80;
  Q-REPO-131350): the next pass is due at once and reads everything, and the packages the repository holds stay. **What he
  should know:** the new address is asked for the names of those packages. H-5217 is narrowed. He can reverse it.
- **A failed download names the limit of Quader's that was crossed, sizes as sizes, and says who can raise it**
  (SRF-BOUNDKEYS-1, SRF-BOUNDWHO-1 and SRF-ANSROLES-1, on `main` with chain 80; Q-CUR-56420), nobody included. H-4538 is closed.
  He can reverse it.
- **The vulnerability screens leave out a remote's package whose name a local repository claims** (SRF-VULNCLAIM-1, on `main`
  with chain 81; Q-VULN-51170), in the list, the counts, the trend, the export and the grades, as the package screens do. **What
  he should know:** who manages the remote still sees the findings, and so does a reader of a virtual repository whose pin rule
  leaves the name to the remote. He can reverse it.
- **The claim a first publish sets has the findings of its name evaluated again at once** where another local repository stores
  a package of that name (SRF-AUTOCLAIMEVAL-1, on `main` with chain 81; Q-VULN-401), and a save of many claims takes less time
  (SRF-CLAIMWRITETIME-1). He can reverse it.
- **A remote created for the Flutter SDK delivers the two folders the SDK reads and nothing else** (SRF-FLUTTERRULES-1, on
  `main` with chain 81; Q-GENERIC-31150, Q-UI-114460). The mode and the folders stand below **Advanced settings** of the
  creation form and can be changed there. **What he should know:** a remote that exists keeps its rules, and one made by hand
  with the SDK's address gets none, which is what H-5186 says now. He can reverse it.
- **An Ansible remote that delivers only allowed roles asks its upstream for those roles alone** (SRF-ROLERULES-1, on `main`
  with chain 81; Q-ANS-30180), where the rules name them by their numbers. **What he should know:** a rule with a pattern still
  has every role looked up by its name (H-5070). He can reverse it.
- **A copy or a move refuses a file whose stored copies are missing or damaged** (SRF-COPYBLOB-1, on `main` with chain 81;
  Q-STOR-865), and says what happened and who helps. A file that is still being checked for malware or signatures is asked for
  at once, so the same copy passes a moment later (SRF-COPYSCAN-1; Q-STOR-90170). He can reverse it.
- **A copy counts every file the source keeps from its caller, and names none** (SRF-COPYNAME-1, on `main` with chain 81;
  Q-STOR-90180). He can reverse it.
- **A NuGet package copied out of a remote is held to a push's rules for its dependencies** (SRF-NUGETCOPYCHECK-1, on `main`
  with chain 81; R-NUGET-005), and a provenance, core metadata or attestations that a copy brings to a held file of PyPI or
  RubyGems are named at that file (SRF-COMPANION-1; Q-STOR-90200). H-4810 is closed. He can reverse it.
- **Reading a page records no refused right to manage in the audit log** (SRF-MANAGEASK-1 and SRF-ADDRSHARED-1, on `main` with
  chain 81; Q-AUTHZ-52950); an act that is refused records one refusal, for the right it needed. He can reverse it.
- **A download an administrator starts by hand is charged under the administrators' limits, whatever the token's scope**
  (SRF-CHARGEADMIN-1, on `main` with chain 81; Q-LIM-18). He can reverse it.
- **A connection test names a refused client certificate, the outbound proxy's own TLS failure and Quader's bound on an answer's
  headers** (SRF-TLSALERT-1, SRF-PROXYALERT-1 and SRF-HEADSTAGE-1, on `main` with chain 81; Q-REPO-131440). A download that
  fails so answers `outbound_proxy_tls_failed`, which pauses no upstream, and the audit log holds a certificate of the proxy
  that is not trusted. He can reverse it.
- **The page Explain access shows what the inline grants of a CI mapping give** (SRF-EXPLAIN-1, on `main` with chain 81), and
  tells no more about an exposed repository than the endpoint it is asked on shows (SRF-EXPLAINEP-1; Q-AUTHZ-53040). H-4992 is
  closed. He can reverse it.
- **A CI mapping holds at most 256 inline grants, each with at most 256 policies and 256 groups** (SRF-CIGRANT-1, on `main` with
  chain 81; R-CI-013), and refused exchanges of CI tokens are summed for the /64 of an IPv6 address, as the limit in front of
  them counts (SRF-IPV6FOLD-1; H-419 is narrowed). He can reverse it.
- **A version of an RPM or a Debian package stays in a remote's list until its last cached file is removed** (SRF-LEADREMOVED-1,
  on `main` with chain 82; Q-RPM-70720), whichever architecture went first, and the log names an RPM package that a remote
  leaves out for the type of its checksum (SRF-RPMSHA224ROW-1). He can reverse it.
- **The files of a model and the layers of an image count as no publish, on every address** (SRF-WRITECLASSFORMATS-1 and
  SRF-OLLAMAPATHWRITE-1, on `main` with chain 82; Q-LIM-34980): a publish is the manifest, the commit or the file that makes a
  version. **What he should know:** the steps of an upload have no figure of their own (H-5099); the figures of all requests
  hold for them. He can reverse it.
- **A request whose client left is no error any more** (SRF-GONELOG-1, on `main` with chain 82; R-OPS-010). It stands in the
  request log, the metrics and the traces with the status 499, and not in the overview's count of errors. He can reverse it.
- **A background download that waited too long for another change says so** (SRF-QUEUEBUSYWORDS-1, on `main` with chain 82;
  Q-ARCH-48850), and the sentence for an upload says that nothing was stored. He can reverse it.
- **A later part of a large file waits for the download that runs on another replica, as long as that moves**
  (SRF-PARTFOLLOWS-1, on `main` with chain 82; Q-REPO-142110), instead of fetching the file a second time. **What he should
  know:** it is served from the stored file, so nothing arrives before the other download has ended. A part at the file's start
  waits as before. He can reverse it.
- **A confirmation of names behind local packages counts for what was shown** (SRF-SHADOWCONFIRMCHANGE-1, on `main` with chain
  82; Q-REPO-53370): the same names in front of another member, address or virtual repository are asked about again, and the
  dialog says that something changed. He can reverse it.
- **Enabling a remote compares the names of its upstream with the local packages for CRAN, Debian, Helm and RPM too**
  (SRF-SHADOWFILLDISABLED-1, on `main` with chain 82; Q-REPO-142090). **What he should know:** the first save can say that the
  names could not be checked in time, since the index is read then; the save after it knows them. For a Conda channel with a
  classic index the list is read once for all names (SRF-SHADOWCONFIGBATCH-1). He can reverse it.
- **A Bastion's request log says more** (SRF-GUILIMITER-1, SRF-BASTIONLOGHOST-1, SRF-DENYREASON-1 and SRF-TRACEPEERS-1, on
  `main` with chain 82; Q-OPS-20110, Q-BAS-126250): the limit that refused a request, the host it was sent to, and why it was
  answered `401` or `403`, the last in the main installation's log as well. The Bastion's record names the main installation's
  request; one trace ID for both needs `tracing.trusted_peers`, which the chart describes and never fills. He can reverse it.
- **A Bastion keeps a refusal of an anonymous request for the address it was given to** (SRF-ASKEDLATELY-1, on `main` with chain
  82; Q-BAS-560). What anonymous callers may read stays one answer for all. He can reverse it.
- **Where the web interface has a host of its own, every address for a client names a host that serves it** (SRF-SETUPHOST-1 and
  SRF-CLIENTADDRESSHOST-1, on `main` with chain 82; Q-EP-64020, Q-EP-65420): the client setup, the guides, the commands on the
  pages, a repository's addresses, a download address and a CI snippet. **What he should know:** the first endpoint that serves
  the packages is named, in the order of the configuration; there is no setting for it, and a reader who is not signed in is
  told no other host. The link to a file and the address for ClamAV follow the rule with chain 83 (SRF-LINKHOST-1). He can
  reverse it.
- **Another address of a well-known registry asks for the names behind local packages first** (SRF-SHADOWADDRESSUPSTREAM-1 and
  SRF-SHADOWSERVEDNOBODY-1, on `main` with chain 82; Q-REPO-131470), as any other remote's does. The dialog asks "Let local
  packages answer first for these names?" for every change of this kind, and its button is **Save**. He can reverse it.
- **The upload button appears once the page knows whether its host takes the upload** (SRF-UPLOADBRIEFLY-1, on `main` with chain
  82; Q-EP-25990), and on a narrow screen the rules of an endpoint that is no longer configured stand under their own name
  (SRF-HOSTSLABELSPAN-1). He can reverse it.
- **What a job reads counts against the memory of its process, on a worker too** (SRF-MEM-2, on `main` with chain 82;
  Q-ARCH-179560). **What he should know:** a job without room waits and is tried again later, and a check of a signature that
  had to wait spends no attempt. H-4815, H-4836 and H-5207 are closed. New open gap: H-5276, a worker whose memory stays full
  without a job has no watch that restarts it. He can reverse it.
- **The index of a virtual RubyGems repository is built gem by gem** (SRF-GEMSMEM-1, on `main` with chain 82; Q-GEMS-38490) and
  holds a part of the memory it held; its files are the same. How much a repository at the bound needs was not measured
  (H-4841). And a Maven mirror plans a version again whose POM had to wait, so that no version stays without its main file
  (SRF-MAVENPOMWAIT-1; R-MVN-015). He can reverse it.
- **The daily clean-ups go by the settings as they are when they remove** (SRF-EXAMINEDRETENTIONREAD-1, SRF-SWEEPDELETINGREPO-1
  and SRF-EXAMINEDPAUSE-1, on `main` with chain 83; Q-ARCH-114060): a version fetched for examination alone is kept where the
  days, the delivery mode or a rule changed after the run began, and nothing of it is removed while deletions are paused. The
  first save ever of the time for untagged images waits for a clean-up like every later one, and says so where it waits too long
  (SRF-OCIRETENTIONFIRSTSET-1 and SRF-OCISETTINGWAITWORDS-1; H-5221 is closed). He can reverse it.
- **The audit log names the old and the new server of a remote whose address changed** (SRF-ADDRESSAUDIT-1, on `main` with chain
  83; R-OPS-016): the scheme, the host and the port. **What he should know:** the path is never named, since it can hold a
  secret; the event says only that it differs. He can reverse it.
- **A first upload beside an upstream that answers `403` for a missing folder is checked** (SRF-SHADOWFORBIDDEN-1 and
  SRF-SHADOWABSENTSETTLE-1, on `main` with chain 83; Q-REPO-153590). A folder counts as missing where the remote reads the same
  upstream after the refusal and the folder is then refused again. The answers and the dialog say whether a remote was late,
  refused the request or gave no usable answer (SRF-SHADOWFILLOUTCOME-1; Q-REPO-153600). **What he should know:** H-5208 stays,
  narrower, for a channel that refuses every folder Quader asks for, and an upstream that throttles with `403` and no time to
  wait can be read as one that lacks the folder (new open gap H-5277). He can reverse it.
- **A new alert, `QuaderFetchQueueFull`, says that downloads through a remote keep waiting in vain** (SRF-FETCHQUEUEALERT-1, on
  `main` with chain 83; Q-HA-63320): more than ten refusals of one remote in 15 minutes, for 15 minutes. **What he should
  know:** the number is chosen, not measured, and one caller at its own part does not raise it. He can reverse it.
- **A download that waits for another one is answered for itself** (SRF-FLIGHTFOLLOWERBUSY-1, SRF-SHAREDREFERENCE-1,
  SRF-CLIENTBUILDPANIC-1, SRF-FLIGHTREADS-1 and SRF-ENDEDFLIGHT-1, on `main` with chain 83; Q-REPO-8400): with its own settings
  and its own request ID, and it gets the file where the background download it joined just ended. The `Cache-Status` says `hit`
  for a file another request stored (SRF-COLLAPSEDSTATUS-1; Q-REPO-153550), and a copy that ran out of time says that the time
  is Quader's own (SRF-RENEWWORDS-1). He can reverse it.
- **A full spool says what fills it** (SRF-SPOOLWHO-1 and SRF-SPOOLSHAREFIRST-1, on `main` with chain 83; Q-OPS-21280,
  Q-STOR-91480). **What he should know:** `quader_spool_used_bytes` has a new label, `kind`, so a dashboard of his own that
  reads it needs the sum over it; the shipped alert has it. The log names a caller that holds half of the spool or more by its
  ID, never by a name. He can reverse it.
- **A model or dataset that was renamed at Hugging Face says so** (SRF-HFMOVEDSHOWN-1 and SRF-HFMOVEDREFS-1, on `main` with
  chain 83; Q-HF-26000, Q-CUR-66930): its page names the current name, a bulk download by the former name ends with one row that
  says it, and a gated model's former name leads to the current one. **What he should know:** the page shows the name Quader
  stored last and asks the upstream nothing. He can reverse it.
- **A file of a Hugging Face model that was made for a SHA-1 collision is refused** (SRF-HFGITHASH-1, on `main` with chain 83;
  Q-HF-25990), by a remote and by a commit, each naming the file; a request for the facts of many paths is answered in one pass
  (SRF-HFPATHSINFO-1). He can reverse it.
- **An opened image lists the images that a version or a branch names first** (SRF-REPOIMAGEORDER-1, on `main` with chain 83;
  Q-UI-115200), on a Bastion too, and an image filtered by a tag shows the tags that match, the others behind a button
  (SRF-FILTEREDTAGS-1). He can reverse it.
- **A file's link and the address for ClamAV installations name a host that serves them** (SRF-LINKHOST-1, on `main` with chain
  83; Q-EP-65420). Where Quader can name none, the page says so in one sentence. He can reverse it.
- **A save of a Debian or RPM repository does not wait for open uploads** (SRF-DEBSTEPSETTINGS-1, on `main` with chain 83;
  Q-ARCH-180850). **What he should know:** an upload that reaches its end after the save is held to the new settings, so a
  package of an architecture or a folder depth that was taken away is refused then. The bound of a Debian repository's suites
  holds for uploads side by side too (SRF-DEBSUITECOUNT-1). He can reverse it.
- **Uploads into one folder of an RPM repository run side by side** (SRF-RPMPRECOMMIT-1, on `main` with chain 83; Q-RPM-72130)
  and wait for each other only while they are stored. One migration, 00412, which moves the count of a folder to that step. He
  can reverse it.
- **A file that could not be checked for malware names the bound it met, and a new bound checks it again** (SRF-SCANTIMEVALUE-1,
  SRF-KEPTFINDLIMITS-1, SRF-ENTRYBOUNDNAME-1 and SRF-MALWARELIMITTEXT-1, on `main` with chain 83; Q-MAL-88230, Q-MAL-88240,
  Q-MAL-88260): the time of a scan is a limit with a value now, a bound of Quader's own is called so, and a find that a later
  check could not read is checked again too. The details say where the model check did not read every file of an archive
  (SRF-ARCHIVEBOUNDSAID-1; Q-MAL-88250). **What he should know:** the first start with this version asks once more for every
  file a limit kept from being checked, since the time is a part of the limits now. He can reverse it.
- **A file that gets the name of a pickle later is checked under that name** (SRF-PICKLENAMEDUE-1, SRF-NAMEDPENDING-1 and
  SRF-NAMEELSEWHERE-1, on `main` with chain 83; Q-MAL-88270, Q-MAL-11610, Q-MAL-11620). Where only checked artifacts are served,
  the file waits for that check, and what the check could not read holds for the files with such a name alone; the same bytes
  under other names keep their verdict. One migration, 00413, four columns of the verdicts. He can reverse it.
- **A change of a well-known registry decides by what is stored when it is made** (SRF-SINGLEPATHREADLOCK-1,
  SRF-SWITCHONRETIRED-1 and SRF-ADDRESSDECLAREDACCOUNT-1, on `main` with chain 83; Q-REPO-93830): the switch, the level, the
  clients, the address and the account hold the registry before they read it, and **Switch all on** leaves a registry as it is
  that changed meanwhile. An owner is not added to a repository that has gone (SRF-OWNERADDLATE-1; Q-AUTHZ-33690). **What he
  should know:** where another change of the same registry or repository takes too long, the act answers that the repository is
  busy and stores nothing. He can reverse it.
- **Two changes at once that move what a virtual repository serves are checked one after the other** (SRF-SHADOWTWOCHANGES-1, on
  `main` with chain 83; Q-REPO-166360), so the second one is asked about the names that come up only with the first. **What he
  should know:** such changes of the whole installation wait for each other, and one that waits too long answers 503. A pull, a
  publish and a save that moves nothing of it take no part. He can reverse it.
- **After a restore every yank, retirement, retraction, unlisting and deprecation is as it was last set** (SRF-MARKSJOURNAL-1,
  on `main` with chain 83; Q-HA-63450; H-5142 is closed), for versions the restored repository serves with the same file. **What
  he should know:** but for npm and NuGet, an act from before this version left no entry in the journal and is not repeated.
  Neither is one on a version that lay in the trash can or came after the backup, which the replay names (new open gap H-5278).
  He can reverse it.
- **After a restore a claim made by hand is one again, with the owners it had last** (SRF-CLAIMREPLAYKIND-1,
  SRF-REPLAYOVERLAP-1, SRF-RESERVEDREPLAYOWNER-1 and SRF-REPLAYCLAIMEVAL-1, on `main` with chain 83): a claim the replay widens
  over another repository's name has its repository switched off until someone has looked, and the findings of a claimed name
  are decided again. Switching such a repository on answers how many of its claims overlap (SRF-ENABLEOVERLAP-1). **What he
  should know:** the page does not show that answer yet (SRF-ENABLEOVERLAPSHOWN-1). He can reverse it.
- **The page of an Alpine and of a Conda package shows the scripts it carries** (SRF-INSTALLSCRIPTS-4 and SRF-INSTALLSCRIPTS-5,
  on `main` with chain 84; R-APK-11560, R-CONDA-11570), as those of a Debian and an RPM package do: when each runs, and its text
  behind **Details**, on a Bastion too. **What he should know:** the names of a Conda package's scripts stand at once and their
  texts a moment later, since a job reads them; a text Quader could not read is named so. Three migrations, 00414 to 00416.
  Rendered and looked at. He can reverse it.
- **The index of a virtual RubyGems repository is built when it has to be, and pauses between two builds** (SRF-GEMBUILDBURST-1,
  SRF-GEMSFETCHMISSING-1, SRF-GEMSREADWHOLE-1 and SRF-GEMROUTINGSTALE-1, on `main` with chain 84; Q-GEMS-38870, Q-GEMS-38880,
  Q-GEMS-38890, Q-GEMS-38930): a pushed gem waits for no other member's upstream, a claim elsewhere starts no build, and a build
  goes by the claims and settings stored when it runs. **What he should know:** in a large repository a gem pushed right after a
  long build is listed after two of its lengths; a small one lists it at once, as before. One migration, 00417. New open gap:
  H-5279. He can reverse it.
- **A gem's name is held in every spelling of case where Quader takes them as one** (SRF-GEMRESERVEDFOLD-1 and
  SRF-GEMUNREADSPELLING-1, on `main` with chain 84; Q-GEMS-38910, Q-GEMS-38940): a reservation covers every spelling in a local
  repository, and another caller gets `403 name_reserved`; a remote holds two names that differ in case as two gems, as its
  upstream does. A copied version brings one build for a platform and a Ruby (SRF-GEMCOPYBUILDS-1; Q-GEMS-38920), and the tab
  **Files** marks the file of a platform that was yanked alone (SRF-GEMYANKEDFILE-1; Q-GEMS-38900). He can reverse it.
- **A client that asks for a later part of a large file no longer waits for the whole background download**
  (SRF-RANGEBACKGROUND-1, on `main` with chain 84; Q-REPO-166280): it takes the download over and reads its part as it arrives.
  **What he should know:** a file is taken over once per replica within `proxy.fetch_wait_timeout_seconds`, and the part in
  flight is fetched again then. H-2927 is amended. He can reverse it.
- **A large file's fetch counts one part on its caller's share of the temporary storage from start to end** (SRF-STAGEDPARTS-1
  and SRF-BOUNDENDPOLL-1, on `main` with chain 84; Q-STOR-104190, Q-STOR-104200), and is refused before its first byte where the
  share has no room. One that waits for another replica holds no fetch slot meanwhile, and a replica that shuts down waits no
  longer than its bound (SRF-WAITONTESTS-1; Q-REPO-734). No screen. He can reverse it.
- **The section Names says why its names cannot be changed** (SRF-NAMESWHY-1 and SRF-APPLIESCUT-1, on `main` with chain 84;
  Q-UI-125540), and the choice where a claim applies is whole on a phone. The other sentences that are new: a full queue of
  clean-ups, the part of a template of a CI mapping its fixed text must stand in, who reads the description of an instance-wide
  clean-up rule, and four answers that say what they wait for (SRF-CLEANFULL-1, SRF-ANCHORTEXT-1, SRF-RULEDESC-1 and
  SRF-BUSYSENTENCES-1). Rendered and looked at. He can reverse each.
- **The page of the Bastions opens without a pause on a phone, and a section that opens shows no empty strip**
  (SRF-BASTIONPAGEPACE-1 and SRF-FOLDSTRIP-1, on `main` with chain 84; Q-UI-125575). The page of a well-known registry keeps
  what is typed in **Address** and **Account** while something else on it changes (SRF-ADDRESSFORMKEPT-1); the two last search
  fields say when a text was cut (SRF-FIELDBOUND-1); and the comment after a value in a YAML snippet has a comment's colour
  (SRF-CODECOMMENT-1). He can reverse each.
- **The list of a large ClamAV database's members is read to its end** (SRF-MEMBERLISTTIME-1, on `main` with chain 84;
  Q-CLAMAV-20): the read has the five minutes its bounds name, on a busy worker too. No setting and no screen. He can reverse
  it.
- **A batch of repositories asks about the names of all its entries at once** (SRF-SHADOWBATCHROUNDS-1,
  SRF-SHADOWBATCHFIRSTPASS-1 and SRF-SHADOWCREATEDREMOTE-1, on `main` with chain 84; Q-REPO-179180): a batch with a refused
  entry reports every refused entry, asks no remote and asks for no confirmation. What a Debian or RPM remote answers about a
  name counts for the suites and paths it was asked in (SRF-SHADOWSCOPEKEY-1). **What he should know:** a remote the batch
  itself creates is not asked, and the answer says to create it first. No screen. He can reverse it.
- **A row of the tab Downloads offers Retry and Cancel only to who may use them** (SRF-RETRYBUTTON-1, on `main` with chain 84;
  Q-CUR-79730), and a model's download is named by its branch, its tag or its date (SRF-DOWNLOADCOMMIT-1; Q-UI-128010); the
  commit's hash stands behind the button for checksums. Rendered and looked at. He can reverse it.
- **What a download keeps until it is stored, and what a job was handed last, count against the memory bound**
  (SRF-FILLCHARGE-1, SRF-QUERYBODYCHARGE-1 and SRF-JOBREADCHARGE-1, on `main` with chain 84; Q-ARCH-192340, Q-ARCH-192350;
  H-1730 is closed, H-5231 and H-4137 are narrower). **What he should know:** a replica whose memory is taken answers `503
  server_busy` where it read on before, and a client repeats the request; a job waits for room. No new setting. He can reverse
  it.
- **A Bastion's searches find a name with a slip** (SRF-BASTIONSIMILAR-1, on `main` with chain 84; Q-BAS-137430), after every
  match of the text itself. He can reverse it.
- **A Bastion serves a signature object with the bytes that were signed, and shows no address of the main installation from the
  day it is added** (SRF-CATALOGSALT-1, on `main` with chain 84; Q-BAS-137440). **What he should know:** every catalogue is
  rendered whole once after the update, and once more whenever an address of the main installation changes. He can reverse it.
- **A Bastion logs a client certificate it refuses as a warning with the reason** (SRF-BASTIONCERTLOG-1, on `main` with chain
  84), without the client's address, and keeps reporting the downloads of what it holds after its host is bound to another
  repository (SRF-RENEWEDCOUNT-1). He can reverse each.
- **The shadowing check goes by a current index** (SRF-SHADOWINDEXAGE-1 with SRF-SHADOWSTALEINDEX-1 and
  SRF-SHADOWCREDEVIDENCE-1, on `main` with chain 85; Q-REPO-192010, ADR-953): before Quader says that no remote serves a name,
  it renews an index past its period, or one it read before the remote's credential or headers changed, for Alpine, Conda, CRAN,
  Debian, Helm and RPM. **What he should know:** an upstream that is down stops no first upload beside an index that was only
  past its period; beside one read with the former credential such an upload without the right to manage answers `503` until the
  index is renewed. An answer that was asked for before such a change is not stored after it (SRF-FETCHACROSSCHANGE-1;
  Q-REPO-192540). One migration, 00421. No screen. He can reverse each.
- **A role of a collection from a remote shows its options beside its README, and the search finds it by them**
  (SRF-COLLECTIONROLEDOC-1 and SRF-ANSIBLEROLENAME-1, on `main` with chain 85; Q-ANS-40730; H-5177 is closed). Versions cached
  before are read again on their own. One migration, 00422. Rendered and looked at. He can reverse it.
- **The tab Revisions of a Conan version shows which recipe revision a cleanup rule deletes and when** (SRF-CONANREVBADGE-1, on
  `main` with chain 85), with **Keep** beside it, and the error of a refused archive says that its ratio is counted over the
  whole archive (SRF-CONANRATIOWORDS-1). Rendered and looked at. He can reverse it.
- **Terraform can say that a remote has no request limit** (SRF-TFNOPACE-1, on `main` with chain 85; Q-TFP-27900; H-3022 is
  closed): `0` stands for no limit, and for the system's bound of a file's size. Its shadowing error says why names were not
  checked, and what to do (SRF-TFSHADOWLATE-1). He can reverse each.
- **The page of a Maven version, a Terraform module and a pub package says which code of it runs where it is used**
  (SRF-MAVENPROCESSORS-1, SRF-TFPROVISIONERS-1 and SRF-PUBHOOKS-1, on `main` with chain 85): the annotation processors of a
  Maven version's main JAR, the provisioners of a Terraform module's resources and of its submodules, and a pub package's build
  hooks, each as text. **What he should know:** a version whose file was not read says nothing. Rendered and looked at. He can
  reverse it.
- **A pub remote's archive that Quader could not read is the version its path names** (SRF-PUBUNREAD-1, on `main` with chain 85;
  Q-PUB-29510): what blocks the version blocks the stored file, the clean-up rules count it, and a later release reads it again.
  A package's clients read its advisories again when one of them no longer names it (SRF-PUBNAMEGONE-1; Q-PUB-29520), and a
  pubspec whose keys two readers would read differently is refused with its line (SRF-PUBYAMLFLOW-1; Q-PUB-29530). One
  migration, 00420, whose table chain 90 drops again (SRF-PUBADVISORYRANGE-1). He can reverse each.
- **What Quader says of a Debian package is the same for an upload, a copy and a cached file** (SRF-DEBREMOTEFIELDS-1,
  SRF-DEBDESCRIBEBOUND-1 and SRF-DEBDESCRIBELOST-1, on `main` with chain 85; Q-DEB-73920, Q-DEB-73930): control data past a
  bound is refused with a sentence that names it. The file list of a package opens without waiting for its changelog, and its
  texts hold no hidden direction marks (SRF-DEBCONTENTSPAGE-1 and SRF-DEBTEXTCONTROLS-1; Q-DEB-73940). The status of a mirror
  says in a sentence which suite a pass left out and why (SRF-DEBMIRRORNOTE-1; Q-DEB-73960), and the search in the packages'
  control data reads an index (SRF-DEBFINDCONTROL-1; Q-DEB-73950). One migration, 00418. Rendered and looked at. He can reverse
  each.
- **The list of trust anchors marks an anchor that a restore switched off** (SRF-ANCHORMARK-1, on `main` with chain 85;
  Q-SIG-66850), with what to check before it is switched on. The details of a blocked signature claim a match with the content
  only where a key has checked it (SRF-BLOCKEDUNKNOWNKEY-1; Q-SIG-66870), a private Sigstore's trusted root has at most 512 KiB
  (SRF-ANCHORSIZEFORM-1; Q-SIG-66880), and the signatures of a file with a very long path are fetched too
  (SRF-SIGFETCHLONGPATH-1; Q-GENERIC-42390). One migration, 00419. Rendered and looked at. He can reverse each.
- **A field for a key shows each line of the pasted key as one line** (SRF-KEYFIELDMONO-1, on `main` with chain 85;
  Q-UI-125460). With it: an unlisted remote shows its tabs **Upstream** and **Downloads** only to who may see them
  (SRF-QUEUETABS-1; Q-UI-125465); a chart whose provenance file is refused is shown as published, and the dialog takes another
  file (SRF-HELMPROVRETRY-1; Q-HELM-31990); a full Alpine directory or Conda list is named in the reader's language
  (SRF-FULLWORDS-1; Q-UI-125475); the filters of a drawer stand one gap apart (SRF-PERSONFIELDROOM-1; Q-UI-125480); the form of
  a new CI issuer reads the server's address again with **Retry** (SRF-ADDRESSREADRETRY-1; Q-UI-125485); and the question before
  the delete of a virtual repository speaks of its members' claims (SRF-VIRTDELETEWORDS-1; Q-UI-125490). Rendered and looked at.
  He can reverse each.
- **A generic remote follows a name that moves at an upstream that takes no `HEAD`** (SRF-GENERICHEADREDIRECT-1, on `main` with
  chain 85; Q-GENERIC-41830): it asks with a `GET` and reads no byte of the body. Its tab **Downloads** lists the two downloads
  the remote refuses itself (SRF-GENERIC502ROW-1; Q-GENERIC-41840); its guide says whether a stored file follows the upstream,
  to every reader of the repository, and the line for the Flutter SDK stands wherever the repository serves it
  (SRF-GENERICGUIDEKEEP-1 and SRF-FLUTTERLINE-1; Q-GENERIC-41860). Under the signature gate the settings of a remote say what a
  switched-off signature fetch refuses (SRF-FETCHOFFWARN-1; Q-SIG-66270). Rendered and looked at. He can reverse each.
- **The answer of a Go publish is one short line** (SRF-GOPUBLISHLINE-1, on `main` with chain 85; Q-GO-34070): it names three of
  the folders it left out and counts the others. A copy that could not bring the checksum database's record names who can copy
  it again (SRF-GOCOPYOWNERNOTE-1; Q-GO-23372). Rendered and looked at. He can reverse each.
- **An npm package that is a plain tar is published by the importer and sent once from the screens** (SRF-NPMPLAINTARUI-1, on
  `main` with chain 85; Q-NPM-44605). He can reverse it.
- **A pipeline's package lists are filtered by the database, as a user's are** (SRF-CIREADSET-1 and SRF-READSETKEY-1, on `main`
  with chain 85), and an unchanged filtered index of Conda, CRAN or RubyGems is not downloaded again by it; H-4113 is closed. A
  mapping whose own time is over gives a token the internal level no more (SRF-ENDEDINTERNAL-1; Q-AUTHZ-423). No screen. He can
  reverse each.
- **The addresses of a CI issuer are `https` URLs without a user name or a password** (SRF-ISSUERUSERINFO-1, on `main` with
  chain 85), in the API and in the configuration. **What he should know:** a configuration with another address is refused at
  the start, with the key's name. Quader warns at its start when an endpoint's links name a web interface that is not served
  (SRF-ENDPOINTPAGEADDR-1). He can reverse each.
- **An exposure rule that goes with a deleted repository is always in the audit log** (SRF-EXPOSURELATERULE-1, on `main` with
  chain 85); a rule that waits too long for a change of its repository answers `503 repository_busy`. A request with an expired
  `Idempotency-Key` does not wait for the hourly clean-up (SRF-IDEMPOTENTCLEANUP-1). No screen. He can reverse each.
- **A failure of the language model says so in the assistant's panel, and nothing in the panel scrolls sideways**
  (SRF-AGENTHEAD-1 and SRF-AGENTPANEL-1, on `main` with chain 85). A question counts against its user's day also when the
  browser leaves in the middle of the answer (SRF-AGENTTOKENS-1), and the connection test says in words why a tool call failed
  (SRF-AGENTTEST-1; R-UI-288). Rendered and looked at. He can reverse each.
- **Every RateLimit field names a wait the client sits out** (SRF-RATELIMITCLASSES-1 and SRF-RATELIMIT503-1, on `main` with
  chain 85; Q-LIM-45400; H-2275 is closed), and a copy or a restore refused for want of memory is counted among the requests the
  replica turned away (SRF-CHARGENOWSHED-1). He can reverse each.
- **The chart and the server count every cache when they check a server's memory limit** (SRF-CACHEBUDGETS-1, on `main` with
  chain 85). **What he should know:** the least limit of a serving pod with the default caches is 1,896 MiB; the chart's default
  and its three profiles pass, and the chart refuses a smaller limit. A Bastion's replica keeps its Go memory within its
  container's limit (SRF-BASTIONMEMLIMIT-1). He can reverse each.
- **The server of the Compose setup has 1.5 GiB, and its long queues half the default slots** (SRF-COMPOSEMEM-1, on `main` with
  chain 85; Q-HA-62140); idle it takes less than a tenth of it. Since chain 90 it has 1.625 GiB (SRF-CATALOGUETOTAL-1). The
  secrets its first start makes are letters and digits (SRF-COMPOSESECRET-1). He can reverse each.
- **A Bastion fetches a kept file it cannot read any more once for everyone who waits for it** (SRF-BASTIONREFETCH-1, on `main`
  with chain 85; Q-BAS-136530), and serves each on its own permission. No screen. He can reverse it.
- **Quader warns 30 days before the upstream keys of a Debian or an RPM remote end** (SRF-KEYEXPIRYSOON-1, on `main` with chain
  86; Q-DEB-76180): the settings name each key with how long it is valid, and the alert `QuaderUpstreamKeysExpiring` fires until
  a later key is there. The connection test of a Debian remote checks the keys against a release of the archive, **Try a suite**
  asks the one that is named (SRF-DEBTESTWRONGKEY-1; Q-DEB-76160), and the test offers a key Quader ships where it verifies what
  was read (SRF-TESTOFFERKEY-1; Q-DEB-76170). **What he should know:** the settings of an RPM remote that existed before say "No
  key is stored." until they are saved once; its checks go on with the key it has, and the alert reads that key. Rendered and
  looked at. He can reverse each.
- **An image counts as scanned only by the mark of a finished scan** (SRF-IMAGEDETECTEDMARK-1, on `main` with chain 86;
  Q-VULN-64580). **What he should know:** the images stored before carry no mark, so a repository that refuses unscanned images
  (`onMissingData: block`) refuses them until their next detection, which the next vulnerability database or a rescan of the
  repository brings. A scan that failed several times is tried again once a day (SRF-SCANSPENTWORDS-1; Q-VULN-64160), one
  without its layers takes no scanner's time (SRF-SCANMISSINGCALL-1; Q-VULN-64150), and one that ends after the scanning was
  switched off writes no findings (SRF-IMAGESCOPEREAD-1; Q-VULN-64170). Every stored image is analysed again when a library that
  reads it changes (SRF-ANALYSERREVISION-1; Q-VULN-64180), and an evaluation has an hour for each attempt (SRF-EVALTIMEOUT-1;
  Q-VULN-64190). One migration, 00423. Rendered and looked at. He can reverse each.
- **A virtual Debian repository serves a remote member in the suites its settings name, and in no other**
  (SRF-DEBLOCALSUITESCOPE-1, on `main` with chain 86; Q-DEB-76400, Q-UI-128540). **What he should know:** one that has a remote
  member and names no suite serves its local packages alone; its page and its settings say so, with the way to name the suites.
  A further suite, component, architecture or path asks first about the local packages whose name a remote member serves there
  (SRF-SHADOWSCOPEWIDEN-1; Q-REPO-205360, ADR-954). Rendered and looked at. He can reverse each.
- **Every change that waits too long for another one says what is busy** (SRF-LOCKWAITREST-1, on `main` with chain 86;
  Q-ARCH-48850), and a request its time bound ended is one failure in the log (SRF-HANDLERCUTLOG-1). A JSON body of the
  management API holds at most 100,000 values, a larger one is answered `413 payload_too_large`, and the operations with long
  lists have bounds of their own (SRF-APIBODYVALUES-1). A purge ends when its repository is declared again while it runs
  (SRF-PURGEUNRETIRE-1), and the target of a link in an archive is checked in every form (SRF-LINKTARGETFORM-1). No screen. He
  can reverse each.
- **The access page says of a CI mapping what a publish of its jobs meets** (SRF-CIOWNERVERDICT-1, on `main` with chain 86): a
  mapping whose grant binds the project is judged by the name's owners also where the repository does not check ownership, and
  the page names the CI project whose jobs publish the name. Rendered and looked at. He can reverse it.
- **What was set before a sign-in stands after it** (SRF-DRAFTMARKED-1, on `main` with chain 86; Q-UI-128480), for the switch of
  the project trust anchors, the visibility levels and the mode of the limits; nothing is sent by itself. With it: a group's
  field for a new member leaves the local administrator out (SRF-GROUPUI-1; Q-UI-128490); the notes of the built-in limits read
  in the reader's language (SRF-LIMITNOTESLANG-1; Q-UI-128500); the help of the column **Rejected** says what it counts
  (SRF-REJECTEDHELP-1); and the German texts have one word for the storage quota, for the repositories and for a chart's
  provenance file. Rendered and looked at. He can reverse each.
- **The connection test of a Conda channel without a shard index counts the records of its list and those Quader leaves out**
  (SRF-CONDASKIPPEDSHOWN-1, on `main` with chain 86; Q-CONDA-109750). A record that is uploaded or copied is held to the depth
  its shard is read at, and its `depends` to the match spec (SRF-CONDADEPTH-1 and SRF-CONDADEPENDSCHECK-1; Q-CONDA-109740).
  **What he should know:** a subdir of more than 500,000 package names answers `503` with a sentence to a caller who may read
  only some of them (SRF-CONDANAMESBOUND-1; Q-CONDA-109730). A first publish is compared with five platforms more
  (SRF-CONDASUBDIRS-1; Q-CONDA-109760). Rendered and looked at. He can reverse each.
- **A virtual Alpine repository answers with a member's failure for a package no other member lists** (SRF-APKMEMBERFAIL-1, on
  `main` with chain 86; Q-APK-93770), so a client tries again. A package is refused when other bytes than zeros follow the end
  of its signature or control part (SRF-APKDRAIN-1), and when its signature names a key by more than 255 bytes
  (SRF-APKV3CHARGE-1; Q-APK-93760). No screen. He can reverse each.
- **The page of a Go module version names the checksum database that verified it** (SRF-GOSUMPAGE-1, on `main` with chain 86;
  Q-GO-36620), and a Go remote takes a database whose key is a long post-quantum one (SRF-GOSUMLONGKEY-1; Q-GO-36600). Each
  Bastion renders its catalogue once anew. One migration, 00424. Rendered and looked at. He can reverse each.
- **Terraform sets whether Quader looks for a newer version of itself** (SRF-TFRELEASECHECK-1, on `main` with chain 86;
  Q-TFP-30630), with the resource `quader_release_check`; destroying it leaves the switch as it is. The setup of a Terraform
  repository shows `terraform login` only where the host offers it (SRF-TFLOGINFOLD-1; Q-TF-35560). Rendered and looked at. He
  can reverse each.
- **An artifact is stored whatever numbers, names or index lines come with it** (SRF-TEXT-3, on `main` with chain 86;
  Q-ARCH-205390, Q-SIG-68640): what the database does not take is stored as null or left out with a line in the log. A version
  whose file paths hold many special characters can be deleted (SRF-JOURNALBYTES-1), and an APT remote lists its packages also
  when one entry has an overlong name (SRF-KEYTEXT-1). No screen. He can reverse each.
- **A remote in front of another Quader's virtual repository serves its Ansible roles** (SRF-ANSROLEUPSTREAM-1, on `main` with
  chain 86; Q-ANS-41580). One migration, 00425. He can reverse it.
- **An index build that finds no temporary room waits for it and says so** (SRF-BUILDSPOOLSHARE-1, on `main` with chain 86;
  Q-REPO-190590): up to 7 min 45 s in each attempt, one build of a replica at a time, and the list **Indexes** says whether
  waiting helps. An RPM build that fails beside a folder to retire is tried again within seconds (SRF-RPMBUILDRETRY-1), and a
  filtered RubyGems index is held only as far as the cache keeps it (SRF-RUBYGEMSKEPT-1). He can reverse each.
- **An RPM repository's settings name the distribution whose advisories its packages are checked against** (SRF-RPMDISTRONAME-1,
  on `main` with chain 87; Q-RPM-85340): Rocky Linux, AlmaLinux or openSUSE, under the advanced settings of a local repository
  and of a remote of a mirror. A remote of a distribution's own download server shows the one its address names. Taking the
  distribution away, or naming another, counts as weakening the vulnerability policy. Rendered and looked at. He can reverse it.
- **An RPM remote's delivery rules and its vulnerability check go by the package's own name and version**
  (SRF-RPMUNLISTEDRULE-1, on `main` with chain 87; Q-RPM-85330), with the epoch. **What he should know:** a package the
  upstream's list does not name, and every package of a remote whose checksum policy compares nothing, is decided by its header
  before its first byte goes out, so such a download starts once the header is read. The same holds for a Debian remote with
  delivery rules. Two rests are written down, H-5281 and H-5282. He can reverse it.
- **A configuration file that sets one of seven keys nothing followed is refused, with the key named** (SRF-CONFIGKEYREADER-1,
  on `main` with chain 87; Q-HA-77060): `max_connections`, `tls_handshake_timeout` and `idle_conn_timeout` of
  `storage.object_store.http`, `server.content_url_ttl`, and a Bastion's `log.override_max_duration`, `log.ring_buffer_records`
  and `log.ring_buffer_bytes`. **What he should know:** the lines are removed before the upgrade; his values hold none of them.
  He can reverse it.
- **Logs and the audit trail hide a token wherever it stands** (SRF-SCRUBTOKEN-1 and SRF-AUDITCOLUMNS-1, on `main` with chain
  87; Q-OPS-34420), in a user agent, a path, a reason or a name too, and a name that only looks like a token stays readable. A
  long event is written to the log as several whole lines, none longer than the new `audit.log_line_max_bytes`, 64 KiB by
  default (SRF-LOGEVENTLINE-1; Q-OPS-34470). No screen. He can reverse each.
- **An account at a CI provider is connected only by the buttons of Quader that offer it** (SRF-READMEAUTH-1, on `main` with
  chain 87; Q-AUTH-58710). A start at any other address returns to **Connected accounts**, where **Connect** works. Rendered and
  looked at. He can reverse it.
- **An RSA key entered to verify signatures or sign-ins has 2048 to 8192 bits in every form** (SRF-RSAMAX-1, on `main` with
  chain 87; Q-SIG-68460): a trust anchor, a remote's upstream keys and the local administrator's security key. A repository's
  own signing key keeps the bounds of its import. Rendered and looked at. He can reverse it.
- **A change of a remote's upstream keys has its signatures checked again** (SRF-UPSTREAMKEYSRECHECK-1, on `main` with chain 87;
  Q-SIG-80720), in the background, and so does a registry's key that an npm or a Terraform remote stores for the first time
  (SRF-STOREDKEYSRECHECK-1; Q-SIG-80730) and a signature that a further remote attaches (SRF-ATTACHKEYSRECHECK-1; Q-SIG-81550).
  A verified signature stays verified. No screen of its own; a package's page shows the new result. He can reverse each.
- **The replay after a restore names each trust anchor and says what it does in one short line** (SRF-ANCHORLINE-1, on `main`
  with chain 87; Q-SIG-80740, Q-HA-77310). `suspended` is the word of the run that switched an object off, and a later run says
  `already in effect`. A shipped anchor that was switched off stays off. A visibility the replay lowers drops the cached entries
  of its repositories alone (SRF-REPLAYVISFLUSH-1). He can reverse each.
- **An image is called not scanned yet only when the repository or its upstream has it** (SRF-VIRTUALDIGESTHELD-1, on `main`
  with chain 87; Q-OCI-70660). **What he should know:** where a remote serves no image before its scan, a digest it does not
  hold is fetched and stored first, and then judged. An artifact that was pushed with an empty configuration is not scanned as
  an image (SRF-OLDARTIFACTCONFIG-1). No screen. He can reverse each.
- **On an endpoint with exposure rules the raw files hold what the package pages hold, and no more** (SRF-FILESDOCS-1, on `main`
  with chain 87; Q-EP-78360): an RPM goes by its version with the epoch, a remote's Composer archive by the version it names,
  and a file that names a package and no version is not there where the rules cut versions. No screen. He can reverse it.
- **A restore from the trash can claims a name as a publish does** (SRF-RESTORECLAIM-1, on `main` with chain 87; Q-STOR-192670)
  where the repository claims names by itself. A copy that runs as a job asks a remote once about a name it refuses
  (SRF-COPYSHADOWPATH-1), and a copy of a folder asks once per transaction what its files share (SRF-COPYBATCH-1;
  Q-STOR-192680). No screen. He can reverse each.
- **Hugging Face, Terraform and Go remotes list a version as long as one of its files is stored** (SRF-REMOTELEFTOVERKIT-1, on
  `main` with chain 87; Q-ARCH-205420); the next download brings it back. The tab **Upstream** and the download dialog count a
  version as stored in whatever spelling the repository holds it (SRF-CATALOGUECANON-1; Q-CUR-92810). **What he should know:** a
  change of a repository's description no longer makes clients read its package lists again (SRF-RENDITIONKEY-1; Q-REPO-205630),
  and once after the upgrade each client reads those of Ansible, Conda, CRAN, Helm, npm and NuGet anew. He can reverse each.
- **A Bastion's card counts the contacts from the networks its registration lists, and shows any other as an unlisted contact**
  (SRF-BASTIONOUTSIDECARD-1, on `main` with chain 87; Q-BAS-152060), with its address, its version and its time. A Bastion
  answers a format's fixed paths as the main installation does (SRF-BASROUTES-1; Q-BAS-151980), a report it sends again is
  counted once (SRF-BASEVENTID-1), and its log names the token that was refused (SRF-ROTATEHINT-1). **What he should know:** the
  interface between the main installation and its Bastions is version 42, so both are upgraded together. Rendered and looked at.
  He can reverse each.
- **A Debian package that is deleted or restored is in the indexes of exactly its suites** (SRF-DEBREMOVELOCK-1 and
  SRF-DEBTRASHCOORD-1, on `main` with chain 87; Q-DEB-76730, Q-DEB-76740). **What he should know:** a suite whose files all lie
  in the trash can counts to the 64 of a repository until its last file is removed for good. An offline Debian remote answers
  from what it stores (SRF-DEBOFFLINEPARSE-1; Q-DEB-76760). No screen. He can reverse each.
- **A Terraform remote of another Quader stores a module's location without its download grant** (SRF-TFSTOREDGRANT-1, on `main`
  with chain 87; Q-TF-36010), and a module whose location carries a credential can be downloaded ahead and mirrored. No screen.
  He can reverse it.
- **A Conda index that cannot be read says why** (SRF-CONDASTREAMSTATUS-1, on `main` with chain 87; Q-CONDA-111840), and a
  storage that fails is not called the upstream's fault. What Quader holds while it reads or writes a shard index counts against
  the server's memory bound, so a server without room answers `503` with `Retry-After` (SRF-CONDAREADCHARGE-1; Q-CONDA-111830).
  No screen. He can reverse each.
- **Quader needs PostgreSQL 18** (SRF-PGFLOOR-1, on `main` with chain 88; Q-HA-2), by his word of 2027-01-01. On an older server
  a replica, the migration, a backup and a restore stop before anything is written and name the version found. No test runs on
  an older one. He can reverse it.
- **A worker's memory limit holds the model checks of a rollout of the malware scanners too** (SRF-ROLLOUTSCANNER-1, on `main`
  with chain 88; Q-HA-8270): 2Gi in the profile medium and 2304Mi in large; the default of 1536Mi stays. **What he should
  know:** the chart refuses a lower limit of an installation's own and names the smallest that fits. An endpoint's empty list of
  token types is refused there as well (SRF-TOKENTYPESEMPTY-1). He can reverse each.
- **Every reader is told where a file came from only where it was a well-known public registry asked without an account**
  (SRF-ADDRSTORED-1, on `main` with chain 88; Q-CUR-93310). The answer is stored with the file and stays through a copy, a move
  and a change of the upstream. **What he should know:** a remote of Docker Hub or of the Hugging Face Hub that has an account
  names a file's address to its managers and to the readers of its configuration alone, and a file stored before this chain does
  so until it is fetched again. One migration, 00427. No screen. He can reverse it.
- **After another upstream address a remote reads every document from the new one** (SRF-ADDRREVALIDATE-1, on `main` with chain
  88; Q-REPO-206370). Until the new address has answered, a stored document is served as an expired one. After a change of the
  credential, or a cleared cache, what the upstream had called missing is asked for again (SRF-ABSENTASKTIME-1,
  SRF-GONEVOIDED-1; Q-REPO-206350, Q-REPO-206360). **What he should know:** once after the upgrade every stored document counts
  as expired and is asked for whole. One migration, 00428. No screen. He can reverse each.
- **A Sigstore signature is verified by the key that made it, whichever key its hint names** (SRF-SIGHINTSAME-1, on `main` with
  chain 88; Q-SIG-95520). **What he should know:** a signature whose hint names the wrong key reads as verified when another
  known key made it, and its details show that key. The event of a changed trust anchor says whether the change narrows trust,
  and a Bastion follows it (SRF-ANCHORFEED-1; Q-SIG-95510). No screen but the event's details. He can reverse each.
- **What is attached to an image is told by its content** (SRF-ATTACHEDIMAGE-1, on `main` with chain 88; Q-SIG-96210): where a
  manifest has an image's configuration, the first bytes of its layers decide whether it is a signature, an attestation or an
  SBOM. A remote asks for the signatures of every image it stores, also of one that names a subject (SRF-SUBJECTIMAGESIG-1).
  **What he should know:** the first request for a signature of cosign's older layout through a remote fetches its layers too,
  and the attestations stored before wait until they were read once after the upgrade. One migration, 00429. No screen. He can
  reverse each.
- **The advisories of Rocky Linux and AlmaLinux reach more packages, and fewer wrongly** (SRF-ROCKYEPOCH-1, SRF-ALMAMODULES-1,
  SRF-BUGFIXRECORDS-1, on `main` with chain 88; Q-RPM-100050, Q-RPM-100060, Q-RPM-100120). **What he should know:** a remote of
  AlmaLinux 8 or 9 shows new findings on the packages of its modules, and one of them can belong to another stream of the module
  (H-5284). A finding of a bug-fix record that names no CVE ends, and a block or a dismissal set on it ends with it. The first
  sync after the upgrade reads AlmaLinux's advisories in full and matches every stored version once. AlmaLinux 8's packages
  built before 2024 carry the signature of an expired key, which the pages say now (SRF-ALMAOLDKEY-1). No screen. He can reverse
  each.
- **An archive may unpack to 100 times its size and 64 MiB, in every format** (SRF-RATIOSLACK-1, on `main` with chain 88;
  Q-ARCH-219290), whatever Quader reads of it or passes over. A small package whose files repeat themselves is no longer
  refused. What a decoder needs of memory is counted before it is taken, so a server without room answers `503` with
  `Retry-After` (SRF-DECODERCHARGE-1; Q-ARCH-219300). The refusal's sentence was rendered and looked at. He can reverse each.
- **The list of stored backups says which are signed, and names the ones Quader refuses** (SRF-BAKUI-1, on `main` with chain 88;
  Q-UI-142330). "Signed" stands only where a trusted key signed the backup; a key's ID stands behind a button. Rendered and
  looked at. He can reverse it.
- **A very long name takes three lines of a page's title and one line of the breadcrumb** (SRF-LONGTITLE-1, on `main` with chain
  88; Q-UI-142340), with the whole name one click away. **An invisible character that turns the reading order of a text stands
  as a sign**, such as [RLO], in every page (SRF-SHOWNTEXTMARKS-1; Q-UI-141890), and a copy action copies the text unchanged.
  Rendered and looked at. He can reverse each.
- **A download says whose wait it is** (SRF-BUSYTEXT-1, SRF-CIRCUITREASON-1, SRF-PREEMPTEDWORDS-1, on `main` with chain 88;
  Q-CUR-94100, Q-REPO-219730). After a `429` Quader answers the new code `upstream_pause` until the time the upstream named, and
  no longer calls the upstream offline. The tab **Downloads** and the top bar say that a download waits for its turn and until
  when, and the wait costs it no attempt (SRF-PACEWAITSHOWN-1; Q-CUR-94110). A change of a setting that waits for another names
  what is being changed (SRF-SETTINGSWAITS-1; Q-ARCH-219790). Rendered and looked at. He can reverse each.
- **An endpoint's page shows an administrator which client certificates it admits** (SRF-ENDPOINTNAMES-1, on `main` with chain
  88; Q-EP-79180). The page of a namespace lists the claims made by hand and gives the number of the others
  (SRF-NAMESPACELIST-1), and a claimed package of a remote names only the virtual repositories whose pin rule leaves its name to
  the remote (SRF-PINREADERS-1). Rendered and looked at. He can reverse each.
- **A setup snippet that is a part of a file is copied, and a whole file can be downloaded too** (SRF-SNIPPETPART-1, on `main`
  with chain 88; Q-UI-143050). A command never starts a role's name with a dash (SRF-TEXTCODE-1; Q-API-109330). Rendered and
  looked at. He can reverse each.
- **One version of a package from a NuGet v2 upstream is asked for by itself** (SRF-V2FEEDPAGES-1, on `main` with chain 88;
  Q-NUGET-66240), not through every page of its feed. A package whose headers disagree about a file is refused at the push
  (SRF-NUPKGSIZE-1; Q-NUGET-66200), and the page of a version says whether its symbols are served and why not
  (SRF-NUGETSYMBOLWHY-1; Q-NUGET-66230). A mirror reads a feed's catalog and search entry by entry (SRF-NUGETMIRROR-1;
  Q-NUGET-66300). Rendered and looked at. He can reverse each.
- **A signature that was not checked says why** (SRF-SCHEMEWORDS-1, on `main` with chain 88; Q-SIG-77920): too large, of an
  unread version, or unreadable. A signer's certificate name has words for its domain and its e-mail address (SRF-SIGNERNAME-1;
  Q-SIG-77930). The links to a file Quader generated end with it (SRF-LINKDELETEDORDER-1; Q-STOR-115255). Rendered and looked
  at. He can reverse each.
- **The page of a version says when Quader could not read its file** (SRF-NOFACTS-1, SRF-UNREADPAGE-1, on `main` with chain 88),
  and the page of an Ansible role when its argument specification could not be read (SRF-ROLESPECSREFUSEDSHOWN-1; Q-ANS-55520;
  one migration, 00430). Every tab of the search marks a name that only resembles the text (SRF-SIMILARTABS-1), and Ansible's
  documentation is found by the words of a name (SRF-ANSDOCSEARCHWORDS-1; Q-ANS-55510). Each Bastion renders its catalogue once
  anew; it lists all files of a Debian package (SRF-BASTIONCONTENTSQUERY-1; Q-BAS-151330) and follows what a job reads later
  (SRF-DESCRIBEDREV-1). Rendered and looked at. He can reverse each.
- **A RubyGems remote stores a gem whose version is written with a hyphen** (SRF-GEMHYPHEN-1, on `main` with chain 88;
  Q-GEMS-52540), **a large scikit-learn forest saved with joblib is checked** (SRF-JOBLIBFOREST-1; Q-MAL-101810), and a cached
  file whose copy is missing from the object store is fetched again (SRF-OWNFETCHUNREAD-1). The signing keys of Alpine and Hex
  repositories are made with at most half of a replica's processors (SRF-KEYGENBOUND-1; Q-REPO-206130). No screen. He can
  reverse each.
- **What one Quader serves, a remote of another reads back** (SRF-LINEBOUNDS-1, SRF-CONANBOTHSIDES-1, SRF-COMPOSERBOTHSIDES-1,
  SRF-HFTREEPAGES-1, on `main` with chain 89; Q-ARCH-220150): the answers of both sides have one bound in Cargo, Hex, OCI,
  RubyGems, CRAN, Ansible, Conan, Composer and Hugging Face. **What he should know:** a Cargo publish whose index line passes 2
  MiB and a Composer upload whose entry passes 1 MiB are refused with the size and the bound. The tab **Upstream** asks for an
  upstream's discovery document once in its period. No screen but one sentence, rendered and looked at. He can reverse each.
- **A Debian remote that stops accepting releases past their Valid-Until withdraws the stored ones past their date**
  (SRF-DEBEXPIREDOFF-1, on `main` with chain 89; Q-DEB-91000); a release within its date is served throughout. **What he should
  know:** a client of such an archive gets an error from the moment the setting is off until a release within its date arrives.
  An upgrade that drops a key from a well-known repository has its releases verified again (SRF-PRESETKEYHOOK-1). Rendered and
  looked at. He can reverse each.
- **An Ansible remote takes a role's archive from its upstream's own address** (SRF-ANSROLEORIGIN-1, on `main` with chain 89;
  Q-ANS-56140), so another Quader as the upstream needs no entry under **Further hosts**. No screen. He can reverse it.
- **An Alpine remote names the directories of its tree in a setting of its own** (SRF-APKDIRSETTING-1, SRF-APKUNKNOWNTREE-1, on
  `main` with chain 89; Q-APK-108070, Q-APK-108080), under the advanced settings and in either mode; what a mirror keeps whole
  stays a list of its own. The connection test shows each directory as found, missing or refused and offers the ones it finds. A
  first upload is compared with the lists of its own architecture too (SRF-APKNAMEDDIRS-1), and a virtual repository says when a
  delivery rule holds a package back. Rendered and looked at. He can reverse each.
- **What an upgrade changes in the trust anchors a release ships stands in the audit log** (SRF-TRUSTRELEASEEVENT-1,
  SRF-ANCHORSHIPPED-1, SRF-RELEASENARROWFEED-1, on `main` with chain 89; Q-SIG-109500), and the Bastions hear of it at once.
  After a restore of a backup from before such an upgrade a public root stays out of use until a refresh or a release reaches
  that state; the refresh is asked for every hour, and **Settings › Signatures** says what ends the hold
  (SRF-TRUSTREFRESHRETRY-1; Q-SIG-109510). Rendered and looked at. He can reverse each.
- **A project that lists or receives a repository has its signatures judged with the project's own trust anchors at once**
  (SRF-MEMBERTRUST-1, on `main` with chain 89; Q-SIG-124350). Until the run is through, a page can show the signature without
  the project's trust. No screen. He can reverse it.
- **A text too long for the database is refused with a sentence that names it** (SRF-KEYTEXT-2, on `main` with chain 89;
  Q-STOR-207270): the `externalId` of a SCIM user or group, an issuer's URL, and the repository and the job of a CI token. A
  signature with a long publisher statement is recorded (SRF-PUBLISHERKEY-1; Q-SIG-110100; one migration, 00431), and a new
  Alpine or Hex repository waits for its key without holding up others (SRF-KEYPLACE-1; Q-REPO-234540). No screen. He can
  reverse each.
- **A copy, an upload or a restore that puts a package in front of a remote repository's says so and how to undo it**
  (SRF-COPYSHADOWSAY-1, SRF-COPYFETCHDETAILS-1, on `main` with chain 89; Q-REPO-219780, Q-UI-142690), to who may manage the
  repository. A copy whose fetch failed leads to the download with its stages, and a refused path names the rule it breaks
  (SRF-PATHWORDS-1; Q-ARCH-219560). The names a first publish claimed are listed in the settings under **Names** and can be
  removed there (SRF-AUTOCLAIMREMOVE-1; Q-UI-143400). Rendered and looked at. He can reverse each.
- **The folders of a Conan repository are named by a time and by the settings of a package** (SRF-CONANHASHNAMES-1,
  SRF-CONANCOPYTITLE-1, on `main` with chain 89; Q-UI-143390, Q-UI-142700), by his rule that a hash is a detail; the hash opens
  from a button beside the name. Rendered and looked at. He can reverse it.
- **The connection test of an RPM remote has a stage more, Package list** (SRF-RPMSTAGE-1, on `main` with chain 89;
  Q-RPM-99680): it reads the list after the signature and names the server a list sends its clients to, which a remote refuses.
  In every connection test a binary answer is named as binary (SRF-STAGEBINARY-1; Q-UI-142850), a signing key is named by its
  file or its user ID with its key ID as a detail, and the server's own sentence has a label; Alpine's test says how many
  entries of an index were left out and why the first (SRF-APKSTAGE-1, SRF-APKSKIPPEDSHOWN-1; Q-APK-122410). Rendered and looked
  at. He can reverse each.
- **The refusal of a host or a header of a remote goes with its row** (SRF-ROWERRORSTAYS-1, on `main` with chain 89;
  Q-UI-142890), and **enabling a repository shows that one of its claims overlaps another repository's**
  (SRF-ENABLEOVERLAPSHOWN-1, on `main` with chain 89; Q-UI-142900). Rendered and looked at. He can reverse each.
- **A reserved name and a name with owners decide for every spelling the repository takes as the same name** (SRF-NAMEFOLD-1, on
  `main` with chain 89; Q-AUTHZ-66410, Q-NPM-59780): whatever its case in a CRAN, Go, Helm, Pub or RubyGems repository, and in
  npm also whatever its hyphens, underscores and dots; an npm reservation with `*` covers names as they are written. One
  migration, 00432. The index of a virtual Debian, RPM or Conda repository is built by the claims and settings stored when its
  build runs (SRF-ROUTINGCURRENT-1). No screen. He can reverse each.
- **The status badges have the usual shape of a badge, in the darker colours he chose** (SRF-BADGELOOK-1, on `main` with chain
  89; Q-VULN-14900): left a grey field with Quader's mark and the check's name, right the words in white on the state's colour.
  The first run after the release draws every kept badge again (Q-API-14910). Rendered and compared with the sheet he approved.
- **An image in which the vulnerability scan found no package has no grade** (SRF-NOPACKAGES-1, on `main` with chain 89;
  Q-VULN-78630): lists, the version's page, the badge and the API say "No packages found". **What he should know:** an image of
  one static program without a package database showed the grade S until then; no download is refused for it. Where a scan
  failed, the reason stands in words (SRF-SCANREASON-1). Rendered and looked at. He can reverse each.
- **Of an image with a tag that waits for a decision, a reader who does not decide sees what a delivered tag holds and nothing
  else** (SRF-IMAGEWITHHELD-1, SRF-SCANFAILSHOWN-1, on `main` with chain 89; Q-CUR-108150, Q-VULN-79610), in the files, the
  malware finds, the signatures and the vulnerabilities. A manifest no tag names is withheld too while the request stands. He
  can reverse each.
- **The old releases of Debian and Ubuntu are one click away for a Debian remote** (SRF-DEBARCHIVECHOICE-1, on `main` with chain
  89; Q-DEB-76160, Q-DEB-105280), after the live ones and with the words that they get no more security updates. Debian's
  accepts signatures of expired keys and releases past their Valid-Until, with the keys of its old releases and no others. Among
  the upstream registries each is switched on in its own row; **Switch all on** leaves them off. Rendered and looked at. He can
  reverse it.
- **A first upload under a name an upstream serves needs `manage` in two cases more** (on `main` with chain 89): a package a
  Debian remote still holds after its upstream dropped it (SRF-DEBHELDNAMECHECK-1; Q-DEB-105270), and one Quader leaves out of
  an RPM remote's list (SRF-RPMSHADOWLEFTOUT-1; Q-RPM-9710; one migration, 00433). A virtual Debian repository that stops at a
  member says which one, to who reads its settings (SRF-DEBFAILNAME-1), and a judgement of the dates that failed is asked for
  again (SRF-DATESRETRY-1; Q-DEB-105950). Rendered and looked at. He can reverse each.
- **The measurement of a healthy Bastion he allowed is done** ([developer/bastion.md](../developer/bastion.md)): what the main
  installation counts stays far below what a registration allows, and the thresholds of the watch are derived from it. **What he
  should know:** a signed-in `dotnet restore` of 1,000 packages through a Bastion passes, and a second one from the same address
  14 seconds later was refused, and the address was blocked for 15 minutes for everybody behind it (`H-2276`). What followed from it landed with chain 90
  (SRF-SIGNEDINBURST-1, SRF-HOURLYBUILDS-1, SRF-EDGEDEFAULT-1).
- **Malware scanning: what the scanner reads** (SRF-RAR5EMBED-1, SRF-RARMARKER-1, SRF-EMBEDLIMIT-1, on `main` with chain 89;
  Q-MAL-116770, `H-5296`). A file scanned before keeps its verdict until its next scan, or until "Scan everything again".
  Rendered and looked at. He can reverse each.
- **The sentence about a Bastion's replicas of different versions names the newest version first** (SRF-CONTACTORDER-1, on
  `main` with chain 89), whichever replica was heard last. A test shows it. He can reverse it.
- **A version copied from a remote keeps its public findings and blocks when a file of the repository's own joins it**
  (SRF-OWNFILEBLOCK-1, on `main` with chain 90; Q-VULN-78610). **What he should know:** a build of his own leaves the public
  advisories by a version of its own, or by deleting the copy and publishing the version again. One migration, 00434. Rendered
  and looked at. He can reverse it.
- **A download that passed by a signature's timestamp is judged again when the timestamping authority is switched off, removed
  or changed** (SRF-TSAOFF-1, on `main` with chain 90; Q-SIG-139340, Q-SIG-139341), and the question before the change says how
  many downloads it stops at most (Q-SIG-139350). Every signature of a file signed several times is shown with the trust of each
  project that reaches it (SRF-MEMBERTRUST-2). **What he should know:** migration 00435 has the trust of every signature
  computed again; until that is done the badges show no trust, and a download through a repository that serves only verified
  artifacts waits. Rendered and looked at. He can reverse each.
- **The grades of an image with thousands of tags are read in proportion to its tags** (SRF-GRADESCANSLOW-1, on `main` with
  chain 90; Q-VULN-94670), 1,000 versions at a time. No screen. He can reverse it.
- **The findings of a stored version** (SRF-LEADREMOVED-2, on `main` with chain 90; Q-VULN-93710): they end with the version. No
  screen; one row of the manual's table of states. He can reverse it.
- **A version in the trash can is restored and removed for good by the owners of its package or who manages the repository**
  (SRF-RESTOREOWNER-1, on `main` with chain 90; Q-STOR-207320); a restore of a folder leaves the others there and says so for
  each. Rendered and looked at. He can reverse it.
- **A page names a virtual repository only where a client gets this copy of the package through it** (SRF-SERVEDTHROUGH-1, on
  `main` with chain 90; Q-REPO-234560, `H-5300`), and a Composer remote's archive is decided by its version on every address it
  has (SRF-COMPOSERHASHVER-1; Q-EP-78360, ADR-956). **What he should know:** a pin rule that hands a name claimed for the whole
  format to a nested virtual repository gives it to the local repositories below that one, until a rule names the remote itself.
  No screen. He can reverse each.
- **The main installation warns about a Bastion that takes clearly more than its limits allow** (the fourth part of the watching
  of the Bastions, on `main` with chain 90; Q-BAS-167130, `H-5297`): above twice a figure and a reserve it opens a sign on the
  Bastion's card, which names what was counted, the figure and what helps, and the alerts `QuaderBastionSuspicious` and
  `QuaderBastionAttackPassing` fire by it. Nothing is slowed or refused, and a sign closes 24 hours after the last time. **What
  he should know:** clients can cause the sign about the bytes sent by breaking downloads off; the manual says what to look at.
  Rendered and looked at. He can reverse it.
- **A Helm remote that requires checksums serves and copies a chart's provenance file** (SRF-HELMPROVREQUIRE-1, on `main` with
  chain 90; Q-HELM-46060, ADR-957) where the file names its archive's SHA-256. A `HEAD` of a file that is not stored is answered
  where the upstream takes none (SRF-HEADREFUSEDFILE-1; Q-REPO-233810), and a JAR of up to 200,000 entries has its Java version
  and its plugin prefix read (SRF-MAVENENTRIES-1; Q-MVN-27750). No screen. He can reverse each.
- **A pub client learns of every change to a package's advisories within the hour** (SRF-PUBADVISORYRANGE-1, on `main` with
  chain 90; Q-PUB-43620, ADR-958): the time the answer states is the start of the current hour. `H-5241` and `H-5280` are closed
  by it. **What he should know:** the listing of an affected package gets a new ETag with each hour. One migration, 00436, which
  drops a table. No screen. He can reverse it.
- **An account younger than the backup that was disabled or marked external is there after a restore, disabled**
  (SRF-LATEACCOUNT-1, on `main` with chain 90; Q-AUTH-72710; `H-5180` is narrower by it). The restore's output names each. No
  screen. He can reverse it.
- **The words and names in the signature settings are for internal accounts** (SRF-BLOCKREASON-1, SRF-ANCHORNOTE-1, on `main`
  with chain 90; Q-SIG-138360, Q-SIG-139600); everybody else reads that a signer is blocked and since when. The page of a file
  that a claim keeps from every client says so to who manages the remote (SRF-FILEWHY-1). Rendered and looked at. He can reverse
  each.
- **The version list of a PowerShell module with hundreds of commands is served through a remote** (SRF-V2FEEDBIG-1, on `main`
  with chain 90; Q-NUGET-81120): the pages of a NuGet v2 feed are read one at a time, and the bound of 32 MiB counts what Quader
  keeps of them. A first publish under a name whose first page is very long says that the upstream has it (SRF-V2SHADOWPAGE-1).
  **What he should know:** tags longer than 8 KiB lose the words written for each command of a module in the list; the answer of
  one version carries them whole. A version published after the stored feed was read is found at once when a client asks for it
  by its number (SRF-V2FRESHPIN-1; Q-NUGET-66240). No screen. He can reverse each.
- **The NuGet v2 flags** (SRF-V2LATESTFLAGS-1, on `main` with chain 90). No screen. He can reverse it.
- **The page of an RPM package says when rpm changes a scriptlet before it runs it** (SRF-RPMSCRIPTFLAGS-1, on `main` with chain
  90; Q-RPM-114560; one migration, 00437), and a Bastion names the file whose scripts it shows and says when a package's scripts
  are not in its catalogue (SRF-BASTIONSCRIPTLABEL-1, SRF-SCRIPTSREADTESTS-1; Q-BAS-166510). Rendered and looked at. He can
  reverse each.
- **The builder of a Bastion's public catalogue holds at most 32 MiB for each of its workers and counts what it loses**
  (SRF-CATALOGUETOTAL-1, on `main` with chain 90; Q-BAS-166520, Q-BAS-166521, `H-5301`); the alert
  `QuaderBastionCatalogueFailing` names a Bastion whose catalogue keeps failing. A changed delivery rule reaches the Bastion's
  pages with the builder's next run (SRF-BASTIONRULELATE-1; Q-BAS-167100). **What he should know:** the chart counts the builder
  in a worker's memory: the default limit is 1792Mi where it was 1536Mi, and a limit that is too low is refused with the
  smallest that fits, 1685Mi with the default slots. The Compose server has 1.625 GiB. Every Bastion's catalogue is built once
  anew. Rendered and looked at. He can reverse each.
- **The Bastion catalogue** (SRF-PUBLICSETFIRST-1, on `main` with chain 90; Q-BAS-167280). No screen. He can reverse it.
- **A virtual RPM repository follows the delivery rules of its remote members at once, and says which members are too large
  together** (SRF-RPMVIRTRULES-1, SRF-VIRTSHARED-1, on `main` with chain 90; Q-RPM-114730, Q-RPM-114530; one migration, 00438).
  A package that two members hold counts once, and the settings' Indexes name the largest members with what each adds. A member
  whose lists Quader cannot read is named there too (SRF-RPMNOLIST-1), and a package whose path no client could ask for is left
  out (SRF-RPMVIRTREMOTE-1; Q-RPM-114540). On an endpoint with exposure rules a stored package that its upstream lists no longer
  is decided by the version it was stored with (Q-RPM-114800). **What he should know:** a folder that is too large keeps its
  last index until a member or a setting changes, and each virtual repository over a remote with rules is built once more.
  Rendered and looked at. He can reverse each.
- **The compact index of a RubyGems repository agrees on a gem that is no longer served** (SRF-GEMEMPTYINFO-1, on `main` with
  chain 90; Q-GEMS-66970; `H-5156` is closed by it). No screen. He can reverse it.
- **A restore of 1,000 packages and a loop of builds pass the built-in request limits** (SRF-SIGNEDINBURST-1,
  SRF-HOURLYBUILDS-1, SRF-EDGEDEFAULT-1, SRF-MAINHOURS-1, on `main` with chain 90; Q-BAS-167140, Q-LIM-60490, Q-BAS-151200,
  Q-LIM-15190, `H-5302`, `H-5303`; two migrations, 00439 and 00440). An hour now holds what the rate admits in an hour, at the
  installation and at a Bastion, so the rate slows a loop of builds and nothing ends it. Anonymous and Restricted have 50
  requests a second, 2,500 at once and 180,000 an hour, Standard 720,000 an hour and Technical 2,000,000. The first request a
  client sends without its credential counts in a class of its own at a Bastion, and the edge in front of a Bastion takes 5,000
  requests a second from one address by default. **What he should know:** a figure an administrator changed keeps its value;
  Restricted's rate falls from 100 to 50 a second. No screen changed but for the figures. He can reverse each.
- **Whom the bytes of a Bastion's fetch count for** (SRF-FILLPAYER-1, on `main` with chain 90; Q-BAS-182330): the caller that
  started the read, once, also when it breaks the download off. No screen. He can reverse it.
- **A version copied out of a remote repository is not checked against that remote where it hides nothing of it**
  (SRF-COPYDEPLOY-1, SRF-COPYCONFIRM-1, on `main` with chain 90; Q-REPO-233980): for Cargo, Go, npm, NuGet, pub and PyPI the
  right to deploy is enough, and a change of the configuration asks no remote about such a name. **What he should know:** the
  copy keeps the marks of its upstream, and its yank, its deprecation and its listing take the right to manage the repository;
  its page offers them to nobody else. He can reverse it.
- **Deleting a member builds the index of each virtual repository it stood in at once** (SRF-DETACHHOOKS-1, on `main` with chain
  90), and the audit says that an index was fetched for the shadowing check, and for whose upload or change
  (SRF-SHADOWCHECKAUDIT-1). No screen. He can reverse each.
- **The files browser names a commit's folder and an image's manifest by what a person knows** (SRF-HASHFOLDERS-1, on `main`
  with chain 90; Q-UI-158560): a commit by its branches, its tags or its date, a manifest by its tags and its platform, a layer
  as a part of its image; the hash stands behind the button beside the name. A details card that grows stands beside its mark
  and no longer over it (SRF-CARDOVERMARK-1; Q-UI-158580). Rendered and looked at. He can reverse each.
- **A tag that a copy moves goes with its version when it is deleted** (SRF-COPYTAGLINK-1, on `main` with chain 90), in OCI and
  Ollama repositories. No screen. He can reverse it.
- **The remaining keys of the database have one longest text each** (SRF-KEYTEXT-3, on `main` with chain 90; Q-CI-22090,
  Q-API-109820, Q-SIG-125110; four migrations, 00441 to 00444): a CI project's ID has at most 1,024 bytes wherever it is named,
  a blocked signer's value 2,048 and an apk version 128. A cached Debian file whose control data has unusual names is described
  by its upstream's index. No screen. He can reverse each.
- **The preset of hex.pm has its signing key as soon as it is switched on** (SRF-HEXPMKEY-1, on `main` with chain 90;
  Q-REPO-249560), and the audit log names who did it. No screen. He can reverse it.
- **CI delegations** (SRF-DELEGATIONAUDIT-1, on `main` with chain 90; Q-CI-22310). No screen. He can reverse it.
- **Where a repository has chosen its trust anchors, a project's timestamping authority counts for the project's own anchors
  only** (SRF-PROJECTTIME-1, on `main` with chain 90; Q-SIG-154460). **What he should know:** a download that rests on an
  authority of the installation waits until the installation's own trust of the signature is computed, and the settings no
  longer offer an authority among the accepted anchors. Rendered and looked at. He can reverse it.
- **A change of trust anchors while the signatures are judged again leaves each its place in the order** (SRF-TRUSTORDER-1, on
  `main` with chain 90; Q-SIG-154470, `H-5299`; one migration, 00445): the signature that waits longest comes first, and a new
  title or note of an anchor starts nothing. No screen. He can reverse it.
- **A signature's verdict at an attachment** (SRF-TRUSTROWKEPT-1, on `main` with chain 90; Q-SIG-15300). No screen. He can
  reverse it.
- **A deleted commit of a model is named by its time in the trash can, and by the word Commit in the audit log**
  (SRF-TRASHCOMMITNAME-1, on `main` with chain 90; R-UI-283); its hash stands in the details of both with a copy action, and the
  API's list of deletions says the repository's format and the commit's time. Rendered and looked at. He can reverse it.
- **The files browser** (SRF-FILETAGNAMES-1, on `main` with chain 90). No screen of its own. He can reverse it.
- **A finished download makes room for the caller's next one at once** (SRF-PLACEBACK-1, on `main` with chain 90; Q-LIM-316): a
  caller at its limit of parallel transfers gets the place of a download that ended on the same replica without a wait, in the
  order in which the downloads began to wait. No screen. He can reverse it.
- **A chart its upstream no longer lists is copied out of a Helm remote with its signature, or the copy says that it is not
  known whether it was signed** (SRF-PROVWITHDRAWN-1, on `main` with chain 90; Q-HELM-15280). Rendered and looked at. He can
  reverse it.
- **The facts of the signing identity and of a key request stand in one column** (SRF-SIGNINGFACTS-1, on `main` with chain 90;
  R-UI-277). Rendered and looked at. He can reverse it.
- **The settings of the installation, and triage** (SRF-EDITORNAME-1, SRF-TRIAGENAMES-1, on `main` with chain 90; Q-API-15270,
  Q-VULN-15330). Rendered and looked at. He can reverse each.
- **The start after a restore** (SRF-REPLAYSTART-1, SRF-REPLAYACTOR-1, on `main` with chain 90). No screen. He can reverse each.
- **An object store that is full refuses an upload with `507`, and Quader goes on when it has room again** (with chain 90;
  R-STOR-035, R-STOR-036, R-STOR-110): a replica that starts meanwhile waits, the other reads go on, and **Settings › Storage**
  lists the refused uploads. A client's failed download from a remote keeps its step and its sentence in the overview. He can
  reverse each.
- **A Bastion that behaves unusually, and an attack that passes through it, show on its card** (the fifth and last part of the
  watching of the Bastions, on `main` with chain 90; R-BAS-9350, Q-BAS-182390, Q-BAS-182400, `H-5298`): a Bastion that asks
  about credentials this installation does not know, or calls from an address its registration does not list, is a sign of its
  own; so is somebody who searches for repositories through it or tries credentials, which says nothing against the Bastion.
  Each names what was seen and what helps, raises the alert of its kind and closes 24 hours after the last time; nothing is
  refused or slowed by it. An unlisted address is added with one click. **What he should know:** `QuaderBastionCallersPooled`
  fires only where a registration lists no address at all; an address missing from a list raises `QuaderBastionSuspicious`.
  Rendered and looked at. He can reverse each.
- **Making a repository a priority member asks before it hides versions of a remote repository** (SRF-PRIORITYSWITCH-1, landing
  with chain 91; Q-REPO-249710): the names whose other versions the remote served until then are listed, and the change is
  confirmed. No new screen. He can reverse it.
- **An upgrade that changes an RPM or RubyGems preset builds the virtual repositories that list it again**
  (SRF-RECONCILEHOOKS-1, landing with chain 91; Q-REPO-249700), and a finding written while its version is deleted ends with the
  version (SRF-FINDINGRACE-1; Q-VULN-109880). No screen. He can reverse each.
- **The creation form reads the settings of a well-known upstream when it is chosen** (SRF-FORMATSKEYS-1, landing with chain 91;
  Q-REPO-249730), and the list of formats names them only. Rendered and looked at. He can reverse it.
- **Every remote can serve files without keeping a copy** (SRF-PASSTHROUGH-1, SRF-PASSTHROUGH-2, landing with chain 91;
  Q-REPO-248680, Q-REPO-248690, Q-VSX-31060, Q-CONAN-49100, `H-5304`): the box "Keep a copy of every downloaded artifact" stands
  in the settings of CRAN, pub, Hex, RubyGems, Conda, Conan and VS Code extensions too. **What he should know:** an editor in a
  browser cannot load an extension's files from such a remote. Rendered and looked at. He can reverse it.
- **An upload to a Conda repository raises the index revision in its last step** (SRF-CONDAFIRSTPUBLISH-1, landing with chain
  91; Q-CONDA-139330), and a request that fetches from an upstream on its own ends when its client has gone (SRF-DIRECTLEAVE-1).
  No screen. He can reverse each.
- **The list of jobs, and the downloads of the top bar** (SRF-JOBTRIGGER-1, SRF-NAMESREST-1, landing with chain 91;
  Q-API-15270). Rendered and looked at. He can reverse each.
- **A Bastion reads a file from the object store only for a caller whose byte budget has room** (SRF-HANDOVERROOM-1, landing
  with chain 91); a download without room is answered `429` before a byte is read. No screen. He can reverse it.
- **A file of a deleted model or Conan package is named by what it belongs to and its time** (SRF-TRASHFILETIME-1, landing with
  chain 91; R-UI-283), in the trash can with the seconds; its hashes stand in the details with a copy action. Rendered and
  looked at. He can reverse it.
- **The audit log names who signed out** and whose session a request without the CSRF token used (with chain 91), and a
  connection test through an outbound proxy counts Quader's own lookup once. No screen. He can reverse each.
- **A package whose page cannot be brought up to date on a Bastion is shown without what failed, for at most an hour as it was,
  and then not at all** (SRF-CATALOGUEFAILED-1, SRF-CATALOGUELISTREAD-1, landing with chain 91; Q-BAS-182335, Q-BAS-182340,
  `H-5306`; one migration, 00446; the Bastion's interface is at version 43). The Bastion's card names each such package, list
  and client setup with the reason and the next attempt; downloads are not affected. **What he should know:** every catalogue is
  rendered once again after the upgrade. Rendered and looked at. He can reverse it.
- **Run now starts a scheduled task whose job waits for its next attempt** (SRF-RUNNOWWAITING-1, landing with chain 91;
  Q-OPS-12670). No screen. He can reverse it.
- **An index build waits for the object store and goes on by itself** (SRF-INDEXBUILDAGAIN-1, landing with chain 91;
  Q-STOR-15330) once the store has room or is back, within about twelve minutes; the list of jobs says since when it waits.
  Rendered and looked at. He can reverse it.
- **A new download from a remote repository reaches its client while the object store is full** (SRF-FULLSTOREMISS-1, landing
  with chain 91; Q-REPO-15340, `H-5305`), checked as always and not stored, as in an outage; a mirror, a background download and
  a copy, which need the file stored, answer with the store's refusal. No screen. He can reverse it.
- **A cancelled job ends cancelled also when its run fails meanwhile** (SRF-CANCELKEPT-1, landing with chain 91; Q-ARCH-15530).
  No screen. He can reverse it.
- **A relative time counts calendar days up to 13 and then whole weeks, months and years with their number**
  (SRF-RELATIVETIME-1, landing with chain 91; R-UI-103, Q-UI-174090): "in 13 days", "1 month ago". Rendered and looked at. He
  can reverse it.
- **Claims of names, and the shadowing check of virtual repositories** (SRF-GLOBALCLAIMDELETE-1, SRF-SHADOWNAMES-1, landing with
  chain 91; Q-AUTHZ-15370, Q-REPO-15350, `H-5307`). The dialog was rendered and looked at. He can reverse each.
- **Remote repositories that fill their cache on deploy** (SRF-POPULATERULES-1, landing with chain 91; Q-AUTHZ-15390). No
  screen. He can reverse it.
- **The application name of a Hex release is one word in every snippet** (SRF-HEXAPPNAME-1, landing with chain 91; Q-HEX-23620).
  No screen. He can reverse it.
- **The audit of a change of a repository** (SRF-SHADOWAUDIT-1, landing with chain 91; Q-AUTHZ-15550). No screen of its own. He
  can reverse it.
- **The findings of a stored version** (SRF-FINDINGRACE-2, SRF-RESOLVESTALE-1, SRF-FETCHEDMARK-1, landing with chain 91;
  Q-VULN-15540, Q-VULN-15570). No screen. He can reverse each.
- **The sign-in through an identity provider, and its event in the audit log** (SRF-TOKENREFUSAL-1, landing with chain 91;
  Q-AUTH-88200). Rendered and looked at. He can reverse it.
- **The lists of packages and versions, and the lists of pub and CRAN** (SRF-VIRTUALFILTER-1, SRF-WITHHELDNAME-1,
  SRF-LISTCACHEHEADER-1, landing with chain 91; Q-API-125340, Q-CUR-123680, Q-PUB-59100). No screen. He can reverse each.
- **CI trusts, the tags of images, and the texts of Ollama models** (SRF-ISSUANCEVIEW-1, SRF-OCITAGCHILDREN-1,
  SRF-OLLAMATEXTS-1, landing with chain 91; Q-CI-37750, Q-OCI-86080, Q-OLL-15530). Rendered and looked at. He can reverse each.
- **The documentation of Terraform providers, the malware check's settings, and the commits of Hugging Face repositories**
  (SRF-PROVIDERDOCTEXT-1, SRF-MALSWITCHREAD-1, SRF-HFCOMMITSIZE-1, landing with chain 91; Q-TF-51480, Q-MAL-132200, Q-HF-56220).
  No screen of its own. He can reverse each.
- **What the next packages change that he would notice** ([the lanes](plans/gaps-plan.md#read-against-main-on-2026-12-25)).
- **GAP-22b, which he released, is not built** (decided by the deciding agent on 2026-12-27;
  [Q-CONDA-12060](../spec/formats/conda.md#q-conda-12060--the-content-of-a-conda-package-beside-info-stays-unread)). It was to
  read a conda `.tar.bz2` to its end instead of stopping after `info/`. The whole walk decodes the whole file inside the
  request. What stays is [H-4051](../spec/formats/conda.md#h-4051--the-content-of-a-conda-package-beside-info-is-not-read), as
  an accepted limit. He can reverse it.
- **A login says of a repository only what its credential may see** (SRF-LOGINNAMES-1, landed with chain 36;
  [Q-ARCH-14990](../spec/architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents)).
  It reverses the row of the logins in Q-ARCH-1602, a decision of the development agent. Two things a user notices: by default a
  token without `read` hears `404` at a login, and the Conan login of a CI identity at a repository it may not see answers `404`
  where it answered `200`. A mistyped address of `npm login` is told on the approval page, before a token is stored
  ([Q-AUTH-8180](../spec/identity-and-authentication.md#q-auth-8180--the-approval-of-npms-web-login-checks-the-address-the-start-does-not)).
  He can reverse it. Not run: Yarn as a client, and the changed end-to-end case.
- **The worker's memory limit of his installation** was raised from 1Gi to 1536Mi by the development agent in his deployment
  repository, at 01:09 on 2026-12-26. Why: chain 32's chart refuses less than 1393Mi with his values. It is a change of his
  installation made at night; he can set any value the chart takes, or switch its check off (`worker.slotsMemoryCheck: false`).

For his information, nothing to decide:

- **SRF-MISSINGDATAPROBE-1 (landed with chain 33):** an image of a remote that is refused because its scan data are missing
  stayed refused for good until now. Now the refused pull starts the image's download, so the first pull fails once, and a later
  one passes or is refused on a verdict. The box **Start the download when a version is asked for** does not stop the download
  of an image whose pull was held. Each start counts one request to the upstream for the caller. An image above the scan's size
  bound is downloaded once and stays refused (H-814). Letting the first pull wait is possible later, on top of it.
- **GAP-50 (landed with chain 33):** the token request of a registry client that signs in counts for that caller and no longer
  for the address, and can be refused there. The upload steps of an image and the token request no longer count as publishes;
  the manifest does, and the steps of an upload have no figure of their own (H-5099). The default limits of a further endpoint
  rise to the figures of the profile Standard. A model of very many layers can still meet a limit when the same caller pulls it
  right after the push (H-4393, narrower). Three decisions of the development agent are revised for it (Q-LIM-48, Q-LIM-56,
  Q-LIM-292), none of his. **One sentence of his own block Q-LIM-59 is out of date:** "a pull spends one unit" held until
  Q-LIM-4170. The block is untouched; the sentence is corrected on his word.
- **GAP-18b (landed with chain 33):** under `require` a Go remote's own addresses, and those of a virtual repository over it,
  serve no stored version the checksum database has not verified. The files address and a copy still hand one out (H-5098;
  SRF-GOFILESGATE-1 is to be decided). Until then whoever sets `require` deletes the remote's versions that are not
  **Verified**; the next download is checked before it is stored.
- **GAP-22a (landed with chain 33):** Conan and conda packages that hold one file under two names are taken. A link that leads
  out of a package stays refused, so H-4354 is narrowed and not closed.
- **GAP-51a (landed with chain 33):** one unreadable package no longer takes an Alpine index with it. A remote passes the
  upstream's signed index on unchanged, so that index can name a package Quader answers with `404`.
- **SRF-RPMREPODATA-1 (landed with chain 33):** an upload of `comps.xml` or `updateinfo.xml` is held to its kind more strictly
  than before and is refused with `422 rpm_document_invalid` where it was taken. A remote no longer passes on a file below
  `repodata/` that the upstream's `repomd.xml` does not name.
- **SRF-GEMUNREAD-1 (landed with chain 33):** a gem that a remote stored without reading it before this version has no version,
  and no block reaches it, until its cached file is deleted and fetched again; the property `gem.unread` finds such files, on
  his installation too. Since SRF-REREAD-1 (chain 39) such a gem is read again by itself and gets its version where Quader's
  reader takes it by now; one the reader still refuses needs the deletion as before. A copy of a version that has a read and an
  unread file is refused whole, where the unread one was left out in silence.
- **SRF-MATCHCANON-1 (landed with chain 33):** the next sync of the advisories after the upgrade evaluates every ecosystem once more,
  on his installation too. Findings can appear for versions an advisory names in another spelling, and where a policy blocks on
  findings, a download that passed before can be refused. Not checked: whether today's advisories hold such a record.
- **The report on the released images (landed with chain 33):** the release workflow was changed in the night, since a package
  of this fix run had taken the report job's login away ([section 3](#3--findings-of-tests-and-ci)). v0.402.0 has no report.
- **GAP-51c (landed with chain 34):** one unreadable package of an RPM upstream's metadata is left out alone, and the log counts
  it. An upstream's modules file is still refused whole.
- **SRF-PUBCANON-1 (landed with chain 34):** a single version in an exposure rule for pub that is typed in another spelling than
  the canonical one is refused, and the answer names the right one. Every format has that rule. What is still compared as text
  for an upstream other than pub.dev stands in H-5018.
- **SRF-PUBYAML-1 (landed with chain 34):** nothing changes for the 437 real pubspecs that were compared. Rare forms are now
  listed as the archive writes them, or refused with their line. Its builder sent four requests outward, as its frame ordered:
  the Dart SDK's dependency file, one revision of the Dart tools' repository, and the packages of two comparison programs.
- **SRF-TFLOGINCLOSED-1 (landed with chain 34):** `terraform login`, `tofu login` and npm's web login work on an installation
  without anonymous access. The price: a caller without a credential can tell that a host is bound to a Terraform repository,
  not which, and whether that repository is disabled.
- **SRF-CONANLOGIN-1 (landed with chain 34):** Conan's login follows the kinds of token the endpoint takes and
  `auth.clients.basic.enabled`. `auth.clients.npm_legacy_login` no longer switches it off. No real Conan client ran for it.
- **GAP-21a (landed with chain 34):** a version in an Alpine directory whose release has no advisories reads "No release" and no
  longer as checked. A team's own directory that has the number of a release of Alpine is still matched as that release;
  `matchPublicAdvisories: never` turns it off (R-APK-023).
- **GAP-21c (landed with chain 34):** where an Alpine upstream's index names no origin for a package, its first download starts
  only when Quader has the whole file, also under `enforcement: report`. The indexes `main` and `community` of Alpine v3.25 name
  one for every package. An RPM whose file name gives no version is checked before its first byte goes out since chain 87
  (SRF-RPMUNLISTEDRULE-1).
- **SRF-GEMLOCAL-1 (landed with chain 35):** a local RubyGems repository takes a build for each Ruby of a gem that was built
  with `gem build --content-addressable`. It is built in this half alone. The other half, a file named by the platform exactly
  as the gem writes it, was left out: with it an install that works today would fail
  ([Q-GEMS-5800](../spec/formats/rubygems.md#q-gems-5800--a-push-stores-a-build-for-one-ruby-at-its-content-address)). So two
  platforms that RubyGems does not know stay one (H-5016). He can ask for the other half.
- **GAP-18a (landed with chain 35):** a renamed model or dataset of the Hugging Face hub is answered with a redirect, as the hub
  does, and stored and listed once under its current name. A block of either name holds. Under an allow-list a client that still
  asks by the former name needs both names allowed. Two things stay: an upstream that names no move within its own address still
  yields two packages (H-5102, not so at the hub), and what was stored under a former name is fetched again under the current
  one (H-5103). A real client's download by a former name ran in `e2e (huggingface)`, which passed on the push.
- **GAP-13 (landed with chain 35):** the page of an Ansible collection in a virtual repository shows the documentation of the
  member the version comes from. It can now show none where it showed another member's before. Galaxy's `PATCH` of a collection,
  which sets its deprecation, needs `deploy` alone and answers with a completed task. Two things differ from the package's
  section. The documentation of a remote's version goes at the removal of its archive, not in a sweep of the cleanup
  ([Q-ANS-5390](../spec/formats/ansible.md#q-ans-5390--a-removed-archive-takes-the-documentation-no-stored-document-stands-for)).
  A remote member without documentation is asked for its version document: the stored copy while it is fresh, one request
  otherwise, never for the last member
  ([Q-ANS-5391](../spec/formats/ansible.md#q-ans-5391--the-first-member-that-holds-the-version-ends-the-walk-for-its-documentation)).
  He can reverse both. The build of the two client images with the hashes passed in `e2e (ansible)` on the push.
- **GAP-21b (landed with chain 36):** openSUSE remotes are checked against openSUSE's 16,497 advisories; two of them are above
  the bound of a record's size and are left out. An RPM of a release without advisories reads "No release" and no longer as
  checked, for Rocky Linux and AlmaLinux too. Fedora, EPEL and CentOS Stream publish no such data; mirrors on other hosts and
  local RPM repositories stay unchecked
  ([H-4003](../spec/formats/rpm.md#h-4003--only-remotes-of-rocky-linux-almalinux-and-opensuse-are-matched-against-advisories)).
  The sync gets one archive more, of 24.6 MB. No record states a severity, so such a finding reads "Unknown". Not run: an
  end-to-end set. Not verified: whether openSUSE has packages with an epoch, and whether `download.opensuse.org`, which
  redirects to mirrors, works as an upstream.
- **GAP-98 (landed with chain 36):** the page of a Debian version says which scripts the package runs as root and shows their
  text, uploaded and stored from a remote alike. Until a stored file is read again its page says that the scripts are being
  read. One gap was found: the API's contents of a version answer `404` when a virtual repository is named; Quader's own pages
  do not ask so
  ([H-5104](../spec/formats/debian.md#h-5104--the-contents-of-a-version-are-not-found-when-a-virtual-repository-is-named)).
- **SRF-RENOVATEPAIRS-1 (landed with chain 36):** the count of a set compares no versions. When a second release follows within
  seven days, the pull request holds two versions and `make versions-check` stops it until the newer one is seven days old too.
  A new digest of one of these images moves with the other dependencies and no longer in its set. Shown with Renovate's own code
  on this machine; not verified: how Renovate on GitHub does it.
- **SRF-NPMOLD-1 (landed with chain 36):** a package that names a folder twice and one that is a plain tar can be published and
  copied, as 4 of 26,197 real versions are; 56 old versions stay refused, each with its reason
  ([Q-NPM-7690](../spec/formats/npm.md#q-npm-7690--a-folder-entry-that-comes-again-and-a-plain-tar-have-one-reading-and-are-read)).
  The four real files were read before and after the change; a publish of them end to end was not run.
- **SRF-LOGUPSTREAM-1 (landed with chain 36):** the key `log.upstream.enabled` is gone, which nothing ever read. A configuration
  that still sets it stops the start with the key named; the line is deleted. What quiets that log is the level of a component,
  for example `log.levels: {storage: warn}`
  ([Q-OPS-9800](../spec/operations-and-observability.md#q-ops-9800--the-upstream-log-has-no-switch-of-its-own-the-level-of-the-component-governs-it)).
  At `warn` a connection the egress policy refuses is still recorded, and a failed request to the object store is not.
- **SRF-BASTIONLOGIN-1 (landed with chain 36):** the manual lists which logins of a client work at a Bastion. Those that hand
  over a token do, such as `docker login` and `conan remote login`; `npm login`, `terraform login` and the login of a device do
  not, and a token in the client's configuration takes their place. The security page said that no login route reaches a
  Bastion; Conan's does, and the page is corrected. Nothing changes in how a Bastion answers. No client was run for it.
- **SRF-SHATAGS-1 (landed with chain 36):** a tag of `sha-` and 7 to 64 hex digits in lower case stands behind "Commit tags".
  With another word after the hash, or in upper case, it stays a name. Two things changed with it: the cleanup lists named a
  commit tag by its hash and now say "Commit", with the checksums in the details; and a first tag of more than 24 characters
  wraps in its cell, since a long name of a branch now leads its row.
- **SRF-WHOAMISHARED-1 (landed with chain 37):** two routes at a Bastion answered one reader with another's answer, for up to a
  minute by default: the question who is signed in at a Hugging Face repository, and the version document of Terraform's
  provider mirror. The second reader got a name that was not theirs, or links with the other's download grant. Both readers may
  read the whole repository, so nobody got to an artifact they may not read; a download could be recorded as the other reader's
  (derived from the specification, not measured). It was so on every installation with a Bastion since the routes exist, his
  too. Both answers are never shared now, and check 38 of the kit asks every format for it
  ([Q-BAS-10460](../spec/bastion.md#q-bas-10460--an-answer-that-names-its-caller-is-volatile-and-the-kit-asks-two-signed-in-callers)).
  The price: a Bastion asks the main installation for the mirror's version document at every read. Not verified: a real
  `terraform`, `tofu` or `hf` through a Bastion.
- **A builder sent one request to the public npm registry (2026-12-26):** SRF-EXPIREDARCHIVE-1's builder called `npx --no`,
  which asked for the name of a configuration file; the answer was 404, nothing was installed, and the package files are
  unchanged. Since then a brief forbids a builder
  `npx` of its own and allows the repository's own targets with `UI_NO_INSTALL=1` ([rules.md](rules.md#builders-and-briefs)).
- **Builders beside a landing's gate can starve its render pass for minutes** ([section 3](#3--findings-of-tests-and-ci)):
  beside three builders and a deciding agent chain 35's gate showed one red screen for it, which passed when it was rendered
  again.
- **The web packages of the main checkout were gone for 16 minutes on 2026-12-26** and are restored; nothing tracked was touched
  ([section 3](#3--findings-of-tests-and-ci)). SRF-RENDERSNPMCI-1, landed with chain 35, ends the cause.
- **SRF-CLAIM-1:** a local repository that neither claims a name itself, nor shares a virtual repository with the one that does,
  nor falls under a global claim may show that name's public security findings again; blocks on them hold again, and with
  `onMissingData: block` a download can be refused until the advisory data is complete. The rule he chose for audits on
  2026-12-02, that a claim counts only where it reaches, now also holds for stored packages.
- **SRL-GEMNAMES-1:** virtual RubyGems repositories, and remotes with rules, build their index once more after the upgrade.
- **SRF-PROXY-1** added three sentences to the screen of the failed downloads, in both languages and without a preview, as the
  bounds before them: the head of an answer above 256 KiB, and a document above the repository's or the installation's limit.
- **SRL-CONNECT-1:** in WebKit browsers (Safari), opening Connect in a new tab by ⌘-click now ends at "connect failed"; a plain
  click works.
- **SRF-RPMBASE-1:** what an RPM remote stored before this version is not examined again (his act stands at the end of this
  section). A vendor's repository built with `createrepo_c --baseurl` stops working through a remote; it worked only because its
  packages went past Quader.
- **SRL-OIDCEMAIL-1** matters only where the e-mail address is read from another claim than `email`: from the next sign-in such
  an address counts as not verified.
- **The layout job that was red in the CI runs of chain 9 and of chain 10** passed in chain 11's, which had no red job. The
  cause was a race in the render walks, not a screen; its fix is on `main` since chain 12 (FIX-WALK-BACKUPS).
- Finds about third-party software wait for him in chat.
- **SRF-ANSBOUNDS-1, for the release notes:** `community.general`, the most used Ansible collection, could be neither fetched
  through a remote nor published, in any of its 15 majors; now it can. Ansible roles through a remote follow with chain 13.
- **For the release notes of chain 12:** (SRF-CONDAZSTD-1) packages written by older conda build tools, a large part of
  Anaconda's main channel, can be cached, uploaded and scanned; the builder read 174 of 175 old packages and ran no install of
  one through a running Quader. That says nothing of how many stay refused: about 2,750 files of 39 names on the presets'
  channels are, for the size of their `info/` (counted on `linux-64` and `noarch`), and SRF-CONDAINFO-1 reads them since chain 14.
  (SRF-CONDARELATIONS-1) A conda channel served by Quader no longer tells a client to read another repository as well; whoever
  used a channel that builds on another names both, or uses a virtual repository. (SRF-TARLINK-1) An archive that would write a
  file through one of its own links is refused at the upload in every format, and by a remote of pub, Conda, Hex, Ansible and
  Conan; none of about 3,050 real packages is.
- **For the release notes of chain 13:** (SRF-RPMZCK-1) the package lists Fedora serves in the zchunk format are examined like
  every other; RPM metadata compressed as `.lzma` are refused, and no repository of the presets has any. (SRF-PUBVERSION-1) Old
  pub packages whose pubspec writes the version with a leading zero can be fetched through a remote. (SRL-SLOWREADS-1) Two reads
  any reader could make last for seconds end at once: the latest version of a generic repository's module, and the wait for an
  index with a number that was never given out. (SRF-TARGLOBAL-1) Roles of Ansible Galaxy can be installed through a remote;
  H-4996 is closed. (SRF-TARLOCAL-1) An archive that names a file in two ways is refused in every format that reads tar
  archives; none of 7,101 real packages is. Projects and repositories have icons of their own, set in their settings and shown
  where they are listed. (SRF-KEEP-1) A Terraform remote asks for its stored SSH, S3 and Google keys again when its address or
  the hosts they reach change, and a well-known repository's stored password is not sent to a new address. (SRF-EROFS-2) An
  image whose layers the vulnerability scan cannot read as a container runtime would is held as unreadable instead of passing
  with no finding.
- **For the release notes of chain 14:** after a restore, a Debian, RPM or Alpine index that names a deleted package is no
  longer served in the moment its rebuild finishes. (SRL-CONDACACHE-1) A conda remote of a channel without a shard index,
  Anaconda's among them, reads the channel's package list once and not again for every package. (SRF-REFETCH-1) A file Quader
  refuses is no longer downloaded from the upstream again at every attempt of a client, and it is listed as a failed download.
  (SRF-NPMDOT-1) npm packages that name a file with `./` inside, hold a file twice alike or were packed by `git archive` can be
  published, the current `@rollup` plugins, `busboy` and `ssh2` among them. (SRF-REALPKG-1) Older pub and npm
  packages whose archive ends in zeros can be published and show their README from a remote; charts whose dependency is packed
  twice, such as rook-ceph, openebs and elastic-agent, can be uploaded. (SRF-PUBLOCALVERSION-1) A Dart package published with a
  version such as 2026.01.05 is listed as 2026.1.5, as pub.dev lists it, and gets its advisories. (SRF-RPMZCKSAME-1) An RPM
  repository whose zchunk package list is another list than its plain one is no longer passed on unnoticed; Fedora's pass.
  (SRL-CLAIMOWNERS-1) For whom a name prefix is reserved, and who set it, is shown only to those who manage the repository or
  read its configuration. (SRF-CONDAINFO-1) Conda packages with a large test suite in `info/`, builds of transformers, biopython
  and pytorch 2.8 to 2.12 among them, can be cached and uploaded; conda 4.11.0 and 4.12.0 stay refused. (SRL-REPOFILTER-1) The
  lists of malware finds, signature findings, refused downloads and releases answer a repository that does not exist like one
  the caller cannot see, with an empty list.
- **Chain 12's CI run was red in one integration shard**, for two reasons that chain 12 did not bring; both are fixed with chain
  14. One was a defect of the product: a package index that names a deleted package could be served in the instant its rebuild
  after a restore finished (Debian, RPM and Alpine); it answers 503 now. The other was a defect of a test, which counted an
  audit event of its own refused requests.
- **The unit tests were red on `main` from 2026-12-24, 10:00 UTC**, for a test of conda that depended on the day it ran: it set
  its own clock to 2026-12-17, and the seven days a replaced file stays served had passed by the real one. Nothing in the
  product was wrong; fixed with chain 14. SRF-TESTCLOCK-1 looks at the tests its builder did not run.
- **For the release notes of chain 15:** (SRF-TFSYMLINK-1) Terraform modules whose repository holds symbolic links can be
  installed through a remote; of 599 of the most downloaded modules of the public registry 34 were refused before, none is now.
  An upload with a link is still refused, and the answer says how to pack the module. (SRF-RPMPRIMARYDB-1) Nothing changes; the
  pages say that an RPM remote passes the SQLite databases beside an upstream's package lists on unread, and that the yum of
  Enterprise Linux 7 and older is not supported. (SRL-BASTIONBODY-1) A Bastion counts audits, advisory queries and registry
  sign-ins against the caller's limits, and wrong tokens tried there against its address; a throttle or an outage of the main
  installation no longer makes it refuse a valid token for minutes. (SRL-GLOB-1) A file search refuses a path pattern with more
  than 32 wildcards. (SRL-CONANPARSE-1) A Conan recipe with an empty continuation line in its class uploads again and comes
  through a remote, and a Conan search costs the same however long a set of characters in its pattern is. (SRL-ANALYSIS-1) An
  image with an enormous package list can no longer exhaust the memory of the worker that receives its analysis; real images
  stay far below the bounds. (SRL-SUGGEST-1) The search field no longer suggests a package that waits for a decision on a
  request in a remote repository. (SRL-STATUSBADGE-1) A status badge asked for with a very long version no longer grows a
  replica's memory. (SRL-FINDS-1) The malware finds, the signature findings, the refused downloads and the signature gate's
  preview and releases no longer show a file that was fetched to examine an open request, except to those who decide it.
  (SRF-GEMPLATFORM-1) A RubyGems remote serves the gems rubygems.org names by a content address or by an old platform spelling,
  so current versions of `gem` and Bundler can install them through it; the pages name such a file by its platform and Ruby
  version. (SRF-GEMREFUSED-1) Current releases of csv, date, racc, strscan and webrick and many older gems can be pushed, and
  get their version in a remote. A replica no longer hangs in its start-up when a cache is filled at the moment another one
  registers.
- **For the release notes of chain 16:** (SRF-BASTIONCORE-1) A Bastion refuses a rejected token at `docker login` itself, and
  one client's stale token no longer blocks new sign-ins of others behind the same address; after an account is enabled again,
  its tokens work at a Bastion's registry sign-in after five minutes at the latest, by default. (SRL-NUGETSYM-1) A NuGet remote
  no longer serves or fetches the debug symbols of a name a global claim covers, and a grant or a token limited to packages
  reads none of its symbol files; a later symbol package no longer replaces or hides another package's file. A Debian remote's
  pool file with an unusual name follows a global claim too. (SRL-ROUTES-1) Without signing in, nobody can find out which
  repository names exist by asking the page `cargo login` prints or Terraform's discovery document; `cargo login` and `terraform
  login` work as before. (SRL-FILEJOBS-1) A large copy, move, restore or delete asked for while a similar one runs now runs as
  it was asked, and the trash can no longer names a repository the caller cannot see. (SRL-SNIPPET-1) A command or a build file
  line offered for copying holds the package, the version and the image as harmless values; over the API a value that cannot
  stand there, a scope with other characters than letters, digits and `. _ ~ + -`, an invisible direction mark or the token's
  placeholder is refused with `422`. The commands shown for stored versions stay as they were.
- **For the release notes of chain 17:** (SRF-BADGEPATH-1) The status badge of a public file with a very long path shows the
  file's state instead of an internal error; each badge asked for before the upgrade is read once more at its next request.
  (SRF-BASTIONCOUNT-1) A build that sends many requests at once with one rejected token no longer blocks the sign-ins of others
  behind the same address at a Bastion: one rejected token counts once for the time a Bastion keeps an answer, five minutes by
  default, and different wrong tokens still count each. Where password sign-in of clients is switched off, a token refused once
  as a password still works at a Bastion as a Bearer token. (SRF-LONGPATH-2) One file with a very long path no longer stops a
  Bastion's pages of its whole repository from updating; a file whose escaped path is longer than 4 KiB has no page there and
  can still be downloaded. (SRF-CLAIMLEN-1) A package with a very long name is published and protected like any other, instead
  of an internal error: a Go module with a long path, a VS Code extension with a long ID, the marker of a Gradle plugin. A name
  claim and a pin rule take up to 1,024 bytes; a Maven group ID and artifact ID of more than that together are refused with a
  sentence that says so. (SRF-BASTIONREPEAT-1) A missing or mistyped token that a build keeps sending no longer blocks the
  sign-ins of others behind the same address at a Bastion; only a token the installation rejected counts. A token that a login
  route refuses in one form, Conan's for example, is no longer refused everywhere at a Bastion. One build with a stale token no
  longer blocks everybody behind its address right after the installation was restored.
- **For the release notes of chain 18:** (SRF-PUBWALK-1) A pub remote no longer stores an archive Quader could not read to its
  end; the download is refused and stands on the tab Downloads. (SRF-PUBRATIO-1) Dart packages with one file that compresses
  very well can be fetched and published: `flutter_pdfview`, whose releases from 1.0.0+10 to 2.0.0-beta.5 were refused, and the
  first releases of `flutter_soloud`. (SRL-AGENT-1) A model endpoint or a documentation search that sends without end is cut off
  with a sentence that names the bound, and slow requests no longer block the documentation search for others.
  (SRF-AGENTEVENT-1) A model endpoint can no longer use up a replica's memory with one event or an error; an error it reports
  inside its answer shows a user its type and code only, and the administrator's connection test its words; the test finds a
  model beyond the first 1,000 of the endpoint's list. (SRL-CLEANQUEUE-1) One project's cleanup runs no longer keep the cleanup
  of other projects from starting; `cleanup.queue_size` counts the waiting runs of one project now, and a refusal names the
  project. (SRF-GEMSHA1-1) A gem signed by RubyGems 2.6 or older is no longer called an invalid signature: its page says that
  the signature uses a weak algorithm, as every other kind of signature with one does; it is still not accepted, and a gem
  stored before keeps its verdict until it is checked again. (SRL-LISTTEXT-1) A very long search text no longer keeps the
  database busy for seconds: a search takes 256 characters, and a search field cuts a longer text and says so.
  (SRL-UPSTREAMADDR-1) The address a remote fetched a file from is shown only to who may see the remote's settings, unless it
  fetches from a well-known public registry; a receipt issued before stays as it was signed.
- **For the release notes of chain 19:** (SRF-ADDRAUDIT-1) Opening the page of a file that a remote repository fetched no longer
  leaves a refused right to manage in the audit log. (SRL-FILEDETAIL-1) A plain reader of a file sees how often and when it was
  downloaded, and no longer by whom; a repository's list of property sets no longer names the other repositories that use them;
  a property key with an invisible character, or below a reserved namespace in another letter case such as `Npm.`, is refused.
  (SRL-ACTORNAMES-1) Who created, promoted or retired a signing key, who released a blocked file and the written reason are
  shown only to people of the company, not to visitors, external users, public CI tokens or through a Bastion. (SRL-AUTOCLAIM-1)
  A repository claims the names first published into it up to 10,000 instead of 1,000, a claim by hand is no longer refused
  because of them, and the section Names says when new names are no longer claimed; `GET …/claims` lists the claims made by hand
  and the number of the automatic ones, and `include=auto` lists those too. (SRI-AUTH-1) A sign-in link whose return address
  leaves the web interface ends at the start page; a token lifetime too large to store is refused with the allowed range;
  without `server.base_url`, which only development uses, an Ollama key does not sign in. (SRI-AUTH-2) A client whose User-Agent
  holds broken characters can sign in and exchange a CI token.
- **Found and mended on the way in chain 19:** SRL-UPSTREAMADDR-1 of chain 18 wrote a refused right to manage into the audit log
  whenever a plain reader opened a file a remote had fetched; nobody was refused or shown anything wrong. SRF-ADDRAUDIT-1 ends
  it. Other reads did the same before; they end with chain 81 (SRF-MANAGEASK-1).
- **For the release notes of chain 20:** (SRL-PGP-1) An OpenPGP key too weak to trust, a DSA key below 2048 bits, is refused as
  a key of an APT or RPM remote and verifies nothing, also for a Terraform provider. (SRL-SIGSTORE-1) A keyless signature counts
  as verified only with the public log entry and the certificate's proof that its trust root asks for; what npm, PyPI and cosign
  write by default has both. (SRL-CHARTKEYS-1) The chart's certificates for Quader's own listeners are always ECDSA; values that
  set `tls.certManager.privateKey.algorithm` fail with a message that names it. (SRL-PINS-1) A release is built with toolchain
  images pinned by digest, and the Docker Compose setup runs a current release by its digest. (SRL-RELEASEJOBS-1) The jobs that
  publish a release take nothing unchecked from a test job. (SRL-IDLINK-1) Whoever may manage users but not roles can no longer
  add a login to an account in use. (SRL-BAKTABLE-1) A restore stops at a database file that is larger than the backup's
  manifest says, and a backup copies a file again when the target reports another checksum. (SRL-BAKENC-1) Encrypted backups
  take only post-quantum age keys (`age-keygen -pq` of age 1.3 or newer). (SRL-IMPORT-1) The import of NuGet packages and
  Ansible collections publishes an archive only when it is the package and version the old registry listed. (SRL-LOG-1) The
  request log and the log copy of the audit trail are written whatever log level is set; `log.request.enabled: false` alone
  switches the request log off. (SRL-CITEMPLATE-1) A CI mapping's repository template needs fixed text beside each claim within
  its own part of project/key, and CI snippets quote every stored value. (SRL-CRYPTODOC-1) The security pages say where TLS 1.2
  and RSA are still accepted and how to switch them off. (SRI-SCRUBJSON-1) A secret in a stored error text is hidden in audit
  details and backup reports wherever the log would hide it. (SRL-ROWTEXT-1) Ansible content and Alpine and RPM packages whose
  descriptions hold a character the database refuses are stored instead of failing. (SRL-TFUPLOAD-1, SRL-PYPIFORM-1,
  SRI-RAWDEPLOY-1) A Terraform module or provider, a PyPI upload, and a Python file, Helm chart, gem or Dart package sent
  through `/files/` that the caller may not publish is refused before its file is taken, and a PyPI form without an end stops at
  its limit. (SRL-NPMVER-1) An npm remote no longer lists versions whose name is not a version, such as `v2.0.0`, which answered
  404 when they were installed. (SRL-HEXMEM-1) A Hex remote counts a package list against the replica's memory by what it
  unpacks to.
- **To know, since v0.399.7 (chain 20):** a backup's encryption takes only post-quantum keys. His installation has the backup
  lane off (read in his deployment repository's values), so nothing changes there. The chart's certificates for Quader's own
  listeners are ECDSA only. His installation sets the issuer alone, and its certificates were ECDSA before (read on 2026-12-25),
  so nothing was issued anew.
- **Renovate's pull requests #69, #72, #73 and #78 were taken over by chain 90 and are closed since 2027-01-02** (BF-PINS-1):
  the release image's base, the build of ClamAV's image, Helm 3.22.2 in the nightly and Quader 0.441.0 as the default of the
  Compose setup; #79 to #81 are superseded by chain 88.
- **For the release notes of chain 21:** (SRI-CIREPLAY-1) An ID token a CI job has already used stays refused when an
  administrator raises the issuer's clock skew. (SRI-OSVLIMIT-1) An advisory that names several upper limits, or `*` as a limit,
  matches every version it covers; each ecosystem's advisories are imported again in full once. (SRI-AGENTTOOLS-1) The assistant
  can no longer be kept busy without end by a form value under an unusual key; no form had one. (SRI-SHELLTEXT-1) Quader does
  not start with a base URL whose host is no DNS name or IP address, and says which key and host it means; the curl command
  shown for a request quotes every value. (SRI-PENDINGLINK-1) An account created in advance at a public sign-in provider is
  claimed only from the e-mail domain an administrator stored. (SRI-CHECKSUM-1) A checksum file no longer tells the digest of a
  file that a remote repository's rules refuse. (SRF-DEVICEID-1) A device login whose tool name is not valid text is refused
  instead of failing. (SR-299, SR-292) The page of the UI development profile names its fixed credentials, and the specification
  says what the check of a ClamAV index signature leaves open and why. (SRF-PYSDISTDUP-1) Python source distributions that hold
  a file twice alike, such as `pyarrow`'s, can be uploaded. (SRF-PYENTRIES-1) Python packages with more than 10,000 files, such
  as Django's source distribution, can be uploaded; a zip archive of any format whose comments and extra fields take more than
  16 MiB together is refused. (SRL-PATTERNFOLD-1) An Ansible name pattern written with capital letters matches the collections
  it names. (SRL-VISDEFAULT-1) While anonymous access is off, a new project or repository is never created public, even when the
  default visibility is still public. (SRL-ANSSIG-1) Adding or removing the signature of an Ansible collection version needs the
  collection's ownership, as publishing the version does. (SRL-SECRETREF-1) A secret the operator mounted from a file is no
  longer sent in clear text: a remote repository that uses one must speak https. (SRL-FORMS-1) A Helm or Ansible publish form is
  read no further than an upload may be long, however many parts it holds. (SRI-AUTHZ-1) A CI token without its record, a
  repository whose stored settings cannot be read and a name in an unusual spelling are refused instead of let through; nobody
  notices a change.
- **To know, since v0.399.8 (chain 21):** a base URL whose host holds an underscore, a dot at the end or an international name
  outside its `xn--` form stops the start (Q-OPS-600). His installation started with the check on 2026-12-25.
- **Found on the way and mended with chain 21:** the source distribution of `pyarrow` 27.0.0 could not be uploaded, because its
  archive holds its license and its notice twice; a remote stored it without its facts. Both work now. It was checked with the
  real file, not with a real client's install.
- **To know, since v0.399.8 (chain 21), a rule beside his own Q-REPO-493:** a secret mounted for a remote repository is sent
  only over https, or over http to a loopback address (Q-REPO-810). A remote that uses one over plain http is refused when it is
  saved (422), and one saved earlier no longer reaches its upstream (502); a password typed into the repository still goes over
  plain http with the warning. Whether a remote of his installation does so cannot be read from its values; the remotes' health
  is still to be read.
- **To know, both stand until he objects:** while anonymous access is off, the dialogs for a new project and a new repository
  preselect Internal where the default is Public (Q-AUTHZ-540); before, a repository whose preselected level was left got public
  artifacts and a public wiki, and a new project was refused with `409 public_not_allowed`. Both dialogs were rendered before
  and after and looked at. In an Ansible repository that enforces ownership, an account that signs collections it does not own
  needs `manage` or has to be made an owner, and it reads 403 and no longer 404 for a version that does not exist (Q-SIG-610).
- **Found on the way and mended with chain 21:** Python packages with more than 10,000 files could not be uploaded, Django's
  current source distribution among them, and a remote stored them without their facts. Of 59 real files of 32 projects read
  from the public index 19 were refused before; all 59 are taken now, up to 150,000 files each. A real client's install was not
  run.
- **For the release notes of chain 22:** (SRI-BASTIONINTAKE-1) A made-up feed position or block reason sent with a Bastion's
  token is refused as invalid instead of failing in the database or being stored; a genuine Bastion notices nothing.
  (SRI-BODYTEXT-1) A request to the management API with a NUL character in a text is refused with the field's name instead of
  ending in an internal error, and a Bastion's report with one is refused once instead of being sent again and again.
  (SRI-PUBLISTING-1) A pub remote no longer lists a version whose pubspec names another package or another version; nothing
  changes for pub.dev. (SRI-CURATION-1) A remote's download queue, catalogue and syncs wait for delivery rules they cannot read,
  with a 503 and a retry hint, instead of treating every version as allowed. (SRI-ITEMPATH-1) An upload whose name and version
  make a file path no request could name is refused instead of being stored where nobody can fetch it. (SR-306) The security
  page says which characters that are not displayed a path and a display name may hold. (SRF-ENTRIES-2) Go modules with more
  than 10,000 files, such as large cloud SDKs, can be fetched and published, and a Go module zip uploaded to a wrong path is
  answered with the path where it belongs.
- **Found on the way and mended with chain 22:** Go modules with more than 10,000 files could neither be fetched through a
  remote nor published. Both work now, up to 200,000 files. Of 31 real module zips 18 are that large, and 13 of those are read
  now. It was checked with the real files in Quader's reader, not with a go command against Quader.
- **For the release notes of chain 23:** (SRL-LIMITRULES-1) A project's Owner writes a download limit rule only for a token or a
  CI project the project knows: a token of the project's own accounts, or one that used the project in the last 30 days. A
  project and its repositories hold at most 1,000 rules. (SRL-LIMITVIEW-1) A project's Owner reads in the download limits and
  the usage only what concerns the own project, and no longer learns which users, CI projects and repositories exist outside it.
  (SRL-CLEANVIEW-1) A cleanup run's CSV report holds no spreadsheet formula: a cell that began with `@`, `=`, `+` or `-` begins
  with an apostrophe now. A repository's tab **Cleanup** shows of an instance-wide rule only what it does there. (SRF-ENTRIES-3)
  The Go toolchain, forks and renamed modules can be fetched through a Go remote; a Go module with very many long file names,
  such as the Azure resource manager SDK, and Hex packages with very many files, such as the icon packages `phosphor_icons` and
  `lucide_icons`, can be published and fetched. (SRF-SIGNINOPEN-1) An installation that serves nothing without a credential lets
  people sign in through the browser again.
- **Found on the way and mended with chain 23:** the Go toolchain could not be fetched through a Go remote, so a project whose
  `go.mod` asks for a newer toolchain than the installed one did not build with Quader as its only module proxy; a fork behind a
  `replace` line failed the same way. A real go command fetched both through Quader and built with the toolchain. From a
  **local** Go repository, for a site without access to the public proxy, the toolchain does not work when it was published
  there; since chain 32 such a publish is refused with the ways that work (SRF-TOOLCHAINLOCAL-1). Hex was checked with 66 real
  packages in Quader's reader, not with a real client.
- **Found on the way and mended with chain 23, as decided, and it stands until he objects:** an installation with
  `endpoints.default.auth.anonymous: false` could not be signed into through the browser since 2026-11-11 and can again. The
  switch closes content and not the sign-in: the web interface's page, the sign-in routes, the banner, the legal pages, the
  theme and the form of a time answer there; every other request without a credential still answers 401, also for a project left
  public. `npm login` and the device login work there, `terraform login` and `tofu login` do since chain 34
  (SRF-TFLOGINCLOSED-1).
- **For the release notes of chain 24:** (SRL-SCIM-1) The token of the SCIM connector reads only public content outside SCIM,
  and no permission policy can name the connector; an administrator issues the token again. (SRL-HFBOUNDS-1) A download or a
  commit on a Hugging Face repository can no longer exhaust a replica's memory or processor. (SRL-MOUNT-1) A registry token for
  one Ollama model can no longer take over a layer of another model it does not cover. (SRL-QUAYCURSOR-1) An invalid page
  position in the list of a Quay organization's images shows the first page instead of a server error. (SRL-UPLOADSESS-1) One
  caller has a bounded number of uploads open, 16,384 at the default settings; a start above it answers 429 with `Retry-After`.
  (SRI-HFCOMMIT-1) An upload to a Hugging Face model needs the permission to deploy on every file it adds, replaces or deletes.
  (SRI-GOSUMDB-1) A Go remote stores a module only when the checksum database's answer carries both signatures of
  sum.golang.org, the post-quantum one included. (SRI-JWK-1) An RSA key above 8,192 bits of a login provider or a CI issuer is
  ignored and named in the key status. (SRI-BLOBWRITE-1) A large or encrypted upload whose temporary copy on the server was
  damaged fails instead of being stored. (SRI-SQLTEXT-1) The token suggestions of a project's download limits compare the
  project key literally. (SRI-HASHKEY-1) Two different values of a property on a file are always both kept. (SRI-COMPRESS-1) A
  JSON file downloaded in the web interface arrives as it is stored, with its size, also when it holds a token. (SRL-STORE-1) A
  signed download link always answers as a plain download, the object store's token address must be https, and the clean-up of
  the store leaves other software's unfinished uploads alone. (SRL-RPMFILES-1) A remote RPM repository serves packages,
  metadata, key files, `.treeinfo` and `.discinfo`, and answers 404 for every other file of the tree. (SRL-TFKEY-1) A new
  Terraform repository signs its providers with an ECDSA key, and an ECDSA key can be imported as well as an RSA key.
- **To know before chain 24's release, an act for an administrator:** a token of the SCIM connector issued before keeps its
  reach, every repository of the level internal, until it is issued or declared again; a rotation keeps the reach. After the
  release an administrator issues it again and enters it at the identity provider (Q-AUTH-1360). Where SCIM is switched on for
  the first time and an account named `scim` with a role, a group, a policy entry or a token exists already, `quader migrate`
  stops and names what to remove. His deployment repository's values name no SCIM setting (read on 2026-12-25), so neither meets
  his installation.
- **To know before chain 24's release, each stands until he objects:** a new Terraform repository signs with an ECDSA P-256 key,
  and existing RSA keys stay valid; HashiCorp's own registry takes RSA and DSA keys only, so a provider published there needs
  another key (Q-TF-9). A remote RPM repository no longer serves the other files of its upstream's tree; a generic remote of the
  same tree does, scanned (Q-RPM-680). An `sts_endpoint` without a scheme, or over http without the switch of its store, stops
  the start (Q-STOR-1341); his values set none (read on 2026-12-25). The public address of a download link needs a DNS name or
  an IP address as its host (Q-STOR-1343).
- **Found on the way and mended with chain 24:** a JSON file downloaded in the web interface arrived without its size, and
  broken off when it held something that looks like a Quader token; the builder of SRI-COMPRESS-1 reproduced it. The files of a
  repository leave uncompressed now. The check of an uploaded file's temporary copy costs little: 1.54 s for 256 MiB where it
  had taken 1.51 s, measured once.
- **For the release notes of chain 25:** (SRL-CONNTEST-1) A failed connection test no longer shows the signed values of an
  address the server redirected to. (SRL-PUBLISHPROBE-1) Publishing a new package no longer tells a remote's upstream a name
  that the remote's rules block. (SRL-BASTIONREG-1) An administrator who may only set a Bastion's limits can no longer clear its
  description. (SRL-SSH-1) Module sources over SSH no longer accept or make RSA signatures with SHA-1, and an RSA sign-in key
  shorter than 2,048 bits is refused. (SRL-GROUPGUARD-1) Only who may bind roles makes a holder of a system role external or
  internal through a group. (SRI-SIGREAD-1) A signature reads as valid only when Quader read all of it. (SRL-OWNERORACLE-1) A
  refusal or a policy list no longer tells a project's Owner which accounts, client certificates and outbound proxies exist
  elsewhere in the installation. (SRL-CREDHOST-1) An upstream's credential, a proxy's password and the assistant's key no longer
  reach a receiver they were not given for. (SRI-OWNERS-1) Who added an owner to a package name is no longer told to visitors,
  external users and requests through a Bastion. (SRI-IDEMPOTENCY-1) A request repeated under the same `Idempotency-Key` with
  other parameters is refused instead of answered with the first request's outcome. (SRI-CIPIN-1) A CI mapping's required pin
  with "Ignore case" on is refused, because a pin is compared exactly. (SRL-NUGETDEPS-1) A NuGet package whose dependency group
  names a framework with a separator in it is refused at the push. (SRL-POLICYCOUNT-1) One project can no longer slow down every
  permission check with thousands of permission policies. (SRL-VSXPAGE-1) A VS Code extension remote refuses a page of versions
  that holds more entries than it asked for, before it reads them into memory. (SRL-JSONMEMBERS-1) A Cargo or npm remote decides
  a version on the same reading of the upstream's document that the client has. (SRI-ACCOUNTS-1) A project holds at most 1,000
  service accounts, those of its repositories included. (On top) The CI snippet of a mapping is the one of the chosen package
  client, also when an earlier answer arrives late.
- **To know, since v0.400.1 (chain 25), what is refused from then on; each stands until he objects:** a further host that
  receives a remote's credential is one host or a pattern below one domain, and `*.co.uk` still passes as one (Q-REPO-1401). A
  change of the scheme, host or port of an outbound proxy or of the assistant's endpoint asks for the stored password or key
  again (Q-REPO-572, Q-AGENT-28). Making a holder of a system role external or internal through a group needs `roles:write`, and
  the 403 says so (Q-AUTHZ-1180). A project holds at most 500 permission policies with 5,000 patterns in all (409
  `policy_limit_reached`, Q-AUTHZ-1220) and at most 1,000 service accounts (409 `service_account_limit_reached`, Q-AUTH-2030);
  the numbers were chosen and not compared with a real installation, his included. A module source whose SSH host signs only
  with SHA-1 answers 502 with the reason (Q-TF-790). A remote without keys no longer stores a release document signed only with
  a critical notation (Q-SIG-1250).
- **To know, for scripts against the API, with chain 25:** `expandGroups=true` of a project's policy list needs `policies:read`.
  A project's Owner gets the same answer for an account of another project as for one that does not exist. A request under a
  used `Idempotency-Key` with another query, `If-Match` or body answers 422 `idempotency_key_reused`; so does the confirmation
  of a delete that uncovers another package under the key of the refused request (Q-API-1240). An npm document that names a
  member Quader reads twice is refused and the stored one stays; a line of a Cargo index that does so is left out (Q-NPM-850,
  Q-CARGO-740).
- **Found on the way and mended with chain 25:** whoever opened the CI snippet of a mapping and chose another package client at
  once could be shown, and copy, the first client's text under the second one's name, when the first answer came last. It dates
  from 2026-11-02 and is what the screen `admin-ci-mapping-terraform` failed on in CI on 2026-12-11 and 2026-12-15. With the
  first answer held back every build before shows the wrong text and the mended one the right one. While the next text loads the
  spinner stands there since chain 28 (SRF-SNIPPETSPINNER-1).
- **Seen on the way with chain 25:** the form of a remote repository, the page of the outbound proxies, the assistant's
  settings, the CI mapping editor and the copy dialog changed and were rendered; the development agent looked at pictures of all
  but the assistant's settings. The copy dialog says in a sentence of its own why a NuGet package was refused. On the remote
  form the refusal of a further host stood twice, at its row and below the list, as before the change; since chain 28 it stands
  once (SRF-HOSTROWTWICE-1).
- **To know, since v0.400.1 (chain 25):** after the upgrade a request repeated under an Idempotency-Key that the version before
  recorded is answered `422 idempotency_key_reused` until that record expires. There is no compatibility path before the first
  stable release. The first renders of the chain's gate stopped on that answer, on an instance the version before had filled; on
  an emptied one they did not.
- **For the release notes of chain 26:** (SRL-READMEBIDI-1) A command or code sample in a README reads in the order it is
  copied, and a sanitized page over 1 MiB is shown as its source. (SRL-CSP-1) A file somebody uploaded can no longer count as
  one of Quader's own scripts or styles, and a file of the web interface or the documentation opened by itself runs nothing.
  (SRL-TERMINAL-1) The command line shows control characters and line breaks in foreign names as visible text, and a backup's
  manifest may name only the files a backup writes. (SRL-RECENTTRUST-1) Adding a trust anchor, an outbound proxy or a signing
  key asks for a recent sign-in. (SRL-RECENTREPO-1) Moving a remote repository to another upstream, loosening a repository's
  gate or adding a Bastion asks for a recent sign-in. (SRL-RECENTSET-1) Changing the malware switch, download links, the
  assistant's endpoint or the trash can's settings asks for a recent sign-in. (With SRL-RECENTTRUST-1) A private key pasted into
  a certificate field is no longer kept in the browser while you sign in again. (SRL-MAVENPOLICY-1) Copying, moving or promoting
  a version into a Maven repository that takes only releases, or only snapshots, is refused for the other kind. (SRL-COPYMARK-1)
  A version with a file that an upload would refuse is no longer copied out of a remote repository into a local one.
  (SRL-COPYREAD-1) A Debian package an upload would refuse, and a chart's signature that belongs to another chart, are no longer
  copied into a local repository. (SRL-HELMFILL-1) A chart copied out of a Helm remote is listed with what its own `Chart.yaml`
  says, and a file that is no readable chart is no longer copied.
- **To know, since v0.400.2 (chain 26), what asks for a recent sign-in from then on; it stands until he objects:** adding or
  changing a trust anchor and lifting a signer's block, creating or changing an outbound proxy, a repository's next signing key
  and the return of a withheld one (Q-API-1400); moving a remote to another address or host, loosening a repository's malware,
  signature or vulnerability gate, adding a Bastion to it (Q-AUTHZ-1300); the malware settings, the download links, the
  assistant's settings, the storage settings with the trash can's, emptying the trash can, allowing a project for a Bastion,
  deleting a group (Q-API-1401). A token is never asked. Twelve screens keep what was entered across that sign-in, never a
  password or a private key, and a field that was emptied says so. After it the malware switch, a changed visibility level and a
  chosen Bastion are chosen again. A release of one artifact past a gate and a finding's triage ask for nothing (H-5050).
- **To know, since v0.400.2 (chain 26), what a copy, a move or a promotion refuses from then on; it stands until he objects:** a
  version of an npm, PyPI, Maven, Debian or pub remote that holds a file an upload would refuse, with the file and the reason
  (422 `upload_would_be_refused`, Q-STOR-2210); a Helm chart its remote could not read, or whose signature file belongs to
  another chart (Q-HELM-900, Q-HELM-901); a Maven version of the kind the target does not take (Q-MVN-850). The remote serves
  such a file as before. A file cached before this chain carries no mark until it is fetched again. The version page says that a
  file was not read since chain 88 (SRF-NOFACTS-1). Of an npm, Cargo or Composer version the copy keeps what the upstream stated
  of it (H-5049). The job `helm-describe` is gone.
- **Seen on the way with chain 26:** its builders rendered 227 pictures, and the development agent looked at some of each
  bundle: the assistant's settings, the signing keys, the certificate dialog and the copy dialog, which has two new sentences
  for a refused version. WebKit reports styles as refused by the page's policy, as before the chain; they are its own and the
  browser driver's, none of the interface's, and the pages look the same without them (SRF-WEBKITSTYLE-1, chain 82). In the gate
  of chain 24 a picture of the documentation looked out of date, because the gate's own instance held an older key
  (SRF-SHOTKEYAGE-1, queued).
- **For the release notes of chain 26, its second half:** (SRI-OUTBOUND-1) A remote's client certificate is no longer offered to
  an https outbound proxy, and the proxy's own address is no longer reachable as a target. (SRI-RESOLUTION-1) "Explain a path"
  says when a remote repository's rules do not allow a package, and a refused file answers the same whether it is stored or not.
  (SRI-SIGVIEW-1) A project's page no longer shows how many signatures of the whole installation a trust anchor knows, and the
  trust anchors a repository accepts are shown only to who may see its settings. (SRI-DOCUMENT-1) The pages say which downloads
  leave no event, that a cleanup preview tells whether content is stored elsewhere, and what still rests on RSA and SHA-1.
  (SRL-CURSOR-1) The position marker of a paged list tells nothing about entries you may not see, and only Quader can write one.
  (SRL-SEARCHGUARD-1) A remote repository no longer tells its upstream the name of a package its rules block or a claim protects
  when someone searches for it.
- **To know, since v0.400.2 (chain 26), of outbound connections; each stands until he objects:** an outbound proxy at an https
  address that insists on a client certificate cannot be used, because Quader gives it none (Q-REPO-2270). An upstream that
  resolves only to a 6to4, Teredo or IPv4-translated address (`2002::/16`, `2001::/32`, `::ffff:0:0:0/96`) is refused by
  default, and so is an address of `64:ff9b:1::/48` until its /96 stands in `nat64_prefixes`. Once a request took an https
  proxy, a late dial fails instead of going out in clear.
- **To know, since v0.400.2 (chain 26), what a reader is no longer told; each stands until he objects:** who neither manages a
  repository nor reads its settings sees that its gate is on, what it decides and why, and not which trust anchors it accepts
  (`anchors` is `null` in the API); a project's list of the installation's anchors holds no number of signatures (Q-SIG-2080).
  Through a virtual repository a file the remote's rules refuse answers their 403 whether it is stored or not (Q-REPO-2271), and
  under `/files/` its checksum file in a Maven remote answers 404.
- **To know, since v0.400.2 (chain 26), for scripts against the API:** a list's cursor is encrypted, about 200 characters long,
  and opens only in the list, with the filters and the sort it was issued for; everything else is `400 invalid_cursor`. When an
  encryption key is removed, a traversal under way starts again (Q-API-2110). The usage lists and the upstream catalogue keep
  their cursors.
- **To know, since v0.400.2 (chain 26), what a search answers from then on; it stands until he objects:** when one of its words
  is a name the remote's rules do not deliver or a claim protects, the whole search stays here. The search for VS Code
  extensions and for Ansible roles then finds nothing, Cargo and Conan answer from what the remote holds. In the mode
  `onlyAllowed` every word that is a valid package name and that no rule allows keeps the search here. A Go branch and a
  checksum lookup of a refused module answer the rules' 403 (Q-CUR-1350, Q-GO-1770). No real client was run for it.
- **Seen on the way with the second half of chain 26:** "Explain a path" and the gate's block on a file's page changed; the
  builder rendered 136 pictures, and the development agent looked at one of each. Three rests of the search guard land with
  chain 27: the lookup of one Ansible role still sends its name upstream (SRF-ANSROLELOOKUP-1), a Conan range through a virtual
  repository stays here more often than it must (SRF-CONANVIRTSTEM-1), and a Cargo search can count hits it does not show
  (SRF-CARGOTOTAL-1). A refused certificate is never named as the cause of a failed connection, as read in the code
  (SRF-TLSALERT-1), and a proxy's refusal is called the upstream's (SRF-PROXYALERT-1); both end with chain 81.
- **For the release notes of chain 27:** (SRF-RPMREPO-1) An RPM package whose file or dependency lists are large no longer fills
  the server's memory when it is uploaded. (SRF-BAK-2) A restore with `--json` prints one JSON document on standard output, and
  one of an unsigned backup names the stores it reads the revocation journal from. (SRF-RPMSELFREAD-1) An RPM package whose
  metadata Quader could not read back is refused at its upload, with the part that is too large. (SRL-TUF-1) The public Sigstore
  root can no longer be turned back to an older root or key list by the update repository. (SRL-SIGNKEY-1) Quader's own signing
  identity takes an ECDSA P-256 or P-384 key only; an RSA key is refused with the accepted types named. (SRF-WEAKKEYTEXT-1) A
  key too weak to trust is called weak where it is refused, also one that was saved earlier. (SRL-ORIGIN-1) Who uploaded a file
  is shown only to people of the company, and Quader's signed receipt names only the kind of account. (SRL-ORIGIN-2) Who
  published a version of a local npm repository is shown only to people of the company. (SRF-ANSROLELOOKUP-1) An Ansible remote
  no longer tells its upstream the name of a role its rules block or a claim protects when someone installs it.
  (SRF-CONANVIRTSTEM-1) A Conan version range of a package beside a claimed name prefix finds the upstream's versions through a
  virtual repository again. (SRF-CARGOTOTAL-1) The number of crates a Cargo search reports through a virtual repository counts
  no crate the search leaves out. (SRF-STREAMCUT-1) A file known to be infected keeps its malware verdict when it is stored
  again during the cleanup of old verdicts. (SRF-MALJOBDB-1) A malware signature database is no longer withdrawn because a
  scanner refused an older one. (FEAT-VERSION-1) Every image of a Helm chart names its version beside its digest; the release
  after this chain is a minor one. (FEAT-VERSION-1) The administrator's dashboard has a card "Version": the running version with
  its build date, the newest released version with its date and a link to its release notes, and how the two stand (a newer
  version is available, this is the newest, it could not be checked, with the reason, or the check is off). Quader looks once a
  day in its public chart repository; the request names neither the version nor the installation. The check is on by default and
  is turned off under Settings, General, or with `config.system.release_check: never`.
- **To know, since v0.401.0 (chain 27), of the signing identity; the choice is his ("Option A"):** an installation that holds an
  RSA signing identity keeps listing it and signs nothing, neither npm packages nor receipts, until an administrator replaces it
  under Settings, Signatures. What it signed before stays served. The Helm value
  `signing.identity.certManager.privateKey.algorithm` is gone, and setting it fails the render (Q-SIG-2202). His values set no
  signing identity, and his cluster holds no signing certificate (read on 2026-12-25); whether one was made in the web interface
  was not read.
- **To know, since v0.401.0 (chain 27), who is told who uploaded; the choice is his ("Option b"):** signed-in internal users,
  service accounts and private CI at the main installation read the name; an anonymous visitor, an external user, public CI and
  every caller through a Bastion read "Uploaded" and the time (Q-SIG-2240, Q-NPM-1830). `npm owner ls` answers an outside caller
  with no owner. A receipt issued before keeps the uploader's name until it is made again (Q-SIG-2248). A signature's
  certificate still names a pipeline, and a Hugging Face model created without an organization its account (Q-SIG-2253).
- **To know, since v0.401.0 (chain 27), of backups and the public Sigstore root; each stands until he objects:** a restore with
  `--json` writes its warnings and the next steps to standard error (Q-BAK-1970). A restore of an unsigned backup names each
  store it reads the revocation journal from before it asks it, and the report carries them as `journalStores` (Q-BAK-1971).
  Every backup command reads the target's marker up to 64 KiB. The refresh of the public Sigstore root refuses metadata older
  than what it verified before or than what the release ships, so a mirror that is behind shows a failure and the root in use
  stays (Q-SIG-2200).
- **To know, since v0.401.0 (chain 27), of searches and lookups; each stands until he objects:** the lookup of an Ansible role
  that a rule blocks or a claim protects finds no role, on the remote and through a virtual repository, and nobody is asked
  (Q-ANS-1360). A role search through a virtual repository follows that repository's own claims and pin rules. On a remote in
  mode `onlyAllowed` with a rule that can allow a role, the names of other roles are still sent where the rule is a pattern; a
  rule on numbers ends it with chain 81 (H-5070, SRF-ROLERULES-1). A Conan search for one exact name beside a claimed prefix
  goes out again; a pattern stays here as before (Q-CONAN-1190). No real `ansible-galaxy` was run for it.
- **Seen on the way with chain 27:** two entries of an RPM package's metadata of 40 MiB took 274 MiB before and 6 MiB now, five
  lists of a million dependencies 4.9 GiB before and 6 MiB now, as its builder measured. An RPM upload with an entry that
  Quader's own readers would refuse was stored, and the virtual repositories above it then kept their last good state; it
  answers 422 `rpm_malformed` now and names the part, nothing is stored, and a remote is untouched (Q-RPM-2900). No package a
  build tool is known to make comes near the bounds. The lists of a local folder together are held to the readers' bounds with
  chain 28 (SRF-RPMROOTSUM-1). The builder of the key and uploader packages rendered 96 and 192 pictures, and the development
  agent looked at three of them: the German key request, the dialog of a trust anchor with the sentence on a weak key, and the
  npm version page of an outside caller. Two rests of the key packages land with chain 28: the keys of an RPM remote are checked
  when they are saved (SRF-RPMKEYSAVE-1), and a weak key is called weak at an apk remote and a PEM or CA trust anchor too
  (SRF-WEAKKEYKINDS-1). A test of the area `vsxremote` failed now and then under host load: the test was at fault, and the cut
  it tests works. On the same trace a real race was found and fixed: the hourly cleanup could remove the verdict of an infected
  file at the moment the same file was stored again, and with the gate not strict that file was then served until the next
  discovery, up to an hour. Two tests of the malware job failed now and then under host load, in chain 26's gate and in reruns:
  the tests were at fault, and in 30 cases with a held check no row was recorded as clean before its model check had ended
  (SRF-MALJOBRACE-1). Their builder found two defects of the malware job beside them, both fixed with this chain
  (SRF-MALJOBDB-1): a scanner's refusal of an older signature database could withdraw the newer one in use, and a row whose
  model check panicked was tried again where it should fail at once. Twelve more formats kept a request for an exact name here
  when only a longer name is protected; chain 28 mends it (SRF-STEMNAMES-1). On a very busy host a subtest of `rpmlocal` with
  fifty uploads at once ran into its client's time limit twice; the limit was the test's own (SRF-RPMFIFTY-1, chain 28).
- **For the release notes of chain 28:** (SRF-STEMNAMES-1, in three changes) A search lists a public package again whose name is
  only the start of a protected name prefix. A Go module, a Python project or a Hex package beside a protected name prefix is no
  longer treated as protected through a virtual repository. The merged index of a virtual repository lists such a package again.
  (SRF-RPMROOTSUM-1) A folder of a local RPM repository that lists more than Quader itself can read of one folder is refused at
  the upload, with what helps. (SRF-RPMDEPTHMEM-1) A change of the folder depth of a large RPM repository no longer holds the
  metadata of every package in the server's memory. (SRF-RPMKEYSAVE-1) The upstream keys of an RPM remote are checked when they
  are saved, as an APT remote's are, and a remote takes the key file of its distribution as it is published, also with an
  expired key beside the current one. (SRF-WEAKKEYKINDS-1) A weak RSA key is called weak wherever a key is saved, and a weak
  signature's sentence covers every cause. (SRF-RANGETEST-1) A file another replica has just stored is no longer downloaded a
  second time when the wait for it ends in that moment. (SRF-SNIPPETSPINNER-1) The CI snippet of a mapping shows that it loads
  when another package client is chosen, not the text of the client before. (SRF-HOSTROWTWICE-1) A refused further host or
  custom header of a remote repository says its error once, at its row. (SRF-ANCHORHELP-1) The help of a project's trust anchors
  says that their signatures are counted in the project. (SRF-FOLDCOUNT-1) The fold of a long text in a repository's format
  settings says the number of lines of the text it holds now. Four further changes mend tests only (SRF-COMPOSERTIME-1,
  SRF-PROBEWAIT-1, SRF-COLLAPSETIME-1, SRF-RPMFIFTY-1).
- **To know, since v0.401.1 (chain 28), a folder of a local RPM repository gets a size for the first time; released by the
  owner on 2026-12-25:** the size is what Quader's own readers take of one folder, and a remote is untouched (Q-RPM-4250).
  Measured with the product's code, the largest folder of one distribution, 77,664 packages, stands at 41 % of the nearest
  bound: two whole copies of it fit in one folder, a third does not. A full folder answers an upload with `409 rpm_root_full`
  and says what helps. A restore from the trash can lists such a package as skipped with that code and leaves it there. A
  change of the folder depth that would join folders past a bound answers `409 rpm_depth_conflict`. The replay of a backup's
  journal refuses nothing, so a folder can stand past a bound after a restore; its next upload is refused. It is one constant,
  changed without a migration. Update trees, debug trees and other distributions were not measured. Several members of one virtual
  repository that are large together stop its folder, which names them (H-5068, SRF-VIRTSHARED-1).
- **To know, since v0.401.1 (chain 28), of the keys of a remote's upstream; each released by the owner on 2026-12-25:** the keys
  of an RPM remote are checked at the save as an APT remote's are, and both fields take the distribution's key file as it is
  published (Q-RPM-1870). One valid key is enough: expired, revoked and not yet valid keys beside it and text around it are
  passed over and stored as pasted, and they verify nothing. A file whose every key has expired is refused as expired, with the
  keys' names. A weak key, or one that cannot sign, is refused beside a valid one too. A change of another setting does not
  check the stored keys again, and nothing changes at the fetch. Of 20 published key files of distributions and vendors read on
  2026-12-25, 17 are taken, and three hold one expired key each and are refused. A remote of an archive whose only key has
  expired gets a setting for it with chain 37 (SRF-EXPIREDARCHIVE-1).
- **To know, since v0.401.1 (chain 28), of protected name prefixes; released by the owner on 2026-12-25:** with a claim or a
  rule for `acme-*` the public package `acme` was missing from searches, lists and merged indexes in twelve formats, although
  it could be installed. Each exact name is judged for itself now, so a package that a rule allows inside a blocked section is
  listed again as well (Q-CUR-2660). Newly asked of an upstream are a NuGet query for one whole package ID and the checksum
  lookup of a Go module, each only when that name itself is not protected; typed words and patterns stay here as before. The
  merged indexes of Conda and RubyGems virtual repositories are built again once after the upgrade. No real client was run for
  it.
- **Seen on the way with chain 28:** the forms of RPM, Debian and Alpine remotes, the trust anchors, a version's tab Signatures,
  the CI mapping editor, a remote's further hosts and custom headers and the fold of a long text changed. Their builders
  rendered them, 160 pictures of the last four, and the development agent looked at some of each. The key field broke the lines
  of a pasted key until chain 85 (SRF-KEYFIELDMONO-1). By reading only, the refusal of a host or header row can land on the row
  that moves up when the refused one is removed (SRF-ROWERRORSTAYS-1), and a refused header name says only "Check how this value
  is written." (SRF-HEADERNAMETEXT-1); both are queued. Of the five tests that failed on a busy host four were at fault. The
  fifth showed the second download the release notes name; that it is what failed in CI is not proven. Fifty first uploads into
  one RPM repository waited for each other's whole transactions until chain 83 (SRF-RPMPRECOMMIT-1). About 25 integration areas
  keep a time limit of 5 to 20 s in their tests' own client, to be changed only where one fails, and two fixed sleeps are left
  in `ociremote`.
- **For the release notes of chain 29:** (SRF-DEBROOTSUM-1) A Debian package whose control data the index could not list is
  refused at its upload, with the number of fields it may have. A Debian package of an architecture its suite has no room for
  is refused at its upload, and a change of a local repository's index settings reaches its indexes at once. An index of a
  local Debian repository that would list more than Quader itself can read of one is refused at the upload, with what helps.
  The upload and the copy dialog say in the reader's language that a Debian index is full, whose limit it is and what helps.
  (SRF-APKROOTSUM-1) A directory of a local Alpine repository that lists more than Quader itself can read of one is refused at
  the upload, with what helps. A rebuild of all indexes of a local Alpine repository no longer holds the packages of every
  directory in the server's memory. (SRF-RPMKEYFILE-1) An RPM remote passes on a distribution's key file that has text before
  the key. (SRF-EXPSUBKEY-1) A remote's key whose signing subkey has expired is refused as expired when it is saved.
  (SRF-TESTEXPIRED-1) The connection test of a remote whose key has expired runs and names the key. (SRF-RATIO-2) Old npm
  versions whose tarball compresses very well, such as those of jsdom and fast-csv, can be published. (SRF-TFPROVIDERZIP-1)
  Terraform providers whose archive holds many files, such as ovh/ovh, can be published and fetched through a remote.
  (SRF-VSXMEMBER-1) VS Code extensions with a large package.json, such as GitLens, can be published and fetched through a
  remote. (SRF-CONDARENDER-1) The classic index of a large local Conda repository no longer fills the server's memory, nor does
  a virtual repository that lists it. A Conda package with more builds in one subdirectory than Quader itself can read back is
  refused at the upload, with what helps. (SRF-LONGPATH-1) After a restore, removed files with very long paths stay removed,
  with every other file of the same removal. A file can be stored at every path up to 2,048 bytes, whatever its characters, and
  a longer path is refused with a clear sentence. (SRF-COPYPATH-1) A copy or a move whose target path would be too long is
  refused before anything is written. (SRF-NPMPATHTEXT-1) Publishing an npm package whose name and version are too long
  together says so, with the length and what to shorten. Two further changes concern the release's own workflow only
  (SRF-CHARTJOBPOST-1, SRF-SCOUTRETRY-1), and five the tests of the nightly run (SRF-NIGHTRECOUNT-1, SRF-NIGHTEDGE-1,
  SRF-NIGHTNET-1, SRF-NIGHTP99-1, SRF-NIGHTTOKEN-1).
- **To know before chain 29's release, three more indexes get a size for the first time; each released by the owner on
  2026-12-25:** the size is what Quader's own readers take of one, a remote is untouched, and a full index says what is full
  and what helps. A Debian index (one component and architecture of a suite) lists at most 500,000 packages and 1 GiB; a large
  distribution's main index, measured with the upload's own code, stands at a seventh of the count and a twentieth of the
  bytes. A full one answers `409 deb_index_full`, a package whose control data the index could not list `413`, and a 33rd
  architecture of a suite `422`. A directory of an Alpine repository, counted with the product's code over copies of real
  indexes: Alpine's `community` (22,545 packages) stands 5.3 times below the nearest bound, `main` 22.9 times, OpenWrt's
  `packages` 26.7 times; about 119,000 packages of `community`'s kind fit, which is derived. A full one answers `409
  apk_directory_full` at the upload or the restore, and an entry above 1 MiB `413`. The builds of one Conda package in one
  subdirectory: 64 MiB of that package's list, far above any name of the public channels read. This margin is derived and not
  measured on a real name. A full one answers `409 conda_name_full` at the upload or the restore. A deletion, a reindex and the
  replay of a backup's journal are never refused for any of the three. Not measured: a Debian index that keeps every version of
  its packages, and real Alpine directories after years without a cleanup rule.
- **To know before chain 29's release, a path has at most 2,048 bytes; released by the owner on 2026-12-25:** the documentation
  said 4,096. That never held for names that do not compress, whose upload ended in an internal error from about 1,340 bytes.
  The migration removes files, links, index holds and badges whose path is longer; the longest of about 7.3 million real paths
  read has 304 bytes. A copy or a move with one target path that is too long is refused whole, before anything is written
  (Q-STOR-3800 records the other option, refusing that file alone). The sentence of a refused path names the length as a cause.
- **To know before chain 29's release, of real packages Quader refused:** they are taken now. Three old npm versions were
  published with the real client and fetched back with the same bytes, a Terraform provider with 72 files was installed with the
  real client through a remote, and a current GitLens was published and fetched through a remote. Four old versions of one npm
  package stay refused (H-5085). For these runs the builder's instance sent about 17 requests to the public extension registry
  and 337 to a public provider registry, because the first download of a provider also fetches its documentation pages
  (R-TF-024). Not run: an update of a malware signature database on an instance, and an `npm install` with dependencies.
- **To know before chain 29's release, of Conda and the keys of remotes; nothing to decide:** a caller who may read only some
  packages of a Conda channel above 32 MiB downloads its classic index at each read, and every Conda index is fetched once more
  after the upgrade. The connection test of an RPM or a Debian remote counts a stage it skipped ("7 stages passed, 1 skipped")
  and says why it skipped it.
- **To know before chain 29's release, of the release itself; released by the owner on 2026-12-25:** the chart's job no longer
  ends red after everything is published, and the report on the five images is a job of its own that nothing waits for
  (Q-HA-4320), so an outage of its tool costs only the report. The release runs of v0.401.0 and v0.401.1 still ended red there.
  The run of v0.401.2 ended without a red job: the chart's job passed in 58 s, its clean-up step with it, and the report's own
  job in 40 s. The release holds the five lists of components, the charts and the provider's archives, and the commit on the
  pages branch is the automation app's. Five rows found with it are queued.
- **Seen on the way with chain 29:** the first renders of the Debian dialogs showed two wrong sentences, the copy dialog's
  advice to choose a suite a copy cannot choose and the upload dialog's "The server refused this request."; both were mended
  before the landing. The dialogs say in the reader's language that an Alpine directory or a Conda package's list is full with
  chain 85 (SRF-FULLWORDS-1). The development agent looked at renders of the connection test, the Debian dialogs and the
  long-path sentence. The last were made with the real dialogs over stubbed answers. Not run again for the long paths: the
  corpus of real paths, the real clients, a Bastion and the migration over old long rows.
- **For the release notes of v0.401.3:** (SRF-ROOTTUF-1) The refresh of the public Sigstore root goes on by itself after the
  project that publishes it replaced a signing key. (SRF-VIRTDELETE-1) A virtual repository that another virtual repository
  lists can be deleted, or the refusal names the one that lists it. (SRF-TOKENCASE-1) A download limit rule for a technical
  token applies however the token's ID was typed. (SRF-TOKENTYPES-1) The chart's values take every kind of token an endpoint
  accepts, also a file link and an Ollama key. (SRF-OLDKEY-1) A property whose key could no longer be written today can be
  removed. (GAP-49) The page of a dataset with very many configurations shows its licence, tasks and size again; a search for a
  common tag through a remote of the PowerShell Gallery finds every package, not only the stored ones; a Helm remote reads the
  index of a chart repository of up to 128 MiB. (SRF-MODEL-2) A harmless model file with a large vocabulary is no longer
  reported infected. (SRF-SCANLOST-1) An image scan whose connection to the scanner breaks in the middle of the answer says that
  the scanner was lost. (SRF-OCIKIND-1) An image that names itself a chart or an SBOM is shown as the image it is.
  (SRF-MALMEM-1) The chart refuses a worker whose memory does not hold the model checks of all malware scanners.
  (SRF-READYTHRESHOLD-1) A healthy replica stays reachable when one of its readiness probes is lost. (SRF-NGBUILDSEGV-1) The web
  interface in a release's image is built with the same tools as the one that was checked before the release. (SRF-CLAIMAUDIT-1)
  Saving very many or very long claimed names of a repository works and is recorded in full.
- **To know, since v0.401.3 (chain 30), of the chart; nothing to decide:** an installation whose worker has 1 GiB and three
  malware scanners on is refused at the rendering now; it gets a higher limit, or `worker.slotsMemoryCheck: false`. His own
  installation renders with the new chart as before (checked on 2026-12-25). The profiles `medium` and `large` give the worker
  1280Mi and 1536Mi. A readiness probe may fail once before a replica leaves its Service; the price is that a replica which
  turns unready by itself, or hangs, leaves up to five seconds later than before.
- **To know, since v0.401.3 (chain 30), of the audit log; nothing to decide:** one very large save of claimed names shows as
  several entries, each marked as a part of one change. Such a save takes less time with chain 81 (SRF-CLAIMWRITETIME-1). After
  the Sigstore project replaced a signing key, the audit event of the new root names the kept version Quader let go; until now
  such a refresh stayed refused.
- **Seen on the way with chain 30:** a manifest under the empty or the build cache's configuration was not scanned as an image,
  whatever it held; SRF-EXEMPTCONFIG-1 closed that with chain 32. A large scikit-learn forest saved with joblib is checked since
  chain 88 (SRF-JOBLIBFOREST-1). Not built of GAP-49: Chocolatey's limit by the minute (H-4199), since the only budget there is
  counts by the hour and he chose no ceiling by default (SRF-UPSTREAMPACE-1 brings a pace by the minute with chain 32). Not run:
  GAP-49 against a real upstream or a real client, and the refresh after a replaced key end to end; the public repository was
  not asked. No screen changed: an image under a chart's or an SBOM's type reads as an image in the lists by its data.
- **Chain 30's gate had two red tests, and both tests were at fault, not the product:** a test of `internal/proxy` moved its
  clock before the fetch it watches had begun to wait for its upstream, and a test of the area `limits` read before the block
  after refused requests was set. Each fault was shown once on purpose. Two changes of the tests landed with chain 30, and
  R-LIM-025 says now when a block begins. Two rows came of the second, and both landed with chain 42: the requirement names the
  time that holds (SRF-BLOCKDELAY-1), and a block whose marker is not written in its round is sent again
  (SRF-BLOCKMARKERLOST-1).
- **For the release notes of v0.401.4 (chain 31):** (GAP-23) A crate is published only when the dependencies and features Cargo
  sent are those of the `Cargo.toml` in its `.crate`; a dependency that names the repository by its address on another endpoint
  is one of the same registry. (SRF-CONDAWINDOW-1) Conda packages whose `info/` repeats content from far back, conda 4.12.0 and
  pytorch-tests among them, can be uploaded, cached and scanned. (SRF-CONDAPLACE-1) One uploaded Conda package can no longer
  make a remote of its channel refuse the whole index. (SRF-CONDASIZE-1) A Conda package or another zip whose headers state two
  sizes for one file is refused instead of stored. (SRF-APKLINE-1) A package with a very long list of dependencies no longer
  makes its directory's Alpine index unreadable. (SRF-APKV3MERGE-1) A virtual Alpine repository whose members together list too
  much for one `Packages.adb` says so and keeps serving everything else. (SRF-APKTAR-1) An Alpine index whose archives two
  programs could read differently is refused. (SRF-APKDIGEST-1) What Quader does not read in the data part of an Alpine package
  is written down (H-5091). (SRF-HFLISTING-1) A long download from Hugging Face no longer fails at its end because its commit's
  list of files left the cache. (SRF-HFTREE-1) Listing the files of a large Hugging Face model counts against a replica's
  memory. (SRF-HFBIDI-1) A file of a remote Hugging Face model is listed with its name in the order of its characters.
  (SRF-TRASHTEXT-1) The trash can says what to do when a Hugging Face model cannot be restored.
- **To know, since v0.401.4 (chain 31), of the chart; nothing to decide:** the malware scanner's own container gets a memory
  limit of 1Gi by default, where it had 512Mi; its request stays. Whoever set `malwareScannerClamav.resources.limits.memory`
  needs at least 1Gi for the two default slots (measured), and about 400 MiB more for each further slot of
  `config.malware.scanner.slots` (derived). Since chain 45 the default is 1536Mi, a further slot counts 576 MiB, and the chart
  refuses a limit that its slots do not fit (SRF-SCANMEMPEAK-1, its item above).
- **To know, since v0.401.4 (chain 31), of Alpine; nothing to decide:** a virtual Alpine repository whose members together pass
  what one `Packages.adb` holds answers `409 apk_directory_full` for that one file and serves its other index and its packages.
  The names in the data part of a package are not checked (H-5091): the part is held to the signed checksum, and reading it
  would unpack every package at every upload.
- **Seen on the way with chain 31:** two screens changed and were looked at in both languages: the tab Files of a Hugging Face
  model shows a name in the order of its characters, and the trash can says what to delete before such a model can be restored.
  Its file names follow that sentence on the same line on a wide screen (SRF-TRASHFILESLINE-1, queued). The Cargo guide has a
  new sentence and a new row for the refusal. conda 4.12.0 ran on 2027-01-02, in conda-forge's build. Not run: a real client
  against the Alpine `409`, a real large model's listing, the Compose setup with the scanner's new limit, and the end-to-end set
  of Cargo, which CI runs after the push.
- **For the release notes of v0.402.0 (chain 32):** (SRF-TOOLCHAINLOCAL-1) A Go toolchain published into a local Go repository
  is refused with the ways that work, instead of stored where no go command takes it. (SRF-COPYCLAIM-1) A version copied out of
  a remote no longer hides the package's other versions in a virtual repository. (SRF-COPYFIRSTPUBLISH-1) The first version of a
  repository's own under a name it held only as such copies is checked and claims the name. (SRF-EXEMPTCONFIG-1) An image that
  only calls itself empty or a build cache is scanned and held like any other. (SRF-JOURNALSCRUBNAME-1) A restore brings back a
  change to names, paths and patterns exactly as it was made. (SRF-MODELHEAVYCOUNT-1) Checking many xz or lzma files at once
  takes far less memory, and the chart refuses a worker whose memory does not hold the two largest model checks.
  (SRF-UPSTREAMPACE-1) A remote can be told how many requests a minute it sends its upstream; the one-click choice of the
  Chocolatey community feed starts with 15.
- **To know, since v0.402.0 (chain 32), of copied versions; nothing to decide:** after his answer "A"
  ([Q-REPO-5380](../spec/repositories-and-proxy.md#q-repo-5380--a-copy-of-a-fetched-version-claims-no-name)) the first own
  version under a name that a repository holds only as copies needs the right to manage, or a claim made before, where a remote
  beside the repository serves the name. A CI job that may only deploy gets a 403 until then. After that first publish the
  virtual repository answers the name from the local repository alone, and the copied versions show no public findings unless
  `matchPublicAdvisories: always` is set. A metadata file added to a stored revision of a Conan package no longer claims a
  package nobody owns. Symbols pushed for a copied NuGet version make that version the repository's own. The audit event says
  `claim: created`. A provider's version of Terraform cannot be copied out of a remote.
- **To know, since v0.402.0 (chain 32), of the chart; nothing to decide:** the worker's memory limit is 1536Mi by default and in
  the profile `small`, 1792Mi in `medium` and 2Gi in `large`; the requests stay. An installation that sets a lower worker limit
  itself and scans for malware is refused at the upgrade with the smallest limit that fits; `worker.slotsMemoryCheck: false`
  switches the check off.
- **To know, since v0.402.0 (chain 32), of the pace; nothing to decide:** the field **Requests to the upstream per minute, at
  most** stands in the details of a remote's upstream and on a well-known registry's page, and is empty everywhere but in the
  choice of the Chocolatey community feed. Where it is set, a client whose turn does not come in time gets `503 upstream_paced`
  with the seconds to wait. A remote without a pace takes no part in the turns of its upstream's host (H-5094), so every remote
  of such a host needs one. A remote moved to the feed's host keeps what it has, a first fill of many packages takes longer, and
  an emptied field stays empty.
- **To know, since v0.402.0 (chain 32), of the journal; nothing to decide:** a credential that somebody types into a name, a
  path or an address stands in the journal as in the database, and whoever reads the bucket can read it (H-5096). The remedy is
  to revoke it.
- **Seen on the way with chain 32:** the changed screens were looked at in both languages, on some of their renders: the Ansible
  upload dialog's refusal, the pace on a registry's page and in the creation of a remote, and the row of a failed download. On a
  narrow screen that long refusal scrolls inside its dialog, as before the change. Not run: the end-to-end sets, which CI runs
  after the push; a copy out of a remote with a real client for most formats, which rest on the code they share; and a paced
  remote against a real upstream. What the Chocolatey community feed counts is not measured.
- **Chain 32's gate failed once, in the renders, and the cause was not its code:** the instance the gate renders on still held a
  package an older seed had published, whose bytes chain 31 had changed, so the seed's publish was refused, rightly. The
  instance was purged and both passes ran green; SRF-SHOTKEYAGE-1 takes it. **The one red job of chain 31's push,** `e2e
  (access-long)`, was a race of the journey: it pressed a button while its section unfolded. Since chain 33 the journeys wait
  until a section has unfolded. No press on a visible button was lost in the runs made for it, so the interface is unchanged;
  why the browser dropped that one is not explained.
- **For the release notes of v0.403.0 (chain 33):** (SRF-MISSINGDATAPROBE-1) An image of a remote that is refused because it is
  not scanned yet is downloaded and scanned, so a later pull passes or is refused on a verdict. (GAP-50) A token request counts
  for who signs in and not for the address, and a push of an image with very many layers no longer meets the limit of publishes.
  (GAP-39) A listener can admit client certificates by their DNS names and refuse the ones their CA has revoked. (GAP-22a) Conan
  and conda packages that hold one file under two names can be uploaded and downloaded. (GAP-51a) One unreadable package in an
  Alpine or OpenWrt index no longer takes the whole directory. (GAP-18b) A Go remote that requires the checksum database no
  longer answers the go command with a stored version the database has not verified. (SRF-RPMREPODATA-1) An RPM remote serves
  below `repodata/` only what the upstream's `repomd.xml` names or what Quader has read. (SRF-GEMUNREAD-1) A gem a remote could
  not read is a version like any other, so a block of it also refuses the stored file. (SRF-MATCHCANON-1) An advisory that lists
  a version in another spelling than the stored one, such as `1.0` for `1.0.0` in Maven, now matches it. After the upgrade every
  ecosystem is evaluated once more at its next sync, so findings, and the blocks a policy sets for them, can appear for stored
  versions.
- **To know, since v0.403.0 (chain 33), of client certificates; nothing to decide:** nothing changes where none of the new keys
  is set (`client_dns_names`, `client_crl_file`; in the chart `tls.clientCA.dnsNames` and `crlSecretName`, and the like for an
  endpoint). The chart has one alert more, `QuaderTLSRevocationListStale`.
- **Seen on the way with chain 33:** no screen changed. Not run by the builders: a real go client under `require`, a real Conan
  client with such a package, a company's real revocation list, a second RPM client, and the journeys against a cluster, which
  CI runs after the push; the push started the end-to-end legs of npm, Debian, NuGet and the Bastion once, since their journeys
  changed, and all four passed.
- **For the release notes of v0.403.1 (chain 34):** (GAP-51c) One unreadable package in an RPM upstream's metadata no longer
  takes the whole repository, and lists written with other namespace prefixes are read. (SRF-PUBCANON-1) A rule or a request for
  a pub version written with a leading zero applies to the version the registry lists. (SRF-PUBYAML-1) The pubspec of a Dart
  package is read as the YAML reader of the current Dart SDK reads it, and a pubspec with line separators or repeated blank
  lines is listed as its archive says. (SRF-TFLOGINCLOSED-1, SRF-NPMSTART-1) `terraform login` and `tofu login` work on an
  installation without anonymous access, and an endpoint offers a browser login only where it takes the login's token.
  (SRF-CONANLOGIN-1) A CI job logs a Conan client in with the token of its CI identity, and switching npm's legacy login off
  leaves Conan's login on. (GAP-21a) An Alpine package no longer reads as checked when there are no advisories for the release
  its directory names. (GAP-21c) A remote checks an RPM its upstream's metadata do not list yet, and an Alpine package whose
  index names no origin, before a client gets a byte.
- **To know, since v0.403.1 (chain 34), of browser logins; nothing to decide:** a further endpoint with the default credentials
  starts no browser login, since it would refuse the login's token. Its operator lets it take personal access tokens that are
  not bound to the endpoint first (`auth.token_types`, `auth.bound_tokens_only`).
- **Seen on the way with chain 34:** two screens changed, a sentence for an Alpine version without a release and a paragraph of
  the Conan setup guide. Not run by the builders: the real clients of Terraform, OpenTofu and npm for the logins, and `dart pub`
  against Quader. The journey of the projects passed in the push.
- **For the release notes of v0.404.0 (chain 35):** (GAP-90) An archive of many files is checked for malware instead of being
  held for their number; `malware.scanner.max_files` sets the bound. (GAP-90, its addendum) A malware scan whose scanner process
  goes away is listed as failed after the last attempt, instead of being repeated without end. (SRF-SCANZIPUNREAD-1) The files
  of a zip that uses zip64, has bytes before it or states another count than its directory holds are each checked for malware.
  (GAP-14) A generic remote takes the file its upstream put in the place of a stored one, and serves a signed file at the first
  download where only verified artifacts are allowed. (SRF-GEMLOCAL-1) A local RubyGems repository takes a build per Ruby of a
  gem, each at its content address. (GAP-13) A virtual Ansible repository shows the documentation of the member the version
  comes from, a remote's documentation of a version goes with its archive, and Galaxy's `PATCH` of a collection answers 202 with
  a completed task. (GAP-18a) A Hugging Face remote answers a renamed model's or dataset's former name with a redirect to the
  current one.
- **To know, since v0.404.0 (chain 35), of the malware check; nothing to decide:** after the upgrade every file that is held as
  not checkable is scanned again once. ClamAV keeps the connection of a check for `malware.scanner.scan_timeout` and a minute
  (`ReadTimeout` in `clamd.conf`, written by the chart and the Compose setup). One migration, 00369.
- **To know, since v0.404.0 (chain 35), of generic remotes; nothing to decide:** the advanced setting "Follow files the upstream
  changes" is on, for repositories that exist as well. A share link to a stored file ends when the upstream has replaced that
  file.
- **Seen on the way with chain 35:** the switch and the settings of a generic remote, its Cache section, a row of the audit log
  and the malware sentence that names the bound changed. Not run by the builders: the restart of ClamAV's container under
  Kubernetes. `e2e (vuln)`, `e2e (huggingface)` and `e2e (ansible)` passed on the push.
- **For the release notes of v0.405.0 (chain 36):** (GAP-21b) Remotes of openSUSE are checked against openSUSE's advisories, and
  an RPM of a release without advisories no longer reads as checked. (GAP-98) The page of a Debian version names the scripts the
  package runs as root and shows their text. (SRF-COMMITTAGORDER-1) An image's page lists the images a tag names first, and
  those only a commit tag names behind "Commit tags". (SRF-NPMOLD-1) An npm package that names a folder twice or is a plain tar
  can be published. (SRF-LOGUPSTREAM-1) The configuration key `log.upstream.enabled` is gone; a component's level quiets its
  upstream log. (SRF-LOGINNAMES-1) `npm login` replaces a token that has run out, `npm logout` removes its line, a mistyped
  registry address is told on the approval page before a token is stored, and a login says of a repository only what its token
  may see. (SRF-SHATAGS-1) An image's tags of the form `sha-<hex>` are listed as commit tags, after the named tags.
  (SRF-SCANZIPLOCAL-1) Every stored or deflated file of an artifact that is a zip is checked for malware on its own.
- **To know, since v0.405.0 (chain 36); nothing to decide:** a configuration that sets `log.upstream.enabled` stops the start
  until the line is deleted; his does not name it. Every stored Debian file is read once more in the background. While the
  replicas are replaced one after the other, a malware check that a new worker sends to an old scanner can count as failed,
  until both are new (read in the code, not run). The administration's **Scan everything again** applies the new reading of zips
  to what is stored. One migration, 00370.
- **Seen on the way with chain 36:** the page of a Debian version, the page of an image with the tab Upstream, the approval page
  of the command-line login, the cleanup lists of an image, and the sentences on an RPM without a release changed. Not run by
  the builders: an end-to-end set for openSUSE and for the logins, and the client Yarn for the logins.
- **For the release notes of v0.406.0 (chain 37):** (GAP-99) The documentation of an Ansible module shows the options it takes
  over from other collections, and names the collection. (SRF-EXPIREDARCHIVE-1) A remote RPM or Debian repository of an archive
  that no longer changes can accept signatures of keys that have expired since; the setting is off by default.
  (SRF-WHOAMISHARED-1) A client that asks a Bastion who it is signed in as gets its own name. (SRF-SCANZIPNESTED-1) Every file
  of a zip inside an image layer, an archive or another zip is checked for malware on its own. (SRF-SIGSTOREP384-1) A genuine
  Sigstore signature by a P-384 or P-521 key is no longer called invalid. (SRF-APKREMOTERATIO-1) A remote reads the index of an
  Alpine repository however well it compresses. (SRF-APKFILLINFO-1) An Alpine remote keeps of a package an upload would refuse
  for its size only what names the file.
- **To know, since v0.406.0 (chain 37); nothing to decide:** the reindex builds the documentation of every stored Ansible
  collection once more, by itself. A stored malware verdict is replaced at the artifact's next scan; the administration's **Scan
  everything again** applies the new reading at once. One migration, 00371.
- **Seen on the way with chain 37:** the page of an Ansible module, a Bastion's page of a collection, the settings and the
  connection test of RPM and Debian remotes, and the words at a signature whose key Quader does not read changed. The builders'
  reports name no end-to-end run.
- **For the release notes of v0.407.0 (chain 38):** (SRF-RANGEWAIT-1) A remote answers a request for a part of a file, and a
  second client, while the file still arrives. (GAP-4a) A Bastion signs every record it serves from and does not install without
  a signing key; its metrics can ask for a token. (GAP-73a) Maven repositories of every class answer `archetype-catalog.xml`
  with the archetypes the caller can fetch. (SRF-ANSIBLELEFTOVER-1) A remote Ansible repository no longer lists a collection or
  role whose archive left its cache.
- **To know, with v0.407.0 (chain 38):** an operator of a Bastion creates the Secret with the signing key and names it before
  the chart is upgraded; his installation has it. One migration, 00372, which fills nothing.
- **Seen on the way with chain 38:** no screen changed its form. The list of a remote Ansible repository leaves out what has no
  archive, and the setup guide of Maven names the catalogue in its troubleshooting. Not run by the builders: the end-to-end sets
  `bastion` and `oci`, and real clients for the arriving files and for Ansible.
- **For the release notes of v0.407.0 (chain 39):** (SRF-REREAD-1) A file a remote stored but could not read is read again after
  an upgrade, so its version fills and can be promoted. (GAP-37) An import checks a package document before it decodes it and
  goes on with the other packages. A picture that a busy server could not decode in time is answered with "try again". A Dart
  remote no longer refuses a listing as nested too deeply when it only holds many entries. (GAP-7) Once a registration lists its
  networks, a Bastion that calls from any other address is no longer counted as a deployment, and use of a deleted Bastion's
  token shows in the audit log. (GAP-10) A download link needs the token it was made with, so the installation's keys alone make
  none. A NAT64 prefix of any length of RFC 6052 is held to the address policy. (GAP-36) A signed R package with files its
  signature does not cover reads "Not verified: files without a signature". A CRAN remote lists to a reader who may not fetch
  new packages only what it stores. (GAP-41) A Debian remote's rules hold a package file whose name is spelled with other
  capitals.
- **To know, with v0.407.0 (chain 39); nothing to decide:** the first start after the upgrade reads the marked files of the
  remotes once more, in the background and without a request to an upstream. The interface of a Bastion is version 34: upgrade
  the main installation first, then its Bastions. One migration, 00373. Download links handed out before the upgrade stop
  working.
- **Seen on the way with chain 39:** no screen changed its form. One sentence of the dialog that cuts a picture changed, the
  count of deployments on a Bastion's card follows the listed networks, and the signatures of a package version and the banner
  of a signature gate have words for files a signature leaves out. Not run by the builders: real clients, the second read on a
  running installation, and the end-to-end set `bastion`.
- **For the release notes of v0.408.0 (chain 40):** (GAP-35) A remote for VS Code extensions trusts only the signing keys and
  hosts it was given, and its connection test shows the registry's key. Single extensions can pass the minimum release age.
  (GAP-74) A Debian mirror keeps the files a desktop and Ubuntu's command-not-found ask for, so their updates work while the
  upstream is away. (GAP-12) After a failover or a restore a download never leads to a file that is missing from the object
  store. (GAP-67a) Every search finds a name that is misspelled by a letter. (SRF-DEBNAMEFORM-1) A Debian remote's rules decide
  a package file whose name does not say its package, an archive that keeps its packages below `dists/` works through a remote,
  and a version leaves the list with its cached file. (SIGHT) A package, a malware find or a signature finding of a remote whose
  name a local repository claims is no longer shown to whoever does not manage the remote; a filter of the finds never tells of
  a file its caller may not see; and who may deploy only part of a repository finds its own entries in the trash below a path.
- **To know, with v0.408.0 (chain 40); nothing to decide:** one migration, 00374. `quader admin post-restore` may switch the
  download links off, and an administrator switches them on again. A registry of VS Code extensions whose files stand on another
  host needs that host among the remote's further hosts. An instance auditor who does not manage a remote no longer sees the
  malware finds of names a local repository claims.
- **Seen on the way with chain 40:** the form, the settings and the connection test of a remote for VS Code extensions changed,
  and similar names stand in the search field, on the results page, in the audit log's search and in the fields for a person or
  a group. The bundle SIGHT changes answers of the server, and no screen. Not run by the builders: real clients, and the
  end-to-end sets `vsx` and `deb`.
- **For the release notes of v0.408.1 (chain 41):** (SRF-GOFILESGATE-1) A Go remote that requires the checksum database hands
  out no stored version it has not verified, on any address. (SRF-SCANBROKENINNER-1) A broken archive inside an artifact no
  longer makes the whole artifact "Not checkable". (SRF-RPMEPOCHCACHED-1) A package fetched first through a new RPM remote keeps
  its epoch, so it is listed once and judged by its true version. (SRF-RSASIZES-1) A cosign or Sigstore signature by an Ed25519
  key, or by an RSA key of an unusual size, is trusted once its key is a trust anchor. (SRF-FAILEDOVERINFECTED-1) A file with
  malware stays refused when a later check fails or cannot read it, and its page says so. (SRF-TFLOGINSTALE-1) `terraform login`
  and `tofu login` work again when the stored token has run out or the browser's session has ended. (SRF-COPYFINDINGS-1) A
  version copied out of a remote keeps its public findings when its name is claimed.
- **To know, with v0.408.1 (chain 41); nothing to decide:** one migration, 00375. A copy and the files address can answer a new
  code, `go_not_verified`. `terraform init` with a token that has run out, at a repository that is not public, finds no registry
  at the host instead of a `401`. Copies whose findings a claim had ended show them again once their name is evaluated.
- **Seen on the way with chain 41:** one sentence is new on the file's page, in the details of the malware mark and in an opened
  find of Security audit; the copy dialog names one refusal more; and the setup guide of a Terraform repository has one row more
  in its table of errors. The state of the copy dialog has no render of its own; its builder's pictures were looked at. Not run
  by the builders: real clients, and the changed case of the end-to-end set `vuln`.
- **For the release notes of v0.409.0 (chain 42):** (SRF-DEBVALIDUNTIL-1) A Debian remote of an archive can serve releases past
  their `Valid-Until`, with the signature still checked. (SRF-ZIPDESCRIPTOR-1) A zip package whose headers disagree about how a
  file is stored or how long it is gets refused instead of stored. (SRF-VIRTUALCACHE502-1) A virtual repository serves a file
  from its next member when the first one cannot check the copy it holds. (SRF-BLOCKDELAY-1, SRF-BLOCKMARKERLOST-1) A caller
  blocked after too many refused requests stays blocked on every replica when Valkey fails while the block is set. (GAP-6) A
  partial download and a download link take a stored copy that was checked, when there is one, and a large copy out of a remote
  counts toward the download limits of who started it.
- **To know, with v0.409.0 (chain 42); nothing to decide:** no migration. A mirror with an expired release notes the suite as
  `release_expired` and goes on, where its first pass failed as a whole; the status of the mirror says it in a sentence with
  chain 85 (SRF-DEBMIRRORNOTE-1).
- **Seen on the way with chain 42:** the connection test of a Debian remote states the release's date and offers the setting;
  its settings have one checkbox and one warning more; and the sentence of a virtual repository whose member's release has
  expired names the setting. The other packages change no screen. Not run by the builders: real clients.
- **For the release notes of v0.409.1 (chain 43):** (SRF-WORKERCOPYHOST-1) A large copy, move or restore also runs where the
  worker is a replica of its own, as the Helm chart sets it up. (GAP-24, GAP-25) Files nested deeper than three levels inside an
  artifact, and more kinds of archives and compressed files, are checked for malware. (GAP-15) An Alpine package whose files do
  not match its own list is refused, and new upstream keys of an Alpine remote take effect at the next request.
  (SRF-GOCOPYLOOKUP-1) A copied Go module version that no checksum database verified says so, and copying it again brings the
  verification. (GAP-67b) Every search finds a name in which two letters are swapped or a short word is misspelled.
- **To know, with v0.409.1 (chain 43); nothing to decide:** one migration, 00376, which installs the extension `fuzzystrmatch`
  of PostgreSQL's contrib; a database server that does not offer it stops the upgrade there. An artifact can newly read "could
  not be checked" at its next scan (section 4).
- **Seen on the way with chain 43:** the copy dialog has a note under a version, in the preview and in the report; and the mark
  "Similar name" stands at every kind of suggestion. GAP-24, GAP-25, GAP-15 and SRF-WORKERCOPYHOST-1 change no screen. Not run
  by the builders: real clients.
- **For the release notes of chain 44:** (SRF-ARRIVINGHOLD-1) The files one caller downloads through remote repositories count,
  with its uploads, toward its share of a replica's temporary storage. (GAP-33) An endpoint can serve the identity provider's
  user sync alone; the details of an issued CI token say how many requests the audit log holds; a new Terraform or OpenTofu
  remote lists only the hosts its registry's answers name. (SRF-FILESWALKON-1) A virtual repository's files address serves a
  file from its next member when the first one holds it back. (GAP-9) An open tab no longer keeps a person who has left signed
  in; the local administrator is off unless the configuration turns it on; a security key that may exist twice raises an alert;
  and groups that a removed login provider gave during the upgrade go once the old pods are gone. (SRF-GATECLASSIFYAPI-1) The
  signature gate's preview no longer counts signature files and attachments as unsigned artifacts.
- **To know, with chain 44's release; nothing to decide:** one migration, 00377. An endpoint with `surface: [api]` no longer
  serves the user sync; add `scim`. A configuration written by hand that uses the local administrator needs
  `auth.break_glass.enabled: true` beside its password file; the chart sets it where the Secret is named. A download through a
  remote can answer `503` with `Retry-After` when its caller is beyond its share of the temporary storage.
- **Seen on the way with chain 44:** the details of an issued CI token, the surface list of an endpoint and the further hosts of
  a new Terraform remote changed; and the authentication settings lost a notice that can no longer appear. SRF-ARRIVINGHOLD-1,
  SRF-FILESWALKON-1 and SRF-GATECLASSIFYAPI-1 change no screen. Not run by the builders: real clients.
- **For the release notes of chain 45:** (GAP-65) A reference in an Ansible module's documentation to a name no module can have
  is shown as text. (SRF-GOCOPYRECORD-1) A copied Go module version counts as verified only by the checksum database that
  verified it. (SRF-APICOPYUPSTREAM-1) A copy or a restore that first has to ask an upstream works from the web interface and
  the management API. (SRF-SCANMEMPEAK-1) The malware scanner's container has the memory its scans may need, and the chart
  refuses more scans at a time than its limit holds. (GAP-26) NumPy and Keras files and the chat template of a GGUF file are
  checked for code that runs when the model is used. (GAP-3) After a restore npm tags, npm deprecations and NuGet's unlisted
  versions are as they were last set. (SRF-COPYFETCHSIDE-1) A copy that could not fetch a file from its source remote says why,
  whose failure it was and whether copying again can help.
- **To know, with chain 45's release; nothing to decide:** one migration, 00378. The chart's default of
  `malwareScannerClamav.resources.limits.memory` is 1536Mi, and an installation that sets a limit its slots do not fit does not
  render; the message names the least that does. A copy, a move or a restore on the management API can answer `202` with a job
  where it answered at once. A copy's message and a version's result carry `fetch` where a fetch failed, and
  `helm_provenance_unavailable` is a conflict.
- **Seen on the way with chain 45:** the trash can's row shows a restore job's result, the copy dialog says why a version's file
  could not be fetched, the marks and details of a model file and the malware settings have words for the new finds, and the
  list "See also" of an Ansible module shows a name no module can have as text; the other packages change no screen. Not run by
  the builders: real clients.
- **For the release notes of chain 46:** (SRF-FIRSTCLIENTPACE-1) A slow first download through a remote repository no longer
  slows the fetch for everyone else. (GAP-17) A remote's module installs again when the address its upstream gave has ended, and
  a Terraform remote's keys for module sources can be limited to the buckets and repositories they may read. (GAP-27) A model
  packed in an archive is checked like one that lies open. (SRF-PYPICOPYSIDE-1) A PyPI release that is not copied because its
  project page could not be renewed says why, whose failure it was and whether copying again can help.
- **To know, with chain 46's release; nothing to decide:** no migration. A remote's document has three members more,
  `ssh.allowedRepositories`, `s3.allowedBuckets` and `gcs.allowedBuckets` under `sources`, and the Terraform provider knows
  them. `pypi_page_stale` answers `409`. The binary has the dependency `github.com/pjbgf/sha1cd`.
- **Seen on the way with chain 46:** the Upstream details of a Terraform remote have the three lists, the sentence under a key
  that must be typed again changed on every form that shares it, and the copy dialog has the sentences of a stale PyPI page; the
  other packages change no screen. Not run by the builders: real clients.
- **For the release notes of chain 47:** (GAP-61) One broken platform build of a gem can be withdrawn alone, and the connection
  test of rubygems.org asks its index host too. (SRF-FETCHSLOTSHARE-1) One caller's downloads through a remote repository no
  longer keep everyone else's waiting. (GAP-29) An advisory too long to be held whole still blocks the package it names, and a
  sync whose worker died says so. (GAP-19) A NuGet search shows a package by the newest version the person may read, and
  advisories follow claimed names and withdrawals. (SRF-CUTREJOIN-1) A download through a remote that was cut can be asked again
  at once.
- **To know, with chain 47's release; nothing to decide:** it is chain 46's release too. No migration. The configuration has one
  key more, `proxy.max_caller_fetch_percent`. The error code `rubygems_yank_platform` is gone, and a sync's failure can be
  `worker_lost`. The connection test has the stage `index` and two reasons more, `rubygems_index_host_unreadable` and
  `foreign_host_denied`.
- **Seen on the way with chain 47:** the connection test of a RubyGems remote has the stage **Index**, and a gem's version page
  names its yanked platforms; the other packages change no screen. Not run by the builders: real clients, but for npm, whose
  end-to-end set passed with SRF-FETCHSLOTSHARE-1.
- **For the release notes of chain 48:** (GAP-16) A full disk on a malware scanner shows as a full disk instead of failed scans,
  and one scanner that refuses new virus signatures no longer keeps them from the others. (GAP-59) A gem pushed to a repository
  can be installed through its virtual repository at once. (GAP-30) A blocked image is refused on every way that hands out its
  manifest, stored images are analysed again when a library that reads them changes, and a Debian remote and a Debian package
  say when the release of their suites ends. (GAP-46) One caller's downloads can no longer take every request slot of an
  endpoint. (SRF-STAGEDNOLENGTH-1) Downloads through a remote whose upstream does not announce file sizes are no longer refused
  when many run at once. (GAP-44) A search in an upstream goes on when one of its folders did not answer, and names that folder.
- **To know, with chain 48's release; nothing to decide:** two migrations, 00379 and 00380. The format contract is at
  version 38. No new configuration key. A lookup's answer has `failedIndexes`, the index state of a Debian remote answers its
  suites in `upstream` where it answered `422`, a Debian version has `distributionReleases`, and a malware scanner's readiness
  has the reason `disk`. The version of the tool `grype` names four libraries and a revision; the screens show Grype and Syft
  alone.
- **Seen on the way with chain 48:** the malware scanning's settings name why a scanner rests, a Debian remote's settings have
  the list **Indexes**, a Debian version's package details have a row for the end of life of its suites, and the tab Upstream of
  RPM and Alpine remotes has the notice and the field; the other packages change no screen. No render key shows GAP-16's new
  states until chain 86 (SRF-RENDERKEYS-1). Not run by the builders: real clients.
- **For the release notes of chain 49:** (GAP-45) A replica that has run out of memory room restarts instead of refusing every
  request until somebody notices. (GAP-62) A mirror slows down before it uses up its upstream's rate limit, an extension's page
  and its web resources load faster, and `ovsx` can list an extension's versions. (GAP-77) An endpoint's rule can list a crate's
  version with its build metadata, and a RustSec advisory names its own licence. (GAP-34) A shared link stops working on a
  Bastion as soon as the person who made it loses access. (GAP-5) A version downloaded only through a Bastion is no longer
  cleaned up because the Bastion crashed before it reported. (GAP-68) The page of a Helm chart in an OCI repository shows which
  charts build on it. (GAP-58) Unfinished uploads of Conan packages go to the trash can by themselves, a cleanup rule can keep
  only the newest revisions of each version, and a copy out of a remote brings the metadata files along. (GAP-63) A person who
  may read one package of a virtual repository gets its NuGet symbol file or its Alpine package there. (SRF-CATSLOW-1) Slow
  reads with one Bastion's token no longer take the memory the other callers of the main installation need.
- **To know, with chain 49's release; nothing to decide:** four migrations, 00381 to 00384. The interface between the main
  installation and a Bastion is at version 36, so both are updated together. The format contract is at version 39 (ADR-933). No
  new configuration key. `/healthz` names `memory.heap_gate` when a replica has had no memory for requests for five minutes;
  `/readyz` is unchanged. The package filter `dependsOn` takes `format=oci`, and a Bastion's usage report carries `stream` and
  `sequence`. A cleanup rule takes `keepNewestRevisions`, for `conan` alone, and an entry of the trash can has the cause
  `unfinished`. A refusal for the share of one Bastion is counted under the reason `work_share`.
- **Seen on the way with chain 49:** a Helm chart's page in an OCI repository has the section **Used by**, a cleanup run names a
  Bastion's lost count as a reason, the licence line of a RustSec advisory has another text, the form and the page of a cleanup
  rule know Conan's revisions, the trash can has one more cause and the copy dialog one more note; the other packages change no
  screen. No render key shows the cleanup run's reason, the licence line, the cause and the note until chain 86
  (SRF-RENDERKEYS-1). Not run by the builders: real clients.
- **For the release notes of chain 50:** (GAP-42) A Bastion shows when a version was last checked for vulnerabilities, and its
  documentation search takes no more memory than its setting allows. (GAP-75) A crate fetched from a registry shows its
  description, licence and README, and a Composer version its README however large its archive is. (GAP-2) A Debian remote still
  refuses an older upstream release after a restore without its caches. (GAP-46) A Docker Hub remote without an account starts
  with an hourly limit for callers who are not signed in. (GAP-100) The page of an Ansible role shows its licence, its minimum
  Ansible version, its platforms and its entry points. (SRF-READERDEADLINE-1) A Conda package that takes too long to read is
  refused with a sentence that says so. (SRF-MEMBERPROBEWAIT-1) A change of a repository's settings is answered within seconds
  while a remote member's upstream is silent. (SRF-GEMSBUILDTRIGGER-1) Editing a repository's description no longer rebuilds
  package indexes. (SRF-ANCHOREXPIRY-1) The list of trust anchors warns of an anchor only once all its keys or certificates have
  expired. (SRF-FLUSHORDER-1) A replica that stops no longer loses the download counts and the last activity it was just
  writing.
- **To know, with chain 50's release; nothing to decide:** four migrations, 00385 to 00388. The interface between the main
  installation and a Bastion stays at version 36, and the format contract at 39. The Bastion's chart has one new value,
  `config.bastion.gui.docs_index_max_bytes` (128 MiB), and one new alert, `QuaderBastionDocsIndexCut`. The refusal `409
  shadowing_unconfirmed` carries `uncheckedLate`. A Debian remote without a stored release answers an older one with `502
  deb_release_invalid`. A preset of an upstream can carry a ceiling for callers who are not signed in (ADR-934). A replica whose
  counts the database does not take before it stops logs a warning with `not written before the stop`.
- **Seen on the way with chain 50:** the confirmation of a settings change has one more sentence, a virtual Debian repository's
  reason has another text, the trust anchors' column **Expires** follows the whole set, a long option name in the Ansible
  documentation no longer stands over its type, and an Ansible role's page has more facts and a tab **Documentation**; GAP-75
  changes what the pages of a crate and a Composer version show, and the form of a Docker Hub remote without an account holds
  the value 380. The other packages change no screen. The new state of the confirmation is shown by `make ui-states` alone; no
  key shows a crate a remote fetched or that starting value of 380 until chain 86 (SRF-RENDERKEYS-1). Not run by the builders:
  real clients.
- **For the release notes of chain 51:** (GAP-28) A signature past the end date its signer set reads as expired and no longer
  passes a repository that serves only verified artifacts; a private Sigstore trust root that contradicts the public one is
  refused when it is saved, and a project holds at most 32 trust anchors. (GAP-31) An RPM remote's settings list its folders
  with their revision and why an update was refused, the client setup says when a remote's metadata rests on TLS alone, and the
  connection test of a mirror's top folder can be tried at one of its folders. (GAP-40) A status badge shows what a visitor of
  its own address sees, and its snippet names only a Bastion whose web interface is on. (GAP-78) The setup of an Alpine
  repository names the directories its packages stand in, a version shows what differs between its architectures, and a `noarch`
  package of an OpenWrt feed is recorded as `noarch`. (GAP-57) A signed RPM or Debian index read through a Bastion comes with
  its own signature, and Mix shows why a request was refused; upgrade the main installation and its Bastions together.
  (SRF-REPOSAVELOCK-1) A save or a deletion of a repository that is being written to says so instead of blaming the database.
  (SRF-IDEMPOTENTLOCKWAIT-1) A repeated create that waited for another change no longer says that the first request is still
  running.
- **To know, with chain 51's release; nothing to decide:** three migrations, 00389 to 00391. The interface between the main
  installation and a Bastion is at version 37, so both are upgraded together. The format contract stays at 39, with two
  additions (ADR-935, ADR-936). No new configuration key. New codes: `503 repository_busy` with `Retry-After` and `409
  anchor_limit_reached`. A signature's `trust` has the state `expired`, a repository's Bastions carry `webInterface`, the index
  state of an RPM remote answers its folders in `upstream` where it answered `422`, and a format's descriptor has `folderProbe`.
  Trust anchors declared in the Helm values are held to the new check of a trust root too.
- **Seen on the way with chain 51:** the tab **Signatures** of a version has the state "expired", the sentence of a refused
  artifact names the end date as a second cause, an RPM remote's settings have the list **Indexes**, its connection test offers
  **Try a folder**, its client setup can begin with a comment, a refused save of a repository's settings has a sentence of its
  own, and the setup and the details of an Alpine package name folders and architectures; the other packages change no screen.
  No render key shows that sentence, nor the panel **Badge** of a repository whose Bastion shows no pages until chain 86
  (SRF-RENDERKEYS-1). Not run by the builders: real clients, among them dnf, apt and Mix through a Bastion. OpenWrt's
  `packages.adb.asc` is
  [no further pair for a Bastion](decisions.md#2026-12-30--what-the-decision-pipeline-decided-rows-that-need-no-package)
  (SRF-APKADBPAIR-1).
- **For the release notes of chain 52:** (SRF-DEBFLOORURL-1) A Debian remote whose upstream address is changed takes the
  releases of the new address, also when they are older than the last one of the address before; within one address an older
  release is refused as before. (SRF-LOCKWAITWORDS-1, SRF-TIMEOUTSENTENCES-1) A change that waited too long for another one says
  so instead of blaming the database, and seven states of the installation have a sentence of their own in the browser.
  (SRF-SHADOWTOKENRETRY-1) A change that puts local packages in front of a remote's asks once about each name.
  (SRF-CANCELCAUSECIRCUIT-1) A request that Quader itself ended no longer counts as a failure of a remote's upstream.
  (SRF-FLUSHORDER-2) A replica that is being stopped keeps counting its downloads against the download limits until it stops.
  (SRF-FEEDLOOKBACK-1) An audit event carries the time at which its change took effect, and a Bastion reads it right after the
  commit. (GAP-94) A wait for the index of a Debian, RPM or Alpine repository answers at once with the reason when the index
  cannot be built. (GAP-81, GAP-82, GAP-83) The pages on what Quader does not cover name each gap once, and only what is still
  open; accepted limits of a Bastion, the Terraform provider, storage and permissions stand in the rules they limit.
- **To know, with chain 52's release; nothing to decide:** one migration, 00392. The interface between the main installation and
  a Bastion stays at version 37, and the format contract at 39, with one addition (ADR-937). No new configuration key. One new
  code, `503 change_in_progress` with `Retry-After` and the member `waitedFor`; `503 repository_busy` is answered for more
  waits, and `503 database_timeout` for fewer. The value of `confirmShadowing` and of the provider's `confirm_shadowing` has a
  new form.
- **Seen on the way with chain 52:** the seven sentences are the only change of a screen. The one for a database Quader cannot
  reach is on the screen `repositories-unavailable`; no render key shows the other six until chain 86 (SRF-RENDERKEYS-1). The
  builder rendered all seven by hand in both languages. Not run by the builders: real clients, among them apt against a remote
  whose address changed.
- **For the release notes of chain 53:** (GAP-93) A NuGet symbol package is served only when its symbol files belong to an
  assembly of its package. (GAP-97) The dialog of a file's links shows how many there are and loads them page by page. (GAP-92b)
  A package archive whose file headers can be read in two ways is refused, and an R package with extension headers too.
  (GAP-92a) A package archive whose link leads out of the package through another of its links is refused. (GAP-84, GAP-85,
  GAP-86) The accepted limits of scanning, signatures, remote curation, the web interface, the audit log, the chart and seven
  formats stand in the rules they limit.
- **To know, with chain 53's release; nothing to decide:** one migration, 00393, no new configuration key and no new code. The
  API's list of a file's or a repository's links takes `limit` and `cursor`, and a file's list gives the total. The interface
  between the main installation and a Bastion stays at version 37, and the format contract at 39. The metric
  `quader_nuget_symbol_index_failures_total` has the new reason `no_assembly`, the text of `cran_invalid_package` names the
  extension headers, and two descriptions of the API document say more exactly what they describe.
- **Seen on the way with chain 53:** the dialog **Share by link** is the only screen that changes. Not run by the builders: the
  end-to-end set of NuGet, which the push starts.
- **For the release notes of chain 54:** (GAP-56) A change of an RPM repository's folder depth is saved at once, and the
  packages move to their new folders afterwards. (GAP-32) Terraform notices when a password was replaced outside it, clears what
  the code leaves out, and marks what it imported; the theme's page says that a pipeline manages it. (SRF-KEYGENLOCK-1) Other
  changes of a repository no longer wait while its next signing key is generated. (GAP-87, GAP-88, GAP-89) The accepted limits
  of fifteen formats stand in the rules they limit.
- **To know, with chain 54's release; nothing to decide:** one migration, 00394, no new configuration key and no new code. In
  the API a secret of a remote takes and returns a `version`, the answer of `GET` and `PUT /api/v1/system/theme` names the
  pipeline to those who may read the settings, and an answer to a request that marks carries the header `Quader-Managed-By`. The
  interface between the main installation and a Bastion stays at version 37, and the format contract at 39.
- **Seen on the way with chain 54:** the section **Theme** of the general settings is the only screen that changes. No package
  adds a case with a client; the end-to-end sets of the formats whose files changed may start with the push.
- **For the release notes of chain 55:** (GAP-1a) A repository whose settings were tightened after a backup stays closed after a
  restore until an administrator has looked at it, and an upstream key taken out since stays out. (GAP-76) A version a remote
  RPM repository fetched shows its summary, its dependencies and its changes. (GAP-69) The members of a large project can be
  searched, and the filter of the file search finds a repository as it is typed.
- **To know, with chain 55's release; nothing to decide:** one migration, 00395, no new configuration key and no new code. In
  the API the list of a project's members takes `q`, `limit` and `cursor` and answers page by page, and an owner of a package or
  of a reserved name carries `id`, `displayName` and `avatarUrl`; for a package they are `null` to whoever is not told the
  project's people. The Terraform provider reads every page of that list. The interface between the main installation and a
  Bastion stays at version 37, and the format contract at 39.
- **In the jobs and the gate with chain 55; nothing to decide:** in seven jobs that gate a release every step has a time bound
  and the job's covers their sum (SRF-LINTBOUND-1, Q-ARCH-64480), which the first run after the push shows on the runners; the
  gate of a landing stops at its start when the pinned Terraform CLI is missing (SRF-GATETERRAFORM-1, Q-ARCH-64490). He can
  reverse each.
- **Seen on the way with chain 55:** the drawer of the file search, a package's owners and **Jobs** change, and the version page
  of a remote RPM repository fills. No package adds a case with a client; the end-to-end sets of the formats whose files changed
  may start with the push.
- **For the release notes of chain 56:** (GAP-11) A replaced secret key of an object store signs the next requests at once, a
  restore ends when the database accepts its connection and then answers nothing, and the platform check judges only the
  lifecycle rules that reach a connection's blobs or journal. (GAP-1b) A restore keeps a person external whom a group had made
  external, and keeps a tightened visibility setting. (GAP-11b) An alert tells when the newest base backup of PostgreSQL is
  older than the declared recovery window, and another when nothing tells its age. (GAP-72b) The page of a Helm chart leads to
  the images it uses and shows their vulnerability grade and malware scan. (GAP-70) An image is found by any of its tags, and a
  signature check that failed says so.
- **To know, with chain 56's release; nothing to decide:** no migration, no new configuration key and no new code, and one new
  chart value, `metrics.prometheusRule.baseBackupTimestamp`. In the API `GET
  /api/v1/packages/{packageId}/versions/{version}/images` is new, the list of a package's versions by content takes `q`, the
  state of a signature can be `check_failed`, and the changelog of a collection names its `repository`. The interface between
  the main installation and a Bastion stays at version 37, and the format contract at 39 with one more optional interface.
- **Seen on the way with chain 56:** the block **Images** of a chart, the tags of an image, the signatures of a version and the
  changelog of a collection change. No package adds a case with a client; the end-to-end sets of the formats whose files changed
  may start with the push. The alerts on base backups are tested as rules on given series, not beside a real backup tool.
- **For the release notes of chain 57:** (bundle CLAIMS) The vulnerability check of a stored file reads only the claims that can
  cover its name, a restore replays each claim without reading all of them, giving up many automatic claims is one step, and a
  restore that replays a change again leaves an object that is already narrower as it is. (GAP-91) A changed name claim checks
  the Debian and Alpine packages it covers for vulnerabilities again. (GAP-55) A connection test against a very large Alpine
  index can no longer use up a server's memory. (GAP-66) The projects can be filtered by visibility, and a change of a folder's
  properties says how much it reaches.
- **To know, with chain 57's release; nothing to decide:** one migration, 00396, an index, no new configuration key and no new
  code. In the API `GET …/properties/reach` counts a recursive change of properties and `GET …/property-sets/available` lists
  the sets a repository can choose, both new; the list of the projects takes `visibility`, and the effective read of a name
  carries `ownerIdentities`. A connection test's stage can end with the reason `server_busy`. The interface between the main
  installation and a Bastion stays at version 37, and the format contract at 39 with one more member of a connection test's
  answer.
- **Seen on the way with chain 57:** the start page, the editor of a folder's properties, the property sets of a repository, a
  package's owners and the words of a connection test change. No package adds a case with a client; the end-to-end sets of the
  formats whose files changed may start with the push. That a connection test is refused by the real memory guard was read, not
  run over HTTP.
- **For the release notes of chain 58:** (GAP-52) Clients of Alpine and Composer repositories no longer download an unchanged
  index again because another replica answers. (GAP-73b) A generic remote offers the Flutter SDK's downloads with one click, and
  its setup has the line that points the SDK at it. (GAP-72a) The page of an image or a model lists the files in a layer that is
  an uncompressed tar archive.
- **To know, with chain 58's release; nothing to decide:** one migration, 00397, the table `document_stamps`, no new
  configuration key and no new code. In the API `GET /api/v1/packages/{packageId}/versions/{version}/layers/{layerDigest}/files`
  is new, and the generic format has the preset `flutter-sdk`. The interface between the main installation and a Bastion stays
  at version 37, and the format contract at 39. In the pipeline only the job `web` saves the npm cache (SRF-NODESETUPHANG-1).
  How fast that cache arrives is decided by the runners and the service that holds it; the workflows only no longer wait for it.
- **Seen on the way with chain 58:** the creation form of a generic remote, the list **Upstream registries**, the setup of such
  a remote and the tab **Files** of an image change. The case of Composer in its end-to-end set changed and was not run before
  the landing: the set runs with the push or in the nightly. No Flutter SDK ran against Quader, so that it sends no token was
  not seen in a run. What only the runners show, first with the run of this push: that a job goes on when the bound of the
  restore ends that step, that the restore ends by itself once it has given up, and that the job `web` saves the entry the other
  jobs then find.
- **For the release notes of chain 59:** (bundle CONDA) The connection test of a Conda channel says when its packages lie on a
  host the repository may not reach; uploads of builds to a large Conda package, and large Conda indexes sent compressed, can no
  longer use up a server's memory unseen; the log says how many records of an upstream's index a built classic index left out.
  (GAP-20a) A first upload of an Alpine package or a crate is checked against public names nobody has fetched yet. (GAP-71a) The
  page of a mirror says which versions it left out and why. (GAP-71b) An upload is offered only on a host that takes it, a NuGet
  name kept from its upstream shows the versions held, and a name deleted at Hugging Face no longer keeps its last commit from
  the cleanup rules.
- **To know, with chain 59's release; nothing to decide:** one migration, 00398, the table `mirror_skipped`, no new
  configuration key. In the API `GET …/mirror/skipped` lists the versions a mirror left out, the mirror's status carries
  `versionsSkipped`, `GET /api/v1/formats` carries `screenUpload`, and a lookup's `note` can be `guardedPart`. A connection
  test's stage can end with `conda_shard_index_unreadable`, `conda_host_not_allowed` or `conda_shard_absent`. The interface
  between the main installation and a Bastion stays at version 37, and the format contract at 39 with one more optional
  interface and a few members.
- **Seen on the way with chain 59:** the connection test of a Conda remote, the status of a mirror, the page of a Maven version,
  the pages that offer an upload and the lookup of a guarded name change. No package adds a case with a client; the end-to-end
  sets of the formats whose files changed may start with the push. Not seen in a run: a real Conda channel in the new stage, a
  real mirror pass that filled the list, two real endpoints, and what Hugging Face itself answers for a deleted name (the tests
  use stand-ins).
- **For the release notes of chain 60:** (SRF-FORMATCACHE-1) What a server keeps of CRAN and Conda package lists has a memory
  budget of its own, `cache.reading_bytes`, and an api pod gets a memory limit of 2Gi by default. (GAP-4b) A Bastion checks a
  part of a stored Hugging Face file before it hands it on. (GAP-43a, the first change) The RateLimit field of a refused NuGet
  or Ansible Galaxy request names no longer a wait than its `Retry-After`. (GAP-79a) An administrator sets one contact address,
  and Quader names it to the public registries that ask for one.
- **To know, with chain 60's release; nothing to decide:** no migration. One new configuration key, `cache.reading_bytes`, 128
  MiB by default; the api pod's default memory limit is 2Gi, in the chart's small profile too, and a values file whose limit is
  too small for the caches is refused at the render. The flush of the installation's caches empties the new one too. Settings
  carry the contact address, and its change writes an audit event. The interface between the main installation and a Bastion
  stays at version 37, and the format contract at 39 with the readings a format keeps and one field of a preset.
- **Seen on the way with chain 60:** the general settings of the administration and the page of a well-known registry change;
  one walk of the render check waits for a form that stands still. No package adds a case with a client; the end-to-end sets of
  the formats whose files changed may start with the push. Not seen in a run: an api pod under the new limit on a cluster with
  large channels, a Bastion that reads a changed file from a real object store, and what Packagist does with the address.
- **For the release notes of chain 61:** (SRF-RANGESTAGED-1 with SRF-WINDOWSHARE-1) A large file from a remote can be read in
  parts and by further clients while it is still arriving. (GAP-53a with SRF-READSETVALIDATOR-1) Whoever may read only some
  packages of a Conda remote downloads its package lists again only after a change. (GAP-51b) One unreadable record in a Conda
  channel's index no longer takes the rest of the index. (SRF-GCSETTLEDRAIN-1) A garbage collection run removes every row of the
  content it deleted before it ends.
- **To know, with chain 61's release; nothing to decide:** no migration. One new configuration key,
  `proxy.staged_fills.read_window`, 256 MiB by default, and one new metric, `quader_remote_staged_window_readers_total`. The
  indexes built for virtual Conda repositories and for Conda remotes with rules are written once more. The interface between the
  main installation and a Bastion stays at version 37, and the format contract at 39 with the read set of a caller, which a
  format can put into the key of what it keeps.
- **Seen on the way with chain 61:** no screen changes. No package adds a case with a client; the end-to-end sets of the formats
  whose files changed may start with the push. Not seen in a run: a file of many gigabytes read by several clients from the
  window on a cluster, a filtered index of a channel of conda-forge's size kept on a replica, and a change of the key ring's
  active key with clients that hold such an index.
- **For the release notes of chain 62:** (SRF-RANGEOTHERREPLICA-1 with SRF-HOLDERPACE-1) A whole download of a large file no
  longer waits for another replica that is still fetching it. (GAP-43a, the second change, with SRF-SPELLEDMEMBER-1 and
  SRF-SPELLEDGUARD-1) `nginx` and `library/nginx` are one image through a virtual repository with a Docker Hub member.
  (SRF-ROWSNESTEDGATE-1) A search through a virtual repository follows the read permission of the virtual repositories nested in
  it. (SRF-BASTIONKEPTFOR-1, SRF-BASTIONPASSFLIGHT-1, SRF-BASTIONLABEL-1) A Bastion whose host moved to another repository lets
  the main installation decide the first read of each path, and a file it passes on makes nobody wait. (GAP-60b) A Conda version
  shows the summary, license and links of the files it still has, and more dependencies say which versions they take.
  (SRF-READINGWAITER-1) A request that waited for another one's read is no longer answered with a refusal meant for that one.
  (SRF-DEBPARSEASK-1) A Debian remote reads its package lists again only for a request that may ask the upstream.
- **To know, with chain 62's release; nothing to decide:** one migration, 00399, which adds a column for the facts of a Conda
  file. No new configuration key and no new metric: `quader_flight_lock_bypass_total` has the reason `holder_long`, and
  `quader_deb_unverified_fills_total` counts a file once, when it is stored. The interface between the main installation and a
  Bastion stays at version 37, and the format contract at 39.
- **Seen on the way with chain 62:** the preview of an exposure rule says its two warnings as sentences. No package adds a case
  with a client; the end-to-end sets of the formats whose files changed may start with the push. Not seen in a run: two replicas
  on a cluster that fetch one large file from a real upstream, a bound host that moves while clients download, and the migration
  on a database with many Conda packages.
- **For the release notes of chain 63:** (GAP-20b, SRF-SHADOWSUBDIR-1, SRF-SHADOWDOUBT-1) The first upload of a Conda package
  name is compared with the remotes' package lists of `noarch`, of six platforms and of the upload's own folder, also where
  nobody has fetched them yet. (SRF-APKSHADOWDIR-1, SRF-APKSHADOWDIR-2) The first upload of an Alpine package name is compared
  with the package lists of the directories the remote names, whichever directory it goes to, and a directory of one segment
  counts like any other. (SRF-SHADOWRESTORE-1) A restore from the trash is compared as an upload is. (SRF-SHADOWHELDMEMBER-1)
  After a restore of a backup an Alpine remote whose list of directories changed since stays open, and the replay reports the
  list; only a mirror that would keep a directory taken off since is disabled. (SRF-CONDANAMESOWN-1) A request that waits for
  the check's reading of a stored Conda index reads for itself when that reading fails. (GAP-80) A button, a field or a table
  keeps its distance from what stands before it, and a figure stays with its label.
- **To know, with chain 63's release; nothing to decide:** no migration, no new configuration key and no new metric. The format
  contract rises to version 40, with the index sets a format names for a first publish (ADR-945) and the remote's own settings
  in the question to it (ADR-946). The interface between the main installation and a Bastion stays at version 37. Two in-process
  caches are new, `name_index_absent` and `name_index_doubt`.
- **Seen on the way with chain 63:** the hint under **Mirror › Directories** of an Alpine remote says what the list decides. No
  package adds a case with a client; the end-to-end sets of the formats whose files changed may start with the push. Not seen in
  a run: a first upload beside a remote of a public channel or of a public Alpine mirror on a cluster.
- **For the release notes of chain 64:** (GAP-60a) A version of a Conda package can be copied, and a file or a folder moved,
  into another local Conda repository. (GAP-95) A Conda upload whose record holds an entry that does not read is refused, with
  the field named. (GAP-53b with SRF-CONDABUILTCHOICE-1) Whoever may read only some packages of a virtual Conda repository
  downloads its index again only after a change, and sees a change at the next request. (GAP-54) The same holds for the lists of
  CRAN and RubyGems repositories. A RubyGems virtual repository's built index is handed out whole only to a caller who may read
  every member it was built from.
- **To know, with chain 64's release; nothing to decide:** no migration, no new configuration key and no new metric. The format
  contract stays at version 40, with an addition: a caller's read scope seals the marks a format makes of its own (ADR-947). The
  interface between the main installation and a Bastion stays at version 37.
- **Seen on the way with chain 64:** a Conda version's page has a menu, and the copy dialog has new sentences. No package adds a
  case with a client; the end-to-end sets of the formats whose files changed may start with the push. Not seen in a run: a merge
  of a virtual repository of conda-forge's size for a caller by name on a cluster, and a copy of many versions beside a pipeline
  that uploads to the same target.
- **For the release notes of chain 65:** (SRF-BADGEEXPIRED-1) The badge of a signature that is not trusted says why, in lists,
  in a page's head, in status badges and on a Bastion: the signer is not known, the signer is blocked, or the signature has
  expired. The API says it in `untrustedReason`. (SRF-RELOADSETTLE-1) The side bar, and a section that is open when a page
  loads, stand at once instead of sliding in. (SRF-SHADOWCONFIGSETS-1) The change that enables an Alpine or Conda remote, or
  puts local packages in front of one, reads the upstream's package lists before it asks for the confirmation, with the remote's
  stored settings. A batch of repositories that is refused reports its entries up to one that would ask a remote.
  (SRF-SHADOWVIRTUALENABLE-1) Enabling a virtual repository lists the names its local repositories hold in front of a remote
  member, as creating it does.
- **To know, with chain 65's release; nothing to decide:** no migration, no new configuration key and no new metric. The format
  contract stays at version 40 and the interface between the main installation and a Bastion at version 37. The revision of a
  Bastion's catalogue rises to 9, so each Bastion builds its catalogue once more.
- **Seen on the way with chain 65:** two sentences of the confirmation dialog are new, and the badge's words. No package adds a
  case with a client; the end-to-end sets whose files changed may start with the push. The dialog stands in no screen of the
  render check; its states are drawn by `make ui-states`. Not seen in a run: a remote that is enabled beside a repository of
  several thousand names, on a cluster.
- **For the release notes of chain 66:** (SRF-INSTALLSCRIPTS-1, SRF-INSTALLSCRIPTS-6) The page of a version says what its
  package runs when it is installed or built, for PyPI, CRAN, Composer, Hex, Conan, RubyGems and Cargo. The API carries it in
  `runs`. (SRF-INSTALLSCRIPTS-2) The scripts of a package file are read at `…/versions/{version}/scripts`, for every format
  alike, and no longer in the answer of `…/contents`. A Bastion shows the scripts of the package file it holds.
  (SRF-ANCHORJOURNAL-1) A restore no longer brings back a certificate, a key or a looser restriction that was taken from a trust
  anchor after the backup. An anchor whose material does not fit an entry of the journal is refused. (SRF-REPOSAVEGATE-1) A save
  of a repository's settings and its deletion no longer wait for every open upload. A download that meets such a change says
  that Quader was busy with the repository, and is tried again.
- **To know, with chain 66's release; nothing to decide:** one migration, 00400, two tables for the scripts of package files. No
  new configuration key and no new metric. The format contract stays at version 40 and the interface between the main
  installation and a Bastion at version 37. The revision of a Bastion's catalogue rises to 10, so each Bastion builds its
  catalogue once more.
- **Seen on the way with chain 66:** the notes on the version pages and one sentence of the downloads view are new. No package
  adds a case with a client; the end-to-end sets whose files changed may start with the push. Not seen in a run: a cycle of
  waiting transactions between a batch of changes and another writer, which PostgreSQL ends and Quader runs again.
- **For the release notes of chain 67:** (SRF-SWEEPRETENTIONREAD-1) A retention you save holds for a clean-up that is running:
  for Maven's earlier snapshot builds, untagged images and the unused cache of a remote. (SRF-RECONCILEPLANLOCK-1) An update
  keeps what an administrator changes about a well-known registry while it runs. (SRF-SHADOWCONFIGSTORED-1) A configuration
  change asks a remote with its stored settings alone, and lists the names of a remote whose upstream settings it changes as not
  checked. (SRF-CLIENTCREDVERSION-1) A remote's upstream is asked only with the address and the credentials that are stored; a
  request that meets a change of them answers 503 with `Retry-After`. (SRF-SHADOWADDRESSCHANGE-1) Another upstream address of a
  remote behind local packages asks for a confirmation.
- **To know, with chain 67's release; nothing to decide:** no migration, no new configuration key and no new metric. The format
  contract stays at version 40, the interface between the main installation and a Bastion at version 37, and the revision of a
  Bastion's catalogue at 10.
- **Seen on the way with chain 67:** the confirmation dialog for the names of local packages has new sentences for a new
  address. SRF-SETTINGSREADERS-1 is a test alone. No package adds a case with a client.
- **For the release notes of chain 68:** (SRF-INSTALLSCRIPTS-3) The page of an RPM package names the scripts it runs as root and
  shows their text, at a Bastion too. (SRF-TRUSTROOTRESTORE-1) A restore no longer brings back a public Sigstore root or an npm
  registry key that was withdrawn after the backup. (SRF-DELETELATEOWNER-1) The owners of a package that is stored while its
  repository is being deleted go with the repository. (SRF-BATCHLOCKORDER-1) A request that changes or deletes several
  repositories locks all of them before the first change, in the order every other change keeps.
- **To know, with chain 68's release; nothing to decide:** one migration, 00401, no new configuration key. The format contract
  stays at version 40, the interface between the main installation and a Bastion at version 37, and the revision of a Bastion's
  catalogue at 10.
- **Seen on the way with chain 68:** the two end-to-end cases of GAP-64a are built, and first shown by the OCI leg of the push
  and the set `alerts` of the next nightly. No other package adds a case with a client.
- **For the release notes of chain 69:** (SRF-SHADOWOLDEVIDENCE-1) Another upstream address of a Helm, CRAN, Debian, RPM, Alpine
  or Conda remote drops the package index that was stored from the address before; a request in that moment answers 503 once.
  (SRF-THROTTLEREPEAT-1) A build that keeps sending a wrong or expired token no longer locks out the others behind its address:
  a rejected token counts once per replica and minute. (SRF-INDEXFORMREFUSED-1) A Conda or an Alpine remote reads a folder's
  other package list where its upstream refuses one with 403.
- **To know, with chain 69's release; nothing to decide:** no migration, no new configuration key and no new metric. The format
  contract stays at version 40 and gains one type (ADR-951), the interface between the main installation and a Bastion stays at
  version 37, and the revision of a Bastion's catalogue at 10.
- **Seen on the way with chain 69:** no package adds a case with a client. That an invalidation reaches the search of a Conda
  remote through the database is shown by two unit tests, a half each, and by no test as a whole.
- **For the release notes of chain 70:** (SRF-PANIC-1) A defect in one item's work of a background job ends that item alone, and
  the others go on. (SRF-CLEANLOCK-1) The end of a cleanup run, the start of the next one and the stop of all runs no longer
  wait for each other. (SRF-STAGEDPACE-1) A slow first client no longer holds up the fetch of a large remote file within the
  read window. (SRF-DEBBUILDMEM-1, SRF-RPMBUILDSTREAM-1) The index of a large Debian repository and the metadata of a large RPM
  folder are built in batches and written to the replica's temporary storage. (SRF-SPARSECHECK-1) An archive that holds a tar
  with a very large sparse file can be checked for malware again, and what lies behind that file is checked too.
  (SRF-OLDJOBLIB-1) A model saved with an old version of joblib is no longer called malicious when it only names its array files
  beside it. (SRF-CLEANFAILED-1) A file found clean stays downloadable when one later malware check of it ends without a result.
  (SRF-NPZMEMBER-1) A zip of array files is checked file by file when one file in it is no array. (SRF-CONDALOOKUP-1) The search
  of a Conda remote finds the packages of a platform that has no shard index beside others that have one.
  (SRF-REFUSEDFOLDERNOTE-1) A search of a Conda or an Alpine remote no longer asks at every call for the folders its upstream
  refuses or does not have.
- **To know, with chain 70's release; nothing to decide:** one migration, 00402, and no new configuration key. The format
  contract stays at version 40 and gains four methods (ADR-951), the interface between the main installation and a Bastion at
  version 37, and the revision of a Bastion's catalogue at 10. A comment of the chart's values and the page of the Helm values
  say what the temporary storage of a worker holds during a build.
- **Seen on the way with chain 70:** no package adds a case with a client. The web has no sentence of its own for the class
  `internal_error` of a CI issuer's key refresh; it goes with the next change of the screens' words. The day until a clean
  file's next check was not lived through in a test, and no large repository was built on a cluster.
- **For the release notes of chain 71:** (SRF-MEMBERADDEDFEED-1) A member added to a virtual repository reaches every Bastion at
  its next poll. (SRF-CONFIGSHAPEFEED-1) A rollout that narrows whom the default endpoint answers reaches every Bastion at its
  start and at its end. (SRF-SPOOLRESERVE-1) A Bastion no longer cuts a large download on its way because its temporary storage
  is full. (SRF-CONDAMERGEPACE-1) A Conda index made for a caller who may read only some packages is made at a bounded pace, and
  a platform's folder that shows the caller nothing answers `404`. (SRF-VALIDATORRULE-1) Such a Conda index and such a CRAN
  package list are named and dated by the packages they list. (SRF-RENDITIONWEIGHT-1) A kept package list counts with the memory
  it takes, and the setting of that cache says how large one list may be. (SRF-AGENTHISTORY-1) A conversation with the assistant
  goes on after a message in which it asked for more tools than one turn runs. (SRF-AGENTHELD-1) A question that makes the
  assistant read very much is answered from what it read so far. (SRF-JOBWAKE-1) A background job that starts at the moment a
  change asks for it no longer misses that change. (SRF-AUDITCOPIED-1) The audits of npm, pub, Composer, NuGet and Hex name the
  advisories of versions copied from an upstream, also under a name the repository claims.
- **To know, with chain 71's release; nothing to decide:** no migration, no new configuration key and no new metric. The format
  contract stays at version 40 and gains one method (ADR-952), the interface between the main installation and a Bastion stays
  at version 37, and the revision of a Bastion's catalogue at 10. One new audit event, `endpoint.access.changed`, and two new
  details of `repository.updated`, `membersAdded` and `anotherAddress`. The descriptions of `bastion.cache.spool_max_bytes` and
  `cache.rendition_bytes` are fuller; their defaults stay.
- **Seen on the way with chain 71:** no package adds a case with a client, so no real client of the five audit formats has read
  the new answers. That a changed address of a remote reaches a Bastion is shown by two tests, a half each, and by no test as a
  whole.
- **For the release notes of chain 72:** (SRF-IMAGENPMRETRY-1) A release is not lost when the download of one npm package breaks
  off. (SRF-AVATARTESTCLOCK-1) A new picture is no longer refused as "server busy" while the server has room for it. (openSUSE's
  key) The key openSUSE no longer renews for Leap 15.6's Backports stays with the openSUSE preset. (SRF-BUILDKITPIN-1) Every
  image is built by one pinned version of BuildKit. (SRF-DOCSIMAGESCAN-1) Every published image is scanned for known
  vulnerabilities before the release. (SRF-SCOUTTOKEN-1) The jobs that only read images sign in with a token that cannot
  publish. (SRF-RPMHEADERREAL-1) An RPM package whose header repeats an entry unchanged, or carries a long script, uploads and
  is described. (SRF-RPMREVISIONBACK-1) An RPM remote says when its upstream went back to older metadata. (SRF-RPMDESCRIBE-1)
  The page of an RPM version shows a long list of requirements or provides by its kinds. (SRF-FINDBEFOREBOUND-1) Malware found
  in a file makes the artifact infected whatever ends the check after it. (SRF-SPLITATTEMPT-1) A malware check goes on where its
  read was cut. (SRF-LOADERBACKFAIL-1) A malware scanner whose ClamAV lost its signature database says so, checks nothing
  meanwhile and gets back to it by itself. (SRF-VIRTEXCLUDETERM-1) A virtual repository's lists and searches follow its own
  include and exclude patterns. (SRF-SPELLEDCLAIM-1) A claim or a pin rule on either name of an official image holds for a
  Docker Hub member under both. (SRF-NPMLOOKUPINCLUDE-1) npm's checksum lookup finds a stored version in a repository with an
  include pattern. (The job queue) A request that waits behind another job says of that job what holds.
- **To know, with chain 72's release; nothing to decide:** one migration, 00403, two columns of the table of the RPM remotes'
  folders. One new metric, `quader_rpm_index_rollbacks_total`, and no new configuration key. The format contract stays at
  version 40, the interface between the main installation and a Bastion at version 37. New in the API: `rpm.wentBack` in the
  answer of a repository's index, a `decidedBy` of its own for a member in the explanation of a path, and `requiresTotal`,
  `requiresKinds`, `providesTotal` and `providesKinds` in the metadata of an RPM version. The stored Conda lists of virtual
  repositories are of build version 5 and are built once more.
- **Seen on the way with chain 72:** no package adds a case with a client. The three counters of a Debian remote name the
  repository in a label without the bound the other formats use; read in the code, not shown.
- **For the release notes of chain 73:** (SRF-BOUNDSENTENCE-1) A download refused at a limit of Quader's names the limit and
  says who can raise it. (SRF-CATWORDING-1) Browsing an upstream names the limit that an answer crossed.
  (SRF-BASTIONREPLICACOUNT-1) The page of the Bastions counts the replicas that run now. (SRF-BASTIONSTATESHOWN-1) A Bastion's
  card says whether its replicas share their limits, blocks and cache, and which replica is silent or out of step.
  (SRF-BASTIONFORWARD-1) An APT source whose index lies at the repository's root works through a Bastion; the main installation
  answers a Bastion only what a Bastion sends, and counts what it refuses by the reason. (SRF-RETRYSPENT-1) A change that lost
  to other changes on every attempt is answered as one to send again. (SRF-GCOWNCLAIMS-1) Garbage collection finishes the
  content another run left. (SRF-CHECKSUMREADAUDIT-1) An upload by checksum records the read of its source where allowed reads
  are recorded. (SRF-PATCHNULLLIMIT-1) A remote's largest file size that is taken away stays away. (SRF-METAREADCONTENT-1) Every
  stored file a format serves is decided as a download and passes the malware gate and the download limits.
- **To know, with chain 73's release; nothing to decide:** one migration, 00404, four columns: when a replica of a Bastion was
  first heard, said goodbye and confirmed a disable, and when a registration last changed. Two new metrics,
  `quader_bastion_refused_requests_total` and `quader_db_retries_exhausted_total`. No new configuration key, and
  `bastions.check` is gone. The format contract is at version 41, the interface between the main installation and a Bastion at
  version 39, and both are upgraded together. The API: a registration of a Bastion says of each replica whether it runs, is
  silent or was replaced, names the replicas and deployments that are out of step, and is always answered in full (no `304`);
  the public catalogue's single document is gone from the Bastion's interface; a check there names one repository; and a limit
  that refused a download says who raises it.
- **Seen on the way with chain 73:** no package adds a case with a client. That an APT source with the directory `./` works
  through a Bastion is shown without APT itself.
- **For the release notes of chain 74:** (SRF-REPLAYAGAIN-1) After a restore a remote whose address was changed and changed back
  since the backup stays open. (SRF-BACKUPWITNESS-1) A restore says whether the revocation journal records the chosen backup,
  and names newer ones. (SRF-RECOVERABLEPOINT-1) An alert warns when the oldest point PostgreSQL can be recovered to moves
  inside the declared recovery window. (SRF-REFILLLIMIT-1) A lost file that is fetched again answers a used-up download limit
  with `429`. (SRF-STAGEDDEADLINE-1) A download over HTTP/2 is no longer cut because the server had nothing to write for a
  while. (SRF-FILESRULENAME-1) An endpoint with exposure rules names no member of a virtual repository. (SRF-CRANSHADOWBIN-1) A
  first upload of an R package is compared with every package list the CRAN remote stores. (SRF-ROWSINTX-1) A Composer document
  and a CRAN index list each version once. (SRF-CONDACOPYSHARDS-1) A copy of many Conda packages writes each package list once,
  right before it commits. (SRF-COPYLOCKORDER-1) A copy, a move, a restore or a permanent removal of several packages takes
  their locks first, in one order. (SRF-NPMALLOWSCRIPTS-1) No package of the web interface's build runs a script while it is
  installed. (SRF-WEBAUDIT-1) The web interface is built with updated packages.
- **To know, with chain 74's release; nothing to decide:** one migration, 00405, the function by which the backup's database
  role records a completed backup. No new configuration key; `server.transfer_stall_timeout` is at least 1 s. One new value of
  the chart, `metrics.prometheusRule.firstRecoverabilityPoint`, and one new alert, `QuaderDatabaseRecoveryWindowShort`;
  `QuaderDatabaseBaseBackupUnwatched` carries the label `value`. The audit event `system.backup.completed` carries the
  manifest's SHA-256, `system.restored` what the restore found of the record and the newer backups. The format contract stays at
  version 41, with the optional hook `PackagesLocker`. The API and the interface to a Bastion do not change.
- **Seen on the way with chain 74:** no package adds a case with a client.
- **For the release notes of chain 75:** (SRF-BASTIONSIGNS-1) Quader opens a sign, with an audit event and an alert, when a
  Bastion does what no healthy Bastion does; the API lists and acknowledges it. (SRF-BASTIONHANDSHAKE503-1) A Bastion goes on
  serving when one handshake stays unanswered, and the log of a request without a free database connection says who held them.
  (SRF-TOKENCLEANUPRACE-1) The daily token cleanup keeps a technical token that gets a new secret. (SRF-PROXYFLUSHTEST-1) A
  download goes on while a delivery rule of its remote changes. (SRF-METAREADCONTENT-2) A route that serves a stored file
  answers only after a read of that file was allowed; a stored file read through a Bastion counts as a download.
  (SRF-TAGMANIFESTREAD-1) A read by a caller who may not download counts as no download, and a manifest that carries a file's
  content is refused as that file is. (SRF-MEMBERNAMES-1) On an endpoint with exposure rules no error names a member of a
  virtual repository, and an npm search links every hit in the addressed repository's project. (SRF-HELMROWS-1) A chart that a
  claim covers leaves a Helm remote's index at the next request. (SRF-CRANLISTREFILL-1, SRF-CONDALOSTINDEX-1) A first upload
  beside a CRAN or a Conda remote passes again once a lost list is fetched anew. A backup run keeps its lease when the database
  misses a heartbeat.
- **To know, with chain 75's release; nothing to decide:** one migration, 00406, the table of a Bastion's signs. No new
  configuration key and no new value of the chart; `bastion.main.unreachable_after` now covers the handshakes as well. One new
  operation of the API, `acknowledgeBastionSign`, and one new code, `sign_reopened`. One new metric, `quader_bastion_sign_open`,
  and three new alerts, `QuaderBastionForbiddenBehaviour`, `QuaderBastionSuspicious` and `QuaderBastionAttackPassing`, the last
  two for signs that come with later packages. New audit events tell when a sign opens, goes on and closes. The format contract
  stays at version 41 and the interface to a Bastion at version 39.
- **Seen on the way with chain 75:** no package adds a case with a client.
- **For the release notes of chain 76:** (SRF-BASTIONSIGNCARD-1) The card of a Bastion shows its signs, and an administrator
  acknowledges them there. (SRF-VIRTKEYSLATE-1, SRF-DEBNOKEYSTATE-1) A signing key withdrawn while an index is built signs
  nothing more, and a failed rebuild shows on every index. (SRF-APKSTALEROWS-1) After a change of its upstream keys an Alpine
  remote fetches a package only by an index the new keys verify. (SRF-OCITAGSLINK-1) A page of an image's tags links to a next
  page only if the caller finds a tag there. (SRF-APKVERSIONTEXT-1) A list of packages carries a short description.
  (SRF-TXEOFRETRY-1) A failing object store or a damaged stored file is no longer answered as an unavailable database.
  (SRF-FILLREADSTX-1, SRF-FILLWINDOW-1) What a remote records of a fetched file is what the stored document of its upstream
  says, a yank that arrives meanwhile included. (SRF-PUBENTRIES-1) A pub package may hold 65,536 files. (SRF-LONGTEXT-1) A
  package with a very long text in its metadata is stored. (SRF-CHECKSUMNAME-1, SRF-MAVENPREFIX-1) A file with the longest
  possible name has its checksum files. (SRF-LONGNAME-1) A package with a very long name is found where it is used.
  (SRF-LINKNEEDSREAD-1) A link to a file works only while its creator may also download it. (SRF-REQUESTFETCH-1) Only who may
  download a package may ask that it be allowed. (SRF-NPMATTACH-1) The package document of an npm remote carries no inline
  tarballs. (SRF-CUTNOTCOUNTED-1) An answer that a shutdown cuts off after its handler returned is counted and logged.
- **To know, with chain 76's release; nothing to decide:** one migration, 00407, the longest name of a dependency; the
  dependencies of the stored versions are read once more in the background. No new configuration key, no new value of the chart,
  no new code, metric or alert; the texts of the three alerts on a Bastion's signs name its card. In the API the filters `name`,
  `namespace` and `dependsOn` and the lookup at a remote's upstream take 1,024 bytes, and the description in a list of packages
  is cut at 500 characters. The format contract stays at version 41, with what a hook reads of a stored document
  (`DocumentRead`, `RemoteContext.PassesThrough`), and the interface to a Bastion at version 39.
- **Seen on the way with chain 76:** no package adds a case with a client.
- **For the release notes of chain 91:** (SRF-PRIORITYSWITCH-1) Making a repository a priority member lists the packages whose
  versions of a remote repository it would hide, and asks. (SRF-RECONCILEHOOKS-1) An upgrade that changes an RPM or RubyGems
  preset builds the virtual repositories that list it again. (SRF-FINDINGRACE-1) A finding detected again while its version is
  deleted ends with the version. (SRF-FORMATSKEYS-1) `GET /api/v1/formats` names the settings of a well-known upstream; their
  values have a read of their own. (SRF-PASSTHROUGH-1, SRF-PASSTHROUGH-2) Remotes for CRAN, pub, Hex, RubyGems, Conda, Conan and
  VS Code extensions can serve files without keeping a copy. (SRF-DIRECTLEAVE-1) A request that fetches from an upstream on its
  own ends when its client has gone. (SRF-JOBTRIGGER-1, SRF-NAMESREST-1) The list of jobs, and the downloads of the top bar.
  (SRF-HANDOVERROOM-1) A Bastion reads a file from the object store only for a caller whose byte budget has room. (CLOSE-NOW9) A
  refused package pattern of a repository exposed whole names no path as the way. (SRF-TRASHFILETIME-1) A file of a deleted
  model or Conan package is named in the trash can, the audit log and the search by what it belongs to and its time.
  (CLOSE-NOW10) The audit log names who signed out; a connection test through an outbound proxy counts Quader's own lookup of
  the target once; a Terraform provider's page says that providers are not checked for vulnerabilities. (SRF-CATALOGUEFAILED-1,
  SRF-CATALOGUELISTREAD-1) A package whose page cannot be brought up to date on a Bastion is shown without what failed, for at
  most an hour as it was, and then not at all; the Bastion's card names it with the reason. (SRF-RUNNOWWAITING-1) **Run now**
  starts a scheduled task whose job waits for its next attempt. (SRF-INDEXBUILDAGAIN-1) An index build waits for a full or
  missing object store and goes on by itself. (SRF-FULLSTOREMISS-1) A new download from a remote repository still reaches its
  client while the object store is full, or becomes unavailable in the middle of a large file. (SRF-CANCELKEPT-1) A job somebody
  cancelled ends cancelled also when its run fails before it hears of it. (SRF-RELATIVETIME-1) A relative time is true of the
  date beside it: calendar days up to 13, then whole weeks, months and years with their number. (SRF-GLOBALCLAIMDELETE-1,
  SRF-SHADOWNAMES-1) Claims of names, and the shadowing check of virtual repositories. (SRF-POPULATERULES-1) Remote repositories
  that fill their cache on deploy. (SRF-HEXAPPNAME-1) The application name of a Hex release is one word in every snippet.
  (SRF-SHADOWAUDIT-1) The audit of a change of a repository. (SRF-FINDINGRACE-2, SRF-RESOLVESTALE-1, SRF-FETCHEDMARK-1) The
  findings of a stored version. (SRF-TOKENREFUSAL-1) The sign-in through an identity provider. (SRF-VIRTUALFILTER-1,
  SRF-WITHHELDNAME-1, SRF-LISTCACHEHEADER-1) The lists of packages and versions, and the lists of pub and CRAN.
  (SRF-PROVIDERDOCTEXT-1, SRF-ISSUANCEVIEW-1, SRF-MALSWITCHREAD-1) The documentation of Terraform providers, CI trusts, and the
  malware check's settings. (SRF-OCITAGCHILDREN-1, SRF-OLLAMATEXTS-1, SRF-HFCOMMITSIZE-1) The tags of images, the texts of
  Ollama models, and the commits of Hugging Face repositories.
- **To know, with chain 91's release; nothing to decide:** one migration, 00446, which keeps with a unit of a Bastion's public
  catalogue what failed in its last render; every Bastion's catalogue is rendered once again after the upgrade.
  `quader_bastion_catalogue_failed_units_total` has the label `reason`, and the label `outcome` of `quader_jobs_completed_total`
  the value `waited`, for a job that waits for the object store. The alert `QuaderBastionCatalogueFailing` says what the Bastion
  shows meanwhile. No configuration key is new or gone. The format contract stays at version 48, and the interface of the
  Bastion is at version 43, since its catalogue says what a package's page lacks for now.
- **Seen on the way with chain 91:** no package adds a case with a client.
- **For the release notes of chain 90:** (SRF-OWNFILEBLOCK-1) A version copied from a remote keeps its public findings and
  blocks when a file of your own joins it. (SRF-TSAOFF-1) A download that passed by a signature's timestamp is judged again when
  its timestamping authority is switched off, removed or changed, and the trust of every signature is computed once more after
  the upgrade. (SRF-MEMBERTRUST-2) Every signature of a file signed several times is shown with the trust of each project that
  reaches it. (SRF-GRADESCANSLOW-1) The time it takes to read the grades of an image grows with the number of its tags and no
  faster. (SRF-LEADREMOVED-2) The findings of a version stay for as long as the version is stored. (SRF-RESTOREOWNER-1) A
  version in the trash can is restored and removed for good only by the owners of its package or who manages the repository.
  (SRF-SERVEDTHROUGH-1) A package's page names a virtual repository only where a client gets this copy through it.
  (SRF-COMPOSERHASHVER-1) The delivery rules decide a Composer remote's archive by its version under `/files/` and through a
  virtual repository too. The main installation warns about a Bastion that takes clearly more than its limits allow, and its
  card says what helps. (SRF-HELMPROVREQUIRE-1) A Helm remote that requires checksums serves and copies provenance files.
  (SRF-HEADREFUSEDFILE-1) A `HEAD` of a file that is not stored is answered where the upstream takes no `HEAD`.
  (SRF-PUBADVISORYRANGE-1) A pub client learns of every change to a package's advisories within the hour. (SRF-MAVENENTRIES-1) A
  JAR of up to 200,000 entries shows the Java it needs. (SRF-LATEACCOUNT-1) An account younger than the backup that was disabled
  or marked external stays disabled after a restore. (SRF-BLOCKREASON-1, SRF-ANCHORNOTE-1) The reason of a signer's block and
  the notes of the signature settings are shown to internal accounts. (SRF-FILEWHY-1) The page of a file that a claim keeps from
  every client of a remote says so to who manages the remote. (SRF-V2FEEDBIG-1) A NuGet v2 package with a very long feed has its
  version list in a remote repository. (SRF-V2SHADOWPAGE-1) A first publish under the name of a NuGet v2 package with a very
  long first page says that the upstream has it. (SRF-V2FRESHPIN-1) A version a NuGet v2 upstream has just published is found
  through a remote while the feed is held. (SRF-V2LATESTFLAGS-1) NuGet v2 flags. (SRF-RPMSCRIPTFLAGS-1) The page of an RPM
  package says when rpm changes a scriptlet before it runs it. (SRF-BASTIONSCRIPTLABEL-1) A Bastion names the file whose scripts
  it shows. (SRF-CATALOGUETOTAL-1) A worker's memory limit counts the builder of the Bastions' catalogues; the default is
  1792Mi, and the chart refuses a limit that is too low. An alert names a Bastion whose catalogue keeps failing.
  (SRF-BASTIONRULELATE-1) A changed delivery rule reaches a Bastion's pages with the next run of the builder.
  (SRF-PUBLICSETFIRST-1) Bastion catalogue. (SRF-RPMVIRTRULES-1) A virtual RPM repository's list follows a change of a remote
  member's delivery rules at once. (SRF-VIRTSHARED-1) A virtual RPM repository whose members are too large together says which
  members and what each adds. (SRF-RPMVIRTREMOTE-1, SRF-RPMNOLIST-1) A virtual RPM repository lists no package whose path a
  client cannot ask for, and names the member that stops a folder. (SRF-GEMEMPTYINFO-1) The compact index of a RubyGems
  repository agrees on a gem that is no longer served. (SRF-SIGNEDINBURST-1) A signed-in restore of 1,000 NuGet packages through
  a Bastion passes twice in a row. (SRF-HOURLYBUILDS-1, SRF-MAINHOURS-1) The hourly request figures of the built-in profiles are
  what their rate admits in an hour, and an anonymous restore of 1,000 packages passes; Restricted has Anonymous's three request
  figures. (SRF-EDGEDEFAULT-1) `edgeLimit.requestsPerSecond` of the Bastion's chart is 5,000 by default. (SRF-FILLPAYER-1) A
  download started through a Bastion and broken off is counted to the caller that started it. (SRF-COPYDEPLOY-1,
  SRF-COPYCONFIRM-1) A version copied out of a remote repository needs the right to deploy alone in Cargo, Go, npm, NuGet, pub
  and PyPI; changing its marks takes the right to manage the repository. (SRF-DETACHHOOKS-1) Deleting a member builds the index
  of each virtual repository it stood in at once. (SRF-SHADOWCHECKAUDIT-1) The audit names the upload or the change for which
  the shadowing check had an index fetched. (SRF-HASHFOLDERS-1) The files of Hugging Face, OCI and Ollama repositories name a
  commit by its branches, tags or date and a manifest by its tags and platform. (SRF-CARDOVERMARK-1) A details card stands
  beside its mark where the window has no room for it under or above. (SRF-COPYTAGLINK-1) An image or model tag that a copy
  moves goes with its version when it is deleted. (SRF-KEYTEXT-3) A CI project with an ID of up to 1,024 bytes owns the packages
  it publishes, a signer with a key identifier of up to 2,048 bytes can be blocked, and a cached Debian file with unusual names
  in its control data is described. (SRF-HEXPMKEY-1) The preset of hex.pm has its signing key as soon as it is switched on.
  (SRF-DELEGATIONAUDIT-1) CI delegations. (SRF-PROJECTTIME-1) Where a repository accepts chosen trust anchors, a project's
  timestamping authority counts for the project's own anchors only. (SRF-TRUSTORDER-1) A change of trust anchors while the
  signatures are judged again leaves each waiting signature its place. (SRF-TRUSTROWKEPT-1) A signature's verdict at an
  attachment. (SRF-TRASHCOMMITNAME-1) A deleted commit of a model is named by its time in the trash can and by the word Commit
  in the audit log. (SRF-FILETAGNAMES-1) The files browser. (SRF-PLACEBACK-1) A finished download makes room for the caller's
  next one at once. (SRF-PROVWITHDRAWN-1) A chart its upstream no longer lists is copied out of a Helm remote with its
  signature, or the copy says that it is not known. (SRF-SIGNINGFACTS-1) The facts of the signing identity in use and of a key
  request stand in one column. (SRF-EDITORNAME-1, SRF-TRIAGENAMES-1) The settings of the installation, and triage.
  (SRF-REPLAYSTART-1, SRF-REPLAYACTOR-1) The start after a restore. (CLOSE-NOW3) An upload to a full object store is answered
  `507` and listed under **Settings › Storage**; a replica that starts while the store is full waits for room. The card of a
  Bastion shows when it asks about credentials nobody issued or calls from an address that is not listed, and when somebody
  searches for repositories or tries credentials through it; an unlisted address is added with one click.
  `QuaderBastionCallersPooled` fires only where a Bastion's registration lists no address.
- **To know, with chain 90's release; nothing to decide:** twelve migrations: 00434 keeps with a version whether a copy out of a
  remote gave it files, 00435 removes the computed trust of the signatures, which is computed again in the background, and keeps
  with it the timestamping authorities it rests on, 00436 drops the table `vuln_name_left` and the column `read_anew_at`, which
  nothing reads any more, 00437 keeps with an RPM package that rpm changes a scriptlet before it runs it, 00438 keeps with a
  folder of a virtual RPM repository the inputs of a refused build, 00439 raises the request figures of a Bastion's two built-in
  profiles, 00440 raises those of Anonymous, Restricted, Standard and Technical, but for Restricted's rate, which falls to
  Anonymous's, 00441 bounds the repository of a CI identity, 00442 bounds the sort key of a version, 00443 bounds the value and
  the issuer of a signer's block, 00444 keeps a row for every cached Debian file, and 00445 keeps the order in which the trust
  of the signatures is computed again. Until the trust is computed again the badges show none, and a download through a
  repository that serves only verified artifacts waits. The signs of a Bastion have six new rules, `over_limits`,
  `over_throughput`, `checks_refused`, `address`, `names_walked` and `credentials_tried`; the label `egress` of
  `quader_bastion_forwarded_requests_total` has the value `none` where a registration lists no address, by which
  `QuaderBastionCallersPooled` fires; and the read of a file has the member `notServed`. No configuration key is new or gone. A
  worker's default memory limit is 1792Mi, and the chart refuses one below what its queues need, 1685Mi with the default slots.
  One alert is new, `QuaderBastionCatalogueFailing`, and each Bastion's catalogue is built once anew. The format contract is at
  version 48, since the time of a package's advisories is no longer asked of the host (47) and a file's name is asked with the
  caller's own decision (48), and the interface of the Bastion stays at version 42.
- **Seen on the way with chain 90:** no package adds a case with a client.
- **For the release notes of chain 89:** (SRF-LINEBOUNDS-1, SRF-CONANBOTHSIDES-1, SRF-COMPOSERBOTHSIDES-1) A remote reads what
  another Quader serves of Cargo, Hex, OCI, RubyGems, CRAN, Ansible, Conan and Composer, up to the same size.
  (SRF-HFTREEPAGES-1) The file list of a very large Hugging Face commit is answered in pages. (SRF-DEBEXPIREDOFF-1) A Debian
  remote that stops accepting expired releases no longer serves the stored ones past their date. (SRF-PRESETKEYHOOK-1) A key an
  upgrade drops from a well-known Debian repository no longer counts for the stored releases. (SRF-ANSROLEORIGIN-1) An Ansible
  remote of another Quader fetches roles without an entry among the further hosts. (SRF-APKDIRSETTING-1, SRF-APKUNKNOWNTREE-1)
  An Alpine remote names the directories of its tree in a setting of its own, and the connection test offers the ones it finds.
  (SRF-APKNAMEDDIRS-1) The first upload of an Alpine package is compared with the package lists of its own architecture too.
  (SRF-TRUSTRELEASEEVENT-1, SRF-ANCHORSHIPPED-1) The audit log names what an upgrade changes in the trust anchors a release
  ships. (SRF-TRUSTREFRESHRETRY-1) After a restore the refresh of the public Sigstore root and of npm's keys is asked for every
  hour until it ends the hold. (SRF-MEMBERTRUST-1) A repository that is listed in a virtual repository or moved into a project
  has its signatures judged with that project's trust anchors at once. (SRF-KEYTEXT-2) A text that is too long for the database
  is refused with a sentence that names it. (SRF-PUBLISHERKEY-1) A signature with a long publisher statement is recorded.
  (SRF-KEYPLACE-1) The creation of an Alpine or Hex repository no longer holds up the creation of others. (SRF-COPYSHADOWSAY-1)
  A copy, an upload and a restore say when a package stands in front of a remote repository's, and how to undo it.
  (SRF-COPYFETCHDETAILS-1) A copy whose fetch failed leads to the download with its stages. (SRF-PATHWORDS-1) A refused path
  names the rule it breaks. (SRF-AUTOCLAIMREMOVE-1) The names a first publish claimed are listed in the repository's settings
  and can be removed there. (SRF-CONANHASHNAMES-1, SRF-CONANCOPYTITLE-1) The folders of a Conan repository are named by time and
  settings, not by a hash. (SRF-RPMSTAGE-1) The connection test of an RPM remote reads the package list, and says when it names
  another server. (SRF-APKSTAGE-1, SRF-APKSKIPPEDSHOWN-1) The connection test of an Alpine remote names an index Quader refuses,
  and says how many entries it left out. (SRF-STAGEBINARY-1) A failed connection test says that an answer is binary.
  (SRF-ENABLEOVERLAPSHOWN-1) Enabling a repository shows that one of its claims overlaps another repository's. (SRF-NAMEFOLD-1)
  A reservation and the owners of a name hold for every spelling the repository takes as the same name. (SRF-ROUTINGCURRENT-1)
  The index of a virtual Debian, RPM or Conda repository is built by the claims and settings stored when its build runs.
  (SRF-BADGELOOK-1) The status badges have the usual shape of a badge, in darker colours. (SRF-NOPACKAGES-1) An image in which
  the vulnerability scan found no packages has no grade and says so. (SRF-SCANREASON-1) An image whose vulnerability scan failed
  says the reason in words. (SRF-IMAGEWITHHELD-1, SRF-SCANFAILSHOWN-1) The layers and manifests of an image's tag that waits for
  a decision are shown only to who decides. (SRF-DEBARCHIVECHOICE-1) The old releases of Debian and Ubuntu are choices for a
  Debian remote. (SRF-DEBFAILNAME-1) A virtual Debian repository whose build stops at a member says which member.
  (SRF-DEBHELDNAMECHECK-1, SRF-RPMSHADOWLEFTOUT-1) The first upload of a package needs the permission to manage also where a
  Debian remote holds one of that name, or Quader leaves one of that name out of an RPM remote's list. (SRF-RAR5EMBED-1,
  SRF-RARMARKER-1) Malware scanning: what the scanner reads. (SRF-CONTACTORDER-1) The versions a Bastion's replicas run are
  named in one order, the newest first.
- **To know, with chain 89's release; nothing to decide:** migration 00431 makes the unique index of the signatures again over
  the digest of the publisher statement, 00432 gives every owned name of six formats the key of its spellings, and 00433 adds
  the names an RPM parse leaves out. One setting of an Alpine remote is new, the directories of the tree, and two presets of a
  Debian remote. The API has one more state of an image's grade, `no_packages`. No configuration key is new or gone, and no
  value of the chart. The format contract stays at version 46 and the interface of the Bastion at version 42.
- **Seen on the way with chain 89:** no package adds a case with a client.
- **For the release notes of chain 88:** (SRF-PGFLOOR-1) Quader needs PostgreSQL 18 and refuses to start on an older server.
  (SRF-ROLLOUTSCANNER-1) A worker's memory limit has room for the model checks of a scanner's rollout; the chart refuses a limit
  that is too low and names the smallest that fits. (SRF-TOKENTYPESEMPTY-1, SRF-CHARTDURATIONKEY-1) The chart refuses an
  endpoint without a token type and names the setting whose duration it cannot read. (SRF-ADDRSTORED-1) A file's origin is shown
  to every reader only where it was a well-known public registry asked without an account. (SRF-ADDRREVALIDATE-1,
  SRF-ABSENTASKTIME-1, SRF-GONEVOIDED-1) After a change of its address or its credential a remote asks its upstream again.
  (SRF-SIGHINTSAME-1) A Sigstore signature is verified by the key that made it, whichever key its hint names.
  (SRF-ATTACHEDIMAGE-1, SRF-SUBJECTIMAGESIG-1) What is attached to an image is told by its content, and a remote fetches the
  signatures of every image. (SRF-ROCKYEPOCH-1, SRF-ALMAMODULES-1, SRF-BUGFIXRECORDS-1) The advisories of Rocky Linux and
  AlmaLinux are matched against more packages, AlmaLinux's modules among them, and a bug-fix record without a CVE is no longer
  reported. (SRF-RATIOSLACK-1) An archive may unpack to 100 times its size and 64 MiB, in every format. (SRF-BAKUI-1) The list
  of stored backups says which are signed. (SRF-LONGTITLE-1) A very long name no longer fills the page. (SRF-SHOWNTEXTMARKS-1) A
  character that turns the reading order of a text stands as a sign. (SRF-PACEWAITSHOWN-1, SRF-BUSYTEXT-1, SRF-CIRCUITREASON-1)
  A download says what it waits for, and a wait for its turn costs it no attempt. (SRF-SETTINGSWAITS-1) A change that waits for
  another one says what is being changed. (SRF-ENDPOINTNAMES-1) An endpoint's page shows an administrator which client
  certificates it admits. (SRF-SNIPPETPART-1) A setup snippet that is a part of a file is copied, and a whole file can be
  downloaded. (SRF-V2FEEDPAGES-1) One version from a NuGet v2 upstream is fetched without reading its whole feed.
  (SRF-NUPKGSIZE-1) A NuGet package whose headers disagree about a file is refused. (SRF-SCHEMEWORDS-1) A signature that was not
  checked says why. (SRF-NOFACTS-1, SRF-ROLESPECSREFUSEDSHOWN-1) The page of a version says when Quader could not read its file.
  (SRF-SIMILARTABS-1, SRF-ANSDOCSEARCHWORDS-1) The search marks a name that only resembles the text, and finds an Ansible option
  by its words. (SRF-GEMHYPHEN-1) A RubyGems remote stores a gem whose version is written with a hyphen. OpenTelemetry is at
  1.48.0, which mends three published vulnerabilities of 1.47.0.
- **To know, with chain 88's release; nothing to decide:** four migrations: 00427 keeps with a file whether its address may be
  told, 00428 keeps with a document the address it was read from, 00429 marks the manifests whose layers were not read yet, and
  00430 keeps why an Ansible role's argument specification was refused; 00427 and 00428 make the function of the live items
  again. PostgreSQL 18 is needed. No configuration key is new or gone, and no value of the chart; the worker's memory in the
  profiles medium and large rises. One code is new, `upstream_pause`, and the event of a changed trust anchor has the member
  `narrows`. The format contract stays at version 46 with additions, and the interface of the Bastion at version 42; each
  Bastion renders its catalogue once anew. The matcher's version rises, so every stored version is matched against the
  advisories once.
- **Seen on the way with chain 88:** no package adds a case with a client.
- **For the release notes of chain 87:** (SRF-RPMDISTRONAME-1) An RPM repository's settings name the distribution whose
  advisories its packages are checked against. (SRF-RPMUNLISTEDRULE-1) An RPM remote's delivery rules and its vulnerability
  check go by the package's own name and version. (SRF-CONFIGKEYREADER-1) A configuration file that sets one of seven keys
  nothing followed is refused; remove these lines before the upgrade. (SRF-LOGEVENTLINE-1) A long audit event is written to the
  log as several whole lines; `audit.log_line_max_bytes` sets how long one may be. (SRF-SCRUBTOKEN-1, SRF-AUDITCOLUMNS-1) Logs
  and the audit trail hide a token wherever it stands. (SRF-READMEAUTH-1) An account at a CI provider is connected only by the
  buttons of Quader that offer it. (SRF-RSAMAX-1) An RSA key entered to verify signatures or sign-ins has 2048 to 8192 bits.
  (SRF-FORMBOUND-1) An upload to a pub or RubyGems repository past the upload limit is answered 413. (SRF-UPSTREAMKEYSRECHECK-1,
  SRF-STOREDKEYSRECHECK-1, SRF-ATTACHKEYSRECHECK-1) A change of a remote's upstream keys has its signatures checked again.
  (SRF-ANCHORLINE-1, SRF-REPLAYWORDS-1) The replay after a restore names each trust anchor and says what it does in one short
  line. (SRF-VIRTUALDIGESTHELD-1, SRF-OLDARTIFACTCONFIG-1) An image is called not scanned yet only when the repository or its
  upstream has it. (SRF-FILESDOCS-1, SRF-RPMRAWEPOCH-1) On an endpoint with exposure rules the raw files hold what the package
  pages hold. (SRF-RESTORECLAIM-1) A restore from the trash can claims a name as a publish does. (SRF-REMOTELEFTOVERKIT-1)
  Hugging Face, Terraform and Go remotes no longer list a version after its files have left the cache. (SRF-RENDITIONKEY-1) A
  change of a repository's description no longer makes clients read its package lists again. (SRF-BASTIONOUTSIDECARD-1) A
  contact from outside a Bastion's networks is shown as unlisted and counts as no replica. (SRF-BASROUTES-1) A Bastion answers a
  format's fixed paths as the main installation does. (SRF-DEBREMOVELOCK-1, SRF-DEBTRASHCOORD-1) A Debian package that is
  deleted or restored is in the indexes of exactly its suites. (SRF-DEBOFFLINEPARSE-1) An offline Debian remote answers from
  what it stores. (SRF-TFSTOREDGRANT-1, SRF-TFBACKGROUNDREASK-1) A module of another Quader whose location carries a credential
  can be downloaded ahead and mirrored. (SRF-CONDASTREAMSTATUS-1, SRF-CONDAREADCHARGE-1) A Conda index that cannot be read says
  why.
- **To know, with chain 87's release; nothing to decide:** one migration, 00426, which keeps what an RPM remote's list says of a
  package and makes the function of the live items again. Seven configuration keys are gone, and a file that sets one is
  refused: `storage.object_store.http.max_connections`, `.tls_handshake_timeout` and `.idle_conn_timeout`,
  `server.content_url_ttl`, and in a Bastion's file `log.override_max_duration`, `log.ring_buffer_records` and
  `log.ring_buffer_bytes`. One key is new, `audit.log_line_max_bytes`. The format contract rises to version 46, and the
  interface of the Bastion to version 42.
- **Seen on the way with chain 87:** no package adds a case with a client.
- **For the release notes of chain 86:** (SRF-KEYEXPIRYSOON-1) Quader warns 30 days before the upstream keys of a Debian or an
  RPM remote end. (SRF-DEBTESTWRONGKEY-1, SRF-TESTOFFERKEY-1) The connection test of a Debian remote checks the keys against a
  release, and offers the keys Quader ships. (SRF-IMAGEDETECTEDMARK-1) An image whose scanning is switched on again is held
  until it has been scanned. (SRF-SCANSPENTWORDS-1) An image whose scan failed several times is tried again once a day.
  (SRF-DEBLOCALSUITESCOPE-1) A virtual Debian repository serves a remote member in the suites its settings name.
  (SRF-SHADOWSCOPEWIDEN-1) A virtual repository that serves more of its remote members asks about the local names first.
  (SRF-LOCKWAITREST-1) A change that waits too long for another one says what is busy. (SRF-APIBODYVALUES-1) A JSON body with
  more values than the API reads is refused. (SRF-CIOWNERVERDICT-1) The access page says of a CI mapping what a publish of its
  jobs meets. (SRF-DRAFTMARKED-1) What was set before a sign-in stands after it. (SRF-LIMITNOTESLANG-1) The notes of the
  built-in download limits read in the reader's language. (SRF-CONDASKIPPEDSHOWN-1) The connection test of a Conda channel
  counts the records Quader leaves out. (SRF-CONDADEPTH-1, SRF-CONDADEPENDSCHECK-1) An uploaded Conda record is held to the
  depth and the match specs its index is read with. (SRF-APKMEMBERFAIL-1) A virtual Alpine repository answers with a member's
  failure for a package no other member lists. (SRF-APKDRAIN-1, SRF-APKV3CHARGE-1) A package for Alpine is refused when bytes
  other than zeros follow the end of a part, or when its key's name is too long. (SRF-GOSUMPAGE-1, SRF-GOSUMLONGKEY-1) The page
  of a Go module names the checksum database that verified it, and a database with a long key is taken. (SRF-TFRELEASECHECK-1)
  Terraform sets whether Quader looks for a newer version of itself. (SRF-TEXT-3, SRF-JOURNALBYTES-1) An artifact is stored, and
  can be deleted, whatever numbers and characters come with it. (SRF-ANSROLEUPSTREAM-1) A remote in front of another Quader's
  virtual repository serves its Ansible roles. (SRF-BUILDSPOOLSHARE-1, SRF-RPMBUILDRETRY-1) An index build that finds no
  temporary room waits for it and says so, and one that failed is tried again within seconds.
- **To know, with chain 86's release; nothing to decide:** three migrations: 00423 adds a mark to the scans of images, 00424
  widens two checks of Go's checksum databases and drops an index of Helm charts nobody reads, and 00425 keeps the ids of
  Ansible's roles as text; they share no table, and 00423 alone writes a function again. No new configuration key and one new
  alert, `QuaderUpstreamKeysExpiring`. The format contract rises to version 45: a connection test can ask the place a person
  names; and a question for a name can ask for the stored rows alone (ADR-954).
- **Seen on the way with chain 86:** no package adds a case with a client.
- **For the release notes of chain 85:** (SRF-SHADOWINDEXAGE-1, SRF-FETCHACROSSCHANGE-1) A remote's package list is read again
  before Quader says that a name is free, and one asked for before a change of the credential is not kept after it.
  (SRF-COLLECTIONROLEDOC-1) A role of an Ansible collection from a remote repository shows its options and is found by them.
  (SRF-CONANREVBADGE-1) The page of a Conan version shows which recipe revision a cleanup rule deletes and when.
  (SRF-TFNOPACE-1, SRF-TFSHADOWLATE-1) Terraform can say that a remote has no request limit, and its shadowing error says why
  names were not checked. (SRF-MAVENPROCESSORS-1, SRF-TFPROVISIONERS-1, SRF-PUBHOOKS-1) The page of a Maven version, a Terraform
  module and a pub package says which code of it runs where it is used. (SRF-PUBUNREAD-1) A rule for a version reaches a pub
  package's archive that a remote stored without reading it. (SRF-PUBNAMEGONE-1) The time of a pub package's advisories moves
  when one of them stops naming it. (SRF-DEBREMOTEFIELDS-1) A Debian package whose control data is past a bound is refused with
  a sentence that says so. (SRF-DEBMIRRORNOTE-1) The status of a Debian mirror says which suite a pass left out and why.
  (SRF-ANCHORMARK-1) The list of trust anchors marks an anchor that a restore switched off. (SRF-GENERICHEADREDIRECT-1) A
  generic remote follows a moving name at an upstream that refuses HEAD. (SRF-GENERIC502ROW-1) A download a generic remote
  refuses itself is listed among its failed ones. (SRF-FETCHOFFWARN-1) A gated remote says what its switched-off signature fetch
  refuses. (SRF-GOPUBLISHLINE-1, SRF-GOCOPYOWNERNOTE-1) A Go publish answers one short line, and a copy names who can verify it.
  (SRF-SIGFETCHLONGPATH-1) The signatures of a file with a very long path are fetched. (SRF-KEYFIELDMONO-1) A field for a key
  shows each line of the pasted key as one line. (SRF-HELMPROVRETRY-1) A chart whose provenance file is refused is shown as
  published. (SRF-NPMPLAINTARUI-1) The importer publishes an npm package that is a plain tar. (SRF-CIREADSET-1) Package lists
  for a CI token are filtered as a user's are. (SRF-ENDEDINTERNAL-1) A CI token reads the internal level only through a mapping
  whose time has not ended. (SRF-ISSUERUSERINFO-1) The addresses of a CI issuer are https URLs without a user name or a
  password. (SRF-AGENTTOKENS-1, SRF-AGENTHEAD-1) The assistant counts an answer that broke off, and says when the language model
  failed. (SRF-RATELIMITCLASSES-1) Every RateLimit field names a wait the path's client sits out. (SRF-CACHEBUDGETS-1) The check
  of a server's memory limit counts every cache the server keeps. (SRF-BASTIONMEMLIMIT-1) A Bastion's replica keeps its Go
  memory within its container's limit. (SRF-COMPOSEMEM-1, SRF-COMPOSESECRET-1) The Compose setup gives its server 1.5 GiB (1.625
  GiB since chain 90) and starts with every secret it makes. (SRF-BASTIONREFETCH-1) A Bastion fetches a kept file it cannot read
  any more once for everyone.
- **To know, with chain 85's release; nothing to decide:** five migrations: 00418 gives the packages of Debian an index, 00419
  gives the signature fetches a wider check and the trust anchors a mark, 00420 adds the table `vuln_name_left` and a column of
  the advisory sources, 00421 adds two times, when an invalidation covered a stored document and when the list of an RPM root
  was parsed, and 00422 adds the table `ansible_role_specs`; they share no table and no function. No new configuration key.
  **Breaking:** the chart refuses a serving pod's memory limit below what its caches fill, and a CI issuer's addresses must be
  `https` URLs without user information. The format contract rises to version 44 (ADR-953): a name server names the documents
  its answer rests on; the other changes are additions.
- **Seen on the way with chain 85:** no package adds a case with a client.
- **For the release notes of chain 84:** (SRF-INSTALLSCRIPTS-4, SRF-INSTALLSCRIPTS-5) The page of an Alpine and of a Conda
  package shows the scripts it carries. (SRF-GEMSFETCHMISSING-1, SRF-GEMBUILDBURST-1, SRF-GEMROUTINGSTALE-1) The index of a
  virtual RubyGems repository is built by what is stored when its build runs, waits for no other member's upstream, and pauses
  after a long build. (SRF-GEMRESERVEDFOLD-1) A reservation covers a gem's name in every spelling of case. (SRF-GEMYANKEDFILE-1)
  The tab Files marks the file of a gem's platform that was yanked alone. (SRF-RANGEBACKGROUND-1) A part of a large file is read
  while a background download of the file runs. (SRF-STAGEDPARTS-1, SRF-BOUNDENDPOLL-1) A large file's fetch counts a part on
  its caller's share, and holds no slot while it waits for another replica. (SRF-NAMESWHY-1, SRF-BUSYSENTENCES-1) The section
  Names and four busy answers say what is the matter. (SRF-BASTIONPAGEPACE-1) The page of the Bastions opens without a pause on
  a phone. (SRF-MEMBERLISTTIME-1) A large ClamAV database is stored with the list of its members. (SRF-SHADOWBATCHROUNDS-1) A
  batch of repositories asks about every entry's names at once, and only when no entry is refused. (SRF-RETRYBUTTON-1,
  SRF-DOWNLOADCOMMIT-1) The tab Downloads offers an act only to who may use it, and names a model's download by its branch, tag
  or date. (SRF-FILLCHARGE-1, SRF-JOBREADCHARGE-1) What a fetch keeps and what a job reads count against the memory bound.
  (SRF-BASTIONSIMILAR-1) A Bastion's searches find a name with a slip. (SRF-CATALOGSALT-1) A new address of the main
  installation is taken out of every document a Bastion shows.
- **To know, with chain 84's release; nothing to decide:** four migrations: 00414 to 00416 give the table of the scripts three
  more kinds and an index, and 00417 gives the builds of RubyGems' index a column; they share no table and no function. No new
  configuration key and no new value of the chart; a new job, `conda-link-scripts`, in the queue of the contents reads. A batch
  of repositories with a refused entry reports every refused entry, asks no remote and asks for no confirmation, also where the
  entries before it would ask one. In the API a download has `mayAct`, `refs` and `committedAt`, a version's list of what runs
  can hold `install-scripts` and `link-scripts`, a script's kind can be `pending`, `unread` or `missing`, and a refusal for
  names behind local packages counts those of a remote the change itself creates among `uncheckedUnsaved`. The format contract
  stays at version 43 and its kit asks two things more (what a fetch keeps is charged, and every form of a document passes the
  checks), and the revision of a Bastion's catalogue is 13.
- **Seen on the way with chain 84:** no package adds a case with a client.
- **For the release notes of chain 83:** (SRF-EXAMINEDRETENTIONREAD-1, SRF-EXAMINEDPAUSE-1) The daily clean-ups go by the
  settings as they are when they remove, and stop while deletions are paused. (SRF-ADDRESSAUDIT-1) The audit log names the old
  and the new server of a remote whose address changed. (SRF-SHADOWFORBIDDEN-1, SRF-SHADOWFILLOUTCOME-1) A first upload beside
  an upstream that answers 403 for a missing folder is checked, and a name that is not checked says why. (SRF-FETCHQUEUEALERT-1)
  An alert says that a remote's fetch queue is full. (SRF-FLIGHTFOLLOWERBUSY-1, SRF-ENDEDFLIGHT-1) A download that waits for
  another one is answered for itself. (SRF-SPOOLWHO-1) A full spool says what fills it. (SRF-HFMOVEDSHOWN-1, SRF-HFMOVEDREFS-1)
  A model or dataset with a new name says so. (SRF-HFGITHASH-1) A Hugging Face file made for a SHA-1 collision is not stored.
  (SRF-REPOIMAGEORDER-1, SRF-FILTEREDTAGS-1) An opened image lists the images a name names first. (SRF-LINKHOST-1) A file's link
  and the address for ClamAV name a host that serves them. (SRF-DEBSTEPSETTINGS-1, SRF-RPMPRECOMMIT-1) Saves and uploads of
  Debian and RPM repositories no longer wait for whole uploads of others. (SRF-SCANTIMEVALUE-1, SRF-ENTRYBOUNDNAME-1) A file
  that could not be checked for malware names the bound it met, and a new bound checks it again. (SRF-PICKLENAMEDUE-1,
  SRF-NAMEDPENDING-1, SRF-NAMEELSEWHERE-1) A file that gets the name of a pickle later is checked under that name.
  (SRF-SINGLEPATHREADLOCK-1, SRF-OWNERADDLATE-1, SRF-SHADOWTWOCHANGES-1) Changes of one registry, one repository's owners and
  what a virtual repository serves run one after the other. (SRF-MARKSJOURNAL-1) After a restore the yanks, retirements,
  retractions and deprecations of every format are as they were last set. (SRF-CLAIMREPLAYKIND-1, SRF-RESERVEDREPLAYOWNER-1)
  After a restore a claim made by hand is one again, with the owners it had last.
- **To know, with chain 83's release; nothing to decide:** two migrations, 00412, which counts the packages of an RPM folder in
  the commit step, and 00413, four columns of the malware verdicts, which share no table and no function; no new configuration
  key and no new value of the chart; one new alert, `QuaderFetchQueueFull`, and the new label `kind` of
  `quader_spool_used_bytes`; one new code, `upstream_package_renamed`. In the API the list of packages by content takes `tags`,
  a refusal for names behind local packages counts `uncheckedFailed` and `uncheckedUnsettled`, the address of a file's link and
  of the well-known registry for ClamAV can be `null`, and a category of the locks is called `deb_coordinates`; a malware
  verdict has `modelArchivesCut`, and its `limit` can be `unpack_parts`; the audit event `package.metadata_changed` has
  `platform`, and an update that switches a repository on can answer `claim_overlaps`. The format contract is at version 43
  (`catalog.Facts.WritesHoldSettings` goes, and a write that goes by a setting names it with `Raiser.GoesBy`), and the interface
  to a Bastion stays at version 41.
- **Seen on the way with chain 83:** no package adds a case with a client.
- **For the release notes of chain 82:** (SRF-LEADREMOVED-1) A cached version of an RPM or a Debian package stays while one of
  its files is stored. (SRF-WRITECLASSFORMATS-1, SRF-OLLAMAPATHWRITE-1) Uploading the files of a model or the layers of an image
  counts as no publish. (SRF-GONELOG-1) A request its client gave up on is logged as 499 and counts as no error.
  (SRF-PARTFOLLOWS-1) A later part of a large file waits for the download that runs on another replica.
  (SRF-SHADOWCONFIRMCHANGE-1, SRF-SHADOWFILLDISABLED-1) A confirmation of names counts for the members it was shown for, and
  enabling a remote compares the names of CRAN, Debian, Helm and RPM too. (SRF-GUILIMITER-1, SRF-BASTIONLOGHOST-1,
  SRF-DENYREASON-1) The request log names the limit, the host and the reason of a refusal. (SRF-ASKEDLATELY-1) A Bastion keeps a
  refusal for the address it was given to. (SRF-SETUPHOST-1, SRF-CLIENTADDRESSHOST-1) Where the web interface has a host of its
  own, every address for a client names a host that serves it. (SRF-SHADOWADDRESSUPSTREAM-1) Another address of a well-known
  registry asks for the names behind local packages. (SRF-MEM-2, SRF-GEMSMEM-1) Background jobs keep to the memory of their
  process. (SRF-MAVENPOMWAIT-1) A Maven mirror stores no version without its main file.
- **To know, with chain 82's release; nothing to decide:** one migration, 00411, a table of the remotes whose index may be read
  before they are enabled; no new configuration key, no new value of the chart (its comments name `tracing.trusted_peers`), no
  new metric or alert; one new code, `ci_host_unknown`. In the API a repository's full document has `addresses`, the list of the
  formats `clientsBaseUrl`, and a client setup and a guide `host`; `downloadUrl` can be `null`. The request log has the field
  `deny_reason`, and a request whose client left has the status 499. The format contract is at version 42 (`Route.UploadStep`,
  `PackageWriter.KeepVersion`, and the context of `discover.KeepParse`), and the interface to a Bastion stays at version 41.
- **Seen on the way with chain 82:** no package adds a case with a client.
- **For the release notes of chain 81:** (SRF-VULNCLAIM-1) The vulnerability screens leave out a remote's package whose name a
  local repository claims. (SRF-AUTOCLAIMEVAL-1) A claim set by a first publish evaluates the findings of its name at once.
  (SRF-CLAIMWRITETIME-1) A save of many claims takes less time. (SRF-FLUTTERRULES-1) A remote for the Flutter SDK delivers the
  SDK's folders alone. (SRF-ROLERULES-1) An Ansible remote asks its upstream for the allowed roles alone. (SRF-COPYBLOB-1,
  SRF-COPYSCAN-1, SRF-COPYNAME-1) A copy refuses a damaged file, asks for a check that is missing, and counts what it may not
  name. (SRF-NUGETCOPYCHECK-1, SRF-COMPANION-1) A copy into NuGet, PyPI and RubyGems keeps the rules of a publish.
  (SRF-MANAGEASK-1) Reading a page leaves no refusal in the audit log. (SRF-TLSALERT-1, SRF-PROXYALERT-1, SRF-HEADSTAGE-1) A
  connection test names who ended a connection, and why. (SRF-EXPLAIN-1, SRF-EXPLAINEP-1) Explain access knows the inline grants
  of a CI mapping and keeps to the endpoint's rules. (SRF-CIGRANT-1) A CI mapping's grants are bounded. (SRF-LOGINSTAMP-1) A
  refused exchange ends its command-line login.
- **To know, with chain 81's release; nothing to decide:** no migration, no new configuration key, no new value of the chart, no
  new metric or alert; one new error code, `outbound_proxy_tls_failed`. In the API the creation of a remote takes
  `remote.delivery.allowSections`, and a CI mapping with more than 256 inline grants, or a grant with more than 256 policies or
  groups, is refused with 422. A well-known upstream of the format contract can name the folders its remote delivers
  (`UpstreamPreset.DeliverOnly`); the contract stays at version 41, and so does the interface to a Bastion.
- **Seen on the way with chain 81:** no package adds a case with a client. The step of an explanation that is skipped is shown
  in English on the German page, as before.
- **For the release notes of chain 80:** (SRF-QUADERUPSTREAM-1) An RPM or a Debian remote serves the packages of another
  Quader's virtual repository. (SRF-DELISTMARK-1) A RubyGems or a Conan version that is no longer upstream is marked so at once.
  (SRF-MODULEREADME-1) A file of a Terraform module that cannot be read costs the module no README. (SRF-OWNREADERS-1,
  SRF-TARNAMES-1) Reading an npm or a NuGet package counts against the memory a replica may use. (SRF-TRUSTRENUMBER-1) After a
  restore a newer release brings the public Sigstore root back into use. (SRF-KEYBLANK-1) A property's key shows every character
  it holds, and a direction mark in a value is seen. (SRF-LOADSTILL-1) A page no longer moves when its icons appear.
  (SRF-SLOTQUEUEORDER-1) Waiting downloads get a remote's free slots in their order. (SRF-PASSROWHELD-1) Another upstream
  address starts a remote's mirror from nothing. (SRF-BOUNDKEYS-1, SRF-ANSROLES-1) A failed download names the limit of Quader's
  and who can raise it. The Compose setup waits for its database over TCP.
- **To know, with chain 80's release; nothing to decide:** one migration, 00410; no new configuration key, no new value of the
  chart, no new metric or alert, no new error code. In the API `raisedBy` stands with every limit of a failed download, with
  `nobody` as a value, and nine limits have a key of their own; the key of a property is held to more rules. The interface to a
  Bastion stays at version 41 and the format contract at version 41.
- **Seen on the way with chain 80:** no package adds a case with a client.
- **For the release notes of chain 79:** (SRF-OWNFETCHCOUNT-1) A download in the audit log and the statistics is a file its
  caller received. (SRF-MOUNTAUDIT-1) A repository's audit log names who mounted a layer of it into another repository.
  (SRF-COPYFETCHORDER-1) A copy its target refuses is refused before anything is fetched. (SRF-OCIREFMEMBER-1) On an endpoint
  with exposure rules Quader's attestation of a member's file needs a rule on that member to be served through a virtual
  repository. (SRF-RECEIPTCOPY-1) A copied, promoted or moved image gets Quader's attestation of its target.
  (SRF-BASCHECKFORM-1) A Bastion refuses a token sent as a password where the main installation accepts none. (SRF-CONANWAIT-1)
  A Conan client is told to wait at most 30 seconds at a time. (SRF-TOKENREPLICA-1) A Bastion's card says which replicas use
  which token while its token is renewed. (SRF-BASTIONSCRIPTTEXT-1) A Bastion shows a package's scripts, changelog and license,
  and an image's build history, as the package carries them. (SRF-BASTIONOVERNUMBER-1) A Bastion's card warns when more replicas
  run than its limits are divided by.
- **To know, with chain 79's release; nothing to decide:** one migration, 00409; no new configuration key, no new value of the
  chart, no new metric or alert, no new error code. In the API a recorded download may have the delivery `mount`, a Bastion's
  registration carries `overNumber` and each contact its `tokenId`, and `masked` counts the replaced addresses in a Bastion's
  catalogue. The interface to a Bastion becomes version 41, the format contract stays at version 41, and the catalogue of a
  Bastion is built once more after the upgrade.
- **Seen on the way with chain 79:** no package adds a case with a client.
- **For the release notes of chain 78:** (SRF-TRUSTFLOORRESTORE-1, SRF-TRUSTROOTNUMBER-1) After a restore the public trust roots
  are back in use once a refresh has reached the state they are held for. (SRF-SIGWORDS-1) The page and the manual say what
  switching Quader's signing off leaves behind. (SRF-TERMSEVENTKEEP-1) A remote whose provider attaches terms says who confirmed
  which version, and when. (SRF-REPOCOUNT-1) A project holds at most 1,000 repositories. (SRF-LINKSOFREPO-1) A repository's page
  lists every link to its files. (SRF-REFUSALKIND-1) A file that Quader itself refuses is shown as Quader's refusal in every
  format. (SRF-DEADLINEANSWER-1) A file that is not read within 30 seconds is refused at that limit. (SRF-READCHARGE-1,
  SRF-PARSECHARGE-1, SRF-ANSMEM-1) Reading a package, a manifest and an Ansible collection's documentation counts against the
  memory of a replica. (SRF-OLLREFS-1) A model list whose models name more than 100,000 files together is refused.
- **To know, with chain 78's release; nothing to decide:** one migration, 00408, a new table; no new configuration key, no new
  value of the chart, no new metric or alert. New codes: `repository_limit_reached` (`409`), `upstream_moved` (`502`) and
  `read_timed_out`, which only marks a stored file and is no answer's own code. In the API the read of a repository carries
  `termsConfirmation`, which a request cannot set, and a refused download may name the bound `read_seconds`. The copy of a model
  list may answer `ollama_manifest_invalid`. The interface to a Bastion stays at version 40 and the format contract at version
  41; the format kit reads every file once more on a replica without room, and once past the reader's time.
- **Seen on the way with chain 78:** no package adds a case with a client.
- **For the release notes of chain 77:** (SRF-BASTIONTRANSFER-1) A stored file counts against a Bastion's download limits on
  every route, and a pull a Bastion answers from a caller's own copy is reported. (SRF-MEMBERNAMESAPI-1) The management API of
  an endpoint with exposure rules names the addressed virtual repository and no member. (SRF-RPMMEMBERPATH-1) The indexes of
  virtual RPM and Debian repositories, the archive addresses of Terraform modules, the vulnerability pages of NuGet and the ids
  of Ansible roles hold a tag in the place of a member's name. (SRF-KEYRINGFEED-1) A key taken out of the key ring ends what a
  Bastion kept for the registry tokens it signed. (SRF-FEEDSCRUB-1) A Bastion is told of every member whose group membership
  changed. (SRF-MAPPINGPOLICYPLAN-1) A CI mapping and its policy stand side by side in Terraform without a change in every plan.
  (SRF-AGENTREPLYSIZE-1) A long conversation with the assistant goes on. (SRF-REQUESTBUTTON-1) The tab Upstream offers a request
  and a download only to who may download the package.
- **To know, with chain 77's release; nothing to decide:** no migration, no new configuration key and no new value of the chart,
  no new code, metric or alert. The interface to a Bastion becomes version 40. In the API a package looked up at the upstream
  says `mayDownload`, and the text of one message of a conversation takes 1 MiB; in the audit log `endpoint.access.changed`
  lists the IDs of the key ring's keys and `group.members.changed` the members' IDs; the Terraform provider's policy has the
  attribute `mapping_entries`. The indexes of the virtual RPM and Debian repositories are built once more after the update. The
  format contract stays at version 41, with the tag of a member (`MemberTag`, `MemberByTag`) and a check of the format kit, 41,
  that no answer names a member.
- **Seen on the way with chain 77:** no package adds a case with a client.
- **The red shard of chain 15's CI run held no failed test:** Docker could not stop the object store's container at the end of
  the job; since chain 16 the teardown prints which leftover processes it finds and tries once more, and if the warning appears
  in a run, its list names the holder.
- **What Quader stores of a Terraform module with links (H-5023):** the tree with the linked files in the links' places, and
  without the links into a Git submodule, whose files GitHub's archive does not hold. Such a link stands in Quader's log and not
  on the version's page; a module that needs a submodule's file fails at the client, which names the path.
- **Who no longer sees a find before a request is decided (SRL-FINDS-1):** an instance auditor and a security administrator who
  do not manage the remote, malware finds included. It is so for the vulnerability findings already, by Q-CUR-283. Maintainers,
  Owners and administrators see everything as before; the gate refuses an infected file to everyone.
- **Chain 14's gate had one red test:** the database ended a test helper of the area `repository` as a deadlock. The chain
  changes neither the test nor what it tests, and the area was green when run again on the same commit, so it is read as a race
  of the fixture; the helper is mended with chain 87 (SRF-AUDITTRIGGER-1).
- **The red shard of chain 14's CI run was a fault of the product, not of the chain:** Quader's registry of caches could end in
  a deadlock while a replica starts, and the replica then stayed unready until it was restarted; chain 15 fixes it. A build with
  a wait put into that place shows the picture CI had, and with the fix it passes; that the run itself hung there is derived,
  since it left no dump, and a replica that has started was never exposed.
- **On his installation, after chain 15 (SRF-GEMREFUSED-1):** a RubyGems remote that already holds one of the gems Quader reads
  since then (current releases of csv, date, racc, strscan and webrick among them) shows it without a version until its cached
  file is removed: his act on his installation, or his word for it.
- **SRF-EROFS-2 holds one kind of artifact that passed before:** one pushed under an image's configuration type with a
  configuration that names no layers (by knowledge, not checked: how a policy bundle is pushed with ORAS). Where a repository
  blocks images without data it is no longer pulled; pushed with the empty configuration type it is no image and passes.
- **Not checked of the icons of projects and repositories:** Firefox and WebKit, and the weight of a list full of photo icons
  (about 105 KB each by estimate).
- **Thirty-one packages from finds of the builders got a decision of their own** (2026-12-24): real packages Quader refuses
  (Ansible, Conda, pub, Helm, npm, RubyGems, Terraform), what an archive's links and header blocks may say, what Quader passes
  on unread (npm tarballs, RPM's SQLite lists, a conda channel's detectors), an RPM list in two forms, what a remote does with a
  file it refused, what counts as a failed sign-in at a Bastion, gems signed over SHA-1, very long paths and names, what a model
  endpoint may send, what a failed download says of a limit, and the ratio an archive may compress by. Thirty-one of their rows
  have landed, SRF-REFETCH-1, SRF-NPMDOT-1, SRF-REALPKG-1, SRF-NPMREMOTELINK-1, SRF-PUBLOCALVERSION-1, SRF-RPMZCKSAME-1,
  SRF-CONDAINFO-1, SRF-CONDADETECT-1, SRF-TFSYMLINK-1, SRF-RPMPRIMARYDB-1, SRF-GEMPLATFORM-1, SRF-GEMREFUSED-1,
  SRF-BASTIONCORE-1, SRF-BADGEPATH-1, SRF-BASTIONCOUNT-1, SRF-LONGPATH-2, SRF-CLAIMLEN-1, SRF-BASTIONREPEAT-1, SRF-PUBWALK-1,
  SRF-PUBRATIO-1 (the first part of SRF-RATIO-1), SRF-AGENTEVENT-1, SRF-GEMSHA1-1, SRF-LONGPATH-1 and SRF-RATIO-2 (its second
  part) the last; SRF-BOUNDSENTENCE-1 landed with chain 73. No decision among them is his.

Kept for the documentation pass:

- **Kept for the documentation pass after the run** (the owner's order of 2026-12-29, section 1). The manual's pages at their
  word limit are split or shortened first: troubleshooting, whose sentence on how long a repeated answer lasts comes back, the
  runbook, installation, monitoring, backup and restore, maintenance, packages, remote repositories and downloads, container
  images and Alpine packages; then the pages on permissions and on sign-in.
- **Failures seen once** move from section 3 into one table of `docs/developer/build-and-test.md`, a line for each that has a
  test's name and an error text to search for; a second occurrence makes a package of it.
- **Limits that move from this page to their own:** NuGet's `LastEdited` and the `.nuspec` of a virtual repository with a v2
  member; the toolchain's setting for certificates (Q-REPO-680); that Debian's commit step runs one at a time per repository
  (Q-ARCH-1118).
- **Figures and lists that went stale:** the number of fuzz targets (Q-ARCH-278), the version in the specification's listing of
  the format contract, the numbers of CI runs in two test files and in `e2e.md`, three sections 159 of `test-cost.md`, the lines
  on NuGet's symbols, the copiers of Q-STOR-741, the status of R-CRAN-025, the table of R-API-086, the malware metrics in
  `naming-conventions.md`, and the head comment of `deploy/dev/e2e.sh`. Seven security pages and the manual outside `formats/`
  are gone through against the code.
- **Sentences of the specification and the developer pages:** npm's attestation address, the rule on OCI's layers, Hex's
  documentation, the rule on additions to the contract and the checklist of a fill, H-4660, H-1223 and H-4166, the code of an
  exposure pattern's refusal, a mirror's pass and a stored file, the two times of the journal, the reindex of CRAN and Hex, and
  a dated note beside his words in Q-LIM-59.
- **Sentences of the security pages and the manual:** which formats take a deploy through `/files/`, the gap of RSA keys in
  Q-AUTH-750, how long a malware verdict lasts, who can read an entry of the journal; CRAN's `PACKAGES.rds` and its binaries,
  Hugging Face, two keys of the backup, npm's bound of an unpacked package, Ansible's netrc file, and a share link whose file
  was replaced.

Acts only he can do. Until he does one, what stands here holds, and none of them holds the run back:

- **The contact for one measurement** (SRF-ENTRIESMEASURE-1): a few read requests at public registries give the bound of the
  entries a package of Cargo and Composer may hold. He allowed them on 2026-12-26 with a contact address, which he sets himself
  in the environment variable `QUADER_MEASURE_CONTACT` of his shell; or he says that the measurement is dropped. The present
  bounds stay until then. Maven no longer waits for it (SRF-MAVENENTRIES-1).
- **The old branches on origin**, to be deleted or left: `gap-38-dev-store`, `gap-65-nightly-fuzz`, `srf-upgradereleasetest-1`,
  `srf-fetchslotshare-1` and `srf-npmharesetorder-1`. None starts a run by itself.
- **The caches of the RPM remotes on his installation**, to be cleared once, or his word for it: what they stored before
  SRF-RPMBASE-1 is not examined again.
- **Gems that a RubyGems remote on his installation cached before v0.398.2**, to be removed from the cache, or his word for it.
  Until then such a gem shows without a version; one that was cached later is read again by itself.
- **Reports to other projects** of what was found in their software: he sends them, or says who may. Until then nothing is sent.
- **Uploading his own avatar once more:** the new table of pictures replaced the old one, so his picture is gone since v0.398.0.
- **Turning on Dependabot alerts** for the repository on GitHub (off on 2026-12-23): Renovate raises a security update of a
  GitHub Action from them only, so a security fix of an action waits seven days like every other update (H-4881 of
  [data-and-secret-flow.md](../security/data-and-secret-flow.md#what-this-does-not-cover)).
- **Once, if he wants it at once: "Scan everything again"** in the administration of his installation. A model file that the model
  check's earlier list marked `infected` is corrected by its next scan, at the latest after `rescan_cycle` (30 days); MAL-MC2 adds no
  migration of stored verdicts, by the pre-alpha rule.
- **The provider's publish to his installation** (TFP-6; until then the release job attaches the files to the GitHub release and
  skips the publish with a notice): the Actions variables `QUADER_URL` and `QUADER_TERRAFORM_REPOSITORY` (`<project>/<repository>`);
  in his installation a CI issuer of kind `github` (`https://token.actions.githubusercontent.com`), a local Terraform repository and a
  mapping that grants `deploy` on it to the release job of `build.yml` on a `v*` tag (the conditions are in
  [releasing.md](../developer/releasing.md#secrets-and-settings)). The issuer can come from his Helm values, which the lander prepares
  in his Flux checkout on his word.
- **His installation trusts the whole pod network as proxies** (the sweep, 2026-12-14): `server.trusted_proxies` is
  `10.252.0.0/16`, so any pod of the cluster sets the client address Quader records and rate-limits by
  ([H-2349](../security/bastion.md#h-2349--a-bastions-network-that-servertrusted_proxies-covers-is-trusted-for-every-request-and-only-logged)); a narrower range needs fixed addresses of the ingress controller. For his information.
- **A Hugging Face account for one live probe, from 2026-12-21** (the owner, 2026-12-14: "Account bekommst du erst ab 21.12. … Das
  besorge ich dir dann"). Until then nothing asks for it. On that day, one probe of the answers the spec marks [NV]
  ([formats/huggingface.md](../spec/formats/huggingface.md), the list under its research table), each written back as `[V-live <date>]`
  and the test upstream corrected where the Hub differs:
  - a gated model the account has not accepted: 401 or 403; a private model asked anonymously: 401 `RepoNotFound` or another answer;
    a gated model the account accepted, read through a remote with that account and then by a Quader member without one (Q-HF-15);
  - the Hub's page size of a tree; whether a model's default branch can be other than `main`;
  - a one-segment legacy name (`gpt2`) and a case variant of a name: a redirect is expected (R-REPO-039);
  - `resolve/<name>/…` where a branch and a tag share the name: which one the Hub answers;
  - whether the Hub's first commit of a new model holds `.gitattributes`;
  - `huggingface_hub`'s read timeouts and the statuses its download retries, against the live Hub (PKG-HF-008).
  The account's token goes into a remote's credential on his installation or a local file the probe reads; it is never written into
  the repository, a log or a report (the builder of HF-3, 2026-12-11; the list completed by the lander, 2026-12-14).
- **A person on Windows** for the NuGet rows nobody ran: nuget.exe and the .NET SDK on Windows, the Visual Studio 2022 checklist
  ([R-NUGET-027](../spec/formats/nuget.md#r-nuget-027--acceptance-test-suite)), Visual Studio and WinDbg against the symbol server
  ([H-2855](../spec/formats/nuget.md#h-2855--visual-studio-and-windbg-were-not-run-against-the-symbol-server)).
- **A Red Hat offline token** with Automation Hub access, entered as a remote's credential on his installation
  ([H-842](../spec/formats/ansible.md#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service),
  [H-850](../spec/formats/ansible.md#h-850--each-replica-exchanges-the-refresh-token-for-itself)).
- **His cluster**: a second store connection and a measurement against his provider's bucket come later ("Machen wir ggf.
  später.", 2026-11-22: one run of `quader admin storage check`).
- **Models from Civitai** ([plans/civitai-plan.md](plans/civitai-plan.md); the owner, 2026-12-25,
  [decisions.md](decisions.md#2026-12-25--civitai-as-a-source-of-models-planned-and-three-answers)): planned, nothing built. The
  plan's three questions are answered. The eight packages CIV-1 to CIV-8, about 18 hours of building [I], are built after the
  current fix run until he says otherwise.
- **Microsoft updates, W-42** ([plans/w42-plan.md](plans/w42-plan.md), [the record of its proof](plans/w42-p0-results.md)): the
  plan's three questions are answered since 2026-12-25, and he postponed the start without a date: "Dann verschieben wir den
  Start von W42 auf unbestimmt."
  ([decisions.md](decisions.md#2026-12-25--microsoft-updates-w-42-the-three-answers-the-start-postponed-without-a-date)). It
  starts when he says so; it is prepared once the gaps run has ended and the documentation is up to date (section 1). What the
  proof and the short beginning of a second one made on his own hardware was removed, four small statistics files apart, which
  were named to him.
- **Later, by his word**: the upload limit figures
  ([Q-LIM-27](../spec/usage-and-limits.md#q-lim-27--uploads-stay-under-package_write-in-enforce-until-the-upload-figures-exist));
  the logo requests to npm, Inc. and Red Hat ([decisions.md](decisions.md#2026-11-20--format-logos)); vulnerability checks for
  Ansible collections, which he reopens himself
  ([decisions.md](decisions.md#2026-11-25--ansible-collections-stay-not-checked-for-vulnerabilities)); Entra ("Entra kann ich im
  Moment nicht bieten", 2026-12-05: no real Entra issuer for the CI provider connections).
- **Runner evidence** from his runners' cluster: the last readings of a runner evicted for its storage limit, and the listener that
  loses its job assignment (P-13). Only its logs and pod events show them, so no job-side disk watcher is built.
- **The size of his runner pool**: one push fills the 24 self-hosted pods in 5 of 8 green runs, two pushes queue 47 min (measured
  2026-12-09 for the format readiness plan); its size is his runners' configuration, named to him, not built here.

## Global features kept for later

By his word of 2026-12-06 ([decisions.md](decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first)): "Wir
dürfen sie nicht vergessen und kommen darauf zurück." They come back after the new formats have started; none is started yet.

- webhooks with signed payloads, retries and a delivery log;
- configuration as code (repositories, policies, CI mappings declared);
- build metadata (spec page `builds.md` to write);
- notifications (needs SMTP), with the e-mail invitation he set to later ("Option c, aber erst später");
- a trash can; copy and move of files and packages;
- curation policies at the remote boundary (spec page to write; Q-VULN-20's severity threshold; an install script as a
  condition, which a version's page shows already) and further risk facts for curation (licences, project health);
- a separate content origin in the browser;
- repository caps beside the cleanup rules ("vielleicht sprechen wir ein andermal nochmal darüber",
  [Q-STOR-643](../spec/storage.md#q-stor-643--no-repository-caps-a-cleanup-rules-keepnewest-is-the-one-way-to-bound-versions));
- the format-specific rest of M6: npm search, external dependency rewrite, metadata recalculation, npm trusted publishing and
  provenance (npm login, NuGet autocomplete and the symbol server are built);
- GitLab subgroup IDs (his "to be discussed").

## Comes back with the first stable release

- a gating job installs the chart into a fresh cluster with every scanner and the Bastion and waits for every pod to get ready
  (the owner, 2027-01-01: not now, since few checks before a release are wanted until version 1).

## Parked, pulled only when he names one

- **Seven hardenings**, kept with a line in the docs (his choice of 2026-12-06; #29, signed backup manifests, landed on
  2026-12-23 as SR-002):
  #31 two-person rule ([H-22](../spec/authorization.md#h-22--no-two-person-rule-for-permission-changes)),
  #33 spool encryption ([H-2](../spec/architecture.md#h-2--the-upload-spool-is-not-encrypted-by-quader)),
  #34 parser sandbox ([H-1](../spec/architecture.md#h-1--format-code-runs-in-process-without-isolation)),
  #47 to #50 signing keys and attestations
  ([H-1188](../security/artifact-signatures.md#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database),
  [H-1215](../security/artifact-signatures.md#h-1215--a-remotes-and-a-virtuals-images-carry-quaders-attestation-only-through-the-api),
  [H-1189](../security/artifact-signatures.md#h-1189--the-time-and-the-facts-of-an-attestation-are-quaders-own-claim),
  [H-1192](../security/artifact-signatures.md#h-1192--the-signing-key-is-in-memory-and-in-a-secret-or-the-database-not-in-hardware)),
  #101 the reference environment ([H-821](../spec/architecture.md#h-821--most-targets-of-r-arch-027-are-not-measured-because-the-reference-environment-does-not-exist),
  [H-803](../spec/ha-and-helm.md#h-803--the-sizing-profiles-are-not-measured)).
- **Format features**: #37 NuGet upstream digest ([H-35](../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest)),
  #41 Java archives in the image scan ([H-810](../security/image-scanning.md#h-810--java-archives-are-not-analysed)),
  #110 documentation of OCI, Debian and generic files ([H-2081](../spec/api-and-ui.md#h-2081--documentation-that-belongs-to-oci-debian-and-generic-files-is-not-shown-as-documentation)),
  #118 Galaxy import checks ([H-2183](../spec/formats/ansible.md#h-2183--the-import-does-not-check-a-licence-against-spdx-the-sanity-ignore-files-or-the-execution-environments-files)),
  #127 Debian upstream descriptions ([H-2200](../spec/remote-curation.md#h-2200--a-debian-package-of-the-upstream-shows-no-long-description-homepage-or-relations)).
- He named #120, #125 and #126 on 2026-12-26: #126 landed as GAP-98 with chain 36 and #120 as GAP-99 with chain 37, and #125 as
  GAP-100 with chain 50 ([decisions.md](decisions.md#2026-12-26--four-of-the-parked-gaps-are-built-three-stay-parked)). #31, #37
  and #118 stay here by his answer of the same day.
- **Everything of [FULL.md](FULL.md)**: parked is not decided ([rules.md](rules.md#5--decisions-and-the-owners-answers)).

## Not verified

What no test shows; each needs a person, a real system or a decision to build a leg. Written down so that nobody assumes it.

- The body of the Cargo guide is English under German headings on the German screen: seen on a render of GAP-23, not checked
  against the locale files.
- Windows clients and Visual Studio 2022 (above); a sign-in provider other than the two of the tests and Dex, which was tried on
  2027-01-02; a real GitLab (Q-CI-25); the real advisory feed (tests use a double); a cluster of several real nodes; the backup
  CronJob firing on its own schedule; E0.3's "dev-up in 15 minutes".
- A restore across releases and across PostgreSQL majors
  ([H-568](../spec/backup-and-restore.md#h-568--the-restore-across-releases-and-across-postgresql-major-versions-is-not-run-by-the-drill));
  a restore of a backup taken before migrations 00172, 00175 and 00176; case folding at large scale.
- The CI snippets of a Terraform repository in a real GitLab, GitHub or Bitbucket job (the tests parse the YAML and prove the CI
  token's read through the grant in integration); whether Bitbucket honours the entrypoint of the `hashicorp/terraform` image, which
  GitLab's snippet clears.
- Stores: NV-14, NV-15: shown against the pinned MinIO-compatible store on 2027-01-02; Ceph not tried. The capacity guard
  against a store that fills
  ([H-2422](../security/object-store-connections.md#h-2422--a-connections-capacity-is-the-operators-statement)); a managed
  Valkey ([H-2641](../spec/ha-and-helm.md#h-2641--no-test-runs-against-a-managed-valkey)).
- SCIM against a live Entra ID or Okta, and whether Entra's on-premises agent reaches an internal URL;
  an endpoint that serves `scim` alone against either.
- On his installation: a push through the whole app with the real binary; a drain or a worker's loss; a client pull through his
  Bastion from outside with a token; an unlisted generic repository through a real Bastion; that his Bastion reaches the main
  installation from the registered pod network; which ClamAV `daily` file his repository holds and the first take of a new set;
  the signature screens with real state, and their German texts in a browser.
- The drain test rule's negative sample (R-HA-059 rule 4) on a cluster; the Docker Compose setup on amd64 (run on Docker 28.4
  arm64 only).
- The security pass before the beta read a third to a half of each package's lines (E5.7); a second pass over the rest is not
  planned. Most journey screens are checked in the light scheme only.
