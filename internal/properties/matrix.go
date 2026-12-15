package properties

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// CutMatrix splits the escaped repository-key segment of a deploy's address into the key and its matrix parameters (R-STOR-009):
// `generic-local;build.number=17;targets=linux,darwin` is the key `generic-local` with two properties. The key ends at the first `;`,
// which no repository key holds (R-ARCH-005), so a file name with `;` is never read as parameters: only this segment is. Each
// parameter is `key=value`; a value list separated by `,` and a key named again both give several values; keys and values are
// percent-decoded once, after the split, so `%2C` is a comma inside a value. A segment without `;` has no properties: nil. A
// parameter without `=`, an empty one, a percent-encoding that does not decode, and a key or a value against the rules of
// R-STOR-020 are a 400 malformed_request that names it.
func CutMatrix(segment string) (key string, set Set, err error) {
	key, params, found := strings.Cut(segment, ";")
	if !found {
		return segment, nil, nil
	}
	bad := func(why string) error {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The matrix parameters after the repository key are not properties: "+why+".")
	}
	set = Set{}
	for _, param := range strings.Split(params, ";") {
		if param == "" {
			return "", nil, bad("a parameter is empty (two ; in a row, or a ; at the end)")
		}
		rawKey, rawValues, ok := strings.Cut(param, "=")
		if !ok {
			return "", nil, bad(fmt.Sprintf("%q has no value (a property is key=value)", param))
		}
		k, err := url.PathUnescape(rawKey)
		if err != nil {
			return "", nil, bad(fmt.Sprintf("the key %q is not percent-encoded correctly", rawKey))
		}
		if why := CheckKey(k); why != "" {
			return "", nil, bad(fmt.Sprintf("the key %q %s", k, why))
		}
		for _, rawValue := range strings.Split(rawValues, ",") {
			v, err := url.PathUnescape(rawValue)
			if err != nil {
				return "", nil, bad(fmt.Sprintf("a value of %q is not percent-encoded correctly", k))
			}
			if why := CheckValue(v); why != "" {
				return "", nil, bad(fmt.Sprintf("a value of %q %s", k, why))
			}
			set.add(k, v)
		}
	}
	return key, set, nil
}

// CutPathMatrix removes the matrix parameters from segment n of an escaped path, counted from 0 after the leading "/", and returns
// them (CutMatrix): segment 2 of "/files/web/generic-local;build.number=17/a/b.bin" gives "/files/web/generic-local/a/b.bin" with one
// property, as segment 3 of "/api/maven/web/maven-local;build.number=17/…" does. A path with fewer segments, or whose segment has no
// ";", is returned as it is with nil. The path is returned without the parameters also with the error of malformed ones, so a request
// that ignores them can still be served by its address.
func CutPathMatrix(escaped string, n int) (string, Set, error) {
	parts := strings.SplitN(escaped, "/", n+3)
	if len(parts) < n+2 || !strings.Contains(parts[n+1], ";") {
		return escaped, nil, nil
	}
	_, set, err := CutMatrix(parts[n+1])
	parts[n+1], _, _ = strings.Cut(parts[n+1], ";") // the key, also when the parameters are malformed
	return strings.Join(parts, "/"), set, err
}

// Merge returns the properties of a deploy from its header and its matrix parameters: a key both name takes the values of both.
func Merge(a, b Set) Set {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	out := Set{}
	for _, s := range []Set{a, b} {
		for k, vs := range s {
			for _, v := range vs {
				out.add(k, v)
			}
		}
	}
	return out
}

// CheckReserved refuses a set that names a key below a reserved namespace, the first such key in byte order.
func (s Set) CheckReserved(reserved Reserved) error {
	return Change{Set: s}.CheckReserved(reserved)
}
