//go:build e2e

package e2e

import "testing"

// TestDebJourneys_R_UI_047_KeysIndexesSettingsAndSetup runs Debian's browser journeys (web/e2e/formats/deb/repository.spec.ts) in
// Debian's leg (Q-ARCH-1095): the signing key panel's rotation, the section Indexes, the creation form and the settings, and the page
// Set up client. The journey creates its repositories through the API and uploads nothing.
func TestDebJourneys_R_UI_047_KeysIndexesSettingsAndSetup(t *testing.T) {
	runFormatJourney(t, "deb", "repository.spec.ts")
}
