package files

import (
	"cmp"
	"context"
	"iter"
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
// with recursive, on every item below it. A read through a virtual repository answers the properties of the item it serves
// (servingItem), without asking an upstream; a write through it is 405. The root of a repository has no row and no properties.

// Router is the routing of a virtual repository (members, pin rules, claims; R-REPO-019 steps 2 and 3) and the refusal of a remote whose
// name a global claim covers (R-REPO-023): *repository.Routing implements it. Without one a virtual repository's read consults its
// members in their order and no claim refuses anything.
type Router interface {
	Route(ctx context.Context, virtual repository.Repository, req repository.RouteRequest) (repository.Route, error)
	RemoteRefused(ctx context.Context, remote repository.Repository, name string, via *repository.Repository) (bool, error)
	// RefusesSome reports whether RemoteRefused can refuse any name of the remote now.
	RefusesSome(ctx context.Context, remote repository.Repository) (bool, error)
}

// PropertiesView is the answer of a read of properties.
type PropertiesView struct {
	// Path is the item's path.
	Path string
	// Properties are the item's properties, every key or those asked for; the keys below a reserved namespace included.
	Properties properties.Set
	// Reserved are the namespaces no client writes (quader. and every format's).
	Reserved []string
	// ResolvedFrom names the member that holds the item, for a read through a virtual repository (as Quader-Resolved-From names it); ""
	// on an endpoint with exposure rules (R-EP-018).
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
	sv, found, err := s.resolveItem(ctx, c, repo, path)
	if err != nil {
		return PropertiesView{}, err
	}
	if !found {
		return PropertiesView{}, notFound()
	}
	view.ResolvedFrom = sv.from(c, repo)
	if view.Properties, err = s.items.Properties(ctx, sv.item.ID, keys); err != nil {
		return PropertiesView{}, err
	}
	return view, nil
}

// served is what a read through a virtual repository answers at a path: the repository that holds the item (the virtual repository
// itself for a generated item of its job-built index, Q-STOR-180, else the serving member), the item, and the class the holder's
// format gives the path.
type served struct {
	repo  repository.Repository
	item  items.Item
	class PathClass
}

// from names the member that served the read as Quader-Resolved-From and resolvedFrom name it (R-REPO-019); "" for the virtual
// repository's own item, and for a caller of an endpoint with exposure rules, whom no answer tells a member (R-EP-018).
func (sv served) from(c Caller, v repository.Repository) string {
	if sv.repo.ID == v.ID || c.Subject.ExposureRules {
		return ""
	}
	return repository.MemberRef(v.Name.Project, sv.repo.Name)
}

// servingItem is the item a read through the virtual repository v answers at the path: the first of servingItems. found is false when
// there is none.
func (s *Service) servingItem(ctx context.Context, c Caller, v repository.Repository, path string) (served, bool, error) {
	for sv, err := range s.servingItems(ctx, c, v, path, false) {
		return sv, err == nil, err
	}
	return served{}, false, nil
}

// servingItems yields the items a read through the virtual repository v can answer at the path, in the order it asks for them: its own
// item alone when it holds one (only a job-built index makes one, Q-STOR-180), else each member's (servingMember). An item is looked up
// only when the reader asks for it, so a read whose first item serves costs one member's lookup. An error ends the sequence.
func (s *Service) servingItems(ctx context.Context, c Caller, v repository.Repository, path string, download bool) iter.Seq2[served, error] {
	return func(yield func(served, error) bool) {
		it, found, err := s.keptFrom(c, v, nil, serves).live(ctx, s.liveRef(v, path, download), path)
		if err != nil || found {
			yield(served{repo: v, item: it, class: s.classify(v, path, false)}, err)
			return
		}
		s.servingMember(ctx, c, v, path, download, yield)
	}
}

// resolveItem is the item of a description or of a read of properties at the path: the repository's own, or through a virtual
// repository the item it serves (servingItem).
func (s *Service) resolveItem(ctx context.Context, c Caller, repo repository.Repository, path string) (served, bool, error) {
	if repo.Class == repository.Virtual {
		return s.servingItem(ctx, c, repo, path)
	}
	it, found, err := s.keptFrom(c, repo, nil, shows).live(ctx, items.RepoOf(repo), path)
	return served{repo: repo, item: it}, found, err
}

// servingMember yields the members of a virtual repository whose item a read through it can answer, each with that item: of the members
// the routing admits for the path (claims, pin rules, the members' patterns, asked for its package, else its routing name) and that take
// part, the local ones in their order and then the remote ones' stored items, those that hold a live item at the path which the caller
// may read. The first is the answer, except of a download that goes on past it (throughMembers). The read of a member is decided
// as a read through the virtual repository (the coordinate's Addressed, R-AUTHZ-009 rule 2): the member's grants, the gates of nested
// virtual repositories, a token scope that names the virtual repository and the endpoint's exposure of it, as the format's resolution
// decides it (R-REPO-019). No upstream is asked. A download (R-STOR-012, Q-STOR-795) decides the read of an artifact, takes a file only
// and looks it up with the member's policy of the vulnerability scanning and its format's serve facts; a description or the properties
// decide the read of metadata (a listing, R-GENERIC-018) and take a folder as well.
func (s *Service) servingMember(ctx context.Context, c Caller, v repository.Repository, path string, download bool, yield func(served, error) bool) {
	members := v.Members()
	if s.router != nil {
		pc := s.classify(v, path, false)
		route, err := s.router.Route(ctx, v, repository.RouteRequest{Name: cmp.Or(pc.Package, pc.RoutingName), Path: path})
		if err != nil {
			yield(served{}, err)
			return
		}
		if !route.Admitted {
			return
		}
		members = route.Members
	}
	kind := authz.KindMetadata
	if download {
		kind = authz.KindArtifact
	}
	ordered := slices.Clone(members)
	slices.SortStableFunc(ordered, func(a, b repository.Repository) int {
		return rank(a) - rank(b)
	})
	for _, m := range ordered {
		if m.Class == repository.Virtual || !m.TakesPart() {
			continue
		}
		pc := s.classify(m, path, false)
		if !admits(m, path, false, pc) {
			continue
		}
		ok, err := c.mayReadThrough(ctx, v, m, path, pc, kind)
		if err != nil {
			yield(served{}, err)
			return
		}
		if !ok {
			continue
		}
		// What is kept from the caller in a member (kept) is a member that holds nothing at the path: the next one answers.
		it, found, err := s.keptFrom(c, m, &v, serves).live(ctx, s.liveRef(m, path, download), path)
		if err != nil {
			yield(served{}, err)
			return
		}
		if found && (!download || it.Kind == items.KindFile) && !yield(served{repo: m, item: it, class: pc}, nil) {
			return
		}
	}
}

// mayReadThrough asks the decision point, without an audit event, whether the caller may read the path of the member m through the
// virtual repository v, with the request's kind and the class the member's format gives the path.
func (c Caller) mayReadThrough(ctx context.Context, v, m repository.Repository, path string, pc PathClass, kind authz.RequestKind) (bool, error) {
	base := coordinate(m.Name, "", pc, kind)
	base.Addressed = v.Name
	ok, err := c.Access.PathsAllowed(ctx, base, authz.Read, []string{path}, func(string) (string, string) { return pc.Package, pc.Version })
	if err != nil {
		return false, err
	}
	return len(ok) == 1 && ok[0], nil
}

// liveRef is the reference the item store looks the path of the repository up with: for a download with the repository's policy of
// the vulnerability scanning, whose block of the version the lookup reads itself (R-VULN-015), and the rows its format's serve check
// decides on (R-ARCH-027); for a description its key alone.
func (s *Service) liveRef(repo repository.Repository, path string, download bool) items.RepoRef {
	ref := items.RepoOf(repo)
	if !download {
		return ref
	}
	ref.Vuln = s.enforce.PolicyOf(repo)
	if s.formats != nil {
		ref.Facts = s.formats.ServeFactsKey(repo, path)
	}
	return ref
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

// mayAnnotate decides a change of the properties at path, before anything of the change is looked at: a virtual repository is 422
// not_applicable, told only to a caller who may read it, and `annotate` on the path is needed. The count of a change asks it as well.
func (s *Service) mayAnnotate(ctx context.Context, c Caller, repoKey qname.Repo, path string) (target, authz.Decision, error) {
	if path == "" {
		return target{}, authz.Decision{}, rootHasNoProperties()
	}
	t := s.locate(ctx, repoKey, path, false)
	if t.err == nil && t.repo.Class == repository.Virtual {
		// Read first: a caller who may not read the virtual repository learns nothing of its class.
		if _, err := c.decide(ctx, repoKey, path, t.class, authz.KindMetadata, authz.Read); err != nil {
			return target{}, authz.Decision{}, err
		}
		return target{}, authz.Decision{}, errs.E(errs.Unprocessable, errs.CodeNotApplicable,
			"A virtual repository holds no items, so its properties are read only; change them in the member that holds the item (resolvedFrom of the read).")
	}
	dec, err := c.decide(ctx, repoKey, path, t.class, authz.KindWrite, authz.Annotate)
	return t, dec, err
}

// annotateEach decides `annotate` on every item a recursive change at path writes; the refusal names the path the request named, since
// the refused item may be one the caller cannot read (R-AUTHZ-016).
func (s *Service) annotateEach(c Caller, repo repository.Repository, repoKey qname.Repo, path string) func(ctx context.Context, paths []string) error {
	classify := s.classifier(repo)
	return func(ctx context.Context, paths []string) error {
		ok, err := c.allowedPaths(ctx, repoKey, authz.Annotate, paths, classify)
		if err != nil {
			return err
		}
		if slices.Contains(ok, false) {
			return errForbidden(authz.Annotate, repoKey, path)
		}
		return nil
	}
}

// PropertiesReach counts the items a recursive change of properties at path writes now (R-STOR-020, Q-STOR-51501), decided as the
// change is: who may not make the change is refused as the change is, and learns no number.
func (s *Service) PropertiesReach(ctx context.Context, c Caller, repoKey qname.Repo, path string) (items.PropertiesReach, error) {
	t, _, err := s.mayAnnotate(ctx, c, repoKey, path)
	if err != nil {
		return items.PropertiesReach{}, err
	}
	repo, err := t.resolved(false)
	if err != nil {
		return items.PropertiesReach{}, err
	}
	return s.items.PropertiesReach(ctx, items.RepoOf(repo), path, s.annotateEach(c, repo, repoKey, path))
}

// ChangeProperties writes a change of properties (R-STOR-020): `annotate` on the path is decided first, then the repository's class
// (a virtual one is 422 not_applicable), the reserved namespaces (422 reserved_property), and in the store's transaction `annotate` on every item
// the change writes (with recursive, the subtree). The maintenance mode's refusal applies as to every write. It returns the number
// of items changed.
func (s *Service) ChangeProperties(ctx context.Context, c Caller, req PropertiesRequest) (int, error) {
	t, dec, err := s.mayAnnotate(ctx, c, req.Repo, req.Path)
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
	change := items.PropertyChange{
		Repo: repo, Path: req.Path, Recursive: req.Recursive, Change: req.Change,
		Actor: c.Actor, Source: c.Source, Endpoint: c.Subject.Endpoint,
		Extra: func(ctx context.Context, tx meta.Tx) error {
			return c.recorder(req.Repo, req.Path, t.class, dec, authz.Annotate)(ctx, tx)
		},
	}
	if req.Recursive { // else the path itself was decided above
		change.Check = s.annotateEach(c, repo, req.Repo, req.Path)
	}
	return s.items.ChangeProperties(ctx, change)
}

func rootHasNoProperties() error {
	return errs.E(errs.Invalid, errs.CodeInvalidPath, "The repository root has no properties; name a file or a folder.")
}
