#!/usr/bin/env bash
# Runs a command under the lock of a free instance of the shared integration stack, with that instance's environment loaded:
#
#   test/integration/locked.sh go test -count=1 -tags integration ./test/integration/coordination/
#   test/integration/locked.sh make test-integration
#   QUADER_TEST_INSTANCE=1 test/integration/locked.sh make test-integration      # pinned to instance 1
#
# run.sh is the short form for `go test` with the suite's flags.
#
# The stacks belong to the main checkout, where `make integration-up [INSTANCE=<n>]` ran and wrote the instance's env file
# (.dev/integration/env for instance 1, .dev/integration-<n>/env for instance n, test/integration/instance.sh); every worktree of
# the repository uses them. The script finds the main checkout through git's common directory (the parent of
# `git rev-parse --git-common-dir`, the same from the main checkout and from any worktree), so it tests the current directory's
# code against the main checkout's stacks.
#
# Which instance: QUADER_TEST_INSTANCE pins one, and the script waits for that instance's lock without a timeout. Without it every
# instance whose env file exists in the main checkout is a candidate: the script takes the first whose lock is free without
# waiting, and when every one is taken it tries them all again every two seconds, so it takes whichever becomes free first. An
# instance whose stack does not serve is skipped once its lock is held, with a line on stderr that names the containers: one of
# its containers is gone, stopped or failing its health check (the env file outlives a restart of the container runtime, which
# stops every container at once). A pinned instance, or the only candidate, that does not serve ends the script with exit 1.
# An instance that serves but was started from another definition than the main checkout's (a pin of tools/versions.env,
# compose.yaml or a file of conf/ changed since, or a container runs an image the definition does not name), and one whose Valkey
# runs with the roles of its two data nodes swapped, as a failover leaves them, are taken down and up again by the main checkout's
# down.sh and up.sh while the lock is held, before the command runs (current, swapped, renew below). It
# says on stderr which instance it took and how long it waited, then loads that instance's env file and runs the command in the
# current directory. It exports QUADER_TEST_INSTANCE as the instance it took, so `make test-integration` reads that instance's env
# file and rotate-cert.sh acts on that instance's containers.
#
# The lock of an instance is an flock(2) lock on <main>/.dev/integration.lock (instance 1) or <main>/.dev/integration-<n>.lock. It
# lives on an open descriptor (9) that the command inherits, so it is held for as long as the command or any process it started
# that kept the descriptor (a `go test` binary) is alive: killing the wrapper does not hand the stack to the next run while the
# tests still run. A lock file is never removed; a lock is the flock on it, not its existence. flock(1) takes the lock where it
# exists (Linux), lockf(1) on the descriptor otherwise (macOS, FreeBSD).
#
# The script's own variables carry the prefix QUADER_TEST_, as the stack's do: a quader process refuses every other
# QUADER_ variable that is not a setting (reservedEnv in internal/config/load.go), and the tests start quader processes
# with the environment they inherited.
set -euo pipefail

if [ $# -eq 0 ]; then
  echo "usage: $0 <command> [arguments...]" >&2
  exit 2
fi

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=test/integration/instance.sh
. "$here/instance.sh"

# QUADER_TEST_STACK_ROOT names another checkout whose stacks to use (a test of this script, or a stack started elsewhere).
main="${QUADER_TEST_STACK_ROOT:-$(dirname "$(cd "$(git rev-parse --git-common-dir)" && pwd)")}"

say() { echo "locked.sh: $(date '+%Y-%m-%d %H:%M:%S') $*" >&2; }

if [ -n "${QUADER_TEST_INSTANCE:-}" ]; then
  it_instance "$QUADER_TEST_INSTANCE" "$main"
  if [ ! -f "$IT_STATE/env" ]; then
    echo "$IT_STATE/env is missing: run 'make integration-up INSTANCE=$IT_INSTANCE' in $main first" >&2
    exit 1
  fi
  candidates="$IT_INSTANCE"
else
  candidates=""
  for n in 1 2 3 4 5 6 7 8 9; do
    it_instance "$n" "$main"
    if [ -f "$IT_STATE/env" ]; then
      candidates="$candidates $n"
    fi
  done
  candidates="${candidates# }"
  if [ -z "$candidates" ]; then
    echo "no instance of the integration stack is up in $main (no .dev/integration/env): run 'make integration-up' there first" >&2
    exit 1
  fi
fi

if command -v flock >/dev/null; then
  try_lock() { flock -n 9; }
  wait_lock() { flock 9; }
elif command -v lockf >/dev/null; then
  try_lock() { lockf -s -t 0 9; }
  wait_lock() { lockf -s 9; }
else
  try_lock() { say "neither flock nor lockf is installed: running without the lock"; }
  wait_lock() { :; }
fi
# The inode the path names now, and the inode of the open descriptor (GNU stat, then BSD stat).
inode() { stat -L -c %i "$1" 2>/dev/null || stat -L -f %i "$1" 2>/dev/null || true; }

# take <instance> wait|nowait opens the instance's lock file on descriptor 9 and locks it: at once, or after waiting when the
# second argument is wait. It succeeds when the lock is held on the file the path names now: a `lockf` without -k, typed by hand,
# removes the file when its command ends, and a process that waited on the removed file then holds a lock nobody else sees.
take() {
  it_instance "$1" "$main"
  mkdir -p "$(dirname "$IT_LOCK")"
  exec 9>>"$IT_LOCK"
  if ! try_lock; then
    if [ "$2" != wait ]; then
      exec 9>&-
      return 1
    fi
    say "waiting for the lock of instance $1 of the integration stack ($IT_LOCK)"
    wait_lock
  fi
  local now
  now="$(inode "$IT_LOCK")"
  if [ -n "$now" ] && [ "$now" = "$(inode /dev/fd/9)" ]; then
    return 0
  fi
  exec 9>&-
  return 1
}

# serves <instance> succeeds when every container of the instance's compose project runs and none fails its health check (the
# compose file's checks: pg_isready, a Valkey PING, PgBouncer's port, SeaweedFS's status); a container whose check is still
# starting counts as serving. Otherwise it sets WHY to the containers that do not serve. It is asked with the lock held, so no
# run of this script is inside the instance; one `docker ps` of about 50 ms. Without a docker command nothing can be told and
# the instance counts as serving.
serves() {
  it_instance "$1" "$main"
  WHY=""
  command -v docker >/dev/null || return 0
  local rows name state status bad=""
  if ! rows="$(docker ps -a --filter "label=com.docker.compose.project=$IT_PROJECT" --format '{{.Names}} {{.State}} {{.Status}}' 2>&1)"; then
    WHY="the container runtime does not answer (${rows%%$'\n'*})"
    return 1
  fi
  if [ -z "$rows" ]; then
    WHY="no container of the compose project $IT_PROJECT exists"
    return 1
  fi
  while read -r name state status; do
    if [ "$state" = exited ]; then
      # "Exited (255) 37 hours ago": the code says how it ended (255 all at once: the container runtime restarted)
      status="${status#Exited }"
      bad="$bad, ${name#"$IT_PROJECT"-} exited ${status%%)*})"
    elif [ "$state" != running ]; then
      bad="$bad, ${name#"$IT_PROJECT"-} $state"
    else
      case "$status" in *"(unhealthy)"*) bad="$bad, ${name#"$IT_PROJECT"-} unhealthy" ;; esac
    fi
  done <<<"$rows"
  [ -z "$bad" ] && return 0
  WHY="${bad#, }"
  return 1
}

# swapped <instance> succeeds when the instance's Valkey runs with the roles of its data nodes swapped: the container of the replica
# reports itself a primary, or the container of the primary a replica (ROLE, as the stack's operator user). A failover leaves them so
# until another one undoes it: one a test forced and could not undo (a run killed by go test's -timeout or a signal runs no cleanup),
# or one the Sentinels made on their own. The stack's health check then fails on the replica, and the instance would be skipped as
# not serving, so this is asked first, and such an instance is recreated (renew), which starts both nodes in their roles again. It
# sets WHY. Asked with the lock held; one docker exec of about 0.3 s, in the primary's container, which shares its network with the
# replica's. A node that does not answer is left to serves.
swapped() {
  it_instance "$1" "$main"
  WHY=""
  command -v docker >/dev/null || return 1
  local roles primary replica
  # the first line of each node's ROLE (master or slave), an empty line for a node that does not answer
  roles="$(docker exec "$IT_PROJECT-valkey-primary" sh -c 'for port in "$@"; do
      echo "$(valkey-cli --tls --cacert /certs/ca.crt -h 127.0.0.1 -p "$port" --user ops --pass ops-valkey-it --no-auth-warning role 2>/dev/null | head -n 1)"
    done' roles "$IT_VALKEY_PRIMARY_PORT" "$IT_VALKEY_REPLICA_PORT" 2>/dev/null || true)"
  primary="$(sed -n 1p <<<"$roles")"
  replica="$(sed -n 2p <<<"$roles")"
  if [ "$primary" = slave ] || [ "$replica" = master ]; then
    WHY="has its Valkey roles swapped (valkey-primary is a ${primary:-node that does not answer}, valkey-replica a ${replica:-node that does not answer}), as a failover left them"
    return 0
  fi
  return 1
}

# current <instance> succeeds when the instance runs what the main checkout defines: the definition up.sh recorded when it started
# the instance ($IT_STATE/definition) is it_definition of the main checkout's compose.yaml, pins and conf/ now, and every container
# runs an image that compose.yaml resolves to. Otherwise it sets WHY to what differs. It is asked with the lock held, after
# serves; about 0.3 s (docker compose config, one docker ps, one docker inspect). A definition that docker compose cannot resolve
# is said and counts as current: up.sh could not start the instance from it either.
current() {
  it_instance "$1" "$main"
  WHY=""
  command -v docker >/dev/null || return 0
  local config want have ids running images img stale=""
  if ! config="$(it_config "$main" 2>&1)"; then
    say "instance $1: docker compose does not resolve $main/test/integration/compose.yaml (${config%%$'\n'*}); not compared"
    return 0
  fi
  want="$(it_definition "$main" "$config")"
  have="$(cat "$IT_STATE/definition" 2>/dev/null || true)"
  images="$(printf '%s\n' "$config" | sed -nE 's/^ +image: //p' | sort -u)"
  ids="$(docker ps -aq --filter "label=com.docker.compose.project=$IT_PROJECT")"
  running=""
  if [ -n "$ids" ]; then
    # shellcheck disable=SC2086 # one argument per container
    running="$(docker inspect -f '{{.Config.Image}}' $ids | sort -u)"
  fi
  while read -r img; do
    if [ -n "$img" ] && ! grep -qxF "$img" <<<"$images"; then
      img="${img#docker.io/}"
      img="${img#library/}"
      stale="$stale, ${img%%@*}"
    fi
  done <<<"$running"
  if [ -n "$stale" ]; then
    WHY="runs ${stale#, }, which the pins of $main/tools/versions.env no longer name"
  elif [ -z "$have" ]; then
    WHY="no definition is recorded (started by an up.sh that did not record one)"
  elif [ "$have" != "$want" ]; then
    WHY="compose.yaml, conf/ or a pin changed since it was started"
  else
    return 0
  fi
  return 1
}

# renew <instance> takes the instance down and up again with the main checkout's down.sh and up.sh, while this script holds its
# lock, so no run is inside it; their output goes to stderr. It records the definition itself, for an up.sh that predates the
# record. The containers' data is the tests' own (a tmpfs, throwaway volumes); the certificates are kept. The seconds it took
# go to renewing, which the line of the instance taken does not count as waiting, and to recreated when it succeeded.
renew() {
  local began ok=0
  began="$(date +%s)"
  say "instance $1 ($IT_PROJECT) $WHY: taking it down and up again under its lock"
  if { "$main/test/integration/down.sh" "$1" && "$main/test/integration/up.sh" "$1"; } >&2; then
    it_instance "$1" "$main"
    it_definition "$main" "$(it_config "$main")" >"$IT_STATE/definition"
    ok=1
  fi
  recreated=$(($(date +%s) - began))
  renewing=$((renewing + recreated))
  if [ "$ok" = 0 ]; then
    WHY="its down.sh or up.sh failed (above)"
    recreated=""
    return 1
  fi
  say "instance $1 ($IT_PROJECT) recreated in $recreated s"
}

# ready <instance> makes the instance whose lock is held fit for the command: one whose Valkey roles are swapped (swapped), or that
# serves but runs another definition than the main checkout's (current), is recreated (renew). It returns 0 when the instance is
# ready, 1 when it does not serve and 2 when it could not be recreated, with WHY set.
ready() {
  if swapped "$1"; then
    renew "$1" && return 0
    return 2
  fi
  serves "$1" || return 1
  current "$1" && return 0
  renew "$1" && return 0
  return 2
}

# skip_line <instance>: what is said of an instance that does not serve, with what brings it back.
skip_line() {
  echo "instance $1 ($IT_PROJECT) does not serve, its env file stands: $WHY; take it down and up again in $main" \
    "(make integration-down INSTANCE=$1 && make integration-up INSTANCE=$1)"
}

start="$(date +%s)"
chosen=""
took="took"
renewing=0   # seconds spent recreating instances, not waiting for one
recreated="" # seconds the instance taken took to recreate, when it was
# A command run through this script that runs it again already holds the lock (QUADER_TEST_INSTANCE is then the instance it
# took); a second lock would wait on itself.
if [ "$candidates" = "${QUADER_TEST_INSTANCE:-}" ] && it_instance "$candidates" "$main" && [ "${QUADER_TEST_LOCK_HELD:-}" = "$IT_LOCK" ]; then
  chosen="$candidates"
  took="already holds"
elif [ "$candidates" = "${candidates%% *}" ]; then
  until take "$candidates" wait; do :; done
  if ready "$candidates"; then
    chosen="$candidates"
  else
    code=$?
    exec 9>&-
    if [ "$code" = 1 ]; then
      say "$(skip_line "$candidates")"
    else
      say "instance $candidates ($IT_PROJECT) could not be recreated: $WHY"
    fi
    exit 1
  fi
else
  waiting=""
  # the instances still in the running: one that does not serve leaves it for this run, said once
  live="$candidates"
  while [ -z "$chosen" ]; do
    for n in $live; do
      if take "$n" nowait; then
        if ready "$n"; then
          chosen="$n"
          break
        else
          code=$?
          exec 9>&-
          if [ "$code" = 1 ]; then
            say "skipping $(skip_line "$n")"
          else
            say "skipping instance $n ($IT_PROJECT), which could not be recreated: $WHY"
          fi
        fi
        live=" $live "
        live="${live/ $n / }"
        live="${live# }"
        live="${live% }"
      fi
    done
    if [ -z "$chosen" ]; then
      if [ -z "$live" ]; then
        say "no instance of the integration stack serves (instances $candidates)"
        exit 1
      fi
      if [ -z "$waiting" ]; then
        say "waiting for a free instance of the integration stack (instances $live are all taken)"
        waiting=1
      fi
      sleep 2
    fi
  done
fi

it_instance "$chosen" "$main"
export QUADER_TEST_INSTANCE="$chosen" QUADER_TEST_LOCK_HELD="$IT_LOCK"
say "$took instance $chosen ($IT_PROJECT) after waiting $(($(date +%s) - start - renewing)) s${recreated:+ and recreating it in $recreated s} (pid $$): $*"

set -a
# shellcheck disable=SC1091
. "$IT_STATE/env"
set +a
exec "$@"
