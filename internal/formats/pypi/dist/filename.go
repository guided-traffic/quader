// Package dist reads the distribution files of the PyPI format (formats/pypi.md R-PYPI-005). This file holds the grammars of their
// names: a wheel's `{name}-{version}(-{build})?-{python}-{abi}-{platform}.whl` (the binary distribution format of packaging.python.org)
// and a source distribution's `{name}-{version}.tar.gz` (the source distribution format, PEP 625), `.zip` accepted. Every other file
// (an egg, an `.exe`, an `.msi`, a `.tar.bz2`) is refused.
//
// It is a leaf: it imports the standard library, the format's own leaves pep440 and names, and the leaves errs and untrusted, whose
// archive readers metadata.go reads a distribution with.
package dist

import (
	"errors"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/pypi/names"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
)

// MaxFileName bounds a distribution's file name (Q-PYPI-22): the longest name a file system takes, so every client can store it.
const MaxFileName = 255

var (
	// ErrInvalid is the error of a file name that follows neither grammar.
	ErrInvalid = errors.New("not the file name of a wheel or a source distribution")
	// ErrOtherProject is the error of [ParseFor] for a file name that names another project than the one it is read for.
	ErrOtherProject = errors.New("the file name names another project")
)

// Kind is the kind of a distribution file.
type Kind uint8

// The kinds of distribution file.
const (
	// Wheel is a built distribution, `.whl`.
	Wheel Kind = iota + 1
	// Sdist is a source distribution, `.tar.gz` or `.zip`.
	Sdist
)

// The extensions of the distribution files the format takes.
const (
	ExtWheel = ".whl"
	ExtTarGz = ".tar.gz"
	ExtZip   = ".zip"
)

// File is what a distribution's file name says.
type File struct {
	// Kind is Wheel or Sdist.
	Kind Kind
	// Name is the project's name as the file name writes it (`zope_interface`, `Foo.Bar`).
	Name string
	// Project is Name normalized (R-PYPI-003): `zope-interface`, `foo-bar`.
	Project string
	// Version is the version the file name writes.
	Version pep440.Version
	// Extension is ExtWheel, ExtTarGz or ExtZip.
	Extension string
	// Build is a wheel's build tag as written, "" for none and for a source distribution.
	Build string
	// Python, ABI and Platform are a wheel's compatibility tags, each compressed tag set split at its dots (`py2.py3` is
	// [py2 py3]); nil for a source distribution.
	Python, ABI, Platform []string
}

// Parse reads a distribution's file name. A source distribution's name and version are split at its last hyphen (Q-PYPI-23), so the
// legacy name `python-dateutil-2.8.2.tar.gz` is the project python-dateutil; [ParseFor] splits it after the name of the project it is
// read for, which also reads a legacy version with a hyphen.
func Parse(filename string) (File, error) {
	return parse(filename, "")
}

// ParseFor reads a distribution's file name as a file of project, whatever its spelling: the name must normalize to project's, else
// the error is [ErrOtherProject]. A source distribution is split after the first hyphen whose prefix names the project and after which a
// PEP 440 version follows, as pip finds a version in a file name of a project's page.
func ParseFor(filename, project string) (File, error) {
	return parse(filename, names.Normalize(project))
}

func parse(filename, project string) (File, error) {
	if len(filename) > MaxFileName {
		return File{}, fmt.Errorf("%w: longer than %d bytes", ErrInvalid, MaxFileName)
	}
	if !printable(filename) {
		return File{}, fmt.Errorf("%w: %q holds a character other than printable ASCII without white space", ErrInvalid, filename)
	}
	if stem, ok := strings.CutSuffix(filename, ExtWheel); ok {
		f, err := parseWheel(filename, stem)
		if err == nil && project != "" && f.Project != project {
			return File{}, fmt.Errorf("%w: %q is a file of %q", ErrOtherProject, filename, f.Project)
		}
		return f, err
	}
	for _, ext := range []string{ExtTarGz, ExtZip} {
		if stem, ok := strings.CutSuffix(filename, ext); ok {
			return parseSdist(filename, stem, ext, project)
		}
	}
	return File{}, fmt.Errorf("%w: %q is not a wheel (.whl) or a source distribution (.tar.gz, .zip)", ErrInvalid, filename)
}

// parseWheel reads `{name}-{version}(-{build})?-{python}-{abi}-{platform}`: no component holds a hyphen, so the stem has five or six.
func parseWheel(filename, stem string) (File, error) {
	parts := strings.Split(stem, "-")
	if len(parts) != 5 && len(parts) != 6 {
		return File{}, fmt.Errorf("%w: %q has not the five or six parts of a wheel's name", ErrInvalid, filename)
	}
	f := File{Kind: Wheel, Name: parts[0], Extension: ExtWheel}
	if err := names.Check(f.Name); err != nil {
		return File{}, fmt.Errorf("%w: %q: %w", ErrInvalid, filename, err)
	}
	// A wheel's name writes a run of separators as one "_"; "__" is no name a build tool writes, and the packaging project's
	// parse_wheel_filename, which installers follow, refuses it.
	if strings.Contains(f.Name, "__") {
		return File{}, fmt.Errorf("%w: %q: the name holds \"__\"", ErrInvalid, filename)
	}
	f.Project = names.Normalize(f.Name)
	v, err := pep440.Parse(parts[1])
	if err != nil {
		return File{}, fmt.Errorf("%w: %q: %w", ErrInvalid, filename, err)
	}
	f.Version = v
	tags := parts[2:]
	if len(parts) == 6 {
		f.Build, tags = parts[2], parts[3:]
		if !buildTag(f.Build) {
			return File{}, fmt.Errorf("%w: %q: the build tag %q does not start with a digit or holds other than letters, digits, \"_\" and \".\"",
				ErrInvalid, filename, f.Build)
		}
	}
	sets := make([][]string, 3)
	for i, t := range tags {
		set := strings.Split(t, ".")
		for _, tag := range set {
			if !tagWord(tag) {
				return File{}, fmt.Errorf("%w: %q: the tag set %q is not tags of letters, digits and \"_\" joined by \".\"", ErrInvalid, filename, t)
			}
		}
		sets[i] = set
	}
	f.Python, f.ABI, f.Platform = sets[0], sets[1], sets[2]
	return f, nil
}

// parseSdist reads `{name}-{version}`. Without a project it splits at the last hyphen, as the packaging project's parse_sdist_filename
// does; for a project at the first hyphen whose prefix is the project's name, as pip does. A file name that is no file of project but
// splits without it is [ErrOtherProject].
func parseSdist(filename, stem, ext, project string) (File, error) {
	split := func(i int) (File, bool) {
		name, rest := stem[:i], stem[i+1:]
		if !names.Valid(name) || (project != "" && names.Normalize(name) != project) {
			return File{}, false
		}
		v, err := pep440.Parse(rest)
		return File{Kind: Sdist, Name: name, Project: names.Normalize(name), Version: v, Extension: ext}, err == nil
	}
	if project == "" {
		if i := strings.LastIndexByte(stem, '-'); i >= 0 {
			if f, ok := split(i); ok {
				return f, nil
			}
		}
		return File{}, fmt.Errorf("%w: %q is not {name}-{version} of a project name and a PEP 440 version", ErrInvalid, filename)
	}
	for i := 0; i < len(stem); i++ {
		if stem[i] == '-' && names.Normalize(stem[:i]) == project {
			if f, ok := split(i); ok {
				return f, nil
			}
			break
		}
	}
	if _, err := parseSdist(filename, stem, ext, ""); err == nil {
		return File{}, fmt.Errorf("%w: %q is not a file of %q", ErrOtherProject, filename, project)
	}
	return File{}, fmt.Errorf("%w: %q is not {name}-{version} of %q and a PEP 440 version", ErrInvalid, filename, project)
}

// Tags returns a wheel's compatibility tags expanded from its compressed sets, `{python}-{abi}-{platform}` each, in the order the sets
// write them: `py2.py3-none-any` is [py2-none-any py3-none-any]. A source distribution has none.
func (f File) Tags() []string {
	var out []string
	for _, p := range f.Python {
		for _, a := range f.ABI {
			for _, pl := range f.Platform {
				out = append(out, p+"-"+a+"-"+pl)
			}
		}
	}
	return out
}

// CompareBuild orders two build tags of wheels that agree in everything else, as the binary distribution format says: no tag first,
// then by the number of the tag's leading digits, then by the rest of the tag as text.
func CompareBuild(a, b string) int {
	switch {
	case a == "" || b == "":
		return compareInts(len(a), len(b))
	}
	na, ra := leadingDigits(a)
	nb, rb := leadingDigits(b)
	if c := compareInts(len(na), len(nb)); c != 0 {
		return c
	}
	if c := strings.Compare(na, nb); c != 0 {
		return c
	}
	return strings.Compare(ra, rb)
}

// leadingDigits splits a build tag into its leading number without leading zeros and the rest.
func leadingDigits(tag string) (num, rest string) {
	i := 0
	for i < len(tag) && tag[i] >= '0' && tag[i] <= '9' {
		i++
	}
	return strings.TrimLeft(tag[:i], "0"), tag[i:]
}

func compareInts(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// buildTag: a digit, then letters, digits, "_" and ".".
func buildTag(s string) bool {
	if s == "" || s[0] < '0' || s[0] > '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !word(s[i]) && s[i] != '.' {
			return false
		}
	}
	return true
}

// tagWord: one compatibility tag, letters, digits and "_".
func tagWord(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !word(s[i]) {
			return false
		}
	}
	return true
}

func word(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

// printable: ASCII from "!" to "~", so no white space, control or non-ASCII character reaches a component's rule.
func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}
