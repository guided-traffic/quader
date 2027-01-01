//go:build chart

// Package chart_test renders deploy/helm/quader with the helm binary and asserts the chart
// requirements of docs/spec/ha-and-helm.md (R-HA-002, R-HA-011, R-HA-019, R-HA-027 to R-HA-037,
// R-HA-056, R-HA-061, R-HA-063) and the exit criterion E0.7 of the roadmap. It needs helm at the version
// pinned in tools/versions.env, and nothing else: no cluster.
//
// Run it with `make chart-test` or `go test -tags chart ./test/chart/...`.
package chart_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

type doc = map[string]any

var (
	repoRoot string
	chartDir string
	// valueSets are the value files every requirement is asserted against: the chart's own
	// ci/ sets and the dev profile's values (E0.7).
	valueSets []string
)

func TestMain(m *testing.M) {
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			println("chart tests: go.mod not found above", file)
			os.Exit(2)
		}
		dir = parent
	}
	repoRoot = dir
	chartDir = filepath.Join(repoRoot, "deploy", "helm", "quader")

	if err := checkHelmPin(); err != nil {
		println("chart tests: " + err.Error())
		os.Exit(2)
	}
	sets, err := filepath.Glob(filepath.Join(chartDir, "ci", "*.yaml"))
	if err != nil || len(sets) == 0 {
		println("chart tests: no value sets under deploy/helm/quader/ci")
		os.Exit(2)
	}
	valueSets = append(sets, filepath.Join(repoRoot, "deploy", "dev", "values-dev.yaml"))
	startQuaderBuild()
	code := m.Run()
	stopQuaderBuild()
	os.Exit(code)
}

// checkHelmPin fails when the helm on PATH is not the version tools/versions.env pins.
// gatewayAPIVersions are the capabilities gateway.enabled (R-HA-038) and gateway.create.enabled (R-HA-053) need.
var gatewayAPIVersions = []string{"gateway.networking.k8s.io/v1/HTTPRoute", "gateway.networking.k8s.io/v1/Gateway"}

func checkHelmPin() error {
	raw, err := os.ReadFile(filepath.Join(repoRoot, "tools", "versions.env"))
	if err != nil {
		return err
	}
	want := ""
	for _, line := range strings.Split(string(raw), "\n") {
		if v, ok := strings.CutPrefix(line, "HELM_VERSION="); ok {
			want = strings.TrimSpace(v)
		}
	}
	if want == "" {
		return errors.New("HELM_VERSION missing from tools/versions.env")
	}
	out, err := exec.Command("helm", "version", "--template", "{{.Version}}").Output()
	if err != nil {
		return errors.New("helm not found on PATH; install helm " + want + " (https://helm.sh/docs/intro/install/)")
	}
	if got := strings.TrimSpace(string(out)); got != want {
		return errors.New("helm " + got + " is installed, tools/versions.env pins " + want +
			"; install helm " + want + " (https://helm.sh/docs/intro/install/)")
	}
	return nil
}

// helmRuns holds every `helm template` of the repository's three charts for the run: a render is a function of its arguments
// and the value files they name, and the tests read the same render many times (each value set once per eachSet check,
// required-only beside most refusals). The key holds the digest of every -f file, so a value file a test writes under a path
// used before is rendered again; a copy of a chart in a temporary directory (the NOTES.txt probes) is never held.
var helmRuns sync.Map // key -> *helmRun

type helmRun struct {
	once           sync.Once
	stdout, stderr string
	err            error
}

// helm runs the helm binary in the repository root, a `helm template` of the repository's charts once per run and arguments.
func helm(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	key, ok := helmKey(args)
	if !ok {
		return runHelm(args)
	}
	v, _ := helmRuns.LoadOrStore(key, &helmRun{})
	r := v.(*helmRun)
	r.once.Do(func() { r.stdout, r.stderr, r.err = runHelm(args) })
	return r.stdout, r.stderr, r.err
}

func runHelm(args []string) (stdout, stderr string, err error) {
	cmd := exec.Command("helm", args...)
	cmd.Dir = repoRoot
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	return so.String(), se.String(), err
}

// helmKey is the key of helmRuns: the arguments of a `helm template` of the chart quader, quader-bastion or quader-docs and the
// SHA-256 of each value file; ok is false for another command, a chart elsewhere and a value file that cannot be read.
func helmKey(args []string) (key string, ok bool) {
	if len(args) < 3 || args[0] != "template" {
		return "", false
	}
	switch args[2] {
	case chartDir, bastionDir(), docsChartDir(), docsSearchChartDir():
	default:
		return "", false
	}
	var b strings.Builder
	for i, a := range args {
		b.WriteString(a)
		b.WriteByte(0)
		if a == "-f" && i+1 < len(args) {
			raw, err := os.ReadFile(args[i+1])
			if err != nil {
				return "", false
			}
			sum := sha256.Sum256(raw)
			b.WriteString(hex.EncodeToString(sum[:]))
			b.WriteByte(0)
		}
	}
	return b.String(), true
}

// templateArgs builds `helm template` arguments for value files and --set pairs.
func templateArgs(release string, files []string, sets []string) []string {
	// An explicit namespace: without one, helm takes the namespace of the current kube context,
	// which on a runner pod is the pod's own (in-cluster) and changes every rendered service name.
	// The Gateway API is declared: the check of R-HA-038 is a capability, which helm template does not know offline.
	args := []string{"template", release, chartDir, "--namespace", "default"}
	for _, v := range gatewayAPIVersions {
		args = append(args, "--api-versions", v)
	}
	for _, f := range files {
		args = append(args, "-f", f)
	}
	for _, s := range sets {
		args = append(args, "--set", s)
	}
	return args
}

// render runs helm template and returns the raw output and the parsed documents.
func render(t *testing.T, files []string, sets ...string) (string, []doc) {
	t.Helper()
	return renderRelease(t, "quader", files, sets...)
}

// renderRelease renders the chart. It fails on an object of kind Secret: the chart names the Secrets of an installation and writes none
// (R-HA-028), whatever the values, so a job may upload a rendered manifest (the dry runs of deploy/dev/k8s-matrix.sh).
func renderRelease(t *testing.T, release string, files []string, sets ...string) (string, []doc) {
	t.Helper()
	out, stderr, err := helm(t, templateArgs(release, files, sets)...)
	if err != nil {
		t.Fatalf("helm template failed: %v\n%s", err, stderr)
	}
	docs := parse(t, out)
	for _, d := range docs {
		if str(d, "kind") == "Secret" {
			t.Errorf("the chart renders the Secret %s, want none", str(d, "metadata", "name"))
		}
	}
	return out, docs
}

// renderFails asserts that helm template fails and that its error names every wanted fragment.
func renderFails(t *testing.T, files []string, sets []string, want ...string) {
	t.Helper()
	out, stderr, err := helm(t, templateArgs("quader", files, sets)...)
	if err == nil {
		t.Fatalf("helm template succeeded (%d bytes), want a failure naming %q", len(out), want)
	}
	for _, w := range want {
		if !strings.Contains(stderr, w) {
			t.Errorf("error does not name %q:\n%s", w, stderr)
		}
	}
}

func parse(t *testing.T, out string) []doc {
	t.Helper()
	dec := yaml.NewDecoder(strings.NewReader(out))
	var docs []doc
	for {
		var d doc
		if err := dec.Decode(&d); err != nil {
			if errors.Is(err, io.EOF) {
				return docs
			}
			t.Fatalf("rendered output is not YAML: %v", err)
		}
		if d != nil {
			docs = append(docs, d)
		}
	}
}

// at walks maps by key and lists by decimal index; it returns nil for a missing path.
func at(v any, path ...string) any {
	for _, p := range path {
		switch c := v.(type) {
		case map[string]any:
			v = c[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(c) {
				return nil
			}
			v = c[i]
		default:
			return nil
		}
	}
	return v
}

func str(v any, path ...string) string {
	s, _ := at(v, path...).(string)
	return s
}

func list(v any, path ...string) []any {
	l, _ := at(v, path...).([]any)
	return l
}

func find(docs []doc, kind, name string) doc {
	for _, d := range docs {
		if str(d, "kind") == kind && str(d, "metadata", "name") == name {
			return d
		}
	}
	return nil
}

func ofKind(docs []doc, kind string) []doc {
	var out []doc
	for _, d := range docs {
		if str(d, "kind") == kind {
			out = append(out, d)
		}
	}
	return out
}

// ofQuader is whether a rendered object is the chart quader's own, not its subchart docsSearch's (R-AGENT-019), by the label
// app.kubernetes.io/name.
func ofQuader(d doc) bool { return str(d, "metadata", "labels", "app.kubernetes.io/name") == "quader" }

// subchartPods names the Deployments and Jobs that are not the chart quader's own: the docs search's pod (ci/docs-search.yaml). The
// checks of Quader's replicas (role, QUADER_ variables) leave them out; the rules every pod of the release keeps hold them.
func subchartPods(docs []doc) map[string]bool {
	out := map[string]bool{}
	for _, d := range docs {
		if k := str(d, "kind"); (k == "Deployment" || k == "Job") && !ofQuader(d) {
			out[str(d, "metadata", "name")] = true
		}
	}
	return out
}

// podSpecs returns the pod spec of every Deployment and Job, keyed by object name.
func podSpecs(docs []doc) map[string]any {
	out := map[string]any{}
	for _, d := range docs {
		switch str(d, "kind") {
		case "Deployment", "Job":
			out[str(d, "metadata", "name")] = at(d, "spec", "template", "spec")
		}
	}
	return out
}

func containerArgs(pod any) []string {
	var out []string
	for _, a := range list(pod, "containers", "0", "args") {
		out = append(out, a.(string))
	}
	return out
}

func envByName(pod any) map[string]any {
	out := map[string]any{}
	for _, e := range list(pod, "containers", "0", "env") {
		out[str(e, "name")] = e
	}
	return out
}

func base(file string) string { return filepath.Base(file) }

// setsValue reports whether the value file sets the top-level key.
func setsValue(t *testing.T, file, key string) bool {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	_, ok := v[key]
	return ok
}

// eachSet runs fn once per value set as a subtest.
func eachSet(t *testing.T, fn func(t *testing.T, file string, out string, docs []doc)) {
	t.Helper()
	for _, f := range valueSets {
		t.Run(base(f), func(t *testing.T) {
			t.Parallel()
			out, docs := render(t, []string{f})
			fn(t, f, out, docs)
		})
	}
}

// required is the smallest set that renders; most failure cases start from it.
func required() []string { return []string{filepath.Join(chartDir, "ci", "required-only.yaml")} }

func TestChart(t *testing.T) {
	t.Parallel()
	t.Run("R-HA-028 helm lint passes for every value set", func(t *testing.T) {
		t.Parallel()
		for _, f := range valueSets {
			t.Run(base(f), func(t *testing.T) {
				t.Parallel()
				// helm lint takes no API versions: a set that enables the Gateway API is linted with the HTTPRoute off.
				args := []string{"lint", "--strict", chartDir, "-f", f, "--set", "gateway.enabled=false", "--set", "gateway.create.enabled=false"}
				if out, stderr, err := helm(t, args...); err != nil {
					t.Fatalf("helm lint: %v\n%s%s", err, out, stderr)
				}
			})
		}
	})

	t.Run("R-HA-028 chart is apiVersion v2 with no CRDs, no Secret and no subchart but the release's docs search", func(t *testing.T) {
		t.Parallel()
		raw, err := os.ReadFile(filepath.Join(chartDir, "Chart.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var chart doc
		if err := yaml.Unmarshal(raw, &chart); err != nil {
			t.Fatal(err)
		}
		if str(chart, "apiVersion") != "v2" || str(chart, "name") != "quader" {
			t.Errorf("Chart.yaml apiVersion/name = %q/%q", str(chart, "apiVersion"), str(chart, "name"))
		}
		// The one subchart is the docs search of the same release, its chart's own directory (Q-AGENT-39); no third-party chart.
		deps := list(chart, "dependencies")
		if len(deps) != 1 || str(deps[0], "name") != "quader-docs-search" || str(deps[0], "alias") != "docsSearch" ||
			str(deps[0], "condition") != "docsSearch.enabled" || at(deps[0], "repository") != nil {
			t.Errorf("Chart.yaml dependencies %v, want only quader-docs-search as docsSearch, from charts/", deps)
		}
		entries, err := os.ReadDir(filepath.Join(chartDir, "charts"))
		if err != nil || len(entries) != 1 || entries[0].Name() != "quader-docs-search" || !entries[0].IsDir() {
			t.Errorf("deploy/helm/quader/charts holds %v (%v), want the directory quader-docs-search alone", entries, err)
		}
		if _, err := os.Stat(filepath.Join(chartDir, "crds")); err == nil {
			t.Error("deploy/helm/quader/crds exists; the chart ships no CRDs")
		}
		eachSet(t, func(t *testing.T, _ string, out string, docs []doc) {
			if n := len(ofKind(docs, "Secret")); n != 0 {
				t.Errorf("%d Secret objects rendered, the chart never creates one", n)
			}
			for _, k := range []string{"Role", "RoleBinding", "ClusterRole", "ClusterRoleBinding"} {
				if n := len(ofKind(docs, k)); n != 0 {
					t.Errorf("%d %s objects rendered, the chart renders no RBAC (R-HA-033)", n, k)
				}
			}
		})
	})

	t.Run("R-HA-028 names follow the fullname rule", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			release string
			sets    []string
			prefix  string
		}{
			{"quader", nil, "quader"},
			{"prod", nil, "prod-quader"},
			{"my-quader-eu", nil, "my-quader-eu"},
			{"prod", []string{"fullnameOverride=artifacts"}, "artifacts"},
		}
		for _, c := range cases {
			t.Run(c.release+"->"+c.prefix, func(t *testing.T) {
				t.Parallel()
				_, docs := renderRelease(t, c.release, required(), c.sets...)
				for _, want := range []struct{ kind, name string }{
					{"Deployment", c.prefix + "-api"},
					{"Deployment", c.prefix + "-packages"},
					{"Deployment", c.prefix + "-worker"},
					{"Service", c.prefix + "-api"},
					{"Service", c.prefix + "-packages"},
					{"Service", c.prefix + "-ops"},
					{"ConfigMap", c.prefix + "-config"},
					{"ServiceAccount", c.prefix},
					{"PodDisruptionBudget", c.prefix + "-api"},
					{"PodDisruptionBudget", c.prefix + "-packages"},
					{"PodDisruptionBudget", c.prefix + "-worker"},
					{"Job", c.prefix + "-migrate"},
					{"ConfigMap", c.prefix + "-migrate"},
					{"ServiceAccount", c.prefix + "-migrate"},
				} {
					if find(docs, want.kind, want.name) == nil {
						t.Errorf("%s %s not rendered", want.kind, want.name)
					}
				}
			})
		}
	})

	// Q-HA-374, Q-HA-500: the longest name built from <fullname> alone is the headless Service malware-scanner-clamav-pods (R-HA-068), so
	// <fullname> has at most 63 - 1 - 27 = 35 characters, for every release whichever kinds it renders, and <fullname> is never cut.
	t.Run("R-HA-029 R-HA-069 a fullname too long for the names the chart builds fails the render, naming the name and what fits", func(t *testing.T) {
		t.Parallel()
		at := strings.Repeat("a", 35)
		_, docs := render(t, required(), "fullnameOverride="+at)
		if find(docs, "Service", at+"-malware-scanner-clamav-pods") == nil {
			t.Errorf("no Service %s-malware-scanner-clamav-pods", at)
		}
		over := strings.Repeat("a", 36)
		renderFails(t, required(), []string{"fullnameOverride=" + over}, over+"-malware-scanner-clamav-pods has 64 characters",
			"at most 63", "set fullnameOverride to at most 35 characters")
		renderFails(t, required(), []string{"fullnameOverride=" + over, "config.malware.enabled=false", "config.vulnerabilities.enabled=false"},
			over+"-malware-scanner-clamav-pods")
		renderRelease(t, strings.Repeat("r", 28), required())
		_, stderr, err := helm(t, templateArgs(strings.Repeat("r", 29), required(), nil)...)
		if err == nil || !strings.Contains(stderr, strings.Repeat("r", 29)+"-quader-malware-scanner-clamav-pods has 64 characters") ||
			!strings.Contains(stderr, "a release name of at most 28 characters, or one of at most 35 that contains quader") {
			t.Errorf("a release name of 29 characters: %v\n%s", err, stderr)
		}
	})

	t.Run("R-HA-028 every object carries the standard labels", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, _ string, docs []doc) {
			for _, d := range docs {
				name := str(d, "kind") + "/" + str(d, "metadata", "name")
				for _, l := range []string{
					"app.kubernetes.io/name", "app.kubernetes.io/instance",
					"app.kubernetes.io/version", "app.kubernetes.io/managed-by", "helm.sh/chart", "app.kubernetes.io/component",
				} {
					if str(d, "metadata", "labels", l) == "" {
						t.Errorf("%s lacks label %s", name, l)
					}
				}
			}
		})
	})

	t.Run("R-HA-002 R-HA-065 api, packages, worker and scanner Deployments run --role api, --role packages, --role worker and --role scanner, never all", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, out string, docs []doc) {
			// The role Deployments, plus the pools of the value set; every Deployment runs the
			// role its name says, and that role is api, packages, worker or scanner.
			for _, d := range ofKind(docs, "Deployment") {
				if !ofQuader(d) { // the docs search's pod runs its own binary (R-AGENT-019)
					continue
				}
				name := strings.TrimPrefix(str(d, "metadata", "name"), "quader-")
				role, _, _ := strings.Cut(name, "-")
				if name == "vuln-scanner-grype" || name == "malware-scanner-clamav" || name == "malware-updater-freshclam" { // the three kinds of the role scanner (R-HA-065, R-HA-068, R-HA-069)
					role = "scanner"
				}
				if role != "api" && role != "packages" && role != "worker" && role != "scanner" {
					t.Errorf("Deployment quader-%s runs the role %q, want api, packages, worker or scanner", name, role)
				}
				want := "serve --role " + role
				if got := strings.Join(containerArgs(at(d, "spec", "template", "spec")), " "); got != want {
					t.Errorf("%s args = %q, want %q", name, got, want)
				}
			}
			for _, role := range []string{"api", "packages", "worker"} {
				if find(docs, "Deployment", "quader-"+role) == nil {
					t.Errorf("Deployment quader-%s missing", role)
				}
			}
			if strings.Contains(out, "--role\n            - all") || strings.Contains(out, "role=all") {
				t.Error("a rendered container runs --role all")
			}
			for name, pod := range podSpecs(docs) {
				for _, a := range containerArgs(pod) {
					if a == "all" {
						t.Errorf("%s passes the argument all", name)
					}
				}
			}
		})
	})

	t.Run("R-HA-002 api.replicaCount=0 and packages.replicaCount=0 fail and name the key", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"packages.replicaCount=0", "highAvailability.enforce=false"}, "packages.replicaCount")
		renderFails(t, required(), []string{"api.replicaCount=0", "highAvailability.enforce=false"}, "api.replicaCount")
	})

	t.Run("R-HA-002 worker.replicaCount=0 fails and names the key", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"worker.replicaCount=0"}, "worker.replicaCount")
		renderFails(t, required(), []string{"worker.replicaCount=0", "highAvailability.enforce=false"}, "worker.replicaCount")
	})

	t.Run("R-HA-002 each role Service selects the main pods of its role only, the ops Service every serving pod", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		for _, role := range []string{"api", "packages"} {
			svc := find(docs, "Service", "quader-"+role)
			sel, _ := at(svc, "spec", "selector").(map[string]any)
			if sel["app.kubernetes.io/component"] != role || sel["quader/pool"] != "" {
				t.Errorf("Service quader-%s selector = %v, want component %s and the empty pool", role, sel, role)
			}
			if got := str(svc, "spec", "ports", "0", "name"); got != "http" {
				t.Errorf("Service quader-%s port name = %q, want http", role, got)
			}
			if got := at(svc, "spec", "ports", "0", "port"); got != 8080 {
				t.Errorf("Service quader-%s port = %v, want 8080", role, got)
			}
			if got := str(svc, "spec", "sessionAffinity"); got != "None" {
				t.Errorf("Service quader-%s sessionAffinity = %q, want None", role, got)
			}
		}
		if find(docs, "Service", "quader") != nil {
			t.Error("the Service <fullname> is rendered; each role has a Service of its own (Q-HA-74)")
		}
		if find(docs, "Service", "quader-worker") != nil {
			t.Error("a worker Service is rendered, worker pods are reached on the operations port only")
		}
		ops := find(docs, "Service", "quader-ops")
		if at(ops, "spec", "selector", "app.kubernetes.io/component") != nil {
			t.Error("the ops Service must select every serving pod, not one component")
		}
		if got := at(ops, "spec", "ports", "0", "port"); got != 8081 {
			t.Errorf("ops Service port = %v, want 8081", got)
		}
	})

	t.Run("R-HA-002 the pods of every role carry the pool label for their selectors", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		for _, role := range []string{"api", "packages", "worker"} {
			d := find(docs, "Deployment", "quader-"+role)
			sel, ok := at(d, "spec", "selector", "matchLabels").(map[string]any)
			if !ok {
				t.Fatalf("quader-%s has no selector", role)
			}
			if v, ok := sel["quader/pool"]; !ok || v != "" {
				t.Errorf("quader-%s selector quader/pool = %v (present %v), want the empty value", role, v, ok)
			}
			if sel["app.kubernetes.io/component"] != role {
				t.Errorf("quader-%s selects component %v", role, sel["app.kubernetes.io/component"])
			}
		}
	})

	t.Run("R-HA-061 no ReadWriteMany, no PVC, no StatefulSet, no volumeClaimTemplates", func(t *testing.T) {
		t.Parallel()
		check := func(t *testing.T, out string, docs []doc) {
			for _, bad := range []string{"ReadWriteMany", "ReadOnlyMany", "volumeClaimTemplates", "kind: StatefulSet", "kind: PersistentVolumeClaim"} {
				if strings.Contains(out, bad) {
					t.Errorf("rendered output contains %q", bad)
				}
			}
			for _, k := range []string{"StatefulSet", "PersistentVolumeClaim", "PersistentVolume"} {
				if n := len(ofKind(docs, k)); n != 0 {
					t.Errorf("%d %s objects rendered", n, k)
				}
			}
			for name, pod := range podSpecs(docs) {
				for _, v := range list(pod, "volumes") {
					for _, banned := range []string{"hostPath", "persistentVolumeClaim", "nfs", "iscsi"} {
						if at(v, banned) != nil {
							t.Errorf("%s: volume %s uses %s", name, str(v, "name"), banned)
						}
					}
				}
			}
		}
		eachSet(t, func(t *testing.T, _ string, out string, docs []doc) { check(t, out, docs) })
		t.Run("generic ephemeral spool", func(t *testing.T) {
			t.Parallel()
			out, docs := render(t, required(), "spool.type=ephemeral", "spool.ephemeral.accessModes={ReadWriteOncePod}")
			check(t, out, docs)
			vol := list(at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec"), "volumes")
			found := false
			for _, v := range vol {
				if str(v, "name") == "spool" && at(v, "ephemeral", "volumeClaimTemplate") != nil {
					found = true
				}
			}
			if !found {
				t.Error("spool.type=ephemeral did not render a generic ephemeral volume")
			}
		})
	})

	t.Run("R-HA-061 a ReadWriteMany spool fails schema validation", func(t *testing.T) {
		t.Parallel()
		for _, mode := range []string{"ReadWriteMany", "ReadOnlyMany"} {
			renderFails(t, required(), []string{"spool.type=ephemeral", "spool.ephemeral.accessModes={" + mode + "}"},
				"spool/ephemeral/accessModes")
		}
	})

	t.Run("R-HA-061 the only writable volumes are the spool and /tmp", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		for name, pod := range podSpecs(docs) {
			mounts := map[string]bool{}
			for _, m := range list(pod, "containers", "0", "volumeMounts") {
				if at(m, "readOnly") != true {
					mounts[str(m, "mountPath")] = true
				}
			}
			want := map[string]bool{"/tmp": true}
			if strings.HasSuffix(name, "-api") || strings.HasSuffix(name, "-packages") || strings.HasSuffix(name, "-worker") ||
				strings.HasSuffix(name, "-vuln-scanner-grype") || strings.HasSuffix(name, "-malware-scanner-clamav") {
				want["/var/lib/quader/spool"] = true
			}
			switch {
			case strings.HasSuffix(name, "-malware-scanner-clamav"): // clamd's socket and the database it loads (R-HA-068)
				want["/run/clamd"], want["/var/lib/clamav"] = true, true
			case strings.HasSuffix(name, "-malware-updater-freshclam"): // the directory it seeds and freshclam fills; no spool (R-HA-069)
				want["/var/lib/clamav"] = true
			}
			for p := range mounts {
				if !want[p] {
					t.Errorf("%s mounts %s writable", name, p)
				}
			}
			for p := range want {
				if !mounts[p] {
					t.Errorf("%s lacks the writable mount %s", name, p)
				}
			}
		}
	})

	t.Run("R-HA-029 rows that fail name the offending value", func(t *testing.T) {
		t.Parallel()
		const enc = "secrets.encryption.existingSecret"
		cases := []struct {
			name string
			sets []string
			want []string
		}{
			{"base_url empty", []string{"config.server.base_url="}, []string{"config.server.base_url"}},
			{"database host empty", []string{"config.database.host="}, []string{"config.database.host"}},
			{"database secret empty", []string{"secrets.database.existingSecret="}, []string{"secrets.database.existingSecret"}},
			{"bucket empty", []string{"config.storage.connections[0].bucket="}, []string{"config.storage.connections[0] (default)", "has no bucket", "bucketKey"}},
			{"static s3 without secret", []string{"config.storage.connections[0].credentials_source=static"}, []string{"config.storage.connections[0] (default)", "credentials_source: static", "secrets.storageConnections"}},
			{"encryption secret empty", []string{enc + "="}, []string{enc, "secrets.encryption.keys"}},
			{"encryption keys empty", []string{"secrets.encryption.keys=null"}, []string{enc, "secrets.encryption.keys"}},
			{"web below two replicas", []string{"packages.replicaCount=1"}, []string{"packages.replicaCount", "quader-packages"}},
			{"worker below two replicas", []string{"worker.replicaCount=1"}, []string{"worker.replicaCount", "quader-worker"}},
			{"web pdb disabled", []string{"packages.podDisruptionBudget.enabled=false"}, []string{"packages.podDisruptionBudget.enabled"}},
			{"worker pdb disabled", []string{"worker.podDisruptionBudget.enabled=false"}, []string{"worker.podDisruptionBudget.enabled"}},
			{"web host spread soft", []string{"packages.topologySpread.host.whenUnsatisfiable=ScheduleAnyway"}, []string{"packages.topologySpread.host.whenUnsatisfiable", "DoNotSchedule"}},
			{"worker host spread soft", []string{"worker.topologySpread.host.whenUnsatisfiable=ScheduleAnyway"}, []string{"worker.topologySpread.host.whenUnsatisfiable"}},
			{"web spread ignores taints", []string{"packages.topologySpread.nodeTaintsPolicy=Ignore"}, []string{"packages.topologySpread.nodeTaintsPolicy", "Honor"}},
			{"web spread disabled", []string{"packages.topologySpread.enabled=false"}, []string{"packages.topologySpread.host.whenUnsatisfiable"}},
			{"worker replicas zero", []string{"worker.replicaCount=0"}, []string{"worker.replicaCount"}},
			{"upload larger than the web spool", []string{"spool.sizeLimit=5Gi"}, []string{"config.storage.upload.max_size", "spool budget", "packages.spool.sizeLimit"}},
			{"grace period below drain delay", []string{"packages.terminationGracePeriodSeconds=10"}, []string{"packages.terminationGracePeriodSeconds", "config.health.shutdown_drain_delay"}},
			{"worker grace period below drain delay", []string{"config.health.shutdown_drain_delay=30s", "worker.terminationGracePeriodSeconds=40"}, []string{"worker.terminationGracePeriodSeconds"}},
			{"sentinel addresses empty", []string{"config.valkey.sentinel.addresses=null", "highAvailability.enforce=false"}, []string{"config.valkey.sentinel.addresses"}},
			{"sentinel primary name empty", []string{"config.valkey.sentinel.primary_name="}, []string{"config.valkey.sentinel.primary_name"}},
			{"fewer than three sentinels", []string{"config.valkey.sentinel.addresses={a:26379,b:26379}"}, []string{"config.valkey.sentinel.addresses"}},
			{"standalone valkey with enforce", []string{"config.valkey.mode=standalone", "config.valkey.address=v:6379"}, []string{"config.valkey.mode"}},
			{"endpoint valkey without address", []string{"config.valkey.mode=endpoint"}, []string{"config.valkey.address", "endpoint"}},
			{"valkey secret empty", []string{"secrets.valkey.existingSecret="}, []string{"secrets.valkey.existingSecret"}},
			{"valkey tls disabled without allow_insecure", []string{"config.valkey.tls.mode=disable"}, []string{"config.valkey.tls.mode", "config.valkey.allow_insecure"}},
			{"pdb with both budgets", []string{"packages.podDisruptionBudget.minAvailable=2"}, []string{"packages.podDisruptionBudget.minAvailable", "packages.podDisruptionBudget.maxUnavailable"}},
			{"metrics token without secret", []string{"config.metrics.auth=static"}, []string{"config.metrics.auth", "secrets.metricsToken.existingSecret"}},
			{"managed key: spool dir", []string{"config.storage.spool.dir=/data"}, []string{"config.storage.spool.dir"}},
			{"managed key: database password file", []string{"config.database.password_file=/x"}, []string{"config.database.password_file"}},
			{"managed key: valkey ca file", []string{"config.valkey.tls.ca_file=/x"}, []string{"config.valkey.tls.ca_file"}},
			{"managed key: encryption key files", []string{"config.secrets.encryption_key_files={/x}"}, []string{"config.secrets.encryption_key_files"}},
			{"managed key: active key id", []string{"config.secrets.active_key_id=old"}, []string{"config.secrets.active_key_id"}},
			{"spool headroom not smaller than spool", []string{"spool.headroom=40GiB"}, []string{"spool.headroom"}},
			{"spool size is not a quantity", []string{"spool.sizeLimit=lots"}, []string{"not a byte quantity"}},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				renderFails(t, required(), c.sets, c.want...)
			})
		}
	})

	t.Run("R-HA-029 values.schema.json refuses unknown keys and wrong types", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			sets []string
			want string
		}{
			{"typo at the top", []string{"webb.replicaCount=3"}, "webb"},
			{"typo in a role", []string{"packages.replicas=3"}, "replicas"},
			{"type error", []string{"packages.replicaCount=many"}, "replicaCount"},
			{"unknown service value", []string{"service.sessionAffinity=ClientIP"}, "sessionAffinity"},
			{"unknown image pull policy", []string{"image.pullPolicy=Sometimes"}, "pullPolicy"},
			{"digest not a digest", []string{"image.digest=latest"}, "digest"},
			{"unknown migration mode", []string{"migrations.mode=job"}, "mode"},
			{"unknown valkey mode", []string{"config.valkey.mode=endpoint"}, "mode"},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				renderFails(t, required(), c.sets, c.want)
			})
		}
	})

	t.Run("R-HA-029 and R-HA-027 without the encryption-key Secret the error prints the creation command", func(t *testing.T) {
		t.Parallel()
		out, stderr, err := helm(t, "template", "quader", chartDir, "--namespace", "artifacts",
			"--set", "config.server.base_url=https://quader.example.com",
			"--set", "config.database.host=db", "--set", "config.storage.connections[0].bucket=b",
			"--set", "config.valkey.sentinel.addresses={a:1,b:1,c:1}", "--set", "config.valkey.sentinel.primary_name=quader",
			"--set", "secrets.database.existingSecret=db", "--set", "secrets.valkey.existingSecret=vk")
		if err == nil {
			t.Fatalf("rendered without an encryption key Secret:\n%s", out)
		}
		for _, w := range []string{
			"secrets.encryption.existingSecret",
			"secrets.encryption.keys",
			"kubectl -n artifacts create secret generic quader-encryption-keys",
			"--from-file=2026-10.key=<(head -c 32 /dev/urandom | base64)",
		} {
			if !strings.Contains(stderr, w) {
				t.Errorf("error lacks %q:\n%s", w, stderr)
			}
		}
	})

	t.Run("R-HA-027 every pod that reads sealed secrets mounts the same key Secret", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, _ string, docs []doc) {
			secrets := map[string]string{}
			for name, pod := range podSpecs(docs) {
				for _, v := range list(pod, "volumes") {
					if str(v, "name") == "secret-encryption" {
						secrets[name] = str(v, "secret", "secretName")
					}
				}
			}
			if len(secrets) < 2 {
				t.Fatalf("encryption keys mounted by %v", secrets)
			}
			var first string
			for name, s := range secrets {
				if first == "" {
					first = s
				}
				if s != first {
					t.Errorf("%s mounts %s, others mount %s", name, s, first)
				}
			}
		})
		t.Run("keys are an ordered ring, first is active", func(t *testing.T) {
			t.Parallel()
			_, docs := render(t, required(), "secrets.encryption.keys={2026-10.key,2026-04.key}")
			var cfg doc
			if err := yaml.Unmarshal([]byte(str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")), &cfg); err != nil {
				t.Fatal(err)
			}
			if got := str(cfg, "secrets", "active_key_id"); got != "2026-10" {
				t.Errorf("active_key_id = %q, want 2026-10", got)
			}
			files := list(cfg, "secrets", "encryption_key_files")
			if len(files) != 2 || files[0] != "/var/run/secrets/quader/encryption/2026-10.key" || files[1] != "/var/run/secrets/quader/encryption/2026-04.key" {
				t.Errorf("encryption_key_files = %v", files)
			}
		})
		t.Run("a change of the key list rolls the pods", func(t *testing.T) {
			t.Parallel()
			_, a := render(t, required(), "secrets.encryption.keys={2026-10.key}")
			_, b := render(t, required(), "secrets.encryption.keys={2026-10.key,2026-04.key}")
			ca := str(find(a, "Deployment", "quader-packages"), "spec", "template", "metadata", "annotations", "checksum/encryption-keys")
			cb := str(find(b, "Deployment", "quader-packages"), "spec", "template", "metadata", "annotations", "checksum/encryption-keys")
			if ca == "" || ca == cb {
				t.Errorf("checksum/encryption-keys did not change: %q -> %q", ca, cb)
			}
		})
	})

	t.Run("R-HA-030 the configuration file is mounted at /etc/quader/quader.yaml and rolls the pods", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, _ string, docs []doc) {
			for _, role := range []string{"api", "packages", "worker"} {
				pod := at(find(docs, "Deployment", "quader-"+role), "spec", "template", "spec")
				ok := false
				for _, m := range list(pod, "containers", "0", "volumeMounts") {
					if str(m, "mountPath") == "/etc/quader/quader.yaml" && at(m, "readOnly") == true {
						ok = true
					}
				}
				if !ok {
					t.Errorf("quader-%s does not mount /etc/quader/quader.yaml read-only", role)
				}
				if str(find(docs, "Deployment", "quader-"+role), "spec", "template", "metadata", "annotations", "checksum/config") == "" {
					t.Errorf("quader-%s carries no checksum/config", role)
				}
			}
			if str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml") == "" {
				t.Error("ConfigMap quader-config has no quader.yaml")
			}
		})
		_, a := render(t, required())
		_, b := render(t, required(), "config.log.level=debug")
		ca := str(find(a, "Deployment", "quader-worker"), "spec", "template", "metadata", "annotations", "checksum/config")
		cb := str(find(b, "Deployment", "quader-worker"), "spec", "template", "metadata", "annotations", "checksum/config")
		if ca == cb {
			t.Error("a configuration change did not change checksum/config")
		}
	})

	t.Run("R-HA-030 secrets mount read-only with items, mode 0440, no subPath and never as environment", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, out string, docs []doc) {
			for name, pod := range podSpecs(docs) {
				secretVols := map[string]bool{}
				for _, v := range list(pod, "volumes") {
					if at(v, "secret") == nil {
						continue
					}
					secretVols[str(v, "name")] = true
					if at(v, "secret", "defaultMode") != 288 { // 0440
						t.Errorf("%s: volume %s defaultMode = %v, want 0440", name, str(v, "name"), at(v, "secret", "defaultMode"))
					}
					if len(list(v, "secret", "items")) == 0 {
						t.Errorf("%s: volume %s mounts a whole Secret, want items", name, str(v, "name"))
					}
				}
				for _, m := range list(pod, "containers", "0", "volumeMounts") {
					if secretVols[str(m, "name")] {
						if at(m, "subPath") != nil {
							t.Errorf("%s: secret mount %s uses subPath, rotations would not arrive", name, str(m, "name"))
						}
						if at(m, "readOnly") != true {
							t.Errorf("%s: secret mount %s is writable", name, str(m, "name"))
						}
					}
				}
				for _, e := range list(pod, "containers", "0", "env") {
					// No exception: a provisioner's bucket, region and endpoint are files too (R-HA-072).
					if at(e, "valueFrom", "secretKeyRef") != nil {
						t.Errorf("%s: env %s reads a Secret", name, str(e, "name"))
					}
					n := strings.ToLower(str(e, "name"))
					for _, w := range []string{"password", "secret", "token"} {
						if strings.Contains(n, w) {
							t.Errorf("%s: env %s looks like a credential", name, str(e, "name"))
						}
					}
				}
				if at(pod, "containers", "0", "envFrom") != nil && !strings.Contains(out, "envFrom") {
					t.Errorf("%s: unexpected envFrom", name)
				}
			}
		})
	})

	t.Run("R-HA-030 only the pods that need a Secret mount it", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{filepath.Join(chartDir, "ci", "ha-ingress.yaml")})
		mounted := func(name string) map[string]bool {
			out := map[string]bool{}
			for _, v := range list(podSpecs(docs)[name], "volumes") {
				if at(v, "secret") != nil {
					out[str(v, "secret", "secretName")] = true
				}
			}
			return out
		}
		job := mounted("quader-migrate")
		for _, s := range []string{"quader-valkey", "quader-valkey-sentinel", "quader-valkey-ca", "quader-valkey-client", "quader-s3", "quader-metrics"} {
			if job[s] {
				t.Errorf("the migration Job mounts %s", s)
			}
		}
		if !job["quader-db-owner"] || job["quader-db-app"] {
			t.Errorf("the migration Job must use the migration credentials, mounts %v", job)
		}
		for _, role := range []string{"api", "packages", "worker"} {
			m := mounted("quader-" + role)
			for _, s := range []string{"quader-db-app", "quader-db-ca", "quader-db-client", "quader-s3", "quader-valkey", "quader-valkey-sentinel", "quader-valkey-ca", "quader-valkey-client", "quader-metrics", "quader-encryption-keys"} {
				if !m[s] {
					t.Errorf("quader-%s does not mount %s", role, s)
				}
			}
			if m["quader-db-owner"] {
				t.Errorf("quader-%s mounts the migration credentials", role)
			}
		}
	})

	t.Run("R-HA-030 the chart sets the file paths of the Secrets it mounts", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{filepath.Join(chartDir, "ci", "ha-ingress.yaml")})
		var cfg doc
		if err := yaml.Unmarshal([]byte(str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")), &cfg); err != nil {
			t.Fatal(err)
		}
		want := map[string][]string{
			"/var/run/secrets/quader/database/username":            {"database", "username_file"},
			"/var/run/secrets/quader/database/password":            {"database", "password_file"},
			"/var/run/secrets/quader/database-ca/ca.crt":           {"database", "ssl_root_cert_file"},
			"/var/run/secrets/quader/database-client/tls.crt":      {"database", "ssl_cert_file"},
			"/var/run/secrets/quader/database-client/tls.key":      {"database", "ssl_key_file"},
			"/var/run/secrets/quader/valkey/username":              {"valkey", "username_file"},
			"/var/run/secrets/quader/valkey/password":              {"valkey", "password_file"},
			"/var/run/secrets/quader/valkey-sentinel/password":     {"valkey", "sentinel", "password_file"},
			"/var/run/secrets/quader/valkey-ca/ca.crt":             {"valkey", "tls", "ca_file"},
			"/var/run/secrets/quader/valkey-client/tls.crt":        {"valkey", "tls", "cert_file"},
			"/var/run/secrets/quader/valkey-client/tls.key":        {"valkey", "tls", "key_file"},
			"/var/run/secrets/quader/s3-default/access-key-id":     {"storage", "connections", "0", "access_key_id_file"},
			"/var/run/secrets/quader/s3-default/secret-access-key": {"storage", "connections", "0", "secret_access_key_file"},
			"/var/run/secrets/quader/metrics/token":                {"metrics", "bearer_token_file"},
			"/var/lib/quader/spool":                                {"storage", "spool", "dir"},
			"/var/run/secrets/quader/encryption/2026-10.key":       {"secrets", "encryption_key_files", "0"},
			"/var/run/secrets/quader/encryption/2026-04.key":       {"secrets", "encryption_key_files", "1"},
		}
		for value, path := range want {
			if got := str(cfg, path...); got != value {
				t.Errorf("config %s = %q, want %q", strings.Join(path, "."), got, value)
			}
		}
	})

	t.Run("R-HA-030 the chart sets the downward-API and runtime variables and disables service links", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, _ string, docs []doc) {
			sub := subchartPods(docs)
			for name, pod := range podSpecs(docs) {
				if at(pod, "enableServiceLinks") != false {
					t.Errorf("%s: enableServiceLinks is not false", name)
				}
				if sub[name] { // the docs search's pod reads no QUADER_ variable (R-AGENT-019)
					continue
				}
				env := envByName(pod)
				for v, field := range map[string]string{"QUADER_POD_NAME": "metadata.name", "QUADER_POD_NAMESPACE": "metadata.namespace", "QUADER_NODE_NAME": "spec.nodeName"} {
					if got := str(env[v], "valueFrom", "fieldRef", "fieldPath"); got != field {
						t.Errorf("%s: %s fieldPath = %q, want %q", name, v, got, field)
					}
				}
				if !strings.HasSuffix(name, "-migrate") {
					for _, v := range []string{"QUADER_RUNTIME_MEMORY_LIMIT_BYTES", "QUADER_RUNTIME_TERMINATION_GRACE_PERIOD", "QUADER_STORAGE_SPOOL_MAX_BYTES"} {
						// The updater has no spool, and so no spool budget (R-HA-069).
						if env[v] == nil && (v != "QUADER_STORAGE_SPOOL_MAX_BYTES" || !strings.HasSuffix(name, "-malware-updater-freshclam")) {
							t.Errorf("%s lacks %s", name, v)
						}
					}
				}
				for v := range env {
					if strings.HasPrefix(v, "QUADER_") {
						switch v {
						case "QUADER_POD_NAME", "QUADER_POD_NAMESPACE", "QUADER_NODE_NAME", "QUADER_RUNTIME_MEMORY_LIMIT_BYTES",
							"QUADER_RUNTIME_TERMINATION_GRACE_PERIOD", "QUADER_STORAGE_SPOOL_MAX_BYTES",
							"QUADER_DATABASE_PREFLIGHT_EXPECTED_SERVING_REPLICAS", "QUADER_DATABASE_PREFLIGHT_EXPECTED_WORKER_REPLICAS", "QUADER_LOG_LEVEL":
						case "QUADER_POOL_NAME": // the pods of a pool (R-HA-062, R-EP-002, R-EP-008)
							if main := name == "quader-api" || name == "quader-packages" || name == "quader-worker"; main {
								t.Errorf("%s sets QUADER_POOL_NAME, which only a pool does", name)
							}
						case "QUADER_JOBS_QUEUES", "QUADER_JOBS_EXCLUDE_QUEUES": // worker Deployments only (R-HA-062)
							if !strings.Contains(name, "-worker") {
								t.Errorf("%s sets %s, which only a worker Deployment does", name, v)
							}
						case "QUADER_SERVER_SCAN_LISTEN": // the scan listener of the main packages Deployment (R-HA-066)
							if name != "quader-packages" {
								t.Errorf("%s sets QUADER_SERVER_SCAN_LISTEN, which only the main packages Deployment does", name)
							}
						case "QUADER_PROCESS_SCANNER_KIND": // the kinds of the role scanner: the image scanning's tool (R-VULN-057), clamav and freshclam (R-HA-068, R-HA-069)
							if name != "quader-vuln-scanner-grype" && name != "quader-malware-scanner-clamav" && name != "quader-malware-updater-freshclam" {
								t.Errorf("%s sets QUADER_PROCESS_SCANNER_KIND, which only the scanners and the updater do", name)
							}
						default:
							t.Errorf("%s sets %s, which the spec does not list (R-HA-030)", name, v)
						}
					}
				}
			}
		})
	})

	t.Run("R-HA-033 pods satisfy the restricted Pod Security Standard", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, _ string, docs []doc) {
			specs := podSpecs(docs)
			if len(specs) < 3 && !strings.Contains(t.Name(), "disabled") {
				t.Fatalf("expected the two Deployments and the migration Job, got %d pod specs", len(specs))
			}
			for name, pod := range specs {
				if at(pod, "securityContext", "runAsNonRoot") != true {
					t.Errorf("%s: pod runAsNonRoot is not true", name)
				}
				if got := str(pod, "securityContext", "seccompProfile", "type"); got != "RuntimeDefault" {
					t.Errorf("%s: pod seccompProfile = %q", name, got)
				}
				for _, bad := range []string{"hostNetwork", "hostPID", "hostIPC"} {
					if at(pod, bad) == true {
						t.Errorf("%s: %s is set", name, bad)
					}
				}
				if at(pod, "automountServiceAccountToken") != false {
					t.Errorf("%s: automountServiceAccountToken is not false", name)
				}
				for _, v := range list(pod, "volumes") {
					if at(v, "hostPath") != nil {
						t.Errorf("%s: hostPath volume", name)
					}
				}
				for _, key := range []string{"containers", "initContainers"} {
					for i, c := range list(pod, key) {
						sc := at(c, "securityContext")
						label := name + "/" + key + "/" + strconv.Itoa(i)
						if at(sc, "allowPrivilegeEscalation") != false {
							t.Errorf("%s: allowPrivilegeEscalation is not false", label)
						}
						if at(sc, "privileged") == true {
							t.Errorf("%s: privileged", label)
						}
						if at(sc, "readOnlyRootFilesystem") != true {
							t.Errorf("%s: readOnlyRootFilesystem is not true", label)
						}
						if at(sc, "runAsNonRoot") != true {
							t.Errorf("%s: runAsNonRoot is not true", label)
						}
						drop := list(sc, "capabilities", "drop")
						if len(drop) != 1 || drop[0] != "ALL" {
							t.Errorf("%s: capabilities.drop = %v, want [ALL]", label, drop)
						}
						if add := list(sc, "capabilities", "add"); len(add) != 0 {
							t.Errorf("%s: capabilities.add = %v", label, add)
						}
						if got := str(sc, "seccompProfile", "type"); got != "RuntimeDefault" {
							t.Errorf("%s: seccompProfile = %q", label, got)
						}
						if ports := list(c, "ports"); len(ports) > 0 {
							for _, p := range ports {
								if hp := at(p, "hostPort"); hp != nil {
									t.Errorf("%s: hostPort %v", label, hp)
								}
							}
						}
					}
				}
			}
		})
		t.Run("uid and group are 65532", func(t *testing.T) {
			t.Parallel()
			_, docs := render(t, required())
			for name, pod := range podSpecs(docs) {
				for _, k := range []string{"runAsUser", "runAsGroup", "fsGroup"} {
					if at(pod, "securityContext", k) != 65532 {
						t.Errorf("%s: %s = %v, want 65532", name, k, at(pod, "securityContext", k))
					}
				}
			}
		})
	})

	t.Run("R-HA-034 probes render as specified", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		for _, role := range []string{"api", "packages", "worker"} {
			c := at(find(docs, "Deployment", "quader-"+role), "spec", "template", "spec", "containers", "0")
			want := map[string][4]any{ // path, period, timeout, threshold
				"startupProbe":   {"/healthz", 2, 2, 60},
				"livenessProbe":  {"/healthz", 10, 3, 6},
				"readinessProbe": {"/readyz", 5, 3, 2},
			}
			for probe, w := range want {
				if str(c, probe, "httpGet", "path") != w[0] || str(c, probe, "httpGet", "port") != "ops" ||
					at(c, probe, "periodSeconds") != w[1] || at(c, probe, "timeoutSeconds") != w[2] || at(c, probe, "failureThreshold") != w[3] {
					t.Errorf("quader-%s %s = %v", role, probe, at(c, probe))
				}
			}
		}
		t.Run("a probe can be disabled or replaced", func(t *testing.T) {
			t.Parallel()
			_, docs := render(t, required(), "probes.startup.enabled=false", "probes.liveness.custom.tcpSocket.port=ops")
			c := at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec", "containers", "0")
			if at(c, "startupProbe") != nil {
				t.Error("startupProbe rendered although disabled")
			}
			if at(c, "livenessProbe", "httpGet") != nil || at(c, "livenessProbe", "tcpSocket", "port") != "ops" {
				t.Errorf("livenessProbe = %v, want the custom probe only", at(c, "livenessProbe"))
			}
		})
	})

	t.Run("R-ARCH-024 probes use the operations port and no preStop hook is rendered", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, file string, out string, docs []doc) {
			// The chart renders no hook of its own; one of lifecycle is the operator's (R-HA-046).
			if strings.Contains(out, "preStop") && !setsValue(t, file, "lifecycle") {
				t.Error("a preStop hook is rendered; the drain delay lives in the process (R-HA-011)")
			}
			web := at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec", "containers", "0")
			var ports []string
			for _, p := range list(web, "ports") {
				if str(p, "name") == "" {
					continue // an endpoint's port (R-EP-008), asserted in TestEndpoints
				}
				ports = append(ports, str(p, "name")+"="+strconv.Itoa(at(p, "containerPort").(int)))
			}
			// The scan listener of R-HA-066 opens on the main packages Deployment while the image
			// scanning is on, which a scanner Deployment shows.
			wantPorts := "http=8080,ops=8081"
			if find(docs, "Deployment", "quader-vuln-scanner-grype") != nil {
				wantPorts = "http=8080,scan=8082,ops=8081"
			}
			if strings.Join(ports, ",") != wantPorts {
				t.Errorf("web ports = %v, want %s only", ports, wantPorts)
			}
			worker := at(find(docs, "Deployment", "quader-worker"), "spec", "template", "spec", "containers", "0")
			ports = nil
			for _, p := range list(worker, "ports") {
				ports = append(ports, str(p, "name"))
			}
			if strings.Join(ports, ",") != "ops" {
				t.Errorf("worker ports = %v, want ops only (no client listener)", ports)
			}
		})
	})

	t.Run("R-HA-011 the chart sets the grace period per role, passes it to the process and keeps it above the drain delay", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		for role, want := range map[string]struct {
			seconds int
			env     string
		}{"api": {120, "120s"}, "packages": {120, "120s"}, "worker": {300, "300s"}, "vuln-scanner-grype": {60, "60s"}} {
			spec := at(find(docs, "Deployment", "quader-"+role), "spec", "template", "spec")
			if at(spec, "terminationGracePeriodSeconds") != want.seconds {
				t.Errorf("quader-%s terminationGracePeriodSeconds = %v, want %d", role, at(spec, "terminationGracePeriodSeconds"), want.seconds)
			}
			if got := str(envByName(spec)["QUADER_RUNTIME_TERMINATION_GRACE_PERIOD"], "value"); got != want.env {
				t.Errorf("quader-%s QUADER_RUNTIME_TERMINATION_GRACE_PERIOD = %q, want %q", role, got, want.env)
			}
		}
		_, docs = render(t, required(), "packages.terminationGracePeriodSeconds=45", "config.health.shutdown_drain_delay=30s")
		if got := str(envByName(at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec"))["QUADER_RUNTIME_TERMINATION_GRACE_PERIOD"], "value"); got != "45s" {
			t.Errorf("grace period env = %q, want 45s (exactly the drain delay plus 15 s is allowed)", got)
		}
	})

	t.Run("R-HA-035 the spool is an emptyDir bounded by its size limit and the budget leaves headroom", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), "spool.sizeLimit=12Gi", "spool.headroom=2GiB", "worker.spool.sizeLimit=3Gi", "config.storage.upload.max_size=512MiB", "config.vulnerabilities.images.enabled=false")
		for role, want := range map[string]struct{ limit, max string }{
			"packages": {"12Gi", "10737418240"},
			"api":      {"5Gi", "3221225472"},
			"worker":   {"3Gi", "1073741824"},
		} {
			pod := at(find(docs, "Deployment", "quader-"+role), "spec", "template", "spec")
			found := false
			for _, v := range list(pod, "volumes") {
				if str(v, "name") == "spool" {
					found = true
					if got := str(v, "emptyDir", "sizeLimit"); got != want.limit {
						t.Errorf("quader-%s spool sizeLimit = %q, want %q", role, got, want.limit)
					}
				}
			}
			if !found {
				t.Errorf("quader-%s has no spool volume", role)
			}
			if got := str(envByName(pod)["QUADER_STORAGE_SPOOL_MAX_BYTES"], "value"); got != want.max {
				t.Errorf("quader-%s QUADER_STORAGE_SPOOL_MAX_BYTES = %q, want %q", role, got, want.max)
			}
		}
		t.Run("an explicit storage.spool.max_bytes wins", func(t *testing.T) {
			t.Parallel()
			_, docs := render(t, required(), "config.storage.spool.max_bytes=1073741824")
			if envByName(at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec"))["QUADER_STORAGE_SPOOL_MAX_BYTES"] != nil {
				t.Error("the chart sets QUADER_STORAGE_SPOOL_MAX_BYTES although config.storage.spool.max_bytes is set")
			}
		})
		t.Run("a worker spool smaller than the largest upload renders: workers accept no uploads", func(t *testing.T) {
			t.Parallel()
			_, docs := render(t, required(), "worker.spool.sizeLimit=5Gi", "config.storage.upload.max_size=10GiB", "config.vulnerabilities.images.enabled=false")
			pod := at(find(docs, "Deployment", "quader-worker"), "spec", "template", "spec")
			if got := str(envByName(pod)["QUADER_STORAGE_SPOOL_MAX_BYTES"], "value"); got != "3221225472" {
				t.Errorf("quader-worker QUADER_STORAGE_SPOOL_MAX_BYTES = %q, want 3221225472", got)
			}
		})
		t.Run("spool.sizeLimit=5Gi with a 10GiB upload fails", func(t *testing.T) {
			t.Parallel()
			renderFails(t, required(), []string{"spool.sizeLimit=5Gi", "config.storage.upload.max_size=10GiB"}, "config.storage.upload.max_size", "spool.sizeLimit")
		})
	})

	t.Run("R-HA-036 GOMAXPROCS follows the CPU request unless a CPU limit is set", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		env := envByName(at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec"))
		if got := str(env["GOMAXPROCS"], "valueFrom", "resourceFieldRef", "resource"); got != "requests.cpu" {
			t.Errorf("GOMAXPROCS resource = %q, want requests.cpu", got)
		}
		if got := str(env["QUADER_RUNTIME_MEMORY_LIMIT_BYTES"], "valueFrom", "resourceFieldRef", "resource"); got != "limits.memory" {
			t.Errorf("QUADER_RUNTIME_MEMORY_LIMIT_BYTES resource = %q, want limits.memory", got)
		}
		_, docs = render(t, required(), "packages.resources.limits.cpu=3")
		env = envByName(at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec"))
		if env["GOMAXPROCS"] != nil {
			t.Error("GOMAXPROCS is set although a CPU limit is set")
		}
		web := at(find(docs, "Deployment", "quader-packages"), "spec", "template", "spec", "containers", "0", "resources")
		worker := at(find(docs, "Deployment", "quader-worker"), "spec", "template", "spec", "containers", "0", "resources")
		if str(web, "requests", "cpu") != "1" || str(web, "limits", "memory") != "2Gi" ||
			str(worker, "requests", "cpu") != "500m" || str(worker, "limits", "memory") != "1792Mi" {
			t.Errorf("default resources: web %v, worker %v", web, worker)
		}
	})

	t.Run("R-HA-029 a serving pod needs a memory limit that admits at least 64 requests", func(t *testing.T) {
		t.Parallel()
		pool := filepath.Join(chartDir, "ci", "endpoints-pool.yaml")
		noCaches := []string{"config.cache.rendition_bytes=0", "config.cache.reading_bytes=0", "config.proxy.metadata_cache_bytes=0", "config.proxy.merged_metadata_cache_bytes=0", "config.proxy.query_cache_bytes=0"}
		for _, c := range []struct {
			name  string
			files []string
			sets  []string
			want  []string
		}{
			{"no memory limit on api", required(), []string{"api.resources.limits=null"}, []string{"api.resources.limits.memory is required", "quader-api"}},
			{"no memory limit", required(), []string{"packages.resources.limits=null"}, []string{"packages.resources.limits.memory is required", "quader-packages"}},
			{"a limit too small for its requests", required(), []string{"packages.resources.limits.memory=480Mi"}, []string{"packages.resources.limits.memory (480Mi) admits 61 concurrent requests, fewer than 64", "288 MiB of caches without a setting"}},
			{"a buffer too large for the limit", required(), []string{"api.resources.limits.memory=8Gi", "config.storage.download.buffer_size=32MiB"}, []string{"packages.resources.limits.memory (2Gi) admits 34 concurrent requests"}},
			{"a buffer too large for a pool's limit", []string{pool}, []string{"api.resources.limits.memory=8Gi", "endpoints.customers.pool.resources.limits.memory=1280Mi", "config.storage.download.buffer_size=16MiB"}, []string{"endpoints.customers.pool.resources.limits.memory (1280Mi) admits 35 concurrent requests"}},
			{"a memory quantity the chart cannot read", required(), []string{"packages.resources.limits.memory=1.5Gi"}, []string{"not a memory quantity"}},
			{"a kernel share too small for the send buffers (R-HA-029)", required(), []string{"packages.resources.limits.memory=600Mi", "config.server.send_buffer=1MiB"}, []string{"packages.resources.limits.memory (600Mi) writes 36 responses at once, fewer than 64", "the kernel's share", "2097152 bytes of send buffer"}},
			{"a limit that the caches without a setting and the replica fill (R-HA-036)", required(), []string{"packages.resources.limits.memory=591Mi"}, []string{"packages.resources.limits.memory (591Mi) puts the heap gate's low-water mark at", "301989888 bytes of cache budgets", "raise the limit to at least 620334038 bytes"}},
			{"autotuned send buffers charged at 4 MiB (R-HA-029)", required(), []string{"config.server.send_buffer=0"}, []string{"api.resources.limits.memory (2Gi) writes 61 responses at once", "4 MiB with autotuning"}},
			{"caches whose budgets leave too little for requests", required(), []string{"api.resources.limits.memory=8Gi", "config.cache.rendition_bytes=1GiB", "config.proxy.merged_metadata_cache_bytes=256MiB"}, []string{"packages.resources.limits.memory (2Gi) admits", "fewer than 64", "1920991232 bytes of cache budgets"}},
			{"caches that keep a closed heap gate from opening (R-ARCH-005)", required(), []string{"api.resources.limits.memory=1792Mi"}, []string{"api.resources.limits.memory (1792Mi) puts the heap gate's low-water mark at 1118033674 bytes", "1115684864 bytes of cache budgets, and 288 MiB of caches without a setting among them", "the replica's own 67108864 bytes", "raise the limit to at least 1987888620 bytes", "config.cache.reading_bytes"}},
		} {
			// the cases about the request bytes turn the caches off, so their counts are the requests' alone (Q-ARCH-243)
			sets := c.sets
			if !strings.HasPrefix(c.name, "caches") {
				sets = append(append([]string{}, c.sets...), noCaches...)
			}
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				renderFails(t, c.files, sets, c.want...)
			})
		}
		// 592Mi is the smallest limit whose low-water mark lies above the 288 MiB of the caches without a setting and the replica's own
		// 64 MiB (0.7 × 0.85 × 592 MiB = 352.2 MiB, Q-ARCH-243); the kernel's share then holds far more than 64 send buffers of 256 KiB
		for _, mem := range []string{"2G", "592Mi", "2000000000"} {
			render(t, required(), append([]string{"packages.resources.limits.memory=" + mem}, noCaches...)...)
		}
		// the defaults: 2Gi for a packages pod and for an api pod with the caches at their default budgets, whose low-water mark
		// (1,277,752,770 bytes) lies above the budgets and the replica's own 64 MiB (1,182,793,728 bytes, Q-HA-508, Q-HA-43040)
		render(t, required())
	})

	t.Run("R-HA-032 each Deployment has a disruption budget and spreads over zones and hosts", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, f string, _ string, docs []doc) {
			for _, role := range []string{"api", "packages", "worker"} {
				pdb := find(docs, "PodDisruptionBudget", "quader-"+role)
				if pdb == nil {
					t.Fatalf("no PodDisruptionBudget quader-%s", role)
				}
				if got := str(pdb, "spec", "unhealthyPodEvictionPolicy"); got != "AlwaysAllow" {
					t.Errorf("quader-%s PDB unhealthyPodEvictionPolicy = %q", role, got)
				}
				if at(pdb, "spec", "maxUnavailable") == nil && at(pdb, "spec", "minAvailable") == nil {
					t.Errorf("quader-%s PDB has neither maxUnavailable nor minAvailable", role)
				}
				if at(pdb, "spec", "maxUnavailable") != nil && at(pdb, "spec", "minAvailable") != nil {
					t.Errorf("quader-%s PDB sets both budgets", role)
				}
				dep := find(docs, "Deployment", "quader-"+role)
				if got := at(pdb, "spec", "selector", "matchLabels"); !equalMaps(got, at(dep, "spec", "selector", "matchLabels")) {
					t.Errorf("quader-%s PDB selector %v differs from the Deployment's %v", role, got, at(dep, "spec", "selector", "matchLabels"))
				}
				cs := list(dep, "spec", "template", "spec", "topologySpreadConstraints")
				keys := map[string]any{}
				for _, c := range cs {
					keys[str(c, "topologyKey")] = c
					if str(c, "nodeTaintsPolicy") != "Honor" {
						t.Errorf("quader-%s constraint %s nodeTaintsPolicy = %q, want Honor", role, str(c, "topologyKey"), str(c, "nodeTaintsPolicy"))
					}
					if l := list(c, "matchLabelKeys"); len(l) != 1 || l[0] != "pod-template-hash" {
						t.Errorf("quader-%s constraint %s matchLabelKeys = %v", role, str(c, "topologyKey"), l)
					}
					if !equalMaps(at(c, "labelSelector", "matchLabels"), at(dep, "spec", "selector", "matchLabels")) {
						t.Errorf("quader-%s constraint %s selects other pods than the Deployment's", role, str(c, "topologyKey"))
					}
				}
				if len(cs) != 2 || keys["topology.kubernetes.io/zone"] == nil || keys["kubernetes.io/hostname"] == nil {
					t.Fatalf("quader-%s has constraints %v, want zone and hostname", role, keys)
				}
				if base(f) != "single-node.yaml" {
					if got := str(keys["kubernetes.io/hostname"], "whenUnsatisfiable"); got != "DoNotSchedule" {
						t.Errorf("quader-%s host spread = %q, want DoNotSchedule", role, got)
					}
				}
				if got := str(keys["topology.kubernetes.io/zone"], "whenUnsatisfiable"); got != "ScheduleAnyway" {
					t.Errorf("quader-%s zone spread = %q, want ScheduleAnyway", role, got)
				}
				tol := map[string]any{}
				for _, x := range list(dep, "spec", "template", "spec", "tolerations") {
					tol[str(x, "key")] = at(x, "tolerationSeconds")
				}
				if tol["node.kubernetes.io/not-ready"] != 60 || tol["node.kubernetes.io/unreachable"] != 60 {
					t.Errorf("quader-%s node-failure tolerations = %v, want 60 s", role, tol)
				}
			}
		})
	})

	t.Run("R-HA-032 defaults are two api, three packages and two worker replicas with a rolling update that never drops capacity", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		for role, n := range map[string]int{"api": 2, "packages": 3, "worker": 2} {
			d := find(docs, "Deployment", "quader-"+role)
			if at(d, "spec", "replicas") != n {
				t.Errorf("quader-%s replicas = %v, want %d", role, at(d, "spec", "replicas"), n)
			}
			if at(d, "spec", "strategy", "rollingUpdate", "maxUnavailable") != 0 || at(d, "spec", "strategy", "rollingUpdate", "maxSurge") != 1 {
				t.Errorf("quader-%s strategy = %v", role, at(d, "spec", "strategy"))
			}
			if at(d, "spec", "minReadySeconds") != 10 {
				t.Errorf("quader-%s minReadySeconds = %v", role, at(d, "spec", "minReadySeconds"))
			}
		}
	})

	t.Run("R-HA-037 no Service has session affinity and the Ingress never routes the operations port", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, out string, docs []doc) {
			for _, s := range ofKind(docs, "Service") {
				if got := str(s, "spec", "sessionAffinity"); got != "None" {
					t.Errorf("Service %s sessionAffinity = %q, want None", str(s, "metadata", "name"), got)
				}
			}
			for _, bad := range []string{"ClientIP", "sessionAffinityConfig", "affinity-mode", "session-cookie", "affinity: cookie"} {
				if strings.Contains(out, bad) {
					t.Errorf("rendered output contains %q", bad)
				}
			}
			for _, ing := range ofKind(docs, "Ingress") {
				for _, r := range list(ing, "spec", "rules") {
					for _, p := range list(r, "http", "paths") {
						if str(p, "pathType") != "Prefix" {
							t.Errorf("ingress rule %v is not pathType Prefix", p)
						}
						if at(p, "backend", "service", "port", "number") == 8081 || str(p, "backend", "service", "port", "name") == "ops" {
							t.Errorf("ingress rule %v routes the operations port", p)
						}
					}
				}
			}
		})
		t.Run("sessionAffinity is not a value", func(t *testing.T) {
			t.Parallel()
			renderFails(t, required(), []string{"service.sessionAffinity=ClientIP"}, "sessionAffinity")
		})
	})

	t.Run("R-HA-037 ingress.path fails schema validation and names path", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"ingress.enabled=true", "ingress.path=/quader"}, "path")
		_, docs := render(t, required(), "ingress.enabled=true", "ingress.className=traefik", "ingress.backendTLS.caSecret=quader-tls")
		ing := find(docs, "Ingress", "quader")
		if ing == nil {
			t.Fatalf("no Ingress quader")
		}
		if got := str(ing, "spec", "rules", "0", "host"); got != "quader.example.com" {
			t.Errorf("ingress host = %q, want the host of config.server.base_url", got)
		}
		if got := str(ing, "spec", "ingressClassName"); got != "traefik" {
			t.Errorf("ingressClassName = %q", got)
		}
		_, docs = render(t, required())
		if n := len(ofKind(docs, "Ingress")); n != 0 {
			t.Errorf("an Ingress is rendered by default")
		}
	})

	t.Run("R-ARCH-032 no state between requests: Services never pin a client to a pod", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, _ string, docs []doc) {
			for _, s := range ofKind(docs, "Service") {
				if at(s, "spec", "sessionAffinityConfig") != nil || str(s, "spec", "sessionAffinity") != "None" {
					t.Errorf("Service %s keeps a client affinity", str(s, "metadata", "name"))
				}
			}
		})
	})

	t.Run("R-HA-019 the migration Job is a pre-install and pre-upgrade hook with hook-scoped ConfigMap and ServiceAccount", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		hook := func(d doc) (string, string, string) {
			return str(d, "metadata", "annotations", "helm.sh/hook"),
				str(d, "metadata", "annotations", "helm.sh/hook-weight"),
				str(d, "metadata", "annotations", "helm.sh/hook-delete-policy")
		}
		job := find(docs, "Job", "quader-migrate")
		if h, w, p := hook(job); h != "pre-install,pre-upgrade" || w != "0" || p != "before-hook-creation" {
			t.Errorf("Job hook = %q weight %q policy %q", h, w, p)
		}
		for _, d := range []doc{find(docs, "ConfigMap", "quader-migrate"), find(docs, "ServiceAccount", "quader-migrate")} {
			if h, w, _ := hook(d); h != "pre-install,pre-upgrade" || w != "-10" {
				t.Errorf("%s hook = %q weight %q, want weight -10", str(d, "kind"), h, w)
			}
		}
		pod := at(job, "spec", "template", "spec")
		if got := strings.Join(containerArgs(pod), " "); got != "migrate up" {
			t.Errorf("migration args = %q", got)
		}
		if str(pod, "restartPolicy") != "Never" || str(pod, "serviceAccountName") != "quader-migrate" {
			t.Errorf("migration pod restartPolicy/serviceAccountName = %q/%q", str(pod, "restartPolicy"), str(pod, "serviceAccountName"))
		}
		spec := at(job, "spec")
		if at(spec, "backoffLimit") != 2 || at(spec, "activeDeadlineSeconds") != 1800 || at(spec, "ttlSecondsAfterFinished") != 86400 {
			t.Errorf("Job limits = %v/%v/%v, want 2/1800/86400", at(spec, "backoffLimit"), at(spec, "activeDeadlineSeconds"), at(spec, "ttlSecondsAfterFinished"))
		}
		rules := list(spec, "podFailurePolicy", "rules")
		if len(rules) != 2 || str(rules[0], "action") != "Ignore" || str(rules[0], "onPodConditions", "0", "type") != "DisruptionTarget" ||
			str(rules[1], "action") != "FailJob" || at(rules[1], "onExitCodes", "values", "0") != 3 {
			t.Errorf("podFailurePolicy = %v", rules)
		}
		env := envByName(pod)
		// serving_max 3 + 4 and worker_max 2 + 1 of the defaults, surge included (R-HA-016, Q-HA-77)
		if got := str(env["QUADER_DATABASE_PREFLIGHT_EXPECTED_SERVING_REPLICAS"], "value"); got != "7" {
			t.Errorf("QUADER_DATABASE_PREFLIGHT_EXPECTED_SERVING_REPLICAS = %q, want 7", got)
		}
		if got := str(env["QUADER_DATABASE_PREFLIGHT_EXPECTED_WORKER_REPLICAS"], "value"); got != "3" {
			t.Errorf("QUADER_DATABASE_PREFLIGHT_EXPECTED_WORKER_REPLICAS = %q, want 3", got)
		}
		if env["QUADER_DATABASE_PREFLIGHT_EXPECTED_WEB_REPLICAS"] != nil {
			t.Error("the migration Job renders the deprecated expected_web_replicas name")
		}
		mainCfg := str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")
		if got := str(find(docs, "ConfigMap", "quader-migrate"), "data", "quader.yaml"); got != mainCfg {
			t.Error("the hook ConfigMap does not carry the same quader.yaml as <fullname>-config")
		}
	})

	t.Run("R-HA-019 migrations.mode disabled renders no Job", func(t *testing.T) {
		t.Parallel()
		// The backup CronJob is the backup's (R-HA-060), not a migration object, so the check runs with it off.
		_, docs := render(t, required(), "migrations.mode=disabled", "backup.enabled=false")
		for _, k := range []string{"Job", "CronJob"} {
			if n := len(ofKind(docs, k)); n != 0 {
				t.Errorf("%d %s objects rendered", n, k)
			}
		}
		if find(docs, "ConfigMap", "quader-migrate") != nil || find(docs, "ServiceAccount", "quader-migrate") != nil {
			t.Error("hook resources rendered with migrations disabled")
		}
	})

	t.Run("R-HA-056 a primary endpoint passes highAvailability.enforce", func(t *testing.T) {
		t.Parallel()
		// A managed Valkey whose primary endpoint follows a failover is a production topology beside Sentinel (INV-12).
		_, docs := render(t, required(), "config.valkey.mode=endpoint", "config.valkey.address=quader-valkey.example.com:6379")
		var cfg doc
		if err := yaml.Unmarshal([]byte(str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")), &cfg); err != nil {
			t.Fatal(err)
		}
		if str(cfg, "valkey", "mode") != "endpoint" || str(cfg, "valkey", "address") != "quader-valkey.example.com:6379" {
			t.Errorf("valkey config = %v", cfg["valkey"])
		}
	})

	t.Run("R-HA-056 the Valkey wiring reaches web and worker only", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		var cfg doc
		if err := yaml.Unmarshal([]byte(str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")), &cfg); err != nil {
			t.Fatal(err)
		}
		if str(cfg, "valkey", "mode") != "sentinel" || str(cfg, "valkey", "sentinel", "primary_name") != "quader" || len(list(cfg, "valkey", "sentinel", "addresses")) != 3 {
			t.Errorf("valkey config = %v", cfg["valkey"])
		}
		if str(cfg, "valkey", "tls", "mode") != "verify-full" {
			t.Errorf("valkey tls mode = %q, want verify-full", str(cfg, "valkey", "tls", "mode"))
		}
		for _, name := range []string{"quader-packages", "quader-worker"} {
			ok := false
			for _, v := range list(podSpecs(docs)[name], "volumes") {
				if str(v, "secret", "secretName") == "quader-valkey" {
					ok = true
				}
			}
			if !ok {
				t.Errorf("%s does not mount the Valkey Secret", name)
			}
		}
		for _, v := range list(podSpecs(docs)["quader-migrate"], "volumes") {
			if strings.Contains(str(v, "secret", "secretName"), "valkey") {
				t.Error("the migration Job mounts a Valkey Secret")
			}
		}
	})
}

// quaderBuild is the one build of ./cmd/quader for the run; the tests that need the binary run its configuration validator over
// what the chart renders. TestMain starts it before the tests, so that it runs beside the renders: on a runner whose build cache
// is cold (CI keeps none) it is the longest single step of the package. Without optimisation, inlining and symbols (-N -l, -s -w)
// a cold build took 133 instead of 183 CPU seconds and a warm link 3 instead of 8 s (2026-12-10); the validator checks the same
// rules.
var quaderBuild struct {
	done   chan struct{}
	cancel context.CancelFunc
	dir    string
	bin    string
	err    error
}

func startQuaderBuild() {
	ctx, cancel := context.WithCancel(context.Background())
	quaderBuild.done, quaderBuild.cancel = make(chan struct{}), cancel
	go func() {
		defer close(quaderBuild.done)
		dir, err := os.MkdirTemp("", "quader-chart-test-")
		if err != nil {
			quaderBuild.err = err
			return
		}
		quaderBuild.dir, quaderBuild.bin = dir, filepath.Join(dir, "quader")
		cmd := exec.CommandContext(ctx, "go", "build", "-gcflags=all=-N -l", "-ldflags=-s -w", "-o", quaderBuild.bin, "./cmd/quader")
		cmd.Dir = repoRoot
		if out, err := cmd.CombinedOutput(); err != nil {
			quaderBuild.err = errors.New("go build ./cmd/quader: " + err.Error() + "\n" + string(out))
		}
	}()
}

// stopQuaderBuild ends a build that no test of the run waited for (a -run without one) and removes the binary.
func stopQuaderBuild() {
	quaderBuild.cancel()
	<-quaderBuild.done
	if quaderBuild.dir != "" {
		_ = os.RemoveAll(quaderBuild.dir)
	}
}

// quader waits for the build and returns the binary.
func quader(t *testing.T) string {
	t.Helper()
	<-quaderBuild.done
	if quaderBuild.err != nil {
		t.Fatalf("the quader binary does not build: %v", quaderBuild.err)
	}
	return quaderBuild.bin
}

func TestRenderedConfigurationPassesTheBinary(t *testing.T) {
	t.Parallel()
	// R-OPS-028: one file, strict validation of every key and every QUADER_ variable. The chart's
	// file and the variables it sets must pass the binary's own loader, for every value set.
	t.Run("R-OPS-028 the rendered file and the chart's variables pass quader admin config validate", func(t *testing.T) {
		t.Parallel()
		bin := quader(t)
		for _, f := range valueSets {
			t.Run(base(f), func(t *testing.T) {
				t.Parallel()
				_, docs := render(t, []string{f})
				rendered := str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")
				pods := map[string]any{}
				for _, d := range ofKind(docs, "Deployment") {
					pods[strings.TrimPrefix(str(d, "metadata", "name"), "quader-")] = at(d, "spec", "template", "spec")
				}
				if job := find(docs, "Job", "quader-migrate"); job != nil {
					pods["migrate"] = at(job, "spec", "template", "spec")
				}
				for name, pod := range pods {
					t.Run(name, func(t *testing.T) {
						t.Parallel()
						cfgPath := withObjectStoreFiles(t, rendered, pod)
						cmd := exec.Command(bin, "admin", "config", "validate", "--config", cfgPath, "--format", "json")
						cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
						for n, e := range envByName(pod) {
							switch {
							case !strings.HasPrefix(n, "QUADER_"):
							case at(e, "value") != nil:
								cmd.Env = append(cmd.Env, n+"="+str(e, "value"))
							case n == "QUADER_RUNTIME_MEMORY_LIMIT_BYTES":
								cmd.Env = append(cmd.Env, n+"=1073741824")
							default: // downward API
								cmd.Env = append(cmd.Env, n+"=test")
							}
						}
						// The role comes from the container's arguments; validate applies its rules, so
						// the scanner's file is checked as the scanner reads it (R-ARCH-036).
						if args := containerArgs(pod); len(args) == 3 && args[0] == "serve" && args[1] == "--role" {
							cmd.Env = append(cmd.Env, "QUADER_PROCESS_ROLE="+args[2])
						}
						if out, err := cmd.CombinedOutput(); err != nil {
							t.Fatalf("quader admin config validate: %v\n%s", err, out)
						}
					})
				}
			})
		}
	})
}

// withObjectStoreFiles writes the rendered configuration file for one pod and returns its path. The files of the pod's
// object-store mounts (the volumes secret-s3-*, R-HA-072) are created under a temporary directory with the content "test", and the
// file's paths below /var/run/secrets/quader/s3- point there, so that a validator that reads a connection's *_file keys sees what
// the pod sees: a file it mounts exists, one it does not mount is missing.
func withObjectStoreFiles(t *testing.T, rendered string, pod any) string {
	t.Helper()
	root := t.TempDir()
	mounts := map[string]string{}
	for _, m := range list(pod, "containers", "0", "volumeMounts") {
		mounts[str(m, "name")] = str(m, "mountPath")
	}
	for _, v := range list(pod, "volumes") {
		if !strings.HasPrefix(str(v, "name"), "secret-s3-") || mounts[str(v, "name")] == "" {
			continue
		}
		dir := filepath.Join(root, mounts[str(v, "name")])
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		for _, it := range list(v, "secret", "items") {
			if err := os.WriteFile(filepath.Join(dir, str(it, "path")), []byte("test"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	cfgPath := filepath.Join(root, "quader.yaml")
	cfg := strings.ReplaceAll(rendered, "/var/run/secrets/quader/s3-", root+"/var/run/secrets/quader/s3-")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfgPath
}

// pod env as the binary sees it: literal values, the downward API as "test".
func podEnviron(pod any) []string {
	env := []string{"PATH=" + os.Getenv("PATH")}
	for n, e := range envByName(pod) {
		switch {
		case !strings.HasPrefix(n, "QUADER_"):
		case at(e, "value") != nil:
			env = append(env, n+"="+str(e, "value"))
		case n == "QUADER_RUNTIME_MEMORY_LIMIT_BYTES":
			env = append(env, n+"=1073741824")
		default:
			env = append(env, n+"=test")
		}
	}
	return env
}

func TestShutdownBudgetDerivation(t *testing.T) {
	t.Parallel()
	// R-HA-011: the chart passes the grace period; the binary derives
	// server.shutdown_timeout = grace - health.shutdown_drain_delay - 5 s from it. This runs the
	// real binary over the rendered file and environment, so neither half can drift.
	cases := []struct {
		name    string
		sets    []string
		web     string
		worker  string
		sources string
	}{
		{"chart defaults: packages 120 s / worker 300 s, drain 5 s", nil, "1m50s", "4m50s", "derived"},
		{"drain 15 s, worker 300 s", []string{"config.health.shutdown_drain_delay=15s"}, "1m40s", "4m40s", "derived"},
		{"packages 45 s with drain 30 s leaves the 10 s the chart rule guarantees", []string{"packages.terminationGracePeriodSeconds=45", "config.health.shutdown_drain_delay=30s"}, "10s", "4m25s", "derived"},
	}
	bin := quader(t)
	for _, c := range cases {
		t.Run("R-HA-011 the binary derives server.shutdown_timeout from the rendered grace period: "+c.name, func(t *testing.T) {
			t.Parallel()
			_, docs := render(t, required(), c.sets...)
			cfgPath := filepath.Join(t.TempDir(), "quader.yaml")
			if err := os.WriteFile(cfgPath, []byte(str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")), 0o600); err != nil {
				t.Fatal(err)
			}
			for role, want := range map[string]string{"packages": c.web, "worker": c.worker} {
				pod := at(find(docs, "Deployment", "quader-"+role), "spec", "template", "spec")
				cmd := exec.Command(bin, "admin", "config", "validate", "--config", cfgPath, "--format", "json")
				// The pod runs "quader serve --role <role>": validate as that process, so the checks that bind some roles only
				// (api.handler_timeout against the drain, R-API-017) see the role the replica has.
				cmd.Env = append(podEnviron(pod), "QUADER_PROCESS_ROLE="+role)
				var stderr strings.Builder
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				if err != nil {
					t.Fatalf("%s: quader admin config validate: %v\n%s", role, err, stderr.String())
				}
				var res struct {
					Values map[string]struct {
						Value  any    `json:"value"`
						Source string `json:"source"`
					} `json:"values"`
				}
				if err := json.Unmarshal(out, &res); err != nil {
					t.Fatalf("%s: %v\n%s", role, err, out)
				}
				got := res.Values["server.shutdown_timeout"]
				if got.Value != want || got.Source != c.sources {
					t.Errorf("%s: server.shutdown_timeout = %v (%s), want %s (%s)", role, got.Value, got.Source, want, c.sources)
				}
			}
		})
	}
}

func equalMaps(a, b any) bool {
	am, ok1 := a.(map[string]any)
	bm, ok2 := b.(map[string]any)
	if !ok1 || !ok2 || len(am) != len(bm) {
		return false
	}
	for k, v := range am {
		if bm[k] != v {
			return false
		}
	}
	return true
}

// portsOf returns the ports one ingress rule admits, and its from peers.
func portsOf(rule any) (ports []int, from []any, hasFrom bool) {
	for _, p := range list(rule, "ports") {
		if n, ok := at(p, "port").(int); ok {
			ports = append(ports, n)
		}
	}
	f, has := at(rule, "from").([]any)
	return ports, f, has
}

func TestNetworkPolicy(t *testing.T) {
	t.Parallel()
	t.Run("R-HA-042 api and packages admit 8080 from anywhere and 8081 only from the monitoring namespace, worker admits 8081 only", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, _ string, docs []doc) {
			for _, role := range []string{"api", "packages"} {
				pol := find(docs, "NetworkPolicy", "quader-"+role)
				if pol == nil {
					t.Fatalf("NetworkPolicy quader-%s not rendered", role)
				}
				if got := list(pol, "spec", "policyTypes"); len(got) != 1 || got[0] != "Ingress" {
					t.Errorf("%s policyTypes = %v, want [Ingress] only (egress is not rendered)", role, got)
				}
				rules := list(pol, "spec", "ingress")
				if len(rules) < 2 {
					t.Fatalf("%s has %d ingress rules, want at least 8080 and 8081", role, len(rules))
				}
				p0, f0, has0 := portsOf(rules[0])
				if len(p0) != 1 || p0[0] != 8080 || has0 {
					t.Errorf("%s first rule = ports %v from %v (has from: %v), want 8080 from anywhere", role, p0, f0, has0)
				}
				// the rules between are the further endpoints' ports, each with its own port
				for _, r := range rules[1 : len(rules)-1] {
					if p, _, _ := portsOf(r); len(p) != 1 || p[0] == 8080 || p[0] == 8081 {
						t.Errorf("%s middle rule admits %v, want one endpoint port", role, p)
					}
				}
				p1, f1, has1 := portsOf(rules[len(rules)-1])
				if len(p1) != 1 || p1[0] != 8081 || !has1 || len(f1) != 1 ||
					str(f1[0], "namespaceSelector", "matchLabels", "kubernetes.io/metadata.name") != "monitoring" {
					t.Errorf("%s last rule = ports %v from %v, want 8081 from the monitoring namespace only", role, p1, f1)
				}
			}
			worker := find(docs, "NetworkPolicy", "quader-worker")
			wr := list(worker, "spec", "ingress")
			if len(wr) != 1 {
				t.Fatalf("worker has %d ingress rules, want 1", len(wr))
			}
			if p, _, has := portsOf(wr[0]); len(p) != 1 || p[0] != 8081 || !has {
				t.Errorf("worker rule = ports %v (has from: %v), want 8081 from named peers only", p, has)
			}
		})
	})

	t.Run("R-HA-042 every policy selects the pods of its component and no others", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		for _, c := range []struct{ policy, kind, workload string }{
			{"quader-api", "Deployment", "quader-api"},
			{"quader-packages", "Deployment", "quader-packages"},
			{"quader-worker", "Deployment", "quader-worker"},
			{"quader-migrate", "Job", "quader-migrate"},
		} {
			sel, _ := at(find(docs, "NetworkPolicy", c.policy), "spec", "podSelector", "matchLabels").(map[string]any)
			labels, _ := at(find(docs, c.kind, c.workload), "spec", "template", "metadata", "labels").(map[string]any)
			if len(sel) == 0 {
				t.Errorf("%s selects every pod in the namespace", c.policy)
			}
			for k, v := range sel {
				if labels[k] != v {
					t.Errorf("%s selects %s=%v, but the pods of %s carry %v", c.policy, k, v, c.workload, labels[k])
				}
			}
		}
		// the roles must not select each other's pods.
		seen := map[any]string{}
		for _, n := range []string{"quader-api", "quader-packages", "quader-worker"} {
			sel, _ := at(find(docs, "NetworkPolicy", n), "spec", "podSelector", "matchLabels").(map[string]any)
			if other, dup := seen[sel["app.kubernetes.io/component"]]; dup {
				t.Errorf("%s and %s select the same component", n, other)
			}
			seen[sel["app.kubernetes.io/component"]] = n
		}
	})

	t.Run("R-HA-042 the migration Job accepts no ingress at all", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required())
		p := find(docs, "NetworkPolicy", "quader-migrate")
		if p == nil {
			t.Fatal("NetworkPolicy quader-migrate not rendered")
		}
		if got := list(p, "spec", "policyTypes"); len(got) != 1 || got[0] != "Ingress" {
			t.Errorf("policyTypes = %v", got)
		}
		if r := list(p, "spec", "ingress"); len(r) != 0 {
			t.Errorf("migrate ingress = %v, want none", r)
		}
		if !strings.Contains(str(p, "metadata", "annotations", "helm.sh/hook"), "pre-install") {
			t.Error("the migrate policy is not a hook resource like the Job it guards")
		}
	})

	t.Run("R-HA-042 http.from, ops.from and probeCIDRs are honoured, and empty ops peers close 8081", func(t *testing.T) {
		t.Parallel()
		// os.MkdirTemp: helm -f splits a path at commas, and t.TempDir carries the test name.
		dir, err := os.MkdirTemp("", "np-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		vals := filepath.Join(dir, "np.yaml")
		if err := os.WriteFile(vals, []byte(`networkPolicy:
  ingress:
    http:
      from:
        - namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: traefik}}
    ops:
      from:
        - podSelector: {matchLabels: {app: prometheus}}
    probeCIDRs: ["10.0.0.0/16"]
`), 0o600); err != nil {
			t.Fatal(err)
		}
		_, docs := render(t, append(required(), vals))
		// The rules by their port: the main packages policy also holds the scan listener's 8082 (R-HA-066).
		fromOf := map[int][]any{}
		for _, r := range list(find(docs, "NetworkPolicy", "quader-packages"), "spec", "ingress") {
			if p, from, _ := portsOf(r); len(p) == 1 {
				fromOf[p[0]] = from
			}
		}
		if f0 := fromOf[8080]; len(f0) != 1 || str(f0[0], "namespaceSelector", "matchLabels", "kubernetes.io/metadata.name") != "traefik" {
			t.Errorf("8080 from = %v, want the traefik namespace", f0)
		}
		if f1 := fromOf[8081]; len(f1) != 2 || str(f1[0], "podSelector", "matchLabels", "app") != "prometheus" || str(f1[1], "ipBlock", "cidr") != "10.0.0.0/16" {
			t.Errorf("8081 from = %v, want the prometheus pods and the probe CIDR", f1)
		}

		_, docs = render(t, required(), "networkPolicy.ingress.ops.from=null")
		for _, role := range []string{"api", "packages", "worker"} {
			for _, r := range list(find(docs, "NetworkPolicy", "quader-"+role), "spec", "ingress") {
				if p, _, _ := portsOf(r); len(p) == 1 && p[0] == 8081 {
					t.Errorf("%s still admits 8081 although no peer is listed; an empty from would mean from anywhere", role)
				}
			}
		}
	})

	t.Run("R-HA-042 networkPolicy.enabled=false renders no policy", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), "networkPolicy.enabled=false")
		if n := len(ofKind(docs, "NetworkPolicy")); n != 0 {
			t.Errorf("%d NetworkPolicy objects rendered with the policy disabled", n)
		}
	})
}

func TestMigrationJobSecrets(t *testing.T) {
	t.Parallel()
	t.Run("R-HA-030 the migration Job mounts no encryption key ring, the replicas do", func(t *testing.T) {
		t.Parallel()
		eachSet(t, func(t *testing.T, _ string, out string, docs []doc) {
			job := find(docs, "Job", "quader-migrate")
			if job == nil {
				return // migrations.mode disabled
			}
			pod := at(job, "spec", "template", "spec")
			for _, v := range list(pod, "volumes") {
				if strings.Contains(str(v, "name"), "encryption") || str(v, "secret", "secretName") != "" && strings.Contains(str(v, "secret", "secretName"), "encryption") {
					t.Errorf("the migration Job mounts the key ring volume %q", str(v, "name"))
				}
			}
			for _, m := range list(pod, "containers", "0", "volumeMounts") {
				if strings.Contains(str(m, "mountPath"), "/encryption") {
					t.Errorf("the migration Job mounts %s", str(m, "mountPath"))
				}
			}
			for _, role := range []string{"api", "packages", "worker"} {
				found := false
				for _, m := range list(at(find(docs, "Deployment", "quader-"+role), "spec", "template", "spec"), "containers", "0", "volumeMounts") {
					found = found || str(m, "mountPath") == "/var/run/secrets/quader/encryption"
				}
				if !found {
					t.Errorf("quader-%s lost its key ring mount", role)
				}
			}
		})
	})
}

func TestTrustedProxiesExample(t *testing.T) {
	t.Parallel()
	t.Run("R-ARCH-006 the values example names edge addresses, never a pod CIDR, and the chart ships no trusted proxy by default", func(t *testing.T) {
		t.Parallel()
		raw, err := os.ReadFile(filepath.Join(chartDir, "values.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if !strings.Contains(line, "trusted_proxies:") {
				continue
			}
			if strings.Contains(line, "10.244.0.0/16") || strings.Contains(line, "/0") {
				t.Errorf("trusted_proxies example is a pod-wide range: %s", strings.TrimSpace(line))
			}
		}
		var vals doc
		if err := yaml.Unmarshal(raw, &vals); err != nil {
			t.Fatal(err)
		}
		if got := list(vals, "config", "server", "trusted_proxies"); len(got) != 0 {
			t.Errorf("default trusted_proxies = %v, want none", got)
		}
		if str(vals, "config", "server", "forwarded_header") != "x-forwarded-for" {
			t.Errorf("default forwarded_header = %q", str(vals, "config", "server", "forwarded_header"))
		}
	})
}
