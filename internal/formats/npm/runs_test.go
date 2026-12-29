package npm

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// runsPort is the view's port over one version's stored details.
type runsPort struct {
	viewPort
	d rows.ViewDetail
}

func (p runsPort) ViewDetails(context.Context, []int64, bool) ([]rows.ViewDetail, error) {
	return []rows.ViewDetail{p.d}, nil
}

// runCases are what npm runs of a version when it installs it (check 11, R-UI-221, R-NPM-007): its install script, which Quader read in
// the tarball; a remote's version that is not described yet says nothing.
func runCases() []formattest.RunCase {
	of := func(name string, d rows.ViewDetail, want []formats.Run) formattest.RunCase {
		d.VersionID = 1
		return formattest.RunCase{
			Name: name, Ports: formattest.Port{Data: runsPort{d: d}}, Version: formats.ViewVersion{ID: 1, Package: "acme", Version: "1.0.0"}, Want: want,
		}
	}
	return []formattest.RunCase{
		of("a script on install", rows.ViewDetail{Manifest: []byte(`{}`), HasInstallScript: true}, []formats.Run{{Kind: formats.RunInstallScript}}),
		of("no script", rows.ViewDetail{Manifest: []byte(`{}`)}, []formats.Run{}),
		of("not described yet", rows.ViewDetail{Undescribed: true}, nil),
	}
}
