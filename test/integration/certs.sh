#!/usr/bin/env bash
# Creates the throwaway CA and the server certificates of the integration stack.
#
#   certs.sh [dir]                      create the CA and every certificate (default dir .dev/integration/certs)
#   certs.sh --issue <service> [dir] [days]
#                                       re-issue one service's certificate in place, signed by the existing CA
#                                       (used by rotate-cert.sh); days defaults to 365
#
# Layout of the directory (one CA, one certificate per service, all with the same SANs):
#   ca.crt  ca.key                      the CA; ca.crt is what QUADER_TEST_CA_FILE points to
#   server.crt  server.key              Valkey data nodes and Sentinels
#   postgres.crt  postgres.key          PostgreSQL
#   pgbouncer.crt  pgbouncer.key        PgBouncer (client side)
#   s3.crt  s3.key                      the SeaweedFS S3 gateway
# The SANs cover localhost, 127.0.0.1, ::1 and the compose service names, so the same certificate
# verifies from the host (127.0.0.1) and between containers (service name).
#
# Creating is idempotent: an existing set that is complete and still valid for 30 days is kept. When
# it creates new material it prints "certs: generated" on stdout, so the caller can recreate
# containers that hold the old certificates. The keys are world-readable on purpose: the containers
# run as other users and the material protects nothing but a local test stack.
set -euo pipefail

# openssl is never the host's: it runs from OPENSSL_IMAGE (tools/versions.env) in a container that mounts
# nothing. The CA goes in on stdin, the new material comes out as a tar stream on stdout, and this script writes
# every file. A bind mount of the certificate directory failed under load: Docker Desktop's file sharing still
# held a name the host had just removed, and openssl's fopen(ca.srl, "w") in the next container failed with
# "No such file or directory".
repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
set -a
# shellcheck source=/dev/null
. "$repo/tools/versions.env"
set +a
command -v docker >/dev/null 2>&1 || { echo "certs.sh: docker is required (openssl runs from $OPENSSL_IMAGE)" >&2; exit 1; }
in_image() { docker run --rm -i --entrypoint sh "$OPENSSL_IMAGE" -euc "$@"; }

services="server postgres pgbouncer s3"

# Runs in the image as: mint <new|ca> <days> <service>...; with "ca", stdin holds ca.crt and ca.key. Writes a tar
# of the new CA (with "new") and of each service's key and certificate to stdout. A failing openssl call ends it
# with openssl's own message on stderr.
# shellcheck disable=SC2016 # expanded by the container's sh
mint_script='
mode="$1" days="$2"; shift 2
cd "$(mktemp -d)"
ossl() {
  openssl "$@" 2>log || { echo "certs.sh: openssl $1 failed:" >&2; cat log >&2; exit 1; }
}
if [ "$mode" = new ]; then
  ossl genrsa -out ca.key 2048
  # keyUsage: Python 3.13 and newer refuse a CA without it.
  ossl req -x509 -new -key ca.key -sha256 -days 365 -subj "/CN=quader integration CA" \
    -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" -out ca.crt
  out="ca.key ca.crt"
else
  awk "/-BEGIN CERTIFICATE-/ { f = \"ca.crt\" } /-BEGIN .*PRIVATE KEY-/ { f = \"ca.key\" } f { print > f }"
  [ -s ca.crt ] && [ -s ca.key ] || { echo "certs.sh: ca.crt or ca.key holds no PEM block" >&2; exit 1; }
  out=""
fi
for name; do
  cat > "$name.cnf" <<CNF
[req]
distinguished_name = dn
req_extensions = ext
prompt = no
[dn]
CN = quader-integration-$name
[ext]
subjectAltName = @alt
extendedKeyUsage = serverAuth, clientAuth
keyUsage = digitalSignature, keyEncipherment
[alt]
DNS.1 = localhost
DNS.2 = postgres
DNS.3 = pgbouncer
DNS.4 = valkey
DNS.5 = valkey-primary
DNS.6 = valkey-replica
DNS.7 = valkey-sentinel-1
DNS.8 = valkey-sentinel-2
DNS.9 = valkey-sentinel-3
DNS.10 = seaweedfs
IP.1 = 127.0.0.1
IP.2 = ::1
CNF
  ossl genrsa -out "$name.key" 2048
  ossl req -new -key "$name.key" -config "$name.cnf" -out "$name.csr"
  ossl x509 -req -in "$name.csr" -CA ca.crt -CAkey ca.key -CAcreateserial -days "$days" -sha256 \
    -extfile "$name.cnf" -extensions ext -out "$name.crt"
  out="$out $name.key $name.crt"
done
tar -c -f - $out
'

# mint <new|ca> <days> <service>...: runs mint_script and moves each file it made into the current directory by
# rename, keys before certificates, so a reader never sees a half-written file.
mint() {
  local f files=""
  [ "$1" = new ] && files="ca.key ca.crt"
  for f in "${@:3}"; do files="$files $f.key $f.crt"; done
  tmp="$(mktemp -d .new.XXXXXX)"
  trap 'rm -rf "$tmp"' EXIT
  if [ "$1" = new ]; then
    in_image "$mint_script" mint "$@" < /dev/null > "$tmp/out.tar"
  else
    cat ca.crt ca.key | in_image "$mint_script" mint "$@" > "$tmp/out.tar"
  fi
  tar -x -f "$tmp/out.tar" -C "$tmp"
  for f in $files; do
    [ -s "$tmp/$f" ] || { echo "certs.sh: openssl made no $f in $PWD" >&2; exit 1; }
  done
  chmod 0644 "$tmp"/*.crt "$tmp"/*.key
  [ "$1" != new ] || chmod 0600 "$tmp/ca.key"
  for f in $files; do mv -f "$tmp/$f" "$f"; done
}

if [ "${1:-}" = "--issue" ]; then
  svc="${2:?usage: certs.sh --issue <service> [dir] [days]}"
  case " $services " in *" $svc "*) ;; *) echo "certs.sh: unknown service '$svc' (one of: $services)" >&2; exit 2 ;; esac
  dir="${3:-.dev/integration/certs}"
  days="${4:-365}"
  dir="$(cd "$dir" && pwd)"
  cd "$dir"
  [ -f ca.crt ] && [ -f ca.key ] || { echo "certs.sh: no CA in $dir; run certs.sh first" >&2; exit 1; }
  mint ca "$days" "$svc"
  exit 0
fi

dir="${1:-.dev/integration/certs}"
mkdir -p "$dir"
dir="$(cd "$dir" && pwd)"
cd "$dir"

# The set is kept when the CA and every service's key and certificate are there and each certificate is valid
# for 30 more days; one container reads all certificates from stdin.
# shellcheck disable=SC2016 # expanded by the container's sh
check_script='
cd "$(mktemp -d)"
awk "/-BEGIN CERTIFICATE-/ { n++ } n { print > (\"c\" n) }"
[ "$(ls | wc -l)" -eq "$1" ]
for f in c*; do openssl x509 -checkend "$2" -noout -in "$f" >/dev/null; done
'
complete=1 count=0
for s in $services; do
  [ -s "$s.crt" ] && [ -s "$s.key" ] || complete=0
  count=$((count + 1))
done
if [ "$complete" = 1 ] && [ -s ca.crt ] && [ -s ca.key ]; then
  if for s in $services; do cat "$s.crt"; done | in_image "$check_script" check "$count" $((30 * 86400)) 2>/dev/null; then
    exit 0
  fi
fi

# shellcheck disable=SC2086 # $services splits on purpose
mint new 365 $services
echo "certs: generated"
