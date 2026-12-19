package catalogue

import (
	"bytes"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// FormatsDocument is the catalogue's document of the main installation's formats (R-BAS-103, R-BAS-129, Q-BAS-590): the anonymous
// answer of GET /api/v1/formats read into [iface.CatalogueFormatsDocument], every format in the answer's order with the members a
// visitor's page reads, and nothing else of the answer (the presets, the defaults, the settings' schema, the installation's base URL).
// No answer (nil) is a document without a format. Every list is written, [] where it is empty.
func FormatsDocument(answer []byte) ([]byte, error) {
	var doc iface.CatalogueFormatsDocument
	if len(answer) > 0 {
		dec := json.NewDecoder(bytes.NewReader(answer))
		if err := dec.Decode(&doc); err != nil {
			return nil, err
		}
	}
	if doc.Formats == nil {
		doc.Formats = []iface.CatalogueFormat{}
	}
	for i := range doc.Formats {
		f := &doc.Formats[i]
		if f.Classes == nil {
			f.Classes = []string{}
		}
		if f.Clients == nil {
			f.Clients = []iface.CatalogueClient{}
		}
		if f.SignatureKinds == nil {
			f.SignatureKinds = []iface.CatalogueSignatureKind{}
		}
	}
	return json.Marshal(doc)
}
