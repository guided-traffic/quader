package pypi

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/index"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// The virtual class (formats/pypi.md R-PYPI-017, R-PYPI-018). The virtual engine plans a request (the repository's patterns, the pin
// rules and the claims, the members the caller may read and fill), asks each member for its project page and caches the merge; PyPI
// gives a local member's page from its rows, the merge by file name, and reads the merged page per caller (handlers_virtual.go).
//
//	GET simple/six/ ──▶ the engine: plan (claims first) ──▶ local members: LocalDocument (rows, yanks)
//	                                                    └─▶ remote members: the stored upstream page (+ held files, rules, populate right)
//	                    Merge: by file name, the first member in (tier, position) wins (Q-PYPI-18); each file names its member
//	                    the handler: the files each member lets the caller read ──▶ one model ──▶ HTML or JSON
//	GET packages/six/<file>.provenance ──▶ the merged page's entry of the file ──▶ its member: the local item, the remote's document

// virtualFacts are the descriptor's facts of the class virtual (R-PYPI-017): the class, and priority members (R-REPO-022), so that a
// local repository can be asked before every other member whatever the list's order.
func virtualFacts(d *formats.Descriptor) {
	d.Classes = append(d.Classes, formats.Virtual)
	d.PriorityMembers = true
}

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{f: f} }

type virtualAdapter struct{ f *Format }

var _ formats.VirtualAdapter = virtualAdapter{}

// vfile is one file of a member's page as the merge takes it and of the merged page: the entry, the spelling its version is listed by
// (PEP 700), and the member it comes from, whose grants decide whether a caller sees it (R-PYPI-018).
type vfile struct {
	index.File
	Version string
	Member  string `json:",omitempty"`
	// Copied marks a local member's file whose version is a copy of an upstream's (formats.VersionRow.Upstream). The merged page has none.
	Copied bool `json:",omitempty"`
	// remote says that a remote member contributed the file, while the parts are merged.
	remote bool
}

// vpage is a local member's page and the merged page: the document the merged-metadata cache keeps. It names no caller and no address
// but the relative ones of every page (Q-PYPI-6), so every caller of one plan shares it: a file's provenance is its path in the
// repository, which the handler makes absolute on the virtual repository's address (R-PYPI-029).
type vpage struct {
	Files []vfile
}

// Strategy: a project's page is merged over every member (R-PYPI-017). The project list is the handler's union of the members' rows and
// a file is the engine's walk of the tiers, so no other path is asked for a document.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if _, ok := pageOf(p.Path); ok {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix: a remote caches a project's files below `packages/<project>/`.
func (virtualAdapter) ArtifactPrefix(name string) string { return dirPackages + "/" + name + "/" }

// LocalDocument renders a local member's page from its rows (R-ARCH-015): every live file with its facts, its version's yank and its
// provenance's path, whatever the caller may read, which the handler decides per member. The revision is read before the rows, so a commit that raced the
// read can only make the recorded revision older than the document. A member without a live file of the project holds no page.
func (virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	project, ok := pageOf(p.Path)
	if !ok {
		return nil, 0, false, errs.E(errs.Internal, errs.CodeInternal, "The path is no project page of the PyPI format.")
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, 0, false, err
	}
	revs, err := rq.Host.Packages().RevSeqs(ctx, []formats.RepoRef{member}, project)
	if err != nil {
		return nil, 0, false, err
	}
	rev := revs[member.ID]
	files, err := st.ProjectFiles(ctx, nil, member.ID, project)
	if err != nil || len(files) == 0 {
		return nil, rev, false, err
	}
	facts, err := versionFactsOf(ctx, rq, member, st, project)
	if err != nil {
		return nil, 0, false, err
	}
	var pg vpage
	for _, r := range files {
		e := vfile{File: rowEntry(project, r), Version: cmp.Or(facts.display[r.Version], r.Version), Copied: facts.copied[r.Version]}
		e.YankReason, e.Yanked = facts.yanks[r.Version]
		if r.Provenance != nil {
			e.Provenance = ProvenancePath(project, r.Filename)
		}
		pg.Files = append(pg.Files, e)
	}
	doc, err := json.Marshal(pg)
	if err != nil {
		return nil, 0, false, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return doc, rev, true, nil
}

// rowEntry is a local file's entry from its row (R-PYPI-007).
func rowEntry(project string, r rows.File) index.File {
	e := index.File{
		Filename: r.Filename, URL: index.FileURL(project, r.Filename), SHA256: hex.EncodeToString(r.SHA256[:]), Size: r.Size,
		UploadTime: r.UploadedAt, RequiresPython: r.RequiresPython,
	}
	if r.CoreMetadata != nil {
		e.CoreMetadata = hex.EncodeToString(r.CoreMetadata[:])
	}
	return e
}

// Merge takes each file name from the first member that has it in the resolution order, local members before remote ones and each
// tier in its position (Q-PYPI-18); the entry is that member's, its yank, Requires-Python, core metadata and provenance included, so a
// file and its provenance never come from two members (R-PYPI-029). A remote member's
// part is its stored upstream page with the files it holds that the page no longer lists (Q-REPO-494), less the versions its delivery
// rules hold back (R-CUR-003) and, for a caller who may not fill it, the versions it has not cached (R-AUTHZ-008). A remote member whose
// page cannot be read is left out with the files it holds still listed (ADR-325, Q-REPO-500).
func (a virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	project, ok := pageOf(p.Path)
	if !ok {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "The path is no merged document of the PyPI format.")
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return formats.MergeResult{}, err
	}
	ordered := slices.Clone(docs)
	slices.SortStableFunc(ordered, func(x, y formats.MemberDocument) int {
		return cmp.Or(cmp.Compare(x.Tier, y.Tier), cmp.Compare(x.Position, y.Position))
	})
	var res formats.MergeResult
	parts := make([][]vfile, 0, len(ordered))
	for _, d := range ordered {
		files, err := memberFiles(ctx, st, project, d)
		var cause error
		if formats.LeavesOut(ctx, d, err) {
			cause = err
			files, err = heldFiles(ctx, st, project, d.Member, index.Page{Name: project})
		}
		if err != nil {
			return formats.MergeResult{}, err
		}
		files = contributed(rq, project, d, files)
		if cause != nil {
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: cause, Held: len(files) > 0})
		}
		parts = append(parts, files)
	}
	doc, err := json.Marshal(vpage{Files: mergeFiles(project, parts)})
	if err != nil {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	res.Doc = doc
	return res, nil
}

// memberFiles reads a member's part: a local member's page as LocalDocument rendered it, a remote member's stored upstream page in
// either form with the files it holds besides. A remote page that is no page of a simple index fails as the upstream's error, which
// leaves the member out.
func memberFiles(ctx context.Context, st Store, project string, d formats.MemberDocument) ([]vfile, error) {
	if d.Tier == formats.TierLocal {
		var pg vpage
		if err := json.Unmarshal(d.Doc, &pg); err != nil {
			return nil, errs.E(errs.Internal, errs.CodeInternal, "A local member's page of the PyPI format does not decode.", errs.WithCause(err))
		}
		return pg.Files, nil
	}
	pg, _, err := upstreamPage(d.Doc, project, nil)
	if err != nil {
		return nil, err
	}
	return heldFiles(ctx, st, project, d.Member, pg)
}

// heldFiles is a remote member's page with the files the member holds that it does not list (Q-REPO-494), each version spelled in
// PEP 440's normal form.
func heldFiles(ctx context.Context, st Store, project string, member formats.RepoRef, pg index.Page) ([]vfile, error) {
	held, err := st.ProjectFiles(ctx, nil, member.ID, project)
	if err != nil {
		return nil, err
	}
	files := withHeld(pg, project, held).Files
	out := make([]vfile, 0, len(files))
	for _, f := range files {
		if df, err := dist.ParseFor(f.Filename, project); err == nil {
			out = append(out, vfile{File: f, Version: df.Version.String()})
		}
	}
	return out, nil
}

// contributed keeps the files of a member's part that the member may contribute, each named with its member: everything of a local
// member; of a remote member the versions its delivery rules deliver, and for a caller who may not fill it only the versions it cached.
func contributed(rq *formats.Request, project string, d formats.MemberDocument, files []vfile) []vfile {
	var rules *formats.MemberRules
	if d.Tier != formats.TierLocal {
		rules = formats.MemberDelivery(rq, d.Member)
	}
	out := make([]vfile, 0, len(files))
	for _, f := range files {
		canon := canonicalOf(project, f.Filename)
		switch {
		case canon == "":
			continue
		case rules != nil && !rules.Set.Decide(project, canon).Delivered:
			continue
		case d.Tier != formats.TierLocal && d.Restricted && !d.CachedVersions[canon]:
			continue
		}
		f.Member, f.remote = d.Member.Name.String(), d.Tier != formats.TierLocal
		out = append(out, f)
	}
	return out
}

// mergeFiles is the merge by file name (Q-PYPI-18): the parts in resolution order, each file name taken from the first part that lists
// it, the result ordered by version and file name as a local repository's page is. The upload time of a local member's copy is that of the
// first remote member that lists the file with one: the file is the upstream's, and a client that selects by the time (uv's
// --exclude-newer) is told when the upstream published it.
func mergeFiles(project string, parts [][]vfile) []vfile {
	at := map[string]int{}
	var out []vfile
	for _, part := range parts {
		for _, f := range part {
			i, seen := at[f.Filename]
			switch {
			case !seen:
				at[f.Filename] = len(out)
				out = append(out, f)
			case out[i].Copied && f.remote && !f.UploadTime.IsZero():
				out[i].UploadTime, out[i].Copied = f.UploadTime, false
			}
		}
	}
	for i := range out {
		out[i].Copied = false
	}
	slices.SortStableFunc(out, func(x, y vfile) int {
		if c := pep440.CompareStrings(canonicalOf(project, x.Filename), canonicalOf(project, y.Filename)); c != 0 {
			return c
		}
		return strings.Compare(x.Filename, y.Filename)
	})
	return out
}
