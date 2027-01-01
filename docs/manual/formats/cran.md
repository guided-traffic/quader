# CRAN

Keep your R packages, source and binaries, in a repository R installs from like CRAN, and fetch CRAN's and Bioconductor's
through Quader.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you upload | `curl -T` or the screen to upload; R's `repos` to install |
| Remote | another repository's, such as CRAN's; what a client fetched stays | R's `repos` |
| Virtual | its members' packages behind one index; a package comes whole from the first member that holds it | R's `repos`; an upload goes to its deployment target |

A package is its DESCRIPTION's `Package`, such as `acmehello`, its version the `Version`, such as `1.0.0` or `1.0-2`.

## What works today

| Act | State |
|---|---|
| uploading a source package or a binary with `curl -T` or on the screen | works |
| `install.packages()`, `remotes::install_version`, renv and pak with R 4.6 | works |
| a reader limited to some packages finds only those in the index | works |
| delete, restore, copy and move | works |
| R 4.6's package signature `SHA256.sig`, checked against trusted keys | works |
| advisories, dependencies, cleanup rules by release line, customer endpoints | works |
| a remote of CRAN, Bioconductor or another R repository, with its connection test, search and mode **Mirror** | works |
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
- A file never changes: the same bytes again pass, other bytes are refused. `1.0-2` and `1.0.2` are one version.
- A binary's version may be uploaded once for each R version and platform.
- A repository holds one spelling per name: `Acmehello` is refused beside `acmehello`.

### On the screen

**Upload package** on the repository's page takes one file and shows its path before the upload.

| The file | The path proposed |
|---|---|
| a source package `.tar.gz` | `src/contrib/<file>` |
| a Windows binary `.zip` | `bin/windows/contrib/<R x.y of Built>/<file>` |
| a macOS binary `.tgz` | `bin/macosx/<build>/contrib/<R x.y of Built>/<file>`; the build is chosen, `sonoma-arm64` or `big-sur-x86_64` for R 4.6 |
| an R 4.6 binary `.tar.xz`, `.tar.bz2`, `.tar.zst` | you type the R version, the system and the build |

## Install from the repository

Reading needs **read** on the repository, or none for a public one. R 4.6 sends the token from the upload's netrc file.

```r
# example: ~/.Rprofile, the repository platform/cran
options(
  repos = c(CRAN = "https://quader.example.com/api/cran/platform/cran"),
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

### Set up client

**Set up client** gives the lines for R, renv and pak; an install runs as `Rscript -e '…'`.

![Set up client of a virtual CRAN repository: the token in ~/.netrc, the repository named CRAN in ~/.Rprofile](../shots/setup-cran.light.webp)

| Tab | Configured in | Install a version |
|---|---|---|
| R | `~/.Rprofile` | `remotes::install_version("acmehello", "1.0.0")` |
| renv | `.Rprofile`, `~/.Renviron` | `renv::install("acmehello@1.0.0")` |
| pak | `~/.Rprofile` | `pak::pkg_install("acmehello@1.0.0")` |

For a private CA, pak needs `options(async_http_cainfo = "<CA file>")`.

### A package's page

**Current** is what `install.packages` installs: a local's highest version, or what a remote's upstream lists. A local's others are
**Archived**, installed by version. Two Current marks name their repositories. **Files** names binaries by platform and R version,
the head [what installing runs](../use/packages.md#a-versions-page).

## Use CRAN through Quader

Create a **Remote**; **CRAN** (`https://cloud.r-project.org/`) is filled in, Bioconductor's three repositories
for R 4.6 are one click away, or an administrator switches on `upstream/cran` in
[Upstream registries](../administer/upstream-registries.md). Another repository is entered by its root, with `src/contrib/` below.
Then name it in R:

```r
# example: ~/.Rprofile, the remote platform/cran-cloud
options(repos = c(CRAN = "https://quader.example.com/api/cran/platform/cran-cloud"))
install.packages("here")
```

A private remote needs the netrc file of [Install from the repository](#install-from-the-repository).

| What | How a remote answers |
|---|---|
| the indexes | from the upstream's `PACKAGES.gz` (else `PACKAGES`), asked again after ten minutes |
| `src/contrib/Meta/archive.rds` | the upstream's older versions and those Quader stores |
| a package file, also from `Archive/` | fetched once, checked against the index's `MD5sum` or `SHA256`; an archived file unchecked, as CRAN names no sum |
| the upstream is down | what Quader stored is still listed and installed, also after the upstream drops it |

A reader who may not fetch new packages is listed what the remote stores; another file answers `403`. `checksumPolicy: require`
cannot be set: CRAN names MD5 sums only.

**Test connection** reads the upstream in stages:

| Stage | Checks | Fails on |
|---|---|---|
| Format | an index is there | a web page, or no index: the reason names the root to enter |
| Index | R reads the whole index; the number of packages | an index R cannot read |
| Package file | the first package's file against its sum; a redirect's host | a missing file, other bytes |

An R-universe's files come from `r2.ropensci.org`; the remote follows that redirect. A file past 64 MiB is checked
at its first install.

### Mirror

In the mode [**Mirror**](../administer/remote-repositories.md#mirror) a remote stores, in background passes, the current source package
of each name **Mirror only these packages** lists. A pattern with `*` mirrors nothing: name packages exactly.
Binaries and older versions come when a client first asks.

The tab **Upstream** [searches the index](../security/remote-curation.md#the-tab-upstream) for a part of a name.
**Look up by exact name** lists a package's versions, the archived ones included.

## One URL for R: a virtual repository

A virtual over your local repository and a remote of CRAN gives R one URL, for installs and your CI's uploads.

```r
# example: ~/.Rprofile, the virtual platform/cran-all over platform/cran and platform/cran-cloud
options(
  repos = c(CRAN = "https://quader.example.com/api/cran/platform/cran-all"),
  netrc = path.expand("~/.netrc")
)
install.packages("acmehello")
```

| What | From |
|---|---|
| a package and all its versions | the first member, in your order, that holds it |
| a package your local repository holds | the local one; no remote is asked, so a public namesake cannot take its place |
| `Meta/archive.rds`, `Archive/`, a file | the member the index takes the package from first |
| an upload to the virtual's URL | its deployment target; without one `405 no_deploy_target` |

A member that cannot answer is left out. A reader who may not fetch through a remote member sees only what Quader stores. Put CRAN before an R-universe: the first member wins a name, not the highest version.

## Delete, restore, copy and move

| Act | What R sees next |
|---|---|
| delete a file | it leaves the index; its version leaves with its last file |
| restore from the trash | the file and its version are back |
| delete for good | the version may be uploaded again, with any bytes |
| copy or move a version | its files in the same directories of the target, checked as an upload |

A file in the trash blocks its version's upload and copy until it is restored or deleted for good.

## Signatures

A package R 4.6 built with `--sign` carries `SHA256.sig` over its `SHA256` file. Quader checks it with the OpenPGP keys an administrator
trusts for publishers, and shows **Verified** or why not. A package with hidden files, which R does not
sign, reads **Not verified: files without a signature**. Quader attests every package file it receives.

## Advisories

Quader checks every stored version against the R Consortium's advisories from osv.dev
([Vulnerabilities](../security/vulnerabilities.md)). A package uploaded to a local repository counts as internal and gets none, unless
the repository's settings match **Every package**. No source has an end of life for R, so no runtime is graded.

## Dependencies and cleanup

Each package of `Depends`, `Imports`, `LinkingTo`, `Suggests` and `Enhances` is a dependency with its conditions, such as
`readxl (>= 1.1.0)`. R and the packages R ships, such as `stats`, are shown and not counted. A cleanup rule's
release line is the version's first three numbers: `1.0-2` is `1.0.2`.

## On a customer endpoint

An [exposure rule](../operate/endpoints.md#exposure-rules) narrows by names, versions and a range as R writes it: `>= 1.2` or
`>= 1.2, < 2.0`. The indexes, `Meta/archive.rds` and `Archive/` name only what the rules expose.

## Create a repository

**New CRAN repository** asks the class and the key. A remote asks the upstream, a virtual its **Members** and its **Deployment target**.

![New CRAN repository with the class Local, and the key](../shots/new-cran.light.webp)

## Refusals

curl prints Quader's code and sentence with `--fail-with-body`, such as `cran_version_exists: acmehello 1.0.0 is already in cran
with other content; upload a new version.`

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or an invalid one: check the netrc file |
| `cran_wrong_path` | the file belongs at the path the sentence names |
| `cran_invalid_package` | no readable R package, or a path too long for plain tar: the member is named |
| `cran_version_exists` | the version is stored with other bytes, as a version R holds equal, or in the trash |
| `cran_name_taken` | the name is stored in another spelling |
| `name_reserved`, `package_owned_by_other_owner` | the name, in any case, is reserved or owned |
| `payload_too_large` | larger than the repository takes |
| `shadows_remote_package` | a remote repository serves this name |
| `no_deploy_target` | the virtual repository takes no upload: upload to a local repository |
| `shadow_check_unavailable` | an online remote member has no index yet, its upstream does not answer; retry, or upload with **manage** |
