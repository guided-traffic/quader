{{if eq .Class "local"}}This repository serves your packages alone. For CRAN's as well, set up {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository,{{else}}a virtual repository of your project{{end}} in its place: R names one repository.

{{end}}{{if eq .Client "pak"}}pak reads `~/.Rprofile` like R. The address names the user `quader` and no password: pak then takes the password of that user and host from `~/.netrc`. Its three options keep pak's repositories and metadata inside Quader:

- `pkg.use_bioconductor = FALSE`: pak adds no Bioconductor repositories of its own.
- `pkg.cran_metadata_url`: pak asks Quader for `METADATA2.gz` and goes on without it. Package sizes then show as unknown.
- `pkg.sysreqs_db_update = FALSE`: pak keeps the system-requirements database it shipped with and fetches none from a Git repository.

pak still fetches one file of Bioconductor's system requirements from github.com at each metadata update, and goes on without it. pak trusts only the certificate authorities it ships: with a private CA, add `options(async_http_cainfo = "<CA file>")`.
{{else if eq .Client "renv"}}renv reads the project's `.Rprofile`. Put the line there, then run `renv::init()`, which keeps it and adds its own. `renv::snapshot()` writes the address into `renv.lock`.

`RENV_DOWNLOAD_METHOD=libcurl` in `~/.Renviron` makes renv download with R's libcurl, which reads `options(netrc)`. Without it, renv runs a `curl` program where one is on the `PATH`; that program reads no netrc file of R's. `netrc` on a line of `~/.curlrc` works as well.

For a version that is no longer current, renv asks crandb.r-pkg.org about it first and goes on without an answer.
{{else}}R reads `~/.Rprofile` at every start. The line names this repository `CRAN`{{if and .RequiresAuth (not .Anonymous)}} and the netrc file, which R 4.6 reads for every download{{end}}.
{{end}}
The address has no trailing slash, as CRAN names a mirror: remotes adds a slash of its own. The repository is named `CRAN`: R asks for a mirror when `CRAN` is not set, pak adds a `CRAN` of its own when none is named, and renv records the name in `renv.lock`. `getOption("repos")` shows what R reads.

Left out on purpose:

- **A credential in the address**, as `https://user:secret@…`: R, renv and remotes print the address with it in every progress line.
- **`headers = c(Authorization = "Bearer <token>")`**, the form for R before 4.6: only the calls given it send it, and renv and pak take none.
- **BiocManager**: it adds bioconductor.org's own repositories, whatever the session names. Add a remote of Bioconductor to the virtual repository instead.
