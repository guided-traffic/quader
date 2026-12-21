# Fetches one file for the build of the CRAN client image (test/e2e/cranclients/Dockerfile) with R's libcurl, as the image has no curl
# program; .github/scripts/fetch.sh bounds and repeats each run, and the Dockerfile checks the file's SHA-256 afterwards.
#
#   Rscript fetch.R cran <package> <version> <file>     the source tarball from CRAN's src/contrib, or from src/contrib/Archive/<package>/
#                                                        once a newer release has replaced it there
#   Rscript fetch.R ghcr <repository> <sha256> <file>   a blob of ghcr.io by its digest, with the anonymous token the registry hands out:
#                                                        the address pak's own repository names for its binaries (DownloadURL)
args <- commandArgs(trailingOnly = TRUE)
stopifnot(length(args) == 4)
options(timeout = 120)
dest <- args[[4]]
got <- function(url, ...) {
  tryCatch({
    download.file(url, dest, mode = "wb", quiet = TRUE, ...)
    TRUE
  }, error = function(e) FALSE, warning = function(w) FALSE)
}
switch(args[[1]],
  cran = {
    file <- sprintf("%s_%s.tar.gz", args[[2]], args[[3]])
    base <- "https://cloud.r-project.org/src/contrib/"
    if (!got(paste0(base, file)) && !got(sprintf("%sArchive/%s/%s", base, args[[2]], file))) {
      stop("neither src/contrib nor its Archive/ serves ", file)
    }
  },
  ghcr = {
    answer <- paste(readLines(sprintf("https://ghcr.io/token?scope=repository:%s:pull", args[[2]]), warn = FALSE), collapse = "")
    token <- sub('.*"token":"([^"]+)".*', "\\1", answer)
    if (!got(sprintf("https://ghcr.io/v2/%s/blobs/sha256:%s", args[[2]], args[[3]]), headers = c(Authorization = paste("Bearer", token)))) {
      stop("ghcr.io serves no blob sha256:", args[[3]], " of ", args[[2]])
    }
  },
  stop("fetch.R cran|ghcr ...")
)
