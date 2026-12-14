//go:build chart

package chart_test

import (
	"regexp"
	"testing"
)

// TestR_NPM_022_TheEdgeSendsTheRegistryExchangeToApi (formats/npm.md R-NPM-022, ha-and-helm.md Q-HA-72): the exchange below a
// registry URL belongs to ci_exchange, which <fullname>-api serves, but lies inside the /api prefix of packages. HAProxy Ingress
// and the Gateway API get a regular-expression rule of its own onto <fullname>-api, apart from the prefix table; the other
// controllers get none (H-3591), and with trusted publishing switched off nothing is rendered.
func TestR_NPM_022_TheEdgeSendsTheRegistryExchangeToApi(t *testing.T) {
	t.Parallel()
	_, docs := render(t, []string{gatewaySet()})
	ing := find(docs, "Ingress", "quader-npm-exchange")
	route := find(docs, "HTTPRoute", "quader-npm-exchange")
	if ing == nil || route == nil {
		t.Fatalf("Ingress %v, HTTPRoute %v: want both with HAProxy Ingress and gateway.enabled", ing != nil, route != nil)
	}

	t.Run("HAProxy Ingress: a regex path of an Ingress of its own onto the api Service", func(t *testing.T) {
		t.Parallel()
		if str(ing, "metadata", "annotations", "haproxy-ingress.github.io/path-type") != "regex" {
			t.Errorf("annotations = %v", at(ing, "metadata", "annotations"))
		}
		paths := list(ing, "spec", "rules", "0", "http", "paths")
		if len(paths) != 1 || str(paths[0], "pathType") != "ImplementationSpecific" || str(paths[0], "backend", "service", "name") != "quader-api" ||
			str(paths[0], "backend", "service", "port", "name") != "http" {
			t.Fatalf("paths = %v", paths)
		}
		wantExchangeOnly(t, str(paths[0], "path"))
	})

	t.Run("Gateway API: a RegularExpression rule of an HTTPRoute of its own on the same Gateway", func(t *testing.T) {
		t.Parallel()
		main := find(docs, "HTTPRoute", "quader")
		if str(route, "spec", "parentRefs", "0", "name") != str(main, "spec", "parentRefs", "0", "name") ||
			str(route, "spec", "hostnames", "0") != str(main, "spec", "hostnames", "0") {
			t.Errorf("parentRefs %v hostnames %v", at(route, "spec", "parentRefs"), at(route, "spec", "hostnames"))
		}
		rules := list(route, "spec", "rules")
		if len(rules) != 1 || str(rules[0], "matches", "0", "path", "type") != "RegularExpression" || str(rules[0], "backendRefs", "0", "name") != "quader-api" {
			t.Fatalf("rules = %v", rules)
		}
		wantExchangeOnly(t, str(rules[0], "matches", "0", "path", "value"))
	})

	t.Run("no rule on an edge without a regular expression the chart relies on, none when trusted publishing is off", func(t *testing.T) {
		t.Parallel()
		_, traefik := render(t, []string{gatewaySet()}, "ingress.backendTLS.controller=traefik", "gateway.enabled=false")
		_, off := render(t, []string{gatewaySet()}, "config.npm.trusted_publishing.enabled=false")
		for name, docs := range map[string][]doc{"traefik": traefik, "off": off} {
			if find(docs, "Ingress", "quader-npm-exchange") != nil || find(docs, "HTTPRoute", "quader-npm-exchange") != nil {
				t.Errorf("%s: an exchange rule is rendered", name)
			}
		}
	})
}

// wantExchangeOnly checks that an expression matches the exchange below a registry URL, whole-path or in part, and no other
// path of the registry URL.
func wantExchangeOnly(t *testing.T, expr string) {
	t.Helper()
	re, err := regexp.Compile(expr)
	if err != nil {
		t.Fatalf("%q: %v", expr, err)
	}
	whole := regexp.MustCompile("^(?:" + expr + ")$")
	for _, p := range []string{"/api/npm/it/npm-all/-/npm/v1/oidc/token/exchange/package/@acme%2fui", "/api/npm/web/npm-all/-/npm/v1/oidc/token/exchange/package/left-pad"} {
		if !re.MatchString(p) || !whole.MatchString(p) {
			t.Errorf("%q does not match %s", expr, p)
		}
	}
	for _, p := range []string{"/api/npm/it/npm-all/@acme%2fui", "/api/npm/it/npm-all/-/v1/login", "/api/npm/it/-/npm/v1/oidc/x", "/-/npm/v1/oidc/token/exchange/package/x"} {
		if re.MatchString(p) {
			t.Errorf("%q matches %s", expr, p)
		}
	}
}
