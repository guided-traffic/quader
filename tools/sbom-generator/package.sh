#!/usr/bin/env bash
# Asserts that an image's SBOM names a package by its package URL (R-AGENT-017: the docs search's image names its embedding model):
#
#   package.sh image <ref> <purl>      the SBOM attestations of an image in a registry: linux/amd64 and linux/arm64
#   package.sh oci <file.tar> <purl>   the SBOM attestations of an image written with --output type=oci: both SPDX statements
#   package.sh spdx <file> <purl>      an SPDX JSON document, the release's SPDX file
#
# A package counts when one of its externalRefs is the purl. Exit 1 names the SBOM that lacks it.
set -euo pipefail

command -v jq >/dev/null || { echo "error: jq is required" >&2; exit 1; }
has='[(.packages // [])[] | (.externalRefs // [])[] | select(.referenceType == "purl") | .referenceLocator] | index($u) != null'

case "${1:-}" in
  image)
    ref="${2:?usage: $0 image <ref> <purl>}"
    purl="${3:?usage: $0 image <ref> <purl>}"
    sbom="$(docker buildx imagetools inspect "$ref" --format '{{json .SBOM}}')"
    for p in linux/amd64 linux/arm64; do
      echo "$sbom" | jq -e --arg p "$p" --arg u "$purl" ".[\$p].SPDX | $has" >/dev/null \
        || { echo "error: the SBOM attestation of $ref for $p does not name $purl" >&2; exit 1; }
    done
    echo "the SBOM attestations of $ref name $purl for linux/amd64 and linux/arm64"
    ;;
  oci)
    tar_file="${2:?usage: $0 oci <file.tar> <purl>}"
    purl="${3:?usage: $0 oci <file.tar> <purl>}"
    dir="$(mktemp -d)"
    trap 'rm -rf "$dir"' EXIT
    tar -xf "$tar_file" -C "$dir"
    n=0
    for blob in "$dir"/blobs/sha256/*; do
      [ "$(wc -c < "$blob")" -lt 20000000 ] || continue
      jq -e '.predicateType == "https://spdx.dev/Document"' "$blob" >/dev/null 2>&1 || continue
      jq -e --arg u "$purl" ".predicate | $has" "$blob" >/dev/null \
        || { echo "error: an SBOM attestation in $tar_file does not name $purl" >&2; exit 1; }
      n=$((n + 1))
    done
    [ "$n" = 2 ] || { echo "error: found $n SPDX attestations in $tar_file, want 2 (one per platform)" >&2; exit 1; }
    echo "both SBOM attestations in $tar_file name $purl"
    ;;
  spdx)
    file="${2:?usage: $0 spdx <file> <purl>}"
    purl="${3:?usage: $0 spdx <file> <purl>}"
    jq -e --arg u "$purl" "$has" "$file" >/dev/null || { echo "error: $file does not name $purl" >&2; exit 1; }
    echo "$file names $purl"
    ;;
  *)
    echo "usage: $0 image <ref> <purl> | oci <file.tar> <purl> | spdx <file> <purl>" >&2
    exit 2
    ;;
esac
