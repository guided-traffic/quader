package files

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/properties"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The properties of items through the generic layer (storage.md R-STOR-020, R-STOR-009, api-and-ui.md R-API-026): the read is decided
// as the description of the item is (`read` on the coordinate the format gives the path), a write needs `annotate` on the path and,
// with recursive, on every item below it. A virtual repository holds no items: its read answers the properties of the item it
// serves, from the first member in its order that holds the path and that the caller may read, without asking an upstream; a write
// through it is 405. The root of a repository has no row and no properties.

// Router is the routing of a virtual repository (members, pin rules, claims; R-REPO-019 steps 2 and 3): *repository.Routing
// implements it. Without one a virtual repository's read consults its members in their order.
type Router interface {
	Route(ctx context.Context, virtual repository.Repository, req repository.RouteRequest) (repository.Route, error)
}

// PropertiesView is the answer of a read of properties.
type PropertiesView struct {
	// Path is the item's path.
	Path string
	// Properties are the item's properties, every key or those asked for; the keys below a reserved namespace included.
	Properties properties.Set
	// Reserved are the namespaces no client writes (quader. and every format's).
	Reserved []string
	// ResolvedFrom names the member that holds the item, for a read through a virtual repository (as Quader-Resolved-From names it).
	ResolvedFrom string
}

// Reserved returns the namespaces no client writes: quader. and every registered format's.
func (s *Service) Reserved() properties.Reserved {
	return properties.NewReserved(s.catalog.PropertyPrefixes())
}

// Properties reads the properties of the file or folder at path (R-STOR-020), every key or those named.
func (s *Service) Properties(ctx context.Context, c Caller, repoKey qname.Repo, path string, keys []string) (PropertiesView, error) {
	if path == "" {
		return PropertiesView{}, rootHasNoProperties()
	}
	t := s.locate(ctx, repoKey, path, false)
	if _, err := c.decide(ctx, repoKey, path, t.class, authz.KindMetadata, authz.Read); err != nil {
		return PropertiesView{}, err
	}
	repo, err := t.resolved(false)
	if err != nil {
		return PropertiesView{}, err
	}
	view := PropertiesView{Path: path, Reserved: s.Reserved().Prefixes()}
	holder := repo
	if repo.Class == repository.Virtual {
		if holder, err = s.servingMember(ctx, c, repo, path); err != nil {
			return PropertiesView{}, err
		}
		view.ResolvedFrom = repository.MemberRef(repo.Name.Project, holder.Name)
	}
	it, found, err := s.items.Live(ctx, items.RepoOf(holder), path)
	if err != nil {
		return PropertiesView{}, err
	}
	if !found {
		return PropertiesView{}, notFound()
	}
	if view.Properties, err = s.items.Properties(ctx, it.ID, keys); err != nil {
		return PropertiesView{}, err
	}
	return view, nil
}

// servingMember is the member of a virtual repository whose item a read through it answers: the members the routing admits for the
// path (claims, pin rules, the members' patterns), the local ones in their order and then the remote ones' caches, the first that
// holds a live item at the path and whose item the caller may read. No upstream is asked. None is the 404 of a missing item.
func (s *Service) servingMember(ctx context.Context, c Caller, v repository.Repository, path string) (repository.Repository, error) {
	members := v.Members()
	if s.router != nil {
		route, err := s.router.Route(ctx, v, repository.RouteRequest{Name: s.classify(v, path, false).Package, Path: path})
		if err != nil {
			return repository.Repository{}, err
		}
		if !route.Admitted {
			return repository.Repository{}, notFound()
		}
		members = route.Members
	}
	ordered := slices.Clone(members)
	slices.SortStableFunc(ordered, func(a, b repository.Repository) int {
		return rank(a) - rank(b)
	})
	for _, m := range ordered {
		if m.Class == repository.Virtual || m.Lifecycle == repository.Deleting || m.Disabled {
			continue
		}
		pc := s.classify(m, path, false)
		if !admits(m, path, false, pc) {
			continue
		}
		ok, err := c.Access.PathsAllowed(ctx, coordinate(m.Name, "", pc, authz.KindMetadata), authz.Read, []string{path},
			func(string) (string, string) { return pc.Package, pc.Version })
		if err != nil {
			return repository.Repository{}, err
		}
		if len(ok) != 1 || !ok[0] {
			continue
		}
		if _, found, err := s.items.Live(ctx, items.RepoOf(m), path); err != nil || found {
			return m, err
		}
	}
	return repository.Repository{}, notFound()
}

// rank orders the local members before the remote ones (the tiers of R-REPO-019 step 6, without the upstreams).
func rank(r repository.Repository) int {
	if r.Class == repository.Local {
		return 0
	}
	return 1
}

// PropertiesRequest is one write of properties.
type PropertiesRequest struct {
	Repo      qname.Repo
	Path      string
	Recursive bool
	Change    properties.Change
}

// ChangeProperties writes a change of properties (R-STOR-020): `annotate` on the path is decided first, then the repository's class
// (a virtual one is 405), the reserved namespaces (422 reserved_property), and in the store's transaction `annotate` on every item
// the change writes (with recursive, the subtree). The maintenance mode's refusal applies as to every write. It returns the number
// of items changed.
func (s *Service) ChangeProperties(ctx context.Context, c Caller, req PropertiesRequest) (int, error) {
	if req.Path == "" {
		return 0, rootHasNoProperties()
	}
	t := s.locate(ctx, req.Repo, req.Path, false)
	if t.err == nil && t.repo.Class == repository.Virtual {
		// Read first: a caller who may not read the virtual repository learns nothing of its class.
		if _, err := c.decide(ctx, req.Repo, req.Path, t.class, authz.KindMetadata, authz.Read); err != nil {
			return 0, err
		}
		return 0, errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed,
			"A virtual repository holds no items, so its properties are read only; change them in the member that holds the item (resolvedFrom of the read).",
			errs.WithAllow("GET"))
	}
	dec, err := c.decide(ctx, req.Repo, req.Path, t.class, authz.KindWrite, authz.Annotate)
	if err != nil {
		return 0, err
	}
	if err := s.refuseWrite(ctx); err != nil {
		return 0, err
	}
	repo, err := t.resolved(false)
	if err != nil {
		return 0, err
	}
	if err := req.Change.CheckReserved(s.Reserved()); err != nil {
		return 0, err
	}
	classify := s.classifier(repo)
	return s.items.ChangeProperties(ctx, items.PropertyChange{
		Repo: repo, Path: req.Path, Recursive: req.Recursive, Change: req.Change,
		Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint,
		Check: func(ctx context.Context, paths []string) error {
			if !req.Recursive {
				return nil // the path itself was decided above
			}
			ok, err := c.allowedPaths(ctx, req.Repo, authz.Annotate, paths, classify)
			if err != nil {
				return err
			}
			for _, allowed := range ok {
				if !allowed {
					// The path the request named: the refused item may be one the caller cannot read (R-AUTHZ-016).
					return errForbidden(authz.Annotate, req.Repo, req.Path)
				}
			}
			return nil
		},
		Extra: func(ctx context.Context, tx meta.Tx) error {
			return c.recorder(req.Repo, req.Path, t.class, dec, authz.Annotate)(ctx, tx)
		},
	})
}

func rootHasNoProperties() error {
	return errs.E(errs.Invalid, errs.CodeInvalidPath, "The repository root has no properties; name a file or a folder.")
}
