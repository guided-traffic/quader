package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/config"
)

// ackDouble closes the sign forbidden_call of the registration partners.
type ackDouble struct{ asked []string }

func (a *ackDouble) Acknowledge(_ context.Context, _ principal.Caller, name string, rule bastionmain.SignRule, firstAt time.Time) error {
	a.asked = append(a.asked, name+" "+string(rule)+" "+firstAt.Format(time.RFC3339Nano))
	if name != "partners" || rule.Kind() == "" {
		return principal.NotFound("The sign")
	}
	return nil
}

// TestR_BAS_9350_AnAdministratorAcknowledgesASign: with endpoints:write the operation hands on the opening it names and answers 204, a second
// time as well, 404 for an unknown registration or rule and 422 without an opening; without it, and on a replica without the service, nothing is asked. The document names every rule.
func TestR_BAS_9350_AnAdministratorAcknowledgesASign(t *testing.T) {
	signs := &ackDouble{}
	const opening = "2026-11-02T10:06:12.482913Z"
	named := `{"firstAt":"` + opening + `"}`
	do := func(access Access, svc BastionSigns, path, body string) int {
		s := newSetup(t, func(o *Options) { o.Access, o.BastionSigns, o.API.Config.MaxRequestBodyBytes = access, svc, config.MiB }, authed)
		return s.do(http.MethodPost, "/api/v1/bastions/"+path+"/acknowledge", body, map[string]string{"Content-Type": "application/json"}).Code
	}
	writes := holdsOnly{"endpoints:write": true}
	for _, c := range []struct {
		access Access
		svc    BastionSigns
		path   string
		body   string
		want   int
	}{
		{writes, signs, "partners/signs/forbidden_call", named, http.StatusNoContent},
		{writes, signs, "partners/signs/forbidden_call", named, http.StatusNoContent},
		{writes, signs, "partners/signs/other", named, http.StatusNotFound},
		{writes, signs, "none/signs/forbidden_call", named, http.StatusNotFound},
		{writes, signs, "partners/signs/forbidden_call", "", http.StatusBadRequest},
		{writes, signs, "partners/signs/forbidden_call", "{}", http.StatusUnprocessableEntity},
		{writes, signs, "partners/signs/forbidden_call", `{"firstAt":"yesterday"}`, http.StatusBadRequest},
		{holdsOnly{"endpoints:read": true, "limits:write": true}, signs, "partners/signs/forbidden_call", named, http.StatusForbidden},
		{writes, nil, "partners/signs/forbidden_call", named, http.StatusServiceUnavailable},
	} {
		if got := do(c.access, c.svc, c.path, c.body); got != c.want {
			t.Errorf("%v %s %s = %d, want %d", c.access, c.path, c.body, got, c.want)
		}
	}
	want := []string{"partners forbidden_call ", "partners forbidden_call ", "partners other ", "none forbidden_call "}
	for i := range want {
		want[i] += opening
	}
	if !slices.Equal(signs.asked, want) {
		t.Errorf("asked %q, want %q", signs.asked, want)
	}
	for _, rule := range bastionmain.SignRules() {
		if !gen.BastionSignRule(rule).Valid() || !gen.BastionSignKind(rule.Kind()).Valid() {
			t.Errorf("the document does not name the rule %s with its kind %s", rule, rule.Kind())
		}
	}
}

// TestR_BAS_9350_TheOpenSignsAreReadWithEndpointsRead: a registration shows its open signs to a holder of endpoints:read, an empty list for
// none, and has no member signs for a holder of limits:read alone.
func TestR_BAS_9350_TheOpenSignsAreReadWithEndpointsRead(t *testing.T) {
	at, since := time.Date(2026, 11, 2, 10, 6, 12, 0, time.UTC), time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	reg := bastionmain.Registration{Signs: []bastionmain.Sign{
		{
			Rule: bastionmain.SignForbiddenCall, Kind: bastionmain.SignCertain, FirstAt: at, LastAt: at, Count: 3, Replica: "edge-0", Address: "198.51.100.20",
			Seen: bastionmain.SignSeen{What: "method", Family: "api", Method: "DELETE"},
		},
		{
			Rule: bastionmain.SignSwitchedOff, Kind: bastionmain.SignCertain, FirstAt: at, LastAt: at, Count: 1,
			Seen: bastionmain.SignSeen{Switch: "gui", Calls: 9}, Expected: bastionmain.SignExpected{Since: &since, WithinSeconds: 300},
		},
		{
			Rule: bastionmain.SignAddress, Kind: bastionmain.SignLikely, FirstAt: at, LastAt: at, Count: 1, Address: "2001:db8:7::5",
			Seen: bastionmain.SignSeen{What: bastionmain.AddressSecond, Listed: 480, Unlisted: 12, WindowSeconds: 600, From: &since},
		},
	}}
	member := func(v any) string {
		t.Helper()
		raw, err := json.Marshal(v)
		var doc map[string]json.RawMessage
		if err == nil {
			err = json.Unmarshal(raw, &doc)
		}
		if err != nil {
			t.Fatal(err)
		}
		return string(doc["signs"])
	}
	want := `[{"address":"198.51.100.20","count":3,"expected":{},"firstAt":"2026-11-02T10:06:12Z","kind":"certain","lastAt":"2026-11-02T10:06:12Z",` +
		`"replica":"edge-0","rule":"forbidden_call","seen":{"family":"api","method":"DELETE","what":"method"}},` +
		`{"address":null,"count":1,"expected":{"since":"2026-11-02T09:00:00Z","withinSeconds":300},"firstAt":"2026-11-02T10:06:12Z","kind":"certain",` +
		`"lastAt":"2026-11-02T10:06:12Z","replica":"","rule":"switched_off","seen":{"calls":9,"switch":"gui"}},` +
		`{"address":"2001:db8:7::5","count":1,"expected":{},"firstAt":"2026-11-02T10:06:12Z","kind":"likely","lastAt":"2026-11-02T10:06:12Z",` +
		`"replica":"","rule":"address","seen":{"from":"2026-11-02T09:00:00Z","listed":480,"unlisted":12,"what":"second","windowSeconds":600}}]`
	if got := member(toBastion(reg)); got != want {
		t.Errorf("endpoints:read reads\n%s\nwant\n%s", got, want)
	}
	if got := member(toBastion(bastionmain.Registration{})); got != "[]" {
		t.Errorf("no sign is %s, want []", got)
	}
	if got := member(toBastionLimits(reg)); got != "" {
		t.Errorf("limits:read alone reads the signs %s", got)
	}
	var patch bastionPatchBody
	if err := StrictUnmarshal([]byte(`{"signs":[]}`), &patch); err != nil {
		t.Errorf("a patch of the document as it was read is refused: %v", err)
	}
}

// TestR_BAS_9350_TheOpeningThatIsReadIsTheOneAcknowledged: the firstAt of the registration's document, sent back as it stands, names the
// opening the service gave, to the microsecond PostgreSQL keeps.
func TestR_BAS_9350_TheOpeningThatIsReadIsTheOneAcknowledged(t *testing.T) {
	at := time.Date(2026, 11, 2, 11, 6, 12, 482_913_000, time.FixedZone("", 3600))
	raw, err := json.Marshal(toBastion(bastionmain.Registration{Signs: []bastionmain.Sign{{Rule: bastionmain.SignForbiddenCall, Kind: bastionmain.SignCertain, FirstAt: at, LastAt: at.Add(time.Hour), Count: 1}}}))
	var read struct {
		Signs []struct {
			FirstAt json.RawMessage `json:"firstAt"`
		} `json:"signs"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &read)
	}
	if err != nil || len(read.Signs) != 1 {
		t.Fatalf("the document %s: %v", raw, err)
	}
	signs := &ackDouble{}
	s := newSetup(t, func(o *Options) {
		o.Access, o.BastionSigns, o.API.Config.MaxRequestBodyBytes = holdsOnly{"endpoints:write": true}, signs, config.MiB
	}, authed)
	if got := s.do(http.MethodPost, "/api/v1/bastions/partners/signs/forbidden_call/acknowledge", `{"firstAt":`+string(read.Signs[0].FirstAt)+`}`,
		map[string]string{"Content-Type": "application/json"}).Code; got != http.StatusNoContent {
		t.Fatalf("answered %d, want 204", got)
	}
	if want := []string{"partners forbidden_call " + at.UTC().Format(time.RFC3339Nano)}; !slices.Equal(signs.asked, want) {
		t.Errorf("asked %q, want %q", signs.asked, want)
	}
}
