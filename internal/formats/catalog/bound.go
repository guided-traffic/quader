package catalog

import (
	"fmt"
	"strings"
)

// WellKnownPrefix is the host-root path below which a format declares its bound paths (endpoints.md R-EP-006, RFC 8615): the
// prefix httpserver.ReservedWellKnownPrefix reserves, with its slash. The catalog is a leaf and spells it here; the dispatcher's
// test holds the two together.
const WellKnownPrefix = "/.well-known/"

// BoundPrefixes are the literal bound-host patterns of the format (endpoints.md R-EP-006): the paths relative to the root of a
// host that the main installation's host_roots binds to one repository, which a request on such a host reaches with the
// repository fixed when the repository is of this format. A format that declares [Facts.RegistryRoot] (formats/oci.md R-OCI-029)
// or [Facts.BoundRegistry] (R-EP-022) has "/v2/", derived; then come the [Facts.BoundPaths] the format declares (Q-EP-101,
// Q-BAS-562). The handshake's format table carries them to every Bastion (bastion.md R-BAS-057).
func (f Facts) BoundPrefixes() []string {
	var out []string
	if f.RegistryRoot || f.BoundRegistry {
		out = append(out, "/v2/")
	}
	return append(out, f.BoundPaths...)
}

// checkBoundPaths applies the rules of [Facts.BoundPaths] and [Facts.BoundRegistry] that need no other format: a bound path lies
// below [WellKnownPrefix], of literal segments of unreserved characters, no dot segment, no trailing slash, each once, and none on
// the format of the registry root; the registry root's format declares no BoundRegistry, its "/v2/" is its own everywhere (Q-EP-108).
func checkBoundPaths(f Facts) error {
	if f.BoundRegistry && f.RegistryRoot {
		return fmt.Errorf("%q declares the registry root and BoundRegistry; /v2/ is its own on every host (Q-EP-108)", f.ID)
	}
	if len(f.BoundPaths) > 0 && f.RegistryRoot {
		return fmt.Errorf("%q declares the registry root and bound paths; its bound prefix /v2/ is derived and it declares none (Q-EP-101)", f.ID)
	}
	seen := map[string]bool{}
	for _, p := range f.BoundPaths {
		switch {
		case !validBoundPath(p):
			return fmt.Errorf("%q declares the bound path %q; a bound path is a literal path below %s of letters, digits, '-', '.', '_' and '~', without a dot segment or a trailing slash (R-EP-006)", f.ID, p, WellKnownPrefix)
		case seen[p]:
			return fmt.Errorf("%q declares the bound path %q twice", f.ID, p)
		}
		seen[p] = true
	}
	return nil
}

// validBoundPath reports whether p is a literal path below [WellKnownPrefix]: one or more segments of the unreserved characters
// of RFC 3986, none of them "." or "..". A trailing slash would make it a subtree in a ServeMux, a "{" a wildcard and a "%" an
// escape ServeMux undoes, so none is allowed.
func validBoundPath(p string) bool {
	rest, ok := strings.CutPrefix(p, WellKnownPrefix)
	if !ok || rest == "" {
		return false
	}
	for _, seg := range strings.Split(rest, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		for i := range len(seg) {
			c := seg[i]
			switch {
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '.', c == '_', c == '~':
			default:
				return false
			}
		}
	}
	return true
}
