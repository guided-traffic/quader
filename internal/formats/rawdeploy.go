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
// format adds to the answer (npm's npm-notice). A deploy that stored no item says what it took instead: a checksum file beside the file at
// Path (Checksum), answered as /files/ answers one (storage.md R-STOR-010), or a body the format takes and discards (Discarded, Maven's
// maven-metadata.xml, formats/maven.md Q-MVN-9), answered 201 without a body.
type Deployed struct {
	Path      string
	Created   bool
	Header    http.Header
	Checksum  *DeployedChecksum
	Discarded bool
}

// DeployedChecksum is a checksum file a [RawDeployer] took through [Ingestor.DeclareChecksum]: its algorithm (sha256, sha512, sha1,
// md5) and whether it waits for its file.
type DeployedChecksum struct {
	Algorithm string
	Pending   bool
}
