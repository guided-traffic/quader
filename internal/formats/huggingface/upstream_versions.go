package huggingface

import (
	"github.com/guided-traffic/quader/internal/formats"
)

var _ formats.VersionLister = remoteAdapter{}

// namedCommit is the commit a stored model info names: the model's default branch's, or a revision's.
type namedCommit struct {
	id, commit string
}

// namedRefs are the refs of a model: its branches, tags and converts with the commits they point at.
type namedRefs struct {
	id   string
	refs refsDoc
}

// ListedVersions implements [formats.VersionLister] (repositories-and-proxy.md R-REPO-079): a model info names the commit of its
// revision, and the refs the commits their branches and tags point at, all of which the Hub offers. The Hub has no list of a model's
// commits a client reads, and a commit no branch or tag names any more is still served by its hash (a ref of the kind former, R-HF-014),
// so both are partial and nothing names a commit as deleted but the Hub's 404.
func (remoteAdapter) ListedVersions(_ formats.Path, _ string, data any) (formats.VersionListing, bool) {
	var id string
	var commits []string
	switch d := data.(type) {
	case namedCommit:
		id = d.id
		if d.commit != "" {
			commits = []string{d.commit}
		}
	case namedRefs:
		id = d.id
		seen := map[string]bool{}
		for _, list := range [][]refEntry{d.refs.Branches, d.refs.Tags, d.refs.Converts} {
			for _, e := range list {
				if c, ok := CommitOf(e.TargetCommit); ok && !seen[c] {
					seen[c] = true
					commits = append(commits, c)
				}
			}
		}
	}
	if len(commits) == 0 {
		return formats.VersionListing{}, false
	}
	return formats.VersionListing{Packages: []formats.ListedPackage{{Name: id, Versions: commits}}, Partial: true}, true
}

// DeletedVersions implements [formats.VersionLister]: the Hub's 404 for a model's info is the deletion of the model, every commit with it,
// and for the info at a commit the deletion of that commit (a squashed history).
func (remoteAdapter) DeletedVersions(p formats.Path, _ string) (string, string, bool) {
	s, ok := parseStored(p.Path)
	switch {
	case !ok:
		return "", "", false
	case s.kind == kindModelInfo:
		return s.id, "", true
	case s.kind == kindRevisionInfo && IsCommit(s.rev):
		return s.id, s.rev, true
	}
	return "", "", false
}
