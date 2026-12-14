// Package pom reads what Quader takes from a POM (formats/maven.md R-MVN-007): the coordinates with the parent's, the packaging, the
// name, description, URL, licenses, SCM, dependencies with their scope and optional flag, the relocation, and the POM's own properties.
// It reads within untrusted's bounds of every XML document (no DTD and no entity, 64 levels, the document bound) and resolves `${…}`
// from the POM alone, within bounds of its own: a POM's parent is another file, which this package never fetches.
//
// It is a leaf: it imports the format's layout leaf, the untrusted readers and the standard library only.
package pom

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Bounds of Resolve: a `${…}` reference counts as a step, and the steps of one string, the nesting of a property in another and the
// length of the result are bounded, so a POM of properties that double each other (a billion laughs of `${…}`) ends early.
const (
	MaxSteps         = 1000
	MaxDepth         = 32
	MaxResolvedBytes = 4096
)

// ErrInvalid is under every error of a POM Quader cannot read: not XML of a project, a declaration or a nesting untrusted's reader
// refuses (its error is in the chain too), an element of the identity given twice, missing coordinates, or a `${…}` that the POM alone
// does not resolve.
var ErrInvalid = errors.New("not a readable POM")

// Project is what is read of a POM. Its strings are trimmed, as Maven's reader trims them, and not resolved: Resolve and Coordinates
// apply the POM's properties.
type Project struct {
	GroupID, ArtifactID, Version, Packaging string
	Parent                                  *Parent
	Name, Description, URL                  string
	Licenses                                []License
	SCM                                     *SCM
	Dependencies                            []Dependency
	// Relocation is `distributionManagement/relocation`: the coordinates the artifact moved to.
	Relocation *Relocation
	// Properties are the POM's own `<properties>`, a later one of a name over an earlier.
	Properties map[string]string
}

// Parent is the POM's `<parent>`.
type Parent struct {
	GroupID, ArtifactID, Version string
}

// License is a `<license>`.
type License struct {
	Name, URL string
}

// SCM is `<scm>`.
type SCM struct {
	Connection, DeveloperConnection, URL, Tag string
}

// Dependency is a `<dependency>` of `<dependencies>`; its version may be a range in Maven's syntax.
type Dependency struct {
	GroupID, ArtifactID, Version, Type, Classifier, Scope string
	Optional                                              bool
}

// Relocation is `<relocation>`.
type Relocation struct {
	GroupID, ArtifactID, Version, Message string
}

// The raw shape; an element of the identity is a slice, so that one given twice is seen and refused rather than read as the last.
type rawProject struct {
	XMLName    xml.Name       `xml:"project"`
	GroupID    []string       `xml:"groupId"`
	ArtifactID []string       `xml:"artifactId"`
	Version    []string       `xml:"version"`
	Packaging  []string       `xml:"packaging"`
	Parent     []rawParent    `xml:"parent"`
	Name       string         `xml:"name"`
	Desc       string         `xml:"description"`
	URL        string         `xml:"url"`
	Licenses   []rawLicense   `xml:"licenses>license"`
	SCM        *rawSCM        `xml:"scm"`
	Deps       []rawDep       `xml:"dependencies>dependency"`
	Relocation *rawRelocation `xml:"distributionManagement>relocation"`
	Properties struct {
		Entries []struct {
			XMLName xml.Name
			Value   string `xml:",chardata"`
		} `xml:",any"`
	} `xml:"properties"`
}

type rawParent struct {
	GroupID    []string `xml:"groupId"`
	ArtifactID []string `xml:"artifactId"`
	Version    []string `xml:"version"`
}

type rawLicense struct {
	Name string `xml:"name"`
	URL  string `xml:"url"`
}

type rawRelocation struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
	Message    string `xml:"message"`
}

type rawSCM struct {
	Connection          string `xml:"connection"`
	DeveloperConnection string `xml:"developerConnection"`
	URL                 string `xml:"url"`
	Tag                 string `xml:"tag"`
}

type rawDep struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
	Type       string `xml:"type"`
	Classifier string `xml:"classifier"`
	Scope      string `xml:"scope"`
	Optional   string `xml:"optional"`
}

// Read reads a POM from r within l: at most l's document bound (1 MiB by default) and untrusted's rules of an XML document. A POM
// declared ISO-8859-1 or US-ASCII is read as such (Q-MVN-26); any other encoding than UTF-8 is refused.
func Read(r io.Reader, l untrusted.Limits) (*Project, error) {
	data, err := untrusted.ReadAll(r, untrusted.DefaultLimits().Tighten(l).Bound())
	if err != nil {
		return nil, invalid(err)
	}
	if data, err = toUTF8(data); err != nil {
		return nil, err
	}
	var raw rawProject
	if err := untrusted.UnmarshalXML(data, l, &raw); err != nil {
		return nil, invalid(err)
	}
	return raw.project()
}

func invalid(err error) error { return fmt.Errorf("%w: %w", ErrInvalid, err) }

func (raw *rawProject) project() (*Project, error) {
	p := &Project{
		Name: trim(raw.Name), Description: trim(raw.Desc), URL: trim(raw.URL), Properties: map[string]string{},
	}
	var err error
	one := func(name string, vs []string) string {
		if len(vs) > 1 && err == nil {
			err = fmt.Errorf("%w: <%s> is given %d times", ErrInvalid, name, len(vs))
		}
		if len(vs) == 0 {
			return ""
		}
		return trim(vs[0])
	}
	p.GroupID, p.ArtifactID = one("groupId", raw.GroupID), one("artifactId", raw.ArtifactID)
	p.Version, p.Packaging = one("version", raw.Version), one("packaging", raw.Packaging)
	switch len(raw.Parent) {
	case 0:
	case 1:
		rp := raw.Parent[0]
		p.Parent = &Parent{one("parent/groupId", rp.GroupID), one("parent/artifactId", rp.ArtifactID), one("parent/version", rp.Version)}
	default:
		return nil, fmt.Errorf("%w: <parent> is given %d times", ErrInvalid, len(raw.Parent))
	}
	if err != nil {
		return nil, err
	}
	for _, l := range raw.Licenses {
		p.Licenses = append(p.Licenses, License{Name: trim(l.Name), URL: trim(l.URL)})
	}
	if s := raw.SCM; s != nil {
		p.SCM = &SCM{trim(s.Connection), trim(s.DeveloperConnection), trim(s.URL), trim(s.Tag)}
	}
	if r := raw.Relocation; r != nil {
		p.Relocation = &Relocation{trim(r.GroupID), trim(r.ArtifactID), trim(r.Version), trim(r.Message)}
	}
	for _, d := range raw.Deps {
		p.Dependencies = append(p.Dependencies, Dependency{
			GroupID: trim(d.GroupID), ArtifactID: trim(d.ArtifactID), Version: trim(d.Version), Type: trim(d.Type),
			Classifier: trim(d.Classifier), Scope: trim(d.Scope), Optional: trim(d.Optional) == "true",
		})
	}
	for _, e := range raw.Properties.Entries {
		p.Properties[e.XMLName.Local] = trim(e.Value)
	}
	return p, nil
}

// trim is Java's String.trim, which Maven's reader applies: every character up to U+0020 at both ends.
func trim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// Coordinates are the POM's coordinates as Maven reads them (Q-MVN-8): the group ID and the version its own, else its parent's, each
// resolved with Resolve. A POM without an artifact ID, or without a group ID or a version of its own or its parent's, answers ErrInvalid.
func (p *Project) Coordinates() (layout.Coordinates, error) {
	g, v := p.effective()
	var c layout.Coordinates
	for _, f := range []struct {
		name, raw string
		to        *string
	}{{"groupId", g, &c.GroupID}, {"artifactId", p.ArtifactID, &c.ArtifactID}, {"version", v, &c.Version}} {
		if f.raw == "" {
			return layout.Coordinates{}, fmt.Errorf("%w: the POM names no %s, nor does its parent", ErrInvalid, f.name)
		}
		s, err := p.Resolve(f.raw)
		if err != nil {
			return layout.Coordinates{}, err
		}
		*f.to = s
	}
	return c, nil
}

// effective is the group ID and version with the parent's applied, unresolved.
func (p *Project) effective() (string, string) {
	g, v := p.GroupID, p.Version
	if p.Parent != nil {
		g, v = or(g, p.Parent.GroupID), or(v, p.Parent.Version)
	}
	return g, v
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Resolve replaces every `${name}` in s as Maven's model interpolation does from the POM alone: `project.groupId`, `project.artifactId`,
// `project.version` (the parent's applied), `project.parent.groupId`, `project.parent.artifactId` and `project.parent.version`, each
// also as `pom.…`, then the POM's own properties; a value is resolved in turn. A `${` without its `}` is text. A name it cannot resolve,
// a cycle, or a bound crossed (MaxSteps, MaxDepth, MaxResolvedBytes) answers ErrInvalid.
func (p *Project) Resolve(s string) (string, error) {
	r := resolver{p: p, active: map[string]bool{}}
	if err := r.expand(s, 0); err != nil {
		return "", err
	}
	return r.out.String(), nil
}

type resolver struct {
	p      *Project
	out    strings.Builder
	steps  int
	active map[string]bool
}

func (r *resolver) expand(s string, depth int) error {
	for {
		i := strings.Index(s, "${")
		j := -1
		if i >= 0 {
			j = strings.IndexByte(s[i+2:], '}')
		}
		if j < 0 {
			return r.write(s)
		}
		if err := r.write(s[:i]); err != nil {
			return err
		}
		name := s[i+2 : i+2+j]
		s = s[i+3+j:]
		r.steps++
		switch value, ok := r.lookup(name); {
		case r.steps > MaxSteps || depth >= MaxDepth:
			return fmt.Errorf("%w: resolving ${%s} takes more than %d steps or %d levels", ErrInvalid, name, MaxSteps, MaxDepth)
		case !ok:
			return fmt.Errorf("%w: ${%s} is not resolved by the POM alone", ErrInvalid, name)
		case r.active[name]:
			return fmt.Errorf("%w: ${%s} refers to itself", ErrInvalid, name)
		default:
			r.active[name] = true
			if err := r.expand(value, depth+1); err != nil {
				return err
			}
			delete(r.active, name)
		}
	}
}

func (r *resolver) write(s string) error {
	if r.out.Len()+len(s) > MaxResolvedBytes {
		return fmt.Errorf("%w: a resolved value is longer than %d bytes", ErrInvalid, MaxResolvedBytes)
	}
	r.out.WriteString(s)
	return nil
}

func (r *resolver) lookup(name string) (string, bool) {
	p := r.p
	if rest, ok := strings.CutPrefix(name, "pom."); ok {
		name = "project." + rest
	}
	g, v := p.effective()
	var parent Parent
	if p.Parent != nil {
		parent = *p.Parent
	}
	builtin := map[string]string{
		"project.groupId": g, "project.artifactId": p.ArtifactID, "project.version": v,
		"project.parent.groupId": parent.GroupID, "project.parent.artifactId": parent.ArtifactID, "project.parent.version": parent.Version,
	}
	if value := builtin[name]; value != "" {
		return value, true
	}
	value, ok := p.Properties[name]
	return value, ok
}

// xmlDecl is the XML declaration at the start of a document, after a byte-order mark; its encoding is the first group.
var xmlDecl = regexp.MustCompile(`^(?:\xef\xbb\xbf)?<\?xml[^>]*?encoding\s*=\s*["']([^"']*)["']`)

// toUTF8 reads a POM declared ISO-8859-1 as the same characters in UTF-8, and one declared US-ASCII, whose bytes are UTF-8 already, as
// UTF-8; it names UTF-8 in the declaration so that untrusted's reader takes it (Q-MVN-26). Another encoding is left to that reader.
func toUTF8(data []byte) ([]byte, error) {
	m := xmlDecl.FindSubmatchIndex(data)
	if m == nil {
		return data, nil
	}
	enc := strings.ToLower(string(data[m[2]:m[3]]))
	switch enc {
	case "iso-8859-1", "iso8859-1", "iso_8859-1", "iso8859_1", "latin1", "l1":
		out := make([]byte, 0, len(data)+len(data)/8)
		out = append(out, data[:m[2]]...)
		out = append(out, "UTF-8"...)
		for _, b := range data[m[3]:] {
			out = utf8.AppendRune(out, rune(b))
		}
		return out, nil
	case "us-ascii", "ascii":
		for _, b := range data {
			if b >= utf8.RuneSelf {
				return nil, fmt.Errorf("%w: a POM declared US-ASCII holds a byte above 0x7F", ErrInvalid)
			}
		}
		return bytes.Join([][]byte{data[:m[2]], []byte("UTF-8"), data[m[3]:]}, nil), nil
	}
	return data, nil
}
