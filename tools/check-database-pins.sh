#!/usr/bin/env bash
# One version of each database server in every tier (Q-ARCH-1280), part of `make versions-check`:
#
#   tools/check-database-pins.sh [versions.env]     default tools/versions.env of this checkout
#
# - Valkey is one pin, VALKEY_IMAGE. The only other Valkey image is INTEGRATION_VALKEY_81_IMAGE, the unsupported line whose refusal
#   test/integration/valkey checks (R-ARCH-031).
# - PostgreSQL has two images, the project's (INTEGRATION_POSTGRES_IMAGE: integration stack, UI profile, Docker Compose setup) and
#   CloudNativePG's (DEV_CNPG_POSTGRES_IMAGE: dev profile); their tags must name the same <major>.<minor>, and no third pin exists.
set -euo pipefail

env_file="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/versions.env}"
fail=0

pin() { sed -n "s|^$1=||p" "$env_file"; }

while read -r name; do
  case "$name" in
    VALKEY_IMAGE | INTEGRATION_VALKEY_81_IMAGE) ;;
    *) echo "valkey: $name is a second Valkey pin beside VALKEY_IMAGE"; fail=1 ;;
  esac
done < <(sed -nE 's#^([A-Z0-9_]+_IMAGE)=[^:]*/valkey/valkey:.*#\1#p' "$env_file")
while read -r name; do
  case "$name" in
    INTEGRATION_POSTGRES_IMAGE | DEV_CNPG_POSTGRES_IMAGE) ;;
    *) echo "postgres: $name is a third PostgreSQL pin beside INTEGRATION_POSTGRES_IMAGE and DEV_CNPG_POSTGRES_IMAGE"; fail=1 ;;
  esac
done < <(sed -nE 's#^([A-Z0-9_]+_IMAGE)=[^:]*/(library/postgres|cloudnative-pg/postgresql):.*#\1#p' "$env_file")

[ -n "$(pin VALKEY_IMAGE)" ] || { echo "valkey: $env_file has no VALKEY_IMAGE"; fail=1; }
pg="$(pin INTEGRATION_POSTGRES_IMAGE | sed -nE 's|^[^:]+:([0-9]+\.[0-9]+)@.*|\1|p')"
cnpg="$(pin DEV_CNPG_POSTGRES_IMAGE | sed -nE 's|^[^:]+:([0-9]+\.[0-9]+)-.*|\1|p')"
if [ -z "$pg" ] || [ "$pg" != "$cnpg" ]; then
  echo "postgres: INTEGRATION_POSTGRES_IMAGE runs '$pg', DEV_CNPG_POSTGRES_IMAGE '$cnpg': one PostgreSQL version in every tier"
  fail=1
fi
exit "$fail"
