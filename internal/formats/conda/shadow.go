package conda

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
)

var (
	_ formats.NameServer  = remoteAdapter{}
	_ formats.NameIndexer = remoteAdapter{}
)

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member (R-CONDA-016, Q-CONDA-49): a channel
// has no document per package, so the check reads the versions the remote holds, also those its upstream no longer lists (R-REPO-029,
// Q-CONDA-46), and the indexes it stores, each subdir's shard index, or its classic index where it stores no shard index. A name none of
// them names is open while the remote stores no index of a subdir a first publish has to have read, whichever subdir the publish goes to
// (checkedSubdirs, Q-CONDA-8170, Q-CONDA-109760), or the index the check reads of a subdir is lost: the check then has the remote fetch it
// (NameIndexes, Q-CONDA-36240). A further subdir is not asked (H-4110), and a stored index that is due is renewed first. An index that cannot be read hides no other
// subdir's name; no other index of its subdir is read in its place, which may be older. Where the remote cannot fetch it, or it is not
// lost, its error is the answer. An offline remote serves what it stores, and a question without a path names no subdir; a
// path that is no package file's leaves the name open. A name is compared as written (R-CONDA-003). The view settings of the virtual repository name no scope:
// a conda client reads every subdir of its platform and noarch.
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	var open formats.NameAnswer
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return open, err
	}
	if held, err := st.StoredVersions(ctx, q.Remote.ID, q.Name, 1); err != nil {
		return open, err
	} else if len(held) > 0 {
		return formats.NameAnswer{Served: true, Known: true}, nil
	}
	docs, err := st.RemoteIndexes(ctx, q.Remote.ID)
	if err != nil {
		return open, err
	}
	var failed []rows.StoredDocument
	var first error
	for _, d := range indexesToRead(docs) {
		found, err := documentNames(ctx, h.Readings(), st, d, q.Name, repodata.MaxMergedNames)
		switch {
		case found:
			return formats.NameAnswer{Served: true, Known: true}, nil
		case err != nil && ctx.Err() != nil:
			return open, err
		case err != nil:
			failed = append(failed, d)
			first = cmp.Or(first, err)
		}
	}
	if q.Offline || q.Path == "" {
		if first != nil || q.Offline {
			return formats.NameAnswer{Known: first == nil}, first
		}
		out := formats.NameAnswer{Known: true}
		for _, d := range indexesToRead(docs) {
			out.Rests = append(out.Rests, formats.Path{Path: d.Path})
		}
		return out, nil
	}
	if first != nil {
		// A read that found an index's bytes lost has marked it: what is stored is asked once more.
		if docs, err = st.RemoteIndexes(ctx, q.Remote.ID); err != nil {
			return open, err
		}
		if !allLost(indexesToRead(docs), failed) {
			return open, first
		}
	}
	sets, ok := indexSets(docs, q.Path)
	if !ok {
		return open, first
	}
	return formats.AnswerOfSets(sets), nil
}

// allLost reports whether each of the indexes that could not be read is marked lost and still one of docs, the indexes the check reads: one
// in whose place another stands by now says nothing of its subdir, which was not read.
func allLost(docs, failed []rows.StoredDocument) bool {
	return !slices.ContainsFunc(failed, func(f rows.StoredDocument) bool {
		return !slices.ContainsFunc(docs, func(d rows.StoredDocument) bool { return d.Lost && d.Path == f.Path && d.SHA256 == f.SHA256 })
	})
}

// NameIndexes implements [formats.NameIndexer]: the indexes of each subdir a first publish has to have read, in the order a file's fetch
// reads them (fetchFor), with the stored one the check reads, and of each further subdir whose stored index is lost; a lost index is none.
// None for an offline remote, a question without a path and a path that is no package file's.
func (remoteAdapter) NameIndexes(ctx context.Context, h formats.Host, q formats.NameQuery) ([]formats.IndexSet, error) {
	if q.Offline || q.Path == "" {
		return nil, nil
	}
	st, err := portOf(h.FormatData(ID))
	if err != nil {
		return nil, err
	}
	docs, err := st.RemoteIndexes(ctx, q.Remote.ID)
	if err != nil {
		return nil, err
	}
	sets, _ := indexSets(docs, q.Path)
	return sets, nil
}

// checkedPlatforms are the subdirs every first publish of a name is compared with: those of the catalogue, then the further ones for which
// conda-forge, or two of the public channels read on 2026-12-31, hold packages (Q-CONDA-109760). The catalogue reads none of these: each
// entry would cost every lookup a request.
func checkedPlatforms() []string {
	return append(catalogueSubdirs(), "linux-s390x", "linux-riscv64", "linux-armv7l", "win-32", "win-arm64")
}

// checkedSubdirs are the subdirs a name's first publish is compared with: its own, then checkedPlatforms. Only the first publish of a name
// is compared, and a channel names no small list of its subdirs.
func checkedSubdirs(own string) []string {
	return append([]string{own}, slices.DeleteFunc(checkedPlatforms(), func(sd string) bool { return sd == own })...)
}

// indexSets are the indexes of each subdir of checkedSubdirs, with the index the check reads of it (indexesToRead) among the stored indexes
// docs, then of each further subdir whose index is lost, for a package file's path; ok is false for another path, which names no subdir. A
// lost index is one the remote stores none of.
func indexSets(docs []rows.StoredDocument, path string) (sets []formats.IndexSet, ok bool) {
	cp, ok := parsePath(path)
	if !ok || cp.kind != kindFile {
		return nil, false
	}
	read := map[string]rows.StoredDocument{}
	for _, d := range indexesToRead(docs) {
		sd, _, _ := strings.Cut(d.Path, "/")
		read[sd] = d
	}
	checked := checkedSubdirs(cp.subdir)
	for _, sd := range checked {
		set := formats.IndexSet{Paths: indexesOf(sd)}
		if d := read[sd]; !d.Lost {
			set.Stored = d.Path
		}
		sets = append(sets, set)
	}
	for _, d := range indexesToRead(docs) {
		if sd, _, _ := strings.Cut(d.Path, "/"); d.Lost && !slices.Contains(checked, sd) {
			sets = append(sets, formats.IndexSet{Paths: indexesOf(sd)})
		}
	}
	return sets, true
}

// indexesOf are the indexes of a subdir in the order a file's fetch reads them.
func indexesOf(subdir string) []formats.Path {
	return []formats.Path{{Path: subdir + "/" + FileShardIndex}, {Path: subdir + "/" + FileRepodataZst}, {Path: subdir + "/" + FileRepodata}}
}

// indexesToRead picks of a remote's stored indexes the one per subdir the check reads: the shard index, else the classic .zst, else the
// plain classic index.
func indexesToRead(docs []rows.StoredDocument) []rows.StoredDocument {
	rank := func(p string) int {
		switch {
		case strings.HasSuffix(p, "/"+FileShardIndex):
			return 0
		case strings.HasSuffix(p, "/"+FileRepodataZst):
			return 1
		}
		return 2
	}
	best := map[string]rows.StoredDocument{}
	var order []string
	for _, d := range docs {
		subdir, _, ok := strings.Cut(d.Path, "/")
		if !ok {
			continue
		}
		b, seen := best[subdir]
		if !seen {
			order = append(order, subdir)
		}
		if !seen || rank(d.Path) < rank(b.Path) {
			best[subdir] = d
		}
	}
	out := make([]rows.StoredDocument, 0, len(order))
	for _, s := range order {
		out = append(out, best[s])
	}
	return out
}

// documentNames reports whether a stored index lists name. The names of an index are read once per replica: a shard index's with the reading
// the remote's requests use as well (keptIndex), whose waiters an error of opening or reading the stored bytes here does not answer
// (errs.Own); a classic index's by its file names, one whose record does not read among them (keptNames), and by a scan up to the name where
// it lists more than maxNames.
func documentNames(ctx context.Context, c formats.ReadingCache, st Store, d rows.StoredDocument, name string, maxNames int) (bool, error) {
	subdir, ok := strings.CutSuffix(d.Path, "/"+FileShardIndex)
	if !ok {
		names, err := keptNames(ctx, c, st, d, maxNames)
		switch {
		case err != nil:
			return false, err
		case names.over:
			return scanNames(ctx, st, d, name)
		}
		return names.has(name)
	}
	ix, err := keptIndex(ctx, c, subdir, d.SHA256, d.Size, func(ctx context.Context) ([]byte, error) {
		rc, err := st.OpenDocument(ctx, d)
		if err != nil {
			return nil, errs.Own(err)
		}
		defer rc.Close()
		b, err := readBounded(rc, MaxDocumentBytes, "shard index")
		return b, errs.Own(err)
	})
	if err != nil {
		return false, err
	}
	_, ok = ix.shards[name]
	return ok, nil
}
