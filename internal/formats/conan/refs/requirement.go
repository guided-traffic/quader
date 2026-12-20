package refs

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/conan/version"
)

// SplitRequirement splits a requirement as a recipe writes it, name/version[@user[/channel]][#revision], into the package's name and what
// a candidate is held to: the version or the range in brackets with the user and the channel, without the revision (R-CONAN-027). ok is
// false for a text whose name is no name of a reference, or that names no version.
func SplitRequirement(s string) (name, rng string, ok bool) {
	name, rest, found := strings.Cut(s, "/")
	if !found || name != strings.ToLower(name) || !part(name) {
		return "", "", false
	}
	rest, _, _ = strings.Cut(rest, "#")
	rest = strings.TrimSpace(rest)
	return name, rest, rest != "" && rest[0] != '@'
}

// Verdict is how a requirement's version or range holds a candidate.
type Verdict int

// The verdicts of [Holds].
const (
	Unknown Verdict = iota
	Inside
	Outside
)

// Holds reports whether a requirement's version or range, as [SplitRequirement] cut it, takes a version of the package as Quader names it
// (1.3.1, 1.3.1@acme/stable), as Conan resolves it (R-CONAN-004, Q-CONAN-29): a range in brackets by its conditions and the range's own
// include_prerelease, a version by its text; a requirement and a candidate are of one user and channel or the candidate is outside. A
// requirement Conan does not read, or a candidate that is no version of a reference, is Unknown.
func Holds(rng, candidate string) Verdict {
	expr, ruc, ok := splitWritten(rng)
	ver, user, channel, cok := splitVersionText(candidate)
	if !ok || !cok || !part(ver) {
		return Unknown
	}
	if ruc != joinUserChannel(user, channel) {
		return Outside
	}
	inner, isRange := version.IsRange(expr)
	if !isRange {
		if expr == ver {
			return Inside
		}
		return Outside
	}
	r, err := version.ParseRange(inner)
	if err != nil {
		return Unknown
	}
	if r.Contains(version.Parse(ver), version.ByRange) {
		return Inside
	}
	return Outside
}

// splitWritten splits a requirement's version or range from its @user/channel; a range in brackets may hold no "@".
func splitWritten(rng string) (expr, userChannel string, ok bool) {
	if strings.HasPrefix(rng, "[") {
		end := strings.IndexByte(rng, ']')
		if end < 0 {
			return "", "", false
		}
		expr, rest := rng[:end+1], rng[end+1:]
		if rest != "" && rest[0] != '@' {
			return "", "", false
		}
		return expr, strings.TrimPrefix(rest, "@"), true
	}
	expr, uc, _ := strings.Cut(rng, "@")
	return expr, uc, expr != ""
}

// joinUserChannel is user/channel as a requirement writes it after its "@": the user alone when there is no channel.
func joinUserChannel(user, channel string) string {
	if channel == "" {
		return user
	}
	return user + "/" + channel
}
