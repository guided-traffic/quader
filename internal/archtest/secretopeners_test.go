package archtest

import (
	"slices"
	"testing"

	"golang.org/x/tools/go/packages"
)

// R-REPO-033: a sealed value of a remote is opened by the build of its client and by the store of the repository's secrets, and by
// nothing else. Seconds: it shares the typed load of the module with the other checks of the package.
func TestR_REPO_033_ARemotesSecretIsOpenedAtTwoPlaces(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "secretopeners"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range CheckSecretOpeners("example.test/fix", pkgs) {
			got = append(got, v.Rule+" "+v.From+" "+v.To)
		}
		want := []string{
			"R-REPO-033 internal/repository/other.go repository.OpenSecret",
			"R-REPO-033 internal/third/third.go repository.OpenSecret",
			"R-REPO-033 internal/third/third.go repository.RepositorySecrets",
		}
		if !slices.Equal(got, want) {
			t.Errorf("found %q, want %q", got, want)
		}
	})
	t.Run("a guarded name that is gone", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "secretopeners"))
		if err != nil {
			t.Fatal(err)
		}
		pkgs = slices.DeleteFunc(pkgs, func(p *packages.Package) bool { return p.PkgPath != "example.test/fix/internal/proxy/upstream" })
		var got []string
		for _, v := range CheckSecretOpeners("example.test/fix", pkgs) {
			got = append(got, v.From+" "+v.To)
		}
		if want := []string{"internal/repository repository.OpenSecret", "internal/repository repository.RepositorySecrets"}; !slices.Equal(got, want) {
			t.Errorf("found %q, want %q", got, want)
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckSecretOpeners(module, pkgs))
	})
}
