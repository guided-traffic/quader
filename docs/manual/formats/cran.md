# CRAN

Keep the R packages you build, source and binaries, in a repository R installs from like CRAN.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Local | the packages you upload | `curl -T` to upload; R's `repos` to install |

A package is the `Package` of its DESCRIPTION, such as `acmehello`. Its version is the `Version`, such as `1.0.0` or `1.0-2`.

## What works today

| Act | State |
|---|---|
| uploading a source package or a binary with `curl -T` | works |
| downloading a stored file at its path with `curl --netrc -O` | works |
| `install.packages()` and `available.packages()` with R 4.6 | works |
| an older version from `Archive/`, as `remotes::install_version` reads it | works |
| a reader who may read some packages only: the others are not in the index | works |
| `renv`, `pak` | not tested yet |
| deleting a version and uploading it again with other bytes | not yet |
| a remote of CRAN or Bioconductor, a virtual repository | not yet |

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

## Create a repository

**New CRAN repository** asks the key.

![New CRAN repository with the class Local, and the key](../shots/new-cran.light.png)

## Refusals

curl prints Quader's code and sentence with `--fail-with-body`, such as `cran_version_exists: acmehello 1.0.0 is already in cran
with other content; upload a new version.`

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or one that is unknown, expired or revoked: check the netrc file |
| `cran_wrong_path` | the file belongs at another path, which the sentence names |
| `cran_invalid_package` | the file is no R package Quader reads: the sentence names the member and why |
| `cran_version_exists` | the version is stored with other bytes, or as a version R holds equal |
| `cran_name_taken` | the repository holds the name in another spelling |
| `payload_too_large` | the file is larger than the repository takes |
| `shadows_remote_package` | a remote repository serves a package of this name |
