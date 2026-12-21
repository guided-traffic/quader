package cran

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/textfold"
)

// What the CRAN format reads of a version beyond its indexes (formats/cran.md R-CRAN-024, R-CRAN-025; internal/meta/postgres/queries/
// cran_view.sql): the DESCRIPTION that speaks for a version and its files for the screens, the search over the Title, and the packages a
// version uses, written wherever the live files of a version change (a file's row written by an upload, a copy or a remote's fill; a
// removal or a restore that leaves the version files) and by the task describe. The format declares no runtime (Q-CRAN-32).

// Dependencies reads the packages a version uses from the DESCRIPTIONs of its files (R-API-086, R-CRAN-025): a version depends on what any
// of its files names, its source package and each binary. One row per package a field names, the kind the field (Depends, Imports,
// LinkingTo, Suggests, Enhances), the range the conditions of all of the field's entries of that name joined by ", " (`>= 1.0, < 2.0`,
// version.Range), "" for none. R itself and the base packages R ships (`stats`, `utils`) are no rows: no repository holds them, so no
// "Used by" names them. A field R would refuse names nothing; the screen shows it as text. A DESCRIPTION that does not read names nothing.
func Dependencies(descriptions [][]byte) []dependents.Dependency {
	var out []dependents.Dependency
	for _, d := range descriptions {
		var pairs [][2]string
		if json.Unmarshal(d, &pairs) != nil {
			continue
		}
		fields := make(map[string]string, len(pairs))
		for _, p := range pairs {
			fields[p[0]] = p[1]
		}
		for _, kind := range version.DependencyKinds {
			uses, _, err := version.Uses(fields[kind])
			if err != nil {
				continue
			}
			for _, u := range uses {
				if !u.Base {
					out = append(out, dependents.Dependency{Name: u.Name, Kind: kind, Range: u.Range.String()})
				}
			}
		}
	}
	return out
}

// DependencySource reads the dependencies of CRAN versions from the DESCRIPTIONs of their live files, for the task describe and for
// PutDependencies (R-API-086).
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	rs, err := qs.CranVersionDescriptions(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	descriptions := map[int64][][]byte{}
	for _, r := range rs {
		descriptions[r.VersionID] = append(descriptions[r.VersionID], r.Description)
	}
	out := make(map[int64][]dependents.Dependency, len(descriptions))
	for id, ds := range descriptions {
		out[id] = Dependencies(ds)
	}
	return out, nil
}

// putDependencies writes the rows of the version a package file belongs to, in the transaction of qs that wrote the file's row
// (R-API-086). A file no version links yet writes nothing: the task describe reads its version once it is linked.
func putDependencies(ctx context.Context, qs *q.Queries, itemID int64) error {
	versionID, found, err := dependents.VersionOfItem(ctx, qs, itemID)
	if err != nil || !found {
		return err
	}
	return dependents.PutFrom(ctx, qs, versionID, DependencySource)
}

// PutDependencies implements the port: the rows read after the version's mark, so that a file of the version another transaction writes
// is read once it is committed.
func (s *Store) PutDependencies(ctx context.Context, tx meta.Tx, versionID int64) error {
	return s.run(ctx, tx, func(qs *q.Queries) error { return dependents.PutFrom(ctx, qs, versionID, DependencySource) })
}

// ViewLeads implements the port.
func (s *Store) ViewLeads(ctx context.Context, versionIDs []int64) ([]rows.ViewFile, error) {
	var out []rows.ViewFile
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CranViewLeads(ctx, versionIDs)
		if err != nil {
			return err
		}
		out = make([]rows.ViewFile, len(rs))
		for i, r := range rs {
			out[i] = rows.ViewFile{VersionID: r.VersionID, File: fileOf(q.CranFile{
				ItemID: r.ItemID, RepoID: r.RepoID, Dir: r.Dir, File: r.File, Name: r.Name, Version: r.Version, VersionCanon: r.VersionCanon,
				Sha256: r.Sha256, Md5: r.Md5, Size: r.Size, Built: r.Built, Description: r.Description, StoredAt: r.StoredAt, State: r.State,
			})}
		}
		return nil
	})
	return out, err
}

// ViewFiles implements the port.
func (s *Store) ViewFiles(ctx context.Context, versionIDs []int64) ([]rows.ViewFile, error) {
	var out []rows.ViewFile
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.CranViewFiles(ctx, versionIDs)
		if err != nil {
			return err
		}
		out = make([]rows.ViewFile, len(rs))
		for i, r := range rs {
			out[i] = rows.ViewFile{VersionID: r.VersionID, File: fileOf(q.CranFile{
				ItemID: r.ItemID, Dir: r.Dir, File: r.File, Version: r.Version, Sha256: r.Sha256, Md5: r.Md5, Size: r.Size, Built: r.Built,
				StoredAt: r.StoredAt, State: rows.StateLive,
			})}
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
		out, err = qs.CranViewFind(ctx, q.CranViewFindParams{Repos: repos, Text: textfold.Pattern(text), MaxRows: atMost(limit)})
		return err
	})
	return out, err
}

// atMost is a limit as the statements take it.
func atMost(limit int) int32 {
	switch {
	case limit < 0:
		return 0
	case limit > 1<<20:
		return 1 << 20
	}
	return int32(limit) //nolint:gosec // bounded above
}
