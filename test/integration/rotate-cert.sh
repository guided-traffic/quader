#!/usr/bin/env bash
# Re-issues one service's server certificate of the running integration stack in place and makes
# the service serve it, without recreating the container. For tests of certificate rotation.
#
#   rotate-cert.sh <service> [days]
#
# service is one of: postgres, pgbouncer, valkey, s3
#   postgres   copies the new pair into the container and reloads the server (pg_reload_conf)
#   pgbouncer  signals the process to reload (SIGHUP re-reads the TLS files)
#   valkey     re-issues server.crt/server.key, re-applies them on the main installation's primary and replica and
#              on the Bastion's Valkey (CONFIG SET), and restarts the three Sentinels one at a time (they have no
#              CONFIG SET)
#   s3         re-issues s3.crt/s3.key and restarts the gateway container: SeaweedFS reads the pair
#              only at start, so this one is not a hot reload and the restart takes several seconds
# days is the validity of the new certificate (default 365); a short value makes expiry observable.
# The CA does not change, so a client that trusts it keeps verifying. The new certificate has a new
# key and serial; the previous files are overwritten. Needs a stack from `make integration-up`.
#
# The instance is $QUADER_TEST_INSTANCE (default 1; locked.sh and run.sh export it for the instance they took), so a test
# that shells out to the script rotates the certificate of the stack it runs against. The certificates are those of
# $QUADER_TEST_CERT_DIR when the stack's env file is loaded, else those of the instance in this checkout.
set -euo pipefail

svc="${1:?usage: rotate-cert.sh <postgres|pgbouncer|valkey|s3> [days]}"
days="${2:-365}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$here/../.." && pwd)"
# shellcheck source=test/integration/instance.sh
. "$here/instance.sh"
it_instance "${QUADER_TEST_INSTANCE:-1}" "$root"
certs="${QUADER_TEST_CERT_DIR:-$IT_STATE/certs}"
p="$IT_PROJECT"
[ -f "$certs/ca.crt" ] || { echo "rotate-cert.sh: no stack certificates in $certs; run make integration-up" >&2; exit 1; }

# reapply <container> <port> <ops password>: the Valkey node at the port serves the pair now. valkey-cli exits 0 on an error
# reply, so the reply itself is checked.
reapply() {
  local out
  out="$(docker exec "$1" valkey-cli --tls --cacert /certs/ca.crt -h 127.0.0.1 -p "$2" --user ops --pass "$3" --no-auth-warning \
    CONFIG SET tls-cert-file /certs/server.crt tls-key-file /certs/server.key)"
  [ "$out" = OK ] || { echo "rotate-cert.sh: $1 port $2 answered: $out" >&2; exit 1; }
}

# healthy <container>: waits up to two minutes for the container's health check.
healthy() {
  for _ in $(seq 1 60); do
    [ "$(docker inspect -f '{{.State.Health.Status}}' "$1")" = healthy ] && return 0
    sleep 2
  done
  return 1
}

case "$svc" in
  postgres)
    "$here/certs.sh" --issue postgres "$certs" "$days"
    docker exec "$p-postgres" /conf/postgres.sh refresh
    docker exec "$p-postgres" psql -U quader -d quader -qtAc "select pg_reload_conf()" >/dev/null
    ;;
  pgbouncer)
    "$here/certs.sh" --issue pgbouncer "$certs" "$days"
    docker kill --signal=HUP "$p-pgbouncer" >/dev/null
    ;;
  valkey)
    "$here/certs.sh" --issue server "$certs" "$days"
    reapply "$p-valkey-primary" "$IT_VALKEY_PRIMARY_PORT" ops-valkey-it
    reapply "$p-valkey-primary" "$IT_VALKEY_REPLICA_PORT" ops-valkey-it
    reapply "$p-bastion-valkey" 6379 ops-bastion-valkey-it
    # A Sentinel has no CONFIG SET: each restarts in turn, so two of three keep the quorum, and keeps its state in its volume.
    for n in 1 2 3; do
      docker restart "$p-valkey-sentinel-$n" >/dev/null
      healthy "$p-valkey-sentinel-$n" || { echo "rotate-cert.sh: Sentinel $n did not become healthy after the restart" >&2; exit 1; }
    done
    ;;
  s3)
    "$here/certs.sh" --issue s3 "$certs" "$days"
    docker restart "$p-seaweedfs" >/dev/null
    healthy "$p-seaweedfs" || { echo "rotate-cert.sh: the S3 gateway did not become healthy after the restart" >&2; exit 1; }
    ;;
  *) echo "rotate-cert.sh: unknown service '$svc' (postgres, pgbouncer, valkey, s3)" >&2; exit 2 ;;
esac
echo "rotate-cert: $svc now serves a new certificate (valid $days days)"
