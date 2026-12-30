#!/usr/bin/env bash
# The install of the browser journeys of an e2e leg (web-packages.sh and the locked Chromium, playwright-install.sh), in the background of
# the leg's cluster start, so that a leg that runs journeys does not wait for it in a row (Q-ARCH-1095). An e2e leg spends 150 to 210 s
# in `make dev-up`, and the install took 76 to 121 s there when it ran before it (Test and Release, 2026-12-07 to 2026-12-09).
#
#   journeys-install.sh start   starts the install in the background and returns at once; its output goes to .out/journeys-install.log
#   journeys-install.sh wait    waits for it (at most JOURNEYS_INSTALL_TIMEOUT seconds, default 1440, below the step's 25 minutes), prints its
#                               output and exits with its status
#
# Run from the repository root, after actions/setup-node. A step of GitHub Actions ends when its shell does: the install keeps running
# into the next steps (the runner ends what is left of a job's processes after its last step), and its output goes to the file, not to
# the step's log, whose end the runner would wait for otherwise. Tested by internal/tools/ciworkflows/journeysinstall_test.go.
set -euo pipefail

out=.out/journeys-install
case "${1:-}" in
  start)
    mkdir -p .out
    rm -f "$out.status" "$out.log"
    # The status is written whatever the install's end, so that wait never waits for a status that cannot come.
    nohup bash -c '(deploy/ui-dev/web-packages.sh --ci && cd web && ../.github/scripts/playwright-install.sh chromium); echo $? > '"$out"'.status.tmp && mv '"$out"'.status.tmp '"$out"'.status' \
      >"$out.log" 2>&1 </dev/null &
    echo "journeys-install: npm ci and the browser started in the background (pid $!), output in $out.log"
    ;;
  wait)
    limit="${JOURNEYS_INSTALL_TIMEOUT:-1440}"
    waited=0
    while [ ! -s "$out.status" ]; do
      if [ ! -e "$out.log" ]; then
        echo "journeys-install: the install was not started (no $out.log); run journeys-install.sh start first" >&2
        exit 1
      fi
      if [ "$waited" -ge "$limit" ]; then
        cat "$out.log"
        echo "journeys-install: the install did not end within $limit s" >&2
        exit 1
      fi
      sleep 1
      waited=$((waited + 1))
    done
    cat "$out.log"
    status="$(cat "$out.status")"
    echo "journeys-install: ended with status $status after $waited s of waiting"
    exit "$status"
    ;;
  *)
    echo "usage: journeys-install.sh start|wait" >&2
    exit 2
    ;;
esac
