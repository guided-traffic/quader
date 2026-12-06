package version

import "strings"

// RequirementHolds reports whether ansible-galaxy would install the version v for a collection dependency that asks for req (api-and-ui.md
// R-API-086, Q-API-490), read as ansible-core 2.21 reads it: meets_requirements of galaxy/dependency_resolution/versioning.py and the
// resolver's pre-release rule of providers.py. ok is false where ansible-galaxy cannot read the requirement (it fails on it) or v is no
// version.
//
//   - req is requirements joined by ",", none of them trimmed; each is an operator (`==`, `=`, `!=`, `>=`, `>`, `<=`, `<`) and a version,
//     or a version alone, which means `==`; `*` holds every version. The requirements are read in order and the first that v does not meet
//     ends the reading, so a requirement after it is never read.
//   - A version of a requirement is read loosely ([looseVersion]): `1.0` is 1.0.0, `1` is 1.0.0, a fourth number is dropped.
//   - A pre-release holds only a requirement that pins exactly it (the requirement without its leading "=" and outer white space is v as
//     written): the resolver passes over a pre-release otherwise unless the installation is asked for pre-releases, the candidate is an
//     archive, or the collection has no release at all, none of which the range alone tells.
func RequirementHolds(req, v string) (holds, ok bool) {
	ver, err := Parse(v)
	if err != nil {
		return false, false
	}
	met, ok := meetsRequirements(ver, req)
	if !ok || !met {
		return false, ok
	}
	if len(ver.Pre) > 0 {
		return strings.TrimSpace(strings.TrimLeft(req, "=")) == v, true
	}
	return true, true
}

// meetsRequirements is meets_requirements of ansible-core.
func meetsRequirements(v Semver, reqs string) (met, ok bool) {
	for _, req := range strings.Split(reqs, ",") {
		opLen := 1
		if len(req) > 1 && req[1] == '=' {
			opLen = 2
		}
		op, rest := req[:min(opLen, len(req))], req[min(opLen, len(req)):]
		switch op {
		case "!=", "==", "=", ">=", ">", "<=", "<":
		default:
			op, rest = "==", req
		}
		if rest == "*" {
			continue
		}
		want, readable := looseVersion(rest)
		if !readable {
			return false, false
		}
		c := Compare(v, want)
		var holds bool
		switch op {
		case "!=":
			holds = c != 0
		case "==", "=":
			holds = c == 0
		case ">=":
			holds = c >= 0
		case ">":
			holds = c > 0
		case "<=":
			holds = c <= 0
		case "<":
			holds = c < 0
		}
		if !holds {
			return false, true
		}
	}
	return true, true
}

// looseVersion is SemanticVersion.from_loose_version(LooseVersion(s)) of ansible-core: s split into runs of digits, runs of lower-case
// letters and the runs of other characters between them (dots dropped); the parts before the first part that is "-" or "+" and at most
// three of them must be numbers, a missing one 0; then the text from the first "+" or "-" that is not the last character to the end.
// The result must be a semantic version.
func looseVersion(s string) (Semver, bool) {
	if s == "" {
		return Semver{}, false
	}
	var parts []string
	for i := 0; i < len(s); {
		j := i + 1
		switch c := s[i]; {
		case c == '.':
			i = j
			continue
		case c >= '0' && c <= '9':
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
		case c >= 'a' && c <= 'z':
			for j < len(s) && s[j] >= 'a' && s[j] <= 'z' {
				j++
			}
		default:
			for j < len(s) && !looseMatched(s[j]) {
				j++
			}
		}
		parts = append(parts, s[i:j])
		i = j
	}
	end := min(3, len(parts))
	for i, p := range parts[:end] {
		if p == "-" || p == "+" {
			end = i
			break
		}
	}
	nums := []string{"0", "0", "0"}
	for i, p := range parts[:end] {
		if !numeric(p) {
			return Semver{}, false
		}
		if nums[i] = strings.TrimLeft(p, "0"); nums[i] == "" {
			nums[i] = "0"
		}
	}
	extra := ""
	if i := strings.IndexAny(s, "+-"); i >= 0 {
		// The leftmost "+" or "-" with a character after it: re.search('[+-].+$', s).
		for k := i; k < len(s)-1; k++ {
			if s[k] == '+' || s[k] == '-' {
				extra = s[k:]
				break
			}
		}
	}
	return parsed(strings.Join(nums, ".") + extra)
}

func parsed(s string) (Semver, bool) {
	v, err := Parse(s)
	return v, err == nil
}

// looseMatched reports whether LooseVersion's pattern matches the character: a digit, a lower-case letter or a dot.
func looseMatched(c byte) bool {
	return c == '.' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z')
}
