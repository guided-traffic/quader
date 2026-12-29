package conan

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// runsStore is the store over one version's newest recipe revision.
type runsStore struct{ *twin }

func (runsStore) ViewVersions(context.Context, []rows.ViewKey) ([]rows.ViewVersion, error) {
	return []rows.ViewVersion{{RRev: "0", Recipe: []byte(`{}`)}}, nil
}

// runCases are what the Conan client runs of a version (check 11, R-UI-221, R-CONAN-027): every version is a recipe, a Python file.
func runCases() []formattest.RunCase {
	return []formattest.RunCase{{
		Name: "a recipe", Ports: formattest.Port{Data: runsStore{newTwin()}},
		Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: formats.Local}, Package: "acme-core", Version: "1.2.3"},
		Want:    []formats.Run{{Kind: formats.RunRecipe}},
	}}
}
