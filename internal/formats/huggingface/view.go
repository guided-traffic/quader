package huggingface

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// View is the format's part of the package screens (R-HF-002): a model is a package, each stored commit a version. A commit has no
// place in an order of releases; the format ranks commits by their text, which is a total order the delivery rules can build a range
// over (R-CUR-026) and nothing more: "newer" means nothing between two commits. A commit is no pre-release, and the format reads nothing
// beyond the generic rows: the model card is a file of the commit like any other.
func (Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders a string that is no commit before every commit, and two of a kind by their bytes.
func (viewAdapter) Compare(a, b string) int {
	switch ca, cb := IsCommit(a), IsCommit(b); {
	case ca && !cb:
		return 1
	case !ca && cb:
		return -1
	}
	return strings.Compare(a, b)
}

// SortKey is the stored key of Compare's order (Q-API-429): a commit is a version of the class Version, ranked by its text.
func (viewAdapter) SortKey(v string) []byte { return versionkey.Of(nil, IsCommit(v), v) }

// Prerelease is false: a commit is no pre-release.
func (viewAdapter) Prerelease(string) bool { return false }

// Describe has nothing beyond the generic rows.
func (viewAdapter) Describe(context.Context, formats.DataPorts, []formats.ViewVersion, formats.ViewFields, func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	return nil, nil //nolint:nilnil // no data beyond the generic rows
}

// Find has nothing to search beyond the name, which the generic rows answer.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Withheld names none: every stored commit is served by its commit (R-HF-004).
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Stored lists the commits of a model a remote holds, newest first by the time the first file of each was stored (R-EP-016).
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Remote || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := storeOf(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.Stored(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}
