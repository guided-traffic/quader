#!/usr/bin/env bash
# The measurement "a healthy Bastion at the main installation" (docs/developer/bastion.md): what the main installation sees of two
# Bastions that work as they should, through a cold cache, a rollout, a large CI run, configurations with a mistake and broken-off
# downloads. A measurement, not a test; no pipeline runs it. It needs the kind cluster of the profile `bastion`
# (docs/developer/local-profile.md) with `deploy/dev/bastion.sh infra` done, and the client images in the local Docker.
#
#   healthy.sh setup                the administrator's token, both registrations with the built-in figures, their tokens, both releases
#   healthy.sh seed                 the content, distributed through both registrations, and ten tokens that are revoked at once
#   healthy.sh clients <n>          n npm client pods, each with an address of its own, five .NET pods and one docker pod
#   healthy.sh run <1-4> <volume|bucket> [seconds] [clients]
#   healthy.sh edge-up | edge-down  the main installation behind the edge for bastion-volume, for run 5 only
#   healthy.sh run 5 volume [seconds] [clients]
#   healthy.sh restore <volume|bucket>   a signed-in `dotnet restore` of 1,000 packages, cold and warm: the busiest second
#   healthy.sh memory               what the nodes and the pods hold
#
# Everything goes to .dev/healthy: per run a directory with the main installation's logs, the samples of both sides' counters, the
# clients' results and result.json, the output of `e4 windows`.
set -euo pipefail
# shellcheck source=deploy/dev/lib.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/../../deploy/dev" && pwd)/lib.sh"

HERE="$REPO_ROOT/hack/bastion-measure"
H="$STATE_DIR/healthy"
SECRETS="$H/secret"
CA="$STATE_DIR/pki/ca.crt"
BNS=quader-bastion
CNS=quader-e2e-clients
E4="$H/e4"
EGRESS='["10.244.0.0/16"]'          # the pod range of kind.yaml
DISTRIBUTED=e4/npm-local,e4/nuget-local,e4/nuget-empty,e4/docker-local,e4/apt,e4/galaxy,e4/files,e4/flood
SETTLE="${HEALTHY_SETTLE:-60}"      # seconds of record after the last client: the reports and the audit log's repeats
mkdir -p "$H" "$SECRETS"; chmod 700 "$SECRETS"
EDGE_PORT="$(docker port "${CLUSTER}-control-plane" 30443/tcp 2>/dev/null | head -1 | sed 's/.*://')"
MAIN="https://localhost:$EDGE_PORT"
bn() { k -n "$BNS" "$@"; }
cn() { k -n "$CNS" "$@"; }
reg_of() { case "$1" in volume) echo partners ;; bucket) echo partners-bucket ;; *) die "volume or bucket, not '$1'" ;; esac; }
url_of() { echo "https://bastion-$1.quader.localhost:$EDGE_PORT"; }
MAIN_PODS='app.kubernetes.io/instance=quader,quader/serve=true,app.kubernetes.io/component in (api,packages)'

# api METHOD PATH [JSON]: a call as the administrator; the token goes through a file, never through the command line.
api() {
  local method="$1" path="$2" type=application/json
  [ "$method" != PATCH ] || type=application/merge-patch+json
  shift 2
  curl -sS --fail-with-body --cacert "$CA" -H @"$SECRETS/auth" -H "Content-Type: $type" -H 'If-Match: *' -X "$method" "$MAIN$path" ${1:+--data "$1"}
}

build_e4() { (cd "$REPO_ROOT" && go build -o "$E4" ./tools/bastionmeasure); }

setup() {
  build_e4
  kn exec deploy/quader-worker -- quader admin service-account create healthy --description "measurement" --admin >/dev/null 2>&1 || true
  printf '{"inherit":true,"admin":true}' |
    kn exec -i deploy/quader-worker -- quader admin token create --service-account healthy --replace --ttl 24h --scope-file /dev/stdin \
      >"$SECRETS/admin" 2>"$H/admin.log" || { tail -5 "$H/admin.log" >&2; die "no administrator's token"; }
  chmod 600 "$SECRETS/admin"
  (umask 077; printf 'Authorization: Bearer %s\n' "$(tr -d '\r\n' <"$SECRETS/admin")" >"$SECRETS/auth")
  local v reg
  for v in volume bucket; do
    reg="$(reg_of "$v")"
    api GET "/api/v1/bastions/$reg" >/dev/null 2>&1 ||
      api POST /api/v1/bastions "{\"name\":\"$reg\",\"description\":\"measurement\",\"egress\":$EGRESS}" >/dev/null
    api PATCH "/api/v1/bastions/$reg" "{\"egress\":$EGRESS}" >/dev/null
    # A new registration has the built-in figures (internal/bastion/settings/builtin.go); the run is worth nothing with others.
    api GET "/api/v1/bastions/$reg" | jq -e '.limits | .preset == "internet" and .anonymousCeiling.requestsPerSecond == 100 and
      .anonymousCeiling.burst == 2000 and .anonymousCeiling.requestsPerHour == 36000 and .slots.maxConcurrent == 64 and
      .throughput.bytesPerSecond == 200000000' >/dev/null || { api GET "/api/v1/bastions/$reg" | jq .limits >&2; die "the figures of $reg are not the built-in ones"; }
    if ! bn get secret "bastion-token-$v" >/dev/null 2>&1; then
      api POST "/api/v1/bastions/$reg/tokens" '{"ttlSeconds":172800}' |
        jq --arg n "bastion-token-$v" --arg ns "$BNS" '{apiVersion:"v1",kind:"Secret",metadata:{name:$n,namespace:$ns},stringData:{token:.token}}' |
        k apply -f - >/dev/null
    fi
    install "$v"
  done
}

# install <variant> [helm arguments]: the release with the measurement's values. The bucket's prefix and the Valkey's key prefix are
# the ones `cold` chose last.
install() {
  local v="$1"; shift
  local extra="-f $HERE/healthy-values.yaml" epoch
  if [ "$v" = bucket ]; then
    epoch="$(cat "$H/epoch" 2>/dev/null || echo 0)"
    extra="$extra --set config.bastion.cache.bucket.prefix=quader-bastion/healthy-$epoch --set config.valkey.key_prefix=healthy-$epoch"
  elif [ -e "$H/edge" ]; then
    extra="$extra --set config.bastion.main.url=https://main-edge.quader-bastion.svc --set config.bastion.main.packages_url=https://main-edge.quader-bastion.svc"
  fi
  QUADER_BASTION_HELM_EXTRA="$extra $*" "$DEV_DIR/bastion.sh" install "$v" >"$H/install-$v.log" 2>&1 || { tail -20 "$H/install-$v.log" >&2; die "bastion-$v did not install"; }
}

# cold <variant>: every replica new and every cache empty. The volume is the pod's own and goes with it; the bucket and the Valkey
# get a prefix nothing was ever written below.
cold() {
  if [ "$1" = bucket ]; then date +%s >"$H/epoch"; install bucket
  else bn rollout restart "$(workload volume)" >/dev/null; bn rollout status "$(workload volume)" --timeout=5m >/dev/null; fi
  sleep 15 # the edge's endpoints and the first handshakes
}

workload() { bn get deploy,sts -l "app.kubernetes.io/instance=bastion-$1" -o name | head -1; }

# empty_source is the second source of run 4's builds: a repository that is distributed and holds nothing.
empty_source() {
  api POST /api/v1/projects/e4/repositories '{"key":"nuget-empty","class":"local","format":"nuget"}' >/dev/null 2>&1 || true
  api PATCH /api/v1/projects/e4/repositories/nuget-empty '{"visibility":{"artifacts":"public","wiki":"public"},"bastions":["partners","partners-bucket"]}' >/dev/null
}

seed() {
  [ -x "$E4" ] || build_e4
  "$E4" seed -main "$MAIN" -ca "$CA" -token-file "$SECRETS/admin" -bastion "$(url_of volume)" -out "$H/client" \
    -registration partners,partners-bucket -nuget 1000 -only repos,reader,npm,nuget,oci
  empty_source
  api GET /v2/e4/docker-local/big/manifests/1 | jq -r '.layers[].digest' >"$H/client/blobs"
  chmod 600 "$H/client/reader-token"; cp "$H/client/reader-token" "$SECRETS/reader"
  local i t name
  for i in 0 1 2 3 4 5 6 7 8 9; do
    [ ! -s "$SECRETS/revoked-$i" ] || continue
    name="revoked-$i-$(date +%s)"
    t="$(api POST /api/v1/service-accounts/e4-reader/technical-tokens "{\"name\":\"$name\",\"description\":\"measurement\",\"ttlSeconds\":172800,\"scope\":{\"inherit\":true}}")"
    api DELETE "/api/v1/service-accounts/e4-reader/technical-tokens/$name" >/dev/null
    (umask 077; jq -r .token <<<"$t" >"$SECRETS/revoked-$i")
  done
  date +%s >"$H/revoked-at"
}

# pod <namespace> <name> <kind> <image> <env JSON> <privileged>
pod() {
  jq -n --arg ns "$1" --arg name "$2" --arg kind "$3" --arg image "$4" --argjson env "$5" --argjson priv "$6" --arg listen "127.0.0.1:$EDGE_PORT" '
    (if $priv then { privileged: true } else { allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: { drop: ["ALL"] } } end) as $sc |
    { apiVersion: "v1", kind: "Pod",
      metadata: { name: $name, namespace: $ns, labels: { "quader-dev/healthy": $kind } },
      spec: ({
        terminationGracePeriodSeconds: 5, automountServiceAccountToken: false, enableServiceLinks: false,
        nodeSelector: { "node-role.kubernetes.io/control-plane": "" },
        tolerations: [{ key: "node-role.kubernetes.io/control-plane", operator: "Exists", effect: "NoSchedule" }],
        hostAliases: [{ ip: "127.0.0.1", hostnames: ["bastion-volume.quader.localhost", "bastion-bucket.quader.localhost"] }],
        containers: [{ name: "client", image: $image, imagePullPolicy: "Never", env: $env, securityContext: $sc,
          args: ["-listen", $listen, "-to", "haproxy-ingress.ingress-controller.svc.cluster.local:443", "-target-file", "/tmp/target"],
          volumeMounts: ([{ name: "ca", mountPath: "/etc/quader-ca", readOnly: true }, { name: "h", mountPath: "/h", readOnly: true },
            { name: "t", mountPath: "/t", readOnly: true }, { name: "work", mountPath: "/work" }, { name: "tmp", mountPath: "/tmp" }]
            + (if $priv then [{ name: "lib", mountPath: "/var/lib/docker" }] else [] end)) }],
        volumes: [{ name: "ca", configMap: { name: "healthy-ca" } }, { name: "h", configMap: { name: "healthy-client" } },
          { name: "t", secret: { secretName: "healthy-tokens", defaultMode: 292 } }, { name: "work", emptyDir: {} }, { name: "tmp", emptyDir: {} }, { name: "lib", emptyDir: {} }]
      } + (if $priv then {} else { securityContext: { runAsNonRoot: true, runAsUser: 1000, runAsGroup: 1000, seccompProfile: { type: "RuntimeDefault" } } } end)) }' |
    k apply -f - >/dev/null
}

clients() {
  local want="$1" have ns i kind tokens=(--from-file="$SECRETS/reader")
  for i in 0 1 2 3 4 5 6 7 8 9; do tokens+=(--from-file="$SECRETS/revoked-$i"); done
  for i in "quader-e2e-clients:$DEV_TAG" "quader-e2e-nugetclients:$DEV_TAG" "quader-e2e-ociclients-docker:$DEV_TAG"; do
    docker image inspect "$i" >/dev/null 2>&1 || die "the image $i is not in the local Docker"
    kind load docker-image "$i" --name "$CLUSTER" --nodes "${CLUSTER}-control-plane" >/dev/null 2>&1 || die "kind load $i failed"
  done
  k apply -f - >/dev/null <<<'{"apiVersion":"v1","kind":"Namespace","metadata":{"name":"quader-e2e-clients","labels":{"app.kubernetes.io/part-of":"quader-dev","pod-security.kubernetes.io/enforce":"privileged"}}}'
  for ns in "$NS" "$CNS"; do
    k -n "$ns" create configmap healthy-ca --from-file=ca.crt="$CA" --dry-run=client -o yaml | k apply --server-side --force-conflicts -f - >/dev/null
    k -n "$ns" create configmap healthy-client --from-file="$H/client/npm/package.json" --from-file="$H/client/npm/package-lock.json" \
      --from-file="$H/client/nuget/e4.csproj" --from-file="$H/client/blobs" --from-file="$HERE/healthy-client.sh" --dry-run=client -o yaml |
      k apply --server-side --force-conflicts -f - >/dev/null
    k -n "$ns" create secret generic healthy-tokens "${tokens[@]}" --dry-run=client -o yaml |
      k apply --server-side --force-conflicts -f - >/dev/null
  done
  have="$(kn get pods -l quader-dev/healthy=npm -o name | wc -l | tr -d ' ')"
  for ((i = want; i < have; i++)); do kn delete pod "healthy-npm-$i" >/dev/null & done; wait
  for ((i = have; i < want; i++)); do
    pod "$NS" "healthy-npm-$i" npm "quader-e2e-clients:$DEV_TAG" '[{"name":"NODE_EXTRA_CA_CERTS","value":"/etc/quader-ca/ca.crt"},{"name":"CURL_CA_BUNDLE","value":"/etc/quader-ca/ca.crt"}]' false
  done
  for i in 0 1 2 3 4; do pod "$NS" "healthy-nuget-$i" nuget "quader-e2e-nugetclients:$DEV_TAG" '[{"name":"QUADER_CA_FILE","value":"/etc/quader-ca/ca.crt"},{"name":"SSL_CERT_FILE","value":"/tmp/quader-ca/bundle.crt"}]' false; done
  pod "$CNS" healthy-docker docker "quader-e2e-ociclients-docker:$DEV_TAG" \
    "[{\"name\":\"QUADER_CA_FILE\",\"value\":\"/etc/quader-ca/ca.crt\"},{\"name\":\"QUADER_REGISTRY_HOSTS\",\"value\":\"bastion-volume.quader.localhost:$EDGE_PORT bastion-bucket.quader.localhost:$EDGE_PORT\"}]" true
  for kind in npm nuget; do kn wait --for=condition=Ready pod -l "quader-dev/healthy=$kind" --timeout=3m >/dev/null; done
  cn wait --for=condition=Ready pod/healthy-docker --timeout=3m >/dev/null
  until cn exec healthy-docker -- docker info >/dev/null 2>&1; do sleep 1; done
  for i in 0 1 2 3 4; do until kn exec "healthy-nuget-$i" -- test -f /tmp/quader-ca/ready; do sleep 1; done; done
}

# ── the record of a run ──────────────────────────────────────────────────────

# sample <round>: the counters quader_bastion_* of every pod of the main installation and of the Bastions, and the Bastions' addresses.
sample() {
  local round="$1" now pods p ns name pids=()
  now="$(date +%s)"
  pods="$({ kn get pods -l "$MAIN_PODS" --field-selector=status.phase=Running -o name | sed "s|^pod/|$NS |"
    bn get pods -l app.kubernetes.io/component=bastion --field-selector=status.phase=Running -o name | sed "s|^pod/|$BNS |"; } 2>/dev/null)" || true
  while read -r ns name; do
    [ -n "$name" ] || continue
    { k get --request-timeout=8s --raw "/api/v1/namespaces/$ns/pods/https:$name:8081/proxy/metrics" 2>/dev/null |
      awk -v r="$round" -v t="$now" -v p="$name" '/^quader_bastion_[a-z_]*_total\{/ { v = $NF; sub(/ [^ ]*$/, ""); print r "\t" t "\t" p "\t" $0 "\t" v }' \
      >"$D/tmp-$round-$name"; } &
    pids+=($!)
  done <<<"$pods"
  for p in "${pids[@]}"; do wait "$p" || true; done
  printf '%s\t%s\t%s\n' "$now" "$(free_mib)" "$(sysctl -n vm.loadavg 2>/dev/null | tr -d '{}' || cut -d' ' -f1-3 /proc/loadavg)" >>"$D/machine.tsv"
  for p in "$D/tmp-$round"-*; do [ ! -e "$p" ] || { cat "$p" >>"$D/samples.tsv"; rm "$p"; }; done
  bn get pods -l app.kubernetes.io/component=bastion -o jsonpath="{range .items[*]}$now{\"\t\"}{.metadata.name}{\"\t\"}{.status.podIP}{\"\n\"}{end}" >>"$D/bastion-pods.tsv" 2>/dev/null || true
}

# machine: the load average of this machine and the memory Docker's virtual machine has left, of which the nodes see the whole.
free_mib() { docker exec "${CLUSTER}-control-plane" awk '/^MemAvailable/ { print int($2 / 1024) }' /proc/meminfo; }
machine() { printf '%s, %s MiB free\n' "$(uptime | sed 's/^ *//')" "$(free_mib)"; }

sampler() { local r=1; while :; do sample "$r"; r=$((r + 1)); sleep "$((10 - $(date +%s) % 10))"; done; }

# follower: one `kubectl logs -f` per pod, started again when it breaks; `e4 windows` counts a repeated line once.
follower() {
  trap 'kill $(jobs -p) 2>/dev/null; exit 0' TERM
  local ns sel dir name f
  while :; do
    while IFS='|' read -r ns sel dir; do
      for name in $(k -n "$ns" get pods -l "$sel" --field-selector=status.phase=Running -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
        f="$D/$dir/$name.log"
        if [ -e "$f.pid" ] && kill -0 "$(cat "$f.pid")" 2>/dev/null; then continue; fi
        kubectl --context "$CTX" -n "$ns" logs -f --since-time="$SINCE" "$name" >>"$f" 2>>"$D/follower.err" & # not k: its shell would outlive the kill
        echo $! >"$f.pid"
      done
    done < <(echo "$NS|$MAIN_PODS|main"; [ "${BASTION_LOGS:-0}" = 0 ] || echo "$BNS|app.kubernetes.io/component=bastion|bastion")
    sleep 2 &
    wait $!
  done
}

# uncached <registration>: the bytes its usage reports name as read from the main installation, as the usage store holds them (the
# hour's rows repeat the five minutes').
uncached() {
  kn exec "$(kn get cluster quader-db -o jsonpath='{.status.currentPrimary}')" -c postgres -- psql -U postgres -d quader -Atc \
    "SELECT coalesce(sum(uncached_bytes), 0) FROM quader.usage_bucket WHERE granularity = '5m' AND place = 'bastion:$(api GET "/api/v1/bastions/$1" | jq -r .id)'"
}

record_begin() {
  D="$H/runs/$1-$(date +%Y%m%d-%H%M%S)"; mkdir -p "$D/main" "$D/bastion" "$D/clients"
  REG="$2"
  SINCE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  machine >"$D/uptime"; uncached "$REG" >"$D/uncached"
  sample 0
  sampler & SAMPLER=$!
  follower & FOLLOWER=$!
  trap 'kill $SAMPLER $FOLLOWER 2>/dev/null || true' EXIT
  sleep 3
  log "run $1: recording into $D"
}

record_end() {
  sleep "$SETTLE"
  kill "$SAMPLER" 2>/dev/null || true; wait "$SAMPLER" 2>/dev/null || true
  sample 999999
  kill "$FOLLOWER" 2>/dev/null || true; wait "$FOLLOWER" 2>/dev/null || true
  trap - EXIT
  uncached "$REG" >>"$D/uncached"; machine >>"$D/uptime"
  "$E4" windows -dir "$D" -label "$(basename "$D")" -registration "$REG" -distributed "$DISTRIBUTED" |
    jq --argjson reported "$(awk 'NR == 1 { a = $1 } END { print $1 - a }' "$D/uncached")" \
      '. + { bytesReported: $reported, reportOffPercent: (if .bytesByMetric > 0 then (($reported - .bytesByMetric) / .bytesByMetric * 1000 | round / 10) else null end) }' |
    tee "$D/result.json"
  log "the machine before and after:"; cat "$D/uptime" >&2
  awk -F'\t' 'NR == 1 || $2 < m { m = $2 } { split($3, l, " "); if (l[1] > x) x = l[1] } END { printf "  least memory free %d MiB, highest load average %s\n", m, x }' "$D/machine.tsv" | tee -a "$D/uptime" >&2
  log "commands: client job, number, failed, mean seconds"
  awk -F'\t' '$1 == "done" { next } { f = FILENAME; sub(/.*\//, "", f); sub(/-[0-9]+\.tsv$/, "", f); n[f]++; s[f] += $2; if ($3 != 0) { b[f]++; w[f " " $4]++ } }
    END { for (f in n) printf "%s\t%d\t%d\t%.2f\n", f, n[f], b[f], s[f] / n[f]; for (x in w) printf "  failed %s\t%d\n", x, w[x] }' "$D"/clients/*.tsv | sort | tee "$D/commands.tsv" >&2
}

# start <namespace> <pod> <job> <arguments of healthy-client.sh>: the job runs in the pod without this machine.
JOBS=()
start() {
  local ns="$1" p="$2" job="$3"; shift 3
  JOBS+=("$ns/$p/$job")
  k -n "$ns" exec "$p" -- env "NUGET_PACKAGES_KEPT=${KEPT:-1000000}" sh -c 'setsid nohup sh /h/healthy-client.sh "$@" >/dev/null 2>&1 &' - "$job" "$@" &
}

# collect <seconds>: waits for the jobs, at most so long, and takes their results.
collect() {
  local limit=$(($(date +%s) + $1)) j ns p job
  for j in "${JOBS[@]}"; do
    IFS=/ read -r ns p job <<<"$j"
    until k -n "$ns" exec "$p" -- grep -qx 'done' "/work/$job.tsv" 2>/dev/null; do
      [ "$(date +%s)" -lt "$limit" ] || { log "the job $job has not ended"; break; }
      sleep 3
    done
    k -n "$ns" exec "$p" -- cat "/work/$job.tsv" >"$D/clients/$job.tsv" 2>/dev/null || true
    k -n "$ns" exec "$p" -- cat "/work/$job.lastfail" >"$D/clients/$job.lastfail" 2>/dev/null || rm -f "$D/clients/$job.lastfail"
    k -n "$ns" exec "$p" -- rm -f "/work/$job.tsv" "/work/$job.lastfail" # its "done" would end the next run's collect at once
  done
  JOBS=()
}

# npm_load <clients> <URL> <start> <until> <times> <pause>: every second client anonymous, each in its own pod.
npm_load() {
  local i
  for ((i = 0; i < $1; i++)); do
    if [ $((i % 2)) = 0 ]; then start "$NS" "healthy-npm-$i" "npm-anonymous-$i" npm "$2" npm-local - "$3" "$4" "$5" "$6"
    else start "$NS" "healthy-npm-$i" "npm-token-$i" npm "$2" npm-local /t/reader "$3" "$4" "$5" "$6"; fi
  done
}

run() {
  local n="$1" v="$2" seconds="${3:-}" want="${4:-}" url reg t0 i s far=9999999999
  url="$(url_of "$v")"; reg="$(reg_of "$v")"
  case "$n" in
    1)
      seconds="${seconds:-600}"; want="${want:-10}"
      cold "$v"
      record_begin "1-cold-$v" "$reg"
      t0=$(($(date +%s) + 8)); npm_load "$want" "$url" "$t0" "$far" 2 3
      collect 600
      s=$((t0 + seconds - $(date +%s) - SETTLE)); [ "$s" -le 0 ] || sleep "$s" ;;
    2)
      seconds="${seconds:-1500}"; want="${want:-10}"
      record_begin "2-rollout-$v" "$reg"
      t0=$(($(date +%s) + 8)); npm_load "$want" "$url" "$t0" "$((t0 + seconds))" 0 0
      sleep $((seconds >= 600 ? 128 : 15))
      step() { log "$1"; printf '%s\t%s\n' "$(date +%s)" "$1" >>"$D/steps.tsv"; }
      step "restart of the Bastion"; bn rollout restart "$(workload "$v")" >/dev/null; bn rollout status "$(workload "$v")" --timeout=10m >/dev/null
      step "restart of the main installation's packages"; kn rollout restart deploy/quader-packages >/dev/null; kn rollout status deploy/quader-packages --timeout=10m >/dev/null
      step "three replicas"; install "$v" --set replicaCount=3
      step "two replicas"; install "$v" --set replicaCount=2
      step "every step done"
      collect $((t0 + seconds + 180 - $(date +%s))) ;;
    3)
      seconds="${seconds:-3900}"; want="${want:-20}"
      record_begin "3-ci-$v" "$reg"
      t0=$(($(date +%s) + 10)); npm_load "$want" "$url" "$t0" "$((t0 + seconds))" 0 2
      start "$CNS" healthy-docker docker-0 docker "$url" docker-local /t/reader "$t0" "$((t0 + seconds))" 0 2
      collect $((seconds + 180)) ;;
    4)
      seconds="${seconds:-900}"; want="${want:-20}" # and half as many again with a revoked token
      kn get pod "healthy-npm-$((want + want / 2 - 1))" >/dev/null || die "run 4 needs healthy.sh clients $((want + want / 2))"
      record_begin "4-mistakes-$v" "$reg"
      t0=$(($(date +%s) + 10))
      for ((i = 0; i < want; i++)); do start "$NS" "healthy-npm-$i" "npm-wrongname-$i" npm "$url" npm-locl - "$t0" "$((t0 + seconds))" 0 2; done
      for ((i = 0; i < want / 2; i++)); do start "$NS" "healthy-npm-$((want + i))" "npm-revoked-$i" npm "$url" npm-local "/t/revoked-$i" "$t0" "$((t0 + seconds))" 0 2; done
      for ((i = 0; i < 5; i++)); do KEPT=50 start "$NS" "healthy-nuget-$i" "nuget-twosources-$i" nuget "$url" nuget-local,nuget-empty - "$t0" "$((t0 + seconds))" 0 2; done
      collect $((seconds + 180)) ;;
    5)
      [ "$v" = volume ] && [ -e "$H/edge" ] || die "run 5 needs healthy.sh edge-up and is for volume"
      seconds="${seconds:-600}"; want="${want:-64}"
      local pods what token; pods="$(kn get pods -l quader-dev/healthy=npm -o name | wc -l | tr -d ' ')"
      for what in cut full; do
        record_begin "5-$what-$v" "$reg"
        t0=$(($(date +%s) + 10))
        for ((i = 0; i < want; i++)); do
          token=-; [ $((i % 2)) = 0 ] || token=/t/reader
          start "$NS" "healthy-npm-$((i % pods))" "blob-$what-$i" "$what" "$url" docker-local "$token" "$t0" "$((t0 + seconds / 2))" 0 0
          [ $((i % 16)) != 15 ] || wait_execs
        done
        collect $((seconds / 2 + 300))
        record_end
      done
      return ;;
    *) die "run 1 to 5, not '$n'" ;;
  esac
  record_end
}

# wait_execs lets the `kubectl exec` of the last jobs return; the sampler and the follower go on.
wait_execs() { local p; for p in $(jobs -p); do [ "$p" = "$SAMPLER" ] || [ "$p" = "$FOLLOWER" ] || wait "$p" || true; done; }

# restore <variant>: NuGet asks a feed without its credential first and again with it; only a feed nobody reads anonymously shows that.
restore() {
  local v="$1" url t0 state from to
  url="$(url_of "$v")"
  api PUT /api/v1/projects/e4/visibility '{"level":"private"}' >/dev/null
  cold "$v"
  for state in cold warm; do
    # The first half of a signed-in restore comes without its credential and takes the address's anonymous burst; at 50 a second it is
    # full again after 50 s, and without the pause the warm restore is refused.
    [ "$state" = cold ] || sleep 60
    BASTION_LOGS=1 record_begin "restore-$state-$v" "$(reg_of "$v")"
    from="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    t0=$(($(date +%s) + 3)); KEPT="${KEPT:-1000000}" start "$NS" healthy-nuget-0 "nuget-restore-0" nuget "$url" nuget-local /t/reader "$t0" 9999999999 1 0
    collect 620
    to="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    SETTLE=12 record_end >/dev/null
    cat "$D"/main/*.log >"$D/main.log"; cat "$D/bastion/bastion-$v"*.log >"$D/bastion.log"
    "$E4" tally -label "restore-$state" -bastion-log "$D/bastion.log" -main-log "$D/main.log" -from "$from" -to "$to" -path-prefix /api/nuget/ | tee "$D/tally.json"
  done
  api PUT /api/v1/projects/e4/visibility '{"level":"public"}' >/dev/null
  "$E4" seed -main "$MAIN" -ca "$CA" -token-file "$SECRETS/admin" -bastion "$(url_of volume)" -out "$H/client" -registration partners,partners-bucket -only repos
  empty_source
}

edge_up() {
  k apply -f "$HERE/healthy-edge.yaml" >/dev/null
  kn wait --for=condition=Ready certificate/quader-healthy-edge-tls --timeout=2m >/dev/null
  kn get ingress quader -o json | jq --arg h main-edge.quader-bastion.svc '
    { apiVersion, kind, metadata: { name: "quader-healthy-edge", namespace: .metadata.namespace, labels: { "app.kubernetes.io/part-of": "quader-healthy" },
        annotations: (.metadata.annotations // {} | with_entries(select(.key | startswith("meta.helm.sh") or startswith("kubectl.kubernetes.io") | not))) },
      spec: { ingressClassName: .spec.ingressClassName, tls: [{ hosts: [$h], secretName: "quader-healthy-edge-tls" }], rules: [.spec.rules[0] | .host = $h] } }' | k apply -f - >/dev/null
  base_urls '. + ["https://main-edge.quader-bastion.svc"] | unique'
  touch "$H/edge"; install volume
}

edge_down() {
  rm -f "$H/edge"; install volume
  base_urls '. - ["https://main-edge.quader-bastion.svc"]'
  kn delete ingress quader-healthy-edge --ignore-not-found >/dev/null
  k delete -f "$HERE/healthy-edge.yaml" --ignore-not-found >/dev/null
}

# base_urls <jq filter>: changes server.additional_base_urls of the main installation's release and nothing else.
base_urls() {
  local urls
  urls="$(helm --kube-context "$CTX" -n "$NS" get values quader -o json | jq -c ".config.server.additional_base_urls // [] | $1")"
  helm --kube-context "$CTX" upgrade quader "$REPO_ROOT/deploy/helm/quader" -n "$NS" --reuse-values --force-conflicts \
    --set-json "config.server.additional_base_urls=$urls" --wait --timeout 10m >"$H/main-upgrade.log" 2>&1 || { tail -20 "$H/main-upgrade.log" >&2; die "the main installation did not upgrade"; }
}

memory() {
  docker stats --no-stream --format '{{.Name}}\t{{.MemUsage}}' | sort
  docker run --rm --pull never --entrypoint sh "quader-e2e-clients:$DEV_TAG" -c 'grep -E "MemTotal|MemAvailable|SwapFree" /proc/meminfo'
  local n
  for n in $(kn get pods -l quader-dev/healthy -o jsonpath='{.items[*].metadata.name}'); do
    printf '%s peak MiB %s\n' "$n" "$(kn exec "$n" -- sh -c 'echo $(($(cat /sys/fs/cgroup/memory.peak) / 1048576))')"
  done
}

case "${1:-}" in
  setup | seed | memory) "$1" ;;
  clients) clients "${2:?how many npm client pods}" ;;
  run) shift; run "$@" ;;
  restore) restore "${2:?volume or bucket}" ;;
  edge-up) edge_up ;;
  edge-down) edge_down ;;
  *) die "usage: healthy.sh setup | seed | clients <n> | run <1-5> <volume|bucket> [seconds] [clients] | edge-up | edge-down | restore <volume|bucket> | memory" ;;
esac
