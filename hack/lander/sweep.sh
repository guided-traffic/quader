#!/usr/bin/env bash
# Removes what a builder's worktree leaves behind once its commits are on main, the landing's last step (docs/projektplan/rules.md,
# "Landing pattern"; the owner, 2026-12-17: "Das aufräumen alter Worktrees gehört bei jeder Aufgabe mit dazu.").
#
#   hack/lander/sweep.sh <name>...     the worktrees .claude/worktrees/<name> of a landed chain's builders
#   hack/lander/sweep.sh --landed      every worktree there whose branch has landed whole
#   hack/lander/sweep.sh               only what removed worktrees left behind (below)
#
# For each worktree: its UI development instance with its data (deploy/ui-dev/down.sh --purge, when it holds a claim), its kind
# cluster (quader-<name>, deploy/dev/dev-tag.sh --cluster), the images it built (tag dev-<name>), the worktree and its local branch.
# What a worktree left behind after it was removed by hand goes the same way on every run: a UI instance whose claiming checkout is
# gone, an image tagged dev-<name> and a cluster quader-<name> with no worktree <name>.
#
# A worktree stays, and is named, when it has changes, is locked, or its branch holds a commit whose subject is not on origin/main.
# The lander picks a commit and may amend it, so the subject says it landed, not the hash. --landed also keeps a branch with no
# commit of its own (a builder that has not committed yet), a detached worktree, and the lander's own (landing, landing2).
set -euo pipefail

main="$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")"
trees="$main/.claude/worktrees"
claims="$main/.dev/ui-dev-claims"
git -C "$main" fetch --quiet origin main
subjects="$(git -C "$main" log origin/main --since='90 days ago' --format=%s)"

# landed <branch>: 0 when the branch has a commit of its own and every one of them is on origin/main by patch or by subject.
landed() {
  local own=0 sign sha
  while read -r sign sha; do
    own=1
    [ "$sign" = - ] && continue
    grep -Fxq -- "$(git -C "$main" log -1 --format=%s "$sha")" <<<"$subjects" || return 1
  done < <(git -C "$main" cherry origin/main "$1")
  [ "$own" = 1 ]
}

# release_ui <checkout path>: purges the UI instance the checkout claims; a checkout that no longer exists is purged from the main
# checkout, whose down.sh takes the stale claim over first (deploy/ui-dev/instance.sh).
release_ui() {
  local claim n
  [ -d "$claims" ] || return 0
  for claim in "$claims"/*; do
    [ -f "$claim" ] && [ "$(cat "$claim")" = "$1" ] || continue
    n="$(basename "$claim")"
    if [ -d "$1" ]; then
      (cd "$1" && UI_INSTANCE="$n" deploy/ui-dev/down.sh --purge)
    else
      (cd "$main" && UI_INSTANCE="$n" deploy/ui-dev/down.sh --purge)
    fi
  done
}

# drop_images <name>: the images a worktree <name> built for the profiles (deploy/dev/dev-tag.sh).
drop_images() {
  docker images --format '{{.Repository}}:{{.Tag}}' 2>/dev/null | grep -E ":dev-$1(-marked)?\$" | xargs docker image rm >/dev/null 2>&1 || true
}

drop_cluster() {
  if command -v kind >/dev/null && grep -Fxq "quader-$1" < <(kind get clusters 2>/dev/null); then
    kind delete cluster --name "quader-$1"
  fi
}

sweep() {
  local name="$1" wt="$trees/$1" branch
  if ! git -C "$wt" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    echo "sweep: $name: no worktree"
    return
  fi
  if [ -n "$(git -C "$wt" status --porcelain)" ]; then
    echo "sweep: $name kept: it has changes"
    return
  fi
  branch="$(git -C "$wt" symbolic-ref --quiet --short HEAD || true)"
  if [ -n "$branch" ] && [ -n "$(git -C "$main" cherry origin/main "$branch")" ] && ! landed "$branch"; then
    echo "sweep: $name kept: $branch holds a commit that is not on origin/main"
    return
  fi
  release_ui "$wt"
  drop_cluster "$name"
  if ! git -C "$main" worktree remove "$wt"; then
    echo "sweep: $name kept: git did not remove it (locked?)"
    return
  fi
  [ -z "$branch" ] || git -C "$main" branch -D --quiet "$branch"
  drop_images "$name"
  echo "sweep: $name removed${branch:+ with its branch $branch}"
}

if [ "${1:-}" = --landed ]; then
  set --
  for wt in "$trees"/*/; do
    name="$(basename "$wt")"
    case "$name" in landing | landing2) continue ;; esac
    branch="$(git -C "$wt" symbolic-ref --quiet --short HEAD 2>/dev/null || true)"
    [ -n "$branch" ] && landed "$branch" && set -- "$@" "$name"
  done
  [ $# -gt 0 ] || echo "sweep: no worktree has landed whole"
fi
for name in "$@"; do sweep "$name"; done

# What removed worktrees left behind.
if [ -d "$claims" ]; then
  for claim in "$claims"/*; do
    [ -f "$claim" ] || continue
    path="$(cat "$claim")"
    case "$path" in "$trees"/*) [ -d "$path" ] || release_ui "$path" ;; esac
  done
fi
docker images --format '{{.Tag}}' 2>/dev/null | sed -n -E 's/^dev-(.+)$/\1/p' | sed -E 's/-marked$//' | sort -u |
  while read -r name; do
    [ -d "$trees/$name" ] || drop_images "$name"
  done
if command -v kind >/dev/null; then
  kind get clusters 2>/dev/null | sed -n 's/^quader-//p' | while read -r name; do
    [ -d "$trees/$name" ] || kind delete cluster --name "quader-$name"
  done
fi
