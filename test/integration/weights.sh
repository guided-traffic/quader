#!/bin/sh
# Writes the weights of the integration areas (test/integration/weights.txt, Q-ARCH-1219) from `go test -json` reports of the
# shards, the artifacts test-integration-<shard> of Test and Release:
#
#   gh run download <run> -n test-integration-a -n test-integration-b ...   (each shard's .out/test-integration-<shard>.json)
#   test/integration/weights.sh <run> <report.json>... > test/integration/weights.txt
#
# An area weighs the mean of its seconds over the reports in which its package passed, rounded up; the default, the weight of an area
# the file does not name yet, is the median of the areas. <run> names the runs read, for the file's header.
set -eu

if [ $# -lt 2 ]; then
  echo "usage: $0 <runs read> <go test -json report>..." >&2
  exit 2
fi
runs="$1"
shift

# A package's end event: {"Time":...,"Action":"pass","Package":"<path>","Elapsed":<seconds>}, the fields in go test's order.
sed -n 's/.*"Action":"pass","Package":"[^"]*\/test\/integration\/\([^"]*\)","Elapsed":\([0-9.]*\)}.*/\1 \2/p' "$@" |
  LC_ALL=C awk -v runs="$runs" '
    { sum[$1] += $2; n[$1]++ }
    END {
      print "# The seconds of every integration area in CI, which `make test-integration SHARD=<shard>` spreads over the shards"
      print "# (test/integration/shards.sh, Q-ARCH-1219): the mean of the package'"'"'s time in the reports of " runs ","
      print "# written by test/integration/weights.sh. An area the file does not name weighs the default, the median of the areas."
      k = 0
      for (a in sum) {
        s = sum[a] / n[a]
        w[a] = (s == int(s)) ? s : int(s) + 1
        v[++k] = w[a]
      }
      # the median, after an insertion sort of the k weights
      for (i = 2; i <= k; i++) { x = v[i]; j = i - 1; while (j > 0 && v[j] > x) { v[j + 1] = v[j]; j-- } v[j + 1] = x }
      print "default " v[int((k + 1) / 2)]
      for (a in w) print a " " w[a] | "LC_ALL=C sort"
    }
  '
