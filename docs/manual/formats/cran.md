# CRAN

Keep the R packages you build, source and binaries, in a repository R installs from like CRAN, and fetch CRAN's and Bioconductor's
through Quader.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you upload | `curl -T` or the screen to upload; R's `repos` to install |
| Remote | another repository's, such as CRAN's; what a client fetched stays | R's `repos` |
| Virtual | its members' packages behind one index; a package comes whole from the first member that holds it | R's `repos`; an upload goes to its deploy target |

A package is the `Package` of its DESCRIPTION, such as `acmehello`. Its version is the `Version`, such as `1.0.0` or `1.0-2`.

## What works today

| Act | State |
|---|---|
| uploading a source package or a binary with `curl -T` | works |
| uploading on the screen, the path proposed from the file | works |
| downloading a stored file at its path with `curl --netrc -O` | works |
| `install.packages()` and `available.packages()` with R 4.6 | works |
| an older version from `Archive/`, as `remotes::install_version` reads it | works |
| a reader who may read some packages only: the others are not in the index | works |
| `renv`, `pak` | not tested yet |
| deleting a file or a version, restoring it from the trash | works |
| uploading a version again with other bytes after deleting it for good | works |
| copying or moving a version to another local CRAN repository | works |
| R 4.6's package signature `SHA256.sig`, checked against trusted keys | works |
| the advisories of the R Consortium, a finding per affected version | works |
| a customer endpoint that exposes some packages, versions or a range | works |
| a version's dependencies and the versions that depend on it | works |
| cleanup rules by release line | works |
| a remote of CRAN, Bioconductor or another R repository; its search on the tab **Upstream** | works |
| a remote's connection test: the number of packages, one file checked against its checksum | works |
| a remote in the mode **Mirror**, of the packages you name | works |
| a virtual repository over local and remote repositories, uploads through it | works |

## Upload a package

An upload needs **deploy** on the repository. curl reads the token from a netrc file, so it is in no command line.

```sh
# ~/.netrc, example: the user name is free, the password is a token
machine quader.example.com login alice password <token>
```

```sh
# example: the repository platform/cran
curl --fail-with-body --netrc -T acmehello_1.0.0.tar.gz \
  https://quader.example.com/api/cran/platform/cran/src/contrib/
```

The URL ends with `/`, so curl adds the file's name. Quader answers `acmehello 1.0.0 is in cran at src/contrib/acmehello_1.0.0.tar.gz.`

A package goes where R reads it. Quader reads the DESCRIPTION and refuses a file at another path, naming the right one.

| Kind | Path below the repository's URL |
|---|---|
| source | `src/contrib/<package>_<version>.tar.gz` |
| Windows binary | `bin/windows/contrib/<R x.y>/<package>_<version>.zip` |
| macOS binary | `bin/macosx/<build>/contrib/<R x.y>/<package>_<version>.tgz` |
| R 4.6 binary of another system | `bin/<system>/<build>/contrib/<R x.y>/<file R wrote>` |

- A binary's directory must agree with its `Built`: the R version, Windows or not, and the platform.
- A file never changes. The same bytes again pass, so a retried CI step does; other bytes are refused. `1.0-2` and `1.0.2` are one
  version for R, and for Quader.
- A binary's version may be uploaded once for each R version and platform.
- A repository holds one spelling per name: `Acmehello` is refused beside `acmehello`.
- A source package without `NeedsCompilation` gets it from its `src/` directory, as R's own index does.

### On the screen

**Upload package** on the repository's page opens **Upload R package**: one file, and the path shown before the upload.

| The file | The path proposed |
|---|---|
| a source package `.tar.gz` | `src/contrib/<file>` |
| a Windows binary `.zip` | `bin/windows/contrib/<R x.y of Built>/<file>` |
| a macOS binary `.tgz` | `bin/macosx/<build>/contrib/<R x.y of Built>/<file>`; the build is chosen, `sonoma-arm64` or `big-sur-x86_64` for R 4.6 |
| an R 4.6 binary `.tar.xz`, `.tar.bz2`, `.tar.zst` | you type the R version, the system and the build |

A path that does not fit the file is refused with the one that does.

## Install from the repository

Reading needs **read** on the repository, or none for a public one. R 4.6 sends the token from the netrc file of the upload.

```r
# example: ~/.Rprofile, the repository platform/cran
options(
  repos = c(CRAN = "https://quader.example.com/api/cran/platform/cran/"),
  netrc = path.expand("~/.netrc")
)
install.packages("acmehello")
```

Without a netrc file, give the token as a header: `install.packages("acmehello", headers = c(Authorization = "Bearer <token>"))`.

| Path below the repository's URL | What R reads there |
|---|---|
| `<directory>/PACKAGES`, `PACKAGES.gz`, `PACKAGES.rds` | the newest version of each package you may read; a directory without packages has an empty index |
| `src/contrib/Meta/archive.rds` | the older source versions |
| `src/contrib/Archive/<package>/<file>` | an older source version's file |

An upload is in the next index on every server at once.

## Use CRAN through Quader

Create a repository of the class **Remote**; **CRAN** (`https://cloud.r-project.org/`) is filled in. **Bioconductor**, **Bioconductor
annotation** and **Bioconductor experiment** are one click away, at Bioconductor 3.24 for R 4.6. Or an administrator switches on
`upstream/cran` in [Upstream registries](../administer/upstream-registries.md). Another repository is entered by its root, the address
with `src/contrib/` below it. Then name it in R:

```r
# example: ~/.Rprofile, the remote platform/cran-cloud
options(repos = c(CRAN = "https://quader.example.com/api/cran/platform/cran-cloud/"))
install.packages("here")
```

A private remote needs the netrc file of [Install from the repository](#install-from-the-repository).

| What | How a remote answers |
|---|---|
| `PACKAGES`, `PACKAGES.gz`, `PACKAGES.rds` | read from the upstream's `PACKAGES.gz` (else `PACKAGES`), asked again after ten minutes; the upstream's `PACKAGES.rds` is never read |
| `src/contrib/Meta/archive.rds` | the upstream's older versions and those Quader stores |
| a package file, also from `Archive/` | fetched once, checked against the index's `MD5sum` (or `SHA256`), then served from Quader |
| the upstream cannot be reached | what Quader fetched is still listed and installed |

- A package Quader stored stays in the index after the upstream drops it.
- An archived file is stored as the upstream sent it: CRAN's archive names no checksum.
- A reader who may not fetch new packages through the remote gets `403` for a file Quader does not hold yet. A virtual repository lists
  such a reader only the stored ones.
- `checksumPolicy: require` cannot be set: CRAN names MD5 sums only.

**Test connection** reads the upstream as the remote does, in stages:

| Stage | What it checks | Fails with |
|---|---|---|
| Format | `src/contrib/PACKAGES.gz`, else `PACKAGES`, is there | a web page, or no index: the reason names the root to enter |
| Index | the whole index reads as R reads it; it names the number of packages and the first one | an index R cannot read |
| Package file | the first package's file is fetched and checked against the index's `SHA256` or `MD5sum`; a redirect's host is named | the file is missing, or its bytes differ |

An R-universe serves its files from another host, `r2.ropensci.org`. The remote follows that redirect: add no further host. A file
larger than 64 MiB is fetched only up to that size and not checked by the test; the remote checks it at its first install.

### Mirror

In the mode [**Mirror**](../administer/remote-repositories.md#mirror) a remote stores, in background passes, the source package of
each name **Mirror only these packages** lists, such as `ggplot2`. A pattern with `*` is not taken: it would mirror CRAN. Binaries and
older versions come when a client first asks.

| Mirror only these packages | A pass stores |
|---|---|
| `here`, `ggplot2` | the current source package of each, as the upstream's index lists it |
| `gg*` | nothing: name packages exactly |

The tab **Upstream** [searches the index](../security/remote-curation.md#the-tab-upstream) for a part of a name, the exact name first.
**Look up by exact name** lists a package's versions, the archived ones included.

## One URL for R: a virtual repository

Point R at a virtual repository over your local repository and a remote of CRAN. R then needs one URL, and your CI uploads to the
same one.

```r
# example: ~/.Rprofile, the virtual platform/cran-all over platform/cran and platform/cran-cloud
options(
  repos = c(CRAN = "https://quader.example.com/api/cran/platform/cran-all/"),
  netrc = path.expand("~/.netrc")
)
install.packages("acmehello")
```

| What | Where it comes from |
|---|---|
| a package in the index | the first member, in the order you set, that holds it; its versions come from that member only |
| a package your local repository holds | the local repository; a remote is never asked for that name, so a public package of the same name cannot take its place |
| `Meta/archive.rds`, `Archive/` | the member the index takes the package from |
| a package file | the member whose index lists it, then the others |
| an upload with `curl -T` to the virtual's URL | its deploy target; without one `405 no_deploy_target` |

- A member that cannot answer is left out, and the answer is marked partial until it answers again.
- A reader who may not fetch new packages through a remote member sees only the packages Quader stores of it.
- Put CRAN before a member of development versions, such as an R-universe: the first member wins a name, not the highest version.

## Delete, restore, copy and move

| Act | What R sees next |
|---|---|
| delete a file | the file leaves its directory's index; the version stays while another file of it is there |
| delete a version's last file | the version leaves the package's page |
| restore from the trash | the file and its version are back in the index |
| delete for good | the version may be uploaded again, with any bytes |
| copy or move a version | every file of it in the same directories of the target, checked as an upload |

A file in the trash blocks its version's upload and copy: restore it, or delete it for good. A copy is refused when the target holds the
version with other bytes, or as a version R holds equal.

## Signatures

A package R 4.6 built with `--sign` carries `SHA256.sig` over its `SHA256` file. Quader checks it with the OpenPGP keys an administrator
trusts for publishers, and shows **Verified** or why not. Quader attests every package file it receives.

## Advisories

Quader checks every stored version against the R Consortium's advisories, which osv.dev publishes
([Vulnerabilities](../security/vulnerabilities.md)). R itself asks for none. A package uploaded to a local repository counts as
internal and gets none, unless the repository's settings match **Every package**. A package declares no runtime Quader grades: no
source has an end of life for R.

## Dependencies and cleanup

Each package of `Depends`, `Imports`, `LinkingTo`, `Suggests` and `Enhances` is a dependency with its conditions, such as
`readxl (>= 1.1.0)`. R and the packages R ships (`stats`, `utils`, `methods` and the others) are shown and not counted. A cleanup rule's
release line is the version's first three numbers: `1.0-2` is `1.0.2`.

## On a customer endpoint

An [exposure rule](../operate/endpoints.md#exposure-rules) narrows by names, versions and a range as R writes it: `>= 1.2` or
`>= 1.2, < 2.0`. The indexes, `Meta/archive.rds` and `Archive/` name only what the rules expose.

## Create a repository

**New CRAN repository** asks the class and the key. A remote asks the upstream, a virtual its **Members** and its **Deploy target**.

![New CRAN repository with the class Local, and the key](../shots/new-cran.light.png)

## Refusals

curl prints Quader's code and sentence with `--fail-with-body`, such as `cran_version_exists: acmehello 1.0.0 is already in cran
with other content; upload a new version.`

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or one that is unknown, expired or revoked: check the netrc file |
| `cran_wrong_path` | the file belongs at another path, which the sentence names |
| `cran_invalid_package` | the file is no R package Quader reads: the sentence names the member and why |
| `cran_version_exists` | the version is stored with other bytes, as a version R holds equal, or in the trash |
| `cran_name_taken` | the repository holds the name in another spelling |
| `payload_too_large` | the file is larger than the repository takes |
| `shadows_remote_package` | a remote repository serves a package of this name |
| `no_deploy_target` | the virtual repository takes no upload: upload to a local repository |
| `shadow_check_unavailable` | Quader cannot tell whether a remote member of a virtual serves the name; someone with **manage** on the repository uploads its first version |
