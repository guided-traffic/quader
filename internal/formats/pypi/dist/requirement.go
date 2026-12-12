package dist

import (
	"errors"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
)

// ErrInvalidRequirement is the error of a Requires-Dist value that is no PEP 508 dependency specification.
var ErrInvalidRequirement = errors.New("not a PEP 508 requirement")

// Requirement is one Requires-Dist line of a core metadata file read as PEP 508 writes it (formats/pypi.md R-PYPI-023):
//
//	name [extras] (specifiers | @ url) [; marker]
//
// `requests[socks] (>=2.8.1,<3) ; python_version >= "3.8"` is the project requests with the extra socks, the specifier set
// ">=2.8.1,<3" and the marker `python_version >= "3.8"`.
type Requirement struct {
	// Name is the project as written; names.Normalize gives the project it names.
	Name   string
	Extras []string
	// Specifier is the specifier set as written, without parentheses; "" for none or for a URL.
	Specifier string
	// URL is the address of a direct reference (`name @ url`), "" for none.
	URL string
	// Marker is the environment marker after ";", as written; "" for none. It is not evaluated.
	Marker string
}

// ParseRequirement reads a Requires-Dist value. The name must be a valid project name and the specifier set a PEP 440 one; the extras,
// the URL and the marker are kept as written. A value longer than MaxLineBytes is refused.
func ParseRequirement(s string) (Requirement, error) {
	if len(s) > MaxLineBytes {
		return Requirement{}, fmt.Errorf("%w: longer than %d bytes", ErrInvalidRequirement, MaxLineBytes)
	}
	rest := strings.TrimSpace(s)
	end := 0
	for end < len(rest) && nameByte(rest[end]) {
		end++
	}
	r := Requirement{Name: rest[:end]}
	if !names.Valid(r.Name) {
		return Requirement{}, fmt.Errorf("%w: %q names no project", ErrInvalidRequirement, s)
	}
	rest = strings.TrimSpace(rest[end:])
	if strings.HasPrefix(rest, "[") {
		closing := strings.IndexByte(rest, ']')
		if closing < 0 {
			return Requirement{}, fmt.Errorf("%w: %q leaves its extras open", ErrInvalidRequirement, s)
		}
		for e := range strings.SplitSeq(rest[1:closing], ",") {
			if e = strings.TrimSpace(e); e != "" {
				r.Extras = append(r.Extras, e)
			}
		}
		rest = strings.TrimSpace(rest[closing+1:])
	}
	if url, ok := strings.CutPrefix(rest, "@"); ok {
		// A URL may hold ";": PEP 508 ends it at white space, and the marker follows after it.
		url = strings.TrimSpace(url)
		if i := strings.IndexAny(url, " \t"); i >= 0 {
			marker, ok := strings.CutPrefix(strings.TrimSpace(url[i:]), ";")
			if !ok {
				return Requirement{}, fmt.Errorf("%w: %q has text after its URL", ErrInvalidRequirement, s)
			}
			url, r.Marker = url[:i], strings.TrimSpace(marker)
		}
		if url == "" {
			return Requirement{}, fmt.Errorf("%w: %q names no URL", ErrInvalidRequirement, s)
		}
		r.URL = url
		return r, nil
	}
	spec, marker, _ := strings.Cut(rest, ";")
	r.Marker = strings.TrimSpace(marker)
	spec = strings.TrimSpace(spec)
	if inner, ok := strings.CutPrefix(spec, "("); ok {
		if inner, ok = strings.CutSuffix(inner, ")"); !ok {
			return Requirement{}, fmt.Errorf("%w: %q leaves its parenthesis open", ErrInvalidRequirement, s)
		}
		spec = strings.TrimSpace(inner)
	}
	if _, err := pep440.ParseSpecifiers(spec); err != nil {
		return Requirement{}, fmt.Errorf("%w: %w", ErrInvalidRequirement, err)
	}
	r.Specifier = spec
	return r, nil
}

// nameByte reports whether c may stand in a project name.
func nameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}
