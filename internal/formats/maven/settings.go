package maven

import (
	_ "embed" // the settings schema
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/maven/version"
)

// settingsSchema is the JSON Schema 2020-12 of the maven member of a repository document (R-MVN-005). The repository service validates
// the member against it when a document is written, and GET /api/v1/formats serves it to the create form, which shows it behind the
// advanced settings.
//
//go:embed settings.schema.json
var settingsSchema []byte

// The values of maven.versionPolicy (R-MVN-005, Q-MVN-5).
const (
	PolicyBoth      = "releasesAndSnapshots"
	PolicyReleases  = "releases"
	PolicySnapshots = "snapshots"
)

// settings are the members of the maven section of a repository document.
type settings struct {
	// VersionPolicy is maven.versionPolicy: which kinds of version the repository takes (R-MVN-005).
	VersionPolicy string
}

// takes reports whether the repository takes a version of the kind v is: a snapshot version or a release.
func (s settings) takes(v string) bool {
	switch s.VersionPolicy {
	case PolicyReleases:
		return !version.IsSnapshot(v)
	case PolicySnapshots:
		return version.IsSnapshot(v)
	}
	return true
}

// settingsOf reads the maven member of a repository document, with the defaults for what it leaves out. The member was validated
// against the schema when it was written, so a member that does not parse is read as the defaults.
func settingsOf(config json.RawMessage) settings {
	s := settings{VersionPolicy: PolicyBoth}
	var doc struct {
		Maven struct {
			VersionPolicy string `json:"versionPolicy"`
		} `json:"maven"`
	}
	if len(config) == 0 || json.Unmarshal(config, &doc) != nil {
		return s
	}
	switch doc.Maven.VersionPolicy {
	case PolicyReleases, PolicySnapshots:
		s.VersionPolicy = doc.Maven.VersionPolicy
	}
	return s
}
