package gomod

import (
	"context"
	"encoding/json"
	"math"

	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
)

// What the Go format reads of a stored module version beyond its row (formats/go.md R-GO-009, R-GO-019, R-GO-020): the modules its go.mod
// requires, the statements of the package screens over the version's attributes (rows.Facts) and its README, and the marks the newest
// version of a module decides (queries/gomod_view.sql). A module declares no runtime (Q-GO-19).

// kindIndirect is the kind of a requirement its go.mod marks `// indirect`: a module the build needs through another module.
const kindIndirect = "indirect"

// Dependencies reads the modules a version requires (R-API-086, R-GO-020): one row per `require` line, the module by its path as written
// and its version as the minimum minimal version selection reads it, of the kind "indirect" for a line marked `// indirect` and "" for
// the others. `replace` and `exclude` change nothing: the go command applies them only in the main module.
func Dependencies(requires []rows.Require) []dependents.Dependency {
	var out []dependents.Dependency
	for _, r := range requires {
		if r.Path == "" {
			continue
		}
		d := dependents.Dependency{Name: r.Path, Range: r.Version}
		if r.Indirect {
			d.Kind = kindIndirect
		}
		out = append(out, d)
	}
	return out
}

// factsOf reads a version's facts; facts that do not parse declare nothing.
func factsOf(raw []byte) rows.Facts {
	var fx rows.Facts
	_ = json.Unmarshal(raw, &fx) // facts that do not parse declare nothing
	return fx
}

// DependencySource reads the dependencies of module versions from their stored attributes, for the task describe (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	rs, err := qs.GomodVersionAttributes(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(rs))
	for _, r := range rs {
		out[r.ID] = Dependencies(factsOf([]byte(r.Attributes)).Requires)
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the dependencies of a version, written by the extractor in the transaction of the
// publish that created the version.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID int64, facts []byte) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(factsOf(facts).Requires))
}

// ViewVersions implements the port, with a remote's record of the version in its checksum database (R-GO-012).
func (s *Store) ViewVersions(ctx context.Context, versionIDs []int64, readme bool) (map[int64]rows.ViewVersion, error) {
	out := make(map[int64]rows.ViewVersion, len(versionIDs))
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		clear(out)
		rs, err := qs.GomodViewVersions(ctx, q.GomodViewVersionsParams{WithReadme: readme, Ids: versionIDs})
		for _, r := range rs {
			out[r.ID] = rows.ViewVersion{
				VersionID: r.ID, Facts: []byte(r.Facts), Readme: rows.Readme{Name: r.ReadmeName, Text: r.Readme, Cut: r.ReadmeCut},
				SumDB: r.SumdbState, SumDatabase: r.SumdbDatabase,
			}
		}
		return err
	})
	return out, err
}

// ViewMarks implements the port.
func (s *Store) ViewMarks(ctx context.Context, versionIDs []int64) ([]rows.Mark, error) {
	var out []rows.Mark
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		out = out[:0]
		rs, err := qs.GomodViewMarks(ctx, versionIDs)
		for _, r := range rs {
			m := rows.Mark{VersionID: r.ID, PackageID: r.PackageID, Version: r.Version, Deprecated: r.Deprecated}
			_ = json.Unmarshal([]byte(r.Retracts), &m.Retracts) // retractions that do not parse retract nothing
			out = append(out, m)
		}
		return err
	})
	return out, err
}

// ViewDeprecated implements the port.
func (s *Store) ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error) {
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.GomodViewDeprecated(ctx, q.GomodViewDeprecatedParams{Repos: repos, MaxRows: rowLimit(limit)})
		return err
	})
	return out, err
}

func rowLimit(limit int) int32 { return int32(min(max(limit, 0), math.MaxInt32)) } //nolint:gosec // bounded above
