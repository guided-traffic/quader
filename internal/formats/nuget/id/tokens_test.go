package id

import "testing"

// TestR_NUGET_010_IDTokensSplitAtSeparatorsAndCaseChanges: the words of an ID as published, its case kept.
func TestR_NUGET_010_IDTokensSplitAtSeparatorsAndCaseChanges(t *testing.T) {
	for in, want := range map[string]string{
		"Acme.Widgets":          "Acme Widgets",
		"acme.widgets":          "acme widgets",
		"Newtonsoft.Json":       "Newtonsoft Json",
		"NewtonsoftJson":        "Newtonsoft Json",
		"Acme-Core_Utils":       "Acme Core Utils",
		"System.Text.Json":      "System Text Json",
		"ABCDef":                "ABCDef",
		"Net6Core":              "Net6 Core",
		"a..b--c__d":            "a b c d",
		".Leading":              "Leading",
		"Trailing.":             "Trailing",
		"Microsoft.AspNetCore":  "Microsoft Asp Net Core",
		"xUnit":                 "x Unit",
		"":                      "",
		"Ünïcode.Ärger":         "Ünïcode Ärger",
		"Acme.Widgets.Extra.V2": "Acme Widgets Extra V2",
	} {
		if got := Tokens(in); got != want {
			t.Errorf("Tokens(%q) = %q, want %q", in, got, want)
		}
	}
}
