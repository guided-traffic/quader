package store

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// RPMPackage is a package as a remote's parsed rows name it. The key it is matched under is the leaf internal/formats/rpm/advisorykey's.
type RPMPackage struct {
	Name, EVR string
}

// RPMMissAt returns the package the parsed rows of a remote name for a path, none when no row names it (formats/rpm.md Q-RPM-83): the row
// of the first root, which the fill of the path stores the file by.
func (e *Eval) RPMMissAt(ctx context.Context, repoID int64, path string) ([]RPMPackage, error) {
	rows, err := e.qs.VulnRPMMissAt(ctx, q.VulnRPMMissAtParams{RepoID: repoID, Path: path})
	if err != nil {
		return nil, fmt.Errorf("rpm miss row: %w", err)
	}
	out := make([]RPMPackage, len(rows))
	for i, r := range rows {
		out[i] = RPMPackage{Name: r.Name, EVR: r.Evr}
	}
	return out, nil
}

// RPMMissVersions returns the package under every <EVR> the parsed rows of a remote list for a version named without a path (formats/rpm.md
// R-RPM-027): the version may be spelled without the epoch the rows carry.
func (e *Eval) RPMMissVersions(ctx context.Context, repoID int64, name, version string) ([]RPMPackage, error) {
	evrs, err := e.qs.VulnRPMMissVersions(ctx, q.VulnRPMMissVersionsParams{RepoID: repoID, Name: name, Version: version})
	if err != nil {
		return nil, fmt.Errorf("rpm miss versions: %w", err)
	}
	out := make([]RPMPackage, len(evrs))
	for i, evr := range evrs {
		out[i] = RPMPackage{Name: name, EVR: evr}
	}
	return out, nil
}
