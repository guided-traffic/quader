# Curating a remote repository

Choose what a remote repository delivers of its upstream, ask for a package that is missing, and read why a client was refused.

![The tab Upstream of an npm remote with a package opened: its versions with their state, the rule that decided it and the cache](../shots/remote-upstream-package.light.webp)

## What a remote repository delivers

**Who:** Maintainers and Owners of the project and administrators set rules; whoever may download from the repository asks
**Formats:** all; [generic](../formats/files-remote-and-virtual.md) by paths, without requests

Every remote repository has a delivery mode, set in the section **Delivery** of its settings
([Managing repositories](../administer/remote-repositories.md#delivery-of-a-remote-repository)).

| Mode | A client gets |
|---|---|
| **Everything except what is blocked** (default) | every package and version no rule blocks |
| **Only what is allowed** | only what a rule allows; readers ask for the rest on the tab **Upstream** |

A rule allows or blocks a name pattern, a package with every version, or one exact version. The narrowest
rule decides; at equal width a block wins:

```mermaid
flowchart TD
  accTitle: Which rule decides
  accDescr: The rule for the version decides first, then the rule for the package, then a rule for a name pattern; at equal width a block wins; without a rule the mode decides.
  A[A client asks for a version] --> V{A rule for<br/>this version?}
  V -- no --> P{A rule for<br/>the package?}
  P -- no --> S{A rule for a<br/>name pattern?}
  S -- no --> M[The mode decides]
  V -- yes --> R[That rule decides]
  P -- yes --> R
  S -- yes --> R
```

| Format | A name pattern |
|---|---|
| npm | `@acme/*`, a scope |
| NuGet | `Contoso.*`, an ID prefix |
| OCI, Ollama | `library/*`, a namespace |
| Ansible Galaxy, VS Code extensions | `community.*`, a namespace |
| Terraform | `registry.terraform.io/hashicorp/*`, a namespace |
| Hugging Face | `Qwen/*`, an organisation |
| Go | `golang.org/x/*`, a module path |
| Maven | `org.apache.maven:*`, a group |
| Composer | `symfony/*`, a vendor |
| Debian, Alpine, RPM, Conda, Conan, CRAN | `lib*`, a name prefix |
| PyPI, Helm, Cargo, RubyGems, pub, Hex | `django-*`, `serde_*`, a name prefix |
| Generic | `nightly/**`, a folder |

The rules apply before a fetch, when a stored file is served, and in the version lists, so a range resolves to the
newest delivered version. Rules bind administrators too. Through a virtual repository a
refused package counts as not found in that member.

> [!NOTE]
> Allowing is not releasing. A version the malware scan, the vulnerability block or the signature check refuses stays refused
> until an auditor releases it; the tab says which one.

> [!WARNING]
> Debian and RPM remotes pass their upstream's metadata unchanged: APT, dnf and zypper list every package; only the download is
> refused. A virtual repository over one lists only what the rules deliver, from its next build on. A folder whose build fails
> keeps its last list until it builds again; a refused package is not delivered, whatever a list names.

With the checksum policy `ignore` or `pass-through`, a remote that stores no packages decides an RPM or a Debian package by the
upstream's list alone: Quader does not check the file against it.

Before **Only what is allowed** is saved, Quader offers, ticked, to allow every stored package no rule allows.
Back to **Everything except what is blocked**, the allow rules stay.

## The tab Upstream

**Who:** every signed-in reader, for the packages they may read

| Part | What it does |
|---|---|
| The line at the top | Names the mode; **Change** opens **Delivery**, **Rules** the rules |
| **Search the upstream** | Asks the registry (npm, NuGet, Ansible Galaxy, Hugging Face, Cargo, Composer, RubyGems, pub, Conan, Docker Hub, Quay); Debian, RPM, Alpine, Helm, Conda and CRAN search their indexes, Debian's **Names only** names alone |
| **Look up by exact name** | Opens one package by name, a pasted install command or its page: the only way on ghcr.io and GitLab and for a package a search withholds |
| Levels | A Debian remote's suites and components; type an npm scope or a Docker Hub namespace to open it |
| A package's row | Newest version, state (**Delivered**, **Allowed**, **Blocked**, **Not allowed**, **Requested**) and **Stored** |
| An opened package | Its versions, newest first, 100 a page: published, size, state, deciding rule, cache state, verdicts, download button |
| What the registry tells | For npm, NuGet, Ansible Galaxy and Hugging Face before a version is stored: deprecation, licence, links, **README** and **Dependencies**, read live, not kept; for NuGet and Galaxy a button beside the heading shows an older version's README |

Where only allowed packages are delivered, other readers see those and a count; one they look up that is not allowed offers only
**Request every version**. A search, level, lookup, request or client's query naming what a block protects (`acme` of `acme/*`)
is not sent to the registry.

### When the registry has no search

Terraform, Go, Maven, PyPI, Ollama, ghcr.io and GitLab answer no search, so the field is **Look up**:

![A Terraform remote's tab Upstream: the links to the registry's searches and the guide under the field, open](../shots/remote-upstream-name-guide.light.webp)

| Part | What it does |
|---|---|
| **Search … on** *the registry's site* | Opens the registry's search in a new tab with your text, unless a block or claim protects a name here |
| **How to find a package's name** | Where the site shows the name, and the forms with an example each |
| "The upstream has no package named …" | The registry lacks it: check the name there |
| "The lookup does not read this name" | The name has none of the forms listed |
| "Quader has not read a package index …" | Debian, RPM, Alpine: click **Read the package index of …**, or a client's install reads one |
| "Reading the package index of … failed" | The lookup left that index out: **Try again** reads it |

### npm tags

An npm tag such as `latest` stands as a badge on its version's row; **Filter versions and npm tags** finds it.

## Ask for a package

1. On the tab **Upstream**, look up the exact name.
2. Where you may download it, select **Request** for a version, or **Request every version**, and say why.
3. Follow the request under **Your requests**: **Waiting for a decision**, **Allowed** or **Declined** with the reason. **Withdraw** takes back an open one.

Quader usually fetches and scans it at once, on your download budget; you see it, layers included, once allowed.

## Allow and block

**Who:** Maintainers and Owners of the project and administrators

| Control | What it does |
|---|---|
| **Requests** | Every open request with its notes, refused clients and examination; **Allow…** writes a rule if the upstream has the package; **Decline…** takes a reason and discards what was fetched |
| A version's switch | On delivers the version. Quader writes a rule only where your choice differs from the package's, and removes it when you switch back |
| The package's switch | Decides every version without a setting of its own, future ones included; asks before resetting those |
| **Limit versions…** | Delivers a range: from a version on, up to one (**included** or **below it**), or between two |
| **Rules** | The rules and notes; adds a name-pattern rule, removes rules |

Versions compare in the format's order. A tag such as an image's `latest` lies outside every range:
switch it on in its row if clients pull it. Downloading ahead and keeping in sync:
[Downloads into a remote's cache](../administer/remote-downloads.md).

## What your client shows when the rules refuse

The client gets `403` with the code `not_allowed_in_repository` and a text that names package, version, repository, reason and
where to ask: `left-pad any version is not allowed in web/npmjs: this repository delivers only what is allowed. Ask
for it at https://quader.example.com/ui/projects/web/repositories/npmjs/upstream?name=left-pad`.

A refusal is never cached: an allow reaches every client within seconds, through a Bastion too. Measured on 2026-11-24:

| Client | Prints | Exit |
|---|---|---|
| npm 11 | `npm error 403 403 Forbidden - GET <address> - <text>` | 1 |
| .NET SDK 10 | `warning : <text>`, then `error NU1301`, after a retry of about 6 s | 1 |
| Docker 29 | `Error response from daemon: error from registry: <text>` | 1 |
| APT 3.0 | `E: Failed to fetch <address>  403  Forbidden`, without the reason | 100 |
| ansible-core 2.21 | `[ERROR]: … (HTTP Code: 403, Message: <text> Code: not_allowed_in_repository)` | 1 |

Through a virtual repository the client gets the first member's refusal only when no member serves the package. To ask for it,
open the address in the text and select **Request**.
