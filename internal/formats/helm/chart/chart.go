// Package chart is the `Chart.yaml` model of the Helm format (formats/helm.md R-HELM-005, Q-HELM-11): the text of a chart's `Chart.yaml`
// (and of its `requirements.yaml`, which Helm reads over it whatever the apiVersion) read with Helm's field names, Helm's reading of YAML
// and Helm's validation, within the bounds the spec names, so that a chart the format stores is one Helm's index lists and the index
// never differs from the archive.
//
//	Chart.yaml (≤ 128 KiB) ──┐
//	                         ├─▶ decode (decode.go: YAML 1.1 scalars as Helm reads them) ─▶ validate ─▶ *Metadata
//	requirements.yaml (≤ 64 KiB) ──┘
//
// Reading the files out of an archive is the shared reader of chart archives' (internal/formats/chartarchive), whose bounds of the two
// texts this package applies too. It imports the standard library, the YAML module, that reader and the format's names and version
// leaves only.
package chart

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The bounds of R-HELM-005: the two texts, those of the reader of chart archives, and the lists of R-OCI-042. A chart beyond a bound
// is refused, never cut.
const (
	MaxChartYAML        = chartarchive.MaxChartYAML
	MaxRequirementsYAML = chartarchive.MaxRequirementsYAML
	MaxKeywords         = 64
	MaxSources          = 32
	MaxMaintainers      = 64
	MaxDependencies     = 128
	MaxAnnotations      = 128
)

// The two chart API versions Helm's chart repositories carry. A `Chart.yaml` without one is v1, as Helm's loader reads it.
const (
	APIVersionV1 = "v1"
	APIVersionV2 = "v2"
)

// ErrInvalid is the error every refused chart wraps; the *Error names the file and the field.
var ErrInvalid = errors.New("invalid chart")

// Error is a refused `Chart.yaml` or `requirements.yaml`: the file, the field (`version`, `dependencies[2].alias`, "" for the whole
// text) and what is wrong, the detail of the `400` that names the field.
type Error struct {
	File   string
	Field  string
	Detail string
}

func (e *Error) Error() string {
	if e.Field == "" {
		return e.File + ": " + e.Detail
	}
	return e.File + ": " + e.Field + ": " + e.Detail
}

// Is makes every *Error an ErrInvalid.
func (e *Error) Is(target error) bool { return target == ErrInvalid }

// Metadata is what Helm reads of `Chart.yaml`, the fields of Helm's `chart.Metadata` but the deprecated `engine`. Strings are as Helm's
// validation leaves them: white space made a space, characters that do not print removed, and annotations as written. Its JSON, in Helm's
// field names, is what a store keeps of a version (R-HELM-005).
type Metadata struct {
	APIVersion   string            `json:"apiVersion,omitempty"`
	Name         string            `json:"name,omitempty"`
	Version      string            `json:"version,omitempty"`
	AppVersion   string            `json:"appVersion,omitempty"`
	Description  string            `json:"description,omitempty"`
	Type         string            `json:"type,omitempty"`
	KubeVersion  string            `json:"kubeVersion,omitempty"`
	Home         string            `json:"home,omitempty"`
	Icon         string            `json:"icon,omitempty"`
	Condition    string            `json:"condition,omitempty"`
	Tags         string            `json:"tags,omitempty"`
	Sources      []string          `json:"sources,omitempty"`
	Keywords     []string          `json:"keywords,omitempty"`
	Maintainers  []Maintainer      `json:"maintainers,omitempty"`
	Dependencies []Dependency      `json:"dependencies,omitempty"`
	Annotations  map[string]string `json:"annotations,omitempty"`
	Deprecated   bool              `json:"deprecated,omitempty"`
}

// Maintainer is one entry of `maintainers`.
type Maintainer struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

// Dependency is one entry of `dependencies` with the fields an index entry keeps; `enabled` and `import-values` are read as Helm reads
// them and not kept.
type Dependency struct {
	Name       string   `json:"name"`
	Version    string   `json:"version,omitempty"`
	Repository string   `json:"repository"`
	Condition  string   `json:"condition,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Alias      string   `json:"alias,omitempty"`
}

// Parse reads the text of a `Chart.yaml`: Load without a `requirements.yaml`.
func Parse(chartYAML []byte) (*Metadata, error) { return Load(chartYAML, nil) }

// Load reads a `Chart.yaml` and, when given, a `requirements.yaml` over it, as Helm's loader does whatever the apiVersion (its fields
// replace those of `Chart.yaml` it names, its dependencies among them), and validates the result as Helm's chart validation does, with the stricter
// name rule and the bounds of R-HELM-005.
func Load(chartYAML, requirementsYAML []byte) (*Metadata, error) {
	m := &Metadata{}
	if err := decodeFile(fileChart, chartYAML, MaxChartYAML, m); err != nil {
		return nil, err
	}
	if m.APIVersion == "" {
		m.APIVersion = APIVersionV1
	}
	if requirementsYAML != nil {
		if err := decodeFile(fileRequirements, requirementsYAML, MaxRequirementsYAML, m); err != nil {
			return nil, err
		}
	}
	if err := m.validate(); err != nil {
		return nil, err
	}
	return m, nil
}

// ArchiveName is the file name `helm package` writes for a chart version: `<name>-<version>.tgz`, the version as written.
func ArchiveName(name, version string) string { return name + "-" + version + ".tgz" }

// CheckFileName reports whether an upload's file name is the archive name of its `Chart.yaml` (R-HELM-005); the error names the name it
// should have.
func (m *Metadata) CheckFileName(filename string) error {
	if want := ArchiveName(m.Name, m.Version); filename != want {
		return &Error{File: fileChart, Field: "name and version", Detail: fmt.Sprintf("the archive %q is named %q by its Chart.yaml", filename, want)}
	}
	return nil
}

const (
	fileChart        = "Chart.yaml"
	fileRequirements = "requirements.yaml"
)

// aliasName is the alias rule of Helm's `aliasNameFormat`.
var aliasName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func invalid(field, format string, args ...any) error {
	return &Error{File: fileChart, Field: field, Detail: fmt.Sprintf(format, args...)}
}

// validate is Helm's `Metadata.Validate` with Helm 4's loader's check of the API version, the name rule of R-HELM-003 for Helm's weaker
// one, the version's length of R-HELM-004, and the bounds; a duplicate dependency, which Helm's index loader lets pass, is refused as
// Helm's chart loader refuses it.
func (m *Metadata) validate() error {
	m.sanitize()
	if m.APIVersion != APIVersionV1 && m.APIVersion != APIVersionV2 {
		return invalid("apiVersion", "%q is not a chart API version of a chart repository (v1 or v2)", m.APIVersion)
	}
	if m.Name == "" {
		return invalid("name", "is required")
	}
	if err := names.Check(m.Name); err != nil {
		return invalid("name", "%v", err)
	}
	if m.Version == "" {
		return invalid("version", "is required")
	}
	if _, err := version.Parse(m.Version); err != nil {
		return invalid("version", "%v", err)
	}
	switch m.Type {
	case "", "application", "library":
	default:
		return invalid("type", "%q is not application or library", m.Type)
	}
	seen := make(map[string]bool, len(m.Dependencies))
	for i, d := range m.Dependencies {
		if d.Alias != "" && !aliasName.MatchString(d.Alias) {
			return invalid(fmt.Sprintf("dependencies[%d].alias", i), "%q has characters other than letters, digits, '_' and '-'", d.Alias)
		}
		key := d.Name
		if d.Alias != "" {
			key = d.Alias
		}
		if seen[key] {
			return invalid(fmt.Sprintf("dependencies[%d]", i), "more than one dependency with name or alias %q", key)
		}
		seen[key] = true
	}
	for _, b := range []struct {
		field  string
		n, max int
	}{
		{"keywords", len(m.Keywords), MaxKeywords},
		{"sources", len(m.Sources), MaxSources},
		{"maintainers", len(m.Maintainers), MaxMaintainers},
		{"dependencies", len(m.Dependencies), MaxDependencies},
		{"annotations", len(m.Annotations), MaxAnnotations},
	} {
		if b.n > b.max {
			return invalid(b.field, "has %d entries, at most %d are taken", b.n, b.max)
		}
	}
	return nil
}

// sanitize is Helm's `sanitizeString` (chartarchive.Sanitize) over the fields Helm's validation applies it to. Helm leaves annotations as
// written, line breaks included, so they get the database's rule alone (storableAnnotations).
func (m *Metadata) sanitize() {
	clean := chartarchive.Sanitize
	for _, s := range []*string{&m.Name, &m.Description, &m.Home, &m.Icon, &m.Condition, &m.Tags, &m.AppVersion, &m.KubeVersion} {
		*s = clean(*s)
	}
	sanitizeAll(m.Sources)
	sanitizeAll(m.Keywords)
	for i := range m.Maintainers {
		x := &m.Maintainers[i]
		x.Name, x.Email, x.URL = clean(x.Name), clean(x.Email), clean(x.URL)
	}
	for i := range m.Dependencies {
		d := &m.Dependencies[i]
		d.Name, d.Version, d.Repository, d.Condition = clean(d.Name), clean(d.Version), clean(d.Repository), clean(d.Condition)
		sanitizeAll(d.Tags)
	}
	m.Annotations = storableAnnotations(m.Annotations)
}

// storableAnnotations is in with every name and value as a text column takes it (Q-ARCH-1596). Of two names that are the same once
// cleaned the first in sorted order stays, so that a chart reads the same each time.
func storableAnnotations(in map[string]string) map[string]string {
	if len(in) == 0 {
		return in
	}
	out := make(map[string]string, len(in))
	for _, name := range slices.Sorted(maps.Keys(in)) {
		clean := storedtext.Clean(name)
		if _, taken := out[clean]; !taken {
			out[clean] = storedtext.Clean(in[name])
		}
	}
	return out
}

func sanitizeAll(ss []string) {
	for i := range ss {
		ss[i] = chartarchive.Sanitize(ss[i])
	}
}
