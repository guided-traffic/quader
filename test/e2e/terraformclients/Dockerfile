# One client of the Terraform e2e set (formats/terraform.md R-TF-014, Q-TF-4): the release binary of one Terraform or OpenTofu release on
# the pinned Debian 13 slim image, plus what a test pod needs and the client under test does not provide: curl (the publish of the setup
# snippets) and the forwarder that carries the bound host and the edge's port to the cluster. It is a test image, never pushed, built by
# test/e2e/terraformclients/build.sh and loaded into kind by deploy/dev/e2e.sh. Not baked in: the dev CA (the pod mounts it; the pod's
# environment points the client's TLS at it through SSL_CERT_FILE, which Go reads on Linux) and any credential.
#
#   BASE_IMAGE            E2E_TERRAFORMCLIENTS_BASE_IMAGE of tools/versions.env
#   CLIENT                terraform or tofu: the name of the release archive and where it is published (releases.hashicorp.com, the
#                         GitHub releases of opentofu/opentofu)
#   VERSION               the release, v<major>.<minor>.<patch> (E2E_TERRAFORMCLIENTS_TERRAFORM15_VERSION, TERRAFORM_VERSION, TOFU_VERSION)
#   SHA256_LINUX_AMD64, SHA256_LINUX_ARM64   the SHA-256 of the release's linux archive of each architecture, from its SHA256SUMS
#   --build-context fwd=<dir>   a directory with the static forwarder fwd-linux-<arch> (build.sh builds it)
#   --build-context ci=<dir>    .github/scripts/apt-install.sh and fetch.sh (build.sh copies them): every fetch of the build runs
#                         through one of them, bounded per attempt and retried, so a stalled mirror fails the build within minutes
#                         and names the fetch (docs/developer/e2e.md#the-images-of-a-ci-leg); mounted for the RUN alone, in no layer
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG TARGETARCH
ARG CLIENT
ARG VERSION
ARG SHA256_LINUX_AMD64
ARG SHA256_LINUX_ARM64
# No call of HashiCorp's update check from a test pod (OpenTofu has none).
ENV CHECKPOINT_DISABLE=1
# The archive is checked against its pinned SHA-256 before it is unpacked, and a release that prints another version than its pin fails
# the build. ca-certificates is for the build's own download; the pod trusts the dev CA alone.
RUN --mount=type=bind,from=ci,target=/ci set -eu; \
    QUADER_APT_OPTIONS="-o APT::Install-Recommends=false" bash /ci/apt-install.sh ca-certificates curl unzip; \
    v="${VERSION#v}"; \
    case "$TARGETARCH" in amd64) sum="$SHA256_LINUX_AMD64" ;; arm64) sum="$SHA256_LINUX_ARM64" ;; *) echo "no digest for linux/$TARGETARCH" >&2; exit 1 ;; esac; \
    case "$CLIENT" in \
      terraform) url="https://releases.hashicorp.com/terraform/$v/terraform_${v}_linux_${TARGETARCH}.zip"; product=Terraform ;; \
      tofu) url="https://github.com/opentofu/opentofu/releases/download/v$v/tofu_${v}_linux_${TARGETARCH}.tar.gz"; product=OpenTofu ;; \
      *) echo "unknown client $CLIENT" >&2; exit 1 ;; \
    esac; \
    file="/tmp/${url##*/}"; \
    bash /ci/fetch.sh "$CLIENT $VERSION for linux/$TARGETARCH" 180 3 curl --fail --silent --show-error --location --connect-timeout 10 --output "$file" "$url"; \
    echo "$sum  $file" | sha256sum --check --strict -; \
    case "$file" in *.zip) unzip -q "$file" terraform -d /usr/local/bin ;; *) tar -xzf "$file" -C /usr/local/bin tofu ;; esac; \
    rm "$file"; \
    rm -rf /var/lib/apt/lists/*; \
    test "$("$CLIENT" version | head -n 1)" = "$product v$v"
COPY --from=fwd fwd-linux-${TARGETARCH} /usr/local/bin/fwd
COPY clean.sh /usr/local/bin/quader-clean
COPY entrypoint.sh /usr/local/bin/quader-entrypoint.sh
ENTRYPOINT ["/usr/local/bin/quader-entrypoint.sh"]
