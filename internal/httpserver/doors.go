package httpserver

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// Doors is what the start-up rule of [CheckDoors] knows of a route table.
type Doors struct {
	// Prefixes are the paths below which a write meets a door of the read-only maintenance mode (operations-and-observability.md
	// R-OPS-024, Q-OPS-208): the management API's shared step (/api/v1/), the format dispatcher (/api/<format>/ and the registry
	// root /v2/) and the files service (/files/).
	Prefixes []string
	// Exempt are the patterns outside every door that may take a write: the caller names each with its reason.
	Exempt []string
	// Families are the package families (/api/<format>/ for every format the dispatcher serves, and /files/), and Owned the
	// patterns and uncleaned prefixes their owners registered: the dispatcher's and the file handler's tell a Bastion's marking
	// the route of every request (bastion.md R-BAS-013), and nothing else may serve below a family.
	Families, Owned []string
}

// CheckDoors returns the violations of two rules over the patterns and uncleaned prefixes of a client router:
//
//   - a pattern that can take a write (no method, or a method other than GET, HEAD and OPTIONS) lies below a door of the read-only
//     mode or is one of d.Exempt, so no route writes past the mode;
//   - a pattern below a package family is one of d.Owned.
//
// A new route that breaks either stops start-up until it is placed.
func CheckDoors(patterns []string, d Doors) []string {
	var out []string
	for _, p := range patterns {
		if p == CatchAllPattern || p == RootPattern {
			continue
		}
		path := LiteralPatternPath(p)
		if writes(p) && !belowAny(path, d.Prefixes) && !slices.Contains(d.Exempt, p) {
			out = append(out, fmt.Sprintf("%q can take a write and lies below no door of the read-only mode (R-OPS-024): register it below one, or name it as exempt with its reason", p))
		}
		for _, f := range d.Families {
			if belowAny(path, []string{f}) && !slices.Contains(d.Owned, p) {
				out = append(out, fmt.Sprintf("%q lies below %s, which only the format dispatcher and the file handler serve (R-BAS-013)", p, f))
			}
		}
	}
	return out
}

// writes reports whether a pattern can take a write method: one without a method takes every method.
func writes(pattern string) bool {
	m, _, ok := strings.Cut(pattern, " ")
	if !ok || strings.Contains(m, "/") {
		return true
	}
	return m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions
}

// belowAny reports whether path is one of prefixes (with or without its trailing slash) or lies below one.
func belowAny(path string, prefixes []string) bool {
	for _, pre := range prefixes {
		if strings.HasPrefix(path, pre) || path == strings.TrimSuffix(pre, "/") {
			return true
		}
	}
	return false
}
