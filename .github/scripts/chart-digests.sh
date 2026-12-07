#!/usr/bin/env bash
# Asserts that the charts a release packaged pull their images by the digests the same release pushed (R-HA-047): each
# package's values carry image.digest, and helm template of each package with its chart's required-only values names the
# chart's image as <registry>/<repository>@<digest> and never by a tag. build.yml runs it in the job release-helm-gh before
# anything is published; it runs locally against packages made with `helm package`.
#
# Usage: chart-digests.sh <directory of the packages> <version> <digest of guidedtraffic/quader> <digest of guidedtraffic/quader-docs>
#        <digest of guidedtraffic/quader-bastion>
set -euo pipefail

[ "$#" -eq 5 ] || { echo "usage: $0 <packages> <version> <quader digest> <quader-docs digest> <quader-bastion digest>" >&2; exit 2; }
dir="$1" version="$2" image="$3" docs="$4" bastion="$5"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

for d in "$image" "$docs" "$bastion"; do
  [[ "$d" =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "::error::not an image digest: ${d:-<empty>}"; exit 1; }
done

failed=0
check() {
  local chart="$1" repo="$2" digest="$3" pkg out bad=0
  pkg="${dir}/${chart}-${version}.tgz"
  [ -f "$pkg" ] || { echo "::error::no package ${pkg}"; failed=1; return; }
  out="$(helm show values "$pkg")"
  if ! grep -qx "  digest: \"${digest}\".*" <<<"$out"; then
    echo "::error::${chart}-${version}.tgz: values.yaml does not carry image.digest ${digest}"
    bad=1
  fi
  out="$(helm template "$chart" "$pkg" --namespace default -f "${root}/deploy/helm/${chart}/ci/required-only.yaml")"
  if ! grep -q "image: \"docker.io/${repo}@${digest}\"" <<<"$out"; then
    echo "::error::${chart}-${version}.tgz renders no pod with docker.io/${repo}@${digest}"
    bad=1
  fi
  if grep -q "image: \"docker.io/${repo}:" <<<"$out"; then
    echo "::error::${chart}-${version}.tgz renders docker.io/${repo} by tag"
    bad=1
  fi
  if [ "$bad" -ne 0 ]; then failed=1; return; fi
  echo "ok    ${chart}-${version}.tgz pulls docker.io/${repo}@${digest}"
}

check quader guidedtraffic/quader "$image"
check quader-bastion guidedtraffic/quader-bastion "$bastion"
check quader-docs guidedtraffic/quader-docs "$docs"
exit "$failed"
