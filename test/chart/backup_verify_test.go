//go:build chart

package chart_test

import (
	"slices"
	"strings"
	"testing"
)

func verifyPod(docs []doc) any {
	return at(find(docs, "CronJob", "quader-backup-verify"), "spec", "jobTemplate", "spec", "template", "spec")
}

// TestR_HA_060_BackupVerifyCronJob (R-HA-060, backup-and-restore.md R-BAK-019, Q-BAK-85): the CronJob <fullname>-backup-verify
// verifies the newest backup without a key, as a ServiceAccount of its own, with the replicas' database login and the target's reader,
// and holds nothing else: no key ring, no age identity, no Valkey, no object-store connection, no port.
func TestR_HA_060_BackupVerifyCronJob(t *testing.T) {
	t.Parallel()
	_, docs := render(t, required(), append(staticTarget(),
		"secrets.backupTargetReader.existingSecret=quader-backup-reader",
		"backup.encryption.recipients[0]=age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p",
		"backup.nodeSelector.pool=backup", "backup.verify.schedule=30 6 * * *",
	)...)
	cj := find(docs, "CronJob", "quader-backup-verify")
	if cj == nil {
		t.Fatal("no CronJob quader-backup-verify with backup.enabled")
	}
	pod := verifyPod(docs)

	t.Run("the command, the schedule, the failure policy and no listener", func(t *testing.T) {
		t.Parallel()
		if got := strings.Join(containerArgs(pod), " "); got != "backup verify --latest --trigger schedule" {
			t.Errorf("args = %q", got)
		}
		if str(cj, "spec", "schedule") != "30 6 * * *" || str(cj, "spec", "concurrencyPolicy") != "Forbid" || at(cj, "spec", "suspend") != false {
			t.Errorf("spec = %v", at(cj, "spec"))
		}
		rules := list(at(cj, "spec", "jobTemplate", "spec", "podFailurePolicy"), "rules")
		if len(rules) != 2 || str(rules[1], "onExitCodes", "containerName") != "backup-verify" {
			t.Fatalf("podFailurePolicy = %v", rules)
		}
		if got := intList(at(rules[1], "onExitCodes", "values")); !slices.Equal(got, []int{2, 5, 6}) {
			t.Errorf("exit codes = %v, want [2 5 6]: a finding or a configuration error does not change by retrying", got)
		}
		if at(pod, "containers", "0", "ports") != nil || at(pod, "containers", "0", "readinessProbe") != nil {
			t.Error("the verify pod opens a port or has a probe")
		}
		if !slices.Contains(envNames(pod), "QUADER_JOB_NAME") || slices.Contains(envNames(pod), "QUADER_BACKUP_ENCRYPTION_RECIPIENTS_FILE") {
			t.Errorf("env = %v", envNames(pod))
		}
		if str(pod, "nodeSelector", "pool") != "backup" {
			t.Errorf("the backup's placement values are not the verify pod's: %v", at(pod, "nodeSelector"))
		}
		if str(pod, "containers", "0", "resources", "requests", "cpu") != "250m" {
			t.Errorf("resources = %v", at(pod, "containers", "0", "resources"))
		}
	})

	t.Run("a ServiceAccount of its own without a token", func(t *testing.T) {
		t.Parallel()
		if str(pod, "serviceAccountName") != "quader-backup-verify" || at(pod, "automountServiceAccountToken") != false {
			t.Errorf("pod = %v / %v", at(pod, "serviceAccountName"), at(pod, "automountServiceAccountToken"))
		}
		sa := find(docs, "ServiceAccount", "quader-backup-verify")
		if sa == nil || at(sa, "automountServiceAccountToken") != false {
			t.Errorf("ServiceAccount = %v", sa)
		}
		_, d := render(t, required(), backupSets("backup.verify.serviceAccount.create=false", "backup.verify.serviceAccount.name=reader")...)
		if find(d, "ServiceAccount", "quader-backup-verify") != nil || str(verifyPod(d), "serviceAccountName") != "reader" {
			t.Errorf("an existing ServiceAccount: %v", str(verifyPod(d), "serviceAccountName"))
		}
	})

	t.Run("the replicas' login and the target's reader; no key ring, identity, recipients, Valkey or connection", func(t *testing.T) {
		t.Parallel()
		v := secretVolumes(pod)
		for _, want := range []string{"quader-db-app", "quader-backup-reader", "quader-backup-ca"} {
			if !slices.Contains(mapValues(v), want) {
				t.Errorf("the verify pod mounts %v, want %s among them", v, want)
			}
		}
		for _, no := range []string{"quader-db-backup", "quader-db-owner", "quader-backup-keys", "quader-s3", "quader-blob-read", "quader-valkey", "quader-encryption-keys"} {
			if slices.Contains(mapValues(v), no) {
				t.Errorf("the verify pod mounts %s", no)
			}
		}
		for _, p := range []string{"valkey", "encryption", "backup-identity", "s3-", "tls"} {
			if hasMount(pod, "/var/run/secrets/quader/"+p) {
				t.Errorf("the verify pod mounts %s: %v", p, mountPaths(pod))
			}
		}
		if hasMount(pod, "/etc/quader/backup-recipients") {
			t.Error("the verify pod mounts the age recipients")
		}
		// Without a reader the writer's keys; the restore Job takes the reader too.
		_, d := render(t, required(), staticTarget()...)
		if !slices.Contains(mapValues(secretVolumes(verifyPod(d))), "quader-backup-keys") {
			t.Errorf("without secrets.backupTargetReader: %v", secretVolumes(verifyPod(d)))
		}
		_, r := render(t, required(), append(staticTarget(), append(restoreSets(), "secrets.backupTargetReader.existingSecret=quader-backup-reader")...)...)
		if v := mapValues(secretVolumes(restorePod(r))); !slices.Contains(v, "quader-backup-reader") || slices.Contains(v, "quader-backup-keys") {
			t.Errorf("the restore Job reads the target with its reader: %v", v)
		}
	})

	t.Run("a NetworkPolicy that admits nothing", func(t *testing.T) {
		t.Parallel()
		np := find(docs, "NetworkPolicy", "quader-backup-verify")
		if np == nil || len(list(np, "spec", "ingress")) != 0 || !selects(at(np, "spec", "podSelector", "matchLabels"), podTemplateLabels(cj)) {
			t.Errorf("NetworkPolicy = %v", np)
		}
	})

	t.Run("suspended while a restore runs, and with backup.verify.suspend", func(t *testing.T) {
		t.Parallel()
		_, d := render(t, required(), restoreSets("backup.enabled=true")...)
		if at(find(d, "CronJob", "quader-backup-verify"), "spec", "suspend") != true {
			t.Error("the verify CronJob runs during a restore")
		}
		_, d = render(t, required(), backupSets("backup.verify.suspend=true")...)
		if at(find(d, "CronJob", "quader-backup-verify"), "spec", "suspend") != true {
			t.Error("backup.verify.suspend is not rendered")
		}
	})

	t.Run("nothing without the backup, and the schedule in the dialect of quader's parser", func(t *testing.T) {
		t.Parallel()
		_, d := render(t, required())
		if find(d, "CronJob", "quader-backup-verify") != nil || find(d, "ServiceAccount", "quader-backup-verify") != nil || find(d, "NetworkPolicy", "quader-backup-verify") != nil {
			t.Error("an object of the verification is rendered with the backup off")
		}
		renderFails(t, required(), backupSets("backup.verify.schedule=0 0 7 * * *"), "backup.verify.schedule", "6 fields")
	})
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
