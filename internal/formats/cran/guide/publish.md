A package is uploaded by a `PUT` of the file to the directory R reads it from. curl names the file itself when the address ends in a slash:

```sh
R CMD build .
curl --fail-with-body --netrc -T acmehello_1.0.0.tar.gz {{.RegistryURL}}src/contrib/
```

A binary `R CMD INSTALL --build` wrote goes to the directory of its R version and platform: `bin/windows/contrib/4.6/` for a `.zip`, `bin/macosx/<build>/contrib/4.6/` for a `.tgz`, `bin/linux/<build>/contrib/4.6/` for R 4.6's Linux binaries.{{if eq .Class "local"}} **Upload package** on the repository's page reads the file's `DESCRIPTION` and proposes the directory.{{end}}

Quader reads the file's `DESCRIPTION` before anything is stored. It refuses with `422` a file it cannot read and one whose path is not its own; the answer names the path it belongs at. A version that is already there with other bytes is refused with `409`. The next index lists the version at once.{{if eq .Class "virtual"}} The virtual repository passes the upload to its deployment target.{{end}}
