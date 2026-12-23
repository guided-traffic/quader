package formats

import (
	"context"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// FileHandover hands a request to another repository of the request's project whose format serves its reads at /files/ (generic,
// catalog.Facts.ServedAtFiles): npm's external dependencies are served by a generic remote (formats/npm.md R-NPM-034, ADR-525).
// Host.Files returns it.
type FileHandover interface {
	// Remote is the upstream URL of the remote repository of rq's project with the key key, read from the replica's snapshot, when
	// that repository can serve ServeFile today: a remote of a format that serves its reads at /files/, not disabled, not being
	// deleted, not a system repository, with an http or https upstream. Any other key answers errs.NotFound. It decides nothing:
	// what the caller may do there is decided when ServeFile serves it.
	Remote(ctx context.Context, rq *Request, key string) (*url.URL, error)
	// ServeFile answers rq, a GET or a HEAD, with the file at the escaped path rest of the repository of rq's project with the key key,
	// as the same request at /files/<project>/<key>/<rest> would be answered: the dispatcher decides the caller's read of that
	// repository with rq's subject and index (the coarse check, the exposure of the endpoint, the Bastion's marking as files.get), and
	// that format's route fills or resolves the file with its caching, its gates and its egress. Every refusal is written in that
	// format's shape and the call returns nil once it wrote. A repository that is no remote or virtual repository of such a format,
	// another method and a path that is no file answer errs.NotFound, having written nothing.
	ServeFile(w http.ResponseWriter, rq *Request, key, rest string) error
}

// NoFileHandover returns the hand-over of a host that has not wired it: every repository is not found.
func NoFileHandover() FileHandover { return noHandover{} }

type noHandover struct{}

var _ FileHandover = noHandover{}

// Remote implements [FileHandover]: not found.
func (noHandover) Remote(context.Context, *Request, string) (*url.URL, error) {
	return nil, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
}

// CleanPath canonicalises an escaped repository path as a request's own path is (R-ARCH-005, repository.CleanPath): a format
// that builds a path for another repository's route checks it with the rules that route will apply.
func CleanPath(escaped string) (Path, error) { return repository.CleanPath(escaped) }

// CheckPath holds a decoded path or name that no request path carried, one from a body, to the rules of a request's own path
// (R-ARCH-005, repository.CheckPath): a format that stores such a name asks it first, so no route refuses what a write took.
func CheckPath(decoded string) error { return repository.CheckPath(decoded) }

// ServeFile implements [FileHandover]: not found.
func (noHandover) ServeFile(http.ResponseWriter, *Request, string, string) error {
	return errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
}
