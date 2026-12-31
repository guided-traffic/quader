#!/bin/sh
# The one-shot service init of deploy/compose/compose.yaml: it runs as root in the openssl image before every other service, at every
# `docker compose up`, and writes everything the stack needs into the volume secrets, one directory per service, owned by that service's
# user and readable by nothing else:
#
#   ca/                         the stack's own CA (ca.crt, ca.key); only this service mounts it
#   quader/                     Quader's pair, the CA, the login quader_app, Valkey's and S3 credentials, the key ring, the first administrator's password
#   migrate/                    the login quader, which owns the schema, for the one-shot service migrate
#   vuln-scanner-grype/         the pair of the image scanner and of its database's loader
#   malware-scanner-clamav/     the pair of the malware scanner (profile malware-scan)
#   malware-updater-freshclam/  the pair of the signature updater (profile malware-scan)
#   postgres/                   PostgreSQL's pair, the passwords of the superuser postgres and of quader and quader_app
#   valkey/                     Valkey's pair and its requirepass line
#   s3/                         Silo's pair, its root credentials and Quader's access key
#
# What exists is kept: a secret is generated once, a certificate again only when it ends within 30 days, names other hosts than it should,
# or was not signed by the CA. Quader reads its new pair within 10 seconds without a restart; PostgreSQL, Valkey and Silo read theirs when
# they start, so the script names them when it renewed one. It prints no secret.
#
#   init.sh setup           the above (the service's default command)
#   init.sh admin-password  prints the first administrator's password, for `docker compose run --rm --no-deps -T init admin-password`
#   init.sh ca              prints the CA certificate, for a client that has to trust the stack
set -eu

S=/secrets
QUADER_UID=65532    # the user of the Quader image (distroless nonroot)
PG_UID=999          # postgres of the PostgreSQL image
VALKEY_UID=999      # valkey of the Valkey image; its group is 1000
VALKEY_GID=1000
S3_UID=1000         # the user compose.yaml runs Silo as
DAYS=397            # what browsers accept for a server certificate
RENEW=2592000       # 30 days

case "${1:-setup}" in
  admin-password) cat "$S/quader/break-glass/password"; exit 0 ;;
  ca) cat "$S/ca/ca.crt"; exit 0 ;;
  setup) ;;
  *) echo "usage: init.sh setup | admin-password | ca" >&2; exit 64 ;;
esac

umask 077

# secret <file> <bytes>: a random secret of letters and digits, so that no program reads its first character as an option, written once.
secret() {
  [ -s "$1" ] && return 0
  mkdir -p "$(dirname "$1")"
  head -c "$2" /dev/urandom | base64 | tr -d '\n=' | tr '+/' 'xy' > "$1.tmp"
  mv "$1.tmp" "$1"
}

# ca: the CA of the stack, ten years, created once.
ca() {
  mkdir -p "$S/ca"
  [ -s "$S/ca/ca.crt" ] && [ -s "$S/ca/ca.key" ] && return 0
  openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$S/ca/ca.key" 2>/dev/null
  openssl req -x509 -new -key "$S/ca/ca.key" -sha256 -days 3650 -subj "/CN=Quader compose CA" \
    -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" -out "$S/ca/ca.crt"
  echo "init: created the CA of the stack"
  first=1
}

first=""
renewed=""

# pair <dir> <uid:gid> <name> <san>...: <dir>/tls.crt and tls.key for the DNS names given (the first is the subject), server and client
# authentication, and <dir>/ca.crt, owned by the service's user. Issued again when missing, ending within 30 days, naming other hosts or
# not from the CA.
pair() {
  d="$1" owner="$2" cn="$3"
  shift 3
  sans="DNS:$cn"
  for n; do
    case "$n" in
      *[!0-9.]*) sans="$sans,DNS:$n" ;;
      *) sans="$sans,IP:$n" ;;
    esac
  done
  mkdir -p "$d"
  if [ -s "$d/tls.crt" ] && [ -s "$d/tls.key" ] && [ "$(cat "$d/sans" 2>/dev/null)" = "$sans" ] &&
    openssl x509 -in "$d/tls.crt" -noout -checkend "$RENEW" >/dev/null 2>&1 &&
    openssl verify -CAfile "$S/ca/ca.crt" "$d/tls.crt" >/dev/null 2>&1; then
    cp "$S/ca/ca.crt" "$d/ca.crt"
    return 0
  fi
  openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$d/tls.key.tmp" 2>/dev/null
  openssl req -new -key "$d/tls.key.tmp" -subj "/CN=$cn" -out "$d/tls.csr" 2>/dev/null
  printf 'subjectAltName=%s\nextendedKeyUsage=serverAuth,clientAuth\nkeyUsage=critical,digitalSignature\nbasicConstraints=critical,CA:FALSE\n' \
    "$sans" > "$d/tls.ext"
  openssl x509 -req -in "$d/tls.csr" -CA "$S/ca/ca.crt" -CAkey "$S/ca/ca.key" -CAcreateserial -CAserial "$S/ca/ca.srl" \
    -days "$DAYS" -sha256 -extfile "$d/tls.ext" -out "$d/tls.crt.tmp" 2>/dev/null
  rm -f "$d/tls.csr" "$d/tls.ext"
  # Readable by the service before they replace the old pair, the key first: a reader that sees the new certificate finds its key.
  chown "$owner" "$d/tls.key.tmp" "$d/tls.crt.tmp"
  chmod 0400 "$d/tls.key.tmp" "$d/tls.crt.tmp"
  mv "$d/tls.key.tmp" "$d/tls.key"
  mv "$d/tls.crt.tmp" "$d/tls.crt"
  echo "$sans" > "$d/sans"
  cp "$S/ca/ca.crt" "$d/ca.crt"
  renewed="$renewed $cn"
}

# own <uid> <gid> <dir>: the directory and its files belong to the service's user, readable by it alone.
own() {
  chown -R "$1:$2" "$3"
  find "$3" -type d -exec chmod 0500 {} +
  find "$3" -type f -exec chmod 0400 {} +
}

ca

# Quader: its client listener answers the host name clients use; the other containers reach it as quader, the name the scanners require
# of the scan listener and of their callers.
host="${QUADER_HOSTNAME:-localhost}"
names="quader"
[ "$host" = quader ] || names="$names $host"
[ "$host" = localhost ] || names="$names localhost"
# shellcheck disable=SC2086 # the names are words
pair "$S/quader/tls" "$QUADER_UID:$QUADER_UID" $names 127.0.0.1
pair "$S/vuln-scanner-grype/tls" "$QUADER_UID:$QUADER_UID" vuln-scanner-grype
pair "$S/malware-scanner-clamav/tls" "$QUADER_UID:$QUADER_UID" malware-scanner-clamav
pair "$S/malware-updater-freshclam/tls" "$QUADER_UID:$QUADER_UID" malware-updater-freshclam
pair "$S/postgres" "$PG_UID:$PG_UID" postgres
pair "$S/valkey" "$VALKEY_UID:$VALKEY_GID" valkey
pair "$S/s3" "$S3_UID:$S3_UID" s3

# Secrets, once. The break-glass password is 32 characters (Quader requires 20 or more), the key ring's key 32 random bytes in base64.
secret "$S/postgres/superuser-password" 32
secret "$S/postgres/quader-password" 32
secret "$S/postgres/quader-app-password" 32
secret "$S/valkey/password" 32
secret "$S/s3/root-user" 15
secret "$S/s3/root-password" 32
secret "$S/s3/quader-access-key-id" 15
secret "$S/s3/quader-secret-access-key" 32
secret "$S/quader/break-glass/password" 24
mkdir -p "$S/quader/encryption"
if [ ! -s "$S/quader/encryption/compose-1.key" ]; then
  head -c 32 /dev/urandom | base64 > "$S/quader/encryption/compose-1.key.tmp"
  mv "$S/quader/encryption/compose-1.key.tmp" "$S/quader/encryption/compose-1.key"
fi

# Quader's copies of the credentials, under the names quader.yaml reads.
mkdir -p "$S/quader/database" "$S/quader/valkey" "$S/quader/storage" "$S/migrate"
printf quader_app > "$S/quader/database/username"
cp "$S/postgres/quader-app-password" "$S/quader/database/password"
printf quader > "$S/migrate/username"
cp "$S/postgres/quader-password" "$S/migrate/password"
cp "$S/valkey/password" "$S/quader/valkey/password"
cp "$S/s3/quader-access-key-id" "$S/quader/storage/access-key-id"
cp "$S/s3/quader-secret-access-key" "$S/quader/storage/secret-access-key"

# Valkey reads its password from a line of its configuration (valkey.conf includes it), not from the command line.
printf 'requirepass "%s"\n' "$(cat "$S/valkey/password")" > "$S/valkey/auth.conf"

# Silo: the root credentials as an environment file it reads itself (MINIO_CONFIG_ENV_FILE), its pair where --certs-dir looks.
printf 'MINIO_ROOT_USER=%s\nMINIO_ROOT_PASSWORD=%s\n' "$(cat "$S/s3/root-user")" "$(cat "$S/s3/root-password")" > "$S/s3/config.env"
mkdir -p "$S/s3/certs/CAs"
cp "$S/s3/tls.crt" "$S/s3/certs/public.crt"
cp "$S/s3/tls.key" "$S/s3/certs/private.key"
cp "$S/ca/ca.crt" "$S/s3/certs/CAs/ca.crt"

own 0 0 "$S/ca"
own "$QUADER_UID" "$QUADER_UID" "$S/quader"
own "$QUADER_UID" "$QUADER_UID" "$S/migrate"
own "$QUADER_UID" "$QUADER_UID" "$S/vuln-scanner-grype"
own "$QUADER_UID" "$QUADER_UID" "$S/malware-scanner-clamav"
own "$QUADER_UID" "$QUADER_UID" "$S/malware-updater-freshclam"
own "$PG_UID" "$PG_UID" "$S/postgres"
own "$VALKEY_UID" "$VALKEY_GID" "$S/valkey"
own "$S3_UID" "$S3_UID" "$S/s3"

# The data volumes this script mounts belong to the users that write them (a new named volume belongs to root).
chown "$QUADER_UID:$QUADER_UID" /data/quader-spool /data/vuln-scanner-grype-spool /data/vuln-scanner-grype-db
chown "$PG_UID:$PG_UID" /data/postgres
chown "$VALKEY_UID:$VALKEY_GID" /data/valkey
chown "$S3_UID:$S3_UID" /data/s3

if [ -n "$renewed" ]; then
  echo "init: issued the certificates of:$renewed"
  [ -n "$first" ] || echo "init: Quader reads its own within 10 s; PostgreSQL, Valkey and Silo read theirs at their start (docker compose restart postgres valkey s3)"
fi
echo "init: ready. The first administrator is admin; its password: docker compose run --rm --no-deps -T init admin-password"
