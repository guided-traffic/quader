package tools

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The registry over the small API document of testdata (R-AGENT-004, R-AGENT-005, R-AGENT-011, R-AGENT-012): the tools' arguments,
// the checks of a fill and a navigation, the secret filter of a read's answer and of the view. Milliseconds, a few kilobytes.

func fixture(t *testing.T) *Registry {
	t.Helper()
	spec, err := os.ReadFile("testdata/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ForAPI(func() []byte { return spec })
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func refused(t *testing.T, r *Registry, tool, args, want string) {
	t.Helper()
	_, err := r.Arguments(tool, args)
	if err == nil {
		t.Errorf("%s %s was accepted", tool, args)
		return
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("%s %s: %v, want it to say %q", tool, args, err, want)
	}
}

func TestR_AGENT_011_TheUIToolsCheckTheirArguments(t *testing.T) {
	r := fixture(t)
	for tool, args := range map[string]string{
		"form_fill":   `{"form":"createProjectRepository","values":{"key":"npm-local","remote":{"url":"https://registry.example"}}}`,
		"ui_navigate": `{"route":"/projects/{project}/repositories/{key}","params":{"project":"web","key":"npm"},"query":{"q":"lodash"}}`,
		"ui_state":    ``,
	} {
		if _, err := r.Arguments(tool, args); err != nil {
			t.Errorf("%s %s: %v", tool, args, err)
		}
	}
	refused(t, r, "form_fill", `{"form":"createProjectRepository"}`, "schema")
	refused(t, r, "form_fill", `{"form":"createProjectRepository","values":{},"submit":true}`, "schema")
	refused(t, r, "form_fill", `not json`, "not JSON")
	refused(t, r, "form_fill", `{"form":"noSuchForm","values":{}}`, `no form is named "noSuchForm"`)
	refused(t, r, "form_fill", `{"form":"createProjectRepository","values":{"format":"pypi"}}`, "the values break the input")
	refused(t, r, "form_fill", `{"form":"createProjectRepository","values":{"key":"`+strings.Repeat("k", 65)+`"}}`, "the values break")
	refused(t, r, "form_fill", `{"form":"createProjectRepository","values":{"color":"red"}}`, "the values break")
	refused(t, r, "ui_navigate", `{"route":"projects"}`, "schema")
	refused(t, r, "ui_navigate", `{"route":"/nowhere"}`, `no view has the route "/nowhere"`)
	refused(t, r, "ui_navigate", `{"route":"/projects/{project}"}`, `needs the parameter "project"`)
	refused(t, r, "ui_navigate", `{"route":"/projects","params":{"project":"web"}}`, `has no parameter "project"`)
	refused(t, r, "ui_navigate", `{"route":"/projects","dialog":"noSuchForm"}`, `no form or dialog is named "noSuchForm"`)
	refused(t, r, "nope", `{}`, "no tool")
}

// TestR_AGENT_005_AFillNeverSetsASecretField: a secret member is refused wherever it is, and so is a read-only one.
func TestR_AGENT_005_AFillNeverSetsASecretField(t *testing.T) {
	r := fixture(t)
	refused(t, r, "form_fill", `{"form":"createProjectRepository","values":{"remote":{"password":{"value":"x"}}}}`,
		"the member /remote/password of the form createProjectRepository is a secret field")
	refused(t, r, "form_fill", `{"form":"createProjectRepository","values":{"remote":{"password":null}}}`, "is a secret field")
	refused(t, r, "form_fill", `{"form":"createToken","values":{"name":"ci","id":"t1"}}`, "the values break")
	ops, _, err := r.Operations()
	if err != nil {
		t.Fatal(err)
	}
	o := ops["createProjectRepository"]
	if !reflect.DeepEqual(o.Secrets, []string{"remote.headers[].value", "remote.password", "seals.*.value", "stamps[].value"}) {
		t.Errorf("the secret fields are %v", o.Secrets)
	}
	if in := marshal(o.Input); strings.Contains(in, "password") || strings.Contains(in, "createdAt") || strings.Contains(in, "writeOnly") {
		t.Errorf("the form's input shows a secret or read-only member: %s", in)
	}
}

func TestR_AGENT_005_AReadAnswerLosesItsSecretMembers(t *testing.T) {
	r := fixture(t)
	token := "qdr_" + strings.Repeat("s", 24)
	read := map[string]any{"operation": "listTokens"}
	got := r.Answer("api_read", read, 200, []byte(`{"items":[{"name":"ci","secret":"`+token+`"},{"name":"cd"}]}`))
	if got != "HTTP 200\n"+`{"items":[{"name":"ci"},{"name":"cd"}]}` {
		t.Errorf("listTokens: %s", got)
	}
	repo := map[string]any{"operation": "getRepository", "params": map[string]any{"projectKey": "web", "repoKey": "npm"}}
	got = r.Answer("api_read", repo, 200, []byte(`{"key":"npm","remote":{"url":"u","password":{"value":"`+token+`","set":true}}}`))
	if strings.Contains(got, token) || strings.Contains(got, "password") || !strings.Contains(got, `"url":"u"`) {
		t.Errorf("getRepository: %s", got)
	}
	cut := `{"items":[{"name":"ci","secret":"` + token[:10]
	if got = r.Answer("api_read", read, 200, []byte(cut)); strings.Contains(got, token[:10]) || !strings.Contains(got, "could not be read whole") {
		t.Errorf("a cut answer: %s", got)
	}
	if got = r.Answer("api_read", read, 404, []byte(`{"title":"Not found"}`)); got != "HTTP 404\n"+`{"title":"Not found"}` {
		t.Errorf("a refusal: %s", got)
	}
	plain := map[string]any{"operation": "listProjects"}
	if got = r.Answer("api_read", plain, 200, []byte(`{"items":[{"key":"web"}]}`)); got != "HTTP 200\n"+`{"items":[{"key":"web"}]}` {
		t.Errorf("an answer that holds no secret is passed as it is: %s", got)
	}
}

// TestR_AGENT_005_FreeContentOfAnAnswerLosesItsSecretNamedMembers: where no schema describes a member (a free object, a member the
// document does not list), a name that says secret drops it; a member a branch of a composite describes stays.
func TestR_AGENT_005_FreeContentOfAnAnswerLosesItsSecretNamedMembers(t *testing.T) {
	r := fixture(t)
	body := `{"items":[{"key":"web","token":{"hint":"ab"},"details":{"apiKey":"k-1","nested":{"password":"p-1","note":"n"}},` +
		`"undocumented":{"token":"t-1","ok":1}}]}`
	got := r.Answer("api_read", map[string]any{"operation": "listProjects"}, 200, []byte(body))
	want := "HTTP 200\n" + `{"items":[{"details":{"nested":{"note":"n"}},"key":"web","token":{"hint":"ab"},"undocumented":{"ok":1}}]}`
	if got != want {
		t.Errorf("Answer =\n%s\nwant\n%s", got, want)
	}
	for name, want := range map[string]bool{
		"password": true, "apiKey": true, "privateKey": true, "subject_token": true, "clientSecret": true, "passphrase": true,
		"device_code": true, "tokenId": false, "tokens": false, "key": false, "secretName": true, "hint": false, "credentialSource": true,
	} {
		if secretName(name) != want {
			t.Errorf("secretName(%q) = %v", name, !want)
		}
	}
}

func TestR_AGENT_005_TheViewStateLosesSecretAndUnknownValues(t *testing.T) {
	r := fixture(t)
	view := `{"route":"/projects/{project}/repositories/new","params":{"project":"web"},"forms":["createProjectRepository"],` +
		`"form":{"id":"createProjectRepository","values":{"key":"npm","size":12345678901234567890,"color":"red",` +
		`"remote":{"url":"u","password":{"value":"pw-1"}}}}}`
	got := r.State(json.RawMessage(view))
	want := `{"form":{"id":"createProjectRepository","values":{"key":"npm","remote":{"url":"u"}}},"forms":["createProjectRepository"],` +
		`"params":{"project":"web"},"route":"/projects/{project}/repositories/new"}`
	if got != want {
		t.Errorf("State =\n%s\nwant\n%s", got, want)
	}
	unknown := `{"route":"/","form":{"id":"noSuchForm","values":{"apiKey":"k-1"}}}`
	if got := r.State(json.RawMessage(unknown)); strings.Contains(got, "k-1") {
		t.Errorf("the values of an unknown form: %s", got)
	}
	for _, v := range []string{``, `null`, `[1]`, `{`} {
		if got := r.State(json.RawMessage(v)); got != "{}" {
			t.Errorf("State(%q) = %s", v, got)
		}
	}
}

// TestR_AGENT_012_TheReadOperationsAreTheJSONGetsOfTheAPI: a GET below /api/v1/ whose answer is JSON is a read operation; a GET of a
// download, a GET outside the API and every other method are none.
// TestR_AGENT_005_TheViewStateKeepsOnlyWhatTheInputDescribesAtAnyDepth: below a member the input names, a member it does not name
// is dropped as well as a secret one, in objects and in arrays.
func TestR_AGENT_005_TheViewStateKeepsOnlyWhatTheInputDescribesAtAnyDepth(t *testing.T) {
	r := fixture(t)
	view := `{"route":"/","form":{"id":"createProjectRepository","values":{"key":"npm","createdAt":"t","remote":{"url":"u",` +
		`"apiToken":"tok-1","extra":{"deep":"deep-1"},"password":{"value":"pw-1","set":true},` +
		`"headers":[{"name":"X-Key","value":{"value":"hdr-1"},"note":"note-1"}]}}}}`
	got := r.State(json.RawMessage(view))
	want := `{"form":{"id":"createProjectRepository","values":{"key":"npm","remote":{"headers":[{"name":"X-Key"}],"url":"u"}}},"route":"/"}`
	if got != want {
		t.Errorf("State =\n%s\nwant\n%s", got, want)
	}
}

// TestR_AGENT_005_TheViewStateLosesASecretWhereverTheSchemaPlacesIt: a secret under a free key goes whatever the key holds, and a
// list of secrets is empty.
func TestR_AGENT_005_TheViewStateLosesASecretWhereverTheSchemaPlacesIt(t *testing.T) {
	r := fixture(t)
	view := `{"form":{"id":"createProjectRepository","values":{"key":"npm",` +
		`"seals":{"a/b":{"value":"s-1"},"/x":{"value":"s-2"},"plain":{"value":"s-3"}},"stamps":[{"value":"s-4","set":true}]}}}`
	want := `{"form":{"id":"createProjectRepository","values":{"key":"npm","seals":{},"stamps":[]}}}`
	if got := r.State(json.RawMessage(view)); got != want {
		t.Errorf("State =\n%s\nwant\n%s", got, want)
	}
}

func TestR_AGENT_012_TheReadOperationsAreTheJSONGetsOfTheAPI(t *testing.T) {
	r := fixture(t)
	_, reads, err := r.Operations()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"getRepository", "listProjectRepositories", "listProjects", "listTokens"}; !reflect.DeepEqual(reads, want) {
		t.Fatalf("reads = %v, want %v", reads, want)
	}
	refused(t, r, "api_read", `{"operation":"createToken"}`, `no read operation is named "createToken"`)
	refused(t, r, "api_read", `{"operation":"getRepositoryArchive","params":{"projectKey":"a","repoKey":"b"}}`, "no read operation")
	refused(t, r, "api_read", `{"operation":"getRepository","params":{"projectKey":"web"}}`, "the parameters break")
	refused(t, r, "api_read", `{"operation":"listProjects","params":{"limit":0}}`, "the parameters break")
	refused(t, r, "api_read", `{"operation":"listProjects","params":{"color":"red"}}`, "the parameters break")
	args, err := r.Arguments("api_read", `{"operation":"listProjectRepositories","params":{"projectKey":"web","class":["local","remote"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := r.Request("api_read", args); err != nil || p != "/api/v1/projects/web/repositories?class=local&class=remote" {
		t.Errorf("Request = %q, %v", p, err)
	}
}

// TestR_AGENT_004_NoToolWrites: the one read tool reads GET operations; the actions open a view and fill a form, and nothing submits.
func TestR_AGENT_004_NoToolWrites(t *testing.T) {
	r, err := fixture(t).With(DocsTools()...)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]Kind{}
	for _, tool := range r.Tools() {
		kinds[tool.Name] = tool.Kind
		props, _ := tool.Parameters["properties"].(map[string]any)
		for _, word := range []string{"submit", "save", "method", "body"} {
			if _, ok := props[word]; ok {
				t.Errorf("%s has the argument %q", tool.Name, word)
			}
		}
	}
	want := map[string]Kind{
		"ui_state": View, "ui_navigate": Action, "form_fill": Action, "ui_catalog": Catalog, "api_read": Read,
		"search_docs": Docs, "read_page": Docs,
	}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("tools = %v, want %v", kinds, want)
	}
	ops, reads, err := r.Operations()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range reads {
		if ops[id].Method != "GET" {
			t.Errorf("the read operation %s is a %s", id, ops[id].Method)
		}
	}
}

func TestR_AGENT_011_TheCatalogListsViewsFormsAndReads(t *testing.T) {
	r := fixture(t)
	for _, c := range []struct {
		args map[string]any
		want []string
	}{
		{map[string]any{}, []string{`"/projects/{project}"`, `"readOperations":4`, `"next"`}},
		{map[string]any{"query": "token"}, []string{`"form":"createToken"`, `"operation":"listTokens"`}},
		{map[string]any{"view": "/projects/{project}/repositories/{key}"}, []string{`"query":["q","sort"]`, `"params":["project","key"]`}},
		{map[string]any{"form": "createProjectRepository"}, []string{
			`"submits":"POST /api/v1/projects/{projectKey}/repositories"`,
			`"secretFields":["remote.headers[].value","remote.password","seals.*.value","stamps[].value"]`, `"maxLength":64`,
		}},
		{map[string]any{"form": "updateRepository"}, []string{`"submits":"PATCH`, `"description"`}},
		{map[string]any{"operation": "listProjectRepositories"}, []string{`"path":"/api/v1/projects/{projectKey}/repositories"`, `"class"`}},
		{map[string]any{"view": "/nowhere"}, []string{"Error: "}},
		{map[string]any{"form": "deleteRepository"}, []string{`"submits":"DELETE`, `"detach"`}},
		{map[string]any{"form": "listTokens"}, []string{"Error: "}},
		{map[string]any{"operation": "createToken"}, []string{"Error: "}},
	} {
		got := r.Catalog(c.args)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("Catalog(%v) lacks %s:\n%s", c.args, w, got)
			}
		}
	}
}

func TestR_AGENT_006_AReadsPathEscapesItsArguments(t *testing.T) {
	p, err := fillPath("/api/v1/projects/{projectKey}/repositories/{repoKey}", map[string]any{
		"projectKey": "../admin", "repoKey": "a/b", "q": "x y",
	})
	if err != nil || p != "/api/v1/projects/..%2Fadmin/repositories/a%2Fb?q=x+y" {
		t.Fatalf("%q, %v", p, err)
	}
	if _, err := fillPath("/api/v1/projects/{projectKey}", map[string]any{}); err == nil {
		t.Fatal("a missing path argument was accepted")
	}
	if _, err := fillPath("/api/v1/tokens", map[string]any{"x": map[string]any{"a": 1}}); err == nil {
		t.Fatal("an object argument was accepted")
	}
	if _, err := fillPath("/api/v1/tokens", map[string]any{"x": []any{[]any{1}}}); err == nil {
		t.Fatal("an array of arrays was accepted")
	}
}

func TestR_AGENT_003_TheRegistryRefusesAToolItCannotOffer(t *testing.T) {
	if _, err := New(Tool{Name: "x", Kind: Read, Path: "/files/a"}); err == nil {
		t.Error("a read tool outside /api/v1/ was accepted")
	}
	if _, err := New(Tool{Name: "bad name"}); err == nil {
		t.Error("a name with a space was accepted")
	}
	if _, err := New(Tool{Name: "a"}, Tool{Name: "a"}); err == nil {
		t.Error("a name twice was accepted")
	}
	base := fixture(t)
	r, err := base.With(DocsTools()...)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Lookup("search_docs"); !ok {
		t.Error("With lost the docs tools")
	}
	if _, ok := base.Lookup("search_docs"); ok {
		t.Error("With changed the registry it was called on")
	}
	bare, err := New(UI()...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bare.Arguments("ui_navigate", `{"route":"/projects"}`); err == nil || !strings.Contains(err.Error(), "no views") {
		t.Errorf("a registry without views checked a route: %v", err)
	}
	broken, err := ForAPI(func() []byte { return []byte("openapi: [") })
	if err != nil {
		t.Fatal(err)
	}
	if got := broken.Catalog(map[string]any{}); !strings.HasPrefix(got, "Error: the registry's operations are unavailable") {
		t.Errorf("a document that cannot be read: %s", got)
	}
}

// TestR_AGENT_003_ATextOfTooManyValuesIsNotDecoded: a read's answer and a call's arguments are counted before they are decoded; what
// stands inside a string is no value.
func TestR_AGENT_003_ATextOfTooManyValuesIsNotDecoded(t *testing.T) {
	r := fixture(t)
	list := func(n int) string { return strings.TrimSuffix(strings.Repeat("1,", n), ",") }
	read := map[string]any{"operation": "listProjects"}
	const refusal = "HTTP 200\nThe answer could not be read whole as JSON: it is too large or cut. Ask for less: a smaller limit, a narrower query."
	for name, tc := range map[string]struct {
		body string
		ok   bool
	}{
		"10,000 values":                           {`{"items":[` + list(10_000) + `]}`, true},
		"text of commas and brackets":             {`{"items":["` + strings.Repeat(`,[{\"`, 10_000) + `"]}`, true},
		"20,000 values":                           {`{"items":[` + list(20_000) + `]}`, false},
		"20,000 values, an empty line in between": {`{"items":[` + list(10_000) + ",\n\n" + list(10_000) + `]}`, false},
	} {
		got := r.Answer("api_read", read, 200, []byte(tc.body))
		if tc.ok != (got == "HTTP 200\n"+tc.body) || !tc.ok && got != refusal {
			t.Errorf("%s: %.200s", name, got)
		}
	}
	refused(t, r, "api_read", `{"operation":"listProjects","params":{"q":[`+list(20_000)+`]}}`, "the arguments hold more than 16384 values")
}
