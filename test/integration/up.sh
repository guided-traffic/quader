#!/usr/bin/env bash
# Starts an instance of the integration stack (TLS on every connection, verified from the host), waits until it is healthy,
# creates the buckets, writes the instance's env file with the QUADER_TEST_* variables the tests read
# (see test/integration/testenv) and records the definition it started the instance from ($IT_STATE/definition, it_definition
# of instance.sh), which locked.sh compares with the main checkout's before every run. Safe to run again: running containers
# are kept.
#
#   up.sh [instance]    instance 1 to 9, default $QUADER_TEST_INSTANCE or 1 (`make integration-up INSTANCE=2`)
#
# Instance 1 is the stack the pipeline starts: containers quader-it-*, .dev/integration/env. Instance n is quader-it<n>-* with
# .dev/integration-<n>/env and ports of its own (test/integration/instance.sh). Start instances in the main checkout: the
# instances belong to the machine, and locked.sh and run.sh look for their env files there.
#
#   Valkey runs the one pin VALKEY_IMAGE of tools/versions.env; its line goes into the env file for the tests.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"
# shellcheck source=test/integration/instance.sh
. test/integration/instance.sh
it_instance "${1:-${QUADER_TEST_INSTANCE:-1}}" "$root"

it_compose_env "$root"

line="$(printf '%s' "$VALKEY_IMAGE" | sed -nE 's|^[^:]+:([0-9]+\.[0-9]+)\..*|\1|p')"
[ -n "$line" ] || { echo "VALKEY_IMAGE '$VALKEY_IMAGE' names no Valkey line in its tag" >&2; exit 2; }

state="$IT_STATE"
mkdir -p "$state"
certs_out="$(test/integration/certs.sh "$state/certs")"

# New certificates: containers that started with the old ones would fail the
# tests' certificate verification, so start from scratch.
if [ -n "$certs_out" ]; then
  echo "$certs_out"
  docker compose -p "$IT_PROJECT" -f test/integration/compose.yaml down -v --remove-orphans 2>/dev/null || true
fi

# A different Valkey line needs fresh data nodes: Sentinel rewrote their configs.
if [ -f "$state/valkey-line" ] && [ "$(cat "$state/valkey-line")" != "$line" ]; then
  echo "Valkey line changed from $(cat "$state/valkey-line") to $line: recreating the stack"
  docker compose -p "$IT_PROJECT" -f test/integration/compose.yaml down -v --remove-orphans
fi
echo "$line" > "$state/valkey-line"

docker compose -p "$IT_PROJECT" -f test/integration/compose.yaml up -d --wait --wait-timeout 240

# Quader starts only on a database that orders and classifies text like C (R-HA-013). A change of compose.yaml recreates the
# container above, and its data directory is a tmpfs, so a cluster of other settings is one that outlived such a change.
db_locale="$(docker exec "$IT_PROJECT-postgres" psql -U quader -d quader -Atc \
  "SELECT datlocprovider::text || ' ' || datcollate || ' ' || datctype FROM pg_database WHERE datname = 'quader'")"
if [ "$db_locale" != "c C C" ]; then
  echo "The PostgreSQL of $IT_PROJECT was initialized with the provider, LC_COLLATE and LC_CTYPE '$db_locale', not 'c C C':" >&2
  echo "Quader refuses to start on a database that does not order and classify text like C (R-HA-013). The container keeps" >&2
  echo "its data on a tmpfs and holds only test databases; recreate it (the tests that run on this instance now fail):" >&2
  echo "  docker compose -p $IT_PROJECT -f test/integration/compose.yaml up -d --wait --force-recreate postgres" >&2
  exit 1
fi

# pg_stat_statements is preloaded (compose.yaml). Its view is created in the database postgres, which no test uses, and shows the
# statements of every database; Quader's databases do not get the extension, so the support bundle's slow queries stay absent there.
docker exec "$IT_PROJECT-postgres" psql -U quader -d postgres -qAtc 'CREATE EXTENSION IF NOT EXISTS pg_stat_statements' >/dev/null

# The Bastion's Valkey reads its ACL file at start only, and a bind mount of one file keeps the file it started with: a changed
# conf/users-bastion.acl applies after a restart of that container, which holds nothing but what the Bastion's areas write.
acl_sum="$(cksum < test/integration/conf/users-bastion.acl)"
if [ "$(cat "$state/bastion-acl.sum" 2>/dev/null)" != "$acl_sum" ]; then
  docker restart "$IT_PROJECT-bastion-valkey" >/dev/null
  docker compose -p "$IT_PROJECT" -f test/integration/compose.yaml up -d --wait --wait-timeout 60 bastion-valkey
  echo "$acl_sum" > "$state/bastion-acl.sum"
fi

env_file="$state/env"
q() { printf "'%s'" "$1"; }
{
  echo "# Written by test/integration/up.sh for instance $IT_INSTANCE ($IT_PROJECT); sourced by locked.sh, run.sh and make test-integration."
  echo "QUADER_TEST_INSTANCE=$IT_INSTANCE"
  echo "QUADER_TEST_CA_FILE=$(q "$state/certs/ca.crt")"
  echo "QUADER_TEST_CERT_DIR=$(q "$state/certs")"
  echo "QUADER_TEST_PG_DSN=$(q "postgres://quader:quader-it@127.0.0.1:$IT_PG_PORT/quader?sslmode=verify-full&sslrootcert=$state/certs/ca.crt")"
  echo "QUADER_TEST_PG_PGBOUNCER_DSN=$(q "postgres://quader:quader-it@127.0.0.1:$IT_PGBOUNCER_PORT/quader?sslmode=verify-full&sslrootcert=$state/certs/ca.crt")"
  echo "QUADER_TEST_PG_HOST=127.0.0.1"
  echo "QUADER_TEST_PG_PORT=$IT_PG_PORT"
  echo "QUADER_TEST_PG_PGBOUNCER_PORT=$IT_PGBOUNCER_PORT"
  echo "QUADER_TEST_PG_USER=quader"
  echo "QUADER_TEST_PG_PASSWORD=quader-it"
  echo "QUADER_TEST_PG_DATABASE=quader"
  echo "QUADER_TEST_VALKEY_LINE=$line"
  echo "QUADER_TEST_VALKEY_SENTINELS=127.0.0.1:$IT_SENTINEL_1_PORT,127.0.0.1:$IT_SENTINEL_2_PORT,127.0.0.1:$IT_SENTINEL_3_PORT"
  echo "QUADER_TEST_VALKEY_NODES=127.0.0.1:$IT_VALKEY_PRIMARY_PORT,127.0.0.1:$IT_VALKEY_REPLICA_PORT"
  echo "QUADER_TEST_VALKEY_PRIMARY_NAME=quader"
  echo "QUADER_TEST_VALKEY_USERNAME=quader"
  echo "QUADER_TEST_VALKEY_PASSWORD=quader-valkey-it"
  echo "QUADER_TEST_VALKEY_SENTINEL_PASSWORD=sentinel-valkey-it"
  echo "QUADER_TEST_VALKEY_ADMIN_USERNAME=ops"
  echo "QUADER_TEST_VALKEY_ADMIN_PASSWORD=ops-valkey-it"
  echo "QUADER_TEST_VALKEY_CA_FILE=$(q "$state/certs/ca.crt")"
  echo "QUADER_TEST_VALKEY_KEY_PREFIX=quader:"
  echo "QUADER_TEST_VALKEY_CONTAINERS=$IT_PROJECT-valkey-primary,$IT_PROJECT-valkey-replica,$IT_PROJECT-valkey-sentinel-1,$IT_PROJECT-valkey-sentinel-2,$IT_PROJECT-valkey-sentinel-3"
  echo "QUADER_TEST_BASTION_VALKEY_ADDRESS=127.0.0.1:$IT_BASTION_VALKEY_PORT"
  echo "QUADER_TEST_BASTION_VALKEY_USERNAME=bastion"
  echo "QUADER_TEST_BASTION_VALKEY_PASSWORD=bastion-valkey-it"
  echo "QUADER_TEST_BASTION_VALKEY_ADMIN_USERNAME=ops"
  echo "QUADER_TEST_BASTION_VALKEY_ADMIN_PASSWORD=ops-bastion-valkey-it"
  echo "QUADER_TEST_S3_ENDPOINT=https://127.0.0.1:$IT_S3_PORT"
  echo "QUADER_TEST_S3_REGION=us-east-1"
  echo "QUADER_TEST_S3_ACCESS_KEY=quader-it-access"
  echo "QUADER_TEST_S3_SECRET_KEY=quader-it-secret-0123456789abcdef"
  echo "QUADER_TEST_S3_BUCKET_BLOBS=quader-blobs"
  echo "QUADER_TEST_S3_BUCKET_BACKUPS=quader-backups"
  echo "QUADER_TEST_S3_FORCE_PATH_STYLE=true"
} > "$env_file.tmp"
mv "$env_file.tmp" "$env_file"

# Buckets: quader-blobs with versioning on, quader-backups.
set -a
# shellcheck disable=SC1090
. "$env_file"
set +a
go run ./test/integration/cmd/seed

it_definition "$root" "$(it_config "$root")" > "$state/definition.tmp"
mv "$state/definition.tmp" "$state/definition"

echo
echo "integration stack instance $IT_INSTANCE ($IT_PROJECT) is up (Valkey $line); environment: $env_file"
