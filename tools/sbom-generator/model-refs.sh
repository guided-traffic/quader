#!/usr/bin/env bash
# Prints the package URL and the CPE of the docs search's embedding model, one per line, from model.sums: the release job, which has
# no Go, passes them to package.sh (R-AGENT-017). granite's TestR_AGENT_017_TheImagesSBOMNamesTheModel holds them equal to
# Pin.PURL and Pin.CPE, which write them into the model's SPDX document.
#
#   tools/sbom-generator/model-refs.sh [internal/docssearch/granite/model.sums]
set -euo pipefail

sums="${1:-$(cd "$(dirname "$0")/../.." && pwd)/internal/docssearch/granite/model.sums}"
repo="$(sed -n 's/^repository //p' "$sums")"
rev="$(sed -n 's/^revision //p' "$sums")"
[[ "$repo" =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*/[A-Za-z0-9][A-Za-z0-9_.-]*$ && "$rev" =~ ^[0-9a-f]{40}$ ]] \
  || { echo "error: $sums names no repository and revision" >&2; exit 1; }
lower="$(printf '%s' "$repo" | tr '[:upper:]' '[:lower:]')"
echo "pkg:huggingface/$repo@$rev"
echo "cpe:2.3:a:${lower%%/*}:${lower#*/}:$rev:*:*:*:*:*:*:*"
