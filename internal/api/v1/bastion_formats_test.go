package v1

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_BAS_129_TheFormatsDocumentNamesEveryFormatWithTheServersClients: the catalogue's document formats, built from this server's
// GET /api/v1/formats, holds every format of the registry in its order with its name and every client of its descriptor by the id
// a set-up document is named by and the server's name (bastion.md R-BAS-129, Q-BAS-590), so a Bastion's page Set up client offers the
// main installation's clients, and none where the server names none. The installation's base URL stays out. Milliseconds, a few
// kilobytes.
func TestR_BAS_129_TheFormatsDocumentNamesEveryFormatWithTheServersClients(t *testing.T) {
	s := newSetup(t, func(o *Options) { o.Access = allowAll{} }, authed)
	w := s.get("/api/v1/formats")
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	raw, err := catalogue.FormatsDocument(w.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "baseUrl") || strings.Contains(string(raw), "upstreamPresets") {
		t.Errorf("the document carries what only the main installation's forms read: %s", raw)
	}
	var doc iface.CatalogueFormatsDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	descriptors := formats.Descriptors()
	if len(doc.Formats) != len(descriptors) || len(descriptors) == 0 {
		t.Fatalf("%d formats in the document, %d registered", len(doc.Formats), len(descriptors))
	}
	for i, d := range descriptors {
		f := doc.Formats[i]
		if f.Name != string(d.ID) || f.DisplayName != d.DisplayName {
			t.Errorf("format %d is %s %q, want %s %q", i, f.Name, f.DisplayName, d.ID, d.DisplayName)
			continue
		}
		if len(f.Clients) != len(d.Clients) {
			t.Errorf("%s: %d clients, want %d", f.Name, len(f.Clients), len(d.Clients))
			continue
		}
		for j, c := range d.Clients {
			if f.Clients[j] != (iface.CatalogueClient{ID: c.ID, DisplayName: c.DisplayName}) {
				t.Errorf("%s client %d is %+v, want %s %q", f.Name, j, f.Clients[j], c.ID, c.DisplayName)
			}
		}
	}
}
