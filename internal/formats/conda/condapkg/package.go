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

// The info files Quader reads.
const (
	indexJSON      = "info/index.json"
	runExportsJSON = "info/run_exports.json"
	aboutJSON      = "info/about.json"
	infoDir        = "info/"
)

// reserved are the info files; each has one spelling in the package (Q-ARCH-1586).
var reserved = untrusted.Reserve(indexJSON, runExportsJSON, aboutJSON)

// Source is a stored package file as the reader takes it; formats.Spooled is one.
type Source interface {
	Size() int64
	Open() (io.ReadCloser, error)
	ReaderAt() (io.ReaderAt, error)
}

// Package is what Quader reads of a package file: its name and its info files. The rest of the file stays in the file.
type Package struct {
	File  FileName
	Index Index
	// RunExports is info/run_exports.json, compacted (CEP-21), nil when the file has none.
	RunExports json.RawMessage
	// About is info/about.json as the file holds it, nil when the file has none: the view's facts (R-CONDA-022).
	About json.RawMessage
}

// Read reads the package file f names from src within l (R-ARCH-028) and checks it against its path's subdir (R-CONDA-004): a .conda's
// metadata.json and its info member, a .tar.bz2's info/ entries, and index.json against the file name and the subdir. l's Deadline
// bounds the whole read and its StreamBytes what the walk of info/ decompresses, in a .conda the compressed info member too; its Entries
// does not reach the walk, which has [MaxInfoEntries]. What the decoder of a .conda allocates is charged to the work memory of ctx until
// the read ends (Q-CONDA-81). A file it does not read is 400 conda_invalid_package with the reason; a cancelled context, a failure of the
// source and the memory guard's refusal pass through.
func Read(ctx context.Context, src Source, f FileName, subdir string, l untrusted.Limits) (Package, error) {
	// The guard's wait ends with the request, not with the deadline of the read: a read that finds no room is the guard's refusal.
	work := workmem.NewMeter(ctx, 1) // exact: each charge is known before its work
	defer work.Release()
	ctx, cancel := l.Context(ctx)
	defer cancel()
	var files infoFiles
	var err error
	if f.Type == TarBz2 {
		files, err = readTarBz2(ctx, src, l)
	} else {
		files, err = readConda(ctx, src, f, l, work)
	}
	if err != nil {
		return Package{}, refusal(ctx, err)
	}
	p := Package{File: f, RunExports: files.runExports, About: files.about}
	if p.Index, err = ParseIndex(files.index, l); err != nil {
		return Package{}, err
	}
	if err := p.Index.Check(f, subdir); err != nil {
		return Package{}, err
	}
	return p, nil
}

// refusal turns a bound or a structure the readers refuse into 400 conda_invalid_package; the memory guard's refusal, the context's end
// and the source's failure pass through.
func refusal(ctx context.Context, err error) error {
	var e *errs.Error
	if errors.As(err, &e) && e.Kind == errs.Unavailable {
		return err // before the deadline, which may have passed while the guard was asked
	}
	if cerr := ctx.Err(); cerr != nil {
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

// readConda reads a .conda (CEP-35): a zip of exactly the members metadata.json, info-<stem>.tar.zst and pkg-<stem>.tar.zst, each
// stored; metadata.json names the format version 2 or is empty; the info member is a Zstandard-compressed tar of info/ alone, walked to its
// end. The pkg member is never opened.
func readConda(ctx context.Context, src Source, f FileName, l untrusted.Limits, work *workmem.Meter) (infoFiles, error) {
	ra, err := src.ReaderAt()
	if err != nil {
		return infoFiles{}, err
	}
	maxInfo := l.Tighten(untrusted.DefaultLimits()).StreamBytes
	z, err := untrusted.NewZipDeclared(ctx, ra, src.Size(), untrusted.Limits{
		Entries: 3, UncompressedBytes: maxMetadataBytes, Ratio: untrusted.DefaultLimits().Ratio, ManifestEntryBytes: maxMetadataBytes,
		// Only a member no larger than an info member may be counts towards the declared total; the pkg member is never read.
		StreamBytes: 3 * maxInfo, DeclaredEntryCap: maxInfo,
	})
	if err != nil {
		return infoFiles{}, err
	}
	members := map[string]*untrusted.ZipEntry{"metadata.json": nil, "info-" + f.Stem() + ".tar.zst": nil, "pkg-" + f.Stem() + ".tar.zst": nil}
	entries := z.Entries()
	for i := range entries {
		e := &entries[i]
		if _, ok := members[e.Name]; !ok || e.Dir {
			return infoFiles{}, invalid("the member %s is not one of a .conda named %s", quote(e.Name), f.String())
		}
		if e.Size != e.CompressedSize {
			return infoFiles{}, invalid("the member %s is compressed; a .conda's members are stored", quote(e.Name))
		}
		members[e.Name] = e
	}
	for name, e := range members {
		if e == nil {
			return infoFiles{}, invalid("the member %s is missing", quote(name))
		}
	}
	if err := checkMetadata(z, *members["metadata.json"]); err != nil {
		return infoFiles{}, err
	}
	rc, err := z.OpenEntry(*members["info-"+f.Stem()+".tar.zst"], maxInfo)
	if err != nil {
		return infoFiles{}, err
	}
	defer rc.Close()
	return walkInfo(ctx, rc, l, work)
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

// walkInfo walks a .conda's info member to its end: every entry lies below info/, the info files Quader reads are regular files read
// whole, and the tar reader's rules hold for every entry (a name used twice, a second spelling of an info file Quader reads, a link that
// leaves the archive, a hard link). It keeps nothing else, so its bounds are those of a pass: l's StreamBytes and [MaxInfoEntries]
// (Q-CONDA-86). The decoder's window is the malware walk's (Q-ARCH-7330); what it allocates is charged to work before it does.
func walkInfo(ctx context.Context, r io.Reader, l untrusted.Limits, work *workmem.Meter) (infoFiles, error) {
	lim := l.Tighten(untrusted.Limits{ManifestEntryBytes: MaxInfoFileBytes})
	tr := untrusted.NewTarGz(ctx, r, lim, untrusted.ZstdCharged(untrusted.MaxNeededWindow, work.Add), untrusted.PassBounds(infoEntries, 0),
		untrusted.ContainedSymlinks(), untrusted.ReservedNames(reserved))
	var fs infoFiles
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fs, nil
		}
		if err != nil {
			return infoFiles{}, err
		}
		name, err := entryName(e.Name)
		if err != nil {
			return infoFiles{}, err
		}
		if e.Dir && name == "" { // the root ./ of a tar written from inside the package
			continue
		}
		if !inInfo(name) {
			return infoFiles{}, invalid("the info member holds %s, which lies outside info/", quote(e.Name))
		}
		if err := readWanted(tr, e, name, lim, &fs); err != nil {
			return infoFiles{}, err
		}
	}
}

// readTarBz2 reads a .tar.bz2 until the run of info/ entries has ended (Q-CONDA-26): conda-package-handling writes info/ first, so the
// walk stops before the first entry outside info/ after one inside it, and decompresses the whole file only when info/ lies at its end
// (H-4050). Its bounds are walkInfo's (Q-CONDA-86). Every entry the walk passes is held to the tar reader's rules; the entry it stops
// before and every one after it are not seen (H-4051), so a hard link of the content to a file of info/, which Python's tarfile writes
// after info/, never refuses the file (H-4053).
func readTarBz2(ctx context.Context, src Source, l untrusted.Limits) (infoFiles, error) {
	rc, err := src.Open()
	if err != nil {
		return infoFiles{}, err
	}
	defer rc.Close()
	lim := l.Tighten(untrusted.Limits{ManifestEntryBytes: MaxInfoFileBytes})
	inRun := false
	runEnds := func(name string) bool { return inRun && !inInfo(strings.TrimPrefix(name, "./")) }
	tr := untrusted.NewTarGz(ctx, rc, lim, untrusted.Bzip2Compressed(), untrusted.PassBounds(infoEntries, 0), untrusted.ContainedSymlinks(),
		untrusted.SourceSize(src.Size()), untrusted.StopBefore(runEnds), untrusted.ReservedNames(reserved))
	var fs infoFiles
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fs, nil
		}
		if err != nil {
			return infoFiles{}, err
		}
		name, err := entryName(e.Name)
		if err != nil {
			return infoFiles{}, err
		}
		inRun = inInfo(name)
		if err := readWanted(tr, e, name, lim, &fs); err != nil {
			return infoFiles{}, err
		}
	}
}

// inInfo is whether an entry's name, without its leading "./", is info/ or lies below it.
func inInfo(name string) bool {
	return name == strings.TrimSuffix(infoDir, "/") || strings.HasPrefix(name, infoDir)
}

// readWanted reads the current entry when it is an info file Quader reads; such a file is a regular file.
func readWanted(tr *untrusted.TarReader, e untrusted.Entry, name string, l untrusted.Limits, fs *infoFiles) error {
	if !wanted(name) {
		return nil
	}
	if e.Dir || e.Link {
		return invalid("%s is not a regular file", name)
	}
	data, err := tr.ReadEntry(MaxInfoFileBytes)
	if err != nil {
		return err
	}
	return fs.keep(name, data, l)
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
