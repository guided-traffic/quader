package config

import (
	"net/url"
	"time"
)

// System configures system information and the replica registry (R-OPS-002 to
// R-OPS-004).
type System struct {
	PublicVersion       bool          `yaml:"public_version" default:"false" doc:"Expose the version to unauthenticated callers."`
	HeartbeatInterval   time.Duration `yaml:"heartbeat_interval" default:"10s" validate:"min=1s"`
	HeartbeatStaleAfter time.Duration `yaml:"heartbeat_stale_after" default:"30s" validate:"min=1s"`
	ReleaseCheck        string        `yaml:"release_check" default:"" doc:"The look-up of the newest released version of Quader (R-OPS-1080): daily or never. Quader reads the index of the public Helm chart repository once a day and shows the newest version on the dashboard of the admin area; the request names neither this installation nor its version. Empty (the default) declares nothing: the administrator's setting applies (Settings, General), daily until changed. A value declared here wins over it and is read-only in the UI and the API. never: nothing is fetched."`
	ReleaseIndexURL     string        `yaml:"release_index_url" default:"https://guided-traffic.github.io/quader/index.yaml" doc:"The chart repository index the look-up reads: the public one, or a mirror's. An absolute https or http URL without user information, query or fragment."`
}

// The values of system.release_check.
const (
	ReleaseCheckDaily = "daily"
	ReleaseCheckNever = "never"
)

// FactoryReleaseCheck is the look-up of the newest released version while neither the configuration nor an administrator set it
// (R-OPS-1080; the owner, 2026-12-25: on by default).
const FactoryReleaseCheck = ReleaseCheckDaily

// Validate checks the cross-field rules of the section.
func (s *System) Validate(r *Report) {
	if s.HeartbeatStaleAfter < 2*s.HeartbeatInterval {
		r.Add("heartbeat_stale_after", "must be at least 2 times heartbeat_interval")
	}
	switch s.ReleaseCheck {
	case "", ReleaseCheckDaily, ReleaseCheckNever:
	default:
		r.Add("release_check", "%q is neither daily nor never, nor empty for the administrator's setting", s.ReleaseCheck)
	}
	u, err := url.Parse(s.ReleaseIndexURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		r.Add("release_index_url", "must be an absolute https or http URL without user information, query or fragment")
	}
}
