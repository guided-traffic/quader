package conda

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/workmem"
)

// listedReadBytes is what a listed file weighs in the caller's filter beside its texts: its place in its page and in the set, and the room
// the set's map leaves free.
const listedReadBytes = 160

// filterBatch is how many files the caller's filter reads and decides at once (ListingPage, PathsAllowed).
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

// namesRead is what a caller whose read depends on the package reads of a subdir of a local repository (callerFilter): the names of which the
// caller may read every live file, and the files it may read. What it holds is charged to the request until release.
type namesRead struct {
	names, files map[string]bool
	// newest is when the newest current shard of the names that pass was written, zero for none: the time of an index of them (R-EP-018).
	newest time.Time
	work   *workmem.Meter
}

func (n *namesRead) reads(name string) bool { return n.names[name] }

// readsFile is reads for an index that lists files: a file is one the filter decided, so one stored since is not listed.
func (n *namesRead) readsFile(f condapkg.FileName) bool {
	return n.names[f.Name] && n.files[f.String()]
}

func (n *namesRead) release() { n.work.Release() }

// fingerprint names the set in the key of a virtual repository's filtered index (vreads.fingerprint) by the names the caller reads. They are what the
// repository's own index lists the caller; a name it leaves out is not told by the digest either (Q-CONDA-60750).
func (n *namesRead) fingerprint() string {
	h := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(n.names)) {
		hashText(h, name)
	}
	return "names " + hex.EncodeToString(h.Sum(nil))
}

// callerFilter is the filter of a caller whose read depends on the package (Q-CONDA-37): a name passes when the subdir holds a live file
// of it and the caller may read every one of them. A shard lists every file of its name and is one set of bytes for every caller, named by
// its hash, so a name is shown whole or not at all; a name whose files the caller reads only in part is left out, never cut. The caller
// releases what it returns once the answer ended.
//
// The files are read a page at a time, each page charged before anything of it is kept, and of at most maxNames names (Q-CONDA-109730).
func (f *Format) callerFilter(ctx context.Context, rq *formats.Request, st Store, subdir string) (*namesRead, error) {
	n := &namesRead{names: map[string]bool{}, files: map[string]bool{}, work: workmem.NewMeter(ctx, classicChargeStep)}
	if err := n.decide(ctx, rq, st, subdir, f.filterBatch, f.maxNames); err != nil {
		n.release()
		return nil, err
	}
	return n, nil
}

// decide asks for the caller's read of each live file of the subdir, batch of them at once, and ends at more than most names. A name passes
// once its last file was read: the files come by name, so the next name, or the end, says so.
func (n *namesRead) decide(ctx context.Context, rq *formats.Request, st Store, subdir string, batch, most int) error {
	var last rows.Listed // the file read last, and of its name:
	var reads bool       // whether the caller may read every file so far
	var written time.Time
	met := 0
	settle := func() {
		if !reads {
			return
		}
		n.names[last.Name] = true
		if written.After(n.newest) {
			n.newest = written
		}
	}
	for more := true; more; {
		page, err := st.ListingPage(ctx, rq.RepoRef().ID, subdir, last.Name, last.File, batch)
		if err != nil {
			return err
		}
		more = page.More && len(page.Files) > 0
		paths := make([]string, len(page.Files))
		for i, l := range page.Files {
			if err := n.work.Add(listedReadBytes + int64(len(l.Name)+len(l.File))); err != nil {
				return err
			}
			paths[i] = filePath(subdir, l.File)
		}
		ok, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
		if err != nil {
			return err
		}
		for i, l := range page.Files {
			if met == 0 || l.Name != last.Name {
				settle()
				if met == most {
					return tooManyNamesToDecide(subdir)
				}
				met++
				reads, written = true, time.Time{}
			}
			reads = reads && ok[i]
			if ok[i] {
				n.files[l.File] = true
			}
			if l.WrittenAt.After(written) {
				written = l.WrittenAt
			}
			last = l
		}
	}
	settle()
	return nil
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
	return filteredKey(rq, k, v.fingerprint())
}

// fingerprint is the view's read set in a key, "" for a view without one. It is asked for a keyed answer alone (R-BAS-081).
func (v *callerView) fingerprint() string {
	if v.set == nil {
		return ""
	}
	return v.set.Fingerprint()
}

// filteredKey is k as the key of a document filtered for the callers of the read set; ok is false without one.
func filteredKey(rq *formats.Request, k formats.RenditionKey, readSet string) (formats.RenditionKey, bool) {
	k.ReadSet, k.Endpoint, k.Exposure = readSet, rq.Endpoint.Name, rq.Endpoint.ExposureFingerprint
	return k, readSet != ""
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
