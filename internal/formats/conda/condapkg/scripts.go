package condapkg

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The link scripts of a package (R-CONDA-11570): the scripts conda and mamba run when they put the package into an environment or take it
// out of one. They are files of the payload, which is not read with the package; the lists of files in info/ name them, so the pass over
// info/ knows which of the few packages have one, and [ReadLinkScripts] reads the text of those alone.
const (
	pathsJSON = "info/paths.json" // conda-build's list with a digest per file, the one a client reads where the package has it
	filesList = "info/files"      // the older list, a path per line

	// MaxListBytes bounds each list of files. Of 40 packages of conda-forge measured on 2026-12-31 the longest paths.json, of qt6-main,
	// has 2,597,639 bytes for 11,093 files: the bound holds about 100,000. A longer list leaves the link scripts unread.
	MaxListBytes = 24 << 20

	// The bounds of the pass over a payload: R-ARCH-028's inflated bytes of a pass that keeps nothing, and the entries and the time of the
	// other pass of this kind (formats/debian.md R-DEB-039).
	maxPayloadBytes   = 2 << 30
	maxPayloadEntries = 200_000
	maxPayloadTime    = 2 * time.Minute
	// payloadBuffer is the size of one read of the stored file.
	payloadBuffer = 4 << 20
)

// payloadEntriesBound, listBound and payloadTime are the bounds a read applies; a test lowers them to cross each with a few bytes.
var (
	payloadEntriesBound       = maxPayloadEntries
	listBound           int64 = MaxListBytes
	payloadTime               = maxPayloadTime
)

// The actions a link script is named for, in the order they run.
const (
	preLink = iota
	postLink
	preUnlink
	postUnlink
)

var linkActions = [...]string{preLink: "pre-link", postLink: "post-link", preUnlink: "pre-unlink", postUnlink: "post-unlink"}

// linkFolders are the folders a link script lies in, with the extension each system looks for. A client puts the files of python-scripts into
// bin or Scripts where it takes the package for one of the kind noarch: python; what it takes for one is the client's, so the folder
// counts in every package.
var linkFolders = [...]struct{ folder, ext string }{{"bin", ".sh"}, {"python-scripts", ".sh"}, {"Scripts", ".bat"}, {"python-scripts", ".bat"}}

// fold is s without its letter case, as the file systems of macOS and Windows compare names.
func fold(s string) string { return strings.ToLower(strings.ToUpper(s)) }

// linkScript reads the path p as `<folder>/.<package>-<action>.<ext>` in a folder of linkFolders: the package, folded, and the action.
func linkScript(p string) (pkg string, action int, ok bool) {
	folder, base := path.Split(fold(p))
	base, ok = strings.CutPrefix(base, ".")
	if !ok {
		return "", 0, false
	}
	for _, d := range linkFolders {
		stem, ok := strings.CutSuffix(base, d.ext)
		if !ok || folder != fold(d.folder)+"/" {
			continue
		}
		for action, a := range linkActions {
			if pkg, ok := strings.CutSuffix(stem, "-"+a); ok && pkg != "" {
				return pkg, action, true
			}
		}
	}
	return "", 0, false
}

// runs reports whether the path p is a link script a client runs from the package name: its own around its own files, and one named for
// another package when that package is put into or taken out of an environment that holds this one. A pre-link script runs from the package
// being linked, before its files are in the environment, and a post-unlink script once the files of its package are gone: so no package
// runs another's of the first kind, nor its own of the second.
func runs(p, name string) bool {
	pkg, action, ok := linkScript(p)
	if own := pkg == fold(name); own {
		return ok && action != postUnlink
	}
	return ok && action != preLink
}

// byAction compares the paths of two link scripts by when they run, those of one action by their bytes.
func byAction(a, b string) int {
	_, i, _ := linkScript(a)
	_, j, _ := linkScript(b)
	return cmp.Or(cmp.Compare(i, j), strings.Compare(a, b))
}

// SortLinkScripts sorts the paths of a package's link scripts by when they run, those of one action by their bytes.
func SortLinkScripts(paths []string) { slices.SortFunc(paths, byAction) }

// linkList is what the lists of files name of the link scripts. A list that could not be read says nothing.
type linkList struct {
	name  string // the package's, by its file name
	bound int64  // of each list
	work  *workmem.Meter
	lists map[string]*listed
}

// listed is what one list names.
type listed struct {
	paths []string
	read  bool
}

func newLinkList(name string, l untrusted.Limits, work *workmem.Meter) *linkList {
	// The lists count against what the read may hold in all: what the three documents may take of it is left to them, so that no list
	// refuses a package.
	left := l.Tighten(untrusted.DefaultLimits()).UncompressedBytes - 3*MaxInfoFileBytes
	return &linkList{name: name, bound: min(listBound, left/2), work: work, lists: map[string]*listed{}}
}

// isList reports whether an entry is a list of the package's files.
func isList(name string) bool { return name == pathsJSON || name == filesList }

// read reads the current entry, the list name. The error is one the walk ends with whether the list is read or not: a damaged archive, the
// end of its time, a failure of the source, the memory guard's refusal. Whatever else is wrong with a list leaves it unread.
func (ll *linkList) read(tr *untrusted.TarReader, e untrusted.Entry, name string) error {
	got := &listed{}
	ll.lists[name] = got
	if e.Dir || e.Link || e.Hard || e.Size > ll.bound {
		return nil
	}
	if name == pathsJSON { // read as a stream; one that is a single string is held whole, and once more while the buffer grows
		if err := ll.work.Add(2 * e.Size); err != nil {
			return err
		}
	}
	src := &entryReader{r: tr}
	add := func(p string) error {
		if p = path.Clean(p); !runs(p, ll.name) || slices.Contains(got.paths, p) {
			return nil
		}
		if len(got.paths) == scripttext.MaxScripts {
			return errors.New("more link scripts than a package file may have")
		}
		got.paths = append(got.paths, p)
		return nil
	}
	var err error
	if name == pathsJSON {
		err = eachPath(src, add)
	} else {
		err = eachLine(src, add)
	}
	if src.err != nil {
		return src.err
	}
	got.read = err == nil
	return nil
}

// scripts are the paths of the link scripts by the list a client reads: paths.json where the package has it, else files. read is false for
// a list that could not be read and for a package without one.
func (ll *linkList) scripts() (paths []string, read bool) {
	l := ll.lists[pathsJSON]
	if l == nil {
		l = ll.lists[filesList]
	}
	if l == nil || !l.read {
		return nil, false
	}
	SortLinkScripts(l.paths)
	return l.paths, true
}

// entryReader hands out a list of files and keeps the error that ends the walk too. The ratio is the entry's own bound: the walk goes past a
// list that crosses it, as past any entry it does not read.
type entryReader struct {
	r   io.Reader
	err error
}

func (e *entryReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		if b, ok := errs.BoundOf(err); !ok || b.Key != errs.BoundArchiveRatio {
			e.err = err
		}
	}
	return n, err
}

// eachPath hands the member _path of every element of paths to fn.
func eachPath(r io.Reader, fn func(string) error) error {
	dec := json.NewDecoder(r)
	return untrusted.WalkObject(dec, untrusted.DefaultLimits().JSONMembers, func(key string) error {
		if key != "paths" {
			return nil
		}
		return untrusted.WalkArray(dec, untrusted.DefaultLimits().JSONMembers, func() error {
			return untrusted.WalkObject(dec, untrusted.DefaultLimits().JSONMembers, func(key string) error {
				if key != "_path" {
					return nil
				}
				tok, err := dec.Token()
				if err != nil {
					return err
				}
				p, ok := tok.(string)
				if !ok {
					return errors.New("a _path is no string")
				}
				return fn(p)
			})
		})
	})
}

// eachLine hands every line to fn, without the blanks around it, as conda reads the list.
func eachLine(r io.Reader, fn func(string) error) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4<<10), untrusted.MaxNameBytes+2)
	for sc.Scan() {
		if p := strings.TrimSpace(sc.Text()); p != "" {
			if err := fn(p); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

// PendingLinkScripts are the link scripts at paths before [ReadLinkScripts] read them.
func PendingLinkScripts(paths []string) []scripttext.Script { return named(paths, scripttext.Awaited) }

func named(paths []string, kind string) []scripttext.Script {
	var out []scripttext.Script
	for _, p := range paths {
		out = append(out, scripttext.Script{Name: p, Kind: kind})
	}
	return out
}

// ReadLinkScripts reads the link scripts at paths, which the package's list of files names, from the payload of the stored package file f
// (R-CONDA-11570): the pkg member of a .conda, the tar itself of a .tar.bz2. The pass goes over the whole payload and keeps nothing else. A
// script the payload does not hold is [scripttext.Missing]. A pre-link script of the package that the payload holds and paths does not name is
// a script too, since a client runs it from the unpacked package whatever the list says. The scripts are in the order they run.
//
// Every script is [scripttext.NotRead], those the pass has read among them, where it does not reach the end of the payload within its
// bounds, or meets what a client could write over a script or over the list: a script under a second spelling (Q-ARCH-1586), a folder of
// scripts that is a link, an entry of info/ in the payload. An error is the end of ctx, a failure of the source or the memory guard's
// refusal: another run may read the file.
func ReadLinkScripts(ctx context.Context, src Source, f FileName, paths []string) ([]scripttext.Script, error) {
	work := workmem.NewMeter(ctx, 1)
	defer work.Release()
	timed, cancel := payloadContext(ctx)
	defer cancel()
	p := payload{name: f.Name, one: f.Type == TarBz2, out: named(paths, scripttext.Missing)}
	if err := p.read(timed, src, f, work); err != nil {
		if err = refusal(timed, err); !isInvalid(err) {
			return nil, err
		}
		for i, s := range p.out {
			p.out[i] = scripttext.Script{Name: s.Name, Kind: scripttext.NotRead}
		}
	}
	slices.SortStableFunc(p.out, func(a, b scripttext.Script) int { return byAction(a.Name, b.Name) })
	texts := 0
	for i := range p.out {
		if texts += len(p.out[i].Text); texts > scripttext.MaxTexts { // the names stay known
			p.out[i] = scripttext.Script{Name: p.out[i].Name, Kind: scripttext.NotRead, Size: p.out[i].Size}
		}
	}
	return p.out, nil
}

// payloadContext gives the pass over a payload its time.
func payloadContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return untrusted.PassContext(ctx, payloadTime)
}

// payload is the pass over the files of one package.
type payload struct {
	name string // the package's
	one  bool   // the tar holds info/ too: a .tar.bz2
	out  []scripttext.Script

	inInfo, infoEnded bool // of the run of info/ entries in such a tar
}

func (p *payload) read(ctx context.Context, src Source, f FileName, work *workmem.Meter) error {
	names := make([]string, len(p.out))
	for i, s := range p.out {
		names[i] = s.Name
	}
	tr, done, err := openPayload(ctx, src, f, work, untrusted.ReservedNames(untrusted.ReserveName(names...)))
	if err != nil {
		return err
	}
	defer done()
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := p.entry(e, tr); err != nil {
			return err
		}
	}
}

// entry passes over the entry e and reads it where it is a link script.
func (p *payload) entry(e untrusted.Entry, r io.Reader) error {
	name, err := entryName(e.Name)
	if err == nil {
		err = p.place(name, e.Link)
	}
	if err != nil {
		return err
	}
	i := slices.IndexFunc(p.out, func(s scripttext.Script) bool { return s.Name == name })
	if i < 0 {
		if pkg, action, ok := linkScript(name); !ok || action != preLink || pkg != fold(p.name) {
			return nil
		}
		if len(p.out) == scripttext.MaxScripts || slices.ContainsFunc(p.out, func(s scripttext.Script) bool { return fold(s.Name) == fold(name) }) {
			return invalid("%s is a pre-link script too many", quote(name))
		}
		i, p.out = len(p.out), append(p.out, scripttext.Script{Name: name})
	}
	if e.Hard { // its text is an earlier file's, which the pass has gone by
		p.out[i].Kind = scripttext.NotRead
		return nil
	}
	s, err := scripttext.Of(name, !e.Dir && !e.Link, e.Size, r)
	if err == nil {
		p.out[i] = s
	}
	return err
}

// place refuses an entry a client could write over what Quader read of the package or through which it could reach another script: one of
// info/ behind the run that was read, and a folder of link scripts that is a link.
func (p *payload) place(name string, link bool) error {
	first, _, _ := strings.Cut(name, "/")
	inInfo := p.one && !p.infoEnded && inInfo(name)
	if fold(first) == strings.TrimSuffix(infoDir, "/") && !inInfo {
		return invalid("the payload holds %s", quote(name))
	}
	p.infoEnded = p.infoEnded || p.inInfo && !inInfo
	p.inInfo = inInfo
	if link {
		for _, d := range linkFolders {
			if fold(name) == fold(d.folder) {
				return invalid("the folder %s is a link", quote(name))
			}
		}
	}
	return nil
}

// openPayload opens the tar that holds the package's files, under the rules info/ is walked by; names are the names it reserves.
func openPayload(ctx context.Context, src Source, f FileName, work *workmem.Meter, names untrusted.TarOption) (*untrusted.TarReader, func(), error) {
	opts := []untrusted.TarOption{untrusted.PassBounds(payloadEntriesBound, maxPayloadBytes), untrusted.ContainedSymlinks(), untrusted.HardLinks(), names}
	if f.Type == TarBz2 {
		rc, err := src.Open()
		if err != nil {
			return nil, nil, err
		}
		tr := untrusted.NewTarGz(ctx, rc, untrusted.DefaultLimits(), append(opts, untrusted.Bzip2Compressed(), untrusted.SourceSize(src.Size()))...)
		return tr, func() { tr.Close(); _ = rc.Close() }, nil
	}
	z, members, err := openConda(ctx, src, f, untrusted.DefaultLimits().StreamBytes)
	if err != nil {
		return nil, nil, err
	}
	rc, err := z.OpenEntry(*members["pkg-"+f.Stem()+".tar.zst"], maxPayloadBytes)
	if err != nil {
		z.Close()
		return nil, nil, err
	}
	tr := untrusted.NewTarGz(ctx, bufio.NewReaderSize(rc, payloadBuffer), untrusted.DefaultLimits(),
		append(opts, untrusted.ZstdCharged(untrusted.MaxNeededWindow, work.Add))...)
	return tr, func() { tr.Close(); _ = rc.Close(); z.Close() }, nil
}

func isInvalid(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeCondaInvalidPackage
}
