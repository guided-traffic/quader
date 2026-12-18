package rubygems

import (
	"context"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// handleSignin is POST api/v1/api_key, `gem signin` (R-GEMS-014, Q-GEMS-13): Quader has no password a client could exchange for a token,
// so the answer is 403 with the sentence that says where a token is made and where gem reads it, which gem prints.
func (f *Format) handleSignin(_ context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	links := rq.Host.Links(rq)
	where := "Create a token in your settings"
	if page := links.Page(tokensPage); page != "" {
		where = "Create a token at " + page
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden,
		where+" and set it as GEM_HOST_API_KEY, or write it to ~/.gem/credentials for "+links.Repository()+".")
}

// handleOwners is GET, POST and DELETE api/v1/gems/<name>/owners, `gem owner` (R-GEMS-014, Q-GEMS-13): Quader has no gem owners; who may
// publish a gem is decided by the repository's members and their roles. Every request answers 403 with the members page, the same
// whether the repository holds the gem or not.
func (f *Format) handleOwners(_ context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	repo := rq.Repo.Name
	detail := "Owners are the repository's members"
	if page := rq.Host.Links(rq).Page("projects/" + url.PathEscape(repo.Project) + "/repositories/" + url.PathEscape(repo.Key) + "/details"); page != "" {
		detail += ": " + page
	} else {
		detail += " of " + repo.String()
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, detail+".")
}
