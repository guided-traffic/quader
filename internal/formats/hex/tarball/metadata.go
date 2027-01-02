package tarball

import (
	"errors"
	"fmt"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/hex/erlterm"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
)

// Metadata is what Read reads of metadata.config (R-HEX-005), after hex_core's normalize_metadata/1: the requirements of both forms
// keyed by their names, the links as pairs, the build tools guessed from the files when the file names none. A field the file leaves
// out is empty.
type Metadata struct {
	Name        string
	Version     string
	App         string
	Description string
	Elixir      string
	Licenses    []string
	Files       []string
	BuildTools  []string
	Links       []Link
	// Requirements are the dependencies in the file's order.
	Requirements []Requirement
	// Extra is the term of the key extra as it came, nil without one.
	Extra etf.Term
}

// Link is one of the package's links: a name and its address.
type Link struct {
	Name, URL string
}

// Requirement is one dependency.
type Requirement struct {
	// Name is the package's name.
	Name string
	// App is its OTP application, empty when the file names none.
	App string
	// Requirement is the requirement as written, for hexver.ParseRequirement.
	Requirement string
	Optional    bool
	// Repository is the repository the dependency comes from, empty for the tarball's own.
	Repository string
}

// The files at a package's root by which hex_core guesses its build tools, in its order (?BUILD_TOOL_FILES).
var buildToolFiles = [...][2]string{
	{"mix.exs", "mix"}, {"rebar.config", "rebar3"}, {"rebar", "rebar3"}, {"Makefile", "make"}, {"Makefile.win", "make"},
}

// keyFiles is the key of the list of files, the one field Quader reads and does not keep.
const keyFiles = "files"

// readMetadata reads metadata.config. Its terms are read by erlterm; a term nested past the bound is a bound crossed, every other
// fault a refusal with ErrMetadata as its cause. loose leaves a field that is not Hex's empty (ReadPublished).
func readMetadata(data []byte, lim Limits, loose bool) (Metadata, error) {
	c, err := erlterm.ReadConfig(data, lim.Metadata)
	switch {
	case errors.Is(err, erlterm.ErrTooDeep):
		return Metadata{}, bound(fmt.Sprintf("A term of metadata.config is nested deeper than %d levels.", lim.Metadata.MaxDepth),
			errs.BoundHexMetadataLevels, int64(lim.Metadata.MaxDepth), int64(lim.Metadata.MaxDepth)+1, err)
	case err != nil:
		return Metadata{}, refuse(fmt.Errorf("%w: %w", ErrMetadata, err), "The tarball's metadata.config is not read: "+err.Error()+".")
	}
	kept := 0
	for key, n := range c.Bytes {
		if key != keyFiles {
			kept += n
		}
	}
	if kept > lim.MetadataKept {
		return Metadata{}, bound(fmt.Sprintf("The tarball's metadata.config holds %d bytes beside its list of files, at most %d.", kept,
			lim.MetadataKept), errs.BoundHexTarballMemberBytes, int64(lim.MetadataKept), int64(kept), nil)
	}
	m := c.Map
	var md Metadata
	var f fields
	md.Name = f.binary(m, "name", true)
	md.Version = f.binary(m, "version", true)
	md.App = f.binary(m, "app", false)
	md.Description = f.binary(m, "description", false)
	md.Elixir = f.binary(m, "elixir", false)
	md.Licenses = f.binaries(m, "licenses")
	md.Files = f.binaries(m, keyFiles)
	md.Links = f.links(m)
	md.Requirements = f.requirements(m)
	md.BuildTools = f.buildTools(m, md.Files)
	md.Extra, _ = m.Get("extra")
	if f.err != nil && !loose {
		return Metadata{}, refuse(fmt.Errorf("%w: %w", ErrMetadata, f.err), "The tarball's metadata.config is not Hex's metadata: "+
			f.err.Error()+".")
	}
	return md, nil
}

// fields reads the fields of metadata.config and keeps the first fault.
type fields struct{ err error }

func (f *fields) fail(format string, args ...any) {
	if f.err == nil {
		f.err = fmt.Errorf(format, args...)
	}
}

func (f *fields) binary(m etf.Map, key string, required bool) string {
	v, ok := m.Get(key)
	if !ok {
		if required {
			f.fail("it has no %s", key)
		}
		return ""
	}
	s, ok := v.(string)
	if !ok {
		f.fail("its %s is no binary", key)
	}
	return s
}

func (f *fields) binaries(m etf.Map, key string) []string {
	v, ok := m.Get(key)
	if !ok {
		return nil
	}
	l, ok := v.(etf.List)
	if !ok {
		f.fail("its %s is no list", key)
		return nil
	}
	out := make([]string, 0, len(l))
	for _, t := range l {
		s, ok := t.(string)
		if !ok {
			f.fail("its %s holds a term that is no binary", key)
			return nil
		}
		out = append(out, s)
	}
	return out
}

// pairs reads a map or a list of two-tuples, as hex_core's try_into_map/1 turns one into a map; ok is false for any other term.
func pairs(t etf.Term) ([]etf.Pair, bool) {
	switch v := t.(type) {
	case etf.Map:
		return v, true
	case etf.List:
		out := make([]etf.Pair, 0, len(v))
		for _, e := range v {
			tu, ok := e.(etf.Tuple)
			if !ok || len(tu) != 2 {
				return nil, false
			}
			out = append(out, etf.Pair{Key: tu[0], Value: tu[1]})
		}
		return out, true
	}
	return nil, false
}

func (f *fields) links(m etf.Map) []Link {
	v, ok := m.Get("links")
	if !ok {
		return nil
	}
	ps, ok := pairs(v)
	if !ok {
		f.fail("its links are no map")
		return nil
	}
	out := make([]Link, 0, len(ps))
	for _, p := range ps {
		name, ok1 := p.Key.(string)
		url, ok2 := p.Value.(string)
		if !ok1 || !ok2 {
			f.fail("a link is no pair of binaries")
			return nil
		}
		out = append(out, Link{Name: name, URL: url})
	}
	return out
}

// requirements reads both forms hex_core reads (normalize_requirements/1): the legacy form, a list of property lists that each hold
// the name, and the form of today, pairs of a name and its property list or map.
func (f *fields) requirements(m etf.Map) []Requirement {
	v, ok := m.Get("requirements")
	if !ok {
		return nil
	}
	if legacy, ok := legacyRequirements(v); ok {
		out := make([]Requirement, 0, len(legacy))
		for _, ps := range legacy {
			out = append(out, f.requirement(nil, ps))
		}
		return out
	}
	ps, ok := pairs(v)
	if !ok {
		f.fail("its requirements are in neither form Hex writes")
		return nil
	}
	out := make([]Requirement, 0, len(ps))
	for _, p := range ps {
		props, ok := pairs(p.Value)
		if !ok {
			f.fail("a requirement is no map")
			return nil
		}
		out = append(out, f.requirement(p.Key, props))
	}
	return out
}

// legacyRequirements is the legacy form: a list, not empty, of property lists that each hold the key name (is_legacy_requirements/1).
func legacyRequirements(v etf.Term) ([][]etf.Pair, bool) {
	l, ok := v.(etf.List)
	if !ok || len(l) == 0 {
		return nil, false
	}
	out := make([][]etf.Pair, 0, len(l))
	for _, e := range l {
		if _, isList := e.(etf.List); !isList {
			return nil, false
		}
		ps, ok := pairs(e)
		if !ok || !slices.ContainsFunc(ps, func(p etf.Pair) bool { return p.Key == "name" }) {
			return nil, false
		}
		out = append(out, ps)
	}
	return out, true
}

// requirement reads one dependency; name is its key in the form of today, nil in the legacy form, which names it inside.
func (f *fields) requirement(name etf.Term, props []etf.Pair) Requirement {
	var r Requirement
	pm := etf.Map(props)
	if name == nil {
		name, _ = pm.Get("name")
	}
	var ok bool
	if r.Name, ok = name.(string); !ok {
		f.fail("a requirement's name is no binary")
	}
	r.App = f.binary(pm, "app", false)
	r.Requirement = f.binary(pm, "requirement", true)
	r.Repository = f.binary(pm, "repository", false)
	if o, ok := pm.Get("optional"); ok {
		switch o {
		case etf.Atom("true"):
			r.Optional = true
		case etf.Atom("false"):
		default:
			f.fail("the requirement %q has an optional that is neither true nor false", short(r.Name))
		}
	}
	return r
}

// buildTools are the file's build tools, or, when it names none as a list, those its files at the root show (guess_build_tools/1).
func (f *fields) buildTools(m etf.Map, files []string) []string {
	if v, ok := m.Get("build_tools"); ok {
		if _, isList := v.(etf.List); isList {
			return f.binaries(m, "build_tools")
		}
	}
	var tools []string
	for _, bt := range buildToolFiles {
		for _, file := range files {
			if file == bt[0] && !slices.Contains(tools, bt[1]) {
				tools = append(tools, bt[1])
			}
		}
	}
	slices.Sort(tools)
	return tools
}

// Check holds the metadata to the name and version of the tarball's path and to R-HEX-003: the name one hex.pm reads (a legacy name
// too; a new package's name is the caller's to hold to hexver.CheckNewName), the version a release's, every requirement a valid
// name, named once, and a requirement Hex reads, every app an application's name. The error is a refusal with ErrMetadata and the hexver error as its causes.
func (md *Metadata) Check(name, version string) error {
	switch {
	case md.Name != name:
		return refuse(ErrMetadata, fmt.Sprintf("The tarball's metadata names the package %q, its path %q.", short(md.Name), short(name)))
	case md.Version != version:
		return refuse(ErrMetadata, fmt.Sprintf("The tarball's metadata names the version %q, its path %q.", short(md.Version),
			short(version)))
	}
	if err := hexver.ValidLegacyName(md.Name); err != nil {
		return refuse(fmt.Errorf("%w: %w", ErrMetadata, err), "The tarball's package name is not one Hex reads: "+err.Error()+".")
	}
	if _, err := hexver.CheckRelease(md.Version); err != nil {
		return refuse(fmt.Errorf("%w: %w", ErrMetadata, err), "The tarball's version is not a release's: "+err.Error()+".")
	}
	if err := checkApp(md.App); err != nil {
		return refuse(fmt.Errorf("%w: %w", ErrMetadata, err), "The app of the tarball's metadata is no application's name: "+err.Error()+".")
	}
	named := make(map[string]bool, len(md.Requirements))
	for _, r := range md.Requirements {
		if named[r.Name] {
			return refuse(ErrMetadata, fmt.Sprintf("The tarball's metadata names the dependency %q twice.", short(r.Name)))
		}
		named[r.Name] = true
		if err := hexver.ValidLegacyName(r.Name); err != nil {
			return refuse(fmt.Errorf("%w: %w", ErrMetadata, err), "A dependency's name is not one Hex reads: "+err.Error()+".")
		}
		if err := checkApp(r.App); err != nil {
			return refuse(fmt.Errorf("%w: %w", ErrMetadata, err), fmt.Sprintf("The app of the dependency %q is no application's name: %s.",
				short(r.Name), err.Error()))
		}
		if _, err := hexver.ParseRequirement(r.Requirement); err != nil {
			return refuse(fmt.Errorf("%w: %w", ErrMetadata, err), fmt.Sprintf("The requirement of %q is not one Hex reads: %s.",
				short(r.Name), err.Error()))
		}
	}
	return nil
}

// checkApp holds an app to R-HEX-003; none is right, the application then has the package's name.
func checkApp(app string) error {
	if app == "" {
		return nil
	}
	return hexver.ValidApp(app)
}
