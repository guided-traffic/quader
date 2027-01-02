# The web interface for visitors

Show anonymous visitors a read-only web interface of your public projects, packages and their security facts at the Bastion's address.

![A package on a Bastion's web interface, as an anonymous visitor reads it: its newest version, grade and malware scan](../shots/bastion-package.light.webp)

Nobody signs in, nothing on the pages changes anything, and no page view reaches the main installation. The main installation builds
the public content as a **public catalogue**, and each replica serves its pages from its own copy.

```mermaid
flowchart TD
  accTitle: How the public catalogue is built
  accDescr: A change on the main installation starts a build five seconds later. The main installation reads its own answers as a visitor without a session would, on the Bastion's address, and stores the catalogue. Each replica of the Bastion copies what changed into its cache at its next round, at once after a narrowing, and serves the pages from that copy.
  C["A change on the main installation"] -->|"5 s later"| B["Build as an<br/>anonymous visitor"]
  B --> P["Public catalogue"]
  P -->|"each round, or at<br/>once on a narrowing"| R["A copy in each<br/>replica's cache"]
  R --> V["Pages for visitors"]
```

## Switch it on

**Who:** `endpoints:write`
**Where:** main installation, **Admin area › Bastions**, the card's first rows

1. Check that the Bastion made contact and that its base URL is in `server.additional_base_urls`
   ([Settings on the main installation](set-up-a-bastion.md#settings-on-the-main-installation)).
2. Read [What becomes public](#what-becomes-public), the public remotes above all.
3. Switch **Web interface** on, and **Documentation** if visitors should read READMEs and package documentation. The row says "Last
   built 3 minutes ago" *(example)*, or one line of why nothing was built.
4. Open the Bastion's address. It leads to `/ui/en/` or `/ui/de/`: the browser's language, else
   [the main installation's](../operate/configuration.md#the-installations-language).

**Hide repositories** under **Details** shows the projects and their packages without the repositories that hold them; commands still
name a repository's key, since clients need it. **Switch it off** the same way: within seconds the pages answer **not found**,
`robots.txt` disallows everything, and the copies are deleted.

## What becomes public

The catalogue holds exactly what a visitor without a session reads on the main installation: the **Public** repositories of **Public**
projects ([Public content](../administer/sign-in-and-identity.md#public-content-and-requests-without-a-credential)). While the main installation admits no request without a credential, the catalogue is empty and the card says why.

| A visitor reads | Left out, whatever the level |
|---|---|
| Projects that hold something public, with their names and descriptions | Owners, members, sizes |
| Public repositories of every class; a remote shows what its cache holds | A remote's upstream address, unless it is a well-known public registry |
| Each version: description, licences, tags, dependencies, files with their checksums behind a button, the files a Debian package installs (of its first architecture), an image's platforms and layers | Who published, uploaded or released it |
| The malware scan and the signatures | Your own trust anchors' titles, the scanner's engine |
| The vulnerability grade and open findings | Dismissed and resolved findings, triage notes, who triaged |
| With **Documentation**: READMEs and documentation where the **Wiki visibility** is **Public** (a Terraform provider's pages and a module's examples included; the search finds a provider by a resource's name, such as `aws_s3_bucket`), a Debian package's changelog | Download counts |
| Public files, and **Set up client** on the Bastion's address without a token | The main installation's addresses: every one is written as the Bastion's, in a package's own texts as `[internal address]`; a signature file is offered unchanged, as it was signed |

> [!WARNING]
> A public remote repository shows what your builds pulled: every package and version its cache holds, also in the sitemap for search
> engines. If that must not be public, keep the remote **Internal** and publish through a public local or virtual repository.

## What visitors see

A visitor opens the start's **Projects**, a project's **Repositories** and **Packages**, a package's versions with their grade, and a
version's tabs **README** or **Documentation**, **Vulnerabilities**, **Files**, **Signatures** and **Details**. **Install**, **Pull**
or **Download** gives each client's commands on the Bastion's address, and **Set up client** the steps without a sign-in line or
publish step. The search finds a name with one slip too. With **Hide repositories** a project opens on its packages. Times are in the installation's **Default time format**
(**Admin area › Settings › General**).

A package's scripts are shown as the package carries them, and so are its changelog, its license file, a chart's `values.yaml`, a
model's texts and an image's commands, build history and environment. An address of the main installation in them is replaced by `[internal address]`;
above a text the page says how many were. Of a version with several package files the page shows the scripts of one and names it. Scripts
and lists that do not fit the Bastion's catalogue are shown by the main installation; the page says so.

The top bar switches the language, and between light and dark. Without a choice the pages follow the visitor's system; a choice stays in
their browser.

Each page ends with **As of** and the date and time of the replica's copy ("As of today 8:49 AM" on the reader's day). Older than
[`bastion.gui.stale_after`](../reference/configuration.md#bastion), a band says "This information is from \<date and time\>. Newer
information is not available right now."

## How current the pages are

The main installation builds five seconds after a change. What is public no longer goes first; a package appears in the lists once all
of its versions are there. A narrowing (a repository made private, a version deleted) makes each
replica read at once, a new version reaches it at its next round. While the Bastion cannot reach the main installation, it serves its
last copy, a repository made private included; downloads are still decided by the main installation.

A package that cannot be brought up to date says so on its page: its vulnerability grades are missing, or after an hour the whole page.
Downloads are not affected, and Quader tries again by itself.

A signature's end date shows within about an hour after it has passed; a gate decides at the date itself.

## Kept or lost across a restart

| Cache | The copy survives a new pod |
|---|---|
| `config.bastion.cache.backend: bucket` | Yes, one copy for every replica |
| `cacheVolume.type: persistent` | Yes, per pod |
| `cacheVolume.type: ephemeral` *(default)* or `emptyDir` | No |

A replica without a copy answers **Not available right now** (`503`, `Retry-After: 30`) until it has read the catalogue, seconds while
the main installation answers. A replica on an ephemeral volume that restarts during an outage shows it until the connection returns.
The copy is signed with `secrets.signingKey`, so whoever can write the volume or the bucket cannot make the replica show
anything the main installation did not publish.

The catalogue takes a share of the cache, [`bastion.gui.max_bytes`](../reference/configuration.md#bastion), reserved whether or not
the interface is on. Nothing evicts it: above its share it stays whole and `QuaderBastionCatalogueOverBound` fires. The default holds
about 290,000 public versions *(derived from about 15 KiB per version)*.

### The memory of the documentation search

Each replica keeps the documentation of every public package's newest version in memory, for the search across packages.

| Setting | Default | Above it |
|---|---|---|
| [`bastion.gui.docs_index_max_bytes`](../reference/configuration.md#bastion) | `128MiB` | The search and the sitemap miss the packages with the largest documentation, and `QuaderBastionDocsIndexCut` fires. Their own pages stay complete |

Raise the pod's memory limit (`resources`) with it.

## Search engines

Every page answers a crawler with its title, canonical address and text, on the Bastion's base URL. While the interface is on, a
replica serves `/sitemap.xml` and this `robots.txt`; while it is off, `Disallow: /`.

```text
User-agent: *
Disallow: /ui/data/*vulnerabilit
Disallow: /api/
Disallow: /files/
Disallow: /v2/

Sitemap: https://packages.example.com/sitemap.xml
```

The vulnerabilities never enter a search result. A page made private answers **not found** at once, but a search engine keeps it
until its next visit: use its removal tool. Page requests count in the class **Pages of the web interface**, never against the
package clients' misses.

## Imprint and privacy notice

The footer links **Imprint** and **Privacy notice**, each opening its text in a panel from the right, when the Bastion's chart has a
text: `config.ui.legal.imprint.en`, `.de`, `config.ui.legal.privacy.en`, `.de`, Markdown up to 64 KiB each
([the texts](../operate/configuration.md#imprint-and-privacy-notice)).
They are this Bastion's values, never the main installation's, and you answer for what they say.
