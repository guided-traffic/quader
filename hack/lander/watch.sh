#!/usr/bin/env bash
# Follows the workflow run of a pushed commit on main, polling its jobs every 60 s (the owner's rule: act on the first red job,
# not on the run's end). Says the first failed jobs at once, Semantic Release's result when its job ends, and the failed jobs of
# the finished run. Needs gh, signed in for this repository.
#
#   hack/lander/watch.sh <sha>       the Test and Release run of that head commit on main (waits up to 20 minutes for it to appear;
#                                    another workflow of the same commit, such as Renovate's, is never taken for it)
#   hack/lander/watch.sh --run <id>  a run by its ID
#
# Exit 0 when the run ended without a failed or cancelled job, 1 when a job failed or was cancelled, 2 on a usage error or no run found.
set -uo pipefail

usage() {
  echo "usage: $0 <sha> | --run <id>" >&2
  exit 2
}

[ $# -ge 1 ] || usage
if [ "$1" = "--run" ]; then
  [ $# -eq 2 ] || usage
  run="$2"
else
  sha="$1"
  run=""
  for _ in $(seq 1 60); do
    run=$(gh run list --workflow release.yml --branch main --limit 20 --json databaseId,headSha \
      --jq ".[] | select(.headSha | startswith(\"$sha\")) | .databaseId" | head -n 1)
    [ -n "$run" ] && break
    sleep 20
  done
  [ -n "$run" ] || { echo "no run of $sha on main after 20 minutes" >&2; exit 2; }
fi
echo "run $run"

# A job the runner cancels at its timeout-minutes ends "cancelled", not "failure": chain 15's e2e (access-long) hung 76 minutes in
# actions/setup-node and the watcher said "without a failed job". Every conclusion that is no pass counts.
failed_jobs() {
  gh run view "$run" --json jobs --jq '[.jobs[] | select(.conclusion == "failure" or .conclusion == "timed_out" or .conclusion == "cancelled") | .name + " (" + .conclusion + ")"] | join(", ")'
}

said_red=""
said_release=""
while :; do
  status=$(gh run view "$run" --json status --jq .status)
  red=$(failed_jobs)
  if [ -n "$red" ] && [ "$red" != "$said_red" ]; then
    echo "$(date '+%H:%M') RED: $red"
    said_red="$red"
  fi
  release=$(gh run view "$run" --json jobs --jq '.jobs[] | select(.name | test("Semantic Release")) | .status + " " + .conclusion')
  if [ -z "$said_release" ] && [[ "$release" == completed* ]]; then
    echo "$(date '+%H:%M') Semantic Release: $release"
    said_release=1
  fi
  [ "$status" = completed ] && break
  sleep 60
done

red=$(failed_jobs)
if [ -n "$red" ]; then
  echo "run $run ended; failed: $red"
  exit 1
fi
echo "run $run ended without a failed or cancelled job"
