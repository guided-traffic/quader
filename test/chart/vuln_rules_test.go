//go:build chart

package chart_test

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func monitoringSet() string { return filepath.Join(chartDir, "ci", "monitoring.yaml") }

// TestR_VULN_024_PromtoolRules (R-VULN-024): the rendered PrometheusRule passes `promtool check rules` and
// `promtool test rules`, with one test per alert that fires on its failure input and one in which it stays silent
// (deploy/helm/quader/tests/rules_test.yaml). It runs over every alert of the chart, those of R-HA-045 included; the
// requirement's own checks are in TestR_HA_045_PrometheusRule.
func TestR_VULN_024_PromtoolRules(t *testing.T) {
	t.Parallel()
	promtool := promtoolPath(t)
	_, docs := render(t, []string{monitoringSet()})
	pr := find(docs, "PrometheusRule", "quader")
	if pr == nil {
		t.Fatal("no PrometheusRule")
	}
	dir := t.TempDir()
	rules, err := yaml.Marshal(at(pr, "spec"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.yaml"), rules, 0o600); err != nil {
		t.Fatal(err)
	}
	testFile, err := os.ReadFile(filepath.Join(chartDir, "tests", "rules_test.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules_test.yaml"), testFile, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("promtool check rules", func(t *testing.T) {
		t.Parallel()
		runPromtool(t, dir, promtool, "check", "rules", "rules.yaml")
	})
	t.Run("R-OPS-046 promtool test rules", func(t *testing.T) {
		t.Parallel()
		runPromtoolGroups(t, promtool, at(pr, "spec"), testFile)
	})

	t.Run("R-OPS-046 every alert has a test that fires and a test that stays silent", func(t *testing.T) {
		t.Parallel()
		var parsed struct {
			Tests []struct {
				AlertRuleTest []struct {
					Alertname string `yaml:"alertname"`
					ExpAlerts []any  `yaml:"exp_alerts"`
				} `yaml:"alert_rule_test"`
			} `yaml:"tests"`
		}
		if err := yaml.Unmarshal(testFile, &parsed); err != nil {
			t.Fatal(err)
		}
		fires, silent := map[string]bool{}, map[string]bool{}
		for _, tc := range parsed.Tests {
			for _, a := range tc.AlertRuleTest {
				if len(a.ExpAlerts) > 0 {
					fires[a.Alertname] = true
				} else {
					silent[a.Alertname] = true
				}
			}
		}
		for _, r := range list(pr, "spec", "groups", "0", "rules") {
			name := str(r, "alert")
			if !fires[name] {
				t.Errorf("no test in which %s fires", name)
			}
			if !silent[name] {
				t.Errorf("no test in which %s stays silent", name)
			}
		}
	})
}

// promtoolGroup is what runPromtoolGroups reads of a test group of rules_test.yaml.
type promtoolGroup struct {
	Name        string `yaml:"name"`
	InputSeries []struct {
		Series string `yaml:"series"`
	} `yaml:"input_series"`
	AlertRuleTest []struct {
		Alertname string `yaml:"alertname"`
	} `yaml:"alert_rule_test"`
	PromqlExprTest []any `yaml:"promql_expr_test"`
}

// runPromtoolGroups runs `promtool test rules` once per test group of testFile, the groups as parallel subtests: one promtool
// runs the groups of a file one after the other, and the chart's took about a minute. Each run gets the file unchanged, selects
// its group by --run with the whole name, and a rule file of its own (promtoolGroupRules); since a --run that matches nothing
// passes, the JUnit report of the run must list exactly that group.
func runPromtoolGroups(t *testing.T, promtool string, spec any, testFile []byte) {
	t.Helper()
	var parsed struct {
		Tests []promtoolGroup `yaml:"tests"`
	}
	if err := yaml.Unmarshal(testFile, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Tests) == 0 {
		t.Fatal("rules_test.yaml has no test group")
	}
	seen := map[string]bool{}
	for _, g := range parsed.Tests {
		if g.Name == "" || seen[g.Name] {
			t.Fatalf("test group %q: every group of rules_test.yaml needs a name of its own, by which its run selects it", g.Name)
		}
		seen[g.Name] = true
	}
	observable := promtoolRulesObservable(spec)
	for _, g := range parsed.Tests {
		t.Run(g.Name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			rules, err := yaml.Marshal(promtoolGroupRules(spec, g, observable))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "rules.yaml"), rules, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "rules_test.yaml"), testFile, 0o600); err != nil {
				t.Fatal(err)
			}
			runPromtool(t, dir, promtool, "test", "rules", "--run", "^"+regexp.QuoteMeta(g.Name)+"$", "--junit", "junit.xml", "rules_test.yaml")
			raw, err := os.ReadFile(filepath.Join(dir, "junit.xml"))
			if err != nil {
				t.Fatal(err)
			}
			var junit struct {
				Cases []struct {
					Name string `xml:"name,attr"`
				} `xml:"testsuite>testcase"`
			}
			if err := xml.Unmarshal(raw, &junit); err != nil {
				t.Fatalf("the JUnit report: %v\n%s", err, raw)
			}
			if len(junit.Cases) != 1 || junit.Cases[0].Name != g.Name {
				t.Errorf("promtool ran %v, want the one group %q", junit.Cases, g.Name)
			}
		})
	}
}

// promtoolRulesObservable reports whether a test group observes only the alerts it names and the rules that read its series. A
// group observes the alerts it names, and an evaluation error of any rule, which ends it; a rule that reads none of its series
// evaluates over no data, where it cannot fail and gives the same result in every group. That holds while no rule reads what
// another writes or selects series by their name: no recording rule, no expression over ALERTS or ALERTS_FOR_STATE or __name__.
func promtoolRulesObservable(spec any) bool {
	for _, g := range list(spec, "groups") {
		for _, r := range list(g, "rules") {
			if at(r, "record") != nil || strings.Contains(str(r, "expr"), "ALERTS") || strings.Contains(str(r, "expr"), "__name__") {
				return false
			}
		}
	}
	return true
}

// promtoolGroupRules is the rule file one test group runs against: when the rules are observable (promtoolRulesObservable) and the
// group has no promql_expr_test, the alerts it names and every rule whose expression reads a metric of its input series; otherwise
// every rule. promtool evaluates every rule of the file at each step of a group, and a group names one or a few of the chart's
// alerts: restricted, the groups take about a fifth of the CPU, with the same assertions and the same evaluation errors.
func promtoolGroupRules(spec any, g promtoolGroup, observable bool) any {
	if !observable || len(g.PromqlExprTest) > 0 {
		return spec
	}
	named := map[string]bool{}
	for _, a := range g.AlertRuleTest {
		named[a.Alertname] = true
	}
	var reads []*regexp.Regexp
	for _, s := range g.InputSeries {
		metric, _, _ := strings.Cut(s.Series, "{")
		if metric = strings.TrimSpace(metric); metric == "" { // a series named by __name__ inside the braces
			return spec
		}
		reads = append(reads, regexp.MustCompile(`(^|[^A-Za-z0-9_:])`+regexp.QuoteMeta(metric)+`($|[^A-Za-z0-9_:])`))
	}
	var groups []any
	for _, rg := range list(spec, "groups") {
		kept := []any{}
		for _, r := range list(rg, "rules") {
			keep := named[str(r, "alert")]
			for _, re := range reads {
				keep = keep || re.MatchString(str(r, "expr"))
			}
			if keep {
				kept = append(kept, r)
			}
		}
		copied := map[string]any{}
		for k, v := range rg.(map[string]any) {
			copied[k] = v
		}
		copied["rules"] = kept
		groups = append(groups, copied)
	}
	return map[string]any{"groups": groups}
}

// TestR_VULN_024_PrometheusRuleValues (R-VULN-024, R-HA-045): the values of metrics.prometheusRule.
func TestR_VULN_024_PrometheusRuleValues(t *testing.T) {
	t.Parallel()
	t.Run("no PrometheusRule by default", func(t *testing.T) {
		t.Parallel()
		out, _ := render(t, required())
		if strings.Contains(out, "kind: PrometheusRule") {
			t.Error("a PrometheusRule is rendered with metrics.prometheusRule.enabled false")
		}
	})

	t.Run("the alerts, with the labels of the values and their severity", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{monitoringSet()})
		pr := find(docs, "PrometheusRule", "quader")
		if pr == nil {
			t.Fatal("no PrometheusRule")
		}
		if str(pr, "metadata", "labels", "release") != "kube-prometheus-stack" {
			t.Errorf("labels = %v, want the release label of metrics.prometheusRule.labels", at(pr, "metadata", "labels"))
		}
		want := map[string]string{
			"QuaderVulnerabilityDataStale":            "warning",
			"QuaderVulnerabilitySyncFailing":          "warning",
			"QuaderVulnerabilityClaimedNameMalicious": "critical",
			"QuaderVulnerabilityImageScansFailing":    "warning",
			"QuaderMirrorFailing":                     "warning",
			"QuaderMirrorStale":                       "warning",

			"QuaderBlobMissing": "critical",
		}
		for _, r := range list(pr, "spec", "groups", "0", "rules") {
			name := str(r, "alert")
			sev, ok := want[name]
			if !ok {
				continue // the other alerts of the rule are checked by TestR_HA_045_PrometheusRule
			}
			if got := str(r, "labels", "severity"); got != sev {
				t.Errorf("%s severity = %q, want %q", name, got, sev)
			}
			delete(want, name)
		}
		for name := range want {
			t.Errorf("alert %s is not rendered", name)
		}
	})

	t.Run("the stale threshold follows config.vulnerabilities.stale_after", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{monitoringSet()}, "config.vulnerabilities.stale_after=48h")
		for _, r := range list(find(docs, "PrometheusRule", "quader"), "spec", "groups", "0", "rules") {
			if str(r, "alert") == "QuaderVulnerabilityDataStale" && !strings.HasSuffix(strings.TrimSpace(str(r, "expr")), "> 172800") {
				t.Errorf("expr = %q, want a threshold of 172800 s", str(r, "expr"))
			}
		}
	})

	t.Run("every selector is scoped to the release namespace", func(t *testing.T) {
		t.Parallel()
		_, docs := renderRelease(t, "quader", []string{monitoringSet()})
		for _, r := range list(find(docs, "PrometheusRule", "quader"), "spec", "groups", "0", "rules") {
			if !strings.Contains(str(r, "expr"), `namespace="default"`) {
				t.Errorf("%s: expr %q is not scoped to the namespace", str(r, "alert"), str(r, "expr"))
			}
		}
	})

	t.Run("disabledAlerts removes an alert and extraRules adds one", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{monitoringSet()},
			"metrics.prometheusRule.disabledAlerts={QuaderVulnerabilitySyncFailing}",
			"metrics.prometheusRule.extraRules[0].alert=Mine", "metrics.prometheusRule.extraRules[0].expr=vector(1)")
		var names []string
		for _, r := range list(find(docs, "PrometheusRule", "quader"), "spec", "groups", "0", "rules") {
			names = append(names, str(r, "alert"))
		}
		want := []string{}
		for _, a := range alertSeverities() {
			if a.name != "QuaderVulnerabilitySyncFailing" {
				want = append(want, a.name)
			}
		}
		want = append(want, "Mine")
		if got := strings.Join(names, ","); got != strings.Join(want, ",") {
			t.Errorf("alerts = %s, want %s", got, strings.Join(want, ","))
		}
	})

	t.Run("a name in disabledAlerts that is no alert fails", func(t *testing.T) {
		t.Parallel()
		renderFails(t, []string{monitoringSet()}, []string{"metrics.prometheusRule.disabledAlerts={QuaderVulnerabilitySynkFailing}"},
			"disabledAlerts", "QuaderVulnerabilitySynkFailing", "QuaderVulnerabilitySyncFailing")
	})

	t.Run("every alert disabled renders no PrometheusRule", func(t *testing.T) {
		t.Parallel()
		var all []string
		for _, a := range alertSeverities() {
			all = append(all, a.name)
		}
		out, _ := render(t, []string{monitoringSet()}, "metrics.prometheusRule.disabledAlerts={"+strings.Join(all, ",")+"}")
		if strings.Contains(out, "kind: PrometheusRule") {
			t.Error("an empty PrometheusRule is rendered")
		}
	})
}

// TestR_VULN_025_SpoolHoldsOneArchive (R-VULN-025): the worker spool budget (spool size minus headroom) must hold
// config.vulnerabilities.sources.osv.max_archive_size while the OSV source is online or repository.
func TestR_VULN_025_SpoolHoldsOneArchive(t *testing.T) {
	t.Parallel()
	t.Run("the defaults hold: 5Gi worker spool, 2GiB headroom, 1GiB archive", func(t *testing.T) {
		t.Parallel()
		render(t, required())
	})
	t.Run("an archive larger than the worker budget fails and names the values", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"config.vulnerabilities.sources.osv.max_archive_size=8GiB"},
			"config.vulnerabilities.sources.osv.max_archive_size", "worker.spool.sizeLimit")
	})
	t.Run("the check holds in mode repository too", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"config.vulnerabilities.sources.osv.mode=repository", "config.vulnerabilities.sources.osv.max_archive_size=8GiB"},
			"config.vulnerabilities.sources.osv.max_archive_size")
	})
	t.Run("a worker spool that holds the archive plus headroom passes", func(t *testing.T) {
		t.Parallel()
		render(t, required(), "config.vulnerabilities.sources.osv.max_archive_size=8GiB", "worker.spool.sizeLimit=10Gi")
	})
	t.Run("the headroom counts", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"config.vulnerabilities.sources.osv.max_archive_size=8GiB", "worker.spool.sizeLimit=10Gi", "spool.headroom=3GiB"},
			"max_archive_size")
	})
	t.Run("mode off, or the scanning disabled, is not checked", func(t *testing.T) {
		t.Parallel()
		render(t, required(), "config.vulnerabilities.sources.osv.max_archive_size=8GiB", "config.vulnerabilities.sources.osv.mode=off", "config.vulnerabilities.images.enabled=false")
		render(t, required(), "config.vulnerabilities.sources.osv.max_archive_size=8GiB", "config.vulnerabilities.enabled=false")
	})
	t.Run("the worker pods carry a spool limit of the value, not the web's", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), "worker.spool.sizeLimit=6Gi", "config.vulnerabilities.images.enabled=false")
		env := envByName(at(find(docs, "Deployment", "quader-worker"), "spec", "template", "spec"))
		if got := str(env["QUADER_STORAGE_SPOOL_MAX_BYTES"], "value"); got != "4294967296" {
			t.Errorf("QUADER_STORAGE_SPOOL_MAX_BYTES of the worker = %q, want 4294967296 (6Gi - 2GiB)", got)
		}
	})
}

// TestR_VULN_025_ConfigurationPassesThrough (R-VULN-025): the vulnerabilities section is rendered into quader.yaml as set,
// and the binary's validator accepts it (the value set ci/monitoring.yaml is part of TestRenderedConfigurationPassesTheBinary).
func TestR_VULN_025_ConfigurationPassesThrough(t *testing.T) {
	t.Parallel()
	_, docs := render(t, []string{monitoringSet()}, "config.vulnerabilities.enforcement=report")
	var cfg map[string]any
	if err := yaml.Unmarshal([]byte(str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := str(cfg, "vulnerabilities", "enforcement"); got != "report" {
		t.Errorf("vulnerabilities.enforcement = %q", got)
	}
	if got := str(cfg, "vulnerabilities", "sources", "osv", "max_archive_size"); got != "1GiB" {
		t.Errorf("vulnerabilities.sources.osv.max_archive_size = %q", got)
	}
}
