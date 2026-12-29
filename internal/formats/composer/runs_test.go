package composer

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// runsStore is the store over one version's entry.
type runsStore struct {
	*twin
	entry string
}

func (s runsStore) ViewVersions(context.Context, []int64, bool) ([]rows.ViewVersion, error) {
	return []rows.ViewVersion{{ID: 1, Entry: []byte(s.entry)}}, nil
}

// runCases are what Composer runs of a version (check 11, R-UI-221, R-COMPOSER-025): a plugin's code, by the package's type in any case,
// the name of Composer 1 included; no other package has code Composer runs.
func runCases() []formattest.RunCase {
	of := func(name, entry string, want []formats.Run) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{twin: newTwin(), entry: entry}},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: formats.Local}, Package: "acme/hello", Version: "1.0.0"}, Want: want,
		}
	}
	plugin := []formats.Run{{Kind: formats.RunPlugin}}
	return []formattest.RunCase{
		of("a plugin", `{"type": "composer-plugin"}`, plugin),
		of("a plugin by its older type", `{"type": "Composer-Installer"}`, plugin),
		of("a library with scripts", `{"type": "library", "scripts": {"post-install-cmd": "echo"}}`, []formats.Run{}),
		of("no type", `{}`, []formats.Run{}),
	}
}
