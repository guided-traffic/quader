package v1

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// H-727, R-DEB-014: the release dates of a virtual repository's members are listed in member order under the names its member list
// writes, the names the build records them by; a local member has none, and two members of one key (debian, upstream/debian) are listed
// each with its own date.
func TestR_DEB_014_MemberReleasesFollowTheMemberListAndItsNames(t *testing.T) {
	repo := func(project, key string, class repository.Class) repository.Repository {
		return repository.Repository{Name: qname.Repo{Project: project, Key: key}, Class: class, Format: "deb"}
	}
	day := time.Date(2026, 11, 19, 8, 0, 0, 0, time.FixedZone("CET", 3600))
	v := repository.Assemble(repo("web", "apt", repository.Virtual), []repository.Repository{
		repo("web", "deb-local", repository.Local),
		repo("upstream", "ubuntu", repository.Remote),
		repo("web", "debian", repository.Remote),
	}, nil, 60)
	got := memberReleases(v, map[string]time.Time{"debian": day, "upstream/ubuntu": day.Add(-14 * 24 * time.Hour), "gone": day})
	if len(got) != 2 || got[0].Member != "upstream/ubuntu" || got[1].Member != "debian" || !got[1].Date.Equal(day) || got[1].Date.Location() != time.UTC {
		t.Fatalf("memberReleases = %+v", got)
	}

	twice := repository.Assemble(repo("web", "apt", repository.Virtual), []repository.Repository{
		repo("web", "debian", repository.Remote), repo("upstream", "debian", repository.Remote),
	}, nil, 60)
	older := day.Add(-21 * 24 * time.Hour)
	got = memberReleases(twice, map[string]time.Time{"debian": day, "upstream/debian": older})
	if len(got) != 2 || got[0].Member != "debian" || !got[0].Date.Equal(day) || got[1].Member != "upstream/debian" || !got[1].Date.Equal(older) {
		t.Errorf("two members of one key = %+v, want debian then upstream/debian with their own dates", got)
	}
}
