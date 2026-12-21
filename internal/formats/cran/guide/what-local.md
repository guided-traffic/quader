A local repository holds the R packages your team uploads, at the address R takes in `repos`: `{{.RegistryURL}}`.

- Source packages lie below `src/contrib/`, binaries below the directory of their R version and platform: `bin/windows/contrib/4.6/`, `bin/macosx/<build>/contrib/4.6/` and, for R 4.6's Linux binaries, `bin/linux/<build>/contrib/4.6/`.
- Each directory's index (`PACKAGES`, `PACKAGES.gz`, `PACKAGES.rds`) lists the newest version of each package. Older versions stay installable by their version, through `src/contrib/Meta/archive.rds` and `Archive/`, as on CRAN.
- A version is uploaded once per directory. The same bytes again are accepted, so a retried CI job passes; other bytes are refused.
- A local repository serves your packages alone. For CRAN's packages through Quader as well, use {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository with this one and a remote of CRAN among its members{{end}}.
