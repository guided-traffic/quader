package cargo

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// The package screens of the format (R-CARGO-023): a version row is keyed by its version as published and ordered by SemVer precedence
// (R-CARGO-005); a yanked version carries its mark (R-CARGO-012). The crate's facts, its dependencies and features and the README are
// package CARGO-7's.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by SemVer precedence (R-CARGO-005); a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int { return semver.CompareStrings(a, b) }

// SortKey is the stored key of a version (semver.Key).
func (viewAdapter) SortKey(v string) []byte { return semver.Key(v) }

// Prerelease reports a SemVer pre-release, which Cargo's resolution passes over unless a requirement names one (R-CARGO-005).
func (viewAdapter) Prerelease(v string) bool {
	p, err := semver.Parse(v)
	return err == nil && p.Pre != ""
}

// Stored lists the versions a local or a remote repository holds of a crate: its live versions, the newest first.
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

// Find has nothing to search beyond the name until the view data of package CARGO-7.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe marks the yanked versions (R-CARGO-012, R-API-085); the rest of the screens' data is package CARGO-7's.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	if len(vs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	type key struct {
		repo                    int64
		canonical, versionCanon string
	}
	crates := map[int64][]string{}
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
		crates[v.Repo.ID] = append(crates[v.Repo.ID], v.Package)
	}
	yanked := map[key]string{}
	for repo, names := range crates {
		ys, err := st.Yanks(ctx, repo, names)
		if err != nil {
			return nil, err
		}
		for _, y := range ys {
			yanked[key{repo, y.Canonical, y.VersionCanon}] = y.Reason
		}
	}
	for _, v := range vs {
		if reason, ok := yanked[key{v.Repo.ID, v.Package, semver.Canon(v.Version)}]; ok {
			out[v.ID] = formats.ViewData{Yanked: &formats.Yank{Reason: reason}}
		}
	}
	return out, nil
}
