package config

import (
	"math"
	"runtime/debug"
	"strings"
	"time"
)

// Runtime carries the values the chart derives per Deployment (R-HA-036,
// R-OPS-028): they arrive as ordinary mapped environment variables.
type Runtime struct {
	MemoryLimitRatio       float64       `yaml:"memory_limit_ratio" default:"0.85" validate:"min=0.1,max=1" doc:"Share of the container memory limit given to the Go runtime."`
	MemoryLimitBytes       ByteSize      `yaml:"memory_limit_bytes" default:"0" validate:"min=0" doc:"Container memory limit; 0 means none known."`
	TerminationGracePeriod time.Duration `yaml:"termination_grace_period" default:"0s" validate:"min=0s" doc:"Pod grace period; 0 means unknown."`
}

// GoMemoryLimit is the Go runtime's share of the container memory limit in bytes; 0 when no limit is known.
func (r Runtime) GoMemoryLimit() int64 {
	return int64(r.MemoryLimitRatio * float64(r.MemoryLimitBytes))
}

// ApplyGoMemoryLimit applies R-HA-036 at the start of a process: unless environ sets GOMEMLIMIT, the Go runtime's limit becomes
// GoMemoryLimit. It returns the limit in effect, 0 when none is known, and where it came from.
func (r Runtime) ApplyGoMemoryLimit(environ []string) (limit int64, source string) {
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "GOMEMLIMIT="); ok && v != "" {
			if l := debug.SetMemoryLimit(-1); l != math.MaxInt64 {
				return l, "GOMEMLIMIT"
			}
			return 0, "GOMEMLIMIT"
		}
	}
	if r.MemoryLimitBytes <= 0 {
		return 0, ""
	}
	l := r.GoMemoryLimit()
	debug.SetMemoryLimit(l)
	return l, "runtime.memory_limit_bytes"
}
