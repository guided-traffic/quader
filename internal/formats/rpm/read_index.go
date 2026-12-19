package rpm

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// A read of the index of an RPM remote (remote-curation.md Q-CUR-297, R-RPM-016): a repository looks no name up, so the catalogue answers
// from the rows the parse read of the primaries of the roots the remote holds (Q-RPM-60); a lookup on a remote no client has read
// through names one root (firstIndex), whose read the screen starts at once. The read is a row of the download queue whose subject is
// the root's path and whose version is empty; its run takes the root's snapshot and parses its primary through the row's upstream, as a
// client's dnf makecache reads them.
//
//	IndexLevel(["10","BaseOS","x86_64","os"]) ─▶ "10/BaseOS/x86_64/os"; ["."] ─▶ "." (the top of the tree, root "")
//	ReadIndex(subject) ─▶ FetchRoot (repomd.xml, its .asc, verified) ─▶ the data port parses the primary in the run

var _ formats.IndexReader = remoteAdapter{}

// IndexStore is the part of the data port that parses a root's primary in the run of a read of the index.
type IndexStore interface {
	ReadRemoteRoot(ctx context.Context, up discover.Upstream, repoID int64, root string,
		read func(ctx context.Context, up discover.Upstream, path string, max int64) ([]byte, bool, error)) (parsed bool, size int64, err error)
}

// topLevel names the top of a remote's tree as a level: the root "" of a remote whose URL is a root itself.
const topLevel = "."

// IndexLevel implements [formats.IndexReader]: a root of the tree, its directories as the level's parts (at most 16, each a name of
// Q-RPM-41), or "." alone for the top of the tree; the subject is the root's path, "." for the top.
func (remoteAdapter) IndexLevel(path []string) (string, bool) {
	if len(path) == 1 && path[0] == topLevel {
		return topLevel, true
	}
	if len(path) == 0 || len(path) > maxDirs-1 || slices.ContainsFunc(path, func(p string) bool { return !validSegment(p) }) {
		return "", false
	}
	root := strings.Join(path, "/")
	rp, ok := parsePath(repoMDPath(root))
	if !ok || rp.kind != kindRepodata || rp.root != root {
		return "", false
	}
	return root, true
}

// rootOfSubject reads a row's subject back into its root.
func rootOfSubject(subject string) (string, bool) {
	if subject == topLevel {
		return "", true
	}
	s, ok := (remoteAdapter{}).IndexLevel(strings.Split(subject, "/"))
	return s, ok && s == subject
}

// ReadIndex implements [formats.IndexReader]: the root's snapshot through u, the run's upstream, stored and verified against
// rpm.upstreamKeys as a request for its repomd.xml does (R-RPM-017), then its primary parsed into the rows the catalogue reads. The level
// is one index file; parsed is 1 when the run parsed it anew.
func (a remoteAdapter) ReadIndex(ctx context.Context, u discover.Upstream, subject string) (files, parsed int, bytes int64, err error) {
	root, ok := rootOfSubject(subject)
	if !ok {
		return 0, 0, 0, errs.E(errs.Invalid, errs.CodeValidation, "The index of "+subject+" is no root an RPM remote reads.")
	}
	st, repoID, err := a.passPort(u)
	if err != nil {
		return 0, 0, 0, err
	}
	ix, ok := st.(IndexStore)
	if !ok {
		return 0, 0, 0, errs.E(errs.Internal, errs.CodeInternal, "The rpm format has no data port to read the index into.")
	}
	if err := FetchRoot(ctx, st, u, repoID, root); err != nil {
		return 0, 0, 0, err
	}
	fresh, size, err := ix.ReadRemoteRoot(ctx, u, repoID, root, ReadRootFile)
	if err != nil {
		return 1, 0, 0, err
	}
	if fresh {
		return 1, 1, size, nil
	}
	return 1, 0, 0, nil
}

// firstIndex is the root a first lookup reads (remote-curation.md Q-CUR-297, Q-CUR-298): the root whose repomd.xml the remote's
// connection test probes, the preset's (Rocky's 10/BaseOS/x86_64/os) or, for a URL of no preset, which the test holds to be a root
// itself, the top of the tree.
func firstIndex(u discover.Upstream) []string {
	probe := DirRepodata + "/" + RepoMD
	for _, p := range upstreamPresets() {
		if p.ProbePath != "" && discover.SameUpstream(u.Base(), p.URL) {
			probe = p.ProbePath
		}
	}
	return rootLevel(probe)
}

// rootLevel is the level of the root whose repomd.xml is probe.
func rootLevel(probe string) []string {
	rp, ok := parsePath(probe)
	if !ok || rp.kind != kindRepodata {
		return nil
	}
	if rp.root == "" {
		return []string{topLevel}
	}
	return strings.Split(rp.root, "/")
}
