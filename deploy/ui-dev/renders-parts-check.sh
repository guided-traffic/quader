#!/usr/bin/env bash
# make ui-renders-parts-check [PARTS=n]: the parts of `make ui-renders SHARD=i/n` hold every screen of the pass exactly once
# (Q-ARCH-1071), for the pass of the nightly (every screen) and for the pass of a push that changes no format (UI_RENDERS_FORMATS=none:
# the screens of no format and every format's budget, Q-ARCH-1096), which is the pass of every push less the formats it names whole.
# Nothing is rendered and no stack is needed: Playwright lists the tests of the render configuration (`--list`, with the projects and
# tags the runs use) once for the pass and once per part, and the lists are compared. A test of render.spec.ts that a part lists twice,
# or that no part lists, fails the check, and so does a spec file the whole pass lists beyond render.spec.ts and the measurements: a
# part loads render.spec.ts alone (playwright.renders.config.ts), so such a file would run in no leg. A push's pass that holds a screen
# the nightly's does not fails it too. Seconds (after web-ci). CI: a step of the job ui-layout-fixtures, with the number of legs of
# the job ui-layout.
set -euo pipefail

parts="${1:-6}"
case "$parts" in '' | *[!0-9]* | 0 | 1) echo "renders-parts-check: the number of parts is a number of 2 or more, not '$parts'" >&2; exit 2 ;; esac

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root/web"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# The measurements beside the screens: they run with the whole set and their GREP (web-ui.md), never in a part.
measurements='^(live-cost|slow-loads)\.spec\.ts$'

# list <file> [env...]: one line per test, "<project> <file> <title>", without the line and column of the declaration.
list() {
  local out="$1"
  shift
  env "$@" npx --no playwright test -c e2e/playwright.renders.config.ts --list --reporter=list >"$out.raw" 2>&1 || {
    cat "$out.raw" >&2
    return 1
  }
  sed -n -E 's/^ *\[([a-z]+)\] › ([^:]+):[0-9]+:[0-9]+ › (.*)$/\1 \2 \3/p' "$out.raw" | sort >"$out"
}

failed=0
# check_pass <name> <UI_RENDERS_FORMATS>: the parts of that pass against its whole list; sets SIZES and leaves the list in $work/<name>.
check_pass() {
  local name=$1 formats=$2 i twice missing extra
  # The lists of a pass are independent: they run side by side, each into a file of its own.
  local pids=()
  list "$work/$name" UI_RENDERS_SHARD= "UI_RENDERS_FORMATS=$formats" &
  pids+=("$!")
  for ((i = 1; i <= parts; i++)); do
    list "$work/$name-$i" "UI_RENDERS_SHARD=$i/$parts" "UI_RENDERS_FORMATS=$formats" &
    pids+=("$!")
  done
  for i in "${pids[@]}"; do wait "$i"; done
  if [ ! -s "$work/$name" ]; then
    echo "renders-parts-check: the $name pass lists no test" >&2
    exit 1
  fi
  : >"$work/$name.parts"
  for ((i = 1; i <= parts; i++)); do cat "$work/$name-$i" >>"$work/$name.parts"; done
  sort -o "$work/$name.parts" "$work/$name.parts"
  grep -E '^[a-z]+ render\.spec\.ts ' "$work/$name" >"$work/$name.screens" || true
  twice="$(uniq -d "$work/$name.parts")"
  if [ -n "$twice" ]; then
    echo "renders-parts-check: in more than one of $parts parts of the $name pass:" >&2
    echo "$twice" >&2
    failed=1
  fi
  missing="$(comm -23 "$work/$name.screens" <(sort -u "$work/$name.parts"))"
  if [ -n "$missing" ]; then
    echo "renders-parts-check: in the $name pass and in none of its $parts parts:" >&2
    echo "$missing" >&2
    failed=1
  fi
  extra="$(comm -13 "$work/$name.screens" <(sort -u "$work/$name.parts"))"
  if [ -n "$extra" ]; then
    echo "renders-parts-check: in a part and not in the $name pass:" >&2
    echo "$extra" >&2
    failed=1
  fi
  SIZES=""
  for ((i = 1; i <= parts; i++)); do SIZES="$SIZES $(wc -l <"$work/$name-$i" | tr -d ' ')"; done
}

check_pass nightly all
nightly_sizes=$SIZES
others="$(awk '{print $2}' "$work/nightly" | sort -u | grep -v -x 'render.spec.ts' | grep -v -E "$measurements" || true)"
if [ -n "$others" ]; then
  echo "renders-parts-check: the whole pass lists spec files that no part loads: $others" >&2
  failed=1
fi
check_pass push none
push_sizes=$SIZES
beyond="$(comm -13 "$work/nightly.screens" "$work/push.screens")"
if [ -n "$beyond" ]; then
  echo "renders-parts-check: in the pass of a push and not in the nightly's:" >&2
  echo "$beyond" >&2
  failed=1
fi
if [ "$failed" -ne 0 ]; then exit 1; fi
echo "renders-parts-check: $(wc -l <"$work/nightly.screens" | tr -d ' ') screen tests in the nightly's pass (parts:$nightly_sizes), $(wc -l <"$work/push.screens" | tr -d ' ') in a push's that names no format (parts:$push_sizes), each in exactly one of $parts parts"
