# Downloads into a remote's cache

Store versions in a remote repository's cache before a client asks, keep packages in sync, and follow the download queue.

## Download ahead from the tab Upstream

**Who:** Maintainers, Owners and administrators; a reader who may fetch a version downloads that one alone
**Formats:** all but generic, which knows no packages ([Generic remote and virtual repositories](../formats/files-remote-and-virtual.md))

On the tab **Upstream** ([Curating a remote repository](../security/remote-curation.md)):

| Control | What it stores |
|---|---|
| **Download into the cache**, the button at a version's row end | That version, charged to your download budget |
| **Download for examination**, the same for a version not delivered | Stored and scanned, not served; **Discard** removes it |
| **Download every version…** of a package | The versions of a range: **From version**, **Up to version** (**included** or **below it**), **Include pre-releases**, **At most this many versions** |
| **Download this sub-section…** of a level | The packages of a Debian architecture, an npm scope of the public registry, or an image or Galaxy namespace |
| **Read the index** of a Debian suite, component or architecture, an RPM root or an Alpine directory; **Read another root** or **Read another directory** for one not listed | No package: the level's signed index, so lookup and search find its packages. Charged to you, as an `apt update`, `dnf makecache` or `apk update`; the tab shows its progress ([Debian (APT)](../formats/apt-packages.md#search-the-upstream)) and marks an unread root or directory **not read yet** |
| A lookup on a Debian, RPM or Alpine remote | No package: the unread indexes the remote names, one after the other, past one that fails, until one lists the package; at once for a lookup you type, after **Read the package index of …** for one opened from a link. Charged to you |
| **Try again** at a read that failed | A failed read waits an hour; **Try again** starts it now. Charged to you |

**Cache** says for a day why a download failed; **Details** opens its row on the tab **Downloads**. **Size** says "about" for a rounded size.

Bulk downloads preview versions, bytes, what is stored and what is not delivered, under bounds you may lower. A range follows
the format's version order; a tag such as `latest` lies outside it. Pre-releases, marked **Pre-release** by the format's rule (PyPI
`2.0rc1`) or by Open VSX's flag, are left out unless you tick **Include pre-releases**; the preview counts them. A failed preview shows
its stages.

Every download is a row of the repository's queue. One you start of a delivered version is charged to you; the rest is system work.
What the rules do not deliver is kept for examination and removed after the repository's days (30 unless changed), or at once on a
decline or **Discard**. Through the API: `POST …/downloads` ([Management API](../reference/api.md#remote-curation)).

## Keep in sync

The preview also offers **Keep in sync** beside **Once**: Quader downloads what the bounds take now, then what is new at every interval.
**Keep this many of the newest versions** and **At most this many GiB** bound it. A sync stores only delivered versions and removes
nothing. An image's tag the publisher moved is downloaded again; the earlier image stays.

An Ollama model's sync finds new tags after the next lookup ([Ollama](../formats/ollama.md#finding-a-model-of-the-library)).

The closed section **Kept in sync** of the settings (`#syncs`) holds what applies to every sync of the repository:

| Setting | Default |
|---|---|
| **Run every this many minutes** | 60; 5 minutes to 30 days |
| **Pause every sync of this repository** | off |
| **Stop at this many GiB stored** | empty: no bound |

A repository keeps at most 100 syncs ([`proxy.downloads`](../reference/configuration.md#proxy)).

## Downloads a client only asked about

A client that asks about one version likely pulls it next, so the remote downloads it ahead:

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

A request for a whole package or an index (`npm install`, `apt-get update`) starts nothing. The download starts only within the
client's download limits, queued with the origin **Probe**. Quader bears it, not the client. It counts in the remote's ceiling of the client's kind, anonymous or signed in, so a ceiling at an upstream's allowance holds these.
Untick **Start the download when a version is asked for** for an upstream that counts requests: Docker Hub counts each
manifest as a pull. A pull [refused until its image is scanned](../security/vulnerabilities.md#a-versions-tab-vulnerabilities)
downloads the image. Through a virtual repository, the serving member downloads it, under its own settings.

## The tab Downloads

![The tab Downloads of an npm remote: its bulk downloads, one finding versions, one failed with its cause, one queued with its rows by state](../shots/remote-downloads.light.webp)

| Part | What it shows |
|---|---|
| **All**, **Waiting**, **Running**, **Failed**, **Done**; **Failure** | Rows by state, or by kind of failure such as **Repository settings** |
| A row | Package and version (a model's branch, tag or date); origin (**You**, a person, **Request**, **Allow**, **Bulk**, **Sync**, **Probe**, **Client** for a client's failed or [refused](../operate/troubleshooting.md#a-remotes-file-is-refused) fetch); **Status** (**Download in progress…**, the failure, the attempt, **Not retried** and why); **Progress**: a running row's bar and figures, else files and bytes |
| A row opened | The run's stages, the failed one's request and answer folded; the attempts; code, address, trace ID; **Copy report** |
| **Kept in sync** | Each sync with its range, last and next run; **Run now**, **Edit…**, **Pause**, **Remove…** |
| **Bulk downloads** | A bulk's **Status**: state (**Finding versions**, **Queued**, **Done**, **Stopped at a bound**, **Cancelled**, **Failed**) and what happens or failed; **Start again**, **Cancel** |

Only packages you may read appear.

Point at or tap a figure for its meaning. Quader retries where that can help: after a file not read in time, not after another refusal or
wrong digest. The trace ID finds the attempt in the log. The upstream's answer and headers go to Maintainers, Owners and the
row's starter, its address also to readers of the settings; others read its name, also on the tab **Upstream**.

**Retry** and **Cancel** act on your own rows, rows of probes and clients for a version you could fetch, and every row for
Maintainers, Owners and administrators, who also get **Retry all failed**.

**Edit…** changes a sync's bounds. **Save and run** applies them after a run in progress; a paused sync waits. What is stored stays.

When an upstream limits requests, a line says who, until when and, where an account helps, who can add one. This
wait is no attempt; one for the remote's [requests per minute](download-limits.md#an-upstreams-limit-per-minute) is, if nothing was stored.

Done and cancelled rows leave after seven days, failed ones after 30
([`proxy.downloads`](../reference/configuration.md#proxy)).
