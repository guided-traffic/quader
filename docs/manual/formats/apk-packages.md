# Alpine and OpenWrt (apk)

Install and upload apk packages for Alpine Linux and OpenWrt, cache their trees, and sign your own indexes.

| Class | What it serves | Who signs the indexes, whom the client trusts |
|---|---|---|
| Local | the packages you upload, in architecture directories such as `v3.25/main/x86_64` | the repository's own RSA key, which the client fetches from `-/keys/` |
| Remote | Alpine's (`https://cdn.alpinelinux.org/`) or OpenWrt's (`https://downloads.openwrt.org/`) tree, fetched when a host first asks | the distribution: its indexes pass through byte for byte, and the keys the image holds verify them |
| Virtual | its members' indexes merged per directory; a name and version two members list comes from the first | the virtual repository's own key |

## Configure the client

**Set up client** has two tabs, **Alpine** (apk 2.14 and 3.0, Alpine 3.22 to 3.25) and **OpenWrt** (apk 3.0). Each runs as
root, installs every key file `-/keys/` lists into `/etc/apk/keys/` (not for a remote), adds the repository's lines and runs
`apk update`. Nothing turns verification off.

![Set up client of a local apk repository on Alpine: the token in /root/.netrc, the keys, the line of the repository's directory](../shots/setup-apk.light.webp)

```sh
# example: the repository platform/alpine-local on Alpine
touch /root/.netrc && chmod 600 /root/.netrc
printf 'machine %s login %s password %s\n' quader.example.com quader "${QUADER_TOKEN}" >> /root/.netrc
auth="Authorization: Basic $(printf '%s:%s' quader "${QUADER_TOKEN}" | base64 -w0)"
for k in $(wget -qO- --header "$auth" https://quader.example.com/api/apk/platform/alpine-local/-/keys/); do
  wget -qO "/etc/apk/keys/$k" --header "$auth" https://quader.example.com/api/apk/platform/alpine-local/-/keys/"$k"
done
line=https://quader.example.com/api/apk/platform/alpine-local/"v$(cut -d. -f1,2 /etc/alpine-release)/main"
grep -qxF "$line" /etc/apk/repositories || echo "$line" >> /etc/apk/repositories
apk update
```

| Client | Where the token stands |
|---|---|
| Alpine | `/root/.netrc`, made readable by root before the token is written; apk sends it after the `401`. Never in `/etc/apk/repositories`, which every user reads |
| OpenWrt | the address of a list file of its own, `/etc/apk/repositories.d/quader-<project>-<repository>.list`, readable by root only: OpenWrt's apk reads no `.netrc` |

The lines name the directories your packages stand in; of a virtual repository those of the local members you may read:

| Your packages stand in | The line on a host |
|---|---|
| nothing yet, or a release (`v3.24/main`, `v3.25/main`) | the host's own release: `v3.25/main` on Alpine 3.25, `25.12/main` on OpenWrt 25.12 |
| `edge/testing` | as it is, on Alpine |
| a layout of your own (`platform/tools`) | as it is |

Publish for every release your hosts run: a release without packages has no index. For a remote or virtual repository the snippet points the
lines of Alpine's mirrors, or OpenWrt's `distfeeds.list`, to it. A **Public** repository's snippets carry no token. Without the key, apk 3
stops `apk update` with `UNTRUSTED signature`; apk 2.14 warns and skips the repository.

## Upload and install

```sh
printf 'user = "%s:%s"\n' quader "${QUADER_TOKEN}" | curl -fsS --config - --upload-file ./hello-1.0-r0.apk \
  https://quader.example.com/api/apk/platform/alpine-local/v3.25/main/x86_64/hello-1.0-r0.apk   # example
apk add hello=1.0-r0
```

- The path is `<directories>/<architecture>/<name>-<version>.apk`: name, version and architecture (or `noarch`) must be the package's.
- `201` stores a new package, `200` finds the same bytes; other bytes at the same path answer
  `409 apk_package_exists`. Indexes are built a moment later.
- A directory holds about five times the packages of Alpine's `community`. A full one answers `409 apk_directory_full`: delete packages or
  use another. A virtual repository answers it for a merged `Packages.adb` over 256 MiB alone: take a member out.
- A package with a field or dependency over 127 KiB answers `413` with the field's name. Lists may be longer.
- An upload to a virtual repository goes to its **Deployment target**.
- A name's first upload is compared with every package list the remote members stored, and with those of its own directory and of the
  directories a remote names ([table](#create-a-repository)). Where a remote names none, Alpine's two default ones are also read for the
  upload's architecture. A missing list is fetched first, which can take seconds; a stored one counts at any age.
- To compare another directory (`edge/testing`), a holder of `repositories:write-config`, not a project's Owner, adds it to the remote's
  **Directories** under **Advanced settings**. The list replaces the table's, and nothing is added for the upload's architecture: name every
  directory that counts. A mirror keeps those of **Mirror › Directories** whole, else what its include patterns name.
- An address that ends at a release, or a vendor's tree, has other directories: **Test connection** offers those it finds. Until they are
  named, a first upload is compared with its own directory and the stored lists alone.

| Code | Means |
|---|---|
| `shadows_remote_package` | a remote member serves this name: a manager of the repository uploads it first |
| `shadow_check_unavailable` | Quader could not learn whether a remote member serves this name; the answer says why. Upload again after its `Retry-After`, or have a manager upload it. A directory that keeps failing fails every try: a holder of `repositories:write-config` adds its key to **Upstream keys**, or names the remote's **Directories** without it |

**Upload package** on a local repository's page asks for the `.apk`, the **Directory**, what your hosts' line names after the repository's
address (`v3.25/main`), and the **Architecture**; both hold your last upload's. A `noarch` package is uploaded into each architecture's
directory.

## Create a repository

**New Alpine (apk) repository** asks the class and the key, generated for a local repository. A remote offers **Alpine Linux** and
**OpenWrt** with one click; their keys come with it, under **Advanced settings** as **Upstream keys**, which an upstream of another address
needs. Changed keys hold from the next request. **Test connection** checks the index's signature. An index that sends apk to
another server is refused. A package whose entry Quader cannot read answers `404`, and no virtual repository lists it. An index is read up
to 64 MiB, as sent and uncompressed. Where a host answers `403` for missing files, Quader reads the directory's other package list; once
it read one directory, a search skips those without, until `cache.notFoundTtlSeconds` passed or the remote's settings change. A virtual asks its **Members** and **Deployment target**.

**Test connection** also lists the directories. One **Missing** fails nothing. **Use these directories** takes over those **Found below the
address**; save the repository. Where no index is found, name the tree's directories, such as `v3.25/main/aarch64`.

The tab **Upstream** of a remote lists its directories, each with **Read the index**. A lookup you type
reads them in turn until one lists the package, charged to you; one opened from a link offers a button:

| Remote | Directories, in a lookup's order |
|---|---|
| With named directories | those, in their order |
| Alpine Linux, another address | `latest-stable/main/x86_64`, `latest-stable/community/x86_64` |
| OpenWrt | the feeds `base`, `luci`, `packages`, `routing`, `telephony`, `video` of `releases/25.12.6/packages/x86_64`, then `releases/25.12.6/targets/x86/64/packages` |

An unreadable directory is named with the reason; **Try again** reads it. **Read another directory** adds one.

## The repository's settings

**Signing keys** lists the key, its file's address and **Copy**; during a rotation, which needs a recent sign-in, the next
too. The key's button shows the fingerprint and the key id of `apk adbdump`. **Indexes** lists the architecture
directories with package counts and states; a **Failed** one keeps serving its last index. **Rebuild all indexes** builds them. A virtual
repository merges per request. While a remote member cannot be reached, a package no other member lists answers `502`, `503` or `504`:
run `apk add` again later. One its delivery rules hold back answers `403` and where to ask for it.

After a restore, a directory that lost a package since answers `503` until its indexes are rebuilt. `apk` then upgrades nothing;
repeat the command ([Requests answered 503](../operate/troubleshooting.md#requests-answered-503)).

## A version's page

| Tab | What it shows |
|---|---|
| **Details** | The scripts `apk` runs as root, also named under the links: when each runs and its text, or **Install scripts: none**; **Origin**, architecture directories, maintainer, installed size, build time, URL and licence, per architecture where the files differ (`aarch64: 4.4 MiB · x86_64: 4.6 MiB`); the relations as apk writes them (`depends`, `provides`, `install_if`, `replaces`), a `!` marked as a conflict, none linked, one architecture's apart |
| **Files** | one `.apk` per architecture directory; its checksums button copies SHA-256, index checksum (`Q1…`, `Q2…`) and a v2 package's data hash |

The search finds a package by origin and description.

A remote also serves a package whose description or lists are longer than an upload may have, without keeping them. The version's page then
shows the file, its sizes and checksums and, where it is a package's name, the origin. The file's **Details** say so under
**Set by Quader**: `apk.unread` with the code an upload would answer.

## On a customer endpoint

An endpoint with exposure rules ([Endpoints](../operate/endpoints.md#exposure-rules)) serves a directory's `APKINDEX.tar.gz` and
`Packages.adb` with only the packages and versions it exposes, signed with the repository's key: a client's key file and repository line
stay.

| Class | On an endpoint with rules |
|---|---|
| Local, virtual | Names, versions and a range in apk's order: `<2` hides 2.0-r0 and everything after. A hidden package answers `404`; the key file is served. |
| Remote | Exposed whole: a rule on it takes no names or versions. To offer part of a distribution, narrow a virtual repository over it. |
| Virtual without cache fill | A remote member contributes only the packages its cache holds, so `apk add` installs what `apk update` listed. |

## Vulnerabilities

A package is checked against Alpine's advisories by the release its directory names and its origin: `proftpd-mod_sql` `1.3.9f-r0` in
`v3.25/main/x86_64` is checked as `proftpd` of Alpine 3.25. A remote's upstream address counts too:
`…/alpine/v3.25/main/` is Alpine 3.25.

| Where the package stands | What the version says |
|---|---|
| the directory of a release with advisories (`v3.25/main/x86_64`) | **Checked**, with its findings |
| `edge`, `latest-stable`, a layout of your own, a release Alpine has no advisories for (`v3.0`) | **No release**: no advisories for these |
| a remote of OpenWrt (`downloads.openwrt.org`) | **Not scanned**: no public advisory source lists OpenWrt's packages |

Where an upstream's index omits a package's origin, the first download starts once Quader holds the whole file.

Findings, grades and the download block work as for [every format](../security/vulnerabilities.md). The advisories are
Alpine's SecDB from osv.dev, CC-BY-SA 4.0 ([Vulnerability sources](../security/vulnerability-sources.md)).
