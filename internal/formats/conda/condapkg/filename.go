package condapkg

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats/conda/version"
)

// Type is the type of a package file (CEP-35).
type Type uint8

// The two types of a package file.
const (
	// Conda is a .conda: a zip of metadata.json and two Zstandard-compressed tars.
	Conda Type = iota + 1
	// TarBz2 is a .tar.bz2: one bzip2-compressed tar.
	TarBz2
)

// The extensions of the two types.
const (
	ExtConda  = ".conda"
	ExtTarBz2 = ".tar.bz2"
)

// Ext is the extension of t.
func (t Type) Ext() string {
	if t == TarBz2 {
		return ExtTarBz2
	}
	return ExtConda
}

// FileName is a package file's name, <name>-<version>-<build>.conda or .tar.bz2 (CEP-26).
type FileName struct {
	Name, Version, Build string
	Type                 Type
}

// Stem is the file name without its extension: the distribution string.
func (f FileName) Stem() string { return f.Name + "-" + f.Version + "-" + f.Build }

// String is the file name.
func (f FileName) String() string { return f.Stem() + f.Type.Ext() }

// ParseFileName reads a file name. A version and a build hold no "-", so the name is the file name without its last two "-" parts,
// whatever "-" the name holds itself ("r-base-4.5.2-h0_0.conda" is r-base). A name, a version or a build that CEP-26 refuses, an
// unknown extension and a file name of more than 211 characters are 400 conda_invalid_package.
func ParseFileName(s string) (FileName, error) {
	if len(s) > MaxFileNameLen {
		return FileName{}, invalid("its file name is longer than %d characters", MaxFileNameLen)
	}
	var f FileName
	var stem string
	switch {
	case strings.HasSuffix(s, ExtConda):
		f.Type, stem = Conda, strings.TrimSuffix(s, ExtConda)
	case strings.HasSuffix(s, ExtTarBz2):
		f.Type, stem = TarBz2, strings.TrimSuffix(s, ExtTarBz2)
	default:
		return FileName{}, invalid("the file name %s ends neither in .conda nor in .tar.bz2", quote(s))
	}
	rest, build, ok := cutLast(stem)
	if !ok {
		return FileName{}, invalid("the file name %s is not <name>-<version>-<build>", quote(s))
	}
	name, ver, ok := cutLast(rest)
	if !ok {
		return FileName{}, invalid("the file name %s is not <name>-<version>-<build>", quote(s))
	}
	f.Name, f.Version, f.Build = name, ver, build
	if err := checkIdentity(f.Name, f.Version, f.Build); err != nil {
		return FileName{}, err
	}
	return f, nil
}

// cutLast cuts s at its last "-".
func cutLast(s string) (before, after string, ok bool) {
	i := strings.LastIndexByte(s, '-')
	if i < 0 {
		return "", "", false
	}
	return s[:i], s[i+1:], true
}

// checkIdentity checks a name, a version and a build by CEP-26, and the version by conda's VersionOrder.
func checkIdentity(name, ver, build string) error {
	if !ValidName(name) {
		return invalid("the name %s is no package name of CEP-26", quote(name))
	}
	if _, err := version.Parse(ver); err != nil {
		return invalid("the version %s is not one conda orders: %s", quote(ver), err.Error())
	}
	if !ValidBuild(build) {
		return invalid("the build %s is no build string of CEP-26", quote(build))
	}
	return nil
}
