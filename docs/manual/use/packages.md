# Packages and versions

Find a package across a project's repositories, open a version's documentation, files and vulnerabilities, and copy its install command.

## The Packages list

**Packages** in a project's side bar lists every package of the repositories you may read, once however many
hold it, counted from the versions you may see. Generic files have no package names: they are on the repository's page.

![The Packages list with a row's Install panel open: the repository, the client tabs and the command](../shots/packages-install.light.webp)

| Control | What it does |
|---|---|
| **Filter packages** | Finds text in names and descriptions |
| **Filters** | A panel: **Package type**, **Repository** (a virtual one stands for its members), **Keyword**, **State** (**Deprecated only**), **Created** (a period); each set filter becomes a chip |
| A row | Name, format and description; **Latest**, the latest version and when it was published |
| The headings **Package**, **Latest**, **Security** | Sort the whole list (**Latest** by its time); a second click reverses (**Security** twice for the worst first). A namespace's page and a repository's list sort alike; the search's packages by best match or **Security** |
| **Recently opened** | Your last 10 packages, in this browser |
| **Saved views** | Up to 8 named filters and sorts, in this browser; **Make default** opens **Packages** with one |
| **Security** at a row | The latest version's [grade](../security/vulnerabilities.md) and [malware scan](../security/malware-scanning.md); open either for details. Without grades the column is **Malware scan** |
| The terminal sign at a row (**Install**, **Pull**) | The command of the latest version ([below](#the-command-of-a-version)) |

A link to the list keeps filters, sort and tab.

## A package's page

The address is `/ui/<locale>/projects/<project>/packages/<format>/<name>`.

| Format | The name opens |
|---|---|
| npm, NuGet, Ansible | The newest version (no pre-release, unless only those exist) on its **README** or **Documentation**; the version button lists the ten newest and **All N versions** (`…/<name>/-/versions`) |
| Every other format | The table of versions |

The table lists the versions you may see, highest first. **Filter versions** matches a version or a tag
(`4.0`, `rc`, `latest`), also one behind **+ more**; a heading sorts (**Security** twice: worst first).

| Column | Shows |
|---|---|
| **Version** (**Tag** for an image) | Opens the version; npm tags and **Pre-release** as badges; under it the size (an image's beside its digest, **≥** when fetched in part, a dash when unfetched) |
| **Security** | The [grade](../security/vulnerabilities.md#grades) with open and fixable findings, and the [malware scan](../security/malware-scanning.md); a [format without grades](../security/vulnerabilities.md#what-quader-checks) shows **Malware scan** |
| **Published** (an image's **Pushed**, **Copied**, **Fetched**) | When; point at it for the time |
| **Last download** | When and how often clients fetched the file (tarball, package, image manifest), not its metadata |
| **Repositories** | Which hold it, where rows differ |

An image's row shows its tags, highest first, and signature badge; **Filter tags** leaves those that match, the
others behind **+N more**. Images with only commit tags stand last, under **Commit tags**.

**Details** at the end name the package's owners in each local repository that checks ownership: only they and whoever
manages the repository publish its next version. An owner who may publish, or a manager, adds or removes owners; only a manager
releases the last. They open **Who may publish the next version**: who, why, and which CI project's jobs. A namespace's page names a
reservation's owners and who may start a new name.

## A version's page

`…/<name>@<version>` points at this version.

![An npm version's page: the head with its facts and links, the tabs, the README](../shots/package-version.light.webp)

The head holds the version switch and **Install** or **Pull**, or why no client can. Below stand
the facts (grade, published, size, last download, licences) and declared links. Then come
the code it runs when installed, built or applied, **Deprecated.**,
**Blocked in** a repository, or **Malware found in** a file, each with its reason. Its menu offers
**Copy to…**: a version you could download, into a repository you may deploy to ([formats with **Copy and move**](../reference/formats.md#packages-and-versions)). A copied Go module may carry
[a note](../formats/go-modules.md#a-versions-page). Copying out of a remote
hides no other version; [publishing your own](#your-own-version-of-a-copied-package) does. A refused copy says why and whether
repeating helps.

| Tab | Shows |
|---|---|
| **README** | The README without anything runnable or invisible direction marks; images only from allowed sites; long ones shortened |
| **Vulnerabilities** | Per repository, the grade card and the open findings, worst first ([Vulnerabilities](../security/vulnerabilities.md)) |
| **Files** | Each file with size, SHA-256 and SHA-1 behind the fingerprint button, malware scan state and **Download**. **Show files** opens an image's uncompressed tar layer; most are compressed |
| **Signatures** | Its signatures and whether they verify ([Signatures](../security/signatures.md)) |
| **Details** | Description, keywords, dependencies, **Used by**, an image's platforms, the format's own facts, authors, and its repositories |

A Debian package's changelog, copyright file and paths omit invisible direction marks and say so.

**Used by** ([which formats](../reference/formats.md#packages-and-versions)) lists the packages you may read that depend on it, each by its newest version
whose range includes this version. Others carry a mark, whose tooltip compares both. **other version**: none of its versions uses this one.
**range not read**: the client reads no range, such as npm's `latest`.

## Your own version of a copied package

Where a repository holds a name only as copies out of a remote, your first version is the name's first publish: if a remote
beside it serves the name, a manager publishes it or claims the name first. By default the virtual repository then offers the local
versions alone. To keep the upstream's, publish under a name of your own, copy the versions you need, or
[pin](../administer/repositories.md#protection-against-dependency-confusion) the name to both members.

## The command of a version

1. Select **Install** (**Pull** for an image) in the head, or the terminal sign at a row.
2. Under **Repository**, choose where to install from; only repositories that deliver the version are offered, a virtual one
   preselected. Under **From**, choose this installation or a Bastion with the repository.
3. Choose your client's tab (such as **npm**, **pnpm**, **Yarn Berry**; **.NET CLI**, **Visual Studio**; **Docker**, **Podman**), then
   copy.

The command holds no token: **Set up client** configures your client
([Set up a client](../formats/client-setup.md)). When a remote's rules withhold the version, a note names the
repository, the reason and its tab **Upstream**.

## Deprecated, yanked and unlisted versions

A deprecated version still installs; every list marks it **Deprecated** (Composer: **Abandoned**, pub: **Discontinued**), its tooltip the publisher's
message. NuGet's **Unlisted** hides a version from search; asked for exactly, it installs. A version of a format that
yanks is **Yanked** (pub and Go: **Retracted**): still found and downloaded, installed only when asked for exactly (Hex: **Retired**, still installed); the mark and banner show the reason.

**Who:** the deploy permission on the package, and its ownership where it has owners

In a local repository, a version's menu offers **Deprecate version** (npm, NuGet, Helm), **Deprecate collection** (Ansible),
**Mark as abandoned** (Composer) or **Mark as discontinued** (pub). A format that yanks has **Yank version** (pub: **Retract version**, Hex: **Retire version**)
with an optional reason. Both can be undone.

| Format | You enter | Clients |
|---|---|---|
| npm | A message | `npm install` warns; a range picks a version that is not deprecated |
| NuGet | Reasons, a message, the package to use instead | Visual Studio and `dotnet list package --deprecated` show the reasons and alternative |
| Ansible | A message, or Galaxy's `PATCH` | Quader's pages only |
| Helm | Nothing: the flag alone | The index carries it; no client prints it |
| Composer | The package to use instead, for the whole package | Composer warns at every install |
| pub | The same | `dart pub get` shows it as discontinued, with its replacement |

`npm deprecate` sets the same message; a Helm chart's `Chart.yaml` may say `deprecated: true`. npm distribution tags
change with `npm dist-tag add @team-a/ui@1.4.0 next`: same permission.
