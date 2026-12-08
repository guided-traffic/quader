#!/usr/bin/env bash
# The lander's gate: every check a landing runs once on the stacked tip before it is pushed, in CI's order of cost. Each check
# runs to its end even when one before it failed, so one run names every red check; the exit code is 1 when any failed.
#
#   hack/lander/gate.sh [<checkout>]       (make lander-gate IT="<integration packages>" GREP="<render grep>")
#
#   IT    integration packages for test/integration/run.sh (e.g. "./test/integration/smoke/ ./test/integration/npm/"); empty: none
#   GREP  the Playwright grep of the screens the landing touches; the renders run in English and German; empty: no renders
#         (the owner, 2026-12-07: renders of the touched screens only, CI's layout legs check every screen after the push)
#   STOP  1 stops at the first failed check instead of running the rest
#
# One log per check in .out/lander/<check>.log and one line per check in .out/lander/gate.txt of the checkout:
# "<check> ok|FAILED(<exit>)|skipped <seconds>s".
set -uo pipefail

cd "${1:-.}" || exit 2
IT="${IT:-}"
GREP="${GREP:-}"
STOP="${STOP:-0}"
out=".out/lander"
mkdir -p "$out"
summary="$out/gate.txt"
: >"$summary"
failed=0

check() {
  local name="$1" start rc result
  shift
  if [ "$failed" -ne 0 ] && [ "$STOP" = 1 ]; then
    echo "$name skipped 0s" | tee -a "$summary"
    return
  fi
  start=$(date +%s)
  "$@" >"$out/$name.log" 2>&1
  rc=$?
  if [ "$rc" -eq 0 ]; then result=ok; else result="FAILED($rc)"; failed=1; fi
  echo "$name $result $(($(date +%s) - start))s" | tee -a "$summary"
}

skip() {
  echo "$1 skipped 0s ($2)" | tee -a "$summary"
}

check build make build
check web-ci make web-ci
check generate-check make generate-check
check lint make lint
check cyclo make cyclo
check versions-check make versions-check
check coverage-check go run ./internal/tools/coverage -check
check coverage-links go run ./internal/tools/coverage -links
check web-test make web-test
check web-lint make web-lint
check web-i18n-check make web-i18n-check
check ui-layout-test make ui-layout-test
check ui-states make ui-states
check test make test
check chart-test make chart-test
if [ -n "$IT" ]; then
  # IT is a list of packages and flags: split on spaces on purpose.
  # shellcheck disable=SC2086
  check integration test/integration/run.sh $IT
else
  skip integration "no IT"
fi
if [ -n "$GREP" ]; then
  check renders-en make ui-renders GREP="$GREP"
  check renders-de env UI_RENDERS_LOCALE=de make ui-renders GREP="$GREP"
else
  skip renders "no GREP"
fi

echo "logs: $out/<check>.log; summary: $summary"
exit "$failed"
