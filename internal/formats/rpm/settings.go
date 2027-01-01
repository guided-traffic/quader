package rpm

import (
	_ "embed" // the settings schema
	"encoding/json"
)

// settingsSchema is the JSON Schema 2020-12 of the rpm member of a repository document (R-ARCH-008, R-RPM-002, R-RPM-017, R-RPM-019).
// The repository service validates the member against it when a document is written, and GET /api/v1/formats serves it to the create
// form.
//
//go:embed settings.schema.json
var settingsSchema []byte

// Settings are the members of the rpm member of a repository document, with the defaults for what the document leaves out.
type Settings struct {
	// Depth applies to local repositories: the folder depth of R-RPM-002.
	Depth int
	// Distribution applies to local and remote repositories: the distribution whose advisories they are matched against, one of
	// advisorykey.Distributions, "" for none named (R-RPM-027, Q-RPM-85340).
	Distribution string
	// UpstreamKeys applies to remote repositories: the armoured block, "" for none (R-RPM-017, package RPM-6).
	UpstreamKeys string
	// AcceptExpiredKeys applies to remote repositories: a key of UpstreamKeys that has expired since verifies what it signed while it was
	// valid (Q-RPM-14500).
	AcceptExpiredKeys bool
	// Paths applies to virtual repositories: the roots of the remote members it serves (R-RPM-019, package RPM-8).
	Paths []string
}

// SettingsOf reads the rpm member of a stored repository document (the whole document's JSON), with the defaults for what it leaves out.
// The service refuses a value the schema does not allow, so only a row written around the service can fail to parse; it yields the
// defaults.
func SettingsOf(config []byte) Settings {
	out := Settings{Paths: []string{}}
	var doc struct {
		RPM *struct {
			Depth         *int     `json:"depth"`
			Distribution  string   `json:"distribution"`
			UpstreamKeys  *string  `json:"upstreamKeys"`
			AcceptExpired bool     `json:"acceptExpiredKeys"`
			Paths         []string `json:"paths"`
		} `json:"rpm"`
	}
	if err := json.Unmarshal(config, &doc); err != nil || doc.RPM == nil {
		return out
	}
	if d := doc.RPM.Depth; d != nil && *d >= 0 && *d <= MaxDepth {
		out.Depth = *d
	}
	out.Distribution = doc.RPM.Distribution
	if k := doc.RPM.UpstreamKeys; k != nil {
		out.UpstreamKeys = *k
	}
	out.AcceptExpiredKeys = doc.RPM.AcceptExpired
	if doc.RPM.Paths != nil {
		out.Paths = doc.RPM.Paths
	}
	return out
}
