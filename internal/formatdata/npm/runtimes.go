package npm

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/runtimes"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
)

// Runtimes reads the runtime an npm version declares from its manifest (R-VULN-038): engines.node, a node-semver range, as npm writes
// it. A manifest without it, or whose engines.node is no string (an array of a very old manifest), declares none.
func Runtimes(manifest []byte) []runtimes.Need {
	var m struct {
		Engines map[string]json.RawMessage `json:"engines"`
	}
	if json.Unmarshal(manifest, &m) != nil {
		return nil
	}
	var node string
	if json.Unmarshal(m.Engines["node"], &node) != nil || node == "" {
		return nil
	}
	return []runtimes.Need{{Product: runtimeeol.ProductNodeJS, Declared: node}}
}

// RuntimeSource reads the runtimes of npm versions from their stored manifests, for the task describe (R-VULN-038).
func RuntimeSource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]runtimes.Need, error) {
	rows, err := qs.PackageDependenciesNPMManifests(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]runtimes.Need, len(rows))
	for _, r := range rows {
		out[r.VersionID] = Runtimes(r.Manifest)
	}
	return out, nil
}
