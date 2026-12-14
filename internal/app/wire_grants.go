package app

import (
	"net/http"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/auth/downloadgrant"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// downloadGrants is the signer of the download grants (endpoints.md R-EP-021, ADR-340): its keys derived from the replica's key ring
// with the info "quader download-grant v1", its lifetime server.download_grant_ttl. The authentication stage verifies with it and the
// format host mints with it; both build it from the same ring, so the two agree. nil for an area built without a ring (a test).
func (a *App) downloadGrants() (*downloadgrant.Signer, error) {
	ring := part[keysArea](a.parts).ring
	if ring == nil {
		return nil, nil
	}
	return downloadgrant.NewSigner(ring, a.cfg.Server.DownloadGrantTTL, nil)
}

// grantHost is the host name a request's grant is checked against: the host of the response base URL the chain resolved for the
// request's endpoint and host (R-EP-003), which the format built the URL on (Host.Links).
func grantHost(r *http.Request) string {
	u, err := url.Parse(httpserver.InfoFrom(r.Context()).BaseURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// downloadGrantRoute tells the stage which requests reach a format route that declares the download grant (R-EP-021): the dispatcher's
// own match, as for the API-key header.
func (a *App) downloadGrantRoute() func(*http.Request) bool {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	return disp.DownloadGrantRoute
}

// uploadGrants is the signer of the upload grants (ADR-486): its keys derived from the replica's key ring with the info
// "quader upload-grant v1", its lifetime storage.uploads.session_max_age, at most 24 hours: a grant lives as long as the upload
// session its URL writes into may. The stage verifies with it and the format host mints with it. nil for an area built without a ring.
func (a *App) uploadGrants() (*downloadgrant.Signer, error) {
	ring := part[keysArea](a.parts).ring
	if ring == nil {
		return nil, nil
	}
	ttl := max(min(a.cfg.Storage.Uploads.SessionMaxAge, downloadgrant.MaxUploadTTL), time.Second)
	return downloadgrant.NewUploadSigner(ring, ttl, nil)
}

// uploadGrantRoute tells the stage which requests reach a format route that declares the upload grant (ADR-486): the dispatcher's own
// match.
func (a *App) uploadGrantRoute() func(*http.Request) bool {
	disp := part[formatHostArea](a.parts).disp
	if disp == nil {
		return nil
	}
	return disp.UploadGrantRoute
}
