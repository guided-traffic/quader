package rows

import "encoding/json"

// ViewVersion is what the package screens read of a stored chart version (R-HELM-012, R-HELM-021, R-HELM-022): the facts of its
// Chart.yaml as the version's attributes keep them, its archive (the version's lead item, while it is not in the trash), whether the
// index writes it deprecated, and the README and values read from the archive.
type ViewVersion struct {
	VersionID int64
	// Chart is the JSON of the facts of Chart.yaml (chart.Metadata) as uploaded, the version's attributes.
	Chart []byte
	// Path, SHA256 and Size are the archive's; Path is "" for a version whose archive the repository does not hold.
	Path   string
	SHA256 [32]byte
	Size   int64
	// Deprecated says that the index writes the version `deprecated: true`: its Chart.yaml says so or the platform set it (Q-HELM-32).
	Deprecated bool
	// Files is the JSON of the README and values read from the archive once (chartarchive.Docs, Q-HELM-42), when asked for; nil where
	// nothing read them.
	Files []byte
}

// ChartDeprecated reports whether a version's attributes, the facts of its Chart.yaml, say `deprecated: true`: no act clears such a
// deprecation, which is part of the archive.
func ChartDeprecated(attrs []byte) bool {
	var m struct {
		Deprecated bool `json:"deprecated"`
	}
	return json.Unmarshal(attrs, &m) == nil && m.Deprecated
}

// DeprecationChange sets or clears the platform's deprecation of one live version of a local repository (R-HELM-012, Q-HELM-32), recorded
// as package.metadata_changed of the actor.
type DeprecationChange struct {
	RepoID  int64
	RepoKey string
	// Name is the chart's name as written, Version the canonical form and Display the version as written.
	Name, Version, Display string
	Deprecated             bool
	Actor                  string
}
