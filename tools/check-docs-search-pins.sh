#!/usr/bin/env bash
# One version of the docs search's model stack (R-AGENT-017), part of `make versions-check`:
#
#   tools/check-docs-search-pins.sh [repository root]     default this checkout
#
# - hugot and every GoMLX module that hack/docs-search-measure/go.mod (the measurement's module) and go.mod (the product's) both
#   require are the same version in both.
# - The measurement's run.sh downloads granite at the revision internal/docssearch/granite/model.sums pins.
set -euo pipefail

root="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
fail=0

# mods FILE: "path version" of every hugot and GoMLX module FILE requires.
mods() { sed -nE 's#^[[:space:]]*(require[[:space:]]+)?(github\.com/(knights-analytics/hugot|gomlx/[^[:space:]]+))[[:space:]]+(v[^[:space:]]+).*#\2 \4#p' "$1"; }

main="$(mods "$root/go.mod")"
grep -q '^github.com/knights-analytics/hugot ' <<<"$main" || { echo "docs search: go.mod requires no hugot"; fail=1; }
while read -r path version; do
  want="$(awk -v p="$path" '$1 == p { print $2 }' <<<"$main")"
  if [ -n "$want" ] && [ "$want" != "$version" ]; then
    echo "docs search: hack/docs-search-measure/go.mod requires $path $version, go.mod $want: one version in both modules"
    fail=1
  fi
done < <(mods "$root/hack/docs-search-measure/go.mod")

pinned="$(sed -n 's/^revision //p' "$root/internal/docssearch/granite/model.sums")"
measured="$(sed -nE 's#.*get ibm-granite/granite-embedding-97m-multilingual-r2 ([0-9a-f]{40}) .*#\1#p' "$root/hack/docs-search-measure/run.sh")"
if [ -z "$pinned" ] || [ "$pinned" != "$measured" ]; then
  echo "docs search: model.sums pins granite at '$pinned', hack/docs-search-measure/run.sh downloads '$measured'"
  fail=1
fi
exit "$fail"
