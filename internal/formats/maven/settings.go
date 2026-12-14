package maven

import (
	_ "embed" // the settings schema
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

// settingsSchema is the JSON Schema 2020-12 of the maven member of a repository document: versionPolicy (R-MVN-005), and the sweep of
// superseded snapshot builds, snapshotBuildSweep and its window snapshotBuildRetentionDays (R-MVN-009), which the task maven-sweep of
// internal/formatdata/maven reads from the stored document. The repository service validates the member against it when a document is
// written, and GET /api/v1/formats serves it to the create form, which shows it behind the advanced settings.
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

// settingsOf reads the maven member of a repository document, with the defaults for what it leaves out.
func settingsOf(config json.RawMessage) settings {
	var doc struct {
		Maven json.RawMessage `json:"maven"`
	}
	if len(config) == 0 || json.Unmarshal(config, &doc) != nil {
		return memberSettings(nil)
	}
	return memberSettings(doc.Maven)
}

// memberSettings reads the maven member itself, as a mirror pass is handed it (discover.Upstream.Settings). The member was validated
// against the schema when it was written, so a member that does not parse is read as the defaults.
func memberSettings(member json.RawMessage) settings {
	s := settings{VersionPolicy: PolicyBoth}
	var m struct {
		VersionPolicy string `json:"versionPolicy"`
	}
	if len(member) == 0 || json.Unmarshal(member, &m) != nil {
		return s
	}
	switch m.VersionPolicy {
	case PolicyReleases, PolicySnapshots:
		s.VersionPolicy = m.VersionPolicy
	}
	return s
}
