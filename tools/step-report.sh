#!/usr/bin/env bash
# Writes the report of a CI step that checks a requirement and is no Go test (a script's case, such as a leg of the platform matrix of
# R-HA-049), as a `go test -json` stream of one test, so that the coverage evidence record reads it as it reads a Go test's
# (docs/developer/coverage.md#report-formats):
#
#   tools/step-report.sh <report file> <package> <test> <outcome>
#
# <test> names the requirement (TestR_HA_049_…, a subtest after a slash). <outcome> is the step's outcome (steps.<id>.outcome):
# success writes the test passed, failure writes it failed, so that the record drops the requirement (a failing test vetoes). Any other
# outcome (cancelled, skipped: the step did not end, or a step before it failed and it never ran) says nothing about the requirement and
# writes no report.
set -euo pipefail

[ $# -eq 4 ] || { echo "usage: step-report.sh <report file> <package> <test> <outcome>" >&2; exit 2; }
report="$1" pkg="$2" test="$3" outcome="$4"
case "$pkg$test" in
  *[\"\\]* | *[[:cntrl:]]*) echo "step-report.sh: the package and the test name hold no quote, backslash or control character" >&2; exit 2 ;;
esac
case "$outcome" in
  success) action=pass ;;
  failure) action=fail ;;
  *)
    echo "step-report.sh: the step's outcome is '$outcome'; it says nothing about $test, no report written"
    exit 0
    ;;
esac

now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
mkdir -p "$(dirname "$report")"
{
  printf '{"Time":"%s","Action":"start","Package":"%s"}\n' "$now" "$pkg"
  printf '{"Time":"%s","Action":"run","Package":"%s","Test":"%s"}\n' "$now" "$pkg" "$test"
  printf '{"Time":"%s","Action":"%s","Package":"%s","Test":"%s","Elapsed":0}\n' "$now" "$action" "$pkg" "$test"
  printf '{"Time":"%s","Action":"%s","Package":"%s","Elapsed":0}\n' "$now" "$action" "$pkg"
} > "$report"
echo "step-report.sh: $test $action ($report)"
