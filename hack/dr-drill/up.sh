#!/usr/bin/env bash
# Builds the drill's two sites (ha-and-helm.md R-HA-026) and leaves them as the topology says before a disaster:
#
#   site a (quader-dr-a)  the primary site: PostgreSQL quader-db, SeaweedFS, Valkey, the quader release serving, with two
#                         object-store connections: `default` (its own SeaweedFS) and `site-b` (site b's SeaweedFS, which
#                         Quader's reconciliation fills, R-STOR-056, Q-HA-392)
#   site b (quader-dr-b)  the recovery site: a CloudNativePG replica cluster quader-db streaming from site a's primary, its own
#                         SeaweedFS and Valkey, and the quader release installed with every role at 0 (postRestore.hold), no
#                         migration Job, the same encryption key, and its own connection `site-b` alone (Q-HA-561)
#
# Site b reaches site a's PostgreSQL (NodePort 30432), site a reaches site b's SeaweedFS (NodePort 30900), each on the node's address
# in the Docker network kind; the selectorless Service site-b-s3 gives site b's object store a name its certificate carries. The
# administrator token of the drill is written to .dev/dr-drill/admin-token (mode 600) and never printed.
#
#   hack/dr-drill/up.sh
set -euo pipefail
# shellcheck source=hack/dr-drill/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
START="$(date +%s)"

"$DRILL_DIR/site-up.sh" a
"$DRILL_DIR/site-up.sh" b
A_IP="$(node_ip a)"
B_IP="$(node_ip b)"

# ── site a's primary on a NodePort; the secrets site b needs ─────────────────
ka apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Service
metadata:
  name: quader-db-site
spec:
  type: NodePort
  selector:
    cnpg.io/cluster: quader-db
    cnpg.io/instanceRole: primary
  ports:
    - {name: postgres, port: 5432, targetPort: 5432, nodePort: 30432}
YAML
copy_secret "$SITE_A" "$SITE_B" quader-db-replication site-a-replication tls.crt tls.key
copy_secret "$SITE_A" "$SITE_B" quader-db-ca site-a-db-ca ca.crt
copy_secret "$SITE_A" "$SITE_B" quader-db-app quader-db-app
copy_secret "$SITE_A" "$SITE_B" quader-encryption-keys quader-encryption-keys dev.key
copy_secret "$SITE_B" "$SITE_A" quader-s3 site-b-s3 access-key-id secret-access-key
copy_secret "$SITE_B" "$SITE_A" quader-dev-ca site-b-s3-ca ca.crt

# s3_alias KUBECTL NAME IP points the selectorless Service NAME of a site at the other site's SeaweedFS NodePort.
s3_alias() {
  "$1" apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Service
metadata:
  name: $2
spec:
  ports:
    - {name: s3, port: 9000, targetPort: 30900}
---
apiVersion: discovery.k8s.io/v1
kind: EndpointSlice
metadata:
  name: $2-1
  labels:
    kubernetes.io/service-name: $2
addressType: IPv4
ports:
  - {name: s3, port: 30900, protocol: TCP}
endpoints:
  - addresses: ["$3"]
YAML
}
s3_alias ka site-b-s3 "$B_IP"

# ── site b's replica cluster ─────────────────────────────────────────────────
site b
render "$DEV_DIR/postgres.yaml" | yq "
  .spec.instances = 1 | del(.spec.postgresql.synchronous) | del(.spec.bootstrap.initdb) |
  .spec.bootstrap.pg_basebackup = {\"source\": \"site-a\", \"database\": \"quader\", \"owner\": \"quader\", \"secret\": {\"name\": \"quader-db-app\"}} |
  .spec.replica = {\"enabled\": true, \"source\": \"site-a\"} |
  .spec.externalClusters = [{\"name\": \"site-a\",
    \"connectionParameters\": {\"host\": \"$A_IP\", \"port\": \"30432\", \"user\": \"streaming_replica\", \"dbname\": \"postgres\", \"sslmode\": \"verify-ca\"},
    \"sslKey\": {\"name\": \"site-a-replication\", \"key\": \"tls.key\"},
    \"sslCert\": {\"name\": \"site-a-replication\", \"key\": \"tls.crt\"},
    \"sslRootCert\": {\"name\": \"site-a-db-ca\", \"key\": \"ca.crt\"}}]" | kb apply -f - >/dev/null
log "waiting for site b's replica cluster"
kb wait --for=condition=Ready cluster/quader-db --timeout=10m >/dev/null

# ── the releases ─────────────────────────────────────────────────────────────
# site_values a|b writes the site's values: the base URL of the forwarder and the connections. Site a lists its own store and
# site b's; site b lists its own alone: the lost site's connection is left out (detached, storage.md R-STOR-051) until that site is
# back, so that post-restore's storage verify does not spend its attempts on a store that cannot answer (Q-HA-561).
site_values() {
  local file="$DR_STATE/values-$1.yaml"
  if [ "$1" = a ]; then
    cat > "$file" <<YAML
config:
  server:
    base_url: https://localhost:$DR_PORT
  storage:
    connections:
      - {id: default, bucket: quader-blobs, region: us-east-1, endpoint: "https://quader-s3.$NS.svc:9000", force_path_style: true, credentials_source: static}
      - {id: site-b, bucket: quader-blobs, region: us-east-1, endpoint: "https://site-b-s3.$NS.svc:9000", force_path_style: true, credentials_source: static}
secrets:
  storageConnections:
    - {connectionId: default, existingSecret: quader-s3, ca: {existingSecret: quader-s3-tls, key: ca.crt}}
    - {connectionId: site-b, existingSecret: site-b-s3, ca: {existingSecret: site-b-s3-ca, key: ca.crt}}
YAML
  else
    cat > "$file" <<YAML
config:
  server:
    base_url: https://localhost:$DR_PORT
  storage:
    connections:
      - {id: site-b, bucket: quader-blobs, region: us-east-1, endpoint: "https://quader-s3.$NS.svc:9000", force_path_style: true, credentials_source: static}
secrets:
  storageConnections:
    - {connectionId: site-b, existingSecret: quader-s3, ca: {existingSecret: quader-s3-tls, key: ca.crt}}
YAML
  fi
  printf '%s\n' "$file"
}
CHART="$REPO_ROOT/deploy/helm/quader"
EDGE_PORT=8080   # release_values' base URL is replaced by the site's values
RELEASE_VALUES=()
image_values image "$IMAGE"
COMMON=(-f "$DEV_DIR/values-dev.yaml" -f "$DRILL_DIR/values-site.yaml" "${RELEASE_VALUES[@]}")
printf '%s\n' "${COMMON[@]}" > "$DR_STATE/common-values.args"

log "installing site a's release"
helm --kube-context "kind-$SITE_A" upgrade --install quader "$CHART" -n "$NS" "${COMMON[@]}" -f "$(site_values a)" --wait --timeout 10m \
  > "$DR_STATE/logs-a/release.log" 2>&1 || { tail -20 "$DR_STATE/logs-a/release.log" >&2; die "site a's release failed"; }

# Site b's release: every role at zero under the hold of R-HA-025 step 1, the backup suspended, and no migration Job, which would
# write to a database that is a replica (Q-HA-560).
HOLD=(--set postRestore.hold=true --set api.replicaCount=0 --set packages.replicaCount=0 --set worker.replicaCount=0 --set migrations.mode=disabled)
printf '%s\n' "${HOLD[@]}" > "$DR_STATE/hold-values.args"
log "installing site b's release at zero"
helm --kube-context "kind-$SITE_B" upgrade --install quader "$CHART" -n "$NS" "${COMMON[@]}" -f "$(site_values b)" "${HOLD[@]}" --timeout 10m \
  > "$DR_STATE/logs-b/release.log" 2>&1 || { tail -20 "$DR_STATE/logs-b/release.log" >&2; die "site b's release failed"; }

# ── the drill's administrator, project and repository on site a ──────────────
site a
admin() { ka exec -i deploy/quader-worker -- quader admin "$@"; }
admin service-account create drill-admin --description "cross-site drill" --admin >/dev/null 2>&1 || true
umask 077
printf '{"inherit":true,"admin":true}' | admin token create --service-account drill-admin --replace --ttl 24h --scope-file /dev/stdin \
  2>/dev/null > "$DR_STATE/admin-token"
printf 'Authorization: Bearer %s\n' "$(cat "$DR_STATE/admin-token")" > "$DR_STATE/auth-header"
cat <(kubectl --context "kind-$SITE_A" -n "$NS" get secret quader-dev-ca -o jsonpath='{.data.ca\.crt}' | base64 -d) \
    <(kubectl --context "kind-$SITE_B" -n "$NS" get secret quader-dev-ca -o jsonpath='{.data.ca\.crt}' | base64 -d) > "$DR_STATE/ca.crt"
# The project dr and its local npm repository npm-local, asked of site a's edge directly (the forwarder is the drill's).
api() {
  curl -sS --cacert "$DR_STATE/ca.crt" -H "@$DR_STATE/auth-header" -H 'Content-Type: application/json' \
    -o /dev/null -w '%{http_code}' -X POST "https://localhost:$(edge_port a)$1" -d "$2"
}
# The administrator binding reaches every replica within R-AUTHZ-028's bound: until then the answer is 403.
until code="$(api /api/v1/projects '{"key":"dr","displayName":"Cross-site drill"}')"; [ "$code" = 201 ] || [ "$code" = 409 ]; do
  [ $(( $(date +%s) - START )) -lt 3600 ] || die "create the project dr: $code"
  sleep 1
done
until code="$(api /api/v1/projects/dr/repositories '{"key":"npm-local","class":"local","format":"npm"}')"; [ "$code" = 201 ] || [ "$code" = 409 ]; do
  [ $(( $(date +%s) - START )) -lt 3600 ] || die "create the repository npm-local: $code"
  sleep 1
done
log "site a's edge: localhost:$(edge_port a); site b's edge: localhost:$(edge_port b); up in $(elapsed "$START")"
