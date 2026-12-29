package deb

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// runsStore is the store over one version's row.
type runsStore struct {
	Store
	v rows.VersionView
}

func (s runsStore) Describe(context.Context, []int64) (map[int64]rows.VersionView, error) {
	return map[int64]rows.VersionView{1: s.v}, nil
}

// runCases are what dpkg runs of a version (check 11, R-UI-221, R-DEB-3980): its maintainer scripts by name; nothing is said until
// those of every file are read.
func runCases() []formattest.RunCase {
	of := func(name string, v rows.VersionView, want []formats.Run) formattest.RunCase {
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsStore{v: v}}, Version: formats.ViewVersion{ID: 1, Package: "hello", Version: "2.10-3"}, Want: want,
		}
	}
	return []formattest.RunCase{
		of("two scripts", rows.VersionView{ScriptsRead: true, Scripts: []string{"postinst", "prerm"}},
			[]formats.Run{{Kind: formats.RunMaintainerScripts, Names: []string{"postinst", "prerm"}}}),
		of("no script", rows.VersionView{ScriptsRead: true}, []formats.Run{}),
		of("scripts not read yet", rows.VersionView{}, nil),
	}
}
