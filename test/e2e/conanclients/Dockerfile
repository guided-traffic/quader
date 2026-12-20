# The client image of the e2e set conan (formats/conan.md R-CONAN-023, R-CONAN-030, Q-CONAN-37, docs/developer/e2e.md#the-conan-tests): the
# official Python image the PyPI set pins, at its digest, with Conan of the pinned release and every package it needs at the version and
# the hashes of constraints.txt, plus the forwarder that lets the client use the repository URL unchanged. No compiler: the set's recipes
# are header-only. It is a test image, never pushed, built by test/e2e/conanclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not
# baked in: the dev CA (the pod mounts it; each case names it as Conan's core.net.http:cacert_path), the remote's URL and any credential
# (each case writes its own CONAN_HOME).
#
#   BASE_IMAGE      E2E_PYPICLIENTS_IMAGE of tools/versions.env
#   CONAN_VERSION   E2E_CONANCLIENTS_CONAN_VERSION, the release under test
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
#   --build-context ci=<dir>    .github/scripts/fetch.sh (build.sh copies it): the pip install runs through it, bounded per attempt and
#                         retried, so a stalled index fails the build within minutes and names the fetch
#                         (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN alone, in no layer
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
ARG CONAN_VERSION
ENV PYTHONDONTWRITEBYTECODE=1 PIP_DISABLE_PIP_VERSION_CHECK=1 PIP_ROOT_USER_ACTION=ignore
COPY constraints.txt /tmp/constraints.txt
# pip's --timeout ends a silent connection at 30 s, fetch.sh's bound an attempt that trickles; --require-hashes checks every file it
# downloads against constraints.txt. The checks after it hold what the set relies on: Conan is the pinned release, and nothing is
# installed that the constraints do not pin.
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    bash /ci/fetch.sh "pip install of Conan ${CONAN_VERSION} (pypi.org)" 180 3 \
      pip install --no-cache-dir --timeout 30 --require-hashes --constraint /tmp/constraints.txt "conan==${CONAN_VERSION}"; \
    pip check; \
    pip freeze | LC_ALL=C sort -f >/tmp/installed.txt; \
    grep -E '^[A-Za-z]' /tmp/constraints.txt | sed 's/ .*//' | LC_ALL=C sort -f | diff - /tmp/installed.txt; \
    rm /tmp/constraints.txt /tmp/installed.txt; \
    test "$(conan --version)" = "Conan version ${CONAN_VERSION}"
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
# The base image starts in /, which the client's user may not write to; each case works below /tmp.
WORKDIR /tmp
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
