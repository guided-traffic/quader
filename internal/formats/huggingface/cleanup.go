package huggingface

import (
	"cmp"
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/rows"
)

var _ formats.CleanupProtector = Format{}

// CleanupProtected keeps every commit of the model that a branch, a tag or a named revision resolves to in the remote's stored documents
// (R-HF-004, Q-HF-82): the refs, the model info of the default branch (main) and the model info of a revision by name, each name at the
// commit its newest document names, as the model's page shows it. A ref the remote read again at another commit protects that one; a ref
// the upstream deleted protects its last commit while the remote keeps answering the name with it. The documents are read outside the
// package's lock, so a ref the remote moves during a removal is learned only by the next run (H-3553). A document past the bounds of the
// read fails the call rather than protecting nothing. Only the class remote stores refs today.
func (Format) CleanupProtected(ctx context.Context, ports formats.DataPorts, repo formats.RepoRef, pkg string) (map[string][]formats.Protection, error) {
	if repo.Class != formats.Remote || !ValidID(pkg) {
		return nil, nil
	}
	st, err := storeOf(ports)
	if err != nil {
		return nil, err
	}
	docs, err := st.RefDocuments(ctx, repo.ID, rows.RefsQuery{
		Info: ModelInfoPath(pkg), Refs: RefsPath(pkg), Revisions: RevisionInfoPath(pkg, ""),
	}, namingDocument(pkg, false))
	if err != nil {
		return nil, err
	}
	refs := refsFrom(docs)
	slices.SortFunc(refs, func(a, b screenRef) int { return cmp.Compare(a.name, b.name) })
	out := map[string][]formats.Protection{}
	for _, r := range refs {
		if r.commit != "" {
			out[r.commit] = append(out[r.commit], formats.Protection{Kind: formats.ProtectedRef, Detail: r.name})
		}
	}
	return out, nil
}
