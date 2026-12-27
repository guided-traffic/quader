package scim

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
)

// The two grammars of the SCIM routes and the mapping of a refusal (R-AUTH-039). Unit tier, under a second, bytes.

// TestR_AUTH_039_TheFilterGrammar: one comparison <attribute> eq "<value>", the operator and the attribute in any case, the value a
// JSON string; every other expression is refused, as invalidFilter.
func TestR_AUTH_039_TheFilterGrammar(t *testing.T) {
	ok := []struct {
		in   string
		want principal.SCIMFilter
	}{
		{``, principal.SCIMFilter{}},
		{`userName eq "bob"`, principal.SCIMFilter{Attr: "userName", Value: "bob"}},
		{`USERNAME Eq "Bob@Corp.example"`, principal.SCIMFilter{Attr: "userName", Value: "Bob@Corp.example"}},
		{`externalId eq "a\"b"`, principal.SCIMFilter{Attr: "externalId", Value: `a"b`}},
		{`  id eq "0193"  `, principal.SCIMFilter{Attr: "id", Value: "0193"}},
	}
	for _, c := range ok {
		got, valid := parseFilter(c.in, userFilterAttrs)
		if !valid || got != c.want {
			t.Errorf("%q: %+v %v, want %+v", c.in, got, valid, c.want)
		}
	}
	for _, in := range []string{`userName sw "b"`, `userName eq bob`, `displayName eq "x"`, `userName eq "a" and active eq "true"`, `userName`, `userName eq "x`} {
		if _, valid := parseFilter(in, userFilterAttrs); valid {
			t.Errorf("%q was accepted", in)
		}
	}
	if f, valid := parseFilter(`displayName eq "team-web"`, groupFilterAttrs); !valid || f.Attr != "displayName" {
		t.Errorf("a group's displayName filter: %+v %v", f, valid)
	}
	if id, valid := memberPathValue(`members[value eq "u1"]`); !valid || id != "u1" {
		t.Errorf("member path: %q %v", id, valid)
	}
	if _, valid := memberPathValue(`emails[type eq "work"]`); valid {
		t.Error("a path of another attribute was read as a member")
	}
}

func ops(t *testing.T, raw string) []patchOp {
	t.Helper()
	var req patchRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	return req.Operations
}

// TestR_AUTH_039_AUserPatchAsProvidersSendIt: the RFC's form and the published quirks of Entra ID and Okta give the same state;
// an attribute Quader does not keep is ignored, an unknown operation is invalidSyntax.
func TestR_AUTH_039_AUserPatchAsProvidersSendIt(t *testing.T) {
	base := userState{UserName: "bob", Email: "old@corp.example", DisplayName: "Bob", Active: true}
	cases := []struct {
		name, body string
		want       userState
	}{
		{
			"rfc", `{"Operations":[{"op":"replace","path":"active","value":false}]}`,
			userState{UserName: "bob", Email: "old@corp.example", DisplayName: "Bob"},
		},
		{
			"entra string boolean", `{"Operations":[{"op":"Replace","path":"active","value":"False"}]}`,
			userState{UserName: "bob", Email: "old@corp.example", DisplayName: "Bob"},
		},
		{
			"okta path-less", `{"Operations":[{"op":"replace","value":{"active":false,"displayName":"Robert"}}]}`,
			userState{UserName: "bob", Email: "old@corp.example", DisplayName: "Robert", nameSet: true},
		},
		{
			"entra e-mail filter", `{"Operations":[{"op":"Add","path":"emails[type eq \"work\"].value","value":"bob@corp.example"}]}`,
			userState{UserName: "bob", Email: "bob@corp.example", DisplayName: "Bob", Active: true},
		},
		{
			"given and family", `{"Operations":[{"op":"Replace","path":"name.givenName","value":"Rob"},{"op":"Replace","path":"name.familyName","value":"Ert"}]}`,
			userState{UserName: "bob", Email: "old@corp.example", DisplayName: "Rob Ert", Active: true, given: "Rob", family: "Ert"},
		},
		{
			"ignored attribute", `{"Operations":[{"op":"Replace","path":"title","value":"x"},{"op":"Add","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department","value":"y"}]}`,
			base,
		},
		{
			"remove e-mail", `{"Operations":[{"op":"remove","path":"emails"}]}`,
			userState{UserName: "bob", DisplayName: "Bob", Active: true},
		},
	}
	for _, c := range cases {
		st := base
		if err := applyUserPatch(&st, ops(t, c.body)); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if st != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, st, c.want)
		}
	}
	for _, body := range []string{
		`{"Operations":[{"op":"move","path":"active","value":false}]}`,
		`{"Operations":[{"op":"replace","path":"active","value":"maybe"}]}`,
		`{"Operations":[{"op":"remove","path":"userName"}]}`,
	} {
		st := base
		var se *scimError
		if err := applyUserPatch(&st, ops(t, body)); !errors.As(err, &se) || se.status != http.StatusBadRequest {
			t.Errorf("%s: %v, want 400", body, err)
		}
	}
}

// TestR_AUTH_039_AGroupPatch: add, remove by value and by a member filter, replace, remove without a value, and the path-less form.
func TestR_AUTH_039_AGroupPatch(t *testing.T) {
	g, err := applyGroupPatch(ops(t, `{"Operations":[
		{"op":"Add","path":"members","value":[{"value":"u1"},{"value":"u2"}]},
		{"op":"Remove","path":"members","value":[{"value":"u3"}]},
		{"op":"remove","path":"members[value eq \"u4\"]"},
		{"op":"replace","value":{"displayName":"team-web","externalId":"g-9"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.Members.Add, []string{"u1", "u2"}) || !slices.Equal(g.Members.Remove, []string{"u3", "u4"}) || g.Members.Replace != nil {
		t.Errorf("members %+v", g.Members)
	}
	if g.Name == nil || *g.Name != "team-web" || g.ExternalID == nil || *g.ExternalID != "g-9" {
		t.Errorf("name %v externalId %v", g.Name, g.ExternalID)
	}
	g, err = applyGroupPatch(ops(t, `{"Operations":[
		{"op":"replace","path":"members","value":[{"value":"u1"}]},
		{"op":"add","path":"members","value":[{"value":"u2"}]},
		{"op":"remove","path":"members[value eq \"u1\"]"}]}`))
	if err != nil || g.Members.Replace == nil || !slices.Equal(*g.Members.Replace, []string{"u2"}) || g.Members.Add != nil {
		t.Errorf("a replace followed by changes: %+v %v", g.Members, err)
	}
	g, err = applyGroupPatch(ops(t, `{"Operations":[{"op":"remove","path":"members"}]}`))
	if err != nil || g.Members.Replace == nil || len(*g.Members.Replace) != 0 {
		t.Errorf("remove without a value: %+v %v", g.Members, err)
	}
	if _, err := applyGroupPatch(ops(t, `{"Operations":[{"op":"add","path":"members[value eq \"u1\"]"}]}`)); err == nil {
		t.Error("an add through a member filter was accepted")
	}
}

// TestR_AUTH_039_RefusalsInSCIMShape: a name or externalId another resource holds is 409 uniqueness, a refused value 400
// invalidValue, an internal failure 500 with a generic detail; the body is SCIM's error response.
func TestR_AUTH_039_RefusalsInSCIMShape(t *testing.T) {
	cases := []struct {
		err      error
		status   int
		scimType string
	}{
		{errs.E(errs.Conflict, errs.CodeAlreadyExists, "A user with this name exists."), 409, "uniqueness"},
		{errs.E(errs.Conflict, errs.CodeManagedByConfig, "declared"), 409, ""},
		{errs.E(errs.Invalid, errs.CodeUsernameInvalid, "bad"), 400, "invalidValue"},
		{errs.E(errs.Unprocessable, "reserved_name", "reserved"), 400, "invalidValue"},
		{errs.E(errs.NotFound, errs.CodeNotFound, "The user"), 404, ""},
		{errors.New("boom"), 500, ""},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		WriteError(w, httptest.NewRequest(http.MethodGet, PathPrefix+"Users", nil), c.err)
		var body Error
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if w.Code != c.status || body.ScimType != c.scimType || body.Status != itoa(c.status) ||
			w.Header().Get("Content-Type") != MediaType || !slices.Equal(body.Schemas, []string{SchemaError}) {
			t.Errorf("%v: %d %+v %q", c.err, w.Code, body, w.Header().Get("Content-Type"))
		}
		if c.status == 500 && body.Detail == "boom" {
			t.Error("an internal cause reached the answer")
		}
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// TestR_AUTH_039_TheMetricLabels: every operation has a resource and an operation of the documented sets.
func TestR_AUTH_039_TheMetricLabels(t *testing.T) {
	for op, want := range map[Op][2]string{
		OpSchemas: {"discovery", "get"}, OpListUsers: {"User", "list"}, OpPatchUser: {"User", "patch"},
		OpCreateGroup: {"Group", "create"}, OpDeleteGroup: {"Group", "delete"}, OpGetGroup: {"Group", "get"},
	} {
		if res, verb := op.labels(); res != want[0] || verb != want[1] {
			t.Errorf("%s: %s %s, want %v", op, res, verb, want)
		}
	}
}

// TestR_AUTH_039_APagePastEveryResource: a startIndex below 1 is 1, and one past what a page can start at is the last start there is, a
// number beyond 64 bits too, so that a provider paging past the end reads an empty page. Unit tier, microseconds.
func TestR_AUTH_039_APagePastEveryResource(t *testing.T) {
	for sent, want := range map[string]int{
		"0": 1, "-5": 1, "1": 1, "101": 101, "2147483647": math.MaxInt32, "2147483649": math.MaxInt32, "4294967297": math.MaxInt32,
		"99999999999999999999": math.MaxInt32, "-99999999999999999999": 1,
	} {
		start, _, err := page(httptest.NewRequest(http.MethodGet, PathPrefix+"Users?startIndex="+sent, nil))
		if err != nil || start != want {
			t.Errorf("startIndex=%s: %d, %v, want %d", sent, start, err, want)
		}
	}
	if _, _, err := page(httptest.NewRequest(http.MethodGet, PathPrefix+"Users?startIndex=x", nil)); err == nil {
		t.Error("a startIndex that is no number was taken")
	}
}

// TestR_EP_003_TheSCIMAddressesNameTheEndpointOfTheRequest: a resource's location is on the endpoint the identity provider calls, the
// documentation's address on the origin of the web interface, left out where the endpoint names no page. Unit tier, microseconds.
func TestR_EP_003_TheSCIMAddressesNameTheEndpointOfTheRequest(t *testing.T) {
	on := func(info httpserver.RequestInfo) context.Context { return httpserver.WithResolved(t.Context(), info) }
	own := httpserver.RequestInfo{BaseURL: "https://scim.example.com", UIBaseURL: "https://quader.example.com"}
	if got := userDoc(principal.SCIMUserRecord{ID: "u1"}, base(on(own))).Meta.Location; got != "https://scim.example.com/api/v1/scim/v2/Users/u1" {
		t.Errorf("the user's location = %q", got)
	}
	doc := serviceProviderConfigOf(on(own))
	if doc.Meta.Location != "https://scim.example.com/api/v1/scim/v2/ServiceProviderConfig" || doc.DocumentationURI != "https://quader.example.com/docs/" {
		t.Errorf("location %q, documentation %q", doc.Meta.Location, doc.DocumentationURI)
	}
	own.NoPageLinks = true
	raw, err := json.Marshal(serviceProviderConfigOf(on(own)))
	if err != nil || strings.Contains(string(raw), "documentationUri") {
		t.Errorf("an endpoint that names no page: %s, %v", raw, err)
	}
}
