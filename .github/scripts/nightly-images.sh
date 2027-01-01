#!/usr/bin/env bash
# Whether a run of "HA and Performance (nightly)" makes one of its images (docs/developer/releasing.md#dispatching-one-leg, Q-ARCH-522,
# Q-ARCH-638): prints run or skip. The jobs image and client-images ask it in their first step after the checkout and hand the answer
# to select-leg, so a dispatch of some sets makes the images those sets use and no others.
#
# Usage: nightly-images.sh <image> <sets>
#   image  quader, or a set of clients images (npm, oci, …): the first word of a row of nightly-images.sets beside this file
#   sets   the input sets of the dispatch, comma-separated; empty on the schedule and for a dispatch of every leg
#
# It answers run when sets is empty, when one of its names stands in a row of the image, and when a name stands in no row at all: a leg
# that lacks a clients image builds it itself, one that lacks the Quader image cannot run, so what the table does not know makes all.
set -euo pipefail

[ "$#" -eq 2 ] || { echo "usage: $0 <image> <sets>" >&2; exit 2; }

awk -v image="$1" -v sets="$2" '
  /^#/ || NF == 0 { next }
  { for (i = 2; i <= NF; i++) { known[$i] = 1; if ($1 == image) uses[$i] = 1 } }
  END {
    n = split(sets, names, ",")
    answer = n == 0 ? "run" : "skip"
    for (i = 1; i <= n; i++) if (!(names[i] in known) || names[i] in uses) answer = "run"
    print answer
  }' "$(dirname "${BASH_SOURCE[0]}")/nightly-images.sets"
