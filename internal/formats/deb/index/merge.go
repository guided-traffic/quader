package index

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // the MD5Sum field of a Release is a compatibility field (R-DEB-011)
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/ulikunitz/xz"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/membertag"
)

// MaxMergedParagraphs bounds one merged index (R-DEB-034): the set of the packages kept so far holds at most this many 128-bit hashes.
const MaxMergedParagraphs = 1_000_000

// ErrTooMany is the failure of a merge that would keep more paragraphs than the bound.
var ErrTooMany = errors.New("index: the merged index would have more than 1,000,000 paragraphs")

// PackagesWriter writes one Packages file as a stream (R-DEB-010, R-DEB-025, Q-DEB-38): each paragraph goes through the hashes of the
// uncompressed content and into the compressed variants, whose bytes leave through the writers the caller gave. Nothing of the file is
// kept, plain or compressed; the writer holds the windows of the compressors. Equal paragraphs in equal order give equal bytes.
type PackagesWriter struct {
	plain, md5 hash.Hash
	size       int64
	zw         *gzip.Writer
	xw         *xz.Writer
	n          int
}

// NewPackagesWriter starts a Packages file: gz takes its Packages.gz and xzTo its Packages.xz, nil for a repository without that variant
// (deb.compression lists xz).
func NewPackagesWriter(gz, xzTo io.Writer) (*PackagesWriter, error) {
	w := &PackagesWriter{plain: sha256.New(), md5: md5.New()} //nolint:gosec // see the import
	w.zw, _ = gzip.NewWriterLevel(gz, gzip.BestCompression)   // the level is valid; no name and no time, so equal content gives equal bytes
	if xzTo != nil {
		xw, err := xz.NewWriter(xzTo)
		if err != nil {
			return nil, err
		}
		w.xw = xw
	}
	return w, nil
}

// Paragraph appends one rendered paragraph (it ends in a newline); a blank line separates it from the one before.
func (w *PackagesWriter) Paragraph(p []byte) error {
	if w.n > 0 {
		if err := w.write([]byte{'\n'}); err != nil {
			return err
		}
	}
	w.n++
	return w.write(p)
}

func (w *PackagesWriter) write(b []byte) error {
	w.plain.Write(b)
	w.md5.Write(b)
	w.size += int64(len(b))
	if _, err := w.zw.Write(b); err != nil {
		return err
	}
	if w.xw != nil {
		if _, err := w.xw.Write(b); err != nil {
			return err
		}
	}
	return nil
}

// Paragraphs is the number of paragraphs written.
func (w *PackagesWriter) Paragraphs() int { return w.n }

// Close ends the file and its compressed variants, whose writers the caller closes. listed is the entry of the uncompressed file in the
// hash lists of the Release; base is its path relative to dists/<suite>/ ("main/binary-amd64/Packages").
func (w *PackagesWriter) Close(base string) (listed File, err error) {
	if err := w.zw.Close(); err != nil {
		return File{}, err
	}
	if w.xw != nil {
		if err := w.xw.Close(); err != nil {
			return File{}, err
		}
	}
	return File{Path: base, Size: w.size, SHA256: hex.EncodeToString(w.plain.Sum(nil)), MD5: hex.EncodeToString(w.md5.Sum(nil))}, nil
}

// Seen is the bounded set of the packages a merge kept, as 128-bit hashes of the package, version and architecture (Q-DEB-38).
type Seen struct {
	m   map[[16]byte]struct{}
	max int
}

// NewSeen makes a set that holds at most max hashes; 0 is MaxMergedParagraphs.
func NewSeen(max int) *Seen {
	if max <= 0 {
		max = MaxMergedParagraphs
	}
	return &Seen{m: map[[16]byte]struct{}{}, max: max}
}

// Add records a package, version and architecture; added is false when an earlier member kept it already. It fails with ErrTooMany
// when the set is full.
func (s *Seen) Add(pkg, version, arch string) (added bool, err error) {
	key := seenKey(pkg, version, arch)
	if _, dup := s.m[key]; dup {
		return false, nil
	}
	if len(s.m) >= s.max {
		return false, ErrTooMany
	}
	s.m[key] = struct{}{}
	return true, nil
}

// Has reports whether the set holds a package, version and architecture.
func (s *Seen) Has(pkg, version, arch string) bool {
	_, ok := s.m[seenKey(pkg, version, arch)]
	return ok
}

func seenKey(pkg, version, arch string) [16]byte {
	h := sha256.New()
	for _, part := range []string{pkg, version, arch} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	var key [16]byte
	copy(key[:], h.Sum(nil))
	return key
}

// Len is the number of hashes held.
func (s *Seen) Len() int { return len(s.m) }

var (
	packageRE = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]+$`)
	versionRE = regexp.MustCompile(`^[0-9A-Za-z][A-Za-z0-9.+~:-]*$`)
	archRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// MemberFilename is the Filename of a merged paragraph: members/<member tag>/<the member's Filename> (R-DEB-025, formats.MemberTag). ok is
// false for a member that is no tag and for a Filename that is empty, absolute, holds a backslash or a dot segment, so a member never points
// outside its own paths (R-DEB-034).
func MemberFilename(member, filename string) (string, bool) {
	if !membertag.Valid(member) || filename == "" || strings.HasPrefix(filename, "/") || strings.Contains(filename, `\`) {
		return "", false
	}
	for _, seg := range strings.Split(filename, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
	}
	return "members/" + member + "/" + path.Clean(filename), true
}

// mergeCheckEvery is how many paragraphs a merge reads between two looks at its context.
const mergeCheckEvery = 256

// ParagraphSink takes the paragraphs of a merge in order: a PackagesWriter streams them into the compressed variants, Plain keeps them.
type ParagraphSink interface {
	Paragraph(p []byte) error
}

// Plain is a ParagraphSink that keeps the plain index in memory, for a merge of documents that are small (the contract's Merge).
type Plain struct {
	buf bytes.Buffer
	n   int
}

// Paragraph appends a paragraph, a blank line after the one before.
func (p *Plain) Paragraph(b []byte) error {
	if p.n > 0 {
		p.buf.WriteByte('\n')
	}
	p.n++
	p.buf.Write(b)
	return nil
}

// Bytes is the merged index.
func (p *Plain) Bytes() []byte { return p.buf.Bytes() }

// MergeResult counts what a member's index gave a merge.
type MergeResult struct {
	Kept int
	// Skipped are the paragraphs left out because they are not valid (a name outside the grammar, a Filename that points elsewhere).
	Skipped int
	// Others are the paragraphs the member's patterns, the claims or an earlier member left out.
	Others int
}

// MergeMember streams the paragraphs of one member's index, plain, into w in the member's own order: a paragraph is kept when keep
// admits its binary package name and version (the member's patterns, the pin rules and claims, R-DEB-025, and a remote member's delivery
// rules, R-DEB-036) and no earlier member kept the same package, version and architecture. The Filename of a kept paragraph becomes the
// member path of member, the member's tag; every other field stays as the member serves it. A paragraph that does not validate is left out and counted, as the parse
// of a remote does (R-DEB-034). With v, the paragraphs keep admits go into the cached-only index too, by its own set of what it kept
// (Variant).
func MergeMember(ctx context.Context, w ParagraphSink, seen *Seen, member string, r io.Reader, keep func(name, version string) bool, v *Variant) (MergeResult, error) {
	var res MergeResult
	rd := control.NewReader(r, false)
	var batch []HeldCandidate
	for n := 0; ; n++ {
		// A merge of a large index is CPU work between reads: the cancellation of a shutdown is looked at every few paragraphs, so the
		// job that runs it stops in a moment and is released instead of holding the shutdown past its deadline (F-124).
		if n%mergeCheckEvery == 0 {
			if err := ctx.Err(); err != nil {
				return res, err
			}
		}
		p, err := rd.Next()
		if errors.Is(err, io.EOF) {
			return res, v.flush(batch)
		}
		if err != nil {
			return res, fmt.Errorf("index: a member's index does not read: %w", err)
		}
		name, version, arch := p.Value("Package"), p.Value("Version"), p.Value("Architecture")
		filename, ok := MemberFilename(member, p.Value("Filename"))
		if !ok || !packageRE.MatchString(name) || !versionRE.MatchString(version) || !archRE.MatchString(arch) {
			res.Skipped++
			continue
		}
		if !keep(name, version) {
			res.Others++
			continue
		}
		added, err := seen.Add(name, version, arch)
		if err != nil {
			return res, err
		}
		if !added && v == nil {
			res.Others++
			continue
		}
		b, err := p.With("Filename", filename).Bytes()
		if err != nil {
			res.Skipped++
			continue
		}
		if added {
			if err := w.Paragraph(b); err != nil {
				return res, err
			}
			res.Kept++
		} else {
			res.Others++
		}
		if v == nil {
			continue
		}
		c := HeldCandidate{
			Member: member, File: rows.HeldFile{Path: strings.TrimPrefix(filename, "members/"+member+"/"), SHA256: strings.ToLower(p.Value("SHA256"))},
			name: name, version: version, arch: arch, paragraph: b,
		}
		if v.Holds == nil {
			if err := v.add(c); err != nil {
				return res, err
			}
			continue
		}
		if batch = append(batch, c); len(batch) == heldBatch {
			if err := v.flush(batch); err != nil {
				return res, err
			}
			batch = batch[:0]
		}
	}
}

// Variant is the second index a merge of a virtual repository writes beside the one it builds for every caller: the cached-only index,
// which a caller who may not fill a remote member reads (R-DEB-025, Q-DEB-148). It lists a local member's paragraphs as the main index
// does, and a remote member's only where the member holds the file the paragraph names with its SHA-256, so that every file it lists can be
// downloaded without the upstream. Its set of what it kept is its own: a package a remote member lists without holding it can come from a
// later member that holds it.
type Variant struct {
	W    ParagraphSink
	Seen *Seen
	// Holds answers, for a batch of a remote member's files, whether the member holds each; nil for a local member.
	Holds func([]rows.HeldFile) ([]bool, error)
}

// add writes a paragraph into the variant unless it kept the same package, version and architecture already; a nil variant takes nothing.
func (v *Variant) add(c HeldCandidate) error {
	if v == nil {
		return nil
	}
	added, err := v.Seen.Add(c.name, c.version, c.arch)
	if err != nil || !added {
		return err
	}
	return v.W.Paragraph(c.paragraph)
}

// lacks reports whether the variant has not kept the package, version and architecture of c; a nil variant lacks nothing.
func (v *Variant) lacks(c HeldCandidate) bool {
	return v != nil && !v.Seen.Has(c.name, c.version, c.arch)
}

// flush asks Holds about a batch of a remote member's paragraphs and writes those whose file the member holds, in the member's order.
func (v *Variant) flush(batch []HeldCandidate) error {
	if v == nil || len(batch) == 0 {
		return nil
	}
	files := make([]rows.HeldFile, len(batch))
	for i, c := range batch {
		files[i] = c.File
	}
	held, err := v.Holds(files)
	if err != nil {
		return err
	}
	if len(held) != len(batch) {
		return fmt.Errorf("index: %d answers for %d files of a member", len(held), len(batch))
	}
	for i, c := range batch {
		if !held[i] {
			continue
		}
		if err := v.add(c); err != nil {
			return err
		}
	}
	return nil
}
