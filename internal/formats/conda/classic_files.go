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
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A remote whose upstream has no shard index holds a package file to its record in the stored classic index (R-CONDA-014), which has no
// order a reader could use: a record is found by reading up to it, and a file without one by reading the whole. A replica reads each
// stored index once, or once a part, and keeps what it needs of every record in the reading cache (Q-CONDA-85, Q-CONDA-28100).

// The bounds of one reading of a classic index (Q-CONDA-85, Q-CONDA-28100).
const (
	// maxListedFiles bounds the files of one reading.
	maxListedFiles = 250_000
	// classicParts is how many readings an index with more files is kept in, each of the files whose names' hashes fall to it. A part that
	// passes the bound itself is read again for every file that is not stored (H-5015).
	classicParts = 16
	// wholeIndex is the reading of every file.
	wholeIndex = -1
	// listedFileBytes is what a listedFile takes.
	listedFileBytes = 64
)

// The charge of a read to the replica's memory guard (architecture.md Q-ARCH-1080): what a record holds at most while its index is read,
// the old and the new array of the growing list, and the step of the charge. What is kept of the read counts in the reading cache.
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
	// unread are the records left out up to there (Q-CONDA-36220).
	unread repodata.Unread
	// over is set, and files empty, where the index, or the part of it, lists more files than one reading holds.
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

// partOf is the part of an index a file falls to when the index is read in parts.
func partOf(h [16]byte) int { return int(h[0]) % classicParts }

// readListed reads the files of a part of the classic index r, or of all of it (wholeIndex), to its end or to the first record past max,
// and charges work before it keeps a record: the guard's refusal ends the read.
func readListed(r io.Reader, part, max int, work *workmem.Meter) (*listedFiles, error) {
	out := &listedFiles{}
	var busy error
	unread, err := eachRecord(r, func(e repodata.Entry) bool {
		h := fileHash(e.Type, e.File)
		if part != wholeIndex && partOf(h) != part {
			return true
		}
		if out.over = len(out.files) == max; out.over {
			return false
		}
		if busy = work.Add(classicRecordCharge); busy != nil {
			return false
		}
		out.files = append(out.files, listedFile{name: h, record: classicFacts(e.Record)})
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
	out.unread = unread
	byName := func(a, b listedFile) int { return bytes.Compare(a.name[:], b.name[:]) }
	slices.SortStableFunc(out.files, byName)
	// The first record of a name stands, as for a reader that stops at it. The clone lets go of what append reserved.
	out.files = slices.Clone(slices.CompactFunc(out.files, func(a, b listedFile) bool { return a.name == b.name }))
	return out, nil
}

// eachRecord hands the records of the classic index r to visit until it returns false, and returns those the reader left out up to there.
func eachRecord(r io.Reader, visit func(repodata.Entry) bool) (repodata.Unread, error) {
	rd := repodata.NewReader(r, untrusted.DefaultLimits())
	for {
		e, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return rd.Unread(), nil
		}
		if err != nil {
			return rd.Unread(), err
		}
		if !visit(e) {
			return rd.Unread(), nil
		}
	}
}

// classicRecord is a file's record in the stored classic index of its subdir (R-CONDA-014): the .zst, else the plain document; a subdir
// without either, or a file it does not list, leaves the file unlisted.
func (f *Format) classicRecord(ctx context.Context, rq *formats.Request, cp condaPath) (fileRecord, error) {
	doc, zst, err := f.classicDoc(ctx, rq, cp.subdir, false)
	if err != nil || doc.Status.Negative || doc.Open == nil {
		return fileRecord{}, err
	}
	load := func(part int) (*listedFiles, error) {
		return f.listedFiles(ctx, rq, cp.subdir, doc, zst, part)
	}
	all, err := load(wholeIndex)
	if err == nil && all.over {
		all, err = load(partOf(fileHash(cp.file.Type, cp.file.String())))
	}
	switch {
	case err != nil:
		return fileRecord{}, err
	case all.over:
		return scanClassic(ctx, doc, zst, cp.file)
	}
	return all.record(cp.file)
}

// listedFiles is the replica's reading of a part of the stored classic index doc, or of all of it (wholeIndex). The read that makes it
// names in the log what the index lost.
func (f *Format) listedFiles(ctx context.Context, rq *formats.Request, subdir string, doc *formats.RemoteDocument, zst bool, part int) (*listedFiles, error) {
	path := subdir + "/" + FileRepodata
	if zst {
		path = subdir + "/" + FileRepodataZst
	}
	variant := path
	if part != wholeIndex {
		variant += "#" + strconv.Itoa(part)
	}
	return formats.LoadReading(ctx, rq.Host.Readings(), readingKey(readingClassicFiles, variant, doc.Digest), func(ctx context.Context) (*listedFiles, int64, error) {
		rc, err := openDoc(ctx, doc, zst)
		if err != nil {
			return nil, 0, err
		}
		defer rc.Close()
		work := workmem.NewMeter(ctx, classicChargeStep)
		defer work.Release()
		l, err := readListed(untrusted.WithContext(ctx, rc), part, f.maxListed, work)
		if err != nil {
			return nil, 0, err
		}
		if l.unread.Count > 0 {
			observability.LoggerFrom(ctx).Warn("an upstream's classic index has records Quader does not read: a file they name is stored "+
				"unchecked, the others are held to theirs",
				"repository", rq.Repo.Name.String(), "path", path, "records", l.unread.Count, "first", l.unread.First.Error())
		}
		return l, l.bytes(), nil
	})
}

// scanClassic finds a file's record by reading the stored classic index doc up to it, for a part no reading holds.
func scanClassic(ctx context.Context, doc *formats.RemoteDocument, zst bool, file condapkg.FileName) (fileRecord, error) {
	rc, err := openDoc(ctx, doc, zst)
	if err != nil {
		return fileRecord{}, err
	}
	defer rc.Close()
	var out fileRecord
	name := file.String()
	_, err = eachRecord(untrusted.WithContext(ctx, rc), func(e repodata.Entry) bool {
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
