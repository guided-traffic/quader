package composer

import (
	_ "embed" // the settings schema
	"encoding/json"
)

// settingsSchema is the JSON Schema 2020-12 of the composer member of a repository document (R-ARCH-008, R-COMPOSER-021). The
// repository service validates the member against it when a document is written, and GET /api/v1/formats serves it to the settings
// form. composer.securityAdvisories has no default: left out, it follows the installation's advisory data (advisoriesModeOf).
//
//go:embed settings.schema.json
var settingsSchema []byte

// The values of composer.securityAdvisories (R-COMPOSER-021, Q-COMPOSER-25).
const (
	advisoriesLocal = "local"
	advisoriesOff   = "off"
)

// settings are the members of the composer section of a repository document, read back from the stored document of the request's
// repository.
type settings struct {
	// SecurityAdvisories is composer.securityAdvisories: local or off, "" when the document leaves it out, which advisoriesModeOf
	// resolves because the default depends on the installation.
	SecurityAdvisories string
}

// settingsOf reads the composer section of a stored repository document. The service refuses a value the schema does not allow, so a
// value that is none of the modes can only come from a row written around the service; it is left out.
func settingsOf(config []byte) settings {
	var doc struct {
		Composer struct {
			SecurityAdvisories string `json:"securityAdvisories"`
		} `json:"composer"`
	}
	var out settings
	if json.Unmarshal(config, &doc) != nil {
		return out
	}
	switch doc.Composer.SecurityAdvisories {
	case advisoriesLocal, advisoriesOff:
		out.SecurityAdvisories = doc.Composer.SecurityAdvisories
	}
	return out
}
