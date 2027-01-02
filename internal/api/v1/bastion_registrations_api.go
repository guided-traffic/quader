package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
)

// The Bastion registrations and their tokens (R-BAS-004, Q-BAS-24). The declarations are in the document:
// endpoints:read for the list, endpoints:write for the writes, x-quader-if-match on the update, and the coarse authenticated
// form for the read of one registration, because the handler admits endpoints:read or limits:read (R-BAS-093), for the revocation
// of one token, because the handler admits endpoints:write or tokens:revoke, and for the update, because
// the handler requires limits:write for the member limits and endpoints:write for every other (Q-BAS-325). The rules are those of
// bastionmain.Registrations; the handlers decode, call it and encode.

// Capabilities a Bastion registration is managed with (Q-BAS-24, Q-BAS-325).
const (
	capabilityEndpointsRead  = "endpoints:read"
	capabilityEndpointsWrite = "endpoints:write"
	capabilityTokensRevoke   = "tokens:revoke"
	capabilityLimitsRead     = "limits:read"
	capabilityLimitsWrite    = "limits:write"
)

// bastionsReady answers 503 and reports false when the replica has no registration service (a worker, or the
// HTTP shell of a test).
func (s *Server) bastionsReady(w http.ResponseWriter, r *http.Request) bool {
	if s.o.Bastions == nil {
		httpserver.Problem(w, r, unavailable("The Bastion registrations"))
		return false
	}
	return true
}

// toBastion is a registration with every member, as a holder of endpoints:read reads it.
func toBastion(b bastionmain.Registration) gen.Bastion {
	out := toBastionLimits(b)
	egress := bastionmain.EgressText(b.Egress)
	tokens := make([]gen.BastionTokenSummary, 0, len(b.Tokens))
	contacts := make([]gen.BastionContact, 0, len(b.Contacts))
	out.Description, out.Egress, out.CreatedAt = &b.Description, &egress, refTo(utc(b.CreatedAt))
	if b.Disabled != nil {
		out.Disabled = &gen.BastionDisable{Mode: gen.BastionDisableMode(b.Disabled.Mode), At: utc(b.Disabled.At)}
	}
	out.Switches = &gen.BastionSwitches{
		Handover: b.Switches.Handover, Gui: b.Switches.GUI, Docs: b.Switches.Docs, HideRepositories: b.Switches.HideRepositories,
	}
	if b.Declared != nil {
		out.Declared = &gen.BastionDeclaration{Since: utc(b.Declared.Since), SecretName: b.Declared.SecretName}
	}
	for _, t := range b.Tokens {
		sum := gen.BastionTokenSummary{
			Id: uuidOf(t.ID), Hint: t.Hint, Description: t.Description, CreatedAt: utc(t.CreatedAt), Declared: t.Declared,
		}
		if t.ExpiresAt != nil {
			sum.ExpiresAt = refTo(utc(*t.ExpiresAt))
		}
		if t.LastUsedAt != nil {
			sum.LastUsedAt = refTo(utc(*t.LastUsedAt))
		}
		tokens = append(tokens, sum)
	}
	presences := bastionmain.Presences(b, out.AsOf)
	if e := bastionmain.EarlierOf(b, presences); e != nil {
		out.EarlierReplicas = &gen.BastionEarlierReplicas{Count: e.Count, From: utc(e.From), To: utc(e.To)}
	}
	for _, c := range bastionmain.ShownContacts(b, presences) {
		ct := gen.BastionContact{
			Replica: c.Replica, Presence: gen.BastionReplicaPresence(presences[c.Replica]), ContactAt: utc(c.ContactAt), ClientAddress: optString(c.ClientAddress), Release: c.Release,
			InterfaceVersion: c.InterfaceVersion, BaseUrl: c.BaseURL, CatalogueKept: c.CatalogueKept,
		}
		if c.TokenID != "" {
			ct.TokenId = refTo(uuidOf(c.TokenID))
		}
		if c.EdgeLimit != nil {
			ct.EdgeLimit = refTo(c.EdgeLimit.Header())
		}
		contacts = append(contacts, ct)
	}
	out.Tokens, out.Contacts = &tokens, &contacts
	out.BelowMinimum, out.OverNumber = belowMinimumOf(b, out.AsOf, true), overNumberOf(b, out.AsOf, true)
	out.Catalogue = catalogueOutcome(b.Catalogue)
	out.Signs = bastionSigns(b.Signs)
	for i, st := range b.Status {
		out.Status[i].Handovers = handoversOf(st)
	}
	return out
}

// catalogueOutcome is the builder's last outcome as the registration shows it (R-BAS-104): stopped with its reason, pending while no
// run completed, built otherwise; nil without a state.
func catalogueOutcome(c *bastionmain.CatalogueOutcome) *gen.BastionCatalogueOutcome {
	if c == nil {
		return nil
	}
	out := &gen.BastionCatalogueOutcome{Outcome: gen.BastionCatalogueOutcomeOutcomeBuilt, CheckedAt: utcOrNil(c.CheckedAt), BuiltAt: utcOrNil(c.BuiltAt)}
	if c.Stopped == "" {
		out.Failing = catalogueFailing(c.Failing)
	}
	switch {
	case c.Stopped != "":
		reason := gen.BastionCatalogueOutcomeReason(c.Stopped)
		out.Outcome, out.Reason = gen.BastionCatalogueOutcomeOutcomeStopped, &reason
	case c.CheckedAt == nil:
		out.Outcome = gen.BastionCatalogueOutcomeOutcomePending
	}
	return out
}

// catalogueFailing is what the builder could not render whole as the registration names it (Q-BAS-182335), nil for nothing.
func catalogueFailing(f *catalogue.Failing) *gen.BastionCatalogueFailing {
	if f == nil {
		return nil
	}
	out := &gen.BastionCatalogueFailing{Count: f.Count, Since: utc(f.Since), Units: make([]gen.BastionCatalogueFailure, 0, len(f.First))}
	for _, u := range f.First {
		x := gen.BastionCatalogueFailure{
			State: gen.BastionCatalogueFailureState(u.State), Since: utc(u.StateAt), Reason: gen.BastionCatalogueFailureReason(u.Reason),
			TriedAt: utc(u.TriedAt), NextAt: utc(u.Next()), Attempts: u.Attempts, Target: optString(u.Target), Code: optString(u.Code),
		}
		x.Subject.Kind, x.Subject.Format = gen.BastionCatalogueFailureSubjectKind(u.Subject.Kind), optString(u.Subject.Format)
		x.Subject.Name, x.Subject.Key = optString(u.Subject.Name), optString(u.Subject.Key)
		x.Subject.Version, x.Subject.Repository = optString(u.Subject.Version), optString(u.Subject.Repository)
		if u.Subject.Part != "" {
			x.Subject.Part = refTo(gen.BastionCatalogueFailureSubjectPart(u.Subject.Part))
		}
		if !u.Until.IsZero() {
			x.Until = refTo(utc(u.Until))
		}
		if u.Status != 0 {
			x.Status = &u.Status
		}
		out.Units = append(out.Units, x)
	}
	return out
}

// toBastionLimits is a registration as a holder of limits:read without endpoints:read reads it (R-BAS-093): its name, its limits, the
// state its replicas reported, the Bastion's state and which of its deployments run too few or too many replicas, without a host (R-BAS-133, R-BAS-137), and none of its tokens, contacts, networks, switches, the replicas'
// direct reads from the object store or description. Its asOf is the server's time the state was judged at, by which the card judges
// every other time of the registration, never by the browser's clock (Q-UI-1701).
func toBastionLimits(b bastionmain.Registration) gen.Bastion {
	now := time.Now()
	state, running := bastionmain.StateOf(b, now)
	out := gen.Bastion{
		Id: uuidOf(b.ID), Name: b.Name, Limits: bastionLimitsRep(b.Limits, b.Preset), Status: make([]gen.BastionReplicaStatus, 0, len(b.Status)),
		State: gen.BastionState(state), Running: running, AsOf: utc(now), BelowMinimum: belowMinimumOf(b, now, false), OverNumber: overNumberOf(b, now, false),
	}
	presences := bastionmain.Presences(b, now)
	behind := bastionmain.Behind(b, presences)
	for _, st := range b.Status {
		var rep gen.BastionReplicaStatus
		viaJSON(st.Status, &rep)
		rep.Presence, rep.Behind = gen.BastionReplicaPresence(presences[st.Replica]), behind[st.Replica]
		rep.Replica, rep.ReportedAt, rep.Handovers = st.Replica, utc(st.ReportedAt), nil
		out.Status = append(out.Status, rep)
	}
	return out
}

// belowMinimumOf are the deployments that run fewer replicas than they should (R-BAS-133), [] for none; hosts names their base URLs,
// which are the contacts' and so nothing for a holder of limits:read alone.
func belowMinimumOf(b bastionmain.Registration, now time.Time, hosts bool) []gen.BastionBelowMinimum {
	out := []gen.BastionBelowMinimum{}
	for _, s := range bastionmain.BelowMinimum(b, now) {
		e := gen.BastionBelowMinimum{Running: s.Running, Minimum: s.Minimum, Fixed: s.Fixed}
		if hosts {
			e.BaseUrl = optString(s.BaseURL)
		}
		out = append(out, e)
	}
	return out
}

// overNumberOf is the deployment that runs more replicas than its limits are divided by (R-BAS-137), nil for none; hosts names its base
// URL, as belowMinimumOf's.
func overNumberOf(b bastionmain.Registration, now time.Time, hosts bool) *gen.BastionOverNumber {
	e := bastionmain.OverNumber(b, now)
	if e == nil {
		return nil
	}
	out := &gen.BastionOverNumber{Running: e.Running, DividedBy: e.DividedBy}
	if hosts {
		out.BaseUrl = optString(e.BaseURL)
	}
	return out
}

// handoversOf are a replica's direct reads per connection as a holder of endpoints:read reads them (R-BAS-075): [] for none.
func handoversOf(st bastionmain.ReplicaState) *[]gen.BastionHandoverState {
	out := make([]gen.BastionHandoverState, 0, len(st.Status.Handovers))
	viaJSON(st.Status.Handovers, &out)
	if out == nil {
		out = []gen.BastionHandoverState{}
	}
	return &out
}

// bastionLimitsRep is a registration's limits as the API shows them (R-BAS-093): the members of the interface's shape, and the
// preset the registration reads.
func bastionLimitsRep(l bastionmain.Limits, preset iface.LimitsPreset) gen.BastionLimits {
	out := gen.BastionLimits{Mode: gen.BastionLimitsMode(l.Mode), Preset: gen.BastionLimitsPreset(preset)}
	viaJSON(l.Flood, &out.Flood)
	viaJSON(l.Slots, &out.Slots)
	viaJSON(l.Throughput, &out.Throughput)
	viaJSON(l.AnonymousCeiling, &out.AnonymousCeiling)
	if out.Flood.ExemptNetworks == nil {
		out.Flood.ExemptNetworks = []string{}
	}
	return out
}

// viaJSON copies a value of the interface's shape into the generated type of the same shape.
func viaJSON(from, to any) {
	b, err := json.Marshal(from)
	if err == nil {
		_ = json.Unmarshal(b, to)
	}
}

// ListBastions implements GET /api/v1/bastions.
func (s *Server) ListBastions(w http.ResponseWriter, r *http.Request) {
	if !s.bastionsReady(w, r) {
		return
	}
	rows, err := s.o.Bastions.List(r.Context())
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	items := make([]gen.Bastion, 0, len(rows))
	for _, b := range rows {
		items = append(items, toBastion(b))
	}
	writeJSON(w, r, http.StatusOK, gen.BastionList{Items: items})
}

// CreateBastion implements POST /api/v1/bastions.
func (s *Server) CreateBastion(w http.ResponseWriter, r *http.Request) {
	if !s.bastionsReady(w, r) {
		return
	}
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	var in gen.NewBastion
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	nr := bastionmain.NewRegistration{Name: in.Name, Description: derefString(in.Description), Source: "api"}
	if in.Egress != nil {
		nr.Egress = *in.Egress
	}
	b, err := s.o.Bastions.Create(r.Context(), s.caller(r), nr)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	w.Header().Set("Location", location(r, "/api/v1/bastions/"+b.Name))
	SetETag(w, b.Revision, "")
	writeJSON(w, r, http.StatusCreated, toBastion(b))
}

// ListBastionPresets implements GET /api/v1/bastions/presets: the three presets of R-LIM-046 as bastionmain.Presets holds them and
// PATCH applies them, in the order of the card's segmented control (R-UI-240, Q-UI-1485). It reads no database.
func (s *Server) ListBastionPresets(w http.ResponseWriter, r *http.Request) {
	all := bastionmain.Presets()
	items := make([]gen.BastionPreset, 0, len(all))
	for _, name := range []iface.LimitsPreset{iface.PresetInternet, iface.PresetPartnerNetwork, iface.PresetInternal} {
		p := all[name]
		out := gen.BastionPreset{Name: gen.BastionPresetName(name), Mode: gen.BastionPresetMode(p.Mode)}
		out.Kinds.Anonymous, out.Kinds.User = p.Kinds[limits.EveryAnonymous], p.Kinds[limits.EveryUser]
		out.Kinds.TechnicalToken, out.Kinds.Ci = p.Kinds[limits.EveryTechnicalToken], p.Kinds[limits.EveryCI]
		out.Kinds.Administrator = p.Kinds[limits.EveryAdministrator]
		viaJSON(p.Flood, &out.Flood)
		if out.Flood.ExemptNetworks == nil {
			out.Flood.ExemptNetworks = []string{}
		}
		items = append(items, out)
	}
	writeJSON(w, r, http.StatusOK, gen.BastionPresetList{Items: items})
}

// GetBastion implements GET /api/v1/bastions/{name}: every member for a holder of endpoints:read, the limits and the replicas' state
// for a holder of limits:read alone (R-BAS-093), 403 for a caller that holds neither. The ETag is the revision, for a change; the state
// changes without it, so the read is always answered in full (Q-BAS-78242).
func (s *Server) GetBastion(w http.ResponseWriter, r *http.Request, name string) {
	if !s.bastionsReady(w, r) {
		return
	}
	ctx := r.Context()
	if err := s.requireAny(ctx, capabilityEndpointsRead, capabilityLimitsRead); err != nil {
		failIdentity(w, r, err)
		return
	}
	full, err := s.holds(ctx, capabilityEndpointsRead)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	b, err := s.o.Bastions.Get(ctx, name)
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	SetETag(w, b.Revision, "")
	out := toBastionLimits(b)
	if full {
		out = toBastion(b)
	}
	writeJSON(w, r, http.StatusOK, out)
}

// bastionPatchBody is a merge patch of a registration. The read-only members are accepted and ignored.
type bastionPatchBody struct {
	Description json.RawMessage `json:"description"`
	Disabled    json.RawMessage `json:"disabled"`
	Switches    json.RawMessage `json:"switches"`
	Limits      json.RawMessage `json:"limits"`
	Egress      json.RawMessage `json:"egress"`

	ID        json.RawMessage `json:"id"`
	Name      json.RawMessage `json:"name"`
	CreatedAt json.RawMessage `json:"createdAt"`
	Tokens    json.RawMessage `json:"tokens"`
	Contacts  json.RawMessage `json:"contacts"`
	Status    json.RawMessage `json:"status"`
	Declared  json.RawMessage `json:"declared"`
	State     json.RawMessage `json:"state"`
	Running   json.RawMessage `json:"running"`
	AsOf      json.RawMessage `json:"asOf"`
	Catalogue json.RawMessage `json:"catalogue"`
	Signs     json.RawMessage `json:"signs"`

	EarlierReplicas json.RawMessage `json:"earlierReplicas"`
	BelowMinimum    json.RawMessage `json:"belowMinimum"`
	OverNumber      json.RawMessage `json:"overNumber"`
}

// bastionSwitchesPatch is the member switches of a merge patch.
type bastionSwitchesPatch struct {
	Handover         json.RawMessage `json:"handover"`
	GUI              json.RawMessage `json:"gui"`
	Docs             json.RawMessage `json:"docs"`
	HideRepositories json.RawMessage `json:"hideRepositories"`
}

// bastionLimitsDoc is a registration's limits as a merge patch applies to them (R-BAS-093): the members of the interface's shape.
type bastionLimitsDoc struct {
	Mode             iface.LimitsMode `json:"mode"`
	Flood            iface.Flood      `json:"flood"`
	Slots            iface.Slots      `json:"slots"`
	Throughput       iface.Throughput `json:"throughput"`
	AnonymousCeiling iface.Ceiling    `json:"anonymousCeiling"`
}

// bastionLimitsPatch reads the member limits of a merge patch: the preset to apply, and a function that merges the rest onto the
// registration's limits inside the update's transaction. absent is true when the patch has no member limits.
func bastionLimitsPatch(raw json.RawMessage) (preset *iface.LimitsPreset, merge func(bastionmain.Limits) (bastionmain.Limits, error), err error) {
	if raw == nil || string(bytes.TrimSpace(raw)) == "null" {
		return nil, nil, nil
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil {
		return nil, nil, malformed("/limits", errs.ReasonType, "the value must be an object", err)
	}
	if p, ok := members["preset"]; ok {
		delete(members, "preset")
		var name iface.LimitsPreset
		if err := json.Unmarshal(p, &name); err != nil {
			return nil, nil, malformed("/limits/preset", errs.ReasonType, "the value must be a preset's name", err)
		}
		if name != iface.PresetCustom {
			preset = &name
		}
	}
	rest, _ := json.Marshal(members)
	merge = func(cur bastionmain.Limits) (bastionmain.Limits, error) {
		doc, err := ApplyMergePatch(bastionLimitsDoc{
			Mode: cur.Mode, Flood: cur.Flood, Slots: cur.Slots, Throughput: cur.Throughput, AnonymousCeiling: cur.AnonymousCeiling,
		}, rest)
		if err != nil {
			return cur, err
		}
		cur.Mode, cur.Flood, cur.Slots, cur.Throughput, cur.AnonymousCeiling = doc.Mode, doc.Flood, doc.Slots, doc.Throughput, doc.AnonymousCeiling
		return cur, nil
	}
	return preset, merge, nil
}

// UpdateBastion implements PATCH /api/v1/bastions/{name}.
func (s *Server) UpdateBastion(w http.ResponseWriter, r *http.Request, name string, _ gen.UpdateBastionParams) {
	if !s.bastionsReady(w, r) {
		return
	}
	pre, err := ParseIfMatch(r)
	var raw []byte
	if err == nil {
		raw, err = ReadMergePatch(w, r, s.bodyLimit())
	}
	var in bastionPatchBody
	if err == nil {
		err = StrictUnmarshal(raw, &in)
	}
	var patch bastionmain.Patch
	if err == nil {
		patch.Description, err = patchString(in.Description, "/description")
	}
	if err == nil {
		// The disable (R-BAS-133): soft or hard, or the member as a read answers it; null enables, absent is unchanged.
		patch.Disable, err = patchDisable(in.Disabled)
	}
	if err == nil {
		// The switches (R-BAS-071, R-BAS-102): true or false, a null switches nothing.
		err = patchSwitches(in.Switches, &patch)
	}
	if err == nil {
		// The networks the Bastion connects from (R-BAS-017): the whole list, [] empties it, a null changes nothing.
		patch.Egress, err = patchStrings(in.Egress, "/egress")
	}
	if err == nil {
		// The limits (R-BAS-093): a preset to apply and a merge patch of the rest.
		patch.Preset, patch.Limits, err = bastionLimitsPatch(in.Limits)
	}
	if err == nil {
		err = s.bastionPatchAllowed(r.Context(), patch)
	}
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	// A change of the mode needs recent authentication (R-LIM-044), asked only when the mode would change.
	patch.ModeChange = func() error { return s.requireRecentAuth(r) }
	b, err := s.o.Bastions.Update(r.Context(), s.caller(r), name, patch, expectedRevision(pre))
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	SetETag(w, b.Revision, "")
	writeJSON(w, r, http.StatusOK, toBastion(b))
}

// patchSwitches reads the member switches of a merge patch into the patch: absent and null are unchanged, as is every switch the
// member leaves out or sets to null.
func patchSwitches(raw json.RawMessage, patch *bastionmain.Patch) error {
	if raw == nil || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	var sw bastionSwitchesPatch
	if err := StrictUnmarshal(raw, &sw); err != nil {
		return err
	}
	var err error
	if patch.Handover, err = patchEnabled(sw.Handover, "/switches/handover"); err != nil {
		return err
	}
	if patch.GUI, err = patchEnabled(sw.GUI, "/switches/gui"); err != nil {
		return err
	}
	if patch.Docs, err = patchEnabled(sw.Docs, "/switches/docs"); err != nil {
		return err
	}
	patch.HideRepositories, err = patchEnabled(sw.HideRepositories, "/switches/hideRepositories")
	return err
}

// bastionPatchAllowed holds a patch to the capabilities of Q-BAS-325: limits:write for the member limits, endpoints:write for every
// other member a patch changes. It decides on the parsed patch, on what will be written: a null clears the description and changes
// nothing of the other members. A patch that changes nothing needs endpoints:write.
func (s *Server) bastionPatchAllowed(ctx context.Context, p bastionmain.Patch) error {
	if p.ChangesLimits() {
		if ok, err := s.holds(ctx, capabilityLimitsWrite); err != nil || !ok {
			return firstErr(err, errs.E(errs.Forbidden, errs.CodeForbidden, "The permission limits:write is required to change a Bastion's limits."))
		}
	}
	if p.ChangesLimits() && !p.ChangesBeyondLimits() {
		return nil
	}
	if ok, err := s.holds(ctx, capabilityEndpointsWrite); err != nil || !ok {
		return firstErr(err, errs.E(errs.Forbidden, errs.CodeForbidden, "The permission endpoints:write is required."))
	}
	return nil
}

// patchEnabled reads a switch of a merge patch, enabled or a member of switches: absent and null are unchanged, because a null must never
// switch a registration off, nor its handover on or off; any other type is refused.
func patchEnabled(raw json.RawMessage, pointer string) (*bool, error) {
	// A JSON null decodes into a bool as false without an error, which would switch off what the patch did not change: it is
	// read as absent before the decode.
	if raw == nil || string(bytes.TrimSpace(raw)) == "null" {
		return nil, nil
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, malformed(pointer, errs.ReasonType, "the value must be true or false", err)
	}
	return &v, nil
}

// patchDisable reads the member disabled of a merge patch (R-BAS-133): absent is unchanged, null enables the Bastion (the empty way),
// soft and hard disable it, as does the member as a read answers it, whose time is ignored (Q-BAS-78243); any other value is refused.
func patchDisable(raw json.RawMessage) (*iface.DisableMode, error) {
	if raw == nil {
		return nil, nil
	}
	value := bytes.TrimSpace(raw)
	if string(value) == "null" {
		none := iface.DisableMode("")
		return &none, nil
	}
	if bytes.HasPrefix(value, []byte("{")) {
		return patchReadDisable(value)
	}
	var v iface.DisableMode
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, malformed("/disabled", errs.ReasonType, "the value must be soft, hard, null or an object with mode", err)
	}
	if !v.Valid() {
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "The value of disabled must be soft, hard or null.",
			errs.WithFields(errs.NotOneOf("/disabled", iface.DisableSoft, iface.DisableHard).Saying("the value must be soft, hard or null")))
	}
	return &v, nil
}

// patchReadDisable reads the member disabled as a read answers it, {mode, at}: mode is required, at is the server's and ignored.
func patchReadDisable(raw json.RawMessage) (*iface.DisableMode, error) {
	// The member stands in its document, so that a refusal's pointer starts at /disabled.
	var in struct {
		Disabled struct {
			Mode iface.DisableMode `json:"mode"`
			At   json.RawMessage   `json:"at"`
		} `json:"disabled"`
	}
	if err := StrictUnmarshal(append(append([]byte(`{"disabled":`), raw...), '}'), &in); err != nil {
		return nil, err
	}
	switch {
	case in.Disabled.Mode == "":
		return nil, malformedField(errs.Required("/disabled/mode", "the way of the disable, soft or hard"), nil)
	case !in.Disabled.Mode.Valid():
		return nil, errs.E(errs.Invalid, errs.CodeValidation, "The value of disabled.mode must be soft or hard.",
			errs.WithFields(errs.NotOneOf("/disabled/mode", iface.DisableSoft, iface.DisableHard)))
	}
	return &in.Disabled.Mode, nil
}

// patchStrings reads a list of strings of a merge patch: absent and null are unchanged, any other type is refused.
func patchStrings(raw json.RawMessage, pointer string) (*[]string, error) {
	if raw == nil || string(bytes.TrimSpace(raw)) == "null" {
		return nil, nil
	}
	var v []string
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, malformed(pointer, errs.ReasonType, "the value must be a list of strings", err)
	}
	if v == nil {
		v = []string{}
	}
	return &v, nil
}

// DeleteBastion implements DELETE /api/v1/bastions/{name}.
func (s *Server) DeleteBastion(w http.ResponseWriter, r *http.Request, name string) {
	if !s.bastionsReady(w, r) {
		return
	}
	if err := s.o.Bastions.Delete(r.Context(), s.caller(r), name); err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// maxBastionTTLSeconds bounds ttlSeconds before it becomes a duration, so that the multiplication cannot
// overflow; the configured maximum is checked by the token service.
const maxBastionTTLSeconds = 1 << 31

// CreateBastionToken implements POST /api/v1/bastions/{name}/tokens (R-BAS-004, R-AUTH-022): the token is
// issued behind the Idempotency-Key and its value is in this answer only.
func (s *Server) CreateBastionToken(w http.ResponseWriter, r *http.Request, name string, _ gen.CreateBastionTokenParams) {
	if !s.bastionsReady(w, r) || !s.identityReady(w, r) {
		return
	}
	body, err := ReadBody(w, r, MediaJSON, s.bodyLimit())
	var in gen.NewBastionToken
	if err == nil {
		err = StrictUnmarshal(body, &in)
	}
	var ttl time.Duration
	if err == nil && in.TtlSeconds != nil {
		if *in.TtlSeconds < 1 || *in.TtlSeconds > maxBastionTTLSeconds {
			err = errs.E(errs.Unprocessable, errs.CodeInvalidTTL, "ttlSeconds must be at least 60 and at most the maximum of auth.tokens.bst.max_ttl.")
		} else {
			ttl = time.Duration(*in.TtlSeconds) * time.Second
		}
	}
	if err != nil {
		failIdentity(w, r, err)
		return
	}
	c := s.caller(r)
	req := bastionmain.TokenRequest{Description: derefString(in.Description), TTL: ttl, Via: via(httpcaller.PrincipalFrom(r.Context()))}
	err = s.idem.Do(w, r, body, IdempotentOp{
		Run: func(ctx context.Context, tx meta.Tx) (Outcome, error) {
			created, err := s.o.Bastions.CreateTokenTx(ctx, tx, c, name, req)
			if err != nil {
				return Outcome{}, identityErr(err)
			}
			return Outcome{
				Status: http.StatusCreated, Body: toBastionTokenCreated(created), SecretID: created.Record.ID,
				Header: map[string]string{"Location": location(r, "/api/v1/bastions/"+name)},
			}, nil
		},
		SecretReplay: tokenIssued,
	})
	if err != nil {
		failIdentity(w, r, err)
	}
}

func toBastionTokenCreated(c token.Created) gen.BastionTokenCreated {
	rec := c.Record
	out := gen.BastionTokenCreated{Id: uuidOf(rec.ID), Token: c.Secret, Hint: rec.Hint, Description: rec.Description, CreatedAt: utc(rec.CreatedAt)}
	if rec.ExpiresAt != nil {
		out.ExpiresAt = utc(*rec.ExpiresAt)
	}
	return out
}

// RevokeBastionToken implements DELETE /api/v1/bastions/{name}/tokens/{id}: endpoints:write or tokens:revoke
// (Q-BAS-24). A token that is revoked already answers 204 as well.
func (s *Server) RevokeBastionToken(w http.ResponseWriter, r *http.Request, name string, id openapi_types.UUID) {
	if !s.bastionsReady(w, r) {
		return
	}
	ctx := r.Context()
	if err := s.requireAny(ctx, capabilityEndpointsWrite, capabilityTokensRevoke); err != nil {
		failIdentity(w, r, err)
		return
	}
	if err := s.o.Bastions.RevokeToken(ctx, s.caller(r), name, id.String()); err != nil {
		failIdentity(w, r, err)
		return
	}
	noContent(w)
}

// requireAny admits a caller that holds at least one of the capabilities; a failure to decide is returned as it
// is, a caller that holds none gets 403.
func (s *Server) requireAny(ctx context.Context, capabilities ...string) error {
	for _, c := range capabilities {
		ok, err := s.holds(ctx, c)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "The permission "+capabilities[0]+" or "+capabilities[len(capabilities)-1]+" is required.")
}
