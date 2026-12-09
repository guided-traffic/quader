package main

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// rewritePaths rewrites, in the Markdown pages of the repository, every mention of a file that moved whole from m.From to m.To
// (a link or a path in text) to its new path: a file of m.To whose name m.Files matches and that m.From no longer has. A file
// that declarations only left (m.Decls) keeps its path. It also rewrites the mentions of a moved name (from.Name or
// from/path.Name, see qualifiedText), and the text of a link to a moved file that names the from-package or the file's old
// path or a tail of it (internal/blob, blob/objects.go) names the new one. The project plan (docs/projektplan) is left as it
// is: it records what was planned against the tree of its day. Run after the move; a second run changes nothing.
func rewritePaths(root, modPath string, m move, w io.Writer) error {
	re, bases, err := movedFiles(root, m)
	if err != nil {
		return err
	}
	texts := linkTexts(m, bases)
	q, err := newQualifiedText(root, modPath, m)
	if err != nil {
		return err
	}
	if re == nil && q == nil {
		return nil
	}
	files, changed, names, labels := 0, 0, 0, 0
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (skipDir(d.Name()) || rel(root, p) == "docs/projektplan") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".md") {
			return nil
		}
		data, err := os.ReadFile(p) //nolint:gosec // a page of the checkout
		if err != nil {
			return err
		}
		n, k, out := 0, 0, string(data)
		if re != nil {
			// A match takes the character after the path, so two mentions one character apart take two passes.
			for again := true; again; {
				again = false
				out = re.ReplaceAllStringFunc(out, func(match string) string {
					n++
					again = true
					return strings.Replace(match, m.From+"/", m.To+"/", 1)
				})
			}
		}
		if q != nil {
			out, k = q.rewrite(out)
		}
		out, l := texts.rewrite(out)
		if n+k+l == 0 {
			return nil
		}
		files++
		changed += n
		names += k
		labels += l
		return os.WriteFile(p, []byte(out), 0o644) //nolint:gosec // a page of the checkout, as git writes it
	})
	if err != nil {
		return err
	}
	logf(w, "%s -> %s: %d mentions of %d moved files, %d of moved names and %d link texts rewritten in %d pages", m.From, m.To, changed,
		len(bases), names, labels, files)
	return nil
}

// linkText rewrites the text of a Markdown link to a moved file, once its target is the new path.
type linkText struct {
	m      move
	moved  map[string]bool // the base names of the files that moved whole
	link   *regexp.Regexp
	active bool
}

// linkTexts builds the rewrite of the link texts of the files of bases.
func linkTexts(m move, bases []string) linkText {
	t := linkText{m: m, moved: map[string]bool{}, link: regexp.MustCompile("\\[(`?)([^]`\n]+)(`?)\\]\\(([^)\\s]+)\\)")}
	for _, b := range bases {
		t.moved[b] = true
	}
	t.active = len(bases) > 0
	return t
}

// rewrite returns s with the link texts rewritten and their number.
func (t linkText) rewrite(s string) (string, int) {
	if !t.active {
		return s, 0
	}
	n := 0
	s = t.link.ReplaceAllStringFunc(s, func(match string) string {
		sm := t.link.FindStringSubmatch(match)
		target := strings.SplitN(sm[4], "#", 2)[0]
		base := path.Base(target)
		if !t.moved[base] || !strings.HasSuffix(target, "/"+t.m.To+"/"+base) {
			return match
		}
		text, old := sm[2], t.m.From+"/"+base
		var nt string
		switch {
		case text == t.m.From:
			nt = t.m.To
		case strings.Contains(text, "/") && (text == old || strings.HasSuffix(old, "/"+text)):
			prefix := strings.TrimSuffix(old, text)
			nt = strings.TrimPrefix(t.m.To+"/"+base, prefix)
		default:
			return match
		}
		n++
		return "[" + sm[1] + nt + sm[3] + "](" + sm[4] + ")"
	})
	return s, n
}

// movedFiles returns the pattern of a mention of a file that moved whole and the base names of those files; a nil pattern for
// none.
func movedFiles(root string, m move) (*regexp.Regexp, []string, error) {
	s := &state{m: m}
	toFiles, err := goFiles(filepath.Join(root, filepath.FromSlash(m.To)))
	if err != nil {
		return nil, nil, err
	}
	var bases []string
	for _, p := range toFiles {
		b := filepath.Base(p)
		if !s.matches(b) {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(m.From), b)); err == nil {
			continue
		}
		bases = append(bases, b)
	}
	if len(bases) == 0 {
		return nil, nil, nil
	}
	sort.Strings(bases)
	quoted := make([]string, len(bases))
	for i, b := range bases {
		quoted[i] = regexp.QuoteMeta(b)
	}
	re := regexp.MustCompile(`(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(m.From) + `/(` + strings.Join(quoted, "|") + `)([^A-Za-z0-9_-]|$)`)
	return re, bases, nil
}
