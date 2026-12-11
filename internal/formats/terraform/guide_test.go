package terraform

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_TF_012_TheTokensHeadingNamesTheChosenClient: the guide's section of the token is one per client, so that its heading names the
// client the reader chose; every other section is the same for both (R-UI-049). Milliseconds.
func TestR_TF_012_TheTokensHeadingNamesTheChosenClient(t *testing.T) {
	for client, want := range map[string]string{ClientTerraform: "Give Terraform a token", ClientTofu: "Give OpenTofu a token"} {
		var titles []string
		for _, s := range (Format{}).Guide() {
			if s.Topic == formats.GuideAuthenticate && s.AppliesTo(formats.Local, client) {
				titles = append(titles, s.Title)
			}
		}
		if !slices.Equal(titles, []string{want}) {
			t.Errorf("%s: the token's sections are %q, want %q", client, titles, want)
		}
	}
}
