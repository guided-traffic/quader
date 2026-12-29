package hex

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
)

// runsStore is the store over one release's row.
type runsStore struct {
	*twin
	tools []string
}

func (s runsStore) ViewVersions(context.Context, []int64, bool) ([]rows.ViewVersion, error) {
	return []rows.ViewVersion{{ID: 1, Name: "acme_tiny", Detail: rows.Detail{Version: "1.0.0", Meta: rows.Meta{BuildTools: s.tools}}}}, nil
}

// runCases are what runs of a release where it is used (check 11, R-UI-221, R-HEX-024): every release is compiled there, with the build
// tools its metadata names.
func runCases() []formattest.RunCase {
	of := func(name string, tools []string) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{twin: newTwin(), tools: tools}},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: formats.Local}, Package: "acme_tiny", Version: "1.0.0"},
			Want:    []formats.Run{{Kind: formats.RunBuildFile, Names: tools}},
		}
	}
	return []formattest.RunCase{of("two build tools", []string{"mix", "make"}), of("no build tool named", nil)}
}
