#!/usr/bin/env bash
# Merges the coverage profiles of one run into the coverage of the repository. Reads <dir>/unit.out
# and <dir>/integration-*.out (the profiles `make test` and `make test-integration` write) and writes
# into <dir>; it runs from the module's root:
#
#   combined.out   the merged profile: a block counts once, covered when any profile covered it
#   coverage.txt   go tool cover -func of the merged profile, the total on its last line
#   summary.md     the job summary: the total and one row per package
#   coverage.json  the badge (shields.io endpoint schema), colour by the thresholds of
#                  docs/developer/releasing.md
#
# Usage: report.sh <dir>
set -euo pipefail

dir="${1:?usage: report.sh <dir>}"
shopt -s nullglob
profiles=()
for p in "$dir/unit.out" "$dir"/integration-*.out; do
  [ -f "$p" ] && profiles+=("$p")
done
[ "${#profiles[@]}" -gt 0 ] || { echo "report.sh: no coverage profile in $dir" >&2; exit 1; }

# A block counts once, with the largest count any profile recorded; the profiles must share one mode
# (internal/tools/covermerge, which make test and make test-integration ran on each profile already).
merged="$dir/combined.out"
go run ./internal/tools/covermerge -o "$merged" "${profiles[@]}"

go tool cover -func="$merged" > "$dir/coverage.txt"
total="$(awk '$1 == "total:" { sub("%", "", $3); print $3 }' "$dir/coverage.txt")"
[ -n "$total" ] || { echo "report.sh: no total in $dir/coverage.txt" >&2; exit 1; }

color="$(awk -v c="$total" 'BEGIN {
  if (c >= 90) print "brightgreen"; else if (c >= 80) print "green"; else if (c >= 70) print "yellow";
  else if (c >= 60) print "orange"; else print "red" }')"
printf '{\n  "schemaVersion": 1,\n  "label": "coverage",\n  "message": "%s%%",\n  "color": "%s"\n}\n' \
  "$total" "$color" > "$dir/coverage.json"

prefix="github.com/guided-traffic/quader/"
{
  echo "## Test coverage"
  echo
  names=""
  for p in "${profiles[@]}"; do names="$names $(basename "$p")"; done
  echo "Profiles merged:${names}. Total: **${total}%** of the statements."
  echo
  echo "| Package | Coverage | Statements |"
  echo "|---|---:|---:|"
  awk 'NR > 1 {
         split($1, a, ":"); pkg = a[1]; sub(/\/[^\/]*$/, "", pkg)
         n[pkg] += $2; if ($3 > 0) cov[pkg] += $2
       }
       END { for (p in n) printf "%s %d %d\n", p, cov[p] + 0, n[p] }' "$merged" \
    | sort \
    | while read -r pkg covered stmts; do
        short="${pkg#"$prefix"}"
        pct="$(awk -v c="$covered" -v s="$stmts" 'BEGIN { if (s > 0) printf "%.1f", 100 * c / s; else print "0.0" }')"
        echo "| \`$short\` | ${pct}% | $covered/$stmts |"
      done
} > "$dir/summary.md"

echo "coverage ${total}% ($color), $(wc -l < "$dir/coverage.txt" | tr -d ' ') lines of the function report in $dir/coverage.txt"
