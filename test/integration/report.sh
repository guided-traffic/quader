#!/bin/sh
# What a run of the integration tier left red or unfinished, from its `go test -json` report:
#
#   test/integration/report.sh .out/test-integration-d.json [<package of the run>...]
#
# prints a line per package that failed, with its failed tests, per package that started and never ended, with the test it was in
# (the package a job was running when its time limit stopped it), and one line for the packages of the run that never started. A job
# stopped by its limit shows only "cancelled", and a package red before the cut or cut in a red test would hide behind it (shard d of
# Test and Release 49045599019: `vulnimage` cut in a test that waited out its timeout, `malware` red before it). With GITHUB_ACTIONS
# set the lines are error annotations of the job as well. The exit code is 0: the test step's own status is the verdict.
set -eu

if [ $# -lt 1 ]; then
  echo "usage: $0 <go test -json report> [<package of the run>...]" >&2
  exit 2
fi
report="$1"
shift
if [ ! -s "$report" ]; then
  echo "$report: no report (the run ended before its first package started)"
  exit 0
fi

LC_ALL=C awk -v gha="${GITHUB_ACTIONS:-}" -v planned="$*" '
  function field(name,    re, s) {
    re = "\"" name "\":\"[^\"]*\""
    if (!match($0, re)) return ""
    s = substr($0, RSTART + length(name) + 4, RLENGTH - length(name) - 5)
    return s
  }
  {
    action = field("Action"); pkg = field("Package"); test = field("Test")
    if (pkg == "") next
    area = pkg
    sub(/^.*\/test\/integration\//, "", area)
    if (!(area in seen)) { seen[area] = 1; order[++n] = area }
    if (test == "") {
      if (action == "pass" || action == "fail" || action == "skip") ended[area] = action
      next
    }
    if (index(test, "/")) next
    if (action == "run") running[area] = test
    else if (action == "pass" || action == "skip") { if (running[area] == test) running[area] = "" }
    else if (action == "fail") { failed[area] = failed[area] (failed[area] == "" ? "" : ", ") test; if (running[area] == test) running[area] = "" }
  }
  END {
    bad = 0
    for (i = 1; i <= n; i++) {
      a = order[i]
      if (!(a in ended)) {
        msg = a ": stopped before it ended, in " (running[a] == "" ? "no test" : running[a])
        if (failed[a] != "") msg = msg "; failed before: " failed[a]
      } else if (ended[a] == "fail") {
        msg = a ": failed" (failed[a] == "" ? " outside its tests (its TestMain or the build)" : ": " failed[a])
      } else continue
      bad++
      print msg
      if (gha != "") print "::error title=integration " a "::" msg
    }
    k = split(planned, p, " ")
    missing = ""
    for (i = 1; i <= k; i++) {
      a = p[i]
      sub(/^.*\/test\/integration\//, "", a)
      sub(/\/$/, "", a)
      if (!(a in seen)) missing = missing (missing == "" ? "" : ", ") a
    }
    if (missing != "") {
      bad++
      msg = "never started: " missing
      print msg
      if (gha != "") print "::error title=integration::" msg
    }
    if (!bad) print "every package passed (" n " packages)"
  }
' "$report"
