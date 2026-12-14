package nuget

import (
	_ "embed" // the settings schema
	"encoding/json"
)

// settingsSchema is the JSON Schema 2020-12 of the nuget member of a repository document
// (R-ARCH-008, R-NUGET-007, R-NUGET-016). The repository service validates the member
// against it when a document is written, and GET /api/v1/formats serves it to the create
// form. nuget.vulnerabilityInfo takes local and off on every class and upstream, the pass-through of R-NUGET-023, on remote
// and virtual repositories (x-quader-enum-classes). nuget.symbolServerUrl has no default: a remote created from nuget.org's
// preset stores nuget.org's symbol server, any other has none until it is set (R-NUGET-022).
//
//go:embed settings.schema.json
var settingsSchema []byte

// The values of deleteMode (R-NUGET-007).
const (
	DeleteModeUnlist = "unlist"
	DeleteModeDelete = "delete"
)

// settings are the members of the nuget section of a repository document. The repository
// service stores the section as the document carries it, validated against
// [settingsSchema]; the format reads it back from the stored document of the request's
// repository, with the defaults for what the document leaves out.
type settings struct {
	// DeleteMode is nuget.deleteMode of a local repository.
	DeleteMode string
	// ForwardSearch is nuget.forwardSearch of a remote repository.
	ForwardSearch bool
	// SymbolServerURL is nuget.symbolServerUrl of a remote repository, "" for a remote that asks no symbol server
	// (R-NUGET-022).
	SymbolServerURL string
	// VulnerabilityInfo is nuget.vulnerabilityInfo: local, upstream or off, "" when the document leaves it out, which
	// [vulnInfoModeOf] resolves because the default depends on the installation and the class (R-VULN-018, R-NUGET-023).
	VulnerabilityInfo string
}

func defaultSettings() settings {
	return settings{DeleteMode: DeleteModeUnlist, ForwardSearch: true}
}

// settingsOf reads the nuget section of a stored repository document. The service refuses
// a value the schema does not allow, so a value that is none of the modes can only come
// from a row written around the service; it is the default.
func settingsOf(config []byte) settings {
	out := defaultSettings()
	var doc struct {
		NuGet struct {
			DeleteMode    string `json:"deleteMode"`
			ForwardSearch *bool  `json:"forwardSearch"`
			// SymbolServerURL is nuget.symbolServerUrl (R-NUGET-022).
			SymbolServerURL string `json:"symbolServerUrl"`
			// VulnerabilityInfo is nuget.vulnerabilityInfo (R-VULN-018).
			VulnerabilityInfo string `json:"vulnerabilityInfo"`
		} `json:"nuget"`
	}
	if json.Unmarshal(config, &doc) != nil {
		return out
	}
	switch doc.NuGet.DeleteMode {
	case DeleteModeUnlist, DeleteModeDelete:
		out.DeleteMode = doc.NuGet.DeleteMode
	}
	switch doc.NuGet.VulnerabilityInfo {
	case VulnInfoLocal, VulnInfoUpstream, VulnInfoOff:
		out.VulnerabilityInfo = doc.NuGet.VulnerabilityInfo
	}
	if doc.NuGet.ForwardSearch != nil {
		out.ForwardSearch = *doc.NuGet.ForwardSearch
	}
	out.SymbolServerURL = doc.NuGet.SymbolServerURL
	return out
}
