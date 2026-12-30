package formats

import (
	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/repository"
)

// MemberTag is what an answer of a virtual repository carries where it has to tell its members apart, in a path, an id or a URL: a tag of
// the member's repository row ID, never the member's key (endpoints.md R-EP-018, bastion.md R-BAS-114). The handler that reads it back
// finds the member by comparing the tags of the members the plan admits.
func MemberTag(repoID int64) string { return membertag.Of(repoID) }

// MemberByTag is the active member of the virtual repository rq acts on that has the tag, as the request derived for it
// ([Request.Member]); nil for none. What the member may serve the caller is the plan's to decide ([PlannedMember]).
func MemberByTag(rq *Request, tag string) (*Request, error) {
	members := rq.Repo.Members()
	for i := range members {
		m := &members[i]
		if !m.Disabled && m.Lifecycle == repository.Active && MemberTag(m.NumericID()) == tag {
			return rq.Member(m)
		}
	}
	return nil, nil
}
