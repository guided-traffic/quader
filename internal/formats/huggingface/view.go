package huggingface

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
	"github.com/guided-traffic/quader/internal/workmem"
)

// View is the format's part of the package screens (R-HF-002, R-HF-014): a model is a package, each stored commit a version. A commit
// has no place in an order of releases; the format ranks commits by their text, which is a total order the delivery rules can build a
// range over (R-CUR-026) and nothing more: "newer" means nothing between two commits. A commit is no pre-release; its model card is its
// README (R-HF-018).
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

// Describe reads the branches and tags that resolve to each commit and its upstream date, which a list names a commit by even in a summary
// (R-UI-283); with ViewDetails the size its listing declares, with ViewFacts the files of its listing and the facts of its model card,
// and with ViewReadme the card's body (R-HF-014, R-HF-018, R-HF-019, screens.go).
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	if len(vs) == 0 {
		return nil, nil //nolint:nilnil // nothing asked, nothing read
	}
	st, err := storeOf(ports)
	if err != nil {
		return nil, err
	}
	return describe(ctx, st, vs, want)
}

// Find has nothing to search beyond the name, which the generic rows answer.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Withheld names none: every stored commit is served by its commit (R-HF-004).
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Stored lists the commits of a model a remote or a local repository holds, newest first by the time the first file of each was stored
// (R-EP-016).
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if (q.Repo.Class != formats.Remote && q.Repo.Class != formats.Local) || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := storeOf(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.Stored(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

var _ formats.ViewLatestNamer = Format{}

// ViewLatest names a model's latest commit (R-HF-014, Q-HF-53): the commit its default branch names now, a local model's by its branch
// main (R-HF-020), a remote's by the newest stored document that names main (the refs, the model info, the model info at revision main), and then the stored commit with the newest upstream date
// (committedAt, Q-HF-42), for a repository that holds no commit of the branch. The core shows the first of them the caller may read and
// keeps the order of the versions where none is. One read of the port for every model of the page; no listing.
func (Format) ViewLatest(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion) (map[formats.VersionID][]string, error) {
	if len(vs) == 0 {
		return nil, nil
	}
	st, err := storeOf(ports)
	if err != nil {
		return nil, err
	}
	qs := make([]rows.LatestQuery, len(vs))
	for i, v := range vs {
		qs[i] = rows.LatestQuery{
			VersionID: int64(v.ID), Info: InfoPath(v.Package), Refs: RefsPath(v.Package), Main: RevisionInfoPath(v.Package, defaultBranch),
		}
	}
	facts, err := st.LatestFacts(ctx, qs)
	if err != nil {
		return nil, err
	}
	m := readMeter(ctx)
	defer m.Release()
	out := make(map[formats.VersionID][]string, len(vs))
	for _, v := range vs {
		if v.Repo.Class == formats.Local {
			// A local model's latest commit is the one its main names now (R-HF-020).
			ref, found, err := st.LocalRef(ctx, v.Repo.ID, v.Package, defaultBranch)
			if err != nil {
				return nil, err
			}
			if found {
				out[v.ID] = []string{ref.Commit}
				continue
			}
		}
		named, err := latestCommits(m, facts[int64(v.ID)])
		if err != nil {
			return nil, err
		}
		if len(named) > 0 {
			out[v.ID] = named
		}
	}
	return out, nil
}

// latestCommits are the commits that are a model's latest, the preferred first: the one its default branch names by the newest stored
// document that names the branch, then the stored commit with the newest upstream date.
func latestCommits(m *workmem.Meter, f rows.LatestFacts) ([]string, error) {
	refs, err := refsFrom(m, f.Documents)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range refs {
		if r.name == defaultBranch && r.kind == refBranch && r.commit != "" {
			out = append(out, r.commit)
		}
	}
	if f.Newest != "" && !slices.Contains(out, f.Newest) {
		out = append(out, f.Newest)
	}
	return out, nil
}
