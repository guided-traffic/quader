package repodata

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of one merge (R-CONDA-018, Q-CONDA-30): what a merge holds is the set of names it has met and the set of the file names
// it wrote from a member's document, as 128-bit hashes.
const (
	// MaxMergedNames bounds the distinct package names of one merge: conda-forge's noarch has 24,416 [V-live].
	MaxMergedNames = 500_000
	// MaxMergedRecords bounds the records one merged index lists from its members' documents: conda-forge's noarch lists 406,250 [V-live].
	// The records of a member's Rows are not counted: the merge holds nothing of them (Q-CONDA-1590).
	MaxMergedRecords = 2_000_000
)

// ErrMergeTooLarge is the failure of a merge that would pass a bound.
var ErrMergeTooLarge = errors.New("repodata: the merged index would pass its bound of names or records")

// Member is one member of a merge, in resolution order.
type Member struct {
	// Open opens the member's classic index of the subdir, decompressed; the merge opens it twice and closes it each time. A nil
	// Open is a member without an index of the subdir, or one with Rows.
	Open func(ctx context.Context) (io.ReadCloser, error)
	// Rows are the records of a member whose index this installation writes, in place of a document of them; nil for any other.
	Rows *Rows
	// Noarch are the names the member holds in noarch, when the merge is of a platform subdir: a name in a member's noarch keeps
	// every later member's records of the name out (R-CONDA-017). Nil in a merge of noarch.
	Noarch map[string]bool
	// Keep decides whether a record is delivered (a remote's rules, R-CONDA-015); nil keeps every record. A name none of whose
	// records a member keeps is not the member's.
	Keep func(condapkg.FileName) bool
}

// Rows are a member's own records, read from where they are stored: a local repository of the installation (R-CONDA-018). They are
// trusted as a document is not: each file name is one file, each record is of its file (recordIdentity), and nothing bounds their number.
type Rows struct {
	// Names are the names the member holds in the subdir. A record of a name it leaves out is not written.
	Names iter.Seq[string]
	// Read hands add the records of section t that keep lets pass, in the order they are written in.
	Read func(ctx context.Context, t condapkg.Type, keep func(condapkg.FileName) bool, add func(Entry) error) error
}

// MergeStats counts what a merge wrote and left out of one member.
type MergeStats struct {
	// Written is the records written.
	Written int
	// Unreadable is the records left out because they do not read ([Reader]), because their file name is no conda file name or names the
	// other section's type, or because their members name another package file or an address of their own (recordIdentity).
	Unreadable int
	// First is why the first of these was left out, "" for none.
	First string
	// Duplicate is the records left out because the index already lists their file name.
	Duplicate int
}

// leave counts e as left out, for its own reason where it does not read, else for why, a format of its file name.
func (s *MergeStats) leave(e Entry, why string) {
	if s.Unreadable == 0 {
		s.First = fmt.Sprintf(why, shorten(e.File))
		if e.Unread != nil {
			s.First = e.Unread.Error()
		}
	}
	s.Unreadable++
}

// Merge writes the classic index of a virtual, or of a remote with rules, from its members' classic indexes (R-CONDA-018, Q-CONDA-30).
// Each name comes whole from one member: the member claimed(name) names, when it names one, else the first member, in order, whose
// subdir or noarch holds a record of the name it keeps. A member's records are written as its index holds them, compacted; a file
// name the index already lists is written once, the first time, and a record that does not read or is not of its file (recordIdentity) not
// at all: its file name still counts for the names, so no later member's files stand in for it.
//
// The merge streams: the first pass over each member, in order, learns its names and writes its .tar.bz2 records, the second writes
// its .conda records, so a member's index is read twice and never held; what the merge holds is a name's first member and the hashes
// of the file names written, within MaxMergedNames and MaxMergedRecords. A member's index is read by [Reader] within l; its refusal of the
// document, or its failure, ends the merge. A member's Rows are read once, a section per pass, and only their names are held. The counts
// are one of each member, in the members' order. The caller closes w.
func Merge(ctx context.Context, w *Writer, members []Member, claimed func(name string) (int, bool), l untrusted.Limits) ([]MergeStats, error) {
	m := &merge{
		w: w, members: members, claimed: claimed, first: map[string]int{}, written: map[[16]byte]bool{}, l: l, stats: make([]MergeStats, len(members)),
		maxNames: MaxMergedNames, maxRecords: MaxMergedRecords,
	}
	return m.run(ctx)
}

func (m *merge) run(ctx context.Context) ([]MergeStats, error) {
	for _, t := range []condapkg.Type{condapkg.TarBz2, condapkg.Conda} {
		for i := range m.members {
			if err := m.pass(ctx, i, t); err != nil {
				return m.stats, err
			}
		}
	}
	return m.stats, nil
}

type merge struct {
	w       *Writer
	members []Member
	claimed func(string) (int, bool)
	first   map[string]int // a name's first member
	written map[[16]byte]bool
	l       untrusted.Limits
	stats   []MergeStats // of each member
	// maxNames and maxRecords are MaxMergedNames and MaxMergedRecords.
	maxNames, maxRecords int
}

// pass reads member i's index once and writes its records of section t; the first pass also learns the member's names.
func (m *merge) pass(ctx context.Context, i int, t condapkg.Type) error {
	mb := m.members[i]
	learn := t == condapkg.TarBz2
	switch {
	case mb.Rows != nil:
		if err := m.rows(ctx, i, t, learn); err != nil {
			return err
		}
	case mb.Open != nil:
		if err := m.read(ctx, i, t, learn); err != nil {
			return err
		}
	}
	if learn {
		for name := range mb.Noarch {
			if err := m.meet(name, i); err != nil {
				return err
			}
		}
	}
	return nil
}

// rows writes the records of section t from member i's rows. They are not entered in written: a file name is one file of the member,
// and its name comes whole from one member, so no other member can list it again.
func (m *merge) rows(ctx context.Context, i int, t condapkg.Type, learn bool) error {
	mb := m.members[i]
	if learn {
		for name := range mb.Rows.Names {
			if err := m.meet(name, i); err != nil {
				return err
			}
		}
	}
	keep := func(f condapkg.FileName) bool { return (mb.Keep == nil || mb.Keep(f)) && m.owner(f.Name) == i }
	return mb.Rows.Read(ctx, t, keep, func(e Entry) error {
		m.stats[i].Written++
		return m.w.Add(t, e.File, e.Record)
	})
}

func (m *merge) read(ctx context.Context, i int, t condapkg.Type, learn bool) error {
	rc, err := m.members[i].Open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	r := NewReader(untrusted.WithContext(ctx, rc), m.l)
	for {
		e, err := r.NextAny()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := m.entry(i, t, learn, e); err != nil {
			return err
		}
	}
}

// entry handles one record of member i in the pass of section t.
func (m *merge) entry(i int, t condapkg.Type, learn bool, e Entry) error {
	f, err := condapkg.ParseFileName(e.File)
	if err != nil || f.Type != e.Type {
		if e.Type == t {
			m.stats[i].leave(e, "%q is no file name of its section")
		}
		return nil
	}
	if keep := m.members[i].Keep; keep != nil && !keep(f) {
		return nil
	}
	if learn {
		if err := m.meet(f.Name, i); err != nil {
			return err
		}
	}
	if e.Type != t || m.owner(f.Name) != i {
		return nil
	}
	if !recordIdentity(e, f, m.w.subdir) {
		m.stats[i].leave(e, "the record of %q is of another file or names an address of its own")
		return nil
	}
	h := sha256.Sum256([]byte(e.File))
	key := [16]byte(h[:16])
	if m.written[key] {
		m.stats[i].Duplicate++
		return nil
	}
	if len(m.written) == m.maxRecords {
		return fmt.Errorf("%w: more than %d records", ErrMergeTooLarge, m.maxRecords)
	}
	m.written[key] = true
	m.stats[i].Written++
	return m.w.Add(e.Type, e.File, e.Record)
}

// meet records that member i holds name, unless an earlier member does.
func (m *merge) meet(name string, i int) error {
	if _, ok := m.first[name]; ok {
		return nil
	}
	if len(m.first) == m.maxNames {
		return fmt.Errorf("%w: more than %d names", ErrMergeTooLarge, m.maxNames)
	}
	m.first[name] = i
	return nil
}

// recordIdentity is whether a record is of the file it stands under: its name, version and build are the file name's, and its subdir and
// fn, where it has them, the index's and the file's. A client takes these from the members of these exact names, not from the file name,
// and every decision about a record (the member its name comes from, the rules, a caller's read) is taken on the file name (Q-CONDA-77).
// A record with a url or urls of its own (Q-CONDA-80) is not of the file either: a client would fetch that address. Nor is one that does
// not read (Entry.Unread), whose members say nothing.
func recordIdentity(e Entry, f condapkg.FileName, subdir string) bool {
	if e.Unread != nil {
		return false
	}
	members, err := untrusted.JSONObject(e.Record, untrusted.Limits{})
	if err != nil {
		return false
	}
	for _, m := range []struct {
		name, want string
		required   bool
	}{{"name", f.Name, true}, {"version", f.Version, true}, {"build", f.Build, true}, {"subdir", subdir, false}, {"fn", e.File, false}} {
		raw, present := members[m.name]
		if !present && !m.required {
			continue
		}
		var got *string
		if json.Unmarshal(raw, &got) != nil || got == nil || *got != m.want {
			return false
		}
	}
	for _, name := range []string{keyURL, keyURLs} {
		if raw, present := members[name]; present && !jsonEmpty(raw) {
			return false
		}
	}
	return true
}

// owner is the member a name comes from: the claiming member, else the first that holds it, -1 for a name no member was met with.
func (m *merge) owner(name string) int {
	if m.claimed != nil {
		if c, ok := m.claimed(name); ok {
			return c
		}
	}
	if i, ok := m.first[name]; ok {
		return i
	}
	return -1
}
