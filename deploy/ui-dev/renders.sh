#!/usr/bin/env bash
# make ui-renders: every screen of the web UI as pictures, as the three kinds of user, in both colour schemes and at
# three widths, into .out/ui-renders with the contact sheet index.html (docs/developer/web-ui.md#renders-of-every-screen).
#
# Starts what is not running and stops again only what it started: the services of the UI development profile
# (up.sh, always: it is idempotent), quader with the profile's sign-in provider (serve.sh), the profile's Bastion (bastion.sh; UI_BASTION=0
# starts none) and the Angular dev server.
# The seed and the pictures are web/e2e/playwright.renders.config.ts; arguments go to Playwright (--grep <screen>).
# Locally, and in the job ui-layout of Test and Release on every push (Q-ARCH-510), where the profile is the job's own.
# Instances 2 to 8 render against an instance of their own (deploy/ui-dev/instance.sh): its containers, its quader and sign-in
# provider, its dev server, its database for the seed; a worktree claims a free one when UI_INSTANCE is unset, instance 1 is the
# main checkout's.
# UI_RENDERS_LOCALE=de renders the screens marked `de` against the dev server's German build (Q-UI-1048), UI_RENDERS_ENGINE=firefox or
# webkit renders in that engine (Q-UI-1049), UI_RENDERS_THEME=cold sets the installation's theme to Cold for the pass (R-UI-293; the
# default is Warm, the factory theme); each into a folder of its own (.out/ui-renders-de, -firefox, -webkit-de, -cold).
# UI_RENDERS_SHARD=i/n (make ui-renders SHARD=i/n) renders the i-th of n parts of the screens, as the legs of the job ui-layout do
# (Q-ARCH-1071): every n-th pair of screen and kind of user (web/e2e/renders/paths.ts). A part leaves the fixtures of the layout checks
# out, which the job ui-layout-fixtures runs once for all parts (make ui-layout-test), and keeps the pictures of the other parts. A
# pass's contact sheet reports only what that pass rendered (web/e2e/renders/sheet.ts, Q-UI-2157).
# A grep chosen by hand (--grep, in English) compares the docs shots the change reaches besides its screens; UI_RENDERS_SHOTS=0 does not.
# A pass whose own quader asked a host outside this machine fails once its screens are rendered (Q-UI-2149, web/scripts/render-egress.mjs);
# that quader refuses every address but loopback, so the screen that asked fails at once (Q-UI-2381, web/e2e/renders/egress.ts).
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"
# shellcheck source=deploy/ui-dev/instance.sh
. deploy/ui-dev/instance.sh
ui_instance "$root"
mkdir -p .out
backend_log="$root/.out/ui-renders.backend.log"
web_log="$root/.out/ui-renders.web.log"

# The layout checks first, on their fixtures (seconds, no stack): a check that cannot find the defects it names judges nothing. In
# Chromium, the engine of the screens' renders; `make ui-layout-test` runs them in Firefox and WebKit too (Q-UI-1045).
# A run in another engine proves them in that engine. A part of the screens leaves them to the run of the whole or to
# `make ui-layout-test` (in CI the job ui-layout-fixtures).
engine="${UI_RENDERS_ENGINE:-chromium}"
locale="${UI_RENDERS_LOCALE:-en}"
case "$locale" in en | de) ;; *) echo "UI_RENDERS_LOCALE=$locale: en or de" >&2; exit 1 ;; esac
theme="${UI_RENDERS_THEME:-warm}"
case "$theme" in warm | cold) ;; *) echo "UI_RENDERS_THEME=$theme: warm or cold" >&2; exit 1 ;; esac
shard="${UI_RENDERS_SHARD:-}"
if [ -n "$shard" ] && ! [[ "$shard" =~ ^[1-9][0-9]*/[1-9][0-9]*$ && "${shard%/*}" -le "${shard#*/}" ]]; then
  echo "UI_RENDERS_SHARD=$shard: i/n with 1 <= i <= n, such as 2/5" >&2
  exit 1
fi
# UI_DOCS_SHOTS=1 (make docs-shots) takes the documentation's screenshots instead of the renders (R-UI-276): no layout checks, no
# picture of .out/ui-renders removed.
docs_shots="${UI_DOCS_SHOTS:-}"
if [ "$docs_shots" = 1 ] && [ "$locale" != en ]; then
  echo "make docs-shots takes the shots in English, the manual's language: unset UI_RENDERS_LOCALE" >&2
  exit 1
fi
if [ "$docs_shots" = 1 ] && [ "$theme" != warm ]; then
  echo "make docs-shots takes the shots in the factory theme, Warm: unset UI_RENDERS_THEME" >&2
  exit 1
fi
if [ -z "$shard" ] && [ "$docs_shots" != 1 ]; then
  (cd web && npx playwright test -c e2e/playwright.layout.config.ts --project "$engine")
fi

# A backend the run starts runs no scanner (Q-ARCH-1064): the screens' scanner replicas are rows the seed writes, and no render fetches
# the analyser's database. UI_SCANNERS=1 starts them for a walk that needs them. up.sh writes quader.yaml with the pass's choice, so the
# file a fresh instance has is the one of the quader this pass starts, not one with the scanners on (Q-ARCH-1516).
export UI_SCANNERS="${UI_SCANNERS:-0}"
deploy/ui-dev/up.sh

# Every screen and docs shot is of a quader without scanners (Q-ARCH-1064, Q-UI-2570): its files read "Malware unchecked", the dashboard
# "Degraded", and the malware settings name no updater. A quader of the instance that runs with its scanners (`make ui-dev-backend`
# starts them) scans the seed while the pass runs, so whether a picture or a snapshot shows the scan is a matter of when it was taken:
# such a quader is refused, by its scan listener or a scanner that answers. UI_SCANNERS=1 accepts it for a pass of the renders, never
# for the docs shots.
scanners_asked="$UI_SCANNERS"
if [ "$docs_shots" = 1 ] && [ "$scanners_asked" = 1 ]; then
  echo "make docs-shots takes the shots of a quader without scanners: unset UI_SCANNERS" >&2
  exit 1
fi
if [ "$scanners_asked" != 1 ] && curl -skf -o /dev/null "https://127.0.0.1:$UI_OPS_PORT/readyz"; then
  for port in "$UI_SCAN_PORT" "$UI_VULN_PORT" "$UI_CLAMAV_PORT"; do
    if (exec 3<> "/dev/tcp/127.0.0.1/$port") 2> /dev/null; then
      echo "ui-renders: the quader of instance $UI_INSTANCE runs with its scanners (port $port answers); the renders and the docs shots are of a quader without them. Stop it (Ctrl-C where make ui-dev-backend runs), and this pass starts one, or start it with UI_SCANNERS=0 make ui-dev-backend" >&2
      exit 1
    fi
  done
fi

started=()
# A failed pass keeps the log of the quader it started, which the next pass would overwrite: compressed, named by the pass's end in UTC,
# in .out/ui-renders-failed (outside .out/ui-renders, which a whole pass empties), the newest five kept. A request that waited is found in
# it by its `time` and `duration_ms`; on 2026-12-16 a render waited 15 s for calls and the log of that pass was gone by the next.
kept_logs="$root/.out/ui-renders-failed"
# shellcheck disable=SC2329 # invoked by the trap below
cleanup() {
  local rc=$? kept
  for pid in "${started[@]+"${started[@]}"}"; do kill -TERM "$pid" 2>/dev/null || true; done
  for pid in "${started[@]+"${started[@]}"}"; do wait "$pid" 2>/dev/null || true; done
  # After the stop, so that the kept log ends with the backend's shutdown.
  if [ "$rc" != 0 ] && [ "${UI_RENDERS_OWN_BACKEND:-}" = 1 ] && [ -s "$backend_log" ]; then
    mkdir -p "$kept_logs"
    kept="$kept_logs/backend-$(date -u +%Y%m%dT%H%M%SZ).log.gz"
    gzip -c "$backend_log" > "$kept"
    # The newest five; the names sort by time.
    find "$kept_logs" -name 'backend-*.log.gz' | sort -r | tail -n +6 | while IFS= read -r old; do rm -f "$old"; done
    echo "ui-renders: the pass failed; the log of its quader is kept in $kept ($(du -h "$kept" | cut -f1))" >&2
  fi
}
trap cleanup EXIT

wait_for() { # wait_for <what> <seconds> <url> <log> <pid>: until the URL answers; fails at once when the process ended
  local i
  for ((i = 0; i < $2; i++)); do
    curl -skf -o /dev/null "$3" && return 0
    if ! kill -0 "$5" 2>/dev/null; then
      echo "ui-renders: $1 ended before it answered at $3; the end of $4:" >&2
      tail -n 20 "$4" >&2
      return 1
    fi
    sleep 1
  done
  echo "ui-renders: $1 did not answer at $3 within $2 s (log: $4)" >&2
  return 1
}

# The dev server starts first and builds beside quader's build and the Bastion's: it needs only the instance's certificates (up.sh), and
# its proxy reaches quader per request. Started after them, its build of about a minute came on top of theirs in each leg of ui-layout.
web_pid=
if ! curl -skf -o /dev/null "https://localhost:$UI_WEB_PORT/ui/"; then
  # web.sh installs the packages again when the lock file is newer than the last install. Here that comes first: serve.sh and
  # bastion.sh, which start beside the dev server, build the documentation's and the Bastion's bundles from the same node_modules.
  if [ ! -f web/node_modules/.package-lock.json ] || [ web/package-lock.json -nt web/node_modules/.package-lock.json ]; then
    echo "ui-renders: web/package-lock.json is newer than web/node_modules; npm ci" >&2
    (cd web && npm ci)
  fi
  echo "ui-renders: starting the dev server in $locale (log: $web_log)"
  # web.sh execs the ng process itself, not npm around it, so that the TERM of cleanup reaches it. It builds once and does not watch: a
  # pass renders the tree as it was when the pass began. Watching, a change under web/src during the pass rebuilt the app and reloaded
  # every open page, and a walk's state was gone before its picture (the SCIM section closed again under the docs shot scim-settings).
  UI_LOCALE="$([ "$locale" = en ] || echo "$locale")" deploy/ui-dev/web.sh --watch=false > "$web_log" 2>&1 &
  web_pid=$!
  started+=("$web_pid")
fi

export UI_RENDERS_OWN_BACKEND=0
if ! curl -skf -o /dev/null "https://127.0.0.1:$UI_OPS_PORT/readyz"; then
  echo "ui-renders: starting quader and the sign-in provider (log: $backend_log)"
  # It reaches no host but this machine's (Q-UI-2381): a call no walk answers fails its screen at once as 502 egress_denied.
  UI_LOOPBACK_ONLY=1 deploy/ui-dev/serve.sh > "$backend_log" 2>&1 &
  started+=("$!")
  # Its log is read for requests to the internet once the screens are rendered (below), and the teardown leaves the image database to the
  # next backend with scanners, which fetches it at its start (teardown.ts).
  export UI_RENDERS_OWN_BACKEND=1
  wait_for quader 600 "https://127.0.0.1:$UI_OPS_PORT/readyz" "$backend_log" "$!"
fi

# The profile's Bastion (bastion.sh) beside quader, for the pages of its web interface (R-UI-230): registered at the instance, its
# interface and documentation on, its catalogue built from the seed. UI_BASTION=0 starts none, and the Bastion's screens fail.
bastion_log="$root/.out/ui-renders.bastion.log"
if [ "${UI_BASTION:-1}" != 0 ] && ! curl -skf -o /dev/null "https://127.0.0.1:$UI_BASTION_OPS_PORT/readyz"; then
  echo "ui-renders: starting the profile's Bastion (log: $bastion_log)"
  deploy/ui-dev/bastion.sh > "$bastion_log" 2>&1 &
  started+=("$!")
  wait_for "the Bastion" 600 "https://127.0.0.1:$UI_BASTION_OPS_PORT/readyz" "$bastion_log" "$!"
fi

if [ -n "$web_pid" ]; then
  wait_for "the dev server" 300 "https://localhost:$UI_WEB_PORT/ui/" "$web_log" "$web_pid"
fi
# The dev server builds one locale: one that runs already must serve the run's (its page's lang attribute).
served="$(curl -skf "https://localhost:$UI_WEB_PORT/ui/" | sed -n 's/.*<html lang="\([a-z-]*\)".*/\1/p' | head -n 1)"
if [ "$served" != "$locale" ]; then
  echo "ui-renders: the dev server on port $UI_WEB_PORT serves '$served', the run wants '$locale': stop it, and renders.sh starts one in $locale" >&2
  exit 1
fi

# The renders' edge, state and database are the instance's (web/e2e/renders/paths.ts, seed.ts).
export UI_RENDERS_EDGE="https://localhost:$UI_WEB_PORT" UI_RENDERS_STATE="$UI_STATE" UI_RENDERS_POSTGRES="$UI_PROJECT-postgres"
export UI_RENDERS_BASTION="https://localhost:$UI_BASTION_PORT"
# A grep chosen by hand (make ui-renders GREP=…) renders the screens it names; the docs shots the change from origin/main reaches
# (web/scripts/render-selection.mjs) are compared besides, their snapshots alone, a few seconds each (docs-shots.spec.ts with
# UI_DOCS_SHOTS=check): renders of the changed screens alone left the shots repository-images and setup-oci stale on 2026-12-13, and CI's
# layout legs found them after the push. UI_RENDERS_SHOTS=0 leaves them out (the lander's gate, whose derived grep holds them already),
# and so does a pass in another theme than Warm, the shots' (SHOT_THEME of web/e2e/renders/docs-shots.ts).
if [ "$#" -eq 2 ] && [ "$1" = --grep ] && [ -z "$shard" ] && [ "$docs_shots" != 1 ] && [ "$locale" = en ] && [ "$theme" = warm ] && [ "${UI_RENDERS_SHOTS:-1}" != 0 ]; then
  selection="$root/.out/ui-renders-selection"
  rm -rf "$selection"
  if node web/scripts/render-selection.mjs --out "$selection" > "$selection.log" 2>&1; then
    shots="$(cat "$selection/grep-shots.txt")"
    if [ -n "$shots" ]; then
      echo "ui-renders: the docs shots the change reaches are compared besides:$(sed -n 's/^  the docs shots: \([0-9]*\) checked.*/ \1/p' "$selection/selection.txt") (UI_RENDERS_SHOTS=0 leaves them out)"
      set -- --grep "$2|$shots"
      export UI_DOCS_SHOTS=check
    fi
  else
    echo "ui-renders: the docs shots the change reaches are not compared: the render selection failed (log: $selection.log)" >&2
  fi
fi
cd web
# Without arguments every screen is rendered into an empty folder; with --grep, and in a part, the other pictures stay, uncounted.
if [ "$#" -eq 0 ] && [ -z "$shard" ] && [ "$docs_shots" != 1 ]; then export UI_RENDERS_CLEAN=1; fi
status=0
npx playwright test -c e2e/playwright.renders.config.ts "$@" || status=$?
# No render reaches the internet (Q-UI-2149): every walk answers an upstream's calls in the browser, and a call it forgot went to the
# public registry and failed only when that was slow. The log of the quader this run started is read for a request to a host outside this
# machine; one fails the pass and names the call of the screen that asked it. A backend the run found running is not read.
if [ "${UI_RENDERS_OWN_BACKEND:-}" = 1 ]; then
  node scripts/render-egress.mjs "$backend_log" || status=1
fi
exit "$status"
