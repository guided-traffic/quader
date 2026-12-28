package conda

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// filterBatch is how many file paths the caller's filter decides at once (PathsAllowed).
const filterBatch = 512

// nameFilter says whether a caller may see a name of a subdir in the indexes and read its shard (R-CONDA-010, R-AUTHZ-016). Nil lets
// every name pass: the caller reads the whole repository.
type nameFilter func(name string) bool

// readAccess decides a caller's read of a document of the channel that lists or holds the packages of several names: an index or a
// shard (R-CONDA-010, R-AUTHZ-016). all is true for a caller who reads every package of the repository, so the indexes need no filter
// and are kept in the rendition cache (R-ARCH-012). A caller who reads no package of it gets the refusal the read of the path gets (the
// challenge for the anonymous caller, 404 for another); a caller whose read depends on the package passes, and the filter decides the
// names. The read check of the path alone would refuse the second kind of caller, whose grant names packages and no document. scope is
// the caller's read scope, which a remote's view asks by name (remoteFilter).
func readAccess(ctx context.Context, rq *formats.Request, path string) (all bool, scope formats.ReadScope, err error) {
	scope, err = rq.Host.Resolver().ReadScope(ctx, rq, []qname.Repo{rq.Repo.Name})
	if err != nil {
		return false, nil, err
	}
	switch scope.Shape(rq.Repo.Name) {
	case formats.ReadAll:
		return true, scope, nil
	case formats.ReadRows:
		return false, scope, nil
	}
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return false, nil, err
	}
	return false, nil, notFound(path)
}

// callerFilter is the filter of a caller whose read depends on the package (Q-CONDA-37): a name passes when the subdir holds a live file
// of it and the caller may read every one of them. A shard lists every file of its name and is one set of bytes for every caller, named by
// its hash, so a name is shown whole or not at all; a name whose files the caller reads only in part is left out, never cut.
func callerFilter(ctx context.Context, rq *formats.Request, st Store, subdir string) (nameFilter, error) {
	listed, err := st.Listing(ctx, rq.RepoRef().ID, subdir)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for start := 0; start < len(listed); start += filterBatch {
		batch := listed[start:min(start+filterBatch, len(listed))]
		paths := make([]string, len(batch))
		for i, l := range batch {
			paths[i] = filePath(subdir, l.File)
		}
		ok, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
		if err != nil {
			return nil, err
		}
		for i, l := range batch {
			prev, seen := allowed[l.Name]
			allowed[l.Name] = ok[i] && (prev || !seen)
		}
	}
	return func(name string) bool { return allowed[name] }, nil
}

// callerView is what a caller whose read depends on the package reads of a remote: the one value its indexes are filtered by and its
// shards are decided by, so that no index lists a name whose shard the caller is refused.
type callerView struct {
	reads nameFilter
	set   formats.ReadSet // nil where the read scope states none
}

// key is k as the key of a document filtered through the view; ok is false for a view without a read set, whose document is kept for no
// one (Q-ARCH-80570).
func (v *callerView) key(rq *formats.Request, k formats.RenditionKey) (formats.RenditionKey, bool) {
	if v.set == nil {
		return formats.RenditionKey{}, false
	}
	k.ReadSet, k.Endpoint, k.Exposure = v.set.Fingerprint(), rq.Endpoint.Name, rq.Endpoint.ExposureFingerprint
	return k, k.ReadSet != ""
}

// remoteFilter decides a caller's read of a remote's index or shard (R-CONDA-015, Q-CONDA-47): nil for a caller who reads every package
// of the repository, the refusal of the path for one who reads none, and for a caller whose read depends on the package the view that
// decides each name. A remote lists its upstream's files, not the files it holds, so the name decides, as the grant does: a Conda
// repository refuses a path pattern that restricts (Q-AUTHZ-343), and its grants narrow by name. The request returned is the one the
// handler goes on with: for a caller with a view, one whose fetches of the channel's documents decide the populate check anywhere in the
// repository (formats.Request.WithRepositoryFill, Q-CONDA-68), since its grants name no index and no shard; the caller is then served
// the document filtered.
func remoteFilter(ctx context.Context, rq *formats.Request, path string) (*formats.Request, *callerView, error) {
	all, scope, err := readAccess(ctx, rq, path)
	if err != nil || all {
		return rq, nil, err
	}
	repo := rq.Repo.Name
	v := &callerView{reads: func(name string) bool { return scope.MayRead(repo, name, "") }}
	if set, ok := scope.ReadSet(repo); ok {
		v.set, v.reads = set, set.Reads
	}
	return rq.WithRepositoryFill(), v, nil
}
