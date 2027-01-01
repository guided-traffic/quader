package repodata

import "github.com/guided-traffic/quader/internal/formats/membertag"

// What a local root may list (R-RPM-009, Q-RPM-4250): the readers of its files hold a whole list to Limits, so the writers of its packages
// hold their sum to what those readers take.

// MemberPathBytes is what a virtual repository writes before the location of a member's package: members/<member tag>/.
const MemberPathBytes = len("members/") + membertag.Len + 1

const (
	// listRoom is the head and the end of a list (Kind.Head, Kind.Tail), fileRoom their two frames in the stored file.
	listRoom = 4 << 10
	fileRoom = 4 << 10
)

// MergedBytes bounds the package elements of a list a virtual repository merges, so that the file with its head and end reads back.
func (l Limits) MergedBytes() int64 { return l.Bytes - listRoom }

// RootLimits are the bounds of what the packages of one local root list together.
type RootLimits struct {
	// Packages is their number.
	Packages int64
	// ListBytes bounds the entries of each list, uncompressed, KeptBytes the rows of primary.
	ListBytes, KeptBytes int64
	// FileBytes bounds the entries of each list as they are stored, one frame each.
	FileBytes int64
}

// Root returns the bounds of a local root: all of what a reader takes of each file, and half of what the members of a virtual
// repository's root share (a merged list and the rows of the merge), so that one full member leaves as much room again for the others.
func (l Limits) Root() RootLimits {
	return RootLimits{
		Packages: int64(l.Elements), ListBytes: l.MergedBytes() / 2, KeptBytes: l.KeptBytes / 2, FileBytes: l.FileBytes - fileRoom,
	}
}

// RootSums are what the live packages of a root list together: their number, the sums of their entries' sizes (Sizes) and the sums of
// their frames' bytes, each by Kind.
type RootSums struct {
	Packages int64
	Entries  [3]int64
	Kept     int64
	Frames   [3]int64
}

// Sums are what one package adds to its root.
func (e Entries) Sums() RootSums {
	s := RootSums{Packages: 1, Entries: [3]int64{e.Size.Primary, e.Size.Filelists, e.Size.Other}, Kept: e.Size.Kept}
	for _, k := range []Kind{Primary, Filelists, Other} {
		s.Frames[k] = int64(len(e.Of(k)))
	}
	return s
}

// Add returns the sums of both.
func (s RootSums) Add(t RootSums) RootSums {
	s.Packages += t.Packages
	s.Kept += t.Kept
	for k := range s.Entries {
		s.Entries[k] += t.Entries[k]
		s.Frames[k] += t.Frames[k]
	}
	return s
}

// Less returns what s holds without t.
func (s RootSums) Less(t RootSums) RootSums {
	s.Packages -= t.Packages
	s.Kept -= t.Kept
	for k := range s.Entries {
		s.Entries[k] -= t.Entries[k]
		s.Frames[k] -= t.Frames[k]
	}
	return s
}

// The bounds an Excess names beside the three lists (Kind.Type).
const (
	// ExcessRows are the values the rows of primary keep, ExcessPackages the packages' number.
	ExcessRows     = "rows"
	ExcessPackages = "packages"
)

// Excess is the bound a root's sums pass.
type Excess struct {
	// List is primary, filelists or other, ExcessRows or ExcessPackages; Stored tells a list's stored file from its entries.
	List   string
	Stored bool
	// Has is what the root would hold, Limit the most it may.
	Has, Limit int64
}

// Excess returns the first bound s passes; past is false for a root every reader takes. An entry counts with a line feed, which a merge
// writes after it, and one of primary and its row with the path a virtual repository writes before the location.
func (l RootLimits) Excess(s RootSums) (e Excess, past bool) {
	added := [3]int64{Primary: int64(MemberPathBytes) + 1, Filelists: 1, Other: 1}
	for _, k := range []Kind{Primary, Filelists, Other} {
		if n := s.Entries[k] + s.Packages*added[k]; n > l.ListBytes {
			return Excess{List: k.Type(), Has: n, Limit: l.ListBytes}, true
		}
	}
	if n := s.Kept + s.Packages*int64(MemberPathBytes); n > l.KeptBytes {
		return Excess{List: ExcessRows, Has: n, Limit: l.KeptBytes}, true
	}
	for _, k := range []Kind{Primary, Filelists, Other} {
		if s.Frames[k] > l.FileBytes {
			return Excess{List: k.Type(), Stored: true, Has: s.Frames[k], Limit: l.FileBytes}, true
		}
	}
	if s.Packages > l.Packages {
		return Excess{List: ExcessPackages, Has: s.Packages, Limit: l.Packages}, true
	}
	return Excess{}, false
}
