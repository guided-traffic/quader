# Vulnerabilities

The Vulnerabilities screen shows which stored package versions are affected by a known security advisory or a known malicious package, how serious each finding is, and what has been decided about it. People with the triage permission confirm, dismiss or block findings here. This page explains the report, a finding, the triage actions and the package page.

## What Quader checks

Quader keeps a copy of public advisory data for the package formats it serves (npm and NuGet) and compares it with the versions stored in your repositories. It compares names and versions only; it does not open the files. A match is a **finding**: one advisory affects one stored version in one repository. A finding is created when a version is published or fetched into a repository, and again when the advisory data changes.

The report shows the findings of the repositories you may read, and only those. A repository you may not read contributes no row and no count. An auditor or an administrator of the installation, who reads the metadata of every project, finds the findings of all projects in the [security dashboard](security-dashboard.md), under **Security audit** in the side bar outside a project, the title after **Your work**.

## The report

Select **Vulnerabilities** in the side bar of a project. The report shows the findings of that project's repositories.

**The severity bar and the counts.** The top of the screen shows the open findings by severity as a bar of five segments, **Critical**, **High**, **Medium**, **Low** (with the few rated **None**) and **Unknown** (hatched), each as wide as its share and with its count inside; a severity without findings is pale and shows 0. Then come the counts **Malicious**, **Needs triage** and **Blocked versions**. An open finding is one that needs triage, is confirmed, or is blocked. Each segment and each count is a link: it opens the list below with that filter applied. **About these counts**, a section under the counts that is closed until you open it, says how many of your repositories are scanned, hold only internal names, wait for advisory data, wait for the vulnerability database for images (only while a repository of images does) or are not covered; it stays open on your next visit once you have opened it.

**When the advisory data is not current.** The advisory data of an ecosystem may be stale, never imported completely, or its synchronisation may keep failing; until data has been imported, the versions of that ecosystem are not evaluated, so the counts can miss findings. If you may read the settings, a banner says so at the top and links to the advisory sources. Otherwise the heading of **About these counts** carries the note *Advisory data not current*, and the section names the ecosystem and what is wrong with its data. For images the same lines name the vulnerability database for images, which the image scanning needs before it can check any image.

**The trend.** The chart shows the open findings per day by severity over **30 days**, **90 days** or **365 days**, in the colours of the severity bar: Critical at the bottom, then High, Medium, Low, None (grey) and Unknown (hatched). A line on top of each band marks every day a severity has findings, so even a few findings among many stay visible. **Show as table** replaces the chart with the same numbers in a table. A finding counts under its current severity, and a dismissed finding counts until it is resolved.

**The list.** Each row is one finding.

| Column | Meaning |
|---|---|
| **Severity** | The level as a word with an icon, and the score when the advisory has one. The icon has the severity's colour from the bar; the colour only reinforces the word. Under it the status: **Needs triage**, **Confirmed**, **Blocked**, **Dismissed** or **Resolved**; a version whose download is refused shows as **Blocked**, with the reason: **malicious package** or **blocked in triage** |
| **Identifier** | The advisory identifier, which opens the finding. **Malicious** marks a package reported as malicious; **Known exploited** marks an advisory on the CISA list of exploited vulnerabilities |
| **Package** | The package, with the version and the repository that holds it under it; opens the page of that version on its **Vulnerabilities** tab |
| **Fixed in** | The versions that fix the advisory |
| **Detected** | When Quader found it |

On a narrower window the list leaves out **Fixed in**, which the finding shows; on a phone each finding is a block. Select a heading to sort by severity, identifier, package or detection time; the status is a filter. The list opens sorted by severity, worst first. **Load more** adds the next page.

**Filters.** **Filter findings** above the list searches the package name, the identifier and the summary. **Filters** opens a panel from the right with severity, status, kind, repository, format, package name and version, advisory (an identifier or an alias such as a CVE number), known exploited, fix available, blocks downloads, block reason and detection dates; **Apply filters** applies them and closes the panel. Each filter that is set appears as a chip beside **Filters**; the cross on a chip removes one filter, and **+N more** opens the panel where the chips do not fit. Filters, sort and the trend period are part of the address, so a link or a reload keeps them. To see one repository, filter by it, or use **Vulnerabilities** in the repository list.

**Export CSV.** Downloads the findings of the current filter as a CSV file, with the same rows as the list. An export that would be larger than the installation allows is refused with a message; narrow the filters and try again.

## A finding

Select an identifier to open the finding. It shows the status, the severity and score, the package and version, the repository, the virtual repositories that expose it, the versions that fix it, when it was detected, and its history. Below that is the advisory itself: aliases, CVSS vector, weaknesses, affected ranges, references and the source with its license.

The advisory text comes from a public source and is untrusted, so Quader formats it the way it formats a package's README: headings, lists and code show as formatted text, and anything that could run (scripts, event handlers, unsafe links, images from other sites) is removed. References are links only for addresses that start with http or https; they open another site in a new tab. **Where else is it used?** opens the advisory page, which lists every finding of the advisory that you may read, across repositories and versions.

When the download of the version is refused, a banner at the top says so: **Downloads of the package@version are blocked in the repository**, with the reason. A block for a malicious package is lifted by dismissing the finding. A block set in triage shows who set it, when, and their comment.

## Triage

Triage needs the permission `vulnerabilities:triage`. Without it the actions, the selection column and the bulk action are not shown, and the API refuses the request anyway. The roles admin, auditor and security-admin hold the permission, and you may only triage findings you may read.

| The finding is | Actions |
|---|---|
| **Needs triage** | **Confirm**, **Dismiss** |
| **Confirmed** | **Block downloads**, **Dismiss**, **Mark as needs triage** |
| **Blocked** | **Lift block** (back to confirmed), **Dismiss** |
| **Dismissed** | **Confirm**, **Mark as needs triage** |
| **Resolved** | None. Quader resolves a finding when the version is no longer affected, the advisory is withdrawn, the version is removed or scanning is switched off, and detects it again if it returns |

Every action opens a dialog. **Dismiss** asks for a reason (**Not exploitable**, **False positive**, **Risk accepted**, **Mitigated elsewhere** or **Test code only**). You can add a comment of up to 4,000 characters; it stays in the history of the finding.

**Block downloads** is set on a confirmed finding only. Before it is set, the dialog names the repository: every client of that repository, and of the virtual repositories that contain it, is refused the version with a 403 answer until the block is lifted. The block applies to that repository only; the same version in another repository has a finding of its own. A dismissed finding never blocks.

If someone else changed the finding while you had it open, the change is refused with **Changed by someone else since you opened it**; the page then shows the current state and you can act again.

**Several findings at once.** With the permission, the list has a selection column. Select rows, or **Select all loaded findings**, then **Change status**. Choose the status, a reason for **Dismissed** and a comment. The dialog then reports one result per finding: **Changed**, **Unchanged**, or the reason a finding was refused, for example that a block needs a confirmed finding. The other findings are changed regardless.

## Grades

Lists and the page of a version show a version as a **grade**: a shield with a letter and beside it the number of open findings
and how many of them have a fix, for example the shield **E** and **1,145 findings · 112 fixable**, or **OS end of life** for an
image whose operating system is no longer supported. Point at the grade, tap it or reach it with the keyboard to open its details:
the rule of the letter and every count, then when, by what and against which data it was checked. The card on the
**Vulnerabilities** tab of a version names the count that decides the letter, for example **13 Critical**. A finding has a fix when its
advisory names a version that is no longer affected. The grade comes from the version's open findings; a dismissed or resolved
finding does not count.

What the details say of the check:

- **An image** is scanned by `vuln-scanner-trivy` against a vulnerability database of a date. The details name **Scanned** (how long ago,
  with the date and time), **Scanner** with Trivy's version, **Database then** (the date the database of the scan was built), **Database
  today** (the date of the database in use and when Quader fetched it) and **How current**: **Under today's database**, or **Under a
  database 6 days older**, which means the image waits for its scan under the new database; every image is scanned again after each new
  database, about every six hours. Of an image of several platforms, the platform scanned longest ago speaks for the grade. The
  databases' digests are under **Technical details**. At a Bastion a version's page says the same without Trivy's version and without
  when the installation fetched today's database; a grade in a list there shows the rule and the counts only.
- **A package** names no scanner: it is checked against the advisories of a time, **Checked against the advisories of** that time, from
  the GitHub Advisory Database and OpenSSF malicious-packages through osv.dev. Its grade is computed again from today's advisories every
  time it is shown.
- **N/A** says why the version is not checked and what comes.

| Grade | When | The rule under it |
|---|---|---|
| **S** | Checked, and no open finding of any severity (an image: and its operating system is still supported) | No known vulnerabilities |
| **A** | Only Low or Unknown findings, at most 10 | Only Low or Unknown, at most 10 |
| **B** | Medium findings and nothing worse, or more than 10 Low or Unknown | Medium found, no High or Critical; More than 10 Low or Unknown |
| **C** | High findings and no Critical; also an image whose operating system has reached its end of life, however few findings it has | High found, no Critical; OS end of life: no more security updates, the scan may miss vulnerabilities |
| **D** | 1 to 5 Critical findings | 1 to 5 Critical |
| **E** | More than 5 Critical findings | More than 5 Critical |
| **N/A** | Not checked. The word beside the shield says why, and its sentence (open the grade's details, or open the version) says what comes: **Queued** (the image waits for its scan, since the time named) and **Scanning** pass on their own; **No scanner**, **No database** and **No advisory data** wait for what the installation lacks and pass once an administrator provides it; **Scan failed** is tried again, or waits for an administrator to raise the limits or for a release that reads the image (the code is under **Technical details** on the version's page); **Scanning off**, **Not matched**, **Internal**, **Not scanned** and **Not an image** are settings or what the artifact is, and do not change by themselves. **Not scanned** says the reason of the package type: no public advisory source lists Ansible collections by version; Debian's advisories name source packages and releases, and matching a package against them is not built yet; a file of a generic repository has no package name and version an advisory could name | Why it is not checked, and what comes |

A version held by several repositories you may read shows the worst of their grades. A package in a list shows the grade of its
latest version: an older version you pin can be worse, so look at the versions table of the package before you keep an old one.
Sorting it by **Vulnerabilities** twice lists the worst versions first. If the installation does not scan, no grades are shown at
all. Without signing in you see the grades of what is **Public**; see [Without signing in](#without-signing-in).

## On the page of a version

The line under the version's name shows its grade with the number of findings and how many have a fix; select it to open its
details, whose last line, **Show the findings**, opens the **Vulnerabilities** tab. A version that is checked opens on that tab.

The **Vulnerabilities** tab of a version shows, per repository you may read that holds the version, a card: the grade and
its rule, the open findings as the severity bar, and a line of facts. For an image the facts are its operating system, **end of
life** when it has reached it, and **Scanned** with when; for a package, **Checked** with when its advisory data was synchronised.
A time reads as "3 min ago" with the date and time in brackets. The last fact, **Findings in** and the repository, opens the report
with the findings of this version in that repository, the dismissed ones too. Below the card come whether the download is blocked
and why, how many open findings there are, and the open findings with severity, identifier, status and fixed versions, the worst
first, 25 at a time; **Load more** adds the next 25. Select a segment of the card's bar to see only the findings of that severity;
**Show all** returns to all of them.

The versions table of the package shows the grade of each version. The page of a version reads **Blocked in** and the repository
when the version is blocked there.

A repository can refuse what it cannot check yet. The reason then says what is missing, and a sentence after it what happens next: for a
package **advisory data not yet available**; for an image **the image has not been scanned for vulnerabilities yet** (it can be pulled once
its scan has finished, usually within a minute), **the vulnerability scan of the image did not finish and is tried again**, **the image
exceeds the limits of the scan and cannot be scanned** or **the scan could not read the content of the image** (these two need an
administrator), or **no vulnerability database for images has been imported yet**. A client that pulls or downloads it is told the same.

## Without signing in

A visitor who has not signed in sees the vulnerabilities of what is **Public**, so that everyone can judge the images and packages an
organisation hands out:

- every grade, in the lists, the versions tables and the line under a version's name;
- on the **Vulnerabilities** tab of a version the card of each public repository that holds it, and its open findings: severity and
  score, the identifier with its aliases, **Malicious** and **Known exploited** where they apply, the summary, for an image the packages
  inside it that are affected (**In** xz 5.6.0-r0 → 5.6.1-r2), and the fixed versions. The identifier opens the page of the advisory,
  with its description, references and the public versions it affects. A repository with more than 1,000 open findings of a version
  lists the worst 1,000 and says so ("1,000 of 1,234 open findings shown");
- why a version is not checked, in general words: **Not checked yet**, **Not checked**, or the reason of the package type.

A visitor does not see a finding that was dismissed or resolved, its status, who triaged it, a comment or a history, the reason the
installation has not checked a version yet, or anything of a repository that is not **Public**. The report of a project, a finding's own
page and every action need a sign-in. An administrator decides what is **Public** ([Visibility levels](../administer/permissions.md#visibility-levels)).

## Advisory sources

If you may read the settings, the button **Advisory sources** beside **Export CSV** at the top of the report opens the table of sources: per source and ecosystem its mode, whether its data is current or stale, when it was last synchronised, the failed runs in a row with the last error, the number of records, rejected records and ranges Quader cannot compare, and the next run. With the permission to change settings you can start a synchronisation from there.

A source in the mode **Mirror repository** reads its files from a generic local repository instead of the network, for installations without internet access. The screen shows the commands that download each file on a connected machine and upload it to that repository, which the commands name (the setting `vulnerabilities.sources.<source>.repository`, the repository's qualified name `<projectKey>/<repoKey>`).
