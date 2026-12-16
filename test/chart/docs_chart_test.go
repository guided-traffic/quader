//go:build chart

// The render assertions of the chart deploy/helm/quader-docs (R-ARCH-039): the public documentation site's pods, their TLS, the
// network policy with ingress rules only, the legal texts as a ConfigMap, and the release pipeline that publishes the image and the
// chart. They share the helpers of chart_test.go and need helm at the pinned version, no cluster.
package chart_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const docsRelease = "quader-docs"

func docsChartDir() string { return filepath.Join(repoRoot, "deploy", "helm", "quader-docs") }

func docsSet(name string) string { return filepath.Join(docsChartDir(), "ci", name+".yaml") }

func docsArgs(files []string, sets []string) []string {
	args := []string{"template", docsRelease, docsChartDir(), "--namespace", "docs", "--api-versions", gatewayAPIVersions[0]}
	for _, f := range files {
		args = append(args, "-f", f)
	}
	for _, s := range sets {
		args = append(args, "--set", s)
	}
	return args
}

func docsRender(t *testing.T, files []string, sets ...string) []doc {
	t.Helper()
	out, stderr, err := helm(t, docsArgs(files, sets)...)
	if err != nil {
		t.Fatalf("helm template failed: %v\n%s", err, stderr)
	}
	return parse(t, out)
}

func docsArgsOf(t *testing.T, docs []doc) []string {
	t.Helper()
	d := find(docs, "Deployment", docsRelease)
	if d == nil {
		t.Fatal("no Deployment quader-docs")
	}
	var out []string
	for _, a := range list(d, "spec", "template", "spec", "containers", "0", "args") {
		out = append(out, a.(string))
	}
	return out
}

func TestR_ARCH_039_TheDocsChartRendersTheSite(t *testing.T) {
	t.Parallel()
	docs := docsRender(t, []string{docsSet("required-only")})
	d := find(docs, "Deployment", docsRelease)
	pod := at(d, "spec", "template", "spec")
	c := at(pod, "containers", "0")
	t.Run("two pods on two hosts with a PDB", func(t *testing.T) {
		t.Parallel()
		if at(d, "spec", "replicas") != 2 {
			t.Errorf("replicas %v", at(d, "spec", "replicas"))
		}
		found := false
		for _, tsc := range list(pod, "topologySpreadConstraints") {
			if str(tsc, "topologyKey") == "kubernetes.io/hostname" && str(tsc, "whenUnsatisfiable") == "DoNotSchedule" {
				found = true
			}
		}
		if !found {
			t.Error("no host spreading with DoNotSchedule")
		}
		if pdb := find(docs, "PodDisruptionBudget", docsRelease); pdb == nil || at(pdb, "spec", "maxUnavailable") != 1 {
			t.Errorf("PDB %v", pdb)
		}
	})
	t.Run("the image of the release", func(t *testing.T) {
		t.Parallel()
		raw, err := os.ReadFile(filepath.Join(docsChartDir(), "Chart.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "appVersion: 0.0.0-dev") || str(c, "image") != "docker.io/guidedtraffic/quader-docs:0.0.0-dev" {
			t.Errorf("image %q", str(c, "image"))
		}
	})
	t.Run("the restricted Pod Security Standard and nothing writable", func(t *testing.T) {
		t.Parallel()
		sc := at(c, "securityContext")
		if at(sc, "allowPrivilegeEscalation") != false || at(sc, "readOnlyRootFilesystem") != true || at(sc, "runAsNonRoot") != true ||
			str(sc, "seccompProfile", "type") != "RuntimeDefault" || !slices.Equal(list(sc, "capabilities", "drop"), []any{"ALL"}) {
			t.Errorf("securityContext %v", sc)
		}
		if at(pod, "automountServiceAccountToken") != false || at(pod, "securityContext", "runAsNonRoot") != true {
			t.Errorf("pod %v", at(pod, "securityContext"))
		}
		for _, v := range list(pod, "volumes") {
			if at(v, "emptyDir") != nil || at(v, "persistentVolumeClaim") != nil {
				t.Errorf("a writable volume %v", v)
			}
		}
	})
	t.Run("TLS from the mounted pair of cert-manager, probes over HTTPS", func(t *testing.T) {
		t.Parallel()
		args := docsArgsOf(t, docs)
		for _, want := range []string{
			"--tls-cert=/var/run/secrets/quader-docs/tls/tls.crt", "--tls-key=/var/run/secrets/quader-docs/tls/tls.key",
			"--tls-reload-interval=10s", "--url=https://docs.example.com/", "--base=/",
		} {
			if !slices.Contains(args, want) {
				t.Errorf("args %v lack %s", args, want)
			}
		}
		if slices.Contains(args, "--plain-http") {
			t.Error("--plain-http with TLS")
		}
		if str(pod, "volumes", "0", "secret", "secretName") != "quader-docs-tls" || str(c, "volumeMounts", "0", "mountPath") != "/var/run/secrets/quader-docs/tls" ||
			at(c, "volumeMounts", "0", "subPath") != nil {
			t.Errorf("the pair is not mounted as a directory: %v %v", list(pod, "volumes"), list(c, "volumeMounts"))
		}
		cert := find(docs, "Certificate", "quader-docs-tls")
		if cert == nil || str(cert, "spec", "issuerRef", "name") != "internal-ca" || !slices.Contains(list(cert, "spec", "dnsNames"), any("quader-docs.docs.svc")) {
			t.Errorf("Certificate %v", cert)
		}
		for _, p := range []string{"startupProbe", "livenessProbe", "readinessProbe"} {
			if str(c, p, "httpGet", "scheme") != "HTTPS" || str(c, p, "httpGet", "port") != "ops" {
				t.Errorf("%s %v", p, at(c, p))
			}
		}
		ing := find(docs, "Ingress", docsRelease)
		ann := at(ing, "metadata", "annotations")
		if str(ann, "haproxy-ingress.github.io/secure-backends") != "true" || str(ann, "haproxy-ingress.github.io/secure-sni") != "quader-docs.docs.svc" ||
			str(ing, "spec", "rules", "0", "host") != "docs.example.com" {
			t.Errorf("Ingress %v", ing)
		}
	})
	t.Run("no legal page without a text", func(t *testing.T) {
		t.Parallel()
		if find(docs, "ConfigMap", "quader-docs-legal") != nil {
			t.Error("a ConfigMap of legal texts without a text")
		}
		for _, a := range docsArgsOf(t, docs) {
			if strings.Contains(a, "imprint") || strings.Contains(a, "privacy") {
				t.Errorf("arg %s without a text", a)
			}
		}
	})
}

func TestR_ARCH_039_TheDocsNetworkPolicyHasIngressRulesOnly(t *testing.T) {
	t.Parallel()
	for _, set := range []string{"required-only", "gateway-legal"} {
		docs := docsRender(t, []string{docsSet(set)})
		nps := ofKind(docs, "NetworkPolicy")
		if len(nps) != 1 {
			t.Fatalf("%s: %d policies", set, len(nps))
		}
		np := nps[0]
		if !slices.Equal(list(np, "spec", "policyTypes"), []any{"Ingress"}) || at(np, "spec", "egress") != nil {
			t.Errorf("%s: policy types %v, egress %v", set, list(np, "spec", "policyTypes"), at(np, "spec", "egress"))
		}
		for _, r := range list(np, "spec", "ingress") {
			if len(list(r, "ports")) == 0 || len(list(r, "from")) == 0 {
				t.Errorf("%s: a rule without a port or a peer: %v", set, r)
			}
		}
	}
	docs := docsRender(t, []string{docsSet("required-only")})
	if rules := list(ofKind(docs, "NetworkPolicy")[0], "spec", "ingress"); len(rules) != 1 || at(rules[0], "ports", "0", "port") != 8443 {
		t.Errorf("without a probe peer the ops port has a rule: %v", rules)
	}
}

func TestR_ARCH_039_TheLegalTextsAreAConfigMapOfTheValues(t *testing.T) {
	t.Parallel()
	docs := docsRender(t, []string{docsSet("gateway-legal")})
	cm := find(docs, "ConfigMap", "quader-docs-legal")
	if cm == nil || !strings.HasPrefix(str(cm, "data", "imprint.md"), "# Impressum\n\nExample Operations GmbH\\\nMusterstraße 1") ||
		!strings.HasPrefix(str(cm, "data", "privacy.md"), "# Datenschutzerklärung") {
		t.Fatalf("ConfigMap %v", cm)
	}
	args := docsArgsOf(t, docs)
	for _, want := range []string{
		"--imprint-file=/etc/quader-docs/legal/imprint.md", "--privacy-file=/etc/quader-docs/legal/privacy.md",
		"--base=/handbook/", "--url=https://docs.example.com/handbook/",
	} {
		if !slices.Contains(args, want) {
			t.Errorf("args %v lack %s", args, want)
		}
	}
	only := docsRender(t, []string{docsSet("required-only")}, "legal.privacy=We keep no record.")
	if cm := find(only, "ConfigMap", "quader-docs-legal"); cm == nil || str(cm, "data", "imprint.md") != "" || str(cm, "data", "privacy.md") != "We keep no record." {
		t.Errorf("one text: %v", cm)
	}
	sum := func(docs []doc) string {
		return str(find(docs, "Deployment", docsRelease), "spec", "template", "metadata", "annotations", "checksum/legal")
	}
	if a, b := sum(docsRender(t, []string{docsSet("required-only")})), sum(only); a == "" || a == b {
		t.Errorf("checksum/legal %q and %q: a new text must roll the pods", a, b)
	}
	if route := find(docs, "HTTPRoute", docsRelease); route == nil || str(route, "spec", "rules", "0", "matches", "0", "path", "value") != "/handbook/" {
		t.Errorf("HTTPRoute %v", route)
	}
	if p := find(docs, "BackendTLSPolicy", docsRelease); p == nil || str(p, "spec", "validation", "hostname") != "quader-docs.docs.svc" {
		t.Errorf("BackendTLSPolicy %v", p)
	}
	if find(docs, "Certificate", "quader-docs-tls") != nil {
		t.Error("a Certificate beside tls.existingSecret")
	}
}

func TestR_ARCH_039_TheDocsChartRefusesAnOpenOrIncompleteSite(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		sets []string
		want string
	}{
		"no host":             {[]string{"ingress.hosts=null"}, "ingress.hosts"},
		"no peer":             {[]string{"networkPolicy.ingress.site.from=null"}, "networkPolicy.ingress.site.from"},
		"no issuer":           {[]string{"tls.certManager.issuerRef.name="}, "issuerRef.name"},
		"a base path":         {[]string{"site.basePath=/docs"}, "site.basePath"},
		"a Gateway alone":     {[]string{"gateway.enabled=true"}, "gateway.parentRefs"},
		"an imprint too long": {[]string{"legal.imprint=" + strings.Repeat("x", 65537)}, "/legal/imprint"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, stderr, err := helm(t, docsArgs([]string{docsSet("required-only")}, c.sets)...)
			if err == nil {
				t.Fatalf("rendered (%d bytes)", len(out))
			}
			if !strings.Contains(stderr, c.want) {
				t.Errorf("the error does not name %s:\n%s", c.want, stderr)
			}
		})
	}
	plain := docsRender(t, []string{docsSet("plaintext")})
	if args := docsArgsOf(t, plain); !slices.Contains(args, "--plain-http") || find(plain, "Certificate", "quader-docs-tls") != nil || len(ofKind(plain, "NetworkPolicy")) != 0 {
		t.Errorf("plaintext: %v", args)
	}
}

// TestR_ARCH_039_TheReleaseBuildsThePublicDocumentation: build.yml builds the image of the Containerfile's target docs with the
// SBOM generator of the pinned syft, asserts and tags it like the product's, writes its SPDX file, scans it, and packages the chart
// quader-docs with the others.
func TestR_ARCH_039_TheReleaseBuildsThePublicDocumentation(t *testing.T) {
	t.Parallel()
	w := loadBuildWorkflow(t)
	var build bool
	for _, s := range w.Jobs["build"].Steps {
		if s.ID == "build_docs" {
			build = true
			if s.With["target"] != "docs" || s.With["sbom"] != "generator=${{ steps.sbom_generator.outputs.image }}" || s.With["provenance"] != "true" ||
				!strings.Contains(s.With["outputs"], "name=guidedtraffic/quader-docs,push-by-digest=true") {
				t.Errorf("the docs image's build step: %v", s.With)
			}
		}
	}
	if !build {
		t.Fatal("the job build has no step with id build_docs")
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "build.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`tools/sbom-generator/creators.sh image "guidedtraffic/quader-docs@${DIGEST}"`,
		`"registry:guidedtraffic/quader-docs:${VERSION}" --select-catalogers +sbom-cataloger -o spdx-json`,
		"image: guidedtraffic/quader-docs:${{ steps.version.outputs.version }}",
		"for chart in quader quader-bastion quader-docs quader/charts/quader-docs-search; do",
		"helm package quader/ quader-bastion/ quader-docs/ quader/charts/quader-docs-search/",
		"quader-docs-${{ steps.version.outputs.version }}.tgz",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("build.yml lacks %q", want)
		}
	}
	// The registry of the SBOM generator is removed after both images are built.
	steps := w.Jobs["build"].Steps
	idx := func(id string) int {
		for i, s := range steps {
			if s.ID == id || s.Name == id {
				return i
			}
		}
		return -1
	}
	if b, r := idx("build_docs"), idx("Remove the SBOM generator registry"); b < 0 || r < b {
		t.Errorf("the generator's registry goes at step %d, before the docs image's build at %d", r, b)
	}
}

// TestR_AGENT_021_TheDocsChartRoutesMCPToTheSearch: with mcp.service the chart routes /mcp of the site's hosts exactly to the
// search's Service, in an Ingress of its own that verifies the search's certificate by its Service's name and carries no annotation
// of the site's Ingress, and in the HTTPRoute with a BackendTLSPolicy of the search; the site's llms.txt names the endpoint. Without
// it nothing of the kind renders.
func TestR_AGENT_021_TheDocsChartRoutesMCPToTheSearch(t *testing.T) {
	t.Parallel()
	off := docsRender(t, []string{docsSet("required-only")})
	if find(off, "Ingress", docsRelease+"-mcp") != nil || slices.ContainsFunc(docsArgsOf(t, off), func(a string) bool { return strings.HasPrefix(a, "--mcp-url") }) {
		t.Error("without mcp.service the chart routes /mcp or names it")
	}

	on := docsRender(t, []string{docsSet("required-only")}, "mcp.service=quader-docs-search", "ingress.annotations.cert-manager\\.io/cluster-issuer=letsencrypt")
	ing := find(on, "Ingress", docsRelease+"-mcp")
	if ing == nil {
		t.Fatal("no Ingress quader-docs-mcp")
	}
	rule := at(ing, "spec", "rules", "0")
	if str(rule, "host") != "docs.example.com" || str(rule, "http", "paths", "0", "path") != "/mcp" || str(rule, "http", "paths", "0", "pathType") != "Exact" ||
		str(rule, "http", "paths", "0", "backend", "service", "name") != "quader-docs-search" ||
		at(rule, "http", "paths", "0", "backend", "service", "port", "number") != 8443 {
		t.Errorf("the rule %v", rule)
	}
	ann := at(ing, "metadata", "annotations")
	if str(ann, "haproxy-ingress.github.io/secure-backends") != "true" || str(ann, "haproxy-ingress.github.io/secure-sni") != "quader-docs-search.docs.svc" ||
		str(ann, "haproxy-ingress.github.io/secure-verify-ca-secret") != "quader-docs-search-tls" || str(ann, "cert-manager.io/cluster-issuer") != "" {
		t.Errorf("the annotations %v", ann)
	}
	if !slices.Contains(docsArgsOf(t, on), "--mcp-url=https://docs.example.com/mcp") {
		t.Errorf("the site's args %v", docsArgsOf(t, on))
	}
	plain := docsRender(t, []string{docsSet("required-only")}, "mcp.service=quader-docs-search", "mcp.tls=false")
	if a := at(find(plain, "Ingress", docsRelease+"-mcp"), "metadata", "annotations"); str(a, "haproxy-ingress.github.io/secure-backends") != "" {
		t.Errorf("mcp.tls=false keeps the TLS keys: %v", a)
	}

	gw := docsRender(t, []string{docsSet("gateway-legal")}, "mcp.service=quader-docs-search")
	route := find(gw, "HTTPRoute", docsRelease)
	if r := at(route, "spec", "rules", "1"); str(r, "matches", "0", "path", "type") != "Exact" || str(r, "matches", "0", "path", "value") != "/mcp" ||
		str(r, "backendRefs", "0", "name") != "quader-docs-search" {
		t.Errorf("the HTTPRoute's rule of /mcp %v", r)
	}
	if p := find(gw, "BackendTLSPolicy", docsRelease+"-mcp"); p == nil || str(p, "spec", "validation", "hostname") != "quader-docs-search.docs.svc" ||
		str(p, "spec", "targetRefs", "0", "name") != "quader-docs-search" {
		t.Errorf("the search's BackendTLSPolicy %v", p)
	}
}
