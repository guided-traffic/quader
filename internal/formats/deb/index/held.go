package index

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// heldBatch is how many paragraphs MergeHeld asks about at once: one statement per batch, and the batch is all a merge holds of them.
const heldBatch = 500

// HeldCandidate is a paragraph of a virtual repository's previous index that MergeHeld asks about: a member's package file that no
// member's current index lists.
type HeldCandidate struct {
	// Member is the key of the member whose path the paragraph's Filename names.
	Member string
	// File is the member's path of the file and the SHA-256 the paragraph names.
	File rows.HeldFile

	name, version, arch string
	paragraph           []byte
}

// MergeHeld keeps what a remote member holds after its upstream dropped it (R-DEB-025, Q-REPO-494): it streams prev, the virtual
// repository's previous merged index of the same suite, component and architecture, after the members' current paragraphs went into w,
// and writes each paragraph again, unchanged, whose package, version and architecture no member listed this time (seen), whose member
// keep admits for the package name and version (a remote member that is still a member, its delivery rules, patterns and claims), and
// whose file the member still holds with the paragraph's SHA-256 (holds, asked per batch). A paragraph that names no member path is left
// out. It returns the files it kept, by member. A held file can be downloaded without the upstream, so v, the cached-only index of the
// same build (Q-DEB-148), takes each such paragraph by its own set of what it kept: also one whose package another member lists without
// holding it.
func MergeHeld(ctx context.Context, w ParagraphSink, seen *Seen, prev io.Reader, keep func(member, name, version string) bool,
	holds func([]HeldCandidate) ([]bool, error), v *Variant,
) (map[string][]rows.HeldFile, error) {
	out := map[string][]rows.HeldFile{}
	var batch []HeldCandidate
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		held, err := holds(batch)
		if err != nil {
			return err
		}
		if len(held) != len(batch) {
			return fmt.Errorf("index: %d answers for %d held paragraphs", len(held), len(batch))
		}
		for i, c := range batch {
			if !held[i] {
				continue
			}
			if err := v.add(c); err != nil {
				return err
			}
			added, err := seen.Add(c.name, c.version, c.arch)
			if err != nil {
				return err
			}
			if !added {
				continue
			}
			if err := w.Paragraph(c.paragraph); err != nil {
				return err
			}
			out[c.Member] = append(out[c.Member], c.File)
		}
		batch = batch[:0]
		return nil
	}
	rd := newParagraphs(prev)
	for n := 0; ; n++ {
		if n%mergeCheckEvery == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		c, ok, err := rd.next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if !ok || seen.Has(c.name, c.version, c.arch) && !v.lacks(c) || !keep(c.Member, c.name, c.version) {
			continue
		}
		batch = append(batch, c)
		if len(batch) == heldBatch {
			if err := flush(); err != nil {
				return nil, err
			}
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return out, nil
}

// MergeRecorded writes, after the members' current paragraphs and what the previous generation held, the paragraph of each package file
// of a remote member whose suite and component were recorded when the member cached it (R-DEB-025, Q-DEB-13): a virtual repository
// created, or a member added, after the upstream dropped the package lists it although no generation of its own listed it. The caller
// passes the files it asked for (live, admitted by the member's rules, listed by no member now); the paragraph is the file's control
// paragraph with the member path as Filename and the Size, MD5sum and SHA256 of the stored file, as a local repository lists an upload,
// so the digests are the ones the file was verified against when it was cached (R-DEB-022). A file whose paragraph does not read, whose
// package, version or architecture is outside the grammar, or that an earlier source kept is left out. It returns the files it kept. A
// recorded file is a cached file, so v, the cached-only index of the same build (Q-DEB-148), takes each paragraph by its own set of what it
// kept.
func MergeRecorded(w ParagraphSink, seen *Seen, member string, files []rows.RecordedFile, v *Variant) ([]rows.HeldFile, error) {
	var out []rows.HeldFile
	for _, f := range files {
		p, err := control.Parse([]byte(f.Control))
		if err != nil {
			continue
		}
		name, version, arch := p.Value("Package"), p.Value("Version"), p.Value("Architecture")
		filename, ok := MemberFilename(member, f.Path)
		sum := strings.ToLower(f.SHA256)
		if !ok || filename != "members/"+member+"/"+f.Path || len(sum) != 64 || strings.Trim(sum, "0123456789abcdef") != "" ||
			!packageRE.MatchString(name) || !versionRE.MatchString(version) || !archRE.MatchString(arch) {
			continue
		}
		p = p.Without(computed()...)
		p.Fields = append(p.Fields,
			control.Field{Name: "Filename", Value: filename},
			control.Field{Name: "Size", Value: strconv.FormatInt(f.Size, 10)},
			control.Field{Name: "MD5sum", Value: f.MD5},
			control.Field{Name: "SHA256", Value: sum},
		)
		b, err := p.Bytes()
		if err != nil {
			continue
		}
		if err := v.add(HeldCandidate{name: name, version: version, arch: arch, paragraph: b}); err != nil {
			return nil, err
		}
		added, err := seen.Add(name, version, arch)
		if err != nil {
			return nil, err
		}
		if !added {
			continue
		}
		if err := w.Paragraph(b); err != nil {
			return nil, err
		}
		out = append(out, rows.HeldFile{Path: f.Path, SHA256: sum})
	}
	return out, nil
}

func newParagraphs(r io.Reader) *mergedReader { return &mergedReader{rd: control.NewReader(r, false)} }

// mergedReader reads a merged index as candidates: ok is false for a paragraph that is not one the merge writes (no member path, a
// field outside the grammar), which is skipped.
type mergedReader struct{ rd *control.Reader }

func (m *mergedReader) next() (HeldCandidate, bool, error) {
	p, err := m.rd.Next()
	if err != nil {
		return HeldCandidate{}, false, err
	}
	name, version, arch, filename := p.Value("Package"), p.Value("Version"), p.Value("Architecture"), p.Value("Filename")
	rest, ok := strings.CutPrefix(filename, "members/")
	if !ok {
		return HeldCandidate{}, false, nil
	}
	member, file, ok := strings.Cut(rest, "/")
	if mf, valid := MemberFilename(member, file); !ok || !valid || mf != filename {
		return HeldCandidate{}, false, nil
	}
	sum := p.Value("SHA256")
	if len(sum) != 64 || strings.Trim(sum, "0123456789abcdefABCDEF") != "" || !packageRE.MatchString(name) ||
		!versionRE.MatchString(version) || !archRE.MatchString(arch) {
		return HeldCandidate{}, false, nil
	}
	b, err := p.Bytes()
	if err != nil {
		return HeldCandidate{}, false, nil //nolint:nilerr // a paragraph that does not render is left out, as the merge leaves it out
	}
	return HeldCandidate{
		Member: member, File: rows.HeldFile{Path: file, SHA256: strings.ToLower(sum)},
		name: name, version: version, arch: arch, paragraph: b,
	}, true, nil
}
