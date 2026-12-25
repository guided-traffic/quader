# Packages and versions

Find a package across a project's repositories, open a version's documentation, files and vulnerabilities, and copy its install command.

## The Packages list

**Packages** in a project's side bar lists every package of the project's repositories you may read, once however many repositories
hold it, counted only from the versions you may see. Generic files have no package names: they are on the repository's page.

![The Packages list with a row's Install panel open: the repository, the client tabs and the command](../shots/packages-install.light.webp)

| Control | What it does |
|---|---|
| **Filter packages** | Keeps the packages whose name or description holds the text |
| **Filters** | A panel: **Package type**, **Repository** (a virtual one stands for its members), **Keyword**, **State** (**Deprecated only**), **Created** (a period); each set filter becomes a chip |
| A row | Name, format and description; **Latest**, the latest version, with when it was published under it |
| The headings **Package**, **Latest**, **Security** | Sort the whole list (**Latest** by its time); a second click reverses (**Security** twice for the worst first). A namespace's page and a repository's list sort alike; the search's packages by best match or **Security** |
| **Recently opened** | Your last 10 packages, in this browser |
| **Saved views** | Up to 8 named filters and sorts, in this browser; **Make default** opens **Packages** with one |
| **Security** at a row | The latest version's [grade](../security/vulnerabilities.md) and under it its [malware scan](../security/malware-scanning.md); open either for its details. Without grades the column is **Malware scan** |
| The terminal sign at a row (**Install**, **Pull**) | The command of the latest version ([below](#the-command-of-a-version)) |

Filters, sort and tab stand in the address, so a link shows the same list.

## A package's page

The address is `/ui/<locale>/projects/<project>/packages/<format>/<name>`.

| Format | The name opens |
|---|---|
| npm, NuGet, Ansible | The newest version (no pre-release, unless there are only those) on its **README** or **Documentation**; the button with the version lists the ten newest and **All N versions** (`…/<name>/-/versions`) |
| Every other format | The table of every version |

The table lists the versions you may see, highest first, 50 at a time. **Filter versions** matches a version or a tag
(`4.0`, `rc`, `latest`); sort by a heading, **Security** twice for the worst grade first.

| Column | Shows |
|---|---|
| **Version** (**Tag** for an image) | Opens the version; npm tags and **Pre-release** as badges; under it the size (beside an image's digest), **≥** where an image's platforms are fetched in part, a dash before any |
| **Security** | The [grade](../security/vulnerabilities.md#grades) with the open findings and how many have a fix, and under it the [malware scan](../security/malware-scanning.md); a [format without grades](../security/vulnerabilities.md#what-quader-checks) shows **Malware scan** |
| **Published** (an image's **Pushed**, **Copied**, **Fetched**) | When; point at it for the exact time |
| **Last download** | When and how often clients fetched the version's installable file (tarball, package, image manifest), not its metadata |
| **Repositories** | Which hold it, where rows differ |

An image's row is one image with its tags (a version, its short forms, `latest`, a commit tag), led by the highest version, and
its signature badge.

**Details** at the end name the package's owners in each local repository that checks package ownership: only they and whoever
manages the repository publish its next version. An owner who may publish, or a manager, adds or removes owners; only a manager
releases the last. They also open **Who may publish the next version**: each person,
group, account and CI mapping with the right, and why. A namespace's page names a reservation's owners and lists who may start a new name.

## A version's page

`…/<name>@<version>` points at this version.

![An npm version's page: the head with its facts and links, the tabs, the README](../shots/package-version.light.webp)

The head holds the version switch and **Install** or **Pull**; where no client can install it, a sentence says why. Under the name
stand the facts (grade, published, size, last download, licences) and the declared links, opening in a new tab. It also says
**Runs a script of the package when it is installed** (npm), **Deprecated.**, **Blocked in** a repository, or **Malware found in** a
file, each with its reason. Its menu offers **Copy to…**: the version, if you could download it, into another repository you may
deploy to, for [formats with **Copy and move**](../reference/formats.md#packages-and-versions). Copying out of a remote
hides none of the package's other versions.

| Tab | Shows |
|---|---|
| **README** | The version's README, rendered without anything runnable, its code without invisible direction marks; external images only from allowed sites; long ones shortened |
| **Vulnerabilities** | Per repository, the grade card and the open findings, worst first ([Vulnerabilities](../security/vulnerabilities.md)) |
| **Files** | Each file with its size, its SHA-256 and SHA-1 behind the fingerprint button (each copyable), malware scan state and **Download** |
| **Signatures** | The version's signatures and whether they verify ([Signatures](../security/signatures.md)) |
| **Details** | Description, keywords, dependencies, **Used by**, an image's platforms, the format's own facts, authors, and the repositories that hold it |

**Used by** ([which formats](../reference/formats.md#packages-and-versions)) lists the packages you may read that depend on the package, each by its newest version
whose range includes the version on the page. Others carry a mark. **other version**: its range asks for another version, and no version
of it uses this one. **range not read**: the client reads no range in it, such as npm's `latest`. Point at the mark for the range and
the version compared.

## The command of a version

1. Select **Install** (**Pull** for an image) in the head, or the terminal sign at a row.
2. Under **Repository**, choose where to install from; Quader offers only repositories that deliver the version and preselects a virtual
   one. Under **From**, choose this installation or a Bastion that distributes the repository.
3. Choose your client's tab (such as **npm**, **pnpm**, **Yarn Berry**; **.NET CLI**, **Visual Studio**; **Docker**, **Podman**), then
   copy the command.

The command holds no token: **Set up client**, at the end of the tabs, configures your client once
([Set up a client](../formats/client-setup.md)). When a remote's rules do not deliver the version, a note names the
repository, the reason and its tab **Upstream**.

## Deprecated, yanked and unlisted versions

A deprecated version still installs; every list marks it **Deprecated** (Composer: **Abandoned**, pub: **Discontinued**), its tooltip the publisher's
message. A NuGet version can also be **Unlisted**: hidden from search, installed when asked for exactly. A version of a format that
yanks is **Yanked** (pub and Go: **Retracted**): still found and downloaded, installed only when asked for exactly (Hex: **Retired**, still installed); the mark and banner show the reason.

**Who:** the deploy permission on the package, and its ownership where it has owners

On a version of a local repository, the head's menu offers **Deprecate version** (npm, NuGet, Helm), **Deprecate collection** (Ansible),
**Mark as abandoned** (Composer) or **Mark as discontinued** (pub). A format that yanks has **Yank version** (pub: **Retract version**, Hex: **Retire version**)
with an optional reason. Both can be changed and undone.

| Format | You enter | Clients |
|---|---|---|
| npm | A message | `npm install` warns; a range picks a version that is not deprecated |
| NuGet | Reasons, a message, the package to use instead | Visual Studio and `dotnet list package --deprecated` show the reasons and the alternative |
| Ansible | A message, or Galaxy's `PATCH` | Shown on Quader's pages only |
| Helm | Nothing: the flag alone | The index carries it; no client prints it |
| Composer | The package to use instead, for the whole package | Composer warns at every install |
| pub | The same | `dart pub get` shows it as discontinued, with its replacement |

`npm deprecate` sets the same message; a Helm chart is also deprecated by `deprecated: true` in its `Chart.yaml`. npm distribution tags
change with your client (`npm dist-tag add @team-a/ui@1.4.0 next`), with the same permission.
