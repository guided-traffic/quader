# RPM (YUM/DNF)

Install and upload RPM packages with dnf, yum and zypper, and cache the repositories of Enterprise Linux, Fedora and openSUSE.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you upload, in folders such as `el10/x86_64`, each with its own index | a `.repo` file per folder |
| Remote | an upstream's tree such as Rocky Linux, fetched when a client first asks; each folder's `repomd.xml` is checked against the upstream's keys | a `.repo` file per folder of the upstream, such as `$releasever/BaseOS/$basearch/os` |
| Virtual | its members' packages merged per folder and signed with its own key; a remote member's folders only as **Paths of remote members** name them | a `.repo` file per folder; an upload goes to its deployment target |

A client reads a repository at a folder, not at its address. A local repository's **Folder depth** (0 by default, at most 8) says how
many levels down a folder has its index: with 2, `el10/x86_64` is a folder and lists a package uploaded to `el10/x86_64/debug/`. Changing
it moves the packages in the background; uploads go on. A folder holds about twice a Fedora release. A version is named by its
`<EVR>`: `1.3.0-1.el10`, with an epoch `2:1.4.0-3.el9`.

## Configure the client

**Set up client** has the tabs **DNF**, also for yum, and **zypper**. **Folder** offers the
repository's folders, the one published last in the field; type another with dnf's variables (`$releasever`, `$basearch`). The
snippet fetches the repository's key into `/etc/pki/rpm-gpg/`, writes the `.repo` file readable by root alone and adds the
token from `QUADER_TOKEN`, never on a command line.

![Set up client of a local RPM repository: the folder el10/aarch64 chosen, the key fetched into a file and the .repo file that names the folder](../shots/setup-rpm.light.webp)

```ini
# example: the repository platform/rpm-internal, folder el10/x86_64
[quader-platform-rpm-internal]
name=quader platform/rpm-internal
baseurl=https://quader.example.com/api/rpm/platform/rpm-internal/el10/x86_64/
repo_gpgcheck=1
gpgcheck=0
gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-quader-platform-rpm-internal
skip_if_unavailable=0
metadata_expire=300
```

| Setting of the `.repo` file for dnf (zypper's: `pkg_gpgcheck`) | Why |
|---|---|
| `repo_gpgcheck=1`, `gpgcheck=0` (local and virtual) | Quader signs each folder's metadata, which name every package's SHA-256; your own packages are often unsigned |
| `repo_gpgcheck=1`, `gpgcheck=1` (remote of Rocky Linux, AlmaLinux, CentOS Stream, openSUSE) | the upstream's keys, which Quader serves as the repository's key file |
| `repo_gpgcheck=0`, `gpgcheck=1` (remote of Fedora, EPEL, or of another upstream without keys) | their metadata are unsigned, or signed by a key Quader does not hold, which a comment in the snippet says; each package is checked with the key the distribution's release package installs |
| zypper: `repo_gpgcheck=1`, `pkg_gpgcheck=1` (remote of openSUSE whose upstream keys were removed) | openSUSE signs its metadata with the key every openSUSE system trusts |
| `skip_if_unavailable=0` | dnf5 would otherwise skip a failing repository and report "No match for argument" |
| `metadata_expire=300` | a new package is seen within five minutes |

A next key needs a recent sign-in. Clients refetch the key file before the promotion: **Signing keys** shows the command, **Promote** for
how many days it is announced.

![Signing keys of a local RPM repository during a rotation: the command that fetches the key file again, the primary key and the announced next key](../shots/rpm-signing-keys.light.webp)

## Create a repository

**New RPM repository** asks class and key. A local repository's **Folder depth** stands in **Advanced settings**. A remote offers
**Rocky Linux**, **AlmaLinux**, **CentOS Stream**, **Fedora**, **EPEL** and **openSUSE**; **Test connection** reads a
folder's `repomd.xml` and checks its signature. A virtual asks its **Members**, **Deployment target** and, with a remote member,
**Paths of remote members**, filled from it.

The stage **Signature** of **Test connection**, for any other remote:

| The upstream | **Upstream keys** (in **Advanced settings**) | The stage |
|---|---|---|
| signs its `repomd.xml` | empty | fails, and shows the key the upstream publishes: compare its fingerprint with the vendor's, then **Use this key**, or **Enter the keys yourself** |
| signs its `repomd.xml` | a key that verifies it | passes and names the key |
| signs nothing | empty | passes |

At the top of a mirror's tree the test fails: enter a folder like `10/BaseOS/x86_64/os`, then **Try a folder**.

A shipped key is offered first, also where yours have expired.

A remote's **Indexes** list its folders with **Revision** and **Last change**. RPM metadata never expire: an old revision may mean a stale
mirror. **Update refused** says why; clients keep the stored state. Compare a vendor's new key by fingerprint, then add it to the
**Upstream keys** before the end shown there. **Older than before**: a mirror is behind, or the vendor took a
release back.

A remote answers `502` for metadata that send dnf to another server (`createrepo_c --baseurl`), a package list whose zchunk form
differs from the plain one, and a `comps.xml`, `updateinfo.xml` or `modules.yaml` that is not one.

A package whose metadata Quader cannot read is left out; the log says why. Yum of Enterprise Linux 7 and older is unsupported.

Beside packages it serves what `repomd.xml` names, key files, `.treeinfo` and `.discinfo`. Fetch others (boot images) through
a [generic](files-remote-and-virtual.md) remote.

A saved remote without **Upstream keys** whose upstream signs says so under **Upstream**. Paste the vendor's key
file: one valid key suffices; RSA outside 2048-8192 bits, DSA below 2048 are refused.

If all have expired, find a newer file; only for an unchanging archive, switch on
**Accept signatures of expired keys**. Leap 15.6's Backports need it from 2027-05-09.

The tab **Upstream** lists the folders a lookup reads (a preset's, else the address), **Read the index** beside unread ones. A
typed lookup reads them in turn until one lists the package, charged to you; **Try again** reads a failed folder.
**Read another root** takes a path like `10/HighAvailability/x86_64/os`.

**Upload package** on a local repository's page asks for the file and folder, offers known ones and refuses one above the
depth. The settings' **Indexes** list each folder's state and **Rebuild all indexes**; a **Failed** folder [keeps serving its last
index](../operate/runbook.md#without-an-alert).

## A version's page

| Tab | What it shows |
|---|---|
| **Files** | each `.rpm` with its folder; source packages too |
| **Details** | the description; **Dependencies**, the requirements and provides of one architecture (over 200: some of each kind, counted; the index has all); the five newest changes; **Package details**; each scriptlet rpm runs as root, when, and its text up to 128 KiB |
| **Signatures** | the package's header signature and the key that made it: **Verified · public** for a package of Rocky Linux, AlmaLinux 9 and 10, CentOS Stream, openSUSE Tumbleweed and Leap; a remote's own **Upstream keys** match a signature and trust no signer |

A remote's version shows the same seconds after its first download. A package Quader cannot read shows only its file name and the
property `rpm.unread`.

## On a customer endpoint

An endpoint with exposure rules ([Endpoints](../operate/endpoints.md#exposure-rules)) serves a folder's metadata cut to what it exposes,
signed with the repository's key: `.repo` and key file stay. Under `/files/` a version without its epoch must pass too.

- Versions compare as in rpm: `<2.0` hides every release of 2.0, `>=1:0` keeps epoch 1 and above.
- A hidden package answers `404`. Groups, advisories and modules are not served there: `dnf group list` and `dnf updateinfo` find none.
- A remote is exposed whole; to offer part of a distribution, narrow a virtual repository over it.
- Without cache fill (a further endpoint's default) a virtual repository lists only cached remote packages.
  One fetched elsewhere appears within `virtual.mergedMetadataTtlSeconds`, at most an hour, at dnf's next refresh.

On any endpoint, a reader who may not fill a remote member (`remote.cacheFillAction: deploy` without Deploy on it) sees
the member's cached packages only. Groups, advisories and modules stay where the endpoint has no rules.

### Size the cache for large roots

Such metadata are cut at the request. A replica keeps a cut file only up to an eighth of
`config.cache.rendition_bytes`; above it every request cuts again, for seconds of CPU. Set it to eight times the largest cut
file (2026-12-18, every package kept):

| Root | Packages | Largest cut file | Budget that keeps it |
|---|---|---|---|
| Rocky Linux 9 AppStream | 7,852 | `filelists`, 12.4 MB | about 100 MB |
| Rocky Linux 9 BaseOS | 1,887 | `primary`, 10.9 MB | about 87 MB |
| EPEL 9 | 26,820 | `filelists`, 17.6 MB | about 141 MB |

The default of 256 MiB keeps all three; every format and endpoint shares it. More needs a larger
`packages.resources.limits.memory`; the chart refuses a limit the caches would fill. A cut of EPEL's size holds about 150 MiB of heap;
a replica makes three at a time. Against `503 server_busy`, add `packages` replicas or memory
([Scale the roles](../operate/maintenance.md#scale-the-roles)).

## Vulnerabilities and cleanup

A remote of these hosts is checked against its distribution's advisories, each package in its release:

| Host | Release |
|---|---|
| `dl.rockylinux.org` (Rocky Linux), `repo.almalinux.org` (AlmaLinux) | by the version: `5.14.0-503.el9` is 9 |
| `downloadcontentcdn.opensuse.org`, `download.opensuse.org` (openSUSE) | by the path: `leap/15.6`, `tumbleweed` |

A package of no release with advisories reads **No release**, as below openSUSE's `repositories/` and `non-oss/`; other repositories
read **Not scanned**. AlmaLinux's and openSUSE's advisories state no severity: it reads **Unknown**. See
[Vulnerabilities](../security/vulnerabilities.md).

Until Quader has read a folder's metadata, a blocked download waits until the stored package's version decides.

A cleanup rule by release line reads a version's epoch as its line and its version's first three numbers: `1:2.4.1-3.el9` is 2.4.1
in line 1.

[`503` after a restore](../operate/troubleshooting.md#requests-answered-503): retry.

Quader answers a refusal with one line `<code>: <message>`, which `curl` prints; dnf and zypper print only the status.

| Code | Means |
|---|---|
| `rpm_package_exists` | the path holds other bytes: build a new release |
| `rpm_nevra_exists` | the same name, version and architecture lie elsewhere in the folder |
| `rpm_root_full` | the folder is full: delete packages, or publish into another |
| `rpm_path_depth` | the path lies above the folder depth: upload at the depth |
| `rpm_file_name` | the file is not named `<name>-<version>-<release>.<arch>.rpm` |
| `rpm_name_invalid`, `rpm_malformed` | the answer names the fault |
