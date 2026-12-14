//go:build chart

package chart_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func gatewaySet() string { return filepath.Join(chartDir, "ci", "gateway.yaml") }

// edgeTable returns the (path, service) pairs the Ingress names for its first host, in order.
func edgeTable(docs []doc) []string {
	var out []string
	for _, p := range list(find(docs, "Ingress", "quader"), "spec", "rules", "0", "http", "paths") {
		out = append(out, fmt.Sprintf("%s>%s", str(p, "path"), str(p, "backend", "service", "name")))
	}
	return out
}

// routeTable returns the (path, service) pairs the HTTPRoute names, one per rule, in order.
func routeTable(t *testing.T, route doc) []string {
	t.Helper()
	var out []string
	for _, r := range list(route, "spec", "rules") {
		m := list(r, "matches")
		if len(m) != 1 || str(m[0], "path", "type") != "PathPrefix" {
			t.Errorf("rule matches = %v, want exactly one PathPrefix", m)
			continue
		}
		refs := list(r, "backendRefs")
		if len(refs) != 1 {
			t.Errorf("rule backendRefs = %v, want one", refs)
			continue
		}
		out = append(out, fmt.Sprintf("%s>%s", str(m[0], "path", "value"), str(refs[0], "name")))
	}
	return out
}

// TestR_HA_038_GatewayAPIExposure (R-HA-038): gateway.enabled renders an HTTPRoute on the parentRefs with one
// PathPrefix rule per row of the Ingress's table, timeouts and filters on every rule, BackendTLSPolicies for the
// Services it names; Ingress and HTTPRoute may run side by side; nothing renders when it is off; the Gateway API
// and the values are checked before anything is created.
func TestR_HA_038_GatewayAPIExposure(t *testing.T) {
	t.Parallel()
	t.Run("the HTTPRoute is not rendered by default", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		if got := ofKind(docs, "HTTPRoute"); len(got) != 0 {
			t.Errorf("%d HTTPRoutes rendered with gateway.enabled false", len(got))
		}
	})

	_, docs := render(t, []string{gatewaySet()})
	route := find(docs, "HTTPRoute", "quader")
	if route == nil {
		t.Fatal("no HTTPRoute quader with gateway.enabled")
	}

	t.Run("it attaches to gateway.parentRefs with the host of the base URL", func(t *testing.T) {
		t.Parallel()
		if str(route, "apiVersion") != "gateway.networking.k8s.io/v1" {
			t.Errorf("apiVersion = %q", str(route, "apiVersion"))
		}
		pr := list(route, "spec", "parentRefs")
		if len(pr) != 1 || str(pr[0], "name") != "shared" || str(pr[0], "namespace") != "gateway-system" || str(pr[0], "sectionName") != "https" {
			t.Errorf("parentRefs = %v", pr)
		}
		hn := list(route, "spec", "hostnames")
		if len(hn) != 1 || hn[0] != "quader.example.com" {
			t.Errorf("hostnames = %v, want [quader.example.com]", hn)
		}
	})

	t.Run("one PathPrefix rule per row of the Ingress's table, most specific first, to the Service of its role", func(t *testing.T) {
		t.Parallel()
		got, want := routeTable(t, route), edgeTable(docs)
		if len(want) < 7 {
			t.Fatalf("the Ingress table has %d rows: %v", len(want), want)
		}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("HTTPRoute rules = %v\nIngress rows   = %v", got, want)
		}
		for _, row := range []string{"/api/v1/exports>quader-api-exports", "/api/v1>quader-api", "/api>quader-packages", "/files>quader-packages", "/v2>quader-packages", "/.well-known>quader-packages", "/>quader-api"} {
			found := false
			for _, g := range got {
				found = found || g == row
			}
			if !found {
				t.Errorf("no rule %s in %v", row, got)
			}
		}
	})

	t.Run("every rule carries the timeouts, the filters and the Service port", func(t *testing.T) {
		t.Parallel()
		for i, r := range list(route, "spec", "rules") {
			if str(r, "timeouts", "request") != "2h" || str(r, "timeouts", "backendRequest") != "90m" {
				t.Errorf("rule %d timeouts = %v", i, at(r, "timeouts"))
			}
			f := list(r, "filters")
			if len(f) != 1 || str(f[0], "type") != "RequestHeaderModifier" {
				t.Errorf("rule %d filters = %v", i, f)
			}
			if at(r, "backendRefs", "0", "port") != 8080 {
				t.Errorf("rule %d port = %v, want 8080", i, at(r, "backendRefs", "0", "port"))
			}
		}
	})

	t.Run("Ingress and HTTPRoute are rendered together", func(t *testing.T) {
		t.Parallel()
		if find(docs, "Ingress", "quader") == nil {
			t.Error("no Ingress beside the HTTPRoute")
		}
	})

	t.Run("one BackendTLSPolicy per Service the HTTPRoute names", func(t *testing.T) {
		t.Parallel()
		services := map[string]bool{}
		for _, row := range routeTable(t, route) {
			services[strings.SplitN(row, ">", 2)[1]] = true
		}
		for svc := range services {
			p := find(docs, "BackendTLSPolicy", svc)
			if p == nil {
				t.Errorf("no BackendTLSPolicy %s", svc)
				continue
			}
			if str(p, "spec", "targetRefs", "0", "name") != svc || str(p, "spec", "targetRefs", "0", "kind") != "Service" {
				t.Errorf("policy %s targetRefs = %v", svc, at(p, "spec", "targetRefs"))
			}
		}
		if got := len(ofKind(docs, "BackendTLSPolicy")); got != len(services) {
			t.Errorf("%d BackendTLSPolicies for %d Services", got, len(services))
		}
	})

	t.Run("hostnames, labels, annotations and extraRules come from the values", func(t *testing.T) {
		t.Parallel()
		_, d := render(t, required(),
			"gateway.enabled=true", "gateway.parentRefs[0].name=shared",
			"gateway.hostnames[0]=a.example.com", "gateway.hostnames[1]=b.example.com",
			"gateway.labels.team=platform", "gateway.annotations.note=x",
			"gateway.extraRules[0].matches[0].path.type=PathPrefix", "gateway.extraRules[0].matches[0].path.value=/extra",
			"gateway.extraRules[0].backendRefs[0].name=other", "gateway.extraRules[0].backendRefs[0].port=80")
		r := find(d, "HTTPRoute", "quader")
		if r == nil {
			t.Fatal("no HTTPRoute")
		}
		if hn := list(r, "spec", "hostnames"); len(hn) != 2 || hn[0] != "a.example.com" || hn[1] != "b.example.com" {
			t.Errorf("hostnames = %v", hn)
		}
		if str(r, "metadata", "labels", "team") != "platform" || str(r, "metadata", "annotations", "note") != "x" {
			t.Errorf("metadata = %v", at(r, "metadata"))
		}
		rules := list(r, "spec", "rules")
		last := rules[len(rules)-1]
		if str(last, "matches", "0", "path", "value") != "/extra" || str(last, "backendRefs", "0", "name") != "other" {
			t.Errorf("last rule = %v, want the extra rule", last)
		}
		if str(rules[0], "timeouts", "request") != "3600s" || str(rules[0], "timeouts", "backendRequest") != "3600s" {
			t.Errorf("default timeouts = %v, want 3600s", at(rules[0], "timeouts"))
		}
		if len(list(rules[0], "filters")) != 0 {
			t.Errorf("filters = %v by default", at(rules[0], "filters"))
		}
	})

	t.Run("without the Gateway API in the cluster the render fails before anything is created", func(t *testing.T) {
		t.Parallel()
		args := []string{"template", "quader", chartDir, "--namespace", "default", "-f", gatewaySet()}
		_, stderr, err := helm(t, args...)
		if err == nil {
			t.Fatal("helm template succeeded without the Gateway API capability")
		}
		if !strings.Contains(stderr, "gateway.enabled needs the Gateway API") {
			t.Errorf("error does not name the Gateway API:\n%s", stderr)
		}
	})

	t.Run("gateway.parentRefs is required", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"gateway.enabled=true"}, "gateway.parentRefs is required")
	})

	t.Run("backendRequest must not exceed request", func(t *testing.T) {
		t.Parallel()
		renderFails(t, []string{gatewaySet()}, []string{"gateway.timeouts.backendRequest=3h"}, "gateway.timeouts.backendRequest (3h) must not exceed gateway.timeouts.request (2h)")
		renderFails(t, []string{gatewaySet()}, []string{"gateway.timeouts.request=30m", "gateway.timeouts.backendRequest=1h"}, "must not exceed")
		// A request timeout of 0s is "no timeout" in the Gateway API: nothing to exceed.
		render(t, []string{gatewaySet()}, "gateway.timeouts.request=0s", "gateway.timeouts.backendRequest=1h")
	})

	t.Run("a timeout that is no Gateway API duration is refused by the schema", func(t *testing.T) {
		t.Parallel()
		renderFails(t, []string{gatewaySet()}, []string{"gateway.timeouts.request=forever"}, "/gateway/timeouts/request")
	})

	t.Run("an unknown gateway key is refused", func(t *testing.T) {
		t.Parallel()
		renderFails(t, []string{gatewaySet()}, []string{"gateway.parentRef=x"}, "/gateway")
	})
}

func gatewayCreateSet() string { return filepath.Join(chartDir, "ci", "gateway-create.yaml") }

// TestR_HA_053_ChartCreatedGateway (R-HA-053): gateway.create.enabled renders the Gateway <fullname>-gateway of the class with the
// listeners of the values, as an ordinary object of the release that helm uninstall removes, and attaches the HTTPRoute to its HTTPS
// listeners by sectionName before gateway.parentRefs, to an HTTP listener only with gateway.create.routeHTTPListeners; the chart
// creates no TLS Secret; the values are checked before anything is created.
func TestR_HA_053_ChartCreatedGateway(t *testing.T) {
	t.Parallel()
	t.Run("no Gateway without gateway.create", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{gatewaySet()})
		if got := ofKind(docs, "Gateway"); len(got) != 0 {
			t.Errorf("%d Gateways rendered with gateway.create.enabled false", len(got))
		}
	})

	_, docs := render(t, []string{gatewayCreateSet()})
	gw := find(docs, "Gateway", "quader-gateway")
	if gw == nil {
		t.Fatal("no Gateway quader-gateway with gateway.create.enabled")
	}

	t.Run("the Gateway carries the class, the listeners rendered with tpl and the annotations", func(t *testing.T) {
		t.Parallel()
		if str(gw, "apiVersion") != "gateway.networking.k8s.io/v1" || str(gw, "spec", "gatewayClassName") != "envoy-gateway" {
			t.Errorf("Gateway = %v", gw)
		}
		ls := list(gw, "spec", "listeners")
		if len(ls) != 1 || str(ls[0], "name") != "https" || str(ls[0], "protocol") != "HTTPS" || at(ls[0], "port") != 443 ||
			str(ls[0], "hostname") != "quader.example.com" || str(ls[0], "tls", "certificateRefs", "0", "name") != "quader-gateway-tls" {
			t.Errorf("listeners = %v", ls)
		}
		if str(gw, "metadata", "annotations", "cert-manager.io/cluster-issuer") != "letsencrypt" {
			t.Errorf("annotations = %v", at(gw, "metadata", "annotations"))
		}
		if str(gw, "metadata", "labels", "app.kubernetes.io/component") != "gateway" {
			t.Errorf("labels = %v", at(gw, "metadata", "labels"))
		}
	})

	t.Run("it is an ordinary object of the release, which helm uninstall removes, and the chart makes no TLS Secret", func(t *testing.T) {
		t.Parallel()
		for _, k := range []string{"helm.sh/hook", "helm.sh/resource-policy"} {
			if v := str(gw, "metadata", "annotations", k); v != "" {
				t.Errorf("the Gateway carries %s: %s", k, v)
			}
		}
		if got := ofKind(docs, "Secret"); len(got) != 0 {
			t.Errorf("%d Secrets rendered", len(got))
		}
	})

	t.Run("the HTTPRoute attaches to the Gateway of the release first, then to gateway.parentRefs", func(t *testing.T) {
		t.Parallel()
		pr := list(find(docs, "HTTPRoute", "quader"), "spec", "parentRefs")
		if len(pr) != 2 || str(pr[0], "name") != "quader-gateway" || str(pr[0], "sectionName") != "https" || at(pr[0], "namespace") != nil ||
			str(pr[1], "name") != "shared" {
			t.Errorf("parentRefs = %v", pr)
		}
	})

	// An HTTP listener beside the HTTPS one, as an operator adds it for a redirect.
	plain := []string{"gateway.create.listeners[1].name=http", "gateway.create.listeners[1].protocol=HTTP", "gateway.create.listeners[1].port=80"}
	t.Run("an HTTP listener of the Gateway does not carry the route, so Quader is never served there in plain text", func(t *testing.T) {
		t.Parallel()
		_, d := render(t, []string{gatewayCreateSet()}, plain...)
		if ls := list(find(d, "Gateway", "quader-gateway"), "spec", "listeners"); len(ls) != 2 {
			t.Fatalf("listeners = %v", ls)
		}
		pr := list(find(d, "HTTPRoute", "quader"), "spec", "parentRefs")
		if len(pr) != 2 || str(pr[0], "sectionName") != "https" || str(pr[1], "name") != "shared" {
			t.Errorf("parentRefs = %v, want the HTTPS listener of quader-gateway and shared alone", pr)
		}
	})

	t.Run("with gateway.create.routeHTTPListeners the route attaches to the HTTP listener too", func(t *testing.T) {
		t.Parallel()
		_, d := render(t, []string{gatewayCreateSet()}, append(plain, "gateway.create.routeHTTPListeners=true")...)
		pr := list(find(d, "HTTPRoute", "quader"), "spec", "parentRefs")
		if len(pr) != 3 || str(pr[0], "sectionName") != "https" || str(pr[1], "name") != "quader-gateway" || str(pr[1], "sectionName") != "http" {
			t.Errorf("parentRefs = %v, want both listeners of quader-gateway, then shared", pr)
		}
	})

	t.Run("with the Gateway of the release gateway.parentRefs may be empty", func(t *testing.T) {
		t.Parallel()
		_, d := render(t, []string{gatewayCreateSet()}, "gateway.parentRefs=null")
		pr := list(find(d, "HTTPRoute", "quader"), "spec", "parentRefs")
		if len(pr) != 1 || str(pr[0], "name") != "quader-gateway" {
			t.Errorf("parentRefs = %v", pr)
		}
	})

	t.Run("without the Gateway kind in the cluster the render fails before anything is created", func(t *testing.T) {
		t.Parallel()
		args := []string{"template", "quader", chartDir, "--namespace", "default", "-f", gatewayCreateSet(), "--api-versions", gatewayAPIVersions[0]}
		_, stderr, err := helm(t, args...)
		if err == nil || !strings.Contains(stderr, "gateway.create.enabled needs the Gateway API") {
			t.Errorf("helm template = %v\n%s", err, stderr)
		}
	})

	t.Run("the values are checked", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"gateway.create.enabled=true", "gateway.create.gatewayClassName=x"}, "gateway.create.enabled needs gateway.enabled")
		renderFails(t, []string{gatewayCreateSet()}, []string{"gateway.create.gatewayClassName="}, "gateway.create.gatewayClassName is required")
		renderFails(t, []string{gatewayCreateSet()}, []string{"gateway.create.listeners=null"}, "gateway.create.listeners is required")
		renderFails(t, []string{gatewayCreateSet()}, []string{"gateway.create.listeners[0].tls=null"}, "gateway.create.listeners entry https is HTTPS without tls.certificateRefs")
		renderFails(t, []string{gatewayCreateSet()}, []string{"gateway.create.listeners[1].name=https", "gateway.create.listeners[1].protocol=HTTP", "gateway.create.listeners[1].port=80"},
			"names the listener https twice")
		renderFails(t, []string{gatewayCreateSet()}, []string{"gateway.create.listeners[0].port=0"}, "/gateway/create/listeners/0/port")
		renderFails(t, []string{gatewayCreateSet()}, []string{"gateway.create.listeners[0].protocol=HTTP", "gateway.create.listeners[0].port=80", "gateway.create.listeners[0].tls=null"},
			"gateway.create.listeners has no HTTPS listener", "gateway.create.routeHTTPListeners")
	})
}

// TestServiceMonitor (R-HA-045, the ServiceMonitor bullet only; the alerts of that requirement are not complete,
// see docs/developer/helm-chart.md): the ops port of <fullname>-ops, every pod, with the fixed role and pool
// relabelings first, the bearer token with config.metrics.auth static and the CA of the listener with TLS.
func TestServiceMonitor(t *testing.T) {
	t.Parallel()
	t.Run("not rendered by default", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		if got := ofKind(docs, "ServiceMonitor"); len(got) != 0 {
			t.Errorf("%d ServiceMonitors rendered with metrics.serviceMonitor.enabled false", len(got))
		}
	})

	_, docs := render(t, required(), "metrics.serviceMonitor.enabled=true",
		"metrics.serviceMonitor.labels.release=kube-prometheus-stack",
		"metrics.serviceMonitor.relabelings[0].targetLabel=extra", "metrics.serviceMonitor.relabelings[0].replacement=x",
		"metrics.serviceMonitor.metricRelabelings[0].action=drop", "metrics.serviceMonitor.metricRelabelings[0].sourceLabels[0]=__name__", "metrics.serviceMonitor.metricRelabelings[0].regex=go_.*")
	sm := find(docs, "ServiceMonitor", "quader")
	if sm == nil {
		t.Fatal("no ServiceMonitor quader")
	}
	ep := at(sm, "spec", "endpoints", "0")

	t.Run("it scrapes the ops port of <fullname>-ops at /metrics", func(t *testing.T) {
		t.Parallel()
		if str(ep, "port") != "ops" || str(ep, "path") != "/metrics" || str(ep, "interval") != "30s" || str(ep, "scrapeTimeout") != "10s" {
			t.Errorf("endpoint = %v", ep)
		}
		sel := at(sm, "spec", "selector", "matchLabels")
		if str(sel, "app.kubernetes.io/component") != "ops" || str(sel, "app.kubernetes.io/instance") != "quader" {
			t.Errorf("selector = %v", sel)
		}
		ops := find(docs, "Service", "quader-ops")
		if ops == nil {
			t.Fatal("no Service quader-ops")
		}
		for k, v := range sel.(map[string]any) {
			if str(ops, "metadata", "labels", k) != v {
				t.Errorf("the selector %s=%v does not match the labels of quader-ops: %v", k, v, at(ops, "metadata", "labels"))
			}
		}
		if names := at(sm, "spec", "namespaceSelector", "matchNames"); fmt.Sprint(names) != "[default]" {
			t.Errorf("namespaceSelector = %v", names)
		}
	})

	t.Run("the role and pool relabelings come first, the values' after them", func(t *testing.T) {
		t.Parallel()
		rel := list(ep, "relabelings")
		if len(rel) != 3 {
			t.Fatalf("relabelings = %v", rel)
		}
		if str(rel[0], "targetLabel") != "role" || fmt.Sprint(at(rel[0], "sourceLabels")) != "[__meta_kubernetes_pod_label_app_kubernetes_io_component]" {
			t.Errorf("relabeling 0 = %v", rel[0])
		}
		if str(rel[1], "targetLabel") != "pool" || fmt.Sprint(at(rel[1], "sourceLabels")) != "[__meta_kubernetes_pod_label_quader_pool]" {
			t.Errorf("relabeling 1 = %v", rel[1])
		}
		if str(rel[2], "targetLabel") != "extra" {
			t.Errorf("relabeling 2 = %v", rel[2])
		}
		if mr := list(ep, "metricRelabelings"); len(mr) != 1 || str(mr[0], "action") != "drop" {
			t.Errorf("metricRelabelings = %v", mr)
		}
		if str(sm, "metadata", "labels", "release") != "kube-prometheus-stack" {
			t.Errorf("labels = %v", at(sm, "metadata", "labels"))
		}
	})

	t.Run("the pod labels the relabelings read are on every serving pod", func(t *testing.T) {
		t.Parallel()
		// component is the role (api, packages, worker), quader/pool the pool name, empty on the main Deployments.
		for _, name := range []string{"quader-api", "quader-packages", "quader-worker"} {
			dep := find(docs, "Deployment", name)
			if dep == nil {
				t.Fatalf("no Deployment %s", name)
			}
			labels := at(dep, "spec", "template", "metadata", "labels")
			if str(labels, "app.kubernetes.io/component") != strings.TrimPrefix(name, "quader-") {
				t.Errorf("%s component = %v", name, labels)
			}
			if _, ok := labels.(map[string]any)["quader/pool"]; !ok {
				t.Errorf("%s carries no quader/pool label: %v", name, labels)
			}
		}
	})

	t.Run("R-HA-063 with TLS the endpoint verifies the pods under the ops name every pair carries, against ca.crt of the api kind's Secret", func(t *testing.T) {
		t.Parallel()
		if str(ep, "scheme") != "https" || str(ep, "tlsConfig", "serverName") != "quader-ops.default.svc" ||
			str(ep, "tlsConfig", "ca", "secret", "name") != "quader-tls-api" || str(ep, "tlsConfig", "ca", "secret", "key") != "ca.crt" {
			t.Errorf("tlsConfig = %v scheme %q", at(ep, "tlsConfig"), str(ep, "scheme"))
		}
		_, d := render(t, required(), "metrics.serviceMonitor.enabled=true", "tls.certManager.issuerRef.name=", "tls.existingSecrets.api=a",
			"tls.existingSecrets.packages=p", "tls.existingSecrets.worker=w", "tls.existingSecrets.vuln-scanner-grype=s", "tls.existingSecrets.malware-scanner-clamav=m", "tls.existingSecrets.malware-updater-freshclam=u")
		if got := str(at(find(d, "ServiceMonitor", "quader"), "spec", "endpoints", "0"), "tlsConfig", "ca", "secret", "name"); got != "a" {
			t.Errorf("CA Secret = %q, want the api kind's a", got)
		}
		_, plain := render(t, required(), "metrics.serviceMonitor.enabled=true", "tls.enabled=false", "tls.certManager.issuerRef.name=")
		pep := at(find(plain, "ServiceMonitor", "quader"), "spec", "endpoints", "0")
		if str(pep, "scheme") != "" || at(pep, "tlsConfig") != nil {
			t.Errorf("plain-HTTP endpoint = %v", pep)
		}
	})

	t.Run("the CA Secret is read from the namespace of the ServiceMonitor, so it must be the release namespace with TLS", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"metrics.serviceMonitor.enabled=true", "metrics.serviceMonitor.namespace=monitoring"}, "metrics.serviceMonitor.namespace (monitoring) must be the release namespace")
		_, d := render(t, required(), "metrics.serviceMonitor.enabled=true", "metrics.serviceMonitor.namespace=monitoring", "tls.enabled=false", "tls.certManager.issuerRef.name=")
		if str(find(d, "ServiceMonitor", "quader"), "metadata", "namespace") != "monitoring" {
			t.Error("the ServiceMonitor is not in the namespace set")
		}
	})

	t.Run("with config.metrics.auth static the bearer token comes from secrets.metricsToken", func(t *testing.T) {
		t.Parallel()
		if at(ep, "authorization") != nil {
			t.Errorf("authorization = %v without static metrics auth", at(ep, "authorization"))
		}
		_, d := render(t, required(), "metrics.serviceMonitor.enabled=true", "config.metrics.auth=static",
			"secrets.metricsToken.existingSecret=quader-metrics", "secrets.metricsToken.key=bearer")
		a := at(find(d, "ServiceMonitor", "quader"), "spec", "endpoints", "0", "authorization")
		if str(a, "type") != "Bearer" || str(a, "credentials", "name") != "quader-metrics" || str(a, "credentials", "key") != "bearer" {
			t.Errorf("authorization = %v", a)
		}
	})
}
