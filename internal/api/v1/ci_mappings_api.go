package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/jws"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/ci"
	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/managed"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
)

// The identity-mapping operations and the dry run (R-CI-009, R-CI-019), work package W3. The declarations are
// in the document: ci:read for the reads and the dry run, ci:write with recent authentication for create,
// replace and delete, x-quader-if-match required on the replace. The handlers are thin: the service
// ([ci.Mappings]) owns the rules, the transaction, the principal, the audit events and the revocation.
//
//   - createCiMapping, replaceCiMapping: the answer carries `warnings` (R-CI-010, R-CI-011); 409 priority_taken;
//     the 422 codes carry the pointer of the member. The condition is decoded with claims.ParseCondition, so
//     its pointers are the pointers of the body ("/match/all/1"); the grants are the wire form of claims.Spec.
//   - replaceCiMapping: the ETag is the mapping's version, 428 comes from the binder, 412 carries currentEtag.
//   - deleteCiMapping: If-Match optional.
//   - evaluateCiMappings: takes claims, never a token (R-CI-019); it issues nothing and audits nothing.

func (s *Server) ciMappingService() (ci.Mappings, error) {
	if s.o.CI.Mappings == nil {
		return nil, unavailable("The CI mapping service")
	}
	return s.o.CI.Mappings, nil
}

// ciMappingIn is the request body of a create and a replace (CiMappingInput). The members a GET shows and
// the client may send back are accepted and ignored (R-CI-019).
type ciMappingIn struct {
	Name        string            `json:"name"`
	Description *string           `json:"description"`
	Priority    int               `json:"priority"`
	Enabled     *bool             `json:"enabled"`
	Match       json.RawMessage   `json:"match"`
	Grants      claims.Spec       `json:"grants"`
	MaxTTL      *int64            `json:"maxTtlSeconds"`
	Options     *claims.Options   `json:"options"`
	Labels      map[string]string `json:"labels"`
	Issuer      *string           `json:"issuer"`
	// Provisioning is what a provisioning choice administers (R-CI-040); the service refuses it on every other tier.
	Provisioning *claims.Provisioning `json:"provisioning"`

	// The members a read shows and a client may send back; they are ignored.
	ReadOnlyTier      json.RawMessage `json:"tier"`
	ReadOnlyProject   json.RawMessage `json:"project"`
	ReadOnlyDelegate  json.RawMessage `json:"delegation"`
	ReadOnlyVersion   json.RawMessage `json:"version"`
	ReadOnlyCreatedBy json.RawMessage `json:"createdBy"`
	ReadOnlyCreatedAt json.RawMessage `json:"createdAt"`
	ReadOnlyUpdatedAt json.RawMessage `json:"updatedAt"`
	ReadOnlyWarnings  json.RawMessage `json:"warnings"`
	ReadOnlyNote      json.RawMessage `json:"unconfirmedProtection"`
	ReadOnlySuspended json.RawMessage `json:"suspended"`
	ReadOnlyExchange  json.RawMessage `json:"lastExchangeAt"`
	ReadOnlyManaged   json.RawMessage `json:"managedBy"`
}

// decodeMapping reads and checks the shape of a mapping body: the condition goes through the parser of the
// claim engine, so a violation answers 422 condition_invalid with its pointer instead of a 400 syntax error.
func (s *Server) decodeMapping(w http.ResponseWriter, r *http.Request) (ci.MappingInput, error) {
	in, _, err := s.decodeMappingBody(w, r)
	return in, err
}

// decodeMappingBody is decodeMapping that also returns the body as read, which an idempotent create fingerprints (R-API-014).
func (s *Server) decodeMappingBody(w http.ResponseWriter, r *http.Request) (ci.MappingInput, []byte, error) {
	raw, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	if err != nil {
		return ci.MappingInput{}, nil, err
	}
	in, err := mappingInputOf(raw)
	return in, raw, err
}

func mappingInputOf(raw []byte) (ci.MappingInput, error) {
	var body ciMappingIn
	if err := StrictUnmarshal(raw, &body); err != nil {
		return ci.MappingInput{}, err
	}
	in := ci.MappingInput{
		Issuer: derefStr(body.Issuer), Name: body.Name, Description: derefStr(body.Description), Priority: body.Priority,
		Enabled: body.Enabled, Grants: body.Grants, MaxTTLSeconds: body.MaxTTL, Options: body.Options, Labels: body.Labels,
	}
	// What a choice administers is the member provisioning; the service keeps it in the options (Q-CI-127), where a client
	// never writes it.
	if body.Options != nil && body.Options.Provisioning != nil {
		return ci.MappingInput{}, errs.E(errs.Invalid, errs.CodeValidation, "The options take no member provisioning; send provisioning beside them.",
			errs.WithFields(errs.FieldError{Pointer: "/options/provisioning", Code: "unknown_member", Detail: "provisioning is a member of the mapping."}))
	}
	if body.Provisioning != nil {
		opts := claims.Options{}
		if in.Options != nil {
			opts = *in.Options
		}
		opts.Provisioning = body.Provisioning
		in.Options = &opts
	}
	if len(body.Match) == 0 || string(body.Match) == "null" {
		return ci.MappingInput{}, errs.E(errs.Invalid, errs.CodeValidation, "The member match is required.",
			errs.WithFields(errs.FieldError{Pointer: "/match", Code: "required", Detail: "A mapping has a condition (R-CI-010)."}))
	}
	node, err := claims.ParseCondition(body.Match)
	if err != nil {
		var ce *claims.Error
		if asClaimsError(err, &ce) {
			return ci.MappingInput{}, errs.E(errs.Invalid, string(ce.Reason), ce.Detail,
				errs.WithFields(errs.FieldError{Pointer: "/match" + ce.Pointer, Code: string(ce.Reason), Detail: ce.Detail}))
		}
		return ci.MappingInput{}, err
	}
	in.Match = node
	return in, nil
}

// refuseInlinePaths refuses a mapping whose inline grant has a path pattern with an upper-case letter outside a
// template while its selectors cover a repository whose format stores lower-case paths (Q-AUTHZ-253), with 422
// invalid_pattern at the pattern, as feedback: the decision point compares it in lower case there (Q-AUTHZ-254); and one
// whose path pattern names only paths inside a package of a repository its selectors cover: path patterns name packages
// and folders, never a version or a file of one (R-AUTHZ-005, Q-AUTHZ-255); and every path pattern that restricts while its
// selectors cover a repository whose packages have no path (Q-AUTHZ-343), a template included: whatever it renders to, it
// restricts. The selectors are read in the project of a project mapping, else in the instance context. Otherwise a template is
// known only at the exchange and is not judged here.
func (s *Server) refuseInlinePaths(in ci.MappingInput, project string) error {
	if s.o.Authz.Engine == nil {
		return nil
	}
	ctx := qname.Context{Project: project}
	var fields []errs.FieldError
	for i, g := range in.Grants.Inline {
		if g.Paths == nil {
			continue
		}
		if bad := s.o.Authz.Engine.NoPackagePaths(ctx, g.Repositories, g.Paths.Include, g.Paths.Exclude); len(bad) > 0 {
			for _, b := range bad {
				fields = append(fields, errs.FieldError{
					Pointer: "/grants/inline/" + strconv.Itoa(i) + "/paths/" + b.List + "/" + strconv.Itoa(b.Index),
					Code:    errs.CodeInvalidPattern, Detail: b.Detail, Repository: b.Repo.String(),
				})
			}
			continue
		}
		for _, l := range []struct {
			name string
			list []string
		}{{"include", g.Paths.Include}, {"exclude", g.Paths.Exclude}} {
			for j, p := range l.list {
				ptr := "/grants/inline/" + strconv.Itoa(i) + "/paths/" + l.name + "/" + strconv.Itoa(j)
				if _, repo, bad := s.o.Authz.Engine.UpperCasePath(ctx, g.Repositories, []string{p}); bad {
					fields = append(fields, errs.FieldError{Pointer: ptr, Code: errs.CodeInvalidPattern, Detail: authz.UpperCaseDetail(p, repo)})
				} else if _, _, detail, bad := s.o.Authz.Engine.InPackagePath(ctx, g.Repositories, []string{p}); bad {
					fields = append(fields, errs.FieldError{Pointer: ptr, Code: errs.CodeInvalidPattern, Detail: detail})
				}
			}
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return errs.E(errs.Invalid, errs.CodeInvalidPattern, fields[0].Detail, errs.WithFields(fields...))
}

func asClaimsError(err error, target **claims.Error) bool {
	ce, ok := err.(*claims.Error) //nolint:errorlint // ParseCondition returns an *Error itself
	if ok {
		*target = ce
	}
	return ok
}

// ciGrantsOut is the grants of a mapping as the API shows them (CiGrants): the four lists always present, the claim groups and
// the triggering user when set (R-CI-024).
type ciGrantsOut struct {
	Policies        []string               `json:"policies"`
	Groups          []string               `json:"groups"`
	Inline          []claims.InlineGrant   `json:"inline"`
	ServiceAccounts []string               `json:"serviceAccounts"`
	GroupsFromClaim *claims.ClaimGroups    `json:"groupsFromClaim,omitempty"`
	TriggeringUser  *claims.TriggeringUser `json:"triggeringUser,omitempty"`
}

func grantsOut(g claims.Spec) ciGrantsOut {
	out := ciGrantsOut{
		Policies: orEmpty(g.Policies), Groups: orEmpty(g.Groups), Inline: g.Inline, ServiceAccounts: orEmpty(g.ServiceAccounts),
		GroupsFromClaim: g.GroupsFromClaim, TriggeringUser: g.TriggeringUser,
	}
	if out.Inline == nil {
		out.Inline = []claims.InlineGrant{}
	}
	return out
}

type ciOptionsOut struct {
	AllowUnprotectedRefs bool `json:"allowUnprotectedRefs"`
}

// ciMappingOut is a mapping as the API shows it (CiMapping): the resolved defaults, the version, and on the
// answer of a save the warnings.
type ciMappingOut struct {
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Priority      int               `json:"priority"`
	Enabled       bool              `json:"enabled"`
	Match         claims.Node       `json:"match"`
	Grants        ciGrantsOut       `json:"grants"`
	MaxTTLSeconds *int64            `json:"maxTtlSeconds"`
	Options       ciOptionsOut      `json:"options"`
	Labels        map[string]string `json:"labels"`
	Tier          string            `json:"tier"`
	Project       string            `json:"project,omitempty"`
	Delegation    string            `json:"delegation,omitempty"`
	Issuer        string            `json:"issuer"`
	Suspended     bool              `json:"suspended,omitempty"`
	Version       int64             `json:"version"`
	CreatedBy     string            `json:"createdBy"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
	Warnings      *[]claims.Warning `json:"warnings,omitempty"`
	// Provisioning is what a provisioning choice administers (R-CI-040), absent on every other mapping.
	Provisioning *claims.Provisioning `json:"provisioning,omitempty"`
	// Unconfirmed is the note of R-CI-032: branch, identity or null.
	Unconfirmed *string `json:"unconfirmedProtection"`
	// ManagedBy is the pipeline that wrote the mapping last (terraform-provider.md R-TFP-013): on the read of one mapping of the
	// system tier or a project's and on the answer of its save.
	ManagedBy *gen.ManagedBy `json:"managedBy,omitempty"`
}

// savedMappingOut is the answer of a save: mappingOut with the save's warnings and, after them, package_patterns_hide_index for
// each inline grant that narrows by package the read of a repository whose clients need an index of the whole repository
// (R-AUTHZ-045, Q-AUTHZ-459), as the policy's validation decides it. The selectors are read in the project of a project mapping,
// else in the instance context, over the installed index; a template covers nothing here. Only the repositories the saver may read
// count (Q-AUTHZ-461): the answer tells a holder of ci:write nothing of a repository hidden from it.
func (s *Server) savedMappingOut(ctx context.Context, saver authz.Subject, res ci.MappingResult) ciMappingOut {
	warnings := slices.Clone(res.Warnings)
	if e := s.o.Authz.Engine; e != nil {
		in := qname.Context{Project: res.Mapping.Project}
		for i, g := range res.Mapping.Grants.Inline {
			if g.Packages == nil {
				continue
			}
			actions := make([]string, len(g.Actions))
			for j, a := range g.Actions {
				actions[j] = string(a)
			}
			if e.HidesIndexFor(ctx, saver, in, g.Repositories, authz.PatternLists{Include: g.Packages.Include, Exclude: g.Packages.Exclude}, actions) {
				warnings = append(warnings, claims.Warning{
					Code: reason.WarnPackagePatternsHideIndex, Pointer: "/grants/inline/" + strconv.Itoa(i) + "/packages",
					Detail: "the grant narrows by package the read of a Debian, RPM or apk repository: APT, dnf and apk get no index of it " +
						"and install nothing from it; let the grant read such a repository whole",
				})
			}
		}
	}
	return mappingOut(res.Mapping, warnings, true)
}

func mappingOut(m ci.Mapping, warnings []claims.Warning, saved bool) ciMappingOut {
	out := ciMappingOut{
		Name: m.Name, Description: m.Description, Priority: m.Priority, Enabled: m.Enabled,
		Match: m.Match, Grants: grantsOut(m.Grants), MaxTTLSeconds: m.MaxTTLSeconds,
		Options: ciOptionsOut{AllowUnprotectedRefs: m.Options.AllowUnprotectedRefs},
		Labels:  m.Labels,
		Tier:    m.Tier, Project: m.Project, Delegation: m.Delegation, Issuer: m.Issuer, Suspended: m.Suspended, Version: m.Version, CreatedBy: m.CreatedBy,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt, Provisioning: m.Options.Provisioning,
	}
	if out.Labels == nil {
		out.Labels = map[string]string{}
	}
	if m.Unconfirmed != claims.Confirmed {
		v := string(m.Unconfirmed)
		out.Unconfirmed = &v
	}
	if saved {
		if warnings == nil {
			warnings = []claims.Warning{}
		}
		out.Warnings = &warnings
	}
	return out
}

func mappingListOut(ms []ci.Mapping) map[string]any {
	items := make([]ciMappingOut, 0, len(ms))
	for _, m := range ms {
		items = append(items, mappingOut(m, nil, false))
	}
	return map[string]any{"items": items}
}

func mappingHref(r *http.Request, issuer, delegation, name string) string {
	href := "/api/v1/ci/issuers/" + issuer + "/mappings/" + name
	if delegation != "" {
		href += "?tier=" + ci.DelegationTier(delegation)
	}
	return location(r, href)
}

// tierParam reads the tier of the issuer's mapping routes (R-CI-019, R-CI-023): "" for the system tier (no parameter or
// `system`), the delegation's ID for `delegation:<id>`. A project's tier is addressed under the project's routes, and the
// every-job mapping under its own; any other value is 400.
func tierParam(t *gen.CiTier) (string, error) {
	switch {
	case t == nil || *t == "" || *t == ci.TierSystem:
		return "", nil
	}
	id, ok := strings.CutPrefix(*t, ci.DelegationTier(""))
	if !ok || id == "" {
		return "", errs.E(errs.Invalid, errs.CodeValidation, "The tier is system or delegation:<id>; a project's mappings are under /api/v1/projects/{projectKey}/ci.",
			errs.WithFields(errs.FieldError{Pointer: "/tier", Code: "invalid_value", Detail: "tier is system or delegation:<id>."}))
	}
	return id, nil
}

// ciDelegationService is the service of the delegations' tiers; nil answers 503.
func (s *Server) ciDelegationService() (ci.Delegations, error) {
	if s.o.CI.Delegations == nil {
		return nil, unavailable("The CI delegation service")
	}
	return s.o.CI.Delegations, nil
}

// ListCiMappings implements GET /api/v1/ci/issuers/{issuer}/mappings: every tier, or with ?tier=delegation:<id> that
// delegation's alone (R-CI-023).
func (s *Server) ListCiMappings(w http.ResponseWriter, r *http.Request, issuer string, params gen.ListCiMappingsParams) {
	delegation, err := tierParam(params.Tier)
	var list []ci.Mapping
	switch {
	case err != nil:
	case delegation != "":
		var d ci.Delegations
		if d, err = s.ciDelegationService(); err == nil {
			list, err = d.ListDelegated(r.Context(), issuer, delegation)
		}
	default:
		var svc ci.Mappings
		if svc, err = s.ciMappingService(); err == nil {
			list, err = svc.List(r.Context(), issuer)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, mappingListOut(list))
}

// CreateCiMapping implements POST /api/v1/ci/issuers/{issuer}/mappings: a system mapping, or with ?tier=delegation:<id> a
// mapping of the delegation's tier within its bounds (403 outside_delegation, R-CI-023).
func (s *Server) CreateCiMapping(w http.ResponseWriter, r *http.Request, issuer string, params gen.CreateCiMappingParams) {
	delegation, err := tierParam(params.Tier)
	if err == nil {
		err = refuseExternalIssuer(r.Context())
	}
	var in ci.MappingInput
	var body []byte
	if err == nil {
		in, body, err = s.decodeMappingBody(w, r)
	}
	if err == nil {
		err = s.refuseInlinePaths(in, "")
	}
	var create func(ctx context.Context, tx meta.Tx, actor ci.Actor) (ci.MappingResult, error)
	switch {
	case err != nil:
	case delegation != "":
		var d ci.Delegations
		if d, err = s.ciDelegationService(); err == nil {
			create = func(ctx context.Context, tx meta.Tx, actor ci.Actor) (ci.MappingResult, error) {
				return d.CreateDelegatedTx(ctx, tx, actor, issuer, delegation, in)
			}
		}
	default:
		var svc ci.Mappings
		if svc, err = s.ciMappingService(); err == nil {
			create = func(ctx context.Context, tx meta.Tx, actor ci.Actor) (ci.MappingResult, error) {
				return svc.CreateTx(ctx, tx, actor, issuer, in)
			}
		}
	}
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	if err == nil {
		err = s.idem.Do(w, r, body, s.mappingCreate(r, create, func(m ci.Mapping) string { return mappingHref(r, issuer, delegation, m.Name) }))
	}
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// mappingCreate is the idempotent create of a mapping (R-API-014): the change in the transaction of the key, 201 with the
// mapping, its Location and its ETag.
func (s *Server) mappingCreate(r *http.Request, create func(ctx context.Context, tx meta.Tx, actor ci.Actor) (ci.MappingResult, error), href func(ci.Mapping) string) IdempotentOp {
	actor := caller(r)
	return IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
		res, err := create(ctx, tx, actor)
		if err != nil {
			return Outcome{}, err
		}
		out := s.savedMappingOut(ctx, actor, res)
		// The create has not committed: its marker is read in its transaction (R-TFP-013).
		if out.ManagedBy, err = markerInTx(ctx, tx, managed.CIMapping(res.Mapping.ID)); err != nil {
			return Outcome{}, err
		}
		return Outcome{
			Status: http.StatusCreated, Body: out,
			Header: map[string]string{"Location": href(res.Mapping), "ETag": ETag(res.Mapping.Version, "")},
		}, nil
	}}
}

// GetCiMapping implements GET /api/v1/ci/issuers/{issuer}/mappings/{name}.
func (s *Server) GetCiMapping(w http.ResponseWriter, r *http.Request, issuer, name string, params gen.GetCiMappingParams) {
	delegation, err := tierParam(params.Tier)
	var m ci.Mapping
	switch {
	case err != nil:
	case delegation != "":
		var d ci.Delegations
		if d, err = s.ciDelegationService(); err == nil {
			m, err = d.GetDelegated(r.Context(), issuer, delegation, name)
		}
	default:
		var svc ci.Mappings
		if svc, err = s.ciMappingService(); err == nil {
			m, err = svc.Get(r.Context(), issuer, name)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.writeMapping(w, r, m)
}

// writeMapping answers the read of one mapping with its marker (R-TFP-013).
func (s *Server) writeMapping(w http.ResponseWriter, r *http.Request, m ci.Mapping) {
	if NotModified(w, r, ETag(m.Version, "")) {
		return
	}
	out := mappingOut(m, nil, false)
	var err error
	if out.ManagedBy, err = s.markerOf(r.Context(), managed.CIMapping(m.ID)); err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	SetETag(w, m.Version, "")
	writeJSON(w, r, http.StatusOK, out)
}

// writeMappingSave answers the save of a mapping with its marker, read after the commit (R-TFP-013).
func (s *Server) writeMappingSave(w http.ResponseWriter, r *http.Request, res ci.MappingResult) {
	out := s.savedMappingOut(r.Context(), caller(r), res)
	out.ManagedBy = s.markerAfterWrite(r, managed.CIMapping(res.Mapping.ID))
	SetETag(w, res.Mapping.Version, "")
	writeJSON(w, r, http.StatusOK, out)
}

// ReplaceCiMapping implements PUT /api/v1/ci/issuers/{issuer}/mappings/{name}.
func (s *Server) ReplaceCiMapping(w http.ResponseWriter, r *http.Request, issuer, name string, params gen.ReplaceCiMappingParams) {
	delegation, err := tierParam(params.Tier)
	if err == nil {
		err = refuseExternalIssuer(r.Context())
	}
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	if err == nil {
		err = pre.Require()
	}
	var in ci.MappingInput
	if err == nil {
		in, err = s.decodeMapping(w, r)
	}
	if err == nil {
		err = s.refuseInlinePaths(in, "")
	}
	var res ci.MappingResult
	switch {
	case err != nil:
	case delegation != "":
		var d ci.Delegations
		if d, err = s.ciDelegationService(); err == nil {
			res, err = d.ReplaceDelegated(r.Context(), caller(r), issuer, delegation, name, expectedRevision(pre), in)
		}
	default:
		var svc ci.Mappings
		if svc, err = s.ciMappingService(); err == nil {
			res, err = svc.Replace(r.Context(), caller(r), issuer, name, expectedRevision(pre), in)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.writeMappingSave(w, r, res)
}

// DeleteCiMapping implements DELETE /api/v1/ci/issuers/{issuer}/mappings/{name}.
func (s *Server) DeleteCiMapping(w http.ResponseWriter, r *http.Request, issuer, name string, params gen.DeleteCiMappingParams) {
	delegation, err := tierParam(params.Tier)
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	switch {
	case err != nil:
	case delegation != "":
		var d ci.Delegations
		if d, err = s.ciDelegationService(); err == nil {
			err = d.DeleteDelegated(r.Context(), caller(r), issuer, delegation, name, expectedRevision(pre))
		}
	default:
		var svc ci.Mappings
		if svc, err = s.ciMappingService(); err == nil {
			err = svc.Delete(r.Context(), caller(r), issuer, name, expectedRevision(pre))
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ciEvaluateIn is the request body of the dry run (CiEvaluateRequest).
type ciEvaluateIn struct {
	Claims json.RawMessage `json:"claims"`
	Scope  *string         `json:"scope"`
	Now    *int64          `json:"now"`
}

// decodeEvaluate reads the claim set of a dry run. The claims keep their JSON numbers (jws.DecodeObject), so
// a NumericDate is not rounded and the time check of the request reads them as the exchange does.
func (s *Server) decodeEvaluate(w http.ResponseWriter, r *http.Request) (ci.EvaluateRequest, error) {
	var body ciEvaluateIn
	if err := DecodeJSON(w, r, &body, s.bodyLimit()); err != nil {
		return ci.EvaluateRequest{}, err
	}
	if len(body.Claims) == 0 || string(body.Claims) == "null" {
		return ci.EvaluateRequest{}, errs.E(errs.Invalid, errs.CodeValidation, "The member claims is required.",
			errs.WithFields(errs.FieldError{Pointer: "/claims", Code: "required", Detail: "The dry run takes a claim set, never a token."}))
	}
	cl, err := jws.DecodeObject(body.Claims)
	if err != nil {
		return ci.EvaluateRequest{}, errs.E(errs.Invalid, errs.CodeValidation, "The claims are not a JSON object.",
			errs.WithFields(errs.FieldError{Pointer: "/claims", Code: "invalid_value", Detail: "The claim set is a JSON object without duplicate member names."}))
	}
	return ci.EvaluateRequest{Claims: cl, Scope: derefStr(body.Scope), Now: body.Now}, nil
}

type ciTraceOut struct {
	Tier        string              `json:"tier"`
	Mapping     string              `json:"mapping"`
	Matched     bool                `json:"matched"`
	Contributes bool                `json:"contributes"`
	FailedLeaf  *string             `json:"failedLeaf,omitempty"`
	Detail      string              `json:"detail,omitempty"`
	Leaves      []claims.LeafResult `json:"leaves"`
}

type ciEvaluateOut struct {
	Trace      []ciTraceOut     `json:"trace"`
	Selected   []string         `json:"selected"`
	Failure    string           `json:"failure,omitempty"`
	Detail     string           `json:"detail,omitempty"`
	Grants     *ciGrantsOut     `json:"grants,omitempty"`
	Scope      *string          `json:"scope,omitempty"`
	TTLSeconds *int64           `json:"ttlSeconds,omitempty"`
	Warnings   []claims.Warning `json:"warnings"`
	// ClaimGroups are the names groupsFromClaim rendered, with the group or the reason (CiClaimGroupOutcome).
	ClaimGroups []ciClaimGroupOut `json:"claimGroups"`
}

type ciClaimGroupOut struct {
	Name    string `json:"name"`
	GroupID string `json:"groupId,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

func evaluateOut(res ci.EvaluateResult) ciEvaluateOut {
	out := ciEvaluateOut{
		Trace: make([]ciTraceOut, 0, len(res.Trace)), Selected: orEmpty(res.Selected),
		Failure: string(res.Failure), Detail: res.Detail, Warnings: res.Warnings,
	}
	if out.Warnings == nil {
		out.Warnings = []claims.Warning{}
	}
	out.ClaimGroups = make([]ciClaimGroupOut, 0, len(res.ClaimGroups))
	for _, c := range res.ClaimGroups {
		out.ClaimGroups = append(out.ClaimGroups, ciClaimGroupOut{Name: c.Name, GroupID: c.GroupID, Reason: c.Reason})
	}
	for _, t := range res.Trace {
		e := ciTraceOut{Tier: t.Tier, Mapping: t.Mapping, Matched: t.Matched, Contributes: t.Contributes, Detail: t.Detail, Leaves: t.Leaves}
		if !t.Matched {
			leaf := t.FailedLeaf // "" is the root leaf
			e.FailedLeaf = &leaf
		}
		if e.Leaves == nil {
			e.Leaves = []claims.LeafResult{}
		}
		for i := range e.Leaves {
			if e.Leaves[i].Expected == nil {
				e.Leaves[i].Expected = []string{}
			}
			if e.Leaves[i].Actual == nil {
				e.Leaves[i].Actual = []string{}
			}
		}
		out.Trace = append(out.Trace, e)
	}
	if res.Failure == "" && res.Grants != nil {
		g := grantsOut(claims.Spec{Policies: res.Grants.Policies, Groups: res.Grants.Groups, Inline: res.Grants.Inline})
		out.Grants = &g
		scope, ttl := res.Scope, res.TTLSeconds
		out.Scope, out.TTLSeconds = &scope, &ttl
	}
	return out
}

// EvaluateCiMappings implements POST /api/v1/ci/issuers/{issuer}/evaluate.
func (s *Server) EvaluateCiMappings(w http.ResponseWriter, r *http.Request, issuer string, params gen.EvaluateCiMappingsParams) {
	delegation, err := tierParam(params.Tier)
	var req ci.EvaluateRequest
	if err == nil {
		req, err = s.decodeEvaluate(w, r)
	}
	var res ci.EvaluateResult
	switch {
	case err != nil:
	case delegation != "":
		var d ci.Delegations
		if d, err = s.ciDelegationService(); err == nil {
			res, err = d.EvaluateDelegated(r.Context(), issuer, delegation, req)
		}
	default:
		var svc ci.Mappings
		if svc, err = s.ciMappingService(); err == nil {
			res, err = svc.Evaluate(r.Context(), issuer, req)
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, evaluateOut(res))
}
