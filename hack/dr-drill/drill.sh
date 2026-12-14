#!/usr/bin/env bash
# Runs the cross-site drill once (ha-and-helm.md R-HA-026) on the sites up.sh built, and writes its record to
# .dev/dr-drill/run-<time>/: the publish loop's lines, the lag state site b's database held at the cut, the timings of the failover
# steps, the check of every acknowledged package at the recovery site and report.json.
#
#   1. The forwarder (the DNS name of server.base_url) points at site a; the publish loop runs through it for DR_LOAD_SECONDS
#      (default 60).
#   2. The cut: site a's node is killed (docker kill): its database, its object store and its replicas are gone at once.
#   3. Site b's database states the lag at the cut: the last replayed transaction, and for every package whether its tarball has
#      a present copy on the connection site-b.
#   4. Failover as R-HA-026 says: promote the replica cluster; move the name (the forwarder's target); run post-restore with
#      --restored-to <last replayed transaction> while every role is at zero (the chart's hook Job, with the migration Job before
#      it); scale the roles up. The publish loop keeps running and reaches site b once it serves.
#   5. Every package acknowledged before the cut and every package site b's database holds is asked for at site b (document and
#      tarball), and npm installs a sample.
#
#   hack/dr-drill/drill.sh
set -euo pipefail
# shellcheck source=hack/dr-drill/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
R="$DR_STATE/run-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$R"
CA="$DR_STATE/ca.crt"
TOKEN="$DR_STATE/admin-token"
BASE="https://localhost:$DR_PORT/api/npm/dr/npm-local"
mapfile -t COMMON < "$DR_STATE/common-values.args"
CHART="$REPO_ROOT/deploy/helm/quader"
declare -A T

stamp() { T[$1]="$(now_ms)"; log "$1"; }

echo "127.0.0.1:$(edge_port a)" > "$R/target"
python3 "$DRILL_DIR/drill.py" forward --listen "$DR_PORT" --target-file "$R/target" &
FWD=$!
PUB=""
trap 'touch "$R/stop"; kill $FWD ${PUB:-} 2>/dev/null || true' EXIT
sleep 1
python3 "$DRILL_DIR/drill.py" publish --base "$BASE" --token-file "$TOKEN" --ca "$CA" --out "$R/publish.jsonl" --stop-file "$R/stop" &
PUB=$!
log "publishing for ${DR_LOAD_SECONDS:-60} s"
sleep "${DR_LOAD_SECONDS:-60}"

# ── the cut ──────────────────────────────────────────────────────────────────
# kill: the order is given; cut: the node is gone. An acknowledgement before the cut is one the client got, and the RTO counts from
# the kill.
stamp kill
docker kill "$SITE_A-control-plane" >/dev/null
stamp cut

# ── what site b's database holds at the cut ──────────────────────────────────
PG="$(kb get cluster quader-db -o jsonpath='{.status.currentPrimary}')"
psql_b() { kb exec "$PG" -c postgres -- psql -U postgres -d quader -v ON_ERROR_STOP=1 -At "$@"; }
sleep 2   # the WAL that reached site b before the cut is replayed
psql_b -c "SELECT (extract(epoch FROM pg_last_xact_replay_timestamp()) * 1000)::bigint" > "$R/last-replay-ms"
RESTORED_TO="$(psql_b -c "SELECT to_char(pg_last_xact_replay_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS.US\"Z\"')")"
psql_b -F $'\t' -c "
  SELECT split_part(i.path, '/', 1), coalesce(bool_or(c.connection_id = 'site-b' AND c.state = 'present'), false)
    FROM quader.items i JOIN quader.repositories r ON r.id = i.repo_id LEFT JOIN quader.blob_copies c ON c.sha256 = i.blob_sha256
   WHERE r.key = 'npm-local' AND i.path LIKE '%.tgz' GROUP BY 1" > "$R/lag-state.tsv"
log "site b replayed to $RESTORED_TO; $(wc -l < "$R/lag-state.tsv" | tr -d ' ') packages in its database"

# ── failover ─────────────────────────────────────────────────────────────────
kb patch cluster quader-db --type merge -p '{"spec":{"replica":{"enabled":false}}}' >/dev/null
until [ "$(psql_b -c 'SELECT pg_is_in_recovery()' 2>/dev/null)" = f ]; do sleep 0.5; done
stamp promoted
echo "127.0.0.1:$(edge_port b)" > "$R/target"
stamp moved
helm --kube-context "kind-$SITE_B" upgrade quader "$CHART" -n "$NS" "${COMMON[@]}" -f "$DR_STATE/values-b.yaml" \
  --set postRestore.hold=true --set api.replicaCount=0 --set packages.replicaCount=0 --set worker.replicaCount=0 \
  --set postRestore.enabled=true --set-string postRestore.restoredTo="$RESTORED_TO" --wait --timeout 20m > "$R/post-restore.log" 2>&1 \
  || { tail -20 "$R/post-restore.log" >&2; die "the post-restore upgrade failed"; }
stamp post_restored
kb logs "job/$(kb get jobs -l app.kubernetes.io/component=post-restore -o jsonpath='{.items[0].metadata.name}')" > "$R/post-restore-job.log" 2>&1 || true
helm --kube-context "kind-$SITE_B" upgrade quader "$CHART" -n "$NS" "${COMMON[@]}" -f "$DR_STATE/values-b.yaml" --wait --timeout 20m \
  > "$R/scale-up.log" 2>&1 || { tail -20 "$R/scale-up.log" >&2; die "the scale-up failed"; }
stamp scaled_up
# The first package acknowledged before the cut that site b serves through the moved name.
FIRST="$(head -1 "$R/publish.jsonl" | jq -r .name)"
until [ "$(curl -s -o /dev/null -w '%{http_code}' --cacert "$CA" -H "@$DR_STATE/auth-header" "$BASE/$FIRST/-/$FIRST-1.0.0.tgz")" = 200 ]; do sleep 0.5; done
stamp served
log "publishing at site b for 20 s more"
sleep 20
touch "$R/stop"
wait "$PUB" || true
PUB=""

# ── the check ────────────────────────────────────────────────────────────────
python3 "$DRILL_DIR/drill.py" check --base "$BASE" --token-file "$TOKEN" --ca "$CA" --acks "$R/publish.jsonl" --before-ms "${T[cut]}" --lag "$R/lag-state.tsv" --out "$R/check.json"
{
  printf '{'
  for k in "${!T[@]}"; do printf '"%s": %s, ' "$k" "${T[$k]}"; done
  printf '"last_replay": %s}\n' "$(cat "$R/last-replay-ms")"
} > "$R/timings.json"
# npm itself: the oldest package and one in the lag window, if there is one, with the client's own answer.
umask 077
printf '//localhost:%s/api/npm/dr/npm-local/:_authToken=%s\n' "$DR_PORT" "$(cat "$TOKEN")" > "$R/npmrc"
npm_install() {
  local dir="$R/npm-$1"
  mkdir -p "$dir"
  # a project of its own, or npm walks up to the checkout's package.json and installs there
  printf '{"name": "drill-install", "private": true}\n' > "$dir/package.json"
  ( cd "$dir" && NODE_EXTRA_CA_CERTS="$CA" npm install --no-audit --no-fund --fetch-retries=0 --userconfig "$R/npmrc" \
      --registry "$BASE/" "$1@1.0.0" ) > "$R/npm-$1.log" 2>&1 && echo "$1 ok" || echo "$1 failed: $(grep -m1 -E 'npm (error|ERR!) (code|[0-9]{3})' "$R/npm-$1.log" || tail -1 "$R/npm-$1.log")"
}
{
  npm_install "$FIRST"
  LAGGED="$(jq -r '[.[] | select(.tarball == 503)][0].name // empty' "$R/check.json")"
  [ -z "$LAGGED" ] || npm_install "$LAGGED"
} > "$R/npm.txt"
python3 "$DRILL_DIR/drill.py" report --run "$R" > "$R/report.json"
cat "$R/report.json"
log "the run's record: $R"
