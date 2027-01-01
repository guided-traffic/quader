# Remote repositories

Point a remote repository at its upstream, test, cache, mirror and choose what it delivers.

![The upstream of a new OCI remote: the well-known registries, the installation's own, and GitLab chosen with an account](../shots/remote-upstream-test.light.webp)

A remote serves its cache and fetches the rest on request, [passing it on as it
arrives](../operate/troubleshooting.md#a-first-download-waits); background work prefills it.

**What the upstream deletes stays served** and listed from the cache; what was never cached answers `404`. A Debian remote lists it
only through a virtual repository over it ([who signs, what is
listed](../formats/apt-packages.md#remote-or-virtual-who-signs-what-is-listed)). The malware scan, the vulnerability block and
the delivery rules stop malicious content. An npm remote can turn this off with **Serve removed versions**.

```mermaid
flowchart TD
  accTitle: Upstream, cache and mirror
  accDescr: A client asks a remote repository for a version; the delivery rules refuse it or let it through; a version in the cache is served from it, any other is fetched from the upstream, stored and served. Mirror passes, downloads ahead and syncs fetch and store in the background.
  C[A client asks for a version] --> D{Delivered by<br/>the rules?}
  D -- no --> X[403, with where to ask]
  D -- yes --> R{In the cache?}
  R -- yes --> S[Served from the cache]
  R -- no --> U[Fetched from the upstream<br/>and stored]
  U --> S
  M[Mirror passes, downloads ahead, syncs] --> U
```

## The upstream of a remote repository

**Who:** the project's Owner, and holders of `repositories:write-config`

**Upstream** (creation form, settings page):

| Part | What it does |
|---|---|
| Well-known registries | One button per public registry of the format; the first is the default. OCI offers **Docker Hub**, **Quay**, **GitHub (ghcr.io)** and **GitLab** |
| Registries of this installation | Kept by an administrator ([Upstream registries](upstream-registries.md#registries-of-this-installation)); in the creation form only |
| **Upstream URL** | `http` or `https`, without user information or a query; plain `http` is saved with a warning |
| **Authentication** | **None**, **Username and password** or **Bearer token**; the line under the password names the hosts receiving it |
| **Upstream details** | **Further hosts**, each with **Receives the credential** (then one host or `*.example.com`, never `*.com`); **Metadata cache period in seconds**, **Negative cache period in seconds** and **Largest file in bytes** (empty: the installation's limit); [**Requests to the upstream per minute, at most**](download-limits.md#an-upstreams-limit-per-minute); [**Start the download when a version is asked for**](remote-downloads.md#downloads-a-client-only-asked-about); [**Outbound proxy**](outbound-proxies.md); on the settings page **Offline** |
| **Offline** | The upstream is not contacted; stored content is served, anything else answers `404 not_cached_offline` |

The upstream can be any repository of another Quader; content past its format's bounds answers `502`. Its Ansible roles need its host under
[**Further hosts**](../formats/ansible-collections.md#roles-from-a-galaxy).

A pressed registry brings its further hosts (Docker Hub `auth.docker.io`, GitLab `gitlab.com`, both receiving the credential). Cache
periods start at the format's values. A registry with provider terms shows a red **!** linking them.
Saving such an address (or one on `repo.anaconda.com`) asks to confirm them, audited. Packagist asks for a
contact: an administrator [sets one](outbound-proxies.md#a-contact-address-for-registries-that-ask).

**The password is write-only.** Sealed when saved: an empty field keeps it,
**Remove the stored password** removes it. A new URL or receiving host needs it typed again; a new URL or further host, a recent sign-in.
A changed URL, host or credential expires cached metadata and misses; files stay.
**Invalidate cache** (section **Cache**, `manage`) does this, narrowed in **Advanced** to a path prefix, metadata or misses
([refused files](../operate/troubleshooting.md#a-remotes-file-is-refused) too). After a new URL, Quader asks
the new upstream for the metadata and serves the stored copy only as it serves any expired one. Helm, CRAN, Debian, RPM, Alpine and
Conda indexes are not kept.

**Who sees the address in a file's Origin.** Everyone, if a well-known registry was asked without an account; else the remote's
configuration readers and managers.

**A password from a mounted file.** Through the API, a holder of `repositories:write-config` may name a mounted file,
`{"secretRef": {"file": "partner.example/token"}}` *(example)*. It goes only to `partner.example` and hosts
below it ([Configure](../operate/configuration.md#mounted-secrets-of-remote-repositories)); a redirect elsewhere fails with
`502 upstream_secret_unavailable`, a plain `http` upstream is refused: type the password there. A file a replica cannot use is a
warning above the settings with replica and reason, a log line and `quader_remote_secret_unresolved{repo} = 1`.

## Test connection

**Test connection** sends the section as it stands, typed password included, never the stored one, and shows each stage as
decided; a failed stage names its reason, **Technical details** the upstream's answer. 60 tests an hour per person.

| Stage | Fails when |
|---|---|
| Address | offline, the address refused, the stored credential unreadable |
| DNS, TCP, TLS | the name, the port or the certificate fails |
| HTTP | a `5xx`, or a redirect Quader refuses |
| Credential | the credential refused or needed; a registry's token service on a host not listed (offers **Allow**) |
| Format | nothing at the address (a generic remote offers **Try a file**), or a wrong root |
| Signature (Debian, RPM, apk) | no valid upstream key verifies the metadata; skipped without a suite: **Try a suite** |

The root each format expects:

| Format | Address to enter |
|---|---|
| Ansible | `https://galaxy.ansible.com/api/` |
| Cargo | `https://index.crates.io/` |
| Composer | `https://repo.packagist.org/` |
| Conan | `https://center2.conan.io/` |
| Conda | `https://conda.anaconda.org/conda-forge/` |
| Container images | `https://registry-1.docker.io/` |
| CRAN | `https://cloud.r-project.org/` |
| Go | `https://proxy.golang.org/` |
| Helm | `https://charts.jetstack.io/` |
| Hex | `https://repo.hex.pm/` |
| Maven | `https://repo.maven.apache.org/maven2/` |
| npm | `https://registry.npmjs.org/` |
| NuGet | `https://api.nuget.org/v3/index.json` |
| pub | `https://pub.dev/` |
| PyPI | `https://pypi.org/simple/` |
| RPM | `https://dl.rockylinux.org/pub/rocky/` |
| RubyGems | `https://rubygems.org/` |
| VS Code extensions | `https://open-vsx.org/` |

Allow only the registry's own token service.

## Mirror

The closed section **Mirror**, where the format can mirror ([What works with which format](../reference/formats.md#remote-repositories)).
**Pull-through**, the default, stores what clients ask for; **Mirror** also stores, in background passes, every delivered package
within these bounds:

| Setting | Default | Range |
|---|---|---|
| **Mirror only these packages** | empty: every delivered package | up to 100 names or patterns by format |
| **Pass interval in seconds** | 3600 | 300 to 604,800 |
| **Full pass interval in seconds** | 604800 | 0, or 86,400 to 7,776,000 |
| **Discovery** | **Automatic** | **Change feed**, **Listing**, **Names list** |
| **Concurrent fetches** | 4 | 1 to 64; clients come first |
| **Versions per package** | 0: all | 0 to 10,000 |
| **Include prerelease versions** | on | |
| **Storage limit in bytes** | empty: none of its own | at least 1,048,576 |
| **Paused** | off | no pass starts |

A well-known registry's mirror needs a bound: patterns that each start with a literal part (`@types/*`, not `*` or
`@*/*`), or a storage limit. Otherwise it is refused; others save with a warning. Without
`repositories:write-config` an Owner may only pause or turn off a mirror.

Another upstream address restarts the mirror with a full pass at once.

### The status of a mirror

**Mirror status** refreshes itself:

| State | Meaning |
|---|---|
| **Off** | Pull-through; no pass runs |
| **Paused** | No pass starts |
| **No bound** | A well-known registry without patterns or limit: no pass runs |
| **Scheduled** | The next pass starts when due |
| **Running**, **Waiting** | In progress; **Waiting** after a rate limit, a failure or a release |
| **Bound reached** | The storage limit, a quota or the store's capacity stops additions |
| **Failing** | Three passes in a row failed |

Under it: running, last and next pass, last error, rate-limit waits (clients keep a limit's last tenth), bound. With
`repositories:write-config` or as Owner, **Pause**, **Resume** and **Run a pass now** act at once; its arrow: **Run
a full pass**. A Maintainer gets only **Run a pass now**; who may not read the configuration finds the status under the
repository's facts. Without `repositories:write-config` wait 10 minutes after a pass (`mirror_pass_too_soon`). The job:
`mirror-pass` ([Monitor](../operate/monitor.md#jobs)).

**Show them** beside **Packages failed** lists each package, newest first: why, whether a pass retries it,
[its stages](remote-downloads.md#the-tab-downloads). Beside **Versions left out**, what Quader cannot store:
images in Docker's old format (schema 1) or with a layer outside the registry.

## Delivery of a remote repository

The closed section **Delivery**; the rules, requests and downloads are on the tab **Upstream**
([Curating a remote repository](../security/remote-curation.md)). A system repository of the project Upstream has none.

| Setting | Default | What it does |
|---|---|---|
| **Delivery mode** | **Everything except what is blocked** | **Only what is allowed** delivers nothing without an allow rule |
| **Fetch for examination when someone asks** | on; generic: off | A request downloads at once, charged to the asker, and is scanned before anyone decides |
| **Remove what was examined and not allowed after this many days** | 30 | 1 to 365 |

A refused client gets `403 not_allowed_in_repository` with a link to the tab; a virtual repository goes
on to its next member.
