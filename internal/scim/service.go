package scim

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/auth/oidc"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
)

// PathPrefix is where the SCIM routes live; the chain's refusals below it are answered in SCIM's error shape (WriteError).
const PathPrefix = "/api/v1/scim/v2/"

// maxBody bounds a SCIM request body: a user or a group with its members, far below it.
const maxBody = 1 << 20

// Op is one operation of the SCIM routes; the management API's handlers name it.
type Op string

// The operations.
const (
	OpServiceProviderConfig Op = "serviceProviderConfig"
	OpResourceTypes         Op = "resourceTypes"
	OpSchemas               Op = "schemas"
	OpListUsers             Op = "listUsers"
	OpCreateUser            Op = "createUser"
	OpGetUser               Op = "getUser"
	OpReplaceUser           Op = "replaceUser"
	OpPatchUser             Op = "patchUser"
	OpDeleteUser            Op = "deleteUser"
	OpListGroups            Op = "listGroups"
	OpCreateGroup           Op = "createGroup"
	OpGetGroup              Op = "getGroup"
	OpReplaceGroup          Op = "replaceGroup"
	OpPatchGroup            Op = "patchGroup"
	OpDeleteGroup           Op = "deleteGroup"
)

// resource and operation are the labels of quader_scim_requests_total.
func (op Op) labels() (resource, operation string) {
	s := string(op)
	switch {
	case op == OpServiceProviderConfig || op == OpResourceTypes || op == OpSchemas:
		return "discovery", "get"
	case strings.HasSuffix(s, "Users") || strings.HasSuffix(s, "User"):
		resource = "User"
	default:
		resource = "Group"
	}
	for _, verb := range []string{"list", "create", "get", "replace", "patch", "delete"} {
		if strings.HasPrefix(s, verb) {
			return resource, verb
		}
	}
	return resource, s
}

// Options configure [New].
type Options struct {
	Manager *principal.Manager
	Config  config.AuthSCIM
	// Link is the pending identity of a created user: auth.scim.login_provider and its issuer.
	Link principal.PendingIdentity
	// UsernamePrefix is the login provider's username_prefix; userName maps as the provider's username claim does (R-AUTH-007).
	UsernamePrefix string
	// BreakGlass is the local administrator's username, a reserved name.
	BreakGlass string
	// Registry receives quader_scim_requests_total; nil registers nothing.
	Registry prometheus.Registerer
}

// OptionsFrom fills the options a configuration decides: the switch, the link of a created user to auth.scim.login_provider with
// its issuer, the provider's username prefix and the local administrator's reserved name.
func OptionsFrom(auth config.Auth, m *principal.Manager, reg prometheus.Registerer) Options {
	o := Options{Manager: m, Config: auth.SCIM, BreakGlass: auth.BreakGlass.Username, Registry: reg}
	if p, ok := auth.OIDC.Providers[auth.SCIM.LoginProvider]; ok {
		o.Link = principal.PendingIdentity{Provider: auth.SCIM.LoginProvider, Issuer: p.Issuer}
		o.UsernamePrefix = p.UsernamePrefix
	}
	return o
}

// Service serves the SCIM routes.
type Service struct {
	o        Options
	requests *prometheus.CounterVec
}

// New creates the service and registers its metric.
func New(o Options) (*Service, error) {
	s := &Service{o: o, requests: prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "quader_scim_requests_total",
		Help: "SCIM requests of the identity provider by resource (User, Group, discovery), operation and answered status (R-AUTH-039).",
	}, []string{"resource", "operation", "status"})}
	if o.Registry != nil {
		if err := o.Registry.Register(s.requests); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// statusWriter keeps the status for the metric.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Serve answers one SCIM operation; id is the {id} of the route, "" for the others. A nil service answers as switched off.
func (s *Service) Serve(w http.ResponseWriter, r *http.Request, op Op, id string) {
	sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	if s != nil {
		defer func() {
			res, verb := op.labels()
			s.requests.WithLabelValues(res, verb, strconv.Itoa(sw.status)).Inc()
		}()
	}
	if s == nil || !s.o.Config.Enabled || s.o.Manager == nil {
		WriteError(sw, r, &scimError{status: http.StatusNotFound, detail: "SCIM provisioning is switched off on this installation (auth.scim.enabled)."})
		return
	}
	c, err := s.caller(r)
	if err != nil {
		WriteError(sw, r, err)
		return
	}
	if err := s.dispatch(sw, r, c, op, id); err != nil {
		WriteError(sw, r, err)
	}
}

// caller admits a token of the SCIM connector and nothing else: a session cookie, another credential and another principal's
// token authenticate nothing here (Q-AUTH-660).
func (s *Service) caller(r *http.Request) (principal.Caller, error) {
	p := caller.PrincipalFrom(r.Context())
	cred := p.Credential
	if p.Anonymous || cred.Method != caller.MethodBearer || cred.TokenType != caller.TokenSAT {
		return principal.Caller{}, &scimError{
			status: http.StatusUnauthorized,
			detail: "The SCIM endpoint accepts the SCIM connector's token as a bearer token only; a session and every other credential are refused.",
		}
	}
	ok, err := s.o.Manager.IsSCIMConnector(r.Context(), p.ID)
	if err != nil {
		return principal.Caller{}, err
	}
	if !ok {
		return principal.Caller{}, &scimError{
			status: http.StatusForbidden,
			detail: "The token is not one of the SCIM connector (the service account scim); the SCIM endpoint accepts no other.",
		}
	}
	return principal.Caller{Actor: edge.ActorFrom(p), Source: caller.SourceFrom(r.Context()), SCIM: true}, nil
}

func (s *Service) dispatch(w http.ResponseWriter, r *http.Request, c principal.Caller, op Op, id string) error {
	ctx := r.Context()
	switch op {
	case OpServiceProviderConfig:
		return write(w, http.StatusOK, serviceProviderConfigOf(ctx))
	case OpResourceTypes:
		return write(w, http.StatusOK, resourceTypes(ctx))
	case OpSchemas:
		return write(w, http.StatusOK, schemas())
	case OpListUsers:
		return s.listUsers(w, r)
	case OpCreateUser:
		return s.createUser(w, r, c)
	case OpGetUser:
		u, err := s.o.Manager.SCIMGetUser(ctx, id)
		if err != nil {
			return err
		}
		return write(w, http.StatusOK, userDoc(u, base(ctx)))
	case OpReplaceUser:
		return s.replaceUser(w, r, c, id)
	case OpPatchUser:
		return s.patchUser(w, r, c, id)
	case OpDeleteUser:
		return noContent(w, s.o.Manager.SCIMDeleteUser(ctx, c, id))
	case OpListGroups:
		return s.listGroups(w, r)
	case OpCreateGroup:
		return s.createGroup(w, r, c)
	case OpGetGroup:
		members := !excluded(r, "members")
		g, err := s.o.Manager.SCIMGetGroup(ctx, id, members)
		if err != nil {
			return err
		}
		return write(w, http.StatusOK, groupDoc(g, base(ctx), members))
	case OpReplaceGroup:
		return s.replaceGroup(w, r, c, id)
	case OpPatchGroup:
		return s.patchGroup(w, r, c, id)
	case OpDeleteGroup:
		return noContent(w, s.o.Manager.SCIMDeleteGroup(ctx, c, id))
	}
	return &scimError{status: http.StatusNotFound, detail: "No such SCIM operation."}
}

// base is the URL of /api/v1/scim/v2 on the endpoint that took the request (R-EP-003): the resources' locations name the address the
// identity provider calls, also where SCIM has an endpoint of its own (Q-EP-18010).
func base(ctx context.Context) string {
	return strings.TrimSuffix(httpserver.InfoFrom(ctx).BaseURL, "/") + strings.TrimSuffix(PathPrefix, "/")
}

func noContent(w http.ResponseWriter, err error) error {
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// write answers a SCIM document.
func write(w http.ResponseWriter, status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", MediaType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
	return nil
}

// decode reads a JSON body of application/scim+json or application/json, at most maxBody bytes.
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || (mt != MediaType && mt != "application/json") {
			return &scimError{status: http.StatusUnsupportedMediaType, detail: "The body must be application/scim+json or application/json."}
		}
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return &scimError{status: http.StatusRequestEntityTooLarge, detail: "The body is larger than 1 MiB."}
		}
		return invalidSyntax("The body could not be read.")
	}
	if json.Unmarshal(b, v) != nil {
		return invalidSyntax("The body is no JSON object of the resource.")
	}
	return nil
}

// excluded reports whether excludedAttributes names the attribute.
func excluded(r *http.Request, attr string) bool {
	for _, a := range strings.Split(r.URL.Query().Get("excludedAttributes"), ",") {
		if strings.EqualFold(strings.TrimSpace(a), attr) {
			return true
		}
	}
	return false
}

// page reads startIndex (1-based, at least 1) and count (0 to MaxCount, default 100).
func page(r *http.Request) (start, count int, err error) {
	start, count = 1, defaultCount
	qv := r.URL.Query()
	if v := qv.Get("startIndex"); v != "" {
		// A number beyond an int reads as the nearest one. The store counts in 32 bits, and a page that starts past every resource is
		// empty, whatever number asked for it.
		n, perr := strconv.Atoi(v)
		if perr != nil && !errors.Is(perr, strconv.ErrRange) {
			return 0, 0, invalidValue("startIndex is not a number.")
		}
		start = min(max(n, 1), math.MaxInt32)
	}
	if v := qv.Get("count"); v != "" {
		n, perr := strconv.Atoi(v)
		if perr != nil {
			return 0, 0, invalidValue("count is not a number.")
		}
		count = min(max(n, 0), MaxCount)
	}
	return start, count, nil
}

func invalidFilter() error {
	return &scimError{
		status: http.StatusBadRequest, scimType: "invalidFilter",
		detail: `Only one comparison of the form <attribute> eq "<value>" is supported.`,
	}
}

func list(total, start int, items []any) ListResponse {
	return ListResponse{Schemas: []string{SchemaListResponse}, TotalResults: total, StartIndex: start, ItemsPerPage: len(items), Resources: items}
}

func (s *Service) listUsers(w http.ResponseWriter, r *http.Request) error {
	f, ok := parseFilter(r.URL.Query().Get("filter"), userFilterAttrs)
	if !ok {
		return invalidFilter()
	}
	if f.Attr == "userName" {
		// The filter names the provider's spelling; the user holds the mapped one.
		if name, ok := s.userName(f.Value); ok {
			f.Value = name
		}
	}
	start, count, err := page(r)
	if err != nil {
		return err
	}
	total, users, err := s.o.Manager.SCIMListUsers(r.Context(), f, start-1, count)
	if err != nil {
		return err
	}
	items := make([]any, 0, len(users))
	for _, u := range users {
		items = append(items, userDoc(u, base(r.Context())))
	}
	return write(w, http.StatusOK, list(total, start, items))
}

// userName maps a SCIM userName to the username (R-AUTH-007 with the login provider's prefix).
func (s *Service) userName(raw string) (string, bool) {
	return oidc.NormalizeUsername(raw, s.o.UsernamePrefix, s.o.BreakGlass)
}

// userInput maps a User resource; active is nil when the resource leaves it out.
func (s *Service) userInput(in userIn) (principal.SCIMUser, error) {
	name, ok := s.userName(in.UserName)
	if !ok {
		return principal.SCIMUser{}, invalidValue("userName " + strconv.Quote(in.UserName) + " does not map to a valid username (ASCII, ^[a-z0-9][a-z0-9._@+-]{0,127}$ after lower case, not reserved).")
	}
	out := principal.SCIMUser{UserName: name, ExternalID: in.ExternalID, Email: primaryEmail(in.Emails), DisplayName: in.displayName()}
	if len(in.Active) > 0 {
		b, ok := boolValue(in.Active)
		if !ok {
			return principal.SCIMUser{}, invalidValue("active is not a boolean.")
		}
		out.Active = &b
	}
	return out, nil
}

func (s *Service) createUser(w http.ResponseWriter, r *http.Request, c principal.Caller) error {
	var in userIn
	if err := decode(w, r, &in); err != nil {
		return err
	}
	u, err := s.userInput(in)
	if err != nil {
		return err
	}
	rec, err := s.o.Manager.SCIMCreateUser(r.Context(), c, u, s.o.Link)
	if err != nil {
		return err
	}
	doc := userDoc(rec, base(r.Context()))
	w.Header().Set("Location", doc.Meta.Location)
	return write(w, http.StatusCreated, doc)
}

func (s *Service) replaceUser(w http.ResponseWriter, r *http.Request, c principal.Caller, id string) error {
	var in userIn
	if err := decode(w, r, &in); err != nil {
		return err
	}
	u, err := s.userInput(in)
	if err != nil {
		return err
	}
	rec, err := s.o.Manager.SCIMUpdateUser(r.Context(), c, id, u)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, userDoc(rec, base(r.Context())))
}

func (s *Service) patchUser(w http.ResponseWriter, r *http.Request, c principal.Caller, id string) error {
	var req patchRequest
	if err := decode(w, r, &req); err != nil {
		return err
	}
	cur, err := s.o.Manager.SCIMGetUser(r.Context(), id)
	if err != nil {
		return err
	}
	st := stateOf(cur)
	if err := applyUserPatch(&st, req.Operations); err != nil {
		return err
	}
	name := cur.Name
	if st.UserName != cur.Name {
		mapped, ok := s.userName(st.UserName)
		if !ok {
			return invalidValue("userName " + strconv.Quote(st.UserName) + " does not map to a valid username.")
		}
		name = mapped
	}
	active := st.Active
	rec, err := s.o.Manager.SCIMUpdateUser(r.Context(), c, id, principal.SCIMUser{
		UserName: name, ExternalID: st.ExternalID, Email: st.Email, DisplayName: st.DisplayName, Active: &active,
	})
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, userDoc(rec, base(r.Context())))
}

func (s *Service) listGroups(w http.ResponseWriter, r *http.Request) error {
	f, ok := parseFilter(r.URL.Query().Get("filter"), groupFilterAttrs)
	if !ok {
		return invalidFilter()
	}
	start, count, err := page(r)
	if err != nil {
		return err
	}
	members := !excluded(r, "members")
	total, groups, err := s.o.Manager.SCIMListGroups(r.Context(), f, start-1, count, members)
	if err != nil {
		return err
	}
	items := make([]any, 0, len(groups))
	for _, g := range groups {
		items = append(items, groupDoc(g, base(r.Context()), members))
	}
	return write(w, http.StatusOK, list(total, start, items))
}

func (s *Service) createGroup(w http.ResponseWriter, r *http.Request, c principal.Caller) error {
	var in groupIn
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var members []string
	if in.Members != nil {
		members = memberIDs(*in.Members)
	}
	g, err := s.o.Manager.SCIMCreateGroup(r.Context(), c, in.DisplayName, in.ExternalID, members)
	if err != nil {
		return err
	}
	doc := groupDoc(g, base(r.Context()), true)
	w.Header().Set("Location", doc.Meta.Location)
	return write(w, http.StatusCreated, doc)
}

func (s *Service) replaceGroup(w http.ResponseWriter, r *http.Request, c principal.Caller, id string) error {
	var in groupIn
	if err := decode(w, r, &in); err != nil {
		return err
	}
	ids := []string{}
	if in.Members != nil {
		ids = memberIDs(*in.Members)
	}
	g, err := s.o.Manager.SCIMUpdateGroup(r.Context(), c, id, &in.DisplayName, &in.ExternalID, principal.SCIMMembers{Replace: &ids})
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, groupDoc(g, base(r.Context()), true))
}

func (s *Service) patchGroup(w http.ResponseWriter, r *http.Request, c principal.Caller, id string) error {
	var req patchRequest
	if err := decode(w, r, &req); err != nil {
		return err
	}
	p, err := applyGroupPatch(req.Operations)
	if err != nil {
		return err
	}
	g, err := s.o.Manager.SCIMUpdateGroup(r.Context(), c, id, p.Name, p.ExternalID, p.Members)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, groupDoc(g, base(r.Context()), !excluded(r, "members")))
}

// WriteError answers err in the SCIM error shape (RFC 7644 section 3.12): the refusals of the service and of the chain below
// PathPrefix (the authentication stage's 401, the rate limits' 429), so an identity provider's log shows status, scimType and
// detail. The request ID header is the chain's, as on every answer.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e := toSCIMError(err)
	if e.status >= http.StatusInternalServerError {
		httpserver.Logger(r.Context()).Error("a SCIM request failed", "error", err)
	}
	if pe, ok := errs.As(err); ok {
		if pe.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(pe.RetryAfter.Seconds()+0.999)))
		}
		if pe.Challenge != "" {
			w.Header().Set("WWW-Authenticate", pe.Challenge)
		}
	}
	if e.status == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="quader"`)
	}
	_ = write(w, e.status, Error{Schemas: []string{SchemaError}, Status: strconv.Itoa(e.status), ScimType: e.scimType, Detail: e.detail})
}

// toSCIMError maps an error to the SCIM error response: the status of its kind, scimType uniqueness for a name or externalId
// another resource holds, invalidValue for a refused value.
func toSCIMError(err error) *scimError {
	var se *scimError
	if errors.As(err, &se) {
		return se
	}
	e, ok := errs.As(err)
	if !ok || errors.Is(err, context.Canceled) {
		return &scimError{status: http.StatusInternalServerError, detail: "The request could not be completed."}
	}
	out := &scimError{status: e.Status(), detail: e.Detail}
	switch {
	case e.Code == errs.CodeAlreadyExists:
		out.scimType = "uniqueness"
	case out.status == http.StatusBadRequest || out.status == http.StatusUnprocessableEntity:
		out.status, out.scimType = http.StatusBadRequest, "invalidValue"
	case out.status >= http.StatusInternalServerError && out.status != http.StatusServiceUnavailable:
		out.detail = "The request could not be completed."
	}
	if out.detail == "" {
		out.detail = http.StatusText(out.status)
	}
	return out
}
