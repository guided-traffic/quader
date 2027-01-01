#!/usr/bin/env bash
# Runs a command and says at its end, also of a red one, how much memory it took: memory-peak.sh <command> [arguments]...
#
# The exit code is the command's. Two numbers of the cgroup the script runs in (the runner's container):
#   - the most that could not be given back at one moment (anonymous memory, shmem, sockets and the kernel's own less its reclaimable
#     slab, memory.stat read once a second): the number a memory limit is compared with;
#   - memory.peak, the page cache included: it reaches the limit in every job that writes gigabytes (the linked test binaries of
#     `make test`), because the kernel drops cached pages only at the limit, so alone it says nothing of a job's room.
# Not seen: what other containers of the pod hold, a peak shorter than a second, and a run in which the whole container is killed, which
# ends this script as well. Without cgroup v2 the line says unknown. QUADER_CGROUP names another directory (the test uses it).
set -uo pipefail
[ $# -ge 1 ] || { echo "usage: memory-peak.sh <command> [arguments]..." >&2; exit 2; }

# A container without a cgroup namespace of its own sees the node's tree and finds its directory by /proc/self/cgroup.
dir="${QUADER_CGROUP:-}"
if [ -z "$dir" ]; then
  dir="/sys/fs/cgroup$(sed -n 's|^0::||p' /proc/self/cgroup 2>/dev/null)"
  [ -r "$dir/memory.peak" ] || dir=/sys/fs/cgroup
fi

held() {
  local key value sum=0
  while read -r key value; do
    case "$key" in
      anon | shmem | sock | kernel) sum=$((sum + value)) ;;
      slab_reclaimable) sum=$((sum - value)) ;;
    esac
  done <"$dir/memory.stat"
  echo "$sum"
}

gib() { awk -v n="$1" 'BEGIN { if (n ~ /^[0-9]+$/ && n > 0) printf "%.1f GiB", n / 1073741824; else print (n == "max" ? "no limit" : "unknown") }'; }

most="$(mktemp)"
trap 'rm -f "$most"' EXIT
if [ -r "$dir/memory.stat" ] && [ -r "$dir/memory.peak" ]; then
  (
    top=0
    while kill -0 $$ 2>/dev/null; do
      now="$(held)"
      if [ "$now" -gt "$top" ]; then
        top="$now"
        echo "$top" >"$most"
      fi
      sleep 1
    done
  ) >/dev/null 2>&1 &
  sampler=$!
fi

"$@"
rc=$?

if [ -n "${sampler:-}" ]; then
  kill "$sampler" 2>/dev/null
  wait "$sampler" 2>/dev/null
fi
echo "memory of the runner's container: at most $(gib "$(cat "$most")") that cannot be given back, memory.peak with the page cache" \
  "$(gib "$(cat "$dir/memory.peak" 2>/dev/null)"), memory.max $(gib "$(cat "$dir/memory.max" 2>/dev/null)")"
exit "$rc"
