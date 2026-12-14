// Package moduledoc reads what a Terraform module archive documents (formats/terraform.md R-TF-022, Q-TF-70, Q-TF-88): the README of the
// module's root and of each of its views, the submodules (modules/<name>) and examples (examples/<name>) that the public registries show
// and that a client addresses with "//modules/<name>" after the module's source. In each directory the README is README.md first, then
// the other spellings in the order Helm ranks a chart's (README.markdown and README.txt, then README), the case of the name ignored. A
// README anywhere else is no view's.
//
//	archive.tar.gz                      root ""                       root "infra/network" (a remote's module of a subdirectory)
//	├── README.md                       the module's, rank 3           no view's
//	├── readme.txt                      only without a README.md       no view's
//	├── modules/vpc/README.md           the view modules/vpc           no view's
//	├── examples/basic/README.md        the view examples/basic        no view's
//	├── modules/vpc/docs/README.md      no view's: below a view        no view's
//	└── infra/network/README.md         no view's                      the module's
//
// The module's root is the archive's root for an archive Terraform and OpenTofu unpack as a registry module, and the subdirectory a
// remote's download answer names for a module of a GitHub subdirectory (Q-TF-89): the stored archive is the whole repository there.
// A text is cut at rows.MaxReadmeBytes, made valid UTF-8 and ended at a NUL; an empty one is none. The renderer of the package screens
// sanitizes it when it is shown (R-UI-008). The archives are read through the bounded readers of internal/formats/untrusted and nothing
// is unpacked. It is a leaf the format (the publish and a remote's fill read it in the pass that checks the archive) and its data port
// (the job terraform-reindex reads it from the stored archive) share; it imports only internal/formats/untrusted, the format's rows and
// the standard library.
package moduledoc

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Limits are the bounds of a pass over a module archive (R-TF-004): a module is small, a pass inflates at most 1 GiB, and no entry is
// read into memory beyond the README's bound. The format declares them as its own, so a publish, a fill and the reindex read one way.
var Limits = untrusted.Limits{Entries: 10_000, Ratio: 100, StreamBytes: 1 << 30}

// Rank orders the names of a README at the module's root: 3 for README.md, 2 for README.markdown and README.txt, 1 for README, 0 for any
// other name and for every name below the root. name is relative to the archive's root; a leading "./", as tar writes it, is dropped.
func Rank(name string) int {
	name = strings.TrimPrefix(name, "./")
	if strings.Contains(name, "/") {
		return 0
	}
	switch strings.ToLower(name) {
	case "readme.md":
		return 3
	case "readme.markdown", "readme.txt":
		return 2
	case "readme":
		return 1
	}
	return 0
}

// Finder keeps the best README of one directory over a walk: names are relative to that directory.
type Finder struct {
	best rows.Readme
	rank int
}

// Wants reports whether the regular file name is a README of the directory that outranks the one the finder holds.
func (f *Finder) Wants(name string) bool { return Rank(name) > f.rank }

// Take reads a file Wants: read copies the whole entry to the writer it is handed, so that a bounded reader sees every byte of it; the
// finder keeps the first rows.MaxReadmeBytes. An error of read is returned as it is; an empty text changes nothing.
func (f *Finder) Take(name string, read func(io.Writer) error) error {
	c := &capped{}
	if err := read(c); err != nil {
		return err
	}
	if text := Text(c.buf, c.cut); text != "" {
		f.best, f.rank = rows.Readme{File: strings.TrimPrefix(name, "./"), Text: text}, Rank(name)
	}
	return nil
}

// Readme is the README found; the zero value for none.
func (f *Finder) Readme() rows.Readme { return f.best }

// Collector keeps what one walk over a module archive documents: the README of the module's root and of each view below it. Views are
// kept in the order the archive first names them, at most rows.MaxModuleViews.
type Collector struct {
	root  string
	top   Finder
	order []string
	views map[string]*Finder
}

// NewCollector collects the documentation of the module at root, a directory of the archive without a "/" at either end: "" for the
// archive's root.
func NewCollector(root string) *Collector {
	return &Collector{root: strings.Trim(root, "/"), views: map[string]*Finder{}}
}

// ViewOf splits an entry's name into the view it documents and its name within that view's directory: view "" is the module's root.
// ok is false for an entry outside the module's root and for one below a view's directory.
func (c *Collector) ViewOf(name string) (view, rest string, ok bool) {
	name = strings.TrimPrefix(name, "./")
	if c.root != "" {
		var found bool
		if name, found = strings.CutPrefix(name, c.root+"/"); !found {
			return "", "", false
		}
	}
	seg := strings.Split(name, "/")
	switch {
	case len(seg) == 1:
		return "", name, true
	case len(seg) == 3 && (seg[0] == "modules" || seg[0] == "examples") && validViewName(seg[1]):
		return seg[0] + "/" + seg[1], seg[2], true
	}
	return "", "", false
}

// validViewName is a directory name a view keeps: 1 to 64 ASCII letters, digits, ".", "-" and "_", neither "." nor "..", the grammar a
// client's "//modules/<name>" passes through both clients as it is written.
func validViewName(s string) bool {
	if s == "" || len(s) > 64 || s == "." || s == ".." {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// finder is the finder of a view, created for a view the archive names while fewer than rows.MaxModuleViews are kept; nil past it.
func (c *Collector) finder(view string) *Finder {
	if view == "" {
		return &c.top
	}
	if f, ok := c.views[view]; ok {
		return f
	}
	if len(c.order) == rows.MaxModuleViews {
		return nil
	}
	f := &Finder{}
	c.views[view] = f
	c.order = append(c.order, view)
	return f
}

// Wants reports whether the regular file name is a README of the module's root or of a view that outranks the one held for it.
func (c *Collector) Wants(name string) bool {
	view, rest, ok := c.ViewOf(name)
	if !ok || Rank(rest) == 0 {
		return false
	}
	f := c.finder(view)
	return f != nil && f.Wants(rest)
}

// Take reads a file Wants, as [Finder.Take] does.
func (c *Collector) Take(name string, read func(io.Writer) error) error {
	view, rest, ok := c.ViewOf(name)
	f := c.finder(view)
	if !ok || f == nil {
		return read(io.Discard)
	}
	return f.Take(rest, read)
}

// Module is what the walk found: the root's README, and each view with a README in the order of their paths.
func (c *Collector) Module() Module {
	m := Module{Readme: c.top.Readme()}
	for _, view := range c.order {
		if r := c.views[view].Readme(); r.File != "" {
			m.Views = append(m.Views, rows.ModuleView{Path: view, Readme: r})
		}
	}
	slices.SortFunc(m.Views, func(a, b rows.ModuleView) int { return strings.Compare(a.Path, b.Path) })
	return m
}

// Module is what a module archive documents: the README of the module's root and its views, sorted by path.
type Module struct {
	Readme rows.Readme
	Views  []rows.ModuleView
}

// capped keeps the first rows.MaxReadmeBytes written to it and counts the rest away.
type capped struct {
	buf []byte
	cut bool
}

func (c *capped) Write(p []byte) (int, error) {
	n := len(p)
	if room := rows.MaxReadmeBytes - len(c.buf); n > room {
		c.cut = true
		p = p[:max(room, 0)]
	}
	c.buf = append(c.buf, p...)
	return n, nil
}

// Text is the stored form of a README's bytes: a rune that the cut at the bound split is dropped, an invalid sequence becomes U+FFFD,
// the text ends at its first NUL, which no text holds and PostgreSQL does not store, a byte order mark is dropped, and the result is at
// most rows.MaxReadmeBytes long. A text of white space alone is none (""). cut says the bytes were cut at the bound.
func Text(b []byte, cut bool) string {
	if cut {
		// The last rune may have been split by the bound: drop its start rather than show a replacement character.
		for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
			if utf8.RuneStart(b[i]) {
				if !utf8.FullRune(b[i:]) {
					b = b[:i]
				}
				break
			}
		}
	}
	s := strings.ToValidUTF8(string(b), "\ufffd")
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "\ufeff")
	// A replacement character is longer than the byte it replaces: hold the bound on a rune's start.
	for len(s) > rows.MaxReadmeBytes {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
	}
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

// FromTarGz reads what the module at root documents in a gzip-compressed tar archive, through the bounded reader with l: every entry
// passes the reader, and the READMEs' first bytes are kept. A refusal of the reader or a bound crossed is the reader's error
// (untrusted.IsRefused, untrusted.IsTooLarge); the failure of the source is its own.
func FromTarGz(ctx context.Context, r io.Reader, l untrusted.Limits, root string) (Module, error) {
	t := untrusted.NewTarGz(ctx, r, l)
	c := NewCollector(root)
	for {
		e, err := t.Next()
		if errors.Is(err, io.EOF) {
			return c.Module(), nil
		}
		if err != nil {
			return Module{}, err
		}
		if e.Dir || e.Link || !c.Wants(e.Name) {
			continue
		}
		if err := c.Take(e.Name, func(w io.Writer) error { _, err := t.Stream(w); return err }); err != nil {
			return Module{}, err
		}
	}
}

// FromZip reads what the module at root documents in a zip archive of size bytes, through the bounded reader with l.
func FromZip(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits, root string) (Module, error) {
	z, err := untrusted.NewZip(ctx, ra, size, l)
	if err != nil {
		return Module{}, err
	}
	return FromZipReader(z, root)
}

// FromZipReader reads what the module at root documents in an opened zip archive within the bounds it was opened with: in each
// directory the files of a README's name from the highest rank down, in the archive's order within a rank, until one has text. Only
// those files are read.
func FromZipReader(z *untrusted.ZipReader, root string) (Module, error) {
	c := NewCollector(root)
	// The views in the order the archive names them, as a walk over a tar archive keeps them.
	for _, e := range z.Entries() {
		if view, rest, ok := c.ViewOf(e.Name); !e.Dir && ok && Rank(rest) > 0 {
			c.finder(view)
		}
	}
	for rank := 3; rank > 0; rank-- {
		for _, e := range z.Entries() {
			view, rest, ok := c.ViewOf(e.Name)
			if e.Dir || !ok || Rank(rest) != rank {
				continue
			}
			f := c.finder(view)
			if f == nil || f.rank > 0 {
				continue // a view past the bound, or one whose README a higher rank gave
			}
			if err := f.Take(rest, func(w io.Writer) error { _, err := z.StreamEntry(e, 0, w); return err }); err != nil {
				return Module{}, err
			}
		}
	}
	return c.Module(), nil
}
