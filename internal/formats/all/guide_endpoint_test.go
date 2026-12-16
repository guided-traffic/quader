package all

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_API_053_AnEndpointSectionSaysNothingWithoutExposureRules: the topic `endpoint` is what changes on an endpoint with exposure rules,
// so a section of it renders to nothing on an endpoint without them, where the guide then leaves it out (R-API-053); with rules it says
// something. Every registered format, every class and client it serves. Milliseconds, the templates only.
func TestR_API_053_AnEndpointSectionSaysNothingWithoutExposureRules(t *testing.T) {
	for _, f := range formats.List() {
		d := f.Descriptor()
		for _, sec := range f.Guide() {
			if sec.Topic != formats.GuideEndpoint {
				continue
			}
			for _, class := range []formats.Class{formats.Local, formats.Remote, formats.Virtual} {
				for _, c := range d.Clients {
					if !d.Supports(class) || !sec.AppliesTo(class, c.ID) {
						continue
					}
					for _, rules := range []bool{false, true} {
						data := formats.GuideData{
							SetupData: formats.SetupData{RegistryURL: "https://quader.example.com/", Repository: "web/r", Project: "web", Key: "r", RequiresAuth: true},
							Class:     class, Client: c.ID, TokenEnvVar: "QUADER_TOKEN", ExposureRules: rules,
						}
						text, err := formats.ExecuteGuide(sec, data)
						if err != nil {
							t.Fatalf("%s %s %s: %v", sec.ID, class, c.ID, err)
						}
						if empty := strings.TrimSpace(text) == ""; empty == rules {
							t.Errorf("%s, %s, %s, exposure rules %v: the section renders %q", sec.ID, class, c.ID, rules, text)
						}
					}
				}
			}
		}
	}
}
