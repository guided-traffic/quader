#!/usr/bin/env bash
# One leg of the platform matrix of R-HA-049: the chart on one Kubernetes version, installed with one major version of Helm, first as
# objects the API server admits and stores, then as a running Quader on the dev profile's dependencies, with R-HA-052's smoke subset.
#
#   k8s-matrix.sh <kind node image> <helm major>      for example: k8s-matrix.sh "$K8S_MIN_KIND_NODE_IMAGE" 3
#
# The cluster has the dev profile's shape (kind.yaml: a control-plane and three workers in three zones) and the node image of the leg.
# It is named quader-k8s-<minor>-helm<major> (QUADER_K8S_MATRIX_CLUSTER names another) and removed on exit; when the leg fails, the
# cluster's state goes to .out/k8s-matrix/cluster-state first (cluster-state.sh). The chart is installed, upgraded and removed by the
# helm of the leg: QUADER_MATRIX_HELM, or the helm on PATH, of the major asked for. The dependencies are the dev profile's, installed
# by up.sh with the pinned Helm 4 on PATH (HELM_VERSION); a Helm 3 leg therefore names its Helm 3 in QUADER_MATRIX_HELM. The Quader
# image is QUADER_IMAGE (default the checkout's guidedtraffic/quader:<DEV_TAG>, make image-e2e), present in the local Docker.
#
# What the API server decides (namespace quader-objects; no pod of it starts):
#   1. the API server is the minor version the node image names; helm lint;
#   2. on the bare cluster, a server-side dry run of the TLS path without cert-manager (tls.existingSecrets), which needs no CRD;
#   3. the dev profile's dependencies (up.sh with QUADER_SKIP_RELEASE=1), cert-manager and its CRDs among them;
#   4. a server-side dry run of six sets of values on the standard path, a cert-manager Certificate per kind (Q-HA-347);
#   5. the medium profile with the backup installed without waiting (the namespace holds none of the Secrets its pods mount), the
#      fields R-HA-049 names read back from the server, an upgrade to the small profile, the uninstall.
# The smoke subset of R-HA-052 (namespace quader, the dev profile's values):
#   6. the image loaded into the nodes, the release installed with --wait and every Deployment rolled out: the pods start and become
#      ready, the migration Job ran, and the dev CA issued the Certificate of every kind;
#   7. through the edge: ping, then a project, a generic repository and a file written and read back with a service account's token;
#   8. an upgrade that rolls every pod, runs the migration Job again and scales packages to four replicas. The host spread is
#      DoNotSchedule with maxSkew 1 and honours node taints: only a scheduler that leaves the tainted control-plane out of the
#      domains places a fourth pod on three workers. Every Deployment rolls out again, packages on all three workers;
#   9. through the edge again: ping, the file of step 7 read back, a second file written and read back;
#  10. the uninstall, which leaves no Deployment, CronJob, PodDisruptionBudget, autoscaler or Certificate of the release.
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib.sh"

NODE_IMAGE="${1:?usage: k8s-matrix.sh <kind node image> <helm major>}"
HELM_MAJOR="${2:?usage: k8s-matrix.sh <kind node image> <helm major>}"
HELM_BIN="${QUADER_MATRIX_HELM:-helm}"
for t in kind kubectl helm curl "$HELM_BIN"; do command -v "$t" >/dev/null 2>&1 || die "$t is required"; done

tag="${NODE_IMAGE#*:}"; tag="${tag%%@*}"                    # v1.34.11
want_minor="$(printf '%s' "$tag" | cut -d. -f2)"           # 34
[[ "$want_minor" =~ ^[0-9]+$ ]] || die "the node image '$NODE_IMAGE' has no Kubernetes version in its tag"
have_helm="$("$HELM_BIN" version --template '{{.Version}}')"
[ "${have_helm#v}" != "$have_helm" ] && [ "$(printf '%s' "${have_helm#v}" | cut -d. -f1)" = "$HELM_MAJOR" ] \
  || die "$HELM_BIN is helm $have_helm, this leg is for Helm $HELM_MAJOR (QUADER_MATRIX_HELM names the helm of the leg)"
# kind, kubectl and the helm on PATH, which installs the dependencies, are the pins (up.sh checks them again).
check_tools

# The leg's own cluster, not the checkout's: lib.sh, up.sh and cluster-state.sh take it from QUADER_DEV_CLUSTER.
CLUSTER="${QUADER_K8S_MATRIX_CLUSTER:-quader-k8s-${want_minor}-helm${HELM_MAJOR}}"
CTX="kind-${CLUSTER}"
export QUADER_DEV_CLUSTER="$CLUSTER"
IMAGE="${QUADER_IMAGE:-$DEV_IMAGE}"
docker image inspect "$IMAGE" >/dev/null 2>&1 || die "the image $IMAGE is not in the local Docker; build it with 'make image-e2e' or name another with QUADER_IMAGE"
RELEASE=quader
OBJECTS=quader-objects
CHART="$REPO_ROOT/deploy/helm/quader"
OPERATOR="$REPO_ROOT/test/chart/testdata/operator-minimum.yaml"
OUT="$REPO_ROOT/.out/k8s-matrix"
mkdir -p "$OUT" "$STATE_DIR/logs"
# The service account's token lives in a file of this directory only, never on a command line or in the log.
SECRET_DIR="$(mktemp -d)"
chmod 700 "$SECRET_DIR"

kind get clusters 2>/dev/null | grep -qx "$CLUSTER" \
  && die "the kind cluster '$CLUSTER' exists; the leg makes its own (kind delete cluster --name $CLUSTER, or QUADER_K8S_MATRIX_CLUSTER=<other>)"
created=0
on_exit() {
  local rc=$?
  if [ "$rc" != 0 ] && [ "$created" = 1 ]; then
    log "the leg failed (exit $rc): the cluster's state goes to $OUT/cluster-state"
    (cd "$REPO_ROOT" && "$DEV_DIR/cluster-state.sh" "$OUT/cluster-state") >/dev/null 2>&1 || true
  fi
  [ "$created" = 0 ] || kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  rm -rf "$SECRET_DIR"
}
trap on_exit EXIT

START="$(date +%s)"
log "Kubernetes $tag, helm $have_helm for the chart, helm $(helm version --template '{{.Version}}') for the dependencies"
created=1
create_dev_cluster "$NODE_IMAGE" "$STATE_DIR/logs/kind.log"
kc() { kubectl --context "$CTX" "$@"; }
hm() { "$HELM_BIN" --kube-context "$CTX" "$@"; }
k wait --for=condition=Ready nodes --all --timeout=180s >/dev/null || die "the kind nodes did not become Ready"
EDGE_PORT="$(docker port "${CLUSTER}-control-plane" 30443/tcp | head -1 | sed 's/.*://')"

got_minor="$(kc version -o json | sed -n 's/.*"minor": "\([0-9]*\).*/\1/p' | tail -n 1)"
[ "$got_minor" = "$want_minor" ] || die "the API server is Kubernetes 1.$got_minor, the node image names 1.$want_minor"
kc create namespace "$OBJECTS" >/dev/null

# ── what the API server decides ──────────────────────────────────────────────
log "helm lint"
"$HELM_BIN" lint "$CHART" -f "$CHART/ci/required-only.yaml"

# The path without cert-manager (Q-HA-347): ci/ha-ingress.yaml names a Secret per kind in tls.existingSecrets, so the chart renders
# no Certificate and the API server of a cluster without cert-manager's CRDs admits it.
log "Secret path: helm install --dry-run=server -f ci/ha-ingress.yaml, no CRD on the cluster"
hm install "$RELEASE" "$CHART" -n "$OBJECTS" -f "$CHART/ci/ha-ingress.yaml" --dry-run=server >"$OUT/dry-run-$CLUSTER-secrets.yaml"

# The dev profile's dependencies, by up.sh on this cluster (it reuses the cluster it finds) with the pinned Helm 4: HAProxy Ingress,
# cert-manager with its CRDs (DEV_CERT_MANAGER_CHART_VERSION) and the dev CA, the secret generator, CloudNativePG with a primary and a
# standby, Valkey with three Sentinels, SeaweedFS and the test IdP.
log "the dev profile's dependencies (up.sh, QUADER_SKIP_RELEASE=1)"
QUADER_SKIP_RELEASE=1 "$DEV_DIR/up.sh"

# Each entry is the arguments of one install: value files and --set pairs. Each takes the standard path; the only kind they
# render that a bare kind cluster does not know is cert-manager's Certificate (no Gateway API, no Prometheus Operator), and
# cert-manager's webhook admits it now as well.
declare -a SETS=(
  "-f $CHART/ci/required-only.yaml"
  "-f $CHART/ci/roles-pools.yaml"
  "-f $CHART/profiles/small.yaml -f $OPERATOR"
  "-f $CHART/profiles/medium.yaml -f $OPERATOR"
  "-f $CHART/profiles/large.yaml -f $OPERATOR"
  "-f $CHART/ci/required-only.yaml --set backup.enabled=true --set config.backup.target.bucket=quader-backups"
)
i=0
for args in "${SETS[@]}"; do
  i=$((i + 1))
  log "set $i: helm install --dry-run=server ${args//$CHART\//}"
  # shellcheck disable=SC2086 # the entries are word lists on purpose
  hm install "$RELEASE" "$CHART" -n "$OBJECTS" $args --dry-run=server >"$OUT/dry-run-$CLUSTER-$i.yaml"
done

# expect <namespace> <what> <kubectl jsonpath> <wanted> <kubectl get args...>: the API server stored the field the chart rendered.
expect() {
  local ns="$1" what="$2" path="$3" wanted="$4"; shift 4
  local got; got="$(kc -n "$ns" get "$@" -o "jsonpath=$path")"
  case " $got " in
    *" $wanted "*) log "ok: $what = $got" ;;
    *) die "$what is '$got' on this Kubernetes, want '$wanted'" ;;
  esac
}

# The objects of the medium profile, stored and not run: the namespace has none of the Secrets the pods mount, so none starts.
log "helm install (medium profile, backup on) in $OBJECTS, not waiting"
hm install "$RELEASE" "$CHART" -n "$OBJECTS" -f "$CHART/profiles/medium.yaml" -f "$OPERATOR" \
  --set migrations.mode=disabled --set backup.enabled=true --set config.backup.target.bucket=quader-backups >/dev/null
expect "$OBJECTS" "PodDisruptionBudget unhealthyPodEvictionPolicy" '{.spec.unhealthyPodEvictionPolicy}' AlwaysAllow pdb "$RELEASE-packages"
expect "$OBJECTS" "topologySpreadConstraints nodeTaintsPolicy" '{.spec.template.spec.topologySpreadConstraints[*].nodeTaintsPolicy}' Honor deployment "$RELEASE-packages"
expect "$OBJECTS" "CronJob timeZone" '{.spec.timeZone}' Etc/UTC cronjob "$RELEASE-backup"
expect "$OBJECTS" "HorizontalPodAutoscaler minReplicas of the medium profile" '{.spec.minReplicas}' 4 hpa "$RELEASE-packages"
expect "$OBJECTS" "autoscaling/v2 metric" '{.spec.metrics[*].type}' Resource hpa "$RELEASE-packages"
for kind in api packages worker vuln-scanner-trivy; do
  expect "$OBJECTS" "the issuer of the Certificate of $kind" '{.spec.issuerRef.name}' cluster-ca certificate "$RELEASE-tls-$kind"
done
# The image scanning is on with the chart's defaults here: the API server stored the init container that copies the analyser and the
# read-only mount of its volume (R-HA-070). No pod of this namespace starts, so the analyser's image is not pulled (Q-HA-386).
expect "$OBJECTS" "the init container of the image scanner" '{.spec.template.spec.initContainers[*].name}' trivy deployment "$RELEASE-vuln-scanner-trivy"
expect "$OBJECTS" "the analyser's volume in the scanner, read-only" '{.spec.template.spec.containers[0].volumeMounts[?(@.name=="trivy-bin")].readOnly}' true \
  deployment "$RELEASE-vuln-scanner-trivy"

log "helm upgrade to the small profile in $OBJECTS"
hm upgrade "$RELEASE" "$CHART" -n "$OBJECTS" -f "$CHART/profiles/small.yaml" -f "$OPERATOR" \
  --set migrations.mode=disabled --set backup.enabled=true --set config.backup.target.bucket=quader-backups >/dev/null
if kc -n "$OBJECTS" get hpa "$RELEASE-packages" >/dev/null 2>&1; then die "the autoscaler of the medium profile is still there after the upgrade to small"; fi
expect "$OBJECTS" "replicas of the small profile" '{.spec.replicas}' 3 deployment "$RELEASE-packages"

# release_gone <namespace>: helm uninstall removed every object of the kinds the release renders.
release_gone() {
  local left
  left="$(kc -n "$1" get deployments,cronjobs,pdb,hpa,certificates.cert-manager.io -l "app.kubernetes.io/instance=$RELEASE" -o name | wc -l | tr -d ' ')"
  [ "$left" = "0" ] || die "$left objects of the release are left in $1 after helm uninstall"
}
log "helm uninstall in $OBJECTS"
hm uninstall "$RELEASE" -n "$OBJECTS" >/dev/null
release_gone "$OBJECTS"
kc delete namespace "$OBJECTS" --wait=false >/dev/null

# ── the smoke subset of R-HA-052 ─────────────────────────────────────────────
log "loading $IMAGE into the nodes"
kind load docker-image "$IMAGE" --name "$CLUSTER" >"$STATE_DIR/logs/image-load.log" 2>&1 \
  || { tail -20 "$STATE_DIR/logs/image-load.log" >&2; die "kind load docker-image failed"; }
POOLER=0
release_values "$DEV_DIR" default 1
values=("${RELEASE_VALUES[@]}")

# rolled_out: every Deployment of the release has all its replicas updated, ready and available, and no old pod is left in the count.
rolled_out() {
  local d
  for d in $(kn get deployments -l "app.kubernetes.io/instance=$RELEASE" -o name); do
    kn rollout status "$d" --timeout=10m >/dev/null || die "$d did not roll out"
  done
  log "ok: every Deployment of the release rolled out ($(kn get deployments -l "app.kubernetes.io/instance=$RELEASE" \
    -o jsonpath='{range .items[*]}{.metadata.name}={.status.readyReplicas}/{.spec.replicas} {end}'))"
}

log "helm install of the release with the dev profile's values, waiting for its pods"
hm upgrade --install "$RELEASE" "$CHART" -n "$NS" "${values[@]}" --wait --timeout 10m >/dev/null
rolled_out
for kind in api packages worker; do
  expect "$NS" "the issuer of the Certificate of $kind" '{.spec.issuerRef.name}' quader-dev-ca certificate "$RELEASE-tls-$kind"
  expect "$NS" "the Certificate of $kind issued" '{.status.conditions[?(@.type=="Ready")].status}' True certificate "$RELEASE-tls-$kind"
done

# Requests through the edge (HAProxy Ingress on the control-plane, the dev CA's certificate for localhost).
BASE="https://localhost:$EDGE_PORT"
BODY="$OUT/smoke-answer-$CLUSTER"
AUTH="$SECRET_DIR/authorization"
# edge <method> <path> [curl arguments...] prints the status of one request through the edge; its body is in $BODY.
edge() {
  local method="$1" path="$2"; shift 2
  curl -sS -o "$BODY" -w '%{http_code}' --cacert "$STATE_DIR/pki/ca.crt" --max-time 30 -X "$method" "$@" "$BASE$path" 2>/dev/null || true
}
# answers <status> <method> <path> [curl arguments...] repeats the request for up to 60 s until it answers the status. A replica
# answers 403, 404 or 503 for a moment while a change has not reached it (the administrator's binding, a new project or repository),
# the edge balances every new connection, and it answers 503 while a pod that left is still among its backends; any other answer fails.
answers() {
  local want="$1" got deadline=$(( SECONDS + 60 )); shift
  while :; do
    got="$(edge "$@")"
    [ "$got" = "$want" ] && return 0
    case "$got" in 000|403|404|502|503) ;; *) die "$1 $2 answered $got, want $want: $(head -c 400 "$BODY")" ;; esac
    [ "$SECONDS" -lt "$deadline" ] || die "$1 $2 answered $got for 60 s, want $want: $(head -c 400 "$BODY")"
    sleep 2
  done
}
# round_trip <name> <content>: the file is written once into the repository and read back unchanged.
round_trip() {
  printf '%s\n' "$2" >"$OUT/$1"
  answers 201 PUT "/files/matrix/files/$1" -H @"$AUTH" -H 'If-None-Match: *' --data-binary @"$OUT/$1"
  read_back "$1"
}
# read_back <name>: the file reads back with the bytes written.
read_back() {
  answers 200 GET "/files/matrix/files/$1" -H @"$AUTH"
  cmp -s "$BODY" "$OUT/$1" || die "/files/matrix/files/$1 read back other bytes than were written"
  log "ok: /files/matrix/files/$1 written and read back through the edge"
}

answers 200 GET /api/v1/system/ping
log "ok: ping through the edge"
# The administrator's token, as a fresh installation is bootstrapped (docs/developer/identity.md): a service account with the
# administrator's role and a token of it, made by the binary in a worker pod.
# The binary's own log (its audit lines) goes to a file that is shown only when the command fails.
kn exec deploy/quader-worker -- quader admin service-account create matrix --description "platform matrix" --admin \
  >/dev/null 2>"$SECRET_DIR/admin.log" || { tail -20 "$SECRET_DIR/admin.log" >&2; die "quader admin service-account create failed"; }
printf '{"inherit":true,"admin":true}' \
  | kn exec -i deploy/quader-worker -- quader admin token create --service-account matrix --ttl 2h --scope-file /dev/stdin \
    >"$SECRET_DIR/token" 2>"$SECRET_DIR/admin.log" || { tail -20 "$SECRET_DIR/admin.log" >&2; die "quader admin token create failed"; }
[ -s "$SECRET_DIR/token" ] || die "quader admin token create printed no token"
printf 'Authorization: Bearer %s\n' "$(tr -d '\r\n' <"$SECRET_DIR/token")" >"$AUTH"
answers 201 POST /api/v1/projects -H @"$AUTH" -H 'Content-Type: application/json' -d '{"key":"matrix","displayName":"Platform matrix"}'
answers 201 POST /api/v1/projects/matrix/repositories -H @"$AUTH" -H 'Content-Type: application/json' \
  -d '{"key":"files","class":"local","format":"generic"}'
round_trip before-upgrade.txt "Kubernetes $tag, helm $have_helm, written before the upgrade"

log "helm upgrade: every pod rolled, the migration Job again, packages on four replicas"
hm upgrade "$RELEASE" "$CHART" -n "$NS" "${values[@]}" --set packages.replicaCount=4 \
  --set-string api.podAnnotations.quader-matrix/upgrade=1 --set-string packages.podAnnotations.quader-matrix/upgrade=1 \
  --set-string worker.podAnnotations.quader-matrix/upgrade=1 --wait --timeout 10m >/dev/null
rolled_out
# The packages pods that run and are not leaving, by node.
spread="$(kn get pods -l "app.kubernetes.io/instance=$RELEASE,app.kubernetes.io/component=packages" \
  -o jsonpath='{range .items[*]}{.spec.nodeName}{" "}{.metadata.deletionTimestamp}{"\n"}{end}' | awk 'NF == 1 { print $1 }' | sort)"
[ "$(printf '%s\n' "$spread" | grep -c .)" = 4 ] || die "packages runs $(printf '%s\n' "$spread" | grep -c .) pods after the upgrade, want 4: $spread"
if [ "$(printf '%s\n' "$spread" | sort -u | grep -c -- '-worker')" != 3 ] || printf '%s\n' "$spread" | grep -q -- '-control-plane$'; then
  die "the four packages pods are not on the three workers: $(printf '%s\n' "$spread" | tr '\n' ' ')"
fi
log "ok: four packages pods on the three workers ($(printf '%s\n' "$spread" | uniq -c | awk '{ printf "%s %s, ", $2, $1 }' | sed 's/, $//'))"

answers 200 GET /api/v1/system/ping
log "ok: ping through the edge after the upgrade"
read_back before-upgrade.txt
round_trip after-upgrade.txt "Kubernetes $tag, helm $have_helm, written after the upgrade"

log "helm uninstall of the release"
hm uninstall "$RELEASE" -n "$NS" >/dev/null
release_gone "$NS"
log "Kubernetes $tag with Helm $have_helm: the chart installs, upgrades and uninstalls, and Quader starts, serves and survives the upgrade ($(elapsed "$START"))"
