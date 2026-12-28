package huggingface

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

var _ formats.CleanupProtector = Format{}

// CleanupProtected keeps every commit of a model that a branch, a tag or a named revision resolves to in the remote's stored documents
// (R-HF-004, Q-HF-82): the refs, the model info of the default branch (main) and the model info of a revision by name, each name at the
// commit its newest document names, as the model's page shows it. A ref the remote read again at another commit protects that one; a ref
// the remote learned its upstream deleted protects none (dropDeleted), though the remote keeps answering the name with its last commit
// while that is stored. The documents of all the models are
// one read, outside the packages' locks, so a ref the remote moves during a removal is learned only by the next run (H-3553). A document
// past the bounds of the read fails the call rather than protecting nothing. A local repository's branches and tags protect the commits
// they name now (R-HF-036), read for all the models at once.
func (Format) CleanupProtected(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, pkgs []string) (map[string]map[string][]formats.Protection, error) {
	if repo.Class != formats.Remote && repo.Class != formats.Local {
		return nil, nil
	}
	var models []string
	for _, p := range pkgs {
		if ValidPackage(p) {
			models = append(models, p)
		}
	}
	if len(models) == 0 {
		return nil, nil
	}
	st, err := storeOf(ports)
	if err != nil {
		return nil, err
	}
	if repo.Class == formats.Local {
		return localProtected(ctx, st, repo.ID, models)
	}
	rqs := make([]rows.RefsQuery, len(models))
	naming := make(map[string]func(p, variant string) bool, len(models))
	for i, m := range models {
		rqs[i] = rows.RefsQuery{Model: m, Info: InfoPath(m), Refs: RefsPath(m), Revisions: RevisionInfoPath(m, "")}
		naming[m] = namingDocument(m, false)
	}
	docs, err := st.RefDocuments(ctx, repo.ID, rqs, func(model, p, variant string) bool { return naming[model](p, variant) })
	if err != nil {
		return nil, err
	}
	m := readMeter(ctx)
	defer m.Release()
	out := map[string]map[string][]formats.Protection{}
	for model, ds := range docs {
		names, listed, err := namesOf(m, ds)
		if err != nil {
			return nil, err
		}
		dropDeleted(names, listed, ds)
		refs := slices.Collect(maps.Values(names))
		slices.SortFunc(refs, func(a, b screenRef) int { return cmp.Compare(a.name, b.name) })
		prot := map[string][]formats.Protection{}
		for _, r := range refs {
			if r.commit != "" {
				prot[r.commit] = append(prot[r.commit], formats.Protection{Kind: formats.ProtectedRef, Detail: r.name})
			}
		}
		if len(prot) > 0 {
			out[model] = prot
		}
	}
	return out, nil
}

// dropDeleted removes the names the remote learned its upstream deleted (Q-HF-15490), the newest statement about a name counting: the
// refs confirmed after the name's newest document do not list it, or the upstream answered that the revision exists no longer while
// another document of the model was confirmed at or after that answer. Without such a confirmation the model itself may be gone, whose
// commits a rule keeps as before. main is never removed: the model info of the default branch goes by that name whatever the upstream
// calls it. The refs list no pull request and no abbreviated commit, so their silence removes neither.
func dropDeleted(names map[string]screenRef, listed map[string]string, docs []rows.Document) {
	var refsAt, confirmed time.Time
	gone := map[string]time.Time{}
	for _, d := range docs {
		s, _ := parseStored(d.Path)
		if s.kind == kindRefs && len(listed) > 0 {
			refsAt = d.ValidatedAt
		}
		switch {
		case d.GoneAt.IsZero():
			if d.ValidatedAt.After(confirmed) {
				confirmed = d.ValidatedAt
			}
		case s.kind == kindRevisionInfo:
			gone[s.rev] = d.GoneAt
		}
	}
	for name, r := range names {
		if name == defaultBranch {
			continue
		}
		_, inRefs := listed[name]
		unlisted := !inRefs && refsAt.After(r.at) && !strings.HasPrefix(name, "refs/") && !abbreviatedCommit(name)
		g, answered := gone[name]
		if unlisted || (answered && g.After(r.at) && !confirmed.Before(g)) {
			delete(names, name)
		}
	}
}

// abbreviatedCommit reports whether a revision may be the beginning of a commit's hash.
func abbreviatedCommit(rev string) bool {
	return strings.Trim(rev, "0123456789abcdefABCDEF") == ""
}

// localProtected keeps every commit of a local model a branch or a tag names, each with its names, by model; a model of more names than
// the routes read fails the call rather than protecting some.
func localProtected(ctx context.Context, st Store, repoID int64, models []string) (map[string]map[string][]formats.Protection, error) {
	namesOf, err := st.LocalPackageNames(ctx, repoID, models)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string][]formats.Protection{}
	for model, names := range namesOf {
		if len(names) > rows.MaxLocalRefs {
			return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, "huggingface: a model has more branches and tags than a cleanup rule reads")
		}
		prot := map[string][]formats.Protection{}
		for _, r := range names {
			prot[r.Commit] = append(prot[r.Commit], formats.Protection{Kind: formats.ProtectedRef, Detail: r.Name})
		}
		if len(prot) > 0 {
			out[model] = prot
		}
	}
	return out, nil
}
