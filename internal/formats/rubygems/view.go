package rubygems

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
)

// The package screens of the format (R-GEMS-024): a version row is keyed by its version as RubyGems writes it and ordered by RubyGems'
// order (R-GEMS-003); a yanked version carries its mark (R-GEMS-012). The specification's facts, the dependencies by type, the platforms
// and the metadata links are package GEMS-8's.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by RubyGems' order (Gem::Version#<=>); a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int {
	va, ea := gemver.Parse(a)
	vb, eb := gemver.Parse(b)
	switch {
	case ea != nil && eb != nil:
		return 0
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	return gemver.Compare(va, vb)
}

// SortKey is the stored key of a version (gemver.SortKeyOf).
func (viewAdapter) SortKey(v string) []byte { return gemver.SortKeyOf(v) }

// Prerelease reports a version with a letter, which Bundler and gem pass over unless asked for pre-releases (R-GEMS-003).
func (viewAdapter) Prerelease(v string) bool {
	p, err := gemver.Parse(v)
	return err == nil && p.Prerelease()
}

// Stored lists the versions a local repository serves of a gem: those with a live file, the newest publish first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, names.Fold(q.Package), q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the view data of package GEMS-8.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe marks the yanked versions (R-GEMS-012, R-API-085); the rest of the screens' data is package GEMS-8's.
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
		repo          int64
		name, version string
	}
	gems := map[int64][]string{}
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
		gems[v.Repo.ID] = append(gems[v.Repo.ID], v.Package)
	}
	yanked := map[key]string{}
	for repo, ns := range gems {
		ys, err := st.Yanks(ctx, repo, ns)
		if err != nil {
			return nil, err
		}
		for _, y := range ys {
			yanked[key{repo, y.Name, y.Version}] = y.Reason
		}
	}
	for _, v := range vs {
		if reason, ok := yanked[key{v.Repo.ID, v.Package, v.Version}]; ok {
			out[v.ID] = formats.ViewData{Yanked: &formats.Yank{Reason: reason}}
		}
	}
	return out, nil
}
