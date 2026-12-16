package tools

import (
	"strings"
	"testing"
)

// The registry's seam (R-AGENT-010 to R-AGENT-012): names, schemas and the check of a call's arguments. Milliseconds, no data.

func TestR_AGENT_011_TheUIToolsCheckTheirArguments(t *testing.T) {
	r := Default()
	if _, err := r.Arguments("form_fill", `{"form":"repository-create","values":{"key":"npm-local"}}`); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"form":"repository-create"}`, `{"form":"","values":{}}`, `[1]`, `not json`, `{"form":"f","values":{},"submit":true}`} {
		if _, err := r.Arguments("form_fill", bad); err == nil {
			t.Errorf("form_fill %s was accepted", bad)
		}
	}
	if _, err := r.Arguments("ui_navigate", `{"route":"projects"}`); err == nil {
		t.Error("a route without a leading slash was accepted")
	}
	if _, err := r.Arguments("ui_state", ``); err != nil {
		t.Errorf("ui_state without arguments: %v", err)
	}
	if _, err := r.Arguments("nope", `{}`); err == nil || !strings.Contains(err.Error(), "no tool") {
		t.Errorf("an unknown tool: %v", err)
	}
}

func TestR_AGENT_004_AReadToolNamesAnOperationOfTheAPI(t *testing.T) {
	for _, tool := range Default().Tools() {
		if tool.Kind == Read && !strings.HasPrefix(tool.Path, "/api/v1/") {
			t.Errorf("%s reads %q", tool.Name, tool.Path)
		}
	}
	if _, err := New(Tool{Name: "x", Kind: Read, Path: "/files/a"}); err == nil {
		t.Error("a read tool outside /api/v1/ was accepted")
	}
	if _, err := New(Tool{Name: "bad name"}); err == nil {
		t.Error("a name with a space was accepted")
	}
	if _, err := New(Tool{Name: "a"}, Tool{Name: "a"}); err == nil {
		t.Error("a name twice was accepted")
	}
	r, err := Default().With(DocsTools()...)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Lookup("search_docs"); !ok {
		t.Error("With lost the docs tools")
	}
	if _, ok := Default().Lookup("search_docs"); ok {
		t.Error("With changed the registry it was called on")
	}
}
