package huggingface

import "net/http"

// StoredPath implements formats.StoredPather (repositories-and-proxy.md R-REPO-019, Q-HF-182): the stored path a client's read of a model
// or a dataset addresses, escaped as a request path is (a revision's "/" escaped into its one segment comes back escaped twice, so that
// cleaning the path leaves the stored name). A model info, a revision's info and the refs are the stored documents of their own
// paths; a file and a listing of a commit are the commit's file and listing. A file or a listing named by a branch or a tag is stored
// under the commit the revision names, which only its info says: it reads as that info, the document a request of the path is decided on
// first. whoami, a page, a Xet read and a write name nothing a member stores.
func (f Format) StoredPath(escaped string) (string, bool) {
	r, params, err := f.Match(http.MethodGet, escaped)
	if err != nil {
		return "", false
	}
	id, rev := params.Get(paramModel), params.Get(paramRev)
	commit, isCommit := CommitOf(rev)
	switch r.Name {
	case RouteModel, RouteDataset:
		return escapePath(InfoPath(id)), true
	case RouteRevision, RouteDatasetRevision:
		return escapePath(RevisionInfoPath(id, rev)), true
	case RouteRefs, RouteDatasetRefs:
		return escapePath(RefsPath(id)), true
	case RouteTree, RouteDatasetTree:
		if isCommit {
			return escapePath(ListingPath(id, commit)), true
		}
		return escapePath(RevisionInfoPath(id, rev)), true
	case RouteFile, RouteDatasetFile:
		if isCommit {
			return escapePath(FilePath(id, commit, params.Get(paramFile))), true
		}
		return escapePath(RevisionInfoPath(id, rev)), true
	}
	return "", false
}
