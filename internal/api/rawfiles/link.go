package rawfiles

import (
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// LinkPrefix starts the link route (storage.md R-STOR-113): GET and HEAD of /files/-/<link>/<name> answer the one stored file the link
// opens to whoever holds it. "-" is no project key, so the route shares no address with a repository.
const LinkPrefix = "/files/-/"

// linkHeaders are set on every answer of the link route, the refusals included, before anything else is written: no page the file is
// opened from sends the link on as a referrer, no search engine indexes it, and no shared cache keeps it (R-STOR-113).
func linkHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", edge.LinkCacheControl)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
}

// linkRefusal is the one answer of a link that opens nothing (R-STOR-113, Q-STOR-537): an unknown, a revoked or a malformed link, one
// the endpoint does not accept, a name that is not the file's, a file that is gone, outside the repository's patterns or behind a
// check that refuses or waits, and a decision that refuses. It is the 404 of a missing resource, so it tells nothing apart.
func linkRefusal() error { return authz.NotFound() }

// masked is the request as the link route's answers name it: the path without the link, so that no problem echoes the secret in its
// instance, whatever the answer is.
func masked(r *http.Request) *http.Request {
	m := *r
	u := *r.URL
	u.Path, u.RawPath = LinkPrefix, ""
	m.URL = &u
	return &m
}

// linkAnswer is what the link route answers for an error of the files service or of the content response: a rate limit and an outage
// as what they are, as for every download, and everything else as the one refusal, the answers of the malware gate and the signature
// gate that wait for a check included: they name the repository and the path, and they tell a link that opens a file from one that
// opens none.
func linkAnswer(err error) error {
	e, ok := errs.As(err)
	switch {
	case !ok:
		return err
	case e.Kind == errs.RateLimited:
		return err
	case e.Kind == errs.Unavailable && e.Code != errs.CodeMalwareCheckPending && e.Code != errs.CodeSignatureCheckPending:
		return err
	}
	return linkRefusal()
}

// serveLink answers a request on the link route. The authentication stage read the link from the path and nothing else (R-AUTH-001):
// the principal is the link subject with the file it opens, or without one. The name after the link must be the file's own name; the
// file is then resolved and served as a GET of /files/ would resolve and serve it for the link subject, whose only read is that file
// (R-AUTHZ-044), so the exposure of the endpoint, a Bastion's distribution, the repository's patterns, the format's serve-time check,
// the malware gate, the vulnerability block, the signature gate and the download limits apply as for every download.
func (h *Handler) serveLink(w http.ResponseWriter, r *http.Request) {
	linkHeaders(w)
	m := masked(r)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		httpserver.Problem(w, m, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, "A link is only read.",
			errs.WithAllow(http.MethodGet, http.MethodHead)))
		return
	}
	p := caller.PrincipalFrom(r.Context())
	l := p.Credential.Link
	switch {
	case p.Kind != caller.KindLink || l == nil:
		httpserver.Problem(w, m, linkRefusal())
		return
	case l.Refusal == caller.LinkThrottled:
		// The address is in the failed-credential timeout (R-AUTH-038): no link was looked up.
		httpserver.Problem(w, m, errs.E(errs.RateLimited, errs.CodeRateLimited, "Too many rejected credentials from this address.",
			errs.WithRetryAfter(time.Minute)))
		return
	case l.Refusal == caller.LinkUnavailable:
		httpserver.Problem(w, m, errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "The link cannot be checked right now.",
			errs.WithRetryAfter(time.Second)))
		return
	case !l.Opens() || !namesFile(r.URL.EscapedPath(), l.Path):
		httpserver.Problem(w, m, linkRefusal())
		return
	}
	if h.svc == nil { // a replica without PostgreSQL or the object store
		httpserver.Problem(w, m, errs.E(errs.Unavailable, errs.CodeUnavailable, "The files service is not available on this replica.", errs.WithRetryAfter(time.Second)))
		return
	}
	caller, err := h.caller(r, l.Repo)
	if err != nil {
		httpserver.Problem(w, m, linkAnswer(err))
		return
	}
	if obs := bastionmain.ObserverFrom(r.Context()); obs != nil {
		// Through a Bastion the marking names the link's repository and marks the file a download like every file of /files/: the
		// class artifact, or handover for a forward that offered one and got it, Quader-Bastion-Counted, and the link subject the
		// authentication stage accepted (R-BAS-139). A Bastion keeps the answer and the bytes under the link's SHA-256.
		match := linkRoute(r, l.Repo)
		if _, err := obs.Matched(w, r, match); err != nil {
			httpserver.Problem(w, m, linkAnswer(err))
			return
		}
		caller = decided(obs, r, caller, match)
	}
	if charge := limits.FromContext(r.Context()); charge != nil {
		caller.Access = &refusedAccess{Access: caller.Access, charge: charge} // a refused decision is a refused request (R-LIM-008)
	}
	res, err := h.svc.Stat(r.Context(), caller, l.Repo, repository.Cleaned{Path: l.Path})
	if err == nil && (res.IsFolder || res.Item.ID != l.ItemID) {
		err = linkRefusal() // the path holds another item than the one the link was made for
	}
	if err != nil {
		httpserver.Problem(w, m, linkAnswer(err))
		return
	}
	var served func()
	if h.uses != nil {
		// The decision allowed the link's read and the path holds its item: the link opened its file, and only now is it marked
		// (Q-STOR-542), so a link whose creator may no longer read or deploy there never passes a throttled address.
		h.uses.Opened(r.Context(), linkSecretOf(r.URL.EscapedPath()))
		id := p.Credential.TokenID
		served = func() { h.uses.NoteUse(id) }
	}
	if err := h.serveFile(w, m, caller, res, served); err != nil {
		httpserver.Problem(w, m, linkAnswer(err))
	}
}

// linkRoute is the route a request on the link route is, as the marking stage sees it (R-BAS-013, R-BAS-139): a read of one stored
// file of the link's repository, a download.
func linkRoute(r *http.Request, key qname.Repo) bastionmain.RouteMatch {
	return bastionmain.RouteMatch{
		Format: bastionmain.FormatFiles, Repo: key, Method: r.Method, Name: "files.link", Kind: bastionmain.KindDownload, Action: authz.Read,
	}
}

// linkSecretOf is the link of an escaped path of the link route: the segment after the prefix, as the authentication stage read it.
func linkSecretOf(escaped string) string {
	secret, _, _ := strings.Cut(strings.TrimPrefix(escaped, LinkPrefix), "/")
	return secret
}

// namesFile reports whether the escaped path of the link route ends in exactly the name of the file at itemPath: one segment after the
// link, decoded once (R-ARCH-005). The name is there for the downloader and the file it saves; it is no part of the secret, but a name
// that is not the file's opens nothing, so that a link names its file wherever it is pasted.
func namesFile(escaped, itemPath string) bool {
	_, name, ok := strings.Cut(strings.TrimPrefix(escaped, LinkPrefix), "/")
	if !ok || name == "" || strings.Contains(name, "/") {
		return false
	}
	decoded, err := url.PathUnescape(name)
	return err == nil && decoded == path.Base(itemPath)
}
