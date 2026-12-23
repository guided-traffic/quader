package cran

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a remote reads of its upstream's documents (R-CRAN-015, R-CRAN-016, R-CRAN-018): a contrib directory's index, PACKAGES.gz or else
// PACKAGES (Q-CRAN-18), and src/contrib/Meta/archive.rds, each a document the engine stores as it came and the remote parses within
// bounds before it is stored (PrepareFill) and again, once per stored copy and replica, when it is served or a file is fetched:
//
//	PACKAGES[.gz] ─▶ gunzip ≤ 64 MiB ─▶ dcf records ≤ 200,000 ─▶ upstreamIndex: every entry re-rendered, an entry that leaves the root
//	                                                              dropped, a Path with a query removed (Q-CRAN-19)
//	archive.rds   ─▶ the strict reader of cran/rds, one data frame at a time (256 MiB, 3,000,000 nodes, depth 16; 1,000,000 files and
//	                 64 MiB of paths kept) ─▶ upstreamArchive (Q-CRAN-21, Q-CRAN-121)
//
// Both readers charge the replica's memory guard for what they build while they build it (Q-CRAN-122).

// MaxDocumentBytes bounds a remote's stored documents as the upstream sends them: CRAN's PACKAGES.gz of src/contrib is 2 MB and its
// archive.rds 6 MB of gzip [V-live].
const MaxDocumentBytes = 64 << 20

// The bounds of an upstream's index (R-CRAN-015, Q-CRAN-68): CRAN's src/contrib/PACKAGES is 7.6 MB for 26,163 entries of 17 fields
// [V-live 2026-12-21], 444,771 cells.
const (
	// maxIndexBytes bounds an index inflated.
	maxIndexBytes = 64 << 20
	// maxIndexEntries bounds its entries.
	maxIndexEntries = 200_000
	// maxIndexFields bounds the distinct field names of all its entries: the columns of PACKAGES.rds.
	maxIndexFields = 256
	// maxIndexCells bounds the entries times the columns: the cells of PACKAGES.rds the served index renders.
	maxIndexCells = 8_000_000
)

// indexBounds are the bounds one read of an index is held to: indexLimits in the product, smaller ones in a unit test.
type indexBounds struct{ bytes, entries, fields, cells int64 }

var indexLimits = indexBounds{bytes: maxIndexBytes, entries: maxIndexEntries, fields: maxIndexFields, cells: maxIndexCells}

// The fields of an entry the remote reads.
const (
	fieldPackage = "Package"
	fieldVersion = "Version"
	fieldPath    = "Path"
	fieldFile    = "File"
	fieldSHA256  = "SHA256"
	fieldMD5     = "MD5sum"
)

// upstreamEntry is one entry of an upstream's index as the remote serves it.
type upstreamEntry struct {
	// rec is the entry's fields as R reads them, without a Path that held a query (Q-CRAN-19).
	rec           dcf.Record
	name, version string
	// file is the file's name: its File, else <name>_<version> and the directory's extension; "" where neither says it (a custom binary
	// type's entry without File).
	file string
	// rel is the file's path below the upstream's root: the directory, the entry's Path and file.
	rel string
	// hasPath says that the entry names a Path the client joins.
	hasPath     bool
	sha256, md5 []byte
}

// upstreamIndex is a contrib directory's index of the upstream as the remote reads it.
type upstreamIndex struct {
	dir     contribDir
	entries []upstreamEntry
	// dropped counts the entries whose Path or File leaves the root (H-4412); unread those R would read otherwise, or without a name or
	// a version R reads.
	dropped, unread int
	// files are the entries by file name: of two that name one file, the one without a Path (CRAN's Recommended entries name files that
	// src/contrib holds too).
	files map[string]int
	// newest is the highest version the index lists of each name.
	newest map[string]version.Version
}

// lookup is the entry of a file, ok false for a file the index does not list.
func (x *upstreamIndex) lookup(file string) (upstreamEntry, bool) {
	if x == nil {
		return upstreamEntry{}, false
	}
	i, ok := x.files[file]
	if !ok {
		return upstreamEntry{}, false
	}
	return x.entries[i], true
}

// lists reports whether the index lists the name.
func (x *upstreamIndex) lists(name string) bool {
	if x == nil {
		return false
	}
	_, ok := x.newest[name]
	return ok
}

// indexRefused is the 502 of an upstream's index the remote does not read: the stored copy stays (R-REPO-029).
func indexRefused(dir string, err error) error {
	detail := "The upstream's index of " + dir + " is not one R reads"
	if e, ok := errs.As(err); ok && e.Detail != "" {
		detail += ": " + strings.TrimSuffix(e.Detail, ".")
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, detail+".", errs.WithCause(err))
}

// indexTooLarge is the 502 of an index past one of its bounds; count is the count past it, exact where known, else where the reader
// stopped. The bound is the format's own, marked so that a download names it as Quader's refusal and does not retry it
// (remote-curation.md R-CUR-034).
func indexTooLarge(dir, what string, key errs.BoundKey, limit, count int64) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream's index of "+dir+" holds more than "+
		strconv.FormatInt(limit, 10)+" "+what+", the most a CRAN remote reads.", errs.WithBound(key, limit, count))
}

// What a reader charges the replica's memory for what it builds (architecture.md R-ARCH-005), estimates from the types' sizes: an entry
// of an index with its place in the maps, a field of it, a package of archive.rds in the map.
const (
	entryBytes   = 512
	fieldBytes   = 64
	packageBytes = 64
	// chargeStep is how much is charged at a time.
	chargeStep = 256 << 10
)

// chargedReader charges for a text as it is read: its values are kept, and the lines they are cut out of wait for the collector.
type chargedReader struct {
	r io.Reader
	m *workmem.Meter
}

func (c chargedReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if refused := c.m.Add(2 * int64(n)); refused != nil {
		return 0, refused
	}
	return n, err
}

// notRead is the error of a read that says nothing of the document: the memory guard's refusal of m's charge, or the end of ctx.
func notRead(ctx context.Context, m *workmem.Meter) error {
	if err := m.Add(0); err != nil {
		return err
	}
	return ctx.Err()
}

// readUpstreamIndex reads an index of the directory as the upstream sent it, gzip-compressed or plain, within its bounds, and charges what
// it builds while it reads (Q-CRAN-122): every caller is charged alike, whatever it reads the index for.
func readUpstreamIndex(ctx context.Context, body io.Reader, gz bool, dir contribDir) (*upstreamIndex, error) {
	return readIndexWithin(ctx, body, gz, dir, indexLimits)
}

// readIndexWithin is readUpstreamIndex held to the bounds b.
func readIndexWithin(ctx context.Context, body io.Reader, gz bool, dir contribDir, b indexBounds) (*upstreamIndex, error) {
	r := body
	if gz {
		zr, err := gzip.NewReader(body)
		if err != nil {
			return nil, indexRefused(dir.String(), untrusted.Refused("The content is not a valid gzip stream.", errs.WithCause(err)))
		}
		defer zr.Close()
		r = zr
	}
	m := workmem.NewMeter(ctx, chargeStep)
	defer m.Release()
	x := &upstreamIndex{dir: dir, files: map[string]int{}, newest: map[string]version.Version{}}
	dr := dcf.NewReader(chargedReader{r: untrusted.WithContext(ctx, untrusted.Limit(r, b.bytes)), m: m}, dcf.Options{})
	standard := int64(len(entryFields(dir.binary())))
	columns := map[string]string{} // each name once: a record's own would hold the whole line it was cut out of
	for n := int64(0); ; n++ {
		rec, err := dr.Next()
		if errors.Is(err, io.EOF) {
			return x, nil
		}
		if err != nil {
			if stop := notRead(ctx, m); stop != nil {
				return nil, stop
			}
			if e, ok := errs.As(err); ok && e.Kind == errs.TooLarge {
				return nil, indexTooLarge(dir.String(), "bytes inflated", errs.BoundCRANIndexInflatedBytes, b.bytes, b.bytes+1)
			}
			return nil, indexRefused(dir.String(), err)
		}
		if n >= b.entries {
			return nil, indexTooLarge(dir.String(), "entries", errs.BoundCRANIndexEntries, b.entries, n+1)
		}
		if err := m.Add(entryBytes + fieldBytes*int64(len(rec.Fields))); err != nil {
			return nil, err
		}
		for i, fd := range rec.Fields {
			name, seen := columns[fd.Name]
			if !seen {
				name = strings.Clone(fd.Name)
				columns[name] = name
			}
			rec.Fields[i].Name = name
		}
		if named := int64(len(columns)); named > b.fields {
			return nil, indexTooLarge(dir.String(), "distinct field names", errs.BoundCRANIndexFieldNames, b.fields, named)
		}
		x.take(rec)
		if cells := int64(len(x.entries)) * (int64(len(columns)) + standard); cells > b.cells {
			return nil, indexTooLarge(dir.String(), "cells of entries times fields", errs.BoundCRANIndexCells, b.cells, cells)
		}
	}
}

// take adds an entry (Q-CRAN-19): one without a name and a version R reads, or whose value R would read otherwise, is counted unread;
// one whose Path or File leaves the root is counted dropped; a Path that holds a query is removed with it.
func (x *upstreamIndex) take(rec dcf.Record) {
	name, ver := rec.Value(fieldPackage), rec.Value(fieldVersion)
	v, err := version.Parse(ver)
	if !version.ValidName(name) || err != nil {
		x.unread++
		return
	}
	path, hasPath := rec.Get(fieldPath)
	if hasPath && strings.Contains(path, "?") {
		rec = without(rec, fieldPath)
		path, hasPath = "", false
	}
	file, hasFile := rec.Get(fieldFile)
	if !hasFile {
		file = defaultFile(x.dir, name, ver)
	}
	if (hasPath && leavesRoot(path)) || (hasFile && (leavesRoot(file) || strings.Contains(file, "/"))) {
		x.dropped++
		return
	}
	e := upstreamEntry{name: name, version: ver, file: file, hasPath: hasPath && path != ""}
	if file != "" {
		e.rel = x.dir.String() + "/" + file
		if e.hasPath {
			e.rel = x.dir.String() + "/" + strings.Trim(path, "/") + "/" + file
		}
		if l, ok := parsePath(e.rel); !ok || l.file != file || (l.kind != kindFile && l.kind != kindNested && l.kind != kindArchived) {
			x.dropped++
			return
		}
	}
	if rec.Check() != nil {
		x.unread++
		return
	}
	e.rec = rec
	e.sha256 = hexDigest(rec.Value(fieldSHA256), 32)
	e.md5 = hexDigest(rec.Value(fieldMD5), 16)
	x.entries = append(x.entries, e)
	if i, held := x.files[file]; file != "" && (!held || x.entries[i].hasPath && !e.hasPath) {
		x.files[file] = len(x.entries) - 1
	}
	if best, ok := x.newest[name]; !ok || version.Compare(v, best) > 0 {
		x.newest[name] = v
	}
}

// without is rec without the field name.
func without(rec dcf.Record, name string) dcf.Record {
	out := dcf.Record{Fields: make([]dcf.Field, 0, len(rec.Fields))}
	for _, f := range rec.Fields {
		if f.Name != name {
			out.Fields = append(out.Fields, f)
		}
	}
	return out
}

// defaultFile is the file R joins for an entry without File: <name>_<version> and the directory's extension; "" for a custom binary type,
// whose extension the client's type names.
func defaultFile(d contribDir, name, ver string) string {
	switch d.kind {
	case dirSource:
		return name + "_" + ver + ".tar.gz"
	case dirWindows:
		return name + "_" + ver + ".zip"
	case dirMacOS:
		return name + "_" + ver + ".tgz"
	}
	return ""
}

// leavesRoot reports a Path or File that would leave the repository's root (Q-CRAN-19): absolute, with a drive or a scheme, a `..`
// segment, a backslash or a control character.
func leavesRoot(s string) bool {
	if strings.HasPrefix(s, "/") || strings.Contains(s, `\`) || strings.Contains(s, ":") {
		return true
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// hexDigest decodes a digest of n bytes written in hex; nil for anything else.
func hexDigest(s string, n int) []byte {
	if len(s) != 2*n {
		return nil
	}
	b, err := hex.DecodeString(strings.ToLower(s))
	if err != nil {
		return nil
	}
	return b
}

// upstreamArchive is the upstream's src/contrib/Meta/archive.rds as the remote reads it: the archived files of each name.
type upstreamArchive struct {
	pkgs  map[string][]rds.ArchivedFile
	files int
}

// has reports whether the archive lists the file of the name.
func (a *upstreamArchive) has(name, file string) bool {
	if a == nil {
		return false
	}
	for _, f := range a.pkgs[name] {
		if f.Path == name+"/"+file {
			return true
		}
	}
	return false
}

// archiveRefused is the 502 of an upstream's archive.rds the strict reader does not take (Q-CRAN-21): the stored copy stays. A bound
// crossed keeps its cause, which the reader marked with the bound (rds.ErrBytes, rds.ErrNodes, rds.ErrDepth), so that a download
// names it as Quader's refusal (remote-curation.md R-CUR-034).
func archiveRefused(err error) error {
	detail := "The upstream's " + dirSources + "/" + segMeta + "/" + FileArchiveRDS + " is not one Quader reads"
	if e, ok := errs.As(err); ok && e.Detail != "" {
		detail += ": " + strings.TrimSuffix(e.Detail, ".")
	}
	code := errs.CodeUpstreamError
	if e, ok := errs.As(err); ok && e.Kind == errs.TooLarge {
		code = errs.CodeUpstreamItemTooLarge
	}
	return errs.E(errs.UpstreamFailed, code, detail+".", errs.WithCause(err))
}

// readUpstreamArchive reads an upstream's archive.rds by the strict reader, one data frame at a time (Q-CRAN-21, Q-CRAN-121), and charges
// what it builds while it reads, as readUpstreamIndex.
func readUpstreamArchive(ctx context.Context, body io.Reader) (*upstreamArchive, error) {
	return readArchiveWithin(ctx, body, rds.DefaultLimits())
}

// readArchiveWithin is readUpstreamArchive held to the bounds lim.
func readArchiveWithin(ctx context.Context, body io.Reader, lim rds.Limits) (*upstreamArchive, error) {
	m := workmem.NewMeter(ctx, chargeStep)
	defer m.Release()
	a, err := rds.ReadArchive(untrusted.WithContext(ctx, body), lim, m.Add)
	if err != nil {
		if stop := notRead(ctx, m); stop != nil {
			return nil, stop
		}
		return nil, archiveRefused(err)
	}
	if err := m.Add(packageBytes * int64(len(a))); err != nil {
		return nil, err
	}
	out := &upstreamArchive{pkgs: make(map[string][]rds.ArchivedFile, len(a))}
	for _, p := range a {
		if !version.ValidName(p.Name) {
			continue
		}
		if held, twice := out.pkgs[p.Name]; twice {
			p.Files = append(held, p.Files...)
		}
		out.pkgs[p.Name] = p.Files
		out.files += len(p.Files)
	}
	return out, nil
}

// docKey names a stored document of a repository by its digest.
type docKey struct {
	repo   int64
	path   string
	digest [32]byte
}

// parsedCache keeps what a replica parsed of the stored documents it read last, by repository, path and the stored copy's digest: a
// client's install reads an index and then many files, each of whose fetches needs it. A changed document is a new key, so nothing is
// ever stale. It holds at most max of weight, at least the last value put. A document is parsed by one of those who ask for it at a time
// (load), so that many at once hold it in memory once.
type parsedCache[V any] struct {
	mu      sync.Mutex
	entries []parsedEntry[V] // the most recently used last
	weight  int
	max     int
	of      func(V) int
	running map[docKey]*parsing[V]
}

type parsedEntry[V any] struct {
	key docKey
	v   V
}

// parsing is one parse others may wait for: done is closed when it ended, whole says that v and err are its document's answer and not the
// end of the request that ran it.
type parsing[V any] struct {
	done  chan struct{}
	v     V
	err   error
	whole bool
}

// load is the value of k: the one kept, else what parse makes of the document, kept. Who asks while another parses k waits for that parse
// and takes its answer, also its error; when the request that parses ends first, one of those who wait parses in its place. ctx ends the
// wait and the caller's own parse.
func (c *parsedCache[V]) load(ctx context.Context, k docKey, parse func() (V, error)) (V, error) {
	for {
		v, p, first := c.join(k)
		if p == nil {
			return v, nil
		}
		if first {
			return c.run(ctx, k, p, parse)
		}
		select {
		case <-ctx.Done():
			return v, ctx.Err()
		case <-p.done:
			if p.whole {
				return p.v, p.err
			}
		}
	}
}

// join is the value kept of k, else the parse of it that runs, or one the caller is to run (first).
func (c *parsedCache[V]) join(k docKey) (v V, p *parsing[V], first bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.key == k {
			c.entries = append(append(c.entries[:i:i], c.entries[i+1:]...), e)
			return e.v, nil, false
		}
	}
	if p, ok := c.running[k]; ok {
		return v, p, false
	}
	p = &parsing[V]{done: make(chan struct{})}
	if c.running == nil {
		c.running = map[docKey]*parsing[V]{}
	}
	c.running[k] = p
	return v, p, true
}

// run parses for the caller and for those who wait; a parse that panics leaves them to parse themselves.
func (c *parsedCache[V]) run(ctx context.Context, k docKey, p *parsing[V], parse func() (V, error)) (V, error) {
	defer func() {
		c.mu.Lock()
		delete(c.running, k)
		c.mu.Unlock()
		close(p.done)
	}()
	p.v, p.err = parse()
	p.whole = p.err == nil || ctx.Err() == nil
	if p.err == nil {
		c.put(k, p.v)
	}
	return p.v, p.err
}

func (c *parsedCache[V]) put(k docKey, v V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.key.repo == k.repo && e.key.path == k.path {
			c.weight -= c.of(e.v)
			c.entries = append(c.entries[:i:i], c.entries[i+1:]...)
			break
		}
	}
	c.entries = append(c.entries, parsedEntry[V]{key: k, v: v})
	c.weight += c.of(v)
	for len(c.entries) > 1 && c.weight > c.max {
		c.weight -= c.of(c.entries[0].v)
		c.entries = c.entries[1:]
	}
}

// The bounds of the parsed caches: CRAN's source index and four binary ones hold about 100,000 entries, its archive.rds 150,000 files.
const (
	cachedEntries = 400_000
	cachedFiles   = 600_000
	// cachedListBytes holds the catalogue's lists of CRAN's source index and archive.rds, about 5 MB together, for a few remotes.
	cachedListBytes = 32 << 20
)

// remoteCaches are the caches a format value keeps of its remotes' parsed documents.
type remoteCaches struct {
	indexes  parsedCache[*upstreamIndex]
	archives parsedCache[*upstreamArchive]
	// lists are the catalogue's lists of stored documents (catalogue.go), by size.
	lists parsedCache[*catalogueList]
}

func newRemoteCaches() *remoteCaches {
	return &remoteCaches{
		indexes:  parsedCache[*upstreamIndex]{max: cachedEntries, of: func(x *upstreamIndex) int { return len(x.entries) + 1 }},
		archives: parsedCache[*upstreamArchive]{max: cachedFiles, of: func(a *upstreamArchive) int { return a.files + 1 }},
		lists:    parsedCache[*catalogueList]{max: cachedListBytes, of: func(l *catalogueList) int { return int(l.size) + 1 }},
	}
}

// indexDocument reads a contrib directory's index through the engine (fresh, revalidated or fetched): PACKAGES.gz, else PACKAGES after
// its 404 (Q-CRAN-18). doc is the negative document of PACKAGES when the upstream has neither, or the engine's 404 of it is the error.
func indexDocument(ctx context.Context, rq *formats.Request, dir string) (doc *formats.RemoteDocument, gz bool, err error) {
	doc, err = rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: dir + "/" + FilePackagesGz}, "")
	switch {
	case err != nil && !errs.IsAbsent(err):
		return nil, false, err
	case err == nil && !absentDoc(doc):
		return doc, true, nil
	}
	doc, err = rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: dir + "/" + FilePackages}, "")
	return doc, false, err
}

// absentDoc reports a document the upstream does not have.
func absentDoc(doc *formats.RemoteDocument) bool {
	return doc == nil || doc.Status.Negative || doc.Bytes == nil
}

// upstreamIndexOf is a directory's stored upstream index, parsed; nil with the negative document when the upstream has none.
func (f *Format) upstreamIndexOf(ctx context.Context, rq *formats.Request, dir contribDir) (*upstreamIndex, *formats.RemoteDocument, error) {
	doc, gz, err := indexDocument(ctx, rq, dir.String())
	if err != nil || absentDoc(doc) {
		return nil, doc, err
	}
	name := FilePackages
	if gz {
		name = FilePackagesGz
	}
	key := docKey{repo: rq.RepoRef().ID, path: dir.String() + "/" + name, digest: doc.Digest}
	x, err := f.caches.indexes.load(ctx, key, func() (*upstreamIndex, error) {
		return readStored(ctx, doc, func(r io.Reader) (*upstreamIndex, error) { return readUpstreamIndex(ctx, r, gz, dir) })
	})
	if err != nil {
		return nil, nil, err
	}
	return x, doc, nil
}

// readStored reads a stored document whole, charged beside what read makes of it.
func readStored[V any](ctx context.Context, doc *formats.RemoteDocument, read func(io.Reader) (V, error)) (V, error) {
	var none V
	release, err := workmem.Charge(ctx, doc.Size)
	if err != nil {
		return none, err
	}
	defer release()
	b, err := doc.Bytes(ctx)
	if err != nil {
		return none, err
	}
	return read(bytes.NewReader(b))
}

// archivePath is the path of the archived versions.
const archivePath = dirSources + "/" + segMeta + "/" + FileArchiveRDS

// upstreamArchiveOf is the stored upstream archive.rds, parsed; nil with the negative document when the upstream has none.
func (f *Format) upstreamArchiveOf(ctx context.Context, rq *formats.Request) (*upstreamArchive, *formats.RemoteDocument, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: archivePath}, "")
	if errs.IsAbsent(err) {
		return nil, nil, nil
	}
	if err != nil || absentDoc(doc) {
		return nil, doc, err
	}
	key := docKey{repo: rq.RepoRef().ID, path: archivePath, digest: doc.Digest}
	a, err := f.caches.archives.load(ctx, key, func() (*upstreamArchive, error) {
		return readStored(ctx, doc, func(r io.Reader) (*upstreamArchive, error) { return readUpstreamArchive(ctx, r) })
	})
	if err != nil {
		return nil, nil, err
	}
	return a, doc, nil
}
