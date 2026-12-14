package formats

import "time"

// DownloadGrants puts the download grant of endpoints.md R-EP-021 on a URL a format hands out for a route that declares
// [Route.DownloadGrant] (ADR-340): the client fetches that URL without its credential, so the URL carries a short-lived grant bound to
// the token that authenticated the request, to the URL's host and to its path. Host.DownloadGrants returns it.
type DownloadGrants interface {
	// URL returns rawURL, an absolute URL the format built with Host.Links, with the grant's query qdr_exp, qdr_tid and qdr_sig
	// appended, living as long as the request's route says (Route.DownloadGrantTTL, R-EP-023). A request that a PAT, a SAT or a CI
	// token authenticated through Authorization or the API-key header gets a grant. A registry token's request gets one on a route that
	// declares Route.RegistryTokenGrant, naming the credential the token narrows, and only for the request's own path: another path is
	// an error. An anonymous request, a session, a client certificate, a registry token elsewhere and a request that a grant
	// authenticated get rawURL unchanged, so the client fetches it as it fetched the answer. A URL that is not absolute is an error.
	URL(rq *Request, rawURL string) (string, error)
}

// NoDownloadGrants returns the grants of a host that has not wired them: every URL is returned unchanged.
func NoDownloadGrants() DownloadGrants { return noGrants{} }

type noGrants struct{}

var _ DownloadGrants = noGrants{}

// URL implements [DownloadGrants]: rawURL unchanged.
func (noGrants) URL(_ *Request, rawURL string) (string, error) { return rawURL, nil }

// UploadGrants puts the upload grant of ADR-486 on a URL a format hands out for a route that declares [Route.UploadGrant]: the client
// writes to that URL without its credential (a Hugging Face LFS object, formats/huggingface.md R-HF-028), so the URL carries a grant
// bound to the token that authenticated the request, to the URL's host and to its path, under the upload grant's own keys.
// Host.UploadGrants returns it.
type UploadGrants interface {
	// URL returns rawURL, an absolute URL the format built with Host.Links, with the grant's query appended, alive for the rest of an
	// upload session's life (storage.uploads.session_max_age, at most 24 hours) and never past the token's expiry, and that expiry. A
	// request that a PAT, a SAT or a CI token authenticated through Authorization or the API-key header gets a grant; every other
	// request (anonymous, a session, a registry token, a grant) gets rawURL unchanged and the zero time. A URL that is not absolute is an
	// error.
	URL(rq *Request, rawURL string) (string, time.Time, error)
}

// NoUploadGrants returns the upload grants of a host that has not wired them: every URL is returned unchanged.
func NoUploadGrants() UploadGrants { return noUploadGrants{} }

type noUploadGrants struct{}

var _ UploadGrants = noUploadGrants{}

// URL implements [UploadGrants]: rawURL unchanged.
func (noUploadGrants) URL(_ *Request, rawURL string) (string, time.Time, error) {
	return rawURL, time.Time{}, nil
}
