#!/usr/bin/env bash
# The lander's gate: every check a landing runs once on the stacked tip before it is pushed, in CI's order of cost. Each check
# runs to its end even when one before it failed, so one run names every red check; the exit code is 1 when any failed.
#
#   hack/lander/gate.sh [<checkout>]       (make lander-gate IT="<integration packages>" GREP="<render grep>")
#
#   IT    integration packages for test/integration/run.sh (e.g. "./test/integration/smoke/ ./test/integration/npm/"); empty: none
#   GREP  the Playwright grep of the screens to render, in English and German; empty: the screens the landing shows, derived from
#         its change (web/scripts/render-selection.mjs, docs/developer/web-ui.md#which-screens-a-landing-renders), each language's own
#         (the owner, 2026-12-07: renders of the touched screens only, CI's layout legs check every screen after the push)
#   STOP  1 stops at the first failed check instead of running the rest
#
# One log per check in .out/lander/<check>.log and one line per check in .out/lander/gate.txt of the checkout:
# "<check> ok|FAILED(<exit>)|skipped <seconds>s". Exit 2, before the first check: an area of IT lacks a tool the gate does not fetch.
set -uo pipefail

cd "${1:-.}" || exit 2
IT="${IT:-}"
GREP="${GREP:-}"
STOP="${STOP:-0}"
out=".out/lander"
mkdir -p "$out"
summary="$out/gate.txt"
: >"$summary"
failed=0

# The area tfprovider runs the pinned Terraform CLI, and the gate fetches nothing: a checkout without it is told so here and not when
# the area runs, after every check before it. The file is the one the area looks for (test/integration/tfprovider/main_test.go).
terraform_cli() {
  local area pin cli
  for area in $IT; do
    case "$area" in
      */tfprovider | */tfprovider/ | */tfprovider/... | */test/integration/...) ;;
      *) continue ;;
    esac
    pin="$(sed -n 's/^TERRAFORM_VERSION=//p' tools/versions.env)"
    cli="${TF_ACC_TERRAFORM_PATH:-$PWD/.bin/terraform-$pin}"
    if [ -f "$cli" ] && [ -x "$cli" ]; then return 0; fi
    echo "the area tfprovider needs the Terraform CLI $cli, which is not an executable file: run make terraform, or copy it from another worktree's .bin"
    return 1
  done
}

if ! missing="$(terraform_cli)"; then
  echo "$missing" | tee -a "$summary" >&2
  exit 2
fi

check() {
  local name="$1" start rc result
  shift
  if [ "$failed" -ne 0 ] && [ "$STOP" = 1 ]; then
    echo "$name skipped 0s" | tee -a "$summary"
    return 0
  fi
  start=$(date +%s)
  "$@" >"$out/$name.log" 2>&1
  rc=$?
  if [ "$rc" -eq 0 ]; then result=ok; else result="FAILED($rc)"; failed=1; fi
  echo "$name $result $(($(date +%s) - start))s" | tee -a "$summary"
  return "$rc"
}

# renders is check for a pass of the renders. A seed that is refused because the instance holds an older seed's data leaves a file in the
# instance's state folder (web/e2e/renders/older-seed.ts): the instance's data ends and the pass runs once more, each with its line in
# the summary; the first pass's log is <name>-older-seed.log. Instance 1, the main checkout's, keeps its data, and its failure stays.
renders() {
  local name="$1" before="$failed" state
  check "$@" && return
  # shellcheck source=deploy/ui-dev/instance.sh
  state="$(. deploy/ui-dev/instance.sh && ui_instance "$PWD" >&2 && [ "$UI_INSTANCE" != 1 ] && echo "$UI_STATE")" || return
  [ -e "$state/renders-older-seed" ] || return
  mv "$out/$name.log" "$out/$name-older-seed.log"
  failed="$before"
  check "$name-purge" make ui-dev-down PURGE=1 || return
  check "$@"
}

skip() {
  echo "$1 skipped 0s ($2)" | tee -a "$summary"
}

check build make build
check web-ci make web-ci
check generate-check make generate-check
check lint make lint
check cyclo make cyclo
check versions-check make versions-check
check coverage-check go run ./internal/tools/coverage -check
check coverage-links go run ./internal/tools/coverage -links
# The pipeline's 3 workers (its 10 GiB), not the machine's 19: the spec files of a worker share its modules (isolate: false), so a test
# that changes a shared fixture fails a later file only where the same files meet in one worker (chain 35, 2026-12-19).
check web-test env WEB_TEST_MEMORY=10Gi make web-test
check web-lint make web-lint
check web-i18n-check make web-i18n-check
check ui-layout-test make ui-layout-test
check ui-states make ui-states
check test make test
check chart-test make chart-test
if [ -n "$IT" ]; then
  # IT is a list of packages and flags: split on spaces on purpose.
  # shellcheck disable=SC2086
  check integration test/integration/run.sh $IT
else
  skip integration "no IT"
fi
# The renders run on the checkout's instance as it stands, without a fresh seed unless an older seed's data refuses this one (renders,
# above): the seed seeds a cleanup rule again when a reused instance's schedule ran it (web/e2e/renders/cleanup.ts), and cleanup-tab and
# upstream-registries rendered and compared clean on a reused instance and on one whose runs were moved to the day before (2026-12-16).
# A fresh seed cost about four minutes of a render pass.
if [ -n "$GREP" ]; then
  renders renders-en make ui-renders GREP="$GREP"
  renders renders-de env UI_RENDERS_LOCALE=de make ui-renders GREP="$GREP"
else
  # The screens and docs shots the change from origin/main shows, with one line per reason why, in .out/lander/selection.
  selection="$out/selection"
  rm -rf "$selection"
  check render-selection node web/scripts/render-selection.mjs --out "$selection"
  if [ -f "$selection/selection.txt" ]; then sed 's/^/  /' "$selection/selection.txt"; fi
  for lang in en de; do
    grep_lang="$(cat "$selection/grep-$lang.txt" 2>/dev/null || true)"
    if [ ! -f "$selection/grep-$lang.txt" ]; then
      skip "renders-$lang" "no selection"
    elif [ -z "$grep_lang" ]; then
      skip "renders-$lang" "the change shows no screen in this language"
    elif [ "$lang" = de ]; then
      renders renders-de env UI_RENDERS_LOCALE=de make ui-renders GREP="$grep_lang"
    else
      renders renders-en env UI_RENDERS_SHOTS=0 make ui-renders GREP="$grep_lang"
    fi
  done
fi

echo "logs: $out/<check>.log; summary: $summary"
exit "$failed"
