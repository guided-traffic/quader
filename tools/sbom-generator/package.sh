#!/usr/bin/env bash
# Asserts that an image's SBOM names a package by its package URL (R-AGENT-017: the docs search's image names its embedding model):
#
#   package.sh image <ref> <purl> [<cpe>]      the SBOM attestations of an image in a registry: linux/amd64 and linux/arm64
#   package.sh oci <file.tar> <purl> [<cpe>]   the SBOM attestations of an image written with --output type=oci: both SPDX statements
#   package.sh spdx <file> <purl> [<cpe>]      an SPDX JSON document, the release's SPDX file
#
# A package counts when one of its externalRefs is the purl. With <cpe>, every package of that purl must carry that CPE and no other:
# a CPE syft guessed beside it (syft makes up CPEs from the name of a package that names none) fails, as a scanner could match
# another product's advisories on it. Exit 1 names the SBOM that lacks the package or carries another CPE.
set -euo pipefail

command -v jq >/dev/null || { echo "error: jq is required" >&2; exit 1; }
# The packages of the purl; each must exist, and with a CPE given, carry exactly that one. $u and $c are jq's variables, not the shell's.
# shellcheck disable=SC2016
named='[(.packages // [])[] | select([(.externalRefs // [])[] | select(.referenceType == "purl") | .referenceLocator] | index($u) != null)]'
# shellcheck disable=SC2016
check="$named"' | length > 0 and ($c == "" or all(.[]; [(.externalRefs // [])[] | select(.referenceType == "cpe23Type" or .referenceType == "cpe22Type") | .referenceLocator] == [$c]))'

usage() { echo "usage: $0 image <ref> <purl> [<cpe>] | oci <file.tar> <purl> [<cpe>] | spdx <file> <purl> [<cpe>]" >&2; exit 2; }
[ $# -ge 3 ] || usage
mode="$1" src="$2" purl="$3" cpe="${4:-}"
what="$purl${cpe:+ with the one CPE $cpe}"

case "$mode" in
  image)
    sbom="$(docker buildx imagetools inspect "$src" --format '{{json .SBOM}}')"
    for p in linux/amd64 linux/arm64; do
      echo "$sbom" | jq -e --arg p "$p" --arg u "$purl" --arg c "$cpe" ".[\$p].SPDX | $check" >/dev/null \
        || { echo "error: the SBOM attestation of $src for $p does not name $what: $(echo "$sbom" | jq -c --arg p "$p" --arg u "$purl" ".[\$p].SPDX | $named")" >&2; exit 1; }
    done
    echo "the SBOM attestations of $src name $what for linux/amd64 and linux/arm64"
    ;;
  oci)
    dir="$(mktemp -d)"
    trap 'rm -rf "$dir"' EXIT
    tar -xf "$src" -C "$dir"
    n=0
    for blob in "$dir"/blobs/sha256/*; do
      [ "$(wc -c < "$blob")" -lt 20000000 ] || continue
      jq -e '.predicateType == "https://spdx.dev/Document"' "$blob" >/dev/null 2>&1 || continue
      jq -e --arg u "$purl" --arg c "$cpe" ".predicate | $check" "$blob" >/dev/null \
        || { echo "error: an SBOM attestation in $src does not name $what: $(jq -c --arg u "$purl" ".predicate | $named" "$blob")" >&2; exit 1; }
      n=$((n + 1))
    done
    [ "$n" = 2 ] || { echo "error: found $n SPDX attestations in $src, want 2 (one per platform)" >&2; exit 1; }
    echo "both SBOM attestations in $src name $what"
    ;;
  spdx)
    jq -e --arg u "$purl" --arg c "$cpe" "$check" "$src" >/dev/null \
      || { echo "error: $src does not name $what: $(jq -c --arg u "$purl" "$named" "$src")" >&2; exit 1; }
    echo "$src names $what"
    ;;
  *)
    usage
    ;;
esac
