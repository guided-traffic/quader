package ansible

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_ANS_060_ACollectionIsDeprecatedAsAWhole: a deprecation names no version and carries a message for Quader's screens only; NuGet's
// reasons and alternate package and a message over 1,024 characters are refused with a sentence that says why.
func TestR_ANS_060_ACollectionIsDeprecatedAsAWhole(t *testing.T) {
	d, err := collectionDeprecation(formats.DeprecationChange{Package: "acme.tools", Deprecation: &formats.Deprecation{Message: " use acme.kit "}}, "u-1")
	if err != nil || d == nil || d.Message != "use acme.kit" || d.By != "u-1" {
		t.Errorf("deprecation %+v, %v", d, err)
	}
	if d, err := collectionDeprecation(formats.DeprecationChange{Package: "acme.tools"}, "u-1"); err != nil || d != nil {
		t.Errorf("a clear: %+v %v", d, err)
	}
	for name, c := range map[string]formats.DeprecationChange{
		"a version":              {Package: "acme.tools", Version: "1.0.0", Deprecation: &formats.Deprecation{}},
		"a clear of one version": {Package: "acme.tools", Version: "1.0.0"},
		"reasons":                {Package: "acme.tools", Deprecation: &formats.Deprecation{Reasons: []string{"Legacy"}}},
		"an alternate":           {Package: "acme.tools", Deprecation: &formats.Deprecation{Alternate: &formats.DeprecationAlternate{Package: "acme.kit"}}},
		"a long message":         {Package: "acme.tools", Deprecation: &formats.Deprecation{Message: strings.Repeat("x", formats.MaxDeprecationMessage+1)}},
	} {
		if _, err := collectionDeprecation(c, "u-1"); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// TestR_ANS_060_TheCollectionDocumentCarriesTheFlagAndAVirtualTakesItsFirstMembers: the collection document says deprecated as the
// summary holds it, and a virtual repository's merged document takes the flag of the first member that holds the collection.
func TestR_ANS_060_TheCollectionDocumentCarriesTheFlagAndAVirtualTakesItsFirstMembers(t *testing.T) {
	doc := galaxydoc.RenderCollection(galaxydoc.CollectionSummary{Namespace: "acme", Name: "tools", HighestVersion: "1.0.0", Deprecated: true}, galaxydoc.Addr{})
	var c struct {
		Deprecated bool `json:"deprecated"`
	}
	if err := json.Unmarshal(doc, &c); err != nil || !c.Deprecated {
		t.Errorf("document %s (%v)", doc, err)
	}
	merged := func(docs ...string) bool {
		t.Helper()
		var parts []formats.MemberDocument
		for _, d := range docs {
			parts = append(parts, formats.MemberDocument{Doc: []byte(d)})
		}
		b, err := mergeTimes(context.Background(), parts)
		if err != nil {
			t.Fatal(err)
		}
		var m timesDoc
		if err := json.Unmarshal(b.Doc, &m); err != nil {
			t.Fatal(err)
		}
		return m.Deprecated
	}
	if !merged("", `{"deprecated":true}`, `{"deprecated":false}`) || merged(`{"deprecated":false}`, `{"deprecated":true}`) {
		t.Error("the merged flag is not the first holding member's")
	}
}

// TestR_ANS_060_GalaxysPatchDeprecatesTheCollection: Galaxy's PATCH of the collection document with {"deprecated": …} (Q-ANS-161) is
// R-API-085's deprecation: each answers 202 with the address of a task that is completed at its first read (Q-ANS-5393); true deprecates,
// true again keeps the message the management operation gave and changes nothing, false clears it; a body without the boolean is refused with the sentence of the body to send, and a missing collection is 404.
func TestR_ANS_060_GalaxysPatchDeprecatesTheCollection(t *testing.T) {
	st := &ansibletest.Store{}
	o := hostOptions()
	o.Data = st
	h := formattest.NewHost(New(), o)
	if err := publishVersion("1.0.0")(h); err != nil {
		t.Fatal(err)
	}
	patch := func(path, body string) *formattest.Response {
		t.Helper()
		r, err := h.Serve(t.Context(), http.MethodPatch, path, strings.NewReader(body), false)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	const doc = "v3/collections/acme/tools/"
	var task string
	change := func(body string) {
		t.Helper()
		r := patch(doc, body)
		var a map[string]string
		if err := json.Unmarshal(r.Body.Bytes(), &a); r.Code != http.StatusAccepted || err != nil || len(a) != 1 {
			t.Fatalf("%s: %d %s", body, r.Code, r.Body.String())
		}
		_, path, ok := strings.Cut(a["task"], "/v3/collections/acme/tools/tasks/")
		if !ok || !strings.HasPrefix(a["task"], "http") {
			t.Fatalf("%s: the task's address is %q", body, a["task"])
		}
		task = doc + "tasks/" + path
		var got struct {
			ID, State  string
			Error      any
			FinishedAt string `json:"finished_at"`
		}
		if d := get(t, h, task); d.Code != http.StatusOK || json.Unmarshal(d.Body.Bytes(), &got) != nil || got.State != "completed" || got.Error != nil ||
			got.FinishedAt == "" || got.ID != strings.TrimSuffix(path, "/") {
			t.Fatalf("the task: %d %s", d.Code, d.Body.String())
		}
	}
	change(`{"deprecated": true}`)
	if r := get(t, h, doc); !strings.Contains(r.Body.String(), `"deprecated":true`) {
		t.Fatalf("the document after the change: %s", r.Body.String())
	}
	rq, err := h.NewRequest(t.Context(), http.MethodGet, doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	repo := rq.RepoRef().ID
	if _, err := st.SetCollectionDeprecation(t.Context(), nil, repo, "acme.tools", &rows.CollectionDeprecation{By: "u-1", Message: "Use acme.kit."}, rows.Audit{}); err != nil {
		t.Fatal(err)
	}
	before := h.RevSeq("acme.tools")
	change(`{"deprecated": true, "name": "tools"}`)
	if d, _, _ := st.CollectionDeprecation(t.Context(), nil, repo, "acme.tools"); d.Message != "Use acme.kit." || h.RevSeq("acme.tools") != before {
		t.Errorf("true again changed the deprecation: %+v, revision %d to %d", d, before, h.RevSeq("acme.tools"))
	}
	change(`{"deprecated": false}`)
	if r := get(t, h, doc); !strings.Contains(r.Body.String(), `"deprecated":false`) {
		t.Fatalf("the document after the clear: %s", r.Body.String())
	}
	if _, found, _ := st.CollectionDeprecation(t.Context(), nil, repo, "acme.tools"); found {
		t.Error("false left the deprecation")
	}
	for _, body := range []string{`{}`, `{"deprecated": null}`, `{"deprecated": "true"}`, `[true]`, `deprecated=true`} {
		if r := patch(doc, body); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), `{\"deprecated\": true}`) {
			t.Errorf("%s: %d %s", body, r.Code, r.Body.String())
		}
	}
	if r := patch("v3/collections/acme/nope/", `{"deprecated": true}`); r.Code != http.StatusNotFound {
		t.Errorf("a missing collection: %d %s", r.Code, r.Body.String())
	}
}
