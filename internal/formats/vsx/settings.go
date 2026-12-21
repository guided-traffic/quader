package vsx

import (
	_ "embed" // the settings schema
	"encoding/json"
)

// settingsSchema is the JSON Schema 2020-12 of the vsx member of a repository document (R-VSX-022). The repository service validates the
// member against it when a document is written, and GET /api/v1/formats serves it to the repository's form.
//
//go:embed settings.schema.json
var settingsSchema []byte

// DefaultMinimumReleaseAge is the value in the field of vsx.minimumReleaseAge, in days (Q-VSX-19): the schema's default.
const DefaultMinimumReleaseAge = 7

// settings are the members of the vsx section of a repository document, with the defaults for what the document leaves out.
type settings struct {
	// MinimumReleaseAge is vsx.minimumReleaseAge in days: a remote lists and fetches no version younger (R-VSX-022).
	MinimumReleaseAge int
}

// settingsOf reads the vsx section of a stored repository document. The service refuses a value the schema does not allow, so a document
// that does not parse, or a value outside 0 to 365, can only come from a row written around the service; it yields the default.
func settingsOf(config []byte) settings {
	out := settings{MinimumReleaseAge: DefaultMinimumReleaseAge}
	var doc struct {
		VSX struct {
			MinimumReleaseAge *int `json:"minimumReleaseAge"`
		} `json:"vsx"`
	}
	if json.Unmarshal(config, &doc) != nil {
		return out
	}
	if a := doc.VSX.MinimumReleaseAge; a != nil && *a >= 0 && *a <= maxMinimumReleaseAge {
		out.MinimumReleaseAge = *a
	}
	return out
}

// maxMinimumReleaseAge is the schema's maximum of vsx.minimumReleaseAge.
const maxMinimumReleaseAge = 365
