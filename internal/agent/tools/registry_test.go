package tools

import (
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// The registry over the API document itself (R-AGENT-005, R-AGENT-010, R-AGENT-012): every form names an operation of it, no form's
// input shows a secret field, and every JSON GET of /api/v1 is a read operation. The document is read once for the tests,
// in about a third of a second; no data is moved.

const apiDocument = "../../../api/openapi.yaml"

var real = sync.OnceValues(func() (*Registry, error) {
	spec, err := os.ReadFile(apiDocument)
	if err != nil {
		return nil, err
	}
	return ForAPI(func() []byte { return spec })
})

// document is the API document as kin-openapi reads it, for the tests that check it without the registry's code.
var document = sync.OnceValues(func() (*openapi3.T, error) { return openapi3.NewLoader().LoadFromFile(apiDocument) })

func loadDocument(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := document()
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func realRegistry(t *testing.T) (*Registry, map[string]*Operation, []string) {
	t.Helper()
	r, err := real()
	if err != nil {
		t.Fatal(err)
	}
	ops, reads, err := r.Operations()
	if err != nil {
		t.Fatal(err)
	}
	return r, ops, reads
}

// TestR_AGENT_010_EveryFormNamesAnOperationOfTheAPI: a form whose marker names no operation of the document fails, and every form's
// fill can be checked.
func TestR_AGENT_010_EveryFormNamesAnOperationOfTheAPI(t *testing.T) {
	r, ops, _ := realRegistry(t)
	if len(r.Forms()) < 100 || len(r.Views()) < 100 {
		t.Fatalf("the registry holds %d forms and %d views", len(r.Forms()), len(r.Views()))
	}
	for _, f := range r.Forms() {
		o := ops[f.ID]
		if o == nil {
			t.Errorf("the form %s of %v names no operation of %s", f.ID, f.Sources, apiDocument)
			continue
		}
		if _, err := o.check(); err != nil {
			t.Errorf("the form %s cannot be checked: %v", f.ID, err)
		}
	}
}

// TestR_AGENT_005_NoFormInputHoldsASecretField: the input the model reads of a form names no secret member; the secret fields the
// document marks are listed beside it and refused by a fill.
func TestR_AGENT_005_NoFormInputHoldsASecretField(t *testing.T) {
	r, ops, _ := realRegistry(t)
	for _, f := range r.Forms() {
		o := ops[f.ID]
		if o == nil {
			continue
		}
		in := marshal(o.Input)
		for _, mark := range []string{`"writeOnly":true`, `"x-quader-secret"`, `"format":"password"`, `/SecretField"`, `/RepositorySecretField"`} {
			if strings.Contains(in, mark) {
				t.Errorf("the input of the form %s holds %s", f.ID, mark)
			}
		}
	}
	for id, want := range map[string]string{"createProjectRepository": "remote.password", "updateAgentSettings": "apiKey"} {
		if o := ops[id]; o == nil || !contains(o.Secrets, want) {
			t.Errorf("the secret fields of %s lack %s", id, want)
		}
	}
	refused(t, r, "form_fill", `{"form":"createProjectRepository","values":{"remote":{"password":{"value":"pw"}}}}`, "is a secret field")
	refused(t, r, "form_fill", `{"form":"updateAgentSettings","values":{"apiKey":{"value":"k"}}}`, "is a secret field")
}

// TestR_AGENT_012_EveryJSONGetOfTheAPIIsARead: the read operations are exactly the GETs below /api/v1/ with a JSON answer, read from
// the document here without the registry's code.
func TestR_AGENT_012_EveryJSONGetOfTheAPIIsARead(t *testing.T) {
	_, _, reads := realRegistry(t)
	doc := loadDocument(t)
	var want []string
	for path, item := range doc.Paths.Map() {
		if item.Get == nil || !strings.HasPrefix(path, "/api/v1/") {
			continue
		}
		for code, res := range item.Get.Responses.Map() {
			if code[0] != '2' || res.Value == nil {
				continue
			}
			for media := range res.Value.Content {
				if media == "application/json" || strings.HasSuffix(media, "+json") && media != "application/problem+json" {
					want = append(want, item.Get.OperationID)
				}
			}
		}
	}
	sort.Strings(want)
	want = compactSorted(want)
	if strings.Join(reads, " ") != strings.Join(want, " ") {
		t.Fatalf("the registry reads %d operations, the document has %d JSON GETs below /api/v1/", len(reads), len(want))
	}
}

func compactSorted(list []string) []string {
	out := list[:0]
	for i, v := range list {
		if i == 0 || v != list[i-1] {
			out = append(out, v)
		}
	}
	return out
}
