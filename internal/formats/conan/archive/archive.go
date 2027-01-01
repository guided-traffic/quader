// Package archive checks the files of a Conan revision against its manifest (formats/conan.md R-CONAN-012, Q-CONAN-11, Q-CONAN-12,
// Q-CONAN-39, Q-CONAN-40): the archives conan_export, conan_sources and conan_package, each compressed with gzip (.tgz), xz (.txz) or
// Zstandard (.tzst), are read in a stream by the untrusted tar reader, never extracted; every member is digested as it passes; and
// [Revision] holds the members and the revision's named file (conanfile.py or conaninfo.txt) to the manifest's lines, as Conan 2.35.0
// writes them (FileTreeManifest.create of conan/internal/model/manifest.py, PackagePreparator and compress_files of
// conan/internal/api/uploader.py at the tag 2.35.0).
//
//	conan_export.t<c>  ─▶ member <path>       ─▶ MD5 ─┐
//	conan_sources.t<c> ─▶ member <path>       ─▶ MD5 ─┼─▶ the manifest's line <path>, export_source/<path> for the sources
//	conan_package.t<c> ─▶ member <path>       ─▶ MD5 ─┤   (a link: the MD5 of its target as written)
//	conanfile.py, conaninfo.txt ─────────────▶ MD5 ─┘   every line held once; a link to a folder and a folder need none
//
// It is a leaf: it imports errs, internal/formats/untrusted, internal/formats/conan/manifest and the standard library only.
package archive

import (
	"context"
	"crypto/md5" //nolint:gosec // Conan's manifest names MD5s; Quader compares them, it trusts nothing to them
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conan/manifest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of an archive's pass (Q-CONAN-39): the members are digested as they stream, nothing of them is kept, so the pass has
// bounds of its own (R-ARCH-028): as many members as a manifest has lines, and the inflated bytes of R-ARCH-028's pass that keeps
// nothing. ConanCenter's package of boost/1.86.0 for Linux holds 15,858 files.
const (
	MaxMembers  = manifest.MaxLines
	MaxInflated = 2 << 30
	// MaxLinkWork bounds the work of resolving the links of one archive (Q-CONAN-80), in bytes looked up and joined, each step counted as
	// linkStep bytes more: a chain of long paths is walked again for every link that points at its head.
	MaxLinkWork = 1 << 30
)

// linkStep is what one lookup or join costs beside its bytes, so that many short ones are bounded too.
const linkStep = 64

// bounds are the bounds Read applies; a test lowers them to cross one with a few members.
var bounds = struct {
	members  int
	inflated int64
	linkWork int64
}{MaxMembers, MaxInflated, MaxLinkWork}

// Kind is what an archive of a revision holds.
type Kind int

// The archives of a revision.
const (
	// Export is conan_export: the recipe's exported files but conanfile.py.
	Export Kind = iota + 1
	// Sources is conan_sources: the recipe's exported sources, listed under export_source/.
	Sources
	// Package is conan_package: the binary's files but conaninfo.txt.
	Package
)

// base is the archive's name without its extension.
func (k Kind) base() string {
	switch k {
	case Export:
		return "conan_export"
	case Sources:
		return "conan_sources"
	case Package:
		return "conan_package"
	}
	return ""
}

// Compression is how an archive is compressed: core.upload:compression_format of the client.
type Compression int

// The compressions Conan writes.
const (
	Gzip Compression = iota + 1
	Xz
	Zstd
)

// compression is the compression an archive's extension names.
func compression(ext string) (Compression, bool) {
	switch ext {
	case ".tgz":
		return Gzip, true
	case ".txz":
		return Xz, true
	case ".tzst":
		return Zstd, true
	}
	return 0, false
}

// File is an archive of a revision by its name.
type File struct {
	Name        string
	Kind        Kind
	Compression Compression
}

// ParseName reads an archive's file name, conan_export, conan_sources or conan_package with .tgz, .txz or .tzst; ok is false for any
// other name.
func ParseName(name string) (File, bool) {
	for _, k := range [...]Kind{Export, Sources, Package} {
		if c, ok := compression(strings.TrimPrefix(name, k.base())); ok && strings.HasPrefix(name, k.base()) {
			return File{Name: name, Kind: k, Compression: c}, true
		}
	}
	return File{}, false
}

// Key is the manifest's path of a member of the archive: its own path, under export_source/ for the exported sources.
func (f File) Key(member string) string {
	if f.Kind == Sources {
		return sourcesDir + member
	}
	return member
}

// Member is a member of an archive as the pass read it.
type Member struct {
	// Name is the member's path as the archive spells it, a folder's without its trailing "/".
	Name string
	// MD5 is the MD5 of a file's content, for a hard link that of the file it is a second name of, or of a symbolic link's target as
	// the link spells it, as Conan's manifest names them; "" for a folder.
	MD5 string
	// Folder and Link tell a folder and a symbolic link from a file.
	Folder, Link bool
	// ToFolder is true for a link that resolves, through the archive's links, to a folder of the archive (one it holds as a member or
	// as the folder of another member): Conan leaves such a link out of its manifest.
	ToFolder bool
}

// Members is what the pass read of one archive.
type Members struct {
	File    File
	Members []Member
}

// Read reads an archive in r to its end and digests every member, within l, the pass's own bounds ([MaxMembers], [MaxInflated],
// [MaxLinkWork]) and the deadline of l: the untrusted tar reader with links contained (R-ARCH-028). It refuses what Conan cannot have
// written and what a client's extraction would write elsewhere than the archive says: a damaged stream, a bound crossed, a link that
// leaves the archive, a hard link to no earlier file, a device, a path used twice, a path Conan does not write ([manifest.ValidPath]) and a member beneath
// a link (Conan's walk does not enter a linked folder). A hard link to an earlier file, which Python's tarfile writes for a file with two
// paths, is that file under its second name (Q-ARCH-10800). The error is 400 conan_invalid_archive naming the member; the end of ctx and a
// failure of r pass through.
func Read(ctx context.Context, r io.Reader, f File, l untrusted.Limits) (*Members, error) {
	ctx, cancel := l.Context(ctx)
	defer cancel()
	opts := []untrusted.TarOption{
		untrusted.ContainedSymlinks(), untrusted.HardLinks(), untrusted.PassBounds(bounds.members, bounds.inflated),
	}
	switch f.Compression {
	case Xz:
		opts = append(opts, untrusted.XzCompressed())
	case Zstd:
		opts = append(opts, untrusted.ZstdCompressed(0))
	}
	tr := untrusted.NewTarGz(ctx, r, l, opts...)
	defer tr.Close()
	ms, err := walk(ctx, tr, f)
	if err != nil {
		return nil, refusal(ctx, f, err)
	}
	return ms, nil
}

func walk(ctx context.Context, tr *untrusted.TarReader, f File) (*Members, error) {
	ms := &Members{File: f}
	links := map[string]string{}
	sums := map[string]string{} // the MD5 of each file so far, for the hard links to it
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if err := untrusted.Ended(ctx); err != nil {
			return nil, err
		}
		m := Member{Name: e.Name, Folder: e.Dir, Link: e.Link}
		if e.Dir {
			m.Name = strings.TrimSuffix(e.Name, "/")
		}
		if !manifest.ValidPath(m.Name) {
			return nil, invalid(f, "the path %q is not one Conan writes", cut(e.Name))
		}
		switch {
		case e.Link:
			m.MD5 = sum([]byte(e.Linkname))
			links[m.Name] = e.Target
		case e.Hard:
			m.MD5 = sums[e.Target]
		case !e.Dir:
			h := md5.New() //nolint:gosec // Conan's manifest
			if _, err := tr.Stream(h); err != nil {
				return nil, err
			}
			m.MD5 = hex.EncodeToString(h.Sum(nil))
			sums[m.Name] = m.MD5
		}
		ms.Members = append(ms.Members, m)
	}
	return ms, ms.linked(ctx, links)
}

// linked refuses a member beneath a link and marks every link that resolves to a folder of the archive, within bounds.linkWork and until
// ctx ends.
func (ms *Members) linked(ctx context.Context, links map[string]string) error {
	if len(links) == 0 {
		return nil
	}
	names := make([]string, len(ms.Members))
	folders := map[string]bool{".": true}
	for i, m := range ms.Members {
		names[i] = m.Name
		if m.Folder {
			folders[m.Name] = true
		}
	}
	sort.Strings(names)
	under := func(p string) (string, bool) { // the first member below the folder p
		i := sort.SearchStrings(names, p+"/")
		if i < len(names) && strings.HasPrefix(names[i], p+"/") {
			return names[i], true
		}
		return "", false
	}
	res := resolver{links: links, work: bounds.linkWork, left: bounds.linkWork}
	for i, m := range ms.Members {
		if !m.Link {
			continue
		}
		if err := untrusted.Ended(ctx); err != nil {
			return err
		}
		if member, ok := under(m.Name); ok {
			return invalid(ms.File, "the member %q lies beneath the link %q", cut(member), cut(m.Name))
		}
		to, ok, err := res.resolve(links[m.Name])
		if err != nil {
			return err
		}
		if ok {
			_, holds := under(to)
			ms.Members[i].ToFolder = folders[to] || holds
		}
	}
	return nil
}

// resolver resolves paths through the links of one archive, all of them with the work of one budget: what is refused depends on the
// archive and not on the load of the host.
type resolver struct {
	links map[string]string
	work  int64 // the budget, of which left is what is not spent
	left  int64
}

// spend takes a lookup or a join of n bytes from the budget.
func (r *resolver) spend(n int) error {
	if r.left -= int64(n) + linkStep; r.left < 0 {
		return untrusted.TooLarge("its links take more work to resolve than Quader does for one archive",
			errs.WithBound(errs.BoundArchiveLinkBytes, r.work, r.work-r.left))
	}
	return nil
}

// resolve resolves a path of the archive through its links, a link of the path's leading folders as well as the path itself, as a
// client's file system does after the extraction; ok is false for a chain of more than 40 links.
func (r *resolver) resolve(p string) (to string, ok bool, err error) {
	for range 40 {
		next, linked, err := r.step(p)
		if err != nil {
			return "", false, err
		}
		if !linked {
			return p, true, nil
		}
		p = next
	}
	return "", false, nil
}

// step replaces the shortest leading part of p that is a link by the link's target; linked is false when p leads through none.
func (r *resolver) step(p string) (next string, linked bool, err error) {
	for i := 0; i <= len(p); i++ {
		if i < len(p) && p[i] != '/' {
			continue
		}
		if err := r.spend(i); err != nil {
			return "", false, err
		}
		target, ok := r.links[p[:i]]
		if !ok {
			continue
		}
		rest := p[min(i+1, len(p)):]
		if err := r.spend(len(target) + len(rest)); err != nil {
			return "", false, err
		}
		return below(target, rest), true, nil
	}
	return "", false, nil
}

// below joins rest to the folder dir. Both are clean and hold no "..", as every target the tar reader hands out and every part of one, so
// nothing is cleaned again: path.Join cleans byte by byte and took 3 to 5 s for a budget spent on joins alone.
func below(dir, rest string) string {
	switch {
	case rest == "":
		return dir
	case dir == ".":
		return rest
	}
	return dir + "/" + rest
}

// Revision holds the files of one revision to its manifest when its manifest arrives (R-CONAN-012): the named file, conanfile.py of a
// recipe revision or conaninfo.txt of a package revision, with its MD5; at most one archive of each kind the revision holds, exactly one
// conan_package of a package revision; every file and every link of an archive a line of the manifest with its MD5, but a link to a
// folder and a folder, which Conan does not list; and every line of the manifest held by exactly one of them. Each refusal is 400
// conan_revision_mismatch naming the file.
type Revision struct {
	m       *manifest.Manifest
	named   string
	kinds   map[Kind]string
	held    map[string]string // a manifest path, the file that holds it
	pkg     bool
	hasFile bool
}

// NewRecipe is the check of a recipe revision.
func NewRecipe(m *manifest.Manifest) *Revision {
	return &Revision{m: m, named: "conanfile.py", kinds: map[Kind]string{}, held: map[string]string{}}
}

// NewPackage is the check of a package revision.
func NewPackage(m *manifest.Manifest) *Revision {
	return &Revision{m: m, named: "conaninfo.txt", kinds: map[Kind]string{}, held: map[string]string{}, pkg: true}
}

// Named holds the revision's named file, by its MD5 in lower-case hexadecimal, to its line.
func (r *Revision) Named(name, md5sum string) error {
	want, listed := r.m.MD5(name)
	switch {
	case name != r.named:
		return mismatch("The file %s is not the %s of a %s.", cut(name), r.named, r.what())
	case !listed:
		return mismatch("The manifest does not name %s.", name)
	case want != md5sum:
		return mismatch("The manifest names %s with another MD5.", name)
	}
	r.hasFile = true
	return r.hold(name, name)
}

// Archive holds the members of one archive to the manifest.
func (r *Revision) Archive(ms *Members) error {
	f := ms.File
	if (f.Kind == Package) != r.pkg {
		return mismatch("Conan does not upload the file %s to a %s.", f.Name, r.what())
	}
	if other, ok := r.kinds[f.Kind]; ok {
		return mismatch("The revision holds two archives of one kind: %s and %s.", other, f.Name)
	}
	r.kinds[f.Kind] = f.Name
	for _, m := range ms.Members {
		if m.Folder {
			continue
		}
		key := f.Key(m.Name)
		want, listed := r.m.MD5(key)
		if m.Link && !listed && m.ToFolder {
			continue
		}
		if !listed || want != m.MD5 {
			return mismatch("The archive %s holds %s, which the manifest does not name with that MD5.", f.Name, cut(m.Name))
		}
		if err := r.hold(key, f.Name); err != nil {
			return err
		}
	}
	return nil
}

// Done checks that the revision holds its named file, a package revision its conan_package, and that every line of the manifest is
// held.
func (r *Revision) Done() error {
	if !r.hasFile {
		return mismatch("The %s has no %s.", r.what(), r.named)
	}
	if _, ok := r.kinds[Package]; r.pkg && !ok {
		return mismatch("The package revision has no conan_package archive.")
	}
	for _, p := range r.m.Paths() {
		if _, ok := r.held[p]; !ok {
			return mismatch("The manifest names %s, which no file of the revision holds.", cut(p))
		}
	}
	return nil
}

func (r *Revision) hold(key, by string) error {
	if other, ok := r.held[key]; ok {
		return mismatch("Two files of the revision hold %s: %s and %s.", cut(key), other, by)
	}
	r.held[key] = by
	return nil
}

func (r *Revision) what() string {
	if r.pkg {
		return "package revision"
	}
	return "recipe revision"
}

// sourcesDir is where a manifest lists the members of conan_sources.
const sourcesDir = "export_source/"

// Missing names a file that a revision with these file names lacks by its manifest, "" for a whole one: the named file, the conan_package of
// a package revision, the conan_export and the conan_sources a recipe's manifest lists members of. An archive is named as Conan names it by
// default, with .tgz. A remote stores each file of a revision when a client asks for it, so one it holds may lack any of them.
func Missing(m *manifest.Manifest, recipe bool, names []string) string {
	rev, needs := NewPackage(m), map[Kind]bool{Package: true}
	if recipe {
		rev, needs = NewRecipe(m), map[Kind]bool{}
		for _, p := range m.Paths() {
			switch {
			case strings.HasPrefix(p, sourcesDir):
				needs[Sources] = true
			case p != rev.named:
				needs[Export] = true
			}
		}
	}
	for _, name := range names {
		if f, ok := ParseName(name); ok {
			delete(needs, f.Kind)
		}
	}
	if !slices.Contains(names, rev.named) {
		return rev.named
	}
	for _, k := range [...]Kind{Export, Sources, Package} {
		if needs[k] {
			return k.Default()
		}
	}
	return ""
}

// Default is the name Conan gives the archive unless the client is configured for another compression.
func (k Kind) Default() string { return k.base() + ".tgz" }

// refusal turns a bound or a structure the tar reader refuses into 400 conan_invalid_archive; the format's own refusals, the end of the
// context and a failure of the source pass through.
func refusal(ctx context.Context, f File, err error) error {
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	var e *errs.Error
	if errors.As(err, &e) && e.Code == errs.CodeConanInvalidArchive {
		return err
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		detail := "it does not read"
		if errors.As(err, &e) && e.Detail != "" {
			detail = strings.TrimSuffix(e.Detail, ".")
		}
		return errs.E(errs.Invalid, errs.CodeConanInvalidArchive, "The archive "+f.Name+" is not one Quader reads: "+detail+".",
			errs.WithCause(err))
	}
	return err
}

func invalid(f File, format string, a ...any) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeConanInvalidArchive, "The archive "+f.Name+" is not one Quader reads: "+fmt.Sprintf(format, a...)+".")
}

func mismatch(format string, a ...any) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeConanRevisionMismatch, fmt.Sprintf(format, a...))
}

func sum(b []byte) string {
	s := md5.Sum(b) //nolint:gosec // Conan's manifest
	return hex.EncodeToString(s[:])
}

// cut shortens a path of the archive to a length an error detail can repeat, at a rune's start.
func cut(s string) string {
	if len(s) <= 120 {
		return s
	}
	i := 120
	for i > 0 && s[i]&0xC0 == 0x80 {
		i--
	}
	return s[:i] + "…"
}
