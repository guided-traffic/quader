A remote repository is a cache in front of another R package repository: CRAN's cloud mirror, a Bioconductor repository or an R-universe. The first request for an index or a package goes to the upstream; later requests are answered from Quader.

- An index is asked again after ten minutes. A package file never changes once stored.
- Every file is checked against its index entry's `SHA256`, else its `MD5sum`, before it is kept.
- An older version is read through the upstream's `Meta/archive.rds` and `Archive/` where the upstream has them, as CRAN does. Bioconductor and R-universe have none: there only the versions Quader stored stay installable.
- A version Quader holds stays installable when the upstream drops it.
- A remote takes no upload; it answers one with `405`.
