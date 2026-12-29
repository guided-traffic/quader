package gemfile

import (
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
)

// Spec is what Quader keeps of a gem's specification (R-GEMS-004): the fields Gem::Specification#_dump writes into a version's .rz
// (R-GEMS-006) and the facts of the version's page (R-GEMS-024), as metadata.gz names them. A field RubyGems holds as nil is nil here.
type Spec struct {
	Name    string         `json:"name"`
	Version gemver.Version `json:"version"`
	// Platform is the platform as RubyGems writes it today, [gemver.Ruby] for a pure gem.
	Platform string `json:"platform"`
	// OriginalPlatform is the platform the gem was built for as its specification names it (original_platform), which differs from
	// Platform only for platforms RubyGems renamed since: a spelling RubyGems maps to Platform, Platform itself otherwise. A version's .rz
	// writes it; no other document does.
	OriginalPlatform string `json:"originalPlatform"`

	Summary     *string `json:"summary"`
	Description *string `json:"description"`
	Homepage    *string `json:"homepage"`
	// Email is nil, one address or a list, as the specification holds it: a nil in the list says which author has no address, so it keeps
	// its place (Q-GEMS-66). A nil among Authors or Licenses is left out.
	Email    Strings  `json:"email"`
	Authors  []string `json:"authors"`
	Licenses []string `json:"licenses"`
	// Metadata is the specification's metadata in its order, string to string.
	Metadata []Pair `json:"metadata"`

	// RequiredRuby and RequiredRubyGems are required_ruby_version and required_rubygems_version, [gemver.Default] where the
	// specification has none.
	RequiredRuby     gemver.Requirement `json:"requiredRuby"`
	RequiredRubyGems gemver.Requirement `json:"requiredRubyGems"`
	// Dependencies are the runtime and development dependencies in the specification's order.
	Dependencies []Dependency `json:"dependencies"`
	// Extensions are the files that build the gem's native extensions where it is installed, as the specification lists them; empty for a
	// gem without one, nil where the field is no list of strings, which refuses no gem, and in a row written before the field was kept.
	Extensions []string `json:"extensions"`

	// Date is the specification's date, YYYY-MM-DD: RubyGems keeps a day, at midnight UTC.
	Date string `json:"date"`
	// CertChain is the signing certificates, PEM, root first and signer last (R-GEMS-027).
	CertChain []string `json:"certChain"`
	// RubyGemsVersion is the version of RubyGems that built the gem, empty where the specification names none.
	RubyGemsVersion      string `json:"rubygemsVersion"`
	SpecificationVersion int    `json:"specificationVersion"`
}

// Strings is a field RubyGems holds as nil, one string or a list of strings.
type Strings struct {
	// Values are the strings in their order; a nil is an entry of a list that is nil.
	Values []*string `json:"values"`
	// List is true for a list, false for one string or nil (no Values).
	List bool `json:"list"`
}

// IsNil reports whether the field is nil.
func (s Strings) IsNil() bool { return !s.List && len(s.Values) == 0 }

// Texts are the strings alone, nil where the field has none.
func (s Strings) Texts() []string {
	if s.Values == nil {
		return nil
	}
	out := make([]string, 0, len(s.Values))
	for _, v := range s.Values {
		if v != nil {
			out = append(out, *v)
		}
	}
	return out
}

// Pair is an entry of the specification's metadata.
type Pair struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// The types of a dependency (Gem::Dependency::TYPES).
const (
	Runtime     = "runtime"
	Development = "development"
)

// Dependency is a Gem::Dependency of the specification.
type Dependency struct {
	Name string `json:"name"`
	// Type is [Runtime] or [Development].
	Type        string             `json:"type"`
	Requirement gemver.Requirement `json:"requirement"`
	Prerelease  bool               `json:"prerelease"`
}

// Full is the specification's full name with its platform as RubyGems writes it today (Gem::BasicSpecification#full_name). The file a
// repository keeps may be named otherwise (R-GEMS-003).
func (s Spec) Full() names.Full {
	return names.Full{Name: s.Name, Version: s.Version, Platform: s.Platform}
}

// addressableFrom is the first RubyGems that reads a file at a content address; `gem build --content-addressable` raises the
// specification's required_rubygems_version to it, so that an older RubyGems refuses the file.
const addressableFrom = "4.1.0.a"

// ContentAddressable reports whether the specification is one of a content-addressable build (R-GEMS-003): built for a platform and for
// one Ruby alone ("~> X.Y.0"), and closed to every RubyGems that knows no content address.
func (s Spec) ContentAddressable() bool {
	_, pinned := s.RequiredRuby.Series()
	return s.Platform != gemver.Ruby && pinned && s.RequiredRubyGems.Floored(gemver.MustParse(addressableFrom))
}

// Runtime is the runtime dependencies in the specification's order: those a compact index line lists.
func (s Spec) Runtime() []Dependency {
	var out []Dependency
	for _, d := range s.Dependencies {
		if d.Type == Runtime {
			out = append(out, d)
		}
	}
	return out
}

// MetadataValue is the value of key in the specification's metadata, empty when it has none.
func (s Spec) MetadataValue(key string) string {
	for _, p := range s.Metadata {
		if p.Key == key {
			return p.Value
		}
	}
	return ""
}
