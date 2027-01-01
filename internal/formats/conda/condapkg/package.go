package condapkg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The bounds of a read (R-CONDA-004). What the walk of info/ decompresses is held to the caller's StreamBytes, in both forms (Q-CONDA-86).
const (
	// MaxInfoFileBytes bounds each of info/index.json, info/run_exports.json and info/about.json.
	MaxInfoFileBytes = 1 << 20
	// MaxInfoEntries bounds the entries the walk of info/ passes, and those before an info/ that lies last (H-4050). It is the bound of a
	// pass that keeps nothing but their names (R-ARCH-028): packages ship their test suites in info/, more files than the default 10,000.
	MaxInfoEntries = 50_000
	// maxMetadataBytes bounds a .conda's metadata.json.
	maxMetadataBytes = 64 << 10
	// formatVersion is the conda_pkg_format_version of a .conda (CEP-35).
	formatVersion = 2
)

// infoEntries is the bound of entries a walk applies; a test lowers it to cross it with a few.
var infoEntries = MaxInfoEntries

// The info files Quader reads whole; of the lists of files (scripts.go) it reads the paths of the link scripts.
const (
	indexJSON      = "info/index.json"
	runExportsJSON = "info/run_exports.json"
	aboutJSON      = "info/about.json"
	infoDir        = "info/"
)

// reserved are the info files Quader reads, the lists of files among them; each has one spelling in the package (Q-ARCH-1586).
var reserved = untrusted.Reserve(indexJSON, runExportsJSON, aboutJSON, pathsJSON, filesList)

// Source is a stored package file as the reader takes it; formats.Spooled is one.
type Source interface {
	Size() int64
	Open() (io.ReadCloser, error)
	ReaderAt() (io.ReaderAt, error)
}

// Package is what Quader reads of a package file with info/: its name and its info files. The payload stays in the file.
type Package struct {
	File  FileName
	Index Index
	// RunExports is info/run_exports.json, compacted (CEP-21), nil when the file has none.
	RunExports json.RawMessage
	// About is info/about.json as the file holds it, nil when the file has none: the view's facts (R-CONDA-022).
	About json.RawMessage
	// LinkScripts are the paths of the package's link scripts by its list of files, in the order they run (R-CONDA-11570); LinkScriptsRead
	// is false where the file has no list Quader reads: nothing is known of them then.
	LinkScripts     []string
	LinkScriptsRead bool
}

// Read reads the package file f names from src within l (R-ARCH-028) and checks it against its path's subdir (R-CONDA-004): a .conda's
// metadata.json and its info member, a .tar.bz2's info/ entries, and index.json against the file name and the subdir. l's Deadline
// bounds the whole read and its StreamBytes what the walk of info/ decompresses, in a .conda the compressed info member too; its Entries
// does not reach the walk, which has [MaxInfoEntries]. What the decoder of a .conda allocates is charged to the work memory of ctx until
// the read ends (Q-CONDA-81). A file it does not read, or not within the Deadline, is 400 conda_invalid_package with the reason; the end of
// ctx, a failure of the source and the memory guard's refusal pass through.
func Read(ctx context.Context, src Source, f FileName, subdir string, l untrusted.Limits) (Package, error) {
	// The guard's wait ends with the request, not with the deadline of the read: a read that finds no room is the guard's refusal.
	work := workmem.NewMeter(ctx, 1) // exact: each charge is known before its work
	defer work.Release()
	timed, cancel := l.Context(ctx)
	defer cancel()
	files := infoFiles{linked: map[string]string{}, lists: newLinkList(f.Name, l, work)}
	var err error
	if f.Type == TarBz2 {
		err = readTarBz2(timed, src, l, &files)
	} else {
		err = readConda(timed, src, f, l, work, &files)
	}
	if err != nil {
		return Package{}, refusal(timed, err)
	}
	p := Package{File: f, RunExports: files.runExports, About: files.about}
	if p.Index, err = ParseIndex(files.index, l); err != nil {
		return Package{}, err
	}
	if err := p.Index.Check(f, subdir); err != nil {
		return Package{}, err
	}
	p.LinkScripts, p.LinkScriptsRead = files.lists.scripts()
	return p, nil
}

// refusal turns a bound, the time of the read among them, or a structure the readers refuse into 400 conda_invalid_package; the memory
// guard's refusal, the end of the request and the source's failure pass through.
func refusal(ctx context.Context, err error) error {
	var e *errs.Error
	if errors.As(err, &e) && e.Kind == errs.Unavailable {
		return err // before the request, which may have ended while the guard was asked
	}
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	if e != nil && e.Code == errs.CodeCondaInvalidPackage {
		return err
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		var detail string
		if e != nil {
			detail = e.Detail
		}
		return errs.E(errs.Invalid, errs.CodeCondaInvalidPackage,
			"The file is not a conda package Quader reads: "+strings.TrimSuffix(detail, ".")+".", errs.WithCause(err))
	}
	return err
}

// infoFiles are the info files a reader found.
type infoFiles struct {
	index, runExports, about []byte
	linked                   map[string]string // an info file that is a hard link, the earlier file of the archive it is a name of
	lists                    *linkList         // the lists of the package's files
}

// keep takes the content of an info file the reader found, checked as a JSON object within l; run_exports.json, which goes into the
// shard every client reads, as one two parsers read alike.
func (fs *infoFiles) keep(name string, data []byte, l untrusted.Limits) error {
	if name == runExportsJSON {
		doc, err := compactObject(name, data, l)
		fs.runExports = doc
		return err
	}
	var obj map[string]json.RawMessage
	if err := untrusted.UnmarshalJSON(data, l, &obj); err != nil || obj == nil {
		return invalid("%s is not a JSON object", name)
	}
	switch name {
	case indexJSON:
		fs.index = data
	case aboutJSON:
		fs.about = data
	}
	return nil
}

// wanted reports whether an entry is one of the info files Quader reads.
func wanted(name string) bool {
	return name == indexJSON || name == runExportsJSON || name == aboutJSON
}

// readConda reads a .conda: its metadata.json names the format version 2 or is empty; the info member is a Zstandard-compressed tar of info/
// alone, walked to its end. The pkg member is not opened.
func readConda(ctx context.Context, src Source, f FileName, l untrusted.Limits, work *workmem.Meter, fs *infoFiles) error {
	maxInfo := l.Tighten(untrusted.DefaultLimits()).StreamBytes
	z, members, err := openConda(ctx, src, f, maxInfo)
	if err != nil {
		return err
	}
	defer z.Close()
	if err := checkMetadata(z, *members["metadata.json"]); err != nil {
		return err
	}
	return readInfo(l, fs, func(lim untrusted.Limits) (*infoTar, error) {
		rc, err := z.OpenEntry(*members["info-"+f.Stem()+".tar.zst"], maxInfo)
		if err != nil {
			return nil, err
		}
		return infoMember(ctx, rc, lim, work), nil
	})
}

// openConda opens a .conda (CEP-35): a zip of exactly the members metadata.json, info-<stem>.tar.zst and pkg-<stem>.tar.zst, each stored.
func openConda(ctx context.Context, src Source, f FileName, maxInfo int64) (*untrusted.ZipReader, map[string]*untrusted.ZipEntry, error) {
	ra, err := src.ReaderAt()
	if err != nil {
		return nil, nil, err
	}
	z, err := untrusted.NewZipDeclared(ctx, ra, src.Size(), untrusted.Limits{
		Entries: 3, UncompressedBytes: maxMetadataBytes, Ratio: untrusted.DefaultLimits().Ratio, ManifestEntryBytes: maxMetadataBytes,
		// Only a member no larger than an info member may be counts towards the declared total: the pkg member is not read with info/.
		StreamBytes: 3 * maxInfo, DeclaredEntryCap: maxInfo,
	})
	if err != nil {
		return nil, nil, err
	}
	members, err := condaMembers(z, f)
	if err != nil {
		z.Close()
		return nil, nil, err
	}
	return z, members, nil
}

// condaMembers are the three members of the .conda z named f, by name.
func condaMembers(z *untrusted.ZipReader, f FileName) (map[string]*untrusted.ZipEntry, error) {
	members := map[string]*untrusted.ZipEntry{"metadata.json": nil, "info-" + f.Stem() + ".tar.zst": nil, "pkg-" + f.Stem() + ".tar.zst": nil}
	entries := z.Entries()
	for i := range entries {
		e := &entries[i]
		if _, ok := members[e.Name]; !ok || e.Dir {
			const why = "the member %s is not one of a .conda named %s"
			if memberOfAnother(e.Name) {
				return nil, elsewhere(why, quote(e.Name), f.String())
			}
			return nil, invalid(why, quote(e.Name), f.String())
		}
		if e.Size != e.CompressedSize {
			return nil, invalid("the member %s is compressed; a .conda's members are stored", quote(e.Name))
		}
		members[e.Name] = e
	}
	for name, e := range members {
		if e == nil {
			return nil, invalid("the member %s is missing", quote(name))
		}
	}
	return members, nil
}

// memberOfAnother reports whether name is one a .conda of another file name holds: its info or pkg member.
func memberOfAnother(name string) bool {
	return strings.HasSuffix(name, ".tar.zst") && (strings.HasPrefix(name, "info-") || strings.HasPrefix(name, "pkg-"))
}

// checkMetadata reads metadata.json: a JSON object whose conda_pkg_format_version is 2, or no byte at all, which conda-package-handling
// wrote before 1.8.0 (Q-CONDA-82).
func checkMetadata(z *untrusted.ZipReader, e untrusted.ZipEntry) error {
	data, err := z.ReadEntry(e, maxMetadataBytes)
	if err != nil || len(data) == 0 {
		return err
	}
	var m struct {
		Version json.Number `json:"conda_pkg_format_version"`
	}
	if err := untrusted.UnmarshalJSON(data, untrusted.Limits{}, &m); err != nil {
		return invalid("metadata.json is not a JSON object")
	}
	if m.Version.String() != fmt.Sprint(formatVersion) {
		return invalid("metadata.json names the format version %s, not %d", quote(m.Version.String()), formatVersion)
	}
	return nil
}

// infoTar is the tar that holds info/, opened at its start.
type infoTar struct {
	*untrusted.TarReader
	src io.Closer
	// pass is shown the cleaned name of every entry before it is read, and refuses it.
	pass func(name string, e untrusted.Entry) error
}

// Close closes the reader and the member it reads.
func (t *infoTar) Close() error {
	t.TarReader.Close()
	return t.src.Close()
}

// next is the next entry with its cleaned name; io.EOF after the last.
func (t *infoTar) next() (untrusted.Entry, string, error) {
	e, err := t.Next()
	if err != nil {
		return e, "", err
	}
	name, err := entryName(e.Name)
	if err == nil {
		err = t.pass(name, e)
	}
	return e, name, err
}

// infoMember is a .conda's info member: every entry lies below info/, the info files Quader reads are files read whole, and the tar
// reader's rules hold for every entry (a name used twice, a second spelling of an info file Quader reads, a link that leaves the archive,
// a hard link to no earlier file). The walk keeps nothing else, so its bounds are those of a pass: the StreamBytes of lim and
// [MaxInfoEntries], without the ratio of the archive as a whole (Q-CONDA-86). The decoder's window is the malware walk's (Q-ARCH-7330); what it allocates is charged to work before it
// does.
func infoMember(ctx context.Context, rc io.ReadCloser, lim untrusted.Limits, work *workmem.Meter) *infoTar {
	work.Release() // the decoder of the walk before
	tr := untrusted.NewTarGz(ctx, rc, lim, untrusted.ZstdCharged(untrusted.MaxNeededWindow, work.Add), untrusted.PassBounds(infoEntries, 0),
		untrusted.WithoutArchiveRatio(), untrusted.ContainedSymlinks(), untrusted.HardLinks(), untrusted.ReservedNames(reserved))
	return &infoTar{TarReader: tr, src: rc, pass: func(name string, e untrusted.Entry) error {
		if !inInfo(name) && (name != "" || !e.Dir) { // the root ./ of a tar written from inside the package lies above info/
			return invalid("the info member holds %s, which lies outside info/", quote(e.Name))
		}
		return nil
	}}
}

// readTarBz2 reads a .tar.bz2 until the run of info/ entries has ended (Q-CONDA-26): conda-package-handling writes info/ first, so the
// walk stops before the first entry outside info/ after one inside it, and decompresses the whole file only when info/ lies at its end
// (H-4050). Its bounds are infoMember's (Q-CONDA-86). Every entry the walk passes is held to the tar reader's rules; the entry it stops
// before and every one after it are not seen (H-4051).
func readTarBz2(ctx context.Context, src Source, l untrusted.Limits, fs *infoFiles) error {
	return readInfo(l, fs, func(lim untrusted.Limits) (*infoTar, error) {
		rc, err := src.Open()
		if err != nil {
			return nil, err
		}
		inRun := false
		runEnds := func(name string) bool { return inRun && !inInfo(strings.TrimPrefix(name, "./")) }
		tr := untrusted.NewTarGz(ctx, rc, lim, untrusted.Bzip2Compressed(), untrusted.PassBounds(infoEntries, 0), untrusted.WithoutArchiveRatio(),
			untrusted.ContainedSymlinks(), untrusted.HardLinks(), untrusted.SourceSize(src.Size()), untrusted.StopBefore(runEnds), untrusted.ReservedNames(reserved))
		return &infoTar{TarReader: tr, src: rc, pass: func(name string, _ untrusted.Entry) error {
			inRun = inInfo(name)
			return nil
		}}, nil
	})
}

// readInfo walks the tar open hands out to its end and reads the info files Quader reads. One that is a hard link has its content in an
// earlier file, which has passed when the link is met: a second walk reads it there and ends at the last such file (Q-ARCH-10800).
func readInfo(l untrusted.Limits, fs *infoFiles, open func(untrusted.Limits) (*infoTar, error)) error {
	lim := l.Tighten(untrusted.Limits{ManifestEntryBytes: MaxInfoFileBytes})
	err := walkInfo(lim, open, func(tr *untrusted.TarReader, e untrusted.Entry, name string) (bool, error) {
		if isList(name) {
			return false, fs.lists.read(tr, e, name)
		}
		return false, readWanted(tr, e, name, lim, fs)
	})
	if err != nil || len(fs.linked) == 0 {
		return err
	}
	return walkInfo(lim, open, func(tr *untrusted.TarReader, _ untrusted.Entry, name string) (bool, error) {
		err := fs.readLinked(tr, name, lim)
		return len(fs.linked) == 0, err
	})
}

// infoVisitor is shown an entry with its cleaned name; done ends the walk.
type infoVisitor func(tr *untrusted.TarReader, e untrusted.Entry, name string) (done bool, err error)

// walkInfo opens the tar and shows see each entry, to the archive's end or until see is done.
func walkInfo(lim untrusted.Limits, open func(untrusted.Limits) (*infoTar, error), see infoVisitor) error {
	tr, err := open(lim)
	if err != nil {
		return err
	}
	defer tr.Close()
	for {
		e, name, err := tr.next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if done, err := see(tr.TarReader, e, name); done || err != nil {
			return err
		}
	}
}

// inInfo is whether an entry's name, without its leading "./", is info/ or lies below it.
func inInfo(name string) bool {
	return name == strings.TrimSuffix(infoDir, "/") || strings.HasPrefix(name, infoDir)
}

// readWanted reads the current entry when it is an info file Quader reads; such a file is a regular file or a hard link to one, which it
// notes for readLinked.
func readWanted(tr *untrusted.TarReader, e untrusted.Entry, name string, l untrusted.Limits, fs *infoFiles) error {
	if !wanted(name) {
		return nil
	}
	if e.Dir || e.Link {
		return invalid("%s is not a regular file", name)
	}
	if e.Hard {
		fs.linked[name] = e.Target
		return nil
	}
	data, err := tr.ReadEntry(MaxInfoFileBytes)
	if err != nil {
		return err
	}
	return fs.keep(name, data, l)
}

// readLinked reads the current entry, the file name, as each info file that is a hard link to it.
func (fs *infoFiles) readLinked(tr *untrusted.TarReader, name string, l untrusted.Limits) error {
	var data []byte
	for _, info := range [...]string{indexJSON, runExportsJSON, aboutJSON} {
		if target, ok := fs.linked[info]; !ok || target != name {
			continue
		}
		if data == nil {
			var err error
			if data, err = tr.ReadEntry(MaxInfoFileBytes); err != nil {
				return err
			}
		}
		if err := fs.keep(info, data, l); err != nil {
			return err
		}
		delete(fs.linked, info)
	}
	return nil
}

// entryName is an entry's name cleaned, so info/./index.json is the info/index.json it unpacks to, and "" for the root "./". It is
// refused when it leaves the archive: an absolute name, a ".." segment or a backslash, which conda-package-handling's extraction refuses
// too.
func entryName(n string) (string, error) {
	n = strings.TrimPrefix(n, "./")
	if strings.HasPrefix(n, "/") || strings.ContainsRune(n, '\\') {
		return "", invalid("the entry %s lies outside the archive", quote(n))
	}
	n = strings.TrimSuffix(n, "/")
	for _, s := range strings.Split(n, "/") {
		if s == ".." {
			return "", invalid("the entry %s lies outside the archive", quote(n))
		}
	}
	if n == "" {
		return "", nil
	}
	return path.Clean(n), nil
}
