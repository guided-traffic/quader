//go:build chart

package chart_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestR_HA_029_ARefusedDurationNamesItsSetting: a duration the chart cannot count in whole seconds is refused with the setting it stands
// in. The schema refuses config.vulnerabilities.stale_after and config.health.shutdown_drain_delay before, by their path.
func TestR_HA_029_ARefusedDurationNamesItsSetting(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"config.backup.expected_interval", "config.backup.verify_expected_interval", "config.malware.database.stale_after",
		"config.malware.scanner.scan_timeout",
	} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			renderFails(t, required(), []string{key + "=1500ms", "metrics.prometheusRule.enabled=true"},
				"quader: "+key+` "1500ms" is not a duration of whole hours, minutes and seconds`)
		})
	}
}

// TestR_EP_010_AnEmptyListOfTokenTypesIsRefusedAtHelm: the schema refuses the list the server refuses at its start, for a further endpoint
// and for the default one, and takes a list of one.
func TestR_EP_010_AnEmptyListOfTokenTypesIsRefusedAtHelm(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"default", "customers"} {
		for _, types := range []string{"[]", "[pat]"} {
			// A file, since --set has no way to write an empty list.
			file := filepath.Join(t.TempDir(), "values.yaml")
			if err := os.WriteFile(file, []byte("endpoints: {"+name+": {auth: {tokenTypes: "+types+", boundTokensOnly: false}}}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			files := append(endpointsSet(), file)
			if types == "[]" {
				renderFails(t, files, nil, "/endpoints/"+name+"/auth/tokenTypes", "minItems")
			} else {
				render(t, files)
			}
		}
	}
}

// TestR_BAS_093_TheNotesPointAtTheRegistrationForLimitsAndBlocking: the Bastion's limits and its blocking are set in its registration, so
// the install notes name no key of the chart for them.
func TestR_BAS_093_TheNotesPointAtTheRegistrationForLimitsAndBlocking(t *testing.T) {
	t.Parallel()
	notes := bstNotes(t, bstRequired(), "ingress.enabled=true")
	for _, moved := range []string{"config.bastion.limits", "config.bastion.blocking"} {
		if strings.Contains(notes, moved) {
			t.Errorf("the notes name %s:\n%s", moved, notes)
		}
	}
	if !strings.Contains(notes, "set in its registration at the main installation") {
		t.Errorf("the notes do not say where the limits are set:\n%s", notes)
	}
}
