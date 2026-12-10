package formats

import (
	"context"
	"net/http"
)

// RawDeployer is the optional interface of a Format whose repositories take a file through /files/ and turn it into the format's own
// publish (formats/npm.md R-NPM-036: a package tarball). The files handler hands a PUT into a repository of such a format to the format
// dispatcher, which decides and prepares it as it does a request of the format's own routes (a PUT of the kind Upload with the action
// deploy, served by a local repository: the coarse check, the repository's lifecycle, a virtual repository's deployment target, a remote
// one's 405), and answers in the shape of the files API. RawDeploy publishes the request's body and returns what it stored; it never
// writes the response itself. declared are the digests the client announced in Repr-Digest (storage.md R-STOR-004), which the spool
// checks. A format without it takes nothing through /files/ (storage.md R-STOR-007, architecture.md Q-ARCH-223).
type RawDeployer interface {
	RawDeploy(ctx context.Context, rq *Request, declared Digests) (Deployed, error)
}

// Deployed is what a [RawDeployer] stored: the canonical path of the file in the repository the request wrote to (rq.Repo), whether the
// deploy created it (false for a deploy that changed nothing, a retry acknowledged as the one that stored it), and the headers the
// format adds to the answer (npm's npm-notice).
type Deployed struct {
	Path    string
	Created bool
	Header  http.Header
}
