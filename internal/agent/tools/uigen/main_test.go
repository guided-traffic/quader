package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// The completeness check of the registry's UI half (R-AGENT-010): the generated files are what the generator writes now, and a form
// or a dialog without a marker fails it with its file and line. The repository's test reads the route table and the templates of
// web/src/app (839 files) and the API document for the forms' secret members (about a second); the others read a few lines in memory.

const root = "../../../.."

func TestR_AGENT_010_TheGeneratedRegistryIsCurrent(t *testing.T) {
	ui, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	j, ts, err := Render(ui)
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string][]byte{outJSON: j, outTS: ts} {
		got, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is not what the generator writes now; run make generate", file)
		}
	}
}

func TestR_AGENT_010_AFormWithoutAMarkerFails(t *testing.T) {
	fsys := fstest.MapFS{
		"features/a/a.html": {Data: []byte("<p>x</p>\n<form [formGroup]=\"f\" (ngSubmit)=\"save()\">\n</form>\n")},
		"features/a/b.ts": {Data: []byte("template: `\n  <h2 quaderDialogTitle>Delete</h2>\n" +
			"  <form data-agent-form=\"none\" (ngSubmit)=\"x()\"></form>\n" +
			"  <h2 quaderDialogTitle data-agent-form=\"createToken createServiceAccountTechnicalToken\">New</h2>`,\n")},
		"features/a/c.ts":           {Data: []byte("open({ agentForm: project ? 'deleteProjectThing' : 'deleteThing', title: 'x' });\n")},
		"features/a/e.ts":           {Data: []byte("x = {\n  agentForm: [\n    'listOne',\n    'listTwo',\n  ],\n  title: 'y',\n};\n")},
		"features/a/d.html":         {Data: []byte("<form data-agent-form=\"delete-thing\"></form>\n<form data-agent-form=\"\"></form>\n")},
		"features/a/a.spec.ts":      {Data: []byte("<form></form>")},
		"api/generated/x.ts":        {Data: []byte("<form></form>")},
		"core/x.generated.ts":       {Data: []byte("<form></form>")},
		"shared/confirm-dialog.ts":  {Data: []byte("readonly agentForm: AgentFormMarker;\n<h2 quaderDialogTitle [attr.data-agent-form]=\"m\">\n")},
		"features/a/styles.css":     {Data: []byte("form {}")},
		"features/a/no-form.html":   {Data: []byte("<formation></formation><quader-form></quader-form>")},
		"features/a/two-lines.html": {Data: []byte("<form\n  data-agent-form=\"updateThing\"\n  (ngSubmit)=\"s()\"\n>\n</form>\n")},
	}
	_, err := Forms(fsys, "web/src/app")
	if err == nil {
		t.Fatal("a form without a marker passed")
	}
	for _, want := range []string{
		"web/src/app/features/a/a.html:2: a <form> without data-agent-form",
		"web/src/app/features/a/b.ts:2: a dialog title without data-agent-form",
		`web/src/app/features/a/d.html:1: the marker "delete-thing" is no operationId`,
		"web/src/app/features/a/d.html:2: an empty marker",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error lacks %q:\n%v", want, err)
		}
	}
	if n := strings.Count(err.Error(), "\n  "); n != 4 {
		t.Errorf("%d findings, want 4:\n%v", n, err)
	}

	delete(fsys, "features/a/a.html")
	delete(fsys, "features/a/d.html")
	fsys["features/a/b.ts"] = &fstest.MapFile{Data: []byte(strings.Replace(string(fsys["features/a/b.ts"].Data),
		"<h2 quaderDialogTitle>", `<h2 quaderDialogTitle data-agent-form="deleteThing">`, 1))}
	forms, err := Forms(fsys, "web/src/app")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, f := range forms {
		ids = append(ids, f.ID)
	}
	want := []string{"createServiceAccountTechnicalToken", "createToken", "deleteProjectThing", "deleteThing", "listOne", "listTwo", "updateThing"}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("forms = %v, want %v", ids, want)
	}
	if got := forms[3].Sources; !reflect.DeepEqual(got, []string{"web/src/app/features/a/b.ts", "web/src/app/features/a/c.ts"}) {
		t.Errorf("the sources of deleteThing are %v", got)
	}
}

func TestR_AGENT_010_TheViewsAreTheBuiltRowsOfTheRouteTable(t *testing.T) {
	page := "## x\n\n### R-UI-003 — routes\n\n| Route | Screen | Requirement |\n|---|---|---|\n" +
		"| `/projects/{project}` | The **project** | [R-UI-010](#r-ui-010) |\n" +
		"| `/search` `?q=&format=` | Search | R-UI-020 |\n" +
		"| `/files/{path…}` | A file | R-UI-030 |\n" +
		"| `/later` | Not built yet: not built | R-UI-040 |\n" +
		"\nafter the table `/not-a-route`\n"
	views, err := Views(page)
	if err != nil {
		t.Fatal(err)
	}
	want := []View{
		{Route: "/files/{path…}", Params: []string{"path"}, Shows: "A file", Requirements: "R-UI-030"},
		{Route: "/projects/{project}", Params: []string{"project"}, Shows: "The project", Requirements: "R-UI-010"},
		{Route: "/search", Params: []string{}, Query: []string{"q", "format"}, Shows: "Search", Requirements: "R-UI-020"},
	}
	if !reflect.DeepEqual(views, want) {
		t.Errorf("views =\n%+v\nwant\n%+v", views, want)
	}
	if _, err := Views(strings.Replace(page, "/search", "/projects/{project}", 1)); err == nil {
		t.Error("a route twice passed")
	}
	if _, err := Views("no table"); err == nil {
		t.Error("a page without the table passed")
	}
}
