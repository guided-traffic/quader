package composer

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// rootDocument is packages.json (R-COMPOSER-002, Q-COMPOSER-5): no packages of its own, the address of every package's documents and
// the filter lists a remote's upstream announces. Nothing else: no notify-batch, search, list, providers-api, available-packages,
// providers-url or provider-includes. The member security-advisories comes with the advisories' answer (COMPOSER-6, R-COMPOSER-021).
type rootDocument struct {
	Packages    []string        `json:"packages"`
	MetadataURL string          `json:"metadata-url"`
	Filter      json.RawMessage `json:"filter,omitempty"`
}

// handleRoot is GET and HEAD of packages.json (R-COMPOSER-002): every address absolute, on the address the request came to, so that a
// Bastion's answer names the Bastion. A caller who may not read the repository was answered 401 or 404 by the coarse check before.
func (f *Format) handleRoot(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	repo := rq.Host.Links(rq).Repository()
	filter, err := filterMember(ctx, rq)
	if err != nil {
		return err
	}
	doc := rootDocument{Packages: []string{}, MetadataURL: repo + segDocuments + "/" + markerPackage + ".json", Filter: filter}
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return f.writeDoc(ctx, w, rq, body, stampKey(rq, repo, "root"), nil)
}

// handleAdvisories is POST and GET of the advisories' api-url (R-COMPOSER-021): the answer from Quader's advisory data comes with package
// COMPOSER-6; until then the root document names no api-url, and a direct request answers 404.
func (f *Format) handleAdvisories(context.Context, *formats.Request, http.ResponseWriter) error {
	return notFound("security advisories")
}
