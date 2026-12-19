# Repositories

Find a repository, read what it holds and how your client reaches it, and see what each class lets you do.

![A repository of container images: each image with its latest tag, vulnerabilities and malware scan, Pull at its row, Set up client at the top](../shots/repository-images.light.png)

## Repository classes

A repository is local, remote or virtual; the class is chosen when it is created and never changes.

| Class | Holds | You |
|---|---|---|
| **Local** | What your teams publish or upload | Read; publish or upload with the permission |
| **Remote** | A cache of an upstream registry, filled when a client first asks | Read; Quader fetches for you and serves the cache while the upstream is down |
| **Virtual** | Nothing of its own: its members, in an order an administrator sets | Read through one address; a publish goes to its deployment target, a local member |

| Format | A local repository refuses |
|---|---|
| npm, NuGet | A version number that was published or deleted before; NuGet accepts the identical package again |
| Debian | Other bytes for the same package, version and architecture; the same bytes only add suites and components |
| Generic | Nothing: other bytes at a path replace the file, for holders of the overwrite permission |

A remote keeps serving what it cached when its upstream deletes it, unless an administrator chose otherwise. When Quader notices the
deletion while it fetches anyway, the version carries **No longer upstream**; pointing at the mark shows the date. Quader never asks the
upstream only for this, so the mark can come late, and a Debian or generic remote never shows it. Opening a package
or version of a remote renews the upstream's page of it in the background once the stored one is older than the metadata period. A new
mark, yank or deprecation then shows by itself a few seconds later. Through a virtual repository you
read only the members you may read; a name a local member claims is served only from it, so a public package never replaces an
internal one. [Managing repositories](../administer/repositories.md) has the settings of each class.

## The project Upstream

The built-in project **Upstream**, first in the list of projects, holds the public registries Quader offers to every project, such as
`upstream/npmjs` and `upstream/docker-hub`. You see those an administrator switched on whose level admits you, and use them like any
remote repository. One that is off is listed nowhere, for administrators neither; a virtual repository skips it.

**System repositories**, closed below the registries, holds `scanner-grype`, `scanner-trivy` and `clamav`, the databases of Quader's scanners. They
are always Private, offer no **Set up client**, and answer `404` to every client.

## Keys and addresses

A repository is named by its project's key and its own: `web/npm-internal`. Its key is unique within the project, never renamed, 2 to
64 lower-case letters and digits, separated by `.`, `_`, `__` or any number of `-`, starting and ending with a letter or digit.

| Format | Address for your client | Raw files |
|---|---|---|
| npm | `https://quader.example.com/api/npm/<project>/<key>/` | `/files/<project>/<key>/` |
| NuGet | `https://quader.example.com/api/nuget/<project>/<key>/v3/index.json` | `/files/<project>/<key>/` |
| OCI | `quader.example.com/<project>/<key>/<image>:<tag>` | `/files/<project>/<key>/`, download and delete |
| Debian | `https://quader.example.com/api/deb/<project>/<key>/` with a suite | `/files/<project>/<key>/`, download and delete |
| Ansible | `https://quader.example.com/api/ansible/<project>/<key>/` | none |
| Generic | `https://quader.example.com/files/<project>/<key>/` | the same |

The raw files of a virtual repository of a package format are the files its members store: the first member that holds the file and that
you may read serves it. Nothing is fetched from an upstream there; a file no member has stored yet comes through the client address.

**Set up client** shows the address with this installation's host and your client's configuration
([Connecting a package client](../formats/client-setup.md)). A repository moved to another project changes its address; the old one
answers `404`.

## What you see

Quader shows only what you may read: any other repository is listed nowhere and answers `404`, or `403` where an administrator chose not
to hide it. Its page then reads **Not found, or no access** for a `404`, which never says which, or **No access** for a `403`. It
shows the repository by itself once you may read it.

| What you hold | What you see and do |
|---|---|
| A role in the project | **Reader** reads, **Developer** also publishes, **Maintainer** and **Owner** also replace, delete and manage ([Projects](../administer/projects.md)) |
| A grant on a repository | Read, deploy, overwrite or delete on the paths and packages it names |
| Only the level | **Internal** admits everyone signed in but external users, **Public** everyone; a list of repositories shows it in its column **Visibility** |
| Nothing, without signing in | Public projects and repositories, read only |

A repository's wiki, its README and documentation, can have a lower level than the repository, so a package may install and show no
README. Ask an Owner of the project for what you miss.

## The content of a repository

Open a repository from the project's **Repositories**, from **Your work › Repositories**, or through the search. Their column **Size**
is what the repository holds, gross: every file in full, also where Quader stores the same content once for several repositories; it
follows an upload or a deletion at once. Where the repository has a storage quota the column shows a meter, and its page shows a line once
it or its project holds 80 % of its quota ([Storage quotas](../administer/storage-quotas.md)).

| Part | What it does |
|---|---|
| **Set up client** | The address and your client's configuration; not on a disabled repository, nor on a system repository while it serves no client |
| **Settings** | The repository's settings, or its facts if you may use it but not read its configuration |
| **More actions** | **Files**, the raw files ([Files](../formats/files.md)), **Vulnerabilities**, and in a local repository the [**Trash can**](trash-can.md) |
| The list | **Images**, **Packages** or **Files** with a filter; a row opens on its ten newest versions, highest first, and **All N versions** |
| The terminal sign (**Pull**, **Install**), **Download** | The command for that version, a tab per client, without credentials ([The command of a version](packages.md#the-command-of-a-version)) |
| **Upstream**, **Downloads** | A remote's tabs: what the upstream offers and what this repository delivers ([Curating a remote repository](../security/remote-curation.md)) |
| **Details** | The other addresses with copy buttons, what a remote caches, what a virtual repository resolves from |

An image's row is one image with all its tags (`5.4.7 · 5.4 · 5 · latest`). A remote lists only what clients or a mirror fetched;
a virtual repository lists what its members hold. The **Security** column shows the [grade](../security/vulnerabilities.md#grades)
and the open findings, and under them the [malware scan](../security/malware-scanning.md). Sorting by it orders the whole list by grade,
the worst first or last; a package whose grade is not stored yet (seconds after a push or a scan) comes last. An empty repository says who fills it.

## Distribute a repository through a Bastion

**Who:** the project's Owner, or the permission to write repository configuration

A Bastion serves chosen repositories to the internet or a partner. **Settings › Visibility › Bastions** lists the Bastions an
administrator allowed for the project: tick them and **Save changes**. The page says what each one sends out beyond the level.
Readers see a tower beside the repository's level, which names the Bastion and its address ([Bastion](../bastion/what-a-bastion-is.md)).

## Guides

**Guides** in the side bar and the user menu shows a tile per package type. A tile lists the repositories of that type you may use,
each with **Set up client**, and the guide of each kind of repository for when you have none yet. A guide never contains a token: its snippets
read `QUADER_TOKEN` from the environment.
