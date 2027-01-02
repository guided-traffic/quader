package v1

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// The claims of a repository (R-REPO-023): one revisioned resource, read with
// `read` and replaced with `manage` on the repository. The shared step decides
// both and demands If-Match on the write (428); the domain compares claims_version
// (412) and writes. A claim of scope global also needs repositories:write-config,
// which the handler asks the request's access holder for inside the write
// transaction, because whether a global claim is involved can depend on the
// stored claims (a replace that drops one). A reservation's owners are
// configuration: the read gives them to who manages the repository or reads its
// configuration, any other reader learns that the pattern is reserved (Q-API-629).

// claimRep is a claim as the API shows it.
type claimRep struct {
	Pattern   string    `json:"pattern"`
	Source    string    `json:"source"`
	Scope     string    `json:"scope"`
	CreatedAt time.Time `json:"createdAt"`
	// Reservation is the claim's reservation (R-AUTHZ-018 rule 1), null for a claim without one; its owners are null for a
	// caller who is not told them.
	Reservation *gen.ClaimReservation `json:"reservation"`
}

// claimsRep is the representation of the claims resource.
type claimsRep struct {
	Claims []claimRep `json:"claims"`
	// Auto counts the automatic claims, which the default answer does not list: a screen reads it again while it is open, so it must
	// not grow with them (Q-REPO-747).
	Auto gen.RepositoryAutoClaims `json:"auto"`
	// Released says who serves the name the read asked about once its automatic claim is removed, nil where none was asked.
	Released *gen.ReleasedName     `json:"released,omitempty"`
	Warnings *[]repository.Warning `json:"warnings,omitempty"`
}

// The view parts of the ETag of a read (Q-API-629, Q-REPO-747): one whose reservations are answered without their owners, and one that
// lists the automatic claims.
const (
	claimsReaderView = "reader"
	claimsAutoView   = "auto"
)

// claimsView is the view of a read. Each form has a tag of its own, so none is a 304 on another.
func claimsView(owners, auto bool) string {
	var parts []string
	if !owners {
		parts = append(parts, claimsReaderView)
	}
	if auto {
		parts = append(parts, claimsAutoView)
	}
	return strings.Join(parts, "-")
}

// claimsPrecondition is the If-Match of a write: the tag of either form with the owners. Whoever removes automatic claims read the
// form that lists them, and it holds everything the write replaces; the forms without the owners do not.
func claimsPrecondition(p Precondition) repository.Precondition {
	if rev, ok := p.Revision(claimsAutoView); ok && rev > 0 {
		return repository.MatchVersion(rev)
	}
	return repositoryPrecondition(p)
}

// toClaimsRep is the read of the claims. Without owners a reservation says that it is one and not for whom: its owners are null,
// never empty, which means that the last one was deleted (Q-API-629).
func toClaimsRep(set repository.ClaimSet, owners bool) claimsRep {
	rep := claimsRep{Claims: make([]claimRep, len(set.Claims)), Auto: gen.RepositoryAutoClaims{Count: set.Auto, Limit: repository.MaxAutoClaims}}
	for i, c := range set.Claims {
		res := reservationRep(c.Reservation)
		if res != nil && !owners {
			res = &gen.ClaimReservation{}
		}
		rep.Claims[i] = claimRep{Pattern: c.Pattern, Source: c.Source, Scope: c.Scope, CreatedAt: c.CreatedAt.UTC(), Reservation: res}
	}
	return rep
}

// toWrittenClaimsRep is the answer of a write: the claims with the owners, as whoever may write them reads them, and the warnings.
func toWrittenClaimsRep(set repository.ClaimSet) claimsRep {
	rep := toClaimsRep(set, true)
	w := set.Warnings
	if w == nil {
		w = []repository.Warning{}
	}
	rep.Warnings = &w
	return rep
}

// reservationRep is a claim's reservation with its owners (R-AUTHZ-018 rule 1), nil for a claim without one.
func reservationRep(r *repository.Reservation) *gen.ClaimReservation {
	if r == nil {
		return nil
	}
	owners := make([]gen.ClaimReservationOwner, 0, len(r.Owners))
	for _, o := range r.Owners {
		ow := gen.ClaimReservationOwner{
			Owner: o.Owner, Display: o.Display, AddedAt: o.AddedAt.UTC(),
			Id: optString(o.UserID), DisplayName: optString(o.DisplayName), AvatarUrl: avatarURL(o.AvatarSHA256),
		}
		if o.AddedBy != "" {
			by := o.AddedBy
			ow.AddedBy = &by
		}
		owners = append(owners, ow)
	}
	return &gen.ClaimReservation{Owners: &owners}
}

// claimsBody is the body of a replace.
type claimsBody struct {
	Claims []struct {
		Pattern     string `json:"pattern"`
		Scope       string `json:"scope"`
		Reservation *struct {
			Owners []string `json:"owners"`
		} `json:"reservation"`
	} `json:"claims"`
	RemoveAuto []string `json:"removeAuto"`
}

// input is the write the body asks for; the owners of its reservations are resolved by authz in the write's transaction. told says
// whether the caller may list the installation's accounts ([authz.ReservationOwners]).
func (b claimsBody) input(told bool) repository.ClaimInput {
	in := repository.ClaimInput{RemoveAuto: b.RemoveAuto, ResolveOwner: authz.ReservationOwners(told)}
	for _, c := range b.Claims {
		e := repository.ClaimEntry{Pattern: c.Pattern, Scope: c.Scope}
		if c.Reservation != nil {
			e.Reservation = &repository.ReservationEntry{Owners: c.Reservation.Owners}
		}
		in.Claims = append(in.Claims, e)
	}
	return in
}

// GetRepositoryClaims implements GET /api/v1/projects/{projectKey}/repositories/{repoKey}/claims.
func (s *Server) GetRepositoryClaims(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.GetRepositoryClaimsParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.repositoryService()
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	auto := params.Include != nil && slices.Contains(*params.Include, gen.GetRepositoryClaimsParamsIncludeAuto)
	set, err := svc.Claims(r.Context(), repoKey, auto)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// The reduced form has a tag of its own, which no write takes: a caller whose rights change gets no 304 on the other form.
	owners := s.readsRepositoryConfiguration(r.Context(), repoKey)
	if params.Release != nil {
		rep := toClaimsRep(set, owners)
		if rep.Released, err = s.releasedName(r.Context(), repoKey, *params.Release); err != nil {
			httpserver.Problem(w, r, errs.Wrap(err, "api.getRepositoryClaims"))
			return
		}
		// What follows from a removal hangs on other repositories too, whose changes the claims' tag does not tell.
		writeJSON(w, r, http.StatusOK, rep)
		return
	}
	tag := ETag(set.Version, claimsView(owners, auto))
	if NotModified(w, r, tag) {
		return
	}
	w.Header().Set("ETag", tag)
	writeJSON(w, r, http.StatusOK, toClaimsRep(set, owners))
}

// releasedName is where the package comes from once the repository's automatic claim of the name is removed (Q-UI-143400); nil for a
// caller who may not remove it, and for a repository that holds no claims.
func (s *Server) releasedName(ctx context.Context, key qname.Repo, name string) (*gen.ReleasedName, error) {
	ex, err := s.explainer()
	if err != nil {
		return nil, err
	}
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, key)
	if err == nil && acc == nil {
		err = errNoDecisionPoint()
	}
	if err != nil {
		return nil, err
	}
	local, err := s.o.Repositories.Reader.ByName(ctx, key)
	if err != nil || local.Class != repository.Local {
		return nil, err
	}
	out, ok, err := ex.ReleasedName(ctx, virtual.Caller{Subject: acc.Subject, Index: acc.Index()}, local, name)
	if err != nil || !ok {
		return nil, err
	}
	f := inFrontRep(&repository.InFront{Pairs: out.Pairs, More: out.More})
	return &gen.ReleasedName{Holds: out.Holds, Asked: out.Asked, Pairs: f.Pairs, More: f.More}, nil
}

// readsRepositoryConfiguration reports whether the caller is told what only the repository's configuration says: for whom a prefix is
// reserved and who set it (R-REPO-023, Q-API-629), which trust anchors its signature gate accepts (R-SIG-073, Q-SIG-2080). It holds manage
// on the repository, so whoever may write a member reads what it writes back, or it reads the repository's configuration
// (repositories:read-config, repositories:write-config, an Owner of the project). A question: a refusal is not audited, and a decision
// that fails withholds.
func (s *Server) readsRepositoryConfiguration(ctx context.Context, key qname.Repo) bool {
	ctx, acc, err := requestHolder(ctx, s.o.Repositories.Authz, key)
	if err != nil {
		return false
	}
	if manages(ctx, acc, key) {
		return true
	}
	if cfg, err := s.readsConfig(ctx, key.Project); err == nil && cfg {
		return true
	}
	held, err := s.holds(ctx, capabilityWriteConfig)
	return err == nil && held
}

// PutRepositoryClaims implements PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/claims.
func (s *Server) PutRepositoryClaims(w http.ResponseWriter, r *http.Request, projectKey, repoKeyText string, params gen.PutRepositoryClaimsParams) {
	repoKey := qname.Repo{Project: projectKey, Key: repoKeyText}
	svc, err := s.repositoryService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var body claimsBody
	if err == nil {
		var raw []byte
		if raw, err = ReadBody(w, r, MediaJSON, int64(s.o.API.Config.MaxConfigurationBodyBytes)); err == nil {
			err = StrictUnmarshal(raw, &body)
		}
	}
	told := false
	if err == nil {
		told, err = s.holds(r.Context(), string(authz.IdentitiesRead))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// A claim removed or narrowed lets another member serve the names it kept: the write asks first (R-REPO-048, Q-REPO-502).
	c := s.repositoryCaller(r)
	c.ConfirmShadowing = confirmed(params.ConfirmShadowing)
	set, err := svc.PutClaims(r.Context(), c, repoKey, claimsPrecondition(pre), body.input(told), s.globalClaimGuard(repoKey))
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, set.Version, "")
	writeJSON(w, r, http.StatusOK, toWrittenClaimsRep(set))
}

// globalClaimGuard is the repository.GlobalGuard of a write of the claims of name: a global claim
// needs repositories:write-config, which manage on the repository does not imply
// (R-REPO-023). The refusal is recorded with name (Q-AUTHZ-15550).
func (s *Server) globalClaimGuard(name qname.Repo) repository.GlobalGuard {
	return func(ctx context.Context) error {
		ok, err := s.holds(ctx, string(authz.RepositoriesWrite))
		if err != nil {
			return err
		}
		if !ok {
			return errs.E(errs.Forbidden, errs.CodeForbidden,
				"A claim of scope global needs the permission "+string(authz.RepositoriesWrite)+" besides manage on the repository.",
				errs.WithCause(audit.RefusedChange{Of: []audit.Changed{audit.OfRepository(name)}, Permission: string(authz.RepositoriesWrite)}))
		}
		return nil
	}
}
