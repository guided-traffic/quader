package nuget

import "testing"

// TestR_NUGET_010_TheIDWordsAreTheIDAsPublishedSplitAndFolded: the words of the ID that search_doc carries with the highest weight are
// those of the ID as published, split at ".", "-", "_" and where a capital follows a lower-case letter or a digit, then folded
// (ha-and-helm.md Q-HA-511). InsertVersion and the fill of the rows stored before both take them from here.
func TestR_NUGET_010_TheIDWordsAreTheIDAsPublishedSplitAndFolded(t *testing.T) {
	for declared, want := range map[string]string{
		"NewtonsoftJson":       "newtonsoft json",
		"Newtonsoft.Json":      "newtonsoft json",
		"newtonsoft.json":      "newtonsoft json",
		"Microsoft.AspNetCore": "microsoft asp net core",
		"Acme-Core_Utils":      "acme core utils",
		"Net6Core":             "net6 core",
		"xUnit":                "x unit",
		"ABCDef":               "abcdef",
		"ÖlmannWerkzeuge":      "ölmann werkzeuge",
		"straßeÄrger.Kit":      "straße ärger kit",
		"":                     "",
	} {
		if got := foldSearch(declared, "", "", "", "", "").ID; got != want {
			t.Errorf("the words of %q = %q, want %q", declared, got, want)
		}
	}
}
