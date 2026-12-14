//go:build chart

package chart_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func extensionsSet() string { return filepath.Join(chartDir, "ci", "extensions.yaml") }

func containerNames(pod any, key string) []string {
	var out []string
	for _, c := range list(pod, key) {
		out = append(out, str(c, "name"))
	}
	return out
}

// TestR_HA_046_ExtensionPoints (R-HA-046): initContainers, sidecars and lifecycle reach every Deployment of api, packages and
// worker, pools included, and no scanner and no Job; a sidecar with restartPolicy: Always is a native sidecar after the init
// containers, another one a container beside Quader; every extension value is rendered with tpl; an extension container runs under
// Quader's security context unless it sets keys of its own; a preStop sleep is taken out of the grace period the process plans with
// and must fit into it.
func TestR_HA_046_ExtensionPoints(t *testing.T) {
	t.Parallel()
	_, docs := render(t, []string{extensionsSet()}, "api.pools[0].name=exports", "api.pools[0].paths[0]=/api/v1/exports")
	pods := podSpecs(docs)

	t.Run("every Deployment of api, packages and worker gets them, in order, and no scanner and no Job", func(t *testing.T) {
		t.Parallel()
		for name, pod := range pods {
			serving := false
			for _, d := range []string{"quader-api", "quader-api-exports", "quader-packages", "quader-worker"} {
				serving = serving || name == d
			}
			init, containers := strings.Join(containerNames(pod, "initContainers"), " "), strings.Join(containerNames(pod, "containers"), " ")
			switch {
			case serving:
				if init != "write-marker read-marker" || containers != "quader forwarder" {
					t.Errorf("%s: initContainers [%s], containers [%s]; want [write-marker read-marker], [quader forwarder]", name, init, containers)
				}
			case strings.Contains(init, "marker") || strings.Contains(containers, "forwarder"):
				t.Errorf("%s: initContainers [%s], containers [%s]; a scanner or a Job takes no extension container", name, init, containers)
			}
		}
		if _, ok := pods["quader-api-exports"]; !ok {
			t.Error("no Deployment quader-api-exports")
		}
	})

	api := pods["quader-api"]
	t.Run("every extension value is rendered with tpl", func(t *testing.T) {
		t.Parallel()
		if cmd := list(api, "initContainers", "0", "command"); len(cmd) != 3 || cmd[2] != "echo quader > /shared/marker" {
			t.Errorf("init container command = %v", cmd)
		}
		if str(api, "containers", "0", "envFrom", "0", "configMapRef", "name") != "quader-extra-env" {
			t.Errorf("envFrom = %v", at(api, "containers", "0", "envFrom"))
		}
		cm := find(docs, "ConfigMap", "quader-extra-env")
		if cm == nil || str(cm, "metadata", "labels", "app.kubernetes.io/instance") != "quader" {
			t.Errorf("extraObjects ConfigMap = %v", cm)
		}
	})

	t.Run("an extension container runs under Quader's security context, an entry's own keys over it", func(t *testing.T) {
		t.Parallel()
		for _, c := range append(list(api, "initContainers"), at(api, "containers", "1")) {
			sc := at(c, "securityContext")
			if at(sc, "readOnlyRootFilesystem") != true || at(sc, "allowPrivilegeEscalation") != false || str(sc, "capabilities", "drop", "0") != "ALL" {
				t.Errorf("%s securityContext = %v", str(c, "name"), sc)
			}
		}
		_, d := render(t, []string{extensionsSet()}, "sidecars[1].securityContext.readOnlyRootFilesystem=false")
		sc := at(podSpecs(d)["quader-api"], "containers", "1", "securityContext")
		if at(sc, "readOnlyRootFilesystem") != false || at(sc, "runAsNonRoot") != true {
			t.Errorf("forwarder securityContext = %v, want its own readOnlyRootFilesystem over Quader's", sc)
		}
	})

	t.Run("lifecycle is the Quader container's, and its preStop sleep is taken out of the grace period the process plans with", func(t *testing.T) {
		t.Parallel()
		if at(api, "containers", "0", "lifecycle", "preStop", "sleep", "seconds") != 10 {
			t.Errorf("lifecycle = %v", at(api, "containers", "0", "lifecycle"))
		}
		if at(api, "containers", "1", "lifecycle") != nil {
			t.Error("the sidecar got the lifecycle of the Quader container")
		}
		if got := str(envByName(api)["QUADER_RUNTIME_TERMINATION_GRACE_PERIOD"], "value"); got != "110s" {
			t.Errorf("QUADER_RUNTIME_TERMINATION_GRACE_PERIOD = %q, want 110s (120 s less the 10 s sleep)", got)
		}
		if got := str(envByName(pods["quader-worker"])["QUADER_RUNTIME_TERMINATION_GRACE_PERIOD"], "value"); got != "290s" {
			t.Errorf("worker QUADER_RUNTIME_TERMINATION_GRACE_PERIOD = %q, want 290s", got)
		}
	})

	t.Run("a preStop sleep that leaves the process too little of the grace period is refused", func(t *testing.T) {
		t.Parallel()
		renderFails(t, []string{extensionsSet()}, []string{"lifecycle.preStop.sleep.seconds=101"},
			"api.terminationGracePeriodSeconds (120) must be at least config.health.shutdown_drain_delay + 15 s + the preStop sleep of lifecycle (121 s)")
	})

	t.Run("by default the Deployments have no init container, no sidecar and no hook", func(t *testing.T) {
		t.Parallel()
		_, d := render(t, required())
		for _, name := range []string{"quader-api", "quader-packages", "quader-worker"} {
			pod := podSpecs(d)[name]
			if at(pod, "initContainers") != nil || len(list(pod, "containers")) != 1 || at(pod, "containers", "0", "lifecycle") != nil {
				t.Errorf("%s: initContainers %v, containers %v", name, containerNames(pod, "initContainers"), containerNames(pod, "containers"))
			}
		}
	})
}

// TestR_HA_044_ServiceValues (R-HA-044): the role Services take the edge values of a LoadBalancer, every Service of the chart the
// IP families, and a value the type cannot take is refused before anything is created.
func TestR_HA_044_ServiceValues(t *testing.T) {
	t.Parallel()
	_, docs := render(t, []string{extensionsSet()})
	t.Run("the role Services take type, source ranges and traffic policy, every Service the families", func(t *testing.T) {
		t.Parallel()
		services := ofKind(docs, "Service")
		if len(services) < 4 {
			t.Fatalf("%d Services", len(services))
		}
		for _, s := range services {
			name := str(s, "metadata", "name")
			if str(s, "spec", "ipFamilyPolicy") != "PreferDualStack" || strings.Join(strs(list(s, "spec", "ipFamilies")), ",") != "IPv6,IPv4" {
				t.Errorf("%s families = %v %v", name, at(s, "spec", "ipFamilyPolicy"), at(s, "spec", "ipFamilies"))
			}
			role := name == "quader-api" || name == "quader-packages"
			if role != (str(s, "spec", "externalTrafficPolicy") == "Local") ||
				role != (strings.Join(strs(list(s, "spec", "loadBalancerSourceRanges")), ",") == "10.0.0.0/8,fd00::/8") ||
				role != (str(s, "spec", "type") == "LoadBalancer") {
				t.Errorf("%s spec = %v", name, at(s, "spec"))
			}
		}
	})
	t.Run("by default no Service carries them", func(t *testing.T) {
		t.Parallel()
		_, d := render(t, required())
		for _, s := range ofKind(d, "Service") {
			for _, k := range []string{"ipFamilyPolicy", "ipFamilies", "externalTrafficPolicy", "loadBalancerSourceRanges"} {
				if at(s, "spec", k) != nil {
					t.Errorf("%s carries %s", str(s, "metadata", "name"), k)
				}
			}
		}
	})
	t.Run("a value the type cannot take is refused", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"service.loadBalancerSourceRanges[0]=10.0.0.0/8"}, "service.loadBalancerSourceRanges needs service.type: LoadBalancer (it is ClusterIP)")
		renderFails(t, required(), []string{"service.externalTrafficPolicy=Local"}, "service.externalTrafficPolicy needs service.type LoadBalancer or NodePort")
		renderFails(t, []string{extensionsSet()}, []string{"service.ipFamilyPolicy=SingleStack"}, "service.ipFamilies lists IPv6, IPv4 while service.ipFamilyPolicy is SingleStack")
		renderFails(t, required(), []string{"service.ipFamilies[0]=IPv5"}, "/service/ipFamilies/0")
		render(t, required(), "service.type=NodePort", "service.externalTrafficPolicy=Local")
	})
}

func strs(l []any) []string {
	out := make([]string, 0, len(l))
	for _, v := range l {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}
