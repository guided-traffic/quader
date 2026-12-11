#!/usr/bin/env bash
# The image scanner of the UI development profile (Q-ARCH-1064): what the owner looks at behaves as the product does, so an image
# stored on the profile is scanned for vulnerabilities as R-VULN-050 says. serve.sh runs it; nobody needs to call it by hand.
#
#   scanners.sh prepare   the pair of vuln-scanner-grype and the configuration of its two processes (the role scanner of the kind grype
#                         and the loader of its database, the kind grype-db: the chart's two containers of the pod); serve.sh then
#                         starts both processes beside quader and ends them with it
#   scanners.sh database  waits for quader, signs in as the break-glass account and starts the task vuln-sync-grype-db once, which
#                         makes upstream/scanner-grype hold the database (Grype's archive of about 218 MB from grype.anchore.io the
#                         first time, a check of its listing after that); serve.sh runs it in the background
#   scanners.sh pair <name> <file>  a pair of a scanner unit from the instance's CA (malware.sh issues the malware units' with it)
#
# UI_SCANNERS=0 runs none: config.sh then writes no scan listener and no scanner's address, and the profile's images say "No database"
# or "No scanner" (R-VULN-039). The render runs set it (renders.sh): their screens' scanner replicas are rows the seed writes.
#
# The processes are quader's, built from the working tree for this machine (serve.sh), with the configuration the chart gives a scanner
# pod. The tool is the default, Grype (R-VULN-057): vulnerabilities.images.binary is quader-grype, which serve.sh builds from
# cmd/quader-grype for this machine, as the release image builds it for Linux (ADR-373); it reaches no network. The pair is issued by the
# instance's own CA (certs/ca.key of up.sh) for vuln-scanner-grype.quader.test and 127.0.0.1; quader keeps presenting certs/server.crt
# (localhost), which the scanner admits by that name. Everything listens on 127.0.0.1 only.
#
# What it keeps: <state>/scanners (the pair, the configurations, the logs, the scanner's spool and the database's copy, which Grype's
# import makes about 3.8 GB of the archive, measured on 2026-12-11 with Grype's own command, in 91 to 122 s; the repository
# upstream/scanner-grype holds the archive in the instance's S3 store). The profile itself was not measured with Grype. The malware
# scanner is malware.sh's (Q-ARCH-1065); `scanners.sh pair` issues its pairs.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"
set -a
# shellcheck disable=SC1091
. tools/versions.env
set +a
# shellcheck source=deploy/ui-dev/instance.sh
. deploy/ui-dev/instance.sh
ui_instance "$root"
state="$UI_STATE"
dir="$state/scanners"
name=vuln-scanner-grype.quader.test

# pair <name> <file>: the certificate of a scanner unit from the instance's CA, <dir>/<file>.crt and .key for <name> and 127.0.0.1, issued
# once and again when the CA is newer; serverAuth and clientAuth, as the chart's pairs of the scanner units.
pair() {
  local cn="$1" f="$2"
  if [ -f "$dir/$f.crt" ] && [ "$dir/$f.crt" -nt "$state/certs/ca.crt" ]; then
    return 0
  fi
  cat > "$dir/$f.cnf" <<CNF
[req]
distinguished_name = dn
req_extensions = ext
prompt = no
[dn]
CN = $cn
[ext]
subjectAltName = DNS:$cn, IP:127.0.0.1
extendedKeyUsage = serverAuth, clientAuth
keyUsage = digitalSignature, keyEncipherment
CNF
  openssl() { docker run --rm --user "$(id -u):$(id -g)" -v "$dir:$dir" -v "$state/certs:$state/certs:ro" -w "$dir" "$OPENSSL_IMAGE" "$@"; }
  openssl genrsa -out "$f.key" 2048 2>/dev/null
  openssl req -new -key "$f.key" -config "$f.cnf" -out "$f.csr"
  openssl x509 -req -in "$f.csr" -CA "$state/certs/ca.crt" -CAkey "$state/certs/ca.key" -CAcreateserial -CAserial "$f.srl" \
    -days 365 -sha256 -extfile "$f.cnf" -extensions ext -out "$f.crt" 2>/dev/null
  chmod 0600 "$dir/$f.key"
  rm -f "$dir/$f.csr" "$dir/$f.cnf" "$dir/$f.srl"
}

# config <kind> <ops port>: the configuration of one of the two processes.
config() {
  local kind="$1" ops="$2" file="$dir/$1.yaml"
  cat > "$file.tmp" <<YAML
# Written by deploy/ui-dev/scanners.sh at every start of the UI development profile, so edit the script, not this file.
process:
  scanner_kind: $kind
server:
  listen: 127.0.0.1:$UI_VULN_PORT
  ops_listen: 127.0.0.1:$ops
  tls:
    certificates:
      - cert_file: "$dir/grype.crt"
        key_file: "$dir/grype.key"
  internal_tls:
    ca_file: "$state/certs/ca.crt"
storage:
  spool:
    dir: "$dir/spool"
vulnerabilities:
  images:
    binary: "$state/bin/quader-grype"
    scanner:
      # quader presents certs/server.crt, which lists localhost.
      client_name: localhost
    registry:
      url: https://127.0.0.1:$UI_SCAN_PORT
    database:
      dir: "$dir/scanner-db"
YAML
  mv "$file.tmp" "$file"
}

prepare() {
  [ "${UI_SCANNERS:-1}" != 0 ] || return 0
  mkdir -p "$dir/spool" "$dir/tmp" "$dir/scanner-db"
  pair "$name" grype
  config grype "$UI_VULN_OPS_PORT"
  config grype-db "$UI_VULN_DB_OPS_PORT"
}

# database: the task vuln-sync-grype-db once, as an administrator does with "Fetch the image database now" (R-VULN-045).
database() {
  [ "${UI_SCANNERS:-1}" != 0 ] || return 0
  local base="https://127.0.0.1:$UI_BACKEND_PORT" origin="https://localhost:$UI_WEB_PORT" jar i
  for ((i = 0; i < 600; i++)); do
    curl -skf -o /dev/null "https://127.0.0.1:$UI_OPS_PORT/readyz" && break
    sleep 1
  done
  jar="$(mktemp)"
  curl -sk -c "$jar" -o /dev/null -H "Origin: $origin" -H 'Content-Type: application/json' \
    --data "{\"username\":\"admin\",\"password\":\"$(cat "$state/secrets/break-glass-password")\"}" "$base/auth/local/login"
  curl -sk -b "$jar" -o /dev/null -w 'scanners: vuln-sync-grype-db started (%{http_code})\n' -X POST -H "Origin: $origin" \
    -H "X-CSRF-Token: $(awk '$6 ~ /csrf/ {print $7}' "$jar" | head -n 1)" "$base/api/v1/system/tasks/vuln-sync-grype-db/run"
  rm -f "$jar"
}

case "${1:-}" in
  prepare) prepare ;;
  pair) mkdir -p "$dir"; pair "$2" "$3" ;;
  database) database ;;
  *) echo "usage: scanners.sh prepare | database | pair <name> <file>" >&2; exit 2 ;;
esac
