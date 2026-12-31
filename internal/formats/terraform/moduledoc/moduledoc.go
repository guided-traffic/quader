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
// sanitizes it when it is shown (R-UI-008). In the same pass the .tf files directly in the root and in each view are kept, within
// hclread's bounds, and read by hclread into the directory's inputs, outputs and required_version (Q-TF-90); a view with neither a
// README nor a .tf file is none. The archives are read through the bounded readers of internal/formats/untrusted and nothing is
// unpacked. It is a leaf the format (the publish and a remote's fill read it in the pass that checks the archive) and its data port (the
// job terraform-reindex reads it from the stored archive) share; it imports only internal/formats/untrusted, the leaf hclread, the
// format's rows and the standard library.
package moduledoc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/terraform/hclread"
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

// Collector keeps what one walk over a module archive documents: the README and the .tf files of the module's root and of each view
// below it. Views are kept in the order the archive first names them, at most rows.MaxModuleViews.
type Collector struct {
	root    string
	top     Finder
	order   []string
	views   map[string]*Finder
	sources map[string][]hclread.File
	// used is what the version's .tf files took of hclread's total.
	used int64
	// Limits are the bounds of the HCL read; hclread.DefaultLimits unless a test narrows them.
	Limits hclread.Limits
}

// NewCollector collects the documentation of the module at root, a directory of the archive without a "/" at either end: "" for the
// archive's root.
func NewCollector(root string) *Collector {
	return &Collector{
		root: strings.Trim(root, "/"), views: map[string]*Finder{}, sources: map[string][]hclread.File{},
		Limits: hclread.DefaultLimits,
	}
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
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '.' && c != '-' && c != '_' {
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

// Wants reports whether the regular file name is a README of the module's root or of a view that outranks the one held for it, or a
// .tf file directly in either.
func (c *Collector) Wants(name string) bool {
	view, rest, ok := c.ViewOf(name)
	if !ok {
		return false
	}
	if hclread.IsSource(rest) {
		return c.finder(view) != nil
	}
	if Rank(rest) == 0 {
		return false
	}
	f := c.finder(view)
	return f != nil && f.Wants(rest)
}

// Take reads a file Wants, as [Finder.Take] does; a .tf file is kept whole within hclread's bounds of a file and of the version, else
// named with the reason it is not read.
func (c *Collector) Take(name string, read func(io.Writer) error) error {
	view, rest, ok := c.ViewOf(name)
	f := c.finder(view)
	if !ok || f == nil {
		return read(io.Discard)
	}
	if hclread.IsSource(rest) {
		return c.takeSource(view, rest, read)
	}
	return f.Take(rest, read)
}

// takeSource keeps a .tf file of a view.
func (c *Collector) takeSource(view, name string, read func(io.Writer) error) error {
	src := c.sources[view]
	if len(src) >= c.Limits.Files {
		c.skipSource(view, name, fmt.Sprintf("more than %d .tf files", c.Limits.Files))
		return read(io.Discard)
	}
	room := min(int64(c.Limits.FileBytes), max(c.Limits.TotalBytes-c.used, 0))
	w := &limited{n: room}
	if err := read(w); err != nil {
		return err
	}
	file := hclread.File{Name: name, Data: w.buf.Bytes()}
	switch {
	case w.over && room < int64(c.Limits.FileBytes):
		file = hclread.File{Name: name, Skip: fmt.Sprintf("the module's .tf files exceed %d MiB", c.Limits.TotalBytes>>20)}
	case w.over:
		file = hclread.File{Name: name, Skip: fmt.Sprintf("larger than %d KiB", c.Limits.FileBytes>>10)}
	default:
		c.used += int64(len(file.Data))
	}
	c.sources[view] = append(src, file)
	return nil
}

// skipSource names a .tf file of a view that is not read, once and with its first reason, while the view's list has room for it.
func (c *Collector) skipSource(view, name, reason string) {
	src := c.sources[view]
	if n := len(src); n < c.Limits.Files+c.Limits.Skips && (n == 0 || src[n-1].Name != name) {
		c.sources[view] = append(src, hclread.File{Name: name, Skip: reason})
	}
}

// Module is what the walk found: the root's README and interface, and each view with a README or a .tf file in the order of their paths.
// The HCL reads of all of them together end at the bound of hclread's time.
func (c *Collector) Module() Module {
	deadline := time.Now().Add(c.Limits.Time)
	m := Module{Readme: c.top.Readme(), Interface: hclread.Read(c.sources[""], c.Limits, deadline)}
	for _, view := range c.order {
		r, iface := c.views[view].Readme(), hclread.Read(c.sources[view], c.Limits, deadline)
		if r.File != "" || iface != nil {
			m.Views = append(m.Views, rows.ModuleView{Path: view, Readme: r, Interface: iface})
		}
	}
	slices.SortFunc(m.Views, func(a, b rows.ModuleView) int { return strings.Compare(a.Path, b.Path) })
	return m
}

// Module is what a module archive documents: the README and the interface of the module's root and its views, sorted by path.
type Module struct {
	Readme    rows.Readme
	Interface *rows.Interface
	Views     []rows.ModuleView
}

// limited keeps the first n bytes written to it, counts the rest away and says whether there was more.
type limited struct {
	buf  bytes.Buffer
	n    int64
	over bool
}

func (l *limited) Write(p []byte) (int, error) {
	n := len(p)
	if room := l.n - int64(l.buf.Len()); int64(n) > room {
		l.over = true
		p = p[:max(room, 0)]
	}
	l.buf.Write(p)
	return n, nil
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
// (untrusted.IsRefused, untrusted.IsTooLarge); the failure of the source is its own. The archive may be one a remote stored as its upstream
// served it: the PAX global header of `git archive` is passed over (Q-TF-65), and a link inside the archive is read as nothing (Q-TF-122).
func FromTarGz(ctx context.Context, r io.Reader, l untrusted.Limits, root string) (Module, error) {
	t := untrusted.NewTarGz(ctx, r, l, untrusted.GlobalHeaders(), untrusted.ContainedSymlinks())
	defer t.Close()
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

// FromZip reads what the module at root documents in a zip archive of size bytes, through the bounded reader with l, as [FromZipReader]
// does.
func FromZip(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits, root string) (Module, error) {
	z, err := untrusted.NewZip(ctx, ra, size, l)
	if err != nil {
		return Module{}, err
	}
	defer z.Close()
	return FromZipReader(z, root)
}

// FromZipReader reads what the module at root documents in an opened zip archive within the bounds it was opened with, and nothing else
// of it:
//
//	first the READMEs    in each directory the names from the highest rank down, in the archive's order within a rank, until one has text
//	then the .tf files   in the archive's order
//
//	an entry is damaged or past a bound            ─▶ it costs itself: the next README is tried, a .tf file is named as skipped
//	any other error, the end of the time included  ─▶ the read ends: what was read comes with the error, the .tf files left as skipped
func FromZipReader(z *untrusted.ZipReader, root string) (Module, error) {
	c := NewCollector(root)
	c.nameViews(z)
	err := c.zipSources(z, c.zipReadmes(z))
	return c.Module(), err
}

// nameViews takes the views in the order the archive names them, as a walk over a tar archive keeps them.
func (c *Collector) nameViews(z *untrusted.ZipReader) {
	for _, e := range z.Entries() {
		if view, rest, ok := c.ViewOf(e.Name); !e.Dir && ok && (Rank(rest) > 0 || hclread.IsSource(rest)) {
			c.finder(view)
		}
	}
}

// zipReadmes keeps the README of each directory. Its error is the one that ends the read.
func (c *Collector) zipReadmes(z *untrusted.ZipReader) error {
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
			if err := f.Take(rest, func(w io.Writer) error { _, err := z.StreamEntry(e, 0, w); return err }); err != nil && !ofEntry(err) {
				return err
			}
		}
	}
	return nil
}

// zipSources keeps the .tf files of each directory. ended is the error that ended the read before them, nil for none; the one that ends it
// is returned.
func (c *Collector) zipSources(z *untrusted.ZipReader, ended error) error {
	for _, e := range z.Entries() {
		view, rest, ok := c.ViewOf(e.Name)
		if e.Dir || !ok || !hclread.IsSource(rest) || c.finder(view) == nil {
			continue
		}
		err := ended
		if err == nil {
			err = c.takeSource(view, rest, func(w io.Writer) error { _, err := z.StreamEntry(e, 0, w); return err })
		}
		if err == nil {
			continue
		}
		c.skipSource(view, rest, unreadReason(err))
		if !ofEntry(err) {
			ended = err
		}
	}
	return ended
}

// ofEntry reports whether an error says something of the entry alone: it is damaged or past a bound. The end of the read's time does not,
// nor does a failure of what the archive is read from.
func ofEntry(err error) bool {
	return !untrusted.IsTimeUp(err) && (untrusted.IsRefused(err) || untrusted.IsTooLarge(err))
}

// unreadReason is why a .tf file of a zip archive was not read, as the interface names it.
func unreadReason(err error) string {
	switch {
	case untrusted.IsTimeUp(err):
		return hclread.ReasonTime
	case untrusted.IsTooLarge(err):
		return "past a bound of the archive's read"
	case untrusted.IsRefused(err):
		return "damaged in the archive"
	}
	return "the archive could not be read"
}
