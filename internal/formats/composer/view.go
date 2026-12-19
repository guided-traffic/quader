package composer

import (
	"bytes"
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/rows"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

// The package screens of the format (R-COMPOSER-025): a version row is keyed by its version as uploaded and ordered by Composer's order
// of the normalized versions (R-COMPOSER-004), and a version of an abandoned package is deprecated (R-COMPOSER-012). The package's facts,
// its dependencies and its readme are package COMPOSER-7's.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by their sort keys (semver.Key): Composer's order of the normalized versions, a dev- branch below every numbered
// version, the version as written breaking a tie, and a string that is no version before every version.
func (viewAdapter) Compare(a, b string) int { return bytes.Compare(semver.Key(a), semver.Key(b)) }

// SortKey is the stored key of a version (semver.Key).
func (viewAdapter) SortKey(v string) []byte { return semver.Key(v) }

// Prerelease reports a version of a stability below stable, which Composer's minimum-stability passes over by default: RC, beta, alpha
// and dev (R-COMPOSER-004, R-COMPOSER-027).
func (viewAdapter) Prerelease(v string) bool {
	if _, err := semver.Normalize(v); err != nil {
		return false
	}
	return semver.ParseStability(v) != semver.Stable
}

// Stored lists the versions a local or a remote repository holds of a package: its live versions, the newest upload or fill first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class == formats.Virtual || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live row.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the view data of package COMPOSER-7.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe marks the versions of an abandoned package deprecated, with the package to use instead (R-COMPOSER-012, R-API-085): a local's
// mark as set, a remote's as its upstream's last fetched document records it. The rest of the view data is package COMPOSER-7's.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, fields formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
	}
	if !fields.Has(formats.ViewSummary) || len(vs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	seen := map[rows.PackageKey]bool{}
	var keys []rows.PackageKey
	for _, v := range vs {
		if k := (rows.PackageKey{RepoID: v.Repo.ID, Name: v.Package}); v.Repo.Class != formats.Virtual && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	marks, err := st.AbandonedOf(ctx, keys)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if a, ok := marks[rows.PackageKey{RepoID: v.Repo.ID, Name: v.Package}]; ok {
			out[v.ID] = formats.ViewData{Deprecation: heldDeprecation(a)}
		}
	}
	return out, nil
}
