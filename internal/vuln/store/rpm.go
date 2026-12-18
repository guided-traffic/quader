package store

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// RPMMissVersions returns the <EVR>s of the package that the parsed rows of a remote list for the version a remote miss names
// (formats/rpm.md R-RPM-027): a file name carries no epoch, the rows do. The key a version is matched under is the leaf
// internal/formats/rpm/advisorykey's.
func (e *Eval) RPMMissVersions(ctx context.Context, repoID int64, name, version string) ([]string, error) {
	evrs, err := e.qs.VulnRPMMissVersions(ctx, q.VulnRPMMissVersionsParams{RepoID: repoID, Name: name, Version: version})
	if err != nil {
		return nil, fmt.Errorf("rpm miss versions: %w", err)
	}
	return evrs, nil
}
