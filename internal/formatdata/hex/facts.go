package hex

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/textfold"
)

// What the Hex format reads of a version beyond the registry (formats/hex.md R-HEX-023, R-HEX-024; internal/meta/postgres/queries/
// hex_view.sql): the release's row for the screens, the search over the description, and the packages a release depends on, written where
// its row is (a publish, a deploy, a copy) and by the task describe for what a restore left without rows. The format declares no runtime
// (Q-HEX-35).

// kindOptional is the kind of a dependency Mix resolves only where another package asks for it (`optional: true`); "" is a plain one.
const kindOptional = "optional"

// Dependencies reads the packages a release depends on from its requirements (R-API-086, R-HEX-024): one row per requirement, the package
// by its name as written, the kind "optional" for one marked so and "" else, the range the requirement as written, "" for none. A name no
// Hex repository could hold is no row.
func Dependencies(reqs []rows.Requirement) []dependents.Dependency {
	var out []dependents.Dependency
	for _, r := range reqs {
		if hexver.ValidLegacyName(r.Name) != nil {
			continue
		}
		d := dependents.Dependency{Name: r.Name, Range: r.Requirement}
		if r.Optional {
			d.Kind = kindOptional
		}
		out = append(out, d)
	}
	return out
}

// DependencySource reads the dependencies of Hex versions from their releases' rows, for the task describe and for PutDependencies
// (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	rs, err := qs.HexVersionRequirements(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(rs))
	for _, r := range rs {
		var reqs []rows.Requirement
		if err := json.Unmarshal(r.Requirements, &reqs); err != nil {
			return nil, fmt.Errorf("hex: the requirements of version %d: %w", r.ID, err)
		}
		out[r.ID] = Dependencies(reqs)
	}
	return out, nil
}

// PutDependencies implements the port.
func (s *Store) PutDependencies(ctx context.Context, tx meta.Tx, versionID int64) error {
	return s.run(ctx, tx, func(qs *q.Queries) error { return dependents.PutFrom(ctx, qs, versionID, DependencySource) })
}

// ViewVersions implements the port.
func (s *Store) ViewVersions(ctx context.Context, versionIDs []int64, readme bool) ([]rows.ViewVersion, error) {
	var out []rows.ViewVersion
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.HexViewVersions(ctx, q.HexViewVersionsParams{Ids: versionIDs, Readme: readme})
		if err != nil {
			return err
		}
		out = make([]rows.ViewVersion, len(rs))
		for i, r := range rs {
			v := rows.ViewVersion{ID: r.ID, Name: r.Name, InnerChecksum: sum32(r.InnerChecksum), Readme: rows.Readme{Name: r.ReadmeName, Text: r.Readme, Cut: r.ReadmeCut}, Detail: rows.Detail{
				Version: r.Version, OuterChecksum: sum32(r.OuterChecksum), Retired: retirement(r.RetiredReason.Valid, r.RetiredReason.Int16, r.RetiredMsg),
				HasDocs: r.HasDocs, PublishedAt: r.PublishedAt.Time, ChangedAt: r.ChangedAt.Time,
			}}
			if err := json.Unmarshal(r.Requirements, &v.Requirements); err != nil {
				return fmt.Errorf("hex: the requirements of %s %s: %w", r.Name, r.Version, err)
			}
			if err := json.Unmarshal(r.Meta, &v.Meta); err != nil {
				return fmt.Errorf("hex: the metadata of %s %s: %w", r.Name, r.Version, err)
			}
			out[i] = v
		}
		return nil
	})
	return out, err
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error) {
	if text == "" || len(repos) == 0 {
		return nil, nil
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.HexViewFind(ctx, q.HexViewFindParams{
			Repos: repos, Text: textfold.Pattern(text), MaxRows: int32(min(max(limit, 0), math.MaxInt32)), //nolint:gosec // bounded above
		})
		return err
	})
	return out, err
}
