package retention

import (
	"strings"
	"testing"

	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_CUR_016_ADiscardTakesTheFilesOfAVersionWhoseNamesLackItsEpoch: the retention removes a version's files only where the format
// classifies a file as one of that version. A Debian pool file's name has no epoch, so the file `hello_2.0_amd64.deb` of `1:2.0` is a
// file of that version as its names spell it, and a discard, a decline or the retention of an examined `1:2.0` removes it; the file of
// another version or package is not (R-CUR-016, R-DEB-036).
func TestR_CUR_016_ADiscardTakesTheFilesOfAVersionWhoseNamesLackItsEpoch(t *testing.T) {
	repo, err := repository.WithRules(repository.Repository{ID: "7", Format: "deb", Class: repository.Remote}, rc.OnlyAllowed, nil, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	set := repo.Delivery()
	classify := func(_ repository.Repository, path string) (string, string) {
		parts := strings.Split(strings.TrimSuffix(path[strings.LastIndexByte(path, '/')+1:], ".deb"), "_")
		return parts[0], parts[1]
	}
	withoutEpoch := func(_ repository.Repository, _, v string) string {
		if _, rest, ok := strings.Cut(v, ":"); ok {
			return rest
		}
		return v
	}
	spelled := &Service{o: Options{Classify: classify, NameVersion: withoutEpoch}}
	plain := &Service{o: Options{Classify: classify}}
	for _, tc := range []struct {
		s             *Service
		path, version string
		want          bool
	}{
		{spelled, "pool/main/h/hello/hello_2.0_amd64.deb", "1:2.0", true},
		{spelled, "pool/main/h/hello/hello_2.0_amd64.deb", "2.0", true},
		{spelled, "pool/main/h/hello/hello_2.1_amd64.deb", "1:2.0", false},
		{spelled, "pool/main/w/world/world_2.0_amd64.deb", "1:2.0", false},
		{plain, "pool/main/h/hello/hello_2.0_amd64.deb", "1:2.0", false},
	} {
		if got := tc.s.fileOf(repo, set, tc.path, "hello", tc.version); got != tc.want {
			t.Errorf("%s of hello %s: %v, want %v", tc.path, tc.version, got, tc.want)
		}
	}
}
