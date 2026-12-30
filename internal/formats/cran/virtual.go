package cran

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/qname"
)

// The virtual class (formats/cran.md R-CRAN-020, R-CRAN-021, Q-CRAN-27 to Q-CRAN-29, Q-CRAN-81 to Q-CRAN-84). A virtual repository takes each name of
// a contrib directory whole from one member: after the claims, pin rules and patterns (searchguard.KeepsPackage, R-REPO-023), the first member
// in the resolution order whose part of the directory lists it. The core resolves no path of it; the handlers (virtual_serve.go) plan the
// members, read their parts and keep the merge in the replica's rendition cache under the members' states:
//
//	part of a local          ─▶ the newest file of each name, from its rows (R-CRAN-008)
//	part of a remote         ─▶ its served index: its upstream's entries, Path entries included, and the names it holds (R-CRAN-016)
//	  for a caller who may   ─▶ what it stores: an upstream entry whose file it stores, else the newest version it stores of the name
//	  not fill it               (R-AUTHZ-008, Q-CRAN-81)
//	index                    ─▶ per name the first part that lists it and is not kept away from it, that part's entries, by name
//	Meta/archive.rds         ─▶ per name the archived files of the member the source index takes it from; a name only archived from the
//	                            first member whose archive.rds lists it
//	file, Archive/, Path     ─▶ the member whose index lists the name first, then the name's other members in order (Q-CRAN-83)
//	PUT                      ─▶ the deploy target, which the dispatcher redirects it to (R-CRAN-021, R-REPO-021)

// virtualFacts are the descriptor's rows of the class virtual (R-CRAN-001, R-CRAN-020): the class; priority members, pins and claims
// are the format's already.
func virtualFacts(d *formats.Descriptor) { d.Classes = append(d.Classes, formats.Virtual) }

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter is what the format contributes to the core's virtual resolution: nothing is resolved by the core, so no path is merged
// (Strategy) and Merge and LocalDocument are never asked.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: no path is merged by the core; the handlers take each name from one member.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// Merge is never asked: no path is merged by the core.
func (virtualAdapter) Merge(context.Context, *formats.Request, formats.Path, []formats.MemberDocument) (formats.MergeResult, error) {
	return formats.MergeResult{}, errNoCoreMerge()
}

// LocalDocument is never asked: the merged-metadata cache keeps no CRAN document.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, errNoCoreMerge()
}

// ArtifactPrefix: a name's files are not below one prefix per package.
func (virtualAdapter) ArtifactPrefix(string) string { return "" }

func errNoCoreMerge() error {
	return errs.E(errs.Internal, errs.CodeInternal, "The CRAN format merges a virtual repository's lists in its own handlers, not in the core.")
}

// ventry is one entry of a member's part: the name and its record as the member serves it.
type ventry struct {
	name string
	rec  dcf.Record
}

// vpart is what one member lists of a contrib directory: its entries in the member's order and, by name, where they stand. A name may
// have more than one entry: a remote's upstream lists CRAN's recommended packages a second time below a Path (R-CRAN-016).
type vpart struct {
	binary  bool
	entries []ventry
	by      map[string][]int
}

// partOf is the part of an index as a member serves it.
func partOf(x *index, binary bool) *vpart {
	p := &vpart{binary: binary, entries: make([]ventry, len(x.names)), by: make(map[string][]int, len(x.names))}
	for i, n := range x.names {
		p.entries[i] = ventry{name: n, rec: x.records[i]}
		p.by[n] = append(p.by[n], i)
	}
	return p
}

// bytes is what the part takes, its records' text and fields included where records is set; 0 for a member left out (nil).
func (p *vpart) bytes(records bool) int64 {
	if p == nil {
		return 0
	}
	n := partEntryBytes * int64(len(p.entries))
	if records {
		for _, e := range p.entries {
			for _, f := range e.rec.Fields {
				n += fieldBytes + int64(len(f.Value))
			}
		}
	}
	return n
}

// lists reports whether the part lists the name; a member left out (nil) lists none.
func (p *vpart) lists(name string) bool {
	if p == nil {
		return false
	}
	_, ok := p.by[name]
	return ok
}

// choose is the per-name source rule of a virtual repository (Q-CRAN-27): every name the parts list, each from the first part in the
// resolution order that lists it and that the claims, pin rules and patterns do not keep it away from (away). A name no part may serve is
// chosen from none. away is asked only of a part that lists the name, in order, until one is not kept away.
func choose(parts []*vpart, away func(member int, name string) bool) map[string]int {
	names := map[string]bool{}
	for _, p := range parts {
		if p == nil {
			continue
		}
		for n := range p.by {
			names[n] = true
		}
	}
	out := make(map[string]int, len(names))
	for _, n := range sortedKeys(names) {
		for i, p := range parts {
			if p.lists(n) && !away(i, n) {
				out[n] = i
				break
			}
		}
	}
	return out
}

// mergedIndex is the index of the chosen names (R-CRAN-020): each name's entries of its member, in that member's order, the names by
// name byte by byte; show decides a member's names for a caller whose read depends on the name (nil: every name).
func mergedIndex(parts []*vpart, picks map[string]int, show func(member int, name string) bool, dir contribDir) *index {
	names := make([]string, 0, len(picks))
	recs := make([]dcf.Record, 0, len(picks))
	for _, n := range sortedKeys(picks) {
		i := picks[n]
		if show != nil && !show(i, n) {
			continue
		}
		for _, j := range parts[i].by[n] {
			names, recs = append(names, n), append(recs, parts[i].entries[j].rec)
		}
	}
	return recordsIndex(dir, "The members of this virtual repository together", names, recs)
}

// varchive is a member's archive.rds by name; nil for a member left out.
type varchive map[string][]rds.ArchivedFile

func archiveOf(a rds.Archive) varchive {
	out := make(varchive, len(a))
	for _, p := range a {
		out[p.Name] = p.Files
	}
	return out
}

// mergedArchive is the virtual repository's Meta/archive.rds (R-CRAN-020): per name, by name, the archived files of the member the source
// index takes the name from (picks), nothing where that member archives none; a name no source index lists from the first member whose
// archive lists it and that the claims, pin rules and patterns do not keep it away from (away). show decides a member's names for a caller
// whose read depends on the name (nil: every name).
func mergedArchive(parts []varchive, picks map[string]int, away func(member int, name string) bool, show func(member int, name string) bool) rds.Archive {
	names := map[string]bool{}
	for _, p := range parts {
		for n := range p {
			names[n] = true
		}
	}
	out := rds.Archive{}
	for _, n := range sortedKeys(names) {
		i, chosen := picks[n]
		if !chosen {
			i = archivedBy(parts, n, away)
		}
		if i < 0 || len(parts[i][n]) == 0 || (show != nil && !show(i, n)) {
			continue
		}
		out = append(out, rds.ArchivedPackage{Name: n, Files: parts[i][n]})
	}
	return out
}

// archivedBy is the first member whose archive lists the name and that is not kept away from it; -1 for none.
func archivedBy(parts []varchive, name string, away func(member int, name string) bool) int {
	for i, p := range parts {
		if _, ok := p[name]; ok && !away(i, name) {
			return i
		}
	}
	return -1
}

// storedFiles are the files read yields whose names the filter lets pass, copied: what a remote stores of a directory, for storedIndex.
func storedFiles(read func(begin func(rows.Revision) error, file func(*rows.File) error) error, filter nameFilter) ([]*rows.File, error) {
	var out []*rows.File
	err := read(func(rows.Revision) error { out = nil; return nil }, func(r *rows.File) error {
		if filter == nil || filter(r.Name) {
			c := *r
			out = append(out, &c)
		}
		return nil
	})
	return out, err
}

// filesByName are the files read yields by their names, copied without their DESCRIPTION, and how many they are: what a remote stores of the
// sources, for joinedArchive.
func filesByName(read func(begin func(rows.Revision) error, file func(*rows.File) error) error) (map[string][]rows.File, int, error) {
	var (
		out map[string][]rows.File
		n   int
	)
	err := read(func(rows.Revision) error { out, n = map[string][]rows.File{}, 0; return nil }, func(r *rows.File) error {
		n++
		c := *r
		c.Description = nil
		out[r.Name] = append(out[r.Name], c)
		return nil
	})
	return out, n, err
}

// storedIndex is what a remote lists to a caller who may not fill it, directly or as a member (R-AUTHZ-008, Q-REPO-113, Q-CRAN-81): of
// each name, the upstream's entries whose files the remote stores, else the newest version it stores of the name, rendered from that
// file's DESCRIPTION as a held name is (R-CRAN-016). Every version it lists can be downloaded by that caller. x is the stored upstream
// index, an empty one where none is stored; stored are the remote's files of the directory the view and the caller's filter admit.
func storedIndex(x *upstreamIndex, stored []*rows.File, view formats.ExposureView) (*index, error) {
	have := make(map[string]bool, len(stored))
	for _, r := range stored {
		have[r.File] = true
	}
	var (
		names   []string
		recs    []dcf.Record
		covered = map[string]bool{}
	)
	for _, e := range x.entries {
		if e.file == "" || !have[e.file] || (view != nil && !view.Version(e.name, e.version)) {
			continue
		}
		names, recs, covered[e.name] = append(names, e.name), append(recs, e.rec), true
	}
	best := map[string]*newest{}
	for _, r := range stored {
		if covered[r.Name] {
			continue
		}
		if best[r.Name] == nil {
			best[r.Name] = &newest{}
		}
		best[r.Name].offer(r)
	}
	for _, n := range sortedKeys(best) {
		one := newIndex(x.dir.binary())
		if err := one.add(best[n].best); err != nil {
			return nil, err
		}
		if len(one.records) == 1 {
			names, recs = append(names, n), append(recs, one.records[0])
		}
	}
	return recordsIndex(x.dir, remoteUnion, names, recs), nil
}

// memberRequest is the request made for the member of the virtual repository that key names; ok is false for a key that names none of
// its active local or remote members.
func memberRequest(rq *formats.Request, key qname.Repo) (*formats.Request, bool, error) {
	for _, m := range rq.Repo.Members() {
		if m.Name != key {
			continue
		}
		if m.Disabled || string(m.Lifecycle) != "active" || (m.Class != formats.Local && m.Class != formats.Remote) {
			return nil, false, nil
		}
		mrq, err := rq.Member(&m)
		return mrq, err == nil, err
	}
	return nil, false, nil
}
