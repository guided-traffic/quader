# The RDS fixtures of internal/formats/cran/rds, written once by R 4.6.2 and never by a test (formats/cran.md R-CRAN-005,
# R-CRAN-009, R-CRAN-018). Run from this directory, without network:
#
#   docker run --rm --network none -v "$PWD":/w -w /w \
#     r-base@sha256:f5160a355151f6970a71a8c21a86fce16ad01330b95e64a7b1e60b5c0f44560f Rscript make.R
#
# The digest is the index of the official image r-base:4.6.2 (linux/arm64 was run). Every file is under 2 KB. A new run changes
# the MD5sum of packages.rds (the tarballs carry their time) and the ctime of the archive's files, which rds_test.go holds as
# literals.
stopifnot(getRversion() == "4.6.2", l10n_info()[["UTF-8"]])
Sys.setenv(TZ = "UTC")
plain <- function(x, file, version = 3) saveRDS(x, file, version = version, compress = FALSE)

work <- tempfile("rds")
dir.create(work)

# PACKAGES.rds as tools::write_PACKAGES writes it: two source packages, one with a continuation line in Depends, one without
# Depends (NA), a UTF-8 Title through the extra field.
src <- file.path(work, "src")
dir.create(src)
desc <- list(
  acmehello = c("Package: acmehello", "Version: 1.0.0", "Title: Gr\u00fc\u00dfe from Acme",
                "Depends: R (>= 4.1.0),", "    utils", "License: MIT + file LICENSE", "Encoding: UTF-8",
                "NeedsCompilation: no"),
  tinystub = c("Package: tinystub", "Version: 0.2.0", "Title: A Stub", "Imports: acmehello (>= 1.0.0)",
               "License: GPL-2", "NeedsCompilation: yes"))
for (p in names(desc)) {
  d <- file.path(work, "build", p)
  dir.create(d, recursive = TRUE)
  writeLines(enc2utf8(desc[[p]]), file.path(d, "DESCRIPTION"), useBytes = TRUE)
  ver <- sub("Version: ", "", grep("^Version: ", desc[[p]], value = TRUE))
  owd <- setwd(file.path(work, "build"))
  tar(file.path(src, sprintf("%s_%s.tar.gz", p, ver)), p, compression = "gzip", tar = "internal")
  setwd(owd)
}
tools::write_PACKAGES(src, type = "source", fields = "Title", rds_compress = FALSE)
file.copy(file.path(src, "PACKAGES.rds"), "packages.rds", overwrite = TRUE)
db <- readRDS("packages.rds")
dput(db)
# The index of a directory without packages: the same steps on a matrix of no rows.
empty <- matrix(character(0), 0, 2, dimnames = list(NULL, c("Package", "Version")))
rownames(empty) <- empty[, "Package"]
plain(empty, "packages-empty.rds")

# Meta/archive.rds as CRAN serves it, with the columns of formats/cran.md Q-CRAN-9: file.info of the archived files, oldest
# first, named by package.
arch <- file.path(work, "Archive")
files <- list(acmehello = c("acmehello_0.9.0.tar.gz" = "2026-01-02 03:04:05", "acmehello_0.9.1.tar.gz" = "2026-03-04 05:06:07"),
              tinystub = c("tinystub_0.1.0.tar.gz" = "2025-12-24 18:00:00"))
for (p in names(files)) {
  dir.create(file.path(arch, p), recursive = TRUE)
  for (f in names(files[[p]])) {
    path <- file.path(arch, p, f)
    writeBin(charToRaw(f), path)
    Sys.chmod(path, "644")
    Sys.setFileTime(path, as.POSIXct(files[[p]][[f]], tz = "UTC"))
  }
}
owd <- setwd(arch)
archive <- lapply(names(files), function(p) {
  paths <- file.path(p, names(files[[p]]))
  file.info(paths[order(file.mtime(paths))], extra_cols = FALSE)
})
names(archive) <- names(files)
setwd(owd)
plain(archive, "archive.rds")
saveRDS(archive, "archive-v2-gzip.rds", version = 2, compress = "gzip")
saveRDS(archive, "archive-bzip2.rds", version = 3, compress = "bzip2")
saveRDS(archive, "archive-xz.rds", version = 3, compress = "xz")
plain(setNames(list(), character(0)), "archive-empty.rds")
for (p in names(archive)) for (col in c("mtime", "ctime", "atime")) cat(p, col, sprintf("%.17g", unclass(archive[[p]][[col]])), "\n")
dput(archive)

# The ALTREP classes the strict reader expands: compact sequences and wrappers.
seqs <- list(int = 1:3, down = 5:3, real = as.numeric(1:2), sorted = sort(c(3L, 1L, 2L)))
plain(seqs, "altrep.rds")
for (x in seqs) .Internal(inspect(x))

# What the strict reader refuses: a closure, an environment holding a promise, and the dots of a call, whose element is a
# promise.
plain(function(x) x + 1, "closure.rds")
env <- new.env(parent = emptyenv())
delayedAssign("p", 1 + 2, assign.env = env)
plain(env, "environment.rds")
dots <- (function(...) get("..."))(1 + 2)
plain(dots, "promise.rds")

print(file.size(list.files(pattern = "[.]rds$")))
