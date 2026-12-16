package config

import (
	"strings"
	"testing"
)

// TestR_AGENT_020_TheDocsSearchCAStandsOnlyBesideAnHTTPSAddress: the bundle verifies agent.docs_search_url alone, so without an https
// address it is a mistake the start names.
func TestR_AGENT_020_TheDocsSearchCAStandsOnlyBesideAnHTTPSAddress(t *testing.T) {
	for _, c := range []struct {
		name string
		env  []string
		bad  bool
	}{
		{"with an https address", []string{"QUADER_AGENT_DOCS_SEARCH_URL=https://docs-search.quader.svc:8443/mcp", "QUADER_AGENT_DOCS_SEARCH_CA_FILE=/var/run/secrets/quader/docs-search-ca/ca.crt"}, false},
		{"without an address", []string{"QUADER_AGENT_DOCS_SEARCH_CA_FILE=/var/run/secrets/quader/docs-search-ca/ca.crt"}, true},
		{"beside an http address", []string{"QUADER_AGENT_DOCS_SEARCH_URL=http://127.0.0.1:8080/mcp", "QUADER_AGENT_DOCS_SEARCH_CA_FILE=/var/run/secrets/quader/docs-search-ca/ca.crt"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := loadWith(t, c.env...)
			switch {
			case c.bad && (err == nil || !strings.Contains(err.Error(), "agent.docs_search_ca_file")):
				t.Fatalf("not refused on agent.docs_search_ca_file: %v", err)
			case !c.bad && err != nil:
				t.Fatalf("refused: %v", err)
			}
		})
	}
}
