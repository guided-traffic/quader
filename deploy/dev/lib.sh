#!/usr/bin/env bash
# Shared by the scripts in deploy/dev/. Source it; it sets strict mode, reads the pins and
# defines the cluster handles. Nothing here talks to a cluster by itself.

set -euo pipefail

DEV_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$DEV_DIR/../.." && pwd)"
export REPO_ROOT DEV_DIR

NS="${QUADER_DEV_NAMESPACE:-quader}"
STATE_DIR="$REPO_ROOT/.dev"
# The kind cluster, its edge port and its kubeconfig are the checkout's (Q-HA-491), as the image tag is (DEV_TAG below): in the main
# checkout the cluster `quader` on port 8080 in the caller's kubeconfig, the owner's and the pipeline's names; in a git worktree the
# cluster quader-<worktree> (deploy/dev/dev-tag.sh --cluster), an edge port that kind picks free when it creates the cluster
# (hostPort 0; every script reads the port back from the node) and the kubeconfig .dev/kubeconfig of the worktree, so two checkouts
# and two builders never meet on a cluster's name, a port or a kubeconfig. QUADER_DEV_CLUSTER, QUADER_DEV_HTTP_PORT and
# QUADER_DEV_KUBECONFIG set each one; the pipeline sets the first two.
default_cluster="$("$DEV_DIR/dev-tag.sh" --cluster)"
CLUSTER="${QUADER_DEV_CLUSTER:-$default_cluster}"
if [ "$default_cluster" = quader ]; then
  # The host port of the dev edge (HAProxy Ingress, HTTPS). base_url of values-dev.yaml names 8080.
  DEV_HTTP_PORT="${QUADER_DEV_HTTP_PORT:-8080}"
  if [ -n "${QUADER_DEV_KUBECONFIG:-}" ]; then export KUBECONFIG="$QUADER_DEV_KUBECONFIG"; fi
else
  DEV_HTTP_PORT="${QUADER_DEV_HTTP_PORT:-0}"
  export KUBECONFIG="${QUADER_DEV_KUBECONFIG:-$STATE_DIR/kubeconfig}"
fi
unset default_cluster
CTX="kind-${CLUSTER}"
# The files of the upstream registries' accounts this checkout's cluster uses (deploy/dev/upstream-accounts.sh, Q-ARCH-1066): written by
# up.sh from the main checkout's .dev/credentials/upstream-registries.env, the source of the Secret quader-upstream-docker-hub and of
# the nodes' Docker Hub account; down.sh removes them.
# shellcheck disable=SC2034 # read by up.sh and down.sh, which source this file
UPSTREAM_ACCOUNTS_DIR="$STATE_DIR/upstream-accounts"

# One version per tool: every pin comes from tools/versions.env.
set -a
# shellcheck source=/dev/null
. "$REPO_ROOT/tools/versions.env"
set +a

# The tag of every image this checkout builds and runs in the profiles: `dev` in the main checkout, `dev-<worktree>` in a git
# worktree (deploy/dev/dev-tag.sh, QUADER_DEV_TAG overrides), so two checkouts never run each other's image (F-059).
DEV_TAG="$("$DEV_DIR/dev-tag.sh")"
export DEV_TAG
DEV_IMAGE="guidedtraffic/quader:$DEV_TAG"
export DEV_IMAGE
# The Bastion's image of the checkout (make image-bastion, the Containerfile's target bastion, R-BAS-001): what bastion.sh runs.
DEV_BASTION_IMAGE="guidedtraffic/quader-bastion:$DEV_TAG"
export DEV_BASTION_IMAGE

# image_values PREFIX REF appends to RELEASE_VALUES the chart values that make a chart run the image REF (repository:tag): the
# registry, the repository and the tag under PREFIX (image, or a sub-chart's). Without them the chart ran its values' tag `dev`
# whatever image up.sh had loaded (F-058, F-077, F-160). A repository without a host is Docker Hub's, one without a slash
# Docker Hub's library, as docker names them on the kind nodes.
image_values() {
  local prefix="$1" ref="$2" registry repo tag
  case "$ref" in *@*) die "the image $ref is named by digest; the profiles load an image by repository:tag" ;; esac
  tag="${ref##*:}"; repo="${ref%:*}"
  [ "$tag" != "$ref" ] && [ "${tag#*/}" = "$tag" ] || die "the image $ref has no tag"
  registry=docker.io
  case "${repo%%/*}" in
    *.*|*:*|localhost) if [ "${repo#*/}" != "$repo" ]; then registry="${repo%%/*}"; repo="${repo#*/}"; fi ;;
  esac
  [ "$registry" != docker.io ] || [ "${repo#*/}" != "$repo" ] || repo="library/$repo"
  RELEASE_VALUES+=(--set "$prefix.registry=$registry" --set "$prefix.repository=$repo" --set-string "$prefix.tag=$tag" --set "$prefix.digest=")
}

# refuse_image_extra NAME [IMAGE_VAR] refuses the extra helm arguments in the variable NAME (QUADER_HELM_EXTRA,
# QUADER_BASTION_HELM_EXTRA, QUADER_RESTORE_HELM_EXTRA) when they set the chart's image (image, image.registry, image.repository,
# image.tag, image.digest). The script sets those from IMAGE_VAR (QUADER_IMAGE, or bastion.sh's QUADER_BASTION_IMAGE; image_values),
# and helm applies every --set-json, then every --set, then every --set-string, whatever their order on the command line: a `--set
# image.tag=x` after the script's `--set-string image.tag=dev` lost to it without a word, and the interface-mismatch scenario's main
# installation kept the checkout's image (2026-11-23). Another image is IMAGE_VAR.
refuse_image_extra() {
  local name="$1" image_var="${2:-QUADER_IMAGE}" value words w
  value="${!name:-}"
  # a --set takes a comma-separated list of key=value pairs
  read -r -a words <<<"${value//,/ }"
  for w in "${words[@]}"; do
    case "${w#--set*=}" in
      image=* | image.registry=* | image.repository=* | image.tag=* | image.digest=*)
        die "$name sets the chart's image ($w): helm would drop it for the image the script sets from $image_var; give the image as $image_var=<repository>:<tag>" ;;
    esac
  done
}

# Every helm upgrade of the profile keeps two revisions of its release, not helm's ten: each revision is a Secret of up to a
# megabyte, and the internal-secrets-operator caches every Secret of the cluster (after a few dozen runs of dev-up, 78 release
# Secrets of 23 MB in all OOM-killed it at its start, F-127).
export HELM_MAX_HISTORY="${HELM_MAX_HISTORY:-2}"

log() { printf '%s %s\n' "$(date +%H:%M:%S)" "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# image_ci_context DIR copies the two scripts every fetch of a clients image's build runs through (.github/scripts/apt-install.sh
# for apt-get, fetch.sh for the rest: each attempt bounded, the failure named) into DIR, which the set's build.sh passes as the
# named build context `ci`. The Dockerfile mounts it for the RUN that fetches (RUN --mount=type=bind,from=ci,target=/ci), so the
# scripts are in no layer. Both files are inputs of the sets' cache key (.github/scripts/client-images.sh).
image_ci_context() {
  mkdir -p "$1"
  cp "$REPO_ROOT/.github/scripts/apt-install.sh" "$REPO_ROOT/.github/scripts/fetch.sh" "$1/"
}

# Every call names the context, so a kubeconfig that currently points at another cluster is
# never touched by accident.
k() { kubectl --context "$CTX" "$@"; }
kn() { kubectl --context "$CTX" -n "$NS" "$@"; }

# chart_tgz REPO_URL CHART VERSION prints the path of the chart's archive in $STATE_DIR/charts and fetches it once. Every
# later install of the same pin, such as the profile switch an e2e test makes with up.sh, reads the file and needs no
# network (an unreachable chart host failed `e2e on kind (access-long)` mid-run, Test and Release run 42150467806).
#
# Bounds of a pull that fails. The charts that helm pulls here are on GitHub Pages and on their own hosts; the two that are
# GitHub release assets go through chart_release_tgz instead. The release host failed for minutes on 2026-11-08 (run
# 42465102401), so a failed pull is retried, 20 s apart, up to
# CHART_PULL_ATTEMPTS attempts (default 7) and until CHART_PULL_SECONDS (default 600) have passed since the first one. The
# deadline is checked between attempts, so one attempt that is already running may end after it: a single pull was seen
# to take 4 min 55 s. A chart version that the repository does not list ("not found in") is not retried. A caller that
# retries itself sets CHART_PULL_ATTEMPTS=1.
chart_tgz() {
  local url="$1" chart="$2" version="$3" dir="$STATE_DIR/charts" tmp attempt=1 start=$SECONDS err
  local attempts="${CHART_PULL_ATTEMPTS:-7}" limit="${CHART_PULL_SECONDS:-600}"
  local file="$dir/$chart-$version.tgz"
  if [ ! -s "$file" ]; then
    mkdir -p "$dir"
    tmp="$(mktemp -d "$dir/.pull.XXXXXX")"
    err="$tmp/pull.err"
    # helm's stdout and stderr both go to the file: the function's stdout is the archive path that the callers capture.
    until helm pull "$chart" --repo "$url" --version "$version" --destination "$tmp" >"$err" 2>&1; do
      cat "$err" >&2
      # helm's messages for a version the repository does not list (the templates "%s not found in %s repository" and
      # "%s chart not found in repo %s" of the helm binary)
      if grep -qE 'version ".*" not found in |chart not found in repo ' "$err"; then rm -rf "$tmp"; return 1; fi
      if [ "$attempt" -ge "$attempts" ] || [ $(( SECONDS - start )) -ge "$limit" ]; then rm -rf "$tmp"; return 1; fi
      echo "helm pull of $chart $version failed (attempt $attempt of $attempts), retrying in 20 s" >&2
      sleep 20
      attempt=$((attempt + 1))
    done
    mv "$tmp/$chart-$version.tgz" "$file"
    rm -rf "$tmp"
  fi
  printf '%s\n' "$file"
}

# chart_release_tgz URL CHART VERSION SHA256 prints the path of a chart archive that is a GitHub release asset, fetched once into
# $STATE_DIR/charts with tools/github-download.sh (the job's token in CI, Q-ARCH-356) and checked against SHA256. helm pull is
# not used: it cannot send the token to github.com, and a digest from tools/versions.env is the trust anchor either way. A
# download that fails, or a file with another digest, fails the call; the file is not kept.
# sha256_file FILE prints the SHA-256 of FILE (sha256sum on Linux runners, shasum on macOS).
sha256_file() {
  if command -v sha256sum >/dev/null; then sha256sum "$1" | awk '{print $1}'
  else shasum -a 256 "$1" | awk '{print $1}'; fi
}

chart_release_tgz() {
  local url="$1" chart="$2" version="$3" want="$4" dir="$STATE_DIR/charts" tmp got
  local file="$dir/$chart-$version.tgz"
  # A file that is there is used only with the pinned digest: the digest is checked on every use, not only on the download.
  if [ -s "$file" ] && [ "$(sha256_file "$file")" = "$want" ]; then
    printf '%s\n' "$file"
    return 0
  fi
  rm -f "$file"
  mkdir -p "$dir"
  tmp="$(mktemp -d "$dir/.pull.XXXXXX")"
  if ! "$REPO_ROOT/tools/github-download.sh" "$url" "$tmp/$chart-$version.tgz" >&2; then
    echo "error: the chart archive $chart $version could not be downloaded from $url" >&2
    rm -rf "$tmp"; return 1
  fi
  got="$(sha256_file "$tmp/$chart-$version.tgz")"
  if [ "$got" != "$want" ]; then
    echo "error: the chart archive $chart $version has SHA-256 $got, tools/versions.env pins $want" >&2
    rm -rf "$tmp"; return 1
  fi
  mv "$tmp/$chart-$version.tgz" "$file"
  rm -rf "$tmp"
  printf '%s\n' "$file"
}

# The two dev charts whose archives are GitHub release assets: the URL of the pinned version and its digest (tools/versions.env).
haproxy_chart_tgz() {
  chart_release_tgz "https://github.com/n42-gateway/charts/releases/download/$DEV_HAPROXY_INGRESS_CHART_VERSION/haproxy-ingress-$DEV_HAPROXY_INGRESS_CHART_VERSION.tgz" \
    haproxy-ingress "$DEV_HAPROXY_INGRESS_CHART_VERSION" "$DEV_HAPROXY_INGRESS_CHART_SHA256"
}
# The cloudnative-pg archive is also checked against its helm provenance file, signed by the publisher's key that
# deploy/dev/keys/cloudnative-pg-charts.asc holds and CNPG_CHART_SIGNING_KEY pins (Q-ARCH-356); haproxy-ingress publishes none.
cnpg_chart_tgz() {
  local url="https://github.com/cloudnative-pg/charts/releases/download/cloudnative-pg-v$CNPG_CHART_VERSION/cloudnative-pg-$CNPG_CHART_VERSION.tgz" file
  file="$(chart_release_tgz "$url" cloudnative-pg "$CNPG_CHART_VERSION" "$CNPG_CHART_SHA256")" || return 1
  chart_verify "$file" "$url.prov" "$DEV_DIR/keys/cloudnative-pg-charts.asc" "$CNPG_CHART_SIGNING_KEY" || return 1
  printf '%s\n' "$file"
}

# chart_verify FILE PROV_URL KEYRING FINGERPRINT runs helm verify on the archive FILE with its provenance file FILE.prov (fetched
# once from PROV_URL with tools/github-download.sh) and the keys of KEYRING, and checks that helm names the key FINGERPRINT. helm
# verify checks the signature and that the provenance file names the archive's SHA-256. It runs on every use, as the digest check;
# a failure removes the archive and its provenance file.
chart_verify() {
  local file="$1" url="$2" keyring="$3" want="$4" out got
  if [ ! -s "$file.prov" ]; then
    if ! "$REPO_ROOT/tools/github-download.sh" "$url" "$file.prov.part" >&2; then
      echo "error: the provenance file $url could not be downloaded" >&2
      rm -f "$file.prov.part"; return 1
    fi
    mv "$file.prov.part" "$file.prov"
  fi
  if ! out="$(helm verify --keyring "$keyring" "$file" 2>&1)"; then
    echo "error: helm verify of $file failed: $out" >&2
    rm -f "$file" "$file.prov"; return 1
  fi
  got="$(awk -F': ' '/^Using Key With Fingerprint:/ { print $2 }' <<<"$out")"
  if [ "$got" != "$want" ]; then
    echo "error: $file is signed by the key ${got:-<none>}, tools/versions.env pins $want" >&2
    rm -f "$file" "$file.prov"; return 1
  fi
}

# barman_plugin_manifest prints the manifest of the Barman Cloud plugin of CloudNativePG (DEV_BARMAN_PLUGIN_VERSION) with both of its images
# replaced by the digests of tools/versions.env: the operator image of the Deployment and the sidecar image, which the manifest keeps in a
# Secret by tag. The manifest is a GitHub release asset, fetched once into $STATE_DIR/charts with tools/github-download.sh and checked
# against DEV_BARMAN_PLUGIN_MANIFEST_SHA256 on every use (as chart_release_tgz). The image pins must carry the tag of the version.
barman_plugin_manifest() {
  local v="$DEV_BARMAN_PLUGIN_VERSION" dir="$STATE_DIR/charts" file tmp got ref sidecar_b64
  for ref in "$DEV_BARMAN_PLUGIN_IMAGE" "$DEV_BARMAN_PLUGIN_SIDECAR_IMAGE"; do
    case "$ref" in
      *":$v@sha256:"*) ;;
      *) echo "error: $ref is pinned in tools/versions.env, but DEV_BARMAN_PLUGIN_VERSION is $v: the plugin pins move together" >&2; return 1 ;;
    esac
  done
  file="$dir/barman-cloud-plugin-$v.yaml"
  if ! { [ -s "$file" ] && [ "$(sha256_file "$file")" = "$DEV_BARMAN_PLUGIN_MANIFEST_SHA256" ]; }; then
    rm -f "$file"
    mkdir -p "$dir"
    tmp="$(mktemp -d "$dir/.pull.XXXXXX")"
    if ! "$REPO_ROOT/tools/github-download.sh" "https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/$v/manifest.yaml" "$tmp/manifest.yaml" >&2; then
      echo "error: the manifest of the Barman Cloud plugin $v could not be downloaded" >&2
      rm -rf "$tmp"; return 1
    fi
    got="$(sha256_file "$tmp/manifest.yaml")"
    if [ "$got" != "$DEV_BARMAN_PLUGIN_MANIFEST_SHA256" ]; then
      echo "error: the manifest of the Barman Cloud plugin $v has SHA-256 $got, tools/versions.env pins $DEV_BARMAN_PLUGIN_MANIFEST_SHA256" >&2
      rm -rf "$tmp"; return 1
    fi
    mv "$tmp/manifest.yaml" "$file"
    rm -rf "$tmp"
  fi
  sidecar_b64="$(printf '%s' "$DEV_BARMAN_PLUGIN_SIDECAR_IMAGE" | base64 | tr -d '\n')"
  awk -v op="$DEV_BARMAN_PLUGIN_IMAGE" -v sc="$sidecar_b64" '
    skip > 0 { skip--; next }
    /^ *SIDECAR_IMAGE: \|$/ { match($0, /^ */); printf "%sSIDECAR_IMAGE: %s\n", substr($0, 1, RLENGTH), sc; skip = 2; next }
    /^ *image: ghcr.io\/cloudnative-pg\/plugin-barman-cloud:/ { match($0, /^ */); printf "%simage: %s\n", substr($0, 1, RLENGTH), op; next }
    { print }
  ' "$file"
}

# oci_chart_tgz REF CHART VERSION SHA256 prints the path of a chart archive that is an OCI artifact (REF, for example
# oci://docker.io/envoyproxy/gateway-helm), pulled once into $STATE_DIR/charts and checked against SHA256 on every use, as
# chart_release_tgz does for a release asset: the digest from tools/versions.env is the trust anchor. A pull that fails, or a file
# with another digest, fails the call; the file is not kept.
oci_chart_tgz() {
  local ref="$1" chart="$2" version="$3" want="$4" dir="$STATE_DIR/charts" tmp got attempt=1
  local file="$dir/$chart-$version.tgz"
  if [ -s "$file" ] && [ "$(sha256_file "$file")" = "$want" ]; then
    printf '%s\n' "$file"
    return 0
  fi
  rm -f "$file"
  mkdir -p "$dir"
  tmp="$(mktemp -d "$dir/.pull.XXXXXX")"
  until helm pull "$ref" --version "$version" --destination "$tmp" >&2; do
    if [ "$attempt" -ge 4 ]; then
      echo "error: the chart $ref $version could not be pulled" >&2
      rm -rf "$tmp"; return 1
    fi
    echo "helm pull of $ref $version failed (attempt $attempt of 4), retrying in 15 s" >&2
    sleep 15
    attempt=$((attempt + 1))
  done
  got="$(sha256_file "$tmp/$chart-$version.tgz")"
  if [ "$got" != "$want" ]; then
    echo "error: the chart archive $chart $version has SHA-256 $got, tools/versions.env pins $want" >&2
    rm -rf "$tmp"; return 1
  fi
  mv "$tmp/$chart-$version.tgz" "$file"
  rm -rf "$tmp"
  printf '%s\n' "$file"
}
envoy_gateway_chart_tgz() {
  oci_chart_tgz oci://docker.io/envoyproxy/gateway-helm gateway-helm "$DEV_ENVOY_GATEWAY_CHART_VERSION" "$DEV_ENVOY_GATEWAY_CHART_SHA256"
}

os() { uname -s | tr '[:upper:]' '[:lower:]'; }
arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo amd64 ;;
    arm64|aarch64) echo arm64 ;;
    *) uname -m ;;
  esac
}

# check_version <tool> <pinned> <running> <install command>
check_version() {
  local tool="$1" want="$2" got="$3" install="$4"
  if [ "$got" != "$want" ]; then
    printf 'error: %s %s is installed, tools/versions.env pins %s.\n  install it with:\n    %s\n' \
      "$tool" "${got:-<none>}" "$want" "$install" >&2
    return 1
  fi
}

# check_tools verifies kind, kubectl and helm against the pins and that Docker answers.
check_tools() {
  local failed=0 got

  command -v docker >/dev/null 2>&1 || { echo "error: docker is not installed (https://docs.docker.com/get-docker/)" >&2; failed=1; }
  if [ "$failed" = 0 ] && ! docker info >/dev/null 2>&1; then
    echo "error: the Docker daemon does not answer; start Docker and retry" >&2
    failed=1
  fi

  got="$(kind version 2>/dev/null | awk '{print $2}' || true)"
  check_version kind "$KIND_VERSION" "$got" \
    "go install sigs.k8s.io/kind@${KIND_VERSION}   # or: curl -Lo ./kind https://kind.sigs.k8s.io/dl/${KIND_VERSION}/kind-$(os)-$(arch) && chmod +x ./kind && sudo mv ./kind /usr/local/bin/kind" || failed=1

  got="$(kubectl version --client -o yaml 2>/dev/null | awk '/gitVersion:/{print $2}' || true)"
  check_version kubectl "$KUBECTL_VERSION" "$got" \
    "curl -fsSLo kubectl https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/$(os)/$(arch)/kubectl && chmod +x kubectl && sudo mv kubectl /usr/local/bin/kubectl" || failed=1

  got="$(helm version --template '{{.Version}}' 2>/dev/null || true)"
  check_version helm "$HELM_VERSION" "$got" \
    "curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-4 | DESIRED_VERSION=${HELM_VERSION} bash" || failed=1

  # The Valkey operator and the secret generator are published for linux/amd64 only (tools/versions.env).
  # On an arm64 host the Docker VM must be able to run amd64 binaries (qemu-user or Rosetta).
  if [ "$failed" = 0 ] && [ "$(arch)" = "arm64" ] \
     && ! docker run --rm -v /proc/sys/fs/binfmt_misc:/binfmt:ro "$INTEGRATION_TOOLS_IMAGE" sh -c 'ls /binfmt | grep -q -E "qemu-x86_64|rosetta"' >/dev/null 2>&1; then
    printf 'error: this host is arm64 and the Docker VM cannot run linux/amd64 binaries, which the Valkey operator and\n  the internal-secrets-operator images need (they are published for amd64 only). Register the emulator once:\n    docker run --privileged --rm %s --install amd64\n  (the registration lasts until the Docker VM restarts)\n' "$DEV_BINFMT_IMAGE" >&2
    failed=1
  fi

  [ "$failed" = 0 ] || exit 1
}

# backup_public_key <image> prints the public half of the key the dev installation signs its backups with (secrets.yaml), as the
# image's own quader backup keygen derives it. The key goes through the pipe alone.
backup_public_key() {
  kn get secret quader-backup-signing -o 'go-template={{index .data "signing.key" | base64decode}}' \
    | docker run --rm -i "$1" backup keygen --public - \
    || die "the Secret quader-backup-signing gives no public key: run deploy/dev/up.sh, which makes it"
}

# release_values <values dir> <profile> <annotate> fills the array RELEASE_VALUES with the helm arguments of the dev
# release: the values files of the directory (deploy/dev, or the copy of an older release's files that the upgrade tests
# install), the node ranges, the edge port and, with annotate=1, the image ID of $IMAGE. EDGE_PORT, POOLER and IMAGE come
# from the caller.
release_values() {
  local dir="$1" profile="$2" annotate="$3" cp_cidr node_cidrs probe_cidrs sep c image_id public_key
  # trusted_proxies of values-dev.yaml is the pod range of the control-plane node, where HAProxy Ingress runs.
  cp_cidr="$(k get node "${CLUSTER}-control-plane" -o jsonpath='{.spec.podCIDR}')"
  grep -q "\"$cp_cidr\"" "$dir/values-dev.yaml" \
    || die "the control-plane node's pod range is $cp_cidr; set config.server.trusted_proxies in $dir/values-dev.yaml to it"
  # Kubelet probes come from the node addresses, which are on the kind Docker network. A CNI that
  # enforces the chart's NetworkPolicy for them needs the range in networkPolicy.ingress.probeCIDRs.
  node_cidrs="$(docker network inspect kind -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' 2>/dev/null || true)"
  probe_cidrs="["; sep=""
  for c in $node_cidrs; do probe_cidrs="$probe_cidrs$sep\"$c\""; sep=","; done
  probe_cidrs="$probe_cidrs]"
  RELEASE_VALUES=(-f "$dir/values-dev.yaml" --set-json "networkPolicy.ingress.probeCIDRs=$probe_cidrs")
  [ "$EDGE_PORT" = "8080" ] || RELEASE_VALUES+=(--set "config.server.base_url=https://localhost:$EDGE_PORT" \
    --set "endpoints.customers.baseUrl=https://packages.quader.localhost:$EDGE_PORT")
  # The endpoint of the Docker Engine mirror (R-OCI-029) is in the values of the working tree only: the copies of older releases that the
  # upgrade tests install do not have it, and a baseUrl alone would make an endpoint without a port.
  if [ "$EDGE_PORT" != "8080" ] && grep -q '^  ocimirror:' "$dir/values-dev.yaml"; then
    RELEASE_VALUES+=(--set "endpoints.ocimirror.baseUrl=https://oci-mirror.quader.localhost:$EDGE_PORT")
  fi
  if [ "$annotate" = 1 ]; then
    # The tag stays the checkout's (guidedtraffic/quader:dev in the main checkout) while the image behind it changes, and kind load replaces the image on the nodes
    # without touching the pod spec, so helm would find nothing to roll. The image ID in a pod annotation of every role
    # changes the spec exactly when the loaded image changed; a second run with the same image changes nothing (the profile
    # switches of the e2e suite run this script again and must not roll the pods).
    : "${IMAGE:?release_values with annotate=1 needs IMAGE from its caller}"
    image_id="$(docker image inspect -f '{{.Id}}' "$IMAGE")"
    # The chart runs $IMAGE itself, not the tag of values-dev.yaml.
    image_values image "$IMAGE"
    RELEASE_VALUES+=(--set-string "api.podAnnotations.quader-dev/image-id=$image_id" --set-string "packages.podAnnotations.quader-dev/image-id=$image_id" --set-string "worker.podAnnotations.quader-dev/image-id=$image_id")
    # The image scanning's scanner runs the same image (R-HA-065); annotate is set only for the working tree's own chart, which has the
    # key (Q-HA-372).
    RELEASE_VALUES+=(--set-string "vulnScannerGrype.podAnnotations.quader-dev/image-id=$image_id")
    # So does the malware scanner (R-HA-068), rendered in the `vuln` profile; the key is ignored where it is not.
    RELEASE_VALUES+=(--set-string "malwareScannerClamav.podAnnotations.quader-dev/image-id=$image_id")
  fi
  if [ "$annotate" = 1 ]; then
    # The backups are signed (R-BAK-033); older charts know neither value.
    public_key="$(backup_public_key "$IMAGE")"
    RELEASE_VALUES+=(--set "backup.signing.existingSecret=quader-backup-signing" --set-string "config.backup.signing.trusted_keys[0]=$public_key")
  fi
  [ "$POOLER" = "1" ] && RELEASE_VALUES+=(-f "$dir/values-pooler.yaml")
  [ "$profile" = "scatter" ] && RELEASE_VALUES+=(-f "$dir/values-scatter.yaml")
  # values-vuln.yaml names ClamAV's image as up.sh loads it, under the checkout's tag; Grype's program is part of quader's image.
  [ "$profile" = "vuln" ] && RELEASE_VALUES+=(-f "$dir/values-scatter.yaml" -f "$dir/values-vuln.yaml" \
    --set "clamav.image=quader-e2e-clamav:$DEV_TAG")
  [ "$profile" = "backup" ] && RELEASE_VALUES+=(-f "$dir/values-backup.yaml")
  # The profiles edge (Envoy Gateway beside the Ingress, the transfers of R-HA-039) and alerts (ServiceMonitor and PrometheusRule): older release
  # copies have neither file, and the upgrade tests never ask for these profiles.
  [ "$profile" = "edge" ] && RELEASE_VALUES+=(-f "$dir/values-edge.yaml")
  [ "$profile" = "alerts" ] && RELEASE_VALUES+=(-f "$dir/values-alerts.yaml")
  [ "$profile" = "drain" ] && RELEASE_VALUES+=(-f "$dir/values-scatter.yaml" -f "$dir/values-drain.yaml")
  # The Bastions' base URLs (deploy/dev/bastion.sh) carry the edge port the cluster was created with; the list ends with the bound hosts of the
  # Terraform and Ollama e2e sets, which values-dev.yaml names there and these lists replace.
  [ "$profile" = "bastion" ] && RELEASE_VALUES+=(-f "$dir/values-bastion.yaml" \
    --set-json "config.server.additional_base_urls=[\"https://quader-api.quader.svc:8080\",\"https://quader-packages.quader.svc:8080\",\"https://bastion-volume.quader.localhost:$EDGE_PORT\",\"https://bastion-bucket.quader.localhost:$EDGE_PORT\",\"https://tf-registry.quader.localhost\",\"https://tf-limits.quader.localhost\",\"https://tf-remote.quader.localhost\",\"https://ollama-remote.quader.localhost\",\"https://ollama-local.quader.localhost\",\"https://ollama-virtual.quader.localhost\"]")
  # The profile oci of the set oci (R-BAS-060): the scatter profile with the main installation's side of the one Bastion of that set
  # (bastion.sh install oci), so the set needs no second switch for its Bastion case. oci-models.quader.localhost is a second name of the
  # installation for Model Runner's case (formats/oci.md R-OCI-052): Model Runner speaks plain HTTP to a registry named localhost, and
  # its realm guard admits a token realm on a loopback address only on the registry's own authority, which a second name gives.
  [ "$profile" = "oci" ] && RELEASE_VALUES+=(-f "$dir/values-scatter.yaml" -f "$dir/values-bastion.yaml" \
    --set-json "config.server.additional_base_urls=[\"https://quader-api.quader.svc:8080\",\"https://quader-packages.quader.svc:8080\",\"https://bastion-oci.quader.localhost:$EDGE_PORT\",\"https://oci-models.quader.localhost:$EDGE_PORT\",\"https://tf-registry.quader.localhost\",\"https://tf-limits.quader.localhost\",\"https://tf-remote.quader.localhost\",\"https://ollama-remote.quader.localhost\",\"https://ollama-local.quader.localhost\",\"https://ollama-virtual.quader.localhost\"]")
  # The Docker Hub account of the profile's file (Q-ARCH-1066): declared only while the Secret up.sh applies from it exists, so a cluster
  # without the file, every CI leg among them, declares none. The copies of older releases have no values-upstream-accounts.yaml.
  if [ -f "$dir/values-upstream-accounts.yaml" ] && kn get secret quader-upstream-docker-hub -o name >/dev/null 2>&1; then
    RELEASE_VALUES+=(-f "$dir/values-upstream-accounts.yaml")
  fi
  return 0
}

# create_dev_cluster <node image> <log file> creates the kind cluster $CLUSTER in the profile's shape (kind.yaml: one control-plane and
# three workers in three zones, the edge on DEV_HTTP_PORT, 0 for a free port kind picks) from the node image, its output in the log file.
# up.sh creates it from DEV_KIND_NODE_IMAGE, k8s-matrix.sh from the node image of its leg (R-HA-049).
create_dev_cluster() {
  local image="$1" logfile="$2"
  if [ "$DEV_HTTP_PORT" != 0 ] && (exec 3<>"/dev/tcp/127.0.0.1/$DEV_HTTP_PORT") 2>/dev/null; then
    die "port $DEV_HTTP_PORT on localhost is in use; free it or set QUADER_DEV_HTTP_PORT=<other port> (base_url follows)"
  fi
  log "creating the kind cluster '$CLUSTER' from ${image%@*} (1 control-plane, 3 workers in 3 zones, edge on localhost:$([ "$DEV_HTTP_PORT" = 0 ] && echo "a free port" || echo "$DEV_HTTP_PORT"), kubeconfig ${KUBECONFIG:-the default})"
  sed "s|\${DEV_HTTP_PORT}|$DEV_HTTP_PORT|g" "$DEV_DIR/kind.yaml" \
    | kind create cluster --name "$CLUSTER" --config - --image "$image" --wait 180s > "$logfile" 2>&1 \
    || { tail -30 "$logfile" >&2; die "kind create cluster failed (log: $logfile)"; }
}

# require_cluster fails with a hint when the kind cluster is not there.
require_cluster() {
  grep -qx "$CLUSTER" < <(kind get clusters 2>/dev/null) \
    || die "the kind cluster '$CLUSTER' does not exist; run deploy/dev/up.sh (make dev-up)"
}

# render <manifest> substitutes the pinned images, ${NS} and ${EDGE_PORT} (the only variables the
# manifests use) and prints the result.
render() {
  sed \
    -e "s|\${VALKEY_IMAGE}|${VALKEY_IMAGE}|g" \
    -e "s|\${SEAWEEDFS_IMAGE}|${SEAWEEDFS_IMAGE}|g" \
    -e "s|\${DEV_AWSCLI_IMAGE}|${DEV_AWSCLI_IMAGE}|g" \
    -e "s|\${DEV_CNPG_POSTGRES_IMAGE}|${DEV_CNPG_POSTGRES_IMAGE}|g" \
    -e "s|\${DEV_KEYCLOAK_IMAGE}|${DEV_KEYCLOAK_IMAGE}|g" \
    -e "s|\${DEV_ENVOY_PROXY_IMAGE}|${DEV_ENVOY_PROXY_IMAGE}|g" \
    -e "s|\${NS}|${NS}|g" \
    -e "s|\${DEV_TAG}|${DEV_TAG}|g" \
    -e "s|\${EDGE_PORT}|${EDGE_PORT:-$DEV_HTTP_PORT}|g" \
    "$1"
}

# sentinel_cli <pod> <command...> runs valkey-cli against the Sentinel in <pod> over TLS (port 36379, the
# Valkey operator's). The password is read inside the pod from the environment the operator sets from
# the Secret, never put on a command line of this machine.
sentinel_cli() {
  local pod="$1"; shift
  # shellcheck disable=SC2016 # the variable is the pod's, expanded by its shell
  kn exec "$pod" -c sentinel -- sh -c \
    'exec valkey-cli --tls --cacert /tls/ca.crt -h 127.0.0.1 -p 36379 --no-auth-warning -a "$VALKEY_PASSWORD" "$@"' sh "$@"
}

# valkey_cli <pod> <command...> runs valkey-cli as the default user against the Valkey in <pod> (port 16379).
valkey_cli() {
  local pod="$1"; shift
  # shellcheck disable=SC2016 # the variable is the pod's, expanded by its shell
  kn exec "$pod" -c valkey -- sh -c \
    'exec valkey-cli --tls --cacert /tls/ca.crt -h 127.0.0.1 -p 16379 --no-auth-warning -a "$VALKEY_PASSWORD" "$@"' sh "$@"
}

# valkey_primary prints the host name of the current primary as the first Sentinel that
# answers reports it (the FQDN the Valkey operator announces).
valkey_primary() {
  local i out
  for i in 0 1 2; do
    out="$(sentinel_cli "quader-valkey-sentinel-$i" sentinel get-master-addr-by-name quader-valkey 2>/dev/null | head -1 || true)"
    if [ -n "$out" ] && [ "$out" != "(nil)" ]; then
      printf '%s\n' "$out"
      return 0
    fi
  done
  return 1
}

# secret_field <secret> <key> prints the base64 value of a field, empty when the Secret or the field is missing.
secret_field() {
  kn get secret "$1" -o "go-template={{with index .data \"$2\"}}{{.}}{{end}}" 2>/dev/null || true
}

# The generated field of every login at the dev SeaweedFS (secrets.yaml): its pod starts once all of them are filled (s3.yaml).
# shellcheck disable=SC2034 # read by up.sh and hack/dr-drill/site-up.sh
S3_LOGIN_FIELDS=(quader-s3{,-admin,-backup-source,-backup-target,-backup-reader,-journal-reader,-pg-archive,-restore,-bastion}:secret-access-key)

# wait_secret_fields <timeout-seconds> <secret:key>... waits until the internal-secrets-operator has filled
# every field.
wait_secret_fields() {
  local timeout="$1" start spec; shift
  start="$(date +%s)"
  for spec in "$@"; do
    until [ -n "$(secret_field "${spec%%:*}" "${spec#*:}")" ]; do
      [ $(( $(date +%s) - start )) -lt "$timeout" ] || { echo "Secret ${spec%%:*} has no field ${spec#*:} after ${timeout}s: is the internal-secrets-operator running?" >&2; return 1; }
      sleep 1
    done
  done
}

# sts_wait_ready <statefulset> <replicas> <timeout-seconds> waits until that many pods of the StatefulSet are
# Ready. `kubectl rollout status` does not work for the Valkey operator's StatefulSets (update strategy OnDelete).
sts_wait_ready() {
  local sts="$1" want="$2" timeout="$3" start got
  start="$(date +%s)"
  while :; do
    got="$(kn get statefulset "$sts" -o jsonpath='{.status.readyReplicas}' 2>/dev/null || true)"
    [ "${got:-0}" = "$want" ] && return 0
    [ $(( $(date +%s) - start )) -lt "$timeout" ] || { echo "statefulset $sts has ${got:-0} of $want pods ready after ${timeout}s" >&2; return 1; }
    sleep 1
  done
}

# explain_setup_failure prints what the cluster says about dependencies that did not come up, so that a failed setup names its
# cause (Q-HA-304). An image the kubelet could not pull is a cause outside the repository (the registry or the network) and is
# said so. Otherwise the pulls with their durations, the containers a probe restarted, the pods that are not ready and the
# pressure of the machine the kind nodes share show whether the machine was too slow: /proc/pressure is not namespaced, so
# the control-plane node's file is the host's (on Docker Desktop the VM's).
explain_setup_failure() {
  local events refused
  events="$(k get events -A -o jsonpath='{range .items[*]}{.involvedObject.namespace}/{.involvedObject.name}{"\t"}{.reason}{"\t"}{.message}{"\n"}{end}' 2>/dev/null || true)"
  echo "── what the cluster says about it ──" >&2
  refused="$(printf '%s\n' "$events" | awk -F'\t' '($2 == "Failed" || $2 == "BackOff") && $3 ~ /[Pp]ull|ErrImage/ { print "  " $1 ": " substr($3, 1, 300) }' | sort -u)"
  if [ -n "$refused" ]; then
    echo "an image could not be pulled, a cause outside the repository (the registry or the network):" >&2
    printf '%s\n' "$refused" >&2
  else
    echo "no image pull failed" >&2
  fi
  echo "the slowest image pulls (seconds, pod, image):" >&2
  printf '%s\n' "$events" | awk -F'\t' '
    function secs(d, t) {
      if (d ~ /ms$/) return (d + 0) / 1000
      t = 0
      if (match(d, /^[0-9]+h/)) { t += substr(d, 1, RLENGTH - 1) * 3600; d = substr(d, RLENGTH + 1) }
      if (match(d, /^[0-9]+m/)) { t += substr(d, 1, RLENGTH - 1) * 60; d = substr(d, RLENGTH + 1) }
      if (match(d, /^[0-9.]+s/)) t += substr(d, 1, RLENGTH - 1)
      return t
    }
    $2 == "Pulled" && $3 ~ /^Successfully pulled image/ {
      split($3, q, "\"")
      if (match(q[3], / in [0-9.hms]+/)) printf "  %7.1f  %s  %s\n", secs(substr(q[3], RSTART + 4, RLENGTH - 4)), $1, q[2]
    }' | sort -rn | head -8 >&2
  echo "containers a probe restarted:" >&2
  printf '%s\n' "$events" | awk -F'\t' '$2 == "Killing" && $3 ~ /probe/ { print "  " $1 ": " $3 }' | sort -u >&2
  echo "pods that are not ready:" >&2
  k get pods -A -o wide --no-headers 2>/dev/null | awk '{ split($3, r, "/"); if ($4 != "Completed" && r[1] != r[2]) print "  " $0 }' >&2 || true
  echo "pressure of the machine the nodes share (some: share of time a task waited; avg10, avg60, avg300 in percent):" >&2
  docker exec "${CLUSTER}-control-plane" sh -c 'for f in cpu io memory; do printf "  %-6s " "$f"; head -1 "/proc/pressure/$f" 2>/dev/null || echo "not readable"; done' >&2 2>/dev/null \
    || echo "  not readable" >&2
}

# elapsed <start-epoch> prints "Xm Ys".
elapsed() {
  local s=$(( $(date +%s) - $1 ))
  printf '%dm %ds' $((s / 60)) $((s % 60))
}

# pg_wait_healthy <timeout-seconds> waits until the CloudNativePG cluster quader-db has two ready
# instances and reports a healthy state, and prints the seconds it took.
pg_wait_healthy() {
  local timeout="$1" start ready phase
  start="$(date +%s)"
  while :; do
    ready="$(kn get cluster quader-db -o jsonpath='{.status.readyInstances}' 2>/dev/null || true)"
    phase="$(kn get cluster quader-db -o jsonpath='{.status.phase}' 2>/dev/null || true)"
    if [ "$ready" = "2" ] && [ "$phase" = "Cluster in healthy state" ]; then
      echo $(( $(date +%s) - start ))
      return 0
    fi
    [ $(( $(date +%s) - start )) -lt "$timeout" ] || { echo "quader-db is not healthy after ${timeout}s (ready '$ready', phase '$phase')" >&2; return 1; }
    sleep 1
  done
}
