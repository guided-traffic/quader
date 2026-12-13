// Package gomodfile reads the facts of a module's go.mod (formats/go.md R-GO-005): its module path, the `go` and `toolchain` lines, the
// requirements, the retractions with their rationale and the `Deprecated:` comment of the `module` line. The file is parsed by
// golang.org/x/mod/modfile in its lax mode, as the go command reads the go.mod of a dependency: a directive it does not know is passed
// over, a malformed known one refuses the file. The package also writes the go.mod the go command synthesizes for a module without one
// and computes the `h1:` hash of a go.mod (golang.org/x/mod/sumdb/dirhash).
//
// It is a leaf: it imports golang.org/x/mod and the standard library only, so that a publish, a fill and the screens read a go.mod one
// way.
package gomodfile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/sumdb/dirhash"
)

// MaxBytes is the largest go.mod a module zip may hold (golang.org/x/mod/zip.MaxGoMod, 16 MiB).
const MaxBytes = 16 << 20

// Name is the name of the file at a module's root, the one file whose hash is a version's go.mod hash.
const Name = "go.mod"

// ErrInvalid is under every error of a go.mod the go command would not read.
var ErrInvalid = errors.New("not a valid go.mod")

// File is what is kept of a go.mod.
type File struct {
	// Module is the path of the `module` line.
	Module string
	// Deprecated is the text of the `Deprecated:` paragraph of the comment on the `module` line, "" for a module that is not deprecated.
	Deprecated string
	// Go is the version of the `go` line (`1.23.4`), "" for none.
	Go string
	// Toolchain is the name of the `toolchain` line (`go1.24.1`), "" for none.
	Toolchain string
	// Requires are the `require` lines in the order of the file.
	Requires []Require
	// Retracts are the `retract` lines in the order of the file.
	Retracts []Retract
}

// Require is one `require` line.
type Require struct {
	Path, Version string
	// Indirect is the line's `// indirect` comment.
	Indirect bool
}

// Retract is one `retract` line: the closed interval of versions it retracts (Low = High for one version) and its rationale, the
// comment on the line or its block.
type Retract struct {
	Low, High, Rationale string
}

// Parse reads a go.mod with modfile.ParseLax. A file larger than MaxBytes, a file modfile refuses and a file without a `module` line
// are ErrInvalid.
func Parse(data []byte) (*File, error) {
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("%w: larger than %d bytes", ErrInvalid, MaxBytes)
	}
	mf, err := modfile.ParseLax(Name, data, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, firstLine(err.Error()))
	}
	if mf.Module == nil || mf.Module.Mod.Path == "" {
		return nil, fmt.Errorf("%w: it has no module line", ErrInvalid)
	}
	f := &File{Module: mf.Module.Mod.Path, Deprecated: mf.Module.Deprecated, Toolchain: toolchain(mf)}
	if mf.Go != nil {
		f.Go = mf.Go.Version
	}
	for _, r := range mf.Require {
		f.Requires = append(f.Requires, Require{Path: r.Mod.Path, Version: r.Mod.Version, Indirect: r.Indirect})
	}
	for _, r := range mf.Retract {
		f.Retracts = append(f.Retracts, Retract{Low: r.Low, High: r.High, Rationale: r.Rationale})
	}
	return f, nil
}

// toolchain reads the `toolchain` line, which the lax parse passes over as a main module's directive: the first line of the verb with
// one argument of modfile.ToolchainRE's form.
func toolchain(mf *modfile.File) string {
	for _, s := range mf.Syntax.Stmt {
		if l, ok := s.(*modfile.Line); ok && len(l.Token) == 2 && l.Token[0] == "toolchain" && modfile.ToolchainRE.MatchString(l.Token[1]) {
			return l.Token[1]
		}
	}
	return ""
}

// Synthesize is the go.mod of a module whose zip holds none, as the go command writes it: the `module` line and a newline.
func Synthesize(modulePath string) []byte {
	return []byte("module " + modfile.AutoQuote(modulePath) + "\n")
}

// Hash is the `h1:` hash of a version's go.mod, the line `<module> <version>/go.mod h1:…` of go.sum: dirhash.Hash1 over the one file
// Name.
func Hash(data []byte) (string, error) {
	return dirhash.Hash1([]string{Name}, func(string) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	})
}

// firstLine is the first line of an error of modfile, which lists one line per error.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
