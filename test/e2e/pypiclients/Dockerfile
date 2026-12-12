# The client image of the PyPI e2e set (formats/pypi.md R-PYPI-019, Q-PYPI-21): the official Python image at its pinned digest with pip,
# uv, Poetry and Twine of their pinned releases, every other package at the exact version of constraints.txt, plus the forwarder that lets
# the clients use the repository URL unchanged. It is a test image, never pushed, built by test/e2e/pypiclients/build.sh and loaded into
# kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it; the pod's environment points the clients' TLS at it), the
# repository URLs and any credential (the tests write each client's configuration per command, in a clean home).
#
#   BASE_IMAGE      E2E_PYPICLIENTS_IMAGE of tools/versions.env
#   PIP_VERSION, UV_VERSION, POETRY_VERSION, TWINE_VERSION   E2E_PYPICLIENTS_<CLIENT>_VERSION, the releases under test
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
#   --build-context ci=<dir>    .github/scripts/fetch.sh (build.sh copies it): the pip installs run through it, bounded per attempt and
#                         retried, so a stalled index fails the build within minutes and names the fetch
#                         (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN alone, in no layer
#
# The environment keeps the clients to Quader and to what the set runs: no pip version check against pypi.org, no Python that uv would
# download from GitHub (the image's Python is the one), and keyring's null backend, so that pip and Poetry find no keyring, as on a CI
# runner without a desktop session, instead of trying a D-Bus that is not there. None of it changes a request to a repository.
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
ARG PIP_VERSION
ARG UV_VERSION
ARG POETRY_VERSION
ARG TWINE_VERSION
ENV PYTHONDONTWRITEBYTECODE=1 PIP_DISABLE_PIP_VERSION_CHECK=1 PIP_ROOT_USER_ACTION=ignore UV_PYTHON_DOWNLOADS=never \
    PYTHON_KEYRING_BACKEND=keyring.backends.null.Keyring
COPY constraints.txt /tmp/constraints.txt
# pip's --timeout ends a silent connection at 30 s, fetch.sh's bound an attempt that trickles. pip moves itself first, then installs the
# other three, one fetch per RUN; the checks after it hold what the set relies on: the four are the pinned releases, and nothing else is
# installed than what the constraints pin (a dependency they miss would float).
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    bash /ci/fetch.sh "pip install of pip ${PIP_VERSION} (pypi.org)" 180 3 \
      python -m pip install --no-cache-dir --timeout 30 "pip==${PIP_VERSION}"
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    bash /ci/fetch.sh "pip install of uv ${UV_VERSION}, Poetry ${POETRY_VERSION} and Twine ${TWINE_VERSION} (pypi.org)" 180 3 \
      pip install --no-cache-dir --timeout 30 --constraint /tmp/constraints.txt \
        "uv==${UV_VERSION}" "poetry==${POETRY_VERSION}" "twine==${TWINE_VERSION}"; \
    pip check; \
    pip freeze --all | grep -v -E '^(pip|uv|poetry|twine)==' | LC_ALL=C sort -f >/tmp/installed.txt; \
    grep -v '^#' /tmp/constraints.txt | LC_ALL=C sort -f | diff - /tmp/installed.txt; \
    rm /tmp/constraints.txt /tmp/installed.txt; \
    pip --version | grep -q "^pip ${PIP_VERSION} "; \
    uv --version | grep -q "^uv ${UV_VERSION}\b"; \
    poetry --version | grep -q "(version ${POETRY_VERSION})"; \
    twine --version | grep -q "^twine version ${TWINE_VERSION} "
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY clean.sh /usr/local/bin/quader-clean
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
