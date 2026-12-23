//go:build chart

package chart_test

import (
	"slices"
	"strings"
	"testing"
)

// testPublicKey has the form of a line of quader backup keygen (example).
var testPublicKey = "quader-backup-public-key-v1:" + strings.Repeat("A", 2646) + "=="

// TestR_BAK_033_ChartSigning: the signing key reaches the backup pod only; whatever reads a backup finds the public keys in the
// configuration file; without a key nothing changes but the notes.
func TestR_BAK_033_ChartSigning(t *testing.T) {
	t.Parallel()
	const dir = "/var/run/secrets/quader/backup-signing"
	const trusted = "config.backup.signing.trusted_keys[0]="
	t.Run("the signing key is a Secret of the backup pod alone, the public key is in the configuration", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), backupSets(restoreSets("backup.signing.existingSecret=quader-backup-signing")...)...)
		pod := cronJobPod(docs)
		vol := volumeNamed(pod, "backup-signing")
		if str(vol, "secret", "secretName") != "quader-backup-signing" || str(vol, "secret", "items", "0", "key") != "signing.key" || !hasMount(pod, dir) {
			t.Errorf("volume %v, mounts %v", vol, mountPaths(pod))
		}
		var file string
		for _, e := range list(pod, "containers", "0", "env") {
			if str(e, "name") == "QUADER_BACKUP_SIGNING_KEY_FILE" {
				file = str(e, "value")
			}
		}
		if file != dir+"/signing.key" {
			t.Errorf("QUADER_BACKUP_SIGNING_KEY_FILE = %q", file)
		}
		holders := 0
		for _, d := range docs {
			for _, p := range []any{at(d, "spec", "template", "spec"), at(d, "spec", "jobTemplate", "spec", "template", "spec")} {
				if secretVolumes(p)["backup-signing"] != "" {
					holders++
				}
			}
		}
		if holders != 1 {
			t.Errorf("%d pods mount the signing key, want the backup's alone", holders)
		}
		if got := str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml"); !strings.Contains(got, testPublicKey) {
			t.Error("the configuration file lacks the trusted key")
		}
	})

	t.Run("without a key the backup pod mounts none, and the notes say what that means and how to make one", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), backupSets()...)
		if pod := cronJobPod(docs); hasMount(pod, dir) || slices.Contains(envNames(pod), "QUADER_BACKUP_SIGNING_KEY_FILE") {
			t.Error("the backup pod mounts a signing key nobody set")
		}
		notes := notesOf(t, required(), backupSets()...)
		for _, want := range []string{"not signed", "quader backup keygen", "config.backup.signing.trusted_keys"} {
			if !strings.Contains(notes, want) {
				t.Errorf("NOTES lacks %q:\n%s", want, notes)
			}
		}
		if notes := notesOf(t, required(), backupSets("backup.signing.existingSecret=s", trusted+testPublicKey)...); strings.Contains(notes, "not signed") {
			t.Errorf("NOTES calls a signed backup unsigned:\n%s", notes)
		}
	})

	t.Run("a signing key without its public key, and a trusted key that is none, fail the render", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), backupSets("backup.signing.existingSecret=s"), "config.backup.signing.trusted_keys", "backup.signing.existingSecret")
		renderFails(t, required(), backupSets(trusted+testPublicKey[:2000]), "config.backup.signing.trusted_keys[0]", "quader backup keygen")
		renderFails(t, required(), backupSets(trusted+"quader-backup-signing-key-v1:AAAA"), "config.backup.signing.trusted_keys[0]")
	})
}

// TestR_BAK_035_ChartRestore: a restore needs a trusted key, and the way round one names the one backup it is for.
func TestR_BAK_035_ChartRestore(t *testing.T) {
	t.Parallel()
	const none = "config.backup.signing.trusted_keys=null"
	renderFails(t, required(), restoreSets(none), "config.backup.signing.trusted_keys", "restore.acceptUnauthenticated", backupID)
	renderFails(t, required(), restoreSets("restore.acceptUnauthenticated=20260101T020000Z-0000"), "restore.acceptUnauthenticated", backupID)
	renderFails(t, required(), restoreSets("restore.extraArgs={--accept-unauthenticated}"), "restore.acceptUnauthenticated")
	_, docs := render(t, required(), restoreSets(none, "restore.acceptUnauthenticated="+backupID)...)
	if got := strings.Join(containerArgs(restorePod(docs)), " "); got != "backup restore "+backupID+" --accept-unauthenticated" {
		t.Errorf("args = %q", got)
	}
	// The value of a restore that is over says nothing about the next one, nor about an installation that restores nothing.
	_, docs = render(t, required(), backupSets("restore.acceptUnauthenticated="+backupID)...)
	if find(docs, "Job", "quader-restore") != nil {
		t.Error("restore.acceptUnauthenticated alone renders a restore")
	}
}
