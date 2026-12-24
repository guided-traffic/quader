#!/usr/bin/env bash
# Scans update files with clamscan in the four ways of W-42 P0 (D.4) and prints one line per run: exit code, wall time, peak memory
# in KB, the verdict, the bytes scanned and the bytes read.
#   clamav-scan.sh <output directory> <file>...
# Needs GNU time as /usr/bin/time. A raised run of a cumulative update takes minutes.
set -u
out=$1
shift
mkdir -p "$out"

raised=(--max-filesize=4000M --max-scansize=4000M --max-files=1000000 --max-scantime=0 --alert-exceeds-max=yes)
# deploy/compose/clamd.conf as options of clamscan
quader=(--max-filesize=1024M --max-scansize=2048M --max-scantime=300000 --alert-exceeds-max=yes --alert-encrypted=yes
  --alert-encrypted-archive=yes --alert-encrypted-doc=yes)

run() { # file, label, options
  local file=$1 label=$2 o rc
  shift 2
  o=$out/$(basename "$file").$label
  /usr/bin/time -v -o "$o.time" timeout 2700 clamscan --stdout "$@" "$(readlink -f "$file")" > "$o.txt" 2>&1
  rc=$?
  echo "$(date +%T) $(basename "$file") [$label] rc=$rc wall=$(grep Elapsed "$o.time" | sed 's/.*: //')" \
    "rss_kb=$(grep Maximum "$o.time" | grep -oE '[0-9]+') | $(grep -E '(OK|FOUND|ERROR)$' "$o.txt" | head -1 | sed 's/^.*: //')" \
    "| $(grep -E 'Data scanned' "$o.txt") | $(grep -E 'Data read' "$o.txt")" | tee -a "$out/summary.txt"
}

for file in "$@"; do
  run "$file" default
  run "$file" default-alert --alert-exceeds-max=yes
  run "$file" raised "${raised[@]}"
  run "$file" quader "${quader[@]}"
done
