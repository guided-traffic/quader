package pub

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/dependents"
)

// TestR_PUB_021_TheDependenciesAreTheHostedOnesOfTheRepository: the rows of a version's dependencies are the members of dependencies on the
// repository the client resolves against, by the name as written with the constraint as written ("" for none, pub's any); a dependency on
// another hosted URL, a git, a path and an sdk dependency, a form pub does not read, a name pub refuses and every dev dependency are no row.
// Strings only, microseconds.
func TestR_PUB_021_TheDependenciesAreTheHostedOnesOfTheRepository(t *testing.T) {
	raw := `{"name":"acme_net","version":"1.4.0","dependencies":{"http":"^1.2.0","meta":null,` +
		`"collection":{"version":">=1.18.0 <2.0.0"},"private":{"hosted":"https://pub.acme.example","version":"^2.0.0"},` +
		`"plain_git":{"git":"https://git.example/a.git"},"local":{"path":"../local"},"flutter":{"sdk":"flutter"},"odd":[1],` +
		`"Bad-Name":"^1.0.0"},"dev_dependencies":{"test":"^1.25.0"}}`
	want := []dependents.Dependency{
		{Name: "http", Range: "^1.2.0"}, {Name: "meta"}, {Name: "collection", Range: ">=1.18.0 <2.0.0"},
	}
	if got := Dependencies([]byte(raw)); !slices.Equal(got, want) {
		t.Errorf("dependencies %+v, want %+v", got, want)
	}
	if got := Dependencies([]byte(`not json`)); got != nil {
		t.Errorf("a pubspec that does not read names %+v", got)
	}
}
