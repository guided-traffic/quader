package remote

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/nuget/registration"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Version is a version of a remote registration, ready for the renderer of the registration
// documents: the row the renderer reads, and the members of the upstream's catalog entry that
// quader does not compute and passes through (R-NUGET-015).
type Version struct {
	Row    rows.RegistrationVersion
	Extras registration.Passthrough
}

// metadata is nuget_version.metadata as the registration documents read it (rows.Metadata
// names the keys), built from an upstream catalog entry. It differs from rows.Metadata in one
// thing: a requireLicenseAcceptance of false that the upstream states is kept.
type metadata struct {
	Title                    string      `json:"title,omitempty"`
	Summary                  string      `json:"summary,omitempty"`
	Description              string      `json:"description,omitempty"`
	Language                 string      `json:"language,omitempty"`
	Authors                  string      `json:"authors,omitempty"`
	Tags                     []string    `json:"tags,omitempty"`
	ProjectURL               string      `json:"projectUrl,omitempty"`
	IconURL                  string      `json:"iconUrl,omitempty"`
	LicenseURL               string      `json:"licenseUrl,omitempty"`
	License                  *rowLicense `json:"license,omitempty"`
	RequireLicenseAcceptance *bool       `json:"requireLicenseAcceptance,omitempty"`
	MinClientVersion         string      `json:"minClientVersion,omitempty"`
	DependencyGroups         []depGroup  `json:"dependencyGroups,omitempty"`
}

type rowLicense struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type depGroup struct {
	TargetFramework string `json:"targetFramework,omitempty"`
	Dependencies    []dep  `json:"dependencies,omitempty"`
}

type dep struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
}

// computed are the members of a catalog entry that the renderer writes itself or that quader
// does not show: they are never passed through, in whatever letter case the upstream writes
// their names, since a client that reads names without regard to case takes the later of two.
// readmeUrl is left out by R-NUGET-009 (README access is R-NUGET-024's).
func computed(k string) bool {
	switch strings.ToLower(k) {
	case "@id", "id", "version", "listed", "published", "packagecontent", "authors", "description", "iconurl", "language", "licenseexpression", "licenseurl", "minclientversion", "projecturl", "requirelicenseacceptance", "summary", "tags", "title", "dependencygroups", "deprecation", "vulnerabilities", "readmeurl":
		return true
	}
	return false
}

// Convert turns a leaf into a version: its identity by the rules of R-NUGET-003, the metadata
// the documents render, the SemVer 2.0.0 flag over the version and the bounds of its dependency
// ranges (R-NUGET-004), and the members to pass through. ok is false for a leaf that names no
// version quader can parse: it is left out of every document, as the client would skip it.
// lowerID is the ID of the request, the fallback of an entry that declares none.
func Convert(l Leaf, lowerID string) (v Version, ok bool) {
	e := Members(l.Entry)
	ver, err := version.Parse(stringOf(e["version"]))
	if err != nil {
		return Version{}, false
	}
	declared := stringOf(e["id"])
	if declared == "" {
		declared = lowerID
	}
	listed := true
	if raw, has := e["listed"]; has {
		var b bool
		if json.Unmarshal(raw, &b) == nil {
			listed = b
		}
	}
	m := metadata{
		Title: stringOf(e["title"]), Summary: stringOf(e["summary"]), Description: stringOf(e["description"]),
		Language: stringOf(e["language"]), Authors: authors(e["authors"]), Tags: tags(e["tags"]),
		ProjectURL: stringOf(e["projectUrl"]), IconURL: stringOf(e["iconUrl"]), LicenseURL: stringOf(e["licenseUrl"]),
		MinClientVersion: stringOf(e["minClientVersion"]),
	}
	if expr := stringOf(e["licenseExpression"]); expr != "" {
		m.License = &rowLicense{Type: "expression", Value: expr}
	}
	if raw, has := e["requireLicenseAcceptance"]; has {
		var b bool
		if json.Unmarshal(raw, &b) == nil {
			m.RequireLicenseAcceptance = &b
		}
	}
	var ranges []string
	m.DependencyGroups, ranges = dependencies(e["dependencyGroups"])
	semver2 := version.PackageIsSemver2(ver, ranges...)
	meta, err := json.Marshal(m)
	if err != nil { // strings and lists of strings only
		return Version{}, false
	}
	return Version{
		Row: rows.RegistrationVersion{
			VersionEntry: rows.VersionEntry{
				LowerVersion: ver.URLForm(), FullVersion: ver.FullNormalized(), DeclaredID: declared,
				Listed: listed, IsPrerelease: ver.IsPrerelease(), IsSemver2: semver2, PublishedAt: published(e["published"]),
			},
			PackageTypes: []string{"dependency"}, Metadata: meta,
		},
		Extras: registration.Passthrough{
			Deprecation: Deprecation(e["deprecation"]), Vulnerabilities: Vulnerabilities(e["vulnerabilities"]), Other: unknown(e),
		},
	}, true
}

// authors reads the authors member: a string, or a list the registration of older feeds used.
func authors(raw json.RawMessage) string {
	if s := stringOf(raw); s != "" {
		return s
	}
	var l []string
	if json.Unmarshal(raw, &l) == nil {
		return strings.Join(l, ", ")
	}
	return ""
}

// tags reads the tags member: a list of strings, or one string separated by white space.
func tags(raw json.RawMessage) []string {
	var l []string
	if json.Unmarshal(raw, &l) == nil {
		return l
	}
	return strings.Fields(stringOf(raw))
}

// dependencies reads the dependency groups and returns them with the range of every dependency,
// which the SemVer 2.0.0 classification of the version reads (version.PackageIsSemver2).
func dependencies(raw json.RawMessage) ([]depGroup, []string) {
	var groups []struct {
		TargetFramework string `json:"targetFramework"`
		Dependencies    []struct {
			ID    string `json:"id"`
			Range string `json:"range"`
		} `json:"dependencies"`
	}
	if json.Unmarshal(raw, &groups) != nil {
		return nil, nil
	}
	out := make([]depGroup, 0, len(groups))
	var ranges []string
	for _, g := range groups {
		dg := depGroup{TargetFramework: g.TargetFramework}
		for _, d := range g.Dependencies {
			if d.ID == "" {
				continue
			}
			dg.Dependencies = append(dg.Dependencies, dep{ID: d.ID, Version: d.Range})
			ranges = append(ranges, d.Range)
		}
		out = append(out, dg)
	}
	return out, ranges
}

// published reads the instant of a leaf; the zero time for a missing or unreadable one.
func published(raw json.RawMessage) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999Z07:00", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, stringOf(raw)); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// compact returns the member without insignificant white space, nil when it is absent or null.
func compact(raw json.RawMessage) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return nil
	}
	return b.Bytes()
}

// unknown returns the members of the catalog entry that no rule of quader names, in key order
// (R-NUGET-015: unknown properties are kept). A member that holds an address is dropped: the
// documents carry no address of the upstream except the web links of people (projectUrl,
// licenseUrl, iconUrl), and an unknown member could point anywhere, including to a resource of
// the upstream quader has replaced (Q-NUGET-52).
func unknown(e map[string]json.RawMessage) []registration.Member {
	keys := make([]string, 0, len(e))
	for k := range e {
		if !computed(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var out []registration.Member
	for _, k := range keys {
		raw := compact(e[k])
		if raw == nil || holdsAddress(raw) {
			continue
		}
		out = append(out, registration.Member{Key: k, Value: raw})
	}
	return out
}

// holdsAddress reports whether a JSON value contains a string that starts like an address
// (looksLikeAddress), at any depth.
func holdsAddress(raw []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		t, err := dec.Token()
		if err != nil {
			return false
		}
		if s, ok := t.(string); ok && looksLikeAddress(s) {
			return true
		}
	}
}

// Merge returns the versions of leaves ascending by precedence. A version that two leaves name
// is listed once, by the first leaf (an index and a page can both name it while the upstream
// moves a version between pages).
func Merge(leaves []Leaf, lowerID string, m *workmem.Meter) ([]Version, error) {
	c := NewCollector(lowerID, m)
	if err := c.Add(leaves); err != nil {
		return nil, err
	}
	return c.Versions(), nil
}

// Converter converts leaves one at a time and charges what that takes: a catalog entry is taken apart
// into its members for as long as it is converted, so the largest one is what the work holds.
type Converter struct {
	lowerID string
	m       *workmem.Meter
	largest int64
}

// NewConverter returns a converter for the leaves of the ID lowerID, whose work m charges.
func NewConverter(lowerID string, m *workmem.Meter) *Converter {
	return &Converter{lowerID: lowerID, m: m}
}

// Convert is the function Convert with its work charged; its error is the memory guard's refusal or
// the end of the request.
func (c *Converter) Convert(l Leaf) (v Version, ok bool, err error) {
	n := int64(len(l.Entry)) + valueBytes*int64(bytes.Count(l.Entry, []byte{','})+1)
	if err := c.m.Add(n - c.largest); err != nil {
		return Version{}, false, err
	}
	c.largest = max(c.largest, n)
	v, ok = Convert(l, c.lowerID)
	return v, ok, nil
}

// size is what a converted version holds.
func (v Version) size() int64 {
	n := versionBytes + len(v.Row.Metadata) + len(v.Extras.Deprecation) + len(v.Extras.Vulnerabilities)
	for _, m := range v.Extras.Other {
		n += entryBytes + len(m.Key) + len(m.Value)
	}
	return int64(n)
}

// Collector converts the leaves of a registration to versions as they are read, page by page, so
// that the leaves of a page are not held once they are converted (Q-NUGET-83). A version that two
// leaves name is listed once, by the first leaf added.
type Collector struct {
	conv *Converter
	seen map[string]bool
	out  []collected
}

type collected struct {
	v      Version
	parsed version.Version
}

// NewCollector returns a collector for the leaves of the ID lowerID, whose versions m charges.
func NewCollector(lowerID string, m *workmem.Meter) *Collector {
	return &Collector{conv: NewConverter(lowerID, m), seen: map[string]bool{}}
}

// Add converts leaves; a leaf without a version quader can parse is left out (Convert). Its error is
// the Converter's.
func (c *Collector) Add(leaves []Leaf) error {
	for _, l := range leaves {
		v, ok, err := c.conv.Convert(l)
		if err != nil {
			return err
		}
		if !ok || c.seen[v.Row.LowerVersion] {
			continue
		}
		parsed, err := version.Parse(v.Row.LowerVersion)
		if err != nil { // cannot happen: Convert parsed it
			continue
		}
		if err := c.conv.m.Add(v.size()); err != nil {
			return err
		}
		c.seen[v.Row.LowerVersion] = true
		c.out = append(c.out, collected{v: v, parsed: parsed})
	}
	return nil
}

// Versions returns the versions added, ascending by precedence.
func (c *Collector) Versions() []Version {
	sort.SliceStable(c.out, func(i, j int) bool { return version.Compare(c.out[i].parsed, c.out[j].parsed) < 0 })
	out := make([]Version, len(c.out))
	for i, x := range c.out {
		out[i] = x.v
	}
	return out
}
