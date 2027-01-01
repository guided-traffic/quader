package cvd

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Member is one file of a container's archive (R-CLAMAV-003): its name, size and SHA-256 as the container's own index (the member
// <db>.info) lists them, and the number of its lines that are neither empty nor a comment.
type Member struct {
	Name   string
	Size   int64
	SHA256 string
	// Lines is the number of the member's lines that are neither empty nor a comment (a line starting with #). One line is one
	// signature for most kinds of signature file, not for every one.
	Lines int
}

// Bounds are the bounds of a read of the members (R-MAL-033): the entries of the archive and the bytes it decompresses to. The shared
// reader adds the compression ratio of the archive as a whole (Q-ARCH-219290).
type Bounds struct {
	Entries int
	Bytes   int64
	// RatioAllowance is what the archive may decompress to beside that ratio; the shared reader's own where it is 0.
	RatioAllowance int64
	// Deadline bounds the whole read.
	Deadline time.Duration
}

// DefaultBounds are the bounds of R-MAL-033: 1,000 entries, 2 GiB decompressed and five minutes.
func DefaultBounds() Bounds { return Bounds{Entries: 1000, Bytes: 2 << 30, Deadline: 5 * time.Minute} }

// context gives a read its time, that of [DefaultBounds] where b has none. It may lie past the time an archive's inspection has by default:
// the read keeps no member, and no client waits for it (Q-CLAMAV-20).
func (b Bounds) context(ctx context.Context) (context.Context, context.CancelFunc) {
	d := b.Deadline
	if d <= 0 {
		d = DefaultBounds().Deadline
	}
	return untrusted.PassContext(ctx, d)
}

// Archive is what a read of a container's archive found.
type Archive struct {
	// Read is false when the archive crosses a bound; nothing else is set then, and the container is stored all the same
	// (R-CLAMAV-003).
	Read bool
	// Members is the member list: the index's entries, each with its lines, and the index itself, sorted by name; without an index
	// every member as read.
	Members []Member
	// Files are the archive's regular members as read, in its order: the size and the SHA-256 computed here.
	Files []Member
	// Index is what the archive's index says; nil without one, and for an index above 1 MiB.
	Index *Index
}

// Index is the member <db>.info as libclamav reads it (cli_loadinfo): a copy of the container's header on its first line, a line
// name:size:sha256 per member, and the line DSIG:<signature>, the publisher's signature over every byte before that line. What follows
// the DSIG line counts for nothing.
type Index struct {
	// Name is the member's name.
	Name string
	// Header is its first line, "ClamAV-VDB:…", or "" where the first line is no header.
	Header string
	// Listed are its entries before the DSIG line.
	Listed []Member
	// Signed is the SHA-256 of every byte before the DSIG line; DSig the line's value, "" without a DSIG line.
	Signed [32]byte
	DSig   string
}

// maxIndex bounds the index a read keeps: ClamAV's lists a few hundred bytes per ten members.
const maxIndex = 1 << 20

// ReadMembers reads a container's archive: the bytes after the 512 of the header, a gzip-compressed tar, or a plain one where they
// start with the name COPYING, as libclamav tells them apart (the .cld freshclam writes without CompressLocalDatabase is one; its tar
// has no end blocks, which the reader takes as the end). It reads every member once, for its size, digest and line count, and keeps
// the first member named *.info as the index. An archive past a bound is not an error (Archive.Read false); one that is no tar, or one
// the bounded reader refuses (a link, a name twice), is.
//
// The caller reads a .cvd only after its signature verified, a .cld to check its index (R-MAL-033): the bytes are the publisher's, or
// come from an installation's own repository (Q-CLAMAV-5).
func ReadMembers(ctx context.Context, archive io.Reader, b Bounds) (Archive, error) {
	if b.Entries <= 0 || b.Bytes <= 0 {
		b = DefaultBounds()
	}
	l := untrusted.Limits{
		Entries: b.Entries, StreamBytes: b.Bytes, RatioAllowance: b.RatioAllowance, UncompressedBytes: 1 << 20, ManifestEntryBytes: 1 << 20,
	}
	ctx, cancel := b.context(ctx)
	defer cancel()
	br := bufio.NewReader(archive)
	var opts []untrusted.TarOption
	if head, _ := br.Peek(len(plainTarStart)); string(head) == plainTarStart {
		opts = append(opts, untrusted.Uncompressed())
	}
	tr := untrusted.NewTarGz(ctx, br, l, opts...)
	defer tr.Close()
	var a Archive
	seenIndex := false
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if untrusted.IsTooLarge(err) {
			return Archive{}, nil
		}
		if err != nil {
			return Archive{}, err
		}
		if e.Dir {
			continue
		}
		w, kept := newLineCounter(), (*capped)(nil)
		var dst io.Writer = w
		if !seenIndex && strings.HasSuffix(e.Name, ".info") {
			seenIndex, kept = true, &capped{}
			dst = io.MultiWriter(w, kept)
		}
		n, err := tr.Stream(dst)
		if untrusted.IsTooLarge(err) {
			return Archive{}, nil
		}
		if err != nil {
			return Archive{}, err
		}
		a.Files = append(a.Files, Member{Name: e.Name, Size: n, SHA256: hex.EncodeToString(w.h.Sum(nil)), Lines: w.done()})
		if kept != nil && !kept.over {
			a.Index = parseIndex(e.Name, kept.b.Bytes())
		}
	}
	a.Read, a.Members = true, members(a)
	return a, nil
}

// members is the member list of a read archive: the index's entries with the lines read, and the index itself; without an index the
// files as read.
func members(a Archive) []Member {
	var out []Member
	if a.Index == nil {
		out = append(out, a.Files...)
	} else {
		lines := map[string]int{}
		for _, f := range a.Files {
			lines[f.Name] = f.Lines
			if f.Name == a.Index.Name {
				out = append(out, f)
			}
		}
		for _, m := range a.Index.Listed {
			m.Lines = lines[m.Name]
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// plainTarStart is how libclamav (cli_tgzload) tells a plain tar from a gzip: its first entry is COPYING, whose name opens the archive.
const plainTarStart = "COPYING"

// dsigPrefix starts the index's line of the publisher's signature.
const dsigPrefix = "DSIG:"

// parseIndex reads an index as cli_loadinfo does: the first line is the header's copy, every line up to the first DSIG line an entry,
// and the signature covers every byte before that line.
func parseIndex(name string, b []byte) *Index {
	ix := &Index{Name: name}
	for off := 0; off < len(b); {
		end := bytes.IndexByte(b[off:], '\n')
		next := len(b)
		if end >= 0 {
			next = off + end + 1
		}
		line := strings.TrimRight(string(b[off:next]), "\n")
		if strings.HasPrefix(line, dsigPrefix) {
			ix.Signed, ix.DSig = sha256.Sum256(b[:off]), strings.TrimPrefix(line, dsigPrefix)
			return ix
		}
		line = strings.TrimRight(line, "\r")
		switch {
		case off == 0 && strings.HasPrefix(line, headerMagic):
			ix.Header = line
		case off > 0:
			if m, ok := indexLine(line); ok {
				ix.Listed = append(ix.Listed, m)
			}
		}
		off = next
	}
	ix.Signed = sha256.Sum256(b)
	return ix
}

// capped keeps what is written to it up to maxIndex bytes; over is true once more came.
type capped struct {
	b    bytes.Buffer
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.b.Len()+len(p) > maxIndex {
		c.over = true
	} else if !c.over {
		c.b.Write(p)
	}
	return len(p), nil
}

// lineCounter hashes a member and counts its lines that are neither empty nor a comment.
type lineCounter struct {
	h       hash.Hash
	lines   int
	content bool
	comment bool
	start   bool
}

func newLineCounter() *lineCounter { return &lineCounter{h: sha256.New(), start: true} }

func (c *lineCounter) Write(p []byte) (int, error) {
	c.h.Write(p)
	for _, b := range p {
		if b == '\n' {
			c.endLine()
			continue
		}
		if c.start && b == '#' {
			c.comment = true
		}
		if b != ' ' && b != '\t' && b != '\r' {
			c.content = true
		}
		c.start = false
	}
	return len(p), nil
}

func (c *lineCounter) endLine() {
	if c.content && !c.comment {
		c.lines++
	}
	c.content, c.comment, c.start = false, false, true
}

func (c *lineCounter) done() int {
	if !c.start {
		c.endLine()
	}
	return c.lines
}

// indexLine reads one line of a container's index: name:size:sha256, a SHA-256 of 64 hex digits. The header's copy and the DSIG line
// do not have that shape.
func indexLine(line string) (Member, bool) {
	f := strings.Split(line, ":")
	if len(f) != 3 || f[0] == "" || len(f[0]) > 255 || len(f[2]) != 64 {
		return Member{}, false
	}
	size, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil || size < 0 {
		return Member{}, false
	}
	if _, err := hex.DecodeString(f[2]); err != nil {
		return Member{}, false
	}
	return Member{Name: f[0], Size: size, SHA256: strings.ToLower(f[2])}, true
}
