//go:build chart

// The render assertions of the chart deploy/helm/quader/charts/quader-docs-search (agent.md R-AGENT-019): one pod of the search and its read-only
// PostgreSQL, TLS on the search's listeners, a network policy with ingress rules only, the chart quader's subchart docsSearch, and the
// release pipeline that publishes the chart with the digests of its two images. They share the helpers of chart_test.go and need helm
// at the pinned version, no cluster.
package chart_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const docsSearchRelease = "quader-docs-search"

func docsSearchChartDir() string {
	return filepath.Join(chartDir, "charts", "quader-docs-search")
}

func docsSearchSet(name string) string {
	return filepath.Join(docsSearchChartDir(), "ci", name+".yaml")
}

func docsSearchRender(t *testing.T, files []string, sets ...string) []doc {
	t.Helper()
	out, stderr, err := helm(t, docsSearchArgs(files, sets)...)
	if err != nil {
		t.Fatalf("helm template failed: %v\n%s", err, stderr)
	}
	return parse(t, out)
}

func docsSearchArgs(files []string, sets []string) []string {
	args := []string{"template", docsSearchRelease, docsSearchChartDir(), "--namespace", "docs"}
	for _, f := range files {
		args = append(args, "-f", f)
	}
	for _, s := range sets {
		args = append(args, "--set", s)
	}
	return args
}

// docsSearchPod is the pod spec of the Deployment name and its containers by name, the init containers among them.
func docsSearchPod(t *testing.T, docs []doc, name string) (pod any, containers map[string]any) {
	t.Helper()
	d := find(docs, "Deployment", name)
	if d == nil {
		t.Fatalf("no Deployment %s", name)
	}
	pod = at(d, "spec", "template", "spec")
	containers = map[string]any{}
	for _, c := range append(list(pod, "initContainers"), list(pod, "containers")...) {
		containers[str(c, "name")] = c
	}
	return pod, containers
}

func stringsOf(v []any) []string {
	out := make([]string, 0, len(v))
	for _, a := range v {
		s, _ := a.(string)
		out = append(out, s)
	}
	return out
}

// quaderWithDocsSearch are the --set pairs that start the docs search beside Quader's required values.
var quaderWithDocsSearch = []string{
	"docsSearch.enabled=true", "docsSearch.tls.certManager.issuerRef.name=cluster-ca",
}

func TestR_AGENT_019_TheDocsSearchChartRendersOnePodOfTwoContainers(t *testing.T) {
	t.Parallel()
	docs := docsSearchRender(t, []string{docsSearchSet("required-only")})
	pod, cs := docsSearchPod(t, docs, docsSearchRelease)
	search, pg, copyData := cs["docs-search"], cs["postgres"], cs["pgdata"]
	t.Run("the search and its PostgreSQL in one pod, PostgreSQL a native sidecar after the copy of its data", func(t *testing.T) {
		t.Parallel()
		if len(list(pod, "containers")) != 1 || str(pod, "containers", "0", "name") != "docs-search" {
			t.Errorf("containers %v", list(pod, "containers"))
		}
		inits := list(pod, "initContainers")
		if len(inits) != 2 || str(inits[0], "name") != "pgdata" || str(inits[1], "name") != "postgres" || str(inits[1], "restartPolicy") != "Always" {
			t.Errorf("init containers %v", inits)
		}
		if got := stringsOf(list(copyData, "command")); !slices.Equal(got, []string{"cp", "-a", "/usr/share/quader-docs-search/pgdata", "/var/lib/quader-docs-search/"}) {
			t.Errorf("pgdata copies %v", got)
		}
		if len(ofKind(docs, "Deployment")) != 1 || at(find(docs, "Deployment", docsSearchRelease), "spec", "replicas") != 1 {
			t.Errorf("Deployments %d", len(ofKind(docs, "Deployment")))
		}
	})
	t.Run("PostgreSQL listens on no TCP port, only on the socket the search mounts, every transaction read-only", func(t *testing.T) {
		t.Parallel()
		args := strings.Join(stringsOf(list(pg, "args")), " ")
		for _, want := range []string{"-D /var/lib/quader-docs-search/pgdata", "-c listen_addresses= ", "-c unix_socket_directories=/run/postgresql", "-c default_transaction_read_only=on"} {
			if !strings.Contains(args+" ", want) {
				t.Errorf("postgres args %q lack %q", args, want)
			}
		}
		if at(pg, "ports") != nil {
			t.Errorf("postgres opens ports %v", at(pg, "ports"))
		}
		if !slices.Contains(stringsOf(list(search, "args")), "--database=host=/run/postgresql dbname=quader_docs user=quader_docs_search") {
			t.Errorf("docs-search args %v", list(search, "args"))
		}
		for _, c := range []any{search, pg} {
			found := false
			for _, m := range list(c, "volumeMounts") {
				found = found || (str(m, "name") == "socket" && str(m, "mountPath") == "/run/postgresql")
			}
			if !found {
				t.Errorf("%s does not mount the socket at /run/postgresql: %v", str(c, "name"), list(c, "volumeMounts"))
			}
		}
	})
	t.Run("read-only roots, no privileges, no token, nothing written that outlives the pod", func(t *testing.T) {
		t.Parallel()
		for name, c := range cs {
			sc := at(c, "securityContext")
			if at(sc, "readOnlyRootFilesystem") != true || at(sc, "allowPrivilegeEscalation") != false || at(sc, "privileged") != false ||
				at(sc, "runAsNonRoot") != true || str(sc, "seccompProfile", "type") != "RuntimeDefault" || !slices.Equal(list(sc, "capabilities", "drop"), []any{"ALL"}) {
				t.Errorf("%s securityContext %v", name, sc)
			}
		}
		if at(pod, "automountServiceAccountToken") != false || at(pod, "securityContext", "runAsNonRoot") != true || at(pod, "enableServiceLinks") != false {
			t.Errorf("pod %v", pod)
		}
		for _, v := range list(pod, "volumes") {
			switch str(v, "name") {
			case "pgdata":
				if str(v, "emptyDir", "sizeLimit") != "256Mi" {
					t.Errorf("pgdata %v", v)
				}
			case "socket":
				if str(v, "emptyDir", "medium") != "Memory" {
					t.Errorf("socket %v", v)
				}
			case "tls":
			default:
				t.Errorf("a further volume %v", v)
			}
			if at(v, "persistentVolumeClaim") != nil || at(v, "hostPath") != nil {
				t.Errorf("a volume that outlives the pod %v", v)
			}
		}
	})
	t.Run("its own resources for each container", func(t *testing.T) {
		t.Parallel()
		for name, want := range map[string][2]string{"docs-search": {"1536Mi", "2Gi"}, "postgres": {"128Mi", "512Mi"}, "pgdata": {"16Mi", "64Mi"}} {
			r := at(cs[name], "resources")
			if str(r, "requests", "memory") != want[0] || str(r, "limits", "memory") != want[1] || at(r, "requests", "cpu") == nil {
				t.Errorf("%s resources %v", name, r)
			}
		}
	})
	t.Run("TLS from the mounted pair of cert-manager, probes over HTTPS", func(t *testing.T) {
		t.Parallel()
		args := stringsOf(list(search, "args"))
		for _, want := range []string{"serve", "--tls-cert=/var/run/secrets/quader-docs-search/tls/tls.crt", "--tls-key=/var/run/secrets/quader-docs-search/tls/tls.key", "--tls-reload-interval=10s", "--listen=:8443", "--ops-listen=:8081"} {
			if !slices.Contains(args, want) {
				t.Errorf("args %v lack %s", args, want)
			}
		}
		if slices.Contains(args, "--plain-http") {
			t.Error("--plain-http with TLS")
		}
		cert := find(docs, "Certificate", "quader-docs-search-tls")
		if cert == nil || str(cert, "spec", "issuerRef", "name") != "internal-ca" || !slices.Contains(list(cert, "spec", "dnsNames"), any("quader-docs-search.docs.svc")) ||
			!slices.Contains(list(cert, "spec", "usages"), any("server auth")) {
			t.Errorf("Certificate %v", cert)
		}
		for _, p := range []string{"startupProbe", "livenessProbe", "readinessProbe"} {
			if str(search, p, "httpGet", "scheme") != "HTTPS" || str(search, p, "httpGet", "port") != "ops" {
				t.Errorf("%s %v", p, at(search, p))
			}
		}
		svc := find(docs, "Service", docsSearchRelease)
		if svc == nil || str(svc, "spec", "ports", "0", "name") != "https" || at(svc, "spec", "ports", "0", "port") != 8443 ||
			str(svc, "spec", "ports", "0", "appProtocol") != "https" || len(list(svc, "spec", "ports")) != 1 {
			t.Errorf("Service %v", svc)
		}
	})
	t.Run("the public endpoint's limits are the binary's defaults, and no edge is believed unless the values name it", func(t *testing.T) {
		t.Parallel()
		args := stringsOf(list(search, "args"))
		for _, want := range []string{"--rate=0.5", "--burst=20", "--max-clients=100000", "--max-concurrent=16"} {
			if !slices.Contains(args, want) {
				t.Errorf("no %s in %v", want, args)
			}
		}
		if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--trusted-proxies") }) {
			t.Errorf("an edge believed by default: %v", args)
		}
		_, public := docsSearchPod(t, docsSearchRender(t, []string{docsSearchSet("public")}, "search.trustedProxies={10.0.0.0/8,192.0.2.1}",
			"search.limits.maxClients=2000000"), docsSearchRelease)
		args = stringsOf(list(public["docs-search"], "args"))
		for _, want := range []string{"--trusted-proxies=10.0.0.0/8,192.0.2.1", "--max-clients=2000000"} {
			if !slices.Contains(args, want) {
				t.Errorf("public: no %s in %v", want, args)
			}
		}
	})
	t.Run("the release's two images, by tag and digest once the release wrote it", func(t *testing.T) {
		t.Parallel()
		if str(search, "image") != "docker.io/guidedtraffic/quader-docs-search:0.0.0-dev" || str(pg, "image") != "docker.io/guidedtraffic/quader-docs-search-postgres:0.0.0-dev" ||
			str(copyData, "image") != str(pg, "image") {
			t.Errorf("images %q %q %q", str(search, "image"), str(pg, "image"), str(copyData, "image"))
		}
		d1, d2 := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
		_, pinned := docsSearchPod(t, docsSearchRender(t, []string{docsSearchSet("required-only")}, "image.digest="+d1, "postgres.image.digest="+d2, "global.imageRegistry=mirror.example.com"), docsSearchRelease)
		if str(pinned["docs-search"], "image") != "mirror.example.com/guidedtraffic/quader-docs-search:0.0.0-dev@"+d1 || str(pinned["postgres"], "image") != "mirror.example.com/guidedtraffic/quader-docs-search-postgres:0.0.0-dev@"+d2 {
			t.Errorf("pinned images %q %q", str(pinned["docs-search"], "image"), str(pinned["postgres"], "image"))
		}
	})
}

func TestR_AGENT_019_TheDocsSearchNetworkPolicyAdmitsOnlyTheNamedPeers(t *testing.T) {
	t.Parallel()
	for _, set := range []string{"required-only", "public"} {
		docs := docsSearchRender(t, []string{docsSearchSet(set)})
		nps := ofKind(docs, "NetworkPolicy")
		if len(nps) != 1 {
			t.Fatalf("%s: %d policies", set, len(nps))
		}
		np := nps[0]
		if !slices.Equal(list(np, "spec", "policyTypes"), []any{"Ingress"}) || at(np, "spec", "egress") != nil {
			t.Errorf("%s: policy types %v, egress %v", set, list(np, "spec", "policyTypes"), at(np, "spec", "egress"))
		}
		rules := list(np, "spec", "ingress")
		for _, r := range rules {
			if len(list(r, "ports")) != 1 || len(list(r, "from")) == 0 {
				t.Errorf("%s: a rule without one port or a peer: %v", set, r)
			}
		}
		switch set {
		case "required-only":
			if len(rules) != 1 || at(rules[0], "ports", "0", "port") != 8443 || str(rules[0], "from", "0", "podSelector", "matchLabels", "app.kubernetes.io/component") != "api" {
				t.Errorf("required-only: rules %v", rules)
			}
		case "public":
			if len(rules) != 2 || at(rules[0], "ports", "0", "port") != 8443 ||
				str(rules[0], "from", "0", "namespaceSelector", "matchLabels", "kubernetes.io/metadata.name") != "haproxy-ingress" ||
				at(rules[1], "ports", "0", "port") != 8081 || str(rules[1], "from", "0", "ipBlock", "cidr") != "10.0.0.0/8" {
				t.Errorf("public: rules %v", rules)
			}
		}
	}
	// A peer is a template: the chart quader names the api pods of its own release.
	peer := filepath.Join(t.TempDir(), "peer.yaml")
	if err := os.WriteFile(peer, []byte("networkPolicy:\n  ingress:\n    search:\n      from:\n        - podSelector:\n            matchLabels:\n"+
		"              app.kubernetes.io/instance: \"{{ .Release.Name }}\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	docs := docsSearchRender(t, []string{docsSearchSet("required-only"), peer})
	if got := str(ofKind(docs, "NetworkPolicy")[0], "spec", "ingress", "0", "from", "0", "podSelector", "matchLabels", "app.kubernetes.io/instance"); got != docsSearchRelease {
		t.Errorf("the templated peer is %q", got)
	}
}

func TestR_AGENT_019_TheDocsSearchChartRefusesAnOpenOrUnverifiableSearch(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		sets []string
		want string
	}{
		"no peer":                      {[]string{"networkPolicy.ingress.search.from=null"}, "networkPolicy.ingress.search.from"},
		"no issuer":                    {[]string{"tls.certManager.issuerRef.name="}, "issuerRef.name"},
		"no pair without cert-manager": {[]string{"tls.certManager.enabled=false"}, "tls.existingSecret is required"},
		"a digest that is none":        {[]string{"postgres.image.digest=latest"}, "digest"},
		"every client's header":        {[]string{"search.trustedProxies={0.0.0.0/0}"}, "trustedProxies"},
		"no burst":                     {[]string{"search.limits.burst=0"}, "burst"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, stderr, err := helm(t, docsSearchArgs([]string{docsSearchSet("required-only")}, c.sets)...)
			if err == nil {
				t.Fatalf("rendered (%d bytes)", len(out))
			}
			if !strings.Contains(stderr, c.want) {
				t.Errorf("the error does not name %s:\n%s", c.want, stderr)
			}
		})
	}
	plain := docsSearchRender(t, []string{docsSearchSet("plaintext")})
	_, cs := docsSearchPod(t, plain, docsSearchRelease)
	if args := stringsOf(list(cs["docs-search"], "args")); !slices.Contains(args, "--plain-http") || find(plain, "Certificate", "quader-docs-search-tls") != nil || len(ofKind(plain, "NetworkPolicy")) != 0 {
		t.Errorf("plaintext: %v", args)
	}
}

func TestR_AGENT_019_QuaderStartsTheDocsSearchOnRequest(t *testing.T) {
	t.Parallel()
	t.Run("off by default: no pod and no address", func(t *testing.T) {
		t.Parallel()
		out, docs := render(t, required())
		if strings.Contains(out, "docs-search") || strings.Contains(out, "docs_search_url") {
			t.Errorf("the default render names the docs search")
		}
		if len(ofKind(docs, "Deployment")) == 0 {
			t.Fatal("no Deployment")
		}
	})
	t.Run("enabled: its own Deployment beside Quader's, the address in the configuration", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), quaderWithDocsSearch...)
		if find(docs, "Deployment", "quader-api") == nil || find(docs, "Deployment", "quader-docs-search") == nil {
			t.Fatal("the docs search's Deployment does not stand beside quader-api")
		}
		_, cs := docsSearchPod(t, docs, "quader-docs-search")
		if len(cs) != 3 || cs["docs-search"] == nil || cs["postgres"] == nil {
			t.Errorf("containers %v", cs)
		}
		cfg := str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")
		if !strings.Contains(cfg, "docs_search_url: https://quader-docs-search.default.svc:8443/mcp") {
			t.Errorf("quader.yaml does not point at the docs search:\n%s", cfg)
		}
		if svc := find(docs, "Service", "quader-docs-search"); svc == nil || at(svc, "spec", "ports", "0", "port") != 8443 {
			t.Errorf("Service %v", svc)
		}
		cert := find(docs, "Certificate", "quader-docs-search-tls")
		if cert == nil || !slices.Contains(list(cert, "spec", "dnsNames"), any("quader-docs-search.default.svc")) || str(cert, "spec", "issuerRef", "name") != "cluster-ca" {
			t.Errorf("Certificate %v", cert)
		}
		// The policy's peer selects the api pods of this release, and only them.
		sel := at(find(docs, "NetworkPolicy", "quader-docs-search"), "spec", "ingress", "0", "from", "0", "podSelector", "matchLabels").(map[string]any)
		matches := func(d doc) bool {
			labels, _ := at(d, "spec", "template", "metadata", "labels").(map[string]any)
			for k, v := range sel {
				if labels[k] != v {
					return false
				}
			}
			return true
		}
		for _, d := range ofKind(docs, "Deployment") {
			if want := str(d, "metadata", "name") == "quader-api"; matches(d) != want {
				t.Errorf("the docs search's peer %v selects %s: %v", sel, str(d, "metadata", "name"), matches(d))
			}
		}
	})
	t.Run("the search's CA alone, one key of its TLS Secret, in every replica and in no Job", func(t *testing.T) {
		t.Parallel()
		const file = "/var/run/secrets/quader/docs-search-ca/ca.crt"
		_, docs := render(t, required(), quaderWithDocsSearch...)
		if got := at(configOf(t, docs), "agent", "docs_search_ca_file"); got != file {
			t.Errorf("agent.docs_search_ca_file is %v", got)
		}
		if at(configOf(t, docs), "proxy", "outbound", "tls", "ca_files") != nil {
			t.Error("the docs search's CA reaches the outbound trust of every connection")
		}
		// The migration Job is a pre-install hook: it runs before the search's Certificate has written the Secret, and a mount of it
		// would hold the first install forever (found on a kind install, 2026-12-16). No Job reads the file.
		pods := trustedCAPods(t, quaderWithDocsSearch...)
		delete(pods, "quader-docs-search")
		for _, job := range []string{"quader-migrate", "quader-backup", "post-restore"} {
			if pods[job] == nil {
				t.Fatalf("no pod %s among %v", job, keysOf(pods))
			}
		}
		for name, pod := range pods {
			if name == "quader-migrate" || name == "quader-backup" || name == "post-restore" || strings.HasPrefix(name, "quader-restore") {
				if volumeNamed(pod, "secret-docs-search-ca") != nil {
					t.Errorf("the Job %s mounts the docs search's CA", name)
				}
				delete(pods, name)
			}
		}
		if len(pods) < 3 {
			t.Fatalf("only %d replicas checked: %v", len(pods), keysOf(pods))
		}
		for name, pod := range pods {
			v := volumeNamed(pod, "secret-docs-search-ca")
			if str(v, "secret", "secretName") != "quader-docs-search-tls" || len(list(v, "secret", "items")) != 1 ||
				str(v, "secret", "items", "0", "key") != "ca.crt" || str(v, "secret", "items", "0", "path") != "ca.crt" {
				t.Errorf("%s: the CA volume %v", name, v)
			}
			if volumeNamed(pod, "secret-trusted-ca") != nil {
				t.Errorf("%s mounts trustedCA, which the docs search does not need", name)
			}
		}
		// An existing pair names its Secret; a public issuer writes no CA, and the system roots verify the pod.
		_, own := render(t, required(), append(slices.Clone(quaderWithDocsSearch), "docsSearch.tls.existingSecret=docs-pair", "docsSearch.tls.certManager.enabled=false")...)
		if str(volumeNamed(podSpecs(own)["quader-api"], "secret-docs-search-ca"), "secret", "secretName") != "docs-pair" {
			t.Error("the CA of an existing pair is not read from it")
		}
		_, public := render(t, required(), append(slices.Clone(quaderWithDocsSearch), "docsSearch.tls.caKey=")...)
		if at(configOf(t, public), "agent", "docs_search_ca_file") != nil || volumeNamed(podSpecs(public)["quader-api"], "secret-docs-search-ca") != nil {
			t.Error("caKey empty: a CA file is still set or mounted")
		}
	})
	t.Run("R-AGENT-020 the value set ci/docs-search.yaml starts it, and the api pods mount the CA where the configuration names it", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{filepath.Join(chartDir, "ci", "docs-search.yaml")})
		if find(docs, "Deployment", "quader-docs-search") == nil {
			t.Fatal("ci/docs-search.yaml starts no docs search")
		}
		cfg := configOf(t, docs)
		caFile := str(cfg, "agent", "docs_search_ca_file")
		if str(cfg, "agent", "docs_search_url") != "https://quader-docs-search.default.svc:8443/mcp" || caFile == "" {
			t.Fatalf("agent = %v", at(cfg, "agent"))
		}
		pod := podSpecs(docs)["quader-api"]
		v := volumeNamed(pod, "secret-docs-search-ca")
		if got := str(mountOf(pod, v), "mountPath") + "/" + str(v, "secret", "items", "0", "path"); got != caFile {
			t.Errorf("the api pods mount the CA at %s, the configuration names %s", got, caFile)
		}
	})
	t.Run("the address follows the release's name", func(t *testing.T) {
		t.Parallel()
		_, docs := renderRelease(t, "prod", required(), quaderWithDocsSearch...)
		if find(docs, "Deployment", "prod-docs-search") == nil ||
			!strings.Contains(str(find(docs, "ConfigMap", "prod-quader-config"), "data", "quader.yaml"), "docs_search_url: https://prod-docs-search.default.svc:8443/mcp") {
			t.Error("release prod: no prod-docs-search or no address of it")
		}
	})
	for name, c := range map[string]struct {
		sets []string
		want string
	}{
		"a CA file of mine":  {append(slices.Clone(quaderWithDocsSearch), "config.agent.docs_search_ca_file=/etc/mine/ca.crt"), "config.agent.docs_search_ca_file is managed by the chart"},
		"plain HTTP":         {append(slices.Clone(quaderWithDocsSearch), "docsSearch.tls.enabled=false"), "docsSearch.tls.enabled is false"},
		"an address of mine": {append(slices.Clone(quaderWithDocsSearch), "config.agent.docs_search_url=https://docs.example.com/mcp"), "config.agent.docs_search_url is managed by the chart"},
		"no issuer":          {[]string{"docsSearch.enabled=true"}, "tls.certManager.issuerRef.name is required"},
	} {
		t.Run("refused: "+name, func(t *testing.T) {
			t.Parallel()
			renderFails(t, required(), c.sets, c.want)
		})
	}
}

// TestR_AGENT_019_TheReleasePublishesTheDocsSearchChart: release-helm-gh waits for both jobs that push images, writes the digests of
// the docs search's two images into its chart, packages it beside the others (and inside quader, the subchart's directory), checks that
// every package pulls by those digests, and attaches it.
func TestR_AGENT_019_TheReleasePublishesTheDocsSearchChart(t *testing.T) {
	t.Parallel()
	w := loadBuildWorkflow(t)
	job := w.Jobs["release-helm-gh"]
	var needs []string
	if err := job.Needs.Decode(&needs); err != nil || !slices.Equal(needs, []string{"build", "docs-search"}) {
		t.Errorf("release-helm-gh needs %v (%v), want [build docs-search]", needs, err)
	}
	if w.Jobs["docs-search"].Outputs["search_digest"] != "${{ steps.tag_both.outputs.search_digest }}" ||
		w.Jobs["docs-search"].Outputs["postgres_digest"] != "${{ steps.tag_both.outputs.postgres_digest }}" {
		t.Errorf("docs-search outputs %v", w.Jobs["docs-search"].Outputs)
	}
	var version, check, assets bool
	for _, s := range job.Steps {
		switch {
		case s.ID == "version":
			version = true
			if s.Env["SEARCH_DIGEST"] != "${{ needs.docs-search.outputs.search_digest }}" || s.Env["POSTGRES_DIGEST"] != "${{ needs.docs-search.outputs.postgres_digest }}" {
				t.Errorf("the step version takes %v", s.Env)
			}
			for _, want := range []string{
				`for d in "$IMAGE_DIGEST" "$DOCS_DIGEST" "$BASTION_DIGEST" "$SEARCH_DIGEST" "$POSTGRES_DIGEST"; do`,
				"for chart in quader quader-bastion quader-docs quader/charts/quader-docs-search; do",
				`sed -i "s/^  digest:.*$/  digest: \"${SEARCH_DIGEST}\"/" deploy/helm/quader/charts/quader-docs-search/values.yaml`,
				`sed -i "s/^    digest:.*$/    digest: \"${POSTGRES_DIGEST}\"/" deploy/helm/quader/charts/quader-docs-search/values.yaml`,
			} {
				if !strings.Contains(s.Run, want) {
					t.Errorf("the step version does not run %s", want)
				}
			}
		case strings.Contains(s.Run, ".github/scripts/chart-digests.sh deploy/helm/repo"):
			check = true
			if !strings.Contains(s.Run, `"$SEARCH_DIGEST" "$POSTGRES_DIGEST"`) || s.Env["SEARCH_DIGEST"] != "${{ needs.docs-search.outputs.search_digest }}" ||
				s.Env["POSTGRES_DIGEST"] != "${{ needs.docs-search.outputs.postgres_digest }}" {
				t.Errorf("the digest check does not take the docs search's digests: %q %v", s.Run, s.Env)
			}
		case strings.Contains(s.Run, "helm package"):
			if !strings.Contains(s.Run, "helm package quader/ quader-bastion/ quader-docs/ quader/charts/quader-docs-search/") {
				t.Errorf("the packages %q", s.Run)
			}
		case s.With["files"] != "" && strings.Contains(s.With["files"], "index.yaml"):
			assets = strings.Contains(s.With["files"], "quader-docs-search-${{ steps.version.outputs.version }}.tgz")
		}
	}
	if !version || !check || !assets {
		t.Errorf("release-helm-gh: version step %v, digest check %v, asset %v", version, check, assets)
	}
	// The release's seds find exactly one line each: image.digest and postgres.image.digest.
	raw, err := os.ReadFile(filepath.Join(docsSearchChartDir(), "values.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, re := range []string{`(?m)^  digest:`, `(?m)^    digest:`} {
		if n := len(regexp.MustCompile(re).FindAll(raw, -1)); n != 1 {
			t.Errorf("quader-docs-search/values.yaml has %d lines matching %s, want 1", n, re)
		}
	}
	script, err := os.ReadFile(filepath.Join(repoRoot, ".github", "scripts", "chart-digests.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`check quader-docs-search quader/charts/quader-docs-search guidedtraffic/quader-docs-search "$search" "  "`,
		`check quader-docs-search quader/charts/quader-docs-search guidedtraffic/quader-docs-search-postgres "$postgres" "    "`,
		"--set docsSearch.enabled=true",
	} {
		if !strings.Contains(string(script), want) {
			t.Errorf("chart-digests.sh lacks %s", want)
		}
	}
	t.Run("the check passes the packages the release makes and fails on a digest of another image and on another version", func(t *testing.T) {
		t.Parallel()
		digests := chartDigestPackages(t)
		args := append([]string{filepath.Join(repoRoot, ".github", "scripts", "chart-digests.sh"), filepath.Join(digests.dir, "repo"), "9.9.9"}, digests.all...)
		if out, err := exec.Command("bash", args...).CombinedOutput(); err != nil {
			t.Fatalf("chart-digests.sh refuses the release's packages: %v\n%s", err, out)
		}
		args[len(args)-1] = "sha256:" + strings.Repeat("f", 64)
		if out, err := exec.Command("bash", args...).CombinedOutput(); err == nil || !strings.Contains(string(out), "quader-docs-search-postgres") {
			t.Errorf("chart-digests.sh passes a postgres digest the package does not carry: %v\n%s", err, out)
		}
		// A chart whose appVersion is the bare number would name a tag no release pushes (Q-HA-2131).
		bare := filepath.Join(digests.dir, "bare")
		if out, err := exec.Command("helm", "package", filepath.Join(digests.dir, "helm", "quader"), "--app-version", "9.9.9", "-d", bare).CombinedOutput(); err != nil {
			t.Fatalf("helm package: %v\n%s", err, out)
		}
		args[len(args)-1], args[1] = digests.all[4], bare
		if out, err := exec.Command("bash", args...).CombinedOutput(); err == nil ||
			!strings.Contains(string(out), "renders no pod with docker.io/guidedtraffic/quader:v9.9.9@"+digests.all[0]) {
			t.Errorf("chart-digests.sh passes a chart whose image tag is not the release's tag: %v\n%s", err, out)
		}
	})
}

// chartDigestPackages packages a copy of deploy/helm as build.yml's step "Update Chart Versions" leaves it (version 9.9.9, appVersion v9.9.9, a digest
// per image) and returns the directory and the digests in the order chart-digests.sh takes them.
func chartDigestPackages(t *testing.T) (p struct {
	dir string
	all []string
},
) {
	t.Helper()
	p.dir = t.TempDir()
	helmDir := filepath.Join(p.dir, "helm")
	copyDir(t, filepath.Join(repoRoot, "deploy", "helm"), helmDir)
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	p.all = []string{digest("1"), digest("2"), digest("3"), digest("4"), digest("5")} // quader, quader-docs, quader-bastion, the search, its postgres
	rewrite := func(file string, pairs ...string) {
		b, err := os.ReadFile(filepath.Join(helmDir, file)) //nolint:gosec // a copy of the repository's charts
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < len(pairs); i += 2 {
			b = regexp.MustCompile(pairs[i]).ReplaceAll(b, []byte(pairs[i+1]))
		}
		if err := os.WriteFile(filepath.Join(helmDir, file), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	charts := []string{"quader", "quader-bastion", "quader-docs", "quader/charts/quader-docs-search"}
	for _, c := range charts {
		rewrite(c+"/Chart.yaml", `(?m)^version:.*$`, "version: 9.9.9", `(?m)^appVersion:.*$`, `appVersion: "v9.9.9"`)
	}
	rewrite("quader/values.yaml", `(?m)^  digest:.*$`, `  digest: "`+p.all[0]+`"`)
	rewrite("quader-docs/values.yaml", `(?m)^  digest:.*$`, `  digest: "`+p.all[1]+`"`)
	rewrite("quader-bastion/values.yaml", `(?m)^  digest:.*$`, `  digest: "`+p.all[2]+`"`)
	rewrite("quader/charts/quader-docs-search/values.yaml", `(?m)^  digest:.*$`, `  digest: "`+p.all[3]+`"`, `(?m)^    digest:.*$`, `    digest: "`+p.all[4]+`"`)
	cmd := exec.Command("helm", append(append([]string{"package"}, charts...), "-d", "repo")...)
	cmd.Dir = helmDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("helm package: %v\n%s", err, out)
	}
	if err := os.Rename(filepath.Join(helmDir, "repo"), filepath.Join(p.dir, "repo")); err != nil {
		t.Fatal(err)
	}
	return p
}
