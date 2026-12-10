package dispatch

import (
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The bound paths of the formats (endpoints.md R-EP-006, Q-EP-101, Q-EP-102). A format declares the literal paths below
// /.well-known/ that its clients fetch at the root of a host (catalog.Facts.BoundPaths: Terraform's discovery document). The
// dispatcher mounts each on every endpoint whose surface serves packages; a request for one on a host that host_roots binds to
// a repository of the declaring format reaches that format's route whose template is the path, with the repository fixed, and
// runs the request path of a route below /api/<format>/ (serveRoute). On an unbound host, and on a host bound to a repository of
// another format, the path answers the 404 problem every path without a route answers. The binding is read per format: a host
// bound to a repository of one format keeps /v2/ and every path-based route of the others as they are (formats/terraform.md
// Q-TF-3).

// BoundRepository returns the repository the host root of the request is bound to for the format f (R-EP-006, R-OCI-029,
// Q-EP-80), false when the host is unbound, when f is nil and when the binding names a repository that does not exist or is
// not of f: such a binding behaves as no binding for f. A repository that is being deleted or is disabled stays bound (the
// request then answers its 404 like any request on it). The error is a failed lookup. It is the one reading of the binding:
// the match of /v2/, the token service's scope parser and the catalog (each with the format of the registry root), a bound
// path and the download limits all call it, so a token's scopes and the address of the request that uses it name the same
// repository.
func (d *Dispatcher) BoundRepository(r *http.Request, f formats.Format) (qname.Repo, bool, error) {
	root := httpserver.InfoFrom(r.Context()).RootRepository
	if root.IsZero() || f == nil {
		return qname.Repo{}, false, nil
	}
	repo, err := d.o.Repos.ByName(r.Context(), root)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return qname.Repo{}, false, nil
		}
		return qname.Repo{}, false, err
	}
	if repo.Format != string(f.Descriptor().ID) {
		return qname.Repo{}, false, nil
	}
	return root, true, nil
}

// BoundPaths returns the bound paths the formats declare, sorted: the patterns [Dispatcher.Register] mounts below
// /.well-known/, which the route-table check admits there (the hostRootPatterns of httpserver.CheckRouter).
func (d *Dispatcher) BoundPaths() []string {
	out := make([]string, 0, len(d.bound))
	for p := range d.bound {
		out = append(out, p)
	}
	sortStrings(out)
	return out
}

// BoundPathFormat returns the format that declares the unescaped path as a bound path, nil when none does.
func (d *Dispatcher) BoundPathFormat(path string) formats.Format { return d.bound[path] }

// boundHandler serves one bound path of one format.
type boundHandler struct {
	d    *Dispatcher
	path string
	f    formats.Format
}

func (h boundHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	repo, bound, err := h.d.BoundRepository(r, h.f)
	if err != nil {
		h.f.WriteError(w, r, err)
		return
	}
	if !bound {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No route matches the request path."))
		return
	}
	// From here on a refusal can build links: it knows the repository and the base URL (Q-ARCH-263).
	r = formats.WithRefusal(r, formats.Refusal{
		Format: h.f.Descriptor().ID, Name: repo, BaseURL: strings.TrimSuffix(httpserver.InfoFrom(r.Context()).BaseURL, "/"),
	})
	// The rest is the declared path, never the path as sent: ServeMux matched it with its escapes undone.
	rest := strings.TrimPrefix(h.path, "/")
	cleaned, err := repository.CleanPath(rest)
	if err != nil {
		h.f.WriteError(w, r, err)
		return
	}
	route, params, err := h.f.Match(r.Method, rest)
	if err != nil {
		h.f.WriteError(w, r, err)
		return
	}
	h.d.serveRoute(w, r, h.f, repo, false, routed{route: route, params: params, escaped: rest, cleaned: cleaned, boundRepo: repo})
}
