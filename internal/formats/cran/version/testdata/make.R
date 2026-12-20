# Writes answers.txt: R 4.6.2's answers for the versions, pairs, names and dependency fields of the files beside it. Run it once with
# the pinned image, never in CI; the Go tests read the table and run no R:
#
#   docker run --rm --network none -v "$PWD/internal/formats/cran/version/testdata:/t" -w /t \
#     r-base:4.6.2@sha256:f5160a355151f6970a71a8c21a86fce16ad01330b95e64a7b1e60b5c0f44560f Rscript make.R
#
# Lines, tab-separated:
#   version <input> <TRUE|FALSE: package_version(strict = FALSE) gave parts> <as.character of it, or ->
#   pair <a> <b> <-1|0|1> <a < b> <a <= b> <a == b> <a != b> <a >= b> <a > b>
#   name <input> <TRUE|FALSE: matches valid_package_name of .standard_regexps()>
#   dep <line of deps.txt> <entry> <name> <op or -> <version as.character, or ->     (tools:::.split_dependencies)
# In deps.txt the two characters \n stand for a line feed and \t for a tab.

re <- .standard_regexps()
read <- function(f) readLines(f, encoding = "UTF-8")
out <- sprintf("# %s, make.R", R.version.string)

for (s in read("versions.txt")) {
  v <- suppressWarnings(package_version(s, strict = FALSE))
  ok <- length(unclass(v)[[1L]]) > 0L
  out <- c(out, paste("version", s, ok, if (ok) as.character(v) else "-", sep = "\t"))
}

for (line in read("pairs.txt")) {
  p <- strsplit(line, " ", fixed = TRUE)[[1L]]
  a <- package_version(p[1L]); b <- package_version(p[2L])
  cmp <- if (a < b) -1L else if (a > b) 1L else 0L
  ops <- c(a < b, a <= b, a == b, a != b, a >= b, a > b)
  out <- c(out, paste("pair", p[1L], p[2L], cmp, paste(ops, collapse = " "), sep = "\t"))
}

for (s in read("names.txt")) {
  out <- c(out, paste("name", s, grepl(sprintf("^%s$", re$valid_package_name), s), sep = "\t"))
}

deps <- read("deps.txt")
for (i in seq_along(deps)) {
  field <- gsub("\\t", "\t", gsub("\\n", "\n", deps[i], fixed = TRUE), fixed = TRUE)
  parts <- tools:::.split_dependencies(field)
  for (j in seq_along(parts)) {
    d <- parts[[j]]
    op <- if (is.null(d$op)) "-" else d$op
    ver <- if (is.null(d$version)) "-" else as.character(d$version)
    out <- c(out, paste("dep", i, j, d$name, op, ver, sep = "\t"))
  }
}

writeLines(out, "answers.txt", useBytes = TRUE)
