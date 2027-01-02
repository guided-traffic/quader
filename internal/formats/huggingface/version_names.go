package huggingface

import (
	"context"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

var _ formats.VersionNamer = Format{}

// VersionNames names commits as the model's page does (R-HF-014, api-and-ui.md R-UI-283). Those of a local repository by the branches and
// tags on them and by their time, in one read (localNames); those of a virtual repository are its members'.
//
// A remote's commits are named by the branches, tags and revisions that resolve to the commit in the stored documents, a ref the upstream
// deleted among them, since the remote goes on answering it; where none does and the commit is stored, by the ref it was stored through
// (Q-HF-42); and by its date, the one its version recorded, else that of a stored model info that names it, so that a commit of whose files
// none is stored yet has its name while they are fetched.
// The documents of all the models are one read and the attributes of all the commits another. A model whose documents pass the bounds of
// the read is named from its commits' attributes alone, as its page names it past its own bounds, and one the replica has no memory to read
// is not named.
func (Format) VersionNames(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, of []formats.NameVersion) (map[formats.NameVersion]formats.VersionName, error) {
	if repo.Class != formats.Local && repo.Class != formats.Remote {
		return nil, nil
	}
	var models []string
	commits, asked := map[string][]string{}, []rows.Commit{}
	for _, v := range of {
		if !IsCommit(v.Version) || !ValidPackage(v.Name) || slices.Contains(commits[v.Name], v.Version) {
			continue
		}
		if commits[v.Name] == nil {
			models = append(models, v.Name)
		}
		commits[v.Name] = append(commits[v.Name], v.Version)
		asked = append(asked, rows.Commit{Package: v.Name, ID: v.Version})
	}
	if len(models) == 0 {
		return nil, nil
	}
	st, err := storeOf(ports)
	if err != nil {
		return nil, err
	}
	if repo.Class == formats.Local {
		return localNames(ctx, st, repo.ID, asked)
	}
	attrs, err := st.CommitAttributes(ctx, repo.ID, asked)
	if err != nil {
		return nil, err
	}
	rqs := make([]rows.RefsQuery, len(models))
	for i, m := range models {
		rqs[i] = refsQuery(m)
	}
	docs, err := st.NameDocuments(ctx, repo.ID, rqs, func(model, p, variant string) bool {
		s, _ := parseStored(p)
		return namingDocument(model, true)(p, variant) && (s.commit == "" || slices.Contains(commits[model], s.commit))
	})
	if err != nil {
		return nil, err
	}
	meter := readMeter(ctx)
	defer meter.Release()
	out := make(map[formats.NameVersion]formats.VersionName, len(asked))
	for _, model := range models {
		refs, err := refsFrom(meter, docs[model])
		if err != nil {
			continue
		}
		current, dates := refsByCommit(refs), commitDates(docs[model])
		for _, c := range commits[model] {
			a := attributesOf(attrs[rows.Commit{Package: model, ID: c}])
			n := formats.VersionName{Refs: firstRefs(a.refsOf(current[c]))}
			if a.CommittedAt == "" {
				a.CommittedAt = dates[c]
			}
			n.CommittedAt, _ = time.Parse(time.RFC3339, a.CommittedAt)
			if len(n.Refs) > 0 || !n.CommittedAt.IsZero() {
				out[formats.NameVersion{Name: model, Version: c}] = n
			}
		}
	}
	return out, nil
}

// localNames names commits of a local repository by what its rows hold of them; one that is not live is absent.
func localNames(ctx context.Context, st LocalStore, repoID int64, asked []rows.Commit) (map[formats.NameVersion]formats.VersionName, error) {
	names, err := st.LocalCommitNames(ctx, repoID, asked, defaultBranch, formats.MaxVersionRefs)
	if err != nil {
		return nil, err
	}
	out := make(map[formats.NameVersion]formats.VersionName, len(names))
	for c, n := range names {
		v := formats.VersionName{CommittedAt: n.At}
		for _, r := range n.Refs {
			v.Refs = append(v.Refs, formats.VersionRef{Name: r.Name, Kind: r.Kind})
		}
		out[formats.NameVersion{Name: c.Package, Version: c.ID}] = v
	}
	return out, nil
}

// firstRefs are the refs a row reads out: the default branch first, then the others in the order they have, at most
// formats.MaxVersionRefs.
func firstRefs(refs []formats.VersionRef) []formats.VersionRef {
	main := formats.VersionRef{Name: defaultBranch, Kind: refBranch}
	if i := slices.Index(refs, main); i > 0 {
		refs = slices.Insert(slices.Delete(slices.Clone(refs), i, i+1), 0, main)
	}
	return refs[:min(len(refs), formats.MaxVersionRefs)]
}

// refsQuery names the paths of a model's documents that name its commits.
func refsQuery(model string) rows.RefsQuery {
	return rows.RefsQuery{Model: model, Info: InfoPath(model), Refs: RefsPath(model), Revisions: RevisionInfoPath(model, "")}
}
