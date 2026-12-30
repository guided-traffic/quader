// Package condapkg holds the rules of a conda package file (formats/conda.md R-CONDA-003 to R-CONDA-005): the names, builds and subdirs
// of CEP-26, the file name, the readers of a .conda and a .tar.bz2 over internal/formats/untrusted with their bounds, the record a
// channel's indexes list for a file, the facts of its about.json and an entry of its depends (about.go).
//
// The package is a leaf: it imports internal/formats/untrusted, internal/formats/conda/version, errs and the standard library only, so
// that the format (its publish and a remote's fill) and its data port (the indexes) read a file and its record one way (Q-CONDA-23).
package condapkg

import (
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
)

// The bounds of CEP-26.
const (
	MaxNameLen     = 64
	MaxBuildLen    = 64
	MaxSubdirLen   = 32
	MaxFileNameLen = 211
)

// Noarch is the subdir of the packages that run on every platform.
const Noarch = "noarch"

// ValidName reports whether s is a package name: CEP-26's
// ^(([a-z0-9])|([a-z0-9_](?!_)))[._-]?([a-z0-9]+(\.|-|_|$))*$ with at most 64 characters. A first character, one optional separator,
// then runs of letters and digits, each ended by one separator or by the end; only a leading "_" may not be followed by a second one.
func ValidName(s string) bool {
	if s == "" || len(s) > MaxNameLen || !alnum(s[0]) && s[0] != '_' {
		return false
	}
	if s[0] == '_' && len(s) > 1 && s[1] == '_' {
		return false
	}
	i := 1
	if i < len(s) && separator(s[i]) {
		i++
	}
	for i < len(s) {
		if !alnum(s[i]) {
			return false
		}
		for i < len(s) && alnum(s[i]) {
			i++
		}
		if i < len(s) {
			if !separator(s[i]) {
				return false
			}
			i++
		}
	}
	return true
}

// ValidBuild reports whether s is a build string: CEP-26's ^[a-zA-Z0-9_\.+]+$ with at most 64 characters.
func ValidBuild(s string) bool {
	if s == "" || len(s) > MaxBuildLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !buildChar(c) {
			return false
		}
	}
	return true
}

// ValidSubdir reports whether s is a subdir: "noarch", or CEP-26's ^[a-z0-9]+-[a-z0-9]+$ with at most 32 characters. Any such subdir is
// taken, not only those conda knows: pixi knows more.
func ValidSubdir(s string) bool {
	if s == Noarch {
		return true
	}
	if len(s) > MaxSubdirLen {
		return false
	}
	dash := -1
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '-' && dash < 0:
			dash = i
		case !alnum(s[i]):
			return false
		}
	}
	return dash > 0 && dash < len(s)-1
}

func buildChar(c byte) bool {
	return alnum(c) || c >= 'A' && c <= 'Z' || c == '_' || c == '.' || c == '+'
}

func alnum(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

func separator(c byte) bool { return c == '.' || c == '-' || c == '_' }

// invalid is the refusal of a file Quader does not read as a conda package: 400 conda_invalid_package with the reason.
func invalid(format string, args ...any) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeCondaInvalidPackage, "The file is not a conda package Quader reads: "+fmt.Sprintf(format, args...)+".")
}

// ErrAnotherPath is under the refusal of a package that reads and belongs at another path than the one it came from.
var ErrAnotherPath = errors.New("conda: the package belongs at another path")

func elsewhere(format string, args ...any) *errs.Error {
	e := invalid(format, args...)
	e.Err = ErrAnotherPath
	return e
}

// quote keeps an attacker-chosen string from filling an error message.
func quote(s string) string {
	const max = 80
	if len(s) > max {
		s = Cut(s, max) + "..."
	}
	return fmt.Sprintf("%q", s)
}
