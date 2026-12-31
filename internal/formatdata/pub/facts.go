package pub

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/guided-traffic/quader/internal/formats/pub/names"
	"github.com/guided-traffic/quader/internal/formats/pub/pubspec"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/dependents"
	"github.com/guided-traffic/quader/internal/textfold"
)

// What the pub format reads of a stored version beyond its listing (formats/pub.md R-PUB-021, R-PUB-026): the packages its pubspec depends
// on, written where the version is (a publish, a fill) and by the task describe for what a copy or a restore left without rows; the
// statements of the package screens over the version's row; and the search over its attributes. The format declares no runtime
// (Q-PUB-28): environment.sdk constrains the SDK a consumer builds with, it is no runtime the package ships.

// Dependencies reads the packages a version depends on from its pubspec (R-API-086, R-PUB-021): one row per member of dependencies on the
// repository the client resolves against, the package by its name as written (R-PUB-003), the kind "" (pub has one list that reaches a
// consumer) and the range its constraint as written, "" for none (pub's any). A dependency on another hosted URL, a git or path dependency
// and an sdk dependency name no package of the repository and are no row; dev_dependencies build and test the package itself and reach no
// consumer, so they are none either; nor is a name pub refuses, which no repository holds.
func Dependencies(raw []byte) []dependents.Dependency {
	var out []dependents.Dependency
	for _, d := range pubspec.ReadFacts(raw).Dependencies {
		if !d.Default() || names.Valid(d.Name) != nil {
			continue
		}
		out = append(out, dependents.Dependency{Name: d.Name, Range: d.Constraint})
	}
	return out
}

// DependencySource reads the dependencies of pub versions from their live rows' pubspecs, for the task describe (R-API-086): the names
// first, folded here (R-HA-013), then the rows by the folds.
func DependencySource(ctx context.Context, qs *q.Queries, versionIDs []int64) (map[int64][]dependents.Dependency, error) {
	ns, err := qs.PubVersionNames(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	keys := make([]rows.VersionKey, len(ns))
	for i, n := range ns {
		keys[i] = rows.VersionKey{ID: n.ID, Fold: names.Fold(n.Name)}
	}
	ids, folds := splitKeys(keys)
	rs, err := qs.PubVersionPubspecs(ctx, q.PubVersionPubspecsParams{Ids: ids, Folds: folds})
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]dependents.Dependency, len(rs))
	for _, r := range rs {
		out[r.ID] = Dependencies([]byte(r.Pubspec))
	}
	return out, nil
}

// PutVersionFacts implements the port: the rows of the dependencies of a version, written by the extractor in the transaction of the
// publish or the fill that wrote the version's row.
func (s *Store) PutVersionFacts(ctx context.Context, tx meta.Tx, versionID int64, pubspecJSON []byte) error {
	qs, err := txQueries(tx)
	if err != nil {
		return err
	}
	return dependents.Put(ctx, qs, versionID, Dependencies(pubspecJSON))
}

// splitKeys is the two arrays a statement unnests: the ids and, at the same places, the folds.
func splitKeys(keys []rows.VersionKey) (ids []int64, folds []string) {
	ids, folds = make([]int64, len(keys)), make([]string, len(keys))
	for i, k := range keys {
		ids[i], folds[i] = k.ID, k.Fold
	}
	return ids, folds
}

// ViewVersions implements the port.
func (s *Store) ViewVersions(ctx context.Context, keys []rows.VersionKey, texts bool) ([]rows.ViewVersion, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	ids, folds := splitKeys(keys)
	var out []rows.ViewVersion
	err := s.run(ctx, nil, func(qs *q.Queries) error {
		rs, err := qs.PubViewVersions(ctx, q.PubViewVersionsParams{Texts: texts, Ids: ids, Folds: folds})
		out = make([]rows.ViewVersion, len(rs))
		for i, r := range rs {
			v := rows.ViewVersion{
				ID: r.ID, Package: rows.Package{Name: r.Name, Discontinued: r.Discontinued, ReplacedBy: r.ReplacedBy}, Version: r.Version,
				Size: r.Size, Pubspec: []byte(r.Pubspec), HasReadme: r.HasReadme, Retracted: r.Retracted, RetractReason: r.RetractReason,
				Readme:    viewText(r.ReadmeName, r.Readme, r.ReadmeSize, r.ReadmeCut),
				Changelog: viewText(r.ChangelogName, r.Changelog, r.ChangelogSize, r.ChangelogCut),
				License:   viewText(r.LicenseName, r.License, r.LicenseSize, r.LicenseCut),
			}
			copy(v.SHA256[:], r.Sha256)
			if len(r.Hooks) > 0 {
				if err := json.Unmarshal(r.Hooks, &v.Hooks); err != nil {
					return fmt.Errorf("pub: the build hooks of version %d: %w", r.ID, err)
				}
			}
			out[i] = v
		}
		return err
	})
	return out, err
}

// viewText is a text the statement read, nil where the archive kept none or the statement did not read it.
func viewText(name string, text []byte, size int64, cut bool) *rows.Text {
	if text == nil {
		return nil
	}
	return &rows.Text{Name: name, Text: text, Size: size, Cut: cut}
}

// ViewFind implements the port.
func (s *Store) ViewFind(ctx context.Context, repos []string, text, topic string, limit int) ([]int64, error) {
	if text != "" {
		text = textfold.Pattern(text)
	}
	var out []int64
	err := s.run(ctx, nil, func(qs *q.Queries) (err error) {
		out, err = qs.PubViewFind(ctx, q.PubViewFindParams{
			Repos: repos, Text: text, Topic: topic, MaxRows: int32(min(max(limit, 0), math.MaxInt32)), //nolint:gosec // bounded above
		})
		return err
	})
	return out, err
}
