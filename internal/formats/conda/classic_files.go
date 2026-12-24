package conda

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"sync"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A remote whose upstream has no shard index holds a package file to its record in the stored classic index (R-CONDA-014), which has no
// order a reader could use: a record is found by reading up to it, and a file without one by reading the whole. A replica reads each
// stored index once and keeps what it needs of every record (Q-CONDA-85).

// The bounds of what a replica keeps, 64 bytes a file (Q-CONDA-85, H-5015).
const (
	// maxClassicIndexFiles bounds the files of one index: one with more is read again for every file that is not stored.
	maxClassicIndexFiles = 250_000
	// maxClassicFiles bounds the files of all indexes over all repositories, 64 MB: past it the index used least recently is dropped.
	// Five subdirs of Anaconda's main (linux-64, win-64, linux-aarch64, osx-arm64, noarch) list 611,188 together.
	maxClassicFiles = 1_000_000
)

// The charge of a read to the replica's memory guard (architecture.md Q-ARCH-1080): what a record holds at most while its index is read,
// the old and the new array of the growing list, and the step of the charge. What is kept of the read is not charged.
const (
	classicRecordCharge = 160
	classicChargeStep   = 1 << 20
)

// listedFile is what a remote needs of one record of a classic index: which file it is of, and what the file is held to.
type listedFile struct {
	name   [16]byte // fileHash
	record fileRecord
}

// fileHash stands for a file's name in the section of its type: the first half of a SHA-256.
func fileHash(t condapkg.Type, file string) [16]byte {
	sum := sha256.Sum256(append([]byte{byte(t)}, file...))
	return [16]byte(sum[:16])
}

// listedFiles are the files a classic index lists.
type listedFiles struct {
	files []listedFile // by name
	// bad is the refusal the reader ended with, nil where it read the document to its end: files holds the records before it.
	bad error
	// over is set, and files empty, for an index that lists more files than a replica keeps.
	over bool
}

// record is what a file is held to, found as a scan of the document up to its record finds it: a file no record names is not listed.
func (l *listedFiles) record(file condapkg.FileName) (fileRecord, error) {
	i, ok := slices.BinarySearchFunc(l.files, fileHash(file.Type, file.String()), func(f listedFile, h [16]byte) int {
		return bytes.Compare(f.name[:], h[:])
	})
	switch {
	case ok:
		return l.files[i].record, nil
	case l.bad != nil:
		return fileRecord{}, invalidUpstream("classic index", l.bad)
	}
	return fileRecord{}, nil
}

// readListed reads the classic index r to its end, or to the first record past max, and charges work before it keeps a record: the
// guard's refusal ends the read.
func readListed(r io.Reader, max int, work *workmem.Meter) (*listedFiles, error) {
	out := &listedFiles{}
	var busy error
	err := eachRecord(r, func(e repodata.Entry) bool {
		if out.over = len(out.files) == max; out.over {
			return false
		}
		if busy = work.Add(classicRecordCharge); busy != nil {
			return false
		}
		out.files = append(out.files, listedFile{name: fileHash(e.Type, e.File), record: classicFacts(e.Record)})
		return true
	})
	switch {
	case busy != nil:
		return nil, busy
	case out.over:
		return &listedFiles{over: true}, nil
	case untrusted.IsRefused(err) || untrusted.IsTooLarge(err):
		out.bad = err
	case err != nil: // the read of the store, or the request's end
		return nil, err
	}
	byName := func(a, b listedFile) int { return bytes.Compare(a.name[:], b.name[:]) }
	slices.SortStableFunc(out.files, byName)
	// The first record of a name stands, as for a reader that stops at it. The clone lets go of what append reserved.
	out.files = slices.Clone(slices.CompactFunc(out.files, func(a, b listedFile) bool { return a.name == b.name }))
	return out, nil
}

// eachRecord hands the records of the classic index r to visit until it returns false.
func eachRecord(r io.Reader, visit func(repodata.Entry) bool) error {
	rd := repodata.NewReader(r, untrusted.DefaultLimits())
	for {
		e, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if !visit(e) {
			return nil
		}
	}
}

// classicFiles are the files of the classic indexes a replica read last. An index is read by one of those who ask for it at a time.
type classicFiles struct {
	perIndex int // the files of one index that is kept
	kept     *docCache[*listedFiles]
	mu       sync.Mutex
	reads    map[docKey]*indexRead
}

// newClassicFiles keeps indexes of at most perIndex files, and at most total files over all of them.
func newClassicFiles(perIndex, total int) *classicFiles {
	return &classicFiles{
		perIndex: perIndex,
		kept:     &docCache[*listedFiles]{max: total, weight: func(l *listedFiles) int { return len(l.files) + 1 }},
		reads:    map[docKey]*indexRead{},
	}
}

// indexRead is a read others may wait for: done is closed when it ended; answered says that files and err are the document's answer and
// not the end of the request that read it.
type indexRead struct {
	done     chan struct{}
	files    *listedFiles
	err      error
	answered bool
}

// load is what is kept under k, else what read makes of the document, kept. Who asks while another reads waits and takes its answer, also
// its error; when the request that reads ends first, one of those who wait reads in its place. ctx ends the wait and the caller's own read.
func (c *classicFiles) load(ctx context.Context, k docKey, read func() (*listedFiles, error)) (*listedFiles, error) {
	for {
		files, r, first := c.join(k)
		switch {
		case r == nil:
			return files, nil
		case first:
			c.run(ctx, k, r, read)
			return r.files, r.err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-r.done:
			if r.answered {
				return r.files, r.err
			}
		}
	}
}

// join is what is kept under k, else the read of it that runs, or one the caller is to run (first).
func (c *classicFiles) join(k docKey) (files *listedFiles, r *indexRead, first bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if files, ok := c.kept.get(k); ok {
		return files, nil, false
	}
	if r, ok := c.reads[k]; ok {
		return nil, r, false
	}
	r = &indexRead{done: make(chan struct{})}
	c.reads[k] = r
	return nil, r, true
}

// run reads for the caller and for those who wait; a read that panics leaves them to read themselves.
func (c *classicFiles) run(ctx context.Context, k docKey, r *indexRead, read func() (*listedFiles, error)) {
	defer func() {
		c.mu.Lock()
		delete(c.reads, k)
		c.mu.Unlock()
		close(r.done)
	}()
	r.files, r.err = read()
	r.answered = r.err == nil || ctx.Err() == nil
	if r.err == nil {
		c.kept.put(k, r.files)
	}
}

// classicRecord is a file's record in the stored classic index of its subdir (R-CONDA-014): the .zst, else the plain document; a subdir
// without either, or a file it does not list, leaves the file unlisted.
func (f *Format) classicRecord(ctx context.Context, rq *formats.Request, cp condaPath) (fileRecord, error) {
	doc, zst, err := classicDoc(ctx, rq, cp.subdir, false)
	if err != nil || doc.Status.Negative || doc.Open == nil {
		return fileRecord{}, err
	}
	k := docKey{repo: rq.RepoRef().ID, subdir: cp.subdir, digest: doc.Digest}
	all, err := f.classics.load(ctx, k, func() (*listedFiles, error) {
		rc, err := openDoc(ctx, doc, zst)
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		work := workmem.NewMeter(ctx, classicChargeStep)
		defer work.Release()
		return readListed(untrusted.WithContext(ctx, rc), f.classics.perIndex, work)
	})
	switch {
	case err != nil:
		return fileRecord{}, err
	case all.over:
		return scanClassic(ctx, doc, zst, cp.file)
	}
	return all.record(cp.file)
}

// scanClassic finds a file's record by reading the stored classic index doc up to it, for an index a replica does not keep.
func scanClassic(ctx context.Context, doc *formats.RemoteDocument, zst bool, file condapkg.FileName) (fileRecord, error) {
	rc, err := openDoc(ctx, doc, zst)
	if err != nil {
		return fileRecord{}, err
	}
	defer rc.Close()
	var out fileRecord
	name := file.String()
	err = eachRecord(untrusted.WithContext(ctx, rc), func(e repodata.Entry) bool {
		if e.File != name || e.Type != file.Type {
			return true
		}
		out = classicFacts(e.Record)
		return false
	})
	if untrusted.IsRefused(err) || untrusted.IsTooLarge(err) {
		err = invalidUpstream("classic index", err)
	}
	return out, err
}

// classicFacts reads a classic record's sha256 and size from the members a client reads (their exact names); a record without a sha256 of
// 64 hex digits leaves the file unlisted.
func classicFacts(record []byte) fileRecord {
	members, err := untrusted.JSONObject(record, untrusted.DefaultLimits())
	if err != nil {
		return fileRecord{}
	}
	var m struct {
		SHA256 string
		Size   *int64
	}
	for name, to := range map[string]any{"sha256": &m.SHA256, "size": &m.Size} {
		if raw, ok := members[name]; ok && json.Unmarshal(raw, to) != nil {
			return fileRecord{}
		}
	}
	out := fileRecord{size: -1}
	if m.Size != nil {
		out.size = *m.Size
	}
	if len(m.SHA256) == 2*sha256.Size {
		if _, err := hex.Decode(out.sha256[:], []byte(m.SHA256)); err == nil {
			out.listed = true
		}
	}
	return out
}
