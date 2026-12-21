# Security dashboard

Read the findings, malware finds and refused signatures of every project in one place, and see which check refuses a download and who releases it.

## Security audit

**Who:** the roles auditor and admin; the role security-admin sees the audit log alone

The side bar outside a project has, under **Your work**, the title **Security audit**. Each entry is shown to the holder of its
permission; for anyone else it is missing and its address answers **Page not found**.

| Entry | Lists | Permission | Explained on |
|---|---|---|---|
| **Security dashboard** | The vulnerability findings of every project | `content:metadata-read` | this page |
| **Malware** | What the malware scan found or could not check | `content:metadata-read` | [Malware scanning](malware-scanning.md#the-finds) |
| **Signatures** | Refused downloads, invalid signatures, signatures of blocked signers | `content:metadata-read` | [Signatures](signatures.md#under-security-audit) |
| **Audit log** | Who did what, searched by person, token or address | `audit:read` | [Audit log](../operate/audit-log.md) |

The role security-admin triages without `content:metadata-read`: it works on the report of each project it may read. The dashboard is no
page of the admin area; its only link there is **Advisory sources**, for holders of `settings:read`. The audit log is the admin area's
too.

## Which check refuses a download

Every download of a stored file passes the same checks: what was found in it first, then the rules, then what is missing. The first
refusal, in the order of the table, answers the client:

```mermaid
flowchart LR
  accTitle: A download's path through the checks
  accDescr: A stored file is refused first for what was found in it (malware, a blocked version), then for the remote's delivery rules, then for what is missing (a required verified signature, a required check that cannot be made); a check still running makes the client wait; otherwise the file is served.
  A[A download] --> F["Found in it?<br/>malware,<br/>a blocked version"]
  F -- no --> R["Refused by the<br/>remote's rules?"]
  R -- no --> M["Missing?<br/>a verified signature,<br/>a possible check"]
  M -- no --> P["A check still<br/>running?"]
  P -- no --> OK[Served]
  P -- yes --> W["Waits, then 503"]
  F -- yes --> X[Refused]
  R -- yes --> X
  M -- yes --> X
```

| Refused because | Code | Passes when | Who |
|---|---|---|---|
| Malware found | `malware_found` | The bytes are released | An auditor or admin, under **Malware** |
| Version blocked | `vulnerability_blocked` | The block is lifted or the finding dismissed | A holder of `vulnerabilities:triage` |
| Not delivered by a remote's rules | `not_allowed_in_repository` | A rule allows it ([Curating](remote-curation.md)) | A Maintainer or Owner of the project, an administrator |
| No verified signature where one is required | `signature_not_verified` | The artifact is released for that repository | A holder of `vulnerabilities:triage` |
| Not checkable for malware where only checked artifacts are served | `malware_not_checked` | The bytes are released | An auditor or admin, under **Malware** |
| Advisory data missing where the repository blocks without it | `vulnerability_data_missing` | The ecosystem is imported | Nobody: the next sync |

What each code tells a client: [Error codes](../reference/error-codes.md#403-forbidden).

## The dashboard

![The security dashboard: the line naming what the counts cover, the severity bar, the counts and the trend](../shots/security-dashboard.light.webp)

It is a project's [Vulnerabilities report](vulnerabilities.md#the-report) over every project, with these differences:

| Part | On the dashboard |
|---|---|
| Counts and trend | Follow only the **Project**, **Repository** and **Format** filters; the line above them says which projects they cover. The search and the other filters narrow the list alone |
| Search | A whole identifier (`CVE-2021-23337`, `GHSA-…`, `MAL-…`) finds its findings and those of every advisory naming it as an alias or among the CVEs it fixes, fast at any size. Other text matches name, identifier, alias or summary, slower on large installations |
| **Repository** column | The project part of a name narrows the list to that project |
| **Export CSV** | Adds a `project` column |

The advisory page's link to all its findings opens the dashboard with the identifier in the search.

### Triage on the dashboard

**Who:** holders of `vulnerabilities:triage`

Tick findings and select **Change status**; a single finding is changed on its own page, where its history is. A block refuses the version
to every client of its repository, in whichever project. Without the triage capability the page shows no action and says so.
