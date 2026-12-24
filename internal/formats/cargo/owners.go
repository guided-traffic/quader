package cargo

import (
	"context"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// tokensPage is the screen of a person's tokens, below the web interface's locale: GET me redirects to it, so that the URL `cargo login`
// prints opens the place a token is made (R-CARGO-014).
const tokensPage = "user-settings/tokens"

// handleOwners is GET, PUT and DELETE api/v1/crates/<name>/owners (R-CARGO-014, Q-CARGO-13): Quader has no crate owners; who may publish a
// crate is decided by the repository's members and their roles. Every request answers 403 with a detail that says so and names the
// repository's members, which `cargo owner` prints.
func (f *Format) handleOwners(_ context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	repo := rq.Repo.Name
	detail := "Quader has no crate owners: who may publish " + rq.Params.Get(paramCrate) + " is decided by the members of " + repo.String()
	if page := rq.Host.Links(rq).Page("projects/" + url.PathEscape(repo.Project) + "/repositories/" + url.PathEscape(repo.Key) + "/details"); page != "" {
		detail += ", " + page
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, detail+".")
}
