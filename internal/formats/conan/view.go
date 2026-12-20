package conan

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/version"
)

// The package screens of the format (R-CONAN-026): a version row is a reference without its name, 1.3.1 or 1.3.1@acme/stable (Q-CONAN-8),
// ordered by Conan's version order and then by user and channel (R-CONAN-003). The recipe's facts, the revisions, the binaries and the
// dependencies are package CONAN-9's.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions as [refs.CompareVersionTexts] does.
func (viewAdapter) Compare(a, b string) int { return refs.CompareVersionTexts(a, b) }

// SortKey is the stored key of a version ([refs.VersionKey]).
func (viewAdapter) SortKey(v string) []byte { return refs.VersionKey(v) }

// Prerelease reports a version with a pre-release part, which a range passes over unless it asks for one (R-CONAN-004); the user and the
// channel are no part of it.
func (viewAdapter) Prerelease(v string) bool {
	r, err := refs.ParseVersionText("any", v)
	return err == nil && version.Parse(r.Version).IsPreRelease()
}

// Stored lists the versions a local or a remote repository holds a complete recipe revision of, the newest revision first.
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

// Withheld names none: an unfinished revision makes no version (R-CONAN-014).
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the recipe's facts of package CONAN-9.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe has nothing to add to a version's row until the view data of package CONAN-9.
func (viewAdapter) Describe(_ context.Context, _ formats.DataPorts, vs []formats.ViewVersion, _ formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
	}
	return out, nil
}
