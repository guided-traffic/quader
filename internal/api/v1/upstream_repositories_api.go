package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// The operations of the well-known repositories of the built-in project upstream (R-API-083, R-REPO-073): the admin page's list
// and item, the state, the level of one and of all, the address and the account. They read with repositories:read-config and write
// with repositories:write-config (R-AUTHZ-041, Q-AUTHZ-303); the address and the account need a recent sign-in and If-Match, a raised
// level asks for a recent sign-in inside the write. The rules are the repository service's (internal/repository/upstream_ops.go).

// ScannerInUse reports whether the work a system repository serves reads through it, from the configuration of the replica that
// answers (R-REPO-070, R-REPO-075, Q-REPO-380): the item of the system repository shows it as inUse.
type ScannerInUse func() bool

// UpstreamServices are what the operations of the well-known repositories need beyond Options.Repositories.
type UpstreamServices struct {
	// ScannerTrivyInUse is the image scanning's answer for scanner-trivy; nil reads as not in use. The scanning's package of the
	// analyser's database supplies it (vulnerability-scanning.md R-VULN-044).
	ScannerTrivyInUse ScannerInUse
	// ScannerGrypeInUse is the same answer for scanner-grype (R-VULN-057).
	ScannerGrypeInUse ScannerInUse
	// ClamavInUse is the malware scanning's answer for clamav: the scanning is on and malware.database.repository names it
	// (malware-scanning.md R-MAL-011); nil reads as not in use.
	ClamavInUse ScannerInUse
}

// inUse answers the use of a system repository by its key.
func (u UpstreamServices) inUse(key string) bool {
	var f ScannerInUse
	switch key {
	case wellknown.ScannerTrivyKey:
		f = u.ScannerTrivyInUse
	case wellknown.ScannerGrypeKey:
		f = u.ScannerGrypeInUse
	case wellknown.ClamavKey:
		f = u.ClamavInUse
	}
	return f != nil && f()
}

// upstreamServes reports whether a repository serves in the sense of Q-AUTHZ-305: a repository of the built-in project upstream that
// is switched on, not being deleted and not closed to clients (a system repository, unless its clients are switched on: upstream/clamav,
// R-REPO-075); a repository of any other project always passes. A caller without
// repositories:read-config sees the project upstream (readsUpstream) and lists and is suggested its repositories (Q-AUTHZ-306) only
// through such a one, so a preset that is internal and off (Q-REPO-388) shows nobody anything until it is switched on.
func upstreamServes(r repository.Repository) bool {
	return !wellknown.IsProject(r.Name.Project) || (!r.Disabled && r.Lifecycle != repository.Deleting && !r.Upstream.Closed())
}

// listedInMainArea reports whether the lists and the suggestions of the main area name a repository (R-UI-190, Q-UI-2396): a
// registry of the project upstream that an administrator has not switched on, or switched off, or that the product retired, is named
// to nobody, an administrator included, who sees and switches it in the admin area (listUpstreamRepositories); to a caller without
// repositories:read-config only a repository that serves (Q-AUTHZ-306). A project's own repository its Owner disabled is no registry
// of upstream and passes.
func listedInMainArea(r repository.Repository, readsConfig bool) bool {
	return !r.Placeholder() && (readsConfig || upstreamServes(r))
}

// mainAreaRepositories is a snapshot's repositories without the registries of the project upstream that are not switched on: the
// package, file and finding views of the main area build their scope on it, so that nothing they list, count or suggest comes from
// such a registry, for any caller (Q-UI-2396). The snapshot's slice is not changed.
func mainAreaRepositories(repos []repository.Repository) []repository.Repository {
	return slices.DeleteFunc(slices.Clone(repos), repository.Repository.Placeholder)
}

// upstreamCaller is the caller of a write: the actor, the administrator's choice of a restricted level (R-AUTHZ-037), and the
// recent-sign-in gate of a raised level (R-API-007).
func (s *Server) upstreamCaller(r *http.Request) (repository.Caller, error) {
	c := s.repositoryCaller(r)
	var err error
	if c.MayChooseRestricted, err = s.holds(r.Context(), string(authz.SecuritySettingsWrite)); err != nil {
		return repository.Caller{}, err
	}
	c.RaiseGate = func(context.Context) error { return s.requireRecentAuth(r) }
	return c, nil
}

// toUpstream renders an item; inUse is answered for a system repository from the replica's configuration, and the address of the
// clients of upstream/clamav is the protocol base on the host that serves packages (Q-API-382, endpoints.md Q-EP-65420).
func (s *Server) toUpstream(bases addressBases, it repository.UpstreamItem) gen.UpstreamRepository {
	out := gen.UpstreamRepository{
		Key: it.Key, Name: wellknown.ProjectKey + "/" + it.Key, Format: it.Format, Kind: gen.UpstreamRepositoryKind(it.Kind),
		DisplayName: it.DisplayName, Visibility: gen.VisibilityLevel(it.Visibility), Fixed: make([]gen.UpstreamRepositoryFixed, 0, len(it.Fixed)),
		ListedBy: it.ListedBy, ListedByProjects: it.ListedByProjects, ListedByNames: it.ListedByNames, ConfigVersion: int(it.ConfigVersion),
		StoredFiles: it.StoredFiles, StoredBytes: it.StoredBytes,
		Address: gen.UpstreamRepositoryAddressInfo{
			Url: it.Address.URL, ExtraHosts: genHosts(it.Address.ExtraHosts), UpstreamKeys: genKeys(it.Address.UpstreamKeys),
			Overridden: it.Address.Overridden, MaxUpstreamRequestsPerMinute: genPace(it.Address.RequestsPerMinute),
			Product: gen.UpstreamProductAddress{
				Url: it.Address.Product.URL, ExtraHosts: genHosts(it.Address.Product.ExtraHosts), UpstreamKeys: genKeys(it.Address.Product.UpstreamKeys),
				MaxUpstreamRequestsPerMinute: genPace(it.Address.Product.RequestsPerMinute),
			},
		},
		Account: genAccount(it.Account), AccountRaisesLimit: it.AccountRaisesLimit, Bastions: s.genBastions(it.Bastions),
		Terms: genTerms(it.Terms), OldReleases: oldReleasesRep(it.OldReleases), AsksContact: it.AsksContact,
	}
	for _, f := range it.Fixed {
		out.Fixed = append(out.Fixed, gen.UpstreamRepositoryFixed(f))
	}
	if it.Clients != nil {
		out.Clients = &gen.UpstreamRepositoryClients{
			Enabled: it.Clients.Enabled, Address: clientsAddress(bases, it.Format, it.Key),
			CertificateAddresses: s.certificateAddresses(it.Format, it.Key),
		}
	}
	if out.ListedByNames == nil {
		out.ListedByNames = []string{}
	}
	if it.Kind == wellknown.KindSystem {
		inUse := s.o.Upstream.inUse(it.Key)
		out.InUse = &inUse
	} else {
		st := gen.UpstreamRepositoryState(it.State)
		out.State = &st
	}
	if len(it.Warnings) > 0 {
		ws := make([]gen.RepositoryWarning, 0, len(it.Warnings))
		for _, w := range it.Warnings {
			p := w.Pointer
			ws = append(ws, gen.RepositoryWarning{Code: gen.RepositoryWarningCode(w.Code), Pointer: &p, Detail: w.Detail})
		}
		out.Warnings = &ws
	}
	return out
}

// genAccount renders the account: a declared one (R-REPO-077) with its Secret's name and its files' state, never a value.
func genAccount(a repository.UpstreamAccount) gen.UpstreamRepositoryAccountInfo {
	out := gen.UpstreamRepositoryAccountInfo{
		AuthMode: gen.UpstreamRepositoryAccountInfoAuthMode(a.AuthMode), Username: a.Username, Password: genSecret(a.Password),
		RemovedByUpdateAt: a.RemovedByUpdateAt, Source: gen.UpstreamRepositoryAccountInfoSource(a.Source), LastDownloadAt: a.LastDownloadAt,
	}
	if c := a.Configuration; c != nil {
		out.Configuration = &gen.UpstreamRepositoryAccountConfiguration{
			SecretName: c.SecretName, Since: c.Since, Files: gen.UpstreamRepositoryAccountConfigurationFiles(c.Files),
		}
	}
	if f := a.LastFailure; f != nil {
		out.LastFailure = &gen.UpstreamRepositoryAccountFailure{At: f.At, Code: f.Code}
	}
	return out
}

// genPace is a pace as the API shows it (R-REPO-3270): null for none.
func genPace(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func genHosts(in []repository.ExtraHost) []gen.RemoteExtraHost {
	out := make([]gen.RemoteExtraHost, 0, len(in))
	for _, h := range in {
		send := h.SendCredentials
		out = append(out, gen.RemoteExtraHost{Pattern: h.Pattern, SendCredentials: &send})
	}
	return out
}

func genKeys(in []repository.ArchiveKey) *[]gen.UpstreamArchiveKey {
	if in == nil {
		return nil
	}
	out := make([]gen.UpstreamArchiveKey, 0, len(in))
	for _, k := range in {
		out = append(out, gen.UpstreamArchiveKey{Fingerprint: k.Fingerprint, UserId: k.UserID, Created: k.Created, ExpiresAt: k.ExpiresAt})
	}
	return &out
}

// genSecret renders a stored secret field as the document does: {"set": true} or the reference.
func genSecret(f *repository.SecretField) *gen.SecretField {
	if f == nil {
		return nil
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return nil
	}
	var out gen.SecretField
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return &out
}

// clientsAddress is the address a ClamAV installation names in PrivateMirror: the format's protocol base of the repository on the
// host that serves packages, without its trailing slash (R-CLAMAV-006); nil where no such host can be named.
func clientsAddress(bases addressBases, format, key string) *string {
	base := bases(config.SurfacePackages, qname.Repo{Project: wellknown.ProjectKey, Key: key})
	if base == "" {
		return nil
	}
	return optString(upstreamProtocolBase(base, format, key))
}

// certificateAddresses are the protocol base of a repository of the project upstream on the base URL of every endpoint that admits
// client certificates (auth.client_certificates, formats/clamav.md R-CLAMAV-010), in the order of the endpoints' names; empty while
// none does. The page shows them in the fold Visibility (R-UI-188, Q-UI-905).
func (s *Server) certificateAddresses(format, key string) []string {
	out := []string{}
	for _, e := range s.o.Endpoints.Endpoints {
		if e.ClientCertificates {
			out = append(out, upstreamProtocolBase(e.BaseURL, format, key))
		}
	}
	return out
}

// upstreamProtocolBase is the protocol base of upstream/<key> of the format on a base URL, without its trailing slash (Q-CLAMAV-16).
func upstreamProtocolBase(baseURL, format, key string) string {
	tmpl := "/api/" + format + "/{project}/{key}/"
	if f, ok := formats.Lookup(format); ok {
		tmpl = f.Descriptor().ProtocolBasePath
	}
	return strings.TrimSuffix(baseURL, "/") + strings.TrimSuffix(qname.ProtocolBase(tmpl, qname.Repo{Project: wellknown.ProjectKey, Key: key}), "/")
}

// writeUpstream answers an item with its ETag.
func (s *Server) writeUpstream(w http.ResponseWriter, r *http.Request, it repository.UpstreamItem) {
	SetETag(w, it.ConfigVersion, "")
	writeJSON(w, r, http.StatusOK, s.toUpstream(s.addressBases(r.Context()), it))
}

// ListUpstreamRepositories implements GET /api/v1/upstream-repositories.
func (s *Server) ListUpstreamRepositories(w http.ResponseWriter, r *http.Request) {
	svc, err := s.repositoryService()
	var items []repository.UpstreamItem
	if err == nil {
		items, err = svc.UpstreamItems(r.Context())
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.UpstreamRepositoryList{Items: make([]gen.UpstreamRepository, 0, len(items))}
	bases := s.addressBases(r.Context())
	for _, it := range items {
		out.Items = append(out.Items, s.toUpstream(bases, it))
	}
	writeJSON(w, r, http.StatusOK, out)
}

// ListFormatUpstreamRepositories implements GET /api/v1/formats/{format}/upstream-repositories: the member picker's read for a
// writer of a virtual repository (Q-API-364). The declaration admits whoever holds repositories:write-config and the Owner of any
// project; the answer is the same for each of them.
func (s *Server) ListFormatUpstreamRepositories(w http.ResponseWriter, r *http.Request, format string) {
	if _, ok := formats.Lookup(format); !ok {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "No format has this name; GET /api/v1/formats lists the formats."))
		return
	}
	svc, err := s.repositoryService()
	var list []repository.UpstreamSummary
	if err == nil {
		list, err = svc.UpstreamSummaries(r.Context(), format)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := gen.UpstreamRepositorySummaryList{Items: make([]gen.UpstreamRepositorySummary, 0, len(list))}
	for _, it := range list {
		out.Items = append(out.Items, gen.UpstreamRepositorySummary{
			Key: it.Key, Name: wellknown.ProjectKey + "/" + it.Key, DisplayName: it.DisplayName,
			State: gen.UpstreamRepositoryState(it.State), Visibility: gen.VisibilityLevel(it.Visibility),
		})
	}
	writeJSON(w, r, http.StatusOK, out)
}

// GetUpstreamRepository implements GET /api/v1/upstream-repositories/{key}.
func (s *Server) GetUpstreamRepository(w http.ResponseWriter, r *http.Request, key gen.UpstreamRepositoryKey) {
	svc, err := s.repositoryService()
	var it repository.UpstreamItem
	if err == nil {
		it, err = svc.UpstreamItem(r.Context(), key)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	out := s.toUpstream(s.addressBases(r.Context()), it)
	tag := ETag(it.ConfigVersion, "")
	if out.Clients != nil {
		tag = withAddresses(r.Context(), tag, slices.DeleteFunc([]string{derefStr(out.Clients.Address)}, func(a string) bool { return a == "" }))
	}
	if NotModified(w, r, tag) {
		return
	}
	w.Header().Set("ETag", tag)
	writeJSON(w, r, http.StatusOK, out)
}

// SetUpstreamRepositoryState implements PUT /api/v1/upstream-repositories/{key}/state.
func (s *Server) SetUpstreamRepositoryState(w http.ResponseWriter, r *http.Request, key gen.UpstreamRepositoryKey, params gen.SetUpstreamRepositoryStateParams) {
	svc, err := s.repositoryService()
	var in gen.UpstreamRepositoryStateRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	if err == nil && in.State != gen.UpstreamRepositoryStateRequestStateOn && in.State != gen.UpstreamRepositoryStateRequestStateOff {
		err = errs.E(errs.Invalid, errs.CodeValidation, "state is on or off.", errs.WithFields(errs.NotOneOf("/state", gen.UpstreamRepositoryStateRequestStateOn, gen.UpstreamRepositoryStateRequestStateOff)))
	}
	var it repository.UpstreamItem
	if err == nil {
		// Switching on a repository that virtual repositories list asks before it lets their local packages shadow (R-REPO-048).
		c := s.repositoryCaller(r)
		c.ConfirmShadowing, c.TermsAccepted = confirmed(params.ConfirmShadowing), accepted(params.TermsAccepted)
		it, err = svc.SetUpstreamState(r.Context(), c, key, in.State == gen.UpstreamRepositoryStateRequestStateOn)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.writeUpstream(w, r, it)
}

// SetUpstreamRepositoryVisibility implements PUT /api/v1/upstream-repositories/{key}/visibility.
func (s *Server) SetUpstreamRepositoryVisibility(w http.ResponseWriter, r *http.Request, key gen.UpstreamRepositoryKey) {
	svc, err := s.repositoryService()
	var level string
	if err == nil {
		level, err = s.upstreamLevel(w, r)
	}
	var c repository.Caller
	if err == nil {
		c, err = s.upstreamCaller(r)
	}
	var it repository.UpstreamItem
	if err == nil {
		it, err = svc.SetUpstreamVisibility(r.Context(), c, key, level)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.writeUpstream(w, r, it)
}

// SetUpstreamRepositoryClients implements PUT /api/v1/upstream-repositories/{key}/clients: the switch "ClamAV definition updates"
// (R-REPO-075, Q-API-382). Switching on widens, so the caller's gate asks for a recent sign-in inside the write.
func (s *Server) SetUpstreamRepositoryClients(w http.ResponseWriter, r *http.Request, key gen.UpstreamRepositoryKey) {
	svc, err := s.repositoryService()
	var in gen.UpstreamRepositoryClientsRequest
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	level := ""
	if err == nil && in.Level != nil && in.Enabled {
		switch *in.Level {
		case gen.VisibilityLevelPrivate, gen.VisibilityLevelInternal, gen.VisibilityLevelPublic:
			level = string(*in.Level)
		default:
			err = errs.E(errs.Invalid, errs.CodeValidation, "The level is one of private, internal and public.",
				errs.WithFields(errs.NotOneOf("/level", gen.VisibilityLevelPrivate, gen.VisibilityLevelInternal, gen.VisibilityLevelPublic)))
		}
	}
	var c repository.Caller
	if err == nil {
		c, err = s.upstreamCaller(r)
	}
	var it repository.UpstreamItem
	if err == nil {
		it, err = svc.SetUpstreamClients(r.Context(), c, key, in.Enabled, level)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.writeUpstream(w, r, it)
}

// upstreamLevel reads the body {"level": …} of a level operation.
func (s *Server) upstreamLevel(w http.ResponseWriter, r *http.Request) (string, error) {
	var in gen.UpstreamRepositoryVisibilityRequest
	if err := DecodeJSON(w, r, &in, s.bodyLimit()); err != nil {
		return "", err
	}
	switch in.Level {
	case gen.VisibilityLevelPrivate, gen.VisibilityLevelInternal, gen.VisibilityLevelPublic:
		return string(in.Level), nil
	}
	return "", errs.E(errs.Invalid, errs.CodeValidation, "The level is one of private, internal and public.",
		errs.WithFields(errs.NotOneOf("/level", gen.VisibilityLevelPrivate, gen.VisibilityLevelInternal, gen.VisibilityLevelPublic)))
}

// SwitchOnAllUpstreamRepositories implements POST /api/v1/upstream-repositories/switch-on-all.
func (s *Server) SwitchOnAllUpstreamRepositories(w http.ResponseWriter, r *http.Request, params gen.SwitchOnAllUpstreamRepositoriesParams) {
	s.upstreamBulk(w, r, nil, confirmed(params.ConfirmShadowing), (*repository.Service).HoldSwitchOnAll, func(ctx context.Context, tx meta.Tx, svc *repository.Service, c repository.Caller) ([]repository.UpstreamItem, string, error) {
		return svc.SwitchOnAllUpstreamTx(ctx, tx, c)
	})
}

// SetAllUpstreamRepositoriesVisibility implements POST /api/v1/upstream-repositories/set-visibility.
func (s *Server) SetAllUpstreamRepositoriesVisibility(w http.ResponseWriter, r *http.Request, _ gen.SetAllUpstreamRepositoriesVisibilityParams) {
	var level string
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	if err == nil {
		var in gen.UpstreamRepositoryVisibilityRequest
		if err = StrictUnmarshal(body, &in); err == nil {
			switch in.Level {
			case gen.VisibilityLevelPrivate, gen.VisibilityLevelInternal, gen.VisibilityLevelPublic:
				level = string(in.Level)
			default:
				err = errs.E(errs.Invalid, errs.CodeValidation, "The level is one of private, internal and public.",
					errs.WithFields(errs.NotOneOf("/level", gen.VisibilityLevelPrivate, gen.VisibilityLevelInternal, gen.VisibilityLevelPublic)))
			}
		}
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	s.upstreamBulk(w, r, body, "", nil, func(ctx context.Context, tx meta.Tx, svc *repository.Service, c repository.Caller) ([]repository.UpstreamItem, string, error) {
		return svc.SetAllUpstreamVisibilityTx(ctx, tx, c, level)
	})
}

// upstreamBulk runs a bulk operation in the transaction of its Idempotency-Key (R-API-014, Q-API-361): all or nothing, answered with
// the repositories it changed and its bulk ID. confirm is the request's confirmShadowing: a run whose shadowing check asks the
// remote members rolls back, the Idempotency-Key included, and runs again once they answered (R-REPO-048). hold, nil for none, is what the
// operation waits for before each run's transaction (Q-REPO-249560).
func (s *Server) upstreamBulk(w http.ResponseWriter, r *http.Request, body []byte, confirm string, hold func(*repository.Service) repository.Hold,
	run func(ctx context.Context, tx meta.Tx, svc *repository.Service, c repository.Caller) ([]repository.UpstreamItem, string, error),
) {
	svc, err := s.repositoryService()
	if err == nil && s.idem == nil {
		err = unavailable("The idempotency store")
	}
	var c repository.Caller
	if err == nil {
		c, err = s.upstreamCaller(r)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	c.ConfirmShadowing = confirm
	err = svc.WithShadowing(r.Context(), c, func(c repository.Caller) error {
		op := IdempotentOp{Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			items, bulkID, err := run(ctx, tx, svc, c)
			if err != nil {
				return Outcome{}, err
			}
			out := map[string]any{"bulkId": bulkID}
			list := make([]gen.UpstreamRepository, 0, len(items))
			bases := s.uncommittedBases(ctx)
			for _, it := range items {
				list = append(list, s.toUpstream(bases, it))
			}
			out["items"] = list
			return Outcome{Status: http.StatusOK, Body: out}, nil
		}}
		if hold != nil {
			op.Hold = hold(svc)
		}
		return s.idem.Do(w, r, body, op)
	})
	if err != nil {
		httpserver.Problem(w, r, err)
	}
}

// upstreamAddressBody is the body of setUpstreamRepositoryAddress; account and the pace are kept raw, so that an absent member and null differ.
type upstreamAddressBody struct {
	URL          *string                 `json:"url"`
	ExtraHosts   *[]repository.ExtraHost `json:"extraHosts"`
	UpstreamKeys *string                 `json:"upstreamKeys"`
	Pace         json.RawMessage         `json:"maxUpstreamRequestsPerMinute"`
	Account      json.RawMessage         `json:"account"`
}

// SetUpstreamRepositoryAddress implements PUT /api/v1/upstream-repositories/{key}/address.
func (s *Server) SetUpstreamRepositoryAddress(w http.ResponseWriter, r *http.Request, key gen.UpstreamRepositoryKey, params gen.SetUpstreamRepositoryAddressParams) {
	svc, err := s.repositoryService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var in upstreamAddressBody
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	input := repository.UpstreamAddressInput{URL: in.URL, ExtraHosts: in.ExtraHosts, UpstreamKeys: in.UpstreamKeys}
	if err == nil && in.Pace != nil {
		input.RequestsPerMinuteSet = true
		err = StrictUnmarshal(in.Pace, &input.RequestsPerMinute)
	}
	if err == nil && in.Account != nil {
		input.AccountSet = true
		if string(in.Account) != "null" {
			var a repository.UpstreamAccountInput
			if err = StrictUnmarshal(in.Account, &a); err == nil {
				input.Account = &a
			}
		}
	}
	var it repository.UpstreamItem
	if err == nil {
		c := s.repositoryCaller(r)
		c.ConfirmShadowing, c.TermsAccepted = confirmed(params.ConfirmShadowing), accepted(params.TermsAccepted)
		it, err = svc.SetUpstreamAddress(r.Context(), c, key, repositoryPrecondition(pre), input)
	}
	if err != nil {
		httpserver.Problem(w, r, repository.UpstreamPointers(err, false))
		return
	}
	s.writeUpstream(w, r, it)
}

// ResetUpstreamRepositoryAddress implements DELETE /api/v1/upstream-repositories/{key}/address.
func (s *Server) ResetUpstreamRepositoryAddress(w http.ResponseWriter, r *http.Request, key gen.UpstreamRepositoryKey, params gen.ResetUpstreamRepositoryAddressParams) {
	svc, err := s.repositoryService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var it repository.UpstreamItem
	if err == nil {
		removeAccount := params.RemoveAccount != nil && *params.RemoveAccount
		c := s.repositoryCaller(r)
		c.ConfirmShadowing, c.TermsAccepted = confirmed(params.ConfirmShadowing), accepted(params.TermsAccepted)
		it, err = svc.ResetUpstreamAddress(r.Context(), c, key, repositoryPrecondition(pre), removeAccount)
	}
	if err != nil {
		httpserver.Problem(w, r, repository.UpstreamPointers(err, false))
		return
	}
	s.writeUpstream(w, r, it)
}

// SetUpstreamRepositoryAccount implements PUT /api/v1/upstream-repositories/{key}/account.
func (s *Server) SetUpstreamRepositoryAccount(w http.ResponseWriter, r *http.Request, key gen.UpstreamRepositoryKey, _ gen.SetUpstreamRepositoryAccountParams) {
	svc, err := s.repositoryService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var in repository.UpstreamAccountInput
	if err == nil {
		err = DecodeJSON(w, r, &in, s.bodyLimit())
	}
	var it repository.UpstreamItem
	if err == nil {
		it, err = svc.SetUpstreamAccount(r.Context(), s.repositoryCaller(r), key, repositoryPrecondition(pre), in)
	}
	if err != nil {
		httpserver.Problem(w, r, repository.UpstreamPointers(err, true))
		return
	}
	s.writeUpstream(w, r, it)
}

// RemoveUpstreamRepositoryAccount implements DELETE /api/v1/upstream-repositories/{key}/account.
func (s *Server) RemoveUpstreamRepositoryAccount(w http.ResponseWriter, r *http.Request, key gen.UpstreamRepositoryKey, _ gen.RemoveUpstreamRepositoryAccountParams) {
	svc, err := s.repositoryService()
	var pre Precondition
	if err == nil {
		pre, err = ParseIfMatch(r)
	}
	var it repository.UpstreamItem
	if err == nil {
		it, err = svc.RemoveUpstreamAccount(r.Context(), s.repositoryCaller(r), key, repositoryPrecondition(pre))
	}
	if err != nil {
		httpserver.Problem(w, r, repository.UpstreamPointers(err, true))
		return
	}
	s.writeUpstream(w, r, it)
}
