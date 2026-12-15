#!/usr/bin/env bash
# One version of each server every tier runs (Q-ARCH-1280, Q-ARCH-1290), part of `make versions-check`:
#
#   tools/check-server-pins.sh [versions.env]     default tools/versions.env of this checkout
#
# - Valkey is one pin, VALKEY_IMAGE. The only other Valkey image is INTEGRATION_VALKEY_81_IMAGE, the unsupported line whose refusal
#   test/integration/valkey checks (R-ARCH-031).
# - SeaweedFS is one pin, SEAWEEDFS_IMAGE.
# - PostgreSQL has two images, the project's (INTEGRATION_POSTGRES_IMAGE: integration stack, UI profile, Docker Compose setup) and
#   CloudNativePG's (DEV_CNPG_POSTGRES_IMAGE: dev profile); their tags must name the same <major>.<minor>, and no third pin exists.
# - The Valkey operator's image tag is its chart's version (DEV_VALKEY_OPERATOR_IMAGE, DEV_VALKEY_OPERATOR_CHART_VERSION).
set -euo pipefail

env_file="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/versions.env}"
fail=0

pin() { sed -n "s|^$1=||p" "$env_file"; }

# only NAME... REPOSITORY_REGEX: every *_IMAGE pin of the repository is one of NAME.
only() {
  local what="$1" repo="${*: -1}" allowed=" ${*:2:$#-2} " name
  while read -r name; do
    case "$allowed" in
      *" $name "*) ;;
      *) echo "$what: $name is another $what pin beside${allowed% }"; fail=1 ;;
    esac
  done < <(sed -nE "s#^([A-Z0-9_]+_IMAGE)=[^:]*/($repo):.*#\1#p" "$env_file")
}

only valkey VALKEY_IMAGE INTEGRATION_VALKEY_81_IMAGE 'valkey/valkey'
only seaweedfs SEAWEEDFS_IMAGE 'chrislusf/seaweedfs'
only postgres INTEGRATION_POSTGRES_IMAGE DEV_CNPG_POSTGRES_IMAGE 'library/postgres|cloudnative-pg/postgresql'
only valkey-operator DEV_VALKEY_OPERATOR_IMAGE 'guidedtraffic/valkey-operator'

for name in VALKEY_IMAGE SEAWEEDFS_IMAGE; do
  [ -n "$(pin "$name")" ] || { echo "${env_file}: no $name"; fail=1; }
done
pg="$(pin INTEGRATION_POSTGRES_IMAGE | sed -nE 's|^[^:]+:([0-9]+\.[0-9]+)@.*|\1|p')"
cnpg="$(pin DEV_CNPG_POSTGRES_IMAGE | sed -nE 's|^[^:]+:([0-9]+\.[0-9]+)-.*|\1|p')"
if [ -z "$pg" ] || [ "$pg" != "$cnpg" ]; then
  echo "postgres: INTEGRATION_POSTGRES_IMAGE runs '$pg', DEV_CNPG_POSTGRES_IMAGE '$cnpg': one PostgreSQL version in every tier"
  fail=1
fi
chart="$(pin DEV_VALKEY_OPERATOR_CHART_VERSION)"
image="$(pin DEV_VALKEY_OPERATOR_IMAGE | sed -nE 's|^[^:]+:([^@]+)@.*|\1|p')"
if [ -z "$chart" ] || [ "$chart" != "$image" ]; then
  echo "valkey-operator: DEV_VALKEY_OPERATOR_CHART_VERSION is '$chart', DEV_VALKEY_OPERATOR_IMAGE runs '$image': one operator version"
  fail=1
fi
exit "$fail"
