package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/tools/go/ast/astutil"
	"golang.org/x/tools/imports"
)

// output is one file the move writes.
type output struct {
	dest     string
	src      []byte
	adds     map[string]string // import path -> local name to add
	check    map[string]bool   // import paths to drop when no longer used
	checkAll bool              // drop every import no longer used (a file declarations left or arrived in)
}

// write applies the recorded edits, writes the files and removes the files that moved. It returns the number of files written.
func (s *state) write() (int, error) {
	paths := make([]string, 0, len(s.files))
	for p, f := range s.files {
		if len(f.edits) > 0 || f.moved || len(f.extract) > 0 {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	var outs []*output
	byDest := map[string]*output{}
	var removed []string
	type pending struct {
		f                  *fileState
		ex                 extraction
		edits              []edit
		aliasTo, aliasFrom string
	}
	var chunks []pending
	for _, p := range paths {
		f := s.files[p]
		aliasTo, aliasFrom := s.alias(f, qualTo), s.alias(f, qualFrom)
		edits := sortedEdits(f.edits)
		if f.moved {
			name := s.toName
			if f.external {
				name += "_test"
			}
			edits = sortedEdits(append(edits, edit{start: f.nameSpan.start, end: f.nameSpan.end, text: name}))
		}
		spans := make([]span, len(f.extract))
		for i, ex := range f.extract {
			spans[i] = ex.span
			chunks = append(chunks, pending{f, ex, edits, aliasTo, aliasFrom})
		}
		main, quals := apply(f.src, 0, len(f.src), edits, spans, aliasTo, aliasFrom)
		o := &output{dest: p, src: main, adds: map[string]string{}, check: map[string]bool{s.fromPath: true, s.toPath: true}}
		o.checkAll = len(f.extract) > 0 || f.moved
		s.need(o, quals, aliasTo, aliasFrom)
		if f.moved {
			o.dest = filepath.Join(s.toDir, filepath.Base(p))
			removed = append(removed, p)
			if _, err := os.Stat(o.dest); err == nil {
				return 0, fmt.Errorf("%s exists already", rel(s.root, o.dest))
			}
		}
		if byDest[o.dest] != nil {
			return 0, fmt.Errorf("two files would be written to %s", rel(s.root, o.dest))
		}
		byDest[o.dest] = o
		outs = append(outs, o)
	}
	// The declarations that leave a file are appended to their destination: a file written above, a file of the checkout that
	// is not, or a new file that starts with the source's imports.
	for _, c := range chunks {
		x := byDest[c.ex.dest]
		if x == nil {
			x = &output{dest: c.ex.dest, adds: map[string]string{}, check: map[string]bool{}}
			if src, err := os.ReadFile(c.ex.dest); err == nil { //nolint:gosec // a Go file of the checkout
				x.src = src
			} else {
				x.src = s.newFileHeader(c.f, c.ex.side)
			}
			byDest[c.ex.dest] = x
			outs = append(outs, x)
		}
		x.checkAll = true
		for ip, local := range c.f.imports {
			if local != "_" && local != "." && ip != s.fromPath && ip != s.toPath {
				x.adds[ip] = local
			}
		}
		chunk, quals := apply(c.f.src, c.ex.start, c.ex.end, c.edits, nil, c.aliasTo, c.aliasFrom)
		x.src = append(append(x.src, '\n'), chunk...)
		s.need(x, quals, c.aliasTo, c.aliasFrom)
	}
	written := map[string]bool{}
	for _, o := range outs {
		written[o.dest] = true
	}
	for _, o := range outs {
		data, err := s.fixImports(o)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", rel(s.root, o.dest), err)
		}
		if err := os.MkdirAll(filepath.Dir(o.dest), 0o755); err != nil { //nolint:gosec // a package directory of the checkout, as git makes it
			return 0, err
		}
		if err := os.WriteFile(o.dest, data, 0o644); err != nil { //nolint:gosec // a source file of the checkout, as git writes it
			return 0, err
		}
	}
	for _, p := range removed {
		if !written[p] {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return 0, err
			}
		}
	}
	return len(outs), nil
}

// need records the imports an output's qualifiers take.
func (s *state) need(o *output, quals map[qualifier]bool, aliasTo, aliasFrom string) {
	if quals[qualTo] {
		o.adds[s.toPath] = aliasTo
	}
	if quals[qualFrom] {
		o.adds[s.fromPath] = aliasFrom
	}
}

// newFileHeader starts a new file that receives declarations leaving f: f's build constraint and the package clause of the
// side they go to. The imports of f are added by write and dropped by fixImports where the declarations do not use them.
func (s *state) newFileHeader(f *fileState, sd side) []byte {
	var b bytes.Buffer
	for _, line := range strings.Split(string(f.src[:f.nameSpan.start]), "\n") {
		if strings.HasPrefix(line, "//go:build ") {
			b.WriteString(line + "\n\n")
		}
	}
	name := s.toName
	if sd == sideStay {
		name = s.fromName
	}
	fmt.Fprintf(&b, "package %s\n", name)
	return b.Bytes()
}

// apply returns src[start:end] with the edits inside it applied and the spans in skip left out, and which qualifiers it used.
func apply(src []byte, start, end int, edits []edit, skip []span, aliasTo, aliasFrom string) ([]byte, map[qualifier]bool) {
	quals := map[qualifier]bool{}
	var b bytes.Buffer
	pos := start
	inSkip := func(off int) (span, bool) {
		for _, sp := range skip {
			if off >= sp.start && off < sp.end {
				return sp, true
			}
		}
		return span{}, false
	}
	emit := func(to int) {
		for pos < to {
			if sp, ok := inSkip(pos); ok {
				pos = sp.end
				continue
			}
			next := to
			for _, sp := range skip {
				if sp.start > pos && sp.start < next {
					next = sp.start
				}
			}
			b.Write(src[pos:next])
			pos = next
		}
	}
	for _, e := range edits {
		if e.start < start || e.end > end || e.start < pos {
			continue
		}
		if _, ok := inSkip(e.start); ok {
			continue
		}
		emit(e.start)
		prefix := ""
		switch e.qual {
		case qualTo:
			prefix = aliasTo
		case qualFrom:
			prefix = aliasFrom
		}
		if e.qual != qualNone {
			quals[e.qual] = true
			if e.dot {
				prefix += "."
			}
		}
		b.WriteString(prefix + e.text)
		pos = e.end
	}
	emit(end)
	return b.Bytes(), quals
}

// alias chooses the local name a file gives the package of a qualifier: the name it imports it under already, else the
// package's name, else a longer one, whichever no declaration at the places it is used shadows.
func (s *state) alias(f *fileState, q qualifier) string {
	ip, name := s.toPath, s.toName
	alt := s.m.Alias
	if alt == "" {
		alt = path.Base(path.Dir(s.m.To)) + s.toName
	}
	if q == qualFrom {
		ip, name, alt = s.fromPath, s.fromName, s.fromName+"pkg"
	}
	if local, ok := f.imports[ip]; ok && local != "_" && local != "." {
		return local
	}
	for _, cand := range []string{name, alt} {
		if s.free(f, q, ip, cand) {
			return cand
		}
	}
	return alt + "x"
}

// free reports whether a local name is free for the package ip at every place the file qualifies with it.
func (s *state) free(f *fileState, q qualifier, ip, cand string) bool {
	for other, local := range f.imports {
		if local == cand && other != ip {
			return false
		}
	}
	if f.lookup == nil {
		return true
	}
	for _, p := range f.qualPos[q] {
		obj := f.lookup(cand, p)
		if obj == nil {
			continue
		}
		if pn, ok := obj.(*types.PkgName); ok && pn.Imported().Path() == ip {
			continue
		}
		return false
	}
	return true
}

// fixImports adds the imports an output needs, drops those it no longer uses, formats it and groups its imports as goimports
// does with the module as the local prefix (.golangci.yml).
func (s *state) fixImports(o *output) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, o.dest, o.src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("the rewritten file does not parse: %w", err)
	}
	changed := false
	for ip, local := range o.adds {
		name := local
		if name == s.pkgName(ip) {
			name = ""
		}
		changed = astutil.AddNamedImport(fset, file, name, ip) || changed
	}
	for _, im := range slices.Clone(file.Imports) { // DeleteNamedImport shrinks file.Imports
		ip, _ := strconv.Unquote(im.Path.Value)
		if !o.checkAll && !o.check[ip] {
			continue
		}
		local, explicit := s.pkgName(ip), ""
		if im.Name != nil {
			local, explicit = im.Name.Name, im.Name.Name
		}
		if local == "_" || local == "." || uses(file, local) {
			continue
		}
		astutil.DeleteNamedImport(fset, file, explicit, ip)
		changed = true
	}
	if changed {
		// One import left of a changed block is written without parentheses, as gofmt users write it.
		for _, d := range file.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT && len(g.Specs) == 1 && g.Lparen.IsValid() {
				g.Lparen, g.Rparen = token.NoPos, token.NoPos
			}
		}
	}
	var b bytes.Buffer
	if err := format.Node(&b, fset, file); err != nil {
		return nil, err
	}
	importsMu.Lock()
	defer importsMu.Unlock()
	imports.LocalPrefix = s.modPath
	return imports.Process(o.dest, b.Bytes(), &imports.Options{Comments: true, TabIndent: true, TabWidth: 8, FormatOnly: true})
}

// importsMu guards imports.LocalPrefix, a package variable of x/tools that Process reads: two runs in one process (the parallel
// cases of TestFixtures) must not set it under each other.
var importsMu sync.Mutex

// pkgName is the package name of an import path: the to- and the from-package's own, else what a loaded package named it, else
// a guess from the path.
func (s *state) pkgName(ip string) string {
	switch ip {
	case s.toPath:
		return s.toName
	case s.fromPath:
		return s.fromName
	}
	if n, ok := s.pkgNames[ip]; ok {
		return n
	}
	return guessName(ip)
}

// uses reports whether a file selects from the name local (local.X).
func uses(file *ast.File, local string) bool {
	used := false
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == local {
				used = true
			}
		}
		return !used
	})
	return used
}
