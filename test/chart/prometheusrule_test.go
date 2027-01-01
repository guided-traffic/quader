//go:build chart

package chart_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type alertSeverity struct{ name, severity string }

// alertSeverities are the alerts the chart renders, in the order of templates/_rules.tpl, with their severity: every row of
// R-HA-045's table, and the alerts of the vulnerability scanning, the malware scanning, the signatures, the signing identity and the mirror.
func alertSeverities() []alertSeverity {
	return []alertSeverity{
		{"QuaderReplicasNotReady", "critical"},
		{"QuaderDatabaseUnreachable", "critical"},
		{"QuaderObjectStoreUnreachable", "critical"},
		{"QuaderObjectStoreConnectionUnreachable", "warning"},
		{"QuaderObjectStoreUnreachableSingleReplica", "warning"},
		{"QuaderStorageReplicationBacklog", "warning"},
		{"QuaderStorageCopyDamaged", "warning"},
		{"QuaderStorageScrubBehind", "warning"},
		{"QuaderStorageConnectionDetached", "warning"},
		{"QuaderStorageUnknownKey", "critical"},
		{"QuaderDatabasePoolSaturated", "warning"},
		{"QuaderControlConnectionWaits", "warning"},
		{"QuaderJobsStuck", "warning"},
		{"QuaderLeaseLost", "warning"},
		{"QuaderMixedVersions", "warning"},
		{"QuaderSpoolNearlyFull", "warning"},
		{"QuaderTLSCertificateExpiring", "warning"},
		{"QuaderTLSCertificateExpired", "critical"},
		{"QuaderTLSRevocationListStale", "warning"},
		{"QuaderClientCertificateExpiring", "warning"},
		{"QuaderUpstreamKeysExpiring", "warning"},
		{"QuaderVulnerabilityDataStale", "warning"},
		{"QuaderVulnerabilitySyncFailing", "warning"},
		{"QuaderVulnerabilityRecordsRejected", "warning"},
		{"QuaderVulnerabilityRecordsInvalid", "warning"},
		{"QuaderVulnerabilityMaliciousRecordRejected", "critical"},
		{"QuaderVulnerabilityClaimedNameMalicious", "critical"},
		{"QuaderVulnerabilityImageScansFailing", "warning"},
		{"QuaderVulnerabilityImageScannerUnavailable", "warning"},
		{"QuaderVulnerabilityEvaluationFailing", "warning"},
		{"QuaderVulnerabilitySyncWorkerLost", "warning"},
		{"QuaderMalwareFound", "warning"},
		{"QuaderMalwareDatabaseStale", "warning"},
		{"QuaderMalwareDatabaseMissing", "warning"},
		{"QuaderMalwareScannerUnavailable", "critical"},
		{"QuaderMalwareChecksOverdue", "warning"},
		{"QuaderMalwareBacklog", "warning"},
		{"QuaderSignatureInvalid", "warning"},
		{"QuaderSignatureBacklog", "warning"},
		{"QuaderSignatureTrustRootStale", "warning"},
		{"QuaderSignatureGatePending", "warning"},
		{"QuaderSigningIdentityExpiring", "warning"},
		{"QuaderSigningIdentityExpired", "critical"},
		{"QuaderSigningIdentityNotLoaded", "warning"},
		{"QuaderSigningBacklog", "warning"},
		{"QuaderMirrorFailing", "warning"},
		{"QuaderMirrorStale", "warning"},
		{"QuaderFetchQueueFull", "warning"},

		{"QuaderBlobMissing", "critical"},
		{"QuaderBlobCorrupt", "critical"},
		{"QuaderGCStale", "warning"},
		{"QuaderDeletionsPaused", "warning"},
		{"QuaderBackupCheckFailed", "critical"},
		{"QuaderDatabaseBaseBackupStale", "critical"},
		{"QuaderDatabaseRecoveryWindowShort", "warning"},
		{"QuaderDatabaseBaseBackupUnwatched", "warning"}, // value: baseBackupTimestamp
		{"QuaderDatabaseBaseBackupUnwatched", "warning"}, // value: firstRecoverabilityPoint
		{"QuaderRevocationJournalBacklog", "warning"},
		{"QuaderRevocationJournalQuarantined", "critical"},
		{"QuaderAuditEventsDropped", "critical"},
		{"QuaderLocalAdministratorSignedIn", "warning"},
		{"QuaderSecurityKeyCounterStalled", "critical"},
		{"QuaderValkeyUnavailable", "critical"},
		{"QuaderValkeyUnavailableSingleReplica", "warning"},
		{"QuaderValkeySentinelsDegraded", "warning"},
		{"QuaderValkeyFailoverFlapping", "warning"},
		{"QuaderValkeyPrimaryDisagreement", "critical"},
		{"QuaderBastionCallersPooled", "warning"},
		{"QuaderBastionCatalogueFailing", "warning"},
		{"QuaderBastionForbiddenBehaviour", "critical"},
		{"QuaderBastionSuspicious", "warning"},
		{"QuaderBastionAttackPassing", "warning"},
		{"QuaderBackupStale", "critical"},
		{"QuaderBackupFailed", "critical"},
		{"QuaderBackupRunningLong", "warning"},
		{"QuaderBackupGlobalHoldLong", "warning"},
		{"QuaderBackupSourceDamage", "critical"},
		{"QuaderBackupVerifyFindings", "critical"},
		{"QuaderBackupVerifyStale", "warning"},
		{"QuaderBackupTargetBehind", "critical"},
	}
}

// ruleName is the name of an alert, and with the label value name/value: two rules share the name QuaderDatabaseBaseBackupUnwatched.
func ruleName(r any) string {
	if v := str(r, "labels", "value"); v != "" {
		return str(r, "alert") + "/" + v
	}
	return str(r, "alert")
}

func renderedRules(t *testing.T, sets ...string) []any {
	t.Helper()
	_, docs := render(t, []string{monitoringSet()}, sets...)
	pr := find(docs, "PrometheusRule", "quader")
	if pr == nil {
		t.Fatal("no PrometheusRule")
	}
	return list(pr, "spec", "groups", "0", "rules")
}

// TestR_HA_045_PrometheusRule (R-HA-045) checks the PrometheusRule of the chart: every alert of the requirement's table is
// rendered with its severity and duration, reads a metric that code under internal/ registers (or kube-state-metrics), and has
// a rule test in which it fires and one in which it stays silent (deploy/helm/quader/tests/rules_test.yaml, run by
// TestR_VULN_024_PromtoolRules). The acceptance criteria that need a Prometheus scraping a running profile are the
// end-to-end suite's: the rule tests prove the expressions against given series, not that a stopped component produces them.
func TestR_HA_045_PrometheusRule(t *testing.T) {
	t.Parallel()
	t.Run("it is rendered when metrics.prometheusRule.enabled is true and carries the configured labels", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{monitoringSet()})
		pr := find(docs, "PrometheusRule", "quader")
		if pr == nil {
			t.Fatal("no PrometheusRule with metrics.prometheusRule.enabled: true")
		}
		if str(pr, "apiVersion") != "monitoring.coreos.com/v1" {
			t.Errorf("apiVersion = %q", str(pr, "apiVersion"))
		}
		if str(pr, "metadata", "labels", "release") != "kube-prometheus-stack" {
			t.Errorf("labels = %v, want release: kube-prometheus-stack from metrics.prometheusRule.labels", at(pr, "metadata", "labels"))
		}
		if str(pr, "metadata", "labels", "app.kubernetes.io/name") == "" {
			t.Errorf("the chart's own labels are missing: %v", at(pr, "metadata", "labels"))
		}
		if got := str(pr, "spec", "groups", "0", "name"); got != "quader" {
			t.Errorf("group name = %q, want the full name of the release", got)
		}
	})

	t.Run("it is not rendered when metrics.prometheusRule.enabled is false, whatever else is set", func(t *testing.T) {
		t.Parallel()
		out, _ := render(t, []string{monitoringSet()}, "metrics.prometheusRule.enabled=false")
		if strings.Contains(out, "kind: PrometheusRule") {
			t.Error("a PrometheusRule is rendered with metrics.prometheusRule.enabled: false")
		}
		out, _ = render(t, required())
		if strings.Contains(out, "kind: PrometheusRule") {
			t.Error("a PrometheusRule is rendered by the defaults")
		}
	})

	t.Run("the chart renders exactly these alerts with these severities", func(t *testing.T) {
		t.Parallel()
		want := alertSeverities()
		got := renderedRules(t)
		if len(got) != len(want) {
			t.Errorf("%d alerts rendered, want %d", len(got), len(want))
		}
		for i, w := range want {
			if i >= len(got) {
				t.Errorf("alert %s is not rendered", w.name)
				continue
			}
			if str(got[i], "alert") != w.name {
				t.Errorf("alert %d = %s, want %s", i, str(got[i], "alert"), w.name)
				continue
			}
			if sev := str(got[i], "labels", "severity"); sev != w.severity {
				t.Errorf("%s severity = %q, want %q", w.name, sev, w.severity)
			}
		}
	})

	t.Run("every alert has an expression, a summary and a description, and a duration only where the table has one", func(t *testing.T) {
		t.Parallel()
		forOf := map[string]string{
			"QuaderReplicasNotReady": "5m", "QuaderDatabaseUnreachable": "2m", "QuaderObjectStoreUnreachable": "2m",
			"QuaderObjectStoreUnreachableSingleReplica": "5m", "QuaderObjectStoreConnectionUnreachable": "2m",
			"QuaderStorageReplicationBacklog": "30m", "QuaderStorageCopyDamaged": "1h", "QuaderStorageScrubBehind": "6h",
			"QuaderStorageConnectionDetached": "15m", "QuaderStorageUnknownKey": "10m", "QuaderBlobCorrupt": "", "QuaderDatabasePoolSaturated": "10m", "QuaderControlConnectionWaits": "10m",
			"QuaderJobsStuck": "5m", "QuaderLeaseLost": "", "QuaderMixedVersions": "2h", "QuaderSpoolNearlyFull": "10m",
			"QuaderTLSCertificateExpiring": "1h", "QuaderTLSCertificateExpired": "", "QuaderTLSRevocationListStale": "15m", "QuaderClientCertificateExpiring": "1h", "QuaderUpstreamKeysExpiring": "1h",
			"QuaderFetchQueueFull": "15m", "QuaderBlobMissing": "", "QuaderGCStale": "1h", "QuaderDeletionsPaused": "", "QuaderValkeyUnavailable": "2m", "QuaderValkeyUnavailableSingleReplica": "5m",
			"QuaderValkeySentinelsDegraded": "5m", "QuaderValkeyFailoverFlapping": "", "QuaderValkeyPrimaryDisagreement": "5m", "QuaderBastionCallersPooled": "15m", "QuaderBastionCatalogueFailing": "3h",
			"QuaderBastionForbiddenBehaviour": "", "QuaderBastionSuspicious": "5m", "QuaderBastionAttackPassing": "5m",
			"QuaderBackupCheckFailed": "1h", "QuaderDatabaseBaseBackupStale": "1h", "QuaderDatabaseRecoveryWindowShort": "1h", "QuaderDatabaseBaseBackupUnwatched": "1h", "QuaderRevocationJournalBacklog": "15m", "QuaderRevocationJournalQuarantined": "", "QuaderAuditEventsDropped": "", "QuaderLocalAdministratorSignedIn": "", "QuaderSecurityKeyCounterStalled": "", "QuaderBackupStale": "", "QuaderBackupFailed": "", "QuaderBackupRunningLong": "",
			"QuaderBackupGlobalHoldLong": "30m", "QuaderBackupSourceDamage": "", "QuaderBackupVerifyFindings": "", "QuaderBackupVerifyStale": "",
			"QuaderBackupTargetBehind": "",
			// R-SIG-039's table and R-SIG-075's.
			"QuaderSignatureInvalid": "", "QuaderSignatureBacklog": "15m", "QuaderSignatureTrustRootStale": "1h", "QuaderSignatureGatePending": "15m",
			// R-SIG-057's table.
			"QuaderSigningIdentityExpiring": "1h", "QuaderSigningIdentityExpired": "", "QuaderSigningIdentityNotLoaded": "15m", "QuaderSigningBacklog": "15m",
		}
		for _, r := range renderedRules(t) {
			name := str(r, "alert")
			if str(r, "expr") == "" || str(r, "annotations", "summary") == "" || str(r, "annotations", "description") == "" {
				t.Errorf("%s: expr, summary or description is empty", name)
			}
			if want, ok := forOf[name]; ok && str(r, "for") != want {
				t.Errorf("%s: for = %q, want %q (R-HA-045's table)", name, str(r, "for"), want)
			}
		}
	})

	t.Run("the role regex of QuaderReplicasNotReady follows the full name and covers every role and pool Deployment", func(t *testing.T) {
		t.Parallel()
		_, docs := renderRelease(t, "acme", []string{monitoringSet()})
		pr := find(docs, "PrometheusRule", "acme-quader")
		if pr == nil {
			t.Fatal("no PrometheusRule for release acme (full name acme-quader)")
		}
		found := false
		for _, r := range list(pr, "spec", "groups", "0", "rules") {
			if str(r, "alert") != "QuaderReplicasNotReady" {
				continue
			}
			found = true
			want := `deployment=~"acme-quader-(api|packages|worker|vuln-scanner-grype|vuln-scanner-trivy|malware-scanner-clamav)(-.*)?"`
			if !strings.Contains(str(r, "expr"), want) {
				t.Errorf("expr = %q, want it to contain %s", str(r, "expr"), want)
			}
			if !strings.Contains(str(r, "expr"), `min by (deployment)`) {
				t.Errorf("expr = %q is not per Deployment", str(r, "expr"))
			}
		}
		if !found {
			t.Error("QuaderReplicasNotReady is not rendered")
		}
	})

	t.Run("every row of the table of R-HA-045 is rendered, with the expression the table gives", func(t *testing.T) {
		t.Parallel()
		exprs := map[string]string{}
		for _, r := range renderedRules(t) {
			name := ruleName(r)
			if _, twice := exprs[name]; twice {
				t.Errorf("%s is rendered twice with equal labels", name)
			}
			exprs[name] = str(r, "expr")
		}
		for name, want := range map[string]string{
			"QuaderBackupCheckFailed":       `min(quader_backup_check_ok{ namespace="default" }) == 0`,
			"QuaderDatabaseBaseBackupStale": `time() - (max(barman_cloud_cloudnative_pg_io_last_available_backup_timestamp{namespace="default"})) > 7200`,
			"QuaderDatabaseRecoveryWindowShort": `max((time() - (max by (pod) (barman_cloud_cloudnative_pg_io_first_recoverability_point{namespace="default"}))) < 7200 and ` +
				`(max by (pod) (barman_cloud_cloudnative_pg_io_first_recoverability_point{namespace="default"})) > ` +
				`min_over_time(((max by (pod) (barman_cloud_cloudnative_pg_io_first_recoverability_point{namespace="default"})) > 0)[8d:1h]))`,
			"QuaderDatabaseBaseBackupUnwatched/baseBackupTimestamp":      `absent(max(barman_cloud_cloudnative_pg_io_last_available_backup_timestamp{namespace="default"}))`,
			"QuaderDatabaseBaseBackupUnwatched/firstRecoverabilityPoint": `absent(max by (pod) (barman_cloud_cloudnative_pg_io_first_recoverability_point{namespace="default"}))`,
			"QuaderRevocationJournalBacklog":                             `max by (connection) (quader_revocation_journal_pending{ namespace="default" }) > 0`,
			"QuaderAuditEventsDropped":                                   `sum by (reason) (increase(quader_audit_events_dropped_total{ namespace="default" }[1h])) > 0`,
			"QuaderLocalAdministratorSignedIn":                           `sum(increase(quader_auth_attempts_total{ namespace="default",method="breakglass",outcome="success" }[1h])) > 0`,
			"QuaderObjectStoreUnreachable":                               `min(quader_storage_s3_circuit_open{ namespace="default" }) == 1`,
			"QuaderObjectStoreConnectionUnreachable": `min by (connection) (quader_storage_s3_circuit_open{ namespace="default" }) == 1 unless on () ` +
				`(min(quader_storage_s3_circuit_open{ namespace="default" }) == 1)`,
			"QuaderObjectStoreUnreachableSingleReplica": `max by (connection) (quader_storage_s3_circuit_open{ namespace="default" }) == 1 and ` +
				`min by (connection) (quader_storage_s3_circuit_open{ namespace="default" }) == 0`,
			"QuaderStorageReplicationBacklog": `max by (connection) (quader_storage_reconcile_queue_oldest_seconds{ namespace="default" }) > 3600 ` +
				`unless on (connection) (max by (connection) (quader_storage_connection_filling{ namespace="default" }) == 1)`,
			"QuaderStorageCopyDamaged":        `max by (connection) (quader_storage_copies{ namespace="default",state=~"missing|corrupt" }) > 0`,
			"QuaderStorageScrubBehind":        `max by (connection) (quader_storage_scrub_overdue_copies{ namespace="default" }) > 0`,
			"QuaderStorageConnectionDetached": `max by (connection) (quader_storage_connection_detached{ namespace="default" }) == 1`,
			"QuaderStorageUnknownKey":         `sum by (connection) (increase(quader_storage_encrypted_read_failures_total{ namespace="default",reason="unknown_key" }[5m])) > 0`,
			"QuaderBlobCorrupt":               `sum(increase(quader_storage_blobs_damaged_total{ namespace="default",status="corrupt" }[1h])) > 0`,
			"QuaderBackupFailed":              `max(quader_backup_last_failure_timestamp_seconds{ namespace="default" }) > (max(quader_backup_last_success_timestamp_seconds{ namespace="default" }) or vector(0))`,
		} {
			if exprs[name] != want {
				t.Errorf("%s: expr = %q, want %q", name, exprs[name], want)
			}
		}
	})

	t.Run("every metric an expression reads is a metric of the catalogue the binary exports, of kube-state-metrics or the backup tool's of values.yaml", func(t *testing.T) {
		t.Parallel()
		var backupTool []string
		for _, value := range []string{"baseBackupTimestamp", "firstRecoverabilityPoint"} {
			families := foreignFamilies(defaultRuleValue(t, value))
			if len(families) != 1 {
				t.Fatalf("the default of metrics.prometheusRule.%s reads %v, want one family", value, families)
			}
			backupTool = append(backupTool, families...)
		}
		// The families the binary registers, found by name in the Go sources: a rule that reads a name no code registers fails here.
		var src strings.Builder
		for _, dir := range []string{"internal"} {
			_ = filepath.WalkDir(filepath.Join(repoRoot, dir), func(path string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
					if b, rerr := os.ReadFile(path); rerr == nil {
						src.Write(b)
					}
				}
				return nil
			})
		}
		for _, r := range renderedRules(t) {
			for _, m := range foreignFamilies(str(r, "expr")) {
				if !slices.Contains(backupTool, m) {
					t.Errorf("%s reads %s, which neither Quader nor kube-state-metrics exports", str(r, "alert"), m)
				}
			}
			for _, m := range metricNames(str(r, "expr")) {
				if strings.HasPrefix(m, "kube_") {
					continue
				}
				// A histogram's series carry the suffixes _bucket, _count and _sum of the family the code registers.
				base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(m, "_bucket"), "_count"), "_sum")
				if !strings.Contains(src.String(), `"`+base+`"`) {
					t.Errorf("%s reads %s, which no code of internal/ registers", str(r, "alert"), base)
				}
			}
		}
	})

	t.Run("every label an expression selects on is a label the binary registers on that family", func(t *testing.T) {
		t.Parallel()
		// A selector on a label the family does not have matches no series in production, while a rule test fed with that label
		// passes (QuaderLocalAdministratorSignedIn once selected auth_method on quader_auth_attempts_total, whose label is method).
		// The families' label lists are read from the Go sources: the []string{…} that follows the family's name in its
		// registration. A family registered without such a list near its name is skipped; namespace and pod come from the scrape.
		var src strings.Builder
		_ = filepath.WalkDir(filepath.Join(repoRoot, "internal"), func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
				if b, rerr := os.ReadFile(path); rerr == nil {
					src.Write(b)
				}
			}
			return nil
		})
		code := src.String()
		checked := 0
		for _, r := range renderedRules(t) {
			for family, labels := range selectorLabels(str(r, "expr")) {
				if strings.HasPrefix(family, "kube_") {
					continue
				}
				registered, ok := registeredLabels(code, family)
				if !ok {
					continue
				}
				checked++
				for _, l := range labels {
					if l != "namespace" && l != "pod" && !slices.Contains(registered, l) {
						t.Errorf("%s selects %s on %s, whose labels are %v", str(r, "alert"), l, family, registered)
					}
				}
			}
		}
		if checked == 0 {
			t.Fatal("no selector was checked: the reading of the registrations found no label list")
		}
	})

	t.Run("disabledAlerts accepts the names of the table", func(t *testing.T) {
		t.Parallel()
		got := renderedRules(t, "metrics.prometheusRule.disabledAlerts={QuaderJobsStuck,QuaderGCStale,QuaderReplicasNotReady}")
		for _, r := range got {
			switch str(r, "alert") {
			case "QuaderJobsStuck", "QuaderGCStale", "QuaderReplicasNotReady":
				t.Errorf("%s is rendered although disabled", str(r, "alert"))
			}
		}
		if len(got) != len(alertSeverities())-3 {
			t.Errorf("%d alerts, want %d", len(got), len(alertSeverities())-3)
		}
	})

	t.Run("a name that is no alert is refused", func(t *testing.T) {
		t.Parallel()
		renderFails(t, []string{monitoringSet()}, []string{"metrics.prometheusRule.disabledAlerts={QuaderBackupCheckFaild}"}, "disabledAlerts", "QuaderBackupCheckFaild", "QuaderBackupCheckFailed")
	})

	t.Run("the backup alerts can be disabled one by one", func(t *testing.T) {
		t.Parallel()
		got := renderedRules(t, "metrics.prometheusRule.disabledAlerts={QuaderBackupStale,QuaderBackupGlobalHoldLong,QuaderRevocationJournalBacklog}")
		for _, r := range got {
			switch str(r, "alert") {
			case "QuaderBackupStale", "QuaderBackupGlobalHoldLong", "QuaderRevocationJournalBacklog":
				t.Errorf("%s is rendered although disabled", str(r, "alert"))
			}
		}
		if len(got) != len(alertSeverities())-3 {
			t.Errorf("%d alerts, want %d", len(got), len(alertSeverities())-3)
		}
	})
}

// TestR_HA_023_TheBaseBackupAlertsReadTheBackupToolsMetric (R-HA-023, R-HA-045): the alerts on PostgreSQL's base backups render for a
// declared recovery window, which is their bound: two rules read metrics.prometheusRule.baseBackupTimestamp, two
// metrics.prometheusRule.firstRecoverabilityPoint.
func TestR_HA_023_TheBaseBackupAlertsReadTheBackupToolsMetric(t *testing.T) {
	t.Parallel()
	const stale, short, unwatched = "QuaderDatabaseBaseBackupStale", "QuaderDatabaseRecoveryWindowShort", "QuaderDatabaseBaseBackupUnwatched"
	const noNewest, noOldest = unwatched + "/baseBackupTimestamp", unwatched + "/firstRecoverabilityPoint"
	of := func(rules []any) map[string]string {
		out := map[string]string{}
		for _, r := range rules {
			if name := str(r, "alert"); name == stale || name == short || name == unwatched {
				out[ruleName(r)] = str(r, "expr")
			}
		}
		return out
	}
	exprs := func(t *testing.T, sets ...string) map[string]string {
		t.Helper()
		return of(renderedRules(t, sets...))
	}

	t.Run("each renders with a declared window and the value it reads", func(t *testing.T) {
		t.Parallel()
		const newest, oldest = "metrics.prometheusRule.baseBackupTimestamp=", "metrics.prometheusRule.firstRecoverabilityPoint="
		for _, c := range []struct{ sets, want []string }{
			{nil, []string{noNewest, noOldest, stale, short}},
			{[]string{"config.backup.recovery_window=null"}, nil},
			{[]string{"config.backup.recovery_window=0"}, nil},
			{[]string{newest}, []string{noOldest, short}},
			{[]string{oldest}, []string{noNewest, stale}},
			{[]string{newest, oldest}, nil},
			{[]string{"metrics.prometheusRule.disabledAlerts={" + unwatched + "}"}, []string{stale, short}},
		} {
			got := slices.Collect(maps.Keys(exprs(t, c.sets...)))
			slices.Sort(got)
			slices.Sort(c.want)
			if !slices.Equal(got, c.want) {
				t.Errorf("%v renders %v, want %v", c.sets, got, c.want)
			}
		}
	})

	t.Run("they follow the window and do not depend on Quader's own backup", func(t *testing.T) {
		t.Parallel()
		got := exprs(t, "config.backup.recovery_window=168h", "config.backup.object_versioning=true", "backup.enabled=false")
		if !strings.HasSuffix(got[stale], " > 604800") || !strings.Contains(got[short], " < 604800 and ") || got[noNewest] == "" || got[noOldest] == "" {
			t.Errorf("expressions = %v, want the bound 604800 s", got)
		}
	})

	t.Run("an operator's expression stands in its rules, whatever characters it holds", func(t *testing.T) {
		t.Parallel()
		values := filepath.Join(t.TempDir(), "values.yaml")
		if err := os.WriteFile(values, []byte(`metrics:
  prometheusRule:
    baseBackupTimestamp: |
      max(backup_tool_last_success{job="db: main #1", cluster="{{ .Release.Name }}"})
    firstRecoverabilityPoint: |
      max by (pod) (backup_tool_oldest{job="db: main #1", cluster="{{ .Release.Name }}"})
`), 0o600); err != nil {
			t.Fatal(err)
		}
		_, docs := render(t, []string{monitoringSet(), values})
		const mine = `max(backup_tool_last_success{job="db: main #1", cluster="quader"})`
		const oldest = `max by (pod) (backup_tool_oldest{job="db: main #1", cluster="quader"})`
		got := of(list(find(docs, "PrometheusRule", "quader"), "spec", "groups", "0", "rules"))
		for name, want := range map[string]string{
			stale:    "time() - (" + mine + ") > 7200",
			noNewest: "absent(" + mine + ")",
			short:    "max((time() - (" + oldest + ")) < 7200 and (" + oldest + ") > min_over_time(((" + oldest + ") > 0)[8d:1h]))",
			noOldest: "absent(" + oldest + ")",
		} {
			if got[name] != want {
				t.Errorf("%s: expr = %q, want %q", name, got[name], want)
			}
		}
	})

	t.Run("a window the chart cannot read is refused by its name", func(t *testing.T) {
		t.Parallel()
		renderFails(t, []string{monitoringSet()}, []string{"config.backup.recovery_window=7d"}, "config.backup.recovery_window", "7d")
	})

	t.Run("the platform check names alerts the chart has", func(t *testing.T) {
		t.Parallel()
		raw, err := os.ReadFile(filepath.Join(repoRoot, "internal", "backup", "platform", "platform.go"))
		if err != nil {
			t.Fatal(err)
		}
		named := regexp.MustCompile(`Quader[A-Z][A-Za-z]+`).FindAllString(string(raw), -1)
		for _, want := range []string{stale, short, unwatched} {
			if !slices.Contains(named, want) {
				t.Errorf("platform.go does not name %s", want)
			}
		}
		for _, n := range named {
			if !slices.ContainsFunc(alertSeverities(), func(a alertSeverity) bool { return a.name == n }) {
				t.Errorf("platform.go names %s, which is no alert of the chart", n)
			}
		}
	})
}

// defaultRuleValue is the default of the string metrics.prometheusRule.<name> in values.yaml.
func defaultRuleValue(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(chartDir, "values.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]any
	if err := yaml.Unmarshal(raw, &values); err != nil {
		t.Fatal(err)
	}
	return str(values, "metrics", "prometheusRule", name)
}

// familyPattern is a metric with a selector, whoever exports it.
var familyPattern = regexp.MustCompile(`([a-zA-Z_:][a-zA-Z0-9_:]*)\{`)

// foreignFamilies are the metrics with a selector in expr that are neither Quader's nor kube-state-metrics'.
func foreignFamilies(expr string) []string {
	var out []string
	for _, m := range familyPattern.FindAllStringSubmatch(expr, -1) {
		if !strings.HasPrefix(m[1], "quader_") && !strings.HasPrefix(m[1], "kube_") {
			out = append(out, m[1])
		}
	}
	return out
}

// selectorPattern is a metric with its selector: the family and the text between the braces.
var selectorPattern = regexp.MustCompile(`\b(quader_[a-z0-9_]+|kube_[a-z0-9_]+)\{([^}]*)\}`)

// matcherPattern is one label matcher of a selector: its label name.
var matcherPattern = regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)\s*(=~|!~|!=|=)`)

// selectorLabels are the label names each family's selectors of expr match on.
func selectorLabels(expr string) map[string][]string {
	out := map[string][]string{}
	for _, m := range selectorPattern.FindAllStringSubmatch(expr, -1) {
		family := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(m[1], "_bucket"), "_count"), "_sum")
		for _, l := range matcherPattern.FindAllStringSubmatch(m[2], -1) {
			out[family] = append(out[family], l[1])
		}
	}
	return out
}

// registeredLabels reads the label list of a family's registration in code: the []string{…} that follows the quoted name before
// the next registration's name. ok is false when there is none there (a family without labels, or one built otherwise).
func registeredLabels(code, family string) ([]string, bool) {
	i := strings.Index(code, `Name: "`+family+`"`)
	if i < 0 {
		return nil, false
	}
	rest := code[i+len(family) : min(len(code), i+len(family)+800)]
	j := strings.Index(rest, "[]string{")
	if j < 0 {
		return nil, false
	}
	if k := strings.Index(rest, "Name:"); k >= 0 && k < j {
		return nil, false
	}
	end := strings.Index(rest[j:], "}")
	if end < 0 {
		return nil, false
	}
	var labels []string
	for _, f := range strings.Split(rest[j+len("[]string{"):j+end], ",") {
		if f = strings.Trim(strings.TrimSpace(f), `"`); f != "" {
			labels = append(labels, f)
		}
	}
	return labels, true
}

// metricNames returns the identifiers of an expression that look like a metric: they start with quader_ or kube_.
func metricNames(expr string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(expr, func(r rune) bool {
		return r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	}) {
		if strings.HasPrefix(f, "quader_") || strings.HasPrefix(f, "kube_") {
			out = append(out, f)
		}
	}
	return out
}
