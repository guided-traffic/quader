package ollama

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// handleBlobGet is GET and HEAD of a blob of a name (R-OLL-003, R-OLL-007): a config, a layer or a list's child, served from the item
// store as application/octet-stream with its length and its digest; a request with Range is answered with the part (R-STOR-012). A
// digest outside the grammar names no blob. A remote repository answers from its upstream (remote_handlers.go), a virtual one from its
// members (virtual.go). On the bound host, where Ollama calls, a GET without Range answers 200 with the body and the Location Ollama
// reads the parts from (discoveryLocation), in every class. By path the answer has none: that address is for tools and tests, which send their credential with every request
// (R-OLL-001). A Bastion, which serves the bound host as its repository (bastion.md R-BAS-057), passes the Location to the one reader
// it names and keeps it in no entry, and reads the grant in it as a credential of its own (Q-BAS-563).
func (f *Format) handleBlobGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.Repo.Class {
	case formats.Remote:
		return f.remoteBlobGet(ctx, rq, w)
	case formats.Virtual:
		return f.virtualBlobGet(ctx, rq, w)
	}
	name, digest := rq.Params.Get(paramName), rq.Params.Get(paramDigest)
	if !ValidDigest(digest) {
		return errBlobUnknown()
	}
	path := BlobPath(name, digest)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: name, Path: path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	location, err := discoveryLocation(rq)
	if err != nil {
		return err
	}
	return serveStoredAt(ctx, rq, w, path, blobContentType, location, errBlobUnknown)
}

// discoveryLocation is the Location of a blob's answer: blobLocation for Ollama's discovery, a GET without Range on the bound host, and
// none for every other request.
func discoveryLocation(rq *formats.Request) (string, error) {
	if !rq.Endpoint.Bound || rq.Method != http.MethodGet || rq.Header.Get("Range") != "" {
		return "", nil
	}
	return blobLocation(rq)
}

// blobLocation is the Location of a blob's GET (R-OLL-007, Q-OLL-5): the URL of the request itself on the response base URL, which
// Ollama sends its parts to without Authorization, so it carries what authorizes them. A request a grant authenticated keeps its URL
// with that grant; every other one gets a grant of its credential through the host (R-EP-021, R-EP-023): a Quader token's own, a
// registry token's for the credential it narrows, the Ollama key, and none for an anonymous reader of a public repository. The
// request's own path is the URL, not one built from the folded name: a registry token's grant covers that path alone (R-EP-023), and
// Ollama may write a name in another case.
func blobLocation(rq *formats.Request) (string, error) {
	u := rq.Host.Links(rq).Base() + rq.URL.EscapedPath()
	if grantAuthenticated(rq) {
		return u + "?" + rq.URL.RawQuery, nil
	}
	return rq.Host.DownloadGrants().URL(rq, u)
}

// grantAuthenticated reports a request whose credential is the download grant in its query: the authentication stage reads the grant
// only on a request without Authorization, and refuses one that does not verify on a route that declares it (R-EP-021).
func grantAuthenticated(rq *formats.Request) bool {
	return rq.Header.Get("Authorization") == "" && rq.URL.Query().Has("qdr_sig")
}
