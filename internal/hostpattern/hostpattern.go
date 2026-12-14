// Package hostpattern is the one rule of a host pattern in the spelling of a remote's extraHosts and of a client certificate's hosts
// (repositories-and-proxy.md R-REPO-024, R-REPO-034): a lower-case host name or address with the wildcards * and ?, no port, no path,
// matched with path.Match. The standard library only, a leaf so that the repository's validation and the client certificates' store
// refuse the same patterns.
package hostpattern

import (
	"regexp"
	"strings"
)

// spelling is what a pattern may hold: letters, digits, '.', '-', '_' and the wildcards, 1 to 253 characters. It holds no '[' and no
// '\', so path.Match reads every such pattern without an error.
var spelling = regexp.MustCompile(`^[a-z0-9*?.\-_]{1,253}$`)

// Normalize is a pattern as it is checked and stored: without the spaces around it, in lower case.
func Normalize(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// Check returns why a normalized pattern is refused, or "" for a valid one.
func Check(p string) string {
	if !spelling.MatchString(p) {
		return "must be a host name pattern in lower case: letters, digits, '.', '-', '_', with * and ? as wildcards (*.partner.example), without port or path"
	}
	return ""
}
