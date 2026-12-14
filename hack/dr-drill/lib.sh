#!/usr/bin/env bash
# shellcheck disable=SC2034 # the variables set here are read by the scripts that source this file
# Shared by the drill's scripts (ha-and-helm.md R-HA-026): the two sites' handles on top of deploy/dev/lib.sh. Source it.
set -euo pipefail

DRILL_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# The two kind clusters have names of their own, so they never meet a builder's dev cluster (quader-<worktree>) or the owner's.
SITE_A="${DR_SITE_A:-quader-dr-a}"
SITE_B="${DR_SITE_B:-quader-dr-b}"
# deploy/dev/lib.sh takes the cluster from QUADER_DEV_CLUSTER; both clusters share one kubeconfig of the worktree's .dev.
export QUADER_DEV_CLUSTER="$SITE_A"
# shellcheck source=deploy/dev/lib.sh
. "$DRILL_DIR/../../deploy/dev/lib.sh"
DR_STATE="$STATE_DIR/dr-drill"
mkdir -p "$DR_STATE"
export KUBECONFIG="$DR_STATE/kubeconfig"
IMAGE="${QUADER_IMAGE:-$DEV_IMAGE}"
# The port of the forwarder that stands for the DNS name of server.base_url (forward.py): both releases name https://localhost:<it>.
DR_PORT="${DR_PORT:-18443}"

# site a|b points k, kn, render, secret_field and the rest of deploy/dev/lib.sh at that site's cluster.
site() {
  case "$1" in
    a) CLUSTER="$SITE_A" ;;
    b) CLUSTER="$SITE_B" ;;
    *) die "site a or b, not '$1'" ;;
  esac
  CTX="kind-$CLUSTER"
  SITE="$1"
  LOGS="$DR_STATE/logs-$1"
  mkdir -p "$LOGS"
}

ka() { kubectl --context "kind-$SITE_A" -n "$NS" "$@"; }
kb() { kubectl --context "kind-$SITE_B" -n "$NS" "$@"; }

# node_ip a|b is the site's node address in the Docker network kind, where the other site reaches its NodePorts.
node_ip() {
  local c="$SITE_A"
  [ "$1" = b ] && c="$SITE_B"
  docker inspect -f '{{(index .NetworkSettings.Networks "kind").IPAddress}}' "$c-control-plane"
}

# edge_port a|b is the loopback port kind mapped to the site's edge.
edge_port() {
  local c="$SITE_A"
  [ "$1" = b ] && c="$SITE_B"
  docker port "$c-control-plane" 30443/tcp | head -1 | sed 's/.*://'
}

# copy_secret FROM TO NAME [NEWNAME [KEY...]] copies a Secret between the sites through a pipe, never through a file or a shell
# word: only the named keys when given, without the generator's annotations and the owner references.
copy_secret() {
  local from="$1" to="$2" name="$3" new="${4:-$3}" keys=""
  shift "$(( $# < 4 ? $# : 4 ))"
  [ $# -eq 0 ] || keys="$(printf '"%s",' "$@")"
  kubectl --context "kind-$from" -n "$NS" get secret "$name" -o json \
    | jq --arg new "$new" --argjson keys "[${keys%,}]" \
      '{apiVersion, kind, type: "Opaque", metadata: {name: $new}, data: (if ($keys | length) > 0 then (.data | with_entries(select(.key as $k | $keys | index($k)))) else .data end)}' \
    | kubectl --context "kind-$to" -n "$NS" apply -f - >/dev/null
}

now_ms() { python3 -c 'import time; print(int(time.time() * 1000))'; }
