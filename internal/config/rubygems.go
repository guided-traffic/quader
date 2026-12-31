package config

import "time"

// RubyGems is the rubygems section (formats/rubygems.md R-GEMS-020): the timing of the built index of a virtual RubyGems repository and of
// a remote with delivery rules. The per-repository settings of the format are in the repository document, not here.
type RubyGems struct {
	VirtualIndexInterval time.Duration `yaml:"virtual_index_interval" default:"60s" validate:"min=10s,max=1h" doc:"Least time between the last build of the index (versions, names and the specs files) of a virtual RubyGems repository or of a remote with delivery rules and one that a read asks for because an upstream changed (R-GEMS-020); a push, a yank and a change of members, rules or claims build without this delay, but where pushes follow each other the next build starts at the earliest as long after the last one as that one took, at most this time; the old build is served until the next one is stored."`
}
