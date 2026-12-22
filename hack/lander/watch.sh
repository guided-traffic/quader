#!/usr/bin/env bash
# Follows the workflow run of a pushed commit on main, polling its jobs every 60 s (the owner's rule: act on the first red job,
# not on the run's end), and with it the run "Release Docker & Helm" of the version Semantic Release published from that commit: the
# images and the charts come from that run alone (v0.392.2 had neither for half an hour and nobody saw it). Says the failed jobs of
# either run at once, Semantic Release's result with the version, and how each run ended. A push that released nothing has no second
# run, and none is waited for. Needs gh, signed in for this repository, and jq.
#
#   hack/lander/watch.sh <sha>       the Test and Release run of that head commit on main (waits up to 20 minutes for it to appear;
#                                    another workflow of the same commit, such as Renovate's, is never taken for it)
#   hack/lander/watch.sh --run <id>  a run by its ID, of either workflow
#
# Exit 0 when no run followed has a failed or cancelled job, 1 when one has or when a release started no run within 20 minutes, 2 on a
# usage error or no run found.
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

say() { echo "$(date '+%H:%M') $*"; }

# view <run>: the run as one JSON document. It fails when GitHub does not answer, and the poll is made again: a read that failed is
# never taken for a run without a failed job.
view() { gh run view "$1" --json status,headSha,jobs; }

# A job the runner cancels at its timeout-minutes ends "cancelled", not "failure": chain 15's e2e (access-long) hung 76 minutes in
# actions/setup-node and the watcher said "without a failed job". Every conclusion that is no pass counts.
failed_jobs() {
  jq -r '[.jobs[] | select(.conclusion == "failure" or .conclusion == "timed_out" or .conclusion == "cancelled") | .name + " (" + .conclusion + ")"] | join(", ")' <<<"$1"
}
status_of() { jq -r .status <<<"$1"; }

# tag_of <sha>: the tag of the release made from that commit, empty when there is none (semantic-release tags the run's own commit). It
# fails when GitHub does not answer.
tag_of() {
  # shellcheck disable=SC2016 # GraphQL's variables, not the shell's
  gh api graphql -F owner='{owner}' -F repo='{repo}' --jq ".data.repository.releases.nodes[] | select(.tagCommit.oid == \"$1\") | .tagName" -f query='
    query($owner: String!, $repo: String!) {
      repository(owner: $owner, name: $repo) {
        releases(first: 100, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { tagName tagCommit { oid } } }
      }
    }'
}

red="" done_run=""                                  # the followed run: its failed jobs as last said, and that it ended
semantic=""                                         # Semantic Release's end is said, and whether it made a release is known
tag="" release_run="" release_red="" done_release="" # the release, its run, that run's failed jobs, and that it ended
waited=0
failed=0

while :; do
  if doc=$(view "$run"); then
    now=$(failed_jobs "$doc")
    [ "$now" = "$red" ] || [ -z "$now" ] || say "RED: $now"
    red="$now"
    done_run=""
    [ "$(status_of "$doc")" = completed ] && done_run=1
    if [ -z "$semantic" ]; then
      result=$(jq -r 'first(.jobs[] | select(.name | test("Semantic Release"))) | select(.status == "completed") | .conclusion' <<<"$doc")
      if [ -n "$result" ] && tag=$(tag_of "$(jq -r .headSha <<<"$doc")"); then
        say "Semantic Release: $result, ${tag:-no new version}"
        semantic=1
      elif [ -z "$result" ] && [ -n "$done_run" ]; then
        semantic=1 # the run has no such job: a release's own run, a pull request's
      fi
    fi
  fi

  if [ -n "$tag" ] && [ -z "$release_run" ]; then
    release_run=$(gh run list --workflow build.yml --event release --branch "$tag" --limit 1 --json databaseId --jq '.[].databaseId')
    if [ -n "$release_run" ]; then
      say "release run $release_run of $tag"
    elif [ "$waited" -ge 20 ]; then
      say "RED: $tag started no run of Release Docker & Helm within 20 minutes; it has no image and no chart"
      failed=1 tag=""
    fi
    waited=$((waited + 1))
  fi
  if [ -n "$release_run" ] && doc=$(view "$release_run"); then
    now=$(failed_jobs "$doc")
    [ "$now" = "$release_red" ] || [ -z "$now" ] || say "RED in the release of $tag: $now"
    release_red="$now"
    done_release=""
    [ "$(status_of "$doc")" = completed ] && done_release=1
  fi

  if [ -n "$done_run" ] && [ -n "$semantic" ]; then
    if [ -z "$tag" ] || [ -n "$done_release" ]; then break; fi
  fi
  sleep 60
done

ended() { # <what> <its failed jobs>
  if [ -n "$2" ]; then
    echo "$1 ended; failed: $2"
    failed=1
  else
    echo "$1 ended without a failed or cancelled job"
  fi
}
ended "run $run" "$red"
[ -z "$tag" ] || ended "release run $release_run of $tag" "$release_red"
exit "$failed"
