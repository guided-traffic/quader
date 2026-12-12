// Package names is the project name rule of the PyPI format (formats/pypi.md R-PYPI-003): which names are valid (the name format of
// packaging.python.org's name normalization specification, PEP 508) and the normalized name (PEP 503) that is a project's identity in
// Quader, so `Foo.Bar`, `foo_bar` and `FOO--bar` are one project, `foo-bar` (Q-PYPI-2).
//
// It is a leaf: it imports the standard library only.
package names

import (
	"errors"
	"fmt"
	"strings"
)

// MaxLength bounds a project name (R-PYPI-003).
const MaxLength = 214

// ErrInvalid is the error of a string that is not a valid project name.
var ErrInvalid = errors.New("not a valid Python project name")

// Check reports why name is not a valid project name, nil when it is: ASCII letters, digits, ".", "_" and "-", starting and ending
// with a letter or digit (`^([A-Z0-9]|[A-Z0-9][A-Z0-9._-]*[A-Z0-9])$` without regard to case), at most [MaxLength] bytes.
func Check(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: the name is empty", ErrInvalid)
	case len(name) > MaxLength:
		return fmt.Errorf("%w: the name is longer than %d characters", ErrInvalid, MaxLength)
	case !alnum(name[0]) || !alnum(name[len(name)-1]):
		return fmt.Errorf("%w: %q does not start and end with a letter or digit", ErrInvalid, name)
	}
	for i := 0; i < len(name); i++ {
		if c := name[i]; !alnum(c) && !separator(c) {
			return fmt.Errorf("%w: %q holds a character other than letters, digits, \".\", \"_\" and \"-\"", ErrInvalid, name)
		}
	}
	return nil
}

// Valid reports whether name is a valid project name.
func Valid(name string) bool { return Check(name) == nil }

// Normalize returns the normalized name of PEP 503: lowercase, every run of ".", "_" and "-" replaced by one "-"
// (`re.sub(r"[-_.]+", "-", name).lower()`). It does not check the name; [Parse] does both.
func Normalize(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	run := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		if separator(c) {
			if !run {
				b.WriteByte('-')
			}
			run = true
			continue
		}
		run = false
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Parse checks name and returns its normalized form.
func Parse(name string) (string, error) {
	if err := Check(name); err != nil {
		return "", err
	}
	return Normalize(name), nil
}

// Same reports whether a and b name one project: their normalized forms are equal.
func Same(a, b string) bool { return Normalize(a) == Normalize(b) }

func alnum(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func separator(c byte) bool { return c == '.' || c == '_' || c == '-' }
