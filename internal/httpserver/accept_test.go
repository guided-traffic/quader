package httpserver

import "testing"

// TestPrefersHTML: text/html is chosen by the Accept header, JSON otherwise (storage.md R-STOR-017, api-and-ui.md R-API-054). Unit,
// microseconds.
func TestPrefersHTML(t *testing.T) {
	for accept, want := range map[string]bool{
		"": false, "*/*": false, "application/json": false, "text/html": true,
		"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8": true,
		"application/json, text/html;q=0.5":                               false,
		"text/html;q=0.5, application/json":                               false,
		"text/html;q=0":                                                   false,
		"text/html;q=x":                                                   true,
	} {
		if got := PrefersHTML(accept); got != want {
			t.Errorf("PrefersHTML(%q) = %v, want %v", accept, got, want)
		}
	}
}
