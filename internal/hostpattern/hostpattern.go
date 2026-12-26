// Package hostpattern is the one rule of a host pattern in the spelling of a remote's extraHosts, of a client certificate's hosts
// (repositories-and-proxy.md R-REPO-024, R-REPO-034) and of the names a listener admits (architecture.md R-ARCH-035): a lower-case host
// name or address with the wildcards * and ?, no port, no path, matched with path.Match. The standard library only, a leaf so that the
// repository's validation, the client certificates' store and the configuration refuse the same patterns.
package hostpattern

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// spelling is what a pattern may hold: letters, digits, '.', '-', '_' and the wildcards, 1 to 253 characters. It holds no '[' and no
// '\', so path.Match reads every such pattern without an error.
var spelling = regexp.MustCompile(`^[a-z0-9*?.\-_]{1,253}$`)

const letters = "abcdefghijklmnopqrstuvwxyz"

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

// Match reports whether a valid pattern matches a name, compared in lower case and without a last dot. * spans dots. The name is text:
// a wildcard in it stands for nothing.
func Match(pattern, name string) bool {
	ok, err := path.Match(pattern, strings.ToLower(strings.TrimSuffix(name, ".")))
	return err == nil && ok
}

// Confined reports whether a valid pattern names one host or stays below one domain, as a pattern must whose hosts receive a credential
// (R-REPO-024): behind its last wildcard stand a dot and a domain of two labels at least, the last of them no number. *.example.com
// passes; *, *.com, *example.com and 10.0.0.* do not. A domain whose names anyone can get, such as *.co.uk, is not recognised.
func Confined(p string) bool {
	i := strings.LastIndexAny(p, "*?")
	if i < 0 {
		return true
	}
	domain, dot := strings.CutPrefix(p[i+1:], ".")
	labels := strings.Split(domain, ".")
	return dot && len(labels) > 1 && !slices.Contains(labels, "") && strings.ContainsAny(labels[len(labels)-1], letters)
}
