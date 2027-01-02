package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// The operations of a Bastion's configuration that need no database (R-BAS-093, R-BAS-096): the permissions of a patch of the
// registration and the subject's limits in the check's answer. What the service writes is test/integration/bastionreg's.

// holdsOnly holds the capabilities it names and no other.
type holdsOnly map[string]bool

func (h holdsOnly) Require(_ context.Context, c string) error {
	if h[c] {
		return nil
	}
	return errs.E(errs.Forbidden, errs.CodeForbidden, "missing "+c)
}

func (holdsOnly) RequireAction(context.Context, authz.Coordinate) error { return nil }

// TestR_BAS_093_ThePatchOfTheLimitsNeedsLimitsWrite (Q-BAS-325): a patch of limits with endpoints:write alone answers 403, a patch of
// another member with limits:write alone 403, also of a description a null clears beside the limits, while a null that changes nothing
// asks for no further permission, an unknown preset 422 and limits that are no object 400, each before the service writes.
// Milliseconds, no database.
func TestR_BAS_093_ThePatchOfTheLimitsNeedsLimitsWrite(t *testing.T) {
	regs := bastionmain.NewRegistrations(bastionmain.RegistrationOptions{Max: 4}) // no database: every answer below comes before it
	patch := func(access Access, body string) *httptest.ResponseRecorder {
		s := newSetup(t, func(o *Options) { o.Access, o.Bastions, o.API.Config.MaxRequestBodyBytes = access, regs, config.MiB }, authed)
		return s.do(http.MethodPatch, "/api/v1/bastions/partners", body, map[string]string{"Content-Type": "application/merge-patch+json", "If-Match": `"1"`})
	}
	problem(t, patch(holdsOnly{"endpoints:write": true}, `{"limits":{"mode":"audit"}}`), http.StatusForbidden, errs.CodeForbidden)
	problem(t, patch(holdsOnly{"endpoints:write": true}, `{"limits":{"preset":"internal"}}`), http.StatusForbidden, errs.CodeForbidden)
	problem(t, patch(holdsOnly{"limits:write": true}, `{"description":"x"}`), http.StatusForbidden, errs.CodeForbidden)
	problem(t, patch(holdsOnly{"limits:write": true}, `{"limits":{"mode":"audit"},"switches":{"gui":true}}`), http.StatusForbidden, errs.CodeForbidden)
	problem(t, patch(holdsOnly{"limits:write": true}, `{"limits":{"mode":"audit"},"description":null}`), http.StatusForbidden, errs.CodeForbidden)
	if w := patch(holdsOnly{"limits:write": true}, `{"limits":{"preset":"fast"},"egress":null,"switches":{"gui":null}}`); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("nulls that change nothing beside the limits: %d %s", w.Code, w.Body)
	}
	if w := patch(allowAll{}, `{"limits":{"preset":"fast"}}`); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("an unknown preset: %d %s", w.Code, w.Body)
	}
	if w := patch(allowAll{}, `{"limits":[1]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("limits that are no object: %d %s", w.Code, w.Body)
	}
}

// TestR_BAS_093_TheReadOfARegistrationNeedsEndpointsReadOrLimitsRead: a caller that holds neither endpoints:read nor limits:read
// is refused 403 before the service reads (the shared step admits every authenticated caller). What either one reads is
// test/integration/bastionreg's. Milliseconds, no database.
func TestR_BAS_093_TheReadOfARegistrationNeedsEndpointsReadOrLimitsRead(t *testing.T) {
	regs := bastionmain.NewRegistrations(bastionmain.RegistrationOptions{Max: 4})
	for _, access := range []holdsOnly{{}, {"limits:write": true}, {"endpoints:write": true}, {"usage:read": true}} {
		s := newSetup(t, func(o *Options) { o.Access, o.Bastions = access, regs }, authed)
		problem(t, s.do(http.MethodGet, "/api/v1/bastions/partners", "", nil), http.StatusForbidden, errs.CodeForbidden)
	}
}

// TestR_BAS_093_ThePresetsAreReadWithLimitsRead (Q-UI-1485): GET /api/v1/bastions/presets answers the three presets of
// bastionmain.Presets in the card's order with the profiles of the five kind rules, the flood figures and the mode, to a holder of
// limits:read, and 403 to a holder of endpoints:read alone. Milliseconds, no database.
func TestR_BAS_093_ThePresetsAreReadWithLimitsRead(t *testing.T) {
	get := func(access Access) *httptest.ResponseRecorder {
		s := newSetup(t, func(o *Options) { o.Access = access }, authed)
		return s.do(http.MethodGet, "/api/v1/bastions/presets", "", nil)
	}
	problem(t, get(holdsOnly{"endpoints:read": true}), http.StatusForbidden, errs.CodeForbidden)
	w := get(holdsOnly{"limits:read": true})
	var body struct {
		Items []struct {
			Name  string            `json:"name"`
			Kinds map[string]string `json:"kinds"`
			Flood iface.Flood       `json:"flood"`
			Mode  string            `json:"mode"`
		} `json:"items"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Items) != 3 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	want := bastionmain.Presets()
	for i, name := range []iface.LimitsPreset{iface.PresetInternet, iface.PresetPartnerNetwork, iface.PresetInternal} {
		got, p := body.Items[i], want[name]
		if got.Name != string(name) || got.Mode != string(p.Mode) || !reflect.DeepEqual(got.Flood, p.Flood) {
			t.Errorf("item %d: %+v, want %s", i, got, name)
		}
		for api, store := range map[string]string{"anonymous": "anonymous", "user": "user", "technicalToken": "technical_token", "ci": "ci", "administrator": "administrator"} {
			if got.Kinds[api] != p.Kinds[store] {
				t.Errorf("%s: the kind %s names %q, the server applies %q", name, api, got.Kinds[api], p.Kinds[store])
			}
		}
	}
}

// TestR_BAS_096_TheCheckNamesTheSubjectsLimits: the check's answer names a token subject's key and rules at the Bastion's place when
// the main installation resolves them, for the recognized registration, and leaves the member out otherwise. Milliseconds.
func TestR_BAS_096_TheCheckNamesTheSubjectsLimits(t *testing.T) {
	var asked string
	cs := newCheckSetupWith(t, checkedCaller(nil), func(b *BastionServices) {
		b.SubjectLimits = func(_ context.Context, _ httpcaller.Principal, bastionID string) *iface.SubjectLimits {
			asked = bastionID
			return &iface.SubjectLimits{Key: "technical_token:0192f1c4-0000-7000-8000-0000000000e3", Rules: []string{"0193a0c6-0000-7000-8000-000000000001"}}
		}
	})
	ans := decodeCheck(t, cs.post(iface.PathCheck, `{"credential":"qdr_sat_x","clientAddress":"203.0.113.7","repository":"it/npm-all"}`))
	if l := ans.Subject.Limits; l == nil || len(l.Rules) != 1 || l.Rules[0] != "0193a0c6-0000-7000-8000-000000000001" || asked != "0192f1c4-0000-7000-8000-0000000000b1" {
		t.Fatalf("subject %+v, asked for %q", ans.Subject, asked)
	}
	plain := newCheckSetup(t, checkedCaller(nil))
	if ans := decodeCheck(t, plain.post(iface.PathCheck, `{"credential":"qdr_sat_x","clientAddress":"203.0.113.7","repository":"it/npm-all"}`)); ans.Subject.Limits != nil {
		t.Fatalf("without the resolution: %+v", ans.Subject)
	}
}

// TestR_BAS_104_TheRegistrationSaysTheBuildersLastOutcome: the member catalogue of a registration (the card's line) is absent without
// a state, pending before the first run completed, built after one, and stopped with its reason, which is one of the document's.
func TestR_BAS_104_TheRegistrationSaysTheBuildersLastOutcome(t *testing.T) {
	at := time.Date(2026, 11, 27, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	if got := toBastion(bastionmain.Registration{}).Catalogue; got != nil {
		t.Fatalf("no state: %+v", got)
	}
	for _, c := range []struct {
		state   bastionmain.CatalogueOutcome
		outcome gen.BastionCatalogueOutcomeOutcome
		reason  string
	}{
		{bastionmain.CatalogueOutcome{}, gen.BastionCatalogueOutcomeOutcomePending, ""},
		{bastionmain.CatalogueOutcome{CheckedAt: &at, BuiltAt: &at}, gen.BastionCatalogueOutcomeOutcomeBuilt, ""},
		{bastionmain.CatalogueOutcome{Stopped: "bastion_base_url_unknown", CheckedAt: &at}, gen.BastionCatalogueOutcomeOutcomeStopped, "bastion_base_url_unknown"},
		{bastionmain.CatalogueOutcome{Stopped: "anonymous_requests_refused", CheckedAt: &at}, gen.BastionCatalogueOutcomeOutcomeStopped, "anonymous_requests_refused"},
	} {
		got := toBastion(bastionmain.Registration{Catalogue: &c.state}).Catalogue
		reason := ""
		if got.Reason != nil {
			reason = string(*got.Reason)
			if !got.Reason.Valid() {
				t.Errorf("%q is no reason of the document", reason)
			}
		}
		if got.Outcome != c.outcome || reason != c.reason {
			t.Errorf("%+v: %s %q, want %s %q", c.state, got.Outcome, reason, c.outcome, c.reason)
		}
		if got.CheckedAt != nil && got.CheckedAt.Location() != time.UTC {
			t.Errorf("checkedAt not in UTC: %v", got.CheckedAt)
		}
	}
}

// TestR_BAS_105_TheRegistrationNamesWhatTheBuilderCouldNotRender: the catalogue's outcome of a registration names the failing packages,
// documentations, files and parts of the web pages with how they stand, what failed and the next attempt, absent members null, also before
// the first build is done; none while the builder stopped.
// Microseconds, no database.
func TestR_BAS_105_TheRegistrationNamesWhatTheBuilderCouldNotRender(t *testing.T) {
	at := time.Date(2026, 11, 27, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	state := bastionmain.CatalogueOutcome{CheckedAt: &at, Failing: &catalogue.Failing{Count: 23, Since: at, First: []catalogue.Failure{
		{
			State: catalogue.StandsKept, Since: at, StateAt: at, Until: at.Add(time.Hour), TriedAt: at.Add(6 * time.Minute), Attempts: 2,
			Reason: catalogue.ReasonDatabaseTimeout, Target: "/api/v1/packages/pkg_1", Code: "database_timeout", Status: 503,
			Subject: catalogue.Subject{Kind: catalogue.SubjectPackage, Format: "npm", Name: "left-pad", Key: "left-pad", Repository: "acme/npm-local"},
		},
		{
			State: catalogue.StandsWithheld, Since: at, StateAt: at, TriedAt: at, Attempts: 1, Reason: catalogue.ReasonStoreFailed,
			Subject: catalogue.Subject{Kind: catalogue.SubjectFiles, Format: "generic", Repository: "acme/files"},
		},
		{
			State: catalogue.StandsKept, Since: at, StateAt: at, TriedAt: at, Attempts: 4, Reason: catalogue.ReasonAnswerFailed, Status: 500,
			Subject: catalogue.Subject{Kind: catalogue.SubjectPart, Part: catalogue.PartPackages},
		},
	}}}
	got := toBastion(bastionmain.Registration{Catalogue: &state}).Catalogue
	body, err := json.Marshal(got.Failing)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"count":23,"since":"2026-11-27T08:30:00Z","units":[` +
		`{"attempts":2,"code":"database_timeout","nextAt":"2026-11-27T08:41:00Z","reason":"database_timeout","since":"2026-11-27T08:30:00Z",` +
		`"state":"kept","status":503,"subject":{"format":"npm","key":"left-pad","kind":"package","name":"left-pad","part":null,"repository":"acme/npm-local","version":null},` +
		`"target":"/api/v1/packages/pkg_1","triedAt":"2026-11-27T08:36:00Z","until":"2026-11-27T09:30:00Z"},` +
		`{"attempts":1,"code":null,"nextAt":"2026-11-27T08:31:00Z","reason":"store_failed","since":"2026-11-27T08:30:00Z",` +
		`"state":"withheld","status":null,"subject":{"format":"generic","key":null,"kind":"files","name":null,"part":null,"repository":"acme/files","version":null},` +
		`"target":null,"triedAt":"2026-11-27T08:30:00Z","until":null},` +
		`{"attempts":4,"code":null,"nextAt":"2026-11-27T08:45:00Z","reason":"answer_failed","since":"2026-11-27T08:30:00Z",` +
		`"state":"kept","status":500,"subject":{"format":null,"key":null,"kind":"part","name":null,"part":"packages","repository":null,"version":null},` +
		`"target":null,"triedAt":"2026-11-27T08:30:00Z","until":null}]}`
	if string(body) != want {
		t.Errorf("the failing units:\n%s\nwant\n%s", body, want)
	}
	for _, u := range got.Failing.Units {
		if !u.State.Valid() || !u.Reason.Valid() || !u.Subject.Kind.Valid() || u.Subject.Part != nil && !u.Subject.Part.Valid() {
			t.Errorf("a word the document does not know: %+v", u)
		}
	}
	state.CheckedAt = nil
	if got := toBastion(bastionmain.Registration{Catalogue: &state}).Catalogue; got.Failing == nil || got.Outcome != "pending" {
		t.Errorf("a first build that fails is %q and names %+v", got.Outcome, got.Failing)
	}
	state.Stopped = "bastion_base_url_unknown"
	if got := toBastion(bastionmain.Registration{Catalogue: &state}).Catalogue; got.Failing != nil {
		t.Errorf("a builder that stopped names %+v", got.Failing)
	}
}

// TestR_BAS_137_TheReplicasSharedStateReachesTheDocument: each word of a replica's sharedState and its replicas pass through to the
// registration's status as the replica reported them, a word of the document's enum. Microseconds, no database.
func TestR_BAS_137_TheReplicasSharedStateReachesTheDocument(t *testing.T) {
	for _, state := range iface.SharingStates() {
		reg := bastionmain.Registration{Status: []bastionmain.ReplicaState{{
			Replica: "bastion-0", ReportedAt: time.Now(),
			Status: iface.ReplicaStatus{Replica: "bastion-0", SharedState: iface.SharedState{State: state, Replicas: 2}},
		}}}
		got := toBastion(reg).Status
		if len(got) != 1 || string(got[0].SharedState.State) != string(state) || !got[0].SharedState.State.Valid() || got[0].SharedState.Replicas != 2 {
			t.Errorf("%s: the document's status %+v", state, got)
		}
	}
}

// TestR_BAS_075_TheReplicasHandoversReachTheDocument: a replica's direct reads per connection pass through to the registration's status
// for a holder of endpoints:read as the replica reported them, [] where it reported none (a status stored before them included), and
// are left out for a holder of limits:read alone, as the switches are. Microseconds, no database.
func TestR_BAS_075_TheReplicasHandoversReachTheDocument(t *testing.T) {
	at := time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)
	forbidden := 403
	reg := bastionmain.Registration{Status: []bastionmain.ReplicaState{
		{Replica: "bastion-0", ReportedAt: at, Status: iface.ReplicaStatus{Handovers: []iface.HandoverState{
			{Connection: "archive", Failure: &iface.HandoverFailure{Outcome: iface.HandoverFallback, At: at, Status: &forbidden, Reason: "the store answered 403"}},
			{Connection: "default", LastRead: &at},
		}}},
		{Replica: "bastion-1", ReportedAt: at},
	}}
	got := toBastion(reg).Status
	if len(got) != 2 || got[0].Handovers == nil || len(*got[0].Handovers) != 2 || got[1].Handovers == nil || len(*got[1].Handovers) != 0 {
		t.Fatalf("the document's status: %+v", got)
	}
	archive, def := (*got[0].Handovers)[0], (*got[0].Handovers)[1]
	if f := archive.Failure; archive.Connection != "archive" || archive.LastRead != nil || f == nil || f.Outcome != gen.BastionHandoverFailureOutcome("fallback") ||
		!f.Outcome.Valid() || f.Status == nil || *f.Status != 403 || f.Reason != "the store answered 403" || !f.At.Equal(at) {
		t.Errorf("the failing connection: %+v %+v", archive, archive.Failure)
	}
	if def.Connection != "default" || def.LastRead == nil || !def.LastRead.Equal(at) || def.Failure != nil {
		t.Errorf("the working connection: %+v", def)
	}
	for _, st := range toBastionLimits(reg).Status {
		if st.Handovers != nil {
			t.Errorf("a holder of limits:read alone reads the handovers of %s", st.Replica)
		}
	}
}

// TestR_BAS_133_TheRegistrationCarriesTheServersTimeItsStateWasJudgedAt: a registration's asOf is the server's time of the read, in UTC,
// for a holder of endpoints:read and of limits:read alone, and the state is judged at that instant: a replica heard 4 minutes 59 seconds
// before it is connected. The card judges every other time by it, never by the browser's clock. Microseconds, no database.
func TestR_BAS_133_TheRegistrationCarriesTheServersTimeItsStateWasJudgedAt(t *testing.T) {
	before := time.Now()
	reg := bastionmain.Registration{Contacts: []bastionmain.Contact{{Replica: "bastion-0", ContactAt: before.Add(-bastionmain.FreshContact + time.Second)}}}
	for name, got := range map[string]gen.Bastion{"endpoints:read": toBastion(reg), "limits:read": toBastionLimits(reg)} {
		after := time.Now()
		if got.AsOf.Before(before) || got.AsOf.After(after) || got.AsOf.Location() != time.UTC {
			t.Errorf("%s: asOf %v, want the time of the read between %v and %v in UTC", name, got.AsOf, before, after)
		}
		if want, _ := bastionmain.StateOf(reg, got.AsOf); got.State != gen.BastionState(want) || got.State != gen.BastionStateConnected {
			t.Errorf("%s: state %q, judged at asOf it is %q", name, got.State, want)
		}
	}
}

// TestR_BAS_131_TheSwitchHideRepositoriesIsReadAndPatched: the registration's representation carries switches.hideRepositories, and a
// merge patch reads it as the other switches: absent and null are unchanged, a boolean is the switch, any other value is refused. The
// write, the revision and the 412 of a stale ETag are the service's (test/integration/bastionreg). Microseconds, no database.
func TestR_BAS_131_TheSwitchHideRepositoriesIsReadAndPatched(t *testing.T) {
	sw := toBastion(bastionmain.Registration{Switches: iface.Switches{GUI: true, HideRepositories: true}}).Switches
	if sw == nil || !sw.HideRepositories || !sw.Gui || sw.Docs {
		t.Fatalf("the representation's switches: %+v", sw)
	}
	raw, err := json.Marshal(sw)
	if err != nil || string(raw) != `{"docs":false,"gui":true,"handover":false,"hideRepositories":true}` {
		t.Fatalf("the switches as JSON: %s %v", raw, err)
	}
	on, off := true, false
	for body, want := range map[string]*bool{
		`{"hideRepositories":true}`:  &on,
		`{"hideRepositories":false}`: &off,
		`{"hideRepositories":null}`:  nil,
		`{"gui":true}`:               nil,
	} {
		var p bastionmain.Patch
		if err := patchSwitches(json.RawMessage(body), &p); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if !reflect.DeepEqual(p.HideRepositories, want) {
			t.Errorf("%s reads %v, want %v", body, p.HideRepositories, want)
		}
	}
	var p bastionmain.Patch
	if err := patchSwitches(json.RawMessage(`{"hideRepositories":"yes"}`), &p); err == nil {
		t.Error("a string is read as the switch")
	}
}

// TestR_BAS_010_TheDocumentSaysWhichReplicasRun: every contact and status carries the word the main installation decided, the contacts
// hold every running and silent replica and the 20 newest earlier ones, and earlierReplicas counts them all with their span. A holder
// of limits:read alone reads no contact and no count of them, and the word at each status. Microseconds, 27 rows in memory.
func TestR_BAS_010_TheDocumentSaysWhichReplicasRun(t *testing.T) {
	now := time.Now()
	reg := bastionmain.Registration{
		Contacts: []bastionmain.Contact{{Replica: "run", ContactAt: now}, {Replica: "silent", ContactAt: now.Add(-100 * time.Hour)}},
		Status:   []bastionmain.ReplicaState{{Replica: "run", ReportedAt: now, Status: iface.ReplicaStatus{SharedState: iface.SharedState{Replicas: 2}}}},
	}
	for i := range 25 {
		at := now.Add(-time.Duration(i+1) * time.Hour)
		reg.Contacts = append(reg.Contacts, bastionmain.Contact{Replica: fmt.Sprintf("old-%02d", i+1), ContactAt: at, LeftAt: &at})
	}
	full := toBastion(reg)
	words := map[gen.BastionReplicaPresence]int{}
	for _, c := range *full.Contacts {
		words[c.Presence]++
		if !c.Presence.Valid() {
			t.Errorf("%s: presence %q is no word of the document", c.Replica, c.Presence)
		}
	}
	if words["running"] != 1 || words["silent"] != 1 || words["earlier"] != 20 {
		t.Errorf("the contacts by presence: %v", words)
	}
	if e := full.EarlierReplicas; e == nil || e.Count != 25 || !e.From.Equal(now.Add(-25*time.Hour)) || !e.To.Equal(now.Add(-time.Hour)) || e.To.Location() != time.UTC {
		t.Errorf("earlierReplicas: %+v", e)
	}
	limited := toBastionLimits(reg)
	if limited.Contacts != nil || limited.EarlierReplicas != nil || len(limited.Status) != 1 || limited.Status[0].Presence != "running" {
		t.Errorf("a holder of limits:read alone reads %+v %+v %+v", limited.Contacts, limited.EarlierReplicas, limited.Status)
	}
	if none := toBastion(bastionmain.Registration{}).EarlierReplicas; none != nil {
		t.Errorf("without an earlier replica: %+v", none)
	}
}

// TestR_BAS_004_AReadRegistrationIsAPatch: the body of a change accepts every member a read answers, the read-only ones to no effect,
// so a client may send back what it read. Microseconds, no data.
func TestR_BAS_004_AReadRegistrationIsAPatch(t *testing.T) {
	taken := map[string]bool{}
	for f := range reflect.TypeFor[bastionPatchBody]().Fields() {
		taken[f.Tag.Get("json")] = true
	}
	for f := range reflect.TypeFor[gen.Bastion]().Fields() {
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); !taken[name] {
			t.Errorf("a change refuses the member %s of a read registration", name)
		}
	}
	read, err := json.Marshal(toBastion(bastionmain.Registration{Disabled: &bastionmain.Disable{Mode: iface.DisableSoft, At: time.Now()}}).Disabled)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		raw  string
		want iface.DisableMode
		ok   bool
	}{
		{string(read), iface.DisableSoft, true},
		{`{"mode":"hard"}`, iface.DisableHard, true},
		{`null`, "", true},
		{`"soft"`, iface.DisableSoft, true},
		{`{}`, "", false},
		{`{"mode":"off"}`, "", false},
		{`{"mode":"soft","x":1}`, "", false},
		{`[]`, "", false},
		{`true`, "", false},
	} {
		got, err := patchDisable(json.RawMessage(c.raw))
		if (err == nil) != c.ok || c.ok && (got == nil || *got != c.want) {
			t.Errorf("disabled %s: %v, %v; want %q, taken %v", c.raw, got, err, c.want, c.ok)
		}
	}
}

// TestR_BAS_137_TheDocumentNamesADeploymentThatRunsMoreThanItsLimitsAreDividedBy: overNumber holds the running replicas and the number
// they divide by, with the host for a holder of endpoints:read alone, and is null and never absent for none. Microseconds, four rows in
// memory.
func TestR_BAS_137_TheDocumentNamesADeploymentThatRunsMoreThanItsLimitsAreDividedBy(t *testing.T) {
	const url = "https://eu.example.com"
	now, reg := time.Now(), bastionmain.Registration{}
	for _, name := range []string{"a", "b", "c", "d"} {
		reg.Contacts = append(reg.Contacts, bastionmain.Contact{Replica: name, ContactAt: now, BaseURL: url})
		reg.Status = append(reg.Status, bastionmain.ReplicaState{Replica: name, ReportedAt: now, Status: iface.ReplicaStatus{
			Replica: name, SharedState: iface.SharedState{State: iface.SharingPerReplica, Replicas: 3},
		}})
	}
	full, limited := toBastion(reg).OverNumber, toBastionLimits(reg).OverNumber
	if full == nil || full.Running != 4 || full.DividedBy != 3 || full.BaseUrl == nil || *full.BaseUrl != url {
		t.Errorf("overNumber: %+v", full)
	}
	if limited == nil || limited.Running != 4 || limited.DividedBy != 3 || limited.BaseUrl != nil {
		t.Errorf("overNumber for a holder of limits:read alone: %+v", limited)
	}
	reg.Contacts, reg.Status = reg.Contacts[:3], reg.Status[:3]
	for _, doc := range []gen.Bastion{toBastion(reg), toBastionLimits(reg)} {
		if raw, err := json.Marshal(doc); err != nil || !strings.Contains(string(raw), `"overNumber":null`) {
			t.Errorf("without one: %s %v", raw, err)
		}
	}
}

// TestR_BAS_133_TheDocumentNamesADeploymentThatRunsTooFewReplicas: belowMinimum holds each deployment that runs fewer replicas than its
// minimum, fixed and scaled, with the host for a holder of endpoints:read alone, and is [] and never null for none; a replica on an
// older configuration is behind for both readers. Microseconds, 2 rows in memory.
func TestR_BAS_133_TheDocumentNamesADeploymentThatRunsTooFewReplicas(t *testing.T) {
	now, least := time.Now(), 2
	reg := bastionmain.Registration{Revision: 3}
	for url, most := range map[string]int{"https://eu.example.com": 2, "https://us.example.com": 8} {
		reg.Contacts = append(reg.Contacts, bastionmain.Contact{Replica: url, ContactAt: now, BaseURL: url})
		reg.Status = append(reg.Status, bastionmain.ReplicaState{Replica: url, ReportedAt: now, Status: iface.ReplicaStatus{
			Replica: url, SharedState: iface.SharedState{State: iface.SharingPerReplica, Replicas: most, MinReplicas: &least},
			Configuration: iface.ConfigurationInForce{Revision: 2},
		}})
	}
	full, limited := toBastion(reg), toBastionLimits(reg)
	if len(full.BelowMinimum) != 2 || len(limited.BelowMinimum) != 2 {
		t.Fatalf("belowMinimum: %+v and %+v", full.BelowMinimum, limited.BelowMinimum)
	}
	for i, url := range []string{"https://eu.example.com", "https://us.example.com"} {
		f, l := full.BelowMinimum[i], limited.BelowMinimum[i]
		if f.BaseUrl == nil || *f.BaseUrl != url || f.Running != 1 || f.Minimum != 2 || f.Fixed != (i == 0) {
			t.Errorf("%s: %+v", url, f)
		}
		if l.BaseUrl != nil || l.Running != 1 || l.Minimum != 2 || l.Fixed != (i == 0) {
			t.Errorf("%s for a holder of limits:read alone: %+v", url, l)
		}
		if !full.Status[i].Behind || !limited.Status[i].Behind || full.Status[i].Configuration.Revision != 2 {
			t.Errorf("the replica's configuration: %+v", full.Status[i])
		}
	}
	if raw, err := json.Marshal(toBastion(bastionmain.Registration{})); err != nil || !strings.Contains(string(raw), `"belowMinimum":[]`) {
		t.Errorf("without one: %s %v", raw, err)
	}
}
