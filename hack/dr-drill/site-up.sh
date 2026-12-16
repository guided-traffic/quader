#!/usr/bin/env bash
# Brings up one site of the drill (a or b): a single-node kind cluster with the dev profile's dependency stack from deploy/dev's
# manifests and pins, slimmed to fit two sites on one machine beside other work: HAProxy Ingress, cert-manager with the dev CA,
# the internal-secrets-operator, CloudNativePG with one instance, the Valkey operator (two Valkey and three Sentinels on the one
# node), SeaweedFS; no test IdP. Site b gets no PostgreSQL of its own here: up.sh makes its cluster a replica of site a's.
#
#   hack/dr-drill/site-up.sh a|b
set -euo pipefail
# shellcheck source=hack/dr-drill/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"
site "${1:?site a or b}"
START="$(date +%s)"

if grep -qx "$CLUSTER" < <(kind get clusters 2>/dev/null); then
  log "kind cluster $CLUSTER exists, reusing it"
else
  log "creating the kind cluster $CLUSTER (one node)"
  kind create cluster --name "$CLUSTER" --config "$DRILL_DIR/kind-site.yaml" --image "$DEV_KIND_NODE_IMAGE" --wait 180s \
    > "$LOGS/kind.log" 2>&1 || { tail -20 "$LOGS/kind.log" >&2; die "kind create cluster failed"; }
fi
log "loading $IMAGE"
kind load docker-image "$IMAGE" --name "$CLUSTER" > "$LOGS/image-load.log" 2>&1 || { tail -5 "$LOGS/image-load.log" >&2; die "kind load failed"; }

k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >/dev/null
k label namespace "$NS" --overwrite pod-security.kubernetes.io/enforce=restricted >/dev/null

# The edge (deploy/dev/up.sh task_haproxy), its two replicas on the one node.
ref="${DEV_HAPROXY_INGRESS_IMAGE#quay.io/}"
helm --kube-context "$CTX" upgrade --install haproxy-ingress "$(haproxy_chart_tgz)" -n ingress-controller --create-namespace \
  -f "$DEV_DIR/haproxy-values.yaml" \
  --set controller.image.registry=quay.io --set controller.image.repository="${ref%%:*}" --set controller.image.tag="${ref#*:}" \
  --set-string controller.extraArgs.default-ssl-certificate="$NS/quader-edge-tls" > "$LOGS/haproxy.log" 2>&1 &
EDGE_PID=$!

# cert-manager and the dev PKI (task_pki). The object store's certificate also names the Service the other site reaches it by.
digest_of() { printf '%s\n' "${1##*@}"; }
helm --kube-context "$CTX" upgrade --install cert-manager \
  "$(chart_tgz https://charts.jetstack.io cert-manager "$DEV_CERT_MANAGER_CHART_VERSION")" -n cert-manager --create-namespace --set crds.enabled=true \
  --set image.digest="$(digest_of "$DEV_CERT_MANAGER_CONTROLLER_IMAGE")" --set webhook.image.digest="$(digest_of "$DEV_CERT_MANAGER_WEBHOOK_IMAGE")" \
  --set cainjector.image.digest="$(digest_of "$DEV_CERT_MANAGER_CAINJECTOR_IMAGE")" \
  --set startupapicheck.image.digest="$(digest_of "$DEV_CERT_MANAGER_STARTUPAPICHECK_IMAGE")" --wait --timeout 5m > "$LOGS/pki.log" 2>&1
render "$DEV_DIR/pki.yaml" | kn apply -l quader-dev/pki=root -f - >/dev/null
kn wait --for=condition=Ready certificate/quader-dev-ca issuer/quader-dev-ca --timeout=3m >/dev/null
render "$DEV_DIR/pki.yaml" \
  | yq "(select(.kind == \"Certificate\" and .metadata.name == \"quader-s3-tls\") | .spec.dnsNames) += [\"site-$SITE-s3.$NS.svc\"]" \
  | kn apply -f - >/dev/null
kn wait --for=condition=Ready certificate/quader-edge-tls certificate/quader-s3-tls --timeout=3m >/dev/null
log "PKI ready ($(elapsed "$START"))"

# The generated Secrets (task_secrets).
helm --kube-context "$CTX" upgrade --install internal-secrets-operator \
  "$(chart_tgz https://guided-traffic.github.io/internal-secrets-operator internal-secrets-operator "$DEV_ISO_CHART_VERSION")" \
  -n internal-secrets-operator-system --create-namespace --set image.tag="${DEV_ISO_IMAGE#*:}" \
  --set resources.limits.memory=512Mi --set resources.requests.memory=128Mi --wait --timeout 5m > "$LOGS/secrets.log" 2>&1
kn apply -f "$DEV_DIR/secrets.yaml" >/dev/null
wait_secret_fields 120 quader-valkey-auth:password quader-s3:secret-access-key quader-encryption-keys:dev.key
# values-dev.yaml's test IdP stays configured (its discovery fails and is retried, R-AUTH-004); its client secret is generated and
# the CA it trusts is the dev CA, so the release's pods find the two Secrets they mount.
kn apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Secret
metadata:
  name: quader-keycloak
  annotations:
    iso.gtrfc.com/autogenerate: client-secret
    iso.gtrfc.com/length: "32"
type: Opaque
YAML
kn get secret quader-dev-ca -o json | jq '{apiVersion, kind, type: "Opaque", metadata: {name: "quader-keycloak-tls"}, data: {"ca.crt": .data["ca.crt"]}}' \
  | kn apply -f - >/dev/null
wait_secret_fields 120 quader-keycloak:client-secret

# CloudNativePG (task_postgres); site a's cluster with one instance. Site b's Cluster is the replica up.sh applies.
helm --kube-context "$CTX" upgrade --install cnpg "$(cnpg_chart_tgz)" -n cnpg-system --create-namespace \
  --set image.repository="${DEV_CNPG_OPERATOR_IMAGE%%:*}" --set image.tag="${DEV_CNPG_OPERATOR_IMAGE#*:}" --wait --timeout 5m > "$LOGS/cnpg.log" 2>&1
until [ -n "$(k -n cnpg-system get endpointslices -l kubernetes.io/service-name=cnpg-webhook-service \
    -o jsonpath='{range .items[*].endpoints[?(@.conditions.ready==true)]}{.addresses[0]}{end}' 2>/dev/null)" ]; do sleep 2; done
if [ "$SITE" = a ]; then
  until render "$DEV_DIR/postgres.yaml" | yq '.spec.instances = 1 | del(.spec.synchronous) | del(.spec.postgresql.synchronous)' \
      | kn apply -f - 2>"$LOGS/postgres-apply.err" >/dev/null; do
    grep -q 'failed calling webhook' "$LOGS/postgres-apply.err" || { cat "$LOGS/postgres-apply.err" >&2; exit 1; }
    sleep 3
  done
fi

# Valkey with Sentinel (task_vko, task_valkey), the zone anti-affinity dropped for the one node.
helm --kube-context "$CTX" upgrade --install valkey-operator \
  "$(chart_tgz https://guided-traffic.github.io/valkey-operator/ valkey-operator "$DEV_VALKEY_OPERATOR_CHART_VERSION")" \
  -n valkey-operator-system --create-namespace --set image.digest="$(digest_of "$DEV_VALKEY_OPERATOR_IMAGE")" --wait --timeout 5m > "$LOGS/vko.log" 2>&1
render "$DEV_DIR/valkey.yaml" | yq 'del(select(.kind == "Valkey") | .spec.antiAffinity)' | kn apply -f - >/dev/null

# SeaweedFS (task_s3), and the NodePort the other site's connection reaches it on.
kn delete job quader-s3-buckets --ignore-not-found >/dev/null
render "$DEV_DIR/s3.yaml" | kn apply -f - >/dev/null
kn apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Service
metadata:
  name: quader-s3-site
spec:
  type: NodePort
  selector:
    app.kubernetes.io/name: quader-s3
  ports:
    - {name: s3, port: 9000, targetPort: s3, nodePort: 30900}
YAML

kn rollout status deployment/quader-s3 --timeout=5m >/dev/null
kn wait --for=condition=Complete job/quader-s3-buckets --timeout=5m >/dev/null
until kn get statefulset quader-valkey quader-valkey-sentinel >/dev/null 2>&1; do sleep 1; done
sts_wait_ready quader-valkey 2 300
sts_wait_ready quader-valkey-sentinel 3 300
if [ "$SITE" = a ]; then
  kn wait --for=condition=Ready cluster/quader-db --timeout=10m >/dev/null
fi
wait "$EDGE_PID" || { tail -20 "$LOGS/haproxy.log" >&2; die "the edge did not install"; }
log "site $SITE ($CLUSTER) dependencies up in $(elapsed "$START"); edge on localhost:$(edge_port "$SITE"), node $(node_ip "$SITE")"
