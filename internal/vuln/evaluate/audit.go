package evaluate

import (
	"cmp"
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// Router says which members of a virtual repository serve a name, in the order they serve it (repository.Routing implements it).
type Router interface {
	Route(ctx context.Context, virtual repository.Repository, req repository.RouteRequest) (repository.Route, error)
}

// Copies reads the versions a copy brought out of a remote (store.API implements it).
type Copies interface {
	CopiedVersions(ctx context.Context, holders []store.Candidate) ([]store.CopiedVersion, error)
}

// AuditRule is the claim rule of a client audit with the versions it does not withhold: of a name the audit's reach makes internal, those
// copied from an upstream (R-VULN-010, Q-VULN-9560). It is the implementation of vuln.InternalNames.
type AuditRule struct {
	ClaimRule
	Router Router
	Copies Copies
}

var _ vuln.InternalNames = AuditRule{}

// HeldCopies implements [vuln.InternalNames]. The holders of a name are the local repositories that serve it: the audited repository
// itself where its patterns admit the name, or the members of a virtual one that its patterns, pin rules and claims leave for the name, in their order. A repository with
// matchPublicAdvisories never matches no version it stores, a copy neither, so there every version counts as its own.
func (r AuditRule) HeldCopies(ctx context.Context, format string, through qname.Repo, names []string) ([]vuln.HeldCopy, error) {
	if len(names) == 0 || r.Repos == nil || r.Copies == nil {
		return nil, nil
	}
	repo, err := r.Repos.ByName(ctx, through)
	if err != nil {
		if errs.KindOf(err) == errs.NotFound {
			return nil, nil // removed a moment ago: it serves nothing, as its reach is none
		}
		return nil, err
	}
	type holder struct {
		repo int64
		name string
	}
	type place struct {
		repo repository.Repository
		at   int
	}
	places := map[holder]place{}
	var ask []store.Candidate
	for _, n := range names {
		serving, err := r.serving(ctx, format, repo, n)
		if err != nil {
			return nil, err
		}
		for i, m := range serving {
			k := holder{m.NumericID(), n}
			if _, asked := places[k]; !asked {
				places[k] = place{repo: m, at: i}
				ask = append(ask, store.Candidate{RepoID: k.repo, Package: n})
			}
		}
	}
	rows, err := r.Copies.CopiedVersions(ctx, ask)
	if err != nil {
		return nil, err
	}
	at := func(v store.CopiedVersion) place { return places[holder{v.RepoID, v.Name}] }
	slices.SortStableFunc(rows, func(a, b store.CopiedVersion) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version), cmp.Compare(at(a).at, at(b).at))
	})
	out := make([]vuln.HeldCopy, 0, len(rows))
	for _, v := range rows {
		m := at(v).repo
		never := m.VulnerabilitySettings().MatchPublicAdvisories == vuln.MatchNever
		out = append(out, vuln.HeldCopy{Repo: m.Name, Name: v.Name, Version: v.Version, Upstream: v.Upstream && !never})
	}
	return out, nil
}

// serving is the local repositories of the format that serve the name through the repository, the first to serve it first. A remote member
// needs no place: a virtual repository serves a version from its local members before any remote one (R-REPO-019). The patterns of a
// format with a client audit match names (R-REPO-005): Route asks them of a virtual repository and its members, serving of a local one.
func (r AuditRule) serving(ctx context.Context, format string, repo repository.Repository, name string) ([]repository.Repository, error) {
	switch repo.Class {
	case repository.Local:
		if repo.Format == format && repo.Admits(name, false) {
			return []repository.Repository{repo}, nil
		}
	case repository.Virtual:
		route, err := r.Router.Route(ctx, repo, repository.RouteRequest{Name: name})
		if err != nil || !route.Admitted {
			return nil, err
		}
		var out []repository.Repository
		for _, m := range route.Members {
			if m.Class == repository.Local && m.Format == format {
				out = append(out, m)
			}
		}
		return out, nil
	}
	return nil, nil
}
