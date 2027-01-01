# Vulnerabilities

See which stored versions an advisory or a malicious-package report affects, read a version's grade, and confirm, dismiss or block findings.

## What Quader checks

| What | Checked how | Against |
|---|---|---|
| npm, NuGet, PyPI, Go, Maven, Cargo, Composer, RubyGems, pub, CRAN, Hex and [VS Code extension](../formats/vsx.md#signature-advisories-and-malware) versions | By name and version, files unopened, on storing and whenever advisory data changes | The advisories of osv.dev (GitHub, OpenSSF malicious-packages, RustSec, Drupal, R Consortium, Erlang Ecosystem Foundation), the CISA list of exploited vulnerabilities ([Advisory sources](vulnerability-sources.md)) |
| Debian packages | By source package and version in the suite's release, at the same times ([Debian](../formats/apt-packages.md#vulnerabilities)) | Debian's advisories through osv.dev, the CISA list |
| Alpine packages | By origin and version in the release the directory names ([apk](../formats/apk-packages.md#vulnerabilities)) | Alpine's SecDB through osv.dev, the CISA list |
| RPM packages of Rocky Linux, AlmaLinux or openSUSE | By name and version in the release ([RPM](../formats/rpm.md#vulnerabilities-and-cleanup)) | The distribution's errata through osv.dev, the CISA list |
| Container images | The packages `vuln-scanner-grype` or `vuln-scanner-trivy` found, compared again with each new database, about every six hours | Grype's or Trivy's database |
| Every other format ([What works with which format](../reference/formats.md#security-and-access)), OpenWrt, NuGet remotes of the PowerShell Gallery or Chocolatey | Not checked: no public source lists them by name and version | — |

Versions compare as the format orders them: Maven's `1.0` equals `1.0.0`. A match is a **finding**: one advisory affecting one stored
version in one repository. You see those of repositories you may read; auditors see every project's on the
[Security dashboard](security-dashboard.md). A remote shows findings of a name
[claimed](../administer/repositories.md#protection-against-dependency-confusion) format-wide only to holders of **manage**.

## The report

**Who:** every member who may read the project's repositories

Select **Vulnerabilities** in a project's side bar.

![A project's Vulnerabilities report: the severity bar, the counts and the trend of the open findings](../shots/vulnerabilities-report.light.webp)

| Part | What it shows |
|---|---|
| Severity bar | The open findings (needs triage, confirmed, blocked) from **Critical** to **Unknown**; each segment filters the list |
| **Malicious**, **Needs triage**, **Blocked versions** | Filter the list |
| **About these counts** | Which repositories are scanned, hold only internal names, wait for data or are not covered; *Advisory data not current* when data is stale |
| Trend | Open findings per day over 30, 90 or 365 days; **Show as table** for the numbers |
| List | Per finding: severity and status (and [EPSS](vulnerability-sources.md) where on), identifier (**Malicious**, **Known exploited**), package with version and repository, fixed versions, detection time |
| **Filter findings**, **Filters** | Search name, identifier, summary or CVE; by severity, status, repository, format, advisory or alias, fix, block and dates |
| **Export CSV** | The current filter's rows, CVEs included; refused above the installation's size bound |

A link keeps filters, sort and the trend's period.

A finding's page shows its history and the advisory (aliases, CVEs, CVSS vector, affected ranges, references, source, licence),
rendered inert. **Where else is it used?** lists its findings you may read. An advisory with no finding you read opens only if you
read every repository.

## Triage

**Who:** holders of `vulnerabilities:triage` (admin, auditor, security-admin), for findings they may read

| The finding is | Actions |
|---|---|
| **Needs triage** | **Confirm**, **Dismiss** |
| **Confirmed** | **Block downloads**, **Dismiss**, **Mark as needs triage** |
| **Blocked** | **Lift block**, **Dismiss** |
| **Dismissed** | **Confirm**, **Mark as needs triage** |
| **Resolved** | None: set when the version is no longer affected, the advisory is withdrawn, the version is removed or scanning is off; reopened if it returns |

**Dismiss** takes a reason (**Not exploitable**, **False positive**, **Risk accepted**, **Mitigated elsewhere**, **Test code only**); a
comment of up to 4,000 characters stays in the history. **Change status** changes ticked rows and reports each result.

**Dismissed for** sets how long: **Permanently**, **30 days**, **90 days**, **1 year** or **Until a date**. It starts at
**90 days** for **Risk accepted**, else **Permanently**; meanwhile the status reads **Dismissed until**. Then, within the hour, the
earlier status returns: a blocked version is refused again, the finding counts in the grade, the history says **Dismissal ended**.
Nobody is told beforehand.

> [!WARNING]
> **Block downloads** refuses the version with `403` to every client of that repository and the virtual repositories over it.
> A malicious package is blocked without triage; dismissing its finding lifts the block.

Changing a finding changed meanwhile is refused; the page shows its state.

## Grades

A version shows a **grade**: a shield with a letter, the number of open findings and how many have a fix, such as **E · 1,145 findings
· 112 fixable**. Open it for its rule, counts and what checked it against which data. Dismissed and resolved findings do not
count.

| Grade | When |
|---|---|
| **S** | Checked, no open finding; an image's operating system and a package's runtime still supported |
| **A** | At most 10 Low, None or Unknown, nothing worse |
| **B** | Medium and nothing worse, or more than 10 Low, None or Unknown |
| **C** | High and no Critical, or an image whose operating system reached its end of life, or a package that runs on no supported release of the runtime it declares (npm's `engines.node`, NuGet's target framework, PyPI's `Requires-Python`, Maven's Java line, Composer's `require.php`, RubyGems' `required_ruby_version`) |
| **D** | 1 to 5 Critical |
| **E** | More than 5 Critical |
| **N/A** | Not checked; the word beside it says why |

| N/A says | Passes |
|---|---|
| **Queued**, **Scanning** | On its own |
| **No scanner**, **No database**, **No advisory data** | Once an administrator provides it |
| **Scan failed** | Tried again, or waits for raised limits; its details say why, **Technical details** the code |
| **Scanning off**, **Not imported**, **Not matched**, **Internal**, **No release**, **Not scanned**, **Not an image**, **No packages found** | Never by itself: a setting, or what the artifact is |

**No packages found**: often an image of one program, of which the scan says nothing; **C** past its OS's end of life. It can be pulled.

An unchecked format keeps N/A, with **runtime end of life** beside it once that ended: Ansible's `requires_ansible`, Helm's
`kubeVersion`, Terraform's `required_version`, Conda's Python. A NuGet target such as `net6.0` whose release ended runs on .NET 10,
uncapped; its card says so.

An image's details name the scanner, its version, the scan's database and today's, and **How current** it is; of several platforms,
the one scanned longest ago decides. A package's grade is computed from today's advisories.
A version in several repositories shows the worst grade, a package in a list its latest version's.

## A version's tab Vulnerabilities

![A version's tab Vulnerabilities: the card with the grade, the severity bar and the facts, then the open findings](../shots/vulnerabilities-version.light.webp)

One card per repository you may read: grade and rule, severity bar, the operating system or the data's
synchronisation, each declared runtime's end of life (endoflife.date). **Findings in** opens the report for the version. Below: the
block, its reason, the open findings, worst first.

A repository can refuse what is unchecked, and says why:

| Reason | What happens next |
|---|---|
| Advisory data not yet available | Served once the ecosystem is imported |
| Image not scanned yet | Pullable when the scan ends, usually within a minute; a remote first downloads the image |
| The scan did not finish | Tried again |
| Image exceeds the scan's limits | An administrator raises them |
| Image unreadable: an encrypted or EROFS layer, or layers its configuration does not name | Build it again with tar layers |
| No vulnerability database for images | An administrator imports one |

A blocked image is refused everywhere: pull, **Files**, copy, move.

## Without signing in

**Who:** visitors, on what is **Public**

A visitor sees every grade and, on a version's tab, its open findings (severity, identifier, aliases, summary, an image's affected
packages, fixed versions), at most the worst 1,000 per repository. Never shown: dismissed or resolved findings,
statuses, triage, comments, history, why a version is unchecked, anything not **Public**
([Visibility levels](../administer/permissions.md#visibility-levels)).
