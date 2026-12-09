package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// qualifiedText rewrites the mentions in prose of a name that moved, from-package.Name or from/path.Name, to
// to-package.Name or to/path.Name: in the comments of the Go files (the code is the type checker's business) and, with
// -paths, in the Markdown pages. The names are the exported top-level names the to-package declares and the from-package
// does not, read from the files on disk after the move, so a second run finds nothing to rewrite, and the old names of
// those m.Export renamed, which take the new one; in the to-package's own comments a doc link [Old] becomes [New].
type qualifiedText struct {
	re, link         *regexp.Regexp
	renames          map[string]string
	fromBase, toBase string
	from, to         string
}

// newQualifiedText builds the rewrite of m, nil when the to-package declares nothing the from-package lacks.
func newQualifiedText(root, modPath string, m move) (*qualifiedText, error) {
	toNames, err := exportedNames(filepath.Join(root, filepath.FromSlash(m.To)))
	if err != nil || len(toNames) == 0 {
		return nil, err
	}
	fromNames, err := exportedNames(filepath.Join(root, filepath.FromSlash(m.From)))
	if err != nil {
		return nil, err
	}
	var names, olds []string
	for n := range toNames {
		if !fromNames[n] {
			names = append(names, regexp.QuoteMeta(n))
		}
	}
	renames := map[string]string{}
	for old, nn := range m.Export {
		if ast.IsExported(old) && !strings.Contains(old, ".") && toNames[nn] && !toNames[old] && !fromNames[old] {
			renames[old] = nn
			olds = append(olds, regexp.QuoteMeta(old))
		}
	}
	names = append(names, olds...)
	if len(names) == 0 {
		return nil, nil
	}
	sort.Strings(names)
	q := &qualifiedText{fromBase: path.Base(m.From), toBase: path.Base(m.To), from: m.From, to: m.To, renames: renames}
	if len(olds) > 0 {
		sort.Strings(olds)
		q.link = regexp.MustCompile(`\[(` + strings.Join(olds, "|") + `)\]`)
	}
	qual := `(?:` + regexp.QuoteMeta(modPath) + `/)?` + regexp.QuoteMeta(m.From) + `|` + regexp.QuoteMeta(q.fromBase)
	q.re = regexp.MustCompile(`(^|[^A-Za-z0-9_/.-])(` + qual + `)\.(` + strings.Join(names, "|") + `)([^A-Za-z0-9_]|$)`)
	return q, nil
}

// rewrite returns s with every mention rewritten and their number. A match takes the characters around it, so two mentions
// one character apart take two passes.
func (q *qualifiedText) rewrite(s string) (string, int) {
	n := 0
	for again := true; again; {
		again = false
		s = q.re.ReplaceAllStringFunc(s, func(match string) string {
			sm := q.re.FindStringSubmatch(match)
			qual := q.toBase
			if sm[2] != q.fromBase {
				qual = strings.TrimSuffix(sm[2], q.from) + q.to
			}
			name := sm[3]
			if nn, ok := q.renames[name]; ok {
				name = nn
			}
			n++
			again = true
			return sm[1] + qual + "." + name + sm[4]
		})
	}
	return s, n
}

// exportedNames are the exported top-level names of the non-test Go files of dir; none when dir does not exist.
func exportedNames(dir string) (map[string]bool, error) {
	files, err := goFiles(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	fset := token.NewFileSet()
	for _, p := range files {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, n := range topNames(file) {
			if n.recv == "" && ast.IsExported(n.name) {
				out[n.name] = true
			}
		}
	}
	return out, nil
}

// rewriteLinks rewrites the doc links of the to-package's own comments to a renamed name.
func (q *qualifiedText) rewriteLinks(s string) (string, int) {
	if q.link == nil {
		return s, 0
	}
	n := 0
	s = q.link.ReplaceAllStringFunc(s, func(match string) string {
		n++
		return "[" + q.renames[match[1:len(match)-1]] + "]"
	})
	return s, n
}

// rewriteComments rewrites the mentions in the comments of every Go file of the module.
func rewriteComments(root, modPath string, m move, w io.Writer) error {
	q, err := newQualifiedText(root, modPath, m)
	if err != nil || q == nil {
		return err
	}
	files, changed := 0, 0
	toDir := filepath.Join(root, filepath.FromSlash(m.To))
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		src, err := os.ReadFile(p) //nolint:gosec // a file of the checkout
		if err != nil {
			return err
		}
		local := q.link != nil && filepath.Dir(p) == toDir
		if !q.re.Match(src) && (!local || !q.link.Match(src)) {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, p, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		tf := fset.File(file.Pos())
		var out strings.Builder
		last, n := 0, 0
		for _, cg := range file.Comments {
			for _, c := range cg.List {
				start, end := tf.Offset(c.Pos()), tf.Offset(c.End())
				text, k := q.rewrite(string(src[start:end]))
				if local {
					var l int
					text, l = q.rewriteLinks(text)
					k += l
				}
				if k == 0 {
					continue
				}
				out.Write(src[last:start])
				out.WriteString(text)
				last, n = end, n+k
			}
		}
		if n == 0 {
			return nil
		}
		out.Write(src[last:])
		files++
		changed += n
		return os.WriteFile(p, []byte(out.String()), 0o644) //nolint:gosec // a file of the checkout, as git writes it
	})
	if err != nil {
		return err
	}
	if changed > 0 {
		logf(w, "%s -> %s: %d mentions in comments rewritten in %d files", m.From, m.To, changed, files)
	}
	return nil
}
