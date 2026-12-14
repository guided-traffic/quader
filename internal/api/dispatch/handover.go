package dispatch

import (
	"context"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

var _ formats.FileHandover = (*Dispatcher)(nil)

// Remote implements [formats.FileHandover]: the upstream URL of the remote repository of rq's project with the key key, read from
// the snapshot as the dispatcher reads an addressed one, when ServeFile would hand a request to it: a remote of a format served at
// /files/ (d.files) that serves today, not disabled, not being deleted, not a system repository, with an http or https upstream.
// Every other key answers as one that names no repository.
func (d *Dispatcher) Remote(ctx context.Context, rq *formats.Request, key string) (*url.URL, error) {
	name, ok := sibling(rq, key)
	if !ok {
		return nil, notFoundRepository()
	}
	repo, err := d.o.Repos.ByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if repo.Class != repository.Remote || d.files[repo.Format] == nil || repo.Disabled || repo.Lifecycle == repository.Deleting ||
		repo.Upstream != nil {
		return nil, notFoundRepository()
	}
	rs, ok := repo.Remote()
	if !ok {
		return nil, notFoundRepository()
	}
	u, err := url.Parse(rs.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, notFoundRepository()
	}
	return u, nil
}

// ServeFile implements [formats.FileHandover] over [Dispatcher.ServeFiles]: the request is served as the same GET or HEAD at
// /files/<project>/<key>/<rest> would be, marked files.get for a Bastion as the raw handler marks it, so that the read shape of the
// answer is the caller's on the repository that serves it (R-BAS-012). The caller's grants decide there, never those of the
// repository the request addressed (formats/npm.md R-NPM-034, ADR-525). Whatever ServeFiles does not serve answers 404 unwritten.
func (d *Dispatcher) ServeFile(w http.ResponseWriter, rq *formats.Request, key, rest string) error {
	name, ok := sibling(rq, key)
	if !ok || (rq.Method != http.MethodGet && rq.Method != http.MethodHead) {
		return notFoundRepository()
	}
	cleaned, err := repository.CleanPath(rest)
	if err != nil || cleaned.Folder || cleaned.Path == "" {
		return errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	}
	marked := bastionmain.RouteMatch{
		Format: bastionmain.FormatFiles, Repo: name, Name: "files.get", Method: rq.Method, Kind: bastionmain.KindDownload, Action: authz.Read,
	}
	if !d.ServeFiles(w, rq.Request, name, rest, cleaned, marked, nil) {
		return notFoundRepository()
	}
	return nil
}

// sibling is the qualified name of the repository key names in rq's project.
func sibling(rq *formats.Request, key string) (qname.Repo, bool) {
	if rq == nil || rq.Repo == nil || !qname.ValidKey(key) {
		return qname.Repo{}, false
	}
	return qname.Repo{Project: rq.Repo.Name.Project, Key: key}, true
}

func notFoundRepository() error {
	return errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested key.")
}
