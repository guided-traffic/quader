package v1

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/config"
)

// TestR_EP_016_AnEndpointsConfigurationNamesTheWebInterfaceItsLinksName: the configuration of GET /api/v1/endpoints carries
// uiBaseUrl (Q-EP-114): the default endpoint its own base URL, a further endpoint without ui_base_url server.base_url, one with an
// origin that origin, and one whose ui_base_url is empty null. Unit tier, the resolved configuration in memory, microseconds.
func TestR_EP_016_AnEndpointsConfigurationNamesTheWebInterfaceItsLinksName(t *testing.T) {
	ui, none := "https://ui.example.com", ""
	srv := config.Server{BaseURL: "https://quader.example.com", Endpoints: map[string]config.Endpoint{
		"inherit": {Listen: ":8443", BaseURL: "https://inherit.example.com"},
		"named":   {Listen: ":8444", BaseURL: "https://named.example.com", UIBaseURL: &ui},
		"sealed":  {Listen: ":8445", BaseURL: "https://sealed.example.com", UIBaseURL: &none},
	}}
	s := &Server{}
	want := map[string]any{
		"default": "https://quader.example.com",
		"inherit": "https://quader.example.com",
		"named":   ui,
		"sealed":  nil,
	}
	for _, e := range srv.ResolveEndpoints() {
		raw, err := json.Marshal(s.configurationOf(e))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		got, present := doc["uiBaseUrl"]
		if !present || got != want[e.Name] {
			t.Errorf("%s: uiBaseUrl %v (present %v), want %v", e.Name, got, present, want[e.Name])
		}
	}
}
