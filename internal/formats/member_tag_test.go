package formats

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_EP_018_AMembersTagIsSixteenHexDigitsOfItsRowID: the tag of a row ID is 16 hex digits and the same every time, two IDs differ, and
// nothing else has its form. Unit, microseconds.
func TestR_EP_018_AMembersTagIsSixteenHexDigitsOfItsRowID(t *testing.T) {
	a, b := MemberTag(3), MemberTag(4)
	if !membertag.Valid(a) || !membertag.Valid(b) || a == b || a != MemberTag(3) || a != membertag.Of(3) {
		t.Errorf("tags %q %q", a, b)
	}
	for _, s := range []string{"", a[1:], a + "0", "rpm-local", "0123456789ABCDEF", "0123456789abcdeg"} {
		if membertag.Valid(s) {
			t.Errorf("%q is taken for a tag", s)
		}
	}
}

// TestR_EP_018_AMemberIsFoundByItsTagWhileItIsActive: the request of the member with the tag; none for a tag of another repository, a
// member's key, and a member that is disabled or being deleted. Unit, microseconds.
func TestR_EP_018_AMemberIsFoundByItsTagWhileItIsActive(t *testing.T) {
	member := func(id, key string) repository.Repository {
		return repository.Repository{ID: id, Name: qr(key), Class: Local, Format: "test", Lifecycle: repository.Active}
	}
	off, going := member("5", "off"), member("6", "going")
	off.Disabled, going.Lifecycle = true, repository.Deleting
	v := repository.Assemble(repository.Repository{ID: "9", Name: qr("all"), Class: Virtual, Format: "test", Lifecycle: repository.Active},
		[]repository.Repository{member("3", "a"), member("4", "b"), off, going}, nil, 0)
	rq := &Request{Repo: &v}
	if m, err := MemberByTag(rq, MemberTag(4)); err != nil || m == nil || m.Repo.Name != qr("b") || m.Addressed() != qr("all") {
		t.Errorf("the member with the tag of b: %+v %v", m, err)
	}
	for _, tag := range []string{MemberTag(5), MemberTag(6), MemberTag(9), "a", ""} {
		if m, err := MemberByTag(rq, tag); err != nil || m != nil {
			t.Errorf("the tag %q finds %+v %v", tag, m, err)
		}
	}
}
