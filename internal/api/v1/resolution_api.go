package v1

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formathost"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// The resolution explanation of a virtual repository (R-REPO-019): GET
// /api/v1/projects/{projectKey}/repositories/{repoKey}/resolution?path=. The operation declares the gate
// of step 1, read on the virtual repository, which the shared step decides before
// the handler runs; the per-member read, the claims and the state of the members are
// the engine's, for the calling principal.

// ResolutionExplainer is the virtual engine as the operation uses it;
// *virtual.Resolver implements it.
type ResolutionExplainer interface {
	Explain(ctx context.Context, c virtual.Caller, v repository.Repository, d virtual.Descriptor) (virtual.Explanation, error)
	// Plan is the route of a request through the virtual repository for the caller (R-REPO-019 steps 1 to 5): the members that take
	// part, after the patterns, the claims and the pin rules, in resolution order. The documentation read takes its members from it.
	Plan(ctx context.Context, c virtual.Caller, v repository.Repository, d virtual.Descriptor) (*virtual.Plan, error)
	// ReleasedName says who serves a name once the local repository's own claim of it is removed (claims_api.go); ok is false for a
	// caller who could not remove it.
	ReleasedName(ctx context.Context, c virtual.Caller, local repository.Repository, name string) (out virtual.ReleasedName, ok bool, err error)
}

var _ ResolutionExplainer = (*virtual.Resolver)(nil)

// GetRepositoryResolution implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/resolution.
func (s *Server) GetRepositoryResolution(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.GetRepositoryResolutionParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	ex, err := s.explainer()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	ctx, acc, err := requestHolder(r.Context(), s.o.Repositories.Authz, repoKey)
	if err == nil && acc == nil {
		err = errNoDecisionPoint()
	}
	var v repository.Repository
	if err == nil {
		v, err = s.o.Repositories.Reader.ByName(ctx, repoKey)
	}
	if err == nil && v.Class != repository.Virtual {
		err = errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"Only a virtual repository has a resolution; "+strconv.Quote(repoKey.String())+" is a "+string(v.Class)+" repository.")
	}
	var d virtual.Descriptor
	if err == nil {
		d, err = resolutionDescriptor(v, params.Path)
	}
	var out virtual.Explanation
	if err == nil {
		out, err = ex.Explain(ctx, virtual.Caller{Subject: acc.Subject, Index: acc.Index()}, v, d)
	}
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.getRepositoryResolution"))
		return
	}
	writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) explainer() (ResolutionExplainer, error) {
	if s.o.Resolution == nil || s.o.Repositories.Reader == nil {
		return nil, unavailable("The resolution explanation")
	}
	return s.o.Resolution, nil
}

// resolutionDescriptor gives a client path the R-REPO-003 descriptor of the path the format of the repository stores it at, as a
// request of the path is decided: a format whose clients ask other paths than it stores reads the path through its StoredPather
// (Q-REPO-689); a path that addresses nothing a member stores (a service index, a listing, a search, npm's external dependency) has
// nothing to resolve and answers 422 not_applicable.
func resolutionDescriptor(v repository.Repository, path string) (virtual.Descriptor, error) {
	f, ok := formats.Lookup(v.Format)
	if !ok {
		return virtual.Descriptor{}, errs.E(errs.Internal, errs.CodeInternal, "The format of the repository is not registered.")
	}
	if sp := formats.CapabilitiesFor(f.Descriptor().ID).StoredPather; sp != nil {
		stored, ok := sp.StoredPath(strings.TrimPrefix(path, "/"))
		if !ok {
			return virtual.Descriptor{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable, "The path "+strconv.Quote(path)+
				" names no file or document a member stores (it is a service index, a listing or a search, which the virtual repository"+
				" answers itself, a file it hands to another repository, or no path a client of the format reads), so no member holds or"+
				" misses it.")
		}
		path = stored
	}
	return storedDescriptor(f, v, path)
}

// storedDescriptor gives a stored path the R-REPO-003 descriptor of the format of the repository, with each member's own for a virtual
// repository that takes members of every format (formathost.MemberDescriptors, Q-REPO-543), as a request through it is decided.
func storedDescriptor(f formats.Format, v repository.Repository, path string) (virtual.Descriptor, error) {
	cleaned, err := repository.CleanPath(path)
	if err != nil {
		return virtual.Descriptor{}, err
	}
	info := f.Classify(cleaned)
	d := virtual.Descriptor{
		Format: v.Format, Path: cleaned.Path, Kind: info.Kind.RequestKind(),
		Package: info.Package, Version: info.Version, RoutingName: info.RoutingName, NameFiltered: info.NameFiltered,
	}
	return formathost.MemberDescriptors(formats.Lookup, v, cleaned, d), nil
}
