package rubygems

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The state of a build (R-GEMS-020): what it serves per name, one JSON line per piece of a name, in the names' order. The job writes it
// (writeState) and reads it back at its next run (readServed); a request filters it (filteredBuild). Both read it through
// walkState, which bounds no line: the bytes are Quader's own, and a line the writer may write is a line the reader takes.

// linePieceBytes is how much text of version entries one line holds, in a build's state, in its versions and in a local's; a name with more
// takes several lines (Q-GEMS-56). A line stays below what a Quader remote reads of an upstream's (index.MaxLineBytes). A variable so that a unit
// test takes several pieces of a small name.
var linePieceBytes = 256 << 10

// stateLine is a piece of a name in a build's state: its member, a part of the member's own entries and of the entries served, both in
// their order, and the MD5s of the name. More marks every piece but the name's last.
type stateLine struct {
	Name    string `json:"n"`
	Member  int64  `json:"m"`
	Raw     string `json:"r"`
	RawMD5  string `json:"rm,omitempty"`
	Entries string `json:"s"`
	MD5     string `json:"sm"`
	More    bool   `json:"more,omitempty"`
}

// errStateDamaged is the cause of an error that says a state's content does not read, unlike a failure of the store that holds it.
var errStateDamaged = errors.New("rubygems: the state of a build does not read")

func stateDamaged(why error) error {
	return errs.E(errs.Internal, errs.CodeInternal, errStateDamaged.Error(), errs.WithCause(fmt.Errorf("%w: %w", errStateDamaged, why)))
}

// pieces cuts entries where their text passes linePieceBytes, in their order; at least one piece, empty for no entries.
func pieces(es []index.Entry) [][]index.Entry {
	var out [][]index.Entry
	start, text := 0, 0
	for i, e := range es {
		n := len(e.Version) + len(e.Platform) + 3 // "-<version>-<platform>,"
		if i > start && text+n > linePieceBytes {
			out = append(out, es[start:i])
			start, text = i, 0
		}
		text += n
	}
	return append(out, es[start:])
}

// linesOf is a line of versions as a build and a local write it: several lines of the name where its entries take more than one piece, each with
// the name's MD5, which a client adds up as it does the lines of several builds.
func linesOf(l index.VersionsLine) []index.VersionsLine {
	ps := pieces(l.Versions)
	out := make([]index.VersionsLine, len(ps))
	for i, p := range ps {
		out[i] = index.VersionsLine{Name: l.Name, Versions: p, MD5: l.MD5}
	}
	return out
}

// writeState writes a name of a build's state. The pieces of its own and of its served entries end together, so its last line holds served
// entries and the one MD5 a filtered caller may be sent as it is.
func writeState(buf *bytes.Buffer, name string, s *servedName) {
	raw, served := pieces(s.raw), pieces(s.entries)
	count := max(len(raw), len(served))
	at := func(ps [][]index.Entry, i int) string {
		if i -= count - len(ps); i >= 0 {
			return index.JoinEntries(ps[i])
		}
		return ""
	}
	for i := range count {
		line, _ := json.Marshal(stateLine{ //nolint:errcheck // a struct of strings, a number and a bool marshals
			Name: name, Member: s.member, Raw: at(raw, i), RawMD5: s.rawMD5, Entries: at(served, i), MD5: s.md5, More: i < count-1,
		})
		buf.Write(line)
		buf.WriteByte('\n')
	}
}

// walkState hands the lines of a build's state to fn in order, one held at a time. A state whose content does not read is an error of the
// cause errStateDamaged; a failure of the store, the end of ctx and an error of fn are returned as they are.
func walkState(ctx context.Context, state io.Reader, fn func(l stateLine) error) error {
	src := &failedReads{r: state}
	dec := json.NewDecoder(src)
	open, name, member := false, "", int64(0) // the name whose next piece must follow
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var l stateLine
		err := dec.Decode(&l)
		switch {
		case src.err != nil:
			return src.err
		case err == io.EOF && !open: //nolint:errorlint // Decode answers io.EOF itself at the end between two values
			return nil
		case err != nil:
			return stateDamaged(err)
		case l.Name == "" || open && (l.Name != name || l.Member != member):
			return stateDamaged(fmt.Errorf("a line of %q follows an unfinished one of %q", l.Name, name))
		}
		open, name, member = l.More, l.Name, l.Member
		if err := fn(l); err != nil {
			return err
		}
	}
}

// failedReads keeps the error the store's reader ended with, which a decoder reports like the end of a cut document.
type failedReads struct {
	r   io.Reader
	err error
}

func (f *failedReads) Read(p []byte) (int, error) {
	n, err := f.r.Read(p)
	if err != nil && err != io.EOF { //nolint:errorlint // a reader's end is io.EOF itself
		f.err = err
	}
	return n, err
}

// readServed reads a build's state: every name with its pieces put together, charged to mem.
func readServed(ctx context.Context, st Store, blob rows.Blob, mem *workmem.Meter) (map[string]*servedName, error) {
	rc, err := st.OpenBlob(ctx, blob, 0, blob.Size)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	out := map[string]*servedName{}
	err = walkState(ctx, rc, func(l stateLine) error {
		if err := mem.Add(listCost(l.Raw) + listCost(l.Entries) + int64(len(l.Name)) + buildNameCost); err != nil {
			return err
		}
		raw, err := stateEntries(l.Raw)
		if err != nil {
			return err
		}
		served, err := stateEntries(l.Entries)
		if err != nil {
			return err
		}
		sv := out[l.Name]
		if sv == nil {
			out[l.Name] = &servedName{member: l.Member, raw: raw, rawMD5: l.RawMD5, entries: served, md5: l.MD5}
			return nil
		}
		sv.raw, sv.entries = append(sv.raw, raw...), append(sv.entries, served...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// stateEntries reads the entries of a line of the state.
func stateEntries(list string) ([]index.Entry, error) {
	if list == "" {
		return nil, nil
	}
	es, ok := index.ParseEntries(list)
	if !ok {
		return nil, stateDamaged(errors.New("an entry names no version"))
	}
	return es, nil
}
