# The fixtures of the index's unit test (formats/cran.md R-CRAN-005, TestR_CRAN_005_ThreeForms), written once by R 4.6.2 and never by
# a test. Run from this directory, without network:
#
#   docker run --rm --network none -v "$PWD":/w -w /w \
#     r-base@sha256:f5160a355151f6970a71a8c21a86fce16ad01330b95e64a7b1e60b5c0f44560f Rscript make.R
#
# It builds three source packages (two versions of acmehello, one of tinystub) and a macOS binary, lets tools::write_PACKAGES index each
# directory, adds the two fields Quader writes beside R's (Published and SHA256, the rest by name after R's standard fields), and saves
# the matrix uncompressed. A new run changes every file: the tarballs carry their time, so their digests change.
stopifnot(getRversion() == "4.6.2", l10n_info()[["UTF-8"]])
Sys.setenv(TZ = "UTC")

work <- tempfile("index")
dir.create(work)

# build writes <dest>/<pkg>_<ver><ext> holding <pkg>/DESCRIPTION alone, as R's internal tar writes it.
build <- function(dest, lines, ext = ".tar.gz") {
  p <- sub("Package: ", "", grep("^Package: ", lines, value = TRUE))
  v <- sub("Version: ", "", grep("^Version: ", lines, value = TRUE))
  d <- file.path(work, "build", paste0(p, "_", v, ext), p)
  dir.create(d, recursive = TRUE)
  writeLines(lines, file.path(d, "DESCRIPTION"))
  owd <- setwd(dirname(d))
  out <- file.path(dest, paste0(p, "_", v, ext))
  tar(out, p, compression = "gzip", tar = "internal")
  setwd(owd)
  file.copy(out, basename(out), overwrite = TRUE)
}

# extras are the fields Quader writes beside write_PACKAGES's: the commit's time and the file's SHA-256 (R-CRAN-005).
extras <- function(dir, db, ext) {
  files <- if ("File" %in% colnames(db)) db[, "File"] else paste0(db[, "Package"], "_", db[, "Version"], ext)
  cbind(db, Published = "2026-12-21 10:00:00 UTC", SHA256 = unname(tools::sha256sum(file.path(dir, files))))
}

src <- file.path(work, "src")
dir.create(src)
build(src, c("Package: acmehello", "Version: 0.9.0", "Title: Says Hello", "Depends: R (>= 4.1.0)", "License: MIT + file LICENSE",
             "NeedsCompilation: no"))
# A continuation line, a field R's index does not take (Title), an empty field (Enhances, NA in the index) and no Priority (NA).
build(src, c("Package: acmehello", "Version: 1.0.0", "Title: Says Hello", "Depends: R (>= 4.1.0),", "    utils",
             "Imports: tinystub (>= 0.2.0)", "Suggests: testthat", "Enhances:", "License: MIT + file LICENSE",
             "NeedsCompilation: no"))
build(src, c("Package: tinystub", "Version: 0.2.0", "Title: A Stub", "LinkingTo: Rcpp", "License: GPL-2", "OS_type: unix",
             "NeedsCompilation: yes"))
tools::write_PACKAGES(src, type = "source", rds_compress = FALSE)
db <- extras(src, readRDS(file.path(src, "PACKAGES.rds")), ".tar.gz")
saveRDS(db, "index-source.rds", version = 3, compress = FALSE)
dput(db)

mac <- file.path(work, "mac")
dir.create(mac)
# Two packages: of a matrix of one row, db[, "Package"] keeps the column's name, and write_PACKAGES saves row names that carry a names
# attribute, which no reader of the index reads and Quader does not write.
build(mac, c("Package: acmehello", "Version: 1.0.0", "Title: Says Hello", "Depends: R (>= 4.1.0)", "License: MIT + file LICENSE",
             "Built: R 4.6.2; aarch64-apple-darwin20; 2026-12-21 09:00:00 UTC; unix"), ".tgz")
build(mac, c("Package: tinystub", "Version: 0.2.0", "Title: A Stub", "License: GPL-2",
             "Built: R 4.6.2; ; 2026-12-21 09:30:00 UTC; unix"), ".tgz")
tools::write_PACKAGES(mac, type = "mac.binary", rds_compress = FALSE)
db <- extras(mac, readRDS(file.path(mac, "PACKAGES.rds")), ".tgz")
saveRDS(db, "index-macos.rds", version = 3, compress = FALSE)
dput(db)

# The index of a directory without packages: the source index's columns and no row.
fields <- c(tools:::.get_standard_repository_db_fields("source"), "Published", "SHA256")
saveRDS(matrix(character(0), 0, length(fields), dimnames = list(NULL, fields)), "index-empty.rds", version = 3, compress = FALSE)

print(file.size(list.files(pattern = "[.](rds|gz|tgz)$")))
