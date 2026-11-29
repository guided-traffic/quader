package npm

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/name"
	"github.com/guided-traffic/quader/internal/formats/npm/rows"
)

// filterOf is the filter of a local document's rows: the endpoint's exposure view (R-NPM-048). It reports false when
// nothing is left. A caller who may read the package reads every version of it (R-AUTHZ-005, Q-AUTHZ-255), so the rows
// of every caller on one endpoint render alike.
func filterOf(rq *formats.Request, n name.Name) func(p *rows.LocalPackage) bool {
	ev := viewOf(rq)
	return func(p *rows.LocalPackage) bool { return ev == nil || exposeRows(ev, n.String(), p) }
}
