#!/bin/sh
# The plan of the integration shards (Q-ARCH-1219): which job of `make test-integration SHARD=<shard>` runs which package.
#
#   go list -tags integration ./test/integration/... | test/integration/shards.sh [-s] test/integration/weights.txt a b c+60 d
#
# prints one line "<shard> <package>" per package read on stdin; with -s one line "<shard> <seconds> <packages>" per shard instead. A
# package weighs the seconds the weights file gives its area (its path below test/integration/), an area the file does not name the
# file's `default`. The packages are placed heaviest first, the lighter of two equal ones by name, each into the shard that holds the
# fewest seconds so far, the first of two equal shards by the order of the arguments (the greedy rule of the longest job first). A
# shard named `<shard>+<seconds>` starts with those seconds, the work its job runs besides its packages. Integer seconds and a total
# order give the same plan on every machine.
set -eu

sum=""
if [ "${1:-}" = -s ]; then
  sum=1
  shift
fi
if [ $# -lt 2 ]; then
  echo "usage: $0 [-s] <weights file> <shard>[+<seconds>]..." >&2
  exit 2
fi
weights="$1"
shift

# "<seconds> <package>" for every package of stdin.
weighed="$(LC_ALL=C awk '
  FNR == NR {
    sub(/#.*/, "")
    if (NF == 0) next
    if (NF != 2 || $2 !~ /^[0-9]+$/) { printf "%s:%d: want <area> <seconds>, got %s\n", FILENAME, FNR, $0 > "/dev/stderr"; failed = 1; exit 2 }
    if ($1 == "default") dflt = $2; else w[$1] = $2
    next
  }
  NF {
    area = $1
    sub(/^.*\/test\/integration\//, "", area)
    if (area in w) print w[area], $1
    else if (dflt != "") print dflt, $1
    else { printf "%s gives no seconds for the area %s and no default\n", ARGV[1], area > "/dev/stderr"; failed = 1; exit 2 }
  }
  END { if (failed) exit 2 }
' "$weights" -)"

printf '%s\n' "$weighed" | LC_ALL=C sort -k1,1nr -k2,2 | LC_ALL=C awk -v shards="$*" -v sum="$sum" '
  BEGIN {
    n = split(shards, arg, " ")
    for (i = 1; i <= n; i++) {
      name[i] = arg[i]
      load[i] = 0
      if (index(arg[i], "+")) {
        split(arg[i], part, "+")
        name[i] = part[1]
        load[i] = part[2] + 0
      }
    }
  }
  NF == 2 {
    best = 1
    for (i = 2; i <= n; i++) if (load[i] < load[best]) best = i
    load[best] += $1
    count[best]++
    if (!sum) print name[best], $2
  }
  END { if (sum) for (i = 1; i <= n; i++) print name[i], load[i], count[i] + 0 }
'
