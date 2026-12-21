// Package modzip reads a Go module zip (formats/go.md R-GO-005): the zip of a publish, which `git archive --prefix=<module>@<version>/`
// writes, and the zip of a fill, which a module proxy serves. It applies the rules of a module zip and the go command's omissions of
// golang.org/x/mod/zip over Quader's bounded reader of untrusted archives (Q-GO-3): every name below `<module>@<version>/`, a valid
// file path, no two equal under case folding, go.mod at the root spelt so, at most 500 MiB compressed and uncompressed, go.mod and
// LICENSE at most 16 MiB; a folder that holds a go.mod of its own (another module) and the files of vendored packages are left out,
// by the rule of the module's `go` line. It computes the `h1:` hash of the files it keeps and of the version's go.mod, and writes the
// zip of the kept files anew (Q-GO-23), so a version's files and its hash are those `go mod download` gets from the same tree.
//
// golang.org/x/mod/zip itself is not imported: it imports os/exec (for CreateFromVCS), which no package of the product may
// (vulnerability-scanning.md R-VULN-036). Its rules are written here over internal/formats/untrusted's reader and held equal to x/mod's
// by the unit tests, which give every zip also to zip.CheckZip, zip.CreateFromDir and dirhash.HashZip.
//
// It is a leaf: it imports internal/formats/untrusted, the other leaves of the format, golang.org/x/mod/module and the standard library.
package modzip

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	gover "go/version"
	"hash"
	"io"
	"path"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/mod/module"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/go/gomodfile"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of a module zip, golang.org/x/mod/zip's MaxZipFile, MaxGoMod and MaxLICENSE: the zip and the sum of its files' sizes, a
// go.mod and a LICENSE at the root.
const (
	MaxZipBytes     = 500 << 20
	MaxGoModBytes   = gomodfile.MaxBytes
	MaxLicenseBytes = 16 << 20
)

// The format's own declared bounds of the hash pass (Q-GO-24), a streaming pass of R-ARCH-028 that keeps nothing of the bytes it
// inflates: at most MaxEntries entries (a folder's entry counts; x/mod has no bound of entries, and k8s.io/kubernetes v1.37.4, the
// largest module measured, has 9,122) and a file's declared compression ratio of at most MaxRatio:1 plus the reader's allowance
// (of 39 popular modules measured, klauspost/compress v1.20.2 holds a file of 121.9:1 and a small one of 799.2:1). The declared sizes of all files are held
// to MaxZipBytes before a byte is inflated.
const (
	MaxEntries = 10_000
	MaxRatio   = 1_000
)

// Limits are the bounds Read reads a module zip within: the format's declared bounds over l, whose bounds of what is read into memory
// (go.mod, a LICENSE, the README's cut) and of the whole read stay the caller's, the defaults of R-ARCH-028 where l leaves one unset.
func Limits(l untrusted.Limits) untrusted.Limits {
	d := untrusted.DefaultLimits().Tighten(l)
	d.Entries, d.Ratio, d.StreamBytes = MaxEntries, MaxRatio, MaxZipBytes
	return d
}

// MaxReadmeBytes is how much of a module's README is kept for the screen (R-GO-005).
const MaxReadmeBytes = 64 << 10

// The reasons a file is left out, the go command's.
const (
	ReasonModule   = "another module"
	ReasonVendored = "a vendored package"
	ReasonHg       = "inserted by hg archive"
)

// ErrInvalid is under every Error: a zip the go command would not take as the module's.
var ErrInvalid = errors.New("not a valid module zip")

// Error is a zip refused: the file and the rule it breaks. File is the name below the module's root, or an entry's whole name when it
// is not below the prefix; "" for the zip as a whole.
type Error struct {
	File string
	Rule string
	err  error
}

func (e *Error) Error() string {
	if e.File == "" {
		return e.Rule
	}
	return e.File + ": " + e.Rule
}

// Is makes every Error ErrInvalid.
func (e *Error) Is(target error) bool { return target == ErrInvalid }

// Unwrap is the error of the rule's own package, where there is one.
func (e *Error) Unwrap() error { return e.err }

func invalid(file, rule string) *Error { return &Error{File: file, Rule: rule} }

// Module is what Read keeps of a module zip.
type Module struct {
	Path, Version string
	// Files are the files the version holds, by name below the module's root, in byte order.
	Files []File
	// Omitted are the files the go command leaves out of a module zip, in the zip's order.
	Omitted []Omission
	// Folders is the number of folder entries the zip held, the root's included: a module zip has none.
	Folders int
	// GoMod is the zip's go.mod read; nil for a zip without one.
	GoMod *gomodfile.File
	// Mod is the version's `.mod`: the zip's go.mod byte for byte, else the one the go command synthesizes.
	Mod []byte
	// ZipHash and ModHash are the `h1:` hashes of the version's files and of Mod, the two lines of go.sum.
	ZipHash, ModHash string
	// README is the module's README at its root, `README.md` else `README`; zero for a module without one.
	README README

	z *untrusted.ZipReader
}

// File is a file the version holds.
type File struct {
	Name string
	Size int64

	entry untrusted.ZipEntry
}

// Omission is a file left out: its name below the module's root, the folder that is left out with it (another module's root, a
// vendored package's folder) or the file itself, and the reason.
type Omission struct {
	File, Folder, Reason string
}

// README is the text of a module's README, cut at MaxReadmeBytes.
type README struct {
	Name string
	Text []byte
	Cut  bool
}

// Rewritten reports whether the zip Quader stores differs from the one it read in its entries: a folder entry or a file left out. The
// hashes are those of the stored zip; WriteZip writes it.
func (m *Module) Rewritten() bool { return m.Folders > 0 || len(m.Omitted) > 0 }

// LeftOut is the folders and files left out, each once, in byte order: what the answer of a publish names.
func (m *Module) LeftOut() []string {
	var out []string
	for _, o := range m.Omitted {
		if !slices.Contains(out, o.Folder) {
			out = append(out, o.Folder)
		}
	}
	slices.Sort(out)
	return out
}

// Read reads the zip of the module version modPath@v in ra, size bytes long, within Limits(l) (R-ARCH-028, Q-GO-24), by the rules of a
// module zip. The
// module path and the version are checked first (modpath.Check, version.Check). A zip that breaks a rule is an *Error; a cancelled
// context and a failure of the source pass through.
func Read(ctx context.Context, ra io.ReaderAt, size int64, modPath, v string, l untrusted.Limits) (*Module, error) {
	if err := modpath.Check(modPath); err != nil {
		return nil, &Error{Rule: err.Error(), err: err}
	}
	if err := version.Check(modPath, v); err != nil {
		return nil, &Error{Rule: err.Error(), err: err}
	}
	if size > MaxZipBytes {
		rule := fmt.Sprintf("the zip is larger than %d bytes", MaxZipBytes)
		// The bound is Quader's as much as the go command's: a remote's download names it so (remote-curation.md R-CUR-034).
		return nil, &Error{Rule: rule, err: errs.E(errs.TooLarge, errs.CodeTooLarge, rule, errs.WithBound(errs.BoundModuleZipBytes, MaxZipBytes, size))}
	}
	z, err := untrusted.NewZipDeclared(ctx, ra, size, Limits(l))
	if err != nil {
		return nil, refusal(ctx, err)
	}
	m := &Module{Path: modPath, Version: v, z: z}
	if err := m.read(ctx); err != nil {
		return nil, refusal(ctx, err)
	}
	return m, nil
}

// prefix is the prefix of every name of the module's zip.
func (m *Module) prefix() string { return m.Path + "@" + m.Version + "/" }

// candidate is a file entry below the prefix, before the rules.
type candidate struct {
	name  string
	entry untrusted.ZipEntry
}

func (m *Module) read(ctx context.Context) error {
	cands, err := m.candidates()
	if err != nil {
		return err
	}
	goModDirs, goMod, err := m.goMods(cands)
	if err != nil {
		return err
	}
	lang := ""
	if goMod != nil && goMod.f != nil && goMod.f.Go != "" {
		lang = gover.Lang("go" + goMod.f.Go)
	}
	if err := m.keep(cands, goModDirs, lang); err != nil {
		return err
	}
	if err := m.mod(goMod); err != nil {
		return err
	}
	return m.hash(ctx)
}

// candidates splits the entries into the files below the prefix and the folders, and refuses an entry outside the prefix.
func (m *Module) candidates() ([]candidate, error) {
	prefix := m.prefix()
	var out []candidate
	for _, e := range m.z.Entries() {
		name, ok := strings.CutPrefix(e.Name, prefix)
		if !ok {
			return nil, invalid(e.Name, fmt.Sprintf("the path does not have the prefix %q", prefix))
		}
		if e.Dir || name == "" {
			m.Folders++
			continue
		}
		out = append(out, candidate{name: name, entry: e})
	}
	return out, nil
}

// rootGoMod is the go.mod at the module's root, read before the rules: its `go` line decides which files are vendored.
type rootGoMod struct {
	data []byte
	f    *gomodfile.File
	err  error
}

// goMods finds the folders that hold a go.mod (another module, below the root) and reads the root's go.mod when it is within its
// bound, as zip.CreateFromDir reads it before it applies the rules.
func (m *Module) goMods(cands []candidate) (map[string]bool, *rootGoMod, error) {
	dirs := map[string]bool{}
	var root *rootGoMod
	for _, c := range cands {
		dir, base := path.Split(c.name)
		if !strings.EqualFold(base, gomodfile.Name) {
			continue
		}
		dirs[dir] = true
		if c.name != gomodfile.Name || c.entry.Size > MaxGoModBytes {
			continue
		}
		data, err := m.z.ReadEntry(c.entry, MaxGoModBytes)
		if err != nil {
			return nil, nil, err
		}
		f, perr := gomodfile.Parse(data)
		root = &rootGoMod{data: data, f: f, err: perr}
	}
	return dirs, root, nil
}

// keep applies the rules of zip.CreateFromDir to each file in its order: a path that is not clean or not relative is refused; a
// vendored package's file, another module's file and hg's archival file are left out; a file name module.CheckFilePath refuses, a
// go.mod at the root not spelt so, two names equal under case folding, a sum of sizes above MaxZipBytes and a go.mod or a LICENSE
// above its bound are refused. A link was refused by the reader.
func (m *Module) keep(cands []candidate, goModDirs map[string]bool, lang string) error {
	folds := foldSet{}
	var total int64
	for _, c := range cands {
		p := c.name
		switch {
		case p != path.Clean(p):
			return invalid(p, "the file path is not clean")
		case path.IsAbs(p):
			return invalid(p, "the file path is not relative")
		}
		if folder, ok := vendored(p, lang); ok {
			m.Omitted = append(m.Omitted, Omission{File: p, Folder: folder, Reason: ReasonVendored})
			continue
		}
		if folder, ok := inModule(p, goModDirs); ok {
			m.Omitted = append(m.Omitted, Omission{File: p, Folder: folder, Reason: ReasonModule})
			continue
		}
		if p == ".hg_archival.txt" {
			m.Omitted = append(m.Omitted, Omission{File: p, Folder: p, Reason: ReasonHg})
			continue
		}
		if err := module.CheckFilePath(p); err != nil {
			return &Error{File: p, Rule: reason(err), err: err}
		}
		if strings.EqualFold(p, gomodfile.Name) && p != gomodfile.Name {
			return invalid(p, "a go.mod file must have a lower-case name")
		}
		if err := folds.add(p, false); err != nil {
			return invalid(p, err.Error())
		}
		if total += c.entry.Size; total > MaxZipBytes {
			return invalid("", fmt.Sprintf("the files are larger than %d bytes", MaxZipBytes))
		}
		switch {
		case p == gomodfile.Name && c.entry.Size > MaxGoModBytes:
			return invalid(p, fmt.Sprintf("larger than %d bytes", MaxGoModBytes))
		case p == "LICENSE" && c.entry.Size > MaxLicenseBytes:
			return invalid(p, fmt.Sprintf("larger than %d bytes", MaxLicenseBytes))
		}
		m.Files = append(m.Files, File{Name: p, Size: c.entry.Size, entry: c.entry})
	}
	slices.SortFunc(m.Files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	return nil
}

// mod sets the version's go.mod: the root's, which must parse and name the module, or the synthesized one; and refuses a version
// `+incompatible` of a module with a go.mod (Q-GO-7).
func (m *Module) mod(root *rootGoMod) error {
	held := root != nil && slices.ContainsFunc(m.Files, func(f File) bool { return f.Name == gomodfile.Name })
	if err := version.CheckIncompatible(m.Version, held); err != nil {
		return &Error{File: gomodfile.Name, Rule: err.Error(), err: err}
	}
	if !held {
		m.Mod = gomodfile.Synthesize(m.Path)
	} else {
		if root.err != nil {
			return &Error{File: gomodfile.Name, Rule: root.err.Error(), err: root.err}
		}
		if root.f.Module != m.Path {
			return invalid(gomodfile.Name, fmt.Sprintf("the module line names %s, the zip is of %s", root.f.Module, m.Path))
		}
		m.Mod, m.GoMod = root.data, root.f
	}
	h, err := gomodfile.Hash(m.Mod)
	if err != nil {
		return invalid(gomodfile.Name, err.Error())
	}
	m.ModHash = h
	return nil
}

// hash reads every kept file once: its SHA-256 for the `h1:` hash (dirhash.Hash1's lines `<sha256 hex>  <name>` in byte order) and the
// README's first MaxReadmeBytes. The reader checks each file's ratio and that it inflates to its declared size.
func (m *Module) hash(ctx context.Context) error {
	readme := m.readmeName()
	lines := sha256.New()
	prefix := m.prefix()
	for _, f := range m.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		sum := sha256.New()
		var dst io.Writer = sum
		var text *capped
		if f.Name == readme {
			text = &capped{max: MaxReadmeBytes}
			dst = io.MultiWriter(sum, text)
		}
		if _, err := m.z.StreamEntry(f.entry, MaxZipBytes, dst); err != nil {
			return err
		}
		if text != nil {
			m.README = README{Name: f.Name, Text: text.buf, Cut: text.cut}
		}
		writeLine(lines, sum, prefix+f.Name)
	}
	m.ZipHash = "h1:" + base64.StdEncoding.EncodeToString(lines.Sum(nil))
	return nil
}

// writeLine writes one line of dirhash.Hash1: the file's SHA-256 in hexadecimal, two spaces, its name in the zip, a newline. A name
// holds no newline (module.CheckFilePath).
func writeLine(lines, sum hash.Hash, name string) {
	_, _ = fmt.Fprintf(lines, "%x  %s\n", sum.Sum(nil), name)
}

// readmeName is the README the screen shows: `README.md` at the root, else `README`, else "".
func (m *Module) readmeName() string {
	for _, n := range []string{"README.md", "README"} {
		if slices.ContainsFunc(m.Files, func(f File) bool { return f.Name == n }) {
			return n
		}
	}
	return ""
}

// WriteZip writes the zip of the kept files to w as zip.Create writes a module zip: each file below the prefix, deflated, in byte order,
// no folder entry. The bytes are read again from the zip Read read.
func (m *Module) WriteZip(w io.Writer) error {
	zw := zip.NewWriter(w)
	prefix := m.prefix()
	for _, f := range m.Files {
		fw, err := zw.Create(prefix + f.Name)
		if err != nil {
			return err
		}
		if _, err := m.z.StreamEntry(f.entry, MaxZipBytes, fw); err != nil {
			return err
		}
	}
	return zw.Close()
}

// vendored reports whether a file belongs to a vendored package and the package's folder, by the rule of the module's `go` line lang:
// a file below `vendor/` in a folder of its own, from Go 1.24 on also below `<dir>/vendor/` and `vendor/modules.txt`
// (golang.org/x/mod/zip's isVendoredPackage).
func vendored(name, lang string) (string, bool) {
	since124 := gover.Compare(lang, "go1.24") >= 0
	if since124 && name == "vendor/modules.txt" {
		return name, true
	}
	var i int
	if strings.HasPrefix(name, "vendor/") {
		i = len("vendor/")
	} else if j := strings.Index(name, "/vendor/"); j >= 0 {
		i = len("/vendor/")
		if since124 {
			i = j + len("/vendor/")
		}
	} else {
		return "", false
	}
	if !strings.Contains(name[i:], "/") {
		return "", false
	}
	return path.Dir(name), true
}

// inModule reports whether a file lies in a folder below the root that holds a go.mod, and the innermost such folder.
func inModule(name string, goModDirs map[string]bool) (string, bool) {
	for p := name; ; {
		dir, _ := path.Split(p)
		if dir == "" {
			return "", false
		}
		if goModDirs[dir] {
			return strings.TrimSuffix(dir, "/"), true
		}
		p = dir[:len(dir)-1]
	}
}

// foldSet finds two paths equal under Unicode case folding and a path that is both a file and a folder: each path is added with its
// folders, keyed by its fold.
type foldSet map[string]foldEntry

type foldEntry struct {
	path string
	dir  bool
}

func (s foldSet) add(p string, dir bool) error {
	k := fold(p)
	if o, ok := s[k]; ok {
		switch {
		case o.path != p:
			return fmt.Errorf("the names %q and %q are equal under case folding", o.path, p)
		case o.dir != dir:
			return fmt.Errorf("%q is both a file and a folder", p)
		case !dir:
			return fmt.Errorf("%q is held twice", p)
		}
		return nil // a folder already added with its own folders
	}
	s[k] = foldEntry{path: p, dir: dir}
	if parent := path.Dir(p); parent != "." {
		return s.add(parent, true)
	}
	return nil
}

// fold maps s to a string that two strings share exactly when strings.EqualFold holds for them: each rune replaced by the smallest rune
// of its orbit under unicode.SimpleFold.
func fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(smallestFold(r))
	}
	return b.String()
}

// smallestFold is the smallest rune r is equal to under simple case folding: unicode.SimpleFold walks the orbit of r upwards and wraps
// to its smallest member.
func smallestFold(r rune) rune {
	least := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		least = min(least, f)
	}
	return least
}

// capped keeps the first max bytes written to it and takes the rest without keeping it.
type capped struct {
	max int
	buf []byte
	cut bool
}

func (c *capped) Write(p []byte) (int, error) {
	room := c.max - len(c.buf)
	if len(p) > room {
		c.buf = append(c.buf, p[:max(room, 0)]...)
		c.cut = true
		return len(p), nil
	}
	c.buf = append(c.buf, p...)
	return len(p), nil
}

// refusal maps what the bounded reader refuses (a bound crossed, a structure it does not take) to an Error of the zip as a whole, and
// passes a cancelled context and a failure of the source through.
func refusal(ctx context.Context, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	var e *Error
	if errors.As(err, &e) {
		return err
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		return &Error{Rule: detail(err), err: err}
	}
	return err
}

// detail is the text of an error of the bounded reader without its code.
func detail(err error) string {
	if e, ok := errs.As(err); ok && e.Detail != "" {
		return e.Detail
	}
	return err.Error()
}

// reason is the text of an error of golang.org/x/mod/module without the path it repeats.
func reason(err error) string {
	var ip *module.InvalidPathError
	if errors.As(err, &ip) && ip.Err != nil {
		return ip.Err.Error()
	}
	return err.Error()
}
