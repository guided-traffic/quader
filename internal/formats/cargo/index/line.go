package index

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxLineBytes bounds one line read back: a line holds the publish's dependencies and features, never its README.
const MaxLineBytes = MaxJSONBytes

// PubtimeLayout is the Book's form of pubtime: UTC, seconds, no fraction.
const PubtimeLayout = "2006-01-02T15:04:05Z"

// Line is one line of a crate's index file, the Book's Index Format ("JSON schema"), in the Book's order of fields. A line Quader
// writes sets neither V nor Features2: a registry other than crates.io keeps the extended feature syntax in Features (R-CARGO-006); a
// line read from an upstream may carry both.
type Line struct {
	Name        string              `json:"name"`
	Vers        string              `json:"vers"`
	Deps        []LineDependency    `json:"deps"`
	Cksum       string              `json:"cksum"`
	Features    map[string][]string `json:"features"`
	Yanked      bool                `json:"yanked"`
	Links       string              `json:"links,omitempty"`
	V           int                 `json:"v,omitempty"`
	Features2   map[string][]string `json:"features2,omitempty"`
	RustVersion string              `json:"rust_version,omitempty"`
	Pubtime     string              `json:"pubtime,omitempty"`
}

// LineDependency is a dependency of a line. Name is the key in Cargo.toml and Package the package's name when the two differ; an
// empty Registry is the registry the line was read from.
type LineDependency struct {
	Name            string   `json:"name"`
	Req             string   `json:"req"`
	Features        []string `json:"features"`
	Optional        bool     `json:"optional"`
	DefaultFeatures bool     `json:"default_features"`
	Target          *string  `json:"target"`
	Kind            string   `json:"kind"`
	Registry        string   `json:"registry,omitempty"`
	Package         string   `json:"package,omitempty"`
}

// Line translates a checked publish into its index line as the Book maps the one onto the other (R-CARGO-010): vers as sent; each
// dependency's version_req as req; a renamed one's explicit_name_in_toml as name and its name as package; registry as sent, except an
// index URL of the repository itself, which becomes none (own decides it from [BareIndexURL]; nil knows none); features, links and
// rust_version as p holds them; cksum the SHA-256 of the .crate in lower-case hexadecimal, computed by the caller; pubtime the
// publish's time in UTC to the second; yanked false.
func (p Publish) Line(cksum string, pubtime time.Time, own func(indexURL string) bool) Line {
	l := Line{
		Name:     p.Name,
		Vers:     p.Vers,
		Deps:     make([]LineDependency, 0, len(p.Deps)),
		Cksum:    cksum,
		Features: p.Features,
		Pubtime:  pubtime.UTC().Format(PubtimeLayout),
	}
	if l.Features == nil {
		l.Features = map[string][]string{}
	}
	if p.Links != nil {
		l.Links = *p.Links
	}
	if p.RustVersion != nil {
		l.RustVersion = *p.RustVersion
	}
	for _, d := range p.Deps {
		ld := LineDependency{
			Name:            d.Name,
			Req:             d.VersionReq,
			Features:        d.Features,
			Optional:        d.Optional,
			DefaultFeatures: d.DefaultFeatures,
			Target:          d.Target,
			Kind:            d.Kind,
		}
		if ld.Features == nil {
			ld.Features = []string{}
		}
		if key := d.Key(); key != d.Name {
			ld.Name, ld.Package = key, d.Name
		}
		if d.Registry != nil && (own == nil || !own(BareIndexURL(*d.Registry))) {
			ld.Registry = *d.Registry
		}
		l.Deps = append(l.Deps, ld)
	}
	return l
}

// BareIndexURL is an index URL as two of them are compared: without "sparse+" and without a last "/".
func BareIndexURL(u string) string {
	return strings.TrimSuffix(strings.TrimPrefix(u, "sparse+"), "/")
}

// Encode is the line as an index file holds it: the JSON object without HTML escapes, then "\n".
func (l Line) Encode() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(l); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// ParseLine reads one line of an index file, with or without its "\n", within [MaxLineBytes] and R-ARCH-028's depth and value bounds.
// A bound crossed is untrusted's 413 and a line that does not read its 422; the caller maps both to its protocol. The line's members are
// read as Cargo reads them: by their exact names, a line that names one twice not at all, unknown ones passed (Q-CARGO-740).
func ParseLine(data []byte) (Line, error) {
	if int64(len(data)) > MaxLineBytes {
		return Line{}, untrusted.TooLarge(fmt.Sprintf("the line is larger than %d bytes", MaxLineBytes),
			errs.WithBound(errs.BoundUpstreamDocumentLineBytes, MaxLineBytes, int64(len(data))))
	}
	members, err := untrusted.JSONObject(bytes.TrimSuffix(data, []byte("\n")), untrusted.Limits{DocumentBytes: MaxLineBytes})
	if err != nil {
		return Line{}, err
	}
	var l Line
	for name, field := range map[string]any{
		"name": &l.Name, "vers": &l.Vers, "deps": &l.Deps, "cksum": &l.Cksum, "features": &l.Features, "yanked": &l.Yanked,
		"links": &l.Links, "v": &l.V, "features2": &l.Features2, "rust_version": &l.RustVersion, "pubtime": &l.Pubtime,
	} {
		if raw, ok := members[name]; ok {
			if err := json.Unmarshal(raw, field); err != nil {
				return Line{}, untrusted.Refused("the line's member "+name+" is of another type", errs.WithCause(err))
			}
		}
	}
	if l.Name == "" {
		return Line{}, untrusted.Refused("the line names no crate")
	}
	return l, nil
}

// Yanked is a stored line with its yanked set: the only field of a line that ever changes (R-CARGO-006). The line is written again with
// every member Quader writes, so one that another registry wrote can grow; past most bytes it is refused (R-CARGO-012).
func Yanked(stored []byte, yanked bool, most int) ([]byte, error) {
	l, err := ParseLine(stored)
	if err != nil {
		return nil, err
	}
	l.Yanked = yanked
	line, err := l.Encode()
	if err != nil {
		return nil, err
	}
	if len(line) > most {
		return nil, errs.E(errs.Conflict, errs.CodeConflict, fmt.Sprintf("The change is refused: the index line of %s %s with its new yank "+
			"would be %d bytes, more than %d. The version stays as it is.", l.Name, l.Vers, len(line), most))
	}
	return line, nil
}
