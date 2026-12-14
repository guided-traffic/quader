package config

import "time"

// Support configures the support bundles (operations-and-observability.md R-OPS-027).
type Support struct {
	BundleRetentionDays  int           `yaml:"bundle_retention_days" default:"7" validate:"min=1,max=90" doc:"Days a support bundle is kept; the task support-bundle-expiry deletes it after that, and its blobs follow after the grace period of the garbage collection."`
	CollectTimeout       time.Duration `yaml:"collect_timeout" default:"2m" validate:"min=10s,max=30m" doc:"How long the replicas have to write their parts of a support bundle; a bundle whose parts are not all written by then turns partial. It bounds the capture and upload of a replica's part as well."`
	MaxCPUProfileSeconds int           `yaml:"max_cpu_profile_seconds" default:"60" validate:"min=0,max=600" doc:"The longest CPU profile a support bundle may ask of each replica (include.cpuProfileSeconds); 0 refuses every CPU profile."`
}

// Validate keeps the longest CPU profile inside the collection's deadline, so a replica asked for it can still upload its part.
func (s *Support) Validate(r *Report) {
	if time.Duration(s.MaxCPUProfileSeconds)*time.Second >= s.CollectTimeout {
		r.Add("max_cpu_profile_seconds", "%d s must be shorter than support.collect_timeout (%s), which also bounds the upload", s.MaxCPUProfileSeconds, s.CollectTimeout)
	}
}
