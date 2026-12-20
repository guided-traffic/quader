# Downloads into a remote's cache

Store versions in a remote repository's cache before a client asks, keep packages in sync, and follow the download queue.

## Download ahead from the tab Upstream

**Who:** Maintainers, Owners and administrators; a reader who may fetch a version downloads that one alone
**Formats:** all but generic, which knows no packages ([Generic remote and virtual repositories](../formats/files-remote-and-virtual.md))

On the tab **Upstream** ([Curating a remote repository](../security/remote-curation.md)):

| Control | What it stores |
|---|---|
| A version's download button at the row's end (**Download into the cache**) | That version, charged to your download budget |
| The same button of a version not delivered (**Download for examination**) | Stored and scanned, not served; **Discard** removes it |
| **Download every version…** of a package | The versions of a range: **From version**, **Up to version** (**included** or **below it**), **Include pre-releases**, **At most this many versions** |
| **Download this sub-section…** of a level | The packages of a Debian architecture, an npm scope of the public registry, or an image or Galaxy namespace |
| **Read the index** of a Debian suite, component or architecture, an RPM root or an Alpine directory | No package: the level's signed index, so the lookup and the search find its packages. Charged to you, as an `apt update`, `dnf makecache` or `apk update` would be; the tab shows its progress until it is read ([Debian (APT)](../formats/apt-packages.md#search-the-upstream)). The tab lists RPM's roots and Alpine's directories with **not read yet** beside each one Quader has not read |
| A lookup on a Debian, RPM or Alpine remote | No package: the index of the next suite, root or directory the remote names that Quader has not read, one after the other until one lists the package. A lookup you type reads it at once; one opened from a link offers **Read the package index of …**. Charged to you, as **Read the index** |
| **Try again** at a read that failed | A failed read waits an hour, for a lookup and anyone else; **Try again** starts it now. Charged to you |

**Cache** says **Failed** for a day with its cause, linked to **Downloads**; **Size** says "about" where the upstream rounds.

Both bulk downloads preview the versions and bytes, what is stored and what is not delivered, under bounds you may lower. A
range follows the format's version order; a tag such as `latest` lies outside it.
Pre-releases, marked **Pre-release** on the tab by the format's rule (Maven `6.0.0-M1`,
PyPI `2.0rc1`), are left out unless you tick **Include pre-releases**; the preview counts them.

Every download is a row of the repository's queue. One you start of a delivered version is charged to you; the rest is system work.
What the rules do not deliver is kept for examination and removed after the repository's days (30 unless changed), or at once on a
decline or **Discard**. Through the API: `POST …/downloads` ([Management API](../reference/api.md#remote-curation)).

## Keep in sync

The preview also offers **Keep in sync** beside **Once**: Quader downloads what the bounds take now, then what is new at every interval
of the repository. **Keep this many of the newest versions** and **At most this many GiB** bound it. A sync stores only delivered
versions and removes nothing. An image's tag the publisher moved is downloaded again; the earlier image stays.

An Ollama model's sync finds new tags after the next lookup ([Ollama](../formats/ollama.md#finding-a-model-of-the-library)).

The closed section **Kept in sync** of the settings (`#syncs`) holds what applies to every sync of the repository:

| Setting | Default |
|---|---|
| **Run every this many minutes** | 60; 5 minutes to 30 days |
| **Pause every sync of this repository** | off |
| **Stop at this many GiB stored** | empty: no bound |

A repository keeps at most 100 syncs ([`proxy.downloads`](../reference/configuration.md#proxy)).

## Downloads a client only asked about

A client that asks about exactly one version without downloading it is likely to pull it next, so the remote downloads that version in
the background:

| Format | The request | What is downloaded |
|---|---|---|
| OCI | A tag's manifest (`docker manifest inspect`, `crane digest`), a `HEAD` of a manifest by digest | The image, with the platforms of **Platforms** |
| OCI | A `HEAD` of a blob | The blob |
| Ollama | A tag's manifest | The model's config and layers |
| npm | The document of one version, a `HEAD` of a tarball | The tarball |
| NuGet | A version's registration leaf or `.nuspec`, a `HEAD` of the `.nupkg` | The `.nupkg` |
| Ansible Galaxy | A collection's version document, a `HEAD` of a collection's or a role's archive | The archive |
| Hugging Face | A model's info of a branch or revision, a `HEAD` of one file | The commit's files that **Files to download ahead** names; the one file |
| PyPI | A `HEAD` of a wheel or sdist | Every file of that version |
| Go, Maven | A `HEAD` of a module zip or a version's file | The version's `.mod` and zip; its POM, main file and `.module` |
| Every other format | A `HEAD` of a package file (`.deb`, `.rpm`, `.apk`, chart, `.crate`, archive, `.gem`, conda file, provider zip, generic file) | That file |

A request for a whole package or an index (`npm install`, `dotnet restore`, `apt-get update`) starts nothing. The download starts only while the client
that asked is within its download limits and runs in the queue with the origin **Probe**. Quader bears it: it is not charged to the
client, also not for the platforms of an image the client did not pull. It counts in the remote's ceiling of the client's kind, anonymous
or signed in, so a ceiling set to an upstream's allowance holds the downloads ahead too. Untick **Start the download when a version is asked for** for an upstream that
counts every request: Docker Hub counts each manifest download as a pull. Through a virtual repository, the remote member that serves the
version downloads it, under its own settings.

## The tab Downloads

![The tab Downloads of an npm remote: its bulk downloads, one finding versions, one failed with its cause, one queued with its rows by state](../shots/remote-downloads.light.png)

| Part | What it shows |
|---|---|
| **All**, **Waiting**, **Running**, **Failed**, **Done**; **Failure** | The rows of a state, or of one kind of failure such as **TLS** |
| A row | Package and version; origin (**You**, a person, **Request**, **Allow**, **Bulk**, **Sync**, **Probe**, **Client** for a client's failed fetch); state with the attempt; files and bytes; the failure in one line |
| A row opened | Quader's sentence of what failed and what helps, the step, the code, the address without its query, the upstream's status and the start of its answer. The upstream's own words (its answer, a limit's headers, a host it named) are shown to Maintainers, Owners and whoever started the row; others read a line saying so |
| **Kept in sync** | Each sync with its range, last run and next run; **Run now**, **Edit…**, **Pause**, **Remove…** |
| **Bulk downloads** | Each bulk with its state (**Finding versions**, **Queued**, **Done**, **Stopped at a bound**, **Cancelled**, **Failed**); **Start again**, **Cancel** |

**Retry** and **Cancel** act on your own rows, on the rows of probes and clients for a version you could fetch, and on every row for
Maintainers, Owners and administrators, who also get **Retry all failed**.

**Edit…** changes a sync's bounds, with the preview. **Save and run** applies them at once; a run in progress ends first, a paused
sync waits. What is stored stays.

When an upstream limits requests, a line above the list says who limits and when the downloads go on. Nothing starts before that time,
and waiting counts as no failed attempt. Where the registry allows more with an account, the line says who can add one. The tab reads
the queue again every five seconds while something waits or runs, else every 30 seconds. Done and cancelled rows leave after seven days, failed ones after 30
([`proxy.downloads`](../reference/configuration.md#proxy)).
