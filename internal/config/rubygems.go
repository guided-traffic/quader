package config

import "time"

// RubyGems is the rubygems section (formats/rubygems.md R-GEMS-020): the timing of the built index of a virtual RubyGems repository and of
// a remote with delivery rules. The per-repository settings of the format are in the repository document, not here.
type RubyGems struct {
	VirtualIndexInterval time.Duration `yaml:"virtual_index_interval" default:"60s" validate:"min=10s,max=1h" doc:"Least time between two builds of the index (versions, names and the specs files) of a virtual RubyGems repository or of a remote with delivery rules (R-GEMS-020); the old build is served until the next one is stored."`
}
