//go:build e2e

package e2e

import "testing"

// TestNuGetJourneys_R_UI_047_SetupAndSettings runs NuGet's browser journeys (web/e2e/formats/nuget/repository.spec.ts) in NuGet's leg
// (Q-ARCH-1095): the page Set up client with the clients' snippets and the guide, and the NuGet settings of the settings schema. The
// journey creates its repositories through the API and publishes nothing.
func TestNuGetJourneys_R_UI_047_SetupAndSettings(t *testing.T) {
	runFormatJourney(t, "nuget", "repository.spec.ts")
}
