#!/usr/bin/env bash
# Asserts that the charts a release packaged name their images by the release's tag and by the digests the same release pushed
# (R-HA-047, R-AGENT-019): each package's values carry the digest of each of its images, and helm template of each package with its
# chart's required-only values names each image as <registry>/<repository>:v<version>@<digest> and in no other way. The chart quader
# carries quader-docs-search as its subchart docsSearch, so its package is also rendered with the docs search started and must name the
# docs search's two images the same way. That the tag resolves to the digest is image-tags.sh's to assert: this script reads no registry.
# build.yml runs it in the job release-helm-gh before anything is published; it runs locally against packages made with
# `helm package`.
#
# Usage: chart-digests.sh <directory of the packages> <version of the charts, without v> <digest of guidedtraffic/quader> <digest of guidedtraffic/quader-docs>
#        <digest of guidedtraffic/quader-bastion> <digest of guidedtraffic/quader-docs-search>
#        <digest of guidedtraffic/quader-docs-search-postgres>
set -euo pipefail

[ "$#" -eq 7 ] || {
  echo "usage: $0 <packages> <version> <quader digest> <quader-docs digest> <quader-bastion digest> <quader-docs-search digest> <quader-docs-search-postgres digest>" >&2
  exit 2
}
dir="$1" version="$2" image="$3" docs="$4" bastion="$5" search="$6" postgres="$7"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

for d in "$image" "$docs" "$bastion" "$search" "$postgres"; do
  [[ "$d" =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "::error::not an image digest: ${d:-<empty>}"; exit 1; }
done

failed=0
# pulls <name> <rendered> <repo> <digest>: the render names the image by the release's tag and that digest, and never otherwise.
pulls() {
  local name="$1" out="$2" repo="$3" digest="$4" bad=0 ref other
  ref="docker.io/${repo}:v${version}@${digest}"
  if ! grep -qF "image: \"${ref}\"" <<<"$out"; then
    echo "::error::${name} renders no pod with ${ref}"
    bad=1
  fi
  other="$(grep -E "image: \"docker.io/${repo}[:@\"]" <<<"$out" | grep -vF "\"${ref}\"" | sort -u || true)"
  if [ -n "$other" ]; then
    echo "::error::${name} renders docker.io/${repo} in another way: ${other}"
    bad=1
  fi
  return "$bad"
}
# check <chart> <source> <repo> <digest> <indent>: the package's values carry the digest on the line <indent>digest:, and its render with
# the required-only values of the chart's source directory (under deploy/helm) pulls by it.
check() {
  local chart="$1" src="$2" repo="$3" digest="$4" indent="$5" pkg out bad=0
  pkg="${dir}/${chart}-${version}.tgz"
  [ -f "$pkg" ] || { echo "::error::no package ${pkg}"; failed=1; return; }
  out="$(helm show values "$pkg")"
  if ! grep -qx "${indent}digest: \"${digest}\".*" <<<"$out"; then
    echo "::error::${chart}-${version}.tgz: values.yaml does not carry the digest ${digest} of ${repo}"
    bad=1
  fi
  out="$(helm template "$chart" "$pkg" --namespace default -f "${root}/deploy/helm/${src}/ci/required-only.yaml")"
  pulls "${chart}-${version}.tgz" "$out" "$repo" "$digest" || bad=1
  if [ "$bad" -ne 0 ]; then failed=1; return; fi
  echo "ok    ${chart}-${version}.tgz pulls docker.io/${repo}:v${version}@${digest}"
}

check quader quader guidedtraffic/quader "$image" "  "
check quader-bastion quader-bastion guidedtraffic/quader-bastion "$bastion" "  "
check quader-docs quader-docs guidedtraffic/quader-docs "$docs" "  "
check quader-docs-search quader/charts/quader-docs-search guidedtraffic/quader-docs-search "$search" "  "
check quader-docs-search quader/charts/quader-docs-search guidedtraffic/quader-docs-search-postgres "$postgres" "    "

# The subchart inside the package quader: the docs search started, both its images by this release's digests.
pkg="${dir}/quader-${version}.tgz"
if [ -f "$pkg" ]; then
  out="$(helm template quader "$pkg" --namespace default -f "${root}/deploy/helm/quader/ci/required-only.yaml" \
    --set docsSearch.enabled=true --set docsSearch.tls.certManager.issuerRef.name=cluster-ca)"
  sub=0
  pulls "quader-${version}.tgz with docsSearch.enabled" "$out" guidedtraffic/quader-docs-search "$search" || sub=1
  pulls "quader-${version}.tgz with docsSearch.enabled" "$out" guidedtraffic/quader-docs-search-postgres "$postgres" || sub=1
  if [ "$sub" -ne 0 ]; then failed=1; else echo "ok    quader-${version}.tgz with docsSearch.enabled pulls the docs search by tag and digest"; fi
fi
exit "$failed"
