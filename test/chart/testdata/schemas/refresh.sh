#!/usr/bin/env bash
# Writes the JSON schemas the chart test validates rendered objects against (TestR_HA_028_RenderedObjectsMatchTheirSchemas): the
# kinds the chart's edge and extension values shape, at the oldest versions the chart supports, because a newer version only adds
# fields. Kubernetes 1.34 (R-HA-049's minimum) from the schemas kubeconform reads (yannh/kubernetes-json-schema, standalone-strict:
# an unknown field fails); Gateway API v1.2 (R-HA-038's minimum), Standard channel, from the CRDs of its release, made strict the
# same way. Descriptions are dropped. Needs curl, jq and yq and the network; run it by hand when a minimum moves, and commit the
# result. The tests read only the files.
set -euo pipefail

K8S=v1.34.0
GATEWAY_API=v1.2.0
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# Drops every description (a string; a property named description would be a schema object) and, for a CRD's schema, closes every
# object that lists its properties and says nothing of others, as standalone-strict does.
strip='walk(if type == "object" and (.description | type) == "string" then del(.description) else . end)'
strict='walk(if type == "object" and has("properties") and (has("additionalProperties") | not) and (has("x-kubernetes-preserve-unknown-fields") | not) then .additionalProperties = false else . end)'

rm -rf "$DIR"/kubernetes-* "$DIR"/gateway-api-*
mkdir -p "$DIR/kubernetes-$K8S" "$DIR/gateway-api-$GATEWAY_API"
for f in deployment-apps-v1 service-v1; do
  curl -fsSL "https://raw.githubusercontent.com/yannh/kubernetes-json-schema/master/$K8S-standalone-strict/$f.json" | jq -c "$strip" >"$DIR/kubernetes-$K8S/$f.json"
done
curl -fsSL -o "$TMP/standard-install.yaml" "https://github.com/kubernetes-sigs/gateway-api/releases/download/$GATEWAY_API/standard-install.yaml"
for kind in gateway httproute; do
  yq -o json "select(.kind == \"CustomResourceDefinition\" and .metadata.name == \"${kind}s.gateway.networking.k8s.io\") | .spec.versions[] | select(.name == \"v1\") | .schema.openAPIV3Schema" \
    "$TMP/standard-install.yaml" | jq -c "$strip | $strict" >"$DIR/gateway-api-$GATEWAY_API/$kind-gateway.networking.k8s.io-v1.json"
done
ls -l "$DIR"/*/
