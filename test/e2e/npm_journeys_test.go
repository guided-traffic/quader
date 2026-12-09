//go:build e2e

package e2e

import "testing"

// TestNPMJourneys_R_UI_047_PackagesSettingsAndMirror runs npm's browser journeys (web/e2e/formats/npm/packages.spec.ts) in npm's leg
// (Q-ARCH-1095): the published version in the packages list, its sanitized README and the configure snippets of the npm client matrix
// read back verbatim, the npm settings of the settings schema, and the Mirror group of a remote npm repository. The journey creates its
// repositories and publishes its version through the API.
func TestNPMJourneys_R_UI_047_PackagesSettingsAndMirror(t *testing.T) {
	runFormatJourney(t, "npm", "packages.spec.ts")
}
