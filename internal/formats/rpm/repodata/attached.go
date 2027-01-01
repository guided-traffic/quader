package repodata

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The attached documents of a root (R-RPM-011, Q-RPM-16): their names below the root, their types in repomd.xml and how they are
// served.
const (
	NameComps      = "comps.xml"
	NameModules    = "modules.yaml"
	NameUpdateinfo = "updateinfo.xml"
)

// AttachedKind is one of the three attached documents: its file name below the root, and the data elements repomd.xml names it with.
type AttachedKind struct {
	Name string
	// Plain is the type of the document as uploaded ("group"), "" when it is served compressed only; Zst is the type of its zstd frame.
	Plain, Zst string
}

// AttachedKinds are the documents a root may hold, in the order of repomd.xml: the group file both plain and compressed, as
// createrepo_c -g writes it (dnf 4 reads either), the module metadata and the advisories compressed.
func AttachedKinds() []AttachedKind {
	return []AttachedKind{
		{Name: NameComps, Plain: "group", Zst: "group_zst"},
		{Name: NameModules, Zst: "modules"},
		{Name: NameUpdateinfo, Zst: "updateinfo"},
	}
}

// AttachedKindOf returns the kind of an attached document's file name.
func AttachedKindOf(name string) (AttachedKind, bool) {
	for _, k := range AttachedKinds() {
		if k.Name == name {
			return k, true
		}
	}
	return AttachedKind{}, false
}

// CheckAttached holds an attached document to its kind (R-RPM-011, R-RPM-016) with the readers the merge of a virtual repository runs over
// it (R-RPM-020), so every document a local root serves merges: a group file is well-formed XML whose one root element is comps, an
// advisory file one whose one root element is updates, a module file YAML documents each of a module kind. body is bounded by the caller
// and never held whole. The end of ctx, a read of body that fails and the memory guard's refusal pass through.
func CheckAttached(ctx context.Context, name string, body io.Reader, lim Limits) error {
	r := &sourceErr{r: untrusted.WithContext(ctx, body)}
	err := checkAttached(ctx, name, r, lim)
	if err != nil && r.err != nil {
		return r.err // a reader would call the cut document malformed
	}
	return err
}

func checkAttached(ctx context.Context, name string, r io.Reader, lim Limits) error {
	skip := func(xml.StartElement) element { return nil }
	switch name {
	case NameComps:
		_, err := stream(r, rootSpec{file: "comps", local: "comps", alone: true, child: skip}, lim)
		return err
	case NameUpdateinfo:
		_, err := stream(r, rootSpec{file: "updateinfo", local: "updates", alone: true, child: skip}, lim)
		return err
	case NameModules:
		n, err := eachModule(ctx, r, lim, func(m module, _ []byte) error {
			if !m.known {
				return invalid("modules", "a document of the kind %.64q, not modulemd, modulemd-defaults, modulemd-obsoletes or modulemd-translations", m.kind)
			}
			return nil
		})
		if err == nil && n == 0 {
			return invalid("modules", "no YAML document")
		}
		return err
	}
	return invalid(name, "not an attached document of a root")
}

// sourceErr keeps the error, other than its end, that a reader's source returned.
type sourceErr struct {
	r   io.Reader
	err error
}

func (s *sourceErr) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}
	return n, err
}

// locationStart is how the line of the location element of a primary entry starts, as Render writes it.
const locationStart = `  <location href="`

// RelocatePrimary returns a package's primary frame with its location href replaced, and the new entry's bytes: what a change of the
// folder depth makes of a stored entry whose root moved (R-RPM-002, Q-RPM-45). The entry is one Render wrote, whose text and attributes
// are escaped, so its one location element is the only line that starts with locationStart. It is copied line by line into its new frame
// and never held uncompressed; the room Render left holds the longest location (Limits.EntryBytes).
func RelocatePrimary(ctx context.Context, frame []byte, href string) (moved []byte, size int64, err error) {
	lim := DefaultLimits()
	zr, err := untrusted.NewZstdReaderMax(ctx, bytes.NewReader(frame), int64(lim.ElementBytes))
	if err != nil {
		return nil, 0, err
	}
	enc, release := entryEncoder()
	defer release()
	var moveErr error
	moved, size, err = frameOf(enc, Primary, lim.TokenBytes, lim.ElementBytes, func(w *xmlw) {
		moveErr = relocate(w, bufio.NewReader(zr), href)
	})
	if moveErr != nil {
		return nil, 0, moveErr
	}
	return moved, size, err
}

// relocate copies the primary entry of r to w with the location href.
func relocate(w *xmlw, r *bufio.Reader, href string) error {
	locations := 0
	for lineStart := true; ; {
		// A line longer than the buffer comes in parts; the location's is shorter.
		line, err := r.ReadSlice('\n')
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
			return err
		}
		if lineStart && bytes.HasPrefix(line, []byte(locationStart)) {
			if !bytes.HasSuffix(line, []byte("/>\n")) {
				return invalid("primary", "the location element is not closed")
			}
			locations++
			w.empty(1, "location", "href", href)
		} else if _, err := w.out.Write(line); err != nil {
			return err
		}
		if errors.Is(err, io.EOF) {
			break
		}
		lineStart = err == nil
	}
	if locations != 1 {
		return invalid("primary", "the entry holds no single location element")
	}
	return nil
}
