package vsx

import (
	_ "embed" // the settings schema
	"encoding/json"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/sigzip"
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
	// UpstreamKeys is vsx.upstreamKeys: the keys one of which has to sign a .vsix the upstream lists as signed, "" for the key the
	// upstream itself names (R-VSX-015, Q-VSX-9660).
	UpstreamKeys string
	// MinimumReleaseAge is vsx.minimumReleaseAge in days: a remote lists and fetches no version younger (R-VSX-022).
	MinimumReleaseAge int
	// AgeExceptions are the folded IDs of vsx.minimumReleaseAgeExceptions, the extensions the release age does not hold back (Q-VSX-9662).
	AgeExceptions map[string]bool
}

// settingsOf reads the vsx section of a stored repository document. The service refuses a value the schema does not allow, so a document
// that does not parse, or a value outside 0 to 365, can only come from a row written around the service; it yields the default.
func settingsOf(config []byte) settings {
	out := settings{MinimumReleaseAge: DefaultMinimumReleaseAge}
	var doc struct {
		VSX struct {
			UpstreamKeys      string   `json:"upstreamKeys"`
			MinimumReleaseAge *int     `json:"minimumReleaseAge"`
			AgeExceptions     []string `json:"minimumReleaseAgeExceptions"`
		} `json:"vsx"`
	}
	if json.Unmarshal(config, &doc) != nil {
		return out
	}
	if a := doc.VSX.MinimumReleaseAge; a != nil && *a >= 0 && *a <= maxMinimumReleaseAge {
		out.MinimumReleaseAge = *a
	}
	out.UpstreamKeys = strings.TrimSpace(doc.VSX.UpstreamKeys)
	if len(doc.VSX.AgeExceptions) > 0 {
		out.AgeExceptions = make(map[string]bool, len(doc.VSX.AgeExceptions))
		for _, id := range doc.VSX.AgeExceptions {
			out.AgeExceptions[names.Fold(id)] = true
		}
	}
	return out
}

// memberSettings reads the vsx member alone, as a mirror pass, a fill and the connection test are lent it.
func memberSettings(member json.RawMessage) settings {
	if len(member) == 0 {
		return settingsOf(nil)
	}
	return settingsOf([]byte(`{"vsx":` + string(member) + `}`))
}

// trustedKeys are the keys of vsx.upstreamKeys, nil for a remote without: the repository service read them when they were saved, so a text
// that does not read was written around it and trusts no key.
func (s settings) trustedKeys() ([]*sigzip.Key, error) {
	if s.UpstreamKeys == "" {
		return nil, nil
	}
	keys, err := sigzip.ParseKeys([]byte(s.UpstreamKeys))
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(fmt.Errorf("vsx: the stored upstream keys do not read: %w", err)))
	}
	return keys, nil
}

// maxMinimumReleaseAge is the schema's maximum of vsx.minimumReleaseAge.
const maxMinimumReleaseAge = 365
