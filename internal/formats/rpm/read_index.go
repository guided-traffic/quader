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
// from the rows the parse read of the primaries of the roots the remote holds (Q-RPM-60); a lookup that finds nothing names the roots
// the remote names whose primary is not parsed (unreadIndexes, Q-CUR-301), whose reads the screen starts one after the other.
// The read is a row of the download queue whose subject is the root's path and whose version is empty; its run takes the root's snapshot
// and parses its primary through the row's upstream, as a client's dnf makecache reads them.
//
//	IndexLevel(["10","BaseOS","x86_64","os"]) or (["10/BaseOS/x86_64/os"]) ─▶ "10/BaseOS/x86_64/os"; ["."] ─▶ "." (the top, root "")
//	ReadIndex(subject) ─▶ FetchRoot (repomd.xml, its .asc, verified) ─▶ the data port parses the primary in the run
//	unreadIndexes ─▶ Rocky: 10/BaseOS/x86_64/os, 10/AppStream/x86_64/os, 10/CRB/x86_64/os, 10/extras/x86_64/os, each until it is parsed

var _ formats.IndexReader = remoteAdapter{}

// IndexStore is the part of the data port that parses a root's primary in the run of a read of the index.
type IndexStore interface {
	ReadRemoteRoot(ctx context.Context, up discover.Upstream, repoID int64, root string,
		read func(ctx context.Context, up discover.Upstream, path string, max int64) ([]byte, bool, error)) (parsed bool, size int64, err error)
}

// topLevel names the top of a remote's tree as a level: the root "" of a remote whose URL is a root itself.
const topLevel = "."

// IndexLevel implements [formats.IndexReader]: a root of the tree, its directories as the level's parts (at most 16, each a name of
// Q-RPM-41) or as one part with slashes, as the tab lists a root (Q-UI-2394), or "." alone for the top of the tree; the subject is the
// root's path, "." for the top.
func (remoteAdapter) IndexLevel(path []string) (string, bool) {
	if len(path) == 1 && path[0] == topLevel {
		return topLevel, true
	}
	parts := strings.Split(strings.Join(path, "/"), "/")
	if len(path) == 0 || len(parts) > maxDirs-1 || slices.ContainsFunc(parts, func(p string) bool { return !validSegment(p) }) {
		return "", false
	}
	root := strings.Join(parts, "/")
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
		return 0, 0, 0, errs.RefusedField(errs.InvalidValue("/name", errs.ReasonUnknown, "The index of "+subject+" is no root an RPM remote reads."))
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

// presetIndexRoots are the roots a remote of a preset names, in the order a lookup reads their indexes (remote-curation.md Q-CUR-298,
// Q-CUR-301): the root of the preset's probe first, then the repositories its distribution enables or documents beside it for the
// same release and architecture, each measured on 2026-12-19 to answer its repomd.xml.
func presetIndexRoots(id string) []string {
	switch id {
	case "rocky", "almalinux":
		return []string{"10/BaseOS/x86_64/os", "10/AppStream/x86_64/os", "10/CRB/x86_64/os", "10/extras/x86_64/os"}
	case "centos-stream":
		return []string{"10-stream/BaseOS/x86_64/os", "10-stream/AppStream/x86_64/os", "10-stream/CRB/x86_64/os"}
	case "fedora":
		return []string{"development/rawhide/Everything/x86_64/os"}
	case "epel":
		return []string{"10/Everything/x86_64"}
	case "opensuse":
		return []string{"tumbleweed/repo/oss", "tumbleweed/repo/non-oss", "update/tumbleweed"}
	}
	return nil
}

// namedRoots are the roots the remote names, in the order a lookup reads them (Q-CUR-298, Q-CUR-301, Q-CUR-302): its preset's, else the
// top of the tree, which the format's connection test holds to be a root; "." names the top.
func namedRoots(u discover.Upstream) []string {
	for _, p := range upstreamPresets() {
		if roots := presetIndexRoots(p.ID); len(roots) > 0 && discover.SameUpstream(u.Base(), p.URL) {
			return roots
		}
	}
	return []string{topLevel}
}

// rootLevel is a root as a level's parts: its directories, or "." alone for the top.
func rootLevel(root string) []string {
	if root == "" || root == topLevel {
		return []string{topLevel}
	}
	return strings.Split(root, "/")
}

// indexRoots are the roots of the remote as the tab lists them (Q-UI-2394): the roots it names, in their order, then every other root
// it holds a snapshot of, by name; unread are those of them whose primary Quader has not parsed. "." names the top of the tree.
func (a remoteAdapter) indexRoots(ctx context.Context, u discover.Upstream) (roots []string, unread map[string]bool, err error) {
	st, repoID, err := a.passPort(u)
	if err != nil {
		return nil, nil, err
	}
	held, err := st.RemoteRootsParsed(ctx, repoID, nil, "")
	if err != nil {
		return nil, nil, err
	}
	parsed := map[string]bool{}
	var others []string
	named := namedRoots(u)
	for _, r := range held {
		name := r.Root
		if name == "" {
			name = topLevel
		}
		parsed[name] = parsed[name] || r.Parsed
		if !slices.Contains(named, name) && !slices.Contains(others, name) {
			others = append(others, name)
		}
	}
	slices.Sort(others)
	roots = append(slices.Clone(named), others...)
	unread = map[string]bool{}
	for _, r := range roots {
		if parsed[r] {
			continue
		}
		// A root whose snapshot moved since its parse still answers from the rows of that parse: it is read.
		root, _ := rootOfSubject(r)
		some, err := st.RemoteSearch(ctx, repoID, []string{root}, nil, "", 1)
		if err != nil {
			return nil, nil, err
		}
		if len(some) == 0 {
			unread[r] = true
		}
	}
	return roots, unread, nil
}

// unreadIndexes is what a lookup that found nothing says of the indexes (remote-curation.md Q-CUR-297, Q-CUR-301): whether Quader parsed
// the primary of any root, and the roots the remote names whose primary it has not parsed, in their order, nil once every one is.
func (a remoteAdapter) unreadIndexes(ctx context.Context, u discover.Upstream) (read bool, levels [][]string, err error) {
	roots, unread, err := a.indexRoots(ctx, u)
	if err != nil {
		return false, nil, err
	}
	for _, r := range roots {
		read = read || !unread[r]
	}
	if !read {
		st, repoID, err := a.passPort(u)
		if err != nil {
			return false, nil, err
		}
		some, err := st.RemoteSearch(ctx, repoID, nil, nil, "", 1)
		if err != nil {
			return false, nil, err
		}
		read = len(some) > 0
	}
	for _, r := range namedRoots(u) {
		if unread[r] {
			levels = append(levels, rootLevel(r))
		}
	}
	return read, levels, nil
}
