package registry

import (
	"context"

	"github.com/guided-traffic/quader/internal/auth/registrytoken"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// ActionOf maps the action of a route's coarse check (R-ARCH-008) onto the token action that must be in a registry token's
// grant (R-OCI-006): read is pull, deploy and overwrite are push (push covers overwrite as a ceiling; the decision point still
// requires overwrite for a moved tag), delete is delete. ok is false for an action no registry route needs: the enforcement
// point refuses such a route for a registry token (fail closed, Q-OCI-56).
func ActionOf(a authz.Action) (registrytoken.Actions, bool) {
	switch a {
	case authz.Read:
		return registrytoken.Pull, true
	case authz.Deploy, authz.Overwrite:
		return registrytoken.Push, true
	case authz.Delete:
		return registrytoken.Delete, true
	}
	return 0, false
}

// authzActions are the actions of the decision point the coarse check asks for each token action (R-OCI-006).
func authzActions(a registrytoken.Actions) []authz.Action {
	var out []authz.Action
	if a&registrytoken.Pull != 0 {
		out = append(out, authz.Read)
	}
	if a&registrytoken.Push != 0 {
		out = append(out, authz.Deploy)
	}
	if a&registrytoken.Delete != 0 {
		out = append(out, authz.Delete)
	}
	return out
}

// tokenAction is the inverse of authzActions for one action.
func tokenAction(a authz.Action) registrytoken.Actions {
	switch a {
	case authz.Read:
		return registrytoken.Pull
	case authz.Deploy:
		return registrytoken.Push
	case authz.Delete:
		return registrytoken.Delete
	}
	return 0
}

// Asker is the question the grant decision asks the decision point on the index of the token request. *edge.Access
// implements it. PathsAllowed decides like the coarse check of a request - endpoint ceiling, grants, token scope, the
// anonymous switch - and writes no audit event: a grant that leaves an entry out is no refusal of an operation
// (R-AUTHZ-029), and the request that later needs the action is decided and audited on its own (R-OCI-005, Q-OCI-55).
type Asker interface {
	PathsAllowed(ctx context.Context, base authz.Coordinate, act authz.Action, paths []string, classify authz.Classifier) ([]bool, error)
}

// Grantor decides what a token request is granted (R-OCI-006, Q-OCI-6).
type Grantor struct {
	// Repos looks a repository up after the decision point allowed an action on it, to keep only repositories of the format
	// that are served (R-AUTHZ-016: authorization runs before the existence lookup).
	Repos repository.Reader
	// Format is the ID of the format whose repositories the registry serves ("oci").
	Format string
	// Documents gives the path a name is decided on: its package document (Q-OCI-140).
	Documents Documents
}

// Grant runs the coarse check of the route kind for each scope entry (R-OCI-006): pull asks read, push asks deploy,
// delete asks delete, each on the path of the image name's package document (Q-OCI-140), so a grant scoped to a package or path
// pattern covers exactly the names it matches. A repository that does not exist, is not of the format, is disabled or being deleted, or is hidden
// from the caller grants nothing and is not reported (Q-OCI-6). A virtual repository without a deploy target grants push to a caller
// past its gate, so that the push reaches its 405 (Q-REPO-549); a grant is a ceiling only. The catalog is granted to every caller that reached the
// token service, the anonymous one included where the endpoint lets it in (R-OCI-006); what the catalog lists is decided
// per name (R-OCI-017).
//
// The error is a refusal to decide (503 authz_stale) or a failed lookup; a caller the decision point will not answer for
// (anonymous access switched off since the stage let the request in) gets the empty grant.
func (g *Grantor) Grant(ctx context.Context, ask Asker, scopes []registrytoken.Scope) (registrytoken.Grant, error) {
	var out registrytoken.Grant
	served := map[qname.Repo]*repository.Repository{}
	for _, s := range scopes {
		if s.Catalog {
			out.Catalog = true
			continue
		}
		doc, named := g.Documents.Path(s.Name)
		if !named {
			continue
		}
		allowed, err := g.allowed(ctx, ask, s, doc, served)
		if err != nil {
			if e, isErr := errs.As(err); isErr && e.Kind == errs.Unauthenticated {
				return registrytoken.Grant{}, nil
			}
			return registrytoken.Grant{}, err
		}
		if allowed == 0 {
			continue
		}
		repo, err := g.lookup(ctx, served, s.Repo)
		if err != nil {
			return registrytoken.Grant{}, err
		}
		if repo != nil {
			// The entry names the image by its canonical spelling, as the handlers decide it and the enforcement point compares it
			// (Q-OCI-279): a token asked for `nginx` of a Docker Hub remote holds `library/nginx`.
			name, _ := repo.Spellings(s.Name)
			out.Add(registrytoken.Entry{Repo: s.Repo, Name: name, Actions: allowed})
		}
	}
	return out, nil
}

// allowed is what the decision point allows of the scope entry's actions on the name's package document. A push it refuses is granted
// all the same where the caller passes the gate of a virtual repository without a deploy target: the push is decided again and answered
// 405 no_deploy_target (repositories-and-proxy.md R-REPO-021, Q-REPO-549), which a token without push would turn into a 401.
func (g *Grantor) allowed(ctx context.Context, ask Asker, s registrytoken.Scope, doc string, served map[qname.Repo]*repository.Repository) (registrytoken.Actions, error) {
	may := func(act authz.Action) (bool, error) {
		ok, err := ask.PathsAllowed(ctx, authz.Coordinate{Repository: s.Repo}, act, []string{doc}, g.Documents.Classify)
		return err == nil && len(ok) == 1 && ok[0], err
	}
	var allowed registrytoken.Actions
	for _, act := range authzActions(s.Actions) {
		ok, err := may(act)
		if err != nil {
			return 0, err
		}
		if ok {
			allowed |= tokenAction(act)
		}
	}
	if s.Actions&registrytoken.Push == 0 || allowed&registrytoken.Push != 0 {
		return allowed, nil
	}
	gate := allowed&registrytoken.Pull != 0
	if !gate {
		var err error
		if gate, err = may(authz.Read); err != nil {
			return 0, err
		}
	}
	if !gate {
		return allowed, nil
	}
	repo, err := g.lookup(ctx, served, s.Repo)
	if err != nil {
		return 0, err
	}
	if repo != nil && repo.Class == repository.Virtual {
		if _, ok := repo.DeployTarget(); !ok {
			allowed |= registrytoken.Push
		}
	}
	return allowed, nil
}

// lookup is serves once per repository of a token request.
func (g *Grantor) lookup(ctx context.Context, served map[qname.Repo]*repository.Repository, name qname.Repo) (*repository.Repository, error) {
	repo, known := served[name]
	if known {
		return repo, nil
	}
	repo, err := g.serves(ctx, name)
	if err != nil {
		return nil, err
	}
	served[name] = repo
	return repo, nil
}

// serves returns the repository when it exists, is of the format and is served: the cases in which the dispatcher would not answer 404
// for it; nil otherwise.
func (g *Grantor) serves(ctx context.Context, name qname.Repo) (*repository.Repository, error) {
	repo, err := g.Repos.ByName(ctx, name)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
			return nil, nil
		}
		return nil, err
	}
	if repo.Format != g.Format || repo.Lifecycle == repository.Deleting || repo.Disabled {
		return nil, nil
	}
	return &repo, nil
}
