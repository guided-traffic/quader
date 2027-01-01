package rpm

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
)

// A folder of a virtual repository has the size of one folder (R-RPM-019, Q-RPM-114530): a merged list is a file other readers of Quader
// read, so the members' packages together list no more than such a reader takes. What counts is what the merge takes of each member.

// ReasonMembersTooLarge is a root whose members list more together than one folder holds. Behind a colon stand what passed its bound, rows or
// a list's type, with the bound in bytes, then the members with the bytes each adds, the largest first, and "+n" for n more.
const ReasonMembersTooLarge = "members_too_large"

// maxReason is what rpm_roots.reason keeps of a reason.
const maxReason = 256

// folderSize adds up what the members of a root put into the merge against one bound they share.
type folderSize struct {
	what       string // repodata.ExcessRows or a list's type
	limit, sum int64
	members    []memberSize
}

type memberSize struct {
	name  string
	bytes int64
}

// member starts the next member, in the merge's order.
func (s *folderSize) member(name string) { s.members = append(s.members, memberSize{name: name}) }

// add counts bytes of the member started last.
func (s *folderSize) add(bytes int64) {
	s.members[len(s.members)-1].bytes += bytes
	s.sum += bytes
}

func (s *folderSize) past() bool { return s.sum > s.limit }

// detail is what the root's state says of the bound and the members, as [ReasonMembersTooLarge] describes it.
func (s *folderSize) detail() string {
	members := slices.DeleteFunc(slices.Clone(s.members), func(m memberSize) bool { return m.bytes == 0 })
	slices.SortStableFunc(members, func(a, b memberSize) int { return cmp.Compare(b.bytes, a.bytes) })
	out := fmt.Sprintf("%s %d", s.what, s.limit)
	room := maxReason - len(ReasonMembersTooLarge+": ") - len(fmt.Sprintf(", +%d", len(members)))
	for i, m := range members {
		entry := fmt.Sprintf(", %s %d", m.name, m.bytes)
		if len(out)+len(entry) > room {
			return out + fmt.Sprintf(", +%d", len(members)-i)
		}
		out += entry
	}
	return out
}

// tooLarge is the refusal of a root whose members pass a bound together.
func (vb *virtualBuild) tooLarge(root string, s *folderSize) error {
	holds := "the " + s.what + " of the members of " + rootName(root) + " together holds"
	if s.what == repodata.ExcessRows {
		holds = "the packages the members of " + rootName(root) + " list together hold"
	}
	sizes := make([]string, len(s.members))
	for i, m := range s.members {
		sizes[i] = fmt.Sprintf("%s %d", m.name, m.bytes)
	}
	return &memberError{
		reason: ReasonMembersTooLarge, member: vb.vr.Ref.Name.String(), detail: s.detail(),
		err: fmt.Errorf("%s more than %d bytes, the most one folder has: %s", holds, s.limit, strings.Join(sizes, ", ")),
	}
}
