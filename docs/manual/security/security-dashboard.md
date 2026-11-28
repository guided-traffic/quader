# Security dashboard

The security dashboard is the instance-wide view of the vulnerability findings and of the malware scan's finds, for the auditors and the administrators of the installation. It shows the counts and the trend over every project, finds a finding by its advisory identifier or any alias of it, lists the findings with the project of each, and lets the people who may triage change their status. Beside it, under the same title of the side bar, Malware lists the malware finds and releases one, and Signatures lists the refused downloads, the invalid signatures and the signatures of blocked signers; this page describes all three.

A project's **Vulnerabilities** screen is the same report for that project; this page covers what differs. For what a finding is and what the triage statuses mean, see [Vulnerabilities](vulnerabilities.md).

## Who sees it

The side bar outside a project (the projects, the guides, your profile) has, under **Your work**, a second title **Security audit**, and under it **Security dashboard**, which opens `/ui/<locale>/security`, **Malware** and **Signatures**. The title and the entries are shown to whoever holds the capability `content:metadata-read`: the roles `auditor` and `admin`. Without it neither is there, and the address answers **Page not found**.

| Capability | Held by | What it allows on the dashboard |
|---|---|---|
| `content:metadata-read` | `auditor`, `admin` | Opens the dashboard and reads the findings of every project, whether or not you are a member of it |
| `vulnerabilities:triage` | `auditor`, `security-admin`, `admin` | Changes the status of a finding: confirm, dismiss, block, lift a block |

The role `security-admin` holds `vulnerabilities:triage` but not `content:metadata-read`: it triages the findings of the repositories it may read, on the screens of their projects, and has no security dashboard. A caller who reads but may not triage sees no selection boxes, no **Change status** and no status buttons on a finding, and the dashboard says so.

The dashboard is no page of the admin area: nothing on it leads there except **Advisory sources**, which is shown to whoever may open that page (`settings:read`). The **Admin** button of the top bar is shown to whoever may use a page of the admin area; an auditor may (the audit log, the users, the admin dashboard), so it sees the button as well.

## What it shows

The page starts with its title, a line that says what the counts cover, the counts and the trend; the list of findings is below them.

**The severity bar, the counts and the banner** are those of a project's report (the bar of **Critical** to **Unknown**, then **Malicious**, **Needs triage**, **Blocked versions**; the banner for stale or never-imported advisory data), counted over every project. Each segment of the bar and each count is a link that applies its filter.

**The trend** is the chart of open findings per day by severity over 30, 90 or 365 days, with **Show as table**.

**What the counts and the trend cover.** They follow the projects, the repositories and the formats you filter by, and nothing else: the search and the other filters (severity, status, package, dates and the rest) narrow the list of findings only. The line above the counts says which of the two you are looking at: "The counts and the trend cover every project" while no project, repository or format filter is set, and that they cover the filtered projects, repositories and formats while one is. A list narrowed to one package next to counts of the whole installation is therefore expected.

**The list** has the columns of a project's report. In **Repository**, the project part of each repository's name (`web-frontend` of `web-frontend/npm-vendor`) is a link that narrows the list to that project. The identifier of a row opens the finding, and **Export CSV** downloads the rows of the current filter, with a `project` column; the findings and the advisories open inside the dashboard.

## Searching and filtering

The list has one search field, **Search by advisory, alias, package or summary**, and **Filters** beside it.

| You type | The dashboard finds | Notes |
|---|---|---|
| A whole advisory identifier: `CVE-2021-23337`, `GHSA-35jh-r3h4-6jhm`, `MAL-2026-1234`, `PYSEC-…`, `GO-…`, `RUSTSEC-…`, `OSV-…` | The findings of that advisory, and of every advisory that names it as an alias | `CVE-2021-23337` finds the finding whose advisory is `GHSA-35jh-r3h4-6jhm`, because the GitHub advisory names that CVE as an alias. The identifier is written in its usual spelling as you type: `cve-2021-23337` becomes `CVE-2021-23337`, a `GHSA-` identifier keeps its lower-case groups. The search starts at the advisory and reaches its findings through an index, so it answers as fast on a large installation as on a small one |
| Any other text, for example `lodash` or `prototype pollution` | The findings whose package name, advisory identifier, alias or summary contains the text, in any case | A part of an identifier (`CVE-2021`) is such a text. It reads every finding you may read and is slower on very large installations; a whole identifier is the fast way |

**Filters** opens the drawer: **Project** (the projects as a list to tick, by mark and name), **Severity**, **Status**, **Kind**, **Repository** (every repository of a scanned format, but the system repositories of the project Upstream, which are never scanned), **Format**, **Package** (the exact name and a version), **Exploit, fix and block**, and **Detected**. Every filter that is set shows as a chip beside **Filters**, with its value and a button that removes it. Everything is part of the address, so a link reproduces the list.

The advisory page's link to all of its findings opens the dashboard with that identifier in the search field.

## Triage

With `vulnerabilities:triage`, tick findings (**Select all loaded findings** ticks the loaded rows) and choose **Change status** to confirm, dismiss, or block several at once; the dialog reports one result per finding. A single finding is changed on its own screen, where the history is. Blocking a finding refuses the download of that version to every client of its repository and of the virtual repositories that contain it, in whichever project it lives; the dialog says so before it acts. Every change is audited with your name.

## After a restore

A restore to an earlier point replays every block that was set after it, whether a person set it or the scanning did (a malicious version detected, an advisory that turned malicious, a version blocked again when it came back). A finding that the restored installation did not have is created by the replay; its history has a row, a detection or a status change, that names no person. A version the repository does not store any more is resolved with the reason that the version was removed: the block still counts for a fetch of that version, and for a published copy of it, until the ecosystem has synced since the restore. The first complete sync then decides again: a block whose advisory still affects the version stays, one whose advisory stopped applying resolves. You can lift a replayed block on a stored version like any other block.

## Malware

**Security audit › Malware** opens `/ui/<locale>/security/malware`. It lists what the malware scan found or could not check: one row per content, because the scan judges the
bytes, and the same bytes in thirty repositories are one row.

Above the list stands what the scan promises and what it does not: it compares every artifact with ClamAV's signatures of known malware
and does not find malware that no signature describes yet, such as a malicious install script published today. For npm and NuGet, the
vulnerability findings of the other view block known malicious packages by name.

**How current the checks are** stands above the finds: a bar of every check, and under it each class in words with its count: **under
today's signatures**, **under older ones**, **due** (checked again soon), **overdue** (due for longer than the installation's bound, 7 days
by default: the scanning falls behind), and **not checked yet**; then when the oldest check was made and when Quader counted (every five
minutes). **Checked longest ago**, closed, lists the 20 checks made longest ago, each with its file, when it was checked, how current it is
and the ClamAV daily it was checked with. Before the first count the line says **Not counted yet**. When a check is repeated is the
administrator's setting ([Monitoring and operations](../operate/operations.md#malware-scanning)).

| Column | What it shows |
|---|---|
| **File** | The name of the first file that holds the bytes and the first twelve characters of their SHA-256; under it the first repository that holds the bytes, how many more do, and when the scan found them, the newest first. The button before it opens the row: every file that holds the bytes, with its repository, its path and its package and version, and the reason of a release |
| **Verdict** | **Malware found** with the signature (and the file inside an archive it was found in), **Not checkable** with the reason (too large, the limit of the scanner that was passed, encrypted; see [Could not be checked](#could-not-be-checked)), or **Scan failed** with the last error; the date of the ClamAV database; and, for released bytes, **Released** by whom and when |

**Search by path or signature** finds a part of a file's path or of a signature. **Filters** offers **State**, **Release** (released or
not) and **Repository** (without the system repositories of the project Upstream, which are never scanned for malware); each filter that is set is a chip beside **Filters**, and everything is part of the address. When nothing was
found, the list says **No malware found.** with the date of the signature database in use.

**Release.** With `vulnerabilities:triage` together with `content:metadata-read` (the roles `auditor` and `admin`), each row offers
**Release**. The dialog names the bytes, what the scan said, and every repository that holds them, because a release serves these bytes
from every one of them, under the switch **Only checked artifacts can be downloaded** and without it, until it is withdrawn. It needs a
reason, which is kept with the release and recorded in the audit log. Release a false positive (a signature that matched harmless bytes)
or content nothing could check that you have looked at; for content nothing could check, the dialog says that nothing checked it. A
release survives every new scan of the bytes and their removal: the same bytes stored again are released.

**Withdraw release** on a released row asks first; from the next download every repository refuses the bytes again. A release is never
offered for content that is not checked yet or in which no malware was found. Whoever reads the dashboard without the triage capability
sees the list and no action, and the page says so. Nothing is deleted: refused bytes stay stored, so a false positive costs no data; a
holder of `delete` on a repository removes its files as any files.

The settings of the scan (the switch, the backlog, the scanners, the signature database) are the administrator's, in the admin area
under **Settings › Malware scanning** ([Monitoring and operations](../operate/operations.md#malware-scanning)).

### Could not be checked

Content the scan could not read to its end is **Not checkable** here and **Could not be checked** on a file's page. It is never shown
as checked: under **Only checked artifacts can be downloaded** it is refused until it is released. The verdict says why:

| Reason | What happened |
|---|---|
| Too large | The file is larger than the largest file the installation scans at all (`malware.max_size`, 4 GiB by default) |
| A limit of the scanner was passed | The scanner stopped before the end of the content, at one of its limits. The verdict names which, in words and with its configured value where the installation sets one: the data it reads from one file (`malware.scanner.max_scan_size`, 2 GiB), the size of a file inside an archive or of one file handed to it (`malware.scanner.max_file_size`, 1 GiB), how deeply archives nest inside each other, the number of files in one archive, the time it spends on one file, the structure of a mail message, the data, files or layers the scanner unpacks itself (`malware.scanner.max_uncompressed_size`, `malware.scanner.max_entries`, two layers), or a compressed stream or an archive inside it that cannot be read |
| Encrypted | An encrypted archive or document, whose content no one but its owner can read |
| Every scan failed | The scans that may pass did not, as often as the installation tries; the last error is named |

Under **Technical details**, closed, stands what the scanner itself named, as it named it (for example
`Heuristics.Limits.Exceeded.MaxScanSize` or `Heuristics.Encrypted.Zip`), and the file inside the content it was in when the scanner
unpacked the content first. Give that text to an administrator when you ask about a verdict; the search of this page finds it too.

**A known false alarm.** A program written in Go can pass the limit for the data the scanner reads from one file without holding any
archive. Such programs carry the first bytes of a RAR archive in a table of their own; ClamAV reads the bytes after them as an archive
whose file claims to be far larger than any limit, and stops there. ClamAV's publisher knows of it, and no version is free of it yet. It
shows as an image layer or a package that ships a Go program, past the limit for the data the scanner reads from one file, often with a
small file size. The release dialog says so for this limit. It does not tell you that a find is such a false alarm: content can also be
made to pass the limit on purpose, and nothing has read what lies behind it.

**What you can do.** Open the row: it lists every file that holds the bytes, with its repository and its package and version. Look at
where the bytes come from (the image and its tag, the package and its publisher), compare their SHA-256 with the one the publisher
names, and, for an image you build yourself, at what the layer holds. Then either leave the bytes refused, or release them with a reason
that says what you checked. A release serves the bytes from every repository that holds them, under the switch and without it, until it
is withdrawn, and nothing has checked them. An administrator can scan everything again under **Settings › Malware scanning** after
ClamAV's publisher fixes the cause; a verdict made before the scanner named its limits names one after that scan.

## Signatures

**Security audit › Signatures** (`/ui/<locale>/security/signatures`) starts with **Refused downloads**: one row per repository and artifact
that a repository serving only verified artifacts refused, the newest refusal first, with the artifact, the repository, the reason ("No
publisher's signature", "Signer not accepted", "Anchor not accepted", "Invalid signature", "Signer blocked", "Signature not checked"), the last
refusal and how often it was refused; **Filters** narrows by repository and reason, and an empty list says "No refused downloads." A holder
of the triage right (`admin`, `security-admin`, `auditor`) has **Release for this repository** on each row: the dialog names the one
repository and why it refuses the artifact, and asks for a reason; the artifact is then served from that repository only, until the release
is withdrawn. A released row says by whom and when, and offers **Withdraw release**, which asks first. The closed section **Releases** lists
the releases of one repository, the one the filter names or the one you choose there.

Below, the view lists one row per signature that does not match its content or whose signer an administrator blocked, newest first:
the artifact it covers (the package and version, or the file) with, under it, its path, the reason (why it does not match, or the block's
reason) and the first repository that holds it and how many more; the kind ("Invalid signature" or "Blocked signer") with the kind of
signature; the signer as the signature claims it; and when it was found. Search by signer; **Filters** narrows by
kind and repository. An empty list says "No invalid signatures."

The repository filter is the view's: it narrows both lists. A holder of `security-settings:write` blocks a signer under **Admin area ›
Settings › Signatures** ([Signatures](signature-settings.md#blocked-signers)). What the states mean is in [Signatures](signatures.md).

## Limits

- The dashboard lists findings; it does not show a project's repositories or members. Open the project from **Projects**.
- The package link of a row opens the package page in its project.
- Counting is per request and per caller; nothing is cached across callers.
