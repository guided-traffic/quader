package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

// side is where a piece of code ends up: in the from-package, in the to-package, or in another package.
type side int

const (
	sideOutside side = iota
	sideStay
	sideTo
)

// span is a byte range of a file.
type span struct{ start, end int }

// extraction is a declaration that leaves its file: into the to-package (a named declaration of a file that stays) or back into
// a file of the from-package (a kept declaration of a file that moves).
type extraction struct {
	span
	dest string // absolute path of the file it is appended to
	side side
}

// qualifier names the package an edit is qualified with; the import's local name is chosen per file at the end.
type qualifier int

const (
	qualNone qualifier = iota
	qualFrom
	qualTo
)

// edit replaces src[start:end] with text; with qual set, the file's local name of that package comes first, followed by a
// dot when dot is set.
type edit struct {
	start, end int
	text       string
	qual       qualifier
	dot        bool
}

// fileState is what a move does to one Go file.
type fileState struct {
	path     string // absolute path of the file as it is
	src      []byte
	pkgName  string // the package clause's name
	external bool   // an external test package (name_test)
	moved    bool   // the whole file moves to the to-package
	extract  []extraction
	edits    []edit
	// qualPos are the positions where a qualifier is inserted, per qualifier, for the choice of a local name that no
	// declaration at that position shadows; lookup resolves a name at a position in the file's package, nil without types.
	qualPos   map[qualifier][]token.Pos
	lookup    func(name string, pos token.Pos) types.Object
	imports   map[string]string // import path -> local name, as the file has it
	nameSpan  span              // the package clause's name
	processed bool
	fromDone  bool // a file of the from-package: moved and extract are known
}

// state is one move over the module.
type state struct {
	root, modPath string
	m             move
	fromPath      string // import path of the from-package
	toPath        string
	fromName      string // package name of the from-package
	toName        string
	fromDir       string // absolute
	toDir         string

	moved    map[string]bool // every name that moves, exported or not
	staying  map[string]bool // the from-package's top-level names that stay
	files    map[string]*fileState
	problems []string
	pkgNames map[string]string // import path -> package name, from every loaded package
	// declKey names the declaration at a position of the from-package ("name" or "Type.member"), for m.Export.
	declKey map[string]map[int]string
	// renamed are the declarations of m.Export that were found.
	renamed map[string]bool
}

// run applies one move and reports what it did to w.
func run(root, modPath string, m move, w io.Writer) error {
	s := &state{
		root: root, modPath: modPath, m: m,
		fromPath: modPath + "/" + m.From, toPath: modPath + "/" + m.To,
		fromDir: filepath.Join(root, filepath.FromSlash(m.From)), toDir: filepath.Join(root, filepath.FromSlash(m.To)),
		toName: path.Base(m.To), moved: map[string]bool{}, staying: map[string]bool{}, files: map[string]*fileState{},
		pkgNames: map[string]string{}, declKey: map[string]map[int]string{}, renamed: map[string]bool{},
	}
	if err := s.scanDecls(); err != nil {
		return err
	}
	if len(s.moved) == 0 {
		return fmt.Errorf("no declaration matches %v %v in %s or %s", m.Files, m.Decls, m.From, m.To)
	}
	if err := s.prepareFromDir(); err != nil {
		return err
	}
	dirs, err := s.candidateDirs()
	if err != nil {
		return err
	}
	if err := s.loadAndVisit(dirs); err != nil {
		return err
	}
	if err := s.visitUnloaded(dirs); err != nil {
		return err
	}
	changed, err := s.write()
	if err != nil {
		return err
	}
	logf(w, "%s -> %s: %d names, %d files written", m.From, m.To, len(s.moved), changed)
	if err := rewriteComments(root, modPath, m, w); err != nil {
		return err
	}
	sort.Strings(s.problems)
	for _, p := range slices.Compact(s.problems) {
		logf(w, "  needs a hand edit: %s", p)
	}
	return nil
}

// goFiles lists the .go files of a directory, not of its subdirectories.
func goFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
}

func (s *state) matches(base string) bool {
	for _, g := range s.m.Files {
		if ok, _ := path.Match(g, base); ok {
			return true
		}
	}
	return false
}

// scanDecls finds the names that move and those that stay, from the syntax of the from- and the to-package's directories, so
// that every file counts whatever its build constraints. A name the to-package already declares in a file the patterns match,
// or as one of the named declarations, moved on an earlier run: it counts as moved, so the uses a later branch added are
// qualified too.
func (s *state) scanDecls() error {
	fset := token.NewFileSet()
	fromFiles, err := goFiles(s.fromDir)
	if err != nil {
		return err
	}
	named := map[string]bool{}
	for _, d := range s.m.Decls {
		named[d] = true
	}
	found := map[string]bool{}
	for _, f := range fromFiles {
		file, err := parser.ParseFile(fset, f, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if name := file.Name.Name; !strings.HasSuffix(name, "_test") {
			s.fromName = name
		}
		moving := s.matches(filepath.Base(f))
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil {
				continue // a method is no name of the package; it goes with its type
			}
			names := declNames(d)
			hit, kept := 0, 0
			for _, n := range names {
				if named[n] {
					hit++
					found[n] = true
				}
				if _, ok := s.m.Keep[n]; ok {
					kept++
					found["keep:"+n] = true
				}
			}
			// A group of which only some names are asked for stays whole; prepareFromDir reports it.
			moves := (moving && kept == 0) || (hit > 0 && hit == len(names))
			for _, n := range names {
				if moves {
					s.moved[n] = true
				} else {
					s.staying[n] = true
				}
			}
		}
	}
	toDecl, err := s.scanToDecls(fset, named, found)
	if err != nil {
		return err
	}
	if s.fromName == "" {
		s.fromName = path.Base(s.m.From)
	}
	for _, d := range s.m.Decls {
		if !found[d] {
			return fmt.Errorf("-decls names %s, which neither %s nor %s declares", d, s.m.From, s.m.To)
		}
	}
	// On a branch rebased onto the split, a name m.Export renamed is declared under its new name in the to-package only: a
	// use of the old name moves there and takes the new one.
	for old, nn := range s.m.Export {
		if !strings.Contains(old, ".") && !s.moved[old] && !s.staying[old] && toDecl[nn] {
			s.moved[old] = true
		}
	}
	for n := range s.moved {
		if s.staying[n] {
			return fmt.Errorf("%s is declared in a file that moves and in one that stays", n)
		}
	}
	return nil
}

// scanToDecls reads the to-package's top-level names: those of a file that matches or that m.Decls names are moved (and
// found), unless the from-package declares the name too. It returns every top-level name the to-package declares.
func (s *state) scanToDecls(fset *token.FileSet, named, found map[string]bool) (map[string]bool, error) {
	toFiles, err := goFiles(s.toDir)
	if err != nil {
		return nil, err
	}
	toDecl := map[string]bool{}
	for _, f := range toFiles {
		file, err := parser.ParseFile(fset, f, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		if !strings.HasSuffix(file.Name.Name, "_test") {
			s.toName = file.Name.Name
		}
		for _, n := range topNames(file) {
			if n.recv != "" {
				continue
			}
			toDecl[n.name] = true
			if s.matches(filepath.Base(f)) || named[n.name] {
				found[n.name] = true
				// After the split each package may declare a name of its own (a test helper copied to both sides):
				// the from-package's uses of it are its own and stay unqualified.
				if !s.staying[n.name] {
					s.moved[n.name] = true
				}
			}
		}
	}
	return toDecl, nil
}

type topName struct{ name, recv string }

// topNames lists the top-level names of a file; a method carries its receiver's base type and is named Type.Method.
func topNames(f *ast.File) []topName {
	var out []topName
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				out = append(out, topName{name: d.Name.Name})
			} else if t := recvType(d); t != "" {
				out = append(out, topName{name: t + "." + d.Name.Name, recv: t})
			}
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.TypeSpec:
					out = append(out, topName{name: sp.Name.Name})
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						if n.Name != "_" {
							out = append(out, topName{name: n.Name})
						}
					}
				}
			}
		}
	}
	return out
}

// declNames are the names a top-level declaration declares; a method counts as its receiver's type.
func declNames(d ast.Decl) []string {
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil {
			return []string{d.Name.Name}
		}
		return []string{recvType(d)}
	case *ast.GenDecl:
		if d.Tok == token.IMPORT {
			return nil
		}
		var out []string
		for _, n := range topNames(&ast.File{Decls: []ast.Decl{d}}) {
			out = append(out, n.name)
		}
		return out
	}
	return nil
}

// recvType is the base type name of a method's receiver.
func recvType(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return ""
	}
	t := d.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.ParenExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// prepareFromDir finds, before any visit, which files of the from-package move whole and which declarations leave a file
// (a named declaration out of a file that stays, a kept one out of a file that moves), so that the side of every position of
// the from-package is known before a use is looked at; and it indexes the declarations m.Export renames.
func (s *state) prepareFromDir() error {
	files, err := goFiles(s.fromDir)
	if err != nil {
		return err
	}
	named := map[string]bool{}
	for _, d := range s.m.Decls {
		named[d] = true
	}
	for _, p := range files {
		f, err := s.file(p)
		if err != nil {
			return err
		}
		f.fromDone = true
		f.moved = s.matches(filepath.Base(p))
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, p, f.src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		tf := fset.File(file.Pos())
		s.indexDecls(p, tf, file)
		for _, d := range file.Decls {
			ex, ok := s.extractionOf(p, f, tf, d, named)
			if ok {
				f.extract = append(f.extract, ex)
			}
		}
	}
	return nil
}

// extractionOf returns the extraction of a top-level declaration, if it leaves its file.
func (s *state) extractionOf(p string, f *fileState, tf *token.File, d ast.Decl, named map[string]bool) (extraction, bool) {
	names := declNames(d)
	if len(names) == 0 {
		return extraction{}, false
	}
	var dest string
	var sd side
	if f.moved {
		file, ok := s.m.Keep[names[0]]
		if !ok {
			return extraction{}, false
		}
		dest, sd = filepath.Join(s.fromDir, file), sideStay
	} else {
		hit := 0
		for _, n := range names {
			if named[n] {
				hit++
			}
		}
		switch {
		case hit == 0:
			return extraction{}, false
		case hit < len(names):
			s.problems = append(s.problems, fmt.Sprintf("%s: a declaration group holds %v, of which only some move; split the group", s.pos(f, tf.Offset(d.Pos())), names))
			return extraction{}, false
		}
		dest, sd = filepath.Join(s.toDir, filepath.Base(p)), sideTo
	}
	start := d.Pos()
	if doc := declDoc(d); doc != nil {
		start = doc.Pos()
	}
	return extraction{span: lineSpan(f.src, tf.Offset(start), tf.Offset(d.End())), dest: dest, side: sd}, true
}

// indexDecls records the key of every declaration of a file of the from-package that m.Export can name: a top-level name, a
// method and a field of a named struct type, by the offset of its name.
func (s *state) indexDecls(p string, tf *token.File, file *ast.File) {
	if len(s.m.Export) == 0 {
		return
	}
	idx := map[int]string{}
	s.declKey[p] = idx
	put := func(id *ast.Ident, key string) { idx[tf.Offset(id.Pos())] = key }
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				put(d.Name, d.Name.Name)
			} else {
				put(d.Name, recvType(d)+"."+d.Name.Name)
			}
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						put(n, n.Name)
					}
				case *ast.TypeSpec:
					put(sp.Name, sp.Name.Name)
					if st, ok := sp.Type.(*ast.StructType); ok {
						for _, fl := range st.Fields.List {
							for _, n := range fl.Names {
								put(n, sp.Name.Name+"."+n.Name)
							}
						}
					}
				}
			}
		}
	}
}

func declDoc(d ast.Decl) *ast.CommentGroup {
	switch d := d.(type) {
	case *ast.FuncDecl:
		return d.Doc
	case *ast.GenDecl:
		return d.Doc
	}
	return nil
}

// movedRename returns the new name m.Export gives a top-level name that moves.
func (s *state) movedRename(name string) (string, bool) {
	if !s.moved[name] {
		return "", false
	}
	nn, ok := s.m.Export[name]
	return nn, ok
}

// lineSpan widens a byte range to whole lines, its line end included.
func lineSpan(src []byte, start, end int) span {
	for start > 0 && src[start-1] != '\n' {
		start--
	}
	for end < len(src) && src[end] != '\n' {
		end++
	}
	if end < len(src) {
		end++
	}
	return span{start, end}
}

// skipDir reports the directories no package of the module lives in.
func skipDir(name string) bool {
	return name == "testdata" || name == "node_modules" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// candidateDirs are the directories of the from- and the to-package and of every file that imports either: the only files a
// move can change. Imports are read from the syntax, so a file counts whatever its build constraints.
func (s *state) candidateDirs() ([]string, error) {
	set := map[string]bool{s.fromDir: true}
	if _, err := os.Stat(s.toDir); err == nil {
		set[s.toDir] = true
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != s.root && (skipDir(d.Name()) || isModule(p)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", p, err)
		}
		for _, im := range f.Imports {
			if ip, _ := strconv.Unquote(im.Path.Value); ip == s.fromPath || ip == s.toPath {
				set[filepath.Dir(p)] = true
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	dirs := make([]string, 0, len(set))
	for d := range set {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return dirs, nil
}

// isModule reports a directory with a go.mod of its own: another module, which this one does not build.
func isModule(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "go.mod"))
	return err == nil
}

// loadConfig is one set of build constraints the packages are type-checked under. Together the sets reach every file of the
// repository: the plain build, Linux with the tags of the linter (make lint), and Linux with the remaining tags.
type loadConfig struct {
	goos string
	tags string
}

func loadConfigs() []loadConfig {
	return []loadConfig{
		{},
		{goos: "linux", tags: "integration,e2e,compat,chart,ociconformance"},
		{goos: "linux", tags: "integration,measure,e2etestkeys,drainfixture,race"},
	}
}

// loadAndVisit type-checks the candidate packages under each configuration and visits every file the first time one of them
// includes it.
func (s *state) loadAndVisit(dirs []string) error {
	patterns := make([]string, 0, len(dirs))
	for _, d := range dirs {
		patterns = append(patterns, "./"+rel(s.root, d))
	}
	for _, c := range loadConfigs() {
		env := os.Environ()
		if c.goos != "" {
			env = append(env, "GOOS="+c.goos)
		}
		var flags []string
		if c.tags != "" {
			flags = []string{"-tags=" + c.tags}
		}
		cfg := &packages.Config{
			Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax |
				packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports,
			Dir: s.root, Env: env, BuildFlags: flags, Tests: true,
		}
		pkgs, err := packages.Load(cfg, patterns...)
		if err != nil {
			return err
		}
		for _, p := range pkgs {
			if p.Types != nil {
				for _, im := range p.Types.Imports() {
					s.pkgNames[im.Path()] = im.Name()
				}
			}
		}
		for _, p := range pkgs {
			for i, f := range p.Syntax {
				if i >= len(p.CompiledGoFiles) {
					break
				}
				name := p.CompiledGoFiles[i]
				if !strings.HasPrefix(name, s.root+string(filepath.Separator)) {
					continue
				}
				fsx, err := s.file(name)
				if err != nil {
					return err
				}
				if fsx.processed {
					continue
				}
				fsx.processed = true
				s.visitTyped(p, f, fsx)
			}
		}
	}
	return nil
}

// file returns the state of a file, reading it the first time.
func (s *state) file(p string) (*fileState, error) {
	if f, ok := s.files[p]; ok {
		return f, nil
	}
	src, err := os.ReadFile(p) //nolint:gosec // a Go file of the checkout the move reads
	if err != nil {
		return nil, err
	}
	f := &fileState{path: p, src: src, qualPos: map[qualifier][]token.Pos{}, imports: map[string]string{}}
	s.files[p] = f
	return f, nil
}

// fileSide is the side of a file as a whole: its directory and whether it moves.
func (s *state) fileSide(f *fileState) side {
	switch filepath.Dir(f.path) {
	case s.toDir:
		return sideTo
	case s.fromDir:
		if f.moved {
			return sideTo
		}
		return sideStay
	}
	return sideOutside
}

// sideAt is the side of a position of a file: a declaration that leaves its file is on the side it goes to.
func (s *state) sideAt(f *fileState, off int) side {
	for _, ex := range f.extract {
		if off >= ex.start && off < ex.end {
			return ex.side
		}
	}
	return s.fileSide(f)
}

// prepare reads what a visit of a file needs from its syntax: the package clause and the local names of its imports.
func (s *state) prepare(fset *token.FileSet, file *ast.File, f *fileState) {
	tf := fset.File(file.Pos())
	f.pkgName = file.Name.Name
	f.external = strings.HasSuffix(f.pkgName, "_test")
	f.nameSpan = span{tf.Offset(file.Name.Pos()), tf.Offset(file.Name.End())}
	for _, im := range file.Imports {
		ip, _ := strconv.Unquote(im.Path.Value)
		if im.Name != nil {
			f.imports[ip] = im.Name.Name
		} else {
			f.imports[ip] = s.pkgName(ip)
		}
	}
}

// guessName is the package name of an import path no loaded package names: its last element without a major version.
func guessName(ip string) string {
	b := path.Base(ip)
	if strings.HasPrefix(b, "v") && len(b) > 1 && strings.Trim(b[1:], "0123456789") == "" {
		b = path.Base(path.Dir(ip))
	}
	if i := strings.IndexAny(b, ".-"); i >= 0 {
		b = b[:i]
	}
	return b
}

func rel(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

func (s *state) pos(f *fileState, off int) string {
	line := 1 + strings.Count(string(f.src[:off]), "\n")
	return fmt.Sprintf("%s:%d", rel(s.root, f.path), line)
}

// sortedEdits returns a file's edits in the order of their offsets, an insertion before a replacement at the same offset,
// without duplicates.
func sortedEdits(es []edit) []edit {
	out := slices.Clone(es)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].start != out[j].start {
			return out[i].start < out[j].start
		}
		return out[i].end < out[j].end
	})
	return slices.CompactFunc(out, func(a, b edit) bool { return a == b })
}
