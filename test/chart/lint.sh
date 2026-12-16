#!/usr/bin/env bash
# helm lint and helm template for every value set of the chart quader (deploy/helm/quader/ci/*.yaml and
# the dev profile's values: deploy/dev/values-dev.yaml, also with values-pooler.yaml and with values-upstream-accounts.yaml layered on
# it, and the sizing profiles of deploy/helm/quader/profiles on test/chart/testdata/operator-minimum.yaml; the minimum with its subchart
# docsSearch started), of the chart quader-bastion (deploy/helm/quader-bastion/ci/*.yaml), of the chart quader-docs
# (deploy/helm/quader-docs/ci/*.yaml) and of the chart quader-docs-search (deploy/helm/quader-docs-search/ci/*.yaml). Needs only helm at the
# version pinned in tools/versions.env, no cluster.
#
# The render assertions (what the output must and must not contain) are in chart_test.go and run
# with `make chart-test`.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CHART="$ROOT/deploy/helm/quader"
BASTION_CHART="$ROOT/deploy/helm/quader-bastion"
DOCS_CHART="$ROOT/deploy/helm/quader-docs"
DOCS_SEARCH_CHART="$ROOT/deploy/helm/quader-docs-search"
# shellcheck source=/dev/null
. "$ROOT/tools/versions.env"

got="$(helm version --template '{{.Version}}' 2>/dev/null || true)"
if [ "$got" != "$HELM_VERSION" ]; then
  echo "error: helm ${got:-<none>} is installed, tools/versions.env pins $HELM_VERSION." >&2
  echo "  install it with: curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-4 | DESIRED_VERSION=$HELM_VERSION bash" >&2
  exit 1
fi

sets=("$CHART"/ci/*.yaml "$CHART"/examples/*.yaml)
failed=0
# helm lint takes no API versions, so a value set that enables the Gateway API (R-HA-038, R-HA-053) is linted with the
# HTTPRoute and the Gateway off and rendered with the Gateway API declared.
LINT_EXTRA=()
TEMPLATE_EXTRA=()
run_chart() {
  local chart="$1" release="$2" label="$3"; shift 3
  if out="$(helm lint --strict "$chart" "$@" ${LINT_EXTRA[@]+"${LINT_EXTRA[@]}"} 2>&1 && helm template "$release" "$chart" "$@" ${TEMPLATE_EXTRA[@]+"${TEMPLATE_EXTRA[@]}"} 2>&1 >/dev/null)"; then
    echo "ok    $label"
  else
    echo "FAIL  $label" >&2
    printf '%s\n' "$out" >&2
    failed=1
  fi
}
run() {
  local label="$1"; shift
  run_chart "$CHART" quader "$label" "$@"
}

for f in "${sets[@]}"; do
  if grep -q '^gateway:' "$f"; then
    LINT_EXTRA=(--set gateway.enabled=false --set gateway.create.enabled=false)
    TEMPLATE_EXTRA=(--api-versions gateway.networking.k8s.io/v1/HTTPRoute --api-versions gateway.networking.k8s.io/v1/Gateway)
  fi
  run "${f#"$CHART"/}" -f "$f"
  LINT_EXTRA=()
  TEMPLATE_EXTRA=()
done
# The sizing profiles are layered before the operator's file (R-HA-050): lint each on the minimum an operator gives.
for f in "$CHART"/profiles/*.yaml; do
  run "profiles/$(basename "$f")" -f "$f" -f "$ROOT/test/chart/testdata/operator-minimum.yaml"
done
run "deploy/dev/values-dev.yaml" -f "$ROOT/deploy/dev/values-dev.yaml"
run "deploy/dev/values-dev.yaml + values-pooler.yaml" -f "$ROOT/deploy/dev/values-dev.yaml" -f "$ROOT/deploy/dev/values-pooler.yaml"
run "deploy/dev/values-dev.yaml + values-upstream-accounts.yaml" -f "$ROOT/deploy/dev/values-dev.yaml" -f "$ROOT/deploy/dev/values-upstream-accounts.yaml"
# The subchart docsSearch (R-AGENT-019) started: no value set of ci/ starts it, because each set's configuration must pass the binary.
run "ci/required-only.yaml + docsSearch.enabled" -f "$CHART/ci/required-only.yaml" --set docsSearch.enabled=true \
  --set docsSearch.tls.certManager.issuerRef.name=cluster-ca --set trustedCA.existingConfigMap=cluster-ca-bundle

for f in "$BASTION_CHART"/ci/*.yaml; do
  run_chart "$BASTION_CHART" quader-bastion "quader-bastion ci/$(basename "$f")" -f "$f"
done

# The public documentation site's chart (R-ARCH-039); a value set with the Gateway API is linted with the HTTPRoute off.
for f in "$DOCS_CHART"/ci/*.yaml; do
  if grep -q '^gateway:' "$f"; then
    LINT_EXTRA=(--set gateway.enabled=false)
    TEMPLATE_EXTRA=(--api-versions gateway.networking.k8s.io/v1/HTTPRoute)
  fi
  run_chart "$DOCS_CHART" quader-docs "quader-docs ci/$(basename "$f")" -f "$f"
  LINT_EXTRA=()
  TEMPLATE_EXTRA=()
done

# The docs search's chart (R-AGENT-019).
for f in "$DOCS_SEARCH_CHART"/ci/*.yaml; do
  run_chart "$DOCS_SEARCH_CHART" quader-docs-search "quader-docs-search ci/$(basename "$f")" -f "$f"
done

# Offline rendering has no cluster capabilities; the kubeconform run of R-HA-028 joins with the
# CI workflow (the tool is not pinned yet).
exit "$failed"
