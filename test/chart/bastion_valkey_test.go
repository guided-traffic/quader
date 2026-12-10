//go:build chart

package chart_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bstNotes renders the text of NOTES.txt (the template quader-bastion.notes) through a ConfigMap in a copy of the chart, since
// helm template does not print NOTES.txt.
func bstNotes(t *testing.T, files []string, sets ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "quader-bastion")
	copyDir(t, bastionDir(), dir)
	probe := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: notes\ndata:\n  notes: |\n{{ include \"quader-bastion.notes\" . | indent 4 }}\n"
	if err := os.WriteFile(filepath.Join(dir, "templates", "notes-probe.yaml"), []byte(probe), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"template", bastionRelease, dir, "--show-only", "templates/notes-probe.yaml", "--namespace", "default"}
	for _, f := range files {
		args = append(args, "-f", f)
	}
	for _, s := range sets {
		args = append(args, "--set", s)
	}
	out, stderr, err := helm(t, args...)
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	return out
}

// TestR_BAS_034_AValkeyNeedsItsPassword (R-BAS-034, Q-BAS-538): while config.valkey.mode is not none the render fails without
// secrets.valkey.existingSecret and names it; with the Secret it renders and mounts the password; without Valkey nothing is required
// and nothing is mounted.
func TestR_BAS_034_AValkeyNeedsItsPassword(t *testing.T) {
	t.Parallel()
	t.Run("refused without the Secret, in both modes", func(t *testing.T) {
		t.Parallel()
		bstFails(t, []string{bastionSet("bucket-valkey")}, []string{"secrets.valkey.existingSecret="}, "secrets.valkey.existingSecret", "config.valkey.mode")
		standalone := []string{"config.valkey.mode=standalone", "config.valkey.address=v:6379", "highAvailability.enforce=false", "secrets.signingKey.existingSecret=k"}
		bstFails(t, bstRequired(), standalone, "secrets.valkey.existingSecret")
	})
	t.Run("rendered with it, the password mounted", func(t *testing.T) {
		t.Parallel()
		_, docs := bstRender(t, []string{bastionSet("bucket-valkey")})
		if got := at(bstConfig(t, docs), "valkey", "password_file"); got != "/var/run/secrets/quader/valkey/password" {
			t.Errorf("valkey.password_file = %v", got)
		}
		if got := str(volumeNamed(at(bstWorkload(t, docs), "spec", "template", "spec"), "secret-valkey"), "secret", "secretName"); got != "quader-bastion-valkey-password" {
			t.Errorf("the Valkey Secret mounted = %q", got)
		}
	})
	t.Run("nothing required without Valkey", func(t *testing.T) {
		t.Parallel()
		_, docs := bstRender(t, bstRequired(), "secrets.valkey.existingSecret=")
		if at(bstConfig(t, docs), "valkey", "password_file") != nil {
			t.Error("valkey.password_file is rendered without Valkey")
		}
	})
}

// TestR_BAS_041_TheRefusedValkeyAlertIsRenderedWithValkey (R-BAS-041, R-BAS-136): QuaderBastionValkeyRefused exists only with
// Valkey, critical, on quader_bastion_shared_state{state="refused"}, and QuaderBastionValkeyUnavailable is silenced by it. What
// the expressions do is tested with promtool (TestR_BAS_041_PromtoolRules).
func TestR_BAS_041_TheRefusedValkeyAlertIsRenderedWithValkey(t *testing.T) {
	t.Parallel()
	rules := func(t *testing.T, files []string, sets ...string) map[string]doc {
		t.Helper()
		_, docs := bstRender(t, files, sets...)
		out := map[string]doc{}
		for _, r := range list(find(docs, "PrometheusRule", bastionRelease), "spec", "groups", "0", "rules") {
			if m, ok := r.(map[string]any); ok {
				out[str(m, "alert")] = m
			}
		}
		return out
	}
	t.Run("with Valkey", func(t *testing.T) {
		t.Parallel()
		got := rules(t, []string{bastionSet("bucket-valkey")})
		refused := got["QuaderBastionValkeyRefused"]
		if refused == nil {
			t.Fatal("QuaderBastionValkeyRefused is not rendered with Valkey")
		}
		if !strings.Contains(str(refused, "expr"), `quader_bastion_shared_state{ namespace="default",service="quader-bastion-ops",state="refused" }`) {
			t.Errorf("QuaderBastionValkeyRefused expr = %q", str(refused, "expr"))
		}
		if str(refused, "labels", "severity") != "critical" {
			t.Errorf("QuaderBastionValkeyRefused severity = %q", str(refused, "labels", "severity"))
		}
		if !strings.Contains(str(got["QuaderBastionValkeyUnavailable"], "expr"), `unless max(quader_bastion_shared_state{`) {
			t.Errorf("QuaderBastionValkeyUnavailable is not silenced while refused: %q", str(got["QuaderBastionValkeyUnavailable"], "expr"))
		}
	})
	t.Run("without Valkey neither Valkey alert", func(t *testing.T) {
		t.Parallel()
		got := rules(t, bstRequired(), "metrics.prometheusRule.enabled=true")
		for _, n := range []string{"QuaderBastionValkeyRefused", "QuaderBastionValkeyUnavailable"} {
			if got[n] != nil {
				t.Errorf("%s is rendered without Valkey", n)
			}
		}
	})
}

// TestR_BAS_034_TheNotesSayWhetherTheLimitsAreShared (R-BAS-034): the notes say whether the replicas share their limits, and
// without Valkey which part of every figure each replica holds.
func TestR_BAS_034_TheNotesSayWhetherTheLimitsAreShared(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files []string
		sets  []string
		want  string
	}{
		{"two replicas without Valkey", bstRequired(), nil, "Valkey          none; each of the 2 replicas holds half of every figure"},
		{"three replicas without Valkey", bstRequired(), []string{"replicaCount=3"}, "each of the 3 replicas holds 1/3 of every figure"},
		{"one replica without Valkey", bstRequired(), []string{"replicaCount=1", "highAvailability.enforce=false"}, "none; the one replica holds every figure"},
		{"with Valkey", []string{bastionSet("bucket-valkey")}, nil, "Valkey          sentinel; the replicas share their limits and blocks"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := bstNotes(t, c.files, c.sets...); !strings.Contains(got, c.want) {
				t.Errorf("the notes lack %q:\n%s", c.want, got)
			}
		})
	}
	if got := bstNotes(t, []string{bastionSet("bucket-valkey")}); !strings.Contains(got, "QuaderBastionValkeyRefused") {
		t.Errorf("the notes with Valkey do not name the refusal:\n%s", got)
	}
}
