//go:build e2e

package e2e

import "testing"

// TestAnsibleJourneys_R_UI_047_SetupAndSettings runs the Ansible journeys of a repository's screens
// (web/e2e/formats/ansible/repository.spec.ts) in Ansible's leg (Q-ARCH-1095): the page Set up client without a token and the settings
// page's import tasks and tombstones. The journeys of the documentation, which need a collection the set published, run from
// TestAnsibleDocsJourney and TestAnsibleDocsRemoteScreens.
func TestAnsibleJourneys_R_UI_047_SetupAndSettings(t *testing.T) {
	runFormatJourney(t, "ansible", "repository.spec.ts")
}
