package indexbuild

// The outcomes a build of an index unit is counted by (quader_index_builds_total{format,class,outcome}, R-REPO-081).
const (
	// OutcomePublished: the build committed a new generation, or dropped a unit that has no files left.
	OutcomePublished = "published"
	// OutcomeUnchanged: nothing had changed since the published generation; nothing was written.
	OutcomeUnchanged = "unchanged"
	// OutcomeFailed: the build published nothing and recorded its reason on the unit.
	OutcomeFailed = "failed"
)
