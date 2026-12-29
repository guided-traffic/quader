package gemfile

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/yamlscan"
	"github.com/guided-traffic/quader/internal/workmem"
)

// metadata.gz is YAML that Psych wrote of a Gem::Specification, with Ruby's tags (Q-GEMS-5). It is never decoded into Go values by tag:
// the YAML module builds its node tree, a walk checks the tree against the bounds and the closed list of tags, and a second walk reads
// the fields Quader keeps from the nodes it expects where it expects them.
//
//	metadata.gz ─▶ gunzip (4 MiB) ─▶ yamlscan (indicators ≤ MaxNodes) ─▶ charge ─▶ yaml.Node ─▶ bounds and tags ─▶ Spec
//
// The scan of internal/formats/yamlscan bounds the tree before it is built, and its cost is charged to the request's memory guard
// (Q-GEMS-34, Q-ARCH-1080).

// The bounds of a specification's YAML (R-GEMS-004).
const (
	// MaxNodes bounds the nodes of the tree, each alias counted as the nodes it stands for, and the indicators the scan counts.
	MaxNodes = 100_000
	// MaxDepth bounds the nesting, through aliases too.
	MaxDepth = 32
	// MaxAliasUses bounds the aliases of one anchor: Psych of older RubyGems wrote one per dependency's version_requirements.
	MaxAliasUses = 64
	// MaxScalarBytes bounds one scalar, a key included.
	MaxScalarBytes = 64 << 10
	// MaxMetadataPairs bounds the specification's metadata.
	MaxMetadataPairs = 64
)

// The tags of Ruby's classes a specification may name (Gem::SafeYAML::PERMITTED_CLASSES), and YAML's own.
const (
	tagSpecification  = "!ruby/object:Gem::Specification"
	tagVersion        = "!ruby/object:Gem::Version"
	tagRequirement    = "!ruby/object:Gem::Requirement"
	tagOldRequirement = "!ruby/object:Gem::Version::Requirement"
	tagDependency     = "!ruby/object:Gem::Dependency"
	tagPlatform       = "!ruby/object:Gem::Platform"
)

// allowedTag reports whether tag is one of RubyGems' classes or YAML's own.
func allowedTag(tag string) bool {
	switch tag {
	case tagSpecification, tagVersion, tagRequirement, tagOldRequirement, tagDependency, tagPlatform, "!ruby/symbol", "!ruby/sym",
		"!!str", "!!int", "!!float", "!!bool", "!!null", "!!seq", "!!map", "!!timestamp", "!!binary", "!binary":
		return true
	}
	return false
}

// parseSpec reads a specification's YAML within the bounds above, charging its tree to the request's memory guard.
func parseSpec(ctx context.Context, doc []byte) (Spec, error) {
	ind := yamlscan.Indicators(doc)
	if ind > MaxNodes {
		return Spec{}, invalidGem("metadata.gz holds more than %d YAML nodes", MaxNodes)
	}
	release, err := workmem.Charge(ctx, yamlscan.TreeCost(len(doc), ind))
	if err != nil {
		return Spec{}, err
	}
	defer release()
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return Spec{}, invalidGem("metadata.gz is not YAML: %s", cut(strings.TrimPrefix(err.Error(), "yaml: ")))
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 {
		return Spec{}, invalidGem("metadata.gz holds no specification")
	}
	b := bounds{uses: map[*yaml.Node]int{}}
	if err := b.walk(root.Content[0], 0); err != nil {
		return Spec{}, err
	}
	return readSpec(root.Content[0])
}

// bounds walks the tree once, aliases followed, before a field is read.
type bounds struct {
	nodes int
	uses  map[*yaml.Node]int
}

func (b *bounds) walk(n *yaml.Node, depth int) error {
	if b.nodes++; b.nodes > MaxNodes {
		return invalidGem("metadata.gz holds more than %d YAML nodes", MaxNodes)
	}
	if depth > MaxDepth {
		return invalidGem("metadata.gz nests deeper than %d", MaxDepth)
	}
	if n.Kind == yaml.AliasNode {
		if n.Alias == nil {
			return invalidGem("metadata.gz holds an alias without its anchor")
		}
		if b.uses[n.Alias]++; b.uses[n.Alias] > MaxAliasUses {
			return invalidGem("metadata.gz uses the anchor %q more than %d times", cut(n.Value), MaxAliasUses)
		}
		return b.walk(n.Alias, depth+1)
	}
	if !allowedTag(n.Tag) {
		return invalidGem("metadata.gz holds the tag %q, which is none of RubyGems' classes", cut(n.Tag))
	}
	if len(n.Value) > MaxScalarBytes {
		return invalidGem("metadata.gz holds a scalar longer than %d bytes", MaxScalarBytes)
	}
	if n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Tag == "!!merge" {
				return invalidGem("metadata.gz holds a merge key")
			}
		}
	}
	for _, c := range n.Content {
		if err := b.walk(c, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// resolve is the node an alias stands for, n itself otherwise.
func resolve(n *yaml.Node) *yaml.Node {
	if n != nil && n.Kind == yaml.AliasNode && n.Alias != nil {
		return n.Alias
	}
	return n
}

// fields reads a mapping tagged with one of tags into its keys and values, refusing a key that is not a string, a merge key and a key given
// twice.
func fields(n *yaml.Node, what string, tags ...string) (map[string]*yaml.Node, []string, error) {
	n = resolve(n)
	tagged := false
	for _, t := range tags {
		tagged = tagged || n != nil && n.Tag == t
	}
	if n == nil || n.Kind != yaml.MappingNode || !tagged {
		return nil, nil, invalidGem("%s is not a %s", what, strings.TrimPrefix(tags[0], "!ruby/object:"))
	}
	m := make(map[string]*yaml.Node, len(n.Content)/2)
	keys := make([]string, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, ok := keyText(n.Content[i])
		if !ok {
			return nil, nil, invalidGem("%s holds a key that is not a string", what)
		}
		if key == mergeKey {
			return nil, nil, invalidGem("%s holds a merge key", what)
		}
		if _, dup := m[key]; dup {
			return nil, nil, invalidGem("%s names %q twice", what, cut(key))
		}
		m[key] = n.Content[i+1]
		keys = append(keys, key)
	}
	return m, keys, nil
}

// mergeKey is a merge key's text. The YAML module tags it !!merge only where it stands plain (bounds.walk); Psych merges a quoted and a
// !binary one too.
const mergeKey = "<<"

// keyText is the text of a mapping's key: YAML's string, or Psych's !binary of a string it held as bytes, decoded as [str] decodes a
// value (Q-GEMS-65). Keys are compared by it, so a key in both spellings is a key given twice.
func keyText(n *yaml.Node) (string, bool) {
	n = resolve(n)
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" && n.Tag != "!!binary" && n.Tag != "!binary" {
		return "", false
	}
	s, err := str(n, "a key")
	return s, err == nil
}

func isNull(n *yaml.Node) bool {
	n = resolve(n)
	return n == nil || n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

// str reads a string scalar: YAML's string, Psych's !binary of the bytes of a string that is not UTF-8, or the text of a plain scalar the
// YAML module resolves to a number, a boolean or a time. Psych resolves plain scalars by YAML 1.1 and the module by YAML 1.2, so Psych
// writes "1e3" and "0o17" unquoted as strings where the module reads a number.
func str(n *yaml.Node, what string) (string, error) {
	n = resolve(n)
	if n != nil && n.Kind == yaml.ScalarNode {
		switch n.Tag {
		case "!!str":
			return n.Value, nil
		case "!!int", "!!float", "!!bool", "!!timestamp":
			if n.Style&(yaml.TaggedStyle|yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) == 0 {
				return n.Value, nil
			}
		case "!!binary", "!binary":
			b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(n.Value), ""))
			if err == nil {
				return string(b), nil
			}
		}
	}
	return "", invalidGem("%s is not a string", what)
}

// optStr reads a string that may be nil.
func optStr(n *yaml.Node, what string) (*string, error) {
	if isNull(n) {
		return nil, nil
	}
	s, err := str(n, what)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// strs reads a list of strings, nil as an empty list and one string as a list of it; a nil among the entries refuses the gem.
func strs(n *yaml.Node, what string) ([]string, error) {
	s, err := entries(n, what)
	if err == nil && slices.Contains(s.Values, nil) {
		err = invalidGem("%s is not a string", what)
	}
	return s.Texts(), err
}

// texts reads a list as [strs] does and leaves out a nil among the entries.
func texts(n *yaml.Node, what string) ([]string, error) {
	s, err := entries(n, what)
	return s.Texts(), err
}

// entries reads a field that is nil, a string or a list whose entries are strings or nil.
func entries(n *yaml.Node, what string) (Strings, error) {
	n = resolve(n)
	switch {
	case isNull(n):
		return Strings{}, nil
	case n.Kind == yaml.ScalarNode:
		s, err := str(n, what)
		return Strings{Values: []*string{&s}}, err
	case n.Kind != yaml.SequenceNode:
		return Strings{}, invalidGem("%s is not a list of strings", what)
	}
	out := Strings{Values: make([]*string, 0, len(n.Content)), List: true}
	for _, c := range n.Content {
		s, err := optStr(c, what)
		if err != nil {
			return Strings{}, err
		}
		out.Values = append(out.Values, s)
	}
	return out, nil
}

// readSpec reads the fields of R-GEMS-004 from the root of a specification.
func readSpec(root *yaml.Node) (Spec, error) {
	m, _, err := fields(root, "the specification", tagSpecification)
	if err != nil {
		return Spec{}, err
	}
	var s Spec
	if s.Name, err = str(m["name"], "the name"); err != nil {
		return Spec{}, err
	}
	if err := names.Valid(s.Name); err != nil {
		return Spec{}, err
	}
	if m["version"] == nil {
		return Spec{}, invalidGem("the specification names no version")
	}
	if s.Version, err = version(m["version"], "the version"); err != nil {
		return Spec{}, err
	}
	if err := readPlatform(&s, m); err != nil {
		return Spec{}, err
	}
	if err := readTexts(&s, m); err != nil {
		return Spec{}, err
	}
	if s.RequiredRuby, err = requirement(m["required_ruby_version"], "required_ruby_version"); err != nil {
		return Spec{}, err
	}
	if s.RequiredRubyGems, err = requirement(m["required_rubygems_version"], "required_rubygems_version"); err != nil {
		return Spec{}, err
	}
	if s.Dependencies, err = dependencies(m["dependencies"]); err != nil {
		return Spec{}, err
	}
	if s.Date, err = date(m["date"]); err != nil {
		return Spec{}, err
	}
	return s, readBuild(&s, m)
}

// readPlatform reads platform and original_platform as Gem::Specification#yaml_initialize does: platform is the platform the gem was
// built for, as written, and goes through Gem::Specification#platform= (mappedPlatform); original_platform, written where the two differ,
// replaces what was written. It is kept only where it is a platform RubyGems maps to the gem's (isOriginal), the gem's own platform
// otherwise: nothing else a gem writes there reaches a .rz, and no gem is refused for it.
func readPlatform(s *Spec, m map[string]*yaml.Node) error {
	raw := gemver.Ruby
	if n := m["platform"]; !isNull(n) {
		p, err := platform(n)
		if err != nil {
			return err
		}
		raw = p
	}
	if raw == currentPlatform {
		return invalidGem("the platform is %q, which names the platform of whatever machine reads it", currentPlatform)
	}
	s.Platform = mappedPlatform(raw)
	if _, err := gemver.ParsePlatform(s.Platform); err != nil {
		return err
	}
	s.OriginalPlatform = s.Platform
	if isOriginal(raw, s.Platform) {
		s.OriginalPlatform = raw
	}
	if n := m["original_platform"]; !isNull(n) {
		if p, err := platform(n); err == nil && isOriginal(p, s.Platform) {
			s.OriginalPlatform = p
		}
	}
	return nil
}

// isOriginal reports whether raw is a spelling of the platform mapped: ASCII letters, digits, ".", "_" and "-", at most
// gemver.MaxPlatformLength characters, that RubyGems maps to it.
func isOriginal(raw, mapped string) bool {
	return raw != "" && len(raw) <= gemver.MaxPlatformLength && raw != currentPlatform &&
		strings.Trim(raw, platformChars) == "" && mappedPlatform(raw) == mapped
}

// platformChars are the characters a platform's name has.
const platformChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-"

// currentPlatform is the platform Gem::Specification#platform= maps to the platform of the machine that runs it
// (Gem::Platform::CURRENT).
const currentPlatform = "current"

// mappedPlatform is the platform Gem::Specification#platform= makes of raw: ruby as it stands and for an empty platform, RubyGems' legacy
// constants by their mapping, the rest as Gem::Platform writes it.
func mappedPlatform(raw string) string {
	switch raw {
	case gemver.Ruby, "":
		return gemver.Ruby
	case "mswin32":
		return "x86-mswin32"
	case "i586-linux":
		return "x86-linux"
	case "powerpc-darwin":
		return "ppc-darwin"
	}
	return gemver.NewPlatform(raw).String()
}

func platform(n *yaml.Node) (string, error) {
	n = resolve(n)
	if n.Kind == yaml.ScalarNode {
		return str(n, "the platform")
	}
	m, _, err := fields(n, "the platform", tagPlatform)
	if err != nil {
		return "", err
	}
	var p gemver.Platform
	if p.OS, err = str(m["os"], "the platform's os"); err != nil {
		return "", err
	}
	if !isNull(m["cpu"]) {
		if p.CPU, err = str(m["cpu"], "the platform's cpu"); err != nil {
			return "", err
		}
		p.HasCPU = true
	}
	if !isNull(m["version"]) {
		if p.Version, err = str(m["version"], "the platform's version"); err != nil {
			return "", err
		}
		p.HasVersion = true
	}
	return p.String(), nil
}

// readTexts reads the texts a version's page shows.
func readTexts(s *Spec, m map[string]*yaml.Node) error {
	var err error
	if s.Summary, err = optStr(m["summary"], "the summary"); err != nil {
		return err
	}
	if s.Description, err = optStr(m["description"], "the description"); err != nil {
		return err
	}
	if s.Homepage, err = optStr(m["homepage"], "the homepage"); err != nil {
		return err
	}
	if s.Email, err = entries(m["email"], "the email"); err != nil {
		return err
	}
	if s.Authors, err = texts(m["authors"], "the authors"); err != nil {
		return err
	}
	if s.Licenses, err = texts(m["licenses"], "the licenses"); err != nil {
		return err
	}
	s.Metadata, err = metadata(m["metadata"])
	return err
}

func metadata(n *yaml.Node) ([]Pair, error) {
	n = resolve(n)
	if isNull(n) {
		return nil, nil
	}
	if n.Kind != yaml.MappingNode || n.Tag != "!!map" {
		return nil, invalidGem("the metadata is not a mapping of strings")
	}
	if len(n.Content)/2 > MaxMetadataPairs {
		return nil, invalidGem("the metadata holds more than %d entries", MaxMetadataPairs)
	}
	m, keys, err := fields(n, "the metadata", "!!map")
	if err != nil {
		return nil, err
	}
	out := make([]Pair, 0, len(keys))
	for _, k := range keys {
		v, err := str(m[k], fmt.Sprintf("the metadata's %q", cut(k)))
		if err != nil {
			return nil, err
		}
		out = append(out, Pair{Key: k, Value: v})
	}
	return out, nil
}

// readBuild reads the certificates, the extensions to build and what built the gem.
func readBuild(s *Spec, m map[string]*yaml.Node) error {
	var err error
	if s.CertChain, err = strs(m["cert_chain"], "the cert_chain"); err != nil {
		return err
	}
	if n := m["rubygems_version"]; !isNull(n) {
		if s.RubyGemsVersion, err = str(n, "rubygems_version"); err != nil {
			return err
		}
	}
	s.Extensions = extensions(m["extensions"])
	s.SpecificationVersion = -1 // Gem::Specification::NONEXISTENT_SPECIFICATION_VERSION
	if n := resolve(m["specification_version"]); !isNull(n) {
		v, err := strconv.Atoi(n.Value)
		if n.Kind != yaml.ScalarNode || n.Tag != "!!int" || err != nil || v < 0 || v > 1000 {
			return invalidGem("specification_version is not a small number")
		}
		s.SpecificationVersion = v
	}
	return nil
}

// extensions reads the files that build a gem's extensions, an empty list for none. A field that is no list of strings is nil: RubyGems
// installs no such gem, and none is refused for it.
func extensions(n *yaml.Node) []string {
	n = resolve(n)
	if isNull(n) {
		return []string{}
	}
	if n.Kind != yaml.SequenceNode {
		return nil
	}
	paths, err := strs(n, "extensions")
	if err != nil {
		return nil
	}
	return paths
}

// version reads a Gem::Version.
func version(n *yaml.Node, what string) (gemver.Version, error) {
	m, _, err := fields(n, what, tagVersion)
	if err != nil {
		return gemver.Version{}, err
	}
	text, err := str(m["version"], what)
	if err != nil {
		return gemver.Version{}, err
	}
	return gemver.Parse(text)
}

// requirement reads a Gem::Requirement: requirements, a list of [operator, Gem::Version] pairs; nil is [gemver.Default].
func requirement(n *yaml.Node, what string) (gemver.Requirement, error) {
	if isNull(n) {
		return gemver.Default(), nil
	}
	m, _, err := fields(n, what, tagRequirement, tagOldRequirement)
	if err != nil {
		return nil, err
	}
	list := resolve(m["requirements"])
	if isNull(list) {
		return gemver.Default(), nil
	}
	if list.Kind != yaml.SequenceNode {
		return nil, invalidGem("%s holds no list of requirements", what)
	}
	if len(list.Content) > gemver.MaxConstraints {
		return nil, invalidGem("%s holds more than %d requirements", what, gemver.MaxConstraints)
	}
	r := make(gemver.Requirement, 0, len(list.Content))
	for _, p := range list.Content {
		pair := resolve(p)
		if pair.Kind != yaml.SequenceNode || len(pair.Content) != 2 {
			return nil, invalidGem("%s holds a requirement that is not an operator and a version", what)
		}
		op, err := str(pair.Content[0], what)
		if err != nil {
			return nil, err
		}
		v, err := version(pair.Content[1], what)
		if err != nil {
			return nil, err
		}
		c, err := gemver.NewConstraint(op, v)
		if err != nil {
			return nil, err
		}
		r = append(r, c)
	}
	if len(r) == 0 {
		return gemver.Default(), nil
	}
	return r, nil
}

// dependencies reads the list of Gem::Dependency.
func dependencies(n *yaml.Node) ([]Dependency, error) {
	n = resolve(n)
	if isNull(n) {
		return nil, nil
	}
	if n.Kind != yaml.SequenceNode {
		return nil, invalidGem("the dependencies are not a list")
	}
	out := make([]Dependency, 0, len(n.Content))
	for _, c := range n.Content {
		d, err := dependency(c)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func dependency(n *yaml.Node) (Dependency, error) {
	m, _, err := fields(n, "a dependency", tagDependency)
	if err != nil {
		return Dependency{}, err
	}
	var d Dependency
	if d.Name, err = str(m["name"], "a dependency's name"); err != nil {
		return Dependency{}, err
	}
	if err := names.Valid(d.Name); err != nil {
		return Dependency{}, err
	}
	what := fmt.Sprintf("the requirement of the dependency %s", d.Name)
	req := m["requirement"]
	if isNull(req) {
		req = m["version_requirements"] // RubyGems before 1.3 wrote only this
	}
	if d.Requirement, err = requirement(req, what); err != nil {
		return Dependency{}, err
	}
	if d.Type, err = depType(m["type"], d.Name); err != nil {
		return Dependency{}, err
	}
	if p := resolve(m["prerelease"]); !isNull(p) {
		if p.Kind != yaml.ScalarNode || p.Tag != "!!bool" {
			return Dependency{}, invalidGem("the dependency %s's prerelease is not true or false", d.Name)
		}
		d.Prerelease = p.Value == "true"
	}
	return d, nil
}

// depType reads a dependency's type, a symbol: :runtime as Psych writes it, or tagged !ruby/symbol; none is :runtime.
func depType(n *yaml.Node, name string) (string, error) {
	n = resolve(n)
	if isNull(n) {
		return Runtime, nil
	}
	sym := ""
	switch {
	case n.Kind != yaml.ScalarNode:
	case n.Tag == "!!str" && n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) == 0 && strings.HasPrefix(n.Value, ":"):
		sym = n.Value[1:]
	case n.Tag == "!ruby/symbol" || n.Tag == "!ruby/sym":
		sym = n.Value
	}
	if sym != Runtime && sym != Development {
		return "", invalidGem("the dependency %s's type is neither :runtime nor :development", name)
	}
	return sym, nil
}

// date reads the specification's date, a YAML timestamp or a string that begins YYYY-MM-DD, as Gem::Specification#date= keeps it: the
// day, at midnight UTC; none is 1980-01-02, RubyGems' date of a build without SOURCE_DATE_EPOCH.
func date(n *yaml.Node) (string, error) {
	n = resolve(n)
	if isNull(n) {
		return "1980-01-02", nil
	}
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" && n.Tag != "!!timestamp" || !isDate(n.Value) {
		return "", invalidGem("the date is not a date")
	}
	return n.Value[:10], nil
}

// isDate reports whether s begins with a day of the calendar from 1900 on: Time#_dump, which writes the .rz's date, holds the years
// 1900 to 67435 in its fixed bytes and the others in an extension no gem has needed.
func isDate(s string) bool {
	if len(s) < 10 || len(s) > 10 && s[10] != ' ' && s[10] != 'T' && s[10] != 't' {
		return false
	}
	d, err := time.Parse(time.DateOnly, s[:10])
	return err == nil && d.Year() >= 1900
}
