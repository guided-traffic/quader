//go:build chart

package chart_test

import (
	"slices"
	"strings"
	"testing"
)

// testRecipient has the form and the length of a public key that age-keygen -pq prints; it is no key.
var testRecipient = "age1pq1" + strings.Repeat("q", 1952)

// TestR_BAK_027_ChartKeys: the age recipients reach the backup pod only, from the values, a ConfigMap or a Secret; the age identity
// reaches the restore Job only, as a Secret, and adds --identity-file; without them nothing changes.
func TestR_BAK_027_ChartKeys(t *testing.T) {
	t.Parallel()
	const recipientsPath = "/etc/quader/backup-recipients"
	t.Run("without recipients and identity the Jobs mount no key and set no recipients file", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), backupSets(restoreSets()...)...)
		if hasMount(cronJobPod(docs), recipientsPath) || slices.Contains(envNames(cronJobPod(docs)), "QUADER_BACKUP_ENCRYPTION_RECIPIENTS_FILE") {
			t.Error("the backup pod mounts recipients nobody set")
		}
		if find(docs, "ConfigMap", "quader-backup-recipients") != nil || volumeNamed(restorePod(docs), "backup-identity") != nil {
			t.Error("a key object is rendered without values")
		}
		if slices.Contains(containerArgs(restorePod(docs)), "--identity-file") {
			t.Error("--identity-file without restore.identity")
		}
	})

	t.Run("recipients in the values become a ConfigMap that only the backup pod mounts, its path in the pod's environment", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), backupSets("backup.encryption.recipients={"+testRecipient+"}")...)
		cm := find(docs, "ConfigMap", "quader-backup-recipients")
		if got := str(cm, "data", "recipients.txt"); strings.TrimSpace(got) != testRecipient {
			t.Fatalf("recipients.txt = %q", got)
		}
		pod := cronJobPod(docs)
		if str(volumeNamed(pod, "backup-recipients"), "configMap", "name") != "quader-backup-recipients" || !hasMount(pod, recipientsPath) {
			t.Errorf("volumes %v, mounts %v", list(pod, "volumes"), mountPaths(pod))
		}
		var file string
		for _, e := range list(pod, "containers", "0", "env") {
			if str(e, "name") == "QUADER_BACKUP_ENCRYPTION_RECIPIENTS_FILE" {
				file = str(e, "value")
			}
		}
		if file != recipientsPath+"/recipients.txt" {
			t.Errorf("QUADER_BACKUP_ENCRYPTION_RECIPIENTS_FILE = %q", file)
		}
		for _, d := range docs {
			if str(d, "kind") == "Deployment" && hasMount(at(d, "spec", "template", "spec"), recipientsPath) {
				t.Errorf("Deployment %s mounts the recipients", str(d, "metadata", "name"))
			}
		}
	})

	t.Run("recipients from your ConfigMap or Secret", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), backupSets("backup.encryption.existingConfigMap=my-recipients")...)
		if got := str(volumeNamed(cronJobPod(docs), "backup-recipients"), "configMap", "name"); got != "my-recipients" {
			t.Errorf("configMap = %q", got)
		}
		if find(docs, "ConfigMap", "quader-backup-recipients") != nil {
			t.Error("the chart renders its ConfigMap beside the operator's")
		}
		_, docs = render(t, required(), backupSets("backup.encryption.existingSecret=my-recipients")...)
		if got := secretVolumes(cronJobPod(docs))["backup-recipients"]; got != "my-recipients" {
			t.Errorf("secret = %q", got)
		}
	})

	t.Run("two sources of recipients or a recipient that is no age public key fail the render", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), backupSets("backup.encryption.recipients={"+testRecipient+"}", "backup.encryption.existingSecret=s"),
			"backup.encryption.recipients and backup.encryption.existingSecret")
		for _, bad := range []string{"AGE-SECRET-KEY-PQ-1XYZ", "age1" + strings.Repeat("q", 58)} { // an identity, a classical recipient
			renderFails(t, required(), backupSets("backup.encryption.recipients={"+bad+"}"), "recipients")
		}
	})

	t.Run("the identity is a Secret of the restore Job only, and adds --identity-file", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), backupSets(restoreSets("restore.identity.existingSecret=quader-backup-identity", "backup.encryption.existingSecret=r")...)...)
		pod := restorePod(docs)
		if got := secretVolumes(pod)["backup-identity"]; got != "quader-backup-identity" {
			t.Errorf("identity volume = %q", got)
		}
		if got := strings.Join(containerArgs(pod), " "); got != "backup restore "+backupID+" --identity-file /var/run/secrets/quader/backup-identity/identity.txt" {
			t.Errorf("args = %q", got)
		}
		if hasMount(pod, recipientsPath) {
			t.Error("the restore Job mounts the recipients")
		}
		if volumeNamed(cronJobPod(docs), "backup-identity") != nil {
			t.Error("the backup pod mounts the identity, against R-BAK-028")
		}
	})
}
