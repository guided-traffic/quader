package cargo

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
)

// levelPublic is the visibility of a repository whose artifacts anyone reads (authorization.md R-AUTHZ-033).
const levelPublic = "public"

// registryConfig is a registry's config.json (R-CARGO-003): where Cargo downloads a .crate, the base of the web API, and whether Cargo
// sends its token on every read.
type registryConfig struct {
	DL           string `json:"dl"`
	API          string `json:"api"`
	AuthRequired bool   `json:"auth-required"`
}

// handleConfig is GET and HEAD of config.json (R-CARGO-003, Q-CARGO-3, Q-CARGO-4): dl names the storage path of a .crate with Cargo's
// markers, api the repository without its last slash, so that `<api>/api/v1/…` and `<api>/me` fall below it; both on the base URL of the
// endpoint the request came on. auth-required is true unless the repository's visibility is public: a private or internal repository is
// read by Cargo with its token. A caller who may not read the repository was answered 401 or 404 by the coarse check before.
func (f *Format) handleConfig(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	repo := rq.Host.Links(rq).Repository()
	body, err := json.Marshal(registryConfig{
		DL:           repo + "crates/{crate}/{crate}-{version}.crate",
		API:          strings.TrimSuffix(repo, "/"),
		AuthRequired: rq.Repo.Visibility.Artifacts != levelPublic,
	})
	if err != nil {
		return err
	}
	return writeDoc(w, rq, mediaJSON, body, time.Time{})
}
