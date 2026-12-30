package repodata

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"sort"
	"strconv"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// Kind is a metadata file built of the packages' entries.
type Kind int

// The three files of every root (R-RPM-005).
const (
	Primary Kind = iota
	Filelists
	Other
)

// Type is the file's type in repomd.xml.
func (k Kind) Type() string { return [...]string{"primary", "filelists", "other"}[k] }

// Head is the uncompressed start of the file up to its first package, for count packages.
func (k Kind) Head(count int) []byte {
	const decl = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"
	n := strconv.Itoa(count)
	switch k {
	case Primary:
		return []byte(decl + `<metadata xmlns="` + NSCommon + `" xmlns:rpm="` + NSRPM + `" packages="` + n + "\">\n")
	case Filelists:
		return []byte(decl + `<filelists xmlns="` + NSFilelists + `" packages="` + n + "\">\n")
	default:
		return []byte(decl + `<otherdata xmlns="` + NSOther + `" packages="` + n + "\">\n")
	}
}

// Tail is the uncompressed end of the file after its last package, without a line feed, as createrepo_c ends it.
func (k Kind) Tail() []byte {
	return []byte([...]string{"</metadata>", "</filelists>", "</otherdata>"}[k])
}

var encoder = sync.OnceValue(func() *zstd.Encoder {
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		panic(err) // the options are constant
	}
	return enc
})

// Frame compresses b into one zstd frame with its content checksum (Q-RPM-6). Frames concatenate: a reader of zstd reads a file of
// frames as the concatenation of their contents.
func Frame(b []byte) []byte { return encoder().EncodeAll(b, nil) }

// Frames are a package's entries as stored with its row: one zstd frame each.
type Frames struct {
	Primary, Filelists, Other []byte
}

// Entries are a package's entries as Render writes them, with what they count against the bounds of the root that lists them.
type Entries struct {
	Frames
	Size Sizes
}

// Sizes are what a package's entries take of a reader: the bytes of each, uncompressed, and what the row of its primary entry keeps
// (PackageRow.KeptBytes). They are counted where the entries are written and stored with the package's row (Q-RPM-4250).
type Sizes struct {
	Primary, Filelists, Other, Kept int64
}

// entryWindow is the window of an entry's frame: what the encoder keeps of an entry it writes, and a reader of the frame allocates.
const entryWindow = 2 << 20

// entryEncoders are the encoders entries are written through. One allocates its window with the first entry above a block of 128 KiB.
var entryEncoders = sync.Pool{New: func() any {
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedDefault), zstd.WithWindowSize(entryWindow))
	if err != nil {
		panic(err) // the options are constant
	}
	return enc
}}

// entryEncoder takes an encoder of entries and returns it with what puts it back.
func entryEncoder() (enc *zstd.Encoder, release func()) {
	enc = entryEncoders.Get().(*zstd.Encoder) //nolint:forcetypeassert // the pool holds nothing else
	return enc, func() {
		enc.Reset(nil)
		entryEncoders.Put(enc)
	}
}

// frameOf returns the frame of the entry of kind k that write writes, compressed by enc as it is written, and the entry's bytes. An entry of more than max bytes or
// with a token of more than token bytes is an *rpmfile.Error that names the part of the package (Q-RPM-2900).
func frameOf(enc *zstd.Encoder, k Kind, token, max int, write func(*xmlw)) (compressed []byte, size int64, err error) {
	var frame bytes.Buffer
	enc.Reset(&frame)
	out := bufio.NewWriter(enc)
	x := &xmlw{}
	entry := &entryWriter{out: out, of: x, kind: k, token: token, max: max}
	x.out = entry
	write(x)
	if entry.err != nil {
		return nil, 0, entry.err
	}
	if err := errors.Join(out.Flush(), enc.Close()); err != nil {
		return nil, 0, fmt.Errorf("repodata: an entry does not compress: %w", err)
	}
	return frame.Bytes(), int64(entry.n), nil
}

// Of returns the frame of kind k.
func (f Frames) Of(k Kind) []byte { return [...][]byte{f.Primary, f.Filelists, f.Other}[k] }

// Data is one file a root's repomd.xml names.
type Data struct {
	// Type is the type in repomd.xml: primary, filelists, other, group, group_zst, modules, updateinfo.
	Type string
	// Checksum is the hex SHA-256 of the file as served.
	Checksum string
	// Size is the file's size as served.
	Size int64
	// Location is the file's path below the root: repodata/<sha256>-<name>.
	Location string
	// Timestamp is the build's time (R-RPM-012), which the file itself does not depend on: a build sets it with repomd.xml.
	Timestamp int64
}

// Writer writes one metadata file of a root from its packages' frames: the frame of its head, the packages' frames as they are
// and the frame of its end, compressing nothing but the head and the end (Q-RPM-6).
type Writer struct {
	kind  Kind
	w     io.Writer
	sum   hash.Hash
	n     int64
	count int
	added int
}

// NewWriter starts the file of kind k for count packages on w.
func NewWriter(w io.Writer, k Kind, count int) (*Writer, error) {
	fw := &Writer{kind: k, w: w, sum: sha256.New(), count: count}
	return fw, fw.write(Frame(k.Head(count)))
}

// Add writes one package's frame of the writer's kind.
func (fw *Writer) Add(frame []byte) error {
	fw.added++
	return fw.write(frame)
}

// AddChunk writes a frame that holds n packages' entries of the writer's kind: a merged chunk of a virtual repository (Chunker).
func (fw *Writer) AddChunk(frame []byte, n int) error {
	fw.added += n
	return fw.write(frame)
}

// AddChunks copies frames that hold n packages' entries together, one after the other: the merged file of a virtual repository whose
// count was known only once it was merged.
func (fw *Writer) AddChunks(frames io.Reader, n int) error {
	fw.added += n
	_, err := io.Copy(rawWriter{fw}, frames)
	return err
}

// rawWriter writes frames to a Writer without counting their packages.
type rawWriter struct{ fw *Writer }

func (w rawWriter) Write(b []byte) (int, error) { return len(b), w.fw.write(b) }

func (fw *Writer) write(b []byte) error {
	n, err := fw.w.Write(b)
	fw.n += int64(n)
	fw.sum.Write(b[:n])
	return err
}

// Close writes the end of the file and returns its entry for repomd.xml, whose Timestamp is the caller's to set. It fails when the
// frames added are not the count the head announced.
func (fw *Writer) Close() (Data, error) {
	if fw.added != fw.count {
		return Data{}, fmt.Errorf("repodata: %d frames written to a %s file of %d packages", fw.added, fw.kind.Type(), fw.count)
	}
	if err := fw.write(Frame(fw.kind.Tail())); err != nil {
		return Data{}, err
	}
	sum := hex.EncodeToString(fw.sum.Sum(nil))
	return Data{
		Type: fw.kind.Type(), Checksum: sum, Size: fw.n,
		Location: "repodata/" + sum + "-" + fw.kind.Type() + ".xml.zst",
	}, nil
}

// Attached returns a root's attached document (R-RPM-011) as the file served under repomd.xml's type typ and its entry: compressed
// into one frame and named <sha256>-<name>.zst when compress is set, else as it is under <sha256>-<name>.
func Attached(typ, name string, content []byte, compress bool, timestamp int64) ([]byte, Data) {
	body := content
	if compress {
		body, name = Frame(content), name+".zst"
	}
	s := sha256.Sum256(body)
	sum := hex.EncodeToString(s[:])
	return body, Data{Type: typ, Checksum: sum, Size: int64(len(body)), Timestamp: timestamp, Location: "repodata/" + sum + "-" + name}
}

// typeRank orders the data elements of repomd.xml: the package files, then the attached documents, then any other by its type.
func typeRank(typ string) (int, bool) {
	for i, t := range [...]string{"primary", "filelists", "other", "group", "group_zst", "modules", "updateinfo"} {
		if t == typ {
			return i, true
		}
	}
	return 0, false
}

// RepoMD renders repomd.xml of a root: its revision (the build's time, R-RPM-012) and its files, each with its checksum, location,
// timestamp and size, and without open-checksum and open-size (Q-RPM-6).
func RepoMD(revision int64, files []Data) []byte {
	files = append([]Data(nil), files...)
	sort.SliceStable(files, func(i, j int) bool {
		ri, iok := typeRank(files[i].Type)
		rj, jok := typeRank(files[j].Type)
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		}
		return files[i].Type < files[j].Type
	})
	var out bytes.Buffer
	w := &xmlw{out: &out}
	w.raw("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	w.raw(`<repomd xmlns="` + NSRepo + `" xmlns:rpm="` + NSRPM + "\">\n")
	w.text(1, "revision", itoa(revision))
	for _, d := range files {
		w.open(1, "data", "type", d.Type)
		w.raw("\n")
		w.open(2, "checksum", "type", "sha256")
		w.esc(d.Checksum, false)
		w.raw("</checksum>\n")
		w.empty(2, "location", "href", d.Location)
		w.text(2, "timestamp", itoa(d.Timestamp))
		w.text(2, "size", itoa(d.Size))
		w.line(1, "</data>")
	}
	w.raw("</repomd>\n")
	return out.Bytes()
}

// chunkBytes is how much of a merged file a Chunker compresses into one frame.
const chunkBytes = 1 << 20

// Chunker collects the package elements a virtual repository merges into one of its files (R-RPM-019) as zstd frames of about a MiB
// each: each element followed by a line feed, as createrepo_c writes them.
type Chunker struct {
	// To takes each frame and the number of its packages as it is cut; nil keeps them in Frames and Counts.
	To     func(frame []byte, n int) error
	buf    []byte
	n      int
	Frames [][]byte
	// Counts are the packages of each frame kept; Total those of every frame.
	Counts []int
	Total  int
	// Bytes is the size of the merged elements, uncompressed.
	Bytes int64
}

// Add appends one package element. It fails when To does.
func (c *Chunker) Add(raw []byte) error {
	c.buf = append(append(c.buf, raw...), '\n')
	c.n++
	c.Total++
	c.Bytes += int64(len(raw)) + 1
	if len(c.buf) >= chunkBytes {
		return c.Flush()
	}
	return nil
}

// Flush compresses what was added since the last frame into a frame of its own. It fails when To does.
func (c *Chunker) Flush() error {
	if c.n == 0 {
		return nil
	}
	frame, n := Frame(c.buf), c.n
	c.buf, c.n = c.buf[:0], 0
	if c.To != nil {
		return c.To(frame, n)
	}
	c.Frames, c.Counts = append(c.Frames, frame), append(c.Counts, n)
	return nil
}
