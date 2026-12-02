#!/usr/bin/env bash
# Brings up the local development profile (R-HA-051, E0.3) on a kind cluster named "quader":
# one control-plane and three worker nodes in three zones, HAProxy Ingress as the edge, cert-manager with a
# dev CA that issues every certificate, the internal-secrets-operator that generates every Secret,
# CloudNativePG with a two-instance PostgreSQL cluster, the Valkey operator with a replica and three
# Sentinels over TLS, SeaweedFS with its buckets over HTTPS, and the quader chart with the dev values.
# TLS on every connection: client -> edge, edge -> quader, quader -> PostgreSQL, Valkey, Sentinel, S3.
#
# Idempotent: a second run reuses the cluster, the Secrets and the certificates and re-applies
# the rest. Independent installs run in parallel; their logs are in .dev/logs/.
#
# Environment:
#   QUADER_SKIP_RELEASE=1  install the dependency stack only, not the quader release. Use it while
#                          the quader image does not serve yet, or to work on the dependencies.
#   QUADER_PROFILE=scatter the `scatter` e2e profile (E0.11): three api and three packages replicas and an edge that
#                          balances round robin per request with its keep-alive to the pods off
#                          (values-scatter.yaml: HAProxy Ingress annotations on quader's Ingress).
#                          Run up.sh again without it to switch back.
#   QUADER_PROFILE=vuln    the `vuln` e2e profile (R-VULN-029): the scatter profile with the scanning reading the test advisory
#                          source and the hosts of the test upstreams listed as public registries (values-vuln.yaml).
#                          Run up.sh again without it to switch back.
#   QUADER_PROFILE=bastion the `bastion` e2e profile (R-BAS-049): the main installation trusts the pod range as a proxy
#                          and lists the base URLs of the e2e Bastions (values-bastion.yaml, deploy/dev/bastion.sh).
#                          Run up.sh again without it to switch back.
#   QUADER_PROFILE=oci     the `oci` e2e profile (R-BAS-060): the scatter profile with the main installation's side of the one Bastion
#                          of the set oci, the pod range trusted as a proxy and that Bastion's base URL listed (values-scatter.yaml,
#                          values-bastion.yaml, deploy/dev/bastion.sh install oci). Run up.sh again without it to switch back.
#   QUADER_PROFILE=backup  the `backup` e2e profile (R-BAK-029): garbage collection with a grace period of 0s, so that the consistency
#                          scenario of the backup suite collects what it deletes at once (values-backup.yaml).
#                          Run up.sh again without it to switch back.
#   QUADER_PROFILE=edge    the `edge` e2e profile (R-HA-039, R-HA-038): Envoy Gateway (tools/versions.env DEV_ENVOY_*) with the platform Gateway `shared` in
#                          the namespace gateway-system (gateway.yaml), and the quader release with an HTTPRoute on it beside the Ingress, the
#                          BackendTLSPolicies and the spool and upload limit of a 6 GiB transfer (values-edge.yaml). The Gateway is installed for this
#                          profile only; it stays in the cluster when a later run uses another profile, which removes the HTTPRoute again.
#                          Run up.sh again without it to switch back.
#   QUADER_PROFILE=alerts  the `alerts` e2e profile (R-HA-045, R-OPS-045, R-OPS-046): kube-prometheus-stack in the namespace monitoring (the Prometheus
#                          operator, one Prometheus and kube-state-metrics; DEV_PROMETHEUS_*) and the quader release with the ServiceMonitor and the
#                          PrometheusRule rendered (values-alerts.yaml). Installed for this profile only; it stays in the cluster afterwards.
#   QUADER_PROFILE=drain   the `drain` e2e profile (R-HA-059, R-STOR-046, roadmap E5.9): the scatter profile with garbage collection without a grace
#                          period, so that the full collection run the drain test starts has blobs to delete and is still waiting for them to
#                          settle (storage.gc.delete_settle) when its worker is evicted (values-drain.yaml).
#                          Run up.sh again without it to switch back.
#   QUADER_POOLER=1        also install the transaction-mode poolers and point the chart at them
#                          (pooler.yaml, values-pooler.yaml, R-HA-058). The profile carries what the drain of a pooler instance
#                          needs (R-HA-059 rule 5: PodDisruptionBudgets, node spread, a grace period of 120 s, a pooled connection
#                          lifetime of 60 s + 15 s) and the role defaults that preflight reads on a pooled connection, which this
#                          script sets with ALTER ROLE quader IN DATABASE quader SET ... (statement_timeout 30s, lock_timeout 5s,
#                          idle_in_transaction_session_timeout 60s, client_connection_check_interval 1s, search_path quader: the
#                          configuration's defaults).
#   QUADER_PITR=1          also install the Barman Cloud plugin of CloudNativePG (tools/versions.env DEV_BARMAN_PLUGIN_*) and archive the WAL
#                          of quader-db to the bucket quader-pg-archive (pitr.yaml, R-HA-023); the point-in-time restore drill needs it
#                          (docs/developer/e2e.md#the-point-in-time-restore-drill). It is off by default: the plugin adds a Deployment and a
#                          sidecar container to both PostgreSQL pods. The setting is sticky for a cluster that exists: the plugin entry
#                          stays in the Cluster when a later run leaves the variable out, and down.sh removes it with the cluster.
#   QUADER_IMAGE=<ref>     the quader image to load into the cluster and run (default guidedtraffic/quader:<DEV_TAG>, `dev` in the
#                          main checkout and dev-<worktree> in a worktree, deploy/dev/dev-tag.sh;
#                          built by `make image`). It must be present in the local Docker.
#   QUADER_DEV_HTTP_PORT=n the host port of the edge, default 8080 (https://localhost:8080) in the main checkout and a free port
#                          kind picks (0) in a worktree (lib.sh, Q-HA-491). Set it when 8080 is taken; the chart's base_url
#                          follows. Fixed when the cluster is created.
#   QUADER_DEV_CLUSTER     the kind cluster, default `quader` in the main checkout and quader-<worktree> in a worktree, whose
#                          kubeconfig is then the worktree's .dev/kubeconfig (QUADER_DEV_KUBECONFIG sets another).
#   UPSTREAM_ACCOUNTS_FILE the file of the upstream registries' accounts (deploy/dev/upstream-accounts.sh): default the main
#                          checkout's .dev/credentials/upstream-registries.env, none in a git worktree. Its Docker Hub account
#                          becomes the Secret quader-upstream-docker-hub that upstream/docker-hub pulls with, and the nodes' own.
#   QUADER_HELM_EXTRA=...  extra arguments for the helm upgrade of the quader release. They may not set the image (refused: helm
#                          applies them before the image this script sets from QUADER_IMAGE); another image is QUADER_IMAGE.
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"

SKIP_RELEASE="${QUADER_SKIP_RELEASE:-0}"
POOLER="${QUADER_POOLER:-0}"
PITR="${QUADER_PITR:-0}"
PROFILE="${QUADER_PROFILE:-default}"
case "$PROFILE" in default|scatter|bastion|oci|vuln|backup|edge|alerts|drain) ;; *) die "QUADER_PROFILE must be default, scatter, bastion, oci, vuln, backup, edge, alerts or drain, not '$PROFILE'" ;; esac
IMAGE="${QUADER_IMAGE:-$DEV_IMAGE}"
refuse_image_extra QUADER_HELM_EXTRA
LOGS="$STATE_DIR/logs"
START="$(date +%s)"

check_tools
mkdir -p "$LOGS"

# ── 1. the kind cluster ──────────────────────────────────────────────────────
if kind get clusters 2>/dev/null | grep -qx "$CLUSTER"; then
  log "kind cluster '$CLUSTER' exists, reusing it"
else
  # Port 0 (a worktree's default, lib.sh) lets kind pick a free port; the port it took is read back below.
  if [ "$DEV_HTTP_PORT" != 0 ] && (exec 3<>"/dev/tcp/127.0.0.1/$DEV_HTTP_PORT") 2>/dev/null; then
    die "port $DEV_HTTP_PORT on localhost is in use; free it or set QUADER_DEV_HTTP_PORT=<other port> (base_url follows)"
  fi
  log "creating the kind cluster '$CLUSTER' (1 control-plane, 3 workers in 3 zones, edge on localhost:$([ "$DEV_HTTP_PORT" = 0 ] && echo "a free port" || echo "$DEV_HTTP_PORT"), kubeconfig ${KUBECONFIG:-the default})"
  sed "s|\${DEV_HTTP_PORT}|$DEV_HTTP_PORT|g" "$DEV_DIR/kind.yaml" \
    | kind create cluster --name "$CLUSTER" --config - --image "$DEV_KIND_NODE_IMAGE" --wait 180s \
    > "$LOGS/kind.log" 2>&1 || { tail -30 "$LOGS/kind.log" >&2; die "kind create cluster failed (log: $LOGS/kind.log)"; }
fi
# The host port the cluster was created with (kind.yaml), read back from the control-plane node.
EDGE_PORT="$(docker port "${CLUSTER}-control-plane" 30443/tcp 2>/dev/null | head -1 | sed 's/.*://' || true)"
EDGE_PORT="${EDGE_PORT:-$DEV_HTTP_PORT}"
k get nodes >/dev/null || die "the context $CTX does not answer"
# Pods scheduled while a worker is still NotReady would all land on the nodes that are up, and
# the host spreading of the dependencies would be decided by luck.
k wait --for=condition=Ready nodes --all --timeout=180s >/dev/null || die "the kind nodes did not become Ready"

# The accounts of the upstream registries (upstream-accounts.sh, Q-ARCH-1066, Q-ARCH-1067): the files of the main checkout's
# .dev/credentials/upstream-registries.env in $UPSTREAM_ACCOUNTS_DIR, none in a git worktree unless UPSTREAM_ACCOUNTS_FILE names a file,
# and none in CI, which has no such file. They are the second source of the nodes' Docker Hub account below and the source of the
# Secret quader-upstream-docker-hub of step 2.
"$DEV_DIR/upstream-accounts.sh" files "$UPSTREAM_ACCOUNTS_DIR" main | while IFS= read -r line; do log "$line"; done

# The nodes pull the profile's dependencies themselves (the operators' images are on Docker Hub), and without a credential those
# pulls count against Docker Hub's limit of the host's public address, which others on that address can use up: a leg then ends
# at "Deployment ... not ready" with ImagePullBackOff and "429 Too Many Requests" (Test and Release 45559612705, e2e (push)).
# The nodes' kubelets get one Docker Hub entry from the first of two sources (Q-ARCH-1068): the host's Docker where it is logged in to
# Docker Hub with a stored secret (CI's login step), else the account of the profile's file above, which a Mac needs, whose Docker keeps
# its secret in a credential store and none in the file. The entry goes from the program that builds it through a pipe into the node,
# never into a shell word or a file of the host. A node whose file holds it already keeps its kubelet running, so a second run (the
# profile switches of the e2e suite) restarts nothing; without a source an entry of an earlier run is removed. It lives in the nodes
# until dev-down.

# host_docker_hub prints the host Docker's stored Docker Hub entries as a Docker configuration; exit 3 without one.
host_docker_hub() {
  local cfg="${DOCKER_CONFIG:-$HOME/.docker}/config.json"
  [ -r "$cfg" ] || return 3
  python3 - "$cfg" <<'PY'
import json, sys
auths = json.load(open(sys.argv[1])).get("auths", {})
hub = {k: v for k, v in auths.items() if "index.docker.io" in k or k.rstrip("/").endswith("docker.io")}
hub = {k: v for k, v in hub.items() if isinstance(v, dict) and (v.get("auth") or v.get("identitytoken"))}
if not hub:
    sys.exit(3)
json.dump({"auths": hub}, sys.stdout)
PY
}
# node_docker_config <host|file> prints the nodes' Docker configuration from that source.
node_docker_config() {
  case "$1" in
    host) host_docker_hub ;;
    file) "$DEV_DIR/upstream-accounts.sh" dockerconfig "$UPSTREAM_ACCOUNTS_DIR" ;;
  esac
}
# sha256_stdin prints the SHA-256 of its input (sha256sum on Linux runners, shasum on macOS).
sha256_stdin() {
  if command -v sha256sum >/dev/null; then sha256sum | awk '{print $1}'
  else shasum -a 256 | awk '{print $1}'; fi
}
node_registry_credentials() {
  local source=none want="" node have restarted=0
  if host_docker_hub >/dev/null 2>&1; then
    source="host"
  elif node_docker_config file >/dev/null 2>&1; then
    source="file"
  fi
  [ "$source" = none ] || want="$(node_docker_config "$source" | sha256_stdin)"
  for node in $(kind get nodes --name "$CLUSTER"); do
    have="$(docker exec "$node" sh -c 'sha256sum /var/lib/kubelet/config.json 2>/dev/null | cut -d" " -f1' || true)"
    [ "$have" != "$want" ] || continue
    if [ "$source" = none ]; then
      docker exec "$node" sh -c 'rm -f /var/lib/kubelet/config.json && systemctl restart kubelet.service' \
        || die "could not remove the Docker Hub credential of the node $node"
    else
      node_docker_config "$source" | docker exec -i "$node" sh -c 'umask 077 && cat > /var/lib/kubelet/config.json.new &&
        mv -f /var/lib/kubelet/config.json.new /var/lib/kubelet/config.json && systemctl restart kubelet.service' \
        || die "could not give the node $node the Docker Hub credential"
    fi
    restarted=1
  done
  case "$source" in
    host) log "the nodes pull from Docker Hub with the account the host's Docker is logged in with" ;;
    file) log "the nodes pull from Docker Hub with the account of $UPSTREAM_ACCOUNTS_DIR/docker-hub (the profile's file)" ;;
    none) log "the nodes pull from Docker Hub without an account" ;;
  esac
  if [ "$restarted" = 1 ]; then
    k wait --for=condition=Ready nodes --all --timeout=180s >/dev/null || die "the kind nodes did not become Ready after the kubelets' restart"
  fi
}
node_registry_credentials

# ── 2. namespace and Secrets ─────────────────────────────────────────────────
log "namespace $NS enforces the restricted Pod Security Standard"
k create namespace "$NS" --dry-run=client -o yaml | k apply -f - >/dev/null
k label namespace "$NS" --overwrite \
  pod-security.kubernetes.io/enforce=restricted \
  pod-security.kubernetes.io/audit=restricted \
  pod-security.kubernetes.io/warn=restricted >/dev/null
# The Secret of upstream/docker-hub's account from the files above, applied server side, or deleted without them; release_values
# (lib.sh) names it in the chart's secrets.upstreamAccounts while it exists (values-upstream-accounts.yaml, Q-ARCH-1066).
"$DEV_DIR/upstream-accounts.sh" secret "$CTX" "$NS" "$UPSTREAM_ACCOUNTS_DIR" | while IFS= read -r line; do log "$line"; done

# ── 3. the dependencies, in parallel ─────────────────────────────────────────
# A task that others depend on writes $LOGS/<name>.ok when it is done (or .fail), and a dependent task
# waits for the marker. So the Valkey and S3 installs do not wait for PostgreSQL, the longest one.
rm -f "$LOGS"/*.ok "$LOGS"/*.fail
declare -a PIDS=() NAMES=()
# spawn <name> <function>: runs the function in the background with its own log.
spawn() {
  local name="$1" fn="$2"
  ( set -euo pipefail; if "$fn"; then touch "$LOGS/$name.ok"; else touch "$LOGS/$name.fail"; exit 1; fi ) > "$LOGS/$name.log" 2>&1 &
  PIDS+=("$!"); NAMES+=("$name")
}
# await <name>...: waits for the markers of the tasks this one depends on.
await() {
  local n
  for n in "$@"; do
    until [ -e "$LOGS/$n.ok" ]; do
      [ ! -e "$LOGS/$n.fail" ] || { echo "the task $n failed"; return 1; }
      sleep 1
    done
  done
}
# digest_of <image-ref> prints sha256:... of a reference pinned by digest.
digest_of() { printf '%s\n' "${1##*@}"; }

task_haproxy() {
  # The chart's image values take a tag; "tag@digest" pins it by digest.
  local ref="${DEV_HAPROXY_INGRESS_IMAGE#quay.io/}"           # jcmoraisjr/haproxy-ingress:v0.16.3@sha256:...
  local repo="${ref%%:*}" tag="${ref#*:}"
  helm --kube-context "$CTX" upgrade --install haproxy-ingress \
    "$(haproxy_chart_tgz)" -n ingress-controller --create-namespace -f "$DEV_DIR/haproxy-values.yaml" \
    --set controller.image.registry=quay.io --set controller.image.repository="$repo" --set controller.image.tag="$tag" \
    --wait --timeout 5m
}

task_pki() {
  helm --kube-context "$CTX" upgrade --install cert-manager \
    "$(chart_tgz https://charts.jetstack.io cert-manager "$DEV_CERT_MANAGER_CHART_VERSION")" -n cert-manager --create-namespace --set crds.enabled=true \
    --set image.digest="$(digest_of "$DEV_CERT_MANAGER_CONTROLLER_IMAGE")" \
    --set webhook.image.digest="$(digest_of "$DEV_CERT_MANAGER_WEBHOOK_IMAGE")" \
    --set cainjector.image.digest="$(digest_of "$DEV_CERT_MANAGER_CAINJECTOR_IMAGE")" \
    --set startupapicheck.image.digest="$(digest_of "$DEV_CERT_MANAGER_STARTUPAPICHECK_IMAGE")" \
    --wait --timeout 5m
  # The root and its Issuer first and Ready, then the leaves: applied at once the root was issued twice and leaves were signed with
  # the key that was replaced (pki.yaml's header).
  render "$DEV_DIR/pki.yaml" | kn apply -l quader-dev/pki=root -f -
  kn wait --for=condition=Ready certificate/quader-dev-ca issuer/quader-dev-ca --timeout=3m
  render "$DEV_DIR/pki.yaml" | kn apply -f -
  kn wait --for=condition=Ready certificate/quader-dev-ca certificate/quader-edge-tls certificate/quader-s3-tls --timeout=3m
}

# The operator caches every Secret and ConfigMap of the cluster. Its chart's limit of 128 MiB was too small on a long-lived dev
# cluster on an arm64 host, where its amd64-only image runs under emulation: it was OOM-killed at every start for 42 hours (467
# restarts) and made its Secrets only in the seconds it ran (F-127).
task_secrets() {
  helm --kube-context "$CTX" upgrade --install internal-secrets-operator \
    "$(chart_tgz https://guided-traffic.github.io/internal-secrets-operator internal-secrets-operator "$DEV_ISO_CHART_VERSION")" \
    -n internal-secrets-operator-system --create-namespace \
    --set image.tag="${DEV_ISO_IMAGE#*:}" \
    --set resources.limits.memory=512Mi --set resources.requests.memory=128Mi \
    --wait --timeout 5m
  kn apply -f "$DEV_DIR/secrets.yaml"
  wait_secret_fields 120 quader-valkey-auth:password quader-s3:secret-access-key quader-encryption-keys:dev.key quader-break-glass:password
}

task_vko() {
  helm --kube-context "$CTX" upgrade --install valkey-operator \
    "$(chart_tgz https://guided-traffic.github.io/valkey-operator/ valkey-operator "$DEV_VALKEY_OPERATOR_CHART_VERSION")" \
    -n valkey-operator-system --create-namespace --set image.digest="$(digest_of "$DEV_VALKEY_OPERATOR_IMAGE")" \
    --wait --timeout 5m
}

# pg_cluster_manifest prints postgres.yaml; with QUADER_PITR=1 the Cluster also archives through the Barman Cloud plugin (kubectl patch --local
# edits the document on stdin and needs no server).
pg_cluster_manifest() {
  if [ "$PITR" = "1" ]; then
    render "$DEV_DIR/postgres.yaml" | kubectl patch --local -f - --type merge -o yaml \
      -p '{"spec":{"plugins":[{"name":"barman-cloud.cloudnative-pg.io","isWALArchiver":true,"parameters":{"barmanObjectName":"quader-pg-archive"}}]}}'
  else
    render "$DEV_DIR/postgres.yaml"
  fi
}

task_postgres() {
  local image="${DEV_CNPG_OPERATOR_IMAGE#*:}"   # 1.30.1@sha256:...
  helm --kube-context "$CTX" upgrade --install cnpg \
    "$(cnpg_chart_tgz)" -n cnpg-system --create-namespace \
    --set image.repository="${DEV_CNPG_OPERATOR_IMAGE%%:*}" --set image.tag="$image" --wait --timeout 5m
  # helm --wait sees the operator pod ready before its admission webhook answers: the first apply
  # of the Cluster then fails with "failed calling webhook mcluster.cnpg.io ... connection refused".
  # Wait until the webhook Service has a ready endpoint, then apply, retrying while the webhook
  # still refuses connections.
  local deadline=$(( $(date +%s) + 300 ))
  until [ -n "$(kubectl --context "$CTX" -n cnpg-system get endpointslices -l kubernetes.io/service-name=cnpg-webhook-service \
      -o jsonpath='{range .items[*].endpoints[?(@.conditions.ready==true)]}{.addresses[0]}{end}' 2>/dev/null)" ]; do
    [ "$(date +%s)" -lt "$deadline" ] || die "the CloudNativePG webhook has no ready endpoint after 300s"
    sleep 2
  done
  if [ "$PITR" = "1" ]; then
    # The plugin needs cert-manager (its own mTLS certificates, issued from a self-signed Issuer) and registers itself with the operator
    # through the Service it labels; the Cluster that names it in spec.plugins is applied after both.
    await pki
    barman_plugin_manifest > "$LOGS/barman-plugin.yaml"
    kubectl --context "$CTX" apply -f "$LOGS/barman-plugin.yaml"
    kubectl --context "$CTX" wait --for=condition=Established crd/objectstores.barmancloud.cnpg.io --timeout=2m
    kubectl --context "$CTX" -n cnpg-system rollout status deployment/barman-cloud --timeout=5m
    kubectl --context "$CTX" -n cnpg-system wait --for=condition=Ready certificate/barman-cloud-client certificate/barman-cloud-server --timeout=3m
    render "$DEV_DIR/pitr.yaml" | kn apply -f -
  fi
  until pg_cluster_manifest | kn apply -f - 2>"$LOGS/postgres-apply.err"; do
    grep -q 'failed calling webhook' "$LOGS/postgres-apply.err" || { cat "$LOGS/postgres-apply.err" >&2; return 1; }
    [ "$(date +%s)" -lt "$deadline" ] || { cat "$LOGS/postgres-apply.err" >&2; die "the CloudNativePG webhook still refuses the Cluster after 300s"; }
    sleep 3
  done
  # The cluster object exists before its status; wait for the condition.
  kn wait --for=condition=Ready cluster/quader-db --timeout=10m
  local ready
  ready="$(kn get cluster quader-db -o jsonpath='{.status.readyInstances}')"
  [ "$ready" = "2" ] || { echo "quader-db has $ready ready instances, want 2"; exit 1; }
  # Quader starts only on a database that orders and classifies text like C (R-HA-013). The bootstrap of postgres.yaml says so;
  # a cluster bootstrapped otherwise keeps its settings, which no apply changes.
  local db_locale
  db_locale="$(kn exec "$(kn get cluster quader-db -o jsonpath='{.status.currentPrimary}')" -c postgres -- psql -U postgres -d quader -Atc \
    "SELECT datlocprovider::text || ' ' || datcollate || ' ' || datctype FROM pg_database WHERE datname = 'quader'")"
  [ "$db_locale" = "c C C" ] || die "the database quader of quader-db has the provider, LC_COLLATE and LC_CTYPE '$db_locale', not 'c C C':
quader refuses to start on a database that does not order and classify text like C (R-HA-013), and the cluster cannot be
converted in place. Create the profile anew (its data is lost): make dev-down && make dev-up"
  if [ "$POOLER" = "1" ]; then
    # A transaction-mode pooler cannot pass these five settings as startup parameters (R-HA-058); preflight refuses to start
    # without them as role defaults. The values are the defaults of database.session (internal/config/database.go). Idempotent.
    local primary
    primary="$(kn get cluster quader-db -o jsonpath='{.status.currentPrimary}')"
    kn exec "$primary" -c postgres -- psql -U postgres -d quader -v ON_ERROR_STOP=1 -c "
      ALTER ROLE quader IN DATABASE quader SET statement_timeout = '30s';
      ALTER ROLE quader IN DATABASE quader SET lock_timeout = '5s';
      ALTER ROLE quader IN DATABASE quader SET idle_in_transaction_session_timeout = '60s';
      ALTER ROLE quader IN DATABASE quader SET client_connection_check_interval = '1s';
      ALTER ROLE quader IN DATABASE quader SET search_path = quader;"
    kn apply -f "$DEV_DIR/pooler.yaml"
    # The operator creates the Deployments a moment after the Pooler objects.
    for d in quader-db-pooler-rw quader-db-pooler-control; do
      until kn get deployment "$d" >/dev/null 2>&1; do sleep 1; done
      kn rollout status "deployment/$d" --timeout=5m
    done
  fi
}

task_valkey() {
  await pki secrets vko
  render "$DEV_DIR/valkey.yaml" | kn apply -f -
  # The operator creates the StatefulSets a moment after the resource.
  until kn get statefulset quader-valkey quader-valkey-sentinel >/dev/null 2>&1; do sleep 1; done
  sts_wait_ready quader-valkey 2 300
  sts_wait_ready quader-valkey-sentinel 3 300
}

task_s3() {
  await pki secrets
  kn delete job quader-s3-buckets --ignore-not-found >/dev/null
  render "$DEV_DIR/s3.yaml" | kn apply -f -
  kn rollout status deployment/quader-s3 --timeout=5m
  kn wait --for=condition=Complete job/quader-s3-buckets --timeout=5m
  kn logs job/quader-s3-buckets
}

# The test IdP (E1.1, Q-AUTH-35): Keycloak with the realm of deploy/dev/keycloak.yaml, HTTPS with a certificate of the dev CA.
task_keycloak() {
  await pki secrets
  render "$DEV_DIR/keycloak.yaml" | kn apply -f -
  kn wait --for=condition=Ready certificate/quader-keycloak-tls --timeout=3m
  wait_secret_fields 120 quader-keycloak:admin-password quader-keycloak:client-secret quader-keycloak:alice-password quader-keycloak:bob-password
  kn rollout status deployment/quader-keycloak --timeout=10m
}

# image_tag <ref> and image_hex <ref> split "repo:tag@sha256:hex" for the charts that take the tag and the digest as two values.
image_tag() { local r="${1%@*}"; printf '%s\n' "${r##*:}"; }
image_hex() { printf '%s\n' "${1##*@sha256:}"; }

# The Gateway API edge of the profile `edge` (R-HA-038, R-HA-039): Envoy Gateway with the Gateway API CRDs of its chart, the platform Gateway
# `shared` of gateway.yaml, and the CA ConfigMap of the BackendTLSPolicies. The controller and the proxy image are the pins of tools/versions.env;
# a pin whose tag is not the chart version is refused.
task_gateway() {
  await pki
  case "$DEV_ENVOY_GATEWAY_IMAGE" in
    *"gateway:$DEV_ENVOY_GATEWAY_CHART_VERSION@sha256:"*) ;;
    *) echo "error: $DEV_ENVOY_GATEWAY_IMAGE is pinned in tools/versions.env, but DEV_ENVOY_GATEWAY_CHART_VERSION is $DEV_ENVOY_GATEWAY_CHART_VERSION: the Envoy Gateway pins move together"; return 1 ;;
  esac
  helm --kube-context "$CTX" upgrade --install eg "$(envoy_gateway_chart_tgz)" -n envoy-gateway-system --create-namespace \
    --set global.images.envoyGateway.image="$DEV_ENVOY_GATEWAY_IMAGE" --set global.images.envoyProxy.image="$DEV_ENVOY_PROXY_IMAGE" \
    --wait --timeout 5m
  k wait --for=condition=Established crd/gateways.gateway.networking.k8s.io crd/httproutes.gateway.networking.k8s.io \
    crd/backendtlspolicies.gateway.networking.k8s.io crd/clienttrafficpolicies.gateway.envoyproxy.io --timeout=2m
  # Gateway API takes the CA of a BackendTLSPolicy from a ConfigMap, and cert-manager writes the dev CA into a Secret.
  secret_field quader-dev-ca ca.crt | base64 -d > "$LOGS/gateway-ca.crt"
  kn create configmap quader-tls-ca --from-file=ca.crt="$LOGS/gateway-ca.crt" --dry-run=client -o yaml | kn apply -f -
  # The controller's admission may refuse the first objects for a moment after its Deployment is ready.
  local deadline=$(( $(date +%s) + 180 ))
  until render "$DEV_DIR/gateway.yaml" | k apply -f - 2>"$LOGS/gateway-apply.err"; do
    [ "$(date +%s)" -lt "$deadline" ] || { cat "$LOGS/gateway-apply.err" >&2; die "gateway.yaml was not accepted within 180s"; }
    sleep 3
  done
  k -n gateway-system wait --for=condition=Programmed gateway/shared --timeout=5m
}

# Prometheus for the profile `alerts` (R-HA-045, R-OPS-045, R-OPS-046): the operator, one Prometheus and kube-state-metrics, nothing else of the
# stack. The Prometheus selects every ServiceMonitor and PrometheusRule of the cluster; its web interface is plain HTTP inside the cluster (the
# tests read it through the API server's Service proxy), the scrape of quader's ops listener is TLS, verified against the dev CA.
task_monitoring() {
  helm --kube-context "$CTX" upgrade --install prometheus \
    "$(chart_tgz https://prometheus-community.github.io/helm-charts kube-prometheus-stack "$DEV_PROMETHEUS_STACK_CHART_VERSION")" \
    -n monitoring --create-namespace \
    --set alertmanager.enabled=false --set grafana.enabled=false --set nodeExporter.enabled=false --set windowsMonitoring.enabled=false \
    --set defaultRules.create=false --set kubeApiServer.enabled=false --set kubelet.enabled=false --set kubeControllerManager.enabled=false \
    --set coreDns.enabled=false --set kubeDns.enabled=false --set kubeEtcd.enabled=false --set kubeScheduler.enabled=false --set kubeProxy.enabled=false \
    --set prometheusOperator.admissionWebhooks.enabled=false --set prometheusOperator.tls.enabled=false \
    --set prometheusOperator.image.tag="$(image_tag "$DEV_PROMETHEUS_OPERATOR_IMAGE")" --set prometheusOperator.image.sha="$(image_hex "$DEV_PROMETHEUS_OPERATOR_IMAGE")" \
    --set prometheusOperator.prometheusConfigReloader.image.tag="$(image_tag "$DEV_PROMETHEUS_CONFIG_RELOADER_IMAGE")" \
    --set prometheusOperator.prometheusConfigReloader.image.sha="$(image_hex "$DEV_PROMETHEUS_CONFIG_RELOADER_IMAGE")" \
    --set prometheus.prometheusSpec.image.tag="$(image_tag "$DEV_PROMETHEUS_IMAGE")" --set prometheus.prometheusSpec.image.sha="$(image_hex "$DEV_PROMETHEUS_IMAGE")" \
    --set prometheus.prometheusSpec.serviceMonitorSelectorNilUsesHelmValues=false --set prometheus.prometheusSpec.ruleSelectorNilUsesHelmValues=false \
    --set prometheus.prometheusSpec.podMonitorSelectorNilUsesHelmValues=false --set prometheus.prometheusSpec.probeSelectorNilUsesHelmValues=false \
    --set prometheus.prometheusSpec.retention=6h --set prometheus.prometheusSpec.replicas=1 \
    --set prometheus.prometheusSpec.resources.requests.cpu=100m --set prometheus.prometheusSpec.resources.requests.memory=512Mi \
    --set kubeStateMetrics.enabled=true --set kube-state-metrics.image.tag="$(image_tag "$DEV_KUBE_STATE_METRICS_IMAGE")" \
    --set kube-state-metrics.image.sha="${DEV_KUBE_STATE_METRICS_IMAGE##*@}" \
    --wait --timeout 8m
}

log "installing HAProxy Ingress, cert-manager + PKI, the secret generator, CloudNativePG + PostgreSQL, the Valkey operator + Valkey, SeaweedFS and the Keycloak test IdP in parallel"
spawn haproxy task_haproxy
spawn pki task_pki
spawn secrets task_secrets
spawn vko task_vko
spawn postgres task_postgres
spawn valkey task_valkey
spawn s3 task_s3
spawn keycloak task_keycloak
[ "$PROFILE" != "edge" ] || spawn gateway task_gateway
[ "$PROFILE" != "alerts" ] || spawn monitoring task_monitoring

failed=0
for i in "${!PIDS[@]}"; do
  if wait "${PIDS[$i]}"; then
    log "${NAMES[$i]} ready ($(elapsed "$START") since start)"
  else
    log "${NAMES[$i]} FAILED, last lines of $LOGS/${NAMES[$i]}.log:"
    tail -25 "$LOGS/${NAMES[$i]}.log" >&2
    failed=1
  fi
done
[ "$failed" = 0 ] || { explain_setup_failure; die "a dependency did not come up"; }

# The dev CA, for a client on the host (curl --cacert, a browser's trust store, the e2e suite).
mkdir -p "$STATE_DIR/pki"
secret_field quader-dev-ca ca.crt | base64 -d > "$STATE_DIR/pki/ca.crt"
printf '*\n' > "$STATE_DIR/.gitignore"

# ── 4. verify the dependency stack ───────────────────────────────────────────
primary="$(valkey_primary)" || die "no Sentinel reports a primary for 'quader-valkey'"
log "Valkey primary (asked through TLS at the Sentinels): $primary"
log "PostgreSQL primary: $(kn get cluster quader-db -o jsonpath='{.status.currentPrimary}')"

# ── 5. the quader release ─────────────────────────────────────────────────────
if [ "$SKIP_RELEASE" = "1" ]; then
  log "QUADER_SKIP_RELEASE=1: the quader release is not installed"
else
  # The vuln profile runs the image of the end-to-end legs, built with the tag e2etestkeys (make image-e2e, its label quader.go-tags):
  # its malware database is signed with the tests' keys, which only that build trusts (docs/developer/e2e.md). CI loads that image from
  # the job image; the checkout's own image without the tag is built here, any other is refused.
  if [ "$PROFILE" = "vuln" ] && ! docker image inspect "$IMAGE" --format '{{index .Config.Labels "quader.go-tags"}}' 2>/dev/null \
      | grep -qw e2etestkeys; then
    [ "$IMAGE" = "$DEV_IMAGE" ] || die "the profile vuln needs an image built with the tag e2etestkeys (make image-e2e); $IMAGE is not"
    log "building $IMAGE with the tag e2etestkeys for the profile vuln (make image-e2e)"
    make -C "$REPO_ROOT" image-e2e IMAGE="$IMAGE" > "$LOGS/image-e2e.log" 2>&1 \
      || { tail -20 "$LOGS/image-e2e.log" >&2; die "make image-e2e failed"; }
  fi
  if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
    die "the image $IMAGE is not in the local Docker; build it with 'make image-e2e' (or set QUADER_SKIP_RELEASE=1 for the dependencies only)"
  fi
  log "loading $IMAGE into the kind cluster"
  kind load docker-image "$IMAGE" --name "$CLUSTER" > "$LOGS/image-load.log" 2>&1 \
    || { tail -20 "$LOGS/image-load.log" >&2; die "kind load docker-image failed"; }
  # The malware scanning and the image scanning are on in the `vuln` profile only (values-vuln.yaml, Q-HA-382): ClamAV's image and the
  # analyser's image of their pins, pulled by the host's Docker (logged in to Docker Hub in CI) and loaded into the nodes under a local
  # tag, as the test upstreams are (Q-MAL-90, R-HA-070). No other profile starts a scanner pod or loads either image.
  # Both pins name a multi-platform index. Docker's containerd image store (the CI runner's Docker 29) keeps the index with the
  # host's platform alone, `docker save` writes the index, and `kind load docker-image` imports with `ctr ... --all-platforms`,
  # which fails on the first platform the archive lacks ("ctr: content digest ...: not found", nightlies 45008950010 and
  # 45393443385). So the image of the nodes' platform is saved by itself, its manifest the archive's target, and loaded as an archive.
  # ClamAV's image is not loaded as it is: the test image test/e2e/clamav adds, on top of the pin, the clamd that reads the end-to-end
  # case's containers, which ClamAV did not sign (Q-MAL-82); its build takes seconds and fetches nothing but the pin.
  if [ "$PROFILE" = "vuln" ]; then
    platform="linux/$(arch)"
    for tool in clamav trivy; do
      case $tool in clamav) pin="$CLAMAV_IMAGE" ;; trivy) pin="$TRIVY_IMAGE" ;; esac
      docker image inspect "$pin" >/dev/null 2>&1 || docker pull -q --platform "$platform" "$pin" > "$LOGS/$tool-pull.log" 2>&1 \
        || { tail -20 "$LOGS/$tool-pull.log" >&2; die "the pull of $pin failed"; }
      if [ "$tool" = clamav ]; then
        docker build -q --provenance=false --platform "$platform" --build-arg CLAMAV_IMAGE="$pin" -t "quader-e2e-clamav:$DEV_TAG" \
          "$REPO_ROOT/test/e2e/clamav" > "$LOGS/clamav-build.log" 2>&1 \
          || { tail -20 "$LOGS/clamav-build.log" >&2; die "the build of the test image quader-e2e-clamav:$DEV_TAG failed"; }
      else
        docker tag "$pin" "quader-e2e-$tool:$DEV_TAG"
      fi
      archive="$LOGS/$tool-image.tar"
      docker save --platform "$platform" -o "$archive" "quader-e2e-$tool:$DEV_TAG" > "$LOGS/$tool-save.log" 2>&1 \
        || { tail -20 "$LOGS/$tool-save.log" >&2; die "the save of quader-e2e-$tool:$DEV_TAG for $platform failed"; }
      log "loading $pin ($platform) into the kind cluster as quader-e2e-$tool:$DEV_TAG"
      kind load image-archive "$archive" --name "$CLUSTER" > "$LOGS/$tool-load.log" 2>&1 \
        || { tail -20 "$LOGS/$tool-load.log" >&2; die "kind load of quader-e2e-$tool:$DEV_TAG failed"; }
      rm -f "$archive"
    done
  fi
  chart="$REPO_ROOT/deploy/helm/quader"
  release_values "$DEV_DIR" "$PROFILE" 1
  values=("${RELEASE_VALUES[@]}")
  log "installing the quader release (helm upgrade --install quader, migration Job first)"
  # The malware scanners are ready only once the database the end-to-end case deploys is loaded (values-vuln.yaml, R-MAL-012): in
  # the `vuln` profile helm waits for its hooks, and the rollout of every other Deployment is waited for below.
  wait=(--wait)
  [ "$PROFILE" = "vuln" ] && wait=(--wait=hookOnly)
  # --force-conflicts: helm applies server-side, and on a cluster that tests have used a `kubectl scale` is the field manager of
  # spec.replicas of a Deployment; the profile's values own the replica count again (Q-HA-289).
  # shellcheck disable=SC2086
  helm --kube-context "$CTX" upgrade --install quader "$chart" -n "$NS" --force-conflicts \
    "${values[@]}" "${wait[@]}" --timeout 10m ${QUADER_HELM_EXTRA:-}
  if [ "$PROFILE" = "vuln" ]; then
    for d in $(kn get deploy -l app.kubernetes.io/instance=quader -o name); do
      [ "$d" = "deployment.apps/quader-malware-scanner-clamav" ] && continue
      kn rollout status "$d" --timeout=10m >/dev/null || die "$d did not roll out"
    done
  fi
  kn get deploy,pods -l app.kubernetes.io/instance=quader -o wide
  log "check: curl -s --cacert $STATE_DIR/pki/ca.crt https://localhost:$EDGE_PORT/api/v1/system/ping"
fi

log "dev profile is up in $(elapsed "$START")"
cat >&2 <<MSG

  kubectl:        kubectl --context $CTX -n $NS get pods -o wide
  quader (edge):  https://localhost:$EDGE_PORT   (HAProxy Ingress, class haproxy; trust $STATE_DIR/pki/ca.crt)
  PostgreSQL:     kubectl --context $CTX -n $NS get cluster quader-db
  Valkey:         deploy/dev/valkey-failover.sh | valkey-kill.sh | valkey-outage.sh 60s
  test IdP:       https://quader-keycloak.$NS.svc:8443/realms/quader (users alice, bob; docs/developer/local-profile.md)
  tear down:      deploy/dev/down.sh
MSG
