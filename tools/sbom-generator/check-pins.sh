#!/usr/bin/env bash
# One syft for the release images (Q-HA-166; every image build.yml builds: quader, quader-docs of R-ARCH-039, quader-bastion of
# R-BAS-001): the SPDX files of the release and the SBOM
# attestations in the image indexes both come from SYFT_VERSION of tools/versions.env. `make versions-check` runs this; it exits 1 and names each place that
# could bring a second version in.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cf="$root/tools/sbom-generator/Containerfile"
wf="$root/.github/workflows/build.yml"
fail=0
bad() { printf 'syft: %s\n' "$*"; fail=1; }

# SYFT_IMAGE is SYFT_VERSION by digest.
pins="$root/tools/versions.env"
version="$(sed -n 's/^SYFT_VERSION=//p' "$pins")"
image="$(sed -n 's/^SYFT_IMAGE=//p' "$pins")"
if [[ "$image" =~ ^docker\.io/anchore/syft:([^@]+)@sha256:[0-9a-f]{64}$ ]]; then
  [ "${BASH_REMATCH[1]}" = "$version" ] || bad "SYFT_IMAGE has the tag ${BASH_REMATCH[1]}, SYFT_VERSION is $version"
else
  bad "SYFT_IMAGE must be docker.io/anchore/syft:<SYFT_VERSION>@sha256:<digest>, not '$image'"
fi

# The generator takes the image as a build argument without a default; no other file names a syft image.
grep -qE '^ARG SYFT_IMAGE$' "$cf" || bad "$cf must declare 'ARG SYFT_IMAGE' without a default"
grep -qE '^FROM \$\{SYFT_IMAGE\} AS syft$' "$cf" || bad "$cf must take syft from 'FROM \${SYFT_IMAGE}'"
# The quoted path of the Go module is no image: a test reads its version from cmd/quader-grype/go.mod.
if grep -rnE '^[^#]*anchore/syft' "$root/Containerfile" "$root/Makefile" "$root/.github" "$root/deploy" "$root/test" "$root/tools" \
    --include='*' --exclude=versions.env --exclude=check-pins.sh --exclude-dir=node_modules | grep -vF '"github.com/anchore/syft"'; then
  bad "the files above name a syft image of their own: take SYFT_IMAGE from tools/versions.env"
fi

# Every image build step of build.yml (a step that uses docker/build-push-action) attests its image with the generator, not with
# BuildKit's own scanner. The images are the ones those steps push, so a new build step needs no change here.
gen_re='^[[:space:]]+sbom: generator=\$\{\{ steps\.[a-z_]+\.outputs\.[a-z_]+ \}\}$'
steps="$(grep -cE '^[[:space:]]+uses: docker/build-push-action@' "$wf" || true)"
[ "$steps" -gt 0 ] || bad "$wf: no build step uses docker/build-push-action"
# The pattern reaches awk through the environment: -v would process its backslashes.
missing="$(GEN_RE="$gen_re" awk '
  function flush() { if (build && !sbom) print name; build = 0; sbom = 0; name = "" }
  /^[[:space:]]+- name:/ { flush(); name = $0; sub(/^[[:space:]]+- name:[[:space:]]*/, "", name) }
  /^[[:space:]]+uses: docker\/build-push-action@/ { build = 1 }
  $0 ~ ENVIRON["GEN_RE"] { sbom = 1 }
  END { flush() }
' "$wf")"
[ -z "$missing" ] || bad "$wf: every build step must set sbom to the generator of tools/sbom-generator; these do not: $(printf '%s' "$missing" | paste -sd ',' -)"
images="$(sed -nE 's/^[[:space:]]+outputs: type=image,name=guidedtraffic\/([a-z0-9-]+),.*/\1/p' "$wf")"
[ "$(printf '%s\n' "$images" | grep -c .)" -eq "$steps" ] \
  || bad "$wf: each of the $steps build steps must push one image named guidedtraffic/<name> by its outputs"

# The SPDX file of each of those images runs the syft image of the pin (SYFT_IMAGE, Q-HA-204) on the registry tag of the release,
# with the cataloger set of the attestation (scan.sh: the defaults and the sbom-cataloger, which reads an SBOM the image carries).
# No step downloads syft from GitHub (F-120).
for image in $images; do
  grep -qE '^\s+docker run --rm( -e SYFT_REGISTRY_AUTH_[A-Z]+)* "\$\{SYFT_IMAGE\}" "registry:guidedtraffic/'"$image"':\$\{VERSION\}" --select-catalogers \+sbom-cataloger -o spdx-json > ' "$wf" \
    || bad "$wf: the SPDX step must run the image SYFT_IMAGE with --select-catalogers +sbom-cataloger on the release tag of guidedtraffic/$image"
done
# shellcheck disable=SC2016 # the pattern matches scan.sh's literal "$1" and "$name"
grep -qE '/syft scan "dir:\$1" --source-name "\$name" --select-catalogers \+sbom-cataloger -o ' "$root/tools/sbom-generator/scan.sh" \
  || bad "tools/sbom-generator/scan.sh must scan with --select-catalogers +sbom-cataloger, as the SPDX steps do"
if grep -nE '^\s+sbom:' "$wf" | grep -vE 'sbom: generator=\$\{\{ steps\.[a-z_]+\.outputs\.[a-z_]+ \}\}$'; then
  bad "$wf: a build step sets sbom to something other than the generator"
fi
if grep -nE 'buildkit-syft-scanner|syft-version:|anchore/sbom-action|anchore/syft/releases|^\s+sbom: (true|false)$' "$wf"; then
  bad "$wf: BuildKit's bundled scanner, a syft download or a literal syft version is in use"
fi

# A syft on PATH must be the pinned one.
if command -v syft >/dev/null 2>&1; then
  want="${SYFT_VERSION:-$(sed -n 's/^SYFT_VERSION=//p' "$root/tools/versions.env")}"
  have="v$(syft version | awk '$1=="Version:"{print $2}')"
  [ "$have" = "$want" ] || bad "installed $have, pin is $want"
fi

exit "$fail"
