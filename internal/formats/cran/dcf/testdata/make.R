# Writes answers.txt: what R 4.6.2's read.dcf reads from every file of cases/, once with R's default (every field folded, as
# available.packages reads an index) and once with the fields tools:::.read_description keeps white (as R reads a DESCRIPTION).
# Run it once with the pinned image, never in CI; the Go test reads the table and runs no R:
#
#   docker run --rm --network none -v "$PWD/internal/formats/cran/dcf/testdata:/t" -w /t \
#     r-base:4.6.2@sha256:f5160a355151f6970a71a8c21a86fce16ad01330b95e64a7b1e60b5c0f44560f Rscript make.R
#
# A line is "<case>\t<mode>\t<record>\t<field>\t<value>", "<case>\t<mode>\trecords\t<n>" or "<case>\t<mode>\terror". A value is escaped:
# a backslash as \\, a line feed as \n, a tab as \t, a carriage return as \r and every other byte below 0x20 as \xHH.

escape <- function(s) {
  bytes <- as.integer(charToRaw(s))
  out <- vapply(bytes, function(b) {
    if (b == 92L) "\\\\"
    else if (b == 10L) "\\n"
    else if (b == 9L) "\\t"
    else if (b == 13L) "\\r"
    else if (b < 32L) sprintf("\\x%02X", b)
    else rawToChar(as.raw(b))
  }, "")
  paste(out, collapse = "")
}

modes <- list(folded = NULL, kept = tools:::.keep_white_description_fields)
lines <- c(sprintf("# %s, read.dcf of every file of cases/ (make.R)", R.version.string))
for (f in sort(list.files("cases", pattern = "\\.dcf$"))) {
  name <- sub("\\.dcf$", "", f)
  for (mode in names(modes)) {
    m <- tryCatch(read.dcf(file.path("cases", f), keep.white = modes[[mode]]), error = function(e) NULL)
    if (is.null(m)) {
      lines <- c(lines, paste(name, mode, "error", sep = "\t"))
      next
    }
    lines <- c(lines, paste(name, mode, "records", nrow(m), sep = "\t"))
    for (i in seq_len(nrow(m))) {
      for (field in colnames(m)) {
        v <- m[i, field]
        if (is.na(v)) next
        lines <- c(lines, paste(name, mode, i, escape(field), escape(v), sep = "\t"))
      }
    }
  }
}
writeLines(lines, "answers.txt", useBytes = TRUE)
