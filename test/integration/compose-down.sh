#!/usr/bin/env bash
# `docker compose <arguments>` for a `down` of the integration stack (down.sh) or the UI profile (deploy/ui-dev/down.sh), with a
# second attempt when a container did not end:
#
#   compose-down.sh -p quader-it -f test/integration/compose.yaml down -v --remove-orphans
#
# A killed main process stays a zombie while anything in its container is not gone or not collected, and Docker gives up after about
# 22 s ("PID <n> is zombie and can not be killed"). The second attempt finds the process dead, and Docker then takes the container as
# ended. An init in the container does not help, whatever that message advises (docs/developer/build-and-test.md, "A container that
# does not end").
#
# The first failure stays in the output, with the processes that can hold a container; a second one is the script's exit code.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

# held prints every thread of the Docker host that is a zombie (Z) or hangs in the kernel (D), with its parent: names and states,
# never a command line.
held() {
  local image
  image="$(sed -n 's/^INTEGRATION_TOOLS_IMAGE=//p' "$root/tools/versions.env")"
  docker run --rm --pid=host --network none "$image" sh -c 'cat /proc/[0-9]*/task/[0-9]*/status 2>/dev/null; true' | awk '
    /^Name:/  { name = $2 }
    /^State:/ { state = $2 }
    /^Tgid:/  { process = $2 }
    /^Pid:/   { thread = $2 }
    /^PPid:/  { names[thread] = name; states[thread] = state; processes[thread] = process; parents[thread] = $2 }
    END {
      for (t in states) if (states[t] ~ /[ZD]/) {
        p = parents[t]
        print "  process " processes[t] " thread " t " (" names[t] ") " states[t] ", parent " p " (" names[p] ") " states[p]
      }
    }'
}

if docker compose "$@"; then
  exit 0
fi
failed="docker compose down did not end every container (the error is above); trying once more"
if [ -n "${GITHUB_ACTIONS:-}" ]; then
  echo "::warning::$failed"
else
  echo "$failed" >&2
fi
echo "the Docker host's zombies (Z) and threads that hang in the kernel (D):" >&2
held >&2 || echo "  they could not be read" >&2
docker compose "$@"
