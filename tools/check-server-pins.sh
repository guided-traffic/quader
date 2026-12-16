#!/usr/bin/env bash
# One version of each server every tier runs, and of each chart and its images (Q-ARCH-1280, Q-ARCH-1290, Q-ARCH-1291), part of
# `make versions-check`:
#
#   tools/check-server-pins.sh [versions.env]     default tools/versions.env of this checkout
#
# - Valkey is one pin, VALKEY_IMAGE. The only other Valkey image is INTEGRATION_VALKEY_81_IMAGE, the unsupported line whose refusal
#   test/integration/valkey checks (R-ARCH-031).
# - SeaweedFS is one pin, SEAWEEDFS_IMAGE.
# - PostgreSQL has two images, the project's (INTEGRATION_POSTGRES_IMAGE: integration stack, UI profile, Docker Compose setup) and
#   CloudNativePG's (DEV_CNPG_POSTGRES_IMAGE: dev profile); their tags must name the same <major>.<minor>, and no third pin exists.
#   The docs search's pgvector image (DOCS_SEARCH_POSTGRES_IMAGE) names only the major in its tag; that major is the project's.
# - A chart of the dev profile and the images the profile gives it are one release: each image's tag is the chart's appVersion, which
#   is the chart's version, with a leading v for HAProxy Ingress (chart 0.16.3, appVersion v0.16.3).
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
pgvector="$(pin DOCS_SEARCH_POSTGRES_IMAGE | sed -nE 's|^[^:]+:[^@]*-pg([0-9]+)-[^@]*@.*|\1|p')"
if [ -z "$pgvector" ] || [ "$pgvector" != "${pg%%.*}" ]; then
  echo "postgres: DOCS_SEARCH_POSTGRES_IMAGE runs the major '$pgvector', INTEGRATION_POSTGRES_IMAGE '${pg%%.*}': one PostgreSQL line in every image"
  fail=1
fi
# release WHAT CHART_PIN PREFIX IMAGE_PIN...: the tag of every IMAGE_PIN is PREFIX followed by the version of CHART_PIN.
release() {
  local what="$1" chart_pin="$2" prefix="$3" chart name tag
  shift 3
  chart="$(pin "$chart_pin")"
  for name in "$@"; do
    tag="$(pin "$name" | sed -nE 's|^[^:]+:([^@]+)@.*|\1|p')"
    if [ -z "$chart" ] || [ "$tag" != "$prefix$chart" ]; then
      echo "$what: $chart_pin is '$chart', $name runs '$tag' instead of '$prefix$chart': one release of chart and image"
      fail=1
    fi
  done
}

release valkey-operator DEV_VALKEY_OPERATOR_CHART_VERSION '' DEV_VALKEY_OPERATOR_IMAGE
release internal-secrets-operator DEV_ISO_CHART_VERSION '' DEV_ISO_IMAGE
release cert-manager DEV_CERT_MANAGER_CHART_VERSION '' DEV_CERT_MANAGER_CONTROLLER_IMAGE DEV_CERT_MANAGER_WEBHOOK_IMAGE \
  DEV_CERT_MANAGER_CAINJECTOR_IMAGE DEV_CERT_MANAGER_STARTUPAPICHECK_IMAGE
release haproxy-ingress DEV_HAPROXY_INGRESS_CHART_VERSION v DEV_HAPROXY_INGRESS_IMAGE
release envoy-gateway DEV_ENVOY_GATEWAY_CHART_VERSION '' DEV_ENVOY_GATEWAY_IMAGE
exit "$fail"
