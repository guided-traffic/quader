//go:build chart

package chart_test

import (
	"slices"
	"strings"
	"testing"
)

// TestR_NPM_022_TheRegistryExchangeReachesPackagesThroughThePrefixTable (formats/npm.md R-NPM-022, ha-and-helm.md Q-HA-72 (b)): the
// role packages answers npm's exchange below a registry URL, so the edge needs no rule of its own: with HAProxy Ingress and the
// Gateway API the chart renders no regular-expression path and no second Ingress or HTTPRoute, and /api goes to <fullname>-packages.
// The packages policy, like api's, restricts no egress, so its pods reach a CI issuer's keys (JWKS) as api's do.
func TestR_NPM_022_TheRegistryExchangeReachesPackagesThroughThePrefixTable(t *testing.T) {
	t.Parallel()
	out, docs := render(t, []string{gatewaySet()})
	if n := len(ofKind(docs, "Ingress")); n != 1 {
		t.Errorf("%d Ingresses, want the main one only", n)
	}
	if n := len(ofKind(docs, "HTTPRoute")); n != 1 {
		t.Errorf("%d HTTPRoutes, want the main one only", n)
	}
	for _, bad := range []string{"RegularExpression", "ImplementationSpecific", "path-type: regex", "/-/npm/v1/oidc"} {
		if strings.Contains(out, bad) {
			t.Errorf("the rendered chart contains %q", bad)
		}
	}
	if !slices.Contains(edgeTable(docs), "/api>quader-packages") {
		t.Errorf("the edge table %v sends /api elsewhere", edgeTable(docs))
	}
	for _, role := range []string{"api", "packages"} {
		pol := find(docs, "NetworkPolicy", "quader-"+role)
		if pol == nil || !slices.Equal(list(pol, "spec", "policyTypes"), []any{"Ingress"}) || at(pol, "spec", "egress") != nil {
			t.Errorf("%s: policy types %v, egress %v: want ingress rules only", role, list(pol, "spec", "policyTypes"), at(pol, "spec", "egress"))
		}
	}
}
