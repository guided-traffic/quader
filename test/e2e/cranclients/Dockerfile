# The client image of the e2e set cran (formats/cran.md R-CRAN-022, R-CRAN-028, Q-CRAN-36, docs/developer/e2e.md#the-cran-tests): the
# official r-base image at its pinned digest, R as it brings it, with renv and remotes from CRAN's source tarballs and pak's binary for the
# image's R and architecture from the registry pak's own repository names (ghcr.io, by its digest), each file checked against its pinned
# SHA-256 before R installs it, plus the forwarder that lets the clients use the repository URL unchanged. The image has no curl program,
# so renv downloads with R's libcurl as a plain installation does. It is a test image, never pushed, built by
# test/e2e/cranclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it and names it in
# CURL_CA_BUNDLE), the repository URL and any credential (each case writes its own HOME).
#
#   BASE_IMAGE                          E2E_CRANCLIENTS_IMAGE of tools/versions.env
#   RENV_VERSION, RENV_SHA256           E2E_CRANCLIENTS_RENV_VERSION and _RENV_SHA256: renv's release and its source tarball's SHA-256
#   REMOTES_VERSION, REMOTES_SHA256     E2E_CRANCLIENTS_REMOTES_VERSION and _REMOTES_SHA256
#   PAK_VERSION                         E2E_CRANCLIENTS_PAK_VERSION: pak's release
#   PAK_SHA256_AMD64, PAK_SHA256_ARM64  E2E_CRANCLIENTS_PAK_SHA256_LINUX_AMD64 and _ARM64: the SHA-256 of pak's binary for the image's R
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
#   --build-context ci=<dir>    .github/scripts/fetch.sh (build.sh copies it): every download runs through it, bounded per attempt and
#                         retried (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN alone, in no layer
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
ARG RENV_VERSION
ARG RENV_SHA256
ARG REMOTES_VERSION
ARG REMOTES_SHA256
ARG PAK_VERSION
ARG PAK_SHA256_AMD64
ARG PAK_SHA256_ARM64
# fetch.R takes a CRAN source tarball from src/contrib, or from Archive/ once a newer release replaced it, and pak's binary by its digest.
# The checks after the install hold what the set relies on: each client is the pinned release, and pak's binary was built for this R.
RUN --mount=type=bind,from=ci,target=/ci --mount=type=bind,source=fetch.R,target=/fetch.R set -eu; \
    case "$TARGETARCH" in amd64) pak_sha="$PAK_SHA256_AMD64" ;; arm64) pak_sha="$PAK_SHA256_ARM64" ;; *) echo "no pak pin for $TARGETARCH" >&2; exit 1 ;; esac; \
    tmp="$(mktemp -d)"; \
    bash /ci/fetch.sh "renv ${RENV_VERSION} from cloud.r-project.org" 180 3 Rscript /fetch.R cran renv "$RENV_VERSION" "$tmp/renv.tar.gz"; \
    echo "${RENV_SHA256}  $tmp/renv.tar.gz" | sha256sum --check --strict -; \
    bash /ci/fetch.sh "remotes ${REMOTES_VERSION} from cloud.r-project.org" 180 3 Rscript /fetch.R cran remotes "$REMOTES_VERSION" "$tmp/remotes.tar.gz"; \
    echo "${REMOTES_SHA256}  $tmp/remotes.tar.gz" | sha256sum --check --strict -; \
    bash /ci/fetch.sh "pak ${PAK_VERSION} from ghcr.io" 300 3 Rscript /fetch.R ghcr r-lib/pak "$pak_sha" "$tmp/pak.tar.gz"; \
    echo "${pak_sha}  $tmp/pak.tar.gz" | sha256sum --check --strict -; \
    R CMD INSTALL "$tmp/renv.tar.gz" "$tmp/remotes.tar.gz" "$tmp/pak.tar.gz"; \
    rm -rf "$tmp"; \
    Rscript -e 'v <- function(p) as.character(packageVersion(p)); stopifnot(v("renv") == Sys.getenv("RENV_VERSION"), v("remotes") == Sys.getenv("REMOTES_VERSION"), v("pak") == Sys.getenv("PAK_VERSION")); built <- sub("^R ([0-9]+[.][0-9]+).*", "\\1", packageDescription("pak")$Built); if (built != paste(R.version$major, sub("[.].*", "", R.version$minor), sep = ".")) stop("pak was built for R ", built)'
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
# The base image starts in /, which the client's user may not write to; each case works below /tmp.
WORKDIR /tmp
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
